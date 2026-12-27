package main

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// Liaison entre plusieurs Ogma : ils se retrouvent sur le serveur SRS, sans
// autre réglage. Un seul contrôle, les autres attendent, lui donnent la position
// de leur avion et prennent le relais s'il disparaît.
//
// Chaque Ogma garde sur le serveur une connexion sans radio, dont le champ
// « unit » dit son état, et la position celle de son avion.

const (
	linkTag = "Ogma-lien" // début du champ « unit » de la connexion de liaison
	atcTag  = "Ogma-voix" // connexions qui portent la voix de l'ATC
	oldTag  = "Ogma"      // versions sans liaison, avant la 0.22.0

	roleATC   = "atc"    // contrôle
	roleReady = "pret"   // peut prendre le relais
	roleWant  = "veut"   // un contrôleur humain est ici : il demande la main
	roleHost  = "hote"   // la partie tourne ici : cet Ogma peut commander les avions IA
	roleBusy  = "attend" // voix ou reconnaissance pas encore chargées

	linkBeat = 5 * time.Second  // un signe de vie, même sans avion
	linkDead = 22 * time.Second // au-delà, l'autre Ogma ne répond plus
	linkWait = 3 * time.Second  // laisser les autres se faire connaître
)

// mate est un autre Ogma du même serveur.
type mate struct {
	guid, role, typ, pilot, id string
	ver                        string // « 0.34.3 » ; vide avant cette version
	claim                      bool   // demande la main pour sa version, sans personne aux commandes
	pos                        map[string]float64
	plans                      string // plans de vol déposés, codés
	side                       string
	agl                        float64 // hauteur, négative si inconnue
	seen                       time.Time
}

func linkText(ver, role, typ, pilot, id string) string {
	l := []string{linkTag, ver, role, typ, pilot, id}
	for i := range l {
		l[i] = strings.Map(func(r rune) rune {
			if r == '|' || r < ' ' {
				return ' '
			}
			return r
		}, l[i])
		if r := []rune(l[i]); len(r) > 48 {
			l[i] = string(r[:48])
		}
	}
	return strings.Join(l, "|")
}

func parseMate(p *srsPeer) (m mate, ok bool) {
	if p == nil || p.RadioInfo == nil {
		return m, false
	}
	l := strings.Split(p.RadioInfo.Unit, "|")
	if len(l) < 6 || l[0] != linkTag {
		return m, false
	}
	m = mate{guid: p.ClientGuid, role: l[2], typ: l[3], pilot: l[4], id: l[5], pos: p.Pos, agl: -1}
	m.ver, m.claim = verOf(l[1])
	if len(l) > 6 {
		m.plans = l[6]
	}
	return m, true
}

// verOf garde un numéro de version valable. Avant la 0.34.3, rien n'était annoncé.
// Un « + » dit que cet Ogma demande la main pour sa version.
func verOf(s string) (ver string, claim bool) {
	if s, claim = strings.CutSuffix(s, "+"); !newer(s, "0.0.0") {
		return "", false
	}
	return s, claim
}

// tag annonce notre version.
func (v *election) tag() string {
	if v.claim {
		return version + "+"
	}
	return version
}

// before dit si cet Ogma est plus ancien que la version v.
func (m mate) before(v string) bool { return newer(v, "0.0.0") && (m.ver == "" || newer(v, m.ver)) }

// ogma dit si cette connexion est celle d'un Ogma, et non d'un joueur.
func (p *srsPeer) ogma() bool {
	return p.RadioInfo != nil && (strings.HasPrefix(p.RadioInfo.Unit, oldTag+"-") || p.old())
}

// old reconnaît un Ogma trop ancien pour se partager le contrôle.
func (p *srsPeer) old() bool {
	return p.RadioInfo != nil && p.RadioInfo.Unit == oldTag && strings.HasPrefix(p.Name, "Ogma ATC")
}

// mates donne les autres Ogma en vie, et dit si une version ancienne contrôle.
func (n *srsNet) mates(now time.Time) (l []mate, old bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for g, p := range n.peers {
		if n.mine(g) {
			continue
		}
		old = old || p.old()
		if m, ok := parseMate(p); ok && now.Sub(n.seen[g]) < linkDead {
			m.seen = n.seen[g]
			l = append(l, m)
		}
	}
	slices.SortFunc(l, func(a, b mate) int { return strings.Compare(a.guid, b.guid) })
	return
}

