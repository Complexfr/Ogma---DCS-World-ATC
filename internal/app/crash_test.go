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
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
)

// A crash leaves its trace in a file, then in the report.
func TestCrashLog(t *testing.T) {
	if d := os.Getenv("OGMA_CRASH"); d != "" { // the program that crashes
		f, err := logs.OpenLog(d)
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
	c.Env = append(os.Environ(), "OGMA_CRASH="+a.Dir)
	if c.Run() == nil {
		t.Fatal("no crash")
	}
	for range 2 { // the trace survives several startups
		f, err := logs.OpenLog(a.Dir)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	b, _ := os.ReadFile(logs.CrashFile(a.Dir))
	for _, w := range []string{"Ogma " + online.Version, "panic: test crash", "crash_test.go:"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("%q missing from the trace:\n%s", w, b)
		}
	}
	if s := a.Reports.ReportText(); !strings.Contains(s, "LAST CRASH") || !strings.Contains(s, "test crash") {
		t.Error("trace missing from the report")
	}
	if b, _ := os.ReadFile(filepath.Join(a.Dir, "ogma.log")); len(b) > 0 {
		t.Errorf("log not emptied: %s", b)
	}
}

// Whatever is said or typed goes to the log, which can look like a crash: none of it
// may reach the report.
func TestLogIsNotCrash(t *testing.T) {
	a := newApp(t.TempDir())
	t.Cleanup(func() { debug.SetCrashOutput(nil, debug.CrashOptions{}); log.SetOutput(os.Stderr) })
	for range 2 {
		f, err := logs.OpenLog(a.Dir)
		if err != nil {
			t.Fatal(err)
		}
		log.SetOutput(logs.LineLog{Writer: f})
		a.LogLine("moi", "hello\n"+strings.Repeat("x", 20)+"UDP: just text\n"+strings.Repeat("x", 19)+"UDP: just text\n2026/12/31 10:00:00 UDP: just text", "")
		a.LogLine("moi", "hello\npanic: just text\nfatal error: too", "")
		a.LogLine("joueur", "Secretname, request taxi", "")
		log.Print("UDP: kept")
		log.SetOutput(os.Stderr)
		f.Close()
	}
	if !strings.Contains(a.Reports.ReportText(), " UDP: kept") {
		t.Error("messages of Ogma missing from the report")
	}
	if s := a.Reports.ReportText(); store.Exists(logs.CrashFile(a.Dir)) || strings.Contains(s, "just text") || strings.Contains(s, "Secretname") {
		t.Errorf("the log leaked into the report:\n%s", s)
	}
}

// A page that crashes must not keep the lock.
func TestLockedPanic(t *testing.T) {
	a := newApp(t.TempDir())
	func() {
		defer func() { recover() }()
		core.Locked(a.State, func() int { panic("essai") })
	}()
	if !a.Mu.TryLock() {
		t.Fatal("lock kept")
	}
	a.Mu.Unlock()
}
