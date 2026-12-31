package app

import (
	"fmt"
	"log"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/atc"
)

func (a *App) onPresets(m dcs.ExportMsg) {
	if a.cfg.Source != "dcs" || m.Type == "" || atc.NoPresets[m.Type] || !atc.GoodPresets(m.Ch) {
		return
	}
	b := &a.presets
	if b.Types == nil {
		b.Types = map[string][][]float64{}
	}
	b.At, b.Busy = time.Now(), m.Av
	if m.Own == nil || !*m.Own {
		b.Types[m.Type] = m.Ch
	} else {
		b.Own, b.Type, b.Src = m.Ch, m.Type, "mission"
		if m.Dtc != "" && m.File != "" {
			if a.dtcKey != m.File+"\n"+m.Dtc {
				a.dtcKey, a.dtcCh = m.File+"\n"+m.Dtc, atc.DtcPresets(m.File, m.Type, strings.Split(m.Dtc, "|"))
			}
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
		a.presets = atc.PresetBook{Logged: a.presets.Logged}
		a.setBook()
	}
}
