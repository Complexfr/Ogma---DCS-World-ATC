# 0010. Each DCS message has a name

Status: accepted, 2027-01-02.

## Context

The scripts in DCS send one letter to say what a message is. Installed scripts may be older than Ogma, so the
letters cannot change, and two of them, `w` and `b`, have two meanings. From 0.41.0 to 0.47.1 Ogma took one
for the other and lost every aircraft and weapon.

## Decision

`ExportMsg.Kind` is the only one to read the letter, and it tells the two meanings apart. The rest of the code
uses the constants of `dcs.Kind`. A new message takes a letter that no script uses. A field added to a message
is optional.

## Diagram

```mermaid
flowchart LR
  X[OgmaExport.lua] --> J
  H[OgmaHook.lua] --> J
  W[OgmaPanel.lua] --> J
  J[JSON on UDP 47811] --> K[ExportMsg.Kind]
  K -->|own, world, weapons, targets| E[Link.OnExport: the flight]
  K -->|chat, zones, weather, window...| O[Link.OnOverlay: the rest]
  K -->|unknown| I[no action]
```

## Bug avoided

A message of one script handled as that of another.

## Guard

`TestMessageKind` has an example of each message, `TestScriptMessages` reads the scripts and refuses a letter
without an example or already used by another script, `TestUnknownMessage` checks that the rest does nothing,
`TestOldRows` keeps the rows of older scripts. The tests with Lua run the real scripts outside DCS. None of them
runs DCS: a person has to fly it.

## Consequences

- `check fuzz` still sends random data to the decoder.
- The fields of all the messages stay in one structure: a script may add one without a new type.
