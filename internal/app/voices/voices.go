package voices

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/multi"
	"ogma/internal/app/radio"
	"ogma/internal/config"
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
	Open    func(name string) (core.Microphone, error)                 // opens a microphone of the PC
	Pressed func(desktop.PTT) bool                                     // tells whether a key or a joystick button is held
	Keys    func() (radio int, on bool)                                // radio selected by the SRS keys held, 0 if none, and whether they transmit
	Scan    func(kind string, on func() bool) (p desktop.PTT, ok bool) // waits for one, "key" or "joy", while on
	Reviews *logs.Reviews
	Defects *logs.Defects
	Field   *cockpit.Field
	Sharing *multi.Sharing
	Radio   *radio.Radio
	Crew    *radio.Crew

	Lent     time.Time    // until then, another program listens to the pilot instead of the keys of Ogma
	reading  sync.Mutex   // one reader of the SRS keys at a time, taken before the lock of the state
	selected int          // last radio selected by an SRS key, 0: the first
	sendings []*sending   // last messages sent with an SRS key, the newest last
	own      []*recording // last messages recorded by Ogma, the newest last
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

func (a *Voices) Hear(text, note string) {
	var l []float64
	var on bool
	a.Under(func() { l, on = a.Tuned() })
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
	if m == nil {
		a.Last = core.Attempt{Press: time.Now()} // written message
	} else {
		a.E.Began = m.At
	}
	a.heard(text, note, tuned, on, m)
}

// heard hands a message to whoever it is for, and tells why it was lost, if it was. E.Began is when the pilot
// began to say it (lock held).
func (a *Voices) heard(text, note string, tuned []float64, on bool, m *analysis.VoiceMeta) (why string) {
	a.Add("moi", text, note)
	a.Last.Heard = text
	defer func() {
		a.E.Began = time.Time{}
		if x := a.Log[len(a.Log)-1]; x.Who == "moi" && x.Lost != "" {
			a.Last.Why, why = x.Lost, x.Lost
		}
	}()
	if m != nil {
		a.Reviews.Voiced(*m)
	}
	if a.Standby() && a.Sharing.Sh.Grp == nil {
		a.Log[len(a.Log)-1].Lost = "un autre Ogma contrôle, parle-lui sur SRS"
		return ""
	}
	a.Subtitle("", "« "+text+" »", 'w', config.Subtitles.Crew)
	if !a.Defects.DefectAsk(text) && !a.Crew.CrewHear(text) {
		a.Radio.Transmit(text, tuned, on)
	}
	return ""
}

// noRecipient tells the player that nobody listens to them (lock held).
func (a *Voices) noRecipient(why string) {
	a.HeardNote, a.HeardAt = why, time.Now()
	a.Subtitle("", "Non reçu : "+why, 'r', config.Subtitles.Short)
	log.Print("transmission with no recipient: ", why)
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
		if c := &a.E.Push; c.Ch > 0 && a.E.Now().Sub(c.At) < config.Radio.PresetLife {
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
	var syn core.Speaker
	var c core.Config
	var ok bool
	var voice int
	var mood float32
	a.Under(func() {
		syn, c, ok = a.Syn, a.Cfg, s.Epoch == a.Epoch
		voice, mood = a.E.Banter.VoiceOf(s.P), a.E.Persona(s.P).Speed
	})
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
	q := 1.0
	a.Under(func() {
		a.speaking(s, time.Duration(float64(len(pcm))/float64(max(rate, 1))*1e9))
		if s.P != nil && c.Radio && a.E.Range && a.E.OnAir {
			q = a.E.Signal(s.P.Svc)
		}
	})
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
			a.Subtitle(s.Who, s.Text, 'g', lasts+config.Subtitles.AfterNote)
		}
	}
	if s.P != nil {
		s.P.Airing(s.Nth, time.Now())
		a.RxSvc = s.P.Svc
		a.Subtitle(s.Who, s.Text, 'a', lasts+config.Subtitles.AfterVoice)
	}
	if s.From != nil {
		a.RxSvc = s.From.Svc
		a.Subtitle(s.Who, s.Text, 'a', lasts+config.Subtitles.AfterVoice)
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
	// The radio is quiet again, and the readback delay starts, at the end of the message.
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
	defer a.Mu.Unlock()
	if a.Syn == nil {
		return fmt.Errorf("les voix ne sont pas encore téléchargées")
	}
	if !a.Syn.HasFrench() && french.IsFrench(text) {
		return fmt.Errorf("choisis d'abord le français dans les réglages, pour charger sa voix")
	}
	select {
	case a.Speech <- core.Speech{Text: text[:min(len(text), 300)], Epoch: a.Epoch}:
	default:
	}
	return nil
}

func (a *Voices) PttLoop() {
	k := Keying{A: a}
	for range a.Life.Every(config.Voice.KeyPoll) {
		k.look()
	}
	k.finish()
}

