// Package atc is the controller: phases, clearances, separation, AWACS, carrier.
// It decides from what it is given and speaks through Ports, without disk, network
// or window.
package atc

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Flight phases as seen by ATC.
const (
	PhNew     = "new"
	PhStart   = "startup"
	PhTaxi    = "taxi"
	PhHold    = "hold"
	PhLineup  = "lineup"
	PhTakeoff = "takeoff"
	PhDep     = "departed"
	PhInbound = "inbound"
	PhPattern = "pattern"
	PhCleared = "cleared"
	PhRollout = "rollout"
	PhLeft    = "left"
)

// Pilot is a pilot in radio contact.
type Pilot struct {
	ID, Callsign string   // Callsign: the callsign ATC uses
	Names        []string // other accepted callsigns, including the player's name
	Crew         []string // names of the other crew members
	Svc          string   // position in contact; "": a single one for everything
	Phase        string
	gaAt         time.Time // last go-around ordered
	Rwy          string    // runway of the current operation
	Kind         string    // "stop", "tg" or "low"
	Circuits     bool
	Slot         *slot // reserved departure or arrival time
	Overhead     bool
	Flight       int
	Split        bool   // flight split for the approach
	Tank         string // tanker to join
	tankAt       time.Time
	tankNear     bool
	Pending      string // "takeoff" or "landing": deferred clearance
	Extend       bool   // extended downwind
	Vector       bool
	alert        bool      // on ground alert for the AWACS
	Ranged       bool      // cleared into the range
	spotAt       time.Time // last impact called
	Hung         string    // hung ordnance: "live" or "inert"
	Cable        bool      // cable arrestment requested
	Nordo        bool      // no-radio flight, light signals
	nordoAir     bool
	nordoOut     bool
	signal       string // last light signal
	pad          bool   // helicopter: lands directly on the parking spot

	Via       string // assigned entry point, to be reported
	viaAt     time.Time
	local     string // local departure requested
	Exit      string // exit point requested
	Greeted   bool
	ClearAt   time.Time
	std       bool   // above the transition altitude, standard setting
	Rush      bool   // immediate takeoff requested
	Last      string // last message, without the callsign
	Said      string // last message from the pilot
	LastKind  string
	LastRwy   string
	LastAt    time.Time
	misses    int
	TalkAt    time.Time // last message from the pilot
	urgentAt  time.Time // distress or minimum fuel declared
	Confirm   *nlu.Parsed
	unclear   []nlu.Unclear // missed phrases, to be tied to the next one
	taught    nlu.Taught    // last phrase understood through learning
	vecAt     time.Time
	VecHdg    float64
	VecAlt    int
	VecStage  int
	Told      map[string]time.Time
	visual    map[string]time.Time
	mates     map[string]time.Time
	gone      map[string]geo.Vec // positions the pilot has contradicted: "runway is clear"
	adv       string
	touched   bool
	Contacted bool

	Hold      *geo.TaxiRoute // route given on the ground
	HoldRwy   string
	Cross     []*geo.Airfield // runways to cross on the route
	crossed   bool            // the first one is cleared
	wrongAt   time.Time       // lined up with another runway since
	crossPath []geo.Vec
	crossSide float64  // side it comes from
	emerg     int      // emergency code already handled
	Stand     *geo.Vec // parking spot at departure
	strayAt   time.Time
	Landed    bool

	Sent    string      // position it has just been handed off to
	from    string      // position that handed it off here, for as long as the phase lasts
	Want    *nlu.Parsed // request to be picked up by the next position
	New     bool        // first message on this position
	IFR     IFR
	Reg     string    // CAG, CAM or ""
	Rule    string    // "V", "I" or "T"
	Zone    *geo.Zone // en-route control region
	newZone bool      // changes unit without changing service
	CodeV   bool      // common VFR code
	Code    string    // assigned transponder code
	codes   []string  // codes already given
	CodeBy  string    // unit that gave it
	M1      string    // mode 1 code to check
	M4      bool      // mode 4 to check
	NoMode  string    // modes the pilot says they do not have
	XP      XPDR
	pre     string // to say at the start of the next message
	svfr    bool   // warned that the weather is below VFR minimums
	Fix     string // correction to say: wrong pressure given
	fixBad  string
	fixAt   time.Time
	Hail    string // position called by the pilot, without frequency checking
}

// Ports are the only ways out of the engine: it decides, the application carries
// out. A test replaces them with plain functions.
type Ports struct {
	Now   func() time.Time
	Out   func(p *Pilot, text string)        // ATC speaks
	Miss  func(p *Pilot, heard, norm string) // phrase not understood
	Grade func(p *Pilot, g Grade)            // phraseology score

	// Nil when nobody listens.
	Lost  func(p *Pilot)                              // out of radio range
	Teach func(p *Pilot, svc, norm, in string, w int) // phrase to remember
	Light func(color, mean string)                    // light signal from the tower
	Order func(verb string, args ...string)           // orders to AI aircraft
	Camp  func(*Engine) string                        // campaign mission, told by the AWACS
	Human func(*traffic.Track) bool                   // a player's aircraft, never given orders
}

// Engine makes every decision by fixed rules.
type Engine struct {
	Ports
	F       *geo.Airfield
	Theatre geo.Theatre // mission map
	Tr      *traffic.Traffic
	WindDir float64 // magnetic, where the wind comes from
	WindKt  float64
	WindOK  bool
	QNH     float64 // hPa, 0 if unknown
	InHg    bool    // inches of mercury only
	HPa     bool    // hectopascals only; otherwise both, the aircraft's own first
	Force   string  // runway forced by the user
	Wx      Weather
	useF    *geo.Airfield // airfield and runways in use, as last chosen
	useArr  string
	useDep  string
	Pilots  map[string]*Pilot

	Side      map[string]*Pilot // contacts with the AWACS and the carrier
	said      string            // pilot's phrase, before translation
	SideLast  string
	SideAt    time.Time
	CV        Boat
	Traps     []Trap // traps to enter in the logbook
	Atis      Atis
	NoFly     []NoFly
	Moods     bool            // controllers with varied personalities
	French    bool            // civil positions in French
	Did       map[string]bool // steps completed, during an exercise
	Plan      FlightPlan
	Book      *Book
	Presets   *PresetBook // aircraft channels, nil if unknown or option off
	Guest     bool        // player on another PC, Shared mode
	Push      pushed
	Awacs     string           // AWACS callsign, empty: Magic
	BadCh     map[float64]bool // channels the pilot reported as wrong
	Auth      Auth             // military authentication
	AuthState AuthState
	Icpt      *icpt
	Route     []geo.LatLon // safe route given by the AWACS
	RouteMap  string
	Slips     bool // controller mistakes
	slipAt    time.Time
	Relief    bool // controller handover
	Range     bool // realistic radio range
	OnAir     bool // the pilot transmits on known frequencies
	Missions  bool
	Mission   *Mission
	offerAt   time.Time
	Air       *AirReports // birds and weather reported by pilots
	banks     []bankAt
	Down      []Down // ejected crews reported
	Cas       *Cas
	lastPos   geo.Vec
	lastAt    time.Time
	zoneHome  map[string]bool // zones we took off from
	zoneIn    time.Time       // entry into a prohibited zone
	iaHolds   map[string]iaHold
	iaAt      time.Time
	iaLines   []Line
	Talks     []*Talk               // made-up exchanges, to be played on the radio
	CampSay   string                // announcement for the AWACS to make
	Surprise  bool                  // surprises
	Often     time.Duration         // average wait between two surprises
	chat      map[string]*chatState // radio chatter
	Slots     bool                  // slots between players
	Peers     []*Engine             // engines of the other players, Shared mode
	TOD       float64               // mission time, in seconds
	TODAt     time.Time

	XPCode  int // transponder read by SRS
	XPM1    int
	XPM4    bool
	XPIdent time.Time
	XPAt    time.Time

	Gear     float64 // gear: 0 up, 1 down
	GearAt   time.Time
	GearSeen bool
}

func New(f *geo.Airfield) *Engine {
	return &Engine{F: f, Air: &AirReports{}, Tr: traffic.New(f), Pilots: map[string]*Pilot{}, Side: map[string]*Pilot{},
		Ports: Ports{Now: time.Now, Out: func(*Pilot, string) {}, Miss: func(*Pilot, string, string) {}, Grade: func(*Pilot, Grade) {}}}
}

func (e *Engine) Pilot(id, callsign string) *Pilot {
	callsign = strings.Join(strings.Fields(strings.ReplaceAll(callsign, "|", " ")), " ") // "|" separates the accepted names
	p := e.Pilots[id]
	if p == nil {
		p = &Pilot{ID: id, Phase: PhNew, Kind: "stop", Flight: 1}
		e.Pilots[id] = p
	}
	p.Callsign = callsign
	for _, m := range []*map[string]time.Time{&p.Told, &p.visual, &p.mates} {
		if *m == nil {
			*m = map[string]time.Time{}
		}
	}
	return p
}

func (e *Engine) track(p *Pilot) *traffic.Track { return e.Tr.Own }

// say sends a message; kind and rwy describe the expected readback.
func (e *Engine) say(p *Pilot, kind, rwy, f string, a ...any) {
	t := p.pre + fmt.Sprintf(f, a...)
	p.pre = ""
	if !station.IsSide(p.Svc) && e.Us() {
		t = phrase.UsStyle(t)
	}
	p.Last, p.LastKind, p.LastRwy, p.LastAt = t, kind, rwy, e.Now()
	head := p.Callsign + ", "
	if !p.Greeted {
		p.Greeted = true
		svc := p.Svc
		if svc == "" {
			if svc = p.Hail; svc == "" {
				svc = station.Tower
			}
		}
		head += e.Station(p, svc) + ", " + e.Persona(p).Hello
	}
	if !e.inReach(p.Svc) {
		if e.Lost != nil {
			e.Lost(p)
		}
		return
	}
	e.Out(p, e.Slip(p, e.InFrench(p.Svc, head+t+".", p.Callsign)))
}

func (e *Engine) tail(rwy string) float64 {
	if !e.WindOK {
		return 0
	}
	return -e.WindKt * math.Cos((e.WindDir+e.F.MagVar-e.F.RwyHdg(rwy))*geo.Rad)
}

// Runways returns the runways in use. Terrain relief aside, the runway only
// changes if the wind really moves to the other side: it does not flip back and
// forth in a crosswind.
func (e *Engine) Runways() (arr, dep string) {
	if e.Force != "" {
		return e.Force, e.Force
	}
	if e.useF != e.F {
		e.useF, e.useArr, e.useDep = e.F, e.F.ArrCalm, e.F.DepCalm
	}
	// Airfields where the relief dictates an arrival direction and a departure
	// direction: keep them up to 6 knots of tailwind. Elsewhere, into the wind.
	calm, limit := !e.WindOK || e.WindKt < 3, 1.5
	if e.F.ArrCalm != e.F.DepCalm {
		limit = 6
		e.useArr, e.useDep = e.F.ArrCalm, e.F.DepCalm
	}
	limit = e.F.CalmTail(limit)
	if !calm && e.tail(e.useArr) > limit {
		e.useArr = e.F.Other(e.useArr)
	}
	if !calm && e.tail(e.useDep) > limit {
		e.useDep = e.F.Other(e.useDep)
	}
	return e.useArr, e.useDep
}

func (e *Engine) WindText() string {
	if !e.WindOK {
		return ""
	}
	if e.WindKt < 3 {
		return "wind calm, "
	}
	d := phrase.Round(geo.Norm360(e.WindDir), 10) % 360
	if d == 0 {
		d = 360
	}
	return fmt.Sprintf("wind %03d degrees %d knots, ", d, int(math.Round(e.WindKt)))
}

func (e *Engine) QnhText() string {
	if e.QNH == 0 {
		return ""
	}
	return e.press("QNH", "altimeter", e.QNH) + ", "
}

