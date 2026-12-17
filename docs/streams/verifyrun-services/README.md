---
stream: verifyrun-services
repo: medici-finance/assay
serves: assay
status: active
priority: P2
track: platform
issues: [8271]
board: generated
spec: docs/streams/verifyrun-services/README.md
---

# Disposable services for admitted verify rows

**Version:** v1.0
**Status:** approved — approval of this implementation scope and stream activation take effect on the maintainer's merge of the pull request that adds this file, the ruling record under lifecycle §8.4.

**Routes-to:** `docs/streams/verifyrun-services/`

An admitted verify run strips `ASSAY_TEST_POSTGRES_DSN` from every row and has no way to
provide a database, so rows that need PostgreSQL are recorded could-not-run and are never
credited. This stream implements the disposable-PostgreSQL lane designed in
[`docs/proposals/verifyrun-disposable-postgres/README.md`](../../proposals/verifyrun-disposable-postgres/README.md)
under the rulings D1 (as amended) through D7 recorded on
[#8271](https://github.com/medici-finance/assay/issues/8271). The design page is the
source; each brief carries over its stage, its fail-first tests and their mutations.
The rulings approve the design. They do not approve any brief's delivery: each brief is
`gate: human` and keeps its own decision and verification gates. No earlier forge-recorded
approval of this stream is asserted; approval takes effect on the maintainer's merge.

The span-lines follow-on
([`docs/proposals/verifyrun-service-evidence-span-lines/README.md`](../../proposals/verifyrun-service-evidence-span-lines/README.md))
is not in this stream. The lane ships under D4=A, with service evidence in the row's
existing witness cells.

## Critical path

The real head is brief 04, not the lane. The design's stage 4 says each held brief takes the
Env tag "through its own acceptance transition", and that assumes the transition machinery
can carry an Env change. It cannot today. `statusgen/acceptancetransition.go:384` refuses
any original-row change other than a Command-only or an Expect-only one ("only command-only
or Expect-only original-row changes are supported"), and the approval columns are
`Command`, `Expect`, `Command+Expect` and `PlainCommand` only (`:344`, `:363`, `:368`-`:370`, rewritten at `:628`-`:642`). The delivered
targets, graph-execution/41 and forge-neutral/54, have no Env column at all, so adding the
tag also changes the table layout. So the transition support is its own security-bearing
statusgen change (brief 04), and it runs in parallel with the lane rather than after it.

```
01 image (D6) ─┐
               ├─> 03 lane ──┐
02 controls ───┘             ├─> 05 D7 transitions (GE/41 → cell-api/11 → FN/52, FN/54)
04 Env transitions ──────────┘
```

Brief 01 is also held on an act, not code: the desk files the D6 risk-summary issue no
earlier than 2026-12-04T01:30Z, and the image change waits on it.

## Dependency waves

| Wave | Briefs | Why |
|---|---|---|
| 1 | 01, 02, 04 | No edges between them. 01 adds the server binaries; 02 adds the redaction, origin and add-back controls; 04 lets an acceptance transition carry an Env-cell change. |
| 2 | 03 | Needs the binaries (01) and must inject only through the controls (02). |
| 3 | 05 | Needs the lane (03) to run the rows and the Env transition (04) for delivered briefs. graph-execution/42 waits on graph-execution/41, so 41 goes first. |

## Out of scope

Any shared or long-lived database for verification. Any change to what makes a run
admitted. The plain host lane. The host container-netns lane (D3 ruling). Other services.
New span lines for service evidence (the span-lines proposal, open decision O1).

## Briefs

<!-- statusgen:briefs:begin -->
| # | Brief | Wave | Effort | Status | Verified | Reviewed |
|---|-------|------|--------|--------|----------|----------|
| 01 | [PostgreSQL server binaries in the verify-runner image](brief-01-postgresql-server-binaries-in-the-verify-runner-image.md) | 1 | M | implemented | — | — |
| 02 | [Per-row redaction, origin record and declared-name add-back for admitted rows](brief-02-per-row-redaction-origin-record-and-declared-name-add-back.md) | 1 | L | implemented | — | — |
| 03 | [Disposable PostgreSQL lane for tagged rows in the witness Job](brief-03-disposable-postgresql-lane-in-the-witness-job.md) | 2 | L | implemented | — | — |
| 04 | [Admit an Env-only acceptance transition for delivered briefs](brief-04-admit-an-env-only-acceptance-transition.md) | 1 | M | implemented | — | — |
| 05 | [Move the held PostgreSQL rows onto the disposable lane (D7)](brief-05-move-the-held-postgresql-rows-onto-the-lane.md) | 3 | M | todo | — | — |
<!-- statusgen:briefs:end -->
