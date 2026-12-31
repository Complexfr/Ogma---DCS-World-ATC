package atc

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"ogma/internal/domain/french"
)

func TestSaidChannel(t *testing.T) {
	for s, n := range map[string]int{"push channel niner, Colt 1-1": 9, "going channel one four Colt 1-1": 14, "channel fourteen": 14, "Switching button twenty, Colt 1-1": 20, "Channel 5, Colt one one": 5,
		"push 7": 7, "pushing tactical": 0, "Colt 1-1, pushing": 0, "contact Marshal": 0} {
		if x := SaidChannel(s); x != n {
			t.Errorf("%q: %d, want %d", s, x, n)
		}
	}
	if x := SaidChannel(french.FromFrench("je passe canal quinze, Colt 1-1")); x != 15 {
		t.Error(x, french.FromFrench("je passe canal quinze, Colt 1-1"))
	}
}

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
	if l := DtcPresets(f, "FA-18C_hornet", []string{"A", "autre"}); len(l) != 2 || len(l[0]) != 2 || l[0][0] != 250.5 || l[0][1] != 262 {
		t.Error(l)
	}
	if l := DtcPresets(f, "F-16C_50", []string{"B"}); len(l) != 2 || l[0][0] != 305 {
		t.Error(l)
	}
	if DtcPresets(f, "F-16C_50", []string{"A"}) != nil || DtcPresets(f+"x", "F-16C_50", []string{"B"}) != nil {
		t.Error("cartridge made up")
	}
}
