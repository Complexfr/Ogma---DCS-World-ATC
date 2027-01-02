package radio

import (
	"sort"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
)

var phaseNames = map[string]string{model.PhNew: "Contact", model.PhStart: "Mise en route", model.PhTaxi: "Roulage", model.PhHold: "Point d'attente", model.PhLineup: "Aligné", model.PhTakeoff: "Décollage", model.PhDep: "Départ", model.PhInbound: "Arrivée", model.PhPattern: "Tour de piste", model.PhCleared: "Autorisé à atterrir", model.PhRollout: "Roule sur la piste", model.PhLeft: "Parti", model.PhEnroute: "En route"}

// strip is the line of an aircraft on the controller screen.
type strip struct {
	Key   string      `json:"key"`
	Call  string      `json:"call"`
	Name  string      `json:"name"`
	Type  string      `json:"type"`
	Svc   string      `json:"svc"`
	At    string      `json:"at"` // station in contact
	Phase string      `json:"phase"`
	Rwy   string      `json:"rwy"`
	Code  string      `json:"code"`
	Said  string      `json:"said"`
	Ago   int         `json:"ago"`
	Pos   *core.Point `json:"pos"`
	Dist  float64     `json:"dist"`
	Brg   int         `json:"brg"`
	Plan  string      `json:"plan"`
}

// stripBoard is all the strips, with what must not be shown twice.
type stripBoard struct {
	list   []strip
	own    map[string]bool       // aircraft with a strip, not shown again as traffic
	flying map[*model.Filed]bool // flight plans on a strip
}

// controlInfo is the controller screen.
type controlInfo struct {
	Tab       string         `json:"tab"`
	Positions []position     `json:"positions"`
	Strips    []strip        `json:"strips"`
	Asks      []askInfo      `json:"asks"`
	Plans     []planLine     `json:"plans"`
	Traffic   []core.Point   `json:"traffic"`
	Log       []core.Entry   `json:"log"`
	Orders    []orderInfo    `json:"orders"`
	Delay     int            `json:"delay"`
	Mode      string         `json:"mode"`
	Link      string         `json:"link"`
	Standby   bool           `json:"standby"`
	Arr       string         `json:"arr"`
	Dep       string         `json:"dep"`
	Wind      string         `json:"wind"`
	QNH       string         `json:"qnh"`
	Field     core.FieldInfo `json:"field"`
	Voice     bool           `json:"voice"`
}

// position is a position that a person may hold.
type position struct {
	Svc  string `json:"svc"`
	Name string `json:"name"`
	Freq string `json:"freq"`
	Held bool   `json:"held"`
}

// askInfo is what Ogma suggests to say.
type askInfo struct {
	ID   int    `json:"id"`
	Key  string `json:"key"`
	Call string `json:"call"`
	Svc  string `json:"svc"`
	At   string `json:"at"`
	Text string `json:"text"`
	Age  int    `json:"age"` // seconds
}

type orderInfo struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type planLine struct {
	Call string `json:"call"`
	Line string `json:"line"`
}

// ControlView is the state of the controller screen; tab is the address for a phone.
func (a *Control) ControlView(tab string) controlInfo {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	now := time.Now()
	b := a.strips()
	asks := []askInfo{}
	a.Desk.forget()
	for _, k := range a.Desk.Asks {
		asks = append(asks, askInfo{k.Id, k.Key, k.p.Callsign, k.Svc, k.e.Station(k.pilot(), k.Svc), k.Text, int(now.Sub(k.at).Seconds())})
	}
	pos := a.positions()
	tr := []core.Point{}
	for _, t := range a.E.Tr.List() {
		if !b.own[t.ID] {
			tr = append(tr, core.ToPoint(t, aircraft.Of(t.Type).Name))
		}
	}
	l := a.radioLog()
	os := []orderInfo{}
	for _, o := range Orders {
		os = append(os, orderInfo{o.Key, o.name})
	}
	plans := a.waitingPlans(b.flying)
	mode := "solo"
	link := ""
	if a.Sharing.Sh != nil {
		mode, link = "partage", a.Sharing.Sh.LinkView().Text
	}
	if tab != "" {
		tab += "controle"
	}
	arr, dep := a.E.Runways()
	return controlInfo{Tab: tab, Positions: pos, Strips: b.list, Asks: asks, Plans: plans, Traffic: tr, Log: l, Orders: os, Delay: a.Desk.delay, Mode: mode, Link: link, Standby: a.Standby(),
		Arr: arr, Dep: dep, Wind: model.Trim(a.E.WindText()), QNH: model.Trim(a.E.QnhText()), Field: core.FieldView(a.E, a.E.F, a.Own()), Voice: a.Syn != nil}
}

