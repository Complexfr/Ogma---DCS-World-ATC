# 0006. One place converts the positions

Status: accepted, 2027-01-02.

## Context

Positions are in metres around the airfield that ATC follows: the computations are simple and exact near the
runway. When the airfield or the runway changes, every position that is kept must be converted. The same
defect has been fixed four times, each time for another forgotten position (f87dbb9, b89c205, 271de1f,
6327a34).

## Decision

`State.Rebase` converts every position kept in the state, and nobody else does. A new position in the state is
added there. A position that does not belong to an airfield is a `geo.LatLon`, converted when it is used.
Missions and shots keep the airfield they were measured from next to them.

## Diagram

```mermaid
flowchart LR
  IN[DCS, Tacview, SRS: latitude and longitude] --> V[geo.Vec, around the airfield in use]
  C[change of airfield or runway] --> R[State.Rebase, the only one to convert]
  V --> R
  R --> V
  L[geo.LatLon, tied to no airfield] -->|when used| V
  M[missions and shots, with their own airfield] -->|when used| V
```

## Bug avoided

An aircraft, a stand or a target that jumps by dozens of miles when the pilot calls another airfield.

## Guard

`TestPositionsListed` walks the types of the state and refuses a path to a `geo.Vec` that is not in its list: a
second field of a known type is a new path. `TestPositionsStay` reads each path of the list after **each**
change, because a round trip would hide a missing conversion, and refuses one that has no position to check.
They do not see a position kept as two plain numbers, or in a local variable while the airfield changes.

## Consequences

- `geo.Vec` stays allowed everywhere for a computation that does not outlive the call.
- `SetField` and `SetStrip` both go through `Rebase`.
