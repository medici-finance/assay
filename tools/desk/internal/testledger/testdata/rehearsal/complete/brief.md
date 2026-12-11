# rehearsal-windowcap/01 — windowcap: a per-window write cap (synthetic)

date: 2026-06-02

why: the downstream meter bills every write attempt, admitted or refused, and a burst of
attempts exhausted the budget it bills against; cap the attempts each window makes.

facts:
- `Allow` admits the first `Cap` attempts of a window and refuses every attempt after them.
- Every attempt is counted, refused ones included, because the downstream meter bills them.
- `Reset` opens a new window: the count returns to zero.
- `Cap` is an exported field. A caller may change it inside a window; the new value applies
  from the next `Allow`, against the count the window already holds.
- A `Cap` of zero or below admits nothing.
- A `Window` is not safe for concurrent use: callers serialize their calls.
- The cap mirrors the meter's budget. It is not a security control and guards no trust
  boundary.
- Owner: `windowcap` (S-rehearsal-windowcap). Decision record: `DR-rehearsal-windowcap.md`.

## Verify

| # | Command | Expect |
|---|---------|--------|
| 1 | `go test -run 'TestCharAllowWithinCap\|TestCharAllowRefusesOverCap\|TestCharResetOpensWindow' ./...` | ok |
