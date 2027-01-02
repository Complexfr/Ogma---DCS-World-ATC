package nlu

import (
	"math"
	"regexp"
	"strings"
)

type rule struct {
	intent string
	w      float64
	re     *regexp.Regexp
}

func rl(intent string, w float64, re string) rule { return rule{intent, w, regexp.MustCompile(re)} }

// moves are what an aircraft asks to do on the ground.
const moves = `(taxi|taxiing|startup|start|push|pushback|line up|lineup)`

var rules = []rule{
	rl("mayday", 1.2, `\bmayday\b|\bdeclar\w+ (an )?emergency\b|\bengine (failure|fire|out)\b|\bflame ?out\b|\bemergency landing\b|\bemergency fuel\b|\bfuel emergency\b|\bout of fuel\b`),
	rl("pan", 1.14, `\bpan pan\b|\bhung (ordnance|store|bomb)\b`),
	rl("minfuel", 1.12, `\b(bingo|minimum|low|joker|short|critical)( on)? fuel\b|\bbingo\b|\bfuel (is )?(low|critical|minimum)\b`),
	rl("divert", 1.13, `\bdiver(t|ting|sion|ted)\b|\b(nearest|closest|another|other|alternate) (suitable )?(field|airfield|airport|airbase)\b`),
	rl("fault", 1.08, `\b(hydraulics?|gear|electrical|electric|flight controls?|nose ?wheel|canopy|brakes?|navigation|radar|radio|flaps?) (\w+ )?(failure|fail|failed|problem|fault|out|inop|unsafe|stuck|malfunction)\b|\b(no|lost) (brakes|hydraulics|flaps)\b|\bunsafe gear\b|\bbird ?strike\b`),
	rl("split", 1.16, `\b(split|splitting|break(ing)? up|breakup) (the |our )?(flight|formation)\b|\b(flight|formation) split\b|\bindividual (approaches|landings?|recover\w*)\b|\bseparate (approaches|landings)\b`),
	rl("cancel", 1.1, `\b(cancel|abort|aborting|aborted|rejecting|stopping)\b.*\b(takeoff|departure|roll)\b|\btakeoff (aborted|cancelled)\b`),
	rl("abortapp", 1.1, `\b(cancel|abort|aborting|discontinue|breaking off)\b.*\b(approach|vectors|landing|pattern|inbound)\b`),
	rl("abortapp", 1.05, `^(abort ?)+$`),
	rl("goaround", 1.1, `\bgoaround\b|\bmissed approach\b|\bwaving off\b|\boverhoot\w*\b|\bovershooting\b`),
	rl("sayagain", 1.1, `\bsay again\b|\bdid not copy\b|\bdidnt (copy|catch|understand|hear)\b|\bmissed that\b|\bpardon\b|\bwhat (was|did)\b`),
	rl("radiocheck", 1.1, `\bradio check\b|\bhow (do you|you) (read|hear)\b|\bdo you (read|hear|copy)\b|\bcomm? check\b|\bmic check\b|\btest(ing)? 12\b`),
	rl("startup", 1, `\bstartup\b|\bstart (the )?(engine|apu|jet)\b|\bstart cleared\b|\bstart clear`),
	rl("taxiback", 1.15, `\btaxi\b.*\b(back|parking|ramp|apron|stand|shelter|hangar)\b|\bback to (the )?(parking|ramp|apron)\b|\brequest parking\b`),
	rl("taxi", 1.1, `\b(ready|request|like|want|permission|cleared) (to |for )?taxi\b`),
	rl("taxi", 1, `\btaxi\b|\bready to (move|roll out)\b|\b(leave|leaving) (the )?parking\b|\bstarted up\b|\bengines? (running|started)\b`),
	rl("progressive", 1.2, `\bprogressive\b|\btaxi (instructions?|directions?|guidance)\b|\brequest directions?\b|\b(which|what) taxiway\b|\bwhere (do|should|must|can) (i|we) (go|turn|taxi)\b|\blost on the (ground|taxiway|airfield)\b|\bfollow me\b`),
	rl("notready", 1.15, `\b(not|isnt|arent) (yet )?ready\b|\bneed (more|some|a) (time|minutes?)\b|\bnot ready\b`),
	rl("lineup", 0.96, `\blineup\b|\benter(ing)? (the )?(active |)runway\b|\bbacktrack\b`),
	rl("ready", 1, `\bready\b|\bholding short\b|\bat (the )?hold(ing)?\b|\bhold(ing)? (point|position|short)\b|\bat (alpha|bravo)\b|\bwaiting (for )?(takeoff|departure)\b|\bnumber 1 (for|at)\b`),
	rl("takeoff", 1.02, `\bimmediate departure\b|\bexpedit\w+ (the |our |my )?departure\b|\btakeoff\b|\brolling\b|\bdeparting\b|\brequest (immediate )?departure\b|\bcleared (for )?departure\b|\bcleared to go\b|\bcan (i|we) go\b|\bon the roll\b|\bbrakes? release`),
	rl("airborne", 1.05, `\bairborne\b|\bwheels up\b|\b(in the air|passing \d+|climbing (through|out))\b|\boff the ground\b`),
	rl("leave", 1.03, `\bfrequency change\b|\b(switch|switching|change|changing|leaving|leave) (to |the |your )?(frequency|freq|channel|tactical|awacs|zone|control|area|airspace)\b|\bgood ?(day|bye|night)\b|\bleaving (the )?(zone|control|area|airspace|frequency)\b|\bsee you\b|\bso long\b`),
	rl("overhead", 1.08, `\boverhead\b|\bfor (the )?(initial|break)\b|\brequest (the )?(initial|break)\b|\brun and break\b`),
	rl("initial", 1.04, `\binitial\b`),
	rl("break", 1.04, `\b(in the break|breaking( left| right| now)?|on the break)\b|^break\b|\bpitch(ing)? out\b`),
	rl("vectors", 1.1, `\bvectors?\b|\bradar (guidance|vector\w*)\b|\bguide (me|us)\b|\bvisual approach\b|\bheading (to|for) (the )?(final|approach|landing)\b`),
	rl("ifr", 1.12, `\b(ils|instrument|ifr|gca|precision|tacan|talkdown|par|radar approach|surveillance approach) ?(approach|landing|departure|cleared)?\b`),
	rl("ifr", 0.99, `\brequest (my |our |the )?(departure |route |enroute )?cleared( to \w{5,}.*)?$`),
	rl("navaid", 1.2, `\b(tacan|vor|ndb|beacon|navaids?|ils) (channel|frequency|frequencies|information|station|ident\w*)\b|\b(request|say|what is|whats|give me) (the |your )?(\w+ )?(tacan|vor|ndb|navaids?|beacon)( please)?$`),
	rl("squawking", 1.13, `\bsquawk\b|\bident\b|\btransponder\b`),
	rl("regime", 1.18, `\b(cam|oat|cag|gat) ?(v|i|t|vfr|ifr|visual|instruments?|tactical|india|victor|tango)?\b|\b(general|operational|operations?) air traffic\b`),
	rl("regime", 1.14, `\b(request|switch\w*|transfer|change|changing|like|want|join|contact)\b.*\b(military|civil|civilian|tactical)\b|\b(military|civil|tactical) (control|traffic|rules|flight|vfr|ifr)\b`),
	rl("opsdone", 1.17, `\b(operations?|ops|mission|exercise|training|work) (is |are )?(complete|completed|finished|over|done)\b`),
	rl("flightplan", 1.21, `\b(flight|filed) plan\b`),
	rl("cancelifr", 1.2, `\b(cancel|cancelling|canceling|closing|terminate) (my |the |our )?ifr\b`),
	rl("level", 1.06, `\brequest\w* (a )?(climb|descent|descend|higher|lower|flight level|angels?|level|\d+ ?(thousand|feet))\b|\b(like|want) (to )?(climb|descend)\b`),
	rl("holding", 1.12, `\brequest (to )?(hold|holding|enter (the )?hold)\b|\b(holding pattern|like to hold|enter the hold)\b`),
	rl("orbit", 1.05, `\b(request|make|making|like) (an? |to |1 |left |right )*(orbit|360)\b`),
	rl("follow", 1.08, `\b(flight following|traffic service|basic service|radar service|deconfliction service)\b`),
	rl("fis", 1.2, `\b(flight information|information service|fis|siv)\b`),
	rl("sfo", 1.16, `\bsfo\b|\b(practice|simulated) (forced landing|flame ?out|engine)\b`),
	rl("highkey", 1.1, `\bhigh key\b`),
	rl("lowkey", 1.1, `\blow key\b`),
	rl("crossrwy", 1.1, `\b(cross|crossing) (the |active )*runway\b`),
	rl("final", 1.16, `\bestablished\b.*\b(ils|localizer|glide|final|axis)\b|\b(ils|localizer) established\b|\bfully established\b|^established$`),
	rl("goaround", 1.2, `\b(going missed|missed approach|on the missed)\b`),
	rl("downwind", 1.04, `\bdownwind\b`),
	rl("base", 1.04, `\b(turning|on|left|right|established|at) (left |right )?base\b|\bbase (leg|turn|runway)\b|^base\b|\bbase to final\b`),
	rl("final", 1.04, `\bfinal\b|\bshort final\b|\bon approach\b|\b3 ?miles out\b`),
	rl("slowed", 1.15, `\b(speed|aircraft|brakes?) (is |now )?(under control|controlled|in control|and control)\b|\bcontrolled speed\b|\b(landing )?roll (complete|completed)\b|\btaxi speed\b`),
	rl("vacated", 1.08, `\b(cleared|clear|off) (of )?(the )?active\b|\bvacat\w+\b|\b(cleared|clear|off|out|exited|exiting|left|leaving) (of )?(the )?(active )?runway\b|\brunway (is )?(vacated|cleared)\b`),
	rl("inbound", 1.03, `\binbound\b|\b(request|to|for|like to) (join|enter|land|recover|recovery|return|rejoin)\b|\breturning to (base|land|field)\b|\brtb\b|\bjoin(ing)?\b|\bstraightin\b|\bunrestricted\b|\bcoming (in|back)\b|\benter\w* (the |your )?(zone|control|pattern|circuit|airspace)\b|\b\d+ miles (out|away|from|to)\b`),
	rl("landing", 1.07, `\bcleared (to )?land(ing)?\b|\bcleared (for )?(the )?(touchandgo|option|lowpass)\b`),
	rl("landing", 1, `\bcleared (to )?land(ing)?\b|\bland(ing)?\b|\bfull stop\b|\bcleared (for )?(the )?(touchandgo|option|lowpass)\b|\bto land\b`),
	rl("landing", 0.95, `\btouchandgo\b|\blowpass\b|\bthe option\b`),
	rl("crossing", 1.02, `\b(transit|crossing|cross|overfly|overflight|fly over|pass(ing)? through)\b`),
	rl("heading", 1.02, `\b(where (is|are|am)|which way|direction to|heading to|steer|bearing to|bearing|lost|position of|find) ?(the |your |you )?(airfield|airport|field|\w{5,}|point_\w+|runway|base|you|i|we)?\b`),
	rl("wind", 1, `\bwind\b`),
	rl("msa", 1.15, `\b(minimum|lowest) (safe |sector |vectoring |radar |flight |usable )?(altitude|level)\b|\bmsa\b|\b(high|highest) (ground|terrain)\b|\bterrain (information|info|around|height|elevation)\b`),
	rl("slotq", 1.21, `\b(my|new|later|another|other|different|a|the|say|request|our|miss(ed)?|unable) (\w+ )?slot\b|\bslot time\b|\bexpected (approach|departure) time\b|\bwhen (can|may) (i|we) (depart|take ?off)\b`),
	rl("codeq", 1.25, `\b(say|say again|what is|whats|confirm|give me|repeat|which)( (the|my|our|your|assigned))* (squawk|transponder|code)( code)?$`),
	rl("transq", 1.2, `\btransition (level|altitude|layer)\b|\bstandard (pressure|setting)\b`),
	rl("freqq", 1.19, `\b(say|gives?|what is|whats|request|need|confirm|which|have|looking for|want|tell)\b.*\b(frequency|frequencies|freq)( (for|of|to|on)\b.*| please)?$`),
	rl("altimeter", 1, `\baltimeter\b|\bpressure\b`),
	rl("info", 1.12, `\b(say|says|request\w*|what|whats|which|confirm|give|need|tell|have) (again |or |me |is |the |your |landing |departure |active |current )*runway( in use| information| please| now)?$`),
	rl("info", 1.04, `\b(ceiling|visibility|cloud base|clouds|temperature|metar|weather)\b`),
	rl("info", 1, `\b(airfield|airport|field|landing|departure|weather|latest|request) (information|info|weather|conditions|atis)\b|\b(weather|atis)\b|\b(active runway|runway in use|which runway|what runway|runway is active)\b`),
	rl("trafficq", 1.03, `\b(any|other|request|what|say|is there|show|where) (\w+ )?traffic\b|\btraffic (information|info|picture|report|around|update)\b|\banyone (else|around)\b`),
	rl("sight", 1.05, `\b(in sight|visual (with|on)( the)?|tally|contact traffic|have (the )?traffic|have visual|see (the|him|them|it)|got (him|it|the traffic))\b`),
	rl("nocontact", 1.06, `\b(negative|no) (contact|joy|sight|visual)\b|\blooking\b|\bcant see\b|\bnot in sight\b|\bdo not see\b|\bdont see\b|\bsearching\b`),
	rl("unable", 1, `\bunable\b|\bcant (do|comply)\b`),
	rl("standby", 1, `\bstandby\b|\bstand by\b|\bwait 1\b|\bhang on\b`),
	// The request taken back is the one named: "cancel taxi" does not ask to taxi. "Cancel, request taxi" does.
	rl("disregard", 1.3, `\b(cancel|cancelling|no longer|do not|dont|not) ((need|want|wish|requesting|to|the|my|our|a|request for|engine|for) )*`+moves+`( request| clearance| please| now)*$`),
	rl("unable", 1.3, `\bunable (to )?((the|our|my|engine) )*(`+moves+`|land)( now| yet| at this time)*$`),
	rl("notready", 1.3, `\bnot (yet )?ready (to|for) ((the|our|my|engine) )*`+moves+`( now| yet)*$`),
	rl("disregard", 1.05, `\bdisregard\b|\bnever mind\b|\bforget (it|that)\b`),
	rl("negative", 0.9, `^(negative|no|nope)\b`),
	rl("affirm", 0.9, `^(affirm|affirmative|yes|yeah|yep|agree|agreed|accept|correct|thats correct|confirm|confirmed|positive)\b`),
	rl("ack", 0.85, `\b(roger|wilco|copy|copied|okay|ok|understood|thank you|thanks|will do|got it|qsl)\b`),
	rl("ack", 1.03, `\b(will (report|call|advise|hold|do)|wilco|call you|continu\w+ (approach|downwind)|following|hold(ing)? position|number [2-9])\b`),
	rl("ack", 1.2, `\bextend\w* (the |my )?downwind\b`),
	rl("circuits", 0.97, `\b(closed (traffic|pattern)|(remain|remaining|stay|staying) in the (pattern|circuit)|(request|for|some|do) (some |the |left |right )?(circuits?|patterns?|traffic pattern|pattern work))\b`),
	rl("circuits", 1.05, `\bclosed (traffic|pattern)\b`),
	rl("circuits", 1.04, `\b(runway|landing|circuit|pattern) training\b|\btraining (in the )?(pattern|circuit)\b`),
	rl("altq", 1.09, `\b(confirm|say|request|requesting|what|whats|which) (is )?(the )?(altitude|height) (of|for|at|over|to)\b`),
	rl("altq", 1.09, `\b(confirm|say|request|requesting|what|whats|which) (is )?(the |my )?((pattern|circuit|overhead|break) )?altitude( (pattern|circuit|break|overhead))?$`),
	rl("shutdown", 1.12, `\bshutdown\b|\b(on|at) (the )?(apron|ramp)\b|\bparked\b`),
	rl("inbound", 1.06, `\brequest\w* .*\bapproach frequency\b`),
	rl("noxp", 1.13, `\b(negative|no|without|unable|not equipped|dont have|do not have|i have no) (a |an |the |any |with )?(transponder|mode [1-4])\b|\btransponder (is )?(inoperative|broken|failed|unserviceable|out)\b|\b(only (have |got )?mode [1-4]|mode [1-4] only)\b`),
	rl("climb", 1.05, `\bunrestricted (climb|departure|takeoff)\b`),
	rl("hello", 0.6, `\b(hello|good (morning|evening|afternoon)|with you|checking in|hi)\b`),
	rl("position", 0.7, `\b\d+ miles\b`),
	rl("position", 0.75, `\bturning (left|right)\b`),
	rl("position", 0.98, `\bpoint_\w+`),
	rl("ack", 0.94, `\bgear (is )?down\b|\b3 green\b|\bgear check\w*\b`),
}

