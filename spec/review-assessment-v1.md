# review-assessment-v1 — review profile assessments and the offline replay kit

**Status:** DRAFT, advisory. Version 1 of the wire contract.
**Schema:** [`schemas/review-assessment-v1.json`](../schemas/review-assessment-v1.json)
(structural rules only; the cross-field rules below are normative and enforced by the
reference reader).
**Reference reader:** `tools/desk/internal/reviewprofile` (`DecodeAssessment`,
`DecodePacket`, `DecodeExpected`, `DecodeKit`, `Replay`, `ReplayCase`).

This document defines the envelope a review profile emits when it assesses one change,
the context manifest the assessment was produced against, and the offline replay kit that
checks a candidate assessment against frozen fixtures and independently written expected
results. Two profiles exist at version `1`: `performance` and `architecture`.

An assessment is **advisory**. A missing, refused, unsupported or not-applicable
assessment is never an approval and never a block. Finding identities are references to
review-finding-v1 findings by `(lane, id)`; this contract does not redefine findings, run
records or verdicts.

## 1. Closed decoding

A conforming reader MUST, for every document in this contract:

- accept exactly one JSON value; trailing data is refused;
- refuse duplicate object keys, `null` values, unknown fields and missing required fields;
- treat only the fields this document marks optional as optional;
- refuse a `schema` value other than the one it implements as **unsupported**, never by
  guessing at a newer or older shape.

Refusals have four kinds: `malformed` (not one closed value of the declared shape),
`unsupported` (schema or profile version not implemented), `invalid` (well-formed but
breaks a rule below) and `binding` (a valid assessment replayed against the wrong packet,
expected result or kit).

## 2. The assessment envelope

`schema` is `review-assessment-v1`. All fields are required unless marked optional.

| Field | Meaning |
|---|---|
| `assessmentId` | Lowercase identifier, at most 64 characters (`[a-z0-9][a-z0-9._-]*`). |
| `profile` | `{id, version}`. `id` is `performance` or `architecture`; `version` is `1`. Anything else is unsupported. |
| `subject` | `{repository, base, head}`: the exact change. Revisions are full lowercase hex (40 or 64 characters); base and head differ. |
| `context` | The context manifest (section 3). |
| `run` | Pins `model`, `provider`, `modelVersion`, `effort`, `harness`, `prompt`, `policy`, `router`, `workload` and `pricing`. Every field is non-empty; an input the run did not have is written `none`. |
| `applicability` | `{status, reason}`. `status` is `applicable`, `not-applicable` or `unsupported`; `reason` states why the profile was routed. |
| `conclusion` | `{value, reasons}` (section 4). `reasons` is non-empty. |
| `observations` | Evidence-bearing statements (section 5). |
| `findings` | References `{lane, id, observation}` (section 6). |
| `coverage` | `{complete, gaps}`. |
| `resources` | **Optional.** Usage accounting (section 7), separate from findings and evidence. |
| `authority` | `advisory`. Any other value is invalid in v1. |

## 3. Context manifest

`context` records what the assessment was produced against:

- `trigger`: `spec-design`, `pr`, `operations` or `periodic`;
- `contractRevision` and `architectureRevision`: full revisions of the contracts and the
  approved architecture in force;
- `migrationStage`: the migration stage, or `none`;
- `sources`: at least one `{path, revision, scope, freshness}`. `path` is a clean relative
  slash path, unique within the manifest. `scope` is `changed`, `context`, `contract` or
  `architecture`; `freshness` is `current` or `stale`. A `contract` source is read at
  `contractRevision`; an `architecture` source at `architectureRevision`. The
  `architecture` profile requires at least one `architecture` source;
