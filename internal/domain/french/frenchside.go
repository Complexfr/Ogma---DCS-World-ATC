package french

import (
	"strings"

	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Requests made in French to stations without an airfield: AWACS, JTAC, carrier,
// range. Order matters, long expressions first.
var frSideAll = []frRewrite{
	frRe(`(vous pouvez |pouvez vous |peux tu )?(repet\w+|redites?)|(pas|rien) (compris|recu|entendu|copie)`, "say again"),
	frRe(`(essai|test|controle) (de la |de )?radio|comment (me |vous me |tu me |m')?(recevez|recois|entendez|entends)( vous| tu)?( moi)?`, "radio check"),
	frRe(`(controle|controleur|verifi\w+) (du |mon |le |de )?(transpondeur|transpondant|i ?f ?f)`, "transponder check"),
	frRe(`porte ?avions?|le bateau`, "carrier"),
	frRe(`champ de tirs?`, "range control"),
	frRe(`bien recu|recu|compris|copie|d'accord`, "roger"),
	frRe(`merci( beaucoup)?`, "thanks"),
	frRe(`bonjour|bonsoir`, "hello"),
	frRe(`au revoir|bonne (journee|soiree|nuit)|je (vous )?quitte( la frequence)?|quitte la frequence`, "leaving frequency"),
}

var frSide = map[string][]frRewrite{
	station.Awacs: {
		frRe(`(annul\w+|abandon\w+|stopp?e\w*) (le |l')?(raid|assaut)`, "abort the raid"),
		frRe(`(annul\w+|abandon\w+|laiss\w+|arret\w+) (l'|la |le )?(interception|tomber)( la cible)?|laisse tomber`, "skip it"),
		frRe(`((quelle est |donne\w* |confirme\w* )(moi )?)?(mon |notre |l'|le )?(heure sur (l')?objectif|creneau|heure de depart)`, "say time on target"),
		frRe(`(demande |rejoin\w+ |pour )+(un |le |du )?raid`, "request raid"),
		frRe(`(une |la )?(route|voie|trajectoire) (sure|libre|de contournement)|contourn\w+( les| la)?( menaces?| missiles?)?|evit\w+ (les |la )?(menaces?|missiles?|sam)`, "safe route"),
		frRe(`(des |les |quelles )?(menaces|missiles|defenses?) (sol[- ]?air|au sol|connues?)|(les |des )?sites? sol[- ]?air|sol[- ]?air`, "surface threats"),
		frRe(`(cible|groupe|bandit|objectif) suivante?|(prochaine?|autre) (cible|groupe|bandit)`, "next target"),
		frRe(`(j'|je m'|on s'|nous |je )?engag\w+|(demande |pour )?(une |l')?interception|(cap|vecteurs?|guidage) (vers |sur )?(la |le |les )?(cible|bandit|groupe)`, "commit"),
		frRe(`(j'ai )?(la )?cible (accrochee|verrouillee|au radar)|verrouillee?|accrochee?`, "judy"),
		frRe(`(j'ai )?perdu (la cible|le contact)|besoin d'aide`, "lost contact"),
		frRe(`(je |on )?pousse`, "pushing"),
		frRe(`(je |on |nous )?(refus\w+|annul\w+|decline\w*)( (la|cette|ma|notre))*( (mission|tache))?|(mission|tache) (refusee|annulee)`, "cancel tasking"),
		frRe(`(je |on |nous |j')?(accept\w+|pren\w+)( (la|cette))*( (mission|tache))?|affirmatif|affirme`, "accept tasking"),
		frRe(`(une |la |quelle |nouvelle |autre )*(mission|tache)( de| d'| du)?`, "request tasking"),
		frRe(`sauvetage`, "rescue"), frRe(`convoyage`, "ferry"), frRe(`passagers?`, "passenger"), frRe(`reconnaissance|reco`, "recon"),
		frRe(`ravitaillement (est )?(termine|fini|effectue|complet)|(je |on )?quitte le ravitailleur`, "refuel complete"),
		frRe(`ravitaill\w+( en vol)?`, "vector to tanker"),
		frRe(`(terrain|aeroport|base|piste)s? (le |la )?plus proche|deroutement|terrain de degagement`, "nearest airfield"),
		frRe(`(cap|vecteurs?|direction|guidage|ou (est|se trouve)) (vers |pour |sur )?(le |la )?(carrier|bateau)`, "vector to mother"),
		frRe(`(cap|vecteurs?|direction|guidage) (vers |pour )?(le |la |l')?(survivant|pilote|naufrage)|(ou (est|se trouve) )(le |la )?(survivant|pilote)`, "vector to survivor"),
		frRe(`(survivant|pilote|equipage) (est )?(a bord|recupere|embarque)`, "survivor on board"),
		frRe(`(pilote|equipage) (est )?(ejecte|au sol|tombe|a terre)|ejection|parachutes?|avion (abattu ami|au sol)`, "pilot down"),
		frRe(`survivant|pilote`, "survivor"),
		frRe(`(menace|bandit|bogey|ennemi|hostile|contact|avion ennemi)s? (le |la )?plus proches?|(ou (est|sont) )(le |la |les |l')?(bandits?|ennemis?|menaces?|hostiles?)`, "bogey dope"),
		frRe(`(demande |donne\w* )?(la |une |l'|le )?(situation( aerienne| tactique)?|image|tableau|picture)`, "request picture"),
		frRe(`(declar\w+|identifi\w+)( (le |la |ce |l')?(contact|groupe|avion))?`, "declare"),
		frRe(`(retour|rentr\w+|retourn\w+) (a |vers |a la |au )*(la )?(base|terrain|maison)|(je |on |nous )?rentr\w+`, "returning to base"),
		frRe(`(cap|vecteurs?|direction|guidage) (vers |pour |de |sur )?(le |la |l')?(base|terrain|maison|retour)`, "vector to home plate"),
		frRe(`(ou (suis je|je suis|sommes nous)|ma position|notre position|je suis perdu)`, "say my position"),
		frRe(`(d'|en |une )?alerte( a)?( 5| cinq)?( minutes)?|decollage sur alerte`, "alert five"),
		frRe(`compte rendu( de (mission|vol))?|objectifs? detruits?`, "in flight report"),
		frRe(`(bandit|avion|ennemi|mig|un|hostile) (abattu|descendu|detruit)|abattu`, "splash one"),
		frRe(`autonomie( de)?`, "playtime"),
		frRe(`(en |sur )(zone|station)|en l'air|(je me |on se )?presente\w*|avec vous`, "checking in"),
	},
	station.Jtac: {
		frRe(`(pret|prets|prete) (a |au |pour )*(copier|noter|le |les |la )*(9|neuf)?[- ]?(lignes?)?|(9|neuf) lignes?|(nouvel |nouveau |prochain |autre |un )*(objectif|cible) suivante?|(nouvel|nouvelle|autre|prochain|prochaine) (objectif|cible)|(demande |je demande )(un |une |l')?(objectif|cible)`, "ready for nine line"),
		frRe(`(objectif|cible|visuel) (en vue|acquis\w*|identifie\w*|vue?)|j'ai (la |le |l')?(visuel|objectif|cible)|visuel (sur )?(l'|la )?(objectif|cible)`, "tally target"),
		frRe(`(pas|aucun|negatif|rien) (en vue|visuel|de visuel)|je (ne )?(vois|le vois) (pas|rien)|je cherche`, "no joy"),
		frRe(`(je suis |on est )?(en passe|en entree|en attaque|en finale|j'attaque|j'entre|rentre en passe|debut de passe|a l'attaque)`, "in hot"),
		frRe(`(bombes?|missiles?|roquettes?|munitions?) (larguee?s?|tiree?s?|parti\w*|en route)|(je )?(degage\w*|ressource|sorti|largu\w+)|fin de passe|tir (termine|effectue)|bilan`, "off safe"),
		frRe(`(cap|vecteurs?|direction|guidage|ou (est|se trouve)) (vers |pour |sur )?(l'|la |le )?(objectif|cible)?`, "vector to target"),
		frRe(`(en |sur )(zone|station)|disponible|(je me |on se )?presente\w*|avec vous`, "checking in"),
	},
	station.Range: {
		frRe(`(travail|tirs?|exercice|seance|entrainement) (est )?(termine\w*|fini\w*)|(je |on )?(quitte|libere)( le)?( range control)?|j'ai (termine|fini)`, "range work complete"),
		frRe(`(mon |mes |quel est mon |le )?(scores?|resultats?|notes?|classement|rang|moyenne)`, "say my score"),
		frRe(`(je suis |on est )?(en passe|en entree|en attaque|en finale|j'attaque|rentre en passe|debut de passe)`, "in hot"),
		frRe(`(je )?(degage\w*|ressource|sorti)|fin de passe|bombes? larguee?s?`, "off safe"),
		frRe(`(cap|vecteurs?|direction|guidage|ou (est|se trouve)) (vers |pour |sur )?(le |la )?(range control|champ)?`, "vector to the range"),
		frRe(`(demande |pour )?(l')?(entree|entrer|penetr\w+|acces|rejoindre|travailler)`, "request range entry"),
	},
	station.Boat: {
		frRe(`urgence|detresse|petrole (bas|court|mini)|(carburant|petrole) (minimum|bas|faible)|panne (de )?(moteur|reacteur)`, "emergency"),
		frRe(`(annul\w+|abandon\w+) (l'|le |mon )?appontage|annul\w+|appontage annule|(je |on )?(me |se )?deroute`, "cancel recovery"),
		frRe(`(appontage |cas )(cas )?(1|un)`, "inbound case 1"), frRe(`(appontage |cas )(cas )?(2|deux)`, "inbound case 2"), frRe(`(appontage |cas )(cas )?(3|trois)`, "inbound case 3"),
		frRe(`(boule|optique|miroir|bille|balle) (en vue|visuel)?|(j'ai )?(la )?(boule|balle|optique|miroir)`, "ball"),
		frRe(`remise? (de |des |les )?gaz|je remets (les )?gaz|passe manquee`, "bolter"),
		frRe(`plateforme|plate forme|platform`, "platform"),
		frRe(`(je )?(commence|debute|entame|quitte)( (la |l'))?(descente|approche|attente|empilement)?`, "commencing"),
		frRe(`(carrier|bateau)( est)? en vue|visuel( sur)?( le)? (carrier|bateau)|je vous vois( a 10)?`, "ship in sight"),
		frRe(`(par le |par )?travers`, "abeam"),
		frRe(`(pret )?(au |pour (le |l')?|demande (le |l'|un )?)?(catapultage|catapulte|decollage)`, "ready for launch"),
		frRe(`en l'air|catapulte\w* effectue|decolle`, "airborne"),
		frRe(`(etabli|etabl\w+|en) (en |dans )?(l')?(attente|empilement)`, "established in marshal"),
		frRe(`(a la )?verticale`, "overhead"),
		frRe(`(a l')?initiale?|au break|break|vent arriere`, "initial"),
		frRe(`(sur le pont|apponte|appontage (effectue|termine|reussi)|accroche)`, "on deck"),
		frRe(`(pour |demande |en rapprochement |retour |l')*(appontage|apponter|recuperation|rapprochement|retour)|(je me |on se )?presente\w*|avec vous`, "inbound for recovery"),
	},
}

// Station names, as French-speaking pilots call them.
var frStation = []frRewrite{
	frRe(`tour (du |de |des )?(porte ?avions?|bateau)`, "carrier tower"),
	frRe(`approche (du |de |des )?(porte ?avions?|bateau)`, "carrier approach"),
	frRe(`controle (du |de )?champ de tirs?|champ de tirs?`, "range control"),
	frRe(`marechal`, "marshal"), frRe(`guerrier|ouarior`, "warrior"), frRe(`magique|magi[ck]`, "magic"),
}

// FromFrenchSide turns into English what the pilot said to a station without an
// airfield. Returns "" if the phrase is not in French.
func FromFrenchSide(svc, raw string) string {
	t := FrPlainText.Replace(strings.ToLower(raw))
	t = strings.TrimSpace(ReFrSpace.ReplaceAllString(phrase.ReDot.ReplaceAllString(t, " $1"), " "))
	l := frSide[svc]
	if !station.OwnStation(svc) {
		l = frSide[station.Boat]
	}
	if len(l) == 0 {
		return ""
	}
	in := strings.ReplaceAll(t, "' ", "'")
	in = " " + strings.Join(frNumbers(strings.Fields(in)), " ") + " "
	t, hit := in, false
	for _, set := range [][]frRewrite{frStation, frSideAll, l} {
		for _, r := range set {
			if x := r.re.ReplaceAllString(t, " "+r.to+" "); x != t {
				t, hit = x, true
			}
		}
		t = " " + strings.Join(strings.Fields(t), " ") + " "
	}
	if !hit && !looksFrench(in) {
		return ""
	}
	return strings.Join(strings.Fields(t), " ")
}
