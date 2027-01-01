package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/app/logs"
	"ogma/internal/config"
)

// replayChild is the variable that turns this program into the one TestReplayStops stops.
const replayChild = "OGMA_REPLAY_CHILD"

// pretendReplay writes until it is stopped.
func pretendReplay(f string) {
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		os.WriteFile(f, []byte(time.Now().String()), 0o644)
	}
}

// Closing Ogma stops the program that replays the flights: it would keep Ogma.exe in use, and
// write at the same time as the next Ogma.
func TestReplayStops(t *testing.T) {
	defer func(d time.Duration) { config.Review.RerunFirst = d }(config.Review.RerunFirst)
	config.Review.RerunFirst = time.Millisecond
	f := filepath.Join(t.TempDir(), "alive")
	t.Setenv(replayChild, f) // TestMain of the other program sees it
	a := emptyApp()
	a.Dir = t.TempDir()
	rec := logs.RecPath(a.Dir, time.Now().Format(store.FlightID)) // a flight to replay
	if err := os.MkdirAll(filepath.Dir(rec), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rec, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	defer a.Life.End(config.Closing.Work) // even if the test gives up
	a.Life.Go(a.Recorder.WatchReruns)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(f); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the other program did not start")
		}
	}
	if !a.Life.End(config.Closing.Work) {
		t.Fatal("closing does not stop the other program in time")
	}
	before, _ := os.ReadFile(f)
	time.Sleep(200 * time.Millisecond)
	if after, _ := os.ReadFile(f); string(after) != string(before) {
		t.Error("the other program still writes")
	}
}
