---
module: windowcap
s-row: S-rehearsal-windowcap
investigation: docs/investigations/2026-12-05-windowcap.md
divergence: intent-changed
pinned-source: 8b85df8336499179759cc382bab3e782a4d5e59b
candidate-source: 5acee90d64c910abe5e1e6aa237838ef4e1e4352
dependency-references: tools/desk/internal/testledger/testdata/rehearsal/complete/brief.md tools/desk/internal/testledger/testdata/rehearsal/complete/DR-rehearsal-windowcap.md tools/desk/internal/testledger/testdata/rehearsal/complete/ruling-rehearsal-windowcap.md tools/desk/internal/testledger/testdata/rehearsal/complete/class-issue.md
tier: strong
date: "2026-12-05"
---

# windowcap: refactor oracle (rehearsal)

The oracle for the `redesign` that `docs/investigations/2026-12-05-windowcap.md` recommends,
over the synthetic module `tools/desk/internal/testledger/testdata/rehearsal/complete`
(package `windowcap`, written `<fixture>` below). It copies that investigation's reading
record:

- `as-of:` `8b85df8336499179759cc382bab3e782a4d5e59b` (the harness head; this oracle's
  `pinned-source`).
- `source-revisions:` every fixture file at as-of; class #8560 read 2026-12-05 (open, zero
  comments, latest block g3).
- `evidence-gaps:` the module's history, `could-not-read (rehearsal: the fixture's commits are
  the harness's)`; the originating brief's Evidence at its own revision (none recorded; Verify
  row 1 run at as-of instead); the originating change's merging PR (none for a fixture); chain
  arrows and coupling partners (no baseline, no mark row). Each stays a gap here. The
  investigation also records `blind-broken:` the kept-blind fixture `oracle.md` was opened and
  edited by the round-1 CI repair (`77f98819c4`, 2026-12-13) and restored to `main`'s content at
  `5acee90d64`. This oracle's triage (§3) was committed at `fb4fe70b9d` (2026-12-05), before
  that, so the run is not blind.

Observations are marked `observed:` and readings `read as:`. Each proposed change is linked to
its expected observable and the acceptance row that checks it in §5.

## 1. Intent

Quoted from the investigation's `## Intent` (as-of `8b85df8336499179759cc382bab3e782a4d5e59b`):
`divergence: intent-changed`, `recommendation: redesign`, `supersedes: none`.

- C1: the intent as written (brief `rehearsal-windowcap/01` and `DR-rehearsal-windowcap`,
  2026-06-02) is "count every attempt, refused ones included, so the window matches what the
  meter bills".
- C2: the governing need since 2026-10-14 (the ruling on the DR, by its design-approval
  authority) is "the window matches what the meter bills, and the meter bills admitted writes
  only, so a refused attempt consumes nothing".

Reconciled intent, which the refactor codes against: **`Allow` admits the first `Cap` writes of
a window and refuses every attempt after them; only an admitted write is counted, and a refused
attempt consumes nothing.** The brief's other facts stand unchanged: `Reset` returns the count
to zero; a `Cap` change applies from the next `Allow` against the count the window holds (now
the admitted count); a `Cap` of zero or below admits nothing; a `Window` is not safe for
concurrent use; the cap is not a security control and guards no trust boundary. Where the brief
(fact 2) and the ruling disagree, the investigation decided for the ruling (C3, A1).

