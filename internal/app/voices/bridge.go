package voices

import (
	"log"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Bridge receives the messages that another program of this PC has transcribed: one radio key, one
// microphone, one transcription (docs/adr/0013). Ogma tells it, for each message, whether it is for ATC.
type Bridge struct {
	*core.Base
	Voices *Voices

	held    *bridgePress
	past    []*bridgePress // the last ones whose message has not come yet, the newest last
	calls   []bridgeCall   // the last ones, the newest last
	ended   []string       // the last presses that are settled: called, or released without a message
	counted []time.Time    // start of the SRS transmissions already tied to a message
}

// BridgeVersion is the version of what the two programs say to each other.
const BridgeVersion = 1

// Order is what the other program asks.
type Order struct {
	V     int          `json:"v"`
	Do    string       `json:"do"`    // "hello", "press", "release" or "call"
	ID    string       `json:"id"`    // one for each press of the radio key
	Radio int          `json:"radio"` // number in the aircraft, 0 if unknown
	Text  string       `json:"text"`  // the message, as transcribed
	Local string       `json:"local"` // "exact" if the other program has a command for these very words, else "none"
	Voice *BridgeVoice `json:"voice"` // nil if it did not measure the voice
}

// Verdict answers a message.
type Verdict struct {
	V     int    `json:"v"`
	Taken bool   `json:"taken"` // for ATC: the other program does nothing with it
	Heard bool   `json:"heard"` // a position received it
	Why   string `json:"why"`   // why not
	By    string `json:"by"`    // the sign that decided, see atc.Concerns; "srs", "own" or "none"
}

type bridgeCall struct {
	id      string
	verdict Verdict
}

// Hello describes this Ogma to the other program.
func (b *Bridge) Hello() map[string]any {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	words := []string{}
	if b.Cfg.Bridge {
		words = b.E.Terms(b.callsign())
	}
	return map[string]any{"v": []int{BridgeVersion}, "ogma": online.Version, "on": b.Cfg.Bridge, "leaseMs": config.Bridge.Lease.Milliseconds(), "words": words}
}

// callsign is the one of the settings, empty if it is the name of somebody: the other program may send it to
// a service (lock held).
func (b *Bridge) callsign() string {
	c, p := b.Cfg.Callsign, b.Own()
	names := slices.Concat([]string{b.Cfg.Pilot, b.Player}, p.Crew, b.Voices.Sharing.Aboard)
	if !strings.ContainsAny(c, "0123456789") { // "Zorglub" in "Colt 1-1 | Zorglub" is the name, not "Colt 1-1"
		for _, n := range slices.Clone(names) {
			names = append(names, strings.FieldsFunc(n, func(r rune) bool { return strings.ContainsRune("|/,;", r) })...)
		}
		names = append(names, p.Names[min(1, len(p.Names)):]...)
	}
	if slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(phrase.RadioName(n), phrase.RadioName(c)) }) {
		return ""
	}
	return c
}

// Obey runs an order of the other program. Each one shows that it still listens to the pilot.
func (b *Bridge) Obey(o Order) any {
	b.Voices.readKeys()
	b.Mu.Lock()
	defer b.Mu.Unlock()
	if why := b.refuses(o); why != "" {
		return map[string]any{"v": BridgeVersion, "error": why}
	}
	b.Voices.Lent = time.Now().Add(config.Bridge.Lease)
	switch o.Do {
	case "press":
		w := b.press(o)
		return map[string]any{"v": BridgeVersion, "radio": w.radio, "why": w.why}
	case "release":
		b.release(o.ID)
	case "call":
		v := b.call(o)
		v.Why = b.Tr(v.Why) // the other program shows it
		return v
	case "hello":
		return map[string]any{"v": BridgeVersion, "on": true}
	}
	return map[string]any{"v": BridgeVersion}
}

