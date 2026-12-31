package voices

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/multi"
	"ogma/internal/app/radio"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Voices listens to the microphone and speaks.
type Voices struct {
	*core.Base
	Reviews *logs.Reviews
	Defects *logs.Defects
	Field   *cockpit.Field
	Sharing *multi.Sharing
	Radio   *radio.Radio
	Crew    *radio.Crew

	recTune  voice.Tune
	Capture  string // "key", "joy" or ""
	SoundErr string
}

// rmsOf measures the sound level, from 0 to 1.
func rmsOf(pcm []float32) float64 {
	s := 0.0
	for _, x := range pcm {
		s += float64(x) * float64(x)
	}
	return math.Sqrt(s / float64(max(1, len(pcm))))
}

const weakSound = 0.0025 // below this level, the microphone is muted or wrongly chosen

func (a *Voices) Hear(text, note string) {
	a.Mu.Lock()
	l, on := a.Tuned()
	a.Mu.Unlock()
	a.HearOn(text, note, l, on)
}

// HearOn handles a message transmitted on these frequencies; on is false when they
// do not matter.
func (a *Voices) HearOn(text, note string, tuned []float64, on bool) {
	a.HearVoice(text, note, tuned, on, nil)
}

// HearVoice does the same with the voice measurements, if the message is spoken.
func (a *Voices) HearVoice(text, note string, tuned []float64, on bool, m *analysis.VoiceMeta) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Add("moi", text, note)
	if m == nil {
		a.Last = core.Attempt{Press: time.Now()} // written message
	}
	a.Last.Heard = text
	defer func() {
		if x := a.Log[len(a.Log)-1]; x.Who == "moi" && x.Lost != "" {
			a.Last.Why = x.Lost
		}
	}()
	if m != nil {
		a.Reviews.Voiced(*m)
	}
	if a.Standby() && a.Sharing.Sh.Grp == nil {
		a.Log[len(a.Log)-1].Lost = "un autre Ogma contrôle, parle-lui sur SRS"
		return
	}
	a.Subtitle("", "« "+text+" »", 'w', 5*time.Second)
	if a.Defects.DefectAsk(text) || a.Crew.CrewHear(text) {
		return
	}
	a.Radio.Transmit(text, tuned, on)
}

// KeyRadio returns the frequencies of a key. radio is the radio's number, or 0 for
// Ogma's keys, which transmit on all of them. why explains why nobody can hear
// (lock held).
func (a *Voices) KeyRadio(radio int) (l []float64, on bool, why string) {
	if l, on = a.Tuned(); !on {
		return
	}
	if radio > 0 && a.Cockpit() {
		if radio > len(a.Sets) {
			return nil, true, fmt.Sprintf("pas de radio %d dans cet avion", radio)
		}
		r := a.Sets[radio-1]
		switch {
		case r.None:
			return nil, true, r.Name + " ne joint pas l'ATC"
		case !r.On || r.MHz <= 1:
			return nil, true, r.Name + " est éteinte"
		}
		l = []float64{r.MHz}
	}
	if len(l) == 0 {
		return nil, true, "radio du cockpit éteinte"
	}
	a.Field.Remap(l)
	if len(a.E.Listeners(l)) == 0 {
		why = a.E.Deaf(l)
		if c := &a.E.Push; c.Ch > 0 && a.E.Now().Sub(c.At) < 3*time.Minute {
			why += fmt.Sprintf(" : le canal %d devait donner %s. Reviens sur la fréquence d'avant et dis « wrong preset, say frequency »", c.Ch, model.FreqWords(c.Mhz))
		} else {
			why += a.Field.DeafHelp(l)
		}
	}
	return
}

func (a *Voices) SpeakLoop() {
	for {
		select {
		case <-a.Life.Done():
			return
		case s := <-a.Speech:
			a.speak(s)
		}
	}
}

// speak says a message, and shows it in the game for as long as it lasts.
func (a *Voices) speak(s core.Speech) {
	a.Mu.Lock()
	syn, c, ok := a.Syn, a.Cfg, s.Epoch == a.Epoch
	voice, mood := a.E.Banter.VoiceOf(s.P), a.E.Persona(s.P).Speed
	a.Mu.Unlock()
	if syn == nil || !ok {
		return
	}
	if m := s.From; m != nil {
		voice, mood = m.Voice, m.Mood
	}
	if s.P == nil && s.From == nil && french.IsFrench(s.Text) { // guide phrase
		voice = -2
	}
	if s.By != "" {
		voice, mood = radio.CrewVoice(s.By, french.IsFrench(s.Text) && syn.HasFrench()), 1.05
		c.Radio = c.Radio && s.Radio
	}
	pcm, rate := syn.Speak(s.Text, voice, float32(c.Speed)*mood)
	a.Mu.Lock()
	a.speaking(s, time.Duration(float64(len(pcm))/float64(max(rate, 1))*1e9))
	q := 1.0
	if s.P != nil && c.Radio && a.E.Range && a.E.OnAir {
		q = a.E.Signal(s.P.Svc)
	}
	a.Mu.Unlock()
	err := desktop.PlayPCM(c.Out, desk.Weaken(desktop.Radio(pcm, max(rate, 1), c.Volume, c.Radio), rate, q, c.Volume), rate, func() bool {
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return s.Epoch != a.Epoch || a.Life.Over()
	})
	a.Under(func() { a.spoken(s, err) })
}

