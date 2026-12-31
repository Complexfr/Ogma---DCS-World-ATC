package app

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Shared mode: one ATC for all the players of an SRS server. Each player has their
// own engine, which sees the others as traffic. Only the host runs Ogma.

type seat struct {
	peer   srs.Peer
	id     string // aircraft identifier in DCS, once found
	eng    *atc.Engine
	unit   uint32     // aircraft number in DCS
	mates  []srs.Peer // other players in the same aircraft
	host   bool       // the player on this PC: their engine is the window's
	on     srs.Tuning // last frequency used
	talked time.Time
	chat   string // identifier in the game chat
	chatAt time.Time
	missed time.Time
}

type seenObs struct {
	o    traffic.Obs
	at   time.Time
	link bool // position given by another Ogma
}

type atisRun struct {
	busy bool
	next time.Time
}

type Shared struct {
	verTold map[string]bool // Ogmas of another version already reported
	a       *App
	net     *srs.Net
	seats   map[string]*seat
	world   map[string]seenObs
	ships   map[string]seenObs
	in      chan srs.Talk
	voice   sync.Mutex
	atis    map[*geo.Airfield]*atc.Engine
	runs    map[srs.Tuning]*atisRun

	vote   srs.Election
	told   string        // last controller announced
	shared int           // aircraft known by the other Ogmas
	grp    *srs.Friends  // with friends mode, nil in Shared
	talks  []*model.Talk // exchanges of the other aircraft, to be transmitted
}

// setShared opens or closes Shared mode according to the settings (lock held).
func (a *App) setShared() {
	if a.sh != nil {
		a.sh.net.Close()
		a.sh = nil
	}
	if !a.cfg.Shared {
		return
	}
	s := &Shared{a: a, seats: map[string]*seat{}, world: map[string]seenObs{}, ships: map[string]seenObs{}, in: make(chan srs.Talk, 20), atis: map[*geo.Airfield]*atc.Engine{}, runs: map[srs.Tuning]*atisRun{}}
	if a.cfg.Group {
		g, err := srs.NewGroup(a.cfg.GroupCode)
		if err != nil || !srs.GroupReady(a.cfg.GroupCode) {
			return
		}
		at := a.cfg.SrsAddr
		if a.cfg.GroupAddr != "" {
			at = a.cfg.GroupAddr
		}
		s.grp = g
		s.net = srs.NewGroupNet(at)
		a.sh = s
		go s.groupLoop()
		return
	}
	s.net = srs.NewNet(a.cfg.SrsAddr, func(t srs.Talk) {
		select {
		case s.in <- t:
		default:
		}
	})
	a.sh = s
	go func() {
		for {
			select {
			case <-s.net.Stop:
				return
			case t := <-s.in:
				s.hear(t)
			}
		}
	}()
}

func (s *Shared) engine(x *seat) *atc.Engine {
	if x.host {
		return s.a.e
	}
	return x.eng
}

func (s *Shared) pilot(x *seat) *model.Pilot {
	if x.host {
		return s.a.own()
	}
	return x.eng.Pilots["own"]
}

func (x *seat) is(o traffic.Obs) bool {
	if i := x.peer.RadioInfo; i != nil && i.UnitID > 0 && o.ID == "x"+phrase.Itoa(i.UnitID) {
		return true
	}
	return o.Pilot != "" && slices.ContainsFunc(x.all(), func(p srs.Peer) bool { return traffic.PilotKey(o.Pilot) == traffic.PilotKey(p.Name) })
}

// names extracts the accepted callsigns from the nickname: "Viper 1-1 | Bob" has two.
func seatNames(name string) []string {
	var l []string
	for _, x := range append([]string{name}, strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("|/,;", r) })...) {
		if n := phrase.RadioName(x); len(n) > 2 && !slices.Contains(l, n) {
			l = append(l, n)
		}
	}
	if len(l) == 0 {
		l = []string{"station"}
	}
	// "Viper 2-1" before "Bob": ATC answers with a callsign.
	slices.SortStableFunc(l, func(a, b string) int {
		num := func(s string) int { return map[bool]int{true: 0, false: 1}[strings.ContainsAny(s, "0123456789")] }
		return num(a) - num(b)
	})
	return l
}

