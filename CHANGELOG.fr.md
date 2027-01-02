# Ogma, journal des modifications

## 0.52.0 — 01/01/2027

- Nouveau : l'ATC compare chaque valeur que tu collationnes : cap, sens du virage, altitude ou niveau, QNH, fréquence, code et point d'attente. Il répète celle qui est fausse jusqu'à ce qu'elle soit juste.
- Nouveau : il te reprend si tu confonds les autorisations, comme « cleared for takeoff » après « line up and wait ».
- Supprimé : le clic droit sur la carte de la fenêtre, qui demandait une heure sur objectif. La molette zoome toujours, et un raid se demande à la radio.

## 0.51.0 — 01/01/2027

- Nouveau : Ogma comprend mieux la façon de parler des vrais pilotes, d'après 2 800 messages radio réels, des États-Unis, d'Europe et d'Australie : « looking for lower », « are we cleared to land », « how far is Kobuleti », « we need the fire trucks ».
- Corrigé : « going down to 11000 » déclenchait une détresse, et « hold short of runway 31 », simple collationnement, donnait l'alignement.
- Corrigé : perdre un moteur ou demander un autre terrain était mal compris sans les mots exacts.
- Corrigé : un nombre dit chiffre par chiffre juste avant ton indicatif perdait son dernier chiffre. « Runway three one, Nomad 1-1 » devenait piste 3, et l'ATC te corrigeait à tort.
- Corrigé : beaucoup de collationnements étaient pris pour une nouvelle demande. L'ATC se tait maintenant quand tu répètes bien, même en retard, dans le désordre ou avec « goodbye ». Un code transpondeur mal répété est corrigé.
- Corrigé : en quittant le SIV ou le contrôle, tu gardes ton code VFR. L'ATC n'en donne plus un autre à chaque au revoir.
- Corrigé : à l'atterrissage, l'ATC donne la voie de dégagement et la fréquence du sol, même si un touch and go était prévu. « Speed under control » les demande aussi.
- Nouveau : « say again squawk » redonne ton code, « request pattern altitude » l'altitude du circuit, « request direct downwind » l'intégration directe en vent arrière.
- Corrigé : « request 5 miles initial » faisait approuver le break tout de suite, et « full stop » après une autorisation de touch and go restait sans effet.

## 0.50.1 — 01/01/2027

- Corrigé : « Créer la mission » ne faisait rien après « Mettre la météo réelle du moment » par ciel clair. Un réglage caché hors limites ne bloque plus le bouton, et un réglage visible est signalé à côté.
- Corrigé : avec « Trafic continu », DCS affichait une erreur de script au lancement de la mission et aucun avion n'apparaissait. Il faut recréer les missions faites avant cette version.
- Corrigé : sur l'auto-info militaire, Ogma répondait « aucun porte-avions visible ». Il avait donné cette fréquence au porte-avions, parce qu'elle était dans les presets de la mission.
- Nouveau : « Zones de toute la carte », sous les fréquences de l'aérodrome et sur le téléphone : contrôles civils et militaires, SIV et auto-info de chaque pays, avec leurs fréquences.

## 0.50.0 — 01/01/2027

- Nouveau : trente demandes de plus à l'ATC, tirées de la documentation d'IVAO France : approches TACAN, VOR, NDB ou RNAV, manœuvre à vue, route directe, cap, évitement de la météo, VFR spécial, départs en patrouille, alpha scramble, travail dans une zone. La liste est dans le guide.
- Nouveau : la couleur du terrain, du bleu au rouge, selon la visibilité et le plafond. « Say airfield colour ».
- Corrigé : un exercice de panne moteur était pris pour une vraie urgence, et une panne de transpondeur recevait un nouveau code.

## 0.49.1 — 01/01/2027

- Amélioré : le témoin du serveur a une couleur, un dessin et un verdict différents pour chaque cas. Trois cases montrent qui l'ATC voit : toi, tes amis, les autres avions.

## 0.49.0 — 01/01/2027

- Nouveau : une fréquence d'auto-info militaire par pays, sur toutes les cartes. Entre pilotes, sans contrôleur : Ogma n'y répond pas. La liste est dans « Fréquences et radios ».
- Amélioré : le témoin du serveur dit en clair ce que l'ATC voit : tous les avions, toi seul, toi et tes amis, ou personne. Tu sais ainsi s'il peut te séparer des autres. Il est aussi dans la fenêtre en jeu et sur le téléphone.
- Corrigé : après un changement d'aérodrome, le JTAC guidait vers un endroit sans cible. La dernière position donnée par l'AWACS et les scores au champ de tir sont corrigés aussi.

## 0.48.0 — 01/01/2027

- Corrigé : depuis la 0.41.0, l'ATC ne voyait plus les autres avions, véhicules et armes reçus par la liaison DCS. Il les voit de nouveau.
- Nouveau : le contrôleur annonce le changement de zone environ deux minutes avant que tu quittes la sienne, avec la station suivante et sa fréquence. Pays, zones dessinées, et leurs limites d'altitude.
- Corrigé : ce changement était annoncé après la frontière, et parfois sur la fréquence du contrôleur suivant, donc jamais entendu.
- Nouveau : le service d'information de vol (SIV), pour voler à vue sans contrôle. Il annonce un autre avion seulement en cas de conflit, ou donne les positions quand tu les demandes. « Request flight information service ».
- Nouveau : un éditeur pour dessiner tes zones sur une carte, avec nom, fréquences, plancher, plafond et type de contrôle : civil, militaire, information de vol ou zone interdite. Dans « Terrain, piste et zones ».
- Tes zones peuvent être données à un ami avec « Partager les réglages ».
- Corrigé : plusieurs blocages et plantages, surtout avec SRS et entre amis. Ogma enregistre le vol avant de se fermer.
- Amélioré : avions, hélicoptères et aérodromes vérifiés avec les fichiers de DCS. Unités de pression, ILS, balises, pistes manquantes et traversées de piste corrigés.
- Ogma est maintenant un logiciel libre, sous licence GPL-3.0 ou ultérieure.

## 0.47.1 — 28/12/2026

- Changé : la fenêtre d'Ogma en jeu reste fermée au lancement de DCS, même si elle était ouverte la dernière fois. Ton raccourci l'ouvre, Ctrl + Maj + O par défaut.

## 0.47.0 — 28/12/2026

- Nouveau : le multi-équipage. En Partagé et entre amis, les joueurs du même avion forment un seul vol, avec un indicatif, un plan de vol et un créneau. C-130J, F-14, F-15E, Apache, Chinook et les autres.
- Nouveau : chacun peut parler. L'un demande, l'autre collationne, et l'ATC suit la même conversation. Si l'un change d'avion, l'autre la garde.
- Corrigé : en siège arrière, ton propre avion pouvait être annoncé comme un autre quand Tacview le nommait d'après ton équipier.

## 0.46.0 — 28/12/2026

- Nouveau : une campagne, dans « École et exercices ». Des missions s'enchaînent, et le résultat de chacune change la suivante : force de l'ennemi, terrain de départ, avions restants et ligne de front.
- Nouveau : quatre genres de missions, défense du terrain, patrouille, attaque d'une colonne et changement de terrain. Seul ou jusqu'à huit, sur trois niveaux.
- Nouveau : l'AWACS donne la mission de la campagne et annonce l'objectif atteint. Après l'atterrissage, l'ATC te résume le vol. Ogma propose le résultat d'après ce qu'il a vu, et tu le valides.

## 0.45.0 — 28/12/2026

