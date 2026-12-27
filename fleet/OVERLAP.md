# How the fleet overlaps planned work

These are proposals for the owner to decide. Nothing has been changed. They cover 22 briefs and one draft proposal: 21 briefs are
todo, and desk-containers/31 is blocked. None has an active claim.

| Proposal | Count | Meaning |
|---|---|---|
| deliver | 0 | the fleet already does it |
| absorb | 8 | move what is left of it into the fleet's own work, then close it |
| withdraw | 7 | not needed once the fleet replaces the old path |
| keep | 8 | it does something the fleet does not |

**Why nothing is "deliver".** The fleet does the core of several briefs. But it has only run against a stand-in forge and model, and has
finished no real job. Almost every check of theirs also names a test or script in the older tools, which the fleet does not have.

**When to act.** Withdraw nothing until the fleet has landed real work on a real repository. Until then, just do not start these briefs.

## The decisions that matter most

1. **Do we still want standing desks that a person attaches to in the cluster?** The fleet has no terminal, no intake desk and no
   coordinator. It replaces only the build, review and check work. If one container holding all five desks is enough (desk-containers/42),
   five of the seven withdrawals follow (desk-containers/28, 29, 31, agent-execution/09, cell-api/06). If not, keep those five.
2. **One job runner or two?** The shared launcher (graph-execution/43, 26, 22, 27) also starts agents, limits them and recovers them.
   The fleet cannot replace it yet: it has no Codex support, does not run on a laptop and has no standing roles. Of all these briefs,
   graph-execution/43 has the most behind it: 41 other briefs wait for it, directly or through others. Keep the four, but decide this
   before anyone starts them.
3. **What does a fleet landing count as?** The fleet marks a job `done` as soon as it lands. The lifecycle rules ask for a separate run on
   merged main before `verified`, recorded by `statusgen verifyrun` for the verifier. The fleet does not make that record and may not: its own
   results stay in its database. It lands by pushing to main rather than merging the pull request. The verification briefs cannot be folded in until the owner rules on this.

## Brief by brief

The last column lists the briefs that name this one as a dependency; all are todo. **Bold** ones are outside this list. Before a brief is
withdrawn or absorbed, each brief in that column needs its dependency removed or pointed elsewhere, or it is stranded.

| Brief | What it asks for | Proposal | Why, and what is left | Who depends on it |
|---|---|---|---|---|
| desk-containers/12 | Run each desk as a scheduled job | absorb | The fleet starts workers and reviewers when there is work, in separate pods with no shared disk. Left: an example install for Argo CD and Flux, and a home for scheduled intake and coordination. | **desk-containers/13, 14**, **graph-execution/25** |
| desk-containers/28 | An operator pod for attaching to desks | withdraw | Only useful with standing desks in the cluster (decision 1). The fleet has no attach. | **desk-containers/07**, 29, cell-api/06 |
| desk-containers/29 | Prove that desk cell and its recovery | withdraw | It tests 28. Move its live drills to the fleet: network partition, moving to another node, database restore. | cell-api/05, **cell-api/07** |
| desk-containers/31 (blocked) | Run the older cluster desks through `cellctl` | withdraw | Same reason as 28. Part of its code is already on main, so someone must remove or own it. | **desk-containers/32**, **desktools-v2/17** |
| desk-containers/33 | Several worker and review desks, kept at a set number | withdraw | The fleet's worker limit does this without named desks. Lost: pausing or draining one named desk. | **desk-containers/19, 20, 22**, 28 |
| desk-containers/42 | One container running all five desks | keep | It gives intake and coordination a home. The fleet has neither. | 43 |
| desk-containers/43 | Limited cluster access for that container | keep | Fleet workers cannot reach the cluster at all. If 44 is absorbed, drop the right to start verify jobs. | 44 |
| desk-containers/44 | Start verify jobs from that container | absorb | The fleet runs checks in its own pods. Left: an admission policy, a read-only root, a fixed image digest, and a run the board accepts. | none |
| agent-execution/08 | Run verification on Kubernetes | absorb | Worker pods already have no forge key and no cluster token. Left: rows 1 (refuse images named only by tag), 4 (treat a pod as gone only when it is) and 6 (read-only root). | none |
| agent-execution/09 | Run standing desks on Kubernetes | withdraw | Goes with 28 (decision 1). | agent-execution/08, desk-containers/28 |
| graph-execution/21 | A controller that survives crashes and never runs a job twice | absorb | The closest match. Tests with a real database and simulated pods cover crashes, stop and late results. Left: a drain, a versioned export, replay from recorded facts, and all five acceptance rows, which name tests in another module. | agent-execution/08, **agent-execution/04**, **cell-api/02**, **graph-execution/05, 24** |
| graph-execution/22 | One adapter for Codex and Claude on a local machine | keep | The fleet can run an outside agent command, but only over one model API and only in a pod. | 27, **agent-execution/03**, **delivery-profiles/07** |
| graph-execution/26 | One shared launcher for desks and workflows | keep | See decision 2. | 21, 22, 27, **agent-execution/03**, **delivery-profiles/03, 04**, **performance-collection/09** |
| graph-execution/27 | Move the five desks onto that launcher | keep | The fleet covers no intake, coordinator or attached desk. If the fleet takes over build and review, narrow this to the desks that remain. | agent-execution/09, **agent-execution/05**, desk-containers/33 |
| graph-execution/43 | Controlled access to that launcher | keep | See decision 2. 26 cannot start without it. | 26 |
| cell-api/05 | Package the desk read service for Kubernetes | keep | The fleet's board shows only fleet jobs, not the read service's data. It must stop waiting for desk-containers/29. | 06 |
| cell-api/06 | Connect the operator pod to that service | withdraw | There is nothing to connect if 28 goes. | **cell-api/07** |
| verification-handoff/02 | Never lose a failed verification | absorb | A failure before landing goes back to the builder with its output. A failure on work already on main makes the job its own repair, once. Left: file an issue, and handle checks the fleet cannot run. | 04 |
| verification-handoff/04 | Find and claim the repair work | absorb | Before landing, the same job is retried. Landed work that fails its checks is repaired once by its own job. Left: failures that the verify desk finds. | 05 |
| verification-handoff/05 | Verify again after the repair | absorb | A repair lands only if the original checks pass on that commit. Left: the recorded run on main, which stays the verifier's. | 06, **statusgen/35** |
| verification-handoff/06 | Prove the handoff and update desk guidance | withdraw | It tests the old tools' handoff. Test the three absorbed pieces in the fleet instead. | none |
| verifyrun-services/05 | Mark which checks need a database | keep | The fleet leaves such checks to the owner (`needs: [database]` in the brief says it now); its workers have no database. This makes the existing route work for four briefs. | none |
| Draft: verification during review | Check the merged result before landing and credit it | absorb | The fleet checks the exact commit that lands. Left: compare with a separate run after landing, and collect the evidence outside the pod that runs the change. The draft keeps merging with a person; the fleet can merge by itself. | none |

## What absorbing would add to the fleet

- **Safer pods:** read-only root, images fixed by digest, an admission policy, and proof that a deleted pod has stopped. Today a
  replacement can start before the old pod is gone. The old pod's results are refused, but it may still be running.
- **Repairs after landing:** for failures that the verify desk finds, not only for those the fleet finds.
- **A run the board accepts:** a fleet pod that carries out a run ordered by the verifier, after decision 3. The fleet itself writes no record.
- **More kinds of checks:** those that need a named host, a service, a cluster, a model or a person are left to the owner today.
- **Real proof:** a real forge, a real model, and a lost machine under load.
