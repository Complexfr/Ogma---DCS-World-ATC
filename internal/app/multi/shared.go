package multi

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/ambiance"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// AirTalk lets every player hear the other aircraft's exchanges, phrase by phrase,
// to leave room for whoever is calling (lock held).
func (s *Shared) AirTalk(now time.Time) {
	a := s.A
	if !s.Active() {
		s.Talks = nil
		return
	}
	peers := s.Net.Peers()
	flesh := func(t *traffic.Track) bool {
		return t.ID == a.OwnID || slices.ContainsFunc(peers, func(p srs.Peer) bool { return (&Seat{Peer: p}).is(traffic.Obs{ID: t.ID, Pilot: t.Pilot}) })
	}
	engines := []*atc.Engine{}
	if a.E.Tr.Own != nil {
		engines = append(engines, a.E)
	}
	for _, x := range s.Seats {
		if e := s.engine(x); !slices.Contains(engines, e) {
			engines = append(engines, e)
		}
	}
	done := map[*geo.Airfield]bool{}
	for _, e := range engines {
		s.Talks = ambiance.Talks(s.Talks, e.Banter.Chatter(!a.Cfg.Chatter || done[e.F], flesh), now)
		done[e.F] = true
	}
	taken := map[string]bool{} // only one exchange at a time per position
	for _, k := range s.Talks {
		seat := k.F.Name + k.Svc
		if now.Before(k.At) || taken[seat] || len(k.Lines) == 0 {
			continue
		}
		taken[seat] = true
		if k.Busy || now.Before(k.Next) || slices.ContainsFunc(engines, func(e *atc.Engine) bool { return e.F == k.F && e.Banter.InTalk(k.Svc, now) }) {
			continue
		}
		s.airLine(k, peers, now)
	}
}

// airLine transmits the next phrase on the monitored frequencies (lock held).
func (s *Shared) airLine(k *model.Talk, peers []srs.Peer, now time.Time) {
	x, fs := k.Lines[0], k.F.Freqs(k.Svc)
	if s.Grp != nil {
		k.Lines = k.Lines[1:]
		k.Next = now.Add(time.Duration(len(x.Text))*70*time.Millisecond + time.Second)
		m := srs.GroupMsg{T: srs.SaidATC, F: fs, Text: x.Text, Who: x.Who, Svc: k.Svc, Voice: x.Voice, Mood: 1}
		s.cast(m)
		s.groupPlay(m, false)
		return
	}
	type call struct {
		side int
		on   srs.Tuning
	}
	var to []call
	for _, p := range peers {
		for _, t := range s.tuned(p) {
			c := call{p.Coalition, t}
			if slices.ContainsFunc(fs, func(v float64) bool { return math.Abs(v-t.MHz()) < 0.012 }) && !slices.Contains(to, c) {
				to = append(to, c)
			}
		}
	}
	if slices.ContainsFunc(to, func(c call) bool { return s.Net.Busy(c.on.Hz) || s.Net.Queued(c.on) > 0 }) {
		return // someone is talking
	}
	k.Lines = k.Lines[1:]
	if len(to) == 0 {
		k.Next = now.Add(4 * time.Second) // said to nobody, without a voice
		return
	}
	s.A.LogLine("autre", x.Text, x.Who)
	k.Busy = true
	left := len(to)
	for _, c := range to {
		s.speak(c.side, c.on, x.Text, x.Voice, func() {
			if left--; left == 0 {
				k.Busy, k.Next = false, time.Now().Add(300*time.Millisecond)
			}
		})
	}
}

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
		a.Subtitle("", "Non reçu : "+m.Text, 'r', 6*time.Second)
	}
}

