---
brief: assay:assay:agent-execution:12
title: Evaluate Agent Host Protocol for Cockpit and Cell API session access
why: "Determine which session mechanics a compatible host can supply before building more conversation and reconnect logic."
wave: 1
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: "no", customer: "no", irreversible: "no", sensitive-data: "no"}
issues: []
schema: brief-v2
version: 1
id: 67a8eedf-e2e5-4cb5-9b25-06eddc9ad3e3
authored: 2026-12-18 by execution research
sources:
- docs/proposals/non-ci-architecture/11-target-architecture.md
- docs/proposals/non-ci-architecture/12-future-state-model.md
- docs/proposals/non-ci-architecture/21-cell-operator-surface.md
- docs/proposals/non-ci-architecture/27-agent-execution-environments.md
- docs/streams/cell-api/brief-04-move-thin-cli-mcp-and-cockpit-clients-onto-the-public-api.md
- "freshness-checked 2026-12-18 @ 796b690b4e (origin/main)"
- https://microsoft.github.io/agent-host-protocol/specification/overview
- https://microsoft.github.io/agent-host-protocol/specification/lifecycle
exec-tier: strong
exec-tier-why: Compare identity, replay and authority across host, service and client boundaries.
domain: complicated
outcome: none
consumers:
- "docs/reports/agent-execution/ahp.md: follow-up agent-execution/12 (decision and replacement inventory)"
- "loopadmin/experiments/ahp/: follow-up agent-execution/12 (offline comparator with synthetic testdata)"
- "agent-execution/03-05 and /10-11: out-of-scope (profile, recovery, projection and runner evaluations unchanged)"
- "cell-api/01-04 and /07: out-of-scope (contract, service, authorization, thin clients and retirement remain independent)"
- "deskd/internal/terminal, deskd/internal/serve and cockpit: out-of-scope (comparison subjects only)"
files:
    - docs/reports/agent-execution/ahp.md
    - loopadmin/experiments/ahp/
    - changelog/agent-execution-12.md
