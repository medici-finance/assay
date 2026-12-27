---
brief: assay:assay:desk-containers:44
title: 'Verify Jobs from inside the cell: a public cluster launcher for the witness Job'
why: >-
  The verify-runner image already ships the three fixed entrypoints a cluster verify run needs,
  but nothing public starts them: there is no launcher that opens the bracket, creates the stage
  and witness Jobs, waits, and closes the bracket. Without one, a cell container on Kubernetes
  can grant itself the right to start Jobs (brief 43) and still has nothing to start.
wave: 6
depends: ["desk-containers/43"]
unblocks: []
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  The stage Job fetches the commit under test with a source credential. This brief decides how
  that credential is minted, where it is held while the Job runs, and which identity can read
  it; a wrong answer hands a repository credential to a Job or a namespace that should not have
  it. See Human decision.
decision-trigger: creation
issues: []
schema: brief-v2
version: 1
outcome: none
authored: 2026-12-05 by statusgen newbrief
sources:
  - 'desk-containers: Verify Jobs from inside the cell: a public cluster launcher for the witness Job'
  - freshness-checked 2026-12-05 @ acf60c2b82 (origin/main)
  - 'driver request 2026-12-05: the cell container must start verification Jobs as the desks do today'
exec-tier: strong
exec-tier-why: >-
  Yes to (a) the launcher sits on the verification bracket, where a Job that ran something other
  than the admitted entrypoints, or a witness read from the wrong pod, still prints a passing
  log, and (b) the source credential's lifetime and scope are invisible to a functional test.
consumers:
  - "images/verify-runner/: follow-up desk-containers/44 (the launcher starts the image's fixed entrypoints and adds no new one)"
  - "containers/k8s/: follow-up desk-containers/44 (Job templates and an admission policy component)"
  - "docs/release-images.md: follow-up desk-containers/44 (its Cluster entrypoint inputs section names the env allowlist and admission policy as not part of this repository; this brief adds them)"
design-fit:
  owner: containers/ (the cell container and its manifests); statusgen keeps the bracket (open, admit, close) and is not changed
  contract: the witness Job's argument shape in images/verify-runner/witness.sh, and the bracket receipt files under /run/verify-admission; both unchanged
  retires: []
  weight: images +0, components +1 (verify-admission), verbs +0, scripts +1 (the launcher), config keys +1 (the verify namespace), runtime credentials +0 (the one-run source credential is minted per run, never stored)
  why-add: The image's entrypoints exist and the bracket exists, but no public code joins them on a cluster (Context), so the cell's verify-desk cannot run a container bracket from inside Kubernetes.
files:
    - containers/cell/verify-job.sh
    - containers/cell/verify-job.test.sh
    - containers/cell/verify-job.mutate.sh
    - containers/k8s/components/verify-jobs/kustomization.yaml
    - containers/k8s/components/verify-jobs/stage-job.yaml
    - containers/k8s/components/verify-jobs/witness-job.yaml
    - containers/k8s/components/verify-admission/kustomization.yaml
    - containers/k8s/components/verify-admission/policy.yaml
    - containers/k8s/components/verify-admission/check.sh
    - containers/k8s/components/verify-admission/check.mutate.sh
    - containers/k8s/components/verify-admission/check.fixtures.sh
    - containers/k8s/components/verify-admission/testdata/stage-job-env.yaml
    - containers/k8s/components/verify-admission/testdata/witness-job-env.yaml
    - containers/k8s/components/verify-jobs/serviceaccount.yaml
    - containers/k8s/components/verify-jobs/rbac.yaml
    - containers/k8s/components/verify-jobs/check.sh
    - containers/k8s/components/verify-jobs/check.mutate.sh
    - containers/cell/entrypoint.sh
    - docs/release-images.md
    - containers/README.md
