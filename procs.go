package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// Procédures particulières : brins d'arrêt à terre, munition coincée, vol sans
// radio, oiseaux et comptes rendus des pilotes.

var procRules = []rule{
	rl("hung", 1.25, `\b(hung|hang|hanging|stuck|unexpended) (?:practice |live |inert |training |dummy )?(ordnance|ordinance|stores?|bombs?|missiles?|rockets?|guns?|weapons?|munitions?|mavericks?)\b|\b(bomb|missile|rocket|weapon|store)s? (is |are )?(hung|stuck|did not release|failed to release)\b|\bhung (up )?(on )?(left|right|station)\b|\b(gun|cannon) (is )?jammed\b`),
	rl("dearmed", 1.25, `\bde ?arm\w* (is )?(complete|completed|done|finished)\b|\b(ordnance|weapons?|aircraft|jet) (is |are )?(now )?(safed|secured?|pinned)\b|\bpins? (are )?in\b`),
	rl("cable", 1.24, `\b(arrest\w*|cable|hook|barrier|trap) ?(engagement|landing|approach|gear|down|is down|recovery)?\b`),
	rl("bird", 1.22, `\b(flocks?|birds?|geese|seagulls?|vultures?)\b`),
	rl("pirep", 1.22, `\b(pilots? reports?|pireps?|pie rep)\b|\b(turbulence|turbulent|icing|wind ?shear|br(aking|eaking|eak in) action|cloud (base|bases|tops?)|(bases|tops) (at|are))\b`),
	rl("nordo", 1.24, `\b(no radio|nordo|radio out|without radio|comm? out|zip lip|light (gun )?signals?)\b`),
}

func init() { rules = append(procRules, rules...) }

var reStrike = regexp.MustCompile(`\bbird ?strike\b|\b(hit|struck|ingested) (a |some |several )?birds?\b`)

// Avions sans crosse d'arrêt, parmi ceux de DCS.
var reNoHook = regexp.MustCompile(`(?i)^(a-?10|av-?8|mig|su-(17|24|25|27|30|34)|j-11|l-39|jf-17|c-101|mb-339|yak|tf-51|p-51|p-47|spitfire|bf-|fw-|mosquito|i-16|c-130|ka-|mi-|uh-|ah-|sa342|oh-?58|ch-47)`)

// procs traite les demandes particulières. Vrai si le message est traité.
func (e *Engine) procs(p *Pilot, q Parsed, o *Track) bool {
	ground := o != nil && o.Ground
	switch q.Intent {
	case "hung":
		e.hung(p, q, o)
	case "dearmed":
		if p.hung == "" {
			e.say(p, "", "", "roger")
			return true
		}
		p.hung = ""
		p.Phase = phNew
		e.say(p, "taxi", "", "roger, taxi to parking%s, good day", e.parkRoute(p))
		p.lastRwy = ""
	case "cable":
		e.cable(p, q, o)
	case "bird":
		if reStrike.MatchString(q.Norm) {
			q.Intent, q.Norm = "fault", "bird"
			e.fault(p, q, o)
			e.Air.bird(e, "severe")
			return true
		}
		lvl := "moderate"
		if regexpHas(`\b(large|big|huge|many|lots|hundreds|heavy|severe)\b`, q.Norm) {
			lvl = "severe"
		}
		if q.Request && !regexpHas(`\b(report|flock|seen?|over|near|on)\b`, q.Norm) || regexpHas(`\bbird (condition|status|activity)( please)?$`, q.Norm) {
			if s := e.Air.birds(e); s != "" {
				e.say(p, "", "", "%s", s)
			} else {
				e.say(p, "", "", "bird condition low, no bird activity reported")
			}
			return true
		}
		e.Air.bird(e, lvl)
		e.say(p, "", "", "roger, thank you, bird condition %s, traffic will be advised", lvl)
	case "pirep":
		e.pirep(p, q)
	case "nordo":
		e.wantNordo(p, o)
	case "vacated":
		if p.hung == "" || !ground || o.onRunway(e.F) {
			return false
		}
		p.Phase, p.Pending = phRollout, ""
		if p.hung == "live" {
			e.say(p, "", "", "taxi to the isolated parking, follow the marshaller, point the nose away from other aircraft, report dearm complete")
			return true
		}
		e.say(p, "", "", "hold in the dearm area at the end of the runway, dearm crew on the way, report dearm complete")
	default:
		return false
	}
	return true
}

func regexpHas(re, s string) bool { return regexp.MustCompile(re).MatchString(s) }

// ---- Munition coincée --------------------------------------------------------

