package atc

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// NoFly is a restricted zone or a range from the DCS mission: a circle, or an
// outline. OgmaHook.lua reads them; only their name tells what they are.
type NoFly struct {
	Map    string
	Name   string
	Lat    float64
	Lon    float64
	Radius float64 // NM; with an outline, distance to the farthest point
	Top    int     // feet, 0: no ceiling
	Range  bool    // range, not a restricted zone
	Pts    [][2]float64
}

var (
	reNoFly    = regexp.MustCompile(`\bno ?fly(?:ing)?(?: ?zones?| ?area)?\b|\bnfz\b|\broz\b|\b(?:restricted|prohibited|forbidden)(?: (?:operating |operations |flying |air ?)?(?:zones?|areas?|space|airspace))?\b|\b(?:zones? |espace )?(?:interdite?s?|interdiction)(?: (?:de |au )?(?:vol|survol))?\b`)
	reRangeIn  = regexp.MustCompile(`\b(?:bombing|gunnery|firing|live fire|weapons?|target|training|strafe|strafing|air to ground) range\b|\bchamps? de tir\b|\bzone de tir\b|^range\b|\brange$`)
	reNotRange = regexp.MustCompile(`\b(?:sa ?\d*|sam|radar|radio|missile|engagement|detection|threat|max|maximum|min|minimum|long|short|medium|mid|out of|in) range\b|\brange \d+ ?(?:nm|km|m|miles)\b|\brange (?:ring|rings|limit|circle)\b|\b(?:enter|entered|exit|check|trigger|activate|spawn)\b`)
	reTop      = regexp.MustCompile(`\b(?:below|under|up to|max|sous|jusqu a) (?:(fl|niveau) ?)?(\d{2,5}) ?(?:ft|feet|pieds)?\b`)
	reSplitAN  = regexp.MustCompile(`([a-z])(\d)`)
)

// AreaKind reads the name of a zone. ok is false for all the others: a mission
// contains many that only serve its scripts.
func AreaKind(name string) (label string, top int, isRange, ok bool) {
	s := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return ' '
	}, strings.ToLower(phrase.NoAccents(name)))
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

