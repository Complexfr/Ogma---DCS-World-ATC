// Package nlu understands what the pilot says.
package nlu

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Understanding: we look for the intent, not an exact phrase. 1. normalisation
// (numbers, homophones, recognition errors); 2. weighted patterns; 3. similarity
// to typical phrases; 4. the flight situation, provided by the engine, breaks
// ties.

type Parsed struct {
	Local    string // named local departure or return
	LocalRec bool
	Repaired string // phrase re-read by sound, otherwise empty
	Intent   string
	Score    float64
	Alt      string // second most likely intent
	AltScore float64
	Runway   string // last runway mentioned
	Kind     string // "tg", "low", "stop" or ""
	Circuits bool
	Dist     float64 // miles, 0 if absent
	Dir      string
	Point    string        // key of the reporting point mentioned
	Station  *geo.Airfield // airfield called at the start of the message
	Request  bool
	Svc      string // position called: ground, tower or approach
	Callsign string // callsign used, among the accepted ones
	Norm     string
	Learned  bool // understood thanks to a learned phrase
	Guess    bool // question asked because of the phase, not the words
}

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
	{regexp.MustCompile(`\b(squawks?|swalking|swalk|squak|squack|squalk|squaw|squad|squat|skwawk|scwawk|squark|squarking|squalking|squacking|squawking)\b`), "squawk"},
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
	{regexp.MustCompile(`\bshut(ting)? ?(down|off|f)\b|\brequests? shutting\b`), "shutdown"},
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
	{regexp.MustCompile(`\b(cancel|cancels|console|council|counsel|disregard) (my |the )?(last|previous) (request|message|transmission)\b`), "abort approach"},
	{regexp.MustCompile(`^ ?(.* )?an? (bird|bot|birth|board|bort) $`), " ${1}abort "},
	{regexp.MustCompile(`\bturning (left|right) runway\b`), "turning $1 to runway"},
	{regexp.MustCompile(`\b(well|we will|ill) (report|call|advise)\b`), "will $2"},
	{regexp.MustCompile(`\brequest (learning|lending|any|lining|leaning|landings)\b`), "request landing"},
	{regexp.MustCompile(`\bbatum\w*port\b`), "batumi airport"},
	{regexp.MustCompile(`\bbat(umi|oumi)(tower|approach|ground)\b`), "batumi $2"},
	{regexp.MustCompile(`\bkilomet(er|re)s?\b`), "km"},
	{regexp.MustCompile(`\b(nautical miles?|nautical|nm|miles|mile|nauts)\b`), "miles"},
	{regexp.MustCompile(`\b(may day|made a|mayday)\b`), "mayday"},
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
	in := strings.Fields(s)
	var t []string
	for i, w := range in {
		if w == "ain" && len(t) > 0 && (t[len(t)-1] == "runway" || phrase.ReNumTk.MatchString(t[len(t)-1])) {
			w = "8"
		} else if n, ok := NumWords[w]; ok {
			w = n
		} else if len(t) > 0 && t[len(t)-1] == "runway" {
			switch w {
			case "won", "want":
				w = "1"
			case "free", "thirt", "thir":
				w = "3"
			}
		}
		// "three won" -> 31, "one free" -> 13 after "runway"
		if len(t) > 1 && t[len(t)-2] == "runway" && phrase.ReNumTk.MatchString(t[len(t)-1]) {
			switch w {
			case "won", "want":
				w = "1"
			case "free":
				w = "3"
			}
		}
		// "thirty one" -> 31
		if len(t) > 0 && len(w) == 1 && w > "0" && w <= "9" {
			if p := t[len(t)-1]; len(p) == 2 && p[1] == '0' && p[0] >= '2' && i > 0 && NumWords[in[i-1]] == p {
				t[len(t)-1] = p[:1] + w
				continue
			}
		}
		t = append(t, w)
	}
	// After "runway", a runway has two digits: the rest is an altitude.
	for i := 1; i < len(t); i++ {
		if t[i-1] == "runway" && len(t[i]) >= 4 && phrase.ReNumTk.MatchString(t[i]) {
			t = append(t[:i:i], append([]string{t[i][:2], t[i][2:]}, t[i+1:]...)...)
		}
	}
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
	// "Colt 1-1, Batumi Tower, ...": airfield called after the callsign. Followed by a
	// frequency, it is a readback and not a call.
	for i := 0; f != nil && p.Callsign != "" && p.Station == nil && p.Svc == "" && i < 2 && i+1 < len(t); i++ {
		if FieldKeys()[t[i]] != nil && stationWords[t[i+1]] && (i+2 == len(t) || t[i+2] != "on" && !phrase.ReNumTk.MatchString(t[i+2])) {
			t, p.Station, p.Svc = station1(t[i:], f)
			break
		}
	}
	if f != nil {
		t = places(t, f)
	}
	for i, w := range t {
		if !phrase.ReNumTk.MatchString(w) && !strings.HasPrefix(w, "point_") && FieldKeys()[w] == nil {
			t[i] = fixWord(w)
		}
	}
	// Spelled digits: "1 3" -> "13".
	var o []string
	for i := 0; i < len(t); i++ {
		w := t[i]
		if len(w) == 1 && w[0] >= '0' && w[0] <= '9' {
			for i+1 < len(t) && len(t[i+1]) == 1 && t[i+1][0] >= '0' && t[i+1][0] <= '9' {
				i++
				w += t[i]
			}
		}
		o = append(o, w)
	}
	return strings.Join(o, " ")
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

