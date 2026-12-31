package main

import (
	"os/exec"
	"strings"
)

// testPkg is a package with tests, and the program that runs them.
type testPkg struct{ name, dir, bin string }

// run runs these tests. The code they went through is noted in cover, if it is not empty.
func (p testPkg) run(tests []string, cover string) (string, error) {
	c := exec.Command(p.bin, "-test.v", "-test.timeout", "30m", "-test.run", "^("+strings.Join(tests, "|")+")$")
	if cover != "" {
		c.Args = append(c.Args, "-test.gocoverdir="+cover)
	}
	c.Dir = p.dir
	b, err := c.CombinedOutput()
	return string(b), err
}
