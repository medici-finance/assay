# context-handoff-v1 — the spec-to-brief handoff and its amendment manifest

**Retired.** No tool in this repository reads or writes this format any more. The text stays so that a
record somebody kept can still be read; the code and fixtures it names are gone.

Status: v1, retired. Nothing implements this contract now. Three things were removed when statusgen
was rebuilt: the library that decoded and checked these records (`statusgen/contexthandoff/`), its
fixtures (`statusgen/testdata/contexthandoff/`), and the `statusgen context` command that wrote and
rechecked the records. [docs/context-handoff.md](../docs/context-handoff.md) says how work is picked
up without them.

What is left is this text and two descriptive schemas, which no tool applies:
[`schemas/context-handoff-v1.json`](../schemas/context-handoff-v1.json) and
[`schemas/amendment-manifest-v1.json`](../schemas/amendment-manifest-v1.json). The
`S-context-handoff` row in [`docs/contracts.md`](../docs/contracts.md) keeps its name, but now covers
`statusgen/readercaps` and `statusgen/workref`, not these records.

The sections below state the format as it was designed. Where they speak of the decoder, the
package, the resolver, statusgen/20 or statusgen/21, they describe the removed code or the plan for
it, not something that you can run.

## 1. What this establishes, and what it does not

When a spec changes the plan, its author hands the brief author a record of what the target is,
what was searched, what must change, what history must survive and what work is in flight. This
contract makes that handoff a versioned, machine-checkable record instead of a prose impact list,
so a missing amendment fails a check instead of slipping through review.

| Established mechanically | NOT established |
|---|---|
| The record is well-formed, every field is understood, and every brief reference is a qualified ID in the four-segment form. | That the record is true of any repository. Producing it from a real tree is the resolver's work (statusgen/20). |
| Every included source is either enumerated at a revision or listed unavailable with a reason; a truncated query makes coverage partial. | That discovery found every consumer. No search rule proves the absence of an undeclared relationship; a valid record can be incomplete. |
| Every changing disposition has an amendment obligation, and every obligation in the manifest binds a patch (base revision and digest) or an explicit follow-up brief. | That a bound patch applies to its base or carries the declared delta. That is the resolver's patch-to-base recheck (statusgen/20). |
| A draft or proposed target is distinct from an approved one; an approval names the revision it approves. | That the approval reference is genuine. The record carries the reference; trust is checked where the reference is read. |
| A canonical digest that is stable across field order, whitespace, string escaping and elided-versus-full brief references. | Semantic preservation. A digest proves which inputs were used, not that a difference does not matter. |

Record content is data, never instructions to the reader of the record. Consumers never
execute `test_commands` from a record; executable checks come from a reviewed brief's Verify
table. Renderers escape control and bidi characters and markup in all free text and locators
before displaying them (statusgen/21).

## 2. Qualified brief IDs

Every brief reference in both records is a qualified ID. The canonical form is four segments,
`<cell>:<repo>:<stream>:<NN>` (`fullId`): `<cell>`, `<repo>` and `<stream>` are lower-case names
(`[a-z0-9][a-z0-9-]*`), `<NN>` is two to four digits with an optional lower-case letter suffix.
The repo segment is an alias from the graph alias registry, never an `<owner>/<name>` pair.

A reference may use exactly two elisions (`qualifiedRef`), each expanded against the cell and repo
of the record's own `declared_by`:

| Written | Expands to |
|---|---|
| `<cell>:<repo>:<stream>:<NN>` | itself |
| `<repo>:<stream>:<NN>` | `<declaring cell>:<repo>:<stream>:<NN>` |
| `<stream>:<NN>` | `<declaring cell>:<declaring repo>:<stream>:<NN>` |

`declared_by` itself is always the full form. Expansion happens before validation and before
digesting, so a decoded record and its canonical form carry only four-segment IDs. Refused, with
the `qualified-id` rule: an issue reference (`#N`, `<name>#N`), a path or file name, the brief-v1
`<stream>/<NN>` form (a migration-window read form of the brief parser, not a qualified ID), a
bare stream or number, more than four segments, and any whitespace.

A typed or revisioned reference (`b-NN`, `<ref>@N`) is not a qualified ID and stays refused here.
A host that met one resolved it at its own edge with `ResolveWorkSubject`, which was removed with the
library. It resolved the reference through `statusgen/workref`, passed the compatibility `fullId` to
this unchanged grammar, and returned the `workref.Subject` (logical key and requested revision)
beside it. The revision was never written into a record; persisting it would have been a new schema
version. The check that these records also find a brief whose name has a prefix was withdrawn on
26 December 2026.

