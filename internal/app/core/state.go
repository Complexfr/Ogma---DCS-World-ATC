package core

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/store"
	"ogma/internal/adapter/voice"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// State is what every part of the program shares. Mu protects it, and the engine too.
type State struct {
	Life                        *Life                               // what runs in the background
	Mode                        func() (shared, active, group bool) // Shared mode, seen from below
	Friends                     func() (mates int, lead string)     // the other Ogmas, and who controls
	Noted                       func(who, text string)              // keeps a message with the flight
	Reapply                     func()                              // applies the settings again
	Presets                     desk.PresetBook
	Mu                          sync.Mutex
	Dir                         string
	Cfg                         Config
	E                           *atc.Engine
	Sim                         *sim.Sim
	Log                         []Entry
	N                           int
	Speech                      chan Speech
	Mic                         Microphone
	MicErr                      string
	VoiceOK                     string // "absente", "téléchargement", "chargement", "prête", or an error
	Busy                        bool
	Dl                          map[string]any
	Rec                         Recogniser
	Syn                         Speaker
	RecName                     string
	Talking                     bool
	CalibRec                    int    // calibration phrase being read, starting at 1
	TxRadio                     int    // radio transmitting, 0: all, -1: none
	RxSvc                       string // ATC position currently talking
	OwnID                       string // ID of the player's aircraft in DCS
	LastOwn, LastWorld          time.Time
	Export                      dcs.Rights
	WorldOK, OwnDenied          bool
	Paused                      bool   // DCS is running but no longer sends anything
	Player                      string // player name read from DCS or Tacview
	Plane                       string // aircraft type reported by DCS
	Missed                      time.Time
	Last                        Attempt // your last transmission, for diagnostics
	DcsLive, DcsRunning, Hooked bool
	TacLive                     bool // position received from this PC's Tacview
	GroundWind                  bool // surface wind given by the mission
	LastTac                     time.Time
	Epoch                       int
}

// "Why doesn't ATC answer" diagnosis: Ogma follows your last transmission from the
// microphone to the answer, and checks every step. The first failure found is the
// most likely cause.

// Attempt is your last transmission (App lock).
type Attempt struct {
	Press  time.Time // key pressed
	Why    string    // nobody was listening, or message not received
	Short  bool      // key released too soon
	Empty  bool      // nothing recognised
	Weak   bool      // almost no sound
	Heard  string    // recognised text
	Missed bool      // recognised, but not understood
	Answer time.Time // ATC answered
}

// Follower tells whether a friend's Ogma controls for us (lock held).
func (a *State) Follower() bool { _, _, group := a.Mode(); return group && a.Standby() }

// Alone tells whether sound and microphone go through this PC, and not through SRS (lock held).
func (a *State) Alone() bool { shared, _, group := a.Mode(); return !shared || group }

// Grouped tells whether friends share this ATC, each with their own Ogma (lock held).
func (a *State) Grouped() bool { _, _, group := a.Mode(); return group }

// Standby tells whether another Ogma controls in our place (lock held).
func (a *State) Standby() bool { shared, active, _ := a.Mode(); return shared && !active }

// AirBusy tells whether something is heard or said on the radio, or Ogma is closing (lock held).
func (a *State) AirBusy() bool {
	return a.Life.Over() || a.RxSvc != "" || len(a.Speech) > 0 || a.Talking || a.CalibRec > 0
}

var UiAddr = config.Local(config.Ports.Window)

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

type Entry struct {
	N    int    `json:"n"`
	Who  string `json:"who"` // "atc", "moi", "info"
	Text string `json:"text"`
	Time string `json:"time"`
	Note string `json:"note,omitempty"`
	Lost string `json:"lost,omitempty"` // message nobody heard

	Score int      `json:"score,omitempty"` // phraseology score out of 10
	Tips  []string `json:"tips,omitempty"`
}

type Speech struct {
	P     *model.Pilot
	Who   string // station talking, for the subtitles
	Text  string
	Epoch int
	By    string        // crew member, not ATC
	Radio bool          // transmitted on the radio by the copilot
	From  *srs.GroupMsg // said by a friend's Ogma
	Mine  bool
}

func Defaults() Config {
	return Config{Callsign: "Colt 1-1", RealFreq: true, SrsKeys: true, Source: "sim", PTT: desktop.PTT{Key: 0x13}, Volume: 0.8, Radio: true, Chatter: true, Often: 20, Moods: true, Range: true, Coach: true, Slips: true, Transit: true, Relief: true, Slots: true, Panel: "Ctrl+Shift+o", Missions: true, Presets: true, Areas: true, Learn: true, Common: true, Updates: true, Model: "precis", UI: "en", Speed: 1.1, Subs: "haut", SrsAddr: config.Local(config.Ports.Srs), SubsSize: "moyen", SubsMe: true, Threads: min(4, max(2, runtime.NumCPU()/3))}
}

func (a *State) Save() {
	b, _ := json.MarshalIndent(a.Cfg, "", "  ")
	if err := store.ReplaceFile(filepath.Join(a.Dir, "config.json"), b); err != nil {
		log.Print("config: ", err)
	}
}

func (a *State) Add(who, text, note string) {
	a.Noted(who, text)
	a.LogLine(who, text, note)
}

