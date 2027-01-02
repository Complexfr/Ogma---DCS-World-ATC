package nlu

import (
	"regexp"
	"strings"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

var NumWords = map[string]string{
	"zero": "0", "oh": "0", "one": "1", "wun": "1", "two": "2", "three": "3", "tree": "3", "four": "4", "fower": "4", "five": "5", "fife": "5",
	"six": "6", "seven": "7", "eight": "8", "nine": "9", "niner": "9", "ten": "10", "eleven": "11", "twelve": "12", "thirteen": "13", "fourteen": "14",
	"fifteen": "15", "sixteen": "16", "seventeen": "17", "eighteen": "18", "nineteen": "19", "twenty": "20", "thirty": "30", "forty": "40", "fifty": "50",
}

var rewrites = []struct {
	re *regexp.Regexp
	to string
}{
	{regexp.MustCompile(`\b(?:there is |there s |theres )?(?:nobody|no body|no one|noone)(?: is)? (on|at) (the|this) (active )?runway\b`), "no traffic $1 the runway"},
	{regexp.MustCompile(`\b(ready|cleared|clear|request) (two|2)\b`), "$1 to"},
	{regexp.MustCompile(`\b(ready|cleared|clear|request) (four|4)\b`), "$1 for"},
	{regexp.MustCompile(`\b(and bound|in bound|unbound)\b`), "inbound"},
	{regexp.MustCompile(`\blooking to (taxi|start|land|cross|depart|leave)\b`), "request $1"},
	{regexp.MustCompile(`\bready to (?:crank|spool)(?: up)?\b`), "request startup"},
	{regexp.MustCompile(`\b(?:return(?:ing)?|heading|coming) (?:back )?to base\b`), "inbound for landing"},
	{regexp.MustCompile(`\b(?:the|for|say) numbers\b`), "the airfield information"},
	{regexp.MustCompile(`\b(aboard|a board|abroad) (the )?(approach|takeoff|landing)\b`), "abort $3"},
	{regexp.MustCompile(`\bre port`), "report"},
	{regexp.MustCompile(`\b(sw[ao]lking|squawking)(\d)`), "squawk $2"},
	// "say again squawk", as recognition wrote it in flight.
	{regexp.MustCompile(`\b(?:say|see) (?:you )?(?:gains?|against)\b`), "say again"},
	{regexp.MustCompile(`\b(?:say again|series) (?:(?:the|my|your) )?(?:cook|croke|croak|crook|quark|quack|squeak|squash|score|walk)\b`), "say again squawk"},
	{regexp.MustCompile(`\b(squawks?|swalking|swalk|squak|squack|squalk|squaw|squad|squat|skwawk|scwawk|squark|squarking|squalking|squacking|squawking|squook|sqook|squok|squock)\b`), "squawk"},
	{regexp.MustCompile(`\b(i dent|idents|identing|identify|identity|identical|indent|eye dent|iden)\b`), "ident"},
	{regexp.MustCompile(`\b(o a t|oh a t|o 80|oh eighty)\b`), "oat"},
	{regexp.MustCompile(`\b(g a t|gee a t|g 80)\b`), "gat"},
	{regexp.MustCompile(`\b(c a m|kam|calm|come|camera|camp|can) (v|t|tango|india|victor|tactical|vfr|ifr|visual|instrument)\b`), "cam $2"},
	{regexp.MustCompile(`\b(c a g|kag|cage|cab|cake|gag) (v|i|india|victor|vfr|ifr|visual|instrument)\b`), "cag $2"},
	{regexp.MustCompile(`\b(militaries|militarie|milit[ae]r)\b`), "military"},
	{regexp.MustCompile(`\b(i f r|eye f r|i fr|if r|if4|if are|instrument flight rules)\b`), "ifr"},
	{regexp.MustCompile(`\b(i ls|eye l s|il s|ills approach|i l less|i less)\b`), "ils"},
	{regexp.MustCompile(`\b(p a r|g c a|ground controlled approach|talk down|talkdown)\b`), "talkdown"},
	{regexp.MustCompile(`\b(localiser|locali[sz]er|local iser|loc)\b`), "localizer"},
	{regexp.MustCompile(`\b(simulated flame ?out|s f o)\b`), "sfo"},
	{regexp.MustCompile(`\bsee you again\b`), "say again"},
	{regexp.MustCompile(`\bpointless\b`), "point"},
	{regexp.MustCompile(`\b(will go|we'll go) (will|report)\b`), "wilco $2"},
	{regexp.MustCompile(`\bsa(y|il) (ti|al|the al|ul)(ti)?meter\b`), "say altimeter"},
	{regexp.MustCompile(`\b(say|they|said) (win|when|went|wins|winds)\b`), "say wind"},
	{regexp.MustCompile(`\b(traffic|graphic) (and|in|an) ?(sight|site)\b|\btraffic insight\b`), "traffic in sight"},
	{regexp.MustCompile(`\b(india lima sierra|i l s)\b`), "ils"},
	{regexp.MustCompile(`\b(run (by|in way|double you|double)|rununway)\b`), "runway"},
	{regexp.MustCompile(`\b(down|town) w\b`), "downwind"},
	{regexp.MustCompile(`\b(run ?way|runun way|runn? ?u?n? way|run w|rwy|run away|one way|runaway|on way|run way's)\b`), "runway"},
	{regexp.MustCompile(`\b(take|taking|tick|tech|tik|takes|taken) (of|off|up|or)\b`), "takeoff"},
	{regexp.MustCompile(`\b(takeoffs|take-off|takeof|take-offs)\b`), "takeoff"},
	{regexp.MustCompile(`\btouch(es)? ?(and|n|an|in|to|&|end) ?(go|goes|goal|gold)\b`), "touchandgo"},
	{regexp.MustCompile(`\b(t and g|touch go|touch andgo)\b`), "touchandgo"},
	{regexp.MustCompile(`\b(going|go|goin) ?(around|a round|round)\b`), "goaround"},
	{regexp.MustCompile(`\b(down|don|town) ?(wind|win|when|went|wins|winds)\b`), "downwind"},
	{regexp.MustCompile(`\bcross ?(wind|win)\b`), "crosswind"},
	// Seen in a real flight.
	{regexp.MustCompile(`\btake a go(ff|f|of)\b`), "takeoff"},
	{regexp.MustCompile(`\b(hombaz+|hom ?baz+|(on|or|own|home) baz+)\b`), "on base"},
	{regexp.MustCompile(`\bkissing (off|of)\b`), "breaking"},
	{regexp.MustCompile(`\bshut(ting)? ?(down|off|f)\b|\brequests? shutting(?: down)?\b`), "shutdown"},
	{regexp.MustCompile(`\bfrequency approach\b`), "approach frequency"},
	{regexp.MustCompile(`\b(\d+|\w+) seconds (before|to|from) (the )?break\b`), "initial"},
	{regexp.MustCompile(`\bmod(e|es)? (one|won)\b`), "mode 1"},
	{regexp.MustCompile(`\bmod(e|es)? (two|to|too)\b`), "mode 2"},
	{regexp.MustCompile(`\bmod(e|es)? (three|free|tree)\b`), "mode 3"},
	{regexp.MustCompile(`\bmod(e|es)? (four|for)\b`), "mode 4"},
	{regexp.MustCompile(`\b(in|the) (patel|patent|patton|paton|battle)\b`), "$1 pattern"},
	{regexp.MustCompile(`\bunrestricted (clam\w*|clim\w*|claim\w*|clan\w*|crime)\b`), "unrestricted climb"},
	{regexp.MustCompile(`\b(bye ?bye|goodbye|bye)\b`), "good bye"},
	{regexp.MustCompile(`\b(in ?bound|in bond|unbound)\b`), "inbound"},
	{regexp.MustCompile(`\b(out ?bound)\b`), "outbound"},
	{regexp.MustCompile(`\b(taxy|taxying|taxiing|taxing|tax he|tack see|taxes|taxis|taxied)\b`), "taxi"},
	{regexp.MustCompile(`\b(start ?up|starting up|start engines?|engine start|starting engines?|engines? startup)\b`), "startup"},
	{regexp.MustCompile(`\bstraight ?in\b`), "straightin"},
	{regexp.MustCompile(`\b(low (approach|pass)|fly ?by)\b`), "lowpass"},
	{regexp.MustCompile(`\b(line|lining|lineup|lined|align|aligning) ?(up)?( and wait)?\b`), "lineup"},
	{regexp.MustCompile(`\b(position and hold)\b`), "lineup"},
	{regexp.MustCompile(`\b(clear|clearance|cleared|clearing)\b`), "cleared"},
	{regexp.MustCompile(`\b(batoumi|batoomi|patumi|batum|but to me|bathumi|vatumi|batu me|batsumi)\b`), "batumi"},
	{regexp.MustCompile(`\b(say it again|come again|repeat|please repeat)\b`), "say again"},
	{regexp.MustCompile(`\b(will comply|wilko|will co|willco|we'll co)\b`), "wilco"},
	// "runway in use" and "QNH", as recognition wrote them in flight.
	{regexp.MustCompile(`\b(?:run ?ways?|anyway|renewing|rain ?way|one ?way|runaway|railway|run away|on way|runny) (?:in |and |is |en |a |of )?(?:news|nuse|youth|used|use|yews|hues|views)\b`), "runway in use"},
	{regexp.MustCompile(`\bin (?:news|nuse|yews)\b`), "in use"},
	{regexp.MustCompile(`\b(?:active runway|runway active|the active)$`), "runway in use"},
	{regexp.MustCompile(`\b(?:queen|quinn|(?:q|queue|cue|kew|k) ?(?:and|n|en|in|an|m)) ?(?:h|age|ages|each|aitch|ache|eight|8|hr|nh)\b|\bq ?n ?age\b|\b(?:cunha|qnage|kunh|qmh|q m h|qnh s)\b`), "qnh"},
	{regexp.MustCompile(`\b(?:altimetre|altimeters|ultimeter|al timer|alt ?i ?meter|altometer|ultimate her)\b`), "altimeter"},
	{regexp.MustCompile(`\b(?:v f r|vfr) (?:entrance|entry|arrival|joining)\b`), "vfr inbound"},
	{regexp.MustCompile(`\b(q f e|qfe|queue f e|q fe)\b`), "qfe altimeter"},
	{regexp.MustCompile(`\b(q n h|qnh|queue n h|altimeter setting|altimeter)\b`), "altimeter"},
	{regexp.MustCompile(`\b(finals)\b`), "final"},
	{regexp.MustCompile(`\bfinal (honor|honour|runner|on a|winter)\b`), "final runway"},
	{regexp.MustCompile(`\b(and|un|own|an) final\b`), "on final"},
	{regexp.MustCompile(`\b(in ?shore|inch shall|in issue|initials)\b`), "initial"},
	{regexp.MustCompile(`\b(trigger|gears?|year|get|ger|dear|here|ear|you|youre|your|q) (down|town)\b`), "gear down"},
	{regexp.MustCompile(`\b(three|3|free) (greens?|grin)\b`), "3 green"},
	{regexp.MustCompile(`\b(but|bat|batch|butt|bad|bath) ?(to me|to my|meter|metre|me|mi) (work|war|word|were|tower|tour|power|wore|walk)( in)?\b`), "batumi tower"},
	{regexp.MustCompile(`\b(bat|batch|bath) ?(meter|metre|mi)\b|\bbut (meter|metre)\b`), "batumi"},
	{regexp.MustCompile(`\b(dunwin|dun win|downwin|down in|dawn wind|downwing)\b`), "downwind"},
	{regexp.MustCompile(`\b(in|on|at) (the )?(base|bays|bass|bases|bay|basis)\b`), "on base"},
	{regexp.MustCompile(`\b(for|full) (touching|touch|touches)\b|\b(tenchengo|tenchen go|touching go|tech and go|tachengo)\b`), "for touchandgo"},
	{regexp.MustCompile(`\bover (a|the|head) break\b`), "overhead break"},
	{regexp.MustCompile(`\b(?:direct |(?:direct )?integration )(?:in |to |on )?(?:the )?((?:left |right )?downwind)\b`), "join $1"}, // said by French pilots
	{regexp.MustCompile(`\boverride\b`), "overhead"},
	{regexp.MustCompile(`\b(overhead|altitude|overhead altitude) brakes?\b`), "$1 break"},
	{regexp.MustCompile(`\breports? (?:on|an|in) wind\b`), "report downwind"},
	{regexp.MustCompile(`\b(cancel|cancels|console|council|counsel|disregard) (my |the )?(last|previous) (request|message|transmission)\b`), "abort approach"},
	{regexp.MustCompile(`^ ?(.* )?an? (bird|bot|birth|board|bort) $`), " ${1}abort "},
	{regexp.MustCompile(`\bturning (left|right) runway\b`), "turning $1 to runway"},
	{regexp.MustCompile(`\b(well|we will|ill) (report|call|advise)\b`), "will $2"},
	{regexp.MustCompile(`\brequest (learning|lending|any|lining|leaning|landings)\b`), "request landing"},
	{regexp.MustCompile(`\bbatum\w*port\b`), "batumi airport"},
	{regexp.MustCompile(`\bbat(umi|oumi)(tower|approach|ground)\b`), "batumi $2"},
	{regexp.MustCompile(`\bkilomet(er|re)s?\b`), "km"},
	{regexp.MustCompile(`\b(nautical miles?|nautical|nm|miles|mile|nauts)\b`), "miles"},
	{regexp.MustCompile(`\b(may day|made a( made a)+|mayday)\b|^made a$`), "mayday"},
	{regexp.MustCompile(`\b(north) (east|west)\b`), "north$2"},
	{regexp.MustCompile(`\b(south) (east|west)\b`), "south$2"},
}

var vocab = strings.Fields(`runway takeoff touchandgo goaround downwind crosswind inbound outbound taxi startup straightin lowpass lineup cleared tower
 ground approach departure landing departing request ready holding position final initial overhead break breaking vectors heading traffic contact sight negative affirm affirmative
 braking action poor turbulence icing cable cables hook hung ordnance dearm birds flock report reports pilot signals shear
shutdown shutting parked apron ramp breaking kissing unrestricted transponder mode altitude
 vacated information weather qfe altimeter airborne circuit pattern closed emergency mayday frequency parking confirm unable standby cancel abort aborting visual unrestricted crossing transit north south
 east west northeast northwest southeast southwest miles feet right left short permission leaving vacating engines hornet correction disregard gear green entry bridge lake point tower wilco roger stop base turning precision localizer established instrument descent climb level squawk thousand hundred talkdown radar orbit angels military civil control squawk ident transponder tactical operations complete`)

var vocabSet = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range vocab {
		m[w] = true
	}
	return m
}()

