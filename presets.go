package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Canaux préréglés de l'avion. DCS ne les donne pas à l'export : ils viennent du
// fichier de la mission chargée, lu par OgmaHook.lua. Un contrôleur militaire
// envoie alors le pilote sur un canal, et non sur une fréquence.

type presetBook struct {
	At     time.Time
	Types  map[string][][]float64 // par type d'avion, quand tous ont les mêmes ; radio, puis canal
	Own    [][]float64            // ceux de l'avion du joueur de ce PC, 0 si le canal est vide
	Type   string
	Src    string
	Busy   []float64 // fréquences prises par les autres vols et navires de la mission
	Side   map[string]float64
	Mil    map[*Zone]float64
	dealt  string // situation de la dernière distribution
	logged string
}

// noPresets : avions dont la numérotation du cockpit n'est pas confirmée.
var noPresets = map[string]bool{"MiG-21Bis": true} // sélecteur de 0 à 19, mission de 1 à 20

func goodPresets(l [][]float64) bool {
	return slices.ContainsFunc(l, func(r []float64) bool { return slices.ContainsFunc(r, func(f float64) bool { return f > 0 }) })
}

func (a *App) onPresets(m exportMsg) {
	if a.cfg.Source != "dcs" || m.Type == "" || noPresets[m.Type] || !goodPresets(m.Ch) {
		return
	}
	b := &a.presets
	if b.Types == nil {
		b.Types = map[string][][]float64{}
	}
	b.At, b.Busy = time.Now(), m.Av
	if m.Own == nil || !*m.Own {
		b.Types[m.Type] = m.Ch
	} else {
		b.Own, b.Type, b.Src = m.Ch, m.Type, "mission"
		if m.Dtc != "" && m.File != "" {
			if a.dtcKey != m.File+"\n"+m.Dtc {
				a.dtcKey, a.dtcCh = m.File+"\n"+m.Dtc, dtcPresets(m.File, m.Type, strings.Split(m.Dtc, "|"))
			}
			if a.dtcCh != nil {
				b.Own, b.Src = a.dtcCh, "cartouche DTC"
			}
		}
		if s := fmt.Sprint(b.Type, " ", b.Src, " ", b.Own); s != b.logged {
			b.logged = s
			log.Printf("Presets : %s", s)
		}
	}
	a.setBook()
}

// setBook donne les canaux au contrôle, ou les retire si l'option est coupée.
func (a *App) setBook() {
	a.e.Presets = nil
	if a.cfg.Presets && a.cfg.Source == "dcs" && !a.presets.At.IsZero() {
		a.e.Presets = &a.presets
		a.e.dealChannels()
	}
}

func (a *App) stalePresets(now time.Time) {
	if !a.presets.At.IsZero() && now.Sub(a.presets.At) > 15*time.Second {
		a.presets = presetBook{logged: a.presets.logged}
		a.setBook()
	}
}

// dtcPresets lit les canaux de la cartouche chargée au départ, rangée dans le
// fichier de la mission. Rien si plusieurs cartouches conviennent.
func dtcPresets(file, plane string, names []string) (out [][]float64) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil
	}
	defer z.Close()
	n := 0
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, "DTC/") || f.UncompressedSize64 > 20<<20 {
			continue
		}
		r, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(r, 20<<20))
		r.Close()
		var d struct {
			Type, Name string
			Data       struct {
				COMM map[string]map[string]struct{ Freq, Frequency float64 }
			}
		}
		if err != nil || json.Unmarshal(b, &d) != nil || d.Type != plane {
			continue
		}
		if !slices.Contains(names, d.Name) && !slices.Contains(names, strings.TrimSuffix(path.Base(f.Name), ".dtc")) {
			continue
		}
		l := [][]float64{nil, nil}
		for i := range l {
			for k, c := range d.Data.COMM[fmt.Sprintf("COMM%d", i+1)] {
				ch, err := strconv.Atoi(strings.TrimPrefix(k, "Channel_"))
				if err != nil || ch < 1 || ch > 99 {
					continue
				}
				for len(l[i]) < ch {
					l[i] = append(l[i], 0)
				}
				l[i][ch-1] = max(c.Freq, c.Frequency)
			}
		}
		if goodPresets(l) {
			out = l
			n++
		}
	}
	if n != 1 {
		return nil
	}
	return out
}

// presets donne les canaux de l'avion du pilote ; nil si on ne les connaît pas.
func (e *Engine) presets() [][]float64 {
	b, o := e.Presets, e.Tr.Own
	if b == nil || o == nil {
		return nil
	}
	if !e.Guest && b.Own != nil && b.Type == o.Type {
		return b.Own
	}
	return b.Types[o.Type]
}

func sameFreq(a, b float64) bool { return math.Abs(a-b) < 0.012 }

