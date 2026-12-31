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
		a.onExport(dcs.ExportMsg{K: "o", ID: "1", Type: plane, Lat: 41.6, Lon: 41.6, R: &r})
	}
	check := func(radio int, want string) {
		t.Helper()
		a.mu.Lock()
		defer a.mu.Unlock()
		if _, on, why := a.keyRadio(radio); !on || why != want && !(strings.HasPrefix(want, "aucune") && strings.HasPrefix(why, want+". Ici ")) {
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
	if l, _, _ := a.keyRadio(2); len(l) != 1 || l[0] != 131 {
		t.Error(l)
	}
	a.hearOn("Batumi Tower, Colt 1-1, radio check", "", []float64{131}, true)
	if e := a.log[len(a.log)-1]; e.Who != "atc" {
		t.Errorf("%+v", a.log)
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
	a.radiosAt = time.Time{}
	a.onExport(dcs.ExportMsg{K: "o", ID: "2", Type: "F-15C", Lat: 41.6, Lon: 41.6})
	if _, on, _ := a.keyRadio(1); on || a.cockpit() {
		t.Error("F-15C")
	}
	a.luaRadios = time.Time{}
	if _, why := a.radioState(); !a.needSRS() || !strings.Contains(why, "Relance la mission") {
		t.Error(why)
	}
	if a.linkV = 4; true {
		if _, why := a.radioState(); !strings.Contains(why, "ne donne pas ses radios") {
			t.Error(why)
		}
	}
	c, _ := net.ListenPacket("udp4", "127.0.0.1:0")
	a.srsPort = c.LocalAddr().(*net.UDPAddr).Port
	port := a.srsPort
	c.Close()
	go a.watchSRSState()
	out, _ := net.Dial("udp4", fmt.Sprintf("127.0.0.1:%d", port))
	ok := false
	for i := 0; i < 40 && !ok; i++ {
		out.Write([]byte(`{"RadioInfo":{"unit":"F-15C","selected":1,"radios":[{"freq":100,"modulation":2},{"name":"AN/ARC-164 UHF-1","freq":131200000,"modulation":0},{"name":"UHF-2","freq":1,"modulation":0},{"name":"","freq":1,"modulation":3}]}}`))
		time.Sleep(50 * time.Millisecond)
		a.mu.Lock()
		src, _ := a.radioState()
		ok = src == "SRS" && len(a.radios) == 2 && a.radios[0].MHz == 131.2 && !a.radios[1].On
		a.mu.Unlock()
	}
	if !ok {
		t.Errorf("SRS: %+v", a.radios)
	}
	a.mu.Lock()
	a.cfg.Source = "sim" // stops listening
	a.mu.Unlock()
}

// The misheard airfield name sounds like another one: the frequency decides. A
// name said clearly keeps its meaning.
func TestMisheardStation(t *testing.T) {
	for say, ok := range map[string]bool{
		"Pichimi Ground, Colt 1-1, request taxi": true, "Sukhumi Ground, Colt 1-1, request taxi": false, "Kobuleti Ground, Colt 1-1, request taxi": false,
	} {
		r := newCrewRig(t, "parking")
		out := ""
		r.a.e.Out = func(_ *model.Pilot, s string) { out = s }
		why := r.a.e.Receive(r.a.own(), say, []float64{131.2})
		if ok != (why == "") || ok != strings.Contains(out, "Batumi Ground") {
			t.Errorf("%s : %q, %q", say, why, out)
		}
	}
}
