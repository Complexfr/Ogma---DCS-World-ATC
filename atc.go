package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Phases du vol vues par l'ATC.
const (
	phNew     = "new"
	phStart   = "startup"
	phTaxi    = "taxi"
	phHold    = "hold"
	phLineup  = "lineup"
	phTakeoff = "takeoff"
	phDep     = "departed"
	phInbound = "inbound"
	phPattern = "pattern"
	phCleared = "cleared"
	phRollout = "rollout"
	phLeft    = "left"
)

// Pilot est un pilote en contact radio.
type Pilot struct {
	ID, Callsign string   // Callsign : l'indicatif que l'ATC utilise
	Names        []string // autres indicatifs acceptés, dont le nom du joueur
	Crew         []string // noms des autres membres de l'équipage
	Svc          string   // position en contact ; "" : une seule pour tout
	Phase        string
	gaAt         time.Time // dernière remise de gaz ordonnée
	Rwy          string    // piste de l'opération en cours
	Kind         string    // "stop", "tg" ou "low"
	Circuits     bool
	slot         *slot // heure de départ ou d'arrivée réservée
	Overhead     bool
	Flight       int
	Split        bool   // patrouille séparée pour l'approche
	tank         string // ravitailleur à rejoindre
	tankAt       time.Time
	tankNear     bool
	Pending      string // "takeoff" ou "landing" : clairance différée
	Extend       bool   // vent arrière prolongée
	Vector       bool
	alert        bool      // en alerte au sol pour l'AWACS
	ranged       bool      // autorisé dans le champ de tir
	spotAt       time.Time // dernier impact annoncé
	hung         string    // munition coincée : "live" ou "inert"
	cable        bool      // prise de brin demandée
	Nordo        bool      // vol sans radio, signaux lumineux
	nordoAir     bool
	nordoOut     bool
	signal       string // dernier signal lumineux
	pad          bool   // hélicoptère : pose directe sur le parking

	via       string // point d'entrée assigné, à annoncer
	viaAt     time.Time
	local     string // départ local demandé
	exit      string // point de sortie demandé
	greeted   bool
	clearAt   time.Time
	std       bool   // au-dessus de l'altitude de transition, calage standard
	Rush      bool   // décollage immédiat demandé
	last      string // dernier message, sans l'indicatif
	said      string // dernier message du pilote
	lastKind  string
	lastRwy   string
	lastAt    time.Time
	misses    int
	talkAt    time.Time // dernier message du pilote
	urgentAt  time.Time // détresse ou carburant minimum annoncé
	confirm   *Parsed
	unclear   []unclear // phrases manquées, à relier à la suivante
	taught    taught    // dernière phrase comprise par apprentissage
	vecAt     time.Time
	vecHdg    float64
	vecAlt    int
	vecStage  int
	told      map[string]time.Time
	visual    map[string]time.Time
	mates     map[string]time.Time
	gone      map[string]Vec // positions démenties par le pilote : « runway is clear »
	adv       string
	touched   bool
	contacted bool

	hold      *TaxiRoute // itinéraire donné au sol
	holdRwy   string
	cross     []*Airfield // pistes à traverser sur l'itinéraire
	crossed   bool        // la première est autorisée
	wrongAt   time.Time   // dans l'axe d'une autre piste depuis
	crossPath []Vec
	crossSide float64 // côté d'où il vient
	emerg     int     // code d'urgence déjà traité
	stand     *Vec    // place de parking au départ
	strayAt   time.Time
	landed    bool

	sent    string  // position vers laquelle il vient d'être transféré
	from    string  // position qui l'a transféré ici, tant que la phase dure
	want    *Parsed // demande à reprendre par la position suivante
	new     bool    // premier message sur cette position
	IFR     IFR
	Reg     string   // regCAG, regCAM ou ""
	Rule    string   // "V", "I" ou "T"
	Zone    *Zone    // région de contrôle en route
	newZone bool     // change d'organisme sans changer de service
	CodeV   bool     // code commun du vol à vue
	Code    string   // code transpondeur attribué
	codes   []string // codes déjà donnés
	CodeBy  string   // organisme qui l'a donné
	M1      string   // code de mode 1 à vérifier
	M4      bool     // mode 4 à vérifier
	NoMode  string   // modes que le pilote dit ne pas avoir
	XP      XPDR
	pre     string // à dire en tête du prochain message
	svfr    bool   // prévenu que le temps est sous les minimums à vue
	fix     string // correction à dire : pression donnée fausse
	fixBad  string
	fixAt   time.Time
	hail    string // position appelée par le pilote, sans contrôle des fréquences
}

// Engine prend toutes les décisions par règles fixes.
type Engine struct {
	F       *Airfield
	Theatre Theatre // carte de la mission
	Tr      *Traffic
	WindDir float64 // magnétique, d'où vient le vent
	WindKt  float64
	WindOK  bool
	QNH     float64 // hPa, 0 si inconnu
	InHg    bool    // pouces de mercure seulement
	HPa     bool    // hectopascals seulement ; sinon les deux, celle de l'avion d'abord
	Force   string  // piste imposée par l'utilisateur
	Wx      Weather
	useF    *Airfield // terrain et pistes en service retenus
	useArr  string
	useDep  string
	Pilots  map[string]*Pilot
	Out     func(p *Pilot, text string)
	Miss    func(p *Pilot, heard, norm string)
	Teach   func(p *Pilot, svc, norm, in string, w int) // phrase à retenir, nil : aucune
	Grade   func(p *Pilot, g Grade)
	Now     func() time.Time

	Side     map[string]*Pilot // contacts avec l'AWACS et le porte-avions
	said     string            // phrase du pilote, avant traduction
	sideLast string
	sideAt   time.Time
	CV       Boat
	Traps    []trap // appontages à noter dans le carnet
	Atis     Atis
	NoFly    []NoFly
	Moods    bool            // contrôleurs au caractère varié
	French   bool            // positions civiles en français
	Did      map[string]bool // étapes franchies, pendant un exercice
	Plan     FlightPlan
	Book     *Book
	Presets  *presetBook // canaux de l'avion, nil si inconnus ou option coupée
	Guest    bool        // joueur d'un autre PC, mode Partagé
	push     pushed
	Awacs    string           // indicatif de l'AWACS, vide : Magic
	badCh    map[float64]bool // canaux signalés faux par le pilote
	Auth     Auth             // authentification militaire
	auth     authState
	icpt     *icpt
	Route    []geo // route sûre donnée par l'AWACS
	routeMap string
	Slips    bool // erreurs du contrôleur
	slipAt   time.Time
	Relief   bool // relève des contrôleurs
	Range    bool // portée radio réaliste
	onAir    bool // le pilote émet sur des fréquences connues
	Lost     func(p *Pilot)
	Missions bool
	Mission  *Mission
	offerAt  time.Time
	Air      *AirReports // oiseaux et météo signalés par les pilotes
	Light    func(color, mean string)
	banks    []bankAt
	Down     []Down // équipages éjectés signalés
	cas      *Cas
	lastPos  Vec
	lastAt   time.Time
	zoneHome map[string]bool                   // zones d'où l'on a décollé
	zoneIn   time.Time                         // entrée dans une zone interdite
	Order    func(verb string, args ...string) // ordres aux avions IA, nil si impossible
	iaHolds  map[string]iaHold
	iaAt     time.Time
	iaLines  []Line
	talks    []*Talk               // échanges inventés, à faire entendre
	Camp     func(*Engine) string  // mission de la campagne, dite par l'AWACS
	CampSay  string                // annonce à faire par l'AWACS
	Surprise bool                  // imprévus
	Often    time.Duration         // attente moyenne entre deux imprévus
	Human    func(*Track) bool     // avion d'un joueur, jamais commandé
	chat     map[string]*chatState // ambiance radio
	Slots    bool                  // créneaux entre joueurs
	Peers    []*Engine             // moteurs des autres joueurs, mode Partagé
	TOD      float64               // heure de la mission, en secondes
	TODAt    time.Time

	XPCode  int // transpondeur lu par SRS
	XPM1    int
	XPM4    bool
	XPIdent time.Time
	XPAt    time.Time

	Gear     float64 // train : 0 rentré, 1 sorti
	GearAt   time.Time
	gearSeen bool
}

func newEngine(f *Airfield) *Engine {
	return &Engine{F: f, Air: &AirReports{}, Tr: newTraffic(f), Pilots: map[string]*Pilot{}, Side: map[string]*Pilot{}, Now: time.Now, Out: func(*Pilot, string) {}, Miss: func(*Pilot, string, string) {}, Grade: func(*Pilot, Grade) {}}
}

func (e *Engine) Pilot(id, callsign string) *Pilot {
	callsign = strings.Join(strings.Fields(strings.ReplaceAll(callsign, "|", " ")), " ") // « | » sépare les noms acceptés
	p := e.Pilots[id]
	if p == nil {
		p = &Pilot{ID: id, Phase: phNew, Kind: "stop", Flight: 1}
		e.Pilots[id] = p
	}
	p.Callsign = callsign
	for _, m := range []*map[string]time.Time{&p.told, &p.visual, &p.mates} {
		if *m == nil {
			*m = map[string]time.Time{}
		}
	}
	return p
}

func (e *Engine) track(p *Pilot) *Track { return e.Tr.Own }

// say envoie un message ; kind et rwy décrivent le collationnement attendu.
func (e *Engine) say(p *Pilot, kind, rwy, f string, a ...any) {
	t := p.pre + fmt.Sprintf(f, a...)
	p.pre = ""
	if !sideSvc(p.Svc) && e.us() {
		t = usStyle(t)
	}
	p.last, p.lastKind, p.lastRwy, p.lastAt = t, kind, rwy, e.Now()
	head := p.Callsign + ", "
	if !p.greeted {
		p.greeted = true
		svc := p.Svc
		if svc == "" {
			if svc = p.hail; svc == "" {
				svc = svcTower
			}
		}
		head += e.station(p, svc) + ", " + e.persona(p).Hello
	}
	if !e.inReach(p.Svc) {
		if e.Lost != nil {
			e.Lost(p)
		}
		return
	}
	e.Out(p, e.slip(p, e.french(p.Svc, head+t+".", p.Callsign)))
}

func (e *Engine) tail(rwy string) float64 {
	if !e.WindOK {
		return 0
	}
	return -e.WindKt * math.Cos((e.WindDir+e.F.MagVar-e.F.RwyHdg(rwy))*rad)
}

// Runways donne les pistes en service. Hors relief, la piste ne change que si
// le vent passe vraiment de l'autre côté : elle n'oscille pas par vent de travers.
func (e *Engine) Runways() (arr, dep string) {
	if e.Force != "" {
		return e.Force, e.Force
	}
	if e.useF != e.F {
		e.useF, e.useArr, e.useDep = e.F, e.F.ArrCalm, e.F.DepCalm
	}
	// Terrains où le relief impose un sens d'arrivée et un sens de départ : on
	// les garde jusqu'à 6 nœuds de vent arrière. Ailleurs, face au vent.
	calm, limit := !e.WindOK || e.WindKt < 3, 1.5
	if e.F.ArrCalm != e.F.DepCalm {
		limit = 6
		e.useArr, e.useDep = e.F.ArrCalm, e.F.DepCalm
	}
	limit = e.F.calmTail(limit)
	if !calm && e.tail(e.useArr) > limit {
		e.useArr = e.F.Other(e.useArr)
	}
	if !calm && e.tail(e.useDep) > limit {
		e.useDep = e.F.Other(e.useDep)
	}
	return e.useArr, e.useDep
}

func (e *Engine) windText() string {
	if !e.WindOK {
		return ""
	}
	if e.WindKt < 3 {
		return "wind calm, "
	}
	d := round(norm360(e.WindDir), 10) % 360
	if d == 0 {
		d = 360
	}
	return fmt.Sprintf("wind %03d degrees %d knots, ", d, int(math.Round(e.WindKt)))
}

func (e *Engine) qnhText() string {
	if e.QNH == 0 {
		return ""
	}
	return e.press("QNH", "altimeter", e.QNH) + ", "
}

// hpa : sous 1000, l'unité est dite pour ne pas confondre avec des pouces.
func hpa(v float64) string {
	n := int(math.Round(v))
	if n < 1000 {
		return fmt.Sprintf("%d hectopascals", n)
	}
	return fmt.Sprint(n)
}

func trim(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), ",") }

func (e *Engine) mag(h float64) string { return hdgText(h - e.F.MagVar) }

// ---- Situation -----------------------------------------------------------

func (e *Engine) others(p *Pilot) []*Track {
	var l []*Track
	wing := e.wingmen(p)
	for _, t := range e.Tr.List() {
		if wing[t.ID] {
			continue // même patrouille : l'ATC ne parle qu'au leader
		}
		if at, ok := p.gone[t.ID]; ok && t.GS < 5 && t.Pos.Sub(at).Len() < 25 && !e.peerIn(t, phLineup, phTakeoff, phRollout) {
			continue // le pilote voit la piste libre, et cette position ne bouge pas
		}
		if p.mates[t.ID] != (time.Time{}) && e.Now().Sub(p.mates[t.ID]) > 20*time.Second && !e.peerIn(t, phInbound, phPattern, phCleared, phRollout, phLineup, phTakeoff) {
			continue
		}
		l = append(l, t)
	}
	return l
}

func finalText(t *Track, dist float64) string {
	return fmt.Sprintf("%s on %s final", spokenType(t.Type), strings.Replace(miles(dist), "miles", "mile", 1))
}

