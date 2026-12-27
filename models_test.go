package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
)

// La liste en ligne et le programme doivent annoncer les mêmes fichiers.
func TestPackList(t *testing.T) {
	b, err := os.ReadFile("assets/paquets.json")
	if err != nil {
		t.Fatal(err)
	}
	var l map[string]packSum
	if err := json.Unmarshal(b, &l); err != nil {
		t.Fatal(err)
	}
	for k, p := range packs {
		if k == "lib" && runtime.GOOS != "windows" {
			continue
		}
		if n := l[k]; n.URL != p.URL || n.Sum != p.Sum || n.Size != p.Size {
			t.Error("liste différente pour", k)
		}
	}
}

func TestPackCurrent(t *testing.T) {
	body := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
	defer s.Close()
	defer func(u string) { packsURL = u }(packsURL)
	packsURL = s.URL
	p, sum := packs["precis"], strings.Repeat("a", 64)
	body = `{"precis":{"url":"` + ghRel + `x.tar.bz2","sha256":"` + sum + `","taille":5}}`
	if n := p.current("precis"); n.Sum != sum || n.Size != 5 || n.Dir != p.Dir {
		t.Error("liste en ligne ignorée", n)
	}
	for _, body = range []string{"", "<html>", `{}`, `{"precis":{"url":"https://ailleurs.example/x","sha256":"` + sum + `","taille":5}}`, `{"precis":{"url":"` + ghRel + `x","sha256":"abc","taille":5}}`} {
		if n := p.current("precis"); n.Sum != p.Sum || n.URL != p.URL {
			t.Error("liste douteuse acceptée :", body)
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
	}{{"<html>connecte-toi</html>", 9, errOther}, {"BZh9 plus long que prévu", 9, errReplaced}, {"BZh9 court", 99, errReplaced}} {
		body = c.body
		d := t.TempDir()
		p := pack{Dir: "x", URL: s.URL, Sum: strings.Repeat("0", 64), Size: c.size, Keep: hearing}
		if err := p.fetch(d, func(int64, string) {}); err != c.want {
			t.Errorf("%q : %v", c.body, err)
		}
		if p.ready(d) {
			t.Error("paquet refusé pourtant installé")
		}
	}
}
