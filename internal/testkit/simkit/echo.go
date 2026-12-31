package simkit

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
)

// With OGMA_ECHO=1, the test pilot reads back every ATC message, in several ways.
// ATC must stay silent and nothing must change: all the other tests must therefore
// still pass.
var (
	echoOn  = os.Getenv("OGMA_ECHO") != ""
	echoMu  sync.Mutex
	echoBad = map[string]string{}
	reAsks  = regexp.MustCompile(`(?i)\bsay\b|\bconfirm\b|read back|did not understand|unable|negative|standard phraseology|do you|request taxi first|\?`)
	reNoSay = regexp.MustCompile(`^(wind|traffic|good day|good (morning|evening)|roger|identified|radar contact|caution|number|you are|information|[A-Z]\w+ (Tower|Ground|Approach|Control|Military|Radar))\b`)
)

func readbacks(last string) []string {
	var l []string
	for _, x := range strings.Split(last, ", ") {
		if !reNoSay.MatchString(x) {
			l = append(l, x)
		}
	}
	if len(l) == 0 {
		return nil
	}
	all := strings.Join(l, ", ")
	o := []string{all + ", Colt 1-1", "roger, " + strings.ReplaceAll(all, "report ", "will report ") + ", Colt 1-1"}
	if len(l) > 1 {
		o = append(o, strings.Join(l[len(l)-2:], ", ")+", Colt 1-1")
	}
	return o
}

func Echo(e *atc.Engine, p *model.Pilot, keep *string) {
	if !echoOn || e.French || p.Last == "" || reAsks.MatchString(p.Last) || p.LastKind == "clearance" || p.Confirm != nil {
		return
	}
	last, out := p.Last, e.Out
	defer func() { e.Out = out }()
	for _, s := range readbacks(last) {
		said := ""
		e.Out = func(_ *model.Pilot, x string) { said = x }
		was := fmt.Sprint(p.Phase, p.Pending, p.Svc, p.Sent, p.Rwy, p.Kind, p.Circuits, p.Reg, p.Rule, p.IFR.On, p.IFR.App, p.Vector, p.Rush, p.Exit, p.Via)
		q := e.Hear(p, s)
		now := fmt.Sprint(p.Phase, p.Pending, p.Svc, p.Sent, p.Rwy, p.Kind, p.Circuits, p.Reg, p.Rule, p.IFR.On, p.IFR.App, p.Vector, p.Rush, p.Exit, p.Via)
		if said != "" || was != now {
			k := regexp.MustCompile(`\d+|\b[A-Z]\w+`).ReplaceAllString(s, "#")
			echoMu.Lock()
			if _, ok := echoBad[k]; !ok {
				echoBad[k] = fmt.Sprintf("ECHO ATC    %s\n     PILOTE %s\n     ATC    %s  [%s %.2f] %s -> %s", last, s, said, q.Intent, q.Score, was, now)
				fmt.Println(echoBad[k])
			}
			echoMu.Unlock()
			return
		}
	}
}