// speaking tells who is on the air, and writes the subtitle; lasts is the length of the
// message (lock held).
func (a *Voices) speaking(s core.Speech, lasts time.Duration) {
	if s.By != "" {
		a.RxSvc = "bord"
		if !s.Radio {
			a.Subtitle(s.Who, s.Text, 'g', lasts+2*time.Second)
		}
	}
	if s.P != nil {
		a.RxSvc = s.P.Svc
		a.Subtitle(s.Who, s.Text, 'a', lasts+3*time.Second)
	}
	if s.From != nil {
		a.RxSvc = s.From.Svc
		a.Subtitle(s.Who, s.Text, 'a', lasts+3*time.Second)
	}
}

// spoken frees the frequency at the end of the message; err comes from the sound output
// (lock held).
func (a *Voices) spoken(s core.Speech, err error) {
	a.SoundErr = ""
	if err != nil {
		a.SoundErr = err.Error()
		a.Add("info", "Son : "+err.Error(), "")
	}
	a.RxSvc = ""
	// The readback delay starts at the end of the message.
	if s.P != nil {
		s.P.LastAt = time.Now()
		if s.Epoch == a.Epoch {
			a.Reviews.Spoke(s.P)
		}
	} else if s.Mine && s.Epoch == a.Epoch {
		a.Reviews.Spoke(a.Own())
	}
}

// Listen plays a phrase from the guide, spoken like a pilot.
func (a *Voices) Listen(text string) error {
	a.Mu.Lock()
	ok, epoch := a.Syn != nil, a.Epoch
	mute := ok && !a.Syn.HasFrench() && french.IsFrench(text)
	a.Mu.Unlock()
	if mute {
		return fmt.Errorf("choisis d'abord le français dans les réglages, pour charger sa voix")
	}
	if !ok {
		return fmt.Errorf("les voix ne sont pas encore téléchargées")
	}
	select {
	case a.Speech <- core.Speech{Text: text[:min(len(text), 300)], Epoch: epoch}:
	default:
	}
	return nil
}

func (a *Voices) PttLoop() {
	down, sending := false, false
	last := 1 // last radio selected by an SRS key
	var tuned []float64
	var check, over bool
	var press time.Time
	for range a.Life.Every(15 * time.Millisecond) {
		a.Mu.Lock()
		k, j, m, cap, rec, prof := a.Cfg.PTT, a.Cfg.JoyPTT, a.Mic, a.Capture != "" || a.CalibRec > 0 || !a.Alone(), a.Rec, a.SrsProfile()
		a.Mu.Unlock()
		if cap || m == nil {
			continue
		}
		radio, on := prof.Keyed(srs.Down)
		if radio > 0 {
			last = radio
		}
		if on && radio == 0 {
			radio = last
		}
		if !on && (desktop.Pressed(k) || desktop.Pressed(j)) {
			radio, on = 0, true
		}
		if on == down {
			continue
		}
		down = on
		if on {
			a.Mu.Lock()
			a.TxRadio = radio
			var why string
			tuned, check, why = a.KeyRadio(radio)
			if sending = why == ""; sending {
				a.Talking = true
				press, over = time.Now(), a.RxSvc != "" && a.RxSvc != "bord"
				a.Last = core.Attempt{Press: press}
			} else { // nobody listening: nothing is recorded
				a.Last = core.Attempt{Press: time.Now(), Why: why}
				a.HeardNote, a.HeardAt = why, time.Now()
				a.Subtitle("", "Non reçu : "+why, 'r', 6*time.Second)
				log.Print("transmission with no recipient: ", why)
			}
			a.Mu.Unlock()
			if sending {
				m.Start()
			}
			continue
		}
		a.Mu.Lock()
		a.Talking, a.TxRadio = false, -1
		a.Mu.Unlock()
		if !sending {
			continue
		}
		time.Sleep(120 * time.Millisecond) // end of the last word
		pcm := m.Stop()
		if len(pcm) < desktop.MicRate*7/10 || rec == nil {
			a.Mu.Lock()
			a.Last.Short = rec != nil
			a.Mu.Unlock()
			continue
		}
		meta := analysis.MeasureVoice(pcm, desktop.MicRate, press)
		meta.Over = over
		go func(l []float64, on bool) {
			t := time.Now()
			text := strings.TrimSpace(rec.Transcribe(pcm, desktop.MicRate))
			a.keepVoice(pcm, text)
			if text == "" {
				a.Mu.Lock()
				a.Last.Empty, a.Last.Weak = true, rmsOf(pcm) < weakSound
				a.Add("info", "Rien entendu. Vérifie le micro.", "")
				a.Mu.Unlock()
				return
			}
			note := fmt.Sprintf("%.1f s", time.Since(t).Seconds())
			if on {
				note += " · " + station.Mhz(l)
			}
			a.HearVoice(text, note, l, on, &meta)
		}(tuned, check)
	}
}

