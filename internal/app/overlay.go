package app

import (
	"fmt"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
)

// subTr translates an Ogma text for the subtitles. The DCS font does not always
// have Chinese characters: English replaces them.
func (a *App) subTr(s string) string {
	l := a.uiLang()
	if l == "zh" {
		l = "en"
	}
	return trText(l, s)
}

// subtitle shows a message in the game: colour a (ATC), w (you), r (not received)
// or g (prompted phrase).
func (a *App) subtitle(who, text string, kind byte, d time.Duration) {
	c := a.cfg
	if c.SubsOff || !a.overlayLive() || kind != 'a' && kind != 'g' && !c.SubsMe {
		return
	}
	const maxLines = 6
	if kind == 'r' {
		text = a.subTr(text)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "S\t%.1f\t%s\t%d\n", d.Seconds(), c.Subs, dcs.SubSizes[c.SubsSize])
	l := dcs.Wrap(text, 62)
	if who != "" {
		fmt.Fprintf(&b, "%c%s\n", kind, who)
	}
	for i, x := range l[:min(len(l), maxLines-1)] {
		if i == maxLines-2 && len(l) > maxLines-1 {
			x += " …"
		}
		fmt.Fprintf(&b, "%c%s\n", map[byte]byte{'r': 'r', 'g': 'g'}[kind]|map[bool]byte{true: 'w'}[kind != 'r' && kind != 'g'], x)
	}
	dcs.ToOverlay(b.String())
}

func (a *App) overlayLive() bool { return a.overlayOK && time.Since(a.overlayAt) < 10*time.Second }

func (a *App) overlayText() string {
	switch {
	case a.overlayLive():
		return "Actifs dans DCS."
	case time.Since(a.overlayAt) < 10*time.Second:
		return "DCS n'a pas pu ouvrir la fenêtre. Le détail est dans dcs.log."
	case !a.hooked:
		return "Installe d'abord la liaison DCS."
	case a.dcsRunning:
		return "Inactifs. S'ils viennent d'être installés, ferme DCS et relance-le une fois."
	}
	return "Prêts pour le prochain lancement de DCS."
}

// onOverlay handles messages from the display script; true if it was one of them.
func (a *App) onOverlay(m dcs.ExportMsg) bool {
	// "w" and "b" are also used by OgmaExport.lua, for aircraft and weapons. Only its
	// messages carry a list, even an empty one.
	if m.L != nil {
		return false
	}
	switch m.K {
	case "h":
		a.mu.Lock()
		a.overlayAt, a.overlayOK = time.Now(), m.OK != nil && *m.OK
		a.mu.Unlock()
	case "c":
		if m.Own == nil || !*m.Own { // other players: Shared mode only
			a.mu.Lock()
			sh := a.sh
			a.mu.Unlock()
			if sh != nil {
				sh.chat(m.Pilot, m.ID, strings.Join(strings.Fields(m.Text), " "))
			}
			return true
		}
		a.mu.Lock()
		a.chatAt, a.chatID = time.Now(), m.ID
		a.mu.Unlock()
		a.hear(strings.Join(strings.Fields(m.Text), " "), "chat du jeu")
	case "y":
		a.mu.Lock()
		a.onCrew(m.Who)
		a.mu.Unlock()
	case "w", "q":
		a.mu.Lock()
		a.panel.On(m)
		a.mu.Unlock()
	case "b":
		a.panelClick(m.ID, m.Text)
	case "x":
		a.mu.Lock()
		a.ia.state, a.ia.at = m.Text, time.Now()
		a.mu.Unlock()
	case "e":
		a.mu.Lock()
		a.rights.Set(m, time.Now())
		a.mu.Unlock()
	case "t":
		a.mu.Lock()
		a.onTheatre(m.Text)
		a.mu.Unlock()
	case "z":
		a.onArea(m)
	case "a":
		a.mu.Lock()
		a.onAwacs(m)
		a.mu.Unlock()
	case "p":
		a.mu.Lock()
		a.onPresets(m)
		a.mu.Unlock()
	case "m":
		a.mu.Lock()
		a.onWeather(m)
		a.mu.Unlock()
	default:
		return false
	}
	return true
}
