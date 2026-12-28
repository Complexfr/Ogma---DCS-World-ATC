package main

import (
	"math/rand/v2"
	"time"
)

// Imprévus : de temps en temps, un autre avion se déclare en détresse, la piste
// est occupée ou le terrain ferme. Tout est inventé par Ogma et ne vit qu'à la
// radio. Option coupée par défaut, à une fréquence choisie.

const (
	shutMayday = "emergency traffic"
	shutTrash  = "debris"
)

type surprise struct {
	next  time.Time // pas d'imprévu avant
	kind  string    // "detresse", "piste", "ferme" ; vide : aucun en cours
	strip *Airfield
	why   string
	call  string // avion en détresse
	from  time.Time
	until time.Time
}

// surpriseEvery donne l'attente moyenne réglée, vingt minutes par défaut.
func surpriseEvery(minutes int) time.Duration {
	if minutes < 5 || minutes > 120 {
		minutes = 20
	}
	return time.Duration(minutes) * time.Minute
}

// surpriseLater tire la prochaine échéance autour de l'attente réglée.
func (e *Engine) surpriseLater() time.Time {
	return e.Now().Add(time.Duration(float64(e.Often) * (0.5 + rand.Float64())))
}

// surpriseTick fait vivre l'imprévu en cours, ou en déclenche un.
func (e *Engine) surpriseTick() {
	s, now := &e.Air.sur, e.Now()
	if s.kind != "" {
		if s.strip == e.F && (!e.Surprise || now.After(s.until) || e.realTraffic()) {
			e.surpriseOver(false)
		} else if s.strip == e.F && now.After(s.from) && e.shut(s.strip) == nil {
			e.closeRwy(s.strip, Closure{Why: s.why, Until: s.until})
		}
		return
	}
	if !e.Surprise {
		s.next = time.Time{}
		return
	}
	if s.next.IsZero() || s.next.Sub(now) > 2*e.Often {
		s.next = e.surpriseLater()
	}
	if now.Before(s.next) {
		return
	}
	if p := e.surprisable(); p != nil {
		e.surpriseStart(p, []string{"detresse", "detresse", "piste", "piste", "ferme"}[rand.IntN(5)])
	}
}

// surprisable cherche un pilote que l'imprévu gêne sans le mettre en danger.
func (e *Engine) surprisable() *Pilot {
	if e.shut(e.F) != nil || e.Did != nil || e.Mission != nil || e.realTraffic() {
		return nil
	}
	for _, x := range append([]*Engine{e}, e.Peers...) {
		if x.F.main() != e.F.main() {
			continue
		}
		// Personne ne doit être en courte finale, au guidage ou en urgence.
		for _, p := range x.Pilots {
			o := x.track(p)
			if o == nil {
				continue
			}
			if p.IFR.Talk || p.Phase == phTakeoff || p.Phase == phLineup || o.onRunway(x.F) || !p.urgentAt.IsZero() && e.Now().Sub(p.urgentAt) < time.Hour {
				return nil
			}
			if leg, d := o.Leg(x.F, p.Rwy); leg == "final" && d < 4*nm {
				return nil
			}
		}
	}
	for _, p := range e.Pilots {
		o := e.track(p)
		if o == nil || helo(o.Type) || !p.contacted || p.Svc != "" && p.Svc != svcTower && p.Svc != svcApproach && p.Svc != svcGround || e.Now().Sub(p.lastAt) < 8*time.Second {
			continue
		}
		d := o.Pos.Sub(e.F.Center()).Len()
		switch p.Phase {
		case phInbound, phPattern, phCleared:
			if !o.Ground && d < 30*nm {
				return p
			}
		case phTaxi, phHold:
			if o.Ground {
				return p
			}
		}
	}
	return nil
}

// realTraffic : un avion bien réel se pose ou décolle, la fiction s'efface.
func (e *Engine) realTraffic() bool {
	for _, t := range e.Tr.List() {
		if t.onRunway(e.F) && t.GS > 15 {
			return true
		}
		for _, r := range []string{e.F.RwyA, e.F.RwyB} {
			if leg, d := t.Leg(e.F, r); leg == "final" && d < 3*nm {
				return true
			}
		}
	}
	return false
}

func (e *Engine) surpriseStart(p *Pilot, kind string) {
	s, now := &e.Air.sur, e.Now()
	o := e.track(p)
	if kind == "ferme" { // le déroutement doit rester court
		if o.Ground {
			kind = "piste"
		} else if _, d := e.divert(o, e.F.main()); d > 50*nm {
			kind = "piste"
		}
	}
	*s = surprise{kind: kind, strip: e.F, from: now}
	switch kind {
	case "piste":
		s.why = []string{shutTrash, shutCar, shutWreck}[rand.IntN(3)]
		s.until = now.Add(time.Duration(3+rand.IntN(4)) * time.Minute)
	case "ferme":
		s.why = shutWork
		s.until = now.Add(30 * time.Minute)
	case "detresse":
		s.why, s.from = shutMayday, now.Add(28*time.Second)
		s.until = now.Add(time.Duration(200+rand.IntN(100)) * time.Second)
		s.call = e.chatCall(&Track{ID: "imprévu" + now.String()})
		rwy, _ := e.Runways()
		v := dirVec(rand.Float64() * 360).Mul((10 + 6*rand.Float64()) * nm)
		what := []string{"engine failure", "hydraulic failure", "electrical failure", "fire warning light"}[rand.IntN(4)]
		at := miles(v.Len()) + " " + cardinal(v.Hdg())
		e.invent(p, s.call, "mayday mayday mayday, "+s.call+", "+what+", "+at+", request immediate landing",
			"roger mayday, runway "+rwy+", "+e.windText()+"cleared to land, emergency services standing by",
			"cleared to land runway "+rwy+", "+s.call)
	}
}

// urgent : le pilote a un vrai problème, la fiction s'arrête aussitôt.
func (e *Engine) urgent(p *Pilot) {
	p.urgentAt = e.Now()
	e.surpriseOver(true)
}

// surpriseOver rouvre la piste.
func (e *Engine) surpriseOver(quiet bool) {
	s := &e.Air.sur
	if s.kind == "" {
		return
	}
	if c := e.Air.shut[s.strip]; c != nil && c.Why == s.why && c.Until.Equal(s.until) {
		delete(e.Air.shut, s.strip)
	}
	if p := e.Pilots["own"]; !quiet && s.kind == "detresse" && p != nil && e.Now().After(s.from) {
		e.invent(p, s.call, s.call+", runway vacated, thank you", "roger, emergency services will meet you", "")
	}
	*s = surprise{next: e.surpriseLater()}
}

// invent fait entendre un échange avec un avion inventé, là où est le joueur.
func (e *Engine) invent(p *Pilot, call, first, atc, last string) {
	q := *p
	if q.Svc == "" {
		q.Svc = svcTower
	}
	k := &Talk{F: e.F, Svc: q.Svc, At: e.Now()}
	v := clearVoices[hash(call)%len(clearVoices)]
	add := func(who, text string, pilot bool, voice int) {
		if text != "" {
			k.Lines = append(k.Lines, e.lineOf(k.Svc, who, call, text, pilot, voice))
		}
	}
	add(call, first, true, v)
	add(e.F.Name+" "+svcNames[q.Svc], call+", "+atc, false, e.seatVoice(&q))
	add(call, last, true, v)
	e.talks = append(e.talks, k)
}
