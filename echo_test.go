package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// Avec OGMA_ECHO=1, le pilote des essais collationne chaque message de l'ATC,
// de plusieurs façons. L'ATC doit se taire et rien ne doit changer : tous les
// autres essais doivent donc encore passer.
var (
	echoOn  = os.Getenv("OGMA_ECHO") != ""
	echoMu  sync.Mutex
	echoBad = map[string]string{}
	reAsks  = regexp.MustCompile(`(?i)\bsay\b|\bconfirm\b|read back|did not understand|unable|negative|standard phraseology|do you|request taxi first|\?`)
	reNoSay = regexp.MustCompile(`^(wind|traffic|good day|good (morning|evening)|roger|identified|radar contact|caution|number|you are|information|[A-Z]\w+ (Tower|Ground|Approach|Control|Military|Radar))\b`)
)

func readbacks(last string) []string {
	var l []string
	for _, x := range strings.Split(last, ", ") {
		if !reNoSay.MatchString(x) {
			l = append(l, x)
		}
	}
	if len(l) == 0 {
		return nil
	}
	all := strings.Join(l, ", ")
	o := []string{all + ", Colt 1-1", "roger, " + strings.ReplaceAll(all, "report ", "will report ") + ", Colt 1-1"}
	if len(l) > 1 {
		o = append(o, strings.Join(l[len(l)-2:], ", ")+", Colt 1-1")
	}
	return o
}

func echo(e *Engine, p *Pilot, keep *string) {
	if !echoOn || e.French || p.last == "" || reAsks.MatchString(p.last) || p.lastKind == "clearance" || p.confirm != nil {
		return
	}
	last, out := p.last, e.Out
	defer func() { e.Out = out }()
	for _, s := range readbacks(last) {
		said := ""
		e.Out = func(_ *Pilot, x string) { said = x }
		was := fmt.Sprint(p.Phase, p.Pending, p.Svc, p.sent, p.Rwy, p.Kind, p.Circuits, p.Reg, p.Rule, p.IFR.On, p.IFR.App, p.Vector, p.Rush, p.exit, p.via)
		q := e.Hear(p, s)
		now := fmt.Sprint(p.Phase, p.Pending, p.Svc, p.sent, p.Rwy, p.Kind, p.Circuits, p.Reg, p.Rule, p.IFR.On, p.IFR.App, p.Vector, p.Rush, p.exit, p.via)
		if said != "" || was != now {
			k := regexp.MustCompile(`\d+|\b[A-Z]\w+`).ReplaceAllString(s, "#")
			echoMu.Lock()
			if _, ok := echoBad[k]; !ok {
				echoBad[k] = fmt.Sprintf("ECHO ATC    %s\n     PILOTE %s\n     ATC    %s  [%s %.2f] %s -> %s", last, s, said, q.Intent, q.Score, was, now)
				fmt.Println(echoBad[k])
			}
			echoMu.Unlock()
			return
		}
	}
}

// Retour du vol du 27/12 : consigne répétée prise pour un compte rendu.
func TestReportEcho(t *testing.T) {
	r := newRig(t, "inbound")
	r.p.Svc, r.p.Phase = svcMilitary, phEnroute
	r.hear("Georgia Military, Colt 1-1, request tactical clearance")
	for i := 0; !strings.Contains(r.last, "report operations complete") && i < 3; i++ {
		r.p.XP.Wait, r.p.CodeBy = false, r.e.org(r.p)
		r.p.Code = "3731"
		r.hear("Colt 1-1, request tactical clearance")
	}
	r.want("report operations complete")
	for _, s := range []string{"One zero one three will report to operation complete, code one one.", "QNH 1013, report operation complete, Colt 1-1", "own separation, QNH 1013, operations complete, Colt 1-1"} {
		r.now = r.now.Add(8 * time.Second)
		r.hear(s)
		if r.last != "" || r.p.Rule != "T" {
			t.Errorf("%q : %q", s, r.last)
		}
	}
	r.hear("Colt 1-1, operations complete")
	r.want("roger, operations complete")
}

func TestAskFrequency(t *testing.T) {
	r := newRig(t, "inbound")
	for s, want := range map[string]string{
		"Colt one one gives me frequency of um air military uh regulation uh organized.": "Georgia Military frequency",
		"Call twenty one, say George A military frequency.":                              "Georgia Military frequency",
		"Call twenty one, give me Georgia military frequency.":                           "Georgia Military frequency",
		"Colt 1-1, say Kutaisi Tower frequency":                                          "Kutaisi Tower frequency 134.0",
		"Colt 1-1, what is the ground frequency":                                         "Batumi Ground frequency 131.2",
		"Colt 1-1, request frequency change":                                             "frequency change approved",
	} {
		r.hear(s)
		r.want(want)
	}
}