- Nouveau : des imprévus en vol, décochés par défaut. Un autre avion se déclare en détresse, la piste est occupée quelques minutes, ou le terrain ferme et il faut se dérouter. Tu règles leur fréquence dans « Réalisme du contrôle ».
- Les imprévus sont inventés et n'existent qu'à la radio. Jamais en courte finale ni au décollage, et ils s'effacent dès que tu annonces une urgence ou un carburant minimum.
- Nouveau : une page d'escadrille, dans « Partage et mise à jour ». Qualifications, notes et derniers essais de chacun, sur une page. Une fiche se copie et se colle, sans compte ni serveur. Entre amis, elles peuvent s'échanger toutes seules, si chacun coche la case.
- Corrigé : piste fermée, répondre « holding » ou « I'll wait » donnait « say your position ». L'ATC te dit maintenant d'attendre et te rappelle.

## 0.44.0 — 28/12/2026

- Nouveau : les avions IA parlent à l'ATC selon ce qu'ils font vraiment, chacun sur la bonne fréquence : roulage au sol, départ et finale à la tour, arrivée et sortie de zone à l'approche. Règle ta radio sur une position pour les entendre.
- Nouveau : ces échanges existent aussi en Partagé et entre amis. Tous les joueurs réglés sur la fréquence les entendent, et l'ATC s'interrompt dès que l'un d'eux appelle.
- Nouveau : « Mettre la météo réelle du moment » dans le créateur de missions. Vent, nuages, pression et température au terrain de départ, gratuitement et sans compte. Sans Internet, tes réglages restent tels quels.
- Amélioré : si l'ATC parle français, les autres avions parlent français aussi.

## 0.43.0 — 28/12/2026

- Nouveau : un assistant de premier lancement. Langue, voix, micro, touche, liaison DCS, puis un essai radio sans lancer DCS.
- Nouveau : « Pourquoi l'ATC ne répond pas », dans le menu. Ogma suit ta dernière émission, du micro à la réponse, et donne la cause la plus probable avec la solution.
- Nouveau : le créateur de missions prépare une mission à héberger sur un serveur privé, seul ou jusqu'à huit, avec un avion différent par joueur et la marche à suivre.
- Nouveau : « Trafic continu » dans le créateur de missions. Des avions partent et arrivent sans fin, pour voler aussi longtemps que tu veux.

## 0.42.0 — 28/12/2026

- Nouveau : Ogma apprend de tes phrases. Quand il ne comprend pas, redis la phrase autrement ou réponds « affirm » à sa question : il retient les mots entendus. À voir, corriger ou couper dans le nouveau menu « Apprentissage ».
- Nouveau : une liste commune de phrases, relue chaque jour sur GitHub. Tu peux y proposer les tiennes : Ogma prépare la page GitHub, tu relis le texte et tu le publies toi-même. Rien n'est envoyé seul.
- Amélioré : une trentaine de tournures de plus sont comprises, comme « off the deck », « going visual » ou « returning to base ».

## 0.41.1 — 28/12/2026

- Nouveau : « Fréquences d'un aérodrome » propose aussi l'aérodrome de départ et l'aérodrome le plus proche. Le choix suit ton vol.
- Corrigé : la fenêtre d'Ogma dans DCS montre maintenant l'aérodrome choisi dans Ogma.
- Modifié : au point d'arrêt, l'ATC demande « ready for line-up ». « Ready for departure » se dit une fois aligné, et l'autorisation de décoller suit. Les deux restent compris au point d'arrêt.

## 0.41.0 — 28/12/2026

- Nouveau : une fenêtre d'Ogma dans DCS. Ctrl + Maj + O l'ouvre en vol : station, dernier message, phrase à dire, fréquences, et des boutons pour parler à l'ATC ou signaler un défaut. Rien n'est modifié dans le dossier de DCS.
- Nouveau : « Démarrer Ogma avec DCS », à cocher dans le menu « Affichage dans DCS ».
- Ferme DCS et relance-le une fois pour charger la fenêtre.

## 0.40.0 — 28/12/2026

- Nouveau : un carnet dans le débriefing, avec quatre qualifications : VFR, IFR, porte-avions, ravitaillement. Il se remplit tout seul d'après tes vols dans DCS.
- Nouveau : le roulage détaillé sur 73 terrains de plus : Nevada, Sinaï, Irak, Afghanistan, Atlantique Sud et Syrie. Ce sont les voies du monde réel, d'après OpenStreetMap : un nom peut différer des panneaux de DCS.
- Nouveau : des créneaux de départ et d'arrivée, en Partagé et entre amis, dès que deux joueurs utilisent le même terrain. Dis « say my slot » ou « request new slot ». À couper dans « Réalisme du contrôle ».
- Corrigé : certains atterrissages n'étaient pas notés dans le débriefing, quand l'avion touchait près du seuil.

## 0.39.0 — 28/12/2026

- Nouveau : « Créer une mission » dans le menu « École et exercices ». Tu choisis la carte, les aérodromes, l'avion, la météo, le trafic, les adversaires, l'AWACS, le ravitailleur, le porte-avions, un champ de tir ou une zone interdite. Ogma écrit la mission pour DCS.
- Sept exercices remplissent les réglages d'un clic : VFR, IFR, porte-avions, ravitaillement, interception, champ de tir, vol de nuit.
- Le briefing donne les fréquences, et les canaux radio de l'avion sont déjà remplis avec celles d'Ogma.
- La carte de l'Irak manque : ses numéros de parking ne sont pas publiés.

## 0.38.0 — 28/12/2026

- Nouveau : dis « Ogma, note that » en vol pour signaler un défaut. Ogma garde les derniers messages, ta position et ta remarque. Aussi par écrit, dans le menu « Signaler un défaut », et depuis le téléphone.
- Nouveau : un rapport en un seul fichier, à envoyer si tu veux. Noms, pseudos, adresses, codes et voix n'y sont pas.
- Nouveau : tes vols dans DCS sont enregistrés sur ton PC, puis rejoués par chaque nouvelle version. Débriefing montre ce qui est mieux ou moins bien compris.
- Corrigé : après un décollage l'un derrière l'autre, l'ATC pouvait alerter le leader sur ses propres ailiers.
- Corrigé : « three ships » n'était pas compris juste après un indicatif mal entendu.

## 0.37.0 — 28/12/2026

- Nouveau : la fenêtre et le guide existent aussi en anglais, en allemand, en espagnol et en chinois. La liste est en haut de la fenêtre. Au premier lancement, Ogma prend la langue de Windows.
- La présentation sur GitHub existe dans les mêmes langues.
- L'ATC ne change pas : anglais, ou français en option. Les phrases radio du guide restent en anglais.
- Traductions faites par une IA, sans relecture par des personnes dont c'est la langue.

## 0.36.0 — 28/12/2026

- Nouveau : « Fréquences d'un aérodrome », en haut de l'accueil. Choisis n'importe quel terrain pour voir ses fréquences, ses pistes et ses balises. L'ATC continue de suivre ton avion.
- Nouveau : « Planches kneeboard » écrit une planche par aérodrome choisi, 40 au plus. Ta liste est gardée.
- Nouveau : un bouton supprime les planches écrites par Ogma. Les autres fichiers du kneeboard ne sont pas touchés.
- Écrire de nouvelles planches remplace les anciennes.

## 0.35.0 — 28/12/2026

