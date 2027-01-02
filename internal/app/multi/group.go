package multi

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// groupRead reads what friends announced (lock held).
func (s *Shared) groupRead() {
	g := s.Grp
	unit, seen := s.Net.GroupUnits()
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
		s.A.Squads.SquadHear(id, st.Card, time.Now())
		for _, m := range st.Out {
			if m.N <= p.Last {
				continue
			}
			if p.Last = m.N; !first { // on joining, what was already said is skipped
				s.GroupHear(id, p, m)
			}
		}
	}
}

// GroupHear handles a message from a friend (lock held).
func (s *Shared) GroupHear(from string, p *srs.GroupPeer, m srs.GroupMsg) {
	a := s.A
	me := s.Net.LinkGuid()
	switch {
	case m.T == srs.SaidPilot && m.To == me && s.Active():
		var l []float64
		note := "groupe"
		if m.On {
			l = m.F
			note += " · " + station.Mhz(l)
		}
		if why := s.Said(p.Peer(from), m.Text, note, l, srs.Tuning{}, "", nil); why != "" {
			s.cast(srs.GroupMsg{T: srs.SaidNote, To: from, Text: why, Ref: m.Ref})
		}
	case m.T == srs.SaidATC && p.St.Role == srs.RoleATC && !s.Active():
		s.groupPlay(m, m.To == me || slices.Contains(m.Crew, me))
	case m.T == srs.SaidNote && m.To == me:
		// It answers "nobody here" although our Ogma knows this frequency.
		if l, on := a.Tuned(); on && strings.HasPrefix(m.Text, a.E.Deaf(l)) && len(a.E.Listeners(l)) > 0 {
			m.Text += ". Réponse de l'Ogma de " + p.Name() + ", qui contrôle : il n'est pas sur la même carte que toi. Mettez tous Ogma à jour"
		}
		for i := range a.Log {
			if a.Log[i].N == m.Ref && a.Log[i].Who == "moi" {
				a.Log[i].Lost = m.Text
			}
		}
		a.HeardNote, a.HeardAt = m.Text, time.Now()
		a.Subtitle("", "Non reçu : "+m.Text, 'r', config.Subtitles.Short)
	}
}

// groupPlay plays ATC on this PC, if a radio is on the frequency.
func (s *Shared) groupPlay(m srs.GroupMsg, mine bool) {
	a := s.A
	l, on := a.Tuned()
	hit := len(m.F) == 0 || mine && !on || on && station.OnAny(l, m.F)
	if !hit {
		if now := time.Now(); mine && now.Sub(a.Missed) > config.Talk.MissedEvery {
			a.Missed = now
			a.Add("info", m.Who+" émet sur "+station.Mhz(m.F)+", tu n'es pas sur cette fréquence.", "")
		}
		return
	}
	if mine || len(m.F) == 0 {
		a.Add("atc", m.Text, "")
	} else {
		if m.Name == "" { // another aircraft
			a.LogLine("autre", m.Text, m.Who)
		} else {
			a.LogLine("atc", m.Text, "à "+m.Name)
		}
	}
	if a.Syn == nil || !a.Syn.HasFrench() && french.IsFrench(m.Text) {
		a.Subtitle(m.Who, m.Text, 'a', core.ReadTime(m.Text))
		return
	}
	select {
	case a.Speech <- core.Speech{Who: m.Who, Text: m.Text, Epoch: a.Epoch, From: &m, Mine: mine}:
	default:
	}
}

// GroupSay answers a friend, and the others on the same frequency (lock held).
func (s *Shared) GroupSay(x *Seat, p *model.Pilot, text string) {
	e := s.engine(x)
	svc := p.Svc
	if svc == "" {
		svc = station.Tower
	}
	m := srs.GroupMsg{T: srs.SaidATC, F: e.SvcFreqs(p), Text: text, Who: e.Shown(p, svc), Svc: svc, Voice: e.Banter.VoiceOf(p), Mood: e.Persona(p).Speed}
	for _, p := range x.Mates {
		m.Crew = append(m.Crew, p.ClientGuid)
	}
	if x.Host {
		m.Name = s.A.Own().Callsign
		s.cast(m) // this PC says it itself
		return
	}
	s.A.LogLine("atc", text, "à "+x.Peer.Name)
	m.To, m.Name = x.Peer.ClientGuid, x.Peer.Name
	s.cast(m)
	// The readback delay starts at the end of the message.
	p.Airing(p.Msgs, time.Now())
	p.LastAt = time.Now().Add(time.Duration(len(text)) * 65 * time.Millisecond)
	p.Aired(p.Msgs, p.LastAt)
	if l, on := s.A.Tuned(); on && len(l) > 0 {
		s.groupPlay(m, false)
	}
}

// ToLead gives a pilot message to the Ogma in control (lock held).
func (s *Shared) ToLead(text string, l []float64, on bool) (why string) {
	for id, p := range s.Grp.Got {
		if p.St.Role == srs.RoleATC && time.Since(p.At) < config.Srs.LinkDead {
			s.cast(srs.GroupMsg{T: srs.SaidPilot, To: id, F: l, On: on, Text: text, Ref: s.A.N})
			return ""
		}
	}
	return "le contrôle change de main, répète dans quelques secondes"
}

// cast sends a message to the group without waiting (lock held).
func (s *Shared) cast(m srs.GroupMsg) {
	g := s.Grp
	g.N++
	m.N, m.At = g.N, time.Now()
	g.Out = append(g.Out, m)
	s.groupSend(m.At, true)
}

