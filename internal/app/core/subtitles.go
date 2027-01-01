package core

import (
	"fmt"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/config"
)

// Subtitles shows messages in the game.
type Subtitles struct {
	*State
	Language *Language

	OverlayAt time.Time // last sign of life from the overlay script
	OverlayOK bool
}

// SubTr translates an Ogma text for the subtitles. The DCS font does not always
// have Chinese characters: English replaces them.
func (a *Subtitles) SubTr(s string) string {
	l := a.Language.UiLang()
	if l == "zh" {
		l = "en"
	}
	return TrText(l, s)
}

// Subtitle shows a message in the game: colour a (ATC), w (you), r (not received)
// or g (prompted phrase).
func (a *Subtitles) Subtitle(who, text string, kind byte, d time.Duration) {
	c := a.Cfg
	if c.SubsOff || !a.OverlayLive() || kind != 'a' && kind != 'g' && !c.SubsMe {
		return
	}
	const maxLines = 6
	if kind == 'r' {
		text = a.SubTr(text)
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

func (a *Subtitles) OverlayLive() bool {
	return a.OverlayOK && time.Since(a.OverlayAt) < config.Subtitles.OverlayFresh
}

func (a *Subtitles) OverlayText() string {
	switch {
	case a.OverlayLive():
		return "Actifs dans DCS."
	case time.Since(a.OverlayAt) < config.Subtitles.OverlayFresh:
		return "DCS n'a pas pu ouvrir la fenêtre. Le détail est dans dcs.log."
	case !a.Hooked:
		return "Installe d'abord la liaison DCS."
	case a.DcsRunning:
		return "Inactifs. S'ils viennent d'être installés, ferme DCS et relance-le une fois."
	}
	return "Prêts pour le prochain lancement de DCS."
}
