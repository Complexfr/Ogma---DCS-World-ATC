package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	dst := filepath.Join(t.TempDir(), "Ogma-maj.exe")
	if err := v.download(dst, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != string(exe) {
		t.Fatal("contenu")
	}
	os.Remove(dst)
	exe = []byte("MZ version trafiquée")
	if v.download(dst, func(int64) {}) == nil {
		t.Error("fichier modifié accepté")
	}
	if l, _ := filepath.Glob(filepath.Dir(dst) + "/*"); len(l) != 0 {
		t.Error("fichiers restants", l)
	}
	tag = "v" + version
	if v, err := lastRelease(); v != nil || err != nil {
		t.Error("même version proposée", v, err)
	}
	tag, digest = "v99.0.0", ""
	if _, err := lastRelease(); err == nil {
		t.Error("version sans empreinte acceptée")
	}
	updateRepo = "absent/ogma"
	if _, err := lastRelease(); err == nil {
		t.Error("dépôt absent")
	}
}