// seat returns a player's seat, creating it on the first message (lock held).
func (s *Shared) seat(peer srs.Peer) *seat {
	k := s.key(peer)
	if x := s.seats[k]; x != nil {
		if peer.ClientGuid != "" && k == s.base(peer) {
			x.peer, x.unit = peer, planeOf(peer)
		} else if !slices.ContainsFunc(x.all(), func(p srs.Peer) bool { return s.base(p) == s.base(peer) }) {
			x.mates = append(x.mates, peer)
		}
		return x
	}
	if s.withHost(peer) { // in the host's aircraft, and has not spoken yet
		x := s.hostSeat()
		if h := s.key(x.peer); s.seats[h] != x {
			s.seats[srs.HostKey] = x
		}
		x.mates = append(x.mates, peer)
		return x
	}
	x := &seat{peer: peer, unit: planeOf(peer), mates: s.crewOf(peer)}
	s.seats[k] = x
	a := s.a
	x.host = s.grp == nil && a.isHost(peer)
	if x.host {
		return x
	}
	f := a.e.F
	for _, w := range s.world {
		if x.is(w.o) {
			f, _ = geo.NearestMap(w.o.Lat, w.o.Lon, a.e.Theatre.Map, a.e.F.Map)
		}
	}
	e := atc.New(f)
	x.eng = e
	n := seatNames(peer.Name)
	for _, p := range x.mates { // a real callsign, if there is one on board
		if l := seatNames(p.Name); !strings.ContainsAny(n[0], "0123456789") && strings.ContainsAny(l[0], "0123456789") {
			n = append(l[:1:1], n...)
		}
	}
	if s.grp != nil {
		if c := s.groupCall(peer.ClientGuid); c != "" {
			n = append([]string{c}, n...)
		}
		e.Range = a.cfg.Range
		e.Lost = func(p *model.Pilot) {
			s.cast(srs.GroupMsg{T: srs.SaidNote, To: x.peer.ClientGuid, Text: e.Station(p, p.Svc) + " t'a répondu, mais tu es " + desk.TooFar})
		}
	}
	e.Pilot("own", n[0]).Names = n
	e.Out = func(p *model.Pilot, text string) {
		if !a.propose(x, e, p, text) {
			s.say(x, p, text)
		}
	}
	e.Tr.SeesOthers = true
	e.Tr.OwnPilot = peer.Name
	s.weather(e)
	for _, w := range s.world {
		s.feed(x, w.o, w.at)
	}
	for _, w := range s.ships {
		e.Tr.PutShip(w.o, w.at)
	}
	return x
}

// isHost recognises the player sitting at this PC.
func (a *App) isHost(p srs.Peer) bool {
	named := func(p srs.Peer) bool {
		k := traffic.PilotKey(p.Name)
		return k != "" && (k == traffic.PilotKey(a.player) || k == traffic.PilotKey(a.cfg.Pilot))
	}
	if named(p) {
		return true
	}
	if u := planeOf(p); u == 0 || u != a.ownPlane() {
		return false
	}
	// In my aircraft under another name: it is me, unless SRS has already found me
	// elsewhere, or DCS sees someone else in it.
	k := traffic.PilotKey(p.Name)
	return !slices.ContainsFunc(a.aboard, func(n string) bool { return traffic.PilotKey(n) == k }) && (a.sh == nil || !slices.ContainsFunc(a.sh.net.Peers(), named))
}

func (s *Shared) feed(x *seat, o traffic.Obs, at time.Time) {
	if x.is(o) {
		x.eng.Tr.SetOwn(o, at)
		return
	}
	x.eng.Tr.Put(o, at)
}

// put distributes a position received from DCS to all players (lock held).
func (s *Shared) put(o traffic.Obs, now time.Time, ship bool) {
	if ship {
		s.ships[o.ID] = seenObs{o: o, at: now}
	} else {
		s.world[o.ID] = seenObs{o: o, at: now}
	}
	for _, x := range s.seats {
		if x.host {
			continue
		}
		if ship {
			x.eng.Tr.PutShip(o, now)
		} else {
			s.feed(x, o, now)
		}
	}
}

