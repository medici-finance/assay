# What fleet replaces

The old claim, dispatch, board, evidence and verify tools go one at a time. A tool is deleted only when nothing calls it, or when
fleet does its job and its callers have moved. Old tools were read at main `7a779296f`, fleet at `5a0c0ab6b`.
Since then main moved the checks into the frontmatter of the briefs and the results into typed records, and `statusgen` became a library.
The rows about `statusgen`, evidence and verification were read again at `f29dab359`; in the others line numbers may have moved.

Three limits on this list:

- Repositories that install Assay were not searched, so their use of any tool is unknown.
- "Callers" are the programs that run the tool and the skills that tell an agent to run it. Files that only mention it are left out.
- Fleet runs no old tool, but it imports the `statusgen` packages. What it writes for the others is approvals, and a `Brief:` line in landing
  commits. It writes no evidence, no record and no board state.

`K/` is `tools/desk/internal/`, `C/` is `tools/desk/cmd/`, `F/` is `fleet/internal/`.

## Ledger

| Old tool | What it guarantees today | Where fleet does it | Callers | Status |
|---|---|---|---|---|
| `desktick` | Checks the one-line summary of a scheduled desk pass (`K/tick/grammar.go`) | Not needed: fleet has no scheduled passes | None. `cellctl` uses the package, the skills use `tick-summary.sh` | **Ready to delete.** Branch `claude/fleet-retire-desktick` |
| `deskclaim` | One holder per item on one machine; reclaimed after 120 minutes (`K/deskkit/claim.go:49`, `:247`) | `F/store/schema.sql` `one_live_attempt`; `F/control/control.go` `dispatch` | None. The lock library stays, because `loopengine` uses it | **Ready to delete; owner approval owed.** It changes check 3 of the delivered brief `milestone-support/02`. Branch `claude/fleet-retire-deskclaim` |
| `deskclaim-ref` | One holder per brief across machines, by compare-and-swap on `refs/dispatch/<id>` (`C/deskclaim-ref/claim.go:226`) | For fleet's own jobs: `jobs UNIQUE (repo, key)` and `one_live_attempt`. Shared with the old path: `F/control/claims.go` takes, renews and releases the same ref | Runs it: `C/deskdispatch/dispatch.go:1499`, `C/deskwt/briefhandoff.go:46`. Use the same refs: `deskpost finish`, `desksupervise`. Skills: worker-desk, pr-shepherd, install | Item 1 is done. Blocked by `deskdispatch` |
| `deskdispatch` | Admission, claim, worktree, worker instructions and stamp, in that order (`C/deskdispatch/dispatch.go`) | `F/brief/board.go` `Read`, `Jobs`, which ask `statusgen`; `F/control/control.go` `dispatch`, `SpecFor`; `F/control/intake.go` | It starts `statusgen verifyrun` with `--run-checks`. `verifyloop` prints its command. Skills: every desk | Items 1 and 5 are done. Blocked by `verifyrun` |
| `fanoutloop` | Picks the next briefs and skips those that already have a pull request (`C/fanoutloop/represented.go:88`) | `F/control/control.go` `dispatch`; `F/brief/board.go`; `F/control/intake.go` skips a brief that has an open pull request, or a branch named after it | Skill: worker-desk | Items 1 and 5 are done. Goes with `deskdispatch` |
| `desksupervise` | Finds dead workers and frees their claims (`C/desksupervise/sweep.go:56`, `actions.go:55`); stops one run (`stop.go:36`) | `F/control/control.go` `pods`, `Lose`; `F/store/store.go` `Stop`; `F/control/owner.go` `Cancel` | Runs it: `C/cellctl/lifecycle.go:813`. Skills: worker-desk, review-desk, verify-desk | Goes with `deskdispatch` |
| `loopengine` | Claim, run, retry, land and crash recovery for a desk loop (`K/loopengine/engine.go:345`, `claim.go:192`, `recover.go:61`) | `F/control` as a whole | Imported by `commsloop`, `scanloop`, `verifyloop`, `fanoutloop`, `desksupervise`, `deskdispatch` and `K/runnertable` | **Keep** until `commsloop` and `scanloop` have a home; fleet does neither job |
| `drainloop` | A public Go library: one-at-a-time drain with recorded effects (`drainloop/engine.go`, `effect.go`) | `F/control/effects.go` | In this repository only its own demo. Others may import it | **Owner decides.** It is published, and deleting it needs a maintainer to edit `release.yml` and `assay-drainloop.yml` |
| `deskboard` | Pull request, review and queue views across repositories (`C/deskboard/nextup.go:327`) | `F/server/board.go` for fleet jobs only. **MISSING**: other pull requests, reviews and CI state | Run it: `deskinbox`, `assay-inbox.sh`, `pr-monitor.sh`. Skills: every desk | **Keep** until review work moves too |
| `issueboard` | Issues that need triage or an answer (`C/issueboard/board.go`) | **MISSING**: fleet reads no issues | Skills: intake-desk, worker-desk | **Keep**: outside what fleet does |
| `statusgen` board and `STATUS.md` | The state of every brief and what is next, computed from the records (`statusgen/tree`, `gate`, `board`) | Not replaced: fleet imports these packages (`F/brief/board.go`). `F/server/board.go` shows fleet's own jobs | Workflow `assay-statusgen.yml`; the desk tools; every desk skill | **Keep**: it is the one source for the state of a brief |
| `deskevidence` | Lands the record of a run only under the verifier's account, unchanged, and an undecided run cannot displace a pass (`--run-record`, `C/deskevidence/verdictgate.go`) | Not replaced. Fleet's own `evidence` table (append-only) and `F/control/result.go` `Accept`, `judge` decide only what fleet lands | Skills: verify-desk, install. Verifier prompt in `deskdispatch` | **Keep**, see item 2 |
| `tools/evidence-automerge` | Merges a ready evidence pull request after two reviews and green checks (`merge_clean.py`) | Nothing: fleet writes no evidence | Workflow `evidence-automerge.yml`, every 15 minutes | Goes with `deskevidence`. A maintainer must remove the workflow |
| `verifyloop` | Picks landed briefs that owe a check run (`C/verifyloop/plan.go`) | Nothing on main. For itself, fleet runs the checks of landed briefs that owe them (`F/control/train.go` `built`) and repairs once | Skill: verify-desk | **Keep** while a recorded run needs the verifier |
| `verifyflow` | Orders those candidates (`K/verifyflow/plan.go`) | `F/control/control.go` `dispatch` order | Only `verifyloop` | Goes with `verifyloop` |
| `statusgen verifyrun` | Runs each check in a sandbox, judges it, and writes the record that counts on main (`statusgen/runner`, `statusgen/record`) | The verdict is the same code: `F/worker/check.go` calls `runner.Validate` and `runner.Judge`. Fleet has its own place to run them. **MISSING**: checks that need a host, a service, a cluster, a login or another repository; the record | Skills: verify-desk, review-desk, author-brief. `deskdispatch --run-checks` | **Keep**, see items 2 and 8 |
| `images/verify-runner` | The pinned tool set the checks run in | The worker image. **MISSING**: proof that it holds the same tools | `verifyrun --sandbox container`, `release.yml` | Stays with `verifyrun`, see item 7 |