func lev(a, b string) int {
	p := make([]int, len(b)+1)
	for j := range p {
		p[j] = j
	}
	for i := 1; i <= len(a); i++ {
		prev := p[0]
		p[0] = i
		for j := 1; j <= len(b); j++ {
			c := prev
			if a[i-1] != b[j-1] {
				c++
			}
			prev = p[j]
			p[j] = min(c, p[j]+1, p[j-1]+1)
		}
	}
	return p[len(b)]
}

func fixWord(w string) string {
	if len(w) < 5 || vocabSet[w] {
		return w
	}
	if len(w) < 7 && english(w) {
		return w // real short English word: do not distort it
	}
	best, bd := w, 1+len(w)/8+1
	for _, v := range vocab {
		if d := lev(w, v); d < bd && len(v) >= 5 {
			best, bd = v, d
		}
	}
	return best
}

var (
	reNoAsk = regexp.MustCompile(`\b(leav\w*|quit\w*|chang\w*|switch\w*|living)\b.*\bfreq|\brequest\w* .*\bapproach (frequency|freq)\b`)
	reClean = regexp.MustCompile(`[^a-z0-9.']+`)
)

func Normalize(s, callsign string, f *geo.Airfield, p *Parsed) string {
	s = strings.ToLower(s)
	s = phrase.ReDot.ReplaceAllString(s, " $1")
	s = strings.ReplaceAll(reClean.ReplaceAllString(s, " "), "'", "")
	s = " " + strings.Join(strings.Fields(s), " ") + " "
	for _, r := range rewrites {
		s = r.re.ReplaceAllString(s, r.to)
	}
	t := splitRunway(readNumbers(strings.Fields(s)))
	if f != nil {
		if r, svc := RouteStation(t, f); svc != "" {
			t, p.Svc = r, svc
		} else {
			t, p.Station, p.Svc = station1(t, f)
		}
	}
	for _, c := range strings.Split(callsign, "|") {
		n := len(t)
		if t = dropCallsign(t, c); len(t) < n && p.Callsign == "" {
			p.Callsign = c
		}
	}
	if f != nil {
		if p.Callsign != "" && p.Station == nil && p.Svc == "" {
			t = stationAfter(t, f, p)
		}
		t = places(t, f)
	}
	for i, w := range t {
		if !phrase.ReNumTk.MatchString(w) && !strings.HasPrefix(w, "point_") && FieldKeys()[w] == nil {
			t[i] = fixWord(w)
		}
	}
	return strings.Join(joinDigits(t), " ")
}

