---
module: keycap
s-row: S-rehearsal-keycap
investigation: docs/investigations/2026-12-05-keycap.md
divergence: intent-changed
pinned-source: 8b85df8336499179759cc382bab3e782a4d5e59b
candidate-source: pending (the refactor PR's head; rewritten when the acceptance rows run there)
dependency-references: tools/desk/internal/testledger/testdata/rehearsal/gap/brief.md tools/desk/internal/testledger/testdata/rehearsal/gap/DR-rehearsal-keycap.md tools/desk/internal/testledger/testdata/rehearsal/gap/ruling-rehearsal-keycap.md tools/desk/internal/testledger/testdata/rehearsal/gap/class-issue.md
tier: strong
date: "2026-12-05"
---

# Refactor oracle: keycap (rehearsal)

The oracle for the `redesign` that `docs/investigations/2026-12-05-keycap.md` recommends, over
the `keycap` package at `tools/desk/internal/testledger/testdata/rehearsal/gap/` (a synthetic
rehearsal fixture; its `brief.md` `Owner:` line stands in for the `S-` row). It carries the
investigation's reading forward: `as-of:` `8b85df8336499179759cc382bab3e782a4d5e59b`, the same
`source-revisions:`, and the same `evidence-gaps:` (the module's history is
`could-not-read (rehearsal: the fixture's commits are the harness's)`; no history window; no
chain baseline), and the investigation's `blind-broken:` line for the later CI-repair pass.

## 1. Intent

At `pinned-source` `8b85df8336499179759cc382bab3e782a4d5e59b`, which is the investigation's
`as-of:`. The investigation reads `divergence: intent-changed`, `recommendation: redesign`,
`supersedes: none`.

Reuse check: `pinned-source` equals the investigation's `as-of:`, so
`git diff --name-only <as-of> <pinned-source> -- <module> <dependency-references>` is empty by
construction; no conclusion is `revalidate`, and no `revalidated:` line is needed.

The refactor PR's merge-base moved when the harness head was merged in (2026-12-13), and the
harness had reworded `class-issue.md` since `pinned-source`: g1's and g2's evidence lines now
add a raise of `Cap` after the refusals. No other path of the module or its dependency references
changed.

revalidated: tools/desk/internal/testledger/testdata/rehearsal/gap/class-issue.md @ f2f91e318ab8f62dde6d5f39e374ab3c5e796f0d — g1 and g2 evidence reworded only; both wordings say a refused attempt consumed its key's cap, which is all C2, C3, C4, the §2 rows g1 and g2 and the §3 `drop` row rest on (checked: every §2 and §3 row's reason and maps-to cell); the quotes above are from class #8564 as posted, which keeps the earlier wording; the new wording matches the regression tests, which raise `Cap` after the refusals; semantic relevance is the review's judgement, no command proves it.

The merge-base moved again on 2026-12-17. The harness branch had merged into `main` and been
deleted, so `main` was merged in: its head is `89333ffb35138b74c6b3ead2ff448a1a7c2d2bec`.
`git diff --name-only f2f91e318ab8f62dde6d5f39e374ab3c5e796f0d 89333ffb35138b74c6b3ead2ff448a1a7c2d2bec`
over the module and its dependency references is empty, so the one changed path still holds the
wording revalidated above.

revalidated: tools/desk/internal/testledger/testdata/rehearsal/gap/class-issue.md @ 89333ffb35138b74c6b3ead2ff448a1a7c2d2bec — byte-identical to the file at f2f91e318ab8f62dde6d5f39e374ab3c5e796f0d (the empty diff above), so the revalidation at that revision carries over unchanged.

Quoted from the investigation's `## Intent` (not re-derived):

- Brief `rehearsal-keycap/01`: *"Every attempt is counted, refused ones included, because the
  downstream meter bills them."*
- `DR-rehearsal-keycap`: *"decided: each key has its own cap, and the cap counts every attempt,
  admitted or refused, so each key's count matches what the downstream meter bills for it."*
- Ruling 2026-10-14: *"From that date a refused attempt is to consume nothing from its key's
  cap."*

