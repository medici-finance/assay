# Delivery milestone contract

**Version:** v1.0-draft
**Status:** draft — proposed contract; no runtime, schema or reader support is shipped by this document.

## 1. Purpose and boundary

A delivery milestone is a useful, demonstrable outcome with a bounded support promise.
It lets another stream depend on that promise without depending on its internal task list.
It is not a wave, a drive, a new brief lifecycle, or a deployment authorization.
The word “milestone” in `brief-flow-event-v1` continues to mean an event boundary;
that event vocabulary is unchanged.

Normative requirements below apply only to a future implementation advertising this
contract. Existing streams and `brief-v1` through `brief-v3` remain valid unchanged.
Do not place the proposed declarations in operational streams before the capability
negotiation and consumers in §10 exist. A draft MUST NOT veto approved work.

### Controlling sources and discovery

This revision is based on Assay main `866a169aecab730e1acdaad7cbe57f9c41af8553`:
`spec/brief-v1.md`, `spec/lifecycle-v1.md`, `spec/registers-v1.md`,
`spec/context-handoff-v1.md`, the stream reader of that time, and the
`author-spec`, `author-brief` and `trace-path-to-live` skills. The current stream parser
has no milestone declaration; brief dependency grammar names briefs, not milestones.
The initiating stream review found that waves often group implementation order rather
than independently useful outcomes, including broad maintenance streams. That review
is a proposal, not acceptance evidence or authority to reclassify those streams.
No runtime quality or performance measurements were made for this documentation change.

## 2. Identity, location and revisions

Each `(milestone ID, contract-version)` MUST have exactly one canonical record under
`docs/streams/<stream>/milestones/` in its owning repository. Version-one records use
`m-<NN>-<slug>.md`; later versions MAY use a `-v2` suffix before `.md`. Identity and
version come from the record's keys, never by parsing a slug or filename suffix.
The owning stream is accountable for the promise; contributing briefs MAY live elsewhere.

The record's `milestone` key is the full colon-only ID
`<cell>:<repo>:<stream>:m-<NN>`, for example `example-cell:tools:build:m-03`.
The containing cell/repository/stream MUST agree with that key. `NN` is a positive
decimal number padded to at least two digits; `m-3` is rejected. The `m-` prefix
identifies a milestone, not its execution wave. IDs MUST NOT be reused after retirement.

A milestone dependency pins an exact positive contract version. Its accepted forms are:

| Written milestone reference | Resolution |
|---|---|
| `<cell>:<repo>:<stream>:m-<NN>@<version>` | Explicit owning cell/repository/stream. |
| `<repo>:<stream>:m-<NN>@<version>` | Declaring cell; explicit repository/stream. |
| `<stream>:m-<NN>@<version>` | Declaring cell/repository; explicit stream. |