// readNumbers writes the numbers in digits.
func readNumbers(in []string) []string {
	var t []string
	for i, w := range in {
		w = numberWord(t, w)
		// "thirty one" -> 31
		if len(t) > 0 && len(w) == 1 && w > "0" && w <= "9" {
			if p := t[len(t)-1]; len(p) == 2 && p[1] == '0' && p[0] >= '2' && i > 0 && NumWords[in[i-1]] == p {
				t[len(t)-1] = p[:1] + w
				continue
			}
		}
		t = append(t, w)
	}
	return t
}

// Words heard in place of a digit, just after "runway" and after its first digit.
var (
	runwayFirst = map[string]string{"won": "1", "want": "1", "free": "3", "thirt": "3", "thir": "3"}
	runwayNext  = map[string]string{"won": "1", "want": "1", "free": "3"}
)

// numberWord writes a word in digits if it is a number, given the words before it.
func numberWord(t []string, w string) string {
	if len(t) == 0 {
		if n, ok := NumWords[w]; ok {
			return n
		}
		return w
	}
	last := t[len(t)-1]
	if w == "ain" && (last == "runway" || phrase.ReNumTk.MatchString(last)) {
		w = "8"
	} else if n, ok := NumWords[w]; ok {
		w = n
	} else if n, ok := runwayFirst[w]; ok && last == "runway" {
		w = n
	}
	// "three won" -> 31, "one free" -> 13 after "runway"
	if len(t) > 1 && t[len(t)-2] == "runway" && phrase.ReNumTk.MatchString(last) {
		if n, ok := runwayNext[w]; ok {
			w = n
		}
	}
	return w
}

