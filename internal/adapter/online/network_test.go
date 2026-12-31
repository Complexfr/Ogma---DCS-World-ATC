package online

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

// github replaces the site for a test.
func github(t *testing.T, h http.HandlerFunc) *httptest.Server {
	s := httptest.NewServer(h)
	a, b, c := UpdateRepo, UpdateAPI, UpdateRaw
	UpdateRepo, UpdateAPI, UpdateRaw = "x/ogma", s.URL, s.URL
	t.Cleanup(func() { UpdateRepo, UpdateAPI, UpdateRaw = a, b, c; s.Close() })
	return s
}

func TestDownloadBroken(t *testing.T) {
	exe := strings.Repeat("MZ", 5000)
	sum := sha256.Sum256([]byte(exe))
	for name, h := range map[string]http.HandlerFunc{
		"cut": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", fmt.Sprint(len(exe)))
			fmt.Fprint(w, exe[:100])
			panic(http.ErrAbortHandler)
		},
		"too short": func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, exe[:100]) },
		"too long":  func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, exe, strings.Repeat("x", 1<<20)) },
		"absent":    http.NotFound,
		"a page":    func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>Wi-Fi: sign in</html>") },
	} {
		s := httptest.NewServer(h)
		dir := t.TempDir()
		dst, most := filepath.Join(dir, "Ogma-update.exe"), int64(0)
		v := Release{url: s.URL, sum: hex.EncodeToString(sum[:]), Size: int64(len(exe))}
		if v.Download(dst, func(n int64) { most = max(most, n) }) == nil {
			t.Error(name, ": accepted")
		}
		if l, _ := os.ReadDir(dir); len(l) != 0 {
			t.Error(name, ": leftover files", l)
		}
		if most > v.Size+1 {
			t.Error(name, ": keeps downloading beyond the announced size:", most)
		}
		s.Close()
	}
}

// version.json comes from the network: only a complete and coherent one is followed.
func TestBranchVersionBad(t *testing.T) {
	sum, commit := strings.Repeat("a", 64), strings.Repeat("b", 40)
	body := ""
	github(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/version.json") {
			fmt.Fprint(w, body)
			return
		}
		w.WriteHeader(500)
	})
	line := func(version, commit, sum string, size int64) string {
		return fmt.Sprintf(`{"version":%q,"commit":%q,"sha256":%q,"taille":%d}`, version, commit, sum, size)
	}
	for _, body = range []string{"", "{", "null", "[]", "<html>", line("99.0.0", "main", sum, 9), line("99.0.0", "../../"+commit[:34], sum, 9), line("99.0.0", commit, "", 9), line("99.0.0", commit, sum, 0),
		line("99.0.0", commit, sum, -1), line("99.0.0", commit, sum, updateMax), line("latest", commit, sum, 9)} {
		if v, err := LastVersion(); v != nil || err == nil {
			t.Errorf("%s: %+v, %v", body, v, err)
		}
	}
	body = line("99.0.0", commit, sum, 9)
	if v, err := LastVersion(); err != nil || v == nil || !strings.Contains(v.url, "/"+commit+"/Ogma.exe") {
		t.Errorf("good version refused: %+v, %v", v, err)
	}
}
