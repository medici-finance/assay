# One fleet for a cell

**A plan. None of this is built.** Today one fleet serves one repository (`FLEET_REPO`), and its manifests allow one fleet on a cluster.

A cell is one lead and its agents, accountable for a set of repositories ([adopting-assay.md](../docs/adopting-assay.md), section 5).
The proposed fleet gives that cell one board, one stop and shared limits on workers and spending. Another cell gets a fleet of its own,
on the same cluster or on another.

## What the operator writes

The operator gives `install.sh` a `cell.yaml` file. The installer and the GitOps overlay mount the same versioned, read-only configuration
in both controllers. Only references to secrets go in this file. Fleet-wide settings stay in `fleet.env`. The first version supports one forge per fleet.

```yaml
cell: payments
repos:
  - name: example-org/app
    merge: auto              # upper bound only, defaults to approve
    data_class: real
    codex_public_repo: false
  - name: example-org/infrastructure
    merge: approve           # a merge here changes a running system
    workers: 1               # at most so many at a time; no line: only the fleet's own limit
  - name: other-org/library
    installation: 123456
    reviewer_installation: 234567
```

* **Only the operator grants access.** The fleet may warn about a difference from `topology.yaml`. It never uses that file to decide about writes.
* **A repository that is not in the file is never written to,** also if the Apps are installed there.
* **`FLEET_REPO` alone keeps its current behaviour.** Its single repository inherits the existing `merge_mode` and the operator's recorded answer.
  With a file, omitted merge settings mean `approve`. A new repository starts in `approve` even with `merge: auto` in the file.
  The installer or board asks the operator for that repository and records each answer as an event, with the operator in `merge_by`
  and the time in `merge_at`. Automatic merging requires the operator's answer, the file and the fleet to allow it and the job to meet
  every low-risk condition.

## What changes inside

Today `jobs` is unique on `(repo, key)`, but the database has just one `control` row. Dispatch, the merge train, forge writes, claims,
required checks and board queries still take jobs across that whole database. Each of those queries must select the configured repository
before it takes work. Lookups by job number must also use the job's repository to select its settings and forge client.
That includes the worker instructions, publication, landing and repairs. Intake reads the settings of the repository it is scanning.

| Today, once | Then |
|---|---|
| the mirror, `main` and its age | for each repository |
| forge and review clients | select the landing and reviewer installations for each repository |
| the merge train | for each repository; a landing in one never makes work in another stale |
| intake, the claim name, required checks, repairs | for each repository |
| worker image and `WORKER_ENV_*` | use the image and environment assigned to that repository |
| `CODEX_PUBLIC_REPO`, the data class, later the choice of model provider | for each repository |
| worker limit, daily budget, write limit, leader, stop | once, for all |

The controller requests GitHub App tokens for one repository. A supplied token keeps its issuer's permissions. Require a separate account
restricted to one project for each role and repository on GitLab, and the same restriction for fixed GitHub tokens.

* **Bound the wait.** Clone mirrors with bounded concurrency and disk and memory budgets. Start the controller before cloning them all.
  A repository takes no jobs until its mirror is ready. Give each repository a deadline for reads and its own pause on a rate limit.
  Keep the shared write cap and `FORGE_PARALLEL` limit. A limit imposed on a shared installation still affects all its users.
* **Turns.** Work closest to landing goes first, as now. Among equals the repositories take turns, so that a long list in one does not starve another.
* **Dependencies across repositories.** Use `<repo-alias>:<stream>/<NN>` as in the [brief template](../docs/brief-template.md)
  and [dependency graph design](../docs/dependency-graph-design.md), section 3.3. The operator maps aliases to repositories
  in the fleet configuration. The graph's files grant no access. Hold the job if the alias is unknown or the repository is absent.
  A plain brief key means the job's own repository. Only the operator's submission may add a dependency on a private repository.
  Keep its identity out of published briefs.
* **The board** names the repository of each job and can filter by repository. Job numbers stay unique across the fleet.

## What has to hold

1. **No worker sees another repository.** The controller finds the mirror from the attempt that the token belongs to, never from what the worker asks for.
2. **Keep each repository's work in that repository.** No branch, pull request, claim or prompt includes another repository's name, title,
   output or reason. A waiting job says only that it waits. Recheck visibility before assigning a login. Treat unknown visibility as public.
   As [DESIGN.md](DESIGN.md) explains, code in a build or review can affect its login. Partition the pool by repository so a login used
   for one repository never goes to another. With `MODEL_LOGIN=subscription` the worker has a single login, so refuse a second repository.
3. **One stop covers the fleet.** The board and command name the fleet. The 15-second bound covers all its workers together.
4. **Check ownership before admission.** Reject duplicate entries for the same forge and canonical repository ID within this fleet.
   In step 2 the operator confirms that no other fleet serves the repository, including single-repository installations using `FLEET_REPO`
   on other clusters. Record who confirmed it and when. The fleet cannot enforce exclusivity across cells. Section 5 of
   [adopting Assay](../docs/adopting-assay.md) relies on an audit of the cells' files to report collisions after the fact.
   If a collision is reported, the operators stop the affected fleets and resolve ownership before resuming.
   Per-brief claims can be switched off and cannot prove ownership.
