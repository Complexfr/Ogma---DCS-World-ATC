package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/app/radio"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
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

// A suggestion made for an airfield is worth nothing at the next one. An older one, said with another text, is
// what the pilot has to read back, unless they have gone to another position.
func TestControlLeaves(t *testing.T) {
	r := newCrewRig(t, "parking")
	a := r.a
	do := func(f string, x ...any) error { return a.Control.ControlCmd(fmt.Sprintf(f, x...)) }
	do(`{"do":"hold","svc":"ground","on":true}`)
	n := 0
	for svc, last := range map[string]string{station.Ground: "hold position", station.Tower: "read you five by five"} {
		a.Control.Desk.Asks = nil
		a.Voices.HearOn("Batumi Ground, Colt 1-1, request taxi", "", geo.Batumi.Freqs(station.Ground)[:1], true)
		if len(a.Control.Desk.Asks) != 1 {
			t.Fatalf("%d suggestions", len(a.Control.Desk.Asks))
		}
		old := a.Control.Desk.Asks[0]
		a.Voices.HearOn("Batumi "+station.Names[svc]+", Colt 1-1, radio check", "", geo.Batumi.Freqs(svc)[:1], true)
		a.Own().LastAt = time.Time{}
		n = len(a.Log)
		if err := do(`{"do":"say","id":%d,"text":"Colt 1-1, hold position"}`, old.Id); err != nil || len(a.Log) != n+1 {
			t.Errorf("not said: %v", err)
		}
		if p := a.Own(); !strings.Contains(p.Last, last) || p.LastAt.IsZero() != (svc == station.Tower) {
			t.Errorf("%s: last message %q at %v, want %q", svc, p.Last, p.LastAt, last)
		}
	}
	// Another airfield: neither shown, nor said, by hand or after the delay.
	for _, late := range []bool{false, true} {
		a.E.SetField(geo.Batumi)
		a.Control.Desk.Asks = nil
		a.Voices.Hear("Batumi Ground, Colt 1-1, request taxi", "")
		if len(a.Control.Desk.Asks) != 1 {
			t.Fatalf("%d suggestions", len(a.Control.Desk.Asks))
		}
		id := a.Control.Desk.Asks[0].Id
		a.E.SetField(geo.FieldNamed("Caucase", "Kutaisi"))
		n = len(a.Log)
		if late {
			do(`{"do":"delay","delay":10}`)
			a.Control.ControlTick(time.Now().Add(15 * time.Second))
		} else if do(`{"do":"say","id":%d}`, id) == nil {
			t.Error("the suggestion of the former airfield is accepted")
		}
		if b, _ := json.Marshal(a.Control.ControlView("")); len(a.Log) != n || !strings.Contains(string(b), `"asks":[]`) {
			t.Errorf("still there: %v %s", a.Log[n:], b)
		}
	}
}

// An order given before the first call of the pilot is checked like any other.
func TestControlFirstCall(t *testing.T) {
	r := newCrewRig(t, "parking")
	a := r.a
	a.Voices.HearOn("Batumi Ground, Colt 1-1, radio check", "", geo.Batumi.Freqs(station.Ground)[:1], true)
	a.Control.ControlCmd(`{"do":"hold","svc":"tower","on":true}`)
	if err := a.Control.ControlCmd(`{"do":"free","key":"own","svc":"tower","order":"lineup"}`); err != nil {
		t.Fatal(err)
	}
	a.Voices.HearOn("cleared for takeoff runway "+a.Own().LastRwy+", Colt 1-1", "", geo.Batumi.Freqs(station.Tower)[:1], true)
	if p := a.Own(); !strings.Contains(p.Last, "negative, line up and wait") || p.Phase != model.PhLineup || p.Pending != "" {
		t.Errorf("answer %q, phase %s, %s", p.Last, p.Phase, p.Pending)
	}
}

// A suggestion waits for the person who controls: what the pilot says meanwhile does not answer it, with or
// without voices, here or in a group.
func TestControlWaits(t *testing.T) {
	a := newApp(t.TempDir())
	a.Cfg.RealFreq, a.Syn = false, nil
	guest := &multi.Seat{Peer: srs.Peer{Name: "Bob"}, Eng: atc.New(geo.Batumi)}
	for _, c := range []struct {
		name, svc string
		x         *multi.Seat
		e         *atc.Engine
	}{
		{"text only", station.Ground, nil, a.E},
		{"text only, without frequencies", "", nil, a.E},
		{"in a group", station.Ground, guest, guest.Eng},
		{"in a group, without frequencies", "", guest, guest.Eng},
	} {
		if c.x != nil {
			a.Sharing.Sh = &multi.Shared{A: a.Sharing, Net: &srs.Net{}, Grp: &srs.Friends{}, Seats: map[string]*multi.Seat{"bob": c.x}}
		}
		p := c.e.Pilot("own", "Colt 1-1")
		p.Svc, p.Hail = c.svc, station.Ground
		c.e.Air.Held = map[string]bool{desk.SeatKey(c.e.State, station.Ground): true}
		c.e.Out = func(p *model.Pilot, text string) { a.Control.Propose(c.x, c.e, p, text) }
		a.Control.Forget()
		c.e.Say(p, "taxi", "13", "taxi to holding point runway 13")
		if c.e.Hear(p, "Roger, Colt 1-1"); !p.Replied || len(a.Control.Desk.Asks) != 1 {
			t.Fatalf("%s: %d suggestions", c.name, len(a.Control.Desk.Asks))
		}
		if err := a.Control.ControlCmd(fmt.Sprintf(`{"do":"say","id":%d}`, a.Control.Desk.Asks[0].Id)); err != nil {
			t.Fatal(err)
		}
		if !p.Due(time.Now()) {
			t.Errorf("%s: no readback is expected", c.name)
		}
	}
}

