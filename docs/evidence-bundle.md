# Evidence Bundle -- export format + SOC2 change-management mapping

The `statusgen --export-evidence <from> <to>` subcommand produces a deterministic
gzip-compressed tarball of the methodology artifacts whose authored/dated timestamps
fall within the given date range. It collects the briefs, stream READMEs, register
entries, and Evidence blocks that a human reviewer (or an external auditor) would ask
for from an agent-heavy delivery process, with a machine-verifiable manifest.

The honest framing: the bundle evidences the **recorded** process, derived from
authored artifacts. It is an **input to** a compliance review, not a compliance
artifact in itself. It is **not an audit opinion** and does not attest ground truth.
Several of the controls it maps to are **advisory** rather than machine-enforced --
the [SOC2 mapping](#soc2-change-management-mapping) marks which is which, and that
column is the first thing to read.
An auditor can verify that a brief states it was verified by a non-implementer, but
the bundle does not independently prove the verification was actually performed by a
separate identity -- that corroboration is the reviewer-App / commit-author check
that happens in CI, which is a separate concern.

For the handover summary, see [what Assay is and is not](what-assay-is-and-is-not.md).

## Bundle format

A single `.tgz` (gzip-compressed tar) file containing:

- **Brief files** (`docs/streams/<stream>/brief-<NN>[-slug].md`) -- every brief whose
  `authored:` frontmatter date falls within the range. The file is included as-is, so
  its `## Evidence`, `## Verify`, and `## Task` sections are preserved.
- **Register entries** -- intake entries (`docs/streams/intake/*.md`) and findings
  entries (`docs/streams/findings/*.md`) whose `date:` frontmatter falls within the
  range. Included as-is. A repo with no such directory produces an `omitted` entry, not
  a silently empty section.
- **Stream READMEs** (`docs/streams/<stream>/README.md`) -- the README of every stream
  that contributed at least one in-range brief. This is where the lifecycle `Status`
  column and the `Verified` / `Reviewed` cells live; without it the bundle could not
  evidence who verified what or what state a brief reached.

  **Included whole, not date-filtered.** The table covers every brief in the stream,
  including briefs outside the requested range. The rows carry no per-row date to
  filter on, so a consumer reading a README row must check the brief's own `authored:`
  date before treating that row as in-range evidence.
- **`manifest.json`** -- a generated index with:
  - `generated` -- ISO 8601 timestamp of generation
  - `version` -- the statusgen release tag (`dev` for an unstamped build)
  - `files` -- per-file entry with `path` (repo-relative) and `sha256` (hex-encoded
    SHA-256 of the file content as stored in the bundle)
  - `omitted` -- **every artifact the exporter expected but could not bundle**, each
    with a `path` and a `reason` (a register directory that does not exist in this
    repo, an entry whose frontmatter or `date:` will not parse, a stream README that is
    missing). Read this first: it is the bundle's own statement of what it is missing.

### Determinism and exit codes

Every tar header carries a fixed zero modtime and files are stored in alphabetical path
order, so **the same statusgen binary, run against the same repo at the same commit with
the same date range and the same `-generated` value, produces a byte-identical bundle**:

```bash
statusgen --root .. --export-evidence 2026-07-01 2026-07-31 -o a.tgz -generated 2026-08-03T00:00:00Z
statusgen --root .. --export-evidence 2026-07-01 2026-07-31 -o b.tgz -generated 2026-08-03T00:00:00Z
cmp a.tgz b.tgz   # identical
```

Without `-generated` the timestamp comes from the clock, and two runs differ **only** in
the manifest's `generated` field -- the file set and every content hash still match
byte-for-byte. Reproducing a bundle for comparison therefore requires passing the
`generated` value from the manifest of the bundle you are checking against.

Exit codes: `0` complete · `1` error · **`3` exported but INCOMPLETE** -- something the
bundle was expected to contain could not be collected, and `manifest.json`'s `omitted`
array says what. A non-zero exit here is deliberate: a silently incomplete compliance
bundle is a worse outcome than a failed export.

### Runtime receipts as an evidence kind

A **runtime receipt** is the evidence kind for an effect on a runtime resource, such as a
database branch, a snapshot, an eval corpus, an object-storage prefix, or a disposable
app backend ([`runtime-adapters.md`](runtime-adapters.md)). It is the adapter's typed
statement of what it observed: the resource's own reference, when the adapter looked, and
whether the resource was `present` or `absent`. The record's effect id ties it to one
effect, and the owning run ties that effect to one run. A runtime receipt sits beside the
other evidence kinds a reviewer reads (a command run, a review, an execution witness) and
answers a question none of them can: did the state this change was tested against
actually exist, under whose authority, and was it cleaned up.

Two rules carry over from the contract into how a reviewer reads one:

- An acknowledged effect without a runtime receipt is not evidence.
- An effect whose acknowledgment was lost counts only once a later reconcile receipt
  resolves it. Success is never inferred from absence.

`assay-workflow runtime-resource --lint` checks a set of resource records against these rules
offline. The `--export-evidence` exporter does **not** collect runtime-resource records
today. An adopter who keeps them includes them in a review alongside the bundle, and the
bundle's manifest says nothing about them either way.

## SOC2 change-management mapping

SOC2's Change Management common criterion (**CC8.1** in the 2017 trust services
criteria) asks whether the organization **authorizes, designs, tests, approves, and
implements changes** to infrastructure, software, and procedures in a controlled manner.
The artifact set this bundle exports speaks to each of those concerns.

