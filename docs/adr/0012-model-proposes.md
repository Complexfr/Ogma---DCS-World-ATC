# 0012. A language model proposes, the pilot confirms

Status: accepted, 2027-01-02.

## Context

The rules of `nlu` are fast, free and work offline, but a pilot who says a request in other words hears "say again",
or "confirm ..." with the wrong request. A language model understands more phrases. It may also be wrong, slow,
absent, or answer beside the question, and an ATC that acts on a wrong guess is worse than one that asks again.

## Decision

The model is asked as soon as ATC would not carry the request out at once: nothing understood (below `[hearing]
heard`), or a request that ATC would have confirmed (below `sure`). It is asked only if the player turned it on. It
chooses in a closed list: the requests of `phrase.Intents` marked `Aid` that the flight allows. ATC then asks "confirm
...", and does nothing without a plain yes of the pilot, in answer to that question: "roger", a refusal, the copilot,
or an "affirm" that comes after something else do not count. No word and no number of the model is ever spoken or
used: a runway or a distance comes from what the rules read.

Nothing is asked for a message that may be an emergency, a refusal or a cancellation (`nlu.MayAsk`), nor for another
player or a crew mate. ATC is silent for `[aid] wait` at most, then asks the question it had by itself. An answer that
comes after the pilot has moved on is dropped.

The services are called with `net/http`, without a library: two small requests do not justify a dependency in a single
file program. A refusal of the model, an answer cut short or outside the list count as no proposal. Only https is
accepted outside this PC, without redirections, and a key is bound to the address it was entered for. The one of
`OGMA_AI_KEY` only goes to Anthropic.

## Diagram

```mermaid
sequenceDiagram
  participant P as Pilot
  participant E as Engine
  participant A as radio.Aid
  participant M as Model
  P->>E: request not sure
  E->>A: Ports.Doubt, lock held
  A->>M: text, phase, list (no lock)
  Note over E: ATC is silent, 3 s at most
  M-->>A: a request of the list, or NONE
  A->>E: Settle, lock held
  E->>P: "confirm ...", or its own question
  P->>E: "affirm"
  E->>P: the request is carried out
```

## Bug avoided

A clearance given for something the pilot never asked; ATC blocked by a slow service; a key sent to another
address; a flight that cannot be replayed without the network.

## Guard

`TestDoubt*`: what is proposed, confirmed, refused, dropped. `TestAid*`: failures, delays, the keys, the copilot, the
replay from the recorded answer. `FuzzPick`: whatever the model writes, only a request of the list comes out. They do
not see how often a model is right: `go run ./tools/doubt` measures it, by hand, because it costs money. No model has
been measured yet, so the window says "experimental".

## Consequences

- On the 28 invented cases of `tools/doubt`, asking below `sure` too sends 14 messages instead of 6, and the rules are
  mistaken on 6 instead of 13. In return, a "confirm ..." that was right comes up to 3 s later.
- A new request is not proposed until somebody writes `Aid: true` for it.
- What is sent is made in one place, `AidQuestion`, and the window, the guide and the README say what it is.
- An emergency is recognised by a list of words (`reDistress`): one said in other words may still be sent.
- A confirmed proposal teaches the phrase with a weight of 1: the second time, ATC asks without the network.
