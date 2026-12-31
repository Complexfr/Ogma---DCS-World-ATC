package dcs

import (
	"os"
	"path/filepath"
	"testing"

	"ogma/assets"
	"ogma/internal/adapter/store"
)

func TestStartPath(t *testing.T) {
	f := filepath.Join(t.TempDir(), "start.txt")
	for p, ok := range map[string]bool{
		`C:\Users\bob\Desktop\DCS\Ogma\Ogma.exe`: true, `D:\Mes jeux (1)\Ogma.exe`: true, `C:\Users\RMI~1\Ogma.exe`: true,
		`C:\Users\Rémi\Ogma.exe`: false, `C:\a" & calc\Ogma.exe`: false, `C:\%TEMP%\Ogma.exe`: false, `\\serveur\Ogma.exe`: false, `C:\Ogma.bat`: false,
	} {
		if err := writeStartPath(f, p); (err == nil) != ok {
			t.Errorf("%s : %v", p, err)
		}
		if _, err := os.Stat(f); (err == nil) != ok {
			t.Errorf("%s: file", p)
		}
	}
}

// Ogma still starts with DCS if its script could not be updated: the file keeps the
// name that script reads.
func TestStartFileOldHook(t *testing.T) {
	const exe = `C:\Ogma\Ogma.exe`
	d := t.TempDir()
	for _, f := range []string{hookFile(d), startFile(d)} {
		os.MkdirAll(filepath.Dir(f), 0o755)
	}
	check := func(what string, current, old bool) {
		t.Helper()
		if err := writeStart(d, exe); err != nil {
			t.Error(what, err)
		}
		for f, want := range map[string]bool{startFile(d): current, oldStartFile(d): old} {
			if b, _ := os.ReadFile(f); (string(b) == exe+"\r\n") != want || !want && store.Exists(f) {
				t.Errorf("%s: %s: %q", what, filepath.Base(f), b)
			}
		}
	}
	check("no script yet", true, false)
	os.WriteFile(hookFile(d), []byte(`io.open("demarrer.txt")`), 0o644)
	check("old script", false, true)
	os.WriteFile(hookFile(d), assets.HookLua, 0o644)
	check("current script", true, false)
	os.Remove(hookFile(d))
	os.Mkdir(hookFile(d), 0o755) // there, but cannot be read
	check("unreadable script", true, true)
	if err := WriteStart(d, false); err != nil || store.Exists(startFile(d)) || store.Exists(oldStartFile(d)) {
		t.Error("start file left after unticking:", err)
	}
}
