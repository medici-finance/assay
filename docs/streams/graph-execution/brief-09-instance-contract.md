---
brief: assay:assay:graph-execution:09
title: Versioned workflow instances and shared identity
why: An approved pattern is not yet an executable contract for a particular change. Binding its subject, Cell and acceptance prevents a retry from silently using new inputs or a different permission set.
wave: 1
depends:
- graph-execution/02
unblocks:
- graph-execution/14
- graph-execution/16
- graph-execution/19
- graph-execution/28
- performance-collection/09
effort: M
gate: model
risk:
  regulatory: no
  customer: no
  irreversible: no
  sensitive-data: no
issues: []
schema: brief-v2
authored: 2026-09-19 by Codex (author-brief)
sources:
- docs/streams/graph-execution/work-input-amendment.md
- freshness-checked 2026-09-30 @ 8485778515c041fc87966902a14eb9d195492be3 (pending scope, not implementation)
- docs/streams/graph-execution/admission-assurance-spec.md
- freshness-checked 2026-09-18 @ 951ca784d100a7d201a28a34033da6709ec2ec8f
- docs/streams/graph-execution/task-workflow-program.md — execution routing amendment 2026-10-02
- freshness-checked 2026-10-02 @ 307fe16992caef53fa46c52622753dd400c7b42a
- docs/proposals/non-ci-architecture/20-amendment-manifest.md — non-CI architecture reconciliation 2026-10-13 (R1 owner row)
- freshness-checked 2026-10-13 @ a435badbd (origin/main)
exec-tier: strong
exec-tier-why: Cross-component contracts and independent failure controls must agree; the implementation requires design judgment.
domain: complicated
consumers:
- 'statusgen/experiment.go: follow-up graph-execution/05'
- 'drainloop: follow-up graph-execution/16'
- 'tools/desk: follow-up graph-execution/14'
- 'workflow/store and bindings: follow-up graph-execution/19'
- 'workflow/controller: follow-up graph-execution/21'
version: 3
id: eb0a9f7c-669d-42f6-9686-e30c661a2450
files:
    - spec/workflow-instance-v1.md
    - schemas/workflow-instance-v1.json
    - statusgen/instance.go
    - statusgen/instance_test.go
    - statusgen/main.go
    - statusgen/testdata/instances/
    - docs/lifecycle.md
    - changelog/graph-execution-09-instance-contract.md
