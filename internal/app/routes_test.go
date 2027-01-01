package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"ogma/assets"
	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/testkit"
)

// window sends the requests of the page, without the network.
type window struct {
	h http.Handler
}

func (w window) ask(method, path, kind, body string) *httptest.ResponseRecorder {
	q := httptest.NewRequest(method, path, strings.NewReader(body))
	q.Host = core.UiAddr
	if kind != "" {
		q.Header.Set("Content-Type", kind)
	}
	r := httptest.NewRecorder()
	w.h.ServeHTTP(r, q)
	return r
}

// post sends JSON, and returns the answer and its error.
func (w window) post(t *testing.T, path, body string) (map[string]any, string) {
	t.Helper()
	r := w.ask("POST", path, "application/json", body)
	m := map[string]any{}
	if err := json.Unmarshal(r.Body.Bytes(), &m); r.Code != 200 || err != nil {
		t.Fatalf("%s %.80s: %d %.200s", path, body, r.Code, r.Body)
	}
	s, _ := m["error"].(string)
	return m, s
}

// Every address the pages use exists, and answers in the right format.
func TestRoutes(t *testing.T) {
	a := flownApp(t)
	a.Cfg.UI = "en"
	w := window{a.routes()}
	src, err := os.ReadFile(testkit.Path("internal/app/routes.go"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, x := range regexp.MustCompile(`HandleFunc\("GET (/[^"]*)", (a\.page)?`).FindAllStringSubmatch(string(src), -1) {
		path := strings.TrimSuffix(x[1], "{$}")
		if path == "/api/mission/meteo" || path == "/api/mission/fichier" { // Internet; a mission first
			continue
		}
		n++
		if path == "/i18n.js" { // the page gives its language and its version
			path += "?de-1"
		}
		r := w.ask("GET", path, "", "")
		b, kind := r.Body.Bytes(), r.Header().Get("Content-Type")
		if r.Code != 200 || r.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d, %v", path, r.Code, r.Header())
		}
		switch {
		case path == "/api/rapport":
			if _, err := zip.NewReader(bytes.NewReader(b), int64(len(b))); err != nil {
				t.Error(path, err)
			}
		case path == "/i18n.js?de-1", path == "/api/qr", path == "/api/rapport/texte", path == "/api/plan/formulaire":
		case strings.HasPrefix(path, "/api/"):
			if !json.Valid(b) || kind != "application/json" {
				t.Errorf("%s: %s %.100s", path, kind, b)
			}
		case x[2] != "", path == "/":
			if !strings.Contains(strings.ToLower(string(b[:min(len(b), 200)])), "<!doctype html") {
				t.Errorf("%s: %.100s", path, b)
			}
		}
	}
	if n < 35 {
		t.Errorf("only %d addresses tested", n)
	}
	// What the page sends is JSON: another site cannot send it with a plain form.
	for _, p := range []string{"/api/cmd", "/api/mission", "/api/plan", "/api/partage"} {
		if r := w.ask("POST", p, "text/plain", "{}"); r.Code != 415 {
			t.Errorf("%s accepts a form: %d", p, r.Code)
		}
	}
	for _, p := range []string{"/api/campagne", "/api/escadrille"} {
		if r := w.ask("POST", p, "application/json", "{"); r.Code != 400 {
			t.Errorf("%s: %d", p, r.Code)
		}
	}
}

// A campaign played from its page: created, mission made, results noted, stopped.
func TestCampaignPage(t *testing.T) {
	a := flownApp(t)
	w := window{a.routes()}
	do := func(do, arg string) (map[string]any, string) {
		b, _ := json.Marshal(map[string]string{"do": do, "arg": arg})
		return w.post(t, "/api/campagne", string(b))
	}
	view := func() (v struct {
		On, Speak any
		C         struct {
			Next struct {
				N    int
				Made bool
			}
		}
	}) {
		json.Unmarshal(w.ask("GET", "/api/campagne", "", "").Body.Bytes(), &v)
		return
	}
	for _, x := range [][2]string{{"make", ""}, {"new", "{"}, {"new", `{"Map":"Lune"}`}, {"zut", ""}} {
		if _, e := do(x[0], x[1]); e == "" {
			t.Errorf("%v accepted", x)
		}
	}
	if view().On != false {
		t.Error("a campaign nobody asked for")
	}
	ask := `{"Map":"Caucase","Base":"Batumi","Plane":"FA-18C_hornet","Side":"blue","Seats":1,"Level":1,"Len":4}`
	if _, e := do("new", ask); e != "" {
		t.Fatal(e)
	}
	if _, e := do("new", ask); e == "" {
		t.Error("two campaigns at the same time")
	}
	if r := w.ask("GET", "/api/mission/fichier", "", ""); r.Code != 404 {
		t.Error("a mission before it is made:", r.Code)
	}
	m, e := do("make", "")
	if e != "" || m["brief"] == "" {
		t.Fatal(m, e)
	}
	r := w.ask("GET", "/api/mission/fichier", "", "")
	if r.Code != 200 || !strings.Contains(r.Header().Get("Content-Disposition"), ".miz") || !strings.Contains(testkit.MizPart(t, r.Body.Bytes(), "mission"), `["theatre"] = "Caucasus"`) {
		t.Error("the mission is not given:", r.Code, r.Header())
	}
	v := view()
	if !v.C.Next.Made || v.Speak == nil || v.Speak == "" {
		t.Errorf("%+v", v)
	}
	if _, e := do("result", "ok"); e == "" && view().C.Next.N == v.C.Next.N {
		t.Error("the result does not count")
	}
	if _, e := do("stop", ""); e != "" || view().On != false {
		t.Error("not stopped:", e)
	}
}

// The mission page: choices offered, mission made, unreadable requests refused.
func TestMissionPage(t *testing.T) {
	a := flownApp(t)
	w := window{a.routes()}
	if m, e := w.post(t, "/api/mission", `{"map":"Lune"}`); e == "" {
		t.Error(m)
	}
	var l struct{ Maps []struct{ Name string } }
	b := w.ask("GET", "/api/mission/choix", "", "").Body.Bytes()
	if json.Unmarshal(b, &l); !bytes.Contains(b, []byte("Batumi")) {
		t.Errorf("%.200s", b)
	}
	if _, e := w.post(t, "/api/mission", `{}`); e == "" {
		t.Error("an empty mission is made")
	}
	if r := w.ask("GET", "/api/mission/meteo?map=Caucase&field=Nowhere", "", ""); !strings.Contains(r.Body.String(), "inconnu") {
		t.Error(r.Body)
	}
}

// The flight plan, the squadron and the shared settings, from their pages.
func TestOtherPages(t *testing.T) {
	a := flownApp(t)
	w := window{a.routes()}
	if _, e := w.post(t, "/api/plan", "zut"); e == "" {
		t.Error("unreadable plan accepted")
	}
	if m, e := w.post(t, "/api/plan", `{"do":"file","plan":{"call":"Colt 1-1","plane":"F-16C_50","map":"Caucase","dep":"Batumi","dest":"Kutaisi","rules":"IFR","level":15000}}`); e != "" {
		t.Error(m, e)
	}
	if s := w.ask("GET", "/api/plan", "", "").Body.String(); !strings.Contains(s, "Kutaisi") {
		t.Errorf("%.300s", s)
	}
	if m, e := w.post(t, "/api/plan", `{"do":"withdraw"}`); e != "" || m["ok"] == "" {
		t.Error(m, e)
	}

	if _, e := w.post(t, "/api/escadrille", `{"do":"name","arg":"Les Cigognes"}`); e != "" {
		t.Error(e)
	}
	if s := w.ask("GET", "/api/escadrille", "", "").Body.String(); !strings.Contains(s, "Les Cigognes") {
		t.Errorf("%.300s", s)
	}
	for _, x := range []string{`{"do":"add","arg":"not a card"}`, `{"do":"zut"}`} {
		if _, e := w.post(t, "/api/escadrille", x); e == "" {
			t.Error(x, "accepted")
		}
	}

	r := w.ask("GET", "/api/partage/fichier?parts=codes,realisme", "", "")
	if !strings.Contains(r.Header().Get("Content-Disposition"), "Ogma-settings.json") || strings.Contains(r.Body.String(), "Zorglub") {
		t.Error("shared settings:", r.Header(), r.Body)
	}
	file := r.Body.String()
	if _, e := w.post(t, "/api/partage", "{"); e == "" {
		t.Error("unreadable settings accepted")
	}
	if m, e := w.post(t, "/api/partage", file); e != "" || m["parts"] == nil {
		t.Error(m, e)
	}
	if m, e := w.post(t, "/api/partage?parts=realisme", file); e != "" || m["ok"] != true {
		t.Error(m, e)
	}
}

// Every command of the window, with values it can receive.
func TestCommands(t *testing.T) {
	a := flownApp(t)
	exit := core.Exit
	left := make(chan bool, 1)
	core.Exit = func() { left <- true }
	defer func() { core.Exit = exit }()
	do := func(cmd, arg string) error {
		b, _ := json.Marshal(map[string]string{"cmd": cmd, "arg": arg})
		return a.command(b)
	}
	for _, x := range []struct {
		cmd, arg, err string
		ok            func() bool
	}{
		{"zut", "", "inconnue", nil},
		{"defaut", "the runway is wrong", "", func() bool { return len(a.Defects.List) == 1 }},
		{"defauts-zero", "", "", func() bool { return len(a.Defects.List) == 0 }},
		{"vu", "", "", nil},
		{"check", "next", "", nil},
		{"mission-stop", "", "", func() bool { return a.E.Tasks.Mission == nil }},
		{"srs-suivre", "", "", nil},
		{"unbind", "", "", func() bool { return a.Cfg.PTT.Key == 0 }},
		{"unbind", "joy", "", nil},
		{"capture", "zut", "", func() bool { return a.Voices.Capture == "" }},
		{"place", "parking", "", nil},
		{"piste", "", "", nil},
		{"raid", "10,20", "illisible", nil},
		{"raid", "10,NaN,30", "illisible", nil},
		{"raid", "10,20,1", "entre 3 et 180", nil},
		{"raid", "10,20,30", "", func() bool {
			a.E.Air.Raid.Slots = []*desk.RaidSlot{{E: a.E.State, Role: "strike"}} // a flight joins
			return a.Raid.TacView()["raid"] != nil
		}},
		{"raid", "10,20,45", "", func() bool { // later: the flight stays, with a new time
			r := a.E.Air.Raid
			in := time.Until(r.TOT) // rounded up to a whole minute
			return len(r.Slots) == 1 && r.Slots[0].Tot.Equal(r.TOT) && in > 44*time.Minute && in <= 46*time.Minute
		}},
		{"raid", "stop", "", func() bool { return a.Raid.TacView()["raid"] == nil }},
		{"codes-nouveaux", "", "", func() bool { return a.Cfg.Auth.Table != "" && a.Codes.AuthView()["ask"] != "" }},
		{"codes-planche", "", "liaison DCS", nil},
		{"install", "nowhere", "introuvable", nil},
		{"uninstall", "nowhere", "introuvable", nil},
		{"installall", "", "aucun profil", nil},
		{"sous-titre", "", "pas actifs", nil},
		{"atis", "", "téléchargées", nil},
		{"mettre-a-jour", "", "aucune mise à jour", nil},
		{"calibrer-regler", "", "pas prête", nil},
		{"appris-oublie", "x", "", nil},
		{"appris-envoye", "non", "", nil},
		{"carnet-zero", "", "", func() bool { return len(a.Logbooks.Lb.L) == 0 }},
		{"vols-zero", "", "", nil},
		{"calibrer-normal", "", "", func() bool { return a.Cfg.Tune.Model == "" && a.Calibration.TuneText != "" }},
		{"reset", "", "", nil},
	} {
		err := do(x.cmd, x.arg)
		if (err == nil) != (x.err == "") || err != nil && !strings.Contains(err.Error(), x.err) {
			t.Errorf("%s %s: %v instead of %q", x.cmd, x.arg, err, x.err)
		}
		if x.ok != nil && !core.Locked(a.State, x.ok) {
			t.Errorf("%s %s: no effect", x.cmd, x.arg)
		}
	}
	if a.command([]byte(`{"cmd":"codes","config":{"table":3}}`)) == nil {
		t.Error("unreadable codes accepted")
	}
	if err := a.command([]byte(`{"cmd":"codes","config":{"on":false}}`)); err != nil {
		t.Error(err)
	}
	if runtime.GOOS != "windows" { // it would wait for a real key
		do("capture", "key")
		soon(t, "the search for a key ends", func() bool { return core.Locked(a.State, func() bool { return a.Voices.Capture == "" }) })
	}
	do("quit", "")
	select {
	case <-left:
	case <-time.After(5 * time.Second):
		t.Error("Ogma does not close")
	}
}

// dcsProfile is a folder like the one DCS writes in Saved Games.
func dcsProfile(t *testing.T) string {
	base, old := t.TempDir(), dcs.SavedGames
	dcs.SavedGames = func() []string { return []string{base} }
	t.Cleanup(func() { dcs.SavedGames = old })
	d := filepath.Join(base, "DCS")
	if err := os.MkdirAll(filepath.Join(d, "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

// The link is installed in a DCS profile, with the board of the codes, then removed.
func TestInstallCommand(t *testing.T) {
	a := flownApp(t)
	d := dcsProfile(t)
	do := func(cmd, arg string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"cmd": cmd, "arg": arg})
		if err := a.command(b); err != nil {
			t.Fatal(cmd, err)
		}
	}
	do("install", d)
	hook := filepath.Join(d, "Scripts", "Hooks", "OgmaHook.lua")
	if _, err := os.Stat(hook); err != nil {
		t.Fatal(err)
	}
	do("codes-nouveaux", "")
	do("codes-planche", "")
	do("uninstall", d)
	if _, err := os.Stat(hook); err == nil {
		t.Error("the link stays")
	}
	do("installall", "")
	if _, err := os.Stat(hook); err != nil {
		t.Error(err)
	}
}

// The page has no browser to run in here: this keeps the line that takes hidden fields out of the
// check of the form. Without it, one of them out of its limits blocks the button without a word.
func TestHiddenMissionFields(t *testing.T) {
	p := string(assets.MissionBuilder)
	for _, s := range []string{"e.disabled=!!e.closest('[hidden]')", "Un réglage est hors limites"} {
		if !strings.Contains(p, s) {
			t.Errorf("%q is missing from the page", s)
		}
	}
}
