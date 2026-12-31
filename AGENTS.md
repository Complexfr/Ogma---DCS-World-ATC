# Working on Ogma

Ogma is a voice air traffic controller for DCS World: one Go program, no server, Windows for
players, Linux for the tests. This file is the single source of instructions for coding agents,
whatever the tool (Claude Code, Codex, T3 Code, Gemini, Cursor, Copilot...). People can use it too.

## Check your work

One command, the same as CI, on any system with Go 1.27:

```
go run ./tools/check          # formatting, go.mod, vet, Windows build, repository rules (under a minute)
go run ./tools/check test     # full test suite, in parallel shards
go run ./tools/check race     # race detector, without the long flights
go test -run '^TestName$' .   # one test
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
  - files of the data folder: read them through `dataPath`, rename them in `migrate.go`.
  - JSON keys, command-line flags, `/api/...` routes, SRS message formats.
- **Lock**: `a.mu` protects `App` and `Engine`. Comments say "lock held" when the caller must hold
  it. Use `a.under(func() {...})` or `locked(a, func() T {...})`, never a bare `Lock` without `defer`:
  net/http recovers panics, and a kept lock freezes the program. No network or disk wait under it.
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

## Where things are

Everything is in `package main`, at the root.

| Area | Files |
|---|---|
| Startup, HTTP on 47810, settings, commands | `main.go` |
| ATC engine: phases, clearances, separation | `atc.go`, `ops.go`, `control.go`, `sim.go`, `flight.go` |
| Understanding the pilot | `nlu.go`, `plaintalk.go`, `frenchin.go`, `learn.go` |
| What ATC says, in French | `french.go`, `frenchvoice.go`, `assets/french*.txt` |
| IFR, en-route, weather, ATIS | `ifr.go`, `regime.go`, `transition.go`, `weather.go`, `atis.go` |
| Airfields, taxi routes, terrain | `geo.go`, `taxi.go`, `taxiways.go`, `relief.go` |
| Military: AWACS, carrier, range, strike | `awacs.go`, `intercept.go`, `carrier.go`, `lso.go`, `score.go`, `raid.go` |
| DCS link (UDP 47811 in, 47812 out) | `sources.go`, `overlay.go`, `panel.go`, `assets/Ogma*.lua` |
| Voice: recognition, synthesis, sound | `sherpa.go`, `models.go`, `phonemes.go`, `sound.go`, `audio.go` |
| Multiplayer through SRS | `srs.go`, `srsnet.go`, `shared.go`, `group.go`, `link.go` |
| Missions and campaign | `mission_builder.go`, `campaign.go` |
| Reports, recordings, crashes | `defect.go`, `report.go`, `recording.go`, `crash.go` |
| Data folder names, old and new | `migrate.go` |
| Windows only | `*_windows.go`; other systems: `sys_other.go`, `lib_unix.go` |
| Pages | `assets/*.html`, translated by `i18n.go` and `assets/i18n.js` |

## Skills

Step-by-step guides for recurring tasks. Read the file when the task matches:

- `.agents/skills/verify/SKILL.md`: check a change and report honestly.
- `.agents/skills/translations/SKILL.md`: add or change a text of the window.
- `.agents/skills/dcs-link/SKILL.md`: change the exchange with DCS (Lua and UDP).
- `.agents/skills/release/SKILL.md`: prepare a version.

`.agents/skills` is the source. `.claude/skills` only points to it: after a change, run
`go run ./tools/check sync`.
