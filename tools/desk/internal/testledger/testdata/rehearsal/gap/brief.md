# rehearsal/02 — keycap: a per-key write cap (synthetic)

why: one noisy key exhausted the shared write budget; cap the writes each key may make per window.

facts:
- `Allow(key)` admits the first `Cap` writes of each key in a window and refuses the rest.
- Each key is counted on its own: one key's writes never spend another key's cap.
- Owner: `keycap` (S-rehearsal-keycap). Decision record: `DR-rehearsal-keycap.md`.

## Verify

| # | Command | Expect |
|---|---------|--------|
| 1 | `go test -run 'TestCharAllowWithinCap\|TestCharAllowRefusesOverCap' ./...` | ok |
