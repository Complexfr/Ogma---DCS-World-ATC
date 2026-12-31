// Command check runs the project's checks the same way for everyone: people, CI and
// coding agents, on any system where Go runs.
//
//	go run ./tools/check          formatting, modules, vet, build, repository rules
//	go run ./tools/check test     the test suite, in parallel shards
//	go run ./tools/check race     the same with the race detector, without the long flights
//	go run ./tools/check all      the three above
//	go run ./tools/check sync     rewrites .claude/skills from .agents/skills
//
// -shards n sets the number of shards; -short leaves out the long flights.
package main

import (
	"flag"
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	// Long simulated flights, with nothing running in parallel: no use to the race detector.
	long = regexp.MustCompile(`^(TestStressEngine|TestVectorsAboveTerrain|TestMarathon|TestEveryPoint|TestRandom|TestPlaces|TestManyPilots|TestCreateEverywhere)$`)
	// These tests listen on Ogma's fixed UDP ports: never two at a time.
	ports = regexp.MustCompile(`^(TestPanelLua|TestOverlayLua|TestExportLua)$`)

	failed bool
)

func main() {
	shards := flag.Int("shards", max(2, runtime.NumCPU()/2), "test shards run at the same time")
	short := flag.Bool("short", false, "leave out the long simulated flights")
	flag.Parse()
	root, err := output(nil, "go", "list", "-m", "-f", "{{.Dir}}")
	if err == nil {
		err = os.Chdir(strings.TrimSpace(root))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "run this from the Ogma repository:", err)
		os.Exit(1)
	}
	switch flag.Arg(0) {
	case "":
		static()
	case "test":
		tests(false, *short, *shards)
	case "race":
		tests(true, true, *shards)
	case "all":
		static()
		tests(false, *short, *shards)
		tests(true, true, *shards)
	case "sync":
		for f, s := range pointers() {
			os.MkdirAll(filepath.Dir(f), 0o755)
			report(f, "", os.WriteFile(f, []byte(s), 0o644))
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
	if failed {
		fmt.Println("\nFAILED")
		os.Exit(1)
	}
	fmt.Println("\nall good")
}

func output(env []string, name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	c.Env = append(os.Environ(), env...)
	b, err := c.CombinedOutput()
	return string(b), err
}

func report(what, out string, err error) {
	if err == nil {
		fmt.Println("ok   ", what)
		return
	}
	failed = true
	fmt.Printf("FAIL  %s: %v\n%s\n", what, err, strings.TrimSpace(out))
}

func static() {
	run := func(what string, env []string, args ...string) {
		out, err := output(env, "go", args...)
		report(what, out, err)
	}
	out, err := output(nil, "gofmt", "-l", ".")
	if err == nil && strings.TrimSpace(out) != "" {
		err = fmt.Errorf("run gofmt -w on these files")
	}
	report("formatting", out, err)
	run("go.mod is tidy", nil, "mod", "tidy", "-diff")
	run("vet, linux", []string{"GOOS=linux"}, "vet", "./...")
	run("vet, windows", []string{"GOOS=windows"}, "vet", "./...")
	tmp, err := os.MkdirTemp("", "ogma-check")
	if err != nil {
		report("temporary folder", "", err)
		return
	}
	defer os.RemoveAll(tmp)
	run("Ogma.exe builds", []string{"GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0"}, "build", "-trimpath", "-ldflags", "-s -w -H windowsgui", "-o", filepath.Join(tmp, "Ogma.exe"), ".")
	rule("comments are in English", french())
	rule(".claude/skills matches .agents/skills (go run ./tools/check sync)", stale())
}

func rule(what string, bad []string) {
	var err error
	if len(bad) > 0 {
		err = fmt.Errorf("%d to fix", len(bad))
	}
	report(what, strings.Join(bad, "\n"), err)
}

// Radio phrases and window texts may be quoted in French: only what is outside the
// quotes counts.
var (
	quoted   = regexp.MustCompile("\"[^\"]*\"|'[^' ][^']*'|«[^»]*»|`[^`]*`|\\([^()]*\\)")
	frenchly = regexp.MustCompile(`(?i)\b(?:le|les|des|une|dans|avec|pour|sont|cette|qui|sans|du|aux)\b`)
)

func isFrench(s string) bool {
	return len(frenchly.FindAllString(quoted.ReplaceAllString(s, ""), 3)) >= 2
}

// french lists the comments that look French in the Go and Lua files.
func french() (bad []string) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		b, _ := os.ReadFile(f)
		fs := token.NewFileSet()
		tf := fs.AddFile(f, -1, len(b))
		var s scanner.Scanner
		s.Init(tf, b, nil, scanner.ScanComments)
		for {
			p, t, lit := s.Scan()
			if t == token.EOF {
				break
			}
			if t == token.COMMENT && isFrench(lit) {
				bad = append(bad, fmt.Sprintf("%s:%d: %s", f, tf.Line(p), lit))
			}
		}
	}
	for _, g := range []string{"assets/*.lua", "testdata/dcs/*.lua"} {
		files, _ := filepath.Glob(g)
		for _, f := range files {
			b, _ := os.ReadFile(f)
			for i, l := range strings.Split(string(b), "\n") {
				if _, c, ok := strings.Cut(l, "-- "); ok && isFrench(c) {
					bad = append(bad, fmt.Sprintf("%s:%d: %s", filepath.ToSlash(f), i+1, strings.TrimSpace(c)))
				}
			}
		}
	}
	return
}

