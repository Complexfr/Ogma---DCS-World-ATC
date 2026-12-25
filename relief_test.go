package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestRelief(t *testing.T) {
	// Elbrouz, 5642 m, et la mer au large de Batoumi.
	if h, _ := reliefs["Caucase"].at(43.353, 42.438); h < 17500 || h > 18800 {
		t.Errorf("Elbrouz à %.0f pieds", h)
	}
	if h, _ := reliefs["Caucase"].at(41.8, 41.2); h > 200 {
		t.Errorf("mer à %.0f pieds", h)
	}
	n := map[string][3]int{}
	for _, f := range fields {
		c := n[f.Map]
		c[0]++
		if f.VecA || f.VecB {
			c[1]++
		}
		if f.Flat {
			c[2]++
		}
		n[f.Map] = c
		if top, _, ok := f.around(f.Center(), 3*nm); !ok || top < f.ElevFt-150 {
			t.Errorf("%s %s : relief %.0f sous le terrain %.0f (%v)", f.Map, f.Name, top, f.ElevFt, ok)
		}
		if f.Map == "Caucase" {
			fmt.Printf("%s donné A=%v B=%v, relief A=%v B=%v\n", f.Name, f.VecA, f.VecB, f.clearFinal(f.RwyA), f.clearFinal(f.RwyB))
		}
	}
	fmt.Println(n)
}

func TestLowAlert(t *testing.T) {
	r := newRig(t, "far")
	r.hear("Batumi Approach, Colt 1-1, minimum safe altitude")
	r.want("minimum safe altitude")
	r.p.IFR.On = true
	r.hear("request descent 1500 feet")
	r.run(2)
	r.s.Own.pos, r.s.Own.alt, r.s.Own.spd = batumi.Center().Add(dirVec(90).Mul(8*nm)), 3000, 300
	r.s.Own.q = []wp{{batumi.Center().Add(dirVec(90).Mul(40 * nm)), 3000, 300, ""}}
	r.p.Phase = phInbound
	r.until(40, "alerte", r.said("low altitude alert"))
}

// Sur chaque terrain guidé de chaque théâtre, l'avion guidé jusqu'à l'axe reste
// au-dessus du relief.
func TestVectorsAboveTerrain(t *testing.T) {
	done, worst := 0, 1e9
	for _, f := range fields {
		for _, rwy := range []string{f.RwyA, f.RwyB} {
			if !f.CanVector(rwy) {
				continue
			}
			for _, side := range []float64{-1, 1} {
				r := fly(t, f, rwy, "far")
				o := r.s.Own
				o.pos = f.From(rwy, 13*nm, side*9*nm)
				top, _, _ := f.around(o.pos, 5*nm)
				o.alt = max(4000, top+1000-f.ElevFt)
				o.q = []wp{{f.From(rwy, 6*nm, side*7*nm), o.alt, 250, "hold"}}
				r.run(3)
				r.hear(f.Name + " Tower, Colt 1-1, request radar approach runway " + rwy)
				if !r.p.Vector {
					t.Logf("%s %s %s : %s", f.Map, f.Name, rwy, r.last)
					continue
				}
				for i := 0; i < 700 && !r.p.IFR.Est; i++ {
					r.run(1)
					x := r.e.Tr.Own
					d, _ := f.Rel(rwy, x.Pos)
					h, _, _ := f.high(x.Pos, 0, 0, 1, 1)
					gap := x.AltFt - h
					limit := 700.0
					if d < 10*nm {
						limit = 150
					}
					if gap < limit {
						t.Errorf("%s %s %s : %.0f pieds au-dessus du relief à %.1f milles, %q", f.Map, f.Name, rwy, gap, d/nm, r.last)
						break
					}
					worst = min(worst, gap)
				}
				if !r.p.IFR.Est && !t.Failed() {
					t.Errorf("%s %s %s : axe jamais rejoint, %q", f.Map, f.Name, rwy, r.last)
				}
				if strings.Contains(strings.Join(r.out, "\n"), "low altitude alert") {
					t.Errorf("%s %s %s : fausse alerte de relief", f.Map, f.Name, rwy)
				}
				done++
			}
		}
	}
	fmt.Printf("%d guidages, marge la plus faible %.0f pieds\n", done, worst)
}
