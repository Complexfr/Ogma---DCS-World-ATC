package atc

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Military authentication, from ACP 125 (public): "AUTHENTICATE", then "I
// AUTHENTICATE" within 30 seconds, new challenge if the answer is wrong, station
// ignored after three failures, challenge possible both ways. The codes are made
// up on this PC and are for the game only.

const (
	AuthTable  = "table"  // two letters, answer read from the table
	AuthRamrod = "ramrod" // two digits, answer in two letters of the word
	AuthWord   = "mot"    // password and reply

	authWait  = 30 * time.Second
	authGood  = time.Hour
	authMute  = 3 * time.Minute
	authTries = 3
)

// Auth is what the player fills in on the Authentication page.
type Auth struct {
	On     bool   `json:"on"`
	Mode   string `json:"mode"`
	Rule   string `json:"rule"`   // "dessous" (below) or "droite" (right): letter to answer
	Table  string `json:"table"`  // one row per line
	Ramrod string `json:"ramrod"` // ten different letters: 1 2 3 4 5 6 7 8 9 0
	Sign   string `json:"sign"`   // word said by the station
	Reply  string `json:"reply"`  // expected reply
}

// AuthState tracks a player's challenges, station by station.
type AuthState struct {
	ok   map[string]time.Time // identified since
	mute map[string]time.Time // ignored until
	wait *challenge
}

type challenge struct {
	p      *Pilot
	key    string
	want   string // letters, or password
	tries  int
	resume func()
}

var letterWords = func() map[string]byte {
	m := map[string]byte{"alpha": 'A', "alfa": 'A', "juliet": 'J', "juliett": 'J', "juliette": 'J', "whisky": 'W', "whiskey": 'W', "xray": 'X', "charly": 'C', "fox": 'F', "victore": 'V', "novembre": 'N', "octobre": 'O', "uniforme": 'U', "yankees": 'Y', "zoulou": 'Z', "sierre": 'S', "eco": 'E', "ecco": 'E', "quebec": 'Q', "lema": 'L', "mic": 'M'}
	for i, w := range phrase.Alphabet {
		m[strings.ReplaceAll(w, "-", "")] = byte('A' + i)
	}
	return m
}()

func letterName(b byte) string {
	w := phrase.Alphabet[b-'A']
	return strings.ToUpper(w[:1]) + w[1:]
}

func spell(s string) string {
	var l []string
	for i := range len(s) {
		l = append(l, letterName(s[i]))
	}
	return strings.Join(l, " ")
}

var (
	reAuth    = regexp.MustCompile(`\bauthenti\w*`)
	reAuthMe  = regexp.MustCompile(`\b(i|je m|je) authenti\w*|\bauthenti(cation|fication) (is|est)\b`)
	reAuthNo  = regexp.MustCompile(`\b(unable|negative|impossible|negatif|no table|no codes?|pas de table)\b`)
	reNoMark  = strings.NewReplacer("é", "e", "è", "e", "ê", "e", "ï", "i", "à", "a", "ç", "c", "x-ray", "xray", "x ray", "xray", "'", " ", "’", " ")
	reNotWord = regexp.MustCompile(`[^a-z0-9]+`)
)

func AuthText(s string) string {
	return strings.TrimSpace(reNotWord.ReplaceAllString(reNoMark.Replace(strings.ToLower(s)), " "))
}

// Letters extracts the spelled letters. want guides the ear: a word close to the
// expected letter is accepted if it is not another letter.
func Letters(t, want string) string {
	if loc := reAuth.FindStringIndex(t); loc != nil {
		t = t[loc[1]:]
	}
	o := ""
	w := strings.Fields(t)
	for i, x := range w {
		if b, ok := letterWords[x]; ok {
			o += string(b)
			continue
		}
		if len(x) == 1 && x[0] >= 'a' && (len(w) <= 3 || i >= len(w)-2) {
			o += strings.ToUpper(x) // typed on the keyboard
			continue
		}
		if k := len(o); k < len(want) && len(x) > 2 {
			if s, y := nlu.SoundsOf(x), nlu.SoundsOf(phrase.Alphabet[want[k]-'A']); nlu.SoundGap(s, y) < 0.32 {
				o += want[k : k+1]
			}
		}
	}
	return o
}

