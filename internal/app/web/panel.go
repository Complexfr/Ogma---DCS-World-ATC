// Package web shows Ogma in the game window and on a phone.
package web

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/store"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/voices"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// Panel draws the window in the game.
type Panel struct {
	*core.Base
	Defects *logs.Defects
	Field   *cockpit.Field
	Rights  *cockpit.Rights
	Voices  *voices.Voices

	Window dcs.PanelState // window in DCS
}

func (a *Panel) PanelTick(now time.Time) {
	s := &a.Window
	if !s.Dirty.IsZero() && now.Sub(s.Dirty) > config.Panel.Settle {
		s.Dirty = time.Time{}
		b, _ := json.Marshal(s)
		store.ReplaceFile(s.File, b)
	}
	if !a.OverlayLive() {
		return
	}
	size := dcs.PanelSizes[a.Cfg.SubsSize]
	// The 0: the window stays closed when DCS starts, the shortcut opens it.
	msg := fmt.Sprintf("W\t%s\t%d\t%d\t%d\t0\t%s\n", a.Cfg.Panel, size, s.X, s.Y, a.SubTr("Ogma est fermé."))
	if a.Cfg.Panel != "" {
		msg += strings.Join(a.PanelBody(now), "\n")
	}
	if msg == s.Sent && now.Sub(s.At) < config.Panel.Every {
		return
	}
	s.Sent, s.At = msg, now
	dcs.ToOverlay(msg)
}

// PanelBody writes the window's lines: a colour letter, then the text; or B,
// width, order, phrase and label of a button (lock held).
func (a *Panel) PanelBody(now time.Time) []string {
	g, p := &panelPage{}, a.Own()
	a.listening(g, p)
	if s, _ := a.Rights.Sight(now); s.Title != "" {
		c := cmp.Or(map[string]string{"all": "g", "friends": "b", "others": "v", "none": "r"}[s.Level], "a")
		g.line(c, a.SubTr(s.Brief), 1)
		g.line(c, a.SubTr(s.Title), 1)
	}
	a.lastSaid(g)
	h := model.Hint{}
	if !a.Follower() { // otherwise a friend's Ogma holds the situation
		h = a.E.Coach.Hint(p)
	}
	if h.Why != "" {
		g.line("g", a.SubTr(h.Why), 2)
	}
	if a.E.Slotted(p) {
		g.line("d", a.SubTr("Créneau")+" "+a.E.Clock(p.Slot.At).Format("15:04"), 1)
	}
	a.lookedUp(g)
	if now.Sub(a.Window.Noted) < config.Panel.NoteFor {
		g.line("g", a.SubTr("Défaut noté."), 1)
	}

	if h.Say != "" {
		g.button(1, "say", h.Say, h.Say)
	}
	for _, s := range a.PanelAsks(p) {
		x := p.Callsign + ", " + s
		if a.E.French {
			x = p.Callsign + ", " + dcs.PanelFr[s]
		}
		label := strings.TrimPrefix(x, p.Callsign+", ")
		if r := []rune(label); len(r) > 0 {
			label = strings.ToUpper(string(r[:1])) + string(r[1:])
		}
		g.button(0, "say", x, label)
	}
	g.button(1, "defaut", "", a.SubTr("Signaler un défaut"))
	return g.lines
}

// listening names the stations that hear the pilot (lock held).
func (a *Panel) listening(g *panelPage, p *model.Pilot) {
	tuned, on := a.Tuned()
	if !on {
		svc := p.Svc
		if svc == "" {
			svc = station.Tower
		}
		g.line("a", a.E.Shown(p, svc), 1)
		return
	}
	var st []string
	for _, f := range tuned {
		for _, h := range a.E.Listeners([]float64{f}) {
			if s := fmt.Sprintf("%s  %.3f", a.E.HeardName(h), f); !slices.Contains(st, s) {
				st = append(st, s)
			}
		}
	}
	if z := geo.SelfAnnounce(a.E.F.Map, tuned); z != nil {
		st = append(st, fmt.Sprintf("%s  %.3f", a.SubTr(core.SelfAnnounce), z.FreqA[0]))
	}
	if len(st) == 0 {
		g.line("r", a.SubTr("Aucune station sur ta fréquence"), 1)
	}
	for _, s := range st[:min(len(st), 2)] {
		g.line("a", s, 1)
	}
}

