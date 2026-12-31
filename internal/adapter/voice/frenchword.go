package voice

import (
	"strings"
	"unicode"
)

// frenchWord turns one word into phonemes, from left to right.
type frenchWord struct {
	r    []rune // letters that are pronounced
	name bool   // proper noun, whose ending is pronounced
	i    int    // next letter
	b    strings.Builder
}

// frPhones returns the phonemes of a word. name: proper noun, whose ending is pronounced.
func frPhones(w string, name bool) string {
	if p, ok := frWords[w]; ok {
		return p
	}
	f := frenchWord{r: []rune(w), name: name}
	if !name {
		f.r = dropSilent(w)
	}
	for f.i < len(f.r) {
		if f.lastE() || f.rule() || f.middleE() {
			continue
		}
		if unicode.IsLetter(f.r[f.i]) {
			f.b.WriteRune(f.r[f.i])
		}
		f.i++
	}
	return f.b.String()
}

// dropSilent removes the silent final letters.
func dropSilent(w string) []rune {
	r := []rune(w)
	if n := len(r); n > 3 && strings.HasSuffix(w, "ent") && !strings.HasSuffix(w, "ment") && frVerbs[w] {
		r = r[:n-3]
		r = append(r, 'e')
	}
	if n := len(r); n > 2 && r[n-1] == 's' {
		r = r[:n-1]
	}
	if n := len(r); n > 2 && isIn("tdpsx", r[n-1]) && !strings.HasSuffix(string(r), "et") && !strings.HasSuffix(string(r), "ct") {
		r = r[:n-1]
	}
	return r
}

// lastE reads a final e: silent, or schwa.
func (f *frenchWord) lastE() bool {
	if f.r[f.i] != 'e' || f.i != len(f.r)-1 {
		return false
	}
	if f.name && len(f.r) < 4 {
		f.b.WriteString("e")
	} else if f.i > 1 && f.b.Len() > 0 && !hasVowel(f.r[:f.i]) {
		f.b.WriteString("ə")
	}
	f.i++
	return true
}

// Final letters pronounced in a proper noun.
var frNameEnds = map[string]string{"er": "ɛʁ", "et": "ɛt", "ez": "ɛz"}

// rule applies the first spelling rule that fits.
func (f *frenchWord) rule() bool {
	rest := string(f.r[f.i:])
	for _, k := range frRules {
		if !strings.HasPrefix(rest, k.in) {
			continue
		}
		out := k.out
		if end := frNameEnds[k.in]; f.name && end != "" {
			out = end
		} else if !f.fits(k) {
			continue
		}
		f.b.WriteString(out)
		f.i += len([]rune(k.in))
		return true
	}
	return false
}

// frNext gives the letters that a rule accepts after it.
var frNext = map[string]string{"P": "pb", "V": frVowels, "F": frFront, "A": "aoâôu"}

// fits tells whether the letters around allow the rule.
func (f *frenchWord) fits(k frRule) bool {
	if k.prevV && (f.i == 0 || !isIn(frVowels, f.r[f.i-1])) {
		return false
	}
	var x rune // letter after, 0 at the end
	if n := f.i + len([]rune(k.in)); n < len(f.r) {
		x = f.r[n]
	}
	switch k.next {
	case "":
		return true
	case "$":
		return x == 0
	case "C":
		return x == 0 || !isIn(frVowels, x) && x != 'h' && x != rune(k.in[len(k.in)-1])
	}
	return isIn(frNext[k.next], x)
}

// middleE reads an e that no rule covers. Before two consonants or a final consonant:
// open; otherwise schwa.
func (f *frenchWord) middleE() bool {
	r, i := f.r, f.i
	if r[i] != 'e' {
		return false
	}
	c := 0
	for j := i + 1; j < len(r) && !isIn(frVowels, r[j]); j++ {
		c++
	}
	tail := i+1+c == len(r)
	pair := c == 2 && isIn("rl", r[min(i+2, len(r)-1)]) && r[i+1] != r[min(i+2, len(r)-1)]
	switch {
	case f.name && !tail && c == 1:
		f.b.WriteString("e")
	case tail || c >= 2 && !pair:
		f.b.WriteString("ɛ")
	default:
		f.b.WriteString("ə")
	}
	f.i++
	return true
}
