package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/app/update"
)

// The player asks for the update, then closes Ogma: it is installed at the next start,
// because Ogma knows it. Once changed, it no longer is.
func TestUpgradeClosed(t *testing.T) {
	dst := desktop.UpdateFile()
	if dst == "" {
		t.Skip("updates are for Windows only")
	}
	for _, f := range []string{dst, dst + ".part"} { // both are written, then deleted
		if store.Exists(f) {
			t.Fatalf("%s already exists: run the test from another folder", f)
		}
	}
	exe := "MZ" + strings.Repeat("x", 2<<20)
	h := sha256.Sum256([]byte(exe))
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/version.json") {
			fmt.Fprintf(w, `{"version":"99.0.0","commit":%q,"sha256":%q,"taille":%d}`, strings.Repeat("ab", 20), hex.EncodeToString(h[:]), len(exe))
			return
		}
		fmt.Fprint(w, exe)
	}))
	defer s.Close()
	defer func(s string) { online.UpdateRaw = s }(online.UpdateRaw)
	online.UpdateRaw = s.URL
	defer os.Remove(dst)
	a := emptyApp()
	a.Dir = t.TempDir()
	v, err := online.LastVersion()
	if err != nil {
		t.Fatal(err)
	}
	a.Updates.Online = v
	a.Life.Stop() // closing: the download ends, nothing is started
	if err := a.Updates.Upgrade(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); !update.Genuine(a.Dir, dst); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the downloaded update is not recognised")
		}
	}
	old := time.Now().Add(-time.Minute)
	if os.Chtimes(dst, old, old); update.Waiting(a.Dir) != dst {
		t.Error("not installed at the next start")
	}
	if err := os.WriteFile(dst, []byte(exe[:len(exe)-1]+"y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if os.Chtimes(dst, old, old); update.Waiting(a.Dir) != "" {
		t.Error("changed program installed without asking")
	}
}
