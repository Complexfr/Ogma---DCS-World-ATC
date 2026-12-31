package radio

import (
	"math"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/app/core"
	"ogma/internal/domain/atc/model"
)

// Recorded plays the ATIS.
type Recorded struct {
	*core.Base

	AtisAsk  bool // ATIS requested with a click
	AtisSaid string
}

// atisOn says whether one of the aircraft's radios is listening to the active airfield's ATIS.
func (a *Recorded) atisOn() bool {
	if a.AtisAsk {
		return true
	}
	l, on := a.Tuned()
	return on && a.onAtis(l)
}

func (a *Recorded) onAtis(l []float64) bool {
	for _, x := range a.E.F.AtisFreqs() {
		for _, t := range l {
			if math.Abs(x-t) < 0.012 {
				return true
			}
		}
	}
	return false
}

// AtisLoop plays the ATIS in a loop. ATC and the pilot come first.
func (a *Recorded) AtisLoop() {
	for range a.Life.Every(500 * time.Millisecond) {
		a.Mu.Lock()
		busy := func() bool { return a.Life.Over() || a.RxSvc != "" || len(a.Speech) > 0 || a.Talking || a.CalibRec > 0 }
		if a.Syn == nil || !a.Alone() || !a.atisOn() || busy() {
			a.Mu.Unlock()
			continue
		}
		_, text := a.E.CurrentAtis()
		syn, c, f := a.Syn, a.Cfg, a.E.F
		voice := a.E.Banter.VoiceOf(&model.Pilot{Svc: "atis"})
		if a.AtisSaid != text {
			a.AtisSaid = text
			a.Add("atis", text, "")
			a.Subtitle(f.Name+" ATIS", text, 'a', core.ReadTime(text))
		}
		a.Mu.Unlock()
		pcm, rate := syn.Speak(text, voice, float32(c.Speed)*0.95)
		done := true
		desktop.PlayPCM(c.Out, desktop.Radio(pcm, max(rate, 1), c.Volume*0.8, c.Radio), rate, func() bool {
			a.Mu.Lock()
			defer a.Mu.Unlock()
			done = !(busy() || !a.atisOn() || a.E.F != f)
			return !done
		})
		a.Mu.Lock()
		if done {
			a.AtisAsk = false // requested with a click: play once only
		}
		on := a.atisOn()
		a.Mu.Unlock()
		if on && done {
			a.Life.Pause(3 * time.Second)
		}
	}
}
