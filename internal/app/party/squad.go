package party

import (
	"bytes"
	"compress/flate"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"ogma/internal/adapter/store"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
)

// Squadron: everyone's card (qualifications, scores, latest attempts) on a single
// page. No server or account: a card is a text to paste, or travels by itself with
// friends, if each one has chosen so.

const (
	CardTag = "OGMA-FICHE:"
	cardMax = 4000 // characters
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
	day := now.Add(config.Party.DayAhead).Unix()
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
			x.Done, x.Got, x.Stale = max(0, min(got[i].Done, config.Logbook.Entries)), at(got[i].Got), got[i].Stale
		}
		c.Quals = append(c.Quals, x)
	}
	last := c.Last
	c.Last = []CardTry{}
	for _, x := range last[:min(len(last), config.Party.Attempts)] {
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
	} else if len(s.Members) >= config.Party.Members {
		return errors.New("L'escadrille est complète : soixante pilotes au plus.")
	} else {
		s.Members = append(s.Members, c)
	}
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
