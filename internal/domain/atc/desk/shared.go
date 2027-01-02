package desk

import (
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Options are the settings of the player who runs Ogma. Every engine of the same Ogma follows
// them: they are copied in one go, so that none is forgotten.
type Options struct {
	French   bool          // civil positions in French
	InHg     bool          // inches of mercury only
	HPa      bool          // hectopascals only; otherwise both, the aircraft's own first
	Awacs    string        // AWACS callsign, empty: Magic
	Moods    bool          // controllers with varied personalities
	Slips    bool          // controller mistakes
	Relief   bool          // controller handover
	Range    bool          // realistic radio range
	Missions bool          // missions offered over the radio
	Slots    bool          // slots between players
	Surprise bool          // surprises
	Often    time.Duration // average wait between two surprises
	Auth     model.Auth    // military authentication
}

// Conditions are the weather and the time of the mission, the same for everyone. WindDir is the
// only one that depends on the airfield: see Engine.Share.
type Conditions struct {
	WindDir float64 // magnetic, where the wind comes from
	WindKt  float64
	WindOK  bool
	QNH     float64 // hPa, 0 if unknown
	Wx      model.Weather
	TOD     float64 // mission time, in seconds
	TODAt   time.Time
}

// World is what the engines of the same Ogma have in common: they all read and write the same one.
type World struct {
	Air     *AirReports // birds and weather reported by pilots
	NoFly   []model.NoFly
	Presets *PresetBook // aircraft channels, nil if unknown or option off
	Book    *model.Book // scores of the range
}

// Ports are the only ways out of the engine: it decides, the application carries out. They are
// connected once, when the engine is made, and a new session keeps them. A test replaces them with
// plain functions.
type Ports struct {
	Now   func() time.Time
	Out   func(p *model.Pilot, text string)        // ATC speaks
	Miss  func(p *model.Pilot, heard, norm string) // phrase not understood
	Grade func(p *model.Pilot, g model.Grade)      // phraseology score

	// Nil when nobody listens.
	Lost  func(p *model.Pilot)                              // out of radio range
	Teach func(p *model.Pilot, svc, norm, in string, w int) // phrase to remember
	Light func(color, mean string)                          // light signal from the tower
	Doubt func(d Doubt) bool                                // message not understood: true if Settle will be called
}

// Links depend on the mission under way: the application gives them again every second, nil when
// there are none. A new session starts without them.
type Links struct {
	Order func(verb string, args ...string)                 // orders to AI aircraft
	Camp  func(e *State, bears func(geo.Vec) string) string // campaign mission, told by the AWACS
	Human func(*traffic.Track) bool                         // a player's aircraft, never given orders
}
