package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Mode Partagé : un ATC pour tous les joueurs d'un serveur SRS. Chaque joueur a
// son moteur, qui voit les autres comme du trafic. Seul l'hôte lance Ogma.

type seat struct {
	peer   srsPeer
	id     string // identifiant de l'avion chez DCS, une fois trouvé
	eng    *Engine
	unit   uint32    // numéro de l'avion chez DCS
	mates  []srsPeer // autres joueurs du même avion
	host   bool      // le joueur de ce PC : son moteur est celui de la fenêtre
	on     tuning    // dernière fréquence employée
	talked time.Time
	chat   string // identifiant dans le chat du jeu
	chatAt time.Time
	missed time.Time
}

type seenObs struct {
	o    Obs
	at   time.Time
	link bool // position donnée par un autre Ogma
}

type atisRun struct {
	busy bool
	next time.Time
}

type Shared struct {
	verTold map[string]bool // Ogma d'une autre version déjà signalés
	a       *App
	net     *srsNet
	seats   map[string]*seat
	world   map[string]seenObs
	ships   map[string]seenObs
	in      chan talk
	voice   sync.Mutex
	atis    map[*Airfield]*Engine
	runs    map[tuning]*atisRun

	vote   election
	told   string   // dernier contrôleur annoncé
	shared int      // avions connus par les autres Ogma
	grp    *friends // mode entre amis, nil en Partagé
	talks  []*Talk  // échanges des autres avions, à émettre
}

// setShared ouvre ou ferme le mode Partagé selon les réglages (verrou tenu).
func (a *App) setShared() {
	if a.sh != nil {
		a.sh.net.Close()
		a.sh = nil
	}
	if !a.cfg.Shared {
		return
	}
	s := &Shared{a: a, seats: map[string]*seat{}, world: map[string]seenObs{}, ships: map[string]seenObs{}, in: make(chan talk, 20), atis: map[*Airfield]*Engine{}, runs: map[tuning]*atisRun{}}
	if a.cfg.Group {
		g, err := newGroup(a.cfg.GroupCode)
		if err != nil || !groupReady(a.cfg.GroupCode) {
			return
		}
		at := a.cfg.SrsAddr
		if a.cfg.GroupAddr != "" {
			at = a.cfg.GroupAddr
		}
		s.grp = g
		s.net = newGroupNet(at)
		a.sh = s
		go s.groupLoop()
		return
	}
	s.net = newSRSNet(a.cfg.SrsAddr, func(t talk) {
		select {
		case s.in <- t:
		default:
		}
	})
	a.sh = s
	go func() {
		for {
			select {
			case <-s.net.stop:
				return
			case t := <-s.in:
				s.hear(t)
			}
		}
	}()
}

func pilotKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func (s *Shared) engine(x *seat) *Engine {
	if x.host {
		return s.a.e
	}
	return x.eng
}

func (s *Shared) pilot(x *seat) *Pilot {
	if x.host {
		return s.a.own()
	}
	return x.eng.Pilots["own"]
}

func (x *seat) is(o Obs) bool {
	if i := x.peer.RadioInfo; i != nil && i.UnitID > 0 && o.ID == "x"+itoa(i.UnitID) {
		return true
	}
	return o.Pilot != "" && slices.ContainsFunc(x.all(), func(p srsPeer) bool { return pilotKey(o.Pilot) == pilotKey(p.Name) })
}

func itoa(n uint32) string { return strconv.FormatUint(uint64(n), 10) }

// names tire du pseudo les indicatifs acceptés : « Viper 1-1 | Bob » en a deux.
func seatNames(name string) []string {
	var l []string
	for _, x := range append([]string{name}, strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("|/,;", r) })...) {
		if n := radioName(x); len(n) > 2 && !slices.Contains(l, n) {
			l = append(l, n)
		}
	}
	if len(l) == 0 {
		l = []string{"station"}
	}
	// « Viper 2-1 » avant « Bob » : l'ATC répond avec un indicatif.
	slices.SortStableFunc(l, func(a, b string) int {
		num := func(s string) int { return map[bool]int{true: 0, false: 1}[strings.ContainsAny(s, "0123456789")] }
		return num(a) - num(b)
	})
	return l
}

