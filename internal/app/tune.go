package app

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"ogma/internal/adapter/store"
	"ogma/internal/adapter/voice"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Tuning to your voice: the phrases read in "Test my voice" are listened to again
// with several settings. The best one is kept if it gains at least two phrases,
// otherwise nothing changes.

const tuneMin = 15 // phrases read before tuning

type tuneCase struct {
	p    calibPhrase
	pcm  []float32
	rate int
}

// tuneScore: phrases understood, then share of words found as a tie-breaker.
func tuneScore(r *voice.Recognizer, t voice.Tune, l []tuneCase, call string, f *geo.Airfield) (int, float64) {
	n, words := 0, 0.0
	for _, c := range l {
		text := r.Raw(t.Prepare(c.pcm, c.rate), c.rate)
		if c.p.check(text, call, f) {
			n++
		}
		have, want := " "+nlu.PlainText(text)+" ", strings.Fields(nlu.PlainText(c.p.shown(f.Name, call)))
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

// tuneSearch tries the settings. load opens recognition with a given penalty.
func tuneSearch(l []tuneCase, call string, f *geo.Airfield, load func(blank float64) (*voice.Recognizer, func(), error), step func(done, all int)) (best voice.Tune, was, now int, err error) {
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

func (a *App) calibCases() (l []tuneCase) {
	for i, p := range calibPhrases {
		if b, err := os.ReadFile(store.PathIn(a.dir, "calibration", strconv.Itoa(i+1)+".wav")); err == nil {
			if pcm, rate := voice.Unwav(b); len(pcm) > 0 {
				l = append(l, tuneCase{p, pcm, rate})
			}
		}
	}
	return
}

// tuneVoice tunes recognition on the recordings, in the background.
func (a *App) tuneVoice() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.calibCases()
	switch {
	case a.tuning != "":
		return errors.New("réglage déjà en cours")
	case a.rec == nil || a.busy:
		return errors.New("la reconnaissance n'est pas prête")
	case a.frenchOn():
		return errors.New("ces phrases sont en anglais : passe l'ATC en anglais pour régler")
	case len(l) < tuneMin:
		return fmt.Errorf("lis au moins %d phrases, %d pour l'instant", tuneMin, len(l))
	}
	model, words := a.recName, a.rec.Expected()
	dir, threads, call, f := voice.Packs[model].Path(a.dir), a.cfg.Threads, a.cfg.Callsign, a.e.F
	a.tuning, a.tuneText = "0 %", ""
	go func() {
		best, was, now, err := tuneSearch(l, call, f, func(blank float64) (*voice.Recognizer, func(), error) {
			r, err := voice.NewTuned(dir, threads, float32(blank))
			if err != nil {
				return nil, nil, err
			}
			r.Expect(strings.Split(words, "/"))
			return r, r.Close, nil
		}, func(done, all int) {
			a.mu.Lock()
			a.tuning = fmt.Sprintf("%d %%", done*100/all)
			a.mu.Unlock()
		})
		a.mu.Lock()
		a.tuning = ""
		switch {
		case err != nil:
			a.tuneText = "Réglage interrompu : " + err.Error() + "."
		case best == voice.PlainTune:
			a.cfg.Tune = voice.Tune{}
			a.tuneText = fmt.Sprintf("Le réglage normal reste le meilleur : %d phrases comprises sur %d.", was, len(l))
		default:
			best.Model = model
			a.cfg.Tune = best
			a.tuneText = fmt.Sprintf("Réglé sur ta voix : %d phrases comprises sur %d, contre %d avant.", now, len(l), was)
		}
		if err == nil {
			a.save()
		}
		a.mu.Unlock()
		if err == nil {
			a.voices(false) // reloads recognition with this setting
		}
	}()
	return nil
}
