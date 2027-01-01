package geo

import (
	"math"
	"strings"
	"testing"

	"ogma/internal/domain/station"
)

func square() *Sector {
	return &Sector{Map: "Caucase", Name: "Marville Control", Kind: station.Civil, Pts: [][2]float64{{42, 41}, {42, 42}, {43, 42}, {43, 41}}, Floor: 5000, Ceiling: 20000, Freqs: []float64{127.5}}
}

func TestSectorCheck(t *testing.T) {
	s := square()
	if err := s.Check(); err != nil || s.Name != "Marville" {
		t.Fatalf("%v, name %q: the word of the service is added by Ogma", err, s.Name)
	}
	for want, change := range map[string]func(*Sector){
		"nom court":    func(s *Sector) { s.Name = "A1" },
		"lettres":      func(s *Sector) { s.Name = "<b>Mar" },
		"Carte":        func(s *Sector) { s.Map = "Lune" },
		"trois points": func(s *Sector) { s.Pts = s.Pts[:2] },
		"trop de poi":  func(s *Sector) { s.Pts = make([][2]float64, 1000) },
		"Rayon":        func(s *Sector) { s.Pts = s.Pts[:1] },
		"pas sur la":   func(s *Sector) { s.Pts[1][0] = -40 },
		"pas sur":      func(s *Sector) { s.Pts[1][0] = math.NaN() },
		"Altitude":     func(s *Sector) { s.Floor = -1 },
		"plafond":      func(s *Sector) { s.Ceiling = 5000 },
		"Type":         func(s *Sector) { s.Kind = station.Tower },
		"Donne une fr": func(s *Sector) { s.Freqs = nil },
		"trop de fré":  func(s *Sector) { s.Freqs = []float64{127, 128, 129} },
		"impossible p": func(s *Sector) { s.Freqs[0] = 12 },
		"détresse":     func(s *Sector) { s.Freqs[0] = 121.5 },
	} {
		s := square()
		change(s)
		if err := s.Check(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q expected: %v", want, err)
		}
	}
	s = square()
	s.Kind = Prohibited
	if s.Check() != nil || s.Freqs != nil {
		t.Error("a prohibited area has no frequency:", s.Freqs)
	}
}

func TestSectorPlace(t *testing.T) {
	s := square()
	if !s.Holds(42.5, 41.5, 10000) || s.Holds(42.5, 41.5, 4000) || s.Holds(42.5, 41.5, 21000) || s.Holds(42.5, 42.1, 10000) || s.Holds(43.1, 41.5, 10000) {
		t.Error("outline or altitudes")
	}
	c := &Sector{Map: "Caucase", Name: "Rond", Kind: station.Info, Pts: [][2]float64{{42.5, 41.5}}, Radius: 10, Freqs: []float64{128}}
	if !c.Over(42.66, 41.5) || c.Over(42.67, 41.5) || !c.Over(42.5, 41.72) || c.Over(42.5, 41.73) { // 10 nm are 0.167° of latitude, 0.226° of longitude here
		t.Error("circle")
	}
	if !c.Holds(42.5, 41.5, 60000) {
		t.Error("no ceiling")
	}
	UseSectors([]*Sector{s, c})
	defer UseSectors(nil)
	if l := SectorsAt("Caucase", 42.5, 41.5, 10000); len(l) != 2 || l[0] != c {
		t.Error("the smallest first:", l)
	}
	country := CountryAt("Caucase", 42.5, 41.5)
	if c.Zone.Info != "Rond Information" || c.Zone.Civil != country.Civil || len(c.Zone.Freqs(station.Info)) != 1 || country.Drawn {
		t.Errorf("staff: %+v", c.Zone)
	}
	x := CopySectors()
	x[0].Pts[0][0], x[0].Freqs[0] = 0, 0
	if s.Pts[0][0] != 42 || s.Freqs[0] != 127.5 {
		t.Error("the copy changes the original")
	}
}
