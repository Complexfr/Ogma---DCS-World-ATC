# Ogma, ein Fluglotse mit Stimme für DCS World

[English](README.md) · [Français](README.fr.md) · **Deutsch** · [Español](README.es.md) · [中文](README.zh.md)

**Du sprichst am Funk, Ogma versteht dich und antwortet mit Stimme.** Es übernimmt Rollkontrolle, Turm, Anflugkontrolle, Streckenkontrolle, AWACS, JTAC und Flugzeugträger, im Sicht- und im Instrumentenflug. Es führt dich, staffelt dich zu anderen Flugzeugen und hilft dir, die Sprechgruppen zu lernen.

Kostenlos, ohne Abo und ohne Konto. Alles läuft auf deinem PC, auf dem DCS-Server muss nichts installiert werden. Der ATC spricht Englisch, auf Wunsch Französisch.

Fenster und Handbuch gibt es auf Deutsch, Englisch, Französisch, Spanisch und Chinesisch.

### [⬇ Ogma.exe herunterladen](https://github.com/Complexfr/Ogma---DCS-World-ATC/raw/telechargement/Ogma.exe)

Version 0.52.0 · Windows 10 oder 11, 64 Bit · [Änderungen (auf Englisch)](CHANGELOG.md)

![Das Ogma-Fenster: Funkgeräte des Flugzeugs, Karte, Gespräch mit Batumi Ground und Menüs](docs/images/window.de.png)

*Das Ogma-Fenster mit einem Beispielflug.*

## Was es kann

**Flugverkehrskontrolle**
- Anlassen, Rollen, Start, Platzrunde, Anflug nach Sicht, Instrumentenanflug oder Radarführung.
- „Line up and wait“, dann die Startfreigabe. Zurückgelesenes wird geprüft, ohne unnötige Antworten.
- Lies zurück, wie du willst: in beliebiger Reihenfolge, verspätet, mit „goodbye“. Der ATC schweigt, wenn es stimmt. Nach der Landung nennt er den Abrollweg und die Bodenfrequenz.
- Der ATC vergleicht jeden zurückgelesenen Wert: Steuerkurs, Kurvenrichtung, Höhe oder Flugfläche, QNH, Frequenz, Code und Rollhalt. Den falschen wiederholt er, bis er stimmt.
- Piste fälschlich belegt? Antworte „runway is clear“, und der ATC gibt sie dir.
- Antworten auf deine Fragen: QNH, Piste in Betrieb, Wind, Wetter, Übergangsfläche, Frequenz einer Stelle.
- Dreißig Anfragen aus der Dokumentation von IVAO Frankreich: TACAN-, VOR- oder RNAV-Anflüge, Circling, Direktweg, Ausweichen vor Wetter, Sonder-VFR, Formationsstarts, Alpha Scramble, Platzfarbe.
- Verständnis mit 2800 echten Funkmeldungen aus den USA, Europa und Australien getestet: Alltagswendungen funktionieren.
- Luftdruck in der Einheit deines Flugzeugs, Übergangshöhe und Übergangsfläche je nach Platz und QNH des Tages.
- Karte der Mission wird erkannt, auch wenn ein Platz auf zwei Karten vorkommt (Syrien und Sinai, Normandie und Ärmelkanal).
- Piste nach dem Wind, ATIS, Wetter der Mission, Flugplan.
- Staffelung zu den Flugzeugen, die der Server zeigt. Verbirgt er sie, führt dich Ogma, als wärst du allein.
- Eine Anzeige sagt, was die Flugsicherung auf einem Mehrspielerserver sieht: alle Flugzeuge, nur dich, dich und deine Freunde oder niemanden. Jeder Fall hat seine Farbe und sein Urteil.
- Frequenzen aus dem Cockpit gelesen: Jede Position hört nur ihre eigene. Wechsel von Frequenz und Transpondercode unterwegs.
- Zivile und militärische Kontrolle je nach Karte. Militärlotsen können einen Kanal deiner Presets nennen („push channel 5“).
- Zonenwechsel vor dem Verlassen angekündigt, mit der nächsten Station und ihrer Frequenz.
- Fluginformationsdienst (FIS): keine Anweisungen, andere Flugzeuge nur gemeldet, wenn sie stören oder du danach fragst.
- Frequenz für militärische Eigenmeldungen pro Land, unter Piloten, ohne Lotsen.
- Liste der Frequenzen der ganzen Karte: zivile und militärische Kontrollstellen, Fluginformation und Eigenmeldung jedes Landes.
- Zoneneditor auf einer Karte: Name, Frequenzen, Höhen und Art: zivil, militärisch, Fluginformation oder Flugverbot.
- Slots für Start und Landung, wenn mehrere Spieler denselben Platz benutzen.
- Mehrpersonenbesatzung: Spieler im selben Flugzeug bilden einen einzigen Flug, und jeder kann mit dem ATC sprechen. In den Modi Geteilt und Unter Freunden.

