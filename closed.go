package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// Piste fermée : une bombe l'a touchée, une épave ou un véhicule l'occupe, ou le
// joueur l'a fermée dans la fenêtre pour s'entraîner. DCS ne dit rien de l'état
// des pistes : Ogma le déduit de ce qu'il voit.

const (
	shutBomb  = "damage"
	shutWreck = "disabled aircraft"
	shutCar   = "vehicle"
	shutWork  = "repairs"

	repairTime = 45 * time.Minute
)

type Closure struct {
	Why    string
	Until  time.Time // zéro : fin inconnue
	Manual bool
	seen   time.Time // dernier constat, pour une piste occupée
}

var reBomb = regexp.MustCompile(`(?i)bombs?\.|mk[-_ ]?8[1-4]|gbu|fab[-_ ]?\d|kab|betab|durandal|bap[-_ ]?100|samp|jdam|blu-?1`)

func (e *Engine) shut(f *Airfield) *Closure {
	if e.Air == nil {
		return nil
	}
	return e.Air.shut[f]
}

func (e *Engine) closeRwy(f *Airfield, c Closure) {
	if e.Air.shut == nil {
		e.Air.shut = map[*Airfield]*Closure{}
	}
	if old := e.Air.shut[f]; old != nil && (old.Manual && !c.Manual || old.Why == c.Why && c.Until.IsZero()) {
		old.seen = c.seen
		return
	}
	e.Air.shut[f] = &c
}

// bombed ferme la piste touchée par une bombe. pos est dans le repère de f.
func (e *Engine) bombed(pos Vec, f *Airfield) bool {
	hit := false
	lat, lon := f.Geo(pos)
	for _, x := range fields {
		if x.Map != f.Map || math.Abs(x.Lat-lat) > 0.1 || math.Abs(x.Lon-lon) > 0.15 {
			continue
		}
		for _, s := range x.Strips {
			d, c := s.Rel(s.RwyA, s.Local(lat, lon))
			if -d > -10 && -d < s.Length+10 && math.Abs(c) < max(s.half, 20)+8 {
				e.closeRwy(s, Closure{Why: shutBomb, Until: e.Now().Add(repairTime)})
				hit = true
			}
		}
	}
	return hit
}

// closedTick suit les pistes occupées et prévient les pilotes concernés.
func (e *Engine) closedTick() {
	now := e.Now()
	for _, s := range e.F.Strips {
		if t, why := e.stuck(s); t != nil {
			e.closeRwy(s, Closure{Why: why, seen: now})
		}
	}
	for s, c := range e.Air.shut {
		if !c.Until.IsZero() && now.After(c.Until) || c.Until.IsZero() && now.Sub(c.seen) > 15*time.Second {
			delete(e.Air.shut, s)
		}
	}
	c := e.shut(e.F)
	for _, p := range e.Pilots {
		if !p.contacted || p.Rwy == "" || p.Svc != "" && p.Svc != svcTower && p.Svc != svcApproach && p.Svc != svcGround {
			continue
		}
		o := e.track(p)
		if o == nil || heloPad(e.F, o) {
			continue
		}
		if c == nil {
			if p.told["shut"].IsZero() {
				continue
			}
			delete(p.told, "shut")
			switch {
			case p.Phase == phLeft || p.Phase == phEnroute:
			case o.Ground:
				e.say(p, "", p.Rwy, "runway %s open, %s", p.Rwy, e.readyCall(p))
			default:
				e.say(p, "", p.Rwy, "runway %s open, resume approach, %sreport 5 mile final", p.Rwy, e.windText())
			}
			continue
		}
		if now.Sub(p.lastAt) < 3*time.Second {
			continue
		}
		switch p.Phase {
		case phPattern, phCleared, phInbound:
			if o.Ground {
				continue // déjà posé
			}
			l, d := o.Leg(e.F, p.Rwy)
			if l == "final" && d < 3*nm && (p.gaAt.IsZero() || now.Sub(p.gaAt) > 40*time.Second) {
				p.told["shut"] = now
				p.IFR.Talk = false
				e.goAround(p, "runway closed, "+c.Why+" on the runway, ")
				continue
			}
			if p.told["shut"].IsZero() {
				e.closedArr(p, o, c)
			}
		case phTaxi, phHold, phLineup:
			if p.told["shut"].IsZero() {
				e.closedDep(p, o, c)
			}
		case phTakeoff:
			if o.Ground && o.GS < 60 && p.told["shut"].IsZero() {
				p.told["shut"] = now
				p.Phase, p.Pending = phHold, ""
				e.say(p, "hold", p.Rwy, "cancel takeoff, I say again cancel takeoff, runway %s closed, %s on the runway", p.Rwy, c.Why)
			}
		}
	}
}

