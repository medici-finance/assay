# Registers — FINDINGS, INTAKE, REQUIREMENTS, RETRO

> **SUPERSEDED — the normative source is the versioned registers-v1 specification.**
> This page predates the per-entry-file register model and describes the retired
> single-file, numeric-counter dialect. Where the two disagree, the spec governs. The
> shared-conventions bullets below have been corrected in place; the format sections
> further down still show the legacy monolith shape and its `F-NN` headings. The full
> rewrite is tracked separately, as is the scaffold that
> still emits the legacy dialect.

Four append-only logs sit at `docs/streams/` alongside the stream directories. They are
the system's memory: what invalidated a plan (FINDINGS), what raw ideas are queued
(INTAKE), what the product was asked to do (REQUIREMENTS), and what each cadence retro
decided (RETRO — never implemented; there is no RETRO parser or entry directory). Each
rule below is stated with its reason.

For who may write these registers, how an alteration would be detected, and how long
they and the other artifacts in this repo are kept, see
[`docs/records-and-retention.md`](records-and-retention.md).

## Shared conventions

- **Append-only.** A new entry is a new file under `docs/streams/findings/` or
  `docs/streams/intake/`; existing entry files are never edited away. Reason: these logs
  are the audit trail — a silent edit erases the record of why a decision was made.
- **Slug IDs — contiguity is NOT enforced.** New entry IDs are slugs (`F-<slug>`,
  `I-<slug>`, 10–20 chars of `[a-z0-9-]`); `--lint` rejects a *new* numeric-counter entry
  and grandfathers landed ones. Slugs deliberately carry **no** contiguity guarantee —
  there is no sequence to have a gap in — because a counter reintroduces the write
  contention per-entry files exist to remove. Do not claim gap detection.
- **Deletion is caught by a tombstone check against history, not by a gap.** An entry file
  that exists in trunk history but is absent from the working tree is flagged, and its
  disappearance is visible in the change-set diff. That check is a history comparison, so
  it silently returns nothing outside a repository checkout or on a history-read error —
  treat a clean result as "no deletion observed".
- **Withdrawal is a tombstone, never a deletion.** To retract an entry, keep its file,
  flip its disposition/resolution, and let the body explain the withdrawal. Reason:
  deleting the file both loses the record and trips the tombstone check above.
