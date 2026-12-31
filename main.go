package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	version = "0.47.1"
	uiAddr  = "127.0.0.1:47810"
)

//go:embed assets/ui.html
var uiHTML []byte

//go:embed assets/radios.html
var radiosHTML []byte

//go:embed assets/guide.html
var guideHTML []byte

//go:embed assets/codes.html
var authHTML []byte

//go:embed assets/calibrage.html
var calibHTML []byte

//go:embed assets/logo.svg
var logoSVG []byte

//go:embed assets/replay.html
var replayHTML []byte

//go:embed assets/debrief.html
var debriefHTML []byte

//go:embed assets/licences.txt
var licences []byte

// Config est enregistrée dans le dossier de données d'Ogma.
type Config struct {
	Callsign  string   `json:"callsign"`
	Pilot     string   `json:"pilot"`
	Source    string   `json:"source"` // "dcs" ou "sim"
	PTT       PTT      `json:"ptt"`
	JoyPTT    PTT      `json:"joyPtt"`
	Mic       string   `json:"mic"`
	Out       string   `json:"out"`
	Volume    float64  `json:"volume"`
	Radio     bool     `json:"radio"`
	Model     string   `json:"model"` // "precis" ou "leger"
	Threads   int      `json:"threads"`
	Speed     float64  `json:"speed"`
	Runway    string   `json:"runway"`
	InHg      bool     `json:"inhg,omitempty"` // avant la 0.33.0
	Press     string   `json:"press"`          // unité de pression : "" les deux, "hpa" ou "inhg"
	TacviewOn bool     `json:"tacviewOn"`
	Tacview   string   `json:"tacview"`
	TacviewPw string   `json:"tacviewPw"`
	Field     string   `json:"field"`     // "Carte|Terrain", ou "" : le plus proche
	Look      string   `json:"look"`      // fréquences consultées : "", "@depart", "@proche" ou « Carte|Terrain »
	Boards    []string `json:"boards"`    // planches choisies, « Carte|Terrain »
	RealFreq  bool     `json:"realFreq"`  // chaque position n'entend que sa fréquence
	SrsKeys   bool     `json:"srsKeys"`   // reprendre les touches radio de SRS
	KeepVoice bool     `json:"keepVoice"` // garder les derniers messages dits au micro
	Lang      string   `json:"lang"`      // langue des positions civiles : "en" ou "fr"
	UI        string   `json:"ui"`        // langue de la fenêtre, vide : celle de Windows
	Moods     bool     `json:"moods"`     // contrôleurs au caractère varié
	Subs      string   `json:"subs"`      // sous-titres dans DCS : "haut", "centre" ou "bas"
	Copilot   string   `json:"copilot"`   // "", "collationne" ou "tout"
	Missions  bool     `json:"missions"`  // missions proposées à la radio
	AIOrders  bool     `json:"aiOrders"`  // commander les avions IA de la mission
	Presets   bool     `json:"presets"`   // canaux de l'avion chez les militaires
	Awacs     string   `json:"awacs"`     // indicatif de l'AWACS, vide : celui de la mission
	Trainer   bool     `json:"trainer"`   // entraîneur missile
	Tune      Tune     `json:"tune"`      // réglage sur ta voix
	Coach     bool     `json:"coach"`     // instructeur, bilan parlé après le vol
	Transit   bool     `json:"transit"`   // rappel du calage à la transition
	Slips     bool     `json:"slips"`     // erreurs du contrôleur, vite corrigées
	Panel     string   `json:"panel"`     // touche de la fenêtre dans DCS, vide : pas de fenêtre
	WithDCS   bool     `json:"withDcs"`   // démarrer Ogma avec DCS
	Slots     bool     `json:"slots"`     // créneaux entre joueurs
	Relief    bool     `json:"relief"`    // relève des contrôleurs
	Range     bool     `json:"range"`     // portée radio réaliste, relief compris
	Auth      Auth     `json:"auth"`      // authentification militaire
	SubsOff   bool     `json:"subsOff"`   // sous-titres coupés
	Phone     bool     `json:"phone"`     // accès depuis un téléphone du réseau
	PhoneKey  string   `json:"phoneKey"`
	SubsSize  string   `json:"subsSize"`  // "petit", "moyen" ou "grand"
	SubsMe    bool     `json:"subsMe"`    // montrer aussi ce qu'Ogma a compris
	Shared    bool     `json:"shared"`    // ATC pour tout le serveur SRS
	SrsManual bool     `json:"srsManual"` // adresse écrite à la main
	SrsAddr   string   `json:"srsAddr"`   // serveur SRS du mode Partagé
	Group     bool     `json:"group"`     // avec Shared : entre amis, sans voix sur SRS
	GroupCode string   `json:"groupCode"` // code commun aux amis
	GroupAddr string   `json:"groupAddr"` // autre serveur SRS de relais, facultatif
	Surprise  bool     `json:"surprise"`  // imprévus en vol, coupés par défaut
	Often     int      `json:"often"`     // minutes entre deux imprévus, en moyenne
	Chatter   bool     `json:"chatter"`   // entendre l'ATC parler aux autres avions
	PlanDest  string   `json:"planDest"`  // plan de vol : terrain de destination
	PlanLevel int      `json:"planLevel"` // niveau demandé, en pieds
	Areas     bool     `json:"areas"`     // tenir compte des zones de la mission
	Welcomed  bool     `json:"welcomed"`  // assistant de premier lancement vu
	Learn     bool     `json:"learn"`     // retenir les phrases mal comprises
	Common    bool     `json:"common"`    // liste commune, relue chaque jour
	Updates   bool     `json:"updates"`   // chercher une nouvelle version chaque jour
	School    bool     `json:"school"`    // souffler la prochaine phrase
}

type entry struct {
	N    int    `json:"n"`
	Who  string `json:"who"` // "atc", "moi", "info"
	Text string `json:"text"`
	Time string `json:"time"`
	Note string `json:"note,omitempty"`
	Lost string `json:"lost,omitempty"` // message que personne n'a entendu

	Score int      `json:"score,omitempty"` // note de phraséologie sur 10
	Tips  []string `json:"tips,omitempty"`
}

type App struct {
	look    lookState
	panel   panelState // fenêtre dans DCS
	lb      *Logbook
	squad   *Squad
	camp    *Campaign
	cards   cardCast
	leg     leg
	miz     mizMade // dernière mission créée
	seen    string  // dernière version dont les nouveautés ont été vues
	awacs   string  // indicatif de l'AWACS dans la mission
	awacsAt time.Time
	srsKick chan struct{}
	srsJoin bool   // attend que SRS soit connecté
	srsAt   string // serveur où SRS est connecté
	presets presetBook
	dtcKey  string
	dtcCh   [][]float64
	crew    crewState
	ia      iaState
	threats map[string]*threat // missiles qui viennent vers toi
	phone   phoneServer
	book    *Book  // scores au champ de tir
	fire    firing // munitions en l'air
	mu      sync.Mutex
	dir     string
	cfg     Config
	e       *Engine
	sim     *Sim
	log     []entry
	n       int
	speech  chan speech

	mic              *Mic
	micErr           string
	voiceOK          string // "absente", "téléchargement", "chargement", "prête", ou erreur
	busy             bool
	dl               map[string]any
	rec              *Recognizer
	syn              *Synth
	recName          string
	recTune          Tune
	tuning, tuneText string            // réglage sur la voix : avancement, résultat
	online           *release          // version plus récente publiée
	upErr            string            // pourquoi la mise à jour a échoué
	areas            map[int]exportMsg // zones de la mission, par numéro
	areaEnd          bool              // liste complète reçue
	areaAt           time.Time
	areaSaid         string
	looked           bool    // recherche faite au moins une fois
	upPart           float64 // part téléchargée de la mise à jour, 0 au repos
	talking          bool
	calib            map[int]calibResult
	calibRec         int    // phrase du calibrage en cours de lecture, à partir de 1
	txRadio          int    // radio en émission, 0 : toutes, -1 : aucune
	rxSvc            string // position ATC en train de parler
	capture          string // "key", "joy" ou ""
	pttName, joyName string

	overlayAt, chatAt time.Time // dernier signe du script d'affichage, dernier message du chat
	overlayOK         bool
	sh                *Shared  // nil en mode Solo
	aboard            []string // autres joueurs du même avion, d'après DCS
	ownID             string   // identifiant de l'avion du joueur dans DCS
	run               *Run     // exercice noté
	fl                *Flight  // séance en cours, pour le débriefing
	coach             coachState
	control           controlState
	plans             planBook
	planSeen          map[string]string // plans annoncés par chaque Ogma
	ends              []time.Time       // fins des derniers messages de l'ATC
	wait              *waiting          // consigne à répéter
	tips              []string          // conseils sur le dernier message
	tipsAt            time.Time
	atisAsk           bool // ATIS demandé d'un clic
	atisSaid          string
	hint              Hint
	hintAt            time.Time
	chatID            string // joueur à qui répondre dans le chat

	lastOwn, lastDCS, lastWorld time.Time
	rights                      rights
	worldOK, ownDenied          bool
	paused                      bool // DCS tourne mais n'envoie plus rien
	called                      bool // terrain choisi à la radio, prioritaire sur le réglage
	shown                       *Airfield
	recd                        recorder
	defects                     []defect
	player                      string // pseudo lu dans DCS ou Tacview
	radios                      []cockpitRadio
	radiosAt                    time.Time // dernière lecture des radios du cockpit
	plane                       string    // type d'avion annoncé par DCS
	radioLog                    string
	radioLogAt                  time.Time
	radioSrc                    string    // "DCS" ou "SRS"
	luaRadios                   time.Time // dernières radios reçues du cockpit
	raw                         [][]float64
	linkV, devices              int // version de la liaison, appareils radio muets
	srsPort                     int
	srs                         []srsProfile
	srsDir                      string
	missed                      time.Time
	heardNote                   string // pourquoi le dernier message n'a pas été reçu
	heardAt                     time.Time
	last                        attempt // ta dernière émission, pour le diagnostic
	soundErr                    string
	dcsLive, dcsRunning, hooked bool
	tacLive                     bool // position reçue du Tacview de ce PC
	lastTacSeen                 time.Time
	tacStatus                   string
	tacLogged                   string
	groundWind                  bool // vent au sol donné par la mission
	tacStop                     chan struct{}
	lastTac                     time.Time
	epoch                       int
}

