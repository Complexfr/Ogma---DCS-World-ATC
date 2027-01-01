---
name: verify
description: Check a change to Ogma before calling it done or opening a pull request. Use after any edit of Go, Lua, HTML or data files.
---

# Verify a change

1. `go run ./tools/check`. Fix everything it lists.
2. Run the tests of what you changed: `go test -run '^(TestA|TestB)$' ./internal/domain/atc` (the package you changed).
3. Bug fix: undo the fix, see the new test fail, then put the fix back.
4. `go run ./tools/check test`, and `go run ./tools/check race` for goroutines, locks, SRS or HTTP.
5. Airfields, charts or local procedures: also the numbers asked at the end of the `airfields` skill.
6. A failure you think is not yours: run the same test on `main` before you say so.

In the report, give the number of tests passed, failed and skipped, what was skipped and why, and
what was not tried in DCS.
