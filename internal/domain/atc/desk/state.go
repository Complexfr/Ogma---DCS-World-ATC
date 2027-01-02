package desk

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// State is the airfield, the aircraft and the settings, common to all positions.
type State struct {
	Ports
	F       *geo.Airfield
	Theatre geo.Theatre // mission map
	Tr      *traffic.Traffic
	WindDir float64 // magnetic, where the wind comes from
	WindKt  float64
	WindOK  bool
	QNH     float64       // hPa, 0 if unknown
	InHg    bool          // inches of mercury only
	HPa     bool          // hectopascals only; otherwise both, the aircraft's own first
	Force   string        // runway forced by the user
	useF    *geo.Airfield // airfield and runways in use, as last chosen
	useArr  string
	useDep  string
	Pilots  map[string]*model.Pilot
	Side    map[string]*model.Pilot // contacts with the AWACS and the carrier
	Said    string                  // pilot's phrase, before translation
	CV      model.Boat
	French  bool            // civil positions in French
	Did     map[string]bool // steps completed, during an exercise
	Awacs   string          // AWACS callsign, empty: Magic
	OnAir   bool            // the pilot transmits on known frequencies
	Air     *AirReports     // birds and weather reported by pilots
	Down    []Down          // ejected crews reported
	Cas     *model.Cas
	LastPos geo.Vec
	IaHolds map[string]IaHold
	Peers   []*State // engines of the other players, Shared mode
	TOD     float64  // mission time, in seconds
	TODAt   time.Time
}

// Ports are the only ways out of the engine: it decides, the application carries
// out. A test replaces them with plain functions.
type Ports struct {
	Now   func() time.Time
	Out   func(p *model.Pilot, text string)        // ATC speaks
	Miss  func(p *model.Pilot, heard, norm string) // phrase not understood
	Grade func(p *model.Pilot, g model.Grade)      // phraseology score

	// Nil when nobody listens.
	Lost  func(p *model.Pilot)                              // out of radio range
	Teach func(p *model.Pilot, svc, norm, in string, w int) // phrase to remember
	Light func(color, mean string)                          // light signal from the tower
	Order func(verb string, args ...string)                 // orders to AI aircraft
	Camp  func(e *State, bears func(geo.Vec) string) string // campaign mission, told by the AWACS
	Human func(*traffic.Track) bool                         // a player's aircraft, never given orders
}

func (e *State) Pilot(id, callsign string) *model.Pilot {
	callsign = strings.Join(strings.Fields(strings.ReplaceAll(callsign, "|", " ")), " ") // "|" separates the accepted names
	p := e.Pilots[id]
	if p == nil {
		p = &model.Pilot{ID: id, Phase: model.PhNew, Kind: "stop", Flight: 1}
		e.Pilots[id] = p
	}
	p.Callsign = callsign
	for _, m := range []*map[string]time.Time{&p.Told, &p.Visual, &p.Mates} {
		if *m == nil {
			*m = map[string]time.Time{}
		}
	}
	return p
}

func (e *State) Track(p *model.Pilot) *traffic.Track { return e.Tr.Own }

func (e *State) Tail(rwy string) float64 {
	if !e.WindOK {
		return 0
	}
	return -e.WindKt * math.Cos((e.WindDir+e.F.MagVar-e.F.RwyHdg(rwy))*geo.Rad)
}

// ---- Situation -----------------------------------------------------------

func (e *State) Others(p *model.Pilot) []*traffic.Track {
	var l []*traffic.Track
	wing := e.Wingmen(p)
	for _, t := range e.Tr.List() {
		if wing[t.ID] {
			continue // same flight: ATC only talks to the lead
		}
		if at, ok := p.Gone[t.ID]; ok && t.GS < 5 && t.Pos.Sub(at).Len() < 25 && !e.PeerIn(t, model.PhLineup, model.PhTakeoff, model.PhRollout) {
			continue // the pilot sees the runway clear, and this position is not moving
		}
		if p.Mates[t.ID] != (time.Time{}) && e.Now().Sub(p.Mates[t.ID]) > config.Spacing.FormationTime && !e.PeerIn(t, model.PhInbound, model.PhPattern, model.PhCleared, model.PhRollout, model.PhLineup, model.PhTakeoff) {
			continue
		}
		l = append(l, t)
	}
	return l
}

