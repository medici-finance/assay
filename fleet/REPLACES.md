# What fleet replaces

The old claim, dispatch, board, evidence and verify tools go one at a time. A tool is deleted only when nothing calls it, or when
fleet does its job and its callers have moved. Old tools were read at main `7a779296f`, fleet at `5a0c0ab6b`.

Three limits on this list:

- Repositories that install Assay were not searched, so their use of any tool is unknown.
- "Callers" are the programs that run the tool and the skills that tell an agent to run it. Files that only mention it are left out.
- Fleet names no old tool. What it writes for them is evidence, outcome files, board rows, approvals, and a `Brief:` line in landing commits.

`K/` is `tools/desk/internal/`, `C/` is `tools/desk/cmd/`, `F/` is `fleet/internal/`.

## Ledger

| Old tool | What it guarantees today | Where fleet does it | Callers | Status |
|---|---|---|---|---|
| `desktick` | Checks the one-line summary of a scheduled desk pass (`K/tick/grammar.go`) | Not needed: fleet has no scheduled passes | None. `cellctl` uses the package, the skills use `tick-summary.sh` | **Ready to delete.** Branch `claude/fleet-retire-desktick` |
| `deskclaim` | One holder per item on one machine; reclaimed after 120 minutes (`K/deskkit/claim.go:49`, `:247`) | `F/store/schema.sql` `one_live_attempt`; `F/control/control.go` `dispatch` | None. The lock library stays, because `loopengine` uses it | **Ready to delete; owner approval owed.** It changes check 3 of the delivered brief `milestone-support/02`. Branch `claude/fleet-retire-deskclaim` |
| `deskclaim-ref` | One holder per brief across machines, by compare-and-swap on `refs/dispatch/<id>` (`C/deskclaim-ref/claim.go:226`) | For fleet's own jobs: `jobs UNIQUE (repo, key)` and `one_live_attempt`. Shared with the old path: `F/control/claims.go` takes, renews and releases the same ref | Runs it: `C/deskdispatch/dispatch.go:1499`, `C/deskwt/briefhandoff.go:46`. Use the same refs: `deskpost finish`, `desksupervise`. Skills: worker-desk, pr-shepherd, install | Item 1 is done. Blocked by `deskdispatch` |
| `deskdispatch` | Admission, claim, worktree, worker instructions and stamp, in that order (`C/deskdispatch/dispatch.go`) | `F/brief/eligible.go` `Eligible`; `F/control/control.go` `dispatch`, `SpecFor`; `F/control/intake.go` | Runs it: `statusgen/verifieradmission.go:36`, `statusgen/containerbracket.go:1146`. `verifyloop` prints its command. Skills: every desk | Items 1 and 5 are done. Blocked by `verifyrun` |
| `fanoutloop` | Picks the next briefs and skips those that already have a pull request (`C/fanoutloop/represented.go:88`) | `F/control/control.go` `dispatch`; `F/brief/git.go` `Delivered`.; `F/control/intake.go` skips a brief that has an open pull request | Skill: worker-desk | Items 1 and 5 are done. Goes with `deskdispatch` |
| `desksupervise` | Finds dead workers and frees their claims (`C/desksupervise/sweep.go:56`, `actions.go:55`); stops one run (`stop.go:36`) | `F/control/control.go` `pods`, `Lose`; `F/store/store.go` `Stop`; `F/control/owner.go` `Cancel` | Runs it: `C/cellctl/lifecycle.go:813`. Skills: worker-desk, review-desk, verify-desk | Goes with `deskdispatch` |
| `loopengine` | Claim, run, retry, land and crash recovery for a desk loop (`K/loopengine/engine.go:345`, `claim.go:192`, `recover.go:61`) | `F/control` as a whole | Imported by `commsloop`, `scanloop`, `verifyloop`, `fanoutloop`, `desksupervise`, `deskdispatch` and `K/runnertable` | **Keep** until `commsloop` and `scanloop` have a home; fleet does neither job |
| `drainloop` | A public Go library: one-at-a-time drain with recorded effects (`drainloop/engine.go`, `effect.go`) | `F/control/effects.go` | In this repository only its own demo. Others may import it | **Owner decides.** It is published, and deleting it needs a maintainer to edit `release.yml` and `assay-drainloop.yml` |
| `deskboard` | Pull request, review and queue views across repositories (`C/deskboard/nextup.go:327`) | `F/server/board.go` for fleet jobs only. **MISSING**: other pull requests, reviews and CI state | Run it: `deskinbox`, `assay-inbox.sh`, `pr-monitor.sh`. Skills: every desk | **Keep** until review work moves too |
| `issueboard` | Issues that need triage or an answer (`C/issueboard/board.go`) | **MISSING**: fleet reads no issues | Skills: intake-desk, worker-desk | **Keep**: outside what fleet does |
| `statusgen` board and `STATUS.md` | The published state of every brief and what is next (`statusgen/nextup.go:878`, `emit.go:245`) | `F/brief/lifecycle.go` `BoardState`, `F/server/board.go`. `F/control/record.go` writes `verified` rows. **MISSING**: `STATUS.md` and the other states, which `statusgen` still makes | Workflow `assay-statusgen.yml`; `deskboard`, `deskevidence`, `deskmerge`, `deskpreflight`, `deskreconcile`, `scanloop` and `deskinbox` run `statusgen`; every desk skill | Last. Needs items 2 to 5 first |
| `deskevidence` | Only the verifier identity writes evidence, and an undecided run cannot displace a pass (`C/deskevidence/deskevidence.go:135`, `verdictgate.go:64`) | `evidence` table (append-only) and `F/control/result.go` `Accept`, `judge`. `F/control/record.go` writes the rows to git | Skills: verify-desk, install. Verifier prompt in `deskdispatch` | Blocked by items 2 and 3 |
| `tools/evidence-automerge` | Merges a ready evidence pull request after two reviews and green checks (`merge_clean.py`) | Not needed once fleet writes evidence itself | Workflow `evidence-automerge.yml`, every 15 minutes | Goes with `deskevidence`. A maintainer must remove the workflow |
| `verifyloop` | Picks landed briefs that owe a check run (`C/verifyloop/plan.go:301`) | `F/control/train.go` `built`; found by `F/control/intake.go`. **MISSING**: re-running after a later change | Skill: verify-desk | Item 5 is done. Blocked by item 6 |
| `verifyflow` | Orders those candidates (`K/verifyflow/plan.go:168`) | `F/control/control.go` `dispatch` order | Only `verifyloop` | Goes with `verifyloop` |
| `statusgen verifyrun` | Runs each check row, judges it, and writes a witness row (`statusgen/verifyrun.go:3091`, `:596`, `:246`) | `F/worker/check.go` `check`, `row`; `F/worker/expect.go`. **MISSING**: rows that need a host, a service, a cluster or another shell; the run on the old base | Skills: verify-desk, review-desk, author-brief. Prompts in `deskdispatch` and `verifyloop` | Blocked by items 2, 6, 7 and 8 |
| `images/verify-runner` | The pinned tool set the rows run in | The worker image. **MISSING**: proof that it holds the same tools | `verifyrun --in-container`, `release.yml` | Goes with `verifyrun`, after item 7 |

