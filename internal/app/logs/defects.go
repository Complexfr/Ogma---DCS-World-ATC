package logs

import (
	"cmp"
	"fmt"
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
)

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

const crashLines = 200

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
	return strings.Join(l[:min(len(l), crashLines)], "\n") + "\n"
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
