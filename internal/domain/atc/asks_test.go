package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// Requests taken from the IVAO documentation: the right answer, and never a real emergency
// for an exercise.
func TestAsks(t *testing.T) {
	for _, x := range [][3]string{
		{"far", "request engine failure exercise", "simulated flameout approved"},
		{"far", "request practice engine failure", "simulated flameout approved"},
		{"far", "mayday, engine failure, this is not an exercise", "roger mayday"},
		{"far", "engine failure", "roger mayday"},
		{"parking", "request simulated engine failure after takeoff", "simulated engine failure after departure approved"},
		{"far", "request low level circuit", "low level circuit approved, 500 feet"},
		{"far", "request simulated carrier landings", "break 800 feet, downwind 600 feet, report initial"},
		{"far", "request field carrier landing practice", "simulated carrier landings approved"},
		{"far", "request rodeo", "successive approaches approved"},
		{"far", "request to work in the area between 5000 and 10000 feet", "work approved, between 5000 feet and flight level 100"},
		{"far", "request aerobatics over the field", "work approved"},
		{"far", "request TACAN approach", "cleared TACAN approach runway 13, channel 16 X-ray, final course"},
		{"far", "request VOR approach", "no V O R at Batumi"},
		{"far", "request RNAV approach", "cleared R NAV approach runway 13"},
		{"far", "request circling approach runway 31", "circling to runway 31"},
		{"far", "request circling approach runway 13", "unable circling"},
		{"far", "request flight separation", "say number in flight"},
		{"far", "request extended downwind", "extended downwind approved"},
		{"far", "request heading 270", "heading 270 approved"},
		{"far", "request left 20 degrees due weather", "deviation approved, 20 degrees left"},
		{"far", "request deviation due to weather", "deviation approved"},
		{"far", "request direct Kobuleti", "route direct Kobuleti, heading"},
		{"far", "request direct to the field", "airfield heading"},
		{"far", "request speed 300 knots", "speed 300 knots approved"},
		{"far", "request high speed", "no speed restriction"},
		{"far", "request estimated time of arrival", "estimated Batumi in"},
		{"far", "request radar termination", "radar service terminated"},
		{"far", "request low altitude route", "low level route approved"},
		{"far", "say my position", "your position is 16 miles west of Batumi, 4000 feet"},
		{"far", "request position", "your position is"},
		{"far", "request airfield colour", "airfield colour not available"},
		{"far", "say field condition", "airfield colour"},
		{"parking", "say runway length", "runway 31, length"},
		{"far", "field elevation", "airfield elevation"},
		{"far", "request runway condition", "no braking action reported"},
		{"far", "request time check", "time check"},
		{"far", "is the ILS working", "I L S runway 13 110.3"},
		{"far", "request number of aircraft in the circuit", "no other traffic in the circuit"},
		{"far", "request special VFR", "special V F R not required"},
		{"parking", "request special VFR departure", "special V F R not required, taxi to"},
		{"parking", "request visual departure", "visual departure approved, maintain visual reference, taxi to"},
		{"parking", "request omnidirectional departure", "expect radar departure, cleared to"},
		{"parking", "request radar departure", "cleared to"},
		{"parking", "ready to copy departure clearance", "cleared to"},
		{"parking", "request technical start-up", "technical start-up approved"},
		{"hold", "ready for trail departure, 10 seconds interval", "trail departure approved, runway 31, line up"},
		{"hold", "ready for close formation departure", "formation departure approved, runway 31"},
		{"parking", "alpha scramble, ready to taxi", "roger alpha scramble, taxi to"},
		{"hold", "tango scramble, ready for departure", "roger tango scramble, runway 31"},
		{"parking", "request engine run up", "engine run-up approved"},
		{"parking", "request intersection departure", "unable intersection departure"},
		{"far", "request emergency descent", "emergency descent approved, minimum"},
		{"far", "request medical assistance", "priority landing"},
		{"far", "request 360 right", "orbit right approved"},
		{"far", "request holding overhead Kobuleti", "hold overhead Kobuleti"},
		{"far", "request hold over the field", "hold overhead Batumi"},
	} {
		r := simkit.NewRig(t, x[0])
		r.Last = ""
		r.Hear("Batumi Tower, Colt 1-1, " + x[1])
		if !strings.Contains(r.Last, x[2]) {
			t.Errorf("%s: %q, want %q", x[1], r.Last, x[2])
		}
	}
}