// Normal cleans up what the player wrote and says what is missing.
func (a Auth) Normal() (Auth, error) {
	keep := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r
			}
			return -1
		}, strings.ToUpper(s))
	}
	if a.Rule != "droite" {
		a.Rule = "dessous"
	}
	if a.Mode != AuthRamrod && a.Mode != AuthWord {
		a.Mode = AuthTable
	}
	a.Ramrod = keep(a.Ramrod)
	a.Sign, a.Reply = strings.Join(strings.Fields(AuthText(a.Sign)), " "), strings.Join(strings.Fields(AuthText(a.Reply)), " ")
	var rows []string
	for _, l := range strings.Split(a.Table, "\n") {
		if l = keep(l); l != "" {
			rows = append(rows, l)
		}
	}
	a.Table = strings.Join(rows, "\n")
	twice := func(s string) byte {
		for i := range len(s) {
			if strings.IndexByte(s[i+1:], s[i]) >= 0 {
				return s[i]
			}
		}
		return 0
	}
	switch a.Mode {
	case AuthTable:
		if len(rows) < 5 || len(rows) > 26 {
			return a, errors.New("la table doit avoir de 5 à 26 rangées")
		}
		for i, r := range rows {
			if len(r) != len(rows[0]) || len(r) < 5 {
				return a, fmt.Errorf("rangée %c : %d lettres au lieu de %d", 'A'+i, len(r), max(5, len(rows[0])))
			}
			if b := twice(r); b != 0 {
				return a, fmt.Errorf("rangée %c : la lettre %c y est deux fois", 'A'+i, b)
			}
		}
	case AuthRamrod:
		if len(a.Ramrod) != 10 {
			return a, fmt.Errorf("le mot RAMROD doit avoir 10 lettres, il en a %d", len(a.Ramrod))
		}
		if b := twice(a.Ramrod); b != 0 {
			return a, fmt.Errorf("mot RAMROD : la lettre %c y est deux fois", b)
		}
	case AuthWord:
		if a.Sign == "" || a.Reply == "" || a.Sign == a.Reply {
			return a, errors.New("remplis le mot de passe et une réponse différente")
		}
	}
	return a, nil
}

