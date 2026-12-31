# Provenance and consumers — skills bundle (v0.4.0)

## Skill-body convergence (assay-dogfood/07, 2026-08-27) — parity is now mechanical

**All seven shared desk skills are now a single neutral body, byte-identical between
`.claude/skills/<name>/SKILL.md` and `plugins/assay/skills/<name>/SKILL.md`.** This closes the
drift class the rest of this file documents at length below: PR #1550 updated five canonical desk
skills and zero twins; PR #1652 parked its twin edit "on the next de-housing drop"; a prior tracker
issue recorded harness verbs that slipped into a published body; PR #1667 was the hand re-sync stopgap
this brief replaces.

**What changed, mechanically:**

- **`dailies` and `intake-desk` retire from `SOURCES.yaml`'s `files:` (pinned/ported, scrubbed) to
  `canonical:`** — see that file. The scrub these two rows used to need (house repo slugs, internal
  issue numbers, the driver's name, the persona reference) is gone: those values now resolve from
  layer 1 (`plugins/assay/resident-rules.md`) or layer 2 (`CLAUDE.md` / the roster) instead of being
  hand-removed per port. The five already-`canonical:` skills (author-brief, the-desk, worker-desk,
  verify-desk, pr-review-desk) needed no `SOURCES.yaml` change — they were already canonical-here —
  but their house copies picked up the same neutralization (a bare driver name → `human:<name>`, a
  private issue-ref → bare `#N`, a raw harness verb → its `capability:*` name) so that
  house and bundle are now identical rather than merely both individually clean.
- **`tools/skillslint` grew two checks** (`PARITY`, `HOUSE-VALUES`), wired into the same `skills-lint`
  / CI surface the frontmatter and guardrail checks already use: byte-parity per pair (this section's
  claim, held mechanically from here on — a PR editing one home without the other goes red, not
  silent), and an unresolved-house-value lint over the single body (no private issue-ref form, no
  bare driver name, no raw harness verb — the last delegated to `tools/harnesslint bodies`, not
  re-declared).
- **`.claude/guardrails/GUARDRAILS.md`'s `## scrub: bundle` section is retired** — the six substitution
  rules it declared (a personal handle => `human:<name>`, a private issue-ref => bare `#N`, the
  private source-repo slug => `medici-finance/assay`, a private repo-root => `<tracker-repo-root>`,
  a sibling private repo => `../repo-b`) are exactly the neutralizations this brief made permanent in the
  canonical text itself, so every guardrail site — house or bundle — is now checked byte-for-byte,
  with no scrub step.
- **`CLAUDE.md` gained a "Skill-body layer-2 values" section**: the house's bound values for the
  neutral tokens the shared bodies use (`human:<name>` → Ian; the insight-routing target override;
  this house's own "core system" defense-in-depth definition, moved out of the shared `author-brief`
  body entirely since it named this house's product architecture).

**What did NOT change:** rule content. Every lift is a re-wording or a relocation, never a semantic
change — where house and twin disagreed on SUBSTANCE rather than phrasing (the `medici-finance/assay`
vs the house tracker insight-routing target is the one real case), the house's active
value is preserved as the default and the alternate is recorded as the CLAUDE.md override, not
discarded.

**Everything below this section is the pre-convergence history** — the individual ports, scrubs and
divergences that led here. Left as written: it is an accurate record of what was true at each cited
commit, and rewriting it would make the provenance record false. Read it as archive, not as the
current state of the bundle.

## Third harness — Cursor (v0.4.0, harness-portability, 2026-12-31)

**Cursor, the bundle's third harness, has a live smoke protocol as of v0.4.0. It has not been
run yet.** Recorded here for the same reason as the second harness below: "Assay runs on
Cursor" is a claim about live behaviour that a person signs, not a machine check.

- **Method (single source):** unchanged. Cursor reads the same harness-neutral skill bodies
  and resident rules; there is no Cursor copy of the method.
- **Bindings (one file per harness):** `references/cursor.md` maps each capability to
  Cursor's mechanism and states per skill what runs, degrades or refuses. It is
  freshness-registered (45-day leash), and rows that only a live install can settle stay
  marked `[needs: live-install confirmation]`.
- **Packaging (generated):** `tools/harnessgen cursor` generates the `cursor/assay.mdc` rule
  and the Cursor manifests, and CI checks them byte for byte.

**Scope: both Cursor surfaces, headless first** — `cursor-agent` is primary, the in-editor
agent secondary.

**The claim's honest limit.** CI proves the *structure*. It cannot prove the *behaviour*: that
the rules arrive without pasting on both surfaces, that each skill degrades as ruled, and that
a full desk loop (dispatch, isolated worktree, draft PR, one review cycle) completes. Only the
live smoke run proves that (`../../docs/cursor-smoke-protocol.md` → a signed
`../../docs/cursor-smoke-runs/<date>-<cursor-version>.md`). It is **BLOCKED until the
maintainer provides or approves the environment and a scratch repository**. Until that log is
signed, the third-harness claim is "ready to prove", not proven.

## Second harness — Codex CLI (v0.3.0, harness-portability, 2026-08-24)

**This bundle runs natively on a second harness — the Codex CLI — as of v0.3.0.**
Recorded here because "Assay runs on Codex" is a human-signed claim about live-harness
behaviour, not a machine check. The delivery is the three-layer split the stream ruled:

- **Method (single source):** the nine skill bodies + resident rules are written in
  harness-neutral capability vocabulary (`capability:dispatch-worker`,
  `capability:isolate-workspace`, …); one text, every harness reads the same method
  (HP/04, `tools/harnesslint` enforces no harness tool names in a skill body).
- **Bindings (one file per harness):** `references/codex.md` and
  `references/claude-code.md` map each capability to that harness's mechanism **and carry
  the ruled degradation posture per skill** (Decision C in
  `../../docs/harness-portability-ruling.md`, the human ruling of 2026-08-16). Both are
  freshness-registered (45-day leash) — they are empirical vendor behaviour and rot on a
  clock.
- **Packaging (generated):** `.codex-plugin/` + the `codex/AGENTS-assay.md` resident-rules
  fragment are generated by `tools/harnessgen` and byte-checked in CI (HP/05/06). Derived
  artifacts are never hand-ported.

**Scope: Codex CLI only** (ruling A1); the hosted Codex App is HP/08.

**The claim's honest limit.** CI proves the *structure* (neutrality lint, resident-rules
byte-compare, packaging coverage). It cannot prove the *behaviour* — that the rules arrive
without pasting and each skill degrades exactly as ruled. That is proven only by the live
smoke run (`../../docs/codex-smoke-protocol.md` → a signed
`../../docs/codex-smoke-runs/<date>-<codex-version>.md`), which is **BLOCKED pending a
Codex-capable runner Ian provides or sanctions**. Until that run log is signed, the
second-harness claim is "ready to prove", not proven.

## Canonical home — READ THIS FIRST

**The bundle is the canonical home of the method text since the
harness-portability/02 authority flip (2026-08-11).** The five bundled
`skills/*/SKILL.md` are not ports of an upstream and have no upstream: the port
relationship that used to pin them to a source is over, by decision, not by
drift. `SOURCES.yaml` declares them `canonical:` (the machine form), and
`tools/plugindrift` reports **0 behind, 0 unreachable, 0 unaccounted** **for
those five**, because there is nothing left for them to drift against.

That is a scoped claim, and the scope matters twice over. It is **not** a
repo-wide green: `dailies` and `intake-desk` are still pinned `files:` rows, both
report `behind`, and `--fail-on-drift` exits **1**. (An earlier draft of this
file said it exited 0 "for the first time since the bundle was cut" — that was
wrong and is withdrawn.) And for the five flipped rows the zero means *not
measured*, not *measured and clean*: with no `source:` there is no blob, commit
or byte comparison to run, so a bundle body can be edited arbitrarily and the
checker stays silent. Coverage — every `skills/*/SKILL.md` on disk must be
declared somewhere, exit 2 otherwise — is the only mechanical check those five
still have.

**Renamed by methodology/46 (2026-08-13): `batch-fanout` → `worker-desk`.** Both ends of the row
moved together — the canonical source `.claude/skills/worker-desk/SKILL.md` and the bundled
`skills/worker-desk/SKILL.md`. Mentions below that name `batch-fanout` **at a pinned commit**
(`ff57ba34`, `5c4e23cc`, the 2026-08-11 re-port) are left as written: that was the path at that
commit, and rewriting them would make the provenance record false. The bundle edit was a
single-token substitution — **the v0.1.0 scrub transforms were not disturbed** (`human:<name>`,
the genericised repo slugs and sibling paths are byte-unchanged; every changed line in the
bundled body contains the renamed token and nothing else).

This enacts the ratified direction, not a new decision: AGENTS.md's "Which
surface wins" ruling (human:<name>, 2026-08-03, PR #414) makes the bundled skill
authoritative on the METHOD, and assay-selfcontain/08 moved the canonical bodies
into this repo's `.claude/skills/`. The flip completes the trajectory the ruling
names: the method text's single home is the bundle itself.

**Two of the five flipped skills carry a final re-sync from `main` (2026-08-11)**, done just before
the flip: `batch-fanout` (deskreply-table / claims-key / wiring fixes) and `pr-review-desk` (the
review-desk flip-attribution fix, #673) were re-ported straight from the then-current canonical
heads (see [Final re-sync](#final-re-sync--2026-08-11-the-last-port-then-the-flip) below) before
their `SOURCES.yaml` rows moved from `files:` to `canonical:`; the other three were already in-sync.

**`dailies` and `intake-desk` are NOT part of this flip.** Both were added to the bundle by later,
independent briefs (assay-selfcontain/10 and education/04 respectively) and remain `files:`
entries carrying a `source:` block — still ported/pinned, not canonical-here. Because they are still
pinned they still drift: both report `behind` (measured 2026-08-13: `dailies` 1 commit,
`intake-desk` **14** — it read 4 earlier the same day; the gap is widening, not holding), so
`plugindrift --fail-on-drift` exits 1 repo-wide. Bringing them under
the flip is out of scope for harness-portability/02; see [Canonical files](#canonical-files) below.

**Consumers (they read the bundle; they do not feed it):**

| Consumer | Relationship |
|---|---|
| `example-org/tracker` | Desk/methodology skills home is `../assay/.claude/skills/` per its CLAUDE.md breadcrumb (assay-selfcontain/08). The four desk skill bodies were REMOVED from the tracker at that consumer cutover (tracker PR #1799) — stronger than thin pointers: no stale copy exists to drift. |
| tracker `.claude/skills/author-brief/SKILL.md` | Project wrapper layering tracker specifics over the core; points at the assay home. |
| `~/.claude/skills/{the-desk,batch-fanout,pr-review-desk,verify-desk}` | Thin pointers, repointed at the assay home by the 08 consumer cutover (user-level deltas only). |
| `~/.claude/skills/author-brief/SKILL.md` | User-level convenience copy of the portable core, with a one-line pointer to the bundle as its canonical home (added by this flip, rule-7 protocol). |
| This repo's `.claude/skills/*` | The repo's own operating copies, loaded by the repo's sessions. These are the *unscrubbed house copies*; the bundled bodies are scrubbed ports, so the two are **expected to differ** and no check enforces byte-equality (it would undo the scrub). The method text changes here first and the bundle is re-ported from it. |

The reverse direction does not meaningfully drift: a consumer that carries no
method text (a breadcrumb, a pointer, a wrapper) cannot rot against the bundle.

**[`SOURCES.yaml`](./SOURCES.yaml) is authoritative for provenance.** It records
per file whether it is `canonical:` (the home), `files:` (still ported — two
today, `dailies` and `intake-desk`), or `unported:` (authored here, never had a
source), with porting history in `notes:`. **If this file and `SOURCES.yaml` disagree, `SOURCES.yaml` wins.**
The division is: **`SOURCES.yaml` declares the home, PARITY.md explains the
history.** For *why* something was changed or dropped, this file wins; nothing
in the manifest carries that.

Check the state rather than reading it off the page — `make plugin-drift`
reports coverage + drift (advisory: exit 0 even with drift present, but still
exit **2** on a coverage failure, which is a hard error in both modes;
`make plugin-drift-strict` exits 1 on any drift). Post-flip it reports
`DRIFT (behind 2) across 2 origin(s)`: the five flipped rows and the two
`unported:` rows carry no origin and so are never compared, while `dailies` and
`intake-desk` remain pinned and do drift. Note also that neither mode runs in
CI — the workflow for `tools/plugindrift` exercises the offline coverage
accounting test, not the network drift check — so this is a command somebody has
to run, not a gate that reddens a pull request.

Re-sync procedure — still the procedure IF a future brief ports a file back into
`files:` (it is not needed while the flip stands):

1. Run `make plugin-drift` first — it tells you which files actually moved and by how many commits.
2. Re-fetch each drifted row's source path at the source repo's current `main`.
3. Diff headings first (`grep -E '^#{2,3} '`) — section-level adds/drops are the cheapest drift to
   spot. **Then diff the bodies of the sections that survived.** A heading diff is blind to a rule
   deleted, softened or re-scoped *inside* a retained section, and that class has already shipped
   here twice (see [Known-behind](#known-behind--cleared-by-the-flip)): a `git -C` scoping guard
   turned into a bare command, and a mergeability precondition on the ready-flip lost entirely. Both
   sat under headings the heading diff reported as present.
4. Port the deltas and re-apply the intentional changes below.
5. **Update `SOURCES.yaml`** — `commit`, `blob` and `as-of` for every re-ported entry. Do not hand-edit
   `blob`; read it back from the source
   (`gh api repos/<repo>/contents/<path>?ref=<commit> -q .sha`). **Then re-run `make plugin-drift` and
   confirm every entry reports `in-sync`.** This step is part of a re-sync, not optional cleanup: skip
   it and the manifest is pinned to a commit the bundle no longer matches, which is worse than no
   manifest — the checker would report `in-sync` against a stale baseline.
6. Update this file to match — the as-of date in this section, the canonical-files table, and the
   [Known-behind](#known-behind--cleared-by-the-flip) section.
7. Bump the plugin version and record the new as-of date + drift-check result in `RELEASE-NOTES.md`.

**Adding a skill to the bundle** (not a re-sync): the checker asserts coverage before it checks drift
— every `skills/*/SKILL.md` must be declared in `canonical:` (either canonical-here, or still pinned
via a `source:` block) or in `unported:` with a reason, and it exits 2 on a file in neither. So a
skill ported from upstream and added without a manifest entry fails the check rather than passing
unnoticed; a skill authored here goes in `unported:` and says why it has no source. Today: **5
canonical-here** (the flipped skills — 0 `files:` rows remain for them), **2 still pinned** via
`source:` (`dailies`, `intake-desk` — added by later briefs, out of scope for this flip), **2
unported** (`adopt`, `market-intelligence` — both authored in this repo), **0 unaccounted**. `dailies`
was added under assay-selfcontain/10; `intake-desk` under education/04, Phase 0 ruling 2 — see the
file-mapping table below and [education/04 — intake-desk scrub](#education04--intake-desk-scrub) for
the difference between them: dailies is a straight re-port, intake-desk is not.

## Final re-sync — 2026-08-11 (the last port, then the flip)

The flip is a straight re-sync + declaration change, not a rewrite. At
`ff57ba34` (assay-selfcontain/08) the bundle was byte-current with the canonical
`.claude/skills` bodies; by 2026-08-11 two of the five had moved:

| File | Delta since `ff57ba34` | Commits | Verdict |
|---|---|---|---|
| `skills/batch-fanout/SKILL.md` | Deskreply tool-wiring table (exit 5 is never a fallback trigger; the two-positional `deskreply` form; canonicalized table) + issue-shaped claim-key rule (`<repo>--issue-<NN>.claim` replaces the pre-#575 collision-prone form) | `6856ff4`, `176edcf`, `46397cf` (merged via PR #545) | Ported verbatim |
| `skills/pr-review-desk/SKILL.md` | Sensitive-findings channel wording: the source named a specific private tracking repo by slug -> neutralized to "filed as an issue in a private review channel configured by the operator" (no repo named on either side of the change) | `83e61b4` | Ported verbatim |
| `skills/{the-desk,verify-desk,author-brief}/SKILL.md` | No change since `ff57ba34` | — | Already in-sync |

All deltas are method content (tool-wiring mechanics, claim-key mechanics,
sensitive-findings routing), not house-specific prose — **no intentional changes
were made; nothing was dropped**. Heading diff then body diff per the procedure
above: each change sits inside a retained section (the tool-wiring and
claim-key paragraphs in batch-fanout; the sensitive-findings paragraph in
pr-review-desk's filing rules), so the body diff was the load-bearing half —
the exact class the procedure exists for. The two re-ported bundle files are
byte-identical with the canonical heads at the flip (`git hash-object`
matches the `.claude/skills` head blobs).

Then the flip: the five `files:` rows moved to `canonical:` declarations, and the
bundle version moved to v0.2.0 (`RELEASE-NOTES.md`).

## Canonical files

This table is a reading aid; the manifest carries the same seven rows (`notes:` for the five
canonical-here rows, the blob shas + `source:` block for the two still-pinned ones), and it is what
`make plugin-drift` reads. **On any disagreement about a source, commit or date, `SOURCES.yaml`
wins.**

Rows 1–5 are canonical-here (flipped by this brief, no upstream). Rows 6–7 were added to the bundle
by later, independent briefs and are **not** part of this flip — they remain `files:` entries
carrying a `source:` block, still ported/pinned against `medici-finance/assay`'s
`.claude/skills/`, and so they still report drift when that source moves.

| # | File | Home since | History |
|---|---|---|---|
| 1 | `skills/author-brief/SKILL.md` | 2026-08-11 (flip) | Portable core, published here from the user-level `~/.claude` copy at assay-selfcontain/08 (`ff57ba34`); the tracker's copy is a project wrapper; `~/.claude` keeps a thin pointer to this home (owner ruling 2026-08-13: skill content lives in the repo, `~/.claude` files stay pointers). |
| 2 | `skills/the-desk/SKILL.md` | 2026-08-11 (flip) | Moved from the tracker at assay-selfcontain/08 (`ff57ba34`); the tracker's body removed at the consumer cutover. |
| 3 | `skills/worker-desk/SKILL.md` | 2026-08-11 (flip) | Moved from the tracker at assay-selfcontain/08; final re-sync at `46397cf`; renamed from `batch-fanout` by methodology/46; the tracker's body removed. |
| 4 | `skills/verify-desk/SKILL.md` | 2026-08-11 (flip) | Moved from the tracker at assay-selfcontain/08; the tracker's body removed. |
| 5 | `skills/pr-review-desk/SKILL.md` | 2026-08-11 (flip) | Moved from the tracker at assay-selfcontain/08; final re-sync at `83e61b4`; the tracker's body removed. |
| 6 | `skills/dailies/SKILL.md` | Still pinned (not flipped) | Source: `assay/.claude/skills/dailies/SKILL.md` @ `02a0afdd`. Added under assay-selfcontain/10 (bundle membership); straight re-port, byte-current at its own pinned commit. Most house-specific skill in the bundle — the largest item for the deferred assay-selfcontain/09 parameterisation pass. |
| 7 | `skills/intake-desk/SKILL.md` | Still pinned (not flipped) | Source: `assay/.claude/skills/intake-desk/SKILL.md` @ `1c317782`. Added under education/04 (Phase 0 ruling 2 — the front door ships in the plugin). **NOT a straight re-port** — see [education/04 — intake-desk scrub](#education04--intake-desk-scrub) below. |

## SessionStart hook

| # | Source | Plugin home | Notes |
|---|--------|-------------|-------|
| 8 | N/A (new) | `resident-rules.md` (single source) → `hooks/inject-resident-rules.sh` + `codex/AGENTS-assay.md` (generated) | Extracted from resident rules spread across skill bodies + CLAUDE.md. |

**The rules' home moved (harness-portability/05, 2026-08-16).** The ten resident
operating rules no longer live inline in the `inject-resident-rules.sh` heredoc.
Their single source is now `plugins/assay/resident-rules.md` (one `## R<N>`
section per rule). Every per-harness delivery artifact is GENERATED from it by
`tools/harnessgen` (`cd tools/harnessgen && go run . resident --root ../..`) and byte-compared in CI
(`resident --check`, wired in `.github/workflows/tools.yml`):

- `hooks/resident-rules.payload.txt` — the Claude Code SessionStart payload; the
  hook script now only wraps it as the hook's JSON output. The payload
  text is **byte-identical** to the pre-refactor heredoc (locked by
  `tools/harnessgen`'s golden test) — this was a plumbing move, no rule-content
  change (HP/05 ground rule: content edits are their own PRs).
- `codex/AGENTS-assay.md` — the Codex `AGENTS.md` fragment (HP/03 ruling A1:
  Codex CLI for v1), framed as one `## ` section so it composes into an adopter's
  existing `AGENTS.md` (HP/01 §3.1: root-to-leaf concatenation, 32 KiB cap).
  Installing it is the adopt flow's job (HP/06, HP/07), not this brief's.

So the two hand-maintained copies of the ten rules that this stream set out to
prevent cannot exist: there is one source, and divergence is a red CI check, not
something a person must notice.

## education/04 — intake-desk scrub

**Ported on 2026-08-12, from `medici-finance/assay` `.claude/skills/intake-desk/SKILL.md` @
`1c317782` (blob `d624efb5`).** Unlike every row above (rows 1–6, all straight re-ports per the
assay-selfcontain/08 snapshot), this row is a **scrubbed** port — it is expected to report
`behind`/diff against its recorded source blob in `SOURCES.yaml`, and that diff is the scrub, not
staleness. Phase 0 ruling 2 (`docs/education-plan.md`, human:<name>, 2026-08-11) requires this: the taught
five-desk pipeline (`intake-desk → worker-desk → pr-review-desk → verify-desk`) is not installable
whole without its front door, so intake-desk joins the four desk-role skills already in the bundle
(rows 2, 3, 5, 6 — `the-desk`, `worker-desk`, `pr-review-desk`, `verify-desk`) — but as house
material entering the **public** bundle for the first time, it carries the same scrub-before-shipping
gate the #623 track applied to those four originally (leaksweep + independent Security-Review before
any public copy; leaksweep is necessary, not sufficient).

**What changed, and why:**

- **House repo slugs → generic phrasing.** The source names a specific set of owned repos (a
  primary tracker repo, several product/tooling repos, several report/deck repos) by slug, in the
  boot-sequence "owned-repo set" enumeration. The port replaces the enumeration with the general
  shape (a project-local owned-repo list, kept in sync with the scanner's own coverage) — an adopter
  has no such repos and the concrete list is meaningless to them; the shape survives, the slugs don't.
- **Internal issue numbers dropped.** The source cites roughly two dozen internal issue numbers as
  evidence for specific rules (coverage gaps, claim-key collisions, a close-on-merge lesson, and so
  on). None of those issues exist in a fresh adopter's tracker, so each citation is replaced with the
  rule it was evidence *for*, stated plainly (e.g. "a fix merged with a cross-reference marker
  instead of a closing one never auto-closes the issue" survives; the issue number that taught it
  does not).
- **Persona reference genericised.** The source excludes a named persona from this skill ("the
  persona belongs to `the-desk` only"); the port keeps the exclusion but drops the name, matching the
  de-personalisation the four desk-role skills received at v0.1.0 (now superseded in *their* bundled
  copies per the "Known-behind" section below, but still the right call for material entering the
  bundle for the first time).
- **A named trust-anchor identity genericised.** The source's trust-gate paragraph names a specific
  account whose blessing unlocks quarantined inbound items. The port describes the mechanism (a
  blessed identity, configured per-project — see the roster/trust primitive in the adoption runbook)
  without the name.
- **The superseded self-dispatch step is NOT ported**, per the brief's explicit instruction. The
  source's issue-lane step 2 carries both the **rule** (`F-desk-emits-briefs`: this desk emits
  placeholders only; fanning workers out against them is `worker-desk`'s job, not this desk's) and a
  large block of **now-superseded mechanics** "retained for reference" (the claim protocol, a worker
  prompt template, a research-dispatch rule, review-verdict evidence handling). The port keeps the
  rule — stated as plainly as the source states it — and drops the retained-for-reference mechanics
  entirely: they duplicate `worker-desk`'s own contract, they are not this skill's to teach, and
  porting them risks exactly the softened-guarantee failure mode this brief's `exec-tier-why` calls
  out (an adopter reading dispatch mechanics inside *intake-desk* could reasonably conclude this desk
  still dispatches). `grep -n "self-dispatch\|DISPATCH"` against the ported file returns nothing.
- **House-internal backlog section dropped.** The source's closing section ("This desk owns
  finishing the issue-loop stream") is a to-do list of the source repo's own remaining work, keyed to
  specific brief numbers and a specific finding. It is not portable methodology and is not ported.
- **The hourly worktree-hygiene aside dropped.** The source's "Hourly hygiene tick" subsection names
  a specific incident, a specific script path in a specific sibling repo, and a specific abbreviated
  repo name. The substantive point (periodic worktree pruning prevents file-handle exhaustion) is
  already carried generically by boot step 0; the house-specific aside is not ported.
- **Config/token paths genericised.** `~/.config/<org>/*` token and App-config paths become
  `<token-path>` / "the project's own role-to-App config", matching the `$REVIEWER_TOKEN_PATH`-style
  placeholder convention `docs/adopting-assay.md` already uses for the reviewer App's token path.
- **`human:<name>` examples.** Every reference to the human decision-maker by name becomes "the
  human driver," matching the convention the four desk-role skills' original v0.1.0 port used (see
  change 11 below) for the same class of substitution.

**What did NOT change:** the five-exits table, the four desks' roles and hand-offs, the model-tier
gate and its rationale, the board-tool shape, the full issue-lane loop (minus the dropped dispatch
mechanics above), the full intake-lane loop and its routing test, the escalation-label and
insight-routing rules, and the git push policy — all ported with their substance intact, because a
softened guarantee surviving structural checks is exactly the risk this brief's human gate exists to
catch.

**Not proof of clean.** `tools/leaksweep` checked-clean plus the two greps above are necessary, not
sufficient — see the brief's `gate-why`. This row does not get treated as publication-safe until an
independent Security-Review has run on the PR.

## Intentional changes (every dropped/changed line justified)

> **SUPERSEDED by the assay-selfcontain/08 straight re-port (2026-08-07) and
> closed by the harness-portability/02 flip (2026-08-11).** The changes 1–12
> below are the record of the ORIGINAL v0.1.0 port from the tracker snapshot — the
> namespacing, de-personalization, path generalization and App-ID/`~/.config/<org>`
> decoupling it applied. The 08 re-port copied the then-current canonical bodies
> as-is, so those transforms are no longer present in the bundle; the 02 flip
> made the bundle the home, so no transform is ever re-applied to it. This
> section is kept as the historical record of what the v0.1.0 port did — not as
> a description of the bundle's current state. `SOURCES.yaml` and the canonical
> home section above are authoritative for that.

### 1. Cross-references namespaced (`assay:*`)

All skill-to-skill references changed from bare names to `assay:` namespaced:
- `worker-desk` -> `assay:worker-desk` (named `batch-fanout` / `assay:batch-fanout` until methodology/46)
- `pr-review-desk` -> `assay:pr-review-desk`
- `verify-desk` -> `assay:verify-desk`
- `the-desk` -> `assay:the-desk`
- `author-brief` -> `assay:author-brief`

Rationale: the plugin namespace prevents a personal `~/.claude` skill of the same bare name from shadowing the plugin one. This is the structural fix for issue #221.

### 2. "Single home" sections rewritten as a dated, non-forward-dated claim

Each skill's "Single home" paragraph referenced the tracker `.claude/skills/` path. The
plugin copies carried a **"Home, as of v0.1.0"** paragraph saying this file is the **portable core**
and that the tracker copy was the canonical body until the consumer cutover
(assay-dogfood/04) replaced it with a thin wrapper.

Rationale: at v0.1.0 the plugin was *intended* to become the single home but was not yet — the source
copies were still full canonical bodies under active edit, and cutover was assay-dogfood/04. The
dated phrasing stated direction without asserting a fact that was not yet true. **The cutover has
since happened twice over**: assay-selfcontain/08 moved the bodies out of the tracker entirely, and the 02
flip made the bundle the home. The v0.1.0 "Home, as of" paragraphs are gone from the files.

### 3. `~/.claude/...` paths replaced

All absolute `~/.claude/...` paths in skill text replaced with plugin-relative or generic references:
- `~/.claude/skills/the-desk/SKILL.md` -> `plugins/assay/skills/the-desk/SKILL.md`
- `~/.claude/skills/author-brief/SKILL.md` (in project wrapper's instruction) -> explained as "the assay:author-brief skill carries the portable core"
- `~/.config/assay/claims/` -> **removed** for dispatch (methodology/42). The dispatch claim is no
  longer a machine-local file at all: it is the GitHub ref `refs/dispatch/<id>` in the target repo,
  which is portable by construction (no path to genericise) and is the only carrier that two
  dispatchers on DIFFERENT machines can both see.
- `~/.config/<org>/reviewer-token` -> `$REVIEWER_TOKEN_PATH` (see change 11 — the original names an org)

Rationale: distribution paths need to point to the plugin. The one runtime path that used to stay
as-is — the claims dir — is gone from the dispatch path entirely, because "machine-local by design"
was the defect, not the design (methodology/42).

### 4. Project-specific tool references generalized

The following references were generalized since the plugin is project-agnostic:
- `go run ./tools/statusgen --root .` -> `<regenerate board>` (the board tool is project-specific; the plugin can't hardcode it)
- `sed -n '/Next-up/,/^##/p' STATUS.md` -> `<read Next-up section>` (same)
- Specific repo lists (example-org/tracker, etc.) -> generic "the project's repos"
- `go run .claude/skills/pr-review-desk/deskboard.go` -> kept with a note that the board tool is bundled in the consuming repo
- `go run .claude/skills/pr-review-desk/mint-reviewer-token.go` -> kept similarly

Rationale: the plugin skills are the portable core; project-specific tool paths and repo lists belong in the project wrapper. The skills describe the pattern; the wrapper provides the concrete paths.

**Limit of this change, stated plainly:** the two `go run .claude/skills/pr-review-desk/*.go`
invocations above are *kept as illustrative examples* of tools the consuming repo supplies. They are
not portable, and an adopter has no such files until they write them. They stay because the surrounding
rules are meaningless without a concrete shape to point at — not because they work out of the box.

### 5. Descriptions trimmed

Frontmatter descriptions were reviewed and trimmed to be more concise while preserving trigger words. The original descriptions ranged from ~580-780 characters; the plugin versions are tighter.

Rationale: skill descriptions load into every session; shorter descriptions reduce prompt bloat. Trigger words are preserved (the when-to-invoke guards).

### 6. Boot sequence commands generalized

Boot sequences that referenced project-specific commands (`go run ./tools/statusgen`, shell pipelines against STATUS.md) were replaced with generic placeholders like `<regenerate board>`. The project wrapper carries the concrete commands.

Rationale: same as #4 — the plugin is portable; concrete paths are the wrapper's job.

### 7. verify-desk "Single home" fork-note removed

The verify-desk skill had an extensive section documenting a fork between `~/.claude/skills/verify-desk/` and the project copy, including a remediation table. This section was removed because the plugin was the new single home — the fork was resolved by that port.

Rationale: the fork-note was a transition artifact; it has no meaning in the plugin where there is exactly one copy.

### 8. SessionStart hook — resident rules extracted and compressed

The resident rules were extracted from their scattered locations across skill bodies (the-desk's "Operating rules", pr-review-desk's "Git push policy", verify-desk's "Rules") and CLAUDE.md, then compressed into 10 numbered directives. Each directive keeps the rule but drops the rationale and war stories (those stay in the skill bodies — the hook points to `assay:the-desk` for the full manual).

Rationale: the hook must be SMALL (the brief explicitly says "rules, not rationale — pointers for narrative"). The skill bodies carry the reasoning; the hook carries the actionable checklist.

### 9. Sections dropped in the first cut and RESTORED (in generic phrasing)

The first cut of this bundle silently dropped **five** `##` sections present at the v0.1.0 snapshot —
the three below, plus the two change 10 discloses as deliberate cuts. Those three are **general
operating guards**, not project coupling — an adopter losing them takes a real behaviour change. They
are restored, reworded to drop project-specific names and tool paths:

| Restored section | Skill | What the adopter would otherwise lose |
|---|---|---|
| `## HARD GATE — never claim "idle / caught up / nothing in flight" without a fresh board sweep` | pr-review-desk | the rule that an idle claim requires a fresh queue sweep, and that "my dispatched reviewers finished" is not evidence about the queue |
| `## The pool — N concurrent, refill on completion, scan every cycle` | worker-desk | the concurrency ceiling, refill-on-completion, idle-poll-don't-exit, and the every-cycle resume scan — a fanout otherwise has no defined pool size |
| `## Autonomy — this desk runs unattended: FILE, don't ask; DRAIN, don't wait` | verify-desk | the instruction that makes the desk drain unattended; without it the desk stops and asks |

Generic-phrasing deltas applied while restoring: the pool size is stated as **N (house default 8)**
rather than a hard 8, so a wrapper can set its own; the HARD GATE refers to "the board tool (boot
step 2)" rather than a named binary; the Autonomy section routes escalations to "the human driver" and
"the project's issue tracker" rather than to a named person and a named repo.

### 10. Sections dropped and NOT restored (disclosed)

| Dropped section | Skill | Why it is not restored |
|---|---|---|
| `## The board tool (deskboard.go)` | pr-review-desk | Genuinely project-coupled: it documents a specific Go binary at a specific in-repo path, its exact ACTION vocabulary, and three project issue numbers including an open port-this-fix TODO. Per change 4, that belongs in the wrapper. **The two portable ideas inside it are preserved** — the `swept <ISO8601>` liveness heartbeat and the `actionable: N NEEDS-REVIEW, N RE-REVIEW` idle counter are folded into the restored HARD GATE (change 9) as requirements a project's board tool should meet, so the gate is self-sufficient without the tool section. |
| `## Extraction note` | the-desk | A transition note proposing exactly the user-level/project split that the v0.1.0 port performed. Stale on arrival in the plugin. |

Also verified as **retitles, not drops** (content present under a shortened heading): the-desk's
`Rule-ownership principle` and `Role split`, verify-desk's `Rules (inherited)` -> `Rules`, and
pr-review-desk's `Git push policy`, `Out-of-scope discoveries` and `Reviewer identity` — the source
headings carried trailing dates and issue refs that were trimmed.

### 11. Personal, persona and org-specific names removed

The first cut carried 54 occurrences of a personal name, 10 of a persona name, and 4 org-specific
identifiers across four of the five skill bodies (`author-brief` was already clean). Three classes,
handled differently:

- **Role references -> generic.** "without human:<name>'s go" -> "without the human driver's go", "merge is
  human:<name>'s" -> "merge is the human driver's", and so on, matching the phrasing the SessionStart hook
  already uses. Pronouns degendered.
- **Persona -> deleted, convention kept.** The named persona ("Bob"), its rationale, the
  `"resume Bob"` invocation trigger and the `"Bob here"` boot announcement are removed. The
  *convention* survives as an explicitly optional, project-configured one, with the load-bearing half
  intact: registers name **roles**, never a person or a persona.
- **Org-specific identifiers -> placeholders.** the house reviewer App identity and its numeric App ID ->
  `<reviewer-app>[bot]`, "the project names the App and holds its ID and key";
  `~/.config/<org>/reviewer-token` -> `$REVIEWER_TOKEN_PATH`; `BLOCKED-ON-<name>` ->
  `BLOCKED-ON-HUMAN`. The rules they sit in are unchanged.

Rationale: `RELEASE-NOTES.md`'s "No project-specific config" claim and change 4 above were not true of
the shipped tree. Fixing the tree was the right resolution rather than narrowing the claim.

**Out of scope, flagged:** `skills/market-intelligence/SKILL.md` carries 2 occurrences of a company
name. That file is not part of this PR's diff (it pre-exists on `main`) and was left untouched — it
needs its own follow-up.

### 12. Sub-section rule drops found and RESTORED — and the audit limit that hid them

Changes 9 and 10 were produced by a **heading-level** diff (step 3 of the re-sync procedure as it was
originally written). That method is blind to a rule lost *inside* a section the diff reports as
present, and two portable operating guards were lost exactly that way. Both are restored, generically:

| Restored rule | Skill | What the drop did |
|---|---|---|
| **Scope the resync to your worktree with `git -C` — never bare `git reset --hard`** | verify-desk | The bundle shipped the bare form with a safety rationale reading "this worktree holds no local work, so a hard reset is safe". The source's hazard was never the worktree's *contents* — it was **cwd drift**: a bare destructive command runs against whatever the shell's cwd resolves to, and if that is a shared checkout or another session's worktree it destroys uncommitted work. A data-loss guard had been inverted into a reassurance. Restored with the `git -C <worktree>` form and the cwd-drift reasoning. |
| **Check mergeability before `gh pr ready`** | pr-review-desk | Step 6 (FLIP) lost `confirm gh pr view <N> --json mergeable,mergeStateStatus is not CONFLICTING / DIRTY before flipping`. A conflicting PR is not flippable. Only the source's issue references were project-coupled; `gh pr view --json mergeable` is generic GitHub. Restored in step 6. |

**The limit, stated so it is not mistaken for coverage:** these two were found by a targeted read, not
by a systematic sub-section audit. **No line-level diff of retained sections has been performed
against the v0.1.0 snapshot.** Other sub-section rule drops may exist and would not have been detected
by any check run so far. A full body-level re-diff of the five files is separate work, not done here —
and the 08 straight re-port + the 02 flip reset the baseline: the bundle is now byte-current with the
canonical bodies by construction, and the method text's home is here.

### 13. The flip — canonical-here declarations (harness-portability/02, 2026-08-11)

The five `files:` rows in `SOURCES.yaml` became `canonical:` declarations. No content changed in this
step (the re-sync above is the only content delta); the change is the *relationship*: the bundle is
the home, not a copy. The porting history moved into `notes:` prose and this file, and `plugindrift`
stopped reporting drift because there is no source left to measure it against. The checker's schema
gained the `canonical:` list (coverage counts it as accounted-for); `unported:` kept its meaning
(authored here, never had a source).

## NOT changed (intentionally preserved)

- Wrong-window guards and role-split text: ported verbatim — they are the operating armor.
- Escalation labels rule (`question`/`help wanted`): preserved verbatim.
- `DESK-FLAG` retirement note: preserved verbatim (still relevant to the review loop).
- Reviewer App instructions (mint token, post as App): preserved verbatim.
- Dispatch-claim mechanism: ported as the GitHub `refs/dispatch/<id>` ref (methodology/42), not as
  the old machine-local claim file — the carrier is the same for the house and for an adopter.
- Model-tier awareness rules: preserved verbatim.
- Redaction rules: preserved verbatim.
- Out-of-repo protocol (#221 rule): preserved verbatim.
- Git push policy: preserved verbatim.
- Reviewer App instructions (mint token, post as App): the *rules* are verbatim; only the App name,
  App ID and token path became placeholders (change 11).

## Known-behind — cleared by the flip

**For the five flipped rows there is no known-behind: their port relationship ended.** The bundle is
the canonical home of the five method-text skills; nothing is measured against them and they are
measured against nothing, so `make plugin-drift` reports them as 0 behind / 0 unreachable — there is
no origin to compare against. The historical gaps — the v0.1.0 snapshot's 136-commit lag against its
tracker source, the per-skill commit counts, and the two superseded rule VALUES (`batch-fanout`'s 2-vs-4
per-stream cap, the 7-vs-20 span-of-control) — were resolved by the assay-selfcontain/08 straight
re-port from current heads (`ff57ba34`), and the residual 1-commit deltas on `batch-fanout` and
`pr-review-desk` were closed by the 02 final re-sync (see the table above). That is the *only* thing
the flip cleared.

**It did NOT clear the bundle.** `files:` is not empty — `dailies` and `intake-desk` are still pinned
there, out of scope for this flip, and both report `behind` (measured 2026-08-13: `dailies` 1,
`intake-desk` 14). So `make plugin-drift` reports `DRIFT (behind 2) across 2 origin(s)` for the
bundle as a whole and `--fail-on-drift` exits **1** — not CLEAN, not "0 origins". Retiring those two
rows' port relationship is a later brief's scope.

**Going forward, `make plugin-drift` remains the live signal.** For the five canonical-here rows its
only mechanical assertion is coverage — every bundled file is accounted for, so a skill added without
a declaration fails rather than passing unnoticed. Its drift half (behind/moved/unreachable) still
runs live against the two pinned `files:` rows; if a future brief flips those too, that half goes
dormant, and if a future brief re-ports a canonical file back into `files:` the half comes back alive
for it. A reported `behind` N remains a lower bound (the `since=<date>` filter under-counts ancestry —
see `tools/README.md` and `gh.go`'s `CommitsSince`), with in-sync/behind/moved verdicts blob-exact.

## Verdict

**The bundle is the canonical home of the five method-text skills, and the consumers read them.**
Stated precisely, as of the harness-portability/02 flip (2026-08-11):

- **Five `canonical:` declarations with no `source:`, out of seven total `canonical:` rows.** The
  method-text skills (`author-brief`, `the-desk`, `batch-fanout`, `verify-desk`, `pr-review-desk`) are
  canonical-here — no upstream, nothing to drift against for those five. `adopt` and
  `market-intelligence` are authored here (`unported:`). `plugindrift` reports 0 behind, 0
  unreachable, 0 unaccounted for these seven files — which for them means *nothing was compared*,
  not *a comparison came back clean*. Repo-wide `--fail-on-drift` exits **1**, from the two pinned
  rows below.
- **Byte-current with the canonical bodies at the flip — a date, not a standing property.** The 02
  final re-sync ported the two deltas that had landed since `ff57ba34` (`batch-fanout` @ `46397cf`,
  `pr-review-desk` @ `83e61b4`) verbatim, with no intentional changes; the other three were already
  in-sync. Two days later that equality was gone: measured 2026-08-13 against
  `refs/remotes/origin/main`, all five flip targets read BEHIND their pre-flip pins by 1/8/18/6/12
  commits. Nothing re-establishes or re-checks the equality after the flip.
- **Consumers are one-directional.** the tracker holds no desk skill bodies (removed at the 08 consumer
  cutover; its CLAUDE.md breadcrumb names the home) and `~/.claude` holds thin pointers. This repo's
  `.claude/skills` copies are **not** declared consumers of the bundle and no check relates the two
  trees; today every one of the seven bundled bodies differs from its `.claude/skills` namesake.
  Any future check across them must be substitution-aware rather than a byte-diff — the bundle
  copies are deliberately scrubbed ports, and a byte-equality gate would undo the scrub.
- **`dailies` and `intake-desk` are NOT flipped — still pinned, still measured.** Both were added to
  the bundle by later, independent briefs (assay-selfcontain/10, education/04) after this flip's scope
  was set, and remain `files:` rows carrying a `source:` block against
  `medici-finance/assay`'s `.claude/skills/`. Being pinned, they still drift: measured
  2026-08-13 both report `behind` (`dailies` 1 commit, `intake-desk` **14**, up from 4 earlier the
  same day), which is why
  `plugindrift --fail-on-drift` still exits 1 repo-wide — the flip ends the port relationship for the
  five rows it names, not for these two. `dailies` is a straight re-port, byte-identical
  to its recorded blob. `intake-desk` (row 7) is a **scrubbed** port, not a straight re-port — see
  [education/04 — intake-desk scrub](#education04--intake-desk-scrub); expect it to report drift
  against its recorded source blob by design, and Independent Security-Review is required before it
  is treated as publication-safe. Bringing either row under a future flip, and re-applying the v0.1.0
  port transforms as reusable parameterisation, are the explicit follow-ups
  **assay-selfcontain/09** (parameterisation) and a later brief (dailies/intake-desk flip) — not this
  one.

These statements are what an adopter needs; none of them is "no silent behavior change."

## External marketplace pins (ui-craft/02, ruling #1024)

Provenance for plugins the house marketplace serves from an **external** repo — pinned in
`.claude-plugin/marketplace.json`, checked by `tools/plugindrift`'s marketplace check (same
vocabulary: in-sync / behind / moved / unreachable). Nothing external is vendored into this
bundle: the catalog carries a sha-pinned pointer, the code stays in the pinned fork.

| Plugin | Source | Pin | Mechanism | Intentional deltas vs upstream |
|---|---|---|---|---|
| `impeccable` | `medici-finance/impeccable` (fork of `pbakaus/impeccable`, Apache-2.0), subdir `plugin/` — the compiled Claude Code dist upstream's own marketplace serves | tag `skill-v4.0.4` = commit `9a949fb543d44cfb406f61bcab99d95d7f12cf1d` (sha is the pin; tag is the human name) | git-subdir catalog entry per the #1024 Option-6 ruling (2026-08-14) | none in the pinned tree. House-specific context lives OUTSIDE the pin as the overlay (`docs/brand/impeccable/`): brand-seeded PRODUCT/DESIGN, the ui-craft/01 detector ignore seed, slop-lint non-override |

Facts an adopter/re-pinner needs:

- **Two version tracks** (spike §0): `skill-v*` tags version the content; the npm CLI is
  versioned separately (`cli-v3.5.0` = `impeccable@latest`). `impeccable@4.0.4` does not resolve
  on npm; there is no `doctor` subcommand.
- **Marketplace auto-update stays OFF** for this catalog (the third-party default). Enabling it
  would silently undo the sha pin — re-pins are reviewed catalog PRs (ui-craft/04 cadence),
  surfaced by `plugindrift` as `behind` (upstream moved) or `moved` (tag re-pointed).
- **Security surface:** the pinned subdir ships node scripts and PostToolUse/Stop hooks that
  execute on every consumer machine (Node ≥ 22). Independent Security-Review of the fork at the
  pinned sha is the ui-craft/02 DoD item — a leaksweep pass is not that review.
