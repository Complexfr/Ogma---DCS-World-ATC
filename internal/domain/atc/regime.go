package atc

import (
	"strconv"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/civil"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// identDone: the ident is seen or announced, the pending request resumes.
func (e *Engine) identDone(p *model.Pilot) {
	n := p.XP.Next
	p.XP = model.XPDR{Ided: true, Check: e.Now().Add(config.Transponder.IdentWait)}
	if n == nil {
		e.Say(p, "", "", "ident observed, identified")
		return
	}
	p.Pre = "ident observed, "
	e.route(p, *n)
	p.Pre = ""
}

// squawking handles what the pilot says about their transponder.
func (e *Engine) squawking(p *model.Pilot, q nlu.Parsed) {
	if e.Zone(p).Old {
		e.Say(p, "", "", "negative transponder in this area")
		return
	}
	if e.Transponder.NoXP(p) {
		e.Say(p, "", "", "roger, negative transponder, identified by position")
		return
	}
	q.Norm = flightdata.ReModeSaid.ReplaceAllString(strings.ReplaceAll(q.Norm, "mode 3 ", ""), "") // only mode 3 is compared here
	if q.Request && !strings.Contains(q.Norm, "ident") || p.Code == "" {
		e.giveCode(p)
		return
	}
	said := ""
	if d := civil.ReNonNum.ReplaceAllString(q.Norm, ""); len(d) == 4 {
		said = d
	} else if m := model.ReSaidCode.FindStringSubmatch(q.Norm); m != nil {
		said = m[1] // not the QNH from the same phrase
	} else if m := civil.ReCode.FindString(q.Norm); m != "" {
		said = m
	}
	if said != "" && said != p.Code && said != "7700" && said != "7600" {
		e.Say(p, "squawk", "", "negative, squawk %s", p.Code)
		return
	}
	if p.XP.Wait && (strings.Contains(q.Norm, "ident") || said == p.Code || strings.Contains(q.Norm, "squawk")) {
		if e.Regimes.XPOn() && e.Transponder.XPIdent.Before(p.XP.At) {
			return // SRS will tell whether the ident is really sent
		}
		e.identDone(p)
	}
}

// giveCode says the code of the pilot, a new one if they have none.
func (e *Engine) giveCode(p *model.Pilot) {
	if p.Code == "" {
		p.Code = p.Squawk()
	}
	if o := e.Track(p); o != nil && o.Ground {
		e.Say(p, "", "", "squawk %s when airborne", p.Code)
		return
	}
	e.Say(p, "squawk", "", "squawk %s", p.Code)
}

// tellCode answers "say again squawk".
func (e *Engine) tellCode(r *request) {
	switch {
	case e.Zone(r.p).Old:
		e.Say(r.p, "", "", "negative transponder in this area")
	case e.Transponder.NoXP(r.p):
		e.Say(r.p, "", "", "roger, negative transponder, identified by position")
	default:
		e.giveCode(r.p)
	}
}

// xpWatch waits for the ident, checks the code and asks for the ident again in dense traffic.
func (e *Engine) xpWatch(p *model.Pilot, o *traffic.Track, quiet bool) {
	now, x := e.Now(), &p.XP
	if o.Ground || p.Phase == model.PhLeft || e.Transponder.NoXP(p) {
		p.XP = model.XPDR{}
		return
	}
	if p.IFR.Talk {
		return
	}
	if x.Wait {
		e.awaitIdent(p, quiet, now)
		return
	}
	if !x.Check.IsZero() && now.After(x.Check) && quiet {
		x.Check = time.Time{}
		e.checkCode(p, o, now)
		return
	}
	// Dense traffic and an aircraft close by: new identification, at least five minutes apart.
	if x.Ided && quiet && e.needsIdent(p, o) && now.Sub(p.LastAt) > config.Talk.Answer && e.Once(p, "ident", config.Transponder.IdentEvery) {
		x.Ided, x.Wait, x.At, x.Tries, x.Next = false, true, now, 0, nil
		e.Say(p, "squawk", "", "squawk ident")
	}
}

// awaitIdent waits for the ident that was asked for, reminds once, then does without it.
func (e *Engine) awaitIdent(p *model.Pilot, quiet bool, now time.Time) {
	x := &p.XP
	switch {
	case x.Next == nil && p.Phase == model.PhCleared:
		x.Wait, x.Ided = false, true // on final: do not disturb any more
	case !e.Transponder.XPIdent.Before(x.At) && !e.Transponder.XPIdent.IsZero():
		if quiet || now.Sub(p.LastAt) > config.Talk.Breath {
			e.identDone(p)
		}
	case now.Sub(x.At) < config.Transponder.CheckAfter || !quiet:
	case x.Tries == 0:
		x.Tries, x.At = 1, now
		e.Say(p, "squawk", "", "ident not observed, squawk %s ident", p.Code)
	default:
		n := x.Next
		*x = model.XPDR{Ided: true}
		if n != nil {
			p.Pre = "negative ident, identified by position, "
			e.route(p, *n)
			p.Pre = ""
		} else {
			e.Say(p, "", "", "identified by position")
		}
	}
}

// checkCode compares the code received with the assigned one.
func (e *Engine) checkCode(p *model.Pilot, o *traffic.Track, now time.Time) {
	x := &p.XP
	if !e.Regimes.XPOn() || x.Tries >= 2 || p.Code == "" {
		return
	}
	want, _ := strconv.Atoi(p.Code)
	switch code := e.Transponder.XPCode; {
	case code < 0:
		x.Tries, x.Check = x.Tries+1, now.Add(config.Transponder.Again)
		e.Say(p, "squawk", "", "transponder not observed, squawk %s", p.Code)
	case code == 7700 || code == 7600 || code == 7500:
	case code != want:
		x.Tries, x.Check = x.Tries+1, now.Add(config.Transponder.Again)
		e.Say(p, "squawk", "", "confirm squawking %s, I read %04d", p.Code, code)
	default:
		e.Transponder.CheckModes(p, o)
	}
}

// needsIdent: radar service in dense traffic, outside the approach and the circuit.
func (e *Engine) needsIdent(p *model.Pilot, o *traffic.Track) bool {
	return (p.Svc == station.Approach || p.Svc != station.Info && station.EnRoute(p.Svc)) && p.IFR.App == "" && !p.Vector && p.Phase != model.PhPattern && p.Phase != model.PhCleared && p.Rule != station.Tactical && e.Density(p, o) == desk.DenHeavy
}