// hpa: below 1000, the unit is spoken to avoid confusion with inches.
func hpa(v float64) string {
	n := int(math.Round(v))
	if n < 1000 {
		return fmt.Sprintf("%d hectopascals", n)
	}
	return fmt.Sprint(n)
}

func Trim(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), ",") }

func (e *Engine) Mag(h float64) string { return phrase.HdgText(h - e.F.MagVar) }

// ---- Situation -----------------------------------------------------------

func (e *Engine) Others(p *Pilot) []*traffic.Track {
	var l []*traffic.Track
	wing := e.Wingmen(p)
	for _, t := range e.Tr.List() {
		if wing[t.ID] {
			continue // same flight: ATC only talks to the lead
		}
		if at, ok := p.gone[t.ID]; ok && t.GS < 5 && t.Pos.Sub(at).Len() < 25 && !e.peerIn(t, PhLineup, PhTakeoff, PhRollout) {
			continue // the pilot sees the runway clear, and this position is not moving
		}
		if p.mates[t.ID] != (time.Time{}) && e.Now().Sub(p.mates[t.ID]) > 20*time.Second && !e.peerIn(t, PhInbound, PhPattern, PhCleared, PhRollout, PhLineup, PhTakeoff) {
			continue
		}
		l = append(l, t)
	}
	return l
}

func finalText(t *traffic.Track, dist float64) string {
	return fmt.Sprintf("%s on %s final", traffic.SpokenType(t.Type), strings.Replace(phrase.Miles(dist), "miles", "mile", 1))
}

// TakeoffBlock says why a takeoff is impossible, and whether lining up is still
// allowed meanwhile.
func (e *Engine) TakeoffBlock(p *Pilot, rwy string) (why string, lineup bool) {
	opp := e.F.Other(rwy)
	lineup = true
	if t := e.holder(); t != nil {
		return traffic.SpokenType(t.Type) + " departing", false
	}
	if s := e.crossTraffic(p); s != "" {
		return s, false
	}
	if t := e.slotAhead(p); t != nil {
		return traffic.SpokenType(t.Type) + " departing first", false
	}
	for _, t := range e.Others(p) {
		if t.OnRunway(e.F) {
			if e.beside(p, t, rwy) {
				continue
			}
			if t.GS > 40 && math.Abs(geo.AngDiff(t.Trk, e.F.RwyHdg(rwy))) < 30 {
				if why == "" {
					why = t.Moving()
				}
				continue
			}
			why = traffic.SpokenType(t.Type) + " on the runway"
			if o := e.track(p); t.GS < 3 && o != nil && o.Ground && !heloPad(e.F, o) {
				why += ", report runway clear" // stopped: the pilot sees it better than we do
			}
			return why, false
		}
		if t.Touching(e.F, rwy) || t.Touching(e.F, opp) {
			return traffic.SpokenType(t.Type) + " landing", false
		}
		if l, d := t.Leg(e.F, rwy); l == "final" || l == "base" {
			if s := t.Eta(d); s < 90 {
				return finalText(t, d), false
			} else if s < 180 {
				lineup = false
			}
		}
		if l, d := t.Leg(e.F, opp); l == "final" {
			if s := t.Eta(d); s < 180 {
				return finalText(t, d) + " runway " + opp, false
			}
		}
		if d, c := e.F.Rel(rwy, t.Pos); !t.Ground && -d > e.F.Length/2 && -d < e.F.Length+2*geo.Nm && math.Abs(c) < geo.Nm && t.Agl(e.F) < 3000 &&
			math.Abs(geo.AngDiff(t.Trk, e.F.RwyHdg(rwy))) < 45 && why == "" {
			why = traffic.SpokenType(t.Type) + " departing"
		}
	}
	return why, lineup
}

// sequence counts the aircraft ahead, in the same pattern.
func (e *Engine) sequence(p *Pilot, rwy string, own float64) (n int, ahead *traffic.Track, gap float64) {
	n = 1
	for _, t := range e.Others(p) {
		l, d := t.Leg(e.F, rwy)
		if l == "" || t.GS < 50 || d >= own && !(d < own+geo.Nm && l == "final" && e.peerIn(t, PhCleared)) {
			continue
		}
		n++
		if ahead == nil || own-d < gap {
			ahead, gap = t, own-d
		}
	}
	return
}

// holder is another player's aircraft cleared to line up or take off here, still
// on the ground: the runway is theirs.
func (e *Engine) holder() *traffic.Track {
	for _, x := range e.Peers {
		if x == e || x.F != e.F || x.Tr.Own == nil || !x.Tr.Own.Ground {
			continue
		}
		for _, p := range x.Pilots {
			if p.Contacted && (p.Phase == PhTakeoff || p.Phase == PhLineup) {
				return x.Tr.Own
			}
		}
	}
	return nil
}

// peerIn says whether this aircraft belongs to another player who talks to ATC and
// is in one of these phases.
func (e *Engine) peerIn(t *traffic.Track, phases ...string) bool {
	for _, x := range e.Peers {
		if x == e || x.F != e.F || x.Tr.Own == nil || x.Tr.Own.Pos.Sub(t.Pos).Len() > 100 {
			continue
		}
		for _, p := range x.Pilots {
			if p.Contacted && slices.Contains(phases, p.Phase) {
				return true
			}
		}
	}
	return false
}

func (e *Engine) runwayBusy(p *Pilot) *traffic.Track {
	if t := e.holder(); t != nil {
		return t
	}
	for _, t := range e.Others(p) {
		if t.OnRunway(e.F) {
			return t
		}
	}
	return nil
}

func (e *Engine) follow(n int, t *traffic.Track, rwy string) string {
	if t == nil {
		return "number 1"
	}
	l, d := t.Leg(e.F, rwy)
	where := finalText(t, d)
	if l != "final" {
		where = traffic.SpokenType(t.Type) + " on " + l
	}
	return fmt.Sprintf("number %d, follow %s", n, where)
}

// ---- Pilot messages --------------------------------------------------

func (e *Engine) Prior(p *Pilot) map[string]float64 {
	m := map[string]float64{}
	add := func(v float64, in ...string) {
		for _, x := range in {
			m[x] = v
		}
	}
	switch p.Phase {
	case PhNew, PhStart:
		add(0.05, "startup", "taxi")
	case PhTaxi, PhHold, PhLineup:
		add(0.05, "ready", "takeoff", "lineup")
	case PhTakeoff, PhDep:
		add(0.05, "takeoff", "airborne", "leave")
	case PhInbound, PhPattern, PhCleared:
		add(0.05, "downwind", "base", "final", "landing", "goaround")
	case PhRollout:
		add(0.08, "vacated", "taxiback")
	}
	// Sound distance tolerated depending on the phase ("~" keys): what is expected
	// gets through more easily, what would be absurd almost never does.
	near := func(in ...string) {
		for in := range phrase.RequestText {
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
	case PhNew:
		near("startup", "taxi", "inbound", "radiocheck", "info", "crossing", "vectors")
	case PhStart:
		near("taxi", "startup", "ready", "radiocheck", "circuits")
	case PhTaxi, PhHold, PhLineup:
		near("ready", "takeoff", "lineup", "notready", "taxi")
	case PhTakeoff, PhDep:
		near("airborne", "leave", "circuits", "inbound")
	case PhInbound, PhPattern, PhCleared:
		near("downwind", "base", "final", "landing", "goaround", "abortapp", "sight", "nocontact", "overhead", "initial", "break", "vectors", "vacated")
	case PhRollout:
		near("vacated", "taxiback", "taxi")
	}
	if o := e.track(p); o != nil {
		if o.Ground {
			add(-0.3, "goaround", "downwind", "base", "airborne")
			if p.Phase == PhNew {
				add(-0.1, "inbound")
			}
		} else {
			add(-0.25, "taxi", "startup", "taxiback", "vacated", "ready")
		}
	}
	return m
}

// Hear handles a pilot transmission, then has it graded.
func (e *Engine) Hear(p *Pilot, text string) nlu.Parsed {
	last, first := "", !p.Greeted && !p.Contacted || p.New
	if p.Due(e.Now()) {
		last = p.Last
	}
	q := nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)
	p.TalkAt, p.Said = e.Now(), text
	p.Hail = q.Svc
	g := p.grade(text, q, last, first)
	for i := range g.Tips {
		if e.French {
			g.Tips[i] = french.FrTips.Replace(g.Tips[i])
		}
	}
	e.Grade(p, g)
	if e.Persona(p).Strict && slices.Contains(g.Keys, "mots") && e.Once(p, "strict", 4*time.Minute) {
		p.pre = "use standard phraseology, "
	}
	return e.hear(p, text)
}

func (e *Engine) hear(p *Pilot, text string) nlu.Parsed {
	if s := e.infoCheck(text); s != "" {
		p.pre = s
		text = reWithInfo.ReplaceAllString(text, "")
		defer func() { p.pre = "" }()
	}
	q := nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)
	if e.runwayClear(p, q) {
		return q
	}
	if q.Station != nil && q.Station != e.F.Main() && e.called(q.Station) {
		// The pilot calls another airfield: its runways and points change.
		e.SetField(q.Station)
		p = e.Pilot(p.ID, p.Callsign)
		q = nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)
	}
	if q.Callsign != "" {
		p.Callsign = q.Callsign // ATC answers with the callsign used
	}
	if s := e.F.StripOf(q.Runway); s != nil && e.F.Runway(q.Runway) == "" && (q.Request || p.Phase == PhNew || p.Phase == PhStart || p.Phase == PhInbound || p.Phase == PhLeft) {
		e.SetStrip(s)
	}
	if r := e.F.Runway(q.Runway); r != "" {
		q.Runway = r
	}
	if raw := e.said; e.PresetTalk(p, q.Norm, text, raw) {
		p.Contacted = true
		return q
	}
	if p.Svc == station.Military {
		raw := text
		if e.said != "" {
			raw = e.said
		}
		if done, _ := e.authHear(p, station.Military, raw, q.Intent, func() { e.hear(p, text) }); done {
			p.Contacted = true
			return q
		}
	}
	if e.Caught(p, q.Norm) {
		return q
	}
	e.objected(p, q.Intent)
	first := p.New
	p.New = false
	if first {
		q = e.checkin(p, q)
	}
	if p.Confirm != nil {
		c := *p.Confirm
		p.Confirm = nil
		yes := q.Intent == "affirm" || q.Intent == "ack" || q.Intent == c.Intent || len(strings.Fields(q.Norm)) < 5 && reYes.MatchString(q.Norm)
		if q.Intent == "sayagain" || !yes && q.Score < 0.55 && !q.Request && p.misses < 2 && phrase.RequestText[c.Intent] != "" {
			p.misses++
			p.Confirm = &c // question still pending
			e.say(p, "", "", "confirm %s", phrase.RequestText[c.Intent])
			return q
		}
		if yes {
			w := nlu.LessonSure
			if q.Intent == "ack" || c.Guess {
				w = 1 // vague answer, or question asked based on the phase
			}
			e.teach(p, c.Norm, c.Intent, w)
			p.unclear = nil
			q = c
			if c.Guess {
				q.Norm = "" // the misheard words say nothing about the request
			}
			q.Score = 1
		} else if q.Intent == "negative" {
			if !c.Guess {
				e.teach(p, c.Norm, c.Intent, -nlu.LessonSure)
			}
			e.say(p, "", "", "roger, say your request")
			return q
		}
	}
	if p.LastKind == "clearance" && e.Now().Sub(p.LastAt) < time.Minute && e.clearanceReadback(p, &q) {
		return q
	}
	if e.waits(p, q) {
		return q
	}
	if e.repeated(p, &q) {
		p.misses, p.Contacted = 0, true
		return q // readback: nothing to answer
	}
	if m := reFlight.FindStringSubmatch(q.Norm); m != nil {
		fmt.Sscan(m[1]+m[2], &p.Flight)
		p.Split = false
	}
	if q.Score < 0.55 && reOnlyRwy.MatchString(q.Norm) && p.LastRwy != "" && e.Now().Sub(p.LastAt) < 40*time.Second {
		q.Intent, q.Score = "ack", 1
	}
	if p.LastKind == "contact" && e.Now().Sub(p.LastAt) < 25*time.Second && !q.Request && (q.Score < 0.55 || q.Intent == "leave" || q.Intent == "ack" || q.Intent == "position") {
		return q // readback of the frequency change
	}
	if q.Score < 0.55 && !q.Request && e.Now().Sub(p.LastAt) < 30*time.Second && echoes(q.Norm, p.Last) {
		return q // readback reduced to the numbers: heading, altitude, runway
	}
	if q.Score < 0.55 && p.IFR.Talk {
		return q // vectoring in progress: do not cut it off
	}
	if q.Score < 0.55 {
		p.misses++
		e.Miss(p, text, q.Norm)
		e.notGot(p, q.Norm)
		ask, guess := e.question(p, q)
		switch {
		case p.XP.Wait && e.Now().Sub(p.LastAt) < 30*time.Second:
			e.say(p, "squawk", "", "say again, squawk %s ident", p.Code)
			return q
		case p.LastKind != "" && e.Now().Sub(p.LastAt) < 20*time.Second && q.Norm == "":
			return q // callsign alone after a clearance: acknowledgement
		case ask != "" && p.misses < 3:
			if guess != "" {
				p.Confirm = &nlu.Parsed{Intent: guess, Score: 1, Callsign: q.Callsign, Runway: q.Runway, Kind: q.Kind, Norm: q.Norm, Guess: true}
			}
			e.say(p, "", "", "%s", ask)
		case p.misses > 1:
			e.say(p, "", "", "I did not understand your request, use short phrases and say again")
		default:
			e.say(p, "", "", "say again")
		}
		return q
	}
	if q.Score < nlu.SureScore && phrase.RequestText[q.Intent] != "" {
		e.Miss(p, text, q.Norm)
		c := q
		p.Confirm = &c
		e.say(p, "", "", "confirm %s", phrase.RequestText[q.Intent])
		return q
	}
	p.misses = 0
	p.Contacted = true
	if q.Learned {
		p.taught = nlu.Taught{Norm: q.Norm, In: q.Intent, At: e.Now()}
	} else if q.Intent != "hello" && q.Intent != "ack" {
		e.understood(p, q.Intent)
	}
	if e.readback(p, &q) {
		return q
	}
	if p.Svc == station.Tower && p.from == station.Approach && (q.Intent == "vectors" || q.Intent == "ifr" || q.Intent == "hello" || q.Intent == "inbound" && p.Phase == PhPattern || q.Intent == "landing" && p.Phase == PhPattern) {
		e.arrival(p, q) // tower takes over, without sending back to approach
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
	if _, rule := RegimeOf(q.Norm); station.EnRoute(p.Svc) && rule != "" && (q.Intent == "hello" || q.Intent == "ifr" && rule == "V" || q.Intent == "") {
		q.Intent, q.Score = "regime", 1 // "Rostov Control, Colt 1-1, VFR"
	}
	if e.identify(p, q) {
		return q
	}
	e.route(p, q)
	p.pre = ""
	return q
}

