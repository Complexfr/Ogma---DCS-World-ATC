package nlu

import (
	"math"
	"strings"
	"sync"

	"ogma/internal/domain/geo"
)

// Recovery by sound. When a phrase is not understood, each group of words is
// compared, phoneme by phoneme, with radio expressions. The sounds a French
// speaker confuses (th and z, silent h, r and w, long and short vowels) cost
// little.

type sound byte

// Sound classes: same class, small gap.
var soundClass = map[string]struct {
	id    byte
	vowel bool
}{
	"AA": {1, true}, "AO": {1, true}, "OW": {1, true}, "OY": {1, true}, "AH": {2, true}, "ER": {2, true}, "UH": {3, true}, "UW": {3, true}, "AE": {4, true}, "AW": {4, true}, "AY": {4, true},
	"EH": {5, true}, "EY": {5, true}, "IH": {6, true}, "IY": {6, true}, "Y": {6, true},
	"B": {20, false}, "P": {20, false}, "V": {21, false}, "F": {21, false}, "D": {22, false}, "T": {22, false}, "DH": {23, false}, "TH": {23, false}, "Z": {24, false}, "S": {24, false},
	"ZH": {25, false}, "SH": {25, false}, "CH": {25, false}, "JH": {25, false}, "G": {26, false}, "K": {26, false}, "L": {27, false}, "R": {28, false}, "W": {29, false}, "M": {30, false}, "N": {31, false}, "NG": {31, false}, "HH": {32, false},
}

var soundIDs = func() map[string]sound {
	m := map[string]sound{}
	for i, x := range soundNames {
		m[x] = sound(i)
	}
	return m
}()

var soundNames = []string{"AA", "AO", "OW", "OY", "AH", "ER", "UH", "UW", "AE", "AW", "AY", "EH", "EY", "IH", "IY", "Y", "B", "P", "V", "F", "D", "T", "DH", "TH", "Z", "S", "ZH", "SH", "CH", "JH", "G", "K", "L", "R", "W", "M", "N", "NG", "HH", "AH0"}

const nSounds = 40

// subCost is the cost of hearing one sound for another, gapCost of missing or adding one.
var subCost, gapCost = func() (s [nSounds][nSounds]float64, g [nSounds]float64) {
	for i, a := range soundNames {
		g[i] = soundWeight(a)
		for j, b := range soundNames {
			s[i][j] = soundGap(a, b)
		}
	}
	return
}()

func classOf(x string) (id byte, vowel bool) {
	c := soundClass[strings.TrimSuffix(x, "0")]
	return c.id, c.vowel
}

// soundWeight tells how much a sound counts: a breath is easily lost.
func soundWeight(a string) float64 {
	if _, vowel := classOf(a); vowel && a != "AH0" {
		return 0.6
	}
	switch a {
	case "HH":
		return 0.15
	case "AH0":
		return 0.25
	case "R", "W", "Y":
		return 0.55
	case "T", "D", "N":
		return 0.7
	}
	return 0.9
}

// nearSounds are easily taken for one another.
var nearSounds = map[string]float64{"DH D": 0.2, "DH Z": 0.2, "TH S": 0.2, "TH T": 0.25, "TH F": 0.35, "DH V": 0.4, "DH T": 0.4, "R W": 0.35, "V W": 0.35, "V B": 0.5, "M N": 0.5, "M NG": 0.5, "IY Y": 0.2, "UW W": 0.4, "OW W": 0.5, "AY IY": 0.45, "AW OW": 0.35, "L R": 0.6, "CH T": 0.5, "JH D": 0.5, "S SH": 0.4, "ER R": 0.4}

// soundGap tells how different two sounds are, from 0 to 1.
func soundGap(a, b string) float64 {
	if v, ok := nearSounds[a+" "+b]; ok {
		return v
	}
	if v, ok := nearSounds[b+" "+a]; ok {
		return v
	}
	ca, va := classOf(a)
	cb, vb := classOf(b)
	switch {
	case a == b:
		return 0
	case ca == cb:
		return 0.2
	case va && vb:
		return 0.45
	case !va && !vb:
		return 0.9
	}
	return 1
}

func SoundsOf(w string) []sound {
	if d, ok := sayDigit[w]; ok {
		w = d
	}
	var o []sound
	for _, x := range strings.Fields(w) {
		p, ok := Cmu()[x]
		if !ok {
			p = GuessPron(strings.ReplaceAll(x, "'", ""))
		}
		for _, y := range strings.Fields(p) {
			if y != "AH0" {
				y = strings.TrimRight(y, "012")
			}
			o = append(o, soundIDs[y])
		}
	}
	return o
}

var sayDigit = map[string]string{"0": "zero", "1": "one", "2": "two", "3": "three", "4": "four", "5": "five", "6": "six", "7": "seven", "8": "eight", "9": "nine", "10": "ten", "18": "eighteen"}

