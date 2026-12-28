package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Missions à la radio, demandées à l'AWACS : sauvetage, convoyage, passager,
// reconnaissance. Tirées au hasard autour de l'avion ; désactivables.

const (
	misRescue = "rescue"
	misFerry  = "ferry"
	misVIP    = "vip"
	misRecon  = "recon"
)

// Mission est la tâche en cours ou proposée.
type Mission struct {
	Kind  string
	At    Vec // dans le repère du terrain de référence
	base  *Airfield
	Dest  *Airfield // terrain d'arrivée
	From  *Airfield // passager à prendre
	Step  int       // 0 proposée, 1 en route, 2 deuxième étape
	since time.Time
	limit time.Time
	near  time.Time
}

func (m *Mission) pos(e *Engine) Vec {
	return e.F.Local(m.base.Geo(m.At))
}

func (e *Engine) rnd(n int) int {
	return hash(fmt.Sprint(e.Now().UnixNano(), n, e.lastPos)) % n
}

// fieldsWithin donne les terrains utilisables à cette distance.
func (e *Engine) fieldsWithin(from Vec, lo, hi float64, helo bool) (l []*Airfield) {
	for _, f := range fields {
		if f.Map != e.F.Map || !helo && f.Length < 1800 {
			continue
		}
		if d := e.fieldPos(f).Sub(from).Len(); d > lo && d < hi {
			l = append(l, f)
		}
	}
	return
}

func (e *Engine) newMission(kind string) *Mission {
	o := e.Tr.Own
	h := helo(o.Type)
	if kind == "" {
		kind = []string{misRescue, misFerry, misVIP, misRecon}[e.rnd(4)]
	}
	k := 1.0
	if h {
		k = 0.4
	}
	m := &Mission{Kind: kind, base: e.F, since: e.Now()}
	switch kind {
	case misFerry, misVIP:
		l := e.fieldsWithin(o.Pos, 20*nm*k, 150*nm*k, h)
		if len(l) == 0 {
			return e.newMission(misRecon)
		}
		m.Dest = l[e.rnd(len(l))]
		if kind == misVIP {
			if near := e.fieldsWithin(o.Pos, 0, 60*nm*k, h); len(near) > 0 {
				m.From = near[0]
				for _, f := range near {
					if f != m.Dest && e.fieldPos(f).Sub(o.Pos).Len() < e.fieldPos(m.From).Sub(o.Pos).Len() || m.From == m.Dest {
						m.From = f
					}
				}
			}
			if m.From == nil || m.From == m.Dest {
				m.Kind, m.From = misFerry, nil
			}
		}
	default:
		// Autour d'un terrain proche : évite de tomber loin en mer.
		at := e.F.Center()
		if l := e.fieldsWithin(o.Pos, 12*nm*k, 70*nm*k, true); len(l) > 0 {
			at = e.fieldPos(l[e.rnd(len(l))])
		}
		m.At = at.Add(dirVec(float64(e.rnd(360))).Mul((4 + float64(e.rnd(6))) * nm))
	}
	return m
}

func (e *Engine) bears(v Vec) string {
	d := v.Sub(e.Tr.Own.Pos)
	return fmt.Sprintf("bears %s, %s", e.mag(d.Hdg()), miles(d.Len()))
}

func (e *Engine) missionBrief(m *Mission) string {
	o := e.Tr.Own
	switch m.Kind {
	case misRescue:
		s := "a pilot is down, position " + e.bears(m.pos(e)) + ", "
		if helo(o.Type) {
			return s + "land or hover overhead below 200 feet to pick up the survivor"
		}
		return s + "find the position and orbit for 2 minutes below 5000 feet"
	case misRecon:
		return "reconnaissance point " + e.bears(m.pos(e)) + ", overfly within 1 mile below 5000 feet"
	case misVIP:
		return fmt.Sprintf("passenger transport, pick up at %s, %s, destination %s", m.From.Name, e.bears(e.fieldPos(m.From)), m.Dest.Name)
	}
	return fmt.Sprintf("ferry flight, deliver your aircraft to %s, %s, full stop", m.Dest.Name, e.bears(e.fieldPos(m.Dest)))
}

// missionAsk traite « request tasking » et les réponses. Vrai si c'en était une.
func (e *Engine) missionAsk(p *Pilot, in, norm string) bool {
	switch in {
	case "tasking":
		if e.Camp != nil {
			if s := e.Camp(e); s != "" {
				e.say(p, "", "", "tasking, %s", s)
				return true
			}
		}
		if !e.Missions {
			e.say(p, "", "", "no tasking at this time")
			return true
		}
		if m := e.Mission; m != nil && m.Step > 0 {
			e.say(p, "", "", "you are already tasked, %s", e.missionBrief(m))
			return true
		}
		kind := ""
		for _, x := range [][2]string{{`\b(rescue|csar|survivor)\b`, misRescue}, {`\b(ferry|delivery|deliver)\b`, misFerry}, {`\b(vip|passenger|transport)\b`, misVIP}, {`\b(recon\w*|recce|photo)\b`, misRecon}} {
			if regexpHas(x[0], norm) {
				kind = x[1]
			}
		}
		e.Mission = e.newMission(kind)
		e.say(p, "", "", "tasking, %s, say if you accept", e.missionBrief(e.Mission))
	case "accept":
		m := e.Mission
		if m == nil || m.Step > 0 {
			return false
		}
		m.Step, m.since = 1, e.Now()
		if m.Kind == misVIP {
			d := e.fieldPos(m.Dest).Sub(e.fieldPos(m.From)).Len() + e.fieldPos(m.From).Sub(e.Tr.Own.Pos).Len()
			v := 300.0
			if helo(e.Tr.Own.Type) {
				v = 90
			}
			t := time.Duration(d/nm/v*60+25) * time.Minute
			m.limit = e.Now().Add(t)
			e.say(p, "", "", "tasking confirmed, deliver within %d minutes, report complete", int(t.Minutes()))
			return true
		}
		e.say(p, "", "", "tasking confirmed, proceed, I will call the result")
	case "refuse":
		if e.Mission == nil {
			return false
		}
		e.Mission = nil
		e.say(p, "", "", "roger, tasking cancelled")
	default:
		return false
	}
	return true
}

