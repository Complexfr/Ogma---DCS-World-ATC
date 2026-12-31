package voice

import (
	"math/rand"
	"os"
	"strings"
	"testing"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Measures the effect of boosted words, including words added by mistake.
func TestExpect(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("models missing")
	}
	if err := LoadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	s, err := NewSynth(d+"/tts", 2)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRecognizer(d+os.Getenv("OGMA_STT"), 4)
	if err != nil {
		t.Fatal(err)
	}
	e := atc.New(geo.FieldNamed("Caucase", "Senaki"))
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
		// No place name or callsign at all: nothing must be added.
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
	try := []float64{0, atc.HotName}
	if os.Getenv("OGMA_RUNS") != "" {
		try = []float64{0, 1, 1.5, 2, 2.5}
	}
	for _, atc.HotName = range try {
		on := atc.HotName > 0
		atc.HotPhrase = atc.HotName * 2 / 3
		r.Expect(nil)
		if on {
			r.Expect(e.Words())
		}
		ok := 0
		for _, c := range clips {
			l := lines[c.i]
			x := r.Transcribe(c.pcm, c.rate)
			p := nlu.Parse(x, "Colt 1-1", nil, e.F)
			st := ""
			if p.Station != nil {
				st = p.Station.Name
			}
			if (l.intent == "" || p.Intent == l.intent) && st == l.station && p.Point == l.point && e.F.Runway(p.Runway) == l.rwy {
				ok++
			} else {
				t.Logf("boosted=%.1f %q heard %q -> %s %q %q %q", atc.HotName, l.text, x, p.Intent, st, p.Point, p.Runway)
			}
			if c.i >= 12 && strings.Contains(strings.ToLower(x), "colt") {
				t.Errorf("word added by mistake: %q", x)
			}
		}
		t.Logf("RESULT boosted=%.1f: %d of %d", atc.HotName, ok, len(clips))
	}
}