// groupPlay plays ATC on this PC, if a radio is on the frequency.
func (s *Shared) groupPlay(m srs.GroupMsg, mine bool) {
	a := s.A
	l, on := a.Tuned()
	hit := len(m.F) == 0 || mine && !on || on && slices.ContainsFunc(l, func(x float64) bool {
		return slices.ContainsFunc(m.F, func(y float64) bool { return math.Abs(x-y) < 0.012 })
	})
	if !hit {
		if now := time.Now(); mine && now.Sub(a.Missed) > 20*time.Second {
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
	p.LastAt = time.Now().Add(time.Duration(len(text)) * 65 * time.Millisecond)
	if l, on := s.A.Tuned(); on && len(l) > 0 {
		s.groupPlay(m, false)
	}
}

// ToLead gives a pilot message to the Ogma in control (lock held).
func (s *Shared) ToLead(text string, l []float64, on bool) (why string) {
	for id, p := range s.Grp.Got {
		if p.St.Role == srs.RoleATC && time.Since(p.At) < srs.LinkDead {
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
	if o := a.E.Tr.Own; o != nil && a.Cfg.Source == "dcs" && now.Sub(o.Seen) < 5*time.Second {
		lat, lon := a.E.F.Geo(o.Pos)
		agl := -1.0
		if o.Ground {
			agl = 0
		}
		st.Type, st.ID, st.Side, st.Pos = o.Type, a.OwnID, o.Side, &[4]float64{lat, lon, o.AltFt * geo.Ft, agl}
	}
	every := srs.LinkBeat
	if st.Pos != nil {
		every = srs.GroupBeat
	}
	if !force && g.Role == st.Role && now.Sub(g.SentAt) < every-200*time.Millisecond {
		return
	}
	if l, on := a.Tuned(); on {
		st.F = l[:min(len(l), 8)]
	}
	if a.E.Regimes.XPOn() {
		st.XP = &[2]int{a.E.Transponder.XPCode, 0}
		if a.E.Now().Sub(a.E.Transponder.XPIdent) < 4*time.Second {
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
	g.Out = slices.DeleteFunc(g.Out, func(m srs.GroupMsg) bool { return now.Sub(m.At) > srs.GroupKeep })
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
		if time.Since(p.At) < srs.LinkDead {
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
				if now.Sub(x.Talked) > time.Minute { // gone, or reconnected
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

// Active tells whether this Ogma is the one controlling (lock held).
func (s *Shared) Active() bool { return s.Vote.Role == srs.RoleATC }

// linkTick maintains the link, once per second (lock held).
func (s *Shared) linkTick(now time.Time) {
	a := s.A
	l, old := s.mates(now)
	on := s.Net.Linked()
	was := s.Vote.Role
	s.Vote.Want, s.Vote.Host, s.Vote.Ver = a.Above.Controls(), a.Wingmates.IaMay(), online.Version
	took, relay := s.Vote.Step(s.Net.LinkGuid(), on, a.Rec != nil && a.Syn != nil, l, old, now)
	switch {
	case took:
		s.Begin(relay)
	case was == srs.RoleATC && !s.Active():
		a.LogLine("info", "Tu ne contrôles plus.", "")
	}
	if s.Vote.Lead != s.told {
		if s.told = s.Vote.Lead; s.told != "" {
			a.LogLine("info", "L'Ogma de "+s.told+" contrôle pour "+s.whom()+". Le tien prendra le relais s'il se coupe.", "")
		}
	}
	if s.Grp != nil {
		s.GroupTick(now)
		s.groupSend(now, false)
	} else {
		s.linkTell(now)
	}
	s.versions(l)
	for _, m := range l {
		a.Plans.PlanHear(m)
	}
	s.linkPlanes(l, now)
}

// versions reports each Ogma of a different version once (lock held).
func (s *Shared) versions(l []srs.Mate) {
	for _, m := range l {
		k := m.Guid + "|" + m.Ver
		if s.verTold[k] || m.Pilot == "" {
			continue
		}
		text := ""
		switch {
		case m.Ver == "":
			text = "L'Ogma de " + m.Name() + " est plus ancien que le tien (" + online.Version + "). Il doit le mettre à jour."
		case m.Before(online.Version):
			text = "L'Ogma de " + m.Name() + " est en " + m.Ver + ", le tien en " + online.Version + ". Il doit le mettre à jour."
		case online.Newer(m.Ver, online.Version):
			text = "L'Ogma de " + m.Name() + " est en " + m.Ver + ", plus récent que le tien (" + online.Version + "). Mets le tien à jour."
		}
		if s.verTold == nil {
			s.verTold = map[string]bool{}
		}
		s.verTold[k] = true
		if text != "" {
			s.A.LogLine("info", text, "")
		}
	}
}

// whom names those this Ogma controls.
func (s *Shared) whom() string {
	if s.Grp != nil {
		return "ton groupe"
	}
	return "tout le monde"
}

// linkTell announces our aircraft to the others (lock held).
func (s *Shared) linkTell(now time.Time) {
	a := s.A
	var own *traffic.Obs
	typ, id := "", ""
	if o := a.E.Tr.Own; o != nil && a.Cfg.Source == "dcs" && now.Sub(o.Seen) < 5*time.Second {
		lat, lon := a.E.F.Geo(o.Pos)
		own, typ, id = &traffic.Obs{Lat: lat, Lon: lon, AltM: o.AltFt * geo.Ft}, o.Type, a.OwnID
	}
	text := srs.LinkText(s.Vote.Tag(), s.Vote.Role, typ, a.Player, id)
	if c := a.Plans.PlanCast(); c != "" {
		text += "|" + c
	}
	s.Net.Tell(text, own, now)
}

// linkPlanes adds the others' aircraft, when DCS does not show them to us.
func (s *Shared) linkPlanes(l []srs.Mate, now time.Time) {
	a := s.A
	s.Shared = 0
	for _, m := range l {
		lat, lon := m.Pos["lat"], m.Pos["lng"]
		if m.ID == "" || m.ID == a.OwnID || lat == 0 && lon == 0 || math.Abs(lat) > 90 || math.Abs(lon) > 180 || lat != lat || lon != lon || a.Cfg.Source != "dcs" {
			continue
		}
		s.Shared++
		key := "x" + m.ID
		known := false
		for k, w := range s.world {
			known = known || !w.link && now.Sub(w.at) < 4*time.Second && (k == key || m.Pilot != "" && traffic.PilotKey(w.o.Pilot) == traffic.PilotKey(m.Pilot))
		}
		if !known {
			a.Put(traffic.Obs{ID: key, Pilot: m.Pilot, Type: m.Typ, Side: m.Side, Lat: lat, Lon: lon, AltM: m.Pos["alt"], AGLm: m.Agl}, m.Seen, false)
			if w, ok := s.world[key]; ok {
				w.link = true
				s.world[key] = w
			}
		}
	}
}

// Begin takes control: everything starts from scratch, the players call again.
func (s *Shared) Begin(relay bool) {
	a := s.A
	s.Seats = map[string]*Seat{}
	delete(a.E.Pilots, "own")
	a.Own()
	s.runs = map[srs.Tuning]*atisRun{}
	if !relay {
		text := "Ton Ogma contrôle pour tout le serveur SRS."
		if s.Grp != nil {
			text = "Ton Ogma contrôle pour ton groupe."
		}
		a.LogLine("info", text, "")
		return
	}
	a.LogLine("info", "Tu prends le relais du contrôle.", "")
	if s.Grp != nil {
		text := "All stations, controller change, say again your last request."
		m := srs.GroupMsg{T: srs.SaidATC, Text: text, Who: "ATC", Svc: station.Tower, Mood: 1}
		s.cast(m)
		s.groupPlay(m, true)
		return
	}
	// Give notice once on each tuned tower, ground, approach or en-route frequency.
	done := map[srs.Tuning]bool{}
	for _, p := range s.Net.Peers() {
		for _, t := range s.tuned(p) {
			if !done[t] && atisField(a.E.F.Map, t.MHz(), nil) == nil {
				done[t] = true
				text := "all stations, controller change, say again your last request"
				a.LogLine("atc", text, station.Mhz([]float64{t.MHz()}))
				s.speak(p.Coalition, t, a.E.InFrench(station.Tower, text, ""), 0, func() {})
			}
		}
	}
}

// LinkView summarises the link for the window (lock held).
func (s *Shared) LinkView() map[string]any {
	l, _ := s.mates(time.Now())
	names := []string{}
	for _, m := range l {
		n := m.Name()
		if m.Before(online.Version) {
			n += " (version " + cmp.Or(m.Ver, "plus ancienne") + ")"
		} else if online.Newer(m.Ver, online.Version) {
			n += " (version " + m.Ver + ", plus récente)"
		}
		names = append(names, n)
	}
	text := ""
	switch v := s.Vote; {
	case v.Role == srs.RoleATC && len(names) == 0:
		text = "Ton Ogma contrôle."
	case v.Role == srs.RoleATC:
		text = "Ton Ogma contrôle. En relais : " + strings.Join(names, ", ") + "."
	case v.Old:
		text = "Un Ogma plus ancien contrôle déjà. Mettez tous la même version."
	case v.Claim && v.Lead != "":
		text = "L'Ogma de " + v.Lead + " est plus ancien : le tien prend le contrôle."
	case v.Lead != "":
		text = "L'Ogma de " + v.Lead + " contrôle. Le tien prendra le relais s'il se coupe."
	case v.Role == srs.RoleBusy:
		text = "En attente : la voix et la reconnaissance ne sont pas encore prêtes."
	case v.Role != "":
		text = "Recherche des autres Ogma…"
	}
	if g := s.Grp; g != nil && len(names) == 0 && g.Foreign > 0 {
		text += " Un autre groupe est aussi sur ce serveur : si c'est le tien, vérifiez que vous avez le même code."
	}
	return map[string]any{"text": text, "role": s.Vote.Role, "others": names, "positions": s.Shared}
}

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
	if x := s.Seats[srs.HostKey]; x != nil && s.Grp == nil { // the host has just arrived on SRS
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
		var next *srs.Peer
		for _, q := range peers {
			if planeOf(q) == x.Unit && !s.withHost(q) && (next == nil || q.Seat < next.Seat) {
				next = &q
			}
		}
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
	for _, p := range peers {
		k, b := s.Key(p), s.Base(p)
		x := s.Seats[k]
		if x == nil {
			continue
		}
		x.Talked = later(x.Talked, now.Add(-10*time.Minute))
		if k == b {
			x.Peer, x.Unit = p, planeOf(p)
			continue
		}
		x.Mates = append(x.Mates, p)
		if y := s.Seats[b]; y != nil && y != x && !y.Host {
			delete(s.Seats, b)
		}
	}
	for _, x := range s.Seats {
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
	teach, miss := a.E.Teach, a.E.Miss
	a.E.Teach, a.E.Miss = func(*model.Pilot, string, string, string, int) {}, func(*model.Pilot, string, string) {}
	defer func() { a.E.Teach, a.E.Miss = teach, miss }()
	a.Above.Transmit(text, l, on)
	for _, x := range a.Log {
		if x.N == n {
			why = x.Lost
		}
	}
	return
}

type Shared struct {
	verTold map[string]bool // Ogmas of another version already reported
	A       *Sharing
	Net     *srs.Net
	Seats   map[string]*Seat
	world   map[string]seenObs
	ships   map[string]seenObs
	in      chan srs.Talk
	voice   sync.Mutex
	atis    map[*geo.Airfield]*atc.Engine
	runs    map[srs.Tuning]*atisRun

	Vote   srs.Election
	told   string        // last controller announced
	Shared int           // aircraft known by the other Ogmas
	Grp    *srs.Friends  // with friends mode, nil in Shared
	Talks  []*model.Talk // exchanges of the other aircraft, to be transmitted
}

func (s *Shared) engine(x *Seat) *atc.Engine {
	if x.Host {
		return s.A.E
	}
	return x.Eng
}

func (s *Shared) pilot(x *Seat) *model.Pilot {
	if x.Host {
		return s.A.Own()
	}
	return x.Eng.Pilots["own"]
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
	e := atc.New(f)
	x.Eng = e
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
		e.Range = a.Cfg.Range
		e.Lost = func(p *model.Pilot) {
			s.cast(srs.GroupMsg{T: srs.SaidNote, To: x.Peer.ClientGuid, Text: e.Station(p, p.Svc) + " t'a répondu, mais tu es " + desk.TooFar})
		}
	}
	e.Pilot("own", n[0]).Names = n
	e.Out = func(p *model.Pilot, text string) {
		if !a.Above.Propose(x, e, p, text) {
			s.Say(x, p, text)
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

func (s *Shared) feed(x *Seat, o traffic.Obs, at time.Time) {
	if x.is(o) {
		x.Eng.Tr.SetOwn(o, at)
		return
	}
	x.Eng.Tr.Put(o, at)
}

// Put distributes a position received from DCS to all players (lock held).
func (s *Shared) Put(o traffic.Obs, now time.Time, ship bool) {
	if ship {
		s.ships[o.ID] = seenObs{o: o, at: now}
	} else {
		s.world[o.ID] = seenObs{o: o, at: now}
	}
	for _, x := range s.Seats {
		if x.Host {
			continue
		}
		if ship {
			x.Eng.Tr.PutShip(o, now)
		} else {
			s.feed(x, o, now)
		}
	}
}

// weather copies the wind and pressure known by the host.
func (s *Shared) weather(e *atc.Engine) {
	m := s.A.E
	e.Tasks.Missions, e.Slips, e.Relief = m.Tasks.Missions, m.Slips, m.Relief
	e.Surprises.Surprise, e.Surprises.Often, e.Camp = m.Surprises.Surprise, m.Surprises.Often, m.Camp
	e.French, e.Zones.NoFly, e.Air, e.Ranges.Book, e.Codes.Auth = m.French, m.Zones.NoFly, m.Air, m.Ranges.Book, m.Codes.Auth
	e.Wx, e.Presets, e.Guest = m.Wx, m.Presets, true
	e.Awacs = m.Awacs
	e.InHg, e.HPa = m.InHg, m.HPa
	e.WindOK, e.WindKt, e.QNH, e.TOD, e.TODAt = m.WindOK, m.WindKt, m.QNH, m.TOD, m.TODAt
	e.WindDir = geo.Norm360(m.WindDir + m.F.GridVar - e.F.GridVar)
}

// hear understands a voice message and passes it to the player's engine.
func (s *Shared) hear(t srs.Talk) {
	a := s.A
	a.Mu.Lock()
	if !s.Active() {
		a.Mu.Unlock()
		return
	}
	rec := a.Rec
	var l []float64
	on := srs.Tuning{}
	for _, x := range t.On {
		if x.Mod <= 1 && AtcFreq(s.A.E, x.MHz()) {
			l = append(l, x.MHz())
			if on.Hz == 0 {
				on = x
			}
		}
	}
	var from *srs.Peer
	for _, p := range s.Net.Peers() {
		if p.ClientGuid == t.Guid && len(l) > 0 {
			from = &p
			// Out of range or on the ATIS, nobody is listening: do not transcribe anything.
			x := s.Seat(p)
			s.remap(x, l)
			if len(s.engine(x).Listeners(l)) == 0 {
				from = nil
			}
		}
	}
	a.Mu.Unlock()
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
	s.Message(*from, text, note, l, on, "", &meta)
}

// Message handles what a player said or wrote.
func (s *Shared) Message(p srs.Peer, text, note string, l []float64, on srs.Tuning, chat string, m *analysis.VoiceMeta) {
	a := s.A
	a.Mu.Lock()
	if !s.Active() {
		a.Mu.Unlock()
		return
	}
	if x := s.Seat(p); x.Host && s.withHost(p) {
		defer a.Mu.Unlock()
		s.used(x, on, chat)
		s.crewSaid(p, text, note, l, len(l) > 0)
		return
	} else if x.Host {
		said := a.Above.ControlSaid(text, l)
		s.used(x, on, chat)
		a.Mu.Unlock()
		if !said {
			a.Above.HearVoice(text, note, l, len(l) > 0, m)
		}
		return
	}
	defer a.Mu.Unlock()
	s.Said(p, text, note, l, on, chat, m)
}

// used remembers where a player has just spoken from.
func (s *Shared) used(x *Seat, on srs.Tuning, chat string) {
	x.Talked = time.Now()
	if on.Hz > 0 {
		x.on = on
	}
	if chat != "" {
		x.chat, x.chatAt = chat, time.Now()
	}
}

// remap puts a player on the right map based on their frequency. The map found
// applies to everyone (lock held).
func (s *Shared) remap(x *Seat, l []float64) {
	a := s.A
	if x.Host {
		a.Field.Remap(l)
		return
	}
	if x.Eng.Remap(l) && !a.E.Theatre.Sure && a.Cfg.Source == "dcs" && a.Cfg.Field == "" {
		a.E.Theatre = x.Eng.Theatre
		if a.E.Vectors.Follow() {
			a.Field.FieldChanged()
		}
	}
}

// Said passes what a player said to their engine; why tells why nobody received it
// (lock held).
func (s *Shared) Said(p srs.Peer, text, note string, l []float64, on srs.Tuning, chat string, m *analysis.VoiceMeta) (why string) {
	a, x := s.A, s.Seat(p)
	s.used(x, on, chat)
	if x.Host {
		return s.crewSaid(p, text, note, l, len(l) > 0)
	}
	a.LogLine("joueur", text, p.Name+" · "+note)
	s.remap(x, l)
	e, me := x.Eng, x.Eng.Pilots["own"]
	text = e.English(text)
	if c := desk.LearnCall(text); c != "" && !slices.Contains(me.Names, c) {
		me.Names = append(slices.Clip(me.Names[:min(len(me.Names), 5)]), c)
	}
	if len(l) > 0 {
		k := len(a.Log) - 1
		why = e.Receive(me, text, l)
		if k < len(a.Log) {
			a.Log[k].Lost = why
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

// Chat handles a game chat message written by another player.
func (s *Shared) Chat(name, id, text string) {
	if s.Grp != nil {
		return // each friend has their own Ogma, the other players are not listened to
	}
	p := srs.Peer{Name: name}
	var l []float64
	for _, x := range s.Net.Peers() {
		if traffic.PilotKey(x.Name) == traffic.PilotKey(name) {
			p = x
			for _, t := range s.tuned(x) {
				l = append(l, t.MHz())
			}
		}
	}
	s.Message(p, text, "chat du jeu", l, srs.Tuning{}, id, nil)
}

// groupLoop handles the group's messages as soon as they arrive.
func (s *Shared) groupLoop() {
	for {
		select {
		case <-s.Net.Stop:
			return
		case <-s.Net.Kick:
			s.A.Mu.Lock()
			if s.A.Sh == s {
				s.groupRead()
			}
			s.A.Mu.Unlock()
		}
	}
}

// tuned lists the ATC frequencies set on a player's radios.
func (s *Shared) tuned(p srs.Peer) (l []srs.Tuning) {
	if p.RadioInfo == nil {
		return nil
	}
	for _, r := range p.RadioInfo.Radios {
		if t := (srs.Tuning{Hz: r.Freq, Mod: r.Mod}); r.Freq > 1e6 && r.Mod <= 1 && AtcFreq(s.A.E, t.MHz()) && !slices.Contains(l, t) {
			l = append(l, t)
		}
	}
	return
}

// Say transmits the ATC reply to a player (lock held).
func (s *Shared) Say(x *Seat, p *model.Pilot, text string) {
	if s.Grp != nil {
		s.GroupSay(x, p, text)
		return
	}
	a, e := s.A, s.engine(x)
	if !x.Host {
		a.LogLine("atc", text, "à "+x.Peer.Name)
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
			a.LogLine("info", x.Peer.Name+" n'écoute pas "+e.Station(p, p.Svc)+", "+desk.SvcFreq(e.State, p)+".", "")
		}
		return
	}
	s.speak(x.Peer.Coalition, on, text, e.Banter.VoiceOf(p), func() {
		if p.LastAt = time.Now(); x.Host {
			a.Reviews.Spoke(p)
		}
	})
}

// speak queues a message on a frequency. done runs with the lock held.
func (s *Shared) speak(side int, on srs.Tuning, text string, who int, done func()) {
	a := s.A
	s.Net.Say(side, on, func() []float32 {
		a.Mu.Lock()
		syn, speed := a.Syn, float32(a.Cfg.Speed)
		a.Mu.Unlock()
		if syn == nil {
			return nil
		}
		s.voice.Lock()
		defer s.voice.Unlock()
		pcm, rate := syn.Speak(text, who, speed)
		return voice.Resample(pcm, rate, srs.Rate)
	}, func() {
		a.Mu.Lock()
		done()
		a.Mu.Unlock()
	})
}

// Tick keeps the engines running, once a second (lock held).
func (s *Shared) Tick(now time.Time) {
	a := s.A
	s.linkTick(now)
	peers := s.Peers()
	if !s.Active() {
		peers = nil // another one is controlling: no radio listened to
	}
	s.CrewTick(peers, now)
	want := map[int][]srs.Tuning{}
	atis := map[srs.Tuning]int{}
	for _, p := range peers {
		for _, t := range s.tuned(p) {
			if !slices.Contains(want[p.Coalition], t) {
				want[p.Coalition] = append(want[p.Coalition], t)
			}
			if atisField(a.E.F.Map, t.MHz(), nil) != nil {
				atis[t] = p.Coalition
			}
		}
	}
	for _, l := range want {
		sort.Slice(l, func(i, j int) bool { return l[i].Hz < l[j].Hz || l[i].Hz == l[j].Hz && l[i].Mod < l[j].Mod })
	}
	if s.Grp == nil {
		s.Net.Listen(want)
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
	if a.E.Tr.Own == nil && a.Cfg.Source == "dcs" && a.Cfg.Field == "" {
		for _, w := range s.world {
			if f, d := geo.NearestMap(w.o.Lat, w.o.Lon, a.E.Theatre.Map, a.E.F.Map); f.Map != a.E.F.Map && d < 200*geo.Nm {
				a.E.SetField(f)
			}
			break
		}
	}
	var all []*desk.State
	for k, x := range s.Seats {
		if now.Sub(x.Talked) > 20*time.Minute {
			delete(s.Seats, k)
			continue
		}
		all = append(all, s.engine(x).State)
	}
	a.E.Peers = nil
	for _, x := range s.Seats {
		e := s.engine(x)
		e.Peers, e.Slotter.Slots = all, s.A.Cfg.Slots
		s.IaSeat(x, e)
		if i := x.iff(); i != nil && e.Regimes.WantXP() {
			code := i.Mode3
			if i.Status == 0 {
				code = -1
			}
			e.Regimes.SetXP(code, i.Status == 2)
		}
		if x.Host {
			continue
		}
		s.weather(e)
		e.Plans.Plan = model.FlightPlan{}
		if f := a.Plans.Book.PlanOf(e.F.Map, x.named(e.Pilots["own"])); f != nil {
			e.Plans.Plan = a.Plans.EnginePlan(f)
		}
		e.Tick()
		if a.E.Theatre.Sure { // everyone flies on the same map
			e.Theatre = a.E.Theatre
		} else if a.E.Tr.Own != nil {
			e.Theatre = geo.Theatre{Map: a.E.F.Map}
		}
		e.Vectors.Follow()
	}
	s.AirTalk(now)
	for t, side := range atis {
		s.atisOn(t, side, now)
	}
}

// IaSeat lets a player's ATC command the game's AI aircraft, when the game runs on
// this PC (lock held). airTalk makes the exchange heard.
func (s *Shared) IaSeat(x *Seat, e *atc.Engine) {
	e.Order, e.Human = nil, nil
	if s.Active() && s.A.Wingmates.IaMay() {
		e.Order = cockpit.IaSend
		e.Human = func(t *traffic.Track) bool {
			return slices.ContainsFunc(s.Net.Peers(), func(p srs.Peer) bool { return (&Seat{Peer: p}).is(traffic.Obs{ID: t.ID, Pilot: t.Pilot}) })
		}
	}
}

// atisOn reads the ATIS in a loop as long as a player is listening to it.
func (s *Shared) atisOn(t srs.Tuning, side int, now time.Time) {
	r := s.runs[t]
	if r == nil {
		r = &atisRun{}
		s.runs[t] = r
	}
	if r.busy || now.Before(r.next) || s.A.Syn == nil {
		return
	}
	f := atisField(s.A.E.F.Map, t.MHz(), s.A.E.F)
	e := s.A.E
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

// View describes Shared mode for the window (lock held).
func (s *Shared) View() map[string]any {
	ok, err := s.Net.State()
	type pl struct {
		Name string `json:"name"`
		On   string `json:"on"`             // stations listening to their radios
		Seen bool   `json:"seen"`           // aircraft found in DCS
		Hot  bool   `json:"hot"`            // in contact
		With string `json:"with,omitempty"` // same aircraft as
	}
	l := []pl{}
	for _, p := range s.Peers() {
		v := pl{Name: p.Name}
		var st []string
		e := s.A.E
		x := s.Seats[s.Key(p)]
		if x != nil {
			v.Hot = true
			if s.Base(p) != s.Base(x.Peer) {
				if v.With = x.Peer.Name; x.Host {
					v.With = s.A.Player
				}
			}
			e = s.engine(x)
			v.Seen = e.Tr.Own != nil
		} else {
			y := &Seat{Peer: p}
			for _, w := range s.world {
				v.Seen = v.Seen || y.is(w.o)
			}
			v.Seen = v.Seen || s.A.isHost(p) && s.A.E.Tr.Own != nil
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
	return map[string]any{"ok": ok, "err": err, "players": l, "slots": s.slots(), "link": s.LinkView(), "group": s.Grp != nil}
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

// slots lists the slots of all players (lock held).
func (s *Shared) slots() []flightdata.SlotView {
	l := []flightdata.SlotView{}
	for _, x := range s.Seats {
		e := s.engine(x)
		for _, p := range e.Pilots {
			if e.Slotter.Slots && e.Slotted(p) {
				l = append(l, flightdata.SlotView{Name: p.Callsign, At: e.Clock(p.Slot.At).Format("15:04"), Arr: p.Slot.Arr, Hot: p.Phase == model.PhHold && p.Pending != "", In: int(math.Ceil(p.Slot.At.Sub(e.Now()).Minutes())), At0: e.F.Name, T: p.Slot.At})
			}
		}
	}
	slices.SortFunc(l, func(a, b flightdata.SlotView) int { return a.T.Compare(b.T) })
	return l
}
