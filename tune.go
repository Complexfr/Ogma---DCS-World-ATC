package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Réglage sur ta voix : les phrases lues dans « Tester ma voix » sont réécoutées
// avec plusieurs réglages. Le meilleur est gardé s'il fait gagner au moins deux
// phrases, sinon rien ne change.

const tuneMin = 15 // phrases lues avant de régler

// Tune est ce que la reconnaissance adapte à une voix.
type Tune struct {
	Model string  `json:"model"` // modèle pour lequel il vaut
	Blank float64 `json:"blank"` // pénalité du silence : plus haute, moins de mots avalés
	Tempo float64 `json:"tempo"` // vitesse d'écoute, moins de 1 : voix ralentie
	Level bool    `json:"level"` // volume ramené au même niveau
}

var plainTune = Tune{Blank: 1, Tempo: 1}

// prepare applique la vitesse et le niveau à un enregistrement.
func (t Tune) prepare(pcm []float32, rate int) []float32 {
	if t.Level {
		s := 0.0
		for _, x := range pcm {
			s += float64(x) * float64(x)
		}
		if r := math.Sqrt(s / float64(max(len(pcm), 1))); r > 0.001 {
			g := float32(clamp(0.08/r, 0.3, 8))
			o := make([]float32, len(pcm))
			for i, x := range pcm {
				o[i] = max(-1, min(1, x*g))
			}
			pcm = o
		}
	}
	if t.Tempo > 0.5 && t.Tempo < 2 && math.Abs(t.Tempo-1) > 0.01 {
		pcm = resample(pcm, int(float64(rate)*t.Tempo), rate)
	}
	return pcm
}

// unwav relit un enregistrement fait par wav.
func unwav(b []byte) ([]float32, int) {
	if len(b) < 46 || string(b[:4]) != "RIFF" || string(b[36:40]) != "data" {
		return nil, 0
	}
	rate := int(binary.LittleEndian.Uint32(b[24:]))
	b = b[44:]
	o := make([]float32, len(b)/2)
	for i := range o {
		o[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32767
	}
	return o, rate
}

type tuneCase struct {
	p    calibPhrase
	pcm  []float32
	rate int
}

// tuneScore : phrases comprises, puis part des mots retrouvés pour départager.
func tuneScore(r *Recognizer, t Tune, l []tuneCase, call string, f *Airfield) (int, float64) {
	n, words := 0, 0.0
	for _, c := range l {
		text := r.transcribe(t.prepare(c.pcm, c.rate), c.rate)
		if c.p.check(text, call, f) {
			n++
		}
		have, want := " "+plainText(text)+" ", strings.Fields(plainText(c.p.shown(f.Name, call)))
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

// tuneSearch essaie les réglages. load ouvre la reconnaissance avec une pénalité.
func tuneSearch(l []tuneCase, call string, f *Airfield, load func(blank float64) (*Recognizer, func(), error), step func(done, all int)) (best Tune, was, now int, err error) {
	blanks := []float64{1, 0, 0.5, 1.5, 2.5}
	type way struct {
		tempo float64
		level bool
	}
	ways := []way{{1, false}, {1, true}, {0.92, false}, {1.08, false}}
	all, done := len(blanks)+len(ways), 0
	try := func(blank float64, ws []way, each func(Tune, int, float64)) error {
		r, free, err := load(blank)
		if err != nil {
			return err
		}
		defer free()
		for _, w := range ws {
			t := Tune{Blank: blank, Tempo: w.tempo, Level: w.level}
			n, x := tuneScore(r, t, l, call, f)
			done++
			step(done, all)
			each(t, n, x)
		}
		return nil
	}
	best, top := plainTune, -1.0
	keep := func(t Tune, n int, x float64) {
		if t == plainTune {
			was = n
		}
		if v := float64(n) + 0.5*x; v > top {
			best, top, now = t, v, n
		}
	}
	for _, b := range blanks { // la pénalité d'abord, puis la vitesse et le niveau
		if err = try(b, ways[:1], keep); err != nil {
			return
		}
	}
	if err = try(best.Blank, ways[1:], keep); err != nil {
		return
	}
	if now < was+2 {
		best = plainTune
	}
	return
}

func (a *App) calibCases() (l []tuneCase) {
	for i, p := range calibPhrases {
		if b, err := os.ReadFile(filepath.Join(a.calibDir(), strconv.Itoa(i+1)+".wav")); err == nil {
			if pcm, rate := unwav(b); len(pcm) > 0 {
				l = append(l, tuneCase{p, pcm, rate})
			}
		}
	}
	return
}

// tuneVoice règle la reconnaissance sur les enregistrements, en arrière-plan.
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
	model, words := a.recName, a.rec.words
	dir, threads, call, f := packs[model].path(a.dir), a.cfg.Threads, a.cfg.Callsign, a.e.F
	a.tuning, a.tuneText = "0 %", ""
	go func() {
		best, was, now, err := tuneSearch(l, call, f, func(blank float64) (*Recognizer, func(), error) {
			r, err := newTuned(dir, threads, float32(blank))
			if err != nil {
				return nil, nil, err
			}
			r.words = words
			return r, func() { sh.destroyRec(r.h) }, nil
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
		case best == plainTune:
			a.cfg.Tune = Tune{}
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
			a.voices(false) // recharge la reconnaissance avec ce réglage
		}
	}()
	return nil
}
