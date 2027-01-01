<!-- GENERATED from plugins/assay/references/codex.md by deskinstall --harness cursor. Do not edit. -->
# Codex CLI — capability bindings

How each neutral-core capability (named in the skill bodies as `capability:<name>`)
is realised on the **Codex CLI** — the open-source `codex` terminal tool. Target
set is **Codex CLI only for v1**; the hosted Codex App is a later, separately-ruled
surface. Both rulings are recorded in the harness-target ruling (Decision A1 + C,
human:<name> 2026-08-16).

The baseline is the Codex capability matrix (HP/01, documentary + prior-art,
2026-08-08). Later measurements are dated separately below; the native Goal
qualification does not re-measure unrelated capabilities. Harness tool names
are legal here — that is this file's purpose — and illegal in a skill body.

Source of the capability set: the closed vocabulary block in
[`../../../docs/streams/harness-portability/README.md`](../../../docs/streams/harness-portability/README.md).

## The non-negotiable floor

Three guarantees **never degrade** on any harness (stream README §3; ruling C):
**isolation**, **evidence-not-claims**, and **the review gates**. Where Codex CLI
cannot provide the underlying capability, the affected skill **refuses** rather
than dropping the guarantee. Only *convenience* gaps (no parallel dispatch, no
reliable background notification) may degrade — explicitly, and in-session.

## Capability → mechanism

