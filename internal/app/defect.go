package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// "Ogma, note that": the pilot reports a defect in flight, without letting go of
// the controls. Ogma keeps the last messages and the situation.

const (
	byOgma     = "Ogma"
	maxDefects = 200
)

type defectLine struct {
	Time string `json:"time"`
	Who  string `json:"who"`
	Text string `json:"text"`
	Lost string `json:"lost,omitempty"`
}

type defect struct {
	At      string       `json:"at"` // date and time
	Version string       `json:"version"`
	Flight  string       `json:"flight,omitempty"`
	Text    string       `json:"text,omitempty"` // what the pilot added
	Voice   bool         `json:"voice"`
	Lines   []defectLine `json:"lines"` // last messages
	Place   string       `json:"place,omitempty"`
	Map     string       `json:"map"`
	Field   string       `json:"field"`
	Lat     float64      `json:"lat,omitempty"`
	Lon     float64      `json:"lon,omitempty"`
	AltFt   int          `json:"altFt,omitempty"`
	GS      int          `json:"gs,omitempty"`
	Hdg     int          `json:"hdg,omitempty"`
	Ground  bool         `json:"ground,omitempty"`
	Plane   string       `json:"plane,omitempty"`
	Phase   string       `json:"phase,omitempty"`
	Station string       `json:"station,omitempty"`
	Tuned   []float64    `json:"tuned,omitempty"`
	Runway  string       `json:"runway,omitempty"`
	Wind    string       `json:"wind,omitempty"`
	QNH     int          `json:"qnh,omitempty"`
	Mode    string       `json:"mode"`
	Near    []string     `json:"near,omitempty"`
}

// Recognition writes "Ogma" in twenty ways: "Oldman", "Obama", "Oh man", "Old
// math"... What follows decides.
var (
	reNoteThat = regexp.MustCompile(`^((?:\S+ ){0,3}?)(?:(?:please )?(?:note|notes|not|no|know) (?:that|this)|note (?:ca|sa|le|la|it|down)|take (?:a )?note(?: of (?:that|this))?|prends note)(?: |$)`)
	reNoteOnly = regexp.MustCompile(`^((?:\S+ ){1,3}?)(?:note|notes|not|minota|manota|nota|notable|notza|notsa|motsa|nutsan)(?: (?:sir|sa|sac|za|sin|it))?(?: |$)`)
	reFlaw     = regexp.MustCompile(`^((?:\S+ ){0,3}?)(?:(?:report|reporter|log|signal\w*|signaler) (?:(?:a|an|the|this|that|un|une|le|ce|la) )?(?:problem\w*|bug|error|mistake|fault|issue|defaut\w*|default|defaux|defoux|erreur))(?: |$)`)
	reOgma     = regexp.MustCompile(`^(?:h?(?:o|au|a|u|e)[a-z]{0,2}[gbmdktlv]?[a-z]*m[a-z]{0,5}|oba|obama|goma\w*|oguma|obuma|poguma|bouma|okay ogma)$`)
	reNotOgma  = regexp.MustCompile(`\d|\b(?:tower|ground|approach|control|departure|radar|atis|marshal|tour|sol|approche|one|two|three|four|five|six|seven|eight|nine|zero|un|deux|trois)\b`)
)

// ogmaName tells whether these words may be "Ogma".
func ogmaName(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || reNotOgma.MatchString(s) {
		return false
	}
	return reOgma.MatchString(strings.ReplaceAll(s, " ", ""))
}

// defectHear recognises a report; rest is what the pilot adds.
func defectHear(text string) (rest string, ok bool) {
	w := strings.Fields(text)
	n := make([]string, 0, len(w))
	at := []int{} // index of the original word
	for i, x := range w {
		for _, y := range strings.Fields(strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == ' ' {
				return r
			}
			if r == '\'' || r == '-' {
				return ' '
			}
			return -1
		}, french.FrPlainText.Replace(strings.ToLower(x)))) {
			n, at = append(n, y), append(at, i)
		}
	}
	t := strings.Join(n, " ")
	for i, re := range []*regexp.Regexp{reNoteThat, reFlaw, reNoteOnly} {
		m := re.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		pre := strings.TrimSpace(m[1])
		done := len(strings.Fields(m[0]))
		good := ogmaName(pre)
		if !good && pre == "" && i < 2 { // without "Ogma": the phrase alone
			good = i == 1 || done == len(n) && !strings.HasPrefix(t, "no ") && !strings.HasPrefix(t, "know ") && !strings.HasPrefix(t, "not ")
		}
		if !good && i < 2 && (pre == "copilot" || pre == "copilote" || pre == "co pilot") {
			good = true
		}
		if !good || i == 2 && done < len(n) && !strings.Contains(m[0], "note") && !strings.Contains(m[0], "not s") {
			continue
		}
		if done < len(at) {
			rest = strings.TrimLeft(strings.Join(w[at[done]:], " "), ",.;: ")
		}
		return rest, true
	}
	return "", false
}

