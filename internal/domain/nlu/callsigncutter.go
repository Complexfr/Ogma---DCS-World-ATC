package nlu

import (
	"slices"
	"strings"
)

// callsignCutter removes the pilot's callsign from the words heard.
type callsignCutter struct {
	t         []string // words heard
	o         []string // words kept
	name, num string   // letters and digits of the callsign
	done      bool     // the callsign and its number are already removed
}

// dropCallsign removes the pilot's callsign, even misheard, so that its digits and
// words are not taken for a request.
func dropCallsign(t []string, cs string) []string {
	c := callsignCutter{t: t}
	for _, r := range strings.ToLower(cs) {
		if r >= '0' && r <= '9' {
			c.num += string(r)
		} else if r >= 'a' && r <= 'z' {
			c.name += string(r)
		}
	}
	for i := 0; i < len(t); i++ {
		c.fixOne(i)
		n := 0
		if c.numberAt(i) {
			n = c.numbered(i)
		}
		if n == 0 {
			n = c.nameOnly(i)
		}
		if n > 0 {
			i += n - 1
			continue
		}
		c.o = append(c.o, t[i])
	}
	return c.o
}

func (c *callsignCutter) digit(i int) bool {
	return i < len(c.t) && number(c.t[i])
}

func number(w string) bool { return w[0] >= '0' && w[0] <= '9' }

// fixOne reads "Colt won one" as "Colt 1 one".
func (c *callsignCutter) fixOne(i int) {
	if c.num == "" || c.done || i >= 4 {
		return
	}
	switch c.t[i] {
	case "won", "want", "wind":
		if c.digit(i+1) || i > 0 && soundsLike(c.t[i-1], c.name) {
			c.t[i] = "1"
		}
	}
}

// group reads at most as many digits as the callsign has; the surplus stays.
func (c *callsignCutter) group(i int) (got string, end int, rest string) {
	for c.digit(i) && len(got) < len(c.num) {
		w := c.t[i]
		if got != "" && strings.HasPrefix(c.num, got) && !strings.HasPrefix(c.num, got+w) && !strings.HasPrefix(got+w, c.num) {
			break // "Colt one, five miles"
		}
		got += w
		i++
	}
	if len(got) > len(c.num) && strings.HasPrefix(got, c.num) {
		got, rest = c.num, got[len(c.num):]
	}
	return got, i, rest
}

// numberAt tells whether the number of the callsign may start at word i.
func (c *callsignCutter) numberAt(i int) bool {
	return c.num != "" && c.digit(i) && (i == 0 || c.t[i-1] != "runway")
}

// numbered removes the callsign whose number starts at word i, with the name kept just
// before it. It returns how many words the number takes, 0 if it is not the callsign.
func (c *callsignCutter) numbered(i int) int {
	got, end, rest := c.group(i)
	sound, cut := c.nameKept()
	start, same := c.atStart() && !c.namedLater(end), got == c.num
	if rest == "" && c.unit(end) {
		if !sound || !same || end-i < 2 {
			return 0 // a measure
		}
	} else if !(sound && c.near(got) || start && same) {
		return 0
	}
	if !sound || start {
		cut = 0
	}
	c.o, c.done = c.o[:cut], true
	if rest != "" {
		c.o = append(c.o, rest)
	}
	return end - i
}

// unit tells whether word i is a unit: the number before it is a measure.
func (c *callsignCutter) unit(i int) bool {
	return i < len(c.t) && (c.t[i] == "miles" || c.t[i] == "feet" || c.t[i] == "km")
}

// nameKept tells whether the last words kept sound like the name, and where they start.
func (c *callsignCutter) nameKept() (sound bool, cut int) {
	cut = len(c.o)
	for k := 1; k <= 2 && k <= len(c.o); k++ {
		if k == 2 && (c.o[len(c.o)-1] == c.name || number(c.o[len(c.o)-2])) {
			break // "squawk 0 0 6 1, Colt": the digit before the name is not part of it
		}
		if soundsLike(strings.Join(c.o[len(c.o)-k:], ""), c.name) {
			sound, cut = true, len(c.o)-k
		}
	}
	return
}

// atStart: at the start, everything before the number is the callsign.
func (c *callsignCutter) atStart() bool {
	if c.done || len(c.o) > 2 {
		return false
	}
	for _, w := range c.o {
		if vocabSet[w] || number(w) {
			return false // "1 0 1 1, Colt 1-1": a pressure
		}
	}
	return true
}

// namedLater: the number goes on and the name comes later, "1 1 8 decimal 5, Colt 1-1": these
// first digits are not the callsign.
func (c *callsignCutter) namedLater(end int) bool {
	return c.name != "" && c.digit(end) && slices.Contains(c.t[end:], c.name)
}

// near tells whether the digits read may be the callsign's number, cut short or misheard.
func (c *callsignCutter) near(got string) bool {
	return got == c.num || got != "" && strings.HasPrefix(c.num, got) || len(got) == len(c.num) && got[len(got)-1] == c.num[len(c.num)-1]
}

// nameOnly counts the words, from word i, that say the name without its number.
func (c *callsignCutter) nameOnly(i int) int {
	w := c.t[i]
	if n := nameAt(c.t[i:], c.name); n > 1 || n == 1 && c.num == "" && w != c.name {
		return n
	}
	if w != c.name || len(c.name) <= 2 {
		return 0
	}
	if c.num == "" || !c.digit(i+1) && (i+1 >= len(c.t) || c.t[i+1] != "won" && c.t[i+1] != "want") {
		return 1
	}
	return 0
}
