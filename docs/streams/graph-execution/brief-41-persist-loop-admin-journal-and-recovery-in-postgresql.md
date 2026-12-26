---
brief: assay:assay:graph-execution:41
title: Persist loop-admin journal and recovery in PostgreSQL
why: "Process identity, consumed allowance and unknown launches must survive crashes and restored data before a shared supervisor can safely reuse the runner."
wave: 2
depends: ["graph-execution/40"]
unblocks: ["graph-execution/42"]
split-from: graph-execution/26
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
gate-why: "Introduces durable process intent, shared reservations and passive recovery under independently protected incarnation state. Human acceptance confirms database loss or restore cannot regain launch allowance or revive an old execution group."
decision-trigger: spec
design: DR-graph-exec-41
decision-issue: 7549
ruling: "https://github.com/medici-finance/assay/issues/7549#issuecomment-7137047813"
issues: [5492]
schema: brief-v2
version: 2
id: fa7b1bb7-ae5e-4204-8447-cdcec9e5e42a
authored: 2026-11-05 by statusgen newbrief
sources:
- docs/streams/graph-execution/brief-26-shared-loop-admin.md
- docs/streams/graph-execution/task-workflow-program.md
- docs/proposals/non-ci-architecture/20-amendment-manifest.md
- docs/go-engineering.md
- "freshness-checked 2026-11-05 @ 7f61cff94b188d46b4e38e6259798d85bb5d4510"
- "PR #4157: delivered current-owner startup preparation; reused, not reimplemented"
exec-tier: strong
exec-tier-why: "Cross-module custody, durable failure recovery and independent lower-boundary authority checks require design judgment."
domain: complicated
outcome: none
consumers:
- "loopadmin/journal/: follow-up graph-execution/41 (this child; only implementation may change to fixed-here)"
- "loopadmin/journal/migrations/: follow-up graph-execution/41 (this child; only implementation may change to fixed-here)"
- "loopadmin/go.mod: follow-up graph-execution/41 (this child; only implementation may change to fixed-here)"
- "loopadmin/go.sum: follow-up graph-execution/41 (this child; only implementation may change to fixed-here)"
- "loopadmin/README.md: follow-up graph-execution/41 (this child; only implementation may change to fixed-here)"
- "docs/loop-admin.md: follow-up graph-execution/41 (this child; only implementation may change to fixed-here)"
- "docs/contracts.md: follow-up graph-execution/41 (this child; only implementation may change to fixed-here)"
- "ci/staged-workflows/loopadmin.yml: follow-up graph-execution/41 (this child; implementation corroborates the actual path)"
- "tools/desk/internal/deskkit/citrigger_test.go: follow-up graph-execution/41 (this child; implementation corroborates the actual path)"
files:
    - loopadmin/journal/
    - loopadmin/journal/migrations/
    - loopadmin/testdata/supervisor/
    - loopadmin/go.mod
    - loopadmin/go.sum
    - loopadmin/README.md
    - docs/loop-admin.md
    - docs/contracts.md
    - changelog/graph-execution-41-journal.md
    - ci/staged-workflows/loopadmin.yml
    - tools/desk/internal/deskkit/citrigger_test.go
    - docs/streams/decisions/DR-graph-exec-41.md
    - .github/workflows/ci.yml
    - .github/workflows/loopadmin-journal.yml
holds:
    - id: Q1
      ask: A started agent run can be marked "unknown" until its real end is confirmed. Only the program enforces that confirmation, not the database. Do you accept that?
      why: 'A column grant cannot constrain the direction of a write: the runtime role can set paused = false or move an invocation out of ''unknown''. The restore and incarnation fence does not rest on these columns, because Gate checks the protected incarnation and its RestoredControls outside the database (next line). Whether reconcile-only transitions out of ''unknown'' should be enforced in SQL is a reviewer question for the human gate. It does not depart from the ruled design.'
      state: open
      on-card: true
