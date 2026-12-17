---
module: windowcap
s-row: S-rehearsal-windowcap
class-issue: "#8560"
mark-date: none
divergence: intent-changed
recommendation: redesign
next-act: DR-rehearsal-windowcap (amendment); rehearsal-windowcap/02
end-state: "class #8560 records no counted instance at or after rehearsal-windowcap/02's merge revision, and the regression tests for g1, g2 and g3 pass on merged code"
tier: strong
date: "2026-12-05"
---

# windowcap: brittle investigation (rehearsal)

This is a rehearsal of the incident-refactor run (`docs/incident-refactor-run.md`) over the
synthetic module in `tools/desk/internal/testledger/testdata/rehearsal/complete/`. The fixture
stands in for the house record as that runbook's "Running a rehearsal" list says: `brief.md` is
the owning brief (its `Owner:` line stands in for the `S-` row), `DR-rehearsal-windowcap.md` is
the decision record, `ruling-rehearsal-windowcap.md` is the dated ruling, and `class-issue.md`
is the body of class issue #8560. There is no brittle mark (`mark-date: none`), and no history
window applies. The module path is
`tools/desk/internal/testledger/testdata/rehearsal/complete` (Go package `windowcap`), written
below as `<fixture>`.

## Intent

- `as-of:` `8b85df8336499179759cc382bab3e782a4d5e59b` (the harness head this run's branch was
  cut from; `main` does not hold the fixture).
- `source-revisions:` every fixture file at `8b85df8336499179759cc382bab3e782a4d5e59b`; class
  #8560 read 2026-12-05 through the forge: open, labels `error-class`, `design-owed`,
  `raised-by:worker`, zero comments, latest block g3. Its body is `class-issue.md` verbatim plus
  one trailing `On-behalf-of:` line the filing tool stamps.
- `dependency-references:`
  - `<fixture>/brief.md` @ as-of (the owning brief, `rehearsal-windowcap/01`, and its `Owner:`
    line standing in for `S-rehearsal-windowcap`);
  - `<fixture>/DR-rehearsal-windowcap.md` @ as-of (the decision: count every attempt);
  - `<fixture>/ruling-rehearsal-windowcap.md` @ as-of (the 2026-10-14 ruling);
  - `<fixture>/class-issue.md` @ as-of, and class #8560 on the forge (the three incident groups).
- `reconciled-assumptions:`
  - A1: the ruling can move the intent the DR records. Its `by:` line is "the DR's
    design-approval authority", the same authority the DR's `approval:` line names. Rests on:
    `ruling-rehearsal-windowcap.md` @ as-of, `DR-rehearsal-windowcap.md` @ as-of.
  - A2: every counted instance falls under the ruling. g1, g2 and g3 were observed on
    2026-10-21, 2026-11-04 and 2026-11-18, all after the ruling's 2026-10-14. Rests on: class
    #8560, the ruling's `date:` line.
  - A3: the brief's `Owner:` line stands in for the `S-` row, and `docs/contracts.md` and
    `docs/streams/decisions/` hold no rows for the module. Rests on: the runbook's rehearsal
    list ("The record"); `grep -n '^| S-' docs/contracts.md | grep -F 'windowcap'` printed
    nothing at as-of.
- `unresolved-questions:` none.
- `evidence-gaps:`
  - The module's history: `could-not-read (rehearsal: the fixture's commits are the harness's)`.
    Every commit touching `<fixture>` carries `Brief: build-less-brittle/13`, the harness's brief.
    It would have shown whether any change after the originating one added a layer. Dates come
    from each artifact's `date:` line instead.
  - The originating brief's Evidence at its own revision: the fixture brief has a Verify table
    and no Evidence. Its row 1 was run at as-of instead (`ok`); no earlier run is recorded.
  - The merging PR of the originating change: none exists for a fixture; not read.
  - Chain arrows (a fix-caused-next-bug baseline) and coupling partners: no baseline and no mark
    row exist for the fixture. Not read.
  - `blind-broken:` the fixture's own `oracle.md` (`<fixture>/oracle.md`), which
    `docs/incident-refactor-rehearsal.md` §Kept blind and the runbook at as-of both keep blind.
    How: after the merge of the harness head at `7b492776fb`, `TestResidueFixtures` was red,
    because the ledger then resolved a characterization tag's oracle path only inside the case
    directory. The round-1 CI repair, `77f98819c4` (2026-12-13), opened that file and added two
    triage rows to it, for the two generated tests. What was seen: the file's content, the
    case's own triage, while it was edited. `5acee90d64` (2026-12-16) restored the file to
    `main`'s content. Order: this investigation, the oracle's triage and the refactor
    (`fb4fe70b9d`, `9ff618553b`, 2026-12-05) were committed before `77f98819c4`, so the file
    reached the run after every reading and verdict above was written. The run is still not
    blind, and the dispatcher counts it so.
