---
brief: assay:assay:desk-containers:29
title: Qualify the Kubernetes desk cell and operator recovery end to end
why: Only a complete five-role and recovery proof can establish that the new Kubernetes profile preserves authority, useful work and the existing efficiency gains.
wave: 14
depends: ["desk-containers/28", "desk-containers/27", "desk-containers/18", "desk-containers/20", "graph-execution/45", "graph-execution/25"]
unblocks: ["cell-api/07", "cell-api/05"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: yes}
issues: []
schema: brief-v2
version: 7
authored: 2026-10-20 by Assay architecture authoring session
sources:
  - https://github.com/medici-finance/assay/issues/3669
  - docs/proposals/non-ci-architecture/28-interactive-kubernetes-desks.md
  - freshness-checked 2026-10-20 @ d8687cab6 (fetched origin/main; code and open PRs inspected)

exec-tier: strong
exec-tier-why: Cross-process ownership, custody and recovery require design judgment.
domain: complicated
decision-trigger: spec
gate-why: Operator and workload authority cross a process boundary; the human confirms effective credential isolation, current-owner fencing and the independently witnessed profile before adoption.
id: c6a7b975-21db-462a-8c21-e4ecb28d3090
consumers:
  - "containers/k8s/: follow-up desk-containers/29"
  - "docs/cellctl.md: follow-up desk-containers/29"
  - "docs/docker.md: follow-up desk-containers/29"
  - "operator adoption: out-of-scope (separate authorized R8 cutover after qualification)"

outcome: none

files:
    - containers/k8s/qualify.sh
    - containers/k8s/testdata/qualification/
    - docs/kubernetes-desk-qualification.md
    - docs/docker.md
    - docs/cellctl.md
    - changelog/kubernetes-desk-qualification.md
checks:
  - id: "1"
    class: host
    tags: [flow, mutation]
    run: sh containers/k8s/qualify.sh --offline --suite lifecycle
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: actual operator/adapter fixture proves five roles, immutable execution identity and disconnect/restart recovery; planted duplicate-launch/old-UID acceptance fails
  - id: "2"
    class: host
    tags: [flow, mutation]
    run: sh containers/k8s/qualify.sh --offline --suite authority-recovery
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: production-code fake-API paths hold missing/unknown authority and old execution; planted ambient-target fallback, stop-on-delete assumption or direct publisher bypass fails
  - id: "3"
    class: host
    tags: [flow, mutation]
    run: sh containers/k8s/qualify.sh --offline --suite efficiency
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: matched role fixtures preserve policy/coverage, zero idle/reconnect model calls and bounded work; duplicate usage, recursive finish scan or required-read removal fails
  - id: "4"
    class: human
    tags: [flow, mutation, dereference]
    run: sh containers/k8s/qualify.sh --kubeconfig "$ASSAY_DISPOSABLE_KUBECONFIG" --context "$ASSAY_DISPOSABLE_CONTEXT" --allow-cluster-queries --suite real-profile
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: only with explicit authorization, kubeconfig/context, receipt-bound API/TLS identity and complete independent evidence; real terminal, transcript/API/node/downstream log custody (including denied readers and planted shared-log leakage), hostile containment, reschedule, partition, CNPG restore and fenced rollback satisfy operator-declared objectives. The worker-review-handoff journey records the same ready-actor, pickup and first-consumer-test observations as W1, bound to this run's role executions; the ready actor is read from the forge's ready-for-review event and must be the worker App. Missing target/evidence holds; no production or default context contact
  - id: "5"
    class: host
    tags: [flow]
    run: test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && statusgen --root . --consumers --brief desk-containers/29 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: only for the named landed delivery and its first parent; record exact corroborated/disproved/unchecked counts, 0 disproved; unchecked required consumers stay held and omitted consumers remain a review obligation
  - id: I1
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestDeskInstancesJourney$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestDeskInstancesJourney '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskInstancesJourney \('}
    text: 'Named test executes (zero matching tests is not a pass); Production-path disposable fixture traverses desired population → supervisor → fake Kubernetes → claims/capacity → instance/API status and replacement. Mutation: duplicate one review assignment, permanently omit observed draining work from the estimate or resume a paused peer makes the journey fail. Actual activation additionally requires the existing independent effective-profile proof.'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: a production-path disposable fixture goes from desired population through the supervisor, fake Kubernetes, claims and capacity to instance and API status and replacement'
      - 'Mutation, not run by this command: duplicate one review assignment, permanently omit observed draining work from the estimate, or resume a paused peer; the journey must fail'
      - Real activation also needs the existing independent effective-profile proof, which this test does not give.
  - id: W1
    class: host
    tags: [flow, mutation]
    run: sh containers/k8s/qualify.sh --offline --suite worker-review-handoff
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: The named journey exercises production entrypoints with fake providers. The fake forge records the actor of the ready-for-review event, and that actor must be the worker App, after the worker's own recheck; a ready event recorded under the reviewer App, or a worker call that presents the `review-desk` loop or a reviewer credential, makes the suite exit non-zero. A ready act by the controller or reviewer principal, a ready act by the worker with no controller request, a ready act by the worker on an unenrolled PR, an approval authored by the worker principal, an approval of an earlier head or base, or missing or stale required CI, makes the suite exit non-zero; in each of those cases the PR stays draft with its reason on the work record. A profile without the worker's recheck also exits non-zero. A profile without the operator's credential-separated record must refuse the worker caller before any credential is minted, with the PR left in draft; if that refusal is missing, the suite exits non-zero. A wrong-consumer receipt or moved review subject prevents pickup. The valid case records one pickup and the first consumer test result. Row 4 repeats this journey on the authorized profile and binds the observations to its role executions.
  - id: F1
    class: model
    target: 'Does check I1 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check I1: Mutation: duplicate one review assignment, permanently omit observed draining work from the estimate or resume a paused peer makes the journey fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F2
    class: model
    target: 'Do checks 1 and 2 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: planted duplicate-launch/old-UID acceptance fails. Check 2: planted ambient-target fallback, stop-on-delete assumption or direct publisher bypass fails. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F3
    class: model
    target: 'Does check 3 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 3: duplicate usage, recursive finish scan or required-read removal fails. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 29 — Kubernetes desk cell, efficiency and recovery qualification

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


