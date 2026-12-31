package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

const (
	sendMax = 40
)

var commonURL = online.UpdateRaw + "/" + online.UpdateRepo + "/main/assets/phrases.json"

// ---- In the application --------------------------------------------------

func (a *App) lessonFile() string { return store.DataPath(a.dir, "learned.json") }
func (a *App) commonFile() string { return store.DataPath(a.dir, "shared-phrases.json") }

func (a *App) saveLessons() {
	b, _ := json.MarshalIndent(nlu.Learned.List(), "", " ")
	if err := store.ReplaceFile(a.lessonFile(), b); err != nil {
		log.Print("learned phrases: ", err)
	}
}

// startLessons reads back what was learned (at startup).
func (a *App) startLessons() {
	if b, err := os.ReadFile(a.lessonFile()); err == nil {
		nlu.Learned.Load(b)
	}
	if b, err := os.ReadFile(a.commonFile()); err == nil {
		_ = nlu.Learned.SetCommon(b)
	}
	a.lessonSet()
}

// lessonSet applies the settings.
func (a *App) lessonSet() {
	nlu.Learned.Mu.Lock()
	nlu.Learned.Own, nlu.Learned.Shared = a.cfg.Learn, a.cfg.Common
	nlu.Learned.Mu.Unlock()
}

func (a *App) taughtBy(p *model.Pilot, svc, norm, in string, w int) {
	if !a.cfg.Learn || a.crew.quiet {
		return
	}
	if nlu.Learned.Teach(svc, norm, in, p.Phase, a.cfg.Lang, w) {
		a.saveLessons()
	}
}

// watchCommon reads the shared list at startup, then every day.
func (a *App) watchCommon() {
	for online.UpdateRepo != "" {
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
	r, err := online.Get(ctx, commonURL)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return errors.New("réponse incomplète")
	}
	if err := nlu.Learned.SetCommon(b); err != nil {
		return err
	}
	return store.ReplaceFile(a.commonFile(), b)
}

type lessonsView struct {
	Mine   []nlu.LessonView `json:"mine"`
	Common int              `json:"common"`
	Body   string           `json:"body"` // exact text offered to GitHub
	URL    string           `json:"url"`
}

// lessonsView prepares the page and the submission (takes the lock).
func (a *App) lessonsView() lessonsView {
	s := locked(a, func() scrubber { return a.newScrubber(nil) })
	v := lessonsView{Mine: []nlu.LessonView{}}
	nlu.Learned.Mu.Lock()
	v.Common = len(nlu.Learned.Common)
	nlu.Learned.Mu.Unlock()
	lines := []string{}
	for _, x := range nlu.Learned.List() {
		in, n := x.Best()
		if in == "" {
			continue
		}
		y := nlu.LessonView{Key: x.Key, Text: x.Text, In: nlu.IntentName(in), Sure: n >= nlu.LessonSure, Sent: x.Sent}
		// A name recognised in the phrase: it stays here.
		if y.Sure && !x.Sent && len(lines) < sendMax && s.clean(x.Text) == x.Text && s.clean(x.Key) == x.Key && !nlu.ReRude.MatchString(x.Text) {
			y.Send = true
			lines = append(lines, fmt.Sprintf("%s => %s ; %s ; x%d ; %s", x.Key, in, x.Text, n, phrase.Or(x.Lang, "en")))
		}
		v.Mine = append(v.Mine, y)
	}
	if len(lines) > 0 {
		v.Body = "Ogma " + online.Version + "\n```\n" + strings.Join(lines, "\n") + "\n```\n"
		v.URL = "https://github.com/" + online.UpdateRepo + "/issues/new?" + url.Values{"title": {"Phrases apprises"}, "body": {v.Body}}.Encode()
	}
	return v
}

func (a *App) forgetLesson(key string) {
	nlu.Learned.Mu.Lock()
	if key == "" {
		nlu.Learned.Mine = map[string]*nlu.Lesson{}
	} else {
		delete(nlu.Learned.Mine, key)
	}
	nlu.Learned.Mu.Unlock()
	a.saveLessons()
}

// lessonsSent records what the GitHub page has just received; again puts it back
// to be sent, when the page was closed without publishing.
func (a *App) lessonsSent(again bool) {
	v := a.lessonsView()
	nlu.Learned.Mu.Lock()
	for _, x := range v.Mine {
		if l := nlu.Learned.Mine[x.Key]; l != nil && (x.Send || again) {
			l.Sent = !again
		}
	}
	nlu.Learned.Mu.Unlock()
	a.saveLessons()
}
