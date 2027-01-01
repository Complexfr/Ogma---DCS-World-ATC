package desk

import (
	"maps"
	"slices"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Airspace knows who controls each place between the airfields: the countries of the map and
// the sectors drawn by the player.
type Airspace struct {
	*State
	Radio *Radio
}

// Charge is the position in charge of a place.
type Charge struct {
	Zone *geo.Zone
	Svc  string
}

// borderSteps is how many places are looked at on the way to a border.
const borderSteps = 24

// homeService is the service a flight has outside the sectors of the player.
func homeService(p *model.Pilot) string {
	svc := p.Home
	if svc == "" && station.EnRoute(p.Svc) {
		svc = p.Svc
	}
	if svc == "" || svc == station.Info && p.Rule == station.Instrument {
		svc = station.OfRegime(p.Reg)
	}
	return svc
}

// takes says whether a flight is sent to a sector when it gets there.
func takes(p *model.Pilot, s *geo.Sector) bool {
	switch {
	case s.Zone == nil || s.Zone == p.Aside:
		return false
	case s.Zone == p.Zone:
		return true
	case p.Rule == station.Tactical:
		return false
	}
	return s.Kind != station.Info || p.Rule != station.Instrument
}

// ChargeAt gives the position in charge of this flight at a place.
func (e *Airspace) ChargeAt(p *model.Pilot, pos geo.Vec, alt float64) Charge {
	lat, lon := e.F.Geo(pos)
	for _, s := range geo.SectorsAt(e.F.Map, lat, lon, alt) {
		if takes(p, s) {
			return Charge{s.Zone, s.Kind}
		}
	}
	return Charge{geo.CountryAt(e.F.Map, lat, lon), homeService(p)}
}

// Ahead looks for the border the aircraft is about to cross. It gives the position that
// follows, and the distance left, 0 if the border is already behind or above. ok is false
// while the flight stays where it is, or only clips a corner.
func (e *Airspace) Ahead(p *model.Pilot, o *traffic.Track) (next Charge, left float64, ok bool) {
	here := Charge{p.Zone, p.Svc}
	at := func(part float64) Charge {
		t := config.Enroute.BorderAhead * part
		up := o.VS / 60 * min(t, config.Enroute.BorderClimb)
		return e.ChargeAt(p, o.Pos.Add(geo.DirVec(o.Trk).Mul(o.GS*geo.Kt*t)), o.AltFt+up)
	}
	now := at(0)
	e.forgetAside(p, o)
	p.Entered = p.Entered || now == here
	if next = at(1); next == here || p.Zone.Drawn && !p.Entered && e.Now().Sub(p.ZoneAt) < config.Enroute.EnterWithin {
		return next, 0, false
	}
	if now != here {
		return next, 0, true
	}
	for i := 1; i <= borderSteps; i++ {
		part := float64(i) / borderSteps
		if at(part) != here {
			return next, o.GS * geo.Kt * config.Enroute.BorderAhead * part, true
		}
	}
	return next, 0, true
}

// forgetAside: once out of a sector left on request, it counts again.
func (e *Airspace) forgetAside(p *model.Pilot, o *traffic.Track) {
	lat, lon := e.F.Geo(o.Pos)
	if p.Aside != nil && !slices.ContainsFunc(geo.SectorsAt(e.F.Map, lat, lon, o.AltFt), func(s *geo.Sector) bool { return s.Zone == p.Aside }) {
		p.Aside = nil
	}
}

// Pass hands a flight off to an en-route position. The pilot keeps the present one until
// their first call to the next.
func (e *Airspace) Pass(p *model.Pilot, to Charge) {
	e.Radio.Transfer(p, to.Svc)
	p.Next, p.NewZone = to.Zone, to.Svc == p.Svc
	switch {
	case !to.Zone.Drawn:
		p.Home = ""
	case p.Zone == nil || !p.Zone.Drawn:
		p.Home = homeService(p)
	}
	if !station.EnRoute(p.Svc) {
		p.Zone = to.Zone
	}
}

// Arrived notes the region of the position that hears the pilot.
func (e *Airspace) Arrived(p *model.Pilot, h phrase.Heard) {
	if h.Zone == nil || h.Zone == p.Zone && station.EnRoute(p.Svc) {
		return // same region: reading back a handoff changes nothing
	}
	p.Zone, p.Next, p.Border = h.Zone, nil, time.Time{}
	p.ZoneAt, p.Entered = e.Now(), false
}

// Redrawn follows a change of the sectors: the flights keep the ones that still exist.
func (e *Airspace) Redrawn() {
	now := func(z *geo.Zone) *geo.Zone {
		if z == nil || !z.Drawn {
			return z
		}
		for _, x := range geo.ZonesOn(z.Map) {
			if x.Drawn && x.Name == z.Name {
				return x
			}
		}
		return nil
	}
	pilots := slices.Collect(maps.Values(e.Pilots))
	for _, s := range e.Peers {
		pilots = slices.AppendSeq(pilots, maps.Values(s.Pilots))
	}
	for _, p := range pilots {
		if z := now(p.Zone); z != nil {
			p.Zone = z // a deleted one stays: the next position is announced at once
		}
		p.Next, p.Aside = now(p.Next), now(p.Aside)
	}
}
