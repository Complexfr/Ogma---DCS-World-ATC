package main

import "strings"

// finding is something wrong, or surprising, about an airfield. rule is short and does not
// change: with the airfield, it names the finding in known.txt.
type finding struct {
	field string // "Syrie|Hama"
	rule  string // "route 27"; "dcs ils 27" if it comes from the files of DCS
	text  string
}

func (f finding) key() string { return f.field + "|" + f.rule }

// fromDcs: only the audit can see it, on a computer where DCS is installed.
func (f finding) fromDcs() bool { return strings.HasPrefix(f.rule, "dcs ") }
