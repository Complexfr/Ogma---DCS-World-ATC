package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Banc d'essai avec accent français : des voix françaises lisent les phrases
// avec les sons du français (r, h muet, th en z ou s...). Les transcriptions
// sont gardées dans un fichier pour régler la compréhension sans tout refaire.

// frSounds rapproche chaque son anglais de celui qu'emploie un francophone.
var frSounds = [2]map[string]string{
	{"AA": "ɔ", "AE": "a", "AH": "œ", "AO": "ɔ", "AW": "au", "AY": "aj", "EH": "ɛ", "ER": "œʁ", "EY": "ɛj", "IH": "i", "IY": "i", "OW": "o", "OY": "ɔj", "UH": "u", "UW": "u",
		"B": "b", "CH": "tʃ", "D": "d", "DH": "z", "F": "f", "G": "ɡ", "HH": "", "JH": "dʒ", "K": "k", "L": "l", "M": "m", "N": "n", "NG": "nɡ", "P": "p", "R": "ʁ", "S": "s", "SH": "ʃ", "T": "t", "TH": "s", "V": "v", "W": "w", "Y": "j", "Z": "z", "ZH": "ʒ"},
	{"AA": "a", "AE": "a", "AH": "ɔ", "AO": "o", "AW": "ao", "AY": "aj", "EH": "e", "ER": "ɛʁ", "EY": "e", "IH": "i", "IY": "i", "OW": "ɔ", "OY": "ɔj", "UH": "u", "UW": "u",
		"B": "b", "CH": "ʃ", "D": "d", "DH": "d", "F": "f", "G": "ɡ", "HH": "", "JH": "dʒ", "K": "k", "L": "l", "M": "m", "N": "n", "NG": "ŋ", "P": "p", "R": "w", "S": "s", "SH": "ʃ", "T": "t", "TH": "t", "V": "v", "W": "w", "Y": "j", "Z": "z", "ZH": "ʒ"},
}

