package voices

import (
	"log"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/srs"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
)

// Keying follows the radio keys, and records the pilot while one is held.
type Keying struct {
	A     *Voices
	last  int // last radio selected by an SRS key, 0: the first
	down  bool
	press time.Time // start of the message

	// Message being recorded.
	sending bool      // false: nobody is listening, nothing is recorded
	tuned   []float64 // frequencies it is sent on
	check   bool      // the frequencies matter
	over    bool      // the pilot speaks over a controller
}

// look reads the keys.
func (k *Keying) look() {
	a := k.A
	var key, joy desktop.PTT
	var m core.Microphone
	var busy bool
	var rec core.Recogniser
	var prof *srs.Profile
	a.Under(func() {
		key, joy, m, rec = a.Cfg.PTT, a.Cfg.JoyPTT, a.Mic, a.Rec
		busy, prof = a.Capture != "" || a.CalibRec > 0 || !a.Alone(), a.SrsProfile()
	})
	if busy || m == nil {
		return
	}
	radio, on := prof.Keyed(srs.Down)
	if radio > 0 {
		k.last = radio
	}
	if on && radio == 0 {
		radio = max(k.last, 1)
	}
	if !on && (a.Pressed(key) || a.Pressed(joy)) {
		radio, on = 0, true
	}
	k.Set(on, radio, m, rec)
}

// finish ends the message being recorded when Ogma closes: it still belongs to the flight.
func (k *Keying) finish() {
	var m core.Microphone
	var rec core.Recogniser
	k.A.Under(func() { m, rec = k.A.Mic, k.A.Rec })
	if m != nil {
		k.Set(false, 0, m, rec)
	}
}

// Set starts or ends a message when the key changes.
func (k *Keying) Set(on bool, radio int, m core.Microphone, rec core.Recogniser) {
	if on == k.down {
		return
	}
	if k.down = on; on {
		k.start(radio, m)
	} else {
		k.end(m, rec)
	}
}

func (k *Keying) start(radio int, m core.Microphone) {
	a := k.A
	a.Under(func() {
		a.TxRadio = radio
		var why string
		k.tuned, k.check, why = a.KeyRadio(radio)
		if k.sending = why == ""; k.sending {
			a.Talking = true
			k.press, k.over = time.Now(), a.RxSvc != "" && a.RxSvc != "bord"
			a.Last = core.Attempt{Press: k.press}
			return
		}
		a.Last = core.Attempt{Press: time.Now(), Why: why}
		a.HeardNote, a.HeardAt = why, time.Now()
		a.Subtitle("", "Non reçu : "+why, 'r', config.Subtitles.Short)
		log.Print("transmission with no recipient: ", why)
	})
	if k.sending {
		m.Start()
	}
}

func (k *Keying) end(m core.Microphone, rec core.Recogniser) {
	a := k.A
	a.Under(func() { a.Talking, a.TxRadio = false, -1 })
	if !k.sending {
		return
	}
	time.Sleep(config.Voice.KeyTail) // end of the last word
	pcm := m.Stop()
	if len(pcm) < desktop.MicRate*7/10 || rec == nil {
		a.Under(func() { a.Last.Short = rec != nil })
		return
	}
	meta := analysis.MeasureVoice(pcm, desktop.MicRate, k.press)
	meta.Over = k.over
	tuned, check := k.tuned, k.check
	hear := func() { a.understand(pcm, rec, tuned, check, meta) }
	if !a.Life.Go(hear) { // Ogma is closing: the last message still belongs to the flight
		hear()
	}
}