// SoundGap returns the gap between two sound sequences, relative to the length.
func SoundGap(a, b []sound) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 1
	}
	var r [64]float64
	if len(b)+1 > len(r) {
		return 1
	}
	for j, x := range b {
		r[j+1] = r[j] + gapCost[x]
	}
	for _, x := range a {
		diag := r[0]
		r[0] += gapCost[x]
		for j, y := range b {
			v := math.Min(diag+subCost[x][y], math.Min(r[j]+gapCost[y], r[j+1]+gapCost[x]))
			diag, r[j+1] = r[j+1], v
		}
	}
	return r[len(b)] / float64(len(b))
}

type saying struct {
	text   string
	intent string // to take the phase into account
	s      []sound
}

// sayings gathers the expressions expected on the radio, written the way parse reads them.
var sayings = sync.OnceValue(func() []saying {
	var l []saying
	for in, t := range map[string]string{
		"":           "runway;request;tower;ground;approach;to the;for the;with;the;point;north;south;east;west;miles;feet;heading;thousand;hundred;left;right;turning;established;zero;one;two;three;four;five;six;seven;eight;nine;ten;good morning;f eighteen;parking;active runway",
		"radiocheck": "radio check;how do you read",
		"startup":    "request startup;startup;start engines;ready to start",
		"taxi":       "request taxi;taxi;ready to taxi",
		"taxiback":   "taxi to parking;request parking",
		"ready":      "ready for departure;ready for line up;holding short;holding point;ready",
		"notready":   "not ready;need two minutes",
		"takeoff":    "request takeoff;takeoff;cleared for takeoff;ready for takeoff",
		"lineup":     "lining up;line up and wait;entering the runway",
		"airborne":   "airborne;is airborne;passing one thousand",
		"leave":      "leaving your frequency;leaving the frequency;leaving frequency;frequency change;good day;switching frequency",
		"crossing":   "cross the control zone;request transit;crossing",
		"inbound":    "inbound;inbound for landing;returning to base;straight in approach",
		"landing":    "landing;request landing;full stop;touch and go;for touch and go;low approach;cleared to land;cleared touch and go",
		"vectors":    "vectors;request vectors;radar vectors;visual approach;vectors for visual approach;vectors to final",
		"ifr":        "instrument approach;i l s approach;i f r;i l s;request i l s;precision approach;radar approach;radar talkdown;i f r clearance;request i f r clearance",
		"overhead":   "overhead break;overhead;request overhead break",
		"initial":    "initial;miles initial",
		"break":      "in the break;on the break",
		"downwind":   "downwind;right downwind;left downwind;turning downwind",
		"base":       "on base;turning base;left base;right base;base",
		"final":      "final;on final;short final;established on final;established on the localizer;established i l s",
		"goaround":   "going around;go around",
		"abortapp":   "abort approach;abort;cancel approach;cancel my approach",
		"vacated":    "runway vacated;vacated;clear of the runway",
		"sight":      "traffic in sight;in sight;visual with the traffic",
		"nocontact":  "negative contact;looking for traffic;no contact",
		"ack":        "roger;wilco;copied;copy;will report;will report base;will report final;will report downwind;gear down;three greens;number two;following",
		"wind":       "say wind;wind",
		"altimeter":  "altimeter;request altimeter;altimeter setting;say altimeter",
		"sayagain":   "say again;repeat",
		"heading":    "heading to the field;where is the airfield",
		"trafficq":   "any traffic;traffic information",
		"fis":        "flight information service;request flight information",
		"info":       "airfield information;request information",
		"mayday":     "mayday;declaring emergency;engine failure",
		"divert":     "request diversion;nearest airfield;divert",
		"split":      "split the flight;individual approaches",
		"minfuel":    "minimum fuel;low fuel;bingo fuel",
		"pan":        "pan pan",
		"circuits":   "closed traffic;request circuits;in the circuit",
		"climb":      "unrestricted climb",
		"squawking":  "squawk;squawk ident;ident;squawking;request squawk",
		"regime":     "request military control;request civil control;military;civil control;tactical;c a m;c a g;o a t;g a t",
		"opsdone":    "operations complete;mission complete",
		"holding":    "request holding;request to hold",
		"level":      "request descent;request climb;request flight level",
		"cancelifr":  "cancel i f r",
		"unable":     "unable;unable to comply",
		"standby":    "standby",
		"affirm":     "affirm;affirmative",
		"negative":   "negative",
		"hung":       "hung ordnance;hung bomb;hung store;hung missile",
		"dearmed":    "dearm complete",
		"cable":      "arrested landing;request arrested landing;approach end cable;hook down;cable cable cable;clear of the cable;in the cable",
		"bird":       "flock of birds;birds near the runway",
		"pirep":      "pilot report;moderate turbulence;light turbulence;severe turbulence;light icing;moderate icing;wind shear on final;braking action poor;braking action good;cloud tops",
		"nordo":      "no radio departure;no radio arrival;light signals",
	} {
		for _, x := range strings.Split(t, ";") {
			l = append(l, saying{x, in, SoundsOf(x)})
		}
	}
	return l
})

// reading is the cheapest way found to read a phrase up to a word.
type reading struct {
	cost   float64
	from   int // the word where its last expression starts
	text   string
	fix    float64 // sound gap of this expression
	intent string
}

