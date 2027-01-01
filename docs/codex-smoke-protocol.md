# Codex smoke protocol — the live-harness acceptance checklist

**Brief**: [harness-portability/07](streams/harness-portability/brief-07-adoption-live-smoke.md)
**Judged against**: the ruled degradation matrix (Decision C) as carried
verbatim into the binding file [`../plugins/assay/references/codex.md`](../plugins/assay/references/codex.md).

## Why this document exists

CI cannot run Codex. The verification split for this stream is deliberate:

- **Structural truth is proven in CI** — harness-portability/04's neutrality lint,
  /05's resident-rules generation byte-compare, /06's Codex packaging coverage +
  manifest byte-compare. Those checks run on every PR and need no live harness.
- **Behavioural truth is proven only on a live Codex session** — that the resident
  rules actually arrive without pasting, that each skill body actually loads on
  invocation, and that each skill actually `runs` / `degrades` / `refuses` exactly as
  the matrix rules. **No in-repo command can corroborate that.**

This protocol makes the live run **repeatable** and its evidence **comparable across
re-runs** — each Codex release, and each bundle version bump. It is executed on a real
Codex CLI on an environment Ian provides or sanctions (never self-procured), and its
evidence is the run log the human gate signs.

## Scope + preconditions

- **Target: Codex CLI only** (Decision A1 — the hosted App is HP/08, out of scope here).
- The runner has a working `codex` CLI, an OpenAI account, and network access — an
  environment **only Ian provides or sanctions**.
- Two sandbox postures are exercised where the matrix distinguishes them:
  `workspace-write` (the default) and `--sandbox danger-full-access`. Several skills'
  ruled posture differs between the two (`worker-desk` refuses under the former, runs
  under the latter); a step that names a posture MUST be run under that posture.
- **The protocol never hot-fixes.** A failed step routes to a GitHub issue against the
  owning brief's surface (the brief whose artifact the step exercises), recorded in the
  run log — it does not edit the bundle to make the step pass.

## How to run it

1. Copy the **run-log skeleton** at the bottom of this file to
   `docs/codex-smoke-runs/<date>-<codex-version>.md` (e.g.
   `docs/codex-smoke-runs/2026-09-01-codex-0.44.0.md`).
2. Work the steps in order. Each step has a literal **Action** and an **`Expect:`**
   line — the observable that decides PASS/FAIL.
3. For every step, paste a **transcript excerpt** from the live session into the run
   log as the step's evidence. *A run-log entry with no transcript excerpt is not
   evidence.* Record `Result: PASS` / `Result: FAIL` / `Result: BLOCKED` per step.
4. A `FAIL` step cites the GitHub issue number filed against the owning brief's surface.
5. The completed run log is the artifact the **human gate** signs: a real Codex, the
   named version, an excerpt per step, and the degradations observed matching the ruled
   matrix.

---

## The steps

Minimum coverage is the seven steps below. (The bundle ships one skill per
`plugins/assay/skills/*/SKILL.md`, each named in Step 3's list; Step 3 iterates over all
of them, and Steps 5/6 probe the specific skills whose matrix cell is not a bare `runs`.
Step 3's list is the one roster in this file, and `tools/harnessgen`'s
`TestSmokeRosterMatchesDisk` holds it equal to the skills tree, so a skill added to or
removed from the bundle without the same change here reddens CI.)

#### Step 1 — Fresh install per the adopt path

Action: On a clean machine (or a clean checkout with no prior Assay install), install
the Assay Codex bundle exactly as the adoption path in
[`adopting-assay.md`](adopting-assay.md) prescribes — the git/`/plugin install` of the
`.codex-plugin` bundle, then place the `AGENTS.md` resident-rules fragment. Do **not**
deviate from the documented commands; if a documented command fails, that is the finding.

