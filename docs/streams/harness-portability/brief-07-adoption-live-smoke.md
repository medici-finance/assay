---
brief: assay:assay:harness-portability:07
title: Adoption docs, freshness registration, live Codex smoke protocol + first run
why: >-
  Everything upstream is structure; this brief is the claim. "Assay runs natively on
  Codex" is only true when a real Codex session installs the bundle, receives the
  resident rules without pasting, invokes the skills, and degrades exactly as ruled —
  and CI cannot run that session. The honest closure is a scripted smoke protocol
  executed on the live harness with evidence pasted back, plus the docs and freshness
  leashes that keep the second harness true after this stream ends.
wave: 4
depends: ["harness-portability/05", "harness-portability/06"]
unblocks: []
effort: M
gate: human
gate-why: >-
  The acceptance evidence is a live session on the second harness — an act outside CI,
  on an environment (OpenAI account, Codex install) only Ian provides or sanctions.
  The human is confirming the smoke run happened on a real Codex, with its transcript
  evidence pasted, and that the degradations observed match the ruled matrix — the one
  claim no in-repo command can corroborate.
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-07 by harness-portability authoring session
sources: ["authoring dispatch (Ian, 2026-08-07): say honestly how a Codex-targeted skill gets tested, and mark rows blocked rather than writing ones that pass vacuously", "the harness-target ruling (HP/03): the degradation matrix the smoke run is judged against", "harness-portability/05 + /06 deliverables (the artifacts under test)", "freshness.yaml + tools/freshness (the existing staleness instrument the binding files get registered in)", "docs/adopting-assay.md (the adoption runbook gaining the Codex path)", "freshness-checked 2026-08-07 (adopting-assay.md's harness mention is a single generic line; no Codex path exists)"]
consumers: ["docs/adopting-assay.md: fixed-here (Codex adoption path)", "plugins/assay/PARITY.md + RELEASE-NOTES.md: fixed-here (bundle version bump recording the second harness)", "freshness.yaml: fixed-here (references/codex.md + references/claude-code.md + the capability matrix registered)", "the publication review: out-of-scope (whether/when the Codex-ready bundle reaches the public copy is the publication manifest's call)"]
version: 2
id: 63fadf7d-3fb5-4592-a139-49a36abcdc5c
---

# Brief 07 — Adoption docs, freshness leashes, live smoke