| Capability | Codex CLI mechanism (HP/01 §) |
|---|---|
| `capability:dispatch-worker` | **Re-reviewed on codex-cli 0.172.0 (source and local CLI reads; no child was spawned).** Which subagent tool set a thread gets is decided in this order: the `multi_agent_v2` feature selects V2; otherwise `[agents] enabled = false` disables the tools; otherwise the model's catalog entry names the version; otherwise the `[features] multi_agent` flag selects V1 (`true`, the default) or none. A thread keeps the version it recorded. Several models bundled with the CLI name V2, so V2 can be active with `multi_agent_v2` off (`codex features list` shows that flag `false`, and `multi_agent` as `deprecated`); read which set a session has from the tool names it is given. V1 tools: `spawn_agent` / `wait_agent` / `send_input` / `resume_agent` / `close_agent`. V2 tools: `spawn_agent` / `wait_agent` / `send_message` / `followup_task` / `interrupt_agent` / `list_agents`. `[agents] max_concurrent_threads_per_session` (legacy alias `max_threads`) caps open children, **excluding** the primary thread (defaults: 6 children on V1, 3 on V2; only the `features.multi_agent_v2` form of the key counts the primary thread too). A spawn past the cap is **refused** with an agent-limit error and nothing queues; on V1 a finished child still counts until `close_agent`, and V2 may unload an idle child to make room. A cap of `1` allows one child at a time. The convenience-degradation floor stands as the design contract — **where parallel dispatch is unavailable the skill runs the fan-out serially, one item at a time, stating the degradation** (§3.5). An item whose spawn is refused is still owed: hold it until a slot frees, never drop it. |
| `capability:message-agent` | V1 `send_input` (message an existing child; its `interrupt` flag cuts the current turn first) and `resume_agent(id)` (resume a previously closed child); V2 `send_message` (deliver without starting a turn) and `followup_task` (deliver and start a turn if the child is idle) (§3.6). Restart durability: the V2 resume defect reported as openai/codex#33002 was closed as fixed in codex-cli 0.145.0, and the 0.172.0 source restores V2 child identities when the root thread resumes; the broader subagent-resume request (openai/codex#19140) is still open. Resume across a process restart was **not exercised** here (could-not-check), so re-dispatch fresh when durability matters. |
| `capability:isolate-workspace` | Re-reviewed on **codex-cli 0.172.0** (macOS, `codex sandbox` and `codex exec --worktree` probes, no model run). `codex exec --worktree` makes a **detached** managed worktree under `$CODEX_HOME/worktrees/`; the CLI's own process creates it before the session starts, so that step is not subject to the session's sandbox and writes no branch (§3.9 revises from the earlier `absent` reading). Inside that worktree under the default `workspace-write` sandbox, files can be written but `git add`, `git commit` and `git branch` are denied; in the main checkout `git add`, `git commit`, `git checkout -b` and `git worktree add` are denied too (§3.8). So under `workspace-write` a session cannot create its own isolation or commit in it → the no-isolation floor applies unchanged: the skill **refuses rather than implement in the shared checkout**. Under `--sandbox danger-full-access` worktrees are creatable (via `--worktree` or a manual `git worktree add`) and isolation runs normally. `--worktree` is an option of a new `codex exec` run: it cannot be combined with `--ephemeral` or `--ignore-user-config`, and `exec resume` and `exec review` do not take it. |
| `capability:invoke-skill` | `SKILL.md` discovery from `.agents/skills/` (cwd, parent dirs, repo root, `~/.agents/skills/`); frontmatter `name` + `description` (§3.2). `allow_implicit_invocation` (defaults `true`, `agents/openai.yaml`) gives **description-driven auto-triggering** (§3.3); **invoke-by-name is the floor** where auto-trigger is disabled — parity of availability, not of trigger ergonomics. |
| `capability:session-notifications` | Main-session completion signals: TUI `agent-turn-complete`, OSC 9, and the `notify` command (§3.7 `partial`). The CLI also has lifecycle hooks (0.172.0), which this binding does not rely on. **Caveat:** an earlier reading was that a background command started inside a subagent is silently killed when that subagent ends its turn. It named a `run_in_background` parameter Codex does not have, and whether a command a subagent leaves running survives its turn is **could-not-check**. Treat it as unsafe: judge subagent liveness by elapsed time and the written verdict, not by a background signal alone. |
| `capability:stop-worker` | V1 `close_agent(id)` closes one dispatched child. V2 `interrupt_agent(id)` interrupts that child's current turn and **leaves the child available**: it stops the running turn and does not remove the child, so send it no further `followup_task` (§3.5/§3.6). Where parallel dispatch is unavailable there are no children to stop and the desk window runs the fan-out serially, so a per-run stop reaches its single in-flight worker as the cooperative STOP.run.<key> flag alone (Guard refuses that run's next desk verb) — the convenience-degradation floor, stated in-session; the flag layer is never degraded. |
| `capability:durable-monitor` | **No reliable durable cross-turn wake signal (§3.6/§3.7 `absent`).** No in-session scheduler or re-arming watch was found on 0.172.0: the `clock.sleep` tool, where the model is given it, waits inside the current turn and ends early on new input, and `codex queue` sends a message to an existing session from outside it and was not qualified as a wake (could-not-check). Resume across a process restart was not exercised (see `message-agent`), and a command left running by a subagent is not relied on (see `session-notifications`), so there is no re-arming poll this binding can count on across a session restart. A durable wake-signal is a **convenience**, not one of the three never-degrade guarantees (isolation / evidence / gates) → the convenience floor applies: the capability **degrades**. The skill falls back to the **event-driven + fixed-cadence board sweep** (the same backstop Claude Code pairs with its monitor — it is the real liveness safeguard, the durable monitor was only best-effort on either harness) and **states the gap in-session**. The durable liveness home is the always-on observability service, not the harness. |
| `capability:cadence-tick` | **No in-session recurring prompt (§3.6/§3.7): the tick comes from OUTSIDE the session.** No mechanism that re-prompts a standing session on a clock was found in the Codex CLI (re-checked on 0.172.0), so a standing window cannot arm this capability itself. The binding is the **cell launcher's interval / an outer scheduler** — a cron or container job that invokes the role in tick mode every cadence interval (`codex exec … --tick`, or `ASSAY_TICK=1` in the job's environment; the trigger, bounded pass and summary line are [`tick-contract.md`](./tick-contract.md)), where each fire IS one "fresh sweep → drain → one quiet line" pass. The cadence and the prompt are the role body's, unchanged. A standing window with no such outer schedule reports `cadence-tick: could-not-check — no in-session scheduler` at boot and FILES it, exactly as the role's boot step says — it never runs keystroke-driven in silence. This is the fixed-cadence sweep the `durable-monitor` row already falls back to; it is a **convenience** (never one of the three never-degrade guarantees), so the capability **degrades** to the outer schedule, stated in-session. |