func TestTransition(t *testing.T) {
	r := newRig(t, "inbound")
	r.e.QNH = 1013.25
	if r.e.ta() != 7000 || r.e.tl() != 90 {
		t.Error("Batoumi", r.e.ta(), r.e.tl())
	}
	for v, want := range map[int]string{5000: "5000 feet", 7000: "7000 feet", 8000: "flight level 090", 15000: "flight level 150"} {
		if g := r.e.lvl(v); g != want {
			t.Error(v, g)
		}
	}
	_, atis := r.e.atis()
	if !strings.Contains(atis, "Transition level 090") {
		t.Error(atis)
	}
	r.hear("Colt 1-1, say transition level")
	r.want("transition altitude 7000 feet, transition level 090, ")
	// Pression basse : le niveau monte, et protège toujours du relief.
	r.e.QNH = 960
	if r.e.tl() != 95 || r.e.safeLvl(10000) != "flight level 115" {
		t.Error(r.e.tl(), r.e.safeLvl(10000))
	}
	r.e.QNH = 1013.25
	r.e.Tr.Own.Type = "F-16C_50"
	o := r.e.Tr.Own
	pass := func(alt, vs float64) string { o.AltFt, o.VS = alt, vs; en, _ := r.e.transition(r.p); return en }
	pass(3000, 2000)
	if s := pass(7100, 2000); !strings.Contains(s, "set 29.92") {
		t.Error("montée", s)
	}
	if s := pass(9500, 2000); s != "" {
		t.Error("répété", s)
	}
	if s := pass(8700, -2000); !strings.Contains(s, "set altimeter 29.92") {
		t.Error("descente", s)
	}
	o.AltFt = 15000
	r.p.IFR.On = true
	r.e.level(r.p, Parsed{Norm: "request descent 5000 feet"}, o)
	r.want("descend 5000 feet, altimeter 29.92, QNH 1013, transition level 090")
	r.e.level(r.p, Parsed{Norm: "request descent 8000 feet"}, o)
	r.want("8000 feet not available, transition layer, descend 7000 feet")

	for _, f := range fields {
		e := newEngine(f)
		e.QNH = 1013.25
		ta, tl := e.ta(), e.tl()
		if zoneOf[f].Old {
			if ta != 0 || e.lvl(20000) != "20000 feet" {
				t.Error(f.Name, "1944", ta)
			}
			continue
		}
		if zoneOf[f].TA == 0 && float64(ta) < f.ElevFt+3000 || ta > 18000 || tl*100 < ta || tl%5 != 0 {
			t.Error(f.Map, f.Name, ta, tl)
		}
	}
	e := newEngine(fieldNamed("Nevada", "Nellis"))
	for q, want := range map[float64]int{1013.3: 180, 1000: 190, 975: 200} {
		if e.QNH = q; e.ta() != 18000 || e.tl() != want {
			t.Error("Nevada", q, e.ta(), e.tl())
		}
	}
}

// Demandes d'information simples, telles que dites et telles qu'entendues,
// auprès de chaque contrôleur (retour du vol du 27/12).
func TestInfoAsks(t *testing.T) {
	asks := map[string][]string{
		"QNH 1013":         {"say QNH", "request QNH", "what's the QNH", "confirm QNH", "say again QNH", "say again the altimeter", "request altimeter", "give me the QNH please", "QNH", "say Queen H", "request Q and H", "request queen age", "requests cue n h", "can I have the QNH", "altimeter setting"},
		"runway 31":        {"say runway in use", "request runway in use", "what is the runway in use", "say again runway in use", "which runway is active", "what's the active runway", "say again, runway news.", "say again or anyway in news.", "Request Renewing News.", "request runway", "runway in use", "confirm runway in use", "request landing information", "request airfield information", "request weather", "say weather", "what's the visibility"},
		"wind 290":         {"say wind", "request wind", "wind check", "what's the wind", "say again wind", "request wind information"},
		"transition level": {"say transition level", "request transition level", "what's the transition level", "say again transition level"},
		"frequency":        {"say approach frequency", "what is the tower frequency", "say military frequency", "give me ground frequency"},
	}
	for _, svc := range []string{svcGround, svcTower, svcApproach, svcCivil, svcMilitary, svcAwacs, svcJtac, svcRange} {
		place := "inbound"
		if svc == svcGround || svc == svcTower {
			place = "parking"
		}
		for want, l := range asks {
			for i, x := range l {
				r := newRig(t, place)
				r.e.QNH, r.e.WindOK, r.e.WindDir, r.e.WindKt = 1013, true, 290, 6
				r.now = r.now.Add(time.Second)
				r.last = ""
				says := []string{"Colt 1-1, " + x}
				if i%2 == 0 { // premier contact, puis en cours d'échange
					says = append(says, "Call twenty one, "+x)
				}
				for _, s := range says {
					r.last = ""
					if sideSvc(svc) {
						r.e.HearSide(svc, s)
					} else {
						if r.p.Svc != svc {
							r.p.Svc, r.p.new = svc, true
						}
						r.e.Hear(r.p, s)
					}
					if !strings.Contains(r.last, want) && !strings.Contains(r.last, "Approach on 131.4") {
						q := parse(s, "Colt 1-1", nil, batumi)
						t.Errorf("%s %q : %q [%s %.2f %s]", svc, s, r.last, q.Intent, q.Score, q.Norm)
					}
					r.now = r.now.Add(50 * time.Second)
				}
			}
		}
	}
	// « Cultureman, confirm » répond bien à « confirm overhead break ».
	r := newRig(t, "inbound")
	r.p.confirm = &Parsed{Intent: "overhead", Score: 1}
	r.p.last = "confirm overhead break"
	r.hear("Cultureman, confirm.")
	r.want("overhead approach approved")
}
