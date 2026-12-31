package atc_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/testkit/simkit"
)

func TestDepartureAndUnauthorised(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.Hear("Batumi Tower, Colt 1-1, request taxi for departure")
	r.Want("holding point Delta, runway 31")
	r.Hear("Holding point Delta runway 13, Colt 1-1")
	r.Want("negative, runway 31")
	r.Hear("runway 31 Colt 1-1")
	r.Want("")
	if r.Last != "" {
		t.Error("readback not silent")
	}
	r.Run(10)
	r.Until(200, "stop", r.Stopped)
	r.Hear("Colt 1-1 taking off")
	r.Cleared()
	r.Hear("taking off runway 31")
	r.Want("")
	if r.Last != "" {
		t.Error("readback not silent")
	}
	r.Until(250, "envol", func() bool { return r.P.Phase == model.PhDep })
	r.Until(300, "sortie", r.Said("frequency change approved"))
}

func TestHoldForFinal(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	r.S.Scenario("final")
	r.Run(3)
	r.Hear("ready for departure")
	r.Want("hold short runway 31, traffic F-16 on")
	r.Hear("holding short")
	busy := false
	r.Until(300, "autorisation", func() bool {
		if r.P.Phase == model.PhTakeoff {
			for _, n := range r.E.Tr.List() {
				busy = busy || n.OnRunway(geo.Batumi) || !n.Ground
			}
			return true
		}
		return false
	})
	if busy {
		t.Error("cleared with traffic")
	}
}

func TestArrivalLanding(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.Hear("Batumi tower Colt 1-1 10 miles north inbound for landing")
	r.Want("runway 13")
	r.Until(300, "finale", r.Leg("final"))
	r.Hear("Colt 1-1 final")
	r.Want("cleared to land")
	r.Until(300, "dégagement", r.Said("vacate"))
	r.Until(120, "stop", func() bool { return !r.E.Tr.Own.OnRunway(geo.Batumi) })
	r.Hear("runway vacated")
	r.Want("taxi to parking")
}

func TestRunwayBlockedGoAround(t *testing.T) {
	r := simkit.NewRig(t, "downwind")
	r.S.Scenario("runway")
	r.S.NPC[0].Wait = 400
	r.Run(3)
	r.Hear("Colt 1-1 right downwind runway 13")
	r.Want("report base")
	r.Until(200, "finale", r.Leg("final"))
	r.Hear("final runway 13")
	r.Want("continue approach")
	r.Until(200, "remise de gaz", r.Said("go around"))
	for _, s := range r.Out {
		if strings.Contains(s, "cleared to land") {
			t.Error("cleared on an occupied runway")
		}
	}
	r.Hear("going around")
}

func TestTouchAndGo(t *testing.T) {
	r := simkit.NewRig(t, "downwind")
	r.Hear("downwind runway 13 for touch and go")
	r.Until(200, "finale", r.Leg("final"))
	r.Hear("final")
	r.Want("cleared touch and go")
	r.Until(200, "circuit", r.Said("report downwind"))
	r.Until(200, "downwind", r.Leg("downwind"))
	r.Hear("downwind, full stop")
	r.Want("report base")
	r.Until(300, "clairance automatique", r.Said("cleared to land"))
	r.Until(200, "roulage", r.Said("vacate"))
}

func TestVectors(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Hear("Batumi approach Colt 1-1 request vectors for visual approach")
	r.Want("radar contact")
	r.Until(600, "visual approach", r.Said("cleared visual approach"))
	r.Until(400, "cleared to land", r.Said("cleared to land"))
}

func TestOverhead(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.Hear("Colt 1-1 request overhead approach")
	r.Want("report 5 mile initial")
	r.Until(300, "initial", r.Leg("final"))
	r.Hear("Colt 1-1 initial")
	r.Want("break approved")
	r.Until(300, "clairance", r.Said("cleared to land"))
}

