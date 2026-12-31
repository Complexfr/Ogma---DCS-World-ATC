package web

import (
	"fmt"
	"strings"

	"ogma/internal/adapter/dcs"
)

// panelPage is the text of the window in the game.
type panelPage struct {
	lines   []string
	buttons int
}

// panelText removes what separates the lines and their parts.
var panelText = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

// line writes a text in a colour, on so many lines at most.
func (g *panelPage) line(color, text string, most int) {
	w := dcs.Wrap(panelText.Replace(text), dcs.PanelCols)
	for i, x := range w[:min(len(w), most)] {
		if i == most-1 && len(w) > most {
			x += " …"
		}
		g.lines = append(g.lines, color+x)
	}
}

// button adds a button, of the full width if wide is 1, half of it if 0.
func (g *panelPage) button(wide int, id, say, label string) {
	if r := []rune(panelText.Replace(label)); g.buttons < dcs.PanelButtons {
		if most := dcs.PanelCols / (2 - wide); len(r) > most {
			r = append(r[:most-1], '…')
		}
		g.lines = append(g.lines, fmt.Sprintf("B%d\t%s\t%s\t%s", wide, id, panelText.Replace(say), string(r)))
		g.buttons++
	}
}
