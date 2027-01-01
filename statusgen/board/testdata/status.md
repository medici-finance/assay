<!-- GENERATED FILE — do not edit. Written from docs/streams by statusgen on main. -->

# Project Status

_Repo: `o/here`. Other repositories have their own board._

## Roll-up

### Product

| Stream | Priority | Status | Briefs done | Last touched | Notes |
|---|---|---|---|---|---|
| [a](docs/streams/a/README.md) | P0 | active | 1/8 | 2026-11-30 | implement=cheap · 1 withdrawn · 1 closed with no independent run* · 1 closed with a risk-bearing check never run‡ |

### Other

| Stream | Priority | Status | Briefs done | Last touched | Notes |
|---|---|---|---|---|---|
| [b](docs/streams/b/README.md) | P1 | active | 0/4 | — | → https://forge.example/o/b |
| [d](docs/streams/d/README.md) | P2 | paused | 0/1 | 2026-11-30 | — |

## Parked

| Stream | Priority | Briefs done | Last touched | Notes |
|---|---|---|---|---|
| [c](docs/streams/c/README.md) | P2 | 0/2 | 2026-11-30 | — |

## Next up

> **DEGRADED — claim filtering did not run:** the forge was not read. Some rows below may already be in flight, and streams with a concurrency limit offer nothing. Do not dispatch from this board.

> **COULD NOT CHECK — dead claims:** some pages were not read. Branches whose PR is finished still count, so rows may be missing.

> **COULD NOT CHECK — landed work:** the forge was not read, so a brief below may already have landed in a pull request that names it only in its body.

> **DRIVE NOT APPLIED — late: it expired on 2026-11-29.** No score below carries it.

> **ACTIVE DRIVE — `go`** (push, +1500, 2026-11-25 to 2026-12-05). Boosted rows show base + boost.

> **DRIVE COVERAGE — `go`** covers 67% of what could start, so each of its briefs gets less.

> **Homed in another repository; start them there (1):** a/05 → o/far.

> **Already landed but still open on the board; the next run records it, or see below (1):** a/09 → PR #4.

> **Held by an open finding (1):** a/08 → F-1.

_Next-up: 0 of 3 that could start; held back: in-flight-unknown (3). At most 2 at a time, and 2 of a stream unless it sets less._

_At their stream's limit: a (3)._

_Nothing can start: every open brief is held._

## Waiting on a delivery

| Consumer | Producer | Receipt or hold | Owner | Next act |
|---|---|---|---|---|
| b/04 | b/03 | awaiting-delivery | producer's worker | land the producer's delivery |

## Drive: `go`

**State:** `ROLLING` — work can start or is under way.

**Waiting on you:**

| Unblocks | Age |
|---|---|
| a/05 | 2d |

**Progress:** 0/3 briefs done.

**In-flight:**

- a/07

**Blocked on review:**

- b/01

**Frontier next:**

- a/02

## Delivered, record owed (1)

> **INCOMPLETE — not known without the forge:** the forge was not read. Work whose brief is named only in a pull request's body is missing from this list and may still be offered above.

| Brief | Row | Delivery PR | Missing | Next act | Owner |
|---|---|---|---|---|---|
| a/09 | todo | PR #4 | — | none: nothing waits on it | — |

## Intake queue

_3 untriaged (1 over 3 days, oldest I-1 at 9d)._

## Awaiting verification / review (5: 0 for the driver · 1 for workers · 0 for an operator · 1 runner-pending · 2 for the desk · 1 shelved)

_Highest score first: priority + idle days × 10 + value + 500 per brief waiting on it. `*` closed with no independent run; `‡` closed with a risk-bearing check never run._

> **The desk owes 2 judgements against 1 done.** Drain this queue before starting new work.

### Awaiting human gate (0)

_None._

### Awaiting implementer rework (1)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| a | 06 | verified | 3020 | 0 | 2d | worker | mend what made checks 1 fail: the work, or the check where it asks for the wrong thing | 2026-11-29 a person @ | — |

### Environment-blocked (0)

_None._

### Runner-pending (1)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| b | 03 | implemented | 2550 | 1 | 5d | verify runner | none | — | — |

### Desk-actionable (2)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| b | 01 | implemented | 2550 | 1 | 5d | verify-desk | dispatch one judge | — | — |
| b | 02 | implemented | 2000 | 0 | <1h | verify-desk | dispatch one judge | — | — |

### In a paused or parked stream (1)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| c | 01 | implemented | 1050 | 0 | 5d | — | — | — | — |

## Signed off, but the last run did not pass (1)

| Brief | Status | Last run | Checks that did not pass | Reviewed |
|---|---|---|---|---|
| a/06 | verified | fail — 2026-11-29 a person @ | 1 | — |

## Age at the human gate

| Stream | Oldest at gate | Brief |
|---|---|---|
| b | 5d | 01 |
| a | 2d | 06 |

## Unresolved findings

| ID | Date | Title | Affects |
|---|---|---|---|
| F-1 | 2026-11-26 | One | a/08, c/02, a/03 |
| F-3 | soon | Three | — |

## Totals

**4** streams: active (2), parked (1), paused (1) · **1/15** briefs done · **1** withdrawn
