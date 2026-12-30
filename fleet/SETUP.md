# First real run

What you need, and every step in order. Do it on a **test repository** first: a private copy of the real one. The fleet has
not run on real GitHub, on gitlab.com, on a company's GitLab or with a real model yet, so expect to stop at the first surprise.
No CI job runs its tests yet either: see "Tests" in the [README](README.md#tests).

It works with GitHub, with gitlab.com and with a GitLab server of your own; the setting `FORGE` chooses. One installation works on one repository. For
GitLab, do [2 and 3 for GitLab](#2-and-3-for-gitlab) instead of steps 2 and 3, and use the second command in step 5.

Keys go from your computer straight into the cluster. Never paste one into a chat, an issue or a pull request.

## 1. What to have ready

| | Needed |
|---|---|
| Cluster | Kubernetes with amd64 nodes, storage for one 20 GiB volume, and a network plugin that enforces NetworkPolicy. Without that a worker could reach the internet; step 6 checks it. |
| Room | 1 CPU and 2 GiB for the service, plus 0.5 CPU, 1 GiB of memory and 10 GiB of disk per worker. For a trial with 3 workers: 4 CPUs and 8 GiB. |
| Registry | A place to push two images that the cluster can pull from. |
| Your computer | `docker`, `kubectl`, `openssl`, `git`, `gh`, Go 1.27, and a checkout of this repository. |
| Model key | A key of its own, made for the fleet, with a monthly limit set at the provider. The fleet has a daily limit too (step 7). Or, for a trial of your own work, [your Claude subscription](#with-your-claude-subscription), or [a pool of Codex logins](#with-a-pool-of-codex-logins). |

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

## 3. Two GitHub Apps

Make two under *Settings → Developer settings → GitHub Apps → New GitHub App*. They must differ: the one that writes code may not
vouch for it. For each, switch the webhook off, set these **repository permissions**, and install it on the test repository only.

| App | Contents | Pull requests | Checks | Commit statuses | Does |
|---|---|---|---|---|---|
| Landing | Read and write | Read and write | Read-only | Read-only | pushes job branches, opens pull requests, lands approved jobs |
| Reviews | Read-only | Read and write | No access | No access | approves the commit it reviewed |

Leave *Workflows* unset on both: GitHub then refuses any job that changes a workflow file, and that job waits for you.

If `main` is protected, the Landing App has to be on the rule's bypass list, because it pushes the checked commit itself. Do not add
the other one.

**Required checks.** GitHub does not ask an App on that list for the checks that `main` requires, so the fleet does: it lands a job only when all of them have
passed on the head of its pull request, whether a ruleset or the classic protection of the branch asks for them. What needs which permission: the results need
*Checks* and *Commit statuses*; the rules need *Metadata*, which every App has, and *Contents*. An App that was installed before *Checks* and *Commit
statuses* were added gets them only once you accept them on the page of the installation. Until then no job lands where checks are required, and each says why.

Add *Actions*: Read-only as well if a workflow can run more than once for the same commit, for instance when a pull request is edited. Several runs of one required
check then stand side by side, and only the list of workflow runs tells whether an older one that did not pass is replaced by the newest. Without the permission such
a job waits and says so.

* While one is open, the job waits and names it. After an hour the board lists it under what needs you, since a check that never starts looks the same.
* One that failed or ran out of time sends the job back with its name and link, and counts as a try. One that was cancelled or could not start says nothing about
  the work, so the job waits; start it again on GitHub.
* If the rule names the App that a check has to come from, one of the same name from elsewhere does not count.
* They ran on the pull request, not on the merge with `main` that lands. On that one the fleet runs the checks of the brief. "Require branches to be up to
  date" is therefore not kept.
* On a repository with rules of its own, look at three places before the first job: the bypass list of **every** ruleset on `main`, *Restrict who can push* in the
  classic protection, and checks that ask for something the brief does not, such as a changelog entry. The builder is told to add one as the repository's README says.
* The rules *Require workflows to pass* and those about code scanning, quality and coverage cannot be read this way. With one of them on `main` nothing lands, and the job names the rule.

For each App, note the **App ID** (on its settings page), the **installation ID** (the number at the end of the address when you open
the installation), and make a **private key** (a `.pem` file). For Reviews also the account number:

```sh
gh api 'users/APP-NAME%5Bbot%5D' --jq .id
```

## 2 and 3 for GitLab

**A project.** The fleet works on the briefs that lie under `docs/streams/` on `main`. For a first run, make an empty private project (without a
README) and fill it with the small one that is here, which has two briefs for a few lines of Python each:

```sh
cp -r fleet/deploy/test/trial /tmp/fleet-trial && cd /tmp/fleet-trial && git init -b main && git add . && git commit -m "Fleet trial"
```

```sh
git push https://gitlab.com/GROUP/PROJECT.git HEAD:main && cd -
```

It needs no Go modules, so leave `--modules .` out in step 4. Look at these settings of the project:

| Setting | Value | Why |
|---|---|---|
| Repository → Protected branches, `main` | *Allowed to push*: Maintainers. *Force push*: off | The fleet pushes the commit it checked itself. If "No one" may push, no job can land. |
| Merge requests → *Delete source branch* | either | |
| CI/CD | as you like | A pipeline that runs on `main` runs for the fleet's commits too. |
| Merge requests → *Pipelines must succeed* | as you like | A push does not ask for it, so the fleet does: with it on, a job lands only when the pipeline of its merge request has succeeded for exactly its commit. A failed one sends the job back; after an hour without a result the board shows it to you. *Merged results pipelines* run for another commit, so with those on no job lands. Rules for *status checks* of outside services (a paid edition) are not looked at. |
| Merge requests → Approvals, only in paid editions | nothing required, or 1 | The reviewer's approval counts as one. The fleet lands with a push, which does not ask for approvals, and the board does. |

**Two accounts.** They must differ, as with GitHub: the one that writes code may not vouch for it, and GitLab alone does not stop an author from
approving. Use service accounts or ordinary users, not your own.

| Account | Role in the project | Token | Does |
|---|---|---|---|
| Landing | Maintainer | scope `api` | pushes job branches, opens merge requests, lands approved jobs |
| Reviews | Developer | scope `api` | approves the commit it reviewed |

Make them members of this project only, not of the group. For each, make an access token (*User settings → Access tokens*) with an end date of at
most three months, and save it in a file. When a token ends, the fleet stops writing and says so, and nothing is lost; `install.sh --renew FORGE_TOKEN`
(or `REVIEWER_FORGE_TOKEN`) puts the new one in. For Reviews, note the user name and the number that *User ID* shows on its profile.

**gitlab.com.** Each account is a user there with a confirmed address, and counts as a member of the group: a private group of the free plan takes only a
few. Everything else is as on a server of your own.

**The way there.** The cluster has to reach the server over https. If no public authority signed its certificate, get the one that signed it as a PEM file.

## 4. Build the images and push them

The worker image needs the tools that your checks run. This one has Go, git, bash, make, jq and Python, and the Go modules of the
repository it is given. Workers have no internet, so what is not in the image is not there.

```sh
fleet/deploy/build.sh --worker-go --modules .
```

```sh
for i in fleet fleet-worker-go; do docker tag ${i}:dev REGISTRY/${i}:trial1 && docker push REGISTRY/${i}:trial1; done
```

A check whose program is not in the image fails with `command not found`, and says nothing about the work. If you have an image with the tools already, put
the fleet on top of it with `--tools IMAGE` in place of `--worker-go --modules .`, and push `fleet-worker-tools`. For assay or a copy of it that is the image each
release makes (take the newest), which has `statusgen`, Go, Node and PostgreSQL:

```sh
fleet/deploy/build.sh --tools ghcr.io/medici-finance/verify-runner:v1.0.110
```

**GitHub's registry.** There `REGISTRY` is `ghcr.io/OWNER`, in small letters. Your login needs the right to write packages:

```sh
gh auth refresh -h github.com -s write:packages
```

```sh
gh auth token | docker login ghcr.io -u YOUR-LOGIN --password-stdin
```

If the push ends with `The token provided does not match expected scopes`, Docker has a token without that right: `gh auth status` must list `write:packages`; then log in
again with the second command. If the push ends with `permission_denied: create_package`, you may not create packages under that OWNER. Use your own login as OWNER, or ask an owner of the
organization to allow it (*Settings → Packages*). A new package is private. Leave it so.

**A private image.** The cluster then needs a login to pull it. Make a classic token on GitHub with only `read:packages`, or the like at another registry, and put
`REGISTRY_USER=YOUR-LOGIN` in front of the command in step 5. It asks for the token without showing it.

## 5. Install

`--context` names the cluster, and nothing else is touched. It asks for no key that a file already gives, prints none, and asks for the
model key without showing it. `ROSTER-NAME` is your name in the Assay roster, not your GitHub login.

```sh
FORGE_APP_KEY_FILE=landing.pem \
REVIEWER_FORGE_APP_KEY_FILE=reviews.pem \
fleet/deploy/install.sh --context CLUSTER \
  --image REGISTRY/fleet:trial1 --set WORKER_IMAGE=REGISTRY/fleet-worker-go:trial1 \
  --set FLEET_REPO=OWNER/fleet-trial \
  --set FORGE_APP_ID=... --set FORGE_INSTALLATION_ID=... \
  --set REVIEWER=APP-NAME:ACCOUNT-NUMBER --set REVIEWER_FORGE_APP_ID=... --set REVIEWER_FORGE_INSTALLATION_ID=... \
  --set FLEET_ON_BEHALF_OF=ROSTER-NAME
```

On GitLab:

```sh
FORGE_TOKEN_FILE=landing.token \
REVIEWER_FORGE_TOKEN_FILE=reviews.token \
fleet/deploy/install.sh --context CLUSTER \
  --image REGISTRY/fleet:trial1 --set WORKER_IMAGE=REGISTRY/fleet-worker-go:trial1 \
  --set FORGE=gitlab --set FORGE_URL=https://gitlab.com \
  --set FLEET_REPO=GROUP/PROJECT \
  --set REVIEWER=USER-NAME:USER-NUMBER \
  --set FLEET_ON_BEHALF_OF=ROSTER-NAME
```

For a server of your own, `FORGE_URL` is its address. It begins with `https://`. The fleet does not start with an `http://` address, except on its own machine, unless you set
`FORGE_PLAIN_HTTP=on`: its key for the forge then travels unencrypted. An installation that has such an address needs the setting with the next update. Put `FORGE_CA_FILE=authority.pem` in front if the server's certificate needs it. A server below a path is given with it, as in
`https://example.com/gitlab`, and a project inside several groups as `GROUP/SUBGROUP/PROJECT`.

Go builds take as much memory as the node has processors. For a repository with Go code, and with Claude Code in the worker, add
`--set WORKER_MEMORY_LIMIT=6Gi --set WORKER_CPU_LIMIT=4`; the default of 2 GiB is for small jobs. A worker that used too much shows `OOMKilled`.

Delete the `.pem` and `.token` files afterwards. After this, nothing runs yet: no model budget is set and no brief is taken in.

### With your Claude subscription

In place of a model key, the fleet can use the Claude subscription (Pro, Max, Ultra, Team or Enterprise) of the person who runs it. It is meant for a trial with one worker.
Anthropic allows this login for your own ordinary use of Claude Code. It may not be shared, and it is not for a service that works for others: for a team or
for many workers, use a key.

| | Key | Subscription |
|---|---|---|
| Cost | billed by use | covered by the plan, whose limits you share with Claude on your own computer |
| Daily budget | exact | approximate: counted at list prices by Claude Code, without the runs that were cut off |
| Limit reached | workers wait for the next day | the worker waits and goes on by itself when the plan allows it |
| Where it is | with the controller only | also in each worker that writes or reviews, where the code it runs can read it. Never in a worker that runs a job's checks |

**The image (step 4).** Add `--claude`, and push `fleet-worker-claude` in place of `fleet-worker-go`. For the small GitLab project, leave `--modules .` out here too:

```sh
fleet/deploy/build.sh --worker-go --modules . --claude
```

```sh
for i in fleet fleet-worker-claude; do docker tag ${i}:dev REGISTRY/${i}:trial1 && docker push REGISTRY/${i}:trial1; done
```

**The token.** This makes one that is valid for a year. The installer asks for it without showing it, so you need not save it anywhere:

```sh
claude setup-token
```

**The installation (step 5).** In that command, name the other worker image and add the setting `MODEL_LOGIN`:

```
--set WORKER_IMAGE=REGISTRY/fleet-worker-claude:trial1 --set MODEL_LOGIN=subscription
```

**The limits (step 7).** Leave `max_workers` at 1.

A new token goes in with `install.sh --context CLUSTER --renew CLAUDE_CODE_OAUTH_TOKEN`. To go back to a key, run it with `--set MODEL_LOGIN=key`. After the trial, or if the
token may have been seen, remove it on claude.ai: *Settings → Account → Where you're logged in*, or *Settings → Claude Code*. Anthropic's help describes this, but
does not promise that a token from `claude setup-token` stops working at once. No run with a real subscription has been made yet.

### With a pool of Codex logins

In place of a model key, builds and reviews can run Codex, with logins that are kept in OpenBao. A login is a ChatGPT login or an API key of OpenAI, and a
pool may hold both. Each worker that writes or reviews gets one of its own and gives it back; so there are never more of them at once than logins. Jobs wait
for a free one, and the board says why under *Logins*. A job's checks need no login and get none.

**What to know first**

* A ChatGPT login is a person's. Use one only for somebody who has agreed, and as OpenAI's terms allow. The fleet uses none for a repository that others can read; there, use API keys.
* The login is in the worker, where the code that a build or a review runs can read it.
* On its way from the controller to the worker it goes through the cluster's own network without encryption, as every answer of the controller does. Where
  others can listen on that network, encrypt it in the network plugin first.
* A worker that is killed in the moment between Codex renewing its login and the fleet storing it takes the login with it. The board then says *Needs a new login*.
* Never use a login of the pool anywhere else, and never copy your own `auth.json` into it: a login that is renewed in one place is dead in the other.
* The fleet has worked with the real Codex 0.180.0 and the real OpenBao 2.5.2, mostly with a stand-in for OpenAI. With a real login only a few small jobs have run so far.

**OpenBao.** An administrator does this once. The names are examples. The store must be KV version 2, and its name may have slashes. `cas_required` is not needed, but does no harm:

```sh
bao secrets enable -path=kv/codex-logins -version=2 kv
bao write kv/codex-logins/config cas_required=true
```

```sh
bao policy write fleet-codex - <<'EOF'
path "kv/codex-logins/data/pool/*" { capabilities = ["create", "read", "update"] }
path "kv/codex-logins/metadata/pool/" { capabilities = ["list"] }
path "kv/codex-logins/metadata/pool/*" { capabilities = ["delete"] }
EOF
```

The controller logs in through OpenBao's Kubernetes auth. If `bao auth list` does not show it for this cluster, enable and configure it. When OpenBao runs in this cluster:

```sh
bao auth enable kubernetes
bao write auth/kubernetes/config kubernetes_host=https://kubernetes.default.svc
```

OpenBao then asks Kubernetes whether a token is real (TokenReview), and its own service account must be allowed to. Many installations of OpenBao have this binding already; without it every login fails with *permission denied*:

```sh
kubectl --context CLUSTER create clusterrolebinding openbao-tokenreview --clusterrole=system:auth-delegator --serviceaccount=OPENBAO-NAMESPACE:OPENBAO-SERVICE-ACCOUNT
```

An OpenBao outside of the cluster needs three things in its `config`: `kubernetes_host`, an address of the cluster's API that it can reach; `kubernetes_ca_cert`; and `token_reviewer_jwt`, a lasting token of a service account with that
role. In both cases the pods of the namespace `fleet` must be able to reach the address of OpenBao: look at the network policies on OpenBao's side and at firewalls. Then the role for the fleet:

```sh
bao write auth/kubernetes/role/fleet bound_service_account_names=fleet-controller bound_service_account_namespaces=fleet \
  audience=openbao token_policies=fleet-codex token_ttl=2m token_max_ttl=2m
```

The controller logs in with a token that Kubernetes makes for its service account and for that audience only; its ordinary token is refused there. Each login
of the pool is one secret, `pool/NAME`, with the fields `auth.json` and `reserved_by`. The fleet writes both; do not change them by hand.

**The image (step 4).** Add `--codex`, and push `fleet-worker-codex` in place of `fleet-worker-go`:

```sh
fleet/deploy/build.sh --worker-go --modules . --codex
```

```sh
for i in fleet fleet-worker-codex; do docker tag ${i}:dev REGISTRY/${i}:trial1 && docker push REGISTRY/${i}:trial1; done
```

**The installation (step 5).** Put `OPENBAO_CA_FILE=openbao-ca.pem` in front of that command, unless a public authority signed OpenBao's certificate. Name the
other worker image and add these. What you leave out it asks for:

```
--set WORKER_IMAGE=REGISTRY/fleet-worker-codex:trial1 --set MODEL_LOGIN=codex \
--set CODEX_POOL_ADDR=https://bao.example.com:8200 --set CODEX_POOL_ROLE=fleet --set CODEX_POOL_AUDIENCE=openbao \
--set CODEX_POOL_MOUNT=kv/codex-logins --set CODEX_POOL_PATH=pool --set CODEX_RUNS_PER_DAY=20
```

`CODEX_POOL_AUTH` is only needed if the Kubernetes login of your OpenBao is not mounted at `kubernetes`. Without `MODEL`, Codex chooses the model. The fleet does not know
what OpenAI's models cost, so `CODEX_RUNS_PER_DAY` limits how many builds and reviews start in a day (UTC). To limit money instead, name the model and give its price in USD per million
tokens, and leave `CODEX_RUNS_PER_DAY` out. The limit is then the daily budget of step 7, but a run that has begun may go past it:

```
--set MODEL=MODEL-NAME --set 'MODEL_PRICES={"MODEL-NAME":{"in":1,"cache_read":0.1,"out":4}}'
```

To change an installation that runs already, press *Stop everything* first, and go on once no worker is left.

**To go back to a key or a subscription**, press *Stop everything* and wait until `fleet codex list` shows no login as *in use*, *being given back* or *waiting for OpenBao*. Before that the new controller does not start, and `install.sh`
shows the reason: it could not store what a worker renews. Then name the model and the worker image again, as Codex had others. For a key, which it asks for unless the cluster has one:

```sh
fleet/deploy/install.sh --context CLUSTER --set MODEL_LOGIN=key --set MODEL=MODEL-NAME --set MODEL_PRICES= --set WORKER_IMAGE=REGISTRY/fleet-worker-go:trial1
```

For a Claude subscription, with the token from `claude setup-token`:

```sh
fleet/deploy/install.sh --context CLUSTER --set MODEL_LOGIN=subscription --set MODEL=MODEL-NAME --set MODEL_PRICES= --set WORKER_IMAGE=REGISTRY/fleet-worker-claude:trial1
```

The logins stay in OpenBao. Press *Resume* when the new controller runs.

**The logins.** On your own computer, with Codex installed, once for each. It shows an address and a code, puts the new login into the fleet and deletes it on your computer.
`NAME` stands on the board, so take no e-mail address:

```sh
fleet/deploy/codex-login.sh --context CLUSTER NAME
```

`--key` in front of `NAME` asks for an API key instead. When the board says that a login needs a new one, `--renew` in that place replaces it. Whether the fleet would take the login is asked before you sign in. If ChatGPT says that signing in with a code is not
allowed, turn it on in its security settings, or ask the administrator of your workspace. The rest is done in the controller:

```sh
kubectl --context CLUSTER -n fleet exec deploy/fleet-controller -- fleet codex list
```

A build or a review has a login for itself, so as many run at once as there are logins, however high `max_workers` is. Before you add a second one, run `deploy/test/netpol-openbao.sh` (section 6). Each login must
be a sign-in of its own: a copy of one stops working as soon as the other is renewed.

A ChatGPT login is not used for a repository that others can read, because OpenAI's guide advises against it; take an API key there. `--set CODEX_PUBLIC_REPO=on` overrides that. Then you answer for it: what
strangers write into the repository reaches a worker that holds your login. The board keeps saying that it is on.

For a first run take one login and `max_workers=1`, and give the fleet the small job in `deploy/test/first/second.json` with `fleet submit`.

`fleet codex remove NAME` deletes a login from the pool and from OpenBao; it does not end it at OpenAI, which you do there. *Reserved by somebody else* means that `reserved_by` holds
something that this fleet did not write. If you are sure that nobody uses that login any more, `fleet codex release NAME` takes it back.

**If OpenBao is gone for good**, logins stay *being given back* or *waiting for OpenBao*, and the fleet can neither start work nor change to another `MODEL_LOGIN`. Only then, press *Stop everything*, wait two minutes, and say for each of them:

```sh
kubectl --context CLUSTER -n fleet exec deploy/fleet-controller -- fleet codex release --force NAME
```

It is refused while the attempt runs or its pod is there. What the last worker renewed may be lost by it: if OpenBao comes back from a backup, that login may be dead and need a new one. While OpenBao is only
away for a time, do nothing: the logins come back by themselves. *Waiting for OpenBao* means that a controller has the only copy of a renewed login in memory and goes on storing it.
Do not restart the controllers then: one that ends waits for OpenBao for half a minute, and after that the login needs a new one.

**Without `install.sh`**, add `deploy/components/openbao` to your overlay. It gives the controller the token, at `/var/run/secrets/openbao/token`, and mounts the ConfigMap `fleet-openbao-ca`,
which you make with the CA under `ca.crt`; then set `CODEX_POOL_CA_FILE=/etc/fleet/openbao/ca.crt`. The audience there is `openbao`. For another one, add this patch:

```yaml
patches:
  - patch: |-
      apiVersion: apps/v1
      kind: Deployment
      metadata: {name: fleet-controller, namespace: fleet}
      spec: {template: {spec: {volumes: [{name: openbao-token, projected: {sources: [{serviceAccountToken: {path: token, audience: YOUR-AUDIENCE, expirationSeconds: 600}}]}}]}}}
```

## 6. Check that workers are shut in

```sh
fleet/deploy/test/netpol.sh --context CLUSTER
```

Every line must pass. If "blocked" lines fail, the cluster's network plugin does not enforce NetworkPolicy: stop here.

With a pool of Codex logins in an OpenBao of the same cluster, also run this one. It ends with `RESULT: PASS` if of the pods it tries only the controller reaches OpenBao. It makes four test pods
and a namespace `fleet-nettest-...`, deletes them, and sends OpenBao no login:

```sh
fleet/deploy/test/netpol-openbao.sh --context CLUSTER
```

## 7. Start with one job

Open the board with the first command, then `http://localhost:8080`. The second shows the token it asks for.

```sh
kubectl --context CLUSTER -n fleet port-forward service/fleet-controller 8080:8080
```

```sh
kubectl --context CLUSTER -n fleet get secret fleet-secrets -o go-template='{{.data.OPERATOR_TOKEN | base64decode}}'
```

The board asks what may merge without you, unless you answered that in `install.sh`. `merge_mode=approve` below is the answer "nothing", the
right one for a first run. You can change it at any time, on the board or with `merge_mode=auto` for low-risk jobs ([DESIGN.md](DESIGN.md) says what
those are).

One worker, 20 dollars a day, every merge waits for you:

```sh
kubectl --context CLUSTER -n fleet exec deploy/fleet-controller -- fleet set max_workers=1 daily_usd_cap=20 merge_mode=approve
```

Start with two jobs of a few lines, before any brief is taken in. The first builds nothing and uses no model: a worker starts, fetches `main` and runs one harmless
check. When the board says that it needs you, approve it. Nothing is merged.

```sh
kubectl --context CLUSTER -n fleet exec -i deploy/fleet-controller -- fleet submit /dev/stdin < fleet/deploy/test/first/check.json
```

The second writes two small Python files, `duration.py` and its test, in the top folder. It uses the model, opens a pull request, is reviewed, and waits for your approval:

```sh
kubectl --context CLUSTER -n fleet exec -i deploy/fleet-controller -- fleet submit /dev/stdin < fleet/deploy/test/first/build.json
```

Then let it take the briefs from `main`. In a copy of a large repository that is a lot: for work that is on `main` already it runs the checks, one job after another. To begin
with a few, submit them by hand (see [README.md](README.md)).

```sh
kubectl --context CLUSTER -n fleet exec deploy/fleet-controller -- fleet set intake=on
```

Work on `main` whose checks fail in your cluster is held for you: often the worker image lacks something, and the work is fine. *Let it go on* runs the checks again. Only after
`fleet set repairs=on` does the fleet have such work repaired, which uses the model. Repairs that still wait when you set it to `off` are held too.

The fleet now takes the briefs that can start. When a job shows up under *Needs you* on the board, read its pull request and approve it there.
**Approve on the board, not with the merge button of GitHub or GitLab**: the fleet lands the exact commit it checked.

In a copy of a repository that wants every program file registered, as `assay` does, delete what the small jobs wrote before the first real one: `duration.py`, `test_duration.py`
and, if you gave the second small job too, `size.py` and `test_size.py`. Otherwise checks fail that have nothing to do with the work.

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