checks:
  - id: "1"
    class: ci
    run: 'o=$(mktemp) || exit 1; trap ''rm -f "$o"'' 0; (cd workflow && GOWORK=off go test ./contract -run ''^(TestInstanceFixtures|TestInstanceCrossCellDenied|TestInstanceRoundTripIdentity|TestInstancePacketViewProvenance|TestInstancePacketChangedDependency|TestInstanceBackendRoundTrip|TestInstanceSupersession|TestInstanceUnknownCapability|TestInstanceCredentialRejected|TestInstanceSecretNotEchoed|TestInstanceParseErrNotEcho|TestInstanceParseLineOwn|TestInstanceTrustNotPromoted|TestInstanceEffectsSubset|TestInstanceMissingPattern|TestInstanceCLIJSON|TestInstanceSchemaParity|TestInstanceHumanNodeActor|TestInstanceAcceptanceUnreadable)$'' -count=1 -v) > "$o" 2>&1; s=$?; tail -n 25 "$o"; test $s -eq 0 && for t in TestInstanceFixtures TestInstanceCrossCellDenied TestInstanceRoundTripIdentity TestInstancePacketViewProvenance TestInstancePacketChangedDependency TestInstanceBackendRoundTrip TestInstanceSupersession TestInstanceUnknownCapability TestInstanceCredentialRejected TestInstanceSecretNotEchoed TestInstanceParseErrNotEcho TestInstanceParseLineOwn TestInstanceTrustNotPromoted TestInstanceEffectsSubset TestInstanceMissingPattern TestInstanceCLIJSON TestInstanceSchemaParity TestInstanceHumanNodeActor TestInstanceAcceptanceUnreadable; do grep -q -e "^--- PASS: $t " "$o" || exit 1; done'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: Every test of workflow instances runs and passes, each named in the command
  - id: "2"
    class: ci
    tags: [mutation]
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0; cd workflow || exit 1; f=contract/instance.go
      try() { GOWORK=off go test "$@" ./contract -run '^TestInstanceCrossCellDenied$' -count=1 -v > "$d/o" 2>&1; echo "rc=$? $(grep -o -E '^--- (PASS|FAIL): TestInstanceCrossCellDenied\b' "$d/o")"; }
      printf '{"Replace": {"%s": "%s"}}' "$PWD/$f" "$d/x.go" > "$d/overlay"
      plant() { test "$(grep -c -F -e "$2" "$f")" -eq 1 || { echo "$1: the line to change is not there once"; exit 1; }; python3 -c 'import sys; a=sys.argv; open(a[2],"w").write(open(a[1]).read().replace(a[3],a[4]))' "$f" "$d/x.go" "$2" "$3" || exit 1; echo "$1: $(try -overlay "$d/overlay")"; }
      echo "as it is: $(try)"
      plant 'import from another cell' 'if inst.Work.Cell != expectCell {' 'if false && inst.Work.Cell != expectCell {'
      plant 'actor from another cell' 'if n.Actor.Cell != inst.Work.Cell {' 'if false && n.Actor.Cell != inst.Work.Cell {'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'as it is: rc=0 --- PASS: TestInstanceCrossCellDenied'}
      - {kind: lines, op: contains, value: 'import from another cell: rc=1 --- FAIL: TestInstanceCrossCellDenied'}
      - {kind: lines, op: contains, value: 'actor from another cell: rc=1 --- FAIL: TestInstanceCrossCellDenied'}
    text: The named test runs and passes. With the refusal of an import from another cell taken out, or the refusal of an actor from another cell, it must fail
  - id: "3"
    class: ci
    tags: [flow]
    run: 'o=$(mktemp) || exit 1; trap ''rm -f "$o"'' 0; (cd workflow && GOWORK=off go test ./contract -run ''^(TestInstanceRoundTripIdentity)$'' -count=1 -v) > "$o" 2>&1; s=$?; tail -n 25 "$o"; test $s -eq 0 && for t in TestInstanceRoundTripIdentity; do grep -q -e "^--- PASS: $t " "$o" || exit 1; done'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: The named test TestInstanceRoundTripIdentity runs and passes
  - id: "4"
    class: ci
    tags: [flow]
    run: 'o=$(mktemp) || exit 1; trap ''rm -f "$o"'' 0; (cd workflow && GOWORK=off go test ./contract -run ''^(TestInstancePacketViewProvenance)$'' -count=1 -v) > "$o" 2>&1; s=$?; tail -n 25 "$o"; test $s -eq 0 && for t in TestInstancePacketViewProvenance; do grep -q -e "^--- PASS: $t " "$o" || exit 1; done'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; canonical instance → role view → handoff preserves revision, scope and omissions
  - id: "5"
    class: ci
    tags: [mutation]
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0; cd workflow || exit 1; f=contract/instance.go
      try() { GOWORK=off go test "$@" ./contract -run '^TestInstancePacketChangedDependency$' -count=1 -v > "$d/o" 2>&1; echo "rc=$? $(grep -o -E '^--- (PASS|FAIL): TestInstancePacketChangedDependency\b' "$d/o")"; }
      printf '{"Replace": {"%s": "%s"}}' "$PWD/$f" "$d/x.go" > "$d/overlay"
      plant() { test "$(grep -c -F -e "$2" "$f")" -eq 1 || { echo "$1: the line to change is not there once"; exit 1; }; python3 -c 'import sys; a=sys.argv; open(a[2],"w").write(open(a[1]).read().replace(a[3],a[4]))' "$f" "$d/x.go" "$2" "$3" || exit 1; echo "$1: $(try -overlay "$d/overlay")"; }
      echo "as it is: $(try)"
      plant 'stale fingerprint' 'if !ok || now != b[0].Fingerprint {' 'if !ok || now == "" {'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'as it is: rc=0 --- PASS: TestInstancePacketChangedDependency'}
      - {kind: lines, op: contains, value: 'stale fingerprint: rc=1 --- FAIL: TestInstancePacketChangedDependency'}
    text: 'named PASS; changed dependency or omitted required evidence cannot masquerade as the previous current packet; mutation: accept a stale dependency fingerprint — the named test must fail'
  - id: "6"
    class: ci
    tags: [flow, mutation]
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0; cd workflow || exit 1; f=contract/instance.go
      try() { GOWORK=off go test "$@" ./contract -run '^TestInstanceBackendRoundTrip$' -count=1 -v > "$d/o" 2>&1; echo "rc=$? $(grep -o -E '^--- (PASS|FAIL): TestInstanceBackendRoundTrip\b' "$d/o")"; }
      printf '{"Replace": {"%s": "%s"}}' "$PWD/$f" "$d/x.go" > "$d/overlay"
      plant() { test "$(grep -c -F -e "$2" "$f")" -eq 1 || { echo "$1: the line to change is not there once"; exit 1; }; python3 -c 'import sys; a=sys.argv; open(a[2],"w").write(open(a[1]).read().replace(a[3],a[4]))' "$f" "$d/x.go" "$2" "$3" || exit 1; echo "$1: $(try -overlay "$d/overlay")"; }
      echo "as it is: $(try)"
      plant 'no generation' 'Generation:    in.Assignment.Generation,' 'Generation:    0,'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'as it is: rc=0 --- PASS: TestInstanceBackendRoundTrip'}
      - {kind: lines, op: contains, value: 'no generation: rc=1 --- FAIL: TestInstanceBackendRoundTrip'}
    text: 'named PASS; export/import preserves identity, assignment and acceptance; substitution is rejected; mutation: drop the assignment generation on export — the named test must fail'
  - id: Q1
    class: model
    target: Does the scan of an exported packet refuse every form of credential that the spec forbids? A good answer lists the forms, tries each one with a made-up value and names its test.
