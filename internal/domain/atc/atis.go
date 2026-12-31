package atc

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// ATIS: recorded airfield message, played in a loop when a radio is tuned to its
// frequency. The letter changes when conditions change.

type Atis struct {
	f      *geo.Airfield
	letter int
	at     time.Time // time of the recording
	key    string    // runway, pressure and weather
	dir    float64
	kt     float64
	windOK bool
}

// CurrentAtis keeps the information up to date and returns its letter and text.
func (e *Engine) CurrentAtis() (letter, text string) {
	a, now := &e.Atis, e.Now()
	arr, dep := e.Runways()
	key := arr + dep + hpa(e.QNH) + e.WxText() + e.Air.AtisText(e) + e.closedAtis()
	moved := a.windOK != e.WindOK || e.WindOK && (math.Abs(a.kt-e.WindKt) > 5 || math.Max(a.kt, e.WindKt) > 6 && math.Abs(geo.AngDiff(a.dir, e.WindDir)) > 30)
	switch {
	case a.f != e.F:
		a.f, a.letter = e.F, int(math.Abs(e.F.Lat)*100)%26 // each airfield has its own starting letter
	case a.key != key || moved:
		a.letter = (a.letter + 1) % 26
	default:
		return a.name(), e.InFrench("atis", e.AtisText(), "")
	}
	a.key, a.at, a.dir, a.kt, a.windOK = key, now, e.WindDir, e.WindKt, e.WindOK
	return a.name(), e.InFrench("atis", e.AtisText(), "")
}

func (a *Atis) name() string {
	w := phrase.Alphabet[a.letter]
	return strings.ToUpper(w[:1]) + w[1:]
}

func (e *Engine) AtisText() string {
	a := &e.Atis
	arr, dep := e.Runways()
	rwy := "runway in use " + arr
	if arr != dep {
		rwy = "landing runway " + arr + ", departure runway " + dep
	}
	s := e.F.Name + " information " + a.name()
	if !e.TODAt.IsZero() {
		s += ", time " + e.Clock(a.at).Format("1504")
	}
	s += ". " + strings.ToUpper(rwy[:1]) + rwy[1:]
	if x := e.expected(arr); x != "" {
		s += ". " + strings.ToUpper(x[:1]) + x[1:]
	}
	if w := Trim(e.WindText()); w != "" {
		s += ". " + strings.ToUpper(w[:1]) + w[1:]
	} else {
		s += ". Wind not available"
	}
	if w := Trim(e.WxText()); w != "" {
		s += ". " + strings.ToUpper(w[:1]) + w[1:]
	}
	if q := Trim(e.QnhText()); q != "" {
		s += ". " + strings.ToUpper(q[:1]) + q[1:]
	}
	if t := e.tlText(); t != "" {
		s += ". T" + t[1:]
	}
	s += fmt.Sprintf(". Circuit altitude %d feet", e.F.CircuitFt)
	return s + e.closedAtis() + e.Air.AtisText(e) + ". On first contact advise you have information " + a.name() + "."
}

var reInfoLetter = regexp.MustCompile(`\b(?:information|info) (` + strings.Join(phrase.Alphabet, "|") + `|alpha|juliet|xray|whisky)\b`)

var reWithInfo = regexp.MustCompile(`(?i),?\s*\b(?:with |have |we have |i have )?(?:information|info) [a-z-]+(?: ray)?\b`)

// infoCheck answers "with information Bravo": is it the right letter?
func (e *Engine) infoCheck(text string) string {
	m := reInfoLetter.FindStringSubmatch(nlu.PlainText(text))
	if m == nil {
		return ""
	}
	if e.Atis.f != e.F {
		e.CurrentAtis()
	}
	now, said := e.Atis.name(), strings.ReplaceAll(m[1], " ", "")
	same := map[string]string{"alpha": "alfa", "juliet": "juliett", "xray": "x-ray", "whisky": "whiskey"}
	if x := same[said]; x != "" {
		said = x
	}
	if strings.EqualFold(said, now) {
		return "information " + now + " correct, "
	}
	return "information " + now + " is now current, " + e.WindText() + e.QnhText()
}
