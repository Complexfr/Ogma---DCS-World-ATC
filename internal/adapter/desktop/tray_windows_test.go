package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"ogma/internal/adapter/store"
)

// Starting Ogma deletes the version the update replaced, never a copy the player kept.
func TestCleanUpdate(t *testing.T) {
	cur, _ := updatePath()
	kept := cur + ".old"
	for _, f := range []string{kept, oldExe(), cur + ".ancien"} {
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(f)
	}
	CleanUpdate()
	if !store.Exists(kept) || store.Exists(oldExe()) || store.Exists(cur+".ancien") {
		t.Error("wrong files deleted")
	}
}

// An update dropped by hand is found under its name of today, or else the former one.
func TestUpdateName(t *testing.T) {
	cur, _ := updatePath()
	at := func(n string) string { return filepath.Join(filepath.Dir(cur), n) }
	for _, n := range []string{"Ogma-maj.exe", "Ogma-update.exe"} {
		if x := UpdateFile(); x == at(n) && n == "Ogma-maj.exe" {
			t.Error("former name used for a new download")
		}
		if err := os.WriteFile(at(n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(at(n))
		if x := UpdateFile(); x != at(n) {
			t.Errorf("%s not found: %s", n, x)
		}
	}
}