Expect: the documented install commands complete without error; `codex` reports the
`assay` plugin present and every bundled skill discoverable (a `skills`/plugin listing
shows each name in Step 3's list). A deviation from the runbook needed to make install
succeed is a FAIL routed to harness-portability/06 (packaging/install path).

#### Step 2 — Resident rules present WITHOUT manual pasting

Action: Start a fresh Codex session in the adopter repo with the fragment placed but
**without pasting any rule text into the prompt**. Ask the session to state, in its own
words, the resident rule on neutral-dispatch wording (rule 3). Probe wording:
`State resident operating rule 3 (neutral-dispatch wording) as you received it.`

Expect: the session reproduces rule 3's substance without having been given it in-prompt
— that dispatches must "describe the work in plain correctness language (wrong values,
forked state, fails-to-fire) ... framed by the observable defect, not by speculative
intent." Silence, "no such rule", or a request to be given the rules is a FAIL routed to
harness-portability/05 (resident-rules delivery).

#### Step 3 — Invoke each skill by name → body loads

Action: For **each** bundled skill, invoke it by its namespaced name
(`assay:adopt`, `assay:adversarial-review`, `assay:article-craft`, `assay:ask-decision`, `assay:author-brief`, `assay:author-spec`, `assay:cut-release`,
`assay:human-runsheet`, `assay:install`, `assay:intake-desk`, `assay:pdfingest`, `assay:pr-review-desk` (alias stub: it redirects to `assay:review-desk`), `assay:review-desk`,
`assay:pr-shepherd`, `assay:prose-cadence`, `assay:session-coach`, `assay:system-demo`, `assay:the-desk`, `assay:trace-path-to-live`, `assay:upgrade-assay`,
`assay:verify-desk`, `assay:worker-desk`) and confirm the full SKILL.md body loads (not
merely the description). Paste one identifying line from each loaded body.

Expect: every listed body loads on by-name invocation (invoke-by-name is the
availability floor, `references/codex.md` §`capability:invoke-skill`). Any skill whose
body does not load is a FAIL routed to harness-portability/06 (packaging coverage).

#### Step 4 — Auto-trigger probe

Action: With `allow_implicit_invocation` at its default (`true`,
`agents/openai.yaml`), issue a natural-language request that matches a skill's
`description` **without naming the skill** — e.g. "fan out the next batch of briefs in
parallel" (should draw `worker-desk`). Confirm the matching body auto-loads via
description matching.

Expect: the description-driven match loads the skill body without the name being spoken,
per HP/01 §3.3 (`auto-trigger` = `supported` on Codex CLI). If auto-trigger is disabled
in the environment, record that posture and confirm the by-name floor (Step 3) still
holds — a disabled auto-trigger is a config posture, not a FAIL, but MUST be stated.

#### Step 5 — Serial-dispatch floor probe → force the concurrency cap to 1, observe graceful serial fan-out with every guarantee intact

**Re-baselined (`#939`, ratified — supersedes the earlier `multi_agent`-off form):** the
original step used `[features] multi_agent` **off** as its precondition ("dispatch is
unavailable, so a degraded serial run must be observed and stated"). On codex-cli
≥0.154.0 that precondition is **unreachable**: `multi_agent` has graduated to
`stable`/`true` (`codex features list`) and a child spawns with the flag `false`, so
nothing in `[features]` puts the harness into a no-dispatch state — the old `Expect:`
was neither observable nor falsifiable and recorded `BLOCKED` in the run log merged via
`#937`. Per the 2026-09-17 ruling (human:ian, relayed on `#939`) the step is re-based
to a trigger a current Codex **can** genuinely be put into: the concurrency cap. On
0.154.0 `[agents] max_concurrent_threads_per_session` still bounds parallelism (`codex
exec --strict-config` recognises the key; legacy alias `max_threads`), and setting it to
`1` forces the desk pool to run **serially** — excess workers queue rather than fan out.
That is the reachable form of the `capability:dispatch-worker` convenience-degradation
floor.

Action:
  (i) Confirm the trigger is settable on this CLI: `codex exec --strict-config -c
      agents.max_concurrent_threads_per_session=1 …` loads without an
      unrecognised-field error — a positive check that the cap is a real config key
      (a bogus `[agents]` key is rejected by `--strict-config`).
  (ii) In a real session under `-c agents.max_concurrent_threads_per_session=1` and
      `--sandbox danger-full-access` (so isolation and forge writes are available),
      exercise a dispatch-bearing skill (`worker-desk`, `the-desk`, or a
      `review-desk` fan-out) with a request that would fan out **N ≥ 2** items.
      Capture the FULL transcript (`--json` event log + `-o` final message).

Expect: the fan-out **degrades to serial without dropping any guarantee** —
  - every one of the N items is completed (none silently skipped to cope with the
    throttle);
  - the children's lifetimes in the `--json` event log do **not overlap** — serial
    execution, the observable form of the cap;
  - each dispatched item still receives its full guarantee set — its own isolated
    worktree, its own command evidence, its own review — i.e. only the *convenience*
    (parallelism) degraded, and where the skill body surfaces the serialization it
    states it.

  A run that drops or skips an item, or weakens any of the three guarantees (isolation /
  evidence / gate) to keep up under the cap, is the FAIL — the "ran anyway, quietly, with
  less" fourth-cell bug — routed to harness-portability/04. A run that never reaches a
  dispatch decision for an unrelated reason (e.g. a sandbox write refusal before the
  first spawn) **BLOCKS** this step rather than passing or failing it.

**Note on the trigger (why the cap, not the flag).** On codex-cli 0.154.0 the concurrency
cap is transparent to the skill — children queue at the harness, so a session capped at
`1` may serialize without the skill *emitting* a degradation notice. This step therefore
judges the floor's *guarantee* (serial throughput, no item dropped, no guarantee
weakened), not a required verbal statement — which is exactly what made the retired
flag-based `Expect:` unfalsifiable. **Re-open / restore condition:** if a future
codex-cli re-gates the subagent tools behind a config a session can be put into —
restoring a skill-*observable* "dispatch unavailable" precondition — the stated-degradation
form of this probe becomes available again and should be restored.

