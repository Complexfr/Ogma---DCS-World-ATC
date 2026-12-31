package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Learning: when a phrase is not understood and then said another way, or
// confirmed, Ogma remembers the words heard and the request. A phrase seen once is
// only suggested ("confirm ..."); seen twice, or confirmed by the pilot, it is
// understood directly. A "negative" makes Ogma forget it.
//
// The shared list (assets/phrases.json) is read again online every day. Ogma sends
// nothing: pilots publish their phrases on GitHub themselves.

const (
	lessonSure  = 2   // weight from which the phrase is understood directly
	lessonMax   = 400 // phrases kept
	lessonDelay = 45 * time.Second
	commonMax   = 5000
	sendMax     = 40
)

//go:embed assets/phrases.json
var commonJSON []byte

var commonURL = updateRaw + "/" + updateRepo + "/main/assets/phrases.json"

type lesson struct {
	Key   string         `json:"key"`   // useful words, without digits
	Text  string         `json:"text"`  // last phrase heard, digits masked
	Votes map[string]int `json:"votes"` // request: weight
	Phase string         `json:"phase,omitempty"`
	Lang  string         `json:"lang,omitempty"`
	At    string         `json:"at"`
	Sent  bool           `json:"sent,omitempty"`
}

type commonList struct {
	Version int               `json:"version"`
	Phrases map[string]string `json:"phrases"`
}

type lessons struct {
	mu     sync.Mutex
	mine   map[string]*lesson
	common map[string]string
	ver    int
	own    bool // use the pilot's own phrases
	shared bool // use the shared list
}

var learned = func() *lessons {
	l := &lessons{mine: map[string]*lesson{}, common: map[string]string{}, own: true, shared: true}
	if err := l.setCommon(commonJSON); err != nil {
		log.Print("shared phrases: ", err)
	}
	return l
}()

var (
	// Words that do not carry the request, or are too common to identify it.
	lessonDrop = map[string]bool{}
	reLessonOK = regexp.MustCompile(`^(?:[a-z]+\|)?[\p{Ll}_ ]{3,80}$`)
	reRude     = regexp.MustCompile(`\b(?:fuck\w*|shit\w*|bitch\w*|cunt\w*|nigg\w*|whore\w*|putain|merde\w*|connard\w*|encul\w*|salope\w*)\b`)

	// Emergencies and the transponder keep their fixed rules.
	lessonNever = []string{"mayday", "pan", "minfuel", "nordo", "fault", "divert", "hung", "squawking", "opsdone", "local", "unable", "sayagain", "ack", "ball", "affirm", "negative", "radiocheck", "waveoff", "eject"}
)

func init() {
	for _, w := range strings.Fields("the a an to for is are am on in at of my your our we i me you it its this that and or but well will im ill be with from uh um er hmm mm please sir now again confirm say request report runway tower ground approach control feet miles knots degrees point good day hello bye yes no okay ok roger called call colt thousand hundred heading negative welcome number flight level gonna want would like") {
		lessonDrop[w] = true
	}
}

// lessonKey reduces a phrase to its useful words. Empty: nothing to learn.
func lessonKey(svc, norm string) string {
	var w []string
	for _, x := range strings.Fields(norm) {
		if strings.ContainsAny(x, "0123456789") || lessonDrop[x] || strings.HasPrefix(x, "point_") {
			continue
		}
		w = append(w, x)
	}
	k := strings.Join(w, " ")
	if len(w) == 0 || len(w) > 8 || len([]rune(k)) < 3 {
		return ""
	}
	if sideSvc(svc) {
		k = svc + "|" + k
	}
	if !reLessonOK.MatchString(k) || reRude.MatchString(k) {
		return ""
	}
	return k
}

// lessonFits tells whether this request can be learned for this key.
func lessonFits(key, in string) bool {
	if in == "" || slices.Contains(lessonNever, in) {
		return false
	}
	svc, _, side := strings.Cut(key, "|")
	if !side {
		return requestText[in] != ""
	}
	if !sideSvc(svc) || svc == svcJtac || svc == svcRange {
		return false // weapons: never guess a request
	}
	return slices.ContainsFunc(ordersOf(svc), func(o order) bool { return o.intent == in })
}

func (l *lesson) best() (in string, n int) {
	keys := make([]string, 0, len(l.Votes))
	for k := range l.Votes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	second := 0
	for _, k := range keys {
		if v := l.Votes[k]; v > n {
			in, n, second = k, v, n
		} else if v > second {
			second = v
		}
	}
	if n < 2*second {
		return "", 0 // two meanings for the same words: assume nothing
	}
	return in, n
}

