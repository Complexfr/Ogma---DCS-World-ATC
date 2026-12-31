package atc

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/traffic"
)

var reStrike = regexp.MustCompile(`\bbird ?strike\b|\b(hit|struck|ingested) (a |some |several )?birds?\b`)

// Aircraft without an arresting hook, among those in DCS.
var reNoHook = regexp.MustCompile(`(?i)^(a-?10|av-?8|mig|su-(17|24|25|27|30|34)|j-11|l-39|jf-17|c-101|mb-339|yak|tf-51|p-51|p-47|spitfire|bf-|fw-|mosquito|i-16|c-130|ka-|mi-|uh-|ah-|sa342|oh-?58|ch-47)`)

// procs handles special requests. True if the message is handled.
func (e *Engine) procs(p *model.Pilot, q nlu.Parsed, o *traffic.Track) bool {
	ground := o != nil && o.Ground
	switch q.Intent {
	case "hung":
		e.hung(p, q, o)
	case "dearmed":
		if p.Hung == "" {
			e.Say(p, "", "", "roger")
			return true
		}
		p.Hung = ""
		p.Phase = model.PhNew
		e.Say(p, "taxi", "", "roger, taxi to parking%s, good day", e.Ground.ParkRoute(p))
		p.LastRwy = ""
	case "cable":
		e.cable(p, q, o)
	case "bird":
		if reStrike.MatchString(q.Norm) {
			q.Intent, q.Norm = "fault", "bird"
			e.fault(p, q, o)
			e.Air.Bird(e.State, "severe")
			return true
		}
		lvl := "moderate"
		if nlu.RegexpHas(`\b(large|big|huge|many|lots|hundreds|heavy|severe)\b`, q.Norm) {
			lvl = "severe"
		}
		if q.Request && !nlu.RegexpHas(`\b(report|flock|seen?|over|near|on)\b`, q.Norm) || nlu.RegexpHas(`\bbird (condition|status|activity)( please)?$`, q.Norm) {
			if s := e.Air.Birds(e.State); s != "" {
				e.Say(p, "", "", "%s", s)
			} else {
				e.Say(p, "", "", "bird condition low, no bird activity reported")
			}
			return true
		}
		e.Air.Bird(e.State, lvl)
		e.Say(p, "", "", "roger, thank you, bird condition %s, traffic will be advised", lvl)
	case "pirep":
		e.pirep(p, q)
	case "nordo":
		e.wantNordo(p, o)
	case "vacated":
		if p.Hung == "" || !ground || o.OnRunway(e.F) {
			return false
		}
		p.Phase, p.Pending = model.PhRollout, ""
		if p.Hung == "live" {
			e.Say(p, "", "", "taxi to the isolated parking, follow the marshaller, point the nose away from other aircraft, report dearm complete")
			return true
		}
		e.Say(p, "", "", "hold in the dearm area at the end of the runway, dearm crew on the way, report dearm complete")
	default:
		return false
	}
	return true
}

// ---- Hung ordnance -----------------------------------------------------------

// hung: straight-in approach, staying clear of populated areas, then de-arming
// away from other aircraft. Live ordnance is an emergency.
func (e *Engine) hung(p *model.Pilot, q nlu.Parsed, o *traffic.Track) {
	kind := "live"
	if nlu.RegexpHas(`\b(inert|practice|training|dummy|bdu|blue)\b`, q.Norm) {
		kind = "inert"
	}
	p.Hung = kind
	if o != nil && o.Ground {
		e.Say(p, "", "", "roger hung ordnance, hold position, master arm safe, point the nose away from other aircraft, dearm crew on the way, report dearm complete")
		return
	}
	p.Kind, p.Overhead, p.Circuits, p.Vector = "stop", false, false, false
	p.StopIFR(true)
	e.SetArr(p, q)
	p.Phase, p.Via = model.PhPattern, ""
	e.Say(p, "join", p.Rwy, "roger hung ordnance, master arm safe, straight-in approach runway %s, avoid overflight of populated areas, no overhead break, %semergency services standing by, report 5 mile final", p.Rwy, e.WindText())
}

// ---- Arresting cables ----------------------------------------------------------

