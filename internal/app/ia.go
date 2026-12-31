package app

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// The mission's AI aircraft: ATC holds them for you, an escort obeys your voice,
// missiles stop before impact. In solo, or in your own game even in "Shared" mode,
// and only if the option is ticked. Orders go through OgmaHook.lua, which only
// accepts those on its list.

type iaState struct {
	state   string // last reply from DCS: "ok", "client" or "ferme"
	at      time.Time
	asked   time.Time
	trained string // setting sent to the trainer
	sentAt  time.Time
	escort  bool
}

const byEscort = "Escort"

func iaSend(verb string, args ...string) {
	for i := range args {
		args[i] = strings.Map(func(r rune) rune {
			if r < ' ' {
				return ' '
			}
			return r
		}, args[i])
	}
	dcs.ToOverlay("X\t" + verb + "\t" + strings.Join(args, "\t"))
}

func (a *App) iaLive() bool {
	return a.cfg.AIOrders && a.cfg.Source == "dcs" && a.ia.state == "ok" && time.Since(a.ia.at) < 15*time.Second
}

// iaMay: never with friends, the game belongs to someone else.
func (a *App) iaMay() bool { return a.iaLive() && (a.sh == nil || a.sh.grp == nil) }

func (a *App) iaText() string {
	switch {
	case !a.cfg.AIOrders:
		return ""
	case a.sh != nil && a.sh.grp != nil:
		return "Coupé entre amis : sur le serveur d'un autre, les avions IA n'obéissent pas."
	case a.cfg.Source != "dcs" || !a.overlayLive():
		return "En attente de DCS."
	case time.Since(a.ia.at) > 15*time.Second:
		return "DCS ne répond pas encore. Relance-le une fois si l'option vient d'être cochée."
	case a.ia.state == "client":
		return "Tu es sur le serveur d'un autre : impossible d'y commander les avions."
	case a.ia.state == "ferme":
		return "DCS interdit aux scripts de parler à la mission. Voir « Avions IA » dans le guide."
	}
	if a.standby() {
		return "Prêt. Actif dès que ton Ogma contrôle."
	}
	return "Actif dans cette mission."
}

// iaTick keeps in touch with the mission (lock held, once per second).
func (a *App) iaTick(now time.Time) {
	if a.cfg.AIOrders && a.cfg.Source == "dcs" && now.Sub(a.ia.asked) > 5*time.Second {
		a.ia.asked = now
		iaSend("ping")
	}
	live := a.iaMay()
	a.e.Order = nil
	if live && !a.standby() {
		a.e.Order = iaSend
	}
	if !live {
		a.ia.trained = ""
		return
	}
	// The trainer setting is resent regularly: a new mission starts from scratch.
	want := map[bool]string{true: "1", false: "0"}[a.cfg.Trainer]
	if want != a.ia.trained || want == "1" && now.Sub(a.ia.sentAt) > 20*time.Second {
		a.ia.trained, a.ia.sentAt = want, now
		iaSend("train", want, a.e.Tr.OwnPilot)
	}
}

// ---- Escort ----------------------------------------------------------------------

var reEscort = regexp.MustCompile(`^(?:hey |ok )?(?:escorte?s?|my escort|mon escorte|l'escorte)\b[ ,.:]*`)

// escortHear handles "Escort, cover me" (lock held).
func (a *App) escortHear(t string) bool {
	if nlu.RegexpHas(`\b(request|need|want|demande|besoin|veux|voudrais|call|send)\b.*\b(escorte?)\b`, t) && !strings.Contains(t, "mission") {
		a.escortCall()
		return true
	}
	m := reEscort.FindString(t)
	if m == "" {
		return false
	}
	t = strings.TrimSpace(t[len(m):])
	if !a.iaMay() {
		a.escortNo()
		return true
	}
	if t == "" || nlu.RegexpHas(`^(scramble|launch|take ?off|airborne|decoll\w*|arriv\w*)`, t) || !a.ia.escort {
		a.escortCall()
		return true
	}
	for _, x := range nlu.EscortOrders {
		if nlu.RegexpHas(x.Re, t) {
			iaSend("order", x.What, a.e.Tr.OwnPilot)
			a.ia.escort = x.What != "home"
			a.bord(byEscort, x.En, x.Fr)
			return true
		}
	}
	a.bord(byEscort, "Say again. Cover, attack, hold fire, orbit or go home.", "Répète. Couvre, attaque, ne tire pas, attends ou rentre.")
	return true
}

func (a *App) escortNo() {
	why := "l'option « Commander les avions IA » est coupée"
	if a.cfg.AIOrders {
		why = strings.ToLower(a.iaText()[:1]) + a.iaText()[1:]
	}
	a.add("info", "Escorte impossible : "+why, "")
}

