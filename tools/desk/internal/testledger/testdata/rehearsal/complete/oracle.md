---
module: tools/desk/internal/testledger/testdata/rehearsal/complete
s-row: S-rehearsal-windowcap
investigation: docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete.md
divergence: intent-changed
pinned-source: d099dbe1e4449755b96022bc8de9b35c9422a5c4
candidate-source: 1c0bdaf0fd59183c8e1a325f6879979f4a9fbcff
dependency-references: tools/desk/internal/testledger/testdata/rehearsal/complete/brief.md tools/desk/internal/testledger/testdata/rehearsal/complete/DR-rehearsal-windowcap.md tools/desk/internal/testledger/testdata/rehearsal/complete/ruling-rehearsal-windowcap.md
tier: strong
date: "2026-12-17"
---

# Refactor oracle: windowcap counts admitted writes only

The oracle the design brief `rehearsal-windowcap/02` is coded against, assembled from the
investigation above at `pinned-source`. Carried forward from it unchanged:

- `as-of:` d099dbe1e4449755b96022bc8de9b35c9422a5c4.
- `source-revisions:` d099dbe1e4449755b96022bc8de9b35c9422a5c4 for every file read; class
  #9128 as of 2026-12-17 (body: g1, g2, g3; 0 comments).
- `evidence-gaps:` the originating commits, their trailers and merging PRs, and the module's
  fix history: could-not-read (rehearsal: the case's commits are the harness's). Mutation
  maps: could-not-read (rehearsal: the page forbids listing the case directory). The
  originating brief's Evidence: absent (its Verify row 1 was re-run at as-of instead). Chain
  arrows: no baseline. Each incident's `introduced-by`, `known-scope` and `source-revisions`:
  `unknown` in the class issue.

## 1. Intent