func (a *State) LogLine(who, text, note string) {
	a.N++
	a.Log = append(a.Log, Entry{N: a.N, Who: who, Text: text, Time: time.Now().Format("15:04:05"), Note: note})
	if len(a.Log) > 300 {
		a.Log = a.Log[len(a.Log)-300:]
	}
	log.Printf("%s : %s %s", who, text, note)
}

// Own returns the pilot without changing the callsign they use.
func (a *State) Own() *model.Pilot {
	if p := a.E.Pilots["own"]; p != nil {
		return p
	}
	return a.E.Pilot("own", a.Cfg.Callsign)
}

// ReadTime is the time it takes to read a message.
func ReadTime(s string) time.Duration {
	return config.Subtitles.Extra + time.Duration(len(s))*70*time.Millisecond
}

// FrenchOn: French waits for its voice, except when Ogma only writes (lock held).
func (a *State) FrenchOn() bool {
	return a.Cfg.Lang == "fr" && (a.Syn == nil || a.Syn.HasFrench() && a.RecName == "francais")
}

// Exit closes Ogma; Main says how.
var Exit = func() { os.Exit(0) }

// ---- Interface ----------------------------------------------------------------

type Point struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Alt  int     `json:"alt"`
	GS   int     `json:"gs"`
	Trk  float64 `json:"trk"`
	Name string  `json:"name"`
}

func ToPoint(t *traffic.Track, name string) Point {
	return Point{t.Pos.X / geo.Nm, t.Pos.Y / geo.Nm, phrase.Round(t.AltFt, 10), int(t.GS), t.Trk, name}
}

func FieldView(e *atc.Engine, f *geo.Airfield, p *model.Pilot) map[string]any {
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
		freqs = append(freqs, map[string]any{"svc": station.Civil, "l": z.FreqC, "n": z.Civil}, map[string]any{"svc": station.Military, "l": e.ZoneFreqs(z, station.Military), "n": z.Military}, map[string]any{"svc": station.Info, "l": z.FreqI, "n": z.Info})
	}
	freqs = append(freqs, map[string]any{"svc": station.Auto, "l": geo.ZoneOf[f].FreqA})
	for _, s := range geo.Sectors() {
		if s.Map == f.Map && s.Zone != nil {
			freqs = append(freqs, map[string]any{"svc": s.Kind, "l": s.Freqs, "n": s.Zone.Station(s.Kind)})
		}
	}
	if s := geo.SideFreqs[f.Map]; s != nil {
		for _, svc := range append(slices.Clip(station.Sides), station.Guard) {
			freqs = append(freqs, map[string]any{"svc": svc, "l": e.StationFreqs(svc), "n": e.SideName(svc)})
		}
	}
	return map[string]any{"map": f.Map, "name": f.Name, "nav": f.NavText(), "freqs": freqs, "route": routeView(e, f), "elev": f.ElevFt, "rwys": f.RunwayNames(), "rwy": [2]float64{end.X, end.Y}, "ils": arr, "points": pts}
}

// routeView lists the frequencies that are common to the whole map: the controls, the flight information and
// the self-announce of each country, the one of the airfield first, then the zones of the player.
func routeView(e *atc.Engine, f *geo.Airfield) []map[string]any {
	home := geo.ZoneOf[f]
	here, far := []map[string]any{}, []map[string]any{}
	for _, z := range geo.Zones {
		if z.Map != f.Map {
			continue
		}
		v := []map[string]any{}
		if !z.Old {
			for _, svc := range []string{station.Civil, station.Info, station.Military} {
				v = append(v, map[string]any{"svc": svc, "n": z.Station(svc), "l": e.ZoneFreqs(z, svc)})
			}
		}
		v = append(v, map[string]any{"svc": station.Auto, "l": z.FreqA})
		if c := (map[string]any{"land": z.Name, "here": z == home, "l": v}); z == home {
			here = append(here, c)
		} else {
			far = append(far, c)
		}
	}
	mine := []map[string]any{}
	for _, s := range geo.Sectors() {
		if s.Map == f.Map && s.Zone != nil {
			mine = append(mine, map[string]any{"svc": s.Kind, "n": s.Zone.Station(s.Kind), "l": s.Freqs})
		}
	}
	if len(mine) > 0 {
		far = append(far, map[string]any{"land": "", "here": false, "l": mine})
	}
	return append(here, far...)
}

// Under runs f under the lock, and releases it even if f panics: net/http recovers
// from a page's panics, and a lock never released would freeze all of Ogma.
func (a *State) Under(f func()) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	f()
}

// Speaks gives the voices, nil if they are not loaded, and the settings to speak with.
func (a *State) Speaks() (Speaker, Config) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	return a.Syn, a.Cfg
}

// Locked reads a value under the lock, with the same guarantee.
func Locked[T any](a *State, f func() T) (v T) {
	a.Under(func() { v = f() })
	return
}

// What the program asks of the voice and of the microphone. The packages voice and
// desktop provide it; a test may provide something else.
type (
	Recogniser interface {
		Expect(words []string)                     // words to favour
		Expected() string                          // the same, as given to the model
		Transcribe(pcm []float32, rate int) string // with the tuning to the player's voice
		Raw(pcm []float32, rate int) string        // without it, for the other players
		Retire()                                   // frees it once nobody uses it any more
	}
	Speaker interface {
		Speak(text string, voice int, speed float32) (pcm []float32, rate int)
		HasFrench() bool
		AddFrench(*voice.Synth)
	}
	Microphone interface {
		Start()
		Stop() []float32
		Level() float64
		Close()
	}
)
