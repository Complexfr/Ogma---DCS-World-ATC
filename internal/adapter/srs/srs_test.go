package srs

import (
	"os"
	"path/filepath"
	"testing"

	"ogma/internal/adapter/desktop"
)

const srsCfg = "[Client Settings]\r\nRadioSwitchIsPTT=True\r\n\r\n[Switch1]\r\nname=\"Throttle - HOTAS Warthog\"\r\nbutton=3\r\nvalue=1\r\nguid=48bf0f30-b902-11f1-8005-444553540000\r\n\r\n" +
	"[Switch2]\r\nname=Throttle - HOTAS Warthog\r\nbutton=4\r\nvalue=1\r\nguid=48bf0f30-b902-11f1-8005-444553540000\r\n"

// The names follow the devices of DCS (Mi-24P/Cockpit/Scripts/devices.lua): 50 is the JADRO and
// 51 the R-828, which were exchanged.
func TestHindRadios(t *testing.T) {
	l := CockpitRadios("Mi-24P", [][]float64{{49, 127.5e6, 1}, {50, 8e6, 1}, {51, 30e6, 1}, {52, 243e6, 1}})
	if len(l) != 4 || l[1].Name != "R-828" || l[1].MHz != 30 || l[2].Name != "JADRO" || l[2].MHz != 8 {
		t.Errorf("%+v", l)
	}
}

// The keys follow the order of SRS (SH60B.lua, F4U.lua), not that of the devices.
func TestModRadios(t *testing.T) {
	l := CockpitRadios("SH60B", [][]float64{{5, 243e6, 1}, {6, 127.5e6, 1}, {8, 251e6, 1}})
	if len(l) != 5 || l[0].MHz != 251 || l[1].MHz != 127.5 || !l[2].None || !l[3].None || l[4].MHz != 243 {
		t.Errorf("%+v", l)
	}
	if l := CockpitRadios("F4U-1D_CW", [][]float64{{8, 127.5e6, 1}}); len(l) != 1 || l[0].Name != "ARC-5" || l[0].MHz != 127.5 {
		t.Errorf("%+v", l)
	}
}

func TestSRSKeys(t *testing.T) {
	d := t.TempDir()
	w := func(n, s string) { os.WriteFile(filepath.Join(d, n), []byte(s), 0o644) }
	w("global.cfg", "\ufeff[Client Settings]\r\nSettingsProfiles={default,Avions,FA-18C}\r\n")
	w("default.cfg", srsCfg)
	w("Avions.cfg", srsCfg)
	w("FA-18C.cfg", srsCfg+"[Ptt]\r\nname=X\r\nbutton=0\r\nguid=0\r\n[ModifierSwitch2]\r\nname=X\r\nbutton=7\r\nguid=0\r\n[Switch3]\r\nname=X\r\nbutton=7\r\nguid=0\r\n")
	l := Load(d)
	if len(l) != 3 || Stamp(d).IsZero() {
		t.Fatal(l)
	}
	if p := ProfileFor(l, "FA-18C_hornet"); p.Name != "FA-18C" {
		t.Error(p.Name)
	}
	p := ProfileFor(l, "M-2000C")
	if p.Name != "default" || len(p.Binds) != 2 || p.Binds[0].Main.Btn != 4 || p.Binds[0].Main.Dev != "Throttle - HOTAS Warthog" {
		t.Fatalf("%+v", p)
	}
	press := func(p *Profile, on ...srsBtn) (int, bool) {
		return p.Keyed(func(b srsBtn) bool {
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
		p     *Profile
		on    []srsBtn
		radio int
		send  bool
	}{{p, []srsBtn{th(4)}, 1, true}, {p, []srsBtn{th(5)}, 2, true}, {p, []srsBtn{th(6)}, -1, false}, {nil, nil, -1, false},
		{&l[2], []srsBtn{th(5)}, -1, false}, {&l[2], []srsBtn{th(5), x(8)}, 2, true}, {&l[2], []srsBtn{x(8)}, 3, true}, {&l[2], []srsBtn{x(1)}, 0, true}} {
		if r, s := press(c.p, c.on...); r != c.radio || s != c.send {
			t.Errorf("%v: radio %d %t", c.on, r, s)
		}
	}
	// Without the option, the key selects the radio and Ptt transmits.
	q := *p
	q.SwitchPTT = false
	if r, s := press(&q, th(5)); r != 2 || s {
		t.Error(r, s)
	}
	desktop.Joys.Add("a", "Throttle - HOTAS Warthog")
	desktop.Joys.Report("a", 0, []int{4})
	defer desktop.Joys.Remove("a")
	if r, s := p.Keyed(Down); r != 1 || !s {
		t.Error("controller button:", r, s)
	}
	if srsScan(1) != 1 || srsScan(84) != 86 || srsScan(85) != 87 {
		t.Error("keyboard keys")
	}
}
