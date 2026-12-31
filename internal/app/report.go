package app

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/adapter/voice"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Report: a single file to send, with the reported defects and what is needed to
// understand them. It contains no name, address, code or sound.

const reportFlights = 5

var (
	rePath  = regexp.MustCompile(`(?i)[a-z]:[\\/][^"\n,;]*|\\\\[^\s"]+|/(?:home|users)/[^\s"]+`)
	reIP    = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?\b|\b(?:[0-9a-fA-F]{1,4}:){3,7}[0-9a-fA-F]{0,4}\b`)
	reEmail = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	reHost  = regexp.MustCompile(`(?i)\bhttps?://\S+`)

	reLogLine = regexp.MustCompile(`^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d `)

	// Only these log lines are included: the others may quote someone.
	logKept = []string{"Ogma ", "data:", "UDP:", "config:", "models:", "map:", "Presets:", "Mission weather:", "Tacview:", "not received:", "version.json:", "update check:", "update:", "joystick:", "listening to joysticks", "controller:", "icon", "program icon", "notification icon", "news:", "scores:", "flight replay:"}
)

// scrubber replaces everything that identifies someone.
type scrubber struct{ re *regexp.Regexp }

// newScrubber knows the names of the player, their PC and the others (lock held).
func (a *App) newScrubber(more []string) scrubber {
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	l := []string{a.player, a.cfg.Pilot, phrase.RadioName(a.player), phrase.RadioName(a.cfg.Pilot), host, a.cfg.GroupCode, a.cfg.PhoneKey}
	l = append(l, more...)
	if home != "" {
		l = append(l, filepath.Base(home))
	}
	if a.e.Tr.Own != nil {
		l = append(l, a.e.Tr.Own.Pilot)
	}
	for _, t := range a.e.Tr.Others {
		l = append(l, t.Pilot, phrase.RadioName(t.Pilot))
	}
	l = append(l, a.aboard...)
	if a.sh != nil {
		for _, x := range a.sh.seats {
			for _, p := range x.all() {
				l = append(l, p.Name, phrase.RadioName(p.Name))
			}
		}
	}
	// The callsign helps to understand the radio: it is removed only if it is the nickname.
	seen, alt := map[string]bool{}, []string{}
	for _, x := range l {
		if x = strings.TrimSpace(x); len([]rune(x)) < 3 || seen[strings.ToLower(x)] || strings.EqualFold(x, "root") {
			continue
		}
		seen[strings.ToLower(x)] = true
		alt = append(alt, regexp.QuoteMeta(x))
	}
	if len(alt) == 0 {
		return scrubber{}
	}
	sort.Slice(alt, func(i, j int) bool { return len(alt[i]) > len(alt[j]) })
	return scrubber{regexp.MustCompile(`(?i)` + strings.Join(alt, "|"))}
}

func (s scrubber) clean(t string) string {
	t = reHost.ReplaceAllString(t, "[address]")
	t = rePath.ReplaceAllString(t, "[folder]")
	t = reEmail.ReplaceAllString(t, "[address]")
	t = reIP.ReplaceAllString(t, "[address]")
	if s.re != nil {
		t = s.re.ReplaceAllString(t, "[name]")
	}
	return t
}

// reportSettings keeps only the settings that change how the ATC works.
func (a *App) reportSettings() map[string]any {
	c := a.cfg
	return map[string]any{"mode": a.modeName(), "source": c.Source, "recognition": c.Model, "voices ready": inEnglish(a.voiceOK), "ATC language": c.Lang, "window language": a.uiLang(), "copilot": c.Copilot, "frequencies enforced": c.RealFreq, "SRS keys": c.SrsKeys, "range": c.Range, "chosen airfield": c.Field, "chosen runway": c.Runway, "presets": c.Presets, "controller slips": c.Slips, "shift change": c.Relief, "missions": c.Missions, "zones": c.Areas, "AI aircraft": c.AIOrders, "military codes": c.Auth.On, "pressure": c.Press, "tuned to the voice": c.Tune != (voice.Tune{}), "subtitles": !c.SubsOff}
}