// dropCallsign removes the pilot's callsign, even misheard, so that its digits and
// words are not taken for a request.
func dropCallsign(t []string, cs string) []string {
	name, num := "", ""
	for _, r := range strings.ToLower(cs) {
		if r >= '0' && r <= '9' {
			num += string(r)
		} else if r >= 'a' && r <= 'z' {
			name += string(r)
		}
	}
	digit := func(i int) bool { return i < len(t) && t[i][0] >= '0' && t[i][0] <= '9' }
	// group reads at most as many digits as the callsign has; the surplus stays.
	group := func(i int) (got string, end int, rest string) {
		for digit(i) && len(got) < len(num) {
			if got != "" && strings.HasPrefix(num, got) && !strings.HasPrefix(num, got+t[i]) && !strings.HasPrefix(got+t[i], num) {
				break // "Colt one, five miles"
			}
			got += t[i]
			i++
		}
		if len(got) > len(num) && strings.HasPrefix(got, num) {
			got, rest = num, got[len(num):]
		}
		return got, i, rest
	}
	var o []string
	done := false
	for i := 0; i < len(t); i++ {
		if num != "" && !done && i < 4 && (t[i] == "won" || t[i] == "want" || t[i] == "wind") && (digit(i+1) || i > 0 && soundsLike(t[i-1], name)) {
			t[i] = "1" // "Colt won one"
		}
		if num != "" && digit(i) && (i == 0 || t[i-1] != "runway") {
			got, end, rest := group(i)
			next := ""
			if end < len(t) {
				next = t[end]
			}
			unit := rest == "" && (next == "miles" || next == "feet" || next == "km")
			sound, cut := false, len(o)
			for k := 1; k <= 2 && k <= len(o); k++ {
				if soundsLike(strings.Join(o[len(o)-k:], ""), name) {
					sound, cut = true, len(o)-k
				}
			}
			start := !done && len(o) <= 2 // at the start, everything before the number is the callsign
			for _, w := range o {
				start = start && !vocabSet[w]
			}
			close := got == num || got != "" && strings.HasPrefix(num, got) || len(got) == len(num) && got[len(got)-1] == num[len(num)-1]
			if !unit && (sound && close || start && got == num) || unit && sound && got == num && end-i > 1 {
				if !sound || start {
					cut = 0
				}
				o, done = o[:cut], true
				if rest != "" {
					o = append(o, rest)
				}
				i = end - 1
				continue
			}
		}
		if n := nameAt(t[i:], name); n > 1 || n == 1 && num == "" && t[i] != name {
			i += n - 1
			continue
		}
		if t[i] == name && len(name) > 2 && (num == "" || !digit(i+1) && (i+1 >= len(t) || t[i+1] != "won" && t[i+1] != "want")) {
			continue
		}
		o = append(o, t[i])
	}
	return o
}