type speech struct {
	p     *Pilot
	who   string // station qui parle, pour les sous-titres
	text  string
	epoch int
	by    string    // membre de l'équipe, hors ATC
	radio bool      // émis à la radio par le copilote
	from  *groupMsg // dit par l'Ogma d'un ami
	mine  bool
}

func defaults() Config {
	return Config{Callsign: "Colt 1-1", RealFreq: true, SrsKeys: true, Source: "sim", PTT: PTT{Key: 0x13}, Volume: 0.8, Radio: true, Chatter: true, Often: 20, Moods: true, Range: true, Coach: true, Slips: true, Transit: true, Relief: true, Slots: true, Panel: "Ctrl+Shift+o", Missions: true, Presets: true, Areas: true, Learn: true, Common: true, Updates: true, Model: "precis", Speed: 1.1, Subs: "haut", SrsAddr: "127.0.0.1:5002", SubsSize: "moyen", SubsMe: true, Threads: min(4, max(2, runtime.NumCPU()/3))}
}

func (a *App) load() {
	a.cfg = defaults()
	if b, err := os.ReadFile(filepath.Join(a.dir, "config.json")); err == nil {
		a.cfg.Welcomed = true // déjà utilisé avant l'assistant
		json.Unmarshal(b, &a.cfg)
	}
	a.apply()
}

// apply transmet les réglages au moteur (verrou tenu).
func (a *App) apply() {
	a.cfg.Callsign = strings.Join(strings.Fields(strings.ReplaceAll(a.cfg.Callsign, "|", " ")), " ")
	if a.cfg.Callsign == "" {
		a.cfg.Callsign = "Colt 1-1"
	}
	if packs[a.cfg.Model].URL == "" || a.cfg.Model != "leger" {
		a.cfg.Model = "precis"
	}
	if a.cfg.Lang != "fr" {
		a.cfg.Lang = "en"
	}
	if a.cfg.Subs == "non" { // versions précédentes
		a.cfg.Subs, a.cfg.SubsOff = "haut", true
	}
	if a.cfg.Subs != "bas" && a.cfg.Subs != "centre" {
		a.cfg.Subs = "haut"
	}
	if subSizes[a.cfg.SubsSize] == 0 {
		a.cfg.SubsSize = "moyen"
	}
	if a.cfg.SrsAddr = strings.TrimSpace(a.cfg.SrsAddr); a.cfg.SrsAddr == "" {
		a.cfg.SrsAddr = "127.0.0.1:5002"
	}
	a.cfg.GroupCode, a.cfg.GroupAddr = groupCode(a.cfg.GroupCode), strings.TrimSpace(a.cfg.GroupAddr)
	a.cfg.Volume, a.cfg.Speed = clamp(a.cfg.Volume, 0, 1.5), clamp(a.cfg.Speed, 0.7, 1.6)
	a.cfg.Threads = int(clamp(float64(a.cfg.Threads), 1, 16))
	if m, n, ok := strings.Cut(a.cfg.Field, "|"); ok && fieldNamed(m, n) != nil {
		if f := fieldNamed(m, n); f != a.e.F.main() && !a.called {
			a.e.SetField(f)
		}
	} else {
		a.cfg.Field = ""
	}
	if s := a.e.F.stripOf(a.cfg.Runway); s == nil {
		a.cfg.Runway = ""
	} else if s != a.e.F {
		a.e.setStrip(s)
	}
	a.setAreas()
	a.e.Moods, a.e.Missions = a.cfg.Moods, a.cfg.Missions
	a.e.Slips, a.e.Relief = a.cfg.Slips, a.cfg.Relief
	a.e.Surprise, a.e.Often = a.cfg.Surprise, surpriseEvery(a.cfg.Often)
	a.cfg.Awacs = awacsWord(a.cfg.Awacs)
	a.setAwacs()
	a.setBook()
	a.e.Range = a.cfg.Range && (!a.cfg.Shared || a.cfg.Group) // en Partagé, SRS règle la portée
	if a.e.Auth = a.cfg.Auth; a.e.Auth.On {
		if n, err := a.e.Auth.normal(); err == nil {
			a.e.Auth = n
		} else {
			a.e.Auth.On = false
		}
	}
	if m, n, ok := strings.Cut(a.cfg.Look, "|"); a.cfg.Look != lookDep && a.cfg.Look != lookNear && (!ok || fieldNamed(m, n) == nil) {
		a.cfg.Look = ""
	}
	if !slices.Contains(panelKeys, a.cfg.Panel) {
		a.cfg.Panel = panelKeys[0]
	}
	if a.cfg.Copilot != copRead && a.cfg.Copilot != copAll {
		a.cfg.Copilot = ""
	}
	a.e.French = a.frenchOn()
	usPoint.Store(a.e.us())
	a.cfg.PlanLevel = int(clamp(float64(a.cfg.PlanLevel), 0, 60000))
	a.e.Plan = FlightPlan{Level: a.cfg.PlanLevel}
	if m, n, ok := strings.Cut(a.cfg.PlanDest, "|"); ok {
		a.e.Plan.Dest = fieldNamed(m, n)
	}
	if f := a.plans.Mine; f != nil {
		a.e.Plan = a.enginePlan(f)
	}
	if a.cfg.InHg {
		a.cfg.Press, a.cfg.InHg = "inhg", false
	}
	a.e.InHg, a.e.HPa = a.cfg.Press == "inhg", a.cfg.Press == "hpa"
	a.e.Force, a.e.Tr.OwnPilot = a.cfg.Runway, a.cfg.Pilot
	p := a.e.Pilot("own", a.cfg.Callsign)
	p.Names = []string{a.cfg.Callsign}
	name := a.cfg.Pilot
	if name == "" {
		name = a.player
	}
	if n := radioName(name); len(n) > 2 {
		p.Names = append(p.Names, n)
	}
	if a.cfg.PTT.Joy > 0 { // réglage des versions précédentes
		a.cfg.JoyPTT, a.cfg.PTT = a.cfg.PTT, PTT{}
	}
	a.pttName, a.joyName = keyName(a.cfg.PTT), keyName(a.cfg.JoyPTT)
}

func (a *App) save() {
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	if err := replaceFile(filepath.Join(a.dir, "config.json"), b); err != nil {
		log.Print("config : ", err)
	}
}

func (a *App) add(who, text, note string) {
	if who == "atc" || who == "moi" {
		a.note(who, text, nil)
	}
	if who == "atc" {
		a.recReply(text)
	}
	a.logLine(who, text, note)
}

func (a *App) logLine(who, text, note string) {
	a.n++
	a.log = append(a.log, entry{N: a.n, Who: who, Text: text, Time: time.Now().Format("15:04:05"), Note: note})
	if len(a.log) > 300 {
		a.log = a.log[len(a.log)-300:]
	}
	log.Printf("%s : %s %s", who, text, note)
}

// reset recommence une séance (changement de source ou bouton).
func (a *App) reset() {
	old := a.e
	a.epoch++
	a.called = false
	a.saveFlight()
	a.fl, a.wait, a.ends, a.coach = nil, nil, nil, coachState{}
	a.control.asks = nil
	if f := a.plans.Mine; f != nil { // le même plan ressert
		f.Told, f.Active, f.Closed = false, "", ""
	}
	a.e = newEngine(old.F)
	a.e.Tr.Own = nil
	a.e.Out, a.e.Miss, a.e.Teach, a.e.Grade, a.e.Light, a.e.Book = old.Out, old.Miss, old.Teach, old.Grade, old.Light, old.Book
	a.fire = firing{}
	a.lastWorld, a.worldOK = time.Time{}, false
	a.apply()
}

func newApp(dir string) *App {
	loadLocal(filepath.Join(dir, "procedures.txt"))
	a := &App{dir: dir, e: newEngine(batumi), sim: newSim(batumi), srsPort: 7082, srsKick: make(chan struct{}, 1), txRadio: -1, speech: make(chan speech, 20), voiceOK: "absente", tacStatus: "désactivé"}
	a.book = loadBook(dir)
	a.lb = loadLogbook(dir)
	a.squad = loadSquad(dir)
	a.camp = loadCampaign(dir)
	a.panel = loadPanel(dir)
	a.e.Book = a.book
	a.e.Light = func(color, mean string) {
		text := "Signal de la tour : " + color + ", " + mean + "."
		a.add("info", text, "")
		a.subtitle(a.subTr("Tour"), a.subTr("Signal")+" "+a.subTr(color)+" : "+a.subTr(mean), 'a', 12*time.Second)
	}
	a.e.Out = func(p *Pilot, text string) {
		if a.standby() {
			return // un autre Ogma contrôle
		}
		if a.propose(nil, a.e, p, text) {
			return // une personne tient cette position
		}
		a.emit(p, text)
	}
	a.e.Lost = func(p *Pilot) {
		if now := time.Now(); now.Sub(a.missed) > 20*time.Second {
			a.missed = now
			a.add("info", a.e.station(p, p.Svc)+" t'a répondu, mais tu es "+tooFar+".", "")
		}
	}
	a.e.Grade = func(p *Pilot, g Grade) {
		if a.crew.quiet {
			return // phrase du copilote
		}
		a.graded(g)
		if r := a.run; r != nil && !r.over {
			r.n, r.sum = r.n+1, r.sum+g.Score
		}
	}
	a.e.Miss = func(p *Pilot, heard, norm string) {
		if !a.crew.quiet {
			a.last.missed = true
		}
		f, err := os.OpenFile(filepath.Join(a.dir, "phrases-incomprises.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return
		}
		defer f.Close()
		b, _ := json.Marshal(map[string]string{"date": time.Now().Format(time.RFC3339), "phase": p.Phase, "entendu": heard, "normalise": norm})
		f.Write(append(b, '\n'))
	}
	a.e.Teach = a.taughtBy
	a.startLessons()
	a.defects = readDefects(a.defectFile())
	a.loadPlans()
	a.loadSeen()
	a.load()
	a.loadCalib()
	a.sim = newSim(a.e.F)
	a.shown = a.e.F
	return a
}

// emit fait entendre un message de l'ATC au joueur de ce PC (verrou tenu).
func (a *App) emit(p *Pilot, text string) {
	a.last.answer = time.Now()
	if a.sh != nil && a.sh.grp != nil { // les amis sur la même fréquence l'entendent aussi
		a.sh.groupSay(a.sh.hostSeat(), p, text)
	}
	if !a.alone() { // l'hôte entend l'ATC par SRS, comme les autres
		svc := p.Svc
		if svc == "" {
			svc = svcTower
		}
		a.add("atc", text, "")
		a.subtitle(a.e.shown(p, svc), text, 'a', readTime(text))
		a.sh.say(a.sh.hostSeat(), p, text)
		return
	}
	if !a.reaches(p) {
		if now := time.Now(); now.Sub(a.missed) > 20*time.Second {
			a.missed = now
			a.add("info", fmt.Sprintf("%s%s émet sur %s, tu n'es pas sur cette fréquence.", a.e.station(p, p.Svc), "", svcFreq(a.e, p)), "")
		}
		return
	}
	a.add("atc", text, "")
	if a.chatID != "" && time.Since(a.chatAt) < 30*time.Second {
		chatBack(a.chatID, text)
	}
	svc := p.Svc
	if svc == "" {
		svc = svcTower
	}
	who := a.e.shown(p, svc)
	if a.syn == nil { // sans les voix, le sous-titre suffit
		a.subtitle(who, text, 'a', readTime(text))
		p.lastAt = a.e.Now()
		a.spoke(p)
	}
	select {
	case a.speech <- speech{p: p, who: who, text: text, epoch: a.epoch}:
	default:
	}
}

func (a *App) hear(text, note string) {
	a.mu.Lock()
	l, on := a.tuned()
	a.mu.Unlock()
	a.hearOn(text, note, l, on)
}

// hearOn traite un message émis sur ces fréquences ; on est faux quand elles ne
// comptent pas.
func (a *App) hearOn(text, note string, tuned []float64, on bool) {
	a.hearVoice(text, note, tuned, on, nil)
}

// hearVoice fait de même avec les mesures de la voix, si le message est parlé.
func (a *App) hearVoice(text, note string, tuned []float64, on bool, m *voiceMeta) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.add("moi", text, note)
	if m == nil {
		a.last = attempt{press: time.Now()} // message écrit
	}
	a.last.heard = text
	defer func() {
		if x := a.log[len(a.log)-1]; x.Who == "moi" && x.Lost != "" {
			a.last.why = x.Lost
		}
	}()
	if m != nil {
		a.voiced(*m)
	}
	if a.standby() && a.sh.grp == nil {
		a.log[len(a.log)-1].Lost = "un autre Ogma contrôle, parle-lui sur SRS"
		return
	}
	a.subtitle("", "« "+text+" »", 'w', 5*time.Second)
	if a.defectAsk(text) || a.crewHear(text) {
		return
	}
	a.transmit(text, tuned, on)
}