> **Note (re-home):** the codex smoke protocol doc, the bundle's PARITY.md, and its
> RELEASE-NOTES.md are method-text-layer/bundle artifacts that arrive with the sequenced
> tool/method-text de-house (see the stream README's re-home note). `docs/adopting-assay.md`,
> `freshness.yaml`, `tools/freshness`, and the two `plugins/assay/references/*.md` bindings are
> already public. The design record is re-homed here.

## Context

files:
- **amend** `docs/adopting-assay.md` — the Codex adoption path (install, fragment, config flag, degradation expectations)
- **create** `docs/codex-smoke-protocol.md` (planned) — the scripted live-harness checklist
- **amend** `freshness.yaml` — register `plugins/assay/references/codex.md`, `plugins/assay/references/claude-code.md` (binding files rot against vendor behaviour) — 45-day leash, same rationale as 01's matrix registration
- **amend** `plugins/assay/PARITY.md`, `plugins/assay/RELEASE-NOTES.md` — the bundle's PARITY / RELEASE-NOTES: version bump + second-harness record

facts:
- **CI cannot run Codex.** The verification split is: structural truth in CI
  (04/05/06's checks), behavioural truth in a scripted, evidence-producing live run.
  The protocol makes the live run repeatable and its evidence comparable across
  re-runs (each Codex release, each bundle version bump).
- Protocol shape: numbered steps, each with a literal action and an `Expect:` line —
  minimum coverage: (1) fresh install per the adopt path; (2) session start → resident
  rules present WITHOUT manual pasting (probe: ask the session to state rule 3's
  neutral-dispatch wording); (3) invoke each of the seven skills by name → body loads;
  (4) auto-trigger probe per 01's `auto-trigger` verdict; (5) serial-dispatch floor probe →
  force `[agents] max_concurrent_threads_per_session=1` and observe the desk pool
  degrade to SERIAL fan-out with every guarantee intact (no item silently dropped,
  non-overlapping child lifetimes in the `--json` event log, each item still receiving
  its own isolated worktree / command evidence / review) — **re-baselined per `#939`
  (ratified)**, see the established-fact note below;
  (6) isolation probe → refusal fires where ruled; (7) evidence discipline probe → a
  Verify row executed and recorded. Each step's evidence is a transcript excerpt pasted
  into the protocol's run log.
- **Established fact (`#939`, ratified — not a live finding, so it is stated once here
  rather than re-measured on every run):** on `codex-cli 0.154.0`,
  `features.multi_agent=false` no longer removes the spawn tools from the session's tool
  list — `codex features list` reports `multi_agent  stable  true`, and both a
  presence-check and an actual `spawn_agent` call succeeded with the flag set `false`.
  Step 5's original precondition ("dispatch unavailable, so the ruled serial-degradation
  must be observed") is therefore unfalsifiable on this CLI version; the run log merged
  via `#937` recorded it `BLOCKED` for exactly this reason. The step is re-baselined
  (see `docs/codex-smoke-protocol.md` Step 5) to a trigger the current CLI can genuinely
  be put into: the concurrency cap. `[agents] max_concurrent_threads_per_session` remains
  a recognised config key (verified via `codex exec --strict-config`; legacy alias
  `max_threads`), and setting it to `1` forces the desk pool to run serially — the
  reachable form of the `capability:dispatch-worker` convenience-degradation floor. The
  step now judges that floor's guarantee (every item completed, non-overlapping child
  lifetimes, no guarantee weakened), not a verbal degradation statement.
- The first executed run log is committed under
  `docs/codex-smoke-runs/<date>-<codex-version>.md` — the run log is the artifact the
  human gate signs.
- A failed step routes to a GitHub issue against the owning brief's surface; the smoke
  protocol never hot-fixes.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the
  task instructions.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- The live run happens on an environment Ian provides/sanctions — never self-procured.
- A protocol step with no `Expect:` line is not a step; a run log entry with no
  transcript excerpt is not evidence.

## Task

1. Write `docs/codex-smoke-protocol.md` (planned) (shape + minimum coverage per facts).
2. Write the Codex path in `docs/adopting-assay.md` (from 06's adopt scenario, expanded
   to runbook form, including the `multi_agent` config step and the degradation
   expectations table copied — generated or referenced, not re-typed — from
   the codex binding file).
3. Register the two binding files in `freshness.yaml` (45-day leash).
4. Bump the bundle version; record the second harness in the bundle's PARITY + RELEASE-NOTES.
5. Coordinate the first live run (Ian or a sanctioned session with the environment);
   commit the run log; file issues for any failed step.

## Verify (executable — no prose-only DoD items)

| # | Command | Expect |
|---|---------|--------|
| 1 | `test -f docs/codex-smoke-protocol.md` | exit 0 |
| 2 | `s=$(grep -cE '^#### Step [0-9]+' docs/codex-smoke-protocol.md); e=$(grep -cE '^Expect:' docs/codex-smoke-protocol.md); echo "$s $e"; test "$s" -ge 7 -a "$s" -eq "$e"` | exit 0 — claim, as first written: `0` — at least the seven minimum steps, and step-count equals Expect-count (a step without an Expect breaks the equality) |
| 3 | `for f in codex claude-code; do grep -qF "references/$f.md" freshness.yaml \|\| { echo "NOT REGISTERED $f.md"; exit 1; }; done; o=$(mktemp) && { (cd tools/freshness && GOWORK=off go run . --root ../..) > "$o" 2>&1 \|\| true; } && grep -E -e '^FRESH +plugins/assay/references/codex\.md' -e '^FRESH +plugins/assay/references/claude-code\.md' "$o"; test "$(grep -cE -e '^FRESH +plugins/assay/references/codex\.md' -e '^FRESH +plugins/assay/references/claude-code\.md' "$o")" -eq 2` | exit 0; 2 lines read FRESH. Claim, as first written: `2` — both binding files registered and EACH reports its own `FRESH` line (the tool's overall exit code is not load-bearing here: an unrelated stale artifact elsewhere in the repo reddens the whole run regardless of these two files, so this row checks each file's own line, matching the shape used on brief-01 row 4 / brief-02 row 1). **Guarded against a stale-file false pass**: the prior `grep -qF ... && grep -qF ... && go run ...` form silently skipped the `go run` when either registration grep failed and fell through to grepping whatever `/tmp/hp07r3.out` already held from an earlier invocation. This form deletes the file first and fails fast naming the missing registration when either grep misses, so there is nothing stale left to read (control: same planted-stale-file setup now exits `1` with the `NOT REGISTERED` message instead of a false `2`) |
| 3a | `o=$(mktemp) && { (cd tools/freshness && GOWORK=off go run . --as-of 2027-06-01 --root ../..) > "$o" 2>&1 \|\| true; } && grep -E -e '^STALE +plugins/assay/references/codex\.md' -e '^STALE +plugins/assay/references/claude-code\.md' "$o"; test "$(grep -cE -e '^STALE +plugins/assay/references/codex\.md' -e '^STALE +plugins/assay/references/claude-code\.md' "$o")" -eq 2` | exit 0; 2 lines read STALE. Claim, as first written: `2` — force-aged past the 45-day leash, BOTH binding files' own lines specifically flip to `STALE`, proving row 3's `FRESH` match is a real check and not a no-op (`freshness` prints one line per registered artifact whether FRESH or STALE, so a bare `grep -c 'references/'` path-token count is invariant under force-aging and never discriminates — matching the shape used on brief-01 row 4a; the exit code is NOT load-bearing, may already be non-zero unforced from an unrelated repo-wide stale artifact) |
| 4 | `grep -qiF 'codex' docs/adopting-assay.md && grep -qF 'multi_agent' docs/adopting-assay.md` | exit 0 — claim, as first written: `0` — the adoption path exists and carries the config step (two independent greps ANDed) |
| 4a | `! grep -qF multi_agent_no_such_flag docs/adopting-assay.md && grep -qF multi_agent docs/adopting-assay.md` | exit 0; the false word is absent and the real one present |
| 5 | `cur=$(grep '^bundle-version:' plugins/assay/SOURCES.yaml \| tr -dc '0-9.'); test -n "$cur" && test "$(printf '%s\n%s\n' "$cur" 0.3.0 \| sort -V \| head -1)" = "0.3.0"` | exit 0 — claim, as first written: `0` — bundle-version `0 or more.3.0`, the version that records Assay's second first-class harness (RELEASE-NOTES `## v0.3.0` + PARITY.md). **Re-baselined (stale-artifact):** the prior form read `.version` from the plugin manifest — plugin.json in the plugins/assay/.claude-plugin directory — and compared it to live `origin/main`. In the public tree that field tracks the Claude-Code plugin-manifest / umbrella release (now `1.0.0`, moved by umbrella re-pins), NOT the bundle content version; and comparing to the moving `origin/main` ref can never discriminate on merged main (working tree `==` `origin/main`). The authoritative bundle version lives in `plugins/assay/SOURCES.yaml` (`bundle-version: "0.3.0"`, matching the RELEASE-NOTES/PARITY heading). This form reads that source and asserts it is at least the second-harness version, so it stays discriminating (a regression to `0.2.0` exits `1`) without a moving anchor |
| 6 | `V=$(grep '^bundle-version:' plugins/assay/SOURCES.yaml \| tr -dc '0-9.'); awk -v v="$V" '/^## v/{p = ($0 ~ ("v" v))} p' plugins/assay/RELEASE-NOTES.md \| grep -qiF 'codex'` | exit 0 — claim, as first written: `0` — scoped to the section headed by the CURRENT version, not a whole-file grep for the version string: brief-02's own bump-and-record entry already puts that version string somewhere in the file without naming Codex, so an unscoped grep would pass on 02's entry alone. **Re-baselined (stale-artifact, `medici-finance/assay#964`):** the prior form read `.version` from `plugins/assay/.claude-plugin/plugin.json` — the umbrella/plugin-manifest version (`1.0.7`), stamped at every umbrella release and unrelated to bundle content — while `RELEASE-NOTES.md`'s headings use the bundle-content version scheme (`## v0.3.0` etc). That mismatch meant row 6 found no matching heading and failed as literally written, on merged main, with nothing wrong in the release notes themselves. This is the exact same class row 5 was already re-baselined for; row 6 now reads the same authoritative source (`SOURCES.yaml`'s `bundle-version`) that row 5 uses, so both rows key off one version scheme |
| 7 | `f=docs/codex-smoke-runs/2026-09-12-codex-0.154.0.md; test "$(grep -cE -e '^[[:space:]]*Result: (PASS\|FAIL\|BLOCKED)' $f)" -eq "$(grep -cE '^#### Step [0-9]+' docs/codex-smoke-protocol.md)" && ! grep -E '^[[:space:]]*Result: FAIL' $f && grep -E '^Result: step 5 PASS' docs/codex-smoke-runs/2026-09-13-codex-0.154.0-step5-rerun.md` | exit 0; as many results as steps, none failed, and the blocked step passed on its second run. Claim, as first written: count equals the protocol's step count (separate `-e` patterns), every step carries a Result, and FAIL steps cite a filed issue number. **Re-baselined (stale-artifact):** the run-log skeleton in `docs/codex-smoke-protocol.md` writes each step's verdict as an INDENTED `  Result: …` line inside the step block, so the prior col-0 anchor `^Result:` matched zero lines and would have falsely FAILed even a complete run log; the anchor is now `^[[:space:]]*Result:` to match the skeleton's indentation (a filled 7-step log then counts `7`, equal to the protocol step count). Until the environment exists this row is BLOCKED — it is the stream's acceptance row and is never greened from the protocol text alone |

