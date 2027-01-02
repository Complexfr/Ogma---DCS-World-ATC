# 0013. Another program may lend its microphone

Status: accepted, 2027-01-02.

## Context

Some players already speak to DCS through VAIVOX, which runs voice commands. With both programs, one sentence was
heard twice, on two keys, and could reach ATC and run a command at the same time.

## Decision

One key, one microphone, one transcription: the other program listens, and asks Ogma, on `/api/bridge`, whether the
message is for ATC. Ogma answers, because only Ogma knows the frequency, the question that waits and the readback
that is due. The answer is `taken` or not: a message never has two recipients, even if nobody received it.

The signs are read in a fixed order (`Concerns`): a question of ATC that the message answers, a station named, a
readback, the frequency, then the callsign with a request. When the other program has a command for these very words,
only the first two take it from it.

The other program renews a lease. While it runs, Ogma does not open the microphone on its own keys; once it is
over, Ogma listens again and releases a key left down. The option is off by default, the route only answers this PC
and refuses web pages.

## Diagram

```mermaid
flowchart LR
  K[radio key] --> V[VAIVOX: microphone, transcription]
  V -->|press, release, call| B[voices.Bridge]
  B --> C{atc.Concerns}
  C -->|taken| E[engine: ATC hears]
  C -->|not taken| X[command of VAIVOX]
  V -->|hello, every 2 s| L[(lease, 6 s)]
  L -.->|runs: own keys ignored| M[microphone of Ogma]
```

## Bug avoided

The same sentence heard twice, or a clearance readback that also runs a command; Ogma deaf because the other
program has crashed.

## Guard

`TestConcerns*`: who a message is for. `TestBridge*`: the same message sent twice, a press left open, the end of the
lease, Shared mode, what is refused. They do not see the other program: both sides were written from the same
contract, and nobody has flown with the two together yet.

## Consequences

- The messages have a version, `v`. A field that changes its meaning needs a new one; a field that is added does not.
- The AWACS, the JTAC and the carrier are only taken by their frequency: VAIVOX has its own commands that name
  them.
- In Shared mode, ATC hears the pilot by SRS: the bridge says who a message is for, and does not hear it again.