5. **Remove a repository under a stop.** Drain writes already in flight, end attempts, hold jobs and suspend pending effects. Both controllers
   must acknowledge the new configuration before the fleet resumes. Fence an old configuration at leadership and before writes. Reconcile
   any uncertain forge result before the operator hands the repository to another fleet. Keep jobs and history.
6. **Update [DESIGN.md](DESIGN.md) with the change.** Replace its one-repository merge rule in step 2. Rules 7 and 10 still apply to the
   whole fleet. Check the remaining job and landing rules separately for each repository.

## More than one fleet on a cluster

`install.sh --name payments` makes the namespaces `fleet-payments` and `fleet-payments-work`. Without `--name` they stay `fleet` and `fleet-work`. Each fleet has its own database,
keys, network rules, quota and operator token, and may not reach the other's. `uninstall.sh` and the tests take the same option, and remove or try only that fleet.

Reserve `work` and all names ending in `-work`. Validate the complete namespace names before creating anything. Label each namespace with both
the fleet identity and its purpose (controller or workers). Install, uninstall, the GitOps overlay and the tests must refuse existing namespaces
whose labels do not match both values. The upgrade of an unnamed installation requires the operator to verify its existing namespaces first.
Render both directions of every network policy with the chosen names.

Each fleet uses distinct Apps, database roles and OpenBao policy paths. Bind its OpenBao role to the controller's namespace and service account.
An App key can mint tokens for all of that App's installations, so separate keys on a shared App would not separate the fleets.

## In which order

Each step leaves `main` usable. Split preparation into smaller pull requests that still serve only one repository.

1. **Prepare one repository.** Add repository settings to the schema. Copy `merge_mode`, `merge_by`, `merge_at`, `repairs`, `intake`,
   `intake_sha`, `intake_try`, `intake_at` and `intake_note` from `control`. Until the marker in step 2, every version reads and writes
   these settings in `control`, even after an upgrade with only `FLEET_REPO`. Rollback to today's version stays safe while that row is authoritative.
   Scope the queries above and make this version refuse a marked database. Prepare the separate mirrors, clients, trains, worker images
   and environments from the table behind the single-repository limit.
2. **Admit more repositories.** Enable the file, turns, limits, board and rules 1 to 6 only when all the preparation is in place.
   Under a stop, verify every replica runs the new version, retire earlier database credentials and close old connections.
   In one transaction, copy the final settings again and mark the database. From that commit, all reads and writes of those nine
   settings use the repository rows. Require the operator's ownership check for each repository in the file, including the first.
   Once marked, roll back only to a version that honours the marker and understands all the repositories. If none exists, stay stopped and repair
   forward. Never restart a single-repository controller on that database.
3. **Dependencies across repositories.** Before returning to step 2, stop intake and drain or hold all jobs with such dependencies.
4. **Named fleets.** Test two fleets side by side. Roll back only the affected installation to a version that knows its namespaces.
   Keep a named installation stopped if the only earlier version assumes the default names.
5. **The guide.** Link "Create a fleet for your cell" from adopting-assay.md. Keep the single-repository instructions for existing operators.
   A documentation rollback changes no installation.

## How it is shown to work

* The replay runs with its history spread over three repositories, while controllers and workers are killed: every job lands once, in its own repository.
* A worker of one repository asks for another's commits by every way that its token opens, and gets nothing. A search over all that was written to the public one finds nothing of the private one.
* Block one of three independent forge clients. The other two keep landing within the shared limits. Test a shared installation limit separately.
* Stop one fleet while another runs. Verify both directions of isolation between the workers and the other fleet's controller and database.
  Try colliding names, mismatched labels, duplicate entries in one fleet and removal while a write is in flight.
  Check that admission needs the operator's confirmation and rehearse the response to a collision reported by the cross-cell audit.
* Upgrade an existing database with jobs waiting. Compare every setting, cursor, job and pending write. Exercise failover during the upgrade,
  rollback before the marker and refusal of an old replica after it. Prove that no old controller can dispatch or write a second repository's jobs.
  Tighten the merge rule before rollback. Check it still holds afterwards. Add a repository with `merge: auto` and verify it waits
  for its own answer. Refuse the addition with a shared subscription login.
* The author runs the fleet suite with PostgreSQL at each step until the staged fleet workflow runs in CI. Before admitting a second repository,
  test rules 1 and 2 with two private repositories as well as a private and a public one.

## Open

* Does the owner want stronger enforcement of one owner across cells? A global registry is an explicit non-goal in section 5 of
  [adopting Assay](../docs/adopting-assay.md) and the [glossary](../docs/glossary.md). Changing that contract needs an owner decision.
  Step 2 uses operator confirmation and the existing audit. It requires no shared service.
* A spending limit for each repository can wait until somebody needs it.
