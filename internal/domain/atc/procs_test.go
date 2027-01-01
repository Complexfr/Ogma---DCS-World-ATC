package atc_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/testkit/simkit"
)

func TestHungOrdnance(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, hung ordnance, request straight in approach")
	r.Want("avoid overflight of populated areas")
	r.Hear("Colt 1-1, hung bomb on station 4")
	r.Want("straight-in approach")
	r = simkit.NewRig(t, "parking")
	r.P.Phase, r.P.Contacted, r.P.Hung = model.PhRollout, true, "live"
	r.Hear("Batumi Ground, Colt 1-1, runway vacated")
	r.Want("isolated parking")
	r.Hear("Colt 1-1, dearm complete")
	r.Want("taxi to parking")
}

// A pilot who does not say which approach they want gets the one their cockpit can fly.
func TestApproachOfAircraft(t *testing.T) {
	for typ, want := range map[string]string{"F-4E-45MC": model.AppILS, "JF-17": model.AppILS, "UH-1H": model.AppILS, "F-5E-3": model.AppRadar, "F-100D": model.AppRadar} {
		r := simkit.NewRig(t, "inbound")
		r.S.Own.Typ = typ
		r.P.Rwy = "13"
		r.Run(1)
		r.Hear("Batumi Approach, Colt 1-1, request IFR approach")
		if r.P.IFR.App != want {
			t.Errorf("%s: %q, want %q: %s", typ, r.P.IFR.App, want, r.Last)
		}
	}
}

func TestCable(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.S.Own.Typ = "FA-18C_hornet"
	r.Run(1)
	r.Hear("Batumi Tower, Colt 1-1, brake failure, request approach end cable")
	r.Want("approach end cable indicates up")
	r.Hear("Colt 1-1, hook down")
	r.Want("cable indicates up")
	r.S.Own.Typ = "A-10C_2"
	r.Run(1)
	r.P.Cable = false
	r.Hear("Colt 1-1, request arrested landing")
	r.Want("no hook")
	r = simkit.NewRig(t, "parking")
	r.S.Own.Pos = geo.Batumi.From("13", -1000, 0)
	r.Run(1)
	r.P.Phase, r.P.Contacted = model.PhRollout, true
	r.Hear("Batumi Tower, Colt 1-1, cable, cable, cable")
	r.Want("departure end cable")
	r.Hear("Colt 1-1, in the cable")
	r.Want("runway closed")
	r.Hear("Colt 1-1, clear of the cable")
	r.Want("vacate the runway")
}

func TestReports(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	for _, x := range [][3]string{
		{"Batumi Tower, Colt 1-1, moderate turbulence at 5000 feet", "moderate turbulence at 5000 feet", "Pilot report, moderate turbulence at 5000"},
		{"Colt 1-1, flock of birds near the runway", "bird condition moderate", "Bird condition moderate"},
		{"Colt 1-1, braking action poor", "braking action poor", "braking action poor"},
		{"Colt 1-1, light icing at flight level 180", "light icing at flight level 180", "light icing"},
		{"Colt 1-1, cloud tops at 12000", "cloud tops 12000 feet", "cloud tops 12"},
		{"Colt 1-1, wind shear on final", "wind shear on final", "wind shear"},
	} {
		r.Hear(x[0])
		r.Want(x[1])
		if s := r.E.AtisText(); !strings.Contains(s, x[2]) {
			t.Errorf("ATIS: %q without %q", s, x[2])
		}
	}
	r.Hear("Colt 1-1, any pilot reports")
	r.Want("braking action poor")
	r.Now = r.Now.Add(time.Hour)
	if s := r.E.Air.AtisText(r.E.State); s != "" {
		t.Error("expired report kept:", s)
	}
}

func TestNordo(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	var l []string
	r.E.Light = func(c, m string) { l = append(l, c+"/"+m) }
	r.Hear("Batumi Ground, Colt 1-1, request no radio departure")
	r.Want("light signals")
	r.Run(3)
	r.S.Own.Pos = r.E.HoldPos(r.P, r.P.Rwy)
	r.Run(3)
	n := len(r.Out)
	at := func(x, y, alt, spd, hdg float64) {
		r.S.Own.Pos, r.S.Own.Alt, r.S.Own.Spd, r.S.Own.Hdg = geo.Batumi.From(r.P.Rwy, x, y), alt, spd, hdg
		r.Run(4)
	}
	h := geo.Batumi.RwyHdg(r.P.Rwy)
	at(-1500, 0, 1000, 250, h)
	at(-9*geo.Nm, 0, 3000, 300, h)
	at(0, 2.5*geo.Nm, 1500, 250, geo.Norm360(h+180))
	at(3*geo.Nm, 0, 1000, 150, h)
	t.Log(l)
	s := strings.Join(l, " ")
	last := 0
	for _, x := range []string{"éclats verts/autorisé à rouler", "vert fixe/autorisé à décoller", "éclats verts/reviens", "vert fixe/autorisé à atterrir"} {
		i := strings.Index(s, x)
		if i < last {
			t.Errorf("signal %q missing or out of order", x)
		}
		last = max(i, 0)
	}
	if len(r.Out) != n {
		t.Error("the tower spoke:", r.Out[n:])
	}
	// Rocking wings on arrival without having spoken.
	r = simkit.NewRig(t, "inbound")
	r.S.Own.Pos, r.S.Own.Alt = geo.Batumi.From("13", 3*geo.Nm, 0), 1500
	r.Run(1)
	for i := range 12 {
		r.E.SetBank(35 * math.Cos(float64(i)*math.Pi/2+0.1))
		r.Now = r.Now.Add(500 * time.Millisecond)
	}
	if !r.P.Nordo {
		t.Error("wing rocking not seen")
	}
}
