package nlu

import (
	"ogma/internal/domain/phrase"
)

// Wordings found by trying on Ogma the pilots' side of real transcripts: those the FAA
// publishes with its accident files, and European and Australian recordings. Real pilots rarely use the phrases of the manual.

// An altitude needs its unit or at least three figures, or any number would do.
const alt = `(at )?((flight level|angels) \d+|\d+ thousand|\d{3,5})\b`

const letter = `(alpha|bravo|charlie|delta|echo|foxtrot|golf|hotel|india|juliett?|kilo|lima|mike|november|oscar|papa|quebec|romeo|sierra|tango|uniform|victor|whiskey|xray|yankee|zulu)`

var lifeRules = []rule{
	// Reports that are not requests
	rl("altreport", 1.07, `\b(climbing|descending|passing|through|leaving|out of)\b.*\b(for|to) `+alt+`|\b(level|levelling|leveling|maintaining|(climbing|descending|going|coming|down|up) to|with you) `+alt),
	rl("souls", 1.15, `\b(souls?|persons?|people|passengers?|pob) (on ?board|aboard)\b|\b\d+ (souls?|pob)\b|\b\d+ (hundred |thousand )*(pounds|kilos|kilograms|minutes|hours|liters|litres) (of fuel|of endurance|remaining)\b`),
	rl("ack", 1.16, `^(and |uh )?go ahead$|\bno (problem|worries)\b|\b(slowing|slowed|back) to \d{3}\b`),
	rl("ack", 1.16, `^(and )?(reducing|slowing)( down)?( to| speed|$)`),
	rl("ack", 1.05, `\b(will|expect to|going to) vacate\b`),
	rl("hello", 0.93, `\bguten (tag|morgen|abend)\b|\bgr[uv]e?[ts]zi\b|\bdob(ry|ri|re) \w+\b|\bhola\b|\bbuen[oa]s \w+\b|\bmerhaba\b`),
	rl("hello", 0.93, `^(on )?stand \d+$`),
	// Emergencies, said without the word
	rl("mayday", 1.25, `\b(lost|losing) (an? |1 |both |all |the |our |my )*(engines?|thrust)\b|\b(lost|losing) (all )?power (in|on) (an? |1 |both |the |our |my )*engines?\b|\b(lost|losing) thrust\b|\b(we are|were|im|i am) (now )?single engine\b|\blosing altitude\b|\b(cant|cannot|unable to) (maintain|hold) (altitude|level)\b`),
	rl("assist", 1.23, `\b(need|request|like|want|have|send|get)\b.*\b(fire|crash|rescue) (trucks?|engines?|crews?|services?)\b|\b(need|request|like|want|have|send|get)\b.*\b(medical|medics?|doctor|ambulance|emergency (services|vehicles|equipment|crews?))\b|\binjur\w+ (on ?board|aboard|people|crew|passengers?)\b|\broll (the )?(trucks|equipment)\b`),
	rl("divert", 1.24, `\b(nearest|closest) (suitable |available )?(field|airfield|airport|airbase|base|runway)\b`),
	// Repeating, refusing
	rl("sayagain", 1.16, `\bsay (that|it) again\b|\bmissed (the|your|that) (rest|other|last|first|end)\b|\b(stepped on|blocked|garbled)\b|\bdidnt get (that|it|all)\b|\brepeat (that|please|the)\b`),
	rl("unable", 1.19, `\b(cant|cannot|wont|not able to|not going to) (be able to )?(do|make|accept|take|comply|hold) (it|that|the (altitude|level|restriction|turn|heading|speed)|this)\b|\bnot making (it|that|the)\b`),
	rl("radiocheck", 1.1, `\b(are )?you (still )?(there|with (me|us)|on (the )?(frequency|freq))$|\banyone (there|on (the )?frequency)\b`),
	// Requests in everyday words
	rl("vacateq", 1.2, `\b(may|can|could|request|like) (to )?(we |i )?(to )?vacate\b`),
	rl("fulllength", 1.2, `\bfull length\b`),
	rl("intersection", 1.2, `\b(can|could|may) (we|i) (take|use|depart from|go from) `+letter+`( taxiway)?( for (departure|takeoff))?$|\bable (for |from )?(departure )?(from )?(intersection )?`+letter+`$`),
	rl("notready", 1.16, `\bneed (about |around |another )?\d+ (more )?minutes?\b|^not yet$`),
	rl("level", 1.17, `\b(need|needs|want|wants|like|looking for|request\w*) (to go |to get |some |a little )?(lower|higher)\b`),
	rl("startup", 1.02, `\brequest\w* (for )?(engine )?start$`),
	rl("startup", 1.02, `\b(like|request|want|ready|need) (to |for |a )?push\b`),
	rl("taxiback", 1.16, `\b(back|return|returning) to (the |our |my )?(gate|ramp|stand|parking|apron|shelter|hangar)\b`),
	rl("extenddw", 1.25, `\b(need|like|want|request|take) (an? long|(an? )?(longer|extended)) (final|downwind)\b`),
	rl("vectors", 1.1, `\b(like|want|take|request) (the |a )?visual$`),
	rl("inbound", 1.06, `\b(make|do|try|fly|like|want|request) another approach\b`),
	rl("crossing", 1.21, `\b(transition|cut|go|cross|pass) (straight |right )?(over|through|across) (the |your )?(field|airfield|airport|zone|airspace|control zone)\b`),
	rl("heading", 1.14, `\bgive (me|us) (a |an )?(better |new )?heading\b`),
	rl("deviate", 1.26, `\b(left|right|around|off course)\b.*\b(for|due to|due|because of) (the )?weather\b`),
	rl("direct", 1.16, `\b(get|like|want|take|go|going|have) (to go )?direct (to )?[a-z]{4,}`),
	rl("myposition", 1.22, `\bradar fix\b|\bwhere am i$`),
	rl("work", 1.2, `\b(request|like|want|need)\b.*\bblock\b.*\d`),
	rl("clearedq", 1.3, `\b(are|am) (we|i) cleared (to |for )?(the )?(land\w*|option|touchandgo)\b|\b(confirm|verify|check) (that )?((we are|were|im|i am) )?cleared (to )?land\w*\b`),
}

