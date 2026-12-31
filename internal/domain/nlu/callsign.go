package nlu

import (
	"strings"
	"sync"

	"ogma/internal/domain/geo"
)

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