func (e *Engine) parkedAt(f *Airfield) bool {
	o := e.Tr.Own
	return o.Ground && o.GS < 5 && e.fieldPos(f).Sub(o.Pos).Len() < 5000
}

// missionTick juge la mission et en propose parfois une.
func (e *Engine) missionTick(p *Pilot, quiet bool) {
	o, now := e.Tr.Own, e.Now()
	if e.CampSay != "" && quiet {
		e.say(p, "", "", "%s", e.CampSay)
		e.CampSay = ""
		return
	}
	if e.Camp != nil {
		e.Mission = nil // la campagne passe avant les missions tirées au sort
		return
	}
	m := e.Mission
	if !e.Missions || o == nil {
		e.Mission = nil
		return
	}
	if m == nil {
		if e.offerAt.IsZero() {
			e.offerAt = now.Add(8 * time.Minute)
		}
		if quiet && !o.Ground && now.After(e.offerAt) && now.Sub(p.talkAt) > 3*time.Minute && len(e.foes(60*nm)) == 0 {
			e.offerAt = now.Add(25 * time.Minute)
			e.Mission = e.newMission("")
			e.say(p, "", "", "new tasking if available, %s, say if you accept", e.missionBrief(e.Mission))
		}
		return
	}
	if m.Step == 0 {
		if now.Sub(m.since) > 3*time.Minute {
			e.Mission = nil
		}
		return
	}
	if !quiet {
		return
	}
	done := func(s string) {
		e.Mission, e.offerAt = nil, now.Add(20*time.Minute)
		e.say(p, "", "", "%s, tasking complete, well done", s)
	}
	switch m.Kind {
	case misRecon, misRescue:
		at := m.pos(e)
		d := at.Sub(o.Pos).Len()
		agl := o.AltFt - e.F.ElevFt
		if m.Kind == misRecon {
			if d < nm && agl < 5000 {
				done("good pictures received")
			}
			return
		}
		if helo(o.Type) {
			if d < 300 && o.GS < 15 && (o.Ground || o.agl(e.F) < 400) {
				if m.near.IsZero() {
					m.near = now
				}
				if now.Sub(m.near) > 15*time.Second {
					done("survivor on board")
				}
				return
			}
			m.near = time.Time{}
			return
		}
		if d < 3*nm && agl < 6000 {
			if m.near.IsZero() {
				m.near = now
				e.say(p, "", "", "you are overhead the position, keep orbiting")
			}
			if now.Sub(m.near) > 2*time.Minute {
				done("position confirmed, rescue helicopter on the way")
			}
		} else if d > 6*nm {
			m.near = time.Time{}
		}
	case misFerry:
		if e.parkedAt(m.Dest) {
			done("aircraft delivered")
		}
	case misVIP:
		if m.Step == 1 && e.parkedAt(m.From) {
			m.Step = 2
			e.say(p, "", "", "passenger on board, proceed to %s, %s", m.Dest.Name, e.bears(e.fieldPos(m.Dest)))
		} else if m.Step == 2 && e.parkedAt(m.Dest) {
			if now.After(m.limit) {
				done(fmt.Sprintf("passenger delivered %d minutes late", int(math.Ceil(now.Sub(m.limit).Minutes()))))
			} else {
				done("passenger delivered on time")
			}
		}
	}
}

func (a *App) missionView() map[string]any {
	e := a.e
	m := e.Mission
	if m == nil || e.Tr.Own == nil {
		return nil
	}
	t := map[string]string{misRescue: "Sauvetage", misFerry: "Convoyage", misVIP: "Transport de passager", misRecon: "Reconnaissance"}[m.Kind]
	at := Vec{}
	switch {
	case m.Dest != nil && m.From != nil && m.Step < 2:
		at = e.fieldPos(m.From)
		t += ", prise en charge à " + m.From.Name + ", puis " + m.Dest.Name
	case m.Dest != nil:
		at = e.fieldPos(m.Dest)
		t += " vers " + m.Dest.Name
	default:
		at = m.pos(e)
	}
	v := at.Sub(e.Tr.Own.Pos)
	t += fmt.Sprintf(", cap %s, %.0f NM", strings.TrimSpace(e.mag(v.Hdg())), v.Len()/nm)
	return map[string]any{"text": t, "on": m.Step > 0, "x": at.X / nm, "y": at.Y / nm}
}
