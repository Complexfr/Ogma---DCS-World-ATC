# 0008. Making an engine and keeping it up to date are two things

Status: accepted, 2027-01-02.

## Context

There is an engine for the player, one for each other player in Shared mode, and some that only compute a
text. Each place connected its own by hand and copied the settings one by one: a new session forgot to tell
the pilot that they were out of range.

## Decision

Every engine is made by `atc.Open`, with its ports. `Renew` starts a new session with the same ports. `Share`
gives the engine of another player the options, the weather and the world, each in one structure that is
copied whole (`desk.Options`, `Conditions`, `World`). `New` makes an engine that nobody listens to.

## Diagram

```mermaid
flowchart LR
  H[engine of the player] --> O[atc.Open, with its ports]
  G[engine of another player] --> O
  X[atc.New: replay, text, tests] --> O
  O --> E[Engine]
  E -->|new session| R[Renew: same ports] --> E
  S[settings] -->|Settings.Apply| E
  E -->|Share, every second| G2[engines of the other players]
```

## Bug avoided

A setting or a way out that works for the player and not for the others, or not after a new session.

## Guard

`TestShare` fills every option, condition and part of the world, and compares all of them. `TestResetKeepsPorts`
checks that each port of the real application is connected, and still the same after a new session; `TestRenew`
calls each of them, and checks that the rest is forgotten. They do not see a setting kept outside these structures.

## Consequences

- A new setting of the engine goes in `Options`, and reaches every engine.
- The other players always hear the standard controllers: `Share` turns `Moods` off. It was already so;
  whether it is wanted is an open question.