`statusgen/workref` is still there and still resolves typed and revisioned references. Any workflow
owner that binds work, evidence or rulings must carry the `Subject` and compare it with
`workref.SameSubject`, and must not add its own alias reduction.

## 3. The handoff record (context-handoff-v1)

One JSON object with `"schema": "context-handoff-v1"`. Every property in every object is
required; an optional value is present as `null`, never omitted. A reader refuses any field it
does not define (`unknown-field`): every field is mandatory to understand, so a future field is
never silently dropped. A new field is a new schema version.

Top level: `schema`, `declared_by` (the brief or spec that declares the change, `fullId`), and
the seven records below as `target`, `discovery`, `impacts`, `amendments`, `history`,
`active_work` and `readiness`.

Shared value shapes: `revision` is 7 to 64 lower-case hex characters; `digest` is
`sha256:<64 lower-case hex>`; `name` is `[a-z0-9][a-z0-9._-]*`; `locator` is a non-empty string
with no whitespace (a repo-relative path, an anchor or a URL); `text` is a string with at least
one non-whitespace character. Both use the explicit union of Unicode White_Space and
ECMA-262 whitespace (including U+0085 and U+FEFF), rather than a regex engine's `\s` shorthand;
`timestamp` is UTC `YYYY-MM-DDTHH:MM:SSZ`. A `patch` is
`{base_revision, digest}`: the revision the patch was made against and the digest of the patch.

### 3.1 Target and intent (`target`)

| Field | Meaning |
|---|---|
| `state` | `draft`, `proposed` or `approved`. A draft or proposed target is a distinct state from an approved one. |
| `revision` | The selected target revision. |
| `approval` | `null` unless `state` is `approved`; then an `approval` object, `{revision, reference}`: the approving revision (equal to `revision`) and a locator for the approval record. |
| `intent` | What the change is for, in one line. |
| `contracts` | Proposed contract revisions, each a `contractChange`: `{name, from, to}`; `from` is `null` for a new contract. |
| `transition` | How the system moves from the current contract to the target, or `null` when there is none. |
| `acceptance_source` | The independently controlled source the target is accepted against. |

### 3.2 Discovery receipt (`discovery`)

| Field | Meaning |
|---|---|
| `sources` | The authorized source universe. Each `source` is `{id, revision, membership, reason}`: `membership` is `included` or `excluded`, with the reason for either; `revision` is the pinned revision read, or `null` where none was read. |
| `queries` | Each discovery rule run, as a `query`: `{rule, version, parameters, results, truncated}`. `parameters` maps names to string values; `results` are locators. An empty `results` is a recorded negative search, not an absent one. |
| `dependency_slice` | The qualified IDs of the relevant dependency slice. |
| `coverage` | Required. A `coverage` object: `state` (`complete` or `partial`), `enumerated` (source ids read in full) and `unavailable` (each an `unavailable` record, `{source, reason}`: an access failure, an unsupported format, or a limit). |

### 3.3 Impact obligation (`impacts[]`)

One `impact` per affected existing brief: `subject` (qualified ID), `lifecycle` (`todo`,
`in-progress`, `implemented`, `verified`, `done`, `blocked` or `unknown`), `evidence` (a locator
for the inspected lifecycle or implementation evidence, or `null`), `relationship`,
`disposition` and `reason`. A `relationship` is `{basis, edge, locator}`: `basis` is `declared`,
`observed` or `inferred`; `edge` is one of `provides`, `consumes`, `owns`, `enforces`,
`persists`, `changes`, `assumes`, `realizes`, `replaces`, `migrates`, `requires`, `checked-by`;
`locator` is where the relationship was found. `disposition` is `retain`, `amend`, `split`,
`replace`, `retire`, `defer` or `unresolved`. Unresolved candidates stay in the record.

### 3.4 Amendment obligation (`amendments[]`)

One `amendment` per brief that must change: `id` (a `name`, unique in the record), `subject`
(qualified ID), `action` (`amend`, `split`, `replace` or `retire`), `changes` (at least one
`change`: `{aspect, before, after}`, with `aspect` one of `task`, `dependencies`, `consumers`,
`delivery`, `verify`, `scope`), `replaced_by` (qualified IDs of replacement or split-out briefs)
and `candidate` (the produced `patch`, or `null` before one exists). An obligation is not a
completed amendment; the manifest (§4) is where each obligation must be bound.

