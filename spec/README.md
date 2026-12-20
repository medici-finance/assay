# Assay Open Specification

**Version:** v1.0-draft
**Status:** DRAFT — published for review. v1.0-draft is unstable: breaking changes MAY be
made without a major-version bump; no stability commitment.
**Describes reference implementation:** `statusgen/v0.8.0`

## Scope

This directory contains the normative, versioned, third-party-implementable
specification for the Assay methodology — the brief format, the register system,
and the lifecycle and status board. These documents define what a conforming
implementation MUST do.

The specification covers the following contracts:

| Document | Domain |
|----------|--------|
| [`milestone-v1.md`](./milestone-v1.md) | **Proposed, unimplemented:** delivery outcomes, scope and acceptance, versioned capability dependencies, contribution ownership, change propagation and report history. |
| [`stream-v1.md`](./stream-v1.md) | **Proposed, unimplemented:** stream ownership and integration of milestone records and generated views; preserves existing stream behavior. |
| [`brief-v1.md`](./brief-v1.md) | The brief-v1 schema: frontmatter fields, body structure, dependency rules, Verify tables, execution tiering, mid-flight change routing, and conformance requirements. |
| [`registers-v1.md`](./registers-v1.md) | The append-only registers (FINDINGS, INTAKE; RETRO informative): per-entry-file storage and generated views, slug IDs, append-only and tombstone rules, deletion detection, and linter conformance. |
| [`lifecycle-v1.md`](./lifecycle-v1.md) | The brief lifecycle (`todo` through `done`), the single-writer STATUS.md board, the Next-up work-queue semantics, review gates, and what the board does and does not measure. |
| [`workflow-pattern-v1.md`](./workflow-pattern-v1.md) | The workflow-pattern-v1 schema: the node contract (kind, role, inputs, outputs, evidence, effects), risk class as a declared input (`risk-input`), the integration-check `join` node, and the role-to-effect-kind permission table. |
| [`workflow-instance-v1.md`](./workflow-instance-v1.md) | The workflow-instance-v1 contract: one reviewed pattern bound to one work item in one Cell with pinned acceptance, policy, input and dependency references; instance, node and attempt identities; immutable contract with supersession, append-only records and a generation-keyed assignment projection; export/import with a seal and old-reader capability refusal; the role packet view and its handoff; human decisions as external authenticated acts. |
| [`brief-flow-event-v1.md`](./brief-flow-event-v1.md) | The brief-flow event contract: stable-uuid brief identity with effective-dated aliases, canonical fact ids and corroboration, source precedence, role-only actors, the stage reducer (first milestones versus episodes), the board-historian adapter, the portable export, report grouping and quantile rules, and the wait, measurement-context and human-intervention records with their restricted and committed projection profiles. |
| [`intake-exit-v1.md`](./intake-exit-v1.md) | The intake exit record: one text-free line per triaged inbound item naming its one exit, the deciding role (a closed role set, never a login) and tier, the times, and a typed ref to what the item became; written by the issue lane and exported from the intake register. |
| [`loop-admin-runner-v1.md`](./loop-admin-runner-v1.md) | The loop-admin runner protocol: start, observe, cancel and reconcile under a stable launch identity, standing-desk and workflow-stage modes, capability declarations, the generation fence on result acceptance with the caller's own recheck, and credential exclusion. |
| [`loop-admin-execution-profile-v1.md`](./loop-admin-execution-profile-v1.md) | The `execution-profile/v1` runner extension: qualified harness, model and backend profiles bound to their qualification evidence, resume and restart preservation per dimension with unknown kept apart from unsupported, admission before Start by the client and the adapter, and the execution report checked at acceptance. |
| [`prepared-environment-v1.md`](./prepared-environment-v1.md) | Prepared-environment receipts: exact revisions, recipe, tool, skill, harness-bundle and image inputs, writable paths and policy references checked against what an observer reports before launch; per-instance-generation readiness bindings over a shared cell preparation; restoration with explicit continuity; reconcile before retry, no checkout over unpublished files, and release that holds or delegates to the retirement owner, never deletes. |
| [`cell-workspaces-v1.md`](./cell-workspaces-v1.md) | The shared workspace contract: cell, repository, collision-resistant repository key, kind, owner scope, attempt, request and allocation identity; strict decoding and the canonical payload digest; idempotent allocation that refuses a reused key with a changed payload; the generation-checked lifecycle; typed refused, conflict and unknown outcomes; effect ports; and the caller dispositions the workspace caller census records. |
| [`project-obligations-v1.md`](./project-obligations-v1.md) | Versioned source revisions with permitted use, obligation mappings that reference existing REQ ids, and project applicability decisions whose acceptance is a link to an existing DECISIONS record bound by an exact-subject digest; the model-input gate and the three-way split between source identity, permitted use and semantic correctness. |
| [`context-handoff-v1.md`](./context-handoff-v1.md) | The context handoff a spec author gives a brief author when a change moves the plan: seven records (target and intent, discovery receipt, impact obligation, amendment obligation, preserved history, active-work binding, decisions and readiness), the revision-bound amendment manifest, qualified brief IDs and their two elisions, the refusal rules, and the canonical digest. |
| [`portfolio-measurement-v1.md`](./portfolio-measurement-v1.md) | **Draft, advisory:** a versioned allocation policy (qualified REQ buckets, independent agent and human targets, an explicit weight table, optional authorized limits) and the read-only capacity ledger over runner segments and human decisions: dedupe and reconciliation, unknown coverage, undefined shares and divergence without effect. |
| [`performance-event-v1.md`](./performance-event-v1.md) | **Proposed/draft:** the pseudonymous local performance event (closed kinds, typed measurement basis, aliased context, `log2ms-v1` distributions), consent and profiles, the collection policy, the local spool with its coverage manifest, retention and rollups, the report snapshot, and the batch and receipt a future collector answers with, plus the fixture conformance suite. |
| [`review-assessment-v1.md`](./review-assessment-v1.md) | **Draft, advisory:** the performance and architecture review-profile assessment envelope, its context manifest and digest, observation kinds that keep measured results, budget violations, design opportunities and unknowns apart, finding references by review-finding-v1 identity, optional three-state usage, and the offline replay kit with packets that withhold labels and later repairs. |
| [`cell-op-v1.md`](./cell-op-v1.md) | The cell-operation result and plan: the result document and its outcomes, reasons and exit codes, the plan with its JCS digest, fixed expiry and confirm code, batch plans, the state-changing invocations, the interactive apply order (confirm, re-measure, atomic consume, run), and the confirm's stated limit; approvals are deferred. |
| [`check-spec-v1.md`](./check-spec-v1.md) | The typed check object that replaces a Verify row: lane, environment and witness, an argv array with a visible shell mark, the whole run environment, typed matchers, `base` or a stated guard, credential grants on the online lane only, the runner-image lock file, the four rendered Verify cells, and the `statusgen checks lint` rules and exit codes. |

