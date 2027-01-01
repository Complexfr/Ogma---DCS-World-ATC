package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"ogma/internal/adapter/store"
)

// unused stops a test that would overwrite, then delete, a file it did not create.
func unused(t *testing.T, files ...string) {
	t.Helper()
	for _, f := range files {
		if store.Exists(f) {
			t.Fatalf("%s already exists: run the test from another folder", f)
		}
	}
}

// Starting Ogma deletes the version the update replaced, never a copy the player kept.
func TestCleanUpdate(t *testing.T) {
	cur, _ := updatePath()
	kept := cur + ".old"
	unused(t, kept, oldExe(), cur+".ancien")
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
	unused(t, at(newExe), at(oldNewExe))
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

// What is installed is what was checked, even if another file takes its name meanwhile. A
// refused or missing update changes nothing.
func TestSwap(t *testing.T) {
	d := t.TempDir()
	cur, old, upd := filepath.Join(d, "Ogma.exe"), filepath.Join(d, "old"), filepath.Join(d, newExe)
	write := func(f, s string) {
		if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	is := func(f, want string) {
		t.Helper()
		if b, _ := os.ReadFile(f); string(b) != want {
			t.Errorf("%s: %q instead of %q", filepath.Base(f), b, want)
		}
	}
	write(cur, "running")
	if swap(cur, old, upd, func(string) bool { return true }) == nil {
		t.Error("missing update installed")
	}
	is(cur, "running")
	write(upd, "unknown")
	if swap(cur, old, upd, func(string) bool { return false }) == nil {
		t.Error("refused update installed")
	}
	is(cur, "running")
	is(upd, "unknown")
	write(upd, "checked")
	if err := swap(cur, old, upd, func(f string) bool { write(upd, "late"); is(f, "checked"); return true }); err != nil {
		t.Error(err)
	}
	is(cur, "checked")
	is(old, "running")
	is(upd, "late")
}
