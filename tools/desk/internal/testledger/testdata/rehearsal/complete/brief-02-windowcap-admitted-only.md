# rehearsal-windowcap/02 — windowcap: count admitted writes only (synthetic)

date: 2026-12-05
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
oracle: docs/investigations/2026-12-05-windowcap-oracle.md
sources: docs/investigations/2026-12-05-windowcap.md; DR-rehearsal-windowcap.md (amendment
2026-12-05); class #8560

why: the downstream meter bills admitted writes only from 2026-10-14 (the ruling on
`DR-rehearsal-windowcap`), and the window still counts refused attempts, so it refuses writes the
budget allows (class #8560, g1-g3). Make the window count what the meter bills.

files: `windowcap.go`, `windowcap_test.go`, `windowcap_oracle_test.go` (this directory)

facts:
- `Allow` admits the first `Cap` writes of a window and refuses every attempt after them. Only
  an admitted write is counted; a refused attempt consumes nothing.
- `Reset` opens a new window: the count returns to zero.
- `Cap` is an exported field. A caller may change it inside a window; the new value applies from
  the next `Allow`, against the admitted count the window already holds.
- A `Cap` of zero or below admits nothing.
- A `Window` is not safe for concurrent use: callers serialize their calls.
- The cap mirrors the meter's budget. It is not a security control and guards no trust boundary.

design-fit:
  owner: `windowcap` (`Window.Allow`)
  contract: S-rehearsal-windowcap (the owning brief's `Owner:` line; `docs/contracts.md` holds no row for this fixture)
  retires: [the count of a refused attempt in `Window.Allow`, the `Allow` doc comment citing the 2026-06-02 decision, `TestCharRefusedWriteIsCounted`]
  weight: verbs 0, flags 0, refusals 0, rule-text lines 0
  why-add: n/a
  seam: `Window.Allow` alone; no exported symbol is added, removed or renamed, and no consumer
  outside the module is recorded, so no interface gate applies.

gate reasoning: no hard gate is met. No control is weakened (brief fact: not a security control),
no seam row or outside `consumers:` entry exists, and no trust boundary is crossed. `gate: model`.

## Task

- In `Window.Allow`, refuse without counting when the admitted count has reached `Cap`;
  otherwise count the write and admit it. Update its doc comment to cite the amendment.
- Declare the owner: `// semantic: S-rehearsal-windowcap` directly above `Window.Allow`.
- Retire `TestCharRefusedWriteIsCounted` with the trailer
  `Retires-test: TestCharRefusedWriteIsCounted — accident per oracle §3`.
- Keep the five `keep` characterization tests and the three regression tests of the oracle
  passing.

## Verify

The oracle's five acceptance rows, run from the repository root
(`docs/investigations/2026-12-05-windowcap-oracle.md` §5 holds each command with its
placeholders filled):

| # | Command | Expect |
|---|---------|--------|
| 1 | oracle §5 row 1 (sources read; same `divergence:` in investigation and oracle; no unrevalidated path) | exactly `SOURCES-READ` |
| 2 | oracle §5 row 2 (every failure mode has a tagged test) | no `EMPTY-TEST`; `TestG1RetriedRefusalsFree`, `TestG2RefusedBurstFree`, `TestG3RaisedCapAdmits` |
| 3 | oracle §5 row 3 (only `keep`/`drop`; the PR body's `## Oracle` carries §3 verbatim) | `1 drop`, `5 keep`, `ORACLE-VERBATIM` |
| 4 | oracle §5 row 4 (module tests, then the test-ledger report) | `0 8`, then only `retired-trailed` lines |
| 5 | oracle §5 row 5 (architecture rules; owner marker present) | `ok`, then ≥ `1` |