// transmit donne un message à la position qui écoute (verrou tenu).
func (a *App) transmit(text string, tuned []float64, on bool) {
	if a.follower() {
		if why := a.sh.toLead(text, tuned, on); why != "" {
			a.log[len(a.log)-1].Lost = why
			a.subtitle("", "Non reçu : "+why, 'r', 6*time.Second)
		}
		return
	}
	a.recSaid(text, tuned, on)
	before := a.e.F
	defer func() {
		if a.e.F != before {
			a.called = true
		}
	}()
	if on {
		a.remap(tuned)
	}
	p := a.own()
	a.heardNote = ""
	text = a.e.english(text)
	if !on {
		a.e.onAir = false
		if svc := a.e.addressed(text); svc != "" {
			if why := a.e.HearSide(svc, text); why != "" {
				a.log[len(a.log)-1].Lost = why
				a.subtitle("", "Non reçu : "+why, 'r', 6*time.Second)
			}
			return
		}
		p.Svc = ""
		a.e.Hear(p, text)
		return
	}
	why := "radio du cockpit éteinte"
	if len(tuned) > 0 {
		why = a.e.Receive(p, text, tuned)
	}
	if len(tuned) > 0 && why != "" && a.onAtis(tuned) {
		why = "l'ATIS est un enregistrement, il n'écoute pas"
	}
	if why != "" { // silence radio, comme en vrai : seule la fenêtre le dit
		a.log[len(a.log)-1].Lost = why
		a.heardNote, a.heardAt = why, time.Now()
		a.subtitle("", "Non reçu : "+why, 'r', 6*time.Second)
		log.Print("non reçu : ", why)
	}
}

// own renvoie le pilote sans changer l'indicatif qu'il emploie.
func (a *App) own() *Pilot {
	if p := a.e.Pilots["own"]; p != nil {
		return p
	}
	return a.e.Pilot("own", a.cfg.Callsign)
}

// cockpit dit si les radios de l'avion sont lisibles en ce moment.
func (a *App) cockpit() bool {
	return a.cfg.Source == "dcs" && len(a.radios) > 0 && time.Since(a.radiosAt) < 5*time.Second
}

// tuned donne les fréquences sur lesquelles tu émets. on est faux quand le
// contrôle des fréquences est inactif ou impossible (verrou tenu).
func (a *App) tuned() (l []float64, on bool) {
	if !a.cfg.RealFreq {
		return nil, false
	}
	if a.cockpit() {
		for _, r := range a.radios {
			if r.On && r.MHz > 1 {
				l = append(l, r.MHz)
			}
		}
		return l, true
	}
	return nil, false // radios inconnues : toutes les positions entendent
}

// keyRadio donne les fréquences d'une touche. radio est le rang de la radio,
// ou 0 pour les touches d'Ogma, qui émettent sur toutes. why explique pourquoi
// personne ne peut entendre (verrou tenu).
func (a *App) keyRadio(radio int) (l []float64, on bool, why string) {
	if l, on = a.tuned(); !on {
		return
	}
	if radio > 0 && a.cockpit() {
		if radio > len(a.radios) {
			return nil, true, fmt.Sprintf("pas de radio %d dans cet avion", radio)
		}
		r := a.radios[radio-1]
		switch {
		case r.None:
			return nil, true, r.Name + " ne joint pas l'ATC"
		case !r.On || r.MHz <= 1:
			return nil, true, r.Name + " est éteinte"
		}
		l = []float64{r.MHz}
	}
	if len(l) == 0 {
		return nil, true, "radio du cockpit éteinte"
	}
	a.remap(l)
	if len(a.e.listeners(l)) == 0 {
		why = a.e.deaf(l)
		if c := &a.e.push; c.ch > 0 && a.e.Now().Sub(c.at) < 3*time.Minute {
			why += fmt.Sprintf(" : le canal %d devait donner %s. Reviens sur la fréquence d'avant et dis « wrong preset, say frequency »", c.ch, freqWords(c.mhz))
		} else {
			why += a.deafHelp(l)
		}
	}
	return
}

// logRadios note les radios dans le journal quand elles changent.
func (a *App) logRadios() {
	src, why := a.radioState()
	s := fmt.Sprintf("%s ; liaison %d ; %s%s", a.plane, a.linkV, src, why)
	if src != "" {
		for _, r := range a.radios {
			s += fmt.Sprintf(" ; %s %.3f lue %t marche %t", r.Name, r.MHz, !r.None, r.On)
		}
		s += fmt.Sprintf(" ; reçu %v", a.raw)
	}
	if s != a.radioLog && time.Since(a.radioLogAt) > 5*time.Second {
		a.radioLog, a.radioLogAt = s, time.Now()
		log.Print("radios : ", s)
	}
}

// srsProfile donne le profil SRS valable pour l'avion (verrou tenu).
func (a *App) srsProfile() *srsProfile {
	if !a.cfg.SrsKeys {
		return nil
	}
	plane := a.plane
	if a.cfg.Source != "dcs" {
		plane = ""
	}
	return profileFor(a.srs, plane)
}

// watchSRS relit les réglages de SRS quand ils changent.
func (a *App) watchSRS() {
	var seen time.Time
	was := ""
	for ; ; time.Sleep(3 * time.Second) {
		for _, d := range srsDirs() {
			t := srsStamp(d)
			if t.IsZero() {
				continue
			}
			if d != was || !t.Equal(seen) {
				if l := loadSRS(d); l != nil {
					was, seen = d, t
					a.mu.Lock()
					a.srs, a.srsDir, a.srsPort = l, d, srsPortIn(d)
					a.mu.Unlock()
					for _, p := range l {
						for _, b := range p.Binds {
							log.Printf("SRS, profil %s, radio %d : %s", p.Name, b.Radio, b.label())
						}
					}
				}
			}
			break
		}
	}
}

// reaches dit si un message d'une position arrive dans ton casque.
func (a *App) reaches(p *Pilot) bool {
	tuned, on := a.tuned()
	if !on || p.Svc == "" {
		return true
	}
	for _, h := range a.e.listeners(tuned) {
		if h.F == a.e.F && h.Svc == p.Svc && (h.Zone == nil || h.Zone == a.e.zone(p)) {
			return true
		}
	}
	return false
}

// ---- Boucles ----------------------------------------------------------------

// put range la position d'un avion ou d'un navire (verrou tenu).
func (a *App) put(o Obs, now time.Time, ship bool) {
	if ship {
		a.e.Tr.PutShip(o, now)
	} else {
		a.e.Tr.Put(o, now)
	}
	if a.sh != nil {
		a.sh.put(o, now, ship)
	}
}