- Nouveau : l'ATC suit les plans de roulage de DCS sur 211 terrains de Syrie, d'Allemagne, du Kola et du Golfe Persique : point d'arrêt et voies par leur nom, traversées de piste autorisées une par une.
- Nouveau : 71 terrains de plus, dont Nevatim, Hatzerim, Palmachim, Aleppo, Konya, Diyarbakir, Tempelhof, Cologne, Bodo, Tromso et Sharjah. Ogma en connaît 473.
- Nouveau : 56 ILS et des pistes parallèles manquantes. Pistes et altitudes recalées sur DCS ; des pistes qui n'existent pas ont été retirées.
- L'ATC comprend « how far is the field », « what is my altitude », « what number am I », « is the runway clear », « request opposite runway » et une vingtaine d'autres tournures.
- « Good morning » ou « checking in » n'est plus pris pour une demande de décollage, et « I'm on fire » ou « I have an emergency » est traité comme une urgence.
- Corrigé : « prêt » avant d'avoir traversé une piste donnait l'alignement.
- Corrigé : couper l'axe d'une piste parallèle pour rejoindre la sienne déclenchait une alerte.
- Corrigé : « takeoff cancelled » et le guidage au sol pouvaient oublier le numéro de piste.
- Corrigé : au sol, un terrain lointain sur la même fréquence pouvait répondre.
- Essayé : 2469 vols simulés, tous les terrains et tous les sens de piste. Rien n'a encore été essayé dans DCS.

## 0.34.5 — 27/12/2026

- Retiré : le tracé de zones sur la carte. Les zones déjà tracées, ou reçues d'un ami, n'ont plus aucun effet.
- Nouveau : Ogma lit les zones interdites et les champs de tir dans la mission DCS, avec leur vrai contour. Il les reconnaît à leur nom : « No fly », « NFZ », « Restricted », « Range »…
- L'option « Tenir compte des zones de la mission » est dans « Terrain, piste et zones », avec la liste des zones reconnues.
- Le clic droit sur la carte ne sert plus qu'à choisir un objectif de raid.

À savoir
- Relance DCS une fois pour qu'Ogma lise les zones.

## 0.34.4 — 27/12/2026

- Corrigé : « version publiée sans programme vérifiable ». La mise à jour en un clic ne dépend plus d'un fichier ajouté à la main sur GitHub. Le programme est toujours vérifié avant l'installation.
- Une nouvelle version s'affiche en haut à droite dès l'ouverture, avec un bouton pour l'installer.
- Si la recherche ou l'installation échoue, Ogma dit pourquoi et donne le lien direct.

À savoir
- Avec une version plus ancienne, remplace Ogma.exe à la main une dernière fois.

## 0.34.3 — 27/12/2026

- Entre amis et en Partagé, l'Ogma le plus récent prend le contrôle. Avant, un ami resté sur une vieille version pouvait garder la main avec ses défauts. Ogma indique aussi qui doit se mettre à jour.
- Corrigé : Entre amis, chaque message de l'ATC était dit deux fois.
- Corrigé : « traffic on the runway » à cause de tes compagnons arrêtés à côté de toi. « Three ships » est compris comme une patrouille de trois.
- Nouveau : si l'ATC voit un avion arrêté sur une piste vide, réponds « runway is clear ». Il te croit et te donne la piste.
- Un avion que DCS laisse figé en plein vol ne compte plus dans le trafic.
- Corrigé : le copilote réglé sur « Il se tait » annonçait quand même le calage à la transition.

## 0.34.2 — 27/12/2026

- Corrigé : « aucune station sur 118.800 » à Ramat David. Ce terrain est sur les cartes Syrie et Sinaï, avec des fréquences différentes, et Ogma pouvait prendre la mauvaise. Entre amis, l'Ogma qui contrôle pouvait aussi y placer un ami. 23 terrains sont dans ce cas : Syrie, Sinaï, Irak, Normandie et La Manche.
- Ogma lit maintenant la carte dans la mission. S'il ne peut pas, la fréquence que tu appelles lui indique la bonne carte.
- Tous les amis d'un groupe sont placés sur la même carte.
- « Aucune station » dit maintenant sur quel terrain et quelle carte Ogma est réglé, avec les fréquences du sol et de la tour. La carte est aussi écrite sous la fenêtre du trafic.

À savoir
- Relance DCS une fois pour qu'Ogma lise la carte. Sans cela, la fréquence suffit.
- Entre amis, c'est surtout l'Ogma qui contrôle qui doit être à jour. Mettez-le à jour chacun.

## 0.34.1 — 27/12/2026

- Corrigé : les voix ne se téléchargeaient plus chez un nouvel utilisateur (« fichier téléchargé non conforme »). L'éditeur des modèles « Précise » et français a remplacé ses fichiers le 25/12. Leur contenu a été comparé à l'ancien : il est identique, seul le rangement change.
- Si un fichier est encore remplacé, Ogma retrouve la bonne version sans être réinstallé, une fois la liste corrigée sur GitHub. En attendant, il prend le modèle « Légère » au lieu de rester sans voix.
- Le message d'erreur dit maintenant si le fichier a été remplacé, abîmé en route, ou bloqué par le réseau ou un antivirus.

À savoir
- Si tes voix sont déjà installées, rien n'est à retélécharger.

## 0.34.0 — 27/12/2026

- Témoin du serveur (nouveau) : sous le voyant DCS, une ligne montre si le serveur autorise l'export de ta position et celui des autres avions, avec ce que cela change pour Ogma.
- Le voyant distingue « position bloquée » et « pas encore dans un avion ».
- Après une mise à jour, Ogma s'ouvre sur une page qui montre la nouvelle version et ses nouveautés. Elle se relit dans « Partage et mise à jour ».
- Le numéro de version est affiché dans le titre de la fenêtre et à côté du nom Ogma.

À savoir
- Relance DCS une fois pour qu'Ogma sache si tu es en solo, sur ton serveur ou sur celui d'un autre. Sans cela, le témoin marche déjà mais dit « Cette partie ».
- Essayé avec un faux DCS, pas encore sur un vrai serveur.

## 0.33.0 — 27/12/2026

Corrigé, d'après ton vol en F-16C à Senaki
- Une consigne bien répétée ne reçoit plus de réponse. « Contact Tower » n'est plus redit. Un code transpondeur faux est corrigé une fois.
- « Report operations complete » répété n'est plus pris pour « opération terminée ». Même correction pour toutes les consignes « report… ».
- QNH, piste en service, vent, météo, niveau de transition : compris par le sol, la tour, l'approche, les contrôles en route, l'AWACS, Warrior et le champ de tir. « Runway news » ou « Queen H », écrits par la reconnaissance, sont compris.
- « Give me Georgia Military frequency » reçoit la fréquence, comme pour les autres stations et terrains.
- « Contact Kutaisi Tower on 134.0 » répété ne fait plus changer Ogma de terrain.
- « Confirm overhead break ? » reste en suspens si ta réponse est mal entendue.
- « Can I… » n'est plus pris pour la CAM India, « VFR entrance » est compris comme une arrivée.
- 28 terrains avaient le contrôle d'un autre pays (Bandar Abbas, Ramat David, Bardufoss, Mount Pleasant...).

Décollage
- La tour dit d'abord « line up and wait », puis autorise une fois l'avion aligné. « Request immediate departure » donne l'autorisation directe.
- Le code transpondeur est donné au roulage.

Pression et transition (nouveau)
- La pression est dite dans l'unité de l'avion, puis dans l'autre. Réglage pour n'en garder qu'une.
- Altitude et niveau de transition, publiés ou calculés selon le terrain, le relief et la pression. Annoncés par l'ATIS, à l'arrivée et en descente.
- Altitudes en pieds en dessous, niveaux de vol au-dessus, aucun palier entre les deux. L'équipage rappelle le calage au passage, désactivable.