// channelOf cherche un canal réglé sur l'une des fréquences.
func channelOf(pre [][]float64, freqs []float64, bad map[float64]bool) (radio, ch int, f float64) {
	for r, l := range pre {
		for i, x := range l {
			if x > 0 && !bad[x] && slices.ContainsFunc(freqs, func(v float64) bool { return sameFreq(v, x) }) {
				return r + 1, i + 1, x
			}
		}
	}
	return 0, 0, 0
}

// dealChannels donne aux stations militaires les canaux libres de l'avion : leurs
// fréquences sont un choix d'Ogma, une mission ne peut pas les prévoir. Les canaux
// des terrains les plus proches restent aux tours.
func (e *Engine) dealChannels() {
	b := e.Presets
	if b == nil || e.Guest {
		return
	}
	pre := e.presets()
	key := fmt.Sprint(e.F.Map, pre, b.Busy)
	if key == b.dealt {
		return
	}
	e.badCh = nil
	b.dealt, b.Side, b.Mil = key, map[string]float64{}, map[*Zone]float64{}
	if pre == nil || sideFreqs[e.F.Map] == nil {
		return
	}
	type free struct{ f, d float64 }
	var l []free
	for _, r := range pre {
	next:
		for _, x := range r {
			// AM, VHF ou UHF aéronautique ; jamais la détresse
			if x < 118 || x > 156 && x < 225 || x > 400 || math.Abs(x-121.5) < 0.1 || math.Abs(x-243) < 0.1 {
				continue
			}
			for _, v := range b.Busy {
				if math.Abs(v-x) < 0.05 {
					continue next
				}
			}
			if slices.ContainsFunc(l, func(v free) bool { return sameFreq(v.f, x) }) {
				continue
			}
			d := math.Inf(1)
			for _, f := range fields {
				if f.Map != e.F.Map {
					continue
				}
				for _, svc := range []string{svcTower, svcGround, svcApproach} {
					if slices.ContainsFunc(f.Freqs(svc), func(v float64) bool { return math.Abs(v-x) < 0.05 }) {
						d = min(d, f.Local(e.F.Geo(e.Tr.Own.Pos)).Len())
					}
				}
			}
			if d > 60*nm {
				l = append(l, free{x, d})
			}
		}
	}
	slices.SortStableFunc(l, func(a, b free) int {
		switch {
		case a.d > b.d:
			return -1
		case a.d < b.d:
			return 1
		}
		return 0
	})
	take := func() float64 {
		f := l[0].f
		l = l[1:]
		return f
	}
	// L'essentiel d'abord : les canaux libres peuvent manquer.
	home := zoneOf[e.F]
	if len(l) > 0 && !home.Old {
		b.Mil[home] = take()
	}
	for _, svc := range sideSvcs {
		if len(l) > 0 {
			b.Side[svc] = take()
		}
	}
	for _, z := range zones {
		if z.Map == e.F.Map && z != home && !z.Old && len(l) > 0 {
			b.Mil[z] = take()
		}
	}
}

// zoneFreqs et stationFreqs : fréquences écoutées, canal de l'avion compris.
func (e *Engine) zoneFreqs(z *Zone, svc string) []float64 {
	l := z.freqs(svc)
	if e.Presets != nil && svc == svcMilitary && e.Presets.Mil[z] > 0 {
		l = append(slices.Clip(l), e.Presets.Mil[z])
	}
	return l
}

func (e *Engine) stationFreqs(svc string) []float64 {
	l := sideFreqs[e.F.Map][svc]
	if e.Presets != nil && e.Presets.Side[svc] > 0 {
		l = append(slices.Clip(l), e.Presets.Side[svc])
	}
	return l
}

// pushed est le dernier changement de fréquence demandé.
type pushed struct {
	name      string
	at        time.Time
	freq      string
	mhz       float64 // fréquence du canal
	radio, ch int     // 0 : donné en fréquence
}

func freqWords(f float64) string {
	s := strings.TrimRight(fmt.Sprintf("%.3f", f), "0")
	if strings.HasSuffix(s, ".") {
		s += "0"
	}
	return s
}

func (c *pushed) channel() string {
	if c.radio > 1 {
		return fmt.Sprintf("radio %d channel %d", c.radio, c.ch)
	}
	return fmt.Sprintf("channel %d", c.ch)
}

// contact dit de passer sur une autre position : par un canal si c'est un
// contrôleur militaire qui parle et si l'avion en a un, sinon par la fréquence.
func (e *Engine) contact(p *Pilot, name string, freqs []float64) string {
	c := pushed{name: name, at: e.Now(), freq: freqWords(freqs[0])}
	if p.Svc == svcMilitary || sideSvc(p.Svc) && p.Svc != svcGuard {
		c.radio, c.ch, c.mhz = channelOf(e.presets(), freqs, e.badCh)
	}
	e.push = c
	if c.ch > 0 {
		return "contact " + name + ", push " + c.channel()
	}
	return "contact " + name + " on " + c.freq
}