- **A finding closes on a fired control, not on a fix commit — the effectiveness record.**
  A findings entry may carry three keys, **required together, or none** (one or two of the
  three is a hard `--lint` error, the same all-or-nothing rule as the parked triple):
  - `effectiveness:` — the command, verbatim, that re-establishes the failure mode is gone.
    Reason: `resolved: yes` says the work landed, not that the failure mode can no longer
    occur; the command is what a reviewer or auditor can re-run.
  - `effectiveness-date:` — the `YYYY-MM-DD` the command was run. Reason: a check run once,
    at an unknown time, is not evidence the control still fires.
  - `effectiveness-by:` — who ran it, a `human:<name>` or a runner identity (the shape the
    Verified cell uses; the lint checks only that it is present and non-blank, not its
    shape). Reason: a record nobody owns cannot be questioned.

  A partial record — one or two keys, or an `effectiveness-date` that is not `YYYY-MM-DD` —
  is `effectiveness-partial`, a PROBLEM at any finding date.

  A finding with `resolved: yes` and no record is `effectiveness-missing`. Its severity is
  set by the finding's own `date:`: dated **on or after 2026-10-08** it is a `--lint`
  PROBLEM; dated earlier it is a NOTICE, so the inherited register is not made fatal; a
  `date:` that is empty or not `YYYY-MM-DD` cannot be placed against the boundary and is a
  NOTICE marked could-not-check — never a pass.

  A `class: recurring` finding that is resolved and names a landed `control:` takes the
  same date scoping under its own tag, `finding-control-unfired`, instead of
  `effectiveness-missing` (one defect, one line). Before this record existed such a finding
  was silent: the recurring-class check (`findingControlNotices`, tag
  `finding-without-control`) looks only at **unresolved** findings, and still does. A
  one-off or unclassified finding is not touched by that path; the generic
  `effectiveness-missing` rule covers it like any resolved finding.

  Path scoping differs between the two halves. `effectiveness-partial` is a
  register-integrity check, so under `--lint --changed` a partial record in an entry file
  the diff does not touch is demoted to a NOTICE. `effectiveness-missing` and
  `finding-control-unfired` are whole-register checks and are not scoped by `--changed`:
  they are a PROBLEM wherever the entry sits.

  **Withdrawing a finding under the record.** The withdrawal bullet above flips the entry's
  resolution. For a finding dated on or after the boundary that flip now owes the record
  too, and the record still has a job: `effectiveness:` names the command that shows the
  reported failure mode does not occur — the check that disproved the finding — with the
  date it was run and who ran it, and the body explains the withdrawal.

  Worked example of a good record: the mutation row in
  [`docs/brief-rules.md`](brief-rules.md) rule 16 (revert the fix, run the check, confirm
  it goes RED).

  **Coverage boundary.** The lint checks the record's *presence* and attribution. It does
  **not** show that the named command would fail if the failure mode returned; that
  adequacy question stays with the reviewer, and a present command is not a demonstration
  that it fires. Three further limits keep a clean lint from being over-read:
  - The obligation is keyed on the finding's **self-declared** `date:`. An entry whose
    `date:` is empty, malformed or back-dated before 2026-10-08 gets a NOTICE, not a
    PROBLEM, and a finding opened before the boundary never owes the record as a PROBLEM
    however late it is resolved.
  - No relation is checked between `effectiveness-date` and the finding's `date:`: a record
    dated before the finding was opened, or in the future, passes.
  - `effectiveness` and `effectiveness-by` are presence checks on any non-blank scalar.

  Root cause is deliberately **not** a field of an ordinary finding: a cause stated as a
  restatement of the symptom passes any presence check, so an obligation on it would be
  judgement the lint cannot make. An incident (below) does carry `root-cause:`, because
  its postmortem gate puts a human in front of that judgement.
- **Typed IDs.** Entries reference briefs and each other by typed ID (`stream/NN`,
  `F-<slug>`, `I-<slug>`, `REQ-<slug>`), never prose names.

## FINDINGS — knowledge that invalidates a brief

New knowledge that makes an existing brief wrong or stale. The validator flags every
affected brief ⚠ stale-knowledge and excludes it from Next-up until the finding resolves.

Format:

```
## F-NN — YYYY-MM-DD — title
<body paragraph: what was found, the evidence, the fix direction>
Affects: <stream>/brief-<NN>[, ...]
Ack: YYYY-MM-DD <who>          # OPTIONAL — the desk's on-record judgment that the finding is real
Resolved: yes | no
```

- Resolve a finding by updating the affected brief/README to reflect it, then setting
  `Resolved: yes`. Reason: an unresolved finding is a standing alarm; leaving it open keeps
  the brief out of the work queue.
- **The `Ack:` line is a denial-of-service mitigation.** Filing a finding is unverified
  input — anyone can write a paragraph. Without an Ack, an unresolved finding never
  hard-errors an in-flight brief: it flags and excludes from Next-up plus a non-fatal
  notice. WITH a desk Ack against an `in-progress`/`implemented` brief, it becomes a hard
  error telling the operator to demote the brief (re-gate) or resolve the finding. Reason:
  an ungated demotion rule lets anyone drop a rival brief to `todo` by filing a paragraph.
- A malformed `Ack:` line is a hard error, not a silent skip. Reason: a typo'd gate is a
  disabled gate.

## Incidents — a finding with a severity and a signed postmortem

