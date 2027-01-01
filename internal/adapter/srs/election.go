package srs

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/config"
)

// Link between several Ogmas: they find each other on the SRS server, with no
// other setting. Only one controls; the others wait, send it their aircraft's
// position and take over if it disappears.
//
// Each Ogma keeps a connection without a radio on the server: its "unit" field
// gives the Ogma's state, and its position is that of the Ogma's aircraft.

const (
	linkTag = "Ogma-lien" // start of the "unit" field of the link connection
	atcTag  = "Ogma-voix" // connections that carry the ATC voice
	oldTag  = "Ogma"      // versions without the link, before 0.22.0

	RoleATC   = "atc"    // controls
	RoleReady = "pret"   // can take over
	roleWant  = "veut"   // a human controller is here: it asks for control
	roleHost  = "hote"   // the game runs here: this Ogma can command the AI aircraft
	RoleBusy  = "attend" // voices or speech recognition not loaded yet

)

func LinkText(ver, role, typ, pilot, id string) string {
	l := []string{linkTag, ver, role, typ, pilot, id}
	for i := range l {
		l[i] = strings.Map(func(r rune) rune {
			if r == '|' || r < ' ' {
				return ' '
			}
			return r
		}, l[i])
		if r := []rune(l[i]); len(r) > 48 {
			l[i] = string(r[:48])
		}
	}
	return strings.Join(l, "|")
}

// linkHeli follows the flight plans when the aircraft is a helicopter according to DCS. An
// older Ogma does not read that far.
const linkHeli = "heli"

// LinkMore adds to LinkText what not every Ogma sends.
func LinkMore(text, plans string, heli bool) string {
	switch {
	case heli:
		return text + "|" + plans + "|" + linkHeli
	case plans != "":
		return text + "|" + plans
	}
	return text
}

func parseMate(p *Peer) (m Mate, ok bool) {
	if p == nil || p.RadioInfo == nil {
		return m, false
	}
	l := strings.Split(p.RadioInfo.Unit, "|")
	if len(l) < 6 || l[0] != linkTag {
		return m, false
	}
	m = Mate{Guid: p.ClientGuid, Role: l[2], Typ: l[3], Pilot: l[4], ID: l[5], Pos: p.Pos, Agl: -1}
	m.Ver, m.Claim = VerOf(l[1])
	if len(l) > 6 {
		m.Plans = l[6]
	}
	m.Heli = len(l) > 7 && l[7] == linkHeli
	return m, true
}

// VerOf keeps a valid version number. Before 0.34.3, nothing was announced. A "+"
// means that this Ogma asks for control because of its version.
func VerOf(s string) (ver string, claim bool) {
	if s, claim = strings.CutSuffix(s, "+"); !online.Newer(s, "0.0.0") {
		return "", false
	}
	return s, claim
}

// Tag announces our version.
func (v *Election) Tag() string {
	if v.Claim {
		return online.Version + "+"
	}
	return online.Version
}

// Election decides who controls among the Ogmas on one server.
type Election struct {
	Role  string          // "": not connected yet
	Lead  string          // who controls, when it is not us
	Old   bool            // an old version is already controlling
	since time.Time       // start of the current wait
	Want  bool            // a person holds a position here
	Host  bool            // the game runs on this PC, and its AI aircraft obey
	Ver   string          // our version; empty: do not compare
	Claim bool            // we are asking an older Ogma for control
	firm  map[string]bool // older ones that keep control: a person or the host controls there
}

