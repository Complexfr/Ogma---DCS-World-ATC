package update

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// Only the program Ogma downloaded is installed without asking.
func TestGenuine(t *testing.T) {
	dir, exe := t.TempDir(), filepath.Join(t.TempDir(), "Ogma-update.exe")
	write := func(s string) {
		if err := os.WriteFile(exe, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	write("MZ dropped by hand")
	if Genuine(dir, exe) {
		t.Error("unknown program accepted")
	}
	if err := expect(dir, sum("MZ published")); err != nil {
		t.Fatal(err)
	}
	if Genuine(dir, exe) {
		t.Error("other program accepted")
	}
	write("MZ published")
	if !Genuine(dir, exe) {
		t.Error("downloaded program refused")
	}
	if Genuine(dir, exe+"x") {
		t.Error("missing program accepted")
	}
	if err := expect(dir, ""); err != nil {
		t.Fatal(err)
	}
	if Genuine(dir, exe) {
		t.Error("empty checksum accepted")
	}
}
