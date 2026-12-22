<!-- GENERATED from plugins/assay/references/cursor.md by deskinstall --harness cursor. Do not edit. -->
# Cursor — capability bindings

How each neutral-core capability (named in the skill bodies as `capability:<name>`)
is realised on **Cursor**. Target set is **both surfaces, headless-first** (human:<name>,
2026-08-26): the headless `cursor-agent` CLI is the **primary** surface (best fit to
the desk/automation model and the isolation/evidence/review-gate floor), the in-editor
IDE agent the **secondary** end-user surface. Harness tool names are legal here — that
is this file's whole purpose — and illegal in a skill body (`tools/harnesslint bodies`
enforces it).

## Install and upgrade — two routes, one version

Cursor offers two ways in. They differ in what tracks a release, so pick on purpose.
Both report the same version: the Claude manifest's `version`, which the release
stamp copies into every Cursor surface.

**Route 1: Cursor plugin, from a team marketplace import (follows a branch).**
The repo carries a Cursor marketplace at `.cursor-plugin/marketplace.json`. Its methodology
entry points at `plugins/assay`, whose `.cursor-plugin/plugin.json` names the rule
(`cursor/assay.mdc`) and `skills/`. The marketplace entry carries no version. Cursor
merges the plugin manifest over the entry, so `plugins/assay/.cursor-plugin/plugin.json`
is the only place a version lives, and the release stamp and gate keep it equal to the
tag. Assay is not listed in the public Cursor Marketplace, so this route is a
Teams/Enterprise **Import from Repo** of this repository. Cursor re-indexes the branch
the import tracks (Auto Refresh on push, or **Refresh** by hand). It does not read the
`version` field to decide whether to update, and its docs describe no way to pin an
import to a tag. After a release, the default branch already carries the *next* patch
version, so an import that tracks it reports a release that has not been cut yet.
Use this route when following the branch is what you want. `/add-plugin <url>` stays
at the commit it was added from.

**Route 2: copied skills, from a versioned bundle (follows the umbrella tag).**
This is the route that pins a release. `deskinstall --harness cursor --release vX.Y.Z`
places the release's verified bundle into `.cursor/` and writes
`.cursor/assay-managed.json`, which records the placed plugin `version` beside the file
hashes. To see what a repo holds, read that `version`. To see whether a newer release
exists, and move to it:

1. `upgrade-assay --root . --harness cursor --forge github --fetch --dry-run`
   (omit `--to` for the latest stable umbrella tag, or pass `--to vX.Y.Z`). It prints
   the release the inventory records next to the one selected.
2. Run the same command without `--dry-run` to apply it.
3. Run it again with `--check`. It exits 0 only when the placement matches the selected
   release.

The full steps, the one-command `deskinstall --harness cursor` (`windows-port/07`) and
the five manual steps it automates, live in
[`docs/adopting-assay.md`](../../../docs/adopting-assay.md) § **Running Assay on Cursor**
(`windows-port/09`). This file does not carry a second copy. Skills and references are
siblings, bindings arrive via `AGENTS.md`/`.cursor/rules`, and desk binaries go on
`PATH`. Legacy releases without the bundle asset refuse the versioned route; explicit
local source placement remains available, and records no version when its source has no
manifest. Edit canonical `plugins/assay`, then regenerate the managed `.cursor` copies
and the Cursor manifests (`harnessgen cursor`); do not edit generated copies.

Claude Code's `/plugin marketplace add` and `/plugin install` are Claude Code commands.
They do not exist in Cursor.

The in-editor agent is a supported install surface. Headless `cursor-agent` is the
smoke/automation surface (HP/13); blocked live smoke does not mean "do not copy skills."

The Cursor capability matrix (HP/12) records the documentary sweep from 2026-08-26.
Rows that still need a live check are marked `[needs: live-install confirmation]`.
The interactive cadence row also has a live test recorded under Freshness.

Source of the capability set: the closed vocabulary block in
[`../../../docs/streams/harness-portability/README.md`](../../../docs/streams/harness-portability/README.md).

## The non-negotiable floor

Three guarantees **never degrade** on any harness (stream README §3; ruling C):
**isolation**, **evidence-not-claims**, and **the review gates**. Where Cursor
cannot provide the underlying capability, the affected skill **refuses** rather
than dropping the guarantee. Only *convenience* gaps (no parallel dispatch, no
reliable background notification) may degrade — explicitly, and in-session.