// seat donne la place d'un joueur, en la créant au premier message (verrou tenu).
func (s *Shared) seat(peer srsPeer) *seat {
	k := s.key(peer)
	if x := s.seats[k]; x != nil {
		if peer.ClientGuid != "" && k == s.base(peer) {
			x.peer, x.unit = peer, planeOf(peer)
		} else if !slices.ContainsFunc(x.all(), func(p srsPeer) bool { return s.base(p) == s.base(peer) }) {
			x.mates = append(x.mates, peer)
		}
		return x
	}
	if s.withHost(peer) { // dans l'avion de l'hôte, qui n'a pas encore parlé
		x := s.hostSeat()
		if h := s.key(x.peer); s.seats[h] != x {
			s.seats[hostKey] = x
		}
		x.mates = append(x.mates, peer)
		return x
	}
	x := &seat{peer: peer, unit: planeOf(peer), mates: s.crewOf(peer)}
	s.seats[k] = x
	a := s.a
	x.host = s.grp == nil && a.isHost(peer)
	if x.host {
		return x
	}
	f := a.e.F
	for _, w := range s.world {
		if x.is(w.o) {
			f, _ = nearestMap(w.o.Lat, w.o.Lon, a.e.Theatre.Map, a.e.F.Map)
		}
	}
	e := newEngine(f)
	x.eng = e
	n := seatNames(peer.Name)
	for _, p := range x.mates { // un vrai indicatif, s'il y en a un à bord
		if l := seatNames(p.Name); !strings.ContainsAny(n[0], "0123456789") && strings.ContainsAny(l[0], "0123456789") {
			n = append(l[:1:1], n...)
		}
	}
	if s.grp != nil {
		if c := s.groupCall(peer.ClientGuid); c != "" {
			n = append([]string{c}, n...)
		}
		e.Range = a.cfg.Range
		e.Lost = func(p *Pilot) {
			s.cast(groupMsg{T: saidNote, To: x.peer.ClientGuid, Text: e.station(p, p.Svc) + " t'a répondu, mais tu es " + tooFar})
		}
	}
	e.Pilot("own", n[0]).Names = n
	e.Out = func(p *Pilot, text string) {
		if !a.propose(x, e, p, text) {
			s.say(x, p, text)
		}
	}
	e.Tr.SeesOthers = true
	e.Tr.OwnPilot = peer.Name
	s.weather(e)
	for _, w := range s.world {
		s.feed(x, w.o, w.at)
	}
	for _, w := range s.ships {
		e.Tr.PutShip(w.o, w.at)
	}
	return x
}

// isHost reconnaît le joueur assis devant ce PC.
func (a *App) isHost(p srsPeer) bool {
	named := func(p srsPeer) bool {
		k := pilotKey(p.Name)
		return k != "" && (k == pilotKey(a.player) || k == pilotKey(a.cfg.Pilot))
	}
	if named(p) {
		return true
	}
	if u := planeOf(p); u == 0 || u != a.ownPlane() {
		return false
	}
	// Dans mon avion sous un autre nom : c'est moi, sauf si SRS m'a déjà trouvé
	// ailleurs, ou si DCS y voit quelqu'un d'autre.
	k := pilotKey(p.Name)
	return !slices.ContainsFunc(a.aboard, func(n string) bool { return pilotKey(n) == k }) && (a.sh == nil || !slices.ContainsFunc(a.sh.net.Peers(), named))
}

func (s *Shared) feed(x *seat, o Obs, at time.Time) {
	if x.is(o) {
		x.eng.Tr.SetOwn(o, at)
		return
	}
	x.eng.Tr.Put(o, at)
}