An incident is something that went wrong in use. It is recorded as a FINDINGS entry with
`kind: incident`, so it keeps the finding's `F-<slug>` ID, directory, append-only and
tombstone rules. The normative fields and rules are in
[`../spec/registers-v1.md`](../spec/registers-v1.md) §4.6; this is the reader's summary.

An incident adds these fields to a finding:

- `sev:` — `minor`, `major` or `critical`, lowest to highest: the same ordered vocabulary
  requirements and decisions use, judged by what actually happened. Reason: a register
  that cannot sort its entries by severity reads every entry as equally urgent (spec
  §3.5). Ordinary findings still have no severity; `sev` exists only on incidents.
- `trigger:` and `timeline:` — what was observed and how it was detected, then the dated
  events in order.
- `root-cause:` — the mechanism that produced the symptom, not the symptom said again.
  The lint can only see that the field is there and is not a copy of `trigger:`; whether
  it names a cause is for the person who signs the postmortem.
- `actions:` and `actions-become:` — what will be done, and the typed brief
  (`<stream>/<NN>`) or intake (`I-<slug>`) IDs the actions became. Reason: an action
  that is not tracked work is a promise in a narrative. Listing the IDs sends it through
  the front door and the ordinary lifecycle.
- `run-by:` — who ran the incident response.

**The postmortem gate.** An incident may not be closed (`resolved: true`) until
`postmortem-by:` names a human, with a `human:<name>` stamp, who is not listed in
`run-by:`. This is a `gate: human` sign-off. A model or a role identity cannot give it,
and a withdrawal closes through the same signed flip. Reason: an incident marked resolved
by the people who ran it has had nobody check the cause or the actions.

The gate uses the human-stamp machinery that already exists. `postmortem-by:` is the same
stamp the Verified, Reviewed and `decided-by` cells use. An optional `postmortem-ruling:`
link to the signer's comment on the incident's decision issue has the same grammar as a
decision record's `ruling:` and gets the same corroboration check. Without the link, a
real-name stamp is corroborated against the pull request that closes the incident, like
any other human stamp.

Two limits to keep in mind:

- **Independence is checked by name, not by identity.** The gate compares the
  `postmortem-by:` name with the names in `run-by:`, lowercased, so `human:Ann` and
  `human:ann` count as the same person. Corroboration confirms that the signer's account
  really posted the sign-off, but it cannot show that the account took no part in the
  response.
- **A placeholder cannot be compared.** The literal `human:<name>` placeholder names
  nobody. If the signer or any human responder is written as the placeholder, which is
  every human stamp on a public repository, the independence check is could-not-check
  (`independence-unchecked`), never a pass, and the incident cannot close through the
  gate. That includes an incident run only by agent roles and signed with the
  placeholder. A `postmortem-ruling:` link shows who signed, not who responded, so it does
  not lift this. Reason: passing here would let a responder sign their own postmortem
  with every record honest.
- **A stamp must be read whole.** A `human:` stamp that is neither a real name (only
  letters, digits and `_`) nor the placeholder, such as `human:ann-smith`, is
  could-not-check too (`stamp-unparsed`). It is never shortened to `ann`.
- **Nothing runs.** An incident records and gates. No tool executes, schedules or
  dispatches anything because of an incident entry; its actions are carried out only as
  briefs or intake entries.

