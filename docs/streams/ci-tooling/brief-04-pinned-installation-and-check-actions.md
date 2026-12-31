---
brief: assay:assay:ci-tooling:04
title: "Pinned installation and check actions"
why: "Repeated workflow shell steps recreate installation and result handling. Fixed-purpose pinned actions let consumers adopt one tested implementation without copying logic."
wave: 4
depends: ["ci-tooling/03"]
unblocks: ["ci-tooling/05"]
effort: "M"
gate: "human"
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
issues: []
schema: "brief-v2"
outcome: none
version: 1
id: "09f263c9-f08d-4e8b-99f9-c2557676fb9d"
authored: "2026-10-13 by architecture authoring session"
sources: ["docs/streams/ci-tooling/spec.md", "docs/proposals/non-ci-architecture/25-ci-tooling.md"]
exec-tier: "strong"
exec-tier-why: "Shared contracts, release paths and independent consumers require cross-component reasoning."
domain: "complicated"
consumers: ["ci/actions/install-tools/: follow-up ci-tooling/04", "ci/actions/claims-check/: follow-up ci-tooling/04", "ci/actions/closure-check/: follow-up ci-tooling/04", "ci/tests/actions_contract.py: follow-up ci-tooling/04", "ci/README.md: follow-up ci-tooling/04", "ci/staged-workflows/ci.yml: follow-up ci-tooling/04"]
gate-why: "This changes publication, workflow execution or private-data handling boundaries; review the concrete pins, scope and negative controls before activation."
decision-trigger: "start"
files:
    - ci/actions/install-tools/
    - ci/actions/claims-check/
    - ci/actions/closure-check/
    - ci/tests/actions_contract.py
    - ci/README.md
    - ci/staged-workflows/ci.yml
    - changelog/ci-tooling-04.md
checks:
  - id: "1"
    class: host
    tags: [flow, dereference]
    run: python3 ci/tests/actions_contract.py
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: ACTIONS PASS; actual steps reject every specified negative case
  - id: "2"
    class: host
    tags: [mutation]
    run: python3 ci/tests/actions_contract.py --mutant skip-checksum
    expect:
      - {kind: exit, op: '>=', value: "1"}
    waits: The program that this check runs has to be written first. After that the output has to show that the planted mutant is what fails.
    text: exit non-zero; the recorded mutant (install-tools with checksum verification removed) is detected before any binary runs; the red output is quoted in Evidence
  - id: "3"
    class: host
    run: statusgen --root . --consumers
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: consumer routing corroborated against the implementation diff
---

# Brief 04 — Pinned installation and check actions

## Context

files: `ci/actions/install-tools/` (planned), `ci/actions/claims-check/` (planned), `ci/actions/closure-check/` (planned), `ci/tests/actions_contract.py` (planned), `ci/README.md` (planned), `ci/staged-workflows/ci.yml` (planned), `changelog/ci-tooling-04.md` (planned)

facts:
- Source inspection: 2026-10-13; public Assay base 4696d598e. Refresh inventory and consumer pins at pickup.
- The stream spec defines the two library layers, private namespace and staged/released/adopted distinction.
- This is an authored migration obligation; the named new tests and paths are deliverables, not existing capabilities.

layering: Keep domain checks explicit-input and shared mechanisms narrow; process/provider and CI presentation adapters stay outside pure evaluators. Task and Verify below exercise the complete consumer flow.

design-fit:
  owner: CI tool family and the existing domain owners named in the spec
  contract: none — this draft proposes the packaging/check-result seam; existing S-eligibility and S-evidence-coverage remain unchanged
  retires: [duplicated adapters or obsolete paths named in this brief after consumer proof]
  weight: verbs +0, flags +0, refusals +0 intended externally; rule-text lines added for the bounded migration contract
  why-add: a source move alone cannot preserve pin, publication and workflow authority; this contract assigns the retirement proof to its owner

## Read first

- [Stream spec](spec.md) and [dependency map](README.md).
- Public Assay `docs/contracts.md` and `docs/library-first.md`; do not introduce a rival semantic owner.

## Human decision

The proposed migration changes a boundary used to run checks or keep private material local.
Approve the reviewed scope only after the implementation identifies actual versions,
consumer coverage and negative-control results. Approval does not expand credentials.

Options:
1. **Approve the qualified cutover** — retain current authority and use the tested rollback combination.
2. **Hold the cutover** — keep the supported implementation until the missing proof is supplied.

Default if no answer: none — blocks until answered.

Activation blocks until answered.

## Ground rules

- Author staged workflows only; no workflow activation, credential expansion or live infrastructure probes.
- Preserve historical Evidence and independent controls. Stop at implementation; do not assert verified/done.
- Missing publication, release or consumer evidence is could-not-check, never permission to delete source.

## Task

1. Implement the three actions specified in spec.md; keep source under ci/actions and invocation relative to github.action_path. External consumer roots are explicit inputs. Document exact action inputs, outputs, supported platforms and compatible binary/library versions.
2. Require explicit version and platform checksum, verify before execution, and refuse absent/mismatched pins without fallback. Use the existing verified installer if compatible; factor it instead of maintaining a competing implementation.
3. Keep credentials job-owned and narrowly scoped. No arbitrary command input, token minting, private PATH fallback or privileged execution of untrusted candidate code. Preserve check mode/outcome separation and escape annotation text.
4. Use synthetic local assets and a throwaway external consumer to prove the real action step flow; test checksum failure before invocation, missing files, malicious annotation content, unsupported platform and non-root checkout. Deliver the Assay self-test workflow change through the landing path in force at pickup (spec "Workflow landing owner"): a `ci/staged-workflows/ci.yml` (planned) candidate authored against the live `ci.yml` while desk-supervision/12 is not `done`, recorded in the inventory as the only staged copy of that workflow (medici-finance/assay#10207 removed the one in `tools/ci-load/activation/`); a workflow-only PR through the workflow App path after. Activation remains separate.

## Verify


## Evidence

Implementation and independent verification have not run. Append observed commands,
exit codes, outputs or hashes, date and runner here; never infer activation from staging.

## Review

Gate: human. The pre-mortem is a green local tool with a stale or unsafe consumer.
Verify row 1 is the behavior and negative-control row over the real action steps; row 2
is fail-first, proving the contract test detects a removed checksum check; row 3 covers
consumer routing. Publication adequacy and retained authority also require review.
