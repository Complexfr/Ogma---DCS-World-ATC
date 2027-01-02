package french

import (
	"regexp"
	"strings"

	"ogma/internal/domain/phrase"
)

// Pilot phrases in French, turned into the English words nlu.go understands.
// English passes through unchanged: the two can be mixed.

var FrPlainText = strings.NewReplacer("à", "a", "â", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ç", "c", "œ", "oe", "’", "'", "-", " ")

// Words that only exist in French: one is enough to recognise the language.
var reFrench = regexp.MustCompile(`\b(piste|je|j'\w*|l'\w+|d'\w+|n'\w+|s'\w+|qu'\w+|tu|vous|nous|est|pour|de|du|des|la|le|les|au|aux|avec|sol|tour|approche|demande\w*|pret|autorise|autorisation|roul\w+|decoll\w*|atterri\w*|vent|arriere|finale|degage\w*|cap|mont\w+|descen\w+|recu|compris|repet\w+|negatif|affirmatif|oui|non|bonjour|bonsoir|au revoir|trafic|en vue|nord|ouest|sud|nautiques?|pieds|milles?|essai|remise|remets|urgence|panne|carburant|mise en route|point|transpond\w*|affiche|annule\w*|quitte\w*|merci|deux|trois|quatre|cinq|sept|huit|neuf|dix|on|passe\w*|bonne|voudr\w+|xdecolle|train|verts?|onze|douze|treize|quinze|seize|vingt|trente|quarante|cinquante|soixante|cent|mille|zero|un|attente|parking|verticale|base|etabli\w*|toucher|passage|guidage|meteo|pression|vol|attend\w*|une|minute|patiente\w*|maintiens|contacte|munition|desarmement|freinage|brin|crosse|givrage|oiseaux?|cisaillement|forte|legere|donne[zr]?|ma|couleur|longueur|evitement|combien)\b`)
var reEnglish = regexp.MustCompile(`\b(the|request|ready|for|runway|cleared|tower|ground|to|inbound|landing|turning|downwind|squawk|report|wilco|with|you|have|miles|feet|taxi|takeoff|airborne|leaving|say|is|of|north|south|east|west|heading|vacated|going|around|one|two|three|four|five|nine|and)\b`)

func looksFrench(t string) bool {
	return len(reFrench.FindAllString(t, -1)) > len(reEnglish.FindAllString(t, -1))
}

var frNumWords = map[string]int{"zero": 0, "un": 1, "une": 1, "unite": 1, "deux": 2, "trois": 3, "quatre": 4, "cinq": 5, "six": 6, "sept": 7, "huit": 8, "neuf": 9, "dix": 10, "onze": 11, "douze": 12, "treize": 13,
	"quatorze": 14, "quinze": 15, "seize": 16, "vingt": 20, "vingts": 20, "trente": 30, "quarante": 40, "cinquante": 50, "soixante": 60, "septante": 70, "octante": 80, "huitante": 80, "nonante": 90}

type frRewrite struct {
	re *regexp.Regexp
	to string
}

func frRe(s, to string) frRewrite { return frRewrite{regexp.MustCompile(`\b(?:` + s + `)\b`), to} }

// Order matters: long expressions first.
var frIn = []frRewrite{
	// Said of an exercise, but not to start one: before the filler words go away.
	frRe(`(ceci |ce |c' ?)?(n'est |est )?pas (un |1 |l'|d')?(exercice|simulation)`, "real emergency"),
	frRe(`(ceci |ce |c' ?)?(n'est |est )?pas (une |un |1 |la )?panne (de |du )?(moteur|reacteur) simulee?`, "real emergency mayday"),
	frRe(`(fin (de )?|termine\w* )(l'|le |la |d' ?)?(exercice|simulation)( (de |d')?(la |une )?panne( (de |du )?(moteur|reacteur))?)?|(exercice|simulation)( (de |d')?(la |une )?panne( (de |du )?(moteur|reacteur))?)? (est )?termine\w*`, "exercise complete"),
	// Misheard
	frRe(`(cols?|cole|colle|colte?|call|troll) (a|un|ta|en|au) (main|mains|un|an)`, "colt 1 1"), frRe(`an impie`, "piste"), frRe(`i f r`, "ifr"), frRe(`i l s|irr?eles|il est l'?esse`, "ils"), frRe(`v f r`, "vfr"),
	frRe(`(vent|vend|ventre) (a |en )?(rayar|yar|l'air|arrier\w*|ariere|ailleurs)`, "vent arriere"), frRe(`(autorise\w*|request) (des |de )?collages?`, "$1 decollage"), frRe(`(col|cole|colle|colte?) (un |1 )?nain`, "colt 1 1"),
	// Filler phrases
	frRe(`s'il (vous|te) plait|svp|bonjour|bonsoir|messieurs|monsieur|madame`, " "),
	frRe(`(je|on|nous) (suis|sommes|est|serai|serons|vais|allons|va) (de|a|en train de )?`, " "),
	frRe(`(est ce que )?(je|on|nous) (peux|peut|pouvons|voudrais|voudrait|voudrions|aimerais|aimerait|aimerions|veux|veut|souhaite|souhaiterais|souhaitons|aurais besoin d'?e?)( avoir)?|(puis|peut) (je|on)|j'aimerais|je voudrais`, "request "),
	frRe(`(je |on |nous )?(demande|demandes|demandons|demander|demandant|requiers|sollicite)( (a|de|la|le|les|une?))*( l'| d')?`, "request "),
	frRe(`autorisation|permission|clairance`, "request"),
	// As real pilots say it
	frRe(`est ce qu' *(on est |je suis |nous sommes )?autoris\w* (a |pour )?(l'atterrissage|atterrir)`, "are we cleared to land"),
	frRe(`(passons|passe|passant) ((le |au )?(niveau )?\S+( pieds| mille)?) (pour|vers)`, "passing $2 for"), frRe(`stable (a|au)( niveau)?`, "level"), frRe(`en descente (vers|pour)( le)?`, "descending to"), frRe(`en montee (vers|pour)( le)?`, "climbing to"),
	frRe(`(personnes?|ames) a bord`, "souls on board"), frRe(`(une|1) heure de (carburant|petrole|autonomie)`, "1 hours of fuel"), frRe(`heures? de (carburant|petrole|autonomie)`, "hours of fuel"), frRe(`minutes? de (carburant|petrole|autonomie)`, "minutes of fuel"),
	frRe(`perdu (un |1 |le |notre |mon |les )?(deux )?(moteurs?|reacteurs?)`, "lost an engine"), frRe(`(sur )?((un|1) )?seul (moteur|reacteur)`, "we are single engine"), frRe(`(perd\w*|perte) (de )?(l')?altitude`, "losing altitude"),
	frRe(`(besoin )?(des |les )?(pompiers|camions? (de )?pompiers)`, "need fire trucks"), frRe(`(besoin )?(des |les )?secours( medicaux)?`, "need emergency services"), frRe(`(un |des )?blesses? (a bord)`, "injured on board"),
	frRe(`((n'ai |n'a |n'avons )?(pas|rate|manque) (eu |recu |compris )?(la fin|le debut|la suite|le reste))`, "say again"),
	frRe(`((ne )?(peux|peut|pouvons) pas (faire|accepter|tenir|maintenir) (ca|cela|ce niveau|cette altitude|le niveau|l'altitude))`, "unable"),
	frRe(`passer (a la verticale|au dessus) (du |de )?(terrain|piste|l'aerodrome)`, "transition over the field"), frRe(`(une |la )?longue finale`, "longer final"),
	frRe(`pas de (probleme|souci)`, "no problem"), frRe(`(toujours|encore) (la|a l'ecoute|sur la frequence)`, "are you still there"),
	// Exercises, kinds of departure and approach, route, state of the airfield
	frRe(`(simul\w+ |exercice (de |d')?)+(une |de )?panne (de |du )?(moteur|reacteur) (apres|au) (le )?decollage|panne (de |du )?(moteur|reacteur) simulee? (apres|au) (le )?decollage`, "simulated engine failure after takeoff"),
	frRe(`(simul\w+ |exercice (de |d')?)+(une |de |d')?(panne (de |du )?(moteur|reacteur)|encadrement|p t e|pte|p t u|ptu)|panne (de |du )?(moteur|reacteur) simulee?|atterrissage force simule|exercice (a la )?verticale`, "sfo"),
	frRe(`descente d'urgence`, "emergency descent"), frRe(`(assistance|urgence|aide) medicale|ambulance`, "medical assistance"),
	frRe(`(tours? de piste|circuits?) (a |en )?basse (hauteur|altitude)`, "low level circuit"),
	frRe(`appontages? simules?( sur piste)?|a s s p|assp`, "simulated carrier landings"), frRe(`approches? (successives?|multiples?|enchainees?)|rodeo`, "rodeo"),
	frRe(`approche (tacan|vor|ndb|rnav|rnp)|percee (tacan|vor|ndb|rnav|rnp)`, "$1$2 approach"), frRe(`(approche )?(manoeuvre a vue( libre)?|m v l|mvl|indirecte)`, "circling approach"),
	frRe(`(vfr|cam v|cag v) special`, "special vfr"), frRe(`depart (a vue)`, "visual departure"), frRe(`depart omnidirectionnel`, "omnidirectional departure"), frRe(`depart (par |via |en )?guidage( radar)?|depart radar`, "radar departure"), frRe(`depart (publie|standard|normalise)`, "standard departure"),
	frRe(`(pret|prets|prete) (a |pour )?copier (la |ma )?(clairance|autorisation|request)( de depart)?`, "ready to copy departure clearance"), frRe(`mise en route technique`, "technical startup"),
	frRe(`(pret|prets) (au |pour (le |un )?)?(depart|decollage) en (trail|colonne)|(depart|decollage) en (trail|colonne)`, "ready for trail departure"), frRe(`((pret|prets) (au |pour (le |un )?)?)?(depart|decollage) en (formation|patrouille)( serree)?`, "ready for formation departure"),
	frRe(`secondes?`, "seconds"), frRe(`point fixe|essais? moteurs?`, "engine run up"), frRe(`(depart|decollage) (depuis (une |l')|d')?intersection`, "intersection departure"),
	frRe(`(rallonger|allonger|prolonger) (la |le |ma |mon )?vent arriere|vent arriere (rallongee?|prolongee?)`, "request extended downwind"),
	frRe(`(deviation|evitement|eviter|contourner|contournement)( (de |du |des |la |le |les |l'))?(meteo|orages?|nuages?|cellules?)?`, "deviation"), frRe(`degres (a )?(gauche|droite)`, "degrees $2"), frRe(`degrees gauche`, "degrees left"), frRe(`degrees droite`, "degrees right"),
	frRe(`(route )?directe? (vers |sur |pour )?(`+fieldNames()+`)`, "direct $3"),
	frRe(`vitesse (et (la )?direction )?du vent|direction et (la )?vitesse du vent`, "wind"), frRe(`(grande |haute )vitesse`, "high speed"), frRe(`vitesse`, "speed"), frRe(`(heure|temps) (estimee? )?d'arrivee( estimee?)?|dans combien de temps`, "estimated time of arrival"),
	frRe(`fin (du |de )?(service |guidage |contact )?radar`, "terminate radar"), frRe(`reseau (tres )?basse altitude|r t b a|rtba|(itineraire|vol|navigation) (a |en )?(tres )?basse altitude`, "low level route"),
	frRe(`(donne\w* |confirme\w* |quelle est |request )(moi )?ma position`, "say my position"),
	frRe(`couleur( (du |de la )?(terrain|base))?|condition operationnelle`, "airfield colour"), frRe(`longueur( de)?( la)? piste`, "runway length"), frRe(`altitude (du )?terrain|elevation`, "field elevation"),
	frRe(`etat( de)?( la)? piste`, "runway condition"), frRe(`top horaire|quelle heure( est il)?|l'heure`, "time check"), frRe(`(est ce que )?(l'|le )?ils (est |en )*(service|marche|fonctionne|disponible)`, "ils status"),
	frRe(`combien d'(avions|appareils|aeronefs)|nombre d'(avions|appareils|aeronefs)`, "how many aircraft"),
	frRe(`(travail|travailler|evoluer|evolutions|voltige) ((dans |sur |en )?(la |le |cette )?(zone|secteur)|entre)`, "work in area between"), frRe(`voltige`, "aerobatics"), frRe(`between entre`, "between"),
	// Special procedures
	frRe(`(munition|bombe|missile|roquette|charge|emport)s? (\w+ )?(coincee?s?|bloquee?s?|non larguee?s?|accrochee?s?)`, "hung ordnance"),
	frRe(`desarmement (est )?(termine|fini|effectue)|(munitions?|armement) securisee?s?`, "dearm complete"),
	frRe(`brin,? brin,? brin`, "cable cable cable"), frRe(`(dans|pris) le brin|brin accroche`, "in the cable"), frRe(`brin (degage|libere)|degage du brin`, "clear of the cable"),
	frRe(`(prise de|le) brins?( d'arret)?|brins? d'arret`, "arrested landing"), frRe(`crosse (sortie|baissee)`, "hook down"),
	frRe(`(vol|volee|nuee|beaucoup) d'oiseaux`, "flock of birds"), frRe(`(collision|impact|choc) (aviaire|(avec )?(un |des )?oiseaux?)|percute (un |des )?oiseaux?`, "bird strike"), frRe(`(risque|activite) aviaire`, "bird condition"), frRe(`oiseaux?`, "birds"),
	frRe(`comptes? rendus? (de |des )?pilotes?`, "pilot report"), frRe(`turbulences? (fortes?|severes?)|fortes? turbulences?`, "severe turbulence"), frRe(`turbulences? legeres?|legeres? turbulences?`, "light turbulence"), frRe(`turbulences?( moderees?)?`, "moderate turbulence"),
	frRe(`givrage (fort|severe)`, "severe icing"), frRe(`givrage leger`, "light icing"), frRe(`givrage( modere)?`, "moderate icing"), frRe(`(severe|light) moderate (turbulence|icing)`, "$1 $2"), frRe(`cisaillement( de vent)?`, "wind shear"),
	frRe(`freinage (bon|moyen|mauvais|nul)`, "braking action $1"), frRe(`action bon`, "action good"), frRe(`action moyen`, "action medium"), frRe(`action mauvais`, "action poor"), frRe(`action nul`, "action nil"),
	frRe(`(sans|panne de la) radio`, "no radio"), frRe(`signaux lumineux`, "light signals"),
	// Emergencies
	frRe(`mayday|me'?aidez|m'aider|detresse|declare urgence|declar\w+ (une |l')?urgence|urgence|panne (de |du )?(moteur|reacteur)|moteur (coupe|en panne|en feu)|feu (moteur|reacteur|a bord)|perte (de |du )?(moteur|reacteur)`, "mayday"),
	frRe(`panne (seche|de carburant)|plus de (carburant|petrole|kerosene|fuel)`, "out of fuel"),
	frRe(`(carburant|petrole|kerosene|fuel) (minimum|minimal|mini|bas|faible|limite|critique)|(minimum|court|limite|bas|peu|bingo)( de| en)? (carburant|petrole|kerosene|fuel)`, "minimum fuel"),
	frRe(`panne (de |du |d')?(circuit )?(hydraulique|radio|radar|navigation|electrique|frein|freins)|(hydraulique|radio|radar|navigation|electrique) en panne|(?:perdu|plus) (?:l'|la |le |d'|de )?(?:circuit )?(hydraulique|radio|radar|navigation|freins)`, "$3$4$5 failure"),
	frRe(`probleme (de |du |d'|sur le )?(train|volets|verriere|commandes|freins?|hydraulique|radio|radar|moteur)( d'atterrissage| de vol)?`, "$2 failure"),
	frRe(`collision aviaire|oiseaux? (dans|sur)`, "bird strike"),
	frRe(`(train) (bloque|non sorti|pas sorti|ne sort pas)`, "gear failure"),
	frRe(`hydrauliques? failure`, "hydraulic failure"), frRe(`electrique failure`, "electrical failure"), frRe(`train failure`, "gear failure"), frRe(`volets failure`, "flaps failure"), frRe(`verriere failure`, "canopy failure"), frRe(`commandes failure`, "flight control failure"), frRe(`freins? failure`, "brakes failure"), frRe(`moteur failure`, "mayday"),
	frRe(`(deroutement|me deroute|deroute|degagement|terrain (le )?plus proche|aeroport (le )?plus proche|autre terrain|terrain de degagement)`, "divert"),
	// Readback and answers
	frRe(`(vous pouvez |peux tu |pouvez vous |peux |tu peux )?(repet\w+|redites?|redis)|(pas|rien) (compris|recu|entendu|copie)|j'ai pas (compris|entendu)`, "say again"),
	frRe(`affirm\w*|oui|c'est (bien )?(ca|exact|correct)|exact|correct|positif`, "affirm"),
	frRe(`negatif|non`, "negative"),
	frRe(`recu|compris|bien recu|copie|entendu|d'accord|c'est note|roger`, "roger"),
	frRe(`merci( beaucoup)?`, "thanks"),
	frRe(`(je |on |nous )?(attend\w*|une|minute|patiente|patientez|patientons|stand ?by|un instant|une minute)`, "standby"),
	frRe(`(impossible|incapable|pas possible)`, "unable"),
	frRe(`(annul\w+|abandon\w*|interromp\w+|j'arrete) (le |la |l'|mon |ma |du |de |pas )*(decollage)|decollage (annule|interrompu)|pas (de )?decollage`, "abort takeoff"),
	frRe(`(annul\w+|abandon\w*|interromp\w+) (le |la |l'|mon |ma |du |de |plan )*(ifr)`, "cancel ifr"),
	frRe(`(annul\w+|abandon\w*|interromp\w+|j'arrete) (le |la |l'|mon |ma |du |de )*(approche|atterrissage|guidage)`, "abort approach"),
	frRe(`laisse(z)? tomber|oublie(z)?( ca)?|annule(z)? (la |ma )?(demande|derniere demande|derniere)|ignorez`, "disregard"),
	frRe(`(essai|test|controle|verification) (de la |de )?radio|comment (me |vous me |tu me |m'|vous m'|vous )?(recevez|recois|entendez|entends)( vous| tu)?( moi)?|(vous me |tu me )(recevez|recois)`, "radio check"),
	// Go-around before « gaz »
	frRe(`(je |on )?(remise?|remets|remettons|remet) (de |des |les )?(gaz|gants?|gars|gazes?|gorges?|gores?)|approche interrompue`, "going around"),
	frRe(`(nouveau|autre|rate|manque|perdu|reporter|decaler) (le |mon |un )?(creneau|creneaux)|(creneau|creneaux) (rate|manque|perdu|impossible)`, "request new slot"),
	frRe(`((quel est|donne\w*( moi)?|demande|confirme\w*) )?(mon |le |un )?creneaux?( de (depart|decollage))?|heure d'approche( prevue)?`, "request slot"),
	// Ground
	frRe(`au parking (?:avec |l'information \w+ )?pret`, "pret"),
	frRe(`(mise? en route|mettre en route|mets en route|demarrage|demarrer|demarre|allumer)( (le|les|des|du|de) (moteurs?|reacteurs?))?`, "startup"),
	frRe(`(pret|prets|prete) (a |au |pour )*(la |le |l' ?)?startup`, "request startup"),
	frRe(`(moteurs?|reacteurs?) (en route|tournants?|demarres?)`, "engines running"),
	frRe(`(roulage|rouler|roule|roulons|rejoindre|retour|retourner|rentrer|aller) (vers |au |le |a |pour )*(parking|stationnement|hangar|poste|abri)|(vers|au|pour) (le )?(parking|stationnement)|request (le )?(parking|stationnement)|retour parking`, "taxi to parking"),
	frRe(`(aide|instructions?|guidage) (au|de|pour le) roulage|quel(le)? (taxiway|voie|bretelle)|par ou|ou (dois|doit|faut) \w+ (aller|tourner|passer)|perdu (au sol|sur le terrain)`, "taxi instructions"),
	frRe(`(pret|prets|prete) (au|a|pour( le| rouler)?) ?(roulage|rouler)?( pour le roulage)?$`, "ready to taxi"),
	frRe(`(pret|prets|prete) (au |a |pour (le )?)?(roulage|rouler)`, "ready to taxi"),
	frRe(`(pas|pas encore) (pret|prets|prete)|besoin de \w+ minutes?`, "not ready"),
	frRe(`(pret|prets|prete) (au |a |pour (le |un )?)?(depart|decollage|decoller|partir)`, "ready for departure"),
	frRe(`(pret|prets|prete) (a |pour )?(s'aligner|m'aligner|l'alignement|alignement)`, "ready for line up"),
	frRe(`(roule|roulons|roulage|rouler)`, "taxi"),
	frRe(`(je )?(maintiens|maintenons|maintien|maintenir|attends) (la |ma |notre )?position`, "holding position"),
	frRe(`(je )?(maintiens|maintenons|tiens|reste) avant( la)? piste`, "holding short runway"),
	frRe(`(au |le |a )?point d'(attente|arret)|(au |le )?seuil de piste|au point`, "holding point"),
	frRe(`(je )?(m'|nous )?(align\w+)( et (j'|on )?(attends|attend|attendons|attendez))?|(entrer|penetrer) (sur )?(la )?piste|remont\w+ (de |la )*piste|remonter`, "lineup"),
	frRe(`(je )?travers\w* (la )?piste`, "crossing runway"),
	// Runway and pattern
	frRe(`autorise\w* (au |a |pour (le |un )?)?(decollage|decoller)`, "cleared for takeoff"),
	frRe(`autorise\w* (a l'|a |pour (l'|un )?)?(atterrissage|atterrir|poser|se poser|me poser)`, "cleared to land"),
	frRe(`autorise\w* (au |pour (un |le )?)?(toucher|touch and go|touche)`, "cleared touch and go"),
	frRe(`autorise\w*`, "cleared"),
	frRe(`(?:on a |j'ai |a )?xdecolle|decollage effectue`, "airborne"),
	frRe(`(je )?(decolle|decollons|decollage|decoller|on y va|partir)`, "takeoff"),
	frRe(`(en l'air|(vient|viens|venons) de takeoff|apres takeoff|roues rentrees|a decolle|airborne)`, "airborne"),
	frRe(`(pour |request )?(un |des |une )?(touchers?|touche|touch) ?(and go|et (on |je )?decolle\w*|decolle\w*|et (on |je )?repart\w*|and takeoff|et takeoff)?`, "for touch and go"),
	frRe(`(pour |request )?(un )?passages? (bas|basse (hauteur|altitude)|a basse hauteur)`, "for low approach"),
	frRe(`(atterrissage|atterrissages|atterrir|atterris|me poser|se poser|poser|posons|atterrissage complet|arret complet)`, "landing"),
	frRe(`(faire|fais|fait|rester|reste) (quelques |des |les |dans |le |en |un |du )*(tours? de piste|circuits?)`, "request circuits"), frRe(`(tours? de piste|circuits?|voltes?)`, "circuits"),
	frRe(`(la )?piste (est |semble )(bien )?(libre|vide)|(il n'y a |il y a |y a )?(personne|aucun avion|pas d'avion|aucun trafic) sur (la |cette )?piste`, "runway is clear"),
	frRe(`piste (degagee?|liberee?|libre|evacuee?)|(degage|degageons|quitte|quittons|libere|evacue|sorti|sorti de|hors de|hors) (de )?(la )?(piste)|(j'ai )?degage\w*( la piste| piste)?`, "runway vacated"),
	frRe(`(en |debut (de )?|fin (de )?|milieu (de )?)?(branche )?vent (arriere|arrier|ariere)( main)?`, "downwind"),
	frRe(`(en |debut (de )?)?vent (traversier|de travers)`, "crosswind"),
	frRe(`(en |virage |tourne en |je tourne en |dernier virage |tourne |debut (de )?)(etape de )?base|etape de base`, "turning base"),
	frRe(`courte finale`, "short final"), frRe(`(en |longue |etabli en )?(finale|final)`, "on final"),
	frRe(`(etabli\w*|stable) (sur |dans )?(l')?axe`, "established on final"),
	frRe(`(etabli|etablis|etablie|stable)( sur| en| dans| a)?( l'| le | la )?(axe|localizer|loc|ils|glide|plan)?`, "established"),
	frRe(`(pour (le |un |une )?|arrivee (au |pour le )?|request )?(break|arrivee rapide|au carre)`, "overhead break"),
	frRe(`(a l'|en |point |l')?initiale?`, "initial"),
	frRe(`(approche |arrivee |entree )?directe|longue directe`, "straight in"),
	frRe(`(encadrement|verticale moteur coupe|moteur reduit|moteur coupe simule)`, "sfo"),
	frRe(`(a la )?verticale`, "overhead"),
	// Flight plan
	frRe(`(ferme[rz]?|cloture[rz]?|annule[rz]?|cloturons|fermons) (le |mon |notre )?plan de vol`, "close flight plan"), frRe(`(active[rz]?|ouvre[rz]?|ouvrir|activons) (le |mon |notre )?plan de vol`, "activate flight plan"), frRe(`(depose[rz]?|deposons) (le |mon |notre |un )?plan de vol`, "file flight plan"),
	// Approaches
	frRe(`(approche|vol|depart|arrivee|clairance|request|plan de vol) (ifr|aux instruments|instruments|instrument)|aux instruments`, "request ifr"),
	frRe(`(mon |le |notre )?plan de vol`, "flight plan"),
	frRe(`(approche |request )?(ils)( piste)?`, "ils approach runway"),
	frRe(`(approche )?(radar de precision|gca|approche par|controlee|guidee du sol|talkdown)`, "precision approach"),
	frRe(`(approche )?(guidage|guidee?|guidez|guider)( radar| moi)?|vecteurs?|approche a vue|des caps`, "vectors"),
	frRe(`(changement (de )?|changer (de )?|autre )?(niveau) (de vol )?`, "flight level "),
	frRe(`(monter|montee|monte|montons)( (au|a|vers|le|en))*`, "climb"), frRe(`(descendre|descente|descends|descendons)( (au|a|vers|le|en))*`, "descend"),
	frRe(`(maintiens|maintenons|maintien|maintenir)`, "maintain"),
	frRe(`(circuit d')?attente|attendre( en l'air)?|hippodrome`, "holding"), frRe(`(un )?(360|orbite|trois cent soixante)`, "orbit"),
	// Transponder, flight rules
	frRe(`(transpond\w*|squawk|code|affiche|j'affiche|affichage|transpondeur)( code)?`, "squawk"), frRe(`idents?|identification`, "ident"),
	frRe(`(transfert|passer|bascul\w+|passage) (vers |avec |sur |chez |en |au )*(les |le |la )?(controle )?(militaires?|civile?s?|tactique)`, "request $5 control"), frRe(`militaires?`, "military"), frRe(`civile?s?`, "civil"), frRe(`tactique`, "tactical"),
	frRe(`fin (des |de la |de |d')?(evolutions?|mission|exercice|travail|operations?)|(evolutions?|mission|exercice|travail) (termine\w*|finie?s?)`, "operations complete"),
	// Arrival, departure, transit
	frRe(`(pour |en )?(rejoindre|integrer|integration|integre|rejoins|entrer|entree|penetrer|rentrer|rentre|retour|arrivee|approchons|inbound|rejoignons)( (a|la|le|le terrain|dans|la zone|le circuit|circuits|zone|de|votre|vos|terrain))*`, "inbound "),
	frRe(`(transit\w*|a travers|traverser|traversee|travers\w*)( (de|la|votre|le|zone))*`, "transit zone"),
	frRe(`(je |on |nous )?(quitte|quittons|quitter|sortie de|sors de|sort de|change|changer|changement)( (de|la|le|votre|vos))* (zone|frequence)|(je |on )?(quitte|sors)|au revoir|bonne (journee|soiree|nuit)|a (plus|bientot|la prochaine)|salut|adieu`, "leaving frequency"),
	frRe(`vol pour`, "destination"),
	// Information
	frRe(`(niveau|altitude|couche) de transition`, "transition level"),
	frRe(`(l')?auto[ -]?info(rmation)?( militaire)?`, " self announce"),
	frRe(`(donne|donnez|dites|dis|quelle est|rappelle|rappelez|confirme|confirmez|je veux|il me faut)( moi)? (la |une )?frequence( (de|du|des|la|le|d'))*`, "say frequency for"),
	frRe(`(je |on |nous )?(ne |n')?(le |l'|les )?(vois|voit|voyons|ai|a|avons)( toujours| encore)? (pas|rien|aucun)( (le |de |du |en )*(trafic|visuel|contact|vue))?`, "negative contact"),
	frRe(`(trafic|avion|visuel|terrain|piste|contact)( est| sont)? en vue|en vue|(je )?(le |l'ai |les )?(vois|voit|voyons|ai en visuel)( le trafic)?|visuel( sur)?( le)?( trafic)?|contact visuel`, "in sight"),
	frRe(`(pas (de |en )?|aucun )(visuel|contact|en vue|vue|in sight)( du trafic)?|(je )?(ne )?(le |l'|les )?(vois|voit) pas|negative (visuel|contact|in sight)|(je |on )?(cherche|recherche|cherchons)`, "negative contact"),
	frRe(`(du |des |autres? |d'autres |quel )?(trafics?|avions?)( (autour|dans le coin|dans la zone|en vol))?|information (de )?trafic|qui (est|vole)( \w+)?|quelqu'un( d'autre)?|d'autres (avions|monde)|du monde`, "any traffic"),
	frRe(`(pas de|negatif|sans|je n'ai pas de) (transpondeur|transpondant)`, "negative transponder"), frRe(`(pas de|negatif|sans|je n'ai pas de) mode ([1-4])`, "negative mode $2"),
	frRe(`(le |quel (est le )?)?vent`, "wind"), frRe(`(le |la |quel (est le )?)?(q f e|qfe)`, "qfe altimeter"), frRe(`(le |la |quel (est le )?)?(qnh|pression|calage( altimetrique)?|altimetre)`, "altimeter"),
	frRe(`(meteo|temps|conditions|parametres|information(s)? (terrain|aeroport|du terrain)|piste en service|quelle piste|atis)`, "airfield information"),
	frRe(`(pieds|feet|mille) ou (moins|plus bas|en dessous)`, "$1 or below"), frRe(`plus bas`, "lower"), frRe(`plus haut`, "higher"),
	frRe(`(altitude|niveau) (minimale?|minimum|mini)( de securite)?|relief|point culminant`, "minimum safe altitude"),
	frRe(`(ou (est|se trouve)|cap (vers|pour)|direction (de|du|vers)|position (de|du)|je suis perdu|suis perdu|perdu|quel cap( pour)?|ou suis je)( (le|la|l'|du|au|terrain|aeroport|base))*`, "heading to the field "),
	frRe(`(tacan|vor|ndb|balise|balises|moyens? radio|radionavigation)`, "tacan frequency"),
	frRe(`(le )?(service d'information( de vol)?|information de vol|siv|s i v)`, "flight information service"),
	frRe(`(service|suivi)( d'information)?( radar| de vol| any traffic)|flight following`, "flight following"),
	frRe(`separ\w+ (de )?(la |ma )?formation|formation separee|atterrissages? separes?|landing separes?`, "split the flight"),
	frRe(`(train)( (est|sorti|verrouille|bloque sorti|et))+|train (rentre )?ok|trois vertes?|3 vertes?`, "gear down"),
	frRe(`(je |nous |on )?(rappelle|rappeller\w+|rappelons|rappelle(z)?|rappeler|rappel|reporte|annoncerai)`, "will report"),
	frRe(`(je |on )?(continue|continuons|poursuis|poursuivons)`, "continue"), frRe(`numero`, "number"), frRe(`(je |on )?(suis|suit) (le|la|l')`, "following"),
	frRe(`(je )?(contacte|passe (sur|avec)|contactons|avec)`, "contact"),
	// Words
	frRe(`batoumi`, "batumi"), frRe(`koutais+i`, "kutaisi"), frRe(`kobouleti`, "kobuleti"), frRe(`soukhoumi`, "sukhumi"), frRe(`goudaouta`, "gudauta"), frRe(`sotchi`, "sochi"), frRe(`tbilissi`, "tbilisi"), frRe(`naltchik`, "nalchik"), frRe(`guelendjik`, "gelendzhik"), frRe(`georgie`, "georgia"),
	frRe(`(la )?tour`, "tower"), frRe(`(le )?sol`, "ground"), frRe(`(l')?approche`, "approach"), frRe(`controle`, "control"),
	frRe(`(au |du |le )?point`, "point"), frRe(`mer noire`, "black sea"), frRe(`nord est`, "north east"), frRe(`nord ouest`, "north west"), frRe(`sud est`, "south east"), frRe(`sud ouest`, "south west"),
	frRe(`(au |du |par le |le )?nord`, "north"), frRe(`(au |du |par le |le )?sud`, "south"), frRe(`(a l'|de l'|par l'|l'|en )?ouest`, "west"), frRe(`lac`, "lake"), frRe(`pont`, "bridge"),
	frRe(`(a l'|de l'|par l'|l')est`, "east"), frRe(`(point|nautiques?|milles?|miles) est`, "$1 east"), frRe(`est`, " "),
	frRe(`(les |la |le )?piste`, "runway"), frRe(`nautiques?|milles?|miles nautiques|nautical`, "miles"), frRe(`pieds?`, "feet"), frRe(`noeuds?`, "knots"), frRe(`decimale|virgule`, "decimal"),
	frRe(`virage a|(je )?(vire|virons|tourne|tournons|virer|tourner)( (a|vers|la|au))*`, "turning"), frRe(`cap( au)?`, "heading"), frRe(`(a |main |par la |la )*gauche`, "left"), frRe(`(a |main |par la |la )*droite`, "right"), frRe(`centrale`, "center"),
	frRe(`formation|patrouille`, "flight"), frRe(`(immediat|immediatement)`, "immediate"), frRe(`pour (le |la |l'|un |une )?`, "for "), frRe(`(et|puis)`, " "), frRe(`(j'ai|avec) l'`, "with "),
	frRe(`(de|du|des|la|le|les|l'|d'|au|aux|a|ce|je|j'|on|nous|vous|dans|sur|votre|en|par|qui|que|ne|c'|un|une)`, " "),
}

var ReFrSpace = regexp.MustCompile(`[^a-z0-9.']+`)

// FromFrench turns a French phrase into radio English.
func FromFrench(text string) string {
	t := strings.ToLower(text)
	t = strings.ReplaceAll(t, "décollé", "xdecolle") // participle: already airborne
	t = FrPlainText.Replace(t)
	t = phrase.ReDot.ReplaceAllString(t, " $1")
	t = strings.TrimSpace(ReFrSpace.ReplaceAllString(t, " "))
	if !looksFrench(t) {
		return text
	}
	t = strings.ReplaceAll(t, "' ", "'")
	t = " " + strings.Join(frNumbers(strings.Fields(t)), " ") + " "
	for _, r := range frIn {
		t = r.re.ReplaceAllString(t, r.to)
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(t, " ' ", " ")), " ")
}

// IsFrench recognises the language of a displayed phrase.
func IsFrench(text string) bool {
	return looksFrench(ReFrSpace.ReplaceAllString(FrPlainText.Replace(strings.ToLower(text)), " "))
}
