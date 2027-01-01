package app

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/atc/model"
)

func TestHornetRadios(t *testing.T) {
	a := newApp(t.TempDir())
	send := func(plane string, r [][]float64) {
		a.Link.OnExport(dcs.ExportMsg{K: "o", ID: "1", Type: plane, Lat: 41.6, Lon: 41.6, R: &r})
	}
	check := func(radio int, want string) {
		t.Helper()
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if _, on, why := a.Voices.KeyRadio(radio); !on || why != want && !(strings.HasPrefix(want, "aucune") && strings.HasPrefix(why, want+". Ici ")) {
			t.Errorf("radio %d: %t %q, want %q", radio, on, why, want)
		}
	}
	// Arrival order and other devices do not matter.
	send("FA-18C_hornet", [][]float64{{12, 110e6, 1}, {39, 131e6, 1}, {38, 305e6, 1}})
	check(1, "aucune station sur 305.000")
	check(2, "")
	check(3, "MIDS A ne joint pas l'ATC")
	check(6, "pas de radio 6 dans cet avion")
	check(0, "")
	if l, _, _ := a.Voices.KeyRadio(2); len(l) != 1 || l[0] != 131 {
		t.Error(l)
	}
	a.Voices.HearOn("Batumi Tower, Colt 1-1, radio check", "", []float64{131}, true)
	if e := a.Log[len(a.Log)-1]; e.Who != "atc" {
		t.Errorf("%+v", a.Log)
	}
	send("FA-18C_hornet", [][]float64{{38, 131.2e6, 0}, {39, 131e6, 0}})
	check(1, "COMM 1 est éteinte")
	send("M-2000C", [][]float64{{19, 131e6, 1}, {20, 260e6, 1}})
	check(1, "")
	// Link of earlier versions, then unknown aircraft.
	send("FA-18C_hornet", [][]float64{{131e6, 1}, {305e6, 1}})
	check(1, "")
	check(2, "aucune station sur 305.000")
	send("Avion inconnu", [][]float64{{4, 131e6, 1}})
	check(1, "")
	// FC3: no readable radio, every position hears, unless SRS gives them.
	a.RadiosAt = time.Time{}
	a.E.Tr.Own = nil // the player changes aircraft
	a.Link.OnExport(dcs.ExportMsg{K: "o", ID: "2", Type: "Own new helo", Lat: 41.6, Lon: 41.6, Heli: true})
	if !a.E.Tr.Own.Kind().Helicopter {
		t.Error("the player's helicopter is taken for an aeroplane")
	}
	a.Link.OnExport(dcs.ExportMsg{K: "o", ID: "2", Type: "F-15C", Lat: 41.6, Lon: 41.6})
	if _, on, _ := a.Voices.KeyRadio(1); on || a.Cockpit() {
		t.Error("F-15C")
	}
	a.LuaRadios = time.Time{}
	if _, why := a.RadioState(); !a.Finder.NeedSRS() || !strings.Contains(why, "Relance la mission") {
		t.Error(why)
	}
	if a.LinkV = 4; true {
		if _, why := a.RadioState(); !strings.Contains(why, "ne donne pas ses radios") {
			t.Error(why)
		}
	}
	c, _ := net.ListenPacket("udp4", "127.0.0.1:0")
	a.SrsPort = c.LocalAddr().(*net.UDPAddr).Port
	port := a.SrsPort
	c.Close()
	go a.Finder.WatchSRSState()
	out, _ := net.Dial("udp4", fmt.Sprintf("127.0.0.1:%d", port))
	ok := false
	for i := 0; i < 40 && !ok; i++ {
		out.Write([]byte(`{"RadioInfo":{"unit":"F-15C","selected":1,"radios":[{"freq":100,"modulation":2},{"name":"AN/ARC-164 UHF-1","freq":131200000,"modulation":0},{"name":"UHF-2","freq":1,"modulation":0},{"name":"","freq":1,"modulation":3}]}}`))
		time.Sleep(50 * time.Millisecond)
		a.Mu.Lock()
		src, _ := a.RadioState()
		ok = src == "SRS" && len(a.Sets) == 2 && a.Sets[0].MHz == 131.2 && !a.Sets[1].On
		a.Mu.Unlock()
	}
	if !ok {
		t.Errorf("SRS: %+v", a.Sets)
	}
	a.Mu.Lock()
	a.Cfg.Source = "sim" // stops listening
	a.Mu.Unlock()
}

// The misheard airfield name sounds like another one: the frequency decides. A
// name said clearly keeps its meaning.
func TestMisheardStation(t *testing.T) {
	for say, ok := range map[string]bool{
		"Pichimi Ground, Colt 1-1, request taxi": true, "Sukhumi Ground, Colt 1-1, request taxi": false, "Kobuleti Ground, Colt 1-1, request taxi": false,
	} {
		r := newCrewRig(t, "parking")
		out := ""
		r.a.E.Out = func(_ *model.Pilot, s string) { out = s }
		why := r.a.E.Receive(r.a.Own(), say, []float64{131.2})
		if ok != (why == "") || ok != strings.Contains(out, "Batumi Ground") {
			t.Errorf("%s : %q, %q", say, why, out)
		}
	}
}
