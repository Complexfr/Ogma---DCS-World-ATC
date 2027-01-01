package nlu

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"strings"
	"sync"

	"ogma/assets"
)

// English text to IPA phonemes, from the CMU dictionary (BSD licence). Avoids
// eSpeak NG (GPL), which the application could not redistribute freely.

var Cmu = sync.OnceValue(func() map[string]string {
	m := make(map[string]string, 140000)
	z, err := gzip.NewReader(bytes.NewReader(assets.CMUDict))
	if err != nil {
		panic(err)
	}
	sc := bufio.NewScanner(z)
	for sc.Scan() {
		w, p, ok := strings.Cut(sc.Text(), " ")
		if !ok || strings.HasSuffix(w, ")") {
			continue
		}
		if i := strings.IndexByte(p, '#'); i >= 0 {
			p = p[:i]
		}
		m[w] = strings.TrimSpace(p)
	}
	for _, l := range []map[string]string{extraWords, placeNames} {
		for w, p := range l {
			m[w] = p
		}
	}
	return m
})

// placeNames gives the pronunciation of the airfields and points of the Caucasus.
var placeNames = map[string]string{
	"batumi": "B AH0 T UW1 M IY0",
	"anapa":  "AA0 N AA1 P AH0", "beslan": "B EH0 S L AA1 N", "gelendzhik": "G EH2 L EH0 N JH IH1 K", "gudauta": "G UW0 D AW1 T AH0", "kobuleti": "K OW2 B UW0 L EH1 T IY0",
	"krasnodar": "K R AA2 S N AH0 D AA1 R", "pashkovsky": "P AA0 SH K OW1 F S K IY0", "krymsk": "K R IH1 M S K", "kutaisi": "K UW0 T AY1 IY0 S IY0", "maykop": "M AY0 K OW1 P",
	"mineralnye": "M IH2 N EH0 R AA1 L N IY0 EH0", "vody": "V OW1 D IY0", "mozdok": "M AA1 Z D AA0 K", "nalchik": "N AA1 L CH IH0 K", "novorossiysk": "N OW2 V OW0 R AH0 S IY1 S K",
	"senaki": "S EH0 N AA1 K IY0", "sochi": "S OW1 CH IY0", "soganlug": "S OW2 G AA0 N L UW1 G", "sukhumi": "S UW0 K UW1 M IY0", "tbilisi": "T AH0 B IH0 L IY1 S IY0", "vaziani": "V AA2 Z IY0 AA1 N IY0",
	"abinsk": "AH0 B IH1 N S K", "belorechensk": "B EH2 L OW0 R EH1 CH EH0 N S K", "bykogorka": "B IH2 K OW0 G AO1 R K AH0", "zeni": "Z EH1 N IY0", "nosiri": "N OW0 S IY1 R IY0", "ketilari": "K EH2 T IY0 L AA1 R IY0",
}

var extraWords = map[string]string{

	"niner": "N AY1 N ER0", "takeoff": "T EY1 K AO2 F", "touchdown": "T AH1 CH D AW2 N",
	"wilco": "W IH1 L K OW0", "backtrack": "B AE1 K T R AE2 K", "go-around": "G OW1 ER0 AW2 N D",
	"mig": "M IH1 G", "sukhoi": "S UW0 K OY1", "mirage": "M ER0 AA1 ZH", "alfa": "AE1 L F AH0",
	"growler": "G R AW1 L ER0", "starfighter": "S T AA1 R F AY2 T ER0", "viggen": "V IH1 G AH0 N", "spitfire": "S P IH1 T F AY2 ER0",
	"focke": "F AO1 K AH0", "tucano": "T UW0 K AA1 N OW0", "pucara": "P UW2 K AH0 R AA1", "lavochkin": "L AH0 V AO1 CH K IH0 N",
	"juliett": "JH UW2 L IY0 EH1 T", "airspeed": "EH1 R S P IY2 D",
	"downwind": "D AW1 N W IH2 N D", "crosswind": "K R AO1 S W IH2 N D", "wind": "W IH1 N D",
	"unrestricted": "AH2 N R IY0 S T R IH1 K T IH0 D", "deconflict": "D IY2 K AH0 N F L IH1 K T",
}

var ipa = map[string]string{
	"AA": "ɑː", "AE": "æ", "AH": "ʌ", "AO": "ɔː", "AW": "aʊ", "AY": "aɪ", "EH": "ɛ", "ER": "ɜː", "EY": "eɪ",
	"IH": "ɪ", "IY": "iː", "OW": "oʊ", "OY": "ɔɪ", "UH": "ʊ", "UW": "uː", "B": "b", "CH": "tʃ", "D": "d", "DH": "ð",
	"F": "f", "G": "ɡ", "HH": "h", "JH": "dʒ", "K": "k", "L": "l", "M": "m", "N": "n", "NG": "ŋ", "P": "p", "R": "ɹ",
	"S": "s", "SH": "ʃ", "T": "t", "TH": "θ", "V": "v", "W": "w", "Y": "j", "Z": "z", "ZH": "ʒ",
}

