package voices

import (
	"log"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/station"
)

// Bridge receives the messages that another program of this PC has transcribed: one radio key, one
// microphone, one transcription (docs/adr/0013). Ogma tells it, for each message, whether it is for ATC.
type Bridge struct {
	*core.Base
	Voices *Voices

	held   *bridgePress
	calls  []bridgeCall // the last ones, the newest last
	ended  []string     // the last presses that are over
	called time.Time    // the last call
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

// bridgePress is a radio key held in the other program.
type bridgePress struct {
	id    string
	at    time.Time
	since time.Time // the message was said after that
	radio int
	tuned []float64
	check bool // the frequencies matter
	why   string
	over  bool // the pilot speaks over a controller
	holds bool // the frequency is taken
	own   bool // Ogma records this message itself: its key was down before the other program came
}

type bridgeCall struct {
	id      string
	verdict Verdict
}

// Hello describes this Ogma to the other program.
func (b *Bridge) Hello() map[string]any {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	return map[string]any{"v": []int{BridgeVersion}, "ogma": online.Version, "on": b.Cfg.Bridge, "leaseMs": config.Bridge.Lease.Milliseconds(), "words": b.E.Terms(b.Own().Callsign)}
}

// Obey runs an order of the other program. Each one shows that it still listens to the pilot.
func (b *Bridge) Obey(o Order) any {
	radio, on := b.Voices.Keys()
	b.Mu.Lock()
	defer b.Mu.Unlock()
	if radio = b.Voices.keyed(radio, on); o.Radio > 0 {
		radio = o.Radio
	}
	if why := b.refuses(o); why != "" {
		return map[string]any{"v": BridgeVersion, "error": why}
	}
	b.Voices.Lent = time.Now().Add(config.Bridge.Lease)
	switch o.Do {
	case "press":
		if slices.Contains(b.ended, o.ID) { // it comes after its own end: nobody would release it
			return map[string]any{"v": BridgeVersion, "radio": 0, "why": ""}
		}
		h := b.press(o.ID, radio)
		return map[string]any{"v": BridgeVersion, "radio": h.radio, "why": h.why}
	case "release":
		if b.held != nil && b.held.id == o.ID {
			b.letGo()
		} else {
			b.end(o.ID)
		}
	case "call":
		return b.call(o, radio)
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

// press notes the radio and its frequencies: the pilot may change them while speaking (lock held).
func (b *Bridge) press(id string, radio int) *bridgePress {
	if b.held != nil && b.held.id == id {
		return b.held
	}
	if b.held != nil {
		b.letGo()
	}
	h := b.note(id, radio)
	h.own = b.Talking
	b.held = h
	if h.own || !b.Alone() { // ATC hears the pilot already
		return h
	}
	if h.why == "" {
		b.Talking, b.TxRadio, h.holds = true, radio, true
	}
	b.Life.Go(func() { b.watch(h) })
	return h
}

// note describes a press that starts now (lock held).
func (b *Bridge) note(id string, radio int) *bridgePress {
	now := time.Now()
	h := &bridgePress{id: id, at: now, since: now, radio: radio, over: b.RxSvc != "" && b.RxSvc != "bord"}
	if b.Alone() {
		h.tuned, h.check, h.why = b.Voices.KeyRadio(radio)
	} else {
		h.tuned, h.check = b.Voices.srsRadio(radio)
	}
	return h
}

// missed describes a press that the other program did not announce: the key may be up again (lock held).
func (b *Bridge) missed(id string, radio int) *bridgePress {
	since := time.Now().Add(-config.Bridge.Recent)
	if radio == 0 && !b.Voices.sentAt.Before(since) {
		radio = b.Voices.sent
	}
	h := b.note(id, radio)
	if h.since = since; b.called.After(since) {
		h.since = b.called
	}
	h.own = b.Talking && (b.held == nil || b.held.own) || !b.Voices.recorded.Before(since)
	return h
}

// watch ends a press that the other program left open when it stopped.
func (b *Bridge) watch(h *bridgePress) {
	wait := config.Bridge.Lease
	for b.Life.Pause(wait) {
		over := core.Locked(b.State, func() bool {
			if b.held != h {
				return true
			}
			if wait = time.Until(b.Voices.Lent); wait > 0 {
				return false
			}
			b.letGo()
			log.Print("bridge: the other program is silent, its key is released")
			return true
		})
		if over {
			return
		}
	}
}

// letGo ends the press: the frequency is free again (lock held).
func (b *Bridge) letGo() {
	b.end(b.held.id)
	if b.held.holds {
		b.Talking, b.TxRadio = false, -1
	}
	b.held = nil
}

// end remembers that a press is over (lock held).
func (b *Bridge) end(id string) {
	if b.ended = append(b.ended, id); len(b.ended) > config.Bridge.Kept {
		b.ended = b.ended[1:]
	}
}

// call decides whether a message is for ATC, and gives it to the controllers if it is. The same message
// sent twice is only heard once (lock held).
func (b *Bridge) call(o Order, radio int) Verdict {
	for _, c := range b.calls {
		if c.id == o.ID {
			return c.verdict
		}
	}
	h := b.held
	if h != nil && h.id == o.ID {
		b.letGo()
	} else { // no press before it; another one may be held since
		h = b.missed(o.ID, radio)
		b.end(o.ID)
		o.Voice = nil // measured from the press
	}
	v := b.judge(o, h)
	b.called = time.Now()
	b.Voices.sent, b.Voices.recorded = 0, time.Time{} // they are for this message only
	v.Why = b.Tr(v.Why)                               // the other program shows it
	if b.calls = append(b.calls, bridgeCall{o.ID, v}); len(b.calls) > config.Bridge.Kept {
		b.calls = b.calls[1:]
	}
	log.Printf("bridge: taken %t, heard %t, by %s", v.Taken, v.Heard, v.By)
	return v
}

func (b *Bridge) judge(o Order, h *bridgePress) Verdict {
	v := Verdict{V: BridgeVersion, By: "none"}
	text := strings.TrimSpace(strings.ToValidUTF8(o.Text[:min(len(o.Text), config.Bridge.TextMax)], ""))
	if text == "" {
		return v
	}
	switch {
	case h.own:
		v.Taken, v.Heard, v.By = true, true, "own"
		return v
	case !b.Alone():
		return b.shared(text, h, o.Local == "exact")
	}
	var known []float64
	if h.radio > 0 && h.check && b.Cockpit() {
		known = append([]float64{}, h.tuned...) // not nil: a radio that is off reaches nobody
	}
	by := b.E.Concerns(b.Own(), text, known, o.Local == "exact")
	if by == "" {
		return v
	}
	v.Taken, v.Heard, v.By = true, true, by
	b.Last = core.Attempt{Press: h.at}
	if h.why != "" {
		b.Add("moi", text, "")
		b.Log[len(b.Log)-1].Lost, b.Last.Heard, b.Last.Why = h.why, text, h.why
		b.Voices.noRecipient(h.why)
		v.Heard, v.Why = false, h.why
		return v
	}
	note := ""
	if h.check {
		note = station.Mhz(h.tuned)
	}
	v.Why = b.Voices.heard(text, note, h.tuned, h.check, o.Voice.measured(h))
	v.Heard = v.Why == ""
	return v
}
