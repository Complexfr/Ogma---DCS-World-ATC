package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"ogma/internal/adapter/desktop"
)

// TestReplayChild is the other program of TestReplayStops: it writes until it is stopped.
func TestReplayChild(t *testing.T) {
	f := os.Getenv("OGMA_REPLAY_CHILD")
	if f == "" {
		return // started by the tests, not by TestReplayStops
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		os.WriteFile(f, []byte(time.Now().String()), 0o644)
	}
}

// Closing Ogma stops the program that replays the flights: it would keep Ogma.exe in use, and
// write at the same time as the next Ogma.
func TestReplayStops(t *testing.T) {
	f := filepath.Join(t.TempDir(), "alive")
	t.Setenv("OGMA_REPLAY_CHILD", f)
	a := emptyApp()
	ended := make(chan error, 1)
	a.Life.Go(func() { ended <- desktop.RunSelf(a.Life.Context(), "-test.run", "^TestReplayChild$") })
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(f); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the other program did not start")
		}
	}
	if !a.Life.End(5 * time.Second) {
		t.Fatal("closing does not stop the other program")
	}
	if <-ended == nil {
		t.Error("the other program went to its end")
	}
	before, _ := os.ReadFile(f)
	time.Sleep(200 * time.Millisecond)
	if after, _ := os.ReadFile(f); string(after) != string(before) {
		t.Error("the other program still writes")
	}
}