// refuses tells why an order cannot be followed, empty if it can (lock held).
func (b *Bridge) refuses(o Order) string {
	switch {
	case o.V != BridgeVersion:
		return "version"
	case b.Life.Over():
		return "closing"
	case !b.Cfg.Bridge:
		return "off"
	case o.Do == "hello":
		return ""
	case !slices.Contains([]string{"press", "release", "call"}, o.Do), o.ID == "", len(o.ID) > 64, o.Radio < 0,
		o.Do == "call" && o.Local != "exact" && o.Local != "none":
		return "request"
	}
	return ""
}

// press opens a message: ATC waits for the pilot (lock held).
func (b *Bridge) press(o Order) way {
	if b.held != nil && b.held.id == o.ID {
		return b.held.way
	}
	if slices.Contains(b.ended, o.ID) || slices.ContainsFunc(b.past, func(h *bridgePress) bool { return h.id == o.ID }) {
		return way{} // it comes after its own end: nobody would release it
	}
	if b.held != nil {
		b.letGo()
	}
	h := b.note(o, true)
	b.held = h
	if h.why == "" && h.rec == nil && b.Alone() { // otherwise ATC hears the pilot already
		b.Talking, b.TxRadio, h.holds = true, h.radio, true
	}
	b.Life.Go(func() { b.watch(h) })
	return h.way
}

// note describes a message whose press is announced now, or was not announced; told tells which. The order may
// be late: the SRS key tells more, if Ogma has seen it (lock held).
func (b *Bridge) note(o Order, told bool) *bridgePress {
	now := time.Now()
	h := &bridgePress{id: o.ID, told: told, at: now, since: now.Add(-config.Bridge.Late), over: b.RxSvc != "" && b.RxSvc != "bord"}
	fits := func(x *sending) bool { return x.to.IsZero() || now.Sub(x.to) < config.Bridge.Late }
	if !told { // the key may be up for long, and another one held since
		h.at, h.since = h.since, now.Add(-config.Bridge.Slow)
		fits = func(x *sending) bool { return !x.to.IsZero() }
	}
	if told {
		h.rec = b.Voices.records()
	}
	h.tie(b.Voices.claim(fits))
	if o.Radio > 0 || h.sent == nil {
		h.way = b.Voices.way(o.Radio)
	}
	return h
}

// follow finds the SRS key of a press announced before it went down (lock held).
func (b *Bridge) follow(h *bridgePress) {
	if h.sent == nil && h.radio == 0 {
		to := b.next(h)
		h.tie(b.Voices.claim(func(x *sending) bool { return !x.from.Before(h.at) && !x.from.After(to) }))
	}
}

// next is when the message after h began, now if there is none. The messages come in order: one that was not
// announced comes before all those that wait (lock held).
func (b *Bridge) next(h *bridgePress) time.Time {
	to := time.Now()
	for _, x := range append(slices.Clone(b.past), b.held) {
		if x != nil && x != h && (!h.told || x.at.After(h.at)) && x.at.Before(to) {
			to = x.at
		}
	}
	return to
}

// watch ends a press whose release never comes: the other program has stopped, or its order was lost.
func (b *Bridge) watch(h *bridgePress) {
	wait := min(config.Bridge.Lease, config.Bridge.Late)
	for b.Life.Pause(wait) {
		over := core.Locked(b.State, func() bool {
			if b.held != h {
				return true
			}
			b.follow(h)
			left := min(time.Until(b.Voices.Lent), time.Until(h.at.Add(config.Bridge.PressMax)))
			if h.sent != nil && !h.sent.to.IsZero() {
				left = min(left, time.Until(h.sent.to.Add(config.Bridge.Late)))
			}
			if wait = min(left, config.Bridge.Late); wait > 0 {
				return false
			}
			b.letGo()
			log.Print("bridge: no release came from the other program, its key is released")
			return true
		})
		if over {
			return
		}
	}
}

// letGo ends the press held: the frequency is free again, its message may still come (lock held).
func (b *Bridge) letGo() {
	if b.held.holds {
		b.Talking, b.TxRadio = false, -1
	}
	b.past = kept(b.past, b.held)
	b.held = nil
}