// The colour of an airfield follows the lowest of the visibility and the ceiling.
func TestColour(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	for _, x := range []struct {
		wx   model.Weather
		want string
	}{
		{model.Weather{SkyOK: true, VisM: 20000}, "blue"},
		{model.Weather{SkyOK: true, VisM: 6000}, "white"},
		{model.Weather{SkyOK: true, VisM: 20000, Sky: "few", BaseM: 100}, "blue"},
		{model.Weather{SkyOK: true, VisM: 20000, Sky: "scattered", BaseM: 300}, "green"},
		{model.Weather{SkyOK: true, VisM: 2000, Sky: "overcast", BaseM: 2000}, "yellow"},
		{model.Weather{SkyOK: true, VisM: 20000, Sky: "overcast", BaseM: 80}, "amber"},
		{model.Weather{SkyOK: true, VisM: 20000, FogM: 300, FogTop: 200}, "red"},
	} {
		r.E.Wx = x.wx
		r.Hear("Batumi Ground, Colt 1-1, request airfield colour")
		r.Want("airfield colour " + x.want)
	}
}

// Special VFR is a clearance when the weather requires it.
func TestSpecialVFR(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.E.Wx = model.Weather{SkyOK: true, VisM: 3000}
	r.Hear("Batumi Ground, Colt 1-1, request special VFR departure")
	r.Want("special V F R approved, remain clear of cloud")
	r.Want("taxi to")
}

// A circling approach: the ILS of one end, then the landing on the other.
func TestCircling(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Hear("Batumi Approach, Colt 1-1, request circling approach runway 31")
	r.Want("I L S approach runway 13")
	r.Until(1500, "told to circle", r.Said("circle to runway 31, report breaking"))
	r.Hear("Colt 1-1, breaking left")
	r.Want("circle to runway 31, report final")
	if r.P.Rwy != "31" {
		t.Error("runway", r.P.Rwy)
	}
}

// A scramble leaves with an unrestricted climb.
func TestScramble(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	r.Hear("Batumi Tower, Colt 1-1, alpha scramble, ready for immediate departure")
	r.Want("roger alpha scramble, runway 31")
	r.Want("cleared for takeoff")
	r.Want("unrestricted climb approved")
}

// A real emergency goes first, whatever else the message asks for.
func TestRealEmergency(t *testing.T) {
	for _, x := range []string{"mayday mayday, engine failure, request emergency descent", "mayday, emergency descent", "mayday, engine failure, request runway condition", "engine failure, say runway length", "mayday, request special VFR",
		"mayday, engine failure, request TACAN approach", "mayday, engine failure, request 20 degrees left",
		"engine failure, practice area, request immediate landing", "engine failure in the training area",
		"mayday, engine failure, request the emergency vehicles", "mayday, engine failure, am I cleared to land"} {
		r := simkit.NewRig(t, "far")
		r.Hear("Batumi Approach, Colt 1-1, " + x)
		r.Want("roger mayday")
		r.Want("squawk 7700")
	}
	r := simkit.NewRig(t, "far")
	r.Hear("Batumi Approach, Colt 1-1, pan pan, emergency descent")
	r.Want("roger pan pan, emergency descent approved, minimum")
	r.Want("priority landing available, say your intentions")
	r = simkit.NewRig(t, "far")
	r.Hear("Batumi Approach, Colt 1-1, request practice engine failure, practice area")
	r.Want("simulated flameout approved")
	for say, want := range map[string]string{
		"ceci n'est pas un exercice, panne moteur": "mayday", "panne moteur, ce n'est pas un exercice": "mayday", "ce n'est pas une panne moteur simulée": "mayday", "panne moteur, état de la piste": "mayday", "demande panne moteur simulée": "sfo", "fin de l'exercice panne moteur": "opsdone", "exercice panne moteur terminé": "opsdone",
		"demande exercice panne moteur": "sfo", "demande la vitesse du vent": "wind", "demande directe Gudauta": "direct", "demande une directe": "inbound", "je maintiens ma position": "ack",
	} {
		en := french.FromFrench("Colt 1-1, " + say)
		if q := nlu.Parse(en, "Colt 1-1", nil, geo.Batumi); q.Intent != want {
			t.Errorf("%s: %q is %s, want %s", say, en, q.Intent, want)
		}
	}
	if q := nlu.Parse("Colt 1-1, simulated engine failure complete", "Colt 1-1", nil, geo.Batumi); q.Intent == "sfo" || q.Intent == "efato" {
		t.Error("the end of an exercise starts one:", q.Intent)
	}
}

