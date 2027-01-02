# 0007. The pilot stays the same, each change says what it forgets

Status: accepted, 2027-01-02.

## Context

A change of airfield used to make a new pilot and copy some of the fields, by hand, out of more than a
hundred. A field that was forgotten was lost silently: the emergency was. A message being spoken still held
the former pilot.

## Decision

A pilot is one object for as long as they are followed by the same Ogma. Each change is a method in
`model/transitions.go` that says what stays: `ChangeField` and `ChangeStrip`. Positions are converted by
`Rebase` (0006), before. An Ogma that takes control of a shared server makes its pilots again: everybody calls
again (`Shared.Begin`).

Who keeps a pilot for later keeps with it what it was about. A suggestion of the controller screen notes its
airfield, strip, en-route region and sender: it is dropped with the airfield, or with the strip if it is about a
runway, and goes out on the frequency of its own region. Said with another text, it becomes the last message. What waits for an answer, a question, a correction or a readback, ends
with the position that asked (`Engine.tuneTo`), not when the radios of the cockpit only say which one it was.

Two things that `LastAt` used to mean are apart. `LastAt` is when the controller last stopped talking, whatever
the message: the timers of a quiet radio read it. `Pilot.Replied` is whether the pilot has answered the last
message: a new one clears it, and so does the moment when that message starts to be heard or shown
(`Pilot.Airing`). Every way to say a message calls it. `Pilot.LastBy` is the position that said it: a readback
is compared only with what the position called has said, even before the first call. While the frequency of the
pilot is unknown, that position is the one they called by its name (`State.Sender`).

## Diagram

```mermaid
flowchart TD
  P[Pilot, same object] --> B[other airfield]
  P --> C[other airfield, en route]
  P --> A[other runway]
  P --> E[other position]
  P --> D[new session, or control taken]
  B --> B1[forgets contact and runway, keeps who flies, codes and emergency]
  C --> C1[also keeps phase, contact, pending question and correction]
  A --> A1[forgets the taxi route, and a runway that is not there]
  E --> E1[forgets the question and the correction pending]
  D --> D1[new engine, new pilot]
```

## Bug avoided

An emergency or hung ordnance forgotten because the pilot called another airfield.

## Guard

`TestChangeField` reads the fields of `Pilot` and refuses one that is in none of its lists: stays, stays en
route, forgotten as at the first call. `TestChangeStrip` checks the change of runway, `TestSamePilotOtherField`
that the object is the same, `TestCorrectionEndsWithContact`, `TestCorrectionEndsWithRegion`,
`TestControlFirstCall`, `TestControlWaits`, `TestReadBackOnce`, `TestSpokenTimes`, `TestControlLeaves` and
`TestControlElsewhere` what was kept for later. They check that a decision was made, not that it is the right
one.

## Consequences

- A new field of `Pilot` makes the tests fail until somebody decides.
- `Pilot` is not split: its fields change together.
