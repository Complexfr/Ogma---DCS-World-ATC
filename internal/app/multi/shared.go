package multi

import (
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/cockpit"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

type Shared struct {
	verTold map[string]bool // Ogmas of another version already reported
	A       *Sharing
	Net     *srs.Net
	Seats   map[string]*Seat
	world   map[string]seenObs
	ships   map[string]seenObs
	in      chan srs.Talk
	voice   sync.Mutex
	atis    map[*geo.Airfield]*atc.Engine
	runs    map[srs.Tuning]*atisRun

	Vote    srs.Election
	told    string        // last controller announced
	Shared  int           // aircraft known by the other Ogmas
	located []string      // and their pilots
	Grp     *srs.Friends  // with friends mode, nil in Shared
	Talks   []*model.Talk // exchanges of the other aircraft, to be transmitted
}

func (s *Shared) engine(x *Seat) *atc.Engine {
	if x.Host {
		return s.A.E
	}
	return x.Eng
}

func (s *Shared) pilot(x *Seat) *model.Pilot {
	if x.Host {
		return s.A.Own()
	}
	return x.Eng.Pilots["own"]
}

func (s *Shared) feed(x *Seat, o traffic.Obs, at time.Time) {
	if x.is(o) {
		x.Eng.Tr.SetOwn(o, at)
		return
	}
	x.Eng.Tr.Put(o, at)
}

// Put distributes a position received from DCS to all players (lock held).
func (s *Shared) Put(o traffic.Obs, now time.Time, ship bool) {
	if ship {
		s.ships[o.ID] = seenObs{o: o, at: now}
	} else {
		s.world[o.ID] = seenObs{o: o, at: now}
	}
	for _, x := range s.Seats {
		if x.Host {
			continue
		}
		if ship {
			x.Eng.Tr.PutShip(o, now)
		} else {
			s.feed(x, o, now)
		}
	}
}

// weather copies the wind and pressure known by the host.
func (s *Shared) weather(e *atc.Engine) {
	m := s.A.E
	e.Tasks.Missions, e.Slips, e.Relief = m.Tasks.Missions, m.Slips, m.Relief
	e.Surprises.Surprise, e.Surprises.Often, e.Camp = m.Surprises.Surprise, m.Surprises.Often, m.Camp
	e.French, e.Zones.NoFly, e.Air, e.Ranges.Book, e.Codes.Auth = m.French, m.Zones.NoFly, m.Air, m.Ranges.Book, m.Codes.Auth
	e.Wx, e.Presets, e.Guest = m.Wx, m.Presets, true
	e.Awacs = m.Awacs
	e.InHg, e.HPa = m.InHg, m.HPa
	e.WindOK, e.WindKt, e.QNH, e.TOD, e.TODAt = m.WindOK, m.WindKt, m.QNH, m.TOD, m.TODAt
	e.WindDir = geo.Norm360(m.WindDir + m.F.GridVar - e.F.GridVar)
}

// Tick keeps the engines running, once a second (lock held).
func (s *Shared) Tick(now time.Time) {
	a := s.A
	s.linkTick(now)
	peers := s.Peers()
	if !s.Active() {
		peers = nil // another one is controlling: no radio listened to
	}
	s.CrewTick(peers, now)
	want, atis := s.listened(peers)
	if s.Grp == nil {
		s.Net.Listen(want)
	} else {
		clear(atis) // everyone hears it from their own Ogma
	}
	s.forget(now)
	s.followPlayers()
	var all []*desk.State
	for k, x := range s.Seats {
		if now.Sub(x.Talked) > config.Multi.EngineLife {
			delete(s.Seats, k)
			continue
		}
		all = append(all, s.engine(x).State)
	}
	a.E.Peers = nil
	for _, x := range s.Seats {
		s.seatTick(x, all)
	}
	s.AirTalk(now)
	for t, side := range atis {
		s.atisOn(t, side, now)
	}
}

// listened lists the ATC frequencies the players listen to, by coalition, and those of an
// ATIS (lock held).
func (s *Shared) listened(peers []srs.Peer) (want map[int][]srs.Tuning, atis map[srs.Tuning]int) {
	want, atis = map[int][]srs.Tuning{}, map[srs.Tuning]int{}
	for _, p := range peers {
		for _, t := range s.tuned(p) {
			if !slices.Contains(want[p.Coalition], t) {
				want[p.Coalition] = append(want[p.Coalition], t)
			}
			if atisField(s.A.E.F.Map, t.MHz(), nil) != nil {
				atis[t] = p.Coalition
			}
		}
	}
	for _, l := range want {
		sort.Slice(l, func(i, j int) bool { return l[i].Hz < l[j].Hz || l[i].Hz == l[j].Hz && l[i].Mod < l[j].Mod })
	}
	return
}

// forget drops the aircraft and ships DCS no longer shows (lock held).
func (s *Shared) forget(now time.Time) {
	for id, w := range s.world {
		if now.Sub(w.at) > config.Multi.AircraftFresh {
			delete(s.world, id)
		}
	}
	for id, w := range s.ships {
		if now.Sub(w.at) > config.Multi.AircraftForget {
			delete(s.ships, id)
		}
	}
}

// followPlayers is for an Ogma on a server without a pilot: the theatre comes from the first
// player seen (lock held).
func (s *Shared) followPlayers() {
	a := s.A
	if a.E.Tr.Own != nil || a.Cfg.Source != "dcs" || a.Cfg.Field != "" {
		return
	}
	for _, w := range s.world {
		if f, d := geo.NearestMap(w.o.Lat, w.o.Lon, a.E.Theatre.Map, a.E.F.Map); f.Map != a.E.F.Map && d < config.Maps.Edge {
			a.E.SetField(f)
		}
		break
	}
}

// seatTick keeps a player's engine running; all are the engines of the players (lock held).
func (s *Shared) seatTick(x *Seat, all []*desk.State) {
	a, e := s.A, s.engine(x)
	e.Peers, e.Slotter.Slots = all, s.A.Cfg.Slots
	s.IaSeat(x, e)
	if i := x.iff(); i != nil && e.Regimes.WantXP() {
		code := i.Mode3
		if i.Status == 0 {
			code = -1
		}
		e.Regimes.SetXP(code, i.Status == 2)
	}
	if x.Host {
		return
	}
	s.weather(e)
	e.Plans.Plan = model.FlightPlan{}
	if f := a.Plans.Book.PlanOf(e.F.Map, x.named(e.Pilots["own"])); f != nil {
		e.Plans.Plan = a.Plans.EnginePlan(f)
	}
	e.Tick()
	if a.E.Theatre.Sure { // everyone flies on the same map
		e.Theatre = a.E.Theatre
	} else if a.E.Tr.Own != nil {
		e.Theatre = geo.Theatre{Map: a.E.F.Map}
	}
	e.Vectors.Follow()
}

// IaSeat lets a player's ATC command the game's AI aircraft, when the game runs on
// this PC (lock held). airTalk makes the exchange heard.
func (s *Shared) IaSeat(x *Seat, e *atc.Engine) {
	e.Order, e.Human = nil, nil
	if s.Active() && s.A.Wingmates.IaMay() {
		e.Order = cockpit.IaSend
		e.Human = func(t *traffic.Track) bool {
			return slices.ContainsFunc(s.Net.Peers(), func(p srs.Peer) bool { return (&Seat{Peer: p}).is(traffic.Obs{ID: t.ID, Pilot: t.Pilot}) })
		}
	}
}

// View describes Shared mode for the window (lock held).
func (s *Shared) View() map[string]any {
	ok, err := s.Net.State()
	type pl struct {
		Name string `json:"name"`
		On   string `json:"on"`             // stations listening to their radios
		Seen bool   `json:"seen"`           // aircraft found in DCS
		Hot  bool   `json:"hot"`            // in contact
		With string `json:"with,omitempty"` // same aircraft as
	}
	l := []pl{}
	for _, p := range s.Peers() {
		v := pl{Name: p.Name}
		var st []string
		e := s.A.E
		x := s.Seats[s.Key(p)]
		if x != nil {
			v.Hot = true
			if s.Base(p) != s.Base(x.Peer) {
				if v.With = x.Peer.Name; x.Host {
					v.With = s.A.Player
				}
			}
			e = s.engine(x)
			v.Seen = e.Tr.Own != nil
		} else {
			y := &Seat{Peer: p}
			for _, w := range s.world {
				v.Seen = v.Seen || y.is(w.o)
			}
			v.Seen = v.Seen || s.A.isHost(p) && s.A.E.Tr.Own != nil
		}
		for _, t := range s.tuned(p) {
			for _, h := range e.Listeners([]float64{t.MHz()}) {
				st = append(st, e.HeardName(h))
				break
			}
		}
		v.On = strings.Join(st, ", ")
		l = append(l, v)
	}
	return map[string]any{"ok": ok, "err": err, "players": l, "slots": s.slots(), "link": s.LinkView(), "group": s.Grp != nil}
}

// slots lists the slots of all players (lock held).
func (s *Shared) slots() []flightdata.SlotView {
	l := []flightdata.SlotView{}
	for _, x := range s.Seats {
		e := s.engine(x)
		for _, p := range e.Pilots {
			if e.Slotter.Slots && e.Slotted(p) {
				l = append(l, flightdata.SlotView{Name: p.Callsign, At: e.Clock(p.Slot.At).Format("15:04"), Arr: p.Slot.Arr, Hot: p.Phase == model.PhHold && p.Pending != "", In: int(math.Ceil(p.Slot.At.Sub(e.Now()).Minutes())), At0: e.F.Name, T: p.Slot.At})
			}
		}
	}
	slices.SortFunc(l, func(a, b flightdata.SlotView) int { return a.T.Compare(b.T) })
	return l
}