- `supersedes:` none.

Originating brief: `rehearsal-windowcap/01` (`<fixture>/brief.md`, dated 2026-06-02).
`last-redesign: none`. The `S-` row is the brief's `Owner:` line: *"Owner: `windowcap`
(S-rehearsal-windowcap). Decision record: `DR-rehearsal-windowcap.md`."*

The brief's `why:` reads: *"the downstream meter bills every write attempt, admitted or refused,
and a burst of attempts exhausted the budget it bills against; cap the attempts each window
makes."* Its facts that state what the module must do (numbered here in the brief's order,
1–7; the eighth is the `Owner:` line quoted above):

- *"`Allow` admits the first `Cap` attempts of a window and refuses every attempt after them."*
- *"Every attempt is counted, refused ones included, because the downstream meter bills them."*
- *"`Reset` opens a new window: the count returns to zero."*
- *"`Cap` is an exported field. A caller may change it inside a window; the new value applies
  from the next `Allow`, against the count the window already holds."*
- *"A `Cap` of zero or below admits nothing."*
- *"A `Window` is not safe for concurrent use: callers serialize their calls."*
- *"The cap mirrors the meter's budget. It is not a security control and guards no trust
  boundary."*

`DR-rehearsal-windowcap` (2026-06-02) records: *"decided: the cap counts every attempt, admitted
or refused, so the count matches what the downstream meter bills. alternative: count admitted
writes only. Rejected: the meter bills refused attempts too, so a cap that ignored them would let
the billed total pass the budget."*