func (a *App) onExport(m exportMsg) {
	if a.onOverlay(m) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	a.lastDCS = now
	if !a.dcsLive {
		// Première donnée depuis le lancement ou une coupure : DCS prend la main
		// sur le simulateur. Un retour manuel au simulateur reste possible ensuite.
		a.dcsLive = true
		if a.paused {
			a.paused = false // simple reprise : la séance continue
		} else {
			if a.cfg.Source != "dcs" {
				a.cfg.Source = "dcs"
				a.reset()
				a.save()
			}
			a.add("info", "DCS connecté.", "")
		}
	}
	if a.cfg.Source != "dcs" {
		return
	}
	switch m.K {
	case "s":
		a.ownDenied = true
	case "o":
		a.ownDenied, a.lastOwn = false, now
		if a.cfg.Pilot == "" && m.Pilot != "" {
			a.e.Tr.OwnPilot = m.Pilot
		}
		a.setPlayer(m.Pilot)
		if m.Type != a.plane {
			a.radios = nil
		}
		a.plane, a.linkV, a.devices, a.raw = m.Type, m.V, m.RN, nil
		if m.R != nil && len(*m.R) > 0 {
			a.raw = *m.R
			a.radios, a.radiosAt, a.luaRadios, a.radioSrc = cockpitRadios(m.Type, a.raw), now, now, "DCS"
		}
		a.logRadios()
		me := Obs{ID: m.ID, Side: m.Side, Type: m.Type, Pilot: m.Pilot, Lat: m.Lat, Lon: m.Lon, AltM: m.Alt, AGLm: max(m.AGL, 0)}
		a.e.Tr.SetOwn(me, now)
		a.ownID = m.ID
		if a.sh != nil {
			me.ID = "x" + m.ID
			a.sh.put(me, now, false)
		}
		// Le vent exporté est celui à l'avion : on ne le retient qu'à basse altitude.
		a.staleWeather(now)
		a.stalePresets(now)
		a.staleAwacs(now)
		a.staleAreas(now)
		if m.WN != nil && m.WE != nil && !a.groundWind && (m.AGL < 150 || !a.e.WindOK) {
			a.setWind(*m.WN, *m.WE)
		}
		if q := m.MmHg * 1.33322; q > 900 && q < 1085 {
			a.e.QNH = q
		}
		if m.Bank != nil {
			a.e.SetBank(*m.Bank)
		}
		if m.Gear != nil {
			a.e.SetGear(*m.Gear)
		}
		if m.TOD > 0 {
			a.e.TOD, a.e.TODAt = m.TOD, now
		}
	case "b":
		a.shots(m, now)
		a.missiles(m, now)
	case "g":
		l, _ := m.objects()
		a.fire.targets = l
	case "w":
		a.lastWorld, a.worldOK = now, m.OK != nil && *m.OK
		l, ships := m.objects()
		for _, o := range ships {
			a.put(o, now, true)
		}
		if now.Sub(a.lastTac) < 5*time.Second {
			return // Tacview prioritaire : évite les doublons
		}
		for _, o := range l {
			a.put(o, now, false)
		}
	}
}

func (a *App) startTacview() {
	if a.tacStop != nil {
		close(a.tacStop)
		a.tacStop = nil
	}
	a.tacStatus = "désactivé"
	addr, pw, auto := a.cfg.Tacview, a.cfg.TacviewPw, false
	if !a.cfg.TacviewOn || addr == "" {
		addr, pw, auto = localTacview, "", true
	}
	stop := make(chan struct{})
	a.tacStop = stop
	go runTacview(addr, pw, stop, func(l, ships []Obs, author string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.tacStop != stop || auto && !a.localTac(l, author) || a.cfg.Source != "dcs" {
			return
		}
		now := time.Now()
		if !auto || len(l) > 1 {
			a.lastTac = now
		}
		if now.Sub(a.lastWorld) > 5*time.Second {
			for _, o := range ships {
				a.put(o, now, true)
			}
		}
		for _, o := range l {
			if now.Sub(a.lastOwn) > 5*time.Second && o.Pilot != "" && strings.EqualFold(o.Pilot, a.e.Tr.OwnPilot) {
				a.e.Tr.SetOwn(o, now)
				if a.sh != nil {
					a.sh.put(o, now, false)
				}
				continue
			}
			a.put(o, now, false)
		}
	}, func(s string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.tacStop == stop && a.tacStatus != s {
			a.tacStatus = s
			if s != "connexion…" && s != a.tacLogged { // un échec répété toutes les 3 s ne s'écrit qu'une fois
				a.tacLogged = s
				log.Print("Tacview : ", s)
			}
		}
	})
}

// localTac dit si le flux du Tacview local est utile (verrou tenu) : la liaison
// Ogma est muette et ton avion est dans le flux. Il prend alors la main sur le
// simulateur, une fois par connexion.
func (a *App) localTac(l []Obs, author string) bool {
	if a.dcsLive {
		return false
	}
	name := a.cfg.Pilot
	if name == "" {
		name = author
	}
	if name == "" || !slices.ContainsFunc(l, func(o Obs) bool { return strings.EqualFold(o.Pilot, name) }) {
		return false
	}
	if !a.tacLive {
		a.tacLive = true
		if a.cfg.Source != "dcs" {
			a.cfg.Source = "dcs"
			a.reset()
			a.save()
		}
		a.add("info", "DCS connecté par Tacview.", "")
	}
	a.lastTacSeen = time.Now()
	a.e.Tr.OwnPilot = name
	a.setPlayer(name)
	return true
}

// setPlayer retient le pseudo du joueur, accepté comme indicatif.
func (a *App) setPlayer(name string) {
	if name == "" || name == a.player {
		return
	}
	a.player = name
	used := a.own().Callsign
	a.apply()
	a.own().Callsign = used
	if a.rec != nil {
		a.rec.Expect(a.e.Words())
	}
}

// teach met à jour la phrase soufflée, dans la fenêtre et dans le jeu.
func (a *App) teach(now time.Time) {
	h := Hint{}
	if a.cfg.School {
		h = a.e.Hint(a.own())
	}
	if h.Why != a.hint.Why {
		a.hintAt = now
	}
	a.hint = h
	// Dans le jeu : une fois par étape, après le message de l'ATC.
	if h.Say != "" && !a.hintAt.IsZero() && now.Sub(a.hintAt) > time.Second && a.rxSvc == "" && len(a.speech) == 0 && !a.talking {
		a.hintAt = time.Time{}
		a.subtitle("", a.subTr("À dire : "+h.Say), 'g', 9*time.Second)
	}
}

// readTime est le temps qu'il faut pour lire un message.
func readTime(s string) time.Duration {
	return 3*time.Second + time.Duration(len(s))*70*time.Millisecond
}

func (a *App) ticks() {
	last, sec := time.Now(), time.Time{}
	for now := range time.Tick(250 * time.Millisecond) {
		a.mu.Lock()
		dt := min(now.Sub(last).Seconds(), 1)
		last = now
		if a.cfg.Source == "sim" {
			if a.sim.F != a.e.F {
				a.sim.Move(a.e.F)
			}
			a.sim.Step(dt, a.e.Pilots["own"])
			a.sim.Feed(a.e, now)
		} else {
			a.e.Tr.SeesOthers = a.worldOK && now.Sub(a.lastWorld) < 5*time.Second || now.Sub(a.lastTac) < 5*time.Second || a.sh != nil && a.sh.shared > 0
		}
		if now.Sub(sec) >= time.Second {
			sec = now
			a.scoreTick(now)
			a.recTick(now)
			a.iaTick(now)
			if !a.paused && !a.standby() {
				a.e.Tick()
			}
			if a.cfg.Source == "dcs" && a.cfg.Field == "" && a.e.Follow() {
				a.cfg.Runway = ""
			}
			a.fieldChanged()
			a.teach(now)
			a.lookTick(now)
			a.panelTick(now)
			a.loadTick(now)
			a.controlTick(now)
			a.coachTick(a.e.Tr.Own, now)
			if en, fr := a.e.transition(a.own()); en != "" && a.remindsTransition() {
				a.bord(byCopilot, en, fr)
			}
			if !a.paused {
				a.copilotTick(now)
				a.marshalTick(now)
			}
			a.watchExercise(now)
			a.logTick(now)
			a.campTick(now)
			if a.sh != nil {
				a.sh.tick(now)
			}
			if now.Second()%10 == 0 {
				a.saveFlight()
			}
		}
		a.watchFlight()
		if a.dcsLive && now.Sub(a.lastDCS) > dcsTimeout {
			a.dcsLive = false
			if a.paused = a.dcsRunning && a.cfg.Source == "dcs"; !a.paused {
				a.add("info", "DCS déconnecté. Ogma se reconnectera tout seul.", "")
			}
		}
		if a.tacLive && now.Sub(a.lastTacSeen) > dcsTimeout {
			a.tacLive = false
			if !a.dcsLive {
				a.add("info", "DCS déconnecté. Ogma se reconnectera tout seul.", "")
			}
		}
		a.mu.Unlock()
	}
}

const dcsTimeout = 5 * time.Second

// watchDCS regarde si le jeu tourne et si la liaison est installée.
func (a *App) watchDCS() {
	for {
		run, hook := dcsRunning(), false
		for _, d := range dcsProfiles() {
			hook = hook || hookInstalled(d)
		}
		a.mu.Lock()
		a.dcsRunning, a.hooked = run, hook
		if a.paused && !run {
			a.paused = false
			a.add("info", "DCS fermé. Ogma se reconnectera tout seul.", "")
		}
		a.mu.Unlock()
		time.Sleep(3 * time.Second)
	}
}

// dcsState résume la liaison : couleur du voyant, état et explication.
func (a *App) dcsState() (color, text, help string) {
	switch {
	case a.dcsLive && a.ownDenied:
		if ok, known := a.rights.ownOK(time.Now()); known && !ok {
			return "orange", "DCS connecté, position bloquée", ""
		} else if known {
			return "orange", "DCS connecté, pas encore dans un avion", "Choisis un appareil : Ogma te suivra dès que tu seras aux commandes."
		}
		return "orange", "DCS connecté, sans ta position", "Tu n'es pas encore dans un avion, ou le serveur bloque l'export de ta position."
	case a.dcsLive:
		return "vert", "DCS connecté", ""
	case a.paused:
		return "orange", "DCS en pause", "La liaison reprend dès que la mission tourne."
	case a.tacLive && a.hooked:
		return "vert", "DCS connecté par Tacview", "Relance la mission pour activer la liaison, qui donne aussi le vent et la pression."
	case a.tacLive:
		return "vert", "DCS connecté par Tacview", "Installe la liaison pour avoir aussi le vent et la pression, puis relance la mission."
	case !a.hooked:
		return "rouge", "DCS non connecté", "La liaison n'est pas installée. Installe-la, puis relance la mission."
	case a.dcsRunning:
		return "orange", "DCS lancé, non connecté", "Ogma se connectera dès que tu seras en mission. Si tu y es déjà, enlève la pause, ou relance la mission si tu viens d'installer la liaison."
	}
	return "rouge", "DCS non lancé", "Ogma se connectera tout seul dès que tu seras en mission."
}