---

# Brief 09 — Versioned workflow instances and shared identity

## Context

files: `spec/workflow-instance-v1.md` (planned), `schemas/workflow-instance-v1.json` (planned), `statusgen/instance.go` (planned), `statusgen/instance_test.go` (planned), `statusgen/main.go`, `statusgen/testdata/instances/` (planned), `docs/lifecycle.md`, `changelog/graph-execution-09-instance-contract.md` (planned)

facts: Pattern v1 explicitly excludes instantiation; keep its implemented schema intact until a compatible extension is reviewed. Canonical work IDs already exist; instance/node/attempt IDs are additional identities.

single-point-of-failure: the new contract or policy alone cannot establish safe execution — independent boundary enforcement and independently read fixture/evidence results must still reject a bypass.

## Read first

- [Admission and assurance amendment](admission-assurance-spec.md).
- [Stream specification](spec.md) and the typed prerequisites above.

## Ground rules

- Work in an isolated branch and draft PR under repository rules; no merge, deployment or live infrastructure query.
- Stop at implemented; independent verification owns verified/done.
- Existing authority and human gates remain binding. Missing prerequisite evidence is could-not-check.
- Public fixtures use example-org and synthetic data; do not copy adopter evidence.

## Work-input amendment — 2026-09-30

Implement WI-1/WI-2 in the instance schema and validator already owned here. The packet is
an exported role view of the canonical instance, never a new run record. Bind intent,
acceptance scope, source/dependency fingerprints, coverage/omissions, unresolved inputs,
artifact references, delta and next safe action. Keep runner/control/reservation references
without inventing authority. A complete diff may be large; reject silent truncation.

Add positive and negative fixtures in the declared instance testdata: same-input round trip,
changed policy outside the touched source file, omitted mandatory evidence and unknown
coverage. Raw artifacts remain accessible. Serialize result/handoff provenance using the
same IDs. Actual prompt assembly/dispatch belongs to 14; usage settlement belongs to 16.
No semantic dependency inference or provider-specific model client is in scope.

## Task workflow amendment — 2026-10-02

Extend the existing instance contract with backend-assignment/generation and runner-profile references, plus a versioned execution-state projection. IDs and acceptance remain canonical. 19 owns persisted instances and the real coverage-binding adapter; a declared instance with a missing binding cannot degrade to no-pattern behavior. Keep packet schemas provider-neutral.

Implement the named failure/flow case below in the declared test surface. This amendment does not record implementation evidence or authorize live activation.

## Non-CI architecture reconciliation — 2026-10-13

The maintainer ratified the non-CI verifier target (medici-finance/assay#2500, revision
23f655f5d); approval activates nothing. Package R1 (domain contracts and regression floor) is
owned by graph-execution/28 and graph-execution/29, which key their qualified-identity,
candidate and acceptance-binding records on the instance, node and attempt IDs this brief
defines. This brief stays the single owner of those IDs; graph-execution/28 adds no second
identity scheme. The Task and Verify sections below are unchanged by this amendment. See
`docs/proposals/non-ci-architecture/20-amendment-manifest.md`.

## Task

