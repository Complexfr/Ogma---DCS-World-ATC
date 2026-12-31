package reports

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
	"ogma/internal/app/logs"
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

// newScrubber knows the names of the player, their PC and the others (lock held).
func (a *Reports) newScrubber(more []string) scrubber {
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	l := []string{a.Player, a.Cfg.Pilot, phrase.RadioName(a.Player), phrase.RadioName(a.Cfg.Pilot), host, a.Cfg.GroupCode, a.Cfg.PhoneKey}
	l = append(l, more...)
	if home != "" {
		l = append(l, filepath.Base(home))
	}
	if a.E.Tr.Own != nil {
		l = append(l, a.E.Tr.Own.Pilot)
	}
	for _, t := range a.E.Tr.Others {
		l = append(l, t.Pilot, phrase.RadioName(t.Pilot))
	}
	l = append(l, a.Sharing.Aboard...)
	if a.Sharing.Sh != nil {
		for _, x := range a.Sharing.Sh.Seats {
			for _, p := range x.All() {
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

// reportSettings keeps only the settings that change how the ATC works.
func (a *Reports) reportSettings() map[string]any {
	c := a.Cfg
	return map[string]any{"mode": a.Defects.ModeName(), "source": c.Source, "recognition": c.Model, "voices ready": logs.StatusEnglish(a.VoiceOK), "ATC language": c.Lang, "window language": a.UiLang(), "copilot": c.Copilot, "frequencies enforced": c.RealFreq, "SRS keys": c.SrsKeys, "range": c.Range, "chosen airfield": c.Field, "chosen runway": c.Runway, "presets": c.Presets, "controller slips": c.Slips, "shift change": c.Relief, "missions": c.Missions, "zones": c.Areas, "AI aircraft": c.AIOrders, "military codes": c.Auth.On, "pressure": c.Press, "tuned to the voice": c.Tune != (voice.Tune{}), "subtitles": !c.SubsOff}
}

type report struct {
	text  string
	files map[string][]byte
}

// makeReport gathers everything (takes the lock).
func (a *Reports) makeReport() report {
	a.Mu.Lock()
	a.Session.SaveFlight()
	a.Session.RecSave()
	a.Mu.Unlock()
	recs, known := map[string][]logs.RecEvent{}, []string{} // nicknames read from recorded flights
	for _, id := range store.FlightIDs(a.Dir, ".rec") {
		ev, _ := logs.ReadRec(logs.RecPath(a.Dir, id))
		recs[id] = ev
		for _, x := range ev {
			if x.Env != nil && len(x.Env.Names) > 1 {
				known = append(known, x.Env.Names[1:]...)
			}
		}
	}
	a.Mu.Lock()
	s := a.newScrubber(known)
	list := slices.Clone(a.Defects.List)
	set := a.reportSettings()
	plane, link := traffic.PlaneName(a.Plane), a.LinkV
	_, dcs, _ := a.Rights.DcsState()
	field, m := a.E.F.Name, a.E.F.Map
	a.Mu.Unlock()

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
	p("DCS: %s. Aircraft: %s. Link: %d. Airfield: %s (%s).", logs.StatusEnglish(dcs), phrase.Or(plane, "unknown"), link, field, m)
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
	for i := range list {
		list[i] = list[i].InEnglish()
	}
	since := time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")
	list = slices.DeleteFunc(list, func(d logs.Defect) bool { return d.At < since })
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
			p("    %s %-6s %s%s", x.Time, whoEnglish(x.Who), x.Text, lost)
		}
	}
	if len(list) > 0 {
		add("faults.json", list)
	}

	l := store.FlightFiles(a.Dir, ".json")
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
			p("  %s %-6s %s", x.Time, whoEnglish(x.Who), logs.LogEnglish(x.Who, x.Text))
		}
		if r, ok := logs.ReadRerun(logs.RerunPath(a.Dir, id)); ok && r.Before != "" {
			p("  Replayed with %s, compared with %s: %d identical answers, %d different.", r.Result.Version, r.Before, r.Same, len(r.Diffs))
		}
		if ev := recs[id]; len(ev) > 0 {
			files["flights/"+id+".rec"] = scrubRec(ev, s)
		}
	}

	if b, err := os.ReadFile(store.DataPath(a.Dir, "not-understood.jsonl")); err == nil {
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
	if b, err := os.ReadFile(logs.CrashFile(a.Dir)); err == nil {
		p("")
		p("LAST CRASH")
		for _, y := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			p("  %s", y)
		}
	}
	if b, err := os.ReadFile(filepath.Join(a.Dir, "ogma.log")); err == nil {
		p("")
		p("LOG")
		x := strings.Split(string(b), "\n")
		if len(x) > 3000 {
			x = x[len(x)-3000:]
		}
		done := map[string]string{} // the same lines often come back
		for _, y := range x {
			if reLogLine.MatchString(y) && slices.ContainsFunc(logKept, func(k string) bool { return strings.HasPrefix(y[20:], k) }) {
				if done[y[20:]] == "" {
					done[y[20:]] = TechEnglish(y[20:])
				}
				p("  %s", y[:20]+done[y[20:]])
			}
		}
	}
	return report{s.clean(t.String()), files}
}

// scrubRec rewrites a recording without the names.
func scrubRec(l []logs.RecEvent, s scrubber) []byte {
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

func (a *Reports) ReportText() string { return a.makeReport().text }

func (a *Reports) ReportFile() ([]byte, string, error) {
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
