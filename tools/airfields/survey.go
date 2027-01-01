package main

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"ogma/internal/domain/geo"
)

// What a survey may differ by, in metres: beyond, a person looks.
const (
	axisOff = 25.0
	endOff  = 200.0 // DCS often counts the overrun
	elsFt   = 60.0
)

// survey compares the airfields with what DCS measured, and drafts those that are missing.
func survey(d *data, file, dcs string) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	theatre, l, err := readSurvey(strings.ReplaceAll(string(b), "\r\n", "\n"))
	if err != nil {
		return err
	}
	name := geo.MapOf(theatre)
	if name == "" {
		return fmt.Errorf("%s is not in theatres.ini: add the map first", theatre)
	}
	var towers []tower
	terrains, _ := readTerrains(dcs)
	for _, t := range terrains {
		if t.name == theatre {
			towers = t.towers
		}
	}
	report, drafts := compareSurvey(d, name, l, towers)
	fmt.Println(strings.Join(report, "\n"))
	for _, r := range drafts {
		fmt.Printf("\nmissing in Ogma; to add to airfields.json, after a look at each value:\n%s\n", line(r))
	}
	if n := len(slices.DeleteFunc(l, func(m *measured) bool { return !m.failed })); n > 0 {
		return fmt.Errorf("incomplete survey: %d airfields not measured, and not compared", n)
	}
	return nil
}

func compareSurvey(d *data, name string, l []*measured, towers []tower) (report []string, drafts []geo.Row) {
	seen := map[int]bool{}
	var offs, ends []float64
	for _, m := range l {
		i := d.near(name, m)
		if m.failed {
			if i < 0 { // without a position, by its name
				i = slices.IndexFunc(d.rows, func(r geo.Row) bool { return r.Map == name && letters(r.Name) == letters(m.name) })
			}
			seen[i] = true
			continue
		}
		if i < 0 {
			if len(m.runways) > 0 {
				drafts = append(drafts, d.draft(name, m, towers))
			}
			continue
		}
		seen[i] = true
		f := d.fields[i]
		if ft := m.altM / geo.Ft; math.Abs(ft-f.ElevFt) > elsFt {
			report = append(report, fmt.Sprintf("%s: %.0f ft in DCS, %.0f in Ogma", f.Name, ft, f.ElevFt))
		}
		r, o, e := facing(f, m)
		report, offs, ends = append(report, r...), append(offs, o...), append(ends, e...)
	}
	for i, r := range d.rows {
		if r.Map == name && !seen[i] {
			report = append(report, r.Name+": not an airfield of DCS, or more than 3 km away")
		}
	}
	slices.Sort(offs)
	slices.Sort(ends)
	if n := len(offs); n > 0 {
		report = append(report, fmt.Sprintf("%d runways compared. Axis: median %.0f m, worst %.0f m. Ends: median %.0f m, worst %.0f m. %d airfields missing.",
			n, offs[n/2], offs[n-1], ends[n/2], ends[n-1], len(drafts)))
	}
	return report, drafts
}

// facing puts each measured runway in front of the one of Ogma, and says what differs.
func facing(f *geo.Airfield, m *measured) (report []string, offs, ends []float64) {
	left := slices.Clone(f.Strips)
	for _, s := range m.runways {
		best, off, end := -1, 0.0, math.Inf(1)
		for i, x := range left {
			if o, e := s.gap(x); e < end {
				best, off, end = i, o, e
			}
		}
		if best < 0 || off > 150 {
			report = append(report, fmt.Sprintf("%s: runway %s missing in Ogma, from %.6f %.6f to %.6f %.6f", f.Name, s.name, s.a[0], s.a[1], s.b[0], s.b[1]))
			continue
		}
		x := left[best]
		left = slices.Delete(left, best, best+1)
		offs, ends = append(offs, off), append(ends, end)
		if off > axisOff || end > endOff {
			report = append(report, fmt.Sprintf("%s: runway %s/%s, axis %.0f m away, ends %.0f m away; in DCS from %.6f %.6f to %.6f %.6f", f.Name, x.RwyA, x.RwyB, off, end, s.a[0], s.a[1], s.b[0], s.b[1]))
		}
	}
	for _, x := range left {
		report = append(report, fmt.Sprintf("%s: runway %s/%s does not exist in DCS", f.Name, x.RwyA, x.RwyB))
	}
	return report, offs, ends
}

// near finds the airfield of Ogma where a measured one is, or -1.
func (d *data) near(name string, m *measured) int {
	at, best := -1, 3000.0
	for i, r := range d.rows {
		f := d.fields[i]
		if r.Map != name || math.Abs(f.Lat-m.lat) > 0.5 || math.Abs(f.Lon-m.lon) > 0.5 {
			continue
		}
		if x := axis(f, f.Local(m.lat, m.lon)); x < best {
			at, best = i, x
		}
	}
	return at
}
