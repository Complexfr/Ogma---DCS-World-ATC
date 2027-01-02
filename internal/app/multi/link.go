package multi

import (
	"cmp"
	"math"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/srs"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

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
	typ, id, heli := "", "", false
	if o := a.E.Tr.Own; o != nil && a.Cfg.Source == "dcs" && now.Sub(o.Seen) < config.Dcs.Live {
		lat, lon := a.E.F.Geo(o.Pos)
		own, typ, id, heli = &traffic.Obs{Lat: lat, Lon: lon, AltM: o.AltFt * geo.Ft}, o.Type, a.OwnID, o.Heli
	}
	text := srs.LinkText(s.Vote.Tag(), s.Vote.Role, typ, a.Player, id)
	s.Net.Tell(srs.LinkMore(text, a.Plans.PlanCast(), heli), own, now)
}

// linkPlanes adds the others' aircraft, when DCS does not show them to us.
func (s *Shared) linkPlanes(l []srs.Mate, now time.Time) {
	a := s.A
	s.Shared, s.located = 0, nil
	for _, m := range l {
		lat, lon := m.Pos["lat"], m.Pos["lng"]
		if m.ID == "" || m.ID == a.OwnID || lat == 0 && lon == 0 || math.Abs(lat) > 90 || math.Abs(lon) > 180 || lat != lat || lon != lon || a.Cfg.Source != "dcs" {
			continue
		}
		s.Shared++
		s.located = append(s.located, m.Name())
		key := "x" + m.ID
		known := false
		for k, w := range s.world {
			known = known || !w.link && now.Sub(w.at) < config.Multi.SamePilot && (k == key || m.Pilot != "" && traffic.PilotKey(w.o.Pilot) == traffic.PilotKey(m.Pilot))
		}
		if !known {
			a.Put(traffic.Obs{ID: key, Pilot: m.Pilot, Type: m.Typ, Side: m.Side, Lat: lat, Lon: lon, AltM: m.Pos["alt"], AGLm: m.Agl, Heli: m.Heli}, m.Seen, false)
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
	a.Above.Forget()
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
				s.speak(p.Coalition, t, a.E.InFrench(station.Tower, text, ""), 0, nil, func() {})
			}
		}
	}
}

// LinkInfo tells the window which Ogma controls.
type LinkInfo struct {
	Text      string   `json:"text"`
	Role      string   `json:"role"`
	Others    []string `json:"others"`
	Positions int      `json:"positions"`
}

// LinkView summarises the link for the window (lock held).
func (s *Shared) LinkView() LinkInfo {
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
	return LinkInfo{text, s.Vote.Role, names, s.Shared}
}
