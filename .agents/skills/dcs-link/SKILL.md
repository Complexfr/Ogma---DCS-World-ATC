---
name: dcs-link
description: Change what Ogma exchanges with DCS World, in the Lua scripts or over UDP. Use when editing assets/Ogma*.lua, internal/adapter/dcs, or link, web/panel.go and core/subtitles.go in internal/app.
---

# Link with DCS

- `OgmaExport.lua` (Export environment) and `OgmaHook.lua` / `OgmaPanel.lua` (hooks) all send to UDP
  47811. Ogma answers the hooks on 47812. All on 127.0.0.1.
- Messages carry a one-letter kind, shared by every script: from 0.41.0 to 0.47.1, `w` and `b` were used twice and
  Ogma lost every aircraft and weapon. A new message needs a letter that no script uses, its `Kind` in
  `adapter/dcs/exportmsg.go`, an example in `exportmsg_test.go` (`TestScriptMessages` asks for it) and its case in
  `OnExport` or `OnOverlay` (`internal/app/link`). Only `ExportMsg.Kind` reads the letter. See `docs/adr/0010`.
- DCS runs Lua 5.1. A script error must never reach the game: keep the `pcall`.
- An installed script can be older than the program: treat new fields as optional.
- Test with the fake DCS: `go test -p 1 -run 'Lua|Panel|Overlay|Export' ./internal/adapter/dcs ./internal/app` (needs `lua5.1` and
  `lua-socket`; `-p 1` because the two packages listen on the same UDP port).
- Then ask a person to fly it, and say in the pull request that it has not been tried in DCS.
