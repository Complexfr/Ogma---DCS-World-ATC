package simkit

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/french"
	"ogma/internal/domain/station"
)

var msgs struct {
	sync.Mutex
	miss map[string]string
}

// HeardMsg collects the messages of stations without an airfield during the tests:
// all must have their translation.
func HeardMsg(p *atc.Pilot, s string) {
	if p == nil || p.Svc == "" || !station.IsSide(p.Svc) {
		return
	}
	msgs.Lock()
	defer msgs.Unlock()
	if msgs.miss == nil {
		msgs.miss = map[string]string{}
	}
	french.ToFrench(s, p.Callsign, func(x string) {
		slip := strings.HasPrefix(s, x+", correction, ") // wrong callsign said on purpose
		if station.SideNames[p.Svc] != x && !atc.ReExact.MatchString(x) && !slip {
			msgs.miss[x] = s
		}
	})
}

// ReportMissing fails the run if a message had no French.
func ReportMissing(code int) int {
	var l []string
	for x, s := range msgs.miss {
		l = append(l, fmt.Sprintf("    _test.go: no French for %q in %q", x, s))
	}
	sort.Strings(l)
	if len(l) > 0 {
		fmt.Println(strings.Join(l, "\n"))
		code = max(code, 1)
	}
	return code
}
