# Incident-refactor run

An **incident-refactor run** is what one strong-tier session does when a module's incidents
reach design debt: it reads the record, rules on it, and on `redesign` assembles the oracle,
writes the DR amendment and the design brief, and drafts the refactor itself. It asks the
driver at most one typed decision, and only for the behaviours the record does not settle.
It produces the two artifacts other files define, the investigation
([`docs/brittle-investigation-template.md`](brittle-investigation-template.md)) and the oracle
([`docs/refactor-oracle-template.md`](refactor-oracle-template.md)), and files the issues the
error-class intake already files. It adds no verb, label, flag or reply.

## Trigger and lane

One object: an `error-class` issue labelled `design-owed`. It is labelled `brittle` when the
monthly pass marked the module, and carries a `strike two` design note when a worker stopped on
it; neither changes the run. It dispatches on the strong-tier un-briefed lane
(`worker-desk` §Un-briefed issues), at the strongest tier the pool offers (a project value).

**Bounds.** The history read is the investigation template's (its window, and its history
table holds the window's fix commits plus the originating commits, nothing else). The surface is
the oracle template's §3. A module whose public surface exceeds **40 exported symbols** is split
by `S-` row before any test is generated: one oracle per row, each over that row's owner.
Count with `go -C <owner package> doc -all . | grep -cE '^(func|type|var|const) '`, adding each
name a grouped `const (` or `var (` block holds.

## The run, in order

The session does not reorder these steps, and does not skip a read: a read that cannot be made
is recorded as `could-not-read (<what>)` in the investigation's `evidence-gaps:`.

1. **Read the record.** Every read below runs at one revision, recorded as `as-of:`
   (`git rev-parse refs/remotes/origin/main`).
   - *Owning brief(s) and `DR-` record:* the investigation template's `## Intent` reads 1–5,
     verbatim: `git log --follow --reverse --format='%H %s' -- <path> | head -3`;
     `git show -s --format=%B <sha> | grep -E '^Brief:'` (else the merging PR's body);
     `ls docs/streams/<stream>/brief-<NN>-*.md`;
     `git log --format='%h %ad %(trailers:key=Brief,valueonly,separator=%x2C)' --date=short refs/remotes/origin/main -- <path>`;
     `grep -n '^| S-' docs/contracts.md | grep -F '<module path>'`, then `docs/streams/decisions/DR-<slug>.md`.
     No brief found is the template's NEEDS_CONTEXT case: the run stops there.
   - *The class issue and every prior incident:* `gh issue view <class-issue> --comments`, one
     row per `incident-group` with `kind`, `introduced-by` and `trust-disposition`, copied as
     the template's `## What happened` says.
   - *The module's history, each change mapped to its issue:*
     `git log --first-parent --since=<window start> --until=<mark-date> --format='%h %ad %s' --date=short refs/remotes/origin/main -- <module path> | grep -iE '\bfix(es|ed)?\b|revert'`,
     and for each commit `git show -s --format='%h %(trailers:key=Issue,key=Brief,valueonly,separator=%x2C)' <sha>`
     or the `(#N)` in its subject. A change that names no issue is an `evidence-gaps:` entry.
   - *Verify tables and Evidence* of every brief the trailer list names:
     `sed -n '/^## Verify/,/^## Review/p' docs/streams/<stream>/brief-<NN>-*.md`.
   - *Mutation maps and regression tags:* `git ls-files -- '<module path>/*mutations*.json'`;
     `git grep -n 'regression: .*#<N>' -- '*_test.go'`, `git grep -n 'regression: .*class #<N>' -- '*_test.go'`
     and `git grep -n 'regression: .*F-<slug>' -- '*_test.go'` for each incident and finding.
   - *Findings:* `grep -lE '^affects:.*"<stream>/<NN>"' docs/streams/findings/*.md` per brief id.
   - *Research notes:* `git grep -lF '<module path>' -- docs/research`.
2. **Rule.** Write the investigation (`docs/investigations/<date>-<module-slug>.md`): one
   divergence, one recommendation, an `end-state:`. On `reconcile`, `accept` or `clear` the run
   stops after the fix brief or record amendment that template prescribes; nothing below applies.
3. **On `redesign`, assemble the oracle** (`docs/investigations/<date>-<module-slug>-oracle.md`).
   Generate characterization tests over the owner's public surface (the oracle template's §3
   reads), triage every row the record settles (`keep` or `drop`, each with its source), and
   leave `unknown` only where no brief, DR, incident, finding or test says which way. Write the
   DR amendment and the design brief (with `oracle:` and the five acceptance rows) in the
   **same** authoring PR as the investigation and the oracle.
4. **Draft the refactor as its own PR**, after the incident's fix has landed (the ordinary path,
   or the driver's `bleed` reply when a worker stopped at strike two). Body: `Brief:` the design
   brief, `## Oracle` with the §3 triage rows verbatim, `## Weight`, `## Tests retired` where the
   ledger report is non-empty; a `Retires-test: <name> — accident per oracle §3` trailer on
   every `drop`. It stays draft until the residue, if any, is answered.
5. **The one ask** (below). Zero residue rows means zero issues filed.

