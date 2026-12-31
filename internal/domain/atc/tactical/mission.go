package tactical

import (
	"fmt"
	"math"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// Tasks offers and follows the missions requested over the radio.
type Tasks struct {
	*desk.Desk

	Missions bool
	Mission  *Mission
	offerAt  time.Time
	CampSay  string // announcement for the AWACS to make
}

// Radio missions, requested from AWACS: rescue, ferry, passenger, reconnaissance.
// Picked at random around the aircraft; can be turned off.

const (
	MisRescue = "rescue"
	MisFerry  = "ferry"
	MisVIP    = "vip"
	MisRecon  = "recon"
)

// Mission is the current or offered task.
type Mission struct {
	Kind  string
	At    geo.Vec // in the frame of the reference airfield
	base  *geo.Airfield
	Dest  *geo.Airfield // arrival airfield
	From  *geo.Airfield // passenger to pick up
	Step  int           // 0 offered, 1 under way, 2 second stage
	since time.Time
	limit time.Time
	near  time.Time
}

func (m *Mission) Pos(e *desk.State) geo.Vec {
	return e.F.Local(m.base.Geo(m.At))
}

func (e *Tasks) rnd(n int) int {
	return phrase.Hash(fmt.Sprint(e.Now().UnixNano(), n, e.LastPos)) % n
}

// fieldsWithin returns the usable airfields within this distance.
func (e *Tasks) fieldsWithin(from geo.Vec, lo, hi float64, helo bool) (l []*geo.Airfield) {
	for _, f := range geo.Fields {
		if f.Map != e.F.Map || !helo && f.Length < 1800 {
			continue
		}
		if d := e.FieldPos(f).Sub(from).Len(); d > lo && d < hi {
			l = append(l, f)
		}
	}
	return
}

func (e *Tasks) newMission(kind string) *Mission {
	o := e.Tr.Own
	h := model.Helo(o.Type)
	if kind == "" {
		kind = []string{MisRescue, MisFerry, MisVIP, MisRecon}[e.rnd(4)]
	}
	k := 1.0
	if h {
		k = 0.4
	}
	m := &Mission{Kind: kind, base: e.F, since: e.Now()}
	switch kind {
	case MisFerry, MisVIP:
		l := e.fieldsWithin(o.Pos, 20*geo.Nm*k, 150*geo.Nm*k, h)
		if len(l) == 0 {
			return e.newMission(MisRecon)
		}
		m.Dest = l[e.rnd(len(l))]
		if kind == MisVIP {
			if near := e.fieldsWithin(o.Pos, 0, 60*geo.Nm*k, h); len(near) > 0 {
				m.From = near[0]
				for _, f := range near {
					if f != m.Dest && e.FieldPos(f).Sub(o.Pos).Len() < e.FieldPos(m.From).Sub(o.Pos).Len() || m.From == m.Dest {
						m.From = f
					}
				}
			}
			if m.From == nil || m.From == m.Dest {
				m.Kind, m.From = MisFerry, nil
			}
		}
	default:
		// Around a nearby airfield: avoids ending up far out at sea.
		at := e.F.Center()
		if l := e.fieldsWithin(o.Pos, 12*geo.Nm*k, 70*geo.Nm*k, true); len(l) > 0 {
			at = e.FieldPos(l[e.rnd(len(l))])
		}
		m.At = at.Add(geo.DirVec(float64(e.rnd(360))).Mul((4 + float64(e.rnd(6))) * geo.Nm))
	}
	return m
}

func (e *Tasks) Bears(v geo.Vec) string {
	d := v.Sub(e.Tr.Own.Pos)
	return fmt.Sprintf("bears %s, %s", e.Mag(d.Hdg()), phrase.Miles(d.Len()))
}

func (e *Tasks) missionBrief(m *Mission) string {
	o := e.Tr.Own
	switch m.Kind {
	case MisRescue:
		s := "a pilot is down, position " + e.Bears(m.Pos(e.State)) + ", "
		if model.Helo(o.Type) {
			return s + "land or hover overhead below 200 feet to pick up the survivor"
		}
		return s + "find the position and orbit for 2 minutes below 5000 feet"
	case MisRecon:
		return "reconnaissance point " + e.Bears(m.Pos(e.State)) + ", overfly within 1 mile below 5000 feet"
	case MisVIP:
		return fmt.Sprintf("passenger transport, pick up at %s, %s, destination %s", m.From.Name, e.Bears(e.FieldPos(m.From)), m.Dest.Name)
	}
	return fmt.Sprintf("ferry flight, deliver your aircraft to %s, %s, full stop", m.Dest.Name, e.Bears(e.FieldPos(m.Dest)))
}

// missionAsk handles "request tasking" and the replies. True if it was one.
func (e *Tasks) missionAsk(p *model.Pilot, in, norm string) bool {
	switch in {
	case "tasking":
		if e.Camp != nil {
			if s := e.Camp(e.State, e.Bears); s != "" {
				e.Say(p, "", "", "tasking, %s", s)
				return true
			}
		}
		if !e.Missions {
			e.Say(p, "", "", "no tasking at this time")
			return true
		}
		if m := e.Mission; m != nil && m.Step > 0 {
			e.Say(p, "", "", "you are already tasked, %s", e.missionBrief(m))
			return true
		}
		kind := ""
		for _, x := range [][2]string{{`\b(rescue|csar|survivor)\b`, MisRescue}, {`\b(ferry|delivery|deliver)\b`, MisFerry}, {`\b(vip|passenger|transport)\b`, MisVIP}, {`\b(recon\w*|recce|photo)\b`, MisRecon}} {
			if nlu.RegexpHas(x[0], norm) {
				kind = x[1]
			}
		}
		e.Mission = e.newMission(kind)
		e.Say(p, "", "", "tasking, %s, say if you accept", e.missionBrief(e.Mission))
	case "accept":
		m := e.Mission
		if m == nil || m.Step > 0 {
			return false
		}
		m.Step, m.since = 1, e.Now()
		if m.Kind == MisVIP {
			d := e.FieldPos(m.Dest).Sub(e.FieldPos(m.From)).Len() + e.FieldPos(m.From).Sub(e.Tr.Own.Pos).Len()
			v := 300.0
			if model.Helo(e.Tr.Own.Type) {
				v = 90
			}
			t := time.Duration(d/geo.Nm/v*60+25) * time.Minute
			m.limit = e.Now().Add(t)
			e.Say(p, "", "", "tasking confirmed, deliver within %d minutes, report complete", int(t.Minutes()))
			return true
		}
		e.Say(p, "", "", "tasking confirmed, proceed, I will call the result")
	case "refuse":
		if e.Mission == nil {
			return false
		}
		e.Mission = nil
		e.Say(p, "", "", "roger, tasking cancelled")
	default:
		return false
	}
	return true
}

func (e *Tasks) parkedAt(f *geo.Airfield) bool {
	o := e.Tr.Own
	return o.Ground && o.GS < 5 && e.FieldPos(f).Sub(o.Pos).Len() < 5000
}

// MissionTick judges the mission and sometimes offers one.
func (e *Tasks) MissionTick(p *model.Pilot, quiet bool) {
	o, now := e.Tr.Own, e.Now()
	if e.CampSay != "" && quiet {
		e.Say(p, "", "", "%s", e.CampSay)
		e.CampSay = ""
		return
	}
	if e.Camp != nil {
		e.Mission = nil // the campaign comes before randomly picked missions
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
		if quiet && !o.Ground && now.After(e.offerAt) && now.Sub(p.TalkAt) > 3*time.Minute && len(e.Foes(60*geo.Nm)) == 0 {
			e.offerAt = now.Add(25 * time.Minute)
			e.Mission = e.newMission("")
			e.Say(p, "", "", "new tasking if available, %s, say if you accept", e.missionBrief(e.Mission))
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
		e.Say(p, "", "", "%s, tasking complete, well done", s)
	}
	switch m.Kind {
	case MisRecon, MisRescue:
		at := m.Pos(e.State)
		d := at.Sub(o.Pos).Len()
		agl := o.AltFt - e.F.ElevFt
		if m.Kind == MisRecon {
			if d < geo.Nm && agl < 5000 {
				done("good pictures received")
			}
			return
		}
		if model.Helo(o.Type) {
			if d < 300 && o.GS < 15 && (o.Ground || o.Agl(e.F) < 400) {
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
		if d < 3*geo.Nm && agl < 6000 {
			if m.near.IsZero() {
				m.near = now
				e.Say(p, "", "", "you are overhead the position, keep orbiting")
			}
			if now.Sub(m.near) > 2*time.Minute {
				done("position confirmed, rescue helicopter on the way")
			}
		} else if d > 6*geo.Nm {
			m.near = time.Time{}
		}
	case MisFerry:
		if e.parkedAt(m.Dest) {
			done("aircraft delivered")
		}
	case MisVIP:
		if m.Step == 1 && e.parkedAt(m.From) {
			m.Step = 2
			e.Say(p, "", "", "passenger on board, proceed to %s, %s", m.Dest.Name, e.Bears(e.FieldPos(m.Dest)))
		} else if m.Step == 2 && e.parkedAt(m.Dest) {
			if now.After(m.limit) {
				done(fmt.Sprintf("passenger delivered %d minutes late", int(math.Ceil(now.Sub(m.limit).Minutes()))))
			} else {
				done("passenger delivered on time")
			}
		}
	}
}
