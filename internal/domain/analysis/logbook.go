package analysis

import (
	"encoding/json"
	"log"
	"slices"
	"time"

	"ogma/internal/domain/port"
)

// Logbook: what the pilot has achieved in DCS, and the qualifications that follow
// from it. It survives the deletion of flights, of which sixty at most are kept.

const (
	LbVFR    = "vfr"
	LbIFR    = "ifr"
	LbBoat   = "bateau"
	LbTanker = "ravitaillement"

	LbPass = 7.0 // grade from which an attempt counts
	LbMax  = 3000
	lbDays = 90 // beyond this, the qualification needs refreshing
)

type LogEntry struct {
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"`
	Plane string    `json:"plane"`
	Field string    `json:"field"` // airfield, carrier or tanker
	Score float64   `json:"score"`
	Text  string    `json:"text"`
}

type Logbook struct {
	file port.Storage
	L    []LogEntry
}

func LoadLogbook(f port.Storage) *Logbook {
	b := &Logbook{file: f}
	if d, err := f.Load(); err == nil && json.Unmarshal(d, &b.L) != nil {
		b.L = nil
	}
	return b
}

func (b *Logbook) Add(x LogEntry) {
	if b.L = append(b.L, x); len(b.L) > LbMax {
		b.L = b.L[len(b.L)-LbMax:]
	}
	b.Save()
}

func (b *Logbook) Save() {
	d, _ := json.Marshal(b.L)
	if err := b.file.Save(d); err != nil {
		log.Print("logbook: ", err)
	}
}

// Qualif says what it takes to qualify: n successful attempts, at places locations.
type Qualif struct {
	Kind, Title, Need string
	N, Places         int
}

var Qualifs = []Qualif{
	{LbVFR, "VFR", "Cinq arrivées à vue notées 7 ou plus, sur deux aérodromes au moins.", 5, 2},
	{LbIFR, "IFR", "Trois approches aux instruments notées 7 ou plus.", 3, 1},
	{LbBoat, "Porte-avions", "Cinq appontages notés 7 ou plus.", 5, 1},
	{LbTanker, "Ravitaillement", "Trois positions tenues derrière un ravitailleur, notées 7 ou plus.", 3, 1},
}

// QState is the progress of a qualification.
type QState struct {
	Kind   string     `json:"kind"`
	Title  string     `json:"title"`
	Need   string     `json:"need"`
	Done   int        `json:"done"`
	N      int        `json:"n"`
	Places int        `json:"places"` // locations still missing
	Got    *time.Time `json:"got,omitempty"`
	Stale  bool       `json:"stale"`
}

func (b *Logbook) State(q Qualif, now time.Time) QState {
	s := QState{Kind: q.Kind, Title: q.Title, Need: q.Need, N: q.N}
	where := map[string]bool{}
	var last time.Time
	for _, x := range b.L {
		if x.Kind != q.Kind || x.Score < LbPass {
			continue
		}
		s.Done, last = s.Done+1, x.At
		where[x.Field] = true
		if s.Got == nil && s.Done >= q.N && len(where) >= q.Places {
			at := x.At
			s.Got = &at
		}
	}
	s.Places = max(0, q.Places-len(where))
	s.Stale = s.Got != nil && now.Sub(last) > lbDays*24*time.Hour
	return s
}

func (b *Logbook) View(now time.Time) any {
	q := []QState{}
	for _, x := range Qualifs {
		q = append(q, b.State(x, now))
	}
	l := slices.Clone(b.L)
	slices.Reverse(l)
	if len(l) > 200 {
		l = l[:200]
	}
	if l == nil {
		l = []LogEntry{}
	}
	return map[string]any{"quals": q, "last": l, "n": len(b.L)}
}

// ---- In-flight tracking ---------------------------------------------------------

// Leg is the current leg, from one touchdown to the next.
type Leg struct {
	Sum, N  int  // graded messages
	Ifr     bool // instrument approach flown
	Clear   bool // cleared to land
	bolters int
	Tank    string    // tanker followed
	Held    float64   // seconds in position behind it
	Drift   float64   // sum of the speed deviations, in knots
	TankAt  time.Time // last measurement in position
}

func (g *Leg) Radio() float64 { return float64(g.Sum) / float64(max(1, g.N)) }

// Position held behind a tanker. DCS does not say whether fuel is flowing: Ogma
// measures position keeping, not contact.
const (
	TankHold = 60.0 // seconds for an attempt to count
	TankGone = 45 * time.Second
)
