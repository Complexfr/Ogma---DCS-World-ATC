package dcs

import (
	"net"
	"os"
	"path/filepath"
	"strings"

	"ogma/assets"
	"ogma/internal/adapter/store"
	"ogma/internal/config"
)

// Subtitles in DCS and the in-game chat: a script in Saved Games\Scripts\Hooks
// opens a window in the game. Nothing in the DCS folder.

func overlayFiles(profile string) map[string][]byte {
	return map[string][]byte{
		hookFile(profile): assets.HookLua,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaSubtitles.dlg"): assets.SubsDlg,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaMission.lua"):   assets.MissionLua,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaPanel.lua"):     assets.PanelLua,
		filepath.Join(profile, "Scripts", "Ogma", "OgmaPanel.dlg"):     assets.PanelDlg,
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
		if err := store.ReplaceFile(f, b); err != nil {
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

// Wrap splits a text into lines without cutting words.
func Wrap(s string, n int) (l []string) {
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

var SubSizes = map[string]int{"petit": 15, "moyen": 20, "grand": 27}

// ChatBack replies in the in-game chat, on the player's PC only.
func ChatBack(id, text string) {
	ToOverlay("C\t" + strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, id) + "\n" + text)
}

var ToOverlay = func(s string) {
	c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: config.Ports.ToDcs})
	if err != nil {
		return
	}
	defer c.Close()
	c.Write([]byte(s))
}