À savoir
- Pas besoin de relancer DCS.
- Pour chercher ce genre de défaut, un pilote automatique a répété chaque message de l'ATC dans tous les essais, y compris un départ et une arrivée sur 346 terrains. La version n'a pas encore volé dans DCS.

## 0.32.0 — 27/12/2026

Mode « Entre amis » (nouveau)
- Pour voler ensemble sur le serveur d'un autre. Seuls ceux qui ont Ogma et le même code parlent à l'ATC et l'entendent. Un seul contrôle pour le groupe, avec relais.
- Aucune voix d'Ogma ne passe par SRS. Les positions et les messages passent par le serveur SRS, chiffrés. Les autres y voient une ligne « Ogma, sans voix » par ami.
- Un autre serveur SRS peut servir de relais.

Avions IA
- L'ATC les commande aussi en mode Partagé, si la partie tourne sur le PC d'un joueur qui a Ogma et l'option cochée. Son Ogma prend alors le contrôle, sauf si une personne joue le contrôleur.
- Jamais sur le serveur d'un autre, ni entre amis.

À savoir
- Tous les Ogma d'un même groupe doivent avoir cette version.
- Essayé avec trois Ogma sur un vrai serveur SRS, pas dans DCS.

## 0.31.0 — 27/12/2026

- Fenêtre : les options de droite sont rangées en dix sous-menus, chacun avec son état. L'en-tête est allégé.
- Partagé (SRS) : Ogma rejoint tout seul le serveur où ton SRS est connecté. Si SRS n'est pas connecté, il attend.
- Si SRS change de serveur, Ogma te le dit et ne le suit que si tu cliques de nouveau sur Partagé.
- L'AWACS prend son indicatif dans la mission (Overlord, Magic, Wizard...). Tu peux aussi l'écrire toi-même. Il suit partout : voix, phrases soufflées, guide.
- La source « Simulateur » s'appelle maintenant « Phraseology training », dans la fenêtre, le guide et le débriefing.

À savoir
- DCS est à relancer une fois après l'installation.
- Rien de cela n'a été essayé dans DCS ni avec le vrai client SRS.

## 0.30.0 — 27/12/2026

Presets chez les contrôleurs militaires (nouveau)
- Un contrôleur militaire dit « push channel 5 » au lieu de la fréquence, d'après les presets de ton avion lus dans la mission. Les civils donnent toujours la fréquence.
- « Wrong preset, say frequency » : il donne la fréquence et ne redonne plus ce canal.
- Les stations militaires d'Ogma écoutent un canal libre de ton avion, en plus de leur fréquence.
- Les presets et les stations qui les écoutent s'affichent sous les radios.
- Réglage « Contrôleurs militaires », coché au départ.

À savoir
- DCS est à relancer une fois après l'installation.
- Un preset changé dans le cockpit n'est pas vu par Ogma.
- MiG-21bis : fréquences seulement.
- Lecture essayée sur de vraies missions, mais rien dans DCS.

## 0.29.0 — 26/12/2026

Plan de vol (nouveau)
- Page « Plan de vol » : formulaire complet, distance et durée calculées, dépôt auprès du contrôle.
- Formulaire à envoyer aux copains : il s'ouvre dans un navigateur, sans Ogma. Ils renvoient un fichier ou un code à coller.
- En mode Partagé, les plans déposés passent tout seuls d'un Ogma à l'autre par le serveur SRS.
- L'ATC accuse réception, reprend destination, altitude et nombre d'avions, active le plan au décollage et le clôture à l'arrivée. À la radio : « confirm flight plan », « close flight plan ».
- Les plans sont visibles sur l'écran de contrôleur.

À savoir
- L'ancien réglage « destination et niveau » est repris dans cette page.
- L'envoi direct demande la 0.29.0 des deux côtés.
- Rien de cela n'a été essayé dans DCS.

## 0.28.0 — 26/12/2026

Écran de contrôleur (nouveau)
- Une personne prend une ou plusieurs positions, Ogma garde les autres.
- Radar, fiches des avions, réponses proposées à dire soi-même sur SRS ou par la voix d'Ogma, ordres tout prêts et message libre.
- Délai au choix, après lequel Ogma répond à ta place. Utilisable depuis une tablette du même réseau.

Partage des réglages (nouveau)
- Un seul fichier pour l'escadrille : terrain, réalisme, zones, codes, raid, checklists, procédures, adresse SRS.
- Aperçu avant d'appliquer, copie des anciens réglages. Rien de personnel dans le fichier.

Corrigé
- Un nom de terrain mal entendu qui ressemblait à un autre terrain bloquait la réponse. La fréquence affichée tranche.

À savoir
- Pour contrôler à plusieurs, tout le monde doit avoir la 0.28.0.
- Rien de cela n'a été essayé dans DCS.

## 0.27.0 — 26/12/2026

Débriefing complet (nouveau)
- Points forts et points à travailler de ta radio, avec des exemples du vol, et huit compétences comparées à tes vols précédents.
- Temps de réaction à chaque consigne, médiane par phase de vol, consignes restées sans réponse, hésitations.
- Charge estimée par phase, du sol à la finale. C'est une estimation : le calcul est écrit dans la page.
- Courbes de progrès d'un vol à l'autre.

Après le vol
- Instructeur : un bilan parlé une fois arrêté au parking. Il se coupe dans les réglages.
- Rejeu sur la carte : trajectoire, altitude, avions proches et radio au même moment.

À savoir
- Le temps de réaction se mesure à la voix, pas au clavier. Les anciens vols n'en ont pas.
- Rien de cela n'a été essayé dans DCS.

## 0.26.0 — 26/12/2026

AWACS
- Interception guidée : « commit », caps de coupe, manœuvres de la cible, « judy », « skip it », groupe suivant.
- Menaces sol-air : alerte avant la portée d'un site, cap pour l'éviter, route sûre vers un terrain ou l'objectif. Sites et route sur la carte.
- Raid à plusieurs : heure sur objectif, rôles, tranches d'altitude, ordre de départ et correction de l'avance ou du retard. Commun à tous en mode Partagé.

À savoir
- L'export voit maintenant les défenses sol-air jusqu'à 150 milles au lieu de 60. La mission est à relancer une fois.
- Rien de cela n'a été essayé dans DCS.

## 0.25.0 — 26/12/2026

Authentification militaire (nouveau, coupé par défaut)
- Page « Codes militaires » : table, mot RAMROD ou mot de passe, à remplir ou à tirer au hasard, et planche kneeboard.
- L'AWACS, le JTAC et le contrôle militaire te lancent un défi. Tu peux les défier aussi.

Piste fermée (nouveau)
- Une bombe, une épave ou un véhicule ferme la piste. Un bouton la ferme pour s'entraîner.
- L'ATC propose l'attente, un déroutement ou une autre piste, puis te rappelle à la réouverture. L'ATIS le dit.

Réalisme (chaque réglage se coupe)
- Portée radio : la distance et le relief affaiblissent ou coupent la liaison.
- Erreurs du contrôleur : rares, jamais dans l'urgence, vite corrigées.
- Relève : la voix change en cours de vol, sans rien te faire répéter.

À savoir
- Rien de cela n'a été essayé dans DCS.

## 0.24.0 — 26/12/2026

