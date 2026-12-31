package main

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// AWACS: "bogey dope", "picture", "declare", headings home and alerts. Formats:
// ALSSA Brevity and ACC, distances in nautical miles, magnetic headings.

var awacsOrders = []order{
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

// group gathers nearby aircraft of the same side.
type group struct {
	lead *Track
	n    int
	side string // "hostile", "bogey" or "friendly"
	dist float64
}

// sideOf classifies an aircraft seen by the radar.
func (e *Engine) sideOf(t *Track) string {
	own := e.Tr.Own
	switch {
	case own == nil || t.Side == "" || own.Side == "":
		return "bogey"
	case t.Side == own.Side:
		return "friendly"
	case t.Side == "neutral":
		return "neutral"
	}
	return "hostile"
}

// groups gathers the airborne traffic, from nearest to furthest from your aircraft.
func (e *Engine) groups(within float64) []group {
	o := e.Tr.Own
	if o == nil {
		return nil
	}
	var in []*Track
	for _, t := range e.Tr.List() {
		if t.Ground || t.GS < 60 || t.Pos.Sub(o.Pos).Len() > within {
			continue
		}
		in = append(in, t)
	}
	sort.SliceStable(in, func(i, j int) bool { return in[i].Pos.Sub(o.Pos).Len() < in[j].Pos.Sub(o.Pos).Len() })
	var l []group
next:
	for _, t := range in {
		s := e.sideOf(t)
		for i := range l {
			if g := &l[i]; g.side == s && g.lead.Pos.Sub(t.Pos).Len() < 3*nm && math.Abs(g.lead.AltFt-t.AltFt) < 10000 {
				g.n++
				continue next
			}
		}
		l = append(l, group{t, 1, s, t.Pos.Sub(o.Pos).Len()})
	}
	return l
}

func thousands(ft float64) string {
	if ft < 950 {
		return fmt.Sprintf("%d feet", max(100, round(ft, 100)))
	}
	return fmt.Sprintf("%d thousand", max(1, round(ft, 1000)/1000))
}

// aspect says how the group presents itself to your aircraft.
func aspect(t *Track, own Vec) string {
	a := math.Abs(angDiff(t.Trk, own.Sub(t.Pos).Hdg()))
	c := cardinal(t.Trk)
	switch {
	case a <= 20:
		return "hot"
	case a < 70:
		return "flank " + c
	case a <= 110:
		return "beam " + c
	}
	return "drag " + c
}

var reExact = regexp.MustCompile(`(?i)^(mig|su|tu|f|jf|a|av|il|j|h|l)[-_ ]?(\d{1,3})`)

// exactType names the aircraft with its number when the type gives it.
func exactType(t string) string {
	m := reExact.FindStringSubmatch(t)
	if m == nil {
		return spokenType(t)
	}
	n := strings.ToUpper(m[1])
	switch n {
	case "MIG":
		n = "MiG"
	case "SU", "TU", "IL":
		n = n[:1] + strings.ToLower(n[1:])
	}
	return n + "-" + m[2]
}

func (e *Engine) braa(g group) string {
	o, t := e.Tr.Own, g.lead
	v := t.Pos.Sub(o.Pos)
	s := fmt.Sprintf("BRAA %s, %s, %s, %s, %s", e.mag(v.Hdg()), miles(v.Len()), thousands(t.AltFt), aspect(t, o.Pos), g.side)
	if g.n > 1 {
		s += fmt.Sprintf(", %d contacts", g.n)
	}
	if n := exactType(t.Type); g.side != "bogey" && n != "" && n != "aircraft" {
		s += ", " + n
	}
	return s
}

var (
	reDeclare = regexp.MustCompile(`\b(\d{3})\b(?: (?:for|at|by|4))? ?(\d{1,3})\b`)
	reTanker  = regexp.MustCompile(`(?i)kc-?130|kc-?135|kc_?10|il-?78|tanker|a330`)
)

func (e *Engine) awacs(p *Pilot, in, norm string) {
	o := e.Tr.Own
	if o == nil {
		e.say(p, "", "", "negative radar contact, say your position")
		return
	}
	if e.raidAsk(p, in, norm) || e.samAsk(p, in, norm) || e.icptAsk(p, in, norm) || e.missionAsk(p, in, norm) || e.ops(p, in, norm) {
		return
	}
	blind := !e.Tr.SeesOthers
	switch in {
	case "home", "alpha", "mother":
		pos, name := e.F.Center(), e.F.Name
		if in == "mother" || in == "home" && e.CV.Phase != "" {
			if c := e.carrier(); c != nil {
				pos, name = c.Pos, "mother"
			} else {
				e.say(p, "", "", "negative contact with the carrier")
				return
			}
		}
		if in == "alpha" {
			v := o.Pos.Sub(pos)
			e.say(p, "", "", "from %s, %s, %s", name, e.mag(v.Hdg()), miles(v.Len()))
			return
		}
		v := pos.Sub(o.Pos)
		e.say(p, "", "", "%s bears %s, %s", name, e.mag(v.Hdg()), miles(v.Len()))
		return
	case "divert":
		f, _ := e.divert(o, nil)
		e.say(p, "", "", "%s", e.divertText(f, o))
		return
	case "fueled":
		p.tank = ""
		e.say(p, "", "", "copy refuel complete, resume own navigation")
		return
	case "splash":
		e.splashed(p)
		return
	case "leave":
		p.contacted = false
		e.say(p, "", "", "roger, good day")
		return
	}
	if blind {
		// The server hides positions: do not announce an empty sky.
		e.say(p, "", "", "radar contact, no picture available, vector to home plate available")
		return
	}
	all := e.groups(150 * nm)
	var foe []group
	for _, g := range all {
		if g.side == "hostile" || g.side == "bogey" {
			foe = append(foe, g)
		}
	}
	switch in {
	case "tanker":
		e.join(p)
	case "declare":
		at, asked := o.Pos.Add(dirVec(o.Trk).Mul(20*nm)), false
		if m := reDeclare.FindStringSubmatch(norm); m != nil {
			b, _ := strconv.ParseFloat(m[1], 64)
			r, _ := strconv.ParseFloat(m[2], 64)
			at, asked = o.Pos.Add(dirVec(b+e.F.MagVar).Mul(r*nm)), true
		}
		best, bd := -1, 10*nm
		if !asked { // without a position: the nearest group ahead
			bd = 60 * nm
		}
		for i, g := range all {
			if !asked && math.Abs(angDiff(g.lead.Pos.Sub(o.Pos).Hdg(), o.Trk)) > 60 {
				continue
			}
			if d := g.lead.Pos.Sub(at).Len(); d < bd {
				best, bd = i, d
			}
		}
		if best < 0 {
			e.say(p, "", "", "clean")
			return
		}
		e.say(p, "", "", "%s, %s", all[best].side, "group "+e.braa(all[best]))
	case "dope":
		if len(foe) == 0 {
			e.say(p, "", "", "clean")
			return
		}
		e.say(p, "", "", "group %s", e.braa(foe[0]))
		p.told["group"+foe[0].lead.ID] = e.Now()
	default: // picture, check-in on the frequency
		pre := ""
		if in == "checkin" {
			pre = "radar contact, "
		}
		if len(foe) == 0 {
			e.say(p, "", "", "%spicture clean", pre)
			return
		}
		s := []string{fmt.Sprintf("%d group%s", len(foe), map[bool]string{true: "s"}[len(foe) > 1])}
		for i, g := range foe[:min(3, len(foe))] {
			s = append(s, []string{"first", "second", "third"}[i]+" group "+e.braa(g))
		}
		e.say(p, "", "", "%s%s", pre, strings.Join(s, ", "))
	}
}

// awacsWatch announces an approaching threat on its own.
func (e *Engine) awacsWatch(p *Pilot, quiet bool) {
	o := e.Tr.Own
	if !quiet || o.Ground || !e.Tr.SeesOthers {
		return
	}
	if e.joinWatch(p, quiet) || e.icptWatch(p, quiet) || e.raidWatch(p, quiet) || e.routeTurn(p, quiet) || e.samWatch(p, quiet) {
		return
	}
	for _, g := range e.groups(35 * nm) {
		if g.side != "hostile" || e.icpt != nil && g.lead.Pos.Sub(e.icpt.last).Len() < 4*nm {
			continue
		}
		if a := aspect(g.lead, o.Pos); a != "hot" && g.dist > 12*nm {
			continue
		}
		if e.once(p, "group"+g.lead.ID, 90*time.Second) {
			e.say(p, "", "", "threat, group %s", e.braa(g))
			return
		}
	}
}