// weather copies the wind and pressure known by the host.
func (s *Shared) weather(e *atc.Engine) {
	m := s.a.e
	e.Tasks.Missions, e.Slips, e.Relief = m.Tasks.Missions, m.Slips, m.Relief
	e.Surprises.Surprise, e.Surprises.Often, e.Camp = m.Surprises.Surprise, m.Surprises.Often, m.Camp
	e.French, e.Zones.NoFly, e.Air, e.Ranges.Book, e.Codes.Auth = m.French, m.Zones.NoFly, m.Air, m.Ranges.Book, m.Codes.Auth
	e.Wx, e.Presets, e.Guest = m.Wx, m.Presets, true
	e.Awacs = m.Awacs
	e.InHg, e.HPa = m.InHg, m.HPa
	e.WindOK, e.WindKt, e.QNH, e.TOD, e.TODAt = m.WindOK, m.WindKt, m.QNH, m.TOD, m.TODAt
	e.WindDir = geo.Norm360(m.WindDir + m.F.GridVar - e.F.GridVar)
}

// atcFreq tells whether a frequency belongs to ATC on this theatre.
func atcFreq(e *atc.Engine, mhz float64) bool {
	m := e.F.Map
	near := func(l []float64) bool {
		return slices.ContainsFunc(l, func(x float64) bool { return math.Abs(x-mhz) < 0.012 })
	}
	for _, z := range geo.Zones {
		if z.Map == m && (near(z.FreqC) || near(e.ZoneFreqs(z, station.Military))) {
			return true
		}
	}
	for svc := range geo.SideFreqs[m] {
		if near(e.StationFreqs(svc)) {
			return true
		}
	}
	for _, f := range geo.Fields {
		if f.Map == m && (near(f.Freqs(station.Tower)) || near(f.Freqs(station.Ground)) || near(f.Freqs(station.Approach)) || near(f.AtisFreqs())) {
			return true
		}
	}
	return false
}

func atisField(m string, mhz float64, near *geo.Airfield) *geo.Airfield {
	try := func(f *geo.Airfield) bool {
		return f.Map == m && slices.ContainsFunc(f.AtisFreqs(), func(x float64) bool { return math.Abs(x-mhz) < 0.012 })
	}
	if near != nil && try(near) {
		return near
	}
	for _, f := range geo.Fields {
		if try(f) {
			return f
		}
	}
	return nil
}

// hear understands a voice message and passes it to the player's engine.
func (s *Shared) hear(t srs.Talk) {
	a := s.a
	a.mu.Lock()
	if !s.active() {
		a.mu.Unlock()
		return
	}
	rec := a.rec
	var l []float64
	on := srs.Tuning{}
	for _, x := range t.On {
		if x.Mod <= 1 && atcFreq(s.a.e, x.MHz()) {
			l = append(l, x.MHz())
			if on.Hz == 0 {
				on = x
			}
		}
	}
	var from *srs.Peer
	for _, p := range s.net.Peers() {
		if p.ClientGuid == t.Guid && len(l) > 0 {
			from = &p
			// Out of range or on the ATIS, nobody is listening: do not transcribe anything.
			x := s.seat(p)
			s.remap(x, l)
			if len(s.engine(x).Listeners(l)) == 0 {
				from = nil
			}
		}
	}
	a.mu.Unlock()
	if from == nil || rec == nil || len(t.Pcm) < srs.Rate*6/10 {
		return // not for ATC: nothing is transcribed or kept
	}
	start := time.Now()
	text := strings.TrimSpace(rec.Raw(t.Pcm, srs.Rate))
	if text == "" {
		return
	}
	note := fmt.Sprintf("%.1f s · %s", time.Since(start).Seconds(), station.Mhz(l))
	meta := analysis.MeasureVoice(t.Pcm, srs.Rate, t.At)
	s.message(*from, text, note, l, on, "", &meta)
}

// message handles what a player said or wrote.
func (s *Shared) message(p srs.Peer, text, note string, l []float64, on srs.Tuning, chat string, m *analysis.VoiceMeta) {
	a := s.a
	a.mu.Lock()
	if !s.active() {
		a.mu.Unlock()
		return
	}
	if x := s.seat(p); x.host && s.withHost(p) {
		defer a.mu.Unlock()
		s.used(x, on, chat)
		s.crewSaid(p, text, note, l, len(l) > 0)
		return
	} else if x.host {
		said := a.controlSaid(text, l)
		s.used(x, on, chat)
		a.mu.Unlock()
		if !said {
			a.hearVoice(text, note, l, len(l) > 0, m)
		}
		return
	}
	defer a.mu.Unlock()
	s.said(p, text, note, l, on, chat, m)
}

