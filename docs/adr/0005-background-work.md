# 0005. Background work belongs to Life

Status: accepted, 2027-01-02.

## Context

An updated Ogma starts as soon as the former one has left its port. Work that is still running then writes in
the same files and keeps the microphone.

## Decision

What runs in the background starts with `a.Life.Go`, and waits with `a.Life.Pause` or `a.Life.Every`. Closing
stops all of it and waits for it, two seconds at most. The port of the window is freed last.

## Diagram

```mermaid
sequenceDiagram
  participant M as close
  participant L as Life
  participant J as background work
  participant P as ports and files
  M->>L: Stop
  L-->>J: Done
  M->>P: leave SRS, Tacview, phone and window
  M->>L: End, with a limit
  J-->>L: over
  M->>P: last save, then microphone
  M->>P: port of the window, last
```

## Bug avoided

Two Ogma at once after an update, and a file written after the last save.

## Guard

`threads` in `tools/check` refuses a bare `go` or `time.Sleep` in `internal/app`. The exceptions are in the
list `alone`, each with its reason, and `check` refuses one that is no longer needed. The tests `TestClose...`
and `TestStartAndClose` check the order and the limit. Nothing sees a job that forgets to look at `Done`:
closing gives up on it after two seconds and logs it.

## Consequences

- `a.Life.Go` returns false when Ogma is closing: what opens a port or a file must look at it.
- The adapters start their own goroutines, and stop them in their `Close`.