func (a *Voices) OpenMic() {
	var old core.Microphone
	var name string
	a.Under(func() { old, name, a.Mic = a.Mic, a.Cfg.Mic, nil })
	if old != nil {
		old.Close()
	}
	m, err := a.Open(name)
	a.Under(func() {
		switch {
		case a.Cfg.Mic != name || a.Life.Over(): // too late: another one was chosen, or Ogma closes
		case err != nil:
			a.MicErr = err.Error()
		default:
			a.MicErr = ""
			a.Mic, m = m, a.Mic // the previous one, if it was opened at the same time
		}
	})
	if m != nil {
		m.Close()
	}
}

// ScanPC waits for a key of the real keyboard, or for a joystick button.
func ScanPC(kind string, on func() bool) (desktop.PTT, bool) {
	if kind == "joy" {
		return desktop.ScanJoy(on)
	}
	return desktop.ScanKey(on)
}

// OpenPC opens the real microphone.
func OpenPC(name string) (core.Microphone, error) {
	m, err := desktop.OpenMic(name)
	if err != nil {
		return nil, err // not m: a nil *Mic is not a nil Microphone
	}
	return m, nil
}

// wanted is what to load for the settings.
type wanted struct {
	model       string
	tune        voice.Tune
	threads     int
	french      bool
	voices, rec bool // already loaded
}

// begin says what to load; ok is false if it is already being loaded.
func (a *Voices) begin() (w wanted, ok bool) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if a.Busy {
		return
	}
	a.Busy = true
	w = wanted{model: a.Cfg.Model, tune: a.Cfg.Tune, threads: a.Cfg.Threads, french: a.Cfg.Lang == "fr", voices: a.Syn != nil}
	if w.french {
		w.model = "francais"
	}
	if w.tune.Model != w.model {
		w.tune = voice.Tune{}
	}
	w.rec = a.RecName == w.model && a.recTune == w.tune
	return w, true
}

// Voices downloads if asked to, then loads the models.
func (a *Voices) Voices(download bool) {
	w, ok := a.begin()
	if !ok {
		return
	}
	set := func(s string) { a.Under(func() { a.VoiceOK = s }) }
	defer a.Under(func() { a.Busy, a.Dl = false, nil })
	need := voice.VoicePacks(w.model)
	var total, base int64
	for _, k := range need {
		if !voice.Packs[k].Ready(a.Dir) {
			total += voice.Packs[k].Size
		}
	}
	if total > 0 && !download {
		if w.voices {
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
			a.Under(func() { a.Dl = &core.Download{Done: base + n, Total: total, Step: step} })
		})
		if err == voice.ErrReplaced && k == "precis" {
			log.Print("models: \"Accurate\" replaced online, switching to \"Light\"")
			a.Under(func() {
				a.Cfg.Model, a.Busy, a.Dl = "leger", false, nil
				a.Save()
				a.Add("info", "Le modèle « Précise » a changé chez son éditeur. Ogma prend « Légère » en attendant sa mise à jour.", "")
			})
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
	if !w.voices {
		s, err := voice.NewSynth(voice.Packs["tts"].Path(a.Dir), min(w.threads, 2))
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.Under(func() { a.Syn = s })
	}
	if w.french && !a.Syn.HasFrench() {
		s, err := voice.NewSynth(voice.Packs["voix-fr"].Path(a.Dir), min(w.threads, 2))
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.Under(func() { a.Syn.AddFrench(s) })
	}
	if !w.rec {
		blank := voice.BenchBlank
		if w.tune.Model != "" {
			blank = float32(w.tune.Blank)
		}
		r, err := voice.NewTuned(voice.Packs[w.model].Path(a.Dir), w.threads, blank)
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		r.Tune = w.tune
		var old core.Recogniser
		a.Under(func() {
			old, a.Rec, a.RecName, a.recTune = a.Rec, r, w.model, w.tune
			a.Rec.Expect(a.E.Words())
		})
		if old != nil {
			old.Retire()
		}
	}
	a.Under(func() {
		a.E.French = a.FrenchOn()
		phrase.UsPoint.Store(a.E.Us())
	})
	set("prête")
}

// keepVoice keeps the last microphone messages on this PC, if the option is ticked.
func (a *Voices) keepVoice(pcm []float32, text string) {
	on := core.Locked(a.State, func() bool { return a.Cfg.KeepVoice })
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
	for i := 0; i < len(l)-config.Voice.Recordings; i++ { // Glob sorts by name, hence by date
		os.Remove(l[i])
		os.Remove(strings.TrimSuffix(l[i], ".wav") + ".txt")
	}
}

// understand writes down a recorded message, and gives it to ATC on these frequencies.
func (a *Voices) understand(r *recording, pcm []float32, rec core.Recogniser, l []float64, on bool, meta analysis.VoiceMeta) {
	t := time.Now()
	text := strings.TrimSpace(rec.Transcribe(pcm, desktop.MicRate))
	a.keepVoice(pcm, text)
	a.Under(func() { r.text = text })
	if text == "" {
		a.Under(func() {
			a.drop(r)
			a.Last.Empty, a.Last.Weak = true, rmsOf(pcm) < config.Voice.WeakSound
			a.Add("info", "Rien entendu. Vérifie le micro.", "")
		})
		return
	}
	note := fmt.Sprintf("%.1f s", time.Since(t).Seconds())
	if on {
		note += " · " + station.Mhz(l)
	}
	a.HearVoice(text, note, l, on, &meta)
}
