package main

import (
	"fmt"
	"strings"

	"ogma/internal/domain/geo"
	_ "ogma/internal/domain/nlu" // installs procedures.txt in the airfields
	"ogma/internal/domain/station"
)

// show prints an airfield the way ATC uses it: what a person compares with DCS.
func show(d *data, key string) error {
	i := d.index(key)
	if i < 0 {
		return fmt.Errorf("no airfield %q: write it as in airfields.json, Map|Name", key)
	}
	f := d.fields[i]
	fmt.Printf("%s, %s (%s), %.0f ft\n", f.Name, f.Map, geo.ZoneOf[f].Name, f.ElevFt)
	fmt.Printf("ground %.3f   tower %.3f   approach %.3f\n", f.Freqs(station.Ground), f.Freqs(station.Tower), f.Freqs(station.Approach))
	fmt.Printf("pattern %d ft, arrival below %d ft   %s\n", f.CircuitFt, f.MaxFt, f.NavText())
	for _, p := range f.Points {
		fmt.Printf("point %s: %03.0f degrees, %.1f nm\n", p.Name, p.Pos.Sub(f.Center()).Hdg(), p.Pos.Sub(f.Center()).Len()/geo.Nm)
	}
	for _, p := range f.Locals {
		fmt.Printf("%s %s, runway %s: %s\n", map[bool]string{true: "recovery", false: "departure"}[p.Rec], p.Name, p.Way, p.Text)
	}
	_, file := d.chart(key)
	fmt.Printf("parking %.0f m from the runways   chart: %s\n", axis(f, f.Parking), map[bool]string{true: "none", false: file}[file == ""])
	for _, s := range f.Strips {
		for _, rwy := range []string{s.RwyA, s.RwyB} {
			lat, lon := s.Geo(s.From(rwy, 0, 0))
			fmt.Printf("\nrunway %s: heading %03.0f magnetic, %.0f m, threshold %.5f %.5f, ILS %s, radar vectors %v\n", rwy,
				geo.Norm360(s.RwyHdg(rwy)-s.MagVar), s.Length, lat, lon, map[bool]string{true: "none", false: s.ILS(rwy)}[s.ILS(rwy) == ""], s.CanVector(rwy))
			r := s.Route(s.Parking, rwy)
			if r == nil {
				fmt.Println("  taxi: no detailed route,", s.HoldText(rwy))
				continue
			}
			fmt.Printf("  taxi: %s via %s", r.HoldText(rwy), strings.Join(r.Via, ", "))
			for _, x := range s.Crossed(r.Path) {
				fmt.Printf(", crosses %s at the %s end", x.Strip.RwyA+"/"+x.Strip.RwyB, x.End)
			}
			if r.Lost > 0 {
				fmt.Printf(", backtrack %.0f m", r.Lost)
			}
			fmt.Println()
		}
	}
	return nil
}
