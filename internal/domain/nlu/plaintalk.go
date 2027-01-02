package nlu

import (
	"regexp"

	"ogma/internal/domain/phrase"
)

// reEnginesDown: "both engines down", "the engine is dead". Shutting them down is no emergency, see realOnly.
var reEnginesDown = regexp.MustCompile(`\b(both|all|1|2|left|right|our|my|the|lost)( of)?( the| our| my)? engines? (is |are |has |have |went |gone |just )*(down|dead|quit|died|seized)\b`)

// Everyday phrases, collected by trying about a hundred wordings: ATC gave
// off-target answers to them.
var plainRules = []rule{
	rl("hello", 0.93, `\b(good (morning|evening|afternoon)|checking in|hello)\b`),
	rl("mayday", 1.2, `\b(have|having|got|is|with) (an |a )?emergency\b|\b(im|we are|were|am|i am|aircraft is|is) on fire\b|\b(ejecting|bailing out|bail out|punching out)\b|\b(to|will|must|ll|gonna|and) eject\b|\beject( eject| now| immediately)*$|\bgoing down\b`),
	rl("mayday", 1.2, reEnginesDown.String()+`|\bout of power\b|\b(lost|losing) (all |engine )?(power|thrust)\b|\b(total|complete) power loss\b`),
	rl("pan", 1.14, `\b(flat|blown|burst) (tire|tyre)\b|\b(tire|tyre) (is )?(flat|burst|blown)\b`),
	rl("heading", 1.14, `\bhow far\b|\bdistance to (the )?(field|airfield|base|runway|airport)\b|\b(cant|cannot|dont|do not) (see|find) (the |your )?(field|airfield|runway|airport|base)\b|\bdirect to (the )?(field|airfield|airport|base)\b`),
	rl("progressive", 1.22, `\bhow (do|can|should) (i|we) (get|go|taxi)\b`),
	rl("trafficq", 1.2, `\bposition of (the |that |my )?traffic\b|\bwho(s| is)? (ahead|in front|behind|around|on (the )?(final|runway))\b|\bwhere is (the )?traffic\b`),
	rl("myalt", 1.2, `\b(what is|whats|say|confirm|check) my (altitude|height|level)\b`),
	rl("number", 1.2, `\b(what|which) (is my )?(number|sequence)( am i| are we)?\b|\bmy (number|sequence|position in (the )?(pattern|circuit|sequence))\b`),
	rl("rwychange", 1.2, `\b(opposite|another|different|other) runway\b|\bchange (of )?(the )?runway\b|\brunway change\b`),
	rl("rwystate", 1.21, `\bis (the )?runway( \d+)? (clear|cleared|vacated|free|available|occupied|busy|open)\b|\banyone on the runway\b`),
	rl("turnafter", 1.2, `\brequest (a )?(left|right) turn (after|on) (departure|takeoff)\b|\b(left|right) turnout\b`),
	rl("goaround", 1.05, `^on the go( again)?$`),
	rl("circuits", 1, `\b(another|1 more|more) (circuit|pattern|lap)\b|\bstay\w* in the (circuit|pattern)\b`),
	rl("freqq", 1.19, `\b(what|which) (is the )?(frequency|freq)\b`),
	rl("startup", 1.02, `\brequest push\b|\bready (to|for) push\b|\bpush ?back\b`),
	rl("ack", 1.15, `\b(switching|going|over) to (the )?(tower|ground|approach)\b|\bcut(ting)? (the |my )?base\b|^ready to copy$|\bshort base\b`),
	rl("landing", 1.21, `\b(formation|information|section) (landing|recovery)\b|\bshort approach\b`),
	rl("level", 1.08, `\b(altitude|level) change\b|\bchange (of )?(altitude|level)\b|\b(different|new) (altitude|level)\b`),
	rl("leave", 1.04, `\b(leaving|departing) (to |towards )(the )?(north|south|east|west)\w*\b`),
}

func init() { rules = append(rules, plainRules...) }

var ReRightTurn = phrase.RegexpMust(`\bright\b`)
