package multi

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Base is the key of a player who would be alone in their aircraft.
func (s *Shared) Base(p srs.Peer) string {
	if s.Grp != nil {
		return p.ClientGuid
	}
	return traffic.PilotKey(p.Name)
}

// withHost tells whether another player is in the host's aircraft (lock held).
func (s *Shared) withHost(p srs.Peer) bool {
	u := planeOf(p)
	return u > 0 && u == s.A.ownPlane() && (s.Grp != nil || !s.A.isHost(p))
}

// Key is the key of a player's seat: their own, or their crew's.
func (s *Shared) Key(p srs.Peer) string {
	k, u := s.Base(p), planeOf(p)
	if u == 0 {
		return k
	}
	if s.withHost(p) {
		for n, x := range s.Seats {
			if x.Host {
				return n
			}
		}
	}
	if x := s.Seats[k]; x != nil && (x.Host || x.Unit == u) || s.Grp == nil && s.A.isHost(p) {
		return k
	}
	for n, x := range s.Seats {
		if !x.Host && x.Unit == u {
			return n
		}
	}
	return k
}

// crewOf lists the other players sitting in a player's aircraft, pilot first.
func (s *Shared) crewOf(p srs.Peer) (l []srs.Peer) {
	if u := planeOf(p); u > 0 {
		for _, q := range s.Peers() {
			if planeOf(q) == u && s.Base(q) != s.Base(p) {
				l = append(l, q)
			}
		}
	}
	slices.SortStableFunc(l, func(a, b srs.Peer) int { return a.Seat - b.Seat })
	return
}

// CrewTick keeps the crews up to date: whoever gets in joins the aircraft's seat,
// whoever gets out leaves it to those who stay (lock held).
func (s *Shared) CrewTick(peers []srs.Peer, now time.Time) {
	s.A.E.Tr.Crew = s.A.Aboard
	s.findHost(peers)
	s.leaveSeats(peers)
	s.joinSeats(peers, now)
	for _, x := range s.Seats {
		s.nameCrew(x)
	}
}

// findHost gives the host's seat their name when they have just arrived on SRS (lock held).
func (s *Shared) findHost(peers []srs.Peer) {
	x := s.Seats[srs.HostKey]
	if x == nil || s.Grp != nil {
		return
	}
	for _, p := range peers {
		if s.A.isHost(p) {
			delete(s.Seats, srs.HostKey)
			if s.Seats[s.Base(p)] == nil {
				s.Seats[s.Base(p)] = x
			}
			break
		}
	}
}

// leaveSeats empties the crews, and passes the seat of a player who got out to another one
// in the same aircraft (lock held).
func (s *Shared) leaveSeats(peers []srs.Peer) {
	by := map[string]srs.Peer{}
	for _, p := range peers {
		by[s.Base(p)] = p
	}
	for k, x := range s.Seats {
		x.Mates = nil
		p, here := by[k]
		if x.Host || x.Unit == 0 || here && planeOf(p) == x.Unit {
			continue
		}
		next := s.nextInCrew(x, peers)
		if next == nil {
			x.Unit = 0
			continue
		}
		if y := s.Seats[s.Base(*next)]; y != nil && (y.Host || y.Unit == x.Unit) {
			x.Unit = 0
			continue
		}
		delete(s.Seats, k)
		s.Seats[s.Base(*next)], x.Peer = x, *next
	}
}

// nextInCrew finds who sits in the front-most place of the seat's aircraft (lock held).
func (s *Shared) nextInCrew(x *Seat, peers []srs.Peer) (next *srs.Peer) {
	for _, q := range peers {
		if planeOf(q) == x.Unit && !s.withHost(q) && (next == nil || q.Seat < next.Seat) {
			next = &q
		}
	}
	return
}

// joinSeats puts each player in the seat of their aircraft (lock held).
func (s *Shared) joinSeats(peers []srs.Peer, now time.Time) {
	for _, p := range peers {
		k, b := s.Key(p), s.Base(p)
		x := s.Seats[k]
		if x == nil {
			continue
		}
		x.Talked = later(x.Talked, now.Add(config.Multi.NoTalk))
		if k == b {
			x.Peer, x.Unit = p, planeOf(p)
			continue
		}
		x.Mates = append(x.Mates, p)
		if y := s.Seats[b]; y != nil && y != x && !y.Host {
			delete(s.Seats, b)
		}
	}
}