Names and repo-alias lookup follow
[`context-handoff-v1.md` §2](./context-handoff-v1.md#2-qualified-brief-ids).
`<repo>` is an alias from the existing **graph alias registry**, never an owner/name pair.
Expansion uses the declaration's owning cell/root; unknown or ambiguous identities
are unknown, never a search across roots by slug. New writes use colon-only forms.
Earlier draft slash references (`<stream>/m-<NN>@<version>` or
`<cell>:<repo>:<stream>/m-<NN>@<version>`) remain compatibility inputs to the future
negotiated adapter and MUST normalize to the same identity/version. They do not create
another milestone or imply current parser support. Record-key migration likewise
preserves the original owning root and identity.

`contributes` writes full colon-only brief references
`<cell>:<repo>:<stream>:b-<NN>[@<version>]`, with the optional exact authored-brief
revision selector defined in brief §3.8. That is distinct from this milestone's
contract version. Unversioned contributions bind the brief revision in the assessed
source snapshot; an unavailable explicitly requested revision is unknown, never
substituted with another revision. Existing unprefixed fullIds
and other legacy aliases remain readable through that compatibility adapter, not new writes.

Both typed adapters reuse the existing graph alias registry. Neither the `b-` nor
`m-` grammar is already accepted by the brief-only `qualifiedRef` or verification-domain
parser: those contracts and their internal fullIds remain unchanged. Resolve the new
reference through the negotiated adapter before invoking existing APIs. A rename MUST
preserve identity or retain an unambiguous alias through the existing identity mechanism;
duplicate `(owning cell, repository, ID, version)` records are an error.

Three different versions MUST remain distinct:

- `schema: milestone-v1` identifies the record format.
- `contract-version: <positive integer>` identifies the externally relied-on promise.
  Dependency references MUST pin an exact version, e.g.
  `example-cell:tools:build:m-03@1`; no implicit latest or version ranges in v1.
- A source revision (repository commit and path) identifies the exact plan and evidence
  snapshot. Edits to contributing briefs without changing the promise do not require a
  new contract version. Git history preserves those edits; a second manual edit counter
  is unnecessary.

The public promise includes outcome, supported scope, exclusions, acceptance criteria
and prerequisite capability versions. A change to any of those MUST create a new
contract version and retain the old version as an addressable record. The filename is only a locator; an apparent `-v2` in a slug does not establish version 2.
A typo or a relocated evidence link with unchanged meaning MAY preserve the version.
Acceptance records MUST still bind the exact source revision they assessed.

## 3. Required information

The proposed frontmatter has the following closed key set. Missing, unknown or wrongly
typed keys MUST be diagnosed, rather than silently ignored.

| Key | Type | Meaning |
|---|---|---|
| `schema` | string | Exactly `milestone-v1`. |
| `milestone` | string | Full colon-only ID `<cell>:<repo>:<stream>:m-<NN>` from §2; owning root must agree. |
| `contract-version` | integer | Positive promise version. |
| `title` | string | A plain-language useful outcome, not only an ID in any form of §2 (`m-03`, `<stream>:m-03`, the full ID) or a wave label (`wave 3`, `w3`, in any case). |
| `owner` | string | Accountable role or team; confers no approval authority. |
| `sources` | array[string] | Nonempty canonical spec/decision references; pin material revisions in the body. Reuse existing REQ IDs where applicable. |
| `contributes` | array[string] | Full colon-only `:b-<NN>[@<version>]` references from §2, unique by logical brief identity within this record; required completion work. Empty is permitted for an existing capability, with justification and evidence. |
| `requires-milestones` | array[string] | Exact milestone-version references in one of the three forms defined in §2, needed to accept this outcome. Empty explicitly means none. |

The body MUST contain:

| Section | Required content |
|---|---|
| Outcome | Who can do what once accepted; business or operational value. |
| Supported scope | Environment, user/workload profile, interfaces and relevant quality limits. State exclusions and remaining manual steps. Unknown limits are explicit unresolved decisions. |
| Acceptance | Stable criterion IDs; observable pass/fail conditions, method, expected evidence and responsible verifier. Include relevant recovery or failure cases. Link existing Verify rows rather than copying their results. |
| Coverage | Map each criterion to contributing brief deliverables and/or existing evidence. Expose uncovered criteria. Explain empty contributions; do not manufacture work. |
| Prerequisites | For each required milestone, explain the capability used and whether it is only needed for final acceptance. Actual start requirements belong on the affected briefs. |
| Acceptance authority | Existing policy/decision reference identifying who may accept this exact outcome and required separation of duties. An unresolved authority prevents acceptance; a team owner or report author cannot grant themselves that authority. |
| Change and open decisions | Material source revisions, version rationale, unresolved decisions and their owners. Reuse existing decision/finding records, not a new queue. |

A target date, estimate, priority and wave summary MAY be displayed as projections from
existing planning sources. They are not required milestone fields or separate scheduling
authority. “Later” work MUST be identified as excluded, not quietly required for acceptance.

### Staged capability delivery

Authors SHOULD distinguish the first useful supported outcome from later automation,
scale, generalisation or migration. The earlier outcome MUST identify its actual users,
environment, remaining manual steps, limitations and independently observable joined
acceptance. Required correctness and security controls remain part of that outcome;
manual or simulated operation supplies only the evidence its explicit scope permits.
An earlier outcome is a separately scoped promise, not a partial acceptance of a broader
one. Retain later requirements in named follow-on work and preserve the broader promise.

Apply brief §1.2 when a contributor bundles capabilities needed at different times.
Changing internal contribution boundaries can preserve a promise version; changing scope,
criteria or prerequisite promises follows §7. Consumer capability references stay stable
only when their required promise is preserved. Do not silently redirect a consumer of a
broader promise to a narrower early outcome.

## 4. The three dependency relationships

All authored lists mean AND: every listed requirement is required. Alternatives require
separate explicitly scoped milestones; v1 has no implicit OR or optional dependency.

| Relationship | Authored once in | Effect |
|---|---|---|
| Brief needs brief | Existing `depends` on the consuming brief | Existing implementation dependency semantics. |
| Brief needs milestone | Proposed `requires-milestones` on the consuming brief (§10) | The capability must have a qualifying acceptance before this brief can start. |
| Milestone includes briefs and needs milestones | `contributes` and `requires-milestones` on the milestone | All contributors must be `done` and all prerequisite promises accepted before this outcome may be accepted. |

Contributing to a milestone MUST NOT make a brief inherit all that milestone's
prerequisites. Adding a milestone dependency MUST NOT silently add a start gate to every
contributor. A genuinely necessary implementation dependency MUST be declared on the
specific brief. Reverse membership and reverse milestone dependencies MUST be derived;
there is no authored `milestones:` list on every brief or milestone `unblocks` mirror.
A brief MAY contribute to several milestones. Counts deduplicate by canonical brief identity.

### Example: “Build changes are less brittle”

In a hypothetical record owned by cell `example-cell`, repository alias `tools`,
`milestone: example-cell:tools:build:m-03` and `contract-version: 1` identify
`example-cell:tools:build:m-03@1`.
Its `contributes` list is `["example-cell:tools:build:b-11", "example-cell:tools:build:b-12@2"]`.
The latter pins brief 12's authored revision 2; it does not refer to milestone contract 2.
Its `requires-milestones` list may be `["stream-y:m-01@1", "stream-z:m-02@1"]` in
that same root. A cross-root dependency uses, for example,
`example-cell:other-tools:stream-y:m-01@1`, with `other-tools` registered there.
Legacy brief aliases `build/11`, `build:11` and `example-cell:tools:build:11`
continue to identify the same logical brief as `example-cell:tools:build:b-11`.
If only brief 12 needs Y's capability to start, only brief 12 declares that requirement.
Brief 11 can proceed independently. Z may be needed only for joined acceptance.
Splitting Y's internal brief into three updates Y's contribution list and coverage;
consumers still refer to Y's same promise version. Changing Y's supported promise
requires a new version and explicit consumer adoption.

## 5. Graphs, waves and readiness

A consumer MUST distinguish the execution graph from the acceptance graph:

- Execution contains existing brief dependencies and explicit brief-to-milestone start
  requirements. Existing brief `wave` remains derived from its brief `depends` only.
  Milestone gates are separately shown; a wave number alone cannot mean ready.
- Acceptance contains milestone-to-contributing-brief completion edges and
  milestone-to-prerequisite-milestone edges, as well as each brief's execution needs.
  Cycle detection MUST run over this combined graph before claiming a viable path.

In these graphs an edge points from a consumer to what it requires. A brief requiring
its own containing milestone forms a cycle and MUST be rejected, including indirect
cross-stream cycles. A milestone MUST NOT be assigned a hand-authored wave. Reports
MAY derive a span of its contributing briefs' waves, clearly labelled a summary rather
than an outcome sequence. A milestone can cross waves; a wave can serve several milestones.

Unresolved identities, unreadable roots, inaccessible acceptance records and unsupported
versions MUST produce `unknown` coverage/readiness, never “no dependency” or “done”.
A known unsatisfied requirement is `blocked`; missing information is not proof of a block
or proof of readiness. Reports MUST retain known blockers alongside unknown coverage.
Existing parked/paused dispatch policy remains in force: a required parked-stream item
is a visible obstacle for a decision, not automatic permission to dispatch it.

## 6. Completion, acceptance and present availability

The delivery view MUST distinguish:

1. Work remaining: contributing/prerequisite briefs not yet `done`.
2. Work complete, acceptance outstanding: completion requirements met but no qualifying
   acceptance for this promise and subject.
3. Accepted for a named subject: an authorized acceptance with evidence exists.

These are derived views, not manually advanced brief statuses. `implemented` and `verified`
remain unfinished; withdrawn work MUST NOT count as completed. A withdrawn contributor
requires an explicit scope-preserving replacement or a new promise version.
An accepted prerequisite qualifies only for the consuming milestone's stated environment,
interface and workload profile. Historical acceptance in staging does not prove production
availability. The acceptance criteria MUST say which current checks or freshness bounds
are required when readiness depends on live state; absent observations remain unknown.

Acceptance MUST reference an existing authorized decision/evidence mechanism, not create
an automatic approval or new desk role. Its immutable receipt MUST identify:

- Milestone ID/version and exact contract source commit/path.
- Assessed subject: relevant repository/artifact revisions, deployment/environment and
  configuration identity, without secret material.
- Source revisions and identities of completed contributors, required milestone acceptance
  receipts, criterion results and retrievable evidence.
- Observation time, verifier identity and the authorized acceptance decision reference.

An incomplete or failed criterion cannot be accepted by a report. Evidence unavailable
at read time MUST be reported as could-not-check. A later incident, withdrawal or changed
subject MUST NOT erase an earlier acceptance; record a superseding/revocation decision
through the same existing mechanism and show current availability separately. A revoked
acceptance MUST NOT satisfy new readiness checks. New versions are not accepted by inheritance.
Retirement and identity withdrawal are recorded through existing authorized decision
records bound to the milestone ID/version, not an undeclared frontmatter status key.
Consumers MUST consult those decisions; an unavailable retirement decision is unknown,
never permission to erase identity or infer satisfaction.

## 7. Change propagation

| Change | Required effect |
|---|---|
| Split/add/replace implementation work, same promise | Update canonical contributions and criterion coverage; recheck dependencies and cycles. Reverse views update automatically; consumers do not edit their references. |
| Add work to an already accepted version | Preserve its receipt. Report new plan work separately; do not silently invalidate past acceptance or extend what its evidence proved. Assess the changed subject afresh if relied on. |
| Change scope, criteria or prerequisite promise versions | Create a new contract version. Enumerate affected consumers; adopt through an explicit reviewed change. Never silently redirect old refs. |
| Remove/withdraw a required brief | Show completion unmet until replacement or scope decision; preserve withdrawal and completed evidence history. |
| Retire a milestone | Preserve addressable versions and acceptances; enumerate live dependants. Do not treat deletion as satisfaction. |

Acceptance of a changed plan MUST bind its new source revision. Existing brief version,
Task/Verify amendment, risk conservation, design approval and human decision requirements
continue to apply; milestone edits provide no exemption. Use the existing context-handoff
amendment mechanism to identify affected unfinished briefs and consumers.

## 8. Stream and report views

A stream README SHOULD show each milestone's title, support scope, work remaining,
acceptance state, blockers and evidence links. Membership, completion and reverse views
MUST be generated from canonical records, not a second hand-maintained table.
A report MUST let the reader select an outcome and see its direct contributors, additional
prerequisites, deduplicated remaining work and uncovered criteria. Broad maintenance
streams MAY have independent outcome tracks; no default cumulative m-01→m-02→m-03 chain.

The prerequisite graph MUST display only unfinished briefs (`status != done`) and
unsatisfied milestone requirements, with completed prerequisite evidence accessible by link.
Omitting done nodes MUST NOT omit a still-required execution/acceptance gate. Known
required work from parked streams remains visible with its hold explained; unrelated
parked work is excluded. Paths with unknown coverage MUST NOT be called definitive critical paths.

At the top, show six clearly named brief-count lines: Total work, All work remaining,
Not started, Being implemented, Awaiting verification, Awaiting final approval.
Total work counts all non-withdrawn briefs in the selected expanded plan, including done.
Map the last five to non-done/non-withdrawn, todo, in-progress, implemented and verified
respectively. Unknown lifecycle values make the affected reading incomplete.
Blocked briefs count in remaining and retain a separate visible explanation; withdrawn
briefs are disclosed separately and are not unfinished executable work. The four status
lines therefore need not sum to remaining. Counts are brief counts, not effort or percentages
of a usable outcome. Acceptance outstanding stays visible even when remaining work is zero.

History covers the last seven calendar days individually plus the preceding three
seven-day periods at their period ends. Label dates and observation timezone. Use the
membership/dependency graph and statuses recorded at each historical point, show scope
changes beside total-work growth, and disclose missing samples as unknown. Never project
today's membership backwards or replace missing readings with zero. Distinguish historical
scope from any optional fixed-scope comparison. Deduplicate shared prerequisites at each
reading; always disclose archive/root coverage and source revisions.

## 9. Acceptance cases for the future implementation

A conforming milestone implementation MUST demonstrate at least:

- Brief 11 starts while its containing milestone's final-only prerequisite is outstanding;
  brief 12 with an explicit capability requirement remains blocked.
- Internal decomposition changes without editing downstream capability references;
  an incompatible promise change does not satisfy a consumer pinned to the old version.
- Direct and cross-root indirect cycles, including own-milestone start dependencies, refuse.
- Unknown roots/refs/versions, inaccessible evidence and revoked acceptances cannot appear ready.
- All contributors `done` with missing joined acceptance shows acceptance outstanding.
- An accepted staging outcome does not satisfy a production-only criterion.
- Withdrawal does not finish a requirement; shared briefs are counted once; historical
  scope changes and missing samples remain visible.
- Existing non-opted-in streams keep their lifecycle, dependency and dispatch behavior.

## 10. Adoption and follow-on work

This is a specification draft, not a rollout. First implement explicit capability
advertisement/refusal for milestone records, stream opt-in and brief start requirements.
Old readers currently tolerate unknown keys in several places: inserting new YAML keys
alone is unsafe because they may silently ignore a required gate. The negotiated
brief schema `brief-v4` (allocated in brief §3.5 with `schemas/brief-v4.json`; no
supporting release yet) MUST be used for `requires-milestones`, and a conforming linter
refuses the key on brief-v1–v3. No release support entry or live declaration is added
by this draft; the record loader below adds `schemas/milestone-v1.json` for the record
frontmatter only.

The implementation handoff MUST enumerate parser/schema/lint, graph resolution, eligibility,
Next-up/dispatch, board/deskboard, historian/export and trace report consumers. Unsupported
required semantics MUST stop the affected operation with a diagnostic. Legacy operations
remain unchanged where no milestone capability is required. Wire the existing graph alias
registry for repository identity rather than introducing another cross-root registry;
the new milestone-reference syntax still needs its own negotiated typed resolver.

Author-spec would author outcome, scope, criteria and authority; author-brief would map
contributors and start requirements and validate cycles; trace-path-to-live would select
outcomes and explain evidence and remaining work. Stream scaffolding and generated README
views must agree with these contracts. Authoring skills may capture clearly labelled
scoping proposals while support is absent. Operational authoring and consuming behavior
must follow coordinated implementation after the contract is ruled; this draft alone
does not establish operational support.

Pilot one stream with multiple useful outcomes and one cross-stream capability dependency
before any broader adoption. Kubernetes is an illustrative candidate: a runnable test cell,
operationally qualified service, and migration/consumer retirement are different promises.
Those names do not assert existing brief membership, evidence or approved milestone order.
The pilot must demonstrate §9, reader refusal and readable history. No compulsory backfill
of existing streams, no new task queue and no additional universal approval desk.

Open implementation decisions: exact capability-negotiation envelope and release/schema
allocation; acceptance-receipt adapter to existing decision/evidence records; eligible pilot
and its outcome-specific acceptance authority. These need concrete decisions before rollout;
they do not prevent reviewing this proposed semantic contract.

## Reader negotiation implementation boundary

The envelope/stream opt-in allocation from §10 is now defined by
[reader-capabilities-v1](reader-capabilities-v1.md). The shared pure assessment and
named legacy consumer preflights do not implement milestone assessment, dispatch or
acceptance; the record loader below reads records only. Those capabilities remain
unadvertised. Operational milestone declarations and adoption remain held until
coordinated readers are qualified.

## Record loader implementation

`statusgen/report/milestone/plan.go` is the record reader for §2–§3.
It is not advertised: statusgen's reader-capabilities document still omits
`milestone-v1`. The report assesses each opted-in stream's `reader-requirements`
against that same advertisement before reading anything, so until the capability is
advertised it leaves the records unread and the stream's milestone coverage unknown.
The board and the lint read the records only to hold work back, never to let it start,
so they don't wait for the advertisement. Separately, the lint and write paths' tree
gate still refuses an opted-in tree, so today those read records only in a neighbouring
repository, while a query such as `--eligibility` also reads the ones here. The loader grants no dispatch, approval or acceptance.

**Opt-in.** A stream opts in only through its README's top-level `reader-requirements`
envelope: any required operation that lists `milestone-v1` as a schema or semantic.
Body prose never opts in. A stream without that envelope entry is legacy: its
`milestones/` directory, if any, is not read, and its lifecycle, dependency and
dispatch behavior are unchanged. An unreadable envelope leaves milestone coverage unknown.

**Location.** Records are regular files named `m-<NN>-<slug>.md` directly under
`docs/streams/<stream>/milestones/`; a `README.md` index there is ignored. The host
adapter reads through a root-confined filesystem view. A symlink, nested directory or
special entry is refused; any other unrecognized entry leaves coverage unknown
because it may hide a record. A missing or unreadable `milestones/` directory of an
opted-in stream is unknown coverage, never an empty plan.

**Identity and version.** The owning root is the graph alias registry's cell and its
`self:` alias (or its single published alias). The `milestone` key resolves through the
shared typed reference resolver with the milestone profile; it must carry no `@`
selector and must name the owning cell, repository and stream. The earlier draft
`<cell>:<repo>:<stream>/m-<NN>` spelling and registered repository aliases normalize
to the same identity. The graph alias registry does not yet list historical aliases
for a repository, so in production only the registered alias itself matches; a record
naming an older alias is refused as an ownership mismatch. The version is `contract-version`; filenames and `-vN` suffixes
are never read for identity or version. Two records with the same identity and version,
including through an alias, are both refused with both locations named; other records
still load. Distinct versions of one identity are all retained.

**Fields.** The §3 key set is closed; missing, unknown or wrongly typed keys refuse the
record. `contributes` resolves with the brief profile and keeps each exact optional
authored-brief revision; a milestone reference there is a wrong-kind refusal, as is a
brief reference in `requires-milestones`. A title that is only an ID or wave label is
refused. `schemas/milestone-v1.json` describes the frontmatter shape; ownership,
duplicates, coverage and provenance are the loader's cross-record rules.

**Body.** Each §3 section must be present with content. `Acceptance` holds a Markdown
table whose first column is `ID`, one row per criterion, IDs `C<NN>`, unique.
`Coverage` holds a `Criterion | Contributors | Evidence` table: contributors are
comma-separated brief references that must appear in `contributes`; evidence is
comma-separated repository-relative paths; `—`, `-` or `none` marks an empty cell. A
coverage row for an undefined criterion, a contributor not in `contributes` or a
malformed table refuses the record.

**Coverage states.** The loaded plan is `known` only when no record was refused and no
gap was found. These gaps leave it `unknown`, with the record still loaded: a criterion
with no coverage row (uncovered, not satisfied); a criterion with neither a contributor
nor evidence (unmapped work — an empty `contributes` is justified only when every
criterion cites existing evidence); a contribution mapped to no criterion; a source or
evidence path that is missing, unreadable or not checkable offline (URLs and issue
references); and a prerequisite version that is not a loaded record. A source or
evidence path that is absolute or escapes the repository refuses the record. Records
carry identities, versions, criterion IDs and paths only: no body text, credentials,
or private repository names behind unpublished aliases enter the plan.

## Combined graph implementation

statusgen builds the §4–§5 combined graph from the scanned briefs with their own `depends`
and `requires-milestones`, the loaded milestone records, and a contributor's state at its own
root's selected source snapshot. It does not fetch, claim, approve or write. The report's
graph (`statusgen/report/milestone/graph.go`) covers one repository, and what lies in another
is `unknown` to it. The board and the lint (`waits.go` there) also follow a reference into the
neighbouring repositories, so a cycle that crosses roots is visible.

**Neighbouring repositories.** A repository is read from its checkout next to this one, under
the alias that `docs/streams/graph-repos.yaml` gives it. It is not opened, and what is asked of
it is `unknown`, when the register does not publish its name, when this repository can be read
by people who may not know of the other one, or when the checkout names itself otherwise.

**Edges.** A brief points to each brief it `depends` on and to each milestone version it
lists in `requires-milestones`. A milestone points to each contributor and to each
prerequisite milestone version. These are the only edges. Membership is derived from
`contributes`, keyed by the canonical brief identity, so a brief named by two spellings
or shared by two milestones counts once. A brief gets no start gate from a milestone it
contributes to, and no milestone is chained to another unless a record lists it.

**Completion.** A milestone with known remaining work is `blocked`: a contributor that is
not `done` (`implemented` and `verified` are unfinished), a withdrawn contributor, or a
prerequisite with its own blockers. A contributor the source port cannot observe (an
unloaded root, a missing brief, or a pinned revision that is not the observed one) is
`unknown`; the port never substitutes another revision. A prerequisite that is not a
loaded record version is `unknown`. Known blockers are kept alongside unknowns, and a
record's own coverage unknowns are carried with it.

**Start gates.** The graph supplies a brief's own explicit requirements. The
readiness integration below resolves those through current receipt observations.
Without such observations the graph's known blockers stay unsatisfied and absent
acceptance stays could-not-check. No requirement is met until a receipt can be read.
No final-only requirement is inherited by a contributor.

**Cycles.** A cycle that passes through a milestone, including a brief requiring its own
containing milestone and an indirect cycle across roots, is a lint PROBLEM on the stream that
owns the milestone and on each brief that waits for it, and the board holds such a brief. A
brief that is `verified`, `done` or `withdrawn` waits for nothing. Brief-only `depends` cycles
stay with their own check.

**Missing records.** A brief that names a milestone without a record of that exact version is
a lint PROBLEM. When it could not be told whether there is one, the lint says
`could-not-check`. The board holds the brief in both cases.

**Collisions.** A logical brief key claimed by more than one scanned brief (two roots
whose registries resolve to one cell and alias, sharing a stream and number) never picks
a winner. Every claimant is left out of the graph and the source port, and its start
requirements hold `could-not-check`, naming the collision. A milestone version declared
by more than one loaded record stays `unknown` for the same reason.

**Bounded detail.** A milestone's transitive blockers and unknowns are qualified once,
at the milestone they come from, and deduplicated, so a lattice of shared prerequisites
stays linear in the records. A start gate's hold reason lists at most 20 entries and
counts the rest.

`TestPlan` and `TestMilestonesNextDoor` in `statusgen/report/milestone` exercise this contract.
Exporting milestone nodes from `--graph`, stream and deskboard views, dispatch
checks and report views remain later work; acceptance/readiness follow below.

## Receipt adapter implementation — milestone-support/06

The approved [DR-milestone-support-06](../docs/streams/decisions/DR-milestone-support-06.md)
is implemented by `domain.AssessMilestone` (`statusgen/domain/milestone.go`) and its reader
`ReadReceipt` (`statusgen/report/milestone/receipt.go`). The public domain API accepts
explicit normalized values and returns immutable historical receipt references plus
present `supported`, `blocked` or `unknown` applicability, with both blockers and
unknowns retained. It grants no effect admission. Readiness integration is described below;
dispatch/pickup remains /10. No acceptance capability is advertised or activated: nothing
installs the reader's `Sources`, so for every milestone it could not be checked whether it was
accepted. An `accepted` that somebody typed in a record is no proof.

An explicitly selected repository Evidence file contains `MilestoneManifest` with
schema `milestone-receipt-v1`. Its bytes are compact JSON with sorted object keys,
array order preserved, standard encoding/json escaping and positive integer version
selectors; its SHA-256 digest excludes the later human decision pointer. The host
requires those exact canonical bytes and their selected digest. No directory scan,
branch, ambient HEAD, newest artifact or implicit profile is a fallback. The Coverage
Evidence path links this explicit manifest; it is not an approval store.

The manifest fields are `schema`, `milestone` (typed versioned reference), `contract`
(an EvidencePointer), `subject`, `contributors`, `prerequisites`, `criteria`,
`authority`, `observed-at` and `evaluator`. An EvidencePointer identifies repository,
full commit, root-relative path, digest and row/anchor; snapshot hosts confine paths
and establish anchor/record provenance. The subject contains exact domain Candidates,
artifact digests, environment/configuration manifest digests, interface and profile.
Contributors carry canonical brief identity, UUID, authored revision, source and exact
Evidence pointers. The protected contract supplies the contributor pins, criterion
set and criterion-to-contributor mapping; the producer cannot shrink any set.
Each criterion records result, observation time, verifier, provenance pointer and
immutable evidence. The selected provenance must match that criterion's contributor,
verifier, time and environment. Prerequisites bind exact milestone version, manifest
digest, decision pointer and environment/interface/profile; this bounded adapter
requires exact profile equality and invents no compatibility conversion.

The reader parses the milestone record at the manifest's contract snapshot with the record loader,
and the authority policy selected by its Acceptance authority section. The policy
artifact uses `milestone-authority-v1`: `schema`, exact `milestone`, bound
`decision-issue`, authorized `humans`, existing
`duty` policy and mandatory `separate-acceptor`. Its source pointer is external to
its bytes, avoiding a self-digest cycle. Both source commits require an observation
proving reachability from the declaring root's protected default branch. An observed
unmerged source blocks; unavailable protection/reachability is unknown. The pure core
checks these independently of host admission. Owner/team metadata grants no authority.

The entire unedited human comment is a `MilestoneDecisionPayload` JSON object:
`schema: milestone-decision-v1`, `milestone`, exact `contract`, `manifest` digest,
`disposition` and optional `replaces` decision pointer. Dispositions are `accept`,
`reject`, `hold`, `revoke` and `supersede`. A successor must name its exact replaced
repository/issue/comment/content-digest pointer. The same-repository issue explicitly
carries `<!-- milestone-decision: <canonical milestone@version> -->`; DR/brief markers
are insufficient. The comments come from the forge snapshot, and `gate.Rulings` says who wrote
each: a person of the human map, by forge id. Software, a comment posted by software on a
person's behalf and an edited comment decide nothing.
Duplicate/unknown payload fields are refused and unknown versions remain unknown.
Actor corroboration, discussion prose, issue closure and completed work never accept.

Trusted host composition supplies exact historical verification records and selected
provenance. Whether a brief's checks pass at the exact candidate is the word of the gate that
judges briefs; `EvaluateDuty` and `Corroborate` then say who made the evidence;
no milestone is coerced into WorkIdentity or given a fabricated workflow instance.
The existing identity owner must select the acceptor's accountable lineage; a login,
key or issuer is insufficient. Missing selectors, lineage or evidence-only criteria
without delivered trusted brief provenance remain unknown. No production selector is
installed here, and a caller that echoes manifest claims is not a trusted composition.

Authorized revocations/successors use the bound acceptance policy and exact original
receipt. Unauthorized comments, including malformed forged successors, are quarantined
before they can become conflicts. A same-issue observation from a mapped policy
human whose comment is edited or whose recognized decision payload is malformed
retains an unknown hold; it never authenticates or accepts that changed content.
An exact authorized restricting successor with overlapping contributor lineage also
holds current applicability, while separation remains mandatory for acceptance. Different-target revocations do not revoke this
receipt; conflicting authorized successors make present applicability unknown alongside
known holds. Complete decision-thread coverage is mandatory; missing pages cannot prove
no revocation. The host lists the comments that it knows were posted on the issue; one that is gone
is an unknown hold, because the forge does not say that a comment was deleted. Accepted history remains addressable after revocation, evidence loss,
expiry or subject change. It also remains when a contributor or a prerequisite cannot be observed, when a
contributor is no longer `done` or has lost its support, when the manifest, the contract or the policy
cannot be read, and when nobody can say whether a source is merged. Such an entry is `Unchecked`: the
acceptance is on record, it was not judged again in full, and it never supports the milestone or serves as
another milestone's historical prerequisite: for such a prerequisite the host reports an error, not
"never accepted". A file that cannot be read hides what it says itself and no more. Without the contract the
receipt is held to its own contributors, criteria and prerequisites. A contract that can be read is always
judged by its text, also where the host cannot say which policy it selects or which files were there with it:
then only those two are unknown. Where the host cannot say which policy the contract selects, the policy that
the receipt names stands in for it: its people are heard, and what anybody else says, a revocation included,
is set aside as from a person without that authority. The entry is then no more than the word of a person
whom the receipt's own policy names. Without the policy the duties are not
judged, but the claims must still belong to the record. Nor can anybody say then who may decide, so the
entry is the word of a person of the human map and no more, a revocation is an unknown, and the report
repeats none of it. What was observed and speaks against the receipt or the person still leaves no history.
An unseen contributor explains a criterion without proof only if the receipt lists that proof as this
contributor's own evidence. A contributor that was observed with claims that no selector vouches for leaves no
history either: the acceptance then rests on provenance that was shown and not corroborated, which is more
than a contributor nobody could look at. An unreadable manifest is
looked for under the milestone and contract that are asked about. Current applicability additionally checks every selected
Evidence pointer, exact source/subject, explicit evaluator and time bounds, prerequisite
availability and shared `readercaps.Assess`; no freshness duration is defaulted.

`TestMilestoneAcceptSubject`, `TestMilestoneRevocation` and `TestMilestoneReceiptUnread` in
`statusgen/report/milestone` exercise the reader, the record loader, the authorship of comments
and the assessment, including the planted second-contributor evidence substitution and the
protected-source checks below the reader. Fixture observations are not human outcome acceptance
or live-state qualification.


## Readiness implementation — milestone-support/07

[DR-milestone-support-07](../docs/streams/decisions/DR-milestone-support-07.md) approves one
readiness result over the combined graph. `statusgen/report/milestone` (`graph.go`) computes it for
the milestone report, and `statusgen/board` (`edges.go`) reads the same records for a brief's own
start gates.

Each outcome reports separate remaining-work count and list, completion, acceptance, current
availability, typed holds and incomplete coverage. Remaining work goes through contributing and
prerequisite milestones and names each brief once. Implemented and verified work stays unfinished.
Withdrawn work is a blocker, never progress. Missing pins, records and observations stay unknown;
known blockers are kept beside unknowns. Completion also requires that every prerequisite is
accepted.

`milestone.Accepted` puts a `domain.MilestoneAssessment` in the words of the report and does not
derive acceptance again: `accepted` only when the assessment is supported and nothing about it is
unknown; a revoked or superseded receipt is never `accepted`; where anything could not be checked
it says nothing, and the report then shows could-not-check. The report takes these answers by
milestone reference in `Request.Accepted`; no caller fills it yet.

Only the brief's explicit start gates hold its start. While no receipt source is installed, such a
gate is never satisfied: a contributor that is not done fails it, and otherwise it could not be
checked. It removes no other hold. No CLI envelope, production selector, reader advertisement or
admission authority is added. Operational selection and activation remain with /10 and /14.

`TestMilestone` and `TestMilestoneStates` in `statusgen/board`, and `TestReport` and
`TestMilestoneAccepted` in `statusgen/report/milestone`, exercise this.