checks:
  - id: "1"
    class: ci
    run: 'test -s docs/reports/agent-execution/ahp.md && echo "replacement rows: $(grep -cE ''^\| [1-6] \| '' docs/reports/agent-execution/ahp.md)" && git diff --check && git diff --check "$ASSAY_DELIVERY_BASE_SHA" "$ASSAY_DELIVERY_SHA" && echo "diff check: clean"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'replacement rows: 6'}
      - {kind: lines, op: contains, value: 'diff check: clean'}
    text: Report present, clean diff. Review all six rows against sources and callers.
    unmatched:
      - 'The review of all six rows against the sources and callers: a reader does it.'
  - id: "2"
    class: ci
    tags: [flow, dereference]
    run: '(ahp_out=$(mktemp) && trap ''rm -f "$ahp_out"'' 0 && GOPROXY=off go -C loopadmin test -count=1 -v ./experiments/ahp -run ''^TestViewerRecovery$'' > "$ahp_out" 2>&1 && grep -E -e ''^--- PASS: TestViewerRecovery '' -e ''pending call id: '' -e ''kind=snapshot '' "$ahp_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestViewerRecovery \('}
      - {kind: stdout, op: regex, value: '(?m)pending call id: ahp=\[call-7\] terminal=none\b'}
      - {kind: stdout, op: regex, value: '(?m)kind=snapshot .*complete=false gaps=\[\{'}
    text: Resolve the pending call ID against the original fixture. Two viewers converge on one pending call, duplicate ignored, missing history visible.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the pending call ID is resolved against the original fixture, the two viewers converge on it, and a duplicate is ignored.'
  - id: "3"
    class: ci
    tags: [flow]
    run: '(ahp_out=$(mktemp) && trap ''rm -f "$ahp_out"'' 0 && GOPROXY=off go -C loopadmin test -count=1 -v ./experiments/ahp -run ''^TestSessionBinding$'' > "$ahp_out" 2>&1 && grep -E -e ''^--- PASS: TestSessionBinding '' -e ''stale=[0-9]* revoked='' "$ahp_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestSessionBinding \('}
      - {kind: stdout, op: regex, value: '(?m)stale=0 revoked=0 naive-control=1 positive-control=1 writes$'}
    text: Replacement rejects stale request, revocation stops disclosure, fake executor counts zero writes.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: that the replaced session is what makes the request stale, and that the revocation also stops disclosure.'
  - id: "4"
    class: ci
    tags: [flow, mutation]
    run: '(ahp_out=$(mktemp) && trap ''rm -f "$ahp_out"'' 0 && GOPROXY=off go -C loopadmin test -count=1 -v ./experiments/ahp -run ''^TestFallback$'' > "$ahp_out" 2>&1 && grep -E -e ''^--- PASS: TestFallback '' -e ''conversation=.*terminal='' "$ahp_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestFallback \('}
      - {kind: stdout, op: regex, value: '(?m)unsupported-version +conversation=none +terminal=deskd\b'}
      - {kind: stdout, op: regex, value: '(?m)no-ahp-terminal-channel +conversation=ahp +terminal=deskd\b'}
      - {kind: stdout, op: regex, value: '(?m)non-pty-desk +conversation=ahp +terminal=absent terminal: unsupported$'}
      - {kind: stdout, op: regex, value: '(?m)terminal-unauthorized +conversation=ahp +terminal=absent terminal: not authorized$'}
    text: Authorized terminal access survives unsupported hosts. No fictional PTY. Reject deliberately false complete-history and stale-identity results.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the deliberately false complete-history and stale-identity results are rejected.'
  - id: "5"
    class: ci
    run: 'o=$(mktemp) && trap ''rm -f "$o"'' 0 && { GOPROXY=off go -C deskd test -count=1 ./internal/terminal ./internal/serve > "$o" 2>&1; c=$?; cat "$o"; if [ "$c" != 0 ] && ! grep -q -e ''^--- FAIL'' "$o" && grep -q -e ''module lookup disabled by GOPROXY=off'' -e ''read-only file system'' "$o"; then echo "could-not-check: the module cache lacks a module that deskd needs"; exit 3; fi; exit "$c"; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+\S+/deskd/internal/terminal\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+\S+/deskd/internal/serve\s'}
      - {kind: exit, op: unknown, value: "3"}
    text: Existing baseline passes unchanged.
    unmatched:
      - 'That the baseline tests themselves were not edited: the reviewer reads the diff.'
  - id: "6"
    class: ci
    run: statusgen --root . --consumers --brief assay:assay:agent-execution:12 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: Exit zero with verifyrun --fail-first --delivering-commit, corroborating delivery paths.
    unmatched:
      - The entries that the report leaves unchecked stay with the reviewer; the report proves only that the delivery touches the named paths.
---

# Brief 12 — Which parts of session access can AHP replace?

## Context

A reviewer leaves a desk open on a laptop. A second viewer follows the same tool call.
The laptop reconnects after the host has discarded its replay buffer. Can both viewers
identify the pending request, tell what they missed and avoid acting on a replacement desk?

files: `docs/reports/agent-execution/ahp.md` (planned), `loopadmin/experiments/ahp/` (planned), `changelog/agent-execution-12.md` (planned)

single-point-of-failure: mistaking a current snapshot for complete history or permission to continue. Verify 2–4 test these claims separately.

layering: compare a read-only Agent Host Protocol (AHP) subscriber behind deskd with the existing terminal path. Use existing Go module conventions.

design-fit:
  owner: agent-execution evaluates host capabilities, R7 owns operator access
  contract: none — consume existing contracts unchanged
  retires: []
  weight: "production verbs +0, flags +0, routes +0, one offline experiment and report"
  why-add: identify responsibilities that could disappear

## Read first

