// Command airfields checks and updates what Ogma knows about the airfields: assets/airfields.json
// and the taxiway charts. The procedure is in .agents/skills/airfields/SKILL.md.
//
//	go run ./tools/airfields                      the data is coherent, and score.txt is up to date
//	go run ./tools/airfields show "Syrie|Hama"    everything known about an airfield, to read over
//	go run ./tools/airfields audit                compares with the files of the installed DCS
//	go run ./tools/airfields audit -write         and copies its ILS and beacons
//	go run ./tools/airfields survey dcs.log       compares with runways measured in DCS (survey.lua),
//	                                              and drafts the airfields that are missing
//	go run ./tools/airfields chart "Syrie|Hama"   prints a taxiway chart
//	go run ./tools/airfields chart -put f.json    replaces it, or adds it (-osm: from OpenStreetMap)
//	go run ./tools/airfields format               rewrites airfields.json, one airfield per line
//	go run ./tools/airfields score -write         rewrites score.txt
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	if out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}").Output(); err != nil || os.Chdir(strings.TrimSpace(string(out))) != nil {
		fmt.Fprintln(os.Stderr, "run this from the Ogma repository")
		os.Exit(1)
	}
	name, args := "check", os.Args[1:]
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	if err := run(name, args); err != nil {
		fmt.Fprintln(os.Stderr, "FAILED:", err)
		os.Exit(1)
	}
}

func run(name string, args []string) error {
	set := flag.NewFlagSet(name, flag.ExitOnError)
	write := set.Bool("write", false, "change the files")
	put := set.Bool("put", false, "chart: read the file and store it")
	osm := set.Bool("osm", false, "chart: it comes from OpenStreetMap, not from DCS")
	dcs := set.String("dcs", installed(), "folder of DCS World")
	set.Parse(args)
	d, err := load()
	if err != nil {
		return err
	}
	switch name {
	case "check":
		return check(d)
	case "format":
		return d.save()
	case "score":
		if *write {
			return os.WriteFile(scoreFile, []byte(score(d)), 0o644)
		}
		fmt.Print(score(d))
		return nil
	case "audit":
		return audit(d, *dcs, *write)
	}
	if set.NArg() != 1 {
		return errors.New("one argument expected: see the top of tools/airfields/main.go")
	}
	switch name {
	case "show":
		return show(d, set.Arg(0))
	case "survey":
		return survey(d, set.Arg(0), *dcs)
	case "chart":
		if *put {
			return putChart(d, set.Arg(0), *osm)
		}
		return printChart(d, set.Arg(0))
	}
	return fmt.Errorf("unknown command %q", name)
}

// installed finds DCS: the variable DCS_DIR, then the usual folders.
func installed() string {
	l := []string{os.Getenv("DCS_DIR")}
	for c := 'C'; c <= 'H'; c++ {
		l = append(l, string(c)+`:\Program Files\Eagle Dynamics\DCS World`, string(c)+`:\SteamLibrary\steamapps\common\DCSWorld`)
	}
	for _, d := range append(l, `C:\Program Files (x86)\Steam\steamapps\common\DCSWorld`) {
		if _, err := os.Stat(d + "/Mods/terrains"); d != "" && err == nil {
			return d
		}
	}
	return ""
}

// check refuses what is new: known.txt has what is accepted, and why.
func check(d *data) error {
	known, err := readKnown()
	if err != nil {
		return err
	}
	bad := known.compare(rules(d), func(f finding) bool { return !f.fromDcs() })
	if b, err := os.ReadFile(scoreFile); err != nil || string(b) != score(d) {
		bad = append(bad, scoreFile+" is out of date: run score -write, read its diff, and explain any number that gets worse")
	}
	if len(bad) > 0 {
		return fmt.Errorf("%d to fix, or to accept in %s with the reason\n%s", len(bad), knownFile, strings.Join(bad, "\n"))
	}
	fmt.Printf("%d airfields, %d charts: all good\n", len(d.rows), len(d.dcs)+len(d.osm))
	return nil
}
