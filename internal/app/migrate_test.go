package app

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/reports"
	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/nlu"
	"ogma/internal/testkit"
)

// The files of a flight that could not be renamed are still read, listed and deleted.
func TestOldFlightFiles(t *testing.T) {
	a := newApp(t.TempDir())
	os.MkdirAll(store.FlightDir(a.Dir), 0o755)
	base := filepath.Join(store.FlightDir(a.Dir), "2026-12-01 10-00-00")
	for _, x := range []string{".json", ".enreg", ".rejoue", ".trajet"} {
		os.WriteFile(base+x, []byte("{}"), 0o644)
	}
	id := filepath.Base(base)
	if logs.RecPath(a.Dir, id) != base+".enreg" || logs.RerunPath(a.Dir, id) != base+".rejoue" || logs.TrailPath(a.Dir, id) != base+".trajet" {
		t.Error("old extensions not read")
	}
	if l := store.FlightIDs(a.Dir, ".rec"); len(l) != 1 || l[0] != id || !logs.RerunNeeded(a.Dir, "") {
		t.Error("recording not listed:", l)
	}
	a.Reviews.ClearFlights()
	if l, _ := os.ReadDir(store.FlightDir(a.Dir)); len(l) != 0 {
		t.Error("files left after deletion:", l)
	}
}

// Deleting the flights leaves nothing behind: neither a recording without a summary,
// nor what could not leave the old folder.
func TestClearEveryFlight(t *testing.T) {
	a := newApp(t.TempDir())
	var l []string
	for _, f := range []string{"flights/2026-12-01 10-00-00.rec", "flights/2026-12-02 10-00-00.json", "vols/2026-12-02 10-00-00.enreg", "vols/2026-12-03 10-00-00.trajet", "vols/2026-12-04 10-00-00.json"} {
		f = filepath.Join(a.Dir, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte("{}"), 0o644)
		l = append(l, f)
	}
	if n := store.FlightIDs(a.Dir, ".rec"); len(n) != 2 || logs.RecPath(a.Dir, n[1]) != l[2] {
		t.Error("recordings not listed:", n)
	}
	if n := store.FlightFiles(a.Dir, ".json"); len(n) != 2 || n[1] != l[4] {
		t.Error("flights not listed:", n)
	}
	if err := a.Reviews.ClearFlights(); err != nil {
		t.Error(err)
	}
	for _, f := range l {
		if store.Exists(f) {
			t.Error("left after deletion:", f)
		}
	}
	// A failure is reported.
	os.MkdirAll(filepath.Join(a.Dir, "flights", "2026-12-05 10-00-00.json", "x"), 0o755)
	if a.Reviews.ClearFlights() == nil {
		t.Error("failure not reported")
	}
}