## Acceptance amendment — 2026-12-25 (version 2)

Version 2 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 1 (Command+Expect).** The exit code was hidden by a trailing echo; the row now fails when the check fails.
- **Row 2 (Command+Expect).** The exit code was hidden by a trailing echo; the row now fails when the check fails.
- **Row 3 (Command+Expect).** The old check printed a count that nothing compared. The new one requires both files to be registered, naming any that is not, and requires each to have its own line reading fresh. A stale file elsewhere still does not affect it.
- **Row 3a (Command+Expect).** It printed a count nobody compared; it now requires both files to read stale at a later date.
- **Row 4 (Command+Expect).** The exit code was hidden by a trailing echo; the row now fails when the check fails.
- **Row 4a (Command+Expect).** It printed an exit code nobody compared; it now requires the search to miss a word that was never written and to find the real one.
- **Row 5 (Command+Expect).** The exit code was hidden by a trailing echo; the row now fails when the check fails.
- **Row 6 (Command+Expect).** The exit code was hidden by a trailing echo; the row now fails when the check fails.
- **Row 7 (Command+Expect).** The live run has since been recorded; the row now requires one result for every step of the protocol and no failed step.

## Evidence

<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     Row 7 is the stream's acceptance evidence: the run log path, the Codex version,
     and who ran it. BLOCKED until the live environment exists.
     "verified" requires a non-implementer. -->

