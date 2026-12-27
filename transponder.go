package main

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
)

// Transpondeur de chaque avion : modes présents et, avec *, réglages que SRS lit
// dans le cockpit. Avions marqués * : relevé dans les scripts de SRS. Les autres :
// équipement de l'avion réel. « - » : aucun code à afficher, y compris les
// avions soviétiques, dont l'IFF n'a pas les modes 1 à 4.
var planeModes = func() (l []planeMode) {
	for _, s := range strings.Split(strings.TrimSpace(`
1234*: FA-18, EA-18G, F-15E, F-4E, M-2000, Mirage-F1, AH-64, F-16, A-10C, F-14
134*: C-101, F-100D, F-5E, JF-17, MB-339, SA342, UH-1H
34*: AJS37
123*: VSN_F104C
1234: AV8B, C-130J, CH-47, OH58D, UH-60, MH-60, SH-60, F-15C, A-10A, VSN_F4, T-45
123: F-104G, F-86F, A-4E, OH-6A, AH-6J, MH-6J, Hercules
3: MiG-29G, A-29B, Hawk, PUCARA, SK-60, SK60
-: MiG-15, MiG-19, MiG-21, MiG-29, Su-, J-11, Ka-50, Mi-8, Mi-24, L-39, Yak-52, Christen, P-47, P-51, TF-51, F4U, Bf-109, FW-190, Spitfire, Mosquito, La-7, I-16
`), "\n") {
		m, types, _ := strings.Cut(s, ": ")
		for _, t := range strings.Split(types, ", ") {
			l = append(l, planeMode{strings.ToUpper(t), strings.Trim(m, "*-"), strings.HasSuffix(m, "*")})
		}
	}
	// Le nom le plus précis d'abord : MiG-29G avant MiG-29.
	slices.SortStableFunc(l, func(a, b planeMode) int { return len(b.key) - len(a.key) })
	return
}()

type planeMode struct {
	key, modes string
	read       bool
}

// modesOf donne les modes d'un avion. Type inconnu : mode 3 seul, le plus courant.
func modesOf(typ string) (modes string, read bool) {
	u := strings.ToUpper(typ)
	for _, x := range planeModes {
		if strings.HasPrefix(u, x.key) {
			return x.modes, x.read
		}
	}
	return "3", false
}

// hasMode dit si l'avion du pilote peut afficher un mode, sauf panne annoncée.
func (e *Engine) hasMode(p *Pilot, m string) bool {
	modes := "3"
	if o := e.track(p); o != nil {
		modes, _ = modesOf(o.Type)
	}
	return strings.Contains(modes, m) && !strings.Contains(p.NoMode, m)
}

// noXP : ni code ni ident possibles, à cause de l'époque ou de l'avion.
func (e *Engine) noXP(p *Pilot) bool { return e.zone(p).Old || !e.hasMode(p, "3") }

// org nomme l'organisme qui suit le pilote. Sol, tour et approche d'un terrain
// n'en font qu'un : ils se partagent le même code.
func (e *Engine) org(p *Pilot) string {
	if routeSvc(p.Svc) {
		return e.zone(p).station(p.Svc)
	}
	return e.F.Name
}

// milModes ajoute les modes militaires : 1 (mission, deux chiffres), 2 (avion,
// réglé au sol) et 4 (chiffré, sans code). Vide pour un avion qui n'en a pas.
func (e *Engine) milModes(p *Pilot, ground bool) string {
	s := ""
	if p.M1 = ""; e.hasMode(p, "1") {
		p.M1 = fmt.Sprintf("%d%d", 1+rand.Intn(7), rand.Intn(4))
		s += ", mode 1 code " + p.M1
	}
	if ground && e.hasMode(p, "2") {
		s += ", mode 2 code " + newSquawk()
	}
	if p.M4 = e.hasMode(p, "4"); p.M4 {
		s += ", mode 4 on"
	}
	return s
}

// groundCode donne le code au sol, une fois par terrain. L'approche le garde.
func (e *Engine) groundCode(p *Pilot) string {
	if p.Code != "" && p.CodeBy == e.org(p) || e.noXP(p) {
		return ""
	}
	p.Code, p.CodeV, p.CodeBy = p.squawk(), false, e.org(p)
	return "squawk " + p.Code + ", "
}

var (
	reModeOnly = regexpMust(`\b(?:only (?:have |got )?mode ([1-4])|mode ([1-4]) only)\b`)
	reModeOut  = regexpMust(`\bmode ([1-4])\b`)
	reModeSaid = regexpMust(`\bmode [1-4]( code \d+)?( \d{2}\b)?`)
)

// modeOut retient ce que le pilote dit ne pas avoir, et l'ATC ne le demande plus.
func (e *Engine) modeOut(p *Pilot, q Parsed) {
	if m := reModeOnly.FindStringSubmatch(q.Norm); m != nil {
		keep := m[1] + m[2]
		p.NoMode = strings.ReplaceAll("1234", keep, "")
		e.say(p, "", "", "roger, mode %s only", keep)
	} else if m := reModeOut.FindStringSubmatch(q.Norm); m != nil && m[1] != "3" {
		p.NoMode += m[1]
		e.say(p, "", "", "roger, negative mode %s", m[1])
	} else {
		p.NoMode = "1234"
		e.say(p, "", "", "roger, negative transponder, identified by position")
	}
	if !e.hasMode(p, "1") {
		p.M1 = ""
	}
	p.M4 = p.M4 && e.hasMode(p, "4")
	if !e.hasMode(p, "3") {
		p.Code, p.CodeV, p.CodeBy, p.XP = "", false, e.org(p), XPDR{Ided: true}
	}
}

// checkModes vérifie les modes militaires que SRS lit dans le cockpit.
func (e *Engine) checkModes(p *Pilot, o *Track) {
	if _, read := modesOf(o.Type); !read || p.Svc != svcMilitary {
		return
	}
	switch {
	case p.M4 && !e.XPM4:
		e.say(p, "", "", "mode 4 not observed, check mode 4")
	case p.M1 != "" && e.XPM1 < 0:
		e.say(p, "", "", "mode 1 not observed, mode 1 code %s", p.M1)
	case p.M1 != "" && fmt.Sprintf("%02d", e.XPM1) != p.M1:
		e.say(p, "", "", "confirm mode 1 code %s, I read %02d", p.M1, e.XPM1)
	}
	p.M1, p.M4 = "", false // une seule remarque par organisme
}

// SetModes reçoit les modes 1 et 4 lus par SRS (mode 1 négatif s'il est éteint).
func (e *Engine) SetModes(m1 int, m4 bool) { e.XPM1, e.XPM4 = m1, m4 }

// squawk tire un code que ce pilote n'a pas eu récemment.
func (p *Pilot) squawk() string {
	for {
		s := newSquawk()
		if slices.Contains(p.codes, s) {
			continue
		}
		if p.codes = append(p.codes, s); len(p.codes) > 30 {
			p.codes = p.codes[1:]
		}
		return s
	}
}
