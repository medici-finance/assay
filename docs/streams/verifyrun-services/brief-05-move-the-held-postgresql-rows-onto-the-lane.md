---
brief: assay:assay:verifyrun-services:05
title: Move the held PostgreSQL rows onto the disposable lane (D7)
why: "Four briefs have Verify rows that read ASSAY_TEST_POSTGRES_DSN and can never be credited by an admitted run. graph-execution/42 waits on graph-execution/41, so until 41's rows run, that chain stays stuck. Each brief gains the service tag through its own human-approved change and then re-runs in the witness Job."
wave: 3
depends: ["verifyrun-services/03"]
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Changes the acceptance contract of delivered briefs (an Env cell decides what a row receives) and re-opens their verification. The driver approves each transition by name, row by row; no earlier result gains credit."
decision-trigger: creation
decision-issue: 8271
design: DR-verifyrun-pg-lane
issues: []
outcome: none
schema: brief-v2
version: 1
authored: 2026-12-03 by the-desk (assay:author-brief)
sources:
  - docs/streams/verifyrun-services/README.md (stream spec)
  - docs/proposals/verifyrun-disposable-postgres/README.md (Implementation stages, stage 4; Held rows)
  - "D7 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387492669"
  - "D1 amendment: https://github.com/medici-finance/assay/issues/8271#issuecomment-7388359987"
  - docs/protected-paths.md (Explicit human-approved acceptance transitions)
  - freshness-checked 2026-12-03 @ 99918498be (origin/main; board states read from each stream README there)
exec-tier: strong
exec-tier-why: "Edits the acceptance contract of delivered briefs under the transition rules; every approval, SHA and version bump must line up or the transition is refused."
domain: complicated
consumers:
  - "docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md: fixed-here"
  - "docs/streams/cell-api/brief-11-qualify-the-kubernetes-worker-desk-mirror-caller.md: fixed-here"
  - "docs/streams/forge-neutral/brief-52-canonical-postgresql-mirror-store-without-execution-dependencies.md: fixed-here"
  - "docs/streams/forge-neutral/brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md: fixed-here"
  - "graph-execution/42: out-of-scope (unblocked by 41's verification, not edited)"
files:
    - docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md
    - docs/streams/cell-api/brief-11-qualify-the-kubernetes-worker-desk-mirror-caller.md
    - docs/streams/forge-neutral/brief-52-canonical-postgresql-mirror-store-without-execution-dependencies.md
    - docs/streams/forge-neutral/brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md
