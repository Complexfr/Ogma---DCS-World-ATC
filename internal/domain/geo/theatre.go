package geo

import (
	"fmt"
	"math"
	"strings"

	"ogma/assets"
	"ogma/internal/config"
)

// Some DCS maps overlap: Ramat David is on both Syria and Sinai, with different
// frequencies. The position is therefore not enough to know which map we are
// flying on. DCS names it in the loaded mission; failing that, the frequency
// called decides.

// Land is a map of DCS. The names of the fields are those of assets/config/theatres.ini.
type Land struct {
	Name      string `ini:"-"`
	Dcs       string // its name in DCS (mission.theatre)
	Old       bool   // Second World War: no en-route control, no transponder
	First     bool   // with equal positions and no other clue, this map comes first
	Parking   bool   // the numbers of the parking spots are known
	Day       string // first day of a campaign
	Blue, Red []string
	Traffic   string
}

// Lands are the maps, in the order of the file, and Zones their countries.
var Lands, Zones = func() ([]*Land, []*Zone) {
	l, z, err := readLands(assets.Theatres)
	if err != nil {
		panic("assets/config/theatres.ini: " + err.Error())
	}
	for _, z := range z {
		if !z.Old {
			z.FreqC = []float64{pickFreq(z.Map, 125.05), pickFreq(z.Map, 275.05)}
			z.FreqM = []float64{pickFreq(z.Map, 139.05), pickFreq(z.Map, 341.05)}
			if z.Info == "" {
				z.Info = CallWord(z.Civil) + " Information"
			}
		}
	}
	return l, z
}()

func readLands(text string) (l []*Land, zones []*Zone, err error) {
	sections, err := config.Sections(text)
	if err != nil {
		return nil, nil, err
	}
	all := Land{Parking: true}
	for _, s := range sections {
		m, country, isZone := strings.Cut(s.Name, ": ")
		switch {
		case s.Name == "all":
			err = config.Fill(s, &all)
		case !isZone:
			x := all
			x.Name = s.Name
			l = append(l, &x)
			err = config.Fill(s, &x)
		case len(l) == 0 || l[len(l)-1].Name != m:
			err = fmt.Errorf("[%s] should follow [%s]", s.Name, m)
		default:
			z := &Zone{Map: m, Name: country, Old: l[len(l)-1].Old, Military: country + " Military", VfrMax: 20000, VfrCodes: []string{"7000"}}
			zones = append(zones, z)
			err = config.Fill(s, z)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return l, zones, nil
}

// LandOf returns a map by its name in Ogma. An unknown one has the usual values.
func LandOf(name string) *Land {
	for _, l := range Lands {
		if l.Name == name {
			return l
		}
	}
	return &Land{Name: name}
}

// MapOf translates the name that DCS gives to a map: "" if it is not known.
func MapOf(dcs string) string {
	for _, l := range Lands {
		if l.Dcs == dcs {
			return l.Name
		}
	}
	return ""
}

// Theatre is the current map. Sure: DCS gave it; otherwise it is inferred.
type Theatre struct {
	Map  string
	Sure bool
}

// NearestMap finds the nearest airfield on map t. Without it, or if it is far from
// there, all maps count, and stay wins ties.
func NearestMap(lat, lon float64, t, stay string) (*Airfield, float64) {
	if t != "" {
		if f, d := nearestOn(t, lat, lon); d < config.Maps.Edge {
			return f, d
		}
	}
	best, bd := nearestOn("", lat, lon)
	if best == nil {
		return Batumi, bd
	}
	if best.Map == stay {
		return best, bd
	}
	if f, d := nearestOn(stay, lat, lon); stay != "" && f != nil && d < bd+config.Maps.SameSpot {
		return f, d
	}
	for _, l := range Lands {
		if f, d := nearestOn(l.Name, lat, lon); l.First && !LandOf(best.Map).First && f != nil && d < bd+config.Maps.SameSpot {
			return f, d
		}
	}
	return best, bd
}

// nearestOn finds the nearest airfield of a map, or of all of them, and its distance.
func nearestOn(m string, lat, lon float64) (*Airfield, float64) {
	var best *Airfield
	bd := math.Inf(1)
	for _, f := range Fields {
		if m != "" && f.Map != m || math.Abs(lat-f.Lat) > 4 {
			continue
		}
		if d := f.Local(lat, lon).Sub(f.Center()).Len(); d < bd {
			best, bd = f, d
		}
	}
	return best, bd
}
