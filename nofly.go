package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// NoFly est une zone interdite ou un champ de tir de la mission DCS : un cercle,
// ou un contour. OgmaHook.lua les lit ; seul leur nom dit ce qu'elles sont.
type NoFly struct {
	Map    string
	Name   string
	Lat    float64
	Lon    float64
	Radius float64 // NM ; avec un contour, distance du point le plus éloigné
	Top    int     // pieds, 0 : sans plafond
	Range  bool    // champ de tir, pas zone interdite
	Pts    [][2]float64
}

var (
	reNoFly    = regexp.MustCompile(`\bno ?fly(?:ing)?(?: ?zones?| ?area)?\b|\bnfz\b|\broz\b|\b(?:restricted|prohibited|forbidden)(?: (?:operating |operations |flying |air ?)?(?:zones?|areas?|space|airspace))?\b|\b(?:zones? |espace )?(?:interdite?s?|interdiction)(?: (?:de |au )?(?:vol|survol))?\b`)
	reRangeIn  = regexp.MustCompile(`\b(?:bombing|gunnery|firing|live fire|weapons?|target|training|strafe|strafing|air to ground) range\b|\bchamps? de tir\b|\bzone de tir\b|^range\b|\brange$`)
	reNotRange = regexp.MustCompile(`\b(?:sa ?\d*|sam|radar|radio|missile|engagement|detection|threat|max|maximum|min|minimum|long|short|medium|mid|out of|in) range\b|\brange \d+ ?(?:nm|km|m|miles)\b|\brange (?:ring|rings|limit|circle)\b|\b(?:enter|entered|exit|check|trigger|activate|spawn)\b`)
	reTop      = regexp.MustCompile(`\b(?:below|under|up to|max|sous|jusqu a) (?:(fl|niveau) ?)?(\d{2,5}) ?(?:ft|feet|pieds)?\b`)
	reSplitAN  = regexp.MustCompile(`([a-z])(\d)`)
)

// areaKind lit le nom d'une zone. ok est faux pour toutes les autres : une
// mission en contient beaucoup, qui ne servent qu'à ses scripts.
func areaKind(name string) (label string, top int, isRange, ok bool) {
	s := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return ' '
	}, strings.ToLower(noAccents(name)))
	s = strings.Join(strings.Fields(reSplitAN.ReplaceAllString(s, "$1 $2")), " ")
	s = strings.ReplaceAll(s, "nofly", "no fly")
	if m := reTop.FindStringSubmatch(s); m != nil {
		top, _ = strconv.Atoi(m[2])
		if m[1] != "" {
			top *= 100
		}
		s = strings.Join(strings.Fields(reTop.ReplaceAllString(s, " ")), " ")
	}
	re := reNoFly
	if !re.MatchString(s) {
		if re = reRangeIn; !re.MatchString(s) || reNotRange.MatchString(s) {
			return "", 0, false, false
		}
		isRange = true
	}
	var w []string
	n := 0
	for _, x := range strings.Fields(re.ReplaceAllString(s, " ")) {
		if n += len(x) + 1; n > 25 {
			break
		}
		w = append(w, strings.ToUpper(x[:1])+x[1:])
	}
	return strings.Join(w, " "), top, isRange, true
}

// onArea reçoit une zone de la mission, ou la fin de la liste (verrou tenu par
// l'appelant).
func (a *App) onArea(m exportMsg) {
	if a.cfg.Source != "dcs" || m.N < 0 || m.N > 60 {
		return
	}
	a.areaAt = time.Now()
	if m.End {
		changed := !a.areaEnd
		for n := range a.areas {
			if n > m.N {
				delete(a.areas, n)
				changed = true
			}
		}
		a.areaEnd = true
		if changed {
			a.setAreas()
		}
		return
	}
	if a.areas == nil {
		a.areas = map[int]exportMsg{}
	}
	if x, ok := a.areas[m.N]; !ok || x.Text != m.Text || x.Lat != m.Lat || x.Lon != m.Lon {
		a.areas[m.N], a.areaEnd = m, false
	}
}

func (a *App) staleAreas(now time.Time) {
	if len(a.areas) > 0 && now.Sub(a.areaAt) > 15*time.Second {
		a.areas, a.areaEnd = nil, false
		a.setAreas()
	}
	if l := a.e.NoFly; len(l) > 0 && l[0].Map != a.e.F.Map {
		a.setAreas() // la carte a été corrigée après coup
	}
}