1. Define and validate the GEA-01 instance fields, pinned input/acceptance/policy references and supersession. Include export/import and old-reader capability refusal; no in-place rewrite of prior decisions.
2. Add statusgen instance validate --file PATH --json. Reuse pattern lint and eligibility. Instance effects must be a subset of both pattern declarations and resolved actor capabilities; an instance never mints credentials.
3. Publish fixtures for immutable identity, stale acceptance, unknown mandatory field and cross-Cell substitution. Document that human decisions are external authenticated acts, not a new human token-bearing model role.

## Interface contract

Instantiator → validator → serialized instance preserves exact references; tampering is rejected.

Every shared consumer above must be reconciled against the implementing diff. Planned commands/tests below are deliverables, not claims that they already exist. Update the declared documentation and changelog with the implementation.

## Verify



The flow row must call production contract code across the seam; isolated serializers or a hand-built expected JSON are insufficient. Negative rows must prove a distinct lower boundary where applicable, not merely repeat the upper validator.

## Evidence

<!-- Independent verifier records command, exit, key output/digest, subject revision, environment and date. No implementation or execution evidence is asserted by this authoring change. -->

Verification-Attestation: medici-finance/assay#3060 run=271faea33f2908ed7a041095db0da25487b48d49d8dca39f6fc8b71c66ea5ba2 source=7d52be61b66cb81f5ad2ab7e1d250747a6f125de brief=docs/streams/graph-execution/brief-09-instance-contract.md model=claude-opus-5-5 tier=any

### Independent verification — 2026-10-15, merged main 7d52be61b66cb81f5ad2ab7e1d250747a6f125de

The execution witness above was produced first, on the clean tree; every check:ci row in it is could-not-run because this host is darwin and has no `unshare --net`. Each Verify row was then executed by hand at the same commit, with outbound network denied by macOS sandbox-exec using the profile `(version 1)(allow default)(deny network-outbound)(allow network-outbound (remote ip "localhost:*"))`. The deny was proven inside the sandbox before the runs: curl to the Go module proxy exited 6 (host could not be resolved), a raw TCP connect to 1.1.1.1:443 failed with Operation not permitted, a loopback connect succeeded, and the same curl outside the sandbox returned HTTP 200. Environment: go1.27.2 darwin/arm64, GOWORK=off, GOPROXY=off, GOTOOLCHAIN=local, throwaway HOME, the real Go build and module caches, KUBECONFIG=/dev/null, scratch TMPDIR outside the worktree.


Mutation procedure: a bounded tracked snapshot of the attested commit (git archive) was extracted to a scratch directory outside the worktree; its baseline run of the TestInstance tests exited 0. Each mutation was one literal replacement in statusgen/instance.go taken from statusgen/instance-mutations.json (row 2: lines 728 and 811; row 5: line 1654; row 6: lines 647 and 1043), run sandboxed with `go test -count=1 -v -run '^<named test>$' .`, then the file was rewritten from git show of the attested commit, a diff against the attested file came back empty, and the named test re-ran green. The worktree itself was never mutated.

Task 2 CLI cross-check (supplementary, same sandbox): a scratch build of statusgen at this commit ran `instance validate --file <fixture> --root testdata/instances/root --json` from the statusgen directory. valid.yaml exit 0 checked-clean, eligibility verdict eligible; cross-cell.yaml exit 1 instance-cross-cell; capability-minted.yaml exit 1 instance-capability-minted; stale-acceptance.yaml exit 1 instance-acceptance-stale; unknown-mandatory-field.yaml exit 2 could-not-check instance-unsupported-capability (requires settlement@1, refused rather than ignored).

Review-section items: credential exclusion is covered by TestInstanceCredentialRejected and TestInstanceSecretNotEchoed, and reporter-label trust provenance by TestInstanceTrustNotPromoted; all three PASS inside row 1. The schema copy embedded in statusgen is byte-identical to the top-level schemas copy (cmp exit 0).

Risk metadata: gate model; regulatory, customer, irreversible and sensitive-data all no. Enumerated over the literals in statusgen/instance.go and the workflow-instance-v1 schema introduced by the delivering change; ranked by what a wrong value would let through.

