# The dependency graph — design spec

**Status**: adopted for authoring. This document is the public definition the brief
template and `brief-rules.md` point at when they document the reserved graph keys
(`gates:`, `feathers:`, the `id:`/`supersedes:` identity keys) and the reference grammar.
It defines what those keys mean; the *gating behaviour* they will eventually drive is
reserved, not yet live (§3.6).

## 0. Summary

Every ordering, behavioural, and cross-repo dependency between briefs is a **typed
frontmatter field**, not a prose sentence in a README. The graph those fields describe
is a **derivation** — `union(all briefs' frontmatter)` — never a hand-maintained file.
Under `schema: brief-v2` the new edge keys are **reserved**: parsed, type-checked, and
validated by `statusgen --lint`, so a tree can carry them and a tool can read them, while
the behaviour that consumes them (holding a brief out of the ready queue because an edge
is unsatisfied) lands later. Reserving the keys now costs one parser stanza; adding them
after a release costs another schema bump and a second migration.

## 1. The problem, stated plainly

A board expresses three kinds of edge between units of work:

1. **build-dep** — this brief consumes another brief's deliverable.
2. **ordering / behavioural** — nothing is consumed, but the other work must be in force
   first (a migration order; a process or skill change that must land before this work is
   safe).
3. **cross-repo / cross-stream** — the other work lives in a different stream, or a
   different repository, whose state this repository's own history does not contain.

Only the first is machine-read today (`depends:`). The other two survive as prose in a
README's critical-path section or as rows in a hand-maintained table — which means a tool
cannot see them, cannot explain why a brief is held, and cannot notice when the prose and
the frontmatter disagree. This spec makes all three typed.

## 2. Design principles

1. **No prose-only edges.** Every ordering, behavioural, or cross-repo dependency is a
   typed frontmatter field. Prose survives as the human explanation — a caption attached
   to a structured edge (`reason:`), never the source of truth.
2. **Every gate has an owner.** A behavioural gate must point at a brief (or a tracking
   issue) that owns clearing it. "That change must land first" is not an edge until
   something owns landing it.
3. **Distributed source of truth; a single hand-maintained graph file is forbidden.** The
   edges live in per-brief frontmatter, each brief a separate file edited on its own
   branch. The graph is a *derivation*, never a document — there is no file whose merge
   conflict, lint freeze, or regen failure can take the graph down, because the graph is
   recomputed from the same files the work already lives in.
4. **Derive on demand, in git, current on every branch.** The graph is computed from the
   branch's committed content (plus the working tree for a local run). Checking out a
   branch *is* checking out its graph. Any materialised view that exists is generated,
   single-writer, and lives outside the merge path.
5. **Hierarchical namespace, composed the same way at every level.** Nodes nest
   cell → repo → stream → brief; unions compose the same way at each level, under one
   ownership rule (a node lives in exactly one parent).
6. **Could-not-check fails closed, bounded, and loud.** An unresolvable or stale
   cross-repo edge holds back only the briefs that declared it, and names them — bounded,
   loud, self-selected beats unbounded, silent, universal.
7. **Incremental, view-preserving landing.** Fields land as optional-but-known keys. A
   repo that has not migrated loses nothing it has today.

## 3. The typed edge schema

### 3.1 The edge-type taxonomy

Every edge carries exactly one `type`. The type determines what "satisfied" means and
what an unsatisfied edge does to whether a brief is ready to dispatch:

| type | Meaning | Satisfied when | Effect while unsatisfied |
|---|---|---|---|
| `build-dep` | the target's deliverable is consumed by this brief | target brief `done` or `verified` | brief ineligible for the ready queue |
| `ordering-gate` | no artifact consumed, but the target must land first (sequencing, migration order) | target brief `done` or `verified` | brief ineligible for the ready queue |
| `behavioural-gate` | a behaviour / process / skill change must be in force before this work is safe | the **owning brief** `done` or `verified` | brief ineligible for the ready queue |
| `human-gate` | a human act clears it — a ruling, a sign-off, a granted scope | the referenced **issue closed**, or a dated human assertion on the edge | brief ineligible for the worker pool; it surfaces on the awaiting/gate queue instead — a human's work item, not a dispatch candidate |
| `external-env` | an infrastructure / environment precondition | the referenced tracking issue closed, or an operator assertion | brief ineligible; rendered in the env-blocked awaiting segment |
| `external-repo` | a resolution class, not a semantic of its own: the target lives in another repository. Combines with one of the above | per the underlying type, read from the target repo's derived view | per the underlying type; if that view is missing or stale → could-not-check, held closed and named (§4.6) |