**Militärische Einsätze**
- AWACS mit dem Rufzeichen der Mission: Lagebild, geführtes Abfangen, Aufträge per Funk.
- Sperrzonen und Schießplätze, anhand ihres Namens aus der DCS-Mission gelesen.
- JTAC, Schießplatz mit Wertung, Luftbetankung, gemeinsamer Angriff, Alarmstart und Rettung.
- Flugzeugträger: Abflug, Case I, II und III, Benotung der Landung.
- KI-Flugzeuge warten, wenn sie dich stören, KI-Eskorte, Raketentrainer. Nur wenn das Spiel auf dem PC eines Spielers läuft, der Ogma hat.
- Kampagne: aufeinanderfolgende Missionen, allein oder zu mehreren. Das Ergebnis der einen verändert die nächste.

**Lernen**
- Missionsersteller: Karte, Flugzeug, Wetter, KI-Verkehr, Gegner, AWACS, Tanker, Träger, Schießplatz. Du wählst, Ogma schreibt die .miz-Datei. Alle Karten außer Irak.
- Echtes aktuelles Wetter in einer Mission, mit einem Klick, von Open-Meteo. Kostenlos, ohne Konto.
- Mission für einen privaten Server, allein oder zu acht, mit eigenem Flugzeug je Spieler. Auf Wunsch KI-Dauerverkehr: endlose Abflüge und Ankünfte.
- „Phraseology training“: ein virtuelles Flugzeug, ohne DCS zu starten, und neun Übungen mit Bewertung.
- Schulmodus, der den nächsten Satz vorsagt. Note für jede Nachricht und Nachbesprechung mit Diagrammen.
- Eingebautes Handbuch mit allen Sätzen zum Anhören.
- „Ogma, note that“: einen Fehler im Flug per Stimme melden. Ein Bericht in einer einzigen Datei, ohne persönliche Daten, den du auf Wunsch verschicken kannst.
- Deine DCS-Flüge werden von jeder neuen Version erneut abgespielt, um Verschlechterungen zu erkennen.
- Flugbuch und Qualifikationen für VFR, IFR, Träger und Luftbetankung, aus deinen Flügen in DCS.
- Es lernt: Ein missverstandener und dann anders gesagter Satz wird gemerkt. Eine gemeinsame Liste, täglich von GitHub neu gelesen, nützt allen. Du kannst deine Sätze vorschlagen: Du prüfst den Text und veröffentlichst ihn selbst.

**Komfort**
- Assistent für den ersten Start mit Funktest. „Warum der ATC nicht antwortet“: wahrscheinlichste Ursache und Lösung.
- KI-Flugzeuge sprechen mit dem ATC auf der richtigen Frequenz, je nachdem, was sie wirklich tun, allein oder zu mehreren.
- Unerwartetes im Flug, auf Wunsch: Flugzeug in Not, blockierte Piste, geschlossener Platz.
- Staffelseite: Qualifikationen und Fortschritte aller, ohne Konto oder Server.
- Fenster und Handbuch in fünf Sprachen, wählbar oben im Fenster. Die Übersetzungen stammen von einer KI und wurden nicht von Muttersprachlern geprüft.
- Untertitel in DCS und Anfragen über den Spielchat.
- Ogma-Fenster in DCS, beim Start geschlossen, per Tastenkürzel geöffnet: letzte Meldung, nächster Satz, Frequenzen, Anfrageknöpfe. Keine Datei im DCS-Ordner wird geändert.
- Funktasten aus SRS übernommen, oder eine Joystick-Taste.
- Auf der Startseite: Frequenzen, Pisten und Funkfeuer eines beliebigen Platzes, des Abflugplatzes oder des nächstgelegenen. Das Fenster in DCS folgt dieser Auswahl.
- Kniebrettseiten: eine pro gewähltem Platz, auf einmal geschrieben und mit einem Klick gelöscht.
- Copilot, gesprochene Checklisten, Anzeige auf Telefon oder Tablet.
- Nach jedem Update zeigt eine Seite die Neuigkeiten. Die Version steht oben im Fenster.
- Seite „Lotse“, damit ein Mensch selbst eine Position übernehmen kann.

**Karten:** Kaukasus, Syrien, Persischer Golf, Nevada, Sinai, Kola, Afghanistan, Irak, Deutschland, Südatlantik, Normandie und Ärmelkanal. 473 Plätze. Rollwege im Detail, mit Pistenkreuzungen, gibt es für den Kaukasus und 211 Plätze in Syrien, Deutschland, Kola und am Persischen Golf. Auf 73 weiteren (Nevada, Sinai, Irak, Afghanistan, Südatlantik, Syrien) sind es die echten Rollwege aus OpenStreetMap: Ein Name kann von den Schildern in DCS abweichen.

## Welcher Modus