func (a *App) escortCall() {
	if !a.iaMay() {
		a.escortNo()
		return
	}
	if o := a.e.Tr.Own; o == nil || o.Ground {
		a.bord(byEscort, "Call us once you are airborne.", "Appelle-nous une fois en l'air.")
		return
	}
	iaSend("escort", map[bool]string{true: "1", false: "0"}[geo.ZoneOf[a.e.F].Old], a.e.Tr.OwnPilot)
	a.ia.escort = true
	a.bord(byEscort, "Two aircraft joining on your right side, we cover you.", "Deux avions te rejoignent à droite, on te couvre.")
}

// ---- Missile trainer ---------------------------------------------------------------

const byTrainer = "Instructor"

type threat struct {
	pos, last  geo.Vec
	alt        float64
	at         time.Time
	min        float64
	dist       float64
	closing    float64
	mine, said bool
	near       bool
	clock      string
	seen       int
}

// missiles tracks the ones coming at you, ten times per second (lock held).
func (a *App) missiles(m dcs.ExportMsg, now time.Time) {
	o := a.e.Tr.Own
	if !a.cfg.Trainer || o == nil {
		a.threats = nil
		return
	}
	if a.threats == nil {
		a.threats = map[string]*threat{}
	}
	me := o.Pos.Add(geo.DirVec(o.Trk).Mul(o.GS * geo.Kt * now.Sub(o.Seen).Seconds()))
	here := map[string]bool{}
	for _, r := range m.L {
		if len(r) < 7 {
			continue
		}
		if k, _ := r[6].(float64); k != 4 { // missiles only
			continue
		}
		id, _ := r[0].(string)
		lat, _ := r[2].(float64)
		lon, _ := r[3].(float64)
		alt, _ := r[4].(float64)
		here[id] = true
		pos := a.e.F.Local(lat, lon)
		d := math.Hypot(pos.Sub(me).Len(), alt-o.AltFt*geo.Ft)
		t := a.threats[id]
		if t == nil {
			t = &threat{pos: pos, last: pos, alt: alt, at: now, min: d, dist: d, mine: d < 150}
			a.threats[id] = t
			continue
		}
		dt := now.Sub(t.at).Seconds()
		if dt < 0.02 {
			continue
		}
		t.closing = 0.5*t.closing + 0.5*(t.dist-d)/dt
		v := pos.Sub(t.pos)
		t.seen++
		t.pos, t.alt, t.at, t.dist, t.min = pos, alt, now, d, math.Min(t.min, d)
		if t.mine || t.closing < 100 || t.seen < 4 || v.Len() < 1 {
			continue
		}
		to := me.Sub(pos)
		aim := to.Len() < 500 || math.Abs(geo.AngDiff(v.Hdg(), to.Hdg())) < 25 // pointing at you, lead included
		if !t.said && aim && d < 25*geo.Nm && d > 800 {
			t.said, t.clock = true, phrase.Clock(pos.Sub(me).Hdg(), o.Trk)
			hour, _, _ := strings.Cut(t.clock, " ")
			a.bord(byTrainer, fmt.Sprintf("Missile, %s, %s.", t.clock, phrase.Miles(d)), fmt.Sprintf("Missile, %s heures, %s.", hour, strings.Replace(phrase.Miles(d), "mile", "mille", 1)))
		} else if t.said && !t.near && aim && d < 2.5*geo.Nm {
			t.near = true
			a.bord(byTrainer, "Break now.", "Break maintenant.")
		}
	}
	for id, t := range a.threats {
		gone := !here[id]
		past := t.said && t.closing < -50 && t.dist > t.min+500
		if !gone && !past {
			continue
		}
		if gone && now.Sub(t.at) < 300*time.Millisecond {
			continue // one-frame gap
		}
		delete(a.threats, id)
		if past && !gone {
			a.threats[id] = &threat{pos: t.pos, at: now, mine: true, dist: t.dist, min: t.min} // already judged, no longer tracked
		}
		if !t.said {
			continue
		}
		// Gone while still closing, less than half a second away: hit.
		if gone && t.closing > 100 && t.dist < math.Max(250, t.closing*0.6) || t.min < 20 {
			a.bord(byTrainer, "You would have been hit.", "Tu aurais été touché.")
			a.note("vol", "Missile : touché, venu de "+strings.Replace(t.clock, " o'clock", " h", 1)+".", nil)
			continue
		}
		a.bord(byTrainer, fmt.Sprintf("Missile defeated, closest %d meters.", phrase.Round(t.min, 10)), fmt.Sprintf("Missile évité, passé à %d mètres.", phrase.Round(t.min, 10)))
		a.note("vol", fmt.Sprintf("Missile évité, passé à %d m.", phrase.Round(t.min, 10)), nil)
	}
}
