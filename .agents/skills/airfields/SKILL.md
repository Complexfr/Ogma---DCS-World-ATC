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
names the runway only ("holding point runway 27"): this is wanted, never invent a taxiway. A route that goes
onto another runway, even to leave it on the same side, needs a clearance: see `Crossed`.

## Sources, the best first

1. **DCS, measured**: `tools/airfields/survey.lua`, run in a mission. Thresholds, altitude, parking.
2. **DCS, its text files**: `Mods/terrains/<map>/radio.lua` and `beacons.lua`. Frequencies, ILS, beacons. A
   localizer is on the axis of its runway, so it also checks the axis, but not where the runway ends. A band
   that is missing there is chosen by DCS: read it in the mission editor. A tower whose name in DCS is not that
   of Ogma is listed in `codes`, in `tools/airfields/tower.go`.
3. **DCS Aerodrome Charts** by sivar2311 (CC BY 4.0): thresholds, taxiways, signs.
4. **OurAirports** (public domain), **OpenStreetMap** (ODbL, only in `taxiways-osm.json.gz`), **GeoNames**
   (CC BY 4.0, reporting points): the real world, often a few dozen metres, or a runway name, away from DCS.

DCS wins over the real world. Never copy a file, an image or a text of Eagle Dynamics: facts only. Never fill
a field from memory: leave it out. A new source needs a compatible licence and a line in `assets/licenses.txt`.

## Correct, update or add an airfield

Look first: `go run ./tools/airfields show "Syrie|Hama"`. The commands are the same on Windows and Linux. Names are
those of `airfields.json`: the map in French, a bar, the airfield.

**After an update of DCS**: `go run ./tools/airfields audit` (`-dcs <folder>` if DCS is not found). It compares only
the maps installed on this computer, and names the others. Then treat each difference as below.

**A wrong frequency, ILS or beacon**: correct `f` (VHF), `u` (UHF), `l` (FM), `il` or `na` in the line of the
airfield. `audit -write` copies the ILS of DCS, and the beacons that are missing; a beacon that is wrong is
corrected by hand. It copies even if it then lists other differences: read `git diff`. Go to "Finish".

**A missing or wrong runway**:

1. Measure it. **Ask a person**: only they can run DCS. The steps are at the top of `tools/airfields/survey.lua`.
   Then `go run ./tools/airfields survey <dcs.log>` lists what differs. If it says "incomplete survey", measure again.
2. The main runway is `a`, `b` (latitude, longitude of the thresholds) and `r` (their names). Each other one goes in
   `st`: `"st":[[33.84,35.48,33.82,35.49,"16","34"]]` is the threshold of 16, that of 34, and the two names.
3. Its taxiways: see below. Go to "Finish".

**A new airfield**:

1. Measure the map, as above: `survey` writes the line of each airfield that is missing.
2. Put it in `airfields.json` at its place: maps together, names sorted. Check the name that pilots say, the side of
   the pattern (`s`), its altitude (`c`) and the frequencies. What you do not know is left out. Look at the
   parking (`k`) on a map: planes must be able to stand there.
3. Country: `fields` in `theatres.ini`, or it falls in the last country of the map.
4. `go run ./tools/airfields audit -write` for its ILS and beacons, then the taxiways. Go to "Finish".

**Taxiways**: `go run ./tools/airfields chart "Syrie|Hama" -o f.json` writes the chart in a file, or an empty one if
there is none. Edit it, then `go run ./tools/airfields chart -put f.json` (`-osm` if it comes from OpenStreetMap).
Look at the routes with `show`. The example below only shows the format, do not copy it in place of
a real chart: taxiway A goes 300 m to the east, and its sign is at the end.

```json
{"m":"Syrie","n":"Hama","o":[35.118,36.711],"p":[0,100,300,100],"v":["","A"],"e":[0,1,1],"h":[["A",300,100,"27"]]}
```

`p` has the points: x, y, x, y... in metres around `o`, x to the east, y to the north. `v` has the names, the first
one empty. `e` has the segments, by three: first point, second point, name, counted from 0. `h` has the signs of the
holding points: name, x, y, runway ("" if the sign does not say it).

**Finish**, always:

1. `go run ./tools/airfields format`, then `go run ./tools/airfields`. Fix what it finds. Accept a finding in
   `known.txt` only with a reason that somebody can check; "to check with a survey" is honest, silence is not.
2. `go run ./tools/airfields score -write`, and read `git diff tools/airfields/score.txt`.
3. `go run ./tools/check`, then `check test`: simulated flights use every airfield.

A new **map** also needs its section in `theatres.ini` and its relief. No tool makes `relief.json` yet: without
relief, Ogma gives no radar vectors there.

## Is it good?

The pull request answers these, with the numbers:

- `go run ./tools/airfields` and `audit` say "all good" and "nothing new"; which maps were not compared.
- `survey`: runways compared, median and worst distance, for the axis (25 m at most) and the ends (200 m).
- `score.txt`: no number gets worse without a reason.
- The source of each new value, and the version of DCS.
- Who flew it: taxi, crossing, take-off, landing, parking. If nobody did, write "not tried in DCS".
