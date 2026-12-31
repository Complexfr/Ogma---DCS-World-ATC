---
name: release
description: Prepare a new version of Ogma - version number, changelogs, executable. Use only when the maintainer asks for a release.
---

# Release

Only the maintainer publishes. Prepare, then stop.

1. `version` in `main.go`.
2. Same `## x.y.z — dd/mm/yyyy` heading at the top of `CHANGELOG.md` (English, used for the GitHub
   release) and `CHANGELOG.fr.md` (French, embedded for the news window). One line per point.
3. Each French line also goes in `assets/i18n/fr.txt`, with its translations: see `translations`.
4. `Version` line of the five READMEs.
5. `go run ./tools/check all`.
6. The maintainer builds `Ogma.exe`, pushes it with `version.json` to the `telechargement` branch,
   and merges to `main`: `release.yml` then creates the GitHub release.