// put distribue une position reçue de DCS à tous les joueurs (verrou tenu).
func (s *Shared) put(o Obs, now time.Time, ship bool) {
	if ship {
		s.ships[o.ID] = seenObs{o: o, at: now}
	} else {
		s.world[o.ID] = seenObs{o: o, at: now}
	}
	for _, x := range s.seats {
		if x.host {
			continue
		}
		if ship {
			x.eng.Tr.PutShip(o, now)
		} else {
			s.feed(x, o, now)
		}
	}
}

// weather recopie le vent et la pression connus de l'hôte.
func (s *Shared) weather(e *Engine) {
	m := s.a.e
	e.Missions, e.Slips, e.Relief = m.Missions, m.Slips, m.Relief
	e.Surprise, e.Often, e.Camp = m.Surprise, m.Often, m.Camp
	e.French, e.NoFly, e.Air, e.Book, e.Auth = m.French, m.NoFly, m.Air, m.Book, m.Auth
	e.Wx, e.Presets, e.Guest = m.Wx, m.Presets, true
	e.Awacs = m.Awacs
	e.InHg, e.HPa = m.InHg, m.HPa
	e.WindOK, e.WindKt, e.QNH, e.TOD, e.TODAt = m.WindOK, m.WindKt, m.QNH, m.TOD, m.TODAt
	e.WindDir = norm360(m.WindDir + m.F.GridVar - e.F.GridVar)
}

// atcFreq dit si une fréquence appartient à l'ATC sur ce théâtre.
func atcFreq(e *Engine, mhz float64) bool {
	m := e.F.Map
	near := func(l []float64) bool {
		return slices.ContainsFunc(l, func(x float64) bool { return math.Abs(x-mhz) < 0.012 })
	}
	for _, z := range zones {
		if z.Map == m && (near(z.FreqC) || near(e.zoneFreqs(z, svcMilitary))) {
			return true
		}
	}
	for svc := range sideFreqs[m] {
		if near(e.stationFreqs(svc)) {
			return true
		}
	}
	for _, f := range fields {
		if f.Map == m && (near(f.Freqs(svcTower)) || near(f.Freqs(svcGround)) || near(f.Freqs(svcApproach)) || near(f.AtisFreqs())) {
			return true
		}
	}
	return false
}

func atisField(m string, mhz float64, near *Airfield) *Airfield {
	try := func(f *Airfield) bool {
		return f.Map == m && slices.ContainsFunc(f.AtisFreqs(), func(x float64) bool { return math.Abs(x-mhz) < 0.012 })
	}
	if near != nil && try(near) {
		return near
	}
	for _, f := range fields {
		if try(f) {
			return f
		}
	}
	return nil
}

var dcsCallsigns = strings.Fields("enfield springfield uzi colt dodge ford chevy pontiac hawg boar pig tusk viper venom lobo cowboy python rattler panther wolf weasel wild ninja jedi hornet squid ragin roman sting jury joker ram hawk devil check snake dude thud gunny trek sniper sled best jazz rage tahoe bone dark vader buff dump kenworth heavy trash cargo ascot texaco arco shell overlord magic wizard focus darkstar axeman darknight warrior pointer eyeball moonbeam whiplash finger pinpoint ferret shaba playboy hammer jaguar deathstar anvil firefly mantis badger apache crow sioux gatling gunslinger hammerhead bootleg palehorse carnivor saber mirage rafale cobra ghost raven falcon eagle bandit maverick iceman")

var reSpokenCall = regexp.MustCompile(`\b([a-z]{3,12}) (\d)[ .]?(\d)?\b`)

// learnCall retient un indicatif DCS dit à la radio par un autre joueur.
func learnCall(text string) string {
	var q Parsed
	t := normalize(text, "", nil, &q)
	for _, m := range reSpokenCall.FindAllStringSubmatch(t, -1) {
		if slices.Contains(dcsCallsigns, m[1]) {
			c := strings.ToUpper(m[1][:1]) + m[1][1:] + " " + m[2]
			if m[3] != "" {
				c += "-" + m[3]
			}
			return c
		}
	}
	return ""
}

