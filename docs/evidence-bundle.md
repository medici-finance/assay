# Evidence: where it is, and how it maps to SOC2 change management

The evidence of a brief is its records, in `docs/streams/<stream>/records/<NN>/`. statusgen writes
one small file there for each delivery, run, approval and change of state. Git keeps the history of
each file.

**Evidence bundles and audit packs are gone.** The flags `--export-evidence` and `--export-audit-pack`
made an archive of these facts for a range of dates or for a release. Nothing replaces the archive.
The sections below say where to find what it held.

The evidence is an **input to** a compliance review, not a compliance artifact in itself. It is
**not an audit opinion** and does not attest ground truth. Several of the controls it maps to are
**advisory** rather than machine-enforced: read that column of the
[SOC2 mapping](#soc2-change-management-mapping) first.

For the handover summary, see [what Assay is and is not](what-assay-is-and-is-not.md).

## What to give a reviewer

| The reviewer asks for | Where it is |
|---|---|
| What was planned, and why | The brief, `docs/streams/<stream>/brief-<NN>[-slug].md` |
| What was run, by whom, on which commit, with which result | The brief's records |
| Findings, intake, requirements, decisions, deploys | The registers under `docs/streams/` ([registers](registers.md)) |
| Everything as it was at a date or a release | The repository at that commit or tag |
| One machine-readable overview | `statusgen export` |

`statusgen export` prints one JSON document about the checked-out commit: every stream and brief with
its state, the latest result of each check, its runs and changes of state, and the findings, intake
and decisions. It is an overview: the record files themselves and the requirements are not in it. Its `unread` field names what it could not read: look there
first. Without `--forge` it does not read issues and pull requests, and `unread` says so.

A stream without a `records/` directory still keeps its evidence in the brief's `## Evidence` table
and in the `Verified` and `Reviewed` cells of the stream README.

### Runtime receipts as an evidence kind

A **runtime receipt** is the evidence kind for an effect on a runtime resource, such as a
database branch, a snapshot, an eval corpus, an object-storage prefix, or a disposable
app backend ([`runtime-adapters.md`](runtime-adapters.md)). It is the adapter's typed
statement of what it observed: the resource's own reference, when the adapter looked, and
whether the resource was `present` or `absent`. The record's effect id ties it to one
effect, and the owning run ties that effect to one run. A runtime receipt sits beside the
other evidence kinds a reviewer reads (a command run, a review, an approval) and
answers a question none of them can: did the state this change was tested against
actually exist, under whose authority, and was it cleaned up.

Two rules carry over from the contract into how a reviewer reads one:

- An acknowledged effect without a runtime receipt is not evidence.
- An effect whose acknowledgment was lost counts only once a later reconcile receipt
  resolves it. Success is never inferred from absence.

`assay-workflow runtime-resource --lint` checks a set of resource records against these rules
offline. `statusgen export` does **not** contain them: an adopter who keeps them gives them to the
reviewer separately.

## Release-keyed audit pack (sdlc/08)

Removed, with nothing in its place. To follow a release by hand: check out its tag, read which briefs
its release note names, and read the records of those briefs. A requirement is linked from the
`satisfies:` field of the briefs that work on it.

The [iso-9001](streams/iso-9001/README.md) stream's **tool-validation pack** is something else and
stays: a release asset with the proof that the checking tools themselves work.

## SOC2 change-management mapping

SOC2's Change Management common criterion (**CC8.1** in the 2017 trust services
criteria) asks whether the organization **authorizes, designs, tests, approves, and
implements changes** to infrastructure, software, and procedures in a controlled manner.
The briefs, records and registers speak to each of those concerns.

> **Confirm the criterion identifiers before using this page with an auditor.** The
> mapping below is written against CC8.1 as stated above. We do not hold a licensed copy
> of the AICPA trust services criteria, so the criterion numbering here has not been
> checked against the authoritative text, and no claim is made about how the 2022
> revision numbers it. Treat the *left-hand column as our reading of the concern*, not as
> a verified citation.

### How to read the Enforcement column

This is the load-bearing column. It keeps a convention from being described in language that
implies a platform control.

The statements are **hand-maintained**. The standing rule (B9, `docs/mistake-proofing.md`) is that a
statement about what is enforced should be *generated from the enforcement source*. `statusgen rules`
prints the lint rules that way; this column is a manual reading, kept honest by review.

- **Enforced** -- a check fails, and a repository that requires the check cannot merge the change.
- **Advisory** -- a convention the adopting team honours and which the records *show*, but
  which nothing prevents a participant from bypassing. An advisory row is evidence that
  something was **claimed**, not that it was **done**.

The rows about runs, approvals and states describe a stream that keeps records.

| SOC2 concern | Evidence | Enforcement | Where it lives |
|---|---|---|---|
| **Authorization** | Every brief carries a `gate:` field (`model` or `human`). A brief with any `risk:` answer `yes` must be `gate: human` and must say why in `gate-why:`. A `gate: human` brief is done only with an approval that the account of a listed person gave on the forge. | **Enforced**: the fields by `statusgen --lint`; the approval by `statusgen --decision-gate`, which reads the forge. A lint without `--forge` only says that it could not look the approval up. | Brief frontmatter; approval records |
| **Design & specification** | The brief's Task and Context sections capture what was designed and why, and `sources:` links to the design input. | **Enforced** for the presence of the fields only. Whether the content is adequate is for a reader. | Brief body |
| **Testing** | The brief's checks name a command and the result it must give. `statusgen verifyrun` runs them and writes a run record: a hash of each check's text, its result, its exit code, a digest of its output, the commit, the time and the account. The account is read from the forge; there is no way to supply it, and `--runner` is refused. | **Enforced.** A change cannot move a brief to `verified` while a check has not passed with its present text. Two limits: the record is evidence for a reviewer, **not an unforgeable attestation**; and lint never runs a check itself, because a check is a command that an author wrote. | Run records |
| **Segregation of duties** | A run counts only when its account is not one that wrote the delivery. | **Enforced** between accounts. That each account is one person is for the adopting team to ensure. | Run and delivery records |
| **Monitoring** | Findings and intake are append-only registers of what turned out wrong and what was asked. | **Enforced**: `statusgen --lint` refuses two entries with one id, a change that deletes an entry, and a change that settles a finding without naming a listed person who authorized it. | Register directories |
| **Approval & implementation** | Each brief moves through `todo` -> `in-progress` -> `implemented` -> `verified` -> `done`. A delivery record names the merge that delivered it. | **Enforced** for what a change records: the merge must be in the history of main, and the state must follow from the records. **Advisory** for states imported from before the stream kept records: they are taken as they were. | Delivery and state records |

One limit sits underneath every row: **"enforced" needs a required check.** Where branch protection
or rulesets are not available or not configured on your repos, a red check, a missing approval or an
open finding does not stop a merge. The records can show that a review happened; they cannot show that
merging was impossible without one.

**What the evidence does not claim:**

- It is not an unforgeable attestation. It is evidence that a reviewer weighs.
- It does not say whether the checks were adequate. A weak check that passed is a pass.
- It does not say that the tooling was in force. An Advisory row records a claim the adopting team
  made, not a control that would have stopped a participant who declined to honour it.

These limitations are inherent to any system where the evidence is co-located with the
work product. The value is that the **recorded** process is machine-visible, so a reviewer can
inspect it without taking anybody's word for it.
