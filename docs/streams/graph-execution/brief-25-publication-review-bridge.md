---
brief: assay:assay:graph-execution:25
title: Exact-candidate publication and independent review evidence bridge
why: Internal review is useful only if the published commit is the one reviewed and its evidence can cross the existing
  forge gate without granting the worker approval authority.
wave: 13
depends:
- graph-execution/24
- graph-execution/04
- graph-execution/14
- graph-execution/16
- graph-execution/31
- desk-containers/12
unblocks:
- graph-execution/18
- desk-containers/29
- agent-execution/04
- "agent-execution/08"
effort: L
gate: human
risk:
  regulatory: 'no'
  customer: 'no'
  irreversible: 'yes'
  sensitive-data: 'no'
gate-why: Can request a reviewer effect on the forge, defines the worker's ready act on an enrolled PR, and changes deskflip's caller-role and app-token checks so that, for an enrolled PR only, the worker loop is admitted and the ready flip is written under the worker App, while deskpost ready refuses the worker loop (ruling and confirmation on #8598); the owner confirms that only an independent actor's verdict on the exact current head crosses, that this caller and write-identity change is as confirmed, and that activating the publishing profile stays a recorded human decision.
issues: []
schema: brief-v2
authored: 2026-10-02 by task-workflow authoring session
sources:
- docs/streams/graph-execution/task-workflow-program.md
- freshness-checked 2026-10-02 @ 307fe16992caef53fa46c52622753dd400c7b42a
- docs/proposals/non-ci-architecture/23-runtime-contract-alignment.md — 2026-10-14 consumer amendment
exec-tier: strong
exec-tier-why: Durable state, authority and cross-component failure cases require design judgment.
domain: complicated
consumers:
- 'adopting reviewer executor: out-of-scope (owner-approved activation consumes this report-only contract)'
- 'statusgen/assuranceexperiment.go: follow-up graph-execution/18'
- 'docs/contracts.md S-review-verdict: fixed-here (enforcement-point reclassification under the amendment rule, confirmed by the maintainer at https://github.com/medici-finance/assay/issues/8598#issuecomment-7559033476 under the ruling at https://github.com/medici-finance/assay/issues/8598#issuecomment-7539909824: deskflip caller-role and app-token admit the worker loop under the worker App for an enrolled PR only, deskpost ready refuses a worker loop, new row R-enrolled-worker-ready; every other precondition of both paths is unchanged)'
- 'tools/desk/cmd/deskflip/flip.go: fixed-here (caller-role admits the worker loop on an enrolled PR, app-token writes under the worker App for that caller, and a worker caller may flip only a PR the worker App authored)'
- 'tools/desk/cmd/deskpost/ready.go: fixed-here (refuses a caller whose loop resolves to the worker role, before any token is minted)'
version: 3
id: 57b837cb-e6dd-495f-9349-8addeee220ad
files:
    - workflow/publication/
    - workflow/testdata/publication/
    - spec/workflow-publication-v1.md
    - workflow/README.md
    - docs/enforcement-model.md
    - docs/contracts.md
    - tools/desk/cmd/deskflip/flip.go
    - tools/desk/cmd/deskflip/enrolledworker_test.go
    - tools/desk/cmd/deskpost/ready.go
    - tools/desk/cmd/deskpost/ready_test.go
    - tools/desk/cmd/deskpost/main.go
    - tools/desk/cmd/deskpost/github.go
    - tools/desk/internal/deskkit/roletoken.go
    - changelog/graph-execution-25-publication-review-bridge.md
    - tools/desk/internal/deskkit/workerattestation.go
    - tools/desk/internal/deskkit/authoringstamp.go
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestPublicationExactCandidateAndReceipt$" ./... > "$routing_out" && grep -q -- "--- PASS: TestPublicationExactCandidateAndReceipt " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; export preserves exact reviewed commit; lost acknowledgment reconciles without a second write; mutation: publish the workspace head instead of the reviewed commit — the named test must fail'
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestPublicationForgedOrStaleReviewDenied$" ./... > "$routing_out" && grep -q -- "--- PASS: TestPublicationForgedOrStaleReviewDenied " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; implementer impersonation, changed policy or moved head cannot approve; mutation: skip the head comparison on the review subject — the named test must fail'
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestPublicationPartialAndReportOnly$" ./... > "$routing_out" && grep -q -- "--- PASS: TestPublicationPartialAndReportOnly " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; partial outcome holds; default report-only never emits a reviewer effect, nor a ready effect for a PR that is not enrolled; mutation: default the bridge to the publishing profile — the named test must fail'
  - id: "4"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestPublicationActivationDisabledByDefault$" ./... > "$routing_out" && grep -q -- "--- PASS: TestPublicationActivationDisabledByDefault " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; the publishing profile is disabled in the shipped default, and controller, worker or task input that tries to enable it is refused with no reviewer effect emitted; mutation: read the activation flag from the controller''s run input — the named test must fail'
  - id: "5"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestBridgeDutyContext$" ./publication/ > "$out" && grep -F -- "--- PASS: TestBridgeDutyContext " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; same responsible principal under different keys is refused; independent principals sharing an issuer remain permitted; mutation: count different Apps as independence'
  - id: "6"
    class: ci
    tags: [flow, mutation]
    run: '(cd workflow && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestContainerReviewHandoff$'' ./publication/ > "$o" && grep -F -- ''--- PASS: TestContainerReviewHandoff '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestContainerReviewHandoff \('}
    text: Named case runs. A worker repair invalidates the first review. A base move during posting holds the second. A fresh independent review with green CI yields one ready request to the worker. Stale CI, a worker-authored verdict or a replayed notification cannot yield it. Dropping the base recheck makes the case fail.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: a worker repair invalidates the first review; a base move during posting holds the second; a fresh independent review with green CI yields one ready request to the worker; stale CI, a verdict by the worker and a replayed notification cannot yield it.'
      - 'Mutation, not run by this command: drop the base recheck; the test must fail.'
      - The implementer creates TestContainerReviewHandoff under this name; it is not in the tree today.
  - id: "7"
    class: ci
    tags: [flow, mutation, dereference]
    run: '(cd workflow && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestWorkerReadyRecheck$'' ./publication/ > "$o" && grep -F -- ''--- PASS: TestWorkerReadyRecheck '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. With enrollment, independent approval of the current head against the recorded base and passing required CI for that head, a controller request yields exactly one ready act, by the worker principal. Each of these keeps the PR in draft, records a typed reason and owner on the work record and emits no ready effect: the PR is not enrolled; the approval names an earlier head or another base; the approval comes from the worker''s own principal; required CI is missing, failing or for another head; the request carries its own verdict, CI result or enrollment claim; enrollment is claimed through controller, worker or task input but absent from operator configuration; the worker receives no request; the ready gate refuses (a missing `Security-Review` line, an undeclared desk decision or a missing authoring stamp). The worker''s ready act is a call through the ready-gate port, never a direct draft-state change; here the port is a fake, and row 8 runs the real gate''s caller and identity checks. The worker''s call presents the worker loop and the worker credential only. The controller process has no worker credential binding, and a ready call through the controller''s provider is refused. Mutation: let the worker act on the request without its own recheck, act with no request, change draft state without the ready gate, call the gate with the `review-desk` loop or a reviewer credential, or bind the worker credential into the controller — the named test must fail'
  - id: "8"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestFlipEnrolledWorker$'' ./cmd/deskflip/ > "$o" && grep -F -- ''--- PASS: TestFlipEnrolledWorker '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. The test runs `deskflip`''s real `caller-role` and `app-token` checks against a fake forge and a fake credential store. The fake forge serves each attestation record as an issue with its author, trust events and stamp timeline, and the test runs `ReadWorkerAttestation` unreplaced: it never stubs `readWorkerRecordFn`, so the author and body-history cases reach `attestationAuthority` and `attestationRecordObserved`. One case asserts that enrollment and `authoring-stamp` read the record once between them (the shared `onceWorkerRecord` reader). Admitted: a worker-loop caller on an enrolled PR that the worker App authored, with every other condition met, makes one ready flip, and the fake forge records the worker App as its actor. The worker caller passes `caller-role` provisionally, `app-token` mints only the worker App credential, and enrollment is decided right after `pr-open-draft`''s read and before any write. Refused with no draft-state change and no forge write, reported under `caller-role` unless named otherwise: a worker-loop caller on an unenrolled PR; enrollment supplied only as a flag, argument or environment variable; a PR body naming an enrolled brief that its attestation record does not name; a `Worker-Attestation:` line naming a record authored by the worker App, a record whose body was edited, a record still open, or a record for another branch; a record whose branch already has a merged or closed PR; a record naming a source issue rather than a brief, or a brief path that differs from the configured entry; an unreadable record (could-not-check is a refusal); a worker caller on a profile the operator configuration does not record as credential-separated, refused before anything is minted; a controller-loop caller (`the-desk`); a worker process presenting the `review-desk` loop, at `app-token`, because its fake credential store holds no reviewer credential (the real separation is desk-containers/12 row 11); a worker-loop caller on a PR another App authored; a worker-loop caller with each other condition failing in turn (no reviewer approval at the current head, a standing change request at the same head, a missing `Security-Review` line, an undeclared desk decision, a missing authoring stamp, a model below the floor). A `review-desk` caller on an unenrolled PR flips under the reviewer App as before. Mutation: admit the worker loop without reading enrollment, take enrollment from the caller''s input, accept an attestation record whatever its author or body history, stub the record reader, read the record separately for enrollment, skip the merged-or-closed branch check, skip the single-store refusal, decide enrollment after a forge write, or keep the reviewer App as the write identity for the worker caller — the named test must fail'
  - id: "9"
    class: ci
    tags: [mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestReadyRefusesWorkerLoop$'' ./cmd/deskpost/ > "$o" && grep -F -- ''--- PASS: TestReadyRefusesWorkerLoop '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. `deskpost ready` from a session whose loop resolves to the worker role is refused before any token is minted, even when a reviewer credential is readable; a `review-desk` caller is unchanged. Mutation: drop the refusal — the named test must fail'
  - id: "10"
    class: host
    tags: [dereference]
    run: grep -qF 'R-enrolled-worker-ready' docs/contracts.md && grep -qF 'TestFlipEnrolledWorker' docs/contracts.md && grep -qF 'TestReadyRefusesWorkerLoop' docs/contracts.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: docs/contracts.md carries the new trust-boundary row, and S-review-verdict records the worker caller and its write identity as an enforcement-point change
  - id: "11"
    class: host
    tags: [flow]
    run: test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && statusgen --root . --consumers --brief graph-execution/25 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: only for the named landed delivery and its first parent; every fixed-here entry, the S-review-verdict reclassification, tools/desk/cmd/deskflip/flip.go and tools/desk/cmd/deskpost/ready.go included, is touched by the delivery and every follow-up names an existing brief; record exact corroborated/disproved/unchecked counts, 0 disproved
  - id: F1
    class: model
    target: 'Does check 6 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 6: Dropping the base recheck makes the case fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F2
    class: model
    target: 'Do checks 1, 2, 3, 4, 5, 7, 8 and 9 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: mutation: publish the workspace head instead of the reviewed commit — the named test must fail. Check 2: mutation: skip the head comparison on the review subject — the named test must fail. Check 3: mutation: default the bridge to the publishing profile — the named test must fail. Check 4: mutation: read the activation flag from the controller''s run input — the named test must fail. Check 5: mutation: count different Apps as independence. Check 7: Mutation: let the worker act on the request without its own recheck, act with no request, change draft state without the ready gate, call the gate with the `review-desk` loop or a reviewer credential, or bind the worker credential into the controller — the named test must fail. Check 8: Mutation: admit the worker loop without reading enrollment, take enrollment from the caller''s input, accept an attestation record whatever its author or body history, stub the record reader, read the record separately for enrollment, skip the merged-or-closed branch check, skip the single-store refusal, decide enrollment after a forge write, or keep the reviewer App as the write identity for the worker caller — the named test must fail. Check 9: Mutation: drop the refusal — the named test must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 25 — Exact-candidate publication and independent review evidence bridge

## Context

files: `workflow/publication/` (planned), `workflow/testdata/publication/` (planned), `spec/workflow-publication-v1.md` (planned), `workflow/README.md` (planned), `docs/enforcement-model.md`, `docs/contracts.md` (S-review-verdict, R-enrolled-worker-ready), `tools/desk/cmd/deskflip/flip.go`, `tools/desk/cmd/deskflip/enrolledworker_test.go` (planned), `tools/desk/cmd/deskpost/ready.go`, `tools/desk/cmd/deskpost/ready_test.go`, `tools/desk/cmd/deskpost/main.go` (read), `tools/desk/cmd/deskpost/github.go` (read), `tools/desk/internal/deskkit/roletoken.go` (read), `changelog/graph-execution-25-publication-review-bridge.md` (planned), `tools/desk/internal/deskkit/workerattestation.go` (read), `tools/desk/internal/deskkit/authoringstamp.go` (read).

facts: The graph instance, admission and recovery contracts are the canonical source. The workflow module is new at the inspected revision. Existing role capabilities and human merge/verification gates remain binding. All named commands/tests below are implementation deliverables, not tests already run.

single-point-of-failure: the reviewer-executor subject check (independent actor, exact current head, current policy, complete evidence) — behind it, the publishing profile ships disabled and only a recorded human decision activates it, and the forge's own review and human merge gates are unchanged.

risk-answers: `irreversible: yes`, so `gate: human`, as for 14 and 16 in this stream. The bridge ships report-only, the publishing profile ships disabled, and no live review policy, ready flip or merge is in scope, but the publishing profile can request a reviewer effect: once the bridge is implemented and verified, a human check skipped at verification cannot be recovered by a revert. Lowering the gate is a maintainer ruling, not an authoring choice.

## Read first

- [Task workflow specification](task-workflow-program.md).
- [Stream dependencies and rollout](README.md).
- [Structured input contract](work-input-amendment.md).

## Ground rules

- Work in an isolated branch; no merge, deployment or live infrastructure contact.
- Offline fixtures/fake providers only in this brief; a concrete adapter does not authorize provider calls.
- Stop at implemented; independent verification owns verified/done.
- Preserve one canonical work identity and one claim authority; no credentials in packets or results.

## Public runtime duty-provenance amendment — 2026-10-14

Consume /31's corroborated responsible/delegating principals and proof class in the existing
independent-review check; retain exact candidate, current role/capability and disabled-profile
controls. Separate common issuing infrastructure from accountable principals. Different keys
or Apps for one principal are not independent, and bot-for-human is not a human decision.
Uncorroborated stronger proof holds; no automatic one-human waiver or new signer is introduced.
Add `TestBridgeDutyContext` in the planned publication test surface (new with this brief), with permitted independent
principals sharing an issuer, refusal on overlapping delegation, and a bypass of upper validation
that leaves trusted identity selection and role-executor controls refusing caller-selected
provenance. Preserve historical Evidence and the human activation gate.

## Task

1. Publish the exact frozen candidate through an injected narrow worker effect port. Record durable intent and authoritative receipt, reconcile unknown and partial outcomes, and revalidate head/base/acceptance/policy at consequential boundaries. Never publish unrelated dirty state.
2. Default the bridge to report-only: attach inspectable provenance/finding summary and keep the normal independent forge review. A separately activated profile may ask the reviewer executor to publish a qualified independent verdict at the exact current head. That profile ships disabled. Activating it is a recorded human decision held in operator configuration outside the controller and worker domains; no controller, worker or task input can switch it. Worker/controller cannot choose reviewer identity or grant itself permission. The controller never marks ready. The worker marks a PR ready only under §Ready transition below.
3. Validate independent actor/capability, exact subject, complete evidence, current policy and required checks before requesting the reviewer effect. A moved target, stale or forged verdict, missing evidence or unsupported atomic binding requires fresh review/hold. Post-merge verification remains separate.
4. Ship the publishing profile disabled and test that controller, worker or task input cannot enable it. Use separately enforcing fake worker/reviewer providers; bypass the controller in negative tests. Exercise compound verdict partial success, lost receipt and resumed publication. Publish profile activation criteria and explicit provider limitations. No live review-policy activation, live ready flip or merge here.
5. Make the gate change in §Ready transition: `deskflip`'s `caller-role` (provisionally) and `app-token` admit the worker loop under the worker App for an enrolled PR only, on an operator-recorded credential-separated profile, with enrollment decided from the worker attestation record before any forge write, a worker caller flips only a PR the worker App authored, and `deskpost ready` refuses a worker loop. Test it through the real conditions (rows 8 and 9). In docs/contracts.md, update S-review-verdict's enforcement-points cell to name the worker caller and its write identity, and add an `R-enrolled-worker-ready` trust-boundary row naming `deskflip`'s `checkCallerRole` and `checkAppToken`, `deskpost ready`'s refusal, and the row 8 and 9 tests (row 10).

## Container worker to independent reviewer

Exercise the bridge with two separately bound role processes and synthetic forge data.
The worker publishes a draft for an enrolled brief. The reviewer reads immutable objects
for the recorded base and head, posts findings through its own executor, then reviews the
worker's repair on the new head. Re-read both revisions after posting. A changed head or
base schedules a fresh assessment and holds the prior verdict. Replay a lost posting
acknowledgement without posting twice. The read-only controller may convey a work
reference through the desk communication channel. A message alone cannot authorize an
effect. Surface the outstanding condition and its owner on the work record so the operator
can see it without reading container logs.

## Ready transition

This split follows the maintainer's ruling on #8598 (https://github.com/medici-finance/assay/issues/8598#issuecomment-7539909824).
The maintainer confirmed that the ruling covers the gate change below (https://github.com/medici-finance/assay/issues/8598#issuecomment-7559033476).

- **Enrollment.** A PR is enrolled when the brief it delivers is listed in the operator's
  workflow configuration, which is held outside the controller and worker domains. The
  configuration lists each brief by its path relative to the repository root, the same form
  as the worker attestation record's `Brief` field, and the two are compared as exact strings.
  It never lists a stream id. A record that names a source issue instead of a brief enrolls
  nothing. Controller, worker or task input cannot enroll a PR. The shipped configuration
  enrolls nothing. Adding a brief to it is an operator act, recorded like profile activation.
- **Controller.** For an enrolled PR, the read-only controller may ask the worker to mark it
  ready. It holds no worker credential and never marks ready itself. Its request carries a
  work reference only and is never evidence.
- **Worker.** The worker marks a PR ready only at the controller's request. With no request it
  makes no ready act. Before acting on the request, the worker rechecks three facts itself: the PR is
  still enrolled; an independent reviewer approved the current head against the recorded base;
  and required CI passed for that head. A moved head or base needs a fresh review. Missing or
  stale evidence keeps the PR in draft, and the worker records the reason and its owner on the
  work record so the board shows it. A verdict, CI result, digest or enrollment claim carried
  in the request is ignored.
- **Ready gate.** The worker's ready act is a `deskflip` call, one of the two ready paths that
  S-review-verdict in docs/contracts.md records. No new path changes draft state. The three
  rechecks are the worker's own conditions for calling the gate; the gate does not trust them.
  Neither path admits the worker today. `deskflip`'s first condition, `caller-role`
  (`checkCallerRole`, tools/desk/cmd/deskflip/flip.go), refuses every loop except
  `review-desk`, and its `app-token` condition (`checkAppToken`) writes under that loop's App
  role, `reviewer` (the loop-to-role table in tools/desk/internal/deskkit/roletoken.go).
  `deskpost ready` accepts any known loop (tools/desk/cmd/deskpost/main.go) but always mints
  the reviewer App's installation token (`mintInstallationToken`,
  tools/desk/cmd/deskpost/github.go), so a worker's flip there would be recorded as the
  reviewer's. This brief therefore changes the gate, for an enrolled PR only.
  `deskflip` decides in this order today: `caller-role` makes no forge call, `app-token` mints
  the write credential before the first forge read, and `pr-open-draft` makes that first read
  (`readPR`). Enrollment needs the PR and a forge-held record, so the change runs in this order:
  - **`caller-role`, provisional.** `review-desk` passes as today. `worker-desk` passes
    provisionally, and the line says enrollment is still to be decided. Every other loop is
    refused as today.
  - **`app-token`, own credential only.** For a provisional worker caller, `app-token` first
    requires the separated-credential profile: the operator configuration, outside the worker
    domain, must record that this host's worker process cannot obtain the reviewer App's
    credential. `deskflip` cannot prove that separation from inside the process and does not
    probe for it, because probing would mint the reviewer credential. The record is the
    operator's statement, qualified by desk-containers/12 row 11 and desk-containers/29. With
    no such record, which is the shipped default and the single-credential-store host, the
    worker caller is refused, reported under `caller-role`, and nothing is minted. Otherwise
    `app-token` mints only the caller's own loop role (`worker`). Every read and write for
    this caller uses the worker App credential, and the reviewer credential is never minted
    for it.
  - **Enrollment, decided right after `pr-open-draft`'s read.** The decision runs before
    `reviewer-approved`, which can re-arm the merge-hold marker thread, and so before any forge write.
    The record it reads is the dispatcher's worker pre-work attestation
    (`ReadWorkerAttestation`, tools/desk/internal/deskkit/workerattestation.go). The PR's
    `Worker-Attestation:` line names that record, and `deskflip` already reads it for
    `authoring-stamp`. It is not a dispatch claim ref under `refs/dispatch/`. The worker App
    may be able to write that namespace, and no server-side rule visible here covers it. The
    worker caller is admitted only when all of these hold:
    - the PR's author is the worker App;
    - the record validates as the reader requires today: authored by the bound dispatcher
      (desk) App, which must be a different actor from the worker App (`attestationAuthority`),
      closed, and with a complete, unedited body history (`attestationRecordObserved`);
    - the record's `Repo` and `Branch` equal the PR's repository and head branch;
    - no other PR from that branch is merged or closed (one forge read under the worker App);
    - the record's `Brief`, a repo-relative path, is listed in the operator's enrollment
      configuration.

    Enrollment never comes from a flag, an argument, an environment variable, the request, or
    a brief named in the PR title or body. The worker writes the `Worker-Attestation:` line,
    but the line only points to a record. A record the worker App authored, a record whose
    body was edited, or a record for another branch is refused. The control is the reader's
    check of the forge-recorded author and body history. Nothing visible here stops the worker
    App from opening an issue or editing one, so any doubt about the record fails closed: an
    unreadable record, a missing line, a mismatch or a could-not-check is a refusal, reported
    under `caller-role`, and the PR stays in draft.

    Enrollment binds a branch name, not a PR or its content. The record names a repo, a branch
    and a brief, and it predates the PR. A worker-App-authored PR whose head is that branch
    inherits the enrollment, including a PR from another dispatch's branch that the worker App
    pushed to. The merged-or-closed refusal above removes the re-opened-branch case, and desk
    workers never push a merged PR's branch again, so it costs a well-behaved run nothing. The
    rest of the impact is bounded: reviewer approval at the current head, the security
    verdict, green CI and every other condition still apply, so the worker can flip only what
    the review desk could flip. Enrollment confines the worker's ready act to opted-in work.
    It is not a review control.

    Enrollment and `authoring-stamp` use the same memoized read of the record. Today `flip()`
    creates `onceWorkerRecord(fg)` (tools/desk/cmd/deskflip/flip.go) just before
    `authoring-stamp`. The change creates it once, before the enrollment decision, and passes
    that reader to enrollment and to both `authoring-stamp` calls. The two
    decisions therefore cannot rest on different reads of the record.
  - For that caller, `app-token`'s worker App writes the flip and its label swap. The forge
    records the worker App as the ready actor.
  - `deskpost ready` refuses a caller whose loop resolves to the worker role, before any
    credential is minted, so the worker cannot reach the reviewer App's write path.
  - The worker never presents the `review-desk` loop and never holds the reviewer credential.
    The loop name is self-declared, so the binding control is credential separation: the
    worker's process binds no reviewer credential (desk-containers/12 row 11, now a
    `depends:` edge), and a worker that presents `review-desk` is refused at `app-token`.
    Enrollment is honoured only on a profile the operator records as credential-separated.
    On a single-store host the worker caller is refused. Enrolling a brief there would carry
    the exposure the review desk carries today, so this brief does not allow it.

  Every other `deskflip` condition applies to the worker caller unchanged, all of them,
  including `pr-open-draft`, `mergeable`, `reviewer-approved` (the reviewer App's approval at
  the current head), the standing change-request refusal at the same head
  (R-same-head-reapproval), `checks-green` with no pending check suite, `desk-decided`,
  `model-floor` (R-model-floor), `authoring-stamp`, `security-verdict` (the
  `Security-Review` line), `not-reverted` and `head-stable`. The exemptions that only
  `deskpost ready` runs (the external-prerequisite re-verification) are not available to the
  worker; a PR that needs one stays with the review desk. A refusal keeps the PR in draft with
  the gate's reason on the work record. Admitting a new caller and a new write identity
  reclassifies enforcement points of S-review-verdict, so under the amendment rule in
  docs/contracts.md this delivery records the change there, adds the
  `R-enrolled-worker-ready` row and carries a security review in the same PR (Task 5).
- **Reviewer.** The reviewer owns approval. The worker and controller never approve.
- **Merge.** The human merges. No role in this workflow can merge.

This brief builds and tests the worker's recheck with separately enforcing fake providers, and
the gate change through `deskflip`'s and `deskpost ready`'s real conditions against a fake
forge and credential store. No live forge. desk-containers/29 qualifies the same act on the selected profile.

## Interface contract

Pinned instance/attempt/subject and actor capability enter; typed state, evidence and receipts leave with the same identity. Unknown outcomes remain unknown. Consumers must refuse unsupported mandatory fields and stale generations.

## Verify


## Pre-mortem and dispatch checks

The plausible wrong implementations are the negative cases named in Verify: stale acceptance, missing durable data, or a bypass that still returns success. Each row must exercise production code and an independent expected outcome, not only serialization. Bypass the upper controller in at least one authority test. Each +mutation row names its mutation, and that mutation must turn the row's named test red. Facts, declared files, risks, consumers and sizing were re-checked against main at 307fe16992caef53fa46c52622753dd400c7b42a on 2026-10-02, after merging main; final implementation design adequacy remains review-only.

## Evidence

<!-- Independent verifier records command, exit, named result, subject/environment and date. -->

## Review

Gate: human. Confirm scope, exact-subject evidence, independent failure controls and cross-component flow. No test result changes merge authority.

## Execution-environment follow-on routing — 2026-10-16

Reciprocal unblocks only: agent-execution/04. The [execution amendment](../../proposals/non-ci-architecture/27-agent-execution-environments.md) adds a follow-on obligation over this brief's existing output. Its Task, Verify, gate, version and historical Evidence are unchanged; this note grants no delivery, reassignment or activation.