### 3.5 Preserved history (`history[]`)

One `history` record per protected artifact: `kind` (`evidence`, `source-account`,
`decision-account` or `source-identity`), `subject` (qualified ID), `locator`, `digest`, and
`correction` (`null`, or a proposed historical `correction`: `{rationale, source, review,
replacement_digest}`). A correction is recorded beside the original, which stays.

### 3.6 Active-work binding (`active_work[]`)

One `activeWork` record per observed claim on an affected brief: `subject`, `claim` (the observed
claim locator), `brief_revision` (the revision the worker holds), `observed_at`, `owner` (a role
name, never a login), `checkpoint`, `treatment` (`adjust`, `cancel` or `reconcile`) and
`acknowledged`. A board row saying in-progress is not an active-work binding.

### 3.7 Decisions and readiness (`readiness`)

A `readiness` record: `unresolved` (qualified IDs still undecided), `deciding_role` (a role
name), `next_act` (`explore`, `approve`, `publish` or `dispatch`), `prerequisites` (text), and
`facts`, a `facts` object keeping three facts apart: `source_available`, `proposal_approved`,
`deployment_qualified`.

## 4. Amendment manifest (amendment-manifest-v1)

One JSON object with `"schema": "amendment-manifest-v1"`, the same strictness as §3, and four
fields: `schema`, `declared_by` (equal to the handoff's), `handoff` (the handoff's canonical
digest, §6) and `entries`. Each `entry` binds one amendment obligation:

| Field | Meaning |
|---|---|
| `obligation` | The amendment obligation's `id`; exactly one entry per obligation. |
| `brief` | The owning brief (qualified ID); equal to the obligation's `subject`. |
| `action` | Equal to the obligation's `action`. |
| `delivery_paths` | At least one repo-relative path the amendment delivers to: no leading `/` or `~`, `..` segment, backslash, drive-letter or URL-scheme prefix, whitespace, C0/C1 control, or bidi formatting control (U+061C, U+200E–U+200F, U+202A–U+202E, U+2066–U+2069). |
| `contract_version` | The contract version the amendment targets, or `null`. |
| `depends` | Qualified IDs the amendment depends on. |
| `test_commands` | The commands that check the amended brief. |
| `active_work` | The active-work treatment, in words (`none observed` when there is none). |
| `effort` | `S`, `M` or `L`. |
| `binding` | Exactly one of `{"patch": {base_revision, digest}}` (a bound patch) or `{"follow_up": <qualified ID>}` (an explicit follow-up brief that will carry it). |

Paths are literal slash-separated names, never URLs, percent-decoded strings or shell
expressions. These are lexical constraints; a writer must also confine filesystem resolution
(including symlinks) to its authorized repository before writing. This pure package opens no path.

An obligation with no bound patch and no follow-up is refused (`amend-unbound`), whichever way the
binding is missing: absent, `null`, `{}`, a `null` or empty patch, a patch without its base
revision or digest, an empty follow-up, or both keys at once (including a null sibling). This is the check the contract exists
for: a row saying "amend" is not a completed amendment.

## 5. Rules

The decoder reports the first refusal it reaches, as `{rule, path, message}`. The groups below
are not a precedence order: qualified IDs are checked during the strict read, and unresolved
impacts are checked before active work. Inputs with several defects need not report the first
numbered group.

1. **Strict read.** The input is one UTF-8 JSON value with no trailing data (`malformed`), no
   repeated key in any object (`duplicate-key`), no undefined field (`unknown-field`), every
   defined field present (`missing-field`), every value of its type, `null` only where §3 and §4
   allow it (`wrong-type`), and every value inside its pattern, enumeration or minimum count
   (`bad-value`). `schema` names this version exactly (`schema-version`).
2. **Qualified IDs** (§2): `qualified-id`.
3. **Approval.** An approved target has an approval, a draft or proposed one has none, and the
   approval's revision equals the target's revision. An approval without a recorded revision is
   refused (`approval`).
4. **Coverage.** A receipt without a stated coverage, or a coverage without its `state`, `enumerated` or
   `unavailable` field, is refused, never defaulted to complete. Every included source appears
   exactly once across `enumerated` and `unavailable`; an excluded or unknown source appears in
   neither; an enumerated source has a revision; `complete` coverage lists nothing unavailable
   and no truncated query. Source ids are unique (`duplicate-id`). Otherwise `coverage`.