func (a *App) speakLoop() {
	for s := range a.speech {
		a.mu.Lock()
		syn, c, ok := a.syn, a.cfg, s.epoch == a.epoch
		voice, mood := a.e.voiceOf(s.p), a.e.persona(s.p).Speed
		a.mu.Unlock()
		if syn == nil || !ok {
			continue
		}
		if m := s.from; m != nil {
			voice, mood = m.Voice, m.Mood
		}
		if s.p == nil && s.from == nil && isFrench(s.text) { // phrase du guide
			voice = -2
		}
		if s.by != "" {
			voice, mood = crewVoice(s.by, isFrench(s.text) && syn.fr != nil), 1.05
			c.Radio = c.Radio && s.radio
		}
		pcm, rate := syn.Speak(s.text, voice, float32(c.Speed)*mood)
		a.mu.Lock()
		if s.by != "" {
			a.rxSvc = "bord"
			if !s.radio {
				a.subtitle(s.who, s.text, 'g', time.Duration(float64(len(pcm))/float64(max(rate, 1))*1e9)+2*time.Second)
			}
		}
		if s.p != nil {
			a.rxSvc = s.p.Svc
			a.subtitle(s.who, s.text, 'a', time.Duration(float64(len(pcm))/float64(max(rate, 1))*1e9)+3*time.Second)
		}
		if s.from != nil {
			a.rxSvc = s.from.Svc
			a.subtitle(s.who, s.text, 'a', time.Duration(float64(len(pcm))/float64(max(rate, 1))*1e9)+3*time.Second)
		}
		q := 1.0
		if s.p != nil && c.Radio && a.e.Range && a.e.onAir {
			q = a.e.signal(s.p.Svc)
		}
		a.mu.Unlock()
		err := playPCM(c.Out, weaken(radio(pcm, max(rate, 1), c.Volume, c.Radio), rate, q, c.Volume), rate, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return s.epoch != a.epoch
		})
		a.mu.Lock()
		a.soundErr = ""
		if err != nil {
			a.soundErr = err.Error()
			a.add("info", "Son : "+err.Error(), "")
		}
		a.rxSvc = ""
		// Le délai de collationnement part de la fin du message.
		if s.p != nil {
			s.p.lastAt = time.Now()
			if s.epoch == a.epoch {
				a.spoke(s.p)
			}
		} else if s.mine && s.epoch == a.epoch {
			a.spoke(a.own())
		}
		a.mu.Unlock()
	}
}

// listen fait entendre une phrase du guide, dite comme un pilote.
func (a *App) listen(text string) error {
	a.mu.Lock()
	ok, epoch := a.syn != nil, a.epoch
	mute := ok && a.syn.fr == nil && isFrench(text)
	a.mu.Unlock()
	if mute {
		return fmt.Errorf("choisis d'abord le français dans les réglages, pour charger sa voix")
	}
	if !ok {
		return fmt.Errorf("les voix ne sont pas encore téléchargées")
	}
	select {
	case a.speech <- speech{text: text[:min(len(text), 300)], epoch: epoch}:
	default:
	}
	return nil
}

func (a *App) pttLoop() {
	down, sending := false, false
	last := 1 // dernière radio choisie par une touche SRS
	var tuned []float64
	var check, over bool
	var press time.Time
	for range time.Tick(15 * time.Millisecond) {
		a.mu.Lock()
		k, j, m, cap, rec, srs := a.cfg.PTT, a.cfg.JoyPTT, a.mic, a.capture != "" || a.calibRec > 0 || !a.alone(), a.rec, a.srsProfile()
		a.mu.Unlock()
		if cap || m == nil {
			continue
		}
		radio, on := srs.keyed(srsDown)
		if radio > 0 {
			last = radio
		}
		if on && radio == 0 {
			radio = last
		}
		if !on && (pressed(k) || pressed(j)) {
			radio, on = 0, true
		}
		if on == down {
			continue
		}
		down = on
		if on {
			a.mu.Lock()
			a.txRadio = radio
			var why string
			tuned, check, why = a.keyRadio(radio)
			if sending = why == ""; sending {
				a.talking = true
				press, over = time.Now(), a.rxSvc != "" && a.rxSvc != "bord"
				a.last = attempt{press: press}
			} else { // personne à l'écoute : rien n'est enregistré
				a.last = attempt{press: time.Now(), why: why}
				a.heardNote, a.heardAt = why, time.Now()
				a.subtitle("", "Non reçu : "+why, 'r', 6*time.Second)
				log.Print("émission sans destinataire : ", why)
			}
			a.mu.Unlock()
			if sending {
				m.Start()
			}
			continue
		}
		a.mu.Lock()
		a.talking, a.txRadio = false, -1
		a.mu.Unlock()
		if !sending {
			continue
		}
		time.Sleep(120 * time.Millisecond) // fin du dernier mot
		pcm := m.Stop()
		if len(pcm) < micRate*7/10 || rec == nil {
			a.mu.Lock()
			a.last.short = rec != nil
			a.mu.Unlock()
			continue
		}
		meta := measureVoice(pcm, micRate, press)
		meta.over = over
		go func(l []float64, on bool) {
			t := time.Now()
			text := strings.TrimSpace(rec.Transcribe(pcm, micRate))
			a.keepVoice(pcm, text)
			if text == "" {
				a.mu.Lock()
				a.last.empty, a.last.weak = true, rmsOf(pcm) < weakSound
				a.add("info", "Rien entendu. Vérifie le micro.", "")
				a.mu.Unlock()
				return
			}
			note := fmt.Sprintf("%.1f s", time.Since(t).Seconds())
			if on {
				note += " · " + mhz(l)
			}
			a.hearVoice(text, note, l, on, &meta)
		}(tuned, check)
	}
}

func (a *App) openMic() {
	a.mu.Lock()
	old, name := a.mic, a.cfg.Mic
	a.mic = nil
	a.mu.Unlock()
	if old != nil {
		old.Close()
	}
	m, err := openMic(name)
	a.mu.Lock()
	a.mic, a.micErr = m, ""
	if err != nil {
		a.micErr = err.Error()
	}
	a.mu.Unlock()
}

// voicePacks liste les paquets utiles à une reconnaissance.
func voicePacks(model string) []string {
	l := []string{"lib", "tts", model}
	if model == "francais" {
		l = append(l, "voix-fr")
	}
	return l
}

// frenchOn : le français attend sa voix, sauf quand Ogma ne fait qu'écrire (verrou tenu).
func (a *App) frenchOn() bool {
	return a.cfg.Lang == "fr" && (a.syn == nil || a.syn.fr != nil && a.recName == "francais")
}

// voices télécharge si demandé, puis charge les modèles.
func (a *App) voices(download bool) {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return
	}
	a.busy = true
	model, threads, haveSyn, same := a.cfg.Model, a.cfg.Threads, a.syn != nil, false
	fr := a.cfg.Lang == "fr"
	if fr {
		model = "francais"
	}
	tune := a.cfg.Tune
	if tune.Model != model {
		tune = Tune{}
	}
	same = a.recName == model && a.recTune == tune
	a.mu.Unlock()
	set := func(s string) { a.mu.Lock(); a.voiceOK = s; a.mu.Unlock() }
	defer func() { a.mu.Lock(); a.busy, a.dl = false, nil; a.mu.Unlock() }()
	need := voicePacks(model)
	var total, base int64
	for _, k := range need {
		if !packs[k].ready(a.dir) {
			total += packs[k].Size
		}
	}
	if total > 0 && !download {
		if haveSyn {
			set("à télécharger")
		} else {
			set("absente")
		}
		return
	}
	for _, k := range need {
		p := packs[k]
		if p.ready(a.dir) {
			continue
		}
		p = p.current(k)
		set("téléchargement")
		err := p.fetch(a.dir, func(n int64, step string) {
			a.mu.Lock()
			a.dl = map[string]any{"done": base + n, "total": total, "step": step}
			a.mu.Unlock()
		})
		if err == errReplaced && k == "precis" {
			log.Print("modèles : « Précise » remplacé en ligne, passage à « Légère »")
			a.mu.Lock()
			a.cfg.Model, a.busy, a.dl = "leger", false, nil
			a.save()
			a.add("info", "Le modèle « Précise » a changé chez son éditeur. Ogma prend « Légère » en attendant sa mise à jour.", "")
			a.mu.Unlock()
			a.voices(true)
			return
		}
		if err != nil {
			set("erreur : " + err.Error())
			log.Print("modèles : ", err)
			return
		}
		base += p.Size
	}
	set("chargement")
	if err := loadSherpa(packs["lib"].path(a.dir)); err != nil {
		set("erreur : " + err.Error())
		return
	}
	if !haveSyn {
		s, err := newSynth(packs["tts"].path(a.dir), min(threads, 2))
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.mu.Lock()
		a.syn = s
		a.mu.Unlock()
	}
	if fr && a.syn.fr == nil {
		s, err := newSynth(packs["voix-fr"].path(a.dir), min(threads, 2))
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.mu.Lock()
		a.syn.fr = s
		a.mu.Unlock()
	}
	if !same {
		blank := benchBlank
		if tune.Model != "" {
			blank = float32(tune.Blank)
		}
		r, err := newTuned(packs[model].path(a.dir), threads, blank)
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.mu.Lock()
		old := a.rec
		r.tune = tune
		a.rec, a.recName, a.recTune = r, model, tune
		a.rec.Expect(a.e.Words())
		a.mu.Unlock()
		if old != nil {
			old.mu.Lock() // attend la fin d'une transcription en cours
			h := old.h
			time.AfterFunc(5*time.Second, func() { sh.destroyRec(h) })
			old.mu.Unlock()
		}
	}
	a.mu.Lock()
	a.e.French = a.frenchOn()
	usPoint.Store(a.e.us())
	a.mu.Unlock()
	set("prête")
}

// exit est remplacé par l'icône, qui doit disparaître proprement.
var exit = func() { os.Exit(0) }

// ---- Interface ----------------------------------------------------------------

type point struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Alt  int     `json:"alt"`
	GS   int     `json:"gs"`
	Trk  float64 `json:"trk"`
	Name string  `json:"name"`
}

func toPoint(t *Track, name string) point {
	return point{t.Pos.X / nm, t.Pos.Y / nm, round(t.AltFt, 10), int(t.GS), t.Trk, name}
}

