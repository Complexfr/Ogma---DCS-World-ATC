package atc

import (
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/traffic"
)

// request is an understood message, with what the radar says of the aircraft.
type request struct {
	p           *model.Pilot
	q           nlu.Parsed
	o           *traffic.Track // nil without radar contact
	ground, air bool           // both false without radar contact
	newKind     bool           // not the kind of landing expected until now
}

// replaces: the requests that give up a circling approach.
var replaces = map[string]bool{"ifr": true, "vectors": true, "navapp": true, "rodeo": true, "deckland": true, "lowcircuit": true, "sfo": true, "overhead": true, "circuits": true,
	"inbound": true, "mayday": true, "pan": true, "divert": true, "abortapp": true, "cancelifr": true, "emdescent": true}

// actions gives the answer to each request. Without an entry ("affirm", "negative",
// "ack"...), the message is an acknowledgement: normal radio silence.
var actions = map[string]func(*Engine, *request){
	// Information
	"flightplan": func(e *Engine, r *request) { e.Plans.PlanAsk(r.p, r.q) },
	"transq":     func(e *Engine, r *request) { e.SaysTL(r.p) },
	"slotq":      func(e *Engine, r *request) { e.Slotter.SlotAsk(r.p, r.q) },
	"freqq":      func(e *Engine, r *request) { e.FreqAsk(r.p, r.q) },
	"codeq":      (*Engine).tellCode,
	"radiocheck": func(e *Engine, r *request) { e.Say(r.p, "", "", "%s", e.Readability(r.p)) },
	"hello":      (*Engine).greet,
	"sayagain":   (*Engine).sayAgain,
	"altq":       (*Engine).tellAltitudes,
	"wind":       (*Engine).tellWind,
	"altimeter":  (*Engine).tellPressure,
	"info":       (*Engine).tellInformation,
	"trafficq":   func(e *Engine, r *request) { e.Say(r.p, "", "", "%s", e.TrafficReport(r.p)) },
	"sight":      (*Engine).trafficInSight,
	"nocontact":  (*Engine).trafficNotSeen,
	"navaid":     func(e *Engine, r *request) { e.Plans.Navaid(r.p, r.q, r.o) },
	"msa":        func(e *Engine, r *request) { e.SafeAlt(r.p) },
	"heading":    (*Engine).tellHeading,
	"unable":     func(e *Engine, r *request) { e.Say(r.p, "", "", "roger, say your intentions") },
	"opsdone":    func(e *Engine, r *request) { e.Say(r.p, "", "", "roger, say your intentions") },
	"disregard":  func(e *Engine, r *request) { e.Say(r.p, "", "", "roger") },

	// On the ground
	"startup":     (*Engine).startUp,
	"taxi":        (*Engine).taxi,
	"taxiback":    func(e *Engine, r *request) { e.Vectors.TaxiBack(r.p) },
	"notready":    (*Engine).notReady,
	"standby":     (*Engine).notReady,
	"lineup":      (*Engine).takeoff,
	"ready":       (*Engine).takeoff,
	"takeoff":     (*Engine).takeoff,
	"cancel":      (*Engine).cancelTakeoff,
	"shutdown":    (*Engine).shutdown,
	"crossrwy":    (*Engine).crossRunway,
	"slowed":      (*Engine).slowed,
	"vacated":     (*Engine).vacated,
	"progressive": func(e *Engine, r *request) { e.Ground.Direct(r.p) },

	// Departure and transit
	"airborne": (*Engine).airborne,
	"climb":    (*Engine).unrestrictedClimb,
	"crossing": (*Engine).transit,
	"position": (*Engine).position,
	"leave":    (*Engine).leave,
	"follow":   (*Engine).trafficService,
	"fis":      func(e *Engine, r *request) { e.Information.Ask(r.p, r.q) },
	"orbit":    (*Engine).orbit,
	"regime":   func(e *Engine, r *request) { e.Regimes.Regime(r.p, r.q) },
	"divert":   func(e *Engine, r *request) { e.Vectors.WantDivert(r.p, r.q, r.o) },
	"split":    func(e *Engine, r *request) { e.Wing.Split(r.p, r.o) },

	// Arrival and circuit
	"circuits": (*Engine).circuits,
	"inbound":  func(e *Engine, r *request) { e.Vectors.Inbound(r.p, r.q) },
	"overhead": (*Engine).overhead,
	"vectors":  func(e *Engine, r *request) { e.Vectors.WantVectors(r.p, r.q) },
	"sfo":      (*Engine).simulatedFlameout,
	"highkey":  (*Engine).highKey,
	"lowkey":   (*Engine).lowKey,
	"initial":  (*Engine).initial,
	"break":    (*Engine).overheadBreak,
	"downwind": (*Engine).circuitLeg,
	"base":     (*Engine).circuitLeg,
	"final":    (*Engine).circuitLeg,
	"landing":  (*Engine).wantLanding,
	"goaround": (*Engine).goAround,
	"abortapp": (*Engine).abortApproach,

	// Instrument flight
	"ifr":       (*Engine).instruments,
	"cancelifr": (*Engine).cancelIFR,
	"level":     func(e *Engine, r *request) { e.Instruments.Level(r.p, r.q, r.o) },
	"holding":   func(e *Engine, r *request) { e.Instruments.Holding(r.p, r.q, r.o) },

	// Exercises, kinds of departure and approach, route, state of the airfield
	"efato":        (*Engine).failAfterTakeoff,
	"lowcircuit":   (*Engine).lowCircuit,
	"deckland":     (*Engine).carrierPractice,
	"rodeo":        (*Engine).rodeo,
	"work":         (*Engine).workArea,
	"navapp":       (*Engine).beaconApproach,
	"circling":     (*Engine).circling,
	"extenddw":     (*Engine).longDownwind,
	"steer":        (*Engine).ownHeading,
	"deviate":      (*Engine).deviate,
	"direct":       (*Engine).directTo,
	"speed":        (*Engine).ownSpeed,
	"eta":          (*Engine).arrivalTime,
	"radarend":     (*Engine).endRadar,
	"lowroute":     (*Engine).lowRoute,
	"myposition":   (*Engine).tellPosition,
	"colour":       (*Engine).tellColour,
	"rwydata":      (*Engine).tellRunway,
	"rwycond":      (*Engine).tellRunwayState,
	"timeq":        (*Engine).tellTime,
	"circuitq":     (*Engine).tellCircuit,
	"svfr":         (*Engine).specialVFR,
	"depkind":      (*Engine).departureKind,
	"clrcopy":      (*Engine).copyClearance,
	"techstart":    (*Engine).technicalStart,
	"formdep":      (*Engine).formationDeparture,
	"scramble":     (*Engine).scramble,
	"runup":        (*Engine).runUp,
	"intersection": (*Engine).intersection,
	"emdescent":    (*Engine).emergencyDescent,

	// As real pilots say it
	"altreport": (*Engine).levelReport,
	"souls":     (*Engine).souls,
	"assist":    (*Engine).assistance,
	"clearedq":  (*Engine).landingCheck,
	"vacateq": func(e *Engine, r *request) {
		if r.o != nil && r.o.OnRunway(e.F) {
			e.leaveRunway(r.p)
			return
		}
		e.Say(r.p, "", "", "roger, vacate at your discretion, report runway vacated")
	},
	"fulllength": func(e *Engine, r *request) { e.Say(r.p, "", "", "full length available runway %s", e.Dep(r.p)) },

	// Emergencies
	"mayday":  (*Engine).mayday,
	"pan":     (*Engine).panPan,
	"fault":   func(e *Engine, r *request) { e.fault(r.p, r.q, r.o) },
	"minfuel": func(e *Engine, r *request) { e.Runway.MinFuel(r.p, r.q, r.o) },
}

