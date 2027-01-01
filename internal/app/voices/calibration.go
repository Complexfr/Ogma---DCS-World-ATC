package voices

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"ogma/internal/adapter/store"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Calibration adjusts the recognition to the player's voice.
type Calibration struct {
	*core.Base
	Voices *Voices

	calibClears      int    // times the voice test was deleted
	tuning, TuneText string // tuning to the voice: progress, result
	Calib            map[int]calibResult
}

// Tuning to your voice: the phrases read in "Test my voice" are listened to again
// with several settings. The best one is kept if it gains at least two phrases,
// otherwise nothing changes.

type TuneCase struct {
	P    CalibPhrase
	Pcm  []float32
	Rate int
}

// tuneScore: phrases understood, then share of words found as a tie-breaker.
func tuneScore(r *voice.Recognizer, t voice.Tune, l []TuneCase, call string, f *geo.Airfield) (int, float64) {
	n, words := 0, 0.0
	for _, c := range l {
		text := r.Raw(t.Prepare(c.Pcm, c.Rate), c.Rate)
		if c.P.Check(text, call, f) {
			n++
		}
		have, want := " "+nlu.PlainText(text)+" ", strings.Fields(nlu.PlainText(c.P.Shown(f.Name, call)))
		k := 0
		for _, w := range want {
			if strings.Contains(have, " "+w+" ") {
				k++
			}
		}
		words += float64(k) / float64(len(want))
	}
	return n, words / float64(len(l))
}

// TuneSearch tries the settings. load opens recognition with a given penalty.
func TuneSearch(l []TuneCase, call string, f *geo.Airfield, load func(blank float64) (*voice.Recognizer, func(), error), step func(done, all int)) (best voice.Tune, was, now int, err error) {
	blanks := []float64{1, 0, 0.5, 1.5, 2.5}
	type way struct {
		tempo float64
		level bool
	}
	ways := []way{{1, false}, {1, true}, {0.92, false}, {1.08, false}}
	all, done := len(blanks)+len(ways), 0
	try := func(blank float64, ws []way, each func(voice.Tune, int, float64)) error {
		r, free, err := load(blank)
		if err != nil {
			return err
		}
		defer free()
		for _, w := range ws {
			t := voice.Tune{Blank: blank, Tempo: w.tempo, Level: w.level}
			n, x := tuneScore(r, t, l, call, f)
			done++
			step(done, all)
			each(t, n, x)
		}
		return nil
	}
	best, top := voice.PlainTune, -1.0
	keep := func(t voice.Tune, n int, x float64) {
		if t == voice.PlainTune {
			was = n
		}
		if v := float64(n) + 0.5*x; v > top {
			best, top, now = t, v, n
		}
	}
	for _, b := range blanks { // the penalty first, then the speed and the level
		if err = try(b, ways[:1], keep); err != nil {
			return
		}
	}
	if err = try(best.Blank, ways[1:], keep); err != nil {
		return
	}
	if now < was+2 {
		best = voice.PlainTune
	}
	return
}

func (a *Calibration) CalibCases() (l []TuneCase) {
	for i, p := range CalibPhrases {
		if b, err := os.ReadFile(store.PathIn(a.Dir, "calibration", strconv.Itoa(i+1)+".wav")); err == nil {
			if pcm, rate := voice.Unwav(b); len(pcm) > 0 {
				l = append(l, TuneCase{p, pcm, rate})
			}
		}
	}
	return
}

// TuneVoice tunes recognition on the recordings, in the background.
func (a *Calibration) TuneVoice() error {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	l := a.CalibCases()
	switch {
	case a.tuning != "":
		return errors.New("réglage déjà en cours")
	case a.Rec == nil || a.Busy:
		return errors.New("la reconnaissance n'est pas prête")
	case a.FrenchOn():
		return errors.New("ces phrases sont en anglais : passe l'ATC en anglais pour régler")
	case len(l) < config.Voice.TuneFrom:
		return fmt.Errorf("lis au moins %d phrases, %d pour l'instant", config.Voice.TuneFrom, len(l))
	}
	model, words := a.RecName, a.Rec.Expected()
	dir, threads, call, f := voice.Packs[model].Path(a.Dir), a.Cfg.Threads, a.Cfg.Callsign, a.E.F
	a.tuning, a.TuneText = "0 %", ""
	go func() {
		best, was, now, err := TuneSearch(l, call, f, func(blank float64) (*voice.Recognizer, func(), error) {
			r, err := voice.NewTuned(dir, threads, float32(blank))
			if err != nil {
				return nil, nil, err
			}
			r.Expect(strings.Split(words, "/"))
			return r, r.Close, nil
		}, func(done, all int) {
			a.Mu.Lock()
			a.tuning = fmt.Sprintf("%d %%", done*100/all)
			a.Mu.Unlock()
		})
		if a.Life.Over() { // the settings no longer change
			return
		}
		a.Mu.Lock()
		a.tuning = ""
		switch {
		case err != nil:
			a.TuneText = "Réglage interrompu : " + err.Error() + "."
		case best == voice.PlainTune:
			a.Cfg.Tune = voice.Tune{}
			a.TuneText = fmt.Sprintf("Le réglage normal reste le meilleur : %d phrases comprises sur %d.", was, len(l))
		default:
			best.Model = model
			a.Cfg.Tune = best
			a.TuneText = fmt.Sprintf("Réglé sur ta voix : %d phrases comprises sur %d, contre %d avant.", now, len(l), was)
		}
		if err == nil {
			a.Save()
		}
		a.Mu.Unlock()
		if err == nil {
			a.Voices.Voices(false) // reloads recognition with this setting
		}
	}()
	return nil
}
