// Command weigh measures what docs/adr/0015 would change, without changing it: the requests ATC would have
// confirmed instead of carrying them out, and the messages it clears today by mistake.
//
//	go run ./tools/weigh        the figures
//	go run ./tools/weigh -v     with each message that changes
package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

func main() {
	all := flag.Bool("v", false, "show each message that changes")
	flag.Parse()
	if err := run(*all); err != nil {
		fmt.Fprintln(os.Stderr, "FAILED:", err)
		os.Exit(1)
	}
}

func run(all bool) error {
	fmt.Println("Messages understood today: what would be asked again")
	for _, s := range []struct{ name, file string }{
		{"test suite, tuned on", "tools/weigh/carried-tuned.txt"},
		{"test suite, held out", "tools/weigh/carried-held.txt"},
	} {
		l, err := lines(s.file)
		if err != nil {
			return err
		}
		var c count
		for _, x := range l {
			c.add(nlu.Parsed{Intent: x[1], Norm: x[2]}, x[2], all)
		}
		c.show(s.name)
	}
	for _, s := range []struct {
		name, file string
		french     bool
	}{
		{"english.txt", "testdata/english.txt", false},
		{"french.txt", "testdata/french.txt", true},
		{"french-control.txt", "testdata/french-control.txt", true},
	} {
		l, err := lines(s.file)
		if err != nil {
			return err
		}
		var c count
		for _, x := range l {
			if q := hear(x[0], x[len(x)-1], s.french); q.Score >= config.Hearing.Sure {
				c.add(q, x[len(x)-1], all)
			}
		}
		c.show(s.name)
	}
	return unwanted(all)
}

// unwanted runs the messages that must not be cleared, the emergencies and the answers.
func unwanted(all bool) error {
	l, err := lines("tools/weigh/unwanted.txt")
	if err != nil {
		return err
	}
	spoken := 0
	total, today, after := map[string]int{}, map[string]int{}, map[string]int{}
	for _, x := range l {
		kind := x[1]
		total[kind]++
		now, then := wrong(kind, x[0], x[2])
		if now {
			today[kind]++
		}
		if then {
			after[kind]++
		}
		if said := reply(x[0], x[2]); kind == "none" && now && reClears.MatchString(said) {
			spoken++
			if all {
				fmt.Printf("    %q: ATC says today %q\n", x[2], said)
			}
		}
		if all && (now || then) {
			fmt.Printf("    %s: %q, wrong today: %t, after: %t\n", kind, x[2], now, then)
		}
	}
	fmt.Println("Messages ATC gets wrong                              today  after")
	for _, k := range []struct{ kind, name string }{
		{"none", "carried out, though it asks for nothing"},
		{"emergency", "emergency not seen"},
		{"no", "taken for a yes"},
		{"yes", "yes not accepted"},
	} {
		fmt.Printf("  %-42s %3d    %3d    %3d\n", k.name, total[k.kind], today[k.kind], after[k.kind])
	}
	fmt.Printf("  %d of the %d carried out today end with a clearance spoken by ATC\n", spoken, today["none"])
	return nil
}

// reClears: ATC lets the aircraft do something.
var reClears = regexp.MustCompile(`\b(?:cleared|approved|taxi to|line up|vectors|enter the control zone)\b`)

// reply gives what ATC says today to this message, on the position of this phase.
func reply(phase, text string) string {
	e, p := engine(phase, false)
	p.Svc, p.Rwy = station.Tower, "13"
	switch phase {
	case model.PhNew, model.PhStart:
		p.Svc, p.Rwy = station.Ground, ""
	case model.PhHold:
		p.Rwy = "31"
	}
	e.Hear(p, text)
	return p.Last
}

// wrong tells whether a message of this kind is misunderstood by the engine, then by the proposal.
func wrong(kind, phase, text string) (now, then bool) {
	if kind == "yes" || kind == "no" {
		now, then = answer(phase, text)
		if kind == "yes" {
			return !now, !then
		}
		return now, then
	}
	q := hear(phase, text, false)
	w := nlu.Weigh(q)
	if kind == "emergency" {
		return nlu.ActOf(q.Intent) != nlu.Emergency, w.Act != nlu.Emergency
	}
	now = q.Score >= config.Hearing.Sure && nlu.ActOf(q.Intent) == nlu.Request
	return now, now && w.Clear()
}

// answer tells whether a message said after "confirm taxi" is a yes, for the engine, then for the proposal.
func answer(phase, text string) (now, then bool) {
	e, p := engine(phase, false)
	p.Confirm = &nlu.Parsed{Intent: "taxi", Score: 1, Norm: "zzz"}
	q := e.Hear(p, text)
	return q.Intent == "taxi" && q.Score >= config.Hearing.Sure, nlu.SaysYes(nlu.Parse(text, p.Accepted(), nil, e.F), "taxi")
}

// hear gives a message to an engine, in this phase of the flight.
func hear(phase, text string, french bool) nlu.Parsed {
	e, p := engine(phase, french)
	return nlu.Parse(e.English(text), p.Accepted(), e.Prior(p), e.F)
}

func engine(phase string, french bool) (*atc.Engine, *model.Pilot) {
	now := time.Now()
	e := atc.Open(geo.Batumi, desk.Ports{Now: func() time.Time { return now }, Out: func(*model.Pilot, string) {}})
	e.French = french
	o := traffic.Obs{ID: "1", Type: "F-16C_50", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, AltM: geo.Batumi.ElevFt * geo.Ft}
	switch phase {
	case model.PhNew, model.PhStart, model.PhTaxi, model.PhHold, model.PhLineup, model.PhRollout:
	default:
		o.Lon, o.AGLm = o.Lon+0.1, 600
		o.AltM += o.AGLm
	}
	e.Tr.SetOwn(o, now)
	p := e.Pilot("own", "Colt 1-1")
	p.Phase, p.Contacted, p.Greeted = phase, true, true
	return e, p
}

// lines reads a file of fields separated by bars, without its comments.
func lines(file string) (l [][]string, err error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	for x := range strings.Lines(string(b)) {
		if x = strings.TrimSpace(x); x != "" && x[0] != '#' {
			l = append(l, strings.Split(x, "|"))
		}
	}
	return l, nil
}
