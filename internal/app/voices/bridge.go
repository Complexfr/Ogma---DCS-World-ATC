package voices

import (
	"log"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Bridge receives the messages that another program of this PC has recorded and transcribed (docs/adr/0013). While it
// lives, it owns the voice of the player (docs/adr/0014). Ogma tells it, for each message, whether it is for ATC, and
// may ask it what the message means.
type Bridge struct {
	*core.Base
	Voices *Voices

	held  *held        // press that keeps the frequency busy
	calls []bridgeCall // the last messages, the newest last
	ended []string     // the last presses that are settled: called, or released without a message
	waits []*utterance // messages for ATC whose meaning is awaited, in the order they were said
	old   bool         // the player knows that the other program is too old
}

// BridgeVersion is the version of what the two programs say to each other.
const BridgeVersion = 1

// Order is what the other program asks.
type Order struct {
	V     int          `json:"v"`
	Do    string       `json:"do"`     // "hello", "press", "release", "call" or "classified"
	ID    string       `json:"id"`     // one for each press of the radio key
	Radio int          `json:"radio"`  // number in the aircraft, 0 if unknown
	From  *float64     `json:"fromMs"` // how long ago the recording began, nil in older versions
	To    *float64     `json:"toMs"`   // how long ago it ended
	Text  string       `json:"text"`   // the message, as transcribed
	Local string       `json:"local"`  // "exact" if the other program has a command for these very words, else "none"
	Voice *BridgeVoice `json:"voice"`  // nil if it did not measure the voice

	Classify bool   `json:"canClassify"` // it can tell what a message means
	Act      string `json:"act"`         // what the message does, see readings; empty if it does not know
	Intent   string `json:"intent"`      // one of those Ogma gave, or empty
	Sure     bool   `json:"sure"`
}

// Verdict answers a message.
type Verdict struct {
	V     int    `json:"v"`
	Taken bool   `json:"taken"` // for ATC: the other program does nothing with it
	Heard bool   `json:"heard"` // a position received it
	Why   string `json:"why"`   // why not
	By    string `json:"by"`    // the sign that decided, see atc.Concerns; "srs", "own" or "none"

	Classify *BridgeWanted `json:"classify,omitempty"` // ATC waits for what it means
}

// BridgeWanted is what the other program needs to tell what a message means.
type BridgeWanted struct {
	Phase    string         `json:"phase"`    // "ground", "air", or empty if unknown
	Asking   string         `json:"asking"`   // request ATC has asked to confirm, or empty
	Readback bool           `json:"readback"` // ATC waits for a readback
	Intents  []BridgeIntent `json:"intents"`
}

// BridgeIntent is a request that a message may make.
type BridgeIntent struct {
	ID   string `json:"id"`
	Desc string `json:"desc"`
}

type bridgeCall struct {
	id      string
	verdict Verdict
}

// held is a press whose message is being said.
type held struct {
	id   string
	at   time.Time
	busy bool // the frequency is taken
}

// utterance is one sentence of the player, recorded by the other program. What the radios and ATC were when it
// began is known then, and never read again.
type utterance struct {
	id, text string
	from, to time.Time
	tuned    []float64 // frequencies it was sent on
	check    bool      // they are known, and matter
	why      string    // why nobody can hear it
	by       string    // why it is for ATC
	over     bool      // the pilot spoke over a controller
	voice    *BridgeVoice

	epoch int           // session it belongs to
	offer []desk.Choice // requests the other program may answer with
	read  *desk.Reading // what it has answered
	ready bool          // it has answered, or takes too long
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
	same := func(n string) bool { return strings.EqualFold(phrase.RadioName(n), phrase.RadioName(c)) }
	whole := slices.Concat([]string{b.Cfg.Pilot, b.Player}, p.Crew, b.Voices.Sharing.Aboard)
	if slices.ContainsFunc(whole, same) {
		return ""
	}
	if reFlightName.MatchString(c) { // "Colt 1-1 | Zorglub": the name is the other one
		return c
	}
	for _, n := range slices.Concat(whole, p.Names[min(1, len(p.Names)):]) {
		if slices.ContainsFunc(strings.FieldsFunc(n, func(r rune) bool { return strings.ContainsRune("|/,;", r) }), same) {
			return ""
		}
	}
	return c
}

// reFlightName: a word and the two numbers of a flight, "Colt 1-1". "Zorglub42" may be somebody.
var reFlightName = phrase.RegexpMust(`^\s*[A-Za-z]+ ?\d{1,2}[- ]\d{1,2}\s*$`)

// Obey runs an order of the other program. Each one shows that it still listens to the pilot.
func (b *Bridge) Obey(o Order) any {
	b.Voices.readKeys()
	b.Mu.Lock()
	defer b.Mu.Unlock()
	if why := b.refuses(o); why != "" {
		return map[string]any{"v": BridgeVersion, "error": why}
	}
	now := time.Now()
	if o.Do == "press" {
		b.Lease.Renew(ago(now, o.From), now)
	} else {
		b.Lease.Renew(now, now)
	}
	switch o.Do {
	case "press":
		radio, why := b.press(o, now)
		return map[string]any{"v": BridgeVersion, "radio": radio, "why": why}
	case "release":
		b.letGo(o.ID)
		b.ended = kept(b.ended, o.ID)
	case "call":
		return b.told(b.call(o, now))
	case "classified":
		if v, ok := b.classified(o); ok {
			return b.told(v)
		}
	case "hello":
		return map[string]any{"v": BridgeVersion, "on": true}
	}
	return map[string]any{"v": BridgeVersion}
}

// told gives an answer that the other program can show (lock held).
func (b *Bridge) told(v Verdict) Verdict {
	v.Why = b.Tr(v.Why)
	return v
}

// ago turns a delay in milliseconds into a date.
func ago(now time.Time, ms *float64) time.Time {
	return now.Add(-time.Duration(*ms * float64(time.Millisecond)))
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
	case !slices.Contains([]string{"press", "release", "call", "classified"}, o.Do), o.ID == "", len(o.ID) > 64, o.Radio < 0,
		o.Do == "call" && o.Local != "exact" && o.Local != "none":
		return "request"
	case o.Do == "press" && o.From == nil, o.Do == "call" && (o.From == nil || o.To == nil):
		b.tooOld()
		return "version"
	case !dated(o):
		return "request"
	}
	return ""
}

