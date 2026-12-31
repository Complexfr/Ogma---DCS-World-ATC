package nlu

import (
	"regexp"
)

// Special procedures: arresting cables ashore, hung ordnance, flight without
// radio, birds and pilot reports.

var procRules = []rule{
	rl("hung", 1.25, `\b(hung|hang|hanging|stuck|unexpended) (?:practice |live |inert |training |dummy )?(ordnance|ordinance|stores?|bombs?|missiles?|rockets?|guns?|weapons?|munitions?|mavericks?)\b|\b(bomb|missile|rocket|weapon|store)s? (is |are )?(hung|stuck|did not release|failed to release)\b|\bhung (up )?(on )?(left|right|station)\b|\b(gun|cannon) (is )?jammed\b`),
	rl("dearmed", 1.25, `\bde ?arm\w* (is )?(complete|completed|done|finished)\b|\b(ordnance|weapons?|aircraft|jet) (is |are )?(now )?(safed|secured?|pinned)\b|\bpins? (are )?in\b`),
	rl("cable", 1.24, `\b(arrest\w*|cable|hook|barrier|trap) ?(engagement|landing|approach|gear|down|is down|recovery)?\b`),
	rl("bird", 1.22, `\b(flocks?|birds?|geese|seagulls?|vultures?)\b`),
	rl("pirep", 1.22, `\b(pilots? reports?|pireps?|pie rep)\b|\b(turbulence|turbulent|icing|wind ?shear|br(aking|eaking|eak in) action|cloud (base|bases|tops?)|(bases|tops) (at|are))\b`),
	rl("nordo", 1.24, `\b(no radio|nordo|radio out|without radio|comm? out|zip lip|light (gun )?signals?)\b`),
}

func init() { rules = append(procRules, rules...) }

func RegexpHas(re, s string) bool { return regexp.MustCompile(re).MatchString(s) }
