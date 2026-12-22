---
brief: assay:assay:milestone-support:12
title: "Preserve milestone scope and identity in history and exports"
why: "Changing brief membership must explain a growing plan rather than rewrite the past or reset existing work history."
wave: 6
depends: ["milestone-support/07", "milestone-support/09"]
unblocks: ["milestone-support/13"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
id: add56e3a-27ae-4e62-b766-8c67ac074934
authored: 2026-10-22 by assay-worker-app[bot]
exec-tier: strong
exec-tier-why: Cross-module identity, version, evidence and compatibility behavior must agree at independent boundaries.
domain: complicated
outcome: none
gate-why: "Changes durable history and import identity interpretation; migration must not rewrite accepted history, duplicate claims or manufacture evidence."
decision-trigger: spec
design: DR-milestone-support-12
decision-issue: 8346
ruling: "https://github.com/medici-finance/assay/issues/8346#issuecomment-7751068468"
sources:
  - docs/streams/milestone-support/README.md
  - spec/milestone-v1.md
  - spec/stream-v1.md
  - spec/brief-v1.md
  - docs/library-first.md
  - "freshness-checked 2026-10-22 @ a631d47ea71b3270ab33ba08af47d3dde8c9e7d5"
consumers:
  - "statusgen/history.go: fixed-here (writer unchanged; its rows resolve through the compatibility-alias projection, and the real log is pinned as a fixed point by TestMilestoneHistoryRealLog)"
  - "statusgen/backfill.go: fixed-here (milestone records are walked on first parents at commit precision)"
  - "statusgen/briefflow.go: fixed-here (its history read goes through flowHistory, which joins each row to its brief identity; output is unchanged on the current tree, pinned by TestMilestoneHistoryRealLog)"
  - "statusgen/flow.go: fixed-here (same history read as briefflow.go)"
  - "statusgen/testdata/milestone-support/12/: fixed-here"
  - "spec/brief-flow-event-v1.md: fixed-here (sections 4.1, 9.1 and 14.3)"
  - "docs/streams/statusgen/README.md: fixed-here"
  - "docs/streams/milestone-support/brief-13-trace-and-report-a-selected-milestone-through-canonical-readers.md: follow-up milestone-support/13 (consumes this delivery; exact runtime readers enumerated at pickup)"
---

# Brief 12 — Preserve milestone scope and identity in history and exports

## Context

files: `statusgen/history.go`, `statusgen/backfill.go`, `statusgen/briefflow.go`, `statusgen/flow.go`, `statusgen/testdata/milestone-support/12/` (planned), `spec/brief-flow-event-v1.md`, `docs/streams/statusgen/README.md`, `changelog/milestone-support-12.md` (planned), `statusgen/testdata/milestone-support/12-mutations.json` (planned) — New paths and tests are planned implementation deliverables, not current artifacts.

facts:
- Source baseline: merged main `a631d47ea71b3270ab33ba08af47d3dde8c9e7d5`, inspected 22 October 2026.
- Existing reference owners: `statusgen/contexthandoff/ids.go`, `statusgen/briefv2.go` and `tools/desk/internal/deskkit/trailer.go` currently implement different legacy grammars; do not erase those boundary contracts.
- Module boundary: `statusgen` and `tools/desk` are separate Go modules. Public `statusgen/workref` and `statusgen/readercaps` are planned; neither exists at this baseline. `tools/desk/internal` is not importable by statusgen.
- Support baseline: brief schemas v1-v3 are advertised; milestone, prefixed-reference and negotiated reader-capability support is not advertised. The installed plugin or a permissive YAML parser is not evidence of support.
- Availability: `statusgen/evaluation`, `statusgen/domain`, `statusgen/contexthandoff`, `statusgen/streamview` and `loopadmin` exist; the root `workflow` store/controller module does not. Preserve its future integration obligations without inventing a working store.

layering: statusgen historian/export adapters owns this slice. Use in-process public Go library calls for shared parsing, reference resolution and capability assessment. No new binary, daemon or subprocess-RPC seam; host adapters own filesystem, transport, authentication and effects. Existing online forge reads remain behind their current authorized deskread boundary. Task and Verify exercise the actual consumer seam.

design-fit:
  owner: "statusgen historian/export adapters"
  contract: none — existing index does not yet name this exact typed record/projection; update its existing owner row in the implementation, not a second registry.
  retires: ["duplicated interpretation or implicit state inference at the named existing consumer boundary"]
  weight: "New binaries 0; new services 0; required pure API/schema/fixture changes only. Measure actual rule/flag/refusal deltas at implementation review; no current weight reduction is claimed."
  why-add: "Reuse the existing semantic owner and public module. This records a missing shared meaning; moving it into a helper process or copying another parser would add authority or drift without benefit."

single-point-of-failure: incorrect shared identity or capability interpretation; retain independent current-subject, authority and consumer checks and plant faults with the outer check bypassed where Verify names that boundary.

## Read first

- [Implementation scope and consumer census](README.md#implementation-scope).
- [Milestone contract](../../../spec/milestone-v1.md).
- [Brief contract and compatibility](../../../spec/brief-v1.md).
- [Stream contract](../../../spec/stream-v1.md).
- [Library-first direction](../../library-first.md).
- [Existing semantic owners](../../contracts.md).
- [Dependency waves and adoption holds](README.md).

## Ground rules

- Own isolated branch and draft implementation PR. Do not merge, flip status/spec/stream/PR readiness, dispatch work, cut a tag, change installed pins or contact a cluster.
- Scope approval and stream activation take effect on the maintainer's merge of PR #4182; this brief has no completion evidence. A non-implementer owns post-merge verification; never fill Evidence from authorship or a fixture expectation.
- Refresh main, active claims/PRs, module imports, source contracts and consumer inventory at pickup. Record brief/source revisions, actual public API availability, coverage/unknowns and continue/adapt/hold in the implementation handoff. No obsolete active claim is overwritten.
- Preserve existing credentials, independent human/risk gates, UUIDs, archived evidence and exact-subject meanings. No ambient-auth fallback or automatic bulk migration.
- Shared resolution and capability assessment MUST be direct library calls, not subprocess calls to statusgen, desk-tools or a new helper executable. External I/O remains in existing adapters.

## Human decision

Before changing the governed boundary, present the concrete implementation/design through the existing decision mechanism. Confirm the preserved actor, subject, revocation and effect-admission rules. Options: accept the bounded implementation; request corrections; hold. No answer supplies no approval. Do not infer this ruling from the planning request.

Default if no answer: none — blocks until answered

## Task

1. Extend historian/export/import through versioned adapters, recording source snapshot, effective membership, identity aliases and milestone acceptance references. Preserve append-only historical observations; a delivery milestone does not rename the existing brief-flow event milestone vocabulary.
2. Deduplicate mixed old/new refs by permanent identity, keep version/subject distinct, and preserve prior accepted history on scope or retirement changes. Unsupported import schemas/required semantics refuse before any write; incomplete roots/periods remain missing observations.
3. Provide historical count inputs for seven daily observations plus the preceding three seven-day period ends with explicit timezone/coverage. Count the membership existing at each observation, not today's membership projected backwards. Withdrawal/blocked work retain their distinct meaning and no fake zero samples are inserted.

## Interface and completion contract

Consume only delivered prerequisite APIs at reviewed revisions. Shared core functions accept explicit values and return typed results; they do not fetch, claim, approve, launch or mutate the environment. Unknown coverage and unsupported required semantics remain explicit. Update affected canonical docs and the per-delivery changelog. Enumerate newly discovered readers with fixed-here/follow-up/out-of-scope dispositions before changing shared values. No new stateful store, task queue or acceptance authority is introduced.

## Verify

The following named tests, fixtures and executable mutation maps are FUTURE DELIVERABLES. They are not authoring-time results. Each test must exercise the production entrypoint/API named in Task and fail under its stated wrong-but-plausible mutation. A named PASS guard prevents an absent `-run` target from appearing green. Record concrete mutation commands in this brief's declared mutation manifest; no test may prove completion by file existence alone.

| # | Class | Shell | Command | Expect |
|---|---|---|---|---|
| 1 | check:ci +flow +mutation | sh | `(cd statusgen && milestone_verify_out=$(mktemp "${TMPDIR:-/tmp}/milestone-verify.XXXXXX") && trap 'rm -f "$milestone_verify_out"' 0 && GOWORK=off go test -count=1 -v -run '^TestMilestoneHistory$' . > "$milestone_verify_out" && grep -q -- '--- PASS: TestMilestoneHistory ' "$milestone_verify_out")` | exit 0 and named PASS; same brief keeps one trajectory across aliases, scope growth changes total without erasing past acceptance; present-membership backfill fails. |
| 2 | check:ci +flow +mutation | sh | `(cd statusgen && milestone_verify_out=$(mktemp "${TMPDIR:-/tmp}/milestone-verify.XXXXXX") && trap 'rm -f "$milestone_verify_out"' 0 && GOWORK=off go test -count=1 -v -run '^TestMilestoneImportExport$' . > "$milestone_verify_out" && grep -q -- '--- PASS: TestMilestoneImportExport ' "$milestone_verify_out")` | exit 0 and named PASS; actual adapters round-trip legacy/current observations and refuse unsupported or mismatched subjects before writing; missing period is unknown, not zero. |

## Pre-mortem and dispatch check

The wrong-but-plausible delivery is the mutation named in each Verify row. Each must turn that production-path test red and the correct implementation green; do not merely inspect imports or fixture shapes. The facts, public-module visibility, derived waves, risk answers, sizing and consumers were inspected while authoring. API adequacy, completeness of the reader census and human acceptance remain review obligations. Implementation pickup rechecks them.

## Evidence

<!-- Empty by design. Independent verifier records actual commit, environment, command/exit, named test and mutation result, coverage/unknowns and evidence location. -->

### Independent fail-first verifier run — 2026-12-18, claude-opus-5-5 verifier at 796b690b4e6c

Context: run by a fresh verifier, not the implementer, from a home worktree detached at merged main 796b690b4e6ce6bf65dcea4f8cb2dc4660cb4307. `deskdispatch --check-verifier` (desk tools v1.0.104) exited 0 before any row and bound run b906cd4c1245 (attestation medici-finance/assay#9156, model claude-opus-5-5, tier strong, runtime darwin-arm64). Both rows are check:ci, so both ran in one closed admission bracket (attempt 1, 2026-12-18T15:02:57Z to 15:20:05Z): `--open-bracket` on the host with an admission module cache (sha256:3c2a7f823efd, covering the head and the fail-first base) and a history pack, one container run of `statusgen verifyrun --sandbox=container-netns --fail-first --delivering-commit 16389ef100df2b84a02dcf7f716c85ac79eb2c50 --history-pack`, then `--close-bracket` on the host. The container ran with `--network none`, `--read-only`, the home, receipt, history pack and module cache mounted read-only, an exec-enabled tmpfs for scratch, HOME and the Go build cache, GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null and `--user 501:20`, on the linux/arm64 image sha256:41fdda8a038c that the house image lock pins for verify-runner v1.0.104. `--bracket-digest` on the closed witness reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. No row was run by hand. The table below is that witness, byte for byte.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd statusgen && milestone_verify_out=$(mktemp "${TMPDIR:-/tmp}/milestone-verify.XXXXXX") && trap 'rm -f "$milestone_verify_out"' 0 && GOWORK=off go test -count=1 -v -run '^TestMilestoneHistory$' . > "$milestone_verify_out" && grep -q -- '--- PASS: TestMilestoneHistory ' "$milestone_verify_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=cab7c7a76471 red rc=1 · head=796b690b4e6c · delivering=16389ef100df |
| 2 | `(cd statusgen && milestone_verify_out=$(mktemp "${TMPDIR:-/tmp}/milestone-verify.XXXXXX") && trap 'rm -f "$milestone_verify_out"' 0 && GOWORK=off go test -count=1 -v -run '^TestMilestoneImportExport$' . > "$milestone_verify_out" && grep -q -- '--- PASS: TestMilestoneImportExport ' "$milestone_verify_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=cab7c7a76471 red rc=1 · head=796b690b4e6c · delivering=16389ef100df |
Tree-Digest: sha256:6c13ff9305e71ba7254990655c0099bff219c1e97dd3e2da68a7942b0ebb09b4
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9156 run=b906cd4c124591225efc958245bd80a38e2fdca26edaf02eabb6f51c1ad4afdf source=796b690b4e6ce6bf65dcea4f8cb2dc4660cb4307 brief=docs/streams/milestone-support/brief-12-preserve-milestone-scope-and-identity-in-history-and-exports.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b906cd4c124591225efc958245bd80a38e2fdca26edaf02eabb6f51c1ad4afdf source=796b690b4e6ce6bf65dcea4f8cb2dc4660cb4307 tree=sha256:6c13ff9305e71ba7254990655c0099bff219c1e97dd3e2da68a7942b0ebb09b4 witness=sha256:47606a125b9aade619d1a7173ef7d37ce8d333403a16ffa7099e76942bf8bbe4 opened=2026-12-18T15:03:19Z closed=2026-12-18T15:20:05Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Fail-first base: cab7c7a76471 is the first parent of the delivering merge 16389ef100df (medici-finance/assay#8978), the merge that added statusgen/milestonehistory.go, its test file, the mutation manifest and the history fixture. The risk line carries irreversible: yes, so both rows are risk-bearing and owe a fail-first witness. Both are red at base (rc=1: neither named test exists there, so the named-PASS grep fails) and pass at head, so each discriminates.

Supplemental mutation probe (no acceptance credit): the brief's declared mutation manifest (statusgen/testdata/milestone-support/12-mutations.json, runner 12-mutate.py) ran on the host from 15:21:32Z to 15:26:54Z against an exported snapshot of the admitted source in a private scratch repository outside the home, with GOPROXY=off and GOWORK=off. All four baselines passed and all 17 mutants were caught. The mutants that bear on row 1's Expect include count-ignores-point (present-membership backfill), trajectory-by-alias, accepted-scope-is-latest and history-not-first-parent, all caught by TestMilestoneHistory. Row 2's include unbound-identity-minted, unknown-period-as-zero, import-writes-before-checks, fact-id-by-spelling, unbound-subject-line-drop and nil-adapter-panics, all caught by TestMilestoneImportExport. This run is diagnostic and was not network-sandboxed. It discharges no row.

Row accounting: 2 of 2 rows pass, each with a discriminating fail-first witness. No acceptance obligation was observed to fail. The Runner cells note that this build records no read set. The verifier-host scratch logs (open, container, close and mutation output) are not landed.

Risk-bearing values (irreversible: yes). Enumerated over the delivery diff cab7c7a76471..16389ef100df in non-test statusgen code (milestonehistory.go, backfill.go, briefevent.go, briefflow.go, briefintervention.go, flow.go, milestones.go) and re-read at head 796b690b4e6c. Ranked by consequence:
- RISK-VALUE: DERIVED — `back := range []int{21, 14, 7}` (period ends) and `for back := 6; back >= 0; back--` (daily points) @ statusgen/milestonehistory.go:713 and :716. Task 3 and spec brief-flow-event-v1 §14 (line 545) require seven daily observations plus the three preceding seven-day period ends. Days 0 to 6 back are the seven dailies, and 7, 14 and 21 days back are the three preceding weekly ends. Any other literal either overlaps the daily window or leaves a gap, and the count would then misstate the history.
- RISK-VALUE: DERIVED — end of day `s.d.AddDate(0, 0, 1).Add(-time.Nanosecond)`, capped at the as-of instant, @ statusgen/milestonehistory.go:721, with the timezone refused when it is empty or "Local" @ statusgen/milestonehistory.go:695. The spec requires end-of-day points in an explicitly named IANA timezone, the last one capped at as-of. One nanosecond before the next local midnight is the last instant of that day, in that zone.
- RISK-VALUE: DERIVED — `args = append(args, "--first-parent")` @ statusgen/backfill.go:87. The DR-milestone-support-12 ruling (medici-finance/assay#8346, Q1) sets first-parent commit time on the protected default branch at commit precision. A topo-order walk would date membership by side-branch commits that never stood on main. The history-not-first-parent mutant is caught.
- RISK-VALUE: DERIVED — `membershipSemantics = "milestone-membership/v1"`, `exportSchemaV2 = "brief-flow-export/v2"` and `exportReadOperation = "brief-flow-export-read"` @ statusgen/milestonehistory.go:221 to :223. Spec brief-flow-event-v1 §9.1 names exactly these three as the export's required reader requirements. A reader that does not advertise them refuses the import before any write, so a wrong literal would refuse good imports or admit unsupported readers. These are interface labels, reversible by a version bump. They are listed because the import gate keys on them.

Gate is human, with irreversible: yes. A model does not sign this item off and the status stays where it is. The recorded design ruling on medici-finance/assay#8346 authorized the implementation draft only and does not stand in for this verification or for the human gate. No Expect clause conflicts with a decision-register rule, so the delivered Expect is judged as written.

**VERIFY: PASS** — 2 of 2 rows pass at 796b690b4e6c in the container-netns bracket, each red at base cab7c7a76471; gate:human sign-off pending.

## Review

Gate: human, derived from the declared risks. Independent review checks compatibility and consumer-flow evidence. No reviewer/worker stamp, release permission or acceptance receipt is created by this authoring change.