// cable: taking the cable on landing, or at the runway end with brakes failed.
func (e *Engine) cable(p *model.Pilot, q nlu.Parsed, o *traffic.Track) {
	n := q.Norm
	short := e.F.Length < 1800
	switch {
	case o != nil && o.Ground && nlu.RegexpHas(`\bcable\b.*\bcable\b`, n):
		if short {
			e.Say(p, "", "", "negative cable at this field, use the full length, emergency services on the way")
			return
		}
		p.Cable = true
		e.Say(p, "", "", "departure end cable indicates up, hook down")
	case o != nil && o.Ground && nlu.RegexpHas(`\b(clear|cleared|off|out|released|unhooked|hook up)\b`, n):
		p.Cable = false
		e.Say(p, "", "", "roger, cable resetting, vacate the runway when able, report runway vacated")
	case o != nil && o.Ground && (p.Cable || o.OnRunway(e.F) && p.Phase != model.PhLineup && p.Phase != model.PhTakeoff):
		p.Cable = true
		e.Say(p, "", "", "roger, hold position, throttle idle, runway closed, recovery crew on the way, report clear of the cable")
	case o != nil && o.Ground:
		e.Say(p, "", "", "%s", e.CableText())
	case short:
		e.Say(p, "", "", "negative cable at this field, say if you want to divert")
	case o != nil && reNoHook.MatchString(o.Type):
		e.Say(p, "", "", "your type has no hook, full length runway available, emergency services standing by")
	case p.Cable && nlu.RegexpHas(`\bhook\b.*\bdown\b`, n):
		if p.Phase == model.PhCleared || p.Phase == model.PhPattern && e.nearFinal(p, o) {
			e.Runway.Landing(p, false)
			return
		}
		e.Say(p, "", "", "roger hook down, %s, report final", e.CableText())
	default:
		p.Kind, p.Overhead, p.Circuits, p.Cable = "stop", false, false, true
		e.SetArr(p, q)
		p.Phase = model.PhPattern
		e.Say(p, "join", p.Rwy, "arrested landing approved, straight-in approach runway %s, %s, %semergency services standing by, report final with hook down", p.Rwy, e.CableText(), e.WindText())
	}
}

func (e *Engine) nearFinal(p *model.Pilot, o *traffic.Track) bool {
	if o == nil {
		return false
	}
	l, d := o.Leg(e.F, p.Rwy)
	return l == "final" && d < 6*geo.Nm
}

var (
	rePirepAlt = regexp.MustCompile(`\b(?:flight level (\d{2,3})|angels (\d{1,2})|(\d{1,2}) thousand(?: (\d) hundred)?|(\d{3,5}) ?(?:feet|ft)?)\b`)
	reSeverity = regexp.MustCompile(`\b(light|moderate|severe|extreme)\b`)
	reBraking  = regexp.MustCompile(`\b(good to medium|medium to poor|good|medium|fair|poor|nil)\b`)
)

func pirepAlt(n string) string {
	m := rePirepAlt.FindStringSubmatch(n)
	if m == nil {
		return ""
	}
	v := 0
	switch {
	case m[1] != "":
		return "flight level " + m[1]
	case m[2] != "":
		fmt.Sscan(m[2], &v)
		v *= 1000
	case m[3] != "":
		h := 0
		fmt.Sscan(m[3], &v)
		fmt.Sscan(m[4], &h)
		v = v*1000 + h*100
	default:
		fmt.Sscan(m[5], &v)
	}
	if v < 100 || v > 60000 {
		return ""
	}
	return fmt.Sprintf("%d feet", v)
}

// pirep keeps a report and repeats it in the ATIS.
func (e *Engine) pirep(p *model.Pilot, q nlu.Parsed) {
	n := q.Norm
	if nlu.RegexpHas(`\b(any|latest|request|say)\b`, n) && !reSeverity.MatchString(n) && !reBraking.MatchString(n) {
		s := model.Trim(strings.TrimPrefix(e.Air.AtisText(e.State), ". "))
		if s == "" {
			e.Say(p, "", "", "no pilot report available")
			return
		}
		e.Say(p, "", "", "%s", strings.NewReplacer(". Pilot report,", ",", ". Bird", ", bird").Replace(strings.ToLower(s[:1])+s[1:]))
		return
	}
	at := pirepAlt(n)
	in := func(s string) string {
		if at == "" {
			return s
		}
		return s + " at " + at
	}
	sev := reSeverity.FindString(n)
	if sev == "" {
		sev = "moderate"
	}
	kind, text := "", ""
	switch {
	case strings.Contains(n, "turbul"):
		kind, text = "turb", in(sev+" turbulence")
	case strings.Contains(n, "icing"):
		if sev == "extreme" {
			sev = "severe"
		}
		kind, text = "ice", in(sev+" icing")
	case strings.Contains(n, "shear"):
		kind, text = "shear", in("wind shear")
		if at == "" {
			text = "wind shear on final"
		}
	case nlu.RegexpHas(`\bbr(aking|eaking|eak in) action\b`, n):
		b := strings.Replace(reBraking.FindString(n), "fair", "medium", 1)
		if b == "" {
			e.Say(p, "", "", "say braking action, good, medium or poor")
			return
		}
		kind, text = "brake", "braking action "+b
	case strings.Contains(n, "top"):
		if at != "" {
			kind, text = "top", "cloud tops "+at
		}
	case strings.Contains(n, "base"):
		if at != "" {
			kind, text = "base", "cloud base "+at
		}
	}
	if kind == "" {
		e.Say(p, "", "", "pass your pilot report, turbulence, icing, cloud, wind shear or braking action")
		return
	}
	e.Air.Add(e.State, kind, text)
	e.Say(p, "", "", "%s, thank you, traffic will be advised", text)
}

// ---- No radio -------------------------------------------------------------------