// hear comprend un message vocal et le donne au moteur du joueur.
func (s *Shared) hear(t talk) {
	a := s.a
	a.mu.Lock()
	if !s.active() {
		a.mu.Unlock()
		return
	}
	rec := a.rec
	var l []float64
	on := tuning{}
	for _, x := range t.on {
		if x.Mod <= 1 && atcFreq(s.a.e, x.MHz()) {
			l = append(l, x.MHz())
			if on.Hz == 0 {
				on = x
			}
		}
	}
	var from *srsPeer
	for _, p := range s.net.Peers() {
		if p.ClientGuid == t.guid && len(l) > 0 {
			from = &p
			// Hors de portée ou sur l'ATIS, personne n'écoute : ne rien transcrire.
			x := s.seat(p)
			s.remap(x, l)
			if len(s.engine(x).listeners(l)) == 0 {
				from = nil
			}
		}
	}
	a.mu.Unlock()
	if from == nil || rec == nil || len(t.pcm) < srsRate*6/10 {
		return // pas pour l'ATC : rien n'est transcrit ni gardé
	}
	start := time.Now()
	text := strings.TrimSpace(rec.transcribe(t.pcm, srsRate))
	if text == "" {
		return
	}
	note := fmt.Sprintf("%.1f s · %s", time.Since(start).Seconds(), mhz(l))
	meta := measureVoice(t.pcm, srsRate, t.at)
	s.message(*from, text, note, l, on, "", &meta)
}

// message traite ce qu'un joueur a dit ou écrit.
func (s *Shared) message(p srsPeer, text, note string, l []float64, on tuning, chat string, m *voiceMeta) {
	a := s.a
	a.mu.Lock()
	if !s.active() {
		a.mu.Unlock()
		return
	}
	if x := s.seat(p); x.host && s.withHost(p) {
		defer a.mu.Unlock()
		s.used(x, on, chat)
		s.crewSaid(p, text, note, l, len(l) > 0)
		return
	} else if x.host {
		said := a.controlSaid(text, l)
		s.used(x, on, chat)
		a.mu.Unlock()
		if !said {
			a.hearVoice(text, note, l, len(l) > 0, m)
		}
		return
	}
	defer a.mu.Unlock()
	s.said(p, text, note, l, on, chat, m)
}

// used retient par où un joueur vient de parler.
func (s *Shared) used(x *seat, on tuning, chat string) {
	x.talked = time.Now()
	if on.Hz > 0 {
		x.on = on
	}
	if chat != "" {
		x.chat, x.chatAt = chat, time.Now()
	}
}

// remap met un joueur sur la bonne carte d'après sa fréquence. La carte trouvée
// vaut pour tout le monde (verrou tenu).
func (s *Shared) remap(x *seat, l []float64) {
	a := s.a
	if x.host {
		a.remap(l)
		return
	}
	if x.eng.remap(l) && !a.e.Theatre.Sure && a.cfg.Source == "dcs" && a.cfg.Field == "" {
		a.e.Theatre = x.eng.Theatre
		if a.e.Follow() {
			a.fieldChanged()
		}
	}
}

// said donne au moteur d'un joueur ce qu'il a dit ; why dit pourquoi personne ne
// l'a reçu (verrou tenu).
func (s *Shared) said(p srsPeer, text, note string, l []float64, on tuning, chat string, m *voiceMeta) (why string) {
	a, x := s.a, s.seat(p)
	s.used(x, on, chat)
	if x.host {
		return s.crewSaid(p, text, note, l, len(l) > 0)
	}
	a.logLine("joueur", text, p.Name+" · "+note)
	s.remap(x, l)
	e, me := x.eng, x.eng.Pilots["own"]
	text = e.english(text)
	if c := learnCall(text); c != "" && !slices.Contains(me.Names, c) {
		me.Names = append(slices.Clip(me.Names[:min(len(me.Names), 5)]), c)
	}
	if len(l) > 0 {
		k := len(a.log) - 1
		why = e.Receive(me, text, l)
		if k < len(a.log) {
			a.log[k].Lost = why
		}
		return
	}
	if svc := e.addressed(text); svc != "" {
		return e.HearSide(svc, text)
	}
	me.Svc = ""
	e.Hear(me, text)
	return
}

