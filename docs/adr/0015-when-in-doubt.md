# 0015. When in doubt, ATC does not act

Status: proposed, 2027-01-02. The analysis is written and measured (`go run ./tools/weigh`), the engine does not use
it.

## Context

`nlu` looks for the words that ask for something, and the best score wins. Words it does not know are ignored, so
"unable takeoff" and "takeoff is not possible" contain "takeoff" and get "cleared for takeoff". Adding a
rule for each such sentence does not end: the ones of #24 correct 4 of the 56 sentences below, and made "mayday,
unable to land" a refusal. The sentences that refuse cannot be listed.

## Decision

Ogma stops asking "which request does this look like?" only, and also asks "**is every word explained?**".

1. **What the message does** comes first, always in this order, whatever the scores: an emergency, a refusal, then
   the rest. An exercise ("simulated engine failure") is not an emergency. The order of the answers does not lose
   the request: "brake failure, request approach end cable" is an emergency that also gets its cable.
2. **A request is carried out at once only if nothing is left over**: each word is read by a rule of a request found
   in the message, or is a common word of the radio (`nlu/common.go`), a number or a place. Otherwise ATC asks
   "confirm ...". What a rule skips (`.*`, `\w+`) is not explained.
3. **A yes is a whole message**: "affirm", "that is correct, runway 13". "Is that correct", "affirm your last" and
   "roger" are not. A no too: "two cancel attack" is for the wingman.
4. **The guard is in one place**, before `carryOut`. An intent is a request unless it is listed as something else,
   so a new one is guarded without thinking of it. Questions ("say wind") are not guarded: a wrong answer clears
   nobody.
5. **The model may propose** a request or an emergency, and ATC asks. It never acts.

The list of the common words is on the safe side: to forget one costs a question, not a wrong clearance. The words
that turn a request round, delay it or put a condition on it are left out on purpose.

## Diagram

```mermaid
flowchart TD
  T[message] --> E{emergency?}
  E -->|yes| A1[answer the emergency]
  E -->|no| R{refusal?}
  R -->|yes| A2[nothing is cleared]
  R -->|no| W{every word explained?}
  W -->|yes| A3[carry out]
  W -->|no| A4[confirm ...]
```

## Bug avoided

A clearance given to a pilot who refuses it, asks about it, or speaks of somebody else.

## Guard

`TestWeigh*`, `TestSaysYes` and, by hand, `go run ./tools/weigh`. Measured on 2027-01-02:

| | Messages | Today (`main`) | With #24 | With this rule |
|---|---|---|---|---|
| Ask for nothing, carried out | 67 | 56, of which 30 get a clearance | 52, of which 28 | 5 |
| Emergency not seen | 9 | 0 | 2 | 0 |
| Taken for a yes | 14 | 9 | 6 | 0 |
| Yes not accepted | 10 | 0 | 0 | 0 |
| Good requests asked again, English, not tuned on | 165 | 0 | 0 | 18 (11 %) |
| Good requests asked again, French, not tuned on | 17 | 0 | 0 | 5 (29 %) |

The first four lines were invented by the author of the rule. One case of the third line, "confirm QNH", was
corrected after it was measured. The last two lines are the sentences of the tests, written clean: nothing here
measures the errors of the recognition, which leave words unexplained too. That needs recorded flights, and nobody
has flown with this.

## Consequences

- ATC asks to confirm more often. French needs more common words before it is turned on, because the translation
  leaves some words in French.
- "Roger" after "confirm taxi" is no longer a yes.
- Five sentences still pass, made of common words only: "Viper is ready for departure", "is the hornet inbound", "we
  lost the ILS", "hold the taxi for now", "do we need a startup clearance". Somebody else named, and a question
  about a clearance, need an act of their own.
- The rules added one by one for refusals in #24 (weight 1.3) can go.
- It is meant to settle findings 3, 4, 5, 9 and 10 of the third review of #24, and limits 11: an emergency that no
  rule knows is still not recognised, but it gets no clearance.