> **Confirm the criterion identifiers before using this page with an auditor.** The
> mapping below is written against CC8.1 as stated above. We do not hold a licensed copy
> of the AICPA trust services criteria, so the criterion numbering here has not been
> checked against the authoritative text, and no claim is made about how the 2022
> revision numbers it. Treat the *left-hand column as our reading of the concern*, not as
> a verified citation.

### How to read the Enforcement column

This is the load-bearing column, and it exists because the rest of this repo was
corrected for exactly the failure it prevents -- describing a convention in language that
implies a platform control (the enforced-vs-advisory distinction the rest of this doc draws).

These enforcement statements are, for now, **hand-maintained**, and that is itself a known
gap: the standing rule (B9, `docs/mistake-proofing.md`) is that any statement about what is
and is not enforced should be *generated from the enforcement source* rather than written
by hand, so it cannot drift from the code. That derivation is not implemented; this column,
and the rows it describes, are a manual reading of the source kept honest by review, not a
machine-checked one.

- **Enforced** -- a CI check fails and the artifact cannot pass lint. Machine-checked.
- **Advisory** -- a convention the adopting team honours and which the bundle *records*, but
  which nothing prevents a participant from bypassing. An advisory row is evidence that
  something was **claimed**, not that it was **done**.

| SOC2 concern | Bundle evidence | Enforcement | Where it lives |
|---|---|---|---|
| **Authorization** | Every brief carries a required `gate:` field (`model` or `human`), and a brief with any `risk:` answer `yes` must be `gate: human`. Both are lint-enforced (`brieffile.go` `requiredBriefKeys`; the `anyYes && gate != human` check). A `gate-why:` rationale is required **only** for risk-gated briefs (`gate: human` or any `risk: yes`) -- an unremarkable `gate: model` brief carries none, and that is compliant. | **Enforced** (presence + risk/gate consistency) | Brief frontmatter |
| **Design & specification** | The brief's `## Task` / `## Context` sections capture what was designed and why, with `sources:` frontmatter linking to the design input. Lint requires the keys to be present; it cannot assess whether the content is adequate. | **Enforced** (presence only) | Brief body |
| **Testing** | The `## Verify` section is a table of command + expected output. `statusgen verifyrun` runs each row in a fresh subshell at the repo root and writes an **execution witness** back to the brief's Evidence: the command, the exit code, a **sha256** of the combined output, the date, the runner identity, and the tree SHA. Runner identity is **derived** from the executing process (`GITHUB_ACTOR`, else the repo's git identity) and can never be supplied — there is no `--runner` flag and passing one is a usage error. | **Enforced (contradiction) · advisory (absence).** `witnessgate`, a `--lint` check, refuses to let a brief read `verified`/`done` when its own Evidence carries a witness that recorded a *failure* — the cell is derived from the witness, not asserted over it. Witness *absence* is **merge-base scoped**: a closure already on `main` at the merge-base is grandfathered to a NOTICE (the entire pre-witness corpus lacks witnesses by construction), but a NEW `verified`/`done` closure made after statusgen v1.0.13 with no witness behind a Verify row is a hard PROBLEM, not merely a NOTICE. Two limits stand in the same breath: the witness is evidence for a reviewer reading a diff, **not an unforgeable attestation** — whoever controls the process controls the derived identity; and because `verifyrun` executes author-written markdown as shell, it is a deliberate sub-command and is **never invoked from `--lint`**. | Brief body + stream README row |
| **Segregation of duties** | `verified` requires an independent (non-implementer) Evidence row and a Verified runner that does not look like self-verification -- both are real lint checks (`attribution.go`). | **Machine-disprovable for a human stamp; self-written for a model.** `--lint` alone compares *authored names* in self-written text. But a `human:<name>` stamp is separately **cross-checkable against the pull request's actual reviews and comments** with `statusgen --corroborate --pr`, which resolves the name to a GitHub login and exits 1 when that human's own account shows no APPROVED review or approval comment (`corroborate.go`) — so a false human stamp is disproved against the forge, not merely string-matched. A **model** runner token has no such anchor: it remains self-written text, and a single participant can still author both cells for a model-gated brief. | Stream README table + brief Evidence section |
| **Monitoring** | Register entries (findings and intake) are an append-only log of knowledge-invalidations and inbound requests. `statusgen --lint` enforces **duplicate-id detection** and a **tombstone check** -- a register entry that has ever existed on main but is absent from the working tree is a lint failure, so entries cannot be quietly deleted (`registers.go`, `registerIntegrityProblems`). | **Enforced** (duplicate-id + deletion/tombstone) | Register directories in the bundle |
| **Approval & implementation** | The lifecycle column tracks each brief through `todo` -> `in-progress` -> `implemented` -> `verified` -> `done`; the Evidence section records what shipped. | **Advisory.** The Status cell is hand-maintained prose in a table. Lint constrains its *vocabulary* (a bare lifecycle token), not its *truthfulness* -- nothing ties `verified` to a merged PR or a passing check. | Stream README table |

