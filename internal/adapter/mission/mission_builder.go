// Package mission writes DCS mission files.
package mission

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"ogma/assets"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

type mizField struct {
	ID   int       `json:"id"`
	X, Y float64   // x north, y east, in metres
	P    []mizSpot `json:"p"`
}

var MizAll = sync.OnceValue(func() *mizTables {
	z, err := gzip.NewReader(bytes.NewReader(assets.Missions))
	if err != nil {
		panic(err)
	}
	t := &mizTables{}
	if err := json.NewDecoder(z).Decode(t); err != nil {
		panic(err)
	}
	return t
})

// reDeck: airplanes and helicopters that launch from a deck.
var reDeck = regexp.MustCompile(`^(?:FA-18|F-14|Su-33|AV8|UH-|Mi-|SA342|AH-|OH-?58|Ka-|CH-|SH-|T-45|A-4E)`)

// ---- Settings --------------------------------------------------------------

type MizWind struct{ Dir, Kt float64 } // where the wind comes from, true heading

// Strike: where to look for the column, then where it was placed.
type Strike struct {
	Az       float64
	Lat, Lon float64
	Done     bool
}

// ---- Page ------------------------------------------------------------------

func File(name string) string {
	s := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return -1
		}
		return r
	}, name)
	return "Ogma - " + strings.Trim(strings.Join(strings.Fields(s), " "), ". ")
}

type Made struct {
	Name string
	B    []byte
}

// Dedicated recognises a dedicated server's profile.
func Dedicated(profile string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(profile)), "server")
}

// WriteMission stores the mission in a DCS profile, under a name still free.
func WriteMission(profile, base string, b []byte) (string, error) {
	dir := filepath.Join(profile, "Missions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for i := 1; ; i++ {
		name := base + ".miz"
		if i > 1 {
			name = fmt.Sprintf("%s (%d).miz", base, i)
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) && i < 1000 {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(b)
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			os.Remove(f.Name())
			return "", err
		}
		return f.Name(), nil
	}
}

// Used: the most recently used DCS profile gets the mission.
func Used(dir string) time.Time {
	for _, n := range []string{"Logs/dcs.log", "Config/options.lua"} {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil {
			return st.ModTime()
		}
	}
	return time.Time{}
}

// CreateLists gives the page everything that can be chosen.
func CreateLists() map[string]any {
	t := MizAll()
	maps := map[string]any{}
	for n, m := range t.Maps {
		type row struct {
			N       string  `json:"n"`
			P       int     `json:"p"`
			W       float64 `json:"w"` // largest airplane spot
			La, Lo  float64
			Country string `json:"z"`
		}
		var l []row
		for _, f := range geo.Fields {
			if g := m.Air[f.Name]; f.Map == n && g != nil {
				r := row{N: f.Name, P: len(g.P), La: f.Lat, Lo: f.Lon}
				if z := geo.ZoneOf[f]; z != nil {
					r.Country = z.Name
				}
				l = append(l, r)
			}
		}
		sort.Slice(l, func(i, j int) bool { return l[i].N < l[j].N })
		maps[n] = l
	}
	var planes []map[string]any
	for _, p := range t.Planes {
		if p.Fly {
			planes = append(planes, map[string]any{"id": p.ID, "h": p.Helo, "n": traffic.PlaneName(p.ID)})
		}
	}
	sort.Slice(planes, func(i, j int) bool { return planes[i]["id"].(string) < planes[j]["id"].(string) })
	foes := []string{}
	for n := range mizFoes {
		foes = append(foes, n)
	}
	sort.Strings(foes)
	boats := [][3]string{}
	for _, b := range mizBoats {
		boats = append(boats, [3]string{b.ID, b.Name, b.Kind})
	}
	return map[string]any{"maps": maps, "planes": planes, "clouds": t.Clouds, "foes": foes, "boats": boats, "calls": mizCalls, "awacs": mizAwacs, "tankers": mizTanks}
}