## Context

files: `containers/k8s/qualify.sh` (planned), `containers/k8s/testdata/qualification/` (planned), `docs/kubernetes-desk-qualification.md` (planned), `docs/docker.md`, `docs/cellctl.md`, `changelog/kubernetes-desk-qualification.md` (planned).

facts: Inspected Assay main d8687cab6, 20 October 2026. /28 supplies the in-cluster
operator and /27 the CNPG database profile. Existing graph-execution/26–27 owns startup,
role policy, leases and zero-idle-model-call behavior. Existing desk-tools/37–44 owns
matched review-cost acceptance; desktools-v2/63–65 owns attribution. Successful manifest
rendering, fake streams or a running Pod do not prove effective custody or recovery.

layering: Qualification drives the actual operator, adapter, supervisor and existing domain
owners; it creates no runtime service or acceptance policy. Offline fixtures and the
operator-authorized disposable-environment witness are separate evidence classes.

design-fit:
  owner: existing runtime/profile owners; R8 owns adoption evidence and handover
  contract: existing runtime/profile contracts, not a new runtime authority
  retires: []
  weight: verbs +0, flags +0 shipped runtime, refusals +0 runtime policy, qualification-script options +2 (offline and explicit disposable target)
  why-add: Effective Kubernetes enforcement and restart behavior cannot be inferred from unit tests or manifests; extend existing conformance and R8 evidence rather than add a monitor or scheduler.

single-point-of-failure: test-only assumptions can misdescribe effective enforcement;
independent hostile-workload checks and separate role/executor fencing evidence must
exercise the lower boundary even with the upper operator CLI bypassed.

## Read first

- [Target, optimization and migration coverage](../../proposals/non-ci-architecture/28-interactive-kubernetes-desks.md).
- [Operator profile](brief-28-package-in-cluster-cellctl-and-bind-the-interactive-desk-profile.md).
- [CNPG profile and restore limits](brief-27-cnpg-kubernetes-postgres.md).
- [Runtime recovery](../../proposals/non-ci-architecture/14-storage-forge-graph.md).
- [Complete workflow-cost contract](../../desk-workflow-efficiency-spec.md).

## Human decision

Before a real-profile run, select the disposable target, explicit credential configuration,
expected server identity, authorized identities, image/profile versions, matched workload,
capacity limits and recovery objectives. Production and ambient contexts are excluded.

Options:
1. **Disposable qualification (recommended)** — authorize the identified run-owned cluster
   and synthetic forge/model fixtures, then consider a separately approved scoped cohort
   only after complete independent evidence.
