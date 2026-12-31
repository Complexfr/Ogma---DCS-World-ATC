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
	d := t.TempDir()
	for _, f := range []string{hookFile(d), startFile(d)} {
		os.MkdirAll(filepath.Dir(f), 0o755)
	}
	if f, _ := startFiles(d); f != startFile(d) {
		t.Error("no script yet:", f)
	}
	os.WriteFile(hookFile(d), []byte(`io.open("demarrer.txt")`), 0o644)
	if f, other := startFiles(d); f != oldStartFile(d) || other != startFile(d) {
		t.Error("old script:", f, other)
	}
	os.WriteFile(hookFile(d), assets.HookLua, 0o644)
	if f, other := startFiles(d); f != startFile(d) || other != oldStartFile(d) {
		t.Error("current script:", f, other)
	}
	os.WriteFile(startFile(d), nil, 0o644)
	os.WriteFile(oldStartFile(d), nil, 0o644)
	if err := WriteStart(d, false); err != nil || store.Exists(startFile(d)) || store.Exists(oldStartFile(d)) {
		t.Error("start file left after unticking:", err)
	}
}
