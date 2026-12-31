package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Military authentication, from ACP 125 (public): "AUTHENTICATE", then "I
// AUTHENTICATE" within 30 seconds, new challenge if the answer is wrong, station
// ignored after three failures, challenge possible both ways. The codes are made
// up on this PC and are for the game only.

const (
	authTable  = "table"  // two letters, answer read from the table
	authRamrod = "ramrod" // two digits, answer in two letters of the word
	authWord   = "mot"    // password and reply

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

// authState tracks a player's challenges, station by station.
type authState struct {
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
	for i, w := range alphabet {
		m[strings.ReplaceAll(w, "-", "")] = byte('A' + i)
	}
	return m
}()

func letterName(b byte) string {
	w := alphabet[b-'A']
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

func authText(s string) string {
	return strings.TrimSpace(reNotWord.ReplaceAllString(reNoMark.Replace(strings.ToLower(s)), " "))
}

// letters extracts the spelled letters. want guides the ear: a word close to the
// expected letter is accepted if it is not another letter.
func letters(t, want string) string {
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
			if s, y := soundsOf(x), soundsOf(alphabet[want[k]-'A']); soundGap(s, y) < 0.32 {
				o += want[k : k+1]
			}
		}
	}
	return o
}

// normal cleans up what the player wrote and says what is missing.
func (a Auth) normal() (Auth, error) {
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
	if a.Mode != authRamrod && a.Mode != authWord {
		a.Mode = authTable
	}
	a.Ramrod = keep(a.Ramrod)
	a.Sign, a.Reply = strings.Join(strings.Fields(authText(a.Sign)), " "), strings.Join(strings.Fields(authText(a.Reply)), " ")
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
	case authTable:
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
	case authRamrod:
		if len(a.Ramrod) != 10 {
			return a, fmt.Errorf("le mot RAMROD doit avoir 10 lettres, il en a %d", len(a.Ramrod))
		}
		if b := twice(a.Ramrod); b != 0 {
			return a, fmt.Errorf("mot RAMROD : la lettre %c y est deux fois", b)
		}
	case authWord:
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

// newAuth draws random codes, keeping the player's choices.
func newAuth(a Auth) Auth {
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
	a, _ = a.normal()
	return a
}

// answer reads the answer to a challenge; empty if the codes cannot provide one.
func (a Auth) answer(ch string) string {
	switch a.Mode {
	case authTable:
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
	case authRamrod:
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
	case authTable:
		rows := strings.Split(a.Table, "\n")
		r := pickInt(len(rows))
		ch = string([]byte{byte('A' + r), rows[r][pickInt(len(rows[r]))]})
		return ch, spell(ch)
	case authRamrod:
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
	if a.Mode == authWord {
		return title(ans)
	}
	return spell(ans)
}

// example shows an exchange, for the page.
func (a Auth) example() (ask, reply string) {
	ch, said := a.challenge()
	return "authenticate " + said, "I authenticate " + a.saidAs(a.answer(ch))
}

// match compares the pilot's answer with the expected one.
func (a Auth) match(t, want string) bool {
	if a.Mode == authWord {
		if loc := reAuth.FindStringIndex(t); loc != nil {
			t = t[loc[1]:]
		}
		if strings.Contains(" "+t+" ", " "+want+" ") {
			return true
		}
		w, n := strings.Fields(t), len(strings.Fields(want))
		for i := 0; i+n <= len(w); i++ {
			if soundGap(soundsOf(strings.Join(w[i:i+n], " ")), soundsOf(want)) < 0.25 {
				return true
			}
		}
		return false
	}
	l := letters(t, want)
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
	case authTable:
		if l := letters(t, ""); len(l) == 2 {
			return l
		}
	case authRamrod:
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
	case authWord:
		if strings.Contains(" "+t+" ", " "+a.Sign+" ") {
			return a.Sign
		}
	}
	return ""
}

func authKey(svc string) string {
	if svc == svcAwacs || svc == svcJtac || svc == svcMilitary {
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
	s := &e.auth
	if s.ok == nil {
		s.ok, s.mute = map[string]time.Time{}, map[string]time.Time{}
	}
	now, t := e.Now(), authText(raw)
	if now.Before(s.mute[key]) {
		if intent == "mayday" {
			return false, ""
		}
		return true, "authentification ratée 3 fois, cette station t'ignore encore " + fmt.Sprint(int(s.mute[key].Sub(now).Minutes())+1) + " min"
	}
	if ch := e.Auth.asked(t); ch != "" && !(s.wait != nil && e.Auth.match(t, s.wait.want)) {
		if r := e.Auth.answer(ch); r != "" {
			e.say(p, "", "", "I authenticate %s", e.Auth.saidAs(r))
		} else {
			e.say(p, "", "", "invalid challenge, check your codes")
		}
		return true, ""
	}
	if w := s.wait; w != nil && w.key == key {
		switch {
		case e.Auth.match(t, w.want):
			s.wait, s.ok[key] = nil, now
			if w.resume == nil {
				e.say(p, "", "", "authentication correct")
				return true, ""
			}
			n := p.lastAt
			p.pre = "authentication correct, "
			w.resume()
			if p.pre != "" && p.lastAt.Equal(n) { // the request did not call for a reply
				p.pre = ""
				e.say(p, "", "", "authentication correct")
			}
			p.pre = ""
			return true, ""
		case intent == "mayday":
			return false, ""
		case intent == "sayagain":
			e.say(p, "", "", "I say again, %s", stripAgain(p.last))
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
	e.auth.wait = &challenge{p: p, key: key, want: e.Auth.answer(ch), tries: tries, resume: again}
	e.say(p, "auth", "", "%sauthenticate %s", pre, said)
}

func (e *Engine) authFail(p *Pilot, pre string) {
	w := e.auth.wait
	if w.tries++; w.tries >= authTries {
		e.auth.wait, e.auth.mute[w.key] = nil, e.Now().Add(authMute)
		e.say(p, "", "", "authentication failed, remain clear, out")
		return
	}
	e.authAsk(p, w.key, pre, w.tries, w.resume)
}

// authTick repeats a challenge left unanswered for 30 seconds.
func (e *Engine) authTick() {
	w := e.auth.wait
	switch {
	case w == nil:
	case !e.Auth.On || w.p.Svc != w.key:
		e.auth.wait = nil
	case e.Now().Sub(w.p.lastAt) > authWait:
		e.authFail(w.p, "no reply, ")
	}
}

// ---- Page and kneeboard ---------------------------------------------------------

func (a *App) authView() map[string]any {
	c := a.cfg.Auth
	v := map[string]any{"auth": c, "saved": c.Table != "" || c.Ramrod != "" || c.Sign != ""}
	if n, err := c.normal(); err == nil {
		ask, rep := n.example()
		v["ask"], v["answer"] = ask, rep
		if a.e.French {
			v["ask"], v["answer"] = toFrench(ask, "", nil), toFrench(rep, "", nil)
		}
	} else {
		v["error"] = err.Error()
	}
	return v
}

// setAuth saves the codes; if incomplete, they are kept but turned off.
func (a *App) setAuth(c Auth) error {
	n, err := c.normal()
	on := n.On
	if err != nil {
		n.On = false
	}
	if n != a.cfg.Auth {
		a.e.auth = authState{}
	}
	a.cfg.Auth = n
	a.apply()
	a.save()
	if on {
		return err
	}
	return nil
}

func authBoardPath(profile string) string {
	return filepath.Join(profile, "Kneeboard", "Ogma-codes.png")
}

// board draws the current codes for the kneeboard.
func (c Auth) board() ([]byte, error) {
	const W, H = 768, 1024
	face := func(b []byte, size float64) font.Face {
		f, err := opentype.Parse(b)
		if err != nil {
			return nil
		}
		x, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
		return x
	}
	big, bold, reg := face(gobold.TTF, 32), face(gobold.TTF, 20), face(goregular.TTF, 20)
	if big == nil || bold == nil || reg == nil {
		return nil, errors.New("police illisible")
	}
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{244, 241, 232, 255}), image.Point{}, draw.Src)
	ink, amber, band := color.RGBA{20, 26, 30, 255}, color.RGBA{150, 84, 0, 255}, color.RGBA{228, 223, 208, 255}
	text := func(f font.Face, c color.Color, x, y int, s string) {
		(&font.Drawer{Dst: img, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y)}).DrawString(s)
	}
	text(big, ink, 40, 56, "AUTHENTICATION")
	y := 96
	switch c.Mode {
	case authTable:
		how := "row, then letter: answer the letter just below"
		if c.Rule == "droite" {
			how = "row, then letter: answer the letter to its right"
		}
		text(reg, ink, 40, y, how+" (wraps around)")
		rows := strings.Split(c.Table, "\n")
		dy := min(34, 860/len(rows))
		dx := min(27, 660/len(rows[0]))
		y += 36
		for i, r := range rows {
			if i%2 == 0 {
				draw.Draw(img, image.Rect(34, y-dy+9, W-30, y+9), image.NewUniform(band), image.Point{}, draw.Src)
			}
			text(bold, amber, 42, y, string(rune('A'+i)))
			for j := range len(r) {
				text(bold, ink, 76+j*dx, y, r[j:j+1])
			}
			y += dy
		}
	case authRamrod:
		text(reg, ink, 40, y, "two digits: answer the two letters")
		for i := range len(c.Ramrod) {
			text(big, amber, 60+i*62, y+70, fmt.Sprint((i+1)%10))
			text(big, ink, 58+i*62, y+116, c.Ramrod[i:i+1])
		}
	default:
		text(reg, ink, 40, y, "challenge")
		text(big, amber, 40, y+44, strings.ToUpper(c.Sign))
		text(reg, ink, 40, y+100, "answer")
		text(big, ink, 40, y+144, strings.ToUpper(c.Reply))
	}
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}

func (a *App) writeAuthBoard() error {
	a.mu.Lock()
	c := a.cfg.Auth
	a.mu.Unlock()
	c, err := c.normal()
	if err != nil {
		return err
	}
	b, err := c.board()
	if err != nil {
		return err
	}
	l := slices.DeleteFunc(dcsProfiles(), func(d string) bool { return !hookInstalled(d) })
	if len(l) == 0 {
		return errors.New("installe d'abord la liaison DCS")
	}
	for _, d := range l {
		p := authBoardPath(d)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := replaceFile(p, b); err != nil {
			return err
		}
	}
	return nil
}