// chat traite un message du chat du jeu écrit par un autre joueur.
func (s *Shared) chat(name, id, text string) {
	if s.grp != nil {
		return // chaque ami a son Ogma, les autres joueurs ne sont pas écoutés
	}
	p := srsPeer{Name: name}
	var l []float64
	for _, x := range s.net.Peers() {
		if pilotKey(x.Name) == pilotKey(name) {
			p = x
			for _, t := range s.tuned(x) {
				l = append(l, t.MHz())
			}
		}
	}
	s.message(p, text, "chat du jeu", l, tuning{}, id, nil)
}

// groupLoop traite les messages du groupe dès qu'ils arrivent.
func (s *Shared) groupLoop() {
	for {
		select {
		case <-s.net.stop:
			return
		case <-s.net.kick:
			s.a.mu.Lock()
			if s.a.sh == s {
				s.groupRead()
			}
			s.a.mu.Unlock()
		}
	}
}

// tuned liste les fréquences de l'ATC réglées sur les radios d'un joueur.
func (s *Shared) tuned(p srsPeer) (l []tuning) {
	if p.RadioInfo == nil {
		return nil
	}
	for _, r := range p.RadioInfo.Radios {
		if t := (tuning{r.Freq, r.Mod}); r.Freq > 1e6 && r.Mod <= 1 && atcFreq(s.a.e, t.MHz()) && !slices.Contains(l, t) {
			l = append(l, t)
		}
	}
	return
}

// svcFreqs donne toutes les fréquences de la position en contact.
func (e *Engine) svcFreqs(p *Pilot) []float64 {
	switch {
	case sideSvc(p.Svc):
		return e.stationFreqs(p.Svc)
	case routeSvc(p.Svc):
		return e.zoneFreqs(e.zone(p), p.Svc)
	case p.Svc == "":
		return e.F.Freqs(svcTower)
	}
	return e.F.Freqs(p.Svc)
}

// say émet la réponse de l'ATC à un joueur (verrou tenu).
func (s *Shared) say(x *seat, p *Pilot, text string) {
	if s.grp != nil {
		s.groupSay(x, p, text)
		return
	}
	a, e := s.a, s.engine(x)
	if !x.host {
		a.logLine("atc", text, "à "+x.peer.Name)
	}
	if x.chat != "" && time.Since(x.chatAt) < 30*time.Second {
		chatBack(x.chat, text)
	}
	fs := e.svcFreqs(p)
	in := func(t tuning) bool {
		return slices.ContainsFunc(fs, func(v float64) bool { return math.Abs(v-t.MHz()) < 0.012 })
	}
	on, l := tuning{}, s.ears(x)
	switch i := slices.IndexFunc(l, in); {
	case in(x.on) && (len(l) == 0 || slices.Contains(l, x.on)):
		on = x.on
	case i >= 0:
		on = l[i]
	case x.on.Hz > 0 && in(x.on):
		on = x.on
	default:
		if now := time.Now(); x.chat == "" && now.Sub(x.missed) > 30*time.Second {
			x.missed = now
			a.logLine("info", x.peer.Name+" n'écoute pas "+e.station(p, p.Svc)+", "+svcFreq(e, p)+".", "")
		}
		return
	}
	s.speak(x.peer.Coalition, on, text, e.voiceOf(p), func() {
		if p.lastAt = time.Now(); x.host {
			a.spoke(p)
		}
	})
}

