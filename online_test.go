package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"v0.20.0", "0.9.0", true}, {"0.18.1", "0.18.0", true}, {"0.18.0", "0.18.0", false}, {"0.17.9", "0.18.0", false}, {"beta", "0.18.0", false}, {"1.0", "0.18.0", false}} {
		if newer(c.a, c.b) != c.want {
			t.Error(c)
		}
	}
}

func TestOnlineUpdate(t *testing.T) {
	exe := []byte("MZ nouvelle version")
	sum := sha256.Sum256(exe)
	digest, tag := "sha256:"+hex.EncodeToString(sum[:]), "v99.0.0"
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Ogma.exe" {
			w.Write(exe)
			return
		}
		if r.URL.Path != "/repos/x/ogma/releases/latest" {
			w.WriteHeader(404)
			return
		}
		fmt.Fprintf(w, `{"tag_name":%q,"body":"notes","assets":[{"name":"Ogma.exe","size":%d,"digest":%q,"browser_download_url":"%s/Ogma.exe"}]}`, tag, len(exe), digest, s.URL)
	}))
	defer s.Close()
	defer func(a, b string) { updateRepo, updateAPI = a, b }(updateRepo, updateAPI)
	updateRepo, updateAPI = "x/ogma", s.URL
	v, err := lastRelease()
	if err != nil || v == nil || v.Version != "99.0.0" {
		t.Fatal(v, err)
	}
	dst := filepath.Join(t.TempDir(), "Ogma-update.exe")
	if err := v.download(dst, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != string(exe) {
		t.Fatal("content")
	}
	os.Remove(dst)
	exe = []byte("MZ tampered version")
	if v.download(dst, func(int64) {}) == nil {
		t.Error("modified file accepted")
	}
	if l, _ := filepath.Glob(filepath.Dir(dst) + "/*"); len(l) != 0 {
		t.Error("leftover files", l)
	}
	tag = "v" + version
	if v, err := lastRelease(); v != nil || err != nil {
		t.Error("same version offered", v, err)
	}
	tag, digest = "v99.0.0", ""
	if _, err := lastRelease(); err == nil {
		t.Error("version without checksum accepted")
	}
	updateRepo = "absent/ogma"
	if _, err := lastRelease(); err == nil {
		t.Error("repository missing")
	}
}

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
	defer func(a, b, c string) { updateRepo, updateAPI, updateRaw = a, b, c }(updateRepo, updateAPI, updateRaw)
	updateRepo, updateAPI, updateRaw = "x/ogma", s.URL, s.URL
	line := func(v, c, h string) string {
		return fmt.Sprintf(`{"version":%q,"commit":%q,"sha256":%q,"taille":%d}`, v, c, h, len(exe))
	}
	good := hex.EncodeToString(sum[:])
	json = line("99.0.1", commit, good)
	a := &App{}
	if err := a.lookOnline(); err != nil || a.online == nil || a.online.Version != "99.0.1" || a.upErr != "" {
		t.Fatal(err, a.online, a.upErr)
	}
	dst := filepath.Join(t.TempDir(), "Ogma-update.exe")
	if err := a.online.download(dst, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	json = line("99.0.1", commit, strings.Repeat("0", 64))
	if v, err := lastVersion(); err != nil || v.download(dst+"2", func(int64) {}) == nil {
		t.Error("non-matching program accepted", err)
	}
	json = line(version, commit, good)
	if v, err := lastVersion(); v != nil || err != nil {
		t.Error("up to date:", v, err)
	}
	for _, bad := range []string{"", "{", line("99.0.1", "../autre", good), line("99.0.1", commit, "")} {
		json = bad
		a = &App{}
		if a.lookOnline() == nil || !strings.Contains(a.upErr, "99.0.0 existe") {
			t.Errorf("%q : %q", bad, a.upErr)
		}
		if l, _ := a.onlineView()["link"].(string); !strings.HasSuffix(l, "/raw/telechargement/Ogma.exe") {
			t.Error("direct link", l)
		}
	}
	dead = true
	if a = (&App{}); a.lookOnline() == nil || a.upErr == "" {
		t.Error("failure not reported")
	}
}