// release ends a press without a message (lock held).
func (b *Bridge) release(id string) {
	if h := b.take(id); h != nil {
		b.count(h)
	}
	b.ended = kept(b.ended, id)
}

// take gives a press, and forgets it; nil if it is unknown (lock held).
func (b *Bridge) take(id string) *bridgePress {
	if b.held != nil && b.held.id == id {
		b.letGo()
	}
	i := slices.IndexFunc(b.past, func(h *bridgePress) bool { return h.id == id })
	if i < 0 {
		return nil
	}
	h := b.past[i]
	b.past = slices.Delete(b.past, i, i+1)
	return h
}

// kept adds to a list, and only keeps its last elements.
func kept[T any](l []T, x T) []T {
	if l = append(l, x); len(l) > config.Bridge.Kept {
		l = l[1:]
	}
	return l
}

// call decides whether a message is for ATC, and gives it to the controllers if it is. The same message
// sent twice is only heard once (lock held).
func (b *Bridge) call(o Order) Verdict {
	for _, c := range b.calls {
		if c.id == o.ID {
			return c.verdict
		}
	}
	if slices.Contains(b.ended, o.ID) { // the other program has stopped waiting for the answer
		log.Print("bridge: a message came after the end of its press")
		return b.lost("message reçu trop tard. Redis-le")
	}
	h := b.take(o.ID)
	if h == nil {
		h = b.note(o, false)
		o.Voice = nil // measured from the press
	}
	b.follow(h)
	if h.radio == 0 && o.Radio > 0 {
		h.way = b.Voices.way(o.Radio)
	}
	v := b.judge(o, h)
	b.ended = kept(b.ended, o.ID)
	b.calls = kept(b.calls, bridgeCall{o.ID, v})
	log.Printf("bridge: taken %t, heard %t, by %s", v.Taken, v.Heard, v.By)
	return v
}

// lost answers that nobody gets a message: the pilot can say it again, but a command given twice cannot be
// taken back (lock held).
func (b *Bridge) lost(why string) Verdict {
	return Verdict{V: BridgeVersion, Taken: true, By: "none", Why: why}
}

func (b *Bridge) judge(o Order, h *bridgePress) Verdict {
	text := strings.TrimSpace(strings.ToValidUTF8(o.Text[:min(len(o.Text), config.Bridge.TextMax)], ""))
	if text == "" {
		b.count(h)
		return Verdict{V: BridgeVersion, By: "none"}
	}
	switch ours, unsure := b.Voices.ours(h, text); {
	case ours:
		return Verdict{V: BridgeVersion, Taken: true, Heard: true, By: "own"}
	case unsure:
		return b.lost("Ogma écoutait déjà avec sa propre touche. Redis ce message")
	case !b.Alone():
		return b.shared(text, h, o.Local == "exact")
	}
	var known []float64
	if h.radio > 0 && h.check {
		known = append([]float64{}, h.tuned...) // not nil: a radio that is off reaches nobody
	}
	by := b.E.Concerns(b.Own(), text, known, o.Local == "exact")
	if by == "" {
		return Verdict{V: BridgeVersion, By: "none"}
	}
	why := b.hear(text, h, o.Voice)
	return Verdict{V: BridgeVersion, Taken: true, Heard: why == "", By: by, Why: why}
}

// hear gives a message to the controllers, and tells why nobody received it, if so (lock held).
func (b *Bridge) hear(text string, h *bridgePress, voice *BridgeVoice) string {
	b.Last = core.Attempt{Press: h.at}
	if h.why != "" {
		b.Add("moi", text, "")
		b.Log[len(b.Log)-1].Lost, b.Last.Heard, b.Last.Why = h.why, text, h.why
		b.Voices.noRecipient(h.why)
		return h.why
	}
	note := ""
	if h.check {
		note = station.Mhz(h.tuned)
	}
	b.E.Began = h.at
	return b.Voices.heard(text, note, h.tuned, h.check, voice.measured(h))
}
