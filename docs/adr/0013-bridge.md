# 0013. Another program may lend its microphone

Status: accepted, 2027-01-02.

## Context

Some players already speak to DCS through VAIVOX, which runs voice commands. With both programs, one sentence was
heard twice, on two keys, and could reach ATC and run a command at the same time.

## Decision

One key, one microphone, one transcription: the other program listens, and asks Ogma, on `/api/bridge`, whether the
message is for ATC. Ogma answers, because only Ogma knows the frequency, the question that waits and the readback
that is due. The answer is `taken` or not: a message never has two recipients, even if nobody received it.

The orders may come late, cross each other or be lost. So a message is tied to the SRS key it was said with, whose
radio and frequencies are noted when it goes down (`srskeys.go`), and never to the state of the moment. A message that
comes after its press was released is not acted on: the other program has stopped waiting. A press whose release is lost
ends by itself.

The signs are read in a fixed order (`Concerns`): an emergency, a question of ATC that the message answers, a station
named, a readback, the frequency, then the callsign with a request. When the other program has a command for these
very words, only the first three take it from it.

In Shared mode, ATC hears the pilot through SRS whatever the bridge answers, so the signs come second: what went out
on a frequency of ATC is taken, even the words of a command. The Ogma that controls has heard the voice on the
server, and looks for the transmission that overlaps the message; another one reads the SRS keys and the radios. If it
cannot know, or if the key was held for ATC and the server heard nothing, nobody gets the message, and the pilot is told
why.

The other program does not know which radio is used: Ogma follows the SRS keys for it, the radio selected included.

The other program renews a lease. While it runs, Ogma does not open the microphone on its own keys; once it is
over, Ogma listens again and releases a key left down. The lease is read under the lock that starts a recording, so only
one program records a key. If Ogma was already recording when the other program came, the message stays with Ogma, until
its transcription is known (`bridgeown.go`). The option is off by default, the route only answers this PC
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

`TestConcerns*`: who a message is for. `TestBridge*`: the same message sent twice or late, a press left open, a
message Ogma records itself, the SRS keys, the end of the lease, Shared mode, what is refused. They do not see the
other program: both sides were written from the same contract, and nobody has flown with the two together yet.

## Consequences

- The messages have a version, `v`. A field that changes its meaning needs a new one; a field that is added does not.
- The AWACS, the JTAC and the carrier are only taken by their frequency: VAIVOX has its own commands that name
  them.
- In Shared mode, when another Ogma controls, a radio button pressed in the cockpit of DCS is not seen: a message sent
  that way may reach ATC and the other program.
- When Ogma does not see the SRS keys, two messages close to each other cannot always be told apart. The doubt goes
  against acting twice, so a command may have to be said again.
- The hints hold the callsign of the settings, unless it is the name of somebody on board, and nothing when the option
  is off.
- With friends, when another Ogma controls, this one does not know the question that waits: an "affirm" that is also a
  command goes to the other program.