// dated tells whether the ages of an order make sense.
func dated(o Order) bool {
	most := float64((config.Bridge.Slow + config.Bridge.PressMax).Milliseconds())
	for _, x := range []*float64{o.From, o.To} {
		if x != nil && !(*x >= 0 && *x <= most) {
			return false
		}
	}
	return o.From == nil || o.To == nil || *o.From >= *o.To
}

// tooOld tells the player, once, that the messages of the other program cannot be dated (lock held).
func (b *Bridge) tooOld() {
	if !b.old {
		b.old = true
		b.Add("info", "VAIVOX est trop ancien pour cette version d'Ogma : mets-le à jour.", "")
	}
}

// press opens a message: ATC waits for the pilot. It tells on which radio, and why nobody hears it (lock held).
func (b *Bridge) press(o Order, now time.Time) (radio int, why string) {
	from := ago(now, o.From)
	radio, _, _, why = b.way(o.Radio, from, now)
	if slices.Contains(b.ended, o.ID) || b.held != nil && b.held.id == o.ID {
		return // it comes after its own end, or twice
	}
	if b.held != nil {
		b.letGo(b.held.id) // its release is late, or lost
	}
	h := &held{id: o.ID, at: from}
	b.held = h
	if why == "" && b.Alone() && !b.Voices.own.during(from, now) { // otherwise ATC hears the pilot already
		b.Talking, b.TxRadio, h.busy = true, radio, true
	}
	b.Life.Go(func() { b.watch(h) })
	return
}

// way tells where a message that began then was sent: the radio of the order, or that of the SRS key held, as they
// were then (lock held).
func (b *Bridge) way(radio int, from, to time.Time) (on int, tuned []float64, check bool, why string) {
	seen := from.Add(config.Bridge.KeyLag)
	if seen.After(to) {
		seen = to
	}
	s := b.Voices.radios.at(seen)
	if on = radio; on == 0 {
		on = s.key
	}
	tuned, check, why = b.Voices.reached(s, on)
	return
}

