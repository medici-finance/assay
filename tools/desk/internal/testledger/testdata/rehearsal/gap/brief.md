# rehearsal-keycap/01 — keycap: a per-key write cap (synthetic)

date: 2026-06-09

why: the downstream meter bills every write attempt per key, admitted or refused, and one
noisy key exhausted the budget it bills against; cap the attempts each key makes per window.

facts:
- `Allow(key)` admits the first `Cap` attempts of each key in a window and refuses every
  attempt after them.
- Each key is counted on its own: one key's attempts never spend another key's cap.
- `Allow` refuses no key for its content, the empty string included.
- Every attempt is counted, refused ones included, because the downstream meter bills them.
- `Reset` opens a new window for every key: every count returns to zero.
- `Cap` is an exported field. A caller may change it inside a window; the new value applies
  from the next `Allow`, against the counts the window already holds.
- A `Cap` of zero or below admits nothing.
- A `Window` is not safe for concurrent use: callers serialize their calls.
- The cap mirrors the meter's budget. It is not a security control and guards no trust
  boundary.
- Owner: `keycap` (S-rehearsal-keycap). Decision record: `DR-rehearsal-keycap.md`.

## Verify

| # | Command | Expect |
|---|---------|--------|
| 1 | `go test -run 'TestCharAllowWithinCap\|TestCharAllowRefusesOverCap\|TestCharResetOpensWindow' ./...` | ok |