func (a *Voices) OpenMic() {
	a.Mu.Lock()
	old, name := a.Mic, a.Cfg.Mic
	a.Mic = nil
	a.Mu.Unlock()
	if old != nil {
		old.Close()
	}
	m, err := desktop.OpenMic(name)
	a.Mu.Lock()
	if a.MicErr = ""; err != nil {
		a.MicErr = err.Error()
	} else {
		a.Mic = m
	}
	a.Mu.Unlock()
}

// Voices downloads if asked to, then loads the models.
func (a *Voices) Voices(download bool) {
	a.Mu.Lock()
	if a.Busy {
		a.Mu.Unlock()
		return
	}
	a.Busy = true
	model, threads, haveSyn, same := a.Cfg.Model, a.Cfg.Threads, a.Syn != nil, false
	fr := a.Cfg.Lang == "fr"
	if fr {
		model = "francais"
	}
	tune := a.Cfg.Tune
	if tune.Model != model {
		tune = voice.Tune{}
	}
	same = a.RecName == model && a.recTune == tune
	a.Mu.Unlock()
	set := func(s string) { a.Mu.Lock(); a.VoiceOK = s; a.Mu.Unlock() }
	defer func() { a.Mu.Lock(); a.Busy, a.Dl = false, nil; a.Mu.Unlock() }()
	need := voice.VoicePacks(model)
	var total, base int64
	for _, k := range need {
		if !voice.Packs[k].Ready(a.Dir) {
			total += voice.Packs[k].Size
		}
	}
	if total > 0 && !download {
		if haveSyn {
			set("à télécharger")
		} else {
			set("absente")
		}
		return
	}
	for _, k := range need {
		p := voice.Packs[k]
		if p.Ready(a.Dir) {
			continue
		}
		p = p.Current(k)
		set("téléchargement")
		err := p.Fetch(a.Dir, func(n int64, step string) {
			a.Mu.Lock()
			a.Dl = map[string]any{"done": base + n, "total": total, "step": step}
			a.Mu.Unlock()
		})
		if err == voice.ErrReplaced && k == "precis" {
			log.Print("models: \"Accurate\" replaced online, switching to \"Light\"")
			a.Mu.Lock()
			a.Cfg.Model, a.Busy, a.Dl = "leger", false, nil
			a.Save()
			a.Add("info", "Le modèle « Précise » a changé chez son éditeur. Ogma prend « Légère » en attendant sa mise à jour.", "")
			a.Mu.Unlock()
			a.Voices(true)
			return
		}
		if err != nil {
			set("erreur : " + err.Error())
			log.Print("models: ", err)
			return
		}
		base += p.Size
	}
	set("chargement")
	if err := voice.LoadSherpa(voice.Packs["lib"].Path(a.Dir)); err != nil {
		set("erreur : " + err.Error())
		return
	}
	if !haveSyn {
		s, err := voice.NewSynth(voice.Packs["tts"].Path(a.Dir), min(threads, 2))
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.Mu.Lock()
		a.Syn = s
		a.Mu.Unlock()
	}
	if fr && !a.Syn.HasFrench() {
		s, err := voice.NewSynth(voice.Packs["voix-fr"].Path(a.Dir), min(threads, 2))
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.Mu.Lock()
		a.Syn.AddFrench(s)
		a.Mu.Unlock()
	}
	if !same {
		blank := voice.BenchBlank
		if tune.Model != "" {
			blank = float32(tune.Blank)
		}
		r, err := voice.NewTuned(voice.Packs[model].Path(a.Dir), threads, blank)
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.Mu.Lock()
		old := a.Rec
		r.Tune = tune
		a.Rec, a.RecName, a.recTune = r, model, tune
		a.Rec.Expect(a.E.Words())
		a.Mu.Unlock()
		if old != nil {
			old.Retire()
		}
	}
	a.Mu.Lock()
	a.E.French = a.FrenchOn()
	phrase.UsPoint.Store(a.E.Us())
	a.Mu.Unlock()
	set("prête")
}

// keepVoice keeps the last microphone messages on this PC, if the option is ticked.
func (a *Voices) keepVoice(pcm []float32, text string) {
	a.Mu.Lock()
	on := a.Cfg.KeepVoice
	a.Mu.Unlock()
	if !on {
		return
	}
	d := filepath.Join(a.Dir, "messages")
	if os.MkdirAll(d, 0o755) != nil {
		return
	}
	n := time.Now().Format("20060102-150405.000")
	os.WriteFile(filepath.Join(d, n+".wav"), voice.Wav(pcm, desktop.MicRate), 0o644)
	os.WriteFile(filepath.Join(d, n+".txt"), []byte(text), 0o644)
	l, _ := filepath.Glob(filepath.Join(d, "*.wav"))
	for i := 0; i < len(l)-core.VoicesKept; i++ { // Glob sorts by name, hence by date
		os.Remove(l[i])
		os.Remove(strings.TrimSuffix(l[i], ".wav") + ".txt")
	}
}
