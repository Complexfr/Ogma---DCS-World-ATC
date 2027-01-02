package multi

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/party"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Sharing opens and closes Shared mode.
type Sharing struct {
	*core.Base
	Reviews   *logs.Reviews
	Field     *cockpit.Field
	Wingmates *cockpit.Wingmates
	Plans     *party.Plans
	Squads    *party.Squads

	Above   deciders
	Joining bool     // waiting for SRS to be connected
	Found   string   // server SRS is connected to
	Sh      *Shared  // nil in Solo mode
	Aboard  []string // other players in the same aircraft, according to DCS
}

// Linked counts the other Ogmas and names the one that controls (lock held).
func (a *Sharing) Linked() (mates int, lead string) {
	if a.Sh == nil {
		return 0, ""
	}
	l, _ := a.Sh.mates(time.Now())
	return len(l), a.Sh.Vote.Lead
}

// Located gives the players whose Ogma sends us their position (lock held).
func (a *Sharing) Located() (names []string, group bool) {
	if a.Sh == nil {
		return nil, false
	}
	return a.Sh.located, a.Sh.Grp != nil
}

// Sharing describes Shared mode for the parts that do not depend on it (lock held).
func (a *Sharing) Sharing() (shared, active, group bool) {
	return a.Sh != nil, a.Sh != nil && a.Sh.Active(), a.Sh != nil && a.Sh.Grp != nil
}

// ---- Loops ------------------------------------------------------------------

// Put stores the position of an aircraft or a ship (lock held).
func (a *Sharing) Put(o traffic.Obs, now time.Time, ship bool) {
	if ship {
		a.E.Tr.PutShip(o, now)
	} else {
		a.E.Tr.Put(o, now)
	}
	if a.Sh != nil {
		a.Sh.Put(o, now, ship)
	}
}

// Multicrew: several players in the same aircraft share one seat, so one engine,
// one callsign, one flight plan and one slot. DCS gives each of them the same
// aircraft number, which SRS relays; SRS uses it for its intercom.

const noPlane = 100_000_000 // numbers SRS gives to anyone not in an aircraft

// planeOf returns the number of a player's aircraft, 0 if they have none.
func planeOf(p srs.Peer) uint32 {
	if i := p.RadioInfo; i != nil && i.UnitID < noPlane {
		return i.UnitID
	}
	return 0
}

// ownPlane is the aircraft number of the player on this PC (lock held).
func (a *Sharing) ownPlane() (n uint32) {
	if a.E.Tr.Own == nil || a.Cfg.Source != "dcs" || a.OwnID == "" {
		return 0
	}
	for _, c := range a.OwnID {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + uint32(c-'0')
	}
	return n
}

