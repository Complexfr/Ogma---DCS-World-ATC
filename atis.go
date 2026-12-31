package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// ATIS: recorded airfield message, played in a loop when a radio is tuned to its
// frequency. The letter changes when conditions change.

// Airfield ATIS: tower + 0.6 MHz, Ogma's choice.
const atisShift = 0.6

func (a *Airfield) AtisFreqs() []float64 {
	var l []float64
	for _, f := range a.Tower {
		f += atisShift
		if math.Abs(f-121.5) < 0.05 || math.Abs(f-243) < 0.05 {
			f += 0.1
		}
		l = append(l, math.Round(f*1000)/1000)
	}
	return l
}

type Atis struct {
	f      *Airfield
	letter int
	at     time.Time // time of the recording
	key    string    // runway, pressure and weather
	dir    float64
	kt     float64
	windOK bool
}

// atis keeps the information up to date and returns its letter and text.
func (e *Engine) atis() (letter, text string) {
	a, now := &e.Atis, e.Now()
	arr, dep := e.Runways()
	key := arr + dep + hpa(e.QNH) + e.wxText() + e.Air.atisText(e) + e.closedAtis()
	moved := a.windOK != e.WindOK || e.WindOK && (math.Abs(a.kt-e.WindKt) > 5 || math.Max(a.kt, e.WindKt) > 6 && math.Abs(angDiff(a.dir, e.WindDir)) > 30)
	switch {
	case a.f != e.F:
		a.f, a.letter = e.F, int(math.Abs(e.F.Lat)*100)%26 // each airfield has its own starting letter
	case a.key != key || moved:
		a.letter = (a.letter + 1) % 26
	default:
		return a.name(), e.french("atis", e.atisText(), "")
	}
	a.key, a.at, a.dir, a.kt, a.windOK = key, now, e.WindDir, e.WindKt, e.WindOK
	return a.name(), e.french("atis", e.atisText(), "")
}

func (a *Atis) name() string {
	w := alphabet[a.letter]
	return strings.ToUpper(w[:1]) + w[1:]
}

func (e *Engine) atisText() string {
	a := &e.Atis
	arr, dep := e.Runways()
	rwy := "runway in use " + arr
	if arr != dep {
		rwy = "landing runway " + arr + ", departure runway " + dep
	}
	s := e.F.Name + " information " + a.name()
	if !e.TODAt.IsZero() {
		s += ", time " + e.clock(a.at).Format("1504")
	}
	s += ". " + strings.ToUpper(rwy[:1]) + rwy[1:]
	if x := e.expected(arr); x != "" {
		s += ". " + strings.ToUpper(x[:1]) + x[1:]
	}
	if w := trim(e.windText()); w != "" {
		s += ". " + strings.ToUpper(w[:1]) + w[1:]
	} else {
		s += ". Wind not available"
	}
	if w := trim(e.wxText()); w != "" {
		s += ". " + strings.ToUpper(w[:1]) + w[1:]
	}
	if q := trim(e.qnhText()); q != "" {
		s += ". " + strings.ToUpper(q[:1]) + q[1:]
	}
	if t := e.tlText(); t != "" {
		s += ". T" + t[1:]
	}
	s += fmt.Sprintf(". Circuit altitude %d feet", e.F.CircuitFt)
	return s + e.closedAtis() + e.Air.atisText(e) + ". On first contact advise you have information " + a.name() + "."
}

var reInfoLetter = regexp.MustCompile(`\b(?:information|info) (` + strings.Join(alphabet, "|") + `|alpha|juliet|xray|whisky)\b`)

var reWithInfo = regexp.MustCompile(`(?i),?\s*\b(?:with |have |we have |i have )?(?:information|info) [a-z-]+(?: ray)?\b`)

// infoCheck answers "with information Bravo": is it the right letter?
func (e *Engine) infoCheck(text string) string {
	m := reInfoLetter.FindStringSubmatch(plainText(text))
	if m == nil {
		return ""
	}
	if e.Atis.f != e.F {
		e.atis()
	}
	now, said := e.Atis.name(), strings.ReplaceAll(m[1], " ", "")
	same := map[string]string{"alpha": "alfa", "juliet": "juliett", "xray": "x-ray", "whisky": "whiskey"}
	if x := same[said]; x != "" {
		said = x
	}
	if strings.EqualFold(said, now) {
		return "information " + now + " correct, "
	}
	return "information " + now + " is now current, " + e.windText() + e.qnhText()
}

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
		_, text := a.e.atis()
		syn, c, f := a.syn, a.cfg, a.e.F
		voice := a.e.voiceOf(&Pilot{Svc: "atis"})
		if a.atisSaid != text {
			a.atisSaid = text
			a.add("atis", text, "")
			a.subtitle(f.Name+" ATIS", text, 'a', readTime(text))
		}
		a.mu.Unlock()
		pcm, rate := syn.Speak(text, voice, float32(c.Speed)*0.95)
		done := true
		playPCM(c.Out, radio(pcm, max(rate, 1), c.Volume*0.8, c.Radio), rate, func() bool {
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