// route hands an understood request to the position that handles it.
func (e *Engine) route(p *Pilot, q nlu.Parsed) {
	if station.EnRoute(p.Svc) && e.enroute(p, q) {
		return
	}
	if svc := e.need(p, q); !station.EnRoute(p.Svc) && e.wrong(p, svc) {
		w := q
		w.Station, w.Svc = nil, ""
		p.Want = &w
		return
	}
	e.act(p, q)
}

// checkin completes a first message on a new position: the request made to the
// previous position follows the pilot.
func (e *Engine) checkin(p *Pilot, q nlu.Parsed) nlu.Parsed {
	w := p.Want
	p.Want = nil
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
	case p.Svc == station.Ground && p.from == station.Tower && p.Phase == PhRollout && o != nil && !o.OnRunway(e.F):
		q.Intent = "vacated"
	default:
		q.Intent = "hello"
	}
	q.Score = 1
	return q
}

// arrival: tower takes charge of an aircraft handed off by approach.
func (e *Engine) arrival(p *Pilot, q nlu.Parsed) {
	o := e.track(p)
	if o == nil || o.Ground || p.Phase != PhPattern || p.Rwy == "" {
		q.Intent = "inbound"
		e.inbound(p, q)
		return
	}
	if q.Kind != "" {
		p.Kind = q.Kind
	}
	d, _ := e.F.Rel(p.Rwy, o.Pos)
	if l, _ := o.Leg(e.F, p.Rwy); l == "final" && d < 5*geo.Nm {
		e.landing(p, false)
		return
	}
	n, a, _ := e.sequence(p, p.Rwy, math.Max(d, geo.Nm))
	rep := 5
	if d < 6.5*geo.Nm {
		rep = 3
	}
	e.say(p, "join", p.Rwy, "continue visual approach runway %s, %s%s, report %d mile final", p.Rwy, e.WindText(), e.follow(n, a, p.Rwy), rep)
}

var reDigits = phrase.RegexpMust(`\d+`)