// lastSaid shows the last message of ATC, and what the pilot said after it (lock held).
func (a *Panel) lastSaid(g *panelPage) {
	var them, me string
	for i := len(a.Log) - 1; i >= 0 && i > len(a.Log)-40 && them == ""; i-- {
		switch x := a.Log[i]; {
		case x.Who == "atc":
			them = x.Text
		case x.Who == "moi" && me == "":
			me = x.Text
		}
	}
	if me != "" {
		g.line("d", "« "+me+" »", 2)
	}
	if them != "" {
		g.line("w", them, 6)
	}
}

// lookedUp gives the frequencies of the airfield looked up (lock held).
func (a *Panel) lookedUp(g *panelPage) {
	f := a.Field.LookF()
	g.line("a", a.Field.LookName(), 1)
	var fr []string
	for _, x := range []struct {
		n string
		l []float64
	}{{"Sol", f.Freqs(station.Ground)}, {"Tour", f.Freqs(station.Tower)}, {"Approche", f.Freqs(station.Approach)}, {"ATIS", f.AtisFreqs()}} {
		if len(x.l) > 0 {
			fr = append(fr, fmt.Sprintf("%s %.3f", a.SubTr(x.n), x.l[0]))
		}
	}
	for i := 0; i < len(fr); i += 2 {
		g.line("d", strings.Join(fr[i:min(i+2, len(fr))], " · "), 1)
	}
}

// PanelAsks are the common requests, depending on the situation.
func (a *Panel) PanelAsks(p *model.Pilot) []string {
	o := a.E.Tr.Own
	switch {
	case p.Asks(a.E.Now()) != nil:
		return []string{"affirm", "negative", "say again", "standby"}
	case o != nil && !o.Ground && (p.Phase == model.PhInbound || p.Phase == model.PhPattern || p.Phase == model.PhCleared):
		return []string{"say again", "say altimeter", "say wind", "going around", "runway in sight", "say runway in use"}
	case o != nil && !o.Ground:
		return []string{"say again", "say altimeter", "inbound for landing", "request vectors to final", "radio check", "say runway in use"}
	case p.Phase == model.PhLineup:
		return []string{"say again", "ready for departure", "say wind", "standby"}
	case p.Phase == model.PhRollout:
		return []string{"say again", "runway vacated", "request taxi to parking", "radio check"}
	case p.Phase == model.PhNew || p.Phase == model.PhStart || p.Phase == model.PhLeft:
		return []string{"say again", "radio check", "request start-up", "request taxi", "say altimeter", "say runway in use"}
	}
	return []string{"say again", "ready for line-up", "say altimeter", "say wind", "request taxi to parking", "radio check"}
}

// PanelClick handles a button clicked in DCS.
func (a *Panel) PanelClick(id, say string) {
	switch say = strings.Join(strings.Fields(say), " "); {
	case id == "say" && say != "" && len(say) < 400:
		a.Voices.Hear(say, "fenêtre dans DCS")
	case id == "defaut":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if err := a.Defects.NoteDefect("", false); err != nil {
			a.LogLine("info", "Défaut non enregistré : "+err.Error()+".", "")
			return
		}
		a.Window.Noted = time.Now()
		a.LogLine("info", "Défaut noté.", "")
	}
}

// SetWithDCS applies the "Start Ogma with DCS" checkbox (lock held).
func (a *Panel) SetWithDCS() (err error) {
	for _, d := range dcs.DcsProfiles() {
		if dcs.HookInstalled(d) || !a.Cfg.WithDCS {
			if e := dcs.WriteStart(d, a.Cfg.WithDCS); e != nil {
				err = e
			}
		}
	}
	return
}
