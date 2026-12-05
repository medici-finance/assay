# rehearsal/01 — windowcap: a per-window write cap (synthetic)

why: a burst of writes exhausted the downstream budget; cap the writes each window admits.

facts:
- `Allow` admits the first `Cap` writes of a window and refuses every write after them.
- `Reset` opens a new window: the next `Cap` writes are admitted again.
- Owner: `windowcap` (S-rehearsal-windowcap). Decision record: `DR-rehearsal-windowcap.md`.

## Verify

| # | Command | Expect |
|---|---------|--------|
| 1 | `go test -run 'TestCharAllowWithinCap\|TestCharAllowRefusesOverCap' ./...` | ok |
