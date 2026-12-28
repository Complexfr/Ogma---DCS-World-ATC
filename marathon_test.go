package main

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Un vol complet sur chaque piste de chaque terrain : roulage, tour de piste,
// atterrissage, retour au parking. Rien d'inattendu ne doit être dit.
// OGMA_MARATHON=1 pour tout, sinon un terrain sur douze ; OGMA_CARTE en choisit une.
func TestMarathon(t *testing.T) {
	all, only := os.Getenv("OGMA_MARATHON") != "", os.Getenv("OGMA_TERRAIN")
	odd := regexp.MustCompile(`say again|unable|incursion|stop|hold position|off your|not cleared|go around|you are lined up|negative|without clearance|traffic is|immediately|terrain|low alt|confirm`)
	n, bad := 0, 0
	for i, f := range fields {
		if m := os.Getenv("OGMA_CARTE"); m != "" && f.Map != m {
			continue
		}
		if only != "" && f.Name != only || only == "" && !all && i%12 != 0 || f.Length < 700 && len(f.Strips) == 1 {
			continue
		}
		for _, st := range f.Strips {
			for _, rwy := range []string{st.RwyA, st.RwyB} {
				if !f.canUse(st, rwy) {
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
	t.Log(n, "vols,", bad, "anomalies")
}

// canUse écarte les pistes trop courtes et celles que touche le parking estimé.
func (a *Airfield) canUse(s *Airfield, rwy string) bool {
	d, c := s.Rel(rwy, s.Parking)
	return s.Length >= 700 && (math.Abs(c) > s.halfWidth()+15 || d > 100 || -d > s.Length+100)
}

// flight est un vol d'essai : le pilote parle, le simulateur vole.
type flight struct {
	*rig
	log  []string
	seen map[string]int
	fr   map[string]bool // fragments sans traduction
}

func newFlight(f, st *Airfield) *flight {
	r := &flight{rig: &rig{e: newEngine(f), s: newSim(st), now: time.Unix(1e9, 0)}, seen: map[string]int{}, fr: map[string]bool{}}
	r.e.Now = func() time.Time { return r.now }
	r.p = r.e.Pilot("own", "Colt 1-1")
	r.e.Out = func(p *Pilot, s string) {
		r.last = s
		r.out = append(r.out, s)
		r.log = append(r.log, fmt.Sprintf("%4.0fs %-8s ATC %s", r.now.Sub(time.Unix(1e9, 0)).Seconds(), p.Phase, s))
		r.seen[s]++
		if !r.e.us() {
			toFrench(s, "Colt 1-1", func(x string) { r.fr[x] = true })
		}
	}
	return r
}

func (r *flight) fail(x string) string {
	if os.Getenv("OGMA_TERRAIN") != "" {
		x += "\n" + strings.Join(r.log, "\n")
	} else if len(r.log) > 0 {
		x += " | " + r.log[len(r.log)-1]
	}
	return x
}

func (r *flight) hear(s string) {
	r.log = append(r.log, "              PILOTE "+s)
	r.last = ""
	r.e.Hear(r.p, s)
	r.p = r.e.Pilot("own", "Colt 1-1")
	echo(r.e, r.p, &r.last)
}

func (r *flight) wait(sec float64, ok func() bool) bool {
	for i := 0; i < int(sec*4); i++ {
		if ok() {
			return true
		}
		r.step()
	}
	return false
}

// Guidage radar jusqu'au sol : les mêmes mots reviennent.
var reTalk = regexp.MustCompile(`on course|glide path|of course|heading \d+`)

// odds cherche ce qui n'aurait pas dû être dit.
func (r *flight) odds(odd *regexp.Regexp) string {
	for s, k := range r.seen {
		if m := odd.FindString(s); m != "" {
			return r.fail("« " + m + " » dans « " + s + " »")
		}
		if k > 1 && !strings.Contains(s, "cross runway") && !reTalk.MatchString(s) {
			return r.fail(fmt.Sprintf("%d fois « %s »", k, s))
		}
	}
	for x := range r.fr {
		return r.fail("sans français : « " + x + " »")
	}
	return ""
}

// instrument : arrivée guidée jusqu'au dégagement de la piste.
func instrument(f, st *Airfield, rwy, app string, odd *regexp.Regexp) string {
	r := newFlight(f, st)
	r.s.R = rwy
	st2 := r.s
	k := float64(st.PatternSide(rwy))
	o := st2.Own
	o.gnd, o.pos, o.alt, o.spd = false, st.From(rwy, 13*nm, 9*nm*k), math.Max(4000, float64(up500(4000))), 280
	o.q = []wp{{st.From(rwy, 6*nm, 7*nm*k), 4000, 250, "hold"}}
	o.hdg = o.q[0].p.Sub(o.pos).Hdg()
	r.run(4)
	name, side := strings.ToLower(f.Name), strings.NewReplacer("L", " left", "R", " right", "C", " center").Replace(rwy)
	r.hear(name + " approach, colt 1 1, request " + app + " approach runway " + side)
	if !strings.Contains(r.last, "vectors for") {
		if strings.Contains(r.last, "unable") || strings.Contains(r.last, "terrain") {
			return "" // relief : refus normal
		}
		return r.fail("pas de guidage")
	}
	if !r.wait(1500, func() bool { return r.p.IFR.Est || r.p.IFR.Talk || r.e.onAxis(r.p, r.e.Tr.Own, 0.3) }) {
		return r.fail("jamais sur l'axe")
	}
	if app == "ILS" {
		r.hear("colt 1 1 established")
		r.run(6)
		r.hear(name + " tower, colt 1 1, established ILS runway " + side)
	}
	if !r.wait(600, func() bool { return r.e.Tr.Own.Ground }) {
		return r.fail("jamais posé")
	}
	r.run(120)
	return r.odds(odd)
}

func marathon(f, st *Airfield, rwy string, odd *regexp.Regexp) (why string) {
	r := newFlight(f, st)
	fail, hear, wait := r.fail, r.hear, r.wait
	say := func(sub string) func() bool {
		return func() bool { return strings.Contains(strings.Join(r.out, "\n"), sub) }
	}
	name := strings.ToLower(f.Name)
	r.run(3)
	hear(name + " ground, colt 1 1, request taxi runway " + strings.NewReplacer("L", " left", "R", " right", "C", " center").Replace(rwy) + " for closed traffic")
	if !strings.Contains(r.last, "runway "+rwy) || !strings.Contains(r.last, "taxi to") {
		return fail("pas de roulage")
	}
	r.run(20)
	// Traversées : le pilote s'arrête à l'instruction, le simulateur continue ; seul l'ordre compte.
	if !wait(2400, func() bool {
		_, c := st.Rel(rwy, st.Local(r.e.F.Geo(r.e.Tr.Own.Pos)))
		return len(r.s.Own.q) == 0 && r.e.Tr.Own.GS < 1 && c != 1e9
	}) {
		return fail("point d'arrêt jamais atteint")
	}
	hear(name + " tower, colt 1 1, ready for departure")
	if !wait(400, say("cleared for takeoff")) {
		return fail("pas de décollage")
	}
	if !wait(600, func() bool { return !r.e.Tr.Own.Ground }) {
		return fail("ne décolle pas")
	}
	if !wait(600, func() bool { l, _ := r.e.Tr.Own.Leg(st, rwy); return l == "downwind" }) {
		return fail("jamais en vent arrière")
	}
	hear(name + " tower, colt 1 1, downwind, full stop")
	if !wait(900, say("cleared to land")) {
		return fail("pas d'atterrissage")
	}
	if !wait(900, func() bool { return r.p.Phase == phNew || r.p.Phase == phRollout && r.e.Tr.Own.GS < 1 }) {
		return fail("piste jamais dégagée")
	}
	hear(name + " ground, colt 1 1, runway vacated, request taxi to parking")
	if !strings.Contains(r.last, "taxi") && !strings.Contains(r.last, "parking") {
		return fail("retour au parking refusé")
	}
	r.run(300)
	return r.odds(odd)
}
