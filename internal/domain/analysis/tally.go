package analysis

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"

	"ogma/internal/config"
)

// Instructions without an "echo" measurement, in flights from before 0.27.0.
var reHes = regexp.MustCompile(`(?i)\b(um+|uh+|euh+|er)\b`)

// tally counts what the messages of a flight show, to build its review.
type tally struct {
	r                 Report
	by                map[string]*phaseLoad
	said, echo, first int // graded messages, readbacks, first calls
	start             int // time of the first message, -1 before it
	faults            map[string]int
	worst             map[string]FlightLine // worst example of each fault
	reacts, gaps      []float64
}

// Analyse builds the review from a flight's messages.
func Analyse(f *Flight) Report {
	c := tally{
		r:  Report{Skills: []skill{}, Phases: []phaseLoad{}, Good: []radioPoint{}, Bad: []radioPoint{}, Reacts: []reaction{}},
		by: map[string]*phaseLoad{}, start: -1, faults: map[string]int{}, worst: map[string]FlightLine{},
	}
	for _, l := range Legs {
		c.by[l.Key] = &phaseLoad{Key: l.Key, Name: l.name, Sec: f.Time[l.Key]}
	}
	for _, x := range f.Lines {
		c.line(x)
	}
	c.r.React, c.r.NR = math.Round(median(c.reacts)*10)/10, len(c.reacts)
	c.skills()
	c.phases()
	c.points()
	return c.r
}

// line counts one line of the flight.
func (c *tally) line(x FlightLine) {
	t := daySec(x.Time)
	if c.start < 0 {
		c.start = t
	}
	if t < c.start {
		t += 86400 // past midnight
	}
	p := c.by[x.Ph]
	if p == nil {
		p = &phaseLoad{} // outside the known phases: counted for the flight only
	}
	if x.Who == "atc" || x.Who == "moi" {
		p.all++
	}
	if x.Mute {
		c.r.Mute++
		p.Mute, p.Miss = p.Mute+1, p.Miss+1
	}
	if x.Who != "moi" || x.Grade == nil {
		return
	}
	c.graded(x, p)
	if x.Echo && x.React > 0 {
		c.reaction(x, p, t-c.start)
	}
	if x.Dur >= 1 {
		c.fluency(x, p)
	}
}

// graded counts a message of the pilot and its faults.
func (c *tally) graded(x FlightLine, p *phaseLoad) {
	c.said++
	if x.Echo {
		c.echo++
	}
	if x.First {
		c.first++
	}
	if x.Again {
		c.r.Again++
	}
	if x.Over {
		c.r.Over++
	}
	bad := x.Again
	for _, k := range x.Keys {
		c.faults[k]++
		bad = bad || k == "collationnement" || k == "incompris"
		if w, ok := c.worst[k]; !ok || x.Score < w.Score {
			c.worst[k] = x
		}
	}
	if p.Said++; bad {
		p.Miss++
	}
}

// reaction notes how long the pilot took to answer, at seconds after the first message.
func (c *tally) reaction(x FlightLine, p *phaseLoad, at int) {
	c.reacts = append(c.reacts, x.React)
	c.r.Reacts = append(c.r.Reacts, reaction{at, x.Time, x.React, x.Ph, x.Text})
	p.reacts = append(p.reacts, x.React)
	if w, ok := c.worst["vitesse"]; !ok || x.React > w.React {
		c.worst["vitesse"] = x
	}
}

// fluency notes the silence between the words of a message.
func (c *tally) fluency(x FlightLine, p *phaseLoad) {
	g := x.Gap
	if reHes.MatchString(x.Text) {
		g += 0.1
	}
	c.gaps = append(c.gaps, g)
	p.gaps = append(p.gaps, g)
	if w, ok := c.worst["fluide"]; !ok || x.Gap > w.Gap {
		c.worst["fluide"] = x
	}
}

// skill adds a score out of 10, measured on n messages.
func (c *tally) skill(k string, v float64, n int) {
	v = math.Round(math.Max(0, math.Min(10, v))*10) / 10
	c.r.Skills = append(c.r.Skills, skill{k, skillNames[k][0], v, -1, n, skillNames[k][1]})
}

// share adds the score of the messages without fault k. extra: messages that were missing.
func (c *tally) share(k string, n, extra int) {
	c.skill(k, 10*float64(n-c.faults[k])/float64(n+extra), n+extra)
}

// skills scores what was measured often enough, best first.
func (c *tally) skills() {
	if c.echo+c.r.Mute >= 2 {
		c.share("collationnement", c.echo, c.r.Mute)
	}
	if c.said >= 3 {
		for _, k := range []string{"indicatif", "incompris", "mots", "long"} {
			c.share(k, c.said, 0)
		}
	}
	if c.first >= 2 {
		c.share("station", c.first, 0)
	}
	if len(c.reacts) >= 2 {
		c.skill("vitesse", 10*(1-ramp(c.r.React, config.Workload.ReactGood, config.Workload.ReactBad)), len(c.reacts))
	}
	if len(c.gaps) >= 3 {
		c.skill("fluide", 10*(1-ramp(median(c.gaps), config.Workload.GapGood, config.Workload.GapBad)), len(c.gaps))
	}
	l := c.r.Skills
	sort.SliceStable(l, func(i, j int) bool { return l[i].Score > l[j].Score })
}

// phases reports the phases flown, with their workload.
func (c *tally) phases() {
	for _, l := range Legs {
		p := c.by[l.Key]
		if p.Said == 0 && p.Mute == 0 && p.Sec < 30 {
			continue
		}
		p.React, p.NR, p.Gap = math.Round(median(p.reacts)*10)/10, len(p.reacts), median(p.gaps)
		if p.Sec >= 30 {
			p.Rate = math.Round(float64(p.all)/float64(p.Sec)*600) / 10
		}
		p.estimate()
		c.r.Phases = append(c.r.Phases, *p)
	}
}

// points names the strengths and the weaknesses.
func (c *tally) points() {
	r := &c.r
	for _, s := range r.Skills {
		if s.Score >= 8.5 && len(r.Good) < 3 {
			r.Good = append(r.Good, radioPoint{Title: s.Name, Text: goodRadio[s.Key]})
		}
	}
	for i := len(r.Skills) - 1; i >= 0 && len(r.Bad) < 3; i-- {
		if s := r.Skills[i]; s.Score < 8 {
			r.Bad = append(r.Bad, c.weakness(s))
		}
	}
	if s := r.Slowest(); s != nil {
		r.Bad = append(r.Bad, radioPoint{Title: "Réactions plus lentes " + legAt(s.Key), Text: fmt.Sprintf("Ta réponse y vient en %s s, contre %s s sur tout le vol. C'est souvent la phase où le pilotage prend le plus d'attention : prépare tes messages avant d'y entrer.", comma(s.React), comma(r.React))})
	}
}

// weakness explains a low score, with the worst message of the flight.
func (c *tally) weakness(s skill) radioPoint {
	b := radioPoint{Title: s.Name, Text: badRadio[s.Key]}
	w, ok := c.worst[s.Key]
	if !ok {
		return b
	}
	b.Said = w.Text
	switch s.Key {
	case "vitesse":
		b.Tip = "Ta réponse a commencé après " + comma(w.React) + " s."
	case "fluide":
		b.Tip = fmt.Sprintf("%.0f %% de silence entre les mots.", w.Gap*100)
	default:
		if i := slices.Index(w.Keys, s.Key); i >= 0 && i < len(w.Tips) {
			b.Tip = w.Tips[i]
		}
	}
	return b
}