// repair rewrites a phrase with the closest expressions by sound. Also returns the
// sound gap of the best expression kept.
func repair(words []string, prior map[string]float64, extra []saying) (string, float64) {
	n := len(words)
	if n == 0 || n > 40 {
		return "", 1
	}
	ws := make([][]sound, n)
	for i, w := range words {
		ws[i] = SoundsOf(w)
	}
	best := make([]reading, n+1)
	for i := 1; i <= n; i++ {
		best[i] = reading{best[i-1].cost + keepCost(words[i-1], len(ws[i-1])), i - 1, words[i-1], 0, ""}
		var span []sound
		for j := i - 1; j >= 0 && j >= i-5; j-- {
			span = append(append([]sound{}, ws[j]...), span...)
			for k, x := range [][]saying{sayings(), extra} {
				for _, y := range x {
					g, ok := sayingGap(span, y, prior)
					if !ok {
						continue
					}
					c := best[j].cost + g*float64(len(y.s)) + 0.25
					if k == 1 {
						c += 0.2
					}
					if c < best[i].cost {
						best[i] = reading{c, j, y.text, math.Max(g, short(len(y.s), g)), y.intent}
					}
				}
			}
		}
	}
	return readBack(best)
}

// readBack joins the expressions of the cheapest reading, and returns the best sound gap.
func readBack(best []reading) (string, float64) {
	var out []string
	gap := 1.0
	for i := len(best) - 1; i > 0; i = best[i].from {
		out = append([]string{best[i].text}, withoutDigits(out, best[i].text)...)
		if best[i].intent != "" && best[i].fix < gap {
			gap = best[i].fix
		}
	}
	if gap == 1 {
		gap = 0
	}
	return strings.Join(out, " "), gap
}

// withoutDigits removes from the words that follow an expression the digits it already has: "colt"
// alone is read "colt 1 1", and the "one one" heard after it would become a runway.
func withoutDigits(next []string, text string) []string {
	var digits []string
	for _, w := range strings.Fields(text) {
		if _, ok := sayDigit[w]; ok {
			digits = append(digits, sayDigit[w])
		}
	}
	if len(digits) == 0 || len(next) < len(digits) {
		return next
	}
	for i, d := range digits {
		if next[i] != d && sayDigit[next[i]] != d {
			return next
		}
	}
	return next[len(digits):]
}

// keepCost is the cost of keeping a word of n sounds: free if it belongs to the radio,
// otherwise costly.
func keepCost(w string, n int) float64 {
	if vocabSet[w] || w[0] >= '0' && w[0] <= '9' {
		return 0.12
	}
	if n <= 2 {
		return 0.3 * float64(n)
	}
	return 0.42 * float64(n)
}

// sayingGap compares what was heard with an expression, and tells whether it is close enough.
func sayingGap(span []sound, y saying, prior map[string]float64) (float64, bool) {
	n := len(y.s)
	if d := n - len(span); d > 4+n/3 || -d > 4+n/3 {
		return 0, false
	}
	g := SoundGap(span, y.s)
	if y.intent != "" {
		g = g*(1-prior["~"+y.intent]) + 0.02
	}
	return g, !(g > sayingLimit(n))
}

// sayingLimit is the largest gap accepted for an expression of n sounds.
func sayingLimit(n int) float64 {
	switch {
	case n < 3:
		return 0.12
	case n < 6:
		return 0.22
	case n >= 8:
		return 0.4
	}
	return 0.34
}

var nameCache sync.Map

// namesFor returns the pilot's callsign and the names of the airfield and its points.
func namesFor(callsign string, f *geo.Airfield) []saying {
	key := callsign
	if f != nil {
		key += "/" + f.Map + "/" + f.Name + "/" + geo.SectorNames(f.Map)
	}
	if v, ok := nameCache.Load(key); ok {
		return v.([]saying)
	}
	var l []saying
	add := func(x string) {
		if s := SoundsOf(x); len(s) >= 4 {
			l = append(l, saying{x, "", s})
		}
	}
	for _, c := range strings.Split(strings.ToLower(callsign), "|") {
		c = strings.TrimSpace(reClean.ReplaceAllString(c, " "))
		var o []string
		for _, w := range strings.Fields(c) {
			if w[0] >= '0' && w[0] <= '9' {
				o = append(o, strings.Split(w, "")...)
			} else {
				o = append(o, w)
			}
		}
		add(strings.Join(o, " "))
	}
	if f != nil {
		n := strings.ToLower(f.Name)
		for _, x := range []string{"", " tower", " ground", " approach"} {
			add(n + x)
		}
		for _, x := range geo.EnrouteNames(f) {
			add(strings.ToLower(x))
		}
		for _, x := range f.Points {
			add("point " + strings.ToLower(x.Name))
		}
		for _, x := range f.Locals {
			for _, a := range x.Alts[:1] {
				if x.Rec {
					add("request " + a + " recovery")
				} else {
					add("request " + a + " departure")
				}
			}
		}
	}
	nameCache.Store(key, l)
	return l
}

// short penalises brief expressions: they resemble too many words.
func short(n int, g float64) float64 {
	if n < 7 && g > 0.05 {
		return g + 0.12
	}
	return g
}
