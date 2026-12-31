package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// Beyond this number of paths, a function is too long to be read and tested.
const maxPaths = 15

// Functions written before the limit, with their number of paths. The list only
// shrinks: CI compares it with the one of the branch a pull request goes to.
const tolerated = "tools/check/complex.txt"

// readTolerated reads lines such as "23 internal/domain/atc Engine.Tick".
func readTolerated(list string) map[string]int {
	m := map[string]int{}
	for l := range strings.Lines(list) {
		n := 0
		fmt.Sscan(l, &n)
		if _, name, ok := strings.Cut(strings.TrimSpace(l), " "); ok && n > 0 {
			m[name] = n
		}
	}
	return m
}

// grown lists what a change adds to the tolerated functions. One that only moves to another
// package, under the same name, is not new.
func grown(now, before map[string]int) (bad []string) {
	left := maps.Clone(before)
	maps.DeleteFunc(left, func(f string, _ int) bool { return now[f] > 0 })
	short := func(f string) string { return f[strings.LastIndex(f, " ")+1:] }
	for _, f := range slices.Sorted(maps.Keys(now)) {
		was := before[f]
		if was == 0 {
			for _, g := range slices.Sorted(maps.Keys(left)) {
				if short(g) == short(f) {
					was = left[g]
					delete(left, g)
					break
				}
			}
		}
		if now[f] > was {
			bad = append(bad, fmt.Sprintf("%s: %d paths, %d before: split it", f, now[f], was))
		}
	}
	return
}

// toleratedAt reads the list in the branch a pull request goes to; ok is false if that
// branch has none yet.
func toleratedAt(branch string) (list string, ok bool, err error) {
	if out, err := output(nil, "git", "fetch", "--quiet", "--depth=1", "origin", branch); err != nil {
		return out, false, err
	}
	if out, err := output(nil, "git", "ls-tree", "--name-only", "FETCH_HEAD", tolerated); err != nil || strings.TrimSpace(out) == "" {
		return out, false, err
	}
	list, err = output(nil, "git", "show", "FETCH_HEAD:"+tolerated)
	return list, err == nil, err
}

func shape() {
	s, err := readSource()
	if err != nil {
		report("the code can be read", "", err)
		return
	}
	b, _ := os.ReadFile(tolerated)
	now := readTolerated(string(b))
	rule("one class per file, named after it", append(s.crowded(), s.misnamed()...))
	rule(fmt.Sprintf("no function has more than %d paths, except the older ones of %s", maxPaths, tolerated), s.tangled(now))
	if base := os.Getenv("GITHUB_BASE_REF"); base != "" { // pull request, in CI
		list, ok, err := toleratedAt(base)
		switch {
		case err != nil:
			report("list of the older functions in "+base, list, err)
		case ok:
			rule(tolerated+" only shrinks", grown(now, readTolerated(list)))
		}
	}
}
