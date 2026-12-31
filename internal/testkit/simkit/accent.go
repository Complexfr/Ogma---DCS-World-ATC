package simkit

import (
	"strings"

	"ogma/internal/domain/nlu"
)

// Test bench with a French accent: French voices read the phrases with French
// sounds (r, silent h, th as z or s...). The transcripts are kept in a file so
// that understanding can be tuned without redoing everything.

// frSounds maps each English sound to the one a French speaker uses.
var frSounds = [2]map[string]string{
	{"AA": "ɔ", "AE": "a", "AH": "œ", "AO": "ɔ", "AW": "au", "AY": "aj", "EH": "ɛ", "ER": "œʁ", "EY": "ɛj", "IH": "i", "IY": "i", "OW": "o", "OY": "ɔj", "UH": "u", "UW": "u",
		"B": "b", "CH": "tʃ", "D": "d", "DH": "z", "F": "f", "G": "ɡ", "HH": "", "JH": "dʒ", "K": "k", "L": "l", "M": "m", "N": "n", "NG": "nɡ", "P": "p", "R": "ʁ", "S": "s", "SH": "ʃ", "T": "t", "TH": "s", "V": "v", "W": "w", "Y": "j", "Z": "z", "ZH": "ʒ"},
	{"AA": "a", "AE": "a", "AH": "ɔ", "AO": "o", "AW": "ao", "AY": "aj", "EH": "e", "ER": "ɛʁ", "EY": "e", "IH": "i", "IY": "i", "OW": "ɔ", "OY": "ɔj", "UH": "u", "UW": "u",
		"B": "b", "CH": "ʃ", "D": "d", "DH": "d", "F": "f", "G": "ɡ", "HH": "", "JH": "dʒ", "K": "k", "L": "l", "M": "m", "N": "n", "NG": "ŋ", "P": "p", "R": "w", "S": "s", "SH": "ʃ", "T": "t", "TH": "t", "V": "v", "W": "w", "Y": "j", "Z": "z", "ZH": "ʒ"},
}

func SayFrench(say func(cps, lens []int32, voice int, speed float32) ([]float32, int), text string, voice, level int, speed float32) ([]float32, int) {
	var b strings.Builder
	for _, w := range strings.Fields(strings.ToLower(text)) {
		stop := strings.HasSuffix(w, ",") || strings.HasSuffix(w, ".")
		w = strings.Trim(w, ",.?")
		p, ok := nlu.Cmu()[w]
		if !ok {
			p = nlu.GuessPron(strings.ReplaceAll(w, "'", ""))
		}
		for _, x := range strings.Fields(p) {
			x0 := strings.TrimRight(x, "012")
			if x == "AH0" {
				b.WriteString("ə")
			} else {
				b.WriteString(frSounds[level][x0])
			}
		}
		if stop {
			b.WriteString(",")
		}
		b.WriteString(" ")
	}
	var cp []int32
	for _, r := range strings.TrimRight(b.String(), " ,") + "." {
		cp = append(cp, int32(r))
	}
	return say(cp, []int32{int32(len(cp))}, voice, speed)
}