func (a *App) defectFile() string { return store.DataPath(a.dir, "defects.jsonl") }

// defects reads the reports back, oldest first.
func readDefects(f string) []defect {
	l := []defect{}
	b, _ := os.ReadFile(f)
	for _, x := range bytes.Split(b, []byte("\n")) {
		var d defect
		if len(x) > 0 && json.Unmarshal(x, &d) == nil {
			l = append(l, d)
		}
	}
	return l
}

// noteDefect keeps a report (lock held). own says that the last phrase in the log
// is the report itself.
func (a *App) noteDefect(text string, voice bool) error {
	now, e := a.e.Now(), a.e
	arr, dep := e.Runways()
	d := defect{At: now.Format("2006-01-02 15:04:05"), Version: online.Version, Text: phrase.Clip(text, 500), Voice: voice, Lines: []defectLine{}, Map: e.F.Map, Field: e.F.Name, Plane: traffic.PlaneName(a.plane), Phase: a.legNow(), Mode: a.modeName(), Runway: strings.Join(slices.Compact([]string{arr, dep}), " / ")}
	if a.cfg.Source == "sim" {
		d.Plane = "Phraseology training"
	}
	l := a.log
	if voice && len(l) > 0 {
		l = l[:len(l)-1]
	}
	for i := len(l) - 1; i >= 0 && len(d.Lines) < 8; i-- {
		if x := l[i]; slices.Contains([]string{"moi", "atc", "bord", "info"}, x.Who) && x.Text != "" {
			d.Lines = append(d.Lines, defectLine{x.Time, x.Who, x.Text, x.Lost})
		}
	}
	slices.Reverse(d.Lines)
	if a.fl != nil {
		d.Flight = a.fl.ID
	}
	if p := e.Pilots["own"]; p != nil && p.Svc != "" {
		d.Station = e.Station(p, p.Svc)
	}
	if t, on := a.tuned(); on {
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
			if r := t.Pos.Sub(o.Pos).Len(); r < 10*geo.Nm && len(d.Near) < 8 {
				s := "airborne"
				if t.Ground {
					s = "on the ground"
				}
				d.Near = append(d.Near, fmt.Sprintf("%s, %.1f NM, %d ft, %s", traffic.PlaneName(t.Type), r/geo.Nm, int(t.AltFt), s))
			}
		}
	}
	all := append(readDefects(a.defectFile()), d)
	if len(all) > maxDefects {
		all = all[len(all)-maxDefects:]
	}
	var b bytes.Buffer
	for _, x := range all {
		j, _ := json.Marshal(x)
		b.Write(append(j, '\n'))
	}
	if err := store.ReplaceFile(a.defectFile(), b.Bytes()); err != nil {
		return err
	}
	a.defects = all
	if r := a.recording(); r != nil {
		r.put(recEvent{K: "n", T: r.at(now), Text: d.Text})
	}
	if a.fl != nil {
		s := "Défaut signalé."
		if d.Text != "" {
			s = "Défaut signalé : " + d.Text
		}
		a.note("vol", s, nil)
	}
	return nil
}

// defectAsk handles a spoken or typed report. True if it is one (lock held).
func (a *App) defectAsk(text string) bool {
	rest, ok := defectHear(text)
	if !ok {
		return false
	}
	if err := a.noteDefect(rest, true); err != nil {
		a.logLine("info", "Défaut non enregistré : "+err.Error()+".", "")
		return true
	}
	a.bord(byOgma, "Noted.", "C'est noté.")
	return true
}

func (a *App) modeName() string {
	switch {
	case a.cfg.Source == "sim":
		return "Phraseology training"
	case a.cfg.Shared && a.cfg.Group:
		return "Friends only"
	case a.cfg.Shared:
		return "Shared"
	}
	return "Solo"
}

// clearDefects empties the list of reports (lock held).
func (a *App) clearDefects() error {
	a.defects = nil
	return cleared(store.Remove(a.dir, "defects.jsonl"))
}
