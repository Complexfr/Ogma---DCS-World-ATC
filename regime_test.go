package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
)

// route talks to an en-route unit of the active airfield's region.
func (r *rig) route(svc, s string) {
	r.t.Helper()
	r.on(zoneOf[r.e.F].freqs(svc)[0], s)
}

func (r *rig) on(f float64, s string) {
	r.t.Helper()
	println("  PILOTE", s)
	r.last = ""
	if m := r.e.Receive(r.p, s, []float64{f}); m != "" {
		r.t.Errorf("%q on %.3f: %s", s, f, m)
	}
	r.p = r.e.Pilot("own", "Colt 1-1")
}

// crowd puts n aircraft around the pilot, 15 nautical miles away.
func (r *rig) crowd(n int) {
	o := r.e.Tr.Own
	for i := 0; i < n; i++ {
		p := o.Pos.Add(dirVec(float64(i * 360 / n)).Mul(15 * nm))
		x := r.s.npc("F-16C_50", p, 18000, 300)
		x.hdg, x.loop = float64(i*360/n), true
		x.q = []wp{{p.Add(dirVec(x.hdg).Mul(200 * nm)), 18000, 300, ""}}
	}
	r.run(3)
}

func TestZones(t *testing.T) {
	for _, z := range zones {
		if z.Old {
			continue
		}
		for _, svc := range []string{svcCivil, svcMilitary} {
			var a *Airfield
			for f, x := range zoneOf {
				if x == z {
					a = f
				}
			}
			if a == nil {
				t.Fatalf("%s/%s: no airfield", z.Map, z.Name)
			}
			said := z.station(svc)
			if g, s := routeStation(strings.Fields(strings.ToLower(said+" colt")), a); s != svc || len(g) != 1 {
				t.Errorf("%s: %q read as %q, left over %v", z.Map, said, s, g)
			}
			if strings.HasSuffix(freqWords(z.freqs(svc)[0]), ".") {
				t.Error(z.station(svc))
			}
			for _, x := range z.freqs(svc) {
				if k := x / 0.025; math.Abs(k-math.Round(k)) > 1e-6 {
					t.Errorf("%s %s: %.3f off the 25 kHz step", z.Name, svc, x)
				}
				for _, f := range fields {
					for _, s := range []string{svcTower, svcGround, svcApproach} {
						for _, y := range f.Freqs(s) {
							if f.Map == z.Map && math.Abs(x-y) < 0.05 {
								t.Errorf("%s %.3f too close to %s %s", z.Name, x, f.Name, s)
							}
						}
					}
				}
			}
		}
	}
	for f, z := range zoneOf {
		if z == nil {
			t.Errorf("%s %s without a region", f.Map, f.Name)
		}
	}
	for _, z := range zones { // all the airfield names exist
		for _, n := range z.Fields {
			if fieldNamed(z.Map, n) == nil {
				t.Errorf("%s: %s unknown", z.Map, n)
			}
		}
	}
}

func TestCivilToMilitary(t *testing.T) {
	r := newRig(t, "far")
	r.tuned("approach", "Batumi Approach, Colt 1-1, request civil control")
	r.want("contact Tbilisi Radar on 125.75")
	r.run(8)
	r.route(svcCivil, "Tbilisi Radar, Colt 1-1, VFR")
	r.want("civil V F R, maintain V M C")
	civ := r.p.Code
	if len(civ) != 4 || r.p.CodeV {
		t.Error("individual code expected:", civ)
	}
	r.run(10)
	r.route(svcCivil, "Colt 1-1, request military control, tactical")
	r.want("civil V F R terminated, contact Georgia Military")
	r.run(8)
	r.route(svcMilitary, "Georgia Military, Colt 1-1, with you")
	r.want("military tactical, operate at own discretion")
	r.want("squawk " + r.p.Code + ", mode 1 code ")
	r.want("mode 4 on")
	if r.p.CodeV || len(r.p.Code) != 4 || r.p.Code == civ {
		t.Error("individual code expected:", r.p.Code)
	}
	r.run(10)
	r.route(svcMilitary, "Colt 1-1, operations complete, request IFR to Kutaisi")
	r.want("tactical phase terminated, cleared direct Kutaisi")
	r.run(10)
	r.route(svcMilitary, "Colt 1-1, request civil control IFR")
	r.want("military I F R terminated, contact Tbilisi Radar")
	r.run(8)
	r.route(svcCivil, "Tbilisi Radar, Colt 1-1")
	r.want("civil I F R")
	r.want("cleared direct Kutaisi")
	r.run(10)
	r.route(svcCivil, "Colt 1-1, request landing at Batumi")
	r.want("contact Batumi Approach")
	r.run(8)
	r.tuned("approach", "Batumi Approach, Colt 1-1, with you")
	if strings.Contains(r.last, "Radar on") || r.last == "" {
		t.Errorf("sent back: %q", r.last)
	}
}

func TestGroundMilitary(t *testing.T) {
	r := newRig(t, "parking")
	r.tuned("ground", "Batumi Ground, Colt 1-1, request military VFR departure")
	r.want("military V F R approved, squawk 00")
	r.want("contact Georgia Military")
}

