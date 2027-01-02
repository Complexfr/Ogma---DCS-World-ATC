package radio

import (
	"math"

	"ogma/internal/adapter/desktop"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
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
	for range a.Life.Every(config.Radio.ClipsPoll) {
		if a.playAtis() {
			a.Life.Pause(config.Radio.ClipsWait)
		}
	}
}

// atisNow is the ATIS to play now, for the airfield f; text is empty if it is off or if something
// else is heard.
func (a *Recorded) atisNow() (text string, voice int, f *geo.Airfield) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if a.Syn == nil || !a.Alone() || !a.atisOn() || a.AirBusy() {
		return
	}
	_, text = a.E.CurrentAtis()
	f, voice = a.E.F, a.E.Banter.VoiceOf(&model.Pilot{Svc: "atis"})
	if a.AtisSaid != text {
		a.AtisSaid = text
		a.Add("atis", text, "")
		a.Subtitle(f.Name+" ATIS", text, 'a', core.ReadTime(text))
	}
	return
}

// playAtis plays the ATIS once, if it is on and nothing else is heard. It returns true if
// it was played to the end and must start again.
func (a *Recorded) playAtis() bool {
	text, voice, f := a.atisNow()
	if f == nil {
		return false
	}
	syn, c := a.Speaks()
	pcm, rate := syn.Speak(text, voice, float32(c.Speed)*0.95)
	done := true
	desktop.PlayPCM(c.Out, desktop.Radio(pcm, max(rate, 1), c.Volume*0.8, c.Radio), rate, func() bool {
		a.Mu.Lock()
		defer a.Mu.Unlock()
		done = !a.AirBusy() && a.atisOn() && a.E.F == f
		return !done
	})
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if done {
		a.AtisAsk = false // requested with a click: play once only
	}
	return done && a.atisOn()
}