// The answer, and not only the intent: the airfield named in French is the one given.
func TestFrenchDirect(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Hear(french.FromFrench("Batoumi Approche, Colt 1-1, demande directe Kobouleti"))
	r.Want("route direct Kobuleti")
}

// Another approach gives up the circling: the landing is cleared on its runway.
func TestCirclingReplaced(t *testing.T) {
	for _, x := range []string{"request ILS approach runway 13", "request vectors runway 13", "request TACAN approach", "mayday mayday, engine failure"} {
		r := simkit.NewRig(t, "far")
		r.Hear("Batumi Approach, Colt 1-1, request circling approach runway 31")
		if r.P.CircleTo != "31" {
			t.Fatal("not circling")
		}
		r.Hear("Colt 1-1, " + x)
		if r.P.CircleTo != "" {
			t.Errorf("%s: still circling to %s", x, r.P.CircleTo)
		}
	}
}

// A hold, the end of the radar service or a tactical flight drops the approach, so the circling too: the
// landing is then cleared on the runway of the final. Minimum fuel keeps both.
func TestCirclingDropped(t *testing.T) {
	for _, c := range []struct{ svc, say, circle string }{
		{station.Approach, "request holding", ""},
		{station.Approach, "request holding overhead Batumi", ""},
		{station.Approach, "terminate radar service", ""},
		{station.Military, "request tactical clearance", ""},
		{station.Approach, "minimum fuel", "31"},
	} {
		r := simkit.NewRig(t, "far")
		r.Hear("Batumi Approach, Colt 1-1, request circling approach runway 31")
		r.Run(50)
		if r.P.CircleTo != "31" {
			t.Fatal("not circling")
		}
		if c.svc == station.Military {
			r.Route(c.svc, "Georgia Military, Colt 1-1, "+c.say)
		} else {
			r.Hear("Colt 1-1, " + c.say)
		}
		if r.P.CircleTo != c.circle {
			t.Errorf("%s: circling to %q, want %q", c.say, r.P.CircleTo, c.circle)
		}
		if c.say != "terminate radar service" {
			continue
		}
		r.P.Svc = station.Tower
		r.Hear("Batumi Tower, Colt 1-1, final runway 13")
		r.Until(600, "landing clearance", r.Said("runway 13, wind"))
		r.Want("cleared to land")
	}
}

// What ATC does not see, it does not invent.
func TestUnseenTraffic(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.E.Tr.SeesOthers = false
	r.Hear("Batumi Tower, Colt 1-1, request runway condition")
	r.Want("runway 13, no braking action reported, traffic information not available")
	r.Hear("Colt 1-1, how many aircraft in the circuit")
	r.Want("traffic information not available")
}

func TestAskedValues(t *testing.T) {
	r := simkit.NewRig(t, "far")
	for say, want := range map[string]string{"request heading 360": "heading 360 approved", "request heading 400": "say requested heading", "request wind speed": "wind 290 degrees", "request wind direction and speed": "wind 290 degrees"} {
		r.Hear("Batumi Tower, Colt 1-1, " + say)
		r.Want(want)
	}
	r = simkit.NewRig(t, "hold")
	r.P.Phase = model.PhHold
	r.Hear("Batumi Tower, Colt 1-1, request special VFR")
	if r.Want("report ready"); strings.Contains(r.Last, "taxi") {
		t.Error(r.Last)
	}
}