// takeoffBlock dit pourquoi un décollage est impossible, et si l'alignement
// reste permis en attendant.
func (e *Engine) takeoffBlock(p *Pilot, rwy string) (why string, lineup bool) {
	opp := e.F.Other(rwy)
	lineup = true
	if t := e.holder(); t != nil {
		return spokenType(t.Type) + " departing", false
	}
	if s := e.crossTraffic(p); s != "" {
		return s, false
	}
	if t := e.slotAhead(p); t != nil {
		return spokenType(t.Type) + " departing first", false
	}
	for _, t := range e.others(p) {
		if t.onRunway(e.F) {
			if e.beside(p, t, rwy) {
				continue
			}
			if t.GS > 40 && math.Abs(angDiff(t.Trk, e.F.RwyHdg(rwy))) < 30 {
				if why == "" {
					why = t.moving()
				}
				continue
			}
			why = spokenType(t.Type) + " on the runway"
			if o := e.track(p); t.GS < 3 && o != nil && o.Ground && !heloPad(e.F, o) {
				why += ", report runway clear" // arrêté : le pilote le voit mieux que nous
			}
			return why, false
		}
		if t.touching(e.F, rwy) || t.touching(e.F, opp) {
			return spokenType(t.Type) + " landing", false
		}
		if l, d := t.Leg(e.F, rwy); l == "final" || l == "base" {
			if s := t.eta(d); s < 90 {
				return finalText(t, d), false
			} else if s < 180 {
				lineup = false
			}
		}
		if l, d := t.Leg(e.F, opp); l == "final" {
			if s := t.eta(d); s < 180 {
				return finalText(t, d) + " runway " + opp, false
			}
		}
		if d, c := e.F.Rel(rwy, t.Pos); !t.Ground && -d > e.F.Length/2 && -d < e.F.Length+2*nm && math.Abs(c) < nm && t.agl(e.F) < 3000 &&
			math.Abs(angDiff(t.Trk, e.F.RwyHdg(rwy))) < 45 && why == "" {
			why = spokenType(t.Type) + " departing"
		}
	}
	return why, lineup
}

// sequence compte les avions devant, sur le même circuit.
func (e *Engine) sequence(p *Pilot, rwy string, own float64) (n int, ahead *Track, gap float64) {
	n = 1
	for _, t := range e.others(p) {
		l, d := t.Leg(e.F, rwy)
		if l == "" || t.GS < 50 || d >= own && !(d < own+nm && l == "final" && e.peerIn(t, phCleared)) {
			continue
		}
		n++
		if ahead == nil || own-d < gap {
			ahead, gap = t, own-d
		}
	}
	return
}

// holder est l'avion d'un autre joueur autorisé à s'aligner ou à décoller ici,
// encore au sol : la piste est à lui.
func (e *Engine) holder() *Track {
	for _, x := range e.Peers {
		if x == e || x.F != e.F || x.Tr.Own == nil || !x.Tr.Own.Ground {
			continue
		}
		for _, p := range x.Pilots {
			if p.contacted && (p.Phase == phTakeoff || p.Phase == phLineup) {
				return x.Tr.Own
			}
		}
	}
	return nil
}

// peerIn dit si cet avion est celui d'un autre joueur qui parle à l'ATC et se
// trouve dans une de ces phases.
func (e *Engine) peerIn(t *Track, phases ...string) bool {
	for _, x := range e.Peers {
		if x == e || x.F != e.F || x.Tr.Own == nil || x.Tr.Own.Pos.Sub(t.Pos).Len() > 100 {
			continue
		}
		for _, p := range x.Pilots {
			if p.contacted && slices.Contains(phases, p.Phase) {
				return true
			}
		}
	}
	return false
}

func (e *Engine) runwayBusy(p *Pilot) *Track {
	if t := e.holder(); t != nil {
		return t
	}
	for _, t := range e.others(p) {
		if t.onRunway(e.F) {
			return t
		}
	}
	return nil
}

func (e *Engine) follow(n int, t *Track, rwy string) string {
	if t == nil {
		return "number 1"
	}
	l, d := t.Leg(e.F, rwy)
	where := finalText(t, d)
	if l != "final" {
		where = spokenType(t.Type) + " on " + l
	}
	return fmt.Sprintf("number %d, follow %s", n, where)
}

// ---- Messages du pilote --------------------------------------------------

func (e *Engine) prior(p *Pilot) map[string]float64 {
	m := map[string]float64{}
	add := func(v float64, in ...string) {
		for _, x := range in {
			m[x] = v
		}
	}
	switch p.Phase {
	case phNew, phStart:
		add(0.05, "startup", "taxi")
	case phTaxi, phHold, phLineup:
		add(0.05, "ready", "takeoff", "lineup")
	case phTakeoff, phDep:
		add(0.05, "takeoff", "airborne", "leave")
	case phInbound, phPattern, phCleared:
		add(0.05, "downwind", "base", "final", "landing", "goaround")
	case phRollout:
		add(0.08, "vacated", "taxiback")
	}
	// Écart de son toléré selon la phase (clés "~") : ce qui est attendu passe
	// plus facilement, ce qui serait absurde presque jamais.
	near := func(in ...string) {
		for in := range requestText {
			m["~"+in] = -0.5
		}
		for _, x := range []string{"negative", "sayagain"} {
			m["~"+x] = -0.4
		}
		for _, x := range in {
			m["~"+x] = 0.2
		}
	}
	switch p.Phase {
	case phNew:
		near("startup", "taxi", "inbound", "radiocheck", "info", "crossing", "vectors")
	case phStart:
		near("taxi", "startup", "ready", "radiocheck", "circuits")
	case phTaxi, phHold, phLineup:
		near("ready", "takeoff", "lineup", "notready", "taxi")
	case phTakeoff, phDep:
		near("airborne", "leave", "circuits", "inbound")
	case phInbound, phPattern, phCleared:
		near("downwind", "base", "final", "landing", "goaround", "abortapp", "sight", "nocontact", "overhead", "initial", "break", "vectors", "vacated")
	case phRollout:
		near("vacated", "taxiback", "taxi")
	}
	if o := e.track(p); o != nil {
		if o.Ground {
			add(-0.3, "goaround", "downwind", "base", "airborne")
			if p.Phase == phNew {
				add(-0.1, "inbound")
			}
		} else {
			add(-0.25, "taxi", "startup", "taxiback", "vacated", "ready")
		}
	}
	return m
}

var requestText = map[string]string{
	"local": "a local departure or recovery", "hung": "hung ordnance", "cable": "arrested landing", "bird": "bird activity", "pirep": "pilot report", "nordo": "no radio", "dearmed": "dearm complete",
	"taxi": "taxi", "startup": "start-up", "takeoff": "takeoff", "inbound": "to land", "goaround": "going around", "vacated": "runway vacated", "leave": "a frequency change",
	"heading": "a heading to the field", "trafficq": "traffic information", "info": "airfield information", "taxiback": "taxi to parking", "lineup": "to line up", "final": "on final", "circuits": "circuits", "vectors": "vectors",
	"downwind": "downwind", "base": "base", "airborne": "airborne", "ready": "ready for departure", "overhead": "overhead break", "initial": "initial", "break": "in the break", "landing": "landing",
	"abortapp": "you are cancelling the approach", "crossing": "to cross the zone", "notready": "not ready", "mayday": "mayday", "pan": "pan pan", "minfuel": "minimum fuel", "divert": "a diversion", "split": "to split the flight", "fault": "a technical problem", "wind": "you request the wind", "altimeter": "you request the altimeter",
	"regime": "change of flight rules", "squawking": "squawk", "opsdone": "operations complete", "transq": "the transition level", "slotq": "a slot", "freqq": "a frequency",
	"climb": "unrestricted climb", "altq": "the altitude", "shutdown": "shutdown", "cancelifr": "cancel I F R", "level": "level change", "holding": "holding", "orbit": "orbit", "sfo": "simulated flameout", "follow": "traffic service",
	"myalt": "your altitude", "number": "your number", "rwychange": "a runway change", "rwystate": "the runway state", "turnafter": "a turn after departure",
	"sight": "traffic in sight", "nocontact": "negative contact", "ifr": "instrument approach", "radiocheck": "radio check", "flightplan": "your flight plan", "unable": "unable",
}

// Hear traite une transmission du pilote, puis la fait noter.
func (e *Engine) Hear(p *Pilot, text string) Parsed {
	last, first := "", !p.greeted && !p.contacted || p.new
	if p.due(e.Now()) {
		last = p.last
	}
	q := parse(text, p.accepted(), e.prior(p), e.F)
	p.talkAt, p.said = e.Now(), text
	p.hail = q.Svc
	g := p.grade(text, q, last, first)
	for i := range g.Tips {
		if e.French {
			g.Tips[i] = frTips.Replace(g.Tips[i])
		}
	}
	e.Grade(p, g)
	if e.persona(p).Strict && slices.Contains(g.Keys, "mots") && e.once(p, "strict", 4*time.Minute) {
		p.pre = "use standard phraseology, "
	}
	return e.hear(p, text)
}

func (e *Engine) hear(p *Pilot, text string) Parsed {
	if s := e.infoCheck(text); s != "" {
		p.pre = s
		text = reWithInfo.ReplaceAllString(text, "")
		defer func() { p.pre = "" }()
	}
	q := parse(text, p.accepted(), e.prior(p), e.F)
	if e.runwayClear(p, q) {
		return q
	}
	if q.Station != nil && q.Station != e.F.main() && e.called(q.Station) {
		// Le pilote appelle un autre terrain : ses pistes et ses points changent.
		e.SetField(q.Station)
		p = e.Pilot(p.ID, p.Callsign)
		q = parse(text, p.accepted(), e.prior(p), e.F)
	}
	if q.Callsign != "" {
		p.Callsign = q.Callsign // l'ATC répond avec l'indicatif employé
	}
	if s := e.F.stripOf(q.Runway); s != nil && e.F.Runway(q.Runway) == "" && (q.Request || p.Phase == phNew || p.Phase == phStart || p.Phase == phInbound || p.Phase == phLeft) {
		e.setStrip(s)
	}
	if r := e.F.Runway(q.Runway); r != "" {
		q.Runway = r
	}
	if raw := e.said; e.presetTalk(p, q.Norm, text, raw) {
		p.contacted = true
		return q
	}
	if p.Svc == svcMilitary {
		raw := text
		if e.said != "" {
			raw = e.said
		}
		if done, _ := e.authHear(p, svcMilitary, raw, q.Intent, func() { e.hear(p, text) }); done {
			p.contacted = true
			return q
		}
	}
	if e.caught(p, q.Norm) {
		return q
	}
	e.objected(p, q.Intent)
	first := p.new
	p.new = false
	if first {
		q = e.checkin(p, q)
	}
	if p.confirm != nil {
		c := *p.confirm
		p.confirm = nil
		yes := q.Intent == "affirm" || q.Intent == "ack" || q.Intent == c.Intent || len(strings.Fields(q.Norm)) < 5 && reYes.MatchString(q.Norm)
		if q.Intent == "sayagain" || !yes && q.Score < 0.55 && !q.Request && p.misses < 2 && requestText[c.Intent] != "" {
			p.misses++
			p.confirm = &c // question toujours en suspens
			e.say(p, "", "", "confirm %s", requestText[c.Intent])
			return q
		}
		if yes {
			w := lessonSure
			if q.Intent == "ack" || c.Guess {
				w = 1 // réponse vague, ou question posée d'après la phase
			}
			e.teach(p, c.Norm, c.Intent, w)
			p.unclear = nil
			q = c
			if c.Guess {
				q.Norm = "" // les mots mal entendus ne disent rien de la demande
			}
			q.Score = 1
		} else if q.Intent == "negative" {
			if !c.Guess {
				e.teach(p, c.Norm, c.Intent, -lessonSure)
			}
			e.say(p, "", "", "roger, say your request")
			return q
		}
	}
	if p.lastKind == "clearance" && e.Now().Sub(p.lastAt) < time.Minute && e.clearanceReadback(p, &q) {
		return q
	}
	if e.waits(p, q) {
		return q
	}
	if e.repeated(p, &q) {
		p.misses, p.contacted = 0, true
		return q // collationnement : rien à répondre
	}
	if m := reFlight.FindStringSubmatch(q.Norm); m != nil {
		fmt.Sscan(m[1]+m[2], &p.Flight)
		p.Split = false
	}
	if q.Score < 0.55 && reOnlyRwy.MatchString(q.Norm) && p.lastRwy != "" && e.Now().Sub(p.lastAt) < 40*time.Second {
		q.Intent, q.Score = "ack", 1
	}
	if p.lastKind == "contact" && e.Now().Sub(p.lastAt) < 25*time.Second && !q.Request && (q.Score < 0.55 || q.Intent == "leave" || q.Intent == "ack" || q.Intent == "position") {
		return q // collationnement du changement de fréquence
	}
	if q.Score < 0.55 && !q.Request && e.Now().Sub(p.lastAt) < 30*time.Second && echoes(q.Norm, p.last) {
		return q // collationnement réduit aux chiffres : cap, altitude, piste
	}
	if q.Score < 0.55 && p.IFR.Talk {
		return q // guidage en cours : ne pas le couper
	}
	if q.Score < 0.55 {
		p.misses++
		e.Miss(p, text, q.Norm)
		e.notGot(p, q.Norm)
		ask, guess := e.question(p, q)
		switch {
		case p.XP.Wait && e.Now().Sub(p.lastAt) < 30*time.Second:
			e.say(p, "squawk", "", "say again, squawk %s ident", p.Code)
			return q
		case p.lastKind != "" && e.Now().Sub(p.lastAt) < 20*time.Second && q.Norm == "":
			return q // indicatif seul après une clairance : accusé de réception
		case ask != "" && p.misses < 3:
			if guess != "" {
				p.confirm = &Parsed{Intent: guess, Score: 1, Callsign: q.Callsign, Runway: q.Runway, Kind: q.Kind, Norm: q.Norm, Guess: true}
			}
			e.say(p, "", "", "%s", ask)
		case p.misses > 1:
			e.say(p, "", "", "I did not understand your request, use short phrases and say again")
		default:
			e.say(p, "", "", "say again")
		}
		return q
	}
	if q.Score < sureScore && requestText[q.Intent] != "" {
		e.Miss(p, text, q.Norm)
		c := q
		p.confirm = &c
		e.say(p, "", "", "confirm %s", requestText[q.Intent])
		return q
	}
	p.misses = 0
	p.contacted = true
	if q.Learned {
		p.taught = taught{q.Norm, q.Intent, e.Now()}
	} else if q.Intent != "hello" && q.Intent != "ack" {
		e.understood(p, q.Intent)
	}
	if e.readback(p, &q) {
		return q
	}
	if p.Svc == svcTower && p.from == svcApproach && (q.Intent == "vectors" || q.Intent == "ifr" || q.Intent == "hello" || q.Intent == "inbound" && p.Phase == phPattern || q.Intent == "landing" && p.Phase == phPattern) {
		e.arrival(p, q) // la tour prend la suite, sans renvoyer à l'approche
		return q
	}
	if q.Intent == "noxp" {
		e.modeOut(p, q)
		return q
	}
	if q.Intent == "squawking" {
		e.squawking(p, q)
		return q
	}
	if _, rule := regimeOf(q.Norm); routeSvc(p.Svc) && rule != "" && (q.Intent == "hello" || q.Intent == "ifr" && rule == "V" || q.Intent == "") {
		q.Intent, q.Score = "regime", 1 // "Rostov Control, Colt 1-1, VFR"
	}
	if e.identify(p, q) {
		return q
	}
	e.route(p, q)
	p.pre = ""
	return q
}