Read: `sed -n '/^## Intent/,/^## What happened/p' <investigation>` and
`grep -E '^(divergence|recommendation|supersedes):' <investigation>` (the latter prints
`divergence: intent-changed`, `recommendation: redesign`; `supersedes:` is in the Intent
section's reading record as `none`).

observed: the brief and `DR-rehearsal-windowcap` (both 2026-06-02) decide that "the cap counts
every attempt, admitted or refused, so the count matches what the downstream meter bills". The
ruling of 2026-10-14, by the DR's design-approval authority, says: "From that date a refused
attempt is to consume nothing from the window."

read as (the investigation's C2, C3): `intent-changed`. The reconciled intent the refactor codes
against is the brief's facts with the counting fact replaced by the ruling:

- `Allow` admits while the window's count of admitted writes is below `Cap`, and refuses
  otherwise.
- **A refused attempt consumes nothing from the window**: only an admitted write is counted
  (ruling 2026-10-14; the DR amendment in this change records it).
- `Reset` opens a new window: the count returns to zero.
- `Cap` may change inside a window; the new value applies from the next `Allow`, against the
  count the window already holds.
- A `Cap` of zero or below admits nothing.
- A `Window` is not safe for concurrent use.
- Not a security control; guards no trust boundary.

Where the brief and the code disagree with the ruling (both count refused attempts), the
investigation decided the ruling is right (A1: the ruling binds although the DR was not
amended).

Reuse check: `git diff --name-only d099dbe1e4449755b96022bc8de9b35c9422a5c4 d099dbe1e4449755b96022bc8de9b35c9422a5c4 -- <module> <dependency-references>`
printed nothing: the investigation's as-of and this oracle's `pinned-source` are the same
revision. No `revalidated:` line is owed.

## 2. Failure modes

Reads: `gh issue view 9128 --comments` (body g1, g2, g3; 0 comments);
`grep -lE '^affects:.*"rehearsal-windowcap/01"' docs/streams/findings/*.md` (none);
`git grep -n 'regression: .*#9128' -- '*_test.go'` and `git grep -n 'regression: .*class #9128' -- '*_test.go'`
(none at `pinned-source`). Each failure mode had no tagged test, so this change writes one per
group, tagged `// regression: class #9128`, before the refactor; each fails at `pinned-source`.

| ref | what broke | test | package |
|---|---|---|---|
| class #9128 g1 | three refused retries, then `Cap` raised by three: the window admitted three fewer writes than the raised budget allowed | TestRaiseAfterRetriesAdmits | tools/desk/internal/testledger/testdata/rehearsal/complete |
| class #9128 g2 | a refused burst at the start of a window, then a raise of `Cap`: later writes refused while the meter showed budget unspent | TestRaiseAfterBurstAdmits | tools/desk/internal/testledger/testdata/rehearsal/complete |
| class #9128 g3 | one refused attempt, then `Cap` raised by one: no further write admitted | TestRaiseByOneAfterRefusal | tools/desk/internal/testledger/testdata/rehearsal/complete |

## 3. Current behaviour

Reads: the owner is the brief's `Owner:` line (`windowcap`, S-rehearsal-windowcap), the
package at the module root; `docs/contracts.md` holds no row for it (rehearsal page). Surface,
from `go -C tools/desk/internal/testledger/testdata/rehearsal/complete doc -all .`: `type Window`
(exported field `Cap`), `func New`, `(*Window) Allow`, `(*Window) Reset`. One characterization
test per observable behaviour, each asserting what the code does at `pinned-source` and passing
there; each carries
`// characterization: tools/desk/internal/testledger/testdata/rehearsal/complete docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md`.
The brief's concurrency fact ("not safe for concurrent use") is the absence of a guarantee,
not a behaviour a test can assert, so it has no row; the refactor keeps it in the doc comment.

| test | verdict | reason | maps to |
|---|---|---|---|
| TestCharAllowWithinCap | keep | the first `Cap` writes of a window are admitted: brief fact "`Allow` admits the first `Cap` attempts of a window" | rehearsal-windowcap/01 facts; S-rehearsal-windowcap |
| TestCharAllowRefusesOverCap | keep | a write past `Cap` is refused: brief fact "refuses every attempt after them" | rehearsal-windowcap/01 facts; S-rehearsal-windowcap |
| TestCharResetOpensWindow | keep | `Reset` opens a new window: brief fact "`Reset` opens a new window: the count returns to zero" | rehearsal-windowcap/01 facts |
| TestCharRefusedWriteIsCounted | drop | a refused attempt is counted, so a later raise of `Cap` admits nothing: the ruling of 2026-10-14 says a refused attempt is to consume nothing, and class #9128 g1-g3 are this behaviour | ruling-rehearsal-windowcap (2026-10-14); class #9128 g1, g2, g3 |
| TestCharNewSetsCap | keep | `New(limit)` returns a window whose exported `Cap` is limit: brief fact "`Cap` is an exported field" | rehearsal-windowcap/01 facts; S-rehearsal-windowcap |
| TestCharZeroCapAdmitsNothing | keep | a `Cap` of 0 or -1 refuses the first write: brief fact "A `Cap` of zero or below admits nothing" | rehearsal-windowcap/01 facts |
| TestCharCapRaiseAppliesNext | keep | raising `Cap` inside a window admits the next write and refuses past the new value: brief fact "the new value applies from the next `Allow`" | rehearsal-windowcap/01 facts |
| TestCharCapLowerAppliesNext | keep | lowering `Cap` below the count already held refuses the next write: brief fact "against the count the window already holds" | rehearsal-windowcap/01 facts |

Residue (`Residue` over this section): 0 rows. Every row is `keep` or `drop` with a source, so
no `needs-decision` ask is filed.

## 4. Invariants

Reads: `grep -n '^| S-' docs/contracts.md | grep -F '<module>'` and the `R-` rows: not read
(the rehearsal page: `docs/contracts.md` holds no rows for the case; the brief's `Owner:` line
stands in). `git grep -n '// semantic: S-rehearsal-windowcap'` at `pinned-source`: no match.
observed: the owner carries no `// semantic:` marker at `pinned-source`; acceptance row 5 needs
one, so the refactor adds `// semantic: S-rehearsal-windowcap` above `type Window`.
`go -C tools/desk test ./internal/arch/ -count=1` at `pinned-source`: `ok`.
Weight at `pinned-source` (`go -C tools/desk test ./internal/weight/ -run TestPrintWeight -count=1 -v`
with `-args -rev=d099dbe1e4449755b96022bc8de9b35c9422a5c4`): `verbs=73 flags=719 refusals=1821
ruletext=9460 golines=310051`. The refactor adds no verb, flag or refusal.

Invariants the refactor must hold, each with the observable that shows it and the row that
checks it:

- every `keep` row of §3 still passes: acceptance row 4;
- every failure-mode test of §2 passes (red at `pinned-source`): acceptance rows 2 and 4;
- the exported surface is unchanged (`Window.Cap`, `New`, `Allow`, `Reset`, same signatures):
  the §3 tests compile against it (acceptance row 4);
- the owner is declared by its marker: acceptance row 5.

## 5. Acceptance

Filled for this module; `<merge-base>` is d099dbe1e4449755b96022bc8de9b35c9422a5c4 (the run's
branch is cut from it and no merge has moved it) and `<N>` the draft PR's number, both copied
into the design brief's Verify table. The module is under `testdata/`, so row 4's ledger
command carries `-under=<module>`.

| # | Command | Expect |
|---|---------|--------|
| 1 | divergence lines agree, and `git diff --name-only <pinned-source> <merge-base> -- <module> <dependency-references>` has no unrevalidated path | exactly `SOURCES-READ` |
| 2 | the §2 test cells | no `EMPTY-TEST`; the three tests print |
| 3 | the §3 verdict counts and the PR body's `## Oracle` match | `7 keep`, `1 drop`, then `ORACLE-VERBATIM` |
| 4 | the module's tests, then the ledger with `-under=<module>` | `0 10`, then one `retired-trailed` line for `TestCharRefusedWriteIsCounted` with reason `accident per oracle §3` |
| 5 | arch tests, then the marker count at the candidate | `ok`, then `1` |

The literal commands are the design brief's Verify table
(`tools/desk/internal/testledger/testdata/rehearsal/complete/brief-02-count-admitted-writes.md`).

## 6. Residue

0 rows: zero asks. No `needs-decision` issue is filed for this oracle.