// groupSend announces our state: right away, or when due (lock held).
func (s *Shared) groupSend(now time.Time, force bool) {
	a, g := s.A, s.Grp
	st := srs.GroupState{Ver: s.Vote.Tag(), Role: s.Vote.Role, Pilot: a.Player, Call: a.Cfg.Callsign}
	if o := a.E.Tr.Own; o != nil && a.Cfg.Source == "dcs" && now.Sub(o.Seen) < config.Dcs.Live {
		lat, lon := a.E.F.Geo(o.Pos)
		agl := -1.0
		if o.Ground {
			agl = 0
		}
		st.Type, st.Heli, st.ID, st.Side, st.Pos = o.Type, o.Heli, a.OwnID, o.Side, &[4]float64{lat, lon, o.AltFt * geo.Ft, agl}
	}
	every := config.Srs.LinkBeat
	if st.Pos != nil {
		every = config.Srs.GroupBeat
	}
	if !force && g.Role == st.Role && now.Sub(g.SentAt) < every-config.Multi.BeatMargin {
		return
	}
	if l, on := a.Tuned(); on {
		st.F = l[:min(len(l), 8)]
	}
	if a.E.Regimes.XPOn() {
		st.XP = &[2]int{a.E.Transponder.XPCode, 0}
		if a.E.Now().Sub(a.E.Transponder.XPIdent) < config.Transponder.Fresh {
			st.XP[1] = 1
		}
	}
	if s.Active() {
		for _, x := range s.Seats {
			if !x.Host && x.Eng.Regimes.WantXP() {
				for _, p := range x.All() {
					st.Ask = append(st.Ask, p.ClientGuid)
				}
			}
		}
		if a.E.WindOK {
			st.Wind = &srs.GroupWind{Dir: geo.Norm360(a.E.WindDir + a.E.F.GridVar), Kt: a.E.WindKt, QNH: a.E.QNH, Wx: a.E.Wx}
		}
	}
	st.Plans, st.Card = a.Plans.PlanCast(), a.Squads.SquadCast(now)
	g.Out = slices.DeleteFunc(g.Out, func(m srs.GroupMsg) bool { return now.Sub(m.At) > config.Srs.GroupKeep })
	st.Out = g.Out
	if s.Net.Post(func(guid string) string { return g.Lock(guid, st) }) {
		g.SentAt, g.Role = now, st.Role
	}
}

// Peers lists the controlled players: those from SRS, or the friends (lock held).
func (s *Shared) Peers() (l []srs.Peer) {
	if s.Grp == nil {
		return s.Net.Peers()
	}
	for id, p := range s.Grp.Got {
		if time.Since(p.At) < config.Srs.LinkDead {
			l = append(l, p.Peer(id))
		}
	}
	slices.SortFunc(l, func(a, b srs.Peer) int { return strings.Compare(a.ClientGuid, b.ClientGuid) })
	return
}

// mates returns the other Ogmas to share control with (lock held).
func (s *Shared) mates(now time.Time) (l []srs.Mate, old bool) {
	if s.Grp == nil {
		return s.Net.Mates(now)
	}
	s.groupRead()
	for id, p := range s.Grp.Got {
		if now.Sub(p.At) >= config.Srs.LinkDead {
			continue
		}
		m := srs.Mate{Guid: id, Role: p.St.Role, Typ: p.St.Type, Heli: p.St.Heli, Pilot: p.Name(), Side: p.St.Side, Agl: -1, Plans: p.St.Plans, Seen: p.At}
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
	p := s.Grp.Got[guid]
	if p == nil || p.St.Call == "" || traffic.PilotKey(p.St.Call) == traffic.PilotKey(s.A.Cfg.Callsign) {
		return ""
	}
	for id, q := range s.Grp.Got {
		if id != guid && traffic.PilotKey(q.St.Call) == traffic.PilotKey(p.St.Call) {
			return ""
		}
	}
	return p.St.Call
}

// GroupTick keeps the seats and what ATC shares up to date (lock held).
func (s *Shared) GroupTick(now time.Time) {
	a := s.A
	if s.Active() {
		if h := s.HostSeat(); s.Seats[srs.HostKey] == nil {
			s.Seats[srs.HostKey] = h
		}
		s.Seats[srs.HostKey].Talked = now
		for k, x := range s.Seats {
			if x.Host {
				continue
			}
			p := s.Grp.Got[x.Peer.ClientGuid]
			if p == nil {
				if now.Sub(x.Talked) > config.Multi.Forget { // gone, or reconnected
					delete(s.Seats, k)
				}
				continue
			}
			me := x.Eng.Pilots["own"]
			if c := s.groupCall(x.Peer.ClientGuid); c != "" && !slices.Contains(me.Names, c) {
				me.Names = append(slices.Clip(me.Names[:min(len(me.Names), 5)]), c)
			}
		}
		return
	}
	for _, p := range s.Grp.Got {
		if p.St.Role != srs.RoleATC {
			continue
		}
		if slices.Contains(p.St.Ask, s.Net.LinkGuid()) {
			s.Grp.WantXP = now
		}
		if w := p.St.Wind; w != nil && a.Cfg.Source == "dcs" {
			a.E.WindOK, a.E.WindKt, a.E.QNH, a.E.Wx = true, w.Kt, w.QNH, w.Wx
			a.E.WindDir = geo.Norm360(w.Dir - a.E.F.GridVar)
		}
	}
}

// groupLoop handles the group's messages as soon as they arrive.
func (s *Shared) groupLoop() {
	for {
		select {
		case <-s.Net.Stop:
			return
		case <-s.Net.Kick:
			s.A.Under(func() {
				if s.A.Sh == s {
					s.groupRead()
				}
			})
		}
	}
}
