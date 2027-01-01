package main

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ogma/internal/domain/geo"
)

// audit compares the repository with the maps of an installed DCS. With write, it copies the
// ILS and the beacons: what is certain. The rest needs somebody who looks.
func audit(d *data, dcs string, write bool) error {
	if dcs == "" {
		return errors.New("DCS not found: give its folder with -dcs or in DCS_DIR")
	}
	terrains, err := readTerrains(dcs)
	if err != nil {
		return err
	}
	if len(terrains) == 0 {
		return fmt.Errorf("no map of DCS in %s", dcs)
	}
	known, err := readKnown()
	if err != nil {
		return err
	}
	var l []finding
	var maps []string
	for _, t := range terrains {
		if len(t.towers) == 0 || len(t.beacons) == 0 {
			return fmt.Errorf("%s: %d towers and %d beacons read, radio.lua or beacons.lua is missing or has changed", t.name, len(t.towers), len(t.beacons))
		}
		name := geo.MapOf(t.name)
		if name == "" {
			l = append(l, finding{t.name + "|*", "dcs map", fmt.Sprintf("Ogma does not know this map of DCS: %d towers, %d beacons", len(t.towers), len(t.beacons))})
			name = t.name
		}
		maps = append(maps, name)
		c := &comparison{data: d, name: name, known: known, write: write, at: map[string]int{}}
		c.localizers(t.beacons)
		c.beacons(t.beacons)
		if geo.MapOf(t.name) != "" { // otherwise the finding "dcs map" says it all
			c.towers(t.towers)
		}
		l = append(l, c.found...)
		fmt.Printf("%s: %d towers, %d beacons, %d differences, %d copied\n", name, len(t.towers), len(t.beacons), len(c.found), c.copied)
		if len(c.lost) > 0 {
			fmt.Println("  towers of DCS without a frequency, nor an airfield recognised in Ogma:", strings.Join(c.lost, ", "))
		}
	}
	fmt.Println("maps not installed here, not compared:", strings.Join(slices.DeleteFunc(names(), func(n string) bool { return slices.Contains(maps, n) }), ", "))
	if write {
		if err := d.save(); err != nil {
			return err
		}
	}
	slices.SortStableFunc(l, func(a, b finding) int { return strings.Compare(a.key(), b.key()) })
	bad := known.compare(l, func(f finding) bool {
		m, _, _ := strings.Cut(f.field, "|")
		return f.fromDcs() && slices.Contains(maps, m)
	})
	if len(bad) > 0 {
		return fmt.Errorf("%d differences\n%s", len(bad), strings.Join(bad, "\n"))
	}
	fmt.Println("nothing new")
	return nil
}

func names() (l []string) {
	for _, x := range geo.Lands {
		l = append(l, x.Name)
	}
	return l
}

var reLetters = regexp.MustCompile(`[^a-z0-9]`)

func letters(s string) string { return reLetters.ReplaceAllString(strings.ToLower(s), "") }

// beside gives the distance from a localizer to the axis of a runway direction, in metres; ok if
// it is near the runway and made for this direction.
func beside(s *geo.Airfield, rwy string, b beacon) (off float64, ok bool) {
	d, c := s.Rel(rwy, s.Local(b.lat, b.lon))
	turn := math.Abs(geo.AngDiff(b.landing(), s.RwyHdg(rwy)))
	return math.Abs(c), turn < 15 && -d > -500 && -d < s.Length+2500
}

// same compares to the kilohertz.
func same(s string, mhz float64) bool {
	v, err := strconv.ParseFloat(s, 64)
	return err == nil && math.Abs(v-mhz) < 0.0005
}
