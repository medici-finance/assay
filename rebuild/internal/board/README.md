# board

What `statusgen` does with a repository. Every flag mode is here, and every subcommand but `verifyrun` and `milestone-report`.

## Layout

One `View` holds everything a run reads. A file, a git object, a parsed brief is read once and kept (`once`, `v.read`,
`v.git`). Nothing else keeps state. A rule is a function `func(v *View) report`; the table `rules` in `lint.go` lists
them in the order the old program printed their PROBLEM lines. Notices are sorted when printed.

| files | what they hold |
|---|---|
| `repo.go` `blame.go` | the view, the one git reader, who wrote each line |
| `config.go` | the roster file and environment: values, refusals, the echo on stderr |
| `streams.go` `brieffile.go` `registers.go` `requirements.go` `evidence.go` `verifyrows.go` | the parsed model |
| `run.go` `vouch.go` `acceptance.go` `transition.go` `stamp.go` `failfirst.go` | which run of a table counts, and who vouches for it |
| `await.go` `eligibility.go` `landed.go` `flip.go` `drives.go` `nextup.go` `claims.go` `decay.go` | where a brief stands and what is next |
| `gates.go` `hold.go` `pull.go` `witness.go` `closure.go` `obligation.go` `actor.go` `attested.go` | rules on what a change may do |
| `briefrules.go` `rowlint.go` `shell.go` `expect.go` `links.go` `docs.go` `routing.go` `housekeeping.go` | rules on what is written |
| `lint.go` `notices.go` `board.go` `render.go` `roots.go` `difflint.go` `siblings.go` | lint, the default write, `--check` |
| `queues.go` `cards.go` `signoff.go` `audits.go` `issues.go` | what waits for whom: the queue and issue-card modes |
| `metrics.go` `flow.go` `dora.go` `bottleneck.go` `cynefin.go` `autonomy.go` `intake.go` `roadmap.go` `graph.go` | the measures and reports |
| `coverage.go` `coveragejson.go` `rowinputs.go` | `--coverage` |
| `scan.go` `scanpublish.go` `trust.go` `transcribe.go` | issues to placeholder briefs; a scan or verdict signed elsewhere, written down |
| `corroborate.go` `citations.go` `approval.go` `ruling.go` `gatecheck.go` | `--corroborate`, `--decision-gate`: did the named human act |
| `closeverify.go` `autoflip.go` `closingforge.go` | `--close-verify`, `--auto-flip-model`: moving a row to done |
| `ghcli.go` `forgehttp.go` `deskread.go` | the three ways to a forge: `gh`, api.github.com, `deskread` |
| `init.go` `scaffold.go` `anchors.go` | `init`: a new tree of streams, and what it writes |
| `newbrief.go` `opennumbers.go` | `newbrief`: the next free number, on disk and in open changes, and the new brief |
| `shardcheck.go` `mergecheck.go` `previewstamps.go` | what a merge would do to the board, and which stamps it would leave |
| `briefinfo.go` `context.go` `receipt.go` `instance.go` `runtimeresource.go` | `brief`, `context` (its rules are in `internal/handoff`), `receipt`, `instance`, `runtime-resource` |
| `acceptroute.go` | `acceptance-route`: the final acceptance of a brief whose Evidence still shows a hold |
| `verbs.go` `enforcement.go` `conform.go` `patterns.go` `schema.go` | the small subcommands, and the schema check two of them share |
| `export.go` `record.go` `migrate.go` `drives.go` `driveplan.go` `driveboard.go` | archives, the record file, register links, drives |

## Adding a mode

Put it in its own file as a method on `*View`, add its flag to `cmd/statusgen/main.go`, and call it from `run`. Read
only through the view. What cannot be done yet calls `gap("what")`: the run then prints `not rebuilt yet`, gives no
verdict and exits 99, so a hole never looks like a pass. A subcommand that is not built does the same.

## Not rebuilt

The subcommands in `unbuiltSubcommands` of `cmd/statusgen/main.go`. Inside the flag modes,
`gap("what")` marks what a repository or environment can ask for and this code cannot do; `grep 'gap(' *.go` is the full list:

| what | old source |
|---|---|
| the coordinator adoption brief, adopted and controls tables, `Re-Baseline:` | `protectedclosure.go`, `rebaseline.go` |
| approval of a changed Verify table, or a consumer receipt, read from the forge (`--acceptance-forge`, `--consumer-receipts --forge`); the former under injected git configuration | `acceptanceroute*.go` |
| the pinned command-marker exception | `acceptancetransition.go` |
| fail-first base, and coverage, of a cross-repository run | `witnessgate.go`, `reconciletracking.go`, `coverage_crossrepo.go` |
| recorded read sets, version 2 witnesses | `readset*.go`, `evaluation/` |
| brief schema v4, `reader-requirements`, mission success evidence, `product-intent`, `withdrawal-context` | `briefv4.go`, `milestones.go`, `requirements.go`, `withdrawn.go` |
| `inputs:` of a decision record, YAML aliases there, a fault in its rules | `decisionrules.go`, `designgate.go` |
| running a `check:ci` row again for a signed verdict | `verdictapply.go` |
| `--flow` with `--forge`; dead claims read from GitLab | `flow*.go`, `claimdecay_gitlab.go` |
| a private stream's manifest, a symbolic link in place of a stream, a history git cannot date | `main.go`, `decisiongatehold.go`, `instrumentaudit.go` |
