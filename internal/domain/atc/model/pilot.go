package model

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Pilot is a pilot in radio contact.
type Pilot struct {
	ID, Callsign string   // Callsign: the callsign ATC uses
	Names        []string // other accepted callsigns, including the player's name
	Crew         []string // names of the other crew members
	Svc          string   // position in contact; "": a single one for everything
	Phase        string
	GaAt         time.Time // last go-around ordered
	Rwy          string    // runway of the current operation
	Kind         string    // "stop", "tg" or "low"
	Circuits     bool
	Slot         *Slot // reserved departure or arrival time
	Overhead     bool
	Flight       int
	Split        bool   // flight split for the approach
	Tank         string // tanker to join
	TankAt       time.Time
	TankNear     bool
	Pending      string // "takeoff" or "landing": deferred clearance
	Extend       bool   // extended downwind
	Vector       bool
	Alert        bool      // on ground alert for the AWACS
	Ranged       bool      // cleared into the range
	SpotAt       time.Time // last impact called
	Hung         string    // hung ordnance: "live" or "inert"
	Cable        bool      // cable arrestment requested
	Nordo        bool      // no-radio flight, light signals
	NordoAir     bool
	NordoOut     bool
	Signal       string // last light signal
	Pad          bool   // helicopter: lands directly on the parking spot

	Via       string // assigned entry point, to be reported
	ViaAt     time.Time
	Local     string // local departure requested
	Exit      string // exit point requested
	Greeted   bool
	ClearAt   time.Time
	Std       bool        // above the transition altitude, standard setting
	Rush      bool        // immediate takeoff requested
	Last      string      // last message, without the callsign
	Wrong     *Correction // wrong readback, not yet put right
	Recent    []Told      // last messages, the newest last
	Said      string      // last message from the pilot
	LastKind  string
	LastRwy   string
	LastAt    time.Time
	Msgs      int   // messages said to the pilot: tells whether one being spoken is still the last
	Airs      []Air // last of them that were heard, the newest last
	Replied   bool  // the pilot has spoken since the last message
	LastBy    Sender
	Misses    int
	TalkAt    time.Time // last message from the pilot
	UrgentAt  time.Time // distress or minimum fuel declared
	Confirm   *nlu.Parsed
	Unclear   []nlu.Unclear // missed phrases, to be tied to the next one
	Taught    nlu.Taught    // last phrase understood through learning
	VecAt     time.Time
	VecHdg    float64
	VecAlt    int
	VecStage  int
	Told      map[string]time.Time
	Visual    map[string]time.Time
	Mates     map[string]time.Time
	Gone      map[string]geo.Vec // positions the pilot has contradicted: "runway is clear"
	Adv       string
	Touched   bool
	Contacted bool

	Hold      *geo.TaxiRoute // route given on the ground
	HoldRwy   string
	Cross     []geo.Crossing // runways to cross on the route, each by its nearest end
	Crossed   bool           // the first one is cleared
	WrongAt   time.Time      // lined up with another runway since
	CrossSide float64        // side of that runway it was last seen on
	CrossOn   bool           // it is on that runway
	Emerg     int            // emergency code already handled
	Stand     *geo.Vec       // parking spot at departure
	StrayAt   time.Time
	Landed    bool

	Sent     string      // position it has just been handed off to
	From     string      // position that handed it off here, for as long as the phase lasts
	Want     *nlu.Parsed // request to be picked up by the next position
	New      bool        // first message on this position
	IFR      IFR
	Reg      string    // CAG, CAM or ""
	Rule     string    // station.Visual, Instrument or Tactical
	Zone     *geo.Zone // en-route control region
	NewZone  bool      // changes unit without changing service
	Next     *geo.Zone // region it has just been handed off to
	Home     string    // service to go back to after a sector of the player
	Served   *geo.Zone // flight information service opened here
	Aside    *geo.Zone // sector left on request, to ask for another service
	Border   time.Time // heading for a border since
	ZoneAt   time.Time // first call to the region
	Entered  bool      // it has been inside the region since
	CodeV    bool      // common VFR code
	Code     string    // assigned transponder code
	codes    []string  // codes already given
	CodeBy   string    // unit that gave it
	M1       string    // mode 1 code to check
	M4       bool      // mode 4 to check
	NoMode   string    // modes the pilot says they do not have
	XP       XPDR
	Pre      string // to say at the start of the next message
	CircleTo string // runway to land on after an approach to the opposite one
	Alerted  string // kind of scramble under way: "alpha" or "tango"
	Svfr     bool   // warned that the weather is below VFR minimums
	Fix      string // correction to say: wrong pressure given
	FixBad   string
	FixAt    time.Time
	Hail     string // position called by the pilot, without frequency checking
}

// Accepted gathers the callsigns the pilot may use.
func (p *Pilot) Accepted() string {
	return strings.Join(slices.Concat([]string{p.Callsign}, p.Names, p.Crew), "|")
}

func (p *Pilot) Want0(intent, app string) *nlu.Parsed {
	n := "request precision radar approach"
	if app == AppILS {
		n = "request ils approach"
	}
	return &nlu.Parsed{Intent: intent, Score: 1, Request: true, Runway: p.Rwy, Norm: n}
}

// StopIFR drops the approach in progress, and the circling after it; keep retains the flight plan.
func (p *Pilot) StopIFR(keep bool) {
	i := p.IFR
	p.IFR, p.CircleTo = IFR{}, ""
	if keep {
		p.IFR = IFR{On: i.On, Dest: i.Dest, Level: i.Level, Out: i.Out}
	}
}

