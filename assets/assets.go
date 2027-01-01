// Package assets embeds the files shipped inside Ogma. It must stay in this folder:
// installed versions download two of these files from here.
package assets

import (
	"embed"
)

//go:embed campaign.html
var Campaign []byte

//go:embed airspaces.html
var AirspacesPage []byte

// Coasts, borders, roads and towns around the airfields, from Natural Earth (public domain);
// made by tools/basemap.
//
//go:embed basemap.json.gz
var Basemap []byte

//go:embed control.html
var Control []byte

//go:embed checklists.txt
var Checklists string

//go:embed plan.html
var Plan []byte

// Rules are the distances, delays and limits of the program, read by internal/config.
//
//go:embed config/rules.ini
var Rules string

// What Ogma knows about each aircraft.
//
//go:embed config/aircraft.ini
var Aircraft string

// The maps of DCS and their countries.
//
//go:embed config/theatres.ini
var Theatres string

//go:embed french.txt
var French string

//go:embed french-tactical.txt
var FrenchTactical string

// Airfields taken from the charts published for DCS: facts only (coordinates,
// frequencies, names), checked against DCS positions.
//
//go:embed airfields.json
var Airfields []byte

//go:embed i18n/*.txt
var I18n embed.FS

//go:embed i18n.js
var I18nJS string

//go:embed phrases.json
var Phrases []byte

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

//go:embed OgmaTraffic.lua
var TrafficLua string

//go:embed mission-builder.html
var MissionBuilder []byte

// DCS numbers (airfields, parking spots, aircraft, clouds), collected with pydcs.
//
//go:embed missions.json.gz
var Missions []byte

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

//go:embed phone.html
var Phone []byte

//go:embed cmudict.gz
var CMUDict []byte

// Terrain relief of the theatres: highest point of each 0.05 degree cell, rounded
// up in 40 m steps. Taken from the public "Terrain Tiles" data: DCS may differ
// from it, hence the margins.
//
//go:embed relief.json
var Relief []byte

//go:embed share.html
var Share []byte

//go:embed OgmaExport.lua
var ExportLua []byte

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
