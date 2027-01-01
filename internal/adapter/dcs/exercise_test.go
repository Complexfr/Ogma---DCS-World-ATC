package dcs

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
)

func TestBoard(t *testing.T) {
	for _, n := range [][2]string{{"Nevada", "Nellis"}, {"Caucase", "Batumi"}, {"Sinaï", "Hatzerim"}} {
		b, err := fieldBoard(atc.New(geo.FieldNamed(n[0], n[1])))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := png.Decode(bytes.NewReader(b)); err != nil {
			t.Fatal(err)
		}
		if os.Getenv("OGMA_OUT") != "" {
			os.WriteFile(os.Getenv("OGMA_OUT")+"/"+n[1]+".png", b, 0o644)
		}
	}
}

// Several kneeboard pages: Ogma's old ones go, other people's files stay.
func TestBoards(t *testing.T) {
	d := t.TempDir()
	k := boardDir(d)
	os.MkdirAll(filepath.Join(k, "FA-18C_hornet"), 0o755)
	others := []string{"01-carte.png", "Ogma-codes.png", "Ogma perso.png", "Ogma-1-x.png", "ogma.png.bak"}
	for _, n := range append([]string{"Ogma.png", "Ogma-07-kutaisi.png"}, others...) {
		os.WriteFile(filepath.Join(k, n), []byte("x"), 0o644)
	}
	l := []*geo.Airfield{geo.FieldNamed("Caucase", "Senaki"), geo.Batumi}
	if l[0] == nil {
		t.Fatal("Senaki not found")
	}
	if err := WriteBoards(l, []string{d}); err != nil {
		t.Fatal(err)
	}
	if g := strings.Join(boardsIn(d), " "); g != "Ogma-01-senaki.png Ogma-02-batumi.png" {
		t.Error(g)
	}
	if n, err := RemoveBoards(d, nil); n != 2 || err != nil {
		t.Error(n, err)
	}
	for _, n := range others {
		if _, err := os.Stat(filepath.Join(k, n)); err != nil {
			t.Error(n, "is gone")
		}
	}
	for i, f := range geo.Fields { // every name gives a recognised file
		if !ogmaBoard.MatchString(boardName(i%config.Panel.BoardPages, f)) {
			t.Error(boardName(i, f))
		}
	}
}