// used remembers where a player has just spoken from.
func (s *Shared) used(x *seat, on srs.Tuning, chat string) {
	x.talked = time.Now()
	if on.Hz > 0 {
		x.on = on
	}
	if chat != "" {
		x.chat, x.chatAt = chat, time.Now()
	}
}

// remap puts a player on the right map based on their frequency. The map found
// applies to everyone (lock held).
func (s *Shared) remap(x *seat, l []float64) {
	a := s.a
	if x.host {
		a.remap(l)
		return
	}
	if x.eng.Remap(l) && !a.e.Theatre.Sure && a.cfg.Source == "dcs" && a.cfg.Field == "" {
		a.e.Theatre = x.eng.Theatre
		if a.e.Vectors.Follow() {
			a.fieldChanged()
		}
	}
}

// said passes what a player said to their engine; why tells why nobody received it
// (lock held).
func (s *Shared) said(p srs.Peer, text, note string, l []float64, on srs.Tuning, chat string, m *analysis.VoiceMeta) (why string) {
	a, x := s.a, s.seat(p)
	s.used(x, on, chat)
	if x.host {
		return s.crewSaid(p, text, note, l, len(l) > 0)
	}
	a.logLine("joueur", text, p.Name+" · "+note)
	s.remap(x, l)
	e, me := x.eng, x.eng.Pilots["own"]
	text = e.English(text)
	if c := desk.LearnCall(text); c != "" && !slices.Contains(me.Names, c) {
		me.Names = append(slices.Clip(me.Names[:min(len(me.Names), 5)]), c)
	}
	if len(l) > 0 {
		k := len(a.log) - 1
		why = e.Receive(me, text, l)
		if k < len(a.log) {
			a.log[k].Lost = why
		}
		return
	}
	if svc := e.Addressed(text); svc != "" {
		return e.HearSide(svc, text)
	}
	me.Svc = ""
	e.Hear(me, text)
	return
}

// chat handles a game chat message written by another player.
func (s *Shared) chat(name, id, text string) {
	if s.grp != nil {
		return // each friend has their own Ogma, the other players are not listened to
	}
	p := srs.Peer{Name: name}
	var l []float64
	for _, x := range s.net.Peers() {
		if traffic.PilotKey(x.Name) == traffic.PilotKey(name) {
			p = x
			for _, t := range s.tuned(x) {
				l = append(l, t.MHz())
			}
		}
	}
	s.message(p, text, "chat du jeu", l, srs.Tuning{}, id, nil)
}

// groupLoop handles the group's messages as soon as they arrive.
func (s *Shared) groupLoop() {
	for {
		select {
		case <-s.net.Stop:
			return
		case <-s.net.Kick:
			s.a.mu.Lock()
			if s.a.sh == s {
				s.groupRead()
			}
			s.a.mu.Unlock()
		}
	}
}

// tuned lists the ATC frequencies set on a player's radios.
func (s *Shared) tuned(p srs.Peer) (l []srs.Tuning) {
	if p.RadioInfo == nil {
		return nil
	}
	for _, r := range p.RadioInfo.Radios {
		if t := (srs.Tuning{Hz: r.Freq, Mod: r.Mod}); r.Freq > 1e6 && r.Mod <= 1 && atcFreq(s.a.e, t.MHz()) && !slices.Contains(l, t) {
			l = append(l, t)
		}
	}
	return
}

// say transmits the ATC reply to a player (lock held).
func (s *Shared) say(x *seat, p *model.Pilot, text string) {
	if s.grp != nil {
		s.groupSay(x, p, text)
		return
	}
	a, e := s.a, s.engine(x)
	if !x.host {
		a.logLine("atc", text, "à "+x.peer.Name)
	}
	if x.chat != "" && time.Since(x.chatAt) < 30*time.Second {
		dcs.ChatBack(x.chat, text)
	}
	fs := e.SvcFreqs(p)
	in := func(t srs.Tuning) bool {
		return slices.ContainsFunc(fs, func(v float64) bool { return math.Abs(v-t.MHz()) < 0.012 })
	}
	on, l := srs.Tuning{}, s.ears(x)
	switch i := slices.IndexFunc(l, in); {
	case in(x.on) && (len(l) == 0 || slices.Contains(l, x.on)):
		on = x.on
	case i >= 0:
		on = l[i]
	case x.on.Hz > 0 && in(x.on):
		on = x.on
	default:
		if now := time.Now(); x.chat == "" && now.Sub(x.missed) > 30*time.Second {
			x.missed = now
			a.logLine("info", x.peer.Name+" n'écoute pas "+e.Station(p, p.Svc)+", "+desk.SvcFreq(e.State, p)+".", "")
		}
		return
	}
	s.speak(x.peer.Coalition, on, text, e.Banter.VoiceOf(p), func() {
		if p.LastAt = time.Now(); x.host {
			a.spoke(p)
		}
	})
}

