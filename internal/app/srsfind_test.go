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
		a.Mu.Lock()
		a.Cfg.Shared = true
		a.Finder.JoinSRS()
		a.Mu.Unlock()
	}
	find := srs.Server
	if runtime.GOOS == "windows" { // SrsRemotes reads the PC's real connections there
		find = func(string) string { return os.Getenv("OGMA_SRS_AT") }
	}
	click()
	if a.Finder.SrsFound(find(d)); a.Sharing.Sh != nil || a.Sharing.SharedView() == nil {
		t.Fatal("no SRS: must wait")
	}
	t.Setenv("OGMA_SRS_AT", "127.0.0.1:5993")
	if a.Finder.SrsFound(find(d)); a.Sharing.Sh == nil || a.Cfg.SrsAddr != "127.0.0.1:5993" {
		t.Fatal(a.Cfg.SrsAddr)
	}
	was := a.Sharing.Sh
	if a.Finder.SrsFound("192.0.2.1:5002"); a.Sharing.Sh != was || a.Cfg.SrsAddr != "127.0.0.1:5993" || a.Sharing.SharedView().(map[string]any)["other"] == nil {
		t.Error("followed SRS without being asked")
	}
	click()
	if a.Finder.SrsFound("127.0.0.1:5994"); a.Cfg.SrsAddr != "127.0.0.1:5994" {
		t.Error("new click had no effect")
	}
	a.Mu.Lock()
	a.Cfg.SrsManual, a.Cfg.SrsAddr = true, "127.0.0.1:5995"
	a.Mu.Unlock()
	click()
	if a.Finder.SrsFound(""); a.Sharing.Sh == nil || a.Cfg.SrsAddr != "127.0.0.1:5995" {
		t.Error("address typed by hand forgotten")
	}
	a.Mu.Lock()
	a.Cfg.Shared = false
	a.Sharing.SetShared()
	a.Mu.Unlock()
}