// inEnglish translates a text of the window, as far as its translations go.
func inEnglish(s string) string {
	if e, ok := strings.CutPrefix(s, "erreur : "); ok {
		return "error: " + trText("en", e)
	}
	if s == "chargement" {
		return "loading"
	}
	if t := trText("en", s); t != s {
		return t
	}
	return strings.TrimSuffix(trText("en", s+"."), ".")
}

// reportLine gives in English who speaks, and what Ogma itself wrote. What was said on
// the radio stays as it was.
func reportLine(who, text string) (string, string) {
	if who == "vol" || who == "info" {
		text = inEnglish(text)
	}
	if w := map[string]string{"moi": "pilot", "vol": "flight", "bord": "crew"}[who]; w != "" {
		who = w
	}
	return who, text
}

type report struct {
	text  string
	files map[string][]byte
}

// makeReport gathers everything (takes the lock).
func (a *App) makeReport() report {
	a.mu.Lock()
	a.saveFlight()
	a.recSave()
	a.mu.Unlock()
	recs, known := map[string][]recEvent{}, []string{} // nicknames read from recorded flights
	for _, id := range store.FlightIDs(a.dir, ".rec") {
		ev, _ := readRec(recPath(a.dir, id))
		recs[id] = ev
		for _, x := range ev {
			if x.Env != nil && len(x.Env.Names) > 1 {
				known = append(known, x.Env.Names[1:]...)
			}
		}
	}
	a.mu.Lock()
	s := a.newScrubber(known)
	list := slices.Clone(a.defects)
	set := a.reportSettings()
	plane, link := traffic.PlaneName(a.plane), a.linkV
	_, dcs, _ := a.dcsState()
	field, m := a.e.F.Name, a.e.F.Map
	a.mu.Unlock()

	files := map[string][]byte{}
	add := func(name string, v any) {
		b, _ := json.MarshalIndent(v, "", " ")
		files[name] = []byte(s.clean(string(b)))
	}
	var t strings.Builder
	p := func(f string, x ...any) { fmt.Fprintf(&t, f+"\n", x...) }
	p("Ogma %s report, %s", online.Version, time.Now().Format("02/01/2006 15:04"))
	p("Contents: reported faults, latest flights, phrases not understood, last crash, useful settings.")
	p("Removed: names, nicknames, addresses, codes, folders. No voice recording.")
	p("What you said on the radio is included, as text.")
	p("")
	p("DCS: %s. Aircraft: %s. Link: %d. Airfield: %s (%s).", inEnglish(dcs), phrase.Or(plane, "unknown"), link, field, m)
	p("")
	p("SETTINGS")
	keys := []string{}
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p("  %s: %v", k, set[k])
	}
	since := time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")
	list = slices.DeleteFunc(list, func(d defect) bool { return d.At < since })
	p("")
	p("REPORTED FAULTS: %d", len(list))
	want := map[string]bool{}
	for i := len(list) - 1; i >= 0; i-- {
		d := list[i]
		if d.Flight != "" && len(want) < reportFlights {
			want[d.Flight] = true
		}
		p("")
		p("  %s, version %s, %s", d.At, d.Version, d.Mode)
		if d.Text != "" {
			p("  Remark: %s", d.Text)
		}
		p("  %s, %s, phase %s, station %s, frequencies %s", phrase.Or(d.Plane, "unknown aircraft"), phrase.Or(d.Place, d.Field), phrase.Or(d.Phase, "unknown"), phrase.Or(d.Station, "none"), phrase.Or(station.Mhz(d.Tuned), "unknown"))
		p("  %d ft, %d kt, track %03d, runway %s, wind %s, QNH %d", d.AltFt, d.GS, d.Hdg, phrase.Or(d.Runway, "?"), phrase.Or(d.Wind, "unknown"), d.QNH)
		for _, x := range d.Near {
			p("  Nearby: %s", x)
		}
		for _, x := range d.Lines {
			lost := ""
			if x.Lost != "" {
				lost = " [not received: " + x.Lost + "]"
			}
			who, text := reportLine(x.Who, x.Text)
			p("    %s %-6s %s%s", x.Time, who, text, lost)
		}
	}
	if len(list) > 0 {
		add("faults.json", list)
	}

	l := store.FlightFiles(a.dir, ".json")
	slices.Reverse(l)
	for _, f := range l { // the last flight, then those of the reported defects
		if len(want) == 0 {
			want[strings.TrimSuffix(filepath.Base(f), ".json")] = true
		}
	}
	for _, f := range l {
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		var fl analysis.Flight
		b, err := os.ReadFile(f)
		if !want[id] || err != nil || json.Unmarshal(b, &fl) != nil {
			continue
		}
		p("")
		p("FLIGHT %s, %s, %s, score %.1f", id, phrase.Or(fl.Plane, "Phraseology training"), fl.Field, fl.Score)
		for _, x := range fl.Lines {
			who, text := reportLine(x.Who, x.Text)
			p("  %s %-6s %s", x.Time, who, text)
		}
		if r, ok := readRerun(rerunPath(a.dir, id)); ok && r.Before != "" {
			p("  Replayed with %s, compared with %s: %d identical answers, %d different.", r.Result.Version, r.Before, r.Same, len(r.Diffs))
		}
		if ev := recs[id]; len(ev) > 0 {
			files["flights/"+id+".rec"] = scrubRec(ev, s)
		}
	}

	if b, err := os.ReadFile(store.DataPath(a.dir, "not-understood.jsonl")); err == nil {
		x := strings.Split(strings.TrimSpace(string(b)), "\n")
		if len(x) > 60 {
			x = x[len(x)-60:]
		}
		p("")
		p("PHRASES NOT UNDERSTOOD, MOST RECENT")
		for _, y := range x {
			var v map[string]string
			if json.Unmarshal([]byte(y), &v) == nil {
				p("  %s, %s: %s", phrase.Clip(strings.Replace(v["date"], "T", " ", 1), 16), v["phase"], v["entendu"])
			}
		}
	}
	if b, err := os.ReadFile(crashFile(a.dir)); err == nil {
		p("")
		p("LAST CRASH")
		for _, y := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			p("  %s", y)
		}
	}
	if b, err := os.ReadFile(filepath.Join(a.dir, "ogma.log")); err == nil {
		p("")
		p("LOG")
		x := strings.Split(string(b), "\n")
		if len(x) > 3000 {
			x = x[len(x)-3000:]
		}
		for _, y := range x {
			if reLogLine.MatchString(y) && slices.ContainsFunc(logKept, func(k string) bool { return strings.HasPrefix(y[20:], k) }) {
				p("  %s", y)
			}
		}
	}
	return report{s.clean(t.String()), files}
}

// scrubRec rewrites a recording without the names.
func scrubRec(l []recEvent, s scrubber) []byte {
	var z bytes.Buffer
	w, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
	for _, x := range l {
		x.Text = s.clean(x.Text)
		if x.Env != nil {
			v := *x.Env
			v.Call, v.Awacs, v.Names = s.clean(v.Call), s.clean(v.Awacs), nil
			x.Env = &v
		}
		b, _ := json.Marshal(x)
		w.Write(append(b, '\n'))
	}
	w.Close()
	return z.Bytes()
}

func (a *App) reportText() string { return a.makeReport().text }

func (a *App) reportFile() ([]byte, string, error) {
	r := a.makeReport()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	put := func(name string, x []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err == nil {
			_, err = w.Write(x)
		}
		return err
	}
	if err := put("report.txt", []byte("\ufeff"+strings.ReplaceAll(r.text, "\n", "\r\n"))); err != nil {
		return nil, "", err
	}
	names := []string{}
	for k := range r.files {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if err := put(k, r.files[k]); err != nil {
			return nil, "", err
		}
	}
	if err := z.Close(); err != nil {
		return nil, "", err
	}
	return b.Bytes(), "Ogma-report-" + time.Now().Format("2006-01-02-1504") + ".zip", nil
}
