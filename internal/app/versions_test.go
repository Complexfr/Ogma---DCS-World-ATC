package app

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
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
	a.Syn, a.Rec, a.Speech = &voice.Synth{}, &voice.Recognizer{}, make(chan core.Speech, 200)
	a.Cfg.Shared, a.Cfg.Group, a.Cfg.SrsAddr, a.Cfg.Source, a.Cfg.RealFreq = true, true, addr, "dcs", true
	a.Cfg.GroupCode, a.Cfg.Callsign, a.Player, a.OwnID, a.E.Slips = "ABCDE-FGHIJ", "Nomad 1-1", "Moi", "501", false
	a.E.SetField(sy)
	a.Mu.Lock()
	a.Sharing.SetShared()
	a.Mu.Unlock()
	live := func(d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			now := time.Now()
			a.Mu.Lock()
			lat, lon := sy.Geo(sy.Center().Add(geo.Vec{X: 300, Y: 200}))
			a.Sets, a.RadiosAt = []srs.CockpitRadio{{Name: "C", MHz: 118.8, On: true}}, now
			a.E.Tr.SetOwn(traffic.Obs{ID: "501", Type: "Su-25", Pilot: "Moi", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
			a.Sharing.Sh.Tick(now)
			a.Mu.Unlock()
		}
	}
	live(15 * time.Second)
	a.Mu.Lock()
	if !a.Sharing.Sh.Active() {
		t.Error("the old Ogma stays in control:", a.Sharing.Sh.LinkView())
	}
	a.Mu.Unlock()
	a.Voices.Hear("Ramat David Ground, Nomad 1-1, radio check", "essai")
	live(3 * time.Second)
	a.Mu.Lock()
	defer a.Mu.Unlock()
	said, told := false, false
	for _, l := range a.Log {
		t.Log(l.Who, l.Text, l.Lost)
		said = said || l.Who == "atc" && strings.Contains(l.Text, "Ramat David Ground")
		told = told || strings.Contains(l.Text, "plus ancien")
	}
	if !said || !told {
		t.Error("reply:", said, "version reported:", told)
	}
	a.Cfg.Shared = false
	a.Sharing.SetShared()
}
