# Working on Ogma

Ogma is a voice air traffic controller for DCS World: one Go program, no server, Windows for
players, Linux for the tests. This file is the single source of instructions for coding agents,
whatever the tool (Claude Code, Codex, T3 Code, Gemini, Cursor, Copilot...). People can use it too.

## Check your work

One command, the same as CI, on any system with Go 1.27:

```
go run ./tools/check          # formatting, go.mod, vet, Windows build, layers, repository rules (under a minute)
go run ./tools/check test     # full test suite, in parallel shards
go run ./tools/check race     # race detector, without the long flights
go run ./tools/check fuzz     # random data sent to what reads the network, 20 s per target
go run ./tools/airfields      # the airfields and their charts (part of check)
go test -run '^TestName$' ./internal/domain/atc   # one test
```

- Before you call a change done: `check`, then `check test`. Add `check race` if you touched a
  goroutine, `a.Mu`, SRS or HTTP, and `check fuzz` if you touched what reads a network message.
- `check test` gives the share of the code the tests run. CI refuses less than `minCover`
  (`tools/check/main.go`): raise it when the tests improve, never lower it to pass.
- The Lua tests need `lua5.1` and `lua-socket`. Without them, or without voice models or an SRS
  server, tests are skipped, not passed: say which ones.
- Close Ogma first: the tests use its UDP ports. On Windows, a test may open a firewall prompt.
- No test runs DCS. Never write that something works in DCS unless a person flew it.

## Rules

- **English everywhere**: code, comments, file names, commits, pull requests. Exceptions: radio
  French under test, the French files (`*.fr.md`, `assets/french*.txt`), and the window texts, whose
  source is French (see the `translations` skill).
- **Keep old installs working.** Do not rename or remove without a fallback:
  - `assets/phrases.json` and `assets/paquets.json`: installed copies download them from `main`.
  - the `telechargement` branch: the updater reads it.
  - files of the data folder: read them through `store.DataPath`, delete them with
    `store.Remove` (an old copy would come back), rename them in `store/migrate.go`.
  - JSON keys, command-line flags, `/api/...` routes, SRS message formats.
- **One class per file**: a file has at most one type with methods, and the file that declares it has its
  name in lower case (`Voices` in `voices.go`, then `_windows` or `_other` if needed). More files may hold the
  rest of its methods, and its small data types may stay beside it. `check` refuses the others.
- **Short functions**: 15 paths at most (each `if`, `case`, loop, `&&` and `||` adds one). Older ones
  are listed in `tools/check/complex.txt`, with a number that may only go down: split one when you
  change it. In a pull request, CI compares the list with the target branch and refuses a new line or a
  bigger number; a function that moves to another package keeps its line.
- **No value in the code**: distances, delays and limits are in `assets/config/rules.ini`, with their unit and what
  they are for; the code reads `config.Spacing.Close`. What depends on an aircraft is in `aircraft.ini`, on a map or
  a country in `theatres.ini`. Never test a name (`if typ == "MiG-29G"`, `if land == "Nevada"`): add a line that
  says what is different, and test that. A sentence that says a distance gets it from the settings too. Ogma
  refuses to start, and the tests fail, if a line is missing, unknown or has the wrong unit. `check` refuses the
  multiplications (`5*geo.Nm`, `20*time.Second`) and the tests on names. Only the scripted flights of `domain/sim`
  and the tests may write values.
- **Lock**: `a.Mu` (`core.State`) protects `App` and `Engine`. Comments say "lock held" when the caller must hold
  it. Use `a.Under(func() {...})` or `core.Locked(a.State, func() T {...})`, never a `Lock` without its `defer`:
  net/http recovers panics, and a kept lock freezes the program. `check` refuses it, but does not see data used
  without the lock: `check race` does. No network or disk wait under it
  (saving or deleting small files still does: do not add others). See `docs/adr/0004`.
- **Background work** starts with `a.Life.Go`, waits with `a.Life.Pause` or `a.Life.Every`, never with a
  bare `go` or `time.Sleep` (`check` refuses them, see `docs/adr/0005`): closing Ogma stops it and waits for it,
  two seconds at most (`close`, in `app/running.go`). What opens a port, a file or a connection is closed there too, and must check that Ogma
  is not already closing: `a.Life.Go` returns false then. The port of the window is freed last, because an
  updated Ogma starts as soon as it is free. Tests never use the real microphone or keyboard: they set
  `Voices.Open`, `Pressed` and `Scan` (only `TestWindowsAudio` does, if `OGMA_WIN` is set).
