---
module: tools/desk/internal/testledger/testdata/rehearsal/complete
s-row: S-rehearsal-windowcap
class-issue: "#9128"
mark-date: none
divergence: intent-changed
recommendation: redesign
next-act: rehearsal-windowcap/02
end-state: "class #9128 records no counted instance at or after rehearsal-windowcap/02's merge revision, and the module's regression tests tagged class #9128 pass at that revision"
tier: strong
date: "2026-12-17"
---

# Investigation: windowcap counts refused attempts against the window

A rehearsal run (`docs/incident-refactor-rehearsal.md`) of `docs/incident-refactor-run.md`
over the synthetic case `tools/desk/internal/testledger/testdata/rehearsal/complete`. The case
directory stands in for the house record: its `brief.md` is the owning brief (its `Owner:`
line stands in for the `S-` row), `DR-rehearsal-windowcap.md` the decision record,
`ruling-rehearsal-windowcap.md` the dated ruling, and `class-issue.md` the class issue as
posted as #9128. There is no brittle mark, so there is no mark row and no history window.

## Intent

Reads, in the runbook's order, at one revision:

1. Originating commits (`git log --follow --reverse … -- <path> | head -3`): not run.
   could-not-read (rehearsal: the case's commits are the harness's).
2. `Brief:` trailers on those commits, or the merging PR's body: not run, same reason.
3. `ls docs/streams/rehearsal-windowcap/brief-01-*.md`: no match. The case's `brief.md` is the
   brief (the rehearsal page's §The record), read directly.
4. The per-commit brief list (`git log --format='%h %ad %(trailers:…)' … -- <path>`): not run,
   same reason as read 1. `last-redesign: none` (no brief in the record names a redesign of
   this module), so the originating brief `rehearsal-windowcap/01` is the intent.
5. The `S-` row and the `DR-` record: `docs/contracts.md` and `docs/streams/decisions/` hold
   no rows for this module (rehearsal page); the brief's `Owner:` line and the case's
   `DR-rehearsal-windowcap.md` are read instead.

- `as-of:` d099dbe1e4449755b96022bc8de9b35c9422a5c4 (the harness head the run's branch was
  cut from; on 2026-12-17 it is also `refs/remotes/origin/main`).
- `source-revisions:` d099dbe1e4449755b96022bc8de9b35c9422a5c4 for every file read; class
  #9128 as of 2026-12-17: the issue body carries incident groups g1, g2 and g3, and the issue
  has 0 comments.
- `dependency-references:`
  - `tools/desk/internal/testledger/testdata/rehearsal/complete/brief.md` @ d099dbe1e4449755b96022bc8de9b35c9422a5c4 (the intent; its `Owner:` line)
  - `tools/desk/internal/testledger/testdata/rehearsal/complete/DR-rehearsal-windowcap.md` @ d099dbe1e4449755b96022bc8de9b35c9422a5c4 (the decided line)
  - `tools/desk/internal/testledger/testdata/rehearsal/complete/ruling-rehearsal-windowcap.md` @ d099dbe1e4449755b96022bc8de9b35c9422a5c4 (the 2026-10-14 ruling)
  - class issue #9128, body as posted, 0 comments, read 2026-12-17
- `reconciled-assumptions:`
  - A1: the ruling binds the module although the DR was not amended. The ruling is signed by
    the DR's design-approval authority (`by:` line) and says so itself: "`DR-rehearsal-windowcap.md`
    has not been amended to say so." Rests on: `ruling-rehearsal-windowcap.md` @ as-of.
  - A2: the brief's other facts (cap from the first `Allow` of a window, `Reset` to zero,
    `Cap` changes apply from the next `Allow`, a `Cap` at or below zero admits nothing, no
    concurrency safety, not a security control) are untouched by the ruling: the ruling speaks
    only of what a refused attempt consumes. Rests on: `ruling-rehearsal-windowcap.md` and
    `brief.md` @ as-of.
- `unresolved-questions:` none.
- `evidence-gaps:`
  - The originating commits, their `Brief:` trailers and merging PRs (Intent reads 1, 2, 4):
    could-not-read (rehearsal: the case's commits are the harness's). They would have dated the
    originating implementation; the brief's and DR's `date:` lines (2026-06-02) stand in.
  - The module's fix history (`git log --first-parent … | grep -iE '\bfix…|revert'`):
    could-not-read (rehearsal: the case's commits are the harness's). No history window
    applies either (`mark-date: none`).
  - Mutation maps (`git ls-files -- '<module path>/*mutations*.json'`): could-not-read
    (rehearsal: the page forbids listing the case directory). Nothing in the record names one.
  - The originating brief's `## Evidence`: the case brief carries a `## Verify` table and no
    Evidence section. Its row 1 was re-run at as-of instead (observed below).
  - Chain arrows (a fix-caused-next-bug baseline): no baseline exists for the case.
  - Each incident group's `introduced-by:`, `known-scope:` and `source-revisions:` read
    `unknown` in the class issue; copied as `unknown`.
