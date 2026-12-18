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

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci | `test -s docs/reports/agent-execution/ahp.md && git diff --check` | Report present, clean diff. Review all six rows against sources and callers. |
| 2 | check:ci +flow +dereference | `(ahp_out=$(mktemp) && trap 'rm -f "$ahp_out"' 0 && GOPROXY=off go -C loopadmin test -count=1 -v ./experiments/ahp -run '^TestViewerRecovery$' > "$ahp_out" 2>&1 && grep -F -- "--- PASS: TestViewerRecovery " "$ahp_out")` | Resolve the pending call ID against the original fixture. Two viewers converge on one pending call, duplicate ignored, missing history visible. |
| 3 | check:ci +flow | `(ahp_out=$(mktemp) && trap 'rm -f "$ahp_out"' 0 && GOPROXY=off go -C loopadmin test -count=1 -v ./experiments/ahp -run '^TestSessionBinding$' > "$ahp_out" 2>&1 && grep -F -- "--- PASS: TestSessionBinding " "$ahp_out")` | Replacement rejects stale request, revocation stops disclosure, fake executor counts zero writes. |
| 4 | check:ci +flow +mutation | `(ahp_out=$(mktemp) && trap 'rm -f "$ahp_out"' 0 && GOPROXY=off go -C loopadmin test -count=1 -v ./experiments/ahp -run '^TestFallback$' > "$ahp_out" 2>&1 && grep -F -- "--- PASS: TestFallback " "$ahp_out")` | Authorized terminal access survives unsupported hosts. No fictional PTY. Reject deliberately false complete-history and stale-identity results. |
| 5 | check:ci | `GOPROXY=off go -C deskd test -count=1 ./internal/terminal ./internal/serve` | Existing baseline passes unchanged. |
| 6 | check:ci | `statusgen --consumers --brief assay:assay:agent-execution:12 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | Exit zero with verifyrun --fail-first --delivering-commit, corroborating delivery paths. |

## Pre-mortem and pickup

No prerequisite runner or Cockpit release. Refresh claims, sources, guidelines and callers
under the [pickup procedure](../../../plugins/assay/references/implementation-pickup.md)
on start and resume. Record revisions, coverage and continue/adapt/hold. Verify 2 catches
silent history loss, 3 identity reuse and 4 an always-green comparator. Review Task 4
for false savings from maintaining two adapters. No work waits on this study.

## Evidence

<!-- Independent verifier records subject, commands, environment, date and output. -->

## Review

Gate: model for synthetic research. Review replacement evidence and negative controls.
Adoption requires a separately reviewed migration brief.
