package party

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
)

// Squads keeps the squadron and its cards.
type Squads struct {
	*core.Base
	Logbooks *logs.Logbooks

	Mine  *Squad
	cards cardCast
}

// MyCard builds the pilot's card (lock held).
func (a *Squads) MyCard(now time.Time) squadCard {
	c := squadCard{ID: a.Mine.ID, Name: a.Mine.Me, At: now.Unix(), Quals: []CardQual{}, Last: []CardTry{}}
	if c.Name == "" {
		c.Name = a.Cfg.Callsign
	}
	for _, q := range analysis.Qualifs {
		s := a.Logbooks.Lb.State(q, now)
		x := CardQual{Kind: q.Kind, Done: s.Done, Stale: s.Stale}
		if s.Got != nil {
			x.Got = s.Got.Unix()
		}
		c.Quals = append(c.Quals, x)
	}
	for i := len(a.Logbooks.Lb.L) - 1; i >= 0 && len(c.Last) < config.Party.Attempts; i-- {
		x := a.Logbooks.Lb.L[i]
		c.Last = append(c.Last, CardTry{x.At.Unix(), x.Kind, x.Field, x.Plane, x.Score})
	}
	c.Flights, c.Radio, c.Before = a.radioMarks()
	return c
}

// radioMarks counts the flights in DCS and averages their radio score.
func (a *Squads) radioMarks() (n int, now, before float64) {
	l := store.FlightFiles(a.Dir, ".json")
	slices.Reverse(l)
	key := ""
	if len(l) > 0 {
		if st, err := os.Stat(l[0]); err == nil {
			key = fmt.Sprint(len(l), l[0], st.ModTime().UnixNano())
		}
	}
	if m := &a.cards.marks; m.key == key {
		return m.n, m.now, m.before
	}
	defer func() { a.cards.marks = marks{key, n, now, before} }()
	var sum [2]float64
	var k [2]int
	for _, p := range l {
		var f struct {
			Sim   bool    `json:"sim"`
			Said  int     `json:"said"`
			Score float64 `json:"score"`
		}
		if b, err := os.ReadFile(p); err != nil || json.Unmarshal(b, &f) != nil || f.Sim || f.Said == 0 {
			continue
		}
		if i := n / 10; i < 2 {
			sum[i] += f.Score
			k[i]++
		}
		n++
	}
	mean := func(i int) float64 { return math.Round(sum[i]/float64(max(1, k[i]))*10) / 10 }
	return n, mean(0), mean(1)
}

func (a *Squads) SquadView(now time.Time) any {
	s := a.Mine
	me := a.MyCard(now)
	l := slices.Clone(s.Members)
	slices.SortFunc(l, func(x, y squadCard) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	if l == nil {
		l = []squadCard{}
	}
	var q []map[string]any
	for _, x := range analysis.Qualifs {
		q = append(q, map[string]any{"k": x.Kind, "title": x.Title, "n": x.N, "need": x.Need})
	}
	return map[string]any{"name": s.Name, "me": me, "members": l, "quals": q, "code": me.Code(), "share": a.Mine.Share}
}

// SquadDo runs an action from the page.
func (a *Squads) SquadDo(do, arg string, now time.Time) error {
	s := a.Mine
	switch do {
	case "name":
		s.Name = cardText(arg, 40)
	case "me":
		s.Me = cardText(arg, 30)
	case "add":
		c, err := ReadCard(arg, now)
		if err != nil {
			return err
		}
		return s.put(c)
	case "remove":
		s.Members = slices.DeleteFunc(s.Members, func(c squadCard) bool { return c.ID == arg })
	case "share":
		s.Share = arg == "1"
	default:
		return errors.New("Action inconnue.")
	}
	a.cards.at = time.Time{}
	s.save()
	return nil
}

func (a *Squads) SquadCast(now time.Time) string {
	if a.Mine == nil || !a.Mine.Share || a.Logbooks.Lb == nil {
		return ""
	}
	if c := &a.cards; now.Sub(c.at) > config.Party.CardsEvery {
		c.at, c.text = now, a.MyCard(now).Code()
	}
	return a.cards.text
}

// SquadHear stores a friend's card, if we share ours too.
func (a *Squads) SquadHear(from, code string, now time.Time) {
	if code == "" || a.Mine == nil || !a.Mine.Share || a.cards.seen[from] == code {
		return
	}
	if a.cards.seen == nil {
		a.cards.seen = map[string]string{}
	}
	a.cards.seen[from] = code
	if c, err := ReadCard(code, now); err == nil {
		a.Mine.put(c)
	}
}