// setAreas donne à l'ATC les zones reconnues, si l'option est cochée.
func (a *App) setAreas() {
	a.e.NoFly = nil
	if !a.cfg.Areas || a.cfg.Source != "dcs" {
		return
	}
	free := strings.Fields("Alpha Bravo Charlie Delta Echo Foxtrot Golf Hotel India Juliett")
	seen := map[string]bool{}
	taken := func(s string) bool {
		return slices.ContainsFunc(a.e.NoFly, func(z NoFly) bool { return z.Name == s })
	}
	var unnamed []NoFly
	for n := 1; n <= 60; n++ {
		m, ok := a.areas[n]
		if !ok || !onGlobe(m.Lat, m.Lon) {
			continue
		}
		label, top, isRange, ok := areaKind(m.Text)
		if !ok {
			continue
		}
		z := NoFly{Map: a.e.F.Map, Name: label, Lat: m.Lat, Lon: m.Lon, Radius: m.Radius / nm, Top: top, Range: isRange}
		if len(m.Pts) > 2 {
			z.Pts, z.Radius = m.Pts, 0
			// Le centre d'un contour dessiné est son premier point : prendre le milieu.
			var c Vec
			for _, p := range m.Pts {
				c = c.Add(a.e.F.Local(p[0], p[1]))
			}
			c = c.Mul(1 / float64(len(m.Pts)))
			z.Lat, z.Lon = a.e.F.Geo(c)
			for _, p := range m.Pts {
				z.Radius = math.Max(z.Radius, a.e.F.Local(p[0], p[1]).Sub(c).Len()/nm)
			}
		}
		if z.Radius < 0.1 || z.Radius > 300 {
			continue
		}
		if z.Name == "" {
			unnamed = append(unnamed, z)
			continue
		}
		key := fmt.Sprint(isRange, z.Name, math.Round(z.Lat*1000), math.Round(z.Lon*1000))
		if !seen[key] { // même zone tracée et déclarée
			seen[key] = true
			a.e.NoFly = append(a.e.NoFly, z)
		}
	}
	for _, z := range unnamed { // sans nom à elles : la première lettre libre
		z.Name = free[len(free)-1]
		for _, w := range free {
			if !taken(w) {
				z.Name = w
				break
			}
		}
		a.e.NoFly = append(a.e.NoFly, z)
	}
	if s := a.areaText(); s != a.areaSaid {
		if a.areaSaid = s; s != "" {
			a.logLine("info", "Zones lues dans la mission : "+s+".", "")
		}
	}
}

func (a *App) areaText() string {
	var l []string
	for _, z := range a.e.NoFly {
		l = append(l, map[bool]string{true: "champ de tir ", false: "zone interdite "}[z.Range]+z.Name)
	}
	return strings.Join(l, ", ")
}

