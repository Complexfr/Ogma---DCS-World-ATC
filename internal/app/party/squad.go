package party

import (
	"bytes"
	"compress/flate"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/domain/analysis"
)

// Squads keeps the squadron and its cards.
type Squads struct {
	*core.Base
	Logbooks *logs.Logbooks

	Mine  *Squad
	cards cardCast
}

// Squadron: everyone's card (qualifications, scores, latest attempts) on a single
// page. No server or account: a card is a text to paste, or travels by itself with
// friends, if each one has chosen so.

const (
	CardTag  = "OGMA-FICHE:"
	cardMax  = 4000 // characters
	squadMax = 60
	cardLast = 6 // latest attempts shown
)

type CardQual struct {
	Kind  string `json:"k"`
	Done  int    `json:"d"`
	Got   int64  `json:"g,omitempty"`
	Stale bool   `json:"s,omitempty"`
}

type CardTry struct {
	At    int64   `json:"a"`
	Kind  string  `json:"k"`
	Field string  `json:"f"`
	Plane string  `json:"p"`
	Score float64 `json:"s"`
}

type Squad struct {
	path    string
	ID      string      `json:"id"`
	Name    string      `json:"name"`  // squadron name
	Me      string      `json:"me"`    // name shown to others
	Share   bool        `json:"share"` // exchange cards with friends
	Members []squadCard `json:"members"`
}

func LoadSquad(dir string) *Squad {
	s := &Squad{path: store.DataPath(dir, "squadron.json")}
	if b, err := os.ReadFile(s.path); err == nil && json.Unmarshal(b, s) != nil {
		s.ID, s.Members = "", nil
	}
	if s.ID == "" {
		b := make([]byte, 8)
		rand.Read(b)
		s.ID = hex.EncodeToString(b)
	}
	return s
}

func (s *Squad) save() {
	b, _ := json.Marshal(s)
	if err := store.ReplaceFile(s.path, b); err != nil {
		log.Print("squadron: ", err)
	}
}

// cardText keeps a short text, without control characters.
func cardText(t string, n int) string {
	t = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, t)), " ")
	if r := []rune(t); len(r) > n {
		t = string(r[:n])
	}
	return t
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
	for i := len(a.Logbooks.Lb.L) - 1; i >= 0 && len(c.Last) < cardLast; i-- {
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

// ReadCard reads a received card. Its contents are not trusted: everything is bounded.
func ReadCard(t string, now time.Time) (c squadCard, err error) {
	bad := errors.New("Ce texte n'est pas une fiche d'Ogma.")
	i := strings.Index(t, CardTag)
	if i < 0 {
		return c, bad
	}
	t = t[i+len(CardTag):]
	if j := strings.IndexFunc(t, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}); j >= 0 {
		t = t[:j]
	}
	if len(t) > cardMax {
		return c, bad
	}
	z, err := base64.RawURLEncoding.DecodeString(t)
	if err != nil {
		return c, bad
	}
	b, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(z)), 1<<16))
	if err != nil || json.Unmarshal(b, &c) != nil {
		return c, bad
	}
	c.Name = cardText(c.Name, 30)
	if id, err := hex.DecodeString(c.ID); err != nil || len(id) != 8 || c.Name == "" {
		return c, bad
	}
	day := now.Add(24 * time.Hour).Unix()
	mark := func(x float64) float64 {
		if x >= 0 && x <= 10 {
			return x
		}
		return 0
	}
	at := func(x int64) int64 { return max(0, min(x, day)) }
	c.At, c.Radio, c.Before, c.Flights = at(c.At), mark(c.Radio), mark(c.Before), max(0, min(c.Flights, 100000))
	got := c.Quals
	c.Quals = []CardQual{}
	for _, q := range analysis.Qualifs {
		x := CardQual{Kind: q.Kind}
		if i := slices.IndexFunc(got, func(y CardQual) bool { return y.Kind == q.Kind }); i >= 0 {
			x.Done, x.Got, x.Stale = max(0, min(got[i].Done, analysis.LbMax)), at(got[i].Got), got[i].Stale
		}
		c.Quals = append(c.Quals, x)
	}
	last := c.Last
	c.Last = []CardTry{}
	for _, x := range last[:min(len(last), cardLast)] {
		if slices.ContainsFunc(analysis.Qualifs, func(q analysis.Qualif) bool { return q.Kind == x.Kind }) {
			c.Last = append(c.Last, CardTry{at(x.At), x.Kind, cardText(x.Field, 40), cardText(x.Plane, 40), mark(x.Score)})
		}
	}
	return c, nil
}

// put stores a card, if it is newer than the one already there.
func (s *Squad) put(c squadCard) error {
	if c.ID == s.ID {
		return errors.New("C'est ta propre fiche. Envoie-la aux autres.")
	}
	if i := slices.IndexFunc(s.Members, func(x squadCard) bool { return x.ID == c.ID }); i >= 0 {
		if s.Members[i].At > c.At {
			return errors.New("Tu as déjà une fiche plus récente de ce pilote.")
		}
		s.Members[i] = c
	} else if len(s.Members) >= squadMax {
		return errors.New("L'escadrille est complète : soixante pilotes au plus.")
	} else {
		s.Members = append(s.Members, c)
	}
	s.save()
	return nil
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

// cardCast is the card given to friends, rebuilt every five minutes.
type cardCast struct {
	at   time.Time
	text string
	seen map[string]string // last card received from each friend

	marks marks
}

// marks avoids rereading all the flights on every display.
type marks struct {
	key         string
	n           int
	now, before float64
}

func (a *Squads) SquadCast(now time.Time) string {
	if a.Mine == nil || !a.Mine.Share || a.Logbooks.Lb == nil {
		return ""
	}
	if c := &a.cards; now.Sub(c.at) > 5*time.Minute {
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
