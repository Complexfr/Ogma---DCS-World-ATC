package dcs

import (
	"bytes"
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

	"ogma/internal/adapter/store"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Kneeboard pages: one image per airfield in Saved Games\DCS\Kneeboard. DCS reads
// it when the mission loads, it does not refresh it in flight.

type boardRow struct {
	kind byte // t title, s section, r row, n note
	a, b string
}

func boardRows(e *atc.Engine) []boardRow {
	f := e.F
	l := []boardRow{{'t', "OGMA  " + strings.ToUpper(f.Name), ""}, {'s', "FREQUENCIES", ""}}
	fr := func(v []float64) string {
		var o []string
		for _, x := range v[:min(2, len(v))] {
			o = append(o, station.Mhz([]float64{x}))
		}
		return strings.Join(o, "   ")
	}
	l = append(l, boardRow{'r', "ATIS", fr(f.AtisFreqs())}, boardRow{'r', "Ground", fr(f.Freqs(station.Ground))}, boardRow{'r', "Tower", fr(f.Freqs(station.Tower))}, boardRow{'r', "Approach", fr(f.Freqs(station.Approach))})
	if z := geo.ZoneOf[f]; z != nil && !z.Old {
		l = append(l, boardRow{'r', z.Civil, fr(z.FreqC)}, boardRow{'r', z.Military, fr(z.FreqM)}, boardRow{'r', z.Info, fr(z.FreqI)})
	}
	if z := geo.ZoneOf[f]; z != nil {
		l = append(l, boardRow{'r', z.Station(station.Auto), fr(z.FreqA)})
	}
	if s := geo.SideFreqs[f.Map]; s != nil {
		for _, svc := range append(slices.Clip(station.Sides), station.Guard) {
			l = append(l, boardRow{'r', station.SideNames[svc], fr(s[svc])})
		}
	}
	l = append(l, boardRow{'s', "RUNWAYS", ""})
	for _, s := range f.Strips[:min(3, len(f.Strips))] {
		for _, r := range []string{s.RwyA, s.RwyB} {
			x := e.Mag(s.RwyHdg(r)-s.MagVar+e.F.MagVar) + "   " + phrase.Itoa(uint32(phrase.Round(s.Length/geo.Ft, 100))) + " ft"
			if v := s.ILS(r); v != "" {
				x += "   ILS " + v
			}
			l = append(l, boardRow{'r', r, x})
		}
	}
	if nav := f.NavText(); nav != "" {
		l = append(l, boardRow{'r', "Navaids", nav})
	}
	l = append(l, boardRow{'r', "Elevation", phrase.Itoa(uint32(max(0, f.ElevFt))) + " ft"}, boardRow{'s', "CALLS", ""})
	for _, s := range []string{"request start-up   /   request taxi", "ready for line-up   /   ready for departure", "20 miles west, inbound for landing", "request ILS approach   /   request radar approach", "bogey dope   /   picture   /   vector to tanker", "say again   /   request divert   /   mayday"} {
		l = append(l, boardRow{'n', s, ""})
	}
	return l
}

func fieldBoard(e *atc.Engine) ([]byte, error) {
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
	for _, r := range boardRows(e) {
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

// ogmaBoard recognises the airfield pages written by Ogma: "Ogma.png" before
// 0.36.0, then "Ogma-01-batumi.png". Nothing else in this folder is ours.
var ogmaBoard = regexp.MustCompile(`^Ogma(-\d\d-[a-z0-9-]+)?\.png$`)

func boardDir(profile string) string { return filepath.Join(profile, "Kneeboard") }

// boardName keeps the chosen order: DCS sorts pages by file name.
func boardName(i int, f *geo.Airfield) string {
	var b strings.Builder
	for _, r := range french.FrPlainText.Replace(strings.ToLower(f.Name)) {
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

// boardsIn lists Ogma's airfield pages in a profile.
func boardsIn(profile string) (l []string) {
	d, _ := os.ReadDir(boardDir(profile))
	for _, x := range d {
		if x.Type().IsRegular() && ogmaBoard.MatchString(x.Name()) {
			l = append(l, x.Name())
		}
	}
	return l
}

// RemoveBoards deletes these pages, and only these.
func RemoveBoards(profile string, keep map[string]bool) (n int, err error) {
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

func WriteBoards(l []*geo.Airfield, profiles []string) error {
	if len(profiles) == 0 {
		return errors.New("installe d'abord la liaison DCS")
	}
	img, keep := map[string][]byte{}, map[string]bool{}
	for i, f := range l {
		b, err := fieldBoard(atc.New(f))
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
			if err := store.ReplaceFile(filepath.Join(boardDir(d), n), b); err != nil {
				return err
			}
		}
		if _, err := RemoveBoards(d, keep); err != nil {
			return errors.New("une ancienne planche n'a pas pu être supprimée")
		}
	}
	return nil
}

// BoardsView tells the page what Ogma has put in the kneeboard.
func BoardsView() map[string]any {
	files, codes := []string{}, false
	for _, d := range DcsProfiles() {
		for _, n := range boardsIn(d) {
			if !slices.Contains(files, n) {
				files = append(files, n)
			}
		}
		if _, err := os.Stat(AuthBoardPath(d)); err == nil {
			codes = true
		}
	}
	return map[string]any{"files": files, "codes": codes}
}
