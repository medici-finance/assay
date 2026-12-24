# board

What `statusgen` does with a repository: check it (`--lint`), write `STATUS.md` and the two register views, or check
that they are up to date (`--check`).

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
| `gates.go` `hold.go` `pull.go` `witness.go` `closure.go` `obligation.go` `actor.go` | rules on what a change may do |
| `briefrules.go` `rowlint.go` `shell.go` `expect.go` `links.go` `docs.go` `routing.go` `housekeeping.go` | rules on what is written |
| `lint.go` `notices.go` `board.go` `render.go` `roots.go` `difflint.go` | the run itself and its output |

## Adding a mode

Put it in its own file as a method on `*View`, add its flag to `cmd/statusgen/main.go`, and call it from `run`. Read
only through the view. What cannot be done yet calls `gap("what")`: the run then prints `not rebuilt yet`, gives no
verdict and exits 99, so a hole never looks like a pass. An unknown flag or subcommand does the same.

## Not rebuilt

Modes: everything but `--lint` (with `--json --all --changed --scope --budget --diff-base --record-base` and several
`--root`), `--check` and the default write. `--record`, `--write-and-record`, `--acceptance-forge`, `--changed-only`,
`--telemetry` and all subcommands exit 99.

Inside those modes, each of these exits 99 when a repository or environment needs it:

| what | old source |
|---|---|
| refused rows of a passed `gate: human` brief (one phrase of the board, not the lint) | `heldscope.go`, `heldjoin.go`, `verifyissues.go`, `humangatewitness.go` |
| the coordinator adoption brief, adopted and controls tables, `Re-Baseline:` | `protectedclosure.go`, `rebaseline.go` |
| approval of a transition read from the forge, or under injected git configuration | `acceptanceroute*.go` |
| the pinned command-marker exception | `acceptancetransition.go` |
| fail-first base of a cross-repository run | `witnessgate.go`, `reconciletracking.go` |
| placeholder briefs (`issue-N.md`), brief schema v4 | `placeholder.go`, `brieffile.go` |
| milestone regions, `reader-requirements`, mission success evidence, `product-intent` | `milestones.go`, `briefv4.go`, `requirements.go` |
| `inputs:` of a decision record, YAML aliases there, a fault in its rules | `decisionrules.go`, `designgate.go` |
| sibling checkouts (`DESK_ROOTS`, `ASSAY_SIBLING_MERGE`) | `siblingmerge.go` |
| GitLab: pipeline anchors, dead claims | `migrateanchors.go`, `claimdecay_gitlab.go` |
| claims read through a desk role (`DESK_LOOP`), or inside an admitted Verify row | `claimtransport.go`, `runcredential.go` |
| a private stream's manifest, a symbolic link in place of a stream, a history git cannot date | `main.go`, `decisiongatehold.go`, `instrumentaudit.go` |
| the provenance line of a release build | `channels.go` |

`grep 'gap(' *.go` is the full list.
