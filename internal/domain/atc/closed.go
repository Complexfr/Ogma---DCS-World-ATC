package atc

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Closed runway: a bomb hit it, a wreck or a vehicle is on it, or the player
// closed it in the window for practice. DCS says nothing about runway condition:
// Ogma infers it from what it sees.

const (
	shutBomb  = "damage"
	shutWreck = "disabled aircraft"
	shutCar   = "vehicle"
	shutWork  = "repairs"

	repairTime = 45 * time.Minute
)

type Closure struct {
	Why    string
	Until  time.Time // zero: end unknown
	Manual bool
	seen   time.Time // last observation, for an occupied runway
}

var ReBomb = regexp.MustCompile(`(?i)bombs?\.|mk[-_ ]?8[1-4]|gbu|fab[-_ ]?\d|kab|betab|durandal|bap[-_ ]?100|samp|jdam|blu-?1`)

func (e *Engine) Shut(f *geo.Airfield) *Closure {
	if e.Air == nil {
		return nil
	}
	return e.Air.shut[f]
}

func (e *Engine) closeRwy(f *geo.Airfield, c Closure) {
	if e.Air.shut == nil {
		e.Air.shut = map[*geo.Airfield]*Closure{}
	}
	if old := e.Air.shut[f]; old != nil && (old.Manual && !c.Manual || old.Why == c.Why && c.Until.IsZero()) {
		old.seen = c.seen
		return
	}
	e.Air.shut[f] = &c
}

// Bombed closes the runway hit by a bomb. pos is in f's frame.
func (e *Engine) Bombed(pos geo.Vec, f *geo.Airfield) bool {
	hit := false
	lat, lon := f.Geo(pos)
	for _, x := range geo.Fields {
		if x.Map != f.Map || math.Abs(x.Lat-lat) > 0.1 || math.Abs(x.Lon-lon) > 0.15 {
			continue
		}
		for _, s := range x.Strips {
			d, c := s.Rel(s.RwyA, s.Local(lat, lon))
			if -d > -10 && -d < s.Length+10 && math.Abs(c) < max(s.Half, 20)+8 {
				e.closeRwy(s, Closure{Why: shutBomb, Until: e.Now().Add(repairTime)})
				hit = true
			}
		}
	}
	return hit
}

// closedTick tracks occupied runways and warns the pilots concerned.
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
	c := e.Shut(e.F)
	for _, p := range e.Pilots {
		if !p.Contacted || p.Rwy == "" || p.Svc != "" && p.Svc != station.Tower && p.Svc != station.Approach && p.Svc != station.Ground {
			continue
		}
		o := e.track(p)
		if o == nil || heloPad(e.F, o) {
			continue
		}
		if c == nil {
			if p.Told["shut"].IsZero() {
				continue
			}
			delete(p.Told, "shut")
			switch {
			case p.Phase == PhLeft || p.Phase == PhEnroute:
			case o.Ground:
				e.say(p, "", p.Rwy, "runway %s open, %s", p.Rwy, e.readyCall(p))
			default:
				e.say(p, "", p.Rwy, "runway %s open, resume approach, %sreport 5 mile final", p.Rwy, e.WindText())
			}
			continue
		}
		if now.Sub(p.LastAt) < 3*time.Second {
			continue
		}
		switch p.Phase {
		case PhPattern, PhCleared, PhInbound:
			if o.Ground {
				continue // already landed
			}
			l, d := o.Leg(e.F, p.Rwy)
			if l == "final" && d < 3*geo.Nm && (p.gaAt.IsZero() || now.Sub(p.gaAt) > 40*time.Second) {
				p.Told["shut"] = now
				p.IFR.Talk = false
				e.goAround(p, "runway closed, "+c.Why+" on the runway, ")
				continue
			}
			if p.Told["shut"].IsZero() {
				e.closedArr(p, o, c)
			}
		case PhTaxi, PhHold, PhLineup:
			if p.Told["shut"].IsZero() {
				e.closedDep(p, o, c)
			}
		case PhTakeoff:
			if o.Ground && o.GS < 60 && p.Told["shut"].IsZero() {
				p.Told["shut"] = now
				p.Phase, p.Pending = PhHold, ""
				e.say(p, "hold", p.Rwy, "cancel takeoff, I say again cancel takeoff, runway %s closed, %s on the runway", p.Rwy, c.Why)
			}
		}
	}
}

