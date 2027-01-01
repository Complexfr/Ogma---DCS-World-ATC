package logs

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

func (a *Defects) DefectFile() string { return store.DataPath(a.Dir, "defects.jsonl") }

// NoteDefect keeps a report (lock held). own says that the last phrase in the log
// is the report itself.
func (a *Defects) NoteDefect(text string, voice bool) error {
	now, e := a.E.Now(), a.E
	arr, dep := e.Runways()
	d := Defect{At: now.Format("2006-01-02 15:04:05"), Version: online.Version, Text: phrase.Clip(text, 500), Voice: voice, Lines: []DefectLine{}, Map: e.F.Map, Field: e.F.Name, Plane: aircraft.Of(a.Plane).Name, Phase: a.Session.LegNow(), Mode: a.ModeName(), Runway: strings.Join(slices.Compact([]string{arr, dep}), " / ")}
	if a.Cfg.Source == "sim" {
		d.Plane = "Phraseology training"
	}
	l := a.Log
	if voice && len(l) > 0 {
		l = l[:len(l)-1]
	}
	for i := len(l) - 1; i >= 0 && len(d.Lines) < 8; i-- {
		if x := l[i]; slices.Contains([]string{"moi", "atc", "bord", "info"}, x.Who) && x.Text != "" {
			d.Lines = append(d.Lines, DefectLine{x.Time, x.Who, x.Text, x.Lost})
		}
	}
	slices.Reverse(d.Lines)
	if a.Session.Fl != nil {
		d.Flight = a.Session.Fl.ID
	}
	if p := e.Pilots["own"]; p != nil && p.Svc != "" {
		d.Station = e.Station(p, p.Svc)
	}
	if t, on := a.Tuned(); on {
		d.Tuned = t
	}
	if e.WindOK {
		d.Wind = fmt.Sprintf("%03d / %d kt", int(e.WindDir), int(e.WindKt))
	}
	d.QNH = int(math.Round(e.QNH))
	if o := e.Tr.Own; o != nil {
		lat, lon := e.F.Geo(o.Pos)
		d.Lat, d.Lon, d.AltFt, d.GS, d.Hdg, d.Ground = round5(lat), round5(lon), int(o.AltFt), int(o.GS), int(o.Trk), o.Ground
		v := o.Pos.Sub(e.F.Center())
		d.Place = fmt.Sprintf("%s %03d°, %.1f NM", e.F.Name, int(v.Hdg()), v.Len()/geo.Nm)
		for _, t := range e.Tr.List() {
			if r := t.Pos.Sub(o.Pos).Len(); r < config.Review.DefectAround && len(d.Near) < 8 {
				s := "airborne"
				if t.Ground {
					s = "on the ground"
				}
				d.Near = append(d.Near, fmt.Sprintf("%s, %.1f NM, %d ft, %s", aircraft.Of(t.Type).Name, r/geo.Nm, int(t.AltFt), s))
			}
		}
	}
	all := append(ReadDefects(a.DefectFile()), d)
	if len(all) > maxDefects {
		all = all[len(all)-maxDefects:]
	}
	var b bytes.Buffer
	for _, x := range all {
		j, _ := json.Marshal(x)
		b.Write(append(j, '\n'))
	}
	if err := store.ReplaceFile(a.DefectFile(), b.Bytes()); err != nil {
		return err
	}
	a.List = all
	if r := a.Recorder.recording(); r != nil {
		r.Put(RecEvent{K: "n", T: r.at(now), Text: d.Text})
	}
	if a.Session.Fl != nil {
		s := "Défaut signalé."
		if d.Text != "" {
			s = "Défaut signalé : " + d.Text
		}
		a.Session.Note("vol", s, nil)
	}
	return nil
}

// DefectAsk handles a spoken or typed report. True if it is one (lock held).
func (a *Defects) DefectAsk(text string) bool {
	rest, ok := DefectHear(text)
	if !ok {
		return false
	}
	if err := a.NoteDefect(rest, true); err != nil {
		a.LogLine("info", "Défaut non enregistré : "+err.Error()+".", "")
		return true
	}
	a.Bord(byOgma, "Noted.", "C'est noté.")
	return true
}

func (a *Defects) ModeName() string {
	switch {
	case a.Cfg.Source == "sim":
		return "Phraseology training"
	case a.Cfg.Shared && a.Cfg.Group:
		return "Friends only"
	case a.Cfg.Shared:
		return "Shared"
	}
	return "Solo"
}

// ClearDefects empties the list of reports (lock held).
func (a *Defects) ClearDefects() error {
	a.List = nil
	return Cleared(store.Remove(a.Dir, "defects.jsonl"))
}

// Defects notes the faults reported by the player.
type Defects struct {
	*core.Base
	Session  *Session
	Recorder *Recorder

	List []Defect
}

