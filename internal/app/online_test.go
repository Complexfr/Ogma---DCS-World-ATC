package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ogma/internal/adapter/online"
)

// The prepared version is enough: nothing to attach by hand on the releases page.
func TestBranchUpdate(t *testing.T) {
	exe := []byte("MZ prepared version")
	sum := sha256.Sum256(exe)
	commit := strings.Repeat("ab", 20)
	json, tag, dead := "", "v99.0.0", false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case dead:
			w.WriteHeader(500)
		case r.URL.Path == "/x/ogma/telechargement/version.json" && json != "":
			fmt.Fprint(w, json)
		case r.URL.Path == "/x/ogma/"+commit+"/Ogma.exe":
			w.Write(exe)
		case r.URL.Path == "/repos/x/ogma/releases/latest":
			fmt.Fprintf(w, `{"tag_name":%q,"assets":[]}`, tag) // the 27/12 case
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	defer func(a, b, c string) { online.UpdateRepo, online.UpdateAPI, online.UpdateRaw = a, b, c }(online.UpdateRepo, online.UpdateAPI, online.UpdateRaw)
	online.UpdateRepo, online.UpdateAPI, online.UpdateRaw = "x/ogma", s.URL, s.URL
	line := func(v, c, h string) string {
		return fmt.Sprintf(`{"version":%q,"commit":%q,"sha256":%q,"taille":%d}`, v, c, h, len(exe))
	}
	good := hex.EncodeToString(sum[:])
	json = line("99.0.1", commit, good)
	a := emptyApp()
	if err := a.Updates.LookOnline(); err != nil || a.Updates.Online == nil || a.Updates.Online.Version != "99.0.1" || a.Updates.UpErr != "" {
		t.Fatal(err, a.Updates.Online, a.Updates.UpErr)
	}
	dst := filepath.Join(t.TempDir(), "Ogma-update.exe")
	if err := a.Updates.Online.Download(dst, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	json = line("99.0.1", commit, strings.Repeat("0", 64))
	if v, err := online.LastVersion(); err != nil || v.Download(dst+"2", func(int64) {}) == nil {
		t.Error("non-matching program accepted", err)
	}
	json = line(online.Version, commit, good)
	if v, err := online.LastVersion(); v != nil || err != nil {
		t.Error("up to date:", v, err)
	}
	for _, bad := range []string{"", "{", line("99.0.1", "../autre", good), line("99.0.1", commit, "")} {
		json = bad
		a = emptyApp()
		if a.Updates.LookOnline() == nil || !strings.Contains(a.Updates.UpErr, "99.0.0 existe") {
			t.Errorf("%q : %q", bad, a.Updates.UpErr)
		}
		if l, _ := a.Updates.OnlineView()["link"].(string); !strings.HasSuffix(l, "/raw/telechargement/Ogma.exe") {
			t.Error("direct link", l)
		}
	}
	dead = true
	if a = emptyApp(); a.Updates.LookOnline() == nil || a.Updates.UpErr == "" {
		t.Error("failure not reported")
	}
}