// route confie une demande comprise à la position qui la traite.
func (e *Engine) route(p *Pilot, q Parsed) {
	if routeSvc(p.Svc) && e.enroute(p, q) {
		return
	}
	if svc := e.need(p, q); !routeSvc(p.Svc) && e.wrong(p, svc) {
		w := q
		w.Station, w.Svc = nil, ""
		p.want = &w
		return
	}
	e.act(p, q)
}

// checkin complète un premier message sur une nouvelle position : la demande
// faite à la position précédente suit le pilote.
func (e *Engine) checkin(p *Pilot, q Parsed) Parsed {
	w := p.want
	p.want = nil
	bare := q.Score < 0.55 && len(strings.Fields(q.Norm)) < 4 || q.Intent == "hello" || q.Intent == "ack" ||
		q.Intent == "leave" && !strings.Contains(q.Norm, "leav") && !strings.Contains(q.Norm, "change")
	if !bare && !(w != nil && w.Intent == "vectors" && (q.Intent == "inbound" || q.Intent == "landing")) {
		return q
	}
	o := e.track(p)
	switch {
	case w != nil:
		w.Callsign, w.Request = q.Callsign, true
		return *w
	case p.Svc == svcGround && p.from == svcTower && p.Phase == phRollout && o != nil && !o.onRunway(e.F):
		q.Intent = "vacated"
	default:
		q.Intent = "hello"
	}
	q.Score = 1
	return q
}

// arrival : la tour prend en charge un avion transféré par l'approche.
func (e *Engine) arrival(p *Pilot, q Parsed) {
	o := e.track(p)
	if o == nil || o.Ground || p.Phase != phPattern || p.Rwy == "" {
		q.Intent = "inbound"
		e.inbound(p, q)
		return
	}
	if q.Kind != "" {
		p.Kind = q.Kind
	}
	d, _ := e.F.Rel(p.Rwy, o.Pos)
	if l, _ := o.Leg(e.F, p.Rwy); l == "final" && d < 5*nm {
		e.landing(p, false)
		return
	}
	n, a, _ := e.sequence(p, p.Rwy, math.Max(d, nm))
	rep := 5
	if d < 6.5*nm {
		rep = 3
	}
	e.say(p, "join", p.Rwy, "continue visual approach runway %s, %s%s, report %d mile final", p.Rwy, e.windText(), e.follow(n, a, p.Rwy), rep)
}

var reDigits = regexpMust(`\d+`)

// echoes dit si un message ne contient que des chiffres de la dernière consigne.
func echoes(said, last string) bool {
	l := reDigits.FindAllString(said, -1)
	all := strings.Join(reDigits.FindAllString(last, -1), " ")
	n := 0
	for _, x := range l {
		// "265 3 thousand" est parfois collé : "2653 thousand".
		ok := strings.Contains(" "+all, " "+x)
		for i := 2; i < len(x) && !ok; i++ {
			ok = strings.Contains(" "+all+" ", " "+x[:i]+" ") && strings.Contains(" "+all, " "+x[i:])
		}
		if !ok {
			return false
		}
		n += len(x)
	}
	return n >= 2
}

// called dit si le terrain appelé est joignable d'ici.
func (e *Engine) called(f *Airfield) bool {
	o := e.Tr.Own
	if o == nil {
		return f.Map == e.F.Map
	}
	return f.Local(e.F.Geo(o.Pos)).Sub(f.Center()).Len() < 200*nm
}

// Un indicatif mal entendu colle ses chiffres au nombre : « one one, three
// ships » donne « 113 ships ».
var reFlight = regexpMust(`\bflight of (\d)\b|\b\d{0,3}([1-9]) ships?\b`)

// reLater : le pilote répète ce qu'il fera plus tard, « will contact tower when
// ready ». Ce n'est ni une demande ni une annonce.
var reLater = regexpMust(`\bwhen (?:i am |i m |im )?ready\b|\breport ready\b|\b(?:will|wilco|shall|going to|ll)\b.{0,40}\b(?:report|call|contact|advise|switch|monitor)\b|\bcontact(?:ing)? (?:\w+ ){0,2}(?:tower|ground|approach|control|radar|center|military)\b`)

var reLaterAsk = regexpMust(`\b(?:report|call|contact|push|say when)\b`)

var reSaidCode = regexpMust(`\bsquawk(?:ing)? (?:code )?([0-7]{4})\b`)

var reTold = regexpMust(`\breport(?:ing)?\b`)

var reFiller = regexpMust(`\b(?:roger|wilco|copy|copied|will|to|and|the|a|on|at|for|of|is|you|i|we|uh|um|okay|ok|be|in|with|when|then|tower|ground|approach|control|radar|center|military|runway|point)\b`)

// echoed compte les mots utiles du pilote et ceux qui viennent de la dernière
// consigne ; other compte ceux qui viennent d'une autre partie que « report … ».
func (e *Engine) echoed(p *Pilot, said string) (words, same, other int) {
	var q Parsed
	last := " " + normalize(p.last, "", e.F, &q) + " "
	rest := ""
	for _, x := range strings.Split(p.last, ", ") {
		if !reTold.MatchString(x) {
			var r Parsed
			rest += " " + normalize(x, "", e.F, &r) + " "
		}
	}
	name := " " + joined(e.F.Name) + " " + plainText(p.Callsign) + " "
	for _, w := range strings.Fields(reFiller.ReplaceAllString(said, " ")) {
		if strings.Contains(name, " "+w+" ") || w == p.Rwy || w == p.lastRwy {
			continue // dit dans tous les messages
		}
		words++
		if strings.Contains(last, " "+w+" ") {
			same++
			if strings.Contains(rest, " "+w+" ") {
				other++
			}
		}
	}
	return
}

var reThanks = regexpMust(`\bthank`)

var reYes = regexpMust(`\b(?:affirm\w*|confirm\w*|agreed?|yes|yeah|yep|correct|that is right|roger)\b`)

// repeated reconnaît un collationnement sans rien à corriger ni à ajouter, même
// quand la reconnaissance vocale en a abîmé une partie.
func (e *Engine) repeated(p *Pilot, q *Parsed) bool {
	if p.last == "" || q.Request || e.Now().Sub(p.lastAt) > 40*time.Second {
		return false
	}
	if m := reSaidCode.FindStringSubmatch(q.Norm); m != nil && p.Code != "" && m[1] != p.Code && strings.Contains(p.last, "squawk "+p.Code) {
		if e.once(p, "code"+p.Code, time.Hour) { // une correction suffit
			e.say(p, "squawk", p.lastRwy, "negative, squawk %s", p.Code)
		}
		return true
	}
	if p.lastKind == "takeoff" && q.Intent == "takeoff" {
		return true // « cleared for takeoff » abîmé par la reconnaissance
	}
	if q.Intent != "mayday" && q.Intent != "minfuel" && (!reportable[q.Intent] || strings.Contains(q.Norm, "report")) {
		if words, same, _ := e.echoed(p, q.Norm); words >= 4 && same == words {
			return true // mot pour mot
		}
	}
	switch q.Intent {
	case "negative", "sayagain", "mayday", "pan", "minfuel", "unable", "goaround", "standby", "cancel", "abortapp", "radiocheck", "hello":
		return false
	}
	if q.Intent == "squawking" && p.XP.Wait {
		return false // il exécute la consigne
	}
	heard := q.Norm
	if q.Repaired != "" { // comparer ce qui a été dit, pas ce qui a été deviné
		var r Parsed
		heard = normalize(p.said, p.accepted(), e.F, &r)
	}
	words, same, other := e.echoed(p, heard)
	if q.Intent == "" && reThanks.MatchString(q.Norm) && words < 3 {
		return true
	}
	if q.Runway != "" && strings.Contains(q.Norm, "runway") && p.lastRwy != "" && q.Runway != p.lastRwy {
		return false // erreur de piste : à corriger
	}
	if other >= 3 && same*10 >= words*9 {
		return true // la consigne entière, mot pour mot
	}
	if e.truly(p, q) {
		return false // il y est vraiment : c'est une annonce
	}
	if reLater.MatchString(q.Norm) && reLaterAsk.MatchString(p.last) {
		return true
	}
	if reTold.MatchString(q.Norm) && reTold.MatchString(p.last) {
		return true // « will report operations complete »
	}
	switch {
	case words == 0 || q.Intent == "freqq" || q.Intent == "transq":
		return false
	case q.Score < 0.55:
		return same >= 3 || same == words && words > 1
	case q.Score < sureScore:
		return same >= 2 && same*4 >= words*3
	case q.Intent == "opsdone" || reportable[q.Intent]:
		return other >= 1 && same*4 >= words*3 // il répète aussi le reste de la consigne
	}
	return other >= 2 && same*4 >= words*3
}

// reportable : ce que l'ATC demande d'annoncer.
var reportable = map[string]bool{"ready": true, "vacated": true, "airborne": true, "downwind": true, "base": true, "final": true, "initial": true, "position": true, "highkey": true, "lowkey": true, "leave": true, "sight": true, "dearmed": true}

// truly dit si la position de l'avion confirme l'annonce.
func (e *Engine) truly(p *Pilot, q *Parsed) bool {
	o := e.track(p)
	if o == nil {
		return false
	}
	switch q.Intent {
	case "downwind", "base", "final":
		if o.Ground || p.Rwy == "" {
			return false
		}
		leg, _ := o.Leg(e.F, p.Rwy)
		return leg == q.Intent && !reWill.MatchString(q.Norm)
	case "ready", "lineup":
		return o.Ground && !reTold.MatchString(q.Norm) && o.Pos.Sub(e.holdPos(p, p.dep(e))).Len() < 120
	case "airborne":
		return !o.Ground
	case "vacated":
		return o.Ground && !o.onRunway(e.F) && p.Phase == phRollout
	case "position":
		pt := e.F.Point(q.Point)
		return pt != nil && o.Pos.Sub(pt.Pos).Len() < 3.5*nm
	}
	return false
}