// find looks up a learned phrase; sure tells whether it needs no confirmation.
func (l *lessons) find(svc, norm string) (in string, sure bool) {
	k := lessonKey(svc, norm)
	if k == "" {
		return "", false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if x := l.mine[k]; x != nil && l.own {
		if in, n := x.best(); in != "" && lessonFits(k, in) {
			return in, n >= lessonSure
		}
		return "", false // the pilot's own refusal comes before the shared list
	}
	if l.shared {
		if in := l.common[k]; in != "" {
			return in, true
		}
	}
	return "", false
}

// teach adds an example; a negative weight corrects.
func (l *lessons) teach(svc, norm, in, phase, lang string, w int) bool {
	k := lessonKey(svc, norm)
	if k == "" || !lessonFits(k, in) {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	x := l.mine[k]
	if x == nil {
		x = &lesson{Key: k, Votes: map[string]int{}}
		l.mine[k] = x
	}
	if x.Votes[in] = min(9, x.Votes[in]+w); x.Votes[in] <= 0 {
		delete(x.Votes, in)
	}
	x.Text, x.Phase, x.Lang, x.At = maskText(norm), phase, lang, time.Now().Format("2006-01-02 15:04:05")
	if len(l.mine) > lessonMax {
		old := ""
		for y, z := range l.mine {
			if old == "" || z.At < l.mine[old].At {
				old = y
			}
		}
		delete(l.mine, old)
	}
	return true
}

var reDigitRun = regexp.MustCompile(`[0-9.]+`)

func maskText(s string) string { return clip(reDigitRun.ReplaceAllString(s, "#"), 120) }

func (l *lessons) setCommon(b []byte) error {
	var j commonList
	if json.Unmarshal(b, &j) != nil || j.Version <= 0 || len(j.Phrases) > commonMax {
		return errors.New("liste illisible")
	}
	m := map[string]string{}
	for k, in := range j.Phrases {
		svc, t, side := strings.Cut(k, "|")
		if !side {
			svc, t = "", k
		}
		if lessonKey(svc, t) == k && lessonFits(k, in) {
			m[k] = in
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if j.Version >= l.ver {
		l.common, l.ver = m, j.Version
	}
	return nil
}

func (l *lessons) load(f string) {
	b, err := os.ReadFile(f)
	if err != nil {
		return
	}
	var all []*lesson
	if json.Unmarshal(b, &all) != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.mine = map[string]*lesson{}
	for _, x := range all {
		if x != nil && x.Votes != nil && reLessonOK.MatchString(x.Key) {
			l.mine[x.Key] = x
		}
	}
}

// list returns the learned phrases, most recent first.
func (l *lessons) list() []lesson {
	l.mu.Lock()
	defer l.mu.Unlock()
	all := make([]lesson, 0, len(l.mine))
	for _, x := range l.mine {
		all = append(all, *x)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].At > all[j].At || all[i].At == all[j].At && all[i].Key < all[j].Key
	})
	return all
}

// count changes whenever the page must be read again.
func (l *lessons) count() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	last := ""
	for _, x := range l.mine {
		last = max(last, x.At)
	}
	return fmt.Sprint(len(l.mine), " ", len(l.common), " ", last)
}

// ---- In the conversation -------------------------------------------------

// unclear is a phrase that got no useful answer.
type unclear struct {
	norm string
	at   time.Time
}

func (e *Engine) teach(p *Pilot, norm, in string, w int) {
	if e.Teach != nil && in != "" {
		svc := ""
		if sideSvc(p.Svc) {
			svc = p.Svc
		}
		e.Teach(p, svc, norm, in, w)
	}
}

// notGot keeps a phrase to link to the next one.
func (e *Engine) notGot(p *Pilot, norm string) {
	if p.unclear = append(p.unclear, unclear{norm, e.Now()}); len(p.unclear) > 2 {
		p.unclear = p.unclear[1:]
	}
}

// understood links the missed phrases to the one just understood.
func (e *Engine) understood(p *Pilot, in string) {
	for _, u := range p.unclear {
		if e.Now().Sub(u.at) < lessonDelay {
			e.teach(p, u.norm, in, 1)
		}
	}
	p.unclear = nil
}

// objected removes what a learned phrase has just wrongly triggered.
func (e *Engine) objected(p *Pilot, in string) {
	if u := p.taught; u.in != "" && e.Now().Sub(u.at) < 25*time.Second && (in == "negative" || in == "disregard") {
		e.teach(p, u.norm, u.in, -lessonSure)
	}
	p.taught = taught{}
}

type taught struct {
	norm, in string
	at       time.Time
}

// ---- In the application --------------------------------------------------

func (a *App) lessonFile() string { return dataPath(a.dir, "learned.json") }
func (a *App) commonFile() string { return dataPath(a.dir, "shared-phrases.json") }

func (a *App) saveLessons() {
	b, _ := json.MarshalIndent(learned.list(), "", " ")
	if err := replaceFile(a.lessonFile(), b); err != nil {
		log.Print("learned phrases: ", err)
	}
}

// startLessons reads back what was learned (at startup).
func (a *App) startLessons() {
	learned.load(a.lessonFile())
	if b, err := os.ReadFile(a.commonFile()); err == nil {
		_ = learned.setCommon(b)
	}
	a.lessonSet()
}

// lessonSet applies the settings.
func (a *App) lessonSet() {
	learned.mu.Lock()
	learned.own, learned.shared = a.cfg.Learn, a.cfg.Common
	learned.mu.Unlock()
}

func (a *App) taughtBy(p *Pilot, svc, norm, in string, w int) {
	if !a.cfg.Learn || a.crew.quiet {
		return
	}
	if learned.teach(svc, norm, in, p.Phase, a.cfg.Lang, w) {
		a.saveLessons()
	}
}

// watchCommon reads the shared list at startup, then every day.
func (a *App) watchCommon() {
	for updateRepo != "" {
		a.mu.Lock()
		on := a.cfg.Common
		a.mu.Unlock()
		wait := 24 * time.Hour
		if !on {
			wait = 10 * time.Minute
		} else if err := a.fetchCommon(); err != nil {
			log.Print("shared phrases: ", err)
			wait = time.Hour
		}
		time.Sleep(wait)
	}
}

func (a *App) fetchCommon() error {
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	r, err := getOnline(ctx, commonURL)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return errors.New("réponse incomplète")
	}
	if err := learned.setCommon(b); err != nil {
		return err
	}
	return replaceFile(a.commonFile(), b)
}