func (a *App) state(since int) map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	var l []entry
	for _, x := range a.log {
		if x.N > since {
			l = append(l, x)
		}
	}
	tr := []point{}
	for _, t := range a.e.Tr.List() {
		tr = append(tr, toPoint(t, t.Type))
	}
	ships := []point{}
	for _, t := range a.e.Tr.Ships {
		if reCarrier.MatchString(t.Type) {
			ships = append(ships, toPoint(t, strings.ReplaceAll(t.Type, "_", "-")))
		}
	}
	var own any
	if a.e.Tr.Own != nil {
		own = toPoint(a.e.Tr.Own, a.cfg.Callsign)
	}
	color, dcs, help := a.dcsState()
	p := a.own()
	arr, dep := a.e.Runways()
	lvl := 0.0
	if a.mic != nil {
		lvl = a.mic.Level()
	}
	return map[string]any{"version": version, "log": l, "last": a.n, "traffic": tr, "ships": ships, "own": own, "dcs": dcs, "dcsColor": color, "dcsHelp": help, "hooked": a.hooked, "sees": a.e.Tr.SeesOthers, "tacview": a.tacStatus,
		"online": a.onlineView(), "phone": a.phoneView(), "check": a.checkView(), "copilot": a.cfg.Copilot, "awacs": a.e.sideName(svcAwacs), "mission": a.missionView(), "subs": a.overlayText(), "ia": a.iaText(), "hint": a.hint, "zones": a.zoneView(), "ex": a.exerciseView(), "path": a.pathView(), "shared": a.sharedView(), "voice": a.voiceOK, "dl": a.dl, "mic": a.micErr, "level": lvl, "talking": a.talking, "ptt": a.pttName, "joy": a.joyName, "joys": joys.names(), "capture": a.capture, "phase": p.Phase, "rwy": p.Rwy,
		"tac": a.tacView(), "shut": a.e.shutView(), "arr": arr, "dep": dep, "wind": trim(a.e.windText()), "qnh": trim(a.e.qnhText()), "trans": a.e.transView(), "rights": a.rightsView(time.Now()), "wx": trim(a.e.wxText()), "source": a.cfg.Source, "field": fieldView(a.e, a.e.F, p), "look": a.lookView(), "radio": a.radioView(), "defects": len(a.defects), "learned": learned.count(), "diag": a.diagnose(time.Now())}
}

// radioView décrit ce qu'entend et ce qu'émet ta radio, pour l'interface.
func (a *App) radioView() map[string]any {
	tuned, on := a.tuned()
	svcs := []string{}
	if on {
		for _, h := range a.e.listeners(tuned) {
			svcs = append(svcs, a.e.heardName(h))
		}
	}
	note := a.heardNote
	if time.Since(a.heardAt) > 12*time.Second {
		note = ""
	}
	name := ""
	if n := a.own().Names; len(n) > 1 {
		name = n[1]
	}
	type rv struct {
		Name  string `json:"name"`
		Freq  string `json:"freq"`
		Heard string `json:"heard"` // station à l'écoute
		Key   string `json:"key"`
		Dev   int    `json:"dev"`
		Rx    bool   `json:"rx"`
		State string `json:"state"`
	}
	list, srs := []rv{}, a.srsProfile()
	if a.cockpit() {
		for i, r := range a.radios {
			v := rv{Name: r.Name, Freq: fmt.Sprintf("%.3f", r.MHz), Key: srs.keyFor(i + 1), Dev: r.Dev, State: "allumée"}
			switch {
			case r.None:
				v.Freq, v.State = "hors ATC", "non lue"
			case !r.On:
				v.State = "éteinte"
			default:
				var l []string
				for _, h := range a.e.listeners([]float64{r.MHz}) {
					l = append(l, a.e.heardName(h))
					v.Rx = v.Rx || a.rxSvc != "" && h.Svc == a.rxSvc && h.F == a.e.F
				}
				v.Heard = strings.Join(l, ", ")
			}
			list = append(list, v)
		}
	}
	keys, prof := []string{}, ""
	if srs != nil {
		prof = srs.Name
		for _, b := range srs.Binds {
			if b.Radio == 0 || srs.SwitchPTT {
				keys = append(keys, b.label())
			}
		}
	}
	plane := ""
	if a.cfg.Source == "dcs" {
		plane = a.plane
	}
	src, why := a.radioState()
	age := -1.0
	if !a.radiosAt.IsZero() && a.cfg.Source == "dcs" {
		age = time.Since(a.radiosAt).Seconds()
	}
	raw := []string{}
	if src != "" && a.radioSrc == "DCS" {
		for _, r := range a.raw {
			if len(r) == 3 {
				raw = append(raw, fmt.Sprintf("%.0f : %.3f%s", r[0], r[1]/1e6, map[bool]string{true: "", false: " éteint"}[r[2] > 0]))
			}
		}
	}
	return map[string]any{"tx": a.txRadio, "planeName": planeName(plane), "src": src, "why": why, "age": age, "link": a.linkV, "raw": raw, "on": on, "cockpit": a.cockpit(), "tuned": mhz(tuned), "heardBy": svcs, "note": note, "player": name, "plane": plane, "radios": list, "presets": a.e.channelList(), "presetSrc": a.presets.Src, "srs": len(a.srs) > 0, "profile": prof, "keys": keys}
}

// fieldChanged annonce un changement de terrain (verrou tenu).
func (a *App) fieldChanged() {
	f := a.e.F
	if f == a.shown {
		return
	}
	a.shown = f
	if a.cfg.Runway != f.RwyA && a.cfg.Runway != f.RwyB {
		a.cfg.Runway = ""
	}
	a.e.Force = a.cfg.Runway
	if a.rec != nil {
		a.rec.Expect(a.e.Words())
	}
	a.add("info", fmt.Sprintf("Terrain : %s (%s). Sol %s, tour %s, approche %s.%s", f.Name, f.Map, f.FreqText(svcGround), f.FreqText(svcTower), f.FreqText(svcApproach), routeInfo(f)), "")
}

// fieldView décrit le terrain actif pour la carte de l'interface.
// pathView est la route donnée par l'ATC : itinéraire au sol ou cap en vol.
func (a *App) pathView() map[string]any {
	e := a.e
	p, o := e.Pilots["own"], e.Tr.Own
	l := [][2]float64{}
	at := func(v Vec) { l = append(l, [2]float64{v.X / nm, v.Y / nm}) }
	if p != nil && o != nil {
		switch {
		case o.Ground && p.hold != nil && p.Phase == phTaxi:
			for _, v := range p.hold.Path {
				at(v)
			}
		case !o.Ground && p.Vector && p.vecHdg >= 0:
			at(o.Pos)
			at(o.Pos.Add(dirVec(p.vecHdg).Mul(10 * nm)))
		case !o.Ground && e.F.Point(p.via) != nil:
			at(o.Pos)
			at(e.F.Point(p.via).Pos)
		}
	}
	near := []map[string]any{}
	for _, f := range fields {
		if f.Map == e.F.Map && f != e.F.main() {
			if v := e.fieldPos(f); v.Len() < 200*nm {
				near = append(near, map[string]any{"name": f.Name, "x": v.X / nm, "y": v.Y / nm})
			}
		}
	}
	return map[string]any{"l": l, "fields": near}
}

