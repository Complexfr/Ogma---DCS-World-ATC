package atc

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"

	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Transponder of each aircraft: modes present and, with *, settings that SRS reads
// in the cockpit. Aircraft marked *: taken from the SRS scripts. The others:
// equipment of the real aircraft. "-": no code to set, including Soviet aircraft,
// whose IFF does not have modes 1 to 4.
var PlaneModes = func() (l []planeMode) {
	for _, s := range strings.Split(strings.TrimSpace(`
1234*: FA-18, EA-18G, F-15E, F-4E, M-2000, Mirage-F1, AH-64, F-16, A-10C, F-14
134*: C-101, F-100D, F-5E, JF-17, MB-339, SA342, UH-1H
34*: AJS37
123*: VSN_F104C
1234: AV8B, C-130J, CH-47, OH58D, UH-60, MH-60, SH-60, F-15C, A-10A, VSN_F4, T-45
123: F-104G, F-86F, A-4E, OH-6A, AH-6J, MH-6J, Hercules
3: MiG-29G, A-29B, Hawk, PUCARA, SK-60, SK60
-: MiG-15, MiG-19, MiG-21, MiG-29, Su-, J-11, Ka-50, Mi-8, Mi-24, L-39, Yak-52, Christen, P-47, P-51, TF-51, F4U, Bf-109, FW-190, Spitfire, Mosquito, La-7, I-16
`), "\n") {
		m, types, _ := strings.Cut(s, ": ")
		for _, t := range strings.Split(types, ", ") {
			l = append(l, planeMode{strings.ToUpper(t), strings.Trim(m, "*-"), strings.HasSuffix(m, "*")})
		}
	}
	// The most specific name first: MiG-29G before MiG-29.
	slices.SortStableFunc(l, func(a, b planeMode) int { return len(b.Key) - len(a.Key) })
	return
}()

type planeMode struct {
	Key, modes string
	read       bool
}

// ModesOf gives the modes of an aircraft. Unknown type: mode 3 only, the most common.
func ModesOf(typ string) (modes string, read bool) {
	u := strings.ToUpper(typ)
	for _, x := range PlaneModes {
		if strings.HasPrefix(u, x.Key) {
			return x.modes, x.read
		}
	}
	return "3", false
}

// hasMode tells whether the pilot's aircraft can set a mode, barring a reported failure.
func (e *Engine) hasMode(p *Pilot, m string) bool {
	modes := "3"
	if o := e.track(p); o != nil {
		modes, _ = ModesOf(o.Type)
	}
	return strings.Contains(modes, m) && !strings.Contains(p.NoMode, m)
}

// noXP: neither code nor ident possible, because of the era or the aircraft.
func (e *Engine) noXP(p *Pilot) bool { return e.Zone(p).Old || !e.hasMode(p, "3") }

// Org names the agency tracking the pilot. Ground, tower and approach of an
// airfield count as one: they share the same code.
func (e *Engine) Org(p *Pilot) string {
	if station.EnRoute(p.Svc) {
		return e.Zone(p).Station(p.Svc)
	}
	return e.F.Name
}

// milModes adds the military modes: 1 (mission, two digits), 2 (aircraft, set on
// the ground) and 4 (encrypted, no code). Empty for an aircraft that has none.
func (e *Engine) milModes(p *Pilot, ground bool) string {
	s := ""
	if p.M1 = ""; e.hasMode(p, "1") {
		p.M1 = fmt.Sprintf("%d%d", 1+rand.Intn(7), rand.Intn(4))
		s += ", mode 1 code " + p.M1
	}
	if ground && e.hasMode(p, "2") {
		s += ", mode 2 code " + newSquawk()
	}
	if p.M4 = e.hasMode(p, "4"); p.M4 {
		s += ", mode 4 on"
	}
	return s
}

// groundCode gives the code on the ground, once per airfield. Approach keeps it.
func (e *Engine) groundCode(p *Pilot) string {
	if p.Code != "" && p.CodeBy == e.Org(p) || e.noXP(p) {
		return ""
	}
	p.Code, p.CodeV, p.CodeBy = p.squawk(), false, e.Org(p)
	return "squawk " + p.Code + ", "
}

var (
	reModeOnly = phrase.RegexpMust(`\b(?:only (?:have |got )?mode ([1-4])|mode ([1-4]) only)\b`)
	reModeOut  = phrase.RegexpMust(`\bmode ([1-4])\b`)
	reModeSaid = phrase.RegexpMust(`\bmode [1-4]( code \d+)?( \d{2}\b)?`)
)

// modeOut remembers what the pilot says they do not have, and ATC no longer asks for it.
func (e *Engine) modeOut(p *Pilot, q nlu.Parsed) {
	if m := reModeOnly.FindStringSubmatch(q.Norm); m != nil {
		keep := m[1] + m[2]
		p.NoMode = strings.ReplaceAll("1234", keep, "")
		e.say(p, "", "", "roger, mode %s only", keep)
	} else if m := reModeOut.FindStringSubmatch(q.Norm); m != nil && m[1] != "3" {
		p.NoMode += m[1]
		e.say(p, "", "", "roger, negative mode %s", m[1])
	} else {
		p.NoMode = "1234"
		e.say(p, "", "", "roger, negative transponder, identified by position")
	}
	if !e.hasMode(p, "1") {
		p.M1 = ""
	}
	p.M4 = p.M4 && e.hasMode(p, "4")
	if !e.hasMode(p, "3") {
		p.Code, p.CodeV, p.CodeBy, p.XP = "", false, e.Org(p), XPDR{Ided: true}
	}
}

// checkModes checks the military modes that SRS reads in the cockpit.
func (e *Engine) checkModes(p *Pilot, o *traffic.Track) {
	if _, read := ModesOf(o.Type); !read || p.Svc != station.Military {
		return
	}
	switch {
	case p.M4 && !e.XPM4:
		e.say(p, "", "", "mode 4 not observed, check mode 4")
	case p.M1 != "" && e.XPM1 < 0:
		e.say(p, "", "", "mode 1 not observed, mode 1 code %s", p.M1)
	case p.M1 != "" && fmt.Sprintf("%02d", e.XPM1) != p.M1:
		e.say(p, "", "", "confirm mode 1 code %s, I read %02d", p.M1, e.XPM1)
	}
	p.M1, p.M4 = "", false // only one remark per agency
}

// SetModes receives modes 1 and 4 as read by SRS (mode 1 negative if it is off).
func (e *Engine) SetModes(m1 int, m4 bool) { e.XPM1, e.XPM4 = m1, m4 }

// squawk draws a code this pilot has not had recently.
func (p *Pilot) squawk() string {
	for {
		s := newSquawk()
		if slices.Contains(p.codes, s) {
			continue
		}
		if p.codes = append(p.codes, s); len(p.codes) > 30 {
			p.codes = p.codes[1:]
		}
		return s
	}
}
