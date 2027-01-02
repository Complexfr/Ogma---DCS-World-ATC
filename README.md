# Ogma, a voice air traffic controller for DCS World

**English** · [Français](README.fr.md) · [Deutsch](README.de.md) · [Español](README.es.md) · [中文](README.zh.md)

**You talk on the radio, Ogma understands and answers out loud.** It handles ground, tower, approach, en-route control, AWACS, JTAC and the carrier, under visual and instrument rules. It guides you, separates you from other aircraft and helps you learn radio phraseology.

Free, with no subscription or account. Everything runs on your PC, and nothing has to be installed on the DCS server. ATC speaks English by default, French as an option.

The window and the guide are available in English, French, German, Spanish and Chinese.

### [⬇ Download Ogma.exe](https://github.com/Complexfr/Ogma---DCS-World-ATC/raw/telechargement/Ogma.exe)

Version 0.52.0 · Windows 10 or 11, 64-bit · [Changelog](CHANGELOG.md)

![The Ogma window: aircraft radios, map, exchanges with Batumi Ground and menus](docs/images/window.en.png)

*The Ogma window, with a sample flight.*

## What it can do

**Air traffic control**
- Start-up, taxi, takeoff, traffic pattern, visual arrival, instrument or radar-guided approach.
- “Line up and wait”, then takeoff clearance. Readbacks are checked, without needless replies.
- Read back your way: in any order, late, with "goodbye". ATC stays silent if it is right. After the landing, it gives the exit taxiway and the ground frequency.
- ATC compares each value you read back: heading, side of the turn, altitude or level, QNH, frequency, code and holding point. It says the wrong one again until it is right.
- Runway wrongly reported as occupied? Answer “runway is clear” and ATC gives it to you.
- Answers your questions: QNH, runway in use, wind, weather, transition level, a station's frequency.
- Thirty requests taken from the documentation of IVAO France: TACAN, VOR or RNAV approaches, circling, direct route, weather avoidance, special VFR, formation departures, alpha scramble, airfield colour.
- Understanding tried on 2,800 real radio messages, from the United States, Europe and Australia: everyday wordings work.
- Pressure in your aircraft's unit, transition altitude and level based on the airfield and the QNH of the day.
- Recognises the mission's map, even when an airfield exists on two maps (Syria and Sinai, Normandy and The Channel).
- Runway chosen from the wind, ATIS, mission weather, flight plan.
- Separation from the aircraft the server lets you see. If it hides them, Ogma guides you as if you were alone.
- An indicator says what ATC sees on a multiplayer server: every aircraft, only you, you and your friends, or nobody. One colour and one verdict for each case.
- Frequencies read from the cockpit: each position only hears its own. Frequency and transponder code changes along the way.
- Civil and military control depending on the theatre. Military controllers can give you one of your preset channels (“push channel 5”).
- Change of zone announced before you leave it, with the next station and its frequency.
- Flight information service (FIS): no orders, other aircraft announced only if they are in the way, or when you ask.
- Military self-announce frequency for each country, between pilots, without a controller.
- List of the frequencies of the whole map: civil and military controls, flight information and self-announce of each country.
- Zone editor on a map: name, frequencies, altitudes, and civil, military, flight information or no-fly.
- Departure and arrival slots when several players use the same airfield.
- Multicrew: players in the same aircraft form a single flight, and each can talk to ATC. In Shared and Friends only modes.

**Military missions**
- AWACS, with the callsign used in the mission: picture, guided intercept, missions over the radio.
- Restricted areas and ranges read from the DCS mission, by their name.
- JTAC, scored bombing range, air refuelling, coordinated strikes, scramble and rescue.
- Carrier: departure, Case I, II and III, landing grades.
- AI aircraft held when they are in your way, AI escort, missile trainer. Only if the game is hosted on the PC of a player who has Ogma.
- Campaign: a chain of missions, alone or with others. The result of one changes the next.

**Learning**
- Mission creator: map, aircraft, weather, AI traffic, opponents, AWACS, tanker, carrier, range. You choose, Ogma writes the .miz file. Every map except Iraq.
- Real current weather in a mission, in one click, from Open-Meteo. Free, no account.
- Mission to host on a private server, alone or up to eight, with one aircraft per player. Optional continuous AI traffic: endless departures and arrivals.
- “Phraseology training”: a virtual aircraft, without starting DCS, and nine graded exercises.
- School mode, which prompts your next phrase. Each message is graded, with a debriefing and charts.
- Built-in guide, with every phrase to listen to.
- “Ogma, note that”: report a fault by voice, in flight. A single-file report, without personal data, to send if you wish.
- Your DCS flights are replayed by each new version, to spot anything that gets worse.
- Logbook and VFR, IFR, carrier and refueling qualifications, from your flights in DCS.
- It learns: a phrase that was misunderstood and then said another way is remembered. A shared list, re-read every day from GitHub, benefits everyone. You can suggest your phrases: you check the text and publish it yourself.

