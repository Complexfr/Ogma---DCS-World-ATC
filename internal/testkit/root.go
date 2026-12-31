// Package testkit holds what the tests of several packages share. It knows none of
// the packages it helps to test.
package testkit

import (
	"os"
	"path/filepath"
	"regexp"
)

// Path gives the full path of a file of the repository: each test runs in the
// folder of its package.
func Path(name string) string {
	d, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return filepath.ToSlash(filepath.Join(d, name))
		}
		up := filepath.Dir(d)
		if up == d {
			panic("go.mod not found")
		}
		d = up
	}
}

// Version reads the version in main.go.
func Version() string {
	b, _ := os.ReadFile(Path("main.go"))
	m := regexp.MustCompile(`version = "([0-9.]+)"`).FindSubmatch(b)
	if m == nil {
		panic("no version in main.go")
	}
	return string(m[1])
}
