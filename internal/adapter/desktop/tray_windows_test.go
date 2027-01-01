package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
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

// swapDir is a folder where updates are installed.
type swapDir struct {
	*testing.T
	dir string
}

func (d swapDir) at(n string) string { return filepath.Join(d.dir, n) }

func (d swapDir) write(n, s string) {
	if err := os.WriteFile(d.at(n), []byte(s), 0o644); err != nil {
		d.Fatal(err)
	}
}

// swap installs Ogma-update.exe; during the check, sure receives what would be installed.
func (d swapDir) swap(sure func(string) bool) error {
	return swap(d.at("Ogma.exe"), d.at("old"), d.at(newExe), func(f string) bool {
		b, err := os.ReadFile(f)
		return err == nil && sure(string(b))
	})
}

// has checks the whole content of the folder: name, then content.
func (d swapDir) has(want ...string) {
	d.Helper()
	l, err := os.ReadDir(d.dir)
	if err != nil {
		d.Fatal(err)
	}
	var got []string
	for _, e := range l {
		b, _ := os.ReadFile(d.at(e.Name()))
		got = append(got, e.Name(), string(b))
	}
	if !slices.Equal(got, want) {
		d.Errorf("%q instead of %q", got, want)
	}
}

// What is installed is what was checked, even if another file takes its name meanwhile. A
// refused or missing update changes nothing.
func TestSwap(t *testing.T) {
	d := swapDir{t, t.TempDir()}
	d.write("Ogma.exe", "running")
	if d.swap(func(string) bool { return true }) == nil {
		t.Error("missing update installed")
	}
	d.write(newExe, "unknown")
	if d.swap(func(string) bool { return false }) == nil {
		t.Error("refused update installed")
	}
	d.has(newExe, "unknown", "Ogma.exe", "running")
	d.write(newExe, "checked")
	if err := d.swap(func(s string) bool { d.write(newExe, "late"); return s == "checked" }); err != nil {
		t.Error(err)
	}
	d.has(newExe, "late", "Ogma.exe", "checked", "old", "running")
}

// An update that could not get its name back is neither lost nor replaced: it is offered again
// at a later start, once the name is free.
func TestSwapCutShort(t *testing.T) {
	d := swapDir{t, t.TempDir()}
	back := func() {
		t.Helper()
		if err := restore(d.at("Ogma.exe"), d.at(newExe)); err != nil {
			t.Error(err)
		}
	}
	d.write("Ogma.exe", "running")
	d.write(newExe, "first")
	err := d.swap(func(string) bool { d.write(newExe, "second"); return false })
	if !errors.Is(err, os.ErrExist) {
		t.Error("the update left aside is not reported:", err)
	}
	back()
	d.has(newExe, "second", "Ogma.exe", "running", "Ogma.exe.ogma-next1", "first")
	if err := d.swap(func(s string) bool { return s == "second" }); err != nil {
		t.Error(err)
	}
	d.has("Ogma.exe", "second", "Ogma.exe.ogma-next1", "first", "old", "running")
	back()
	back()
	d.has(newExe, "first", "Ogma.exe", "second", "old", "running")
}

// The running program cannot be set aside: everything stays in its place.
func TestSwapBlocked(t *testing.T) {
	d := swapDir{t, t.TempDir()}
	d.write("Ogma.exe", "running")
	d.write(newExe, "new")
	if err := os.Mkdir(d.at("old"), 0o755); err != nil { // not empty: cannot be removed nor replaced
		t.Fatal(err)
	}
	d.write("old/x", "")
	if d.swap(func(string) bool { return true }) == nil {
		t.Error("installed over a file that is in the way")
	}
	d.has(newExe, "new", "Ogma.exe", "running", "old", "")
}
