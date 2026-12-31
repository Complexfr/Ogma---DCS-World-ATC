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
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Apprentissage : quand une phrase n'est pas comprise puis redite autrement, ou
// confirmée, Ogma retient les mots entendus et la demande. Une phrase vue une
// fois est seulement proposée (« confirm … ») ; vue deux fois, ou confirmée par
// le pilote, elle est comprise directement. Un « negative » la fait oublier.
//
// La liste commune (assets/phrases.json) est relue en ligne chaque jour. Rien
// n'est envoyé par Ogma : le pilote publie lui-même ses phrases sur GitHub.

const (
	lessonSure  = 2   // poids à partir duquel la phrase est comprise directement
	lessonMax   = 400 // phrases gardées
	lessonDelay = 45 * time.Second
	commonMax   = 5000
	sendMax     = 40
)

//go:embed assets/phrases.json
var commonJSON []byte

var commonURL = updateRaw + "/" + updateRepo + "/main/assets/phrases.json"

type lesson struct {
	Key   string         `json:"key"`   // mots utiles, sans chiffres
	Text  string         `json:"text"`  // dernière phrase entendue, chiffres masqués
	Votes map[string]int `json:"votes"` // demande : poids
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
	own    bool // utiliser ses phrases
	shared bool // utiliser la liste commune
}

var learned = func() *lessons {
	l := &lessons{mine: map[string]*lesson{}, common: map[string]string{}, own: true, shared: true}
	if err := l.setCommon(commonJSON); err != nil {
		log.Print("phrases communes : ", err)
	}
	return l
}()

var (
	// Mots qui ne portent pas la demande, ou trop courants pour la reconnaître.
	lessonDrop = map[string]bool{}
	reLessonOK = regexp.MustCompile(`^(?:[a-z]+\|)?[\p{Ll}_ ]{3,80}$`)
	reRude     = regexp.MustCompile(`\b(?:fuck\w*|shit\w*|bitch\w*|cunt\w*|nigg\w*|whore\w*|putain|merde\w*|connard\w*|encul\w*|salope\w*)\b`)

	// L'urgence et le transpondeur gardent leurs règles fixes.
	lessonNever = []string{"mayday", "pan", "minfuel", "nordo", "fault", "divert", "hung", "squawking", "opsdone", "local", "unable", "sayagain", "ack", "ball", "affirm", "negative", "radiocheck", "waveoff", "eject"}
)

func init() {
	for _, w := range strings.Fields("the a an to for is are am on in at of my your our we i me you it its this that and or but well will im ill be with from uh um er hmm mm please sir now again confirm say request report runway tower ground approach control feet miles knots degrees point good day hello bye yes no okay ok roger called call colt thousand hundred heading negative welcome number flight level gonna want would like") {
		lessonDrop[w] = true
	}
}

// lessonKey réduit une phrase à ses mots utiles. Vide : rien à apprendre.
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

// lessonFits dit si cette demande peut être apprise pour cette clé.
func lessonFits(key, in string) bool {
	if in == "" || slices.Contains(lessonNever, in) {
		return false
	}
	svc, _, side := strings.Cut(key, "|")
	if !side {
		return requestText[in] != ""
	}
	if !sideSvc(svc) || svc == svcJtac || svc == svcRange {
		return false // tir : jamais de demande devinée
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
		return "", 0 // deux sens pour les mêmes mots : ne rien supposer
	}
	return in, n
}

// find cherche une phrase apprise ; sure dit si elle se passe de confirmation.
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
		return "", false // son propre refus passe avant la liste commune
	}
	if l.shared {
		if in := l.common[k]; in != "" {
			return in, true
		}
	}
	return "", false
}

// teach ajoute un exemple ; un poids négatif corrige.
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

// list donne les phrases apprises, la plus récente d'abord.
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

// count change dès que la page doit être relue.
func (l *lessons) count() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	last := ""
	for _, x := range l.mine {
		last = max(last, x.At)
	}
	return fmt.Sprint(len(l.mine), " ", len(l.common), " ", last)
}

// ---- Dans la conversation ------------------------------------------------

// unclear est une phrase restée sans réponse utile.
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

// notGot garde une phrase à relier à la suivante.
func (e *Engine) notGot(p *Pilot, norm string) {
	if p.unclear = append(p.unclear, unclear{norm, e.Now()}); len(p.unclear) > 2 {
		p.unclear = p.unclear[1:]
	}
}

// understood relie les phrases manquées à celle qui vient d'être comprise.
func (e *Engine) understood(p *Pilot, in string) {
	for _, u := range p.unclear {
		if e.Now().Sub(u.at) < lessonDelay {
			e.teach(p, u.norm, in, 1)
		}
	}
	p.unclear = nil
}

// objected retire ce qu'une phrase apprise vient de faire dire à tort.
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

// ---- Dans l'application --------------------------------------------------

func (a *App) lessonFile() string { return filepath.Join(a.dir, "apprentissage.json") }
func (a *App) commonFile() string { return filepath.Join(a.dir, "phrases-communes.json") }

func (a *App) saveLessons() {
	b, _ := json.MarshalIndent(learned.list(), "", " ")
	if err := replaceFile(a.lessonFile(), b); err != nil {
		log.Print("phrases apprises : ", err)
	}
}

// startLessons relit ce qui a été appris (au lancement).
func (a *App) startLessons() {
	learned.load(a.lessonFile())
	if b, err := os.ReadFile(a.commonFile()); err == nil {
		_ = learned.setCommon(b)
	}
	a.lessonSet()
}

// lessonSet applique les réglages.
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

// watchCommon relit la liste commune au lancement, puis chaque jour.
func (a *App) watchCommon() {
	for updateRepo != "" {
		a.mu.Lock()
		on := a.cfg.Common
		a.mu.Unlock()
		wait := 24 * time.Hour
		if !on {
			wait = 10 * time.Minute
		} else if err := a.fetchCommon(); err != nil {
			log.Print("phrases communes : ", err)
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
	Send bool   `json:"send"` // fait partie du prochain envoi
}

type lessonsView struct {
	Mine   []lessonView `json:"mine"`
	Common int          `json:"common"`
	Body   string       `json:"body"` // texte exact proposé à GitHub
	URL    string       `json:"url"`
}

// intentName nomme une demande comme l'ATC la dirait.
func intentName(in string) string { return or(requestText[in], in) }

// lessonsView prépare la page et l'envoi (verrou pris ici).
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
		// Un nom reconnu dans la phrase : elle reste ici.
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

// lessonsSent retient ce que la page GitHub vient de recevoir ; again le remet
// à envoyer, quand la page a été fermée sans publier.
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