Avions IA (nouveau, coupé par défaut)
- L'ATC met en attente les avions IA qui te gênent, puis les relâche. En solo ou sur ta partie.
- Escorte de deux avions, commandée à la voix : couvrir, attaquer, ne pas tirer, attendre, rentrer.
- DCS peut demander une autorisation : les lignes à copier sont dans le guide. Ogma ne les ajoute pas lui-même.

Entraîneur missile (nouveau, coupé par défaut)
- Annonce chaque missile qui vient vers toi, puis dit si tu aurais été touché ou à quelle distance il est passé.
- Avec les avions IA cochés, le missile est détruit juste avant l'impact.

Ta voix
- « Tester ma voix » peut maintenant régler la reconnaissance sur tes phrases lues. Le réglage n'est gardé que s'il fait mieux.

À savoir
- Les ordres aux avions IA et l'entraîneur sont essayés dans une fausse mission, jamais dans DCS.
- Le script de DCS change : relance DCS une fois après l'installation.

## 0.23.0 — 26/12/2026

Terrains
- 402 terrains : Bagram, Kaboul et 54 terrains de 1944 à plusieurs pistes ajoutés. Position approchée, à quelques centaines de mètres près.
- 841 points de report hors du Caucase, d'après les villes réelles. 86 terrains isolés n'en ont pas.
- Relief de La Manche étendu à la côte française.

Procédures locales (nouveau)
- Nellis : départs FLEX, FYTTR, DREAM et CRAIG, retours STRYK et ACTON, piste 21 préférée, break à 3500 pieds.
- Fichier procedures.txt pour ajouter les tiennes, terrain par terrain.

Français
- AWACS, JTAC, porte-avions et champ de tir parlent et comprennent le français. Les mots de code OTAN restent en anglais.

Corrections
- « Accept tasking » redonnait la mission au lieu de l'accepter.
- « Cancel recovery » au porte-avions relançait l'appontage au lieu de l'annuler.

À savoir
- Rien de cette version n'a encore volé dans DCS.

## 0.22.0 — 26/12/2026

Relier plusieurs Ogma (nouveau)
- En mode Partagé, les Ogma d'un même serveur SRS se trouvent seuls. Un seul contrôle, les positions sont mises en commun, un autre prend le relais s'il se coupe.
- Essayé avec trois Ogma sur un vrai serveur SRS, pas encore avec de vrais joueurs. Tous doivent avoir au moins la 0.22.0.

À bord (nouveau)
- Copilote : il parle à l'ATC à ta place, collationne, ou les deux.
- Chef de piste : démarrage, cales, armement, guidage jusqu'à ta place. À la voix seulement.
- Checklists lues à voix haute selon l'avion, modifiables.

Champ de tir (nouveau)
- Distance et position de chaque impact, meilleur et moyenne d'une salve, classement gardé dans le débriefing.

Procédures (nouveau)
- Munition coincée, brins d'arrêt à terre, départ et arrivée sans radio avec signaux lumineux, oiseaux et comptes rendus de pilotes répétés dans l'ATIS.

Missions à la radio (nouveau)
- Sauvetage, convoyage, passager, reconnaissance, à demander à l'AWACS. Désactivables dans la fenêtre.

Fenêtre
- Bouton « Sous-titres DCS » en haut.
- Ogma sur un téléphone ou une tablette du même réseau, avec un code d'accès. Coupé par défaut.

Correction
- Un nouveau code transpondeur ne reprend plus un code donné récemment au même pilote.

À savoir
- Le script de DCS change : il se met à jour seul.
- Rien de cette version n'a encore volé dans DCS. Le score au champ de tir est le plus incertain.

## 0.21.0 — 25/12/2026

Transpondeur
- Nouveau code à chaque changement d'organisme : terrain, contrôle civil, contrôle militaire, pays voisin. Sol, tour et approche d'un même terrain partagent le même.
- Modes selon l'avion. Les militaires demandent les modes 1, 2 et 4 aux avions qui les ont. Aucun code demandé aux avions sans transpondeur occidental.
- « Negative mode 4 », « only mode 3 », « transponder inoperative » sont compris.
- La liste des modes n'est pas vérifiée dans DCS pour tous les avions.

Phraséologie
- Après l'atterrissage : « when vacated contact Ground ». Avant, la tour te transférait encore sur la piste.
- Nevada : phraséologie américaine (« wind 270 at 10 », « radar contact », « climb and maintain », « point »).
- « Request QFE » donne la pression au niveau du terrain. L'unité est dite sous 1000 hectopascals.
- « Landing » et « departing » ne sont plus confondus pour l'avion qui roule vite sur la piste.
- Nouvelles demandes : altitude d'un point, arrêt des moteurs.

Défauts trouvés par les essais poussés, corrigés
- Plantage de l'ATIS sur les terrains de l'hémisphère sud (Malouines).
- « Go around » répété chaque seconde quand la piste restait occupée.
- Mode Partagé : deux joueurs proches en finale pouvaient être autorisés à atterrir ensemble, ou pris pour une patrouille.
- Décollage autorisé devant un avion en train de se poser, au-dessus de la piste.
- Réponses en français : mots anglais restants traduits.
- Essais au simulateur : 346 terrains au départ et à l'arrivée, environ 5 000 atterrissages à plusieurs joueurs, 20 000 messages abîmés. Rien de cela n'a encore volé dans DCS.

## 0.20.0 — 25/12/2026

Météo (nouveau)
- Piste en service face au vent dès 3 nœuds. Avant, Ogma gardait la piste habituelle jusqu'à 10 nœuds de vent arrière.
- Batoumi, Gelendzhik, Naltchik, Novorossiisk et Sotchi : sens d'arrivée et de départ imposés par le relief, gardés jusqu'à 6 nœuds de vent arrière.
- Ogma lit la météo de la mission : vent au sol, visibilité, brouillard, poussière, nuages, pluie, température.
- L'ATIS les annonce, avec l'approche à prévoir : à vue, ILS ou radar. Aussi sur demande : « request airfield information ».
- Mauvais temps : pilote à vue prévenu, VFR spécial ou IFR conseillé. Porte-avions : Case I, II ou III selon le plafond et la visibilité.
- Terrains à plusieurs pistes : changement dès 10 nœuds de vent de travers, au lieu de 15.
- Le script de DCS change : ferme et relance DCS une fois.
- Pas encore essayé dans DCS. Météo dynamique : nuages et visibilité inconnus.

Corrections, d'après un vrai vol
- Au sol, une demande de tours de piste (« runway training », « re-enter the pattern ») est comprise, même après l'autorisation de décoller.
- « Unrestricted climb » est approuvé, au lieu d'envoyer en vent arrière.
- « Take a goff » est compris comme « taking off ». Pas de réponse à un « bye-bye » après avoir quitté la fréquence.
- Le journal n'écrit plus l'échec de Tacview toutes les 3 secondes.

## 0.19.0 — 25/12/2026

Mise à jour en un clic (nouveau)
- Ogma cherche une nouvelle version chaque jour sur sa page GitHub. Un clic l'installe et relance Ogma. Le fichier est vérifié avant.
- La recherche se coupe dans les réglages.

## 0.18.0 — 25/12/2026

Français en option (nouveau)
- Réglage « Langue de l'ATC ». Sol, tour, approche, en-route et ATIS parlent français et comprennent le français et l'anglais.
- AWACS, JTAC, porte-avions, champ de tir et garde restent en anglais.
- À télécharger une fois : reconnaissance de 25 langues (488 Mo) et voix française (80 Mo). Rien à télécharger si tu restes en anglais.
- Mode école et conseils en français. Nouveau chapitre « Parler français » dans le guide.
- Essai avec une voix de synthèse et du bruit : environ 8 phrases sur 10 comprises. Pas encore essayé avec une vraie voix.

