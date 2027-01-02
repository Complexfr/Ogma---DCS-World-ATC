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

Who keeps a pilot for later keeps with it what it was about: `Pilot.Msgs` numbers the messages, so that the end
of an older one does not touch the last one, and a suggestion of the controller screen is dropped once the
pilot is with another airfield. What waits for an answer, a question or a correction, ends with the position
that asked (`Engine.tuneTo`).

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
route, forgotten as at the first call. `TestChangeStrip` checks the change of runway,
`TestSamePilotOtherField` that the object is the same, `TestCorrectionEndsWithContact`, `TestSpokenLate` and
`TestControlLeaves` what was kept for later. They check that a decision was
made, not that it is the right one.

## Consequences

- A new field of `Pilot` makes the tests fail until somebody decides.
- `Pilot` is not split: its fields change together.