// splitRunway: after "runway", a runway has two digits, the rest is an altitude.
func splitRunway(t []string) []string {
	for i := 1; i < len(t); i++ {
		if t[i-1] == "runway" && len(t[i]) >= 4 && phrase.ReNumTk.MatchString(t[i]) {
			t = append(t[:i:i], append([]string{t[i][:2], t[i][2:]}, t[i+1:]...)...)
		}
	}
	return t
}

// stationAfter reads "Colt 1-1, Batumi Tower, ...": airfield called after the callsign.
// Followed by a frequency, it is a readback and not a call.
func stationAfter(t []string, f *geo.Airfield, p *Parsed) []string {
	for i := 0; i < 2 && i+1 < len(t); i++ {
		if FieldKeys()[t[i]] != nil && stationWords[t[i+1]] && (i+2 == len(t) || t[i+2] != "on" && !phrase.ReNumTk.MatchString(t[i+2])) {
			t, p.Station, p.Svc = station1(t[i:], f)
			break
		}
	}
	return t
}

// joinDigits groups spelled digits: "1 3" -> "13".
// After "runway", two digits at most: "runway 1 2 2 thousand feet" is runway 12, 2 thousand feet.
func joinDigits(t []string) []string {
	digit := func(w string) bool { return len(w) == 1 && w[0] >= '0' && w[0] <= '9' }
	var o []string
	for i := 0; i < len(t); i++ {
		w := t[i]
		if digit(w) {
			for i+1 < len(t) && digit(t[i+1]) && (len(o) == 0 || o[len(o)-1] != "runway" || len(w) == 1 && w+t[i+1] <= "36") {
				i++
				w += t[i]
			}
		}
		o = append(o, w)
	}
	return o
}