2. **Remain offline** — retain fixture evidence and report effective Kubernetes execution
   as unqualified; perform no cluster contact or adoption.

Default if no answer: none — blocks until answered

## Ground rules

Implementation and ordinary checks are offline. The real-profile row is gate:human and
requires explicit operator authorization and an identified disposable cluster owned by
that run; no ambient context is used. Never probe production or trigger workflows.
Independent verification owns Evidence; no process exit or script success flips work done.

## Desk-instance scope — 25 October 2026

Read the [instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and refresh affected active claims/PRs before implementation. This is a source-pinned **adapt** handoff from public main `57196d5da`, not evidence of deployment. The Task and Verify additions below carry this owner's delta; unchanged obligations remain.

## Task

1. Deliver an offline matrix and operator-run qualification harness through the actual
   production entrypoints. Offline is the default. A network-reaching mode requires an
   explicit target and opt-in, prints that target, verifies the disposable run's ownership
   receipt, and reports unavailable/error evidence as could-not-check rather than clean.
   Require an explicit kubeconfig file and context; never use ambient KUBECONFIG/default
   files. Resolve the endpoint and TLS trust/server identity offline and compare them to
   the run-owned receipt before first network contact. Pin the expected identity on the
   authenticated connection; a substituted file, endpoint or same-named context refuses
   with zero operation calls. Fixtures must plant each mismatch.
   Missing evidence cannot satisfy the adoption gate. Pin tool/schema/image/profile versions.
2. Prove five separately interactive desk Pods/PVCs plus one operator Pod. Check terminal
   I/O/resize/detach/reconnect and operator-Pod recreation; concurrent up and changed Pod UID
   must not create a second owner or lose unpublished files. Model session continuation,
   filesystem retention, process continuation and acceptance are reported separately.
   Lifecycle /18 and inventory /20 are consumed at qualified versions; missing features hold
   rather than reimplementing their CLI logic here.
3. Verify effective credentials, service accounts, RBAC, admission and network from hostile
   workloads with upper callers bypassed. Agent Pods cannot reach operator/publisher keys,
   cluster API or privileged database identity; operator terminal capability cannot attach
   or exec into database, executor or foreign-cell workloads. For named desk Pods the
   operator is attach-only: all verbs on exec/port-forward/ephemeral-debug subresources
   (including get/create/patch/update) are denied. Attempt compatibility-desk attach as
   a negative case and reject it before exposing the terminal. Verify default-deny
   ingress/no Service or Ingress on terminals, and denial of managed-agent API, metadata,
   CNPG and direct-forge egress, with only profile-declared destinations allowed.
   Treat compatibility container logs as session transcripts. With synthetic markers,
   prove `pods/log` and attach/exec/ephemeral-debug are limited to the relevant
   key-custody principals; the managed operator and unrelated log readers must be denied.
   Trace node log files and shipping: prove namespace exclusion, or prove every collector,
   downstream store, export/backup and reader retains the same custody boundary and
   retention/access controls. Plant a broader log grant or shared-log destination and
   require rejection; unavailable collection evidence holds qualification. No real
   credential is used in a transcript. These are obligations of the existing human-gated
   real-profile row, not evidence supplied by offline render checks.
   Exercise separate publisher
   current-owner rejection. Use synthetic material, never production credentials.
4. Rehearse permission denial, API partition/lost response, supervisor and operator failure,
   Pod reschedule with possible surviving old execution, database unavailable and database
   restore. No replacement writer until confirmed execution-group stop/fencing and effect
   reconciliation. Restore starts paused under the existing out-of-database incarnation;
   stopping a terminal or receiving delete success cannot reopen admission.
5. Reuse existing startup/efficiency fixtures: cold/warm, 1x/10x retained history, five-role
   startup, idle/blocked queues and reconnect. Verify zero idle/reconnect model requests,
   no recursive history walk at admission/finish, one compatible shared preparation,
   separate role leases and unchanged required observations/independent verdicts. Report
   full launch/request/token/CPU/storage/retry/human cost and perf-v3 provenance; unavailable
   observations remain unknown. Optional collection or improvement services do not gate the
   deterministic contract; a claimed measured benefit needs their actual producer evidence.
6. Write candidate qualification artifacts and the operator runsheet for scoped R8 migration:
   inventory legacy writers/credentials, drain, reconcile, fence, switch, validate and rehearse
   rollback. Account for every consumer before credential revocation or retirement. No live
   rollout is performed by authoring or implementing this harness. Update docs with qualified
   capabilities and limits. Generic code, tests, profiles and runbooks live in Assay; source
   deployments retain private values and historical evidence only.

- **Instance amendment:** Extend independent journey qualification to two heterogeneous workers and three reviewers, approximate role work pacing across two repositories, paused-peer preservation, divide-not-duplicate reviews and overlapping replacement with busy child/unknown-effect controls. Preserve all effective credential/RBAC/network, operator restart, rollback, attribution and zero-idle-launch checks. Production adapter fixture proof and separately authorized witnessed cluster proof remain distinct.

## Qualify one brief through the two container roles

Within the existing authorized disposable run, drive one synthetic brief through the
worker and independent reviewer using their normal entrypoints. Require a draft, a
review finding, a repaired head, a fresh independent review and green required CI.
The ready transition follows graph-execution/25 §Ready transition (the maintainer's ruling on
#8598). The read-only controller asks the worker to mark the enrolled PR ready and holds no
worker credential. The worker rechecks enrollment, independent approval of the current head
against the recorded base, and required CI for that head before it acts. The reviewer owns
approval. Missing or stale evidence keeps the PR in draft, with the reason and its owner on
the board. Exercise a human merge checkpoint with the fixture forge. Record the two acting
principals, reviewed base/head, CI subject, ready actor and landing revision in the
qualification report. The ready actor is the actor the forge records on the PR's
ready-for-review event, read back from the forge after the act, never the worker's own
report of it. It must be the worker App, through `deskflip` under the worker loop as
graph-execution/25 §Ready transition specifies; a ready event recorded under the reviewer
App or any other identity fails the journey. Workers, reviewers and
the controller cannot merge the fixture PR. The qualification profile carries the operator's
credential-separated record that graph-execution/25 §Ready transition requires, alongside the
enrollment entry for the synthetic brief's repo-relative path. The journey checks both before
the worker calls `deskflip`. Without the record, `deskflip` refuses the worker caller before
minting anything. The journey asserts that refusal, then records the separated profile and
retries; the ready step is never qualified on a profile that lacks the record. The worker's
recheck is a `depends:` prerequisite of this brief. If the selected profile still lacks it, W1 and row 4 exit
non-zero and the report names the gap against graph-execution/25; the ready step is never
recorded as qualified without it.

Give the landed change one named consumer with a runnable contract test. First show its
dependency hold. After landing, bind the passing producer evidence to the landing revision,
first parent, consumer and allowed use. Show the receipt at worker pickup and run the first
consumer test against that delivery. Record dispatch and test outcome separately. A stale
receipt or a receipt for a different consumer must leave pickup held. Keep an unrelated
release qualification visibly pending throughout. Report each outcome separately so
a successful two-role handoff is reusable evidence while the five-role, recovery and
adoption obligations retain their own results. If the selected profile lacks the receipt
or pickup capability, record that gap against graph-execution/45, which owns the
receipt, its holds and the pickup recheck, and leave this journey unqualified.

## Verify

The real-profile row is deliberately a separate gate. An offline-only result is useful but
cannot complete Kubernetes adoption. Test scripts are implementation deliverables.

For the consumer row, the independent verifier obtains the actual implementation delivery
from the merged PR, records its full immutable SHA in `ASSAY_DELIVERY_SHA`, and records that
commit's actual first-parent SHA in `ASSAY_DELIVERY_BASE_SHA`. Neither value defaults to
HEAD, origin/main or this authoring PR. Both commits must be available in the verification
checkout; absent/unknown provenance fails closed. Retain exact consumer result counts and
resolve unchecked required consumers separately; zero disproofs alone is not complete flow
coverage. These inputs are future implementation-verification evidence, not claims made here.


## Pre-mortem

Fakes hide actual custody: row 4, never a claim from rows 1–3. Delete/restore creates two
writers: rows 2 and 4. Fast result skips coverage or double-counts usage: row 3. Operator
loss discards files or owns desk lifetime: rows 1 and 4. Recovery thresholds are an operator
decision before row 4, not invented acceptance numbers.

## Evidence

<!-- Independent verifier records profile/image/tool versions, target class, commands,
coverage, observations, hashes and could-not-check cases; no secrets or private targets. -->

## Review

Human gate. Runtime implementation and effective-profile evidence are both prerequisites
to adoption; private deployment values are not prerequisites to public implementation.
