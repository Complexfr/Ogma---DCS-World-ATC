# 0009. A catalogue of the requests

Status: accepted, 2027-01-02.

## Context

A request of the pilot is a name, such as "taxi", repeated where it is understood, confirmed, answered and
learned: about a hundred names, each in nine files on average. A misspelt name compiles.

## Decision

`phrase.Intents` lists every request, with what ATC says to have it confirmed and whether a phrase may be
learned for it. The order in which a message is heard does not change, and is the one below. An emergency does
not jump the queue: it would bypass the authentication and a pending question.

## Diagram

```mermaid
flowchart LR
  T[text] --> P[nlu.Parse: request and score] --> S[airfield and runway]
  S --> Q[change of channel, authentication, repeated message] --> C[pending question]
  C --> R[readback] --> A[answer]
  I[(phrase.Intents)] -.-> P
  I -.-> C
  I -.-> A
```

## Bug avoided

A request that is understood and never answered, or that ATC asks to confirm with an empty sentence.

## Guard

`TestIntentsAnswered`: every request of the catalogue has an answer. `TestIntentNames`: every name used in the
code of `nlu` and `atc` is in the catalogue. `TestEmergencyOrder` freezes the order for a distress call. They
do not see a name built while the program runs, nor a phrase understood as the wrong request.

## Consequences

- A new request starts with its line in the catalogue.
- The stations without an airfield keep their own orders, in `nlu.OrdersOf`.