var weak = map[string]bool{"the": true, "to": true, "of": true, "for": true, "at": true, "and": true, "a": true, "on": true, "is": true, "in": true, "or": true, "your": true, "you": true}

func arpaToIPA(p string, unstressed bool) string {
	var b strings.Builder
	ph := strings.Fields(p)
	for i, x := range ph {
		st := byte(0)
		if c := x[len(x)-1]; c >= '0' && c <= '2' {
			st, x = c, x[:len(x)-1]
		}
		if st != 0 && unstressed {
			st = '0'
		}
		switch {
		case st == '1':
			b.WriteString("ˈ")
		case st == '2':
			b.WriteString("ˌ")
		}
		switch {
		case st == '0' && x == "AH":
			b.WriteString("ə")
		case st == '0' && x == "ER":
			b.WriteString("ɚ")
		case st == '0' && x == "IY":
			b.WriteString("i")
		case x == "T" && i > 0 && i+1 < len(ph) && isVowel(ph[i-1]) && strings.HasSuffix(ph[i+1], "0"):
			b.WriteString("ɾ")
		default:
			b.WriteString(ipa[x])
		}
	}
	return b.String()
}

func isVowel(x string) bool { return x[len(x)-1] >= '0' && x[len(x)-1] <= '2' }

// letterSounds is the fallback for a callsign missing from the dictionary.
var letterSounds = map[string]string{
	"ch": "CH", "sh": "SH", "th": "TH", "ph": "F", "ck": "K", "ee": "IY1", "oo": "UW1", "ou": "UW1", "ai": "EY1", "ay": "EY1", "au": "AO1", "qu": "K W",
	"a": "AE1", "b": "B", "c": "K", "d": "D", "e": "EH1", "f": "F", "g": "G", "h": "HH", "i": "IH1", "j": "JH", "k": "K", "l": "L", "m": "M",
	"n": "N", "o": "OW1", "p": "P", "q": "K", "r": "R", "s": "S", "t": "T", "u": "UW1", "v": "V", "w": "W", "x": "K S", "y": "IY0", "z": "Z",
}

func GuessPron(w string) string {
	var out []string
	stressed := false
	for i := 0; i < len(w); {
		n := 2
		p, ok := "", false
		if i+1 < len(w) {
			p, ok = letterSounds[w[i:i+2]]
		}
		if !ok {
			n = 1
			p = letterSounds[w[i:i+1]]
		}
		i += n
		if p == "" {
			continue
		}
		if strings.HasSuffix(p, "1") {
			if stressed {
				p = p[:len(p)-1] + "0"
			}
			stressed = true
		}
		out = append(out, p)
	}
	return strings.Join(out, " ")
}

// Phonemize returns one sequence of code points per sentence.
func Phonemize(text string) [][]int32 {
	var out [][]int32
	var cur strings.Builder
	flush := func(end string) {
		s := strings.TrimSpace(cur.String())
		cur.Reset()
		if s == "" {
			return
		}
		var cp []int32
		for _, r := range s + end {
			cp = append(cp, int32(r))
		}
		out = append(out, cp)
	}
	word := func(w string) {
		w = strings.Trim(w, "'-")
		if w == "" {
			return
		}
		if cur.Len() > 0 {
			cur.WriteByte(' ')
		}
		parts := []string{w}
		if _, ok := Cmu()[w]; !ok {
			parts = strings.Split(w, "-")
		}
		for i, x := range parts {
			p, ok := Cmu()[x]
			if !ok {
				p = GuessPron(strings.ReplaceAll(x, "'", ""))
			}
			if i > 0 {
				cur.WriteByte(' ')
			}
			cur.WriteString(arpaToIPA(p, weak[x]))
		}
	}
	w := ""
	for _, r := range strings.ToLower(text) + " " {
		switch {
		case r >= 'a' && r <= 'z', r == '\'', r == '-':
			w += string(r)
			continue
		}
		word(w)
		w = ""
		switch r {
		case '.', '!', '?', ';':
			e := string(r)
			if r == ';' {
				e = "."
			}
			flush(e)
		case ',', ':':
			if cur.Len() > 0 {
				cur.WriteString(",")
			}
		}
	}
	flush(".")
	return out
}
