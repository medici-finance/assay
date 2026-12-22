# Stream view contract (v1 and v2)

A **stream view** is one stream's state as a single, versioned, self-describing
document: who the stream is, what it is for, where it stands, what changed in
a stated window, what needs a human, and — for every one of those sections —
where the content came from and whether it could be read at all.

This page is the contract. The Go types live in the importable package
`github.com/medici-finance/assay/statusgen/streamview` (statusgen itself is a
`main` package and cannot be imported); the producer-side parsing lives in
statusgen. The contract defines **shape and invariants only**: it introduces
no readiness or progress algorithm and no persistent store.

Contract identifiers: **`stream-view/v1`** (`streamview.Version`) and
**`stream-view/v2`** (`streamview.Version2`), which adds the mandatory
[milestones section](#milestones-v2). A v1 document is unchanged by v2 and decodes
exactly as before.

## Identity

A stream's canonical key is its **owning repository plus its stream slug**:

```json
"identity": {
  "key": {"repo": "example-org/repo-a", "slug": "shared"},
  "display_name": "Shared Stream"
}
```

- `key.repo` is `owner/name`. It comes from the stream README's `repo:`
  frontmatter when declared, else from the repository the producer was
  configured to read the root as. A declared repo that disagrees with the
  producer's, or no repo at all, is an error — an identity is never guessed.
- `key.slug` is the stream directory name (the README's `stream:`).
- Two repositories that both carry a stream named `shared` are two streams:
  `example-org/repo-a:shared` and `example-org/repo-b:shared`
  (`Key.String()`). `streamview.SameStream` compares keys only.
- `display_name` is the README H1 heading up to its em-dash tagline.
  Presentation only — it never identifies, and two streams may share one.

### Rename

v1 defines **no rename record**. Renaming a stream (a new slug, or a move to
another repository) produces a **new identity**. History does not transfer —
not by matching display name, mission text or brief titles —
`streamview.ContinuesHistory(prev, next)` is true only for an identical key.
A consumer that wants to show continuity across a rename needs an explicit
migration record, which a later contract version may add; until then, two
keys are two streams.

### Cell and access context

Authorization context sits **beside** the key, never in it:

```json
"context": {"cell": "cell-one"}
```

The same stream read from two cells has byte-identical `identity`. A consumer
must not key caches, history or comparisons on `context`.

## Versioning and negotiation

- Every document carries `"contract": "stream-view/v1"` (or `/v2`) as its first field.
  `streamview.SupportedVersions` lists the versions this package decodes, newest
  first.
- `streamview.Negotiate(offered, accepted)` returns the **first** entry of the
  consumer's `accepted` list (its preference order) that the producer offers.
  No common version is an error — never a silent fall back to the producer's
  newest or oldest.
- Within one version the field set is fixed. `streamview.Decode` reads the
  version first and returns `*UnsupportedVersionError` for an unknown or
  missing version *before* decoding the body, then decodes strictly (an
  unknown field is an error) and validates every invariant below. A consumer
  never "best-effort" reads a version it does not support.

- **v2 is additive and opt-in by negotiation.** A producer offers `v2` only for a
  stream that opted into milestones (`reader-requirements` naming `milestone-v1`);
  every other stream is offered `v1` only and its view is byte-identical to
  before. A v1-only consumer of an opted-in stream negotiates down to `v1` and
  receives no milestone section; a milestone-only consumer (accepting only `v2`)
  of a stream that did not opt in gets a negotiation error, never an invented
  empty section. A `v1` document that carries a `milestones` member, or a `v2`
  document that omits it, is invalid.

### Precedence

Where two sources could supply one value, the contract fixes the order:

| Value | Order |
|---|---|
| owning repo | README `repo:` frontmatter → producer-configured repo → error (never guessed) |
| mission | valid authored `mission:` block → legacy README prose outcome → absent |
| contract version | consumer preference order (first accepted that is offered) |

A present-but-invalid authored mission does **not** fall through to legacy
prose: it is reported as could-not-check with its diagnostics.

## Sections and availability

Every section carries a `provenance` object:

```json
"provenance": {
  "availability": "available",
  "sources": [{"repo": "example-org/repo-a", "path": "docs/streams/shared/README.md",
               "revision": "<full 40- or 64-hex commit id>"}],
  "observed_at": "2026-10-01T12:00:00Z",
  "reason": "",
  "diagnostics": []
}
```

| `availability` | Meaning | Content | `sources` | `reason` |
|---|---|---|---|---|
| `available` | read in full | allowed | required | optional |
| `partial` | read, but some of the section could not be produced | allowed | required | required |
| `could-not-check` | the input was missing, unreadable or invalid | **forbidden** | optional | required |
| `not-assessed` | no producer for this section in this revision | **forbidden** | optional | required |

**Missing never reads as a value.** A could-not-check or not-assessed section
that carries content is invalid — an unread decision source is not "nothing
needs you", an unread history is not "nothing changed". Every recorded
revision — a section source's, and a decision's or evidence item's pinned
`revision` when set — is a full commit id, never an abbreviation or a branch
name, so every recorded value can be re-read at exactly the revision it came
from. A source may name a repository other than the stream's (a decision
recorded in another repository, say); it is dereferenced in the repository
it names.

The sections are `mission`, `current_state`, `changes`, `needs_you`,
`evidence` and `outcomes`. `current_state` copies the stream status and every
brief's number and status **verbatim** from statusgen's parsed model (brief
id = `<slug>/<num>`), with per-status counts; it never re-derives a status.
The one normalisation is statusgen's own: its brief parser lowercases the
status cell, so "verbatim" is relative to the model, not the raw file.
`counts` is `null` when the section has no content and `{}` for a read
stream with no briefs. Frontier and holds need the eligibility evaluator; a producer that
does not run it marks the section `partial` with that reason.

## Mission metadata

A stream README may carry an optional `mission:` block in its frontmatter.
Legacy streams need **no migration**: without the block, the mission section
is the README H1 tagline (origin `legacy-prose`) — or `absent` — and
**success criteria, commitments and exclusions stay absent**. They exist only
when authored; the producer never derives them from prose.

```yaml
mission:
  version: 1
  outcome: A returning reader can tell what this stream is for and how success is shown.
  success:
    - criterion: The acceptance report records a passing run at a pinned revision.
      evidence:
        - docs/evidence/acceptance.md            # repository-relative path
        - example-org/repo-a#12                  # forge issue or pull request
    - criterion: The follow-up report is published.
      evidence:
        - {path: docs/evidence/follow-up.md, planned: true}   # not written yet
        - https://example.org/streams/shared     # external page (https only)
  commitments:
    - Keep the stream readable without the chat history.
  exclusions:
    - No overall progress percentage.
```

| Key | Required | Shape |
|---|---|---|
| `version` | yes | a plain YAML integer (`1`, not `"1"`); `1` is the only supported mission version |
| `outcome` | yes | non-empty string |
| `success` | no | list of `{criterion, evidence}`; `criterion` required |
| `commitments` | no | list of strings |
| `exclusions` | no | list of strings |

An evidence entry is a string (a path, an `owner/name#N` forge reference, or
an `https://` URL) or a `{path, planned}` mapping. A path must be
repository-relative with no empty, `.` or `..` segment and no control
character; it is qualified with the stream's owning repo in the view. A repo
(in a key, a source or a forge reference) is `owner/name` and neither segment
may be `.` or `..`. A URL must parse as `https` with a host and no user info,
and may not contain raw whitespace, control characters or the delimiters
`<` `>` `(` `)` `[` `]` `{` `}` `"` `'` `\` `|` `^` or a backtick —
percent-encode them. A bare `#N`, a
non-https scheme or an absolute path is rejected. A key repeated at any
level of the block is a defect, never last-wins.

### Diagnostics

Every defect in an authored block is collected (not just the first) and
reported as a statusgen lint **PROBLEM** of the form
`<stream>: invalid mission metadata — <diagnostic>`, for example:

- `mission: must be a mapping …`
- `mission: unknown key "sucess" …` — a misspelled key is never dropped silently
- `mission.version: is required …` / `must be the integer 1` / `unsupported mission version 2 …`
- `mission.outcome: is empty`
- `mission.success: must be a list …` / `mission.success[0].criterion: is required`
- `… evidence[0]: bare "#12" is ambiguous …` / `only https URLs …`
- `mission: duplicate key "outcome"`

In the view, an invalid block yields a mission section with availability
`could-not-check`, the diagnostics, and no content.

## Milestones (v2)

The `milestones` section projects the canonical milestone reader's and readiness
evaluator's results. It owns no state: nothing in it is authored, and a consumer
never derives one of its facts from another. Five facts stay distinct per
milestone (`ref` is the exact `<key>@<version>`):

| Field | Meaning |
|---|---|
| `scope` | the work refs the milestone promises |
| `work` | `state` known or unknown; when known, `remaining` and the `pending` refs. Unknown carries no count and a reason |
| `acceptance` | `accepted`, `outstanding`, `not-due` (work remains) or `could-not-check` (reason required) |
| `availability` | `supported`, `blocked` or `unknown` |
| `prerequisites`, `holds` | what blocks it: typed holds (`work`, `coverage`, `cycle`, `prerequisite`, `acceptance`) each with a state and reason |

**Zero work remaining is not acceptance.** A milestone with `work.remaining: 0`
and `acceptance.state: outstanding` is not supported and not done; a validated
document cannot say `supported` without `accepted` acceptance and no holds. The
production producer supplies no acceptance observation, so it projects
`could-not-check` acceptance with a reason and never infers acceptance from work.

The section's `coverage` is `known` or `unknown`; every gap behind `unknown` is
listed in `unknowns`, and a `known` section lists none. A stream that did not opt
in states `not-assessed` rather than omitting the section. `membership` is the
generated reverse index from a work item to the milestones that list it; it
names only items in the section. `aliases` records legacy spellings that denote
the same milestone: an alias never makes a second row and never carries its own
approval state (the producer emits none today, because milestone records carry no
alias spellings; the field is for tolerant ingest). `evidence` uses the same
references and dereference rules as every other section.

Consumers: `deskboard milestones` renders the section (tools/desk README); the
generated `statusgen:milestones` region of a stream README (docs/streams/README.md)
carries only the plan-time facts (scope, prerequisites, evidence, membership,
coverage), because live work, acceptance and availability change without a commit.

## Changes window

`changes.window` is always stated, whatever the section's availability, so an
unread window is never mistaken for a quiet one. v1 supports exactly one
window: kind `trailing`, label `last 24 hours`, spanning exactly 24 hours and
ending at the view's observation time (`streamview.TrailingWindow`); a
window whose end is not the view's `generated_at` is invalid. A
"since your last visit" window needs per-reader state, which v1 does not
define; any other kind, label or span is invalid.

## Evidence references and dereference

`streamview.EvidenceRef` has three kinds: `path` (repo + repository-relative
path, optionally `planned`), `forge` (repo + number) and `url` (https).

`streamview.CheckBindings(view, resolver)` dereferences every binding a view
records in the repository that binding names through a caller-supplied
`Resolver` (the package ships none, so it stays offline):

- each section source must name a resolvable repo, a revision present in it
  and a path present at that revision; it is **stale** when the path's object
  at the repository head differs from the recorded one;
- a path evidence ref resolves at the revision its record pins, else at the
  mission section's revision for that repo; an absent path is a problem;
- a `planned` path is reported as planned, and is a problem only if it already
  exists (the planned marker is then stale);
- forge and URL refs are reported as **unchecked** — residue for the caller,
  never a pass.

## Consumer

**Every text field is untrusted input.** Outcome, criteria, commitments,
exclusions, display name, brief titles, reasons, diagnostics and URLs come
from repository content. The contract's validation narrows their shape (no
control characters in paths, no delimiters in URLs) but does not make them
safe to interpolate: a renderer must escape every one for its output format
(HTML, markdown table, terminal).