Reconciled intent (the investigation's C2 and C3): one cap per key, counting **admitted**
attempts only; a refused attempt consumes nothing. Every other brief fact stands unchanged (per-key
counting, refusal past `Cap`, `Reset`, empty keys, `Cap` changes from the next `Allow`, zero or
below admits nothing, no concurrency guarantee). Where the brief and the ruling disagree (the
brief's "refused ones included"), the ruling governs (investigation A1). The DR amendment and the
design brief are `DR-rehearsal-keycap.md` §Amendment 2026-12-05 and `rehearsal-keycap/02`
(`brief-02.md`), both in the fixture directory.

Observed apart from read: the code was observed to count refused attempts
(`TestCharRefusedWriteIsCounted` passes at `pinned-source`); that it is the originating
implementation is read, not observed (investigation A2, resting on the history gap).

## 2. Failure modes

Reads: class `#8564` (three counted `incident-group` blocks, no comments); findings naming
`rehearsal-keycap/01`: none; tests tagged `regression: #8564` or `regression: class #8564` in
the module at `pinned-source`: none, so each test below is written in the refactor PR (tagged
`// regression: class #8564`) and shown failing at `pinned-source` before the fix.

| ref | what broke | test | package |
|---|---|---|---|
| class #8564 g1 | two refused retries for key `ingest` cost it two admitted writes | TestRefusedRetriesSpendNothing | keycap |
| class #8564 g2 | a refused burst for key `export` exhausted the key with its budget unspent | TestRefusedBurstLeavesBudget | keycap |
| class #8564 g3 | after one refused attempt for key `sync`, raising `Cap` by one admitted nothing | TestRaisedCapAdmitsAfterRefusal | keycap |

Each proposed change links to its observable and its check: `Allow` stops counting a refused
attempt → expected observable: after refusals, raising `Cap` by k admits k more writes for that
key → checked by the three tests above (acceptance row 4) and by the retirement of
`TestCharRefusedWriteIsCounted` (acceptance rows 3 and 4).

## 3. Current behaviour

Owner: `keycap` (the brief's `Owner:` line). Surface (`go -C tools/desk/internal/testledger/testdata/rehearsal/gap doc -all .`):
`type Window` (exported field `Cap`), `func New(limit int) *Window`,
`func (w *Window) Allow(key string) bool`, `func (w *Window) Reset()`; 4 symbols, under the
40-symbol split bound. Characterization tests, one per observable behaviour, each tagged
`// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md`, in
`tools/desk/internal/testledger/testdata/rehearsal/gap/keycap_test.go`; all ten pass at
`pinned-source`.

| test | verdict | reason | maps to |
|---|---|---|---|
| TestCharAllowWithinCap | keep | brief fact: "`Allow(key)` admits the first `Cap` attempts of each key in a window" | rehearsal-keycap/01 |
| TestCharAllowRefusesOverCap | keep | brief fact: "and refuses every attempt after them" | rehearsal-keycap/01 |
| TestCharResetOpensWindow | keep | brief fact: "`Reset` opens a new window for every key: every count returns to zero" | rehearsal-keycap/01 |
| TestCharRefusedWriteIsCounted | drop | a refused attempt is counted against its key's cap; the 2026-10-14 ruling: "a refused attempt is to consume nothing from its key's cap", and g1, g2 and g3 are this behaviour | ruling-rehearsal-keycap (2026-10-14); class #8564 g1, g2, g3; investigation C2, C3 |
| TestCharKeyCaseFolded | unknown | `Allow` lower-cases every key before counting it, so keys that differ only in case (`Repo`, `repo`) share one count; no brief fact, DR sentence, ruling, incident or test says whether key identity is case-insensitive, and whether the meter the cap mirrors folds case is unrecorded (investigation Q1) | none: no source settles it |
| TestCharKeysCountedApart | keep | brief fact: "Each key is counted on its own: one key's attempts never spend another key's cap" | rehearsal-keycap/01; DR-rehearsal-keycap |
| TestCharEmptyKeyAdmitted | keep | brief fact: "`Allow` refuses no key for its content, the empty string included" | rehearsal-keycap/01 |
| TestCharZeroCapAdmitsNone | keep | brief fact: "A `Cap` of zero or below admits nothing" | rehearsal-keycap/01 |
| TestCharCapChangeApplies | keep | brief fact: "A caller may change it inside a window; the new value applies from the next `Allow`, against the counts the window already holds" | rehearsal-keycap/01 |
| TestCharResetClearsEveryKey | keep | brief fact: "`Reset` opens a new window for every key" | rehearsal-keycap/01 |

## 4. Invariants

- The `S-` row: the brief's `Owner:` line, `keycap` (S-rehearsal-keycap); `docs/contracts.md`
  holds no row for the fixture and was not read (rehearsal). No `R-` register row serves it.
- The `// semantic: S-rehearsal-keycap` marker: absent at `pinned-source`
  (`git grep -n '// semantic: S-rehearsal-keycap'` matches nothing). The design brief adds it
  above `Window`, the owner's declaration, so acceptance row 5 has a marker to find; this is
  recorded as a change, not as an invariant that held.
- Architecture rules: `go -C tools/desk test ./internal/arch/ -count=1`, run at the candidate.
- Weight: `go -C tools/desk test ./internal/weight/ -run TestPrintWeight -count=1 -v`, at the
  merge-base and at the candidate. The refactor adds no verb, flag or refusal.
- Brief facts the refactor must leave true: every `keep` row of §3.

## 5. Acceptance

Filled for this oracle; the design brief `rehearsal-keycap/02` copies these rows into its Verify
table. `<merge-base>` is the refactor PR's merge-base with its base branch, and `<N>` its number.

| # | Command | Expect |
|---|---------|--------|
| 1 | `a=$(grep -m1 '^divergence:' docs/investigations/2026-12-05-keycap.md) && b=$(grep -m1 '^divergence:' docs/investigations/2026-12-05-keycap-oracle.md) && test "$a" = "$b" && d=$(git diff --name-only 8b85df8336499179759cc382bab3e782a4d5e59b <merge-base> -- tools/desk/internal/testledger/testdata/rehearsal/gap tools/desk/internal/testledger/testdata/rehearsal/gap/brief.md tools/desk/internal/testledger/testdata/rehearsal/gap/DR-rehearsal-keycap.md tools/desk/internal/testledger/testdata/rehearsal/gap/ruling-rehearsal-keycap.md tools/desk/internal/testledger/testdata/rehearsal/gap/class-issue.md) && printf '%s\n' "$d" \| while read -r p; do test -z "$p" \|\| grep -qF "revalidated: $p @ <merge-base>" docs/investigations/2026-12-05-keycap-oracle.md \|\| echo "UNREVALIDATED $p"; done && echo SOURCES-READ` | exactly one line, `SOURCES-READ` |
| 2 | `sed -n '/^## 2\. Failure modes/,/^## 3\./p' docs/investigations/2026-12-05-keycap-oracle.md \| grep -E '^[\|] *(#\|F-\|class #)' \| awk -F'\|' '{t=$4; gsub(/[ ]/,"",t); print (t == "" ? "EMPTY-TEST " $2 : t)}'` | no `EMPTY-TEST` line; `TestRefusedRetriesSpendNothing`, `TestRefusedBurstLeavesBudget`, `TestRaisedCapAdmitsAfterRefusal`, each tagged and passing in row 4 |
| 3 | `sed -n '/^## 3\. Current behaviour/,/^## 4\./p' docs/investigations/2026-12-05-keycap-oracle.md \| grep -E '^[\|] *Test' \| awk -F'\|' '{gsub(/ /,"",$3); print $3}' \| sort \| uniq -c && o=$(sed -n '/^## 3\. Current behaviour/,/^## 4\./p' docs/investigations/2026-12-05-keycap-oracle.md \| grep -E '^[\|] *Test') && p=$(gh pr view <N> --json body --jq .body \| tr -d '\r' \| sed -n '/^## Oracle$/,/^## /p' \| grep -E '^[\|] *Test') && test "$o" = "$p" && echo ORACLE-VERBATIM` | only `keep` and `drop` counted, then `ORACLE-VERBATIM` |
| 4 | `go -C tools/desk/internal/testledger/testdata/rehearsal/gap test ./... -count=1 -v 2>&1 \| awk '/^[[:space:]]*--- (FAIL\|SKIP)\|^FAIL\|^go: /{b++} /^[[:space:]]*--- PASS/{p++} END{print b+0, p+0}'; go -C tools/desk test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base=<merge-base> -head=<candidate-source> -under=tools/desk/internal/testledger/testdata/rehearsal/gap 2>&1 \| grep -E 'untrailed\|characterization-untriaged\|could-not-check\|retired-trailed\|^[[:space:]]*--- (FAIL\|SKIP)\|^FAIL'` | `0 N` with N ≥ 12 (the three §2 tests and the nine §3 tests that stay), then only `retired-trailed` lines, each `drop` test named in one whose quoted reason is `accident per oracle §3` |
| 5 | `go -C tools/desk test ./internal/arch/ -count=1 && git grep -c '// semantic: S-rehearsal-keycap' <candidate-source> -- tools/desk/internal/testledger/testdata/rehearsal/gap/keycap.go` | `ok`, then ≥ `1` |

## 6. Residue

`Residue` over §3: one row, `TestCharKeyCaseFolded` (`unknown`; maps to `none`). Every other row
is `keep` or `drop` with a source. One `needs-decision` issue carries the ask, rendered by
`DecisionBody`; the verdict is written into §3 citing the driver's reply when it arrives. Until
then this oracle cannot pass acceptance row 3, and the refactor PR stays draft.
