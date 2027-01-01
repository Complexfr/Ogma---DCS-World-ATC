package tactical

import (
	"math"
	"sort"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Raids runs group raids and the routes around air defences.
type Raids struct {
	*desk.Desk

	Route    []geo.LatLon // safe route given by the AWACS
	RouteMap string
}

// Surface-to-air threats: firing ranges of DCS units (public pydcs data, in
// metres), warning before entry, then a route around. Light AAA and portable
// missiles stay unknown to the AWACS.

var samKinds = []struct {
	key, name string
	reach     float64
}{
	{"S-200_Launcher", "S A 5", 255000}, {"S-300PS 5P85", "S A 10", 120000}, {"Patriot ln", "Patriot", 100000}, {"SA-11 Buk LN", "S A 11", 50000}, {"Hawk ln", "Hawk", 45000}, {"S_75M_Volhov", "S A 2", 43000},
	{"CHAP_IRISTSLM_LN", "Iris", 40000}, {"Kub 2P25 ln", "S A 6", 25000}, {"CHAP_PantsirS1", "S A 22", 20000}, {"5p73 s-125 ln", "S A 3", 18000}, {"CHAP_TorM2", "S A 15", 16000}, {"NASAMS_LN", "NASAMS", 15000}, {"HQ-7_LN", "H Q 7", 15000},
	{"Tor 9A331", "S A 15", 12000}, {"Osa 9A33 ln", "S A 8", 10300}, {"M48 Chaparral", "Chaparral", 8500}, {"2S6 Tunguska", "S A 19", 8000}, {"Roland ADS", "Roland", 8000}, {"rapier_fsa_launcher", "Rapier", 6800},
}

func (e *Raids) Sams() (l []Sam) {
	o := e.Tr.Own
	var list []*traffic.Track
	for _, t := range e.Tr.Ships {
		if t.Land && e.SideOf(t) == "hostile" {
			list = append(list, t)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
next:
	for _, t := range list {
		for _, k := range samKinds {
			if !strings.HasPrefix(strings.ToLower(t.Type), strings.ToLower(k.key)) {
				continue
			}
			for i := range l {
				if l[i].Name == k.name && l[i].Pos.Sub(t.Pos).Len() < 6000 {
					continue next
				}
			}
			l = append(l, Sam{k.name, t.Pos, k.reach, t.ID})
			continue next
		}
	}
	if o != nil {
		sort.SliceStable(l, func(i, j int) bool {
			return l[i].Pos.Sub(o.Pos).Len()-l[i].Reach < l[j].Pos.Sub(o.Pos).Len()-l[j].Reach
		})
	}
	return
}

// samWatch warns before entry into a firing zone, then gives the way out.
func (e *Raids) samWatch(p *model.Pilot, quiet bool) bool {
	o := e.Tr.Own
	if !quiet || o == nil || o.Ground || o.GS < config.Tracks.Flying || !e.Tr.SeesOthers {
		return false
	}
	l := e.Sams()
	for _, s := range l {
		v := s.Pos.Sub(o.Pos)
		if v.Len() < s.Reach {
			if e.Once(p, "samin"+s.id, config.Raid.InsideEvery) {
				p.Told["sam"+s.id] = e.Now()
				e.Say(p, "", "", "you are inside %s threat range, %s, exit heading %s", s.Name, "site bears "+e.Mag(v.Hdg())+", "+phrase.Miles(v.Len()), e.Mag(geo.Norm360(v.Hdg()+180)))
				return true
			}
			continue
		}
		// Entry expected within 90 seconds on the current track.
		vel := geo.DirVec(o.Trk).Mul(o.GS * geo.Kt)
		tm := geo.Clamp(v.Dot(vel)/math.Max(1, vel.Dot(vel)), 0, 90)
		if v.Sub(vel.Mul(tm)).Len() < s.Reach*1.05 && e.Once(p, "sam"+s.id, config.Raid.AheadEvery) {
			half := math.Asin(math.Min(1, s.Reach*1.15/math.Max(v.Len(), 1))) / geo.Rad
			h, best := v.Hdg()+half, 400.0
			for _, x := range []float64{v.Hdg() + half, v.Hdg() - half} {
				c := math.Abs(geo.AngDiff(x, o.Trk))
				for _, y := range l { // avoid another site
					if y.id != s.id && e.crosses(o.Pos, o.Pos.Add(geo.DirVec(x).Mul(v.Len())), y.Pos, y.Reach) {
						c += 200
					}
				}
				if c < best {
					h, best = geo.Norm360(x), c
				}
			}
			e.Say(p, "", "", "caution, %s, %s to avoid", s.text(e.State), e.Turn(o, h))
			return true
		}
	}
	return false
}

// crosses tells whether segment a-b passes through a circle.
func (e *Raids) crosses(a, b, c geo.Vec, r float64) bool {
	d := b.Sub(a)
	k := geo.Clamp(c.Sub(a).Dot(d)/math.Max(1, d.Dot(d)), 0, 1)
	return a.Add(d.Mul(k)).Sub(c).Len() < r
}

// Saferoute finds a route that avoids the firing zones. ok is false if the
// destination or every route is inside one of them: the least exposed is then
// returned.
func (e *Raids) Saferoute(from, to geo.Vec, l []Sam) (route []geo.Vec, ok bool) {
	if e.outOfReach(from, to, l) {
		return []geo.Vec{from, to}, true
	}
	cells := newRouteGrid(from, to, l).cheapest(from, to)
	// Keep as few turns as possible.
	route = []geo.Vec{from}
	for i := 0; i < len(cells)-1; {
		j := len(cells) - 1
		for j > i+1 && !e.outOfReach(cells[i], cells[j], l) {
			j--
		}
		route = append(route, cells[j])
		i = j
	}
	if len(route) > 8 { // trapped inside a zone: the direct route, declared dangerous
		return []geo.Vec{from, to}, false
	}
	ok = true
	for i := 1; i < len(route); i++ {
		ok = ok && e.outOfReach(route[i-1], route[i], l)
	}
	return route, ok
}

// outOfReach says whether segment a-b avoids all the sites, with a margin.
func (e *Raids) outOfReach(a, b geo.Vec, l []Sam) bool {
	for _, s := range l {
		if e.crosses(a, b, s.Pos, s.Reach*1.08) {
			return false
		}
	}
	return true
}

// samAsk handles "any threats" and "safe route to…".
func (e *Raids) samAsk(p *model.Pilot, in, norm string) bool {
	if in != "sams" && in != "saferoute" {
		return false
	}
	o := e.Tr.Own
	if !e.Tr.SeesOthers {
		e.Say(p, "", "", "no picture available, surface threats unknown")
		return true
	}
	l := e.Sams()
	if in == "sams" {
		if len(l) == 0 {
			e.Say(p, "", "", "no known surface threat within 60 miles")
			return true
		}
		var s []string
		for _, x := range l[:min(3, len(l))] {
			s = append(s, x.text(e.State))
			p.Told["sam"+x.id] = e.Now()
		}
		e.Say(p, "", "", "%d known site%s, %s", len(l), map[bool]string{true: "s"}[len(l) > 1], strings.Join(s, ", "))
		return true
	}
	to, name := e.F.Center(), e.F.Name
	if c := e.Ship(); c != nil && e.CV.Phase != "" {
		to, name = c.Pos, "mother"
	}
	if f := model.AnyDest(norm, e.F); f != nil {
		to, name = e.FieldPos(f), f.Name
	} else if strings.Contains(norm, "target") {
		if at, n, ok := e.strikePoint(); ok {
			to, name = at, n
		}
	}
	r, ok := e.Saferoute(o.Pos, to, l)
	lat := make([]geo.LatLon, len(r))
	for i, v := range r {
		lat[i].Lat, lat[i].Lon = e.F.Geo(v)
	}
	e.Route, e.RouteMap = lat, e.F.Map
	pre := "safe route to " + name
	if !ok {
		pre = "no safe route to " + name + ", least exposed"
	}
	s := []string{pre}
	for i := 1; i < len(r); i++ {
		v := r[i].Sub(r[i-1])
		w := "heading "
		if i > 1 {
			w = "then heading "
		}
		s = append(s, w+e.Mag(v.Hdg())+" for "+phrase.Miles(v.Len()))
	}
	e.Say(p, "", "", "%s", strings.Join(s, ", "))
	return true
}

// routeTurn calls the turn to the next point of the safe route.
func (e *Raids) routeTurn(p *model.Pilot, quiet bool) bool {
	o := e.Tr.Own
	if len(e.Route) < 2 || e.RouteMap != e.F.Map || o == nil || o.Ground {
		return false
	}
	at := func(i int) geo.Vec { return e.F.Local(e.Route[i].Lat, e.Route[i].Lon) }
	if o.Pos.Sub(at(1)).Len() > math.Max(config.Raid.Passed, o.GS*geo.Kt*12) || !quiet {
		return false
	}
	e.Route = e.Route[1:]
	if len(e.Route) < 2 {
		e.Route = nil
		return false
	}
	v := at(1).Sub(o.Pos)
	e.Say(p, "", "", "%s for %s", e.Turn(o, v.Hdg()), phrase.Miles(v.Len()))
	return true
}
