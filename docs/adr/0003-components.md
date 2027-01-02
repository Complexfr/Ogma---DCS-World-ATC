# 0003. Components connected in one place

Status: accepted, 2027-01-02.

## Context

The engine and the application each have dozens of parts that share the same data.

## Decision

The shared data is in one structure (`desk.State`, `core.State`). Each component embeds the base (`desk.Desk`,
`core.Base`) and has a field for each component it uses. One function, `wire`, connects them all. A component
only uses lower ones; what must go up goes through a function field or an interface, set in `emptyApp`.

## Diagram

```mermaid
flowchart TB
  subgraph application
    wireA[wire] --> compA[components of app]
    compA --> stateA[core.State]
  end
  subgraph engine
    wireE[wire] --> compE[components of atc]
    compE --> stateE[desk.State]
  end
  stateA --> E[Engine]
  E --> wireE
  stateE -. "desk.Ports" .-> compA
```

## Bug avoided

A component used before it is connected, and two components that call each other in a loop.

## Guard

The compiler refuses cycles between packages, and `check` one class per file. `TestResetKeepsPorts` checks
that every port of the engine is still connected after a new session. Nothing sees a function field of the
application left nil: set it in `emptyApp`, which every test of the application uses.

## Consequences

- To find who uses a component, look at the fields, not at global variables.
- A new component is a new file, a field and a line in `wire`.