// speak queues a message on a frequency. done runs with the lock held.
func (s *Shared) speak(side int, on srs.Tuning, text string, who int, done func()) {
	a := s.a
	s.net.Say(side, on, func() []float32 {
		a.mu.Lock()
		syn, speed := a.syn, float32(a.cfg.Speed)
		a.mu.Unlock()
		if syn == nil {
			return nil
		}
		s.voice.Lock()
		defer s.voice.Unlock()
		pcm, rate := syn.Speak(text, who, speed)
		return voice.Resample(pcm, rate, srs.Rate)
	}, func() {
		a.mu.Lock()
		done()
		a.mu.Unlock()
	})
}

// tick keeps the engines running, once a second (lock held).
func (s *Shared) tick(now time.Time) {
	a := s.a
	s.linkTick(now)
	peers := s.peers()
	if !s.active() {
		peers = nil // another one is controlling: no radio listened to
	}
	s.crewTick(peers, now)
	want := map[int][]srs.Tuning{}
	atis := map[srs.Tuning]int{}
	for _, p := range peers {
		for _, t := range s.tuned(p) {
			if !slices.Contains(want[p.Coalition], t) {
				want[p.Coalition] = append(want[p.Coalition], t)
			}
			if atisField(a.e.F.Map, t.MHz(), nil) != nil {
				atis[t] = p.Coalition
			}
		}
	}
	for _, l := range want {
		sort.Slice(l, func(i, j int) bool { return l[i].Hz < l[j].Hz || l[i].Hz == l[j].Hz && l[i].Mod < l[j].Mod })
	}
	if s.grp == nil {
		s.net.Listen(want)
	} else {
		clear(atis) // everyone hears it from their own Ogma
	}
	for id, w := range s.world {
		if now.Sub(w.at) > 15*time.Second {
			delete(s.world, id)
		}
	}
	for id, w := range s.ships {
		if now.Sub(w.at) > 30*time.Second {
			delete(s.ships, id)
		}
	}
	// Ogma on a server without a pilot: the theatre comes from the first player seen.
	if a.e.Tr.Own == nil && a.cfg.Source == "dcs" && a.cfg.Field == "" {
		for _, w := range s.world {
			if f, d := geo.NearestMap(w.o.Lat, w.o.Lon, a.e.Theatre.Map, a.e.F.Map); f.Map != a.e.F.Map && d < 200*geo.Nm {
				a.e.SetField(f)
			}
			break
		}
	}
	var all []*desk.State
	for k, x := range s.seats {
		if now.Sub(x.talked) > 20*time.Minute {
			delete(s.seats, k)
			continue
		}
		all = append(all, s.engine(x).State)
	}
	a.e.Peers = nil
	for _, x := range s.seats {
		e := s.engine(x)
		e.Peers, e.Slotter.Slots = all, s.a.cfg.Slots
		s.iaSeat(x, e)
		if i := x.iff(); i != nil && e.Regimes.WantXP() {
			code := i.Mode3
			if i.Status == 0 {
				code = -1
			}
			e.Regimes.SetXP(code, i.Status == 2)
		}
		if x.host {
			continue
		}
		s.weather(e)
		e.Plans.Plan = model.FlightPlan{}
		if f := a.plans.planOf(e.F.Map, x.named(e.Pilots["own"])); f != nil {
			e.Plans.Plan = a.enginePlan(f)
		}
		e.Tick()
		if a.e.Theatre.Sure { // everyone flies on the same map
			e.Theatre = a.e.Theatre
		} else if a.e.Tr.Own != nil {
			e.Theatre = geo.Theatre{Map: a.e.F.Map}
		}
		e.Vectors.Follow()
	}
	s.airTalk(now)
	for t, side := range atis {
		s.atisOn(t, side, now)
	}
}

