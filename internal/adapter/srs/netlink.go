package srs

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/traffic"
)

// GroupUnits copies the state announced by the Ogmas in group mode.
func (n *Net) GroupUnits() (unit map[string]string, seen map[string]time.Time) {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	unit, seen = map[string]string{}, map[string]time.Time{}
	for g, p := range n.Clients {
		if !n.mine(g) && p.RadioInfo != nil && strings.HasPrefix(p.RadioInfo.Unit, GroupTag+"|") {
			unit[g], seen[g] = p.RadioInfo.Unit, n.seen[g]
		}
	}
	return
}

// Post replaces the text of the link connection.
func (n *Net) Post(text func(guid string) string) bool {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	c := n.link
	if c == nil || !c.ready || c.closed {
		return false
	}
	c.text = text(c.guid)
	c.send(msgRadio)
	return true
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
		if m, ok := parseMate(p); ok && now.Sub(n.seen[g]) < config.Srs.LinkDead {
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
	case moved || now.Sub(c.beatAt) > config.Srs.LinkBeat:
		c.pos = pos
		c.beat = (c.beat + 1) % 10 // always changes: the server only relays what changes
		c.send(msgUpdate)
	default:
		return
	}
	c.beatAt = now
}

func (n *Net) Linked() bool {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	return n.link != nil && n.link.ready
}

func (n *Net) LinkGuid() string { return n.link.guid }
