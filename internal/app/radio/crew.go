package radio

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"ogma/assets"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Crew is the crew on board: copilot, crew chief and checklists.
type Crew struct {
	*core.Base
	Wingmates *cockpit.Wingmates
	Radio     *Radio

	Duty crewState
}

// The crew that talks to you without radio: the copilot, the crew chief and the
// checklist reader. They answer whatever the frequency.

const (
	ByCopilot = "Copilote"
	byChief   = "Chef de piste"
)

const (
	CopRead = "collationne" // repeats ATC instructions
	CopAll  = "tout"        // also makes the expected calls
)

type crewState struct {
	said    map[string]time.Time // phrases already transmitted by the copilot
	phrase  string               // expected phrase, and since when
	since   time.Time
	Quiet   bool // the current message comes from the copilot: no grade
	run     *checkRun
	runAt   time.Time
	marshal bool
	mSaid   string
	mAt     time.Time
	mDist   float64
	Lists   []checkPlane
}

var (
	reCopilot = regexp.MustCompile(`^(?:hey |ok |okay )?(?:co-? ?pilote?|copilots?|cope pilot|co pilot|rio|wso|wizzo)\b[ ,.:]*`)
	reChief   = regexp.MustCompile(`^(?:hey |ok )?(?:(?:ground )?crew chief|crewchief|chief|ground crew|marshall?er|chef(?: de piste)?|mecano|mecanicien|equipe au sol|placeur)\b[ ,.:]*`)
	reCheckL  = regexp.MustCompile(`\bcheck ?-?lists?\b|\bliste de verification\b`)
	reCheckOK = regexp.MustCompile(`\b(check\w*|set|done|complete\w*|next|ok|okay|verifie\w*|fait\w*|regle\w*|suivant\w*|affirm\w*|roger)\b`)
)

// CrewVoice gives each one a voice, distinct from the ATC ones.
func CrewVoice(by string, french bool) int {
	if french {
		return -1 - phrase.Hash(by)%6
	}
	return model.ClearVoices[phrase.Hash(by)%len(model.ClearVoices)]
}

// CrewHear handles what is addressed to the crew. True if the message is not for
// the radio (lock held).
func (a *Crew) CrewHear(text string) bool {
	t := strings.TrimSpace(french.ReFrSpace.ReplaceAllString(french.FrPlainText.Replace(strings.ToLower(text)), " "))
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
	if a.Wingmates.EscortHear(t) {
		return true
	}
	if a.Duty.run != nil && nlu.Parse(text, a.Own().Accepted(), nil, a.E.F).Callsign == "" {
		return a.checkReply(t)
	}
	return false
}

// ---- Copilot -------------------------------------------------------------------

func (a *Crew) copilotAsk(t string) {
	has := func(re string) bool { return nlu.RegexpHas(re, t) }
	switch {
	case t == "":
		a.Bord(ByCopilot, "Go ahead.", "Je t'écoute.")
	case has(`\b(my radios?|i have the radios?|i take the radios?|stop talking|je (reprends|prends) la radio|ma radio|coupe)\b`):
		a.setCopilot("")
		a.Bord(ByCopilot, "Your radio.", "À toi la radio.")
	case has(`\b(your radios?|take the radios?|you have the radios?|handle the radios?|prends? la radio|gere la radio|occupe toi de la radio)\b`):
		a.setCopilot(CopAll)
		a.Bord(ByCopilot, "I have the radio.", "Je prends la radio.")
	case has(`\b(read ?backs?|read back only|collationn\w+)\b`):
		a.setCopilot(CopRead)
		a.Bord(ByCopilot, "I will read back for you.", "Je collationne pour toi.")
	case has(`\b(what did (he|she|they|tower|approach|ground) say|qu'?est ce qu'?il a dit|il a dit quoi)\b`):
		if l := a.Own().Last; l != "" {
			a.Bord(ByCopilot, "He said, "+l, "Il a dit : "+a.E.InFrench(a.Own().Svc, l, a.Own().Callsign))
		} else {
			a.Bord(ByCopilot, "Nothing for us.", "Rien pour nous.")
		}
	default:
		s := regexp.MustCompile(`^(please |can you |could you |tell (him|them|tower|ground|approach) (that )?(we (are|re) )?|ask (him|them|tower|ground|approach|for|to)+ ?(for |to )?|request for |demande (a la tour|au sol|a l'approche|lui|leur) ?|dis (lui|leur|a la tour|a l'approche|au sol) (que )?(on est |nous sommes )?)`).ReplaceAllString(t, "")
		q := nlu.Parse(a.E.English(s), a.Own().Accepted(), nil, a.E.F)
		if q.Intent == "" || q.Score < nlu.SureScore {
			a.Bord(ByCopilot, "Say again, what do I tell them?", "Répète, je leur dis quoi ?")
			return
		}
		if !nlu.RegexpHas(`\b(request|ready|with|declar|mayday|airborne|final|downwind|base|vacated|leaving|established|inbound|demande|pret|decolle|finale|arriere|degag|quitt|etabli|panne|urgence)`, s) {
			s = map[bool]string{true: "demande ", false: "request "}[a.E.French] + s
		}
		a.copilotSay(a.callUp(s))
	}
}