// strips lists the aircraft in contact, the last to speak first (lock held).
func (a *Control) strips() *stripBoard {
	b := &stripBoard{[]strip{}, map[string]bool{}, map[*model.Filed]bool{}}
	a.addStrip(b, "own", a.Player, a.E)
	if a.Sharing.Sh != nil {
		for k, x := range a.Sharing.Sh.Seats {
			if !x.Host {
				a.addStrip(b, k, x.Peer.Name, x.Eng)
			}
		}
	}
	sort.SliceStable(b.list, func(i, j int) bool { return b.list[i].Ago < b.list[j].Ago })
	return b
}

// addStrip adds the strip of a player who has already spoken to ATC (lock held).
func (a *Control) addStrip(b *stripBoard, key, name string, e *atc.Engine) {
	p := e.Pilots["own"]
	if p == nil {
		return
	}
	s := strip{Key: key, Call: p.Callsign, Name: name, Phase: phaseNames[p.Phase], Rwy: p.Rwy, Code: p.Code, Ago: -1}
	at, svc, said := p.TalkAt, pilotSvc(p), p.Said
	for k, q := range e.Side {
		if q.TalkAt.After(at) {
			at, svc, said = q.TalkAt, k, q.Said
			if q.Svc != "" {
				svc = q.Svc
			}
		}
	}
	if at.IsZero() {
		return
	}
	s.Svc, s.At, s.Said, s.Ago = svc, e.Station(p, svc), said, int(e.Now().Sub(at).Seconds())
	if o := e.Tr.Own; o != nil {
		b.own[o.ID] = true
		lat, lon := e.F.Geo(o.Pos)
		v := a.E.F.Local(lat, lon)
		t := *o
		t.Pos = v
		q := core.ToPoint(&t, p.Callsign)
		d := v.Sub(a.E.F.Center())
		s.Type, s.Pos, s.Dist, s.Brg = aircraft.Of(o.Type).Name, &q, d.Len()/geo.Nm, int(d.Hdg())
	}
	if f := e.Plans.FiledPlan(); f != nil && f.Closed == "" {
		s.Plan = f.Plan.Line()
		b.flying[f] = true
	}
	b.list = append(b.list, s)
}

// positions lists the positions a person may hold (lock held).
func (a *Control) positions() []position {
	pos := []position{}
	for _, svc := range HeldSvcs {
		q := &model.Pilot{Svc: svc, Rule: a.Own().Rule}
		if len(a.E.SvcFreqs(q)) == 0 {
			continue // no en-route control on the historical maps
		}
		pos = append(pos, position{svc, a.E.Station(q, svc), desk.SvcFreq(a.E.State, q), a.E.IsHeld(svc)})
	}
	return pos
}

// radioLog returns the last radio messages, the most recent first (lock held).
func (a *Control) radioLog() []core.Entry {
	l := []core.Entry{}
	for i := len(a.Log) - 1; i >= 0 && len(l) < 40; i-- {
		if x := a.Log[i]; x.Who == "atc" || x.Who == "moi" || x.Who == "joueur" {
			l = append(l, x)
		}
	}
	return l
}

// waitingPlans lists the flight plans of this map that no aircraft on a strip flies (lock held).
func (a *Control) waitingPlans(flying map[*model.Filed]bool) []planLine {
	plans := []planLine{}
	for _, f := range append([]*model.Filed{a.Plans.Book.Mine}, a.Plans.Book.Got...) {
		if f != nil && !flying[f] && f.Closed == "" && f.Plan.Map == a.E.F.Map {
			plans = append(plans, planLine{f.Plan.Call, f.Plan.Line()})
		}
	}
	return plans
}
