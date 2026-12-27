package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Avions IA de la mission : l'ATC les met en attente pour toi, une escorte
// t'obéit à la voix, les missiles s'arrêtent avant l'impact. En solo, ou sur ta
// propre partie même en Partagé, et seulement si l'option est cochée. Les ordres passent par
// OgmaHook.lua, qui n'accepte que ceux de sa liste.

type iaState struct {
	state   string // dernière réponse de DCS : "ok", "client" ou "ferme"
	at      time.Time
	asked   time.Time
	trained string // réglage envoyé à l'entraîneur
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
	toOverlay("X\t" + verb + "\t" + strings.Join(args, "\t"))
}

func (a *App) iaLive() bool {
	return a.cfg.AIOrders && a.cfg.Source == "dcs" && a.ia.state == "ok" && time.Since(a.ia.at) < 15*time.Second
}

// iaMay : jamais entre amis, la partie est celle d'un autre.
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

// iaTick garde le contact avec la mission (verrou tenu, une fois par seconde).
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
	// L'entraîneur est redit régulièrement : une mission neuve repart de zéro.
	want := map[bool]string{true: "1", false: "0"}[a.cfg.Trainer]
	if want != a.ia.trained || want == "1" && now.Sub(a.ia.sentAt) > 20*time.Second {
		a.ia.trained, a.ia.sentAt = want, now
		iaSend("train", want, a.e.Tr.OwnPilot)
	}
}

// ---- Trafic IA mis en attente ----------------------------------------------------

type iaHold struct {
	name string
	call string
	at   time.Time
}

// iaTraffic écarte les avions IA quand tu es prioritaire, puis les relâche.
func (e *Engine) iaTraffic() {
	p := e.Pilots["own"]
	if e.Order == nil || p == nil {
		return
	}
	o, now := e.track(p), e.Now()
	if o == nil {
		return
	}
	urgent := p.Phase == phInbound || p.Phase == phPattern || p.Phase == phCleared || p.IFR.App != ""
	near := o.Pos.Sub(e.F.Center()).Len() < 12*nm
	wait := o.Ground && (p.Phase == phHold || p.Phase == phLineup || p.Phase == phTakeoff)
	if e.iaHolds == nil {
		e.iaHolds = map[string]iaHold{}
	}
	if !wait && !(urgent && near && !o.Ground) {
		for id, h := range e.iaHolds {
			if p.Phase == phRollout && o.onRunway(e.F) {
				return
			}
			delete(e.iaHolds, id)
			e.Order("go", h.name)
			e.iaSay(h.call, "resume approach", "resuming approach")
			return // un à la fois
		}
		return
	}
	for id, h := range e.iaHolds {
		if now.Sub(h.at) > 5*time.Minute { // la mission l'a déjà relâché
			delete(e.iaHolds, id)
		}
	}
	if wait && now.Sub(p.lastAt) < 5*time.Second || len(e.iaHolds) >= 3 || now.Sub(e.iaAt) < 8*time.Second {
		return
	}
	for _, t := range e.others(p) {
		if _, ok := e.iaHolds[t.ID]; ok || t.Ground || t.Pilot == "" || helo(t.Type) || t.GS < 80 || t.agl(e.F) < 700 || e.sideOf(t) == "hostile" || e.heldBy(t) || e.Human != nil && e.Human(t) {
			continue
		}
		leg, d := t.Leg(e.F, p.Rwy)
		if leg == "" || d < 3*nm {
			continue
		}
		if wait && t.eta(d) > 240 {
			continue
		}
		if !wait {
			mine := o.Pos.Sub(e.F.Center()).Len()
			if _, x := o.Leg(e.F, p.Rwy); x > 0 {
				mine = x
			}
			if s := t.eta(d) - o.eta(mine); math.Abs(s) > 90 {
				continue
			}
		}
		c := e.chatCall(t)
		e.iaHolds[t.ID], e.iaAt = iaHold{t.Pilot, c, now}, now
		e.Order("hold", t.Pilot)
		e.iaSay(c, "orbit present position, priority traffic", "orbiting present position")
		return
	}
}

// heldBy : un autre joueur fait déjà attendre cet avion.
func (e *Engine) heldBy(t *Track) bool {
	return slices.ContainsFunc(e.Peers, func(x *Engine) bool { _, ok := x.iaHolds[t.ID]; return ok && x != e })
}

// iaSay fait entendre l'échange sur la fréquence de la tour.
func (e *Engine) iaSay(call, atc, reply string) {
	p := e.Pilots["own"]
	q := *p
	q.Svc = svcTower
	e.iaLines = append(e.iaLines, Line{Who: e.F.Name + " Tower", Text: call + ", " + atc, Voice: e.seatVoice(&q)},
		Line{Who: call, Text: reply + ", " + call, Pilot: true, Voice: clearVoices[hash(call)%len(clearVoices)]})
}

// ---- Escorte ---------------------------------------------------------------------

var reEscort = regexp.MustCompile(`^(?:hey |ok )?(?:escorte?s?|my escort|mon escorte|l'escorte)\b[ ,.:]*`)

