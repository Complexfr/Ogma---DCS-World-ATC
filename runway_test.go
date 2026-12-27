package main

import (
	"strings"
	"testing"
	"time"
)

// park pose un avion arrêté sur la piste, à d mètres du seuil et c de l'axe.
func (r *rig) park(id, typ string, d, c float64) func() {
	return func() { r.put(id, typ, "", r.e.F.From(r.p.Rwy, -d, c), r.e.F.ElevFt+6, 0, 0) }
}

// keep fait avancer le temps en répétant ces avions.
func (r *rig) keep(sec float64, l ...func()) {
	for ; sec > 0; sec-- {
		for _, f := range l {
			f()
		}
		r.run(1)
	}
}

// line met l'avion du pilote sur la piste, au seuil.
func (r *rig) line(d float64) {
	r.p.Rwy = "31"
	r.s.Own.pos, r.s.Own.q = r.e.F.From("31", -d, 0), nil
	r.run(4)
}

func TestRunwayClear(t *testing.T) {
	for _, c := range []struct {
		say string
		ok  bool
	}{
		{"Colt 1-1, runway is clear", true},
		{"Tower, Colt 1-1, there is nobody on the runway", true},
		{"Colt 1-1, negative, no traffic on the runway", true},
		{"runway one three is clear of traffic, Colt 1-1", true},
		{"Colt 1-1, the runway looks empty", true},
		{"Colt 1-1, is the runway clear", false},
		{"Colt 1-1, holding position, will report runway clear", false},
		{"Colt 1-1, runway is not clear", false},
	} {
		r := newRig(t, "hold")
		r.p.Rwy = "31"
		g := r.park("g", "Su-25", 900, 5)
		r.keep(3, g)
		r.hear("Batumi Tower, Colt 1-1, ready for departure")
		r.want("on the runway, report runway clear")
		r.last = ""
		r.keep(8, g)
		r.hear(c.say)
		r.keep(2, g)
		if strings.Contains(r.last, "parking") {
			t.Errorf("%q : %q", c.say, r.last)
		}
		if got := strings.Contains(r.last, "line up and wait") || strings.Contains(r.last, "cleared for takeoff"); got != c.ok {
			t.Errorf("%q : %q", c.say, r.last)
		}
	}
	// Un avion qui roule sur la piste compte toujours.
	r := newRig(t, "hold")
	r.p.Rwy = "31"
	x := 900.0
	g := func() {
		r.put("g", "Su-25", "", r.e.F.From("31", -x, 0), r.e.F.ElevFt+6, 20, r.e.F.RwyHdg("31"))
		x += 10
	}
	r.keep(3, g)
	r.hear("Batumi Tower, Colt 1-1, ready for departure")
	r.last = ""
	r.hear("Colt 1-1, runway is clear")
	if strings.Contains(r.last, "line up") || strings.Contains(r.last, "cleared") {
		t.Error("piste donnée devant un avion qui roule : ", r.last)
	}
}

// Ramat David, le 27/12 : deux avions du même type arrêtés au seuil avec le pilote.
func TestLineUpTogether(t *testing.T) {
	for _, c := range []struct {
		say, typ string
		at       float64
		ok       bool
	}{
		{"Batumi Tower, Colt 1-1, three ships request line up", "FA-18C_hornet", 60, true},
		{"Batumi Tower, Colt 1-1, request line up", "FA-18C_hornet", 60, true},
		{"Batumi Tower, Colt 1-1, request line up", "FA-18C_hornet", 900, false},
		{"Batumi Tower, Colt 1-1, request line up", "Su-25", 60, false},
	} {
		r := newRig(t, "hold")
		r.line(30)
		a, b := r.park("a", c.typ, c.at, 12), r.park("b", c.typ, c.at-20, -12)
		r.keep(3, a, b)
		r.last = ""
		r.hear(c.say)
		if c.ok && len(r.e.others(r.p)) != 0 {
			t.Errorf("%q : le compagnon compte encore", c.say)
		}
		if got := !strings.Contains(r.last, "traffic"); got != c.ok {
			t.Errorf("%q, %s à %.0f m : %q", c.say, c.typ, c.at, r.last)
		}
	}
	r := newRig(t, "hold")
	r.hear("Batumi Tower, Colt 1-1, 3 ships, ready for departure")
	if r.p.Flight != 3 {
		t.Error("patrouille de trois non comprise")
	}
}

// Un avion en vol qui s'arrête net n'est plus là ; un avion garé, si.
func TestFrozenPlane(t *testing.T) {
	tr, now := newTraffic(batumi), time.Unix(1e9, 0)
	put := func(id string, d float64) {
		la, lo := batumi.Geo(batumi.From("13", d, 0))
		tr.Put(Obs{ID: id, Type: "F-16C_50", Lat: la, Lon: lo, AltM: 3400, AGLm: -1}, now)
	}
	d := 9000.0
	step := func(sec int, v float64) {
		for ; sec > 0; sec-- {
			d -= v
			now = now.Add(time.Second)
			put("vol", d)
			put("fixe", 20000)
		}
	}
	step(10, 150)
	if len(tr.List()) != 2 {
		t.Fatal("deux avions attendus")
	}
	step(10, 0)
	if len(tr.List()) != 2 {
		t.Error("retiré trop tôt : une coupure courte n'efface personne")
	}
	step(10, 0)
	if l := tr.List(); len(l) != 1 || l[0].ID != "fixe" {
		t.Error("l'avion figé compte encore")
	}
	step(2, 150)
	if len(tr.List()) != 2 {
		t.Error("l'avion qui bouge à nouveau doit revenir")
	}
}

func TestRunwayClearFrench(t *testing.T) {
	for _, s := range []string{"la piste est libre", "il n'y a personne sur la piste"} {
		e := newEngine(batumi)
		e.French = true
		if got := e.english(s); !strings.Contains(got, "runway is clear") {
			t.Errorf("%q -> %q", s, got)
		}
	}
}

// Le 27/12 : copilote coupé, il annonçait quand même la transition.
func TestCopilotMute(t *testing.T) {
	for _, mode := range []string{"", copAll} {
		a := &App{}
		a.cfg.Copilot, a.cfg.Transit = mode, true
		if got := a.remindsTransition(); got != (mode != "") {
			t.Errorf("copilote %q : rappel %v", mode, got)
		}
	}
}