func (a *Crew) setCopilot(m string) {
	a.Cfg.Copilot = m
	a.Duty.phrase = ""
	a.Save()
}

// callUp puts the station and the callsign before a request.
func (a *Crew) callUp(s string) string {
	p, e := a.Own(), a.E
	svc := p.Svc
	if svc == "" || p.Sent != "" && p.Sent != p.Svc {
		if svc = p.Sent; svc == "" {
			svc = station.Tower
			if o := e.Tr.Own; o != nil && o.Ground && (p.Phase == model.PhNew || p.Phase == model.PhStart) {
				svc = station.Ground
			}
		}
	}
	if l, on := a.Tuned(); on { // the position listening on the displayed frequency
		if h := e.Listeners(l); len(h) > 0 {
			svc = h[0].Svc
		}
	}
	st := e.Station(p, svc)
	if e.French {
		st = french.FrWordsOf(st)
	}
	return st + ", " + p.Callsign + ", " + s
}

// copilotSay transmits for you, on the displayed frequency.
func (a *Crew) copilotSay(text string) {
	l, on := a.Tuned()
	a.Add("moi", text, "copilote")
	a.Subtitle(ByCopilot, "« "+text+" »", 'w', 5*time.Second)
	if a.Syn != nil {
		select {
		case a.Speech <- core.Speech{Text: text, Who: ByCopilot, Epoch: a.Epoch, By: ByCopilot, Radio: true}:
		default:
		}
	}
	a.Duty.Quiet = true
	a.Radio.Transmit(text, l, on)
	a.Duty.Quiet = false
}

// The copilot leaves these requests to the pilot.
var rePilotOnly = regexp.MustCompile(`(?i)request start-up|request taxi|inbound for landing|leaving your|demande mise en route|demande la mise en route|demande (le )?roulage|quitte votre|quittons|pour atterrissage`)

