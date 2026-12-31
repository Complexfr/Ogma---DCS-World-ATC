package dcs

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"path/filepath"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"ogma/internal/domain/atc/model"
)

func AuthBoardPath(profile string) string {
	return filepath.Join(profile, "Kneeboard", "Ogma-codes.png")
}

// AuthBoard draws the current codes for the kneeboard.
func AuthBoard(c model.Auth) ([]byte, error) {
	const W, H = 768, 1024
	face := func(b []byte, size float64) font.Face {
		f, err := opentype.Parse(b)
		if err != nil {
			return nil
		}
		x, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
		return x
	}
	big, bold, reg := face(gobold.TTF, 32), face(gobold.TTF, 20), face(goregular.TTF, 20)
	if big == nil || bold == nil || reg == nil {
		return nil, errors.New("police illisible")
	}
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{244, 241, 232, 255}), image.Point{}, draw.Src)
	ink, amber, band := color.RGBA{20, 26, 30, 255}, color.RGBA{150, 84, 0, 255}, color.RGBA{228, 223, 208, 255}
	text := func(f font.Face, c color.Color, x, y int, s string) {
		(&font.Drawer{Dst: img, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y)}).DrawString(s)
	}
	text(big, ink, 40, 56, "AUTHENTICATION")
	y := 96
	switch c.Mode {
	case model.AuthTable:
		how := "row, then letter: answer the letter just below"
		if c.Rule == "droite" {
			how = "row, then letter: answer the letter to its right"
		}
		text(reg, ink, 40, y, how+" (wraps around)")
		rows := strings.Split(c.Table, "\n")
		dy := min(34, 860/len(rows))
		dx := min(27, 660/len(rows[0]))
		y += 36
		for i, r := range rows {
			if i%2 == 0 {
				draw.Draw(img, image.Rect(34, y-dy+9, W-30, y+9), image.NewUniform(band), image.Point{}, draw.Src)
			}
			text(bold, amber, 42, y, string(rune('A'+i)))
			for j := range len(r) {
				text(bold, ink, 76+j*dx, y, r[j:j+1])
			}
			y += dy
		}
	case model.AuthRamrod:
		text(reg, ink, 40, y, "two digits: answer the two letters")
		for i := range len(c.Ramrod) {
			text(big, amber, 60+i*62, y+70, fmt.Sprint((i+1)%10))
			text(big, ink, 58+i*62, y+116, c.Ramrod[i:i+1])
		}
	default:
		text(reg, ink, 40, y, "challenge")
		text(big, amber, 40, y+44, strings.ToUpper(c.Sign))
		text(reg, ink, 40, y+100, "answer")
		text(big, ink, 40, y+144, strings.ToUpper(c.Reply))
	}
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}