// Due is true when the last ATC message expects a readback.
func (p *Pilot) Due(now time.Time) bool { return !p.Replied && p.Expects(now) }

// Expects is the same, whatever the pilot has answered since.
func (p *Pilot) Expects(now time.Time) bool {
	return p.LastKind != "" && now.Sub(p.LastAt) < config.Talk.Readback && ReadbackText(p.Last) != ""
}

// Air is when a message of ATC was heard; To is zero as long as it is not over.
type Air struct {
	Nth      int
	From, To time.Time
}

// Sender is the position that said a message: its seat, and its region en route.
type Sender struct{ Seat, Zone string }

// Telling notes that a new message is the last one, which the pilot has not answered yet.
func (p *Pilot) Telling(by Sender) { p.Msgs, p.Replied, p.LastBy = p.Msgs+1, false, by }

// Airing notes that message number nth starts to be heard, or shown if there is no voice. Every way to say
// a message calls it, then Aired: one held for the person who controls, or queued, comes out long after Telling.
// What the pilot said meanwhile answered an earlier one.
func (p *Pilot) Airing(nth int, now time.Time) {
	p.Airs = append(p.Airs[max(0, len(p.Airs)-config.Talk.Recalled+1):], Air{Nth: nth, From: now})
	if nth == p.Msgs {
		p.Replied = false
	}
}

// Aired notes that message number nth is over.
func (p *Pilot) Aired(nth int, now time.Time) {
	for i := range p.Airs {
		if x := &p.Airs[i]; x.Nth == nth && x.To.IsZero() {
			x.To = now
		}
	}
}

// heard tells when message number nth was last on the air.
func (p *Pilot) heard(nth int) (x Air, ok bool) {
	for _, a := range p.Airs {
		if a.Nth == nth {
			x, ok = a, true
		}
	}
	return
}

// Asks gives the request that ATC waits to have confirmed, nil if there is none, or if it is too late. The
// proposal of a model is also over once ATC has said something else: a yes would answer that.
func (p *Pilot) Asks(now time.Time) *nlu.Parsed {
	c := p.Confirm
	if c == nil || now.Sub(p.LastAt) >= config.Talk.Answer || c.Aided && c.Asked != p.Msgs {
		return nil
	}
	return c
}

// Answers tells whether a message that began then may answer the question c: what the pilot said before the end of
// it answers something else (docs/adr/0014). began is zero if it is unknown.
func (p *Pilot) Answers(c nlu.Parsed, began time.Time) bool {
	x, ok := p.heard(c.Asked)
	return ok && (began.IsZero() || !x.To.IsZero() && !began.Before(x.To))
}

// Began tells whether the question c has been heard, or is being heard.
func (p *Pilot) Began(c nlu.Parsed) bool {
	_, ok := p.heard(c.Asked)
	return ok
}

// Grade marks text; last is the instruction to read back, empty if there is none.
func (p *Pilot) Grade(text string, q nlu.Parsed, last string, first bool) Grade {
	g := Grade{Score: 10, Echo: last != "" && !q.Request && q.Intent != "sayagain", First: first, Again: q.Intent == "sayagain"}
	t := nlu.PlainText(text)
	if q.Score < config.Hearing.Heard && last == "" {
		g.lose(5, "incompris", "Ogma n'a pas compris. Fais plus court : indicatif, puis demande.")
	}
	if q.Callsign == "" {
		g.lose(3, "indicatif", "Donne ton indicatif : « "+p.Callsign+" ».")
	}
	if first && q.Station == nil && q.Svc == "" && !nlu.ReMagic.MatchString(t) && !nlu.ReMarshal.MatchString(t) && !nlu.ReBoat.MatchString(t) && !nlu.ReBoatApp.MatchString(t) {
		g.lose(1, "station", "Au premier appel, nomme la station.")
	}
	if last != "" && !q.Request {
		var miss []string
		for _, m := range reMust.FindAllStringSubmatch(StripAgain(last), -1) {
			v := m[1] + m[2] + m[3] + m[4]
			said := strings.ReplaceAll(q.Norm, " ", "")
			alt := strings.TrimLeft(strings.TrimRight(v, "LRC"), "0")
			if m[3] != "" && strings.HasSuffix(v, "000") {
				alt = strings.TrimSuffix(v, "000")
			}
			if alt != "" && !strings.Contains(said, alt) {
				if x := reTen.Replace(m[0]); !slices.Contains(miss, x) {
					miss = append(miss, x)
				}
			}
		}
		if len(miss) > 0 {
			g.lose(min(2*len(miss), 5), "collationnement", "Répète aussi : "+strings.Join(miss, ", ")+".")
		}
	}
	for _, x := range looseWords {
		if x.re.MatchString(t) {
			g.lose(1, "mots", x.tip)
		}
	}
	if len(strings.Fields(t)) > 32 {
		g.lose(1, "long", "Message long : fais-en deux.")
	}
	return g
}

// Squawk draws a code this pilot has not had recently.
func (p *Pilot) Squawk() string {
	for {
		s := NewSquawk()
		if slices.Contains(p.codes, s) {
			continue
		}
		if p.codes = append(p.codes, s); len(p.codes) > 30 {
			p.codes = p.codes[1:]
		}
		return s
	}
}

// Told is a message the controller said to the pilot.
type Told struct {
	Text string
	At   time.Time
}

// Correction is a wrong readback that the controller waits to hear right.
type Correction struct {
	Told, Kind, Rwy string // the instruction
	Say             string // the values to say again
	Reply           string // the correction as it was said
	Again           int    // times said again without an answer
}