// hung : approche directe, en restant à l'écart des zones habitées, puis
// désarmement à l'écart des autres avions. Une munition réelle est une urgence.
func (e *Engine) hung(p *Pilot, q Parsed, o *Track) {
	kind := "live"
	if regexpHas(`\b(inert|practice|training|dummy|bdu|blue)\b`, q.Norm) {
		kind = "inert"
	}
	p.hung = kind
	if o != nil && o.Ground {
		e.say(p, "", "", "roger hung ordnance, hold position, master arm safe, point the nose away from other aircraft, dearm crew on the way, report dearm complete")
		return
	}
	p.Kind, p.Overhead, p.Circuits, p.Vector = "stop", false, false, false
	p.stopIFR(true)
	e.setArr(p, q)
	p.Phase, p.via = phPattern, ""
	e.say(p, "join", p.Rwy, "roger hung ordnance, master arm safe, straight-in approach runway %s, avoid overflight of populated areas, no overhead break, %semergency services standing by, report 5 mile final", p.Rwy, e.windText())
}

// ---- Brins d'arrêt -------------------------------------------------------------

// cable : prise de brin à l'atterrissage, ou au bout de piste freins perdus.
func (e *Engine) cable(p *Pilot, q Parsed, o *Track) {
	n := q.Norm
	short := e.F.Length < 1800
	switch {
	case o != nil && o.Ground && regexpHas(`\bcable\b.*\bcable\b`, n):
		if short {
			e.say(p, "", "", "negative cable at this field, use the full length, emergency services on the way")
			return
		}
		p.cable = true
		e.say(p, "", "", "departure end cable indicates up, hook down")
	case o != nil && o.Ground && regexpHas(`\b(clear|cleared|off|out|released|unhooked|hook up)\b`, n):
		p.cable = false
		e.say(p, "", "", "roger, cable resetting, vacate the runway when able, report runway vacated")
	case o != nil && o.Ground && (p.cable || o.onRunway(e.F) && p.Phase != phLineup && p.Phase != phTakeoff):
		p.cable = true
		e.say(p, "", "", "roger, hold position, throttle idle, runway closed, recovery crew on the way, report clear of the cable")
	case o != nil && o.Ground:
		e.say(p, "", "", "%s", e.cableText())
	case short:
		e.say(p, "", "", "negative cable at this field, say if you want to divert")
	case o != nil && reNoHook.MatchString(o.Type):
		e.say(p, "", "", "your type has no hook, full length runway available, emergency services standing by")
	case p.cable && regexpHas(`\bhook\b.*\bdown\b`, n):
		if p.Phase == phCleared || p.Phase == phPattern && e.nearFinal(p, o) {
			e.landing(p, false)
			return
		}
		e.say(p, "", "", "roger hook down, %s, report final", e.cableText())
	default:
		p.Kind, p.Overhead, p.Circuits, p.cable = "stop", false, false, true
		e.setArr(p, q)
		p.Phase = phPattern
		e.say(p, "join", p.Rwy, "arrested landing approved, straight-in approach runway %s, %s, %semergency services standing by, report final with hook down", p.Rwy, e.cableText(), e.windText())
	}
}

func (e *Engine) nearFinal(p *Pilot, o *Track) bool {
	if o == nil {
		return false
	}
	l, d := o.Leg(e.F, p.Rwy)
	return l == "final" && d < 6*nm
}

func (e *Engine) cableText() string {
	if e.F.Length < 1800 {
		return "no cable at this field"
	}
	return "approach end cable indicates up"
}

// ---- Oiseaux et comptes rendus ---------------------------------------------------

const airLife = 45 * time.Minute

type airNote struct {
	f    *Airfield
	at   time.Time
	text string
	kind string
}

// AirReports garde ce que les pilotes signalent ; tous les moteurs le partagent.
type AirReports struct {
	l      []airNote
	raid   *Raid
	shut   map[*Airfield]*Closure // pistes fermées
	sur    surprise               // imprévu en cours
	shifts map[string]*shift      // relèves, par poste
	held   map[string]bool        // positions tenues par une personne
}

func (r *AirReports) add(e *Engine, kind, text string) {
	var l []airNote
	for _, x := range r.l {
		if x.kind != kind || x.f.main() != e.F.main() {
			l = append(l, x)
		}
	}
	if r.l = append(l, airNote{e.F.main(), e.Now(), text, kind}); len(r.l) > 40 {
		r.l = r.l[1:]
	}
}

func (r *AirReports) fresh(e *Engine) (l []airNote) {
	for _, x := range r.l {
		if x.f.main() == e.F.main() && e.Now().Sub(x.at) < airLife {
			l = append(l, x)
		}
	}
	return
}

func (r *AirReports) bird(e *Engine, level string) {
	r.add(e, "bird", "bird condition "+level+", bird activity reported near the airfield")
}

func (r *AirReports) birds(e *Engine) string {
	for _, x := range r.fresh(e) {
		if x.kind == "bird" {
			return x.text
		}
	}
	return ""
}

