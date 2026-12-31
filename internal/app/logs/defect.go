package logs

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"

	"ogma/internal/domain/analysis"
	"ogma/internal/domain/french"
)

// "Ogma, note that": the pilot reports a defect in flight, without letting go of
// the controls. Ogma keeps the last messages and the situation.

const (
	byOgma     = "Ogma"
	maxDefects = 200
)

type DefectLine struct {
	Time string `json:"time"`
	Who  string `json:"who"`
	Text string `json:"text"`
	Lost string `json:"lost,omitempty"`
}

type Defect struct {
	At      string       `json:"at"` // date and time
	Version string       `json:"version"`
	Flight  string       `json:"flight,omitempty"`
	Text    string       `json:"text,omitempty"` // what the pilot added
	Voice   bool         `json:"voice"`
	Lines   []DefectLine `json:"lines"` // last messages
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

// plainWords gives the words of a text without accents or punctuation, and for each one the
// index of the original word.
func plainWords(w []string) (n []string, at []int) {
	n, at = make([]string, 0, len(w)), []int{}
	for i, x := range w {
		for _, y := range strings.Fields(strings.Map(plainLetter, french.FrPlainText.Replace(strings.ToLower(x)))) {
			n, at = append(n, y), append(at, i)
		}
	}
	return
}

// plainLetter keeps letters, digits and spaces, and splits "l'heure" and "co-pilot".
func plainLetter(r rune) rune {
	if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == ' ' {
		return r
	}
	if r == '\'' || r == '-' {
		return ' '
	}
	return -1
}

// DefectHear recognises a report; rest is what the pilot adds.
func DefectHear(text string) (rest string, ok bool) {
	w := strings.Fields(text)
	n, at := plainWords(w)
	t := strings.Join(n, " ")
	for _, re := range []*regexp.Regexp{reNoteThat, reFlaw, reNoteOnly} {
		m := re.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		done := len(strings.Fields(m[0]))
		if !isReport(re, m, t, done == len(n)) {
			continue
		}
		if done < len(at) {
			rest = strings.TrimLeft(strings.Join(w[at[done]:], " "), ",.;: ")
		}
		return rest, true
	}
	return "", false
}

// isReport tells whether what re found in t is a report, and not a message to ATC; all: the
// pilot said nothing more.
func isReport(re *regexp.Regexp, m []string, t string, all bool) bool {
	pre := strings.TrimSpace(m[1])
	if re == reNoteOnly {
		return ogmaName(pre) && (all || strings.Contains(m[0], "note") || strings.Contains(m[0], "not s"))
	}
	switch {
	case ogmaName(pre), pre == "copilot", pre == "copilote", pre == "co pilot":
		return true
	case pre != "":
		return false
	}
	// Without "Ogma": the phrase alone.
	return re == reFlaw || all && !strings.HasPrefix(t, "no ") && !strings.HasPrefix(t, "know ") && !strings.HasPrefix(t, "not ")
}

// defects reads the reports back, oldest first.
func ReadDefects(f string) []Defect {
	l := []Defect{}
	b, _ := os.ReadFile(f)
	for _, x := range bytes.Split(b, []byte("\n")) {
		var d Defect
		if len(x) > 0 && json.Unmarshal(x, &d) == nil {
			l = append(l, d)
		}
	}
	return l
}

// InEnglish gives a copy of the report with what Ogma wrote in English.
func (d Defect) InEnglish() Defect {
	switch d.Mode {
	case "Entre amis":
		d.Mode = "Friends only"
	case "Partagé":
		d.Mode = "Shared"
	}
	d.Place = oldFrench.Replace(d.Place)
	d.Near, d.Lines = slices.Clone(d.Near), slices.Clone(d.Lines)
	for i, x := range d.Near {
		d.Near[i] = oldFrench.Replace(x)
	}
	for i, x := range d.Lines {
		d.Lines[i].Text, d.Lines[i].Lost = LogEnglish(x.Who, x.Text), StatusEnglish(x.Lost)
	}
	for _, l := range analysis.Legs {
		if l.Key == d.Phase {
			d.Phase = l.In
		}
	}
	return d
}