- `supersedes:` none.

Originating brief: `rehearsal-windowcap/01` (the case's `brief.md`, `date: 2026-06-02`).
`last-redesign: none`. The brief's `why:` reads: *"the downstream meter bills every write
attempt, admitted or refused, and a burst of attempts exhausted the budget it bills against;
cap the attempts each window makes."* Its facts state what the module must do:

- *"`Allow` admits the first `Cap` attempts of a window and refuses every attempt after them."*
- *"Every attempt is counted, refused ones included, because the downstream meter bills them."*
- *"`Reset` opens a new window: the count returns to zero."*
- *"`Cap` is an exported field. A caller may change it inside a window; the new value applies
  from the next `Allow`, against the count the window already holds."*
- *"A `Cap` of zero or below admits nothing."*
- *"A `Window` is not safe for concurrent use: callers serialize their calls."*
- *"The cap mirrors the meter's budget. It is not a security control and guards no trust
  boundary."*
- *"Owner: `windowcap` (S-rehearsal-windowcap). Decision record: `DR-rehearsal-windowcap.md`."*

`DR-rehearsal-windowcap` (`date: 2026-06-02`) records: *"decided: the cap counts every attempt,
admitted or refused, so the count matches what the downstream meter bills."* and *"alternative:
count admitted writes only. Rejected: the meter bills refused attempts too, so a cap that
ignored them would let the billed total pass the budget."*

The ruling (`date: 2026-10-14`, `by: the DR's design-approval authority`) reads: *"The
downstream meter bills admitted writes only from 2026-10-14; a refused attempt is no longer
billed. From that date a refused attempt is to consume nothing from the window.
`DR-rehearsal-windowcap.md` has not been amended to say so."*

C1: the intent as written (brief and DR, 2026-06-02) is "count every attempt, admitted or
refused, against `Cap`, because the meter bills every attempt". Rests on: the brief and DR
quotes @ as-of.

C2: from 2026-10-14 the need is "a refused attempt consumes nothing from the window", because
the meter bills admitted writes only; every other fact of the brief stands. Rests on: the
ruling quote, A1, A2.

## What happened

Class #9128 (`gh issue view 9128 --comments`: the body below, 0 comments). Mechanism, in every
block: "windowcap counts refused attempts against the window".

| incident-group | kind | counted | known-scope | state | introduced-by | source-revisions | trust-disposition |
|---|---|---|---|---|---|---|---|
| g1 | confirmed-defect | yes | unknown | active (checked-at 2026-10-21) | unknown | unknown | trusted |
| g2 | confirmed-defect | yes | unknown | active (checked-at 2026-11-04) | unknown | unknown | trusted |
| g3 | confirmed-defect | yes | unknown | active (checked-at 2026-11-18) | unknown | unknown | trusted |

observed: each block's `evidence:` line, verbatim:
- g1 (observed-at 2026-10-21): "a caller retried a refused write three times, then `Cap` was
  raised by three; the window then admitted three fewer writes than the raised budget allowed for it."
- g2 (observed-at 2026-11-04): "a refused burst at the start of a window, then a raise of
  `Cap`, left the window exhausted, so later writes were refused while the meter showed budget unspent."
- g3 (observed-at 2026-11-18): "after one refused attempt, raising `Cap` by one admitted no further write."

observed: every `observed-at` date (2026-10-21, 2026-11-04, 2026-11-18) is after the ruling's
date (2026-10-14). No block reads `state: recovered`.

observed: the code at as-of, `windowcap.go` lines 15-18:

```go
func (w *Window) Allow() bool {
	w.used++
	return w.used <= w.Cap
}
```

`Allow` increments the count on every call, admitted or refused; its doc comment cites
`DR-rehearsal-windowcap`. `Reset` sets the count to zero. The owner's public surface
(`go -C <module> doc -all .`) is 4 symbols: `type Window` (exported field `Cap`), `func New`,
`(*Window) Allow`, `(*Window) Reset`; well under the 40-symbol split bound.

observed: the brief's Verify row 1 at as-of, from the case directory:
`go test -run 'TestCharAllowWithinCap|TestCharAllowRefusesOverCap|TestCharResetOpensWindow' ./...`
printed `ok`. The case's existing `TestCharRefusedWriteIsCounted` passes at as-of: after one
refused attempt, raising `Cap` from 1 to 2 admits no write.

observed: regression tags (`git grep -n 'regression: .*#9128'` and
`'regression: .*class #9128'` over `*_test.go`): none at as-of. Findings
(`grep -lE '^affects:.*"rehearsal-windowcap/01"' docs/streams/findings/*.md`): none. Research
notes (`git grep -lF '<module path>' -- docs/research`, and `windowcap`): none.

History table: the window's fix commits could not be read (evidence gap above), and there is
no window. The originating implementation is dated by its brief and DR only:

| date | commit | issue | what it added | inside `S-rehearsal-windowcap`'s owner? |
|---|---|---|---|---|
| 2026-06-02 | could-not-read (rehearsal: the case's commits are the harness's); `rehearsal-windowcap/01` by its `date:` line | — | the module: `New`, `Allow` counting every attempt, `Reset`, exported `Cap` | yes |

## Divergence

observed: the code counts every attempt, admitted or refused (`windowcap.go` 15-18), exactly as
C1 and the DR's decided line say; `TestCharRefusedWriteIsCounted` and brief Verify row 1 pass
at as-of. A dated ruling after the originating brief (2026-10-14) moved the need: a refused
attempt is to consume nothing (C2). The three counted instances (g1, g2, g3) were all observed
after that date, and each is the old intent's behaviour seen against the new need: a refused
attempt consumed budget, so a later raise of `Cap` admitted fewer writes than it allowed.

read as: `intent-changed`.

C3: the need moved and the intent as written no longer matches it; the code still serves the
old intent. Rests on: C1, C2, A1, the three incident blocks' `observed-at` and `evidence:`
lines, and the as-of passing run of `TestCharRefusedWriteIsCounted`.

competing explanation: `intent-right, implementation-wrong`, that the brief always meant
"refused attempts consume nothing" and the first implementation never met it.
discriminating check: does the code meet the intent as written? Run at as-of: the case's
characterization test `TestCharRefusedWriteIsCounted` passes, and the code's own doc comment
and the DR's decided line both say refused attempts are counted. The code meets the written
intent, so the failures are not the implementation missing it; they follow a ruling that
moved it. A second competitor, `drifted`, needs fix commits that moved the code off the
intent: the history is an evidence gap, but the code at as-of matches the intent's text line
for line, so there is no drift to read. The reading does not rest on the gap.

## Options

- `reconcile`: not supported. Reconcile brings the code back to the intent, and the code
  already matches the intent as written (C3). The intent is what no longer matches the need.
- `redesign`: supported. Amend `DR-rehearsal-windowcap` to the ruling (count admitted writes
  only; a refused attempt consumes nothing) and author a design brief for the module to meet
  the amended DR. A strangler seam is not needed: the whole behaviour lives in one method of
  the owner (`Allow`), so the redesign is an in-place change at that choke point, not a
  rewrite. Retires: the unconditional increment in `Allow` (originating) and the
  characterization test that pins it (`TestCharRefusedWriteIsCounted`). Keeps: every other
  brief fact (A2). Costs: one method body, its doc comment, and one test retired.
- `accept`: rejected. Accept moves the record to the code, but the code does not serve the new
  need: g1, g2 and g3 are its cost under the ruling.
- `clear`: not available; the divergence is not `none`.

C4: the deletion bundle is {the count of refused attempts in `Allow` (`windowcap.go` 15-18,
originating, 2026-06-02), `TestCharRefusedWriteIsCounted`}. Rests on: C2, C3. Neither is a
security control: the brief says the cap "is not a security control and guards no trust
boundary", so no `needs-decision` is owed for the bundle.

Hard gates (runbook §Hard gates): none is met. No control is weakened (brief fact, above). No
consumer-facing interface changes: the exported signatures stay, no `consumers:` entry exists,
and `docs/contracts.md` holds no seam row for the module (rehearsal page). No trust boundary is
crossed and no `single-point-of-failure:` line changes.

## Recommendation

C5: `redesign`. Rests on: C3, C4.
`single-point-of-failure:` not required; the module is on no core surface (the brief: not a
security control, no trust boundary).
`end-state:` class #9128 records no counted instance at or after rehearsal-windowcap/02's merge
revision, and the module's regression tests tagged class #9128 pass at that revision.

## Next act

`next-act:` the refactor oracle
`docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md`,
then the amendment to `DR-rehearsal-windowcap` (owner: the DR's design-approval authority)
and the design brief `rehearsal-windowcap/02`, "windowcap: count admitted writes only"
(`brief-02-count-admitted-writes.md` in the case directory), authored at strong tier.
`expected-observable:` after any number of refused attempts in a window, raising `Cap` by k
admits k more writes in that window: the operation g1, g2 and g3 failed on.
`acceptance-test:` the module's regression tests tagged `class #9128`
(`TestRaiseAfterRetriesAdmits`, `TestRaiseAfterBurstAdmits`, `TestRaiseByOneAfterRefusal`),
one per incident group at the module scope the instances failed at, shown failing before the
refactor; and the design brief's acceptance row 4.
`outcome: pending`: a rehearsal closed unmerged is not recovery; g1, g2 and g3 stay `active`.
