<!-- GENERATED from plugins/assay/references/consumer-handoff.md by deskinstall --harness cursor. Do not edit. -->
# Consumer handoff: from a landed delivery to a named consumer's first test

<!-- assay:harnesslint non-matrix-reference — harness-neutral stream guide read by the author-brief, worker-desk and verify-desk skills, not a per-harness capability binding; it names no harness capability and carries no per-skill degradation cells -->

Any stream can use this guide. A producer brief delivers something that a named consumer brief
builds on. The guide shows how that delivery unblocks the consumer, in four steps: waiting, the
receipt, pickup, and the consumer's first test against the landed delivery.

The rule and its tools belong to graph-execution/45, which has not shipped. Each step states
the staged behaviour, then, under **Today**, the manual equivalent that holds until it ships.
Nothing here relaxes a gate. A receipt satisfies one `depends:` edge and nothing else. Every other
`depends:` edge, every `gates:` entry, a `gate: human` decision, milestone holds and release gates
are evaluated as before, and a receipt never satisfies a release gate. Roles follow
[desk-common §Division of work and routing](./desk-common.md#division-of-work-and-routing).

## 0. Declare the handoff (producer's author)

**Staged.** The producer brief carries one `handoffs:` entry for each consumer it unblocks early:

```yaml
handoffs:
  - consumer: <stream>/<NN>   # a brief that depends: on this producer
    needs: <one line: what the consumer builds on>
    contract: <N>             # the producer's own Verify row that proves it
```

Lint refuses an entry whose consumer does not `depends:` on the producer, whose contract row does
not exist, or that appears under `brief-v1`. A producer without `handoffs:` keeps today's
behaviour. A reader that predates the key ignores it, so an older reader can only make the
consumer wait longer, never start early.

**Today.** No reader acts on `handoffs:`, and nothing lints it, so write the key only once the
pinned statusgen lints it. Write the contract as an ordinary Verify row that names the consumer
in its own text, and keep the consumer's `depends:` edge. When the consumer needs only a small
interface from a large producer, split that interface into its own producer brief whose Verify
table is the contract. It reaches `verified` sooner, and no gate moves.

## 1. Waiting (consumer)

**Staged.** Until a valid receipt exists, the edge holds with exactly one code and owner:

| Hold code | Owner and next act |
|---|---|
| `awaiting-delivery` | the producer's worker lands the delivering PR |
| `awaiting-contract-run` | the verifier records the contract row at the landing commit, or at a later mainline commit that leaves the delivery unchanged |
| `contract-failed` | the producer's repair, through the verifier's blocker route |
| `receipt-stale` | the producer, after a version bump, a revert or a later delivery |
| `receipt-wrong-consumer` | the producer's author corrects `handoffs:` |

Could-not-check never satisfies an edge and carries no hold code. Offline, or when the verifier
entry is not pinned to a numeric id, the edge is could-not-check (`receipt-unavailable-offline`,
`verifier-not-id-pinned`) and the consumer waits as it does today. The board shows each held or
admitted consumer in a generated "Waiting on a delivery" section.

**Today.** A `depends:` edge is satisfied only when the producer is `verified` or `done`. A
`gate: human` producer at `implemented` also satisfies it once its Evidence records a strict
passing verify run. `statusgen --eligibility` names the open edge. The consumer waits. Never
hand-edit a status cell, drop the `depends:` edge or hand-write a receipt to start early. Those are
the gaps graph-execution/45 closes, not a workaround for it.

## 2. The receipt (verifier, then statusgen)

**Staged.** Once the producer's PR merges, a non-implementing verifier records the `contract:`
row's Evidence at the landing commit, and may do so before the rest of the table. The Runner
cell's 12-character SHA must prefix the landing commit, with no `+dirty` or `+unknown` suffix.
The verifier runs at the head of main, so once anything else lands it can no longer run at the
landing commit itself. A Runner SHA naming a later commit on main's first-parent chain also
counts, when that commit holds every delivered path and the contract row's Verify definition
as the landing commit left them. The delivered paths are compared as the revert check compares
them: stream documents and changelog fragments are left out when the delivery changed other
paths, and the producer brief is judged by its contract row alone. A later run at a commit
where a delivered path or the contract row changed holds `receipt-stale`.
`statusgen receipt --producer <id> --consumer <id>` then derives a read-only `consumer-receipt-v1`
record. It holds the delivering PR, the landing commit and that commit's first parent, the
contract result from that Evidence row, the main head it was derived against, and a digest. A
result from any other identity or subject, or one supplied by a caller, is ignored.

**Today.** No receipt exists. The verifier runs the producer's whole Verify table on merged main,
and the consumer is unblocked when the producer reaches `verified`.

## 3. Pickup (worker-desk)

**Staged.** Before any claim, `deskdispatch` derives each receipt again against current main and
ignores any receipt, digest or contract result carried in the request. A receipt that is no
longer current, or that names another consumer, holds pickup with its code and creates no claim.
An admitted pickup prints the receipt digest, the landing commit and the contract result, and
records the digest in the dispatch record.

**Today.** The consumer is dispatched like any other item once the board lists it in Next-up.
In the plan, record the producer's id, its delivering PR and the landing commit: the merge
commit on main, read from the forge.

## 4. The consumer's first test (consumer's worker)

**Staged.** The consumer's first test runs against the landing commit. The dispatch outcome and
the test outcome are recorded separately, so a failed first test never reads as a failed pickup.

**Today.** The consumer branches from current main, which contains the landing commit. Make the
first test the one that exercises what the consumer builds on. Before building on the producer's
interface, run that test and record its command, exit status and the landing commit in the PR's
workpad.

A failure routes by where the defect is. A defect in the consumer's own work is that PR's to
repair. A defect in the producer goes to the producer's repair route as a filed `bug` against the
producer brief: never repair it inside the consumer's PR. The consumer then waits on that repair.

## Where each failure goes

Before merge, a failure holds only its PR. After merge, each failure class has exactly one
outcome:

| Obligation | Earliest stage | A failure holds |
|---|---|---|
| the producer's `contract:` row at the landing commit | the verifier, at the landing commit or a later mainline commit that leaves the delivery unchanged | that named consumer only |
| the receipt is still current at pickup | consumer pickup | that named consumer only |
| the consumer's first test against the landing commit | the consumer's worker, after pickup | the consumer's PR; a producer defect goes to the producer's repair |
| consumer routing on the landed delivery (`statusgen --consumers --delivery --base`) | verification after merge | the daily system check |
| an end-to-end journey across producer and consumer | PR CI, then each release candidate | the PR; afterwards the release |
| the same journey on the authorized profile | release qualification | the release, never a consumer |
| credential, fixture or profile drift | the daily system check | nothing, until it fails a stage above |
