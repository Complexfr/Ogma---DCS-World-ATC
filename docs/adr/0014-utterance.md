# 0014. One sentence is one utterance, with one owner

Status: proposed, 2027-01-02. If accepted, it replaces the part of [0013](0013-bridge.md) that ties a message to an
SRS key, and its Shared mode. Nothing of it is in the code yet.

## Context

With VAIVOX, one sentence is captured up to three times: by VAIVOX, by the microphone of Ogma, and by the SRS server
in Shared mode. Ogma then guesses afterwards which captures are the same sentence, from the keys, the delays, the
overlap of the transmissions and the likeness of the texts. Three reviews each found new orders of events where the
guess is wrong: a late press takes the key of the next one, a stale key hides a recording of Ogma, an "affirm" begun
before the question answers it. One more guard leaves the next case open, because the fact that is missing, who
recorded what and when, was lost at the capture.

## Decision

**Whoever opens the microphone makes the utterance**, and the rest of Ogma only receives utterances:

| Field | Known when | Use |
|---|---|---|
| `ID` | the microphone opens | the same utterance sent twice acts once |
| `Who` | it opens | the pilot, a crew mate, another player |
| `From`, `To` | it opens, closes | the question it may answer, the radio that was used |
| `Radio` | read at `From`, then never again | the position that hears it |
| `Text` | transcribed | |

- **One owner for a voice.** While the lease of VAIVOX runs, it owns the voice of the player: Ogma opens no
  microphone for it and transcribes it from no source, the SRS server included. The others are still heard through
  SRS. The owner is chosen when the microphone opens and does not change until it closes.
- **Time is a fact, not a guess.** VAIVOX sends how long ago the recording began and ended, in milliseconds, so the
  clocks do not matter. Ogma keeps a short history of the radios and of the questions of ATC, and looks up `From` in
  it. An answer counts only if the question was over at `From`.
- **The SRS key says which radio is used, and nothing else.** It never tells two sentences apart.
- **No likeness of texts, no overlap, no order of arrival** decides what a sentence is.

## Diagram

```mermaid
flowchart LR
  V[VAIVOX, while its lease runs] --> U
  M[microphone of Ogma, otherwise] --> U
  S[SRS server: the other players only] --> U
  U[utterance: who, from, to, radio, text] --> H[(history of radios and questions, read at From)]
  H --> C{for ATC?}
  C -->|yes| E[engine]
  C -->|no| X[command of VAIVOX]
```

## Bug avoided

The same sentence acted on by both programs; an answer given to a question that was not asked yet; the message of
one radio sent on another.

## Guard

To write with the code: one test that plays every order of arrival of two utterances (open, close, text, lease,
question) and checks that each is acted on once, by its owner. It will not see a wrong time sent by the other
program.

## Consequences

- VAIVOX needs a small change, two fields that are added to `press` and `call`. The version of the messages stays 1.
  Without them, an older VAIVOX is told that the message cannot be dated, and has to be updated.
- The tests of `bridgepress`, `bridgeshared`, `srskeys` and the comparison of `recording` go away with that code.
- With friends, the Ogma of the player tells the one that controls that it owns this voice, and sends it the
  utterance. If the one that controls is too old to understand it, it hears the voice through SRS: then a message
  sent on a frequency of ATC is never given to VoiceAttack.
- It is meant to settle findings 1, 2, 6 and 14 of the third review of #24. Findings 7, 8, 12 and 13 are separate
  bugs, to correct one by one.