// speak met un message en file sur une fréquence. done s'exécute verrou tenu.
func (s *Shared) speak(side int, on tuning, text string, voice int, done func()) {
	a := s.a
	s.net.Say(side, on, func() []float32 {
		a.mu.Lock()
		syn, speed := a.syn, float32(a.cfg.Speed)
		a.mu.Unlock()
		if syn == nil {
			return nil
		}
		s.voice.Lock()
		defer s.voice.Unlock()
		pcm, rate := syn.Speak(text, voice, speed)
		return resample(pcm, rate, srsRate)
	}, func() {
		a.mu.Lock()
		done()
		a.mu.Unlock()
	})
}

// tick fait vivre les moteurs, une fois par seconde (verrou tenu).
func (s *Shared) tick(now time.Time) {
	a := s.a
	s.linkTick(now)
	peers := s.peers()
	if !s.active() {
		peers = nil // un autre contrôle : aucune radio écoutée
	}
	s.crewTick(peers, now)
	want := map[int][]tuning{}
	atis := map[tuning]int{}
	for _, p := range peers {
		for _, t := range s.tuned(p) {
			if !slices.Contains(want[p.Coalition], t) {
				want[p.Coalition] = append(want[p.Coalition], t)
			}
			if atisField(a.e.F.Map, t.MHz(), nil) != nil {
				atis[t] = p.Coalition
			}
		}
	}
	for _, l := range want {
		sort.Slice(l, func(i, j int) bool { return l[i].Hz < l[j].Hz || l[i].Hz == l[j].Hz && l[i].Mod < l[j].Mod })
	}
	if s.grp == nil {
		s.net.Listen(want)
	} else {
		clear(atis) // chacun l'entend de son propre Ogma
	}
	for id, w := range s.world {
		if now.Sub(w.at) > 15*time.Second {
			delete(s.world, id)
		}
	}
	for id, w := range s.ships {
		if now.Sub(w.at) > 30*time.Second {
			delete(s.ships, id)
		}
	}
	// Ogma sur un serveur sans pilote : le théâtre vient du premier joueur vu.
	if a.e.Tr.Own == nil && a.cfg.Source == "dcs" && a.cfg.Field == "" {
		for _, w := range s.world {
			if f, d := nearestMap(w.o.Lat, w.o.Lon, a.e.Theatre.Map, a.e.F.Map); f.Map != a.e.F.Map && d < 200*nm {
				a.e.SetField(f)
			}
			break
		}
	}
	var all []*Engine
	for k, x := range s.seats {
		if now.Sub(x.talked) > 20*time.Minute {
			delete(s.seats, k)
			continue
		}
		all = append(all, s.engine(x))
	}
	a.e.Peers = nil
	for _, x := range s.seats {
		e := s.engine(x)
		e.Peers, e.Slots = all, s.a.cfg.Slots
		s.iaSeat(x, e)
		if i := x.iff(); i != nil && e.WantXP() {
			code := i.Mode3
			if i.Status == 0 {
				code = -1
			}
			e.SetXP(code, i.Status == 2)
		}
		if x.host {
			continue
		}
		s.weather(e)
		e.Plan = FlightPlan{}
		if f := a.plans.planOf(e.F.Map, x.named(e.Pilots["own"])); f != nil {
			e.Plan = a.enginePlan(f)
		}
		e.Tick()
		if a.e.Theatre.Sure { // tout le monde vole sur la même carte
			e.Theatre = a.e.Theatre
		} else if a.e.Tr.Own != nil {
			e.Theatre = Theatre{Map: a.e.F.Map}
		}
		e.Follow()
	}
	s.airTalk(now)
	for t, side := range atis {
		s.atisOn(t, side, now)
	}
}