// dial dit au pilote, en français, quoi régler pour suivre le dernier transfert.
func (e *Engine) dial(name, freq string) string {
	if c := &e.push; c.ch > 0 && c.name == name {
		s := fmt.Sprintf("le canal %d (%s)", c.ch, freqWords(c.mhz))
		if c.radio > 1 {
			s += fmt.Sprintf(" de la radio %d", c.radio)
		}
		return s
	}
	return freq
}

const (
	chWords  = `(?:presets?|pre sets?|present|percent|deprecate|channels?|buttons?|canal|canaux|prereglages?)`
	badWords = `(?:wrong|bad|incorrect|invalid|no good|not (?:good|right|correct|set|programmed|valid|working)|isn ?t|doesn ?t|does not|unable|negative|don ?t have|do not have|no|mauvais\w*|faux|fausse|pas (?:le )?bons?|pas (?:la )?bonne|incorrecte?s?|n ?est pas|n ?ai pas|errone)`
)

var (
	reBadPreset = regexpMust(`\b` + badWords + `\b(?: \w+){0,3} ` + chWords + `\b|\b` + chWords + `\b(?: \w+){0,4} ` + badWords + `\b`)
	reSayFreq   = regexpMust(`\b(?:say|save|safe|say again|what is|what s|whats|confirm|give me|request|need|which|what) (?:me )?(?:the |your |that |his |their )?(?:radio |preset )?(?:frequency|freq)\b|\b(?:donne\w*|quelle|confirme\w*|repete\w*|demande|besoin de)(?: moi)?(?: est)?(?: la| de la| votre| ta)? frequence\b`)
	reChannel   = regexpMust(`\b(?:` + chWords + `|push|pushing|passe|je passe)$`)
)

func noAccents(s string) string {
	return strings.Map(func(r rune) rune {
		if x, ok := plain[r]; ok {
			return x
		}
		return r
	}, s)
}

// saidChannel lit le numéro de canal dit par le pilote, 0 s'il n'y en a pas. Le
// texte normalisé ne convient pas : l'indicatif y emporte les chiffres voisins.
func saidChannel(text string) int {
	w := strings.Fields(strings.NewReplacer(",", " , ", ".", " , ", "-", " ").Replace(strings.ToLower(text)))
	for i := 1; i < len(w); i++ {
		if !reChannel.MatchString(w[i-1]) {
			continue
		}
		s := ""
		for _, x := range w[i:] {
			if v, ok := numWords[x]; ok {
				x = v
			}
			if _, err := strconv.Atoi(x); err != nil || len(s)+len(x) > 2 {
				break
			}
			s += x
		}
		if n, _ := strconv.Atoi(s); n > 0 {
			return n
		}
	}
	return 0
}

// presetTalk traite les réponses à un changement de canal : collationnement,
// canal faux, demande de la fréquence. Vrai si le message s'arrête là.
func (e *Engine) presetTalk(p *Pilot, norm, text, raw string) bool {
	c := &e.push
	if c.name == "" || e.Now().Sub(c.at) > 3*time.Minute {
		return false
	}
	t := norm + " . " + strings.Join(strings.Fields(strings.NewReplacer("'", " ", "’", " ", "-", " ", ",", " ", ".", " ").Replace(strings.ToLower(noAccents(raw)))), " ")
	if strings.Contains(t, "tacan") {
		return false
	}
	bad := c.ch > 0 && (reBadPreset.MatchString(t) || norm == "negative")
	if bad || reSayFreq.MatchString(t) {
		f := c.freq
		if c.ch > 0 {
			f = freqWords(c.mhz)
		}
		if bad {
			if e.badCh == nil {
				e.badCh = map[float64]bool{}
			}
			e.badCh[c.mhz] = true
			c.ch, c.freq = 0, f
		}
		c.at = e.Now()
		e.say(p, "contact", "", "roger, contact %s on %s", c.name, f)
		return true
	}
	if n := saidChannel(text); n > 0 && c.ch > 0 && e.Now().Sub(c.at) < time.Minute {
		if n != c.ch {
			e.say(p, "contact", "", "negative, contact %s, push %s", c.name, c.channel())
		}
		return true
	}
	return false
}

// channelList montre dans la fenêtre les canaux où une station écoute.
func (e *Engine) channelList() []map[string]any {
	out, pre := []map[string]any{}, e.presets()
	if pre == nil {
		return out
	}
	for r, l := range pre {
		for i, x := range l {
			if x <= 0 {
				continue
			}
			who := ""
			for _, h := range e.listeners([]float64{x}) {
				if who != "" {
					who += ", "
				}
				who += e.heardName(h)
			}
			out = append(out, map[string]any{"radio": r + 1, "ch": i + 1, "freq": fmt.Sprintf("%.3f", x), "heard": who, "bad": e.badCh[x]})
		}
	}
	return out
}
