// Package phrase writes numbers, headings and distances as they are said on the radio.
package phrase

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ogma/internal/domain/geo"
)

var digitWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "niner"}
var teens = []string{"ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"}
var tens = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}
var Alphabet = strings.Fields("alfa bravo charlie delta echo foxtrot golf hotel india juliett kilo lima mike november oscar papa quebec romeo sierra tango uniform victor whiskey x-ray yankee zulu")

func SpellDigits(s string) string {
	var o []string
	for _, r := range s {
		if r >= '0' && r <= '9' {
			o = append(o, digitWords[r-'0'])
		} else if r == '.' {
			if UsPoint.Load() {
				o = append(o, "point")
			} else {
				o = append(o, "decimal")
			}
		}
	}
	return strings.Join(o, " ")
}

func Small(n int) string {
	switch {
	case n < 10:
		return strings.Replace(digitWords[n], "niner", "nine", 1)
	case n < 20:
		return teens[n-10]
	case n < 100:
		if n%10 == 0 {
			return tens[n/10]
		}
		return tens[n/10] + " " + Small(n%10)
	}
	return SpellDigits(fmt.Sprint(n))
}

func altWords(n int) string {
	var o []string
	if n >= 1000 {
		o = append(o, SpellDigits(fmt.Sprint(n/1000)), "thousand")
	}
	if h := n % 1000 / 100; h > 0 {
		o = append(o, digitWords[h], "hundred")
	}
	if len(o) == 0 {
		return Small(n)
	}
	return strings.Join(o, " ")
}

var (
	reAlt      = regexp.MustCompile(`\b(\d{2,5}) (feet|meters)`)
	reCount    = regexp.MustCompile(`\b(\d{1,2}) (miles?|o'clock|minutes?|seconds?|aircraft)`)
	reThousand = regexp.MustCompile(`\b\d{1,2} thousand`)
	reInHg     = regexp.MustCompile(`\b(altimeter|QFE|Q F E) (\d\d)\.(\d\d)\b`)
	reNumber   = regexp.MustCompile(`\d+(?:\.\d+)?`)
	reReg      = regexp.MustCompile(`\b[A-Z]{1,2}-[A-Z]{3,4}\b|\b[A-Z]{2,5}\b`)
	ReSide     = regexp.MustCompile(`\b\d\d[LRC]\b`)
	reTypeNo   = regexp.MustCompile(`\b([A-Z]{1,2})-(\d+)\b`)
)

// Spoken turns the displayed text into text to be pronounced.
func Spoken(s string) string {
	letters := func(m string) string {
		var o []string
		for _, r := range m {
			if r >= 'A' && r <= 'Z' {
				o = append(o, Alphabet[r-'A'])
			}
		}
		return strings.Join(o, " ")
	}
	s = ReSide.ReplaceAllStringFunc(s, func(m string) string {
		return m[:2] + map[byte]string{'L': " left", 'R': " right", 'C': " center"}[m[2]]
	})
	s = LocalSpoken.Replace(s)
	s = strings.ReplaceAll(s, "QNH", "Q N H")
	s = strings.ReplaceAll(s, "QFE", "Q F E")
	s = reInHg.ReplaceAllString(s, "$1 $2$3") // « altimeter two niner niner two »
	s = strings.ReplaceAll(s, "BRAA", "bra")
	s = strings.ReplaceAll(s, "BRC", "B R C")
	s = strings.ReplaceAll(s, "CV-1", "C V one")
	s = reThousand.ReplaceAllStringFunc(s, func(m string) string {
		n := 0
		fmt.Sscan(m, &n)
		return Small(n) + " thousand"
	})
	s = strings.ReplaceAll(s, "VFR", "V F R")
	s = strings.ReplaceAll(s, "MiG", "mig")
	s = reTypeNo.ReplaceAllStringFunc(s, func(m string) string {
		p := reTypeNo.FindStringSubmatch(m)
		n := 0
		fmt.Sscan(p[2], &n)
		return strings.Join(strings.Split(p[1], ""), " ") + " " + Small(n)
	})
	s = reReg.ReplaceAllStringFunc(s, letters)
	s = reAlt.ReplaceAllStringFunc(s, func(m string) string {
		n := 0
		fmt.Sscan(m, &n)
		return altWords(n) + m[strings.IndexByte(m, ' '):]
	})
	s = reCount.ReplaceAllStringFunc(s, func(m string) string {
		n := 0
		fmt.Sscan(m, &n)
		return Small(n) + m[strings.IndexByte(m, ' '):]
	})
	s = reNumber.ReplaceAllStringFunc(s, func(m string) string { return " " + SpellDigits(m) + " " })
	s = strings.ReplaceAll(s, " - ", " ")
	return strings.Join(strings.Fields(strings.ReplaceAll(s, " ,", ",")), " ")
}

func Round(v, step float64) int { return int(math.Round(v/step) * step) }

func HdgText(h float64) string {
	n := Round(geo.Norm360(h), 5) % 360
	if n == 0 {
		n = 360
	}
	return fmt.Sprintf("%03d", n)
}

