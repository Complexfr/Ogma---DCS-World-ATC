package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"ogma/internal/app/radio"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

func TestControlScreen(t *testing.T) {
	r := newCrewRig(t, "parking")
	a := r.a
	do := func(f string, x ...any) {
		t.Helper()
		if err := a.command([]byte(fmt.Sprintf(`{"cmd":"controle","arg":%q}`, fmt.Sprintf(f, x...)))); err != nil {
			t.Errorf("%s : %v", fmt.Sprintf(f, x...), err)
		}
	}
	heard := func(n int) (l []string) {
		for _, x := range a.Log[n:] {
			if x.Who == "atc" {
				l = append(l, x.Text)
			}
		}
		return
	}
	do(`{"do":"hold","svc":"ground","on":true}`)
	n := len(a.Log)
	a.Voices.Hear("Batumi Ground, Colt 1-1, request taxi", "")
	if l := heard(n); len(l) != 0 {
		t.Errorf("Ogma speaks on a held position: %q", l)
	}
	if len(a.Control.Desk.Asks) != 1 {
		t.Fatalf("%d suggestions", len(a.Control.Desk.Asks))
	}
	k := a.Control.Desk.Asks[0]
	if k.Svc != station.Ground || !strings.Contains(k.Text, "taxi") {
		t.Errorf("suggestion: %+v", k)
	}
	b, err := json.Marshal(a.Control.ControlView(""))
	if err != nil || !strings.Contains(string(b), "request taxi") || !strings.Contains(string(b), `"held":true`) {
		t.Errorf("view: %v %s", err, b)
	}
	do(`{"do":"say","id":%d}`, k.Id)
	if l := heard(n); len(l) != 1 || l[0] != k.Text {
		t.Errorf("said: %q", l)
	}
	if err := a.command([]byte(fmt.Sprintf(`{"cmd":"controle","arg":"{\"do\":\"say\",\"id\":%d}"}`, k.Id))); err == nil {
		t.Error("suggestion spoken twice")
	}
	// Another position stays with Ogma.
	n = len(a.Log)
	a.Voices.Hear("Batumi Tower, Colt 1-1, radio check", "")
	if l := heard(n); len(l) != 1 {
		t.Errorf("tower should have answered: %q", l)
	}
	// Order and free text, on the held position only.
	if err := a.Control.ControlCmd(`{"do":"free","key":"own","svc":"tower","order":"land"}`); err == nil {
		t.Error("order accepted without holding the position")
	}
	do(`{"do":"hold","svc":"tower","on":true}`)
	n = len(a.Log)
	do(`{"do":"free","key":"own","svc":"tower","order":"land"}`)
	p := a.Own()
	if l := heard(n); len(l) != 1 || !strings.Contains(l[0], "cleared to land") || p.Phase != model.PhCleared {
		t.Errorf("landing: %q, %s", l, p.Phase)
	}
	n = len(a.Log)
	do(`{"do":"free","key":"own","svc":"tower","text":"nice weather today"}`)
	if l := heard(n); len(l) != 1 || l[0] != "Colt 1-1, nice weather today" {
		t.Errorf("free text: %q", l)
	}
	// Delay: Ogma ends up speaking.
	do(`{"do":"delay","delay":10}`)
	a.Control.Desk.Asks = nil
	a.Voices.Hear("Batumi Tower, Colt 1-1, radio check", "")
	n = len(a.Log)
	a.Control.ControlTick(time.Now().Add(5 * time.Second))
	if len(heard(n)) != 0 {
		t.Error("too early")
	}
	a.Control.ControlTick(time.Now().Add(15 * time.Second))
	if len(heard(n)) != 1 || len(a.Control.Desk.Asks) != 0 {
		t.Error("the delay does not work")
	}
	// The controller's voice is not a pilot and clears their suggestion.
	a.Voices.Hear("Batumi Tower, Colt 1-1, radio check", "")
	ask := a.Control.Desk.Asks[0].Text
	if !a.Control.ControlSaid(ask, a.E.F.Freqs(station.Tower)) || len(a.Control.Desk.Asks) != 0 {
		t.Error("controller's voice not recognised")
	}
	if a.Control.ControlSaid(ask, a.E.F.Freqs(station.Approach)) {
		t.Error("position not held taken for their own")
	}
	do(`{"do":"hold","svc":"tower","on":false}`)
	n = len(a.Log)
	a.Voices.Hear("Batumi Tower, Colt 1-1, radio check", "")
	if len(heard(n)) != 1 {
		t.Error("Ogma does not take the position back")
	}
	for _, x := range []string{`x`, `{"do":"zut"}`, `{"do":"hold","svc":"zut","on":true}`, `{"do":"free","key":"zut","svc":"ground","text":"a"}`, `{"do":"free","key":"own","svc":"ground"}`} {
		if a.Control.ControlCmd(x) == nil {
			t.Errorf("accepted: %s", x)
		}
	}
}

func TestControlFrench(t *testing.T) {
	r := newCrewRig(t, "parking")
	r.a.E.French = true
	for _, o := range radio.Orders {
		s := o.Text
		if strings.Contains(s, "%s") {
			s = fmt.Sprintf(s, "13")
		}
		simkit.HeardMsg(t, r.a.Own(), r.a.E.InFrench(station.Tower, "Colt 1-1, "+s+".", "Colt 1-1"))
		if g := r.a.E.InFrench(station.Tower, "Colt 1-1, "+s+".", "Colt 1-1"); strings.Contains(g, "runway") || strings.Contains(g, "position") && strings.Contains(g, "hold") || strings.Contains(g, "clear") {
			t.Errorf("%s : %s", o.Key, g)
		} else {
			t.Log(g)
		}
	}
}

// Every map, including those without en-route control.
func TestControlFields(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range geo.Fields {
		if seen[f.Map] {
			continue
		}
		seen[f.Map] = true
		a := newApp(t.TempDir())
		a.E.SetField(f)
		for _, s := range radio.HeldSvcs {
			a.Control.ControlCmd(`{"do":"hold","svc":"` + s + `","on":true}`)
		}
		if v := a.Control.ControlView(""); len(v["positions"].([]map[string]any)) < 3 {
			t.Errorf("%s : %v", f.Map, v["positions"])
		}
	}
}