- RISK-VALUE: DERIVED — assignment.generation minimum = 1 @ statusgen/schemas/workflow-instance-v1.json:109 (execution-state generation minimum = 1 @ :120) — a Go int zero value is 0, so a floor of 1 makes a dropped or unset generation a schema refusal instead of a silently valid assignment; row 6's drop-generation mutation is refused at exactly this bound.
- RISK-VALUE: DERIVED — seal and contract digest form = "sha256:" + 64 lowercase hex @ statusgen/instance.go:583 and statusgen/schemas/workflow-instance-v1.json:17 — SHA-256 hex output is 32 bytes, 64 hex characters; collision resistance is what makes tamper-after-export detectable, and the pattern rejects a truncated digest.
- RISK-VALUE: DERIVED — instanceReaderCapabilities = {packet-view@1, assignment@1, execution-state@1} @ statusgen/instance.go:120-124 — identical to instanceWriterRequires @ statusgen/instance.go:129, so this reader accepts exactly what this writer declares and refuses any other required capability (old-reader refusal, Task 1).
- RISK-VALUE: DERIVED — instanceProjectionVersions = {1: true} @ statusgen/instance.go:133 — v1 of the contract defines one execution-state projection; any other version is refused, never read as optional.
- RISK-VALUE: DERIVED — acceptance.ref commit = 40 hex @ statusgen/schemas/workflow-instance-v1.json:80 (policy.revision @ :90) — a full SHA-1 git object id; an abbreviated or branch-name ref is refused, which is what pins acceptance immutably. A SHA-256 object-format repository (64 hex) would be refused, which fails closed.
- RISK-VALUE: DERIVED — AWS access key shape AKIA[0-9A-Z]{16} @ statusgen/instance.go:450 — AWS access key IDs are 20 characters, AKIA plus 16.
- RISK-VALUE: NAMED, NOT DERIVED — credential minimum lengths {20,} for gh*_, github_pat_, glpat-, sk- @ statusgen/instance.go:447-449,451, {10,} for xox* @ :452, {8,} for bearer/basic @ :454 — heuristic floors not tied to a published format specification in this repository; too high a floor would let a short token through the scan. Defense-in-depth only (an instance carries references, never material), so ranked below the identity bounds.
- RISK-VALUE: NAMED, NOT DERIVED — instance id length {2,62} after "inst-" plus one leading character @ statusgen/schemas/workflow-instance-v1.json:36 — no stated derivation; a reversible naming bound.
- Exit codes 0/1/2 @ statusgen/instance.go:81-84 follow the three-state checked-clean / checked-failed / could-not-check convention; reversible, no derivation needed.

Verification-Attestation: medici-finance/assay#3060 run=271faea33f2908ed7a041095db0da25487b48d49d8dca39f6fc8b71c66ea5ba2 source=7d52be61b66cb81f5ad2ab7e1d250747a6f125de brief=docs/streams/graph-execution/brief-09-instance-contract.md model=claude-opus-5-5 tier=any

**VERIFY: PASS** — 6/6 rows exit 0 by hand under a proven network-off sandbox at 7d52be61b66c; mutations for rows 2, 5 and 6 each turn the named test red and restore green; the statusgen verifyrun witness rows are could-not-run on this darwin host (no `unshare --net`), so a Linux re-run would be needed for a green witness.

### Independent verification — 2026-10-18, merged main 6dfb616ef5463fa886e89ab7b07803d30006c58a

Fresh non-implementer pass at this commit. The instance surface (statusgen instance.go, instance_test.go, instance-mutations.json, the embedded and top-level workflow-instance-v1 schemas, and the instance testdata) is byte-unchanged since the 2026-10-15 pass at 7d52be61b66c (git diff empty for those paths); every row was nonetheless re-executed here. Host is darwin (no `unshare --net`), so each Verify row's exact command ran by hand under macOS sandbox-exec with outbound network denied, profile `(version 1)(allow default)(deny network-outbound)(allow network-outbound (remote ip "localhost:*"))`. Deny proven before the runs: curl to the Go module proxy inside the sandbox exited 6 (could not resolve host), a raw TCP connect to 1.1.1.1:443 inside exited 1, the same curl outside returned HTTP 200. Environment: go1.27.2 darwin/arm64, GOWORK=off, GOPROXY=off, GOTOOLCHAIN=local, throwaway HOME, real Go build and module caches, KUBECONFIG=/dev/null, scratch TMPDIR outside the worktree.