// tell annonce notre état et la position de notre avion (nil : pas d'avion).
func (n *srsNet) tell(text string, own *Obs, now time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := n.link
	if c == nil || !c.ready || c.closed {
		return
	}
	moved := false
	pos := map[string]float64{"lat": 0, "lng": 0, "alt": 0}
	if own != nil {
		pos = map[string]float64{"lat": own.Lat, "lng": own.Lon, "alt": own.AltM}
		moved = true
	}
	switch {
	case text != c.text:
		c.text, c.pos = text, pos
		c.send(msgRadio)
	case moved || now.Sub(c.beatAt) > linkBeat:
		c.pos = pos
		c.beat = (c.beat + 1) % 10 // change toujours : le serveur ne relaie que ce qui change
		c.send(msgUpdate)
	default:
		return
	}
	c.beatAt = now
}

// election décide qui contrôle parmi les Ogma d'un même serveur.
type election struct {
	role  string          // "" : pas encore connecté
	lead  string          // qui contrôle, quand ce n'est pas nous
	old   bool            // une version ancienne contrôle déjà
	since time.Time       // début de l'attente en cours
	want  bool            // une personne tient une position ici
	host  bool            // la partie tourne sur ce PC, et ses avions IA obéissent
	ver   string          // notre version ; vide : ne pas comparer
	claim bool            // nous demandons la main à un Ogma plus ancien
	firm  map[string]bool // plus anciens qui gardent la main : une personne ou l'hôte y contrôle
}

// step fait avancer l'élection. took est vrai quand nous prenons le contrôle,
// relay quand c'est à la place d'un Ogma disparu.
func (v *election) step(me string, on, ready bool, l []mate, old bool, now time.Time) (took, relay bool) {
	if !on {
		v.role, v.since = "", time.Time{}
		return
	}
	if v.since.IsZero() {
		v.since = now
	}
	// Un Ogma plus ancien peut avoir des défauts corrigés depuis : le plus récent
	// demande la main, comme le ferait une personne, ce que l'ancien sait céder.
	// Celui où une personne ou l'hôte de la partie contrôle la garde.
	stale, led := false, false
	for _, m := range l {
		if !m.before(v.ver) {
			led = led || m.role == roleATC || m.role == roleHost || m.role == roleWant && (!m.claim || m.guid < me || newer(m.ver, v.ver))
			continue
		}
		switch m.role {
		case roleWant, roleHost:
			if v.firm == nil {
				v.firm = map[string]bool{}
			}
			if !m.claim {
				v.firm[m.guid] = true
			}
		case roleReady, roleBusy:
			delete(v.firm, m.guid)
		}
		stale = stale || m.role == roleATC || m.role == roleReady
		led = led || v.firm[m.guid]
	}
	v.claim = ready && stale && !led && v.role != roleATC && !v.want && !v.host
	want := v.want || v.claim
	mine := roleBusy
	if ready {
		mine = roleReady
		if v.host {
			mine = roleHost
		}
		if want {
			mine = roleWant
		}
	}
	// Une personne qui contrôle passe avant l'hôte de la partie, et lui avant les autres.
	asked := slices.ContainsFunc(l, func(m mate) bool {
		if m.claim && (v.want || v.host || v.role == roleATC && !newer(m.ver, v.ver)) {
			return false // une demande de version ne passe ni une personne, ni l'hôte, ni un égal qui contrôle
		}
		return m.role == roleWant && (!want || m.guid < me) || m.role == roleHost && !want && (!v.host || m.guid < me)
	})
	i := slices.IndexFunc(l, func(m mate) bool { return m.role == roleATC })
	if v.role == roleATC {
		// Deux à la fois : le premier dans l'ordre des identifiants garde la main.
		// Une personne qui veut contrôler passe avant un Ogma seul.
		if ready && (i < 0 || me < l[i].guid) && (v.want || !asked) {
			return
		}
		if !v.want && !v.host && i >= 0 && l[i].before(v.ver) && !v.firm[l[i].guid] {
			mine, v.claim = roleWant, true
		}
		v.role, v.since = mine, now
		return
	}
	v.role, v.old = mine, false
	switch {
	case i >= 0:
		v.lead, v.since = l[i].name(), now
	case old:
		v.old, v.lead, v.since = true, "", now
	case asked:
		v.since = now
	case want || v.host:
		took = now.Sub(v.since) >= linkWait
	case !ready || slices.ContainsFunc(l, func(m mate) bool { return m.role == roleReady && m.guid < me }):
		// Un autre passe avant nous. Il a le temps de se déclarer, pas plus.
		if ready && now.Sub(v.since) > 3*linkWait {
			took = true
		}
	case now.Sub(v.since) >= linkWait:
		took = true
	}
	if took {
		relay = v.lead != ""
		v.role, v.lead = roleATC, ""
	}
	return
}

