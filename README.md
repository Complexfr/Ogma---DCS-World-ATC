# Ogma

Un contrôleur aérien vocal pour DCS World. Tu parles à la radio, il comprend et répond : sol, tour, approche, AWACS, porte-avions, JTAC. En anglais, ou en français en option.

Gratuit, sans abonnement. Une fois les voix téléchargées, la reconnaissance et la synthèse tournent sur ton PC.

> Version jeune : les essais ont été faits surtout avec le simulateur intégré. Signale ce qui ne marche pas dans l'onglet « Issues ».

## Installer

1. Télécharge `Ogma.exe` depuis la [dernière version](../../releases/latest) et mets-le dans un dossier à toi.
2. Lance-le. Windows peut afficher un avertissement, car le programme n'est pas signé : « Informations complémentaires », puis « Exécuter quand même ».
3. Clique sur **Télécharger les voix** (environ 600 Mo, une seule fois).
4. Clique sur **Installer la liaison**, puis redémarre DCS.

Il faut Windows 10 ou 11, 64 bits, et un micro. Ogma se met ensuite à jour en un clic.

## Utiliser

Le **Guide**, en haut de la fenêtre, donne toutes les phrases, avec un bouton pour les écouter. Tu peux t'entraîner sans lancer DCS, avec « Phraseology training » et neuf exercices notés.

- **Solo** : toi seul entends l'ATC, sur n'importe quel serveur.
- **Partagé** : l'ATC parle à tous les joueurs d'un serveur [SRS](https://github.com/ciribob/DCS-SimpleRadioStandalone).
- **Entre amis** : sur le serveur d'un autre, seuls ceux qui ont Ogma et le même code parlent à l'ATC et l'entendent.

## Ce qu'Ogma change sur ton PC

- Rien dans le dossier d'installation de DCS.
- Dans `Parties enregistrées\DCS` : un script dans `Scripts\Ogma`, un autre dans `Scripts\Hooks`, une ligne à la fin d'`Export.lua`, et une planche kneeboard si tu la demandes. Le bouton de désinstallation les retire.
- Tes réglages, les voix et les journaux : `%LOCALAPPDATA%\Ogma`.

Ton micro n'est écouté que pendant l'appui sur ta touche radio. Le son ne quitte pas ton PC, sauf en mode Partagé où tu parles par SRS. Entre amis, le texte de tes messages et ta position passent, chiffrés, par le serveur SRS.

## Compiler

Go 1.27 ou plus récent, depuis n'importe quel système :

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o Ogma.exe .
go test .
```

## Composants

Voir [assets/licences.txt](assets/licences.txt). Ogma n'est lié ni à Eagle Dynamics, ni à SRS. DCS World est une marque d'Eagle Dynamics.
