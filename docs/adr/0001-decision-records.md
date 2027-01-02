# 0001. Write down the decisions of architecture

Status: accepted, 2027-01-02.

## Context

The rules of the code are in `AGENTS.md`, without the reason behind each one. The same defect has come back
several times because the next change did not know about it.

## Decision

One file per decision in `docs/adr`, in English, one page, with the same sections as this one. Each one names
its guard, a check or a test, and says what that guard does **not** see. A decision that changes gets a new
record, and the old one says which record replaces it. `AGENTS.md` keeps the rule in one sentence and links
here.

## Diagram

```mermaid
flowchart LR
  B[bug, or choice that will be made again] --> R[record in docs/adr]
  R --> G[guard: check or test]
  R --> A[one sentence in AGENTS.md]
  R -. replaced by .-> N[new record]
```

## Bug avoided

A rule that is removed, or worked around, by somebody who does not know what it prevents.

## Guard

`go run ./tools/check`: every record is in `docs/adr/README.md` and has all its sections, and a record named
in the code exists. It does not see whether the text is still true: whoever changes the code changes the
record.

## Consequences

- A pull request that changes one of these decisions changes the record too.
- Small choices do not get a record.
