package atc_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

func TestFlight(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	r.Put("w", "FA-18C_hornet", "", r.E.Tr.Own.Pos.Add(geo.Vec{X: 60, Y: 60}), 33, 0, 0)
	r.Hear("Batumi Tower, Colt 1-1, flight of two, ready for departure")
	r.Cleared()
	r.Want("flight of two, 20 seconds in trail")
	r = simkit.NewRig(t, "inbound")
	o := r.E.Tr.Own
	r.Put("w", "FA-18C_hornet", "", o.Pos.Add(geo.Vec{X: 900, Y: 0}), o.AltFt, 250, o.Trk)
	r.Hear("Batumi Tower, Colt 1-1, flight of two, request overhead approach")
	if l := r.E.Others(r.P); len(l) != 0 {
		t.Error("the wingman counts as traffic")
	}
	r.Hear("Colt 1-1 initial")
	r.Want("5 seconds break interval")
	r.Hear("Colt 1-1, request split the flight for individual landings")
	r.Want("flight split approved")
	if l := r.E.Others(r.P); len(l) != 1 {
		t.Error("after the split, the wingman counts")
	}
}

func TestTankerJoin(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.S.Own.Q = nil
	tk := r.E.Tr.Own.Pos.Add(geo.DirVec(300).Mul(40 * geo.Nm))
	var said []string
	r.E.HearSide(station.Awacs, "Magic, Colt 1-1, request vector to tanker")
	r.Want("no tanker on station")
	for i := 0; i < 900; i++ {
		tk = tk.Add(geo.DirVec(20).Mul(300 * geo.Kt))
		r.Put("texaco", "KC-135", "", tk, 18000, 300, 20)
		if i == 4 {
			r.Last = ""
			r.E.HearSide(station.Awacs, "Magic, Colt 1-1, vector to tanker")
			r.Want("steer")
		}
		p := r.E.Side[station.Awacs]
		if p != nil && p.Tank != "" { // the pilot follows the headings, at 450 knots
			h := p.VecHdg
			if v := tk.Sub(r.S.Own.Pos); v.Len() < 6*geo.Nm {
				h = v.Hdg()
			}
			r.S.Own.FixedHdg, r.S.Own.Q = -1, []sim.Wp{{P: r.S.Own.Pos.Add(geo.DirVec(h).Mul(20 * geo.Nm)), Alt: 17000, Spd: 450, Tag: ""}}
		}
		n := len(r.Out)
		r.Run(1)
		said = append(said, r.Out[n:]...)
		if strings.Contains(r.Last, "you are with the tanker") {
			fmt.Println("rejoint en", i, "s")
			return
		}
	}
	t.Error("tanker never joined:", strings.Join(said, "\n"))
}

func TestGuardAndDivert(t *testing.T) {
	r := simkit.NewRig(t, "far")
	hear := func(s string) { r.Last = ""; r.E.Receive(r.P, s, []float64{243}) }
	hear("mayday mayday mayday, Colt 1-1, engine failure")
	r.Want("nearest suitable airfield Batumi")
	hear("Colt 1-1 radio check")
	r.Want("you are on guard")
	hear("Colt 1-1 I am lost, request heading")
	r.Want("field heading")
	r.Hear("Batumi Tower, Colt 1-1, request diversion")
	r.Want("diversion approved, nearest suitable airfield Kobuleti")
	r = simkit.NewRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.Hear("Colt 1-1, landing gear problem")
	r.Want("roger landing gear problem, priority landing")
	r.Hear("Colt 1-1, hydraulic failure")
	r.Want("roger hydraulic failure")
}

func TestCodesAndGear(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.Run(8)
	r.E.Regimes.SetXP(7700, false)
	r.Run(2)
	r.Want("say nature of emergency")
	r.Run(8)
	r.E.Regimes.SetXP(7600, false)
	r.Run(2)
	r.Want("transmitting in the blind")
	// Gear up on final, on an aircraft whose value is known to be reliable.
	r = simkit.NewRig(t, "hold")
	r.E.SetGear(1)
	r.E.GearAt = time.Time{}
	r.S.Place("inbound")
	r.S.Own.Pos, r.S.Own.Alt = geo.Batumi.From("13", 4*geo.Nm, 0), 1200
	r.S.Own.Hdg = geo.Batumi.RwyHdg("13")
	r.S.Own.Q = []sim.Wp{{P: geo.Batumi.From("13", 0.05*geo.Nm, 0), Alt: 40, Spd: 140, Tag: "seuil"}}
	r.Run(3)
	r.Hear("Colt 1-1 final runway 13")
	saw := false
	for i := 0; i < 120 && !saw; i++ {
		r.E.SetGear(0)
		r.Run(1)
		saw = strings.Contains(r.Last, "gear appears up")
	}
	if !saw {
		t.Error("gear up not reported")
	}
	if d, _ := geo.Batumi.Rel("13", r.E.Tr.Own.Pos); math.Abs(d) > 2*geo.Nm {
		t.Error("warned too early")
	}
}

func TestNoFly(t *testing.T) {
	r := simkit.NewRig(t, "far")
	o := r.E.Tr.Own
	lat, lon := geo.Batumi.Geo(o.Pos.Add(geo.DirVec(90).Mul(14 * geo.Nm)))
	r.E.Zones.NoFly = []model.NoFly{{Map: "Caucase", Name: "Bravo", Lat: lat, Lon: lon, Radius: 5, Range: false}}
	r.S.Own.Q = []sim.Wp{{P: o.Pos.Add(geo.DirVec(90).Mul(40 * geo.Nm)), Alt: 4000, Spd: 300, Tag: ""}}
	r.Until(60, "avertissement", r.Said("restricted area Bravo ahead"))
	r.Until(200, "entrée", r.Said("you have entered restricted area Bravo"))
	r.Until(60, "garde", r.Said("or you will be intercepted"))
	r.Until(200, "sortie", r.Said("clear of the restricted area"))
}
