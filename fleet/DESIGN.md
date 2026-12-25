# fleet: design and internal contracts

One Go binary (`fleet`), one PostgreSQL database. It takes briefs, gives each job an isolated worker pod, reviews and checks
the result on the exact commit that will land, lands it once, and records everything in the database.

## Processes

| Command | Runs as | Holds | Runs untrusted code |
|---|---|---|---|
| `fleet controller` | Deployment `fleet-controller`, 2 replicas (one leads, one stands by), namespace `fleet` | database DSN, forge key, model key, attempt-token secret | no |
| `fleet worker` | bare Pod per attempt, namespace `fleet-work`, no service-account token | its own attempt token only | yes |
| `fleet stop / resume / status / submit / approve / import` | operator command line, over the controller's HTTP API (`stop` can also write the database directly) | operator token | no |
| `fleet-fakes` | test only: fake GitHub and fake model | nothing real | no |

Workers never hold a forge key or a model key. They reach only the controller (NetworkPolicy), which serves read-only git, a
metered model proxy, and the attempt API. Each request carries the attempt token. The controller refuses it once the attempt
is not the job's current one or the stop is on.

Inside a worker pod, code under test is kept from the token and from later checks:

* `fleet worker` is PID 1, without capabilities and closed to ptrace and `/proc` reads; it refuses to start otherwise
  (`FLEET_WORKER_ALLOW_UNSAFE=1` is for tests). No init or shell may be put in front of it. The root file system is read-only.
* Every check row gets a new checkout with all history and `origin/main`, made from the fetched pack (held only as an open file of the
  worker, and hashed again each time), and its own HOME, TMPDIR and GOCACHE. Everything the last row could write is deleted and every process killed first. A
  row therefore cannot use a file that an earlier row built.
* An outside agent (`FLEET_AGENT_CMD`) gets `model_token`, which is good for model calls only, never the attempt token.

## Job states

    queued -> building -> publishing -> reviewing -> ready -> landing -> done
       ^__________|___________|____________|__________|   (feedback attached; counts a try)
    held (needs the owner; `reason`), failed (tries used up), cancelled

* `queued`: eligible when every dependency is done, a slot is free, and the stop is off.
* `building`: one `build` attempt. Result: a git bundle with one commit range on the attempt's base.
* `publishing`: branch push and pull request are outbox effects.
* `reviewing`: one `review` attempt, a different pod and role from the build, bound to the head commit. Verdict approve/reject.
* `ready`: in the merge train. The controller makes a candidate commit: merge of current main (or the previous candidate) and the
  head. One `check` attempt runs the frozen checks on that candidate, with no model access.
* `landing`: the `land` effect moves main from the candidate's parent to the candidate (compare and swap).
* A `gate: human` job, or any job when `merge_mode=approve`, waits in `ready` until the owner approves that exact head.

## Rules that must always hold (each has a test)

1. A job has at most one live attempt (partial unique index).
2. Results are accepted only from the live attempt, in the same transaction that ends it.
3. Every forge write is a row in `effects`, unique by key, written in the same transaction as the state change that wants it.
   Before running one, the executor looks at the forge to see whether it already happened. After an unknown outcome it looks again.
4. A candidate's parent never contains another candidate of the same job. With compare-and-swap on main, a job can therefore land
   at most once, even with two controllers alive.
5. The checks that gate a merge come from the brief as it was on main when the job was queued, never from the branch. A branch that
   touches its own brief, the check definitions, a protected path, or a file that its brief does not name in `files:` is held for the
   owner. A check that ran no test at all is no pass. A check whose Expect only a person can read never lands by itself.
   When all checks pass, the same worker runs them twice more: without the change, where at least one must fail, and with the change but
   the old scripts, tests and build files, where all must pass. Otherwise the job waits for the owner with the reason, even if this
   commit was approved before. A new symbolic link is held too. Program source, new tests and documentation that the brief does not name are not held at first, but are
   undone for the second run. Not seen by this: a change to the compiled program that a check runs, a check that bad work satisfies, and
   a data file that the brief names and that a check reads (a list of cases, a checksum, a stamp). Those are left to the review, which is
   told to look for them, and to the owner for as long as `merge_mode` is `approve`.
6. Only the exact candidate commit that passed is landed. If main moved, a new candidate is made and checked.
7. Stop is one database row. It blocks new pods, model calls, uploads and forge writes at once, and all worker pods are deleted. A
   worker that cannot reach the controller for `lease_seconds` kills its own process group.
8. Worker loss (crash, eviction, node restart, stop) never uses up a try. Only a wrong result does.
9. No build starts without the claim that the old tools use too (`refs/dispatch/<repo>--<stream>--<NN>`, `internal/control/claims.go`).
   Only a claim that names this job is ever changed. It is renewed hourly during a build, because the old tool takes over a claim
   after two hours; a build whose claim could not be renewed is ended. Claims are effects, so rules 3, 7 and the cap hold for them.
10. The hourly write cap and the forge concurrency limit are counted in the database, across everything.
11. Evidence is written only by the verifier account and approvals only by the reviewer account. Neither may be the account that lands
    code. If one is not set up, nothing is written in its name.

## Intake

With `intake=on` the controller reads the briefs whenever main moves, and every ten minutes (`internal/control/intake.go`). It submits
briefs that can start and landed ones whose checks are owed; not one that an open pull request names in a `Brief:` line. A job that
no worker has had follows its brief: text, checks and gate are replaced, and it is cancelled when the brief is removed or parked, and
queued again when the brief comes back. After that the brief is frozen and a change is only noted in the job's history. What the
owner cancelled or released stays so. The whole pass is one transaction; when main cannot be read, nothing changes and the board says why.

## Evidence in the repository

The old board tools read briefs, `STATUS.md` and `docs/streams/verify-outcomes`, so the fleet writes its check runs there too.

* The transaction that closes a check run also adds a row to `records`. Main is read to see what is missing.
* One commit holds all runs that are owed: witness rows and `**VERIFY: PASS**` in the brief, one outcome file per run (also for failed and
  blocked runs), and `implemented` to `verified` on the board for `gate: model` briefs without a risk flag. It is made at most once per
  `EVIDENCE_EVERY_SECONDS`, because each move of main makes the train check its candidate again.
* It goes to a branch with a draft pull request. With `merge_mode=approve` a person merges it. With `auto` the controller lands it when no
  job is about to land, or after an hour.
* The commit can be made again from main and the database, so a restart loses nothing.
* The review is posted as an approval of the exact reviewed commit. An approval or evidence that must wait does not hold up a job
  (`effects.lane`).
* If a check fails on work that was already on main, that job becomes its own repair, once: it is built again with the failure in hand and
  lands only if its original checks pass. If checks could not run, the job is held for the owner.

## Attempt API (worker -> controller), `Authorization: Bearer <attempt token>`

* `GET  /attempt` -> `Spec` JSON (see `internal/api/types.go`)
* `POST /attempt/heartbeat` -> `{"stop":bool}`; answered after at most 2.5 s, or at once when a stop comes; any controller answers. 410 = no longer current: kill everything and exit.
* `POST /attempt/checkpoint` body = git bundle; saved so a replacement attempt resumes from it.
* `POST /attempt/result` multipart-free JSON `Result`; bundle is base64 (limit 64 MiB). 200 also for an identical repeat.
* `GET  /git/<repo-id>/...` read-only smart HTTP: `main` and `refs/fleet/attempt-base/<attempt>` (base, or candidate for checks)
* `POST /model/v1/messages` Anthropic Messages API, key added by the controller, usage recorded per job.