func pickInt(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

var ramrods = strings.Fields("BLACKHORSE BACKGROUND DUPLICATES IMPORTANCE WORKPLACES BLACKSMITH PALINDROME CUMBERLAND TRAMPOLINE BANKRUPTCY FLASHPOINT PATHFINDER FORMIDABLE GUNPOWDERS AFTERSHOCK CORNFLAKES BIRTHPLACE DESPICABLY HYPNOTIZED LUMBERJACK COMPATIBLE")

var signs = strings.Fields("thunder flash granite harbor lantern copper saddle winter falcon marble anchor timber desert silver hammer canyon ribbon planet garden castle")

// NewAuth draws random codes, keeping the player's choices.
func NewAuth(a Auth) Auth {
	var rows []string
	for range 25 {
		l := []byte("ABCDEFGHIJKLMNOPQRSTUVWXY")
		for i := len(l) - 1; i > 0; i-- {
			j := pickInt(i + 1)
			l[i], l[j] = l[j], l[i]
		}
		rows = append(rows, string(l))
	}
	a.Table = strings.Join(rows, "\n")
	a.Ramrod = ramrods[pickInt(len(ramrods))]
	i := pickInt(len(signs))
	a.Sign, a.Reply = signs[i], signs[(i+1+pickInt(len(signs)-1))%len(signs)]
	a, _ = a.Normal()
	return a
}

// Answer reads the answer to a challenge; empty if the codes cannot provide one.
func (a Auth) Answer(ch string) string {
	switch a.Mode {
	case AuthTable:
		rows := strings.Split(a.Table, "\n")
		if len(ch) != 2 || int(ch[0]-'A') >= len(rows) {
			return ""
		}
		r := int(ch[0] - 'A')
		c := strings.IndexByte(rows[r], ch[1])
		if c < 0 {
			return ""
		}
		if a.Rule == "droite" {
			return string(rows[r][(c+1)%len(rows[r])])
		}
		return string(rows[(r+1)%len(rows)][c])
	case AuthRamrod:
		o := ""
		for i := range len(ch) {
			if ch[i] < '0' || ch[i] > '9' || len(a.Ramrod) != 10 {
				return ""
			}
			o += string(a.Ramrod[(int(ch[i]-'0')+9)%10])
		}
		return o
	}
	if ch == a.Sign {
		return a.Reply
	}
	return ""
}

// challenge draws a challenge; said is what the station says.
func (a Auth) challenge() (ch, said string) {
	switch a.Mode {
	case AuthTable:
		rows := strings.Split(a.Table, "\n")
		r := pickInt(len(rows))
		ch = string([]byte{byte('A' + r), rows[r][pickInt(len(rows[r]))]})
		return ch, spell(ch)
	case AuthRamrod:
		i := pickInt(10)
		ch = fmt.Sprintf("%d%d", i, (i+1+pickInt(9))%10)
		return ch, ch[:1] + " " + ch[1:]
	}
	return a.Sign, title(a.Sign)
}

func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// saidAs is the spoken form of an answer.
func (a Auth) saidAs(ans string) string {
	if a.Mode == AuthWord {
		return title(ans)
	}
	return spell(ans)
}

// Example shows an exchange, for the page.
func (a Auth) Example() (ask, reply string) {
	ch, said := a.challenge()
	return "authenticate " + said, "I authenticate " + a.saidAs(a.Answer(ch))
}

// Match compares the pilot's answer with the expected one.
func (a Auth) Match(t, want string) bool {
	if a.Mode == AuthWord {
		if loc := reAuth.FindStringIndex(t); loc != nil {
			t = t[loc[1]:]
		}
		if strings.Contains(" "+t+" ", " "+want+" ") {
			return true
		}
		w, n := strings.Fields(t), len(strings.Fields(want))
		for i := 0; i+n <= len(w); i++ {
			if nlu.SoundGap(nlu.SoundsOf(strings.Join(w[i:i+n], " ")), nlu.SoundsOf(want)) < 0.25 {
				return true
			}
		}
		return false
	}
	l := Letters(t, want)
	return l != "" && strings.HasSuffix(l, want)
}

// asked reads a challenge issued by the pilot.
func (a Auth) asked(t string) string {
	loc := reAuth.FindStringIndex(t)
	if loc == nil || reAuthMe.MatchString(t) {
		return ""
	}
	t = t[loc[1]:]
	switch a.Mode {
	case AuthTable:
		if l := Letters(t, ""); len(l) == 2 {
			return l
		}
	case AuthRamrod:
		o := ""
		for _, w := range strings.Fields(t) {
			if d := strings.Index("zero one two three four five six seven eight nine ", w+" "); d >= 0 && len(w) > 2 {
				w = fmt.Sprint(strings.Count("zero one two three four five six seven eight nine "[:d], " "))
			}
			if strings.Trim(w, "0123456789") == "" {
				o += w
			}
		}
		if len(o) == 2 {
			return o
		}
	case AuthWord:
		if strings.Contains(" "+t+" ", " "+a.Sign+" ") {
			return a.Sign
		}
	}
	return ""
}

func authKey(svc string) string {
	if svc == station.Awacs || svc == station.Jtac || svc == station.Military {
		return svc
	}
	return ""
}

// authHear runs before the request: true if the message is fully handled. why
// explains a silence. again resumes the request once the pilot is identified.
func (e *Engine) authHear(p *Pilot, svc, raw, intent string, again func()) (done bool, why string) {
	key := authKey(svc)
	if key == "" || !e.Auth.On {
		return false, ""
	}
	s := &e.AuthState
	if s.ok == nil {
		s.ok, s.mute = map[string]time.Time{}, map[string]time.Time{}
	}
	now, t := e.Now(), AuthText(raw)
	if now.Before(s.mute[key]) {
		if intent == "mayday" {
			return false, ""
		}
		return true, "authentification ratée 3 fois, cette station t'ignore encore " + fmt.Sprint(int(s.mute[key].Sub(now).Minutes())+1) + " min"
	}
	if ch := e.Auth.asked(t); ch != "" && !(s.wait != nil && e.Auth.Match(t, s.wait.want)) {
		if r := e.Auth.Answer(ch); r != "" {
			e.say(p, "", "", "I authenticate %s", e.Auth.saidAs(r))
		} else {
			e.say(p, "", "", "invalid challenge, check your codes")
		}
		return true, ""
	}
	if w := s.wait; w != nil && w.key == key {
		switch {
		case e.Auth.Match(t, w.want):
			s.wait, s.ok[key] = nil, now
			if w.resume == nil {
				e.say(p, "", "", "authentication correct")
				return true, ""
			}
			n := p.LastAt
			p.pre = "authentication correct, "
			w.resume()
			if p.pre != "" && p.LastAt.Equal(n) { // the request did not call for a reply
				p.pre = ""
				e.say(p, "", "", "authentication correct")
			}
			p.pre = ""
			return true, ""
		case intent == "mayday":
			return false, ""
		case intent == "sayagain":
			e.say(p, "", "", "I say again, %s", stripAgain(p.Last))
			return true, ""
		case reAuthNo.MatchString(t):
			s.wait = nil
			e.say(p, "", "", "unable to continue without authentication, remain clear, call when ready to authenticate")
			return true, ""
		}
		e.authFail(p, "negative, ")
		return true, ""
	}
	if at, ok := s.ok[key]; ok && now.Sub(at) < authGood {
		return false, ""
	}
	switch intent {
	case "", "ack", "sayagain", "radiocheck", "leave", "mayday", "pan", "affirm", "negative":
		return false, ""
	}
	e.authAsk(p, key, "", 0, again)
	return true, ""
}

func (e *Engine) authAsk(p *Pilot, key, pre string, tries int, again func()) {
	ch, said := e.Auth.challenge()
	e.AuthState.wait = &challenge{p: p, key: key, want: e.Auth.Answer(ch), tries: tries, resume: again}
	e.say(p, "auth", "", "%sauthenticate %s", pre, said)
}

func (e *Engine) authFail(p *Pilot, pre string) {
	w := e.AuthState.wait
	if w.tries++; w.tries >= authTries {
		e.AuthState.wait, e.AuthState.mute[w.key] = nil, e.Now().Add(authMute)
		e.say(p, "", "", "authentication failed, remain clear, out")
		return
	}
	e.authAsk(p, w.key, pre, w.tries, w.resume)
}

// authTick repeats a challenge left unanswered for 30 seconds.
func (e *Engine) authTick() {
	w := e.AuthState.wait
	switch {
	case w == nil:
	case !e.Auth.On || w.p.Svc != w.key:
		e.AuthState.wait = nil
	case e.Now().Sub(w.p.LastAt) > authWait:
		e.authFail(w.p, "no reply, ")
	}
}
