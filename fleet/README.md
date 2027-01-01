# fleet

One small service that runs coding jobs ("briefs") on Kubernetes. Each job gets its own worker pod, is reviewed and checked on
the exact commit that will land, and lands once. One PostgreSQL database holds all state. One stop halts everything.

It is meant to replace the claim, dispatch, board, evidence and verify tools, one at a time. None has been replaced yet.

## Install

```sh
fleet/deploy/build.sh                                                        # build the images, then push them to your registry
fleet/deploy/install.sh --context <cluster> --set FLEET_REPO=owner/name --image <registry>/fleet:<tag>
```

It asks for a forge token (or GitHub App key) and a model key (or, for a trial of your own, your
Claude subscription, or a pool of Codex logins in OpenBao, see [SETUP.md](SETUP.md)), and makes every other secret itself. It starts careful: nothing
merges without your approval, and model calls are refused until you set a daily budget. Then:

```sh
kubectl --context <cluster> -n fleet port-forward service/fleet-controller 8080:8080    # the board: http://localhost:8080
fleet set daily_usd_cap=100 max_workers=10
fleet set intake=on                                                          # take briefs from main by itself, or once by hand:
fleet briefs import --dir . --json > jobs.json && fleet submit jobs.json
```

`submit` queues every job in the file, also those that wait for others. It leaves out briefs that cannot be read and prints each with its
reason. Jobs that are there already stay as they are, so it can be repeated.

When a job waits for your approval and its work is not right yet, send it back and say what must be put right, on the job's page of the board or with
`fleet sendback JOB HEAD "TEXT"`. The next build carries on from that commit, and the next review looks whether it is done.

While the old tools still run beside it, both take the same claim before they build a brief. Set `CLAIM_NAME` if they use a short name
for this repository (`ASSAY_REPO_ALIASES`), or the two will not see each other's claims. A job waits as long as someone else holds
its brief, however old that claim is; its reason on the board says who, and how to end it.

To approve pull requests, the fleet needs one more GitHub App, or on GitLab one more account, a reviewer. Set `REVIEWER`, its App ids and `FLEET_ON_BEHALF_OF` (see
`deploy/base/fleet.env`), and pass the key as `REVIEWER_FORGE_APP_KEY_FILE`. Without it nothing is approved there, the board says how
many approvals are owed, and nothing lands unless you approve it, whatever `merge_mode` says.

The fleet writes nothing into the briefs or their records. Whether a landed brief counts as verified on main is still decided by
`statusgen verifyrun` and the verify desk (see "Records of runs" in [DESIGN.md](DESIGN.md)).

One fleet serves one repository; the plan for a whole cell is in [CELLS.md](CELLS.md).

For the first run on real GitHub or on a GitLab server, follow [SETUP.md](SETUP.md). `FORGE` chooses which of the two it is.

## With your own database and secrets

`install.sh` runs its own PostgreSQL and makes the Secrets. Where a GitOps tool applies the manifests, another tool makes the Secrets, or
a database is already there, copy `deploy/overlays/gitops` instead. It starts stopped: no controller, no room for a worker, and an
image digest that does not exist. `deploy/base` has no database; `deploy/components/bundled-database` adds the one that `install.sh` uses.

1. Make these Secrets in the namespace `fleet`. To use other names or keys, change them in `controller.yaml`. The pod waits until all are there.

   | Secret | Keys | |
   |---|---|---|
   | `fleet-database` | `uri` | `postgres://USER:PASSWORD@HOST:5432/DATABASE`, for a user that owns the database. The controller makes its tables |
   | `fleet-database-ca` | `ca.crt` | the CA of the database server, whose certificate must name HOST |
   | `fleet-controller` | `operator-token`, `attempt-secret` | two random values; `attempt-secret` has at least 32 characters |
   | `fleet-model` | `api-key` | the model key; with `MODEL_LOGIN=subscription` it is `subscription-token` instead, and with `MODEL_LOGIN=codex` the Secret is not needed |
   | `fleet-forge-apps` | `app.pem` | the key of the Landing App; also `reviewer.pem` if you use the Reviews App |

