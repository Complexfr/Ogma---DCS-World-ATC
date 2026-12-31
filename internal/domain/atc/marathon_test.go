package atc_test

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/testkit/simkit"
)

// A full flight on every runway of every airfield: taxi, traffic pattern, landing,
// back to parking. Nothing unexpected may be said. OGMA_MARATHON=1 for everything,
// otherwise one airfield in twelve; OGMA_MAP picks one map.
func TestMarathon(t *testing.T) {
	all, only := os.Getenv("OGMA_MARATHON") != "", os.Getenv("OGMA_AIRFIELD")
	odd := regexp.MustCompile(`say again|unable|incursion|stop|hold position|off your|not cleared|go around|you are lined up|negative|without clearance|traffic is|immediately|terrain|low alt|confirm`)
	n, bad := 0, 0
	for i, f := range geo.Fields {
		if m := os.Getenv("OGMA_MAP"); m != "" && f.Map != m {
			continue
		}
		if only != "" && f.Name != only || only == "" && !all && i%12 != 0 || f.Length < 700 && len(f.Strips) == 1 {
			continue
		}
		for _, st := range f.Strips {
			for _, rwy := range []string{st.RwyA, st.RwyB} {
				if !canUse(f, st, rwy) {
					continue
				}
				n++
				if why := marathon(f, st, rwy, odd); why != "" {
					bad++
					t.Errorf("%s %s %s : %s", f.Map, f.Name, rwy, why)
				}
				for _, app := range []string{"ILS", "radar"} {
					if app == "ILS" && st.Ils[rwy] == "" {
						continue
					}
					n++
					if why := instrument(f, st, rwy, app, odd); why != "" {
						bad++
						t.Errorf("%s %s %s %s : %s", f.Map, f.Name, rwy, app, why)
					}
				}
			}
		}
	}
	t.Log(n, "flights,", bad, "anomalies")
}

// canUse rules out runways that are too short and those the estimated parking touches.
func canUse(a, s *geo.Airfield, rwy string) bool {
	d, c := s.Rel(rwy, s.Parking)
	return s.Length >= 700 && (math.Abs(c) > s.HalfWidth()+15 || d > 100 || -d > s.Length+100)
}

// flight is a test flight: the pilot talks, the simulator flies.
type flight struct {
	*simkit.Rig
	log  []string
	seen map[string]int
	fr   map[string]bool // fragments with no translation
}

func newFlight(f, st *geo.Airfield) *flight {
	r := &flight{Rig: &simkit.Rig{E: atc.New(f), S: sim.New(st), Now: time.Unix(1e9, 0)}, seen: map[string]int{}, fr: map[string]bool{}}
	r.E.Now = func() time.Time { return r.Now }
	r.P = r.E.Pilot("own", "Colt 1-1")
	r.E.Out = func(p *model.Pilot, s string) {
		r.Last = s
		r.Out = append(r.Out, s)
		r.log = append(r.log, fmt.Sprintf("%4.0fs %-8s ATC %s", r.Now.Sub(time.Unix(1e9, 0)).Seconds(), p.Phase, s))
		r.seen[s]++
		if !r.E.Us() {
			french.ToFrench(s, "Colt 1-1", func(x string) { r.fr[x] = true })
		}
	}
	return r
}

func (r *flight) fail(x string) string {
	if os.Getenv("OGMA_AIRFIELD") != "" {
		x += "\n" + strings.Join(r.log, "\n")
	} else if len(r.log) > 0 {
		x += " | " + r.log[len(r.log)-1]
	}
	return x
}

func (r *flight) hear(s string) {
	r.log = append(r.log, "              PILOTE "+s)
	r.Last = ""
	r.E.Hear(r.P, s)
	r.P = r.E.Pilot("own", "Colt 1-1")
	simkit.Echo(r.E, r.P, &r.Last)
}

func (r *flight) wait(sec float64, ok func() bool) bool {
	for i := 0; i < int(sec*4); i++ {
		if ok() {
			return true
		}
		r.Step()
	}
	return false
}

// Radar guidance down to the ground: the same words come back.
var reTalk = regexp.MustCompile(`on course|glide path|of course|heading \d+`)

