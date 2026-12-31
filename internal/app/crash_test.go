package app

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
)

// A crash leaves its trace in a file, then in the report.
func TestCrashLog(t *testing.T) {
	if d := os.Getenv("OGMA_CRASH"); d != "" { // the program that crashes
		f, err := openLog(d)
		if err != nil {
			t.Fatal(err)
		}
		log.SetOutput(f)
		log.Print("Ogma ", online.Version)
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
	for _, w := range []string{"Ogma " + online.Version, "panic: test crash", "crash_test.go:"} {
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
}

// Whatever is said or typed goes to the log, which can look like a crash: none of it
// may reach the report.
func TestLogIsNotCrash(t *testing.T) {
	a := newApp(t.TempDir())
	t.Cleanup(func() { debug.SetCrashOutput(nil, debug.CrashOptions{}); log.SetOutput(os.Stderr) })
	for range 2 {
		f, err := openLog(a.dir)
		if err != nil {
			t.Fatal(err)
		}
		log.SetOutput(lineLog{f})
		a.logLine("moi", "hello\n"+strings.Repeat("x", 20)+"UDP: just text\n"+strings.Repeat("x", 19)+"UDP: just text\n2026/12/31 10:00:00 UDP: just text", "")
		a.logLine("moi", "hello\npanic: just text\nfatal error: too", "")
		a.logLine("joueur", "Secretname, request taxi", "")
		log.Print("UDP: kept")
		log.SetOutput(os.Stderr)
		f.Close()
	}
	if !strings.Contains(a.reportText(), " UDP: kept") {
		t.Error("messages of Ogma missing from the report")
	}
	if s := a.reportText(); store.Exists(crashFile(a.dir)) || strings.Contains(s, "just text") || strings.Contains(s, "Secretname") {
		t.Errorf("the log leaked into the report:\n%s", s)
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