// pointers gives the files of .claude/skills: Claude Code does not read
// .agents/skills, so each skill there only points to the shared text.
func pointers() map[string]string {
	m := map[string]string{}
	files, _ := filepath.Glob(".agents/skills/*/SKILL.md")
	for _, f := range files {
		b, _ := os.ReadFile(f)
		p := strings.SplitN(strings.ReplaceAll(string(b), "\r\n", "\n"), "---\n", 3)
		if len(p) != 3 {
			continue
		}
		f = filepath.ToSlash(f)
		m[strings.Replace(f, ".agents/", ".claude/", 1)] = "---\n" + p[1] + "---\n\nRead `" + f + "` and follow it.\n"
	}
	return m
}

func stale() (bad []string) {
	want := pointers()
	if len(want) == 0 {
		return []string{"no skill found in .agents/skills"}
	}
	for f, s := range want {
		if b, err := os.ReadFile(f); err != nil || strings.ReplaceAll(string(b), "\r\n", "\n") != s {
			bad = append(bad, f)
		}
	}
	have, _ := filepath.Glob(".claude/skills/*/SKILL.md")
	for _, f := range have {
		if _, ok := want[filepath.ToSlash(f)]; !ok {
			bad = append(bad, f+" has no source")
		}
	}
	return
}

// tests builds the tests once, then runs them in shards that share nothing but the
// processor.
func tests(race, short bool, shards int) {
	start := time.Now()
	tmp, err := os.MkdirTemp("", "ogma-check")
	if err != nil {
		report("temporary folder", "", err)
		return
	}
	defer os.RemoveAll(tmp)
	bin, args, name := filepath.Join(tmp, "ogma.test.exe"), []string{"test", "-c"}, "tests"
	if race {
		args, name = append(args, "-race"), "race"
	}
	if out, err := output(nil, "go", append(args, "-o", bin, ".")...); err != nil {
		report(name+": build", out, err)
		return
	}
	list, err := output(nil, bin, "-test.list", "^Test")
	if err != nil {
		report(name+": list", list, err)
		return
	}
	parts := make([][]string, max(1, shards)+1)
	for i, t := range strings.Fields(list) {
		switch {
		case short && long.MatchString(t):
		case ports.MatchString(t):
			parts[0] = append(parts[0], t)
		default:
			k := 1 + i%(len(parts)-1)
			parts[k] = append(parts[k], t)
		}
	}
	parts = slices.DeleteFunc(parts, func(p []string) bool { return len(p) == 0 })
	var wg sync.WaitGroup
	var mu sync.Mutex
	pass, skip := 0, []string{}
	for i, p := range parts {
		wg.Go(func() {
			out, err := output(nil, bin, "-test.v", "-test.timeout", "30m", "-test.run", "^("+strings.Join(p, "|")+")$")
			mu.Lock()
			defer mu.Unlock()
			pass += strings.Count(out, "\n--- PASS: ")
			for _, l := range strings.Split(out, "\n") {
				if t, ok := strings.CutPrefix(l, "--- SKIP: "); ok {
					skip = append(skip, strings.Fields(t)[0])
				}
			}
			if err != nil {
				report(fmt.Sprintf("%s, shard %d of %d", name, i+1, len(parts)), failures(out), err)
			}
		})
	}
	wg.Wait()
	slices.Sort(skip)
	fmt.Printf("%s: %d passed, %d skipped in %s\n", name, pass, len(skip), time.Since(start).Round(time.Second))
	if len(skip) > 0 {
		fmt.Println("skipped:", strings.Join(skip, " "))
	}
}

// failures keeps the output of the tests that did not pass, and whatever follows
// the last one: Ogma's tests print whole radio exchanges.
func failures(out string) string {
	var b strings.Builder
	var test []string
	flush := func(keep bool) {
		if n := len(test); keep && n > 150 {
			test = append(append(test[:20:20], fmt.Sprintf("... %d lines ...", n-140)), test[n-120:]...)
		}
		if keep {
			b.WriteString(strings.Join(test, "\n") + "\n")
		}
		test = nil
	}
	for _, l := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(l, "=== RUN   "); ok && !strings.Contains(name, "/") {
			flush(false)
		}
		test = append(test, l)
		if strings.HasPrefix(l, "--- FAIL") {
			flush(true)
		} else if strings.HasPrefix(l, "--- PASS") || strings.HasPrefix(l, "--- SKIP") {
			flush(strings.Contains(strings.Join(test, "\n"), "DATA RACE"))
		}
	}
	flush(true)
	return b.String()
}