func (e *Engine) inZone(z NoFly, pos Vec, alt float64) bool {
	if z.Map != e.F.Map || z.Top != 0 && alt >= float64(z.Top) || pos.Sub(e.F.Local(z.Lat, z.Lon)).Len() > z.Radius*nm {
		return false
	}
	if len(z.Pts) < 3 {
		return true
	}
	in := false
	b := e.F.Local(z.Pts[len(z.Pts)-1][0], z.Pts[len(z.Pts)-1][1])
	for _, q := range z.Pts {
		a := b
		b = e.F.Local(q[0], q[1])
		if (a.Y > pos.Y) != (b.Y > pos.Y) && pos.X < (b.X-a.X)*(pos.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// zoneAhead donne la distance d'entrée en suivant ce cap, -1 s'il n'y entre pas.
func (e *Engine) zoneAhead(z NoFly, pos Vec, hdg, alt, far float64) float64 {
	step := math.Max(150, far/400)
	for d := step; d <= far; d += step {
		if e.inZone(z, pos.Add(dirVec(hdg).Mul(d)), alt) {
			return d
		}
	}
	return -1
}

// zoneOut donne le cap de sortie le plus court.
func (e *Engine) zoneOut(z NoFly, o *Track) float64 {
	best, bd := o.Trk, math.Inf(1)
	step := math.Max(100, z.Radius*nm/200)
	for h := 0.0; h < 360; h += 5 {
		for d := step; d < bd+step && d < 2.2*z.Radius*nm; d += step {
			if !e.inZone(z, o.Pos.Add(dirVec(o.Trk+h).Mul(d)), o.AltFt) {
				in := d - step // affiner : deux caps voisins se valent sinon
				for range 8 {
					if m := (in + d) / 2; e.inZone(z, o.Pos.Add(dirVec(o.Trk+h).Mul(m)), o.AltFt) {
						in = m
					} else {
						d = m
					}
				}
				if d < bd {
					best, bd = norm360(o.Trk+h), d
				}
				break
			}
		}
	}
	return best
}

// zoneWatch prévient avant l'entrée, ordonne la sortie, puis annonce
// l'interception sur la fréquence de détresse.
func (e *Engine) zoneWatch(o *Track, quiet bool) {
	if o == nil {
		return
	}
	if o.Ground { // la zone d'où l'on décolle ne nous est pas interdite
		e.zoneHome = map[string]bool{}
		for _, z := range e.NoFly {
			if e.inZone(z, o.Pos, o.AltFt) {
				e.zoneHome[z.Name] = true
			}
		}
		return
	}
	if o.GS < 60 {
		return
	}
	g := e.sidePilot(svcGuard)
	g.Svc, g.greeted = svcGuard, true
	p := e.Pilots["own"]
	// En contact avec un contrôleur : il s'en charge. Sinon, la fréquence de détresse.
	by := g
	if p != nil && p.contacted && p.Phase != phLeft && p.Svc != svcGround {
		by = p
	}
	who := g.Callsign
	if p != nil {
		who = p.Callsign
	}
	g.Callsign = who
	if !quiet || e.Now().Sub(g.lastAt) < 5*time.Second {
		return
	}
	inside := false
	for _, z := range e.NoFly {
		if z.Map != e.F.Map || z.Range || e.zoneHome[z.Name] {
			continue
		}
		key := "zone" + z.Name
		if e.inZone(z, o.Pos, o.AltFt) {
			inside = true
			out := e.zoneOut(z, o)
			switch {
			case e.zoneIn.IsZero():
				e.zoneIn = e.Now()
				g.told[key] = e.Now()
				e.say(by, "", "", "you have entered restricted area %s, leave immediately heading %s", z.Name, e.mag(out))
			case e.Now().Sub(e.zoneIn) > 45*time.Second && e.once(g, key+"2", 5*time.Minute):
				e.say(g, "", "", "this is guard, you are inside restricted area %s, turn immediately heading %s or you will be intercepted", z.Name, e.mag(out))
			case e.Now().Sub(e.zoneIn) > 45*time.Second:
				if t := e.interceptor(o); t != nil && e.once(g, "intercept", 3*time.Minute) {
					e.say(g, "", "", "you have been intercepted by %s, rock your wings to acknowledge and follow, heading %s", spokenType(t.Type), e.mag(out))
				}
			}
			continue
		}
		if z.Top != 0 && o.AltFt+o.VS*2 > float64(z.Top) {
			continue
		}
		// Entrée prévue dans les deux minutes.
		far := 120 * o.GS * kt
		if o.Pos.Sub(e.F.Local(z.Lat, z.Lon)).Len() > far+z.Radius*nm {
			continue
		}
		low := math.Min(o.AltFt, o.AltFt+o.VS*2)
		d := e.zoneAhead(z, o.Pos, o.Trk, low, far)
		if d < 0 || !e.once(g, key, 3*time.Minute) {
			continue
		}
		turn := norm360(o.Trk + 180)
		for x := 10.0; x < 180; x += 5 {
			free := func(h float64) bool { return e.zoneAhead(z, o.Pos, h, low, d+2*z.Radius*nm) < 0 }
			if free(o.Trk+x) && free(o.Trk+x+10) {
				turn = norm360(o.Trk + x + 10)
				break
			}
			if free(o.Trk-x) && free(o.Trk-x-10) {
				turn = norm360(o.Trk - x - 10)
				break
			}
		}
		e.say(by, "", "", "restricted area %s ahead, %s, %s", z.Name, miles(d), e.turn(o, turn))
	}
	if !inside {
		if !e.zoneIn.IsZero() && e.Now().Sub(e.zoneIn) > 45*time.Second {
			e.say(by, "", "", "you are clear of the restricted area, resume own navigation")
		}
		e.zoneIn = time.Time{}
	}
}

// interceptor : un avion venu voler à côté de toi.
func (e *Engine) interceptor(o *Track) *Track {
	for _, t := range e.Tr.List() {
		if !t.Ground && t.Pos.Sub(o.Pos).Len() < 1500 && math.Abs(t.AltFt-o.AltFt) < 1500 && math.Abs(angDiff(t.Trk, o.Trk)) < 30 && t.GS > 60 {
			return t
		}
	}
	return nil
}

func (a *App) zoneView() []map[string]any {
	l := []map[string]any{}
	for _, z := range a.e.NoFly {
		if z.Map != a.e.F.Map {
			continue
		}
		p := a.e.F.Local(z.Lat, z.Lon)
		pts := [][2]float64{}
		for _, q := range z.Pts {
			v := a.e.F.Local(q[0], q[1])
			pts = append(pts, [2]float64{math.Round(v.X/nm*1000) / 1000, math.Round(v.Y/nm*1000) / 1000})
		}
		l = append(l, map[string]any{"name": z.Name, "x": p.X / nm, "y": p.Y / nm, "r": z.Radius, "top": z.Top, "range": z.Range, "pts": pts})
	}
	return l
}
