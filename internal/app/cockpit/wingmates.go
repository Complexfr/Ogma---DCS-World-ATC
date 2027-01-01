package cockpit

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// Wingmates commands the AI wingmen of the mission.
type Wingmates struct {
	*core.Base
	Session *logs.Session

	Ia      iaState
	threats map[string]*threat // missiles coming at you
}

// The mission's AI aircraft: ATC holds them for you, an escort obeys your voice,
// missiles stop before impact. In solo, or in your own game even in "Shared" mode,
// and only if the option is ticked. Orders go through OgmaHook.lua, which only
// accepts those on its list.

type iaState struct {
	State   string // last reply from DCS: "ok", "client" or "ferme"
	At      time.Time
	asked   time.Time
	trained string // setting sent to the trainer
	sentAt  time.Time
	escort  bool
}

const byEscort = "Escort"

func IaSend(verb string, args ...string) {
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

func (a *Wingmates) iaLive() bool {
	return a.Cfg.AIOrders && a.Cfg.Source == "dcs" && a.Ia.State == "ok" && time.Since(a.Ia.At) < config.Dcs.MissionFresh
}

// IaMay: never with friends, the game belongs to someone else.
func (a *Wingmates) IaMay() bool { return a.iaLive() && !a.Grouped() }

func (a *Wingmates) IaText() string {
	switch {
	case !a.Cfg.AIOrders:
		return ""
	case a.Grouped():
		return "Coupé entre amis : sur le serveur d'un autre, les avions IA n'obéissent pas."
	case a.Cfg.Source != "dcs" || !a.OverlayLive():
		return "En attente de DCS."
	case time.Since(a.Ia.At) > config.Dcs.MissionFresh:
		return "DCS ne répond pas encore. Relance-le une fois si l'option vient d'être cochée."
	case a.Ia.State == "client":
		return "Tu es sur le serveur d'un autre : impossible d'y commander les avions."
	case a.Ia.State == "ferme":
		return "DCS interdit aux scripts de parler à la mission. Voir « Avions IA » dans le guide."
	}
	if a.Standby() {
		return "Prêt. Actif dès que ton Ogma contrôle."
	}
	return "Actif dans cette mission."
}

// IaTick keeps in touch with the mission (lock held, once per second).
func (a *Wingmates) IaTick(now time.Time) {
	if a.Cfg.AIOrders && a.Cfg.Source == "dcs" && now.Sub(a.Ia.asked) > config.Wingmates.AskEvery {
		a.Ia.asked = now
		IaSend("ping")
	}
	live := a.IaMay()
	a.E.Order = nil
	if live && !a.Standby() {
		a.E.Order = IaSend
	}
	if !live {
		a.Ia.trained = ""
		return
	}
	// The trainer setting is resent regularly: a new mission starts from scratch.
	want := map[bool]string{true: "1", false: "0"}[a.Cfg.Trainer]
	if want != a.Ia.trained || want == "1" && now.Sub(a.Ia.sentAt) > config.Wingmates.SendEvery {
		a.Ia.trained, a.Ia.sentAt = want, now
		IaSend("train", want, a.E.Tr.OwnPilot)
	}
}

// ---- Escort ----------------------------------------------------------------------

var reEscort = regexp.MustCompile(`^(?:hey |ok )?(?:escorte?s?|my escort|mon escorte|l'escorte)\b[ ,.:]*`)

// EscortHear handles "Escort, cover me" (lock held).
func (a *Wingmates) EscortHear(t string) bool {
	if nlu.RegexpHas(`\b(request|need|want|demande|besoin|veux|voudrais|call|send)\b.*\b(escorte?)\b`, t) && !strings.Contains(t, "mission") {
		a.escortCall()
		return true
	}
	m := reEscort.FindString(t)
	if m == "" {
		return false
	}
	t = strings.TrimSpace(t[len(m):])
	if !a.IaMay() {
		a.escortNo()
		return true
	}
	if t == "" || nlu.RegexpHas(`^(scramble|launch|take ?off|airborne|decoll\w*|arriv\w*)`, t) || !a.Ia.escort {
		a.escortCall()
		return true
	}
	for _, x := range nlu.EscortOrders {
		if nlu.RegexpHas(x.Re, t) {
			IaSend("order", x.What, a.E.Tr.OwnPilot)
			a.Ia.escort = x.What != "home"
			a.Bord(byEscort, x.En, x.Fr)
			return true
		}
	}
	a.Bord(byEscort, "Say again. Cover, attack, hold fire, orbit or go home.", "Répète. Couvre, attaque, ne tire pas, attends ou rentre.")
	return true
}

func (a *Wingmates) escortNo() {
	why := "l'option « Commander les avions IA » est coupée"
	if a.Cfg.AIOrders {
		why = strings.ToLower(a.IaText()[:1]) + a.IaText()[1:]
	}
	a.Add("info", "Escorte impossible : "+why, "")
}

func (a *Wingmates) escortCall() {
	if !a.IaMay() {
		a.escortNo()
		return
	}
	if o := a.E.Tr.Own; o == nil || o.Ground {
		a.Bord(byEscort, "Call us once you are airborne.", "Appelle-nous une fois en l'air.")
		return
	}
	IaSend("escort", map[bool]string{true: "1", false: "0"}[geo.ZoneOf[a.E.F].Old], a.E.Tr.OwnPilot)
	a.Ia.escort = true
	a.Bord(byEscort, "Two aircraft joining on your right side, we cover you.", "Deux avions te rejoignent à droite, on te couvre.")
}

// ---- Missile trainer ---------------------------------------------------------------

const byTrainer = "Instructor"

type threat struct {
	lat, lon   float64 // last position, which stays right if the airfield followed changes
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

// Missiles tracks the ones coming at you, ten times per second (lock held).
func (a *Wingmates) Missiles(m dcs.ExportMsg, now time.Time) {
	o := a.E.Tr.Own
	if !a.Cfg.Trainer || o == nil {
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
		here[id] = true
		a.followMissile(id, r, me, now)
	}
	for id, t := range a.threats {
		a.judgeMissile(id, t, !here[id], now)
	}
}

// followMissile updates a missile from its line in the export; me is your position.
func (a *Wingmates) followMissile(id string, r []any, me geo.Vec, now time.Time) {
	lat, _ := r[2].(float64)
	lon, _ := r[3].(float64)
	alt, _ := r[4].(float64)
	pos := a.E.F.Local(lat, lon)
	d := math.Hypot(pos.Sub(me).Len(), alt-a.E.Tr.Own.AltFt*geo.Ft)
	t := a.threats[id]
	if t == nil {
		a.threats[id] = &threat{lat: lat, lon: lon, alt: alt, at: now, min: d, dist: d, mine: d < 150}
		return
	}
	dt := now.Sub(t.at).Seconds()
	if dt < 0.02 {
		return
	}
	t.closing = 0.5*t.closing + 0.5*(t.dist-d)/dt
	v := pos.Sub(a.E.F.Local(t.lat, t.lon))
	t.seen++
	t.lat, t.lon, t.alt, t.at, t.dist, t.min = lat, lon, alt, now, d, math.Min(t.min, d)
	if t.mine || t.closing < 100 || t.seen < 4 || v.Len() < 1 {
		return
	}
	a.warnMissile(t, pos, v, me)
}

// warnMissile announces a missile coming at you, then the moment to turn; pos is
// its position, v its last move.
func (a *Wingmates) warnMissile(t *threat, pos, v, me geo.Vec) {
	to, d := me.Sub(pos), t.dist
	aim := to.Len() < 500 || math.Abs(geo.AngDiff(v.Hdg(), to.Hdg())) < 25 // pointing at you, lead included
	if !t.said && aim && d < config.Wingmates.MissileFrom && d > 800 {
		t.said, t.clock = true, phrase.Clock(pos.Sub(me).Hdg(), a.E.Tr.Own.Trk)
		hour, _, _ := strings.Cut(t.clock, " ")
		a.Bord(byTrainer, fmt.Sprintf("Missile, %s, %s.", t.clock, phrase.Miles(d)), fmt.Sprintf("Missile, %s heures, %s.", hour, strings.Replace(phrase.Miles(d), "mile", "mille", 1)))
	} else if t.said && !t.near && aim && d < config.Wingmates.MissileBreak {
		t.near = true
		a.Bord(byTrainer, "Break now.", "Break maintenant.")
	}
}

// judgeMissile says whether a missile hit, once it is gone or past you.
func (a *Wingmates) judgeMissile(id string, t *threat, gone bool, now time.Time) {
	past := t.said && t.closing < -50 && t.dist > t.min+500
	if !gone && !past {
		return
	}
	if gone && now.Sub(t.at) < config.Wingmates.MissileGone {
		return // one-frame gap
	}
	delete(a.threats, id)
	if past && !gone {
		a.threats[id] = &threat{lat: t.lat, lon: t.lon, at: now, mine: true, dist: t.dist, min: t.min} // already judged, no longer tracked
	}
	if !t.said {
		return
	}
	// Gone while still closing, less than half a second away: hit.
	if gone && t.closing > 100 && t.dist < math.Max(250, t.closing*0.6) || t.min < 20 {
		a.Bord(byTrainer, "You would have been hit.", "Tu aurais été touché.")
		a.Session.Note("vol", "Missile : touché, venu de "+strings.Replace(t.clock, " o'clock", " h", 1)+".", nil)
		return
	}
	a.Bord(byTrainer, fmt.Sprintf("Missile defeated, closest %d meters.", phrase.Round(t.min, 10)), fmt.Sprintf("Missile évité, passé à %d mètres.", phrase.Round(t.min, 10)))
	a.Session.Note("vol", fmt.Sprintf("Missile évité, passé à %d m.", phrase.Round(t.min, 10)), nil)
}