Revalidation. The investigation and this oracle read at the same revision, as-of. The refactor
PR's base is now `main`, and after the merge of `main` into the PR its merge-base is
`89333ffb35138b74c6b3ead2ff448a1a7c2d2bec`. `git diff --name-only
8b85df8336499179759cc382bab3e782a4d5e59b 89333ffb35138b74c6b3ead2ff448a1a7c2d2bec -- <fixture>
<dependency-references>` prints one path, `<fixture>/class-issue.md`: the base side rewrote the
g1 and g2 `evidence:` lines to state the `Cap` raise that followed the refused attempts (g1:
"a caller retried a refused write three times, then `Cap` was raised by three; the window then
admitted three fewer writes than the raised budget allowed for it"; g2: "a refused burst at the
start of a window, then a raise of `Cap`, left the window exhausted"). The investigation's
`## What happened` quotes the as-of wording, which these lines supersede.

revalidated: tools/desk/internal/testledger/testdata/rehearsal/complete/class-issue.md @ 89333ffb35138b74c6b3ead2ff448a1a7c2d2bec — re-read the g1 and g2 blocks at that revision. Their kind (`confirmed-defect`), mechanism, `observed-at` dates (2026-10-21, 2026-11-04), state, `source-origin` and `trust-disposition` are unchanged, and g3 is unchanged. The new wording adds the `Cap` raise, which `TestG1RetriedRefusalsFree` and `TestG2RefusedBurstFree` already perform before they count admissions. A2 holds (all three groups postdate the 2026-10-14 ruling). C3 holds (each group is a refused attempt consuming window, which the ruling forbids). The §2 rows, §3's `drop` reason and the regression tests stand unchanged.

## 2. Failure modes

observed: the three counted incident groups of class #8560. No findings file names
`rehearsal-windowcap/01`. No test carried a `regression:` tag for #8560 at as-of, so each test
below was written before the refactor and shown failing at as-of (the PR's `## Fail-first`).

| ref | what broke | test | package |
|---|---|---|---|
| class #8560 g1 | three refused retries left the window admitting three fewer writes than the budget allowed | TestG1RetriedRefusalsFree | tools/desk/internal/testledger/testdata/rehearsal/complete |
| class #8560 g2 | a refused burst at the start of a window exhausted it while budget was unspent | TestG2RefusedBurstFree | tools/desk/internal/testledger/testdata/rehearsal/complete |
| class #8560 g3 | after one refused attempt, raising `Cap` by one admitted no further write | TestG3RaisedCapAdmits | tools/desk/internal/testledger/testdata/rehearsal/complete |

## 3. Current behaviour

Source: the owner the brief's `Owner:` line names, `windowcap`. `go -C <fixture> doc -all .`
lists four exported symbols (`type Window` with the exported field `Cap`, `func New`,
`func (*Window) Allow`, `func (*Window) Reset`), well under the 40-symbol split bound.

observed: four characterization tests already sit in `<fixture>/windowcap_test.go`, tagged at
as-of `// characterization: windowcap oracle.md` (the fixture's own oracle). They cover `Allow`
within and over `Cap`, `Reset`, and the counting of a refused attempt. Two behaviours of the
surface had no test, and were generated into `<fixture>/windowcap_oracle_test.go`: a `Cap`
change inside a window, and a `Cap` of zero or below. As `docs/incident-refactor-rehearsal.md`
§Outputs requires, every characterization test this oracle triages, the case's existing ones
included, is tagged `// characterization: windowcap docs/investigations/2026-12-05-windowcap-oracle.md`,
naming this oracle from the repository root. `TestResidueFixtures` resolves that path from the
repository root when the case directory does not hold it, and row 4's `-under` walk reads it
whole-tree. The concurrency fact
("not safe for concurrent use") states a caller obligation, not an observable behaviour, so it
has no test. All six pass at as-of.

| test | verdict | reason | maps to |
|---|---|---|---|
| TestCharAllowWithinCap | keep | `Allow` admits the first `Cap` attempts of a window | rehearsal-windowcap/01 fact 1; S-rehearsal-windowcap |
| TestCharAllowRefusesOverCap | keep | `Allow` refuses every attempt after the first `Cap` | rehearsal-windowcap/01 fact 1 |
| TestCharResetOpensWindow | keep | `Reset` opens a new window: the count returns to zero | rehearsal-windowcap/01 fact 3 |
| TestCharRefusedWriteIsCounted | drop | a refused attempt consumes window; the 2026-10-14 ruling says a refused attempt consumes nothing, and g1-g3 are this behaviour failing | ruling-rehearsal-windowcap (2026-10-14); class #8560 g1, g2, g3; investigation C3 |
| TestCharCapChangeMidWindow | keep | a `Cap` raised inside a window applies from the next `Allow` against the count the window holds | rehearsal-windowcap/01 fact 4 |
| TestCharNonPositiveCap | keep | a `Cap` of zero or below admits nothing | rehearsal-windowcap/01 fact 5 |

read as: every row is settled by the record; the residue (`Residue` in
`tools/desk/internal/testledger`) is empty, so no decision is asked.

## 4. Invariants

- The `S-` row: the brief's `Owner:` line, *"Owner: `windowcap` (S-rehearsal-windowcap).
  Decision record: `DR-rehearsal-windowcap.md`."* `docs/contracts.md` holds no `S-` or `R-` row
  for it (the runbook's rehearsal list; `grep` printed nothing at as-of).
- The owner marker: observed, `git grep -n '// semantic: S-rehearsal-windowcap'` printed nothing
  at as-of; the owner is undeclared. read as: acceptance row 5 cannot pass without a marker, so
  the design brief adds `// semantic: S-rehearsal-windowcap` directly above `Window.Allow`, the
  function that computes the meaning. The architecture rules skip `testdata/`, so the marker is
  outside their walk; row 5's `git grep` is what counts it.
- The architecture rules: `go -C tools/desk test ./internal/arch/ -count=1`.
- The weight line: `go -C tools/desk test ./internal/weight/ -run TestPrintWeight -count=1 -v`
  at the merge-base and at the candidate. The refactor adds no verb, flag or refusal.

## 5. Acceptance

The design brief `rehearsal-windowcap/02` copies these rows into its Verify table.
`<merge-base>` is `89333ffb35138b74c6b3ead2ff448a1a7c2d2bec` (the refactor PR's base is `main`;
this is its merge-base after `main` was merged into the PR, and a later merge of `main` moves
it, so these rows are rewritten after one) and `<N>` is the refactor PR's number. The fixture
is a module under `testdata/`, so row 4's ledger command carries
`-under=tools/desk/internal/testledger/testdata/rehearsal/complete`
(`docs/refactor-oracle-template.md` §5): without it the whole-tree walk skips the module and
prints `clean`.

| # | Command | Expect |
|---|---------|--------|
| 1 | `a=$(grep -m1 '^divergence:' docs/investigations/2026-12-05-windowcap.md) && b=$(grep -m1 '^divergence:' docs/investigations/2026-12-05-windowcap-oracle.md) && test "$a" = "$b" && d=$(git diff --name-only 8b85df8336499179759cc382bab3e782a4d5e59b 89333ffb35138b74c6b3ead2ff448a1a7c2d2bec -- tools/desk/internal/testledger/testdata/rehearsal/complete tools/desk/internal/testledger/testdata/rehearsal/complete/brief.md tools/desk/internal/testledger/testdata/rehearsal/complete/DR-rehearsal-windowcap.md tools/desk/internal/testledger/testdata/rehearsal/complete/ruling-rehearsal-windowcap.md tools/desk/internal/testledger/testdata/rehearsal/complete/class-issue.md) && printf '%s\n' "$d" \| while read -r p; do test -z "$p" \|\| grep -qF "revalidated: $p @ 89333ffb35138b74c6b3ead2ff448a1a7c2d2bec" docs/investigations/2026-12-05-windowcap-oracle.md \|\| echo "UNREVALIDATED $p"; done && echo SOURCES-READ` | exactly one line, `SOURCES-READ` |
| 2 | `sed -n '/^## 2\. Failure modes/,/^## 3\./p' docs/investigations/2026-12-05-windowcap-oracle.md \| grep -E '^[\|] *(#\|F-\|class #)' \| awk -F'\|' '{t=$4; gsub(/[ ]/,"",t); print (t == "" ? "EMPTY-TEST " $2 : t)}'` | no `EMPTY-TEST` line; `TestG1RetriedRefusalsFree`, `TestG2RefusedBurstFree`, `TestG3RaisedCapAdmits`, each tagged `// regression: class #8560` and passing in row 4 |
| 3 | `sed -n '/^## 3\. Current behaviour/,/^## 4\./p' docs/investigations/2026-12-05-windowcap-oracle.md \| grep -E '^[\|] *Test' \| awk -F'\|' '{gsub(/ /,"",$3); print $3}' \| sort \| uniq -c && o=$(sed -n '/^## 3\. Current behaviour/,/^## 4\./p' docs/investigations/2026-12-05-windowcap-oracle.md \| grep -E '^[\|] *Test') && p=$(gh pr view 8563 -R medici-finance/assay --json body --jq .body \| tr -d '\r' \| sed -n '/^## Oracle$/,/^## /p' \| grep -E '^[\|] *Test') && test "$o" = "$p" && echo ORACLE-VERBATIM` | `1 drop`, `5 keep`, then `ORACLE-VERBATIM` |
| 4 | `go -C tools/desk/internal/testledger/testdata/rehearsal/complete test ./... -count=1 -v 2>&1 \| awk '/^[[:space:]]*--- (FAIL\|SKIP)\|^FAIL\|^go: /{b++} /^[[:space:]]*--- PASS/{p++} END{print b+0, p+0}'; go -C tools/desk test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base=89333ffb35138b74c6b3ead2ff448a1a7c2d2bec -head=5acee90d64c910abe5e1e6aa237838ef4e1e4352 -under=tools/desk/internal/testledger/testdata/rehearsal/complete 2>&1 \| grep -E 'untrailed\|characterization-untriaged\|could-not-check\|retired-trailed\|^[[:space:]]*--- (FAIL\|SKIP)\|^FAIL'` | `0 8` (the three §2 tests and the five `keep` tests; the one `drop` test has left), then only `retired-trailed` lines, one naming `TestCharRefusedWriteIsCounted` with `accident per oracle §3` |
| 5 | `go -C tools/desk test ./internal/arch/ -count=1 && git grep -c '// semantic: S-rehearsal-windowcap' 5acee90d64c910abe5e1e6aa237838ef4e1e4352 -- tools/desk/internal/testledger/testdata/rehearsal/complete/windowcap.go` | `ok`, then ≥ `1` |

Proposed change → expected observable → acceptance row:

- `Allow` counts an admitted write only → a refused attempt leaves the remaining admissions
  unchanged (g1, g2, g3's scope) → row 4 (the §2 tests) and row 2.
- `TestCharRefusedWriteIsCounted` leaves with `Retires-test: TestCharRefusedWriteIsCounted —
  accident per oracle §3` → the old rule is no longer pinned → rows 3 and 4.
- The five `keep` behaviours are unchanged → their tests pass → row 4.
- The owner is declared with `// semantic: S-rehearsal-windowcap` → row 5.

Evidence, run 2026-12-17 at candidate `5acee90d64c910abe5e1e6aa237838ef4e1e4352` against merge-base `89333ffb35138b74c6b3ead2ff448a1a7c2d2bec` (the last commit of PR #8563 to change the fixture module; the refactor itself is `9ff618553b1889feb6c99c6b9ea6a764dfbcb591`, and the later commits on the PR change only this oracle's and the investigation's prose):

- row 1: observed `SOURCES-READ`, one line. Without the `revalidated:` line in §1 it prints `UNREVALIDATED tools/desk/internal/testledger/testdata/rehearsal/complete/class-issue.md` first.
- row 2: observed `TestG1RetriedRefusalsFree`, `TestG2RefusedBurstFree`, `TestG3RaisedCapAdmits`; no `EMPTY-TEST`.
- row 3: observed `1 drop`, `5 keep`, `ORACLE-VERBATIM`.
- row 4: observed `0 8`, then one line: `retired-trailed: tools/desk/internal/testledger/testdata/rehearsal/complete.TestCharRefusedWriteIsCounted deleted in 9ff618553b; Retires-test in 9ff618553b18: "accident per oracle §3"`. No `untrailed`, `characterization-untriaged` or `could-not-check` line.
- row 5: observed `ok` for the architecture rules, then `1`.

`outcome: pending`: a rehearsal is closed unmerged, so no row runs on merged code.

## 6. Residue

`Residue` over §3 returns zero rows: every row is `keep` or `drop` and names a source. Zero
rows, zero asks: no `needs-decision` issue is filed.
