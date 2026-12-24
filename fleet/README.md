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
fleet briefs import --dir . --json > jobs.json && fleet submit jobs.json
```

## Try it without a real forge or model

On a throwaway cluster only:

```sh
fleet/deploy/build.sh --k3s && fleet/deploy/install.sh --context <cluster> --test
python3 fleet/tools/replay.py make --repo . --last 50 --out /tmp/replay       # 50 real landings as jobs
fleet/deploy/test/load-replay.sh --context <cluster> /tmp/replay
fleet set merge_mode=auto daily_usd_cap=100 && fleet submit /tmp/replay/jobs.json
```

## Stop

The button on the board, `fleet stop`, or, with only the database reachable, `fleet stop --db`. It ends every attempt in one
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

[DESIGN.md](DESIGN.md) has the rules that must always hold and why.
