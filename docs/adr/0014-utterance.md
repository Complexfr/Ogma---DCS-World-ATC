# 0014. One sentence is one utterance, with one owner

Status: accepted, 2027-01-02. It replaces the part of [0013](0013-bridge.md) that tied a message to an SRS key, and its
Shared mode.

## Context

With VAIVOX, one sentence could be captured up to three times: by VAIVOX, by the microphone of Ogma, and by the SRS server
in Shared mode. Ogma then guessed afterwards which captures were the same sentence, from the keys, the delays, the
overlap of the transmissions and the likeness of the texts. Three reviews each found new orders of events where the
guess was wrong: a late press took the key of the next one, a stale key hid a recording of Ogma, an "affirm" begun
before the question answered it. One more guard left the next case open, because the fact that is missing, who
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
  clocks do not matter. Ogma keeps a short history of the radios (`radiolog.go`) and of what ATC said (`Pilot.Airs`),
  and looks up `From` in it. An answer counts only if the question was over at `From`.
- **The SRS key says which radio is used, and nothing else.** It never tells two sentences apart.
- **No likeness of texts, no overlap, no order of arrival** decides what a sentence is. If Ogma was recording with its
  own microphone at that time, because VAIVOX came in the middle of the sentence, it is the same voice: the sentence
  belongs to Ogma.

**VAIVOX may also read the sentence.** When it has a language model, it says so (`canClassify`). Ogma first decides
alone who the sentence is for: what is not for ATC goes back at once, and no model is called. Otherwise it keeps the
sentence and answers with what it wants to know: the phase, the question or the readback that waits, and the closed list
of the requests that make sense now (`Engine.Readable`). VAIVOX asks its model, then sends `classified`:

| `act` | What ATC does (`atc/reading.go`) |
|---|---|
| `emergency` | answers the emergency, with the details of the text |
| `refusal`, `no` | drops its question. Nothing is ever cleared |
| `yes` | carries out its question, if the sentence began after it |
| `readback` | checks the words against the instruction, if one waits for a readback |
| `question` | answers it |
| `request` | carries it out if it is in the list, still makes sense and is `sure`. Otherwise "confirm ...", which only a yes of the pilot ends |
| `none`, unknown | its own rules, but asks to confirm whatever they find |
| empty | its own rules |

The model gives the act and the request, and nothing else: a runway, a number or a callsign is read in the text by the
rules of Ogma. A reading never goes against the guard of [0015](0015-when-in-doubt.md): "we cannot taxi" read as a sure
request to taxi is confirmed first. An emergency in clear words, and the AWACS, the JTAC, the range and the carrier, are
never sent: ATC answers the first at once, and the others have their own commands. Without an answer after `[bridge]
classify`, ATC decides alone, and a later answer does nothing. Sentences are heard in the order they were said: one that
waits for its meaning holds the next ones, except an emergency, and a sentence that needs no meaning ends the wait.

## Diagram

```mermaid
flowchart LR
  V[VAIVOX, while its lease runs] --> U
  M[microphone of Ogma, otherwise] --> U
  S[SRS server: the other players only] --> U
  U[utterance: who, from, to, radio, text] --> H[(history of radios and questions, read at From)]
  H --> C{for ATC?}
  C -->|no| X[command of VAIVOX]
  C -->|yes| R{VAIVOX has a model?}
  R -->|no| E[engine, with the rules of 0015]
  R -->|yes| L[its model: act, request, sure] -->|classified, 3 s at most| E
```

## Bug avoided

The same sentence acted on by both programs; an answer given to a question that was not asked yet; the message of
one radio sent on another.

## Guard

`TestBridge*`: two sentences in both orders of arrival, a release without a message before the next press, VAIVOX that
comes while Ogma records, a yes begun before the question, Shared mode with the player and somebody else, another Ogma
that controls, orders without a date. `TestClassify*`: what each answer does, twice, late, unknown, out of the list, out
of order. `TestReading*` covers the engine. They do not see a wrong time sent by the other program, nor how often a model
is right: nobody has measured one on this, and nobody has flown with the two programs together yet.

## Consequences

- `press` needs `fromMs`, `call` needs `fromMs` and `toMs`. The version of the messages stays 1. An older VAIVOX is told
  `version`, its sentences go to VoiceAttack, and the window of Ogma says once to update it.
- The text of what the pilot says to ATC goes to the service chosen in VAIVOX, if its model is on. The guide and the
  README say so. The model of Ogma ([0012](0012-model-proposes.md)) is then only used if VAIVOX gives no answer.
- A sentence waits for the model, 3 s at most, even when the rules would have understood it.
- The radio is the one seen `[bridge] key_lag` after the start of the sentence, because Ogma reads the SRS keys a little
  after they are pressed.
- With friends, the Ogma that controls is not told who owns the voice of another player: it hears it through SRS. So the
  Ogma of that player never gives to VoiceAttack what was sent on a frequency of ATC, and no model reads it.
