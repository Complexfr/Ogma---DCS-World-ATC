package core

import (
	"fmt"
	"log"
	"strings"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/srs"
	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// Radios reads the radios of the aircraft.
type Radios struct {
	*State

	Sets           []srs.CockpitRadio
	RadiosAt       time.Time // last time the cockpit radios were read
	radioLog       string
	radioLogAt     time.Time
	RadioSrc       string    // "DCS" or "SRS"
	LuaRadios      time.Time // last radios received from the cockpit
	Raw            [][]float64
	LinkV, Devices int // link version, radio sets that report nothing
	SrsPort        int
	srs            []srs.Profile
	SrsDir         string
	HeardNote      string // why the last message was not received
	HeardAt        time.Time
}

// Cockpit tells whether the aircraft's radios can be read right now.
func (a *Radios) Cockpit() bool {
	return a.Cfg.Source == "dcs" && len(a.Sets) > 0 && time.Since(a.RadiosAt) < config.Dcs.Live
}

// SelfAnnounce is what the window shows for the military self-announce frequency.
const SelfAnnounce = "Auto-info militaire"

// Tuned returns the frequencies you transmit on. on is false when frequency
// checking is off or impossible (lock held).
func (a *Radios) Tuned() (l []float64, on bool) {
	if !a.Cfg.RealFreq {
		return nil, false
	}
	if a.Cockpit() {
		for _, r := range a.Sets {
			if r.On && r.MHz > 1 {
				l = append(l, r.MHz)
			}
		}
		return l, true
	}
	return nil, false // radios unknown: every position hears
}

// LogRadios writes the radios to the log when they change.
func (a *Radios) LogRadios() {
	src, why := a.RadioState()
	s := fmt.Sprintf("%s ; liaison %d ; %s%s", a.Plane, a.LinkV, src, why)
	if src != "" {
		for _, r := range a.Sets {
			s += fmt.Sprintf(" ; %s %.3f lue %t marche %t", r.Name, r.MHz, !r.None, r.On)
		}
		s += fmt.Sprintf(" ; reçu %v", a.Raw)
	}
	if s != a.radioLog && time.Since(a.radioLogAt) > config.Radio.LogEvery {
		a.radioLog, a.radioLogAt = s, time.Now()
		log.Print("radios: ", s)
	}
}

// Profile returns the SRS profile that applies to the aircraft (lock held).
func (a *Radios) SrsProfile() *srs.Profile {
	if !a.Cfg.SrsKeys {
		return nil
	}
	plane := a.Plane
	if a.Cfg.Source != "dcs" {
		plane = ""
	}
	return srs.ProfileFor(a.srs, plane)
}

// WatchSRS reads the SRS settings again when they change.
func (a *Radios) WatchSRS() {
	var seen time.Time
	was := ""
	for ok := true; ok; ok = a.Life.Pause(config.Radio.CheckEvery) {
		for _, d := range desktop.SrsDirs() {
			t := srs.Stamp(d)
			if t.IsZero() {
				continue
			}
			if d != was || !t.Equal(seen) {
				if l := srs.Load(d); l != nil {
					was, seen = d, t
					a.Under(func() { a.srs, a.SrsDir, a.SrsPort = l, d, srs.PortIn(d) })
					for _, p := range l {
						for _, b := range p.Binds {
							log.Printf("SRS, profile %s, radio %d: %s", p.Name, b.Radio, b.Label())
						}
					}
				}
			}
			break
		}
	}
}

// Reaches tells whether a message from a position gets to your headset.
func (a *Radios) Reaches(p *model.Pilot) bool {
	tuned, on := a.Tuned()
	if !on || p.Svc == "" {
		return true
	}
	for _, h := range a.E.Listeners(tuned) {
		if h.F == a.E.F && h.Svc == p.Svc && (h.Zone == nil || h.Zone == a.E.Zone(p)) {
			return true
		}
	}
	return false
}

// heardOn names who is on a frequency, and says whether the last message came from there.
func (a *Radios) heardOn(mhz float64) (who string, rx bool) {
	if geo.SelfAnnounce(a.E.F.Map, []float64{mhz}) != nil {
		return SelfAnnounce, false
	}
	var l []string
	for _, h := range a.E.Listeners([]float64{mhz}) {
		l = append(l, a.E.HeardName(h))
		rx = rx || a.RxSvc != "" && h.Svc == a.RxSvc && h.F == a.E.F
	}
	return strings.Join(l, ", "), rx
}

// RadioInfo is what the window shows of the radios.
type RadioInfo struct {
	TX        int            `json:"tx"`
	PlaneName string         `json:"planeName"`
	Src       string         `json:"src"`
	Why       string         `json:"why"`
	Age       float64        `json:"age"`
	Link      int            `json:"link"`
	Raw       []string       `json:"raw"`
	On        bool           `json:"on"`
	Cockpit   bool           `json:"cockpit"`
	Tuned     string         `json:"tuned"`
	HeardBy   []string       `json:"heardBy"`
	Note      string         `json:"note"`
	Player    string         `json:"player"`
	Plane     string         `json:"plane"`
	Radios    []RadioSet     `json:"radios"`
	Presets   []desk.Channel `json:"presets"`
	PresetSrc string         `json:"presetSrc"`
	SRS       bool           `json:"srs"`
	Profile   string         `json:"profile"`
	Keys      []string       `json:"keys"`
}

// RadioSet is one radio of the cockpit.
type RadioSet struct {
	Name  string `json:"name"`
	Freq  string `json:"freq"`
	Heard string `json:"heard"` // station listening
	Key   string `json:"key"`
	Dev   int    `json:"dev"`
	Rx    bool   `json:"rx"`
	State string `json:"state"`
}

// RadioView describes what your radio hears and transmits, for the interface.
func (a *Radios) RadioView() RadioInfo {
	tuned, on := a.Tuned()
	svcs := []string{}
	if on {
		for _, h := range a.E.Listeners(tuned) {
			svcs = append(svcs, a.E.HeardName(h))
		}
	}
	note := a.HeardNote
	if time.Since(a.HeardAt) > config.Radio.HeardFor {
		note = ""
	}
	name := ""
	if n := a.Own().Names; len(n) > 1 {
		name = n[1]
	}
	list, srs := []RadioSet{}, a.SrsProfile()
	if a.Cockpit() {
		for i, r := range a.Sets {
			v := RadioSet{Name: r.Name, Freq: fmt.Sprintf("%.3f", r.MHz), Key: srs.KeyFor(i + 1), Dev: r.Dev, State: "allumée"}
			switch {
			case r.None:
				v.Freq, v.State = "hors ATC", "non lue"
			case !r.On:
				v.State = "éteinte"
			default:
				v.Heard, v.Rx = a.heardOn(r.MHz)
			}
			list = append(list, v)
		}
	}
	keys, prof := []string{}, ""
	if srs != nil {
		prof = srs.Name
		for _, b := range srs.Binds {
			if b.Radio == 0 || srs.SwitchPTT {
				keys = append(keys, b.Label())
			}
		}
	}
	plane := ""
	if a.Cfg.Source == "dcs" {
		plane = a.Plane
	}
	src, why := a.RadioState()
	age := -1.0
	if !a.RadiosAt.IsZero() && a.Cfg.Source == "dcs" {
		age = time.Since(a.RadiosAt).Seconds()
	}
	raw := []string{}
	if src != "" && a.RadioSrc == "DCS" {
		for _, r := range a.Raw {
			if len(r) == 3 {
				raw = append(raw, fmt.Sprintf("%.0f : %.3f%s", r[0], r[1]/1e6, map[bool]string{true: "", false: " éteint"}[r[2] > 0]))
			}
		}
	}
	return RadioInfo{TX: a.TxRadio, PlaneName: aircraft.Of(plane).Name, Src: src, Why: why, Age: age, Link: a.LinkV, Raw: raw, On: on, Cockpit: a.Cockpit(), Tuned: station.Mhz(tuned), HeardBy: svcs,
		Note: note, Player: name, Plane: plane, Radios: list, Presets: a.E.ChannelList(), PresetSrc: a.Presets.Src, SRS: len(a.srs) > 0, Profile: prof, Keys: keys}
}

// RadioState tells where the radios come from, or why they are missing (lock held).
func (a *Radios) RadioState() (source, why string) {
	switch {
	case a.Cfg.Source != "dcs":
		return "", "Phraseology training : pas de radio à lire, toutes les positions t'entendent."
	case a.Cockpit() && a.RadioSrc == "SRS":
		return "SRS", ""
	case a.Cockpit():
		return "cockpit de DCS", ""
	case time.Since(a.LastOwn) > config.Dcs.Live:
		return "", "DCS n'envoie pas ton avion. Entre dans l'avion et enlève la pause."
	case a.LinkV == 0:
		return "", "La mission a été lancée avant la mise à jour d'Ogma. Relance la mission une fois pour lire tes radios."
	case a.Devices > 0:
		return "", "L'avion a des radios, mais aucune ne donne de fréquence. Allume le courant de bord."
	}
	return "", "Cet avion ne donne pas ses radios (c'est le cas des avions simplifiés). Connecte SRS à un serveur : Ogma y lira tes fréquences."
}