checks:
  - id: "1"
    class: host
    tags: [flow]
    env: tree
    run: sh containers/cell/verify-job.test.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: covers each case in Task 5.
  - id: "2"
    class: host
    env: tree
    run: sh containers/cell/verify-job.mutate.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: each mutation in Task 5 makes the test fail, one line per mutation.
  - id: "3"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the Job templates pass the policy, and a template with another command, an `envFrom`, or a Secret mount outside the `source` container is refused.
  - id: "4"
    class: host
    tags: [dereference]
    env: tree
    run: awk '/^## /{s=($0=="## Cluster entrypoint inputs")} s{print FNR":"$0}' docs/release-images.md | grep -e 'verify-admission'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^[0-9]+:.*verify-admission'}
    text: at least one line, in §"Cluster entrypoint inputs".
  - id: "5"
    class: host
    env: tree
    run: 'test -f containers/k8s/components/verify-jobs/check.sh && test -f containers/k8s/components/verify-jobs/check.mutate.sh && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { sh containers/k8s/components/verify-jobs/check.sh > "$o" 2>&1; c=$?; cat "$o"; test "$c" = 0; } && echo "secrets verb sets: $(sed -n ''s/^secrets: namespace=[^ ]* verbs=//p'' "$o" | sort -u | paste -s -d " " -)" && echo "create,delete rules: $(grep -c ''^secrets: .* verbs=create,delete$'' "$o")" && sh containers/k8s/components/verify-jobs/check.mutate.sh'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'secrets verb sets: create,delete get'}
      - {kind: lines, op: contains, value: 'create,delete rules: 1'}
      - {kind: stdout, op: regex, value: '(?m)^killed: verify-get mutant fails\b'}
      - {kind: stdout, op: regex, value: '(?m)^killed: verify-list mutant fails\b'}
      - {kind: stdout, op: regex, value: '(?m)^killed: verify-watch mutant fails\b'}
      - {kind: stdout, op: regex, value: '(?m)^killed: other-namespace mutant fails\b'}
      - {kind: stdout, op: regex, value: '(?m)^killed: other-verb mutant fails\b'}
      - {kind: stdout, op: regex, value: '(?m)^killed: cluster-role mutant fails\b'}
      - {kind: stdout, op: regex, value: '(?m)^killed: cluster-role-binding mutant fails\b'}
    text: both exit 0. The listed `secrets` rules are exactly `create` and `delete` in the verify namespace (this brief) and `get` in each declared namespace (brief 43), with no `list` or `watch` anywhere; every mutation in Task 6 makes `check.sh` fail.
    unmatched:
      - 'The implementer makes check.sh print one line `secrets: namespace=<name> verbs=<verbs, sorted, with commas>` for each `secrets` rule of the two components together, and makes check.mutate.sh print `killed: <name> mutant fails: <reason>` for: verify-get, verify-list, verify-watch, other-namespace, other-verb, cluster-role, cluster-role-binding.'
      - 'That the rule with create and delete is the one in the verify namespace, and that every declared namespace has its get rule: the reviewer reads the printed lines.'
  - id: "6"
    class: human
    env: host
    target: Driver runs one brief's Verify table through the launcher from a cell container on a scratch cluster
    text: |-
      What to look at: Run one brief's Verify table through the launcher from a cell container on a scratch cluster. Pass, all of it: the bracket closes with a passing witness; no Job, pod or Secret of the run is left; the source credential is in no log.
      The bracket closes with a passing witness; no Job, pod or Secret from the run remains; the source credential never appears in any log.
  - id: "7"
    class: host
    env: tree
    run: test -f containers/cell/verify-job.sh && statusgen --root . --consumers --brief desk-containers/44 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: 'Pre-merge, on the implementation branch: exit 0.'
    unmatched:
      - The entries that the report leaves unchecked stay with the reviewer; the report proves only that the delivery touches the named paths.
  - id: "8"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh image
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template whose image is not the pinned verify-runner digest is refused.
  - id: "9"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh service-account-name
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template naming any ServiceAccount other than the verify Job ServiceAccount is refused.
  - id: "10"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh automount-token
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template that leaves `automountServiceAccountToken` unset or true is refused.
  - id: "11"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh init-container
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template with an init container whose image or command is outside the policy is refused, as is one where an init container other than the stage Job's `source` mounts a Secret. The stage Job's `source` init container mounting the run's source Secret is still admitted.
  - id: "12"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh secret-env
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template with a `valueFrom.secretKeyRef` env entry in any container is refused.
  - id: "13"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh projected-volume
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template with a `projected` volume is refused.
  - id: "14"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh csi-volume
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template with a `csi` volume is refused.
  - id: "15"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh service-account-token-secret
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Secret of type `kubernetes.io/service-account-token`, or one carrying the `kubernetes.io/service-account.name` annotation, is refused in the verify namespace.
  - id: "16"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh env-name
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'a Job template with an `env` name outside Task 2''s pinned list for its container is refused, for each container and init container, with `PATH`, `LD_PRELOAD`, a `VR_*` name, and the names that change git or go behaviour `GIT_CONFIG_PARAMETERS`, `GIT_CONFIG_GLOBAL`, `GIT_DIR` and `GOFLAGS` among the names tried; any `env` entry on the `source` or `seed` init container is refused; any `GIT_CONFIG_*` name on any container or init container is refused, with each of these four added to the `witness` container among the cases tried: `GIT_CONFIG_COUNT` alone, a `GIT_CONFIG_KEY_0`/`GIT_CONFIG_VALUE_0` pair with `GIT_CONFIG_COUNT`, the same pair without it, and a pair whose key is `core.sshCommand` (the other containers are covered by the name-outside-list cases above, tried on each container); a container or init container whose name and entrypoint do not pair as Task 2 binds them is refused, with a `cache` container running `witness.sh` among the cases tried.'
  - id: "17"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh env-value
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template where a pinned name carries another value is refused, for each pinned name, with `GOPRIVATE` set to a non-empty value and a `GOPROXY` other than the pinned one among the cases tried; a name pinned to a non-empty value that arrives with no `value` field is refused, with `GOTOOLCHAIN` and `GOPROXY` on each of the `cache` and `witness` containers and `GOVCS` on the `cache` container among the cases tried.
  - id: "20"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh env-source
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template with `envFrom`, or with an env value taken through `valueFrom` of any kind (`configMapKeyRef`, `fieldRef`, `resourceFieldRef`), on any container or init container, is refused.
  - id: "21"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.fixtures.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the policy admits both env fixtures unchanged, with the `cache` container's `GOPRIVATE`, `GONOPROXY` and `GONOSUMDB` given as a name with no `value` field, as the API server stores an empty value; each container's env in the Task 1 templates equals its fixture's; neither fixture nor template carries a `GIT_CONFIG_*` name.
  - id: "22"
    class: host
    env: tree
    run: sh containers/k8s/components/verify-admission/check.mutate.sh env-missing
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Job template where the `cache` or `witness` container leaves out one pinned entry is refused by the policy's check that every pinned entry is present, for each pinned entry of each of the two containers in turn, with each of the `witness` container's four entries and each of the `cache` container's nine entries among the cases tried; each refusal carries the presence check's own message, which the script matches.
---

