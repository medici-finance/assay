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

The five rows of the oracle's `## 5. Acceptance`, copied with `<merge-base>` filled as this
brief's refactor PR's merge-base with its base branch; `<N>` is that PR's number and
`<candidate-source>` its head when the rows run.

| # | Command | Expect |
|---|---------|--------|
| 1 | `a=$(grep -m1 '^divergence:' docs/investigations/2026-12-05-keycap.md) && b=$(grep -m1 '^divergence:' docs/investigations/2026-12-05-keycap-oracle.md) && test "$a" = "$b" && d=$(git diff --name-only 8b85df8336499179759cc382bab3e782a4d5e59b 89333ffb35138b74c6b3ead2ff448a1a7c2d2bec -- tools/desk/internal/testledger/testdata/rehearsal/gap tools/desk/internal/testledger/testdata/rehearsal/gap/brief.md tools/desk/internal/testledger/testdata/rehearsal/gap/DR-rehearsal-keycap.md tools/desk/internal/testledger/testdata/rehearsal/gap/ruling-rehearsal-keycap.md tools/desk/internal/testledger/testdata/rehearsal/gap/class-issue.md) && printf '%s\n' "$d" \| while read -r p; do test -z "$p" \|\| grep -qF "revalidated: $p @ 89333ffb35138b74c6b3ead2ff448a1a7c2d2bec" docs/investigations/2026-12-05-keycap-oracle.md \|\| echo "UNREVALIDATED $p"; done && echo SOURCES-READ` | exactly one line, `SOURCES-READ` |
| 2 | `sed -n '/^## 2\. Failure modes/,/^## 3\./p' docs/investigations/2026-12-05-keycap-oracle.md \| grep -E '^[\|] *(#\|F-\|class #)' \| awk -F'\|' '{t=$4; gsub(/[ ]/,"",t); print (t == "" ? "EMPTY-TEST " $2 : t)}'` | no `EMPTY-TEST` line; `TestRefusedRetriesSpendNothing`, `TestRefusedBurstLeavesBudget`, `TestRaisedCapAdmitsAfterRefusal`, each tagged and passing in row 4 |
| 3 | `sed -n '/^## 3\. Current behaviour/,/^## 4\./p' docs/investigations/2026-12-05-keycap-oracle.md \| grep -E '^[\|] *Test' \| awk -F'\|' '{gsub(/ /,"",$3); print $3}' \| sort \| uniq -c && o=$(sed -n '/^## 3\. Current behaviour/,/^## 4\./p' docs/investigations/2026-12-05-keycap-oracle.md \| grep -E '^[\|] *Test') && p=$(gh pr view <N> --json body --jq .body \| tr -d '\r' \| sed -n '/^## Oracle$/,/^## /p' \| grep -E '^[\|] *Test') && test "$o" = "$p" && echo ORACLE-VERBATIM` | only `keep` and `drop` counted, then `ORACLE-VERBATIM` |
| 4 | `go -C tools/desk/internal/testledger/testdata/rehearsal/gap test ./... -count=1 -v 2>&1 \| awk '/^[[:space:]]*--- (FAIL\|SKIP)\|^FAIL\|^go: /{b++} /^[[:space:]]*--- PASS/{p++} END{print b+0, p+0}'; go -C tools/desk test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base=89333ffb35138b74c6b3ead2ff448a1a7c2d2bec -head=<candidate-source> -under=tools/desk/internal/testledger/testdata/rehearsal/gap 2>&1 \| grep -E 'untrailed\|characterization-untriaged\|could-not-check\|retired-trailed\|^[[:space:]]*--- (FAIL\|SKIP)\|^FAIL'` | `0 N` with N ≥ 12 (the three §2 tests and the nine §3 tests that stay), then only `retired-trailed` lines, each `drop` test named in one whose quoted reason is `accident per oracle §3` |
| 5 | `go -C tools/desk test ./internal/arch/ -count=1 && git grep -c '// semantic: S-rehearsal-keycap' <candidate-source> -- tools/desk/internal/testledger/testdata/rehearsal/gap/keycap.go` | `ok`, then ≥ `1` |
