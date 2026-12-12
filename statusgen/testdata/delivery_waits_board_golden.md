<!-- GENERATED FILE — do not edit. Source of truth: docs/streams/*/README.md.
     Regenerate: run statusgen against this repo root — installed release binary `statusgen --root .`, or `go run . --root ..` from statusgen/ inside the assay repo. Channels + pin spec: docs/distribution.md, section: The .assay-versions pin file -->

# Project Status

## Roll-up

### Platform

| Stream | Priority | Status | Briefs done | Last touched | Notes |
|---|---|---|---|---|---|
| [hx](docs/streams/hx/README.md) | P2 | active | 0/3 |  |  |

## Next up

> **DEGRADED — claim filtering did not run.** the remote branch list was never read
> The rows below are an **unfiltered superset**: briefs already claimed by an open `origin` branch are NOT excluded, so some may already be in flight. Do not dispatch from this board until a run with a reachable `origin` regenerates it.

| Stream | Brief | Wave | Score |
|---|---|---|---|
| hx | 02 — Fixture brief 02 [receipt cr1-0123456789abcdef01234567] | 0 | 1000 |

## Waiting on a delivery

_A consumer whose producer declares a `handoffs:` entry for it starts from a consumer receipt for the producer's landed delivery, before the producer is verified. Each row is one handoff edge: the receipt digest and landing commit, or the one hold code and its owner. Offline the edge is could-not-check and the consumer waits as before._

| Consumer | Producer | Receipt or hold | Owner | Next act |
|---|---|---|---|---|
| hx/02 | hx/01 | receipt `cr1-0123456789abcdef01234567` @ `1111111` (row 1 pass) | consumer's worker | pick up; the first consumer test runs against the landing commit |
| hx/03 | hx/01 | `receipt-stale` | producer | re-derive after the version bump, revert or later delivery |

## Intake queue

_0 untriaged entries — the front door is clear._

## Awaiting verification / review (0 for the desk · 0 for the driver · 0 for workers · 0 for an operator · 1 runner-pending — of 1 total)

_Gate-queue ordered by score: priorityWeight + staleness×stalenessPerDay + valueWeight + unblocksWeight×blockedCount. The weights are an evolving heuristic (F-09 discipline) — not a claim of truth. Board bucketed by owner (docs/board.md): four owned queues — the driver's human gate, workers' implementer rework, an operator's environment-blocked rows, and runner-pending rows CI or the verify runner moves — then the desk's judgement queue. Each row names its owner and its next act; a row whose inputs cannot be read is could-not-check, never a bucket. Paused and parked streams are not bucketed and count only in the total._

_`done‡` / `verified‡` = closed over an **UNRUN risk-bearing Verify row**: a live/mutating check with no completed Evidence row behind it. UNRUN is DERIVED from Verify-vs-Evidence coverage — a row counts as run only when an Evidence row names it with a date and a runner, so silence reads as unrun. `--lint` names each one and whether it was routed to a follow-up._

### Awaiting human gate (0)

_None._

### Awaiting implementer rework (0)

_None._

### Environment-blocked (0)

_None._

### Runner-pending (1)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| hx | 01 | implemented | 2000 | 2 | — | verify runner | none | — | — |

### Desk-actionable (0)

_None._

## Age at the human gate

_Per stream: how long the longest-waiting `gate: human` brief has sat in its CURRENT awaiting status (implemented/verified), from the historian (`.history.jsonl`). Oldest stream first. Render-only — never a Next-up or gate-score input. `—` means the historian has no recorded transition into that status (a brief older than the log, or a fresh checkout): the age is UNKNOWN, not zero._

_Deliberately WIDER than `--signoff-digest`: this counts every `gate: human` brief sitting at implemented/verified, whereas the digest lists only those the per-brief sign-off surface has judged actionable (a recorded model verify pass behind them). A stream appearing here with no digest row is a brief waiting on its VERIFIER, not on the human — a different queue, and worth seeing separately._

_No brief is awaiting the human gate._

## Unresolved findings

_None._

## Incomplete briefs

### hx (3 open)

- 01 Fixture brief 01 — implemented (wave 0)
- 02 Fixture brief 02 — todo (wave 0)
- 03 Fixture brief 03 — todo (wave 0)

## Done briefs

_`done*` = unbacked (I-08 point quality): the row's Evidence section is empty and/or its Verified/Reviewed cells aren't dated+attributed per brief-16 — see `--lint` for the full list. Plain `done` is evidence-backed._

_`done‡` / `verified‡` = closed over an **UNRUN risk-bearing Verify row**: a live/mutating check with no completed Evidence row behind it. UNRUN is DERIVED from Verify-vs-Evidence coverage — a row counts as run only when an Evidence row names it with a date and a runner, so silence reads as unrun. `--lint` names each one and whether it was routed to a follow-up._

## Totals

**1** streams (**1** active, **0** paused) · **0/3** briefs done · completed initiatives: see `docs/archive/`
