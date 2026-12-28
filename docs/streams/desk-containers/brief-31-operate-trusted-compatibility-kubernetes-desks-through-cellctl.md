---
brief: assay:assay:desk-containers:31
title: Operate trusted compatibility Kubernetes desks through cellctl
why: Operators need interactive agents with retained files in Kubernetes without first replacing desk scheduling, verification or the whole managed runtime. The existing package opens shells; this bounded compatibility path starts the actual configured agents and makes reconnect and controlled stop explicit.
wave: 8
depends: ["desk-containers/06", "desk-containers/15", "desktools-v2/16"]
unblocks: ["desk-containers/32", "desktools-v2/17"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: Terminal access to a compatibility desk includes custody of its role PEM, model credential and session transcript. The human confirms the concrete operator, image, boot and stop design preserves those existing boundaries and does not claim managed candidate isolation.
decision-trigger: spec
decision-issue: 4766
ruling: https://github.com/medici-finance/assay/issues/4766#issuecomment-6476854395
issues: []
schema: brief-v2
version: 1
authored: 2026-10-28 by compatibility milestone authoring session
sources:
  - "maintainer request, 2026-10-28: smaller interactive Kubernetes compatibility milestone"
  - "docs/streams/desk-containers/README.md#small-interactive-kubernetes-compatibility-milestone"
  - "docs/proposals/non-ci-architecture/28-interactive-kubernetes-desks.md (compatibility and managed profiles remain distinct)"
  - "freshness-checked 2026-10-28 @ 0a4c08b83b1c3a743d6bf1ce7b1f41b331d17125: worker-authenticated fetch; actual cellctl routing, entrypoint, manifests and module imports inspected"
exec-tier: strong
exec-tier-why: Cross-process execution identity, credential custody, terminal streams and stop uncertainty need design judgment.
domain: complicated
consumers:
  - "tools/desk/cmd/cellctl/: follow-up desk-containers/31"
  - "tools/desk/cmd/cellctl/kube_compat_preparation.go: fixed-here (shared preparation command)"
  - "tools/desk/cmd/cellctl/kube_compat_preparation_test.go: fixed-here (compiled preparation parity)"
  - "tools/desk/internal/kubecompat/preparation/: fixed-here (embedded domain, no standalone parser)"
  - "tools/desk/internal/kubecompat/: follow-up desk-containers/31"
  - "tools/desk/internal/deskkit/citrigger_test.go: follow-up desk-containers/31"
  - "containers/k8s/compatibility/: follow-up desk-containers/31"
  - "containers/k8s/compatibility/prepare.py: fixed-here (operator-owned cold preparation through the existing image launcher)"
  - "containers/k8s/compatibility/prepare.test.py: fixed-here (cold-preparation refusal and handoff flows)"
  - "tools/desk/internal/kubecompat/profile_contract_test.go: fixed-here (preparation flow through CI)"
  - "containers/k8s/components/compatibility-cellctl/: follow-up desk-containers/31"
  - "containers/k8s/check.py: follow-up desk-containers/31"
  - "containers/k8s/testdata/: follow-up desk-containers/31"
  - "containers/base/Dockerfile: follow-up desk-containers/31"
  - "docs/cellctl.md: follow-up desk-containers/31"
  - "docs/cellctl-cli-reference.md: follow-up desk-containers/31"
  - "docs/docker.md: follow-up desk-containers/31"
  - "docs/streams/desktools-v2/cli-migration.json: fixed-here (preparation delegate migration route)"
  - "tools/desk/internal/clicontract/testdata/mutations/desk-containers-31.json: fixed-here (compiled preparation mutation qualification)"
  - "docs/kubernetes-compatibility-preparation.md: fixed-here (reviewed source build and companion placement)"
  - "managed operator and supervisor contracts: out-of-scope (existing desk-containers/28–29 and graph-execution owners retain their stronger promises)"
id: d75d55ff-3b37-4b25-827c-91a6b2f85139
files:
    - tools/desk/internal/kubecompat/
    - tools/desk/cmd/cellctl/kube_compat.go
    - tools/desk/cmd/cellctl/kube_compat_test.go
    - tools/desk/cmd/cellctl/kube_compat_preparation.go
    - tools/desk/internal/kubecompat/preparation/
    - tools/desk/cmd/cellctl/cobra.go
    - tools/desk/cmd/cellctl/envkeys.go
    - tools/desk/cmd/cellctl/cell.go
    - tools/desk/cmd/cellctl/desk.go
    - tools/desk/cmd/cellctl/up.go
    - tools/desk/cmd/cellctl/status.go
    - tools/desk/cmd/cellctl/down.go
    - tools/desk/cmd/cellctl/help/
    - tools/desk/cmd/cellctl/testdata/cli-nonhelp-golden.json
    - tools/desk/go.mod
    - tools/desk/go.sum
    - containers/k8s/compatibility/desk-session.sh
    - containers/k8s/compatibility/desk-session.test.sh
    - containers/k8s/compatibility/prepare.py
    - containers/k8s/compatibility/cellctl-config.schema.json
    - containers/k8s/components/compatibility-cellctl/
    - containers/base/Dockerfile
    - containers/k8s/check.py
    - containers/k8s/testdata/
    - docs/cellctl.md
    - docs/docker.md
    - docs/cellctl-cli-reference.md
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/desk-containers-31-kubernetes-compatibility.md
    - tools/desk/cmd/cellctl/kube_compat_preparation_test.go
    - containers/k8s/compatibility/prepare.test.py
checks:
  - id: "1"
    class: ci
    tags: [flow, dereference]
    run: '(cd tools/desk && o=$(mktemp) && GOWORK=off go test -count=1 -v ./cmd/cellctl -run ''^TestKubeCompatCellctlLifecycle$'' > "$o" && grep -F -- ''--- PASS: TestKubeCompatCellctlLifecycle '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; the compiled CLI drives the production adapter through fake API/streams for all five roles, actual agent launch, retained files, resize, detach/reconnect and controlled stop/new start; repeated up/attach creates zero additional agent/model invocations
  - id: "2"
    class: ci
    tags: [mutation, flow]
    run: '(cd tools/desk && o=$(mktemp) && GOWORK=off go test -count=1 -v ./internal/kubecompat/... -run ''^TestKubeCompatIdentity$'' > "$o" && grep -F -- ''--- PASS: TestKubeCompatIdentity '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; omitted opt-in/target, wrong TLS identity, foreign namespace/role, stale Pod UID and same-UID new container/restart count refuse; planted ambient fallback or omitted tuple check fails the test
  - id: "3"
    class: ci
    tags: [mutation, flow]
    run: sh containers/k8s/compatibility/desk-session.test.sh --self-test
    expect:
      - {kind: stdout, op: contains, value: 'checked-clean: compatibility launch and execution-group stop'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "checked-clean: compatibility launch and execution-group stop"; invoking the boot layer without cellctl still refuses same-Pod restart, erased/corrupt history and unconfirmed predecessor; first boot requires positive initialization; controlled stop waits for planted ordinary and detached/reparented descendants (including setsid) and an unclean exit never grants another launch'
  - id: "4"
    class: ci
    tags: [mutation, flow]
    run: '(cd tools/desk && o=$(mktemp) && GOWORK=off go test -count=1 -v ./cmd/cellctl -run ''^TestKubeCompatStopUncertainty$'' > "$o" && grep -F -- ''--- PASS: TestKubeCompatStopUncertainty '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; busy/unknown role, missing termination acknowledgement, absent Pod, accepted scale/delete, lost response, partition, surviving execution group and changed identity remain held with zero replacement launch; removing one hold fails the test
  - id: "5"
    class: ci
    tags: [mutation, dereference, risk-bearing]
    run: sh containers/k8s/check.sh --compatibility-cellctl --self-test
    expect:
      - {kind: stdout, op: contains, value: 'checked-clean: compatibility cellctl profile'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "checked-clean: compatibility cellctl profile"; actual rendered component and candidate-image binding pass; hostile live replicas at installation, old shell-only digest, wildcard scope, foreign-role attach/log/debug, broad credential mounts, missing API-token isolation and missing network/terminal/log custody declarations are rejected offline; no discovery/API call. Effective RBAC/network/log custody remains separately human-qualified'
  - id: "6"
    class: ci
    tags: [neighbour]
    run: '(cd tools/desk && o=$(mktemp) && GOWORK=off go test -count=1 -v ./cmd/cellctl -run ''^TestKubeCompatParity$'' > "$o" && grep -F -- ''--- PASS: TestKubeCompatParity '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; non-selected k8s/house/container/scrubbed routing and current cell-op JSON/plan/confirmation contract remain unchanged; docs examples replay against the fake production transport
  - id: "7"
    class: host
    tags: [flow]
    run: test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && statusgen --root . --consumers --brief desk-containers/31 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: only for the actual immutable implementation delivery and its first parent; record exact corroborated/disproved/unchecked counts, 0 disproved, and resolve unchecked required consumers rather than treating them as PASS
  - id: "8"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && GOWORK=off go test -count=1 -v ./internal/kubecompat -run ''^TestKubeCompatPreparation$'' > "$o" && grep -F -- ''--- PASS: TestKubeCompatPreparation '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; all five cold-preparation handoffs use the actual launcher and canonical retained state without invoking an agent/model; plan writes nothing; readback reproduces unused prepared bindings without writes/children and refuses changed inputs/foreign state; package/version, preparer identity, missing inputs, existing descriptor/history and concurrent preparation refuse; bypassing the read-only default or version check fails
  - id: "9"
    class: ci
    tags: [dereference]
    run: '(cd tools/desk && o=$(mktemp) && GOWORK=off go test -count=1 -v ./internal/clicontract -run ''^TestCLIInventory$'' > "$o" && grep -F -- ''--- PASS: TestCLIInventory '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; the preparation operator entrypoint is registered `migrated` with an explicit owned route to `tools/desk/cmd/cellctl` and reference/final-gate links; no scanner exception
  - id: "10"
    class: host
    tags: [flow, dereference]
    run: 'python3 -c ''import json; r=json.load(open("docs/streams/desktools-v2/cli-migration.json")); e=next(x for x in r["entrypoints"] if x["path"]=="containers/k8s/compatibility/prepare.py"); assert e["state"]=="migrated", "preparation parser migration is incomplete"'' && (cd tools/desk && o=$(mktemp) && GOWORK=off go test -count=1 -v ./internal/clicontract -run ''^TestCLIInventory$'' > "$o" && grep -F -- ''--- PASS: TestCLIInventory '' "$o" && GOWORK=off go test -count=1 -v ./cmd/cellctl -run ''^TestCLICompatPreparation$'' > "$o" && grep -F -- ''--- PASS: TestCLICompatPreparation '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: only after the preparation row is migrated to its actual shared-foundation Go entrypoint and both named tests PASS; pending state, a fictitious migration target, retained custom parser, absent parity test or mismatched argv/refusal/read-only behavior fails
  - id: "11"
    class: host
    tags: [mutation, flow]
    run: (cd tools/desk && GOWORK=off go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desk-containers-31.json)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: contains, value: 'Harness healthy: baseline GREEN, positive control CAUGHT.'}
      - {kind: stdout, op: regex, value: '(?m)^Totals: 7 caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
      - {kind: stdout, op: regex, value: '(?m)^\s*CAUGHT\s+help reads operator configuration during command construction\s*$'}
      - {kind: stdout, op: regex, value: '(?m)^\s*CAUGHT\s+work reads an undeclared environment variable\s*$'}
      - {kind: stdout, op: regex, value: '(?m)^\s*CAUGHT\s+readback and prepare are no longer mutually exclusive\s*$'}
      - {kind: stdout, op: regex, value: '(?m)^\s*CAUGHT\s+instructions option no longer reaches the typed handler\s*$'}
      - {kind: stdout, op: regex, value: '(?m)^\s*CAUGHT\s+domain no longer refuses a foreign preparer\s*$'}
      - {kind: stdout, op: regex, value: '(?m)^\s*CAUGHT\s+plan performs preparation by default\s*$'}
      - {kind: stdout, op: regex, value: '(?m)^\s*CAUGHT\s+domain imports modules from the caller working directory\s*$'}
    text: baseline green, positive control caught, 7/7 mutations caught, zero survived/error; early configuration read, undeclared environment, dropped option/mode refusal, removed domain UID guard, default preparation and dropped interpreter isolation (work-volume module import) each fail the compiled preparation test
  - id: F2
    class: model
    target: 'Do checks 2, 4 and 8 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 2: planted ambient fallback or omitted tuple check fails the test. Check 4: removing one hold fails the test. Check 8: bypassing the read-only default or version check fails. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 31 — Trusted compatibility Kubernetes desks through cellctl

## Context

files:
- tools/desk/internal/kubecompat/ (planned config, identity, lifecycle, native API/stream adapters and fake-transport fixtures)
- tools/desk/cmd/cellctl/kube_compat.go (planned routing and attach-only adapter)
- tools/desk/cmd/cellctl/kube_compat_test.go (planned compiled-CLI flow tests)
- tools/desk/cmd/cellctl/kube_compat_preparation.go and kube_compat_preparation_test.go (shared-parser preparation command and compiled-CLI parity)
- tools/desk/internal/kubecompat/preparation/ (embedded preparation domain and typed Go runner)
- tools/desk/cmd/cellctl/cobra.go (existing command registration)
- tools/desk/cmd/cellctl/envkeys.go (existing configuration registry)
- tools/desk/cmd/cellctl/cell.go (existing configuration loading)
- tools/desk/cmd/cellctl/desk.go (existing role launch routing)
- tools/desk/cmd/cellctl/up.go (existing cell-op plan/result adapter)
- tools/desk/cmd/cellctl/status.go (existing status routing)
- tools/desk/cmd/cellctl/down.go (existing stop controls)
- tools/desk/cmd/cellctl/help/ (existing operator help)
- tools/desk/cmd/cellctl/testdata/cli-nonhelp-golden.json (existing command inventory)
- tools/desk/go.mod and tools/desk/go.sum (native Kubernetes SDK only if needed after the existing dependency assessment)
- containers/k8s/compatibility/desk-session.sh (planned bounded PID-1 agent launcher)
- containers/k8s/compatibility/desk-session.test.sh (planned launcher negative controls)
- containers/k8s/compatibility/prepare.py and prepare.test.py (operator-owned Claude cold-preparation adapter; read-only plan default)
- containers/k8s/compatibility/cellctl-config.schema.json (planned profile contract)
- containers/k8s/components/compatibility-cellctl/ (planned opt-in paused workloads, launch wiring and custodian-only RBAC)
- containers/base/Dockerfile (package the compatibility launcher in a newly identified candidate image)
- containers/k8s/check.py and containers/k8s/testdata/ (extend existing offline profile checking and hostile fixtures)
- docs/cellctl.md and docs/docker.md (actual lifecycle, custody and manual recovery limits)
- docs/cellctl-cli-reference.md (generated command reference, checked against the registered tree)
- docs/streams/desktools-v2/cli-migration.json (route the new CLI surface through the existing owner registry)
- changelog/desk-containers-31-kubernetes-compatibility.md (planned)

facts:
- At source 0a4c08b83, the compatibility base has five StatefulSets/PVCs, stdin/tty and digest-pinned v1.0.52 role images. Those digests boot the existing shell command; they do not prove the new agent launcher exists.
- The shared containers/entrypoint.sh checks runtime PEM/model custody and then executes its supplied command. Preserve that preflight; the new opt-in command must invoke the approved pinned agent and role instructions, rather than count an idle shell as a running agent.
- Existing k8s-kind launch.go takes the local harness path. Existing native container routing in container_native.go is a routing example, not a Kubernetes implementation to clone.
- Current up.go already uses internal/cellop and cell-op-v1 for plan, interactive confirm, re-measure and JSON. Brief 15 is implemented with recorded PASS; its human acceptance remains separate from implementation eligibility.
- The existing image preflight is the current Claude-compatible credential profile; a claimed additional harness needs its own explicit compatible credential/argv qualification, rather than inferred parity. The current desk module has no Kubernetes client library or Pod attach adapter. A native SDK choice and compatible pin are implementation pickup work; no executable API from the future loopadmin supervisor is assumed.

layering: Kubernetes remains the workload controller; existing cellctl and role policies own the operator and work meanings. A module-local kubecompat adapter separates pure config/identity/transition decisions from typed native API and terminal effects. The bounded PID-1 launcher starts one role execution and preserves stop/dedup facts; it is not a second general scheduler, workflow engine or effect authority. Tasks 1–4 and Verify rows 1–5 exercise the boundaries.

single-point-of-failure: a client can mistake a different or restarted execution for its retained desk; exact Kubernetes execution identity and the independent boot-layer launch record refuse that mistake even with CLI bookkeeping bypassed. Neither record grants effect authority or managed isolation.

design-fit:
  owner: existing cellctl operator lifecycle; Kubernetes owns workload reconciliation and existing desks own task policy
  contract: none — add one explicitly selected compatibility profile to the existing operator boundary, retaining cell-op-v1
  retires: []
  weight: verbs +1 attach-only operator command and +1 local compat-prepare command; preparation flags +11 migrated from the existing helper; counter flags +5 typed reads of existing up bindings, no new ordinary lifecycle flags; configuration keys +1; bounded refusal cases +6 (target, identity, custody, lineage, quiescence, stop-unknown)
  why-add: Existing k8s-kind routing starts a local harness and cannot address Pod streams. An opt-in backend and attach-only command avoid repointing legacy registrations or constructing the future general runtime. Manual attach was considered, but cannot make cellctl start/status/stop address the same execution.

## Read first

- [Controlling compatibility scope and criteria](README.md#small-interactive-kubernetes-compatibility-milestone).
- [Existing credential contract](../../../containers/secrets.md), [compatibility package](../../../containers/k8s/README.md) and [cell-operation contract](../../../spec/cell-op-v1.md).
- [Current architecture and distinct managed profile](../../proposals/non-ci-architecture/28-interactive-kubernetes-desks.md).
- [Library boundaries](../../library-first.md), [Go engineering](../../go-engineering.md), [semantic contracts](../../contracts.md) and the installed implementation-pickup procedure.

## Architecture pickup

Assessment: **continue** for offline design, fixtures and implementation; **hold** activation,
credential grants and the final immutable image binding until their independent owners act.
The inspected source is 4ac05b918f3e1ba85895a25eb8b125ad5a25af81 (brief version 1).
The existing producer is the shell-boot v1.0.52 role package; no existing Kubernetes
client or attach adapter is present in the desk module. The current entrypoint credential
preflight, cell-op-v1 and its module-local plan/apply implementation remain the owners.
The library-first, Go engineering and semantic contracts at that source were inspected.
Only this implementation owns the new compatibility seam; the separate qualification
brief and managed-runtime owners retain their work and evidence.

The concrete design uses official client-go typed apps/core clients and its attach stream
adapter, behind a narrow kubecompat effects interface. Pure JSON profile, identity and
transition decisions do not import Kubernetes transports. The profile supplies an explicit
kubeconfig path/context and expected endpoint, TLS server name and CA digest. Only static
client certificate or token material from that explicitly selected file is admitted; exec,
auth-provider, proxy, insecure TLS and ambient/in-cluster discovery are refused before I/O.
All reads/scale/attach address exact configured names; no exec, log, create, delete,
port-forward, secret or RBAC API is exposed by the adapter.

The image-owned launcher is PID 1 in a private Linux PID namespace. It retains one strictly
validated, atomically replaced and fsynced state record on the role PVC. An explicit cold
preparation command creates the initial prepared state; ordinary boot never creates missing
history. Launch intent is retained before one pinned agent child starts. Only a controlled
stop, after all processes in that private namespace have stopped and been reaped, records
clean history. A later distinct Pod UID can start; same-Pod restart and unknown/dirty or
missing history remain held. The record is trusted-custodian bookkeeping, not authorization.
The pinned agent executable, package/version manifest and work inputs are preinstalled
by the custodian. Role instructions default to the baked image path, or an explicitly
selected approved custom file; there is no package installation during boot.

Attach uses the existing container stdin/TTY and does not start or signal an agent. A
reserved, execution-bound supervisor control frame requests stop through the same native
attach channel. It is available only after cell-op confirmation explicitly discloses that
the custodian confirms interactive idle and reconciled role claims/effects; where that
cannot be confirmed, stop remains held. The launcher writes a clean, execution-bound
termination message only after complete namespace quiescence. The client must observe that
exact container ID terminated (including a matching last-termination state if Kubernetes
has already restarted its now-held container), then may scale the named workload to zero.
A scale acknowledgement or missing Pod never substitutes for this proof. The Pod UID,
container ID/restart count, StatefulSet UID, image and profile digest bind every receipt,
stream and effect. Lost acknowledgement or identity changes remain held for the custodian.

Candidate images must be built from this launcher source and identified by actual immutable
registry manifest digests. A source checksum or local Docker config ID is insufficient.
Publication through the existing protected release lane and effective deployment custody
qualification are separate human-owned acts; an unresolved pin holds delivery/adoption.

### Worker pickup against the producer contract

Read the [producer's Verify table](brief-15-cell-op-machine-seam.md#verify-executable--no-prose-only-dod-items) alongside the [cell-operation contract](../../../spec/cell-op-v1.md). This section changes no dependency or hold, and records no producer state: read that from /15's [Evidence](brief-15-cell-op-machine-seam.md#evidence) and the [stream board](README.md), and read whether a declared dependency still holds this brief from `statusgen --eligibility`. The offline work authorized above has four distinct boundaries, and each of Tasks 1–7 appears in at least one row.

| Work | Contract it exercises | Worker action |
|---|---|---|
| Tasks 1, 4, 5 and 6, compiled CLI with a fake transport | /15's versioned result and plan examples, single-use and stale-plan handling, and interactive application; Task 5's receipt identity tuple (config digest, StatefulSet UID, Pod UID, container ID and restart count, image, role) and its controlled-stop holds (this brief's Verify rows 1, 2, 4 and 6) | Exercise these cases with fake inputs. A failed producer behavior is a defect to investigate before claiming that consumer behavior works. |
| Task 2, opt-in compatibility component | Named workloads that begin paused at replicas zero and custody-scoped access, checked offline by the profile checker (this brief's Verify row 5) | Work on the component and its hostile fixtures offline; the checker makes no discovery or API call. Effective RBAC, network and log custody remain separately human-qualified. |
| Tasks 3, 6 and 7, launcher, preparation and packaging | Task 3's PID-1 launcher: launch intent before the agent child, refusal of a same-Pod restart and of missing or corrupt history, and the execution-group stop (this brief's Verify row 3); the preparation command, its typed inputs and local plan/readback behavior (this brief's Verify rows 8–11) | Check the existing preparation checkpoint offline. The protected release owner supplies the real immutable image binding for final delivery. |
| Final delivery and [hosted qualification](brief-32-qualify-the-compatibility-kubernetes-desk-cell.md) | The completed delivery's actual revision, immutable image and operator-qualified target | Hold the final delivery for its real pins. The custodian owns target authorization and live qualification. |

## Human decision

The compatibility operator can see the role PEM, model credential and terminal transcript.
This decision confirms the concrete design for an existing trusted custodian. It grants no
new credential, deployment, profile activation or managed-candidate isolation claim.

The proposed profile starts exactly the preinstalled pinned Claude-compatible agent and
role instructions in each of five initially paused, named StatefulSets. Its native client
uses only the explicitly selected TLS-verified API target and static operator credential.
Existing role-specific Secrets, disabled agent API-token automount, restricted network
policy and role-equivalent terminal, log, node and downstream-log custody remain required.
The actual operator identity, endpoint, credential and image digests must be qualified before
activation; this decision does not choose or grant those deployment values.

The PID-1 launcher requires explicit cold preparation and durable launch intent. It refuses
same-Pod restarts, missing/corrupt history or an unknown predecessor. Attach and reconnect
only present the existing execution. Controlled stop requires the custodian to confirm idle
and reconciled claims/effects through the existing interactive plan confirmation; the
launcher stops and reaps every process in its private PID namespace, including detached
children, before writing an execution-bound clean termination message. The client observes
that exact container termination before scale-down or a replacement. Partition, missing
acknowledgement, absent Pod or a scale/delete acknowledgement leaves the execution held.
Retained files do not prove process or conversation continuation.

1. Accept this design for offline implementation and independent review. Preserve all
   deployment, credential-custody, immutable-image and final qualification gates described
   above. This is the recommended option.
2. Request specific changes to the custodian, pinned agent, retained launch history or
   controlled-stop design. The affected design remains held until those changes are agreed.
3. Hold this compatibility profile. Keep existing manual operation and do not activate it.

Default if no answer: none — blocks until answered

Offline code and fake-transport fixtures may proceed while this decision is open. No answer
is inferred from code completion, a merge, a Running Pod or a local bookkeeping record.

## Ground rules

- Authoring and implementation are offline against real infrastructure. No cluster, production endpoint, live model, deployment or workflow contact. Fake adapters and synthetic credentials only.
- Preserve compatibility key custody and the current credential preflight. This profile is for trusted operators and agents; it does not qualify arbitrary candidate code or the managed operator component.
- Do not change existing managed briefs, their approvals or Evidence, and do not make workflow storage/controller, CNPG, queue improvements or a general supervisor prerequisites to this transition.
- Preserve existing STOP, role claim and in-flight work controls. A new transport is not permission to terminate a busy role, reuse an unknown execution or bypass an existing refusal.
- Keep publication in a branch and draft PR. Stop at implemented; independent verification and existing human acceptance retain their owners.

## Task

1. At pickup record the source revision, current producer/image, inherited credential and cell-op contracts, module boundary, current claims/PRs and a continue/adapt/hold assessment. Recheck current context before publication. Define the opt-in cell-kube-compat-v1 configuration, selected by CELL_KUBERNETES_CONFIG on k8s-kind cells; absent selection preserves the legacy local path. Bind explicit kubeconfig file and context, expected API endpoint and TLS server/CA identity, cell/namespace, role-to-StatefulSet/Pod/container mapping, approved launch argv and image digest. Never discover an ambient target, execute an arbitrary credential plugin, accept an insecure TLS flag or print credential values. Malformed/missing/mismatched inputs make zero operation calls. Review/pin a native SDK if required; do not shell to kubectl or add a CLI-over-CLI integration.
2. Add an opt-in compatibility component built from the existing five-role package. Installation pre-creates exactly named workload and custody-scoped access; workloads begin paused at replicas zero. Ordinary cellctl can read/scale only those named workloads and attach only to their configured containers; it cannot create arbitrary workloads, mount credentials, mutate RBAC, exec/port-forward/debug into another role, or reach database/executor custody. Preserve agent token automount disabled, restricted egress, separate role Secrets and terminal/log/node/downstream-log custody. This trusted operator is a key-custody principal, not the credential-free managed operator. Supply an explicit API target and print its non-secret identity before first contact. Offline dry run/plan/check must not contact the API.
3. Package a bounded PID-1 launcher in a newly built, digest-bound compatibility candidate image and select it only in this opt-in component; retain the old v1.0.52 package as historical compatibility output. Reuse existing entrypoint/init/process-group handling where applicable. Invoke exactly the pinned agent and configured role instructions after the unchanged credential preflight. Before launch, durably record intent on the retained role volume. Positively initialize first boot as an operator-owned preparation act with no prior execution, rather than interpreting absent history as permission. Admit a later launch only after a recorded controlled clean stop for a distinct Pod UID. A same-UID container restart, dirty/erased/corrupt history or unknown predecessor starts held with no agent/model invocation. The local stamp is crash/dedup bookkeeping within trusted custody, not an authorization boundary or a replacement for role claims. No new database, general scheduler or automatic crash/partition recovery is introduced.
4. Route up, desk, status and down through the selected backend. up/desk reuse existing role selection and cell-op plan/confirm/re-measure/result semantics; no bare --yes or new approval meaning. Starting an already current role is a no-op or connection to that execution, never another model request. Add cellctl attach <cell> <role> as an attach-only operation: no scale, process creation or model request when disconnected or absent. TTY input/output/resize and detach/disconnect affect presentation only; no signal-proxy shortcut can stop a role when its terminal closes. Keep launch/status/stop observations separate from work acceptance. Refuse host-cockpit/model overrides the pinned profile cannot honor.
5. Retain run/kubecompat/<role>.json under the selected cell for operator observations, binding config digest, StatefulSet UID, Pod UID, container ID and restart count, image, role and observation state. Never treat the writable receipt as authorization. Validate the live tuple before streams and effects; same-Pod new-container identity invalidates an old stream/receipt. A controlled stop requires existing role quiescence/claim and effect reconciliation, or an explicitly disclosed custodian-confirmed interactive idle condition when no machine signal exists. If the role remains busy or cannot be measured, hold and name the manual stop procedure. The launcher signals and reaps the complete execution group, records clean stop only after it has stopped, and exits. Observe exact container termination before recording stop success or admitting a replacement. Scale/delete accepted, timeout, Ready/NotReady or an absent Pod is not termination proof. Lost acknowledgement, changed/lost UID, node partition and uncertain old background execution remain held; no force deletion, forced claim release, automatic retry or history reset.
6. Update existing CLI/help/config/command-inventory routes, the profile-aware offline checker and operator docs. Keep non-selected registrations unchanged. Document all manual preparation and custody restrictions, including preinstalled pinned agent/toolchain/work inputs, explicitly qualified harness/model profile and role policies, cold initialization, install versus up, detach versus stop, and the held recovery procedure. Report filesystem retention, conversation continuation and process continuation separately; a PVC is not a promise of restored conversation or live process. Supply the package/image identity and config/receipt fixtures for the separate small-profile qualification brief. No runtime benefit, latency or recovery target is invented.

   The initial namespace remains `assay-desks` and the first supported agent is
   Claude through the existing compatible launcher. A thin operator-owned
   preparation adapter may replace manual descriptor/identity construction: it
   defaults to a read-only plan, measures the installed approved inputs, invokes
   only the image-owned cold-preparation verb, and exports its validated binding
   values. It never installs packages, contacts a cluster/model, resets history,
   changes the runtime launcher or grants activation. Test the adapter through
   the existing CI module; keep actual volume preparation with the custodian.

7. This brief owns the preparation CLI migration required by
   [the CLI contract, section 7](../desktools-v2/cli-contract.md#7-new-tools-and-retiring-tools--2026-10-18).
   Before /31 can complete, move the preparation argument boundary onto the shared
   Cobra/Viper foundation through the existing cellctl operator boundary, and reduce
   `prepare.py` to a transparent delegate to that registered Go entrypoint. Mark its
   registry row `migrated` with the actual `migrated_to` target. Preserve the image-owned
   initializer, descriptor/hash/history semantics, all existing operation forms and
   refusal/exit behavior, offline help and plan/readback no-effect behavior; test those
   forms through the compiled CLI in `TestCLICompatPreparation`. Pending registration
   is a source checkpoint, not a waiver of section 7 or a completed parser migration.
   The reference /16 supplies the foundation; it does not perform this migration.
   The final gate /17 waits for /31 to deliver it; /17 does not implement it either.

## Interface contract

- Profile: cell-kube-compat-v1, selected only by CELL_KUBERNETES_CONFIG; its schema and examples live under containers/k8s/compatibility/. Missing selection does not alter existing kinds.
- Current identity: cell, role, profile/config digest, namespace, StatefulSet UID, Pod UID, container name, container ID/restart count and image digest. A new container under the same Pod is a new execution.
- Lifecycle: existing up/desk/status/down adapters; attach is presentation-only. The only supported recovery is a controlled, reconciled clean stop followed by a new Pod execution. Unknown old execution remains held for a custodian.
- Observations: the existing cell-op-v1 result/plan plus operator receipts at run/kubecompat/<role>.json. The qualified profile publishes no new work/claim authority.
- Qualification handoff: actual candidate image digest, rendered component, explicit config, initialized-volume provenance, fake transport cases and exact cold/start/attach/detach/status/stop/new-start CLI sequence. All named new paths and tests below are deliverables, not already-run evidence.

The source-mounted `prepare.py` is a transparent delegate to the existing cellctl
operator boundary, registered as `migrated` to `tools/desk/cmd/cellctl`.
`compat-prepare` uses the shared Cobra/Viper parser and the compiled
`TestCLICompatPreparation` exercises its typed inputs and image-owned initialization.
The embedded Python domain has no argv parser or standalone entrypoint. Task 7 and
row 10 still require independent verification. This source checkpoint supplies no
actual prepared-volume bindings, deployment acceptance or final delivery merge;
the remaining /31 gates and the /17 final gate remain in place.

## Verify

Every named test must execute and emit its named PASS; a go test invocation matching no test is not evidence. The delivery inputs in row 7 come from the actual merged implementation PR that carries genuine candidate pins and closes the required acceptance, and its actual first parent, never a moving main or this authoring change. A source-checkpoint PR merged while those requirements remain held is not that delivery: the later final delivery PR must carry the remaining pins and acceptance, and provide its immutable merge SHA and first parent for row 7. Until then this brief remains blocked.


## Definition of Done

The opt-in profile runs the actual configured agents through one cellctl backend, preserves current custody and cell-op/stop controls, and passes every offline row with discriminating negative controls. Task 7 and row 10 must also be complete: the preparation CLI is migrated to the shared foundation with compiled-CLI parity tests, not left pending for the final gate. The candidate image and profile are identified for independent qualification. This brief does not establish effective cluster isolation, deployment, final human acceptance or unattended recovery support.

## Pre-mortem

| Failure mode | Caught by |
|---|---|
| Five Running shells are reported as five agents | rows 1 and 5; actual launch plus candidate image binding |
| Reconnect or same-UID restart creates a second invocation | rows 1–3; exact execution tuple and independent boot layer |
| A busy or partitioned old role is replaced on a scale acknowledgement | row 4; no termination proof means held |
| The main child exits but dispatched/background work survives | rows 3–4; complete execution group and reconciliation |
| A new backend widens custody or silently changes legacy registrations | rows 2, 5 and 6; effective live boundaries are separately qualified |
| A plausible but wrong example or consumer route passes a presence check | rows 1, 6 and 7; actual flow and immutable delivery dereference |

## Evidence

<!-- Independent verifier records source, image/profile, actual commands and limitations. Authoring is not implementation or acceptance evidence. -->

## Review

Gate: human. Confirm the actual trusted-custodian operator and boot/stop design, with lower-layer negative controls; retained compatible agents do not become a managed isolation profile. Preserve independent verification and the separate operator-authorized qualification/adoption gate.
