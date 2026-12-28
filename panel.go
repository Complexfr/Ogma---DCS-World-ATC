package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Fenêtre d'Ogma dans DCS : station, dernier message, phrase à dire, fréquences
// et boutons. OgmaPanel.lua l'affiche telle quelle ; tout se décide ici.

type panelState struct {
	file  string
	X, Y  int
	Open  bool
	dirty time.Time
	sent  string
	at    time.Time
	noted time.Time // défaut signalé par le bouton
}

func loadPanel(dir string) panelState {
	s := panelState{X: -1, Y: -1}
	b, _ := os.ReadFile(filepath.Join(dir, "fenetre-dcs.json"))
	if json.Unmarshal(b, &s) != nil {
		s = panelState{X: -1, Y: -1}
	}
	s.file = filepath.Join(dir, "fenetre-dcs.json")
	return s
}

// on retient la place de la fenêtre et si elle est ouverte (verrou tenu).
func (s *panelState) on(m exportMsg) {
	if m.K == "q" {
		s.X, s.Y = int(m.X), int(m.Y)
	} else {
		s.Open = m.OK != nil && *m.OK
	}
	s.dirty = time.Now()
}

const (
	panelCols    = 46
	panelButtons = 8
)

var panelSizes = map[string]int{"petit": 14, "moyen": 16, "grand": 21}

// panelKeys sont les raccourcis proposés ; le nom est celui qu'attend DCS.
var panelKeys = []string{"Ctrl+Shift+o", "Ctrl+Shift+g", "Ctrl+Alt+o", "Ctrl+Alt+g", ""}

func (a *App) panelTick(now time.Time) {
	s := &a.panel
	if !s.dirty.IsZero() && now.Sub(s.dirty) > 2*time.Second {
		s.dirty = time.Time{}
		b, _ := json.Marshal(s)
		replaceFile(s.file, b)
	}
	if !a.overlayLive() {
		return
	}
	size := panelSizes[a.cfg.SubsSize]
	open := 0
	if s.Open {
		open = 1
	}
	msg := fmt.Sprintf("W\t%s\t%d\t%d\t%d\t%d\t%s\n", a.cfg.Panel, size, s.X, s.Y, open, a.subTr("Ogma est fermé."))
	if a.cfg.Panel != "" {
		msg += strings.Join(a.panelBody(now), "\n")
	}
	if msg == s.sent && now.Sub(s.at) < 3*time.Second {
		return
	}
	s.sent, s.at = msg, now
	toOverlay(msg)
}

// panelBody écrit les lignes de la fenêtre : une lettre de couleur, puis le
// texte ; ou B, largeur, ordre, phrase et libellé d'un bouton (verrou tenu).
func (a *App) panelBody(now time.Time) (l []string) {
	clean := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")
	line := func(c, s string, most int) {
		w := wrap(clean.Replace(s), panelCols)
		for i, x := range w[:min(len(w), most)] {
			if i == most-1 && len(w) > most {
				x += " …"
			}
			l = append(l, c+x)
		}
	}
	p := a.own()
	tuned, on := a.tuned()
	if on {
		var st []string
		for _, f := range tuned {
			for _, h := range a.e.listeners([]float64{f}) {
				if s := fmt.Sprintf("%s  %.3f", a.e.heardName(h), f); !slices.Contains(st, s) {
					st = append(st, s)
				}
			}
		}
		if len(st) == 0 {
			line("r", a.subTr("Aucune station sur ta fréquence"), 1)
		}
		for _, s := range st[:min(len(st), 2)] {
			line("a", s, 1)
		}
	} else {
		svc := p.Svc
		if svc == "" {
			svc = svcTower
		}
		line("a", a.e.shown(p, svc), 1)
	}
	var atc, me string
	for i := len(a.log) - 1; i >= 0 && i > len(a.log)-40 && atc == ""; i-- {
		switch x := a.log[i]; {
		case x.Who == "atc":
			atc = x.Text
		case x.Who == "moi" && me == "":
			me = x.Text
		}
	}
	if me != "" {
		line("d", "« "+me+" »", 2)
	}
	if atc != "" {
		line("w", atc, 6)
	}
	h := Hint{}
	if !a.follower() { // sinon la situation est tenue par l'Ogma d'un ami
		h = a.e.Hint(p)
	}
	if h.Why != "" {
		line("g", a.subTr(h.Why), 2)
	}
	if a.e.slotted(p) {
		line("d", a.subTr("Créneau")+" "+a.e.clock(p.slot.at).Format("15:04"), 1)
	}
	f := a.lookF()
	line("a", a.lookName(), 1)
	var fr []string
	for _, x := range []struct {
		n string
		l []float64
	}{{"Sol", f.Freqs(svcGround)}, {"Tour", f.Freqs(svcTower)}, {"Approche", f.Freqs(svcApproach)}, {"ATIS", f.AtisFreqs()}} {
		if len(x.l) > 0 {
			fr = append(fr, fmt.Sprintf("%s %.3f", a.subTr(x.n), x.l[0]))
		}
	}
	for i := 0; i < len(fr); i += 2 {
		line("d", strings.Join(fr[i:min(i+2, len(fr))], " · "), 1)
	}
	if now.Sub(a.panel.noted) < 6*time.Second {
		line("g", a.subTr("Défaut noté."), 1)
	}

	n := 0
	button := func(wide int, id, say, label string) {
		if r := []rune(clean.Replace(label)); n < panelButtons {
			if most := panelCols / (2 - wide); len(r) > most {
				r = append(r[:most-1], '…')
			}
			l = append(l, fmt.Sprintf("B%d\t%s\t%s\t%s", wide, id, clean.Replace(say), string(r)))
			n++
		}
	}
	if h.Say != "" {
		button(1, "say", h.Say, h.Say)
	}
	for _, s := range a.panelAsks(p) {
		x := p.Callsign + ", " + s
		if a.e.French {
			x = p.Callsign + ", " + panelFr[s]
		}
		label := strings.TrimPrefix(x, p.Callsign+", ")
		if r := []rune(label); len(r) > 0 {
			label = strings.ToUpper(string(r[:1])) + string(r[1:])
		}
		button(0, "say", x, label)
	}
	button(1, "defaut", "", a.subTr("Signaler un défaut"))
	return
}

