package civil

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// talkdown is an aircraft guided by radar on final, at one moment.
type talkdown struct {
	*Instruments
	p    *model.Pilot
	o    *traffic.Track
	i    *model.IFR
	now  time.Time
	d    float64 // distance to the threshold, in metres
	mi   float64 // the same in nautical miles
	h    float64 // height above the airfield, in feet
	path float64 // height of the glidepath here
	off  float64 // angular deviation from the course, positive to the right
	dev  float64 // angular deviation from the glidepath, positive above
}

func newTalkdown(e *Instruments, p *model.Pilot, o *traffic.Track) *talkdown {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	h := o.AltFt - e.F.ElevFt
	path := d/geo.Ft*math.Tan(config.Approach.Glide*geo.Rad) + 50
	return &talkdown{Instruments: e, p: p, o: o, i: &p.IFR, now: e.Now(), d: d, mi: d / geo.Nm, h: h, path: path,
		off: math.Atan2(c, d+config.Approach.AngleBase) / geo.Rad,
		dev: math.Atan2((h-path)*geo.Ft, d) / geo.Rad}
}

// guide gives the heading, the position on the glidepath and the distance,
// without waiting for a reply.
func (t *talkdown) guide() {
	if t.mi < 0.35 {
		t.i.Talk = false
		t.Say(t.p, "", "", "approaching threshold, continue visually")
		return
	}
	if why := t.unsafe(); why != "" {
		t.Missed(t.p, why+", ")
		return
	}
	if t.runwayDecision() || t.now.Before(t.i.TalkAt) {
		return
	}
	var l []string
	for _, s := range []string{t.distance(), t.heading(), courseText(t.off), t.glidepath()} {
		if s != "" {
			l = append(l, s)
		}
	}
	if t.i.Descent == 0 && len(l) == 1 && l[0] == "on course" && t.now.Sub(t.p.LastAt) < config.Approach.OnCourseEvery {
		return // level and on course: a call now and then is enough
	}
	s := strings.Join(l, ", ")
	t.i.TalkAt = t.now.Add(config.Approach.TalkPause + time.Duration(len(phrase.Spoken(s))*62)*time.Millisecond)
	t.p.Greeted = true
	t.Say(t.p, "", "", "%s", s)
}

// unsafe says why the approach must be abandoned, "" if it can go on.
func (t *talkdown) unsafe() string {
	wide := math.Abs(t.off) > 6
	switch {
	case !(t.mi < 3.5 && wide || t.mi < 2 && t.dev < -1 || t.mi < 3.5 && t.dev > 2.5):
		return ""
	case wide:
		return "too far off course"
	case t.dev > 0:
		return "too high"
	}
	return "too low"
}

// runwayDecision clears the aircraft to land when the tower agrees, or sends it around.
// True if a message has been said.
func (t *talkdown) runwayDecision() bool {
	p := t.p
	if p.Phase == model.PhCleared {
		if t.mi < 1.2 && t.RunwayBusy(p) != nil {
			t.Missed(p, "traffic on the runway, ")
			return true
		}
		return false
	}
	if t.mi >= 4 {
		return false
	}
	_, ahead, gap := t.Sequence(p, p.Rwy, t.d)
	if t.RunwayBusy(p) == nil && t.HeadOn(p) == nil && (ahead == nil || gap > config.Approach.ClearGap) {
		p.Phase, p.Pending, p.Touched = model.PhCleared, "", false
		t.Say(p, "", "", "runway %s, %s%s", p.Rwy, t.WindText(), t.ClearText(p))
		t.i.TalkAt = t.now.Add(config.Approach.AfterClearance)
		return true
	}
	if t.mi < 1.5 {
		t.Missed(p, "traffic on the runway, ")
		return true
	}
	return false
}

// distance announces each mile once.
func (t *talkdown) distance() string {
	if n := int(math.Ceil(t.mi)); n < t.i.TalkMi && math.Abs(t.mi-math.Round(t.mi)) < 0.3 && math.Round(t.mi) >= 1 {
		t.i.TalkMi = int(math.Round(t.mi))
		return phrase.Miles(t.d) + " from touchdown"
	}
	return ""
}

// heading brings the aircraft back to the final course and corrects for wind. "" if the
// last heading is still good.
func (t *talkdown) heading() string {
	crs := t.F.RwyHdg(t.p.Rwy)
	wca := 0.0
	if t.WindOK && t.o.GS > 80 {
		wca = math.Asin(geo.Clamp(t.WindKt*math.Sin((t.WindDir+t.F.MagVar-crs)*geo.Rad)/t.o.GS, -0.4, 0.4)) / geo.Rad
	}
	cut := geo.Clamp(-t.off*5, -30, 30)
	n := phrase.Round(geo.Norm360(crs+cut+wca-t.F.MagVar), 1) % 360
	if n == 0 {
		n = 360
	}
	old, _ := strconv.Atoi(t.i.TurnHdg)
	turn := geo.AngDiff(float64(n), float64(old))
	if t.i.TurnHdg == "" {
		turn = geo.AngDiff(crs+cut, t.o.Trk)
	} else if math.Abs(turn) < 3 {
		return ""
	}
	dir := "turn right"
	if turn < 0 {
		dir = "turn left"
	}
	t.i.TurnHdg = fmt.Sprintf("%03d", n)
	return dir + " heading " + t.i.TurnHdg
}

func courseText(off float64) string {
	a := math.Abs(off)
	if a < 0.7 {
		return "on course"
	}
	w := "slightly "
	if a > 2.5 {
		w = "well "
	}
	if off > 0 {
		return w + "right of course"
	}
	return w + "left of course"
}

// glidepath says when to descend, then how well the aircraft follows the glidepath.
func (t *talkdown) glidepath() string {
	if t.i.Descent < 2 {
		return t.descent()
	}
	if !t.i.Dh && t.h < 260 {
		t.i.Dh = true
		return "at decision height"
	}
	return glideText(t.dev)
}

// descent prepares then orders the descent; "" if there is nothing to say yet.
func (t *talkdown) descent() string {
	below := (t.path - t.h) * geo.Ft // still to fly at this level before the glidepath
	toGo := below / math.Tan(-config.Approach.Glide*geo.Rad) * -1
	second := t.o.GS * geo.Kt // distance flown in one second
	switch {
	case toGo > 0 && (t.mi < 4 || t.o.VS < -350 && toGo < config.Approach.DescentSoon):
		t.i.Descent = 2 // already descending below the glidepath
		return ""
	case t.i.Descent == 0 && toGo > config.Approach.DescentWarn+second*6:
		return ""
	case t.i.Descent == 0 && toGo > second*6:
		t.i.Descent = 1
		return "approaching glide path"
	case t.i.Descent == 1 && toGo > second*2:
		return ""
	}
	t.i.Descent = 2
	return "begin descent now"
}

func glideText(dev float64) string {
	switch {
	case dev > 0.7:
		return "well above glide path, increase rate of descent"
	case dev > 0.25:
		return "slightly above glide path"
	case dev < -0.6:
		return "well below glide path, reduce rate of descent"
	case dev < -0.2:
		return "slightly below glide path"
	}
	return "on glide path"
}
