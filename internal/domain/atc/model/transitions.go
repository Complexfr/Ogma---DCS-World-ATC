package model

import (
	"time"

	"ogma/internal/domain/geo"
)

// A pilot is one object for the whole session: whoever holds it, a message being spoken for example,
// still holds the right one after a change of airfield or of runway. Each change says here what stays,
// and the tests refuse a field of Pilot that no change has decided on (docs/adr/0007).

// ChangeField forgets the contact with the former airfield. What is true of the aircraft stays: who
// flies it, its codes, its emergency. En route, nothing is interrupted: the reference airfield is only
// the nearest one, so the phase and the conversation stay too.
func (p *Pilot) ChangeField(enRoute bool) {
	o := *p
	*p = Pilot{
		ID: o.ID, Callsign: o.Callsign, Names: o.Names, Crew: o.Crew, Flight: o.Flight,
		Svc: o.Svc, Told: o.Told, Msgs: o.Msgs, Aired: o.Aired, AiredAt: o.AiredAt, UrgentAt: o.UrgentAt, Hung: o.Hung,
		IFR: o.IFR, Reg: o.Reg, Rule: o.Rule,
		Code: o.Code, CodeBy: o.CodeBy, CodeV: o.CodeV, M1: o.M1, M4: o.M4, NoMode: o.NoMode, XP: o.XP,
		Zone: o.Zone, NewZone: o.NewZone, Next: o.Next, Home: o.Home, Served: o.Served, Aside: o.Aside,
		Border: o.Border, ZoneAt: o.ZoneAt, Entered: o.Entered,
		Phase: PhNew, Kind: "stop", Visual: map[string]time.Time{}, Mates: map[string]time.Time{},
	}
	if enRoute {
		p.Phase, p.Greeted, p.Contacted = o.Phase, o.Greeted, o.Contacted
		p.Sent, p.Want, p.Confirm, p.Wrong = o.Sent, o.Want, o.Confirm, o.Wrong
		p.Last, p.LastKind, p.LastAt, p.Recent = o.Last, o.LastKind, o.LastAt, o.Recent
		p.Replied, p.LastBy = o.Replied, o.LastBy
	}
}

// ChangeStrip goes on with another runway of the same airfield: the contact stays, the route on the
// ground does not.
func (p *Pilot) ChangeStrip(f *geo.Airfield) {
	p.Hold, p.Cross = nil, nil
	if p.Rwy != "" && f.Runway(p.Rwy) == "" { // the pilot's runway no longer exists here
		p.Rwy, p.Vector = "", false
	}
}
