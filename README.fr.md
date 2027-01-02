# Ogma, contrôleur aérien vocal pour DCS World

[English](README.md) · **Français** · [Deutsch](README.de.md) · [Español](README.es.md) · [中文](README.zh.md)

**Tu parles à la radio, Ogma comprend et te répond de vive voix.** Il tient le sol, la tour, l'approche, le contrôle en route, l'AWACS, le JTAC et le porte-avions, à vue comme aux instruments. Il te guide, te sépare des autres avions et t'aide à apprendre la phraséologie.

Gratuit, sans abonnement ni compte. Tout tourne sur ton PC, rien n'est à installer sur le serveur DCS. En anglais par défaut, en français en option.

Fenêtre et guide en français, anglais, allemand, espagnol et chinois.

### [⬇ Télécharger Ogma.exe](https://github.com/Complexfr/Ogma---DCS-World-ATC/raw/telechargement/Ogma.exe)

Version 0.52.0 · Windows 10 ou 11, 64 bits · [Nouveautés](CHANGELOG.fr.md)

![La fenêtre d'Ogma : radios de l'avion, carte, échanges avec le sol de Batumi et menus](docs/images/window.fr.png)

*La fenêtre d'Ogma, avec un vol d'exemple.*

## Ce qu'il sait faire

**Contrôle aérien**
- Mise en route, roulage, décollage, tour de piste, arrivée à vue, approche aux instruments ou guidée au radar.
- « Line up and wait », puis autorisation de décollage. Collationnements vérifiés, sans réponse inutile.
- Tu collationnes comme tu veux : dans le désordre, en retard, avec « goodbye ». L'ATC se tait si c'est juste. Après l'atterrissage, il donne la voie de dégagement et la fréquence du sol.
- L'ATC compare chaque valeur que tu collationnes : cap, sens du virage, altitude ou niveau, QNH, fréquence, code et point d'attente. Il répète celle qui est fausse jusqu'à ce qu'elle soit juste.
- Piste occupée à tort ? Réponds « runway is clear », l'ATC te la donne.
- Réponse à tes demandes : QNH, piste en service, vent, météo, niveau de transition, fréquence d'une station.
- Trente demandes tirées de la documentation d'IVAO France : approches TACAN, VOR ou RNAV, manœuvre à vue, route directe, évitement météo, VFR spécial, départs en patrouille, alpha scramble, couleur du terrain.
- Compréhension essayée sur 2 800 messages radio réels, des États-Unis, d'Europe et d'Australie : les tournures familières passent.
- Pression dans l'unité de ton avion, altitude et niveau de transition selon le terrain et le QNH du jour.
- Carte de la mission reconnue, même quand un terrain existe sur deux cartes (Syrie et Sinaï, Normandie et La Manche).
- Piste choisie selon le vent, ATIS, météo de la mission, plan de vol.
- Séparation avec les avions que le serveur laisse voir. S'il les cache, Ogma te guide comme si tu étais seul.
- Un témoin dit ce que l'ATC voit sur un serveur multijoueur : tous les avions, toi seul, toi et tes amis, ou personne. Une couleur et un verdict par cas.
- Fréquences lues dans le cockpit : chaque position n'entend que la sienne. Changements de fréquence et de code transpondeur en route.
- Contrôle civil et militaire selon le théâtre. Les militaires peuvent donner un canal de tes presets (« push channel 5 »).
- Changement de zone annoncé avant la sortie, avec la station suivante et sa fréquence.
- Service d'information de vol (SIV) : aucun ordre, et un autre avion n'est annoncé que s'il te gêne, ou quand tu le demandes.
- Fréquence d'auto-info militaire par pays, entre pilotes, sans contrôleur.
- Liste des fréquences de toute la carte : contrôles civils et militaires, SIV et auto-info de chaque pays.
- Éditeur de zones sur une carte : nom, fréquences, altitudes, et type civil, militaire, information de vol ou interdit.
- Créneaux de départ et d'arrivée quand plusieurs joueurs utilisent le même terrain.
- Multi-équipage : les joueurs du même avion forment un seul vol, et chacun peut parler à l'ATC. En Partagé et entre amis.

**Missions militaires**
- AWACS, sous l'indicatif de la mission : image radar, interception guidée, missions à la radio.
- Zones interdites et champs de tir lus dans la mission DCS, d'après leur nom.
- JTAC, champ de tir avec score, ravitaillement, raid à plusieurs, alerte et sauvetage.
- Porte-avions : départ, Case I, II et III, notation de l'appontage.
- Avions IA mis en attente quand ils te gênent, escorte IA, entraîneur missile. Seulement si la partie tourne sur le PC d'un joueur qui a Ogma.
- Campagne : des missions qui s'enchaînent, seul ou à plusieurs. Le résultat de l'une change la suivante.

