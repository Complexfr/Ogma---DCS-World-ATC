package voices

import (
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
)

// Keying follows the radio keys, and records the pilot while one is held.
type Keying struct {
	A     *Voices
	down  bool
	press time.Time // start of the message

	// Message being recorded.
	lent    bool // the key is for the other program, until it goes up
	sending bool // false: nobody is listening, nothing is recorded
	rec     *recording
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
	a.Under(func() {
		key, joy, m, rec = a.Cfg.PTT, a.Cfg.JoyPTT, a.Mic, a.Rec
		busy = a.Capture != "" || a.CalibRec > 0 || !a.Alone()
	})
	radio, on := a.readKeys() // followed even for another program, which does not know the radio
	if busy || m == nil {
		return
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

// start records, unless another program listens: both never do for the same key. A key held when that program
// stops is not recorded either, its message has already begun.
func (k *Keying) start(radio int, m core.Microphone) {
	a := k.A
	k.sending = false
	a.Under(func() {
		if k.lent = a.lent(); k.lent {
			return
		}
		a.TxRadio = radio
		var why string
		k.tuned, k.check, why = a.KeyRadio(radio)
		if k.sending = why == ""; k.sending {
			a.Talking = true
			k.press, k.over = time.Now(), a.RxSvc != "" && a.RxSvc != "bord"
			a.Last, k.rec = core.Attempt{Press: k.press}, a.opens(k.press)
			return
		}
		a.Last = core.Attempt{Press: time.Now(), Why: why}
		a.noRecipient(why)
	})
	if k.sending {
		m.Start()
	}
}

func (k *Keying) end(m core.Microphone, rec core.Recogniser) {
	a := k.A
	if k.lent {
		return
	}
	a.Under(func() {
		a.Talking, a.TxRadio = false, -1
		if k.sending {
			k.rec.to = time.Now()
		}
	})
	if !k.sending {
		return
	}
	time.Sleep(config.Voice.KeyTail) // end of the last word
	pcm, r := m.Stop(), k.rec
	if len(pcm) < desktop.MicRate*7/10 || rec == nil {
		a.Under(func() {
			a.Last.Short = rec != nil
			a.drop(r)
		})
		return
	}
	meta := analysis.MeasureVoice(pcm, desktop.MicRate, k.press)
	meta.Over = k.over
	tuned, check := k.tuned, k.check
	hear := func() { a.understand(r, pcm, rec, tuned, check, meta) }
	if !a.Life.Go(hear) { // Ogma is closing: the last message still belongs to the flight
		hear()
	}
}
