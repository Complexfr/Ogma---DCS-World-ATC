package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var phrases = []struct{ text, intent, rwy, kind string }{
	{"Batumi Tower, Colt 1-1, request taxi.", "taxi", "", ""},
	{"Batumi ground colt one one ready to taxi", "taxi", "", ""},
	{"Colt 1-1, taking off runway 3-1.", "takeoff", "31", ""},
	{"Colt one one cleared for take off runway three one", "takeoff", "31", ""},
	{"Colt 1-1 rolling", "takeoff", "", ""},
	{"Holding short runway 3-1, ready for departure, Colt 1-1.", "ready", "31", ""},
	{"Holding short runun way three one, ready for departure, Colt one one", "ready", "31", ""},
	{"tower colt 11 not ready yet", "notready", "", ""},
	{"Batumi Tower, Colt 1-1, 10 miles north, inbound for touch-and-go.", "inbound", "", "tg"},
	{"Batumi tower colt one one ten miles north for landing", "landing", "", ""},
	{"Colt one one write down when run W one three", "downwind", "13", ""},
	{"Colt 1-1, right downwind runway 1-3.", "downwind", "13", ""},
	{"Colt 1-1 turning base", "base", "", ""},
	{"Colt 1-1 short final runway 13", "final", "13", ""},
	{"Colt 1-1 final, touch and go", "final", "", "tg"},
	{"Colt one cleared to land runway one three", "landing", "13", ""},
	{"Ct one one going around", "goaround", "", ""},
	{"Colt 1-1 runway vacated", "vacated", "", ""},
	{"Colt 1-1 clear of the active", "vacated", "", ""},
	{"Cold one one initial runway one three.", "initial", "13", ""},
	{"Colt 1-1 request overhead approach", "overhead", "", ""},
	{"Colt 1-1 breaking left", "break", "", ""},
	{"Batumi approach colt one one request vectors for visual approach", "vectors", "", ""},
	{"vectors to final please", "vectors", "", ""},
	{"Colt 1-1 abort approach", "abortapp", "", ""},
	{"Colt 1-1 cancel takeoff clearance", "cancel", "", ""},
	{"Colt 1-1 request ILS approach runway 13", "ifr", "13", ""},
	{"runway 13 correction 31, ready for departure", "ready", "31", ""},
	{"Colt 1-1 wilco, will report downwind", "ack", "", ""},
	{"Colt 1-1 number two, following the hornet", "ack", "", ""},
	{"Colt 1-1 traffic in sight", "sight", "", ""},
	{"Colt 1-1 negative contact", "nocontact", "", ""},
	{"any traffic around the field?", "trafficq", "", ""},
	{"mayday mayday mayday colt one one engine fire", "mayday", "", ""},
	{"Colt 1-1 request frequency change", "leave", "", ""},
	{"say again for Colt 1-1", "sayagain", "", ""},
	{"Colt 1-1 radio check", "radiocheck", "", ""},
	{"request startup", "startup", "", ""},
	{"Colt 1-1 airborne", "airborne", "", ""},
	{"Tower Colt 1-1 like to stay in the pattern for some training", "circuits", "", ""},
	{"Colt 1-1 we are heading out to the mission area", "leave", "", ""},
	{"where do I park", "taxiback", "", ""},
	{"am I good to go", "takeoff", "", ""},
	{"is anybody else flying around here", "trafficq", "", ""},
	{"Colt 1-1 say wind", "wind", "", ""},
	{"Colt 1-1 say altimeter", "altimeter", "", ""},
	{"which runway is active", "info", "", ""},
}

func TestIntents(t *testing.T) {
	for _, c := range phrases {
		p := parse(c.text, "Colt 1-1", nil, batumi)
		if p.Intent != c.intent || p.Runway != c.rwy || p.Kind != c.kind {
			t.Errorf("%q -> %s %.2f piste %q %q (2e %s %.2f) norm=%q ; attendu %s %q %q", c.text, p.Intent, p.Score, p.Runway, p.Kind, p.Alt, p.AltScore, p.Norm, c.intent, c.rwy, c.kind)
		}
	}
	if p := parse("my cat likes purple bananas", "Colt 1-1", nil, batumi); p.Score >= 0.55 {
		t.Errorf("phrase hors sujet comprise : %+v", p)
	}
}