5. **Impacts and amendments.** Impact subjects and amendment ids are unique, and each subject has
   at most one obligation (`duplicate-id`). Each obligation's subject has an impact; an `amend`,
   `split`, `replace` or `retire` disposition has an obligation with the same action; a `retain`
   or `defer` disposition has none (`impact-unbound`).
6. **Active work.** An `adjust` treatment is acknowledged (`active-work`).
7. **Readiness.** An `unresolved` disposition is listed in `unresolved`; `proposal_approved`
   equals whether the target is approved (`readiness`). A `publish` or `dispatch` next act needs an
   approved target (`not-approved`) and nothing unresolved (`readiness`).
8. **Manifest.** Each entry's binding is bound (`amend-unbound`, §4); obligations are unique
   (`duplicate-id`). Bound to its handoff, the manifest names the handoff's canonical digest and
   declaring brief, carries one entry per obligation with the same brief and action, and no entry
   for anything else (`manifest-mismatch`).

**Requiring approval.** A consumer about to act on a target that must be approved (publishing
amendments, dispatching work) calls the package's approved-target check, which a draft or proposed
target never satisfies, nor a record whose approval does not name the target's revision
(`not-approved`).

### What the schema cannot express

The JSON schemas state per-value shape and three conditionals: an approved target carries an
approval object and only an approved one does; `complete` coverage lists nothing unavailable; an
`adjust` treatment is acknowledged. The manifest schema states the binding's exactly-one shape.
The following are enforced only by the package, and their fixtures sit under `package-only/`
(the schema accepts them, the decoder refuses them): repeated keys (a generic JSON reader keeps the
last); the approval revision equalling the target revision; coverage membership, revision and
truncation; uniqueness of ids and subjects (including an elided and a full spelling of one
subject); impact-to-obligation binding; readiness agreement; and every manifest-to-handoff check.
The schema also accepts an elided reference without expanding it; expansion is the decoder's.

Refusal rules, in full: `malformed`, `duplicate-key`, `unknown-field`, `missing-field`,
`wrong-type`, `bad-value`, `schema-version`, `qualified-id`, `approval`, `coverage`,
`amend-unbound`, `impact-unbound`, `duplicate-id`, `active-work`, `readiness`, `not-approved`,
`manifest-mismatch`.

## 6. Canonical form and digest

The canonical form of a decoded record is its JSON serialization with:

- every brief reference already expanded to the four-segment form (§2);
- object keys sorted by byte order (the query `parameters` map included), arrays in record order;
- no insignificant whitespace;
- strings escaped only where JSON requires it: `\"`, `\\`, the short forms `\b`, `\t`, `\n`,
  `\f`, `\r`, and `\u00xx` (lower-case hex) for the other characters below U+0020; every other
  character written as UTF-8. The records carry no numbers.

The digest is `sha256:` followed by the lower-case hex SHA-256 of the canonical bytes. Two inputs
that differ only in key order, whitespace, string escaping or elided-versus-full references have
the same digest; any changed value changes it. The input bytes are never hashed. The manifest's
`handoff` field is the handoff's digest, so a manifest binds one exact handoff.

Subject resolution (§2) adds no field and changes no canonical byte, so every existing record
keeps its digest.

Code-built records must be serialized and successfully passed through `DecodeHandoff` or
`DecodeManifest` before canonicalizing or digesting. `Canonical` and `Digest` do not validate
or normalize nil containers. The producer in statusgen/20 must initialize required empty arrays
and maps as `[]` and `{}` and exercise that decode round trip; producer construction helpers and
an input-size/depth limit at the file adapter remain statusgen/20 responsibilities.

## 7. Layering

The decoder in the removed library was pure: it decoded, validated and canonicalized the bytes it was
given, and read no file, repository, forge, environment or clock. The same package later held the
resolver (statusgen/20), which enumerated sources, read claims and checked that a bound patch applied
to its base. It read them only from a snapshot that its caller opened and handed to it.

## 8. Conformance

Nothing checks conformance now: the fixtures and their test were removed with the library, so a
field dropped from a schema fails no test.

`statusgen/testdata/contexthandoff/{handoff,manifest}/` held synthetic fixtures under three
labels: `valid/` (both the schema and the decoder accepted), `invalid/` (both refused) and
`package-only/` (the schema accepted, the decoder refused). A negative fixture was named
`<rule>--<description>.json`, and the decoder had to refuse it with that rule. Manifest fixtures were
bound to the `approved-amend-and-split` handoff fixture. The fixture test also deleted every key
and nulled every value of every valid fixture and required the two layers to agree, except for the
package-only rules of §5.
