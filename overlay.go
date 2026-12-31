package main

import (
	_ "embed"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Subtitles in DCS and the in-game chat: a script in Saved Games\Scripts\Hooks
// opens a window in the game. Nothing in the DCS folder.

//go:embed assets/OgmaHook.lua
var hookLua []byte

//go:embed assets/OgmaMission.lua
var missionLua []byte

//go:embed assets/OgmaSubtitles.dlg
var subsDlg []byte

//go:embed assets/OgmaPanel.lua
var panelLua []byte

//go:embed assets/OgmaPanel.dlg
var panelDlg []byte

const overlayPort = 47812

func overlayFiles(profile string) map[string][]byte {
	return map[string][]byte{
		hookFile(profile): hookLua,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaSubtitles.dlg"): subsDlg,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaMission.lua"):   missionLua,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaPanel.lua"):     panelLua,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaPanel.dlg"):     panelDlg,
	}
}

func hookFile(profile string) string {
	return filepath.Join(profile, "Scripts", "Hooks", "OgmaHook.lua")
}

func installOverlay(profile string) error {
	for f, b := range overlayFiles(profile) {
		if cur, err := os.ReadFile(f); err == nil && string(cur) == string(b) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return err
		}
		if err := replaceFile(f, b); err != nil {
			return err
		}
	}
	return nil
}

func uninstallOverlay(profile string) {
	for f := range overlayFiles(profile) {
		os.Remove(f)
	}
	os.Remove(startFile(profile))
	os.Remove(oldStartFile(profile))
}

// wrap splits a text into lines without cutting words.
func wrap(s string, n int) (l []string) {
	line := ""
	for _, w := range strings.Fields(s) {
		if line != "" && len([]rune(line))+1+len([]rune(w)) > n {
			l, line = append(l, line), ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	if line != "" {
		l = append(l, line)
	}
	return
}

var subSizes = map[string]int{"petit": 15, "moyen": 20, "grand": 27}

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
	fmt.Fprintf(&b, "S\t%.1f\t%s\t%d\n", d.Seconds(), c.Subs, subSizes[c.SubsSize])
	l := wrap(text, 62)
	if who != "" {
		fmt.Fprintf(&b, "%c%s\n", kind, who)
	}
	for i, x := range l[:min(len(l), maxLines-1)] {
		if i == maxLines-2 && len(l) > maxLines-1 {
			x += " …"
		}
		fmt.Fprintf(&b, "%c%s\n", map[byte]byte{'r': 'r', 'g': 'g'}[kind]|map[bool]byte{true: 'w'}[kind != 'r' && kind != 'g'], x)
	}
	toOverlay(b.String())
}

// chatBack replies in the in-game chat, on the player's PC only.
func chatBack(id, text string) {
	toOverlay("C\t" + strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, id) + "\n" + text)
}

var toOverlay = func(s string) {
	c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: overlayPort})
	if err != nil {
		return
	}
	defer c.Close()
	c.Write([]byte(s))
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
func (a *App) onOverlay(m exportMsg) bool {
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
		a.panel.on(m)
		a.mu.Unlock()
	case "b":
		a.panelClick(m.ID, m.Text)
	case "x":
		a.mu.Lock()
		a.ia.state, a.ia.at = m.Text, time.Now()
		a.mu.Unlock()
	case "e":
		a.mu.Lock()
		a.rights.set(m, time.Now())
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