Mutation procedure: a git-archive snapshot of 6dfb616ef546 was extracted to scratch outside the worktree; baseline TestInstance exit 0. All 25 entries of statusgen/instance-mutations.json (control plus 24) were applied one at a time as an exact single-occurrence replacement in statusgen/instance.go, run sandboxed against the row's named test (rows 2, 5, 6) or the TestInstance set (others), then restored. 25/25 killed (exit 1); one row-4 entry (attempt omissions dropped) is killed by a compile error ("declared and not used: cur") rather than a behavioural assertion. After restoration the file is byte-identical to the attested commit and TestInstance re-ran exit 0. The worktree was never mutated.

Review-section items: credential exclusion (TestInstanceCredentialRejected, TestInstanceSecretNotEchoed) and reporter-label trust provenance (TestInstanceTrustNotPromoted) PASS inside row 1, and the credential-scan, redaction and reporter-disposition mutations each turn them red. The schema embedded in statusgen is byte-identical to the top-level schemas copy (cmp exit 0).

Risk metadata: gate model; regulatory, customer, irreversible, sensitive-data all no. Enumerated over the literals in statusgen/instance.go and the workflow-instance-v1 schema introduced by the delivering change (2a371f4246ab); line numbers re-read at 6dfb616ef546.

- RISK-VALUE: DERIVED — assignment.generation minimum = 1 @ statusgen/schemas/workflow-instance-v1.json:109 (execution-state generation minimum = 1 @ :120) — Go's int zero value is 0, so a floor of 1 makes a dropped or unset generation a schema refusal rather than a silently valid assignment; the drop-generation mutation is refused at exactly this bound.
- RISK-VALUE: DERIVED — seal / contract digest = "sha256:" + 64 lowercase hex @ statusgen/instance.go:583 and statusgen/schemas/workflow-instance-v1.json:17 — SHA-256 output is 32 bytes = 64 hex characters; the anchored pattern rejects a truncated digest, and collision resistance is what makes tamper-after-export detectable (control mutation proves the check is live).
- RISK-VALUE: DERIVED — instanceReaderCapabilities = {packet-view@1, assignment@1, execution-state@1} @ statusgen/instance.go:120-124 — identical to instanceWriterRequires @ statusgen/instance.go:129, so this reader accepts exactly what this writer declares and refuses any other required capability (old-reader refusal, Task 1).
- RISK-VALUE: DERIVED — instanceProjectionVersions = {1: true} @ statusgen/instance.go:133 — v1 of the contract defines one execution-state projection; any other version is refused, never read as optional.
- RISK-VALUE: DERIVED — acceptance.ref / policy.revision commit = 40 hex @ statusgen/schemas/workflow-instance-v1.json:80 and :90 — a full SHA-1 git object id; abbreviated or branch-name refs are refused, which pins acceptance immutably; a SHA-256 object-format repo (64 hex) would be refused, which fails closed.
- RISK-VALUE: DERIVED — AWS access key shape AKIA[0-9A-Z]{16} @ statusgen/instance.go:450 — AWS access key IDs are 20 characters, AKIA plus 16.
- RISK-VALUE: NAMED, NOT DERIVED — credential minimum lengths {20,} for gh*_, github_pat_, glpat-, sk- @ statusgen/instance.go:447-449,451; {10,} for xox* @ :452; {8,} for bearer/basic @ :454 — heuristic floors not tied to a published format spec in this repo; too high a floor would let a short token through. Defense-in-depth only (an instance carries references, never material).
- RISK-VALUE: NAMED, NOT DERIVED — instance id length {2,62} after "inst-" plus one leading character @ statusgen/schemas/workflow-instance-v1.json:36 — no stated derivation; a reversible naming bound.
- Exit codes 0/1/2 @ statusgen/instance.go:81-84 follow the three-state checked-clean / checked-failed / could-not-check convention; reversible, no derivation needed.

Verification-Attestation: medici-finance/assay#3397 run=c42bf48f63319dfa5619ccb6dccf96181306bc4aec8c09f430fd27a6b3500186 source=6dfb616ef5463fa886e89ab7b07803d30006c58a brief=docs/streams/graph-execution/brief-09-instance-contract.md model=claude-opus-5-5 tier=strong

**VERIFY: PASS** — 6/6 rows exit 0 by hand under a proven network-off sandbox at 6dfb616ef546; 25/25 declared mutations killed (rows 2, 5, 6 each turn their named test red); no unshare --net on this darwin host, so a statusgen verifyrun witness would read could-not-run here.

### Execution witness — 2026-10-19, merged main 4b15482af5c6c71b9312ca7df0f23b219de3f840