// act answers an understood request.
func (e *Engine) act(p *model.Pilot, q nlu.Parsed) {
	e.MarkDid(q.Intent)
	o := e.Track(p)
	r := &request{p: p, q: q, o: o, ground: o != nil && o.Ground, air: o != nil && !o.Ground}
	e.retain(r)
	switch r.q.Intent {
	case "mayday", "pan", "minfuel":
		e.Surprises.Urgent(p)
	}
	if e.Strips.Closed(p, r.q, o) || e.Vectors.Local(p, r.q, o) || e.plainTalk(p, r.q, o) {
		return
	}
	if e.procs(p, r.q, o) {
		return
	}
	if replaces[r.q.Intent] && (r.q.Intent != "ifr" || r.q.Request) {
		r.p.CircleTo = "" // another approach, or an emergency: no circling any more
	}
	if do := actions[r.q.Intent]; do != nil {
		do(e, r)
	}
}

// sameKind compares two kinds of landing. Nothing said means a full stop.
func sameKind(a, b string) bool {
	full := func(k string) bool { return k != "tg" && k != "low" }
	return a == b || full(a) && full(b)
}

// retain keeps what the request says besides its subject: exit point, kind of landing.
func (e *Engine) retain(r *request) {
	if r.ground && e.F.Point(r.q.Point) != nil {
		r.p.Exit = r.q.Point
	}
	if r.q.Kind != "" && r.q.Intent != "takeoff" {
		r.newKind = !sameKind(r.q.Kind, r.p.Kind)
		r.p.Kind = r.q.Kind
	}
	// On the ground, "when airborne, request to re-enter the pattern" asks for traffic patterns.
	if r.ground && nlu.ReRePattern.MatchString(r.q.Norm) && (r.q.Intent == "inbound" || r.q.Intent == "airborne") {
		r.q.Intent = "circuits"
	}
}
