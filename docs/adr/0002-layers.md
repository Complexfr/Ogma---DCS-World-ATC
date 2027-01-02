# 0002. Ports and adapters, dependencies point inwards

Status: accepted, 2027-01-02.

## Context

Ogma talks to DCS, SRS, Tacview, a microphone, voice models, a browser and Windows. None of them is there when
the tests run.

## Decision

The domain decides and knows nothing of the outside. The adapters talk to the outside, one package for each
system. The application assembles them. What the domain needs from the outside goes through a port:
`desk.Ports` and `port.Storage`.

## Diagram

```mermaid
flowchart LR
  main[main.go] --> app[internal/app]
  app --> adapter[internal/adapter]
  app --> domain[internal/domain]
  adapter --> domain
  app --> config[internal/config]
  adapter --> config
  domain --> config
  config --> assets[assets]
  domain -. ports .-> app
```

## Bug avoided

A controller that can only be tested with the game running, and a change of SRS that breaks the separation of
aircraft.

## Guard

`layers` in `tools/check`, for every file whatever its build tags; the domain may only import the standard
packages listed there. The compiler refuses cycles. Neither sees a rule of the controller written in the
application: that is for the review.

## Consequences

- Simulated flights run in seconds, without network or disk.
- A function goes in the lowest package that has all it needs.
