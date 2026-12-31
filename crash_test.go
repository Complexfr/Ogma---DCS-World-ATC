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

// A crash leaves its trace in the log, then in the report.
func TestCrashLog(t *testing.T) {
	if d := os.Getenv("OGMA_CRASH"); d != "" { // the program that crashes
		f, err := openLog(d)
		if err != nil {
			t.Fatal(err)
		}
		log.SetOutput(f)
		log.Print("Ogma ", version)
		go func() { panic("test crash") }()
		time.Sleep(10 * time.Second)
		return
	}
	a := newApp(t.TempDir())
	t.Cleanup(func() { debug.SetCrashOutput(nil, debug.CrashOptions{}) }) // Windows does not delete an open file
	c := exec.Command(os.Args[0], "-test.run=^TestCrashLog$")
	c.Env = append(os.Environ(), "OGMA_CRASH="+a.dir)
	if c.Run() == nil {
		t.Fatal("no crash")
	}
	for range 2 { // the trace survives several startups
		f, err := openLog(a.dir)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	b, _ := os.ReadFile(crashFile(a.dir))
	for _, w := range []string{"Ogma " + version, "panic: test crash", "crash_test.go:"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("%q missing from the trace:\n%s", w, b)
		}
	}
	if s := a.reportText(); !strings.Contains(s, "LAST CRASH") || !strings.Contains(s, "test crash") {
		t.Error("trace missing from the report")
	}
	if b, _ := os.ReadFile(filepath.Join(a.dir, "ogma.log")); len(b) > 0 {
		t.Errorf("log not emptied: %s", b)
	}
	if s := crashOf("2026/12/28 01:52:58 moi : panic: au secours\n"); s != "" {
		t.Errorf("phrase taken for a crash: %q", s)
	}
}

// A page that crashes must not keep the lock.
func TestLockedPanic(t *testing.T) {
	a := newApp(t.TempDir())
	func() {
		defer func() { recover() }()
		locked(a, func() int { panic("essai") })
	}()
	if !a.mu.TryLock() {
		t.Fatal("lock kept")
	}
	a.mu.Unlock()
}