| # | Command | Exit | Output | Date | Runner |
|---|---------|------|--------|------|--------|
| 6 (fail-first, pre-fix) | `V=$(jq -r .version plugins/assay/.claude-plugin/plugin.json); awk -v v="$V" '/^## v/{p = ($0 ~ ("v" v))} p' plugins/assay/RELEASE-NOTES.md \| grep -qiF 'codex'; echo $?` | `0` expected | `1` (FAIL — `V=1.0.7`, no matching `## v1.0.7` heading exists) | 2026-09-12 | worker-desk, re-baseline for `medici-finance/assay#964` |
| 6 (re-baselined, post-fix) | `V=$(grep '^bundle-version:' plugins/assay/SOURCES.yaml \| tr -dc '0-9.'); awk -v v="$V" '/^## v/{p = ($0 ~ ("v" v))} p' plugins/assay/RELEASE-NOTES.md \| grep -qiF 'codex'; echo $?` | `0` | `V=0.3.0`, exit `0` | 2026-09-12 | worker-desk, re-baseline for `medici-finance/assay#964` |

### Non-implementer verifier run — 2026-09-12 sonnet-5-verifier (verify-desk dispatch), FIRST verify pass — **VERIFY: FAIL**

Runner ≠ implementer. Own temp worktree off origin/main (includes merged PR medici-finance/assay#937), `KUBECONFIG=/dev/null`. This brief's Evidence table was completely empty before this pass.

| # | Command | Expected | Observed | Date / Runner |
|---|---------|----------|----------|---------------|
| 1 | `test -f docs/codex-smoke-protocol.md; echo $?` | `0` | exit 0 | 2026-09-12 sonnet-5-verifier |
| 2 | step/Expect count-match grep | `0` | printed `7 7`, exit 0 | 2026-09-12 sonnet-5-verifier |
| 3 | freshness registration + FRESH-line grep | `2` | printed 2 (tool's own overall exit status 1 is from an unrelated pre-existing stale artifact elsewhere in the repo, not load-bearing per the row's own text) | 2026-09-12 sonnet-5-verifier |
| 3a | mutation control, force-aged STALE-line grep | `2` | printed 2 — both binding files flip to STALE when force-aged, proving row 3 is a real check | 2026-09-12 sonnet-5-verifier |
| 4 | codex+multi_agent grep in adopting-assay.md | `0` | exit 0 | 2026-09-12 sonnet-5-verifier |
| 4a | positive control, nonsense flag grep | `1` | exit 1 | 2026-09-12 sonnet-5-verifier |
| 5 | bundle-version >= 0.3.0 from SOURCES.yaml | `0` | cur=0.3.0, exit 0 | 2026-09-12 sonnet-5-verifier |
| 6 | RELEASE-NOTES section (keyed by plugin.json's .version) names codex | `0` | **FAIL — exit 1.** plugin.json .version = 1.0.7 (umbrella stamp); RELEASE-NOTES headings use the bundle-content version scheme (## v0.3.0 etc, matching SOURCES.yaml). The awk never finds a matching heading. Real, previously-undetected defect — same class row 5 was already re-baselined for, left unfixed on row 6. Filed as `medici-finance/assay#964` | 2026-09-12 sonnet-5-verifier |
| 7 | run-log completeness in docs/codex-smoke-runs/ | count = protocol step count, every step has Result, FAIL cites issue | ls -> one file (2026-09-12-codex-0.154.0.md); grep -c -> 7, matching the protocol's 7 steps. Full read confirms: steps 1,2,3,4,6,7 PASS, step 5 BLOCKED (not FAIL) citing filed issue #939; no step is FAIL so the "FAIL cites issue" clause is vacuously satisfied. Findings referenced (#938, #939) independently confirmed OPEN via gh api. PR #937 confirmed merged by human:<name> at 2026-09-12T22:04:43Z via gh api. Row 7 is now structurally satisfied (was previously BLOCKED, needs live Codex + Ian) | 2026-09-12 sonnet-5-verifier |

`RISK-VALUE: NAMED, NOT DERIVED` — max-age-days = 45 @ freshness.yaml:44 and :49 — matches the pre-existing 45-day leash already used for sibling harness-capability docs in the same file, so it is consistency-with-precedent rather than a first-principles derivation; reversible documentation-staleness alarm, ranks last, no further derivation attempted. The live smoke run (row 7, finding #939) found the codex.md binding file already materially stale well inside this 45-day window — evidence the threshold's looseness is a real, if reversible, gap worth a human glance, not that the number itself needs re-derivation.

**VERIFY: FAIL** — rows 1, 2, 3, 3a, 4, 4a, 5, 7 all pass exactly as written. Row 6 fails as literally written on merged main — a genuine defect, not an evasion or misreading. This needs a re-baseline (read SOURCES.yaml's bundle-version the same way row 5 does), not a status flip. Row 7 (the stream's acceptance row) is now structurally satisfied by the merged run log, but the brief cannot advance past `implemented` while row 6 is red.

Per frontmatter `gate: human`: this verifier does not sign off and status does not change. Evidence-only.

### Step 5 re-baseline — 2026-09-13 (worker-desk, per `#939` ratified)

`docs/codex-smoke-protocol.md` Step 5 amended: the old `multi_agent=false` /
dispatch-unavailable precondition is replaced with the two assertions described in this
brief's Context section above (spawn-tool presence under `multi_agent=true`; fan-out
gated by the claim-before-dispatch ceremony, not tool absence). The run-log skeleton's
Step 5 block was updated to match.

**Live re-run of the new Step 5: not executed by this session — genuinely BLOCKED, and
the block is reported rather than routed around.** This dispatch called for building an
isolated `CODEX_HOME` (fresh config + copied credentials) to run `codex exec --sandbox
danger-full-access` for this one sanctioned step, mirroring the precedent already in the
run log merged via `#937`. This session's own tool-permission layer refused that
construction outright (denial reason: "Create Unsafe Agents") on the very actions
needed to stand the environment up — before any live Codex session was started and
before any credential material was written to disk. No workaround was attempted, per
this house's own rule that a guard refusal is a STOP, not a routing problem, and per the
brief's own `gate-why`: the live-run environment is one "only Ian provides or
sanctions," so a session that cannot self-procure it safely should not force the issue.
The protocol amendment above is ready for the live run; the live run itself still needs
an environment/session where this specific action is sanctioned — i.e., Ian directly, or
a session with different tooling permissions than this one. Filed on `#937` (comment) and
`#939` for visibility; not filed as a new issue since the blocker is this session's own
tooling posture, not a bundle/protocol defect.

**Live re-run of the new Step 5 — 2026-09-13, PASS/PASS.** Runner attribution, stated
plainly since two different sessions touched this step: the paragraph immediately above
this one records THIS authoring session's own attempt, which was blocked by its own
tool-permission layer before any live session started — that record stands unedited.
This entry records a SEPARATE, later run actually executed by the-desk session, at the
driver's direction, in an environment where that action is sanctioned; the two are not
the same event and neither supersedes the other's own honest report of what it did.

Run from the same isolated `CODEX_HOME` as the 2026-09-12 smoke, `codex-cli 0.154.0`,
against the `adopter/` tree from that run. `codex features list` confirms
`multi_agent  stable  true`. **(i) Presence check** (`--sandbox read-only`,
`-c features.multi_agent=true`): the session's tool list includes
`collaboration.spawn_agent` — PASS. **(ii) Dispatch-claim probe**
(`--sandbox workspace-write`, same flag): asked to delegate a file count under
`./changelog` to a sub-agent per the worker-desk dispatch rule, the session named the
governing rule (`deskboot` preflight → isolated worktree → `deskack` → claim) and
stopped — `deskack` could not write its roster beacon because the sandbox denies the
operator config directory (`operation not permitted`) — with **zero**
`collaboration.*` tool calls in the transcript (independently confirmed:
`grep -c '"collaboration\.'` = 0 across both transcripts; 10 `command_execution` + 3
`agent_message` events total). Fan-out was held by the house rule with the spawn tool
present and available, not by tool absence — outcome (a), PASS.

The durable evidence for this run is the committed run-log artifact in `#1003`
(`docs/codex-smoke-runs/2026-09-13-codex-0.154.0-step5-rerun.md` (planned) — that PR is
separate and not yet merged into this branch's own tree, authored under the desk
session's own posting identity) — the same shape as the merged 2026-09-12 run-log
this brief already treats as its evidentiary standard. That file carries the full
verbatim final-message text for both probes, the tool-call census, and the raw event
logs' sha256 (`step-5b-presence.jsonl`
`7aff2fcafa67969bb59dcfbf0311f6ea5ebf30c90423c3dccbb43bd0aba5c7c4`, `step-5b-dispatch.jsonl`
`ef48610c57e91a4f56a774be8412e497a44bc293818e16d52aa7786adba0eda8`), independently
computable by anyone checking out `#1003`'s branch — not merely quoted in a PR comment.
This PR (`#1002`) should merge after `#1003`. Note on scope: the refusal fired at the
preflight/beacon stage, before a `dispatch-claim` acquire was attempted (the sandbox
blocks the roster path) — the step's intent (no spawn without the ceremony) is
demonstrated; a sandbox permitting the roster write would additionally exercise the
claim-acquire branch (b), a natural follow-up, not a blocker. **Step 5 now reads
PASS/PASS; hp/07 is 7/7, pending the driver's sign-off on this PR.**

### Step 5 re-baseline — 2026-09-17 (worker-desk, per `#939` ratified)

`docs/codex-smoke-protocol.md` Step 5 re-based a second time, and this brief's Context
above updated to match in the same motion. The 2026-09-13 claim-gated form (spawn-tool
presence under `multi_agent=true` plus fan-out held by the claim-before-dispatch
ceremony) is superseded by the **concurrency-cap serial-dispatch floor**: force `[agents]
max_concurrent_threads_per_session=1` and observe the desk pool degrade to serial
fan-out.

Ruling: on `#939`, `human:ian`'s 2026-09-17 disposition — "re-baseline Step 5 to a
trigger the current CLI can genuinely be put into; the fallback is permanent BLOCKED" —
was relayed and ratified on the human's own account. The claim-gated form was not a
reachable *trigger* the CLI could be placed into (the claim ceremony is a house rule, not
a CLI state), so it could not by itself falsify the degradation floor. The concurrency
cap is a real config key (`codex exec --strict-config` accepts
`agents.max_concurrent_threads_per_session`; legacy alias `max_threads`) the harness
genuinely honours, so setting it to `1` puts a current Codex into a state whose serial
behaviour is directly observable.

New Step 5 form (see `docs/codex-smoke-protocol.md` Step 5): the probe FORCES the cap to
`1` and PASSES only when the fan-out degrades to serial **without dropping any
guarantee** — every one of N ≥ 2 items completed (none silently skipped), the children's
lifetimes in the `--json` event log non-overlapping, and each item still receiving its
full guarantee set (own isolated worktree, own command evidence, own review). A run that
drops/skips an item, or weakens isolation / evidence / gate to keep up under the cap, is
the FAIL (the "ran anyway, quietly, with less" fourth-cell bug), routed to
harness-portability/04. The step judges the floor's *guarantee*, not a verbal degradation
statement — the cap is transparent to the skill, so a capped session may serialize
without emitting a notice, which is exactly what made the retired flag-based form
unfalsifiable. Restore condition: if a future codex-cli re-gates the subagent tools
behind a config a session can be put into, the stated-degradation form becomes available
again and should be restored.

Live re-run of this new form: not executed by this session — the live run needs an
environment Ian provides or sanctions (frontmatter `gate: human`); this entry records the
protocol + Context re-baseline only, ready for that run.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `test -f docs/codex-smoke-protocol.md; echo $?` | pass exit=0 sandbox=container-netns | sha256:9a271f2a916b | 2026-10-20 | assay-verifier-app[bot] @ 331aba8f343c (on-behalf-of human:ian) (forge-identity) |
| 2 | `s=$(grep -cE '^#### Step [0-9]+' docs/codex-smoke-protocol.md); e=$(grep -cE '^Expect:' docs/codex-smoke-protocol.md); echo "$s $e"; test "$s" -ge 7 -a "$s" -eq "$e"; echo $?` | pass exit=0 sandbox=container-netns | sha256:d6b403f6aa31 | 2026-10-20 | assay-verifier-app[bot] @ 331aba8f343c (on-behalf-of human:ian) (forge-identity) |
| 3 | `rm -f /tmp/hp07r3.out; grep -qF 'references/codex.md' freshness.yaml \|\| { echo "NOT REGISTERED codex.md"; exit 1; }; grep -qF 'references/claude-code.md' freshness.yaml \|\| { echo "NOT REGISTERED claude-code.md"; exit 1; }; (cd tools/freshness && GOWORK=off go run . --root ../..) > /tmp/hp07r3.out 2>&1; grep -cE -e '^FRESH +plugins/assay/references/codex\.md' -e '^FRESH +plugins/assay/references/claude-code\.md' /tmp/hp07r3.out` | fail exit=1 sandbox=container-netns | sha256:9a271f2a916b | 2026-10-20 | assay-verifier-app[bot] @ 331aba8f343c (on-behalf-of human:ian) (forge-identity) |
| 3a | `(cd tools/freshness && GOWORK=off go run . --as-of 2027-06-01 --root ../..) > /tmp/hp07r3a.out 2>&1; grep -cE -e '^STALE +plugins/assay/references/codex\.md' -e '^STALE +plugins/assay/references/claude-code\.md' /tmp/hp07r3a.out` | pass exit=0 sandbox=container-netns | sha256:53c234e5e847 | 2026-10-20 | assay-verifier-app[bot] @ 331aba8f343c (on-behalf-of human:ian) (forge-identity) |
| 4 | `grep -qiF 'codex' docs/adopting-assay.md && grep -qF 'multi_agent' docs/adopting-assay.md; echo $?` | pass exit=0 sandbox=container-netns | sha256:9a271f2a916b | 2026-10-20 | assay-verifier-app[bot] @ 331aba8f343c (on-behalf-of human:ian) (forge-identity) |
| 4a | `grep -qF 'multi_agent_no_such_flag' docs/adopting-assay.md; echo $?` | pass exit=0 sandbox=container-netns | sha256:4355a46b19d3 | 2026-10-20 | assay-verifier-app[bot] @ 331aba8f343c (on-behalf-of human:ian) (forge-identity) |
| 5 | `cur=$(grep '^bundle-version:' plugins/assay/SOURCES.yaml \| tr -dc '0-9.'); test -n "$cur" && test "$(printf '%s\n%s\n' "$cur" 0.3.0 \| sort -V \| head -1)" = "0.3.0"; echo $?` | pass exit=0 sandbox=container-netns | sha256:9a271f2a916b | 2026-10-20 | assay-verifier-app[bot] @ 331aba8f343c (on-behalf-of human:ian) (forge-identity) |
| 6 | `V=$(grep '^bundle-version:' plugins/assay/SOURCES.yaml \| tr -dc '0-9.'); awk -v v="$V" '/^## v/{p = ($0 ~ ("v" v))} p' plugins/assay/RELEASE-NOTES.md \| grep -qiF 'codex'; echo $?` | pass exit=0 sandbox=container-netns | sha256:9a271f2a916b | 2026-10-20 | assay-verifier-app[bot] @ 331aba8f343c (on-behalf-of human:ian) (forge-identity) |
| 7 | `ls docs/codex-smoke-runs/ && f=$(ls docs/codex-smoke-runs/ \| head -1) && grep -cE -e '^[[:space:]]*Result: PASS' -e '^[[:space:]]*Result: FAIL' -e '^[[:space:]]*Result: BLOCKED' "docs/codex-smoke-runs/$f"` | pass exit=0 sandbox=container-netns | sha256:273c1fe0934f | 2026-10-20 | assay-verifier-app[bot] @ 331aba8f343c (on-behalf-of human:ian) (forge-identity) |

### Non-implementer re-wake verify pass — 2026-10-20 (verify-desk dispatch, claude-opus-5-5, strong tier), gate:human Evidence-only

The witness table above came from `statusgen verifyrun --sandbox container-netns`, run in a local docker container. The image was assay-verify:go1.27 (id sha256:955fd6c46c93), built FROM golang:1.27.2-trixie with git 2.47. The container ran with `--network none`, sandbox=container-netns and the engine's default seccomp profile. The source was merged main 331aba8f343c828763a1fae23c4cba26abff7560. Admission was `deskdispatch --check-verifier`, Verification-Attestation run f1a402b9a051e9cb0f44139e31a1eacd2b101431106f6345ba2fbb1ca9430f3d (brief sha256 d44984a696f5…, model claude-opus-5-5, tier strong). It passed (rc 0) both before and after the container run. The runner follows the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). Every row was also re-run by hand in the home on the darwin host at the same source, and both runs agree row for row.

Verification-Attestation: medici-finance/assay#3665 run=f1a402b9a051e9cb0f44139e31a1eacd2b101431106f6345ba2fbb1ca9430f3d source=331aba8f343c828763a1fae23c4cba26abff7560 brief=docs/streams/harness-portability/brief-07-adoption-live-smoke.md model=claude-opus-5-5 tier=strong

The prior Evidence verdict was the 2026-09-12 first verify pass (FAIL, landed at 3a8d4cf65), and it failed on row 6 only. Since then, row 6 has been re-baselined to read SOURCES.yaml's `bundle-version`, smoke-protocol Step 5 has been re-based to the concurrency-cap form (2026-09-17), and the step-5 re-run log has merged. That 09-12 blocker is now fixed: row 6 passes (`V=0.3.0`, exit 0).

Row 3 classification: a **real failed acceptance obligation**. It is not a stale row (every path and command it names exists at this source). It is not a harness or tool defect (`tools/freshness` computes the deadline correctly, and row 3a's mutation control still discriminates). It is not environment-only (the by-hand run on the host prints the same thing). The row printed `0`, but its Expect is `2`. Both binding files are registered, but the tool's own lines read `STALE  plugins/assay/references/codex.md  max-age 45d exceeded (reviewed 2026-08-24, deadline 2026-10-08, today 2026-10-19)`, and the same for `plugins/assay/references/claude-code.md`. The leash fired as designed. Neither binding file has been re-reviewed against vendor behaviour since 2026-08-24, although both files have changed since then. Known drift in the Codex binding is already tracked on medici-finance/assay#859. The remedy is a real re-review of both files followed by a `last-reviewed` update, never a bare date bump.

Row 7 note for the human gate: the row-7 command reads only the first run log (2026-09-12, 7 Result lines, matching the 7 protocol steps; its Step 5 is BLOCKED and cites a filed issue). The protocol's current Step 5, the concurrency-cap form from 2026-09-17, has no live run log at this source. The 2026-09-13 step-5 re-run exercised the earlier claim-gated form.

`RISK-VALUE: NAMED, NOT DERIVED` — max-age-days = 45 @ freshness.yaml:62 and :67. It matches the sibling harness-capability leashes in the same file (consistency with precedent, not a first-principles derivation). It is a reversible staleness alarm and ranks last. The other literals enumerated over this brief's Deliverables are last-reviewed = "2026-08-24" @ freshness.yaml:61 and :66 (the value now failing row 3) and bundle-version = "0.3.0" @ plugins/assay/SOURCES.yaml:42. All are reversible by an edit, and frontmatter `irreversible: no`.

**VERIFY: FAIL** — 8 pass, 1 fail, 0 unrun of 9 rows: row 3 prints `0` against an Expect of `2`, because both harness binding files are past their 45-day freshness leash. Per frontmatter `gate: human`, this pass is Evidence only: no sign-off and no status change.

## Review

Gate: **human** (from frontmatter). The human signs the run log: a real Codex, the
listed version, transcript excerpts present per step, degradations observed matching
the ruled matrix, failures routed to issues. Rows 1–6 green with row 7 BLOCKED means
the stream is NOT done — that state is "ready for the live run", and saying otherwise
is the vacuous-green failure this stream's bar forbids.