// ---- Place names -------------------------------------------------------------

// nameAt counts the words, at the start of t, that form a player name.
func nameAt(t []string, name string) int {
	if len(name) < 4 || t[0][0] <= '9' || vocabSet[t[0]] && !strings.HasPrefix(name, t[0]) {
		return 0
	}
	best, bd := 0, 0.34
	for n := 1; n <= 4 && n <= len(t); n++ {
		h, plain := strings.Join(t[:n], ""), true
		for _, w := range t[:n] {
			plain = plain && (vocabSet[w] || english(w))
		}
		if g := nameGap(h, name); g < bd && (!plain || g == 0) {
			best, bd = n, g
		}
	}
	return best
}

func Joined(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var FieldKeys = sync.OnceValue(func() map[string]*geo.Airfield {
	m := map[string]*geo.Airfield{}
	for _, f := range geo.Fields {
		m[Joined(f.Name)] = f
	}
	return m
})

// fold brings together spellings of the same sound.
func fold(w string) string {
	w = strings.NewReplacer("ck", "k", "c", "k", "q", "k", "ph", "f", "ou", "u", "oo", "u", "ee", "i", "y", "i", "z", "s").Replace(w)
	var o []byte
	for i := 0; i < len(w); i++ {
		if i == 0 || w[i] != w[i-1] {
			o = append(o, w[i])
		}
	}
	return string(o)
}

// nameGap returns the relative gap between what was heard and a name.
func nameGap(heard, name string) float64 {
	d := float64(min(lev(heard, name), lev(fold(heard), fold(name)))) / float64(len(name))
	if a, b := skel(heard), skel(name); a == b && len(a) > 1 {
		d *= 0.5
	}
	return d
}

var stationWords = map[string]bool{"tower": true, "ground": true, "approach": true, "airport": true, "airfield": true, "radio": true, "control": true}

// closest finds the airfield on the same map whose name is most alike.
func closest(heard string, f *geo.Airfield, limit float64) *geo.Airfield {
	var best, second *geo.Airfield
	bd, sd := 9.0, 9.0
	for _, x := range geo.Fields {
		if x.Map != f.Map {
			continue
		}
		far := x.Local(f.Lat, f.Lon).Len()
		if far > 250*geo.Nm {
			continue
		}
		names := []string{Joined(x.Name)}
		if w := strings.Fields(strings.ToLower(x.Name)); len(w) > 1 {
			for _, p := range w {
				if len(p) >= 5 && (!english(p) || p == w[0]) {
					names = append(names, p)
				}
			}
		}
		for _, n := range names {
			// When equally alike, the nearest wins.
			g := nameGap(heard, n) + far/(1000*geo.Nm)*0.05
			if g < bd {
				if best != x {
					second, sd = best, bd
				}
				best, bd = x, g
			} else if g < sd && x != best {
				second, sd = x, g
			}
		}
	}
	// Badly distorted name: no other airfield may be as close a match.
	if bd >= limit || bd > 0.35 && second != nil && sd-bd < 0.08 {
		return nil
	}
	return best
}

// station1 finds the airfield called at the start of the message and removes it.
// notCall: words that open an instruction, never a call.
var notCall = map[string]bool{"contact": true, "contacting": true, "enter": true, "join": true, "report": true, "taxi": true, "push": true, "after": true, "when": true, "expect": true, "hold": true, "holding": true, "continue": true, "climb": true, "descend": true, "maintain": true, "turn": true, "squawk": true, "will": true, "switching": true, "transition": true, "pass": true, "say": true, "you": true, "cross": true, "crossing": true, "vacate": true, "number": true, "cleared": true}

func station1(t []string, f *geo.Airfield) ([]string, *geo.Airfield, string) {
	k := 0
	for k < len(t)-1 && (t[k] == "roger" || t[k] == "wilco" || t[k] == "copy" || t[k] == "ok" || t[k] == "okay") {
		k++
	}
	if len(t) > 0 && notCall[t[k]] {
		return t, nil, "" // "contact Kutaisi Tower on 134.0": an instruction read back, not a call
	}
	for i := 0; i < len(t) && i < 6 && !(t[i][0] >= '0' && t[i][0] <= '9'); i++ {
		if !stationWords[t[i]] {
			continue
		}
		from := 0
		for from < i && (t[from] == "hello" || t[from] == "hi" || t[from] == "good" || t[from] == "morning" || t[from] == "evening" || t[from] == "afternoon" || t[from] == "day") {
			from++
		}
		head := t[from:i]
		if len(head) == 0 {
			if from == 0 && (i+1 < len(t)) {
				return t[1:], nil, svcOf(t[0])
			}
			return t, nil, ""
		}
		plain := true
		for _, w := range head {
			plain = plain && vocabSet[w]
		}
		if plain && FieldKeys()[strings.Join(head, "")] == nil {
			return t, nil, "" // "request overhead approach"
		}
		if x := closest(strings.Join(head, ""), f, 0.6); x != nil {
			return append(append([]string{}, t[:from]...), t[i+1:]...), x, svcOf(t[i])
		}
		return t, nil, ""
	}
	for n := min(3, len(t)); n > 0; n-- { // "Kobuleti, Colt 1-1..."
		h := strings.Join(t[:n], "")
		common := english(h)
		limit := 0.26
		if common || vocabSet[h] || len(h) < 4 {
			limit = 0.06
		}
		if x := closest(h, f, limit); x != nil && t[0][0] > '9' {
			return t[n:], x, ""
		}
	}
	return t, nil, ""
}

func svcOf(w string) string {
	switch w {
	case "tower", "ground", "approach":
		return w
	}
	return ""
}

var pointCue = map[string]bool{"point": true, "points": true, "over": true, "at": true, "via": true, "report": true, "reporting": true, "entry": true, "passing": true, "reaching": true, "exit": true, "overhead": true, "to": true, "position": true, "by": true, "pointa": true, "approaching": true, "through": true}

var Directions = map[string]bool{"north": true, "south": true, "east": true, "west": true, "northeast": true}

// places replaces reporting points and airfields with a single form.
func places(t []string, f *geo.Airfield) []string {
	var o []string
	for i := 0; i < len(t); i++ {
		if t[i][0] >= '0' && t[i][0] <= '9' {
			o = append(o, t[i])
			continue
		}
		cue := i > 0 && pointCue[t[i-1]]
		var hit *geo.Point
		used, bd := 0, 1.0
		for n := 1; n <= 3 && i+n <= len(t); n++ {
			h := strings.Join(t[i:i+n], "")
			// Right after "point", the choice is narrow: a larger gap is tolerated.
			sure := i > 0 && (t[i-1] == "point" || t[i-1] == "points" || t[i-1] == "pointa")
			after := i+n < len(t) && (t[i+n] == "point" || t[i+n] == "entry")
			common := english(h)
			for k := range f.Points {
				p := &f.Points[k]
				j := Joined(p.Name)
				limit := 0.36
				word := english(j)
				if word || strings.Contains(p.Name, " ") || len(j) < 5 {
					limit = 0.13
				}
				if common || vocabSet[h] {
					limit = 0.01
				}
				if h == j && !Directions[j] && j != Joined(f.Name) && j != "foxtrot" || cue || after {
					if cue && !Directions[j] && !vocabSet[h] && !word {
						limit = max(limit, 0.3)
						if sure {
							limit = 0.55
						}
					}
				} else if Directions[j] || j == Joined(f.Name) || word {
					continue
				}
				g := nameGap(h, j)
				if sure && len(h) >= 3 && strings.HasPrefix(j, h) {
					g = min(g, 0.5) // name cut short
				}
				if g < limit && (g < bd || g == bd && n > used) {
					hit, used, bd = p, n, g
				}
			}
		}
		if hit != nil {
			if len(o) > 0 && o[len(o)-1] == "point" {
				o = o[:len(o)-1]
			}
			if len(o) > 0 && o[len(o)-1] == "overhead" {
				o[len(o)-1] = "over" // overhead the point, not the airfield
			}
			o = append(o, "point_"+strings.ReplaceAll(hit.Key, " ", "_"))
			i += used - 1
			if i+1 < len(t) && t[i+1] == "point" {
				i++
			}
			continue
		}
		found := false
		for n := min(3, len(t)-i); n > 0 && !found; n-- {
			h := strings.Join(t[i:i+n], "")
			common := english(h)
			if len(h) < 5 || vocabSet[h] || common && FieldKeys()[h] == nil {
				continue
			}
			if x := closest(h, f, 0.2); x != nil {
				o, i, found = append(o, Joined(x.Name)), i+n-1, true
			}
		}
		if !found {
			o = append(o, t[i])
		}
	}
	return o
}

type rule struct {
	intent string
	w      float64
	re     *regexp.Regexp
}

func rl(intent string, w float64, re string) rule { return rule{intent, w, regexp.MustCompile(re)} }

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
	rl("sfo", 1.16, `\bsfo\b|\b(practice|simulated) (forced landing|flame ?out|engine)\b`),
	rl("highkey", 1.1, `\bhigh key\b`),
	rl("lowkey", 1.1, `\blow key\b`),
	rl("crossrwy", 1.1, `\b(cross|crossing) (the |active )*runway\b`),
	rl("final", 1.16, `\bestablished\b.*\b(ils|localizer|glide|final|axis)\b|\b(ils|localizer) established\b|\bfully established\b|^established$`),
	rl("goaround", 1.2, `\b(going missed|missed approach|on the missed)\b`),
	rl("downwind", 1.04, `\bdownwind\b`),
	rl("base", 1.04, `\b(turning|on|left|right|established|at) (left |right )?base\b|\bbase (leg|turn|runway)\b|^base\b|\bbase to final\b`),
	rl("final", 1.04, `\bfinal\b|\bshort final\b|\bon approach\b|\b3 ?miles out\b`),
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
	"taxi":      {"we would like to go to the runway", "can i start moving", "all set to go to the holding point", "want to depart please", "going flying", "ready for the runway"},
	"startup":   {"can i turn on my engines", "permission to start", "want to light the engines", "firing up the jet"},
	"takeoff":   {"can i leave now", "i am leaving the ground", "lets go flying now", "full power now", "permission to depart", "am i good to go", "accelerating on the runway"},
	"inbound":   {"i want to come home", "going to land at your airport", "coming to your field", "approaching the airfield", "back for landing soon", "want to put it down at your field"},
	"goaround":  {"i am not landing i will try again", "climbing back up aborting the landing", "too high trying again", "pulling up again"},
	"vacated":   {"i am off now and stopped", "we are out of the way", "i have left it now", "runway is behind me"},
	"leave":     {"we are heading out to the mission area", "talk to you later", "pushing tactical", "going to another frequency", "departing to the working area"},
	"heading":   {"i do not know where i am", "help me find the airport", "can you point me to the field"},
	"trafficq":  {"is anybody else flying here", "who else is flying nearby", "is the pattern busy", "am i alone here"},
	"info":      {"what are the conditions", "how is the weather over there", "which way are you landing", "say conditions at the field"},
	"sayagain":  {"i could not understand you", "what", "sorry what was that"},
	"taxiback":  {"where do i park", "going to my parking spot", "want to park the jet", "shutting down"},
	"lineup":    {"can i go on the runway", "may i enter", "going on to the runway"},
	"final":     {"i am lined up to land", "runway straight ahead of me", "coming down the slope now", "ready to land now"},
	"circuits":  {"i want to practice landings", "staying around the field for training", "doing laps around the airport"},
	"vectors":   {"give me headings to land", "bring me in", "talk me down to the runway"},
	"emergency": {},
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

var (
	reRwySide = regexp.MustCompile(`\b(\d{1,2}) (left|right|center)\b( (?:hand|downwind|base|turn|break|circuit|pattern|traffic))?`)
	reRunway  = regexp.MustCompile(`\brunway (\d{1,3})\b`)
	reBare    = regexp.MustCompile(`\b(?:land|landing|takeoff|final|base|downwind|initial|touchandgo|lowpass|correction|short|lineup|departure) (?:on )?(\d{2})\b(?: (miles|feet))?`)
	reDist    = regexp.MustCompile(`\b(\d+(?:\.\d+)?) miles\b`)
	reDir     = regexp.MustCompile(`\b(northeast|northwest|southeast|southwest|north|south|east|west)\b`)
	rePoint   = regexp.MustCompile(`\bpoint_(\w+)`)
	// "will report on final" announces a future message, not a position.
	reFuture = regexp.MustCompile(`\b(will|ill|wilco) (report|call)( you)?( (?:on|at|in|the|when|established|turning|left|right|short|point_\w+|final|base|downwind|initial))*`)
	reReq    = regexp.MustCompile(`\b(request|requesting|like|want|may|can|could|prefer|permission|possible)\b`)
)

// Parse understands a phrase; if the text alone is not enough, it is re-read by
// sound, using radio expressions.
func Parse(text, callsign string, prior map[string]float64, f *geo.Airfield) Parsed {
	q := ParseText(text, callsign, prior, f)
	if q.Score >= SureScore {
		return q
	}
	if in, sure := Learned.Find("", q.Norm); in != "" && prior["~"+in] > -1 {
		s := SureScore - 0.02
		if sure && prior["~"+in] >= 0 {
			s = 0.9 // learned and expected in this phase
		}
		q.Alt, q.AltScore = q.Intent, q.Score
		q.Intent, q.Score, q.Learned = in, s, true
		return q
	}
	words := strings.Fields(strings.ReplaceAll(reClean.ReplaceAllString(phrase.ReDot.ReplaceAllString(strings.ToLower(text), " $1"), " "), "'", ""))
	fixed, gap := repair(words, prior, namesFor(callsign, f))
	if fixed == "" {
		return q
	}
	r := ParseText(fixed, callsign, prior, f)
	r.Score *= 1 - 1.1*gap
	r.AltScore *= 1 - 1.1*gap
	if r.Score <= q.Score+0.05 {
		return q
	}
	if gap > 0.1 && prior["~"+r.Intent] <= 0 || gap > 0.22 {
		r.Score = math.Min(r.Score, SureScore-0.01) // plausible: needs confirming
	}
	r.Repaired = fixed
	return r
}

func ParseText(text, callsign string, prior map[string]float64, f *geo.Airfield) Parsed {
	p := Parsed{}
	n := Normalize(text, callsign, f, &p)
	p.Norm = n
	// A correction cancels what comes before it for the values, not for the intent.
	vals := n
	for _, k := range []string{" correction ", " i mean ", " sorry "} {
		if i := strings.LastIndex(vals, k); i >= 0 {
			vals = "correction " + vals[i+len(k):]
		}
	}
	runway := func(s string) string {
		if m := reRunway.FindAllStringSubmatch(s, -1); m != nil {
			return m[len(m)-1][1]
		}
		if m := reBare.FindAllStringSubmatch(s, -1); m != nil && m[len(m)-1][2] == "" {
			return m[len(m)-1][1]
		}
		return ""
	}
	if p.Runway = runway(vals); p.Runway == "" {
		p.Runway = runway(n)
	}
	// "runway 21 left": only where there are parallel runways.
	if p.Runway != "" && f != nil && len(f.Strips) > 1 {
		for _, m := range reRwySide.FindAllStringSubmatch(n, -1) {
			if x := m[1] + map[string]string{"left": "L", "right": "R", "center": "C"}[m[2]]; m[1] == p.Runway && m[3] == "" && f.StripOf(x) != nil {
				p.Runway = x
			}
		}
	}
	switch {
	case strings.Contains(n, "touchandgo"), strings.Contains(n, "the option"):
		p.Kind = "tg"
	case strings.Contains(n, "lowpass"):
		p.Kind = "low"
	case strings.Contains(n, "full stop"):
		p.Kind = "stop"
	}
	p.Request = reReq.MatchString(n)
	if m := reDist.FindStringSubmatch(vals); m != nil {
		p.Dist, _ = strconv.ParseFloat(m[1], 64)
	}
	if m := reDir.FindString(vals); m != "" {
		p.Dir = m
	}
	for _, m := range rePoint.FindAllStringSubmatch(vals, -1) {
		p.Point = strings.ReplaceAll(m[1], "_", " ")
	}
	n = reFuture.ReplaceAllString(n, "will report")

	score := map[string]float64{}
	for _, r := range rules {
		if r.re.MatchString(n) {
			if r.intent == "circuits" {
				p.Circuits = true
			}
			score[r.intent] = math.Max(score[r.intent], r.w)
		}
	}
	for _, in := range []string{"altimeter", "wind", "info", "transq", "freqq"} {
		if score[in] > 0 {
			delete(score, "sayagain") // "say again the QNH": one item, not the whole message
		}
	}
	if reNoAsk.MatchString(n) {
		delete(score, "freqq") // the pilot is leaving the frequency, not asking for it
	}
	for in, l := range examples {
		for _, e := range l {
			if s := similarity(n, e); s > 0.5 {
				score[in] = math.Max(score[in], 0.35+0.5*s)
			}
		}
	}
	for in, s := range score {
		s *= 1 + prior[in]
		if s > p.Score || s == p.Score && in < p.Intent {
			p.Alt, p.AltScore = p.Intent, p.Score
			p.Intent, p.Score = in, s
		} else if s > p.AltScore {
			p.Alt, p.AltScore = in, s
		}
	}
	if name, rec, ok := LocalAsk(f, n); ok {
		p.Local, p.LocalRec = name, rec
		if name != "" {
			p.Point = "" // the name of the procedure, not a position
		}
		switch p.Intent {
		case "ready", "takeoff", "airborne", "startup", "goaround", "mayday", "pan":
		default:
			p.Intent, p.Score = "local", 2
		}
	}
	return p
}

// RouteStation recognises "Rostov Control", "Kingpin" or "Military" at the start.
func RouteStation(t []string, f *geo.Airfield) ([]string, string) {
	best, svc, used := 0.42, "", 0
	for _, z := range geo.Zones {
		if z.Map != f.Map || z.Old {
			continue
		}
		for _, v := range []string{station.Civil, station.Military} {
			w := strings.Fields(strings.ToLower(z.Station(v)))
			last := w[len(w)-1]
			for n := 1; n <= 4 && n <= len(t); n++ {
				if len(w) == 1 { // callsign alone, like "Kingpin"
					if g := nameGap(strings.Join(t[:n], ""), last); n < 3 && g < min(best, 0.3) {
						best, svc, used = g, v, n
					}
					continue
				}
				end := t[n-1]
				if end == "centre" {
					end = "center"
				}
				if n < 2 || end != last && !(end == "control" && (last == "radar" || last == "center")) || n < len(t) && t[n] == "zone" {
					continue
				}
				if g := nameGap(strings.Join(t[:n-1], ""), strings.Join(w[:len(w)-1], "")); g < best {
					best, svc, used = g, v, n
				}
			}
		}
	}
	if svc != "" {
		return t[used:], svc
	}
	if len(t) > 1 && t[0] == "military" && t[1] != "zone" {
		if t[1] == "control" {
			return t[2:], station.Military
		}
		return t[1:], station.Military
	}
	if len(t) > 1 && t[0] == "civil" && (t[1] == "control" || t[1] == "radar") {
		return t[2:], station.Civil
	}
	return t, ""
}
