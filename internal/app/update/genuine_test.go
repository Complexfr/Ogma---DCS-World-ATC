package update

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"ogma/internal/adapter/online"
)

// Only the program Ogma downloaded is installed without asking, and only to go forward.
func TestGenuine(t *testing.T) {
	defer func(s string) { online.Version = s }(online.Version)
	online.Version = "1.2.0"
	dir, exe := t.TempDir(), filepath.Join(t.TempDir(), "Ogma-update.exe")
	put := func(s string) {
		if err := os.WriteFile(exe, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	note := func(version, s string) {
		h := sha256.Sum256([]byte(s))
		if err := keep(dir, published{Version: version, Sum: hex.EncodeToString(h[:]), Size: int64(len(s))}); err != nil {
			t.Fatal(err)
		}
	}
	put("MZ published")
	if Genuine(dir, exe) {
		t.Error("unknown program accepted")
	}
	note("1.3.0", "MZ published")
	if !Genuine(dir, exe) {
		t.Error("downloaded program refused")
	}
	if Genuine(dir, exe+"x") {
		t.Error("missing program accepted")
	}
	for _, s := range []string{"MZ publisheD", "MZ published, longer"} {
		if put(s); Genuine(dir, exe) {
			t.Errorf("other program accepted: %s", s)
		}
	}
	put("MZ published")
	for _, v := range []string{"1.2.0", "1.1.9", ""} { // the player installed a newer version by hand since
		if note(v, "MZ published"); Genuine(dir, exe) {
			t.Errorf("version %q accepted over %s", v, online.Version)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, sumFile), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Genuine(dir, exe) {
		t.Error("unreadable record accepted")
	}
}
