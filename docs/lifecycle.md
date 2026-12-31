# Lifecycle and the status board

How a brief moves from idea to done, and how the generated board (`STATUS.md`) stays
trustworthy. Each rule is stated with its reason.

## Brief lifecycle

```
todo → in-progress → implemented → verified → done
```

- **todo** — authored, unclaimed, dependencies known.
- **in-progress** — a session owns it and is implementing.
- **implemented** — the implementer finished, and a merged pull request that names the brief delivers
  it. statusgen records that. Implementers STOP here. Reason: an implementer verifying their own work is the
  narrator grading their own exam.
- **verified** — a **non-implementer** ran the brief's checks on merged main, and the record of that
  run (`statusgen verifyrun`) has landed. Reason: independent re-execution is the check
  that "works on my machine / green in isolation" claims survive contact with main.
  Every check of the brief must have **passed with its present text**, in a run by an account
  that did not write the delivery. A check that failed, was not run, could not be run, or was
  edited since holds the brief. `statusgen verifyclosure --brief <stream>/<NN>` says whether a
  brief is verified and may be, and what is missing (it replaces `--coverage`); a `done` brief that a
  person signed off is accepted, and the checks that did not pass are named. The job that moves
  briefs on (`--auto-flip-model`) asks the same question again before it moves one to `done`.
- **done** — additionally carries the recorded review verdict. A `gate: human` brief needs
  a person's own act on the forge, such as closing its sign-off card; a model sign-off does not
  close a risk-flagged brief.

The Verified and Reviewed cells name a date and an account, never a bare checkmark. statusgen writes
them from the records; nobody types them. Reason: an undated tick is unattributable and unauditable.

**Merging does not verify.** After a brief-PR merges it sits in the board's "awaiting
verification" queue until someone dispatches a non-implementer to run its checks.
Reason: an unwatched awaiting-queue is how briefs rot at `implemented` — verified is a
distinct, owned step, not a side effect of merge.

## Review gates

- Working diff (pre-PR) and open PRs get a review pass; the verdict is the review on
  the forge, which statusgen reads.
- The **checks prove function** ("works?"); the **review proves quality**
  ("well-built?"). Neither substitutes for the other. Reason: a change can pass every check
  and still be badly built, and vice versa.
- In the `implementation-v1` workflow pattern (`spec/workflow-patterns/implementation-v1.yaml`,
  `spec/workflow-pattern-v1.md`), the working-diff/PR review above is the pattern's `review`
  node (role `reviewer`, `evidence: review`); post-merge verification is the pattern's `verify`
  node (role `verifier`, `evidence: witness`), which is also the pattern's `join` — its
  integration check. Between review and verify, `merge` is a human decision node
  (`role: human`, no actor or effects), closed by the person's authenticated merge of the
  approved head. Its decision record declares that act; it does not authenticate its author.
- A **workflow instance** (`spec/workflow-instance-v1.md`) binds that pattern to one work
  item in one Cell and pins the acceptance version the gates review against. A brief's
  `version:` bump makes an instance bound to the earlier version stale; it is superseded by a
  new instance, never rewritten in place. `assay-workflow instance validate --file PATH
  --json` checks one. Human decisions at a gate are recorded as references to external
  authenticated acts — the human acts in their own identity — never as a model role or a
  node with a token of its own.

## Verifier domain observations

[`verification-domain-v1`](../spec/verification-domain-v1.md) and
[`evaluation-context-v1`](../spec/evaluation-context-v1.md) are formats. No program assesses
a brief with the first yet. The second is read by the dispatch binding, which no command turns on
yet. The gate of statusgen judges a brief's checks.

The first holds shared pure records for qualified work, a frozen candidate, its acceptance
definition, required facts and reevaluation generation. For whoever writes an assessment, a
missing fact holds, and a candidate or generation mismatch is refused. A supported assessment
grants no acceptance or write.

Bind/admit/execute/assess/decide/publish progress, execution outcome, acceptance,
publication receipt and retirement are separate observations. Execution can succeed
while acceptance is held; accepted work can await publication; Complete can retain a
resource-retirement hold. Observation times and typed hold owners/events are explicit.
This contract wires no runtime and changes no independent review, verification, human
decision or publication gate.

The second adds complete explicit source/fact/dependency frontiers,
evaluator/query/options/policy/environment identities, access epoch, generation, cutoff and
lease/access expiry. It asks the same of any program that will implement it: the fingerprint
identifies immutable derivation, not authority; incomplete inputs hold; a change of membership,
epochs, policies or generations, or the earliest expiry, requires reevaluation even with
unchanged source hashes; admission checks authorization and authority on its own; an offline
computation keeps its snapshot cutoff. Planned admission /14 is to consume current context,
and store /19 to preserve original bounds on reload rather than renew them.

## STATUS.md — a single-writer generated artifact

`STATUS.md` at the repo root is **generated from the stream READMEs and registers** — never
hand-edited. It has exactly one writer: **main's CI**, which regenerates and commits it on
every push that touches a source.

