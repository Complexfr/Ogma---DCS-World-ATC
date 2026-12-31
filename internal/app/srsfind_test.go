package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"ogma/internal/adapter/srs"
)

func TestSRSFollow(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "global.cfg"), []byte("[Client Settings]\nLastServer=127.0.0.1:5993\n"), 0o644)
	if h, p := srs.LastServer(d); h != "127.0.0.1" || p != 5993 {
		t.Error(h, p)
	}
	a := newApp(t.TempDir())
	click := func() {
		a.mu.Lock()
		a.cfg.Shared = true
		a.joinSRS()
		a.mu.Unlock()
	}
	find := srs.Server
	if runtime.GOOS == "windows" { // SrsRemotes reads the PC's real connections there
		find = func(string) string { return os.Getenv("OGMA_SRS_AT") }
	}
	click()
	if a.srsFound(find(d)); a.sh != nil || a.sharedView() == nil {
		t.Fatal("no SRS: must wait")
	}
	t.Setenv("OGMA_SRS_AT", "127.0.0.1:5993")
	if a.srsFound(find(d)); a.sh == nil || a.cfg.SrsAddr != "127.0.0.1:5993" {
		t.Fatal(a.cfg.SrsAddr)
	}
	was := a.sh
	if a.srsFound("192.0.2.1:5002"); a.sh != was || a.cfg.SrsAddr != "127.0.0.1:5993" || a.sharedView().(map[string]any)["other"] == nil {
		t.Error("followed SRS without being asked")
	}
	click()
	if a.srsFound("127.0.0.1:5994"); a.cfg.SrsAddr != "127.0.0.1:5994" {
		t.Error("new click had no effect")
	}
	a.mu.Lock()
	a.cfg.SrsManual, a.cfg.SrsAddr = true, "127.0.0.1:5995"
	a.mu.Unlock()
	click()
	if a.srsFound(""); a.sh == nil || a.cfg.SrsAddr != "127.0.0.1:5995" {
		t.Error("address typed by hand forgotten")
	}
	a.mu.Lock()
	a.cfg.Shared = false
	a.setShared()
	a.mu.Unlock()
}