// A sector drawn again while its suggestion waits is the same one: the order still asks for a readback.
func TestControlRedrawn(t *testing.T) {
	a := newApp(t.TempDir())
	a.Cfg.RealFreq, a.Syn = false, nil
	p := a.Own()
	sector := func(name string) *geo.Zone {
		return &geo.Zone{Map: "Caucase", Name: name, Drawn: true, FreqC: []float64{133.1}}
	}
	for name, due := range map[string]bool{"North": true, "South": false} {
		p.Svc, p.Zone = station.Civil, sector("North")
		a.E.Air.Held = map[string]bool{desk.SeatKey(a.E.State, station.Civil): true}
		a.E.Say(p, "climb", "", "climb flight level 200")
		p.Zone = sector(name)
		if a.E.Hear(p, "Roger, Colt 1-1"); !p.Replied || len(a.Control.Desk.Asks) != 1 { // to something else
			t.Fatalf("sector %s: %d suggestions", name, len(a.Control.Desk.Asks))
		}
		if err := a.Control.ControlCmd(fmt.Sprintf(`{"do":"say","id":%d}`, a.Control.Desk.Asks[0].Id)); err != nil {
			t.Fatal(err)
		}
		if p.Due(time.Now()) != due {
			t.Errorf("sector %s: readback expected: %v", name, !due)
		}
	}
}

// En route, a suggestion goes out on the frequencies of its own region, even if the pilot has called another
// one since. On an airfield, it goes with its runway, and all of them when Ogma takes control again.
func TestControlElsewhere(t *testing.T) {
	a := newApp(t.TempDir())
	p := a.Own()
	zone := func(f string) *geo.Zone { return geo.ZoneOf[geo.FieldNamed("Caucase", f)] }
	here := zone("Batumi")
	var there *geo.Zone
	for _, z := range geo.ZonesOn("Caucase") {
		if z != here && len(z.Freqs(station.Civil)) > 0 {
			there = z
		}
	}
	p.Svc, p.Zone = station.Civil, here
	a.E.Air.Held = map[string]bool{desk.SeatKey(a.E.State, station.Civil): true}
	a.E.Say(p, "", "", "read you five by five")
	name := a.E.Station(p, station.Civil)
	a.E.SetField(geo.FieldNamed("Caucase", "Kutaisi"))
	p.Zone = there
	if name == a.E.Station(p, station.Civil) {
		t.Fatal("the same station")
	}
	if b, _ := json.Marshal(a.Control.ControlView("")); !strings.Contains(string(b), name) {
		t.Errorf("no %s in %s", name, b)
	}
	a.Syn = &spokenBy{}
	a.Speech = make(chan core.Speech, 5)
	a.Cfg.RealFreq = false
	a.Control.ControlCmd(fmt.Sprintf(`{"do":"say","id":%d}`, a.Control.Desk.Asks[0].Id))
	if len(a.Speech) != 1 {
		t.Fatal("not said")
	}
	if q := (<-a.Speech).P; q.Zone != here || p.Zone != there {
		t.Errorf("said by %s, want %s", a.E.Station(q, station.Civil), name)
	}

	dhafra := geo.FieldNamed("Golfe Persique", "Al Dhafra")
	for _, c := range []struct {
		rwy, text string
		left      int
	}{
		{dhafra.RwyA, "cleared to land", 0},
		{"", "report runway vacated", 1},
		{"07", "cross runway 07", 0}, // on a route forgotten with the strip
		{"", "roger minimum fuel, you are cleared to land runway " + dhafra.RwyA, 0},
	} {
		a.E.SetField(dhafra)
		a.E.Strips.SetStrip(dhafra.Strips[0])
		a.Control.Forget()
		p = a.Own()
		p.Svc = station.Tower
		a.E.Air.Held = map[string]bool{desk.SeatKey(a.E.State, station.Tower): true}
		a.E.Say(p, "", c.rwy, "%s", c.text)
		if a.Control.ControlView(""); len(a.Control.Desk.Asks) != 1 {
			t.Errorf("%s: dropped without a change of strip", c.text)
		}
		a.E.Strips.SetStrip(dhafra.Strips[1])
		if a.Control.ControlTick(time.Now()); len(a.Control.Desk.Asks) != c.left {
			t.Errorf("%s: %d suggestions after a change of strip, want %d", c.text, len(a.Control.Desk.Asks), c.left)
		}
	}
	a.Sharing.Sh = &multi.Shared{A: a.Sharing, Net: &srs.Net{}}
	if a.Sharing.Sh.Begin(false); len(a.Control.Desk.Asks) != 0 {
		t.Error("a suggestion outlives its pilot")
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
		if v := a.Control.ControlView(""); len(v.Positions) < 3 {
			t.Errorf("%s : %v", f.Map, v.Positions)
		}
	}
}
