package app

import (
	"cmp"
	"math"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/srs"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// active tells whether this Ogma is the one controlling (lock held).
func (s *Shared) active() bool { return s.vote.Role == srs.RoleATC }

// standby tells whether another Ogma controls in our place (lock held).
func (a *App) standby() bool { return a.sh != nil && !a.sh.active() }

// linkTick maintains the link, once per second (lock held).
func (s *Shared) linkTick(now time.Time) {
	a := s.a
	l, old := s.mates(now)
	on := s.net.Linked()
	was := s.vote.Role
	s.vote.Want, s.vote.Host, s.vote.Ver = a.controls(), a.iaMay(), online.Version
	took, relay := s.vote.Step(s.net.LinkGuid(), on, a.rec != nil && a.syn != nil, l, old, now)
	switch {
	case took:
		s.begin(relay)
	case was == srs.RoleATC && !s.active():
		a.logLine("info", "Tu ne contrôles plus.", "")
	}
	if s.vote.Lead != s.told {
		if s.told = s.vote.Lead; s.told != "" {
			a.logLine("info", "L'Ogma de "+s.told+" contrôle pour "+s.whom()+". Le tien prendra le relais s'il se coupe.", "")
		}
	}
	if s.grp != nil {
		s.groupTick(now)
		s.groupSend(now, false)
	} else {
		s.linkTell(now)
	}
	s.versions(l)
	for _, m := range l {
		a.planHear(m)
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
			s.a.logLine("info", text, "")
		}
	}
}

// whom names those this Ogma controls.
func (s *Shared) whom() string {
	if s.grp != nil {
		return "ton groupe"
	}
	return "tout le monde"
}

// linkTell announces our aircraft to the others (lock held).
func (s *Shared) linkTell(now time.Time) {
	a := s.a
	var own *traffic.Obs
	typ, id := "", ""
	if o := a.e.Tr.Own; o != nil && a.cfg.Source == "dcs" && now.Sub(o.Seen) < 5*time.Second {
		lat, lon := a.e.F.Geo(o.Pos)
		own, typ, id = &traffic.Obs{Lat: lat, Lon: lon, AltM: o.AltFt * geo.Ft}, o.Type, a.ownID
	}
	text := srs.LinkText(s.vote.Tag(), s.vote.Role, typ, a.player, id)
	if c := a.planCast(); c != "" {
		text += "|" + c
	}
	s.net.Tell(text, own, now)
}

// linkPlanes adds the others' aircraft, when DCS does not show them to us.
func (s *Shared) linkPlanes(l []srs.Mate, now time.Time) {
	a := s.a
	s.shared = 0
	for _, m := range l {
		lat, lon := m.Pos["lat"], m.Pos["lng"]
		if m.ID == "" || m.ID == a.ownID || lat == 0 && lon == 0 || math.Abs(lat) > 90 || math.Abs(lon) > 180 || lat != lat || lon != lon || a.cfg.Source != "dcs" {
			continue
		}
		s.shared++
		key := "x" + m.ID
		known := false
		for k, w := range s.world {
			known = known || !w.link && now.Sub(w.at) < 4*time.Second && (k == key || m.Pilot != "" && traffic.PilotKey(w.o.Pilot) == traffic.PilotKey(m.Pilot))
		}
		if !known {
			a.put(traffic.Obs{ID: key, Pilot: m.Pilot, Type: m.Typ, Side: m.Side, Lat: lat, Lon: lon, AltM: m.Pos["alt"], AGLm: m.Agl}, m.Seen, false)
			if w, ok := s.world[key]; ok {
				w.link = true
				s.world[key] = w
			}
		}
	}
}

// begin takes control: everything starts from scratch, the players call again.
func (s *Shared) begin(relay bool) {
	a := s.a
	s.seats = map[string]*seat{}
	delete(a.e.Pilots, "own")
	a.own()
	s.runs = map[srs.Tuning]*atisRun{}
	if !relay {
		text := "Ton Ogma contrôle pour tout le serveur SRS."
		if s.grp != nil {
			text = "Ton Ogma contrôle pour ton groupe."
		}
		a.logLine("info", text, "")
		return
	}
	a.logLine("info", "Tu prends le relais du contrôle.", "")
	if s.grp != nil {
		text := "All stations, controller change, say again your last request."
		m := srs.GroupMsg{T: srs.SaidATC, Text: text, Who: "ATC", Svc: station.Tower, Mood: 1}
		s.cast(m)
		s.groupPlay(m, true)
		return
	}
	// Give notice once on each tuned tower, ground, approach or en-route frequency.
	done := map[srs.Tuning]bool{}
	for _, p := range s.net.Peers() {
		for _, t := range s.tuned(p) {
			if !done[t] && atisField(a.e.F.Map, t.MHz(), nil) == nil {
				done[t] = true
				text := "all stations, controller change, say again your last request"
				a.logLine("atc", text, station.Mhz([]float64{t.MHz()}))
				s.speak(p.Coalition, t, a.e.InFrench(station.Tower, text, ""), 0, func() {})
			}
		}
	}
}

// linkView summarises the link for the window (lock held).
func (s *Shared) linkView() map[string]any {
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
	switch v := s.vote; {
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
	if g := s.grp; g != nil && len(names) == 0 && g.Foreign > 0 {
		text += " Un autre groupe est aussi sur ce serveur : si c'est le tien, vérifiez que vous avez le même code."
	}
	return map[string]any{"text": text, "role": s.vote.Role, "others": names, "positions": s.shared}
}