## Order

1. `desktick`, then `deskclaim`.
2. `evidence-automerge` and `deskevidence`, once fleet writes evidence to git.
3. `verifyloop`, `verifyflow`, `verifyrun` and `images/verify-runner`, once the row results agree.
4. `fanoutloop`, `deskdispatch`, `desksupervise` and `deskclaim-ref` together, when no brief is started the old way.
5. The `statusgen` board, last.

`deskboard`, `issueboard` and `loopengine` stay until their other work has a home. `drainloop` is the owner's decision.

## What fleet still needs

For `deskclaim-ref`, `verifyloop`, `verifyrun` and `deskevidence`, in this order:

1. **Shared claim.** Done (`F/control/claims.go`). It works only if `CLAIM_NAME` is the short name the old tools use and they keep their
   claims on the forge (`ASSAY_CLAIM_STORE` unset). Fleet never takes over an abandoned claim; the old tool does.
2. **Evidence in git.** Done, tested with the real `statusgen` (`verifyflip`, `--auto-flip-model`, `--lint`). See DESIGN.md. It needs a
   verifier App of its own.
3. **Failed and blocked runs in git.** Done. The old queue then holds the brief instead of offering it again.
4. **Review on the pull request.** Done. It needs a reviewer App of its own. Limit: `--auto-flip-model` refuses `verified` to `done` when
   other code landed after the checks ran, unless it can tell which files a check reads, and it cannot for `go test`. Such briefs stay
   `verified` until item 6 is done.
5. **Submit by itself.** Done (`F/control/intake.go`), off until `fleet set intake=on`. Still open: a job that failed its checks keeps
   them, even when the brief's checks were the mistake and are corrected on main.
6. **Check again later.** Re-run a brief's rows when a file it declares changes. Fleet checks a job once. Not small: the
   declared files are a grammar of their own (`statusgen/briefdoc/declared.go`), and a job that is checked again must not stop what depends on it.
7. **Same tools for the rows.** Prove the worker image holds what `images/verify-runner` holds. Decide which rows for a host, service,
   cluster or person fleet will run. They hold the job today.
8. **Agreement test.** Begun (`docs/agreement.md`): 32 of 146 landed briefs, 245 rows, 241 agree. No row passed on fleet that fails on
   its own. `verifyrun` stays: 114 briefs are not compared, 33 rows need a tool, a roster or a network that the worker lacks, and the
   lane that writes evidence today (`--in-container`) was not run.
9. **Human sign-off.** Half done. Fleet writes the evidence the sign-off needs, and says that its operator approved the change. It does not
   write the `human:` stamp: an operator token names no person, and only `verify-gate-close.yml` may write that. The person signs off as
   today. Whether fleet may do it is the owner's decision.
10. **Move the callers.** Point the worker-desk and verify-desk skills at fleet, and remove the `deskdispatch --check-verifier` call in `statusgen`.
    An adopter without Kubernetes loses the old path here, so the owner decides when.