func TestSpoken(t *testing.T) {
	for in, want := range map[string]string{
		"Colt 1-1, runway 31, wind 290 degrees 6 knots":            "Colt one one, runway three one, wind two niner zero degrees six knots",
		"F-GABC, QNH 1015, 1500 feet, traffic 11 o'clock, 3 miles": "foxtrot golf alfa bravo charlie, Q N H one zero one five, one thousand five hundred feet, traffic eleven o'clock, three miles",
		"follow F-16 on 10 mile final, altimeter 29.92":            "follow F sixteen on ten mile final, altimeter two niner niner two",
	} {
		if g := spoken(in); g != want {
			t.Errorf("%q\n  -> %q\n attendu %q", in, g, want)
		}
	}
}

// rig fait voler le simulateur à temps accéléré.
type rig struct {
	t    *testing.T
	e    *Engine
	s    *Sim
	p    *Pilot
	now  time.Time
	out  []string
	last string
}

func newRig(t *testing.T, place string) *rig {
	r := &rig{t: t, e: newEngine(batumi), s: newSim(batumi), now: time.Unix(1e9, 0)}
	r.s.Place(place)
	r.e.Now = func() time.Time { return r.now }
	r.e.Out = func(p *Pilot, s string) {
		heardMsg(p, s)
		r.last = s
		r.out = append(r.out, s)
		o := r.e.Tr.Own
		d, c := batumi.Rel("13", o.Pos)
		fmt.Printf("  [%4.0fs %-8s d=%5.1f c=%5.1f %4.0fft %3.0fkt] ATC   %s\n", r.now.Sub(time.Unix(1e9, 0)).Seconds(), p.Phase, d/nm, c/nm, o.AltFt, o.GS, s)
	}
	r.p = r.e.Pilot("own", "Colt 1-1")
	r.run(3)
	return r
}

func (r *rig) step() {
	r.now = r.now.Add(250 * time.Millisecond)
	r.s.Step(0.25, r.p)
	r.s.Feed(r.e, r.now)
	if r.now.UnixMilli()%1000 == 0 {
		r.e.Tick()
	}
}
func (r *rig) run(sec float64) {
	for i := 0; i < int(sec*4); i++ {
		r.step()
	}
}
func (r *rig) hear(s string) {
	fmt.Println("  PILOTE", s)
	r.last = ""
	r.e.Hear(r.p, s)
	echo(r.e, r.p, &r.last)
}

// cleared : « line up and wait », puis l'autorisation une fois dans l'axe.
func (r *rig) cleared() {
	r.t.Helper()
	r.want("line up and wait")
	ok := r.said("cleared for takeoff")
	r.until(400, "autorisation de décollage", ok)
	for _, s := range r.out {
		if strings.Contains(s, "cleared for takeoff") {
			r.last = s
		}
	}
}
func (r *rig) want(sub string) {
	r.t.Helper()
	if !strings.Contains(r.last, sub) {
		r.t.Errorf("réponse %q, attendu %q", r.last, sub)
	}
}
func (r *rig) until(sec float64, what string, f func() bool) {
	r.t.Helper()
	for i := 0; i < int(sec*4); i++ {
		if f() {
			return
		}
		r.step()
	}
	d, c := batumi.Rel("13", r.e.Tr.Own.Pos)
	r.t.Fatalf("délai dépassé : %s (phase %s, d=%.1f c=%.1f)", what, r.p.Phase, d/nm, c/nm)
}
func (r *rig) said(sub string) func() bool {
	n := len(r.out)
	return func() bool {
		for _, s := range r.out[n:] {
			if strings.Contains(s, sub) {
				return true
			}
		}
		return false
	}
}
func (r *rig) leg(l string) func() bool {
	return func() bool { x, _ := r.e.Tr.Own.Leg(batumi, "13"); return x == l }
}
func (r *rig) stopped() bool { return r.e.Tr.Own.GS < 1 }