- **Branches never commit STATUS.md.** PR CI runs the generator in `--lint` mode (all source
  checks, no STATUS.md read/write) and blocks any PR whose diff touches STATUS.md. Reason:
  a generated file committed on branches turns every concurrent PR into a merge conflict;
  one writer eliminates the conflict class entirely.
- On a local STATUS.md merge conflict, take either side and rerun the generator — never
  hand-merge a generated file.
- Regenerate locally any time to read the board (e.g. to see Next-up); just don't commit it
  on a branch.

## Next-up semantics

The generator computes a **Next-up** batch — the briefs to pick next — so a session doesn't
default to "the next brief in my stream" (the rabbit-hole reflex the system exists to
prevent). It weighs:

- **Priority + staleness** — higher-priority streams and streams that have aged rise.
- **A cap of 4 per stream**, which a stream may set lower for itself — no single stream floods the batch, so parallel work spreads.
- **Findings exclusion** — a brief with an unresolved finding against it is held out until
  the finding resolves (see `registers.md`).
- **Claim exclusion** — a brief with an open branch against it on `origin` is already in
  flight and is dropped from the batch, so two sessions don't pick the same work.
- **Eligibility (graph-execution/01)** — a `todo` brief-v1/v2 brief's `depends:`/`gates:`
  declarations are read through the eligibility evaluator (`statusgen --eligibility`;
  `docs/dependency-graph-design.md` §3.7), which returns one of three verdicts:
  `eligible`, `held` (excluded from Next-up), or `eligible-with-notice` (offered, with its
  `feathers:` notice rendered). A `held` brief's reason — the edge, its type, and why — is
  the same reason `--eligibility` prints; a hold caused by an unresolvable edge (an
  unpublished cross-repo alias, an absent sibling checkout, a forge-backed target) is
  `could-not-check`, never silently treated as satisfied. An **in-progress** brief is never
  re-gated by this rule — eligibility only governs whether `todo` work starts, not whether
  started work continues.
- **Handoff edge (graph-execution/45)** — a producer brief may declare `handoffs:` naming one
  consumer that can start from the producer's landed delivery before the producer is
  `verified`. This is an extra satisfaction path for that ONE `depends:` edge, not a new
  lifecycle state: the producer still moves `implemented` → `verified` → `done` as above. The
  edge is satisfied by a consumer receipt, which `statusgen --eligibility --json` works out
  each time (it replaces the `receipt` command), derived from the
  mainline landing commit of the delivering PR and the producer's contract Verify row,
  recorded by the id-pinned verifier at that commit, or at a later commit on main's
  first-parent chain up to the main head. Without a valid receipt the edge holds
  with one typed code and owner (`awaiting-delivery`, `awaiting-contract-run`,
  `contract-failed`, `receipt-stale`, `receipt-wrong-consumer`); offline it is
  `could-not-check` and the consumer waits as before. A receipt never satisfies a `gates:`
  entry, a human gate or a release gate. Before claim, `deskdispatch` derives the receipt
  again against main as its checkout last fetched it, and ignores any receipt carried with
  the request. The board's "Waiting on a delivery" section lists each such edge.

**When the claim read fails, the board says so.** Claim exclusion needs `git ls-remote
origin`; when that times out or errors, Next-up is an *unfiltered superset* — it lists briefs
another session already holds. The run then prints a `claim filtering UNAVAILABLE` NOTICE and
stamps a **DEGRADED** banner into STATUS.md's Next-up section naming the cause. It still
writes the board, because STATUS.md has a single writer and refusing to write leaves the
previous board on main — equally a superset, but unlabelled. A caller that dispatches work
reads `claimsKnown` in the answer of `statusgen --next-up`: false means that claims were not
read.

Known limitation, stated honestly: `score = priority + staleness` rewards neglect regardless
of *why* a stream aged, and any git touch resets a rival stream's staleness. The value of a
brief and the number of briefs that wait on it count too. All weights are tunable heuristics,
not measurements: the board is a heuristic scheduler, not an oracle.

## The honest claim about the board

The board is **derived from agent-authored artifacts with consistency linting**, not measured
from ground truth. The generator parses status tables, frontmatter, Verified/Reviewed cells,
and Evidence blocks — all markdown written by the same agents whose work it reports. It
checks the *internal consistency* of those documents (sequence gaps, missing evidence,
unresolved findings, malformed gates) and is backstopped by adversarial spot-verification;
it does not independently observe that the code does what a brief claims.

So the defensible statement is "status is derived from agent-authored artifacts with
consistency linting and independent re-verification" — **not** "status is measured, never
self-reported." The strong form is false: the sensors are agent-writable. Optional hardening
(machine-attributable, non-self-writable lifecycle transitions; a deny-hook layer that
mechanically blocks an implementer from writing its own gate cells) narrows the gap but does
not close it while a single identity can author both the work and its record. Claim the
weaker, true thing.

The same discipline applied to the *gates* rather than the board — which of them GitHub
enforces, which the tooling merely honours, and the sandboxed-execution target that would close
the difference — is a distinct discipline, applied per repo rather than shipped here.