The table below is a statusgen verifyrun execution witness, run non-dry at merged main 4b15482af5c6c71b9312ca7df0f23b219de3f840 under the driver's 2026-10-19 interim-runner ruling (recorded on the private house tracker). The runner is a local Linux docker container started with --network none, using verifyrun --sandbox container-netns under the container engine's default seccomp profile, with GOPROXY=off and GOTOOLCHAIN=local, and statusgen built from this tree inside the container. Admission is the dispatcher attestation medici-finance/assay#3495 (run a5ecfd327e52, source 4b15482af5c6, tier strong). verifyrun exited 0; its check reads 6 pass, 0 fail, 0 could-not-run or missing of 6 Verify rows.


The substance of this verification is the by-hand Evidence block above dated 2026-10-18 at merged main 6dfb616ef5463fa886e89ab7b07803d30006c58a (6/6 rows exit 0 under a proven network-off sandbox, 25/25 declared mutations killed, risk-bearing values enumerated); the instance surface (statusgen instance.go, instance_test.go, instance-mutations.json, both workflow-instance-v1 schema copies and the instance testdata) has an empty git diff between that commit and 4b15482af5c6, and this witness adds only the Linux network-off execution of each row.

Verification-Attestation: medici-finance/assay#3495 run=a5ecfd327e5254f8189babb2058ea427e83c1c4b615d21883e3d1435498f9cc5 source=4b15482af5c6c71b9312ca7df0f23b219de3f840 brief=docs/streams/graph-execution/brief-09-instance-contract.md model=claude-opus-5-5 tier=strong

**VERIFY: PASS** — all 6 Verify rows pass in the container-netns execution witness at 4b15482af5c6 (verifyrun rc 0, check 6 pass 0 fail), which closes the environment hold on the 2026-10-18 by-hand PASS.

### Execution witness (receipt-bearing re-pass) — 2026-10-20, merged main 742839555dcd1731139b15a295cf78cdbad9dc91

The table below is a statusgen verifyrun execution witness, run non-dry at merged main 742839555dcd1731139b15a295cf78cdbad9dc91 under the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). The runner is a local Linux docker container, image assay-verify:go1.27 (id sha256:955fd6c46c93, built from golang:1.27.2-trixie, git 2.47), started with --network none, using verifyrun --sandbox container-netns under the container engine's default seccomp profile, with GOPROXY=off and GOTOOLCHAIN=local, and statusgen built from this tree inside the container. Admission is the dispatcher attestation medici-finance/assay#3647 (run c60085ef6d0e, source 742839555dcd, tier strong). verifyrun exited 0; its check reads 6 pass, 0 fail, 0 could-not-run or missing of 6 Verify rows. The latest prior Evidence on main is the 2026-10-19 execution witness above at 4b15482af5c6, landed by medici-finance/assay#3505; this re-pass exists to carry an outcome receipt at the current source.


The substance of this verification is the by-hand Evidence block above dated 2026-10-18 at merged main 6dfb616ef5463fa886e89ab7b07803d30006c58a (6/6 rows exit 0 under a proven network-off sandbox, 25/25 declared mutations killed, risk-bearing values enumerated); the instance surface (statusgen instance.go, instance_test.go, instance-mutations.json, both workflow-instance-v1 schema copies and the instance testdata) has an empty git diff between that commit and 742839555dcd, and this witness adds only the Linux network-off execution of each row at the current source.

Verification-Attestation: medici-finance/assay#3647 run=c60085ef6d0e950e7b23d4a66d1ae02433bff47f68845db059bfb7a05a04df4e source=742839555dcd1731139b15a295cf78cdbad9dc91 brief=docs/streams/graph-execution/brief-09-instance-contract.md model=claude-opus-5-5 tier=strong

**VERIFY: PASS** — all 6 Verify rows pass in the container-netns execution witness at 742839555dcd (verifyrun rc 0, check 6 pass 0 fail), on an instance surface byte-unchanged since the 2026-10-18 by-hand PASS.

### Execution witness (batch re-witness) — 2026-11-02, merged main 2c6c21336a606e64df057294f21177f16db7b9f8