type lessonView struct {
	Key  string `json:"key"`
	Text string `json:"text"`
	In   string `json:"in"`
	Sure bool   `json:"sure"`
	Sent bool   `json:"sent"`
	Send bool   `json:"send"` // part of the next submission
}

type lessonsView struct {
	Mine   []lessonView `json:"mine"`
	Common int          `json:"common"`
	Body   string       `json:"body"` // exact text offered to GitHub
	URL    string       `json:"url"`
}

// intentName names a request the way ATC would say it.
func intentName(in string) string { return or(requestText[in], in) }

// lessonsView prepares the page and the submission (takes the lock).
func (a *App) lessonsView() lessonsView {
	s := locked(a, func() scrubber { return a.newScrubber(nil) })
	v := lessonsView{Mine: []lessonView{}}
	learned.mu.Lock()
	v.Common = len(learned.common)
	learned.mu.Unlock()
	lines := []string{}
	for _, x := range learned.list() {
		in, n := x.best()
		if in == "" {
			continue
		}
		y := lessonView{Key: x.Key, Text: x.Text, In: intentName(in), Sure: n >= lessonSure, Sent: x.Sent}
		// A name recognised in the phrase: it stays here.
		if y.Sure && !x.Sent && len(lines) < sendMax && s.clean(x.Text) == x.Text && s.clean(x.Key) == x.Key && !reRude.MatchString(x.Text) {
			y.Send = true
			lines = append(lines, fmt.Sprintf("%s => %s ; %s ; x%d ; %s", x.Key, in, x.Text, n, or(x.Lang, "en")))
		}
		v.Mine = append(v.Mine, y)
	}
	if len(lines) > 0 {
		v.Body = "Ogma " + version + "\n```\n" + strings.Join(lines, "\n") + "\n```\n"
		v.URL = "https://github.com/" + updateRepo + "/issues/new?" + url.Values{"title": {"Phrases apprises"}, "body": {v.Body}}.Encode()
	}
	return v
}

func (a *App) forgetLesson(key string) {
	learned.mu.Lock()
	if key == "" {
		learned.mine = map[string]*lesson{}
	} else {
		delete(learned.mine, key)
	}
	learned.mu.Unlock()
	a.saveLessons()
}

// lessonsSent records what the GitHub page has just received; again puts it back
// to be sent, when the page was closed without publishing.
func (a *App) lessonsSent(again bool) {
	v := a.lessonsView()
	learned.mu.Lock()
	for _, x := range v.Mine {
		if l := learned.mine[x.Key]; l != nil && (x.Send || again) {
			l.Sent = !again
		}
	}
	learned.mu.Unlock()
	a.saveLessons()
}
