// Command check runs the project's checks the same way for everyone: people, CI and
// coding agents, on any system where Go runs.
//
//	go run ./tools/check          formatting, modules, vet, build, repository rules
//	go run ./tools/check test     the test suite, in parallel shards
//	go run ./tools/check race     the same with the race detector, without the long flights
//	go run ./tools/check all      the three above
//	go run ./tools/check fuzz     sends random data to what reads the network, 20 s each
//	go run ./tools/check sync     rewrites .claude/skills from .agents/skills
//
// -shards n sets the number of shards; -short leaves out the long flights.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// Long simulated flights, with nothing running in parallel: no use to the race detector.
	long = regexp.MustCompile(`^(TestStressEngine|TestVectorsAboveTerrain|TestMarathon|TestEveryPoint|TestRandom|TestPlaces|TestManyPilots|TestCreateEverywhere)$`)
	// These tests listen on Ogma's fixed ports: never two at a time.
	ports = regexp.MustCompile(`^(TestPanelLua|TestOverlayLua|TestExportLua|TestExportPort|TestStartAndClose|TestCloseHearing|TestCloseHolds|TestCloseShared|TestWindowServer|TestPhoneServer|TestPhoneClosing)$`)

	failed bool
)

// minCover is the share of the code the test suite must run, in percent. Raise it when the
// tests improve. Only CI checks it, on Linux: elsewhere, tests without Lua are skipped.
const minCover = 84.0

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
	case "fuzz":
		fuzz()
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

// output returns what the command answers, without its messages: go prints "go: downloading..."
// on the error output when its cache is empty. After a failure, it returns both.
func output(env []string, name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	c.Env = append(os.Environ(), env...)
	var out, messages bytes.Buffer
	c.Stdout, c.Stderr = &out, &messages
	err := c.Run()
	if err != nil {
		out.Write(messages.Bytes())
	}
	return out.String(), err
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
	run("the airfields are coherent (see the airfields skill)", nil, "run", "./tools/airfields")
	rule("comments are in English", french())
	shape()
	rule("values are in assets/config, not in the code", written())
	locks, work := threads()
	rule("a lock is always released (see docs/adr/0004)", locks)
	rule("background work goes through Life (see docs/adr/0005)", work)
	rule("the layers are respected (see docs/adr/0002)", layers())
	rule("the decisions are listed and complete (see docs/adr/0001)", records())
	rule(".claude/skills matches .agents/skills (go run ./tools/check sync)", stale())
}

// The domain decides without touching the outside world: these are the only packages
// of the standard library it may import.
var pure = strings.Fields(`bufio bytes compress/gzip compress/zlib container/heap crypto/rand encoding/base64
	encoding/json errors fmt hash/fnv io iter log maps math math/big math/rand math/rand/v2 path regexp slices sort
	strconv strings sync sync/atomic time unicode unicode/utf8`)

// common are the packages that every layer may use, from the lowest: the files of the program
// and its settings.
var common = []string{"ogma/assets", "ogma/internal/config"}

func in(p, layer string) bool { return p == layer || strings.HasPrefix(p, layer+"/") }

// misplaced tells why package p may not import i, "" if it may.
func misplaced(p, i string) string {
	const domain, adapter, app, kit = "ogma/internal/domain", "ogma/internal/adapter", "ogma/internal/app", "ogma/internal/testkit"
	own := in(i, "ogma")
	switch {
	case in(i, kit) && !in(p, kit):
		return "is for tests"
	case in(p, domain) && own && !slices.Contains(common, i) && !in(i, domain):
		return "is outside the domain"
	case in(p, domain) && !own && !slices.Contains(pure, i):
		return "does not belong in the domain: ask for it through a port"
	case in(p, adapter) && in(i, app):
		return "is above the adapters"
	}
	if n := slices.Index(common, p); n >= 0 && own && !slices.Contains(common[:n], i) {
		return "is above: everything uses this package"
	}
	return ""
}

// layers lists the imports that go against the architecture, in every file whatever
// its system or build tags. The compiler already refuses cycles.
func layers() (bad []string) {
	for _, f := range goFiles() {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		t, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		for _, x := range t.Imports {
			i, _ := strconv.Unquote(x.Path.Value)
			if why := misplaced(path.Join("ogma", path.Dir(f)), i); why != "" {
				bad = append(bad, f+": "+i+" "+why)
			}
		}
	}
	return
}