Fresh non-implementer re-witness of the whole Verify table at the pinned main commit 2c6c21336a60, under the driver's one-time batch re-witness ruling (medici-finance/assay#2026). The table below is a statusgen verifyrun v1.0.69 execution witness from a closed admission bracket: open-bracket on the darwin host, then a container started with --network none on the native arm64 runner image (digest below) as non-root uid 501, using verifyrun --sandbox=container-netns with GOPROXY=off and GOTOOLCHAIN=local and the home mounted read-only, then close-bracket on the host. bracket-digest reports verdict=match. Admission is the dispatcher attestation medici-finance/assay#5265 (run b455d4c547f9, source 2c6c21336a60, tier strong). All 6 rows exit 0.

Tree-Digest: sha256:ddf14768e4b78f02e94f6fae4c310c08dc06e0a8db50a2fb68244111759cd68c
Container-Image: sha256:097db7d3e20415bc7a2c524250e2ad89158ed93a31a7d8cd861e6cd38fc3b3b4
Verification-Attestation: medici-finance/assay#5265 run=b455d4c547f99b1fc5445a497e40f098d1daa75c6778a60007f29ade755b42c8 source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/graph-execution/brief-09-instance-contract.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b455d4c547f99b1fc5445a497e40f098d1daa75c6778a60007f29ade755b42c8 source=2c6c21336a606e64df057294f21177f16db7b9f8 tree=sha256:ddf14768e4b78f02e94f6fae4c310c08dc06e0a8db50a2fb68244111759cd68c witness=sha256:227319f7f348e566db969b0cf253a8945e1d7a401e746aede1a557090d2b991b opened=2026-11-02T01:43:28Z closed=2026-11-02T01:43:52Z before=receipt after=check-verifier

Mutation obligations (rows 2, 5, 6), discharged fresh at this commit because the instance surface changed after the last by-hand mutation pass (b4db4b412, human decision floor). A git-archive snapshot of 2c6c21336a60 was extracted to desk scratch outside the home, and the run used macOS sandbox-exec with outbound network denied (a curl to the Go module proxy inside it exited 6, could not resolve host), GOPROXY=off, GOTOOLCHAIN=local, go1.27.2 darwin/arm64. The baseline TestInstance set exited 0. Each of the 27 entries in statusgen instance-mutations.json (the control plus 26) was applied as an exact single-occurrence replacement in statusgen instance.go and run against the row's named test (rows 2, 5 and 6) or the TestInstance set (all other entries), then restored. 27 of 27 were killed (exit 1). Row 2: import Cell check disabled gives "import into example-cell-b: err nil, want a instance-cross-cell refusal"; node-actor Cell check disabled gives "cross-cell actor: state checked-clean findings [], want checked-failed [instance-cross-cell]". Row 5: accepting a stale dependency fingerprint gives "changed-policy.json: acceptance err nil, want a refusal containing dependencies moved", and the trimmed-dependency entry also exits 1. Row 6: exporting generation 0 exits 1, and a same-generation backend change gives "same-generation backend change: [], want [instance-assignment-substituted]". One row-4 entry (attempt omissions dropped) is killed by a compile error ("declared and not used: cur"), not by an assertion. After restoration TestInstance exited 0 again. The home was never mutated.

Supplemental host observation, no acceptance credit: rows 1 to 3 re-run visibly in the same snapshot and sandbox. Row 1 gave 18 TestInstance PASS lines, and the owning package line reads "ok github.com/medici-finance/assay/statusgen" with no [no tests to run]; only sibling packages (briefdoc, contexthandoff and others) report [no tests to run]. Rows 2 and 3 each gave their named PASS with the same owning-package line.

Risk metadata: gate model; regulatory, customer, irreversible and sensitive-data all no, so the fail-safe trigger does not fire. The top literal was still re-read at this commit: RISK-VALUE: DERIVED — assignment.generation minimum = 1 @ statusgen/schemas/workflow-instance-v1.json:109 (execution-state generation minimum = 1 @ :120) — Go's int zero value is 0, so a floor of 1 turns a dropped or unset generation into a schema refusal; the row-6 drop-generation mutation is refused at exactly this bound. The embedded and top-level workflow-instance-v1 schemas are byte-identical (cmp exit 0).

**VERIFY: PASS** — 6 of 6 rows pass in the closed container-netns admission bracket at 2c6c21336a60 (bracket-digest match); 27 of 27 instance mutations killed.


## Review

Review the packet fixtures for credential exclusion and trust provenance: a synthetic secret
must be rejected or replaced with an authorized reference, and a reporter-supplied trust
label must not become an authoritative disposition through export/import.

Gate: model. Confirm scope, consumer routing, negative-path independence and exact-subject evidence; a confidence score cannot enlarge permission.