// atisText : une phrase par compte rendu encore valable.
func (r *AirReports) atisText(e *Engine) string {
	s := ""
	for _, x := range r.fresh(e) {
		if x.kind != "bird" {
			s += ". Pilot report, " + x.text
		} else {
			s += ". " + strings.ToUpper(x.text[:1]) + x.text[1:]
		}
	}
	return s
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

// pirep retient un compte rendu et le répète dans l'ATIS.
func (e *Engine) pirep(p *Pilot, q Parsed) {
	n := q.Norm
	if regexpHas(`\b(any|latest|request|say)\b`, n) && !reSeverity.MatchString(n) && !reBraking.MatchString(n) {
		s := trim(strings.TrimPrefix(e.Air.atisText(e), ". "))
		if s == "" {
			e.say(p, "", "", "no pilot report available")
			return
		}
		e.say(p, "", "", "%s", strings.NewReplacer(". Pilot report,", ",", ". Bird", ", bird").Replace(strings.ToLower(s[:1])+s[1:]))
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
	case regexpHas(`\bbr(aking|eaking|eak in) action\b`, n):
		b := strings.Replace(reBraking.FindString(n), "fair", "medium", 1)
		if b == "" {
			e.say(p, "", "", "say braking action, good, medium or poor")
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
		e.say(p, "", "", "pass your pilot report, turbulence, icing, cloud, wind shear or braking action")
		return
	}
	e.Air.add(e, kind, text)
	e.say(p, "", "", "%s, thank you, traffic will be advised", text)
}

// ---- Sans radio -----------------------------------------------------------------

// Signaux lumineux de la tour (OACI, annexe 2).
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

func (e *Engine) light(p *Pilot, where, what string) {
	if p.signal == where+what {
		return
	}
	p.signal = where + what
	if l := lights[where][what]; e.Light != nil {
		e.Light(l[0], l[1])
	}
}

// wantNordo : départ ou retour sans radio demandé d'avance.
func (e *Engine) wantNordo(p *Pilot, o *Track) {
	if o == nil {
		e.say(p, "", "", "unable, no radar contact")
		return
	}
	arr, dep := e.Runways()
	p.stopIFR(true)
	p.Nordo, p.signal, p.Pending, p.Vector, p.Overhead = true, "", "", false, false
	if o.Ground {
		p.Rwy = dep
		e.say(p, "", "", "no radio departure approved, runway %s, watch the tower for light signals", dep)
		return
	}
	p.Rwy = arr
	e.say(p, "", "", "no radio arrival approved, join the circuit runway %s, rock your wings on downwind, watch the tower for light signals", arr)
}

// nordoTick fait suivre à la tour un avion sans radio, par signaux lumineux.
// Vrai si la surveillance normale ne doit rien dire.
func (e *Engine) nordoTick(p *Pilot, o *Track) bool {
	if !p.Nordo {
		return false
	}
	away := o.Pos.Sub(e.F.Center()).Len()
	if p.Rwy == "" {
		p.Rwy, _ = e.Runways()
	}
	if o.Ground {
		switch on := o.onRunway(e.F); {
		case p.nordoAir: // de retour
			if on {
				if o.GS < 25 {
					e.light(p, "ground", "off")
				}
				return true
			}
			e.light(p, "ground", "back")
			p.Nordo, p.nordoAir, p.Phase = false, false, phNew
		case on && o.GS > 40:
			p.Phase = phTakeoff
		case on || o.Pos.Sub(e.holdPos(p, p.Rwy)).Len() < 150:
			if why, _ := e.takeoffBlock(p, p.Rwy); why != "" {
				e.light(p, "ground", "stop")
			} else {
				p.Phase = phTakeoff
				e.light(p, "ground", "go")
			}
		default:
			p.Phase = phTaxi
			e.light(p, "ground", "taxi")
		}
		return true
	}
	if !p.nordoAir {
		if o.agl(e.F) > 300 {
			p.nordoAir, p.signal, p.Phase = true, "", phDep
			p.nordoOut = false
		}
		return true
	}
	if away > 8*nm {
		p.nordoOut = true
	}
	leg, d := o.Leg(e.F, p.Rwy)
	switch {
	case away > 6*nm || !p.nordoOut && leg != "downwind" && leg != "base" && leg != "final":
	case leg == "final" && d < 5*nm:
		if e.runwayBusy(p) != nil || e.headOn(p) != nil {
			p.Phase = phPattern
			e.light(p, "air", "wait")
			return true
		}
		p.Phase = phCleared
		e.light(p, "air", "land")
	case p.signal == "" || p.signal == "airwait":
		p.Phase = phPattern
		e.light(p, "air", "return")
	}
	return true
}

// rocked repère un battement d'ailes : trois inversions franches en six secondes.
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
	if flips < 4 || p == nil || o == nil || p.Nordo || o.Ground || o.agl(e.F) > 3000 || o.Pos.Sub(e.F.Center()).Len() > 5*nm || !p.talkAt.IsZero() && now.Sub(p.talkAt) < 5*time.Minute {
		return
	}
	p.Rwy, _ = e.Runways()
	p.Nordo, p.nordoAir, p.nordoOut, p.signal, p.contacted, p.Phase = true, true, true, "", true, phPattern
}

type bankAt struct {
	t time.Time
	b float64
}
