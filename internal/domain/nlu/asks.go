package nlu

import (
	"ogma/internal/domain/phrase"
)

// Requests found in the controller documentation of IVAO France: exercises, kinds of
// departure and approach, route, state of the airfield.

var askRules = []rule{
	// Exercises: never taken for a real emergency.
	rl("sfo", 1.25, `\b(practice|simulated?) (\w+ )?(engine|power|flame ?out|forced)\b|\bengine (failure|out|flame ?out) (exercise|training|practice|drill)\b|\boverhead exercise\b`),
	rl("efato", 1.3, `\b(practice|simulated?) engine (failure|out) (after|on|at) (takeoff|departure)\b`),
	rl("lowcircuit", 1.2, `\blow (level|altitude|height) (circuits?|patterns?)\b`),
	rl("deckland", 1.28, `\b(field )?carrier landings? (practice|training)\b|\b(simulated?|practice) carrier (landings?|approach\w*)\b|\bfclp\b`),
	rl("rodeo", 1.24, `\brodeo\b|\b(multiple|successive|several) (radar |ils |instrument |practice )*approaches\b`),
	rl("work", 1.2, `\brequest\w* (to |for )?(do |start |some )?(work|aerobatics?|manoeuv\w+|maneuv\w+|evolutions?|training area)\b`),
	// Approaches
	rl("navapp", 1.22, `\b(tacan|vor|ndb|rnav|rnp) approach\b`),
	rl("circling", 1.24, `\bcircling\b|\bcircle to (land|runway)\b`),
	rl("split", 1.2, `\b(flight|formation) separation\b|\bseparate (the |our |my )?(flight|formation)\b`),
	rl("extenddw", 1.25, `\brequest\w* (to |an? )?(longer |extend\w* )(the |my )?downwind\b`),
	// Route
	rl("steer", 1.16, `\brequest\w* (a )?(new )?heading \d{1,3}\b`),
	rl("deviate", 1.25, `\bdeviat\w+\b|\brequest\w*\b.*\b(left|right) (turn )?\d+ degrees\b|\brequest\w*\b.*\b\d+ degrees (left|right)\b|\bavoid\w* (the )?(weather|storms?|thunderstorms?|clouds?|cells?)\b`),
	rl("direct", 1.16, `\brequest\w* (to )?(proceed |go |route |routing )?direct\b`),
	rl("speed", 1.16, `\brequest\w*\b.*\bspeed\b`),
	rl("eta", 1.22, `\b(estimated?|expected) (time )?(of )?arrival( time)?\b|\btime to (the )?(field|airfield|base)\b|\bhow long to (the )?(field|airfield|base)\b`),
	rl("radarend", 1.22, `\b(terminate|cancel|end|stop) (the )?(radar|flight following|traffic service)\b|\bradar (service )?terminat\w+\b`),
	rl("lowroute", 1.24, `\blow (level|altitude) (route|network|navigation|flight)\b`),
	rl("myposition", 1.22, `\b(say|what is|whats|confirm|request) my position\b|^request position\b|\brequest (a )?position (check|fix)\b`),
	// State of the airfield
	rl("colour", 1.25, `\bcolou?r( code| state)?\b|\b(field|operational) conditions?\b`),
	rl("rwydata", 1.24, `\brunway (length|dimensions?|elevation)\b|\b(field|airfield|airport|threshold) elevation\b|\bhow long is (the )?runway\b`),
	rl("rwycond", 1.24, `\brunway (surface )?conditions?\b`),
	rl("timeq", 1.2, `\btime check\b|\bwhat time is it\b|\b(say|request) (the )?(current )?time$`),
	rl("navaid", 1.25, `\bis (the )?ils\b|\bils (status|available|working|operational|serviceable)\b`),
	rl("circuitq", 1.25, `\b(number of|how many) (aircraft|planes|jets)\b`),
	rl("svfr", 1.26, `\bspecial (vfr|v f r)\b`),
	// On the ground
	rl("depkind", 1.22, `\b(visual|radar|omnidirectional|omni directional|sid|standard|published) departure\b`),
	rl("clrcopy", 1.25, `\bready to copy (\w+ )*(cleared|departure|ifr)\b`),
	rl("techstart", 1.2, `\btechnical startup\b`),
	rl("formdep", 1.25, `\b(trail|stream|formation|information|flight) (departure|takeoff)\b`),
	rl("scramble", 1.27, `\b(alpha|alert|tango) scramble\b`),
	rl("runup", 1.22, `\brun ?up\b|\bengine (test|check)\b`),
	rl("intersection", 1.25, `\bintersection (departure|takeoff)\b`),
	// Emergencies and failures
	rl("emdescent", 1.25, `\bemergency descent\b`),
	rl("pan", 1.2, `\bmedical (assistance|emergency|help)\b|\bambulance\b`),
	rl("noxp", 1.2, `\btransponder (failure|fail|problem|fault)\b|\b(lost|failed) transponder\b`),
}

func init() { rules = append(rules, askRules...) }

// reReal: words that never belong to an exercise.
var reReal = phrase.RegexpMust(`\bmayday\b|\bpan pan\b|\bdeclar\w+ (an )?emergency\b|\breal emergency\b|\b(not|no) (a )?(exercise|simulat\w+|drill)\b`)

// reOver: the end of an exercise, not a request for another one.
var reOver = phrase.RegexpMust(`\b(exercise|practice|simulat\w+|drill|engine (failure|out))\b.*\b(complete|completed|finished|terminated|over)\b|\bend of (the )?(exercise|practice|simulation|drill)\b`)

// reArea: a place, not an exercise: "engine failure, practice area".
var reArea = phrase.RegexpMust(`\b(practice|training) areas?\b`)

// reShut: "shutting all the engines down".
var reShut = phrase.RegexpMust(`\bshut\w*\b`)

// realOnly drops the exercises when the pilot says that the emergency is real, and the emergency that is none.
func realOnly(score map[string]float64, n string) {
	if reShut.MatchString(n) && !matches("mayday", reEnginesDown.ReplaceAllString(n, "")) {
		delete(score, "mayday")
	}
	if reReal.MatchString(n) {
		delete(score, "sfo")
		delete(score, "efato")
	}
	if reOver.MatchString(n) { // the pilot ends the exercise
		delete(score, "sfo")
		delete(score, "efato")
	}
	if reArea.MatchString(n) && !matches("sfo", reArea.ReplaceAllString(n, "")) {
		delete(score, "sfo")
	}
	if score["mayday"] > 0 { // whatever else the message asks for, the emergency goes first
		for _, r := range askRules {
			if r.intent != "sfo" && r.intent != "efato" {
				delete(score, r.intent)
			}
		}
	}
	if score["wind"] > 0 {
		delete(score, "speed") // "request wind speed"
	}
}

// matches tells whether a rule of this intent reads the message.
func matches(intent, n string) bool {
	for _, r := range rules {
		if r.intent == intent && r.re.MatchString(n) {
			return true
		}
	}
	return false
}