checks:
  - id: "1"
    class: ci
    run: 'test "$(grep -c -- ''service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN'' docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md)" -eq 5 && grep -q ''^version: 3$'' docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'fail-first: 0 tags and `version: 2` at the base. Five DSN rows are tagged and the version moved by one'
  - id: "2"
    class: ci
    run: 'grep -q -- ''service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN'' docs/streams/cell-api/brief-11-qualify-the-kubernetes-worker-desk-mirror-caller.md && grep -q ''^version: 2$'' docs/streams/cell-api/brief-11-qualify-the-kubernetes-worker-desk-mirror-caller.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'fail-first: the bare tag and `version: 1` at the base'
  - id: "3"
    class: ci
    run: 'test "$(grep -c -- ''service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN'' docs/streams/forge-neutral/brief-52-canonical-postgresql-mirror-store-without-execution-dependencies.md)" -eq 7 && grep -q ''^version: 4$'' docs/streams/forge-neutral/brief-52-canonical-postgresql-mirror-store-without-execution-dependencies.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'fail-first: 0 tags and `version: 3` at the base'
  - id: "4"
    class: ci
    run: 'test "$(grep -c -- ''service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN'' docs/streams/forge-neutral/brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md)" -eq 8 && grep -q ''^version: 11$'' docs/streams/forge-neutral/brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'fail-first: 0 tags and `version: 10` at the base'
  - id: "5"
    class: human
    tags: [flow]
    target: The verify desk's witness-Job run of graph-execution/41 at its amendment, then of forge-neutral/54 at its amendment, each with its `Acceptance-Transition:` trailer
    text: |-
      What to look at: Read the run of graph-execution/41 in the witness Job at its amendment, then the run of forge-neutral/54 at its amendment, each with its `Acceptance-Transition:` trailer. Pass, all of it: the receipt accepts the transition; every original row ran; the Result cell of each tagged row says `service-lane=witness-job` and gives a pass or the row's own fail, never the scrub could-not-run note. The driver confirms the receipts on the decision issues.
      Each run's receipt accepts the transition; every original row runs; each tagged row's Result cell carries `service-lane=witness-job` and records a pass or the row's own fail, never the scrub could-not-run note; the driver confirms the receipts on the decision issues
  - id: "6"
    class: ci
    run: statusgen --consumers --brief verifyrun-services/05 --base $(git merge-base origin/main HEAD)
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: fixed-here sites and follow-up references corroborate; out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved
  - id: "7"
    class: host
    run: 'f=$(git diff --name-only "$ASSAY_DELIVERY_BASE_SHA" "$ASSAY_DELIVERY_SHA" -- docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md docs/streams/cell-api/brief-11-qualify-the-kubernetes-worker-desk-mirror-caller.md docs/streams/forge-neutral/brief-52-canonical-postgresql-mirror-store-without-execution-dependencies.md docs/streams/forge-neutral/brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md) && test -n "$f" && grep -l -F "service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN" $f && d=$(mktemp -d) && (cd statusgen && GOWORK=off go build -o "$d/sg" .) && B="$ASSAY_DELIVERY_BASE_SHA" && git worktree add -q --detach "$d/base" "$B" && git worktree add -q --detach "$d/work" "$ASSAY_DELIVERY_SHA" && { bad=; for x in base work; do "$d/sg" --root "$d/$x" --lint --diff-base "$B" > "$d/$x.out" 2>&1; grep -q -E ''^LINT: (PASS|FAIL [0-9]+ problem)'' "$d/$x.out" || { bad=1; echo "lint of $x said no result"; tail -n 3 "$d/$x.out"; }; sed "s#$d/$x##g" "$d/$x.out" | grep ''^PROBLEM'' | sort > "$d/$x.txt"; git worktree remove --force "$d/$x"; done; if [ -n "$bad" ]; then rm -rf "$d"; exit 5; fi; comm -13 "$d/base.txt" "$d/work.txt" > "$d/new.txt"; cat "$d/new.txt"; n=$(wc -l < "$d/new.txt"); rm -rf "$d"; echo "problems the amendment adds:" $n; test "$n" -eq 0; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^docs/streams/\S+\.md$'}
      - {kind: stdout, op: regex, value: '(?m)^problems the amendment adds: 0$'}
      - {kind: exit, op: unknown, value: "5"}
    text: 'pre-merge, on each amendment branch: exit 0 and `0 diff-introduced problem(s)`'
    unmatched:
      - Each of the four amendments is a change of its own; the runner has one delivery at a time, so the check is run once for each of them.
---

# Brief 05 — Move the held PostgreSQL rows onto the disposable lane (D7)

> **Link cut 2026-12-25.** This brief no longer waits for verifyrun-services/04, which is
> withdrawn. A change of only the declared settings now needs the ordinary approval of a changed
> check.

## Context

files: docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md, docs/streams/cell-api/brief-11-qualify-the-kubernetes-worker-desk-mirror-caller.md, docs/streams/forge-neutral/brief-52-canonical-postgresql-mirror-store-without-execution-dependencies.md, docs/streams/forge-neutral/brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md

