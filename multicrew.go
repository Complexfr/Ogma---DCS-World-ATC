package main

import (
	"slices"
	"strings"
	"time"
)

// Multi-équipage : plusieurs joueurs dans le même avion partagent une place, donc
// un moteur, un indicatif, un plan de vol et un créneau. DCS donne à chacun le
// même numéro d'avion, que SRS relaie ; SRS s'en sert pour son interphone.

const noPlane = 100_000_000 // numéros que SRS donne à qui n'est pas dans un avion

// planeOf donne le numéro de l'avion d'un joueur, 0 s'il n'en a pas.
func planeOf(p srsPeer) uint32 {
	if i := p.RadioInfo; i != nil && i.UnitID < noPlane {
		return i.UnitID
	}
	return 0
}

// ownPlane est le numéro de l'avion du joueur de ce PC (verrou tenu).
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

// base est la clé d'un joueur qui serait seul dans son avion.
func (s *Shared) base(p srsPeer) string {
	if s.grp != nil {
		return p.ClientGuid
	}
	return pilotKey(p.Name)
}

// withHost dit si un autre joueur est dans l'avion de l'hôte (verrou tenu).
func (s *Shared) withHost(p srsPeer) bool {
	u := planeOf(p)
	return u > 0 && u == s.a.ownPlane() && (s.grp != nil || !s.a.isHost(p))
}

// key est la clé de la place d'un joueur : la sienne, ou celle de son équipage.
func (s *Shared) key(p srsPeer) string {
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

// crewOf liste les autres joueurs assis dans l'avion d'un joueur, pilote d'abord.
func (s *Shared) crewOf(p srsPeer) (l []srsPeer) {
	if u := planeOf(p); u > 0 {
		for _, q := range s.peers() {
			if planeOf(q) == u && s.base(q) != s.base(p) {
				l = append(l, q)
			}
		}
	}
	slices.SortStableFunc(l, func(a, b srsPeer) int { return a.Seat - b.Seat })
	return
}

// crewTick tient les équipages à jour : qui monte rejoint la place de l'avion, qui
// descend la laisse à ceux qui restent (verrou tenu).
func (s *Shared) crewTick(peers []srsPeer, now time.Time) {
	s.a.e.Tr.Crew = s.a.aboard
	if x := s.seats[hostKey]; x != nil && s.grp == nil { // l'hôte vient d'arriver sur SRS
		for _, p := range peers {
			if s.a.isHost(p) {
				delete(s.seats, hostKey)
				if s.seats[s.base(p)] == nil {
					s.seats[s.base(p)] = x
				}
				break
			}
		}
	}
	by := map[string]srsPeer{}
	for _, p := range peers {
		by[s.base(p)] = p
	}
	for k, x := range s.seats {
		x.mates = nil
		p, here := by[k]
		if x.host || x.unit == 0 || here && planeOf(p) == x.unit {
			continue
		}
		var next *srsPeer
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

// all liste les joueurs de la place.
func (x *seat) all() []srsPeer { return append([]srsPeer{x.peer}, x.mates...) }

// named donne les noms sous lesquels un plan de vol peut avoir été déposé.
func (x *seat) named(me *Pilot) (l []string) {
	for _, p := range x.all() {
		l = append(l, p.Name)
	}
	return append(append(l, me.Names...), me.Crew...)
}

// iff donne le transpondeur de l'avion : le premier que SRS connaît, et l'ident
// de n'importe quel siège.
func (x *seat) iff() (v *srsIFF) {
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

// ears liste les fréquences de l'ATC réglées dans l'avion.
func (s *Shared) ears(x *seat) (l []tuning) {
	for _, p := range x.all() {
		for _, t := range s.tuned(p) {
			if !slices.Contains(l, t) {
				l = append(l, t)
			}
		}
	}
	return
}

// crewSaid donne à l'ATC de l'hôte ce que dit un autre membre de son équipage :
// même conversation, mais rien n'est retenu de sa façon de parler (verrou tenu).
func (s *Shared) crewSaid(p srsPeer, text, note string, l []float64, on bool) (why string) {
	a := s.a
	a.logLine("joueur", text, p.Name+" · "+note)
	n := a.n
	teach, miss := a.e.Teach, a.e.Miss
	a.e.Teach, a.e.Miss = func(*Pilot, string, string, string, int) {}, func(*Pilot, string, string) {}
	defer func() { a.e.Teach, a.e.Miss = teach, miss }()
	a.transmit(text, l, on)
	for _, x := range a.log {
		if x.N == n {
			why = x.Lost
		}
	}
	return
}

// onCrew retient qui partage l'avion du joueur, d'après DCS (verrou tenu).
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