func (s *Synth) sayFrench(text string, voice, level int, speed float32) ([]float32, int) {
	var b strings.Builder
	for _, w := range strings.Fields(strings.ToLower(text)) {
		stop := strings.HasSuffix(w, ",") || strings.HasSuffix(w, ".")
		w = strings.Trim(w, ",.?")
		p, ok := cmu()[w]
		if !ok {
			p = guessPron(strings.ReplaceAll(w, "'", ""))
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
	return s.sayPhonemes(cp, []int32{int32(len(cp))}, voice, speed)
}

type spokenCase struct {
	Phase, Text, Intent, Rwy, Point string
	Dev                             bool
}

type heardCase struct {
	Case       int
	Voice, STT string
	Heard      string
}

func loadCases(t testing.TB) []spokenCase {
	b, err := os.ReadFile("testdata/phrases.txt")
	if err != nil {
		t.Fatal(err)
	}
	var l []spokenCase
	dev := false
	for _, x := range strings.Split(string(b), "\n") {
		x = strings.TrimSpace(x)
		if x == "" || x[0] == '#' {
			if strings.HasPrefix(x, "# REGLAGE") {
				dev = true
			} else if strings.HasPrefix(x, "# CONTROLE") {
				dev = false
			}
			continue
		}
		f := strings.Split(x, "|")
		for len(f) < 5 {
			f = append(f, "")
		}
		l = append(l, spokenCase{f[0], f[4], f[1], f[2], f[3], dev})
	}
	return l
}

func TestAccentTranscribe(t *testing.T) {
	d, out := os.Getenv("OGMA_MODELS"), os.Getenv("OGMA_BANC")
	if d == "" || out == "" {
		t.Skip("modèles absents")
	}
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	cases := loadCases(t)
	type clip struct {
		pcm  []float32
		rate int
		i    int
		v    string
	}
	var clips []clip
	rnd := rand.New(rand.NewSource(7))
	voices := []struct {
		dir, file  string
		sid, level int
	}{{"vits-piper-fr_FR-upmc-medium", "fr_FR-upmc-medium.onnx", 1, 0}, {"vits-piper-fr_FR-tom-medium", "fr_FR-tom-medium.onnx", 0, 0}, {"vits-piper-fr_FR-upmc-medium", "fr_FR-upmc-medium.onnx", 1, 1}, {"vits-piper-fr_FR-gilles-low", "fr_FR-gilles-low.onnx", 0, 0}}
	for _, v := range voices {
		s, err := newSynthFile(filepath.Join("/tmp/m", v.dir), v.file, 2)
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range cases {
			a, sr := s.sayFrench(c.Text, v.sid, v.level, 1.05)
			for j := range a {
				a[j] = a[j]*0.5 + float32(rnd.NormFloat64()*0.006)
			}
			clips = append(clips, clip{a, sr, i, v.file[6:9] + string(rune('0'+v.level))})
		}
	}
	e := newEngine(fieldNamed("Caucase", "Batumi"))
	e.Pilot("own", "Colt 1-1")
	var res []heardCase
	pad := func(a []float32, rate int, sec, gain float64) []float32 {
		n := int(sec * float64(rate))
		o := make([]float32, len(a)+2*n)
		for i := range o {
			o[i] = float32(rnd.NormFloat64() * 0.0005)
		}
		pk := 0.0
		for _, v := range a {
			pk = max(pk, float64(v), -float64(v))
		}
		k := 1.0
		if gain > 0 && pk > 0 {
			k = gain / pk
		}
		for i, v := range a {
			o[n+i] += v * float32(k)
		}
		return o
	}
	for _, m := range strings.Split(os.Getenv("OGMA_STTS"), ",") {
		for _, v := range strings.Split(os.Getenv("OGMA_VAR"), ",") {
			var dec string
			var sec, gain float64
			var hot int
			fmt.Sscanf(strings.ReplaceAll(v, ":", " "), "%s %f %f %d", &dec, &sec, &gain, &hot)
			benchDecoding = map[string]string{"b": "modified_beam_search", "g": "greedy_search"}[dec]
			benchBlank = float32(hot % 100)
			hot /= 100
			r, err := newRecognizer(m, 4)
			if err != nil {
				t.Fatal(m, err)
			}
			if hot > 0 {
				r.Expect(e.Words())
			}
			t0 := time.Now()
			empty := 0
			for _, c := range clips {
				x := r.Transcribe(pad(c.pcm, c.rate, sec, gain), c.rate)
				if x == "" {
					empty++
				}
				res = append(res, heardCase{c.i, c.v, filepath.Base(m) + " " + v, x})
			}
			t.Log(m, v, "vides", empty, "sur", len(clips), time.Since(t0))
			sh.destroyRec(r.h)
		}
	}
	b, _ := json.MarshalIndent(res, "", " ")
	os.WriteFile(out, b, 0o644)
}

// TestAccentScore compte les messages compris d'après les transcriptions.
func TestAccentScore(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("OGMA_BANC"))
	if err != nil {
		t.Skip("banc absent")
	}
	var res []heardCase
	json.Unmarshal(b, &res)
	cases := loadCases(t)
	f := fieldNamed("Caucase", "Batumi")
	type n struct{ ok, conf, wrong, wconf, miss, all int }
	sum := map[string]*n{}
	for _, h := range res {
		c := cases[h.Case]
		e := newEngine(f)
		p := e.Pilot("own", "Colt 1-1")
		p.Phase = c.Phase
		if c.Phase != phNew && c.Phase != phTaxi && c.Phase != phHold {
			p.Rwy = "13"
		}
		q := parse(h.Heard, "Colt 1-1", e.prior(p), f)
		k := h.STT + map[bool]string{true: " réglage", false: " contrôle"}[c.Dev]
		if sum[k] == nil {
			sum[k] = &n{}
		}
		s := sum[k]
		s.all++
		intent := q.Intent
		if q.Score < 0.55 {
			intent = ""
		}
		good := false
		for _, x := range strings.Split(c.Intent, "/") {
			good = good || intent == x
		}
		good = good && (c.Rwy == "" || f.Runway(q.Runway) == c.Rwy) && (c.Point == "" || q.Point == c.Point)
		switch {
		case good && q.Score < sureScore:
			s.conf++
		case good:
			s.ok++
		case intent == "":
			s.miss++
		case q.Score < sureScore:
			s.wconf++
		default:
			s.wrong++
		}
		if !good && (c.Dev || os.Getenv("OGMA_TOUT") != "") && (os.Getenv("OGMA_VOIR") == "" || strings.Contains(h.STT, os.Getenv("OGMA_VOIR"))) {
			t.Logf("%-5s %q entendu %q -> %s %.2f rwy=%s pt=%s [%s]", h.Voice, c.Text, h.Heard, q.Intent, q.Score, q.Runway, q.Point, q.Norm)
		}
	}
	for k, s := range sum {
		t.Logf("RESULTAT %-60s compris %d+%d/%d (%.0f %%), mal compris %d, question à côté %d, répéter %d", k, s.ok, s.conf, s.all, 100*float64(s.ok+s.conf)/float64(s.all), s.wrong, s.wconf, s.miss)
	}
}