// Neither clearing nor the limit on the number of flights touches a file that is not a
// flight, even when the folder is a link to another one.
func TestFlightsLeaveOthers(t *testing.T) {
	a, away := newApp(t.TempDir()), t.TempDir()
	put := func(f string) string {
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	stay := []string{put(filepath.Join(away, "settings.json")), put(filepath.Join(away, "song.enreg")), put(filepath.Join(a.Dir, "flights", "001-personal.rec"))}
	gone := []string{put(filepath.Join(away, "2026-12-01 10-00-00.enreg")), put(filepath.Join(a.Dir, "flights", "2025-01-01 10-00-00.rec"))}
	link := filepath.Join(a.Dir, "vols")
	if runtime.GOOS == "windows" {
		if b, err := exec.Command("cmd", "/c", "mklink", "/J", link, away).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	} else if err := os.Symlink(away, link); err != nil {
		t.Fatal(err)
	}
	store.MigrateData(a.Dir)
	for i := range config.Review.Flights {
		put(filepath.Join(a.Dir, "flights", fmt.Sprintf("2026-01-01 10-00-%02d.json", i)))
	}
	f := a.Session.Flight()
	f.Said, f.Dirty = 1, true
	a.Session.SaveFlight()
	if n := store.FlightIDs(a.Dir, ".json"); len(n) != config.Review.Flights || n[len(n)-1] != f.ID || store.Exists(gone[1]) {
		t.Error("limit not applied:", len(n))
	}
	f.ID, f.Dirty = "2025-06-01 10-00-00", true // the clock of the PC went forward since
	if a.Session.SaveFlight(); !store.Exists(store.FlightPath(a.Dir, f.ID, ".json")) {
		t.Error("the flight in progress was deleted")
	}
	if err := a.Reviews.ClearFlights(); err != nil || store.HasFlights(a.Dir) {
		t.Error("flights left:", err)
	}
	for _, f := range stay {
		if !store.Exists(f) {
			t.Error("deleted:", f)
		}
	}
	if l, _ := filepath.Glob(filepath.Join(away, "2026-*")); len(l) > 0 {
		t.Error("flight left behind the link:", l)
	}
}

// What was cleared does not come back from an old copy at the next start.
func TestClearOldCopies(t *testing.T) {
	d := t.TempDir()
	for _, f := range []string{"calibration/1.wav", "calibration/results.json", "calibrage/1.wav", "calibrage/2.wav", "calibrage/resultats.json", "defects.jsonl", "defauts.jsonl"} {
		f = filepath.Join(d, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte(`{"0":{"heard":"x"},"text":"old remark"}`), 0o644)
	}
	a := newApp(d)
	if err := a.Calibration.CalibClear(); err != nil {
		t.Error(err)
	}
	if err := a.Defects.ClearDefects(); err != nil {
		t.Error(err)
	}
	a = newApp(d)
	a.Calibration.LoadCalib()
	if l := a.Calibration.CalibCases(); len(l) != 0 || len(a.Calibration.Calib) != 0 || len(logs.ReadDefects(a.Defects.DefectFile())) != 0 {
		t.Error("back after a restart:", len(l), a.Calibration.Calib)
	}
	if strings.Contains(a.Reports.ReportText(), "old remark") {
		t.Error("old remark in the report")
	}
	// A failure is reported.
	os.MkdirAll(filepath.Join(d, "defauts.jsonl", "x"), 0o755)
	if a.Defects.ClearDefects() == nil {
		t.Error("failure not reported")
	}
}

func TestReportInEnglish(t *testing.T) {
	french := func(x string) bool { return french.IsFrench(x) || strings.ContainsAny(x, "éèàê") }
	for _, s := range []string{"DCS connecté", "DCS connecté, position bloquée", "DCS connecté, pas encore dans un avion", "DCS connecté, sans ta position", "DCS en pause", "DCS connecté par Tacview", "DCS non connecté", "DCS lancé, non connecté", "DCS non lancé",
		"absente", "à télécharger", "téléchargement", "chargement", "prête", "erreur : la voix de synthèse est absente", "radio du cockpit éteinte", "un autre Ogma contrôle, parle-lui sur SRS"} {
		if x := logs.StatusEnglish(s); x == s || french(x) {
			t.Errorf("%q: %q", s, x)
		}
	}
	for s, want := range map[string]string{
		"Décollage de Batumi.": "Take-off from Batumi.",
		"Atterrissage à Batumi, piste 13 : 140 kt, environ -300 ft/min en courte finale, à 250 m du seuil et 3 m de l'axe.": "Landing at Batumi, runway 13: 140 kt, about -300 ft/min on short final, 250 m from the threshold and 3 m from the centreline.",
		"Missile évité, passé à 40 m.":             "Missile evaded, passed at 40 m.",
		"Défaut signalé : DCS en pause":            "Fault reported: DCS en pause",
		"Défaut signalé : je suis perdu.":          "Fault reported: je suis perdu.",
		"Défaut signalé.":                          "Fault reported.",
		"Défaut signalé : 2 répétitions demandées": "Fault reported: 2 répétitions demandées",
	} {
		if x := logs.LogEnglish("vol", s); x != want {
			t.Errorf("%q: %q", s, x)
		}
	}
	for _, who := range []string{"moi", "atc", "bord", "joueur"} {
		if x := logs.LogEnglish(who, "DCS en pause"); x != "DCS en pause" {
			t.Error("what was said is changed:", x)
		}
	}
	for _, s := range []string{"not received: radio du cockpit éteinte", "Tacview: connecté", "Tacview: déconnecté : serveur injoignable", "Presets: FA-18C_hornet cartouche DTC [[262]]",
		"not received: aucune station sur 262.000", "not received: aucun porte-avions visible dans cette mission", "not received: aucun contrôle en route sur ce théâtre", "not received: l'ATIS est un enregistrement, il n'écoute pas", "not received: " + desk.TooFar} {
		if x := reports.TechEnglish(s); x == s || strings.ContainsAny(x, "éèàê") {
			t.Errorf("%q: %q", s, x)
		}
	}
	old := logs.Defect{Mode: "Entre amis", Place: "3.2 NM, 030° de Batumi", Near: []string{"F-16C, 2.0 NM, 900 ft, en vol"}, Phase: "finale", Text: "DCS en pause", Lines: []logs.DefectLine{{Who: "moi", Text: "DCS en pause", Lost: "radio du cockpit éteinte"}}}
	d := old.InEnglish()
	if d.Mode != "Friends only" || d.Place != "3.2 NM, 030° from Batumi" || d.Near[0] != "F-16C, 2.0 NM, 900 ft, airborne" || d.Phase != "on final" || d.Text != old.Text || d.Lines[0].Text != old.Text || french(d.Lines[0].Lost) {
		t.Errorf("%+v", d)
	}
	if old.Near[0] != "F-16C, 2.0 NM, 900 ft, en vol" || old.Lines[0].Lost != "radio du cockpit éteinte" {
		t.Error("the stored report is changed")
	}
}

// A replay that ends after its flight was deleted leaves nothing, nor does a failed save.
func TestNothingAfterClear(t *testing.T) {
	const id = "2026-12-01 10-00-00"
	a := newApp(t.TempDir())
	d := store.FlightDir(a.Dir)
	os.MkdirAll(d, 0o755)
	rec := filepath.Join(d, id+".rec")
	os.WriteFile(rec, []byte("x"), 0o644)
	if logs.SaveRerun(a.Dir, id, logs.RecReport{}); !store.Exists(logs.RerunPath(a.Dir, id)) {
		t.Error("comparison not kept")
	}
	os.WriteFile(filepath.Join(d, id+".json.ogma-tmp"), []byte("private"), 0o644) // interrupted
	if err := a.Reviews.ClearFlights(); err != nil {
		t.Error(err)
	}
	logs.SaveRerun(a.Dir, id, logs.RecReport{})
	if l, _ := os.ReadDir(d); len(l) != 0 {
		t.Error("left after deletion:", l)
	}

	f := a.Session.Flight()
	f.Said, f.Dirty = 1, true
	block := filepath.Join(store.FlightDir(a.Dir), f.ID+".json")
	os.MkdirAll(filepath.Join(block, "x"), 0o755) // cannot be replaced
	a.Session.SaveFlight()
	if store.Exists(block+".ogma-tmp") || !f.Dirty {
		t.Error("failed save: temporary file left, or not tried again")
	}
	os.RemoveAll(block)
	if a.Session.SaveFlight(); !store.Exists(block) || f.Dirty {
		t.Error("not saved the second time")
	}
}

// An unplugged disk is not an empty folder.
func TestClearOutOfReach(t *testing.T) {
	a, away := newApp(t.TempDir()), filepath.Join(t.TempDir(), "disk")
	os.MkdirAll(away, 0o755)
	for _, n := range []string{"flights", "calibration"} {
		link := filepath.Join(a.Dir, n)
		if runtime.GOOS == "windows" {
			if b, err := exec.Command("cmd", "/c", "mklink", "/J", link, away).CombinedOutput(); err != nil {
				t.Fatal(err, string(b))
			}
		} else if err := os.Symlink(away, link); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(a.Reviews.ClearFlights(), a.Calibration.CalibClear()); err != nil || store.HasFlights(a.Dir) {
		t.Error("empty folders:", err)
	}
	os.Remove(away)
	if a.Reviews.ClearFlights() == nil || a.Calibration.CalibClear() == nil || !store.HasFlights(a.Dir) {
		t.Error("missing disk taken for empty folders")
	}
}

type slowEar struct {
	core.Recogniser
	during func()
	text   string
}

func (e slowEar) Transcribe([]float32, int) string {
	e.during()
	return cmp.Or(e.text, "radio check")
}

type fakeMic struct{ core.Microphone }

func (fakeMic) Start()          {}
func (fakeMic) Stop() []float32 { return make([]float32, desktop.MicRate) }

// Deleting the voice test while Ogma listens to a phrase deletes that phrase too.
func TestClearWhileListening(t *testing.T) {
	a := newApp(t.TempDir())
	clear := false
	a.Mic, a.Rec = fakeMic{}, slowEar{during: func() {
		if clear {
			a.Under(func() { a.Calibration.CalibClear() })
		}
	}}
	for _, clear = range []bool{false, true} {
		for range 2 {
			if err := a.Calibration.CalibTalk(0); err != nil {
				t.Fatal(err)
			}
		}
		if n := len(a.Calibration.CalibCases()); (n == 0) != clear || (len(a.Calibration.Calib) == 0) != clear || store.Exists(filepath.Join(a.Calibration.CalibDir(), "results.json")) == clear {
			t.Errorf("clear %v: %d recordings, %d results", clear, n, len(a.Calibration.Calib))
		}
	}
}

// Deleting the voice test in the middle of a phrase drops that phrase.
func TestClearWhileSpeaking(t *testing.T) {
	a := newApp(t.TempDir())
	a.Mic, a.Rec = fakeMic{}, slowEar{during: func() { t.Error("the deleted phrase was listened to") }}
	if err := a.Calibration.CalibTalk(0); err != nil {
		t.Fatal(err)
	}
	a.Under(func() { a.Calibration.CalibClear() })
	if a.CalibRec != 0 || len(a.Calibration.CalibCases()) != 0 || len(a.Calibration.Calib) != 0 {
		t.Error("still recording:", a.CalibRec)
	}
}

// Results behind a linked old folder are found, and a new phrase goes with them, even if
// there is also an empty new folder.
func TestCalibLinked(t *testing.T) {
	a, away := newApp(t.TempDir()), t.TempDir()
	os.WriteFile(filepath.Join(away, "resultats.json"), []byte(`{"4":{"said":"x","heard":"y","ok":true}}`), 0o644)
	os.WriteFile(filepath.Join(away, "1.wav"), []byte("old"), 0o644)
	os.MkdirAll(filepath.Join(a.Dir, "calibration"), 0o755)
	link := filepath.Join(a.Dir, "calibrage")
	if runtime.GOOS == "windows" {
		if b, err := exec.Command("cmd", "/c", "mklink", "/J", link, away).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	} else if err := os.Symlink(away, link); err != nil {
		t.Fatal(err)
	}
	store.MigrateData(a.Dir)
	if a.Calibration.LoadCalib(); len(a.Calibration.Calib) != 1 {
		t.Fatal("results not found:", a.Calibration.Calib)
	}
	a.Mic, a.Rec = fakeMic{}, slowEar{during: func() {}}
	a.Calibration.CalibTalk(0)
	if err := a.Calibration.CalibTalk(0); err != nil {
		t.Fatal(err)
	}
	if a.Calibration.LoadCalib(); len(a.Calibration.Calib) != 2 {
		t.Error("results split:", a.Calibration.Calib)
	}
	if b, _ := os.ReadFile(store.PathIn(a.Dir, "calibration", "1.wav")); len(b) < 100 {
		t.Error("the old recording is still the one in use")
	}
}

// A full disk does not cost the recording: it is written once there is room.
func TestRecordingFullDisk(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("no /dev/full")
	}
	a := newApp(t.TempDir())
	const id = "2026-12-01 10-00-00"
	a.Session.Recd.Id = id
	f := logs.RecPath(a.Dir, id)
	os.MkdirAll(filepath.Dir(f), 0o755)
	if err := os.Symlink("/dev/full", f); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"one", "two"} {
		a.Session.Recd.Put(logs.RecEvent{K: "m", Text: s})
		a.Session.RecSave()
	}
	os.Remove(f)
	a.Session.RecSave()
	a.Session.Recd.Put(logs.RecEvent{K: "m", Text: "three"})
	a.Session.RecSave()
	if l, err := logs.ReadRec(f); err != nil || len(l) != 3 || l[0].Text != "one" || l[2].Text != "three" {
		t.Error("lost:", l, err)
	}
}

