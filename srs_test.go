package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const srsCfg = "[Client Settings]\r\nRadioSwitchIsPTT=True\r\n\r\n[Switch1]\r\nname=\"Throttle - HOTAS Warthog\"\r\nbutton=3\r\nvalue=1\r\nguid=48bf0f30-b902-11f1-8005-444553540000\r\n\r\n" +
	"[Switch2]\r\nname=Throttle - HOTAS Warthog\r\nbutton=4\r\nvalue=1\r\nguid=48bf0f30-b902-11f1-8005-444553540000\r\n"

func TestSRSKeys(t *testing.T) {
	d := t.TempDir()
	w := func(n, s string) { os.WriteFile(filepath.Join(d, n), []byte(s), 0o644) }
	w("global.cfg", "\ufeff[Client Settings]\r\nSettingsProfiles={default,Avions,FA-18C}\r\n")
	w("default.cfg", srsCfg)
	w("Avions.cfg", srsCfg)
	w("FA-18C.cfg", srsCfg+"[Ptt]\r\nname=X\r\nbutton=0\r\nguid=0\r\n[ModifierSwitch2]\r\nname=X\r\nbutton=7\r\nguid=0\r\n[Switch3]\r\nname=X\r\nbutton=7\r\nguid=0\r\n")
	l := loadSRS(d)
	if len(l) != 3 || srsStamp(d).IsZero() {
		t.Fatal(l)
	}
	if p := profileFor(l, "FA-18C_hornet"); p.Name != "FA-18C" {
		t.Error(p.Name)
	}
	p := profileFor(l, "M-2000C")
	if p.Name != "default" || len(p.Binds) != 2 || p.Binds[0].Main.Btn != 4 || p.Binds[0].Main.Dev != "Throttle - HOTAS Warthog" {
		t.Fatalf("%+v", p)
	}
	press := func(p *srsProfile, on ...srsBtn) (int, bool) {
		return p.keyed(func(b srsBtn) bool {
			for _, x := range on {
				if x == b {
					return true
				}
			}
			return false
		})
	}
	th := func(n int) srsBtn { return srsBtn{Dev: "Throttle - HOTAS Warthog", Btn: n} }
	x := func(n int) srsBtn { return srsBtn{Dev: "X", Btn: n} }
	for _, c := range []struct {
		p     *srsProfile
		on    []srsBtn
		radio int
		send  bool
	}{{p, []srsBtn{th(4)}, 1, true}, {p, []srsBtn{th(5)}, 2, true}, {p, []srsBtn{th(6)}, -1, false}, {nil, nil, -1, false},
		{&l[2], []srsBtn{th(5)}, -1, false}, {&l[2], []srsBtn{th(5), x(8)}, 2, true}, {&l[2], []srsBtn{x(8)}, 3, true}, {&l[2], []srsBtn{x(1)}, 0, true}} {
		if r, s := press(c.p, c.on...); r != c.radio || s != c.send {
			t.Errorf("%v : radio %d %t", c.on, r, s)
		}
	}
	// Sans l'option, la touche choisit la radio et Ptt émet.
	q := *p
	q.SwitchPTT = false
	if r, s := press(&q, th(5)); r != 2 || s {
		t.Error(r, s)
	}
	joys.add("a", "Throttle - HOTAS Warthog")
	joys.report("a", 0, []int{4})
	defer joys.remove("a")
	if r, s := p.keyed(srsDown); r != 1 || !s {
		t.Error("bouton du contrôleur :", r, s)
	}
	if srsScan(1) != 1 || srsScan(84) != 86 || srsScan(85) != 87 {
		t.Error("touches du clavier")
	}
}

func TestHornetRadios(t *testing.T) {
	a := newApp(t.TempDir())
	send := func(plane string, r [][]float64) {
		a.onExport(exportMsg{K: "o", ID: "1", Type: plane, Lat: 41.6, Lon: 41.6, R: &r})
	}
	check := func(radio int, want string) {
		t.Helper()
		a.mu.Lock()
		defer a.mu.Unlock()
		if _, on, why := a.keyRadio(radio); !on || why != want && !(strings.HasPrefix(want, "aucune") && strings.HasPrefix(why, want+". Ici ")) {
			t.Errorf("radio %d : %t %q, attendu %q", radio, on, why, want)
		}
	}
	// L'ordre d'arrivée et les autres appareils ne comptent pas.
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
	// Liaison des versions précédentes, puis avion inconnu.
	send("FA-18C_hornet", [][]float64{{131e6, 1}, {305e6, 1}})
	check(1, "")
	check(2, "aucune station sur 305.000")
	send("Avion inconnu", [][]float64{{4, 131e6, 1}})
	check(1, "")
	// FC3 : aucune radio lisible, toutes les positions entendent, sauf si SRS les donne.
	a.radiosAt = time.Time{}
	a.onExport(exportMsg{K: "o", ID: "2", Type: "F-15C", Lat: 41.6, Lon: 41.6})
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
		t.Errorf("SRS : %+v", a.radios)
	}
	a.mu.Lock()
	a.cfg.Source = "sim" // arrête l'écoute
	a.mu.Unlock()
}

func TestMisheardBatumi(t *testing.T) {
	kob := fieldNamed("Caucase", "Kobuleti")
	for _, c := range []struct{ say, svc, intent string }{
		{"Colt one one batch meter war in final runway three one.", svcTower, "final"},
		{"called one one re bat meter work request any", svcTower, "landing"},
		{"Colt one one but meter work down wind runway one three", svcTower, "downwind"},
		{"But to me ground complex request learning.", svcGround, "landing"},
	} {
		p := parse(c.say, "Colt 1-1", nil, kob)
		if p.Station != batumi || p.Svc != c.svc || p.Intent != c.intent {
			t.Errorf("%q : %+v", c.say, p)
		}
	}
}

// Le nom du terrain mal entendu ressemble à un autre : la fréquence tranche.
// Un nom dit clairement garde son sens.
func TestMisheardStation(t *testing.T) {
	for say, ok := range map[string]bool{
		"Pichimi Ground, Colt 1-1, request taxi": true, "Sukhumi Ground, Colt 1-1, request taxi": false, "Kobuleti Ground, Colt 1-1, request taxi": false,
	} {
		r := newCrewRig(t, "parking")
		out := ""
		r.a.e.Out = func(_ *Pilot, s string) { out = s }
		why := r.a.e.Receive(r.a.own(), say, []float64{131.2})
		if ok != (why == "") || ok != strings.Contains(out, "Batumi Ground") {
			t.Errorf("%s : %q, %q", say, why, out)
		}
	}
}
