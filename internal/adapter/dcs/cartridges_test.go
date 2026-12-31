package dcs

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"ogma/internal/domain/atc/desk"
)

func TestPresetDTC(t *testing.T) {
	f := filepath.Join(t.TempDir(), "m.miz")
	o, _ := os.Create(f)
	z := zip.NewWriter(o)
	for n, b := range map[string]string{"DTC/A.dtc": `{"type":"FA-18C_hornet","name":"A","data":{"name":"A","COMM":{"COMM1":{"Channel_2":{"frequency":262,"modulation":0,"name":"AWC"},"Channel_G":{"frequency":243},"Channel_1":{"frequency":250.5}},"COMM2":{}}}}`,
		"DTC/B.dtc": `{"type":"F-16C_50","name":"B","data":{"COMM":{"COMM1":{"Channel_1":{"freq":305}}}}}`} {
		w, _ := z.Create(n)
		w.Write([]byte(b))
	}
	z.Close()
	o.Close()
	if l := desk.DtcPresets(Cartridges(f), "FA-18C_hornet", []string{"A", "autre"}); len(l) != 2 || len(l[0]) != 2 || l[0][0] != 250.5 || l[0][1] != 262 {
		t.Error(l)
	}
	if l := desk.DtcPresets(Cartridges(f), "F-16C_50", []string{"B"}); len(l) != 2 || l[0][0] != 305 {
		t.Error(l)
	}
	if desk.DtcPresets(Cartridges(f), "F-16C_50", []string{"A"}) != nil || desk.DtcPresets(Cartridges(f+"x"), "F-16C_50", []string{"B"}) != nil {
		t.Error("cartridge made up")
	}
}