## 0.17.0 — 25/12/2026

Apprendre (nouveau)
- Neuf exercices notés, du départ à vue à l'appontage. Étapes cochées en direct, note gardée dans le débriefing.

Interface (nouveau)
- Carte : route donnée par l'ATC, autres terrains, option « Centrer sur mon avion ».
- Planche kneeboard écrite dans Parties enregistrées, à charger avec la mission. DCS ne la rafraîchit pas en vol.
- Sous-titres au centre de l'image, pour la VR. Pas encore essayé avec un casque.

Contrôleurs
- Caractères variés : débit, salut, exigence. Se coupe dans les réglages.

Corrections
- Simulateur : après un changement de terrain, l'avion pouvait être placé trop loin.

## 0.16.0 — 25/12/2026

Terrains (nouveau)
- 79 terrains de plus, dont Nellis, Creech, Dubai et Ramat David : 346 au total. 47 ont plusieurs pistes. Choix de la piste par le vent ou par ta demande, « runway 21 left » compris.
- L'ATC signale un alignement sur la mauvaise piste et tient compte des pistes qui se coupent.
- ILS hors du Caucase, là où DCS en a un. « request TACAN channel » donne les balises du terrain.
- Position réelle des parkings hors du Caucase.

Aussi
- Plan de vol : destination et niveau choisis dans la fenêtre, repris par la clairance IFR.
- Rang et attente au départ quand d'autres avions roulent.
- Porte-avions : note de chaque appontage.

Non réalisable
- Départs et arrivées publiés (SID, STAR) : DCS ne les contient pas.

## 0.15.0 — 25/12/2026

Opérations (nouveau)
- Warrior, contrôleur aérien avancé : 9-line, « cleared hot » ou « abort », bilan des véhicules restants. Seulement si le serveur laisse voir les véhicules.
- Champ de tir : trace-le sur la carte, Range Control autorise chaque passe.
- Magic : alerte au sol et décollage immédiat, couloir de retour, vérification du transpondeur, bilan de mission.
- Équipage éjecté : position marquée, cap et coordonnées pour la recherche, partagés entre joueurs.
- Hélicoptères : départ sur place et pose directe sur le parking.
- Simulateur : bouton « Cibles au sol ».

Non réalisable
- Mécanicien au sol à la voix : DCS n'offre pas de commande documentée pour cela sans toucher à son installation.

## 0.14.0 — 25/12/2026

Patrouille et ravitaillement (nouveau)
- Un seul contact pour la patrouille. Les ailiers ne sont plus annoncés comme trafic. « request flight split » sépare les avions à l'arrivée.
- « vector to tanker » guide jusqu'à la jonction : cap, distance, vitesse de rapprochement.

Zones interdites (nouveau)
- Clic droit sur la carte pour tracer une zone. L'ATC prévient avant l'entrée, donne un cap de sortie, puis passe sur la fréquence de détresse.

Urgences (nouveau)
- Fréquence de détresse 121.5 et 243.0, écoutée partout.
- « request divert » donne le terrain adapté le plus proche.
- Pannes de train, hydraulique et autres. Codes 7700, 7600 et 7500 reconnus par SRS.
- Alerte si le train semble rentré en finale. À vérifier dans DCS.

## 0.13.0 — 25/12/2026

Au sol (nouveau)
- Roulage détaillé sur les 21 terrains du Caucase : « taxi to holding point Alpha, runway 13, via Whiskey ». Le chemin part de ta place et va aussi jusqu'au parking au retour.
- « request progressive taxi » donne la prochaine manoeuvre. Ogma prévient si tu quittes l'itinéraire.

Ambiance radio (nouveau)
- En Solo, l'ATC parle aux autres avions selon ce qu'ils font. Se coupe dans les réglages.
- Une voix par contrôleur.

Relief (nouveau)
- Points hauts de 12 théâtres. Le guidage radar existe maintenant hors du Caucase, là où le relief le permet.
- Altitudes de guidage 1000 pieds au-dessus du relief, refus des descentes trop basses, alerte « low altitude ».
- « request minimum safe altitude ».

Aussi
- Turbulence de sillage annoncée derrière un gros porteur.
- « minimum fuel » et « bingo fuel » ont leur propre réponse. « emergency fuel » est une urgence.

Corrections
- Guidage radar vers une piste orientée entre 000 et 090 : le même cap était répété sans fin quand l'avion arrivait par la droite.

## 0.12.0 — 25/12/2026

Mode Partagé (nouveau)
- Ogma se connecte à ton serveur SRS et contrôle tous les joueurs. Ils lui parlent et l'entendent avec leur SRS, sans rien installer. Une seule personne lance Ogma.
- Chaque joueur a son propre suivi. L'ATC les espace entre eux et ne donne pas une piste déjà promise à un autre.
- Solo ou Partagé se choisit dans la fenêtre, avec la liste des joueurs et des fréquences qu'ils écoutent.
- Seul ce qui est dit sur les fréquences de l'ATC est transcrit.
- ATIS, AWACS et porte-avions marchent aussi en Partagé. Les autres joueurs peuvent écrire « atc … » dans le chat du jeu.

## 0.11.0 — 25/12/2026

Dans DCS (nouveau)
- Sous-titres : les messages de l'ATC et ce qu'Ogma a compris s'affichent dans le jeu. Position, taille et arrêt dans les réglages.
- Chat du jeu : « atc request taxi » parle à Ogma. La réponse s'affiche chez toi seul.
- La liaison ajoute deux fichiers dans Parties enregistrées (Scripts\Hooks\OgmaHook.lua et Scripts\Ogma\OgmaSubtitles.dlg). Fermer et relancer DCS une fois. « Désinstaller la liaison » les retire.

Apprendre (nouveau)
- Mode école : Ogma souffle la prochaine phrase à dire, dans sa fenêtre et dans le jeu.
- Note sur 10 de chaque message, avec le conseil qui va avec.
- Débriefing : transcription, fautes fréquentes, atterrissages et comparaison avec tes vols précédents.

ATIS (nouveau)
- Chaque terrain a sa fréquence ATIS (tour + 0,6 MHz), lue en boucle quand une radio est réglée dessus. « information Bravo » au premier appel est vérifié.

Corrections
- Répéter la pression ou le vent avec une consigne n'est plus pris pour une demande.
- Simulateur : l'avion autorisé à décoller pendant le roulage ne reste plus bloqué.

## 0.10.0 — 25/12/2026

Guide (nouveau)
- Bouton « Guide » en haut de la fenêtre : ce qu'Ogma sait faire, six leçons, toutes les phrases avec leur sens en français. Le triangle fait entendre la phrase. Recherche par mot.

AWACS (nouveau)
- « Magic » a sa fréquence. Tu lui parles sur une radio, l'ATC reste sur l'autre.
- « bogey dope », « picture », « declare », « vector to home plate », « vector to mother », « vector to tanker », « alpha check ». Après le premier contact, il annonce de lui-même une menace proche.
- Il ne voit que les avions que le serveur laisse voir. Sinon : « no picture available ».

Porte-avions (nouveau)
- Marshal, Carrier Tower et Carrier Approach, chacun sur sa fréquence. Case I, II et III, de l'attente jusqu'à la balle, bolter et catapultage compris.
- Case I de jour, Case III de nuit. DCS ne donne pas la météo : pour changer, « request case two » ou « request case three ».
- Le bateau est lu dans DCS : cap, vitesse, position.

