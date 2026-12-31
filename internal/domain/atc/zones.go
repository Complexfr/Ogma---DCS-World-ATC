package atc

import (
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Zone is that of the agency in contact, otherwise that of the nearest airfield.
func (e *Engine) Zone(p *Pilot) *geo.Zone {
	if p != nil && p.Zone != nil && p.Zone.Map == e.F.Map && (station.EnRoute(p.Svc) || station.EnRoute(p.Sent)) {
		return p.Zone
	}
	return geo.ZoneOf[e.F]
}

// Station names the position talking to the pilot.
func (e *Engine) Station(p *Pilot, svc string) string {
	if station.IsSide(svc) {
		return e.SideName(svc)
	}
	if station.EnRoute(svc) {
		return e.Zone(p).Station(svc)
	}
	return e.F.Name + " " + station.Names[svc]
}

func (e *Engine) HeardName(h phrase.Heard) string {
	if station.IsSide(h.Svc) {
		return e.SideName(h.Svc)
	}
	if h.Zone != nil {
		return h.Zone.Station(h.Svc)
	}
	return h.F.Name + " " + station.Names[h.Svc]
}

func SvcFreq(e *Engine, p *Pilot) string {
	if station.IsSide(p.Svc) {
		return station.Mhz(geo.SideFreqs[e.F.Map][p.Svc][:1])
	}
	if station.EnRoute(p.Svc) {
		return station.Mhz(e.Zone(p).Freqs(p.Svc)[:1])
	}
	return e.F.FreqText(p.Svc)
}
