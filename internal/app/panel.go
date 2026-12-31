package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/store"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/station"
)

func (a *App) panelTick(now time.Time) {
	s := &a.panel
	if !s.Dirty.IsZero() && now.Sub(s.Dirty) > 2*time.Second {
		s.Dirty = time.Time{}
		b, _ := json.Marshal(s)
		store.ReplaceFile(s.File, b)
	}
	if !a.overlayLive() {
		return
	}
	size := dcs.PanelSizes[a.cfg.SubsSize]
	// The 0: the window stays closed when DCS starts, the shortcut opens it.
	msg := fmt.Sprintf("W\t%s\t%d\t%d\t%d\t0\t%s\n", a.cfg.Panel, size, s.X, s.Y, a.subTr("Ogma est fermé."))
	if a.cfg.Panel != "" {
		msg += strings.Join(a.panelBody(now), "\n")
	}
	if msg == s.Sent && now.Sub(s.At) < 3*time.Second {
		return
	}
	s.Sent, s.At = msg, now
	dcs.ToOverlay(msg)
}

// panelBody writes the window's lines: a colour letter, then the text; or B,
// width, order, phrase and label of a button (lock held).
func (a *App) panelBody(now time.Time) (l []string) {
	clean := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")
	line := func(c, s string, most int) {
		w := dcs.Wrap(clean.Replace(s), dcs.PanelCols)
		for i, x := range w[:min(len(w), most)] {
			if i == most-1 && len(w) > most {
				x += " …"
			}
			l = append(l, c+x)
		}
	}
	p := a.own()
	tuned, on := a.tuned()
	if on {
		var st []string
		for _, f := range tuned {
			for _, h := range a.e.Listeners([]float64{f}) {
				if s := fmt.Sprintf("%s  %.3f", a.e.HeardName(h), f); !slices.Contains(st, s) {
					st = append(st, s)
				}
			}
		}
		if len(st) == 0 {
			line("r", a.subTr("Aucune station sur ta fréquence"), 1)
		}
		for _, s := range st[:min(len(st), 2)] {
			line("a", s, 1)
		}
	} else {
		svc := p.Svc
		if svc == "" {
			svc = station.Tower
		}
		line("a", a.e.Shown(p, svc), 1)
	}
	var them, me string
	for i := len(a.log) - 1; i >= 0 && i > len(a.log)-40 && them == ""; i-- {
		switch x := a.log[i]; {
		case x.Who == "atc":
			them = x.Text
		case x.Who == "moi" && me == "":
			me = x.Text
		}
	}
	if me != "" {
		line("d", "« "+me+" »", 2)
	}
	if them != "" {
		line("w", them, 6)
	}
	h := model.Hint{}
	if !a.follower() { // otherwise a friend's Ogma holds the situation
		h = a.e.Coach.Hint(p)
	}
	if h.Why != "" {
		line("g", a.subTr(h.Why), 2)
	}
	if a.e.Slotted(p) {
		line("d", a.subTr("Créneau")+" "+a.e.Clock(p.Slot.At).Format("15:04"), 1)
	}
	f := a.lookF()
	line("a", a.lookName(), 1)
	var fr []string
	for _, x := range []struct {
		n string
		l []float64
	}{{"Sol", f.Freqs(station.Ground)}, {"Tour", f.Freqs(station.Tower)}, {"Approche", f.Freqs(station.Approach)}, {"ATIS", f.AtisFreqs()}} {
		if len(x.l) > 0 {
			fr = append(fr, fmt.Sprintf("%s %.3f", a.subTr(x.n), x.l[0]))
		}
	}
	for i := 0; i < len(fr); i += 2 {
		line("d", strings.Join(fr[i:min(i+2, len(fr))], " · "), 1)
	}
	if now.Sub(a.panel.Noted) < 6*time.Second {
		line("g", a.subTr("Défaut noté."), 1)
	}

	n := 0
	button := func(wide int, id, say, label string) {
		if r := []rune(clean.Replace(label)); n < dcs.PanelButtons {
			if most := dcs.PanelCols / (2 - wide); len(r) > most {
				r = append(r[:most-1], '…')
			}
			l = append(l, fmt.Sprintf("B%d\t%s\t%s\t%s", wide, id, clean.Replace(say), string(r)))
			n++
		}
	}
	if h.Say != "" {
		button(1, "say", h.Say, h.Say)
	}
	for _, s := range a.panelAsks(p) {
		x := p.Callsign + ", " + s
		if a.e.French {
			x = p.Callsign + ", " + dcs.PanelFr[s]
		}
		label := strings.TrimPrefix(x, p.Callsign+", ")
		if r := []rune(label); len(r) > 0 {
			label = strings.ToUpper(string(r[:1])) + string(r[1:])
		}
		button(0, "say", x, label)
	}
	button(1, "defaut", "", a.subTr("Signaler un défaut"))
	return
}

// panelAsks are the common requests, depending on the situation.
func (a *App) panelAsks(p *model.Pilot) []string {
	o := a.e.Tr.Own
	switch {
	case p.Confirm != nil:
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

// panelClick handles a button clicked in DCS.
func (a *App) panelClick(id, say string) {
	switch say = strings.Join(strings.Fields(say), " "); {
	case id == "say" && say != "" && len(say) < 400:
		a.hear(say, "fenêtre dans DCS")
	case id == "defaut":
		a.mu.Lock()
		defer a.mu.Unlock()
		if err := a.noteDefect("", false); err != nil {
			a.logLine("info", "Défaut non enregistré : "+err.Error()+".", "")
			return
		}
		a.panel.Noted = time.Now()
		a.logLine("info", "Défaut noté.", "")
	}
}

// setWithDCS applies the "Start Ogma with DCS" checkbox (lock held).
func (a *App) setWithDCS() (err error) {
	for _, d := range dcs.DcsProfiles() {
		if dcs.HookInstalled(d) || !a.cfg.WithDCS {
			if e := dcs.WriteStart(d, a.cfg.WithDCS); e != nil {
				err = e
			}
		}
	}
	return
}