This specification does not state which repository or licence the Assay artifacts ship
under, and does not describe any particular deployment. That mapping is out of scope
here and is recorded once, elsewhere, in the project's own documentation; restating it
in the specification is what previously put a superseded mapping into circulation.

## What the board measures (normative preamble)

**The board is derived from authored artifacts with consistency linting, not
measured from ground truth.**

The board generator parses status tables, frontmatter, Verified/Reviewed cells,
and Evidence blocks — all documents written by the same identities whose work it
reports. It checks the *internal consistency* of those documents (duplicate ids,
missing evidence, unresolved findings, malformed gates) and is backstopped by
adversarial spot-verification; it does not independently observe that the code
does what a brief claims.

The defensible statement is "status is derived from authored artifacts with
consistency linting and independent re-verification" — not "status is measured,
never self-reported." The strong form is false: the sensors are writable by the
same identities whose work they report. Every conforming consumer of this
specification MUST claim the weaker, true statement.

## Versioning and change policy

### Version numbers

Each document carries its own version (`v1.0-draft`, `v1.0`, `v1.1`, etc.).
The version of the specification as a whole is the version of the most recently
changed document.

### Draft phase

During the `-draft` phase, versions are unstable. Breaking changes MAY be made
without a major-version bump. Once a document reaches `v1.0` (published), the
semantic versioning rules below apply.

### Semantic versioning (post v1.0)

- **Patch** (v1.0.x): clarifications, typo fixes, non-semantic wording changes.
  No conformance impact.
