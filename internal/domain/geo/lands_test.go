package geo

import (
	"regexp"
	"strings"
	"testing"

	"ogma/assets"
)

// A misspelled airfield would silently fall in the last country of its map.
func TestZoneFields(t *testing.T) {
	for _, z := range Zones {
		for _, name := range z.Fields {
			if f := FieldNamed(z.Map, name); f == nil || ZoneOf[f] != z {
				t.Errorf("[%s: %s] %s is not an airfield of this country", z.Map, z.Name, name)
			}
		}
		if z.Old != (z.Civil == "") || !regexp.MustCompile(`^[0-7]{4}(-[0-7]{4})?$`).MatchString(z.VfrCode(0)) {
			t.Errorf("[%s: %s] %+v", z.Map, z.Name, z)
		}
	}
	for _, f := range Fields {
		if LandOf(f.Map).Dcs == "" || ZoneOf[f] == nil {
			t.Errorf("%s: no country", f.Name)
		}
	}
}

// What an airfield publishes comes before the values of its country.
func TestOwnValues(t *testing.T) {
	f := FieldNamed("Caucase", "Tbilisi")
	if z := ZoneOf[f]; z.Name != "Georgia" || z.TransitionAltitude != 7000 || f.Transition != [2]int{11000, 130} {
		t.Errorf("%s %d %v", z.Name, z.TransitionAltitude, f.Transition)
	}
	for _, c := range [][3]string{{"Tbilisi", "13R", "110.3"}, {"Vaziani", "31", "108.75"}, {"Batumi", "13", "110.3"}, {"Batumi", "31", ""}} {
		if s := FieldNamed("Caucase", c[0]).ILS(c[1]); s != c[2] {
			t.Errorf("ILS of %s %s: %q", c[0], c[1], s)
		}
	}
	if l := LandOf("Normandie"); !l.Old || !l.First || l.Day != "1944-06-10" {
		t.Errorf("%+v", l)
	}
	if MapOf("SinaiMap") != "Sinaï" || MapOf("Moon") != "" {
		t.Error("names of DCS")
	}
}

func TestReadLandsRefuses(t *testing.T) {
	for _, text := range []string{
		"[Nevada: Nevada]\ncivil = X\n",
		"[Nevada]\ndcs = Nevada\n\n[Kola: Norway]\ncivil = X\n",
		strings.Replace(assets.Theatres, "vfr_max = 17500 ft", "vfr_max = 17500", 1),
		strings.Replace(assets.Theatres, "old = yes", "old = true", 1),
		strings.Replace(assets.Theatres, "oat = yes", "oats = yes", 1),
	} {
		if _, _, err := readLands(text); err == nil {
			t.Errorf("should be refused: %.60s", text)
		}
	}
}

func TestVfrCode(t *testing.T) {
	for _, c := range []struct {
		land, field, want string
		alt               float64
	}{{"Nevada", "Nellis", "^1200$", 0}, {"Caucase", "Batumi", "^00[67][0-7]$", 0}, {"Caucase", "Sochi", "^7000$", 9000}, {"Allemagne", "Bitburg", "^0021$", 4999}, {"Allemagne", "Bitburg", "^0022$", 5000}} {
		f := FieldNamed(c.land, c.field)
		if f == nil {
			t.Fatal(c.field)
		}
		for range 50 {
			if s := ZoneOf[f].VfrCode(c.alt); !regexp.MustCompile(c.want).MatchString(s) {
				t.Errorf("%s at %.0f: %s", c.field, c.alt, s)
			}
		}
	}
}