// nameCrew gives the names of the crew to the seat's ATC (lock held).
func (s *Shared) nameCrew(x *Seat) {
	if me := s.pilot(x); me != nil {
		me.Crew = nil
		for _, p := range x.Mates {
			for _, n := range seatNames(p.Name) {
				if n != "station" && !slices.Contains(me.Crew, n) {
					me.Crew = append(me.Crew, n)
				}
			}
		}
	}
	if e := s.engine(x); e != nil {
		var l []string
		for _, p := range x.Mates {
			l = append(l, p.Name)
		}
		if x.Host {
			l = append(l, s.A.Aboard...)
		}
		e.Tr.Crew = l
	}
}

// ears lists the ATC frequencies tuned in the aircraft.
func (s *Shared) ears(x *Seat) (l []srs.Tuning) {
	for _, p := range x.All() {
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
	a := s.A
	a.LogLine("joueur", text, p.Name+" · "+note)
	n := a.N
	teach, miss, doubt := a.E.Teach, a.E.Miss, a.E.Doubt
	a.E.Teach, a.E.Miss = func(*model.Pilot, string, string, string, int) {}, func(*model.Pilot, string, string) {}
	a.E.Doubt = nil // their words do not leave this PC without their agreement
	a.E.ByCrew = true
	defer func() { a.E.Teach, a.E.Miss, a.E.Doubt, a.E.ByCrew = teach, miss, doubt, false }()
	a.Above.Transmit(text, l, on)
	for _, x := range a.Log {
		if x.N == n {
			why = x.Lost
		}
	}
	return
}

// Seat returns a player's seat, creating it on the first message (lock held).
func (s *Shared) Seat(peer srs.Peer) *Seat {
	k := s.Key(peer)
	if x := s.Seats[k]; x != nil {
		if peer.ClientGuid != "" && k == s.Base(peer) {
			x.Peer, x.Unit = peer, planeOf(peer)
		} else if !slices.ContainsFunc(x.All(), func(p srs.Peer) bool { return s.Base(p) == s.Base(peer) }) {
			x.Mates = append(x.Mates, peer)
		}
		return x
	}
	if s.withHost(peer) { // in the host's aircraft, and has not spoken yet
		x := s.HostSeat()
		if h := s.Key(x.Peer); s.Seats[h] != x {
			s.Seats[srs.HostKey] = x
		}
		x.Mates = append(x.Mates, peer)
		return x
	}
	x := &Seat{Peer: peer, Unit: planeOf(peer), Mates: s.crewOf(peer)}
	s.Seats[k] = x
	a := s.A
	x.Host = s.Grp == nil && a.isHost(peer)
	if x.Host {
		return x
	}
	f := a.E.F
	for _, w := range s.world {
		if x.is(w.o) {
			f, _ = geo.NearestMap(w.o.Lat, w.o.Lon, a.E.Theatre.Map, a.E.F.Map)
		}
	}
	e := atc.Open(f, s.seatPorts(x))
	x.Eng = e
	e.Share(a.E)
	n := seatNames(peer.Name)
	for _, p := range x.Mates { // a real callsign, if there is one on board
		if l := seatNames(p.Name); !strings.ContainsAny(n[0], "0123456789") && strings.ContainsAny(l[0], "0123456789") {
			n = append(l[:1:1], n...)
		}
	}
	if s.Grp != nil {
		if c := s.groupCall(peer.ClientGuid); c != "" {
			n = append([]string{c}, n...)
		}
	}
	e.Pilot("own", n[0]).Names = n
	e.Tr.SeesOthers = true
	e.Tr.OwnPilot = peer.Name
	for _, w := range s.world {
		s.feed(x, w.o, w.at)
	}
	for _, w := range s.ships {
		e.Tr.PutShip(w.o, w.at)
	}
	return x
}

// seatPorts is how the engine of a seat speaks to its player.
func (s *Shared) seatPorts(x *Seat) desk.Ports {
	p := desk.Ports{Out: func(p *model.Pilot, text string) {
		if !s.A.Above.Propose(x, x.Eng, p, text) {
			s.Say(x, p, text)
		}
	}}
	if s.Grp != nil {
		p.Lost = func(p *model.Pilot) {
			s.cast(srs.GroupMsg{T: srs.SaidNote, To: x.Peer.ClientGuid, Text: x.Eng.Station(p, p.Svc) + " t'a répondu, mais tu es " + desk.TooFar})
		}
	}
	return p
}

// HostSeat is the seat of the player on this PC (lock held).
func (s *Shared) HostSeat() *Seat {
	for _, x := range s.Seats {
		if x.Host {
			return x
		}
	}
	for _, p := range s.Net.Peers() {
		if s.Grp == nil && s.A.isHost(p) { // with friends, the player's SRS client does not count
			return s.Seat(p)
		}
	}
	return &Seat{Host: true, Peer: srs.Peer{Name: s.A.Player}}
}
