---
brief: assay:assay:desk-containers:43
title: 'Cluster access for the cell container: kubectl behind clusterguard, a namespaced RBAC component, and declared tenant namespaces'
why: >-
  A cell that runs on Kubernetes has to do what the desks do today on the operator's machine:
  start verify Jobs and reach the services in the tenant namespaces it works on, such as the
  cell's PostgreSQL database. Today no desk image carries a cluster CLI and no desk pod has a
  Kubernetes identity (the only Roles in the manifests are for human custodians), so the cell
  container from brief 42 could run the desks but could not verify anything that needs the cluster.
wave: 5
depends: ["desk-containers/42", "desk-containers/27"]
unblocks: ["desk-containers/44"]
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  This brief grants a pod a Kubernetes identity for the first time in these manifests, and
  binds it into namespaces that hold tenant data and credentials. Which verbs it gets, in which
  namespaces, and whether it can read Secrets there is an authorization decision the human
  makes; see Human decision.
decision-trigger: creation
issues: []
schema: brief-v2
version: 1
outcome: none
authored: 2026-12-05 by statusgen newbrief
sources:
  - 'desk-containers: Cluster access for the cell container: kubectl behind clusterguard, a namespaced RBAC component, and declared tenant namespaces'
  - freshness-checked 2026-12-05 @ acf60c2b82 (origin/main)
  - 'driver request 2026-12-05: the cell container must start verification Jobs as the desks do today and reach PostgreSQL and other services in the tenant namespace, with the RBAC and commands for it in the base container'
exec-tier: strong
exec-tier-why: >-
  Yes to (a) the permission is granted in manifests and enforced by the API server while the
  client-side guard only records and refuses, so a gap between them reads as success, and
  (b) a grant that is too wide is invisible to every functional test.
consumers:
  - "containers/base/Dockerfile: follow-up desk-containers/43 (a pinned kubectl and the clusterguard shim directory first on PATH)"
  - "containers/k8s/: follow-up desk-containers/43 (a new component for the cell's ServiceAccount, Roles, RoleBindings and egress policy)"
  - "containers/secrets.md: follow-up desk-containers/43 (the projected ServiceAccount credential as a runtime credential)"
  - "tools/desk/cmd/clusterguard/main.go: follow-up desk-containers/43 (the contract comment names the cell-container exception, Decision 2)"
  - "tools/desk/internal/deskkit/rosterconfig.go: follow-up desk-containers/43 (the EnvAllowCluster note names the same exception)"
