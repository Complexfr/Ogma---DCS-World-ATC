package radio

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ogma/assets"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/nlu"
)

// ---- Checklists --------------------------------------------------------------------

type checkItem struct{ En, EnOK, Fr, FrOK string }

type checkList struct {
	ID, En, Fr string
	Items      []checkItem
}

type checkPlane struct {
	Planes []string
	Lists  []checkList
}

type checkRun struct {
	l  checkList
	at int
}

func ParseChecks(s string) (l []checkPlane) {
	cut := func(s string) (a, b, c, d string) {
		en, fr, ok := strings.Cut(s, "|")
		if !ok {
			fr = en
		}
		a, b, _ = strings.Cut(en, "=")
		c, d, _ = strings.Cut(fr, "=")
		return strings.TrimSpace(a), strings.TrimSpace(b), strings.TrimSpace(c), strings.TrimSpace(d)
	}
	for _, x := range strings.Split(s, "\n") {
		x = strings.TrimSpace(strings.TrimPrefix(x, "\ufeff"))
		switch {
		case x == "" || x[0] == '#':
		case x[0] == '[':
			p := checkPlane{}
			for _, n := range strings.Split(strings.Trim(x, "[]"), ",") {
				p.Planes = append(p.Planes, strings.TrimSpace(n))
			}
			l = append(l, p)
		case x[0] == '=' && len(l) > 0:
			f := strings.Split(x[1:], "|")
			for len(f) < 3 {
				f = append(f, f[len(f)-1])
			}
			p := &l[len(l)-1]
			p.Lists = append(p.Lists, checkList{ID: strings.TrimSpace(f[0]), En: strings.TrimSpace(f[1]), Fr: strings.TrimSpace(f[2])})
		case len(l) > 0 && len(l[len(l)-1].Lists) > 0:
			p := &l[len(l)-1]
			c := &p.Lists[len(p.Lists)-1]
			en, enOK, fr, frOK := cut(x)
			c.Items = append(c.Items, checkItem{en, enOK, fr, frOK})
		}
	}
	return
}

// checks returns the aircraft's lists: its own, then the general ones.
func (a *Crew) checks() []checkList {
	if a.Duty.Lists == nil {
		if b, err := os.ReadFile(filepath.Join(a.Dir, "checklists.txt")); err == nil {
			a.Duty.Lists = ParseChecks(string(b))
		}
		if len(a.Duty.Lists) == 0 {
			a.Duty.Lists = ParseChecks(assets.Checklists)
		}
	}
	plane := a.Plane
	if a.Cfg.Source == "sim" && a.E.Tr.Own != nil {
		plane = a.E.Tr.Own.Type
	}
	var out []checkList
	for _, star := range []bool{false, true} {
		for _, p := range a.Duty.Lists {
			for _, n := range p.Planes {
				if (n == "*") != star || !star && (plane == "" || !strings.HasPrefix(strings.ToLower(plane), strings.ToLower(n))) {
					continue
				}
				for _, l := range p.Lists {
					if !slices.ContainsFunc(out, func(x checkList) bool { return x.ID == l.ID }) {
						out = append(out, l)
					}
				}
			}
		}
	}
	order := []string{"start", "taxi", "takeoff", "fencein", "fenceout", "landing", "after"}
	slices.SortStableFunc(out, func(x, y checkList) int {
		i, j := slices.Index(order, x.ID), slices.Index(order, y.ID)
		if i < 0 {
			i = len(order)
		}
		if j < 0 {
			j = len(order)
		}
		return i - j
	})
	return out
}

var checkWords = []struct{ re, id string }{
	{`\b(after|apres) (landing|atterrissage|l'atterrissage)\b|\bpost landing\b`, "after"},
	{`\b(landing|approach|atterrissage|approche)\b`, "landing"},
	{`\b(take ?off|decollage|departure)\b`, "takeoff"},
	{`\b(taxi\w*|roulage)\b`, "taxi"},
	{`\b(start\w*|mise en route|demarrage)\b`, "start"},
	{`\b(fence|fens) out\b|\bsortie de zone\b`, "fenceout"},
	{`\b(fence|fens)( in)?\b|\bentree (en|de) zone\b|\bcombat\b`, "fencein"},
}

