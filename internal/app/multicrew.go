package app

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/traffic"
)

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
func (a *App) ownPlane() (n uint32) {
	if a.e.Tr.Own == nil || a.cfg.Source != "dcs" || a.ownID == "" {
		return 0
	}
	for _, c := range a.ownID {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + uint32(c-'0')
	}
	return n
}

// base is the key of a player who would be alone in their aircraft.
func (s *Shared) base(p srs.Peer) string {
	if s.grp != nil {
		return p.ClientGuid
	}
	return traffic.PilotKey(p.Name)
}

// withHost tells whether another player is in the host's aircraft (lock held).
func (s *Shared) withHost(p srs.Peer) bool {
	u := planeOf(p)
	return u > 0 && u == s.a.ownPlane() && (s.grp != nil || !s.a.isHost(p))
}

// key is the key of a player's seat: their own, or their crew's.
func (s *Shared) key(p srs.Peer) string {
	k, u := s.base(p), planeOf(p)
	if u == 0 {
		return k
	}
	if s.withHost(p) {
		for n, x := range s.seats {
			if x.host {
				return n
			}
		}
	}
	if x := s.seats[k]; x != nil && (x.host || x.unit == u) || s.grp == nil && s.a.isHost(p) {
		return k
	}
	for n, x := range s.seats {
		if !x.host && x.unit == u {
			return n
		}
	}
	return k
}

// crewOf lists the other players sitting in a player's aircraft, pilot first.
func (s *Shared) crewOf(p srs.Peer) (l []srs.Peer) {
	if u := planeOf(p); u > 0 {
		for _, q := range s.peers() {
			if planeOf(q) == u && s.base(q) != s.base(p) {
				l = append(l, q)
			}
		}
	}
	slices.SortStableFunc(l, func(a, b srs.Peer) int { return a.Seat - b.Seat })
	return
}

// crewTick keeps the crews up to date: whoever gets in joins the aircraft's seat,
// whoever gets out leaves it to those who stay (lock held).
func (s *Shared) crewTick(peers []srs.Peer, now time.Time) {
	s.a.e.Tr.Crew = s.a.aboard
	if x := s.seats[srs.HostKey]; x != nil && s.grp == nil { // the host has just arrived on SRS
		for _, p := range peers {
			if s.a.isHost(p) {
				delete(s.seats, srs.HostKey)
				if s.seats[s.base(p)] == nil {
					s.seats[s.base(p)] = x
				}
				break
			}
		}
	}
	by := map[string]srs.Peer{}
	for _, p := range peers {
		by[s.base(p)] = p
	}
	for k, x := range s.seats {
		x.mates = nil
		p, here := by[k]
		if x.host || x.unit == 0 || here && planeOf(p) == x.unit {
			continue
		}
		var next *srs.Peer
		for _, q := range peers {
			if planeOf(q) == x.unit && !s.withHost(q) && (next == nil || q.Seat < next.Seat) {
				next = &q
			}
		}
		if next == nil {
			x.unit = 0
			continue
		}
		if y := s.seats[s.base(*next)]; y != nil && (y.host || y.unit == x.unit) {
			x.unit = 0
			continue
		}
		delete(s.seats, k)
		s.seats[s.base(*next)], x.peer = x, *next
	}
	for _, p := range peers {
		k, b := s.key(p), s.base(p)
		x := s.seats[k]
		if x == nil {
			continue
		}
		x.talked = later(x.talked, now.Add(-10*time.Minute))
		if k == b {
			x.peer, x.unit = p, planeOf(p)
			continue
		}
		x.mates = append(x.mates, p)
		if y := s.seats[b]; y != nil && y != x && !y.host {
			delete(s.seats, b)
		}
	}
	for _, x := range s.seats {
		if me := s.pilot(x); me != nil {
			me.Crew = nil
			for _, p := range x.mates {
				for _, n := range seatNames(p.Name) {
					if n != "station" && !slices.Contains(me.Crew, n) {
						me.Crew = append(me.Crew, n)
					}
				}
			}
		}
		if e := s.engine(x); e != nil {
			var l []string
			for _, p := range x.mates {
				l = append(l, p.Name)
			}
			if x.host {
				l = append(l, s.a.aboard...)
			}
			e.Tr.Crew = l
		}
	}
}

// all lists the players of the seat.
func (x *seat) all() []srs.Peer { return append([]srs.Peer{x.peer}, x.mates...) }

// named returns the names under which a flight plan may have been filed.
func (x *seat) named(me *model.Pilot) (l []string) {
	for _, p := range x.all() {
		l = append(l, p.Name)
	}
	return append(append(l, me.Names...), me.Crew...)
}

// iff returns the aircraft's transponder: the first one SRS knows, and the ident
// from any seat.
func (x *seat) iff() (v *srs.SrsIFF) {
	for _, p := range x.all() {
		i := p.RadioInfo
		if i == nil || i.IFF == nil || i.IFF.Control == 2 {
			continue
		}
		if v == nil || i.IFF.Status == 2 {
			v = i.IFF
		}
	}
	return
}

// ears lists the ATC frequencies tuned in the aircraft.
func (s *Shared) ears(x *seat) (l []srs.Tuning) {
	for _, p := range x.all() {
		for _, t := range s.tuned(p) {
			if !slices.Contains(l, t) {
				l = append(l, t)
			}
		}
	}
	return
}

// crewSaid passes to the host's ATC what another member of their crew says: same
// conversation, but nothing is learned from their way of speaking (lock held).
func (s *Shared) crewSaid(p srs.Peer, text, note string, l []float64, on bool) (why string) {
	a := s.a
	a.logLine("joueur", text, p.Name+" · "+note)
	n := a.n
	teach, miss := a.e.Teach, a.e.Miss
	a.e.Teach, a.e.Miss = func(*model.Pilot, string, string, string, int) {}, func(*model.Pilot, string, string) {}
	defer func() { a.e.Teach, a.e.Miss = teach, miss }()
	a.transmit(text, l, on)
	for _, x := range a.log {
		if x.N == n {
			why = x.Lost
		}
	}
	return
}

// onCrew records who shares the player's aircraft, according to DCS (lock held).
func (a *App) onCrew(l []string) {
	l = slices.DeleteFunc(l, func(n string) bool { return strings.TrimSpace(n) == "" })
	if !slices.Equal(l, a.aboard) {
		if len(l) > 0 {
			a.logLine("info", "Dans ton avion : "+strings.Join(l, ", "), "")
		}
		a.aboard = l
	}
	if a.sh == nil {
		a.e.Tr.Crew = l
	}
}
