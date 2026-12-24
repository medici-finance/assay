# board

What `statusgen` does with a repository. Every flag mode is here, and every subcommand; parts of `verifyrun` are not.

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
| `adoption.go` `controls.go` `faults.go` `credit.go` | the one brief whose table was adopted after delivery; whose words a sealed span of Evidence is |
| `crossrepo.go` `witnesscontent.go` `witnessrecorded.go` `readset.go` `gofloor.go` | runs of another repository's brief; the files a run was held to |
| `await.go` `eligibility.go` `landed.go` `flip.go` `drives.go` `nextup.go` `claims.go` `decay.go` | where a brief stands and what is next |
| `gates.go` `hold.go` `pull.go` `witness.go` `closure.go` `obligation.go` `actor.go` `attested.go` | rules on what a change may do |
| `briefrules.go` `rowlint.go` `shell.go` `expect.go` `links.go` `docs.go` `routing.go` `housekeeping.go` | rules on what is written |
| `lint.go` `notices.go` `board.go` `render.go` `roots.go` `difflint.go` `siblings.go` | lint, the default write, `--check` |
| `briefv4.go` `milestones.go` `missionevidence.go` `withdrawalcontext.go` | the newest brief schema, requirements and missions, withdrawn briefs |
| `queues.go` `cards.go` `signoff.go` `audits.go` `issues.go` | what waits for whom: the queue and issue-card modes |
| `metrics.go` `flow.go` `dora.go` `bottleneck.go` `cynefin.go` `autonomy.go` `intake.go` `roadmap.go` `graph.go` | the measures and reports |
| `coverage.go` `coveragejson.go` `rowinputs.go` | `--coverage` |
| `scan.go` `scanpublish.go` `trust.go` `transcribe.go` | issues to placeholder briefs; a scan or verdict signed elsewhere, written down |
| `corroborate.go` `citations.go` `approval.go` `ruling.go` `gatecheck.go` | `--corroborate`, `--decision-gate`: did the named human act |
| `closeverify.go` `autoflip.go` `closingforge.go` | `--close-verify`, `--auto-flip-model`: moving a row to done |
| `init.go` `scaffold.go` `anchors.go` | `init`: a new tree of streams, and what it writes |
| `newbrief.go` `opennumbers.go` | `newbrief`: the next free number, on disk and in open changes, and the new brief |
| `shardcheck.go` `mergecheck.go` `previewstamps.go` | what a merge would do to the board, and which stamps it would leave |
| `briefinfo.go` `context.go` `receipt.go` `instance.go` `runtimeresource.go` | `brief`, `context` (its rules are in `internal/handoff`), `receipt`, `instance`, `runtime-resource` |
| `acceptroute.go` | `acceptance-route`: the final acceptance of a brief whose Evidence still shows a hold |
| `pulllist.go` `classify.go` `fold.go` `lifecycle.go` | the pull requests of a repository, which of them delivered a brief, and the state the records give it |
| `reconcile.go` `reconcilewrite.go` `regen.go` `preflight.go` `bind.go` `backfill.go` | `reconcile`, `regen`, `lifecycle-preflight`, `delivery-bind`, `backfill` |
| `milestones.go` `planned.go` `milestonehistory.go` `milestonereport.go` | milestone plans, what waits for them, their membership over time, `milestone-report` |
| `ghcli.go` `forgehttp.go` `deskread.go` `oldnames.go` | the three ways to a forge: `gh`, api.github.com, `deskread`; the type names an unreadable answer is reported with |
| `receipt.go` `bind.go` `routed.go` | a producer's delivery and contract row on main; the changes a brief's consumers point to |
| `telemetry.go` | `--telemetry`: counts only, sent nowhere unless an endpoint is built in |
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
| `verifyrun --acceptance-record`, its container verbs, `--bracket-digest --credit` | `verifyrun.go`, `containerbracket.go` |
| running a `check:ci` row again for a signed verdict | `verdictapply.go` |