## Commit and PR attribution — a host setting, `false` on desk hosts

The Cursor CLI adds attribution to agent output by default. Two settings control it
(#5892):

| Setting | What it does when `true` | Default | Required on a host that runs desks |
|---|---|---|---|
| `attribution.attributeCommitsToAgent` | Appends a "Made with Cursor" trailer to every commit the agent makes, amends included. | `true` | `false` |
| `attribution.attributePRsToAgent` | Appends a "Made with Cursor" footer to every PR the agent opens. | `true` | `false` |

Assay forbids attribution lines in commits, PRs, issues and comments (the
no-attribution guardrail every desk skill states). With the defaults, a desk worker on
Cursor writes commits its own rules reject, and the push guard's outbound scan can
refuse the push. The harness re-adds the trailer on every commit, so a worker cannot fix
it from inside the session.

Both settings live only in the **global** CLI config. By default that is
`~/.cursor/cli-config.json` on macOS and Linux, `%USERPROFILE%\.cursor\cli-config.json` on
Windows. Two environment variables override the location: `CURSOR_CONFIG_DIR` (a custom
directory) and, on Linux/BSD, `XDG_CONFIG_HOME` (`$XDG_CONFIG_HOME/cursor/cli-config.json`).
Cursor's reference states no precedence between them and the default. A project's
`.cursor/cli.json` carries permissions only, so no file placed in a repo can turn
attribution off. An absent file or an absent key means `true`. Set, in the global file (in
every one of them when an override is set):

```json
{
  "attribution": {
    "attributeCommitsToAgent": false,
    "attributePRsToAgent": false
  }
}
```

`deskinstall --harness cursor` (placement, `--check` and `--dry-run`) and
`upgrade-assay --harness cursor` read every global file the CLI may read (each override
that is set, plus the default) and report each setting as off, on or could-not-check. A
setting is off only when it is `false` in all of them; an override set to a relative path
is could-not-check. The report names each file and the value to set. It is report-only:
the installer does not own the global config, so it never edits it, and the report
never changes the run's exit code.

When a push is refused over a trailer the harness added, the worker STOPS and reports
the setting. It never rewrites history or re-commits to strip the trailer and never
pushes by another route. The host's operator sets the values above to `false`. Commits
already made still carry the trailer; what happens to them is the operator's call, not
the worker's.

Source: [CLI configuration](https://cursor.com/docs/cli/reference/configuration).
Documentary check: 2026-11-11 (the settings, their `true` defaults, the global-only
scope, and the `CURSOR_CONFIG_DIR` / `XDG_CONFIG_HOME` overrides with no stated
precedence). Not live-tested on a desk host.

## Why Cursor is lighter than Codex

Cursor's 2026 convergence (native `AGENTS.md`, the same `SKILL.md` open standard,
hooks, MCP, background agents in isolated git worktrees) makes it a *smaller* lift than
Codex. Cursor's capability matrix has **zero `absent` rows** (HP/12 §3) — where Codex
CLI's `workspace-isolation` was `absent` and forced `worker-desk` to refuse, Cursor's
background agents run in isolated git worktrees natively. So more skills `run` here.

## Capability → mechanism

| Capability | Cursor mechanism (HP/12 §) |
|---|---|
| `capability:dispatch-worker` | IDE: in-session subagents + **cloud background agents in isolated git worktrees** (Firecracker microVMs, ~8 parallel) (§2.5). Headless (`cursor-agent -p`): scriptable invocation; whether parallel headless dispatch reaches the ~8-agent worktree model is `[needs: live-install confirmation]` (§2.5). **Where headless parallel dispatch is not confirmed**, the convenience-degradation floor applies: the fan-out runs **serially, one item at a time, stating the degradation**. **Model selection:** every launch that must run at strong tier, from any loop, follows [Execution model selection](#execution-model-selection) below; serial dispatch retains the same tier requirement. |
| `capability:message-agent` | Follow-up messages to a background/subagent in the IDE; headless follow-up via `cursor-agent` session continuation (`--resume`) — present, durability across process restarts is `partial`/unconfirmed (§2.6). Prefer re-dispatch fresh when durability matters. |
| `capability:isolate-workspace` | IDE: cloud background agents run in **isolated git worktrees** natively (§2.9 `supported`) — the isolation Codex CLI lacked. Headless: `cursor-agent` inherits the shell's git, so the skill runs `git worktree add` itself as on Claude Code; whether the default headless permission posture permits that ref-write unprompted (§2.8) — and whether the background-worktree isolation is reachable from the adopter's own flow — is `[needs: live-install confirmation]` (§2.9). **If reachable, isolation runs; if the sandbox blocks the worktree ref-write, the no-isolation floor applies and the affected skill refuses rather than implement in the shared checkout.** |
| `capability:invoke-skill` | `SKILL.md` discovery from `.cursor/skills/` and `.agents/skills/` — the **same `SKILL.md` open standard** (agentskills.io, Cursor v2.4) Assay's plugin already uses (§2.2 `supported`); frontmatter `name` + `description`, progressive disclosure. Description-driven auto-trigger is documented; whether headless `cursor-agent` fires it with IDE ergonomics is `[needs: live-install confirmation]` (§2.3) — **invoke-by-name is the floor** where auto-trigger is unconfirmed (parity of availability, not of trigger ergonomics). |
| `capability:session-notifications` | Headless: `cursor-agent -p --output-format json\|stream-json` returns a structured completion signal the caller reads directly (§2.7 `supported`). IDE: `stop`/`subagentStop` hook events + in-app agent-complete signals (§2.7 `supported`). Judge liveness by these signals and elapsed time, never by an empty output file. |
| `capability:stop-worker` | IDE: stop a background/subagent from the agent list; headless: terminate the `cursor-agent` child process driving the run (§2.5/§2.6). Whether a headless parallel worker is individually addressable for a targeted stop is `[needs: live-install confirmation]` (§2.5) — where it is not, the per-run stop reaches its worker as the cooperative STOP.run.<key> flag alone (Guard refuses that run's next desk verb), the convenience floor stated in-session; the flag layer is never degraded. |
| `capability:durable-monitor` | **No confirmed durable cross-turn wake signal.** The §2.7 completion signals are per-turn, not a re-arming poll, and `cursor-agent` session continuation (`--resume`) has `partial`/unconfirmed durability across process restarts (§2.6) — so there is no verified re-arming monitor that survives a session restart. A durable wake-signal is a **convenience**, not one of the three never-degrade guarantees (isolation / evidence / gates) → the convenience floor applies: the capability **degrades** unless a live install confirms a durable poll (`[needs: live-install confirmation]`, §2.6/§2.7). The skill falls back to the **event-driven + fixed-cadence board sweep** (the same backstop Claude Code pairs with its Monitor — the fixed-cadence sweep is the real liveness safeguard, the durable monitor only ever best-effort) and **states the gap in-session**. The durable liveness home is the always-on observability service, not the harness. |
| `capability:cadence-tick` | Local interactive desks use Cursor's built-in `/loop` skill to wake the same chat. Follow [Interactive desk cadence](#interactive-desk-cadence) during role boot. Headless desk ticks get their cadence from the caller and run one bounded pass under [the tick contract](./tick-contract.md). |

**Resident-rules channel** (not one of the five dispatch capabilities, but the
load-bearing delivery mechanism): Cursor reads **`AGENTS.md` natively** and
`.cursor/rules/*.mdc` (§2.1 `supported`). Two native channels: the portable
`AGENTS.md` fragment (**shared** with the Codex path — Cursor reads AGENTS.md
natively) OR the generated `.cursor/rules` always-apply rule (`harnessgen cursor`).
Assay's only hook is a session-start resident-rules injection, which Cursor does
**not** need — the rules arrive through `AGENTS.md`/`.cursor/rules`, not a hook, so the
headless hook-drop caveat (§2.4) is a watch-item for future hook use, never a current
blocker. (The shared `AGENTS.md` fragment and the generated `.cursor/rules` rule are
produced by `tools/harnessgen`, which arrives with the tool de-house follow-on.)

## Execution model selection

`exec-tier: strong` and `--tier strong` are Assay requirements, not Cursor model IDs. On
Cursor, every loop that launches an agent which must run at strong tier, or that must
itself run in a strong-tier session, resolves `strong` to the adopter's configured
concrete model ID before the launch. Keep the model choice in adopter configuration so
the binding does not hard-code a vendor or a model generation. The same procedure
applies to every row below. Only the dispatch kit and its admission check differ.
The routine verify drain is the exception: it runs at the local session model and never
launches a stronger configured model (see its row).

| Loop | What must run at strong tier |
|---|---|
| `worker-desk` | A worker for an item whose brief declares `exec-tier: strong`, and a re-dispatch or shepherd pass on a finding class at round ≥ 2: `deskdispatch --kit worker --tier strong --model <id>`. |
| `verify-desk` | Only the floor-tier re-verify of a `gate: human` brief, the one sanctioned pass above the local tier: `deskdispatch --kit verifier --tier strong --model <id>`. Every other verifier runs at the local session model, never at a stronger configured model (`verify-desk`, "Tier — the two-stamp model"). A brief that declares `exec-tier: strong` keeps that tier in the verifier admission. If the local session model is below strong, hold the item; never launch a stronger model to clear it. |
| `review-desk` | A reviewer for a risk-flagged item, a weight-growth review, the security lane on a risk-classed PR, and the deep-set correctness, fact-check and fail-first lanes: `deskdispatch --kit review --tier strong --model <id>`. The ready-flip must run on a strong-tier model: a review window not confirmed strong launches a subagent on the configured strong-tier id to run `deskflip`, and hands the flip off when no id is configured. |
| `intake-desk` | The window that does judgment triage (classifying entries, authoring decision issues, scoping, inline brief authoring), and the worker it fans out to merge a duplicate's evidence. |
| `the-desk` | The coordinator window itself, and the brief authoring it fans out (design-tier work under `author-brief`'s model-tier gate). Its research and drafting fan-out names no tier. |

- **IDE subagent:** confirm the selected custom subagent's `.cursor/agents/<name>.md`
  frontmatter sets `model: <configured-model-id>`, then invoke it with `/name`.
  `model: inherit` is sufficient only when the parent's resolved model is confirmed
  to meet the requirement. Switching the parent session to a strong model does not by
  itself set a subagent whose definition pins another model. Where the launch tool
  exposes explicit model selection, it may name the configured ID directly; do not
  assume every tool schema accepts it.
- **Headless:** use `cursor-agent --list-models` to check available IDs, then launch
  in the agent's isolated worktree with
  `cursor-agent -p --model "<configured-model-id>" --output-format stream-json "<kit prompt>"`,
  where the prompt is the one `deskdispatch` emitted for that kit. Retain the adopter's
  existing permission posture. Availability alone does not establish a model's
  execution tier.
- **The loop's own session:** where the row names a window rather than a dispatch
  (intake judgment, the coordinator), start that window on the configured
  model: headless with the same `--model` flag, in the IDE by selecting that model for
  the chat. Auto, or a model the session cannot confirm, does not meet the floor.
  A ready-flip is not such a window: a review window not confirmed strong launches a
  subagent on the configured strong-tier id, per the IDE or headless bullet above, to run
  `deskflip`, and hands the flip off when no strong-tier id is configured.
- **Attestation and pickup:** before `deskdispatch`, confirm the launch configuration
  resolves to the required model. Pass `--tier strong` and that model's concrete ID
  as `--model`, dropping any bracketed options for the stamp (which accepts lowercase
  letters, digits, dots and dashes); retain the full options in the actual launch.
  The pin records the request, not proof of what was served. Check Cursor's subagent
  task card or the CLI's `system` / `init` event `model` field against that request;
  the CLI field is a display name, not necessarily the stamp ID. Every kit dispatched
  at `--tier strong` carries the pickup-STOP line; keep it. Keep each kit's own
  admission check too: the worker's attestation receipt and coordinator stamp handoff,
  the verifier's `deskdispatch --check-verifier` receipt, and the review dispatch's
  model stamp that the ready-flip floor reads. Never self-attest or replace an
  unresolved model identity with the requested one.
- **Cell default is not the live session model.** `CURSOR_MODEL_default=auto` (or any
  value) is the cell's launch pin for the windows it starts; it says nothing about
  whether this desk may launch a configured strong subagent. A desk reading `auto` there
  does not conclude the cell cannot run strong work: it resolves `strong` to the
  adopter's configured strong-tier model id (under a model policy, the policy's `cursor`
  top tier; without one, the cell's `TIER_MODEL_TOP_CURSOR`; `cellctl desk` names it in
  the boot prompt), sets the subagent to that id and launches
  per the IDE or headless bullet above. The routine verify drain is the exception: it
  runs at its local session model and never launches the configured id (see its row). A session whose live model the desk has
  confirmed is already strong (the session's own model line or the CLI `system` / `init`
  `model` field names a strong-tier model) is not held for an `exec-tier: strong` item
  solely because the cell default is `auto`. A parent that is strong still does not set
  a subagent whose definition pins another model.
- **Hold:** a missing pin, Auto, an unconfirmed inherit, a weaker fallback, an
  unresolvable identity or a pickup tier failure holds the item, for every loop. The
  hold is judged on the model that will run the work. A launched subagent is held
  when its served model (the task card, or the CLI `system` / `init` `model` field) is
  unconfirmed, a weaker fallback or an unconfirmed inherit, whatever strong id the cell
  configures. When the session itself runs the work, it is held when its live model is
  unconfirmed, weaker or an unconfirmed inherit and there is no configured strong id
  to launch instead; the routine verify drain never launches one, so its session is
  held on its own model whatever id is configured (see its row). The hold does not apply merely because the cell default reads
  `auto`. File it under that loop's own escalation procedure. A session below the floor does
  only the work its skill allows below it: intake queues the judgment work instead of
  doing it inline, the review loop launches a subagent on the configured strong-tier id
  to issue a ready-flip, or hands the flip off when no id is configured, instead of
  issuing it itself, and
  the verify drain holds an `exec-tier: strong` brief its local session model cannot
  meet instead of launching a stronger model.

Cursor documents fallback when a configured model is unavailable because of plan or
admin restrictions. A prompt asking for a strong model, Auto, or an unconfirmed inherited
model does not establish a strong launch. If the IDE cannot select the required model,
use an explicitly pinned CLI launch where available; otherwise hold the item. Running
serially preserves the execution-tier requirement.

Sources: [subagent model configuration](https://cursor.com/docs/subagents#model-configuration),
[CLI parameters](https://cursor.com/docs/cli/reference/parameters), and
[CLI output format](https://cursor.com/docs/cli/reference/output-format).
Documentary check: 2026-11-09; local `cursor-agent` 2026.11.05-86047df confirms
`--model`, `--list-models` and `--output-format` in `--help`. Model routing and
fallback were not live-tested; this does not close the existing live-install gaps.
The loop table was derived from the skill bodies and the dispatch kits on 2026-11-12,
not from a live run of each loop on Cursor.

## Interactive desk cadence

During a standing role's boot, complete the role's required preflight and arm
one fixed-interval loop before the first queue sweep. Use the role's own sweep
prompt and interval. Use a 30-minute interval when the role gives no interval.

1. Use Cursor's built-in [`/loop` skill](https://cursor.com/docs/skills#built-in-cursor-skills).
   Follow its local monitored-shell procedure using the shell tool's output
   notification. Check this chat for an active matching watcher before arming.
   Reuse a confirmed watcher that already wakes this chat for the same sweep.
   Keep separate event and completion watchers where the role calls for them.
2. The role's normal first sweep counts as the immediate run. Each later wake
   runs the due sweep in the same chat, under the role's current stop flags,
   width, and approval gates. Coalesce wakes for a sweep already handled or in
   progress. Return control to the chat while waiting for the next wake.
3. Read back the watched task, interval, and sweep prompt before reporting the
   loop armed. If the skill or watched-shell notification is unavailable, or
   the watcher cannot be confirmed, report `cadence-tick: could-not-check`
   and follow the role's escalation procedure. Stop the watcher on an operator
   stop request. Headless tick launches follow the tick contract above.

## Degradation — per skill (Cursor, both surfaces, headless-first)

Reproduced from the ruled matrix (ruling C floor). Cursor carries **fewer
degradations than Codex** because isolation is native on the IDE surface and the one
`refuses` risk is a headless-permission live-confirm, not a measured `absent`.

| Skill | Cursor |
|---|---|
| `adopt` | **runs** — needs only `resident-rules-channel` §2.1, `skills-discovery` §2.2, `install-mechanism` §2.10, all `supported`; no dispatch/isolation/gate surface. |
| `adversarial-review` | **runs** — reads the corpus and writes findings as local files; a single session can cover every lens, so reviewer agents are optional. The draft PR needs `gh` and network access; where the permission posture blocks the push (§2.8), the findings stay in local files and that is stated in-session.  *(Derived from the skill body and this harness's capability rows; not a live measurement.)* |
| `ask-decision` | **runs** — interactive decision text; its one write (filing or commenting the decision issue) is a `gh` write → permission-posture precondition (§2.8), else it composes the decision text and states the write is blocked. No dispatch/isolation/gate surface. |
| `author-brief` | **runs** — pure authoring/planning text; touches no dispatch, no isolation, no gate. |
| `author-spec` | **runs** — specification authoring and review; uses available source-reading and editing tools. |
| `cut-release` | **runs** — preconditions, dry-run reading, checksum harvest and re-pin authoring are reads plus local edits; its one write (re-pin draft PRs) is a `gh` write → permission-posture precondition (§2.8), stated in-session rather than half-run. Neither release-workflow run is the session's act, the dry run included: both wait at the release environment's human approval and record their dispatcher as the authorizer, so both dispatches and both approvals are handed to the driver via `human-runsheet` on every harness. The session itself touches no dispatch/isolation/gate surface. |
| `human-runsheet` | **runs** — writes one file (`RUNSHEET.md`) to the session's own scratch home; a local text write needs no `gh`, no dispatch, no isolation and no gate authority. No dispatch/isolation/gate surface. |
| `install` | **runs** — the turnkey install verb; needs `resident-rules-channel` §2.1, `skills-discovery` §2.2 and `install-mechanism` §2.10, all `supported`. Its scaffold write and pinned-binary acquisition need a write-capable, network-permitted posture → permission-posture preconditions (§2.8), stated in-session rather than half-run. It opens draft PRs only and escalates every human-gated step; no dispatch/isolation/gate surface. |
| `intake-desk` | **runs** — triage/classification is interactive text plus `gh` reads/writes; `gh` write verbs need the adopter's permission posture to allow them (§2.8) — a config precondition, not a gate degradation. Its judgment window and its duplicate-merge worker run at strong tier per [Execution model selection](#execution-model-selection); below that floor it queues the judgment work, never authors inline. |
| `pdfingest` | **runs** — local PDF ingestion, no dispatch/isolation/gate surface; the default posture allows local reads. Any outbound fetch or external-binary call is a permission-posture precondition (§2.8) → the skill states the blocked fetch in-session rather than silently skipping it. |
| `review-desk` | **runs** — the review **verdict** is text and is never degraded; posting the review and the draft→ready flip need `gh` writes → permission-posture precondition (§2.8). The review gate is upheld or the skill refuses; it never silently degrades. Strong-tier review dispatches and the ready-flip's strong-tier model follow [Execution model selection](#execution-model-selection). |
| `pr-review-desk` | **runs** — deprecated alias stub of `review-desk`: it holds no procedure and only redirects, so it degrades exactly as `review-desk` does |
| `pr-shepherd` | **runs on the IDE surface** — cloud background agents provide **native isolated git worktrees** (§2.9 `supported`), which is the one capability this skill treats as a floor. **Headless (`cursor-agent`): conditional on `[needs: live-install confirmation]`** — if the headless posture permits `git worktree add` (§2.8) it **runs**; if the sandbox blocks that ref-write it **refuses rather than drive the PR from the shared checkout**. Its watch loop needs no durable poll — the body states the periodic `gh pr view` read as the primary form and `capability:durable-monitor` only as an alternative, so the §2.6/§2.7 gap **degrades to the stated poll**, not to blindness. Discovery-mode fan-out (one shepherd per PR) **degrades: serial, one PR at a time, stated in-session** where headless parallel dispatch is unconfirmed (§2.5). Gates are unchanged: it never flips, merges or closes, and the security-gate carve-out is a refusal, never a degradation. *(Derived from this file's own capability rows plus the skill's declared needs — not a separate live measurement.)* |
| `session-coach` | **runs** — reads the session's own record (transcript, tool calls, subagent transcripts) and writes one coaching note outside any repository; no `gh`, no dispatch, no isolation and no gate authority. Where the note's location is one the permission posture does not let it write (§2.8), that is a permission-posture precondition stated in-session — the note is never written into the repository instead. A piece of the record the session cannot read is marked as such in the note, per the body. No dispatch/isolation/gate surface.  *(Derived from the skill body and this harness's capability rows; not a live measurement.)* |
| `article-craft` | **runs** — draft and review local text. A fresh reader can perform the independent comprehension check. A single-session read is recorded as a self-check. |
| `prose-cadence` | **runs** — revise a supplied passage and compare it with the verified original in the same session. |
| `system-demo` | **runs** — authoring a storyboard and, when requested, a local static player is text/local-file work; it writes only within the session's own workspace, needs no `gh`, no dispatch, no isolation and no gate authority. No dispatch/isolation/gate surface. |
| `the-desk` | **runs** — coordination; its worker fan-out **degrades: serial with an in-session statement** if headless parallel dispatch is unconfirmed (§2.5); the review/merge gate is unchanged (the human merges). Isolation of dispatched implementers is delegated to `worker-desk` (below). The coordinator window and its brief-authoring fan-out follow [Execution model selection](#execution-model-selection). |
| `trace-path-to-live` | **runs** — read-only: it fetches each stream root, runs the existing `statusgen` and `deskboard` readers, and writes one self-contained page outside any repository; no dispatch, no isolation and no gate authority. The forge reads (fetch, open PRs, claims) need network and `gh` access; where the permission posture blocks one (§2.8), that reader is marked `could-not-check` on the page and stated in-session, never shown as empty. Where the page's location cannot be written, that is stated in-session; the page is never written into the repository instead.  *(Derived from the skill body and this harness's capability rows; not a live measurement.)* |
| `upgrade-assay` | **runs** — the dry-run-first order is the skill's own invariant and is never degraded; the apply step writes the tree and version pins → needs a write-capable posture, and where the posture blocks the write it states BLOCKED rather than half-applying (§2.8). No dispatch/isolation/gate surface beyond that. |
| `verify-desk` | **runs** — executes the Verify table and records **real command evidence** (`evidence-not-claims` intact); `gh` writes need the permission posture (§2.8). The evidence guarantee is never degraded. The floor-tier re-verify of a `gate: human` brief follows [Execution model selection](#execution-model-selection); the routine drain stays at the local session model and holds an `exec-tier: strong` brief that model cannot meet. |
| `worker-desk` | **runs on the IDE surface** — cloud background agents provide **native isolated git worktrees** (§2.9 `supported`), so the pool isolates each implementer as the floor requires. **Headless (`cursor-agent`): conditional on `[needs: live-install confirmation]`** — if the headless posture permits `git worktree add` (§2.8) so the skill can create its own isolated worktree (as on Claude Code), it **runs**; if the sandbox blocks that ref-write, per the no-isolation→refuse floor it **refuses rather than implement in the shared checkout** (the outcome Codex CLI hit). Dispatch gap → **degrades: the pool runs serially, one brief at a time, with an explicit in-session statement**. Isolation is never silently degraded. A strong-tier worker follows [Execution model selection](#execution-model-selection). |

**Floor check** — isolation: `worker-desk` **runs** on the IDE surface (native worktrees)
and, headless, either runs or **refuses** when it cannot isolate (never degrades).
Evidence: `verify-desk` **runs** with real evidence (never degraded). Review gates:
`review-desk` / `the-desk` uphold the gate, merge stays human (never degraded).
Dispatch (a convenience) degrades to serial-with-statement in `worker-desk` and
`the-desk` fan-out only where headless parallel dispatch is unconfirmed — the one
permitted degradation, always stated.

## Freshness

The broader documentary review is registered in `freshness.yaml`
(harness-portability/12). The rows marked `[needs: live-install confirmation]`
remain open for live smoke testing.

Interactive cadence was tested live on 2026-11-05 with Cursor CLI
`2026.11.05-86047df`. In a fresh cell with a disposable 45-second verify desk,
Cursor invoked `/loop` at boot. One shell approval let the timer start, and
two scheduled wakes reached the original chat without further input.
[Live test evidence](https://github.com/medici-finance/assay/pull/5521#validation)