- **Fixed ports**: a test that listens on 47811 or 47813, or starts a whole Ogma (`runApp`), goes in the
  `ports` list of `tools/check/main.go`.
- **Privacy**: the microphone never leaves the PC. One thing may go to a service on the internet, if the player turned
  the AI help on: the text of a message whose request is not sure (`docs/adr/0012`). Add nothing to `AidQuestion` without
  changing what the window, the guide and the README say. Reports go through `scrubber`. Log lines reach a
  report only if their prefix is in `logKept` (`app/reports`): change both together.
- **Safety in DCS**: scripts talk to 127.0.0.1 only and change nothing in the mission unless the
  player ticked the option.
- Do not touch `CHANGELOG.md`, `CHANGELOG.fr.md`, `release.yml` or `version` unless you are preparing
  a release: a push to `main` that changes them publishes one.
- Never commit secrets, `Ogma.exe`, recordings or personal data. Do not push to `main`.
- Smallest change that solves the problem; a bug fix comes with a test that fails without it.
- No new dependency without a reason in the pull request, a compatible licence (GPL-3.0-or-later)
  and a line in `assets/licenses.txt`.
- **Shared state**: these defects came back several times, and tests now refuse them. A position kept in the
  engine is converted in `State.Rebase` only, or is a `geo.LatLon` (`docs/adr/0006`). A new field of `Pilot` says
  what becomes of it when the airfield changes (`0007`). An engine is made by `atc.Open`, its settings are in
  `desk.Options` (`0008`). A new request starts in `phrase.Intents` (`0009`), a new DCS message with its
  `dcs.Kind` (`0010`).

## Architecture

The decisions, with their diagrams, their reasons and what guards them, are in `docs/adr` (start with its
`README.md`). Change the record with the code.

Ports and adapters: the domain decides, the adapters talk to the outside, the application connects
them. Dependencies only point inwards.

```
main.go ──> internal/app ──> internal/adapter/* ──> internal/domain/* ──> internal/config ──> assets
                  └───────────────────────────────────────┘
```

- **`internal/domain`** has the rules. No disk, network, window, or third-party module: it asks
  through a port. Ports: `desk.Ports` (what the controller says and orders, and the time) and
  `port.Storage` (one saved document).
- **`internal/adapter`** has one package per outside system. An adapter may use the domain and other
  adapters, never `internal/app`.
- **`internal/app`** assembles the program (`App`, in `app.go`), with its commands and its HTTP routes. Each
  part is a component in a sub-package. It reaches the voice and the microphone through interfaces
  (`core/state.go`; `ports.go` checks that the adapters fit).
- **`internal/config`** reads the settings of `assets/config`, once, at start-up. Every layer may use it.
- **`internal/testkit`** is for tests only: `simkit` flies the simulator, `testkit` has the fake SRS
  server and `Path`, which finds a file of the repository.
- `go run ./tools/check` refuses an import that goes the wrong way, in every file except tests, whatever
  its build tags; the domain may only import the standard packages listed there. The compiler refuses cycles.
- **Components** share one way to work, in the engine (`domain/atc`) and in the application
  (`internal/app`): the shared data is in one structure (`desk.State`, `core.State`), each component
  embeds the base (`desk.Desk`, `core.Base`) and has a field for each component it uses, and one
  function connects them all (`wire`). A component only uses lower ones, so the compiler refuses
  cycles; what must go up goes through a function field, set in `emptyApp`.
  - engine, from the lowest: `model` (data), `desk` (shared state, radio), `flightdata`, `tower`, `civil`,
    `carrier`, `coach`, `tactical`, `ambiance`, then `atc`, which hears and answers.
  - application, from the lowest: `core` (state, settings, lock, `Life`), `logs`, `cockpit`, `party`, `multi`, `radio`,
    `play`, `voices`, `web`, `reports`, `update`, `link`, then `app`.
- Domain packages, from the lowest: `aircraft`, `station`, `geo`, `phrase`, `traffic`, `french`, `nlu`, `atc`,
  `sim`, `analysis`. A function goes in the lowest package that has all it needs.
- Export a name only if another package uses it. A field exported in a structure sent as JSON needs
  a tag: `json:"-"` if the page or the file must not see it.
- Many tests of `atc` are in the external package `atc_test`, because they fly the simulator.

## Where things are