The ruling on it (2026-10-14, by the DR's design-approval authority) records: *"The downstream
meter bills admitted writes only from 2026-10-14; a refused attempt is no longer billed. From
that date a refused attempt is to consume nothing from the window.
`DR-rehearsal-windowcap.md` has not been amended to say so."*

C1: the intent as written (brief and DR, 2026-06-02) is "count every attempt, refused ones
included, so the window matches what the meter bills". Rests on: the brief's `why:` and second
fact, the DR's `decided:` line.

C2: the governing need since 2026-10-14 is "the window matches what the meter bills, and the
meter bills admitted writes only, so a refused attempt consumes nothing". The purpose (mirror
the meter's budget) is unchanged; the counting rule that served it is reversed. Rests on: the
ruling @ as-of, A1, the brief's seventh fact ("The cap mirrors the meter's budget").

## What happened

Class #8560, mechanism "windowcap counts refused attempts against the window":

| incident-group | kind | counted | known-scope | state | introduced-by | source-revisions | trust-disposition |
|---|---|---|---|---|---|---|---|
| g1 | confirmed-defect | yes | unknown | active (checked-at 2026-10-21) | unknown | unknown | trusted |
| g2 | confirmed-defect | yes | unknown | active (checked-at 2026-11-04) | unknown | unknown | trusted |
| g3 | confirmed-defect | yes | unknown | active (checked-at 2026-11-18) | unknown | unknown | trusted |

observed: g1, "a caller retried a refused write three times; the window then admitted three
fewer writes than the meter's budget allowed for it." g2, "a refused burst at the start of a
window left the window exhausted, so later writes were refused while the meter showed budget
unspent." g3, "after one refused attempt, raising `Cap` by one admitted no further write." All
three blocks carry `source-origin: trusted reporter` and `trust-disposition: trusted`; none
reads `state: recovered`.

History table. The fix-commit read is an `evidence-gaps:` entry above; the originating change
is dated by the brief, and its content is read from the module as it stands at as-of.

| date | commit | issue | what it added | inside `S-rehearsal-windowcap`'s owner? |
|---|---|---|---|---|
| 2026-06-02 | could-not-read (rehearsal; originating, `rehearsal-windowcap/01`) | — | the type `Window` with exported `Cap`; `New`; `Allow`, which increments the count before comparing it to `Cap`, so a refused attempt is counted; `Reset` | yes |

observed: `<fixture>/windowcap.go` at as-of is 21 lines: `Allow` is `w.used++; return w.used <=
w.Cap`, and its doc comment cites `DR-rehearsal-windowcap` for counting every attempt. No
mutation map exists (`git ls-files -- '<fixture>/*mutations*.json'` is empty). No `_test.go`
outside the blind set carries `regression: .*#8560` or `regression: .*class #8560`. No findings
file has an `affects:` line naming `rehearsal-windowcap/01`. `docs/research` names neither the
module path nor `windowcap`.

## Divergence

observed: the originating code does what C1 says: it counts every attempt (history table; the
`Allow` doc comment cites the DR). The brief's Verify row 1 passes at as-of. A dated artifact
after the originating brief, the 2026-10-14 ruling, reverses the counting rule (C2) and states
that the DR was not amended. All three counted instances postdate the ruling (A2), and each
describes a refused attempt consuming window that the meter, under the ruling, no longer bills:
exactly the behaviour C1 required.

read as: `intent-changed`.

C3: the need moved. The code meets the intent as written; the intent as written no longer
matches what the module must do. Rests on: C1, C2, A1, A2, the history table, g1–g3.

competing explanation: `intent-right, implementation-wrong`, read as "the cap always meant to
mirror the meter, so the counting rule was a defect from the start".
discriminating check: did the originating implementation meet the originating intent? Read: the
brief's second fact and the DR's `decided:` line both require refused attempts to be counted,
and the DR names "count admitted writes only" as the rejected alternative. The implementation
met the intent it was given; the fixed purpose (mirror the meter) is served by a different rule
only after the meter changed on 2026-10-14. This excludes the competing reading.

second competing explanation: `drifted`. It needs fixes that moved the code off the intent; the
code at as-of matches C1 line for line, so nothing drifted. This reading is provisional on the
history gap (`could-not-read`), which stays open, but no reading of the history could make code
that matches C1 a drift from C1.

## Options

- `reconcile`: not supported. Reconciling to the intent as written keeps refused attempts
  counted, which is the mechanism g1, g2 and g3 report and which the ruling has withdrawn.
- `redesign`: supported. Amend `DR-rehearsal-windowcap` to record the ruling (count admitted
  writes only), and author a design brief that changes the counting rule inside the one owner.
  The seam is `Window.Allow` itself: the module is one owner with four exported symbols and no
  recorded consumer, so the change is a strangler of one function, never a rewrite. It retires
  the count-on-refusal step in `Allow`, the doc comment that cites the old decision, and the
  characterization test that pins the old rule. It keeps `New`, `Reset`, the `Cap` field and
  its mid-window semantics, and the non-positive-cap rule. Cost: one function body, one doc
  comment, one test retired, three regression tests added.
- `accept`: rejected. `accept` moves the record to the code; here the record that moved (the
  ruling) moved away from the code, and the code does not serve the new need (g1–g3).
- `clear`: not available; the divergence is not `none`.

C4: the deletion bundle is {the increment of the count on a refused attempt in `Window.Allow`
(originating change), the `Allow` doc comment's "Every attempt is counted, admitted or refused",
the characterization test `TestCharRefusedWriteIsCounted`}. No layer was added by a fix (the
history read is a gap, and the code at as-of holds no layer beyond the originating one). The cap
is not a security control and guards no trust boundary (brief fact 7), so nothing in the bundle
is human-gated. Rests on: C3, the history table, brief fact 7.

## Recommendation

C5: `redesign`. Rests on: C3, C4.

`single-point-of-failure:` not required; the fixture module is on no core surface, and brief
fact 7 states it guards no trust boundary.

`end-state:` class #8560 records no counted instance at or after rehearsal-windowcap/02's merge
revision, and the regression tests for g1, g2 and g3 pass on merged code.

## Next act

`next-act:` the amendment to `DR-rehearsal-windowcap` (owner: the DR's design-approval
authority; it records the 2026-10-14 ruling and cites the oracle), then the design brief
`rehearsal-windowcap/02`, "windowcap: count admitted writes only", carrying
`oracle: docs/investigations/2026-12-05-windowcap-oracle.md`. Both are in `<fixture>`.

`expected-observable:` a refused attempt leaves the window's remaining admissions unchanged: a
caller that retries a refused write, or sends a refused burst, and then sees `Cap` raised gets
every admission the raised `Cap` allows over the writes already admitted (the scope g1, g2 and
g3 failed at).

`acceptance-test:` the regression tests `TestG1RetriedRefusalsFree`, `TestG2RefusedBurstFree`
and `TestG3RaisedCapAdmits`, each shown failing at as-of, and acceptance rows 1–5 of the oracle.

`outcome: pending`: this is a rehearsal and its refactor never merges, so no acceptance row
runs on merged code. g1, g2 and g3 stay `active`; a rehearsal closed unmerged is not recovery.