func TestConflictAdvisory(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Hear("inbound for landing")
	r.Run(10)
	r.S.Scenario("conflict")
	r.Until(60, "traffic called", r.Said("traffic"))
	r.Hear("looking")
	r.Want("traffic")
	r.Hear("traffic in sight")
	r.Want("visual separation")
}

func TestBusyPattern(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.S.Scenario("busy")
	r.Hear("inbound for landing")
	r.Until(300, "finale", r.Leg("final"))
	r.Hear("final")
	r.Until(900, "atterrissage", r.Said("vacate"))
}

// Without any position, ATC still guides, from the pilot's reports.
func TestNoPosition(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.E.Tr.Own = nil
	r.E.Out = func(p *model.Pilot, s string) { r.Last = s; fmt.Println("  ATC", s) }
	for _, x := range [][2]string{{"request taxi", "taxi to holding"}, {"ready for departure", "line up and wait"}, {"immediate departure", "cleared for takeoff"}, {"taking off", ""}, {"Colt 1-1 leaving the frequency", "frequency change approved"},
		{"Colt 1-1 8 miles north inbound for landing", "join right downwind"}, {"right downwind", "report base"}, {"turning final", "cleared to land"}, {"cleared to land runway 13", ""}, {"runway vacated", "taxi to parking"},
		{"request traffic information", "not available"}} {
		r.Now = r.Now.Add(50 * time.Second)
		if strings.HasPrefix(x[0], "cleared") || x[0] == "taking off" {
			r.Now = r.Now.Add(-46 * time.Second)
		}
		r.E.Tr.SeesOthers = false
		r.Hear(x[0])
		r.Want(x[1])
	}
}

// An aircraft established on final forces an extended downwind.
func TestExtendDownwind(t *testing.T) {
	r := simkit.NewRig(t, "downwind")
	r.S.Own.Q = []sim.Wp{{P: geo.Batumi.From("13", 12*geo.Nm, 1.6*geo.Nm), Alt: 1500, Spd: 200, Tag: ""}}
	r.S.Npc("F-16C_50", geo.Batumi.From("13", 5.5*geo.Nm, 0), 1700, 150, r.S.NpcLand(5.5*geo.Nm)...)
	r.Run(3)
	r.Hear("right downwind runway 13")
	r.Want("extend downwind")
	r.Hear("extending downwind")
	if r.Last != "" {
		t.Error("needless reply", r.Last)
	}
	r.Until(200, "virage en base", r.Said("turn base now"))
}

func TestCollisionAlertAndIncursion(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.Hear("inbound for landing")
	o := r.S.Own
	r.S.Scenario("conflict")
	r.Until(120, "alerte", r.Said("traffic alert"))
	_ = o
	r = simkit.NewRig(t, "hold")
	r.Hear("request taxi")
	r.S.Scenario("final")
	r.Run(8)
	r.S.Own.Q = []sim.Wp{{P: geo.Batumi.From("31", 100, 0), Alt: 0, Spd: 15, Tag: ""}}
	r.Until(60, "incursion", r.Said("without clearance"))
}

func TestCorrections(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	r.Hear("ready for departure runway 22")
	r.Want("no runway 22")
	r.Hear("banana helicopter spoon")
	r.Want("say again")
	r.Hear("am I good to go")
	r.Cleared()
	r = simkit.NewRig(t, "hold")
	r.Hear("request ILS approach")
	r.Want("cleared to the training area")
	r = simkit.NewRig(t, "parking")
	r.Hear("ready for departure")
	r.Want("taxi to holding point")
	r = simkit.NewRig(t, "parking")
	r.Hear("request taxi for circuits")
	r.Want("holding point Alpha, runway 13, via Whiskey, expect backtrack")
	r.Run(20)
	r.Until(200, "stop", r.Stopped)
	r.Hear("ready")
	r.Want("backtrack approved")
	r.Until(600, "downwind", func() bool { return !r.E.Tr.Own.Ground && r.Leg("downwind")() })
}