# Brief 44 — Verify Jobs from inside the cell: a public cluster launcher for the witness Job

## Context
files: containers/cell/verify-job.sh (new), containers/cell/verify-job.test.sh (new), containers/cell/verify-job.mutate.sh (new), containers/k8s/components/verify-jobs/kustomization.yaml (new), containers/k8s/components/verify-jobs/stage-job.yaml (new), containers/k8s/components/verify-jobs/witness-job.yaml (new), containers/k8s/components/verify-admission/kustomization.yaml (new), containers/k8s/components/verify-admission/policy.yaml (new), containers/k8s/components/verify-admission/check.sh (new), containers/k8s/components/verify-admission/check.mutate.sh (new), containers/k8s/components/verify-admission/check.fixtures.sh (new), containers/k8s/components/verify-admission/testdata/stage-job-env.yaml (new), containers/k8s/components/verify-admission/testdata/witness-job-env.yaml (new), containers/k8s/components/verify-jobs/serviceaccount.yaml (new), containers/k8s/components/verify-jobs/rbac.yaml (new), containers/k8s/components/verify-jobs/check.sh (new), containers/k8s/components/verify-jobs/check.mutate.sh (new), containers/cell/entrypoint.sh, docs/release-images.md, containers/README.md
facts:
- The verify-runner image ships three fixed entrypoints in a `root:root` `/usr/local/bin`:
  `stage-source.sh` (the stage Job's init container, the only container that mounts the source
  credential; it fetches one commit of one repository over HTTPS into `/cache/clone`),
  `stage-cache.sh`, and `witness.sh` (the witness Job's `seed` init container and `witness`
  container; neither sets a command). Each prints usage and exits 2 on any argument list it does
  not accept (`images/verify-runner/*.sh` headers; `docs/release-images.md` release probe).