func init() { rules = append(rules, lifeRules...) }

var (
	// "Going down to 9000" is a descent, not a crash.
	reDescent = phrase.RegexpMust(`\bgoing down (to|for|through) (` + alt + `)`)
	// "Hold short runway 31" alone is a readback, not a report at the holding point.
	reShort   = phrase.RegexpMust(`^(roger |and )?hold short\b`)
	reReady   = phrase.RegexpMust(`\bready\b`)
	reAirline = phrase.RegexpMust(`\bspeed ?bird\b`)
	reLater   = phrase.RegexpMust(`\b(will|expect to|going to|may|can|could|request|like) (to )?(we |i )?(to )?vacate\b`)
	reOff     = phrase.RegexpMust(`\bairborne\b|\btakeoff\b|\bwheels up\b`)
)

// lifeLike corrects the scores of wordings that look like something else.
func lifeLike(score map[string]float64, n string, request bool) {
	if score["mayday"] > 0 { // the emergency goes before the other questions of the same message
		delete(score, "assist")
		delete(score, "clearedq")
	}
	if reShort.MatchString(n) && !reReady.MatchString(n) {
		delete(score, "ready")
		score["ack"] = 1
	}
	if request || reOff.MatchString(n) {
		delete(score, "altreport") // a request for a level, or a report after takeoff
	}
	if reAirline.MatchString(n) {
		delete(score, "bird") // a callsign, not an animal
	}
	if reLater.MatchString(n) {
		delete(score, "vacated") // not done yet: "will vacate left"
	}
	if score["pan"] > 0 {
		delete(score, "assist") // "request medical assistance" asks for a priority landing
	}
}
