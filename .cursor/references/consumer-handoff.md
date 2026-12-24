<!-- GENERATED from plugins/assay/references/consumer-handoff.md by deskinstall --harness cursor. Do not edit. -->
# Consumer handoff: from a landed delivery to a named consumer's first test

<!-- assay:harnesslint non-matrix-reference — harness-neutral stream guide read by the author-brief, worker-desk and verify-desk skills, not a per-harness capability binding; it names no harness capability and carries no per-skill degradation cells -->

Any stream can use this guide. A producer brief delivers something that a named consumer brief
builds on. The guide shows how that delivery unblocks the consumer, in four steps: waiting, the
receipt, pickup, and the consumer's first test against the landed delivery.

Nothing here relaxes a gate. A receipt satisfies one `depends:` edge and nothing else. Every other
`depends:` edge, every `gates:` entry, a `gate: human` decision, milestone holds and release gates
are evaluated as before, and a receipt never satisfies a release gate. Roles follow
[desk-common §Division of work and routing](./desk-common.md#division-of-work-and-routing).

## 0. Declare the handoff (producer's author)

The producer brief carries one `handoffs:` entry for each consumer it unblocks early:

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

## 1. Waiting (consumer)

Until a valid receipt exists, the edge holds with exactly one code and owner:

| Hold code | Owner and next act |
|---|---|
| `awaiting-delivery` | the producer's worker lands the delivering PR |
| `awaiting-contract-run` | the verifier records the contract row at the landing commit, or at a later commit on main's first-parent chain |
| `contract-failed` | the producer's repair, through the verifier's blocker route |
| `receipt-stale` | the producer, after a version bump, a revert or a later delivery |
| `receipt-wrong-consumer` | the producer's author corrects `handoffs:` |

Could-not-check never satisfies an edge and carries no hold code. Offline, or when the verifier
entry is not pinned to a numeric id, the edge is could-not-check (`receipt-unavailable-offline`,
`verifier-not-id-pinned`) and the consumer waits as it does today. The board shows each held or
admitted consumer in a generated "Waiting on a delivery" section.

On each sweep, read the handoffs in `deskboard dispatch`. For roots with declared handoffs,
the installed reader uses the desk role to check the forge. An offline hold or an unreadable
source calls for a fresh check in a provisioned worker. Never hand-edit a status cell, drop the
`depends:` edge or hand-write a receipt to make a held consumer dispatchable.
The generated board is a snapshot. Only queue rows are work offers. A valid receipt can
still sit outside Next-up because of a claim, cap, decision or another dependency.

## 2. The receipt (verifier, then statusgen)

Once the producer's PR merges, a non-implementing verifier records the `contract:`
row's Evidence at the landing commit, and may do so before the rest of the table. The Runner
cell's 12-character SHA must prefix the landing commit, with no `+dirty` or `+unknown` suffix.
The verifier runs at the head of main, so once anything else lands it can no longer run at the
landing commit itself. A Runner SHA naming a later commit also counts when the landing commit is
an ancestor of it and it is an ancestor of the main head, on main's first-parent chain. A commit
on a merged side branch does not count. A row at the landing commit is preferred; without one,
the row at the most recent mainline commit stands; a failing row recorded after the chosen one
beats it.
`statusgen --eligibility --consumer-receipts --forge --json` then derives a read-only `consumer-receipt-v1`
record for each producer and consumer. It holds the delivering PR, the landing commit and that commit's first parent, the
contract result from that Evidence row, the main head it was derived against, and a digest. A
result from any other identity or subject, or one supplied by a caller, is ignored.

Inspect the complete verdict with `statusgen --eligibility --consumer-receipts --forge --json`
under the authorized role. Keep the remaining Verify obligations open until individually
resolved. A single passing row cannot promote the whole producer.

## 3. Pickup (worker-desk)

Before any claim, `deskdispatch` derives each receipt again against current main and
ignores any receipt, digest or contract result carried in the request. A receipt that is no
longer current, or that names another consumer, holds pickup with its code and creates no claim.
An admitted pickup prints the receipt digest, the landing commit and the contract result, and
records the digest in the dispatch record.

Use the normal claim and review path. Record the producer, delivering PR and landing commit.
When an old board disagrees with the current check, stop that pickup and refresh the board.

## 4. The consumer's first test (consumer's worker)

The consumer's first test runs against the landing commit. The dispatch outcome and
the test outcome are recorded separately, so a failed first test never reads as a failed pickup.

Branch from current main, which contains the landing commit. Make the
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
| the producer's `contract:` row at the landing commit | the verifier, at the landing commit or a later commit on main's first-parent chain | that named consumer only |
| the receipt is still current at pickup | consumer pickup | that named consumer only |
| the consumer's first test against the landing commit | the consumer's worker, after pickup | the consumer's PR; a producer defect goes to the producer's repair |
| consumer routing on the landed delivery (`statusgen --consumers --delivery --base`) | verification after merge | the daily system check |
| an end-to-end journey across producer and consumer | PR CI, then each release candidate | the PR; afterwards the release |
| the same journey on the authorized profile | release qualification | the release, never a consumer |
| credential, fixture or profile drift | the daily system check | nothing, until it fails a stage above |