// readback contrôle le collationnement. Vrai si le message est entièrement traité.
func (e *Engine) readback(p *Pilot, q *Parsed) bool {
	fresh := e.Now().Sub(p.lastAt) < 40*time.Second && p.lastKind != ""
	if fresh && !q.Request && e.alsoRunway(p.last, q.Runway, p.lastRwy) {
		q.Runway = p.lastRwy // il répète la piste à ne pas franchir
	}
	valid := q.Runway == e.F.RwyA || q.Runway == e.F.RwyB || fresh && q.Runway == p.lastRwy
	if q.Runway != "" && !valid {
		if fresh && p.lastRwy != "" {
			e.say(p, p.lastKind, p.lastRwy, "negative, runway %s, I say again, %s", p.lastRwy, stripAgain(p.last))
		} else {
			arr, dep := e.Runways()
			if o := e.track(p); o != nil && o.Ground {
				arr = dep
			}
			if e.F.stripOf(q.Runway) != nil {
				e.say(p, "", "", "negative, your runway is %s, request runway %s if required", p.Rwy, q.Runway)
				return true
			}
			e.say(p, "", "", "there is no runway %s at %s, runway in use is %s", q.Runway, e.F.Name, arr)
		}
		return true
	}
	if !fresh {
		return false
	}
	if q.Runway != "" && p.lastRwy != "" && q.Runway != p.lastRwy && !q.Request {
		e.say(p, p.lastKind, p.lastRwy, "negative, runway %s, I say again, %s", p.lastRwy, stripAgain(p.last))
		return true
	}
	o := e.track(p)
	leg := ""
	if o != nil && p.Rwy != "" {
		leg, _ = o.Leg(e.F, p.Rwy)
	}
	is := func(l ...string) bool {
		for _, x := range l {
			if q.Intent == x {
				return true
			}
		}
		return false
	}
	if q.Runway != "" && q.Runway == p.lastRwy && reOnlyRwy.MatchString(q.Norm) {
		return true // piste seule, correctement collationnée
	}
	echo := e.Now().Sub(p.lastAt) < 40*time.Second && !q.Request
	if q.Point != "" && q.Point == p.via && o != nil && o.Pos.Sub(e.F.Point(p.via).Pos).Len() < 3.5*nm && !reWill.MatchString(q.Norm) {
		return false // annonce réelle, même juste après la consigne
	}
	if echo && is("altimeter", "wind") {
		return true // pression ou vent répétés avec la consigne
	}
	if echo && q.Intent == "local" && q.Local != "" && (p.lastKind == "local" || p.lastKind == "join" || p.lastKind == "taxi") {
		return true // consignes répétées
	}
	switch p.lastKind {
	case "regime":
		if echo && (q.Intent == "regime" || q.Intent == "ifr" || q.Intent == "level" || q.Intent == "squawking" && strings.Contains(q.Norm, p.Code)) {
			return true
		}
	case "startup":
		if echo && is("startup", "altimeter", "wind") {
			return true
		}
	case "taxi":
		atHold := o != nil && o.Pos.Sub(e.holdPos(p, p.Rwy)).Len() < 120
		if echo && is("taxi", "taxiback", "altimeter", "crossrwy") || echo && is("squawking") && strings.Contains(q.Norm, p.Code) || echo && is("ready", "position") && !strings.Contains(q.Norm, "ready") && !atHold {
			return true // correct : le contrôleur se tait
		}
	case "hold":
		if echo && is("ready", "ack") && !strings.Contains(q.Norm, "ready") {
			return true
		}
	case "lineup":
		if echo && is("lineup") {
			return true
		}
	case "takeoff":
		// "Taking off", "rolling", "cleared for takeoff" : même sens après l'autorisation.
		if is("takeoff", "ready", "lineup") && !q.Request {
			return true
		}
	case "join":
		if echo && (e.Now().Sub(p.lastAt) < 25*time.Second && is("inbound", "landing", "overhead", "position") || is("downwind", "base", "final", "initial") && o != nil && leg != q.Intent && q.Intent != "initial") {
			return true
		}
		if echo && is("downwind", "base", "final", "initial") && reWill.MatchString(q.Norm) {
			return true
		}
	case "land":
		if echo && is("landing", "final", "inbound") {
			return true
		}
	case "goaround":
		if q.Intent == "goaround" || echo && is("downwind", "position", "ack") && leg != "downwind" {
			return true
		}
	case "vector":
		if echo && is("vectors", "heading", "final") {
			return true
		}
	}
	return false
}

var reOnlyRwy = regexpMust(`^runway \d+$`)

var reWill = regexpMust(`\b(will|join\w*|report|roger|wilco|call you|next|copy)\b`)

func stripAgain(s string) string {
	if i := strings.LastIndex(s, "I say again, "); i >= 0 {
		return s[i+13:]
	}
	return s
}

func (e *Engine) pickDep(p *Pilot, q Parsed) {
	arr, dep := e.Runways()
	if q.Circuits {
		p.Circuits = true
	}
	switch {
	case q.Runway != "" && (q.Request || p.Rwy == ""):
		p.Rwy = q.Runway
	case p.Circuits:
		p.Rwy = arr // tour de piste : même piste au décollage et à l'atterrissage
	default:
		p.Rwy = dep
	}
}

