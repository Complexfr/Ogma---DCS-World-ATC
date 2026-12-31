package app

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

// A friend controls with an old version, complete and in its own process
// (OGMA_OLD). The new Ogma takes over and the call is heard.
func TestOldLead(t *testing.T) {
	bin := os.Getenv("OGMA_OLD")
	if bin == "" {
		t.Skip()
	}
	addr := testkit.NewFakeSRS(t).Addr
	old := exec.Command(bin, "-test.run", "TestZPeer", "-test.v")
	old.Env = append(os.Environ(), "OGMA_ADDR="+addr)
	var out strings.Builder
	old.Stdout = &out
	if err := old.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { old.Process.Kill(); old.Wait(); t.Log(out.String()) }()
	time.Sleep(8 * time.Second) // the old one is already controlling

	sy := geo.FieldNamed("Syrie", "Ramat David")
	a := newApp(t.TempDir())
	a.syn, a.rec, a.speech = &voice.Synth{}, &voice.Recognizer{}, make(chan speech, 200)
	a.cfg.Shared, a.cfg.Group, a.cfg.SrsAddr, a.cfg.Source, a.cfg.RealFreq = true, true, addr, "dcs", true
	a.cfg.GroupCode, a.cfg.Callsign, a.player, a.ownID, a.e.Slips = "ABCDE-FGHIJ", "Nomad 1-1", "Moi", "501", false
	a.e.SetField(sy)
	a.mu.Lock()
	a.setShared()
	a.mu.Unlock()
	live := func(d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			now := time.Now()
			a.mu.Lock()
			lat, lon := sy.Geo(sy.Center().Add(geo.Vec{X: 300, Y: 200}))
			a.radios, a.radiosAt = []srs.CockpitRadio{{Name: "C", MHz: 118.8, On: true}}, now
			a.e.Tr.SetOwn(traffic.Obs{ID: "501", Type: "Su-25", Pilot: "Moi", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
			a.sh.tick(now)
			a.mu.Unlock()
		}
	}
	live(15 * time.Second)
	a.mu.Lock()
	if !a.sh.active() {
		t.Error("the old Ogma stays in control:", a.sh.linkView())
	}
	a.mu.Unlock()
	a.hear("Ramat David Ground, Nomad 1-1, radio check", "essai")
	live(3 * time.Second)
	a.mu.Lock()
	defer a.mu.Unlock()
	said, told := false, false
	for _, l := range a.log {
		t.Log(l.Who, l.Text, l.Lost)
		said = said || l.Who == "atc" && strings.Contains(l.Text, "Ramat David Ground")
		told = told || strings.Contains(l.Text, "plus ancien")
	}
	if !said || !told {
		t.Error("reply:", said, "version reported:", told)
	}
	a.cfg.Shared = false
	a.setShared()
}