// The settings given to a page do not change while it is being written.
func TestConfigCopy(t *testing.T) {
	a := newApp(t.TempDir())
	a.Cfg.Boards = []string{"Caucasus|Batumi", "Caucasus|Kobuleti"}
	page := a.Cfg
	if _, _, err := a.setConfig([]byte(`{"boards":["Syria|Incirlik"]}`)); err != nil {
		t.Fatal(err)
	}
	if page.Boards[0] != "Caucasus|Batumi" || a.Cfg.Boards[0] != "Syria|Incirlik" {
		t.Error("shared list:", page.Boards, a.Cfg.Boards)
	}
}

// Every error that the adapters may write in the log has its translation, for the window
// and for the report.
func TestErrorsTranslated(t *testing.T) {
	var text func(e ast.Expr) string
	text = func(e ast.Expr) string {
		switch e := e.(type) {
		case *ast.BasicLit:
			s, _ := strconv.Unquote(e.Value)
			return logs.ReVerb.ReplaceAllString(s, "404")
		case *ast.BinaryExpr:
			return text(e.X) + text(e.Y)
		}
		return "404" // a value
	}
	n := 0
	for _, p := range []string{"internal/adapter/voice/*.go", "internal/adapter/online/*.go", "internal/adapter/dcs/sources.go", "internal/adapter/desktop/*.go", "internal/app/update/*.go", "internal/app/tray_windows.go"} {
		l, _ := filepath.Glob(testkit.Path(p))
		for _, f := range l {
			if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, "sys_other.go") {
				continue
			}
			tree, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(tree, func(x ast.Node) bool {
				c, ok := x.(*ast.CallExpr)
				if !ok || len(c.Args) == 0 {
					return true
				}
				name := ""
				switch f := c.Fun.(type) {
				case *ast.SelectorExpr:
					name = f.Sel.Name
				case *ast.Ident:
					name = f.Name
				}
				if s := text(c.Args[0]); (name == "New" || name == "Errorf" || name == "status") && s != "404" {
					if n++; logs.StatusEnglish(s) == s {
						t.Errorf("%s: no translation for %q", filepath.Base(f), s)
					}
				}
				return true
			})
		}
	}
	if n < 30 {
		t.Error("errors not found:", n)
	}
}

