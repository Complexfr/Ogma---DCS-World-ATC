package main

import (
	"math/rand"
	"os"
	"strings"
	"testing"
)

// Mesure l'effet des mots favorisés, y compris les mots ajoutés à tort.
func TestExpect(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("modèles absents")
	}
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	s, err := newSynth(d+"/tts", 2)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newRecognizer(d+os.Getenv("OGMA_STT"), 4)
	if err != nil {
		t.Fatal(err)
	}
	e := newEngine(fieldNamed("Caucase", "Senaki"))
	e.Pilot("own", "Colt 1-1")
	lines := []struct{ text, intent, station, point, rwy string }{
		{"Senaki Tower, Colt one one, request taxi.", "taxi", "Senaki", "", ""},
		{"Kobuleti Tower, Colt one one, ten miles south, inbound for landing.", "", "Kobuleti", "", ""},
		{"Kutaisi Tower, Colt one one, five miles initial.", "initial", "Kutaisi", "", ""},
		{"Colt one one, over point Nosiri, two thousand feet.", "position", "", "nosiri", ""},
		{"Colt one one, point Ketilari.", "position", "", "ketilari", ""},
		{"Colt one one, River West.", "position", "", "river west", ""},
		{"Colt one one, gear down.", "ack", "", "", ""},
		{"Senaki Tower, Colt one one, request overhead break.", "overhead", "Senaki", "", ""},
		{"Colt one one, established on final runway zero nine.", "final", "", "", "09"},
		{"Colt one one, going around.", "goaround", "", "", ""},
		{"Colt one one, runway vacated.", "vacated", "", "", ""},
		{"Colt one one, holding short runway two seven, ready for departure.", "ready", "", "", "27"},
		// Sans aucun nom de lieu ni indicatif : rien ne doit être ajouté.
		{"say wind please", "wind", "", "", ""},
		{"we are heading out to the mission area", "leave", "", "", ""},
		{"any traffic around the field", "trafficq", "", "", ""},
		{"what is the altimeter setting", "altimeter", "", "", ""},
		{"traffic in sight", "sight", "", "", ""},
		{"unable, we need more time", "", "", "", ""},
	}
	type clip struct {
		pcm  []float32
		rate int
		i    int
	}
	rnd := rand.New(rand.NewSource(1))
	var clips []clip
	for i, l := range lines {
		for k := 0; k < 4; k++ {
			a, sr := s.Say(l.text, (i*71+k*233)%900, 1.2)
			for j := range a {
				a[j] = a[j]*0.4 + float32(rnd.NormFloat64()*0.012)
			}
			clips = append(clips, clip{a, sr, i})
		}
	}
	try := []float64{0, hotName}
	if os.Getenv("OGMA_ESSAIS") != "" {
		try = []float64{0, 1, 1.5, 2, 2.5}
	}
	for _, hotName = range try {
		on := hotName > 0
		hotPhrase = hotName * 2 / 3
		r.Expect(nil)
		if on {
			r.Expect(e.Words())
		}
		ok := 0
		for _, c := range clips {
			l := lines[c.i]
			x := r.Transcribe(c.pcm, c.rate)
			p := parse(x, "Colt 1-1", nil, e.F)
			st := ""
			if p.Station != nil {
				st = p.Station.Name
			}
			if (l.intent == "" || p.Intent == l.intent) && st == l.station && p.Point == l.point && e.F.Runway(p.Runway) == l.rwy {
				ok++
			} else {
				t.Logf("favorisés=%.1f %q entendu %q -> %s %q %q %q", hotName, l.text, x, p.Intent, st, p.Point, p.Runway)
			}
			if c.i >= 12 && strings.Contains(strings.ToLower(x), "colt") {
				t.Errorf("mot ajouté à tort : %q", x)
			}
		}
		t.Logf("RESULTAT favorisés=%.1f : %d sur %d", hotName, ok, len(clips))
	}
}