Two consequences worth stating flatly:

- `depends:` entries are `build-dep` edges by definition — nothing changes for them.
- A `human-gate` edge **requires an issue target.** A human gate with no tracking issue
  is an invisible wait, so the lint makes it a PROBLEM on the edge form: file the issue,
  or the edge does not parse as a human gate.

### 3.2 `depends:` / `unblocks:` — existing fields

Unchanged in form: in-repo `<stream>/<NN>` references, `checkRef`-validated against the
current root's known streams, same-wave lint, and the existing satisfied-when rule. A
`depends:` entry is a `build-dep` edge. `unblocks:` is its inverse — the same edge
declared from the enabling end.

### 3.3 `feathers:` — cross-repo / cross-stream edges, and the reference grammar

`feathers:` is a reserved optional-but-known frontmatter field for edges whose target is
in another stream or another repository — the edges a README "feathering table" carries
today, made typed.

**Reference grammar** (also used by `gates:` targets and by graph queries):

```
<stream>/<NN>                        in-repo brief        (existing form, unchanged)
<repo-alias>:<stream>/<NN>           cross-repo brief
<repo-alias>#<issue>                 cross-repo issue
#<issue>                             in-repo issue
<cell>:<repo-alias>:<stream>/<NN>    cross-cell brief     (reserved form)
```

The grammar is deliberately **hierarchical and elision-based**: each omitted prefix
segment means "same as the declaring brief" — omit the cell and you mean your own cell,
omit the repo and you mean your own repo. A cross-cell reference needs no schema change
later, only a longer reference.

Repo aliases resolve through a checked-in registry, `docs/streams/graph-repos.yaml`
(`schema: graph-repos-v1`), which maps each short alias to its cell. Deliberate choices:

- **Canonical node ids in emitted output always use the fully qualified form.** Short
  aliases are an authoring convenience only — ambiguous short names are a known trap, so
  emitted output never relies on one.
- **The registry is a validated file of its own schema**, not an entry in any operational
  config the write path reads. The graph must never be able to take the write verbs down,
  so its registry is isolated from them.
- **An alias may reserve a namespace without publishing its target.** In a public tree,
  an entry for a repository that is not publicly named carries `repo: null` and
  `unpublished: true`: the alias still parses and lint-validates, but resolving a
  reference past it is a could-not-check from this tree, never a silent answer. The full
  mapping lives in that repo's own registry.

**Entry shape** — a scalar reference (defaults: `type: build-dep`, no reason) or a
mapping that carries the why:

```yaml
feathers:
  - <repo-alias>:<stream>/<NN>              # scalar: build-dep, no reason
  - ref: <repo-alias>#<issue>
    type: external-env
    reason: "<the machine-attached why>"
```

**Why a separate field rather than widening `depends:`.** The `depends:` validator hard-
fails any reference whose stream is not in the current root's known set — by design, and
that check is load-bearing (it catches typos against a closed set). Cross-repo references
are resolvable only against a view that may be absent or stale, so they need three-state
treatment (satisfied / unsatisfied / could-not-check) that `depends:` deliberately does
not have. Different failure semantics → different field.

### 3.4 `gates:` — behavioural / ordering edges

`gates:` is a reserved optional-but-known field for must-precede edges that are not
build-deps. Every entry is a **mapping** — `type` and `reason` are required (unlike
`feathers:`, where a scalar defaults sensibly), because the entire point of the field is
to make the "why" machine-attached:

```yaml
gates:
  - on: <stream>/<NN>                        # any reference from the §3.3 grammar
    type: behavioural-gate
    reason: "<why this work is unsafe until the owning brief is in force>"
  - on: "#<issue>"
    type: human-gate
    reason: "<the decision this work needs first>"
```

`on:` accepts the full §3.3 grammar, so a gate may be cross-repo
(`on: <repo-alias>:<stream>/<NN>` with `type: ordering-gate`).

### 3.6 Schema versioning — reserved under brief-v2, executed since graph-execution/01

`gates:`, `feathers:`, and the identity keys (`id:`, `supersedes:`, and the per-Verify-row
`id`/`target`) landed **reserved under `schema: brief-v2`** at the derived-board/03 flag-day:
parsed, type-checked, and lint-validated, with the gating behaviour deferred. The
alternative to reserving them — adding them as loose optional keys under the current
schema — has a fail-open hazard: an old pinned tool silently ignores an edge it does not
understand and dispatches past it, which is the exact edge class this design exists to
close. A schema bump makes that fail-closed instead: a tool pinned below the release that
understands brief-v2 **refuses** a brief-v2 tree rather than misreading it. That refusal is
the property worth the one-time flag-day, so the keys were reserved at the bump rather than
retrofitted after it.

