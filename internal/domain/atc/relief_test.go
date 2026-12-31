package atc_test

import (
	"fmt"
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/testkit/simkit"
)

func TestLowAlert(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Hear("Batumi Approach, Colt 1-1, minimum safe altitude")
	r.Want("minimum safe altitude")
	r.P.IFR.On = true
	r.Hear("request descent 1500 feet")
	r.Run(2)
	r.S.Own.Pos, r.S.Own.Alt, r.S.Own.Spd = geo.Batumi.Center().Add(geo.DirVec(90).Mul(8*geo.Nm)), 3000, 300
	r.S.Own.Q = []sim.Wp{{P: geo.Batumi.Center().Add(geo.DirVec(90).Mul(40 * geo.Nm)), Alt: 3000, Spd: 300, Tag: ""}}
	r.P.Phase = model.PhInbound
	r.Until(40, "alerte", r.Said("low altitude alert"))
}

// At every vectored airfield of every theatre, an aircraft vectored to the
// centreline stays above the relief.
func TestVectorsAboveTerrain(t *testing.T) {
	done, worst := 0, 1e9
	for _, f := range geo.Fields {
		for _, rwy := range []string{f.RwyA, f.RwyB} {
			if !f.CanVector(rwy) {
				continue
			}
			for _, side := range []float64{-1, 1} {
				r := fly(t, f, rwy, "far")
				o := r.S.Own
				o.Pos = f.From(rwy, 13*geo.Nm, side*9*geo.Nm)
				top, _, _ := f.Around(o.Pos, 5*geo.Nm)
				o.Alt = max(4000, top+1000-f.ElevFt)
				o.Q = []sim.Wp{{P: f.From(rwy, 6*geo.Nm, side*7*geo.Nm), Alt: o.Alt, Spd: 250, Tag: "hold"}}
				r.Run(3)
				r.Hear(f.Name + " Tower, Colt 1-1, request radar approach runway " + rwy)
				if !r.P.Vector {
					t.Logf("%s %s %s : %s", f.Map, f.Name, rwy, r.Last)
					continue
				}
				for i := 0; i < 700 && !r.P.IFR.Est; i++ {
					r.Run(1)
					x := r.E.Tr.Own
					d, _ := f.Rel(rwy, x.Pos)
					h, _, _ := f.High(x.Pos, 0, 0, 1, 1)
					gap := x.AltFt - h
					limit := 700.0
					if d < 10*geo.Nm {
						limit = 150
					}
					if gap < limit {
						t.Errorf("%s %s %s: %.0f feet above the relief at %.1f miles, %q", f.Map, f.Name, rwy, gap, d/geo.Nm, r.Last)
						break
					}
					worst = min(worst, gap)
				}
				if !r.P.IFR.Est && !t.Failed() {
					t.Errorf("%s %s %s: centreline never joined, %q", f.Map, f.Name, rwy, r.Last)
				}
				if strings.Contains(strings.Join(r.Out, "\n"), "low altitude alert") {
					t.Errorf("%s %s %s: false terrain alert", f.Map, f.Name, rwy)
				}
				done++
			}
		}
	}
	fmt.Printf("%d vectors, lowest margin %.0f feet\n", done, worst)
}