func (m mate) name() string {
	if m.pilot != "" {
		return m.pilot
	}
	return "un autre joueur"
}

// active dit si c'est cet Ogma qui contrôle (verrou tenu).
func (s *Shared) active() bool { return s.vote.role == roleATC }

// standby dit si un autre Ogma contrôle à notre place (verrou tenu).
func (a *App) standby() bool { return a.sh != nil && !a.sh.active() }

// linkTick entretient la liaison, une fois par seconde (verrou tenu).
func (s *Shared) linkTick(now time.Time) {
	a := s.a
	l, old := s.mates(now)
	on := s.net.linked()
	was := s.vote.role
	s.vote.want, s.vote.host, s.vote.ver = a.controls(), a.iaMay(), version
	took, relay := s.vote.step(s.net.linkGuid(), on, a.rec != nil && a.syn != nil, l, old, now)
	switch {
	case took:
		s.begin(relay)
	case was == roleATC && !s.active():
		a.logLine("info", "Tu ne contrôles plus.", "")
	}
	if s.vote.lead != s.told {
		if s.told = s.vote.lead; s.told != "" {
			a.logLine("info", "L'Ogma de "+s.told+" contrôle pour "+s.whom()+". Le tien prendra le relais s'il se coupe.", "")
		}
	}
	if s.grp != nil {
		s.groupTick(now)
		s.groupSend(now, false)
	} else {
		s.linkTell(now)
	}
	s.versions(l)
	for _, m := range l {
		a.planHear(m)
	}
	s.linkPlanes(l, now)
}

// versions signale une fois chaque Ogma d'une autre version (verrou tenu).
func (s *Shared) versions(l []mate) {
	for _, m := range l {
		k := m.guid + "|" + m.ver
		if s.verTold[k] || m.pilot == "" {
			continue
		}
		text := ""
		switch {
		case m.ver == "":
			text = "L'Ogma de " + m.name() + " est plus ancien que le tien (" + version + "). Il doit le mettre à jour."
		case m.before(version):
			text = "L'Ogma de " + m.name() + " est en " + m.ver + ", le tien en " + version + ". Il doit le mettre à jour."
		case newer(m.ver, version):
			text = "L'Ogma de " + m.name() + " est en " + m.ver + ", plus récent que le tien (" + version + "). Mets le tien à jour."
		}
		if s.verTold == nil {
			s.verTold = map[string]bool{}
		}
		s.verTold[k] = true
		if text != "" {
			s.a.logLine("info", text, "")
		}
	}
}

// whom nomme ceux que cet Ogma contrôle.
func (s *Shared) whom() string {
	if s.grp != nil {
		return "ton groupe"
	}
	return "tout le monde"
}

// linkTell annonce notre avion aux autres (verrou tenu).
func (s *Shared) linkTell(now time.Time) {
	a := s.a
	var own *Obs
	typ, id := "", ""
	if o := a.e.Tr.Own; o != nil && a.cfg.Source == "dcs" && now.Sub(o.Seen) < 5*time.Second {
		lat, lon := a.e.F.Geo(o.Pos)
		own, typ, id = &Obs{Lat: lat, Lon: lon, AltM: o.AltFt * ft}, o.Type, a.ownID
	}
	text := linkText(s.vote.tag(), s.vote.role, typ, a.player, id)
	if c := a.planCast(); c != "" {
		text += "|" + c
	}
	s.net.tell(text, own, now)
}

