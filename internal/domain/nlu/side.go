package nlu

import (
	"regexp"
	"strings"

	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

var (
	ReMagic   = regexp.MustCompile(`\b(magic|magick|majic|magique|awacs|a wax|overlord|over lord|wizard|focus|dark ?star)\b`)
	ReMarshal = regexp.MustCompile(`\b(marshal|marshall|martial|marshals|marcial)\b`)
	ReBoat    = regexp.MustCompile(`\b(carrier|career|boat|mother) tower\b|\b(air boss|paddles)\b`)
	ReGuard   = regexp.MustCompile(`\b(on guard|guard frequency)\b`)
	ReBoatApp = regexp.MustCompile(`\b(carrier|career|boat|mother) approach\b`)
)

func PlainText(s string) string {
	return strings.TrimSpace(strings.Join(strings.Fields(reClean.ReplaceAllString(phrase.ReDot.ReplaceAllString(strings.ToLower(s), " $1"), " ")), " "))
}

// order is a request made to a station without an airfield.
type order struct {
	intent string
	re     *regexp.Regexp
	say    []saying
}

func od(intent, re, say string) order {
	o := order{intent: intent, re: regexp.MustCompile(re)}
	for _, x := range strings.Split(say, ";") {
		if x != "" {
			o.say = append(o.say, saying{x, intent, SoundsOf(x)})
		}
	}
	return o
}

func OrdersOf(svc string) []order {
	if svc == station.Guard {
		return guardOrders
	}
	switch svc {
	case station.Awacs:
		return AwacsOrders
	case station.Jtac:
		return jtacOrders
	case station.Range:
		return rangeOrders
	}
	return boatOrders
}

// PickOrder recognises a request by its words, then by sound. limit is the
// tolerated sound gap; 0: words only.
func PickOrder(l []order, t string, limit float64) string {
	for _, o := range l {
		if o.re.MatchString(t) {
			return o.intent
		}
	}
	w := strings.Fields(t)
	best, in := limit, ""
	for i := range w {
		var s []sound
		for j := i; j < len(w) && j < i+6; j++ {
			s = append(s, SoundsOf(w[j])...)
			for _, o := range l {
				for _, y := range o.say {
					if d := len(y.s) - len(s); d > 4 || d < -4 {
						continue
					}
					if g := short(len(y.s), SoundGap(s, y.s)); g < best {
						best, in = g, o.intent
					}
				}
			}
		}
	}
	return in
}

// HearSide handles a message made to a station without an airfield. Returns an
// explanation if it does not exist in this mission. InfoAsk: information any
// station can give.
var InfoAsk = map[string]bool{"altimeter": true, "wind": true, "info": true, "transq": true, "freqq": true}

var ReInfoAsk = phrase.RegexpMust(`^(?:say|says|request\w*|what\w*|which|confirm|give|can|need)\b.*\b(?:altimeter|runway|wind|weather|visibility|transition|frequency|information)\b|^runway in use$`)

// AWACS: "bogey dope", "picture", "declare", headings home and alerts. Formats:
// ALSSA Brevity and ACC, distances in nautical miles, magnetic headings.

var AwacsOrders = []order{
	od("raidabort", `\b(abort|cancel|stop) (the |our )?(raid|strike|package)\b`, "abort the raid;cancel the raid"),
	od("skip", `\b(skip it|skip|(abort|cancel|stop|break off) (the )?(intercept\w*|commit))\b`, "skip it;abort intercept"),
	od("tot", `\b(say|what is|whats|confirm|check|my) (my |our |the )?(time on target|tot|t o t|slot|push time)\b`, "say time on target;say my slot"),
	od("raid", `\b(raid|strike package|package)\b|\btime on target\b`, "request raid;join the raid"),
	od("saferoute", `\b(safe|clear|safest) (route|path|corridor|way)\b|\broute around\b|\bavoid (the )?(sams?|threats?)\b`, "request safe route;safe route to target"),
	od("sams", `\b(sams?|surface (to air )?threats?|ground threats?|air defen[cs]es?)\b|\b(any|say|known) threats\b`, "any surface threats;any sam threats"),
	od("nexttgt", `\bnext (target|group|bandit)\b`, "next target;next group"),
	od("commit", `\b(commit\w*|intercept( control)?|close control|vectors? (to|for|on) (the )?(target|bandit|bogey|group)s?)\b`, "commit;request intercept;vector to bandit"),
	od("judy", `\b(judy|judi|i have (the )?(target|radar contact)|locked( up)?)\b`, "judy;target locked"),
	od("help", `\b(more help|need help|lost (contact|the target|lock)|request vectors?)$`, "more help;lost contact"),
	od("raidin", `\b(pushing)\b`, "pushing"),
	od("refuse", `\b(cancel|unable|refuse|decline|abort)\w*\b.*|^negative$`, "cancel tasking;unable tasking"),
	od("accept", `\b(accept\w*|affirm\w*|we take it|i take it|will do it)\b`, "accept tasking;accept"),
	od("tasking", `\b(request|any|new|for|have) (a |an |some |any )?(\w+ )?(tasking|task|mission|job)s?\b|\btasking\b`, "request tasking;any tasking"),
	od("dope", `\b(bogey|bogie|bogy|boogie|bogeys|bogus|bougie|buggy|boogy|bodega) ?(dope|dop|dob|dote|dopes|hope|dop|though|doep)\b|\brequest (bogey|contact information)\b|\b(nearest|closest) (bandit|bogey|hostile|enemy|threat|contact)\b|\bwhere (is|are) the (bandits?|enem\w+)\b`, "bogey dope;request bogey dope;nearest bandit"),
	od("declare", `\b(declare|declared|declares|the clair|the clare)\b`, "declare;declare contact"),
	od("fueled", `\b(refuel\w*|fuel\w*|tanking) (is )?(complete|completed|done|finished)\b|\bleaving (the )?tanker\b`, "refuel complete;leaving tanker"),
	od("tanker", `\b(tanker|texaco|arco|shell|refuel\w*|air to air fuel)\b`, "vector to tanker;nearest tanker;tanker"),
	od("divert", `\bdiver(t|ting|sion)\b|\bnearest (airfield|airbase|airport|field)\b`, "request divert;nearest airfield"),
	od("mother", `\b(vector|vectors|heading|steer|bearing|request|to|where).*\b(mother|carrier|boat|the ship)\b`, "vector to mother;vector to the carrier"),
	od("rescued", `\b(survivors?|pilot|crew) (is |are )?(on ?board|aboard|rescued|recovered|picked up|safe)\b`, "survivor on board"),
	od("ejected", `\b(chutes?|parachutes?|pilot down|aircraft down|eject\w*|bail\w* out)\b`, "pilot down;good chute"),
	od("survivor", `\b(survivors?|downed (pilot|crew)|csar|search and rescue)\b`, "vector to survivor"),
	od("alert", `\b(alert (5|five|status|fighter)|on alert|scramble|scrambling)\b`, "on alert;alert five;request scramble"),
	od("parrot", `\b(parrot|india check|iff check|transponder check|check (my )?(iff|transponder|squawk))\b`, "parrot india check;parrot check"),
	od("bda", `\b(bda|battle damage|in ?flight report|miller time|targets? (destroyed|hit))\b`, "in flight report;miller time"),
	od("rtb", `\b(rtb|return\w* to base|returning home|heading home)\b`, "returning to base"),
	od("home", `\b(home ?plate|home base|vector\w* (to )?(home|base)|rtb|return\w* to base)\b`, "vector to home plate;home plate"),
	od("alpha", `\balpha check\b|\bwhere am i\b|\bmy position\b|\bsay my position\b`, "alpha check"),
	od("picture", `\b(picture|pictures|picher|pitcher|situation|tactical picture|air picture)\b`, "picture;request picture;say picture"),
	od("splash", `\b(splash|splashed|shot down|kill|bandit down)\b`, "splash one"),
	od("leave", `\b(checking out|check out|leaving (your )?frequency|good ?day|off station|switching)\b`, "checking out;leaving frequency"),
	od("checkin", `\b(check(ing)? in|on station|as fragged|with you|hello|good (morning|evening|afternoon)|airborne)\b`, "checking in;on station"),
	od("playtime", `\bplay ?time\b`, "playtime one hour"),
	od("sayagain", `\bsay again\b|\brepeat\b`, "say again"),
	od("radiocheck", `\bradio check\b|\bhow do you (read|hear)\b`, "radio check"),
	od("ack", `\b(roger|copy|copied|wilco|thanks|thank you|commit|committing|engaged|tally|visual|press|defending|looking|no joy|clean)\b`, "roger;copy;wilco"),
}

var boatOrders = []order{
	od("emergency", `\b(mayday|emergency|pan pan|bingo|minimum fuel|low state)\b`, "declaring emergency"),
	od("ball", `\b(ball|bowl|bull|boll|clara|clera)\b`, "hornet ball;ball;tomcat ball"),
	od("bolter", `\b(bolter\w*|wav\w* off|going around|go around)\b`, "bolter;waving off"),
	od("platform", `\b(platform|plat form|flat form)\b`, "platform"),
	od("commence", `\b(commenc\w+|comments|pushing|push|starting (the )?approach|leaving (the )?(stack|marshal))\b`, "commencing;commencing approach;pushing"),
	od("see10", `\b(see|sea|c|seeing) (you|u|me|ya) (at|a|in|and|to)? ?(10|ten|den)\b|\bship in sight\b|\b(boat|carrier|mother) in sight\b`, "see you at ten;ship in sight"),
	od("abeam", `\b(abeam|a beam|beam|a ?bean|ababa)\b|abm\b`, "abeam;abeam gear down"),
	od("break", `\b(initial|break\w*|kiss off|in the break|downwind)\b`, "initial;break;in the break;kiss off"),
	od("launch", `\b(launch|catapult|cat (shot|1|2|3|4|one|two|three|four)|ready for (departure|takeoff)|request (taxi|departure)|take ?off)\b`, "request launch;ready for launch;catapult"),
	od("airborne", `\b(airborne|kilo|passing)\b`, "airborne"),
	od("established", `\b(established|in marshal|holding|in the stack|established in marshal)\b`, "established in marshal;holding"),
	od("overhead", `\b(over ?head|over the (ship|boat)|charlie)\b`, "overhead;overhead angels two"),
	od("cancel", `\b(cancel\w*|abort\w*|leaving|good ?day|diverting|divert)\b`, "cancel recovery;leaving frequency"),
	od("inbound", `\b(inbound|in bound|recover\w*|landing|to land|recovery|marking|case (1|2|3|one|two|three)|with you|check\w* in|hello)\b`, "inbound;inbound for recovery;request recovery;checking in"),
	od("deck", `\b(on deck|trapped|on the deck|aboard)\b`, "on deck"),
	od("sayagain", `\bsay again\b|\brepeat\b`, "say again"),
	od("radiocheck", `\bradio check\b|\bhow do you (read|hear)\b`, "radio check"),
	od("ack", `\b(roger|copy|copied|wilco|thanks|thank you|on course|angels \d+)\b`, "roger;copy;wilco"),
}

var guardOrders = []order{
	od("mayday", `\bmayday\b|\bemergency\b|\b(engine|flame ?out|fire|ejecting|bailing)\b|\bpan pan\b`, "mayday mayday mayday;declaring an emergency"),
	od("divert", `\bdiver\w*\b|\b(nearest|closest) (field|airfield|airport|airbase|runway|base)\b|\bplace to land\b`, "request divert;nearest airfield"),
	od("lost", `\b(lost|position|where am i|vectors?|heading|steer|homing)\b`, "I am lost;request position;request heading"),
	od("radiocheck", `\bradio check\b|\bhow do you (read|hear)\b|\b(test|testing)\b`, "radio check"),
	od("sayagain", `\bsay again\b|\brepeat\b`, "say again"),
	od("ack", `\b(roger|copy|copied|wilco|thanks|thank you|disregard)\b`, "roger;wilco"),
}

var EscortOrders = []struct{ Re, What, En, Fr string }{
	{`\b(home|rtb|return|go back|land|dismiss\w*|released|rentre\w*|retour\w*|base|terrain|libere\w*|merci)\b`, "home", "Copy, heading home.", "Reçu, on rentre."},
	{`\b(hold fire|weapons? (tight|hold|safe)|cease|stop (attack|shooting)|do not (fire|shoot)|cessez|halte|ne tire\w*|arrete\w*)\b`, "quiet", "Holding fire, staying with you.", "On ne tire plus, on reste avec toi."},
	{`\b(orbit|hold|wait|stay here|anchor|attend\w*|orbite\w*|reste\w* ici|patient\w*)\b`, "orbit", "Holding here.", "On attend ici."},
	{`\b(attack\w*|engage\w*|weapons? free|fire|kill|clear (him|them|the)|go get|attaqu\w*|tire\w*|feu|degage\w* (le|la|les))\b`, "attack", "Engaging.", "On engage."},
	{`\b(cover|join|rejoin|follow|form|close|with me|protect|escort|come back|couvr\w*|rejoin\w*|rejoign\w*|suis|suivez|suivre|proteg\w*|revien\w*|rassembl\w*)\b`, "cover", "Joining you, we cover you.", "On te rejoint, on te couvre."},
}

var hotRe = `\b(in|tipping|rolling|turning)( in)? (hot|from the (north|south|east|west)\w*)\b|\b(tipping|rolling) in\b|\brequest(ing)? (cleared hot|clearance|weapons? release)\b|\bin hot\b|\binbound hot\b|\bin heart\b`

var jtacOrders = []order{
	od("leave", `\b(checking out|check out|off station|good ?day|bingo|leaving|rtb)\b`, "checking out;off station"),
	od("hot", hotRe, "in hot;rolling in;tipping in"),
	od("off", `\b(off|off (safe|dry|hot|target)|weapons? (away|released?)|rifle|pickle|bombs? away|splash|ripple|bda|battle damage)\b`, "off safe;weapon away;request BDA"),
	od("nine", `\b((9|nine)[- ]?line|line ?(9|nine)|ready to copy|ready (for|to) (the )?(target|brief|tasking|copy)|request (a )?(target|tasking)|next target|new target|go ahead|send it)\b`, "ready for nine line;request target;next target"),
	od("where", `\b(talk ?on|where|bearing|direction|vector|heading|steer|update|say target)\b`, "vector to target;request talk on"),
	od("sayagain", `\bsay again\b|\brepeat\b`, "say again"),
	od("radiocheck", `\bradio check\b|\bhow do you (read|hear)\b`, "radio check"),
	od("tally", `\b(tally|capture\w*|contact|visual|in sight)\b`, "tally target"),
	od("nojoy", `\b(no joy|negative (contact|tally)|looking|cant see)\b`, "no joy;looking"),
	od("checkin", `\b(check(ing)? in|on station|available|as fragged|with you|hello|good (morning|evening|afternoon))\b`, "checking in;on station"),
	od("ack", `\b(roger|copy|copied|wilco|thanks|thank you|elevation|cleared hot|continue|wings? level)\b`, "roger;copy;wilco"),
}

var rangeOrders = []order{
	od("leave", `\b(complete|completed|leaving|checking out|check out|off range|good ?day|rtb|finished)\b`, "range work complete;leaving the range"),
	od("hot", hotRe, "in hot;rolling in;tipping in"),
	od("off", `\b(off|off (safe|dry|hot|target))\b`, "off safe;off dry"),
	od("where", `\b(where|bearing|direction|vector|heading|steer)\b`, "vector to the range"),
	od("score", `\b(score|scores|ranking|rank|spot|my (result|average))\b`, "say my score;request score"),
	od("sayagain", `\bsay again\b|\brepeat\b`, "say again"),
	od("radiocheck", `\bradio check\b|\bhow do you (read|hear)\b`, "radio check"),
	od("enter", `\b(request|check(ing)? in|inbound|enter\w*|entry|for range|range work|on station|hello)\b`, "request range entry;checking in"),
	od("ack", `\b(roger|copy|copied|wilco|thanks|thank you)\b`, "roger;copy;wilco"),
}