func (a *Crew) checkAsk(t string) {
	if nlu.RegexpHas(`\b(cancel|stop|abort|annule\w*|arrete)\b`, t) {
		a.Duty.run = nil
		a.Bord(ByCopilot, "Checklist cancelled.", "Checklist annulée.")
		return
	}
	id := ""
	for _, w := range checkWords {
		if nlu.RegexpHas(w.re, t) {
			id = w.id
			break
		}
	}
	if id == "" { // depending on the phase
		o, ph := a.E.Tr.Own, a.Own().Phase
		switch {
		case o == nil || o.Ground && (ph == model.PhNew || ph == ""):
			id = "start"
		case o.Ground && ph == model.PhStart:
			id = "taxi"
		case ph == model.PhRollout:
			id = "after"
		case o.Ground:
			id = "takeoff"
		default:
			id = "landing"
		}
	}
	for _, l := range a.checks() {
		if l.ID == id {
			a.checkStart(l)
			return
		}
	}
	a.Bord(ByCopilot, "No such checklist.", "Je n'ai pas cette checklist.")
}

func (a *Crew) checkStart(l checkList) {
	a.Duty.run, a.Duty.runAt = &checkRun{l: l}, time.Now()
	a.Bord(ByCopilot, l.En+" checklist. "+checkLine(l.Items[0], false), "Checklist "+strings.ToLower(l.Fr)+". "+checkLine(l.Items[0], true))
}

func checkLine(i checkItem, fr bool) string {
	if fr {
		return i.Fr + ", " + i.FrOK + "."
	}
	return i.En + ", " + i.EnOK + "."
}

// checkReply moves on in the list when the answer matches the item read.
func (a *Crew) checkReply(t string) bool {
	r := a.Duty.run
	if r == nil || time.Since(a.Duty.runAt) > config.Crew.ChecklistLife || len(strings.Fields(t)) > 6 {
		return false
	}
	i := r.l.Items[r.at]
	ok := reCheckOK.MatchString(t)
	for _, w := range strings.Fields(french.ReFrSpace.ReplaceAllString(french.FrPlainText.Replace(strings.ToLower(i.En+" "+i.EnOK+" "+i.Fr+" "+i.FrOK)), " ")) {
		ok = ok || len(w) > 2 && slices.Contains(strings.Fields(t), w)
	}
	if ok {
		a.checkNext()
	}
	return ok
}

func (a *Crew) checkNext() {
	r := a.Duty.run
	if r == nil {
		return
	}
	if r.at++; r.at >= len(r.l.Items) {
		a.Duty.run = nil
		a.Bord(ByCopilot, r.l.En+" checklist complete.", "Checklist "+strings.ToLower(r.l.Fr)+" terminée.")
		return
	}
	a.Duty.runAt = time.Now()
	i := r.l.Items[r.at]
	a.Bord(ByCopilot, checkLine(i, false), checkLine(i, true))
}

// CheckCmd comes from the window or the phone.
func (a *Crew) CheckCmd(id string) {
	switch id {
	case "+":
		a.checkNext()
	case "":
		a.Duty.run = nil
	default:
		for _, l := range a.checks() {
			if l.ID == id {
				a.checkStart(l)
			}
		}
	}
}

// CheckInfo is what the pages show of the checklists.
type CheckInfo struct {
	Lists []CheckName `json:"lists"`
	Run   *CheckRun   `json:"run,omitempty"`
}

// CheckName is a checklist that can be read.
type CheckName struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// CheckRun is the one being read, and the item it is at.
type CheckRun struct {
	Title string   `json:"title"`
	At    int      `json:"at"`
	Items []string `json:"items"`
}

func (a *Crew) CheckView() CheckInfo {
	fr := a.FrenchOn()
	name := func(l checkList) string {
		if fr {
			return l.Fr
		}
		return l.En
	}
	l := []CheckName{}
	for _, x := range a.checks() {
		l = append(l, CheckName{x.ID, name(x)})
	}
	out := CheckInfo{Lists: l}
	if r := a.Duty.run; r != nil {
		s := []string{}
		for _, i := range r.l.Items {
			s = append(s, strings.TrimSuffix(checkLine(i, fr), "."))
		}
		out.Run = &CheckRun{name(r.l), r.at, s}
	}
	return out
}