design-fit:
  owner: containers/ (it owns the desk images and the Kubernetes manifests); clusterguard (it owns the exec-boundary refusal for cluster CLIs)
  contract: containers/secrets.md (adds the projected ServiceAccount credential); clusterguard's never-export contract (amended for the cell container only, Decision 2); the Kustomize base is unchanged
  retires: []
  weight: images +0, components +1, verbs +0, flags +0, config keys +2 (the declared namespace list, CELL_CLUSTER_ACCESS, a client-side opt-in switch only), runtime credentials +1 (a projected ServiceAccount credential)
  why-add: No desk pod holds a Kubernetes identity today (the compatibility component's Roles bind human custodian groups only) and no desk image carries a cluster CLI (Context), so the cell container has no way to start a Job or read a tenant namespace.
files:
    - containers/base/Dockerfile
    - containers/base/check.sh
    - containers/k8s/components/cell-cluster-access/kustomization.yaml
    - containers/k8s/components/cell-cluster-access/rbac.yaml
    - containers/k8s/components/cell-cluster-access/network.yaml
    - containers/k8s/components/cell-cluster-access/check.sh
    - containers/k8s/components/cell-cluster-access/check.mutate.sh
    - containers/k8s/components/cell-cluster-access/admission.yaml
    - containers/k8s/components/cell-cluster-access/admission.check.sh
    - containers/k8s/components/cell-cluster-access/testdata/job-pinned.yaml
    - containers/k8s/components/cell-cluster-access/testdata/job-other-sa.yaml
    - containers/k8s/components/cell-cluster-access/testdata/job-automount.yaml
    - containers/k8s/components/cell-cluster-access/README.md
    - containers/cell/entrypoint.sh
    - containers/secrets.md
    - containers/README.md
    - tools/desk/cmd/clusterguard/main.go
    - tools/desk/internal/deskkit/rosterconfig.go
checks:
  - id: "1"
    class: host
    env: tree
    run: |-
      d=containers/k8s/components/cell-cluster-access
      T=$(mktemp -d) || exit 3
      trap 'rm -rf "$T"' 0
      sh "$d/check.sh" > "$T/out"; rc=$?
      cat "$T/out"
      test "$rc" -eq 0 || exit 1
      kustomize build "$d/example" > "$T/r.yaml" || exit 1
      awk 'function rule() { if (k == "Role" && v != "") print ns, n, r v; r = v = "" }
      function role() { rule(); k = n = ns = in_ = "" }
      /^---/ { role(); next } /^kind: / { k = $2 } /^[^ -]/ { rule(); in_ = $1; next }
      in_ == "metadata:" && /^  name: / { n = $2 } in_ == "metadata:" && /^  namespace: / { ns = $2 }
      in_ == "rules:" { if (/^- /) rule(); if (/:$/) { key = $NF; next } gsub(/"/, ""); if (key == "resources:") r = r $NF " "; if (key == "verbs:") v = v $NF " " }
      END { role() }' "$T/r.yaml" > "$T/rules"
      test -s "$T/rules" || { echo 'the rendered example has no Role with a rule'; exit 1; }
      while read -r ns n want; do
        awk -v me="$ns $n" -v want="$want" 'NR == FNR { role[$1 " " $2] = 1; next }
        { split("", w); l = $0; gsub(/[^A-Za-z0-9_.\/-]+/, " ", l); c = split(l, p, " "); for (i = 1; i <= c; i++) w[p[i]] = 1
          for (x in role) { split(x, q, " "); if ((q[1] in w) && (q[2] in w)) at = x }
          if (at != me) next
          ok = 1; c = split(want, p, " "); for (i = 1; i <= c; i++) { if (!(p[i] in w)) ok = 0; delete w[p[i]] }
          c = split("get list watch create update patch delete deletecollection", p, " "); for (i = 1; i <= c; i++) if (p[i] in w) ok = 0
          if (ok) found = 1 }
        END { exit !found }' "$T/rules" "$T/out" || { echo "not listed: $want of Role $n in $ns"; exit 1; }
      done < "$T/rules"
      grep -i -w secrets "$T/out" > "$T/secrets" || { echo 'no line about secrets'; exit 1; }
      if grep -v -w get "$T/secrets" || grep -i -w -E 'list|watch|create|update|patch|delete|deletecollection' "$T/secrets"; then echo 'secrets with another right than get'; exit 1; fi
      echo 'every rule of every Role is listed, and secrets only with get'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'every rule of every Role is listed, and secrets only with get'}
      - {kind: stdout, op: excludes, value: pods/exec}
      - {kind: stdout, op: excludes, value: '*'}
    text: on the rendered component; its output lists each Role's rules per namespace, names `secrets` only as `get` in declared namespaces, and names no `pods/exec` or wildcard.
    unmatched:
      - 'That the namespaces with a rule on secrets are the declared ones: check.sh itself has to refuse any other, and check 2 plants that.'
  - id: "2"
    class: host
    env: tree
    run: sh containers/k8s/components/cell-cluster-access/check.mutate.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every forbidden shape from Task 4 makes `check.sh` fail, one line per mutation.
  - id: "3"
    class: host
    tags: [dereference]
    env: tree
    run: 'test "$(kustomize build containers/k8s/components/cell-cluster-access/example | grep -c -E ''^kind: Cluster(Role|RoleBinding)$'')" = 0'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the rendered example holds no cluster-wide grant.
  - id: "4"
    class: host
    env: tree
    run: sh containers/cell/entrypoint.test.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: including the cases where a declared namespace the bindings do not cover refuses, where each window gets the opt-in level from Task 3, and where no window gets an opt-in without `CELL_CLUSTER_ACCESS=on`.
  - id: "5"
    class: host
    tags: [flow]
    env: host
    run: docker build -f containers/base/Dockerfile -t desk-base:verify . && ! docker run --rm --entrypoint kubectl desk-base:verify version --client
    expect:
      - {kind: exit, op: ==, value: "0"}
    needs: [containers]
    text: with no opt-in the shim refuses and kubectl exits non-zero.
  - id: "6"
    class: host
    tags: [flow]
    env: host
    run: |-
      want=$(sed -n 's/^ARG KUBECTL_VERSION=v\{0,1\}//p' containers/base/Dockerfile | head -n 1)
      test -n "$want" || { echo 'containers/base/Dockerfile pins no KUBECTL_VERSION'; exit 1; }
      docker build -f containers/base/Dockerfile -t desk-base:verify . || exit 1
      out=$(docker run --rm -e ASSAY_ALLOW_CLUSTER=1 --entrypoint kubectl desk-base:verify version --client) || exit 1
      printf '%s\n' "$out"
      got=$(printf '%s\n' "$out" | sed -n 's/^Client Version: v\{0,1\}//p')
      test "$got" = "$want" && echo 'kubectl is the pinned version'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: kubectl is the pinned version}
    needs: [containers]
    text: prints the pinned client version.
  - id: "7"
    class: human
    env: host
    target: Driver applies the example overlay to a scratch cluster and lists the cell ServiceAccount's permissions in its home namespace, the verify namespace and one declared namespace
    text: |-
      What to look at: Apply the example overlay to a scratch cluster and list the permissions of the cell's ServiceAccount in its home namespace, in the verify namespace and in one declared namespace. Pass, all of it: nothing in the home namespace; no `secrets` in the verify namespace; `secrets` only as `get` in the declared one.
      The lists match the ruling under Human decision: nothing in the home namespace; no `secrets` in the verify namespace; `secrets` only as `get` in the declared one.
  - id: "8"
    class: host
    env: tree
    run: test -f containers/k8s/components/cell-cluster-access/check.sh && statusgen --root . --consumers --brief desk-containers/43 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: 'Pre-merge, on the implementation branch: exit 0.'
    unmatched:
      - The entries that the report leaves unchecked stay with the reviewer; the report proves only that the delivery touches the named paths.
  - id: "9"
    class: host
    env: tree
    run: sh containers/k8s/components/cell-cluster-access/admission.check.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'In a declared namespace, a Job from the cell that names its Job ServiceAccount with `automountServiceAccountToken: false` is admitted. One that names any other ServiceAccount, or leaves the token automounted, is refused. The three cases are the fixtures `job-pinned.yaml`, `job-other-sa.yaml` and `job-automount.yaml` from Task 4.'
  - id: "10"
    class: host
    env: tree
    run: 'kustomize build containers/k8s/components/cell-cluster-access/example > "${TMPDIR:-/tmp}/cca-example.yaml" && ! grep -q -x ''kind: Secret'' "${TMPDIR:-/tmp}/cca-example.yaml"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the example overlay renders and places no Secret, in the verify namespace or elsewhere.
---

# Brief 43 — Cluster access for the cell container: kubectl behind clusterguard, a namespaced RBAC component, and declared tenant namespaces

## Context
files: containers/base/Dockerfile, containers/base/check.sh (new), containers/k8s/components/cell-cluster-access/kustomization.yaml (new), containers/k8s/components/cell-cluster-access/rbac.yaml (new), containers/k8s/components/cell-cluster-access/network.yaml (new), containers/k8s/components/cell-cluster-access/check.sh (new), containers/k8s/components/cell-cluster-access/check.mutate.sh (new), containers/k8s/components/cell-cluster-access/admission.yaml (new), containers/k8s/components/cell-cluster-access/admission.check.sh (new), containers/k8s/components/cell-cluster-access/testdata/job-pinned.yaml (new), containers/k8s/components/cell-cluster-access/testdata/job-other-sa.yaml (new), containers/k8s/components/cell-cluster-access/testdata/job-automount.yaml (new), containers/k8s/components/cell-cluster-access/README.md (new), containers/cell/entrypoint.sh, containers/secrets.md, containers/README.md, tools/desk/cmd/clusterguard/main.go, tools/desk/internal/deskkit/rosterconfig.go
facts:
- The base manifests run each desk as a StatefulSet under ServiceAccount `desk-compat` in namespace
  `assay-desks`, with `automountServiceAccountToken: false` on the account and the pods
  (`containers/k8s/base/namespace.yaml`, `containers/k8s/base/verify-desk.yaml`). The base holds
  no Role, RoleBinding or ClusterRole.
- The one existing grant is the opt-in `containers/k8s/components/compatibility-cellctl/`
  component. Its `rbac.yaml` defines, per role, a Role in `assay-desks` with exact-name `get` on
  that role's StatefulSet and pod, `get`/`update` on its `statefulsets/scale` and `create` on its
  `pods/attach`, bound to a `REQUIRES_EXISTING_CUSTODIAN_<role>` group: a human custodian's
  grant, never a pod's. `containers/k8s/check.py` (`compatibility_structured`) checks it. This
  brief's component is separate from it: it binds the cell's own ServiceAccount, not a custodian
  group, the two can be applied side by side, and neither changes the other. Its checker is its
  own `check.sh`; `containers/k8s/check.py` and the compatibility component are unchanged.
- desk-base carries no kubectl. The desk-tools suite it copies in carries `clusterguard`, an
  exec-boundary shim for cluster CLIs (kubectl, flux, helm, talosctl, k9s). With
  `ASSAY_ALLOW_CLUSTER` unset every call is refused, `=1` lets read verbs through, `=mutate` lets
  every verb through, and every refusal is logged (`tools/desk/cmd/clusterguard/main.go`).
  The shim is client-side; RBAC on the API server is the binding control.
- clusterguard's contract makes the opt-in a per-shell export an operator makes deliberately:
  "A desk window, a dispatched worker, or a script one of them runs must never export it"
  (`tools/desk/cmd/clusterguard/main.go` lines 38-39). A cell whose desks start Jobs unattended
  needs that rule changed, so it is put as Decision 2 below.
- clusterguard finds the real CLI only on `PATH`, as the first executable of that name after its
  own shim directory, and refuses with "no kubectl found on PATH past this guard" otherwise
  (`resolveReal`, `tools/desk/cmd/clusterguard/shim.go`).
- Brief 27 gives each cell its own PostgreSQL database and role, with the role's Secret created
  out of band. A cell reaches its database with that Secret mounted, not by reading Secrets
  through the Kubernetes API.
- The verify-runner image already ships the witness Job's fixed entrypoints
  (`images/verify-runner/witness.sh`, `stage-source.sh`, `stage-cache.sh`), built for an
  admission policy that admits only Jobs whose commands are those paths. Starting those Jobs is
  brief 44; this brief grants the right to.
- All five role windows in the cell container share one pod, so they share one Kubernetes
  identity. Separate identities per role would need separate pods, which belongs to the cockpit
  and cell-API work and is outside this brief.

## Human decision

### Decision 1

**What is decided:** what the cell pod's Kubernetes identity may do, and where.

- **A — Jobs in one verify namespace, read-only in declared tenant namespaces, no Secret reads
  (recommended).** The component adds one ServiceAccount for the cell, with a projected
  credential (one-hour expiry) mounted only into the cell pod, and:
  - in the verify namespace, a Role allowing `create`, `get`, `list`, `watch` and `delete` on
    `jobs`, and `get`, `list` and `watch` on `pods` and `pods/log`;
  - in each namespace the cell declares, a RoleBinding to a read-only Role over `pods`,
    `services`, `endpoints`, `configmaps` and `pods/log`, with no `secrets`, no `pods/exec`,
    no `pods/portforward` and no write verb;
  - an egress NetworkPolicy from the cell pod to the declared namespaces' service ports only.
  Database credentials arrive as the brief 27 Secret mounted into the pod, never through RBAC.
  Consequence: the cell can start and watch verify Jobs, and inspect and connect to tenant
  services. A desk that goes wrong still cannot read tenant credentials or exec into tenant pods.
- **B — as A, plus `get` on Secrets in declared namespaces.** Consequence: no per-cell Secret
  to manage, but every one of the five windows can read every credential in those namespaces.
- **C — as A, but Jobs may also run in the declared tenant namespaces.** Consequence: verify
  rows can test against live tenant services from inside the namespace, but an admitted Job then
  runs beside tenant data and outside the verify namespace's admission policy.

Recommendation: **A**. B and C can each be added later as their own decision; taking a grant
back once something relies on it is harder.

**Ruling (2026-12-05): A, B and C together, with the cell's home namespace kept apart from the
namespaces it acts in.** Given by the driver in session, relayed on this PR and ratified by the
driver on https://github.com/medici-finance/assay/pull/8551#issuecomment-7446000929
The grant the Task builds is therefore:

- **Home namespace.** The cell pod and its ServiceAccount run in their own namespace, which is
  never the verify namespace and never a declared namespace. The ServiceAccount holds no Role in
  it: the cell cannot list, read or change its own pod, Secrets or volume through the API.
- **Verify namespace.** As A: `create`, `get`, `list`, `watch` and `delete` on `jobs`; `get`,
  `list` and `watch` on `pods` and `pods/log`; nothing on `secrets`. Brief 44 (ruled A on
  2026-12-05) grants `create` and `delete` on `secrets` there for its one-run source Secret,
  never `get`, `list` or `watch`. It does so through a Role in its own `verify-jobs` component
  with its own checker, so this brief's component, checker and Verify rows stay as written here
  after brief 44 lands.
- **Each declared namespace.** A's read-only Role over `pods`, `services`, `endpoints`,
  `configmaps` and `pods/log`; B's `get` on `secrets` (never `list` or `watch`, which would return
  every Secret's contents at once); and C's `create`, `get`, `list`, `watch` and `delete` on
  `jobs`. Still no `pods/exec`, `pods/attach`, `pods/portforward`, and no write verb outside
  `jobs`.
- A Job the cell starts in a declared namespace runs outside the verify namespace's admission
  policy (brief 44), as option C stated.

**Narrowing to Decision 1 (ruling 2026-12-20: A).** The driver ruled A on the project's private
tracker for narrowing the grant above. That ruling adds the two conditions below to the
2026-12-05 ruling without rewording it. Both narrow the ruled grant and neither widens it.

- **A Job's identity is pinned.** ServiceAccounts are namespaced, so a Job's pod in a declared
  namespace cannot run as the cell's own ServiceAccount in the home namespace. The component
  therefore creates, in each declared namespace, one ServiceAccount for the cell's Jobs. It holds
  no Role or RoleBinding and sets `automountServiceAccountToken: false`; brief 44 does the same in
  the verify namespace. A ValidatingAdmissionPolicy and binding in the component, scoped to the
  declared namespaces and matching only requests made by the cell's ServiceAccount, admits a Job
  only when its pod template names that Job ServiceAccount in `serviceAccountName` and sets
  `automountServiceAccountToken: false`. Like brief 44's policy, it is cluster-scoped and applied
  by the cluster operator, never by the cell. Jobs in declared namespaces still run outside brief
  44's verify-namespace policy, as the ruling states.
- **The effective limit in the verify namespace.** The grant holds no verb on `secrets` there.
  But `create` on `jobs` together with `get` on `pods/log` means a Job that mounts a Secret
  present in that namespace can write it to a log the cell can read. The effective reach is
  therefore every Secret in the verify namespace that brief 44's admission policy lets a Job
  mount. That policy limits it to the run's own source Secret, mounted only by the stage Job's
  `source` container. Until brief 44's policy is applied, the reach is every Secret in the verify
  namespace. The verify namespace is therefore to hold no other Secret. The example overlay
  places none there, which row 10 checks on the rendered overlay; keeping it so on a live
  cluster is the cluster operator's part.

### Decision 2

**What is decided:** whether the cell's desk windows may carry clusterguard's opt-in, which its
contract says a desk window must never export (Context).

- **A — the cell's entrypoint sets each window's opt-in, and clusterguard's contract names that
  one exception (recommended).** The verify-desk window gets `ASSAY_ALLOW_CLUSTER=mutate`; the
  other four get `=1` when namespaces are declared, and nothing otherwise. The deliverable
  amends the contract text in `tools/desk/cmd/clusterguard/main.go` and the `deskkit` note on
  the variable: the exception holds only inside the cell container, whose one cluster
  credential is its own projected ServiceAccount credential, and nowhere on an operator's
  machine. Consequence: the cell's desks act on the cluster unattended, and the Decision 1 RBAC
  is the only limit on what they can do there.
- **B — keep the per-shell rule.** No window exports the opt-in; a cluster act happens only when
  a person opens a shell in the container and exports it. Consequence: clusterguard's contract is
  unchanged, but brief 44's launcher cannot run from the verify-desk loop, so every cluster
  verify run waits for a person.
- **C — a scoped grant instead of the variable.** clusterguard gains a per-window allowlist file
  written by the entrypoint (the verify-desk window: Job verbs and logs in the verify namespace
  only; the others: read verbs in declared namespaces only). Consequence: the client-side
  refusal matches the RBAC grant, but it is a new clusterguard feature, which needs its own
  brief before this one.

Recommendation: **A**. clusterguard states that RBAC on the API server is the binding control,
and Decision 1 has fixed that grant; C can tighten the client side later as its own brief.

**Ruling (2026-12-05): A.** Given by the driver on https://github.com/medici-finance/assay/pull/8551#issuecomment-7446709059

**Desk narrowing, not part of the ruling.** This brief adds one condition of its own on top of
A: the entrypoint sets the opt-ins A describes only when the launch spec sets
`CELL_CLUSTER_ACCESS=on`, and sets none otherwise. It narrows A and does not widen it; with the
switch on, the desks act on the cluster exactly as A states. The switch governs only the
client-side opt-in the entrypoint exports. It is not an access boundary: it does not remove the
cell's ServiceAccount credential, which the Task 2 component mounts whenever it is applied, and
clusterguard's stated limits apply to it unchanged. Whenever the component is applied, the cell
pod holds the Decision 1 grant, switch on or off; a cell that must have no cluster access is one
the component is not applied to. The driver can drop this condition by declining it at merge.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- No cluster is touched while implementing. Every check runs on rendered manifests.

## Task
1. **The base image.** Add kubectl to desk-base at a pinned version with a sha256 check per
   architecture, installed at `/usr/local/bin/kubectl`. Put a clusterguard shim directory first
   on `PATH`, so `kubectl` resolves to the shim, which refuses unless the window opts in and
   otherwise finds the real CLI on `PATH` past itself (`resolveReal`).
   `containers/base/check.sh` (planned) asserts that the shim directory is the first `PATH`
   entry, that `kubectl` resolves to the shim, that the real kubectl is the next `kubectl` on
   `PATH`, and its sha256.
2. **The component.** Add `containers/k8s/components/cell-cluster-access/` per the ruling under
   Human decision, parameterised by the cell name, the cell's home namespace, the verify
   namespace and the declared namespace list, with an `example/` overlay whose home namespace
   differs from both. The base's `desk-compat` account and every existing desk
   keep `automountServiceAccountToken: false`. Per the narrowing to Decision 1, the
   component also carries, in `admission.yaml` (planned), the Job ServiceAccount for each declared
   namespace and the admission policy that pins it.
3. **The cell's declaration.** The cell container reads its declared namespaces from one
   variable (`CELL_NAMESPACES`, comma-separated). The entrypoint refuses a declared namespace the
   rendered RoleBindings do not cover, and refuses to start when its own namespace is the verify
   namespace or a declared one, so the declaration and the grant cannot drift apart silently.
   Per Decision 2 (ruled A) and the desk narrowing recorded under it, the operator turns the
   client-side opt-in on in the cell's pod spec (`CELL_CLUSTER_ACCESS=on`). Only then does the
   entrypoint give the verify-desk window `ASSAY_ALLOW_CLUSTER=mutate` and the other four `=1`
   when namespaces are declared; without it, no window gets an opt-in. The switch does not
   govern the credential: the component mounts it whenever it is applied. The same change amends the contract comment in `tools/desk/cmd/clusterguard/main.go`
   and the note on `EnvAllowCluster` in `tools/desk/internal/deskkit/rosterconfig.go`: the
   never-export rule stands everywhere except the cell container, whose one cluster credential is
   its own projected ServiceAccount credential. clusterguard's code is unchanged.
4. **The checker.** `check.sh` renders the component with kustomize and fails on any of: a
   ClusterRole or ClusterRoleBinding; a rule on `pods/exec`, `pods/attach` or
   `pods/portforward`; a rule on `secrets` other than `get` in a declared namespace (so any
   `list` or `watch` on `secrets`, and any `secrets` rule in the verify or home namespace); a
   wildcard in verbs, resources or apiGroups; a RoleBinding in a namespace that is neither the
   verify namespace nor declared, or any RoleBinding in the home namespace; a home namespace
   equal to the verify namespace or a declared one; any write verb outside `jobs`; an
   automounted ServiceAccount credential. `check.mutate.sh` adds each forbidden shape in turn and proves
   `check.sh` fails on it. `admission.check.sh` (planned) evaluates the declared-namespace
   admission policy against three Job-template fixtures it ships in
   `containers/k8s/components/cell-cluster-access/testdata/` (planned): `job-pinned.yaml` names
   the cell's Job ServiceAccount with `automountServiceAccountToken: false`, `job-other-sa.yaml`
   names another ServiceAccount, and `job-automount.yaml` leaves the token automounted. It fails
   when `job-other-sa.yaml` or `job-automount.yaml` would be admitted, or when `job-pinned.yaml`
   would be refused.
5. **Docs.** Add the projected credential to `containers/secrets.md`, and document the
   component and the opt-in levels in its README and `containers/README.md`.

## Verify (executable — no prose-only DoD items)

All tests below are implementation deliverables (planned). The brief declares
`sensitive-data: yes`; rows 1 to 4 must fail on the implementation's base.

**Amendment, awaiting the driver's acceptance:** rows 9 and 10 implement the narrowing to
Decision 1. The narrowing is ruled; the rows themselves are not yet accepted. Each must also
fail on the implementation's base.


### Pre-mortem map

| If this goes wrong | Row that catches it |
|---|---|
| A Secret grant wider than `get` in a declared namespace, or any exec | rows 1, 2, 7 |
| The cell can act in its own home namespace | rows 2, 4, 7 |
| A cluster-wide grant slips in | rows 2, 3 |
| kubectl runs without the opt-in | row 5 |
| Declaration and bindings drift | row 4 |
| A Job in a declared namespace runs under another ServiceAccount | row 9 |
| The verify namespace holds a Secret a Job could mount and log | row 10 |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter — a risk answer is yes). Human gate is MANDATORY. Reviewer records verdict + date in the stream README table.