2. Put the repository, the App numbers and the worker image in `fleet.env`, and the controller image in `kustomization.yaml`, both by digest.
   After a later change to `fleet.env`, restart the controller: it reads its settings at start.
3. Set the controller to 1 replica. Once it is up, run `fleet set max_workers=1 daily_usd_cap=20 merge_mode=approve`. `max_workers` starts at 60.
4. Set the quota of `fleet-work` to 1 pod, then run `fleet set intake=on`.

The database holds all state, so back it up. Do not put it behind a pooler in transaction mode: the leader holds a session lock.
`runtimeClassName` in `controller.yaml` covers the controller only. For the workers, which run code that nobody has read, set
`WORKER_RUNTIME_CLASS` in `fleet.env`, and `WORKER_NODE_SELECTOR` if only some nodes have that runtime. The worker's
tests pass in a bare gVisor sandbox, and no attempt to steal the attempt token worked there. No run on a cluster under gVisor or Kata has
been tried. One thing differs under gVisor: a job can end or freeze its own worker with a signal. That counts as a lost worker, and the job is
held for the owner after `MAX_LOSSES`.

Each GitHub token the fleet makes is good for `FLEET_REPO` alone, also when the App is installed on more repositories.

## Try it without a real forge or model

On a throwaway cluster only. `install.sh` refuses to put a fleet for tests over a real one, and the reverse:

```sh
fleet/deploy/build.sh --k3s && fleet/deploy/install.sh --context <cluster> --test
python3 fleet/tools/replay.py make --repo . --last 50 --out /tmp/replay       # 50 real landings as jobs
fleet/deploy/test/load-replay.sh --context <cluster> /tmp/replay
fleet set merge_mode=auto daily_usd_cap=100 && fleet submit /tmp/replay/jobs.json
```

## Stop

The button on the board, `fleet stop`, or, with only the database reachable, `fleet stop --db`. The first two ask every second until a
controller answers. Every worker is gone within 15 seconds, also when
controllers are dead or frozen ([DESIGN.md](DESIGN.md) has the time of each case and one exception). It ends every attempt in one
transaction: tokens stop working, no pod starts, no forge write or model call begins, and every worker pod is killed. A forge write that
is already on the wire may still finish. `fleet resume` continues where it was; no job loses a try.

## Tests

**No CI job runs these tests yet.** `ci.yml` only builds and vets the module. The job that runs them waits in `ci/staged-workflows/fleet.yml`
until a maintainer promotes it, so until then run them yourself before a merge.

```sh
cd fleet
GOWORK=off go test ./...                                     # tests that need a database are skipped without one, but fail if CI is set
export FLEET_TEST_DSN='postgres://postgres:x@127.0.0.1:5432/postgres'                                    # a disposable PostgreSQL
GOWORK=off go test -timeout 30m ./cmd/fleet ./internal/control ./internal/server ./internal/store        # those that need it
deploy/test/netpol.sh --context <throwaway cluster>          # workers reach the controller and nothing else
deploy/test/netpol-openbao.sh --context <cluster>            # only the controller reaches OpenBao (pool of Codex logins)
python3 tools/chaos.py --context <throwaway cluster> --out /tmp/run    # kill workers and the controller while it works
```

Run them on Linux. On macOS the tests of `cmd/fleet` and `internal/worker` do not compile, as they use what only Linux has; the others do. There, use a
Linux container with Go, git, bash, Python and Node 22.13 or later. Tests of the worker as PID 1 also need root and `unshare`, and are skipped without root.
`chaos.py` has to run on the only node of its cluster, where it can see the worker processes.

A brief should name every file its job may change in its `files:` list. A change to any other file, except program source and
documentation, waits for you.

[DESIGN.md](DESIGN.md) has the rules that must always hold and why.
