package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

var digitWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "niner"}
var teens = []string{"ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"}
var tens = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}
var alphabet = strings.Fields("alfa bravo charlie delta echo foxtrot golf hotel india juliett kilo lima mike november oscar papa quebec romeo sierra tango uniform victor whiskey x-ray yankee zulu")

func spellDigits(s string) string {
	var o []string
	for _, r := range s {
		if r >= '0' && r <= '9' {
			o = append(o, digitWords[r-'0'])
		} else if r == '.' {
			if usPoint.Load() {
				o = append(o, "point")
			} else {
				o = append(o, "decimal")
			}
		}
	}
	return strings.Join(o, " ")
}

func small(n int) string {
	switch {
	case n < 10:
		return strings.Replace(digitWords[n], "niner", "nine", 1)
	case n < 20:
		return teens[n-10]
	case n < 100:
		if n%10 == 0 {
			return tens[n/10]
		}
		return tens[n/10] + " " + small(n%10)
	}
	return spellDigits(fmt.Sprint(n))
}

func altWords(n int) string {
	var o []string
	if n >= 1000 {
		o = append(o, spellDigits(fmt.Sprint(n/1000)), "thousand")
	}
	if h := n % 1000 / 100; h > 0 {
		o = append(o, digitWords[h], "hundred")
	}
	if len(o) == 0 {
		return small(n)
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
	reSide     = regexp.MustCompile(`\b\d\d[LRC]\b`)
	reTypeNo   = regexp.MustCompile(`\b([A-Z]{1,2})-(\d+)\b`)
)

// spoken turns the displayed text into text to be pronounced.
func spoken(s string) string {
	letters := func(m string) string {
		var o []string
		for _, r := range m {
			if r >= 'A' && r <= 'Z' {
				o = append(o, alphabet[r-'A'])
			}
		}
		return strings.Join(o, " ")
	}
	s = reSide.ReplaceAllStringFunc(s, func(m string) string {
		return m[:2] + map[byte]string{'L': " left", 'R': " right", 'C': " center"}[m[2]]
	})
	s = localSpoken.Replace(s)
	s = strings.ReplaceAll(s, "QNH", "Q N H")
	s = strings.ReplaceAll(s, "QFE", "Q F E")
	s = reInHg.ReplaceAllString(s, "$1 $2$3") // « altimeter two niner niner two »
	s = strings.ReplaceAll(s, "BRAA", "bra")
	s = strings.ReplaceAll(s, "BRC", "B R C")
	s = strings.ReplaceAll(s, "CV-1", "C V one")
	s = reThousand.ReplaceAllStringFunc(s, func(m string) string {
		n := 0
		fmt.Sscan(m, &n)
		return small(n) + " thousand"
	})
	s = strings.ReplaceAll(s, "VFR", "V F R")
	s = strings.ReplaceAll(s, "MiG", "mig")
	s = reTypeNo.ReplaceAllStringFunc(s, func(m string) string {
		p := reTypeNo.FindStringSubmatch(m)
		n := 0
		fmt.Sscan(p[2], &n)
		return strings.Join(strings.Split(p[1], ""), " ") + " " + small(n)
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
		return small(n) + m[strings.IndexByte(m, ' '):]
	})
	s = reNumber.ReplaceAllStringFunc(s, func(m string) string { return " " + spellDigits(m) + " " })
	s = strings.ReplaceAll(s, " - ", " ")
	return strings.Join(strings.Fields(strings.ReplaceAll(s, " ,", ",")), " ")
}

func round(v, step float64) int { return int(math.Round(v/step) * step) }

func hdgText(h float64) string {
	n := round(norm360(h), 5) % 360
	if n == 0 {
		n = 360
	}
	return fmt.Sprintf("%03d", n)
}

func clock(brg, trk float64) string {
	n := int(math.Round(norm360(brg-trk)/30)) % 12
	if n == 0 {
		n = 12
	}
	return fmt.Sprintf("%d o'clock", n)
}

func miles(m float64) string {
	n := int(math.Round(m / nm))
	if n <= 1 {
		return "1 mile"
	}
	return fmt.Sprintf("%d miles", n)
}

func cardinal(h float64) string {
	return []string{"north", "north east", "east", "south east", "south", "south west", "west", "north west"}[int(math.Round(norm360(h)/45))%8]
}

func regexpMust(s string) *regexp.Regexp { return regexp.MustCompile(s) }