Tester ma voix (nouveau)
- 26 phrases à lire : Ogma montre ce qu'il entend et ce qu'il comprend. Les enregistrements restent sur ce PC et serviront à régler Ogma sur ta voix.

Simulateur
- Départ « Porte-avions » et trafic « Chasse ennemie ».

Compréhension
- « request closed traffic » n'est plus pris pour une demande d'information de trafic.

## 0.9.0 — 25/12/2026

Contrôle civil et militaire en route (nouveau)
- Deux organismes de plus par région, chacun avec sa fréquence, affichée dans Ogma. Tu passes de l'un à l'autre à la voix : « request military control, tactical », « request civil control, IFR to Kutaisi », « operations complete ». L'organisme quitté clôt ton vol et donne la fréquence ; le suivant connaît déjà ta demande.
- Trois régimes : VFR, IFR, et « tactical » chez les militaires (séparation à ta charge). « CAM », « CAG », « OAT » et « GAT » sont compris partout.
- Au sol : « request military VFR departure ». En IFR, transfert automatique à l'approche du terrain d'arrivée vers 35 milles.
- Changement de région en vol : transfert à l'organisme voisin.

Selon le théâtre
- Caucase : Tbilisi Radar, Rostov Control. Nevada : Los Angeles Center, Nellis Control. Irak : Baghdad Control, Kingpin. Allemagne : Rhein Radar. Kola : Polaris, Sweden, Helsinki, Murmansk Control. Syrie, Sinaï, golfe Persique, Afghanistan, Atlantique Sud : le contrôle de chaque pays.
- « Operational / general air traffic » (OAT, GAT) seulement en Allemagne de l'Ouest, Norvège, Suède, Israël et aux Malouines. Au Nevada, vocabulaire américain. Ailleurs, « civil » et « military ».
- Code VFR : 7000 ; 1200 au Nevada ; 0060 à 0077 en Géorgie ; 0021 ou 0022 en Allemagne de l'Ouest. Code individuel en IFR et en tactique.
- Normandie et La Manche : ni contrôle en route, ni transpondeur.

Transpondeur
- Trafic faible : un code, pas d'ident. À partir de 3 avions à moins de 40 milles, ou d'un seul à moins de 5 : « squawk … ident » au premier contact. Trafic dense (8 avions) : ident à chaque changement d'organisme, puis de temps en temps (5 minutes au moins).
- SRS connecté : Ogma lit le code et l'ident du cockpit si SRS les transmet pour ton avion, et signale un code faux ou un ident absent. Sinon, dis « squawking ident ».

Limites
- Les fréquences en route sont choisies par Ogma. Les noms militaires sont neutres (« Georgia Military »), sauf Nellis Control et Kingpin. « Murmansk Control » et « East Germany Control » sont aussi des choix d'Ogma.
- Si les positions des autres avions manquent, le trafic est considéré comme faible.

## 0.8.0 — 24/12/2026

IFR (nouveau). Phraséologie OACI (EASA et CAP 413 britannique) ; guidage radar jusqu'au seuil selon l'usage militaire (FAA 7110.65).
- Clairance au sol : « request IFR clearance to Kutaisi, flight level 160 ». Le sol donne piste, montée, altitude et code transpondeur, puis vérifie que tu répètes le code.
- Départ : la tour passe la main à l'approche, qui t'identifie, te fait monter et te donne la route. À 15 milles, elle te transfère à l'approche du terrain d'arrivée.
- En vol : « request descent to 5000 feet », « request flight level 200 », « request holding », « cancel IFR ».
- Approche ILS : « request ILS approach ». Vecteurs, clairance, « report established », puis tour. ILS du Caucase : Batumi 13, Kobuleti 07, Senaki 09, Kutaisi 07, Vaziani 13 et 31, Tbilisi 13R et 31L, Mineralnye Vody 12 et 30, Nalchik 24, Beslan 10, Sochi 06.
- Approche au radar : « request radar approach » (ou « PAR », « talkdown »). Ogma parle en continu : cap, axe, plan de descente, distance, atterrissage autorisé. Aucune réponse à donner. C'est le choix par défaut pour les appareils sans ILS civil, comme le F/A-18C.
- Approche interrompue : « going around » ou « going missed ». Montée, cap, puis nouvelle présentation.

VFR
- Nouvelles demandes : traverser la piste, orbite, service d'information de trafic, panne moteur simulée (« request simulated flameout », « high key », « low key »).

Limites
- Ogma ne connaît pas le relief. Il ne guide au radar que vers les pistes où c'est sûr ; ailleurs il annonce « own terrain separation ».
- Hors Caucase, les fréquences ILS ne sont pas connues : l'approche se fait au radar.

## 0.7.0 — 24/12/2026

Compréhension
- Réglage de la reconnaissance vocale corrigé : l'ancien rendait vides une partie des messages prononcés avec un accent français.
- Deuxième lecture par le son : quand le texte ne suffit pas, chaque groupe de mots est comparé à la prononciation des expressions radio, en tenant compte de l'accent français et de la phase de vol.
- Moins de « say again » : Ogma demande seulement ce qui manque (« say your position », « confirm ready for departure », « say your request, start-up or taxi »). Répondre « affirm » suffit.
- En cas de doute, Ogma propose ce qu'il a compris (« confirm downwind ») au lieu d'agir.
- Un appui sur la touche radio sans parler n'est plus pris pour un « yeah » ou un « okay ».

## 0.6.0 (24/12/2026)

**Transferts entre positions**
- La tour ne renvoie plus à l'approche un avion que l'approche vient de lui passer. Elle le prend en charge : « continue visual approach runway 07, number 1, report 5 mile final ».
- Même règle entre le sol et la tour au départ.
- Un retour à l'approche reste possible après une remise de gaz, une annulation, ou si tu redemandes un guidage ensuite.
- Ta demande te suit : si la tour t'envoie à l'approche pour un guidage, un simple bonjour à l'approche suffit, elle connaît déjà ta demande.
- Le rappel « contact Tower » attend une minute au lieu de quelques secondes.

**Compréhension, d'après le vol du 24/12**
- « Good day » au premier contact est un bonjour, plus un au revoir.
- « Abort » et « cancel last request » annulent l'approche en cours.
- Cap et altitude collationnés seuls (« two six five, three thousand feet ») sont acceptés.
- « In base », « Dunwin », « for touching », « over a break » et « agree » sont compris.

## 0.5.0 (24/12/2026)

- Page des radios, en haut de la fenêtre : type d'appareil, puis chaque radio avec sa fréquence en grand, en direct. Elle montre la radio en émission, celle qui reçoit, celles qui sont éteintes et la position ATC présente sur chaque fréquence.
- La même page s'ouvre dans une petite fenêtre qui reste au-dessus des autres : bouton « Ouvrir dans une petite fenêtre », ou clic droit sur l'icône d'Ogma puis « Radios de l'avion ». DCS doit être en fenêtre ou en plein écran fenêtré pour la voir par-dessus.
- Si les fréquences ne sont pas lues, la page dit pourquoi.

## 0.4.0 (24/12/2026)