// lookField montre un autre terrain sans toucher à celui que suit l'ATC.
func (a *App) lookField(id string) map[string]any {
	m, n, _ := strings.Cut(id, "|")
	f := fieldNamed(m, n)
	if f == nil {
		return map[string]any{"error": "terrain inconnu"}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.e
	if f != e.F {
		e = newEngine(f)
	}
	v := fieldView(e, f, &Pilot{})
	ils := []string{}
	for _, s := range f.Strips {
		for _, r := range []string{s.RwyA, s.RwyB} {
			x := r
			if i := s.ILS(r); i != "" {
				x += " (ILS " + i + ")"
			}
			ils = append(ils, x)
		}
	}
	v["ilsText"] = strings.Join(ils, ", ")
	return v
}

// navText résume les balises du terrain.
func (f *Airfield) navText() string {
	var l []string
	for _, k := range [][2]string{{"t", "TACAN "}, {"v", "VOR "}, {"n", "NDB "}} {
		if v := f.Nav[k[0]]; v != "" {
			l = append(l, k[1]+v)
		}
	}
	return strings.Join(l, "   ")
}

func fieldView(e *Engine, f *Airfield, p *Pilot) map[string]any {
	type pt struct {
		Name string  `json:"name"`
		X    float64 `json:"x"`
		Y    float64 `json:"y"`
		Rwy  string  `json:"rwy"`
		Next bool    `json:"next"`
	}
	pts := []pt{}
	for _, x := range f.Points {
		r := map[string]string{"A": f.RwyA, "B": f.RwyB, "-": "sortie"}[x.Rwy]
		pts = append(pts, pt{x.Name, x.Pos.X / nm, x.Pos.Y / nm, r, x.Key == p.via})
	}
	end := dirVec(f.Course).Mul(f.Length / nm)
	arr := 1.0
	if f.ArrCalm == f.RwyB {
		arr = -1
	}
	freqs := []map[string]any{{"svc": svcGround, "l": f.Freqs(svcGround)}, {"svc": svcTower, "l": f.Freqs(svcTower)}, {"svc": svcApproach, "l": f.Freqs(svcApproach)}, {"svc": "atis", "l": f.AtisFreqs()}}
	if z := zoneOf[f]; !z.Old {
		freqs = append(freqs, map[string]any{"svc": svcCivil, "l": z.FreqC, "n": z.Civ}, map[string]any{"svc": svcMilitary, "l": e.zoneFreqs(z, svcMilitary), "n": z.Mil})
	}
	if s := sideFreqs[f.Map]; s != nil {
		for _, svc := range append(slices.Clip(sideSvcs), svcGuard) {
			freqs = append(freqs, map[string]any{"svc": svc, "l": e.stationFreqs(svc), "n": e.sideName(svc)})
		}
	}
	return map[string]any{"map": f.Map, "name": f.Name, "nav": f.navText(), "freqs": freqs, "elev": f.ElevFt, "rwys": f.runwayNames(), "rwy": [2]float64{end.X, end.Y}, "ils": arr, "points": pts}
}

const voicesKept = 60

// keepVoice garde les derniers messages du micro sur ce PC, si l'option est cochée.
func (a *App) keepVoice(pcm []float32, text string) {
	a.mu.Lock()
	on := a.cfg.KeepVoice
	a.mu.Unlock()
	if !on {
		return
	}
	d := filepath.Join(a.dir, "messages")
	if os.MkdirAll(d, 0o755) != nil {
		return
	}
	n := time.Now().Format("20060102-150405.000")
	os.WriteFile(filepath.Join(d, n+".wav"), wav(pcm, micRate), 0o644)
	os.WriteFile(filepath.Join(d, n+".txt"), []byte(text), 0o644)
	l, _ := filepath.Glob(filepath.Join(d, "*.wav"))
	for i := 0; i < len(l)-voicesKept; i++ { // Glob trie par nom, donc par date
		os.Remove(l[i])
		os.Remove(strings.TrimSuffix(l[i], ".wav") + ".txt")
	}
}

func wav(pcm []float32, rate int) []byte {
	b := []byte("RIFF")
	le := binary.LittleEndian
	n := uint32(len(pcm) * 2)
	b = le.AppendUint32(b, 36+n)
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(le.AppendUint16(b, 1), 1)
	b = le.AppendUint32(le.AppendUint32(b, uint32(rate)), uint32(rate*2))
	b = le.AppendUint16(le.AppendUint16(b, 2), 16)
	b = le.AppendUint32(append(b, "data"...), n)
	for _, x := range pcm {
		b = le.AppendUint16(b, uint16(int16(clamp(float64(x), -1, 1)*32767)))
	}
	return b
}

func (a *App) setup() map[string]any {
	in, out := audioDevices()
	prof := []map[string]any{}
	for _, d := range dcsProfiles() {
		prof = append(prof, map[string]any{"path": d, "ok": hookInstalled(d)})
	}
	size := map[string]int64{}
	for _, m := range []string{"precis", "leger", "francais"} {
		for _, k := range voicePacks(m) {
			if !packs[k].ready(a.dir) {
				size[m] += packs[k].Size
			}
		}
	}
	type item struct {
		Map  string `json:"map"`
		Name string `json:"name"`
	}
	var list []item
	for _, f := range fields {
		list = append(list, item{f.Map, f.Name})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return map[string]any{"config": a.cfg, "in": in, "out": out, "profiles": prof, "download": size, "fields": list, "dir": a.dir}
}

// under agit sous verrou, et le rend même si f plante : net/http rattrape les
// plantages d'une page, et un verrou gardé figerait tout Ogma.
func (a *App) under(f func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f()
}

// locked lit une valeur sous verrou, avec la même garantie.
func locked[T any](a *App, f func() T) (v T) {
	a.under(func() { v = f() })
	return
}

// setConfig applique les réglages reçus de la fenêtre et rend les anciens et les nouveaux.
func (a *App) setConfig(raw []byte) (old, n Config, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	old = a.cfg
	if err := json.Unmarshal(raw, &a.cfg); err != nil {
		a.cfg = old
		return old, old, err
	}
	a.cfg.Tune, a.cfg.Auth = old.Tune, old.Auth // réglés sur leurs propres pages
	if a.cfg.Field != old.Field {
		a.called, a.cfg.Runway = false, ""
	}
	a.apply()
	a.lessonSet()
	a.save()
	n = a.cfg
	if (n.Callsign != old.Callsign || n.Awacs != old.Awacs) && a.rec != nil {
		a.rec.Expect(a.e.Words())
	}
	if n.Source != old.Source {
		a.reset()
		if n.Source == "sim" {
			a.sim = newSim(a.e.F)
		}
	}
	switch {
	case n.Shared && (!old.Shared || n.Group != old.Group || n.Group && (n.GroupCode != old.GroupCode || n.GroupAddr != old.GroupAddr)):
		a.joinSRS()
	case n.Shared != old.Shared || n.Shared && n.SrsAddr != old.SrsAddr:
		a.srsJoin = false
		a.setShared()
	}
	if n.WithDCS != old.WithDCS {
		if err := a.setWithDCS(); err != nil {
			a.cfg.WithDCS = false
			a.save()
			a.setWithDCS()
			a.add("info", "Ogma ne peut pas démarrer avec DCS : "+err.Error()+".", "")
		}
	}
	if n.Phone != old.Phone {
		a.setPhone()
	}
	if n.TacviewOn != old.TacviewOn || n.Tacview != old.Tacview || n.TacviewPw != old.TacviewPw {
		a.startTacview()
	}
	return old, n, nil
}

func (a *App) command(body []byte) error {
	var c struct {
		Cmd, Arg string
		Config   json.RawMessage
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return err
	}
	switch c.Cmd {
	case "say":
		if t := strings.TrimSpace(c.Arg); t != "" {
			a.hear(strings.ToValidUTF8(t[:min(len(t), 400)], ""), "écrit")
		}
	case "defaut":
		a.mu.Lock()
		defer a.mu.Unlock()
		if err := a.noteDefect(c.Arg, false); err != nil {
			return err
		}
		a.logLine("info", "Défaut noté.", "")
	case "appris-oublie":
		a.forgetLesson(c.Arg)
	case "appris-envoye":
		a.lessonsSent(c.Arg == "non")
	case "defauts-zero":
		a.under(a.clearDefects)
	case "controle":
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.controlCmd(c.Arg)
	case "vu":
		a.under(a.markSeen)
	case "check":
		a.under(func() { a.checkCmd(c.Arg) })
	case "mission-stop":
		a.under(func() { a.e.Mission = nil })
	case "config":
		old, n, err := a.setConfig(c.Config)
		if err != nil {
			return err
		}
		if n.Mic != old.Mic {
			a.openMic()
		}
		if n.Model != old.Model || n.Lang != old.Lang {
			go a.voices(false)
		}
	case "srs-suivre":
		a.under(a.joinSRS)
	case "reset":
		a.under(a.reset)
	case "place":
		a.under(func() {
			a.reset()
			if a.sim.F != a.e.F {
				a.sim.Move(a.e.F)
			}
			npc := a.sim.NPC
			a.sim.Place(c.Arg)
			a.sim.NPC = npc
		})
	case "scenario":
		a.under(func() { a.sim.Scenario(c.Arg) })
	case "download":
		go a.voices(true)
	case "capture":
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.capture != "" || c.Arg != "key" && c.Arg != "joy" {
			return nil
		}
		a.capture = c.Arg
		go func() {
			time.Sleep(300 * time.Millisecond)
			scan := scanKey
			if c.Arg == "joy" {
				scan = scanJoy
			}
			p, ok := scan(time.Now().Add(10 * time.Second))
			for ok && pressed(p) {
				time.Sleep(15 * time.Millisecond)
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			a.capture = ""
			if !ok {
				if c.Arg == "joy" {
					a.add("info", "Aucun bouton de joystick détecté.", "")
				}
				return
			}
			if c.Arg == "joy" {
				a.cfg.JoyPTT = p
			} else {
				a.cfg.PTT = p
			}
			a.apply()
			a.save()
		}()
	case "unbind":
		a.mu.Lock()
		defer a.mu.Unlock()
		if c.Arg == "joy" {
			a.cfg.JoyPTT = PTT{}
		} else {
			a.cfg.PTT = PTT{}
		}
		a.apply()
		a.save()
	case "installall":
		l := dcsProfiles()
		if len(l) == 0 {
			return fmt.Errorf("aucun profil DCS trouvé dans Parties enregistrées")
		}
		for _, d := range l {
			if err := installHook(d); err != nil {
				return err
			}
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.setWithDCS()
	case "install", "uninstall":
		for _, d := range dcsProfiles() {
			if d == c.Arg {
				if c.Cmd == "install" {
					if err := installHook(d); err != nil {
						return err
					}
					a.mu.Lock()
					defer a.mu.Unlock()
					return a.setWithDCS()
				}
				return uninstallHook(d)
			}
		}
		return fmt.Errorf("profil DCS introuvable")
	case "calibrer":
		n := -1
		fmt.Sscan(c.Arg, &n)
		return a.calibTalk(n)
	case "calibrer-regler":
		return a.tuneVoice()
	case "calibrer-normal":
		a.under(func() {
			a.cfg.Tune, a.tuneText = Tune{}, "Réglage normal repris."
			a.save()
		})
		go a.voices(false)
		return nil
	case "calibrer-zero":
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.calibClear()
	case "sous-titre":
		a.mu.Lock()
		defer a.mu.Unlock()
		if !a.overlayLive() {
			return fmt.Errorf("les sous-titres ne sont pas actifs dans DCS")
		}
		a.subtitle(a.e.F.Name+" Tower", "Colt 1-1, wind calm, runway 13, cleared for take-off.", 'a', 6*time.Second)
	case "atis":
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.syn == nil {
			return fmt.Errorf("les voix ne sont pas encore téléchargées")
		}
		a.atisAsk, a.atisSaid = !a.atisAsk, ""
	case "exercice":
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.startExercise(c.Arg)
	case "chercher-maj":
		return a.lookOnline()
	case "mettre-a-jour":
		return a.upgrade()
	case "codes":
		var n Auth
		if err := json.Unmarshal(c.Config, &n); err != nil {
			return err
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.setAuth(n)
	case "codes-nouveaux":
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.setAuth(newAuth(a.cfg.Auth))
	case "codes-planche":
		return a.writeAuthBoard()
	case "raid":
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.raidCmd(c.Arg)
	case "piste":
		a.mu.Lock()
		defer a.mu.Unlock()
		a.e.toggleRwy()
	case "kneeboard":
		return a.writeBoards(c.Arg)
	case "kneeboard-zero":
		return a.clearBoards(c.Arg == "codes")
	case "vols-zero":
		a.mu.Lock()
		defer a.mu.Unlock()
		a.clearFlights()
	case "carnet-zero":
		a.mu.Lock()
		defer a.mu.Unlock()
		a.lb.l = nil
		a.lb.save()
	case "ecouter":
		return a.listen(c.Arg)
	case "show":
		go showUI(a.dir)
	case "radios":
		go showRadios(a.dir)
	case "quit":
		go func() { time.Sleep(200 * time.Millisecond); exit() }()
	default:
		return fmt.Errorf("commande inconnue")
	}
	return nil
}

func (a *App) serve(l net.Listener) {
	mux := http.NewServeMux()
	// Seule la page d'Ogma peut parler au programme.
	guard := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Host != uiAddr || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+uiAddr {
				http.Error(w, "refusé", 403)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			h(w, r)
		}
	}
	js := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /{$}", guard(func(w http.ResponseWriter, r *http.Request) {
		a.inUI(w, windowPage(), "", false)
	}))
	mux.HandleFunc("GET /radios", guard(func(w http.ResponseWriter, r *http.Request) {
		a.inUI(w, radiosHTML, "", false)
	}))
	mux.HandleFunc("GET /api/radios", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, a.radioView))
	}))
	mux.HandleFunc("GET /logo.svg", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(logoSVG)
	}))
	page := func(b []byte) http.HandlerFunc {
		return guard(func(w http.ResponseWriter, r *http.Request) {
			a.inUI(w, b, "", false)
		})
	}
	mux.HandleFunc("GET /i18n.js", guard(a.serveI18n))
	mux.HandleFunc("GET /guide", guard(func(w http.ResponseWriter, r *http.Request) {
		var n string
		var fr bool
		a.under(func() { n, fr = a.e.sideName(svcAwacs), a.uiLang() == "fr" })
		b := guideHTML
		if fr {
			b = bytes.ReplaceAll(b, []byte("Magic"), []byte(n))
		}
		a.inUI(w, b, n, false)
	}))
	mux.HandleFunc("GET /calibrage", page(calibHTML))
	mux.HandleFunc("GET /api/calib", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, a.calibView))
	}))
	mux.HandleFunc("GET /codes", page(authHTML))
	mux.HandleFunc("GET /api/codes", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, a.authView))
	}))
	mux.HandleFunc("GET /debrief", page(debriefHTML))
	mux.HandleFunc("GET /rejeu", page(replayHTML))
	mux.HandleFunc("GET /controle", page(controlHTML))
	mux.HandleFunc("GET /mission", page(createHTML))
	mux.HandleFunc("GET /api/mission/choix", guard(func(w http.ResponseWriter, r *http.Request) { js(w, createLists()) }))
	mux.HandleFunc("GET /api/mission/meteo", guard(func(w http.ResponseWriter, r *http.Request) {
		m, n := r.FormValue("map"), r.FormValue("field")
		i := slices.IndexFunc(fields, func(f *Airfield) bool { return f.Map == m && f.Name == n })
		if i < 0 {
			js(w, map[string]string{"error": "Aérodrome inconnu."})
			return
		}
		x, err := fetchWx(r.Context(), fields[i])
		if err != nil {
			js(w, map[string]string{"error": "Météo réelle indisponible : " + err.Error() + ". Tes réglages n'ont pas changé."})
			return
		}
		js(w, x)
	}))
	mux.HandleFunc("POST /api/mission", guard(func(w http.ResponseWriter, r *http.Request) {
		var q mizAsk
		if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q) != nil {
			http.Error(w, "refusé", 415)
			return
		}
		v, err := a.createMission(q)
		if err != nil {
			v = map[string]any{"error": err.Error()}
		}
		js(w, v)
	}))
	mux.HandleFunc("GET /api/mission/fichier", guard(func(w http.ResponseWriter, r *http.Request) {
		f := locked(a, func() mizMade { return a.miz })
		if f.b == nil {
			http.Error(w, "aucune mission", 404)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.name}))
		w.Write(f.b)
	}))
	mux.HandleFunc("GET /plan", guard(func(w http.ResponseWriter, r *http.Request) {
		a.inUI(w, a.planPage(true), "", false)
	}))
	mux.HandleFunc("GET /api/plan/formulaire", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="Ogma-plan-de-vol.html"`)
		a.inUI(w, a.planPage(false), "", true)
	}))
	mux.HandleFunc("GET /api/plan", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.planView()) }))
	mux.HandleFunc("POST /api/plan", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<19))
		var t string
		var err error
		a.under(func() { t, err = a.planCmd(string(b)) })
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]string{"ok": t})
	}))
	mux.HandleFunc("GET /campagne", page(campaignHTML))
	mux.HandleFunc("GET /api/campagne", guard(func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		a.under(func() { b, _ = json.Marshal(a.campView()) })
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}))
	mux.HandleFunc("POST /api/campagne", guard(func(w http.ResponseWriter, r *http.Request) {
		var c struct{ Do, Arg string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c) != nil {
			http.Error(w, "refusé", 400)
			return
		}
		v, err := a.campDo(c.Do, c.Arg)
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		if v == nil {
			v = map[string]any{}
		}
		js(w, v)
	}))
	mux.HandleFunc("GET /escadrille", page(squadHTML))
	mux.HandleFunc("GET /api/escadrille", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, func() any { return a.squadView(time.Now()) }))
	}))
	mux.HandleFunc("POST /api/escadrille", guard(func(w http.ResponseWriter, r *http.Request) {
		var c struct{ Do, Arg string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c) != nil {
			http.Error(w, "refusé", 400)
			return
		}
		err := locked(a, func() error { return a.squadDo(c.Do, c.Arg, time.Now()) })
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /partage", page(shareHTML))
	mux.HandleFunc("GET /api/partage", guard(func(w http.ResponseWriter, r *http.Request) { js(w, map[string]any{"parts": a.shareAll().parts()}) }))
	picked := func(r *http.Request) map[string]bool {
		m := map[string]bool{}
		for _, k := range strings.Split(r.URL.Query().Get("parts"), ",") {
			m[k] = true
		}
		return m
	}
	mux.HandleFunc("GET /api/partage/fichier", guard(func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.MarshalIndent(a.shareAll().keep(picked(r)), "", " ")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="Ogma-reglages.json"`)
		w.Write(b)
	}))
	mux.HandleFunc("POST /api/partage", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, shareMax+1))
		s, err := readShare(b)
		if err == nil && r.URL.Query().Has("parts") {
			var notes []string
			if notes, err = a.shareApply(s.keep(picked(r))); err == nil {
				js(w, map[string]any{"ok": true, "notes": notes})
				return
			}
		}
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]any{"version": s.Version, "parts": s.parts()})
	}))
	mux.HandleFunc("GET /api/controle", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.controlView()) }))
	mux.HandleFunc("GET /api/bilan", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.report(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/rejeu", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.replay(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/vols", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.flights(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/defauts", guard(func(w http.ResponseWriter, r *http.Request) {
		l := locked(a, func() []defect { return slices.Clone(a.defects) })
		slices.Reverse(l)
		if l == nil {
			l = []defect{}
		}
		js(w, l)
	}))
	mux.HandleFunc("GET /api/appris", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.lessonsView()) }))
	mux.HandleFunc("GET /api/rejoue", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.rerunView(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/rapport", guard(func(w http.ResponseWriter, r *http.Request) {
		b, name, err := a.reportFile()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Write(b)
	}))
	mux.HandleFunc("GET /api/rapport/texte", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, a.reportText())
	}))
	mux.HandleFunc("GET /api/tir", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, func() any { return a.book.view() }))
	}))
	mux.HandleFunc("GET /api/carnet", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, func() any { return a.lb.view(time.Now()) }))
	}))
	mux.HandleFunc("GET /api/qr", guard(func(w http.ResponseWriter, r *http.Request) {
		u := locked(a, a.phoneURL)
		w.Header().Set("Content-Type", "image/png")
		w.Write(qrPNG(u))
	}))
	mux.HandleFunc("GET /licences", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(licences)
	}))
	mux.HandleFunc("GET /api/state", guard(func(w http.ResponseWriter, r *http.Request) {
		n := 0
		fmt.Sscan(r.URL.Query().Get("since"), &n)
		js(w, a.state(n))
	}))
	mux.HandleFunc("GET /api/nouveautes", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, a.news))
	}))
	mux.HandleFunc("GET /api/planches", guard(func(w http.ResponseWriter, r *http.Request) { js(w, boardsView()) }))
	mux.HandleFunc("GET /api/terrain", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.lookField(r.URL.Query().Get("f"))) }))
	mux.HandleFunc("GET /api/setup", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.setup()) }))
	mux.HandleFunc("POST /api/cmd", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		if err == nil {
			err = a.command(b)
		}
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]bool{"ok": true})
	}))
	http.Serve(l, mux)
}

