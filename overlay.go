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

// Sous-titres dans DCS et chat du jeu : un script dans Parties enregistrées\
// Scripts\Hooks ouvre une fenêtre dans le jeu. Rien dans le dossier de DCS.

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
		filepath.Join(profile, "Scripts", "Hooks", "OgmaHook.lua"):     hookLua,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaSubtitles.dlg"): subsDlg,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaMission.lua"):   missionLua,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaPanel.lua"):     panelLua,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaPanel.dlg"):     panelDlg,
	}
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
}

// wrap coupe un texte en lignes, sans couper les mots.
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

// subTr traduit un texte d'Ogma pour les sous-titres. La police de DCS n'a pas
// toujours les caractères chinois : l'anglais les remplace.
func (a *App) subTr(s string) string {
	l := a.uiLang()
	if l == "zh" {
		l = "en"
	}
	return trText(l, s)
}

// subtitle affiche un message dans le jeu : couleur a (ATC), w (toi),
// r (non reçu) ou g (phrase soufflée).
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

// chatBack répond dans le chat du jeu, sur le PC du joueur seulement.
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

// onOverlay traite les messages du script d'affichage ; vrai s'il en vient.
func (a *App) onOverlay(m exportMsg) bool {
	// « w » et « b » servent aussi à OgmaExport.lua, pour les avions et les armes.
	// Seuls ses messages portent une liste, même vide.
	if m.L != nil {
		return false
	}
	switch m.K {
	case "h":
		a.mu.Lock()
		a.overlayAt, a.overlayOK = time.Now(), m.OK != nil && *m.OK
		a.mu.Unlock()
	case "c":
		if m.Own == nil || !*m.Own { // autres joueurs : mode Partagé seulement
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
