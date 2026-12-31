package app

import (
	"math"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/domain/atc/model"
)

// atisOn says whether one of the aircraft's radios is listening to the active airfield's ATIS.
func (a *App) atisOn() bool {
	if a.atisAsk {
		return true
	}
	l, on := a.tuned()
	return on && a.onAtis(l)
}

func (a *App) onAtis(l []float64) bool {
	for _, x := range a.e.F.AtisFreqs() {
		for _, t := range l {
			if math.Abs(x-t) < 0.012 {
				return true
			}
		}
	}
	return false
}

// atisLoop plays the ATIS in a loop. ATC and the pilot come first.
func (a *App) atisLoop() {
	for range time.Tick(500 * time.Millisecond) {
		a.mu.Lock()
		busy := func() bool { return a.rxSvc != "" || len(a.speech) > 0 || a.talking || a.calibRec > 0 }
		if a.syn == nil || !a.alone() || !a.atisOn() || busy() {
			a.mu.Unlock()
			continue
		}
		_, text := a.e.CurrentAtis()
		syn, c, f := a.syn, a.cfg, a.e.F
		voice := a.e.Banter.VoiceOf(&model.Pilot{Svc: "atis"})
		if a.atisSaid != text {
			a.atisSaid = text
			a.add("atis", text, "")
			a.subtitle(f.Name+" ATIS", text, 'a', readTime(text))
		}
		a.mu.Unlock()
		pcm, rate := syn.Speak(text, voice, float32(c.Speed)*0.95)
		done := true
		desktop.PlayPCM(c.Out, desktop.Radio(pcm, max(rate, 1), c.Volume*0.8, c.Radio), rate, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			done = !(busy() || !a.atisOn() || a.e.F != f)
			return !done
		})
		a.mu.Lock()
		if done {
			a.atisAsk = false // requested with a click: play once only
		}
		on := a.atisOn()
		a.mu.Unlock()
		if on && done {
			time.Sleep(3 * time.Second)
		}
	}
}