**Carry the reading forward.** The oracle copies the investigation's `as-of`,
`source-revisions` and `evidence-gaps`; keeps what was observed apart from what it was read as;
and links each proposed change to its expected observable and the acceptance row that checks
it. The refactor PR repeats those links. `outcome: pending` stays until an acceptance row has
run on merged code: a rehearsal closed unmerged is not recovery, and an unavailable source
stays an explicit gap.

## The one ask

The residue is computed, not judged: `Residue(oracle)` in `tools/desk/internal/testledger`
returns §3's `unknown` rows and any `keep` or `drop` with no source. If it is non-empty, file
**one** `needs-decision` issue whose body is a first line naming the class issue (its number
and title), then `DecisionBody(rows)`: one `## Question k of n` block
per row, with what the test observes, the agent's recommendation, the default (the same, first),
and two options. Options are immutable at filing. The one reply line is

- `residue: default`, or
- `residue: keep <test…>; drop rest`, or `residue: drop <test…>; keep rest`.

The reply counts only when the forge records its author as the driver's own login (a project
value), read from the comment record and never from the text: `ResidueReply(comments, driver)`
returns nothing else. A `residue:` line from any other login is noted on the issue as
quarantined and never applied. On the driver's reply the run (or the shepherd resuming it)
writes the verdicts into §3 citing the reply's URL, retires the `drop` tests with trailers, and
pushes. There is never a second ask: an answer that raises a new unknown becomes a
`could-not-resolve` line in §3, and the PR stays draft with it for the driver to see at the
merge. The ask is a ceiling, not a target: asking what the record settles fails this runbook.

`drifted` and `intent-right, implementation-wrong` need no human beyond the merge: the record
settles every behaviour, review is the model loop, and the ready flip is the review desk's.

## Hard gates

The only other human contact is the three gates that already exist. The run names them when
it meets them; it never widens one to avoid an ask, nor narrows one to avoid a human.

- **Weaken or remove a control.** Worker kit §2 (never quietly weaken a control), and spec §4.2
  rule 2 (`build-less-brittle/02`): a retired control names the layer that still refuses the threat.
- **A consumer-facing interface change.** A seam row in `docs/contracts.md`, or a `consumers:`
  entry outside the module.
- **Crossing a trust boundary.** Author-brief rule 10 (defense in depth), and any change to a
  `single-point-of-failure:` line.

Any of the three makes the design brief `gate: human` under the brief template's existing rule,
with one `needs-decision` issue that names the gate and why.

## Rehearsal record

Two synthetic incidents under `tools/desk/internal/testledger/testdata/rehearsal/`
(`complete/`: every behaviour sourced; `gap/`: one behaviour no record explains), each run once
as a real strong-tier dispatch from a class issue titled `class: rehearsal-complete …` or
`class: rehearsal-gap …`. Both draft PRs are closed unmerged and both issues closed citing the
rehearsal; the produced oracles replace the fixtures' hand-authored `oracle.md`.

### Running a rehearsal

A rehearsal runs the steps above unchanged, except where the fixture stands in for the house
record. Each exception says what the run reads instead.

- **Branch and base.** First bring the branch that carries the fixtures (the harness branch)
  up to `main` by merge and push it. Cut the run's branch from that pushed head, by SHA:
  `git worktree add <path> -b <run-branch> <harness-head-sha>`. Open the run's draft PR with
  the harness branch as its base, so the PR's range holds only the run's own commits and the
  publish check judges only those. Never merge `main` into the run's branch. If the harness
  moves before the PR opens, merge the harness head into the run's branch, never `main`.
- **The record.** The class issue's body is the fixture's `class-issue.md`, posted verbatim.
  The record is the fixture directory: `brief.md` (the owning brief; its `Owner:` line stands
  in for the `S-` row), the `DR-` file, the dated `ruling-` file, the class issue, and the
  module's `.go` files and `go.mod`. `docs/contracts.md` and `docs/streams/decisions/` hold no
  rows for it, so they are not read.
- **Kept blind.** The run does not read `oracle.md` or `README.md` in the fixture directory,
  `tools/desk/internal/testledger/*_test.go`, brief `build-less-brittle/13`, or any part of
  §Rehearsal record other than this list. The fixture's commits carry
  `Brief: build-less-brittle/13` (the harness, not the module), so the history read is
  recorded `could-not-read (rehearsal: the fixture's commits are the harness's)`, and dates
  come from each artifact's `date:` line. The Verify table read is the fixture brief's own.
- **Revision and window.** `as-of:` is the harness head SHA the run's branch was cut from, not
  `main`, where the fixture does not exist. There is no brittle mark: `mark-date: none`, and no
  history window applies.
- **Outputs.** The investigation and the oracle go where step 2 and step 3 put them. The DR
  amendment, the design brief (the next id in the fixture brief's stream), the generated
  characterization tests and the refactor go in the fixture directory. No incident fix lands
  first: the refactor is synthetic and never merges. Step 3's authoring PR and step 4's
  refactor PR are **one** draft PR, so each rehearsal row below reads one number: its body
  carries step 4's sections, and its diff carries the oracle file.

Numbers are written here, one per line, when the rehearsal runs:

rehearsal-complete-pr: pending
rehearsal-gap-pr: pending
rehearsal-gap-issue: pending