- **Minor** (v1.x.0): new OPTIONAL fields, new SHOULD guidance, expanded
  conformance that does not invalidate existing conforming implementations.
- **Major** (v2.0.0): any change that makes a previously conforming
  implementation non-conforming (new MUST requirement, field redefinition,
  lifecycle state change).

### Conformance across versions

A conforming implementation MUST state which specification version it targets.
An implementation conforming to v1.1 MAY also conform to v1.0 if the v1.1 changes
are additive.

### Conformance is self-declared

There is no conformance test suite, no claim registry, and no arbiter. An
implementation's conformance statement is **self-asserted and unaudited**: anything may
declare itself conforming, and nothing in this specification checks that it is. A
machine-checkable conformance fixture set is the intended remedy; until one exists, a
conformance claim carries exactly the weight of its author's reputation.

## Proposed delivery milestone contracts

The milestone and stream integration drafts, and the explicitly proposed sections in
the brief and lifecycle contracts, are not claims of reference-implementation support.
The proposed prefixed brief labels and deprecation in brief §3.8 likewise require
coordinated reader support; canonical internal brief IDs remain unchanged. These drafts
do not add supported YAML fields, require existing streams to migrate, or authorize
implementation. Their capability negotiation and rollout requirements must be implemented
before use; they are excluded from current reference-implementation conformance claims.

## Reference implementation

The reference implementation is `statusgen` — a repo-agnostic Go tool that
generates the `STATUS.md` board from brief-v1 documents and register files,
computes the Next-up work queue, and lints the full document set. It is the
single writer of the generated board.

This specification describes the behaviour of **`statusgen/v0.8.0`**. Semantics that
are version-sensitive (register field parsing and resolution semantics in particular)
are those of that version; an implementation targeting a different version SHOULD say so.

The reference implementation is authoritative for edge-case interpretation but
is not the specification. Where the specification and the reference
implementation conflict, the specification text governs; such conflicts SHOULD
be reported as specification bugs — and the known ones are listed below rather than
left to be discovered.

## Known divergences from the reference implementation

The specification text governs, so each item below is a defect in `statusgen/v0.8.0`
measured against this specification, not a licence to ignore the requirement. They are
disclosed here because a specification that mandates three-state reporting while its own
reference implementation reports in two states, silently, is the exact failure the
requirement exists to prevent.

Where a `Tracked` column below reads "internal", the divergence is tracked in the
reference implementation's own issue tracker, which is not a public one; the entry is
not a resolvable link and a reader is not expected to follow it. A `—` marks a
divergence with no tracker item at all. Everything needed to understand a divergence is
in the row itself.

### Unimplemented normative clauses

Requirements this specification states as MUST that `statusgen/v0.8.0` does not check.
An adopter's green lint is silent about all of them.

| Clause | What is not checked | Effect | Tracked |
|---|---|---|---|
| `brief-v1.md` §9.2.5 (body sections) | Only `## Verify`, and `## Evidence` at `verified`/`done`. `Context`, `Ground rules`, `Task`, and `Review` are unchecked; §4.1's `files:`/`facts:`/`consumers:` lines are unchecked. | A brief stripped of four of its six required sections lints clean. | — |
| `brief-v1.md` §9.2.7 (literal commands) | Only that a Verify table exists with one row whose Command and Expect cells are non-empty. | A prose-only row (`the tests should all pass` / `it works`) lints clean. | — |
| `brief-v1.md` §9.2.10 (diagnostic shape) | No diagnostic carries a line number; the rule reference appears on some only. | A diagnostic is not machine-locatable within its file. | — |
| `brief-v1.md` §5.4 (`unblocks` inversion) | Each `unblocks` entry is resolved to a real brief, but mutual inversion with the target's `depends` is never verified. | A one-way dependency edge lints clean, and the wave graph derived from it is wrong in one direction. | — |
| `registers-v1.md` §9.2.6 (scoped-but-`new`) | Not implemented; the tool has the *inverse* alarm (it ages entries still marked `new`). | An entry scoped into a stream but left `new` is not flagged. | — |
| `registers-v1.md` §9.2.8 (entry format) for FINDINGS | An entry with an empty `affects:` lints clean, though §4.3 requires one or more brief IDs. Holds for INTAKE (date + disposition key). An incident (`kind: incident`, §4.6) may have an empty `affects:`, so this row does not cover incidents. | A finding that affects nothing passes, and excludes nothing. | — |
| `registers-v1.md` §4.6 and §9.2.13 (incident object, postmortem gate) | Not implemented. The findings parser ignores `kind`, `sev`, `trigger`, `timeline`, `root-cause`, `actions`, `actions-become`, `run-by`, `postmortem-by` and `postmortem-ruling`, so an incident lints as an ordinary finding. | An incident with no severity, no cause or no tracked actions lints clean, and one closed with `resolved: true` and no independent postmortem sign-off is not flagged. The gate is specified; nothing enforces it yet. Even once enforced, the gate checks independence by normalised name only, and where a responder or the signer is the `human:<name>` placeholder (every human stamp on a public repository), including an agent-only `run-by` with a placeholder signer, it reports could-not-check (`independence-unchecked`) and the incident cannot close; a stamp that is neither a real name nor the placeholder is could-not-check too (`stamp-unparsed`). | — |
| `registers-v1.md` §2.2 (generated view) for REQUIREMENTS | The entry directory is parsed and validated, but `docs/streams/REQUIREMENTS.md` is not generated: there is no view writer for this register. | A reader who wants the whole register reads the entry directory. No view can go stale, because none is written — but the single-writer view the section requires does not exist. | — |

