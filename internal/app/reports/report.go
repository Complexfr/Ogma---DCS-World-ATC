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
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/phrase"
)

// Report: a single file to send, with the reported defects and what is needed to
// understand them. It contains no name, address, code or sound.

var (
	rePath  = regexp.MustCompile(`(?i)[a-z]:[\\/][^"\n,;]*|\\\\[^\s"]+|/(?:home|users)/[^\s"]+`)
	reIP    = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?\b|\b(?:[0-9a-fA-F]{1,4}:){3,7}[0-9a-fA-F]{0,4}\b`)
	reEmail = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	reHost  = regexp.MustCompile(`(?i)\bhttps?://\S+`)

	reLogLine = regexp.MustCompile(`^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d `)

	// Only these log lines are included: the others may quote someone.
	logKept = []string{"Ogma ", "data:", "UDP:", "config:", "models:", "map:", "Presets:", "Mission weather:", "Tacview:", "not received:", "version.json:", "update check:", "update:", "joystick:", "listening to joysticks", "controller:", "icon", "program icon", "notification icon", "news:", "scores:", "flight replay:", "aid:", "bridge:"}
)

// newScrubber knows the names of the player, their PC and the others (lock held).
func (a *Reports) newScrubber(more []string) scrubber {
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	l := []string{a.Player, a.Cfg.Pilot, phrase.RadioName(a.Player), phrase.RadioName(a.Cfg.Pilot), host, a.Cfg.GroupCode, a.Cfg.PhoneKey}
	l = append(l, a.Aid.Secrets()...)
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
	return map[string]any{"mode": a.Defects.ModeName(), "source": c.Source, "recognition": c.Model, "voices ready": logs.StatusEnglish(a.VoiceOK), "ATC language": c.Lang, "window language": a.UiLang(), "copilot": c.Copilot, "frequencies enforced": c.RealFreq, "SRS keys": c.SrsKeys, "range": c.Range, "chosen airfield": c.Field, "chosen runway": c.Runway, "presets": c.Presets, "controller slips": c.Slips, "shift change": c.Relief, "missions": c.Missions, "zones": c.Areas, "AI aircraft": c.AIOrders, "military codes": c.Auth.On, "pressure": c.Press, "tuned to the voice": c.Tune != (voice.Tune{}), "subtitles": !c.SubsOff, "AI help": c.Aid, "bridge": c.Bridge}
}

type report struct {
	text  string
	files map[string][]byte
}

// makeReport gathers everything (takes the lock).
func (a *Reports) makeReport() report {
	a.Under(func() {
		a.Session.SaveFlight()
		a.Session.RecSave()
	})
	recs, known := a.recordings()
	r := &draft{dir: a.Dir, files: map[string][]byte{}, recs: recs, want: map[string]bool{}}
	var list []logs.Defect
	var set map[string]any
	var state string
	a.Under(func() {
		r.s, list, set = a.newScrubber(known), slices.Clone(a.Defects.List), a.reportSettings()
		_, dcs, _ := a.Rights.DcsState()
		state = fmt.Sprintf("DCS: %s. Aircraft: %s. Link: %d. Airfield: %s (%s).", logs.StatusEnglish(dcs), phrase.Or(aircraft.Of(a.Plane).Name, "unknown"), a.LinkV, a.E.F.Name, a.E.F.Map)
	})

	r.p("Ogma %s report, %s", online.Version, time.Now().Format("02/01/2006 15:04"))
	r.p("Contents: reported faults, latest flights, phrases not understood, last crash, useful settings.")
	r.p("Removed: names, nicknames, addresses, codes, folders. No voice recording.")
	r.p("What you said on the radio is included, as text.")
	r.p("")
	r.p("%s", state)
	r.settings(set)
	r.faults(list)
	r.flights()
	r.missed()
	r.crash()
	r.log()
	return report{r.s.clean(r.t.String()), r.files}
}

// recordings reads the recorded flights, and the nicknames they contain.
func (a *Reports) recordings() (recs map[string][]logs.RecEvent, known []string) {
	recs, known = map[string][]logs.RecEvent{}, []string{}
	for _, id := range store.FlightIDs(a.Dir, ".rec") {
		ev, _ := logs.ReadRec(logs.RecPath(a.Dir, id))
		recs[id] = ev
		for _, x := range ev {
			if x.Env != nil && len(x.Env.Names) > 1 {
				known = append(known, x.Env.Names[1:]...)
			}
		}
	}
	return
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