// Step advances the election. took is true when we take control, relay when it is
// in place of an Ogma that disappeared.
func (v *Election) Step(me string, on, ready bool, l []Mate, old bool, now time.Time) (took, relay bool) {
	if !on {
		v.Role, v.since = "", time.Time{}
		return
	}
	if v.since.IsZero() {
		v.since = now
	}
	mine := v.waiting(ready, v.outdated(me, l))
	asked := slices.ContainsFunc(l, func(m Mate) bool { return v.asks(me, m) })
	var lead *Mate // who controls, other than us
	if i := slices.IndexFunc(l, func(m Mate) bool { return m.Role == RoleATC }); i >= 0 {
		lead = &l[i]
	}
	if v.Role == RoleATC {
		// Two at once: the first in identifier order keeps control. A person who wants to
		// control comes before an Ogma on its own.
		first := lead == nil || me < lead.Guid
		if !ready || !first || !v.Want && asked {
			v.release(mine, lead, now)
		}
		return
	}
	v.Role, v.Old = mine, false
	switch {
	case lead != nil:
		v.Lead, v.since = lead.Name(), now
	case old:
		v.Old, v.Lead, v.since = true, "", now
	case asked:
		v.since = now
	case v.ourTurn(me, ready, l, now):
		took, relay = true, v.Lead != ""
		v.Role, v.Lead = RoleATC, ""
	}
	return
}

// outdated tells whether an older Ogma should give us control. An older Ogma may have
// defects fixed since: the most recent one asks for control, as a person would, which the
// older one knows how to yield to. An Ogma where a person or the game host controls keeps
// it.
func (v *Election) outdated(me string, l []Mate) bool {
	stale, led := false, false
	for _, m := range l {
		if !m.Before(v.Ver) {
			led = led || v.leads(me, m)
			continue
		}
		switch m.Role {
		case roleWant, roleHost:
			if v.firm == nil {
				v.firm = map[string]bool{}
			}
			if !m.Claim {
				v.firm[m.Guid] = true
			}
		case RoleReady, RoleBusy:
			delete(v.firm, m.Guid)
		}
		stale = stale || m.Role == RoleATC || m.Role == RoleReady
		led = led || v.firm[m.Guid]
	}
	return stale && !led
}

// leads tells whether an Ogma at least as recent as ours controls, or will before us.
func (v *Election) leads(me string, m Mate) bool {
	return m.Role == RoleATC || m.Role == roleHost || m.Role == roleWant && (!m.Claim || m.Guid < me || online.Newer(m.Ver, v.Ver))
}

// waiting gives our role as long as we do not control, and claims control from an
// outdated Ogma.
func (v *Election) waiting(ready, outdated bool) string {
	v.Claim = ready && outdated && v.Role != RoleATC && !v.Want && !v.Host
	switch {
	case !ready:
		return RoleBusy
	case v.Want || v.Claim:
		return roleWant
	case v.Host:
		return roleHost
	}
	return RoleReady
}

// asks tells whether another Ogma asks for control and comes before us. A person who
// controls comes before the game host, and the host before the others.
func (v *Election) asks(me string, m Mate) bool {
	if m.Claim && (v.Want || v.Host || v.Role == RoleATC && !online.Newer(m.Ver, v.Ver)) {
		return false // a version request does not override a person, the host, or an equal that is controlling
	}
	want := v.Want || v.Claim
	return m.Role == roleWant && (!want || m.Guid < me) || m.Role == roleHost && !want && (!v.Host || m.Guid < me)
}

// release gives up control. mine is our new role, unless an older Ogma took over.
func (v *Election) release(mine string, lead *Mate, now time.Time) {
	if !v.Want && !v.Host && lead != nil && lead.Before(v.Ver) && !v.firm[lead.Guid] {
		mine, v.Claim = roleWant, true
	}
	v.Role, v.since = mine, now
}

// ourTurn tells whether to take control, when nobody has it or asks for it.
func (v *Election) ourTurn(me string, ready bool, l []Mate, now time.Time) bool {
	wait := now.Sub(v.since)
	switch {
	case v.Want || v.Claim || v.Host:
		return wait >= config.Srs.LinkWait
	case !ready:
		return false
	case slices.ContainsFunc(l, func(m Mate) bool { return m.Role == RoleReady && m.Guid < me }):
		return wait > 3*config.Srs.LinkWait // Another one comes before us. It has time to declare itself, no more.
	}
	return wait >= config.Srs.LinkWait
}