## Interactive standing Goals

On **codex-cli 0.162.1**, native Goals can continue an active objective after an
ordinary final response. An isolated native app-server qualification on 2026-10-12
observed Goal creation/readback, an automatic next turn, and human steering that
paused the Goal. This is engine evidence, not qualification of a deployed cockpit.
The [retained primary transcripts](../../../docs/qualification/codex-goals/2026-10-12/README.md)
include the generated bootstrap, native tool arguments/readbacks, continuation,
steering, admission controls, cleanup and explicit logging limits.

`cellctl` requests the standing objective before invoking a Codex desk: `get_goal`,
`create_goal` only if absent with no token budget, then `get_goal` readback. A
matching active Goal is required; any existing differing or inactive Goal remains
unchanged and awaits user direction. Missing tools or failed readback report
could-not-check. A completed batch or empty queue does not finish a standing Goal.
The user retains `/goal`, `/goal pause`, `/goal resume` and `/goal clear` controls.

An inactive Goal stops standing continuation; it does not withdraw permission for
a separately requested correction. On "correct and resume", do the authorized
correction within the existing safeguards, then read the Goal again. A conversational
resume request does not prove the native status changed. If it remains inactive
and the exposed tools cannot resume it, give the user the exact `/goal resume`
control. Preserve the objective, budget and usage; require matching active readback
before restarting the standing desk. Do not ask again for correction permission or
try an unsupported `update_goal` status. This is launcher guidance, not evidence
that a native runtime transition was performed or that a model will follow it.

