package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
)

func TestShare(t *testing.T) {
	a, b := newApp(t.TempDir()), newApp(t.TempDir())
	a.cfg.Callsign, a.cfg.Pilot, a.cfg.TacviewPw, a.cfg.PhoneKey, a.cfg.Mic = "Secret 1-1", "MonPseudo", "motdepasse", "cletelephone", "MicroUn"
	a.cfg.SrsAddr, a.cfg.Slips, a.cfg.Lang = "srs.exemple.fr:5002", false, "fr"
	if err := a.setAuth(tactical.NewAuth(model.Auth{})); err != nil {
		t.Fatal(err)
	}
	a.e.Raids.NewRaid(42, 42, 60, "Pont")
	checks := "[F-16C]\n= pret | Ready | Prêt\nFuel = set | Carburant = réglé\n"
	proc := "[Caucase|Batumi]\ncircuit 1500\n"
	os.WriteFile(filepath.Join(a.dir, "checklists.txt"), []byte(checks), 0o644)
	os.WriteFile(filepath.Join(a.dir, "procedures.txt"), []byte(proc), 0o644)

	all := map[string]bool{}
	s := a.shareAll()
	for _, p := range s.parts() {
		all[p.Key] = true
	}
	if len(all) != 7 { // everything except the airfield, left on automatic
		t.Errorf("parts: %v", all)
	}
	raw, _ := json.Marshal(s.keep(all))
	for _, x := range []string{"Secret", "MonPseudo", "motdepasse", "cletelephone", "MicroUn"} {
		if strings.Contains(string(raw), x) {
			t.Errorf("%s in the shared file", x)
		}
	}

	b.cfg.Callsign = "Viper 2-1"
	os.WriteFile(filepath.Join(b.dir, "checklists.txt"), []byte("les miennes"), 0o644)
	r, err := readShare(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.shareApply(r.keep(all)); err != nil {
		t.Fatal(err)
	}
	if b.cfg.Callsign != "Viper 2-1" || b.cfg.SrsAddr != "srs.exemple.fr:5002" || b.cfg.Slips || b.cfg.Lang != "fr" || !b.cfg.Relief {
		t.Errorf("settings: %+v", b.cfg)
	}
	if b.cfg.Auth.Table != a.cfg.Auth.Table || b.cfg.Auth.On {
		t.Error("codes")
	}
	if x := b.e.Air.Raid; x == nil || x.Name != "Pont" || x.TOT.Sub(a.e.Air.Raid.TOT).Abs() > 2*time.Second {
		t.Errorf("raid: %+v", x)
	}
	read := func(n string) string { b, _ := os.ReadFile(filepath.Join(b.dir, n)); return string(b) }
	if read("checklists.txt") != checks || read("checklists.txt.bak") != "les miennes" || read("procedures.txt") != proc || read("config.json.bak") == "" {
		t.Error("files or copies")
	}
	// A single ticked part leaves the rest alone.
	c := newApp(t.TempDir())
	c.shareApply(r.keep(map[string]bool{"langue": true}))
	if c.cfg.Lang != "fr" || c.cfg.SrsAddr != "127.0.0.1:5002" || !c.cfg.Slips || c.cfg.Auth.Table != "" {
		t.Error("an unticked part was applied")
	}
}

func TestShareBad(t *testing.T) {
	for _, x := range []string{"", "{}", "[]", `{"ogma":"autre"}`, strings.Repeat("a", shareMax+1)} {
		if _, err := readShare([]byte(x)); err == nil {
			t.Errorf("accepted: %.20q", x)
		}
	}
	s, err := readShare([]byte(`{"ogma":"` + shareTag + `","theatre":"Lune|Mer","lang":"xx","srsAddr":"http://a/b:80","realisme":{"phone":true,"tacviewOn":true,"slips":true},
	"zones":[{"map":"Lune","name":"a","radius":5},{"map":"Caucase","name":"<b>","lat":42,"lon":42,"radius":5},{"map":"Caucase","name":"c","lat":999,"lon":42,"radius":5},{"map":"Caucase","name":"d","lat":42,"lon":42,"radius":5000}],
	"codes":{"table":"zut","mode":"table"},"raid":{"map":"Caucase","lat":42,"lon":42,"tot":"2020-01-01T00:00:00Z"},"checklists":"rien","procedures":"rien","phoneKey":"x","dir":"../.."}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Theatre != "" || s.Lang != "" || s.SrsAddr != "" || len(s.Real) != 1 || s.Auth != nil || s.Raid != nil || s.Checks != "" || s.Procedure != "" {
		t.Errorf("kept: %+v", s)
	}
}