// iaSeat laisse l'ATC d'un joueur commander les avions IA de la partie, quand
// elle tourne sur ce PC (verrou tenu). airTalk fait entendre l'échange.
func (s *Shared) iaSeat(x *seat, e *Engine) {
	e.Order, e.Human = nil, nil
	if s.active() && s.a.iaMay() {
		e.Order = iaSend
		e.Human = func(t *Track) bool {
			return slices.ContainsFunc(s.net.Peers(), func(p srsPeer) bool { return (&seat{peer: p}).is(Obs{ID: t.ID, Pilot: t.Pilot}) })
		}
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// atisOn lit l'ATIS en boucle tant qu'un joueur l'écoute.
func (s *Shared) atisOn(t tuning, side int, now time.Time) {
	r := s.runs[t]
	if r == nil {
		r = &atisRun{}
		s.runs[t] = r
	}
	if r.busy || now.Before(r.next) || s.a.syn == nil {
		return
	}
	f := atisField(s.a.e.F.Map, t.MHz(), s.a.e.F)
	e := s.a.e
	if f.main() != e.F.main() {
		if e = s.atis[f]; e == nil {
			e = newEngine(f)
			s.atis[f] = e
		}
		s.weather(e)
	}
	_, text := e.atis()
	r.busy = true
	s.speak(side, t, text, e.voiceOf(&Pilot{Svc: "atis"}), func() { r.busy, r.next = false, time.Now().Add(4*time.Second) })
}

// view décrit le mode Partagé pour la fenêtre (verrou tenu).
func (s *Shared) view() map[string]any {
	ok, err := s.net.State()
	type pl struct {
		Name string `json:"name"`
		On   string `json:"on"`             // positions à l'écoute de ses radios
		Seen bool   `json:"seen"`           // avion trouvé dans DCS
		Hot  bool   `json:"hot"`            // en contact
		With string `json:"with,omitempty"` // même avion que
	}
	l := []pl{}
	for _, p := range s.peers() {
		v := pl{Name: p.Name}
		var st []string
		e := s.a.e
		x := s.seats[s.key(p)]
		if x != nil {
			v.Hot = true
			if s.base(p) != s.base(x.peer) {
				if v.With = x.peer.Name; x.host {
					v.With = s.a.player
				}
			}
			e = s.engine(x)
			v.Seen = e.Tr.Own != nil
		} else {
			y := &seat{peer: p}
			for _, w := range s.world {
				v.Seen = v.Seen || y.is(w.o)
			}
			v.Seen = v.Seen || s.a.isHost(p) && s.a.e.Tr.Own != nil
		}
		for _, t := range s.tuned(p) {
			for _, h := range e.listeners([]float64{t.MHz()}) {
				st = append(st, e.heardName(h))
				break
			}
		}
		v.On = strings.Join(st, ", ")
		l = append(l, v)
	}
	return map[string]any{"ok": ok, "err": err, "players": l, "slots": s.slots(), "link": s.linkView(), "group": s.grp != nil}
}

func (a *App) sharedView() any {
	if a.sh == nil {
		if a.cfg.Group && !groupReady(a.cfg.GroupCode) {
			return map[string]any{"code": true}
		}
		if a.srsJoin {
			return map[string]any{"wait": true}
		}
		return nil
	}
	v := a.sh.view()
	if a.cfg.Group && a.cfg.GroupAddr != "" {
		return v
	}
	v["at"] = a.cfg.SrsAddr
	if a.srsAt != "" && a.srsAt != a.cfg.SrsAddr && !a.cfg.SrsManual {
		v["other"] = a.srsAt
	}
	return v
}

// hostSeat est la place du joueur de ce PC (verrou tenu).
func (s *Shared) hostSeat() *seat {
	for _, x := range s.seats {
		if x.host {
			return x
		}
	}
	for _, p := range s.net.Peers() {
		if s.grp == nil && s.a.isHost(p) { // entre amis, le client SRS du joueur ne compte pas
			return s.seat(p)
		}
	}
	return &seat{host: true, peer: srsPeer{Name: s.a.player}}
}
