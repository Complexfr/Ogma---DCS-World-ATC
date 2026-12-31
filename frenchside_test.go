package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
)

var msgs struct {
	sync.Mutex
	miss map[string]string
}

// heardMsg relève les messages des stations sans terrain pendant les essais :
// tous doivent avoir leur traduction.
func heardMsg(p *Pilot, s string) {
	if p == nil || p.Svc == "" || !sideSvc(p.Svc) {
		return
	}
	msgs.Lock()
	defer msgs.Unlock()
	if msgs.miss == nil {
		msgs.miss = map[string]string{}
	}
	toFrench(s, p.Callsign, func(x string) {
		if sideNames[p.Svc] != x && !reExact.MatchString(x) {
			msgs.miss[x] = s
		}
	})
}

func TestMain(m *testing.M) {
	savedGames = func() []string { return nil } // jamais les Parties enregistrées de ce PC
	code := m.Run()
	var l []string
	for x, s := range msgs.miss {
		l = append(l, fmt.Sprintf("    _test.go: pas de français pour %q dans %q", x, s))
	}
	sort.Strings(l)
	if len(l) > 0 {
		fmt.Println(strings.Join(l, "\n"))
		code = max(code, 1)
	}
	os.Exit(code)
}

// Demandes françaises aux stations sans terrain : la bonne intention.
func TestFrenchSide(t *testing.T) {
	for _, l := range strings.Split(strings.TrimSpace(`
awacs|dope|Magic, Colt 1-1, menace la plus proche
awacs|dope|Magic, Colt 1-1, demande bogey dope
awacs|dope|Magic, Colt 1-1, où sont les bandits ?
awacs|picture|Magic, Colt 1-1, demande situation aérienne
awacs|picture|Magic, Colt 1-1, donnez-moi l'image
awacs|declare|Magic, Colt 1-1, identifiez contact 270 pour 30
awacs|tanker|Magic, Colt 1-1, demande ravitaillement
awacs|tanker|Magic, Colt 1-1, cap vers le ravitailleur
awacs|fueled|Magic, Colt 1-1, ravitaillement terminé
awacs|divert|Magic, Colt 1-1, terrain le plus proche
awacs|mother|Magic, Colt 1-1, cap vers le porte-avions
awacs|home|Magic, Colt 1-1, cap vers la base
awacs|alpha|Magic, Colt 1-1, où suis-je ?
awacs|rtb|Magic, Colt 1-1, retour à la base
awacs|tasking|Magic, Colt 1-1, demande mission
awacs|tasking|Magic, Colt 1-1, demande une mission de sauvetage
awacs|accept|Magic, Colt 1-1, j'accepte la mission
awacs|refuse|Magic, Colt 1-1, je refuse la mission
awacs|ejected|Magic, Colt 1-1, pilote éjecté
awacs|rescued|Magic, Colt 1-1, survivant à bord
awacs|survivor|Magic, Colt 1-1, cap vers le survivant
awacs|alert|Magic, Colt 1-1, en alerte 5
awacs|parrot|Magic, Colt 1-1, vérification transpondeur
awacs|splash|Magic, Colt 1-1, bandit abattu
awacs|checkin|Magic, Colt 1-1, en zone
awacs|checkin|Magic, Colt 1-1, bonjour
awacs|leave|Magic, Colt 1-1, au revoir
awacs|sayagain|Magic, Colt 1-1, répétez
awacs|radiocheck|Magic, Colt 1-1, essai radio
awacs|ack|Reçu, Colt 1-1
jtac|checkin|Warrior, Colt 1-1, en zone
jtac|nine|Warrior, Colt 1-1, prêt pour le 9 lignes
jtac|nine|Warrior, Colt 1-1, prêt à copier
jtac|nine|Warrior, Colt 1-1, demande un objectif
jtac|tally|Warrior, Colt 1-1, objectif en vue
jtac|nojoy|Warrior, Colt 1-1, pas en vue
jtac|hot|Warrior, Colt 1-1, en passe
jtac|off|Warrior, Colt 1-1, bombe larguée
jtac|where|Warrior, Colt 1-1, où est l'objectif ?
jtac|leave|Warrior, Colt 1-1, je quitte la fréquence
range|enter|Champ de tir, Colt 1-1, demande entrée
range|hot|Champ de tir, Colt 1-1, en passe
range|off|Champ de tir, Colt 1-1, dégagé
range|score|Champ de tir, Colt 1-1, mon score
range|leave|Champ de tir, Colt 1-1, tir terminé
range|where|Champ de tir, Colt 1-1, où est le champ de tir ?
marshal|inbound|Marshal, Colt 1-1, demande appontage
marshal|inbound|Marshal, Colt 1-1, pour appontage cas 3
marshal|established|Marshal, Colt 1-1, établi en attente
marshal|commence|Marshal, Colt 1-1, je commence la descente
marshal|see10|Marshal, Colt 1-1, porte-avions en vue
catcca|platform|Approche porte-avions, Colt 1-1, plateforme
boat|overhead|Tour porte-avions, Colt 1-1, verticale
boat|break|Tour porte-avions, Colt 1-1, au break
boat|abeam|Tour porte-avions, Colt 1-1, par le travers
boat|ball|Colt 1-1, miroir
boat|bolter|Colt 1-1, remise de gaz
boat|launch|Tour porte-avions, Colt 1-1, prêt pour le catapultage
boat|airborne|Tour porte-avions, Colt 1-1, en l'air
boat|emergency|Tour porte-avions, Colt 1-1, urgence
boat|cancel|Tour porte-avions, Colt 1-1, annule appontage`), "\n") {
		c := strings.SplitN(l, "|", 3)
		x := fromFrenchSide(c[0], c[2])
		if in := pickOrder(ordersOf(c[0]), plainText(x), 0.3); in != c[1] {
			t.Errorf("%s : %q -> %q : %s", c[0], c[2], x, in)
		}
	}
	// L'anglais reste compris quand l'ATC parle français.
	for _, svc := range sideSvcs {
		for _, o := range ordersOf(svc) {
			for _, s := range o.say {
				x := fromFrenchSide(svc, s.text)
				if x == "" {
					x = s.text
				}
				if in := pickOrder(ordersOf(svc), plainText(x), 0.3); in != pickOrder(ordersOf(svc), s.text, 0.3) {
					t.Errorf("%s : anglais %q -> %q : %s", svc, s.text, x, in)
				}
			}
		}
	}
}
