package app

import (
	"math"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// follower tells whether a friend's Ogma controls for us (lock held).
func (a *App) follower() bool { return a.standby() && a.sh.grp != nil }

// alone tells whether sound and microphone go through this PC, and not through SRS (lock held).
func (a *App) alone() bool { return a.sh == nil || a.sh.grp != nil }

// groupRead reads what friends announced (lock held).
func (s *Shared) groupRead() {
	g := s.grp
	unit, seen := s.net.GroupUnits()
	g.Foreign = 0
	for id := range g.Got {
		if unit[id] == "" {
			delete(g.Got, id)
		}
	}
	for id, u := range unit {
		p := g.Got[id]
		if p != nil && p.Unit == u {
			p.At = seen[id]
			continue
		}
		st, ok := g.Open(id, u)
		if !ok {
			g.Foreign++
			continue
		}
		first := p == nil
		if first {
			p = &srs.GroupPeer{}
			g.Got[id] = p
		}
		p.Unit, p.St, p.At = u, st, seen[id]
		s.a.squadHear(id, st.Card, time.Now())
		for _, m := range st.Out {
			if m.N <= p.Last {
				continue
			}
			if p.Last = m.N; !first { // on joining, what was already said is skipped
				s.groupHear(id, p, m)
			}
		}
	}
}

// groupHear handles a message from a friend (lock held).
func (s *Shared) groupHear(from string, p *srs.GroupPeer, m srs.GroupMsg) {
	a := s.a
	me := s.net.LinkGuid()
	switch {
	case m.T == srs.SaidPilot && m.To == me && s.active():
		var l []float64
		note := "groupe"
		if m.On {
			l = m.F
			note += " · " + station.Mhz(l)
		}
		if why := s.said(p.Peer(from), m.Text, note, l, srs.Tuning{}, "", nil); why != "" {
			s.cast(srs.GroupMsg{T: srs.SaidNote, To: from, Text: why, Ref: m.Ref})
		}
	case m.T == srs.SaidATC && p.St.Role == srs.RoleATC && !s.active():
		s.groupPlay(m, m.To == me || slices.Contains(m.Crew, me))
	case m.T == srs.SaidNote && m.To == me:
		// It answers "nobody here" although our Ogma knows this frequency.
		if l, on := a.tuned(); on && strings.HasPrefix(m.Text, a.e.Deaf(l)) && len(a.e.Listeners(l)) > 0 {
			m.Text += ". Réponse de l'Ogma de " + p.Name() + ", qui contrôle : il n'est pas sur la même carte que toi. Mettez tous Ogma à jour"
		}
		for i := range a.log {
			if a.log[i].N == m.Ref && a.log[i].Who == "moi" {
				a.log[i].Lost = m.Text
			}
		}
		a.heardNote, a.heardAt = m.Text, time.Now()
		a.subtitle("", "Non reçu : "+m.Text, 'r', 6*time.Second)
	}
}

// groupPlay plays ATC on this PC, if a radio is on the frequency.
func (s *Shared) groupPlay(m srs.GroupMsg, mine bool) {
	a := s.a
	l, on := a.tuned()
	hit := len(m.F) == 0 || mine && !on || on && slices.ContainsFunc(l, func(x float64) bool {
		return slices.ContainsFunc(m.F, func(y float64) bool { return math.Abs(x-y) < 0.012 })
	})
	if !hit {
		if now := time.Now(); mine && now.Sub(a.missed) > 20*time.Second {
			a.missed = now
			a.add("info", m.Who+" émet sur "+station.Mhz(m.F)+", tu n'es pas sur cette fréquence.", "")
		}
		return
	}
	if mine || len(m.F) == 0 {
		a.add("atc", m.Text, "")
	} else {
		if m.Name == "" { // another aircraft
			a.logLine("autre", m.Text, m.Who)
		} else {
			a.logLine("atc", m.Text, "à "+m.Name)
		}
	}
	if a.syn == nil || !a.syn.HasFrench() && french.IsFrench(m.Text) {
		a.subtitle(m.Who, m.Text, 'a', readTime(m.Text))
		return
	}
	select {
	case a.speech <- speech{who: m.Who, text: m.Text, epoch: a.epoch, from: &m, mine: mine}:
	default:
	}
}

// groupSay answers a friend, and the others on the same frequency (lock held).
func (s *Shared) groupSay(x *seat, p *model.Pilot, text string) {
	e := s.engine(x)
	svc := p.Svc
	if svc == "" {
		svc = station.Tower
	}
	m := srs.GroupMsg{T: srs.SaidATC, F: e.SvcFreqs(p), Text: text, Who: e.Shown(p, svc), Svc: svc, Voice: e.Banter.VoiceOf(p), Mood: e.Persona(p).Speed}
	for _, p := range x.mates {
		m.Crew = append(m.Crew, p.ClientGuid)
	}
	if x.host {
		m.Name = s.a.own().Callsign
		s.cast(m) // this PC says it itself
		return
	}
	s.a.logLine("atc", text, "à "+x.peer.Name)
	m.To, m.Name = x.peer.ClientGuid, x.peer.Name
	s.cast(m)
	// The readback delay starts at the end of the message.
	p.LastAt = time.Now().Add(time.Duration(len(text)) * 65 * time.Millisecond)
	if l, on := s.a.tuned(); on && len(l) > 0 {
		s.groupPlay(m, false)
	}
}

// toLead gives a pilot message to the Ogma in control (lock held).
func (s *Shared) toLead(text string, l []float64, on bool) (why string) {
	for id, p := range s.grp.Got {
		if p.St.Role == srs.RoleATC && time.Since(p.At) < srs.LinkDead {
			s.cast(srs.GroupMsg{T: srs.SaidPilot, To: id, F: l, On: on, Text: text, Ref: s.a.n})
			return ""
		}
	}
	return "le contrôle change de main, répète dans quelques secondes"
}

// cast sends a message to the group without waiting (lock held).
func (s *Shared) cast(m srs.GroupMsg) {
	g := s.grp
	g.N++
	m.N, m.At = g.N, time.Now()
	g.Out = append(g.Out, m)
	s.groupSend(m.At, true)
}

// groupSend announces our state: right away, or when due (lock held).
func (s *Shared) groupSend(now time.Time, force bool) {
	a, g := s.a, s.grp
	st := srs.GroupState{Ver: s.vote.Tag(), Role: s.vote.Role, Pilot: a.player, Call: a.cfg.Callsign}
	if o := a.e.Tr.Own; o != nil && a.cfg.Source == "dcs" && now.Sub(o.Seen) < 5*time.Second {
		lat, lon := a.e.F.Geo(o.Pos)
		agl := -1.0
		if o.Ground {
			agl = 0
		}
		st.Type, st.ID, st.Side, st.Pos = o.Type, a.ownID, o.Side, &[4]float64{lat, lon, o.AltFt * geo.Ft, agl}
	}
	every := srs.LinkBeat
	if st.Pos != nil {
		every = srs.GroupBeat
	}
	if !force && g.Role == st.Role && now.Sub(g.SentAt) < every-200*time.Millisecond {
		return
	}
	if l, on := a.tuned(); on {
		st.F = l[:min(len(l), 8)]
	}
	if a.e.Regimes.XPOn() {
		st.XP = &[2]int{a.e.Transponder.XPCode, 0}
		if a.e.Now().Sub(a.e.Transponder.XPIdent) < 4*time.Second {
			st.XP[1] = 1
		}
	}
	if s.active() {
		for _, x := range s.seats {
			if !x.host && x.eng.Regimes.WantXP() {
				for _, p := range x.all() {
					st.Ask = append(st.Ask, p.ClientGuid)
				}
			}
		}
		if a.e.WindOK {
			st.Wind = &srs.GroupWind{Dir: geo.Norm360(a.e.WindDir + a.e.F.GridVar), Kt: a.e.WindKt, QNH: a.e.QNH, Wx: a.e.Wx}
		}
	}
	st.Plans, st.Card = a.planCast(), a.squadCast(now)
	g.Out = slices.DeleteFunc(g.Out, func(m srs.GroupMsg) bool { return now.Sub(m.At) > srs.GroupKeep })
	st.Out = g.Out
	if s.net.Post(func(guid string) string { return g.Lock(guid, st) }) {
		g.SentAt, g.Role = now, st.Role
	}
}

// peers lists the controlled players: those from SRS, or the friends (lock held).
func (s *Shared) peers() (l []srs.Peer) {
	if s.grp == nil {
		return s.net.Peers()
	}
	for id, p := range s.grp.Got {
		if time.Since(p.At) < srs.LinkDead {
			l = append(l, p.Peer(id))
		}
	}
	slices.SortFunc(l, func(a, b srs.Peer) int { return strings.Compare(a.ClientGuid, b.ClientGuid) })
	return
}

// mates returns the other Ogmas to share control with (lock held).
func (s *Shared) mates(now time.Time) (l []srs.Mate, old bool) {
	if s.grp == nil {
		return s.net.Mates(now)
	}
	s.groupRead()
	for id, p := range s.grp.Got {
		if now.Sub(p.At) >= srs.LinkDead {
			continue
		}
		m := srs.Mate{Guid: id, Role: p.St.Role, Typ: p.St.Type, Pilot: p.Name(), Side: p.St.Side, Agl: -1, Plans: p.St.Plans, Seen: p.At}
		m.Ver, m.Claim = srs.VerOf(p.St.Ver)
		if x := p.St.Pos; x != nil {
			m.ID, m.Pos, m.Agl = p.St.ID, map[string]float64{"lat": x[0], "lng": x[1], "alt": x[2]}, x[3]
		}
		l = append(l, m)
	}
	slices.SortFunc(l, func(a, b srs.Mate) int { return strings.Compare(a.Guid, b.Guid) })
	return
}

// groupCall returns the callsign chosen by a friend, if no one else has it.
func (s *Shared) groupCall(guid string) string {
	p := s.grp.Got[guid]
	if p == nil || p.St.Call == "" || traffic.PilotKey(p.St.Call) == traffic.PilotKey(s.a.cfg.Callsign) {
		return ""
	}
	for id, q := range s.grp.Got {
		if id != guid && traffic.PilotKey(q.St.Call) == traffic.PilotKey(p.St.Call) {
			return ""
		}
	}
	return p.St.Call
}

// groupTick keeps the seats and what ATC shares up to date (lock held).
func (s *Shared) groupTick(now time.Time) {
	a := s.a
	if s.active() {
		if h := s.hostSeat(); s.seats[srs.HostKey] == nil {
			s.seats[srs.HostKey] = h
		}
		s.seats[srs.HostKey].talked = now
		for k, x := range s.seats {
			if x.host {
				continue
			}
			p := s.grp.Got[x.peer.ClientGuid]
			if p == nil {
				if now.Sub(x.talked) > time.Minute { // gone, or reconnected
					delete(s.seats, k)
				}
				continue
			}
			me := x.eng.Pilots["own"]
			if c := s.groupCall(x.peer.ClientGuid); c != "" && !slices.Contains(me.Names, c) {
				me.Names = append(slices.Clip(me.Names[:min(len(me.Names), 5)]), c)
			}
		}
		return
	}
	for _, p := range s.grp.Got {
		if p.St.Role != srs.RoleATC {
			continue
		}
		if slices.Contains(p.St.Ask, s.net.LinkGuid()) {
			s.grp.WantXP = now
		}
		if w := p.St.Wind; w != nil && a.cfg.Source == "dcs" {
			a.e.WindOK, a.e.WindKt, a.e.QNH, a.e.Wx = true, w.Kt, w.QNH, w.Wx
			a.e.WindDir = geo.Norm360(w.Dir - a.e.F.GridVar)
		}
	}
}