func TestIdentDensity(t *testing.T) {
	r := newRig(t, "far")
	r.route(svcCivil, "Tbilisi Radar, Colt 1-1, VFR") // alone: no ident
	r.want("civil V F R")
	if strings.Contains(r.last, "ident,") || strings.Contains(r.last, " ident") {
		t.Error("ident requested without traffic:", r.last)
	}

	r = newRig(t, "far")
	r.crowd(4)
	r.route(svcMilitary, "Georgia Military, Colt 1-1, tactical")
	r.want("squawk ")
	r.want(" ident")
	r.run(5)
	r.route(svcMilitary, "squawk ident, Colt 1-1")
	r.want("ident observed, ")
	r.want("military tactical")
	n := r.said("squawk ident")
	r.run(400)
	if n() {
		t.Error("new ident in medium traffic")
	}

	r = newRig(t, "far")
	r.crowd(12)
	r.route(svcCivil, "Tbilisi Radar, Colt 1-1, VFR")
	r.want(" ident")
	r.e.SetXP(0, true) // SRS sees the ident
	r.until(20, "ident lu", r.said("ident observed"))
	n = r.said("squawk ident")
	r.until(400, "nouvel ident en trafic dense", n)
}

func TestIdentSilent(t *testing.T) {
	r := newRig(t, "far")
	r.crowd(4)
	r.route(svcCivil, "Tbilisi Radar, Colt 1-1, VFR")
	r.want(" ident")
	r.until(60, "relance", r.said("ident not observed"))
	r.until(60, "identifié par la position", r.said("identified by position"))
}

func TestWrongCode(t *testing.T) {
	r := newRig(t, "far")
	r.route(svcMilitary, "Georgia Military, Colt 1-1, tactical")
	code := 1234
	if r.p.Code == "1234" { // codes are drawn at random
		code = 4321
	}
	f := r.said(fmt.Sprint("I read ", code))
	for i := 0; i < 60 && !f(); i++ {
		r.e.SetXP(code, false)
		r.run(1)
	}
	if !f() {
		t.Error("wrong code not reported")
	}
}

func TestSRSTransponder(t *testing.T) {
	var s srsState
	if err := json.Unmarshal([]byte(`{"RadioInfo":{"iff":{"control":0,"status":2,"mode1":-1,"mode2":-1,"mode3":4521,"mode4":true,"mic":-1},"unit":"FA-18C_hornet"}}`), &s); err != nil {
		t.Fatal(err)
	}
	if x := s.RadioInfo.IFF; x == nil || x.Mode3 != 4521 || x.Status != 2 {
		t.Error("SRS transponder:", x)
	}
}

func TestTheatres(t *testing.T) {
	for _, c := range []struct{ m, f, say, want string }{
		{"Nevada", "Mesquite", "Nellis Control, Colt 1-1, tactical", "cleared to operate in the range, military assumes responsibility for separation"},
		{"Allemagne", "Ramstein", "Germany Military, Colt 1-1, tactical", "operational air traffic tactical"},
		{"Irak", "Al Taji", "Kingpin, Colt 1-1, tactical", "military tactical"},
	} {
		r := newRig(t, "far")
		f := fieldNamed(c.m, c.f)
		r.e.SetField(f)
		r.s.Move(f)
		r.p = r.e.Pilot("own", "Colt 1-1")
		r.run(3)
		r.route(svcMilitary, c.say)
		r.want(c.want)
	}
	r := newRig(t, "far")
	f := fieldNamed("Nevada", "Mesquite")
	r.e.SetField(f)
	r.s.Move(f)
	r.p = r.e.Pilot("own", "Colt 1-1")
	r.run(3)
	r.route(svcCivil, "Los Angeles Center, Colt 1-1, VFR")
	r.run(10)
	r.route(svcCivil, "Colt 1-1, leaving frequency")
	r.want("squawk 1200")
	for _, f := range fields {
		if f.Map == "Normandie" {
			e := newEngine(f)
			if zoneOf[f].Civ != "" || len(e.listeners([]float64{125.05})) != 0 {
				t.Error("en-route control in Normandy")
			}
			break
		}
	}
}

// Do the new requests get through speech recognition?
func TestRegimeVoice(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("models missing")
	}
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	fr, err := newSynthFile("/tmp/m/vits-piper-fr_FR-tom-medium", "fr_FR-tom-medium.onnx", 2)
	if err != nil {
		t.Fatal(err)
	}
	en, err := newSynth(d+"/tts", 2)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := newRecognizer(d+"/stt", 4)
	if err != nil {
		t.Fatal(err)
	}
	ok, n := map[string]int{}, 0
	for i, c := range []struct{ s, want, reg string }{
		{"Tbilisi Radar, Colt one one, request V F R", "", ""},
		{"Colt one one, request military control", "regime", regCAM},
		{"Colt one one, request switch to civil control", "regime", regCAG},
		{"Georgia Military, Colt one one, request tactical", "regime", regCAM},
		{"Colt one one, request civil I F R to Kutaisi", "regime", regCAG},
		{"Colt one one, operations complete", "opsdone", ""},
		{"Colt one one, squawking four five two one", "squawking", ""},
		{"Colt one one, squawk ident", "squawking", ""},
		{"Colt one one, request operational air traffic V F R", "regime", regCAM},
		{"Colt one one, request general air traffic I F R", "regime", regCAG},
	} {
		n++
		for _, v := range []string{"anglais", "accent"} {
			a, sr := []float32(nil), 0
			if v == "anglais" {
				a, sr = en.Say(c.s, (i*71)%900, 1.1)
			} else {
				a, sr = fr.sayFrench(c.s, 0, 0, 1.05)
			}
			x := rec.Transcribe(a, sr)
			q := parse(x, "Colt 1-1", nil, batumi)
			reg, _ := regimeOf(q.Norm)
			if (c.want == "" && q.Svc == svcCivil) || c.want != "" && q.Intent == c.want && (c.reg == "" || reg == c.reg) {
				ok[v]++
			} else {
				t.Logf("%s %q heard %q -> %s %s %.2f [%s]", v, c.s, x, q.Intent, reg, q.Score, q.Norm)
			}
		}
	}
	t.Log(ok, "of", n)
}
