package main

import (
	"encoding/binary"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTCPRemotes(t *testing.T) {
	row := func(state, pid uint32, ip [4]byte, port uint16) []byte {
		b := make([]byte, 24)
		binary.LittleEndian.PutUint32(b, state)
		copy(b[12:], ip[:])
		binary.BigEndian.PutUint16(b[16:], port)
		binary.LittleEndian.PutUint32(b[20:], pid)
		return b
	}
	b := []byte{3, 0, 0, 0}
	b = append(b, row(5, 7, [4]byte{192, 0, 2, 1}, 5002)...)
	b = append(b, row(5, 8, [4]byte{192, 0, 2, 2}, 5002)...)
	b = append(b, row(8, 7, [4]byte{192, 0, 2, 3}, 5002)...)
	if l := tcpRemotes(b, false, map[uint32]bool{7: true}); len(l) != 1 || l[0].String() != "192.0.2.1:5002" {
		t.Error(l)
	}
	six := make([]byte, 60)
	six[0] = 1
	ip := netip.MustParseAddr("::ffff:192.0.2.9").As16()
	copy(six[4+24:], ip[:])
	binary.BigEndian.PutUint16(six[4+44:], 5004)
	six[4+48], six[4+52] = 5, 7
	if l := tcpRemotes(six, true, map[uint32]bool{7: true}); len(l) != 1 || l[0].String() != "192.0.2.9:5004" {
		t.Error(l)
	}
	if tcpRemotes([]byte{9, 0, 0, 0, 1}, false, nil) != nil || tcpRemotes(nil, true, nil) != nil {
		t.Error("table coupée")
	}
}

func TestPickServer(t *testing.T) {
	p := func(s ...string) (l []netip.AddrPort) {
		for _, x := range s {
			l = append(l, netip.MustParseAddrPort(x))
		}
		return
	}
	for _, c := range []struct {
		l    []netip.AddrPort
		port int
		want string
	}{{p("192.0.2.1:443", "192.0.2.2:5002"), 5002, "192.0.2.2:5002"}, {p("192.0.2.1:443", "192.0.2.2:6000"), 6000, "192.0.2.2:6000"}, {p("192.0.2.2:6001"), 5002, "192.0.2.2:6001"}, {p("192.0.2.1:443"), 5002, ""}, {nil, 5002, ""}} {
		a, ok := pickServer(c.l, c.port)
		if ok != (c.want != "") || ok && a.String() != c.want {
			t.Error(c, a)
		}
	}
}

func TestSRSFollow(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "global.cfg"), []byte("[Client Settings]\nLastServer=127.0.0.1:5993\n"), 0o644)
	if h, p := lastServer(d); h != "127.0.0.1" || p != 5993 {
		t.Error(h, p)
	}
	a := newApp(t.TempDir())
	click := func() {
		a.mu.Lock()
		a.cfg.Shared = true
		a.joinSRS()
		a.mu.Unlock()
	}
	find := srsServer
	if runtime.GOOS == "windows" { // srsRemotes y lit les vraies connexions du PC
		find = func(string) string { return os.Getenv("OGMA_SRS_AT") }
	}
	click()
	if a.srsFound(find(d)); a.sh != nil || a.sharedView() == nil {
		t.Fatal("SRS absent : doit attendre")
	}
	t.Setenv("OGMA_SRS_AT", "127.0.0.1:5993")
	if a.srsFound(find(d)); a.sh == nil || a.cfg.SrsAddr != "127.0.0.1:5993" {
		t.Fatal(a.cfg.SrsAddr)
	}
	was := a.sh
	if a.srsFound("192.0.2.1:5002"); a.sh != was || a.cfg.SrsAddr != "127.0.0.1:5993" || a.sharedView().(map[string]any)["other"] == nil {
		t.Error("a suivi SRS sans qu'on le demande")
	}
	click()
	if a.srsFound("127.0.0.1:5994"); a.cfg.SrsAddr != "127.0.0.1:5994" {
		t.Error("nouveau clic sans effet")
	}
	a.mu.Lock()
	a.cfg.SrsManual, a.cfg.SrsAddr = true, "127.0.0.1:5995"
	a.mu.Unlock()
	click()
	if a.srsFound(""); a.sh == nil || a.cfg.SrsAddr != "127.0.0.1:5995" {
		t.Error("adresse écrite à la main oubliée")
	}
	a.mu.Lock()
	a.cfg.Shared = false
	a.setShared()
	a.mu.Unlock()
}
