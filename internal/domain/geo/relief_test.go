package geo

import (
	"fmt"
	"testing"
)

func TestRelief(t *testing.T) {
	// Elbrus, 5642 m, and the sea off Batumi.
	if h, _ := Reliefs["Caucase"].At(43.353, 42.438); h < 17500 || h > 18800 {
		t.Errorf("Elbrus at %.0f feet", h)
	}
	if h, _ := Reliefs["Caucase"].At(41.8, 41.2); h > 200 {
		t.Errorf("sea at %.0f feet", h)
	}
	n := map[string][3]int{}
	for _, f := range Fields {
		c := n[f.Map]
		c[0]++
		if f.VecA || f.VecB {
			c[1]++
		}
		if f.Flat {
			c[2]++
		}
		n[f.Map] = c
		if top, _, ok := f.Around(f.Center(), 3*Nm); !ok || top < f.ElevFt-150 {
			t.Errorf("%s %s: relief %.0f below the airfield %.0f (%v)", f.Map, f.Name, top, f.ElevFt, ok)
		}
		if f.Map == "Caucase" {
			fmt.Printf("%s given A=%v B=%v, relief A=%v B=%v\n", f.Name, f.VecA, f.VecB, f.clearFinal(f.RwyA), f.clearFinal(f.RwyB))
		}
	}
	fmt.Println(n)
}