// linkPlanes ajoute les avions des autres, quand DCS ne nous les montre pas.
func (s *Shared) linkPlanes(l []mate, now time.Time) {
	a := s.a
	s.shared = 0
	for _, m := range l {
		lat, lon := m.pos["lat"], m.pos["lng"]
		if m.id == "" || m.id == a.ownID || lat == 0 && lon == 0 || math.Abs(lat) > 90 || math.Abs(lon) > 180 || lat != lat || lon != lon || a.cfg.Source != "dcs" {
			continue
		}
		s.shared++
		key := "x" + m.id
		known := false
		for k, w := range s.world {
			known = known || !w.link && now.Sub(w.at) < 4*time.Second && (k == key || m.pilot != "" && pilotKey(w.o.Pilot) == pilotKey(m.pilot))
		}
		if !known {
			a.put(Obs{ID: key, Pilot: m.pilot, Type: m.typ, Side: m.side, Lat: lat, Lon: lon, AltM: m.pos["alt"], AGLm: m.agl}, m.seen, false)
			if w, ok := s.world[key]; ok {
				w.link = true
				s.world[key] = w
			}
		}
	}
}

// begin prend le contrôle : tout repart à zéro, les joueurs rappellent.
func (s *Shared) begin(relay bool) {
	a := s.a
	s.seats = map[string]*seat{}
	delete(a.e.Pilots, "own")
	a.own()
	s.runs = map[tuning]*atisRun{}
	if !relay {
		text := "Ton Ogma contrôle pour tout le serveur SRS."
		if s.grp != nil {
			text = "Ton Ogma contrôle pour ton groupe."
		}
		a.logLine("info", text, "")
		return
	}
	a.logLine("info", "Tu prends le relais du contrôle.", "")
	if s.grp != nil {
		text := "All stations, controller change, say again your last request."
		m := groupMsg{T: saidATC, Text: text, Who: "ATC", Svc: svcTower, Mood: 1}
		s.cast(m)
		s.groupPlay(m, true)
		return
	}
	// Prévenir une fois sur chaque fréquence de tour, sol, approche ou en-route réglée.
	done := map[tuning]bool{}
	for _, p := range s.net.Peers() {
		for _, t := range s.tuned(p) {
			if !done[t] && atisField(a.e.F.Map, t.MHz(), nil) == nil {
				done[t] = true
				text := "all stations, controller change, say again your last request"
				a.logLine("atc", text, mhz([]float64{t.MHz()}))
				s.speak(p.Coalition, t, a.e.french(svcTower, text, ""), 0, func() {})
			}
		}
	}
}

func (n *srsNet) linked() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.link != nil && n.link.ready
}

func (n *srsNet) linkGuid() string { return n.link.guid }

// linkView résume la liaison pour la fenêtre (verrou tenu).
func (s *Shared) linkView() map[string]any {
	l, _ := s.mates(time.Now())
	names := []string{}
	for _, m := range l {
		n := m.name()
		if m.before(version) {
			n += " (version " + cmp.Or(m.ver, "plus ancienne") + ")"
		} else if newer(m.ver, version) {
			n += " (version " + m.ver + ", plus récente)"
		}
		names = append(names, n)
	}
	text := ""
	switch v := s.vote; {
	case v.role == roleATC && len(names) == 0:
		text = "Ton Ogma contrôle."
	case v.role == roleATC:
		text = "Ton Ogma contrôle. En relais : " + strings.Join(names, ", ") + "."
	case v.old:
		text = "Un Ogma plus ancien contrôle déjà. Mettez tous la même version."
	case v.claim && v.lead != "":
		text = "L'Ogma de " + v.lead + " est plus ancien : le tien prend le contrôle."
	case v.lead != "":
		text = "L'Ogma de " + v.lead + " contrôle. Le tien prendra le relais s'il se coupe."
	case v.role == roleBusy:
		text = "En attente : la voix et la reconnaissance ne sont pas encore prêtes."
	case v.role != "":
		text = "Recherche des autres Ogma…"
	}
	if g := s.grp; g != nil && len(names) == 0 && g.foreign > 0 {
		text += " Un autre groupe est aussi sur ce serveur : si c'est le tien, vérifiez que vous avez le même code."
	}
	return map[string]any{"text": text, "role": s.vote.role, "others": names, "positions": s.shared}
}
