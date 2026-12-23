<!-- GENERATED from plugins/assay/references/claude-code.md by deskinstall --harness cursor. Do not edit. -->
# Claude Code — capability bindings

How each neutral-core capability (named in the skill bodies as `capability:<name>`)
is realised on **Claude Code**. The skill bodies name the capability; this file
names the mechanism. Harness tool names are legal here — that is this file's whole
purpose — and illegal in a skill body (`tools/harnesslint bodies` enforces it).

Source of the capability set: the closed vocabulary block in
[`../../../docs/streams/harness-portability/README.md`](../../../docs/streams/harness-portability/README.md).
Amending the set is a stream-README edit in the same PR.

## Capability → mechanism

| Capability | Claude Code mechanism |
|---|---|
| `capability:dispatch-worker` | The **Agent** tool. One dispatch per Agent call; several in a single message run concurrently as background subagents. A dispatched worker reports back on completion, and one spawned from the main conversation starts in the background unless configured otherwise. Its model is the first of these that is set: the Agent call's `model`; the agent definition's `model` field; the `CLAUDE_CODE_SUBAGENT_MODEL` environment variable; the spawning conversation's model. So a call that names none runs on the session's own model only where neither of the middle two is set, and a `cellctl` launch with a model policy sets `CLAUDE_CODE_SUBAGENT_MODEL` to its own launch model. Two overrides sit above the order: with `CLAUDE_CODE_SUBAGENT_MODEL_FORCE=1` (2.1.257+) the variable's model is used and the Agent call cannot name one, and a harness mod's spawn hook can substitute a model. A forced model is the only model that session can launch: if it is not a strong-tier one, there is no strong launch. The Agent call's `model` accepts only alias names, never a model id, and an alias is a SLOT, not a model: the worker runs whatever model the session's launch pinned for that slot — the value of `ANTHROPIC_DEFAULT_<ALIAS>_MODEL` (`OPUS`, `SONNET`, `HAIKU`, `FABLE`) in the session's own environment, where the launcher set one. An alias name therefore carries no tier claim by itself. Which model each slot gets is the launcher's configuration, not this row's: for a `cellctl` launch with a model policy or provider catalog active the alias-to-tier table is owned by [`docs/cellctl-provider-defaults.md`](../../../docs/cellctl-provider-defaults.md) and [`docs/cellctl-model-policy.md`](../../../docs/cellctl-model-policy.md); a provider launch with neither pins three of those slots (`OPUS`, `SONNET`, `HAIKU`) to one provider model and sets no `FABLE` pin ([`docs/cellctl.md`](../../../docs/cellctl.md)), so there an alias may select the very model a default launch does. So a session launched below strong reads the pinned values, dispatches a strong-tier item with the alias whose pinned model is a strong-tier one, and stamps that model id — never the alias — as the launched model, in the stamp's own form: the pinned id with any bracketed suffix dropped (`claude-opus-5-5[1m]` is stamped `claude-opus-5-5`), since the stamp accepts lowercase letters, digits, dot and dash only. Where no slot is pinned to a strong-tier model, or the session cannot read the pins, it has no strong launch: could-not-check, never a guessed mapping. |
| `capability:message-agent` | **SendMessage** — resume an existing subagent by id/name with its context intact, e.g. to hand a delta-review a running reviewer's prior findings. |
| `capability:isolate-workspace` | A git worktree the skill creates itself: `git worktree add <path> refs/remotes/origin/main --detach` (spell the base `refs/remotes/origin/main` in full; `--detach` is load-bearing — see the skill bodies for the war stories). Claude Code's Bash sandbox is off by default, so the command runs under the session's ordinary permission rules. Where the sandbox is on (`/sandbox`, or `sandbox.enabled` in settings), a command writes only to the working directory, a per-user temporary directory and added directories (plus `filesystem.allowWrite`), so a worktree path outside them is denied unless it is allowed. A refused create means the session has no isolation: the skill refuses rather than implement in the shared checkout. |
| `capability:invoke-skill` | The **Skill** mechanism: `SKILL.md` frontmatter (`name`, `description`) is discovered from the plugin bundle, and **description-driven auto-triggering** loads the body when the request matches. Invoke-by-name is also available. |
| `capability:session-notifications` | Background **task notifications**: a dispatched worker finishing re-invokes the parent session. Judge liveness by these completion signals and elapsed time, never by an empty output file. |
| `capability:durable-monitor` | The **Monitor** tool — a background watch that runs across turns and re-invokes the session on each new event. It does not persist by itself: every watch has a deadline (5 minutes by default, at most 30; at most 10 in a non-interactive `-p` run), the session gets one notice when the deadline ends it, and the window stays armed only by starting the watch again on that notice. `--resume` does not restart a monitor. Before arming one, check for a watch already running (never arm two): keep the task id each watch returns, and the user's `/tasks` command lists running background tasks. `TaskList` is the task checklist, not that list. It is **best-effort by construction — NOT the sole wake signal**: pair it with a fixed-cadence board sweep as the liveness backstop, so a dead monitor is loud rather than a silent all-clear. The durable liveness home is the always-on observability service, not this tool. |
| `capability:stop-worker` | The **TaskStop** tool — halt one dispatched worker by its id/name. The desk window's cadence sweep reads the armed per-run stops (`desksupervise status --stops`) and stops the matching dispatched worker; the STOP.run.<key> flag is the independent cooperative layer that halts the run even when the desk window never issues the harness-side stop. |
| `capability:cadence-tick` | The **scheduled recurring prompt** — the built-in `/loop <interval> <prompt>` mechanism: the harness turns it into a scheduled task (`CronCreate`; listed with `CronList`, removed with `CronDelete`) that re-prompts THIS session with the prompt text on a clock, whether or not any event or completion signal woke it. Its limits: it fires only while Claude Code is running, and only between turns; missed fires are not caught up (one fire when the session next goes idle); run times are shifted by jitter (a recurring task runs up to half the gap late, at most 30 minutes, apart from the every-five-minutes form); a recurring task expires 30 days after creation (7 before 2.1.330); it belongs to the session (`--resume` restores an unexpired one); and `CLAUDE_CODE_DISABLE_CRON=1` turns the scheduler off. It is the mechanism the coordinator window already arms at boot; a desk-role window arms one the same way — `/loop 30m <the role's tick prompt>` (fresh sweep of the role's own queue → drain up to the declared width → one quiet line), the cadence and prompt named by the role's body, never redesigned here. Check the scheduled-task list (`CronList`) before arming (never two); the harness's acknowledgement confirming the cadence and job id, with the `CronList` row showing the prompt, is the read-back the body's boot step requires, and a session that gets no acknowledgement reports `could-not-check`, never "armed". This is the **fixed-cadence sweep** the `durable-monitor` row names as the real liveness backstop — a `Monitor` is event-driven and best-effort; the recurring prompt fires on the clock, within the limits above. |

## Harness-specific paths and channels

Not every harness-specific mechanism is a `capability:<name>`. Two that the neutral
bodies name by placeholder, and that Claude Code expands like this
(harness-portability/15 — the bodies must not carry these tokens, `harnesslint bodies`
enforces it):

| Neutral placeholder in a skill body | Claude Code expansion |
|---|---|
| `<bundle>` — the installed Assay bundle's own directory, e.g. `bash <bundle>/scripts/assay-inbox.sh --walk` in `ask-decision` | `${CLAUDE_PLUGIN_ROOT}`: Claude Code substitutes it inline in skill, command and agent content and in hook commands, and exports it to hook processes. It is **not** set in the environment of commands run through the Bash tool, so a command taken from a file that was not substituted must carry the installed bundle's resolved path: `bash "<resolved bundle path>/scripts/assay-inbox.sh" --walk --item 1 owner/repo` |
| the **session-start resident-rules injection channel** (harness-portability/05), named as such in `install` | the `SessionStart` hook — `hooks/hooks.json`, the one hook event Assay ships, which runs `hooks/inject-resident-rules.sh` and `hooks/inject-board-state.sh`. Both scripts return their text as `systemMessage`, which the vendor hooks reference describes as a warning message shown to the user; its documented channels into the model's context for this event are `hookSpecificOutput.additionalContext` and plain stdout. Whether the resident rules reach the model in a live session is therefore **could-not-check**. On native Windows it is the surface that needs the documented `bash`+`jq` workaround (Git-Bash, or WSL for local dev only). |

## Degradation — per skill

On Claude Code Agent dispatch, SendMessage, worktree isolation, Skill discovery
and task notifications are all native, so **every skill `runs`** with no
degradation. The `durable-monitor` deadline and the `cadence-tick` limits above
still apply, and a session whose settings refuse the worktree path falls to the
no-isolation floor (`isolate-workspace`). The column is trivial here by
construction; it is the Codex binding ([`codex.md`](./codex.md)) and the Cursor
binding ([`cursor.md`](./cursor.md)) that carry the `degrades`/`refuses` cells.

| Skill | Claude Code |
|---|---|
| `adopt` | runs |
| `adversarial-review` | runs  *(Derived from the skill body and this harness's capability rows; not a live measurement.)* |
| `ask-decision` | runs |
| `author-brief` | runs |
| `author-spec` | runs — specification authoring and review; uses available source-reading and editing tools. |
| `cut-release` | runs |
| `human-runsheet` | runs |
| `install` | runs |
| `intake-desk` | runs |
| `pdfingest` | runs |
| `review-desk` | runs |
| `pr-review-desk` | runs — deprecated alias stub of `review-desk`; it only redirects |
| `pr-shepherd` | runs |
| `session-coach` | runs  *(Derived from the skill body and this harness's capability rows; not a live measurement.)* |
| `article-craft` | **runs** — draft and review local text. A fresh reader can perform the independent comprehension check. A single-session read is recorded as a self-check. |
| `prose-cadence` | **runs** — revise a supplied passage and compare it with the verified original in the same session. |
| `system-demo` | runs |
| `the-desk` | runs |
| `trace-path-to-live` | runs  *(Derived from the skill body and this harness's capability rows; not a live measurement.)* |
| `upgrade-assay` | runs |
| `verify-desk` | runs |
| `worker-desk` | runs |

## Freshness

The Claude Code column is behavioural fact about a live harness and is registered
in `freshness.yaml` (harness-portability/07) so it rots on a clock rather than by
incident, alongside the Codex and Cursor bindings.

**Re-reviewed 2026-12-01** against the vendor documentation (the
[subagents](https://code.claude.com/docs/en/sub-agents),
[tools](https://code.claude.com/docs/en/tools-reference),
[scheduled tasks](https://code.claude.com/docs/en/scheduled-tasks),
[hooks](https://code.claude.com/docs/en/hooks),
[skills](https://code.claude.com/docs/en/skills),
[plugins](https://code.claude.com/docs/en/plugins-reference),
[sandboxing](https://code.claude.com/docs/en/sandboxing),
[worktrees](https://code.claude.com/docs/en/worktrees),
[model configuration](https://code.claude.com/docs/en/model-config) and
[environment variables](https://code.claude.com/docs/en/env-vars) pages) and this
repository's launcher and hook files. That is a documentary review, not a live
measurement. **Not checked live:** that the SessionStart hooks' text reaches the
model; a Monitor deadline notice; a scheduled loop firing; `git worktree add`
under an enabled sandbox; the model a dispatched worker actually runs under
each override; and the native-Windows workaround.