**Comfort**
- First-launch assistant with a radio check. “Why ATC does not answer”: the most likely cause and its fix.
- AI aircraft talk to ATC on the right frequency, according to what they are really doing, alone or with others.
- Optional in-flight surprises: aircraft in distress, blocked runway, closed field.
- Squadron page: everyone's qualifications and progress, without account or server.
- Window and guide in five languages, chosen at the top of the window. Translations were made by an AI and have not been proofread by native speakers.
- Subtitles in DCS and requests through the game chat.
- Ogma window inside DCS, closed at launch, opened with a shortcut: last message, what to say, frequencies, request buttons. No file in the DCS folder is changed.
- Radio keys taken from SRS, or a joystick button.
- On the home page, the frequencies, runways and beacons of any airfield, the departure one or the nearest. The window in DCS follows this choice.
- Kneeboard pages: one per chosen airfield, written in one go and deleted with one click.
- Copilot, voice checklists, display on a phone or tablet.
- After each update, a page presents what is new. The version is shown at the top of the window.
- “Controller” page, so that a person can hold a position themselves.

**Theatres:** Caucasus, Syria, Persian Gulf, Nevada, Sinai, Kola, Afghanistan, Iraq, Germany, South Atlantic, Normandy and The Channel. 473 airfields. Detailed taxi routes, with taxiways and runway crossings, exist for the Caucasus and for 211 airfields in Syria, Germany, Kola and the Persian Gulf. At 73 others (Nevada, Sinai, Iraq, Afghanistan, South Atlantic, Syria), the taxiways are the real-world ones from OpenStreetMap: a name may differ from the signs in DCS.

## Which mode to choose

| Mode | Where | Who hears ATC |
| --- | --- | --- |
| **Solo** | Anywhere, even on a public server | Only you |
| **Friends only** | On someone else's server | Those who have Ogma and your code. The most recent Ogma controls |
| **Shared** | On your private server, with [SRS](https://github.com/ciribob/DCS-SimpleRadioStandalone) | Every player tuned to ATC. One Ogma is enough |

Only use Shared mode if the server's host agrees.

## What you download

- **`Ogma.exe`**: the whole program, in a single file of about 17 MB.
- **Voices and speech recognition**: about 600 MB, downloaded once from Ogma. After that, everything works offline.
- **The source code**: in this repository, for those who want to read or build it. You do not need it to fly.

## Installing

1. [Download `Ogma.exe`](https://github.com/Complexfr/Ogma---DCS-World-ATC/raw/telechargement/Ogma.exe) and put it in a folder of your own.
2. Run it. Windows may show a warning because the program is not signed: “More info”, then “Run anyway”.
3. Click **Download the voices**.
4. Click **Install the link**, then restart DCS.
5. In flight, tune an ATC frequency, hold your radio key and talk: “Batumi Ground, Colt 1-1, request taxi”.

You need a microphone. SRS is only required for the Friends only and Shared modes.

Ogma looks for new versions by itself: click “Install and restart Ogma” at the top right. Before version 0.34.4, or if that fails, close Ogma and replace `Ogma.exe` with [the latest version](../../raw/telechargement/Ogma.exe). Your settings are kept.

## Where testing stands

Ogma is young. Here is what has really been checked:

- **In flight in DCS**: the link, reading the radios, ATIS, wind and frequency changes, in the F/A-18C over the Caucasus with version 0.19.0. Mission weather, presets and exchanges with ground, tower, approach and military control, in the F-16C at Senaki with 0.32.0. Version 0.33.0 fixes the faults found during that flight.
- **With friends, in DCS**: contact with ground and tower, three Su-25s at Ramat David (Syria). Version 0.34.3 fixes the faults found during that flight; it has not flown yet.
- **On a real SRS server, outside DCS**: control shared between three Ogmas, and Friends only mode.
- **Only through automated tests and the built-in simulator**: everything else, including transition, the carrier, AI aircraft, presets and missions.

Something not working? Report it in [Issues](../../issues), with the aircraft, the theatre and the phrase you said.

## What Ogma changes on your PC

- Nothing in the DCS installation folder.
- In `Saved Games\DCS`: a script in `Scripts\Ogma`, another in `Scripts\Hooks`, a line at the end of `Export.lua`, and the kneeboard pages you ask for. The uninstall button removes them.
- Your settings, the voices and the logs: `%LOCALAPPDATA%\Ogma`.

Your microphone is only listened to while you hold your radio key. The sound never leaves your PC, except in Shared mode, where you talk through SRS. With friends, the text of your messages and your position go through the SRS server, encrypted. If you turn on the AI help (experimental, off by default), the text of the messages ATC is not sure it understood goes to the service you chose, or to a model on your PC. With VAIVOX, VAIVOX handles the microphone, and sends the text of what you say to ATC to its own AI if you set one up there: see its own documentation.

## Building

Go 1.27 or later, from any system:

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o Ogma.exe .
go run ./tools/check test
```

`go run ./tools/check all` runs every check, as CI does. Contributing, by hand or with a coding agent: see [AGENTS.md](AGENTS.md).

## License

Copyright (C) 2026 Complexfr and contributors. Ogma is free software, under the [GNU General Public License, version 3](LICENSE) or, at your option, any later version. It comes with no warranty. Third-party data and components keep their own licenses.

## Components

See [assets/licenses.txt](assets/licenses.txt). Taxi layouts: facts taken from [DCS Aerodrome Charts](https://github.com/sivar2311/DCS-Aerodrome-Charts) by sivar2311, CC BY 4.0. Other taxiways: © [OpenStreetMap](https://www.openstreetmap.org/copyright) contributors, via Overture Maps, ODbL 1.0. Ogma is not affiliated with Eagle Dynamics or SRS. DCS World is a trademark of Eagle Dynamics.
