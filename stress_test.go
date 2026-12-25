package main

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
)

// Essai destructeur : un pilote qui dit n'importe quoi, sur n'importe quelle
// fréquence, avec n'importe quel avion, sur tous les terrains. OGMA_STRESS=n
// multiplie la durée.

var badText = regexp.MustCompile(`%!|NaN|Inf\b|  |, ,|,,|\.\.|, ?\.|(^|[ ,])-\d|<nil>|, $| ,|runway ,|runway $`)

// Mots anglais qui ne doivent pas rester dans un message traduit.
var leftover = regexp.MustCompile(`(?i)\b(the|heading|runway|feet|report|miles?|turn|with|when|and|until|your|you|hold|short|final|cleared|contact|number|follow|via the|remain|at|on|is|knots|degrees|until|then|after|before|clear|below|above|left|right|north|south|east|west)\b`)

// twice trouve un mot ou un membre de phrase dit deux fois de suite.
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

func corpus(t testing.TB) (l []string) {
	for _, f := range []string{"testdata/phrases.txt", "testdata/francais.txt", "testdata/francais-controle.txt"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range strings.Split(string(b), "\n") {
			if x != "" && x[0] != '#' {
				p := strings.Split(x, "|")
				l = append(l, p[len(p)-1])
			}
		}
	}
	for _, m := range regexp.MustCompile(`data-i="[^"]+"[^>]*><b[^>]*>([^<]+)</b>`).FindAllStringSubmatch(string(guideHTML), -1) {
		l = append(l, m[1])
	}
	return append(l, "", " ", ".", "Colt 1-1", "?!...", "squawk", "0", "9999999999999999999999", "runway 99", "heading 999", "flight level 99999", "point", "é€😀\x00\xff",
		strings.Repeat("runway ", 300), strings.Repeat("1 ", 400), "Colt 1-1 request vectors ILS approach runway 13 to Batumi flight level 0", "minus 5 miles", "Tower", "affirm", "negative",
		"say again", "unable", "roger", "cancel", "standby", "mayday mayday mayday", "pan pan", "ejecting", "request higher", "request flight level 350", "descend 100 feet")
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
	words := corpus(t)
	bad, missed := map[string]int{}, map[string]int{}
	re := regexp.MustCompile(`on (\d{2,3}\.\d+)`)
	var types []string
	for k := range planeRadios {
		types = append(types, k)
	}
	sort.Strings(types)
	for seed := base; seed < base+n; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		f := fields[r.Intn(len(fields))]
		if seed%3 == 0 {
			f = batumi
		}
		e, s := newEngine(f), newSim(f)
		s.Place([]string{"parking", "hold", "inbound", "far", "downwind", "boat"}[r.Intn(6)])
		s.Own.typ = types[r.Intn(len(types))]
		now := time.Unix(1e9, 0)
		e.Now = func() time.Time { return now }
		var hist []string
		next := 0.0
		check := func(p *Pilot, x string) {
			hist = append(hist, "ATC "+x)
			if m := re.FindStringSubmatch(x); m != nil && strings.Contains(x, "contact ") {
				next, _ = strconv.ParseFloat(m[1], 64)
			}
			if m := badText.FindString(strings.ReplaceAll(x, "mayday mayday", "mayday")); m != "" && len(bad) < 60 {
				bad[fmt.Sprintf("%q dans %q (graine %d, après %q)", m, x, seed, hist[max(0, len(hist)-2)])]++
			}
			if m := twice(x); m != "" {
				bad["répété : "+m+" dans "+x]++
			}
			if regexp.MustCompile(`\d`).MatchString(spoken(x)) {
				bad["chiffre non prononcé : "+x]++
			}
			if !sideSvc(p.Svc) && !e.us() {
				if y := strings.ReplaceAll(toFrench(x, p.Callsign, nil), "ontact radar", ""); leftover.MatchString(y) {
					missed["mot anglais "+leftover.FindString(y)+" dans : "+y]++
				}
				toFrench(x, p.Callsign, func(s string) {
					if regexp.MustCompile(`^[FL]-\d+$|^Kingpin$`).MatchString(s) {
						return // se dit pareil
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
			e.Wx = weatherOf(exportMsg{Vis: r.Float64() * 20000, Base: r.Float64() * 6000, Dens: &d, Prec: r.Intn(6) - 1, T: &tp, Fog: r.Float64() * 5000, FogTop: r.Float64() * 300}, now)
		}
		for k := 0; k < 25; k++ {
			p := e.Pilots["own"]
			var tuned []float64
			switch x := r.Intn(10); {
			case next > 0 && x < 6:
				tuned = []float64{next}
				next = 0
			case x < 8:
				tuned = []float64{e.F.Freqs([]string{svcGround, svcTower, svcApproach}[r.Intn(3)])[0]}
			case x == 8:
				if l := zoneOf[e.F].freqs([]string{svcCivil, svcMilitary}[r.Intn(2)]); len(l) > 0 {
					tuned = []float64{l[0]}
				}
			default:
				if m := sideFreqs[e.F.Map]; m != nil {
					tuned = []float64{m[sideSvcs[r.Intn(len(sideSvcs))]][0]}
				}
			}
			msg := mutate(r, words[r.Intn(len(words))], words)
			if r.Intn(4) == 0 && len(hist) > 0 { // collationnement approximatif
				msg = strings.TrimPrefix(hist[len(hist)-1], "ATC ")
			}
			hist = append(hist, "PILOTE "+msg)
			func() {
				defer func() {
					if x := recover(); x != nil {
						t.Errorf("graine %d, %s, %s : panique %v après %q", seed, f.Name, s.Own.typ, x, hist[max(0, len(hist)-5):])
						panic(x)
					}
				}()
				if len(tuned) == 0 {
					e.Hear(p, msg)
				} else {
					e.Receive(p, msg, tuned)
				}
				e.SetXP(r.Intn(7778)-1, r.Intn(6) == 0)
				e.SetModes(r.Intn(75)-1, r.Intn(2) == 0)
				run([]float64{1, 4, 12, 45}[r.Intn(4)])
				e.atis()
				if e.French {
					e.french("tower", hist[len(hist)-1], cs)
				}
			}()
		}
	}
	for k, v := range bad {
		t.Errorf("%dx %s", v, k)
	}
	for k, v := range missed {
		t.Errorf("sans traduction, %dx %s", v, k)
	}
}
