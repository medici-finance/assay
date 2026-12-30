# One fleet for a cell

**A plan. None of this is built.** Today one fleet serves one repository (`FLEET_REPO`), and its manifests allow one fleet on a cluster.

A cell is one lead and its agents, accountable for a set of repositories ([adopting-assay.md](../docs/adopting-assay.md), section 5). A fleet
should serve a cell: one board, one stop, one limit on workers and money, one pool of logins, for all repositories of the cell. Another cell gets
a fleet of its own, on the same cluster or on another.

## What the operator writes

One file, `cell.yaml`, in the fleet's configuration. Settings that are not about a repository stay where they are, in `fleet.env`.

```yaml
cell: payments
repos:
  - name: example-org/app
    merge: auto              # the most that is ever allowed here; the default is approve
  - name: example-org/infrastructure
    merge: approve           # a merge here changes a running system
    workers: 1               # at most so many at a time; no line: only the fleet's own limit
  - name: other-org/library
    installation: 123456     # only if it is not the fleet's own
```

* **It is configuration of the operator, not `topology.yaml`.** That file says which repositories a cell owns, and adopting-assay.md rules out that anything
  reads it to decide about writes. The fleet warns if the two differ, and does no more.
* **A repository that is not in the file is never written to,** also if the Apps are installed there.
* **`FLEET_REPO` alone goes on working.** It is a cell with one repository, so no fleet that runs has to change anything.
* What a repository may do is fixed in the file. The board can make it stricter, never looser: `auto` holds only if the fleet **and** the repository say so.

## What changes inside

The jobs already carry their repository, and are unique for repository and brief. What is single today sits in the controller.

| Today, once | Then |
|---|---|
| the mirror, `main` and its age | for each repository |
| the forge client, its tokens, the reviewer | for each repository; the keys may be the same. A token stays good for one repository |
| the merge train | for each repository; a landing in one never makes work in another stale |
| intake, the claim name, required checks | for each repository |
| `CODEX_PUBLIC_REPO`, the data class, later the choice of model provider | for each repository |
| worker limit, day's money, write limit, logins, leader, stop | once, for all |

* **A slow or broken repository holds up only itself.** The loop does one step after another today, and one forge that hangs would stop all. Reading the forge
  moves out of the shared loop, with a time limit for each repository.
* **Turns.** Work closest to landing goes first, as now. Among equals the repositories take turns, so that a long list in one does not starve another.
* **Dependencies across repositories.** A job may wait for `owner/name:stream/NN`. If that repository is not in the file, the job is held and says so. A brief
  without the prefix means its own repository. How a brief writes that is for statusgen to decide; until then only a submitted job can say it.
* **The board** names the repository at each job and can show one alone. Job numbers stay unique in the whole fleet, so all commands work as they do.

## What has to hold

1. **No worker sees another repository.** The controller finds the mirror from the attempt that the token belongs to, never from what the worker asks for.
2. **Nothing of a private repository gets into a public one:** no name, title, output or reason of another repository's job in a branch, pull request, claim or prompt. A job
   that waits for a private one says on the forge only that it waits.
3. **The stop is one stop**, for all repositories, within the same 15 seconds.
4. **A repository belongs to one fleet.** Shared claims keep two fleets from building one brief; the second fleet must also refuse at its start, and not find out at the first landing.
5. **A repository that is taken out of the file** gets no more writes at once. Its jobs are held, not deleted.
6. All rules of [DESIGN.md](DESIGN.md) hold for each repository as they do now for the one.

## More than one fleet on a cluster

`install.sh --name payments` makes the namespaces `fleet-payments` and `fleet-payments-work`. Without `--name` they stay `fleet` and `fleet-work`. Each fleet has its own database,
keys, network rules, quota and operator token, and may not reach the other's. `uninstall.sh` and the tests take the same option, and remove or try only that fleet.

A pool of logins belongs to one fleet: its role at OpenBao is bound to the fleet's namespace and account. Two fleets never share one, since a login that is renewed in one place dies in the other.

## In which order

Each is a pull request of its own that leaves `main` usable.

1. **Room for many, with one.** What is single in the controller moves into one value for each repository. Nothing behaves differently; all present tests pass unchanged.
2. **Many.** `cell.yaml`, turns, limits and merge rules for each repository, the board. The fake forge serves three repositories: one private, one public, one that hangs.
3. **Dependencies across repositories.**
4. **`--name`**, with two fleets side by side on the test cluster.
5. **The guide:** "Create a fleet for your cell" in place of the present SETUP.md for one repository, linked from adopting-assay.md.

## How it is shown to work

* The replay runs with its history spread over three repositories, while controllers and workers are killed: every job lands once, in its own repository.
* A worker of one repository asks for another's commits by every way that its token opens, and gets nothing. A search over all that was written to the public one finds nothing of the private one.
* With the forge of one repository hanging, refusing or limiting, the others land at their usual pace.
* One stop ends the workers of all repositories in time; with two fleets, it does not touch the other.
* A database of today's fleet is taken over without a job lost, waiting ones included.

## Open

* Whether two cells may ever share a repository. This plan says no.
* What the brief format says about dependencies across repositories (statusgen).
* A limit on money for each repository. Not planned until somebody needs it.