```go
v, err := streamview.Decode(data)          // or Decode(data, "stream-view/v1")
var uv *streamview.UnsupportedVersionError
if errors.As(err, &uv) { /* refuse: uv.Got, uv.Supported */ }
```

`streamview.Encode` validates before marshalling, so a producer cannot emit an
invalid document; equal views encode to equal bytes.

## Acceptance

`bash tests/stream-brief/32.sh <case>` runs the offline acceptance cases
(`legacy`, `identity`, `negative`, `flow`, `dereference`, `mutation`) against
the fixtures in `statusgen/testdata/streamview`. `dereference` also checks the
source map below against the checkout; `mutation` exits 0 only after every
seeded defect is detected by its named assertion and the genuine fixtures
pass. A missing prerequisite exits 2 (could-not-check).

## Milestone report (`milestone-report/v1`)

`statusgen milestone-report --root <dir> --milestone <ref>@<version> --tz <zone> [--as-of <RFC3339>]`
writes one report about one milestone version. The type, its strict decoder and its validation live
in `statusgen/streamview`; `deskboard milestones` renders it. It is a separate document, so
`stream-view/v2` is unchanged.

| Field | Meaning |
|---|---|
| `milestone` | the same item a v2 view carries, or null when the record could not be read |
| `points` | three seven-day period ends, then seven days. `counts` is null with a reason when the reading is unknown. Counts are briefs of the expanded plan in force at that point: the milestone and every prerequisite milestone it then had, each brief once |
| `scopeChanges`, `receipts` | briefs that joined or left the expanded plan, and what each acceptance receipt covered |
| `unfinished`, `completed` | every brief of the prerequisite closure, in exactly one list. The closure stops at a satisfied prerequisite milestone: it stands for its own briefs, which are in neither list |
| `requirements`, `edges` | prerequisite milestones with their state, and edges between open nodes only |
| `criticalPath` | the heaviest unfinished chain; `provisional` with reasons when a reading is missing |
| `coverage`, `unknowns`, `provenance` | what was read and every gap |