var panelFr = map[string]string{
	"affirm": "affirme", "negative": "négatif", "say again": "répétez", "standby": "attendez",
	"say altimeter": "demande le QNH", "say wind": "demande le vent", "say runway in use": "quelle est la piste en service",
	"going around": "remise de gaz", "runway in sight": "piste en vue", "inbound for landing": "arrivée pour atterrissage",
	"request vectors to final": "demande guidage radar", "radio check": "essai radio", "runway vacated": "piste dégagée",
	"request taxi to parking": "demande roulage vers le parking", "request start-up": "demande mise en route",
	"request taxi": "demande roulage", "ready for line-up": "prêt à m'aligner", "ready for departure": "prêt au départ",
}

// panelAsks sont les demandes courantes, selon la situation.
func (a *App) panelAsks(p *Pilot) []string {
	o := a.e.Tr.Own
	switch {
	case p.confirm != nil:
		return []string{"affirm", "negative", "say again", "standby"}
	case o != nil && !o.Ground && (p.Phase == phInbound || p.Phase == phPattern || p.Phase == phCleared):
		return []string{"say again", "say altimeter", "say wind", "going around", "runway in sight", "say runway in use"}
	case o != nil && !o.Ground:
		return []string{"say again", "say altimeter", "inbound for landing", "request vectors to final", "radio check", "say runway in use"}
	case p.Phase == phLineup:
		return []string{"say again", "ready for departure", "say wind", "standby"}
	case p.Phase == phRollout:
		return []string{"say again", "runway vacated", "request taxi to parking", "radio check"}
	case p.Phase == phNew || p.Phase == phStart || p.Phase == phLeft:
		return []string{"say again", "radio check", "request start-up", "request taxi", "say altimeter", "say runway in use"}
	}
	return []string{"say again", "ready for line-up", "say altimeter", "say wind", "request taxi to parking", "radio check"}
}

// panelClick traite un bouton cliqué dans DCS.
func (a *App) panelClick(id, say string) {
	switch say = strings.Join(strings.Fields(say), " "); {
	case id == "say" && say != "" && len(say) < 400:
		a.hear(say, "fenêtre dans DCS")
	case id == "defaut":
		a.mu.Lock()
		defer a.mu.Unlock()
		if err := a.noteDefect("", false); err != nil {
			a.logLine("info", "Défaut non enregistré : "+err.Error()+".", "")
			return
		}
		a.panel.noted = time.Now()
		a.logLine("info", "Défaut noté.", "")
	}
}

// ---- Démarrer avec DCS -----------------------------------------------------

func startFile(profile string) string {
	return filepath.Join(profile, "Scripts", "Ogma", "demarrer.txt")
}

// startPath refuse un chemin que la ligne de commande pourrait mal lire. DCS
// lit les fichiers sans connaître l'UTF-8 : il faut aussi un nom sans accent.
var startPath = regexp.MustCompile(`^[A-Za-z]:\\[^"%&^<>|\x00-\x1f\x7f-\x{10FFFF}]+\.[eE][xX][eE]$`)

func writeStart(profile string, on bool) error {
	f := startFile(profile)
	if !on {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return writeStartPath(f, plainPath(exe))
}

func writeStartPath(f, exe string) error {
	if !startPath.MatchString(exe) {
		os.Remove(f)
		return errors.New("le dossier d'Ogma contient un accent ou un signe que DCS ne sait pas lire : déplace-le")
	}
	if b, err := os.ReadFile(f); err == nil && string(b) == exe+"\r\n" {
		return nil
	}
	return replaceFile(f, []byte(exe+"\r\n"))
}

// setWithDCS applique la case « Démarrer Ogma avec DCS » (verrou tenu).
func (a *App) setWithDCS() (err error) {
	for _, d := range dcsProfiles() {
		if hookInstalled(d) || !a.cfg.WithDCS {
			if e := writeStart(d, a.cfg.WithDCS); e != nil {
				err = e
			}
		}
	}
	return
}
