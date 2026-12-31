package dcs

import (
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/station"
	"ogma/internal/testkit"
	"ogma/internal/testkit/simkit"
)

// twice finds a word or phrase said twice in a row.
func twice(s string) string {
	for _, sep := range []string{", ", " "} {
		w := strings.Split(strings.TrimSuffix(s, "."), sep)
		for i := 1; i < len(w); i++ {
			if w[i] == w[i-1] && len(w[i]) > 2 && w[i] != "mayday" && w[i] != "scramble" && w[i] != "abort" {
				return w[i] + sep + w[i]
			}
		}
	}
	return ""
}

func mutate(r *rand.Rand, s string, l []string) string {
	w := strings.Fields(s)
	switch r.Intn(9) {
	case 0:
		if len(w) > 1 {
			i := r.Intn(len(w))
			w = append(w[:i:i], w[i+1:]...)
		}
	case 1:
		if len(w) > 1 {
			i, j := r.Intn(len(w)), r.Intn(len(w))
			w[i], w[j] = w[j], w[i]
		}
	case 2:
		w = append(w, strings.Fields(l[r.Intn(len(l))])...)
	case 3:
		if len(w) > 2 {
			w = w[:1+r.Intn(len(w)-1)]
		}
	default:
		return s
	}
	return strings.Join(w, " ")
}

func TestStressEngine(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("OGMA_STRESS"))
	n = max(n, 1) * 60
	base, _ := strconv.Atoi(os.Getenv("OGMA_SEED"))
	words := simkit.Corpus(t)
	bad, missed := map[string]int{}, map[string]int{}
	re := regexp.MustCompile(`on (\d{2,3}\.\d+)`)
	var types []string
	for k := range srs.PlaneRadios {
		types = append(types, k)
	}
	sort.Strings(types)
	for seed := base; seed < base+n; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		f := geo.Fields[r.Intn(len(geo.Fields))]
		if seed%3 == 0 {
			f = geo.Batumi
		}
		e, s := atc.New(f), sim.New(f)
		s.Place([]string{"parking", "hold", "inbound", "far", "downwind", "boat"}[r.Intn(6)])
		s.Own.Typ = types[r.Intn(len(types))]
		now := time.Unix(1e9, 0)
		e.Now = func() time.Time { return now }
		var hist []string
		next := 0.0
		check := func(p *model.Pilot, x string) {
			hist = append(hist, "ATC "+x)
			if m := re.FindStringSubmatch(x); m != nil && strings.Contains(x, "contact ") {
				next, _ = strconv.ParseFloat(m[1], 64)
			}
			if m := testkit.BadText.FindString(strings.ReplaceAll(x, "mayday mayday", "mayday")); m != "" && len(bad) < 60 {
				bad[fmt.Sprintf("%q in %q (seed %d, after %q)", m, x, seed, hist[max(0, len(hist)-2)])]++
			}
			if m := twice(x); m != "" {
				bad["repeated: "+m+" in "+x]++
			}
			if regexp.MustCompile(`\d`).MatchString(phrase.Spoken(x)) {
				bad["unspoken digit: "+x]++
			}
			if !station.IsSide(p.Svc) && !e.Us() {
				if y := strings.ReplaceAll(french.ToFrench(x, p.Callsign, nil), "ontact radar", ""); testkit.Leftover.MatchString(y) {
					missed["mot anglais "+testkit.Leftover.FindString(y)+" in: "+y]++
				}
				french.ToFrench(x, p.Callsign, func(s string) {
					if regexp.MustCompile(`^[FL]-\d+$|^Kingpin$`).MatchString(s) {
						return // said the same way
					}
					missed[regexp.MustCompile(`\d+`).ReplaceAllString(s, "#")+"   ("+f.Name+")"]++
				})
			}
		}
		e.Out = check
		cs := []string{"Colt 1-1", "Bob", "Viper 3", "X", "[JG4] Müller | 2", "One Two", ""}[r.Intn(7)]
		if r.Intn(2) == 0 {
			cs = "Colt 1-1"
		}
		e.Pilot("own", cs)
		e.InHg, e.Moods = r.Intn(2) == 0, r.Intn(2) == 0
		if r.Intn(2) == 0 {
			e.TOD, e.TODAt = float64(r.Intn(86400)), now
		}
		s.Scenario([]string{"none", "final", "runway", "busy", "convoy", "head", "enemy"}[r.Intn(7)])
		run := func(sec float64) {
			for i := 0; i < int(sec*4); i++ {
				now = now.Add(250 * time.Millisecond)
				p := e.Pilots["own"]
				s.Step(0.25, p)
				if i%4 == 0 {
					s.Feed(e, now)
					e.Tick()
				}
			}
		}
		run(3)
		if r.Intn(3) > 0 {
			d := r.Float64() * 10
			tp := r.Float64()*50 - 15
			e.Wx = WeatherOf(ExportMsg{Vis: r.Float64() * 20000, Base: r.Float64() * 6000, Dens: &d, Prec: r.Intn(6) - 1, T: &tp, Fog: r.Float64() * 5000, FogTop: r.Float64() * 300}, now)
		}
		for k := 0; k < 25; k++ {
			p := e.Pilots["own"]
			var tuned []float64
			switch x := r.Intn(10); {
			case next > 0 && x < 6:
				tuned = []float64{next}
				next = 0
			case x < 8:
				tuned = []float64{e.F.Freqs([]string{station.Ground, station.Tower, station.Approach}[r.Intn(3)])[0]}
			case x == 8:
				if l := geo.ZoneOf[e.F].Freqs([]string{station.Civil, station.Military}[r.Intn(2)]); len(l) > 0 {
					tuned = []float64{l[0]}
				}
			default:
				if m := geo.SideFreqs[e.F.Map]; m != nil {
					tuned = []float64{m[station.Sides[r.Intn(len(station.Sides))]][0]}
				}
			}
			msg := mutate(r, words[r.Intn(len(words))], words)
			if r.Intn(4) == 0 && len(hist) > 0 { // sloppy readback
				msg = strings.TrimPrefix(hist[len(hist)-1], "ATC ")
			}
			hist = append(hist, "PILOTE "+msg)
			func() {
				defer func() {
					if x := recover(); x != nil {
						t.Errorf("seed %d, %s, %s: panic %v after %q", seed, f.Name, s.Own.Typ, x, hist[max(0, len(hist)-5):])
						panic(x)
					}
				}()
				if len(tuned) == 0 {
					e.Hear(p, msg)
				} else {
					e.Receive(p, msg, tuned)
				}
				e.Regimes.SetXP(r.Intn(7778)-1, r.Intn(6) == 0)
				e.Transponder.SetModes(r.Intn(75)-1, r.Intn(2) == 0)
				run([]float64{1, 4, 12, 45}[r.Intn(4)])
				e.CurrentAtis()
				if e.French {
					e.InFrench("tower", hist[len(hist)-1], cs)
				}
			}()
		}
	}
	for k, v := range bad {
		t.Errorf("%dx %s", v, k)
	}
	for k, v := range missed {
		t.Errorf("untranslated, %dx %s", v, k)
	}
}
