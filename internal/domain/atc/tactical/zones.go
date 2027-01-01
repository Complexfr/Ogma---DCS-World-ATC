package tactical

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Zones watches the restricted zones.
type Zones struct {
	*desk.Desk

	NoFly    []model.NoFly
	zoneHome map[string]bool // zones we took off from
	zoneIn   time.Time       // entry into a prohibited zone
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

// All gives the zones of the mission and the prohibited ones drawn by the player.
func (e *Zones) All() []model.NoFly {
	l := slices.Clip(e.NoFly)
	for _, s := range geo.Sectors() {
		if s.Kind != geo.Prohibited {
			continue
		}
		z := model.NoFly{Map: s.Map, Name: s.Name, Radius: s.Reach() / geo.Nm, Floor: s.Floor, Top: s.Ceiling}
		if z.Lat, z.Lon = s.Middle(); len(s.Pts) > 1 {
			z.Pts = s.Pts
		}
		l = append(l, z)
	}
	return l
}

func (e *Zones) InZone(z model.NoFly, pos geo.Vec, alt float64) bool {
	if z.Map != e.F.Map || alt < float64(z.Floor) || z.Top != 0 && alt >= float64(z.Top) || pos.Sub(e.F.Local(z.Lat, z.Lon)).Len() > z.Radius*geo.Nm {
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
func (e *Zones) zoneAhead(z model.NoFly, pos geo.Vec, hdg, alt, far float64) float64 {
	step := math.Max(150, far/400)
	for d := step; d <= far; d += step {
		if e.InZone(z, pos.Add(geo.DirVec(hdg).Mul(d)), alt) {
			return d
		}
	}
	return -1
}

// ZoneOut returns the heading of the shortest way out.
func (e *Zones) ZoneOut(z model.NoFly, o *traffic.Track) float64 {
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
func (e *Zones) ZoneWatch(o *traffic.Track, quiet bool) {
	if o == nil {
		return
	}
	if o.Ground {
		e.noteHome(o)
		return
	}
	if o.GS < config.Tracks.Flying {
		return
	}
	g, by := e.voices()
	if !quiet || e.Now().Sub(g.LastAt) < config.Talk.Quiet {
		return
	}
	inside := false
	for _, z := range e.All() {
		if z.Map != e.F.Map || z.Range || e.zoneHome[z.Name] {
			continue
		}
		if e.InZone(z, o.Pos, o.AltFt) {
			inside = true
			e.orderOut(g, by, z, o)
		} else {
			e.warnAhead(g, by, z, o)
		}
	}
	if !inside {
		if !e.zoneIn.IsZero() && e.Now().Sub(e.zoneIn) > config.Zones.LeaveTime {
			e.Say(by, "", "", "you are clear of the restricted area, resume own navigation")
		}
		e.zoneIn = time.Time{}
	}
}

// noteHome remembers the zones we take off from: they are not forbidden to us.
func (e *Zones) noteHome(o *traffic.Track) {
	e.zoneHome = map[string]bool{}
	for _, z := range e.All() {
		if e.InZone(z, o.Pos, o.AltFt) {
			e.zoneHome[z.Name] = true
		}
	}
}

// voices returns the contact on the guard frequency, and the one that gives the
// warnings: the controller in contact, otherwise the guard frequency.
func (e *Zones) voices() (guard, by *model.Pilot) {
	g := e.SidePilot(station.Guard)
	g.Svc, g.Greeted = station.Guard, true
	p := e.Pilots["own"]
	if p == nil {
		return g, g
	}
	g.Callsign = p.Callsign
	if p.Contacted && p.Phase != model.PhLeft && p.Svc != station.Ground {
		return g, p
	}
	return g, g
}

// orderOut speaks to an aircraft inside a zone, more and more firmly.
func (e *Zones) orderOut(g, by *model.Pilot, z model.NoFly, o *traffic.Track) {
	key := "zone" + z.Name
	out := e.ZoneOut(z, o)
	switch {
	case e.zoneIn.IsZero():
		e.zoneIn = e.Now()
		g.Told[key] = e.Now()
		e.Say(by, "", "", "you have entered restricted area %s, leave immediately heading %s", z.Name, e.Mag(out))
	case e.Now().Sub(e.zoneIn) <= config.Zones.LeaveTime:
	case e.Once(g, key+"2", config.Zones.SecondEvery):
		e.Say(g, "", "", "this is guard, you are inside restricted area %s, turn immediately heading %s or you will be intercepted", z.Name, e.Mag(out))
	default:
		if t := e.interceptor(o); t != nil && e.Once(g, "intercept", config.Zones.InterceptEvery) {
			e.Say(g, "", "", "you have been intercepted by %s, rock your wings to acknowledge and follow, heading %s", t.Kind().Spoken, e.Mag(out))
		}
	}
}

// warnAhead warns of a zone that the aircraft will enter within two minutes, and gives a
// heading that avoids it.
func (e *Zones) warnAhead(g, by *model.Pilot, z model.NoFly, o *traffic.Track) {
	if z.Top != 0 && o.AltFt+o.VS*2 > float64(z.Top) {
		return
	}
	far := 120 * o.GS * geo.Kt
	if o.Pos.Sub(e.F.Local(z.Lat, z.Lon)).Len() > far+z.Radius*geo.Nm {
		return
	}
	low := math.Min(o.AltFt, o.AltFt+o.VS*2)
	if o.AltFt < float64(z.Floor) { // below the zone: only a climb leads into it
		low = math.Max(o.AltFt, o.AltFt+o.VS*2)
	}
	d := e.zoneAhead(z, o.Pos, o.Trk, low, far)
	if d < 0 || !e.Once(g, "zone"+z.Name, config.Zones.AheadEvery) {
		return
	}
	turn := e.wayAround(z, o, low, d+2*z.Radius*geo.Nm)
	e.Say(by, "", "", "restricted area %s ahead, %s, %s", z.Name, phrase.Miles(d), e.Turn(o, turn))
}

// wayAround finds the smallest turn that avoids a zone over this distance; a half turn if
// there is none.
func (e *Zones) wayAround(z model.NoFly, o *traffic.Track, alt, far float64) float64 {
	free := func(h float64) bool { return e.zoneAhead(z, o.Pos, h, alt, far) < 0 }
	for x := 10.0; x < 180; x += 5 {
		if free(o.Trk+x) && free(o.Trk+x+10) {
			return geo.Norm360(o.Trk + x + 10)
		}
		if free(o.Trk-x) && free(o.Trk-x-10) {
			return geo.Norm360(o.Trk - x - 10)
		}
	}
	return geo.Norm360(o.Trk + 180)
}

// interceptor: an aircraft that came to fly next to you.
func (e *Zones) interceptor(o *traffic.Track) *traffic.Track {
	for _, t := range e.Tr.List() {
		if !t.Ground && t.Pos.Sub(o.Pos).Len() < 1500 && math.Abs(t.AltFt-o.AltFt) < 1500 && math.Abs(geo.AngDiff(t.Trk, o.Trk)) < 30 && t.GS > config.Tracks.Flying {
			return t
		}
	}
	return nil
}