func TestDepartureAndUnauthorised(t *testing.T) {
	r := newRig(t, "parking")
	r.hear("Batumi Tower, Colt 1-1, request taxi for departure")
	r.want("holding point Delta, runway 31")
	r.hear("Holding point Delta runway 13, Colt 1-1")
	r.want("negative, runway 31")
	r.hear("runway 31 Colt 1-1")
	r.want("")
	if r.last != "" {
		t.Error("collationnement non silencieux")
	}
	r.run(10)
	r.until(200, "arrêt", r.stopped)
	r.hear("Colt 1-1 taking off")
	r.cleared()
	r.hear("taking off runway 31")
	r.want("")
	if r.last != "" {
		t.Error("collationnement non silencieux")
	}
	r.until(250, "envol", func() bool { return r.p.Phase == phDep })
	r.until(300, "sortie", r.said("frequency change approved"))
}

func TestHoldForFinal(t *testing.T) {
	r := newRig(t, "hold")
	r.s.Scenario("final")
	r.run(3)
	r.hear("ready for departure")
	r.want("hold short runway 31, traffic F-16 on")
	r.hear("holding short")
	busy := false
	r.until(300, "autorisation", func() bool {
		if r.p.Phase == phTakeoff {
			for _, n := range r.e.Tr.List() {
				busy = busy || n.onRunway(batumi) || !n.Ground
			}
			return true
		}
		return false
	})
	if busy {
		t.Error("autorisé avec du trafic")
	}
}

func TestArrivalLanding(t *testing.T) {
	r := newRig(t, "inbound")
	r.hear("Batumi tower Colt 1-1 10 miles north inbound for landing")
	r.want("runway 13")
	r.until(300, "finale", r.leg("final"))
	r.hear("Colt 1-1 final")
	r.want("cleared to land")
	r.until(300, "dégagement", r.said("vacate"))
	r.until(120, "arrêt", func() bool { return !r.e.Tr.Own.onRunway(batumi) })
	r.hear("runway vacated")
	r.want("taxi to parking")
}

func TestRunwayBlockedGoAround(t *testing.T) {
	r := newRig(t, "downwind")
	r.s.Scenario("runway")
	r.s.NPC[0].wait = 400
	r.run(3)
	r.hear("Colt 1-1 right downwind runway 13")
	r.want("report base")
	r.until(200, "finale", r.leg("final"))
	r.hear("final runway 13")
	r.want("continue approach")
	r.until(200, "remise de gaz", r.said("go around"))
	for _, s := range r.out {
		if strings.Contains(s, "cleared to land") {
			t.Error("autorisé sur piste occupée")
		}
	}
	r.hear("going around")
}

func TestTouchAndGo(t *testing.T) {
	r := newRig(t, "downwind")
	r.hear("downwind runway 13 for touch and go")
	r.until(200, "finale", r.leg("final"))
	r.hear("final")
	r.want("cleared touch and go")
	r.until(200, "circuit", r.said("report downwind"))
	r.until(200, "vent arrière", r.leg("downwind"))
	r.hear("downwind, full stop")
	r.want("report base")
	r.until(300, "clairance automatique", r.said("cleared to land"))
	r.until(200, "roulage", r.said("vacate"))
}

func TestVectors(t *testing.T) {
	r := newRig(t, "far")
	r.hear("Batumi approach Colt 1-1 request vectors for visual approach")
	r.want("radar contact")
	r.until(600, "approche à vue", r.said("cleared visual approach"))
	r.until(400, "atterrissage autorisé", r.said("cleared to land"))
}

func TestOverhead(t *testing.T) {
	r := newRig(t, "inbound")
	r.hear("Colt 1-1 request overhead approach")
	r.want("report 5 mile initial")
	r.until(300, "initial", r.leg("final"))
	r.hear("Colt 1-1 initial")
	r.want("break approved")
	r.until(300, "clairance", r.said("cleared to land"))
}