**Apprendre**
- Créateur de missions : carte, avion, météo, trafic IA, adversaires, AWACS, ravitailleur, porte-avions, champ de tir. Tu choisis, Ogma écrit le fichier .miz. Toutes les cartes sauf l'Irak.
- Météo réelle du moment dans une mission, d'un clic, par Open-Meteo. Gratuit, sans compte.
- Mission à héberger sur un serveur privé, seul ou jusqu'à huit, avec un avion par joueur. Trafic IA continu en option : des départs et des arrivées sans fin.
- « Phraseology training » : un avion virtuel, sans lancer DCS, et neuf exercices notés.
- Mode école, qui souffle la prochaine phrase. Note de chaque message et débriefing avec graphiques.
- Guide intégré, avec toutes les phrases à écouter.
- « Ogma, note that » : signale un défaut à la voix, en vol. Un rapport en un seul fichier, sans données personnelles, à envoyer si tu veux.
- Tes vols dans DCS sont rejoués par chaque nouvelle version, pour repérer ce qui se dégrade.
- Carnet et qualifications VFR, IFR, porte-avions et ravitaillement, d'après tes vols dans DCS.
- Il apprend : une phrase mal comprise puis redite autrement est retenue. Une liste commune, relue chaque jour sur GitHub, profite à tout le monde. Tu peux y proposer tes phrases : tu relis le texte et tu le publies toi-même.

**Confort**
- Assistant de premier lancement, avec essai radio. « Pourquoi l'ATC ne répond pas » : la cause la plus probable et sa solution.
- Les avions IA parlent à l'ATC sur la bonne fréquence, selon ce qu'ils font vraiment, seul ou à plusieurs.
- Imprévus en vol, en option : avion en détresse, piste occupée, terrain fermé.
- Page d'escadrille : qualifications et progrès de chacun, sans compte ni serveur.
- Fenêtre et guide en cinq langues, au choix en haut de la fenêtre. Traductions faites par une IA, sans relecture par des personnes dont c'est la langue.
- Sous-titres dans DCS et demandes par le chat du jeu.
- Fenêtre d'Ogma dans DCS, fermée au lancement, ouverte par un raccourci : dernier message, phrase à dire, fréquences, boutons de demande. Aucun fichier du dossier de DCS n'est modifié.
- Touches radio reprises de SRS, ou bouton de joystick.
- Sur l'accueil, les fréquences, pistes et balises de l'aérodrome de ton choix, de celui de départ ou du plus proche. La fenêtre dans DCS suit ce choix.
- Planches kneeboard : une par aérodrome choisi, écrites en une fois et supprimées d'un clic.
- Copilote, checklists vocales, affichage sur téléphone ou tablette.
- Après chaque mise à jour, une page présente les nouveautés. La version est affichée en haut de la fenêtre.
- Page « Contrôleur », pour qu'une personne tienne une position elle-même.

**Théâtres :** Caucase, Syrie, Golfe Persique, Nevada, Sinaï, Kola, Afghanistan, Irak, Allemagne, Atlantique Sud, Normandie et La Manche. 473 terrains. Le détail du roulage, avec les voies et les traversées de piste, existe pour le Caucase et 211 terrains de Syrie, d'Allemagne, du Kola et du Golfe Persique. Sur 73 autres (Nevada, Sinaï, Irak, Afghanistan, Atlantique Sud, Syrie), les voies sont celles du monde réel, d'après OpenStreetMap : un nom peut différer des panneaux de DCS.

## Quel mode choisir