// watch ends a press whose release never comes: the other program has stopped, or its order was lost.
func (b *Bridge) watch(h *held) {
	wait := min(config.Bridge.Lease, config.Bridge.PressMax)
	for b.Life.Pause(wait) {
		over := core.Locked(b.State, func() bool {
			if b.held != h {
				return true
			}
			if wait = min(time.Until(b.Lease.End()), time.Until(h.at.Add(config.Bridge.PressMax))); wait > 0 {
				return false
			}
			b.letGo(h.id)
			log.Print("bridge: no release came from the other program, its key is released")
			return true
		})
		if over {
			return
		}
	}
}

// letGo ends a press: the frequency is free again (lock held).
func (b *Bridge) letGo(id string) {
	if b.held == nil || b.held.id != id {
		return
	}
	if b.held.busy {
		b.Talking, b.TxRadio = false, -1
	}
	b.held = nil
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
func (b *Bridge) call(o Order, now time.Time) Verdict {
	for _, c := range b.calls {
		if c.id == o.ID {
			return c.verdict
		}
	}
	if slices.Contains(b.ended, o.ID) { // the other program has stopped waiting for the answer
		log.Print("bridge: a message came after the end of its press")
		return Verdict{V: BridgeVersion, Taken: true, By: "none", Why: "message reçu trop tard. Redis-le"}
	}
	u := &utterance{id: o.ID, from: ago(now, o.From), to: ago(now, o.To), voice: o.Voice, epoch: b.Epoch}
	if b.held != nil && b.held.id == o.ID && b.held.at.Before(u.to) {
		u.from = b.held.at // the one that the press gave, which has begun the lease
	}
	b.letGo(o.ID)
	u.text = strings.TrimSpace(strings.ToValidUTF8(o.Text[:min(len(o.Text), config.Bridge.TextMax)], ""))
	u.over = b.RxSvc != "" && b.RxSvc != "bord" && now.Sub(u.to) < config.Bridge.KeyLag
	v := b.judge(u, o)
	b.ended = kept(b.ended, o.ID)
	b.calls = kept(b.calls, bridgeCall{o.ID, v})
	log.Printf("bridge: taken %t, heard %t, by %s, asked %t", v.Taken, v.Heard, v.By, v.Classify != nil)
	return v
}

// judge finds who a message is for, from what was true when it began (lock held).
func (b *Bridge) judge(u *utterance, o Order) Verdict {
	if u.text == "" {
		return Verdict{V: BridgeVersion, By: "none"}
	}
	if b.Voices.own.during(u.from, u.to) { // Ogma began to record before the other program came
		return Verdict{V: BridgeVersion, Taken: true, Heard: true, By: "own"}
	}
	_, u.tuned, u.check, u.why = b.way(o.Radio, u.from, u.to)
	var known []float64
	if u.check && (o.Radio > 0 || b.Voices.radios.at(u.from.Add(config.Bridge.KeyLag)).key > 0) {
		known = append([]float64{}, u.tuned...) // not nil: a radio that is off reaches nobody
	}
	b.E.Began = u.from
	defer func() { b.E.Began = time.Time{} }()
	u.by = b.E.Concerns(b.Own(), u.text, known, o.Local == "exact")
	if !b.Alone() && (b.Standby() || !b.Lent(u.from)) { // another Ogma controls, or this one did not wait for the other program
		return b.bySrs(u, known)
	}
	if u.by == "" {
		return Verdict{V: BridgeVersion, By: "none"}
	}
	v := Verdict{V: BridgeVersion, Taken: true, Heard: true, By: u.by}
	if u.why == "" && o.Classify && !b.Standby() {
		if w, ok := b.E.Readable(b.Own(), u.text, known); ok {
			v.Classify = b.reserve(u, w)
			return v
		}
	}
	if u.by != atc.ByEmergency {
		b.flush() // in the order they were said
	}
	v.Why = b.give(u)
	v.Heard = v.Why == ""
	return v
}

// bySrs answers for a message that ATC hears through the SRS server (lock held).
func (b *Bridge) bySrs(u *utterance, known []float64) Verdict {
	v := Verdict{V: BridgeVersion, Taken: true, Heard: true, By: "srs"}
	switch {
	case len(b.E.Listeners(known)) > 0:
	case known == nil && (!u.check || len(b.E.Listeners(u.tuned)) > 0): // nobody else may get what ATC may have heard
		v.Heard, v.Why = false, "impossible de savoir si SRS a transmis ce message. Vérifie tes touches radio dans SRS"
	case u.by == "":
		v.Taken, v.Heard, v.By = false, false, "none"
	default:
		v.Heard, v.Why = false, phrase.Or(u.why, "SRS n'a pas transmis ce message à l'ATC")
	}
	return v
}

// reserve keeps a message until the other program says what it means, or takes too long (lock held).
func (b *Bridge) reserve(u *utterance, w desk.Wanted) *BridgeWanted {
	u.offer = w.Intents
	b.waits = append(b.waits, u)
	slices.SortStableFunc(b.waits, func(x, y *utterance) int { return x.from.Compare(y.from) })
	b.Life.Go(func() {
		if b.Life.Pause(config.Bridge.Classify) {
			b.Under(func() {
				if !u.ready {
					log.Print("bridge: the meaning of a message did not come, ATC decides by itself")
					b.settle(u, nil)
				}
			})
		}
	})
	l := &BridgeWanted{Phase: w.Phase, Asking: w.Asking, Readback: w.Readback, Intents: []BridgeIntent{}}
	for _, c := range w.Intents {
		d := c.Means
		if len(c.Examples) > 0 {
			d += ", as in: " + strings.Join(c.Examples, "; ")
		}
		l.Intents = append(l.Intents, BridgeIntent{c.ID, d})
	}
	return l
}

// readings are the acts the other program may find in a message.
var readings = map[string]nlu.Act{
	"emergency": nlu.Emergency, "refusal": nlu.Refusal, "no": nlu.Refusal, "yes": nlu.Answer, "request": nlu.Request,
	"question": nlu.Question, "readback": nlu.Readback, "none": "",
}

// classified receives what a message means. ok is false if nothing waits for it: it is unknown, or settled (lock held).
func (b *Bridge) classified(o Order) (v Verdict, ok bool) {
	i := slices.IndexFunc(b.waits, func(u *utterance) bool { return u.id == o.ID && !u.ready })
	if i < 0 {
		return v, false
	}
	u := b.waits[i]
	var r *desk.Reading // nothing was found: ATC decides by itself
	if o.Act != "" {
		r = &desk.Reading{Act: readings[o.Act], Sure: o.Sure}
		if slices.ContainsFunc(u.offer, func(c desk.Choice) bool { return c.ID == o.Intent }) {
			r.Intent = o.Intent
		}
	}
	log.Printf("bridge: a message was read, sure %t", o.Sure)
	b.settle(u, r)
	for _, c := range b.calls {
		if c.id == o.ID {
			return c.verdict, true
		}
	}
	return Verdict{V: BridgeVersion, Taken: true, Heard: true, By: u.by}, true
}

// settle notes what a message means, nil if nobody tells, and gives to ATC those whose turn has come (lock held).
func (b *Bridge) settle(u *utterance, r *desk.Reading) {
	u.read, u.ready = r, true
	for len(b.waits) > 0 && b.waits[0].ready {
		x := b.waits[0]
		b.waits = b.waits[1:]
		why := b.give(x)
		for i := range b.calls {
			if c := &b.calls[i]; c.id == x.id {
				c.verdict.Classify, c.verdict.Heard, c.verdict.Why = nil, why == "", why
			}
		}
	}
}

// flush gives to ATC all the messages that wait for their meaning (lock held).
func (b *Bridge) flush() {
	for len(b.waits) > 0 {
		u := b.waits[0]
		b.settle(u, u.read)
	}
}

// give hands a message to the controllers, and tells why nobody received it, if so (lock held).
func (b *Bridge) give(u *utterance) string {
	if u.epoch != b.Epoch {
		return "message reçu trop tard. Redis-le" // the session has changed
	}
	b.Last = core.Attempt{Press: u.from}
	if u.why != "" {
		b.Add("moi", u.text, "")
		b.Log[len(b.Log)-1].Lost, b.Last.Heard, b.Last.Why = u.why, u.text, u.why
		b.Voices.noRecipient(u.why)
		return u.why
	}
	if !b.Alone() {
		on, mine := b.Voices.Sharing.HostSaid(u.text, u.tuned)
		if u.tuned, u.check = on, len(on) > 0; !mine {
			return ""
		}
	}
	note := ""
	if u.check {
		note = station.Mhz(u.tuned)
	}
	b.E.Began, b.E.Read = u.from, u.read
	return b.Voices.heard(u.text, note, u.tuned, u.check, u.voice.measured(u))
}
