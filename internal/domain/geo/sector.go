package geo

import (
	"errors"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"

	"ogma/internal/config"
	"ogma/internal/domain/station"
)

// Prohibited is the kind of a sector nobody may enter. The other kinds are the positions of
// an en-route zone: station.Civil, station.Military and station.Info.
const Prohibited = "prohibited"

// Sector is a zone drawn by the player: an outline, or a circle if it has a single point.
type Sector struct {
	Map     string       `json:"map"`
	Name    string       `json:"name"`
	Kind    string       `json:"kind"`
	Pts     [][2]float64 `json:"pts"`              // latitude, longitude
	Radius  float64      `json:"radius,omitempty"` // NM, for a circle
	Floor   int          `json:"floor"`            // feet
	Ceiling int          `json:"ceiling"`          // feet, 0: no ceiling
	Freqs   []float64    `json:"freqs,omitempty"`
	Zone    *Zone        `json:"-"` // who controls it, nil for a prohibited area
}

// drawn has the sectors in use. Each list is replaced as a whole, never changed.
var drawn atomic.Pointer[[]*Sector]

// Sectors gives the zones drawn by the player.
func Sectors() []*Sector {
	if l := drawn.Load(); l != nil {
		return *l
	}
	return nil
}

// SectorNames tells one list of sectors from another by what is said on the radio.
func SectorNames(m string) string {
	var l []string
	for _, s := range Sectors() {
		if s.Map == m {
			l = append(l, s.Name+" "+s.Kind)
		}
	}
	return strings.Join(l, ",")
}

// CopySectors gives sectors that can be changed: those in service are read without a lock.
func CopySectors() []*Sector {
	l := slices.Clone(Sectors())
	for i, s := range l {
		c := *s
		c.Pts, c.Freqs = slices.Clone(s.Pts), slices.Clone(s.Freqs)
		l[i] = &c
	}
	return l
}

// UseSectors puts a list of sectors in service. They must have passed Check, and nobody
// changes them afterwards.
func UseSectors(l []*Sector) {
	for _, s := range l {
		s.staff()
	}
	drawn.Store(&l)
}

// staff gives a sector its controller. What the player did not choose comes from the
// country below.
func (s *Sector) staff() {
	s.Zone = nil
	if s.Kind == Prohibited {
		return
	}
	lat, lon := s.Middle()
	z := *CountryAt(s.Map, lat, lon)
	z.Name, z.Drawn, z.Old = s.Name, true, false
	name := CallWord(s.Name)
	switch s.Kind {
	case station.Civil:
		z.Civil, z.FreqC = name+" Control", s.Freqs
	case station.Military:
		z.Military, z.FreqM = name+" Military", s.Freqs
	case station.Info:
		z.Info, z.FreqI = name+" Information", s.Freqs
	}
	s.Zone = &z
}

// CallWord is the name of a station without the word that says what it does: "Tbilisi Radar"
// is "Tbilisi".
func CallWord(name string) string {
	w := strings.Fields(name)
	if n := len(w) - 1; n > 0 {
		switch strings.ToLower(w[n]) {
		case "control", "radar", "center", "centre", "information", "info", "military", "approach", "tower", "ground":
			w = w[:n]
		}
	}
	return strings.Join(w, " ")
}

// Middle is a point to start from, inside or near the sector.
func (s *Sector) Middle() (lat, lon float64) {
	for _, p := range s.Pts {
		lat, lon = lat+p[0]/float64(len(s.Pts)), lon+p[1]/float64(len(s.Pts))
	}
	return
}

// Over says whether the sector covers a place, whatever the altitude.
func (s *Sector) Over(lat, lon float64) bool {
	if len(s.Pts) == 1 {
		return apart(s.Pts[0], [2]float64{lat, lon}) <= s.Radius*Nm
	}
	in := false
	b := s.Pts[len(s.Pts)-1]
	for _, p := range s.Pts {
		a := b
		b = p
		if (a[0] > lat) != (b[0] > lat) && lon < (b[1]-a[1])*(lat-a[0])/(b[0]-a[0])+a[1] {
			in = !in
		}
	}
	return in
}

// Holds says whether an aircraft at this place and altitude, in feet, is in the sector.
func (s *Sector) Holds(lat, lon, alt float64) bool {
	return alt >= float64(s.Floor) && (s.Ceiling == 0 || alt <= float64(s.Ceiling)) && s.Over(lat, lon)
}

// Reach is the distance from the middle to the farthest point, in metres.
func (s *Sector) Reach() float64 {
	if len(s.Pts) == 1 {
		return s.Radius * Nm
	}
	lat, lon := s.Middle()
	far := 0.0
	for _, p := range s.Pts {
		far = math.Max(far, apart(p, [2]float64{lat, lon}))
	}
	return far
}

