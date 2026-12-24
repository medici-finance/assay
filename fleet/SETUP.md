# First real run

What you need, and every step in order. Do it on a **test repository** first: a private copy of the real one. The fleet has
not run on real GitHub or with a real model yet, so expect to stop at the first surprise.

Keys go from your computer straight into the cluster. Never paste one into a chat, an issue or a pull request.

## 1. What to have ready

| | Needed |
|---|---|
| Cluster | Kubernetes with amd64 nodes, storage for one 20 GiB volume, and a network plugin that enforces NetworkPolicy. Without that a worker could reach the internet; step 6 checks it. |
| Room | 1 CPU and 2 GiB for the service, plus 0.5 CPU, 1 GiB of memory and 10 GiB of disk per worker. For a trial with 3 workers: 4 CPUs and 8 GiB. |
| Registry | A place to push two images that the cluster can pull from. |
| Your computer | `docker`, `kubectl`, `openssl`, `git`, `gh`, Go 1.27, and a checkout of this repository. |
| Model key | A key of its own, made for the fleet, with a monthly limit set at the provider. The fleet has a daily limit too (step 7). |

Until the fleet is on `main`, it is only on its branch. Run every command from the top folder of that checkout:

```sh
git fetch origin && git switch claude/fleet-service
```

## 2. The test repository

Make an empty private repository, then copy only `main` into it:

```sh
gh repo create OWNER/fleet-trial --private
```

```sh
git push https://github.com/OWNER/fleet-trial.git origin/main:refs/heads/main
```

Turn Actions off in its settings, so that copied workflows do not run there.

## 3. Three GitHub Apps

Make three under *Settings → Developer settings → GitHub Apps → New GitHub App*. They must differ: the one that writes code may not
vouch for it. For each, switch the webhook off, set these **repository permissions**, and install it on the test repository only.

| App | Contents | Pull requests | Does |
|---|---|---|---|
| Landing | Read and write | Read and write | pushes job branches, opens pull requests, lands approved jobs |
| Evidence | Read and write | Read and write | writes check results into the briefs, on a branch with a pull request |
| Reviews | Read-only | Read and write | approves the commit it reviewed |

Leave *Workflows* unset on all three: GitHub then refuses any job that changes a workflow file, and that job waits for you.

If `main` is protected, the Landing App has to be on the rule's bypass list, because it pushes the checked commit itself. Do not add
the other two.

For each App, note the **App ID** (on its settings page), the **installation ID** (the number at the end of the address when you open
the installation), and make a **private key** (a `.pem` file). For Evidence and Reviews also the account number:

```sh
gh api 'users/APP-NAME%5Bbot%5D' --jq .id
```

## 4. Build the images and push them

The worker image needs the tools that your checks run. This one has Go, git, bash, make, jq and Python, and the Go modules of the
repository it is given. Workers have no internet, so what is not in the image is not there.

```sh
fleet/deploy/build.sh --worker-go --modules .
```

```sh
for i in fleet fleet-worker-go; do docker tag $i:dev REGISTRY/$i:trial1 && docker push REGISTRY/$i:trial1; done
```

## 5. Install

`--context` names the cluster, and nothing else is touched. It asks for no key that a file already gives, prints none, and asks for the
model key without showing it. `ROSTER-NAME` is your name in the Assay roster, not your GitHub login.

```sh
FORGE_APP_KEY_FILE=landing.pem \
VERIFIER_FORGE_APP_KEY_FILE=evidence.pem \
REVIEWER_FORGE_APP_KEY_FILE=reviews.pem \
fleet/deploy/install.sh --context CLUSTER \
  --image REGISTRY/fleet:trial1 --set WORKER_IMAGE=REGISTRY/fleet-worker-go:trial1 \
  --set FLEET_REPO=OWNER/fleet-trial \
  --set FORGE_APP_ID=... --set FORGE_INSTALLATION_ID=... \
  --set VERIFIER=APP-NAME:ACCOUNT-NUMBER --set VERIFIER_FORGE_APP_ID=... --set VERIFIER_FORGE_INSTALLATION_ID=... \
  --set REVIEWER=APP-NAME:ACCOUNT-NUMBER --set REVIEWER_FORGE_APP_ID=... --set REVIEWER_FORGE_INSTALLATION_ID=... \
  --set FLEET_ON_BEHALF_OF=ROSTER-NAME
```

Delete the `.pem` files afterwards. After this, nothing runs yet: no model budget is set and no brief is taken in.

## 6. Check that workers are shut in

```sh
fleet/deploy/test/netpol.sh --context CLUSTER
```

Every line must pass. If "blocked" lines fail, the cluster's network plugin does not enforce NetworkPolicy: stop here.

## 7. Start with one job

Open the board with the first command, then `http://localhost:8080`. The second shows the token it asks for.

```sh
kubectl --context CLUSTER -n fleet port-forward service/fleet-controller 8080:8080
```

```sh
kubectl --context CLUSTER -n fleet get secret fleet-secrets -o go-template='{{.data.OPERATOR_TOKEN | base64decode}}'
```

One worker, 20 dollars a day, every merge waits for you:

```sh
kubectl --context CLUSTER -n fleet exec deploy/fleet-controller -- fleet set max_workers=1 daily_usd_cap=20 merge_mode=approve
```

```sh
kubectl --context CLUSTER -n fleet exec deploy/fleet-controller -- fleet set intake=on
```

The fleet now takes the briefs that can start. When a job shows up under *Needs you* on the board, read its pull request and approve it there.
**Approve on the board, not with GitHub's merge button**: the fleet lands the exact commit it checked.

## 8. Before you raise the numbers

* Press **Stop** while a worker is busy. Every worker should be gone within 15 seconds. Then press **Resume**.
* Look at the cost of the first finished jobs on the board before you raise `daily_usd_cap`.
* Then raise `max_workers` to 3, later more.

If the board cannot be reached, this stops everything too:

```sh
kubectl --context CLUSTER -n fleet exec deploy/fleet-controller -- fleet stop --db
```

## 9. On the real repository

Install into a cluster of its own, or remove the trial and its data first with `fleet/deploy/uninstall.sh --context CLUSTER --delete-data`. Then the same steps with
the real repository's name. While the old tools still run there, set `CLAIM_NAME` to the short name they use for it
(`ASSAY_REPO_ALIASES`), so that both never build the same brief.