Goals do not supply the fixed-time `cadence-tick` capability or a process-restart
monitor. Those rows' scheduler and durability limits remain in force. Explicit
cellctl cadence uses bounded exec passes with Goals disabled. Native continuation
can stop for blocking conditions, interruption or continuation limits; it is not a
promise of permanent unattended service. See the official [Goals guide](https://developers.openai.com/cookbook/examples/codex/using_goals_in_codex)
and [native Goal RPC](https://learn.chatgpt.com/docs/app-server).

## Supervision and context

Apply [desk-common](./desk-common.md#supervision-and-context) with the tools actually
exposed by this session; these are usage instructions, not a new capability qualification.

- For V2 children, use one `wait_agent` mailbox wait for the live pool. It wakes on
  child messages/completions; its timeout is a maximum, not a delay before handling
  results. Set it to the remaining time before the next required sweep/stop check,
  capped by the exposed tool limit and higher-priority harness instructions. There is
  no desk-imposed 60-second cap. Do not surround waits with `list_agents`; inventory
  only to recover missing handles or reconcile a real lifecycle change. On timeout
  before a required deadline, re-arm the wait without another status inspection.
- For a yielded `exec`, use `wait` on that cell; for an ongoing command use
  `write_stdin` on its existing session. Choose the longest permitted wait before the
  next required check and bound returned output. Reserve immediate/one-second polls
  for a specific interactive need. Do not relaunch an unchanged command or add a
  second CI watcher. A quiet watcher is not a reason to ask its owner for progress.
- Keep the turn open while waiting for in-flight work. A final response followed by
  automatic Goal continuation is not an event subscription. With only a future
  cadence due, use the available interruptible wait. Higher-priority harness wait
  limits still apply: if they force frequent wakeups, report the limitation rather
  than claiming Claude-like idle efficiency. Goals provide neither a durable timer
  nor an external-event monitor.
- For an operator-selected outer scheduler, use the existing
  [cellctl cadence](https://github.com/medici-finance/assay/blob/121a255f535634e473012a40d7378bef420d68e5/docs/cellctl-cadence.md#switching-an-existing-interactive-house)
  path. It runs bounded ticks with Goals disabled and waits outside the model between
  passes. Preserve the clean handoff and ownership checks; never start a second owner,
  silently switch an interactive desk, pause/complete its Goal, or drop in-flight work.
  This fallback is fixed-cadence, not event-driven wakeup. Updated plugin/launcher
  instructions affect new launches; existing sessions need an explicitly authorized
  instruction update. Neither installation nor compliance is established by this text.
- When `spawn_agent` exposes `fork_turns`, use `fork_turns="none"` for a new item. Supply
  the dispatch assignment/packet paths, lane, required instructions and shell constraints
  explicitly rather than copying the supervisor's history. Readback and admission still
  bind to the actual selected model; preserve the role's tier and independent-review rules.
  If isolated child context is unavailable, state the limitation and use the supported
  dispatch mechanism without dropping required instructions or review coverage.
- Keep same-item follow-ups brief: changed head, remaining findings, next action and
  artifact paths. Read a compact checkpoint after compaction, then restore any missing
  binding instructions and revalidate mutable facts at their existing boundaries.

## End of a PR — release the session's own worktree

A Codex session that cut its own worktree for a PR releases it as its **last step**, once
the PR's branch is pushed and the tree is clean. Otherwise the branch stays checked out in a
worktree locked for a session that has gone, and every later session that needs that branch
(a shepherd adopting the PR to fix review findings) is refused until that worktree is released.

- **Create it with `deskwt`, locked for this session:**
  `deskwt add <name> --lock-session "$DESK_SESSION"`. `deskwt remove` acts only inside its
  sanctioned worktree locations, so a tree created by hand elsewhere (or by a managed-worktree
  mechanism that places it elsewhere) cannot be released by the session itself.
- **Release it when the PR is pushed and the tree is clean:**
  first run `git status --porcelain` and deal with every line it prints. Then, from inside the
  worktree, `deskwt remove "$(git rev-parse --show-toplevel)"`, under the same
  `$DESK_SESSION`. `remove` refuses an uncommitted tracked change or an unpushed commit, so a
  refusal means work would be lost: fix it, then re-run. Its gates do not count what git
  ignores or hides, which is deleted with the tree: ignored files, a directory that ignores
  itself, a tracked edit hidden with `git update-index --skip-worktree`, and any worktree
  nested under an ignored path (it is deleted without judging its own lock; a locked one
  keeps its registration and branch held). For a locked tree it also refuses anything
  `git status --porcelain` lists (untracked files, a modified submodule, a nested repository)
  and prints those rows (exit 5, nothing deleted), because a session id is self-asserted and
  can be inherited: a caller that inherits the owner's `$DESK_SESSION` passes the session
  match, and what it can then lose is limited to what that status cannot see. It retires
  the lock only when the lock is this session's own; a lock held by any other session is
  refused with exit 5 and the tree is left as it was, whatever that session's roster beacon
  says. A tree whose session has ended is reaped by `deskwt prune --reap-dead-sessions`, not by
  `remove`: only once it has been idle past `--min-idle` (1h by default), and it sweeps every
  ownerless clean, pushed tree, so run it with `--dry-run` first.
- **Not for dispatched workers.** An agent dispatched into a home the dispatcher made
  leaves that home to its dispatcher and to `deskwt prune`.

## Degradation — per skill (Codex CLI, v1 target)

Reproduced from the ruled matrix (ruling C, Codex CLI column) — the serial-fanout
degradation text and the isolation-refusal text are carried **verbatim** so a Codex
session states the ruled posture rather than improvising it.

| Skill | Codex CLI |
|---|---|
| `adopt` | **runs** — needs only `resident-rules-channel` §3.1, `skills-discovery` §3.2, `install-mechanism` §3.10, all `supported`; no dispatch/isolation/gate surface. |
| `adversarial-review` | **runs** — reads the corpus and writes findings as local files; a single session can cover every lens, so reviewer agents are optional. The draft PR needs `gh` and network access; where the sandbox blocks the push (§3.8), the findings stay in local files and that is stated in-session.  *(Derived from the skill body and this harness's capability rows; not a live measurement.)* |
| `ask-decision` | **runs** — interactive decision text; its one write (filing or commenting the decision issue) is a `gh` write → `danger-full-access` precondition (§3.8, blocked under `workspace-write`), else it composes the decision text and states the write is blocked. No dispatch/isolation/gate surface. |
| `author-brief` | **runs** — pure authoring/planning text; touches no dispatch, no isolation, no gate. |
| `author-spec` | **runs** — specification authoring and review; uses available source-reading and editing tools. |
| `cut-release` | **runs** — preconditions, dry-run reading, checksum harvest and re-pin authoring are reads plus local edits; its one write (re-pin draft PRs) is a `gh` write → `danger-full-access` precondition (§3.8, blocked under `workspace-write`), stated in-session rather than half-run. Neither release-workflow run is the session's act, the dry run included: both wait at the release environment's human approval and record their dispatcher as the authorizer, so both dispatches and both approvals are handed to the driver via `human-runsheet` on every harness. The session itself touches no dispatch/isolation/gate surface. |
| `human-runsheet` | **runs** — writes one file (`RUNSHEET.md`) to the session's own scratch home; a local text write needs no `gh`, no dispatch, no isolation and no gate authority. No dispatch/isolation/gate surface. |
| `install` | **runs** — the turnkey install verb; needs `resident-rules-channel` §3.1, `skills-discovery` §3.2 and `install-mechanism` §3.10, all `supported`. Its scaffold write (`statusgen init`, CI + main-guard wiring, re-pin) needs a write-capable sandbox and its pinned-binary acquisition needs network → both are sandbox preconditions (§3.8, blocked under `workspace-write`), stated in-session rather than half-run. It opens draft PRs only and escalates every human-gated step; no dispatch/isolation/gate surface. |
| `intake-desk` | **runs** — triage/classification is interactive text plus `gh` reads/writes; `gh` write verbs require the `danger-full-access` sandbox (§3.8, blocked under `workspace-write`) — a sandbox precondition, not a gate degradation. |
| `pdfingest` | **runs** — local PDF ingestion, no dispatch/isolation/gate surface; `workspace-write` allows the local reads. Any outbound fetch or external-binary call is a sandbox precondition (§3.8) → the skill states the blocked fetch in-session rather than silently skipping it. |
| `review-desk` | **runs** — the review **verdict** is text and is never degraded; posting the review and the draft→ready flip need `gh` writes → `danger-full-access` precondition (§3.8). The review gate is upheld or the skill refuses; it never silently degrades. |
| `pr-review-desk` | **runs** — deprecated alias stub of `review-desk`: it holds no procedure and only redirects, so it degrades exactly as `review-desk` does |
| `pr-shepherd` | **refuses under `workspace-write`, runs under `danger-full-access`** — the same isolation floor as `worker-desk`: the skill mandates its own worktree for the adopted PR and must create it itself — under `workspace-write` the session can neither create one nor commit in one, and the detached worktree `codex exec --worktree` makes before a session starts does not change that (§3.8/§3.9; see `isolate-workspace`). Its watch loop needs no durable poll — the body already states the periodic `gh pr view` read as the primary form and `capability:durable-monitor` only as an alternative, so the §3.6/§3.7 gap **degrades to the stated poll**, not to blindness. Discovery-mode fan-out (one shepherd per PR) **degrades: serial, one PR at a time, stated in-session** where parallel dispatch is unavailable (§3.5). Gates are unchanged: it never flips, merges or closes, and the security-gate carve-out is a refusal, never a degradation. *(Derived from this file's own capability rows plus the skill's declared needs — not a separate live measurement.)* |
| `session-coach` | **runs** — reads the session's own record (transcript, tool calls, subagent transcripts) and writes one coaching note outside any repository; no `gh`, no dispatch, no isolation and no gate authority. Where the note's location is one the sandbox does not let it write (§3.8), that is a sandbox precondition stated in-session — the note is never written into the repository instead. A piece of the record the session cannot read is marked as such in the note, per the body. No dispatch/isolation/gate surface.  *(Derived from the skill body and this harness's capability rows; not a live measurement.)* |
| `article-craft` | **runs** — draft and review local text. A fresh reader can perform the independent comprehension check. A single-session read is recorded as a self-check. |
| `prose-cadence` | **runs** — revise a supplied passage and compare it with the verified original in the same session. |
| `system-demo` | **runs** — authoring a storyboard and, when requested, a local static player is text/local-file work; it writes only within the session's own workspace, needs no `gh`, no dispatch, no isolation and no gate authority. No dispatch/isolation/gate surface. |
| `the-desk` | **runs** — coordination; its worker fan-out **degrades: serial with an in-session statement** where parallel dispatch is unavailable (§3.5); the review/merge gate is unchanged (the human merges). Isolation of dispatched implementers is delegated to `worker-desk` (below). |
| `trace-path-to-live` | **runs** — read-only: it fetches each stream root, runs the existing `statusgen` and `deskboard` readers, and writes one self-contained page outside any repository; no dispatch, no isolation and no gate authority. The forge reads (fetch, open PRs, claims) need network and `gh` access; where the sandbox blocks one (§3.8), that reader is marked `could-not-check` on the page and stated in-session, never shown as empty. Where the page's location cannot be written, that is stated in-session; the page is never written into the repository instead.  *(Derived from the skill body and this harness's capability rows; not a live measurement.)* |
| `upgrade-assay` | **runs** — the dry-run-first order is the skill's own invariant and is never degraded; the apply step writes the tree and version pins → needs a write-capable sandbox, and under `workspace-write` it states BLOCKED rather than half-applying (§3.8). No dispatch/isolation/gate surface beyond that. |
| `verify-desk` | **runs** — executes the Verify table and records **real command evidence** (`evidence-not-claims` intact); `gh` writes need `danger-full-access` (§3.8). The evidence guarantee is never degraded. |
| `worker-desk` | **refuses under `workspace-write`** — the pool cannot create an **isolated worktree** its workers can commit in: `git worktree add` and `checkout -b` are **blocked by the `workspace-write` sandbox** (§3.8), and the detached worktree `codex exec --worktree` makes before a session starts cannot be committed in under that sandbox either (§3.9; see `isolate-workspace`). Per the no-isolation→refuse floor it **refuses rather than implement in the shared checkout**. **runs under `danger-full-access`** (worktrees creatable). Dispatch gap → **degrades: the pool runs serially, one brief at a time, with an explicit in-session statement**. Isolation is never silently degraded. |

## Freshness

The baseline was measured documentarily on 2026-08-08. The 0.162.1 native Goal
qualification above is a later measurement. The rows labelled 0.172.0 come from
the re-review described below, which ran no model.
The binding is registered in `freshness.yaml` (harness-portability/07); an isolated
Goal probe does not refresh the other capabilities.

**Re-reviewed 2026-12-01** against codex-cli 0.172.0, the latest release at review:
the openai/codex source at tag `rust-v0.172.0`, the CLI's `features list` and
`--help` output, and local macOS probes of the sandbox and of
`codex exec --worktree` with an empty `CODEX_HOME`. The end-of-PR release section
was compared with `deskwt`'s help text and source, not run. **No model was run.** Not
checked live (could-not-check): spawning, messaging, waiting on or stopping a
child; the refusal of a spawn past the cap; child resume after a restart; whether
a command a subagent leaves running survives its turn; `codex queue` as a wake;
live Goal behaviour (the 0.162.1 qualification above remains the latest live
measurement); Linux sandbox behaviour; and the network denial under
`workspace-write`, which was read from source and not demonstrated.
