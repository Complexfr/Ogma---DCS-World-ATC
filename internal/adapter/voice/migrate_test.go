package voice

import (
	"os"
	"path/filepath"
	"testing"

	"ogma/internal/adapter/store"
)

// An existing install keeps its data when the files get their English names.
func TestMigrateData(t *testing.T) {
	d := t.TempDir()
	put := func(name, s string) {
		f := filepath.Join(d, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{
		"calibrage/1.wav": "calibration/1.wav", "calibrage/resultats.json": "calibration/results.json",
		"campagne.json": "campaign.json", "fenetre-dcs.json": "dcs-window.json", "defauts.jsonl": "defects.jsonl",
		"vols/2026-12-01 10-00-00.json": "flights/2026-12-01 10-00-00.json", "vols/2026-12-01 10-00-00.enreg": "flights/2026-12-01 10-00-00.rec", "vols/2026-12-01 10-00-00.rejoue": "flights/2026-12-01 10-00-00.rerun", "vols/2026-12-01 10-00-00.trajet": "flights/2026-12-01 10-00-00.trail",
		"apprentissage.json": "learned.json", "carnet.json": "logbook.json", "phrases-incomprises.jsonl": "not-understood.jsonl",
		"tir.json": "range.json", "version-vue.txt": "seen-version.txt", "phrases-communes.json": "shared-phrases.json",
		"escadrille.json": "squadron.json", "fenetre/x": "window/x",
		"modeles/voix-libritts/ok": "models/voice-libritts/ok", "modeles/voix-upmc/ok": "models/voice-upmc/ok",
		"modeles/ecoute-parakeet-0.6b-v2/ok": "models/listen-parakeet-0.6b-v2/ok", "modeles/ecoute-parakeet-0.6b-v3/ok": "models/listen-parakeet-0.6b-v3/ok",
		"modeles/ecoute-parakeet-110m/ok": "models/listen-parakeet-110m/ok", "modeles/lib-2.0.4/ok": "models/lib-2.0.4/ok",
		"config.json": "config.json", "checklists.txt": "checklists.txt", "procedures.txt": "procedures.txt",
	}
	for old := range want {
		put(old, old)
	}
	for range 2 { // the second start has nothing left to do
		store.MigrateData(d)
		n := 0
		filepath.WalkDir(d, func(_ string, e os.DirEntry, _ error) error {
			if !e.IsDir() {
				n++
			}
			return nil
		})
		if n != len(want) {
			t.Errorf("%d files instead of %d", n, len(want))
		}
		for old, name := range want {
			if b, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(name))); err != nil || string(b) != old {
				t.Errorf("%s: %q, %v", name, b, err)
			}
		}
	}
	for k, p := range Packs {
		if p.Dir != "lib-2.0.4" && !p.Ready(d) {
			t.Error("voice pack to download again:", k)
		}
	}

	// A new file already there is never overwritten.
	put("carnet.json", "old")
	store.MigrateData(d)
	if b, _ := os.ReadFile(filepath.Join(d, "logbook.json")); string(b) != "carnet.json" {
		t.Errorf("overwritten: %s", b)
	}
}

// Going back to 0.47.1 then updating again leaves both names: the folders merge.
func TestMigrateMerge(t *testing.T) {
	d := t.TempDir()
	put := func(name, s string) {
		f := filepath.Join(d, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte(s), 0o644)
	}
	put("flights/2026-12-02 10-00-00.json", "new")
	put("flights/2026-12-03 10-00-00.json", "kept")
	put("vols/2026-12-01 10-00-00.json", "old")
	put("vols/2026-12-01 10-00-00.enreg", "old")
	put("vols/2026-12-03 10-00-00.json", "conflict")
	os.MkdirAll(filepath.Join(d, "models"), 0o755)
	put("modeles/voix-libritts/ok", "")
	if !Packs["tts"].Ready(d) {
		t.Error("voice hidden by an empty folder")
	}
	store.MigrateData(d)
	for name, want := range map[string]string{"flights/2026-12-01 10-00-00.json": "old", "flights/2026-12-01 10-00-00.rec": "old", "flights/2026-12-02 10-00-00.json": "new", "flights/2026-12-03 10-00-00.json": "kept", "vols/2026-12-03 10-00-00.json": "conflict"} {
		if b, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(name))); err != nil || string(b) != want {
			t.Errorf("%s: %q, %v", name, b, err)
		}
	}
	if !Packs["tts"].Ready(d) || store.Exists(filepath.Join(d, "modeles")) {
		t.Error("voices not merged")
	}
}