// Crashes: Ogma has no console, so Go writes its trace to a file of its own, never
// to the log, which quotes players. At the next startup a trace is kept in
// crash.txt, for the report.

func CrashFile(dir string) string { return filepath.Join(dir, "crash.txt") }

// traceFile receives the trace of the running program, after a line with the date
// and version.
func traceFile(dir string) string { return filepath.Join(dir, "crash-trace.txt") }

// crashOf returns the content of a trace file, "" if the program did not crash.
func crashOf(s string) string {
	l := strings.Split(strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")), "\n")
	if len(l) < 2 {
		return ""
	}
	return strings.Join(l[:min(len(l), config.Reports.CrashLines)], "\n") + "\n"
}

// OpenLog opens a new log, and the file that would receive a crash trace.
func OpenLog(dir string) (*os.File, error) {
	if b, err := os.ReadFile(traceFile(dir)); err == nil {
		if s := crashOf(string(b)); s != "" {
			store.ReplaceFile(CrashFile(dir), []byte(s))
		}
	}
	if f, err := os.Create(traceFile(dir)); err == nil {
		fmt.Fprintln(f, time.Now().Format("2006/01/02 15:04:05"), "Ogma", online.Version)
		debug.SetCrashOutput(f, debug.CrashOptions{}) // keeps its own copy of f
		f.Close()
	}
	return os.Create(filepath.Join(dir, "ogma.log"))
}

// The report is in English, whatever the language of the window. Ogma writes its own
// messages in French, the language of the translation keys. What a player said or typed
// is never changed.

type enPattern struct {
	re *regexp.Regexp
	to string
	n  int // length of the fixed text
}

var ReVerb = regexp.MustCompile(`%\.?\d*[sdvcf]`)

// enPatterns are the translations with values, the most precise first.
var enPatterns = sync.OnceValue(func() (l []enPattern) {
	pairs := slices.Clone(core.I18nPairs()["en"])
	for _, s := range []string{"Décollage de", "Missile : touché, venu de"} { // the page adds the value itself
		pairs = append(pairs, [2]string{s + " %s.", core.TrText("en", s) + " %s."})
	}
	for _, p := range pairs {
		lit := ReVerb.Split(p[0], -1)
		if len(lit) < 2 || len(strings.Join(lit, "")) < 4 {
			continue
		}
		for i := range lit {
			lit[i] = regexp.QuoteMeta(lit[i])
		}
		l = append(l, enPattern{regexp.MustCompile("(?s)^" + strings.Join(lit, "(.+?)") + "$"), p[1], len(p[0])})
	}
	slices.SortStableFunc(l, func(a, b enPattern) int { return cmp.Compare(b.n, a.n) })
	return
})

// inEnglish translates a message of Ogma. arg translates the values it contains.
func inEnglish(s string, arg func(string) string) string {
	if e, ok := strings.CutPrefix(s, "erreur : "); ok {
		return "error: " + inEnglish(e, arg)
	}
	if s == "chargement" {
		return "loading"
	}
	for _, x := range []string{"", "."} { // the key may have a full stop, or not
		for _, p := range core.I18nPairs()["en"] {
			if p[0] == s+x {
				return strings.TrimSuffix(p[1], x)
			}
			if x != "" && p[0]+x == s {
				return p[1] + x
			}
		}
	}
	for _, p := range enPatterns() {
		for _, x := range []string{"", "."} {
			m := p.re.FindStringSubmatch(strings.TrimSuffix(s, x))
			if m == nil || x != "" && !strings.HasSuffix(s, x) {
				continue
			}
			i := 0
			return ReVerb.ReplaceAllStringFunc(p.to, func(string) string {
				if i++; i >= len(m) {
					return ""
				}
				return arg(m[i])
			}) + x
		}
	}
	if l := strings.Split(s, " · "); len(l) > 1 {
		for i := range l {
			l[i] = inEnglish(l[i], arg)
		}
		return strings.Join(l, " · ")
	}
	return s
}

func asIs(s string) string { return s }

// StatusEnglish translates a message made by Ogma alone, values included.
func StatusEnglish(s string) string {
	return inEnglish(s, func(x string) string { return inEnglish(x, asIs) })
}

// LogEnglish translates a line of a flight if Ogma wrote it. The remark of a reported
// fault, or a phrase quoted in a message, stays as it is.
func LogEnglish(who, text string) string {
	switch who {
	case "vol":
		if remark, ok := strings.CutPrefix(text, "Défaut signalé : "); ok {
			return "Fault reported: " + remark
		}
		return StatusEnglish(text)
	case "info":
		return inEnglish(text, asIs)
	}
	return text
}

// Fields written in French up to 0.47.1.
var oldFrench = strings.NewReplacer("° de ", "° from ", ", en vol", ", airborne", ", au sol", ", on the ground")