`gates:`/`feathers:` stopped being reserved at graph-execution/01: the eligibility
evaluator (§3.7) now reads them and every consumer (Next-up, the drive frontier) reads its
verdict. The `checkBriefV2Semantics` NOTICE that used to say "gates: N edge(s) (reserved,
not gating)" is retired — restating "reserved" would be false once the edge actually gates
dispatch. `id:`, `supersedes:` and the per-Verify-row identity keys remain reserved; nothing
in this repo executes them yet.

### 3.7 Executed semantics — the eligibility evaluator (graph-execution/01)

`statusgen --eligibility` computes, for every brief, one of three verdicts — the SAME
verdict Next-up and the drive frontier read, so a brief the board hides can never be
offered by the frontier and vice versa:

- **`eligible`** — no hold. The brief may be dispatched (subject to the caller's own
  status/claim/wave rules, unchanged).
- **`held`** — at least one `gates:` edge, or one unsatisfied `depends:` entry, blocks it.
  Held briefs are excluded from Next-up.
- **`eligible-with-notice`** — no hold, but at least one `feathers:` edge is unsatisfied or
  could-not-check. Offered, rendered with its notice — a feather never excludes.

Each hold/notice carries a **state**, three-way, never collapsed
(`docs/three-state-instrument-rule.md`):

- **`satisfied`** — the target is `done`/`verified` (a `gates:`/`depends:` target) or, for a
  `feathers:` edge, simply resolved.
- **`unsatisfied`** — the target resolved but is not yet `done`/`verified`. The everyday
  case: the prerequisite just has not landed yet.
- **`could-not-check`** — the target could not be resolved AT ALL from this tree: an alias
  the registry marks `unpublished: true`, an alias whose sibling checkout is absent next to
  `--root`, a forge-backed target (`#<NNN>`, `<alias>#<NNN>`) — the evaluator never reads the
  forge, regardless of `--forge` — or a cross-cell reference (`<cell>:<alias>:<stream>/<NN>`,
  no cross-cell resolution exists yet). A `gates:` edge in this state HOLDS the brief, same
  as `unsatisfied`: "cannot look" is never silently treated as "looked and found
  satisfied". A `feathers:` edge in this state is a NOTICE, same as `unsatisfied`.

