# 0011. The phases are documented, not enforced

Status: accepted, 2027-01-02.

## Context

ATC follows a pilot with a phase, from "new" to "left". Real pilots skip steps: they start on the runway, land
without a word, or leave the frequency in the middle of a circuit.

## Decision

The phases are constants of `model`. Any code of the tower may change them, and no table refuses a change: a
refusal would leave the pilot without an answer. The diagram shows the usual ways; others are normal. What
must hold is that the phase follows the aircraft.

## Diagram

```mermaid
stateDiagram-v2
  [*] --> new
  new --> startup
  new --> taxi
  new --> inbound
  new --> enroute
  startup --> taxi
  taxi --> hold
  taxi --> lineup
  hold --> lineup
  lineup --> takeoff
  takeoff --> departed
  takeoff --> pattern
  departed --> pattern
  departed --> enroute
  departed --> left
  enroute --> inbound
  inbound --> pattern
  inbound --> cleared
  pattern --> cleared
  cleared --> pattern
  cleared --> rollout
  rollout --> taxi
  left --> new
```

## Bug avoided

A pilot in flight who is still told to taxi, or a parked one who is still given a place in the circuit.

## Guard

Every simulated flight of the tests (`simkit.Rig`) checks it at each step: thirty seconds after the aircraft has
taken off, no phase of the ground (startup, taxi, hold, lineup, rollout); thirty seconds after it has stopped,
no phase of the air (departed, inbound, pattern, enroute); never an unknown phase. The others fit both: new and
left, without contact, takeoff and cleared, from one to the other. Random messages are left out: a parked pilot
who says "going around" is put in the circuit. It does not see a wrong phase that fits the aircraft.

## Consequences

- A new phase is added to `model`, to this diagram, to the controller screen and to the rig.
- The carrier has its own phases, in `atc/carrier`.
