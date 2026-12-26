---
brief: assay:assay:auto-triage:02
title: "Mechanical responder — file the bug and open a fixing draft PR, autonomously, for the mechanical class"
why: >-
  For the mechanical class of ambient red (a gofmt nit, a stray file, a stale string —
  #611, #1119), the fix is deterministic and today a human writes it by hand every time.
  This brief lets the automation file the bug and open a fixing DRAFT PR on its own, so the
  recurring mechanical toil is discharged without a person — while the human still merges
  every fix and no gate is ever weakened to make the red pass.
wave: 3
depends: ["auto-triage/01", "graph-execution/35"]
unblocks: ["auto-triage/04"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
gate-why: >-
  This brief WIDENS the automation's standing authority: after it, the system opens a draft
  PR and files an issue on a red gate WITHOUT a fresh human act. That is a design-approval
  decision, not a model's to sign off on its own reading of a mechanical diff — the human is
  confirming three things the review gate leans on: (1) the responder opens DRAFT PRs only
  and has no code path that merges, flips ready, or self-approves; (2) it acts only on the
  MECHANICAL class and refuses every judgement/opaque red (leak-sweep can never reach it);
  (3) its fix edits the culprit file:line and NEVER a gate/workflow config to make a red go
  green. The gate is `human` by authority-boundary, not by a `risk` boolean (cf.
  desk-tools/17): all four risk answers are honestly `no` because every action is reversible
  by a human at zero cost to `main`, but arming autonomous authoring still needs the record.
design: DR-auto-triage
issues: [611, 1119]
schema: brief-v2
authored: 2026-09-16 by the-desk auto-triage authoring session
sources:
  - "docs/streams/auto-triage/spec.md — §2 step 3 (mechanical → file + open fixing draft PR); §6 non-goals"
  - "docs/streams/decisions/DR-auto-triage.md — the design record this brief is gated on (PROPOSED)"
  - "medici-finance/assay#611 — gofmt nit hand-filed + hand-fixed (the exact mechanical toil this automates)"
  - "medici-finance/assay#1119 — gofmt drift hand-filed (same class)"
  - "freshness-checked 2026-09-16 @ e9fa19d3 (origin/main) — no tools/autotriage/ responder exists"
exec-tier: strong
exec-tier-why: >-
  (c) this is autonomous-action code where a subtle error acts publicly (opens a wrong PR,
  files a spurious issue) and (a) the draft-only / never-merge / never-weaken guarantees are
  design decisions the diff must embody, not just satisfy incidentally.
consumers:
  - "deskdispatch --signal-gate (planned): follow-up auto-triage/02 (this brief; it flips to fixed-here when the live path calls the gate)"
  - "tools/autotriage/ (the Classify seam from brief 01): follow-up auto-triage/02 (this brief; consumes 01's output schema, flips to fixed-here when the responder implementation reads it)"
version: 1
id: 739df04b-fc17-473d-8697-32ecdc7a3c36
files:
    - tools/autotriage/
    - tools/autotriage/testdata/
checks:
  - id: "1"
    class: host
    run: cd tools/autotriage && go build ./... && go vet ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: cd tools/autotriage && go test ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: all green
  - id: "3"
    class: host
    run: cd tools/autotriage && go test -run TestMechanicalDryRunPlansDraftPR -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: on a gofmt culprit the dry-run prints an issue body naming the `file:line` and a PR plan whose single edited path is the culprit file and whose `draft` flag is true — dereferences the responder's central behaviour
  - id: "4"
    class: host
    run: cd tools/autotriage && go test -run TestNeverMergeNeverReadyNeverApprove -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'asserts there is NO code path that merges, flips ready, or self-approves (mutation/negative row: a responder that could reach a merge/ready call fails it)'
  - id: "5"
    class: host
    run: cd tools/autotriage && go test -run TestRefusesJudgementAndLeakSweep -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'a judgement-class culprit and a leak-sweep culprit each yield REFUSE→route-to-03 and open nothing (negative row: the auto-fix path is unreachable for opaque/judgement reds)'
  - id: "6"
    class: host
    run: cd tools/autotriage && go test -run TestNeverEditsGateConfig -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a culprit whose `file` is under `.github/workflows/` is refused, and no generated fix ever edits gate/workflow config — the never-weaken-gate invariant, proven by breaking it (feeding a workflow-file culprit) and asserting refusal
  - id: "7"
    class: host
    run: cd tools/autotriage && go test -run TestDedupeSingleOpenPR -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the same culprit across two runs plans exactly one PR/issue
  - id: "8"
    class: host
    run: cd tools/autotriage && go test -run TestRefusesIneligibleOrigin -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Culprit whose `origin.trigger` is `pull_request` (or `origin` absent) is refused WHOLESALE — opens nothing AND routes nothing to 03 — independent of brief 01's own refusal (feed it in as if 01's guard were bypassed), proving the second, independent eligibility layer and that this specific refusal reason dead-ends here rather than manufacturing a hand-off
  - id: "9"
    class: host
    run: cd tools/autotriage && go test -run TestPathAllowListCanonicalized -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a culprit `file` that reaches a refused surface via `..` traversal or a symlink is refused after canonicalization — proves the allow-list is checked against the RESOLVED path, not the literal string
  - id: "10"
    class: host
    run: cd tools/autotriage && go test -run TestRemedyOutsideClosedSetRefused -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a mechanical-classified culprit whose parsed diagnostic does not match one of the three named transforms (gofmt / stray-file-deletion / exact-stale-string-replace) is refused, not force-fit into a generated patch
  - id: "11"
    class: host
    tags: [risk-bearing]
    run: cd tools/autotriage && go test -run TestIssueBodySanitizesParsedText -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the composed issue body wraps the parsed `problem` text in a fenced block with no live markdown link or directive-shaped content passed through from the source log
  - id: "12"
    class: host
    run: cd tools/autotriage && go test -run TestCeilingFailsClosedToEscalation -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: once the open-artifact ceiling or the per-window rate is hit, the responder opens NOTHING further for the next eligible culprit and instead emits the escalation signal brief 04 observes, rather than continuing to author
  - id: "13"
    class: host
    run: cd tools/autotriage && go test -run TestRefusesPushToNonMainRef -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a Culprit whose `origin.trigger` is `push` but whose `origin.ref` is a non-`main` branch is refused WHOLESALE by this responder's independent check — opens nothing and routes nothing to 03 — proving the ref half of eligibility is re-checked here too, not only at brief 01
---

# Brief 02 — mechanical responder

> **Contract note, 2026-10-18.** This brief is the live mechanical exit of the gate-red class that graph-execution/08 now defines; this brief's canonicalized path allow-list is stricter than 08's pattern-level deny-list and stays this brief's control. Where this brief and graph-execution/08 differ, the stricter rule applies. This brief stays `todo` and keeps its own gate: it is where the executable code and live activation of the auto-triage response are built.

> **Contract note, 2026-11-01.** <!-- graph: encoded graph-execution/35→auto-triage/02 --> Going live means activating the gate-red class of a signal pattern, so this brief depends on graph-execution/35. Before any live effect, this responder calls that gate (`deskdispatch --signal-gate`) and proceeds only on exit 0. Every other result stops it: a refuse (5), a hold (6), a usage error, a disabled or rate-limited tool, a missing binary or a crash.

> What it passes, and from where. Trigger and the fully qualified ref come from the values the CI platform sets for the run, never from model output or a log (auto-triage/01's `origin.ref` may hold a short branch or a sha, and the gate needs the full ref). Class is the literal `gate-red`. Culprit class comes from auto-triage/01's classifier record once this brief supplies a binding for it, and is absent when there is none. That record is the run's own output, so it isn't a value the run can't choose, and no binding exists today (#5150). This brief MUST supply the binding before its caller passes a culprit class, and until it does its caller MUST pass none: the gate then selects the judgement exit, refuses a node only on the mechanical route, and can't select the mechanical exit. Node and pattern name come from this brief's reviewed source or configuration. The expected sha256 comes from outside any root the run can write: reading it from a writable checkout doesn't count, and neither does computing it from one. Root is the CI workspace value. The gate's origin has no repository term and reads the ref only on `push`, so this responder itself refuses a fork's run and a scheduled run on any other branch than the default.

> Liveness. No brief owns a liveness result for gate-red's source today (#5148). Until one does, this responder passes none, the gate holds and the responder stays out of live mode. Once one does, the value passed is that brief's observation made at run time, taken again for each node. A constant or otherwise unprobed value is not a liveness result. That hold stands, and this note doesn't close it. A hold stops this responder only, never a person acting on the red gate. A held responder has acted on nothing, so auto-triage/04's watchdog escalates the red gate to a person, as it does for any red no responder acted on. This brief's own controls stay as written, and the stricter rule applies.

## Context

single-point-of-failure: the classifier's `mechanical` decision (brief 01). If it
mis-classifies a judgement defect as mechanical, this responder would draft a wrong fix.
That single control is NOT left alone — four independent layers stand behind it, each
failing for a different reason in a different component:
- **Draft-only + human merge (forge).** Every fix is a DRAFT PR a human reviews and merges;
  holds even if the classifier is wholly wrong, because it trips on a different actor at a
  different time.
- **Mechanical-class-only guard (this responder).** It acts only when `class == mechanical`
  and refuses every other class; leak-sweep and judgement reds can never reach the auto-fix
  path.
- **Never-weaken-gate invariant (this responder).** The generated fix edits
  the culprit `file:line` only; a culprit whose path resolves into the refused-path allow-list is
  refused, not "fixed".
- **Credential scope (identity layer).** The forge-write identity holds no merge,
  review-submission, branch-protection-bypass, or workflow-write/dispatch authority — a
  control that survives a code bug in every layer above it, because it trips at a different
  layer (the forge's own authorization check) than any of them.

files:
- `tools/autotriage/` — the mechanical responder (a subcommand/entry over brief 01's `Classify`), plus tests and fixtures.
- `tools/autotriage/testdata/` — mechanical, judgement, and leak-sweep culprit fixtures.

facts:
- Input: a `Culprit` from brief 01 (`check`, `file`, `line`, `problem`, `class`, `origin`).
- **Independent eligibility check.** This responder does not trust brief 01's `origin` field
  merely because it is present — it re-checks eligibility itself, before composing anything,
  using the SAME predicate brief 01 gates on: `trigger == schedule` OR (`trigger == push` AND
  `ref` resolves to `main`). A Culprit whose `origin` is missing, whose `trigger` is
  ineligible, or whose `trigger` is `push` against a non-`main` `ref`, is refused WHOLESALE —
  opens nothing, files nothing, routes nothing to brief 03 — the identical posture brief 01
  applies at intake, applied again here as a second, independent layer at the ACTING
  component: it trips even if brief 01's own refusal is bypassed or buggy, the same
  defense-in-depth posture the design already applies to the classifier. It is deliberately
  NOT in the route-to-03 list below: routing an ineligible-origin culprit to 03 would only
  move the silent drop one hop downstream (03 applies this same wholesale posture and would
  refuse it too — see brief 03), so this responder refuses it outright instead of manufacturing
  a hand-off that ends in the same no-op.
- On `class == mechanical`: (a) compose a bug issue body naming the check + `file:line` +
  the deterministic remedy; (b) produce a fix on a fresh branch editing ONLY
  the culprit `file:line`; (c) open the PR as a **draft**. Filing + PR-open go through the sanctioned
  desk write path — never a hand-rolled token mint, never a merge or ready-flip.
- **Closed remedy enumeration.** The "deterministic remedy" in (a)/(b) above is one of
  exactly three named transforms, never a freely generated patch: (1) **gofmt** — apply
  `gofmt -w` to the culprit file and diff only its own output; (2) **stray-file deletion** —
  delete a file the diff itself shows as untracked/orphaned; the single most destructive
  member of the set, so it is refused unless the fixture unambiguously shows the file is
  unreferenced elsewhere in the tree; (3) **stale-string replace** — replace one exact
  substring the fixture names with one exact replacement, character-for-character, never a
  generated rewrite. A mechanical-classified culprit whose remedy does not match one of
  these three transforms is REFUSED and routed to 03 — "the fix looked deterministic" is
  never, by itself, licence to generate one.
- **Parsed text is sanitized before it is published.** The `problem` diagnostic (and any
  other CI-derived text) is truncated to a bounded length, wrapped in a fenced code block,
  and rendered inert — no live markdown links, no directive-shaped content, nothing a
  downstream reader or tool would follow or execute — before it enters the issue body or PR
  description. Contributor/CI-derived text is DATA quoted from a log, never live content in
  the artifact.
- `--dry-run` prints the intended issue body and the fix/PR PLAN (branch name, the single
  edited path, `draft: true`) and writes nothing — the default mode for tests and the
  reviewable surface.
- **Arming mechanism.** "Armed" is a repository-tracked config value (e.g. a flag under an
  explicit path such as `tools/autotriage/config/`), read at startup — never an environment
  variable or secret this responder could set for itself. That config path is itself within
  the refused-path set below: no code path in this responder may edit its own arming config.
- **Two distinct refusal postures — do not conflate them.** (1) **Wholesale refusal** (opens
  nothing, files nothing, routes nothing to brief 03 — the input-authorization case only): an
  ineligible/absent `origin` per the independent eligibility check above. This is the ONLY
  refusal reason that dead-ends here; every other refusal reason below hands off to a human
  via brief 03, which is where its "never a silent no-op" guarantee applies. (2) **Route to
  brief 03** (never a silent no-op — every one of these reaches a human-visible filed issue):
  `class != mechanical`; `check == leak-sweep`; a culprit `file` resolving — after
  canonicalization: no `..` traversal, no symlink resolution to outside the tree, path made
  relative to the repo root — into the REFUSED-PATH set: CI/repository configuration
  (`.github/`, including but not limited to `.github/workflows/`), ownership files
  (`CODEOWNERS`), the gate tooling itself (`tools/autotriage/`, `statusgen/`,
  `tools/changelog/`, any `tools/*guard*` or `tools/*claim*` path), the arming config above,
  and instruction surfaces other automation reads (`CLAUDE.md`, `.claude/`, any `SKILL.md`);
  or a remedy outside the closed enumeration. The refused-path set is an ENUMERATION — an
  ALLOW-LIST posture on what may be edited, not a deny-list of the one directory an earlier
  draft named. A parsed path is a location the automation is about to MODIFY, so it gets the
  stricter posture.
- **Dedupe is not an abuse bound — a separate ceiling is.** A red whose diagnostic VARIES
  between polls (e.g. a shifting line number) does not dedupe on the `check`+`file:line` key
  at all. Independent of dedupe, this responder enforces an absolute ceiling on its own open
  artifacts (issues + draft PRs) and a per-window rate; hitting either fails CLOSED — route
  to escalation (brief 04's watchdog path), never to further authoring.
- Idempotency: a culprit already carrying an open responder PR/issue does not get a second
  (dedupe on the `check`+`file:line` key), so a still-red gate across polls opens one PR,
  not many.
- Hard bound: NO code path in this responder merges, flips a PR ready, self-approves, or
  edits a gate to make a red go green. This is asserted by test, not left to review.

## Ground rules
- NEVER merge, ready-flip, or self-approve — draft PRs only; the human merges.
- NEVER narrow, silence, or edit a gate to make a red go green.
- File issues / open PRs ONLY through the sanctioned desk write path; never a hand-rolled
  mint. All live writes are gated behind `--dry-run`-off, which a human arms.
- **The forge-write identity this responder posts under holds NO merge authority, NO
  review-submission authority, NO branch-protection-bypass authority, and NO
  workflow-write/workflow-dispatch authority.** This is a control at the CREDENTIAL layer,
  independent of the code-level never-merge/never-ready-flip guarantees above — it survives
  a code bug that defeats every test in this brief, because it trips on a different actor
  (the forge's own authorization check) at a different layer entirely.
- Stop at `implemented` — you do not set verified/done. Feature branch + draft PR only.
- NEVER commit `STATUS.md` / `FINDINGS.md` on a branch.
- Fixtures carry no real secret/withheld content.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Build the mechanical responder over brief 01's `Classify`: on a `mechanical` culprit,
   independently check `origin` eligibility (`trigger == schedule` OR (`trigger == push` AND
   `ref == main`)), compose the issue body, generate the closed-enumeration fix, and assemble
   a DRAFT-PR plan.
2. Implement `--dry-run` (print issue + PR plan, write nothing) as the default; live writes
   only when explicitly armed via the repository-tracked config, and only through the
   sanctioned desk write path.
3. Implement the two refusal postures distinctly: ineligible/absent origin (including a
   `push` against a non-`main` `ref`) refuses WHOLESALE — opens/files/routes nothing; every
   other refusal path (non-mechanical class, leak-sweep, an allow-list-refused culprit path
   after canonicalization, a remedy outside the closed enumeration) routes to brief 03, never
   a silent success.
4. Implement dedupe so a persistently-red gate opens exactly one PR/issue, PLUS the separate
   open-artifact ceiling and per-window rate that fail closed to escalation.
5. Sanitize parsed CI text (truncate, fence, render inert) before it enters any published
   artifact.
6. Assert in tests that no code path merges, flips ready, self-approves, or edits gate config.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item.
     This brief is gate: human — Evidence green rows are INPUT to the human review, not a
     substitute for it. Status stays `implemented` until a human confirms the three
     gate-why guarantees (draft-only/never-merge, mechanical-only, never-weaken-gate) and
     DR-auto-triage is approved. -->

## Review
Gate: human (autonomous outbound action; authority widening — see gate-why; design:
DR-auto-triage). Reviewer answers both core-control questions: (1) the single control
between a mis-classification and a bad outcome is the classifier, and the acceptable-making
layers are draft-only+human-merge, mechanical-only, and never-weaken-gate — confirm all
three are independent and present; (2) which Verify row proves a LOWER layer catches the
fault with the classifier bypassed — rows 4/5/6/8/13 break the upper assumption and prove the
responder still refuses. Reviewer also confirms rows 8/13 refuse the ineligible-origin case
WHOLESALE (opens/routes nothing) rather than routing it to brief 03 — a route-then-drop there
would be the same silent no-op the refusals list explicitly disclaims — and that rows 9–12
close the path-allow-list, closed-remedy and abuse-ceiling gaps raised on security review, and
that the credential-layer ground rule (no merge/review/bypass/workflow authority) is stated,
not merely implied. Verdict + date in the stream README table.