- Plus aucun choix manuel : les boutons sol, tour, approche et « toutes » sont retirés. Ce sont les fréquences affichées dans l'avion qui décident.
- Bouton « Rapport des radios » : avion, chaque radio, numéro d'appareil DCS, fréquence, allumée ou éteinte, touche SRS, position ATC à l'écoute et heure de la dernière lecture, en direct. Le rapport se copie en un clic et dit pourquoi une donnée manque.
- Si l'avion ne donne pas ses radios (F-15C, Su-27...), Ogma prend celles de SRS quand SRS est connecté à un serveur. Sinon, toutes les positions t'entendent.
- La liaison DCS se met à jour toute seule en vol à partir de cette version. Il faut relancer la mission une dernière fois après l'installation de la 0.4.0.
- « Batumi Tower » et « request landing » mieux reconnus quand la voix est mal transcrite (« but meter work », « batch meter war », « request any »...).
- La position est reconnue aussi quand l'indicatif est dit en premier : « Colt 1-1, Batumi Tower, ... ».

## 0.3.0 (24/12/2026)

- Les touches radio de SRS sont reprises automatiquement. Ogma lit tes réglages SRS sans les modifier et choisit le profil qui porte le nom de l'avion, sinon « default ».
- Chaque touche émet sur sa radio : dans le F/A-18, radio 1 = COMM 1 et radio 2 = COMM 2. L'ordre des radios est connu pour les avions pris en charge par SRS dont le cockpit est lisible.
- La fenêtre montre l'avion, ses radios, leur fréquence, leur touche et la position à qui tu peux parler. Rien à choisir.
- Si personne n'écoute la fréquence, ou si la radio est éteinte, le message n'est ni enregistré ni transcrit, et Ogma dit pourquoi.
- Avions simplifiés (F-15C, Su-27...) : leurs radios ne sont pas lisibles, la position se choisit encore dans la fenêtre.
- Limite : les touches SRS placées sur un chapeau de joystick ne sont pas lues.

## 0.2.0 (24/12/2026)

**Aéroports**
- 21 aéroports du Caucase d'après leurs cartes : pistes, points d'arrêt, circuits, altitudes, points de report. 246 terrains à une piste des autres cartes DCS, avec pistes et fréquences seulement. Les terrains à plusieurs pistes de ces cartes manquent encore.
- Points de report utilisables à la radio dans les deux sens : « Kobuleti Tower, Colt 1-1, inbound via point South », « Colt 1-1, point South », « where is point South ». L'ATC te fait entrer par le bon point selon la piste.
- Terrain choisi tout seul (le plus proche), en l'appelant à la radio, par sa fréquence, ou à la main dans Réglages.
- Les caps donnés par l'ATC étaient faux d'environ 6 degrés à Batoumi : corrigé.

**Radio**
- Sol, tour et approche ont chacun leur fréquence et n'entendent que la leur. Sur une mauvaise fréquence, personne ne répond ; la fenêtre affiche discrètement « Non reçu » et la raison.
- La fréquence est lue dans le cockpit. Si l'avion ne le permet pas, la position se choisit dans la fenêtre. Le contrôle peut être désactivé.
- La tour garde la fréquence de DCS. Le sol est à +0,2 MHz et l'approche à +0,4 MHz, car DCS n'en prévoit pas.
- L'indicatif de l'avion et le pseudo du joueur sont acceptés tous les deux. L'ATC répond avec celui que tu emploies.

**Compréhension**
- Indicatif reconnu même mal entendu (« Cult », « Call it », « twenty one » pour « Colt one one »).
- Noms de terrains et de points reconnus même déformés. « Gear down » et « will report... » ne déclenchent plus de réponse inutile.
- Clairance d'atterrissage déjà donnée : réponse courte au lieu du message complet.
- Option pour garder tes 60 derniers messages au micro, sur ce PC seulement, afin de corriger Ogma. Désactivée au départ.

**Divers**
- « DCS en pause » au lieu de « déconnecté » quand la mission est en pause.
- Le script de la liaison se met à jour au lancement d'Ogma. Relancer la mission ensuite.

## 0.1.5 (24/12/2026)

- Connexion automatique à DCS par Tacview quand il est actif dans DCS avec sa télémétrie temps réel : rien à installer, pas de mission à relancer. Le vent et la pression demandent toujours la liaison Ogma.
- En multijoueur, Tacview retarde ses positions de 10 minutes par défaut. Ogma les ignore alors, et il faut la liaison.
- Bouton « Installer la liaison » affiché en haut de la fenêtre tant qu'elle manque.
- Correction : un porte-avions pouvait être pris pour un avion dans les données Tacview.

## 0.1.4 (24/12/2026)

- Correction : l'icône près de l'horloge était transparente.

## 0.1.3 (24/12/2026)

- Bouton de joystick pour parler à l'ATC, dans Réglages, « Bouton du joystick ». Il s'ajoute à la touche du clavier.
- Tous les boutons sont acceptés, y compris au-delà du 32e. Les interrupteurs déjà enclenchés ne gênent plus l'affectation.
- Le bouton reste reconnu si le joystick change de prise USB.

## 0.1.2 (24/12/2026)

- Fermer la fenêtre n'arrête plus Ogma : il reste près de l'horloge, avec un message qui le rappelle.
- Icône : clic pour rouvrir la fenêtre, clic droit pour voir l'état de DCS ou quitter définitivement.
- Mises à jour possibles sans fermer Ogma : un fichier `Ogma-maj.exe` posé à côté de `Ogma.exe` est proposé dans le menu de l'icône, ou installé au lancement suivant.

## 0.1.1 (24/12/2026)

- Connexion automatique : dès que DCS envoie ses données, Ogma quitte le simulateur et passe sur DCS.
- Voyant en haut de la fenêtre : vert (connecté), orange (DCS lancé mais pas en mission, ou position indisponible), rouge (non connecté), avec l'explication.
- Message à chaque connexion et déconnexion. Ogma peut être fermé puis relancé pendant que DCS tourne.
- Logo : un torque celte ouvert comme une bouche, d'où part une lance gravée du nom « OGMA » en écriture oghamique.

## 0.1.0 (24/12/2026)

Première version : mode Solo, VFR, Batoumi (Caucase), en anglais.

**ATC**
- Mise en route, roulage, alignement, décollage, tour de piste, toucher, passage bas, remise de gaz, atterrissage, dégagement et retour au parking.
- Arrivées inspirées de Falcon BMS : break (overhead), directe, vent arrière ou base, guidage radar vers une approche à vue piste 13.
- Piste choisie selon le vent : atterrissage en 13 et décollage en 31 par vent faible, comme à Batoumi. Réglable à la main.
- Collationnement vérifié : une mauvaise piste est corrigée.
- Formulations libres comprises (« taking off », « rolling », « ready to go »). En cas de doute, l'ATC demande de répéter ou de confirmer.

**Déconfliction**
- Décollage retenu si un avion est en finale ou sur la piste, puis autorisé tout seul quand la voie est libre.
- Numéro dans le circuit, vent arrière prolongée, remise de gaz si la piste reste occupée.
- Information de trafic et alerte anticollision avec manœuvre conseillée.
- Sans position des autres avions, l'ATC te guide comme si tu étais seul.

**Application**
- Voix et reconnaissance locales, sans compte ni abonnement. Téléchargement unique de 598 Mo (220 Mo avec la reconnaissance légère).
- Simulateur intégré, pour tester sans DCS.
- Liaison DCS dans Parties enregistrées, avec sauvegarde de ton `Export.lua` et désinstallation. Rien dans le dossier d'installation de DCS.
- Tacview temps réel en option.
- Phrases mal comprises enregistrées sur ton PC, dans `%LOCALAPPDATA%\Ogma\phrases-incomprises.jsonl`.

**Pas encore disponible**
- Mode Partagé par SRS, chat du jeu, IFR, autres terrains, français.
