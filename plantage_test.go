package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

// Un plantage laisse sa trace dans le journal, puis dans le rapport.
func TestCrashLog(t *testing.T) {
	if d := os.Getenv("OGMA_PLANTE"); d != "" { // le programme qui plante
		f, err := openLog(d)
		if err != nil {
			t.Fatal(err)
		}
		log.SetOutput(f)
		log.Print("Ogma ", version)
		go func() { panic("essai de plantage") }()
		time.Sleep(10 * time.Second)
		return
	}
	a := newApp(t.TempDir())
	t.Cleanup(func() { debug.SetCrashOutput(nil, debug.CrashOptions{}) }) // Windows n'efface pas un fichier ouvert
	c := exec.Command(os.Args[0], "-test.run=^TestCrashLog$")
	c.Env = append(os.Environ(), "OGMA_PLANTE="+a.dir)
	if c.Run() == nil {
		t.Fatal("pas de plantage")
	}
	for range 2 { // la trace survit à plusieurs lancements
		f, err := openLog(a.dir)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	b, _ := os.ReadFile(crashFile(a.dir))
	for _, w := range []string{"Ogma " + version, "panic: essai de plantage", "plantage_test.go:"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("%q absent de la trace :\n%s", w, b)
		}
	}
	if s := a.reportText(); !strings.Contains(s, "DERNIER PLANTAGE") || !strings.Contains(s, "essai de plantage") {
		t.Error("trace absente du rapport")
	}
	if b, _ := os.ReadFile(filepath.Join(a.dir, "ogma.log")); len(b) > 0 {
		t.Errorf("journal non vidé : %s", b)
	}
	if s := crashOf("2026/12/28 01:52:58 moi : panic: au secours\n"); s != "" {
		t.Errorf("phrase prise pour un plantage : %q", s)
	}
}

// Une page qui plante ne doit pas garder le verrou.
func TestLockedPanic(t *testing.T) {
	a := newApp(t.TempDir())
	func() {
		defer func() { recover() }()
		locked(a, func() int { panic("essai") })
	}()
	if !a.mu.TryLock() {
		t.Fatal("verrou gardé")
	}
	a.mu.Unlock()
}
