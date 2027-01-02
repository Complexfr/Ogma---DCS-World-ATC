package atc_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/ambiance"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/testkit/simkit"
)

func surRig(t *testing.T, place string) *simkit.Rig {
	r := simkit.NewRig(t, place)
	r.E.Surprises.Surprise, r.E.Surprises.Often = true, ambiance.SurpriseEvery(20)
	return r
}

func talksText(l []*model.Talk) (s string) {
	for _, k := range l {
		for _, x := range k.Lines {
			s += k.Svc + " | " + x.Text + "\n"
		}
	}
	return
}

func TestSurpriseTiming(t *testing.T) {
	r := surRig(t, "parking")
	r.Run(2)
	d := r.E.Air.Sur.Next.Sub(r.Now)
	if d < 9*time.Minute || d > 31*time.Minute {
		t.Error("due time:", d)
	}
	r.Run(40 * 60)
	if r.E.Air.Sur.Kind != "" {
		t.Error("surprise at parking, without contact")
	}
}

func TestSurpriseKinds(t *testing.T) {
	for _, k := range []string{"detresse", "piste", "ferme"} {
		for _, fr := range []bool{false, true} {
			r := surRig(t, "inbound")
			r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
			r.Run(10)
			r.E.French = fr
			r.E.Surprises.SurpriseStart(r.P, k)
			said := talksText(r.E.Banter.Chatter(true, nil))
			t.Log(k, said)
			if (k == "detresse") != strings.Contains(strings.ToLower(said), "mayday mayday mayday") {
				t.Error(k, "distress call:", said)
			}
			n := len(r.Out)
			r.Run(40)
			all := strings.Join(r.Out[n:], "\n")
			if w := map[bool]string{false: "closed", true: "fermée"}[fr]; !strings.Contains(all, w) {
				t.Errorf("%s : %q", k, all)
			}
			if r.E.ShutView() == "" || !strings.HasSuffix(r.E.ShutView(), "Imprévu d'Ogma.") {
				t.Error("window:", r.E.ShutView())
			}
			if k == "ferme" {
				if !fr {
					r.Hear("Colt 1-1, request divert")
					r.Want("diversion approved")
				}
				continue
			}
			for i := 0; i < 600 && r.E.Air.Sur.Kind != ""; i++ {
				r.Run(1)
				r.S.Own.Pos = r.E.F.Center().Add(geo.Vec{X: 12 * geo.Nm, Y: 8 * geo.Nm})
			}
			r.Run(10)
			if r.E.Shut(r.E.F) != nil || !slices.ContainsFunc(r.Out, func(s string) bool { return strings.Contains(s, "resume approach") || strings.Contains(s, "reprenez") }) {
				t.Error(k, "runway not given back:", r.Out[n:])
			}
			if r.E.Air.Sur.Next.Sub(r.Now) < 5*time.Minute {
				t.Error("two surprises in a row")
			}
		}
	}
}

// A real problem of the pilot, or a real aircraft landing, comes first.
func TestSurpriseYields(t *testing.T) {
	for _, say := range []string{"mayday mayday mayday, engine failure", "minimum fuel", "pan pan pan"} {
		r := surRig(t, "inbound")
		r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
		r.Run(10)
		r.E.Surprises.SurpriseStart(r.P, "piste")
		r.Run(10)
		r.Hear("Batumi Tower, Colt 1-1, " + say)
		if r.E.Shut(r.E.F) != nil || r.E.Air.Sur.Kind != "" {
			t.Error("runway still closed after", say)
		}
		r.Run(5)
		if r.E.Surprises.Surprisable() != nil {
			t.Error("new surprise during an emergency")
		}
	}
	r := surRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.Run(5)
	r.E.Surprises.SurpriseStart(r.P, "piste")
	r.Run(5)
	r.S.Npc("F-16C_50", r.S.F.From(r.S.F.ArrCalm, 2.5*geo.Nm, 0), 800, 150, r.S.NpcLand(2.5*geo.Nm)...)
	r.Run(8)
	if r.E.Shut(r.E.F) != nil {
		t.Error("an aircraft is landing on a closed runway")
	}
}

// Nobody is surprised on short final, when lining up or on takeoff.
func TestSurpriseWhen(t *testing.T) {
	r := surRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.Run(12)
	if r.E.Surprises.Surprisable() == nil {
		t.Fatal("arrival not selected")
	}
	r.P.Phase = model.PhCleared
	r.S.Own.Pos, r.S.Own.Hdg = geo.Batumi.From(r.P.Rwy, 2*geo.Nm, 0), geo.Batumi.RwyHdg(r.P.Rwy)
	r.Run(2)
	if r.E.Surprises.Surprisable() != nil {
		t.Error("on short final")
	}
}

// "Hold" answers "say intentions, hold or divert".
func TestClosedWait(t *testing.T) {
	for _, s := range []string{"we will hold", "holding", "hold", "I'll wait", "roger, holding", french.FromFrench("j'attends"), french.FromFrench("on patiente")} {
		r := surRig(t, "inbound")
		r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
		r.Run(10)
		r.E.Surprises.SurpriseStart(r.P, "piste")
		r.Run(10)
		r.Hear("Colt 1-1, " + s)
		r.Want("hold clear of runway")
	}
}

// What is true of the aircraft stays true at another airfield: an emergency keeps the made-up ones
// away, and the ordnance is still hung.
func TestEmergencyOtherField(t *testing.T) {
	r := surRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.Run(10)
	r.Hear("Batumi Tower, Colt 1-1, hung ordnance")
	r.Hear("Batumi Tower, Colt 1-1, mayday mayday mayday, engine failure")
	at := r.P.UrgentAt
	if at.IsZero() || r.P.Hung != "live" {
		t.Fatal("the emergency is not noted")
	}
	r.E.SetField(geo.FieldNamed("Caucase", "Kutaisi"))
	p := r.E.Pilots["own"]
	if !p.UrgentAt.Equal(at) {
		t.Error("the emergency is forgotten")
	}
	if p.Hung != "live" {
		t.Error("the hung ordnance is forgotten")
	}
}
