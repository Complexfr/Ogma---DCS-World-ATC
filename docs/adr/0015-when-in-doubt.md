# 0015. When in doubt, ATC does not act

Status: accepted, 2027-01-02.

## Context

`nlu` looks for the words that ask for something, and the best score wins. Words it does not know were ignored, so
"unable takeoff" and "takeoff is not possible" contain "takeoff" and got "cleared for takeoff". Adding a
rule for each such sentence does not end: the ones of #24 corrected 4 of the 56 sentences below, and made "mayday,
unable to land" a refusal. The sentences that refuse cannot be listed.

## Decision

Ogma no longer asks "which request does this look like?" only, but also "**is every word explained?**".

1. **What the message does** comes first, always in this order, whatever the scores: an emergency, a refusal, then the
   rest. An exercise ("simulated engine failure") is not an emergency. The order of the answers does not lose the
   request: "brake failure, request approach end cable" is an emergency that also gets its cable.
2. **A request is carried out at once only if nothing is left over**: each word is read by a rule of a request found in
   the message, or is a common word of the radio (`nlu/common.go`), a number or a place. Otherwise ATC asks "confirm
   ...". What a rule skips (`.*`, `\w+`) is not explained.
3. **A yes is a whole message**: "affirm", "that is correct, runway 13". "Is that correct", "affirm your last" and
   "roger" are not: ATC asks again. A no too: "two cancel attack" is for the wingman. Each request has its words for
   "confirm ..." in `phrase.Intents`; the few that have none get "say again".
4. **The guard is in one place**, `guarded`, before `carryOut`, for all players, with or without VAIVOX or a model. An
   intent is a request unless it is listed as something else, so a new one is guarded without thinking of it. Questions
   ("say wind") are not guarded: a wrong answer clears nobody.
5. **The model of Ogma may propose** a request, and ATC asks. It never acts. The one of VAIVOX follows
   [0014](0014-utterance.md).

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

`TestWeigh*`, `TestSaysYes`, `TestRefusalClearsNothing`, `TestEmergencyFirst`, `TestGuarded` and, by hand, `go run
./tools/weigh`, which plays each message through the real engine. Measured on 2027-01-02:

| | Messages | Before (`main`) | With #24 | Now |
|---|---|---|---|---|
| Ask for nothing, carried out | 67 | 56, of which 30 get a clearance | 52, of which 28 | 2 |
| Emergency not seen | 9 | 0 | 2 | 0 |
| Taken for a yes | 14 | 9 | 6 | 0 |
| Yes not accepted | 10 | 0 | 0 | 0 |
| Good requests asked again, English, held out | 166 | 0 | 0 | 4 (2 %) |
| Good requests asked again, French | 136 | 0 | 0 | 1 (1 %) |

The first four lines were invented by the author of the rule, and its words were then chosen with all of them in sight,
so they show that these sentences are corrected, not how the next ones will do. The common words in French were
completed with all the French sentences in sight, `french-control.txt` included: that line is no longer a control. The
sentences are those of the tests, written clean: nothing here measures the errors of the recognition, which leave words
unexplained too. That needs recorded flights, and nobody has flown with this.

## Consequences

- ATC asks to confirm more often, above all when the recognition adds or spoils a word.
- "Roger" after "confirm taxi" is no longer a yes.
- Two sentences still pass, made of common words only: "Viper is ready for departure", said of somebody else, is cleared
  for takeoff, and "we lost the ILS" is sent to approach.
- The rules added one by one for refusals in #24 (weight 1.3) are gone.
- An emergency that no rule knows is still not recognised, but it gets no clearance.
- A phrase learned on the ground does nothing in flight, and the other way round. What the player chose about learning
  is now followed at the start of Ogma, not only after the next change of a setting.