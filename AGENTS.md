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
go test -run '^TestName$' ./internal/domain/atc   # one test
```

- Before you call a change done: `check`, then `check test`. Add `check race` if you touched a
  goroutine, `a.mu`, SRS or HTTP.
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
- **Lock**: `a.mu` (`internal/app`) protects `App` and `Engine`. Comments say "lock held" when the caller must hold
  it. Use `a.under(func() {...})` or `locked(a, func() T {...})`, never a bare `Lock` without `defer`:
  net/http recovers panics, and a kept lock freezes the program. No network or disk wait under it
  (saving or deleting small files still does: do not add others).
- **Privacy**: the microphone never leaves the PC. Reports go through `scrubber`. Log lines reach a
  report only if their prefix is in `logKept` (`report.go`): change both together.
- **Safety in DCS**: scripts talk to 127.0.0.1 only and change nothing in the mission unless the
  player ticked the option.
- Do not touch `CHANGELOG.md`, `CHANGELOG.fr.md`, `release.yml` or `version` unless you are preparing
  a release: a push to `main` that changes them publishes one.
- Never commit secrets, `Ogma.exe`, recordings or personal data. Do not push to `main`.
- Smallest change that solves the problem; a bug fix comes with a test that fails without it.
- No new dependency without a reason in the pull request, a compatible licence (GPL-3.0-or-later)
  and a line in `assets/licenses.txt`.

## Architecture

Ports and adapters: the domain decides, the adapters talk to the outside, the application connects
them. Dependencies only point inwards.

```
main.go ──> internal/app ──> internal/adapter/* ──> internal/domain/* ──> assets
                  └───────────────────────────────────────┘
```

- **`internal/domain`** has the rules. No disk, network, window, or third-party module: it asks
  through a port. Ports: `atc.Ports` (what the controller says and orders, and the time) and
  `port.Storage` (one saved document).
- **`internal/adapter`** has one package per outside system. An adapter may use the domain and other
  adapters, never `internal/app`.
- **`internal/app`** holds the state (`App`), the lock, the HTTP pages and the commands. It reaches
  the voice and the microphone through the interfaces of `ports.go`.
- **`internal/testkit`** is for tests only: `simkit` flies the simulator, `testkit` has the fake SRS
  server and `Path`, which finds a file of the repository.
- `go run ./tools/check` refuses an import that goes the wrong way, in every file except tests, whatever
  its build tags; the domain may only import the standard packages listed there. The compiler refuses cycles.
- Domain packages, from the lowest: `station`, `geo`, `phrase`, `traffic`, `french`, `nlu`, `atc`,
  `sim`, `analysis`. A function goes in the lowest package that has all it needs.
- Export a name only if another package uses it. A field exported in a structure sent as JSON needs
  a tag: `json:"-"` if the page or the file must not see it.
- Many tests of `atc` are in the external package `atc_test`, because they fly the simulator.

## Where things are

| Area | Place |
|---|---|
| Version, embedded changelog | `main.go`: must stay at the root |
| Embedded files | `assets/`: must stay there, installed copies download two of them |
| Startup, HTTP on 47810, settings, commands | `internal/app/main.go` |
| ATC engine: phases, clearances, separation | `domain/atc`: `atc.go`, `ops.go`, `flight.go`, `sams.go`; `domain/sim` |
| Understanding the pilot | `domain/nlu`: `nlu.go`, `side.go`, `learn.go`; `domain/french/frenchin.go` |
| What ATC says, in French | `domain/french`, `assets/french*.txt`; spoken by `adapter/voice/frenchvoice.go` |
| IFR, en-route, weather, ATIS | `domain/atc`: `ifr.go`, `regime.go`, `transition.go`, `weather.go`, `atis.go` |
| Airfields, taxi routes, terrain | `domain/geo`; what ATC does with them: `domain/atc/taxi.go`, `relief.go` |
| Military: AWACS, carrier, range, strike | `domain/atc`: `awacs.go`, `intercept.go`, `carrier.go`, `lso.go`, `score.go`, `raid.go` |
| DCS link (UDP 47811 in, 47812 out) | `adapter/dcs`, `app/overlay.go`, `app/panel.go`, `assets/Ogma*.lua` |
| Voice: recognition, synthesis | `adapter/voice` |
| Windows: sound, keys, joysticks, tray | `adapter/desktop`; other systems: `sys_other.go`, `lib_unix.go` |
| Multiplayer through SRS | `adapter/srs`, `app/shared.go`, `app/group.go`, `app/link.go` |
| Missions and campaign | `adapter/mission`, `app/campaign.go` |
| Review of flights, logbook | `domain/analysis`, `app/debrief.go`, `app/coach.go` |
| Reports, recordings, crashes | `app`: `defect.go`, `report.go`, `recording.go`, `crash.go` |
| Data folder names, old and new | `adapter/store/migrate.go` |
| Pages | `assets/*.html`, translated by `app/i18n.go` and `assets/i18n.js` |

Except the first three lines, places are under `internal/`.

## Skills

Step-by-step guides for recurring tasks. Read the file when the task matches:

- `.agents/skills/verify/SKILL.md`: check a change and report honestly.
- `.agents/skills/translations/SKILL.md`: add or change a text of the window.
- `.agents/skills/dcs-link/SKILL.md`: change the exchange with DCS (Lua and UDP).
- `.agents/skills/release/SKILL.md`: prepare a version.

`.agents/skills` is the source. `.claude/skills` only points to it: after a change, run
`go run ./tools/check sync`.