The reference linter does not check incidents yet. They lint as ordinary findings, and the
gate is not enforced (see `spec/README.md`, "Known divergences from the reference
implementation").

## INTAKE — the raw-idea front door

Brainstorms, "we should…", strategy fragments — while they are neither rejected nor scoped
into work. Intake entries are NOT briefs: no waves, no DoD. Brainstorming sessions end by
writing an intake entry, never by creating a new ad-hoc docs/ directory.

Format:

```
## I-NN — YYYY-MM-DD — title
<one paragraph>
Disposition: new | watching | scoped → <stream> | rejected — <why>
```

- An idea becomes work only by becoming a stream (scoping doc + brief authoring) or a brief
  in an existing stream; flip its disposition to `scoped → <stream>` then. Reason: the
  disposition is the single place that says whether an idea is live, parked, or dead — no
  guessing from surrounding prose.
- Withdrawal: keep the number, set `Disposition: rejected — <why>`, body explains. (Tombstone.)

## REQUIREMENTS — what the product was asked to do

What someone wanted the product to do, in that person's terms, with the criteria that
would settle whether the ask was met. It is the first link of the chain ask → work →
evidence → release; without it, acceptance criteria exist only inside one brief's Verify
table, where nothing can rank or roll them up. A requirement is not a brief: no wave, no
dependency edges, no DoD.

Entries are per-entry files under `docs/streams/requirements/<slug>.md` with slug IDs
(`REQ-<slug>`). The normative format, the ordered `impact` axis, the `proposed → accepted
→ satisfied → withdrawn` lifecycle and the `satisfies:` citation on a brief are
specified in [`../spec/registers-v1.md`](../spec/registers-v1.md) §6 — unlike the two
sections above, this one has never had a legacy single-file dialect, so the spec is the
only description of it and this page does not restate the fields.

Two properties are worth stating here because they are the ones most easily misread:

- **The register records claims, not observations.** It says what was asked for and what
  was claimed to satisfy it. It does not establish that the product meets the ask; that
  lives in the cited brief's Verify rows and Evidence, recorded by someone who did not
  implement it. Do not present the register as coverage.
- **The brief citation feeds three traceability checks.** A brief may carry
  `satisfies: ["REQ-<slug>"]`; an absent citation is never flagged. On top of the grammar
  shape-check, `statusgen --lint` now runs three corpus-wide checks (spec §6.5), landed
  advisory-first so an adopter who bumps their statusgen pin gets NOTICEs, not a red gate,
  over a corpus authored before the register existed:
  - `orphan-requirement` (NOTICE) — an `accepted` requirement no brief cites.
  - `untraced-brief` (NOTICE) — a forward brief in a stream that opted in with `traced: true`
    and cites nothing.
  - `dangling-satisfies` (PROBLEM) — a `satisfies:` naming an in-repo `REQ-<slug>` no entry
    defines; the register is append-only, so a missing in-repo id is a typo or a deletion.

  `statusgen --requirements-rollup [--since <date>] [--json]` emits the per-release rollup —
  each requirement, its acceptance criteria, the briefs that cite it with their status and
  Evidence, and a three-state verdict (`satisfied`/`partial`/`could-not-check`). Like the
  register itself it reports what was **authored**, not re-measured (§6.4).

## RETRO — cadence retrospective

An append-only log (weekly to start) whose inputs are **generated/logged only** — no prose
status. Reason: a retro that reads its own narrative measures the narrator, not the system.

Inputs walked each retro: STATUS totals delta since last entry; streams untouched since
last retro (the staleness list = the rabbit-hole report); gate yield (what reviewers
caught — recurring classes graduate to standing rules or FINDINGS); FINDINGS age (anything
stale-flagged > 1 retro gets scheduled or explicitly parked); INTAKE entries still `new`;
open tracker bugs; branch/worktree hygiene; knob tuning (Next-up weights/caps, priorities,
pause/unpause).

Format:

```
## R-NN — YYYY-MM-DD
<the checklist walked, with numbers>
<the one process change (or "none"), links>
```

- **One process change max per retro**, recorded as an intake/finding/brief and never
  enacted inline. A change must displace the current worst pain to get in; otherwise it
  waits. Reason: this is the anti-bloat guard — without a hard cap, every retro accretes
  rules until the process outweighs the work. (Watch the loophole: a self-granted
  "correction-class doesn't count against the budget" exemption is how the cap gets routed
  around — bound what qualifies as correction-class, or state the guard is advisory.)
