package srs

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/domain/traffic"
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

	LinkBeat = 5 * time.Second  // a sign of life, even without an aircraft
	LinkDead = 22 * time.Second // beyond this, the other Ogma no longer responds
	linkWait = 3 * time.Second  // let the others make themselves known
)

// Mate is another Ogma on the same server.
type Mate struct {
	Guid, Role, Typ, Pilot, ID string
	Ver                        string // "0.34.3"; empty before that version
	Claim                      bool   // asks for control because of its version, with no person controlling
	Pos                        map[string]float64
	Plans                      string // filed flight plans, encoded
	Side                       string
	Agl                        float64 // height, negative if unknown
	Seen                       time.Time
}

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

// Before tells whether this Ogma is older than version v.
func (m Mate) Before(v string) bool {
	return online.Newer(v, "0.0.0") && (m.Ver == "" || online.Newer(v, m.Ver))
}

// ogma tells whether this connection belongs to an Ogma, not to a player.
func (p *Peer) ogma() bool {
	return p.RadioInfo != nil && (strings.HasPrefix(p.RadioInfo.Unit, oldTag+"-") || p.old())
}

// old recognises an Ogma too old to share control.
func (p *Peer) old() bool {
	return p.RadioInfo != nil && p.RadioInfo.Unit == oldTag && strings.HasPrefix(p.Name, "Ogma ATC")
}

// Mates returns the other live Ogmas, and tells whether an old version is controlling.
func (n *Net) Mates(now time.Time) (l []Mate, old bool) {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	for g, p := range n.Clients {
		if n.mine(g) {
			continue
		}
		old = old || p.old()
		if m, ok := parseMate(p); ok && now.Sub(n.seen[g]) < LinkDead {
			m.Seen = n.seen[g]
			l = append(l, m)
		}
	}
	slices.SortFunc(l, func(a, b Mate) int { return strings.Compare(a.Guid, b.Guid) })
	return
}

// Tell announces our state and our aircraft's position (nil: no aircraft).
func (n *Net) Tell(text string, own *traffic.Obs, now time.Time) {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	c := n.link
	if c == nil || !c.ready || c.closed {
		return
	}
	moved := false
	pos := map[string]float64{"lat": 0, "lng": 0, "alt": 0}
	if own != nil {
		pos = map[string]float64{"lat": own.Lat, "lng": own.Lon, "alt": own.AltM}
		moved = true
	}
	switch {
	case text != c.text:
		c.text, c.pos = text, pos
		c.send(msgRadio)
	case moved || now.Sub(c.beatAt) > LinkBeat:
		c.pos = pos
		c.beat = (c.beat + 1) % 10 // always changes: the server only relays what changes
		c.send(msgUpdate)
	default:
		return
	}
	c.beatAt = now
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
	// An older Ogma may have defects fixed since: the most recent one asks for
	// control, as a person would, which the older one knows how to yield to. An Ogma
	// where a person or the game host controls keeps it.
	stale, led := false, false
	for _, m := range l {
		if !m.Before(v.Ver) {
			led = led || m.Role == RoleATC || m.Role == roleHost || m.Role == roleWant && (!m.Claim || m.Guid < me || online.Newer(m.Ver, v.Ver))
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
	v.Claim = ready && stale && !led && v.Role != RoleATC && !v.Want && !v.Host
	want := v.Want || v.Claim
	mine := RoleBusy
	if ready {
		mine = RoleReady
		if v.Host {
			mine = roleHost
		}
		if want {
			mine = roleWant
		}
	}
	// A person who controls comes before the game host, and the host before the others.
	asked := slices.ContainsFunc(l, func(m Mate) bool {
		if m.Claim && (v.Want || v.Host || v.Role == RoleATC && !online.Newer(m.Ver, v.Ver)) {
			return false // a version request does not override a person, the host, or an equal that is controlling
		}
		return m.Role == roleWant && (!want || m.Guid < me) || m.Role == roleHost && !want && (!v.Host || m.Guid < me)
	})
	i := slices.IndexFunc(l, func(m Mate) bool { return m.Role == RoleATC })
	if v.Role == RoleATC {
		// Two at once: the first in identifier order keeps control. A person who wants to
		// control comes before an Ogma on its own.
		if ready && (i < 0 || me < l[i].Guid) && (v.Want || !asked) {
			return
		}
		if !v.Want && !v.Host && i >= 0 && l[i].Before(v.Ver) && !v.firm[l[i].Guid] {
			mine, v.Claim = roleWant, true
		}
		v.Role, v.since = mine, now
		return
	}
	v.Role, v.Old = mine, false
	switch {
	case i >= 0:
		v.Lead, v.since = l[i].Name(), now
	case old:
		v.Old, v.Lead, v.since = true, "", now
	case asked:
		v.since = now
	case want || v.Host:
		took = now.Sub(v.since) >= linkWait
	case !ready || slices.ContainsFunc(l, func(m Mate) bool { return m.Role == RoleReady && m.Guid < me }):
		// Another one comes before us. It has time to declare itself, no more.
		if ready && now.Sub(v.since) > 3*linkWait {
			took = true
		}
	case now.Sub(v.since) >= linkWait:
		took = true
	}
	if took {
		relay = v.Lead != ""
		v.Role, v.Lead = RoleATC, ""
	}
	return
}

func (m Mate) Name() string {
	if m.Pilot != "" {
		return m.Pilot
	}
	return "un autre joueur"
}

func (n *Net) Linked() bool {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	return n.link != nil && n.link.ready
}

func (n *Net) LinkGuid() string { return n.link.guid }