Read the listed architecture sources, [Cell API](../cell-api/README.md), the
[runner contract](../../../spec/loop-admin-runner-v1.md) and [upstream implementation](https://github.com/microsoft/agent-host-protocol).
Start with specification 1.1.0. Pin revisions and distinguish optional channels from SDK support.

## Task

1. Trace one terminal observation from source to consumer and one hypothetical conversation.
   Refresh every row below with symbols or brief references, tests, remaining callers and
   owners. Distinguish code present, routes mounted, planned clients and deployment evidence.
2. Compare the terminal baseline and a minimal subscriber against independent expected
   observations. Use pinned public examples or a local SDK. Distinguish fixtures from
   executed interoperability. Classify VS Code, Copilot, Claude Code, Codex and Pi separately
   by client/host role and native, bridged, terminal-only or unknown support.
3. Start two viewers at different offsets. Disconnect one, duplicate a delivery, exhaust
   replay, drop telemetry and replace the desk under the same name. Include revoked access,
   an unsupported version, absent terminal channel and non-PTY output. Repeat with AHP off.
   Compare state, visible gaps, bytes/events to recover and independently counted effects.
4. Compare terminal only, optional subscriber and exposing Assay as a host to external
   clients. Evaluate the last on paper only. Report dependencies, maintenance costs,
   affected briefs, tests, rollback and the smallest next change for each viable option.

## Replacement hypotheses

| Baseline | What a qualified host might replace or avoid | What remains |
|---|---|---|
| Existing deskd stream, `deskd/internal/serve/v1_terminal.go`, `deskd/internal/terminal/ring.go` and `deskd/internal/terminal/follow.go` | Use snapshots and ordered actions for conversation replay. Avoid another scrollback buffer for turns. | Byte offsets, raw terminal replay and resync. Prove byte parity before dropping any ring. |
| Existing registry, attach and state under `deskd/internal/terminal` | Host discovery and subscriptions could supply session lists and activity. | Desk membership, driver attachment, replacement, capacity and liveness. |
| Existing `v1_terminal_actions.go`, `send.go`, `sessions.go` | Compare typed turns and session create/dispose with terminal text entry and custom session plumbing. | Check arbitrary keystrokes, atomic wait-then-send, identity, audit and process lifetime independently. |
| Hypothetical Cockpit conversation view across operator UI surfaces. Cockpit's planned scope in cell-api/04 is the read, status and reconnect client; the briefs read for this study did not plan this view as of 2026-12-18. | Use turns, tool events and pending prompts instead of terminal parsing and bespoke multi-viewer chat synchronization. Report it as a possible new operator capability unless Task 1 finds a brief that plans it. | Shell, selection, rendering, terminal fallback and operator content outside the session. |
| Cell API /01–04 service and thin clients | Reuse negotiation, reducers and reconnect for host state. Test whether a separate session event format or cursor can be omitted. | Generated client, cell-wide SSE and resync, CLI/MCP parity, filtering and mounted authorization. Charge translation and duplicate replay to AHP. |
| Agent execution /04–05 and /10–11 | Reuse observations of tool activity and waiting. | Runner recovery, writer fencing, effects, handoff, evidence and acceptance. |

Count existing work as removable only when the replacement meets original obligations
and the last caller can migrate under cell-api/07. Count avoided planned work separately,
and only against a row that names an owning brief. The Cockpit conversation row names
none: the briefs read for this study did not plan that view as of 2026-12-18. Unless
Task 1 finds one that does, report the row as a possible new operator capability, not
as avoided planned work.
Recommend a trial only for a concrete saving or a demonstrated new operator capability
without weaker controls. Otherwise retain the baseline or defer with the missing evidence.
Record unavailable comparisons as could-not-check.

## Ground rules

Five engineering days maximum. Synthetic offline data only. No product changes, credentials,
live hosts, writes to agents, new permissions or deployment. Never retry a write on fallback.

## Verify

Run from repository root. These future tests require exit zero and named passes for every case.


## Pre-mortem and pickup

No prerequisite runner or Cockpit release. Refresh claims, sources, guidelines and callers
under the [pickup procedure](../../../plugins/assay/references/implementation-pickup.md)
on start and resume. Record revisions, coverage and continue/adapt/hold. Verify 2 catches
silent history loss, 3 identity reuse and 4 an always-green comparator. Review Task 4
for false savings from maintaining two adapters. No work waits on this study.

## Evidence

<!-- Independent verifier records subject, commands, environment, date and output. -->

Tree-Digest: sha256:6a21967245daaf18173c1e30414081ee76e927835a6e3fc1de5c639ff3913786
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9448 run=fa3b8f255eb2b60df0267ddadba3b057d5a1fdbadbf61b4a424ef436ebcd6b06 source=b9e66accc2de0bc490b4c0cdbde971f1826f2717 brief=docs/streams/agent-execution/brief-12-evaluate-ahp-session-access.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=fa3b8f255eb2b60df0267ddadba3b057d5a1fdbadbf61b4a424ef436ebcd6b06 source=b9e66accc2de0bc490b4c0cdbde971f1826f2717 tree=sha256:6a21967245daaf18173c1e30414081ee76e927835a6e3fc1de5c639ff3913786 witness=sha256:09b619e35c483ea62825f060abfd3cddd5af68ed997e180d7c5f9cc27d39fa05 opened=2026-12-20T16:05:39Z closed=2026-12-20T16:16:22Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Verified at merged main b9e66accc2de0bc490b4c0cdbde971f1826f2717 (admission medici-finance/assay#9448, run fa3b8f255eb2, model claude-opus-5-5, tier strong). deskdispatch --check-verifier exited 0 before any row and again after this Evidence edit. All six rows are check:ci, so they ran in one container-netns admission bracket. The image was the pinned verify-runner, sha256:41fdda8a038c, statusgen v1.0.104. The container ran with network none and a read-only root. The home, module cache, git history, roster copy, receipt and history pack were mounted read-only, with an exec tmpfs for HOME and the Go build cache. The bracket opened at 2026-12-20T16:05:39Z and closed at 16:16:22Z. `statusgen verifyrun --bracket-digest` on the closed witness reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The run used `--fail-first --delivering-commit 1b51cc91c062feaf67deee732e5e70b4e2db36dd`, which is the merge of medici-finance/assay#9405 with first parent 31778a66f9e7, so that row 6 receives the delivery and base IDs its Expect names. Every risk answer is "no" and no row is risk-bearing, so verifyrun records each row not-selected at base. Fail-first was not required for this brief.

Row accounting from the witness: 5 pass (rows 1, 2, 3, 4 and 6), 1 fail (row 5), 0 could-not-run.

- Row 1 passes at exit 0 with empty output. The report is present and `git diff --check` is clean. For the review half of its Expect, I checked that the report's six replacement rows resolve: every deskd file it names exists at this commit, and so does each of the eleven named deskd tests. The stream route it cites is the one v1_terminal.go serves.
- Rows 2, 3 and 4 pass at exit 0. In each one the named test reports PASS.
- Row 5 is graded fail by the witness at exit 1, and that grade stands. The cause is the lane, not the delivery. deskd is listed as not provisioned in the verify-runner module roots, so the bracket's module cache holds none of its dependencies. That gap is tracked in medici-finance/assay#4683. A supplemental probe in the same image showed internal/terminal passing and internal/serve stopping at setup, because go tried to download modernc.org/sqlite v1.56.0 into the read-only module cache. The delivery changes no file under deskd.
- Row 6 passes at exit 0. A supplemental probe in the same image printed "2 corroborated, 0 disproved, 3 unchecked". The two corroborated entries are self-routes for docs/reports/agent-execution/ahp.md and loopadmin/experiments/ahp/. The three UNCHECKED entries are out-of-scope judgements. I checked them against the delivery diff (31778a66f9e7..1b51cc91c062): it touches no deskd path, no cell-api brief and no other agent-execution brief, so all three hold. The probe also printed PRODUCER-DELIVERY: COULD-NOT-CHECK, which the tool always prints.

Supplemental probes (no acceptance credit, run in the same image or on a scratch copy outside the admitted tree):
- Row 5 on the host (go1.27.5 darwin/arm64, GOPROXY=off, the host's own module cache, on a scratch export of deskd at this commit): internal/terminal ok and internal/serve ok, exit 0. No sandbox, so this is no acceptance credit. It is why row 5 is attributed to the lane and not to a failed obligation.
- Row 4 carries +mutation. I applied the seventeen agent-execution/12 mutations retained in loopadmin/testdata/mutations.json one at a time to a scratch export of loopadmin and ran the named test after each one. All seventeen were killed: six against TestViewerRecovery, six against TestSessionBinding and five against TestFallback. The unmutated package passed first.

Risk-bearing values: the trigger did not fire. Risk metadata is present, every answer is "no" and the item is reversible. Enumerating literals over the delivering diff's Go sources found two spec error codes: CodeUnsupportedProtocolVersion = -32005 and CodePermissionDenied = -32009, both at loopadmin/experiments/ahp/host.go lines 12 and 13. The fixture also pins the specification at commit a501ea480fde (loopadmin/experiments/ahp/testdata/session.json line 4). The values are experiment-only and can be undone with an edit, so no derivation is owed.

**VERIFY: BLOCKED** — rows 1-4 and 6 pass; row 5 failed in the lane only (deskd modules are not provisioned in the container module cache, medici-finance/assay#4683); no acceptance obligation was observed to fail.

## Review

Gate: model for synthetic research. Review replacement evidence and negative controls.
Adoption requires a separately reviewed migration brief.
