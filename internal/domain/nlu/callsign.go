package nlu

import (
	"strings"
	"sync"

	"ogma/internal/config"
	"ogma/internal/domain/geo"
)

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
		if far > config.Hearing.FarField {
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
			g := nameGap(heard, n) + far/(config.Hearing.FieldWeight)*0.05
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

// notCall: words that open an instruction, never a call.
var notCall = map[string]bool{"contact": true, "contacting": true, "enter": true, "join": true, "report": true, "taxi": true, "push": true, "after": true, "when": true, "expect": true, "hold": true, "holding": true, "continue": true, "climb": true, "descend": true, "maintain": true, "turn": true, "squawk": true, "will": true, "switching": true, "transition": true, "pass": true, "say": true, "you": true, "cross": true, "crossing": true, "vacate": true, "number": true, "cleared": true}