func TestConflictAdvisory(t *testing.T) {
	r := newRig(t, "far")
	r.hear("inbound for landing")
	r.run(10)
	r.s.Scenario("conflict")
	r.until(60, "trafic signalé", r.said("traffic"))
	r.hear("looking")
	r.want("traffic")
	r.hear("traffic in sight")
	r.want("visual separation")
}

func TestBusyPattern(t *testing.T) {
	r := newRig(t, "inbound")
	r.s.Scenario("busy")
	r.hear("inbound for landing")
	r.until(300, "finale", r.leg("final"))
	r.hear("final")
	r.until(900, "atterrissage", r.said("vacate"))
}

// Sans aucune position, l'ATC guide quand même, d'après les annonces.
func TestNoPosition(t *testing.T) {
	r := newRig(t, "parking")
	r.e.Tr.Own = nil
	r.e.Out = func(p *Pilot, s string) { r.last = s; fmt.Println("  ATC", s) }
	for _, x := range [][2]string{{"request taxi", "taxi to holding"}, {"ready for departure", "line up and wait"}, {"immediate departure", "cleared for takeoff"}, {"taking off", ""}, {"Colt 1-1 leaving the frequency", "frequency change approved"},
		{"Colt 1-1 8 miles north inbound for landing", "join right downwind"}, {"right downwind", "report base"}, {"turning final", "cleared to land"}, {"cleared to land runway 13", ""}, {"runway vacated", "taxi to parking"},
		{"request traffic information", "not available"}} {
		r.now = r.now.Add(50 * time.Second)
		if strings.HasPrefix(x[0], "cleared") || x[0] == "taking off" {
			r.now = r.now.Add(-46 * time.Second)
		}
		r.e.Tr.SeesOthers = false
		r.hear(x[0])
		r.want(x[1])
	}
}

// Un avion bien placé en finale oblige à prolonger la vent arrière.
func TestExtendDownwind(t *testing.T) {
	r := newRig(t, "downwind")
	r.s.Own.q = []wp{{batumi.From("13", 12*nm, 1.6*nm), 1500, 200, ""}}
	r.s.npc("F-16C_50", batumi.From("13", 5.5*nm, 0), 1700, 150, r.s.npcLand(5.5*nm)...)
	r.run(3)
	r.hear("right downwind runway 13")
	r.want("extend downwind")
	r.hear("extending downwind")
	if r.last != "" {
		t.Error("réponse inutile", r.last)
	}
	r.until(200, "virage en base", r.said("turn base now"))
}

func TestCollisionAlertAndIncursion(t *testing.T) {
	r := newRig(t, "inbound")
	r.hear("inbound for landing")
	o := r.s.Own
	r.s.Scenario("conflict")
	r.until(120, "alerte", r.said("traffic alert"))
	_ = o
	r = newRig(t, "hold")
	r.hear("request taxi")
	r.s.Scenario("final")
	r.run(8)
	r.s.Own.q = []wp{{batumi.From("31", 100, 0), 0, 15, ""}}
	r.until(60, "incursion", r.said("without clearance"))
}

func TestCorrections(t *testing.T) {
	r := newRig(t, "hold")
	r.hear("ready for departure runway 22")
	r.want("no runway 22")
	r.hear("banana helicopter spoon")
	r.want("say again")
	r.hear("am I good to go")
	r.cleared()
	r = newRig(t, "hold")
	r.hear("request ILS approach")
	r.want("cleared to the training area")
	r = newRig(t, "parking")
	r.hear("ready for departure")
	r.want("taxi to holding point")
	r = newRig(t, "parking")
	r.hear("request taxi for circuits")
	r.want("holding point Alpha, runway 13, via Whiskey, expect backtrack")
	r.run(20)
	r.until(200, "arrêt", r.stopped)
	r.hear("ready")
	r.want("backtrack approved")
	r.until(600, "vent arrière", func() bool { return !r.e.Tr.Own.Ground && r.leg("downwind")() })
}