// A block cut by a full disk is completed by the next save.
func TestRecordingHalfBlock(t *testing.T) {
	a := newApp(t.TempDir())
	r := &a.Session.Recd
	r.Id = "2026-12-01 10-00-00"
	r.Put(logs.RecEvent{K: "m", Text: "one"})
	a.Session.RecSave()
	var z, disk bytes.Buffer
	w := gzip.NewWriter(&z)
	w.Write([]byte(`{"k":"m","text":"two"}` + "\n"))
	w.Close()
	r.Out = z.Bytes()
	r.Send(cutWriter{&disk, 10})
	f, _ := os.OpenFile(logs.RecPath(a.Dir, r.Id), os.O_APPEND|os.O_WRONLY, 0)
	f.Write(disk.Bytes())
	f.Close()
	r.Put(logs.RecEvent{K: "m", Text: "three"})
	a.Session.RecSave()
	l, err := logs.ReadRec(logs.RecPath(a.Dir, r.Id))
	if err != nil || len(l) != 3 || l[1].Text != "two" || l[2].Text != "three" {
		t.Error("unreadable:", l, err)
	}
}

type cutWriter struct {
	w io.Writer
	n int
}

func (c cutWriter) Write(b []byte) (int, error) {
	n, _ := c.w.Write(b[:min(c.n, len(b))])
	return n, io.ErrShortWrite
}