// Holder is another player's aircraft cleared to line up or take off here, still
// on the ground: the runway is theirs.
func (e *State) Holder() *traffic.Track {
	for _, x := range e.Peers {
		if x == e || x.F != e.F || x.Tr.Own == nil || !x.Tr.Own.Ground {
			continue
		}
		for _, p := range x.Pilots {
			if p.Contacted && (p.Phase == model.PhTakeoff || p.Phase == model.PhLineup) {
				return x.Tr.Own
			}
		}
	}
	return nil
}

// PeerIn says whether this aircraft belongs to another player who talks to ATC and
// is in one of these phases.
func (e *State) PeerIn(t *traffic.Track, phases ...string) bool {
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

// Called says whether the called airfield can be reached from here.
func (e *State) Called(f *geo.Airfield) bool {
	o := e.Tr.Own
	if o == nil {
		return f.Map == e.F.Map
	}
	return f.Local(e.F.Geo(o.Pos)).Sub(f.Center()).Len() < config.Radio.Around
}

// VecFt gives a vectoring altitude: height above the airfield, rounded.
func (e *State) VecFt(above float64) int {
	return int(math.Round((above+e.F.ElevFt)/500) * 500)
}

// ---- Continuous monitoring -------------------------------------------------

func (e *State) Once(p *model.Pilot, key string, every time.Duration) bool {
	if e.Now().Sub(p.Told[key]) < every {
		return false
	}
	p.Told[key] = e.Now()
	return true
}

// Rebase puts the positions kept here in the frame of another airfield, which becomes the
// reference: what has not moved must stay where it is.
func (e *State) Rebase(f *geo.Airfield) {
	old := e.F
	conv := func(v *geo.Vec) { *v = f.Local(old.Geo(*v)) }
	track := func(t *traffic.Track) {
		if t == nil {
			return
		}
		conv(&t.Pos)
		for i := range t.Hist {
			conv(&t.Hist[i].P)
		}
	}
	track(e.Tr.Own)
	for _, l := range []map[string]*traffic.Track{e.Tr.Others, e.Tr.Ships} {
		for _, t := range l {
			track(t)
		}
	}
	if e.Cas != nil {
		conv(&e.Cas.Pos)
	}
	conv(&e.LastPos)
	e.F, e.Tr.F = f, f
}

// SetField changes airfield: the air picture is converted, radio contacts start
// from scratch.
func (e *State) SetField(f *geo.Airfield) {
	old := e.F
	if f == nil || f == old {
		return
	}
	e.Rebase(f)
	if e.WindOK { // the wind follows the new airfield's declination
		e.WindDir = geo.Norm360(e.WindDir + old.GridVar - f.GridVar)
	}
	e.Force = ""
	for id, p := range e.Pilots {
		delete(e.Pilots, id)
		n := e.Pilot(id, p.Callsign)
		n.Flight, n.Names, n.Crew, n.Svc, n.IFR = p.Flight, p.Names, p.Crew, p.Svc, p.IFR
		n.Reg, n.Rule, n.Code, n.XP, n.Told = p.Reg, p.Rule, p.Code, p.XP, p.Told
		n.CodeBy, n.M1, n.M4, n.NoMode = p.CodeBy, p.M1, p.M4, p.NoMode
		n.Zone, n.CodeV, n.NewZone = p.Zone, p.CodeV, p.NewZone
		n.Next, n.Home, n.Served, n.Aside, n.Border, n.ZoneAt, n.Entered = p.Next, p.Home, p.Served, p.Aside, p.Border, p.ZoneAt, p.Entered
		n.UrgentAt, n.Hung = p.UrgentAt, p.Hung // true of the aircraft, wherever it goes
		if station.EnRoute(p.Svc) { // en route, changing the reference airfield interrupts nothing
			n.Phase, n.Greeted, n.Contacted, n.Sent, n.Want, n.Last, n.LastKind, n.LastAt, n.Confirm = p.Phase, p.Greeted, p.Contacted, p.Sent, p.Want, p.Last, p.LastKind, p.LastAt, p.Confirm
			n.Recent = p.Recent
		}
	}
}

func (e *State) ToPoint(o *traffic.Track, pt *geo.Point) string {
	v := pt.Pos.Sub(o.Pos)
	return fmt.Sprintf("point %s heading %s, %s", pt.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
}

// AWACS callsign: the mission's, read by OgmaHook.lua, unless the pilot has
// written one.

func (e *State) SideName(svc string) string {
	if svc == station.Awacs && e.Awacs != "" {
		return e.Awacs
	}
	return station.SideNames[svc]
}

// carrier returns the nearest friendly carrier.
func (e *State) Ship() *traffic.Track {
	o := e.Tr.Own
	var best *traffic.Track
	for _, t := range e.Tr.Ships {
		if t.Land || !model.ReCarrier.MatchString(t.Type) || o != nil && o.Side != "" && t.Side != "" && t.Side != o.Side {
			continue
		}
		if best == nil || o != nil && t.Pos.Sub(o.Pos).Len() < best.Pos.Sub(o.Pos).Len() {
			best = t
		}
	}
	if best != nil && o != nil && best.Pos.Sub(o.Pos).Len() > config.Radio.Around {
		return nil
	}
	return best
}

// Clock is the mission time, or the PC's if DCS does not give it.
func (e *State) Clock(t time.Time) time.Time {
	if e.TODAt.IsZero() {
		return t
	}
	return time.Date(2000, 1, 1, 0, 0, int(e.TOD), 0, time.UTC).Add(t.Sub(e.TODAt))
}

func (e *State) Night() bool {
	if e.TODAt.IsZero() {
		return false
	}
	h := e.Clock(e.Now()).Hour()
	return h < config.Weather.DayFrom || h >= config.Weather.DayTo
}

func (e *State) IsHeld(svc string) bool { return e.Air != nil && e.Air.Held[SeatKey(e, svc)] }

var reMileCall = regexp.MustCompile(`(?i)(\d+) (?:mile|nautiques?|milles?) (?:en )?(final|initial)`)

// Reached tells whether the aircraft really is where the phrase says.
func (e *State) Reached(p *model.Pilot, s string) bool {
	o := e.Tr.Own
	if o == nil || p.Rwy == "" {
		return true
	}
	leg, d := o.Leg(e.F, p.Rwy)
	low := strings.ToLower(s)
	if m := reMileCall.FindStringSubmatch(s); m != nil {
		n, _ := strconv.ParseFloat(m[1], 64)
		x, _ := e.F.Rel(p.Rwy, o.Pos)
		return x < (n+0.6)*geo.Nm && (leg == "final" || m[2] == "initial")
	}
	for k, w := range map[string]string{"downwind": "downwind", "vent arrière": "downwind", "base": "base", "final": "final"} {
		if strings.Contains(low, k) {
			return leg == w && (w != "final" || d < config.Circuit.Final)
		}
	}
	return true
}

// did remembers an understood request, for the exercises.
func (e *State) MarkDid(in string) {
	if e.Did != nil {
		e.Did["i:"+in] = true
	}
}

// ---- Formation ---------------------------------------------------------------

// Wingmen recognises the announced wingmen: same type, closest to the leader,
// within 1.5 miles in flight or 400 m on the ground. After taking off one behind
// the other, they have a few minutes to join up.
func (e *State) Wingmen(p *model.Pilot) map[string]bool {
	o := e.Track(p)
	if p.Flight < 2 || p.Split || o == nil {
		return nil
	}
	lim := config.Spacing.MateRange
	if o.Ground {
		lim = 400
	}
	var l []*traffic.Track
	for _, t := range e.Tr.List() {
		r, h := lim, 2500.0
		if now := e.Now(); !o.Ground && now.Sub(o.GndAt) < config.Spacing.JoinTime && now.Sub(t.GndAt) < config.Spacing.JoinTime {
			r, h = config.Spacing.JoinRange, 6000
		}
		if t.Pos.Sub(o.Pos).Len() < r && t.Alike(o) && math.Abs(t.AltFt-o.AltFt) < h {
			l = append(l, t)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Pos.Sub(o.Pos).Len() < l[j].Pos.Sub(o.Pos).Len() })
	m := map[string]bool{}
	for _, t := range l[:min(len(l), p.Flight-1)] {
		m[t.ID] = true
	}
	return m
}

// toField returns the position of an airfield in the active airfield's coordinates.
func (e *State) FieldPos(f *geo.Airfield) geo.Vec {
	lat, lon := f.Geo(f.Center())
	return e.F.Local(lat, lon)
}

// Helicopters: departure from present position and landing straight on the ramp,
// without using the runway.

// HeloPad: helicopter landed off the runway.
func HeloPad(f *geo.Airfield, o *traffic.Track) bool {
	return o != nil && o.Ground && o.Kind().Helicopter && !o.OnRunway(f)
}

// ---- Shift change --------------------------------------------------------------

// Shift is a position's turn of duty: the voice and the personality change.
type Shift struct {
	N  int
	At time.Time // next shift change
}

func SeatKey(e *State, svc string) string {
	if svc == "" {
		svc = station.Tower
	}
	if station.IsSide(svc) || station.EnRoute(svc) {
		return e.F.Map + "|" + svc
	}
	return e.F.Main().Name + "|" + svc
}

// ---- AI traffic on hold ----------------------------------------------------------

type IaHold struct {
	Name string
	Call string
	At   time.Time
}

// ---- Ejected crews ---------------------------------------------------------------

// Down is a reported position, common to all players in Shared mode.
type Down struct {
	Map      string
	Lat, Lon float64
}

type airNote struct {
	f    *geo.Airfield
	at   time.Time
	text string
	kind string
}

// SidePilot returns the contact with a station without an airfield.
func (e *State) SidePilot(svc string) *model.Pilot {
	id := station.Boat
	if station.OwnStation(svc) {
		id = svc
	}
	p := e.Side[id]
	if p == nil {
		p = &model.Pilot{ID: id, Told: map[string]time.Time{}, Visual: map[string]time.Time{}, Mates: map[string]time.Time{}}
		e.Side[id] = p
	}
	if own := e.Pilots["own"]; own != nil {
		p.Names, p.Crew, p.Flight = own.Names, own.Crew, own.Flight
		if p.Callsign == "" {
			p.Callsign = own.Callsign
		}
	}
	return p
}

// Slotted: this pilot still counts for slots.
func (e *State) Slotted(p *model.Pilot) bool {
	if !p.Contacted || p.Slot == nil || p.Slot.F != e.F || e.Now().Sub(p.Slot.At) > config.Slots.Late {
		return false
	}
	if p.Slot.Arr {
		return p.Phase == model.PhInbound || p.Phase == model.PhPattern || p.Phase == model.PhCleared
	}
	return p.Phase == model.PhNew || p.Phase == model.PhStart || p.Phase == model.PhTaxi || p.Phase == model.PhHold || p.Phase == model.PhLineup
}

type Surprise struct {
	Next  time.Time // no surprise before this
	Kind  string    // "detresse", "piste", "ferme"; empty: none in progress
	Strip *geo.Airfield
	Why   string
	Call  string // aircraft in distress
	From  time.Time
	Until time.Time
}

// ---- Controller side -----------------------------------------------------

func (e *State) HoldPos(p *model.Pilot, rwy string) geo.Vec {
	if p.Hold != nil && p.HoldRwy == rwy {
		return p.Hold.Pos
	}
	return e.F.HoldPos(rwy)
}

// At gives the position of the player, or that of the airfield.
func (e *State) At() (lat, lon float64) {
	if o := e.Tr.Own; o != nil {
		return e.F.Geo(o.Pos)
	}
	return e.F.Lat, e.F.Lon
}

func (e *State) Busy() bool {
	for _, p := range e.Pilots {
		if p.Contacted && p.Phase != model.PhLeft && p.Phase != model.PhEnroute && !(p.Phase == model.PhNew && !p.Greeted) {
			return true
		}
	}
	return false
}

// Zone is that of the agency in contact, otherwise that of the nearest airfield.
func (e *State) Zone(p *model.Pilot) *geo.Zone {
	if p != nil && p.Zone != nil && p.Zone.Map == e.F.Map && (station.EnRoute(p.Svc) || station.EnRoute(p.Sent)) {
		return p.Zone
	}
	return geo.ZoneOf[e.F]
}

// NextStation names the position the pilot was handed off to, with its main frequency.
func (e *State) NextStation(p *model.Pilot) (name, freq string) {
	z := e.Zone(p)
	if p.Next != nil && p.Next.Map == e.F.Map {
		z = p.Next
	}
	if station.EnRoute(p.Sent) && len(z.Freqs(p.Sent)) > 0 {
		return z.Station(p.Sent), station.Mhz(z.Freqs(p.Sent)[:1])
	}
	return e.Station(p, p.Sent), e.F.FreqText(p.Sent)
}

// Station names the position talking to the pilot.
func (e *State) Station(p *model.Pilot, svc string) string {
	if station.IsSide(svc) {
		return e.SideName(svc)
	}
	if station.EnRoute(svc) {
		return e.Zone(p).Station(svc)
	}
	return e.F.Name + " " + station.Names[svc]
}
