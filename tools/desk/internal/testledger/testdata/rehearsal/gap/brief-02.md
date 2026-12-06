# rehearsal-keycap/02 — keycap: a refused attempt consumes nothing from its key's cap (synthetic)

date: 2026-12-05
oracle: docs/investigations/2026-12-05-keycap-oracle.md
gate: model

why: the downstream meter bills admitted writes only from 2026-10-14 (`ruling-rehearsal-keycap.md`),
and `DR-rehearsal-keycap.md` is amended to match (§Amendment 2026-12-05); `Allow` still counts
every attempt, so refused attempts spend a key's cap (class #8564 g1, g2, g3).

design-fit:
- owner: `keycap` (S-rehearsal-keycap): `keycap.go`
- contract: S-rehearsal-keycap (the `Owner:` line of `brief.md`, standing in for the `S-` row)
- retires: counting a refused attempt (`Allow`'s unconditional increment); the
  characterization test `TestCharRefusedWriteIsCounted` (drop per oracle §3)
- weight: verbs 0, flags 0, refusals 0, rule-text lines 0
- why-add: n/a
- seam: the counting line inside `Allow`; no rewrite, no change outside the owner.

facts:
- `Allow(key)` admits an attempt while the key's admitted count in the window is below `Cap`, and
  counts only the attempts it admits. A refused attempt changes no count.
- Every other fact of `rehearsal-keycap/01` stands: per-key counting, refusal past `Cap`,
  `Reset`, empty keys, `Cap` changes from the next `Allow`, zero or below admits nothing, no
  concurrency guarantee, not a security control.
- Case folding of keys (`TestCharKeyCaseFolded`) is unsettled by the record (oracle §6): the
  refactor keeps today's behaviour until the residue is answered.
- No hard gate applies: the cap is not a security control and guards no trust boundary
  (`brief.md`), `Allow`'s signature is unchanged, and no seam row or consumer outside the module
  is on record.

## Task

1. In `Allow`, refuse without counting when the key's count has reached `Cap`; count only an
   admitted attempt. Update `Allow`'s doc comment to cite the amended DR.
2. Add `// semantic: S-rehearsal-keycap` above `Window`.
3. Add the three `// regression: class #8564` tests of oracle §2, red before step 1.
4. Remove `TestCharRefusedWriteIsCounted` with the trailer
   `Retires-test: TestCharRefusedWriteIsCounted — accident per oracle §3`.

## Verify

The five rows of the oracle's `## 5. Acceptance`, copied with the placeholders filled at the
refactor PR's merge-base and head.

| # | Command | Expect |
|---|---------|--------|
| 1 | see oracle §5 row 1 (`SOURCES-READ`) | exactly one line, `SOURCES-READ` |
| 2 | see oracle §5 row 2 | no `EMPTY-TEST` line |
| 3 | see oracle §5 row 3 | only `keep` and `drop` counted, then `ORACLE-VERBATIM` |
| 4 | see oracle §5 row 4 | `0 N`, N ≥ 12, then only `retired-trailed` lines |
| 5 | see oracle §5 row 5 | `ok`, then ≥ `1` |