func Clock(brg, trk float64) string {
	n := int(math.Round(geo.Norm360(brg-trk)/30)) % 12
	if n == 0 {
		n = 12
	}
	return fmt.Sprintf("%d o'clock", n)
}

func Miles(m float64) string {
	n := int(math.Round(m / geo.Nm))
	if n <= 1 {
		return "1 mile"
	}
	return fmt.Sprintf("%d miles", n)
}

func Cardinal(h float64) string {
	return []string{"north", "north east", "east", "south east", "south", "south west", "west", "north west"}[int(math.Round(geo.Norm360(h)/45))%8]
}

func RegexpMust(s string) *regexp.Regexp { return regexp.MustCompile(s) }

var RequestText = map[string]string{
	"local": "a local departure or recovery", "hung": "hung ordnance", "cable": "arrested landing", "bird": "bird activity", "pirep": "pilot report", "nordo": "no radio", "dearmed": "dearm complete",
	"taxi": "taxi", "startup": "start-up", "takeoff": "takeoff", "inbound": "to land", "goaround": "going around", "vacated": "runway vacated", "leave": "a frequency change",
	"heading": "a heading to the field", "trafficq": "traffic information", "info": "airfield information", "taxiback": "taxi to parking", "lineup": "to line up", "final": "on final", "circuits": "circuits", "vectors": "vectors",
	"downwind": "downwind", "base": "base", "airborne": "airborne", "ready": "ready for departure", "overhead": "overhead break", "initial": "initial", "break": "in the break", "landing": "landing",
	"abortapp": "you are cancelling the approach", "crossing": "to cross the zone", "notready": "not ready", "mayday": "mayday", "pan": "pan pan", "minfuel": "minimum fuel", "divert": "a diversion", "split": "to split the flight", "fault": "a technical problem", "wind": "you request the wind", "altimeter": "you request the altimeter",
	"regime": "change of flight rules", "squawking": "squawk", "opsdone": "operations complete", "transq": "the transition level", "slotq": "a slot", "freqq": "a frequency", "codeq": "your squawk", "slowed": "speed under control",
	"climb": "unrestricted climb", "altq": "the altitude", "shutdown": "shutdown", "cancelifr": "cancel I F R", "level": "level change", "holding": "holding", "orbit": "orbit", "sfo": "simulated flameout", "follow": "traffic service", "fis": "flight information service",
	"myalt": "your altitude", "number": "your number", "rwychange": "a runway change", "rwystate": "the runway state", "turnafter": "a turn after departure",
	"efato": "a simulated engine failure", "lowcircuit": "a low level circuit", "deckland": "simulated carrier landings", "rodeo": "successive approaches", "work": "to work in the area", "navapp": "an approach on a beacon", "circling": "a circling approach",
	"extenddw": "an extended downwind", "steer": "a heading", "deviate": "a deviation", "direct": "a direct route", "speed": "a speed change", "eta": "your arrival time", "radarend": "the end of the radar service", "lowroute": "a low level route", "myposition": "your position",
	"colour": "the airfield colour", "rwydata": "the runway length", "rwycond": "the runway condition", "timeq": "a time check", "circuitq": "the traffic in the circuit", "svfr": "special V F R", "depkind": "a departure", "clrcopy": "your clearance", "techstart": "start-up",
	"altreport": "your altitude report", "souls": "persons on board", "assist": "emergency services", "clearedq": "cleared to land", "vacateq": "to vacate the runway", "fulllength": "full length",
	"formdep": "a formation departure", "scramble": "a scramble", "runup": "an engine run-up", "intersection": "an intersection departure", "emdescent": "an emergency descent",
	"sight": "traffic in sight", "nocontact": "negative contact", "ifr": "instrument approach", "radiocheck": "radio check", "flightplan": "your flight plan", "unable": "unable",
}

func Hash(s string) int {
	h := fnv.New32a()
	h.Write([]byte(s))
	return int(h.Sum32() >> 1)
}

func Clip(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(strings.TrimSpace(s), "")
}

func DecimalComma(v float64) string {
	b := []byte(fmt.Sprintf("%.1f", v))
	if i := slices.Index(b, '.'); i >= 0 {
		b[i] = ','
	}
	return string(b)
}

// Point names written as codes, the way they are pronounced.
var LocalSpoken = strings.NewReplacer("STRYK", "Strike", "FYTTR", "Fighter", "ACTON", "Acton", "FLEX", "Flex", "DREAM", "Dream", "CRAIG", "Craig", " DME", " D M E")

var (
	ReDot   = regexp.MustCompile(`\.(\D|$)`)
	ReNumTk = regexp.MustCompile(`^\d+(\.\d+)?$`)
)

func NoAccents(s string) string {
	return strings.Map(func(r rune) rune {
		if x, ok := plain[r]; ok {
			return x
		}
		return r
	}, s)
}

func Or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

func Itoa(n uint32) string { return strconv.FormatUint(uint64(n), 10) }