func main() {
	noWin := flag.Bool("sans-fenetre", false, "ne pas ouvrir l'interface")
	dir := flag.String("donnees", dataDir(), "dossier de données")
	after := flag.Bool("apres-maj", false, "relance après une mise à jour")
	quiet := flag.Bool("avec-dcs", false, "lancé par DCS : pas de fenêtre")
	redo := flag.Bool("rejouer", false, "rejoue les vols enregistrés avec cette version, puis s'arrête")
	flag.Parse()
	if *redo {
		log.SetOutput(io.Discard)
		rerunAll(*dir, "")
		return
	}
	url := "http://" + uiAddr + "/"
	l, err := net.Listen("tcp4", uiAddr)
	for i := 0; err != nil && *after && i < 40; i++ { // l'ancienne version se ferme
		time.Sleep(250 * time.Millisecond)
		l, err = net.Listen("tcp4", uiAddr)
	}
	if err != nil && *quiet {
		return
	}
	if err != nil {
		// Ogma tourne sans doute déjà : on lui demande d'afficher sa fenêtre.
		c := http.Client{Timeout: 3 * time.Second}
		if r, e := c.Post(url+"api/cmd", "application/json", strings.NewReader(`{"cmd":"show"}`)); e == nil && r.StatusCode == 200 {
			return
		}
		fatalBox("Le port local 47810 est déjà utilisé par un autre programme.")
		return
	}
	// Mise à jour déposée pendant qu'Ogma était fermé.
	if !*after && updateReady() {
		l.Close()
		if applyUpdate() == nil {
			return
		}
		if l, err = net.Listen("tcp4", uiAddr); err != nil {
			return
		}
	}
	go cleanUpdate()
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		fatalBox("Dossier de données inaccessible : " + err.Error())
		return
	}
	if f, err := openLog(*dir); err == nil {
		log.SetOutput(f)
	}
	log.Print("Ogma ", version)
	a := newApp(*dir)
	if _, err := listenExport(a.onExport); err != nil {
		log.Print("UDP : ", err)
		a.add("info", "Liaison avec DCS impossible : le port local 47811 n'est pas disponible. Ferme le programme qui l'utilise, puis relance Ogma.", "")
	}
	refreshHooks(a.cfg.WithDCS)
	go a.ticks()
	go a.watchDCS()
	go a.watchReruns()
	go a.speakLoop()
	go a.atisLoop()
	go a.ambiance()
	go runJoysticks()
	go a.watchSRS()
	go a.followSRS()
	go a.watchOnline()
	go a.watchCommon()
	go a.watchSRSState()
	go a.pttLoop()
	go func() { a.openMic(); a.voices(false) }()
	a.mu.Lock()
	a.setShared()
	a.setPhone()
	a.startTacview()
	a.mu.Unlock()
	go a.serve(l)
	if !*noWin && !*quiet {
		go showUI(*dir)
	}
	// Fermer la fenêtre n'arrête pas Ogma : il reste près de l'horloge.
	if err := runTray(a); err != nil {
		log.Print("icône : ", err)
	}
	select {}
}