// stuck looks for what has been blocking the runway for two minutes.
func (e *Engine) stuck(s *geo.Airfield) (*traffic.Track, string) {
	now := e.Now()
	look := func(t *traffic.Track, why string, wait time.Duration) bool {
		x := *t
		x.Pos = s.Local(e.F.Geo(t.Pos))
		x.Ground = true
		if !t.Land && !t.Ground || t.GS > 2 || !x.OnRunway(s) {
			t.StuckAt = time.Time{}
			return false
		}
		if t.StuckAt.IsZero() {
			t.StuckAt = now
		}
		return now.Sub(t.StuckAt) > wait
	}
	hold := e.holder()
	for _, t := range e.Tr.List() {
		if t == hold || e.peerIn(t, PhLineup, PhTakeoff, PhRollout) || helo(t.Type) {
			continue
		}
		// Near a runway end, an aircraft may be waiting for its departure.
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

// other looks for another open runway at the same airfield.
func (e *Engine) openStrip() *geo.Airfield {
	for _, s := range e.F.Strips {
		if s != e.F && e.Shut(s) == nil && s.Length > 1000 {
			return s
		}
	}
	return nil
}

func (e *Engine) closedArr(p *Pilot, o *traffic.Track, c *Closure) {
	was, why := p.Rwy, ""
	if was == "" {
		was, _ = e.Runways()
	}
	why = c.text(e, was)
	p.stopIFR(true)
	p.Pending, p.Vector, p.Via = "", false, ""
	if s := e.openStrip(); s != nil && !strings.EqualFold(e.Force, was) {
		e.SetStrip(s)
		p.Rwy, _ = e.Runways()
		p.Phase = PhInbound
		e.say(p, "join", p.Rwy, "%s, expect runway %s, report ready to join", why, p.Rwy)
		return
	}
	p.Rwy, p.Phase = was, PhInbound
	p.Told["shut"] = e.Now()
	f, _ := e.divert(o, e.F.Main())
	v := e.FieldPos(f).Sub(o.Pos)
	e.say(p, "", was, "%s, alternate %s, heading %s, %s, say intentions, hold or divert", why, f.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
}

func (e *Engine) closedDep(p *Pilot, o *traffic.Track, c *Closure) {
	was := p.Rwy
	if was == "" {
		_, was = e.Runways()
	}
	why := c.text(e, was)
	if s := e.openStrip(); s != nil && !strings.EqualFold(e.Force, was) {
		e.SetStrip(s)
		_, p.Rwy = e.Runways()
		p.Phase, p.Pending = PhTaxi, ""
		e.say(p, "taxi", p.Rwy, "%s, new departure runway %s, taxi to %s", why, p.Rwy, e.taxiRoute(p))
		return
	}
	p.Rwy, p.Pending = was, ""
	p.Told["shut"] = e.Now()
	if p.Phase == PhLineup || o != nil && o.OnRunway(e.F) {
		p.Phase = PhHold
		e.say(p, "", "", "%s, vacate the runway, hold position when clear", why)
		return
	}
	if p.Phase == PhTaxi || p.Phase == PhHold {
		p.Phase = PhHold
		e.say(p, "", "", "%s, hold position, I will call you", why)
		return
	}
	e.say(p, "", "", "%s, remain on stand, I will call you", why)
}

// reWaiting: "hold", answer to "say intentions, hold or divert".
var reWaiting = regexp.MustCompile(`^(?:roger |okay |ok )?(?:we |i |we'?ll |i'?ll |we are |i am |i'm |will |can |going to |prefer to )*(?:hold|holding|wait|waiting|orbit|orbiting|stand by|standing by)(?: (?:here|present position|for now|overhead|for runway|please))?$`)

// waits: the pilot chooses to wait for the runway to reopen.
func (e *Engine) waits(p *Pilot, q nlu.Parsed) bool {
	o := e.track(p)
	if o == nil || o.Ground || p.Told["shut"].IsZero() || e.Shut(e.F) == nil || q.Intent != "standby" && !reWaiting.MatchString(q.Norm) {
		return false
	}
	p.Phase, p.misses = PhInbound, 0
	e.say(p, "", "", "roger, hold clear of runway %s, I will call you", p.Rwy)
	return true
}

// closed runs before a runway request: true if the closure answers it.
func (e *Engine) closed(p *Pilot, q nlu.Parsed, o *traffic.Track) bool {
	c := e.Shut(e.F)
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
				p.Phase = PhHold
			}
			e.closedDep(p, o, c)
			return true
		}
		e.closedArr(p, o, c)
	case "inbound", "vectors", "ifr", "landing", "final", "base", "downwind", "overhead", "initial", "break":
		if o == nil || ground {
			return false
		}
		if q.Intent == "ifr" && p.Phase != PhInbound && p.Phase != PhPattern && p.Phase != PhCleared && p.Phase != PhNew {
			return false
		}
		if l, d := o.Leg(e.F, p.Rwy); p.Rwy != "" && l == "final" && d < 3*geo.Nm {
			p.Told["shut"] = e.Now()
			e.goAround(p, "runway closed, "+c.Why+" on the runway, ")
			return true
		}
		e.closedArr(p, o, c)
	default:
		return false
	}
	return true
}

// ToggleRwy closes or reopens the runway from the window.
func (e *Engine) ToggleRwy() {
	if e.Shut(e.F) != nil {
		delete(e.Air.shut, e.F)
		return
	}
	e.closeRwy(e.F, Closure{Why: shutWork, Until: e.Now().Add(repairTime), Manual: true})
}

func (e *Engine) closedAtis() string {
	s := ""
	for _, x := range e.F.Strips {
		if c := e.Shut(x); c != nil {
			s += ". Runway " + x.RwyA + " " + x.RwyB + " closed"
		}
	}
	return s
}

var shutFrench = map[string]string{shutBomb: "touchée par une bombe", shutWreck: "avion immobilisé", shutCar: "véhicule sur la piste", shutWork: "travaux", shutMayday: "avion en détresse", shutTrash: "débris sur la piste"}

func (e *Engine) ShutView() string {
	c := e.Shut(e.F)
	if c == nil {
		return ""
	}
	s := "Piste " + e.F.RwyA + "/" + e.F.RwyB + " fermée : " + shutFrench[c.Why]
	if !c.Until.IsZero() {
		s += fmt.Sprintf(", encore %d min", int(math.Ceil(c.Until.Sub(e.Now()).Minutes())))
	}
	if e.Air.Sur.strip == e.F && e.Air.Sur.why == c.Why {
		s += ". Imprévu d'Ogma"
	}
	return s + "."
}