var escortOrders = []struct{ re, what, en, fr string }{
	{`\b(home|rtb|return|go back|land|dismiss\w*|released|rentre\w*|retour\w*|base|terrain|libere\w*|merci)\b`, "home", "Copy, heading home.", "Reçu, on rentre."},
	{`\b(hold fire|weapons? (tight|hold|safe)|cease|stop (attack|shooting)|do not (fire|shoot)|cessez|halte|ne tire\w*|arrete\w*)\b`, "quiet", "Holding fire, staying with you.", "On ne tire plus, on reste avec toi."},
	{`\b(orbit|hold|wait|stay here|anchor|attend\w*|orbite\w*|reste\w* ici|patient\w*)\b`, "orbit", "Holding here.", "On attend ici."},
	{`\b(attack\w*|engage\w*|weapons? free|fire|kill|clear (him|them|the)|go get|attaqu\w*|tire\w*|feu|degage\w* (le|la|les))\b`, "attack", "Engaging.", "On engage."},
	{`\b(cover|join|rejoin|follow|form|close|with me|protect|escort|come back|couvr\w*|rejoin\w*|rejoign\w*|suis|suivez|suivre|proteg\w*|revien\w*|rassembl\w*)\b`, "cover", "Joining you, we cover you.", "On te rejoint, on te couvre."},
}

// escortHear traite « Escort, cover me » (verrou tenu).
func (a *App) escortHear(t string) bool {
	if regexpHas(`\b(request|need|want|demande|besoin|veux|voudrais|call|send)\b.*\b(escorte?)\b`, t) && !strings.Contains(t, "mission") {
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
	if t == "" || regexpHas(`^(scramble|launch|take ?off|airborne|decoll\w*|arriv\w*)`, t) || !a.ia.escort {
		a.escortCall()
		return true
	}
	for _, x := range escortOrders {
		if regexpHas(x.re, t) {
			iaSend("order", x.what, a.e.Tr.OwnPilot)
			a.ia.escort = x.what != "home"
			a.bord(byEscort, x.en, x.fr)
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
	iaSend("escort", map[bool]string{true: "1", false: "0"}[zoneOf[a.e.F].Old], a.e.Tr.OwnPilot)
	a.ia.escort = true
	a.bord(byEscort, "Two aircraft joining on your right side, we cover you.", "Deux avions te rejoignent à droite, on te couvre.")
}

// ---- Entraîneur missile ------------------------------------------------------------

const byTrainer = "Instructor"

type threat struct {
	pos, last  Vec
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

// missiles suit ceux qui viennent vers toi, dix fois par seconde (verrou tenu).
func (a *App) missiles(m exportMsg, now time.Time) {
	o := a.e.Tr.Own
	if !a.cfg.Trainer || o == nil {
		a.threats = nil
		return
	}
	if a.threats == nil {
		a.threats = map[string]*threat{}
	}
	me := o.Pos.Add(dirVec(o.Trk).Mul(o.GS * kt * now.Sub(o.Seen).Seconds()))
	here := map[string]bool{}
	for _, r := range m.L {
		if len(r) < 7 {
			continue
		}
		if k, _ := r[6].(float64); k != 4 { // missiles seulement
			continue
		}
		id, _ := r[0].(string)
		lat, _ := r[2].(float64)
		lon, _ := r[3].(float64)
		alt, _ := r[4].(float64)
		here[id] = true
		pos := a.e.F.Local(lat, lon)
		d := math.Hypot(pos.Sub(me).Len(), alt-o.AltFt*ft)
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
		aim := to.Len() < 500 || math.Abs(angDiff(v.Hdg(), to.Hdg())) < 25 // pointe vers toi, avance comprise
		if !t.said && aim && d < 25*nm && d > 800 {
			t.said, t.clock = true, clock(pos.Sub(me).Hdg(), o.Trk)
			hour, _, _ := strings.Cut(t.clock, " ")
			a.bord(byTrainer, fmt.Sprintf("Missile, %s, %s.", t.clock, miles(d)), fmt.Sprintf("Missile, %s heures, %s.", hour, strings.Replace(miles(d), "mile", "mille", 1)))
		} else if t.said && !t.near && aim && d < 2.5*nm {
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
			continue // trou d'une image
		}
		delete(a.threats, id)
		if past && !gone {
			a.threats[id] = &threat{pos: t.pos, at: now, mine: true, dist: t.dist, min: t.min} // jugé, plus suivi
		}
		if !t.said {
			continue
		}
		// Disparu en se rapprochant encore, à moins d'une demi-seconde : touché.
		if gone && t.closing > 100 && t.dist < math.Max(250, t.closing*0.6) || t.min < 20 {
			a.bord(byTrainer, "You would have been hit.", "Tu aurais été touché.")
			a.note("vol", "Missile : touché, venu de "+strings.Replace(t.clock, " o'clock", " h", 1)+".", nil)
			continue
		}
		a.bord(byTrainer, fmt.Sprintf("Missile defeated, closest %d meters.", round(t.min, 10)), fmt.Sprintf("Missile évité, passé à %d mètres.", round(t.min, 10)))
		a.note("vol", fmt.Sprintf("Missile évité, passé à %d m.", round(t.min, 10)), nil)
	}
}
