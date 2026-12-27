package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func (r *rig) put(id, typ, side string, pos Vec, ft0, gs, trk float64) {
	for i := 3; i >= 0; i-- {
		la, lo := r.e.F.Geo(pos.Add(dirVec(trk).Mul(-gs * kt * float64(i))))
		o := Obs{ID: id, Type: typ, Side: side, Lat: la, Lon: lo, AltM: ft0 * ft, AGLm: 500}
		if gs < 30 {
			o.AGLm = 2
		}
		r.e.Tr.Put(o, r.now.Add(-time.Duration(i)*time.Second))
	}
}

func TestFlight(t *testing.T) {
	r := newRig(t, "hold")
	r.put("w", "FA-18C_hornet", "", r.e.Tr.Own.Pos.Add(Vec{60, 60}), 33, 0, 0)
	r.hear("Batumi Tower, Colt 1-1, flight of two, ready for departure")
	r.cleared()
	r.want("flight of two, 20 seconds in trail")
	r = newRig(t, "inbound")
	o := r.e.Tr.Own
	r.put("w", "FA-18C_hornet", "", o.Pos.Add(Vec{900, 0}), o.AltFt, 250, o.Trk)
	r.hear("Batumi Tower, Colt 1-1, flight of two, request overhead approach")
	if l := r.e.others(r.p); len(l) != 0 {
		t.Error("l'ailier compte comme trafic")
	}
	r.hear("Colt 1-1 initial")
	r.want("5 seconds break interval")
	r.hear("Colt 1-1, request split the flight for individual landings")
	r.want("flight split approved")
	if l := r.e.others(r.p); len(l) != 1 {
		t.Error("après la séparation, l'ailier compte")
	}
}

func TestTankerJoin(t *testing.T) {
	r := newRig(t, "far")
	r.s.Own.q = nil
	tk := r.e.Tr.Own.Pos.Add(dirVec(300).Mul(40 * nm))
	var said []string
	r.e.HearSide(svcAwacs, "Magic, Colt 1-1, request vector to tanker")
	r.want("no tanker on station")
	for i := 0; i < 900; i++ {
		tk = tk.Add(dirVec(20).Mul(300 * kt))
		r.put("texaco", "KC-135", "", tk, 18000, 300, 20)
		if i == 4 {
			r.last = ""
			r.e.HearSide(svcAwacs, "Magic, Colt 1-1, vector to tanker")
			r.want("steer")
		}
		p := r.e.Side[svcAwacs]
		if p != nil && p.tank != "" { // le pilote suit les caps, à 450 noeuds
			h := p.vecHdg
			if v := tk.Sub(r.s.Own.pos); v.Len() < 6*nm {
				h = v.Hdg()
			}
			r.s.Own.fixedHdg, r.s.Own.q = -1, []wp{{r.s.Own.pos.Add(dirVec(h).Mul(20 * nm)), 17000, 450, ""}}
		}
		n := len(r.out)
		r.run(1)
		said = append(said, r.out[n:]...)
		if strings.Contains(r.last, "you are with the tanker") {
			fmt.Println("rejoint en", i, "s")
			return
		}
	}
	t.Error("ravitailleur jamais rejoint :", strings.Join(said, "\n"))
}

func TestGuardAndDivert(t *testing.T) {
	r := newRig(t, "far")
	hear := func(s string) { r.last = ""; r.e.Receive(r.p, s, []float64{243}) }
	hear("mayday mayday mayday, Colt 1-1, engine failure")
	r.want("nearest suitable airfield Batumi")
	hear("Colt 1-1 radio check")
	r.want("you are on guard")
	hear("Colt 1-1 I am lost, request heading")
	r.want("field heading")
	r.hear("Batumi Tower, Colt 1-1, request diversion")
	r.want("diversion approved, nearest suitable airfield Kobuleti")
	r = newRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.hear("Colt 1-1, landing gear problem")
	r.want("roger landing gear problem, priority landing")
	r.hear("Colt 1-1, hydraulic failure")
	r.want("roger hydraulic failure")
}

func TestCodesAndGear(t *testing.T) {
	r := newRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.run(8)
	r.e.SetXP(7700, false)
	r.run(2)
	r.want("say nature of emergency")
	r.run(8)
	r.e.SetXP(7600, false)
	r.run(2)
	r.want("transmitting in the blind")
	// Train rentré en finale, sur un avion dont la valeur est connue fiable.
	r = newRig(t, "hold")
	r.e.SetGear(1)
	r.e.GearAt = time.Time{}
	r.s.Place("inbound")
	r.s.Own.pos, r.s.Own.alt = batumi.From("13", 4*nm, 0), 1200
	r.s.Own.hdg = batumi.RwyHdg("13")
	r.s.Own.q = []wp{{batumi.From("13", 0.05*nm, 0), 40, 140, "seuil"}}
	r.run(3)
	r.hear("Colt 1-1 final runway 13")
	saw := false
	for i := 0; i < 120 && !saw; i++ {
		r.e.SetGear(0)
		r.run(1)
		saw = strings.Contains(r.last, "gear appears up")
	}
	if !saw {
		t.Error("train rentré non signalé")
	}
	if d, _ := batumi.Rel("13", r.e.Tr.Own.Pos); math.Abs(d) > 2*nm {
		t.Error("prévenu trop tôt")
	}
}

func TestNoFly(t *testing.T) {
	r := newRig(t, "far")
	o := r.e.Tr.Own
	lat, lon := batumi.Geo(o.Pos.Add(dirVec(90).Mul(14 * nm)))
	r.e.NoFly = []NoFly{{Map: "Caucase", Name: "Bravo", Lat: lat, Lon: lon, Radius: 5, Range: false}}
	r.s.Own.q = []wp{{o.Pos.Add(dirVec(90).Mul(40 * nm)), 4000, 300, ""}}
	r.until(60, "avertissement", r.said("restricted area Bravo ahead"))
	r.until(200, "entrée", r.said("you have entered restricted area Bravo"))
	r.until(60, "garde", r.said("or you will be intercepted"))
	r.until(200, "sortie", r.said("clear of the restricted area"))
}