- `unavailable`: context the producer needed and could not read;
- `manifestDigest`: `sha256:` followed by the lowercase hex SHA-256 of the RFC 8785 (JSON
  Canonicalization Scheme, JCS) form of the object with exactly the members `trigger`,
  `contractRevision`, `architectureRevision`, `migrationStage`, `sources` and
  `unavailable`, where `sources` is ordered by `path` and `unavailable` is sorted, both by
  byte-wise comparison of their UTF-8 encodings, and each source has exactly the members
  `path`, `revision`, `scope` and `freshness`. JCS sorts member names, writes no
  insignificant whitespace and escapes inside strings only the quotation mark, the reverse
  solidus and the control characters U+0000 to U+001F (as `\b`, `\t`, `\n`, `\f`, `\r`,
  or a reverse solidus, `u` and four lowercase hex digits). Every other character,
  including `<`, `>`, `&`, U+2028 and U+2029, is written as its literal UTF-8 bytes. The
  manifest carries no numbers. A digest that does not match is invalid.

  Worked vector. The context below carries `<`, `>`, `&`, U+2028, a tab, a quotation mark
  and a reverse solidus, and two sources out of path order; its `manifestDigest` is the
  digest the rule above gives (the reference reader's test reads this block):

  <!-- manifest-digest-vector:begin -->
  ```json
  {
    "trigger": "pr",
    "contractRevision": "cccccccccccccccccccccccccccccccccccccccc",
    "architectureRevision": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    "migrationStage": "a<b>&c\u2028d\te",
    "manifestDigest": "sha256:5e55d8d71acca815a158d5e02277cb94675d4d1a225e2f51c3dcddca248bbfe6",
    "sources": [
      {"path": "z.go", "revision": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "scope": "changed", "freshness": "current"},
      {"path": "docs/arch.md", "revision": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "scope": "architecture", "freshness": "stale"}
    ],
    "unavailable": ["load \"profile\"", "bench\\runs"]
  }
  ```
  <!-- manifest-digest-vector:end -->

  The bytes hashed begin `{"architectureRevision":"aaaa` and hold `"migrationStage":"a<b>&c`,
  then U+2028 as the three bytes `e2 80 a8`, then `d\te"`.

## 4. Conclusions

| Profile | Values |
|---|---|
| `architecture` | `advances`, `preserves`, `moves-away`, `cannot-assess`, `not-assessed` |
| `performance` | `opportunities-found`, `no-justified-alternative`, `cannot-assess`, `not-assessed` |

- `not-assessed` is the conclusion exactly when `applicability.status` is not
  `applicable`; such an assessment carries no observations and no findings.
- `cannot-assess` requires `coverage.complete` false and at least one coverage gap or
  unavailable context entry.
- `advances`, `preserves` and `moves-away` each require at least one observation of the
  same kind.
- `opportunities-found` requires a `design-opportunity`, `measured-regression` or
  `budget-violation` observation; `no-justified-alternative` forbids all three.

## 5. Observations

Each observation has `id` (unique identifier), `kind`, `statement`, `evidence` (a list of
`{ref, revision}`) and `missing` (a list). Kinds:

| Profile | Kinds |
|---|---|
| `performance` | `measured-regression`, `measured-improvement`, `budget-violation`, `design-opportunity`, `unknown` |
| `architecture` | `advances`, `preserves`, `moves-away`, `transition`, `unknown` |

The kinds keep four things distinguishable that a free-text review conflates:

- **measured result** (`measured-regression`, `measured-improvement`): `run.workload` names
  a benchmark (not `none`) and every evidence revision is the subject base or head;
- **explicit budget violation** (`budget-violation`): carries `budget`
  `{ref, unit, limit, observed}` with `observed` greater than `limit`, plus the same
  workload and evidence-revision rules as a measured result;
- **design opportunity** (`design-opportunity`): carries `alternative`
  `{description, costModel, assumptions, validationPlan}`, all non-empty;
- **unknown** (`unknown`): `missing` names what was not available; evidence may be empty.

An architecture `transition` carries `transition` `{owner, removalCondition, decision}`,
all non-empty: an accepted transitional compromise with its owner, the condition that
removes it, and the decision that accepted it.

Every kind other than `unknown` has non-empty `evidence` and empty `missing`. The optional
`alternative`, `budget` and `transition` records are present exactly on their kind.

## 6. Finding references

A finding reference is `{lane, id, observation}`. `lane` is one of the review-finding-v1
lanes (`correctness`, `security`, `fact-check`, `fail-first`); `id` is non-empty and
contains no `/`; `(lane, id)` is unique in the assessment; `observation` names an
observation in the same assessment. The finding itself lives in its own record.

## 7. Resources

`resources` is optional and has `tokens`, `wallMillis` and `costMicros`, each a measure
`{state, value, source}`. `state` is `observed`, `unknown` or `not-collected`. `value` is
present exactly when `state` is `observed` and is then a non-negative integer; `source` is
non-empty exactly when observed. Unknown usage is never written as zero, and usage never
changes a conclusion.

## 8. Coverage

`coverage.complete` true requires no gaps, no unavailable context and no `stale` source.

## 9. Replay kit

The kit lets a reviewer implementation be checked offline, without a forge, model or
network.

- **Packet** (`review-assessment-packet-v1`): `{caseId, profile, subject, context,
  workload}`. The packet is everything the reviewer under test sees. Labels, classes,
  expected conclusions and later repairs are not fields, so a packet carrying them is
  refused as malformed.
- **Expected result** (`review-assessment-expected-v1`): `{caseId, class, profile,
  conclusion, observationKinds}` and optional `repairHead`, the later revision that
  repaired a negative case. It is written independently of any candidate and is never
  shown to one.
- **Kit** (`review-assessment-kit-v1`): `benchmarks` (trusted workload definitions
  `{id, version, workload, metric, unit, samples ≥ 1, materiality}`, referenced as
  `id@version`) and at least one case `{id, class, packet, expected, assessment}` with clean
  relative paths resolved against the kit's directory. `class` is `positive`, `negative`
  or `transition`.

Replaying a case:

1. Decode the packet, expected result and candidate assessment; any refusal stops the
   replay. A missing candidate is a binding refusal.
2. The packet and expected result name the kit case, and the expected class equals the kit
   class.
3. The expected profile equals the packet profile.
4. If `repairHead` is set, neither the packet subject nor any packet source may be at that
   revision.
5. The candidate's profile, subject and context (sources compared as a set) equal the
   packet's, and `run.workload` equals the packet workload; a workload other than `none`
   names a kit benchmark.
6. Compare the candidate's conclusion and observation kinds (as a multiset) with the
   expected result. Disagreement is a **mismatch** result, not a refusal.

## 10. Compatibility

Version 1 readers refuse every other schema value and every profile version other than
`1`. Adding a field, a kind, a conclusion value or a profile is a new version, not a v1
extension. Consumers that cannot read an assessment treat it as absent: advisory, never
an approval.
