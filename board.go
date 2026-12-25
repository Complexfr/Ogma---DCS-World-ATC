package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Planche kneeboard : une image dans Parties enregistrées\DCS\Kneeboard. DCS la
// lit au chargement de la mission, il ne la rafraîchit pas en vol.

func boardPath(profile string) string { return filepath.Join(profile, "Kneeboard", "Ogma.png") }

type boardRow struct {
	kind byte // t titre, s section, r ligne, n note
	a, b string
}

func (e *Engine) boardRows() []boardRow {
	f := e.F
	l := []boardRow{{'t', "OGMA  " + strings.ToUpper(f.Name), ""}, {'s', "FREQUENCIES", ""}}
	fr := func(v []float64) string {
		var o []string
		for _, x := range v[:min(2, len(v))] {
			o = append(o, mhz([]float64{x}))
		}
		return strings.Join(o, "   ")
	}
	l = append(l, boardRow{'r', "ATIS", fr(f.AtisFreqs())}, boardRow{'r', "Ground", fr(f.Freqs(svcGround))}, boardRow{'r', "Tower", fr(f.Freqs(svcTower))}, boardRow{'r', "Approach", fr(f.Freqs(svcApproach))})
	if z := zoneOf[f]; z != nil && !z.Old {
		l = append(l, boardRow{'r', z.Civ, fr(z.FreqC)}, boardRow{'r', z.Mil, fr(z.FreqM)})
	}
	if s := sideFreqs[f.Map]; s != nil {
		for _, svc := range append(slices.Clip(sideSvcs), svcGuard) {
			l = append(l, boardRow{'r', sideNames[svc], fr(s[svc])})
		}
	}
	l = append(l, boardRow{'s', "RUNWAYS", ""})
	for _, s := range f.Strips[:min(3, len(f.Strips))] {
		for _, r := range []string{s.RwyA, s.RwyB} {
			x := e.mag(s.RwyHdg(r)-s.MagVar+e.F.MagVar) + "   " + itoa(uint32(round(s.Length/ft, 100))) + " ft"
			if v := s.ILS(r); v != "" {
				x += "   ILS " + v
			}
			l = append(l, boardRow{'r', r, x})
		}
	}
	nav := ""
	for _, k := range [][2]string{{"t", "TACAN "}, {"v", "VOR "}, {"n", "NDB "}} {
		if v := f.Nav[k[0]]; v != "" {
			nav += k[1] + v + "   "
		}
	}
	if nav != "" {
		l = append(l, boardRow{'r', "Navaids", strings.TrimSpace(nav)})
	}
	l = append(l, boardRow{'r', "Elevation", itoa(uint32(max(0, f.ElevFt))) + " ft"}, boardRow{'s', "CALLS", ""})
	for _, s := range []string{"request start-up   /   request taxi", "ready for departure", "20 miles west, inbound for landing", "request ILS approach   /   request radar approach", "bogey dope   /   picture   /   vector to tanker", "say again   /   request divert   /   mayday"} {
		l = append(l, boardRow{'n', s, ""})
	}
	return l
}

func (e *Engine) board() ([]byte, error) {
	const W, H = 768, 1024
	face := func(b []byte, size float64) font.Face {
		f, err := opentype.Parse(b)
		if err != nil {
			return nil
		}
		x, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
		return x
	}
	title, bold, reg, small := face(gobold.TTF, 34), face(gobold.TTF, 21), face(goregular.TTF, 22), face(goregular.TTF, 20)
	if title == nil || bold == nil || reg == nil || small == nil {
		return nil, errors.New("police illisible")
	}
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{244, 241, 232, 255}), image.Point{}, draw.Src)
	ink, soft, amber := color.RGBA{20, 26, 30, 255}, color.RGBA{190, 186, 172, 255}, color.RGBA{150, 84, 0, 255}
	text := func(f font.Face, c color.Color, x, y int, s string) {
		(&font.Drawer{Dst: img, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y)}).DrawString(s)
	}
	y := 56
	for _, r := range e.boardRows() {
		switch r.kind {
		case 't':
			text(title, ink, 40, y, r.a)
			y += 34
		case 's':
			y += 12
			text(bold, amber, 40, y, r.a)
			draw.Draw(img, image.Rect(40, y+7, W-40, y+8), image.NewUniform(soft), image.Point{}, draw.Src)
			y += 33
		case 'r':
			text(reg, ink, 40, y, r.a)
			text(bold, ink, 330, y, r.b)
			y += 29
		case 'n':
			text(small, ink, 40, y, r.a)
			y += 27
		}
		if y > H-20 {
			break
		}
	}
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}

// writeBoard écrit la planche dans chaque profil DCS où la liaison est installée.
func (a *App) writeBoard() error {
	a.mu.Lock()
	b, err := a.e.board()
	a.mu.Unlock()
	if err != nil {
		return err
	}
	n := 0
	for _, d := range dcsProfiles() {
		if !hookInstalled(d) {
			continue
		}
		p := boardPath(d)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := replaceFile(p, b); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return errors.New("installe d'abord la liaison DCS")
	}
	return nil
}