// echoes says whether a message contains only numbers from the last instruction.
func echoes(said, last string) bool {
	l := reDigits.FindAllString(said, -1)
	all := strings.Join(reDigits.FindAllString(last, -1), " ")
	n := 0
	for _, x := range l {
		// "265 3 thousand" sometimes comes out joined: "2653 thousand".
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

// called says whether the called airfield can be reached from here.
func (e *Engine) called(f *geo.Airfield) bool {
	o := e.Tr.Own
	if o == nil {
		return f.Map == e.F.Map
	}
	return f.Local(e.F.Geo(o.Pos)).Sub(f.Center()).Len() < 200*geo.Nm
}

// A misheard callsign sticks its digits to the number: "one one, three ships"
// gives "113 ships".
var reFlight = phrase.RegexpMust(`\bflight of (\d)\b|\b\d{0,3}([1-9]) ships?\b`)

// reLater: the pilot repeats what they will do later, "will contact tower when
// ready". It is neither a request nor a report.
var reLater = phrase.RegexpMust(`\bwhen (?:i am |i m |im )?ready\b|\breport ready\b|\b(?:will|wilco|shall|going to|ll)\b.{0,40}\b(?:report|call|contact|advise|switch|monitor)\b|\bcontact(?:ing)? (?:\w+ ){0,2}(?:tower|ground|approach|control|radar|center|military)\b`)

var reLaterAsk = phrase.RegexpMust(`\b(?:report|call|contact|push|say when)\b`)

var reSaidCode = phrase.RegexpMust(`\bsquawk(?:ing)? (?:code )?([0-7]{4})\b`)

var reTold = phrase.RegexpMust(`\breport(?:ing)?\b`)

var reFiller = phrase.RegexpMust(`\b(?:roger|wilco|copy|copied|will|to|and|the|a|on|at|for|of|is|you|i|we|uh|um|okay|ok|be|in|with|when|then|tower|ground|approach|control|radar|center|military|runway|point)\b`)

// echoed counts the pilot's useful words and those that come from the last
// instruction; other counts those that come from a part other than "report ...".
func (e *Engine) echoed(p *Pilot, said string) (words, same, other int) {
	var q nlu.Parsed
	last := " " + nlu.Normalize(p.Last, "", e.F, &q) + " "
	rest := ""
	for _, x := range strings.Split(p.Last, ", ") {
		if !reTold.MatchString(x) {
			var r nlu.Parsed
			rest += " " + nlu.Normalize(x, "", e.F, &r) + " "
		}
	}
	name := " " + nlu.Joined(e.F.Name) + " " + nlu.PlainText(p.Callsign) + " "
	for _, w := range strings.Fields(reFiller.ReplaceAllString(said, " ")) {
		if strings.Contains(name, " "+w+" ") || w == p.Rwy || w == p.LastRwy {
			continue // said in every message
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

var reThanks = phrase.RegexpMust(`\bthank`)

var reYes = phrase.RegexpMust(`\b(?:affirm\w*|confirm\w*|agreed?|yes|yeah|yep|correct|that is right|roger)\b`)

// repeated recognises a readback with nothing to correct or add, even when speech
// recognition has garbled part of it.
func (e *Engine) repeated(p *Pilot, q *nlu.Parsed) bool {
	if p.Last == "" || q.Request || e.Now().Sub(p.LastAt) > 40*time.Second {
		return false
	}
	if m := reSaidCode.FindStringSubmatch(q.Norm); m != nil && p.Code != "" && m[1] != p.Code && strings.Contains(p.Last, "squawk "+p.Code) {
		if e.Once(p, "code"+p.Code, time.Hour) { // one correction is enough
			e.say(p, "squawk", p.LastRwy, "negative, squawk %s", p.Code)
		}
		return true
	}
	if p.LastKind == "takeoff" && q.Intent == "takeoff" {
		return true // "cleared for takeoff" garbled by the recognition
	}
	if q.Intent != "mayday" && q.Intent != "minfuel" && (!reportable[q.Intent] || strings.Contains(q.Norm, "report")) {
		if words, same, _ := e.echoed(p, q.Norm); words >= 4 && same == words {
			return true // word for word
		}
	}
	switch q.Intent {
	case "negative", "sayagain", "mayday", "pan", "minfuel", "unable", "goaround", "standby", "cancel", "abortapp", "radiocheck", "hello":
		return false
	}
	if q.Intent == "squawking" && p.XP.Wait {
		return false // carrying out the instruction
	}
	heard := q.Norm
	if q.Repaired != "" { // compare what was said, not what was guessed
		var r nlu.Parsed
		heard = nlu.Normalize(p.Said, p.Accepted(), e.F, &r)
	}
	words, same, other := e.echoed(p, heard)
	if q.Intent == "" && reThanks.MatchString(q.Norm) && words < 3 {
		return true
	}
	if q.Runway != "" && strings.Contains(q.Norm, "runway") && p.LastRwy != "" && q.Runway != p.LastRwy {
		return false // wrong runway: to be corrected
	}
	if other >= 3 && same*10 >= words*9 {
		return true // the whole instruction, word for word
	}
	if e.truly(p, q) {
		return false // they really are there: it is a report
	}
	if reLater.MatchString(q.Norm) && reLaterAsk.MatchString(p.Last) {
		return true
	}
	if reTold.MatchString(q.Norm) && reTold.MatchString(p.Last) {
		return true // "will report operations complete"
	}
	switch {
	case words == 0 || q.Intent == "freqq" || q.Intent == "transq":
		return false
	case q.Score < 0.55:
		return same >= 3 || same == words && words > 1
	case q.Score < nlu.SureScore:
		return same >= 2 && same*4 >= words*3
	case q.Intent == "opsdone" || reportable[q.Intent]:
		return other >= 1 && same*4 >= words*3 // they also repeat the rest of the instruction
	}
	return other >= 2 && same*4 >= words*3
}

// reportable: what ATC asks to be reported.
var reportable = map[string]bool{"ready": true, "vacated": true, "airborne": true, "downwind": true, "base": true, "final": true, "initial": true, "position": true, "highkey": true, "lowkey": true, "leave": true, "sight": true, "dearmed": true}

// truly says whether the aircraft's position confirms the report.
func (e *Engine) truly(p *Pilot, q *nlu.Parsed) bool {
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
		return o.Ground && !reTold.MatchString(q.Norm) && o.Pos.Sub(e.HoldPos(p, p.dep(e))).Len() < 120
	case "airborne":
		return !o.Ground
	case "vacated":
		return o.Ground && !o.OnRunway(e.F) && p.Phase == PhRollout
	case "position":
		pt := e.F.Point(q.Point)
		return pt != nil && o.Pos.Sub(pt.Pos).Len() < 3.5*geo.Nm
	}
	return false
}

// readback checks the readback. True if the message is fully handled.
func (e *Engine) readback(p *Pilot, q *nlu.Parsed) bool {
	fresh := e.Now().Sub(p.LastAt) < 40*time.Second && p.LastKind != ""
	if fresh && !q.Request && e.alsoRunway(p.Last, q.Runway, p.LastRwy) {
		q.Runway = p.LastRwy // they read back the runway to hold short of
	}
	valid := q.Runway == e.F.RwyA || q.Runway == e.F.RwyB || fresh && q.Runway == p.LastRwy
	if q.Runway != "" && !valid {
		if fresh && p.LastRwy != "" {
			e.say(p, p.LastKind, p.LastRwy, "negative, runway %s, I say again, %s", p.LastRwy, stripAgain(p.Last))
		} else {
			arr, dep := e.Runways()
			if o := e.track(p); o != nil && o.Ground {
				arr = dep
			}
			if e.F.StripOf(q.Runway) != nil {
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
	if q.Runway != "" && p.LastRwy != "" && q.Runway != p.LastRwy && !q.Request {
		e.say(p, p.LastKind, p.LastRwy, "negative, runway %s, I say again, %s", p.LastRwy, stripAgain(p.Last))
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
	if q.Runway != "" && q.Runway == p.LastRwy && reOnlyRwy.MatchString(q.Norm) {
		return true // runway alone, correctly read back
	}
	echo := e.Now().Sub(p.LastAt) < 40*time.Second && !q.Request
	if q.Point != "" && q.Point == p.Via && o != nil && o.Pos.Sub(e.F.Point(p.Via).Pos).Len() < 3.5*geo.Nm && !reWill.MatchString(q.Norm) {
		return false // real report, even right after the instruction
	}
	if echo && is("altimeter", "wind") {
		return true // pressure or wind repeated with the instruction
	}
	if echo && q.Intent == "local" && q.Local != "" && (p.LastKind == "local" || p.LastKind == "join" || p.LastKind == "taxi") {
		return true // instructions repeated
	}
	switch p.LastKind {
	case "regime":
		if echo && (q.Intent == "regime" || q.Intent == "ifr" || q.Intent == "level" || q.Intent == "squawking" && strings.Contains(q.Norm, p.Code)) {
			return true
		}
	case "startup":
		if echo && is("startup", "altimeter", "wind") {
			return true
		}
	case "taxi":
		atHold := o != nil && o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() < 120
		if echo && is("taxi", "taxiback", "altimeter", "crossrwy") || echo && is("squawking") && strings.Contains(q.Norm, p.Code) || echo && is("ready", "position") && !strings.Contains(q.Norm, "ready") && !atHold {
			return true // correct: the controller stays silent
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
		// "Taking off", "rolling", "cleared for takeoff": same meaning after the clearance.
		if is("takeoff", "ready", "lineup") && !q.Request {
			return true
		}
	case "join":
		if echo && (e.Now().Sub(p.LastAt) < 25*time.Second && is("inbound", "landing", "overhead", "position") || is("downwind", "base", "final", "initial") && o != nil && leg != q.Intent && q.Intent != "initial") {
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

var reOnlyRwy = phrase.RegexpMust(`^runway \d+$`)

var reWill = phrase.RegexpMust(`\b(will|join\w*|report|roger|wilco|call you|next|copy)\b`)

func stripAgain(s string) string {
	if i := strings.LastIndex(s, "I say again, "); i >= 0 {
		return s[i+13:]
	}
	return s
}

func (e *Engine) pickDep(p *Pilot, q nlu.Parsed) {
	arr, dep := e.Runways()
	if q.Circuits {
		p.Circuits = true
	}
	switch {
	case q.Runway != "" && (q.Request || p.Rwy == ""):
		p.Rwy = q.Runway
	case p.Circuits:
		p.Rwy = arr // traffic pattern: same runway for takeoff and landing
	default:
		p.Rwy = dep
	}
}

func (e *Engine) act(p *Pilot, q nlu.Parsed) {
	e.did(q.Intent)
	o := e.track(p)
	ground := o != nil && o.Ground
	air := o != nil && !o.Ground
	if ground && e.F.Point(q.Point) != nil {
		p.Exit = q.Point
	}
	if q.Kind != "" && q.Intent != "takeoff" {
		p.Kind = q.Kind
	}
	// On the ground, "when airborne, request to re-enter the pattern" asks for traffic patterns.
	if ground && nlu.ReRePattern.MatchString(q.Norm) && (q.Intent == "inbound" || q.Intent == "airborne") {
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
		if p.Phase == PhRollout && o != nil && o.OnRunway(e.F) {
			e.say(p, "", "", "report runway vacated") // called too early, still on the runway
			return
		}
		if air && p.IFR.On && (p.Phase == PhTakeoff || p.Phase == PhDep) {
			e.ifrDepart(p, o)
			return
		}
		if air && p.IFR.On && p.IFR.Dest == e.F.Main() && p.IFR.App == "" {
			e.wantIFR(p, nlu.Parsed{Intent: "ifr"})
			return
		}
		if !p.Greeted && e.Persona(p).Hello != "" {
			e.say(p, "", "", "pass your message") // already greeted
			return
		}
		e.say(p, "", "", "good day, pass your message")
	case "sayagain":
		if p.Last == "" {
			e.say(p, "", "", "pass your message")
		} else {
			e.say(p, p.LastKind, p.LastRwy, "I say again, %s", stripAgain(p.Last))
		}
	case "startup":
		e.pickDep(p, q)
		e.planGreet(p)
		p.Phase = PhStart
		e.say(p, "startup", p.Rwy, "start-up approved, runway in use %s, %s%s%sreport ready to taxi", p.Rwy, e.WindText(), e.QnhText(), e.depSlot(p, 10*time.Minute))
	case "taxi":
		if air {
			e.say(p, "", "", "you appear to be airborne, say your intentions")
			return
		}
		if p.Phase == PhRollout {
			e.taxiBack(p)
			return
		}
		e.taxi(p, q)
	case "taxiback":
		e.taxiBack(p)
	case "notready", "standby":
		if p.Pending == "takeoff" || p.Phase == PhLineup || p.Phase == PhHold {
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
		p.Phase = PhHold
		if o != nil && o.OnRunway(e.F) {
			e.say(p, "", "", "roger, takeoff cancelled, vacate the runway when able and report vacated")
			p.Phase = PhRollout
		} else {
			e.say(p, "hold", p.dep(e), "roger, takeoff cancelled, hold short runway %s", p.dep(e))
		}
	case "airborne":
		if ground {
			e.say(p, "", "", "you appear to be on the ground")
			return
		}
		p.Phase = PhDep
		if p.IFR.On && o != nil {
			if p.Svc == station.Tower {
				e.say(p, "contact", "", "%s", e.handoff(p, station.Approach, ""))
			} else {
				e.ifrDepart(p, o)
			}
			return
		}
		if p.Circuits {
			p.Phase = PhPattern
			e.say(p, "join", p.Rwy, "roger, %s-hand circuit runway %s, report downwind", geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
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
		p.Phase, p.Pending = PhNew, ""
		e.say(p, "", "", "roger, shutdown approved, good day")
	case "climb":
		if ground {
			if p.Phase == PhLineup || reNowReady.MatchString(q.Norm) && p.Phase != PhTakeoff { // "ready, request unrestricted climb"
				p.pre += "unrestricted climb approved, "
				e.wantTakeoff(p, q)
				p.pre = ""
				return
			}
			e.say(p, "", "", "unrestricted climb approved after departure")
			return
		}
		p.Phase = PhDep
		e.say(p, "", "", "unrestricted climb approved, remain V F R, report leaving the frequency%s", e.trafficTail(p))
	case "circuits":
		p.Circuits, p.Kind = true, "tg"
		if ground && p.Phase == PhTakeoff { // already cleared for takeoff
			e.say(p, "", "", "closed traffic approved, report downwind")
			return
		}
		if ground && p.Rwy != "" && (o.OnRunway(e.F) || o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() < 120) && q.Runway == "" {
			p.Phase = PhHold // already at the holding point: do not make them taxi again
			e.say(p, "", "", "closed traffic approved, %s", e.readyCall(p))
			return
		}
		if ground || o == nil && (p.Phase == PhNew || p.Phase == PhStart || p.Phase == PhTaxi) {
			if p.Phase == PhTaxi || p.Phase == PhHold {
				e.pickDep(p, q)
				e.say(p, "taxi", p.Rwy, "circuits approved, taxi to %s, %s%s", e.taxiRoute(p), e.groundCode(p), e.handoff(p, station.Tower, e.readyCall(p))+e.whenReady(p))
			} else {
				e.taxi(p, q)
			}
			return
		}
		e.inbound(p, q)
	case "inbound", "crossing", "position":
		if q.Intent == "crossing" {
			if air || o == nil {
				p.Phase = PhDep
				e.say(p, "", "", "transit approved, %d feet or below, %sreport leaving the control zone%s", e.F.MaxFt, e.QnhText(), e.trafficTail(p))
				return
			}
			e.say(p, "hold", "", "hold position, say your intentions")
			return
		}
		if pt := e.F.Point(q.Point); pt != nil && q.Intent == "position" && (p.Phase == PhDep || p.Phase == PhTakeoff || p.Phase == PhLeft) {
			if o != nil && o.Pos.Sub(pt.Pos).Len() > 3*geo.Nm {
				e.say(p, "", "", "roger, %s", e.toPoint(o, pt))
			} else {
				p.Exit = ""
				e.say(p, "", "", "roger, resume own navigation, report leaving the frequency")
			}
			return
		}
		if q.Intent == "position" && (p.Phase == PhDep || p.Phase == PhTakeoff) {
			e.say(p, "", "", "roger")
			return
		}
		if q.Intent == "position" && (p.Phase == PhPattern || p.Phase == PhCleared) {
			e.say(p, "", "", "roger, continue")
			return
		}
		if q.Point == "" && p.Via != "" && q.Intent == "position" {
			e.say(p, "join", p.Rwy, "roger, report point %s", e.F.Point(p.Via).Name)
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
		e.Level(p, q, o)
	case "holding":
		e.holding(p, q, o)
	case "orbit":
		if ground {
			e.say(p, "", "", "you appear to be on the ground")
			return
		}
		e.say(p, "", "", "orbit %s approved, report complete", geo.SideWord(e.F.PatternSide(p.dep(e))))
	case "follow":
		if o == nil {
			e.say(p, "", "", "unable, no radar contact")
			return
		}
		e.say(p, "", "", "identified, traffic service, %sreport leaving the frequency%s", e.QnhText(), e.trafficTail(p))
	case "sfo":
		if ground {
			e.say(p, "", "", "you appear to be on the ground")
			return
		}
		e.setArr(p, q)
		p.Phase, p.Overhead, p.Kind = PhInbound, true, "low"
		e.say(p, "join", p.Rwy, "simulated flameout approved runway %s, %s%sreport high key", p.Rwy, e.WindText(), e.QnhText())
	case "highkey":
		e.setArr(p, q)
		p.Phase = PhPattern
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
			e.say(p, "hold", rw, "hold short runway %s, %s on the runway", rw, traffic.SpokenType(t.Type))
			return
		}
		for _, end := range []string{e.F.RwyA, e.F.RwyB} {
			for _, t := range e.Others(p) {
				if l, d := t.Leg(e.F, end); l == "final" && d < 4*geo.Nm {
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
		p.Overhead, p.Phase = true, PhPattern
		seq := "number 1"
		if n, a, _ := e.sequence(p, p.Rwy, 1e9); a != nil {
			seq = e.follow(n, a, p.Rwy)
		}
		e.say(p, "join", p.Rwy, "%s, %s break approved runway %s%s, report base", seq, geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy, e.flightTail(p, "break"))
	case "break":
		e.setArr(p, q)
		p.Phase = PhPattern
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
		if ground && p.Phase != PhCleared {
			e.say(p, "", "", "you appear to be on the ground, say your request")
			return
		}
		if p.pad && air {
			e.padLand(p)
			return
		}
		switch {
		case p.Phase == PhCleared && !q.Request:
		case p.Phase == PhPattern || p.Phase == PhCleared:
			e.landing(p, false)
		default:
			if o != nil {
				arr, _ := e.Runways()
				if l, d := o.Leg(e.F, arr); l == "final" && d < 5*geo.Nm {
					e.setArr(p, q)
					p.Phase = PhPattern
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
		p.Phase, p.Via, p.Overhead, p.from = PhInbound, "", false, ""
		e.say(p, "", "", "roger, approach cancelled, say your intentions")
	case "vacated":
		if o != nil && o.OnRunway(e.F) {
			e.say(p, "", "", "you appear to be still on the runway, report when vacated")
			return
		}
		e.taxiBack(p)
	case "leave":
		if p.Phase == PhLeft && !q.Request { // final goodbye: no reply
			p.pre = ""
			return
		}
		if ground {
			e.say(p, "", "", "frequency change approved, good day")
			return
		}
		p.Phase, p.Pending, p.Vector = PhLeft, "", false
		sq := ""
		if p.Code != "" && !p.CodeV { // end of radar service: common code
			sq = e.squawkVFR(p)
		}
		e.say(p, "", "", "frequency change approved, %sresume own navigation, good day", sq)
	case "wind":
		if w := e.WindText(); w != "" {
			e.say(p, "", "", "%s", Trim(w))
		} else {
			e.say(p, "", "", "wind information not available")
		}
	case "altimeter":
		if e.QNH > 0 && strings.Contains(q.Norm, "qfe") { // pressure at airfield level
			e.say(p, "", "", "%s", e.press("QFE", "QFE", e.QNH-e.F.ElevFt/27.3))
		} else if w := e.QnhText(); w != "" {
			e.say(p, "", "", "%s", Trim(w))
		} else {
			e.say(p, "", "", "pressure information not available")
		}
	case "info":
		arr, dep := e.Runways()
		r := "runway in use " + arr
		if arr != dep {
			r = "landing runway " + arr + ", departure runway " + dep
		}
		name, _ := e.CurrentAtis()
		e.say(p, "", "", "%s", Trim("information "+name+", "+r+", "+e.WindText()+e.WxText()+e.QnhText()))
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
		if ground && o != nil && (p.Phase == PhTaxi || p.Phase == PhHold || p.Phase == PhRollout) {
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
		if v.Len() < 2*geo.Nm {
			e.say(p, "", "", "the field is at your %s, %s", phrase.Clock(v.Hdg(), o.Trk), phrase.Miles(v.Len()))
			return
		}
		e.say(p, "vector", "", "%s airfield heading %s, %s", e.F.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	case "mayday":
		arr, _ := e.Runways()
		if o != nil {
			// Most direct runway: the emergency comes before the wind.
			if d, c := e.F.Rel(e.F.Other(arr), o.Pos); d > 0 && math.Abs(c) < d {
				arr = e.F.Other(arr)
			}
		}
		if ground {
			e.say(p, "", "", "roger mayday, emergency services on the way, hold position and report souls on board")
			return
		}
		p.Rwy, p.Phase, p.Pending, p.Kind, p.Vector = arr, PhCleared, "", "stop", false
		dir := ""
		if o != nil {
			v := e.F.Center().Sub(o.Pos)
			dir = fmt.Sprintf("field heading %s, %s, ", e.Mag(v.Hdg()), phrase.Miles(v.Len()))
		}
		e.say(p, "land", "", "roger mayday, %srunway %s, %scleared to land, emergency services standing by%s", dir, arr, e.WindText(), map[bool]string{false: ", squawk 7700"}[e.noXP(p)])
	case "pan":
		p.Kind, p.Overhead = "stop", false
		if ground {
			e.say(p, "", "", "roger, say your intentions")
			return
		}
		e.setArr(p, q)
		p.Phase = PhPattern
		e.say(p, "join", p.Rwy, "roger, priority landing, straight-in approach runway %s, %sreport final", p.Rwy, e.WindText())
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
		// Acknowledgement: normal radio silence.
	}
}

func (e *Engine) taxi(p *Pilot, q nlu.Parsed) {
	e.pickDep(p, q)
	e.planGreet(p)
	p.Phase, p.Pending = PhTaxi, ""
	if o := e.track(p); o != nil {
		if o.OnRunway(e.F) {
			p.Phase = PhHold
			e.say(p, "hold", p.Rwy, "you are on the runway, hold position, report ready for departure")
			return
		}
	}
	e.vfrNotice(p, false)
	e.say(p, "taxi", p.Rwy, "taxi to %s, %s%s%s%s%s", e.taxiRoute(p), e.QnhText(), e.groundCode(p), e.departQueue(p), e.depSlot(p, 5*time.Minute), e.handoff(p, station.Tower, e.readyCall(p))+e.whenReady(p))
}

func (e *Engine) taxiBack(p *Pilot) {
	if o := e.track(p); o != nil && !o.Ground {
		e.say(p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	p.Phase, p.Pending, p.Rwy, p.Circuits, p.Overhead = PhNew, "", "", false, false
	e.say(p, "taxi", "", "taxi to parking%s, good day", e.parkRoute(p))
	p.LastRwy = ""
}

func (e *Engine) wantTakeoff(p *Pilot, q nlu.Parsed) {
	o := e.track(p)
	if o != nil && !o.Ground {
		if p.Phase == PhTakeoff || p.Phase == PhDep {
			p.Phase = PhDep
			return
		}
		e.say(p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	if p.Phase == PhTakeoff && q.Request {
		e.clearTakeoff(p)
		return
	}
	if p.Phase == PhTakeoff {
		return
	}
	if p.Rwy == "" || q.Request && q.Runway != "" || q.Circuits {
		e.pickDep(p, q)
	}
	// Still at parking: taxi first.
	if o != nil && !heloPad(e.F, o) && !o.OnRunway(e.F) && (p.Phase == PhNew || p.Phase == PhStart) && o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() > 150 {
		e.taxi(p, q)
		return
	}
	why, lineup := e.TakeoffBlock(p, p.Rwy)
	p.Rush = reRush.MatchString(q.Norm)
	if why == "" {
		switch on := o != nil && o.OnRunway(e.F); {
		case p.Rush, on && !e.Turning(p, o), heloPad(e.F, o), !lineup: // an arrival is approaching: do not occupy the runway
			e.clearTakeoff(p)
		case on:
			p.Phase, p.Pending, p.ClearAt = PhLineup, "takeoff", time.Time{} // cleared once lined up
			e.say(p, "lineup", p.Rwy, "runway %s, line up and wait", p.Rwy)
		default:
			e.lineUp(p)
		}
		return
	}
	p.Pending, p.ClearAt = "takeoff", time.Time{}
	switch {
	case o != nil && o.OnRunway(e.F):
		p.Phase = PhLineup
		e.say(p, "hold", p.Rwy, "hold position, traffic %s", why)
	case heloPad(e.F, o):
		p.Phase = PhHold
		e.say(p, "hold", "", "hold position, traffic %s", why)
	case lineup:
		p.Phase = PhLineup
		e.say(p, "lineup", p.Rwy, "runway %s, line up and wait, traffic %s", p.Rwy, why)
	default:
		p.Phase = PhHold
		e.say(p, "hold", p.Rwy, "hold short runway %s, traffic %s", p.Rwy, why)
	}
}

// reRush: the pilot wants to take off without stopping on the runway.
var reRush = phrase.RegexpMust(`\b(?:immediate\w*|expedit\w*|without delay|no delay|right away|straight away|rolling takeoff|scramble\w*)\b`)

var reNowReady = phrase.RegexpMust(`\b(?:ready|lined up|takeoff)\b`)

// readyCall is the expected report: ready to line up at the holding point, ready
// for departure once on the runway, or from a helicopter pad.
func (e *Engine) readyCall(p *Pilot) string {
	if o := e.track(p); o != nil && (o.OnRunway(e.F) || heloPad(e.F, o)) {
		return "report ready for departure"
	}
	return "report ready for line-up"
}

// lineWait gives the lined-up pilot time to say "ready for departure".
func (e *Engine) lineWait(p *Pilot) time.Duration {
	if p.Phase == PhLineup {
		return 8 * time.Second
	}
	return 3 * time.Second
}

// lineUp has the aircraft line up; the takeoff clearance follows once it is aligned.
func (e *Engine) lineUp(p *Pilot) {
	p.Phase, p.Pending, p.ClearAt = PhLineup, "takeoff", time.Time{}
	bt := ""
	from := e.HoldPos(p, p.Rwy)
	if o := e.track(p); o != nil {
		from = o.Pos
	}
	if d, _ := e.F.Rel(p.Rwy, from); -d > 600 {
		bt = "backtrack approved, "
	}
	e.say(p, "lineup", p.Rwy, "runway %s, %sline up and wait", p.Rwy, bt)
}

// turning: on the runway, but not yet aligned for takeoff.
func (e *Engine) Turning(p *Pilot, o *traffic.Track) bool {
	return o.GS > 5 && math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) > 25
}

// Aligned says whether the aircraft is lined up and almost stopped. Without a
// position, give it time to do so.
func (e *Engine) Aligned(p *Pilot) bool {
	o := e.track(p)
	if o == nil {
		return e.Now().Sub(p.LastAt) > 25*time.Second
	}
	if !o.OnRunway(e.F) || o.GS > 20 || e.Turning(p, o) {
		return false
	}
	return math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) <= 25 || e.Now().Sub(p.LastAt) > 25*time.Second && o.GS < 3
}

func (e *Engine) clearTakeoff(p *Pilot) {
	p.Phase, p.Pending, p.Rush = PhTakeoff, "", false
	if o := e.track(p); heloPad(e.F, o) && !p.IFR.On {
		e.say(p, "takeoff", "", "%scleared for takeoff from present position, remain clear of runway %s, report leaving the zone", e.WindText(), p.Rwy)
		return
	}
	bt, after := "", ""
	from := e.HoldPos(p, p.Rwy)
	if o := e.track(p); o != nil {
		from = o.Pos
	}
	if d, _ := e.F.Rel(p.Rwy, from); -d > 600 {
		bt = "backtrack approved, "
	}
	if p.IFR.On {
		after = ", when airborne " + e.handoff(p, station.Approach, "report passing 1000 feet")
	} else if x := e.localTail(p); x != "" {
		after = x
	} else if p.Circuits {
		after = fmt.Sprintf(", after departure %s-hand circuit, report downwind", geo.SideWord(e.F.PatternSide(p.Rwy)))
	} else if pt := e.F.Point(p.Exit); pt != nil {
		after = ", after departure proceed to point " + pt.Name
	}
	e.say(p, "takeoff", p.Rwy, "runway %s, %s%scleared for takeoff%s%s", p.Rwy, bt, e.WindText(), e.Wake(p, true)+e.flightTail(p, "takeoff"), after)
}

func (e *Engine) setArr(p *Pilot, q nlu.Parsed) {
	arr, _ := e.Runways()
	switch {
	case q.Runway != "" && q.Request:
		p.Rwy = q.Runway
	case p.Phase != PhInbound && p.Phase != PhPattern && p.Phase != PhCleared || p.Rwy == "":
		p.Rwy = arr
	}
}

func (e *Engine) inbound(p *Pilot, q nlu.Parsed) {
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
	p.Phase, p.Pending, p.Vector = PhInbound, "", false
	e.vfrNotice(p, true)
	info := e.WindText() + e.QnhText()
	if o != nil && o.AltFt > float64(e.Ta()) && e.tlText() != "" && e.Once(p, "tldown", 3*time.Minute) {
		info += e.tlText() + ", "
	}
	dist := q.Dist * geo.Nm
	if o != nil {
		dist = o.Pos.Sub(e.F.Center()).Len()
		was := p.Via
		p.Via = ""
		if pt := e.entry(p.Rwy, q.Point, o); pt != nil && !strings.Contains(q.Norm, "straightin") {
			p.Via, p.viaAt = pt.Key, time.Time{}
			if was == pt.Key {
				e.say(p, "join", p.Rwy, "roger, proceed to %s, report point %s", e.toPoint(o, pt), pt.Name)
				return
			}
			e.say(p, "join", p.Rwy, "runway %s, %senter the control zone via %s, %d feet or below, report point %s%s", p.Rwy, info, e.toPoint(o, pt), e.F.MaxFt, pt.Name, e.trafficTail(p))
			return
		}
	}
	if dist > 15*geo.Nm {
		hdg := ""
		if o != nil {
			hdg = "proceed heading " + e.Mag(e.F.Center().Sub(o.Pos).Hdg()) + ", "
		}
		e.say(p, "join", p.Rwy, "roger, runway %s, %s%sreport 10 miles", p.Rwy, info, hdg)
		return
	}
	zone := ""
	if dist > 4*geo.Nm {
		zone = fmt.Sprintf("enter the control zone %d feet or below, ", e.F.MaxFt)
	}
	if p.Overhead {
		e.say(p, "join", p.Rwy, "overhead approach approved runway %s, %s%d feet, %s%s", p.Rwy, info, e.F.CircuitFt, e.handoff(p, station.Tower, "report 5 mile initial"), e.trafficTail(p))
		return
	}
	join := fmt.Sprintf("join %s downwind", geo.SideWord(e.F.PatternSide(p.Rwy)))
	rep := "report downwind"
	if o != nil {
		d, c := e.F.Rel(p.Rwy, o.Pos)
		s := e.F.PatternSide(p.Rwy)
		wrong := false
		if math.Abs(c) > 0.7*geo.Nm {
			wrong = float64(s)*c < 0 && !e.F.CircuitBoth(p.Rwy)
			if !wrong {
				s = int(math.Copysign(1, c))
			}
		}
		switch {
		case d > 2*geo.Nm && math.Abs(c) < 0.6*d:
			join, rep = "straight-in approach", "report 3 mile final"
		case wrong:
			join = "cross overhead, join " + geo.SideWord(s) + " downwind"
		case d > 1*geo.Nm:
			join, rep = "join "+geo.SideWord(s)+" base", "report base"
		default:
			join = "join " + geo.SideWord(s) + " downwind"
		}
	}
	e.say(p, "join", p.Rwy, "%s%s runway %s, %s%s%s", zone, join, p.Rwy, info, e.handoff(p, station.Tower, rep), e.trafficTail(p))
}

func (e *Engine) legReport(p *Pilot, q nlu.Parsed) {
	e.setArr(p, q)
	p.Vector, p.Overhead, p.Via = false, false, ""
	o := e.track(p)
	if q.Intent == "final" && p.Phase == PhCleared {
		e.landing(p, false)
		return
	}
	p.Phase = PhPattern
	if q.Intent == "final" {
		if o != nil {
			d, _ := e.F.Rel(p.Rwy, o.Pos)
			if d > 7*geo.Nm {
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
			dist = 6 * geo.Nm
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

// squeeze returns the aircraft on final that turning now would conflict with.
func (e *Engine) squeeze(p *Pilot, o *traffic.Track) *traffic.Track {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	turn := math.Max(d, geo.Nm)
	mine := o.Eta((turn - d) + math.Abs(c) + turn)
	for _, t := range e.Others(p) {
		if l, td := t.Leg(e.F, p.Rwy); l == "final" {
			if s := t.Eta(td); s > mine-60 && s < mine+45 {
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
	if p.Cable {
		return e.cableText() + ", cleared to land"
	}
	return "cleared to land"
}

// landing gives the landing clearance or defers it.
func (e *Engine) landing(p *Pilot, auto bool) {
	o := e.track(p)
	dist := 3 * geo.Nm
	if o != nil {
		l, d := o.Leg(e.F, p.Rwy)
		if l != "" {
			dist = d
		} else {
			dd, _ := e.F.Rel(p.Rwy, o.Pos)
			dist = math.Max(math.Abs(dd), geo.Nm)
		}
	}
	n, a, _ := e.sequence(p, p.Rwy, dist)
	busy := e.runwayBusy(p)
	again := !auto && p.Phase == PhCleared
	head := e.headOn(p)
	if a == nil && busy == nil && head == nil {
		p.Phase, p.Pending, p.touched = PhCleared, "", false
		if again {
			e.say(p, "land", p.Rwy, "roger, runway %s, %s", p.Rwy, e.clearText(p))
			return
		}
		e.say(p, "land", p.Rwy, "runway %s, %s%s%s, check gear down", p.Rwy, e.WindText(), e.clearText(p), e.Wake(p, false)+e.flightTail(p, ""))
		return
	}
	if auto && p.Pending == "landing" {
		return
	}
	p.Phase, p.Pending, p.ClearAt = PhPattern, "landing", time.Time{}
	switch {
	case head != nil:
		e.say(p, "join", p.Rwy, "continue approach, traffic %s opposite direction", traffic.SpokenType(head.Type))
	case a != nil:
		e.say(p, "join", p.Rwy, "continue approach, %s", e.follow(n, a, p.Rwy))
	default:
		e.say(p, "join", p.Rwy, "continue approach runway %s, %s on the runway", p.Rwy, traffic.SpokenType(busy.Type))
	}
}

// headOn spots an aircraft on final for the opposite runway, or that has just taken off from it.
func (e *Engine) headOn(p *Pilot) *traffic.Track {
	for _, t := range e.Others(p) {
		if l, d := t.Leg(e.F, e.F.Other(p.Rwy)); l == "final" && t.Eta(d) < 120 {
			return t
		}
		d, c := e.F.Rel(p.Rwy, t.Pos)
		if !t.Ground && d > -e.F.Length && d < 2*geo.Nm && math.Abs(c) < 800 && t.Agl(e.F) < 1500 && math.Abs(geo.AngDiff(t.Trk, e.F.RwyHdg(p.Rwy))) > 150 {
			return t
		}
	}
	return nil
}

func (e *Engine) goAround(p *Pilot, pre string) {
	if p.Rwy == "" {
		p.Rwy, _ = e.Runways()
	}
	p.Phase, p.Pending, p.Extend, p.touched, p.from, p.gaAt = PhPattern, "", false, false, "", e.Now()
	e.say(p, "goaround", p.Rwy, "%sgo around, climb %d feet, %s-hand circuit runway %s, report downwind", pre, e.F.CircuitFt, geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
}

// ---- Radar vectors to a visual final ----------------------------------

func (e *Engine) wantVectors(p *Pilot, q nlu.Parsed) {
	o := e.track(p)
	p.stopIFR(true)
	if o == nil {
		e.say(p, "", "", "unable vectors, no radar contact, join V F R and report downwind")
		p.Phase = PhInbound
		return
	}
	if o.Ground {
		e.say(p, "", "", "you appear to be on the ground, say your request")
		return
	}
	e.setArr(p, q)
	e.guidable(p, q)
	if !e.F.CanVector(p.Rwy) {
		to := "the field heading " + e.Mag(e.F.Center().Sub(o.Pos).Hdg())
		p.Phase = PhInbound
		if pt := e.entry(p.Rwy, "", o); pt != nil {
			p.Via, p.viaAt = pt.Key, time.Time{}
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
	p.Via = ""
	p.Phase, p.Vector, p.vecAt, p.VecStage, p.VecAlt, p.VecHdg = PhInbound, true, time.Time{}, 0, 0, -1
	e.vector(p, o, "radar contact, vectors for visual approach runway "+p.Rwy+", ")
}

// landSide: on the land side, gives the safe point to reach before any vectoring.
func (e *Engine) landSide(p *Pilot, o *traffic.Track) string {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	if e.F.Flat || !(d < -geo.Nm || d < 3*geo.Nm && math.Abs(c) > 8*geo.Nm) {
		return ""
	}
	pt := &geo.Point{Name: "", Pos: e.F.From(p.Rwy, 9*geo.Nm, 0)}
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

// vecFt gives a vectoring altitude: height above the airfield, rounded.
func (e *Engine) vecFt(above float64) int {
	return int(math.Round((above+e.F.ElevFt)/500) * 500)
}

// vector computes the next heading. The path stays over the sea.
func (e *Engine) vector(p *Pilot, o *traffic.Track, pre string) {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	crs := e.F.RwyHdg(p.Rwy)
	if e.Now().Before(p.IFR.out) {
		if pre != "" {
			p.VecHdg, p.VecAlt, p.vecAt = geo.Norm360(crs+180), e.vecFt(3000), e.Now()
			e.say(p, "vector", "", "%s%s, climb %s", pre, e.turn(o, p.VecHdg), e.SafeLvl(p.VecAlt))
		}
		return
	}
	side := 1.0
	if c < 0 {
		side = -1
	}
	ac := math.Abs(c)
	lead := math.Max(1.2*geo.Nm, o.GS*geo.Kt*22) // turn anticipation
	if d > 5*geo.Nm && ac < lead && d < 25*geo.Nm {
		p.Vector, p.Phase = false, PhPattern
		h := crs
		if ac > 0.25*geo.Nm {
			h = geo.Norm360(crs - side*30)
		}
		if p.IFR.App != "" {
			p.Phase = PhInbound
			e.ifrFix(p, o, h)
			return
		}
		e.say(p, "vector", p.Rwy, "%s%s, descend %s, cleared visual approach runway %s, %s", pre, e.turn(o, h), e.interceptText(p, o), p.Rwy, e.handoff(p, station.Tower, "report 5 mile final"))
		return
	}
	var h float64
	alt := e.vecFt(3000)
	if d >= 7.5*geo.Nm || p.VecStage == 1 && d > 6*geo.Nm {
		p.VecStage = 1
		h = crs - side*90
		if d > 14*geo.Nm { // far away: direct heading to the centreline at 9 miles
			h = e.F.From(p.Rwy, 9*geo.Nm, 0).Sub(o.Pos).Hdg()
		}
	} else {
		p.VecStage = 0
		h = e.F.From(p.Rwy, 9*geo.Nm, side*math.Max(4*geo.Nm, math.Min(ac, 6*geo.Nm))).Sub(o.Pos).Hdg()
	}
	h = geo.Norm360(h) // a negative heading would be taken for "no heading given"
	now := e.Now()
	if p.VecHdg >= 0 && (math.Abs(geo.AngDiff(h, p.VecHdg)) < 12 || now.Sub(p.vecAt) < 15*time.Second) {
		return
	}
	alt = e.mva(o, h, alt)
	p.vecAt, p.VecHdg = now, h
	av := ""
	if p.VecAlt != alt {
		p.VecAlt = alt
		av = ", altitude " + e.SafeLvl(alt)
		if x := e.down(p, o, alt); strings.Contains(pre, Trim(e.QnhText())) {
			av += strings.Replace(x, ", "+Trim(e.QnhText()), "", 1) // pressure already said
		} else {
			av += x
		}
	}
	e.say(p, "vector", "", "%s%s%s", pre, e.turn(o, h), av)
}

func (e *Engine) turn(o *traffic.Track, h float64) string {
	x := geo.AngDiff(h, o.Trk)
	switch {
	case x > 8:
		return "turn right heading " + e.Mag(h)
	case x < -8:
		return "turn left heading " + e.Mag(h)
	}
	return "continue heading " + e.Mag(h)
}

// ---- Traffic information -------------------------------------------------

func (e *Engine) trafficText(o, t *traffic.Track) string {
	v := t.Pos.Sub(o.Pos)
	alt := "same altitude"
	if x := t.AltFt - o.AltFt; math.Abs(x) >= 300 {
		w := "above"
		if x < 0 {
			w = "below"
		}
		alt = fmt.Sprintf("%d feet %s", phrase.Round(math.Abs(x), 100), w)
	}
	dir := ""
	switch x := math.Abs(geo.AngDiff(t.Trk, o.Trk)); {
	case t.GS < 20:
	case x > 140:
		dir = "opposite direction, "
	case x < 40:
		dir = "same direction, "
	default:
		dir = "crossing, "
	}
	return fmt.Sprintf("traffic %s, %s, %s%s", phrase.Clock(v.Hdg(), o.Trk), phrase.Miles(v.Len()), dir, alt)
}

func (e *Engine) near(p *Pilot) []*traffic.Track {
	o := e.track(p)
	var l []*traffic.Track
	for _, t := range e.Others(p) {
		if t.Ground && !t.OnRunway(e.F) || t.Pos.Sub(e.F.Center()).Len() > 15*geo.Nm {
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
			s = append(s, traffic.SpokenType(t.Type)+" on the runway")
		case o != nil && !o.Ground:
			s = append(s, e.trafficText(o, t))
		default:
			v := t.Pos.Sub(e.F.Center())
			s = append(s, fmt.Sprintf("%s %s %s of the field, %d feet", traffic.SpokenType(t.Type), phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()), phrase.Round(math.Max(t.AltFt, 100), 100)))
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

// cpa returns the time (s) and the separations at the closest point of approach.
func cpa(a, b *traffic.Track, trk, vs float64) (t, horiz, vert float64) {
	v := geo.DirVec(b.Trk).Mul(b.GS * geo.Kt).Sub(geo.DirVec(trk).Mul(a.GS * geo.Kt))
	r := b.Pos.Sub(a.Pos)
	if q := v.Dot(v); q > 1 {
		t = geo.Clamp(-r.Dot(v)/q, 0, 120)
	}
	return t, r.Add(v.Mul(t)).Len(), math.Abs((b.AltFt - a.AltFt) + (b.VS-vs)/60*t)
}

func (e *Engine) conflicts(p *Pilot, o *traffic.Track) {
	now := e.Now()
	for _, t := range e.Others(p) {
		if t.Ground {
			continue
		}
		dist := t.Pos.Sub(o.Pos).Len()
		// Formation: same velocity vector, very close, for a sustained time.
		if dist < 0.6*geo.Nm && math.Abs(t.GS-o.GS) < 40 && math.Abs(geo.AngDiff(t.Trk, o.Trk)) < 20 && math.Abs(t.AltFt-o.AltFt) < 800 {
			if p.mates[t.ID].IsZero() && p.Phase != PhPattern && p.Phase != PhCleared {
				p.mates[t.ID] = now
			}
		} else if dist > 1.5*geo.Nm {
			delete(p.mates, t.ID)
		}
		tm, h, v := cpa(o, t, o.Trk, o.VS)
		if dist > 8*geo.Nm || now.Sub(p.visual[t.ID]) < 90*time.Second {
			continue
		}
		if tm < 35 && h < 0.35*geo.Nm && v < 350 && tm > 0 && now.Sub(p.Told["!"+t.ID]) > 25*time.Second {
			p.Told["!"+t.ID], p.Told[t.ID], p.adv = now, now, t.ID
			e.say(p, "", "", "traffic alert, %s, %s", e.trafficText(o, t), e.escape(p, o, t))
			continue
		}
		if tm < 90 && h < geo.Nm && v < 800 && tm > 0 && now.Sub(p.Told[t.ID]) > 60*time.Second {
			p.Told[t.ID], p.adv = now, t.ID
			e.say(p, "", "", "%s, %s, report in sight", e.trafficText(o, t), traffic.SpokenType(t.Type))
		}
	}
}

// escape picks the manoeuvre that moves furthest away from all nearby traffic.
// Descending is never offered, because of the relief.
func (e *Engine) escape(p *Pilot, o, threat *traffic.Track) string {
	type opt struct {
		text     string
		trk, vs  float64
		terrainy bool
	}
	opts := []opt{
		{"climb immediately", o.Trk, 2500, false},
		{"turn right immediately heading " + e.Mag(o.Trk+45), o.Trk + 45, 0, true},
		{"turn left immediately heading " + e.Mag(o.Trk-45), o.Trk - 45, 0, true},
	}
	best, bv := opts[0], -1.0
	for _, x := range opts {
		if x.terrainy && !e.safeTurn(o, x.trk) {
			continue
		}
		m := math.Inf(1)
		for _, t := range e.Others(p) {
			if t.Ground || t.Pos.Sub(o.Pos).Len() > 6*geo.Nm {
				continue
			}
			_, h, v := cpa(o, t, x.trk, x.vs)
			m = math.Min(m, h/geo.Nm+v/1000)
		}
		if m > bv+0.05 {
			best, bv = x, m
		}
	}
	return best.text
}

// safeTurn refuses a turn towards the mountainous inland at low altitude.
func (e *Engine) safeTurn(o *traffic.Track, trk float64) bool {
	if e.F.Flat {
		return true
	}
	if o.Agl(e.F) > 10000 {
		return true
	}
	if !e.F.VecA {
		return false
	}
	d, _ := e.F.Rel(e.F.RwyA, o.Pos.Add(geo.DirVec(trk).Mul(3*geo.Nm)))
	return d > 0
}

// ---- Continuous monitoring -------------------------------------------------

func (e *Engine) Once(p *Pilot, key string, every time.Duration) bool {
	if e.Now().Sub(p.Told[key]) < every {
		return false
	}
	p.Told[key] = e.Now()
	return true
}

// Tick is called once per second.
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
		e.ZoneWatch(e.Tr.Own, p == nil || now.Sub(p.LastAt) > 5*time.Second)
	}
	for _, p := range e.Pilots {
		if !p.Contacted || p.Phase == PhLeft {
			continue
		}
		o := e.track(p)
		quiet := now.Sub(p.LastAt) > 5*time.Second // let the pilot answer
		if p.Pending == "takeoff" && quiet {
			why, free := e.TakeoffBlock(p, p.Rwy)
			if why != "" || p.Phase == PhLineup && !e.Aligned(p) {
				p.ClearAt = time.Time{}
			} else if p.ClearAt.IsZero() {
				p.ClearAt = now
			} else if now.Sub(p.ClearAt) > e.lineWait(p) {
				if p.Phase == PhLineup || p.Rush || !free || heloPad(e.F, o) || o != nil && o.OnRunway(e.F) {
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
		e.PlanTick(p, o, quiet)
		e.slotTick(p, o, quiet)
		e.fixTick(p, quiet)
		e.relieve(p, o, quiet)
		e.watch(p, o, quiet)
		e.xpWatch(p, o, quiet)
		e.lowAlert(p, o)
		e.emergencyCode(p, o, quiet)
		e.gearWatch(p, o)
		if !o.Ground && o.Agl(e.F) > 300 && p.Rule != "T" && (p.Phase == PhEnroute || o.Pos.Sub(e.F.Center()).Len() < 20*geo.Nm) {
			e.conflicts(p, o)
		}
	}
}

func (e *Engine) watch(p *Pilot, o *traffic.Track, quiet bool) {
	now := e.Now()
	// A handoff only binds the next position for the current phase.
	if p.from == station.Approach && (o.Ground || p.Phase == PhDep || p.Phase == PhLeft) || p.from == station.Ground && !o.Ground {
		p.from = ""
	}
	if p.Phase == PhEnroute {
		e.routeWatch(p, o, quiet)
		return
	}
	if e.ifrWatch(p, o, quiet) {
		return
	}
	radar := p.IFR.App == appRadar
	if !radar && p.Svc != "" && p.Svc != station.Tower && (p.Phase == PhPattern || p.Phase == PhCleared || p.Phase == PhLineup) || p.Svc == station.Ground && !o.Ground {
		// The pilot has not switched to tower: remind them without clearing anything.
		if quiet && e.Once(p, "handoff", time.Minute) {
			e.wrong(p, station.Tower)
		}
		return
	}
	if (p.Phase == PhPattern || p.Phase == PhCleared) && e.wrongStrip(p, o, quiet) {
		return
	}
	e.crossing(p, o)
	onRwy := o.OnRunway(e.F)
	away := o.Pos.Sub(e.F.Center()).Len()
	switch p.Phase {
	case PhTaxi, PhHold:
		e.strayed(p, o)
		if !o.Ground {
			p.Phase, p.Pending = PhDep, ""
			return
		}
		if onRwy && o.GS > 2 && e.Once(p, "incursion", 90*time.Second) {
			p.Phase = PhLineup
			if why, _ := e.TakeoffBlock(p, p.Rwy); why != "" {
				e.say(p, "", "", "you have entered the runway without clearance, vacate immediately, traffic %s", why)
				p.Phase = PhHold
			} else {
				e.say(p, "hold", p.Rwy, "you have entered the runway without clearance, hold position, report ready for departure")
			}
		}
	case PhLineup:
		if o.GS > 45 && e.Once(p, "roll", time.Minute) {
			if why, _ := e.TakeoffBlock(p, p.Rwy); why != "" {
				e.say(p, "", "", "stop immediately, you are not cleared for takeoff, traffic %s", why)
			} else {
				p.Phase, p.Pending = PhTakeoff, ""
				e.say(p, "", "", "no takeoff clearance was issued, runway is clear, continue")
			}
		}
	case PhTakeoff:
		if !o.Ground && o.Agl(e.F) > 150 {
			p.Phase, p.touched = PhDep, false
			if p.Circuits {
				p.Phase = PhPattern
			}
		}
	case PhDep:
		if p.IFR.On && p.Svc == station.Tower && away > 3*geo.Nm && quiet {
			if e.Once(p, "handoff", time.Minute) {
				e.say(p, "contact", "", "%s", e.handoff(p, station.Approach, ""))
			}
			return
		}
		if d := p.IFR.Dest; p.Reg != "" && p.Svc != "" && away > 15*geo.Nm && quiet || p.IFR.On && d != nil && d != e.F.Main() && p.Svc != "" && away > 15*geo.Nm && quiet && e.toField(d).Sub(o.Pos).Len() > 40*geo.Nm {
			// Far from any airfield: the en-route unit for the flight rules takes over.
			if p.Reg == "" {
				p.Reg = station.CAG
			}
			if p.Rule == "" {
				p.Rule = "V"
			}
			svc := station.OfRegime(p.Reg)
			p.Phase, p.Want = PhEnroute, &nlu.Parsed{Intent: "regime", Score: 1, Request: true, Norm: strings.ToLower(p.Reg)}
			p.Zone = geo.ZoneOf[e.F]
			if p.Zone.Old {
				p.Phase = PhLeft
				e.say(p, "", "", "resume own navigation, frequency change approved, good day")
				return
			}
			e.transfer(p, svc)
			e.say(p, "contact", "", "%s, good day", e.contact(p, p.Zone.Station(svc), e.ZoneFreqs(p.Zone, svc)))
			return
		}
		if d := p.IFR.Dest; p.IFR.On && d != nil && away > 15*geo.Nm && quiet {
			p.Phase = PhLeft
			if d == e.F.Main() {
				p.Phase = PhInbound
				return
			}
			e.say(p, "contact", "", "%s, good day", e.contact(p, d.Name+" Approach", d.Freqs(station.Approach)))
			return
		}
		if p.Reg != "" && p.Svc != "" {
			return
		}
		if away > 10*geo.Nm && quiet {
			p.Phase = PhLeft
			e.say(p, "", "", "leaving %s control zone, resume own navigation, frequency change approved, good day", e.F.Name)
		}
	case PhInbound:
		if p.pad {
			return
		}
		if p.Vector && quiet {
			e.vector(p, o, "")
			return
		}
		if pt := e.F.Point(p.Via); pt != nil && (o.Pos.Sub(pt.Pos).Len() < 0.8*geo.Nm || away < pt.Pos.Sub(e.F.Center()).Len()-0.5*geo.Nm) {
			// Point passed without a report: ATC carries on by itself.
			if p.viaAt.IsZero() {
				p.viaAt = now
			} else if quiet && now.Sub(p.viaAt) > 12*time.Second {
				e.inbound(p, nlu.Parsed{Point: pt.Key})
				return
			}
		}
		e.autoFinal(p, o, quiet)
	case PhPattern:
		if p.Extend {
			if l, _ := o.Leg(e.F, p.Rwy); l == "final" || l == "base" {
				p.Extend = false
			} else if e.squeeze(p, o) == nil && quiet {
				p.Extend = false
				e.say(p, "join", p.Rwy, "turn base now, runway %s, report final", p.Rwy)
			}
		}
		e.autoFinal(p, o, quiet)
	case PhCleared:
		l, d := o.Leg(e.F, p.Rwy)
		if !o.Ground && l == "final" && d < 1.3*geo.Nm && o.Agl(e.F) < 900 && !p.touched {
			if t := e.runwayBusy(p); t != nil && t.GS < 40 || t != nil && d < 0.5*geo.Nm {
				e.goAround(p, "")
				return
			}
			if n, _, gap := e.sequence(p, p.Rwy, d); n > 1 && gap > 0 && gap < 0.5*geo.Nm {
				e.goAround(p, "too close to preceding traffic, ")
				return
			}
		}
		if onRwy {
			p.touched = true
			if p.Kind == "stop" && o.GS < 60 && o.GS > 0 {
				p.Phase, p.Landed = PhRollout, true
				p.stopIFR(false)
				e.say(p, "taxi", "", "%s, %s", e.vacate(p.Rwy), e.whenVacated(p))
				return
			}
		}
		dd, _ := e.F.Rel(p.Rwy, o.Pos)
		if !o.Ground && -dd > 600 && o.VS > 200 && (p.touched || -dd > e.F.Length*0.6) && math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) < 60 && o.Agl(e.F) > 150 {
			// Go-around, touch-and-go or low pass finished.
			if p.IFR.App != "" {
				e.missed(p, "")
				return
			}
			p.Phase, p.touched, p.Pending = PhPattern, false, ""
			e.say(p, "join", p.Rwy, "%s-hand circuit runway %s, report downwind", geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
		}
	}
}

// autoFinal handles a pilot on final who has no clearance yet.
func (e *Engine) autoFinal(p *Pilot, o *traffic.Track, quiet bool) {
	if p.Rwy == "" || o.Ground {
		return
	}
	l, d := o.Leg(e.F, p.Rwy)
	if l != "final" {
		return
	}
	if p.Svc == station.Approach {
		if quiet && d < 8*geo.Nm && e.Once(p, "handoff", time.Minute) {
			e.wrong(p, station.Tower)
		}
		return
	}
	busy := e.runwayBusy(p)
	if d < 0.6*geo.Nm && o.Agl(e.F) < 700 && (busy != nil || e.headOn(p) != nil) {
		if p.gaAt.IsZero() || e.Now().Sub(p.gaAt) > 25*time.Second { // allow time to climb back
			e.goAround(p, "")
		}
		return
	}
	if e.Now().Sub(p.gaAt) < 25*time.Second {
		return
	}
	if _, a, gap := e.sequence(p, p.Rwy, d); a != nil && gap < 1.2*geo.Nm && a.GS < o.GS-15 && quiet && e.Once(p, "slow", 40*time.Second) {
		if gap < 0.6*geo.Nm {
			e.goAround(p, "too close to preceding traffic, ")
			return
		}
		e.say(p, "", "", "reduce to minimum approach speed, preceding %s %d knots slower", traffic.SpokenType(a.Type), phrase.Round(o.GS-a.GS, 10))
		return
	}
	if p.Overhead && o.Agl(e.F) > 1100 {
		return // overhead pass before the break
	}
	if quiet && (p.Pending == "landing" || d < 2.2*geo.Nm && o.Agl(e.F) < 2000) {
		e.landing(p, true)
	}
}

// whenVacated: only leave tower once the runway is vacated.
func (e *Engine) whenVacated(p *Pilot) string {
	s := e.handoff(p, station.Ground, "report runway vacated")
	if strings.HasPrefix(s, "contact ") {
		return "when vacated " + s
	}
	return s
}

// vacate picks the runway exit after a landing.
func (e *Engine) vacate(rwy string) string {
	far, near := e.F.Other(rwy), rwy
	d, c := e.F.Rel(rwy, e.F.HoldPos(far))
	n := e.F.HoldName[e.F.Idx(far)]
	if n == "" {
		return "vacate when able"
	}
	if -d < 1000 { // both exits are behind
		return "backtrack approved, vacate via " + n
	}
	side := "right"
	if c < 0 {
		side = "left"
	}
	if d2, _ := e.F.Rel(rwy, e.F.HoldPos(near)); -d2 > 1000 && e.F.HoldName[e.F.Idx(near)] != "" && e.F.HoldName[e.F.Idx(near)] != n {
		return fmt.Sprintf("vacate %s via %s or %s", side, e.F.HoldName[e.F.Idx(near)], n)
	}
	return "vacate " + side + " via " + n
}

// SetField changes airfield: the air picture is converted, radio contacts start
// from scratch.
func (e *Engine) SetField(f *geo.Airfield) {
	old := e.F
	if f == nil || f == old {
		return
	}
	conv := func(t *traffic.Track) {
		if t == nil {
			return
		}
		t.Pos = f.Local(old.Geo(t.Pos))
		for i := range t.Hist {
			t.Hist[i].P = f.Local(old.Geo(t.Hist[i].P))
		}
	}
	conv(e.Tr.Own)
	for _, l := range []map[string]*traffic.Track{e.Tr.Others, e.Tr.Ships} {
		for _, t := range l {
			conv(t)
		}
	}
	if e.WindOK { // the wind follows the new airfield's declination
		e.WindDir = geo.Norm360(e.WindDir + old.GridVar - f.GridVar)
	}
	e.F, e.Tr.F, e.Force = f, f, ""
	for id, p := range e.Pilots {
		delete(e.Pilots, id)
		n := e.Pilot(id, p.Callsign)
		n.Flight, n.Names, n.Crew, n.Svc, n.IFR = p.Flight, p.Names, p.Crew, p.Svc, p.IFR
		n.Reg, n.Rule, n.Code, n.XP, n.Told = p.Reg, p.Rule, p.Code, p.XP, p.Told
		n.CodeBy, n.M1, n.M4, n.NoMode = p.CodeBy, p.M1, p.M4, p.NoMode
		n.Zone, n.CodeV, n.newZone = p.Zone, p.CodeV, p.newZone
		if station.EnRoute(p.Svc) { // en route, changing the reference airfield interrupts nothing
			n.Phase, n.Greeted, n.Contacted, n.Sent, n.Want, n.Last, n.LastKind, n.LastAt, n.Confirm = p.Phase, p.Greeted, p.Contacted, p.Sent, p.Want, p.Last, p.LastKind, p.LastAt, p.Confirm
		}
	}
}

// Follow picks the nearest airfield as long as no contact is in progress.
func (e *Engine) Follow() bool {
	o := e.Tr.Own
	if o == nil {
		return false
	}
	lat, lon := e.F.Geo(o.Pos)
	f, d := geo.NearestMap(lat, lon, e.Theatre.Map, e.F.Map)
	if e.Theatre.Map != "" && e.F.Map != e.Theatre.Map && f.Map == e.Theatre.Map && (e.Theatre.Sure || !e.busy()) {
		e.SetField(f) // wrong map: every frequency would be wrong
		return true
	}
	if e.busy() || f == e.F.Main() || d > 80*geo.Nm || o.Pos.Sub(e.F.Center()).Len()-d < 2*geo.Nm {
		return false
	}
	e.SetField(f)
	return true
}

// entry picks the zone entry point, or nil if the pilot can join directly.
func (e *Engine) entry(rwy, asked string, o *traffic.Track) *geo.Point {
	c := e.F.Center()
	d := o.Pos.Sub(c).Len()
	if pt := e.F.Point(asked); pt != nil && e.F.Allowed(*pt, rwy) {
		if o.Pos.Sub(pt.Pos).Len() < 2.5*geo.Nm || d < pt.Pos.Sub(c).Len() {
			return nil
		}
		return pt
	}
	if d < 4*geo.Nm {
		return nil
	}
	var best *geo.Point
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
	if best == nil || bd > 1.35*d+geo.Nm || o.Pos.Sub(best.Pos).Len() < 2*geo.Nm || d < best.Pos.Sub(c).Len() {
		return nil
	}
	return best
}

func (e *Engine) toPoint(o *traffic.Track, pt *geo.Point) string {
	v := pt.Pos.Sub(o.Pos)
	return fmt.Sprintf("point %s heading %s, %s", pt.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
}

// Words returns the words to favour in speech recognition.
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
			add(HotName, phrase.Spoken(n))
		}
		add(HotName, phrase.Spoken(p.Callsign))
		if w := strings.Fields(phrase.Spoken(p.Callsign)); len(w) > 0 {
			add(HotName, w[0])
		}
	}
	add(HotName, e.F.Name+" Tower", e.F.Name+" Ground", e.F.Name+" Approach", e.F.Name, geo.ZoneOf[e.F].Civ, geo.ZoneOf[e.F].Mil, e.SideName(station.Awacs), "bogey dope", "picture", "declare", "Marshal", "Hornet ball")
	for _, f := range geo.Fields {
		if f.Map == e.F.Map && f != e.F.Main() && f.Local(e.F.Lat, e.F.Lon).Len() < 150*geo.Nm && len(l) < 40 {
			add(HotName, f.Name)
		}
	}
	for _, p := range e.F.Points {
		add(HotName, "point "+p.Name)
		if !nlu.Directions[p.Key] {
			add(HotName, p.Name)
		}
	}
	for _, r := range []string{e.F.RwyA, e.F.RwyB} {
		add(HotPhrase, "runway "+strings.TrimSpace(phrase.Spoken(r)))
	}
	add(HotPhrase, "gear down", "initial", "on final", "downwind", "overhead break", "touch and go", "going around", "ready for departure", "ready for line-up", "request taxi", "request landing", "runway vacated", "holding short", "in sight", "nautical miles")
	return l
}

var HotName, HotPhrase = 1.0, 0.7

// whenReady specifies when to call, if another position takes over.
func (e *Engine) whenReady(p *Pilot) string {
	if p.Svc == station.Ground {
		return " when ready"
	}
	return ""
}

// Accepted gathers the callsigns the pilot may use.
func (p *Pilot) Accepted() string {
	return strings.Join(slices.Concat([]string{p.Callsign}, p.Names, p.Crew), "|")
}

// question picks, when the phrase stays unclear, the shortest question that
// unblocks the situation, instead of asking to repeat everything. guess is the
// request retained if the pilot answers "affirm".
func (e *Engine) question(p *Pilot, q nlu.Parsed) (ask, guess string) {
	heard := q.Request || q.Callsign != "" || q.Station != nil || q.Svc != ""
	if !heard && p.misses < 2 {
		return "", "" // nothing recognisable: plain say again
	}
	o := e.track(p)
	switch {
	case o == nil:
	case p.Phase == PhRollout && !o.OnRunway(e.F):
		return "confirm runway vacated", "vacated"
	case p.Phase == PhHold:
		return strings.Replace(e.readyCall(p), "report", "confirm", 1), "ready"
	case p.Phase == PhNew && o.Ground, p.Phase == PhStart:
		return "say your request, start-up or taxi", ""
	case p.Phase == PhTaxi:
		return e.readyCall(p), ""
	case p.Phase == PhInbound, p.Phase == PhPattern:
		return "say your position", ""
	case !o.Ground && p.Phase == PhNew:
		return "say your position and intentions", ""
	case !o.Ground && p.Phase == PhDep:
		return "say your intentions", ""
	}
	return "", ""
}
