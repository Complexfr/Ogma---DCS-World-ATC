package app

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/atc/desk"
)

// onPresets receives the channels of an aircraft (takes the lock, but not while it
// reads the mission file).
func (a *App) onPresets(m dcs.ExportMsg) {
	if m.Type == "" || desk.NoPresets[m.Type] || !desk.GoodPresets(m.Ch) {
		return
	}
	own := m.Own != nil && *m.Own
	dtc := m.Type + "\n" + m.File + "\n" + m.Dtc
	if own && m.Dtc != "" && m.File != "" {
		if st, err := os.Stat(m.File); err == nil { // DCS reuses the same name for another mission
			dtc += "\n" + st.ModTime().String()
		}
	}
	if own && m.Dtc != "" && m.File != "" && locked(a, func() bool { return a.cfg.Source == "dcs" && a.dtcKey != dtc }) {
		ch := desk.DtcPresets(dcs.Cartridges(m.File), m.Type, strings.Split(m.Dtc, "|"))
		a.under(func() { a.dtcKey, a.dtcCh = dtc, ch })
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.Source != "dcs" {
		return
	}
	b := &a.presets
	if b.Types == nil {
		b.Types = map[string][][]float64{}
	}
	b.At, b.Busy = time.Now(), m.Av
	if !own {
		b.Types[m.Type] = m.Ch
	} else {
		b.Own, b.Type, b.Src = m.Ch, m.Type, "mission"
		if m.Dtc != "" && m.File != "" {
			if a.dtcCh != nil {
				b.Own, b.Src = a.dtcCh, "cartouche DTC"
			}
		}
		if s := fmt.Sprint(b.Type, " ", b.Src, " ", b.Own); s != b.Logged {
			b.Logged = s
			log.Printf("Presets: %s", s)
		}
	}
	a.setBook()
}

// setBook gives the channels to control, or removes them if the option is off.
func (a *App) setBook() {
	a.e.Presets = nil
	if a.cfg.Presets && a.cfg.Source == "dcs" && !a.presets.At.IsZero() {
		a.e.Presets = &a.presets
		a.e.DealChannels()
	}
}

func (a *App) stalePresets(now time.Time) {
	if !a.presets.At.IsZero() && now.Sub(a.presets.At) > 15*time.Second {
		a.presets = desk.PresetBook{Logged: a.presets.Logged}
		a.setBook()
	}
}