The producer takes the graph, readiness, projection and history from their existing readers and
parses no dependency itself. `Validate` refuses a document whose parts contradict each other: stage
counts that do not add up, a prerequisite missing from the requirements, pending work missing from
the unfinished list, an unfinished contributor when none remain, a finished node in an edge, or an
unqualified path over an incomplete reading. It also refuses malformed evidence.
The verb exits 0 for any valid document, 2 for bad usage and 6 when the root could not be read.

Current limits: one root per report, so a cross-root prerequisite is `could-not-check` and the
points that needed it are unknown; and no
production host supplies acceptance or subject observations, so live acceptance is
`could-not-check`.

## Source map

Rows marked `existing` must resolve in this checkout (file present, symbol
found); rows marked `planned` must still be absent.

| File | Symbol | State |
|---|---|---|
| `statusgen/streamview/contract.go` | `const Version = "stream-view/v1"` | existing |
| `statusgen/streamview/contract.go` | `Version2 = "stream-view/v2"` | existing |
| `statusgen/streamview/milestones.go` | `type Milestones struct` | existing |
| `statusgen/streammilestones.go` | `func streamViewVersioned(` | existing |
| `tools/desk/cmd/deskboard/milestones.go` | `func cmdMilestones(` | existing |
| `statusgen/streamview/milestonereport.go` | `type MilestoneReport struct` | existing |
| `statusgen/milestonereport.go` | `func buildMilestoneReport(` | existing |
| `tools/desk/cmd/deskboard/milestonereport.go` | `func cmdMilestoneReport(` | existing |
| `statusgen/streamview/contract.go` | `func Negotiate(` | existing |
| `statusgen/streamview/contract.go` | `func Decode(` | existing |
| `statusgen/streamview/contract.go` | `func ContinuesHistory(` | existing |
| `statusgen/streamview/contract.go` | `type AccessContext struct` | existing |
| `statusgen/streamview/contract.go` | `func TrailingWindow(` | existing |
| `statusgen/streamview/bindings.go` | `func CheckBindings(` | existing |
| `statusgen/model.go` | `MissionDiagnostics []string` | existing |
| `statusgen/parse.go` | `func parseMissionBlock(` | existing |
| `statusgen/streammission.go` | `func streamIdentity(` | existing |
| `statusgen/streammission.go` | `func streamViewSeed(` | existing |
| `statusgen/streammission.go` | `func missionProblems(` | existing |
| `statusgen/roadmap_streampage.go` | `func streamOutcome(` | existing |
| `statusgen/multiroot.go` | `func rootRepo(` | existing |
| `statusgen/main.go` | `missionProblems(streams)` | existing |
| `statusgen/streamview_accept_test.go` | `func TestStreamViewLintRun(` | existing |
| `statusgen/main.go` | `"stream-view"` | planned |
| `statusgen/streamview/resolver_git.go` | — | planned |

The planned rows are the next steps: a statusgen flag that emits stream views
for every stream, and a git-backed `Resolver`. Neither is part of v1's
contract surface.
