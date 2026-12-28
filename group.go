package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"
)

// Mode « Entre amis » : un contrôle commun pour ceux qui ont Ogma et le même
// code, sur le serveur d'un autre. Rien ne passe en voix par SRS : chaque Ogma
// comprend et parle sur son PC, et n'échange que du texte. Le serveur SRS ne
// sert que de relais ; il voit une connexion sans radio par Ogma, et des données
// chiffrées par le code.

const (
	groupTag  = "Ogma-groupe"
	groupName = "Ogma, sans voix"
	groupKeep = 9 * time.Second // un message reste répété ce temps
	groupBeat = 2 * time.Second // position en vol
	groupMin  = 8               // longueur du code
)

// Sortes de messages.
const (
	saidPilot = "p" // un pilote parle à l'ATC
	saidATC   = "a" // l'ATC parle
	saidNote  = "n" // l'ATC n'a pas reçu, et pourquoi
)

type groupMsg struct {
	N     int64     `json:"n"`
	T     string    `json:"t"`
	To    string    `json:"to,omitempty"` // connexion visée
	Crew  []string  `json:"cr,omitempty"` // autres membres du même équipage
	Name  string    `json:"nm,omitempty"` // pilote visé, pour l'affichage
	F     []float64 `json:"f,omitempty"`  // fréquences ; vide : toutes
	On    bool      `json:"on,omitempty"` // les fréquences comptent
	Text  string    `json:"x"`
	Who   string    `json:"w,omitempty"`
	Svc   string    `json:"s,omitempty"`
	Voice int       `json:"v,omitempty"`
	Mood  float32   `json:"m,omitempty"`
	Ref   int       `json:"r,omitempty"` // ligne du journal de l'expéditeur

	at time.Time
}

type groupWind struct {
	Dir, Kt, QNH float64
	Wx           Weather
}

type groupState struct {
	Ver   string      `json:"v,omitempty"`
	Role  string      `json:"role"`
	Type  string      `json:"type,omitempty"`
	Pilot string      `json:"pilot,omitempty"`
	ID    string      `json:"id,omitempty"`
	Side  string      `json:"side,omitempty"`
	Call  string      `json:"call,omitempty"`
	Pos   *[4]float64 `json:"pos,omitempty"` // latitude, longitude, altitude, hauteur
	F     []float64   `json:"f,omitempty"`   // fréquences réglées
	XP    *[2]int     `json:"xp,omitempty"`  // code du transpondeur, ident
	Ask   []string    `json:"ask,omitempty"` // l'ATC veut lire ces transpondeurs
	Wind  *groupWind  `json:"wind,omitempty"`
	Plans string      `json:"plans,omitempty"`
	Card  string      `json:"card,omitempty"` // fiche d'escadrille, si partagée
	Out   []groupMsg  `json:"out,omitempty"`
}

type groupPeer struct {
	unit string
	st   groupState
	at   time.Time
	last int64 // dernier message traité
}

type friends struct {
	seal    cipher.AEAD
	n       int64
	out     []groupMsg
	got     map[string]*groupPeer
	foreign int // Ogma d'un autre groupe sur ce serveur
	sentAt  time.Time
	role    string
	wantXP  time.Time // l'ATC veut lire notre transpondeur
}

// groupCode met un code en forme : lettres et chiffres, coupés en deux.
func groupCode(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToUpper(s))
	if s = s[:min(len(s), 40)]; len(s) == 10 {
		return s[:5] + "-" + s[5:]
	}
	return s
}

func groupReady(code string) bool { return len(strings.ReplaceAll(code, "-", "")) >= groupMin }

