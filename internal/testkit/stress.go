package testkit

import (
	"regexp"
)

// Destructive test: a pilot who says anything, on any frequency, in any aircraft,
// at every airfield. OGMA_STRESS=n multiplies the duration.

var BadText = regexp.MustCompile(`%!|NaN|Inf\b|  |, ,|,,|\.\.|, ?\.|(^|[ ,])-\d|<nil>|, $| ,|runway ,|runway $`)

// English words that must not remain in a translated message.
var Leftover = regexp.MustCompile(`(?i)\b(the|heading|runway|feet|report|miles?|turn|with|when|and|until|your|you|hold|short|final|cleared|contact|number|follow|via the|remain|at|on|is|knots|degrees|until|then|after|before|clear|below|above|left|right|north|south|east|west)\b`)