// skel keeps the consonants, grouped by how alike they sound.
func skel(w string) string {
	var o []byte
	for i := 0; i < len(w); i++ {
		c := w[i]
		switch c {
		case 'a', 'e', 'i', 'o', 'u', 'y', 'h', 'w', '\'':
			continue
		case 'c', 'q', 'g':
			c = 'k'
		case 'd':
			c = 't'
		case 'b':
			c = 'p'
		case 'v':
			c = 'f'
		case 'z', 'x', 'j':
			c = 's'
		}
		if len(o) == 0 || o[len(o)-1] != c {
			o = append(o, c)
		}
	}
	return string(o)
}

// english tells whether a word is a real English word, and not an added place name.
func english(w string) bool {
	if _, place := placeNames[w]; place {
		return false
	}
	_, ok := Cmu()[w]
	return ok
}

// soundsLike tells whether a heard word may be the callsign's name.
func soundsLike(w, name string) bool {
	if w == name {
		return true
	}
	if len(name) < 3 || len(w) < 3 || vocabSet[w] {
		return false
	}
	a, b := skel(w), skel(name)
	return lev(w, name) <= len(name)/3 || len(a) > 1 && len(b) > 1 && (strings.HasPrefix(a, b) && len(a) <= len(b)+1 || strings.HasPrefix(b, a) && len(b) <= len(a)+1)
}