// odds looks for what should not have been said.
func (r *flight) odds(odd *regexp.Regexp) string {
	for s, k := range r.seen {
		if m := odd.FindString(s); m != "" {
			return r.fail("« " + m + " » in « " + s + " »")
		}
		if k > 1 && !strings.Contains(s, "cross runway") && !reTalk.MatchString(s) {
			return r.fail(fmt.Sprintf("%d fois « %s »", k, s))
		}
	}
	for x := range r.fr {
		return r.fail("no French: « " + x + " »")
	}
	return ""
}

// instrument: arrival guided until the runway is vacated.
func instrument(f, st *geo.Airfield, rwy, app string, odd *regexp.Regexp) string {
	r := newFlight(f, st)
	r.S.R = rwy
	st2 := r.S
	k := float64(st.PatternSide(rwy))
	o := st2.Own
	o.Gnd, o.Pos, o.Alt, o.Spd = false, st.From(rwy, 13*geo.Nm, 9*geo.Nm*k), math.Max(4000, float64(geo.Up500(4000))), 280
	o.Q = []sim.Wp{{P: st.From(rwy, 6*geo.Nm, 7*geo.Nm*k), Alt: 4000, Spd: 250, Tag: "hold"}}
	o.Hdg = o.Q[0].P.Sub(o.Pos).Hdg()
	r.Run(4)
	name, side := strings.ToLower(f.Name), strings.NewReplacer("L", " left", "R", " right", "C", " center").Replace(rwy)
	r.hear(name + " approach, colt 1 1, request " + app + " approach runway " + side)
	if !strings.Contains(r.Last, "vectors for") {
		if strings.Contains(r.Last, "unable") || strings.Contains(r.Last, "terrain") {
			return "" // terrain relief: normal refusal
		}
		return r.fail("no guidance")
	}
	if !r.wait(1500, func() bool { return r.P.IFR.Est || r.P.IFR.Talk || r.E.OnAxis(r.P, r.E.Tr.Own, 0.3) }) {
		return r.fail("never on the centreline")
	}
	if app == "ILS" {
		r.hear("colt 1 1 established")
		r.Run(6)
		r.hear(name + " tower, colt 1 1, established ILS runway " + side)
	}
	if !r.wait(600, func() bool { return r.E.Tr.Own.Ground }) {
		return r.fail("never landed")
	}
	r.Run(120)
	return r.odds(odd)
}

func marathon(f, st *geo.Airfield, rwy string, odd *regexp.Regexp) (why string) {
	r := newFlight(f, st)
	fail, hear, wait := r.fail, r.hear, r.wait
	say := func(sub string) func() bool {
		return func() bool { return strings.Contains(strings.Join(r.Out, "\n"), sub) }
	}
	name := strings.ToLower(f.Name)
	r.Run(3)
	hear(name + " ground, colt 1 1, request taxi runway " + strings.NewReplacer("L", " left", "R", " right", "C", " center").Replace(rwy) + " for closed traffic")
	if !strings.Contains(r.Last, "runway "+rwy) || !strings.Contains(r.Last, "taxi to") {
		return fail("no taxi")
	}
	r.Run(20)
	// Crossings: the pilot stops at the instruction, the simulator carries on; only
	// the order matters.
	if !wait(2400, func() bool {
		_, c := st.Rel(rwy, st.Local(r.E.F.Geo(r.E.Tr.Own.Pos)))
		return len(r.S.Own.Q) == 0 && r.E.Tr.Own.GS < 1 && c != 1e9
	}) {
		return fail("holding point never reached")
	}
	hear(name + " tower, colt 1 1, ready for departure")
	if !wait(400, say("cleared for takeoff")) {
		return fail("no takeoff")
	}
	if !wait(600, func() bool { return !r.E.Tr.Own.Ground }) {
		return fail("does not take off")
	}
	if !wait(600, func() bool { l, _ := r.E.Tr.Own.Leg(st, rwy); return l == "downwind" }) {
		return fail("never on downwind")
	}
	hear(name + " tower, colt 1 1, downwind, full stop")
	if !wait(900, say("cleared to land")) {
		return fail("no landing")
	}
	if !wait(900, func() bool { return r.P.Phase == model.PhNew || r.P.Phase == model.PhRollout && r.E.Tr.Own.GS < 1 }) {
		return fail("runway never vacated")
	}
	hear(name + " ground, colt 1 1, runway vacated, request taxi to parking")
	if !strings.Contains(r.Last, "taxi") && !strings.Contains(r.Last, "parking") {
		return fail("return to parking refused")
	}
	r.Run(300)
	return r.odds(odd)
}