facts:
- The held rows and their briefs, at the freshness check:

  | Brief | Board state | `version:` | Verify header | DSN rows |
  |---|---|---|---|---|
  | graph-execution/41 | implemented | 2 | `\| # \| Class \| Command \| Expect \|` | 1, 2, 4, 5, 8 (row 7 runs with the DSN unset and stays untagged) |
  | cell-api/11 | todo | 1 | `\| # \| Class \| Env \| Command \| Expect \|` | 3, which carries a bare `service:disposable-postgres` |
  | forge-neutral/52 | todo | 3 | `\| # \| Class \| Command \| Expect \|` | 1 to 7 |
  | forge-neutral/54 | done | 10 | `\| # \| Class \| Command \| Expect \|` | 1 to 8 |

- graph-execution/42 (todo) depends on graph-execution/41, so 41 goes first.
- An acceptance transition binds a delivery SHA, a base SHA, the original SHA and an
  amendment SHA, bumps `version:` by exactly one, and needs the driver's own unedited
  approval comment on an issue carrying `<!-- acceptance-transition: <brief path> -->`
  (`docs/protected-paths.md`, "Explicit human-approved acceptance transitions").
- After brief 04, an approval may name `rows=<id>:Env`. After brief 02, a bare
  `service:disposable-postgres` is a lint PROBLEM, so cell-api/11 row 3 must name
  `ASSAY_TEST_POSTGRES_DSN`.

Design-fit: D7 ruled that each held brief gains the tag through its own acceptance
transition. The two undelivered briefs (cell-api/11, forge-neutral/52) have no delivery SHA,
so the transition machinery cannot bind them; the reading below handles them by an ordinary
`version:` bump, which is how an undelivered brief's Verify table changes today.

## Human decision

D7 is ruled. One reading inside it is the driver's to confirm before the second step:

- **Undelivered briefs.** (a) cell-api/11 and forge-neutral/52 take the tag as an ordinary
  reviewed amendment with a `version:` bump, because there is no delivery to transition from.
  (b) Hold them until they are delivered and transition them then. The desk recommends (a):
  their Verify tables have no witnesses to protect yet, and (b) delivers rows already known to
  be could-not-run.
- forge-neutral/54 is **done**. Its transition re-opens its verification: it returns to
  awaiting verification until the re-run below. This is what D7 asks for; it is named here
  so the board change is expected.

## Ground rules

- The order is fixed: graph-execution/41, then cell-api/11, then forge-neutral/52 and
  forge-neutral/54. Each is its own amendment commit and, for delivered briefs, its own
  approval comment and decision issue.
- Each amendment changes only the Env cells of the named rows (and adds the Env column where
  there is none), and bumps `version:` by exactly one. No Command, Expect or class edit.
- Every DSN row declares `service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN`. Rows that run
  with the DSN unset stay untagged.
- No earlier witness gains credit. Each delivered brief re-runs every original row in the
  witness Job at or after its amendment.

## Task

1. **graph-execution/41.** Author the amendment: add the Env column, tag rows 1, 2, 4, 5 and
   8, `version: 3`. File its decision issue with the transition marker; the driver posts the
   v2 approval naming `rows=1:Env,2:Env,4:Env,5:Env,8:Env`. The verify desk runs the brief in
   the witness Job with the transition trailer.
2. **cell-api/11.** After the driver confirms the reading above: row 3's Env becomes
   `service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN`, `version: 2`.
3. **forge-neutral/52.** Add the Env column, tag rows 1 to 7, `version: 4`.
4. **forge-neutral/54.** Add the Env column, tag rows 1 to 8, `version: 11`, with its own
   decision issue, approval naming `rows=1:Env,…,8:Env`, and witness-Job re-run.

## Verify


Pre-mortem (threat model):
- An amendment edits a Command or Expect along with the Env. Brief 04's refusals and
  the driver's row-by-row approval catch it.
- A row that must run with the DSN unset gets tagged (graph-execution/41 row 7). Row 1
  (exactly five tags) catches it.
- forge-neutral/54 keeps its done state on stale witnesses. Row 5 and the transition rules
  catch it.

## Evidence

<!-- Independent verifier appends one row per Verify command after implementation. -->

## Review

The driver reviews each amendment's diff against the table in Context, and each approval
names exactly the tagged rows.
