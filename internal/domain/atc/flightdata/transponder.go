package flightdata

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Transponder gives codes and checks the modes.
type Transponder struct {
	*desk.Desk

	XPCode  int // transponder read by SRS
	XPM1    int
	XPM4    bool
	XPIdent time.Time
	XPAt    time.Time
}

// ---- Transponder -----------------------------------------------------------

func (e *Transponder) Alt(p *model.Pilot) float64 {
	if o := e.Track(p); o != nil {
		return o.AltFt
	}
	return 0
}

// CodeFor returns the code for the regime: common for VFR, individual otherwise.
func (e *Transponder) CodeFor(p *model.Pilot) {
	z := e.Zone(p)
	switch {
	case e.NoXP(p):
		p.Code = ""
	case station.EnRoute(p.Svc) && p.CodeBy == e.Org(p) && p.Code != "" && !p.CodeV: // given on first contact
	case p.Rule == station.Visual:
		if !p.CodeV {
			p.Code, p.CodeV, p.CodeBy = z.VfrCode(e.Alt(p)), true, e.Org(p)
		}
	case p.CodeV || p.Code == "":
		p.Code, p.CodeV, p.CodeBy = p.Squawk(), false, e.Org(p)
	}
}

// hasMode tells whether the pilot's aircraft can set a mode, barring a reported failure.
func (e *Transponder) hasMode(p *model.Pilot, m string) bool {
	modes := "3"
	if o := e.Track(p); o != nil {
		modes, _ = model.ModesOf(o.Type)
	}
	return strings.Contains(modes, m) && !strings.Contains(p.NoMode, m)
}

// NoXP: neither code nor ident possible, because of the era or the aircraft.
func (e *Transponder) NoXP(p *model.Pilot) bool { return e.Zone(p).Old || !e.hasMode(p, "3") }

// Org names the agency tracking the pilot. Ground, tower and approach of an
// airfield count as one: they share the same code.
func (e *Transponder) Org(p *model.Pilot) string {
	if station.EnRoute(p.Svc) {
		return e.Zone(p).Station(p.Svc)
	}
	return e.F.Name
}

// MilModes adds the military modes: 1 (mission, two digits), 2 (aircraft, set on
// the ground) and 4 (encrypted, no code). Empty for an aircraft that has none.
func (e *Transponder) MilModes(p *model.Pilot, ground bool) string {
	s := ""
	if p.M1 = ""; e.hasMode(p, "1") {
		p.M1 = fmt.Sprintf("%d%d", 1+rand.Intn(7), rand.Intn(4))
		s += ", mode 1 code " + p.M1
	}
	if ground && e.hasMode(p, "2") {
		s += ", mode 2 code " + model.NewSquawk()
	}
	if p.M4 = e.hasMode(p, "4"); p.M4 {
		s += ", mode 4 on"
	}
	return s
}

// GroundCode gives the code on the ground, once per airfield. Approach keeps it.
func (e *Transponder) GroundCode(p *model.Pilot) string {
	if p.Code != "" && p.CodeBy == e.Org(p) || e.NoXP(p) {
		return ""
	}
	p.Code, p.CodeV, p.CodeBy = p.Squawk(), false, e.Org(p)
	return "squawk " + p.Code + ", "
}

var (
	reModeOnly = phrase.RegexpMust(`\b(?:only (?:have |got )?mode ([1-4])|mode ([1-4]) only)\b`)
	reModeOut  = phrase.RegexpMust(`\bmode ([1-4])\b`)
	ReModeSaid = phrase.RegexpMust(`\bmode [1-4]( code \d+)?( \d{2}\b)?`)
)

// ModeOut remembers what the pilot says they do not have, and ATC no longer asks for it.
func (e *Transponder) ModeOut(p *model.Pilot, q nlu.Parsed) {
	if m := reModeOnly.FindStringSubmatch(q.Norm); m != nil {
		keep := m[1] + m[2]
		p.NoMode = strings.ReplaceAll("1234", keep, "")
		e.Say(p, "", "", "roger, mode %s only", keep)
	} else if m := reModeOut.FindStringSubmatch(q.Norm); m != nil && m[1] != "3" {
		p.NoMode += m[1]
		e.Say(p, "", "", "roger, negative mode %s", m[1])
	} else {
		p.NoMode = "1234"
		e.Say(p, "", "", "roger, negative transponder, identified by position")
	}
	if !e.hasMode(p, "1") {
		p.M1 = ""
	}
	p.M4 = p.M4 && e.hasMode(p, "4")
	if !e.hasMode(p, "3") {
		p.Code, p.CodeV, p.CodeBy, p.XP = "", false, e.Org(p), model.XPDR{Ided: true}
	}
}

// CheckModes checks the military modes that SRS reads in the cockpit.
func (e *Transponder) CheckModes(p *model.Pilot, o *traffic.Track) {
	if _, read := model.ModesOf(o.Type); !read || p.Svc != station.Military {
		return
	}
	switch {
	case p.M4 && !e.XPM4:
		e.Say(p, "", "", "mode 4 not observed, check mode 4")
	case p.M1 != "" && e.XPM1 < 0:
		e.Say(p, "", "", "mode 1 not observed, mode 1 code %s", p.M1)
	case p.M1 != "" && fmt.Sprintf("%02d", e.XPM1) != p.M1:
		e.Say(p, "", "", "confirm mode 1 code %s, I read %02d", p.M1, e.XPM1)
	}
	p.M1, p.M4 = "", false // only one remark per agency
}

// SetModes receives modes 1 and 4 as read by SRS (mode 1 negative if it is off).
func (e *Transponder) SetModes(m1 int, m4 bool) { e.XPM1, e.XPM4 = m1, m4 }
