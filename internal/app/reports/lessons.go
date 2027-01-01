package reports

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

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/app/radio"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// Lessons keeps the phrases learned from the player.
type Lessons struct {
	*core.Base
	Crew    *radio.Crew
	Reports *Reports
}

var commonURL = online.UpdateRaw + "/" + online.UpdateRepo + "/main/assets/phrases.json"

// ---- In the application --------------------------------------------------

func (a *Lessons) lessonFile() string { return store.DataPath(a.Dir, "learned.json") }

func (a *Lessons) commonFile() string { return store.DataPath(a.Dir, "shared-phrases.json") }

func (a *Lessons) saveLessons() {
	b, _ := json.MarshalIndent(nlu.Learned.List(), "", " ")
	if err := store.ReplaceFile(a.lessonFile(), b); err != nil {
		log.Print("learned phrases: ", err)
	}
}

// StartLessons reads back what was learned (at startup).
func (a *Lessons) StartLessons() {
	if b, err := os.ReadFile(a.lessonFile()); err == nil {
		nlu.Learned.Load(b)
	}
	if b, err := os.ReadFile(a.commonFile()); err == nil {
		_ = nlu.Learned.SetCommon(b)
	}
	a.LessonSet()
}

// LessonSet applies the settings.
func (a *Lessons) LessonSet() {
	nlu.Learned.Mu.Lock()
	nlu.Learned.Own, nlu.Learned.Shared = a.Cfg.Learn, a.Cfg.Common
	nlu.Learned.Mu.Unlock()
}

func (a *Lessons) TaughtBy(p *model.Pilot, svc, norm, in string, w int) {
	if !a.Cfg.Learn || a.Crew.Duty.Quiet {
		return
	}
	if nlu.Learned.Teach(svc, norm, in, p.Phase, a.Cfg.Lang, w) {
		a.saveLessons()
	}
}

// WatchCommon reads the shared list at startup, then every day.
func (a *Lessons) WatchCommon() {
	for online.UpdateRepo != "" {
		a.Mu.Lock()
		on := a.Cfg.Common
		a.Mu.Unlock()
		wait := config.Reports.CommonEvery
		if !on {
			wait = config.Reports.CommonOff
		} else if err := a.fetchCommon(); err != nil {
			log.Print("shared phrases: ", err)
			wait = config.Reports.CommonRetry
		}
		if !a.Life.Pause(wait) {
			return
		}
	}
}

func (a *Lessons) fetchCommon() error {
	ctx, stop := context.WithTimeout(context.Background(), config.Online.Request)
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

// LessonsView prepares the page and the submission (takes the lock).
func (a *Lessons) LessonsView() lessonsView {
	s := core.Locked(a.State, func() scrubber { return a.Reports.newScrubber(nil) })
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
		y := nlu.LessonView{Key: x.Key, Text: x.Text, In: nlu.IntentName(in), Sure: n >= config.Hearing.LessonSure, Sent: x.Sent}
		// A name recognised in the phrase: it stays here.
		if y.Sure && !x.Sent && len(lines) < config.Reports.Phrases && s.clean(x.Text) == x.Text && s.clean(x.Key) == x.Key && !nlu.ReRude.MatchString(x.Text) {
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

func (a *Lessons) ForgetLesson(key string) {
	nlu.Learned.Mu.Lock()
	if key == "" {
		nlu.Learned.Mine = map[string]*nlu.Lesson{}
	} else {
		delete(nlu.Learned.Mine, key)
	}
	nlu.Learned.Mu.Unlock()
	a.saveLessons()
}

// LessonsSent records what the GitHub page has just received; again puts it back
// to be sent, when the page was closed without publishing.
func (a *Lessons) LessonsSent(again bool) {
	v := a.LessonsView()
	nlu.Learned.Mu.Lock()
	for _, x := range v.Mine {
		if l := nlu.Learned.Mine[x.Key]; l != nil && (x.Send || again) {
			l.Sent = !again
		}
	}
	nlu.Learned.Mu.Unlock()
	a.saveLessons()
}