// OnCrew records who shares the player's aircraft, according to DCS (lock held).
func (a *Sharing) OnCrew(l []string) {
	l = slices.DeleteFunc(l, func(n string) bool { return strings.TrimSpace(n) == "" })
	if !slices.Equal(l, a.Aboard) {
		if len(l) > 0 {
			a.LogLine("info", "Dans ton avion : "+strings.Join(l, ", "), "")
		}
		a.Aboard = l
	}
	if a.Sh == nil {
		a.E.Tr.Crew = l
	}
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

// deciders is what Shared mode asks of the parts that use it: the person who
// controls, and the ear of the player on this PC.
type deciders interface {
	Controls() bool
	Propose(x *Seat, e *atc.Engine, p *model.Pilot, text string) bool
	Forget()
	ControlSaid(text string, l []float64) bool
	HearVoice(text, note string, tuned []float64, on bool, m *analysis.VoiceMeta)
	Transmit(text string, tuned []float64, on bool)
}

// Leave closes the connection to the SRS server (lock held).
func (a *Sharing) Leave() {
	if a.Sh != nil {
		a.Sh.Net.Close()
		a.Sh = nil
	}
}

// SetShared opens or closes Shared mode according to the settings (lock held).
func (a *Sharing) SetShared() {
	a.Leave()
	if !a.Cfg.Shared || a.Life.Over() {
		return
	}
	s := &Shared{A: a, Seats: map[string]*Seat{}, world: map[string]seenObs{}, ships: map[string]seenObs{}, in: make(chan srs.Talk, 20), atis: map[*geo.Airfield]*atc.Engine{}, runs: map[srs.Tuning]*atisRun{}}
	if a.Cfg.Group {
		g, err := srs.NewGroup(a.Cfg.GroupCode)
		if err != nil || !srs.GroupReady(a.Cfg.GroupCode) {
			return
		}
		at := a.Cfg.SrsAddr
		if a.Cfg.GroupAddr != "" {
			at = a.Cfg.GroupAddr
		}
		s.Grp = g
		s.Net = srs.NewGroupNet(at)
		a.Sh = s
		a.Life.Go(s.groupLoop)
		return
	}
	s.Net = srs.NewNet(a.Cfg.SrsAddr, func(t srs.Talk) {
		select {
		case s.in <- t:
		default:
		}
	})
	a.Sh = s
	a.Life.Go(func() {
		for {
			select {
			case <-s.Net.Stop:
				return
			case t := <-s.in:
				s.hear(t)
			}
		}
	})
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

// isHost recognises the player sitting at this PC.
func (a *Sharing) isHost(p srs.Peer) bool {
	named := func(p srs.Peer) bool {
		k := traffic.PilotKey(p.Name)
		return k != "" && (k == traffic.PilotKey(a.Player) || k == traffic.PilotKey(a.Cfg.Pilot))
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
	return !slices.ContainsFunc(a.Aboard, func(n string) bool { return traffic.PilotKey(n) == k }) && (a.Sh == nil || !slices.ContainsFunc(a.Sh.Net.Peers(), named))
}

// AtcFreq tells whether a frequency belongs to ATC on this theatre.
func AtcFreq(e *atc.Engine, mhz float64) bool {
	m := e.F.Map
	near := func(l []float64) bool {
		return station.On(l, mhz)
	}
	for _, z := range geo.ZonesOn(m) {
		if near(z.FreqC) || near(z.FreqI) || near(e.ZoneFreqs(z, station.Military)) {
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
		return f.Map == m && station.On(f.AtisFreqs(), mhz)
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

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// SharedView is nil when Shared mode is off.
func (a *Sharing) SharedView() *SharedState {
	if a.Sh == nil {
		if a.Cfg.Group && !srs.GroupReady(a.Cfg.GroupCode) {
			return &SharedState{Code: true}
		}
		if a.Joining {
			return &SharedState{Wait: true}
		}
		return nil
	}
	v := a.Sh.View()
	if a.Cfg.Group && a.Cfg.GroupAddr != "" {
		return &SharedState{SharedInfo: v}
	}
	v.At = new(a.Cfg.SrsAddr)
	if a.Found != "" && a.Found != a.Cfg.SrsAddr && !a.Cfg.SrsManual {
		v.Other = a.Found
	}
	return &SharedState{SharedInfo: v}
}

// HostSaid notes that the player of this PC speaks on the frequencies l, or on those of their SRS radios if they
// are not known, and gives them. mine is false if they speak as a controller (lock held).
func (a *Sharing) HostSaid(text string, l []float64) (on []float64, mine bool) {
	s := a.Sh
	if s == nil {
		return l, true
	}
	x := s.HostSeat()
	tunings := s.ears(x)
	if len(l) == 0 {
		for _, t := range tunings {
			l = append(l, t.MHz())
		}
	}
	on = l
	var first srs.Tuning
	if i := slices.IndexFunc(tunings, func(t srs.Tuning) bool { return station.On(l, t.MHz()) }); i >= 0 {
		first = tunings[i]
	}
	s.used(x, first, "")
	return on, !a.Above.ControlSaid(text, l)
}
