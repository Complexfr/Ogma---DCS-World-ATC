package atc_test

import (
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
)

// Pilots say anything, at any time, in the middle of traffic. ATC must not crash,
// go silent, repeat itself or leave a gap. OGMA_RANDOM=n sets the number of
// flights (25 by default).
func TestRandom(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("OGMA_RANDOM"))
	if n == 0 {
		n = 25
	}
	seed := int64(7)
	if s, err := strconv.ParseInt(os.Getenv("OGMA_RANDOM_SEED"), 10, 64); err == nil {
		seed, n = s, 1
	}
	phrases := []string{
		"request taxi", "request taxi runway %r", "ready for departure", "ready for departure runway %r", "request takeoff", "lining up", "holding short", "airborne",
		"request landing", "inbound for landing", "10 miles north, inbound", "request straight in", "request ILS approach", "request radar approach", "request overhead break", "downwind", "base", "final", "short final", "going around",
		"touch and go", "full stop", "runway vacated", "request taxi to parking", "request progressive taxi", "request to cross runway %r", "request VFR transit", "request vectors", "request flight level 150", "leaving frequency",
		"wilco", "roger", "say again", "unable", "negative", "affirm", "standby", "cancel takeoff", "mayday mayday mayday, engine fire", "minimum fuel", "cancel emergency", "squawk %s", "ident", "radio check", "request QNH", "runway in use",
		"request weather", "say wind", "request start up", "request pushback", "request IFR clearance", "request flight following", "traffic in sight", "negative contact", "field in sight", "request frequency change", "request closed traffic", "request orbit", "request holding",
		"request diversion", "bird strike", "request hot refuel", "shut down", "abort", "request intersection departure", "request runway %r", "the weather is nice today", "banana", "", "thank you, good day", "how far is the field", "what is my altitude", "request flight of two", "request special VFR",
		"request SVFR", "say position of traffic", "request lower", "request higher", "descending 3000 feet", "climbing 5000 feet", "passing 4000 feet", "established localizer", "missed approach", "request low pass", "simulated flameout", "hydraulic failure", "request arrested landing", "jettison area", "hung ordnance",
	}
	hole := regexp.MustCompile(`%!|%[sdv]|  |, ,|,\.|\bNaN\b|runway [,.]|short runway[,.]|\bon \.|<nil>|-\d+ (?:miles|metres|feet)|heading [4-9]\d\d|point [,.]| via [,.]|contact [,.]|\b0 miles`)
	types := []string{"F-16C_50", "C-130J-30", "UH-1H", "A-10C_2", "Su-27", "Mi-24P"}
	bad := map[string]int{}
	for i := 0; i < n; i++ {
		g := seed + int64(i)
		rnd := rand.New(rand.NewSource(g))
		f := geo.Fields[rnd.Intn(len(geo.Fields))]
		st := f.Strips[rnd.Intn(len(f.Strips))]
		r := newFlight(f, st)
		problem := func(k, x string) {
			if bad[k]++; bad[k] <= 3 {
				t.Errorf("seed %d, %s %s: %s: %s", g, f.Map, f.Name, k, x)
				if os.Getenv("OGMA_RANDOM_SEED") != "" {
					fmt.Println(strings.Join(r.log, "\n"))
				}
			}
		}
		func() {
			defer func() {
				if x := recover(); x != nil {
					problem("crash", fmt.Sprint(x, " after ", r.log[max(0, len(r.log)-3):]))
					if os.Getenv("OGMA_RANDOM_SEED") != "" {
						panic(x)
					}
				}
			}()
			if rnd.Intn(5) > 0 {
				r.S.Place([]string{"parking", "far", "inbound", "downwind", "hold"}[rnd.Intn(5)])
			}
			r.Run(3)
			for k := 0; k < 25; k++ {
				if rnd.Intn(4) == 0 { // some traffic
					l := f.Strips[rnd.Intn(len(f.Strips))]
					rw := []string{l.RwyA, l.RwyB}[rnd.Intn(2)]
					r.S.Npc(types[rnd.Intn(len(types))], st.Local(l.Geo(l.From(rw, (rnd.Float64()*12-1)*geo.Nm, (rnd.Float64()-.5)*geo.Nm))), 300+rnd.Float64()*3000, 150, sim.Wp{P: st.Local(l.Geo(l.From(rw, 0, 0))), Alt: 50, Spd: 140, Tag: ""})
				}
				q := f.Strips[rnd.Intn(len(f.Strips))]
				x := strings.NewReplacer("%r", []string{q.RwyA, q.RwyB, "36", "5 left"}[rnd.Intn(4)], "%s", fmt.Sprintf("%04o", rnd.Intn(4096))).Replace(phrases[rnd.Intn(len(phrases))])
				svc := []string{"tower", "ground", "approach"}[rnd.Intn(3)]
				if rnd.Intn(3) > 0 {
					x = strings.ToLower(r.E.F.Name) + " " + svc + ", colt 1 1, " + x
				}
				at := time.Now()
				before := len(r.Out)
				r.hear(x)
				if len(r.Out)-before > 3 {
					problem("bavard", x+" -> "+strings.Join(r.Out[before:], " | "))
				}
				r.Run([]float64{2, 8, 30, 90}[rnd.Intn(4)])
				if d := time.Since(at); d > 4*time.Second {
					problem("lent", fmt.Sprint(d, " ", x))
				}
				for _, s := range r.Out[before:] {
					if m := hole.FindString(strings.ReplaceAll(s, "...", "")); m != "" {
						problem("trou « "+m+" »", x+" -> "+s)
					}
				}
			}
			for s, k := range r.seen {
				if k > 9 && !reTalk.MatchString(s) {
					problem("repeated", fmt.Sprint(k, " fois ", s))
				}
			}
			for x := range r.fr {
				if x == "Sukhoi" || x == "Hercules" || strings.HasPrefix(x, "A-") || strings.HasPrefix(x, "F-") || strings.HasPrefix(x, "UH") { // aircraft names
					continue
				}
				problem("no French", x)
			}
		}()
	}
	t.Log(n, "flights", bad)
}