func (e *Engine) InZone(z NoFly, pos geo.Vec, alt float64) bool {
	if z.Map != e.F.Map || z.Top != 0 && alt >= float64(z.Top) || pos.Sub(e.F.Local(z.Lat, z.Lon)).Len() > z.Radius*geo.Nm {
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

// zoneAhead returns the distance to entry on this heading, -1 if it does not enter.
func (e *Engine) zoneAhead(z NoFly, pos geo.Vec, hdg, alt, far float64) float64 {
	step := math.Max(150, far/400)
	for d := step; d <= far; d += step {
		if e.InZone(z, pos.Add(geo.DirVec(hdg).Mul(d)), alt) {
			return d
		}
	}
	return -1
}

// ZoneOut returns the heading of the shortest way out.
func (e *Engine) ZoneOut(z NoFly, o *traffic.Track) float64 {
	best, bd := o.Trk, math.Inf(1)
	step := math.Max(100, z.Radius*geo.Nm/200)
	for h := 0.0; h < 360; h += 5 {
		for d := step; d < bd+step && d < 2.2*z.Radius*geo.Nm; d += step {
			if !e.InZone(z, o.Pos.Add(geo.DirVec(o.Trk+h).Mul(d)), o.AltFt) {
				in := d - step // refine: otherwise two neighbouring headings are equal
				for range 8 {
					if m := (in + d) / 2; e.InZone(z, o.Pos.Add(geo.DirVec(o.Trk+h).Mul(m)), o.AltFt) {
						in = m
					} else {
						d = m
					}
				}
				if d < bd {
					best, bd = geo.Norm360(o.Trk+h), d
				}
				break
			}
		}
	}
	return best
}

// ZoneWatch warns before entry, orders the exit, then announces the interception
// on the guard frequency.
func (e *Engine) ZoneWatch(o *traffic.Track, quiet bool) {
	if o == nil {
		return
	}
	if o.Ground { // the zone we take off from is not forbidden to us
		e.zoneHome = map[string]bool{}
		for _, z := range e.NoFly {
			if e.InZone(z, o.Pos, o.AltFt) {
				e.zoneHome[z.Name] = true
			}
		}
		return
	}
	if o.GS < 60 {
		return
	}
	g := e.SidePilot(station.Guard)
	g.Svc, g.Greeted = station.Guard, true
	p := e.Pilots["own"]
	// In contact with a controller: they handle it. Otherwise, the guard frequency.
	by := g
	if p != nil && p.Contacted && p.Phase != PhLeft && p.Svc != station.Ground {
		by = p
	}
	who := g.Callsign
	if p != nil {
		who = p.Callsign
	}
	g.Callsign = who
	if !quiet || e.Now().Sub(g.LastAt) < 5*time.Second {
		return
	}
	inside := false
	for _, z := range e.NoFly {
		if z.Map != e.F.Map || z.Range || e.zoneHome[z.Name] {
			continue
		}
		key := "zone" + z.Name
		if e.InZone(z, o.Pos, o.AltFt) {
			inside = true
			out := e.ZoneOut(z, o)
			switch {
			case e.zoneIn.IsZero():
				e.zoneIn = e.Now()
				g.Told[key] = e.Now()
				e.say(by, "", "", "you have entered restricted area %s, leave immediately heading %s", z.Name, e.Mag(out))
			case e.Now().Sub(e.zoneIn) > 45*time.Second && e.Once(g, key+"2", 5*time.Minute):
				e.say(g, "", "", "this is guard, you are inside restricted area %s, turn immediately heading %s or you will be intercepted", z.Name, e.Mag(out))
			case e.Now().Sub(e.zoneIn) > 45*time.Second:
				if t := e.interceptor(o); t != nil && e.Once(g, "intercept", 3*time.Minute) {
					e.say(g, "", "", "you have been intercepted by %s, rock your wings to acknowledge and follow, heading %s", traffic.SpokenType(t.Type), e.Mag(out))
				}
			}
			continue
		}
		if z.Top != 0 && o.AltFt+o.VS*2 > float64(z.Top) {
			continue
		}
		// Entry expected within two minutes.
		far := 120 * o.GS * geo.Kt
		if o.Pos.Sub(e.F.Local(z.Lat, z.Lon)).Len() > far+z.Radius*geo.Nm {
			continue
		}
		low := math.Min(o.AltFt, o.AltFt+o.VS*2)
		d := e.zoneAhead(z, o.Pos, o.Trk, low, far)
		if d < 0 || !e.Once(g, key, 3*time.Minute) {
			continue
		}
		turn := geo.Norm360(o.Trk + 180)
		for x := 10.0; x < 180; x += 5 {
			free := func(h float64) bool { return e.zoneAhead(z, o.Pos, h, low, d+2*z.Radius*geo.Nm) < 0 }
			if free(o.Trk+x) && free(o.Trk+x+10) {
				turn = geo.Norm360(o.Trk + x + 10)
				break
			}
			if free(o.Trk-x) && free(o.Trk-x-10) {
				turn = geo.Norm360(o.Trk - x - 10)
				break
			}
		}
		e.say(by, "", "", "restricted area %s ahead, %s, %s", z.Name, phrase.Miles(d), e.turn(o, turn))
	}
	if !inside {
		if !e.zoneIn.IsZero() && e.Now().Sub(e.zoneIn) > 45*time.Second {
			e.say(by, "", "", "you are clear of the restricted area, resume own navigation")
		}
		e.zoneIn = time.Time{}
	}
}

// interceptor: an aircraft that came to fly next to you.
func (e *Engine) interceptor(o *traffic.Track) *traffic.Track {
	for _, t := range e.Tr.List() {
		if !t.Ground && t.Pos.Sub(o.Pos).Len() < 1500 && math.Abs(t.AltFt-o.AltFt) < 1500 && math.Abs(geo.AngDiff(t.Trk, o.Trk)) < 30 && t.GS > 60 {
			return t
		}
	}
	return nil
}
