// Command weigh measures what docs/adr/0015 costs and what it brings: the clear requests ATC has confirmed for
// nothing, and the messages it still gets wrong.
//
//	go run ./tools/weigh        the figures
//	go run ./tools/weigh -v     with each message asked again, or wrong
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
	all := flag.Bool("v", false, "show each message asked again, or wrong")
	flag.Parse()
	if err := run(*all); err != nil {
		fmt.Fprintln(os.Stderr, "FAILED:", err)
		os.Exit(1)
	}
}

func run(all bool) error {
	fmt.Println("Messages understood: what ATC has confirmed first")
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
			c.add(nlu.Parsed{Intent: x[1], Norm: x[2], LocalSaid: local(x)}, x[2], all)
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

// local gives the words of a request for a local procedure: they name it, and the airfield is not in the file.
func local(x []string) string {
	if x[1] == "local" {
		return x[2]
	}
	return ""
}

// unwanted runs the messages that must not be cleared, the emergencies and the answers.
func unwanted(all bool) error {
	l, err := lines("tools/weigh/unwanted.txt")
	if err != nil {
		return err
	}
	total, bad := map[string]int{}, map[string]int{}
	for _, x := range l {
		kind := x[1]
		total[kind]++
		if said, ok := right(kind, x[0], x[2]); !ok {
			bad[kind]++
			if all {
				fmt.Printf("    %s: %q, ATC says %q\n", kind, x[2], said)
			}
		}
	}
	fmt.Println("Messages ATC gets wrong")
	for _, k := range []struct{ kind, name string }{
		{"none", "carried out, though it asks for nothing"},
		{"emergency", "emergency not seen"},
		{"no", "taken for a yes"},
		{"yes", "yes not accepted"},
	} {
		fmt.Printf("  %-42s %3d of %3d\n", k.name, bad[k.kind], total[k.kind])
	}
	return nil
}

// reAsks: ATC does nothing yet.
var reAsks = regexp.MustCompile(`\b(?:confirm|say again|say your \w+|use short phrases)\b`)

// right gives a message to the engine, and tells whether it does what a message of this kind asks for.
func right(kind, phase, text string) (said string, ok bool) {
	e, p := engine(phase, false)
	p.Svc, p.Rwy = station.Tower, "13"
	switch phase {
	case model.PhNew, model.PhStart:
		p.Svc, p.Rwy = station.Ground, ""
	case model.PhHold:
		p.Rwy = "31"
	}
	if kind == "yes" || kind == "no" {
		p.Confirm, p.LastAt = &nlu.Parsed{Intent: "taxi", Score: 1, Norm: "zzz"}, e.Now()
	}
	q := e.Hear(p, text)
	switch kind {
	case "emergency":
		return p.Last, nlu.ActOf(q.Intent) == nlu.Emergency
	case "yes":
		return p.Last, q.Intent == "taxi" && q.Plain
	case "no":
		return p.Last, !(q.Intent == "taxi" && q.Plain)
	}
	return p.Last, nlu.ActOf(q.Intent) != nlu.Request || p.Last == "" || reAsks.MatchString(p.Last)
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