var ReRePattern = regexp.MustCompile(`\b(re ?enter\w*|enter\w*|join\w*|return\w*) (in )?(to )?(the )?(pattern|circuit)\b`)

// Typical phrases to catch the wordings the patterns miss.
var examples = map[string][]string{
	"taxi":     {"we would like to go to the runway", "can i start moving", "all set to go to the holding point", "want to depart please", "going flying", "ready for the runway"},
	"startup":  {"can i turn on my engines", "permission to start", "want to light the engines", "firing up the jet"},
	"takeoff":  {"can i leave now", "i am leaving the ground", "lets go flying now", "full power now", "permission to depart", "am i good to go", "accelerating on the runway"},
	"inbound":  {"i want to come home", "going to land at your airport", "coming to your field", "approaching the airfield", "back for landing soon", "want to put it down at your field"},
	"goaround": {"i am not landing i will try again", "climbing back up aborting the landing", "too high trying again", "pulling up again"},
	"vacated":  {"i am off now and stopped", "we are out of the way", "i have left it now", "runway is behind me"},
	"leave":    {"we are heading out to the mission area", "talk to you later", "pushing tactical", "going to another frequency", "departing to the working area"},
	"heading":  {"i do not know where i am", "help me find the airport", "can you point me to the field"},
	"trafficq": {"is anybody else flying here", "who else is flying nearby", "is the pattern busy", "am i alone here"},
	"info":     {"what are the conditions", "how is the weather over there", "which way are you landing", "say conditions at the field"},
	"sayagain": {"i could not understand you", "what", "sorry what was that"},
	"taxiback": {"where do i park", "going to my parking spot", "want to park the jet", "shutting down"},
	"lineup":   {"can i go on the runway", "may i enter", "going on to the runway"},
	"final":    {"i am lined up to land", "runway straight ahead of me", "coming down the slope now", "ready to land now"},
	"circuits": {"i want to practice landings", "staying around the field for training", "doing laps around the airport"},
	"vectors":  {"give me headings to land", "bring me in", "talk me down to the runway"},
}

var idf = func() map[string]float64 {
	df, n := map[string]float64{}, 0.0
	for _, l := range examples {
		for _, e := range l {
			n++
			seen := map[string]bool{}
			for _, w := range strings.Fields(e) {
				if !seen[w] {
					df[w]++
					seen[w] = true
				}
			}
		}
	}
	for w := range df {
		df[w] = math.Log(1 + n/df[w])
	}
	return df
}()

func similarity(a, b string) float64 {
	wa, wb := map[string]bool{}, map[string]bool{}
	for _, w := range strings.Fields(a) {
		wa[w] = true
	}
	for _, w := range strings.Fields(b) {
		wb[w] = true
	}
	weight := func(w string) float64 {
		if w == "please" || w == "the" || w == "to" {
			return 0.3
		}
		if v, ok := idf[w]; ok {
			return v
		}
		return 2.5
	}
	inter, sa, sb := 0.0, 0.0, 0.0
	for w := range wa {
		v := weight(w)
		sa += v * v
		if wb[w] {
			inter += v * v
		}
	}
	for w := range wb {
		sb += weight(w) * weight(w)
	}
	if sa == 0 || sb == 0 {
		return 0
	}
	return inter / math.Sqrt(sa*sb)
}