There is one further limit that sits underneath every row and is not visible in the
table: **the merge gate itself is advisory.** Where branch protection and rulesets are not
available or not configured on your repos, the review criteria the tooling honours -- an
approving review at the current head, green checks, findings addressed -- are not
preconditions GitHub enforces. The bundle can show that a review
happened; it cannot show that merging was impossible without one.

**What the bundle does not claim:**

- It does not itself execute anything -- it bundles what was written. Where a Verify
  row carries an execution witness (`statusgen verifyrun`), that witness records a run
  that happened -- command, exit code, output hash, date, runner, tree SHA -- but it is
  evidence for a reviewer, not an unforgeable attestation; and a row may carry no
  witness at all, in which case its Evidence is a self-reported claim. Witness
  absence is **merge-base scoped**: a closure already on `main` at the merge-base is
  grandfathered (a NOTICE, not a block, since the inherited corpus lacks witnesses by
  construction), but a NEW `verified`/`done` closure made after statusgen v1.0.13 with
  no witness behind one or more Verify rows is a hard `--lint` PROBLEM (see
  `spec/lifecycle-v1.md` §2.4).
- It does not itself corroborate the runner identity. A `human:<name>` stamp is
  cross-checkable against the pull request's actual reviews with
  `statusgen --corroborate --pr`, which exits 1 on disproof; a model runner token stays
  self-written text with nothing to check it against. Running that corroboration is a
  separate step the bundle does not perform.
- It does not assess whether the test coverage was adequate, or whether the evidence
  claims match reality -- it only bundles what was written.
- It does not claim to be complete on its own say-so. Check `manifest.json`'s `omitted`
  array and the exporter's exit code (`3` = incomplete) before treating a bundle as a
  full picture of the range.
- It does not evidence that the process was **enforced**. Rows marked Advisory above
  record a claim the adopting team made, not a control that would have stopped a participant who
  declined to honour it.

These limitations are inherent to any system where the evidence is co-located with the
work product. The value is that the bundle makes the **recorded** process
machine-visible and exportable, so an auditor can inspect it without needing access to
the repo or knowledge of the methodology's file conventions. A v-next direction is
cryptographic signing of the manifest (noting commit SHA and a detached signature) but
that is out of scope for this iteration.

## Usage

```bash
# Export all artifacts between 2026-07-01 and 2026-07-17
cd statusgen && go run . --root .. --export-evidence 2026-07-01 2026-07-17 -o /tmp/bundle.tgz

# Same, but byte-reproducible: supply the generation timestamp
cd statusgen && go run . --root .. --export-evidence 2026-07-01 2026-07-17 \
  -o /tmp/bundle.tgz -generated 2026-08-03T00:00:00Z

# READ THIS FIRST: what the bundle knows it is missing
tar -xzf /tmp/bundle.tgz -O manifest.json | jq '.omitted'

# Verify the bundle contains a manifest
tar -tzf /tmp/bundle.tgz | grep manifest.json

# Inspect the manifest
tar -xzf /tmp/bundle.tgz -O manifest.json | head -30
```

