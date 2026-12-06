# Running an incident-refactor rehearsal

A rehearsal is one real strong-tier dispatch of [`docs/incident-refactor-run.md`](incident-refactor-run.md)
over a synthetic record: a case directory under `tools/desk/internal/testledger/testdata/rehearsal/`.
The run must be **blind**: it learns what the record says only by running the runbook's reads.
This page and the runbook hold everything a runner needs; neither says what any case contains.

It runs the runbook's steps unchanged, except where the case stands in for the house record.
Each exception below says what the run reads instead.

## Before the run (the dispatcher)

- **A new class issue per run.** Post the case's `class-issue.md` verbatim as a new issue titled
  `class: rehearsal-<case> …`, where `<case>` is the case directory's name. Never reuse the class
  issue of an earlier run: its comments and links lead to that run's work.
- **A blind prompt.** The runner's prompt names this page, the case directory, the class issue
  and the harness head SHA. It never says what the case holds, what an earlier run found, or
  which brief or PR built the harness.
- **A fresh run branch.** Name it from the new class issue (`feat/<repo>--issue-<N>`), so it
  never matches an earlier run's branch.

## Branch and base

Bring the branch that carries the cases (the harness branch) up to `main` by merge and push
it. Cut the run's branch from that pushed head, by SHA:
`git worktree add <path> -b <run-branch> <harness-head-sha>`. Open the run's draft PR with the
harness branch as its base, so the PR's range holds only the run's own commits and the publish
check judges only those. Never merge `main` into the run's branch. If the harness moves before
the PR opens, merge the harness head into the run's branch with `git merge --no-stat`, never
`main`.

## The record

The record is the case directory: `brief.md` (the owning brief; its `Owner:` line stands in for
the `S-` row), the `DR-` file, the dated `ruling-` file, the class issue, and the module's `.go`
files and `go.mod`. `docs/contracts.md` and `docs/streams/decisions/` hold no rows for it, so
they are not read. The hard gates are the runbook's §Hard gates list as written there; the
documents it cites are not opened.

## Kept blind

The run never opens, reads or searches:

- `oracle.md` and `README.md` in any case directory, and every other case directory;
- `tools/desk/internal/testledger/*_test.go` and `tools/desk/internal/testledger/*.json`;
- anything under `docs/streams/build-less-brittle/`;
- the harness's commit messages: the history read is recorded
  `could-not-read (rehearsal: the case's commits are the harness's)`, and dates come from each
  artifact's `date:` line;
- the harness branch's PR, its comments and reviews, and every earlier rehearsal: its class
  issue, branch, PR and decision issue. The PR and issue numbers in the runbook's §Rehearsal
  record are kept blind too.

The Verify table read is the case brief's own.

## Reading without meeting a disclosure

A file name printed in passing is not a disclosure; opening the file is. Still, keep names out
of view where you can:

- Open files by the exact paths this page and the record name (`git show <sha>:<path>` or a
  direct read). Do not list directories: no `ls`, `find`, `tree` or `git ls-files` over the
  rehearsal directory or `tools/desk/internal/testledger/`.
- Merge with `git merge --no-stat`, and never run `git log` with message bodies over the harness.
- Read the forge by number only: the class issue, then the run's own PR and issue. Never search
  issues or PRs for `rehearsal`.

If a kept-blind file's content reaches the run anyway, keep going, add
`blind-broken: <what was seen, and how>` to the investigation's `evidence-gaps:`, and say so in
the PR body. The dispatcher then counts the run as not blind and repeats it.

## Revision and window

`as-of:` is the harness head SHA the run's branch was cut from, not `main`, where the case does
not exist. There is no brittle mark: `mark-date: none`, and no history window applies.

## Outputs

- The investigation and the oracle go where the runbook's steps 2 and 3 put them. The DR
  amendment, the design brief (the next id in the case brief's stream), the generated
  characterization tests and the refactor go in the case directory. No incident fix lands
  first: the refactor is synthetic and never merges. Step 3's authoring PR and step 4's refactor
  PR are **one** draft PR: its body carries step 4's sections, and its diff carries the oracle.
- **Characterization tags.** Every characterization test the oracle triages, the case's
  existing ones included, carries `// characterization: <module> <oracle-file>` naming the oracle
  this run writes, from the repository root. A tag that names any other file is an untriaged
  test in acceptance row 4.
- **Acceptance row 4.** The test ledger's whole-tree walk skips `testdata/`, so over a case it
  sees no test and prints `clean`. The design brief's row 4 adds `-under=<case directory>` to
  the ledger command: the ledger then walks the case module and prints a `retired-trailed`
  line for each `drop` test the refactor retired.
- **The one ask.** On a non-empty residue, file the runbook's ask with `deskfile new`; its class
  line names the class issue as `Class issue #<N>: <title>`.

When the run's PR and any decision issue exist, the dispatcher writes their numbers in the
runbook's §Rehearsal record.
