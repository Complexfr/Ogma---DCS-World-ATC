package voice

import (
	"strings"
	"unicode"
)

// frenchText turns a text into phonemes, sentence by sentence.
type frenchText struct {
	out     [][]int32 // finished sentences
	cur     strings.Builder
	liaison string // sound that the last word adds before a vowel
}

// phonemizeFr returns one sequence of code points per sentence.
func phonemizeFr(text string) [][]int32 {
	var t frenchText
	w := ""
	for _, r := range text + " " {
		if unicode.IsLetter(r) || r == '\'' || r == '-' || r == '’' {
			w += string(r)
			continue
		}
		t.word(w)
		w = ""
		switch r {
		case '.', '!', '?', ';':
			t.flush(strings.ReplaceAll(string(r), ";", "."))
		case ',', ':':
			if t.cur.Len() > 0 {
				t.cur.WriteString(",")
				t.liaison = ""
			}
		}
	}
	t.flush(".")
	return t.out
}

// flush ends the sentence.
func (t *frenchText) flush(end string) {
	s := strings.Trim(t.cur.String(), " ,")
	t.cur.Reset()
	t.liaison = ""
	if s == "" {
		return
	}
	var cp []int32
	for _, r := range s + end {
		cp = append(cp, int32(r))
	}
	t.out = append(t.out, cp)
}

// word adds a word, which hyphens and apostrophes may cut into parts.
func (t *frenchText) word(w string) {
	w = strings.Trim(w, "'-’")
	if w == "" {
		return
	}
	name := unicode.IsUpper([]rune(w)[0]) && t.cur.Len() > 0 || strings.ContainsAny(w, "wk")
	w = strings.ToLower(w)
	if frPlain[w] {
		name = false
	}
	parts := wordParts(w)
	for i, x := range parts {
		apos := i > 0 && len([]rune(parts[i-1])) <= 2 && strings.Contains(w, parts[i-1]+"'")
		if t.cur.Len() > 0 && !apos {
			t.cur.WriteByte(' ')
		}
		if len([]rune(x)) == 1 && i < len(parts)-1 && strings.Contains(w, "'") {
			t.elided(x)
			continue
		}
		t.part(x, name, apos)
	}
}

// wordParts cuts a word at its hyphens and apostrophes, unless it is known whole.
func wordParts(w string) []string {
	if _, ok := frWords[w]; ok {
		return []string{w}
	}
	return strings.FieldsFunc(w, func(r rune) bool { return r == '-' || r == '\'' || r == '’' })
}

// elided adds the letter of l', d' or n'.
func (t *frenchText) elided(x string) {
	p := map[string]string{"c": "s", "j": "ʒ", "r": "ʁ"}[x]
	if p == "" {
		p = x
	}
	t.cur.WriteString(p)
	t.liaison = ""
}

// part adds one part of a word. apos: it follows an apostrophe.
func (t *frenchText) part(x string, name, apos bool) {
	if t.liaison != "" && !name && !apos && takesLiaison(x) {
		t.cur.WriteString(t.liaison)
	}
	p := frPhones(x, name)
	if !frWeak[x] {
		p = stressFr(p)
	}
	t.cur.WriteString(p)
	t.liaison = frLiaison[x]
}

// takesLiaison tells whether the word before is linked to this one.
func takesLiaison(x string) bool {
	switch x {
	case "onze", "huit", "et", "ouest":
		return false
	}
	return isIn("aeiouéèêàîïœh", []rune(x)[0])
}
