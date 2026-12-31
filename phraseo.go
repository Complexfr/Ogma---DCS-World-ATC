package main

import (
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
)

// Phraseology by country. The engine writes ICAO phraseology everywhere; at
// American airfields, it is rewritten the FAA way.

// us is true where people talk as in the United States.
func (e *Engine) us() bool {
	z := zoneOf[e.F]
	return z != nil && z.Codes == "us" && !e.French
}

// usPoint: "point" instead of "decimal" in spoken frequencies.
var usPoint atomic.Bool

type usRule struct {
	re *regexp.Regexp
	to string
}

func usRe(re, to string) usRule { return usRule{regexp.MustCompile(re), to} }

var usRules = []usRule{
	usRe(`\bwind (\d{3}) degrees (\d+) knots`, "wind $1 at $2"),
	usRe(`\bident observed, identified\b`, "ident observed, radar contact"),
	usRe(`(^|, )identified( by position)?\b`, "${1}radar contact"),
	usRe(`\bradar contact, radar contact\b`, "radar contact"),
	usRe(`(^|, )(climb|descend) (\d+ feet|flight level \d+)`, "$1$2 and maintain $3"),
	usRe(`\b(left|right)-hand circuit runway`, "make $1 traffic runway"),
	usRe(`\bcircuit altitude`, "pattern altitude"),
	usRe(`\bhold short runway`, "hold short of runway"),
	usRe(`\btaxi to holding point (\w+(?: \w+)*), runway (\d\d[LRC]?)`, "runway $2, taxi to $1"),
	usRe(`\bbacktrack approved, vacate via`, "back-taxi approved, exit at"),
	usRe(`\bvacate (left|right) via`, "turn $1 at"),
	usRe(`\bvacate (when able|via|immediately)`, "exit $1"),
	usRe(`, when vacated contact\b`, ", contact"),
	usRe(`\bconfirm runway vacated`, "confirm clear of the runway"),
	usRe(`\breport when vacated`, "report clear of the runway"),
	usRe(`\breport (?:runway )?vacated`, "report clear of the runway"),
	usRe(`\bvacate the runway when able`, "exit the runway when able"),
}

var reUSLevel = regexp.MustCompile(`\bflight level (\d{3})\b`)

// usStyle rewrites an ICAO message in American phraseology. Rewriting it twice
// changes nothing.
func usStyle(s string) string {
	// In the United States, flight levels start at 18,000 feet.
	s = reUSLevel.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.Atoi(m[len(m)-3:])
		if n >= 180 {
			return m
		}
		return strconv.Itoa(n*100) + " feet"
	})
	for _, r := range usRules {
		s = r.re.ReplaceAllString(s, r.to)
	}
	return strings.ReplaceAll(s, "exit exit", "exit")
}
