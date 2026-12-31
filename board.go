package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Planches kneeboard : une image par terrain dans Parties enregistrées\DCS\Kneeboard. DCS la
// lit au chargement de la mission, il ne la rafraîchit pas en vol.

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
	if nav := f.navText(); nav != "" {
		l = append(l, boardRow{'r', "Navaids", nav})
	}
	l = append(l, boardRow{'r', "Elevation", itoa(uint32(max(0, f.ElevFt))) + " ft"}, boardRow{'s', "CALLS", ""})
	for _, s := range []string{"request start-up   /   request taxi", "ready for line-up   /   ready for departure", "20 miles west, inbound for landing", "request ILS approach   /   request radar approach", "bogey dope   /   picture   /   vector to tanker", "say again   /   request divert   /   mayday"} {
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

// boardMax borne le nombre de planches écrites en une fois.
const boardMax = 40

// ogmaBoard reconnaît les planches de terrain écrites par Ogma : « Ogma.png » avant la
// 0.36.0, puis « Ogma-01-batumi.png ». Rien d'autre dans ce dossier n'est à nous.
var ogmaBoard = regexp.MustCompile(`^Ogma(-\d\d-[a-z0-9-]+)?\.png$`)

func boardDir(profile string) string { return filepath.Join(profile, "Kneeboard") }

// boardName garde l'ordre choisi : DCS range les planches par nom de fichier.
func boardName(i int, f *Airfield) string {
	var b strings.Builder
	for _, r := range frPlainText.Replace(strings.ToLower(f.Name)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if s := b.String(); s != "" && !strings.HasSuffix(s, "-") {
			b.WriteByte('-')
		}
	}
	n := strings.Trim(b.String(), "-")
	if n == "" {
		n = "terrain"
	}
	return fmt.Sprintf("Ogma-%02d-%s.png", i+1, n)
}

// boardsIn liste les planches de terrain d'Ogma dans un profil.
func boardsIn(profile string) (l []string) {
	d, _ := os.ReadDir(boardDir(profile))
	for _, x := range d {
		if x.Type().IsRegular() && ogmaBoard.MatchString(x.Name()) {
			l = append(l, x.Name())
		}
	}
	return l
}

// removeBoards supprime ces planches, et elles seules.
func removeBoards(profile string, keep map[string]bool) (n int, err error) {
	for _, x := range boardsIn(profile) {
		if keep[x] {
			continue
		}
		if e := os.Remove(filepath.Join(boardDir(profile), x)); e != nil {
			err = e
		} else {
			n++
		}
	}
	return n, err
}

// boardFields donne les terrains à dessiner : la liste choisie, sinon le terrain en cours.
func (a *App) boardFields(arg string) ([]*Airfield, error) {
	if arg == "" {
		return []*Airfield{a.e.F}, nil
	}
	var ids []string
	if json.Unmarshal([]byte(arg), &ids) != nil {
		return nil, errors.New("liste de terrains illisible")
	}
	var l []*Airfield
	for _, id := range ids {
		m, n, _ := strings.Cut(id, "|")
		if f := fieldNamed(m, n); f != nil && !slices.Contains(l, f) {
			l = append(l, f)
		}
	}
	if len(l) == 0 {
		return nil, errors.New("choisis au moins un terrain")
	}
	if len(l) > boardMax {
		return nil, fmt.Errorf("%d planches au plus en une fois", boardMax)
	}
	return l, nil
}

// writeBoards écrit une planche par terrain dans chaque profil DCS où la liaison est
// installée, à la place des planches de terrain qu'Ogma y avait mises.
func (a *App) writeBoards(arg string) error {
	var l []*Airfield
	var err error
	a.under(func() { l, err = a.boardFields(arg) })
	if err != nil {
		return err
	}
	return writeBoards(l, slices.DeleteFunc(dcsProfiles(), func(d string) bool { return !hookInstalled(d) }))
}

func writeBoards(l []*Airfield, profiles []string) error {
	if len(profiles) == 0 {
		return errors.New("installe d'abord la liaison DCS")
	}
	img, keep := map[string][]byte{}, map[string]bool{}
	for i, f := range l {
		b, err := newEngine(f).board()
		if err != nil {
			return err
		}
		img[boardName(i, f)], keep[boardName(i, f)] = b, true
	}
	for _, d := range profiles {
		if err := os.MkdirAll(boardDir(d), 0o755); err != nil {
			return err
		}
		for n, b := range img {
			if err := replaceFile(filepath.Join(boardDir(d), n), b); err != nil {
				return err
			}
		}
		if _, err := removeBoards(d, keep); err != nil {
			return errors.New("une ancienne planche n'a pas pu être supprimée")
		}
	}
	return nil
}

// clearBoards supprime les planches de terrain d'Ogma dans tous les profils, et celle des
// codes militaires si on le demande.
func (a *App) clearBoards(codes bool) error {
	bad := false
	for _, d := range dcsProfiles() {
		_, err := removeBoards(d, nil)
		bad = bad || err != nil
		if codes {
			if err := os.Remove(authBoardPath(d)); err != nil && !errors.Is(err, os.ErrNotExist) {
				bad = true
			}
		}
	}
	if bad {
		return errors.New("une planche n'a pas pu être supprimée")
	}
	return nil
}

// boardsView dit à la page ce qu'Ogma a mis dans le kneeboard.
func boardsView() map[string]any {
	files, codes := []string{}, false
	for _, d := range dcsProfiles() {
		for _, n := range boardsIn(d) {
			if !slices.Contains(files, n) {
				files = append(files, n)
			}
		}
		if _, err := os.Stat(authBoardPath(d)); err == nil {
			codes = true
		}
	}
	return map[string]any{"files": files, "codes": codes}
}