The evaluator runs **offline, from the tree alone** — it never starts a forge process or
makes a network call, independent of whether the run passed `--forge` (that flag governs
other checks' forge reads, never this evaluator). A `gates:`/`feathers:` edge that names a
GitHub issue is therefore always `could-not-check` here.

**Could-not-check visibility.** A hold caused by a could-not-check edge — a registry or
sibling-checkout gap, not a genuine "not done yet" — is named on a full `--lint` run as a
`[eligibility-could-not-check]` NOTICE (`NOTICE: [eligibility-could-not-check] <brief>: held
by <ref> — could-not-check (<why>)`), so the gap is visible on main's daily lint, not only in
a dispatcher's `--eligibility`/`--next-up` output.

**Consumers.** `eligibleBase` (`statusgen/nextup.go`) and `briefFrontierState`
(`statusgen/drivefrontier.go`) read the evaluator's verdict for a brief-v1 or brief-v2
brief's `depends:`/`gates:` decision instead of walking `b.Depends` in isolation — the same
map, computed once per board build. Nothing about the score changes (F-09 boundary):
eligibility is a gate, never a score input.

**What instant the graph actually records, after graph-execution/01 + 07.** The evaluator
above computes a live *verdict* — it does not itself write a timestamp anywhere. The only
recorded instants this pair of briefs adds are derived, after the fact, from
`docs/streams/.history.jsonl` (`statusgen/flow.go`, graph-execution/07): for a brief with
`depends:`, its `eligible_to_start` instant is the LATEST of its dependencies' own earliest
recorded transition to `done`/`verified`; for a brief with none, it is that brief's own
earliest historian record. This is a **replay against `depends:` only** — a `gates:`/
`feathers:` edge (cross-repo or forge-backed) is not walked, since replaying it would need
either a forge read this evaluator deliberately never makes or a sibling checkout's own
historian, neither of which graph-execution/07 takes on. What the lifecycle graph **still
does not record**, after both briefs: a true work-start event. "Active work time" remains
the `in-progress`-dwell PROXY `--flow-efficiency` already shipped (a stage dwell, not a
work-start-to-first-commit measurement); "eligible_to_start" is a *replayed* instant, not a
live one — a brief-history append still never writes an "eligible now" record the moment its
last dependency clears.

### 3.7.1 The handoff edge (graph-execution/45)

A producer brief (brief-v2 and later) may declare `handoffs:`, a list of
`{consumer, needs, contract}` entries. Each names one consumer brief, the one line it builds
on, and the producer Verify row that proves it. The lint requires the contract row to be in
the producer's own Verify table and the consumer to list the producer in its own `depends:`;
under brief-v1 the key is a parse PROBLEM. The handoff is an extra satisfaction path for that
one `depends:` edge, not a new edge type and not a new lifecycle state.

The evaluator decides the edge from the caller's receipt observation (`EligibilityInput.Receipts`),
never from the forge. A valid `consumer-receipt-v1` receipt satisfies the edge; a hold carries
exactly one code and owner; no observation is `could-not-check` with the reason
`receipt-unavailable-offline`. Every other `depends:` edge, every `gates:` entry, a human gate,
milestone holds and every release gate are evaluated exactly as before — a receipt satisfies
none of them. `flow.go` starts a receipt-satisfied edge's clock at the producer's first
delivered transition, and the drive frontier reads the same verdict, so lead time and the
frontier agree with the board.

A receipt is `receipt-stale` when the producer's `version:` changed after landing, when its
contract row ran against an earlier delivery, or when main undoes the delivery after landing.
The undo check reads every commit from the landing to main's head, side branches included, and
counts a commit as a revert when its message is git's own revert of the landing commit or of
the delivering pull request's merge, or when its change inverts the delivery on every compared
path. Main's head also reads as a revert when it holds none of the delivery's changes on those
paths. The compared paths are the delivery's own changes outside `docs/streams/` and other
than its changelog fragments (a top-level `changelog/<slug>.md` other than the README). A revert
pull request routinely keeps the stream README row and sibling-brief edits, and every release
cut deletes the fragments, so neither says whether the delivery was undone. A delivery with no
other path is compared on its stream documents without the producer brief, then on the
producer brief, then on its changelog fragments. Known limits:

- **Partial revert.** A change that reverts some delivered paths and keeps the rest leaves the
  receipt valid. The producer's own verification catches the gap later.
- **Move reads as a revert.** A later change that renames or deletes every compared path, without
  reverting it, leaves main's head holding none of the delivery's changes, so it holds
  `receipt-stale`. This fails closed.
- **Code under `docs/streams/`.** A delivery that also puts code under that prefix has those
  paths left out of the comparison, so a revert of them alone is not seen.
- **Fragment-only delivery.** A delivery that changed only its changelog fragment is compared
  on that fragment, so the release cut that deletes it reads as a revert and holds
  `receipt-stale`. This fails closed.

The contract row's Runner SHA names the landing commit, or a later commit on main's first-parent
chain: the landing commit is an ancestor of it, and it is an ancestor of the main head. The
verifier runs at the head of main, so after any other change lands it cannot run at the landing
commit itself. A commit on a merged side branch is not on that chain and its row is ignored, as
is a SHA that names no commit. Among the rows that qualify, a row at the landing commit is
preferred; without one, the row at the most recent mainline commit stands; and a failing row
recorded after the chosen one beats it, so a pass never hides a later failure. Known limits:

- **Later changes to the delivery.** A later run tests main as it stands at that commit, which
  may include amendments to the delivered paths or to the contract row made after landing. The
  receipt names the landing commit and records the run's commit in its Runner, so a reader can
  see the gap. A main that undoes the delivery still holds `receipt-stale` through the undo
  check above.
- **Rejected alternative: compare the delivery.** Counting a later run only when the delivered
  paths and the contract row's Verify definition are unchanged since landing was considered and
  rejected. A producer amended after it lands, such as a follow-up that corrects a Verify row
  and its test, changes those paths on every commit after the amendment. Every run the verifier
  can make at the head of main would then read `receipt-stale` for good, and no admitted run
  could clear the consumer's receipt: the same dead end this rule exists to remove.

### 3.8 Milestone start requirements (milestone-support/05)

A `brief-v4` brief's `requires-milestones` entries are resolved over the combined
milestone and brief graph (`spec/milestone-v1.md` §"Combined graph implementation") and
written onto the brief as already-resolved `gates:` holds. The evaluator reads such an
edge's state as given instead of re-resolving its reference, so Next-up, the drive
frontier and `--eligibility` all see the same answer. A requirement is `unsatisfied` when
the milestone has known remaining work or forms a cycle with the brief, and
`could-not-check` when anything is unknown. It is never `satisfied` here, because
milestone acceptance is not yet observed. Only the brief that declares a requirement
is held by it: a milestone's own prerequisites never reach its contributors, and a
brief's `wave` still derives from `depends` alone.

## 4. The derived graph

### 4.1 Source of truth: distributed frontmatter — there is no graph file

The graph has no storage of its own. Its entire content is the typed frontmatter of the
brief files (`depends:` / `unblocks:` / `feathers:` / `gates:`), the stream READMEs'
generated status tables, and the small `graph-repos.yaml` registry. Every one of those is
an existing, independently-edited file on the normal branch/PR path. Consequences, each
load-bearing:

- **No merge collisions**: two branches adding edges touch two different brief files.
- **No freeze class**: there is no graph-write step that a single lint PROBLEM can abort
  into staleness. A malformed edge PROBLEMs its own brief; every other edge is unaffected.
- **No drift**: the graph cannot disagree with the briefs, because it *is* the briefs,
  re-read.

### 4.2 Derivation: per-branch, on demand

The graph is computed from the branch's committed content — nothing graph-shaped is
committed to the default branch by default, no out-of-band store that can drift from git.
Any materialised view that exists (a generated feathering table in a README, §4.7) is
single-writer and regenerated, never hand-edited.

### 4.4 The hierarchy: cell → repo → stream → brief

A **cell** is a configured scope of service — today there is exactly one; a multi-tenant
tier serves many. The graph must not hard-code "repo" as its top level, or the day a
second cell exists becomes a schema migration across every brief. So the containment
hierarchy is **cell → repo → stream → brief**, uniform at every level:

- **One ownership rule, applied recursively.** A brief lives in exactly one stream, a
  stream in exactly one repo, a repo in exactly one cell, a cell in one fleet. Every union
  at every level rejects double-ownership rather than merging it.
- **One composition operator.** `graph(stream) = union(briefs)`;
  `graph(repo) = union(streams)`; `graph(cell) = union(repo graphs)`;
  `graph(fleet) = union(cell graphs)` — the same operator by induction, not new
  machinery.
- **Stable identity across renames.** Each brief carries an `id:` — a uuid minted once at
  authoring and never reused. It is the key a fact log or an executor references when a
  brief is renamed, renumbered, or re-homed to another repo, and the reason the template
  says to mint one at authoring even while nothing gates on it yet: a uuid added later is
  a uuid with no history. `supersedes:` records object lineage — the briefs a given brief
  splits from or re-baselines — so a split or a re-baseline is a traceable edge, not a
  silent replacement.

**YAGNI boundary, stated explicitly.** Cell-ready by design now (cheap): the node-id
grammar carries the cell segment; the registry names each repo's cell; the union operator
is level-agnostic. Deferred until a second cell exists (not cheap, no instance today):
cross-cell reference resolution and trust, per-cell view discovery, and any cell-level
dispatch or visibility semantics. Every reference written today elides the cell and means
the sole cell; nothing written today has to change later.

### 4.6 Staleness and the could-not-check arm

A cross-repo edge is resolved against the target repository's derived view. When that view
is absent or older than a freshness bound, the edge is **could-not-check**: it holds back
only the briefs that declared it, and the board names them and says why. A cross-repo edge
never renders a confident satisfied/unsatisfied answer from a view the instrument could
not actually read — the three-state instrument invariant applied to the graph.

### 4.7 Generated views

A README feathering table, where one exists, becomes a **generated view** of the `feathers:`
fields — single-writer, regenerated between markers, the same shape a generated status
table has. Hand-editing a generated view is a lint PROBLEM.

## 5. Relationship to the board

This graph and the derived board (a stream README's generated status table) share one
substrate: the brief frontmatter and the stream READMEs. The board derives a brief's
**lifecycle cell** from its witnesses; the graph derives a brief's **edges** from its
typed fields. Neither is a field a human hand-asserts, and neither is a file committed to
the default branch that a merge conflict or a regen failure can take down.

The graph decides when a unit of work may start. A workflow pattern
(`spec/workflow-pattern-v1.md`) decides how that unit runs once it has started. Three
patterns ship under `spec/workflow-patterns/`. Two of them, `implementation` and
`research`, start from an authored brief or issue, which is already a node in this graph.
The third, `signal-triggered` (`spec/workflow-patterns/signal-triggered-v1.yaml`), starts
from a signal instead: a red main, a red scheduled check, a firing alert or a regression.
It has no node in this graph when it starts. Its human `file` decision either files a new
item or attaches the signal to an open one, and only that tracked item joins the graph,
with whatever edges it is authored with. The pattern's draft-PR exit then runs through the
same review lane as any other change.