| Modus | Wo | Wer den ATC hört |
| --- | --- | --- |
| **Solo** | Überall, auch auf einem öffentlichen Server | Nur du |
| **Unter Freunden** | Auf einem fremden Server | Alle, die Ogma und euren Code haben. Das neueste Ogma lotst |
| **Geteilt** | Auf eurem privaten Server, mit [SRS](https://github.com/ciribob/DCS-SimpleRadioStandalone) | Alle Spieler auf der ATC-Frequenz. Ein Ogma genügt |

Nutze den Modus Geteilt nur, wenn der Betreiber des Servers einverstanden ist.

## Was du herunterlädst

- **`Ogma.exe`**: das ganze Programm in einer Datei von etwa 17 MB.
- **Stimmen und Spracherkennung**: etwa 600 MB, einmal aus Ogma heraus geladen. Danach funktioniert alles offline.
- **Der Quellcode**: in diesem Repository, für alle, die ihn lesen oder kompilieren wollen. Zum Fliegen brauchst du ihn nicht.

## Installieren

1. [Lade `Ogma.exe` herunter](https://github.com/Complexfr/Ogma---DCS-World-ATC/raw/telechargement/Ogma.exe) und lege es in einen eigenen Ordner.
2. Starte es. Windows kann warnen, weil das Programm nicht signiert ist: „Weitere Informationen“, dann „Trotzdem ausführen“.
3. Klicke auf **Stimmen herunterladen**.
4. Klicke auf **Verbindung installieren** und starte DCS neu.
5. Stelle im Flug eine ATC-Frequenz ein, halte deine Funktaste gedrückt und sprich: „Batumi Ground, Colt 1-1, request taxi“.

Du brauchst ein Mikrofon. SRS ist nur für die Modi Unter Freunden und Geteilt nötig.

Ogma sucht selbst nach neuen Versionen: Klicke oben rechts auf „Installieren und Ogma neu starten“. Vor Version 0.34.4, oder wenn es scheitert, schließe Ogma und ersetze `Ogma.exe` durch [die neueste Version](../../raw/telechargement/Ogma.exe). Deine Einstellungen bleiben erhalten.

## Stand der Tests

Ogma ist jung. Das wurde wirklich geprüft:

- **Im Flug in DCS**: Verbindung, Lesen der Funkgeräte, ATIS, Wind und Frequenzwechsel, in der F/A-18C im Kaukasus mit Version 0.19.0. Wetter der Mission, Presets und Gespräche mit Rollkontrolle, Turm, Anflugkontrolle und Militärkontrolle, in der F-16C in Senaki mit 0.32.0. Version 0.33.0 behebt die dabei gefundenen Fehler.
- **Unter Freunden, in DCS**: Kontakt mit Rollkontrolle und Turm, zu dritt in Su-25 in Ramat David (Syrien). Version 0.34.3 behebt die dabei gefundenen Fehler; sie ist noch nicht geflogen worden.
- **Auf einem echten SRS-Server, ohne DCS**: gemeinsame Kontrolle zwischen drei Ogmas und der Modus Unter Freunden.
- **Nur durch automatische Tests und den eingebauten Simulator**: alles andere, darunter Übergang, Flugzeugträger, KI-Flugzeuge, Presets und Aufträge.

Etwas funktioniert nicht? Schreib es in die [Issues](../../issues), mit Flugzeug, Karte und dem gesprochenen Satz.

## Was Ogma auf deinem PC ändert

- Nichts im Installationsordner von DCS.
- In `Gespeicherte Spiele\DCS`: ein Skript in `Scripts\Ogma`, ein weiteres in `Scripts\Hooks`, eine Zeile am Ende von `Export.lua` und die Kniebrettseiten, die du anforderst. Die Schaltfläche zum Deinstallieren entfernt sie.
- Deine Einstellungen, die Stimmen und die Protokolle: `%LOCALAPPDATA%\Ogma`.

Dein Mikrofon wird nur abgehört, solange du deine Funktaste hältst. Der Ton verlässt deinen PC nicht, außer im Modus Geteilt, in dem du über SRS sprichst. Unter Freunden laufen der Text deiner Nachrichten und deine Position verschlüsselt über den SRS-Server. Wenn du die Hilfe einer KI einschaltest (im Test, standardmäßig aus), geht der Text der Meldungen, bei denen die ATC nicht sicher ist, sie verstanden zu haben, an den von dir gewählten Dienst oder an ein Modell auf deinem PC. Mit VAIVOX verwaltet VAIVOX das Mikrofon und sendet den Text dessen, was du der ATC sagst, an seine eigene KI, falls du dort eine eingerichtet hast: siehe dessen Dokumentation.

## Kompilieren

Go 1.27 oder neuer, auf jedem System:

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o Ogma.exe .
go run ./tools/check test
```

## Lizenz

Copyright (C) 2026 Complexfr und Mitwirkende. Ogma ist freie Software unter der [GNU General Public License, Version 3](LICENSE) oder, nach deiner Wahl, jeder späteren Version. Es gibt keinerlei Garantie. Daten und Bestandteile Dritter behalten ihre eigene Lizenz.

## Bestandteile

Siehe [assets/licenses.txt](assets/licenses.txt). Rollpläne: Fakten aus [DCS Aerodrome Charts](https://github.com/sivar2311/DCS-Aerodrome-Charts) von sivar2311, CC BY 4.0. Weitere Rollwege: © [OpenStreetMap](https://www.openstreetmap.org/copyright)-Mitwirkende, über Overture Maps, ODbL 1.0. Ogma steht in keiner Verbindung zu Eagle Dynamics oder SRS. DCS World ist eine Marke von Eagle Dynamics.