func (e *Engine) act(p *Pilot, q Parsed) {
	e.did(q.Intent)
	o := e.track(p)
	ground := o != nil && o.Ground
	air := o != nil && !o.Ground
	if ground && e.F.Point(q.Point) != nil {
		p.exit = q.Point
	}
	if q.Kind != "" && q.Intent != "takeoff" {
		p.Kind = q.Kind
	}
	// Au sol, « when airborne, request to re-enter the pattern » demande des tours de piste.
	if ground && reRePattern.MatchString(q.Norm) && (q.Intent == "inbound" || q.Intent == "airborne") {
		q.Intent = "circuits"
	}
	if q.Intent == "mayday" || q.Intent == "pan" || q.Intent == "minfuel" {
		e.urgent(p)
	}
	if e.closed(p, q, o) || e.local(p, q, o) || e.plainTalk(p, q, o) {
		return
	}
	if e.procs(p, q, o) {
		return
	}
	switch q.Intent {
	case "flightplan":
		e.planAsk(p, q)
	case "transq":
		e.saysTL(p)
	case "slotq":
		e.slotAsk(p, q)
	case "freqq":
		e.freqAsk(p, q)
	case "radiocheck":
		e.say(p, "", "", "%s", e.readability(p))
	case "hello":
		if p.Phase == phRollout && o != nil && o.onRunway(e.F) {
			e.say(p, "", "", "report runway vacated") // appel trop tôt, encore sur la piste
			return
		}
		if air && p.IFR.On && (p.Phase == phTakeoff || p.Phase == phDep) {
			e.ifrDepart(p, o)
			return
		}
		if air && p.IFR.On && p.IFR.Dest == e.F.main() && p.IFR.App == "" {
			e.wantIFR(p, Parsed{Intent: "ifr"})
			return
		}
		if !p.greeted && e.persona(p).Hello != "" {
			e.say(p, "", "", "pass your message") // déjà salué
			return
		}
		e.say(p, "", "", "good day, pass your message")
	case "sayagain":
		if p.last == "" {
			e.say(p, "", "", "pass your message")
		} else {
			e.say(p, p.lastKind, p.lastRwy, "I say again, %s", stripAgain(p.last))
		}
	case "startup":
		e.pickDep(p, q)
		e.planGreet(p)
		p.Phase = phStart
		e.say(p, "startup", p.Rwy, "start-up approved, runway in use %s, %s%s%sreport ready to taxi", p.Rwy, e.windText(), e.qnhText(), e.depSlot(p, 10*time.Minute))
	case "taxi":
		if air {
			e.say(p, "", "", "you appear to be airborne, say your intentions")
			return
		}
		if p.Phase == phRollout {
			e.taxiBack(p)
			return
		}
		e.taxi(p, q)
	case "taxiback":
		e.taxiBack(p)
	case "notready", "standby":
		if p.Pending == "takeoff" || p.Phase == phLineup || p.Phase == phHold {
			p.Pending = ""
			e.say(p, "hold", "", "roger, hold position, report ready")
		} else {
			e.say(p, "", "", "roger, standing by")
		}
	case "lineup", "ready", "takeoff":
		if ground && e.stillCrossing(p) {
			return
		}
		e.wantTakeoff(p, q)
	case "cancel":
		p.Pending = ""
		if air {
			e.say(p, "", "", "roger, say your intentions")
			return
		}
		p.Phase = phHold
		if o != nil && o.onRunway(e.F) {
			e.say(p, "", "", "roger, takeoff cancelled, vacate the runway when able and report vacated")
			p.Phase = phRollout
		} else {
			e.say(p, "hold", p.dep(e), "roger, takeoff cancelled, hold short runway %s", p.dep(e))
		}
	case "airborne":
		if ground {
			e.say(p, "", "", "you appear to be on the ground")
			return
		}
		p.Phase = phDep
		if p.IFR.On && o != nil {
			if p.Svc == svcTower {
				e.say(p, "contact", "", "%s", e.handoff(p, svcApproach, ""))
			} else {
				e.ifrDepart(p, o)
			}
			return
		}
		if p.Circuits {
			p.Phase = phPattern
			e.say(p, "join", p.Rwy, "roger, %s-hand circuit runway %s, report downwind", sideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
		} else {
			e.say(p, "", "", "roger, resume own navigation, report leaving the frequency")
		}
	case "altq":
		if pt := e.F.Point(q.Point); pt != nil {
			e.say(p, "", "", "point %s, %d feet or below", pt.Name, e.F.MaxFt)
			return
		}
		e.say(p, "", "", "control zone %d feet or below, circuit altitude %d feet", e.F.MaxFt, e.F.CircuitFt)
	case "shutdown":
		if !ground {
			e.say(p, "", "", "you appear to be airborne, say your intentions")
			return
		}
		p.Phase, p.Pending = phNew, ""
		e.say(p, "", "", "roger, shutdown approved, good day")
	case "climb":
		if ground {
			if p.Phase == phLineup || reNowReady.MatchString(q.Norm) && p.Phase != phTakeoff { // « ready, request unrestricted climb »
				p.pre += "unrestricted climb approved, "
				e.wantTakeoff(p, q)
				p.pre = ""
				return
			}
			e.say(p, "", "", "unrestricted climb approved after departure")
			return
		}
		p.Phase = phDep
		e.say(p, "", "", "unrestricted climb approved, remain V F R, report leaving the frequency%s", e.trafficTail(p))
	case "circuits":
		p.Circuits, p.Kind = true, "tg"
		if ground && p.Phase == phTakeoff { // déjà autorisé à décoller
			e.say(p, "", "", "closed traffic approved, report downwind")
			return
		}
		if ground && p.Rwy != "" && (o.onRunway(e.F) || o.Pos.Sub(e.holdPos(p, p.Rwy)).Len() < 120) && q.Runway == "" {
			p.Phase = phHold // déjà au point d'arrêt : ne pas le refaire rouler
			e.say(p, "", "", "closed traffic approved, %s", e.readyCall(p))
			return
		}
		if ground || o == nil && (p.Phase == phNew || p.Phase == phStart || p.Phase == phTaxi) {
			if p.Phase == phTaxi || p.Phase == phHold {
				e.pickDep(p, q)
				e.say(p, "taxi", p.Rwy, "circuits approved, taxi to %s, %s%s", e.taxiRoute(p), e.groundCode(p), e.handoff(p, svcTower, e.readyCall(p))+e.whenReady(p))
			} else {
				e.taxi(p, q)
			}
			return
		}
		e.inbound(p, q)
	case "inbound", "crossing", "position":
		if q.Intent == "crossing" {
			if air || o == nil {
				p.Phase = phDep
				e.say(p, "", "", "transit approved, %d feet or below, %sreport leaving the control zone%s", e.F.MaxFt, e.qnhText(), e.trafficTail(p))
				return
			}
			e.say(p, "hold", "", "hold position, say your intentions")
			return
		}
		if pt := e.F.Point(q.Point); pt != nil && q.Intent == "position" && (p.Phase == phDep || p.Phase == phTakeoff || p.Phase == phLeft) {
			if o != nil && o.Pos.Sub(pt.Pos).Len() > 3*nm {
				e.say(p, "", "", "roger, %s", e.toPoint(o, pt))
			} else {
				p.exit = ""
				e.say(p, "", "", "roger, resume own navigation, report leaving the frequency")
			}
			return
		}
		if q.Intent == "position" && (p.Phase == phDep || p.Phase == phTakeoff) {
			e.say(p, "", "", "roger")
			return
		}
		if q.Intent == "position" && (p.Phase == phPattern || p.Phase == phCleared) {
			e.say(p, "", "", "roger, continue")
			return
		}
		if q.Point == "" && p.via != "" && q.Intent == "position" {
			e.say(p, "join", p.Rwy, "roger, report point %s", e.F.Point(p.via).Name)
			return
		}
		e.inbound(p, q)
	case "overhead":
		p.Overhead = true
		e.inbound(p, q)
	case "vectors":
		e.wantVectors(p, q)
	case "ifr":
		e.wantIFR(p, q)
	case "cancelifr":
		p.stopIFR(false)
		p.Vector = false
		if ground {
			e.say(p, "", "", "I F R clearance cancelled, say your intentions")
			return
		}
		e.say(p, "", "", "I F R cancelled, remain V F R, say your intentions")
	case "regime":
		e.regime(p, q)
	case "opsdone":
		e.say(p, "", "", "roger, say your intentions")
	case "level":
		e.level(p, q, o)
	case "holding":
		e.holding(p, q, o)
	case "orbit":
		if ground {
			e.say(p, "", "", "you appear to be on the ground")
			return
		}
		e.say(p, "", "", "orbit %s approved, report complete", sideWord(e.F.PatternSide(p.dep(e))))
	case "follow":
		if o == nil {
			e.say(p, "", "", "unable, no radar contact")
			return
		}
		e.say(p, "", "", "identified, traffic service, %sreport leaving the frequency%s", e.qnhText(), e.trafficTail(p))
	case "sfo":
		if ground {
			e.say(p, "", "", "you appear to be on the ground")
			return
		}
		e.setArr(p, q)
		p.Phase, p.Overhead, p.Kind = phInbound, true, "low"
		e.say(p, "join", p.Rwy, "simulated flameout approved runway %s, %s%sreport high key", p.Rwy, e.windText(), e.qnhText())
	case "highkey":
		e.setArr(p, q)
		p.Phase = phPattern
		e.say(p, "join", p.Rwy, "roger, runway %s, report low key", p.Rwy)
	case "lowkey":
		e.setArr(p, q)
		p.Overhead = false
		e.landing(p, false)
	case "crossrwy":
		if o != nil && !o.Ground {
			e.inbound(p, q)
			return
		}
		rw := q.Runway
		if e.askCross(p, rw) {
			return
		}
		if rw == "" {
			rw = p.dep(e)
		}
		if t := e.runwayBusy(p); t != nil {
			e.say(p, "hold", rw, "hold short runway %s, %s on the runway", rw, spokenType(t.Type))
			return
		}
		for _, end := range []string{e.F.RwyA, e.F.RwyB} {
			for _, t := range e.others(p) {
				if l, d := t.Leg(e.F, end); l == "final" && d < 4*nm {
					e.say(p, "hold", rw, "hold short runway %s, traffic %s", rw, finalText(t, d))
					return
				}
			}
		}
		e.say(p, "hold", rw, "cross runway %s, report vacated", rw)
	case "initial":
		if ground {
			e.say(p, "", "", "you appear to be on the ground")
			return
		}
		e.setArr(p, q)
		p.Overhead, p.Phase = true, phPattern
		seq := "number 1"
		if n, a, _ := e.sequence(p, p.Rwy, 1e9); a != nil {
			seq = e.follow(n, a, p.Rwy)
		}
		e.say(p, "join", p.Rwy, "%s, %s break approved runway %s%s, report base", seq, sideWord(e.F.PatternSide(p.Rwy)), p.Rwy, e.flightTail(p, "break"))
	case "break":
		e.setArr(p, q)
		p.Phase = phPattern
		e.say(p, "", "", "roger, report base, check gear down")
	case "downwind", "base", "final":
		if p.pad && air {
			e.padLand(p)
			return
		}
		if ground {
			e.say(p, "", "", "you appear to be on the ground")
			return
		}
		if o != nil && q.Intent == "final" && (p.IFR.Fix || p.IFR.Talk) {
			if p.IFR.App == appILS {
				e.established(p, o, true)
			}
			return
		}
		e.legReport(p, q)
	case "landing":
		if ground && p.Phase != phCleared {
			e.say(p, "", "", "you appear to be on the ground, say your request")
			return
		}
		if p.pad && air {
			e.padLand(p)
			return
		}
		switch {
		case p.Phase == phCleared && !q.Request:
		case p.Phase == phPattern || p.Phase == phCleared:
			e.landing(p, false)
		default:
			if o != nil {
				arr, _ := e.Runways()
				if l, d := o.Leg(e.F, arr); l == "final" && d < 5*nm {
					e.setArr(p, q)
					p.Phase = phPattern
					e.landing(p, false)
					return
				}
			}
			e.inbound(p, q)
		}
	case "goaround":
		if p.IFR.App != "" && air {
			e.missed(p, "roger, ")
			return
		}
		e.goAround(p, "roger, ")
	case "abortapp":
		p.stopIFR(true)
		p.Vector, p.Pending, p.Extend = false, "", false
		p.Phase, p.via, p.Overhead, p.from = phInbound, "", false, ""
		e.say(p, "", "", "roger, approach cancelled, say your intentions")
	case "vacated":
		if o != nil && o.onRunway(e.F) {
			e.say(p, "", "", "you appear to be still on the runway, report when vacated")
			return
		}
		e.taxiBack(p)
	case "leave":
		if p.Phase == phLeft && !q.Request { // dernier au revoir : pas de réponse
			p.pre = ""
			return
		}
		if ground {
			e.say(p, "", "", "frequency change approved, good day")
			return
		}
		p.Phase, p.Pending, p.Vector = phLeft, "", false
		sq := ""
		if p.Code != "" && !p.CodeV { // fin du service radar : code commun
			sq = e.squawkVFR(p)
		}
		e.say(p, "", "", "frequency change approved, %sresume own navigation, good day", sq)
	case "wind":
		if w := e.windText(); w != "" {
			e.say(p, "", "", "%s", trim(w))
		} else {
			e.say(p, "", "", "wind information not available")
		}
	case "altimeter":
		if e.QNH > 0 && strings.Contains(q.Norm, "qfe") { // pression au niveau du terrain
			e.say(p, "", "", "%s", e.press("QFE", "QFE", e.QNH-e.F.ElevFt/27.3))
		} else if w := e.qnhText(); w != "" {
			e.say(p, "", "", "%s", trim(w))
		} else {
			e.say(p, "", "", "pressure information not available")
		}
	case "info":
		arr, dep := e.Runways()
		r := "runway in use " + arr
		if arr != dep {
			r = "landing runway " + arr + ", departure runway " + dep
		}
		name, _ := e.atis()
		e.say(p, "", "", "%s", trim("information "+name+", "+r+", "+e.windText()+e.wxText()+e.qnhText()))
	case "trafficq":
		e.say(p, "", "", "%s", e.trafficReport(p))
	case "sight":
		if p.adv != "" {
			p.visual[p.adv] = e.Now()
		}
		e.say(p, "", "", "roger, maintain visual separation")
	case "nocontact":
		t := e.Tr.Others[p.adv]
		if t == nil || o == nil {
			e.say(p, "", "", "roger")
			return
		}
		delete(p.visual, p.adv)
		e.say(p, "", "", "roger, %s", e.trafficText(o, t))
	case "navaid":
		e.navaid(p, q, o)
	case "msa":
		e.safeAlt(p)
	case "progressive":
		e.direct(p)
	case "heading":
		if ground && o != nil && (p.Phase == phTaxi || p.Phase == phHold || p.Phase == phRollout) {
			e.direct(p)
			return
		}
		if o == nil {
			e.say(p, "", "", "I do not have your position, proceed visually")
			return
		}
		if pt := e.F.Point(q.Point); pt != nil {
			e.say(p, "vector", "", "%s", e.toPoint(o, pt))
			return
		}
		v := e.F.Center().Sub(o.Pos)
		if v.Len() < 2*nm {
			e.say(p, "", "", "the field is at your %s, %s", clock(v.Hdg(), o.Trk), miles(v.Len()))
			return
		}
		e.say(p, "vector", "", "%s airfield heading %s, %s", e.F.Name, e.mag(v.Hdg()), miles(v.Len()))
	case "mayday":
		arr, _ := e.Runways()
		if o != nil {
			// Piste la plus directe, le vent passe après l'urgence.
			if d, c := e.F.Rel(e.F.Other(arr), o.Pos); d > 0 && math.Abs(c) < d {
				arr = e.F.Other(arr)
			}
		}
		if ground {
			e.say(p, "", "", "roger mayday, emergency services on the way, hold position and report souls on board")
			return
		}
		p.Rwy, p.Phase, p.Pending, p.Kind, p.Vector = arr, phCleared, "", "stop", false
		dir := ""
		if o != nil {
			v := e.F.Center().Sub(o.Pos)
			dir = fmt.Sprintf("field heading %s, %s, ", e.mag(v.Hdg()), miles(v.Len()))
		}
		e.say(p, "land", "", "roger mayday, %srunway %s, %scleared to land, emergency services standing by%s", dir, arr, e.windText(), map[bool]string{false: ", squawk 7700"}[e.noXP(p)])
	case "pan":
		p.Kind, p.Overhead = "stop", false
		if ground {
			e.say(p, "", "", "roger, say your intentions")
			return
		}
		e.setArr(p, q)
		p.Phase = phPattern
		e.say(p, "join", p.Rwy, "roger, priority landing, straight-in approach runway %s, %sreport final", p.Rwy, e.windText())
	case "divert":
		e.wantDivert(p, q, o)
	case "fault":
		e.fault(p, q, o)
	case "split":
		e.split(p, o)
	case "minfuel":
		e.minFuel(p, q, o)
	case "unable":
		e.say(p, "", "", "roger, say your intentions")
	case "disregard":
		e.say(p, "", "", "roger")
	case "affirm", "negative", "ack":
		// Accusé de réception : silence radio normal.
	}
}

func (e *Engine) taxi(p *Pilot, q Parsed) {
	e.pickDep(p, q)
	e.planGreet(p)
	p.Phase, p.Pending = phTaxi, ""
	if o := e.track(p); o != nil {
		if o.onRunway(e.F) {
			p.Phase = phHold
			e.say(p, "hold", p.Rwy, "you are on the runway, hold position, report ready for departure")
			return
		}
	}
	e.vfrNotice(p, false)
	e.say(p, "taxi", p.Rwy, "taxi to %s, %s%s%s%s%s", e.taxiRoute(p), e.qnhText(), e.groundCode(p), e.departQueue(p), e.depSlot(p, 5*time.Minute), e.handoff(p, svcTower, e.readyCall(p))+e.whenReady(p))
}

func (e *Engine) taxiBack(p *Pilot) {
	if o := e.track(p); o != nil && !o.Ground {
		e.say(p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	p.Phase, p.Pending, p.Rwy, p.Circuits, p.Overhead = phNew, "", "", false, false
	e.say(p, "taxi", "", "taxi to parking%s, good day", e.parkRoute(p))
	p.lastRwy = ""
}

func (e *Engine) wantTakeoff(p *Pilot, q Parsed) {
	o := e.track(p)
	if o != nil && !o.Ground {
		if p.Phase == phTakeoff || p.Phase == phDep {
			p.Phase = phDep
			return
		}
		e.say(p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	if p.Phase == phTakeoff && q.Request {
		e.clearTakeoff(p)
		return
	}
	if p.Phase == phTakeoff {
		return
	}
	if p.Rwy == "" || q.Request && q.Runway != "" || q.Circuits {
		e.pickDep(p, q)
	}
	// Encore au parking : il faut d'abord rouler.
	if o != nil && !heloPad(e.F, o) && !o.onRunway(e.F) && (p.Phase == phNew || p.Phase == phStart) && o.Pos.Sub(e.holdPos(p, p.Rwy)).Len() > 150 {
		e.taxi(p, q)
		return
	}
	why, lineup := e.takeoffBlock(p, p.Rwy)
	p.Rush = reRush.MatchString(q.Norm)
	if why == "" {
		switch on := o != nil && o.onRunway(e.F); {
		case p.Rush, on && !e.turning(p, o), heloPad(e.F, o), !lineup: // une arrivée approche : ne pas occuper la piste
			e.clearTakeoff(p)
		case on:
			p.Phase, p.Pending, p.clearAt = phLineup, "takeoff", time.Time{} // autorisé une fois dans l'axe
			e.say(p, "lineup", p.Rwy, "runway %s, line up and wait", p.Rwy)
		default:
			e.lineUp(p)
		}
		return
	}
	p.Pending, p.clearAt = "takeoff", time.Time{}
	switch {
	case o != nil && o.onRunway(e.F):
		p.Phase = phLineup
		e.say(p, "hold", p.Rwy, "hold position, traffic %s", why)
	case heloPad(e.F, o):
		p.Phase = phHold
		e.say(p, "hold", "", "hold position, traffic %s", why)
	case lineup:
		p.Phase = phLineup
		e.say(p, "lineup", p.Rwy, "runway %s, line up and wait, traffic %s", p.Rwy, why)
	default:
		p.Phase = phHold
		e.say(p, "hold", p.Rwy, "hold short runway %s, traffic %s", p.Rwy, why)
	}
}

// reRush : le pilote veut décoller sans s'arrêter sur la piste.
var reRush = regexpMust(`\b(?:immediate\w*|expedit\w*|without delay|no delay|right away|straight away|rolling takeoff|scramble\w*)\b`)

var reNowReady = regexpMust(`\b(?:ready|lined up|takeoff)\b`)

// readyCall est le compte rendu attendu : prêt à s'aligner au point d'arrêt, prêt
// au départ une fois sur la piste, ou depuis l'aire d'un hélicoptère.
func (e *Engine) readyCall(p *Pilot) string {
	if o := e.track(p); o != nil && (o.onRunway(e.F) || heloPad(e.F, o)) {
		return "report ready for departure"
	}
	return "report ready for line-up"
}

// lineWait laisse au pilote aligné le temps de dire « ready for departure ».
func (e *Engine) lineWait(p *Pilot) time.Duration {
	if p.Phase == phLineup {
		return 8 * time.Second
	}
	return 3 * time.Second
}

// lineUp fait aligner ; l'autorisation de décoller suit quand l'avion est dans l'axe.
func (e *Engine) lineUp(p *Pilot) {
	p.Phase, p.Pending, p.clearAt = phLineup, "takeoff", time.Time{}
	bt := ""
	from := e.holdPos(p, p.Rwy)
	if o := e.track(p); o != nil {
		from = o.Pos
	}
	if d, _ := e.F.Rel(p.Rwy, from); -d > 600 {
		bt = "backtrack approved, "
	}
	e.say(p, "lineup", p.Rwy, "runway %s, %sline up and wait", p.Rwy, bt)
}

// turning : sur la piste, mais pas encore dans l'axe du décollage.
func (e *Engine) turning(p *Pilot, o *Track) bool {
	return o.GS > 5 && math.Abs(angDiff(o.Trk, e.F.RwyHdg(p.Rwy))) > 25
}

// aligned dit si l'avion est aligné et presque arrêté. Sans position, on lui laisse
// le temps de le faire.
func (e *Engine) aligned(p *Pilot) bool {
	o := e.track(p)
	if o == nil {
		return e.Now().Sub(p.lastAt) > 25*time.Second
	}
	if !o.onRunway(e.F) || o.GS > 20 || e.turning(p, o) {
		return false
	}
	return math.Abs(angDiff(o.Trk, e.F.RwyHdg(p.Rwy))) <= 25 || e.Now().Sub(p.lastAt) > 25*time.Second && o.GS < 3
}

func (e *Engine) clearTakeoff(p *Pilot) {
	p.Phase, p.Pending, p.Rush = phTakeoff, "", false
	if o := e.track(p); heloPad(e.F, o) && !p.IFR.On {
		e.say(p, "takeoff", "", "%scleared for takeoff from present position, remain clear of runway %s, report leaving the zone", e.windText(), p.Rwy)
		return
	}
	bt, after := "", ""
	from := e.holdPos(p, p.Rwy)
	if o := e.track(p); o != nil {
		from = o.Pos
	}
	if d, _ := e.F.Rel(p.Rwy, from); -d > 600 {
		bt = "backtrack approved, "
	}
	if p.IFR.On {
		after = ", when airborne " + e.handoff(p, svcApproach, "report passing 1000 feet")
	} else if x := e.localTail(p); x != "" {
		after = x
	} else if p.Circuits {
		after = fmt.Sprintf(", after departure %s-hand circuit, report downwind", sideWord(e.F.PatternSide(p.Rwy)))
	} else if pt := e.F.Point(p.exit); pt != nil {
		after = ", after departure proceed to point " + pt.Name
	}
	e.say(p, "takeoff", p.Rwy, "runway %s, %s%scleared for takeoff%s%s", p.Rwy, bt, e.windText(), e.wake(p, true)+e.flightTail(p, "takeoff"), after)
}

func (e *Engine) setArr(p *Pilot, q Parsed) {
	arr, _ := e.Runways()
	switch {
	case q.Runway != "" && q.Request:
		p.Rwy = q.Runway
	case p.Phase != phInbound && p.Phase != phPattern && p.Phase != phCleared || p.Rwy == "":
		p.Rwy = arr
	}
}

func (e *Engine) inbound(p *Pilot, q Parsed) {
	o := e.track(p)
	p.stopIFR(true)
	if o != nil && o.Ground {
		e.say(p, "", "", "you appear to be on the ground, say your request")
		return
	}
	e.setArr(p, q)
	if p.pad = o != nil && helo(o.Type) && q.Runway == "" && !q.Circuits && !p.Overhead; p.pad {
		e.padInbound(p, o)
		return
	}
	if q.Circuits {
		p.Circuits, p.Kind = true, "tg"
	}
	p.Phase, p.Pending, p.Vector = phInbound, "", false
	e.vfrNotice(p, true)
	info := e.windText() + e.qnhText()
	if o != nil && o.AltFt > float64(e.ta()) && e.tlText() != "" && e.once(p, "tldown", 3*time.Minute) {
		info += e.tlText() + ", "
	}
	dist := q.Dist * nm
	if o != nil {
		dist = o.Pos.Sub(e.F.Center()).Len()
		was := p.via
		p.via = ""
		if pt := e.entry(p.Rwy, q.Point, o); pt != nil && !strings.Contains(q.Norm, "straightin") {
			p.via, p.viaAt = pt.Key, time.Time{}
			if was == pt.Key {
				e.say(p, "join", p.Rwy, "roger, proceed to %s, report point %s", e.toPoint(o, pt), pt.Name)
				return
			}
			e.say(p, "join", p.Rwy, "runway %s, %senter the control zone via %s, %d feet or below, report point %s%s", p.Rwy, info, e.toPoint(o, pt), e.F.MaxFt, pt.Name, e.trafficTail(p))
			return
		}
	}
	if dist > 15*nm {
		hdg := ""
		if o != nil {
			hdg = "proceed heading " + e.mag(e.F.Center().Sub(o.Pos).Hdg()) + ", "
		}
		e.say(p, "join", p.Rwy, "roger, runway %s, %s%sreport 10 miles", p.Rwy, info, hdg)
		return
	}
	zone := ""
	if dist > 4*nm {
		zone = fmt.Sprintf("enter the control zone %d feet or below, ", e.F.MaxFt)
	}
	if p.Overhead {
		e.say(p, "join", p.Rwy, "overhead approach approved runway %s, %s%d feet, %s%s", p.Rwy, info, e.F.CircuitFt, e.handoff(p, svcTower, "report 5 mile initial"), e.trafficTail(p))
		return
	}
	join := fmt.Sprintf("join %s downwind", sideWord(e.F.PatternSide(p.Rwy)))
	rep := "report downwind"
	if o != nil {
		d, c := e.F.Rel(p.Rwy, o.Pos)
		s := e.F.PatternSide(p.Rwy)
		wrong := false
		if math.Abs(c) > 0.7*nm {
			wrong = float64(s)*c < 0 && !e.F.CircuitBoth(p.Rwy)
			if !wrong {
				s = int(math.Copysign(1, c))
			}
		}
		switch {
		case d > 2*nm && math.Abs(c) < 0.6*d:
			join, rep = "straight-in approach", "report 3 mile final"
		case wrong:
			join = "cross overhead, join " + sideWord(s) + " downwind"
		case d > 1*nm:
			join, rep = "join "+sideWord(s)+" base", "report base"
		default:
			join = "join " + sideWord(s) + " downwind"
		}
	}
	e.say(p, "join", p.Rwy, "%s%s runway %s, %s%s%s", zone, join, p.Rwy, info, e.handoff(p, svcTower, rep), e.trafficTail(p))
}

func (e *Engine) legReport(p *Pilot, q Parsed) {
	e.setArr(p, q)
	p.Vector, p.Overhead, p.via = false, false, ""
	o := e.track(p)
	if q.Intent == "final" && p.Phase == phCleared {
		e.landing(p, false)
		return
	}
	p.Phase = phPattern
	if q.Intent == "final" {
		if o != nil {
			d, _ := e.F.Rel(p.Rwy, o.Pos)
			if d > 7*nm {
				e.say(p, "join", p.Rwy, "roger, continue approach runway %s, report 3 mile final", p.Rwy)
				return
			}
		}
		e.landing(p, false)
		return
	}
	next := "report base"
	if q.Intent == "base" {
		next = "report final"
	}
	seq := "number 1"
	if o != nil {
		_, dist := o.Leg(e.F, p.Rwy)
		if dist == 0 {
			dist = 6 * nm
		}
		n, a, _ := e.sequence(p, p.Rwy, dist)
		seq = e.follow(n, a, p.Rwy)
		if q.Intent == "downwind" {
			if t := e.squeeze(p, o); t != nil {
				p.Extend = true
				_, d := t.Leg(e.F, p.Rwy)
				e.say(p, "join", p.Rwy, "extend downwind, number %d, traffic %s, I will call your base", max(n, 2), finalText(t, d))
				return
			}
		}
	}
	e.say(p, "join", p.Rwy, "runway %s, %s, %s", p.Rwy, seq, next)
}

// squeeze renvoie l'avion en finale avec lequel virer maintenant créerait un conflit.
func (e *Engine) squeeze(p *Pilot, o *Track) *Track {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	turn := math.Max(d, nm)
	mine := o.eta((turn - d) + math.Abs(c) + turn)
	for _, t := range e.others(p) {
		if l, td := t.Leg(e.F, p.Rwy); l == "final" {
			if s := t.eta(td); s > mine-60 && s < mine+45 {
				return t
			}
		}
	}
	return nil
}

func (e *Engine) clearText(p *Pilot) string {
	switch p.Kind {
	case "tg":
		return "cleared touch and go"
	case "low":
		return "cleared low approach"
	}
	if p.cable {
		return e.cableText() + ", cleared to land"
	}
	return "cleared to land"
}

// landing donne la clairance d'atterrissage ou la diffère.
func (e *Engine) landing(p *Pilot, auto bool) {
	o := e.track(p)
	dist := 3 * nm
	if o != nil {
		l, d := o.Leg(e.F, p.Rwy)
		if l != "" {
			dist = d
		} else {
			dd, _ := e.F.Rel(p.Rwy, o.Pos)
			dist = math.Max(math.Abs(dd), nm)
		}
	}
	n, a, _ := e.sequence(p, p.Rwy, dist)
	busy := e.runwayBusy(p)
	again := !auto && p.Phase == phCleared
	head := e.headOn(p)
	if a == nil && busy == nil && head == nil {
		p.Phase, p.Pending, p.touched = phCleared, "", false
		if again {
			e.say(p, "land", p.Rwy, "roger, runway %s, %s", p.Rwy, e.clearText(p))
			return
		}
		e.say(p, "land", p.Rwy, "runway %s, %s%s%s, check gear down", p.Rwy, e.windText(), e.clearText(p), e.wake(p, false)+e.flightTail(p, ""))
		return
	}
	if auto && p.Pending == "landing" {
		return
	}
	p.Phase, p.Pending, p.clearAt = phPattern, "landing", time.Time{}
	switch {
	case head != nil:
		e.say(p, "join", p.Rwy, "continue approach, traffic %s opposite direction", spokenType(head.Type))
	case a != nil:
		e.say(p, "join", p.Rwy, "continue approach, %s", e.follow(n, a, p.Rwy))
	default:
		e.say(p, "join", p.Rwy, "continue approach runway %s, %s on the runway", p.Rwy, spokenType(busy.Type))
	}
}

// headOn repère un avion en finale sur la piste opposée, ou qui vient d'en décoller.
func (e *Engine) headOn(p *Pilot) *Track {
	for _, t := range e.others(p) {
		if l, d := t.Leg(e.F, e.F.Other(p.Rwy)); l == "final" && t.eta(d) < 120 {
			return t
		}
		d, c := e.F.Rel(p.Rwy, t.Pos)
		if !t.Ground && d > -e.F.Length && d < 2*nm && math.Abs(c) < 800 && t.agl(e.F) < 1500 && math.Abs(angDiff(t.Trk, e.F.RwyHdg(p.Rwy))) > 150 {
			return t
		}
	}
	return nil
}

func (e *Engine) goAround(p *Pilot, pre string) {
	if p.Rwy == "" {
		p.Rwy, _ = e.Runways()
	}
	p.Phase, p.Pending, p.Extend, p.touched, p.from, p.gaAt = phPattern, "", false, false, "", e.Now()
	e.say(p, "goaround", p.Rwy, "%sgo around, climb %d feet, %s-hand circuit runway %s, report downwind", pre, e.F.CircuitFt, sideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
}

// ---- Guidage radar vers une finale à vue ----------------------------------

func (e *Engine) wantVectors(p *Pilot, q Parsed) {
	o := e.track(p)
	p.stopIFR(true)
	if o == nil {
		e.say(p, "", "", "unable vectors, no radar contact, join V F R and report downwind")
		p.Phase = phInbound
		return
	}
	if o.Ground {
		e.say(p, "", "", "you appear to be on the ground, say your request")
		return
	}
	e.setArr(p, q)
	e.guidable(p, q)
	if !e.F.CanVector(p.Rwy) {
		to := "the field heading " + e.mag(e.F.Center().Sub(o.Pos).Hdg())
		p.Phase = phInbound
		if pt := e.entry(p.Rwy, "", o); pt != nil {
			p.via, p.viaAt = pt.Key, time.Time{}
			e.say(p, "join", p.Rwy, "unable vectors runway %s, remain V F R, proceed to %s, report point %s", p.Rwy, e.toPoint(o, pt), pt.Name)
			return
		}
		e.say(p, "", "", "unable vectors runway %s, remain V F R, proceed to %s, report downwind", p.Rwy, to)
		return
	}
	if to := e.landSide(p, o); to != "" {
		e.say(p, "vector", "", "unable vectors in your sector due to terrain, own navigation to %s, then request vectors again", to)
		return
	}
	p.via = ""
	p.Phase, p.Vector, p.vecAt, p.vecStage, p.vecAlt, p.vecHdg = phInbound, true, time.Time{}, 0, 0, -1
	e.vector(p, o, "radar contact, vectors for visual approach runway "+p.Rwy+", ")
}

// landSide : côté terre, donne le point sûr à rejoindre avant tout guidage.
func (e *Engine) landSide(p *Pilot, o *Track) string {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	if e.F.Flat || !(d < -nm || d < 3*nm && math.Abs(c) > 8*nm) {
		return ""
	}
	pt := &Point{Name: "", Pos: e.F.From(p.Rwy, 9*nm, 0)}
	for i := range e.F.Points {
		x := &e.F.Points[i]
		if a, _ := e.F.Rel(p.Rwy, x.Pos); a > 0 && e.F.Allowed(*x, p.Rwy) && (pt.Name == "" || o.Pos.Sub(x.Pos).Len() < o.Pos.Sub(pt.Pos).Len()) {
			pt = x
		}
	}
	to := e.toPoint(o, pt)
	if pt.Name == "" {
		to = "a 9 mile final" + strings.TrimPrefix(to, "point ")
	}
	return to
}

// vecFt donne une altitude de guidage : hauteur au-dessus du terrain, arrondie.
func (e *Engine) vecFt(above float64) int {
	return int(math.Round((above+e.F.ElevFt)/500) * 500)
}

// vector calcule le prochain cap. Le parcours reste au-dessus de la mer.
func (e *Engine) vector(p *Pilot, o *Track, pre string) {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	crs := e.F.RwyHdg(p.Rwy)
	if e.Now().Before(p.IFR.out) {
		if pre != "" {
			p.vecHdg, p.vecAlt, p.vecAt = norm360(crs+180), e.vecFt(3000), e.Now()
			e.say(p, "vector", "", "%s%s, climb %s", pre, e.turn(o, p.vecHdg), e.safeLvl(p.vecAlt))
		}
		return
	}
	side := 1.0
	if c < 0 {
		side = -1
	}
	ac := math.Abs(c)
	lead := math.Max(1.2*nm, o.GS*kt*22) // anticipation du virage
	if d > 5*nm && ac < lead && d < 25*nm {
		p.Vector, p.Phase = false, phPattern
		h := crs
		if ac > 0.25*nm {
			h = norm360(crs - side*30)
		}
		if p.IFR.App != "" {
			p.Phase = phInbound
			e.ifrFix(p, o, h)
			return
		}
		e.say(p, "vector", p.Rwy, "%s%s, descend %s, cleared visual approach runway %s, %s", pre, e.turn(o, h), e.interceptText(p, o), p.Rwy, e.handoff(p, svcTower, "report 5 mile final"))
		return
	}
	var h float64
	alt := e.vecFt(3000)
	if d >= 7.5*nm || p.vecStage == 1 && d > 6*nm {
		p.vecStage = 1
		h = crs - side*90
		if d > 14*nm { // loin : cap direct vers l'axe à 9 milles
			h = e.F.From(p.Rwy, 9*nm, 0).Sub(o.Pos).Hdg()
		}
	} else {
		p.vecStage = 0
		h = e.F.From(p.Rwy, 9*nm, side*math.Max(4*nm, math.Min(ac, 6*nm))).Sub(o.Pos).Hdg()
	}
	h = norm360(h) // un cap négatif passerait pour « aucun cap donné »
	now := e.Now()
	if p.vecHdg >= 0 && (math.Abs(angDiff(h, p.vecHdg)) < 12 || now.Sub(p.vecAt) < 15*time.Second) {
		return
	}
	alt = e.mva(o, h, alt)
	p.vecAt, p.vecHdg = now, h
	av := ""
	if p.vecAlt != alt {
		p.vecAlt = alt
		av = ", altitude " + e.safeLvl(alt)
		if x := e.down(p, o, alt); strings.Contains(pre, trim(e.qnhText())) {
			av += strings.Replace(x, ", "+trim(e.qnhText()), "", 1) // pression déjà dite
		} else {
			av += x
		}
	}
	e.say(p, "vector", "", "%s%s%s", pre, e.turn(o, h), av)
}

func (e *Engine) turn(o *Track, h float64) string {
	x := angDiff(h, o.Trk)
	switch {
	case x > 8:
		return "turn right heading " + e.mag(h)
	case x < -8:
		return "turn left heading " + e.mag(h)
	}
	return "continue heading " + e.mag(h)
}

// ---- Information de trafic -------------------------------------------------

func (e *Engine) trafficText(o, t *Track) string {
	v := t.Pos.Sub(o.Pos)
	alt := "same altitude"
	if x := t.AltFt - o.AltFt; math.Abs(x) >= 300 {
		w := "above"
		if x < 0 {
			w = "below"
		}
		alt = fmt.Sprintf("%d feet %s", round(math.Abs(x), 100), w)
	}
	dir := ""
	switch x := math.Abs(angDiff(t.Trk, o.Trk)); {
	case t.GS < 20:
	case x > 140:
		dir = "opposite direction, "
	case x < 40:
		dir = "same direction, "
	default:
		dir = "crossing, "
	}
	return fmt.Sprintf("traffic %s, %s, %s%s", clock(v.Hdg(), o.Trk), miles(v.Len()), dir, alt)
}

func (e *Engine) near(p *Pilot) []*Track {
	o := e.track(p)
	var l []*Track
	for _, t := range e.others(p) {
		if t.Ground && !t.onRunway(e.F) || t.Pos.Sub(e.F.Center()).Len() > 15*nm {
			continue
		}
		if !t.Ground && o != nil && math.Abs(t.AltFt-o.AltFt) > 6000 && t.AltFt > 8000 {
			continue
		}
		l = append(l, t)
	}
	return l
}

func (e *Engine) trafficReport(p *Pilot) string {
	if !e.Tr.SeesOthers {
		return "traffic information not available, maintain own lookout"
	}
	l := e.near(p)
	if len(l) == 0 {
		return "no reported traffic"
	}
	o := e.track(p)
	var s []string
	for i, t := range l {
		if i == 3 {
			break
		}
		switch {
		case t.Ground:
			s = append(s, spokenType(t.Type)+" on the runway")
		case o != nil && !o.Ground:
			s = append(s, e.trafficText(o, t))
		default:
			v := t.Pos.Sub(e.F.Center())
			s = append(s, fmt.Sprintf("%s %s %s of the field, %d feet", spokenType(t.Type), miles(v.Len()), cardinal(v.Hdg()), round(math.Max(t.AltFt, 100), 100)))
		}
	}
	return strings.Join(s, ", ")
}

func (e *Engine) trafficTail(p *Pilot) string {
	n := 0
	for _, t := range e.near(p) {
		if !t.Ground {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return ", one aircraft in the zone"
	}
	return fmt.Sprintf(", %d aircraft in the zone", n)
}

// cpa renvoie le temps (s) et les écarts au point de rapprochement maximal.
func cpa(a, b *Track, trk, vs float64) (t, horiz, vert float64) {
	v := dirVec(b.Trk).Mul(b.GS * kt).Sub(dirVec(trk).Mul(a.GS * kt))
	r := b.Pos.Sub(a.Pos)
	if q := v.Dot(v); q > 1 {
		t = clamp(-r.Dot(v)/q, 0, 120)
	}
	return t, r.Add(v.Mul(t)).Len(), math.Abs((b.AltFt - a.AltFt) + (b.VS-vs)/60*t)
}

func (e *Engine) conflicts(p *Pilot, o *Track) {
	now := e.Now()
	for _, t := range e.others(p) {
		if t.Ground {
			continue
		}
		dist := t.Pos.Sub(o.Pos).Len()
		// Patrouille : même vitesse vectorielle, tout près, durablement.
		if dist < 0.6*nm && math.Abs(t.GS-o.GS) < 40 && math.Abs(angDiff(t.Trk, o.Trk)) < 20 && math.Abs(t.AltFt-o.AltFt) < 800 {
			if p.mates[t.ID].IsZero() && p.Phase != phPattern && p.Phase != phCleared {
				p.mates[t.ID] = now
			}
		} else if dist > 1.5*nm {
			delete(p.mates, t.ID)
		}
		tm, h, v := cpa(o, t, o.Trk, o.VS)
		if dist > 8*nm || now.Sub(p.visual[t.ID]) < 90*time.Second {
			continue
		}
		if tm < 35 && h < 0.35*nm && v < 350 && tm > 0 && now.Sub(p.told["!"+t.ID]) > 25*time.Second {
			p.told["!"+t.ID], p.told[t.ID], p.adv = now, now, t.ID
			e.say(p, "", "", "traffic alert, %s, %s", e.trafficText(o, t), e.escape(p, o, t))
			continue
		}
		if tm < 90 && h < nm && v < 800 && tm > 0 && now.Sub(p.told[t.ID]) > 60*time.Second {
			p.told[t.ID], p.adv = now, t.ID
			e.say(p, "", "", "%s, %s, report in sight", e.trafficText(o, t), spokenType(t.Type))
		}
	}
}

// escape choisit la manœuvre qui éloigne le plus de tous les trafics proches.
// Descendre n'est jamais proposé, à cause du relief.
func (e *Engine) escape(p *Pilot, o, threat *Track) string {
	type opt struct {
		text     string
		trk, vs  float64
		terrainy bool
	}
	opts := []opt{
		{"climb immediately", o.Trk, 2500, false},
		{"turn right immediately heading " + e.mag(o.Trk+45), o.Trk + 45, 0, true},
		{"turn left immediately heading " + e.mag(o.Trk-45), o.Trk - 45, 0, true},
	}
	best, bv := opts[0], -1.0
	for _, x := range opts {
		if x.terrainy && !e.safeTurn(o, x.trk) {
			continue
		}
		m := math.Inf(1)
		for _, t := range e.others(p) {
			if t.Ground || t.Pos.Sub(o.Pos).Len() > 6*nm {
				continue
			}
			_, h, v := cpa(o, t, x.trk, x.vs)
			m = math.Min(m, h/nm+v/1000)
		}
		if m > bv+0.05 {
			best, bv = x, m
		}
	}
	return best.text
}

// safeTurn refuse un virage vers l'intérieur des terres, montagneux, à basse altitude.
func (e *Engine) safeTurn(o *Track, trk float64) bool {
	if e.F.Flat {
		return true
	}
	if o.agl(e.F) > 10000 {
		return true
	}
	if !e.F.VecA {
		return false
	}
	d, _ := e.F.Rel(e.F.RwyA, o.Pos.Add(dirVec(trk).Mul(3*nm)))
	return d > 0
}

// ---- Surveillance continue -------------------------------------------------

func (e *Engine) once(p *Pilot, key string, every time.Duration) bool {
	if e.Now().Sub(p.told[key]) < every {
		return false
	}
	p.told[key] = e.Now()
	return true
}

// Tick est appelé une fois par seconde.
func (e *Engine) Tick() {
	now := e.Now()
	e.Tr.Prune(now)
	e.sideTick()
	e.authTick()
	e.iaTraffic()
	e.pickStrip()
	e.surpriseTick()
	e.closedTick()
	if len(e.NoFly) > 0 {
		p := e.Pilots["own"]
		e.zoneWatch(e.Tr.Own, p == nil || now.Sub(p.lastAt) > 5*time.Second)
	}
	for _, p := range e.Pilots {
		if !p.contacted || p.Phase == phLeft {
			continue
		}
		o := e.track(p)
		quiet := now.Sub(p.lastAt) > 5*time.Second // laisser le pilote répondre
		if p.Pending == "takeoff" && quiet {
			why, free := e.takeoffBlock(p, p.Rwy)
			if why != "" || p.Phase == phLineup && !e.aligned(p) {
				p.clearAt = time.Time{}
			} else if p.clearAt.IsZero() {
				p.clearAt = now
			} else if now.Sub(p.clearAt) > e.lineWait(p) {
				if p.Phase == phLineup || p.Rush || !free || heloPad(e.F, o) || o != nil && o.onRunway(e.F) {
					e.clearTakeoff(p)
				} else {
					e.lineUp(p)
				}
			}
		}
		if o == nil {
			if p.Pending == "landing" && quiet && e.runwayBusy(p) == nil {
				e.landing(p, true)
			}
			continue
		}
		if e.nordoTick(p, o) {
			continue
		}
		e.planTick(p, o, quiet)
		e.slotTick(p, o, quiet)
		e.fixTick(p, quiet)
		e.relieve(p, o, quiet)
		e.watch(p, o, quiet)
		e.xpWatch(p, o, quiet)
		e.lowAlert(p, o)
		e.emergencyCode(p, o, quiet)
		e.gearWatch(p, o)
		if !o.Ground && o.agl(e.F) > 300 && p.Rule != "T" && (p.Phase == phEnroute || o.Pos.Sub(e.F.Center()).Len() < 20*nm) {
			e.conflicts(p, o)
		}
	}
}

func (e *Engine) watch(p *Pilot, o *Track, quiet bool) {
	now := e.Now()
	// Un transfert ne lie la position suivante que pour la phase en cours.
	if p.from == svcApproach && (o.Ground || p.Phase == phDep || p.Phase == phLeft) || p.from == svcGround && !o.Ground {
		p.from = ""
	}
	if p.Phase == phEnroute {
		e.routeWatch(p, o, quiet)
		return
	}
	if e.ifrWatch(p, o, quiet) {
		return
	}
	radar := p.IFR.App == appRadar
	if !radar && p.Svc != "" && p.Svc != svcTower && (p.Phase == phPattern || p.Phase == phCleared || p.Phase == phLineup) || p.Svc == svcGround && !o.Ground {
		// Le pilote n'est pas passé sur la tour : on le lui rappelle sans rien autoriser.
		if quiet && e.once(p, "handoff", time.Minute) {
			e.wrong(p, svcTower)
		}
		return
	}
	if (p.Phase == phPattern || p.Phase == phCleared) && e.wrongStrip(p, o, quiet) {
		return
	}
	e.crossing(p, o)
	onRwy := o.onRunway(e.F)
	away := o.Pos.Sub(e.F.Center()).Len()
	switch p.Phase {
	case phTaxi, phHold:
		e.strayed(p, o)
		if !o.Ground {
			p.Phase, p.Pending = phDep, ""
			return
		}
		if onRwy && o.GS > 2 && e.once(p, "incursion", 90*time.Second) {
			p.Phase = phLineup
			if why, _ := e.takeoffBlock(p, p.Rwy); why != "" {
				e.say(p, "", "", "you have entered the runway without clearance, vacate immediately, traffic %s", why)
				p.Phase = phHold
			} else {
				e.say(p, "hold", p.Rwy, "you have entered the runway without clearance, hold position, report ready for departure")
			}
		}
	case phLineup:
		if o.GS > 45 && e.once(p, "roll", time.Minute) {
			if why, _ := e.takeoffBlock(p, p.Rwy); why != "" {
				e.say(p, "", "", "stop immediately, you are not cleared for takeoff, traffic %s", why)
			} else {
				p.Phase, p.Pending = phTakeoff, ""
				e.say(p, "", "", "no takeoff clearance was issued, runway is clear, continue")
			}
		}
	case phTakeoff:
		if !o.Ground && o.agl(e.F) > 150 {
			p.Phase, p.touched = phDep, false
			if p.Circuits {
				p.Phase = phPattern
			}
		}
	case phDep:
		if p.IFR.On && p.Svc == svcTower && away > 3*nm && quiet {
			if e.once(p, "handoff", time.Minute) {
				e.say(p, "contact", "", "%s", e.handoff(p, svcApproach, ""))
			}
			return
		}
		if d := p.IFR.Dest; p.Reg != "" && p.Svc != "" && away > 15*nm && quiet || p.IFR.On && d != nil && d != e.F.main() && p.Svc != "" && away > 15*nm && quiet && e.toField(d).Sub(o.Pos).Len() > 40*nm {
			// Loin de tout terrain : l'organisme en route du régime prend la suite.
			if p.Reg == "" {
				p.Reg = regCAG
			}
			if p.Rule == "" {
				p.Rule = "V"
			}
			svc := regimeSvc(p.Reg)
			p.Phase, p.want = phEnroute, &Parsed{Intent: "regime", Score: 1, Request: true, Norm: strings.ToLower(p.Reg)}
			p.Zone = zoneOf[e.F]
			if p.Zone.Old {
				p.Phase = phLeft
				e.say(p, "", "", "resume own navigation, frequency change approved, good day")
				return
			}
			e.transfer(p, svc)
			e.say(p, "contact", "", "%s, good day", e.contact(p, p.Zone.station(svc), e.zoneFreqs(p.Zone, svc)))
			return
		}
		if d := p.IFR.Dest; p.IFR.On && d != nil && away > 15*nm && quiet {
			p.Phase = phLeft
			if d == e.F.main() {
				p.Phase = phInbound
				return
			}
			e.say(p, "contact", "", "%s, good day", e.contact(p, d.Name+" Approach", d.Freqs(svcApproach)))
			return
		}
		if p.Reg != "" && p.Svc != "" {
			return
		}
		if away > 10*nm && quiet {
			p.Phase = phLeft
			e.say(p, "", "", "leaving %s control zone, resume own navigation, frequency change approved, good day", e.F.Name)
		}
	case phInbound:
		if p.pad {
			return
		}
		if p.Vector && quiet {
			e.vector(p, o, "")
			return
		}
		if pt := e.F.Point(p.via); pt != nil && (o.Pos.Sub(pt.Pos).Len() < 0.8*nm || away < pt.Pos.Sub(e.F.Center()).Len()-0.5*nm) {
			// Point passé sans annonce : l'ATC enchaîne de lui-même.
			if p.viaAt.IsZero() {
				p.viaAt = now
			} else if quiet && now.Sub(p.viaAt) > 12*time.Second {
				e.inbound(p, Parsed{Point: pt.Key})
				return
			}
		}
		e.autoFinal(p, o, quiet)
	case phPattern:
		if p.Extend {
			if l, _ := o.Leg(e.F, p.Rwy); l == "final" || l == "base" {
				p.Extend = false
			} else if e.squeeze(p, o) == nil && quiet {
				p.Extend = false
				e.say(p, "join", p.Rwy, "turn base now, runway %s, report final", p.Rwy)
			}
		}
		e.autoFinal(p, o, quiet)
	case phCleared:
		l, d := o.Leg(e.F, p.Rwy)
		if !o.Ground && l == "final" && d < 1.3*nm && o.agl(e.F) < 900 && !p.touched {
			if t := e.runwayBusy(p); t != nil && t.GS < 40 || t != nil && d < 0.5*nm {
				e.goAround(p, "")
				return
			}
			if n, _, gap := e.sequence(p, p.Rwy, d); n > 1 && gap > 0 && gap < 0.5*nm {
				e.goAround(p, "too close to preceding traffic, ")
				return
			}
		}
		if onRwy {
			p.touched = true
			if p.Kind == "stop" && o.GS < 60 && o.GS > 0 {
				p.Phase, p.landed = phRollout, true
				p.stopIFR(false)
				e.say(p, "taxi", "", "%s, %s", e.vacate(p.Rwy), e.whenVacated(p))
				return
			}
		}
		dd, _ := e.F.Rel(p.Rwy, o.Pos)
		if !o.Ground && -dd > 600 && o.VS > 200 && (p.touched || -dd > e.F.Length*0.6) && math.Abs(angDiff(o.Trk, e.F.RwyHdg(p.Rwy))) < 60 && o.agl(e.F) > 150 {
			// Remise de gaz, toucher ou passage bas terminé.
			if p.IFR.App != "" {
				e.missed(p, "")
				return
			}
			p.Phase, p.touched, p.Pending = phPattern, false, ""
			e.say(p, "join", p.Rwy, "%s-hand circuit runway %s, report downwind", sideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
		}
	}
}

// autoFinal gère un pilote en finale qui n'a pas encore de clairance.
func (e *Engine) autoFinal(p *Pilot, o *Track, quiet bool) {
	if p.Rwy == "" || o.Ground {
		return
	}
	l, d := o.Leg(e.F, p.Rwy)
	if l != "final" {
		return
	}
	if p.Svc == svcApproach {
		if quiet && d < 8*nm && e.once(p, "handoff", time.Minute) {
			e.wrong(p, svcTower)
		}
		return
	}
	busy := e.runwayBusy(p)
	if d < 0.6*nm && o.agl(e.F) < 700 && (busy != nil || e.headOn(p) != nil) {
		if p.gaAt.IsZero() || e.Now().Sub(p.gaAt) > 25*time.Second { // laisser le temps de remonter
			e.goAround(p, "")
		}
		return
	}
	if e.Now().Sub(p.gaAt) < 25*time.Second {
		return
	}
	if _, a, gap := e.sequence(p, p.Rwy, d); a != nil && gap < 1.2*nm && a.GS < o.GS-15 && quiet && e.once(p, "slow", 40*time.Second) {
		if gap < 0.6*nm {
			e.goAround(p, "too close to preceding traffic, ")
			return
		}
		e.say(p, "", "", "reduce to minimum approach speed, preceding %s %d knots slower", spokenType(a.Type), round(o.GS-a.GS, 10))
		return
	}
	if p.Overhead && o.agl(e.F) > 1100 {
		return // passage à la verticale avant le break
	}
	if quiet && (p.Pending == "landing" || d < 2.2*nm && o.agl(e.F) < 2000) {
		e.landing(p, true)
	}
}

// whenVacated : on ne quitte la tour qu'une fois la piste dégagée.
func (e *Engine) whenVacated(p *Pilot) string {
	s := e.handoff(p, svcGround, "report runway vacated")
	if strings.HasPrefix(s, "contact ") {
		return "when vacated " + s
	}
	return s
}

// vacate choisit la sortie de piste après un atterrissage.
func (e *Engine) vacate(rwy string) string {
	far, near := e.F.Other(rwy), rwy
	d, c := e.F.Rel(rwy, e.F.HoldPos(far))
	n := e.F.holdName[e.F.idx(far)]
	if n == "" {
		return "vacate when able"
	}
	if -d < 1000 { // les deux bretelles sont derrière
		return "backtrack approved, vacate via " + n
	}
	side := "right"
	if c < 0 {
		side = "left"
	}
	if d2, _ := e.F.Rel(rwy, e.F.HoldPos(near)); -d2 > 1000 && e.F.holdName[e.F.idx(near)] != "" && e.F.holdName[e.F.idx(near)] != n {
		return fmt.Sprintf("vacate %s via %s or %s", side, e.F.holdName[e.F.idx(near)], n)
	}
	return "vacate " + side + " via " + n
}

// SetField change de terrain : la situation aérienne est convertie, les
// contacts radio repartent de zéro.
func (e *Engine) SetField(f *Airfield) {
	old := e.F
	if f == nil || f == old {
		return
	}
	conv := func(t *Track) {
		if t == nil {
			return
		}
		t.Pos = f.Local(old.Geo(t.Pos))
		for i := range t.hist {
			t.hist[i].p = f.Local(old.Geo(t.hist[i].p))
		}
	}
	conv(e.Tr.Own)
	for _, l := range []map[string]*Track{e.Tr.Others, e.Tr.Ships} {
		for _, t := range l {
			conv(t)
		}
	}
	if e.WindOK { // le vent suit la déclinaison du nouveau terrain
		e.WindDir = norm360(e.WindDir + old.GridVar - f.GridVar)
	}
	e.F, e.Tr.F, e.Force = f, f, ""
	for id, p := range e.Pilots {
		delete(e.Pilots, id)
		n := e.Pilot(id, p.Callsign)
		n.Flight, n.Names, n.Crew, n.Svc, n.IFR = p.Flight, p.Names, p.Crew, p.Svc, p.IFR
		n.Reg, n.Rule, n.Code, n.XP, n.told = p.Reg, p.Rule, p.Code, p.XP, p.told
		n.CodeBy, n.M1, n.M4, n.NoMode = p.CodeBy, p.M1, p.M4, p.NoMode
		n.Zone, n.CodeV, n.newZone = p.Zone, p.CodeV, p.newZone
		if routeSvc(p.Svc) { // en route, changer de terrain de référence ne coupe rien
			n.Phase, n.greeted, n.contacted, n.sent, n.want, n.last, n.lastKind, n.lastAt, n.confirm = p.Phase, p.greeted, p.contacted, p.sent, p.want, p.last, p.lastKind, p.lastAt, p.confirm
		}
	}
}

// Follow choisit le terrain le plus proche tant qu'aucun contact n'est en cours.
func (e *Engine) Follow() bool {
	o := e.Tr.Own
	if o == nil {
		return false
	}
	lat, lon := e.F.Geo(o.Pos)
	f, d := nearestMap(lat, lon, e.Theatre.Map, e.F.Map)
	if e.Theatre.Map != "" && e.F.Map != e.Theatre.Map && f.Map == e.Theatre.Map && (e.Theatre.Sure || !e.busy()) {
		e.SetField(f) // mauvaise carte : toutes les fréquences seraient fausses
		return true
	}
	if e.busy() || f == e.F.main() || d > 80*nm || o.Pos.Sub(e.F.Center()).Len()-d < 2*nm {
		return false
	}
	e.SetField(f)
	return true
}

// entry choisit le point d'entrée dans la zone, ou nil si le pilote peut
// rejoindre directement.
func (e *Engine) entry(rwy, asked string, o *Track) *Point {
	c := e.F.Center()
	d := o.Pos.Sub(c).Len()
	if pt := e.F.Point(asked); pt != nil && e.F.Allowed(*pt, rwy) {
		if o.Pos.Sub(pt.Pos).Len() < 2.5*nm || d < pt.Pos.Sub(c).Len() {
			return nil
		}
		return pt
	}
	if d < 4*nm {
		return nil
	}
	var best *Point
	bd := math.Inf(1)
	for i := range e.F.Points {
		pt := &e.F.Points[i]
		if !e.F.Allowed(*pt, rwy) {
			continue
		}
		if x := o.Pos.Sub(pt.Pos).Len() + pt.Pos.Sub(c).Len(); x < bd {
			best, bd = pt, x
		}
	}
	if best == nil || bd > 1.35*d+nm || o.Pos.Sub(best.Pos).Len() < 2*nm || d < best.Pos.Sub(c).Len() {
		return nil
	}
	return best
}

func (e *Engine) toPoint(o *Track, pt *Point) string {
	v := pt.Pos.Sub(o.Pos)
	return fmt.Sprintf("point %s heading %s, %s", pt.Name, e.mag(v.Hdg()), miles(v.Len()))
}

// Words donne les mots à favoriser dans la reconnaissance vocale.
func (e *Engine) Words() []string {
	var l []string
	seen := map[string]bool{}
	add := func(score float64, ws ...string) {
		for _, w := range ws {
			if k := strings.ToLower(w); w != "" && !seen[k] {
				seen[k] = true
				l = append(l, fmt.Sprintf("%s :%.1f", w, score))
			}
		}
	}
	for _, p := range e.Pilots {
		for _, n := range slices.Concat(p.Names, p.Crew) {
			add(hotName, spoken(n))
		}
		add(hotName, spoken(p.Callsign))
		if w := strings.Fields(spoken(p.Callsign)); len(w) > 0 {
			add(hotName, w[0])
		}
	}
	add(hotName, e.F.Name+" Tower", e.F.Name+" Ground", e.F.Name+" Approach", e.F.Name, zoneOf[e.F].Civ, zoneOf[e.F].Mil, e.sideName(svcAwacs), "bogey dope", "picture", "declare", "Marshal", "Hornet ball")
	for _, f := range fields {
		if f.Map == e.F.Map && f != e.F.main() && f.Local(e.F.Lat, e.F.Lon).Len() < 150*nm && len(l) < 40 {
			add(hotName, f.Name)
		}
	}
	for _, p := range e.F.Points {
		add(hotName, "point "+p.Name)
		if !directions[p.Key] {
			add(hotName, p.Name)
		}
	}
	for _, r := range []string{e.F.RwyA, e.F.RwyB} {
		add(hotPhrase, "runway "+strings.TrimSpace(spoken(r)))
	}
	add(hotPhrase, "gear down", "initial", "on final", "downwind", "overhead break", "touch and go", "going around", "ready for departure", "ready for line-up", "request taxi", "request landing", "runway vacated", "holding short", "in sight", "nautical miles")
	return l
}

var hotName, hotPhrase = 1.0, 0.7

// whenReady précise le moment de l'appel, si une autre position prend la suite.
func (e *Engine) whenReady(p *Pilot) string {
	if p.Svc == svcGround {
		return " when ready"
	}
	return ""
}

// accepted réunit les indicatifs que le pilote peut employer.
func (p *Pilot) accepted() string {
	return strings.Join(slices.Concat([]string{p.Callsign}, p.Names, p.Crew), "|")
}

// question choisit, quand la phrase reste obscure, la question la plus courte
// qui débloque la situation, au lieu de faire tout répéter. guess est la
// demande retenue si le pilote répond « affirm ».
func (e *Engine) question(p *Pilot, q Parsed) (ask, guess string) {
	heard := q.Request || q.Callsign != "" || q.Station != nil || q.Svc != ""
	if !heard && p.misses < 2 {
		return "", "" // rien de reconnaissable : simple répétition
	}
	o := e.track(p)
	switch {
	case o == nil:
	case p.Phase == phRollout && !o.onRunway(e.F):
		return "confirm runway vacated", "vacated"
	case p.Phase == phHold:
		return strings.Replace(e.readyCall(p), "report", "confirm", 1), "ready"
	case p.Phase == phNew && o.Ground, p.Phase == phStart:
		return "say your request, start-up or taxi", ""
	case p.Phase == phTaxi:
		return e.readyCall(p), ""
	case p.Phase == phInbound, p.Phase == phPattern:
		return "say your position", ""
	case !o.Ground && p.Phase == phNew:
		return "say your position and intentions", ""
	case !o.Ground && p.Phase == phDep:
		return "say your intentions", ""
	}
	return "", ""
}
