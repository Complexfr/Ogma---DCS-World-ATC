// Package assets embeds the files shipped inside Ogma. It must stay in this folder:
// installed versions download two of these files from here.
package assets

import (
	"embed"
)

// Campaign: missions that follow one another. The result of one changes the next:
// enemy strength, departure airfield, remaining aircraft, front line. Ogma writes
// each mission, watches the flight and suggests a result; the pilot confirms it.

//go:embed campaign.html
var Campaign []byte

// Controller screen: a person holds one or more positions, Ogma keeps the others.
// On a held position, Ogma no longer transmits: what it would have said becomes a
// suggestion, to say yourself on SRS or have Ogma say.

//go:embed control.html
var Control []byte

// ---- Checklists --------------------------------------------------------------------

//go:embed checklists.txt
var Checklists string

// Filed flight plans: filled in within Ogma, received as a file or a code, or sent
// by another Ogma through the SRS server.

//go:embed plan.html
var Plan []byte

// Optional French: airfield and en-route controllers speak French, and so do the
// AWACS, the JTAC, the carrier and the range, with NATO code words in English.

//go:embed french.txt
var French string

//go:embed french-tactical.txt
var FrenchTactical string

// Airfields taken from the charts published for DCS: facts only (coordinates,
// frequencies, names), checked against DCS positions.
//
//go:embed airfields.json
var Airfields []byte

// Language of the window, the guide and the notifications, English by default. The
// source texts are in French: assets/i18n/fr.txt lists them, one per line, and the
// other files give the translation on the same line. "%s" stands for a value. The
// ATC language is a separate setting (Config.Lang).

//go:embed i18n/*.txt
var I18n embed.FS

//go:embed i18n.js
var I18nJS string

//go:embed phrases.json
var Phrases []byte

// Local procedures: named visual departures and recoveries, specific to a base.

//go:embed procedures.txt
var Procedures string

//go:embed ui.html
var UI []byte

//go:embed radios.html
var Radios []byte

//go:embed guide.html
var Guide []byte

//go:embed codes.html
var Codes []byte

//go:embed calibration.html
var Calibration []byte

//go:embed logo.svg
var Logo []byte

//go:embed replay.html
var Replay []byte

//go:embed debrief.html
var Debrief []byte

//go:embed licenses.txt
var Licenses []byte

// Mission maker: a DCS .miz file built from the settings chosen on the /mission
// page. Nothing is read from the DCS folder.

//go:embed OgmaTraffic.lua
var TrafficLua string

//go:embed mission-builder.html
var MissionBuilder []byte

// DCS numbers (airfields, parking spots, aircraft, clouds), collected with pydcs.
//
//go:embed missions.json.gz
var Missions []byte

// Subtitles in DCS and the in-game chat: a script in Saved Games\Scripts\Hooks
// opens a window in the game. Nothing in the DCS folder.

//go:embed OgmaHook.lua
var HookLua []byte

//go:embed OgmaMission.lua
var MissionLua []byte

//go:embed OgmaSubtitles.dlg
var SubsDlg []byte

//go:embed OgmaPanel.lua
var PanelLua []byte

//go:embed OgmaPanel.dlg
var PanelDlg []byte

// Ogma on a phone or tablet on the same network. Off by default. The address
// contains a secret code; only private addresses are served, and the page can only
// read the state, write to ATC and follow a checklist.

//go:embed phone.html
var Phone []byte

// English text to IPA phonemes, from the CMU dictionary (BSD licence). Avoids
// eSpeak NG (GPL), which the application could not redistribute freely.

//go:embed cmudict.gz
var CMUDict []byte

// Terrain relief of the theatres: highest point of each 0.05 degree cell, rounded
// up in 40 m steps. Taken from the public "Terrain Tiles" data: DCS may differ
// from it, hence the margins.
//
//go:embed relief.json
var Relief []byte

// Sharing: the settings common to a squadron in a single file. Nothing personal
// goes into it: no callsign, name, keys, sound or password.

//go:embed share.html
var Share []byte

// ---- Export.lua -----------------------------------------------------------

//go:embed OgmaExport.lua
var ExportLua []byte

// Squadron: everyone's card (qualifications, scores, latest attempts) on a single
// page. No server or account: a card is a text to paste, or travels by itself with
// friends, if each one has chosen so.

//go:embed squad.html
var Squad []byte

// Taxi charts outside the Caucasus: DCS guide lines, signs and holding points,
// surveyed from sivar2311's maps (CC BY 4.0). Facts only: no drawing is reused.
//
//go:embed taxiways.json.gz
var Taxiways []byte

// Maps without a surveyed chart: taxiways from OpenStreetMap (ODbL licence), taken
// from Overture Maps and kept only where the DCS runway and parking spots fall in
// the same place. The file stays separate, under its own licence.
//
//go:embed taxiways-osm.json.gz
var TaxiwaysOSM []byte