func (a *Crew) CopilotTick(now time.Time) {
	c := &a.Duty
	if c.said == nil {
		c.said = map[string]time.Time{}
	}
	if a.Cfg.Copilot == "" || a.Talking || a.RxSvc != "" || len(a.Speech) > 0 || a.Standby() || a.CalibRec > 0 {
		c.phrase = ""
		return
	}
	p := a.Own()
	h := a.E.Coach.Hint(p)
	due := p.Due(now) || p.Confirm != nil
	if h.Say == "" || a.Cfg.Copilot == CopRead && !due || !due && (rePilotOnly.MatchString(h.Say) || !p.Contacted) {
		c.phrase = ""
		return
	}
	if o := a.E.Tr.Own; !due && o != nil && o.Ground && o.GS > 3 && strings.Contains(h.Say, "ready") {
		return
	}
	if !due && !a.E.Reached(p, h.Say) {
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
	if now.Sub(c.since) < wait || now.Sub(c.said[h.Say]) < 90*time.Second && !(due && c.said[h.Say].Before(p.LastAt)) {
		return
	}
	// Another frequency: it is up to the pilot to tune it.
	if l, on := a.Tuned(); on && p.Sent != "" && p.Sent != p.Svc && !due {
		if !slices.ContainsFunc(a.E.Listeners(l), func(x phrase.Heard) bool { return x.Svc == p.Sent }) {
			if a.E.Once(p, "copfreq", time.Minute) {
				f := a.E.F.FreqText(p.Sent)
				if station.EnRoute(p.Sent) {
					f = station.Mhz(a.E.Zone(p).Freqs(p.Sent)[:1])
				}
				st := a.E.Station(p, p.Sent)
				en, fr := "Dial "+f, "Affiche "+f
				if c := &a.E.Push; c.Ch > 0 && c.Name == st {
					en, fr = "Select "+c.Channel(), fmt.Sprintf("Mets le canal %d", c.Ch)
					if c.Radio > 1 {
						fr += fmt.Sprintf(" sur la radio %d", c.Radio)
					}
				}
				a.Bord(ByCopilot, en+" for "+st+".", fr+" pour "+french.FrWordsOf(st)+".")
			}
			return
		}
	}
	c.said[h.Say] = now
	a.copilotSay(h.Say)
}

// ---- Crew chief -------------------------------------------------------------------

func (a *Crew) chiefAsk(t string) {
	has := func(re string) bool { return nlu.RegexpHas(re, t) }
	o := a.E.Tr.Own
	if o != nil && !o.Ground {
		a.Bord(byChief, "Call me back on the ground.", "Rappelle-moi au sol.")
		return
	}
	switch {
	case has(`\b(push|pushback|repousse\w*|refoule\w*)\b`):
		a.Bord(byChief, "No tug available, taxi straight ahead when cleared. Brakes released, area clear.", "Pas de tracteur disponible, avance tout droit une fois autorisé. Freins desserrés, zone dégagée.")
	case has(`\b(guide|guidance|marshal|park\w*|stand|parking|place)\b`):
		if a.Own().Stand == nil || o == nil {
			a.Bord(byChief, "No stand assigned, park where you can.", "Pas de place attribuée, gare-toi où tu peux.")
			return
		}
		a.Duty.marshal, a.Duty.mSaid, a.Duty.mDist = true, "", math.Inf(1)
		a.Bord(byChief, "I have you in sight, follow my instructions.", "Je t'ai en vue, suis mes indications.")
	case has(`\b(start|engine|starting|demarr\w*|moteurs?|mise en route|reacteurs?)\b`):
		n := regexp.MustCompile(`\b(one|two|1|2|left|right|un|deux|gauche|droit)\b`).FindString(t)
		if x := map[string][2]string{"one": {"one", "un"}, "1": {"one", "un"}, "un": {"one", "un"}, "two": {"two", "deux"}, "2": {"two", "deux"}, "deux": {"two", "deux"}, "left": {"left", "gauche"}, "gauche": {"left", "gauche"}, "right": {"right", "droit"}, "droit": {"right", "droit"}}[n]; x[0] != "" {
			a.Bord(byChief, "Fire guard posted, area clear, clear to start engine "+x[0]+".", "Pompier en place, zone dégagée, tu peux démarrer le moteur "+x[1]+".")
			return
		}
		a.Bord(byChief, "Fire guard posted, area clear, clear to start.", "Pompier en place, zone dégagée, tu peux démarrer.")
	case has(`\b(chocks?|wheels?|cales?)\b`):
		if has(`\b(in|set|place|mets?|remets?)\b`) {
			a.Bord(byChief, "Hold the brakes. Chocks in.", "Garde les freins. Cales en place.")
			return
		}
		a.Bord(byChief, "Hold the brakes. Chocks removed.", "Garde les freins. Cales retirées.")
	case has(`\b(arm\w*|pins?|weapons?|goupilles?|securites?)\b`):
		if has(`\b(de ?arm\w*|desarm\w*|safe)\b`) {
			a.Bord(byChief, "Hands clear of the switches. Weapons safe, pins in.", "Mains loin des commandes. Armement sécurisé, goupilles en place.")
			return
		}
		a.Bord(byChief, "Hands clear of the switches. Pins removed, weapons armed.", "Mains loin des commandes. Goupilles retirées, armement actif.")
	case has(`\b(control\w*|commandes?|gouvernes?|flaps|volets)\b`):
		a.Bord(byChief, "Move them slowly. Controls free, all surfaces moving correctly.", "Bouge doucement. Commandes libres, gouvernes correctes.")
	case has(`\b(taxi|ready|clear|roul\w*|pret|libre|degage\w*)\b`):
		a.Bord(byChief, "Area clear left and right, call Ground for taxi. Have a good flight.", "Dégagé à gauche et à droite, appelle le sol pour rouler. Bon vol.")
	case has(`\b(thanks?|thank you|merci|bye|salut)\b`):
		a.Bord(byChief, "Have a good flight.", "Bon vol.")
	default:
		a.Bord(byChief, "Say again, engine start, chocks, arming or parking?", "Répète : démarrage, cales, armement ou parking ?")
	}
}

// MarshalTick guides to the parking spot.
func (a *Crew) MarshalTick(now time.Time) {
	c, p, o := &a.Duty, a.Own(), a.E.Tr.Own
	if !c.marshal {
		return
	}
	if o == nil || !o.Ground || p.Stand == nil {
		c.marshal = false
		return
	}
	v := p.Stand.Sub(o.Pos)
	d := v.Len()
	side := geo.AngDiff(v.Hdg(), o.Trk)
	key, en, fr := "", "", ""
	switch {
	case d < 8 || c.mDist < 25 && d > c.mDist+4:
		c.marshal = false
		a.Bord(byChief, "Stop. Set the parking brake, clear to shut down.", "Stop. Serre le frein de parc, tu peux couper.")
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
	if key == c.mSaid && now.Sub(c.mAt) < 15*time.Second || now.Sub(c.mAt) < 2*time.Second || len(a.Speech) > 0 || a.RxSvc != "" {
		return
	}
	c.mSaid, c.mAt = key, now
	a.Bord(byChief, en, fr)
}

// ---- Checklists --------------------------------------------------------------------

type checkItem struct{ En, EnOK, Fr, FrOK string }

type checkList struct {
	ID, En, Fr string
	Items      []checkItem
}

type checkPlane struct {
	Planes []string
	Lists  []checkList
}

type checkRun struct {
	l  checkList
	at int
}

func ParseChecks(s string) (l []checkPlane) {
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
				p.Planes = append(p.Planes, strings.TrimSpace(n))
			}
			l = append(l, p)
		case x[0] == '=' && len(l) > 0:
			f := strings.Split(x[1:], "|")
			for len(f) < 3 {
				f = append(f, f[len(f)-1])
			}
			p := &l[len(l)-1]
			p.Lists = append(p.Lists, checkList{ID: strings.TrimSpace(f[0]), En: strings.TrimSpace(f[1]), Fr: strings.TrimSpace(f[2])})
		case len(l) > 0 && len(l[len(l)-1].Lists) > 0:
			p := &l[len(l)-1]
			c := &p.Lists[len(p.Lists)-1]
			en, enOK, fr, frOK := cut(x)
			c.Items = append(c.Items, checkItem{en, enOK, fr, frOK})
		}
	}
	return
}

