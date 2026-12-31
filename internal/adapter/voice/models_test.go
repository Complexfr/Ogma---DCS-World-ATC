package voice

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"

	"ogma/internal/testkit"
)

// The online list and the program must announce the same files, and so must the
// list read by versions up to 0.47.1.
func TestPackList(t *testing.T) {
	read := func(name string, v any) {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(name, err)
		}
	}
	var l map[string]packSum
	read(testkit.Path("assets/packages.json"), &l)
	var old map[string]struct {
		URL  string `json:"url"`
		Sum  string `json:"sha256"`
		Size int64  `json:"taille"`
	}
	read(testkit.Path("assets/paquets.json"), &old)
	if len(old) != len(l) {
		t.Error("the two lists do not hold the same packs")
	}
	for k, o := range old {
		if packSum(o) != l[k] {
			t.Error("old and new lists differ for", k)
		}
	}
	for k, p := range Packs {
		if k == "lib" && runtime.GOOS != "windows" {
			continue
		}
		if n := l[k]; n.URL != p.URL || n.Sum != p.Sum || n.Size != p.Size {
			t.Error("list differs for", k)
		}
	}
}

func TestPackCurrent(t *testing.T) {
	body := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
	defer s.Close()
	defer func(u string) { packsURL = u }(packsURL)
	packsURL = s.URL
	p, sum := Packs["precis"], strings.Repeat("a", 64)
	body = `{"precis":{"url":"` + ghRel + `x.tar.bz2","sha256":"` + sum + `","size":5}}`
	if n := p.Current("precis"); n.Sum != sum || n.Size != 5 || n.Dir != p.Dir {
		t.Error("online list ignored", n)
	}
	for _, body = range []string{"", "<html>", `{}`, `{"precis":{"url":"https://ailleurs.example/x","sha256":"` + sum + `","size":5}}`, `{"precis":{"url":"` + ghRel + `x","sha256":"abc","size":5}}`} {
		if n := p.Current("precis"); n.Sum != p.Sum || n.URL != p.URL {
			t.Error("bad list accepted:", body)
		}
	}
}

func TestPackRefused(t *testing.T) {
	body := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
	defer s.Close()
	for _, c := range []struct {
		body string
		size int64
		want error
	}{{"<html>connecte-toi</html>", 9, errOther}, {"BZh9 longer than expected", 9, ErrReplaced}, {"BZh9 court", 99, ErrReplaced}} {
		body = c.body
		d := t.TempDir()
		p := pack{Dir: "x", URL: s.URL, Sum: strings.Repeat("0", 64), Size: c.size, Keep: hearing}
		if err := p.Fetch(d, func(int64, string) {}); err != c.want {
			t.Errorf("%q : %v", c.body, err)
		}
		if p.Ready(d) {
			t.Error("refused pack installed anyway")
		}
	}
}
