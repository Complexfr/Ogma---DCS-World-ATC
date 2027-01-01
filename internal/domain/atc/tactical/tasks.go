package tactical

import (
	"fmt"
	"math"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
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

func (e *Tasks) rnd(n int) int {
	return phrase.Hash(fmt.Sprint(e.Now().UnixNano(), n, e.LastPos)) % n
}

// fieldsWithin returns the usable airfields within this distance.
func (e *Tasks) fieldsWithin(from geo.Vec, lo, hi float64, helo bool) (l []*geo.Airfield) {
	for _, f := range geo.Fields {
		if f.Map != e.F.Map || !helo && f.Length < config.Runway.Long {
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
	h := aircraft.Of(o.Type).Helicopter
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
		l := e.fieldsWithin(o.Pos, config.Tasks.FerryFrom*k, config.Tasks.FerryTo*k, h)
		if len(l) == 0 {
			return e.newMission(MisRecon)
		}
		m.Dest = l[e.rnd(len(l))]
		if kind == MisVIP {
			if near := e.fieldsWithin(o.Pos, 0, config.Tasks.RescueTo*k, h); len(near) > 0 {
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
		if l := e.fieldsWithin(o.Pos, config.Tasks.VipFrom*k, config.Tasks.VipTo*k, true); len(l) > 0 {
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
		if aircraft.Of(o.Type).Helicopter {
			return s + "land or hover overhead below 200 feet to pick up the survivor"
		}
		return s + "find the position and orbit for 2 minutes below 5000 feet"
	case MisRecon:
		return fmt.Sprintf("reconnaissance point %s, overfly within %s below %.0f feet", e.Bears(m.Pos(e.State)), phrase.Miles(config.Tasks.Overfly), config.Tasks.OverflyUnder)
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
			if aircraft.Of(e.Tr.Own.Type).Helicopter {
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
	if e.CampSay != "" && quiet {
		e.Say(p, "", "", "%s", e.CampSay)
		e.CampSay = ""
		return
	}
	if e.Camp != nil || !e.Missions || e.Tr.Own == nil {
		e.Mission = nil // the campaign comes before randomly picked missions
		return
	}
	m := e.Mission
	switch {
	case m == nil:
		e.offerMission(p, quiet)
	case m.Step == 0:
		if e.Now().Sub(m.since) > config.Tasks.OfferLife {
			e.Mission = nil
		}
	case quiet:
		e.judge(p, m)
	}
}

// offerMission proposes a mission from time to time, when nothing threatens the pilot.
func (e *Tasks) offerMission(p *model.Pilot, quiet bool) {
	now := e.Now()
	if e.offerAt.IsZero() {
		e.offerAt = now.Add(config.Tasks.FirstOffer)
	}
	if quiet && !e.Tr.Own.Ground && now.After(e.offerAt) && now.Sub(p.TalkAt) > config.Tasks.AfterTalk && len(e.Foes(config.Tasks.NoFoe)) == 0 {
		e.offerAt = now.Add(config.Tasks.OfferEvery)
		e.Mission = e.newMission("")
		e.Say(p, "", "", "new tasking if available, %s, say if you accept", e.missionBrief(e.Mission))
	}
}

// judge follows an accepted mission until it is complete.
func (e *Tasks) judge(p *model.Pilot, m *Mission) {
	switch m.Kind {
	case MisRecon:
		if e.toMission(m) < config.Tasks.Overfly && e.Tr.Own.Agl(e.F) < config.Tasks.OverflyUnder {
			e.complete(p, "good pictures received")
		}
	case MisRescue:
		if aircraft.Of(e.Tr.Own.Type).Helicopter {
			e.pickUp(p, m)
		} else {
			e.orbit(p, m)
		}
	case MisFerry:
		if e.parkedAt(m.Dest) {
			e.complete(p, "aircraft delivered")
		}
	case MisVIP:
		e.carryPassenger(p, m)
	}
}

func (e *Tasks) complete(p *model.Pilot, result string) {
	e.Mission, e.offerAt = nil, e.Now().Add(config.Tasks.NextOffer)
	e.Say(p, "", "", "%s, tasking complete, well done", result)
}

// toMission is the distance to the point of the mission.
func (e *Tasks) toMission(m *Mission) float64 { return m.Pos(e.State).Sub(e.Tr.Own.Pos).Len() }

// pickUp waits for the helicopter to land or hover next to the survivor.
func (e *Tasks) pickUp(p *model.Pilot, m *Mission) {
	o, now := e.Tr.Own, e.Now()
	if e.toMission(m) >= 300 || o.GS >= 15 || !o.Ground && o.Agl(e.F) >= 400 {
		m.near = time.Time{}
		return
	}
	if m.near.IsZero() {
		m.near = now
	}
	if now.Sub(m.near) > config.Tasks.Boarding {
		e.complete(p, "survivor on board")
	}
}

// orbit waits for the aircraft to circle long enough above the survivor.
func (e *Tasks) orbit(p *model.Pilot, m *Mission) {
	d, now := e.toMission(m), e.Now()
	if d < config.Tasks.OrbitNear && e.Tr.Own.Agl(e.F) < config.Tasks.OrbitUnder {
		if m.near.IsZero() {
			m.near = now
			e.Say(p, "", "", "you are overhead the position, keep orbiting")
		}
		if now.Sub(m.near) > config.Tasks.OrbitTime {
			e.complete(p, "position confirmed, rescue helicopter on the way")
		}
	} else if d > config.Tasks.OrbitLost {
		m.near = time.Time{}
	}
}

// carryPassenger follows the pick-up, then the delivery on time.
func (e *Tasks) carryPassenger(p *model.Pilot, m *Mission) {
	switch {
	case m.Step == 1 && e.parkedAt(m.From):
		m.Step = 2
		e.Say(p, "", "", "passenger on board, proceed to %s, %s", m.Dest.Name, e.Bears(e.FieldPos(m.Dest)))
	case m.Step == 2 && e.parkedAt(m.Dest):
		if late := e.Now().Sub(m.limit); late > 0 {
			e.complete(p, fmt.Sprintf("passenger delivered %d minutes late", int(math.Ceil(late.Minutes()))))
		} else {
			e.complete(p, "passenger delivered on time")
		}
	}
}