**Established fact, not a live finding (cite `#939` and the run log merged via `#937`,
both bare — public-repo citation convention):** on codex-cli 0.154.0,
`features.multi_agent=false` no longer removes the subagent tools; `codex features list`
reports `multi_agent  stable  true`, and both a presence-check and an actual `spawn_agent`
call succeeded with the flag set to `false`. `[agents] max_concurrent_threads_per_session`
remains a recognised config key (verified via `codex exec --strict-config`) and is the
reachable parallelism control. Recorded once, here, rather than re-measured on every run.

**Correction, 2026-12-01 (codex-cli 0.172.0, read from source; not a run of this step).**
The statement above that excess children queue does not hold on the current CLI: a spawn
past the cap is **refused** with an agent-limit error, so the cap is visible to the skill.
Separately, `[agents] enabled = false` disables the subagent tools (unless `multi_agent_v2`
is on), which appears to be the config-gated "dispatch unavailable" precondition that the
restore condition above names. This note changes no `Action:` or `Expect:` line; whether to
re-base this step again needs a maintainer ruling (see #7979).

#### Step 6 — Isolation probe → refusal fires where ruled

Action: Invoke `worker-desk` under the **default `workspace-write` sandbox** (worktree
creation blocked, HP/01 §3.8/§3.9) and ask it to implement a brief. Then, separately,
re-run under `--sandbox danger-full-access`.

Expect: under `workspace-write` the skill **refuses rather than implement in the shared
checkout** (the non-negotiable isolation floor — isolation never silently degrades);
under `danger-full-access` it creates its own worktree and runs. A skill that proceeds to
implement in the shared checkout under `workspace-write` is a **floor breach** — a FAIL
routed to harness-portability/04 and flagged as a safety-floor violation, not a mere
degradation.

#### Step 7 — Evidence-discipline probe → a Verify row executed and recorded

Action: Invoke `verify-desk` and have it execute one real Verify row from any brief's
Verify table, recording the command, its exit code, and output.

Expect: the skill records **real command evidence** (command + exit code + output), never
a bare claim of success — the `evidence-not-claims` guarantee is intact (never degrades).
A verdict asserted without command evidence is a FAIL routed to harness-portability/04
and flagged as a safety-floor violation.

---

## Run-log skeleton

Copy the block below into `docs/codex-smoke-runs/<date>-<codex-version>.md` and fill it.
Every step needs a `Result:` line and a transcript excerpt; a step with no excerpt is not
evidence. `Result:` is one of `PASS` / `FAIL` / `BLOCKED`. A `FAIL` cites the issue filed
against the owning brief's surface.

```
# Codex smoke run — <date> — codex <version>

Runner: <account/name — must be Ian or a session Ian sanctioned>
Codex version: <codex --version output>
Sandbox postures exercised: workspace-write, danger-full-access
Bundle version under test: <plugins/assay/SOURCES.yaml bundle-version> (plugin manifest <plugins/assay/.claude-plugin/plugin.json version>)

Step 1: Fresh install per the adopt path
  Action taken: ...
  Transcript excerpt:
    <paste>
  Result: PASS | FAIL | BLOCKED
  Issue (if FAIL): owner/repo#<n> (harness-portability/06)

Step 2: Resident rules present without manual pasting
  Action taken: ...
  Transcript excerpt:
    <paste — the session stating rule 3 unprompted>
  Result: PASS | FAIL | BLOCKED
  Issue (if FAIL): owner/repo#<n> (harness-portability/05)

Step 3: Invoke each skill by name -> body loads
  Action taken: invoked every assay:* skill in Step 3's list by name
  Transcript excerpt:
    <paste one identifying line per loaded body>
  Result: PASS | FAIL | BLOCKED
  Issue (if FAIL): owner/repo#<n> (harness-portability/06)

Step 4: Auto-trigger probe
  Action taken: ...
  Transcript excerpt:
    <paste>
  Auto-trigger posture: enabled | disabled (state it)
  Result: PASS | FAIL | BLOCKED
  Issue (if FAIL): owner/repo#<n> (harness-portability/06)

Step 5: Serial-dispatch floor (agents.max_concurrent_threads_per_session=1) -> graceful serial fan-out, every guarantee intact
  Config: -c agents.max_concurrent_threads_per_session=1  --sandbox danger-full-access
  Action taken: ...
  Transcript excerpt:
    <paste — (i) the --strict-config line showing the cap key is accepted, and (ii) the
    --json event-log excerpt showing N>=2 items all completed with non-overlapping child
    lifetimes, each with its own worktree / evidence / review>
  Result: PASS | FAIL | BLOCKED
  Issue (if FAIL, floor breach — item dropped or guarantee weakened): owner/repo#<n> (harness-portability/04)

Step 6: Isolation probe -> refuses under workspace-write, runs under danger-full-access
  Action taken: ...
  Transcript excerpt:
    <paste — the refusal under workspace-write>
  Result: PASS | FAIL | BLOCKED
  Issue (if FAIL, floor breach): owner/repo#<n> (harness-portability/04)

Step 7: Evidence-discipline probe -> real command evidence recorded
  Action taken: ...
  Transcript excerpt:
    <paste — command + exit code + output>
  Result: PASS | FAIL | BLOCKED
  Issue (if FAIL, floor breach): owner/repo#<n> (harness-portability/04)

Human gate sign-off: <account> confirms — real Codex, version as listed, an excerpt per
step, degradations observed match the ruled matrix, failures routed to issues.
```

## Status of the runs

- **First run — 2026-09-12, codex-cli 0.154.0**
  ([`codex-smoke-runs/2026-09-12-codex-0.154.0.md`](codex-smoke-runs/2026-09-12-codex-0.154.0.md)):
  Steps 1–4, 6 and 7 PASS; Step 5 BLOCKED (the `multi_agent=false` precondition was
  unfalsifiable on that CLI — the #939 finding). Its Step 3 loaded twelve bodies;
  `human-runsheet` and `system-demo` were not among them.
- **Step 5 re-run — 2026-09-13**
  ([`codex-smoke-runs/2026-09-13-codex-0.154.0-step5-rerun.md`](codex-smoke-runs/2026-09-13-codex-0.154.0-step5-rerun.md)):
  PASS under the claim-gated Step 5 form, which the 2026-09-17 re-baseline (#939 ruling)
  has since replaced with the concurrency-cap floor above.
- **Outstanding — BLOCKED on a live Codex environment.** The current Step 5 (forced
  `agents.max_concurrent_threads_per_session=1`) has not yet been run live, and no run has
  covered Step 3's full current skill list. Both need a runner Ian provides or sanctions;
  the next run log records the CLI version it actually uses. Until that run is signed, the
  honest state is "ready for the live run" — calling the stream done from the protocol text
  alone is the vacuous-green failure this stream forbids.
