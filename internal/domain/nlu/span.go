package nlu

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"ogma/internal/domain/phrase"
)

// span is a rule that tells which words it has read: the ones it skips are in groups named gap.
type span struct {
	intent string
	re     *regexp.Regexp
	gaps   []int
}

// mark notes the letters read by a match, without the gaps.
func (s span) mark(known []bool, m []int) {
	skipped := make(map[int]bool)
	for _, g := range s.gaps {
		for i := m[2*g]; i >= 0 && i < m[2*g+1]; i++ {
			skipped[i] = true
		}
	}
	for i := m[0]; i < m[1]; i++ {
		if !skipped[i] {
			known[i] = true
		}
	}
}

// reSkips: the parts of a rule that take any word.
var reSkips = phrase.RegexpMust(`\(\\w\+ \)[*+?]?|\.\*|\\w\{\d+,\}|\[a-z\]\{\d+,\}|(?:\b|\()\\w\+`)

// spans reads the rules once, when they have all been added.
var spans = sync.OnceValue(func() (l []span) {
	for _, r := range rules {
		n := 0
		s := span{intent: r.intent, re: regexp.MustCompile(skips(r.re.String(), &n))}
		for i, name := range s.re.SubexpNames() {
			if strings.HasPrefix(name, "gap") {
				s.gaps = append(s.gaps, i)
			}
		}
		l = append(l, s)
	}
	return l
})

// reWordEnd: the rule is in the middle of a word, "extend\w*".
var reWordEnd = phrase.RegexpMust(`(?:^|[^\\a-z])[a-z_]+$|[a-z_]{2,}$`)

// skips names the parts of a rule that take any word.
func skips(re string, n *int) string {
	var b strings.Builder
	from := 0
	for _, m := range reSkips.FindAllStringIndex(re, -1) {
		part, before := re[m[0]:m[1]], re[:m[0]]
		if strings.HasPrefix(part, `\w`) && before != "" && reWordEnd.MatchString(before) {
			continue // the end of a word: "extend\w*"
		}
		if strings.HasPrefix(part, `(\w`) && !strings.HasPrefix(part, `(\w+ )`) {
			continue
		}
		*n++
		fmt.Fprintf(&b, `%s(?P<gap%d>%s)`, re[from:m[0]], *n, part)
		from = m[1]
	}
	return b.String() + re[from:]
}
