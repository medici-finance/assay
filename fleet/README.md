# fleet

One small service that runs coding jobs ("briefs") on Kubernetes. Each job gets its own worker pod, is reviewed and checked on
the exact commit that will land, and lands once. One PostgreSQL database holds all state. One stop halts everything.

It is meant to replace the claim, dispatch, board, evidence and verify tools, one at a time. None has been replaced yet.

## Install

```sh
fleet/deploy/build.sh                                                        # build the images, then push them to your registry
fleet/deploy/install.sh --context <cluster> --set FLEET_REPO=owner/name --image <registry>/fleet:<tag>
```

It asks for a forge token (or GitHub App key) and a model key, and makes every other secret itself. It starts careful: nothing
merges without your approval, and model calls are refused until you set a daily budget. Then:

```sh
kubectl --context <cluster> -n fleet port-forward service/fleet-controller 8080:8080    # the board: http://localhost:8080
fleet set daily_usd_cap=100 max_workers=10
fleet set intake=on                                                          # take briefs from main by itself, or once by hand:
fleet briefs import --dir . --json > jobs.json && fleet submit jobs.json
```

While the old tools still run beside it, both take the same claim before they build a brief. Set `CLAIM_NAME` if they use a short name
for this repository (`ASSAY_REPO_ALIASES`), or the two will not see each other's claims. A job waits as long as someone else holds
its brief, however old that claim is; its reason on the board says who, and how to end it.

To write evidence into the briefs and approve pull requests, the fleet needs two more GitHub Apps, a verifier and a reviewer. Set
`VERIFIER`, `REVIEWER`, their App ids and `FLEET_ON_BEHALF_OF` (see `deploy/base/fleet.env`), and pass the keys as
`VERIFIER_FORGE_APP_KEY_FILE` and `REVIEWER_FORGE_APP_KEY_FILE`. Without them the evidence stays in the database, and the board says
how much is owed.

For the first run on real GitHub, follow [SETUP.md](SETUP.md).

## Try it without a real forge or model

On a throwaway cluster only:

```sh
fleet/deploy/build.sh --k3s && fleet/deploy/install.sh --context <cluster> --test
python3 fleet/tools/replay.py make --repo . --last 50 --out /tmp/replay       # 50 real landings as jobs
fleet/deploy/test/load-replay.sh --context <cluster> /tmp/replay
fleet set merge_mode=auto daily_usd_cap=100 && fleet submit /tmp/replay/jobs.json
```

## Stop

The button on the board, `fleet stop`, which asks every second until a controller answers, or, with only the database reachable, `fleet stop --db`. It ends every attempt in one
transaction: tokens stop working, no pod starts, no forge write or model call begins, and every worker pod is killed. A forge write that
is already on the wire may still finish. `fleet resume` continues where it was; no job loses a try.

## Tests

```sh
cd fleet
GOWORK=off go test ./...                                     # database tests are skipped without a server
FLEET_TEST_DSN='postgres://postgres:x@127.0.0.1:5432/postgres' GOWORK=off go test ./internal/control     # a disposable PostgreSQL
deploy/test/netpol.sh --context <throwaway cluster>          # workers reach the controller and nothing else
python3 tools/chaos.py --context <throwaway cluster> --out /tmp/run    # kill workers and the controller while it works
```

A brief should name every file its job may change in its `files:` list. A change to any other file, except program source and
documentation, waits for you.

[DESIGN.md](DESIGN.md) has the rules that must always hold and why.