// stuck cherche ce qui immobilise la piste depuis deux minutes.
func (e *Engine) stuck(s *Airfield) (*Track, string) {
	now := e.Now()
	look := func(t *Track, why string, wait time.Duration) bool {
		x := *t
		x.Pos = s.Local(e.F.Geo(t.Pos))
		x.Ground = true
		if !t.Land && !t.Ground || t.GS > 2 || !x.onRunway(s) {
			t.stuckAt = time.Time{}
			return false
		}
		if t.stuckAt.IsZero() {
			t.stuckAt = now
		}
		return now.Sub(t.stuckAt) > wait
	}
	hold := e.holder()
	for _, t := range e.Tr.List() {
		if t == hold || e.peerIn(t, phLineup, phTakeoff, phRollout) || helo(t.Type) {
			continue
		}
		// Près d'un bout de piste, un avion attend peut-être son départ.
		wait := 2 * time.Minute
		if d, _ := s.Rel(s.RwyA, s.Local(e.F.Geo(t.Pos))); -d < 300 || -d > s.Length-300 {
			wait = 6 * time.Minute
		}
		if look(t, shutWreck, wait) {
			return t, shutWreck
		}
	}
	for _, t := range e.Tr.Ships {
		if t.Land && look(t, shutCar, 30*time.Second) {
			return t, shutCar
		}
	}
	return nil, ""
}

func (c *Closure) text(e *Engine, rwy string) string {
	s := "runway " + rwy + " closed, " + c.Why + " on the runway"
	if c.Why == shutWork {
		s = "runway " + rwy + " closed for repairs"
	}
	if !c.Until.IsZero() {
		if m := int(math.Ceil(c.Until.Sub(e.Now()).Minutes()/5)) * 5; m > 0 {
			return s + fmt.Sprintf(", expect %d minutes", m)
		}
	}
	return s + ", duration unknown"
}

// other cherche une autre piste ouverte du même terrain.
func (e *Engine) openStrip() *Airfield {
	for _, s := range e.F.Strips {
		if s != e.F && e.shut(s) == nil && s.Length > 1000 {
			return s
		}
	}
	return nil
}

func (e *Engine) closedArr(p *Pilot, o *Track, c *Closure) {
	was, why := p.Rwy, ""
	if was == "" {
		was, _ = e.Runways()
	}
	why = c.text(e, was)
	p.stopIFR(true)
	p.Pending, p.Vector, p.via = "", false, ""
	if s := e.openStrip(); s != nil && !strings.EqualFold(e.Force, was) {
		e.setStrip(s)
		p.Rwy, _ = e.Runways()
		p.Phase = phInbound
		e.say(p, "join", p.Rwy, "%s, expect runway %s, report ready to join", why, p.Rwy)
		return
	}
	p.Rwy, p.Phase = was, phInbound
	p.told["shut"] = e.Now()
	f, _ := e.divert(o, e.F.main())
	v := e.fieldPos(f).Sub(o.Pos)
	e.say(p, "", was, "%s, alternate %s, heading %s, %s, say intentions, hold or divert", why, f.Name, e.mag(v.Hdg()), miles(v.Len()))
}

func (e *Engine) closedDep(p *Pilot, o *Track, c *Closure) {
	was := p.Rwy
	if was == "" {
		_, was = e.Runways()
	}
	why := c.text(e, was)
	if s := e.openStrip(); s != nil && !strings.EqualFold(e.Force, was) {
		e.setStrip(s)
		_, p.Rwy = e.Runways()
		p.Phase, p.Pending = phTaxi, ""
		e.say(p, "taxi", p.Rwy, "%s, new departure runway %s, taxi to %s", why, p.Rwy, e.taxiRoute(p))
		return
	}
	p.Rwy, p.Pending = was, ""
	p.told["shut"] = e.Now()
	if p.Phase == phLineup || o != nil && o.onRunway(e.F) {
		p.Phase = phHold
		e.say(p, "", "", "%s, vacate the runway, hold position when clear", why)
		return
	}
	if p.Phase == phTaxi || p.Phase == phHold {
		p.Phase = phHold
		e.say(p, "", "", "%s, hold position, I will call you", why)
		return
	}
	e.say(p, "", "", "%s, remain on stand, I will call you", why)
}

