// Package desk is the base of every position: airfield, traffic, weather, frequencies, and the radio itself.
package desk

import (
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/geo"
)

// AirReports keeps what pilots report; all engines share it.
type AirReports struct {
	l      []airNote
	Raid   *Raid
	Shut   map[*geo.Airfield]*Closure // closed runways
	Sur    Surprise                   // current surprise
	Shifts map[string]*Shift          // shift changes, by position
	Held   map[string]bool            // positions held by a person
}

func (r *AirReports) Add(e *State, kind, text string) {
	var l []airNote
	for _, x := range r.l {
		if x.kind != kind || x.f.Main() != e.F.Main() {
			l = append(l, x)
		}
	}
	if r.l = append(l, airNote{e.F.Main(), e.Now(), text, kind}); len(r.l) > 40 {
		r.l = r.l[1:]
	}
}

func (r *AirReports) fresh(e *State) (l []airNote) {
	for _, x := range r.l {
		if x.f.Main() == e.F.Main() && e.Now().Sub(x.at) < config.Runway.ReportLife {
			l = append(l, x)
		}
	}
	return
}

func (r *AirReports) Bird(e *State, level string) {
	r.Add(e, "bird", "bird condition "+level+", bird activity reported near the airfield")
}

func (r *AirReports) Birds(e *State) string {
	for _, x := range r.fresh(e) {
		if x.kind == "bird" {
			return x.text
		}
	}
	return ""
}

// AtisText: one sentence per report still valid.
func (r *AirReports) AtisText(e *State) string {
	s := ""
	for _, x := range r.fresh(e) {
		if x.kind != "bird" {
			s += ". Pilot report, " + x.text
		} else {
			s += ". " + strings.ToUpper(x.text[:1]) + x.text[1:]
		}
	}
	return s
}