// goFiles lists the Go files of the repository.
func goFiles() (files []string) {
	filepath.WalkDir(".", func(f string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && strings.HasPrefix(d.Name(), ".") && f != "." {
			return filepath.SkipDir
		}
		if filepath.Ext(f) == ".go" {
			files = append(files, filepath.ToSlash(f))
		}
		return nil
	})
	return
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
	for _, f := range goFiles() {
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

// tests builds the tests of every package once, then runs them in shards that share
// nothing but the processor.
func tests(race, short bool, shards int) {
	start := time.Now()
	tmp, err := os.MkdirTemp("", "ogma-check")
	if err != nil {
		report("temporary folder", "", err)
		return
	}
	defer os.RemoveAll(tmp)
	cover, name := filepath.Join(tmp, "cover"), "tests"
	os.Mkdir(cover, 0o755)
	if race {
		cover, name = "", "race"
	}
	pkgs, out, err := buildTests(tmp, race)
	if err != nil {
		report(name+": build", out, err)
		return
	}
	parts, out, err := deal(pkgs, short, shards)
	if err != nil {
		report(name+": list of the tests", out, err)
		return
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	pass, skip := 0, []string{}
	for _, part := range parts {
		wg.Go(func() {
			for i, p := range pkgs {
				if len(part[i]) == 0 {
					continue
				}
				out, err := p.run(part[i], cover)
				mu.Lock()
				pass += strings.Count(out, "\n--- PASS: ")
				for _, l := range strings.Split(out, "\n") {
					if t, ok := strings.CutPrefix(strings.TrimSpace(l), "--- SKIP: "); ok { // also a part of a test
						skip = append(skip, strings.Fields(t)[0])
					}
				}
				if err != nil {
					report(name+", package "+p.name, failures(out), err)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	slices.Sort(skip)
	fmt.Printf("%s: %d passed, %d skipped in %s\n", name, pass, len(skip), time.Since(start).Round(time.Second))
	if len(skip) > 0 {
		fmt.Println("skipped:", strings.Join(skip, " "))
	}
	if !race {
		covered(cover, os.Getenv("CI") != "" && runtime.GOOS == "linux" && !short)
	}
}

// buildTests compiles the tests of every package in tmp. After a failure, it returns the
// messages of go.
func buildTests(tmp string, race bool) (pkgs []testPkg, out string, err error) {
	args := []string{"test", "-c", "-cover", "-coverpkg=ogma/internal/config,ogma/internal/domain/...,ogma/internal/adapter/...,ogma/internal/app/..."}
	if race {
		// The voice codec is C code translated to Go: it computes offsets from a null pointer,
		// which the pointer checks added by -race refuse.
		args = []string{"test", "-c", "-race", "-gcflags=github.com/kazzmir/opus-go/...=-d=checkptr=0"}
	}
	if out, err = output(nil, "go", "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}} {{.Dir}}{{end}}", "./..."); err != nil {
		return
	}
	args = append(args, "-o", tmp+string(filepath.Separator))
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		p, dir, _ := strings.Cut(strings.TrimSpace(l), " ")
		bin := path.Base(p) + ".test"
		if runtime.GOOS == "windows" {
			bin += ".exe"
		}
		pkgs = append(pkgs, testPkg{path.Base(p), dir, filepath.Join(tmp, bin)})
		args = append(args, p)
	}
	out, err = output(nil, "go", args...)
	return
}

// deal shares the tests between the shards: for each of them, the tests of each package. The
// first one has the tests that listen on fixed ports.
func deal(pkgs []testPkg, short bool, shards int) (parts []map[int][]string, out string, err error) {
	parts = make([]map[int][]string, max(1, shards)+1)
	for i := range parts {
		parts[i] = map[int][]string{}
	}
	n := 0
	for i, p := range pkgs {
		if out, err = output(nil, p.bin, "-test.list", "^Test"); err != nil {
			return
		}
		for _, t := range strings.Fields(out) {
			switch {
			case short && long.MatchString(t):
			case ports.MatchString(t):
				parts[0][i] = append(parts[0][i], t)
			default:
				k := 1 + n%(len(parts)-1)
				parts[k][i] = append(parts[k][i], t)
				n++
			}
		}
	}
	return
}

// covered tells how much of the code the tests ran, from what they wrote in dir. enforce
// refuses less than minCover.
func covered(dir string, enforce bool) {
	text := filepath.Join(dir, "all.txt")
	out, err := output(nil, "go", "tool", "covdata", "textfmt", "-i="+dir, "-o="+text)
	if err == nil {
		out, err = output(nil, "go", "tool", "cover", "-func="+text)
	}
	m := regexp.MustCompile(`total:.*?([\d.]+)%`).FindStringSubmatch(out)
	if err != nil || m == nil {
		report("coverage", out, errors.Join(err, errors.New("not measured")))
		return
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	if n < minCover && enforce {
		report("coverage", "test what the change adds", fmt.Errorf("%.1f %% of the code, %.1f %% at least", n, minCover))
		return
	}
	fmt.Printf("coverage: %.1f %% of the code\n", n)
}

// fuzz looks for data that crashes what reads the network. Go keeps what it finds in
// testdata/fuzz: to commit with the fix, the test suite then checks it again.
func fuzz() {
	list, err := output(nil, "go", "test", "-list", "^Fuzz", "./...")
	if err != nil {
		report("fuzz: list", list, err)
		return
	}
	var found []string
	for _, l := range strings.Split(list, "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) == 1 && strings.HasPrefix(l, "Fuzz"):
			found = append(found, f[0])
		case len(f) > 1 && f[0] == "ok":
			for _, t := range found {
				out, err := output(nil, "go", "test", "-run", "^$", "-fuzz", "^"+t+"$", "-fuzztime", "20s", f[1])
				report("fuzz "+f[1]+" "+t, out, err)
			}
			found = nil
		}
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