The `--export-evidence` mode is a self-contained subcommand like `--dora` or
`--trend`: it does not read or write `STATUS.md`, and it accepts exactly one
`--root`.

## Release-keyed audit pack (sdlc/08)

`--export-evidence` is keyed on a DATE range. A buyer or an auditor does not ask for a date
range — they ask **"show me everything behind release Y"**, which is a different graph:
release -> the briefs in it -> the requirements those briefs satisfy -> the Evidence and
review verdicts behind each one. `statusgen --export-audit-pack --release <tag>` walks that
graph and reuses the existing bundler rather than forking it.

The same honest framing applies without qualification: this pack, too, is an **input to** a
compliance review, not a compliance artifact in itself. It is **not an audit opinion** and
does not attest ground truth — everything [above](#bundle-format) about what the bundle does
and does not claim holds for the release-keyed pack as well. This section states only what is
DIFFERENT about it.

**How the release resolves.** A tag is scoped by
`docs/release-notes/<tag>.md` -- the existing release-notes convention, not a second
register. That file already carries a release's story; this brief adds one OPTIONAL
machine-readable frontmatter block naming its scope:

```yaml
---
release: v1.2.3
briefs: ["<stream>/<NN>", ...]
requirements: ["REQ-<slug>", ...]
---
```

Three states:

- **no `docs/release-notes/<tag>.md` at all** -- the release is **not found**. A hard
  refusal (`exit 1`, the message names the tag), never an empty-but-well-formed pack.
- **the file exists with no frontmatter** (every release note written before this brief) --
  a legitimate **release found, empty declared scope** state. The note IS the release; it
  simply predates machine-readable scoping.
- **the file exists WITH frontmatter that fails to parse** -- a real error
  (could-not-check), never silently rounded to an empty scope.

**What the pack carries, per requirement in scope.** One entry per `requirements:` id, each
with its acceptance criteria, every backing brief's status and Evidence, that brief's PR
number and review verdict (identity + date) -- read straight off the SAME Reviewed-cell
convention every stream README already writes (`YYYY-MM-DD <runner> (approved PR #<N> @
<sha>)`), never re-derived from a second source -- and a three-state verdict: `satisfied`,
`partial`, or `could-not-check`. A requirement whose chain cannot be resolved is
`could-not-check` **with the reason**; it is never omitted silently and never counted as
satisfied. This detail is bundled as `audit-pack-report.json`, one more entry in
`manifest.json`'s existing `files` array -- **the manifest is not forked.**

**The single point of failure, named, and its second layer.** The `omitted` array is the one
thing standing between an incomplete pack and an auditor who believes they hold the whole
chain, and a collector can have a bug that drops something without ever populating it. The
second, independent layer here is a **completeness comparison**: this pack's own
requirement-\>brief walk is checked against a **fresh, separate** call into
`--requirements-rollup` (sdlc/02) -- the SAME requirement register, walked by DIFFERENT code
that reads the tree a second time. When the two disagree on how many resolved backing links a
requirement has, **the pack refuses to write, naming both numbers**, rather than ship the
disagreement quietly. An omission that slips past the collector's own bundling code still
fails this comparison.

**Reproducibility.** Same discipline as `--export-evidence`: pass `-generated` and two runs
against the same tree produce a byte-identical tarball.

**Cross-reference: not the [iso-9001](streams/iso-9001/README.md) stream's tool-validation
pack.** [`docs/streams/iso-9001/`](streams/iso-9001/README.md) brief 01 emits the
tool-VALIDATION evidence pack as a release asset -- proof that the checking tool itself works.
This pack emits the compliance CONTENT behind a release -- the requirement/brief/Evidence
chain. Related, adjacent, and never overlapping.

```bash
# Export the audit pack for a release named in docs/release-notes/<tag>.md
cd statusgen && go run . --root .. --export-audit-pack --release v1.2.3 -o /tmp/audit-pack.tgz

# Byte-reproducible
cd statusgen && go run . --root .. --export-audit-pack --release v1.2.3 \
  -o /tmp/audit-pack.tgz -generated 2026-08-03T00:00:00Z

# Read the per-requirement chain
tar -xzf /tmp/audit-pack.tgz -O audit-pack-report.json | jq '.requirements'
```