## Order

1. `desktick`, then `deskclaim`.
2. `fanoutloop`, `deskdispatch`, `desksupervise` and `deskclaim-ref` together, when no brief is started the old way. `deskdispatch` also
   admits the verifier, so that part has to stay or move.

`statusgen`, `deskevidence`, `verifyloop`, `verifyflow` and `images/verify-runner` stay. They make the records that main counts.
`deskboard`, `issueboard` and `loopengine` stay until their other work has a home. `drainloop` is the owner's decision.

## What fleet still needs

For `deskclaim-ref`, `verifyloop`, `verifyrun` and `deskevidence`, in this order:

1. **Shared claim.** Done (`F/control/claims.go`). It works only if `CLAIM_NAME` is the short name the old tools use and they keep their
   claims on the forge (`ASSAY_CLAIM_STORE` unset). Fleet never takes over an abandoned claim; the old tool does.
2. **Evidence in git.** Given up. Main now counts a run only when `statusgen` recorded it for an admitted verifier and that account landed
   it. Fleet had a writer for the older Evidence tables, outcome files and board rows; it is removed. See "Records of runs" in DESIGN.md.
   A pod of fleet's could carry out a run that the verifier ordered (`verifyrun --order`, `--ordered`, `--take-over`). Whether it should is
   the owner's decision.
3. **Failed and blocked runs in git.** Goes with item 2. They are in fleet's database, and the job repairs itself or waits for the owner.
4. **Review on the pull request.** Done. It needs a reviewer App of its own.
5. **Submit by itself.** Done (`F/control/intake.go`), off until `fleet set intake=on`. Still open: a job that failed its checks keeps
   them, even when the brief's checks were the mistake and are corrected on main.
6. **Check again later.** Re-run a brief's checks when a file it names changes. Fleet checks a job once. The list is now easy to read (`files:`
   in the frontmatter), but a job that is checked again must not stop what depends on it.
7. **Same tools for the checks.** Prove the worker image holds what `images/verify-runner` holds. Decide which checks for a host, service,
   cluster or person fleet will run. They are the owner's today.
8. **Agreement test.** Verdicts can no longer differ by rule, because both use `statusgen/runner`. They can still differ by place: sandbox,
   tools, time. `docs/agreement.md` measured that before the change, on 32 of 146 landed briefs. `tools/agree/start.py` compares what may start.
9. **Human sign-off.** The person signs off as today. Fleet records that its operator approved the change, but an operator token names no
   person, so it writes no sign-off. Whether fleet may do it is the owner's decision.
10. **Move the callers.** Point the worker-desk skill at fleet.
    An adopter without Kubernetes loses the old path here, so the owner decides when.