func newGroup(code string) (*friends, error) {
	key, err := pbkdf2.Key(sha256.New, groupCode(code), []byte("Ogma, groupe d'amis"), 200000, 32)
	if err != nil {
		return nil, err
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	s, err := cipher.NewGCM(b)
	return &friends{seal: s, n: time.Now().UnixMilli(), got: map[string]*groupPeer{}}, err
}

func (g *friends) lock(guid string, st groupState) string {
	b, _ := json.Marshal(st)
	nonce := make([]byte, g.seal.NonceSize())
	rand.Read(nonce)
	return groupTag + "|1|" + base64.RawStdEncoding.EncodeToString(g.seal.Seal(nonce, nonce, b, []byte(guid)))
}

func (g *friends) open(guid, unit string) (st groupState, ok bool) {
	l := strings.SplitN(unit, "|", 3)
	if len(l) < 3 || l[0] != groupTag || l[1] != "1" {
		return st, false
	}
	b, err := base64.RawStdEncoding.DecodeString(l[2])
	if err != nil || len(b) < g.seal.NonceSize() {
		return st, false
	}
	k := g.seal.NonceSize()
	if b, err = g.seal.Open(nil, b[:k], b[k:], []byte(guid)); err != nil {
		return st, false
	}
	return st, json.Unmarshal(b, &st) == nil
}

// groupUnits copie l'état annoncé par les Ogma en mode groupe.
func (n *srsNet) groupUnits() (unit map[string]string, seen map[string]time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	unit, seen = map[string]string{}, map[string]time.Time{}
	for g, p := range n.peers {
		if !n.mine(g) && p.RadioInfo != nil && strings.HasPrefix(p.RadioInfo.Unit, groupTag+"|") {
			unit[g], seen[g] = p.RadioInfo.Unit, n.seen[g]
		}
	}
	return
}

// follower dit si l'Ogma d'un ami contrôle pour nous (verrou tenu).
func (a *App) follower() bool { return a.standby() && a.sh.grp != nil }

// alone dit si le son et le micro passent par ce PC, et non par SRS (verrou tenu).
func (a *App) alone() bool { return a.sh == nil || a.sh.grp != nil }

// groupRead lit ce que les amis ont annoncé (verrou tenu).
func (s *Shared) groupRead() {
	g := s.grp
	unit, seen := s.net.groupUnits()
	g.foreign = 0
	for id := range g.got {
		if unit[id] == "" {
			delete(g.got, id)
		}
	}
	for id, u := range unit {
		p := g.got[id]
		if p != nil && p.unit == u {
			p.at = seen[id]
			continue
		}
		st, ok := g.open(id, u)
		if !ok {
			g.foreign++
			continue
		}
		first := p == nil
		if first {
			p = &groupPeer{}
			g.got[id] = p
		}
		p.unit, p.st, p.at = u, st, seen[id]
		s.a.squadHear(id, st.Card, time.Now())
		for _, m := range st.Out {
			if m.N <= p.last {
				continue
			}
			if p.last = m.N; !first { // à l'arrivée, ce qui est déjà dit est passé
				s.groupHear(id, p, m)
			}
		}
	}
}

// groupHear traite un message d'un ami (verrou tenu).
func (s *Shared) groupHear(from string, p *groupPeer, m groupMsg) {
	a := s.a
	me := s.net.linkGuid()
	switch {
	case m.T == saidPilot && m.To == me && s.active():
		var l []float64
		note := "groupe"
		if m.On {
			l = m.F
			note += " · " + mhz(l)
		}
		if why := s.said(p.peer(from), m.Text, note, l, tuning{}, "", nil); why != "" {
			s.cast(groupMsg{T: saidNote, To: from, Text: why, Ref: m.Ref})
		}
	case m.T == saidATC && p.st.Role == roleATC && !s.active():
		s.groupPlay(m, m.To == me || slices.Contains(m.Crew, me))
	case m.T == saidNote && m.To == me:
		// Il nous répond « personne ici » alors que notre Ogma connaît cette fréquence.
		if l, on := a.tuned(); on && strings.HasPrefix(m.Text, a.e.deaf(l)) && len(a.e.listeners(l)) > 0 {
			m.Text += ". Réponse de l'Ogma de " + p.name() + ", qui contrôle : il n'est pas sur la même carte que toi. Mettez tous Ogma à jour"
		}
		for i := range a.log {
			if a.log[i].N == m.Ref && a.log[i].Who == "moi" {
				a.log[i].Lost = m.Text
			}
		}
		a.heardNote, a.heardAt = m.Text, time.Now()
		a.subtitle("", "Non reçu : "+m.Text, 'r', 6*time.Second)
	}
}

// groupPlay fait entendre l'ATC sur ce PC, si une radio est sur la fréquence.
func (s *Shared) groupPlay(m groupMsg, mine bool) {
	a := s.a
	l, on := a.tuned()
	hit := len(m.F) == 0 || mine && !on || on && slices.ContainsFunc(l, func(x float64) bool {
		return slices.ContainsFunc(m.F, func(y float64) bool { return math.Abs(x-y) < 0.012 })
	})
	if !hit {
		if now := time.Now(); mine && now.Sub(a.missed) > 20*time.Second {
			a.missed = now
			a.add("info", m.Who+" émet sur "+mhz(m.F)+", tu n'es pas sur cette fréquence.", "")
		}
		return
	}
	if mine || len(m.F) == 0 {
		a.add("atc", m.Text, "")
	} else {
		if m.Name == "" { // un autre avion
			a.logLine("autre", m.Text, m.Who)
		} else {
			a.logLine("atc", m.Text, "à "+m.Name)
		}
	}
	if a.syn == nil || a.syn.fr == nil && isFrench(m.Text) {
		a.subtitle(m.Who, m.Text, 'a', readTime(m.Text))
		return
	}
	select {
	case a.speech <- speech{who: m.Who, text: m.Text, epoch: a.epoch, from: &m, mine: mine}:
	default:
	}
}

// groupSay répond à un ami, et aux autres sur la même fréquence (verrou tenu).
func (s *Shared) groupSay(x *seat, p *Pilot, text string) {
	e := s.engine(x)
	svc := p.Svc
	if svc == "" {
		svc = svcTower
	}
	m := groupMsg{T: saidATC, F: e.svcFreqs(p), Text: text, Who: e.shown(p, svc), Svc: svc, Voice: e.voiceOf(p), Mood: e.persona(p).Speed}
	for _, p := range x.mates {
		m.Crew = append(m.Crew, p.ClientGuid)
	}
	if x.host {
		m.Name = s.a.own().Callsign
		s.cast(m) // ce PC le dit lui-même
		return
	}
	s.a.logLine("atc", text, "à "+x.peer.Name)
	m.To, m.Name = x.peer.ClientGuid, x.peer.Name
	s.cast(m)
	// Le délai de collationnement part de la fin du message.
	p.lastAt = time.Now().Add(time.Duration(len(text)) * 65 * time.Millisecond)
	if l, on := s.a.tuned(); on && len(l) > 0 {
		s.groupPlay(m, false)
	}
}

// toLead donne un message du pilote à l'Ogma qui contrôle (verrou tenu).
func (s *Shared) toLead(text string, l []float64, on bool) (why string) {
	for id, p := range s.grp.got {
		if p.st.Role == roleATC && time.Since(p.at) < linkDead {
			s.cast(groupMsg{T: saidPilot, To: id, F: l, On: on, Text: text, Ref: s.a.n})
			return ""
		}
	}
	return "le contrôle change de main, répète dans quelques secondes"
}

// cast envoie un message au groupe sans attendre (verrou tenu).
func (s *Shared) cast(m groupMsg) {
	g := s.grp
	g.n++
	m.N, m.at = g.n, time.Now()
	g.out = append(g.out, m)
	s.groupSend(m.at, true)
}

// groupSend annonce notre état : tout de suite, ou à son heure (verrou tenu).
func (s *Shared) groupSend(now time.Time, force bool) {
	a, g := s.a, s.grp
	st := groupState{Ver: s.vote.tag(), Role: s.vote.role, Pilot: a.player, Call: a.cfg.Callsign}
	if o := a.e.Tr.Own; o != nil && a.cfg.Source == "dcs" && now.Sub(o.Seen) < 5*time.Second {
		lat, lon := a.e.F.Geo(o.Pos)
		agl := -1.0
		if o.Ground {
			agl = 0
		}
		st.Type, st.ID, st.Side, st.Pos = o.Type, a.ownID, o.Side, &[4]float64{lat, lon, o.AltFt * ft, agl}
	}
	every := linkBeat
	if st.Pos != nil {
		every = groupBeat
	}
	if !force && g.role == st.Role && now.Sub(g.sentAt) < every-200*time.Millisecond {
		return
	}
	if l, on := a.tuned(); on {
		st.F = l[:min(len(l), 8)]
	}
	if a.e.XPOn() {
		st.XP = &[2]int{a.e.XPCode, 0}
		if a.e.Now().Sub(a.e.XPIdent) < 4*time.Second {
			st.XP[1] = 1
		}
	}
	if s.active() {
		for _, x := range s.seats {
			if !x.host && x.eng.WantXP() {
				for _, p := range x.all() {
					st.Ask = append(st.Ask, p.ClientGuid)
				}
			}
		}
		if a.e.WindOK {
			st.Wind = &groupWind{norm360(a.e.WindDir + a.e.F.GridVar), a.e.WindKt, a.e.QNH, a.e.Wx}
		}
	}
	st.Plans, st.Card = a.planCast(), a.squadCast(now)
	g.out = slices.DeleteFunc(g.out, func(m groupMsg) bool { return now.Sub(m.at) > groupKeep })
	st.Out = g.out
	if s.net.post(func(guid string) string { return g.lock(guid, st) }) {
		g.sentAt, g.role = now, st.Role
	}
}

// post remplace le texte de la connexion de liaison.
func (n *srsNet) post(text func(guid string) string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := n.link
	if c == nil || !c.ready || c.closed {
		return false
	}
	c.text = text(c.guid)
	c.send(msgRadio)
	return true
}

func (p *groupPeer) name() string {
	if p.st.Pilot != "" {
		return p.st.Pilot
	}
	return p.st.Call
}

// peer présente un ami comme un joueur du mode Partagé.
func (p *groupPeer) peer(guid string) srsPeer {
	i := &srsInfo{Unit: p.st.Type}
	for _, c := range p.st.ID {
		if c < '0' || c > '9' {
			i.UnitID = 0
			break
		}
		i.UnitID = i.UnitID*10 + uint32(c-'0')
	}
	for _, f := range p.st.F {
		i.Radios = append(i.Radios, srsRadio{Freq: math.Round(f * 1e6)})
	}
	if x := p.st.XP; x != nil {
		i.IFF = &srsIFF{Mode3: x[0], Status: 1 + x[1]}
		if x[0] < 0 {
			i.IFF.Status = 0
		}
	}
	return srsPeer{ClientGuid: guid, Name: p.name(), RadioInfo: i}
}

// peers liste les joueurs contrôlés : ceux de SRS, ou les amis (verrou tenu).
func (s *Shared) peers() (l []srsPeer) {
	if s.grp == nil {
		return s.net.Peers()
	}
	for id, p := range s.grp.got {
		if time.Since(p.at) < linkDead {
			l = append(l, p.peer(id))
		}
	}
	slices.SortFunc(l, func(a, b srsPeer) int { return strings.Compare(a.ClientGuid, b.ClientGuid) })
	return
}

// mates donne les autres Ogma avec qui partager le contrôle (verrou tenu).
func (s *Shared) mates(now time.Time) (l []mate, old bool) {
	if s.grp == nil {
		return s.net.mates(now)
	}
	s.groupRead()
	for id, p := range s.grp.got {
		if now.Sub(p.at) >= linkDead {
			continue
		}
		m := mate{guid: id, role: p.st.Role, typ: p.st.Type, pilot: p.name(), side: p.st.Side, agl: -1, plans: p.st.Plans, seen: p.at}
		m.ver, m.claim = verOf(p.st.Ver)
		if x := p.st.Pos; x != nil {
			m.id, m.pos, m.agl = p.st.ID, map[string]float64{"lat": x[0], "lng": x[1], "alt": x[2]}, x[3]
		}
		l = append(l, m)
	}
	slices.SortFunc(l, func(a, b mate) int { return strings.Compare(a.guid, b.guid) })
	return
}

// groupCall donne l'indicatif choisi par un ami, s'il est le seul à l'avoir.
func (s *Shared) groupCall(guid string) string {
	p := s.grp.got[guid]
	if p == nil || p.st.Call == "" || pilotKey(p.st.Call) == pilotKey(s.a.cfg.Callsign) {
		return ""
	}
	for id, q := range s.grp.got {
		if id != guid && pilotKey(q.st.Call) == pilotKey(p.st.Call) {
			return ""
		}
	}
	return p.st.Call
}

// groupTick tient à jour les places et ce que l'ATC partage (verrou tenu).
func (s *Shared) groupTick(now time.Time) {
	a := s.a
	if s.active() {
		if h := s.hostSeat(); s.seats[hostKey] == nil {
			s.seats[hostKey] = h
		}
		s.seats[hostKey].talked = now
		for k, x := range s.seats {
			if x.host {
				continue
			}
			p := s.grp.got[x.peer.ClientGuid]
			if p == nil {
				if now.Sub(x.talked) > time.Minute { // parti, ou relié de nouveau
					delete(s.seats, k)
				}
				continue
			}
			me := x.eng.Pilots["own"]
			if c := s.groupCall(x.peer.ClientGuid); c != "" && !slices.Contains(me.Names, c) {
				me.Names = append(slices.Clip(me.Names[:min(len(me.Names), 5)]), c)
			}
		}
		return
	}
	for _, p := range s.grp.got {
		if p.st.Role != roleATC {
			continue
		}
		if slices.Contains(p.st.Ask, s.net.linkGuid()) {
			s.grp.wantXP = now
		}
		if w := p.st.Wind; w != nil && a.cfg.Source == "dcs" {
			a.e.WindOK, a.e.WindKt, a.e.QNH, a.e.Wx = true, w.Kt, w.QNH, w.Wx
			a.e.WindDir = norm360(w.Dir - a.e.F.GridVar)
		}
	}
}

const hostKey = "\x00ici"