// Tower light signals (ICAO Annex 2).
var lights = map[string]map[string][2]string{
	"air": {
		"land":   {"vert fixe", "autorisé à atterrir"},
		"wait":   {"rouge fixe", "cède le passage et reste en circuit"},
		"return": {"éclats verts", "reviens te poser, attends le vert fixe"},
		"no":     {"éclats rouges", "terrain dangereux, n'atterris pas"},
	},
	"ground": {
		"taxi": {"éclats verts", "autorisé à rouler"},
		"go":   {"vert fixe", "autorisé à décoller"},
		"stop": {"rouge fixe", "arrête-toi"},
		"off":  {"éclats rouges", "dégage la piste"},
		"back": {"éclats blancs", "retourne au parking"},
	},
}

func (e *Engine) light(p *model.Pilot, where, what string) {
	if p.Signal == where+what {
		return
	}
	p.Signal = where + what
	if l := lights[where][what]; e.Light != nil {
		e.Light(l[0], l[1])
	}
}

// wantNordo: departure or return without radio requested in advance.
func (e *Engine) wantNordo(p *model.Pilot, o *traffic.Track) {
	if o == nil {
		e.Say(p, "", "", "unable, no radar contact")
		return
	}
	arr, dep := e.Runways()
	p.StopIFR(true)
	p.Nordo, p.Signal, p.Pending, p.Vector, p.Overhead = true, "", "", false, false
	if o.Ground {
		p.Rwy = dep
		e.Say(p, "", "", "no radio departure approved, runway %s, watch the tower for light signals", dep)
		return
	}
	p.Rwy = arr
	e.Say(p, "", "", "no radio arrival approved, join the circuit runway %s, rock your wings on downwind, watch the tower for light signals", arr)
}

// nordoTick has the tower follow an aircraft without radio, using light signals.
// True if normal monitoring must say nothing.
func (e *Engine) nordoTick(p *model.Pilot, o *traffic.Track) bool {
	if !p.Nordo {
		return false
	}
	if p.Rwy == "" {
		p.Rwy, _ = e.Runways()
	}
	switch {
	case o.Ground:
		e.nordoGround(p, o)
	case p.NordoAir:
		e.nordoFlight(p, o)
	case o.Agl(e.F) > 300:
		p.NordoAir, p.Signal, p.Phase = true, "", model.PhDep
		p.NordoOut = false
	}
	return true
}

// nordoGround gives the light signals on the ground.
func (e *Engine) nordoGround(p *model.Pilot, o *traffic.Track) {
	switch on := o.OnRunway(e.F); {
	case p.NordoAir: // back
		if on {
			if o.GS < 25 {
				e.light(p, "ground", "off")
			}
			return
		}
		e.light(p, "ground", "back")
		p.Nordo, p.NordoAir, p.Phase = false, false, model.PhNew
	case on && o.GS > 40:
		p.Phase = model.PhTakeoff
	case on || o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() < 150:
		if why, _ := e.Runway.TakeoffBlock(p, p.Rwy); why != "" {
			e.light(p, "ground", "stop")
		} else {
			p.Phase = model.PhTakeoff
			e.light(p, "ground", "go")
		}
	default:
		p.Phase = model.PhTaxi
		e.light(p, "ground", "taxi")
	}
}

// nordoFlight gives the light signals to an aircraft that comes back to land.
func (e *Engine) nordoFlight(p *model.Pilot, o *traffic.Track) {
	away := o.Pos.Sub(e.F.Center()).Len()
	if away > 8*geo.Nm {
		p.NordoOut = true
	}
	leg, d := o.Leg(e.F, p.Rwy)
	switch {
	case away > 6*geo.Nm || !p.NordoOut && leg != "downwind" && leg != "base" && leg != "final":
	case leg == "final" && d < 5*geo.Nm:
		if e.RunwayBusy(p) != nil || e.HeadOn(p) != nil {
			p.Phase = model.PhPattern
			e.light(p, "air", "wait")
			return
		}
		p.Phase = model.PhCleared
		e.light(p, "air", "land")
	case p.Signal == "" || p.Signal == "airwait":
		p.Phase = model.PhPattern
		e.light(p, "air", "return")
	}
}

// rocked detects wing rocking: three clear reversals in six seconds.
func (e *Engine) SetBank(b float64) {
	now := e.Now()
	if e.banks = append(e.banks, bankAt{now, b}); len(e.banks) > 40 {
		e.banks = e.banks[1:]
	}
	flips, side := 0, 0.0
	for _, x := range e.banks {
		if now.Sub(x.t) > 7*time.Second || math.Abs(x.b) < 15 {
			continue
		}
		if s := math.Copysign(1, x.b); s != side {
			flips, side = flips+1, s
		}
	}
	p, o := e.Pilots["own"], e.Tr.Own
	if flips < 4 || p == nil || o == nil || p.Nordo || o.Ground || o.Agl(e.F) > 3000 || o.Pos.Sub(e.F.Center()).Len() > 5*geo.Nm || !p.TalkAt.IsZero() && now.Sub(p.TalkAt) < 5*time.Minute {
		return
	}
	p.Rwy, _ = e.Runways()
	p.Nordo, p.NordoAir, p.NordoOut, p.Signal, p.Contacted, p.Phase = true, true, true, "", true, model.PhPattern
}

type bankAt struct {
	t time.Time
	b float64
}
