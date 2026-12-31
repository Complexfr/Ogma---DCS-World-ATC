package nlu

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"ogma/assets"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Learning: when a phrase is not understood and then said another way, or
// confirmed, Ogma remembers the words heard and the request. A phrase seen once is
// only suggested ("confirm ..."); seen twice, or confirmed by the pilot, it is
// understood directly. A "negative" makes Ogma forget it.
//
// The shared list (assets/phrases.json) is read again online every day. Ogma sends
// nothing: pilots publish their phrases on GitHub themselves.

const (
	LessonSure  = 2   // weight from which the phrase is understood directly
	lessonMax   = 400 // phrases kept
	LessonDelay = 45 * time.Second
	commonMax   = 5000
)

type Lesson struct {
	Key   string         `json:"key"`   // useful words, without digits
	Text  string         `json:"text"`  // last phrase heard, digits masked
	Votes map[string]int `json:"votes"` // request: weight
	Phase string         `json:"phase,omitempty"`
	Lang  string         `json:"lang,omitempty"`
	At    string         `json:"at"`
	Sent  bool           `json:"sent,omitempty"`
}

type CommonList struct {
	Version int               `json:"version"`
	Phrases map[string]string `json:"phrases"`
}

type Lessons struct {
	Mu     sync.Mutex
	Mine   map[string]*Lesson
	Common map[string]string
	ver    int
	Own    bool // use the pilot's own phrases
	Shared bool // use the shared list
}

var Learned = func() *Lessons {
	l := &Lessons{Mine: map[string]*Lesson{}, Common: map[string]string{}, Own: true, Shared: true}
	if err := l.SetCommon(assets.Phrases); err != nil {
		log.Print("shared phrases: ", err)
	}
	return l
}()

var (
	// Words that do not carry the request, or are too common to identify it.
	lessonDrop = map[string]bool{}
	reLessonOK = regexp.MustCompile(`^(?:[a-z]+\|)?[\p{Ll}_ ]{3,80}$`)
	ReRude     = regexp.MustCompile(`\b(?:fuck\w*|shit\w*|bitch\w*|cunt\w*|nigg\w*|whore\w*|putain|merde\w*|connard\w*|encul\w*|salope\w*)\b`)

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
	if station.IsSide(svc) {
		k = svc + "|" + k
	}
	if !reLessonOK.MatchString(k) || ReRude.MatchString(k) {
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
		return phrase.RequestText[in] != ""
	}
	if !station.IsSide(svc) || svc == station.Jtac || svc == station.Range {
		return false // weapons: never guess a request
	}
	return slices.ContainsFunc(OrdersOf(svc), func(o order) bool { return o.intent == in })
}

func (l *Lesson) Best() (in string, n int) {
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

// Find looks up a learned phrase; sure tells whether it needs no confirmation.
func (l *Lessons) Find(svc, norm string) (in string, sure bool) {
	k := lessonKey(svc, norm)
	if k == "" {
		return "", false
	}
	l.Mu.Lock()
	defer l.Mu.Unlock()
	if x := l.Mine[k]; x != nil && l.Own {
		if in, n := x.Best(); in != "" && lessonFits(k, in) {
			return in, n >= LessonSure
		}
		return "", false // the pilot's own refusal comes before the shared list
	}
	if l.Shared {
		if in := l.Common[k]; in != "" {
			return in, true
		}
	}
	return "", false
}

// Teach adds an example; a negative weight corrects.
func (l *Lessons) Teach(svc, norm, in, phase, lang string, w int) bool {
	k := lessonKey(svc, norm)
	if k == "" || !lessonFits(k, in) {
		return false
	}
	l.Mu.Lock()
	defer l.Mu.Unlock()
	x := l.Mine[k]
	if x == nil {
		x = &Lesson{Key: k, Votes: map[string]int{}}
		l.Mine[k] = x
	}
	if x.Votes[in] = min(9, x.Votes[in]+w); x.Votes[in] <= 0 {
		delete(x.Votes, in)
	}
	x.Text, x.Phase, x.Lang, x.At = maskText(norm), phase, lang, time.Now().Format("2006-01-02 15:04:05")
	if len(l.Mine) > lessonMax {
		old := ""
		for y, z := range l.Mine {
			if old == "" || z.At < l.Mine[old].At {
				old = y
			}
		}
		delete(l.Mine, old)
	}
	return true
}

var reDigitRun = regexp.MustCompile(`[0-9.]+`)

func maskText(s string) string { return phrase.Clip(reDigitRun.ReplaceAllString(s, "#"), 120) }

func (l *Lessons) SetCommon(b []byte) error {
	var j CommonList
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
	l.Mu.Lock()
	defer l.Mu.Unlock()
	if j.Version >= l.ver {
		l.Common, l.ver = m, j.Version
	}
	return nil
}

func (l *Lessons) Load(b []byte) {
	var all []*Lesson
	if json.Unmarshal(b, &all) != nil {
		return
	}
	l.Mu.Lock()
	defer l.Mu.Unlock()
	l.Mine = map[string]*Lesson{}
	for _, x := range all {
		if x != nil && x.Votes != nil && reLessonOK.MatchString(x.Key) {
			l.Mine[x.Key] = x
		}
	}
}

// List returns the learned phrases, most recent first.
func (l *Lessons) List() []Lesson {
	l.Mu.Lock()
	defer l.Mu.Unlock()
	all := make([]Lesson, 0, len(l.Mine))
	for _, x := range l.Mine {
		y := *x
		y.Votes = maps.Clone(x.Votes) // the page is written without the lock
		all = append(all, y)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].At > all[j].At || all[i].At == all[j].At && all[i].Key < all[j].Key
	})
	return all
}

// Count changes whenever the page must be read again.
func (l *Lessons) Count() string {
	l.Mu.Lock()
	defer l.Mu.Unlock()
	last := ""
	for _, x := range l.Mine {
		last = max(last, x.At)
	}
	return fmt.Sprint(len(l.Mine), " ", len(l.Common), " ", last)
}

// ---- In the conversation -------------------------------------------------

// Unclear is a phrase that got no useful answer.
type Unclear struct {
	Norm string
	At   time.Time
}

type Taught struct {
	Norm, In string
	At       time.Time
}

type LessonView struct {
	Key  string `json:"key"`
	Text string `json:"text"`
	In   string `json:"in"`
	Sure bool   `json:"sure"`
	Sent bool   `json:"sent"`
	Send bool   `json:"send"` // part of the next submission
}

// IntentName names a request the way ATC would say it.
func IntentName(in string) string { return phrase.Or(phrase.RequestText[in], in) }