- The witness run is the container half of statusgen's verification bracket. The host opens it
  (`statusgen verifyrun --open-bracket`) and hands the receipt and the image digest in as two
  read-only files under `/run/verify-admission`; the witness prints its result on the last log
  line after `vr-witness `, base64, for the host's `--close-bracket` check, which is what binds
  it (`images/verify-runner/witness.sh` header).
- `docs/release-images.md` §"Cluster entrypoint inputs" states that the Job's env allowlist and
  admission policy are not part of this repository. No Job template or admission policy for these
  entrypoints exists under `containers/k8s/`.
- Brief 43 gives the cell pod a Role in one verify namespace over `jobs`, `pods` and
  `pods/log`, with no verb on `secrets` there; `get` on `secrets` exists only in the declared
  tenant namespaces, and the cell holds nothing in its own home namespace (brief 43's ruling).
- The cell's verify-desk runs under the cell's own verify App (brief 42), which can mint a
  token scoped to one repository with read access to contents.

## Human decision

**What is decided:** how the stage Job gets the credential that fetches the commit under test.

- **A — one-run Secret, minted per run, write-only for the cell (recommended).** The launcher
  mints a token from the cell's verify App scoped to the one repository, contents read, and
  writes it as a Secret named for the run in the verify namespace. Brief 43's verify Role gains
  `create` and `delete` on `secrets` there, never `get`, `list` or `watch`. Only the stage Job's
  `source` init container mounts it. The launcher deletes it when the stage Job ends, and the
  token expires within the hour either way. Consequence: private repositories verify from the
  cell; the cell can write a Secret it cannot read back.
- **B — public repositories only, no credential.** `stage-source.sh` fetches anonymously, and
  the launcher refuses a private repository. Consequence: no Secret verb at all, but the cell
  cannot verify a private product repository on the cluster.
- **C — the cell stages the clone itself and mounts it.** Consequence: no credential in the
  cluster, but the stage Job no longer proves which commit it fetched, so the bracket's source
  binding is weaker than today's.

Recommendation: **A**. It keeps the stage Job's credential boundary exactly as the image was
built for, and the added grant is create-only.

**Ruling (2026-12-05): A.** Given by the driver on https://github.com/medici-finance/assay/pull/8551#issuecomment-7445952259
The `create` and `delete` on `secrets` are granted by a Role in this brief's own `verify-jobs`
component, bound to the cell's ServiceAccount in the verify namespace, rather than by editing
brief 43's verify Role. Brief 43's component, checker and Verify rows are unchanged; this brief's
own checker covers the new Role (Task 6).

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- No cluster is touched while implementing. Tests stub kubectl and statusgen.

## Task
1. **Job templates.** Add `containers/k8s/components/verify-jobs/` with the stage Job and the
   witness Job. Each container's command or args are only the fixed entrypoint path and the
   argument shape its header documents. Env is an explicit allowlist; no `envFrom`. The witness
   Job mounts the receipt and image digest read-only at `/run/verify-admission`, has no network
   egress, and runs with a read-only root, no privilege escalation, all capabilities dropped and
   the runtime default seccomp profile.
2. **Admission policy.** Add `containers/k8s/components/verify-admission/`: a
   ValidatingAdmissionPolicy and binding, scoped to the verify namespace, that admits a Job only
   when its image is the pinned verify-runner digest, each container's command is one of the
   three entrypoints, it sets no `envFrom`, and only the stage Job's `source` container mounts a
   Secret. It is cluster-scoped and applied by the cluster operator, never by the cell.
   `check.sh` renders it and the Job templates, and fails when a template would be refused.

   **Narrowing (ruling 2026-12-20: A, on the project's private tracker, alongside brief 43's
   narrowing to Decision 1).** The policy also admits a Job only when:
   - its pod template's `serviceAccountName` is the verify Job ServiceAccount, which
     `containers/k8s/components/verify-jobs/` creates in the verify namespace with no Role or
     RoleBinding, and the pod sets `automountServiceAccountToken: false`;
   - the image, command and Secret-mount checks above hold for every entry in `initContainers`
     as well as in `containers`;
   - no container takes an env value from a Secret (`valueFrom.secretKeyRef`);
   - each container's `env` is pinned per container, values as well as names. The policy
     admits exactly these entries and nothing else:
     - the stage Job's `cache` container: `GOVCS=*:off`, `GOPROXY=https://proxy.golang.org`,
       `GOSUMDB=sum.golang.org`, `GOTOOLCHAIN=local`, `GOCACHE=/tmp/go-build`,
       `GOMODCACHE=/cache/mod`, and `GOPRIVATE`, `GONOPROXY` and `GONOSUMDB`, each present and
       set to the empty string;
     - the witness Job's `witness` container: `GOPROXY=off`, `GOTOOLCHAIN=local`,
       `GOCACHE=/tmp/go-build` and `GOMODCACHE=/cache/mod`. The list carries no `GIT_CONFIG_*`
       entry, because nothing in the witness would read one. `witness.sh` runs no git itself,
       and before it starts any process it un-exports every name outside `CHILD_ENV_NAMES`,
       which holds no `GIT_*` name. Git does run on the witness path, but no `GIT_*` name from
       the container's env reaches it. `statusgen verifyrun` runs git of its own, and
       `witness.sh` starts it through `env -i` with only the `CHILD_ENV_NAMES` names kept. The
       source-proof step, `source_proof.py --check-clone`, runs its git calls under its own fixed
       `git_env()`;
     - the stage Job's `source` init container, the witness Job's `seed` init container, and any
       other container or init container: no `env` at all.

     The policy keys each list by container name, and binds each name to its entrypoint: a
     container named `cache` is admitted only with `stage-cache.sh` as its command, an init
     container named `source` only with `stage-source.sh`, an init container named `seed` only
     with `witness.sh` and the mode word `seed` or `seed-probe` as its args, and a container
     named `witness` only with `witness.sh` and any other mode word the entrypoint accepts. A
     container or init container whose name and entrypoint do not pair this way is refused, so
     no container can run under another container's list. `seed` and `witness` set no
     `command`: `witness.sh` is the first of their args, as the entrypoint's header and the
     image's Dockerfile ("or the absence of one") state.

     Each container's `env` must equal its list. A name outside the list is refused, `PATH`,
     the dynamic loader's variables (`LD_*`), the `VR_*` test hooks, and other names that change
     git or go behaviour, such as `GIT_CONFIG_PARAMETERS` and `GOFLAGS`, among them. A listed
     name with any other value is refused. A container whose `env` leaves out any entry on its
     list is refused too: the policy requires every pinned entry to be present. That presence
     check is its own validation with its own message, distinct from the refusal of an extra
     name or a changed value, so a refusal for a missing entry is attributable to it and
     `check.mutate.sh env-missing` matches that message.
     The API server drops an empty env `value`, so an entry pinned to the empty string reaches
     the policy as a name with no `value` field. The policy reads `value` only through `has()`
     and treats an absent `value` as the empty string, so it never refuses the real template
     on an evaluation error. A name pinned to a non-empty value is therefore refused when it
     arrives with no `value` field.
     Git configuration must not be injectable through env: no list carries a `GIT_CONFIG_*`
     name, so any `GIT_CONFIG_*` name (`GIT_CONFIG_COUNT`, a `GIT_CONFIG_KEY_n` or
     `GIT_CONFIG_VALUE_n` pair, `GIT_CONFIG_PARAMETERS`, `GIT_CONFIG_GLOBAL`) on any container or
     init container is refused. No container
     or init container sets `envFrom` or takes any env value through `valueFrom`;
   - every volume is of a type on the policy's own allowlist. The allowlist names no `projected`
     and no `csi` volume, and the only `secret` volume it admits is the run's source Secret, in
     the stage Job only.

   The component adds a second policy, on Secrets created in the verify namespace. It admits one
   only when its type is `Opaque`, its name carries the run prefix the launcher uses, and it
   carries no `kubernetes.io/service-account.name` annotation, so the cell cannot create a
   ServiceAccount-token Secret. The Job templates in Task 1 name the verify Job ServiceAccount
   and set `automountServiceAccountToken: false`, and each container in them sets exactly the
   env pinned above for it.
   `containers/k8s/components/verify-admission/check.mutate.sh` (planned) takes one shape name
   and mutates a Job template, or a Secret, that way. It exits 0
   only when the policy refuses the result.
   `containers/k8s/components/verify-admission/testdata/stage-job-env.yaml` (planned) and
   `containers/k8s/components/verify-admission/testdata/witness-job-env.yaml` (planned) are
   Job-template fixtures carrying exactly the pinned env of each Job.
   `containers/k8s/components/verify-admission/check.fixtures.sh` (planned) exits 0 only when
   the policy admits both fixtures unchanged and each container's env in the Task 1 templates
   equals its fixture's.
3. **The launcher.** `containers/cell/verify-job.sh <stream>/<NN> --repo <owner/repo> --sha
   <40hex>`: refuses unless the verify namespace is set and `ASSAY_ALLOW_CLUSTER=mutate`; opens
   the bracket; creates the source credential per the Human decision; creates the stage Job,
   waits for it, deletes the credential; creates the witness Job with the receipt; waits; reads
   the `vr-witness` line from that Job's own pod log only; closes the bracket; and deletes both
   Jobs. Any step that fails deletes what the run created and exits non-zero. It never prints
   the token or the Secret's contents.
4. **Wiring.** The cell entrypoint sets the verify namespace for the verify-desk window from
   one variable, and that window's container-bracket backend is this launcher.
   `docs/release-images.md` §"Cluster entrypoint inputs" points at the new components.
5. **Tests.** `verify-job.test.sh` stubs kubectl and statusgen and records every call: the
   happy path in order; cleanup on a failure at each step; a refusal with no opt-in or no
   namespace; the witness read from the right pod only. `verify-job.mutate.sh` removes the
   cleanup, widens the log read to any pod, and drops the opt-in check, and proves the test
   fails on each.
6. **The source-Secret Role.** `containers/k8s/components/verify-jobs/rbac.yaml` (planned) adds a Role in
   the verify namespace with `create` and `delete` on `secrets` and nothing else, bound to the
   cell's ServiceAccount from brief 43. `containers/k8s/components/verify-jobs/check.sh` (planned) renders brief 43's example overlay
   together with this component and fails on: any `get`, `list` or `watch` on `secrets` in the
   verify namespace; a `secrets` rule in any other namespace beyond brief 43's `get` in declared
   namespaces; any other verb in this Role; a ClusterRole or ClusterRoleBinding. Its output lists
   every `secrets` rule the two components grant together, per namespace.
   `containers/k8s/components/verify-jobs/check.mutate.sh` (planned) adds each forbidden shape in turn and proves `check.sh` fails.

## Verify (executable — no prose-only DoD items)

All tests below are implementation deliverables (planned). The brief declares
`sensitive-data: yes`; rows 1 to 3 must fail on the implementation's base.

**Amendment, awaiting the driver's acceptance:** rows 8 to 22 implement the narrowing in Task 2.
The narrowing is ruled; the rows themselves are not yet accepted. Each must also fail on the implementation's base.

**Amendment (2026-12-20), under the note above:** the witness container's pinned
list in Task 2 no longer carries `GIT_CONFIG_COUNT` or the three `GIT_CONFIG_KEY_n` /
`GIT_CONFIG_VALUE_n` pairs, since nothing in the witness reads them. Row 16 now refuses any
`GIT_CONFIG_*` name on any container or init container; former rows 18 and 19 are folded into
it and removed, and the remaining rows keep their numbers. Rows 17, 21 and 22 are adjusted to
the shorter list, to the empty-`value` shape and to the presence check's own message.


### Pre-mortem map

| If this goes wrong | Row that catches it |
|---|---|
| A Job runs something other than an entrypoint | row 3 |
| The witness is read from the wrong pod | rows 1, 2 |
| The source credential outlives the run or leaks | rows 1, 2, 6 |
| The cell gains a Secret read in the verify namespace, or one wider than brief 43's `get` in declared namespaces | row 5 |
| A Job runs under another ServiceAccount or with a token mounted, reaches a Secret through env, a volume or an init container, or the cell creates a ServiceAccount-token Secret | rows 8 to 15 |
| A container gets an env name outside its pinned list, such as a loader variable, a test hook or a name that changes git or go behaviour, or a pinned name with another value, or runs under another container's name | rows 16, 17 |
| A container leaves out a pinned entry | row 22 |
| A Job injects git configuration through `GIT_CONFIG_*` env | row 16 |
| A container takes env through `envFrom` or `valueFrom` | rows 12, 20 |
| The pin refuses the Job templates the launcher uses, an empty value arriving with no `value` field among the causes | row 21 |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter — a risk answer is yes). Human gate is MANDATORY. Reviewer records verdict + date in the stream README table.
