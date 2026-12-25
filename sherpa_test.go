package main

import (
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestStructSizes(t *testing.T) {
	for n, v := range map[string][2]uintptr{
		"recognizer": {unsafe.Sizeof(cRecognizerConfig{}), 640}, "model": {unsafe.Sizeof(cOfflineModel{}), 520},
		"lm": {unsafe.Offsetof(cRecognizerConfig{}.lm), 528}, "tts": {unsafe.Sizeof(cTTSConfig{}), 456},
		"ttsmodel": {unsafe.Sizeof(cTTSModel{}), 424}, "gen": {unsafe.Sizeof(cGenConfig{}), 104}, "result": {unsafe.Sizeof(cResult{}), 128},
	} {
		if v[0] != v[1] {
			t.Errorf("%s: %d au lieu de %d", n, v[0], v[1])
		}
	}
}

// Aller-retour voix : OGMA_MODELS doit contenir lib, tts, stt.
func TestVoiceLoop(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("OGMA_MODELS absent")
	}
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	s, err := newSynth(d+"/tts", 2)
	if err != nil {
		t.Fatal(err)
	}
	var rs []*Recognizer
	for _, n := range []string{"/stt", "/stt-small"} {
		r, err := newRecognizer(d+n, 2)
		if err != nil {
			t.Fatal(err)
		}
		rs = append(rs, r)
	}
	for i, l := range []string{
		"Batumi Tower, Colt one one, request taxi.", "Colt one one, taking off runway three one.",
		"Batumi Tower, Colt one one, ten miles north, inbound for touch and go.", "Colt one one, right downwind runway one three.",
		"Holding short runway three one, ready for departure, Colt one one.", "Colt one one, cleared to land runway one three.",
		"Colt one one, going around.", "Colt one one, initial runway one three.",
	} {
		t0 := time.Now()
		a, sr := s.Say(l, []int{10, 55, 120, 300, 700, 400, 3, 60}[i], 1)
		d1 := time.Since(t0)
		if len(a) == 0 {
			t.Fatal("aucun son")
		}
		fmt.Printf("%.1fs audio, voix %v | %s\n", float64(len(a))/float64(sr), d1.Round(time.Millisecond), l)
		for _, r := range rs {
			t0 = time.Now()
			x := r.Transcribe(a, sr)
			fmt.Printf("    %v  %s\n", time.Since(t0).Round(time.Millisecond), x)
		}
	}
}

// Mesure l'intention retrouvée après synthèse, bruit et reconnaissance.
func TestVoiceIntents(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("OGMA_MODELS absent")
	}
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	s, _ := newSynth(d+"/tts", 2)
	r, err := newRecognizer(d+os.Getenv("OGMA_STT"), 2)
	if err != nil {
		t.Fatal(err)
	}
	ok := 0
	for i, c := range phrases {
		a, sr := s.Say(spoken(c.text), (i*37)%900, 1.15)
		for j := range a {
			a[j] += float32(rand.NormFloat64() * 0.01)
		}
		x := r.Transcribe(a, sr)
		p := parse(x, "Colt 1-1", nil, batumi)
		if p.Intent == c.intent && p.Runway == c.rwy && p.Score >= 0.55 {
			ok++
		} else {
			fmt.Printf("RATE %-55q entendu %-60q -> %s %.2f %s\n", c.text, x, p.Intent, p.Score, p.Runway)
		}
	}
	fmt.Printf("BILAN %d / %d\n", ok, len(phrases))
}
