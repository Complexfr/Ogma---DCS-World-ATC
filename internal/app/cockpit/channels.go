package cockpit

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc/desk"
)

// Channels follows the preset channels of the aircraft.
type Channels struct {
	*core.Base

	dtcKey string
	dtcCh  [][]float64
}

// OnPresets receives the channels of an aircraft (takes the lock, but not while it
// reads the mission file).
func (a *Channels) OnPresets(m dcs.ExportMsg) {
	if m.Type == "" || !aircraft.Of(m.Type).Channels || !desk.GoodPresets(m.Ch) {
		return
	}
	own := m.Own != nil && *m.Own
	dtc := m.Type + "\n" + m.File + "\n" + m.Dtc
	if own && m.Dtc != "" && m.File != "" {
		if st, err := os.Stat(m.File); err == nil { // DCS reuses the same name for another mission
			dtc += "\n" + st.ModTime().String()
		}
	}
	if own && m.Dtc != "" && m.File != "" && core.Locked(a.State, func() bool { return a.Cfg.Source == "dcs" && a.dtcKey != dtc }) {
		ch := desk.DtcPresets(dcs.Cartridges(m.File), m.Type, strings.Split(m.Dtc, "|"))
		a.Under(func() { a.dtcKey, a.dtcCh = dtc, ch })
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if a.Cfg.Source != "dcs" {
		return
	}
	b := &a.Presets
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
	a.SetBook()
}

// SetBook gives the channels to control, or removes them if the option is off.
func (a *Channels) SetBook() {
	a.E.Presets = nil
	if a.Cfg.Presets && a.Cfg.Source == "dcs" && !a.Presets.At.IsZero() {
		a.E.Presets = &a.Presets
		a.E.DealChannels()
	}
}

func (a *Channels) StalePresets(now time.Time) {
	if !a.Presets.At.IsZero() && now.Sub(a.Presets.At) > config.Dcs.MissionFresh {
		a.Presets = desk.PresetBook{Logged: a.Presets.Logged}
		a.SetBook()
	}
}