// iaSeat lets a player's ATC command the game's AI aircraft, when the game runs on
// this PC (lock held). airTalk makes the exchange heard.
func (s *Shared) iaSeat(x *seat, e *atc.Engine) {
	e.Order, e.Human = nil, nil
	if s.active() && s.a.iaMay() {
		e.Order = iaSend
		e.Human = func(t *traffic.Track) bool {
			return slices.ContainsFunc(s.net.Peers(), func(p srs.Peer) bool { return (&seat{peer: p}).is(traffic.Obs{ID: t.ID, Pilot: t.Pilot}) })
		}
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// atisOn reads the ATIS in a loop as long as a player is listening to it.
func (s *Shared) atisOn(t srs.Tuning, side int, now time.Time) {
	r := s.runs[t]
	if r == nil {
		r = &atisRun{}
		s.runs[t] = r
	}
	if r.busy || now.Before(r.next) || s.a.syn == nil {
		return
	}
	f := atisField(s.a.e.F.Map, t.MHz(), s.a.e.F)
	e := s.a.e
	if f.Main() != e.F.Main() {
		if e = s.atis[f]; e == nil {
			e = atc.New(f)
			s.atis[f] = e
		}
		s.weather(e)
	}
	_, text := e.CurrentAtis()
	r.busy = true
	s.speak(side, t, text, e.Banter.VoiceOf(&model.Pilot{Svc: "atis"}), func() { r.busy, r.next = false, time.Now().Add(4*time.Second) })
}

// view describes Shared mode for the window (lock held).
func (s *Shared) view() map[string]any {
	ok, err := s.net.State()
	type pl struct {
		Name string `json:"name"`
		On   string `json:"on"`             // stations listening to their radios
		Seen bool   `json:"seen"`           // aircraft found in DCS
		Hot  bool   `json:"hot"`            // in contact
		With string `json:"with,omitempty"` // same aircraft as
	}
	l := []pl{}
	for _, p := range s.peers() {
		v := pl{Name: p.Name}
		var st []string
		e := s.a.e
		x := s.seats[s.key(p)]
		if x != nil {
			v.Hot = true
			if s.base(p) != s.base(x.peer) {
				if v.With = x.peer.Name; x.host {
					v.With = s.a.player
				}
			}
			e = s.engine(x)
			v.Seen = e.Tr.Own != nil
		} else {
			y := &seat{peer: p}
			for _, w := range s.world {
				v.Seen = v.Seen || y.is(w.o)
			}
			v.Seen = v.Seen || s.a.isHost(p) && s.a.e.Tr.Own != nil
		}
		for _, t := range s.tuned(p) {
			for _, h := range e.Listeners([]float64{t.MHz()}) {
				st = append(st, e.HeardName(h))
				break
			}
		}
		v.On = strings.Join(st, ", ")
		l = append(l, v)
	}
	return map[string]any{"ok": ok, "err": err, "players": l, "slots": s.slots(), "link": s.linkView(), "group": s.grp != nil}
}

func (a *App) sharedView() any {
	if a.sh == nil {
		if a.cfg.Group && !srs.GroupReady(a.cfg.GroupCode) {
			return map[string]any{"code": true}
		}
		if a.srsJoin {
			return map[string]any{"wait": true}
		}
		return nil
	}
	v := a.sh.view()
	if a.cfg.Group && a.cfg.GroupAddr != "" {
		return v
	}
	v["at"] = a.cfg.SrsAddr
	if a.srsAt != "" && a.srsAt != a.cfg.SrsAddr && !a.cfg.SrsManual {
		v["other"] = a.srsAt
	}
	return v
}

// hostSeat is the seat of the player on this PC (lock held).
func (s *Shared) hostSeat() *seat {
	for _, x := range s.seats {
		if x.host {
			return x
		}
	}
	for _, p := range s.net.Peers() {
		if s.grp == nil && s.a.isHost(p) { // with friends, the player's SRS client does not count
			return s.seat(p)
		}
	}
	return &seat{host: true, peer: srs.Peer{Name: s.a.player}}
}