// apart is the distance between two places, in metres, good enough for a zone.
func apart(a, b [2]float64) float64 {
	return math.Hypot(a[0]-b[0], (a[1]-b[1])*math.Cos((a[0]+b[0])/2*Rad)) * 60 * Nm
}

// Check refuses a sector that Ogma could not use. The player reads the error.
func (s *Sector) Check() error {
	if err := s.checkName(); err != nil {
		return err
	}
	if err := s.checkShape(); err != nil {
		return err
	}
	switch {
	case s.Floor < 0 || s.Floor > config.Sectors.Highest || s.Ceiling < 0 || s.Ceiling > config.Sectors.Highest:
		return errors.New("Altitude impossible.")
	case s.Ceiling != 0 && s.Ceiling <= s.Floor:
		return errors.New("Le plafond doit être plus haut que le plancher.")
	case s.Kind == Prohibited:
		s.Freqs = nil
		return nil
	case !station.EnRoute(s.Kind):
		return errors.New("Type de contrôle inconnu.")
	}
	return s.checkFreqs()
}

func (s *Sector) checkName() error {
	s.Name = CallWord(s.Name)
	letters := 0
	for _, r := range s.Name {
		switch {
		case unicode.IsLetter(r):
			letters++
		case r == ' ' || r == '-' || r == '\'' || r >= '0' && r <= '9':
		default:
			return errors.New("Le nom ne peut avoir que des lettres et des chiffres.")
		}
	}
	if letters < 3 || len([]rune(s.Name)) > config.Sectors.Name {
		return errors.New("Donne un nom court, facile à dire à la radio.")
	}
	return nil
}

func (s *Sector) checkShape() error {
	if LandOf(s.Map).Dcs == "" {
		return errors.New("Carte inconnue.")
	}
	circle := len(s.Pts) == 1
	if !circle && len(s.Pts) < 3 {
		return errors.New("Trace la zone sur la carte : trois points au moins, ou un cercle.")
	}
	if len(s.Pts) > config.Sectors.Corners {
		return errors.New("Cette zone a trop de points.")
	}
	if !circle {
		s.Radius = 0
	} else if !(s.Radius*Nm >= config.Sectors.Smallest && s.Radius*Nm <= config.Sectors.Largest) {
		return errors.New("Rayon impossible.")
	}
	for _, p := range s.Pts {
		if !(math.Abs(p[0]) <= 90 && math.Abs(p[1]) <= 180) {
			return errors.New("Cette zone n'est pas sur la carte.")
		}
		if _, d := nearestOn(s.Map, p[0], p[1]); !(d < config.Sectors.FromField) {
			return errors.New("Cette zone n'est pas sur la carte.")
		}
	}
	return nil
}

func (s *Sector) checkFreqs() error {
	if len(s.Freqs) == 0 {
		return errors.New("Donne une fréquence, par exemple 127.5.")
	}
	if len(s.Freqs) > config.Sectors.Freqs {
		return errors.New("Cette zone a trop de fréquences.")
	}
	for i, f := range s.Freqs {
		if !(f >= config.Sectors.LowFreq && f < config.Sectors.HighFreq) {
			return errors.New("Fréquence impossible pour une radio.")
		}
		s.Freqs[i] = math.Round(f*1000) / 1000
		if station.NearGuard(f, config.Radio.GuardNear) {
			return errors.New("Cette fréquence est réservée à la détresse.")
		}
	}
	return nil
}

// ZonesOn gives the zones of a map that have controllers: its countries, then the sectors
// drawn by the player.
func ZonesOn(m string) []*Zone {
	var l []*Zone
	for _, z := range Zones {
		if z.Map == m && !z.Old {
			l = append(l, z)
		}
	}
	for _, s := range Sectors() {
		if s.Map == m && s.Zone != nil {
			l = append(l, s.Zone)
		}
	}
	return l
}

// EnrouteNames are the stations of the country around an airfield, and of the sectors of its map.
func EnrouteNames(f *Airfield) []string {
	var l []string
	for _, z := range ZonesOn(f.Map) {
		if z.Drawn || z == ZoneOf[f] {
			for _, svc := range z.Services() {
				l = append(l, z.Station(svc))
			}
		}
	}
	return l
}

// SectorsAt gives the sectors that hold an aircraft, the smallest first.
func SectorsAt(m string, lat, lon, alt float64) []*Sector {
	var l []*Sector
	for _, s := range Sectors() {
		if s.Map != m || !s.Holds(lat, lon, alt) {
			continue
		}
		i := len(l)
		for i > 0 && l[i-1].Reach() > s.Reach() {
			i--
		}
		l = append(l[:i:i], append([]*Sector{s}, l[i:]...)...)
	}
	return l
}

// CountryAt gives the country of a place: that of the nearest airfield.
func CountryAt(m string, lat, lon float64) *Zone {
	f, _ := NearestMap(lat, lon, m, m)
	return ZoneOf[f]
}