`brief-v1.md` §9.2.3 (wave-versus-`depends`) is **not** in this table: the specification
explicitly permits reporting it as a non-fatal notice, which is what the reference
implementation does.

### Three-state instrument invariant

`brief-v1.md` §8 — the reference implementation violates it in at least these places:

| Divergence | Effect | Tracked |
|---|---|---|
| The register tombstone check returns "nothing found" when run outside a repository checkout, and skips on any history-read error. | A check that *could not run* is indistinguishable from one that ran clean. | internal |
| The link checker exempts directory-shaped paths by construction. | A green does not disclose that a subset was never checked. | internal |
| An advisory-check wrapper reports PASS when the underlying tool exits with an error. | A crashed check reads as clean. | internal |
| `--lint` itself terminates in `LINT: PASS` / `LINT: FAIL n problem(s)`. | Two terminal states, not three. | — |

### Scaffolding

The reference implementation's `init` command — the first command an adopter runs —
scaffolds a register in the **retired** dialect: `FINDINGS.md` and `INTAKE.md` as single
files with no per-entry directories (`registers-v1.md` §2.2: not conforming for a new
register), seeded with numeric-counter IDs (§3.4 rejects those on new entries), under a
header asserting that sequence contiguity is enforced (§3.2 forbids claiming it).
Tracked internally.

### Semantics

**Execution witness** (`lifecycle-v1.md` §2.4) — no command, exit code, or output hash is
recorded for a Verify row, so `verified` attests that Evidence was *authored*, not that
it was *executed*. Tracked internally.

**Role separation** (`lifecycle-v1.md` §7.1.2) — the non-implementer requirement is
checked against the Evidence text, not against actor identity; per-role credentials are
not isolated between sessions. It is a convention, not a boundary.

**Merge enforcement** (`lifecycle-v1.md` §3.2) — branch protection is unavailable on the
reference implementation's host plan for private repositories, so CI gates report but do
not block.

## Normative keywords

The key words "MUST", "MUST NOT", "REQUIRED", "SHALL", "SHALL NOT", "SHOULD",
"SHOULD NOT", "RECOMMENDED", "MAY", and "OPTIONAL" in the specification
documents are to be interpreted as described in RFC 2119.

## Conformance summary

A conforming implementation of the full Assay specification MUST:

1. Produce and consume brief-v1 documents per `brief-v1.md`.
2. Maintain FINDINGS and INTAKE registers per `registers-v1.md`. (RETRO is
   informative and carries no conformance requirement.)
3. Implement the lifecycle, generate the board, and compute Next-up per
   `lifecycle-v1.md`.
4. Claim the weaker, true statement ("derived from authored artifacts with
   consistency linting"), never the strong form ("measured ground truth").
5. State which specification version(s) it targets, and disclose known divergences
   from it rather than leaving them to be discovered.