// Closing Ogma keeps the last minute of the flight, and never waits for ever.
func TestLastSave(t *testing.T) {
	a := newApp(t.TempDir())
	a.Session.Recd.Id = "2026-12-01 10-00-00"
	a.Session.Recd.Put(logs.RecEvent{K: "m", Text: "one"})
	a.Recorder.LastSave(time.Minute)
	if l, _ := logs.ReadRec(logs.RecPath(a.Dir, a.Session.Recd.Id)); len(l) != 1 {
		t.Error("lost when closing:", l)
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Recorder.LastSave(10 * time.Millisecond)
}

// What a page receives does not change while it is being written.
func TestPageCopies(t *testing.T) {
	a := newApp(t.TempDir())
	a.Plans.Book.Mine = &model.Filed{ID: "1"}
	b, _ := json.Marshal(a.Plans.PlanView())
	page := a.Plans.PlanView()
	a.Plans.Book.Mine.Closed = "12:00"
	if c, _ := json.Marshal(page); string(c) != string(b) {
		t.Error("flight plan shared with the page")
	}
	l := nlu.Lessons{Mine: map[string]*nlu.Lesson{"x": {Key: "x", Votes: map[string]int{"taxi": 1}}}}
	seen := l.List()
	l.Mine["x"].Votes["taxi"] = 2
	if seen[0].Votes["taxi"] != 1 {
		t.Error("learned phrases shared with the page")
	}
}