| Area | Place |
|---|---|
| Version, embedded changelog | `main.go`: must stay at the root |
| Embedded files | `assets/`: must stay there, installed copies download two of them |
| Distances, delays, limits, ports | `assets/config/rules.ini`, `config/values.go` |
| What each aircraft can do | `assets/config/aircraft.ini`, `domain/aircraft` |
| Maps, countries and their practices | `assets/config/theatres.ini`, `domain/geo/theatre.go`, `zone.go` |
| Startup, closing | `app/main.go`, `app/running.go` |
| HTTP on 47810, commands of the window | `app/routes.go`, `app/command.go`; settings: `core/state.go`, `app/play/settings.go` |
| ATC engine | `domain/atc`: what it hears (`hear.go`, `message.go`), answers (`act*.go`) and watches (`watch.go`); `domain/sim` |
| Phases, clearances, separation, taxi | `domain/atc/tower` |
| Understanding the pilot | `domain/nlu`: `rules.go` (phrases), `nlu.go`, `side.go`, `lessons.go`; `domain/french/frenchin.go` |
| Yes, no, and the guard before a request is carried out | `domain/atc/confirm.go`, `domain/nlu/weighing.go`, `common.go`; measured by `tools/weigh` |
| Request not sure: a model proposes, the pilot confirms | `domain/atc/doubt.go`, `domain/nlu/doubt.go`, `app/radio/aid.go`, `adapter/llm`; measured by `tools/doubt` |
| Bridge with VAIVOX | `domain/atc/concerns.go`, `app/voices/bridge.go`, `radiolog.go`, `core/lease.go`, `app/bridgeroutes.go` |
| What the model of VAIVOX has read | `domain/atc/classify.go` (what it may answer), `reading.go` (what ATC does with it) |
| What ATC says, in French | `domain/french`, `assets/french*.txt`; spoken by `adapter/voice/frenchvoice.go` |
| IFR, en-route, flight plans | `domain/atc/civil`, `domain/atc/flightdata` |
| Who is in charge of an aircraft in flight, change of zone; flight information | `domain/atc/desk/airspace.go`; `civil/information.go` |
| Zones drawn by the player | `domain/geo/sector.go`, `app/cockpit/airspaces.go`, `assets/airspaces.html`; map background: `tools/basemap` |
| Weather, ATIS, frequencies, radio range | `domain/atc/desk` |
| Airfields, taxiways, terrain | `assets/airfields.json`, `assets/taxiways*.json.gz`, `domain/geo`; checked by `tools/airfields` |
| Military: AWACS, range, strike; carrier | `domain/atc/tactical`; `domain/atc/carrier` |
| Instructor, life on the radio | `domain/atc/coach`; `domain/atc/ambiance` |
| DCS link (UDP 47811 in, 47812 out) | `adapter/dcs` (messages: `exportmsg.go`), `app/link`, `app/web/panel.go`, `core/subtitles.go`, `assets/Ogma*.lua` |
| Voice: recognition, synthesis | `adapter/voice`; microphone and radio keys: `app/voices` |
| Windows: sound, keys, joysticks, tray | `adapter/desktop`, `app/tray_windows.go`; other systems: `sys_other.go`, `lib_unix.go` |
| Multiplayer through SRS | `adapter/srs`, `app/multi` |
| Missions, campaign, exercises | `adapter/mission`, `app/play` |
| Review of flights, logbook, recordings, defects | `domain/analysis`, `app/logs`, `app/radio/coach.go` |
| Reports, what is learned | `app/reports` |
| Phone page | `app/web/phone.go` |
| Data folder names, old and new | `adapter/store/migrate.go` |
| Pages | `assets/*.html`, translated by `core/language.go` and `assets/i18n.js` |

Except `main.go`, `assets/` and `tools/`, places are under `internal/`; `core` is `internal/app/core`.

## Skills

Step-by-step guides for recurring tasks. Read the file when the task matches:

- `.agents/skills/verify/SKILL.md`: check a change and report honestly.
- `.agents/skills/translations/SKILL.md`: add or change a text of the window.
- `.agents/skills/airfields/SKILL.md`: correct, add or update an airfield; sources of the data.
- `.agents/skills/dcs-link/SKILL.md`: change the exchange with DCS (Lua and UDP).
- `.agents/skills/release/SKILL.md`: prepare a version.

`.agents/skills` is the source. `.claude/skills` only points to it: after a change, run
`go run ./tools/check sync`.