| Mode | Où | Qui entend l'ATC |
| --- | --- | --- |
| **Solo** | Partout, même sur un serveur public | Toi seul |
| **Entre amis** | Sur le serveur d'un autre | Ceux qui ont Ogma et votre code. L'Ogma le plus récent contrôle |
| **Partagé** | Sur votre serveur privé, avec [SRS](https://github.com/ciribob/DCS-SimpleRadioStandalone) | Tous les joueurs réglés sur l'ATC. Un seul Ogma suffit |

N'utilise le mode Partagé que si l'hôte du serveur est d'accord.

## Ce que tu télécharges

- **`Ogma.exe`** : tout le programme, en un seul fichier d'environ 17 Mo.
- **Les voix et la reconnaissance vocale** : environ 600 Mo, téléchargés une seule fois depuis Ogma. Ensuite, tout fonctionne hors ligne.
- **Le code source** : dans ce dépôt, pour ceux qui veulent le lire ou le compiler. Il n'est pas nécessaire pour voler.

## Installer

1. [Télécharge `Ogma.exe`](https://github.com/Complexfr/Ogma---DCS-World-ATC/raw/telechargement/Ogma.exe) et mets-le dans un dossier à toi.
2. Lance-le. Windows peut afficher un avertissement, car le programme n'est pas signé : « Informations complémentaires », puis « Exécuter quand même ».
3. Clique sur **Télécharger les voix**.
4. Clique sur **Installer la liaison**, puis redémarre DCS.
5. En vol, règle une fréquence de l'ATC, garde ta touche radio enfoncée et parle : « Batumi Ground, Colt 1-1, request taxi ».

Il faut un micro. SRS n'est obligatoire que pour les modes Entre amis et Partagé.

Ogma cherche les nouvelles versions tout seul : clique sur « Installer et relancer Ogma » en haut à droite. Avant la version 0.34.4, ou si ça échoue, ferme Ogma et remplace `Ogma.exe` par [la dernière version](../../raw/telechargement/Ogma.exe). Tes réglages sont gardés.

## Où en sont les essais

Ogma est jeune. Voici ce qui a vraiment été vérifié :

- **En vol dans DCS** : la liaison, la lecture des radios, l'ATIS, le vent et les changements de fréquence, en F/A-18C au Caucase avec la version 0.19.0. La météo de la mission, les presets et les échanges avec le sol, la tour, l'approche et le contrôle militaire, en F-16C à Senaki avec la 0.32.0. La 0.33.0 corrige les défauts relevés pendant ce vol.
- **Entre amis, dans DCS** : le contact avec le sol et la tour, à trois en Su-25 à Ramat David (Syrie). La 0.34.3 corrige les défauts relevés pendant ce vol ; elle n'a pas encore volé.
- **Sur un vrai serveur SRS, hors DCS** : le contrôle partagé entre trois Ogma et le mode Entre amis.
- **Par des tests automatiques et le simulateur intégré seulement** : tout le reste, dont la transition, le porte-avions, les avions IA, les presets et les missions.

Quelque chose ne marche pas ? Écris-le dans [Issues](../../issues), avec l'avion, le théâtre et la phrase dite.

## Ce qu'Ogma change sur ton PC

- Rien dans le dossier d'installation de DCS.
- Dans `Parties enregistrées\DCS` : un script dans `Scripts\Ogma`, un autre dans `Scripts\Hooks`, une ligne à la fin d'`Export.lua`, et les planches kneeboard que tu demandes. Le bouton de désinstallation les retire.
- Tes réglages, les voix et les journaux : `%LOCALAPPDATA%\Ogma`.

Ton micro n'est écouté que pendant l'appui sur ta touche radio. Le son ne quitte pas ton PC, sauf en mode Partagé où tu parles par SRS. Entre amis, le texte de tes messages et ta position passent, chiffrés, par le serveur SRS. Si tu actives l'aide d'une IA (à l'essai, éteinte par défaut), le texte des messages que l'ATC n'est pas sûr d'avoir compris part vers le service que tu as choisi, ou vers un modèle sur ton PC. Avec VAIVOX, c'est lui qui gère le micro, et il envoie le texte de ce que tu dis à l'ATC à sa propre IA si tu en as réglé une : voir sa documentation.

## Compiler

Go 1.27 ou plus récent, depuis n'importe quel système :

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o Ogma.exe .
go run ./tools/check test
```

## Licence

Copyright (C) 2026 Complexfr et les contributeurs. Ogma est un logiciel libre, sous [licence publique générale GNU, version 3](LICENSE) ou, à ton choix, toute version ultérieure. Il est fourni sans aucune garantie. Les données et composants tiers gardent leur propre licence.

## Composants

Voir [assets/licenses.txt](assets/licenses.txt). Plans de roulage : faits relevés sur [DCS Aerodrome Charts](https://github.com/sivar2311/DCS-Aerodrome-Charts) de sivar2311, CC BY 4.0. Autres voies : © les contributeurs d'[OpenStreetMap](https://www.openstreetmap.org/copyright), par Overture Maps, ODbL 1.0. Ogma n'est lié ni à Eagle Dynamics, ni à SRS. DCS World est une marque d'Eagle Dynamics.
