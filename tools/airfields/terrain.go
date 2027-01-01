package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// tower is an entry of Radio.lua: its bands are often missing, and then DCS picks them itself.
type tower struct {
	id, name string
	mhz      map[string]float64 // "vhf", "uhf", "fm"
}

// terrain is what an installed map of DCS says in plain text. Nothing else is read: the
// runways are only in binary files, and survey.lua asks DCS for them.
type terrain struct {
	name    string // in DCS
	beacons []beacon
	towers  []tower
}

var (
	reTheatre = regexp.MustCompile(`\['id'\]\s*=\s*"(\w+)"`)
	reEntry   = regexp.MustCompile(`(?ms)^\t\{$(.*?)^\t\};?$`)
	reText    = regexp.MustCompile(`(\w+) = (?:_\()?'([^']*)'`)
	reNumber  = regexp.MustCompile(`(\w+) = (-?[\d.]+)[;, ]`)
	reKind    = regexp.MustCompile(`type = BEACON_TYPE_(\w+)`)
	reSaid    = regexp.MustCompile(`_\("([^"]*)"\)`)
	reBand    = regexp.MustCompile(`\[(\w+)\] = \{\w+, ([\d.]+)\}`)
)

// readTerrains reads the maps installed in a folder of DCS.
func readTerrains(dcs string) (l []terrain, err error) {
	dirs, err := filepath.Glob(filepath.Join(dcs, "Mods", "terrains", "*"))
	if err != nil {
		return nil, err
	}
	for _, dir := range dirs {
		read := func(name string) string {
			b, _ := os.ReadFile(anyCase(dir, name))
			return strings.ReplaceAll(string(b), "\r\n", "\n")
		}
		m := reTheatre.FindStringSubmatch(read("entry.lua"))
		if m == nil {
			continue // not a map, or not installed
		}
		l = append(l, terrain{m[1], readBeacons(read("beacons.lua")), readTowers(read("radio.lua"))})
	}
	return l, nil
}

// anyCase finds a file whatever its capitals: they change from map to map.
func anyCase(dir, name string) string {
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if strings.EqualFold(f.Name(), name) {
			name = f.Name()
		}
	}
	return filepath.Join(dir, name)
}

func readBeacons(text string) (l []beacon) {
	for _, e := range reEntry.FindAllStringSubmatch(text, -1) {
		s, n := map[string]string{}, map[string]float64{}
		for _, m := range reText.FindAllStringSubmatch(e[1], -1) {
			s[m[1]] = m[2]
		}
		for _, m := range reNumber.FindAllStringSubmatch(e[1], -1) {
			n[m[1]], _ = strconv.ParseFloat(m[2], 64)
		}
		kind := reKind.FindStringSubmatch(e[1])
		if kind == nil || n["latitude"] == 0 {
			continue
		}
		b := beacon{id: s["beaconId"], kind: kind[1], ident: s["callsign"], hz: n["frequency"], lat: n["latitude"], lon: n["longitude"], dir: n["direction"]}
		if n["channel"] > 0 {
			b.channel = strconv.Itoa(int(n["channel"])) + "X"
		}
		l = append(l, b)
	}
	return l
}

func readTowers(text string) (l []tower) {
	for _, e := range reEntry.FindAllStringSubmatch(text, -1) {
		t := tower{mhz: map[string]float64{}}
		for _, m := range reText.FindAllStringSubmatch(e[1], -1) {
			if m[1] == "radioId" {
				t.id = m[2]
			}
		}
		if m := reSaid.FindStringSubmatch(e[1]); m != nil {
			t.name = m[1]
		}
		for _, m := range reBand.FindAllStringSubmatch(e[1], -1) {
			if k := map[string]string{"VHF_HI": "vhf", "UHF": "uhf", "VHF_LOW": "fm"}[m[1]]; k != "" {
				v, _ := strconv.ParseFloat(m[2], 64)
				t.mhz[k] = v / 1e6
			}
		}
		l = append(l, t)
	}
	return l
}

// group is the airfield a beacon or a radio belongs to: "airfield22" for "airfield22_0".
func group(id string) string {
	if a, _, ok := strings.Cut(id, "_"); ok && strings.HasPrefix(a, "airfield") {
		return a
	}
	return ""
}
