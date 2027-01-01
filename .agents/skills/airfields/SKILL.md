---
name: airfields
description: How Ogma knows the airfields, runways, frequencies, ILS, beacons, taxiways and local procedures, where each fact comes from, and how to correct, add or update an airfield or a map. Use when editing assets/airfields.json, assets/taxiways*.json.gz, assets/procedures.txt or theatres.ini, or the code of internal/domain/geo.
---

# Airfields

Ogma has its own data, embedded in the program: it does not read the airfields from DCS during a
flight. DCS only gives the map, the weather and the positions. So an error in these files is an error
on the radio, and a runway that is missing is a runway crossed without clearance.

## What is where

| Fact | File | Code |
|---|---|---|
| Runways, frequencies, ILS, beacons, points, parking | `assets/airfields.json`, one airfield per line; each field is described in `internal/domain/geo/row.go` | `geo/row.go` reads, `geo/fields.go` builds `geo.Fields` |
| Taxiways and holding points surveyed in DCS | `assets/taxiways.json.gz` | `geo/chart.go`, `geo/taxiways.go` |
| The same from OpenStreetMap, used if there is no survey | `assets/taxiways-osm.json.gz` | the same |
| Countries, transition altitudes, name of the map in DCS | `assets/config/theatres.ini` | `geo/theatre.go`, `geo/zone.go` |
| Named departures and recoveries; a player may add a file | `assets/procedures.txt` | `nlu/localreader.go`: a wrong line is refused and logged |
| Relief: transition altitude, radar vectors | `assets/relief.json` | `geo/relief.go` |
| Findings accepted, each with its reason | `tools/airfields/known.txt` | `tools/airfields` |
| What Ogma knows on each map, in numbers | `tools/airfields/score.txt` | `tools/airfields` |

On the ground: `geo/taxi.go` finds the route, `atc/tower/ground.go` and `taxi.go` say it and follow it,
`atc/tower/taxiways.go` clears the crossings. Ground, Approach and ATIS frequencies are not data: they are
computed from the tower (`[radio]` in `rules.ini`). Without a chart, or if the route is doubtful, ATC
names the runway only ("holding point runway 27"): this is wanted, never invent a taxiway.

## Sources, the best first

1. **DCS, measured**: `tools/airfields/survey.lua`, run in a mission. Thresholds, altitude, parking.
2. **DCS, its text files**: `Mods/terrains/<map>/radio.lua` and `beacons.lua`. Frequencies, ILS, beacons. A
   localizer is on the axis of its runway, so it also proves the thresholds. A band that is missing there is
   chosen by DCS: read it in the mission editor.
3. **DCS Aerodrome Charts** by sivar2311 (CC BY 4.0): thresholds, taxiways, signs.
4. **OurAirports** (public domain), **OpenStreetMap** (ODbL, only in `taxiways-osm.json.gz`), **GeoNames**
   (CC BY 4.0, reporting points): the real world, often a few dozen metres, or a runway name, away from DCS.

DCS wins over the real world. Never copy a file, an image or a text of Eagle Dynamics: facts only. Never fill
a field from memory: leave it out. A new source needs a compatible licence and a line in `assets/licenses.txt`.

## Correct, update or add an airfield

1. Look: `go run ./tools/airfields show "Syrie|Hama"`. For an update of DCS: `go run ./tools/airfields audit`
   (`-dcs <folder>` if it is not found). It compares only the maps installed on this computer, and names the others.
2. Measure, if a runway changes or an airfield is new. **Ask a person**: only they can run DCS. The steps are at
   the top of `survey.lua`. Then `go run ./tools/airfields survey <dcs.log>`: it lists what differs, and writes the
   line of each airfield that is missing.
3. Edit the line in `airfields.json`, at its place: maps together, names sorted. In a draft, check the name that
   pilots say, the side of the pattern, and the frequencies. Another runway goes in `st`. Country: `fields` in
   `theatres.ini`, or it falls in the last country of the map.
4. `go run ./tools/airfields format`, then `audit -write` to copy the ILS and the beacons of DCS.
5. Taxiways: `chart "Map|Name" > f.json`, edit, `chart -put f.json` (`-osm` if it comes from OpenStreetMap). Metres
   around `o`, x to the east, y to the north. Look at the routes with `show`.
6. `go run ./tools/airfields`. Fix what it finds. Accept a finding in `known.txt` only with a reason that somebody
   can check; "to check with a survey" is honest, silence is not.
7. `go run ./tools/airfields score -write`, and read `git diff tools/airfields/score.txt`.
8. `go run ./tools/check`, then `check test`: simulated flights use every airfield.

A new **map** also needs its section in `theatres.ini` and its relief. No tool makes `relief.json` yet: without
relief, Ogma gives no radar vectors there.

## Is it good?

The pull request answers these, with the numbers:

- `go run ./tools/airfields` and `audit` say "all good" and "nothing new"; which maps were not compared.
- `survey`: runways compared, median and worst distance, for the axis (25 m at most) and the ends (200 m).
- `score.txt`: no number gets worse without a reason.
- The source of each new value, and the version of DCS.
- Who flew it: taxi, crossing, take-off, landing, parking. If nobody did, write "not tried in DCS".
