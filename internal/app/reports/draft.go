package reports

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/app/logs"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// draft is a report being written.
type draft struct {
	dir   string
	s     scrubber
	t     strings.Builder
	files map[string][]byte
	recs  map[string][]logs.RecEvent // recorded flights
	want  map[string]bool            // flights to include
}

// p adds a line.
func (r *draft) p(f string, x ...any) { fmt.Fprintf(&r.t, f+"\n", x...) }

func (r *draft) settings(set map[string]any) {
	r.p("")
	r.p("SETTINGS")
	keys := []string{}
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r.p("  %s: %v", k, set[k])
	}
}

// faults writes the defects of the last thirty days, the most recent first, and picks their
// flights.
func (r *draft) faults(list []logs.Defect) {
	for i := range list {
		list[i] = list[i].InEnglish()
	}
	since := time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")
	list = slices.DeleteFunc(list, func(d logs.Defect) bool { return d.At < since })
	r.p("")
	r.p("REPORTED FAULTS: %d", len(list))
	for i := len(list) - 1; i >= 0; i-- {
		d := list[i]
		if d.Flight != "" && len(r.want) < config.Reports.Flights {
			r.want[d.Flight] = true
		}
		r.fault(d)
	}
	if len(list) > 0 {
		b, _ := json.MarshalIndent(list, "", " ")
		r.files["faults.json"] = []byte(r.s.clean(string(b)))
	}
}

func (r *draft) fault(d logs.Defect) {
	r.p("")
	r.p("  %s, version %s, %s", d.At, d.Version, d.Mode)
	if d.Text != "" {
		r.p("  Remark: %s", d.Text)
	}
	r.p("  %s, %s, phase %s, station %s, frequencies %s", phrase.Or(d.Plane, "unknown aircraft"), phrase.Or(d.Place, d.Field), phrase.Or(d.Phase, "unknown"), phrase.Or(d.Station, "none"), phrase.Or(station.Mhz(d.Tuned), "unknown"))
	r.p("  %d ft, %d kt, track %03d, runway %s, wind %s, QNH %d", d.AltFt, d.GS, d.Hdg, phrase.Or(d.Runway, "?"), phrase.Or(d.Wind, "unknown"), d.QNH)
	for _, x := range d.Near {
		r.p("  Nearby: %s", x)
	}
	for _, x := range d.Lines {
		lost := ""
		if x.Lost != "" {
			lost = " [not received: " + x.Lost + "]"
		}
		r.p("    %s %-6s %s%s", x.Time, whoEnglish(x.Who), x.Text, lost)
	}
}

// flights writes the last flight, or those of the reported defects.
func (r *draft) flights() {
	l := store.FlightFiles(r.dir, ".json")
	slices.Reverse(l)
	if len(l) > 0 && len(r.want) == 0 {
		r.want[strings.TrimSuffix(filepath.Base(l[0]), ".json")] = true
	}
	for _, f := range l {
		r.flight(f)
	}
}

// flight writes one flight, if it is wanted.
func (r *draft) flight(f string) {
	id := strings.TrimSuffix(filepath.Base(f), ".json")
	var fl analysis.Flight
	b, err := os.ReadFile(f)
	if !r.want[id] || err != nil || json.Unmarshal(b, &fl) != nil {
		return
	}
	r.p("")
	r.p("FLIGHT %s, %s, %s, score %.1f", id, phrase.Or(fl.Plane, "Phraseology training"), fl.Field, fl.Score)
	for _, x := range fl.Lines {
		r.p("  %s %-6s %s", x.Time, whoEnglish(x.Who), logs.LogEnglish(x.Who, x.Text))
	}
	if v, ok := logs.ReadRerun(logs.RerunPath(r.dir, id)); ok && v.Before != "" {
		r.p("  Replayed with %s, compared with %s: %d identical answers, %d different.", v.Result.Version, v.Before, v.Same, len(v.Diffs))
	}
	if ev := r.recs[id]; len(ev) > 0 {
		r.files["flights/"+id+".rec"] = scrubRec(ev, r.s)
	}
}

// missed writes the last phrases not understood.
func (r *draft) missed() {
	b, err := os.ReadFile(store.DataPath(r.dir, "not-understood.jsonl"))
	if err != nil {
		return
	}
	x := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(x) > 60 {
		x = x[len(x)-60:]
	}
	r.p("")
	r.p("PHRASES NOT UNDERSTOOD, MOST RECENT")
	for _, y := range x {
		var v map[string]string
		if json.Unmarshal([]byte(y), &v) == nil {
			r.p("  %s, %s: %s", phrase.Clip(strings.Replace(v["date"], "T", " ", 1), 16), v["phase"], v["entendu"])
		}
	}
}

func (r *draft) crash() {
	b, err := os.ReadFile(logs.CrashFile(r.dir))
	if err != nil {
		return
	}
	r.p("")
	r.p("LAST CRASH")
	for _, y := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		r.p("  %s", y)
	}
}

// log writes the end of ogma.log, without the lines that may quote someone.
func (r *draft) log() {
	b, err := os.ReadFile(filepath.Join(r.dir, "ogma.log"))
	if err != nil {
		return
	}
	r.p("")
	r.p("LOG")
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
			r.p("  %s", y[:20]+done[y[20:]])
		}
	}
}