// reWaiting : « hold », réponse à « say intentions, hold or divert ».
var reWaiting = regexp.MustCompile(`^(?:roger |okay |ok )?(?:we |i |we'?ll |i'?ll |we are |i am |i'm |will |can |going to |prefer to )*(?:hold|holding|wait|waiting|orbit|orbiting|stand by|standing by)(?: (?:here|present position|for now|overhead|for runway|please))?$`)

// waits : le pilote choisit d'attendre la réouverture de la piste.
func (e *Engine) waits(p *Pilot, q Parsed) bool {
	o := e.track(p)
	if o == nil || o.Ground || p.told["shut"].IsZero() || e.shut(e.F) == nil || q.Intent != "standby" && !reWaiting.MatchString(q.Norm) {
		return false
	}
	p.Phase, p.misses = phInbound, 0
	e.say(p, "", "", "roger, hold clear of runway %s, I will call you", p.Rwy)
	return true
}

// closed passe avant une demande de piste : vrai si la fermeture y répond.
func (e *Engine) closed(p *Pilot, q Parsed, o *Track) bool {
	c := e.shut(e.F)
	if c == nil || heloPad(e.F, o) || o != nil && helo(o.Type) {
		return false
	}
	ground := o != nil && o.Ground
	switch q.Intent {
	case "startup", "taxi", "ready", "takeoff", "lineup", "circuits":
		if o != nil && !ground && q.Intent != "circuits" {
			return false
		}
		if ground || o == nil {
			if p.Rwy == "" {
				_, p.Rwy = e.Runways()
			}
			if q.Intent == "ready" || q.Intent == "takeoff" || q.Intent == "lineup" {
				p.Phase = phHold
			}
			e.closedDep(p, o, c)
			return true
		}
		e.closedArr(p, o, c)
	case "inbound", "vectors", "ifr", "landing", "final", "base", "downwind", "overhead", "initial", "break":
		if o == nil || ground {
			return false
		}
		if q.Intent == "ifr" && p.Phase != phInbound && p.Phase != phPattern && p.Phase != phCleared && p.Phase != phNew {
			return false
		}
		if l, d := o.Leg(e.F, p.Rwy); p.Rwy != "" && l == "final" && d < 3*nm {
			p.told["shut"] = e.Now()
			e.goAround(p, "runway closed, "+c.Why+" on the runway, ")
			return true
		}
		e.closedArr(p, o, c)
	default:
		return false
	}
	return true
}

// toggleRwy ferme ou rouvre la piste depuis la fenêtre.
func (e *Engine) toggleRwy() {
	if e.shut(e.F) != nil {
		delete(e.Air.shut, e.F)
		return
	}
	e.closeRwy(e.F, Closure{Why: shutWork, Until: e.Now().Add(repairTime), Manual: true})
}

func (e *Engine) closedAtis() string {
	s := ""
	for _, x := range e.F.Strips {
		if c := e.shut(x); c != nil {
			s += ". Runway " + x.RwyA + " " + x.RwyB + " closed"
		}
	}
	return s
}

var shutFrench = map[string]string{shutBomb: "touchée par une bombe", shutWreck: "avion immobilisé", shutCar: "véhicule sur la piste", shutWork: "travaux", shutMayday: "avion en détresse", shutTrash: "débris sur la piste"}

func (e *Engine) shutView() string {
	c := e.shut(e.F)
	if c == nil {
		return ""
	}
	s := "Piste " + e.F.RwyA + "/" + e.F.RwyB + " fermée : " + shutFrench[c.Why]
	if !c.Until.IsZero() {
		s += fmt.Sprintf(", encore %d min", int(math.Ceil(c.Until.Sub(e.Now()).Minutes())))
	}
	if e.Air.sur.strip == e.F && e.Air.sur.why == c.Why {
		s += ". Imprévu d'Ogma"
	}
	return s + "."
}