checks:
  - id: "1"
    class: host
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: '(cd loopadmin && test -n "$ASSAY_TEST_POSTGRES_DSN" && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestJournalSharedStoreRestart$'' ./journal/... > "$o" && grep -F -- ''--- PASS: TestJournalSharedStoreRestart '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestJournalSharedStoreRestart \('}
    text: 'Parent row 6: exit 0; named PASS. Real disposable PostgreSQL: intent and journal receipt commit atomically before a child; caller/journal commit crash reconciles once; database loss holds an unknown request. Removing intent-loss refusal fails.'
    unmatched:
      - 'Only inside the test, not in its output: the atomic commit, one reconcile, and the hold after database loss.'
      - 'Not run by this command: removing the intent-loss refusal.'
  - id: "2"
    class: host
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: '(cd loopadmin && test -n "$ASSAY_TEST_POSTGRES_DSN" && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestJournalIncarnationPaused$'' ./journal/... > "$o" && grep -F -- ''--- PASS: TestJournalIncarnationPaused '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestJournalIncarnationPaused \('}
    text: 'Parent row 7: exit 0; named PASS. Real disposable PostgreSQL backup restored with missing/mismatched protected incarnation stays paused until trusted rotation and confirmed group stop; mismatched-activation auto-resume fails.'
    unmatched:
      - 'Only inside the test, not in its output: paused until rotation and confirmed stop.'
      - 'Not run by this command: resuming on a mismatched activation.'
  - id: "3"
    class: ci
    tags: [mutation]
    run: '(cd loopadmin && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestNoEmbeddedJournalEngine$'' ./journal/... > "$o" && grep -F -- ''--- PASS: TestNoEmbeddedJournalEngine '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestNoEmbeddedJournalEngine \('}
    text: 'Parent row 8: exit 0; named PASS. All loopadmin package dependency closures reject SQLite/other embedded engines and workflow; an independently planted embedded import fails the named guard.'
    unmatched:
      - 'Only inside the test, not in its output: the dependency closures without an embedded engine.'
      - 'Not run by this command: a planted embedded import.'
  - id: "4"
    class: host
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: '(cd loopadmin && test -n "$ASSAY_TEST_POSTGRES_DSN" && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestLoopAdminLaunchBudgetBrake$'' ./journal/... > "$o" && grep -F -- ''--- PASS: TestLoopAdminLaunchBudgetBrake '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLoopAdminLaunchBudgetBrake \('}
    text: 'Parent row 9: exit 0; named PASS. Real disposable PostgreSQL: unreadable launch use refuses without child; repeated restarts cannot exceed the configured window budget; unavailable pacing estimate alone permits an otherwise admitted launch. Under-budget-on-unavailable mutation fails.'
    unmatched:
      - 'Only inside the test, not in its output: no child on unreadable use; restarts stay within the budget.'
      - 'Not run by this command: reading unavailable as under budget.'
      - 'Only inside the test: an unavailable pacing estimate alone still lets an otherwise admitted launch go ahead.'
  - id: "5"
    class: host
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: '(cd loopadmin && test -n "$ASSAY_TEST_POSTGRES_DSN" && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestJournalPassiveRestore$'' ./journal/... > "$o" && grep -F -- ''--- PASS: TestJournalPassiveRestore '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: real fixture backup/restore retains unknowns, pauses, limits, usage completeness and artifact identity. Missing/corrupt referenced artifact, rolled-back allowance and auto-launch-on-restore mutations each fail. Nothing restores an operational database.
  - id: "6"
    class: ci
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && statusgen --root . --consumers --brief graph-execution/41 --delivery c390a492abceafc7b6d8ac993296216cbf3ca8c5 --base 802417f24038d39f96854886bfaf1fa852e76304 > "$o" && cat "$o" && grep -Fx -- ''summary: 6 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing'' "$o" && grep -F -- ''  UNCHECKED     loopadmin/go.mod:'' "$o" && test "$(git diff --name-only 52f341a6e0dc25f7cdc915377f3e9ce6728df746 68226ab892b50587b7facea49975900f79ebf9db -- loopadmin/go.mod)" = loopadmin/go.mod && grep -F -- ''  UNCHECKED     loopadmin/go.sum:'' "$o" && test "$(git diff --name-only 52f341a6e0dc25f7cdc915377f3e9ce6728df746 68226ab892b50587b7facea49975900f79ebf9db -- loopadmin/go.sum)" = loopadmin/go.sum && grep -F -- ''  UNCHECKED     ci/staged-workflows/loopadmin.yml:'' "$o" && test "$(git diff --name-only 802417f24038d39f96854886bfaf1fa852e76304 c390a492abceafc7b6d8ac993296216cbf3ca8c5 -- .github/workflows/ci.yml)" = .github/workflows/ci.yml && test "$(git diff --name-only 802417f24038d39f96854886bfaf1fa852e76304 c390a492abceafc7b6d8ac993296216cbf3ca8c5 -- .github/workflows/loopadmin-journal.yml)" = .github/workflows/loopadmin-journal.yml)'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: only with six corroborated claims, zero disproved claims and the three named historical unchecked entries. Both module pins changed in the earlier journal delivery. The two promoted workflow paths changed in this delivery. Missing objects, changed counts or a missing path fail closed.
  - id: "7"
    class: host
    tags: [mutation]
    run: '(cd loopadmin && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off env -u ASSAY_TEST_POSTGRES_DSN go test -count=1 -timeout 90s -v -run ''^TestJournalFixtureDisposability$'' ./journal/... > "$o" && grep -F -- ''--- PASS: TestJournalFixtureDisposability '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestJournalFixtureDisposability \('}
    text: 'Task 6: exit 0; named PASS with no DSN and no server. The fixture refuses a non-loopback host, a database other than `postgres`, a missing password and any extra setting; drops only a database carrying its own marker and retains one with a missing or foreign marker; `String()` and every refusal omit the password; `PG*` variables are scrubbed. Mutation: accept a non-loopback DSN; the named test fails.'
    unmatched:
      - 'Only inside the test, not in its output: each refusal, the marker rule and no password in any message.'
      - 'Not run by this command: accepting a remote database.'
      - 'Only inside the test: the PG* variables are scrubbed.'
  - id: "8"
    class: host
    tags: [flow, mutation]
    env: service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN
    run: '(cd loopadmin && test -n "$ASSAY_TEST_POSTGRES_DSN" && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -timeout 90s -v -run ''^TestJournalRuntimeGrants$'' ./journal/... > "$o" && grep -F -- ''--- PASS: TestJournalRuntimeGrants '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestJournalRuntimeGrants \('}
    text: 'Option 1 on #7549: exit 0; named PASS. Real disposable PostgreSQL: the migration owner owns every journal object; a login holding only the runtime role writes its process records, and the database refuses (SQLSTATE 42501) its update, delete and truncate of launch rows, every write to budgets and limits, its other out-of-grant updates and deletes, and DDL in the schema; the ledger and budgets are unchanged after. Granting the runtime role ledger update and delete, budget writes or schema create each fails the named test.'
    unmatched:
      - 'Only inside the test, not in its output: each forbidden write refused with SQLSTATE 42501.'
      - 'Not run by this command: each widened grant.'
  - id: F1
    class: model
    target: 'Do checks 1, 2, 3, 4, 7 and 8 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: Removing intent-loss refusal fails. Check 2: mismatched-activation auto-resume fails. Check 3: an independently planted embedded import fails the named guard. Check 4: Under-budget-on-unavailable mutation fails. Check 7: Mutation: accept a non-loopback DSN; the named test fails. Check 8: Granting the runtime role ledger update and delete, budget writes or schema create each fails the named test. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F2
    class: model
    target: 'Does check 5 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 5: Missing/corrupt referenced artifact, rolled-back allowance and auto-launch-on-restore mutations each fail. Nothing restores an operational database. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 41 — Persist loop-admin journal and recovery in PostgreSQL

## Context

files:
- `loopadmin/journal/`
- `loopadmin/journal/migrations/`
- `loopadmin/testdata/supervisor/`
- `loopadmin/go.mod`
- `loopadmin/go.sum`
- `loopadmin/README.md`
- `docs/loop-admin.md`
- `docs/contracts.md`
- `changelog/graph-execution-41-journal.md`
- `ci/staged-workflows/loopadmin.yml`
- `tools/desk/internal/deskkit/citrigger_test.go`
- `docs/streams/decisions/DR-graph-exec-41.md`
- `.github/workflows/ci.yml`
- `.github/workflows/loopadmin-journal.yml`

facts: Relationship to open draft PR #5935 (`loopadmin/journal`, branch feat/assay--graph-execution--26-journal): that draft implements a journal increment of graph-execution/26 (#5492) covering parent Verify rows 6, 7 and 8, which is the same ground as this child. This brief does not claim, replace or close #5935 and does not change it. If #5935 merges, the implementation owner of this child records it as the delivery of the rows it covers and reconciles this child's remaining scope against it; if it does not, this child stays the owner. Either way the acceptance rows below are unchanged and need independent verification. No journal or migrations existed on main when this split was authored. At authoring, loopadmin had only its perfrec module dependency; the /40 runner move (merged PR #5903) has since added `golang.org/x/sys` and `golang.org/x/term` to `loopadmin/go.mod`, so this child's new dependencies (pgx, Goose) are additions to that three-entry requirement set, not to a perfrec-only one. The selected PostgreSQL access/pool is pgx and migration engine is Goose; catalogue selection is not version admission. The workflow foundation delivered by /36 owns a different schema/ledger and explicitly excludes loopadmin persistence; loopadmin must not import workflow. `spec/operator-incarnation-v1.md` supplies a protected source contract and passive records, not installed custody or a production incarnation source. Delivery record (pickup at 769e2a8b3): #5935 merged (merge 68226ab89). Main now carries `loopadmin/journal` with migration `00001_journal.sql` (activation, invocation, receipt and append-only event tables in the `loopadmin` schema, version table `loopadmin.journal_schema`), operator-only `Migrate` and `Activate`, the runtime `Open`/`Gate`/`Intend`/`Reconcile`/`Pending`/`Append`, pgx v5.12.0 and Goose v3.29.0 in `loopadmin/go.mod`, and the promoted workflow `.github/workflows/loopadmin-journal.yml` that runs `TestJournalSharedStoreRestart` and `TestJournalIncarnationPaused` against a disposable PostgreSQL service. The selectors of rows 1, 2 and 3 name tests that exist on main; whether each meets its row's Expect is the independent verifier's call, not this record's. Not on main, and owned by this child: Task 1's privilege boundary; Task 2's typed limit, usage-completeness, checkpoint, referenced-artifact and profile-reservation records; Task 3's shared-capacity admission and launch-consumption ledger (row 4); Task 4's restore-provenance input; Task 5's passive backup/restore inventory (row 5); Task 6's fixture disposability rules (row 7; the delivered fixture checks neither the admin database, the setting allowlist nor a database marker); the process-fact owner row in `docs/contracts.md`, `docs/loop-admin.md` (planned), the staged CI job for the new DSN rows and its trigger registry. The design for that remainder is `DR-graph-exec-41`, decided under `## Human decision` on this brief's own decision issue #7549 (`decision-issue: 7549`), while #5492 stays the surface for the complete /26 promise. The driver ruled option 1, enforced grants: this brief's `ruling:` links the first ruling comment, which names this brief, and the design record's `ruling:` links the second, which names `DR-graph-exec-41`. The implementing PR #7545 delivers Tasks 1 to 6 on that design and adds Verify row 8 for the grants. The CI change for the new DSN rows was staged under `ci/staged-workflows/` (`ci.yml` and `loopadmin-journal.yml`) and a maintainer promoted it on the same PR, with the trigger-registry mirror in `tools/desk/internal/deskkit/citrigger_test.go`. Once both files were live, the PR removed the two staged twins, their `.pending` files and their staging README entry, so `ci/staged-workflows/` holds no copy of either workflow.

layering: Keep process-fact SQL and explicit migrations in loopadmin/journal, with typed process records and an injected protected operator-incarnation source. Operator backup/restore and activation are separately authorized adapters; no source chooses a restored SQL record as current authority. Use the selected PostgreSQL/migration libraries; no embedded fallback, copied workflow ledger or custom database driver/migration engine.

design-fit:
- owner: loopadmin/journal for process facts; existing operator-incarnation contract for current protected identity
- contract: spec/operator-incarnation-v1.md; add the process-fact owner to the existing docs/contracts.md index rather than creating another register
- retires: no earlier delivered control; this is the remaining parent scope
- weight: no new command/flag/refusal counts are ratified by authoring; the implementation must measure its exact delta, keep additions in the canonical owner and explain each positive dimension. No new scheduler, work store, alternate engine or credential broker is permitted.
- why-add: Process identity, consumed allowance and unknown launches must survive crashes and restored data before a shared supervisor can safely reuse the runner.

single-point-of-failure: the journal-admitted invocation boundary; protected operator incarnation and the adapter/caller authority fence remain independent and are exercised with direct bypass fixtures.

## Human decision

The question is which design to accept for the rest of the loop-admin execution journal: the part that keeps, across crashes, restarts and restored backups, what was launched and how much launch allowance has been spent. An earlier merged change delivered the journal's base. A launch intent and its receipt commit together before a child starts, a receipt the journal has lost holds the request as unknown instead of relaunching it, a missing or mismatched operator incarnation holds the journal paused, and no embedded database engine may enter the module. This change proposes the remainder and implements none of it until you rule.

**Ruled: option 1, accept with enforced grants.** The driver's [ruling on #7549](https://github.com/medici-finance/assay/issues/7549#issuecomment-7137047813) chose option 1 for this brief, and a [second ruling](https://github.com/medici-finance/assay/issues/7549#issuecomment-7137425358) approved `DR-graph-exec-41` under option 1 by name. Verify row 8 is the grants row option 1 adds. The text below is the question as it was put.

Under the proposed design, a new forward-only migration adds typed records for admitted limits, usage completeness, checkpoints, referenced artifacts and shared profile reservations, plus an append-only ledger of consumed launches. Admission reads a profile's window budget and the launches already recorded in that window under one database lock shared by every caller, and records the new launch in the same transaction. A missing budget, or a count that cannot be read or verified, refuses the launch. A pacing estimate derived from recorded launches may delay a launch but never refuses one on its own. A restored database never grants fresh allowance: restore provenance supplied from outside the database is compared with the current operator incarnation, and a restored journal stays paused until the operator rotates the incarnation and confirms the old execution group stopped. Passive backup and restore carry an inventory of referenced artifacts with their digests, and a missing or corrupt artifact holds the journal. The test fixture accepts only a loopback server's admin database, drops only databases that carry its own marker, keeps the database password out of every printed value and error, and clears inherited PostgreSQL environment variables.

The choice that needs you is who may change the records that decide how much may still be launched: the consumed-launch rows, and the profile budgets and admitted limits that admission reads beside them. If the database role the runtime connects as can update or delete consumed-launch rows, or raise a budget or limit, anyone holding that role can quietly hand back spent allowance, and no passing test would show it.

Options:
1. **Accept with enforced grants (recommended).** A separate migration-owner role makes every schema change. The runtime role cannot change the schema and may only insert and read consumed-launch rows, never update or delete them. It may only read profile budgets and admitted limits; changing a budget is an operator act under the migration owner or another operator role. A new Verify row is added to this brief, with a fixture that proves the runtime role's ledger update and delete, and its budget and limit writes, are all refused. Implementation then proceeds on this design; independent verification and final acceptance stay separate human-gated steps.
2. **Accept with the cell's application role trusted.** One role does everything, as today. In-place tampering with consumed-launch rows, budgets or limits by that role is declared out of scope and recorded as an open limit, and no grants check is added. Implementation then proceeds on that basis.
3. **Accept with changes.** Name the change, for example a different lock scope, a different restore-provenance source or another grant split. The design record is revised to it and comes back for a ruling before implementation.
4. **Hold.** The item stays at its current status, the design record stays unapproved, and nothing beyond the delivered base is built.

Default if no answer: none — blocks until answered

With no answer, nothing moves: the design record stays a proposal, the item stays at its current status, and no part of the remainder is implemented.

## Read first

- [Parent contract](brief-26-shared-loop-admin.md), version 10, including all amendments and its unchanged acceptance table.
- [Task workflow program](task-workflow-program.md), [structured input](work-input-amendment.md) and [stream routing](README.md).
- [Library ownership](../../library-first.md), [Go engineering](../../go-engineering.md), [semantic owners and controls](../../contracts.md).
- [R2 target and amendment ownership](../../proposals/non-ci-architecture/20-amendment-manifest.md), [operator incarnation](../../../spec/operator-incarnation-v1.md).
- [Implementation pickup](../../../plugins/assay/references/implementation-pickup.md); re-establish current source and active claims before effects.

## Ground rules

- This is a proposed split of graph-execution/26. Its parent remains the complete acceptance contract; this authoring does not deliver it or change its prerequisites, gate, Task, Verify or Evidence.
- Work offline in an owned branch. No operational database, provider/model call, image launch, service activation, live desk migration, release, workflow dispatch, merge or ready flip.
- Real PostgreSQL checks use only an explicitly owned disposable fixture. Missing fixture configuration fails its row; no self-skip, ambient database discovery or local embedded substitute.
- Preserve one canonical work identity and claim authority. No effect credential or operator administration in launch code. No credentials in packets, errors, artifacts or logs.
- Retain every existing independent guard and mutation. A control relocation must carry its consumer flow and negative control; any security weakening stops for the human.
- Stop at implemented behind a draft PR; independent verification and the human gate own acceptance. Record before/after weight and fail-first evidence as required by the worker kit.

## Task

1. Complete exact-version pgx/Goose dependency-risk records before manifest additions. Reuse the selected libraries and repository disposable-PostgreSQL fixture discipline without importing workflow, its store or domain tables. Retain one engine in the cell database with a separate loopadmin schema, forward-only migrations and version table; explicit migration ownership, no automatic operational DDL. The design record owed at pickup states the database privilege boundary: either it records the cell application role as trusted, with in-place tampering of consumption rows out of scope, or it specifies the grants (no DDL for the runtime role, no UPDATE or DELETE on the launch-consumption ledger, a separate migration owner) and adds a fixture row that checks them.
2. Define typed process records keyed by caller namespace, invocation and owner generation: stable request identity, intent/receipt, lifecycle/cancel state, admitted immutable limits, usage completeness, checkpoints, referenced artifacts and shared profile reservations. Persist intent and the journal admission receipt in one transaction before the provider starts. Provider acknowledgment arrives later and is reconciled by stable identity; separate caller-intent commits remain separate. Do not claim an external provider joins the SQL transaction.
3. Implement atomic shared-capacity admission and fail-closed durable launch-count consumption, scoped to the approved profile and time window, across callers/processes. Unknown, unreadable or unverifiable consumption and missing budget refuse. Restart, backup rollback, database loss or passive restore never create fresh allowance or authorize another unknown request. Derive best-effort pacing from recorded launches rather than a cached count; an unavailable seeded pacing estimate alone cannot refuse an otherwise admitted launch. Do not relax hard limits or confuse pacing with the launch brake.
4. Check independently protected current incarnation against activation before admission and receipt delivery, including key/cell/owner/generation, pause, stop confirmation and restore provenance required by the canonical contract. Mismatch, missing source/record or uncertain old group starts paused. Rotation and confirmed group stop are trusted operator acts outside this runtime. Journal data cannot prove its own freshness after a joint database/control restore.
5. Implement passive database backup/restore with referenced-artifact inventory and integrity checks, preserving spend, limits, pauses, unknown launch/cancel states and checkpoints. Restore cannot resume or launch; absent/corrupt artifacts, incomplete ownership or incarnation evidence hold. No deletion of durable data or operational restore is authorized by this source work.
6. Deliver real disposable PostgreSQL restart/deletion/rollback/restore, transaction, concurrency and incarnation fixtures. An unset explicit DSN fails, never skips; injected fake stores are not the SQL evidence. Loopadmin cannot import `workflow/internal/pgtest`, so it re-implements that fixture's disposability rules and keeps every one: (a) accept only a literal-loopback DSN with user, password and port, the `postgres` admin database, and no settings beyond `sslmode=disable` and a bounded `connect_timeout`; (b) create and drop only a uniquely named database that carries the fixture's own marker, and retain any database whose marker or owner does not match; (c) redact the configuration from `String()`, and keep the DSN password out of every error; (d) scrub `PG*` variables from the test and child environment. Row 7 checks these rules without a DSN. Add the no-embedded/no-workflow closure guard with planted import controls. Prepare the dedicated CI/fixture job and all actual cross-module triggers for human promotion where needed; document exact fixture prerequisites and scrubbed failures.

## Interface contract

Keep process-fact SQL and explicit migrations in loopadmin/journal, with typed process records and an injected protected operator-incarnation source. Operator backup/restore and activation are separately authorized adapters; no source chooses a restored SQL record as current authority. Use the selected PostgreSQL/migration libraries; no embedded fallback, copied workflow ledger or custom database driver/migration engine. Caller identity, invocation and current generations remain attached to every typed state, receipt and evidence item. Unknown stays unknown; process success is never work acceptance.

## Verify

The parent-row number in Expect identifies the unchanged obligation this child implements. These tests are prospective deliverables, not observed results. Preserve the original named selectors even where their existing contract names exceed the worker naming preference. Use targeted bounded package runs in the worker; CI owns the full matrix.

Row 6 uses the immutable journal and grants deliveries named in the delivered changes. It checks each relevant path against the commit that carried it. The runner needs local Git history for both ranges.


## Pre-mortem and dispatch checks

A verifier exports a DSN for a cell database and the deletion/restore fixtures run against it: rows 1, 2, 4, 5 and 8 open PostgreSQL only through the Task 6 fixture, whose loopback, admin-database and marker rules row 7 checks without a DSN. Acknowledgment is treated as a cross-system transaction: row 1 crash boundary. Independent caller processes double-reserve: real concurrent SQL admission in row 4. A joint restore authenticates itself: rows 2/5 use a protected current source and external restore provenance. Unavailable usage becomes zero: row 4 mutation. A fake or ambient database masquerades as PostgreSQL evidence: explicit fixture setup plus all DSN-gated rows.

Rows discriminate through the named production mutations; every claimed fact is source-pinned above. Final design adequacy, the mandatory custody API and source/fixture fidelity are independent review obligations, not presence checks. All four parent risk flags and its human gate are conserved. This split authors no runtime profile or operational permission.

## Evidence

<!-- A non-implementer records actual command, exit, named result, immutable subject/environment and date. No prospective row is claimed passed by authoring. -->

Verification-Attestation: medici-finance/assay#7642 run=c5e909c6410e5f00e53561a80dd5bf5b5ae0105e3e17af95648a893341181001 source=b03d8dace34d491cf14b46e9d9d96243a7a3b752 brief=docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:007edb0104afa72e62bfc880083c700fecec91a78f95c845b3652ce5953c6cae
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7642 run=c5e909c6410e5f00e53561a80dd5bf5b5ae0105e3e17af95648a893341181001 source=b03d8dace34d491cf14b46e9d9d96243a7a3b752 brief=docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c5e909c6410e5f00e53561a80dd5bf5b5ae0105e3e17af95648a893341181001 source=b03d8dace34d491cf14b46e9d9d96243a7a3b752 tree=sha256:007edb0104afa72e62bfc880083c700fecec91a78f95c845b3652ce5953c6cae witness=sha256:68e531918b5ff0735544760d7290dfbee3a64b5eee117d2f41e185a53079d4ed opened=2026-11-25T01:47:01Z closed=2026-11-25T01:53:02Z before=receipt after=check-verifier

**VERIFY: BLOCKED** — 2 of 8 rows witnessed pass (row 3 in the container-netns bracket, row 7 on the host, both fail-first red at base and pass at head); rows 1, 2, 4, 5 and 8 could-not-run because admission removes ASSAY_TEST_POSTGRES_DSN; row 6 could-not-run (check:ci on a darwin host, and the container lane has no git metadata for this home). No admitted obligation was observed failing.

Verifier record (non-implementer; Date: 2026-11-25; Runner: assay-verifier-app[bot] @ b03d8dace34d; model claude-opus-5-5, tier strong; statusgen and desk tools v1.0.94; git 2.56.1; go1.27.4). Admission: deskdispatch --check-verifier exited 0 before any row, binding run c5e909c6410e at source b03d8dace34d491cf14b46e9d9d96243a7a3b752 with attestation medici-finance/assay#7642. Implementation delivery: medici-finance/assay#7545, merge c390a492abceafc7b6d8ac993296216cbf3ca8c5, first parent 802417f24038d39f96854886bfaf1fa852e76304, an ancestor of refs/remotes/origin/main. These were exported as ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA for row 6, and c390a492abce was the delivering commit for the host fail-first run. The selector of row 3 names a test that medici-finance/assay#5935 delivered (merge 68226ab892b50587b7facea49975900f79ebf9db; the brief's delivery record names it). That test already exists at 802417f24038, so a fail-first against c390a492abce cannot discriminate row 3. The bracketed container run therefore named 68226ab892b5 as the delivering commit, and the test is red at its first parent 52f341a6e0dc.

Container lane: verify-runner v1.0.94, image sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a, linux/arm64, network none, module cache sha256:7f8fa9800956. Bracket 1 (row 3) opened 2026-11-25T01:47:01Z and closed 2026-11-25T01:53:02Z. Its bracket-digest verdict is match, witness sha256:68e531918b5f. That witness is the bracketed block above. Bracket 2 ran row 6 alone, opened 2026-11-25T01:54:51Z and closed 2026-11-25T02:04:38Z with bracket-digest verdict match. Row 6 exited 128 there: the home is a linked worktree, and its git directory is not inside the mounted tree. A diagnostic in the same image printed "fatal: gitfile does not point to a valid repository" for the row's own merge-base step. That witness is an environment fault: it observes no property of the deliverable, so it was discarded and is not landed here.

Supplemental, no acceptance credit (Date: 2026-11-25; Runner: assay-verifier-app[bot] @ b03d8dace34d). These were run outside admission, and none of them discharges an original row.
- Rows 1, 2, 4, 5 and 8: each row's exact command ran in the verify-runner image above. The DSN pointed at a disposable postgres:17-alpine (sha256:cdef2be34fbb) on 127.0.0.1. The database and the test container shared only one network-none loopback namespace, the data directory was a tmpfs, the password was a fresh random value, and the server was removed after the run. Each row exited 0 with its named PASS line: TestJournalSharedStoreRestart (0.15s), TestJournalIncarnationPaused (0.51s), TestLoopAdminLaunchBudgetBrake (0.11s), TestJournalPassiveRestore (0.12s) and TestJournalRuntimeGrants (0.16s). The repository workflow pins postgres 18.6 instead, so this probe does not stand in for that server version.
- Row 6: the exact command ran on the host with the full environment, at 2026-11-25T02:05:34Z. It exited 1 and printed "summary: 6 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing". Three consumers entries came back UNCHECKED: loopadmin/go.mod and loopadmin/go.sum, which the c390a492abce diff does not touch (medici-finance/assay#5935 added pgx and Goose), and ci/staged-workflows/loopadmin.yml, which the diff does not touch (the staged files were ci.yml and loopadmin-journal.yml, both since promoted). The row's Expect says none unchecked, and its grep needs 0 unchecked. An admitted run on a Linux runner is expected to fail row 6 unless those three entries are reconciled with the split delivery. This is a finding for the brief's consumers routing. It discharges nothing and is not counted as an observed acceptance failure.

Attempts: attempt 1, the row 3 container bracket, ran from 2026-11-25T01:51:49Z to 2026-11-25T01:52:44Z, rows_run 1. Attempt 2, the host verifyrun of rows 1, 2, 4, 5, 6, 7 and 8, ran from 2026-11-25T01:53:16Z to 2026-11-25T01:53:34Z, rows_run 7. Attempt 3, the row 6 container bracket, ran from 2026-11-25T02:03:59Z to 2026-11-25T02:04:26Z, rows_run 1, and was discarded as an env-fault (linked-worktree git directory absent in the container). A start that was refused before any row (a misplaced witness flag) is not an attempt.

Risk-bearing values (risk irreversible: yes). Enumeration covered the 802417f24038..c390a492abce diff under loopadmin: migrations/00002_ledger.sql, ledger.go, restore.go, incarnation.go, journal.go and fixture_test.go, together with the brief's Deliverables. Ranked by what is lost if the value is wrong:
1. GRANT SELECT, INSERT ON loopadmin.launch TO loopadmin_runtime @ loopadmin/journal/migrations/00002_ledger.sql:136. If UPDATE or DELETE were granted, a runtime could erase spent allowance, and the launches that follow cannot be undone.
2. GRANT SELECT ON loopadmin.profile_budget and GRANT SELECT ON loopadmin.profile_limit TO loopadmin_runtime @ 00002_ledger.sql:134-135. A write grant would let a runtime raise its own budget.
3. used >= max refusal @ loopadmin/journal/ledger.go:101, over the window launched_at > at - window_seconds * interval '1 second' @ ledger.go:90, with at = clock_timestamp() read after pg_advisory_xact_lock @ ledger.go:70 and ledger.go:85. An off-by-one here admits one extra launch per window.
4. unknown > 0 refusal @ ledger.go:98. Usage that is unknown must never count as zero.
5. GRANT SELECT, INSERT, UPDATE (state, updated_at) ON loopadmin.invocation @ 00002_ledger.sql:131, and GRANT SELECT, UPDATE (paused, recorded_at) ON loopadmin.activation @ 00002_ledger.sql:130.
6. Restore fence: the empty-provenance refusal r.SnapshotRef == "" || r.IncarnationID == "" || r.KeyRef == "" @ loopadmin/journal/incarnation.go:46, and the equality refusal cur.ID == r.IncarnationID || cur.KeyRef == r.KeyRef @ incarnation.go:49. Passive restore sets paused = true @ loopadmin/journal/restore.go:78.
7. Budget bounds: CHECK (window_seconds > 0) @ 00002_ledger.sql:36, CHECK (max_launches >= 0) @ 00002_ledger.sql:37, and the SetBudget refusal b.Window < time.Second || b.Window%time.Second != 0 || b.Max < 0 @ ledger.go:180. Artifact digest CHECK (digest ~ '^sha256:[0-9a-f]{64}$') @ 00002_ledger.sql:88.
8. Reversible knobs, ranked last with no derivation needed: admissionLockID = 0x6c6f6f7061646d69 @ ledger.go:14 and migrationLockID = 0x6c6f6f7061646d6e @ loopadmin/journal/migrate.go:26 (the two are distinct). Lock timeouts WithLockTimeout(1, 10) @ migrate.go:79. The config bound c.Timeout > time.Minute @ loopadmin/journal/config.go:89. The pacing estimate window/max @ ledger.go:112, which never refuses. Fixture markerPrefix = "loopadmin-journal-fixture/" @ loopadmin/journal/fixture_test.go:30.

RISK-VALUE: DERIVED — launch_runtime_grant = SELECT, INSERT @ loopadmin/journal/migrations/00002_ledger.sql:136 — DR-graph-exec-41 accepts option 1 on medici-finance/assay#7549, under which the runtime "may only read and insert launch ... rows" and "may never update or delete a ledger row". REVOKE ALL ON SCHEMA loopadmin FROM PUBLIC (line 127) and owner-only ALTER ... OWNER (lines 110-121) leave no other path. Insert-only is exactly the append-only ledger the record requires.
RISK-VALUE: DERIVED — budget_limit_runtime_grant = SELECT @ loopadmin/journal/migrations/00002_ledger.sql:134 — the same accepted option forbids the runtime to "write a budget or limit". SELECT is the minimum that admit() needs to read window_seconds and max_launches (ledger.go:74), and line 135 grants profile_limit SELECT only.
RISK-VALUE: DERIVED — window_refusal = used >= max over launched_at > at - window_seconds @ loopadmin/journal/ledger.go:101 — the gate-why requires that restarts never exceed the window budget. Counting the launches in the half-open interval (at - window, at] and refusing when the count is already max lets through at most max launches in any window of that length. A launch exactly window_seconds old ages out, so there is no double count at the boundary. The count is read under one database-wide pg_advisory_xact_lock (ledger.go:70), the insert happens in the same READ COMMITTED transaction, and at is read after the lock, so two concurrent callers cannot both spend the last unit. max_launches = 0 refuses every launch, which acts as a brake, and the CHECK at 00002_ledger.sql:37 admits that value deliberately.
RISK-VALUE: DERIVED — unknown_refusal = unknown > 0 @ loopadmin/journal/ledger.go:98 — DR-graph-exec-41 accepts that "Unknown, unreadable or unverifiable usage refuses a launch". Any invocation of the profile in state 'unknown' therefore refuses, and every read error on lines 79, 86 and 96 is joined with ErrUsageUnknown, so an unreadable count never becomes zero.
RISK-VALUE: DERIVED — invocation_activation_runtime_update = UPDATE (state, updated_at) / UPDATE (paused, recorded_at) @ loopadmin/journal/migrations/00002_ledger.sql:131 — the accepted option lets the runtime "update only the invocation state and the activation pause", and these column lists hold nothing beyond that and its timestamps. A column grant cannot constrain the direction of a write: the runtime role can set paused = false or move an invocation out of 'unknown'. The restore and incarnation fence does not rest on these columns, because Gate checks the protected incarnation and its RestoredControls outside the database (next line). Whether reconcile-only transitions out of 'unknown' should be enforced in SQL is a reviewer question for the human gate. It does not depart from the ruled design.
RISK-VALUE: DERIVED — restore_fence = r.SnapshotRef == "" || r.IncarnationID == "" || r.KeyRef == "" and cur.ID == r.IncarnationID || cur.KeyRef == r.KeyRef @ loopadmin/journal/incarnation.go:49 — spec/operator-incarnation-v1.md defines CheckNotRestored to refuse "a current incarnation whose identity or key reference equals the restored one" and to refuse "incomplete provenance". Line 46 refuses on any empty field and line 49 on either equality. A source error refuses the same way (ErrPaused), and a restore can resume only after the operator rotates both the identity and the key.
RISK-VALUE: DERIVED — budget_bounds = window_seconds > 0, max_launches >= 0, and Window < time.Second || Window%time.Second != 0 || Max < 0 @ loopadmin/journal/ledger.go:180 — the window is stored as whole seconds (bigint window_seconds), so a sub-second or fractional window would be truncated silently, and refusing it keeps the value the Go side checks equal to the value the database stores. A negative budget has no meaning, while zero is the brake. The database CHECKs at 00002_ledger.sql:36-37 repeat these bounds for writers that bypass SetBudget.
RISK-VALUE: DERIVED — artifact_digest = '^sha256:[0-9a-f]{64}$' @ loopadmin/journal/migrations/00002_ledger.sql:88 — a SHA-256 digest is 32 bytes, which is 64 lowercase hex characters. The regex is anchored at both ends, so restore's referenced-artifact identity cannot be a prefix or a different algorithm.


### Verification run 2026-12-03 (attestation medici-finance/assay#8264, source f81e6339b165)

Host witness, rows 1, 2, 4, 5, 6, 7, 8 (statusgen v1.0.97 verifyrun --fail-first --delivering-commit c390a492abce --base 802417f24038, darwin-arm64):

Verification-Attestation: medici-finance/assay#8264 run=9df04df958fbf6d65e8f6e28891e84df2f5976bf689ced86a56d99a6ef449a65 source=f81e6339b1655465547cccd5832ad14bfb3b7430 brief=docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md model=claude-opus-5-5 tier=strong

Container witness, row 3 (closed container-netns bracket, --fail-first --delivering-commit 68226ab892b5 --base 52f341a6e0dc --history-pack):

Tree-Digest: sha256:6ad84e492a3eb78357e58edad5b184de2b9b1ed86df6013d61012a1a1d042ece
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8264 run=9df04df958fbf6d65e8f6e28891e84df2f5976bf689ced86a56d99a6ef449a65 source=f81e6339b1655465547cccd5832ad14bfb3b7430 brief=docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=9df04df958fbf6d65e8f6e28891e84df2f5976bf689ced86a56d99a6ef449a65 source=f81e6339b1655465547cccd5832ad14bfb3b7430 tree=sha256:6ad84e492a3eb78357e58edad5b184de2b9b1ed86df6013d61012a1a1d042ece witness=sha256:46560f9adcd7c355b52fc55166a592ca64f64d6ba8deff2bca3bfb028bb44655 opened=2026-12-03T16:52:03Z closed=2026-12-03T16:58:38Z before=receipt after=check-verifier

**VERIFY: BLOCKED** — 2 of 8 rows pass (3, 7); rows 1, 2, 4, 5, 8 could-not-run (no admitted PostgreSQL lane on this host); row 6 could-not-run (check:ci needs unshare --net, host is darwin). No admitted obligation observed failing. Irreversible: Evidence only, lifecycle unchanged for the human gate.

Verifier notes:

- PostgreSQL lane: not available. Rows 1, 2, 4, 5 and 8 need ASSAY_TEST_POSTGRES_DSN pointing at the brief's qualified disposable fixture (the postgres:18.6 service in the loopadmin-journal workflow). Probe: statusgen verifyrun --rows 1 --dry-run exit 2, refusal "the row reads ASSAY_TEST_POSTGRES_DSN, which an admitted run removes from every row's environment, so it cannot run as written here." statusgen v1.0.97 offers no admitted PostgreSQL lane on this host. No other database was started or substituted; no ambient DSN was used. Each DSN row is could-not-run for that reason.
- Row 6 (amended check:ci consumers row): could-not-run in admission, refusal "check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses unshare --net, a Linux facility, and this host is darwin." The container lane cannot serve it either: head commands run on the mounted home, whose linked-worktree git directory is outside the mount (the 2026-11-25 exit 128). Supplemental, outside admission, no credit: the exact row 6 command run on the host in the verifier git env at f81e6339b165 exits 0; key line "summary: 6 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing", with the three UNCHECKED lines for loopadmin/go.mod, loopadmin/go.sum and ci/staged-workflows/loopadmin.yml and all four git-diff assertions holding. The amended definition now matches the split delivery (the 2026-11-25 supplemental exited 1 on the old definition). A Linux admitted run is expected to pass row 6; this observation is not that run.
- Fail-first: row 7 red at base 802417f24038 (rc=1, TestJournalFixtureDisposability absent at base), pass at head. Row 3 red at base 52f341a6e0dc (rc=1, journal package absent: "lstat ./journal/: no such file or directory"), pass at head. Rows 1, 2, 4, 5, 6, 8 unproven at base (could not run there).
- Bracket (row 3): opened 2026-12-03T16:52:03Z, closed 2026-12-03T16:58:38Z, tree sha256:6ad84e492a3e, witness sha256:46560f9adcd7, bracket-digest verdict=match. Credit probe: credit=could-not-check (the witness is not yet inside a git work tree); credit is decided when the desk lands it. Image ghcr.io/medici-finance/verify-runner:v1.0.97 at digest sha256:06f160b2470a, --network none, read-only, module cache sha256:7f8fa9800956 read-only with GOPROXY=off, run as host uid:gid, Docker default seccomp profile.
- CI context, not a witness: the loopadmin-journal workflow (postgres:18.6 service) is green on main push runs at c390a492abce (run 45485678756), 68226ab892b5 (45302919294), 72420c4e5f07 (47122938854) and 509192d4 (47155338171, 2026-12-03). 72420c4e5f07 is an ancestor of the source, and loopadmin/journal plus the workflow are byte-identical between it and f81e6339b165. This is context only and credits no row.
- Attempts: (1) 16:47:52Z-16:48:02Z host --rows 1 --dry-run lane probe, uncredited; (2) 16:48:23Z-16:48:47Z host --rows 1,2,4,5,6,7,8 --fail-first --dry-run, uncredited (credit unchecked until landed); (3) 16:51:40Z-16:58:38Z container-netns bracket, row 3 --fail-first, uncredited (credit unchecked until landed). Supplemental row 6 host observation 16:59:01Z-16:59:06Z, outside admission, not an attempt.
- Admission re-check at end: deskdispatch --check-verifier rc=0, same binding run 9df04df958fb, source f81e6339b165; home tree clean throughout.

Risk-value enumeration (irreversible; values derived from source at f81e6339b165; loopadmin/journal unchanged since c390a492abce):

- RISK-VALUE: runtime grant on launch = SELECT, INSERT only — DERIVED loopadmin/journal/migrations/00002_ledger.sql:136
- RISK-VALUE: runtime grants on profile_budget, profile_limit = SELECT only — DERIVED loopadmin/journal/migrations/00002_ledger.sql:134-135
- RISK-VALUE: runtime column grants = activation UPDATE (paused, recorded_at); invocation INSERT, UPDATE (state, updated_at) — DERIVED loopadmin/journal/migrations/00002_ledger.sql:130-131
- RISK-VALUE: schema exposure = REVOKE ALL ON SCHEMA loopadmin FROM PUBLIC; objects owned by loopadmin_owner — DERIVED loopadmin/journal/migrations/00002_ledger.sql:127, :110-121
- RISK-VALUE: budget bounds = window_seconds > 0, max_launches >= 0; digest pattern ^sha256:[0-9a-f]{64}$ — DERIVED loopadmin/journal/migrations/00002_ledger.sql:36-37, :88, :102
- RISK-VALUE: admission serialization = pg_advisory_xact_lock(0x6c6f6f7061646d69) with clock_timestamp; window count launched_at > now - window seconds; unknown usage fails closed (ErrUsageUnknown); used >= max returns ErrBudgetSpent; pacing = window / max — DERIVED loopadmin/journal/ledger.go:14, :70, :85, :91, :98, :101-102, :112
- RISK-VALUE: budget validation = profile non-empty, window >= 1s and whole seconds, max >= 0 — DERIVED loopadmin/journal/ledger.go:180
- RISK-VALUE: incarnation fencing = snapshot, incarnation id and key ref required; reuse of current id or key ref refused; restore sets paused = true — DERIVED loopadmin/journal/incarnation.go:46, :49; loopadmin/journal/restore.go:78
- RISK-VALUE: migration lock = 0x6c6f6f7061646d6e, lock timeout (1, 10); config timeout capped at 1 minute — DERIVED loopadmin/journal/migrate.go:26, :79; loopadmin/journal/config.go:89
- RISK-VALUE summary: 9 DERIVED, 0 NAMED-NOT-DERIVED. Behavioural confirmation of the grant, budget and fencing values rests on rows 1, 2, 4, 5, 8, which could not run here.

### Verification run 2026-12-22 (attestation medici-finance/assay#9542, source 57c720984378)

Host witness, fail-first against 802417f24038 (rows 1, 2, 4, 5, 7, 8):

Verification-Attestation: medici-finance/assay#9542 run=12385fba63cd0a4dd54cf08835b9e382755e93a6114644f7443ae2ab1893277e source=57c72098437863d189825f5a2d5c0a4a7a7973a2 brief=docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md model=claude-opus-5-6 tier=strong

Container witness, fail-first against 52f341a6e0dc (row 3):

Tree-Digest: sha256:02d278e7d6b50a4fb8f1b0079661ceac086448f108dcdeaeaab6a8e940177b39
Container-Image: sha256:2d801f5d075f0ba89ad9170ff48323845cb74c5599e3ef3d552751309404a458
Module-Cache: sha256:9184360922fd1ac0f79d91df832e591483f0c0d017057b4d34678020f0ec94c9
Verification-Attestation: medici-finance/assay#9542 run=12385fba63cd0a4dd54cf08835b9e382755e93a6114644f7443ae2ab1893277e source=57c72098437863d189825f5a2d5c0a4a7a7973a2 brief=docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md model=claude-opus-5-6 tier=strong
Admission-Bracket: run=12385fba63cd0a4dd54cf08835b9e382755e93a6114644f7443ae2ab1893277e source=57c72098437863d189825f5a2d5c0a4a7a7973a2 tree=sha256:02d278e7d6b50a4fb8f1b0079661ceac086448f108dcdeaeaab6a8e940177b39 witness=sha256:7e9c7f0a79fab26b0637df7231e7921d996ce2bfb458bff750006e68a170198e opened=2026-12-22T03:42:35Z closed=2026-12-22T03:52:57Z before=receipt after=check-verifier

Container witness, fail-first against 802417f24038 (row 6):

Tree-Digest: sha256:02d278e7d6b50a4fb8f1b0079661ceac086448f108dcdeaeaab6a8e940177b39
Container-Image: sha256:2d801f5d075f0ba89ad9170ff48323845cb74c5599e3ef3d552751309404a458
Module-Cache: sha256:9184360922fd1ac0f79d91df832e591483f0c0d017057b4d34678020f0ec94c9
Verification-Attestation: medici-finance/assay#9542 run=12385fba63cd0a4dd54cf08835b9e382755e93a6114644f7443ae2ab1893277e source=57c72098437863d189825f5a2d5c0a4a7a7973a2 brief=docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md model=claude-opus-5-6 tier=strong
Admission-Bracket: run=12385fba63cd0a4dd54cf08835b9e382755e93a6114644f7443ae2ab1893277e source=57c72098437863d189825f5a2d5c0a4a7a7973a2 tree=sha256:02d278e7d6b50a4fb8f1b0079661ceac086448f108dcdeaeaab6a8e940177b39 witness=sha256:e637bf705b4097fe9fca6f463d947f4b30e8b1b00a90b004d7b3d5800d4dddb8 opened=2026-12-22T03:53:52Z closed=2026-12-22T04:30:23Z before=receipt after=check-verifier

Container acceptance witness under the approved record (rows 3 and 6):

Acceptance-Changes: 6=Command+Expect
Verification-Table: delivery=c390a492abceafc7b6d8ac993296216cbf3ca8c5 base=802417f24038d39f96854886bfaf1fa852e76304 original=802417f24038d39f96854886bfaf1fa852e76304
Acceptance-Transition: link=1 amendment=2e231c5fabb610a176875bd01015df38c18d45a4 approval=https://github.com/medici-finance/assay/issues/9507#issuecomment-7934464050

Tree-Digest: sha256:02d278e7d6b50a4fb8f1b0079661ceac086448f108dcdeaeaab6a8e940177b39
Container-Image: sha256:2d801f5d075f0ba89ad9170ff48323845cb74c5599e3ef3d552751309404a458
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9542 run=12385fba63cd0a4dd54cf08835b9e382755e93a6114644f7443ae2ab1893277e source=57c72098437863d189825f5a2d5c0a4a7a7973a2 brief=docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md model=claude-opus-5-6 tier=strong
Admission-Bracket: run=12385fba63cd0a4dd54cf08835b9e382755e93a6114644f7443ae2ab1893277e source=57c72098437863d189825f5a2d5c0a4a7a7973a2 tree=sha256:02d278e7d6b50a4fb8f1b0079661ceac086448f108dcdeaeaab6a8e940177b39 witness=sha256:4d8a68b0bf3c5df3c69feda7af0e6176dd4b4538fa1fea2c95d730711ebd7039 opened=2026-12-22T03:12:20Z closed=2026-12-22T03:38:51Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

How this was run. Model claude-opus-5-6, tier strong, desk tools v1.0.106, source 57c72098437863d189825f5a2d5c0a4a7a7973a2. Admission was checked before any row. The host runs took no edit to the home, and all three container brackets closed with verdict=match. The last witness above is the acceptance witness for rows 3 and 6; the three before it are the fail-first runs. Rows executed: row 7 on the host, rows 3 and 6 in the container-netns bracket with the network off.

- Row 6 passes at its amended definition. Approval https://github.com/medici-finance/assay/issues/9507#issuecomment-7934464050 was read by the tool and accepted, and the bracket carries link 1. The four pinned commits were readable in the container because the bracket exported the git history. The summary line is 6 corroborated, 0 disproved, 3 unchecked. This is the independent run at the amended definition that medici-finance/assay#7657 is waiting for; it settles that issue once this Evidence lands with credit.
- Row 6 fail-first: red at 802417f24038 (rc=2), pass at head, so the row is not green at its base. The red is a refusal, not a disproved claim: the base run prints "statusgen: --consumers --delivery: COULD-NOT-CHECK: delivery must be an ancestor of the checkout's HEAD", because the delivery is not in the base tree. The row therefore separates before from after delivery, but its base run never judged the consumer entries.
- Row 3 fail-first: red at 52f341a6e0dc (rc=1, the journal package does not exist there), pass at head.
- Row 7 fail-first: red at 802417f24038 (rc=1), pass at head.
- Rows 1, 2, 4 and 5 could-not-run (environment). Each reads the disposable PostgreSQL setting, which admission removes. No admitted PostgreSQL lane exists until medici-finance/assay#8271 is delivered through verifyrun-services/05. No server was started, installed or contacted, and nothing was substituted.
- Row 8 could-not-run for the same reason. Under the acceptance record the tool also labels it author-added, because the delivery added the row and it is absent from the table at 802417f24038. It would earn no acceptance credit there even with a PostgreSQL lane, which the reviewer should know before the lane arrives.
- The host was run a second time with the acceptance record, rows 1, 2, 4, 5, 7 and 8. Row 7 passed with the same output hash, sha256:b3ceee6940dd. That table is left out so the protected marker appears once.

Refusals met, verbatim. Host fail-first with the acceptance record: "protected fail-first: require one complete protected table without supplemental rows". Container fail-first with the acceptance record: "statusgen verifyrun: protected container execution cannot run --fail-first; baseline history is not part of the bound acceptance plan" (medici-finance/assay#9487). The fail-first witnesses above were therefore taken without the record.

Mutations (supplementary, in a throwaway copy, no acceptance credit).

- Row 7: control exits 0. With the loopback refusal removed from the fixture's address check, the test exits 1 with "non-loopback host: must be refused".
- Row 3: control exits 0. With a modernc.org/sqlite import planted in the package, the test exits 1 with "loopadmin's closure must hold no embedded engine or workflow import: modernc.org/sqlite: an embedded database engine". With "sqlite" removed from the guard's own list, it exits 1 with "planted github.com/mattn/go-sqlite3 passed the embedded-engine guard".

Context only, no credit: the loopadmin-journal workflow, which runs the PostgreSQL tests against a disposable server, was green on main at 1b51cc91c062 on 2026-12-19. The loopadmin module and that workflow are identical there and at this source.

Risk-value enumeration (irreversible; every literal below was read in source at 57c72098437863d189825f5a2d5c0a4a7a7973a2; the journal package and the loopadmin-journal workflow are byte-identical to c390a492abceafc7b6d8ac993296216cbf3ca8c5). Diff scope covered: loopadmin/journal (Go and SQL migrations), the disposable test fixture, and the loopadmin-journal workflow. Ranked by what cannot be undone: grants and restore pausing first, then admission limits, then fencing, then connection bounds.

- RISK-VALUE: DERIVED — runtime-launch-grant = SELECT, INSERT @ loopadmin/journal/migrations/00002_ledger.sql:136 — decision record DR-graph-exec-41 option 1 lets the runtime role read and insert launch rows and never update or delete a ledger row, so a consumed launch cannot be erased; UPDATE, DELETE and TRUNCATE are absent from the grant
- RISK-VALUE: DERIVED — runtime-budget-and-limit-grant = SELECT @ loopadmin/journal/migrations/00002_ledger.sql:134-135 — the same ruling forbids the runtime role to write a budget or limit, so it cannot raise its own allowance
- RISK-VALUE: DERIVED — runtime-update-columns = activation (paused, recorded_at), invocation (state, updated_at) @ loopadmin/journal/migrations/00002_ledger.sql:130-131 — the ruling allows updates to the invocation state and the activation pause only; the two timestamp columns record those updates
- RISK-VALUE: DERIVED — runtime-append-grants = SELECT, INSERT on receipt, event, usage_report, checkpoint, artifact @ loopadmin/journal/migrations/00002_ledger.sql:132-133, 137-139 — read and insert only, as the ruling states for process records
- RISK-VALUE: DERIVED — schema-exposure = REVOKE ALL FROM PUBLIC, USAGE only to the runtime role, objects owned by loopadmin_owner @ loopadmin/journal/migrations/00002_ledger.sql:110-121, 127-128 — no CREATE reaches the runtime role, as the ruling requires
- RISK-VALUE: DERIVED — restore-pause = paused = true, held when 0 rows change @ loopadmin/journal/restore.go:78, 83 — the ruling makes restore passive; the pause is written before any inventory check, so a later refusal still leaves the cell paused
- RISK-VALUE: DERIVED — restore-inventory-match = exact version, count, reference and sha256 equality @ loopadmin/journal/restore.go:90, 99-106, 169 — any difference holds the restore, which is the fail-closed direction for missing or corrupt artifacts
- RISK-VALUE: DERIVED — admission-lock = 0x6c6f6f7061646d69, transaction scoped @ loopadmin/journal/ledger.go:14, 70 — the bytes spell "loopadmi"; the value only has to be constant and differ from the migration lock (0x6c6f6f7061646d6e at loopadmin/journal/migrate.go:26, which it does), and it serializes read, count and insert
- RISK-VALUE: DERIVED — window-count = launched_at > admission time minus window_seconds, refused at used >= max @ loopadmin/journal/ledger.go:91, 101 — admission time is read after the lock (line 85), so a waiter cannot count an older window; with used counted before the insert, >= allows exactly max launches in the window and max 0 allows none
- RISK-VALUE: DERIVED — unknown-usage = refuse at unknown > 0 or on any read error @ loopadmin/journal/ledger.go:79, 86, 96, 98 — the ruling says unknown, unreadable or unverifiable usage refuses a launch; one unknown invocation is enough
- RISK-VALUE: DERIVED — pacing-estimate = last launch + window / max, computed only when max > 0 @ loopadmin/journal/ledger.go:111-112 — an even spread of the budget; the ruling lets it delay and never refuse, and it is returned beside a nil error
- RISK-VALUE: DERIVED — budget-bounds = window_seconds > 0, max_launches >= 0, limit value >= 0, whole seconds of at least 1s @ loopadmin/journal/migrations/00002_ledger.sql:36-37, 46; loopadmin/journal/ledger.go:180 — the column is integer seconds, so a fractional window would be stored wrongly and a zero window would count nothing
- RISK-VALUE: DERIVED — incarnation-fence = refuse empty snapshot, incarnation or key reference, and refuse equality of either identity @ loopadmin/journal/incarnation.go:46, 49, 177 — operator-incarnation v1 requires the current record to differ from the restored one in both identity and key reference, and incomplete provenance refuses
- RISK-VALUE: DERIVED — artifact-digest-form = ^sha256:[0-9a-f]{64}$ @ loopadmin/journal/migrations/00002_ledger.sql:88, 102 — 64 lowercase hex digits is the length of a SHA-256 digest and the form the restore check compares
- RISK-VALUE: DERIVED — fixture-host = loopback IP only @ loopadmin/journal/fixture_test.go:85 — the fixture creates and drops databases, so it must not reach a shared server; the mutation above shows row 7 catches its removal
- RISK-VALUE: NAMED, NOT DERIVED — connection-bounds = timeout cap 1 minute, 4 open and 2 idle connections, migration lock wait (1, 10), unlock wait (1, 2), journal test timeout 180s @ loopadmin/journal/config.go:89, 144-145; loopadmin/journal/migrate.go:79; .github/workflows/loopadmin-journal.yml:58 — no source document states these numbers; they bound waiting and are reversible, so they rank last

Limit of the grant values, for the human gate: a column grant fixes which columns the runtime role may write, not the direction. In SQL alone that role could set paused back to false or move an invocation out of unknown. The Go code clears the pause only in Activate, after a rotated incarnation and a confirmed stop (loopadmin/journal/incarnation.go:177, 183), and leaves unknown only through Reconcile with an observed terminal outcome. This is inside option 1 as ruled, so it is recorded for the reviewer and is not a finding.

**VERIFY: BLOCKED** — 3 of 8 rows pass (3, 6, 7); rows 1, 2, 4, 5, 8 could-not-run (environment, medici-finance/assay#8271: no admitted PostgreSQL lane). No obligation was observed failing. The brief is irreversible and its gate is human, so this is Evidence only and the lifecycle stays in place.

## Review

Gate: human. Parent decision issue #5492 remains the decision surface for the complete /26 promise. No child approval is inferred from an empty issue or from authoring this split. At design pickup, present the concrete child acceptance candidate under the existing decision process before activation or final acceptance. The proposed decomposition must be reviewed before dispatch. "Decomposition review" is one event: a driver comment on #5492, under the driver's own login, accepting this split and its routing. The driver posted that comment on 2026-11-15 (https://github.com/medici-finance/assay/issues/5492#issuecomment-6902528386), accepting the split into /40, /41, /42 and /43 as merged; the `gates:` edge on #5492 that held this child off Next-up is removed by the follow-up PR that cites it.