// checks returns the aircraft's lists: its own, then the general ones.
func (a *Crew) checks() []checkList {
	if a.Duty.Lists == nil {
		if b, err := os.ReadFile(filepath.Join(a.Dir, "checklists.txt")); err == nil {
			a.Duty.Lists = ParseChecks(string(b))
		}
		if len(a.Duty.Lists) == 0 {
			a.Duty.Lists = ParseChecks(assets.Checklists)
		}
	}
	plane := a.Plane
	if a.Cfg.Source == "sim" && a.E.Tr.Own != nil {
		plane = a.E.Tr.Own.Type
	}
	var out []checkList
	for _, star := range []bool{false, true} {
		for _, p := range a.Duty.Lists {
			for _, n := range p.Planes {
				if (n == "*") != star || !star && (plane == "" || !strings.HasPrefix(strings.ToLower(plane), strings.ToLower(n))) {
					continue
				}
				for _, l := range p.Lists {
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

func (a *Crew) checkAsk(t string) {
	if nlu.RegexpHas(`\b(cancel|stop|abort|annule\w*|arrete)\b`, t) {
		a.Duty.run = nil
		a.Bord(ByCopilot, "Checklist cancelled.", "Checklist annulée.")
		return
	}
	id := ""
	for _, w := range checkWords {
		if nlu.RegexpHas(w.re, t) {
			id = w.id
			break
		}
	}
	if id == "" { // depending on the phase
		o, ph := a.E.Tr.Own, a.Own().Phase
		switch {
		case o == nil || o.Ground && (ph == model.PhNew || ph == ""):
			id = "start"
		case o.Ground && ph == model.PhStart:
			id = "taxi"
		case ph == model.PhRollout:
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
	a.Bord(ByCopilot, "No such checklist.", "Je n'ai pas cette checklist.")
}

func (a *Crew) checkStart(l checkList) {
	a.Duty.run, a.Duty.runAt = &checkRun{l: l}, time.Now()
	a.Bord(ByCopilot, l.En+" checklist. "+checkLine(l.Items[0], false), "Checklist "+strings.ToLower(l.Fr)+". "+checkLine(l.Items[0], true))
}

func checkLine(i checkItem, fr bool) string {
	if fr {
		return i.Fr + ", " + i.FrOK + "."
	}
	return i.En + ", " + i.EnOK + "."
}

// checkReply moves on in the list when the answer matches the item read.
func (a *Crew) checkReply(t string) bool {
	r := a.Duty.run
	if r == nil || time.Since(a.Duty.runAt) > 3*time.Minute || len(strings.Fields(t)) > 6 {
		return false
	}
	i := r.l.Items[r.at]
	ok := reCheckOK.MatchString(t)
	for _, w := range strings.Fields(french.ReFrSpace.ReplaceAllString(french.FrPlainText.Replace(strings.ToLower(i.En+" "+i.EnOK+" "+i.Fr+" "+i.FrOK)), " ")) {
		ok = ok || len(w) > 2 && slices.Contains(strings.Fields(t), w)
	}
	if ok {
		a.checkNext()
	}
	return ok
}

func (a *Crew) checkNext() {
	r := a.Duty.run
	if r == nil {
		return
	}
	if r.at++; r.at >= len(r.l.Items) {
		a.Duty.run = nil
		a.Bord(ByCopilot, r.l.En+" checklist complete.", "Checklist "+strings.ToLower(r.l.Fr)+" terminée.")
		return
	}
	a.Duty.runAt = time.Now()
	i := r.l.Items[r.at]
	a.Bord(ByCopilot, checkLine(i, false), checkLine(i, true))
}

// CheckCmd comes from the window or the phone.
func (a *Crew) CheckCmd(id string) {
	switch id {
	case "+":
		a.checkNext()
	case "":
		a.Duty.run = nil
	default:
		for _, l := range a.checks() {
			if l.ID == id {
				a.checkStart(l)
			}
		}
	}
}

func (a *Crew) CheckView() map[string]any {
	fr := a.FrenchOn()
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
	if r := a.Duty.run; r != nil {
		s := []string{}
		for _, i := range r.l.Items {
			s = append(s, strings.TrimSuffix(checkLine(i, fr), "."))
		}
		out["run"] = map[string]any{"title": name(r.l), "at": r.at, "items": s}
	}
	return out
}

// RemindsTransition: the altimeter reminder comes from the copilot. If they are silent, nothing.
func (a *Crew) RemindsTransition() bool { return a.Cfg.Transit && a.Cfg.Copilot != "" && !a.Paused }