// A complete voice pack is never mixed with an unfinished one.
func TestMigrateBrokenPack(t *testing.T) {
	for _, old := range []string{"modeles/voix-libritts", "models/voix-libritts"} {
		d := t.TempDir()
		for f, s := range map[string]string{"models/voice-libritts/medium.onnx": "broken", old + "/medium.onnx": "good", old + "/ok": ""} {
			f = filepath.Join(d, filepath.FromSlash(f))
			os.MkdirAll(filepath.Dir(f), 0o755)
			os.WriteFile(f, []byte(s), 0o644)
		}
		store.MigrateData(d)
		p := Packs["tts"]
		if b, _ := os.ReadFile(filepath.Join(p.Path(d), "medium.onnx")); !p.Ready(d) || string(b) != "good" {
			t.Errorf("%s: ready %v, model %q", old, p.Ready(d), b)
		}
	}
}

// The copy Ogma was using wins over the one of the old folder.
func TestMigrateConflict(t *testing.T) {
	const id = "2026-12-01 10-00-00"
	d := t.TempDir()
	for f, s := range map[string]string{"models/voix-libritts/ok": "new", "modeles/voix-libritts/ok": "old", "flights/" + id + ".enreg": "new", "vols/" + id + ".rec": "old", "vols/" + id + ".trajet": "alone"} {
		f = filepath.Join(d, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte(s), 0o644)
	}
	store.MigrateData(d)
	for f, want := range map[string]string{filepath.Join(Packs["tts"].Path(d), "ok"): "new", store.FlightPath(d, id, ".rec"): "new", filepath.Join(d, "flights", id+".trail"): "alone"} {
		if b, err := os.ReadFile(f); string(b) != want {
			t.Errorf("%s: %q, %v", f, b, err)
		}
	}
}

// The choice between several copies does not depend on one being in use, nor on the
// order of the folder.
func TestMigrateChoice(t *testing.T) {
	const id, other = "2026-12-01 10-00-00", "2026-12-02 10-00-00"
	d := t.TempDir()
	at := func(f string) string { return filepath.Join(d, filepath.FromSlash(f)) }
	for f, s := range map[string]string{
		"flights/" + id + ".enreg": "new", "vols/" + id + ".rec": "old", "vols/" + other + ".rec": "new", "vols/" + other + ".enreg": "old",
		"calibration/resultats.json": "new", "calibrage/results.json": "old", "calibrage/3.wav": "new",
		"models/voix-libritts/ok": "new", "modeles/voice-libritts/ok": "old", "modeles/lib-2.0.4/ok": "new",
		"modeles/private-project/ok": "mine", "calibrage/999.wav": "mine", "vols/2026-01-02 15-04-05.123.json": "mine", "vols/2026-01-02 5-04-05.json": "mine",
	} {
		os.MkdirAll(filepath.Dir(at(f)), 0o755)
		if err := os.WriteFile(at(f), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string) {
		t.Helper()
		for _, f := range []string{store.FlightPath(d, id, ".rec"), store.FlightPath(d, other, ".rec"), store.PathIn(d, "calibration", "results.json"), store.PathIn(d, "calibration", "3.wav"), filepath.Join(Packs["tts"].Path(d), "ok"), filepath.Join(Packs["lib"].Path(d), "ok")} {
			if b, err := os.ReadFile(f); string(b) != "new" {
				t.Errorf("%s, %s: %q, %v", when, f, b, err)
			}
		}
		for _, f := range []string{"modeles/private-project/ok", "calibrage/999.wav", "vols/2026-01-02 15-04-05.123.json", "vols/2026-01-02 5-04-05.json"} {
			if !store.Exists(at(f)) {
				t.Errorf("%s, not a file of Ogma but moved: %s", when, f)
			}
		}
	}
	check("before")
	var busy []*os.File // Windows does not rename an open file
	for _, f := range []string{"flights/" + id + ".enreg", "calibration/resultats.json", "models/voix-libritts/ok"} {
		h, err := os.Open(at(f))
		if err != nil {
			t.Fatal(err)
		}
		busy = append(busy, h)
	}
	store.MigrateData(d)
	check("in use")
	for _, h := range busy {
		h.Close()
	}
	store.MigrateData(d)
	check("free")
	for _, f := range []string{"flights/" + id + ".rec", "flights/" + other + ".rec", "calibration/results.json", "calibration/3.wav", "models/voice-libritts/ok"} {
		if !store.Exists(at(f)) {
			t.Error("still under its old name:", f)
		}
	}
}
