package main

import (
	_ "embed"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// L'équipe qui te parle sans radio : le copilote, le chef de piste et le
// lecteur de checklists. Ils répondent quelle que soit la fréquence.

const (
	byCopilot = "Copilote"
	byChief   = "Chef de piste"
)

const (
	copRead = "collationne" // répète les consignes de l'ATC
	copAll  = "tout"        // fait aussi les annonces attendues
)

type crewState struct {
	said    map[string]time.Time // phrases déjà émises par le copilote
	phrase  string               // phrase attendue, et depuis quand
	since   time.Time
	quiet   bool // le message en cours vient du copilote : pas de note
	run     *checkRun
	runAt   time.Time
	marshal bool
	mSaid   string
	mAt     time.Time
	mDist   float64
	lists   []checkPlane
}

var (
	reCopilot = regexp.MustCompile(`^(?:hey |ok |okay )?(?:co-? ?pilote?|copilots?|cope pilot|co pilot|rio|wso|wizzo)\b[ ,.:]*`)
	reChief   = regexp.MustCompile(`^(?:hey |ok )?(?:(?:ground )?crew chief|crewchief|chief|ground crew|marshall?er|chef(?: de piste)?|mecano|mecanicien|equipe au sol|placeur)\b[ ,.:]*`)
	reCheckL  = regexp.MustCompile(`\bcheck ?-?lists?\b|\bliste de verification\b`)
	reCheckOK = regexp.MustCompile(`\b(check\w*|set|done|complete\w*|next|ok|okay|verifie\w*|fait\w*|regle\w*|suivant\w*|affirm\w*|roger)\b`)
)

// bord fait parler l'équipe, dans la langue de l'ATC (verrou tenu).
func (a *App) bord(who, en, fr string) {
	t := en
	if a.frenchOn() {
		t = fr
	}
	a.add("bord", t, who)
	if a.syn == nil {
		a.subtitle(who, t, 'g', readTime(t))
	}
	select {
	case a.speech <- speech{text: t, who: who, epoch: a.epoch, by: who}:
	default:
	}
}

// crewVoice donne à chacun sa voix, distincte de celles de l'ATC.
func crewVoice(by string, french bool) int {
	if french {
		return -1 - hash(by)%6
	}
	return clearVoices[hash(by)%len(clearVoices)]
}

// crewHear traite ce qui s'adresse à l'équipe. Vrai si le message n'est pas
// pour la radio (verrou tenu).
func (a *App) crewHear(text string) bool {
	t := strings.TrimSpace(reFrSpace.ReplaceAllString(frPlainText.Replace(strings.ToLower(text)), " "))
	if reCheckL.MatchString(t) {
		a.checkAsk(t)
		return true
	}
	if m := reCopilot.FindString(t); m != "" {
		a.copilotAsk(strings.TrimSpace(t[len(m):]))
		return true
	}
	if m := reChief.FindString(t); m != "" {
		a.chiefAsk(strings.TrimSpace(t[len(m):]))
		return true
	}
	if a.escortHear(t) {
		return true
	}
	if a.crew.run != nil && parse(text, a.own().accepted(), nil, a.e.F).Callsign == "" {
		return a.checkReply(t)
	}
	return false
}

// ---- Copilote ------------------------------------------------------------------

func (a *App) copilotAsk(t string) {
	has := func(re string) bool { return regexpHas(re, t) }
	switch {
	case t == "":
		a.bord(byCopilot, "Go ahead.", "Je t'écoute.")
	case has(`\b(my radios?|i have the radios?|i take the radios?|stop talking|je (reprends|prends) la radio|ma radio|coupe)\b`):
		a.setCopilot("")
		a.bord(byCopilot, "Your radio.", "À toi la radio.")
	case has(`\b(your radios?|take the radios?|you have the radios?|handle the radios?|prends? la radio|gere la radio|occupe toi de la radio)\b`):
		a.setCopilot(copAll)
		a.bord(byCopilot, "I have the radio.", "Je prends la radio.")
	case has(`\b(read ?backs?|read back only|collationn\w+)\b`):
		a.setCopilot(copRead)
		a.bord(byCopilot, "I will read back for you.", "Je collationne pour toi.")
	case has(`\b(what did (he|she|they|tower|approach|ground) say|qu'?est ce qu'?il a dit|il a dit quoi)\b`):
		if l := a.own().last; l != "" {
			a.bord(byCopilot, "He said, "+l, "Il a dit : "+a.e.french(a.own().Svc, l, a.own().Callsign))
		} else {
			a.bord(byCopilot, "Nothing for us.", "Rien pour nous.")
		}
	default:
		s := regexp.MustCompile(`^(please |can you |could you |tell (him|them|tower|ground|approach) (that )?(we (are|re) )?|ask (him|them|tower|ground|approach|for|to)+ ?(for |to )?|request for |demande (a la tour|au sol|a l'approche|lui|leur) ?|dis (lui|leur|a la tour|a l'approche|au sol) (que )?(on est |nous sommes )?)`).ReplaceAllString(t, "")
		q := parse(a.e.english(s), a.own().accepted(), nil, a.e.F)
		if q.Intent == "" || q.Score < sureScore {
			a.bord(byCopilot, "Say again, what do I tell them?", "Répète, je leur dis quoi ?")
			return
		}
		if !regexpHas(`\b(request|ready|with|declar|mayday|airborne|final|downwind|base|vacated|leaving|established|inbound|demande|pret|decolle|finale|arriere|degag|quitt|etabli|panne|urgence)`, s) {
			s = map[bool]string{true: "demande ", false: "request "}[a.e.French] + s
		}
		a.copilotSay(a.callUp(s))
	}
}

func (a *App) setCopilot(m string) {
	a.cfg.Copilot = m
	a.crew.phrase = ""
	a.save()
}

// callUp met la station et l'indicatif devant une demande.
func (a *App) callUp(s string) string {
	p, e := a.own(), a.e
	svc := p.Svc
	if svc == "" || p.sent != "" && p.sent != p.Svc {
		if svc = p.sent; svc == "" {
			svc = svcTower
			if o := e.Tr.Own; o != nil && o.Ground && (p.Phase == phNew || p.Phase == phStart) {
				svc = svcGround
			}
		}
	}
	if l, on := a.tuned(); on { // la position qui écoute la fréquence affichée
		if h := e.listeners(l); len(h) > 0 {
			svc = h[0].Svc
		}
	}
	st := e.station(p, svc)
	if e.French {
		st = frWordsOf(st)
	}
	return st + ", " + p.Callsign + ", " + s
}

// copilotSay émet à ta place, sur la fréquence affichée.
func (a *App) copilotSay(text string) {
	l, on := a.tuned()
	a.add("moi", text, "copilote")
	a.subtitle(byCopilot, "« "+text+" »", 'w', 5*time.Second)
	if a.syn != nil {
		select {
		case a.speech <- speech{text: text, who: byCopilot, epoch: a.epoch, by: byCopilot, radio: true}:
		default:
		}
	}
	a.crew.quiet = true
	a.transmit(text, l, on)
	a.crew.quiet = false
}

// Le copilote laisse au pilote l'initiative de ces demandes.
var rePilotOnly = regexp.MustCompile(`(?i)request start-up|request taxi|inbound for landing|leaving your|demande mise en route|demande la mise en route|demande (le )?roulage|quitte votre|quittons|pour atterrissage`)

func (a *App) copilotTick(now time.Time) {
	c := &a.crew
	if c.said == nil {
		c.said = map[string]time.Time{}
	}
	if a.cfg.Copilot == "" || a.talking || a.rxSvc != "" || len(a.speech) > 0 || a.standby() || a.calibRec > 0 {
		c.phrase = ""
		return
	}
	p := a.own()
	h := a.e.Hint(p)
	due := p.due(now) || p.confirm != nil
	if h.Say == "" || a.cfg.Copilot == copRead && !due || !due && (rePilotOnly.MatchString(h.Say) || !p.contacted) {
		c.phrase = ""
		return
	}
	if o := a.e.Tr.Own; !due && o != nil && o.Ground && o.GS > 3 && strings.Contains(h.Say, "ready") {
		return
	}
	if !due && !a.e.reached(p, h.Say) {
		c.phrase = ""
		return
	}
	if h.Say != c.phrase {
		c.phrase, c.since = h.Say, now
		return
	}
	wait := 3 * time.Second
	if due {
		wait = time.Second
	}
	if now.Sub(c.since) < wait || now.Sub(c.said[h.Say]) < 90*time.Second && !(due && c.said[h.Say].Before(p.lastAt)) {
		return
	}
	// Une autre fréquence : c'est au pilote de la régler.
	if l, on := a.tuned(); on && p.sent != "" && p.sent != p.Svc && !due {
		if !slices.ContainsFunc(a.e.listeners(l), func(x Heard) bool { return x.Svc == p.sent }) {
			if a.e.once(p, "copfreq", time.Minute) {
				f := a.e.F.FreqText(p.sent)
				if routeSvc(p.sent) {
					f = mhz(a.e.zone(p).freqs(p.sent)[:1])
				}
				st := a.e.station(p, p.sent)
				en, fr := "Dial "+f, "Affiche "+f
				if c := &a.e.push; c.ch > 0 && c.name == st {
					en, fr = "Select "+c.channel(), fmt.Sprintf("Mets le canal %d", c.ch)
					if c.radio > 1 {
						fr += fmt.Sprintf(" sur la radio %d", c.radio)
					}
				}
				a.bord(byCopilot, en+" for "+st+".", fr+" pour "+frWordsOf(st)+".")
			}
			return
		}
	}
	c.said[h.Say] = now
	a.copilotSay(h.Say)
}

var reMileCall = regexp.MustCompile(`(?i)(\d+) (?:mile|nautiques?|milles?) (?:en )?(final|initial)`)

// reached dit si l'avion est bien là où la phrase l'annonce.
func (e *Engine) reached(p *Pilot, s string) bool {
	o := e.Tr.Own
	if o == nil || p.Rwy == "" {
		return true
	}
	leg, d := o.Leg(e.F, p.Rwy)
	low := strings.ToLower(s)
	if m := reMileCall.FindStringSubmatch(s); m != nil {
		n, _ := strconv.ParseFloat(m[1], 64)
		x, _ := e.F.Rel(p.Rwy, o.Pos)
		return x < (n+0.6)*nm && (leg == "final" || m[2] == "initial")
	}
	for k, w := range map[string]string{"downwind": "downwind", "vent arrière": "downwind", "base": "base", "final": "final"} {
		if strings.Contains(low, k) {
			return leg == w && (w != "final" || d < 6*nm)
		}
	}
	return true
}

// ---- Chef de piste ----------------------------------------------------------------

func (a *App) chiefAsk(t string) {
	has := func(re string) bool { return regexpHas(re, t) }
	o := a.e.Tr.Own
	if o != nil && !o.Ground {
		a.bord(byChief, "Call me back on the ground.", "Rappelle-moi au sol.")
		return
	}
	switch {
	case has(`\b(push|pushback|repousse\w*|refoule\w*)\b`):
		a.bord(byChief, "No tug available, taxi straight ahead when cleared. Brakes released, area clear.", "Pas de tracteur disponible, avance tout droit une fois autorisé. Freins desserrés, zone dégagée.")
	case has(`\b(guide|guidance|marshal|park\w*|stand|parking|place)\b`):
		if a.own().stand == nil || o == nil {
			a.bord(byChief, "No stand assigned, park where you can.", "Pas de place attribuée, gare-toi où tu peux.")
			return
		}
		a.crew.marshal, a.crew.mSaid, a.crew.mDist = true, "", math.Inf(1)
		a.bord(byChief, "I have you in sight, follow my instructions.", "Je t'ai en vue, suis mes indications.")
	case has(`\b(start|engine|starting|demarr\w*|moteurs?|mise en route|reacteurs?)\b`):
		n := regexp.MustCompile(`\b(one|two|1|2|left|right|un|deux|gauche|droit)\b`).FindString(t)
		if x := map[string][2]string{"one": {"one", "un"}, "1": {"one", "un"}, "un": {"one", "un"}, "two": {"two", "deux"}, "2": {"two", "deux"}, "deux": {"two", "deux"}, "left": {"left", "gauche"}, "gauche": {"left", "gauche"}, "right": {"right", "droit"}, "droit": {"right", "droit"}}[n]; x[0] != "" {
			a.bord(byChief, "Fire guard posted, area clear, clear to start engine "+x[0]+".", "Pompier en place, zone dégagée, tu peux démarrer le moteur "+x[1]+".")
			return
		}
		a.bord(byChief, "Fire guard posted, area clear, clear to start.", "Pompier en place, zone dégagée, tu peux démarrer.")
	case has(`\b(chocks?|wheels?|cales?)\b`):
		if has(`\b(in|set|place|mets?|remets?)\b`) {
			a.bord(byChief, "Hold the brakes. Chocks in.", "Garde les freins. Cales en place.")
			return
		}
		a.bord(byChief, "Hold the brakes. Chocks removed.", "Garde les freins. Cales retirées.")
	case has(`\b(arm\w*|pins?|weapons?|goupilles?|securites?)\b`):
		if has(`\b(de ?arm\w*|desarm\w*|safe)\b`) {
			a.bord(byChief, "Hands clear of the switches. Weapons safe, pins in.", "Mains loin des commandes. Armement sécurisé, goupilles en place.")
			return
		}
		a.bord(byChief, "Hands clear of the switches. Pins removed, weapons armed.", "Mains loin des commandes. Goupilles retirées, armement actif.")
	case has(`\b(control\w*|commandes?|gouvernes?|flaps|volets)\b`):
		a.bord(byChief, "Move them slowly. Controls free, all surfaces moving correctly.", "Bouge doucement. Commandes libres, gouvernes correctes.")
	case has(`\b(taxi|ready|clear|roul\w*|pret|libre|degage\w*)\b`):
		a.bord(byChief, "Area clear left and right, call Ground for taxi. Have a good flight.", "Dégagé à gauche et à droite, appelle le sol pour rouler. Bon vol.")
	case has(`\b(thanks?|thank you|merci|bye|salut)\b`):
		a.bord(byChief, "Have a good flight.", "Bon vol.")
	default:
		a.bord(byChief, "Say again, engine start, chocks, arming or parking?", "Répète : démarrage, cales, armement ou parking ?")
	}
}

// marshalTick guide jusqu'à la place de parking.
func (a *App) marshalTick(now time.Time) {
	c, p, o := &a.crew, a.own(), a.e.Tr.Own
	if !c.marshal {
		return
	}
	if o == nil || !o.Ground || p.stand == nil {
		c.marshal = false
		return
	}
	v := p.stand.Sub(o.Pos)
	d := v.Len()
	side := angDiff(v.Hdg(), o.Trk)
	key, en, fr := "", "", ""
	switch {
	case d < 8 || c.mDist < 25 && d > c.mDist+4:
		c.marshal = false
		a.bord(byChief, "Stop. Set the parking brake, clear to shut down.", "Stop. Serre le frein de parc, tu peux couper.")
		return
	case d > 1500:
		key, en, fr = "far", "Continue taxi, I will guide you on the ramp.", "Continue de rouler, je te guide sur le parking."
	case o.GS > 12 && d < 120:
		key, en, fr = "slow", "Slow down.", "Ralentis."
	case o.GS > 1 && side > 25:
		key, en, fr = "right", "Turn right.", "Tourne à droite."
	case o.GS > 1 && side < -25:
		key, en, fr = "left", "Turn left.", "Tourne à gauche."
	case d < 20:
		key, en, fr = "close", "Slowly, ten meters.", "Doucement, dix mètres."
	case d < 60:
		key, en, fr = "near", "Straight ahead, fifty meters.", "Tout droit, cinquante mètres."
	default:
		key, en, fr = "ahead", "Come straight ahead.", "Avance tout droit."
	}
	c.mDist = math.Min(c.mDist, d)
	if key == c.mSaid && now.Sub(c.mAt) < 15*time.Second || now.Sub(c.mAt) < 2*time.Second || len(a.speech) > 0 || a.rxSvc != "" {
		return
	}
	c.mSaid, c.mAt = key, now
	a.bord(byChief, en, fr)
}

// ---- Checklists --------------------------------------------------------------------

//go:embed assets/checklists.txt
var checkText string

type checkItem struct{ En, EnOK, Fr, FrOK string }

type checkList struct {
	ID, En, Fr string
	Items      []checkItem
}

type checkPlane struct {
	planes []string
	lists  []checkList
}

type checkRun struct {
	l  checkList
	at int
}

func parseChecks(s string) (l []checkPlane) {
	cut := func(s string) (a, b, c, d string) {
		en, fr, ok := strings.Cut(s, "|")
		if !ok {
			fr = en
		}
		a, b, _ = strings.Cut(en, "=")
		c, d, _ = strings.Cut(fr, "=")
		return strings.TrimSpace(a), strings.TrimSpace(b), strings.TrimSpace(c), strings.TrimSpace(d)
	}
	for _, x := range strings.Split(s, "\n") {
		x = strings.TrimSpace(strings.TrimPrefix(x, "\ufeff"))
		switch {
		case x == "" || x[0] == '#':
		case x[0] == '[':
			p := checkPlane{}
			for _, n := range strings.Split(strings.Trim(x, "[]"), ",") {
				p.planes = append(p.planes, strings.TrimSpace(n))
			}
			l = append(l, p)
		case x[0] == '=' && len(l) > 0:
			f := strings.Split(x[1:], "|")
			for len(f) < 3 {
				f = append(f, f[len(f)-1])
			}
			p := &l[len(l)-1]
			p.lists = append(p.lists, checkList{ID: strings.TrimSpace(f[0]), En: strings.TrimSpace(f[1]), Fr: strings.TrimSpace(f[2])})
		case len(l) > 0 && len(l[len(l)-1].lists) > 0:
			p := &l[len(l)-1]
			c := &p.lists[len(p.lists)-1]
			en, enOK, fr, frOK := cut(x)
			c.Items = append(c.Items, checkItem{en, enOK, fr, frOK})
		}
	}
	return
}

// checks donne les listes de l'avion : les siennes, puis les listes générales.
func (a *App) checks() []checkList {
	if a.crew.lists == nil {
		if b, err := os.ReadFile(filepath.Join(a.dir, "checklists.txt")); err == nil {
			a.crew.lists = parseChecks(string(b))
		}
		if len(a.crew.lists) == 0 {
			a.crew.lists = parseChecks(checkText)
		}
	}
	plane := a.plane
	if a.cfg.Source == "sim" && a.e.Tr.Own != nil {
		plane = a.e.Tr.Own.Type
	}
	var out []checkList
	for _, star := range []bool{false, true} {
		for _, p := range a.crew.lists {
			for _, n := range p.planes {
				if (n == "*") != star || !star && (plane == "" || !strings.HasPrefix(strings.ToLower(plane), strings.ToLower(n))) {
					continue
				}
				for _, l := range p.lists {
					if !slices.ContainsFunc(out, func(x checkList) bool { return x.ID == l.ID }) {
						out = append(out, l)
					}
				}
			}
		}
	}
	order := []string{"start", "taxi", "takeoff", "fencein", "fenceout", "landing", "after"}
	slices.SortStableFunc(out, func(x, y checkList) int {
		i, j := slices.Index(order, x.ID), slices.Index(order, y.ID)
		if i < 0 {
			i = len(order)
		}
		if j < 0 {
			j = len(order)
		}
		return i - j
	})
	return out
}

var checkWords = []struct{ re, id string }{
	{`\b(after|apres) (landing|atterrissage|l'atterrissage)\b|\bpost landing\b`, "after"},
	{`\b(landing|approach|atterrissage|approche)\b`, "landing"},
	{`\b(take ?off|decollage|departure)\b`, "takeoff"},
	{`\b(taxi\w*|roulage)\b`, "taxi"},
	{`\b(start\w*|mise en route|demarrage)\b`, "start"},
	{`\b(fence|fens) out\b|\bsortie de zone\b`, "fenceout"},
	{`\b(fence|fens)( in)?\b|\bentree (en|de) zone\b|\bcombat\b`, "fencein"},
}

func (a *App) checkAsk(t string) {
	if regexpHas(`\b(cancel|stop|abort|annule\w*|arrete)\b`, t) {
		a.crew.run = nil
		a.bord(byCopilot, "Checklist cancelled.", "Checklist annulée.")
		return
	}
	id := ""
	for _, w := range checkWords {
		if regexpHas(w.re, t) {
			id = w.id
			break
		}
	}
	if id == "" { // selon la phase
		o, ph := a.e.Tr.Own, a.own().Phase
		switch {
		case o == nil || o.Ground && (ph == phNew || ph == ""):
			id = "start"
		case o.Ground && ph == phStart:
			id = "taxi"
		case ph == phRollout:
			id = "after"
		case o.Ground:
			id = "takeoff"
		default:
			id = "landing"
		}
	}
	for _, l := range a.checks() {
		if l.ID == id {
			a.checkStart(l)
			return
		}
	}
	a.bord(byCopilot, "No such checklist.", "Je n'ai pas cette checklist.")
}

func (a *App) checkStart(l checkList) {
	a.crew.run, a.crew.runAt = &checkRun{l: l}, time.Now()
	a.bord(byCopilot, l.En+" checklist. "+checkLine(l.Items[0], false), "Checklist "+strings.ToLower(l.Fr)+". "+checkLine(l.Items[0], true))
}

func checkLine(i checkItem, fr bool) string {
	if fr {
		return i.Fr + ", " + i.FrOK + "."
	}
	return i.En + ", " + i.EnOK + "."
}

// checkReply avance dans la liste quand la réponse correspond au point lu.
func (a *App) checkReply(t string) bool {
	r := a.crew.run
	if r == nil || time.Since(a.crew.runAt) > 3*time.Minute || len(strings.Fields(t)) > 6 {
		return false
	}
	i := r.l.Items[r.at]
	ok := reCheckOK.MatchString(t)
	for _, w := range strings.Fields(reFrSpace.ReplaceAllString(frPlainText.Replace(strings.ToLower(i.En+" "+i.EnOK+" "+i.Fr+" "+i.FrOK)), " ")) {
		ok = ok || len(w) > 2 && slices.Contains(strings.Fields(t), w)
	}
	if ok {
		a.checkNext()
	}
	return ok
}

func (a *App) checkNext() {
	r := a.crew.run
	if r == nil {
		return
	}
	if r.at++; r.at >= len(r.l.Items) {
		a.crew.run = nil
		a.bord(byCopilot, r.l.En+" checklist complete.", "Checklist "+strings.ToLower(r.l.Fr)+" terminée.")
		return
	}
	a.crew.runAt = time.Now()
	i := r.l.Items[r.at]
	a.bord(byCopilot, checkLine(i, false), checkLine(i, true))
}

// checkCmd vient de la fenêtre ou du téléphone.
func (a *App) checkCmd(id string) {
	switch id {
	case "+":
		a.checkNext()
	case "":
		a.crew.run = nil
	default:
		for _, l := range a.checks() {
			if l.ID == id {
				a.checkStart(l)
			}
		}
	}
}

func (a *App) checkView() map[string]any {
	fr := a.frenchOn()
	name := func(l checkList) string {
		if fr {
			return l.Fr
		}
		return l.En
	}
	type item struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	l := []item{}
	for _, x := range a.checks() {
		l = append(l, item{x.ID, name(x)})
	}
	out := map[string]any{"lists": l}
	if r := a.crew.run; r != nil {
		s := []string{}
		for _, i := range r.l.Items {
			s = append(s, strings.TrimSuffix(checkLine(i, fr), "."))
		}
		out["run"] = map[string]any{"title": name(r.l), "at": r.at, "items": s}
	}
	return out
}

// remindsTransition : le rappel de calage vient du copilote. S'il se tait, rien.
func (a *App) remindsTransition() bool { return a.cfg.Transit && a.cfg.Copilot != "" && !a.paused }
