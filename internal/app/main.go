// Package app is the program: it connects the controller of internal/domain/atc to
// the voice, DCS, SRS, the window and the data folder.
package app

import (
	"bytes"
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

	"ogma/assets"
	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/mission"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/store"
	"ogma/internal/adapter/voice"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/ambiance"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

const uiAddr = "127.0.0.1:47810"

// Config is saved in Ogma's data folder.
type Config struct {
	Callsign  string      `json:"callsign"`
	Pilot     string      `json:"pilot"`
	Source    string      `json:"source"` // "dcs" or "sim"
	PTT       desktop.PTT `json:"ptt"`
	JoyPTT    desktop.PTT `json:"joyPtt"`
	Mic       string      `json:"mic"`
	Out       string      `json:"out"`
	Volume    float64     `json:"volume"`
	Radio     bool        `json:"radio"`
	Model     string      `json:"model"` // "precis" or "leger"
	Threads   int         `json:"threads"`
	Speed     float64     `json:"speed"`
	Runway    string      `json:"runway"`
	InHg      bool        `json:"inhg,omitempty"` // before 0.33.0
	Press     string      `json:"press"`          // pressure unit: "" both, "hpa" or "inhg"
	TacviewOn bool        `json:"tacviewOn"`
	Tacview   string      `json:"tacview"`
	TacviewPw string      `json:"tacviewPw"`
	Field     string      `json:"field"`     // "Map|Airfield", or "": the nearest
	Look      string      `json:"look"`      // frequencies looked up: "", "@depart", "@proche" or "Map|Airfield"
	Boards    []string    `json:"boards"`    // chosen kneeboard pages, "Map|Airfield"
	RealFreq  bool        `json:"realFreq"`  // each position only hears its own frequency
	SrsKeys   bool        `json:"srsKeys"`   // use the SRS radio keys
	KeepVoice bool        `json:"keepVoice"` // keep the last messages spoken into the microphone
	Lang      string      `json:"lang"`      // language of civil positions: "en" or "fr"
	UI        string      `json:"ui"`        // window language; empty in settings from older versions: the Windows one
	Moods     bool        `json:"moods"`     // controllers with varied personalities
	Subs      string      `json:"subs"`      // subtitles in DCS: "haut", "centre" or "bas"
	Copilot   string      `json:"copilot"`   // "", "collationne" or "tout"
	Missions  bool        `json:"missions"`  // missions offered over the radio
	AIOrders  bool        `json:"aiOrders"`  // command the mission's AI aircraft
	Presets   bool        `json:"presets"`   // aircraft preset channels at military fields
	Awacs     string      `json:"awacs"`     // AWACS callsign, empty: the mission's
	Trainer   bool        `json:"trainer"`   // missile trainer
	Tune      voice.Tune  `json:"tune"`      // tuning to your voice
	Coach     bool        `json:"coach"`     // instructor, spoken debrief after the flight
	Transit   bool        `json:"transit"`   // altimeter reminder at transition
	Slips     bool        `json:"slips"`     // controller mistakes, quickly corrected
	Panel     string      `json:"panel"`     // key for the window in DCS, empty: no window
	WithDCS   bool        `json:"withDcs"`   // start Ogma with DCS
	Slots     bool        `json:"slots"`     // slots between players
	Relief    bool        `json:"relief"`    // controller handover
	Range     bool        `json:"range"`     // realistic radio range, terrain included
	Auth      model.Auth  `json:"auth"`      // military authentication
	SubsOff   bool        `json:"subsOff"`   // subtitles off
	Phone     bool        `json:"phone"`     // access from a phone on the network
	PhoneKey  string      `json:"phoneKey"`
	SubsSize  string      `json:"subsSize"`  // "petit", "moyen" or "grand"
	SubsMe    bool        `json:"subsMe"`    // also show what Ogma understood
	Shared    bool        `json:"shared"`    // ATC for the whole SRS server
	SrsManual bool        `json:"srsManual"` // address typed by hand
	SrsAddr   string      `json:"srsAddr"`   // SRS server for "Shared" mode
	Group     bool        `json:"group"`     // with Shared: with friends, no voice on SRS
	GroupCode string      `json:"groupCode"` // code shared by the friends
	GroupAddr string      `json:"groupAddr"` // other SRS server used as relay, optional
	Surprise  bool        `json:"surprise"`  // in-flight surprises, off by default
	Often     int         `json:"often"`     // minutes between two surprises, on average
	Chatter   bool        `json:"chatter"`   // hear ATC talk to the other aircraft
	PlanDest  string      `json:"planDest"`  // flight plan: destination airfield
	PlanLevel int         `json:"planLevel"` // requested level, in feet
	Areas     bool        `json:"areas"`     // take the mission's zones into account
	Welcomed  bool        `json:"welcomed"`  // first-run wizard seen
	Learn     bool        `json:"learn"`     // remember misunderstood phrases
	Common    bool        `json:"common"`    // shared list, read again every day
	Updates   bool        `json:"updates"`   // check for a new version every day
	School    bool        `json:"school"`    // prompt the next phrase
}

type entry struct {
	N    int    `json:"n"`
	Who  string `json:"who"` // "atc", "moi", "info"
	Text string `json:"text"`
	Time string `json:"time"`
	Note string `json:"note,omitempty"`
	Lost string `json:"lost,omitempty"` // message nobody heard

	Score int      `json:"score,omitempty"` // phraseology score out of 10
	Tips  []string `json:"tips,omitempty"`
}

type App struct {
	look    lookState
	panel   dcs.PanelState // window in DCS
	lb      *analysis.Logbook
	squad   *Squad
	camp    *Campaign
	cards   cardCast
	leg     analysis.Leg
	miz     mission.Made // last mission created
	seen    string       // last version whose news were seen
	awacs   string       // AWACS callsign in the mission
	awacsAt time.Time
	srsKick chan struct{}
	srsJoin bool   // waiting for SRS to be connected
	srsAt   string // server SRS is connected to
	presets desk.PresetBook
	dtcKey  string
	dtcCh   [][]float64
	crew    crewState
	ia      iaState
	threats map[string]*threat // missiles coming at you
	phone   phoneServer
	book    *model.Book     // range scores
	fire    tactical.Firing // munitions in the air
	mu      sync.Mutex
	dir     string
	cfg     Config
	e       *atc.Engine
	sim     *sim.Sim
	log     []entry
	n       int
	speech  chan speech

	mic              microphone
	micErr           string
	voiceOK          string // "absente", "téléchargement", "chargement", "prête", or an error
	busy             bool
	dl               map[string]any
	rec              recogniser
	syn              speaker
	recName          string
	recTune          voice.Tune
	calibClears      int                   // times the voice test was deleted
	tuning, tuneText string                // tuning to the voice: progress, result
	online           *online.Release       // newer version published
	upErr            string                // why the update failed
	areas            map[int]dcs.ExportMsg // mission zones, by number
	areaEnd          bool                  // full list received
	areaAt           time.Time
	areaSaid         string
	looked           bool    // checked at least once
	upPart           float64 // downloaded fraction of the update, 0 when idle
	talking          bool
	calib            map[int]calibResult
	calibRec         int    // calibration phrase being read, starting at 1
	txRadio          int    // radio transmitting, 0: all, -1: none
	rxSvc            string // ATC position currently talking
	capture          string // "key", "joy" or ""
	pttName, joyName string

	overlayAt, chatAt time.Time // last sign of life from the overlay script, last chat message
	overlayOK         bool
	sh                *Shared          // nil in Solo mode
	aboard            []string         // other players in the same aircraft, according to DCS
	ownID             string           // ID of the player's aircraft in DCS
	run               *Run             // scored exercise
	fl                *analysis.Flight // current session, for the debrief
	coach             analysis.CoachState
	control           controlState
	plans             planBook
	planSeen          map[string]string // plans announced by each Ogma
	ends              []time.Time       // end times of the last ATC messages
	wait              *analysis.Waiting // instruction to repeat
	tips              []string          // tips on the last message
	tipsAt            time.Time
	atisAsk           bool // ATIS requested with a click
	atisSaid          string
	hint              model.Hint
	hintAt            time.Time
	chatID            string // player to answer in the chat

	lastOwn, lastDCS, lastWorld time.Time
	rights                      dcs.Rights
	worldOK, ownDenied          bool
	paused                      bool // DCS is running but no longer sends anything
	called                      bool // airfield chosen over the radio, takes priority over the setting
	shown                       *geo.Airfield
	recd                        recorder
	defects                     []defect
	player                      string // player name read from DCS or Tacview
	radios                      []srs.CockpitRadio
	radiosAt                    time.Time // last time the cockpit radios were read
	plane                       string    // aircraft type reported by DCS
	radioLog                    string
	radioLogAt                  time.Time
	radioSrc                    string    // "DCS" or "SRS"
	luaRadios                   time.Time // last radios received from the cockpit
	raw                         [][]float64
	linkV, devices              int // link version, radio sets that report nothing
	srsPort                     int
	srs                         []srs.Profile
	srsDir                      string
	missed                      time.Time
	heardNote                   string // why the last message was not received
	heardAt                     time.Time
	last                        attempt // your last transmission, for diagnostics
	soundErr                    string
	dcsLive, dcsRunning, hooked bool
	tacLive                     bool // position received from this PC's Tacview
	lastTacSeen                 time.Time
	tacStatus                   string
	tacLogged                   string
	groundWind                  bool // surface wind given by the mission
	tacStop                     chan struct{}
	lastTac                     time.Time
	epoch                       int
}

type speech struct {
	p     *model.Pilot
	who   string // station talking, for the subtitles
	text  string
	epoch int
	by    string        // crew member, not ATC
	radio bool          // transmitted on the radio by the copilot
	from  *srs.GroupMsg // said by a friend's Ogma
	mine  bool
}

func defaults() Config {
	return Config{Callsign: "Colt 1-1", RealFreq: true, SrsKeys: true, Source: "sim", PTT: desktop.PTT{Key: 0x13}, Volume: 0.8, Radio: true, Chatter: true, Often: 20, Moods: true, Range: true, Coach: true, Slips: true, Transit: true, Relief: true, Slots: true, Panel: "Ctrl+Shift+o", Missions: true, Presets: true, Areas: true, Learn: true, Common: true, Updates: true, Model: "precis", UI: "en", Speed: 1.1, Subs: "haut", SrsAddr: "127.0.0.1:5002", SubsSize: "moyen", SubsMe: true, Threads: min(4, max(2, runtime.NumCPU()/3))}
}

func (a *App) load() {
	a.cfg = defaults()
	if b, err := os.ReadFile(filepath.Join(a.dir, "config.json")); err == nil {
		a.cfg.Welcomed = true // already used before the wizard existed
		a.cfg.UI = ""         // settings without a language keep the Windows one
		json.Unmarshal(b, &a.cfg)
	}
	a.apply()
}

// apply passes the settings to the engine (lock held).
func (a *App) apply() {
	a.cfg.Callsign = strings.Join(strings.Fields(strings.ReplaceAll(a.cfg.Callsign, "|", " ")), " ")
	if a.cfg.Callsign == "" {
		a.cfg.Callsign = "Colt 1-1"
	}
	if voice.Packs[a.cfg.Model].URL == "" || a.cfg.Model != "leger" {
		a.cfg.Model = "precis"
	}
	if a.cfg.Lang != "fr" {
		a.cfg.Lang = "en"
	}
	if a.cfg.Subs == "non" { // previous versions
		a.cfg.Subs, a.cfg.SubsOff = "haut", true
	}
	if a.cfg.Subs != "bas" && a.cfg.Subs != "centre" {
		a.cfg.Subs = "haut"
	}
	if dcs.SubSizes[a.cfg.SubsSize] == 0 {
		a.cfg.SubsSize = "moyen"
	}
	if a.cfg.SrsAddr = strings.TrimSpace(a.cfg.SrsAddr); a.cfg.SrsAddr == "" {
		a.cfg.SrsAddr = "127.0.0.1:5002"
	}
	a.cfg.GroupCode, a.cfg.GroupAddr = srs.GroupCode(a.cfg.GroupCode), strings.TrimSpace(a.cfg.GroupAddr)
	a.cfg.Volume, a.cfg.Speed = geo.Clamp(a.cfg.Volume, 0, 1.5), geo.Clamp(a.cfg.Speed, 0.7, 1.6)
	a.cfg.Threads = int(geo.Clamp(float64(a.cfg.Threads), 1, 16))
	if m, n, ok := strings.Cut(a.cfg.Field, "|"); ok && geo.FieldNamed(m, n) != nil {
		if f := geo.FieldNamed(m, n); f != a.e.F.Main() && !a.called {
			a.e.SetField(f)
		}
	} else {
		a.cfg.Field = ""
	}
	if s := a.e.F.StripOf(a.cfg.Runway); s == nil {
		a.cfg.Runway = ""
	} else if s != a.e.F {
		a.e.Strips.SetStrip(s)
	}
	a.setAreas()
	a.e.Moods, a.e.Tasks.Missions = a.cfg.Moods, a.cfg.Missions
	a.e.Slips, a.e.Relief = a.cfg.Slips, a.cfg.Relief
	a.e.Surprises.Surprise, a.e.Surprises.Often = a.cfg.Surprise, ambiance.SurpriseEvery(a.cfg.Often)
	a.cfg.Awacs = desk.AwacsWord(a.cfg.Awacs)
	a.setAwacs()
	a.setBook()
	a.e.Range = a.cfg.Range && (!a.cfg.Shared || a.cfg.Group) // in "Shared" mode, SRS handles the range
	if a.e.Codes.Auth = a.cfg.Auth; a.e.Codes.Auth.On {
		if n, err := a.e.Codes.Auth.Normal(); err == nil {
			a.e.Codes.Auth = n
		} else {
			a.e.Codes.Auth.On = false
		}
	}
	if m, n, ok := strings.Cut(a.cfg.Look, "|"); a.cfg.Look != lookDep && a.cfg.Look != lookNear && (!ok || geo.FieldNamed(m, n) == nil) {
		a.cfg.Look = ""
	}
	if !slices.Contains(dcs.PanelKeys, a.cfg.Panel) {
		a.cfg.Panel = dcs.PanelKeys[0]
	}
	if a.cfg.Copilot != copRead && a.cfg.Copilot != copAll {
		a.cfg.Copilot = ""
	}
	a.e.French = a.frenchOn()
	phrase.UsPoint.Store(a.e.Us())
	a.cfg.PlanLevel = int(geo.Clamp(float64(a.cfg.PlanLevel), 0, 60000))
	a.e.Plans.Plan = model.FlightPlan{Level: a.cfg.PlanLevel}
	if m, n, ok := strings.Cut(a.cfg.PlanDest, "|"); ok {
		a.e.Plans.Plan.Dest = geo.FieldNamed(m, n)
	}
	if f := a.plans.Mine; f != nil {
		a.e.Plans.Plan = a.enginePlan(f)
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
	if n := phrase.RadioName(name); len(n) > 2 {
		p.Names = append(p.Names, n)
	}
	if a.cfg.PTT.Joy > 0 { // setting from previous versions
		a.cfg.JoyPTT, a.cfg.PTT = a.cfg.PTT, desktop.PTT{}
	}
	a.pttName, a.joyName = desktop.KeyName(a.cfg.PTT), desktop.KeyName(a.cfg.JoyPTT)
}

func (a *App) save() {
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	if err := store.ReplaceFile(filepath.Join(a.dir, "config.json"), b); err != nil {
		log.Print("config: ", err)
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

// reset starts a new session (source change or button).
func (a *App) reset() {
	old := a.e
	a.epoch++
	a.called = false
	a.saveFlight()
	a.fl, a.wait, a.ends, a.coach = nil, nil, nil, analysis.CoachState{}
	a.control.asks = nil
	if f := a.plans.Mine; f != nil { // the same plan is used again
		f.Told, f.Active, f.Closed = false, "", ""
	}
	a.e = atc.New(old.F)
	a.e.Tr.Own = nil
	a.e.Out, a.e.Miss, a.e.Teach, a.e.Grade, a.e.Light, a.e.Ranges.Book = old.Out, old.Miss, old.Teach, old.Grade, old.Light, old.Ranges.Book
	a.fire = tactical.Firing{}
	a.lastWorld, a.worldOK = time.Time{}, false
	a.apply()
}

func newApp(dir string) *App {
	store.MigrateData(dir)
	if b, err := os.ReadFile(filepath.Join(dir, "procedures.txt")); err == nil { // added by the pilot
		nlu.UseLocal(string(b))
	}
	a := &App{dir: dir, e: atc.New(geo.Batumi), sim: sim.New(geo.Batumi), srsPort: 7082, srsKick: make(chan struct{}, 1), txRadio: -1, speech: make(chan speech, 20), voiceOK: "absente", tacStatus: "désactivé"}
	a.book = tactical.LoadBook(store.DataFile(dir, "range.json"))
	a.lb = analysis.LoadLogbook(store.DataFile(dir, "logbook.json"))
	a.squad = loadSquad(dir)
	a.camp = loadCampaign(dir)
	a.panel = dcs.LoadPanel(dir)
	a.e.Ranges.Book = a.book
	a.e.Light = func(color, mean string) {
		text := "Signal de la tour : " + color + ", " + mean + "."
		a.add("info", text, "")
		a.subtitle(a.subTr("Tour"), a.subTr("Signal")+" "+a.subTr(color)+" : "+a.subTr(mean), 'a', 12*time.Second)
	}
	a.e.Out = func(p *model.Pilot, text string) {
		if a.standby() {
			return // another Ogma controls
		}
		if a.propose(nil, a.e, p, text) {
			return // a person holds this position
		}
		a.emit(p, text)
	}
	a.e.Lost = func(p *model.Pilot) {
		if now := time.Now(); now.Sub(a.missed) > 20*time.Second {
			a.missed = now
			a.add("info", a.e.Station(p, p.Svc)+" t'a répondu, mais tu es "+desk.TooFar+".", "")
		}
	}
	a.e.Grade = func(p *model.Pilot, g model.Grade) {
		if a.crew.quiet {
			return // copilot phrase
		}
		a.graded(g)
		if r := a.run; r != nil && !r.over {
			r.n, r.sum = r.n+1, r.sum+g.Score
		}
	}
	a.e.Miss = func(p *model.Pilot, heard, norm string) {
		if !a.crew.quiet {
			a.last.missed = true
		}
		f, err := os.OpenFile(store.DataPath(a.dir, "not-understood.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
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
	a.sim = sim.New(a.e.F)
	a.shown = a.e.F
	return a
}

// emit plays an ATC message to the player on this PC (lock held).
func (a *App) emit(p *model.Pilot, text string) {
	a.last.answer = time.Now()
	if a.sh != nil && a.sh.grp != nil { // friends on the same frequency hear it too
		a.sh.groupSay(a.sh.hostSeat(), p, text)
	}
	if !a.alone() { // the host hears ATC through SRS, like the others
		svc := p.Svc
		if svc == "" {
			svc = station.Tower
		}
		a.add("atc", text, "")
		a.subtitle(a.e.Shown(p, svc), text, 'a', readTime(text))
		a.sh.say(a.sh.hostSeat(), p, text)
		return
	}
	if !a.reaches(p) {
		if now := time.Now(); now.Sub(a.missed) > 20*time.Second {
			a.missed = now
			a.add("info", fmt.Sprintf("%s%s émet sur %s, tu n'es pas sur cette fréquence.", a.e.Station(p, p.Svc), "", desk.SvcFreq(a.e.State, p)), "")
		}
		return
	}
	a.add("atc", text, "")
	if a.chatID != "" && time.Since(a.chatAt) < 30*time.Second {
		dcs.ChatBack(a.chatID, text)
	}
	svc := p.Svc
	if svc == "" {
		svc = station.Tower
	}
	who := a.e.Shown(p, svc)
	if a.syn == nil { // without the voices, the subtitle is enough
		a.subtitle(who, text, 'a', readTime(text))
		p.LastAt = a.e.Now()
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

// hearOn handles a message transmitted on these frequencies; on is false when they
// do not matter.
func (a *App) hearOn(text, note string, tuned []float64, on bool) {
	a.hearVoice(text, note, tuned, on, nil)
}

// hearVoice does the same with the voice measurements, if the message is spoken.
func (a *App) hearVoice(text, note string, tuned []float64, on bool, m *analysis.VoiceMeta) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.add("moi", text, note)
	if m == nil {
		a.last = attempt{press: time.Now()} // written message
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

// transmit gives a message to the position listening (lock held).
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
	text = a.e.English(text)
	if !on {
		a.e.OnAir = false
		if svc := a.e.Addressed(text); svc != "" {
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
	if why != "" { // radio silence, as in real life: only the window says so
		a.log[len(a.log)-1].Lost = why
		a.heardNote, a.heardAt = why, time.Now()
		a.subtitle("", "Non reçu : "+why, 'r', 6*time.Second)
		log.Print("not received: ", why)
	}
}

// own returns the pilot without changing the callsign they use.
func (a *App) own() *model.Pilot {
	if p := a.e.Pilots["own"]; p != nil {
		return p
	}
	return a.e.Pilot("own", a.cfg.Callsign)
}

// cockpit tells whether the aircraft's radios can be read right now.
func (a *App) cockpit() bool {
	return a.cfg.Source == "dcs" && len(a.radios) > 0 && time.Since(a.radiosAt) < 5*time.Second
}

// tuned returns the frequencies you transmit on. on is false when frequency
// checking is off or impossible (lock held).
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
	return nil, false // radios unknown: every position hears
}

// keyRadio returns the frequencies of a key. radio is the radio's number, or 0 for
// Ogma's keys, which transmit on all of them. why explains why nobody can hear
// (lock held).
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
	if len(a.e.Listeners(l)) == 0 {
		why = a.e.Deaf(l)
		if c := &a.e.Push; c.Ch > 0 && a.e.Now().Sub(c.At) < 3*time.Minute {
			why += fmt.Sprintf(" : le canal %d devait donner %s. Reviens sur la fréquence d'avant et dis « wrong preset, say frequency »", c.Ch, model.FreqWords(c.Mhz))
		} else {
			why += a.deafHelp(l)
		}
	}
	return
}

// logRadios writes the radios to the log when they change.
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
		log.Print("radios: ", s)
	}
}

// Profile returns the SRS profile that applies to the aircraft (lock held).
func (a *App) srsProfile() *srs.Profile {
	if !a.cfg.SrsKeys {
		return nil
	}
	plane := a.plane
	if a.cfg.Source != "dcs" {
		plane = ""
	}
	return srs.ProfileFor(a.srs, plane)
}

// watchSRS reads the SRS settings again when they change.
func (a *App) watchSRS() {
	var seen time.Time
	was := ""
	for ; ; time.Sleep(3 * time.Second) {
		for _, d := range desktop.SrsDirs() {
			t := srs.Stamp(d)
			if t.IsZero() {
				continue
			}
			if d != was || !t.Equal(seen) {
				if l := srs.Load(d); l != nil {
					was, seen = d, t
					a.mu.Lock()
					a.srs, a.srsDir, a.srsPort = l, d, srs.PortIn(d)
					a.mu.Unlock()
					for _, p := range l {
						for _, b := range p.Binds {
							log.Printf("SRS, profile %s, radio %d: %s", p.Name, b.Radio, b.Label())
						}
					}
				}
			}
			break
		}
	}
}

// reaches tells whether a message from a position gets to your headset.
func (a *App) reaches(p *model.Pilot) bool {
	tuned, on := a.tuned()
	if !on || p.Svc == "" {
		return true
	}
	for _, h := range a.e.Listeners(tuned) {
		if h.F == a.e.F && h.Svc == p.Svc && (h.Zone == nil || h.Zone == a.e.Zone(p)) {
			return true
		}
	}
	return false
}

// ---- Loops ------------------------------------------------------------------

// put stores the position of an aircraft or a ship (lock held).
func (a *App) put(o traffic.Obs, now time.Time, ship bool) {
	if ship {
		a.e.Tr.PutShip(o, now)
	} else {
		a.e.Tr.Put(o, now)
	}
	if a.sh != nil {
		a.sh.put(o, now, ship)
	}
}

func (a *App) onExport(m dcs.ExportMsg) {
	if a.onOverlay(m) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	a.lastDCS = now
	if !a.dcsLive {
		// First data since startup or a dropout: DCS takes over from the simulator. Going
		// back to the simulator by hand remains possible afterwards.
		a.dcsLive = true
		if a.paused {
			a.paused = false // just resuming: the session continues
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
			a.radios, a.radiosAt, a.luaRadios, a.radioSrc = srs.CockpitRadios(m.Type, a.raw), now, now, "DCS"
		}
		a.logRadios()
		me := traffic.Obs{ID: m.ID, Side: m.Side, Type: m.Type, Pilot: m.Pilot, Lat: m.Lat, Lon: m.Lon, AltM: m.Alt, AGLm: max(m.AGL, 0)}
		a.e.Tr.SetOwn(me, now)
		a.ownID = m.ID
		if a.sh != nil {
			me.ID = "x" + m.ID
			a.sh.put(me, now, false)
		}
		// The exported wind is the one at the aircraft: it is only used at low altitude.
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
		l, _ := m.Objects()
		a.fire.Targets = l
	case "w":
		a.lastWorld, a.worldOK = now, m.OK != nil && *m.OK
		l, ships := m.Objects()
		for _, o := range ships {
			a.put(o, now, true)
		}
		if now.Sub(a.lastTac) < 5*time.Second {
			return // Tacview takes priority: avoids duplicates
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
		addr, pw, auto = dcs.LocalTacview, "", true
	}
	stop := make(chan struct{})
	a.tacStop = stop
	go dcs.RunTacview(addr, pw, stop, func(l, ships []traffic.Obs, author string) {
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
			if s != "connexion…" && s != a.tacLogged { // a failure repeated every 3 s is only logged once
				a.tacLogged = s
				log.Print("Tacview: ", s)
			}
		}
	})
}

// localTac tells whether the local Tacview stream is useful (lock held): the Ogma
// link is silent and your aircraft is in the stream. It then takes over from the
// simulator, once per connection.
func (a *App) localTac(l []traffic.Obs, author string) bool {
	if a.dcsLive {
		return false
	}
	name := a.cfg.Pilot
	if name == "" {
		name = author
	}
	if name == "" || !slices.ContainsFunc(l, func(o traffic.Obs) bool { return strings.EqualFold(o.Pilot, name) }) {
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

// setPlayer keeps the player's name, accepted as a callsign.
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

// teach updates the prompted phrase, in the window and in the game.
func (a *App) teach(now time.Time) {
	h := model.Hint{}
	if a.cfg.School {
		h = a.e.Coach.Hint(a.own())
	}
	if h.Why != a.hint.Why {
		a.hintAt = now
	}
	a.hint = h
	// In the game: once per step, after the ATC message.
	if h.Say != "" && !a.hintAt.IsZero() && now.Sub(a.hintAt) > time.Second && a.rxSvc == "" && len(a.speech) == 0 && !a.talking {
		a.hintAt = time.Time{}
		a.subtitle("", a.subTr("À dire : "+h.Say), 'g', 9*time.Second)
	}
}

// readTime is the time it takes to read a message.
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
			if a.cfg.Source == "dcs" && a.cfg.Field == "" && a.e.Vectors.Follow() {
				a.cfg.Runway = ""
			}
			a.fieldChanged()
			a.teach(now)
			a.lookTick(now)
			a.panelTick(now)
			a.loadTick(now)
			a.controlTick(now)
			a.coachTick(a.e.Tr.Own, now)
			if en, fr := a.e.Transition(a.own()); en != "" && a.remindsTransition() {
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

// watchDCS checks whether the game is running and the link is installed.
func (a *App) watchDCS() {
	for {
		run, hook := desktop.DcsRunning(), false
		for _, d := range dcs.DcsProfiles() {
			hook = hook || dcs.HookInstalled(d)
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

// dcsState summarises the link: indicator colour, state and explanation.
func (a *App) dcsState() (color, text, help string) {
	switch {
	case a.dcsLive && a.ownDenied:
		if ok, known := a.rights.OwnOK(time.Now()); known && !ok {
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
		voice, mood := a.e.Banter.VoiceOf(s.p), a.e.Persona(s.p).Speed
		a.mu.Unlock()
		if syn == nil || !ok {
			continue
		}
		if m := s.from; m != nil {
			voice, mood = m.Voice, m.Mood
		}
		if s.p == nil && s.from == nil && french.IsFrench(s.text) { // guide phrase
			voice = -2
		}
		if s.by != "" {
			voice, mood = crewVoice(s.by, french.IsFrench(s.text) && syn.HasFrench()), 1.05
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
		if s.p != nil && c.Radio && a.e.Range && a.e.OnAir {
			q = a.e.Signal(s.p.Svc)
		}
		a.mu.Unlock()
		err := desktop.PlayPCM(c.Out, desk.Weaken(desktop.Radio(pcm, max(rate, 1), c.Volume, c.Radio), rate, q, c.Volume), rate, func() bool {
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
		// The readback delay starts at the end of the message.
		if s.p != nil {
			s.p.LastAt = time.Now()
			if s.epoch == a.epoch {
				a.spoke(s.p)
			}
		} else if s.mine && s.epoch == a.epoch {
			a.spoke(a.own())
		}
		a.mu.Unlock()
	}
}

// listen plays a phrase from the guide, spoken like a pilot.
func (a *App) listen(text string) error {
	a.mu.Lock()
	ok, epoch := a.syn != nil, a.epoch
	mute := ok && !a.syn.HasFrench() && french.IsFrench(text)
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
	last := 1 // last radio selected by an SRS key
	var tuned []float64
	var check, over bool
	var press time.Time
	for range time.Tick(15 * time.Millisecond) {
		a.mu.Lock()
		k, j, m, cap, rec, prof := a.cfg.PTT, a.cfg.JoyPTT, a.mic, a.capture != "" || a.calibRec > 0 || !a.alone(), a.rec, a.srsProfile()
		a.mu.Unlock()
		if cap || m == nil {
			continue
		}
		radio, on := prof.Keyed(srs.Down)
		if radio > 0 {
			last = radio
		}
		if on && radio == 0 {
			radio = last
		}
		if !on && (desktop.Pressed(k) || desktop.Pressed(j)) {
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
			} else { // nobody listening: nothing is recorded
				a.last = attempt{press: time.Now(), why: why}
				a.heardNote, a.heardAt = why, time.Now()
				a.subtitle("", "Non reçu : "+why, 'r', 6*time.Second)
				log.Print("transmission with no recipient: ", why)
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
		time.Sleep(120 * time.Millisecond) // end of the last word
		pcm := m.Stop()
		if len(pcm) < desktop.MicRate*7/10 || rec == nil {
			a.mu.Lock()
			a.last.short = rec != nil
			a.mu.Unlock()
			continue
		}
		meta := analysis.MeasureVoice(pcm, desktop.MicRate, press)
		meta.Over = over
		go func(l []float64, on bool) {
			t := time.Now()
			text := strings.TrimSpace(rec.Transcribe(pcm, desktop.MicRate))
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
				note += " · " + station.Mhz(l)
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
	m, err := desktop.OpenMic(name)
	a.mu.Lock()
	if a.micErr = ""; err != nil {
		a.micErr = err.Error()
	} else {
		a.mic = m
	}
	a.mu.Unlock()
}

// frenchOn: French waits for its voice, except when Ogma only writes (lock held).
func (a *App) frenchOn() bool {
	return a.cfg.Lang == "fr" && (a.syn == nil || a.syn.HasFrench() && a.recName == "francais")
}

// voices downloads if asked to, then loads the models.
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
		tune = voice.Tune{}
	}
	same = a.recName == model && a.recTune == tune
	a.mu.Unlock()
	set := func(s string) { a.mu.Lock(); a.voiceOK = s; a.mu.Unlock() }
	defer func() { a.mu.Lock(); a.busy, a.dl = false, nil; a.mu.Unlock() }()
	need := voice.VoicePacks(model)
	var total, base int64
	for _, k := range need {
		if !voice.Packs[k].Ready(a.dir) {
			total += voice.Packs[k].Size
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
		p := voice.Packs[k]
		if p.Ready(a.dir) {
			continue
		}
		p = p.Current(k)
		set("téléchargement")
		err := p.Fetch(a.dir, func(n int64, step string) {
			a.mu.Lock()
			a.dl = map[string]any{"done": base + n, "total": total, "step": step}
			a.mu.Unlock()
		})
		if err == voice.ErrReplaced && k == "precis" {
			log.Print("models: \"Accurate\" replaced online, switching to \"Light\"")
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
			log.Print("models: ", err)
			return
		}
		base += p.Size
	}
	set("chargement")
	if err := voice.LoadSherpa(voice.Packs["lib"].Path(a.dir)); err != nil {
		set("erreur : " + err.Error())
		return
	}
	if !haveSyn {
		s, err := voice.NewSynth(voice.Packs["tts"].Path(a.dir), min(threads, 2))
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.mu.Lock()
		a.syn = s
		a.mu.Unlock()
	}
	if fr && !a.syn.HasFrench() {
		s, err := voice.NewSynth(voice.Packs["voix-fr"].Path(a.dir), min(threads, 2))
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.mu.Lock()
		a.syn.AddFrench(s)
		a.mu.Unlock()
	}
	if !same {
		blank := voice.BenchBlank
		if tune.Model != "" {
			blank = float32(tune.Blank)
		}
		r, err := voice.NewTuned(voice.Packs[model].Path(a.dir), threads, blank)
		if err != nil {
			set("erreur : " + err.Error())
			return
		}
		a.mu.Lock()
		old := a.rec
		r.Tune = tune
		a.rec, a.recName, a.recTune = r, model, tune
		a.rec.Expect(a.e.Words())
		a.mu.Unlock()
		if old != nil {
			old.Retire()
		}
	}
	a.mu.Lock()
	a.e.French = a.frenchOn()
	phrase.UsPoint.Store(a.e.Us())
	a.mu.Unlock()
	set("prête")
}

// exit is replaced by the tray icon, which must disappear cleanly.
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

func toPoint(t *traffic.Track, name string) point {
	return point{t.Pos.X / geo.Nm, t.Pos.Y / geo.Nm, phrase.Round(t.AltFt, 10), int(t.GS), t.Trk, name}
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
		if model.ReCarrier.MatchString(t.Type) {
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
	return map[string]any{"version": online.Version, "log": l, "last": a.n, "traffic": tr, "ships": ships, "own": own, "dcs": dcs, "dcsColor": color, "dcsHelp": help, "hooked": a.hooked, "sees": a.e.Tr.SeesOthers, "tacview": a.tacStatus,
		"online": a.onlineView(), "phone": a.phoneView(), "check": a.checkView(), "copilot": a.cfg.Copilot, "awacs": a.e.SideName(station.Awacs), "mission": a.missionView(), "subs": a.overlayText(), "ia": a.iaText(), "hint": a.hint, "zones": a.zoneView(), "ex": a.exerciseView(), "path": a.pathView(), "shared": a.sharedView(), "voice": a.voiceOK, "dl": a.dl, "mic": a.micErr, "level": lvl, "talking": a.talking, "ptt": a.pttName, "joy": a.joyName, "joys": desktop.Joys.Names(), "capture": a.capture, "phase": p.Phase, "rwy": p.Rwy,
		"tac": a.tacView(), "shut": a.e.ShutView(), "arr": arr, "dep": dep, "wind": model.Trim(a.e.WindText()), "qnh": model.Trim(a.e.QnhText()), "trans": a.e.TransView(), "rights": a.rightsView(time.Now()), "wx": model.Trim(a.e.WxText()), "source": a.cfg.Source, "field": fieldView(a.e, a.e.F, p), "look": a.lookView(), "radio": a.radioView(), "defects": len(a.defects), "learned": nlu.Learned.Count(), "diag": a.diagnose(time.Now())}
}

// radioView describes what your radio hears and transmits, for the interface.
func (a *App) radioView() map[string]any {
	tuned, on := a.tuned()
	svcs := []string{}
	if on {
		for _, h := range a.e.Listeners(tuned) {
			svcs = append(svcs, a.e.HeardName(h))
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
		Heard string `json:"heard"` // station listening
		Key   string `json:"key"`
		Dev   int    `json:"dev"`
		Rx    bool   `json:"rx"`
		State string `json:"state"`
	}
	list, srs := []rv{}, a.srsProfile()
	if a.cockpit() {
		for i, r := range a.radios {
			v := rv{Name: r.Name, Freq: fmt.Sprintf("%.3f", r.MHz), Key: srs.KeyFor(i + 1), Dev: r.Dev, State: "allumée"}
			switch {
			case r.None:
				v.Freq, v.State = "hors ATC", "non lue"
			case !r.On:
				v.State = "éteinte"
			default:
				var l []string
				for _, h := range a.e.Listeners([]float64{r.MHz}) {
					l = append(l, a.e.HeardName(h))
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
				keys = append(keys, b.Label())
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
	return map[string]any{"tx": a.txRadio, "planeName": traffic.PlaneName(plane), "src": src, "why": why, "age": age, "link": a.linkV, "raw": raw, "on": on, "cockpit": a.cockpit(), "tuned": station.Mhz(tuned), "heardBy": svcs, "note": note, "player": name, "plane": plane, "radios": list, "presets": a.e.ChannelList(), "presetSrc": a.presets.Src, "srs": len(a.srs) > 0, "profile": prof, "keys": keys}
}

// fieldChanged announces a change of airfield (lock held).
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
	a.add("info", fmt.Sprintf("Terrain : %s (%s). Sol %s, tour %s, approche %s.%s", f.Name, f.Map, f.FreqText(station.Ground), f.FreqText(station.Tower), f.FreqText(station.Approach), geo.RouteInfo(f)), "")
}

// fieldView describes the active airfield for the interface map. pathView is the
// route given by ATC: taxi route on the ground or heading in flight.
func (a *App) pathView() map[string]any {
	e := a.e
	p, o := e.Pilots["own"], e.Tr.Own
	l := [][2]float64{}
	at := func(v geo.Vec) { l = append(l, [2]float64{v.X / geo.Nm, v.Y / geo.Nm}) }
	if p != nil && o != nil {
		switch {
		case o.Ground && p.Hold != nil && p.Phase == model.PhTaxi:
			for _, v := range p.Hold.Path {
				at(v)
			}
		case !o.Ground && p.Vector && p.VecHdg >= 0:
			at(o.Pos)
			at(o.Pos.Add(geo.DirVec(p.VecHdg).Mul(10 * geo.Nm)))
		case !o.Ground && e.F.Point(p.Via) != nil:
			at(o.Pos)
			at(e.F.Point(p.Via).Pos)
		}
	}
	near := []map[string]any{}
	for _, f := range geo.Fields {
		if f.Map == e.F.Map && f != e.F.Main() {
			if v := e.FieldPos(f); v.Len() < 200*geo.Nm {
				near = append(near, map[string]any{"name": f.Name, "x": v.X / geo.Nm, "y": v.Y / geo.Nm})
			}
		}
	}
	return map[string]any{"l": l, "fields": near}
}

// lookField shows another airfield without touching the one ATC follows.
func (a *App) lookField(id string) map[string]any {
	m, n, _ := strings.Cut(id, "|")
	f := geo.FieldNamed(m, n)
	if f == nil {
		return map[string]any{"error": "terrain inconnu"}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.e
	if f != e.F {
		e = atc.New(f)
	}
	v := fieldView(e, f, &model.Pilot{})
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

func fieldView(e *atc.Engine, f *geo.Airfield, p *model.Pilot) map[string]any {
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
		pts = append(pts, pt{x.Name, x.Pos.X / geo.Nm, x.Pos.Y / geo.Nm, r, x.Key == p.Via})
	}
	end := geo.DirVec(f.Course).Mul(f.Length / geo.Nm)
	arr := 1.0
	if f.ArrCalm == f.RwyB {
		arr = -1
	}
	freqs := []map[string]any{{"svc": station.Ground, "l": f.Freqs(station.Ground)}, {"svc": station.Tower, "l": f.Freqs(station.Tower)}, {"svc": station.Approach, "l": f.Freqs(station.Approach)}, {"svc": "atis", "l": f.AtisFreqs()}}
	if z := geo.ZoneOf[f]; !z.Old {
		freqs = append(freqs, map[string]any{"svc": station.Civil, "l": z.FreqC, "n": z.Civ}, map[string]any{"svc": station.Military, "l": e.ZoneFreqs(z, station.Military), "n": z.Mil})
	}
	if s := geo.SideFreqs[f.Map]; s != nil {
		for _, svc := range append(slices.Clip(station.Sides), station.Guard) {
			freqs = append(freqs, map[string]any{"svc": svc, "l": e.StationFreqs(svc), "n": e.SideName(svc)})
		}
	}
	return map[string]any{"map": f.Map, "name": f.Name, "nav": f.NavText(), "freqs": freqs, "elev": f.ElevFt, "rwys": f.RunwayNames(), "rwy": [2]float64{end.X, end.Y}, "ils": arr, "points": pts}
}

const voicesKept = 60

// keepVoice keeps the last microphone messages on this PC, if the option is ticked.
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
	os.WriteFile(filepath.Join(d, n+".wav"), voice.Wav(pcm, desktop.MicRate), 0o644)
	os.WriteFile(filepath.Join(d, n+".txt"), []byte(text), 0o644)
	l, _ := filepath.Glob(filepath.Join(d, "*.wav"))
	for i := 0; i < len(l)-voicesKept; i++ { // Glob sorts by name, hence by date
		os.Remove(l[i])
		os.Remove(strings.TrimSuffix(l[i], ".wav") + ".txt")
	}
}

func (a *App) setup() map[string]any {
	in, out := desktop.AudioDevices()
	prof := []map[string]any{}
	for _, d := range dcs.DcsProfiles() {
		prof = append(prof, map[string]any{"path": d, "ok": dcs.HookInstalled(d)})
	}
	size := map[string]int64{}
	for _, m := range []string{"precis", "leger", "francais"} {
		for _, k := range voice.VoicePacks(m) {
			if !voice.Packs[k].Ready(a.dir) {
				size[m] += voice.Packs[k].Size
			}
		}
	}
	type item struct {
		Map  string `json:"map"`
		Name string `json:"name"`
	}
	var list []item
	for _, f := range geo.Fields {
		list = append(list, item{f.Map, f.Name})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return map[string]any{"config": a.cfg, "in": in, "out": out, "profiles": prof, "download": size, "fields": list, "dir": a.dir}
}

// under runs f under the lock, and releases it even if f panics: net/http recovers
// from a page's panics, and a lock never released would freeze all of Ogma.
func (a *App) under(f func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f()
}

// locked reads a value under the lock, with the same guarantee.
func locked[T any](a *App, f func() T) (v T) {
	a.under(func() { v = f() })
	return
}

// setConfig applies the settings received from the window and returns the old and new ones.
func (a *App) setConfig(raw []byte) (old, n Config, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	old = a.cfg
	a.cfg.Boards = slices.Clone(old.Boards) // copies of the settings are read without the lock
	if err := json.Unmarshal(raw, &a.cfg); err != nil {
		a.cfg = old
		return old, old, err
	}
	a.cfg.Tune, a.cfg.Auth = old.Tune, old.Auth // set on their own pages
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
			a.sim = sim.New(a.e.F)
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
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.clearDefects()
	case "controle":
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.controlCmd(c.Arg)
	case "vu":
		a.under(a.markSeen)
	case "check":
		a.under(func() { a.checkCmd(c.Arg) })
	case "mission-stop":
		a.under(func() { a.e.Tasks.Mission = nil })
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
			scan := desktop.ScanKey
			if c.Arg == "joy" {
				scan = desktop.ScanJoy
			}
			p, ok := scan(time.Now().Add(10 * time.Second))
			for ok && desktop.Pressed(p) {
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
			a.cfg.JoyPTT = desktop.PTT{}
		} else {
			a.cfg.PTT = desktop.PTT{}
		}
		a.apply()
		a.save()
	case "installall":
		l := dcs.DcsProfiles()
		if len(l) == 0 {
			return fmt.Errorf("aucun profil DCS trouvé dans Parties enregistrées")
		}
		for _, d := range l {
			if err := dcs.InstallHook(d); err != nil {
				return err
			}
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.setWithDCS()
	case "install", "uninstall":
		for _, d := range dcs.DcsProfiles() {
			if d == c.Arg {
				if c.Cmd == "install" {
					if err := dcs.InstallHook(d); err != nil {
						return err
					}
					a.mu.Lock()
					defer a.mu.Unlock()
					return a.setWithDCS()
				}
				return dcs.UninstallHook(d)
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
			a.cfg.Tune, a.tuneText = voice.Tune{}, "Réglage normal repris."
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
		var n model.Auth
		if err := json.Unmarshal(c.Config, &n); err != nil {
			return err
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.setAuth(n)
	case "codes-nouveaux":
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.setAuth(tactical.NewAuth(a.cfg.Auth))
	case "codes-planche":
		return a.writeAuthBoard()
	case "raid":
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.raidCmd(c.Arg)
	case "piste":
		a.mu.Lock()
		defer a.mu.Unlock()
		a.e.ToggleRwy()
	case "kneeboard":
		return a.writeBoards(c.Arg)
	case "kneeboard-zero":
		return a.clearBoards(c.Arg == "codes")
	case "vols-zero":
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.clearFlights()
	case "carnet-zero":
		a.mu.Lock()
		defer a.mu.Unlock()
		a.lb.L = nil
		a.lb.Save()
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
	// Only Ogma's own page may talk to the program.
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
		a.inUI(w, assets.Radios, "", false)
	}))
	mux.HandleFunc("GET /api/radios", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, a.radioView))
	}))
	mux.HandleFunc("GET /logo.svg", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(assets.Logo)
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
		a.under(func() { n, fr = a.e.SideName(station.Awacs), a.uiLang() == "fr" })
		b := assets.Guide
		if fr {
			b = bytes.ReplaceAll(b, []byte("Magic"), []byte(n))
		}
		a.inUI(w, b, n, false)
	}))
	mux.HandleFunc("GET /calibrage", page(assets.Calibration))
	mux.HandleFunc("GET /api/calib", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, a.calibView))
	}))
	mux.HandleFunc("GET /codes", page(assets.Codes))
	mux.HandleFunc("GET /api/codes", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, a.authView))
	}))
	mux.HandleFunc("GET /debrief", page(assets.Debrief))
	mux.HandleFunc("GET /rejeu", page(assets.Replay))
	mux.HandleFunc("GET /controle", page(assets.Control))
	mux.HandleFunc("GET /mission", page(assets.MissionBuilder))
	mux.HandleFunc("GET /api/mission/choix", guard(func(w http.ResponseWriter, r *http.Request) { js(w, mission.CreateLists()) }))
	mux.HandleFunc("GET /api/mission/meteo", guard(func(w http.ResponseWriter, r *http.Request) {
		m, n := r.FormValue("map"), r.FormValue("field")
		i := slices.IndexFunc(geo.Fields, func(f *geo.Airfield) bool { return f.Map == m && f.Name == n })
		if i < 0 {
			js(w, map[string]string{"error": "Aérodrome inconnu."})
			return
		}
		x, err := mission.FetchWx(r.Context(), geo.Fields[i])
		if err != nil {
			js(w, map[string]string{"error": "Météo réelle indisponible : " + err.Error() + ". Tes réglages n'ont pas changé."})
			return
		}
		js(w, x)
	}))
	mux.HandleFunc("POST /api/mission", guard(func(w http.ResponseWriter, r *http.Request) {
		var q mission.Ask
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
		f := locked(a, func() mission.Made { return a.miz })
		if f.B == nil {
			http.Error(w, "aucune mission", 404)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
		w.Write(f.B)
	}))
	mux.HandleFunc("GET /plan", guard(func(w http.ResponseWriter, r *http.Request) {
		a.inUI(w, a.planPage(true), "", false)
	}))
	mux.HandleFunc("GET /api/plan/formulaire", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="Ogma-flight-plan.html"`)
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
	mux.HandleFunc("GET /campagne", page(assets.Campaign))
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
	mux.HandleFunc("GET /escadrille", page(assets.Squad))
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
	mux.HandleFunc("GET /partage", page(assets.Share))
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
		w.Header().Set("Content-Disposition", `attachment; filename="Ogma-settings.json"`)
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
		js(w, locked(a, func() any { return a.book.View() }))
	}))
	mux.HandleFunc("GET /api/carnet", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, func() any { return a.lb.View(time.Now()) }))
	}))
	mux.HandleFunc("GET /api/qr", guard(func(w http.ResponseWriter, r *http.Request) {
		u := locked(a, a.phoneURL)
		w.Header().Set("Content-Type", "image/png")
		w.Write(qrPNG(u))
	}))
	mux.HandleFunc("GET /licences", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(assets.Licenses)
	}))
	mux.HandleFunc("GET /api/state", guard(func(w http.ResponseWriter, r *http.Request) {
		n := 0
		fmt.Sscan(r.URL.Query().Get("since"), &n)
		js(w, a.state(n))
	}))
	mux.HandleFunc("GET /api/nouveautes", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, locked(a, a.news))
	}))
	mux.HandleFunc("GET /api/planches", guard(func(w http.ResponseWriter, r *http.Request) { js(w, dcs.BoardsView()) }))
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

// Main runs Ogma; news is the changelog shown in the window after an update.
func Main(version, news string) {
	online.Version, changelog = version, news
	noWin := flag.Bool("sans-fenetre", false, "do not open the window")
	dir := flag.String("donnees", desktop.DataDir(), "data folder")
	after := flag.Bool("apres-maj", false, "restart after an update")
	quiet := flag.Bool("avec-dcs", false, "started by DCS: no window")
	redo := flag.Bool("rejouer", false, "replay the recorded flights with this version, then exit")
	flag.Parse()
	if *redo {
		log.SetOutput(io.Discard)
		rerunAll(*dir, "")
		return
	}
	url := "http://" + uiAddr + "/"
	l, err := net.Listen("tcp4", uiAddr)
	for i := 0; err != nil && *after && i < 40; i++ { // the old version is closing
		time.Sleep(250 * time.Millisecond)
		l, err = net.Listen("tcp4", uiAddr)
	}
	if err != nil && *quiet {
		return
	}
	if err != nil {
		// Ogma is probably already running: ask it to show its window.
		c := http.Client{Timeout: 3 * time.Second}
		if r, e := c.Post(url+"api/cmd", "application/json", strings.NewReader(`{"cmd":"show"}`)); e == nil && r.StatusCode == 200 {
			return
		}
		desktop.FatalBox("Le port local 47810 est déjà utilisé par un autre programme.")
		return
	}
	// Update dropped in while Ogma was closed.
	if !*after && desktop.UpdateReady() {
		l.Close()
		if desktop.ApplyUpdate() == nil {
			return
		}
		if l, err = net.Listen("tcp4", uiAddr); err != nil {
			return
		}
	}
	go desktop.CleanUpdate()
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		desktop.FatalBox("Dossier de données inaccessible : " + err.Error())
		return
	}
	if f, err := openLog(*dir); err == nil {
		log.SetOutput(lineLog{f})
	}
	log.Print("Ogma ", online.Version)
	a := newApp(*dir)
	if _, err := dcs.ListenExport(a.onExport); err != nil {
		log.Print("UDP: ", err)
		a.add("info", "Liaison avec DCS impossible : le port local 47811 n'est pas disponible. Ferme le programme qui l'utilise, puis relance Ogma.", "")
	}
	dcs.RefreshHooks(a.cfg.WithDCS)
	go a.ticks()
	go a.watchDCS()
	go a.watchReruns()
	go a.speakLoop()
	go a.atisLoop()
	go a.ambiance()
	go desktop.RunJoysticks()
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
	// Closing the window does not stop Ogma: it stays next to the clock.
	if err := runTray(a); err != nil {
		log.Print("icon: ", err)
	}
	select {}
}
