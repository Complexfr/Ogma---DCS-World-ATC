package cockpit

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"ogma/assets"
	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

const airspaceFile = "airspaces.json"

// Airspaces keeps the zones drawn by the player.
type Airspaces struct {
	*core.Base

	writing sync.Mutex // one change at a time, from the list read to the file written
}

// Load puts the saved zones in service. One that is no longer valid is left out.
func (a *Airspaces) Load() {
	b, err := os.ReadFile(store.DataPath(a.Dir, airspaceFile))
	if err != nil {
		geo.UseSectors(nil)
		return
	}
	var l []*geo.Sector
	json.Unmarshal(b, &l)
	geo.UseSectors(ValidSectors(l))
}

// ValidSectors keeps the zones that can be used together.
func ValidSectors(l []*geo.Sector) []*geo.Sector {
	var out []*geo.Sector
	for _, s := range l {
		if s != nil && len(out) < config.Sectors.Most && checkSector(s, out) == nil {
			out = append(out, s)
		}
	}
	return out
}

// checkSector refuses a zone that is not possible next to the others.
func checkSector(s *geo.Sector, others []*geo.Sector) error {
	s.Name = phrase.NoAccents(s.Name)
	if err := s.Check(); err != nil {
		return err
	}
	for _, x := range others {
		if x.Map == s.Map && strings.EqualFold(x.Name, s.Name) {
			return errors.New("Une autre zone porte déjà ce nom sur cette carte.")
		}
		if x.Map == s.Map && station.OnAny(x.Freqs, s.Freqs) {
			return fmt.Errorf("Cette fréquence est déjà celle de %s.", x.Name)
		}
	}
	for _, f := range s.Freqs {
		if n := userOf(s.Map, f); n != "" {
			return fmt.Errorf("Cette fréquence est déjà celle de %s.", n)
		}
	}
	return nil
}

// userOf names the station of Ogma that already has a frequency on a map.
func userOf(m string, f float64) string {
	for _, z := range geo.Zones {
		for _, svc := range station.Routes {
			if z.Map == m && station.On(z.Freqs(svc), f) {
				return z.Station(svc)
			}
		}
	}
	for svc, l := range geo.SideFreqs[m] {
		if station.On(l, f) {
			return station.SideNames[svc]
		}
	}
	for _, x := range geo.Fields {
		if x.Map != m {
			continue
		}
		for _, svc := range []string{station.Ground, station.Tower, station.Approach} {
			if station.On(x.Freqs(svc), f) {
				return x.Name + " " + station.Names[svc]
			}
		}
		if station.On(x.AtisFreqs(), f) {
			return x.Name + " ATIS"
		}
	}
	return ""
}

// Put saves a zone: in place of number i, or as a new one if there is no such number.
func (a *Airspaces) Put(i int, s *geo.Sector) error {
	return a.change(func(l []*geo.Sector) ([]*geo.Sector, error) {
		old := i >= 0 && i < len(l)
		others := slices.Clone(l)
		if old {
			others = slices.Delete(others, i, i+1)
		}
		if len(others) >= config.Sectors.Most {
			return nil, errors.New("Tu as atteint le nombre maximum de zones.")
		}
		if err := checkSector(s, others); err != nil {
			return nil, err
		}
		if geo.SelfAnnounce(s.Map, s.Freqs) != nil {
			return nil, errors.New("Cette fréquence est celle de l'auto-info militaire.")
		}
		if old {
			l[i] = s
			return l, nil
		}
		return append(l, s), nil
	})
}

// Drop deletes zone number i.
func (a *Airspaces) Drop(i int) error {
	return a.change(func(l []*geo.Sector) ([]*geo.Sector, error) {
		if i < 0 || i >= len(l) {
			return nil, errors.New("Cette zone n'existe plus.")
		}
		return slices.Delete(l, i, i+1), nil
	})
}

// Receive adds the zones of a shared file. One that has the name of a zone already here
// takes its place.
func (a *Airspaces) Receive(in []*geo.Sector) error {
	if len(in) == 0 {
		return nil
	}
	return a.change(func(l []*geo.Sector) ([]*geo.Sector, error) {
		l = slices.DeleteFunc(l, func(s *geo.Sector) bool {
			return slices.ContainsFunc(in, func(x *geo.Sector) bool { return x.Map == s.Map && strings.EqualFold(x.Name, s.Name) })
		})
		return ValidSectors(append(l, in...)), nil
	})
}

// change saves a new list, then puts it in service. The engine is only held for the last step.
func (a *Airspaces) change(f func([]*geo.Sector) ([]*geo.Sector, error)) error {
	a.writing.Lock()
	defer a.writing.Unlock()
	l, err := f(geo.CopySectors())
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(l, "", " ")
	if err == nil {
		err = store.ReplaceFile(store.DataPath(a.Dir, airspaceFile), b)
	}
	if err != nil {
		return errors.New("Impossible d'enregistrer les zones : " + err.Error())
	}
	a.Under(func() {
		geo.UseSectors(l)
		a.E.Redrawn()
		if a.Rec != nil {
			a.Rec.Expect(a.E.Words())
		}
	})
	return nil
}

// View gives the editor the zones, the maps, and where the player is.
func (a *Airspaces) View() map[string]any {
	maps := []string{}
	for _, l := range geo.Lands {
		maps = append(maps, l.Name)
	}
	v := map[string]any{"maps": maps, "zones": append([]*geo.Sector{}, geo.Sectors()...)}
	a.Under(func() {
		v["map"] = a.E.F.Map
		if o := a.E.Tr.Own; o != nil {
			lat, lon := a.E.F.Geo(o.Pos)
			v["own"] = [3]float64{lat, lon, o.Trk}
		}
	})
	return v
}

// plates are the backgrounds of the maps, as the editor reads them.
var plates = sync.OnceValue(func() map[string]json.RawMessage {
	m := map[string]json.RawMessage{}
	z, err := gzip.NewReader(bytes.NewReader(assets.Basemap))
	if err == nil {
		err = json.NewDecoder(z).Decode(&m)
	}
	if err != nil {
		panic("basemap: " + err.Error())
	}
	return m
})

// Ground gives the background of a map: coasts, roads, towns, relief, airfields and the
// frequencies already taken.
func Ground(m string) map[string]any {
	if plates()[m] == nil {
		return nil
	}
	fields := [][4]any{}
	for _, f := range geo.Fields {
		if f.Map == m {
			z := ""
			if c := geo.ZoneOf[f]; !c.Old {
				z = c.Civil
			}
			fields = append(fields, [4]any{f.Name, f.Lat, f.Lon, z})
		}
	}
	v := map[string]any{"base": plates()[m], "fields": fields}
	if r := geo.Reliefs[m]; r != nil {
		v["relief"] = r.View()
	}
	return v
}
