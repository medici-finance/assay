---
brief: assay:assay:graph-execution:04
title: Recovery contract for effect-bearing nodes in drainloop
why: >-
  A worker can make an external change — open a pull request, post a comment, push a tag —
  and then die before it writes down that it did so. The next worker to pick the item up
  sees no record and does it again. Today the drain engine's journal is best-effort by
  contract, so nothing stops that second effect. This brief makes an effect's receipt the
  thing a retry must find first, so an interrupted run is reconciled, never repeated.
wave: 4
depends: ["graph-execution/02", "graph-execution/28", "graph-execution/29"]
unblocks:
- graph-execution/05
- graph-execution/21
- graph-execution/25
- graph-execution/16
- graph-execution/19
- "forge-neutral/38"
- "forge-neutral/41"
- performance-collection/09
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-16 by graph-execution authoring session (fable-5.1, author-brief)
sources:
- docs/streams/graph-execution/admission-assurance-spec.md — 2026-09-18 integration amendment
- freshness-checked 2026-09-18 @ 951ca784d100a7d201a28a34033da6709ec2ec8f
- docs/streams/graph-execution/spec.md §2.4 (recovery semantics beyond an audit log; the lost-acknowledgment case)
  and §4 (the recovery case in the experiment)
- 'drainloop/journal.go (Journal contract: ''a returned error is logged but does not abort the drain'') and drainloop/engine.go
  `Config.record` (the best-effort implementation of that contract)'
- drainloop/item.go (Item carries ID, Implementer, Payload, Retry — no run or attempt identity) and drainloop/retry.go
  (the three-state retry taxonomy this brief's Reconcile step runs before)
- docs/three-state-instrument-rule.md (a receipt lookup that cannot read the authoritative record is could-not-check,
  never 'not found')
- 'Temporal workshop: deterministic orchestration over nondeterministic activities at https://youtu.be/QjVpE6-G18U?t=306,
  retry/recovery demonstration at https://youtu.be/QjVpE6-G18U?t=1209 — motivation only; it does not demonstrate
  lost-acknowledgment recovery'
- 'freshness-checked 2026-09-16 @ d96fd3ba: `grep -rn ''Effect\b\|Receipt\|RunID\|AttemptID\|Reconcile\|idempoten''
  drainloop/*.go` returns only the three ''Release is idempotent'' comments in engine.go, engine_test.go and claim.go
  — no effect adapter, receipt, run/attempt identity or reconcile step exists; not already satisfied'
- docs/streams/graph-execution/task-workflow-program.md — execution routing amendment 2026-10-02
- freshness-checked 2026-10-02 @ 307fe16992caef53fa46c52622753dd400c7b42a
- docs/proposals/non-ci-architecture/20-amendment-manifest.md — R2 owner row and R2 amendment scope (transactional intent/outbox handoff)
- docs/proposals/non-ci-architecture/14-storage-forge-graph.md — lines 34, 36, 38 (intent committed with admission and claim generation; outbox/inbox; no per-effect Git append)
- docs/proposals/non-ci-architecture/13-migration-and-decisions.md — line 71 (never replay stale outbox entries blindly)
- docs/proposals/non-ci-architecture/16-delivery-sequence.md — lines 69, 104 (transaction/outbox handoff; no silent store fallback)
- "medici-finance/assay#2500 — maintainer ratification of the whole target @ 23f655f5d (approval activates nothing)"
- freshness-checked 2026-10-13 @ 4696d598e58820806d0bcf8c9b2dd87f29115400
exec-tier: strong
exec-tier-why: "(c) concurrency and safety plumbing — a subtle ordering error (record after apply, or reconcile after retry) passes every happy-path test and only shows as a duplicated external effect in production; (a) the receipt/idempotency-key shape is a design decision the facts do not fully pre-specify."
domain: complicated
consumers:
- 'drainloop/README.md §Optional layers (the Journal row''s ''best-effort'' wording is now conditional on whether
  the adapter registers effects): fixed-here (engine-owned declared-effect protocol and conditional journal documentation)'
- 'docs/streams/graph-execution/spec.md §3 seam table row ''Drain engine'' (state text): out-of-scope (the spec
  describes the starting state; the stream README''s end-state paragraph is the forward statement)'
- 'graph-execution/05''s experiment harness (the recovery case consumes the Effect/Receipt/Reconcile seam by name):
  follow-up graph-execution/05'
- 'workflow/controller: follow-up graph-execution/21'
- 'workflow/publication: follow-up graph-execution/25'
- 'workflow/store PostgreSQL outbox (implements the handoff seam): follow-up graph-execution/19'
version: 5
id: 961a1aa6-80a6-4712-b8ca-5a71cbdf6ece
files:
    - drainloop/effect.go
    - drainloop/effect_test.go
    - drainloop/item.go
    - drainloop/engine.go
    - drainloop/journal.go
    - drainloop/README.md
    - docs/enforcement-model.md
    - changelog/graph-execution-04-recovery-contract.md
    - drainloop/handoff.go
    - drainloop/handoff_test.go
checks:
  - id: "1"
    class: ci
    run: cd drainloop && GOWORK=off go test ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: ci
    run: cd drainloop && GOWORK=off go test -run 'TestLostAckIsReconciledNotRepeated' -v ./...
    expect:
      - {kind: stdout, op: contains, value: RECONCILE}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `RECONCILE` and the store assertion line `records=1`
  - id: "3"
    class: ci
    tags: [mutation]
    run: cd drainloop && python3 testdata/effect_mutations.py receipt-bypassed
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`KILLED receipt-bypassed (runtime assertion)` with `records=2`; the mutated test exits nonzero and source is restored (compile-only failure is rejected)'
  - id: "4"
    class: ci
    tags: [mutation]
    run: cd drainloop && GOWORK=off go test -run 'TestIntentRecordFailureAbortsEffect' ./... && GOWORK=off go test -run 'TestJournalRequiredForEffects' ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'both negative-path tests pass: a failed intent record yields zero effects, a missing journal refuses to run'
  - id: "5"
    class: ci
    tags: [neighbour]
    run: cd drainloop && GOWORK=off go test -run 'TestNoDeskkitImports' ./... && GOWORK=off go test -run 'TestJournalRecordsScheduling' ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the public core stays deskkit-free and the non-effect journal semantics are unchanged
  - id: "6"
    class: host
    tags: [dereference]
    run: grep -c 'event.Kind = "EFFECT-INTENT"' drainloop/effect.go; grep -c 'EFFECT-INTENT' drainloop/journal.go drainloop/README.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: 'each count ≥ 1 — the documented kind is the emitted kind: the first grep reads the assignment in `effect.go` that emits it, so deleting the emission fails this row, and a README that names a kind never emitted fails it too'
  - id: "7"
    class: host
    tags: [dereference]
    run: grep -n 'reconcile' docs/enforcement-model.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: ≥ 1 line, and that line states the adapter-specific idempotency/fencing guarantee, holds unknown outcomes where deduplication cannot be enforced, and says bypasses are only attributed (the bypass boundary named in Task 6) — a row that only claims exactly-once fails the reviewer's reading
  - id: "8"
    class: host
    tags: [flow]
    run: cd drainloop && GOWORK=off go run ./cmd/demo > /tmp/ge04-demo.txt 2>&1; grep -c LAND /tmp/ge04-demo.txt
    expect:
      - {kind: stdout, op: ==, value: "5"}
    text: the demo's five non-effect items still drain unchanged with the layer off
  - id: "9"
    class: host
    run: '(consumer_out=$(mktemp) && trap ''rm -f "$consumer_out"'' 0 && statusgen --consumers --root . --brief graph-execution/04 --delivery 1746936e41cccd237d9bd9021cff1a128d3c1dfb --base 30ca40aae3e9154c001af244fd7e73b4832eaff5 > "$consumer_out" && grep -Fx ''summary: 5 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing'' "$consumer_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exact summary shown. The four follow-up routes are corroborated declarations, not consumer implementation or behavioral acceptance; the out-of-scope historical spec remains unchecked and requires review. Actual immutable delivery and its first parent are pinned.
  - id: "10"
    class: ci
    tags: [mutation]
    run: cd drainloop && GOWORK=off go test -count=1 -v -run TestDeclaredEffectCannotBypassJournal ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named test PASS; an artifact node with a declared effect cannot bypass mandatory intent recording
  - id: "11"
    class: ci
    tags: [flow, mutation]
    run: '(cd drainloop && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestEffectUnsupportedIdempotencyHolds$" ./... > "$routing_out" && grep -q -- "--- PASS: TestEffectUnsupportedIdempotencyHolds " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; unreadable receipt and unsupported dedupe never permit a duplicate Apply; mutation: treat an unreadable receipt as not-applied and re-run Apply — the named test must fail'
  - id: "12"
    class: ci
    tags: [flow, mutation]
    run: '(cd drainloop && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestEffectIntentOutboxHandoff$" ./... > "$routing_out" && grep -q -- "--- PASS: TestEffectIntentOutboxHandoff " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; the intent and claim generation commit together before Apply, a crash after that commit resumes through Reconcile with at most one Apply, and a pending entry from a superseded generation reconciles or holds; mutation: replay pending outbox entries on resume without the generation and reconcile checks — the named test must fail'
  - id: "13"
    class: ci
    tags: [mutation]
    run: '(cd drainloop && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestOutboxRequiredNoFallback$" ./... > "$routing_out" && grep -q -- "--- PASS: TestOutboxRequiredNoFallback " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; with transactional handoff required and a journal that cannot provide it, `Run` returns an error before any pass and no effect is applied; mutation: fall back to the best-effort journal when the handoff is unavailable — the named test must fail'
---

# Brief 04 — Recovery contract for effect-bearing nodes in drainloop

## Context
files: `drainloop/effect.go` (planned) (Effect, Receipt, Reconcile), `drainloop/effect_test.go` (planned), `drainloop/item.go` (RunID/AttemptID on Item), `drainloop/engine.go` (Config.record becomes two-tier; Reconcile before an effect retry), `drainloop/journal.go` (the new Event kinds and the conditional contract), `drainloop/README.md` (§The contract, §Optional layers), `docs/enforcement-model.md` (one row: what the recovery contract enforces vs attributes), `changelog/graph-execution-04-recovery-contract.md` (planned), `drainloop/handoff.go` (planned), `drainloop/handoff_test.go` (planned) — Added by the R2 amendment (2026-10-13): `drainloop/handoff.go` (planned), `drainloop/handoff_test.go` (planned).
facts:
  - Module: `github.com/medici-finance/assay/drainloop`, standalone (`drainloop/go.mod`, `go 1.27.0`); CI runs it with `GOWORK=off`. `TestNoDeskkitImports` (`drainloop/nodeskkit_test.go`) asserts the package imports no house package — the new file must keep that green.
  - Journal today (2026-09-16 @ d96fd3ba): `Config.record` in `drainloop/engine.go` logs a sink error as `JOURNAL ... (non-fatal)` and continues. `journal.go` documents the kinds the engine emits: CLAIM, DISPATCH, LAND, RELEASE (via LAND), SKIP, HOLD, GUARD, EVIDENCE, IDLE. Nothing in the engine distinguishes an event that precedes an external effect from one that does not.
  - `Item` (`drainloop/item.go`) carries `ID`, `Implementer`, `Payload`, `Retry`. There is no run identity and no attempt identity; `Retry` is a count a queue bumps on re-selection.
  - Retry (`drainloop/retry.go`) is a facility `Land`/re-selection consults, deliberately off the six-method `Loop` contract. A `DecisionRetry` re-selects and re-dispatches the item — today with no step between the decision and the re-dispatch.
  - Vocabulary (stream README, shared conventions): node kinds `artifact | check | decision | effect`; every node with declared effects registers each Effect. The node contract from graph-execution/02 declares `effects:[{kind, target}]`; this brief gives the executor the adapter that carries one out.
  - Single-point-of-failure note: the ONE control is the receipt lookup before re-apply. Second, independent layer: the journal record BEFORE the effect is mandatory for effect nodes, so a crash after the effect leaves a RECORDED intent the resuming worker reconciles against even when the authoritative store is unreadable (could-not-check ⇒ hold, never re-apply). Third, out-of-band: the idempotency key is passed to the authoritative store on `Apply`, so a store that honours keys refuses the duplicate even if both engine layers were bypassed.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task instructions only.
- Public tree: fixtures and tests use `example-org/*` placeholders; no adopter names, numbers or repos.
- The six-method `Loop` contract is not widened. Effect handling is an opt-in layer on `Config`, like `Evidence` and `Journal`.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Integration amendment — 2026-09-18

This remains the basic mandatory-intent/receipt/reconcile contract. Apply it to EVERY declared external effect, including a non-effect-kind node legally declaring effects within its output boundary under pattern §4.2.2; do not let node kind bypass recording. Keys bind logical run, operation, target and subject, NOT attempt, so retries reuse the same operation key. Preserve succeeded/failed/unknown outcomes and hold an unreadable lookup. Cell fencing/cumulative budgets are the separate extension 16; do not enlarge this brief into that work.

## Task workflow amendment — 2026-10-02

Controller launches and publication use this intent/receipt protocol. Preserve stable operation keys across attempts. Replace any unconditional exactly-once claim with the provider-specific enforced boundary: if dedupe or authoritative receipt lookup is unavailable, an unknown result holds; it never licenses a blind retry. The controller is a consumer, not another effect journal.

Implement the named failure/flow case below in the declared test surface. This amendment does not record implementation evidence or authorize live activation.

## Non-CI R2 amendment — 2026-10-13 (transactional intent/outbox handoff)

The maintainer ratified the non-CI target (medici-finance/assay#2500, revision 23f655f5d);
approval activates nothing. Owner row: package R2 in the
[amendment manifest](../../proposals/non-ci-architecture/20-amendment-manifest.md). The
reconcile → intent → apply → done contract above is unchanged; this section says where the
intent is committed.

- **Handoff seam.** Add an opt-in, store-neutral handoff on `Config`: a journal that declares
  transactional handoff commits the `EFFECT-INTENT` together with the item's claim generation
  in one durable commit before `Apply`, and exposes pending outbox entries on resume, keyed by
  the stable operation key (target 14:34). drainloop stays standalone and imports no database
  driver; the PostgreSQL implementation is graph-execution/19's outbox.
- **Resume.** With the store intact, a pending entry resumes through Reconcile first, then
  Apply at most once. An entry whose claim generation is no longer current is never replayed
  blindly: it reconciles against the authoritative store or holds (13:71).
- **No fallback.** When the configuration requires transactional handoff for effect items and
  the journal cannot provide it, `Run` refuses before any pass; it never drops to the
  best-effort journal or to another store (16:104).
- **No Git journal per effect.** The handoff is the coordination store's commit; no Git append
  is added on the critical path of an effect (14:36).
- Six-method `Loop` unchanged; `TestNoDeskkitImports` stays green. Risk answers and gate
  unchanged.

## R4 follow-up — not in this amendment

Package R4 later amends this brief for role-bound effect identity and lost acknowledgment at
the publisher. Nothing here pre-empts it.

## Architecture pickup — implementation

Continue at source `30ca40aae3e9154c001af244fd7e73b4832eaff5`: brief v4 plus
its R2 amendment, admission-assurance-spec, non-CI architecture 13/14/16/20,
`docs/go-engineering.md`, `docs/library-first.md`, `docs/contracts.md` and the
standalone drainloop implementation were inspected together. Prerequisites /02,
/28 and /29 are independently recorded verified in the current board. The current
module uses Go 1.27.0; the earlier Context baseline was Go 1.25.0.

This is a bounded manual pickup, not a claim that a future context resolver ran.
The approved R2 scope is compatible with engine-owned Apply and an opt-in
TransactionalJournal. Standard-library contracts, hashing and testing fit the
standalone boundary; pgx/Goose belong to /19, and a managed workflow library would
replace rather than implement this small public seam. No dependency is added.
The six-method Loop stays unchanged. No existing effect owner is duplicated or
retired: none existed in drainloop at pickup. Every declaration follows one path,
regardless of node kind. The semantic owner row in `docs/contracts.md` and the
runtime mutation harness in `drainloop/testdata/effect_mutations.py` are included.

Consumers /05, /21, /25, /19 and the fencing extension /16 remain future work;
no database, provider, publisher, live controller or credential profile is activated.
The in-memory transactional fake proves the seam and ordering, not PostgreSQL
atomicity or provider containment. Native dispatch retained the existing ownership
checks; its recent-window phantom ceiling remains a disclosed coverage limit.
The implementation replaces row 3's compile-only rename with a runtime mutation
that records two physical external writes. Independent verification still owns
Evidence and lifecycle changes.

## Task
1. **Identity.** Add `RunID` and `AttemptID` to `Item` (`drainloop/item.go`): `RunID` is stable across attempts of one unit of work; `AttemptID` is minted per dispatch. Document that a queue re-selecting a failed item keeps `RunID` and mints a new `AttemptID`. Both are strings; empty means "the adapter did not assign one", legal only for items with no declared external effects (step 3).
2. **Effect adapter** (`drainloop/effect.go` (planned)):
   ```go
   type Receipt struct { Key string; Ref string; At time.Time }   // Ref points at the authoritative record (a URL/path/id)
   type Effect interface {
       Key() string                                              // idempotency key, stable across attempts
       Receipt(ctx context.Context, key string) (r Receipt, found bool, err error) // err ⇒ could-not-check
       Apply(ctx context.Context) (Receipt, error)               // the one external write; passes Key() to the store
   }
   ```
   `Config.Effects func(Item) ([]Effect, error)` — opt-in; nil ⇒ the layer is off and nothing below runs. A non-nil error is could-not-check: the item is SKIPped this pass, never dispatched.
3. **Journal becomes required for effect items.** When `Effects(it)` returns one or more effects, `Config.Journal == nil` is a `Run` configuration error (returned before any pass, like `PoolSize < 1`). Add Event kinds `EFFECT-INTENT` (recorded BEFORE `Apply`, carrying `RunID`, `AttemptID`, `Key`), `EFFECT-DONE` (after, carrying `Receipt.Ref`) and `RECONCILE`. A `Journal.Record` error on `EFFECT-INTENT` ABORTS the effect (the item lands `VerdictError` with an EvidenceRow naming the journal failure); the existing best-effort behaviour of `Config.record` is kept for every other kind, and `journal.go`'s comment says which kinds are which.
4. **Reconcile before retry.** Before any dispatch of an item whose `Retry > 0` (or whose journal shows an `EFFECT-INTENT` without `EFFECT-DONE` for the same `RunID`), call `Receipt(ctx, Key())` for each effect: `found` ⇒ record `RECONCILE` with the receipt, mark the effect done and skip `Apply`; `!found, err == nil` ⇒ proceed to `Apply`; `err != nil` ⇒ could-not-check: land `VerdictHold` with a row `reconcile could-not-check`, do NOT apply. The order is fixed: reconcile → intent → apply → done.
5. **Tests** (`drainloop/effect_test.go` (planned)), each with an in-memory authoritative store adapter:
   - `TestLostAckIsReconciledNotRepeated` (planned): worker A applies (store gets one record), the process "dies" before `EFFECT-DONE`; worker B resumes the same `RunID` → store still holds exactly ONE record; journal has `RECONCILE`; no second `Apply`.
   - `TestDuplicateDeliveryAppliesOnce` (planned): the same item delivered twice in one queue read → one `Apply`.
   - `TestLostEventTriggersReconcile` (planned): `EFFECT-DONE` dropped by the sink → the next attempt reconciles from the store, not from the journal.
   - `TestJournalRequiredForEffects` (planned): effects registered, `Journal == nil` → `Run` returns an error before any pass.
   - `TestIntentRecordFailureAbortsEffect` (planned): sink errors on `EFFECT-INTENT` → store has ZERO records; item lands `VerdictError`.
   - `TestReceiptCouldNotCheckHolds` (planned): store returns an error → `VerdictHold`, zero `Apply`.
   - `TestNonEffectJournalStaysBestEffort` (planned): a sink error on `CLAIM` still does not abort (the existing `TestJournalRecordsScheduling` semantics for non-effect kinds).
6. **Docs.** `drainloop/README.md`: a §Effect layer subsection under §Optional layers stating the reconcile → intent → apply → done order and the conditional journal contract; the Journal row's wording updated. `docs/enforcement-model.md`: one row stating that the recovery contract states the adapter-specific idempotency/fencing guarantee and holds unknown outcomes where it cannot enforce deduplication; bypasses are only ATTRIBUTED. `changelog/graph-execution-04-recovery-contract.md` (planned).
7. **Handoff (R2, 2026-10-13).** Implement the handoff seam in `drainloop/handoff.go` (planned) with an in-memory transactional fake: intent and claim generation commit together before `Apply`; pending entries resume through Reconcile; a stale-generation entry reconciles or holds; a required handoff that the journal cannot provide refuses `Run`.

## Verify

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->
### Non-implementer verifier run — 2026-10-29 — claude-opus-5-5 (strong) as assay-verifier-app[bot]

Source 5729430698d44ffd874bb25275d056f5a5404dc6 (merged main; the delivery 1746936e41cccd237d9bd9021cff1a128d3c1dfb is an ancestor). Admission: deskdispatch --check-verifier exited 0 for this detached home and brief before any row ran. The runner is not the implementer. KUBECONFIG=/dev/null, no commit, no push, no forge write. The 13 rows were split into two disjoint selections that together cover the whole table.

- Rows 6, 7, 8 and 9 (classes check, run on the darwin/arm64 host with go1.27.2; row 9 needs git history, which the container does not mount): the first table below is the tool's own write-mode statusgen verifyrun --rows 6,7,8,9 output, run 17:19:02Z-17:19:13Z after the container bracket closed, left as written.
- Rows 1, 2, 3, 4, 5, 10, 11, 12 and 13 (every check:ci row): statusgen verifyrun --open-bracket on the host at 17:14:19Z (receipt outside the home), then statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,10,11,12,13 inside docker run --network none --read-only --cap-drop ALL on the pinned verify-runner v1.0.65 image (digest in the Container-Image line; go1.27.3, git 2.56.0, Python 3.11.2, statusgen v1.0.65 release binary, linux/amd64 under emulation on an arm64 host), non-root uid, GOPROXY=off, GOTOOLCHAIN=local, tmpfs HOME, /tmp and build cache, no forge credential. The home was mounted read-write at its own path because row 3's mutation script edits a source file and restores it; the container step's own after-row tree check and the host close both confirmed the tree unchanged. The drainloop module has no module dependencies, so no module cache was mounted. Run 17:14:49Z-17:16:12Z; --close-bracket at 17:16:30Z appended the Admission-Bracket line and --bracket-digest read verdict=match. The second table below, with its Tree-Digest, Container-Image, attestation and Admission-Bracket lines, is that witness file's bytes.

Verification-Attestation: medici-finance/assay#4819 run=b37c73fb2590f3102ccc136704e1af3d37b914483254e2e2ab11206a131a27f6 source=5729430698d44ffd874bb25275d056f5a5404dc6 brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:14caf0ea56811f25c67d30cc8f736f33e114ece3a6504c05fc4a241f9def8d9f
Container-Image: sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f
Verification-Attestation: medici-finance/assay#4819 run=b37c73fb2590f3102ccc136704e1af3d37b914483254e2e2ab11206a131a27f6 source=5729430698d44ffd874bb25275d056f5a5404dc6 brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b37c73fb2590f3102ccc136704e1af3d37b914483254e2e2ab11206a131a27f6 source=5729430698d44ffd874bb25275d056f5a5404dc6 tree=sha256:14caf0ea56811f25c67d30cc8f736f33e114ece3a6504c05fc4a241f9def8d9f witness=sha256:4c138a201c2dcd367af156fc4f6e68dc7c392bcc7af682ab6c1442e50a422074 opened=2026-10-29T17:14:19Z closed=2026-10-29T17:16:30Z before=receipt after=check-verifier

**Supplemental observations (no acceptance credit; diagnostic only).** The witness records exit status and an output hash, so the Expect text of each row was read from a second run of the same commands. Container, same image and flags, 17:16:42Z-17:17:21Z: row 2 printed "effect_test.go:98: RECONCILE records=1" and its named test PASS; row 3 printed "KILLED receipt-bypassed (runtime assertion)", then "effect_test.go:96: records=2 kinds=map[CLAIM:2 EFFECT-DONE:1 EFFECT-INTENT:2 IDLE:2 LAND:2]" and "Totals: 1 killed, 0 survived, 0 compile-only", and the source was restored (git status clean afterwards); rows 4, 5 and 10-13 each printed PASS for every named test. The full mutation sweep (all 16 mutations in the script, 17:17:34Z-17:18:54Z) printed "Totals: 16 killed, 0 survived, 0 compile-only", which includes the mutations Expect names for rows 4, 10, 11, 12 and 13 (intent-error-ignored, missing-journal-accepted, declared-artifact-bypass, unknown-treated-as-absence, stale-generation-unchecked, non-atomic-intent, outbox-falls-back). Host, 17:19Z: row 6 counts 1, journal.go 2, README.md 3 (each at least 1); row 7 printed line 210, which states that the adapter-specific idempotency/fencing guarantee depends on provider dedupe and ownership enforcement, that unknown outcomes hold where deduplication or authoritative absence cannot be enforced, and that bypasses are only attributed, never an unconditional exactly-once guarantee; row 8 counted 5 LAND lines; row 9 printed the exact summary line, and its one entry the tool leaves to review is the out-of-scope historical spec row, which Expect leaves to review.

**Risk-bearing values.** The brief's risk answers are all no and it is not irreversible; the enumeration still ran over the delivery diff (drainloop effect.go, handoff.go, engine.go, item.go, journal.go and the mutation script). Literals found: the operation-key format at drainloop/effect.go:48, the event kinds at drainloop/effect.go:131, 134, 145 and 166, the verdict bindings at drainloop/effect.go:122, 152, 159 and 161, and the mutation harness timeouts at drainloop/testdata/effect_mutations.py:64-65. Ranked by irreversibility, the key format and the hold bindings come first: a wrong one produces a duplicate external effect (a second pull request, comment or tag), which no edit and redeploy can take back. The harness timeouts are reversible test knobs and rank last.

- RISK-VALUE: DERIVED — OperationKey format = "effect-v1:%x" over sha256 of the JSON array [run, operation, target, subject] @ drainloop/effect.go:48 — the JSON array fixes coordinate boundaries, so no two coordinate tuples concatenate to the same input; sha256 makes a collision between distinct operations infeasible; the attempt identity is excluded, as the 2026-09-18 amendment requires, so a retry reuses the same key; and the version prefix keeps a later format distinguishable instead of silently missing a key already persisted by a store.
- RISK-VALUE: DERIVED — event.Kind = "EFFECT-INTENT" @ drainloop/effect.go:145 (with "RECONCILE" @ drainloop/effect.go:131 and "EFFECT-DONE" @ drainloop/effect.go:134 and 166) — these are the exact kind names Task 3 fixes; the intent kind is emitted before Apply at line 154, giving the reconcile, intent, apply, done order Task 4 requires; and journal.go line 8 documents the same three names.
- RISK-VALUE: DERIVED — receipt lookup error ⇒ VerdictHold "reconcile could-not-check" @ drainloop/effect.go:122; intent record error ⇒ VerdictError "effect intent journal" @ drainloop/effect.go:152 — Task 4 and Task 3 name these outcomes literally, and the three-state instrument rule forbids reading an unreadable lookup as not-found.
- RISK-VALUE: DERIVED — unclassified Apply error ⇒ VerdictHold "effect outcome unknown" @ drainloop/effect.go:161 (only a provider-proven EffectFailure maps to VerdictFail, line 159) — the 2026-10-02 amendment says an unknown result holds and never licenses a blind retry, and holding is the only safe reading of an error that may have followed the external write.

Review-gate questions, for the reviewer: row 3 removes the receipt lookup while the journal intent stays in place, and the store then holds records=2, so the receipt lookup is the control that catches the duplicate. Row 4's first test shows a failed intent record yields zero effects, and row 11 shows an unreadable receipt holds with zero re-apply.

**VERIFY: PASS** — 13 of 13 rows pass: 9 check:ci rows in the closed container bracket and 4 host rows; all 13 rows executed.
### Non-implementer verifier re-run — 2026-10-30 — claude-opus-5-5 (strong) as assay-verifier-app[bot]

Source 40925e8233c8a63d70682e77ca333e665f1f955e (merged main; the delivery 1746936e41cccd237d9bd9021cff1a128d3c1dfb is an ancestor). Since the 2026-10-29 run's source, drainloop is byte-identical; docs/enforcement-model.md (an unrelated paragraph above the effect-recovery row) and this brief's Context files line changed, so the whole table was re-run fresh against this source. Admission: deskdispatch --check-verifier exited 0 for this detached home and brief before any row ran. The runner is not the implementer. KUBECONFIG=/dev/null, no forge credential in any verifyrun environment, no commit, no push, no forge write. The 13 rows were split into two disjoint selections that together cover the whole table.

- Rows 1, 2, 3, 4, 5, 10, 11, 12 and 13 (every check:ci row): statusgen verifyrun --open-bracket on the host at 01:47:17Z (receipt outside the home), then statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,10,11,12,13 inside docker run --network none --read-only --cap-drop ALL on the pinned verify-runner v1.0.66 image (digest in the Container-Image line; native linux/arm64, go1.27.3, git 2.56.0, Python 3.11.2, statusgen v1.0.66 release binary), non-root uid, GOPROXY=off, GOTOOLCHAIN=local, tmpfs HOME, /tmp and build cache, no forge credential. The home was mounted read-only with only its drainloop directory writable, because row 3's mutation script edits one source file there and restores it; the git directory was mounted read-only. Run 01:47:29Z-01:47:51Z; --close-bracket at 01:48:03Z appended the Admission-Bracket line and --bracket-digest read verdict=match. The second table below, with its Tree-Digest, Container-Image, attestation and Admission-Bracket lines, is that witness file's bytes.
- Rows 6, 7, 8 and 9 (class check, run on the darwin/arm64 host with go1.27.2 and statusgen v1.0.66; row 9 reads git history): the first table below is the tool's own write-mode statusgen verifyrun --rows 6,7,8,9 output, run after the container bracket closed, left as written.

Verification-Attestation: medici-finance/assay#4948 run=75f748a79b613bd38eb2adffca6c1b82a77739c8392d00912789eb223f75c5be source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465
Container-Image: sha256:097db7d3e20415bc7a2c524250e2ad89158ed93a31a7d8cd861e6cd38fc3b3b4
Verification-Attestation: medici-finance/assay#4948 run=75f748a79b613bd38eb2adffca6c1b82a77739c8392d00912789eb223f75c5be source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=75f748a79b613bd38eb2adffca6c1b82a77739c8392d00912789eb223f75c5be source=40925e8233c8a63d70682e77ca333e665f1f955e tree=sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465 witness=sha256:8cd5cf85950dd2fdfaed03224c4ddb3b1dbf018d6d555415d64551543ec3c2da opened=2026-10-30T01:47:17Z closed=2026-10-30T01:48:03Z before=receipt after=check-verifier

**Supplemental observations (no acceptance credit; diagnostic only).** The witness records exit status and an output hash, so the Expect text of each row was read from a second run of the same commands. Container, same image and mounts, 01:48:18Z-01:48:29Z: row 2 printed "effect_test.go:98: RECONCILE records=1" and its named test PASS; row 3 printed "KILLED receipt-bypassed (runtime assertion)", then "effect_test.go:96: records=2 kinds=map[CLAIM:2 EFFECT-DONE:1 EFFECT-INTENT:2 IDLE:2 LAND:2]" and "Totals: 1 killed, 0 survived, 0 compile-only", and the source was restored (git status clean afterwards); rows 4, 5 and 10-13 each printed PASS for every named test. The full mutation sweep (all 16 mutations in the script, 01:48:25Z-01:48:29Z) printed "Totals: 16 killed, 0 survived, 0 compile-only", which includes the mutations Expect names for rows 4, 10, 11, 12 and 13 (intent-error-ignored, missing-journal-accepted, declared-artifact-bypass, unknown-treated-as-absence, stale-generation-unchecked, non-atomic-intent, outbox-falls-back). Host, 01:48Z: row 6 counts effect.go 1, journal.go 2, README.md 3 (each at least 1); row 7 printed line 213, which states that the adapter-specific idempotency/fencing guarantee depends on the provider's actual dedupe and ownership enforcement, that unknown outcomes hold wherever deduplication or authoritative absence cannot be enforced, and that bypasses are only attributed, never an unconditional exactly-once guarantee; row 8 counted 5 LAND lines; row 9 printed the exact summary line, and its one entry the tool leaves to review is the out-of-scope historical spec row, which Expect leaves to review.

**Risk-bearing values.** The brief's risk answers are all no and it is not irreversible; the enumeration still ran over the delivery diff (drainloop effect.go, handoff.go, engine.go, item.go, journal.go and the mutation script), all byte-identical at this source to the delivery. Literals found: the operation-key format at drainloop/effect.go:48, the event kinds at drainloop/effect.go:131, 134, 145 and 166, the verdict bindings at drainloop/effect.go:122, 152, 159 and 161, and the mutation harness timeouts (go test -timeout 30s, subprocess timeout 45) at drainloop/testdata/effect_mutations.py:64-65. handoff.go, engine.go, item.go and journal.go add no numeric or string constant beyond the kind names journal.go line 8 documents. Ranked by irreversibility, the key format and the hold bindings come first: a wrong one produces a duplicate external effect (a second pull request, comment or tag), which no edit and redeploy can take back. The harness timeouts are reversible test knobs and rank last.

- RISK-VALUE: DERIVED — OperationKey format = "effect-v1:%x" over sha256 of the JSON array [run, operation, target, subject] @ drainloop/effect.go:48 — the JSON array fixes coordinate boundaries, so no two coordinate tuples serialise to the same input; empty coordinates are refused (lines 39-42); sha256 makes a collision between distinct operations infeasible; the attempt identity is excluded, as the 2026-09-18 amendment requires, so a retry reuses the same key; and the version prefix keeps a later format distinguishable instead of silently missing a key a store already persisted.
- RISK-VALUE: DERIVED — event.Kind = "EFFECT-INTENT" @ drainloop/effect.go:145 (with "RECONCILE" @ drainloop/effect.go:131 and "EFFECT-DONE" @ drainloop/effect.go:134 and 166) — these are the exact kind names Task 3 fixes; the intent is recorded before Apply at line 154, giving the reconcile, intent, apply, done order Task 4 requires; and journal.go line 8 documents the same three names.
- RISK-VALUE: DERIVED — receipt lookup error ⇒ VerdictHold "reconcile could-not-check" @ drainloop/effect.go:122; intent record error ⇒ VerdictError "effect intent journal" @ drainloop/effect.go:152 — Task 4 and Task 3 name these outcomes literally, and the three-state instrument rule forbids reading an unreadable lookup as not-found.
- RISK-VALUE: DERIVED — unclassified Apply error ⇒ VerdictHold "effect outcome unknown" @ drainloop/effect.go:161 (only a provider-proven failure maps to VerdictFail "effect failed", line 159) — the 2026-10-02 amendment says an unknown result holds and never licenses a blind retry, and holding is the only safe reading of an error that may have followed the external write.

Review-gate questions, for the reviewer: row 3 removes the receipt lookup while the journal intent stays in place, and the store then holds records=2, so the receipt lookup is the control that catches the duplicate. Row 4's first test shows a failed intent record yields zero effects, and row 11 shows an unreadable receipt holds with zero re-apply.

**VERIFY: PASS** — 13 of 13 rows pass at source 40925e8233c8: 9 check:ci rows in the closed container bracket and 4 host rows; all 13 rows executed.
### Non-implementer verifier re-witness — 2026-11-02 — claude-opus-5-5 (strong) as assay-verifier-app[bot]

Source 2c6c21336a606e64df057294f21177f16db7b9f8 (merged main, the pinned commit of the batch re-witness ruled on medici-finance/assay#2026; the delivery 1746936e41cccd237d9bd9021cff1a128d3c1dfb is an ancestor). Since the 2026-10-30 run's source 40925e8233c8, drainloop and docs/enforcement-model.md are byte-identical and only this brief's Evidence section changed; the whole table was still re-run fresh against this source, and no earlier block was copied. Admission: deskdispatch --check-verifier exited 0 for this detached home and brief before any row ran. The runner is not the implementer. KUBECONFIG=/dev/null, no forge credential in any container environment, no commit, no push, no forge write. The 13 rows were split into two disjoint selections that together cover the whole table.

- Rows 1, 2, 3, 4, 5, 10, 11, 12 and 13 (every check:ci row): statusgen verifyrun --open-bracket on the host (statusgen v1.0.69) at 01:37:59Z (receipt outside the home), then statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,10,11,12,13 inside docker run --network none --read-only --cap-drop ALL --security-opt no-new-privileges on the OrbStack engine with the pinned verify-runner v1.0.66 image (digest in the Container-Image line; native linux/arm64, go1.27.3, git 2.56.0, statusgen v1.0.66 release binary), non-root uid 501:20, GOPROXY=off, GOTOOLCHAIN=local, tmpfs HOME, /tmp and build cache. The home was mounted read-only with only its drainloop directory writable, because row 3's mutation script edits one source file there and restores it; the git directory was mounted read-only. The drainloop module has no module dependencies, so the image's module-cache mismatch warning (repository-root go.sum modules) touches no row. Run 01:38:08Z-01:38:15Z; --close-bracket at 01:38:23Z appended the Admission-Bracket line and --bracket-digest read verdict=match. The second table below, with its Tree-Digest, Container-Image, attestation and Admission-Bracket lines, is that witness file's bytes.
- Rows 6, 7, 8 and 9 (class check, run on the darwin/arm64 host with go1.27.2 and statusgen v1.0.69; row 9 reads git history): the first table below is the tool's own write-mode statusgen verifyrun --rows 6,7,8,9 output, run after the container bracket closed, left as written.

Verification-Attestation: medici-finance/assay#5263 run=5b244de93744425d57ff9fcbcfe1f6c38f5628f198811756dc9f46b9812d3bbf source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:ddf14768e4b78f02e94f6fae4c310c08dc06e0a8db50a2fb68244111759cd68c
Container-Image: sha256:097db7d3e20415bc7a2c524250e2ad89158ed93a31a7d8cd861e6cd38fc3b3b4
Verification-Attestation: medici-finance/assay#5263 run=5b244de93744425d57ff9fcbcfe1f6c38f5628f198811756dc9f46b9812d3bbf source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5b244de93744425d57ff9fcbcfe1f6c38f5628f198811756dc9f46b9812d3bbf source=2c6c21336a606e64df057294f21177f16db7b9f8 tree=sha256:ddf14768e4b78f02e94f6fae4c310c08dc06e0a8db50a2fb68244111759cd68c witness=sha256:f058ae27cc740b48c00d1079fed90fbf6759584fc81222c4391e9fe4a82c50c7 opened=2026-11-02T01:37:59Z closed=2026-11-02T01:38:23Z before=receipt after=check-verifier

**Supplemental observations (no acceptance credit; diagnostic only).** The witness records exit status and an output hash, so the Expect text of each row was read from a second run of the same commands. Container, same image and mounts, 01:38:35Z-01:38:41Z: row 2 printed "effect_test.go:98: RECONCILE records=1" and its named test PASS; row 3 printed "KILLED receipt-bypassed (runtime assertion)", then "effect_test.go:96: records=2 kinds=map[CLAIM:2 EFFECT-DONE:1 EFFECT-INTENT:2 IDLE:2 LAND:2]" and "Totals: 1 killed, 0 survived, 0 compile-only", and the source was restored (git status clean afterwards); rows 4, 5 and 10-13 each printed PASS for every named test. The full mutation sweep (all 16 mutations in the script) printed "Totals: 16 killed, 0 survived, 0 compile-only", which includes the mutations Expect names for rows 4, 10, 11, 12 and 13 (intent-error-ignored, missing-journal-accepted, declared-artifact-bypass, unknown-treated-as-absence, stale-generation-unchecked, non-atomic-intent, outbox-falls-back). Host, 01:39:16Z: row 6 counts effect.go 1, journal.go 2, README.md 3 (each at least 1); row 7 printed line 213, which states that the adapter-specific idempotency/fencing guarantee depends on the provider's actual dedupe and ownership enforcement, that unknown outcomes hold wherever deduplication or authoritative absence cannot be enforced, and that bypasses are only attributed, never an unconditional exactly-once guarantee; row 8 counted 5 LAND lines; row 9 printed the exact summary line, and its one entry the tool leaves to review is the out-of-scope historical spec row, which Expect leaves to review.

**Risk-bearing values.** The brief's risk answers are all no and it is not irreversible; the enumeration still ran over the delivery diff (drainloop effect.go, handoff.go, engine.go, item.go, journal.go and the mutation script), all byte-identical at this source to the 2026-10-30 source. Literals found: the operation-key format at drainloop/effect.go:48, the event kinds at drainloop/effect.go:131, 134, 145 and 166, the verdict bindings at drainloop/effect.go:122, 152, 159 and 161, and the mutation harness timeouts (go test -timeout 30s, subprocess timeout 45) at drainloop/testdata/effect_mutations.py:64-65. handoff.go, engine.go, item.go and journal.go add no numeric or string constant beyond the kind names journal.go line 8 documents and the engine's existing scheduling kinds. Ranked by irreversibility, the key format and the hold bindings come first: a wrong one produces a duplicate external effect (a second pull request, comment or tag), which no edit and redeploy can take back. The harness timeouts are reversible test knobs and rank last.

- RISK-VALUE: DERIVED — OperationKey format = "effect-v1:%x" over sha256 of the JSON array [run, operation, target, subject] @ drainloop/effect.go:48 — the JSON array fixes coordinate boundaries, so no two coordinate tuples serialise to the same input; empty coordinates are refused (lines 39-42); sha256 makes a collision between distinct operations infeasible; the attempt identity is excluded, as the 2026-09-18 amendment requires, so a retry reuses the same key; and the version prefix keeps a later format distinguishable instead of silently missing a key a store already persisted.
- RISK-VALUE: DERIVED — event.Kind = "EFFECT-INTENT" @ drainloop/effect.go:145 (with "RECONCILE" @ drainloop/effect.go:131 and "EFFECT-DONE" @ drainloop/effect.go:134 and 166) — these are the exact kind names Task 3 fixes; the intent is recorded before Apply at line 154, giving the reconcile, intent, apply, done order Task 4 requires; and journal.go line 8 documents the same three names.
- RISK-VALUE: DERIVED — receipt lookup error ⇒ VerdictHold "reconcile could-not-check" @ drainloop/effect.go:122; intent record error ⇒ VerdictError "effect intent journal" @ drainloop/effect.go:152 — Task 4 and Task 3 name these outcomes literally, and the three-state instrument rule forbids reading an unreadable lookup as not-found.
- RISK-VALUE: DERIVED — unclassified Apply error ⇒ VerdictHold "effect outcome unknown" @ drainloop/effect.go:161 (only a provider-proven failure maps to VerdictFail "effect failed", line 159) — the 2026-10-02 amendment says an unknown result holds and never licenses a blind retry, and holding is the only safe reading of an error that may have followed the external write.

Review-gate questions, for the reviewer: row 3 removes the receipt lookup while the journal intent stays in place, and the store then holds records=2, so the receipt lookup is the control that catches the duplicate. Row 4's first test shows a failed intent record yields zero effects, and row 11 shows an unreadable receipt holds with zero re-apply.

**VERIFY: PASS** — 13 of 13 rows pass at source 2c6c21336a60: 9 check:ci rows in the closed container bracket and 4 host rows; all 13 rows executed.
### Non-implementer verifier re-witness — 2026-11-10 — claude-opus-5-5 (strong) as assay-verifier-app[bot]

Source 612750a12406f19a96a83e6ea7687d794f772f9f (merged main; the delivery 1746936e41cccd237d9bd9021cff1a128d3c1dfb is an ancestor). The CI auto-flip refused this item at that source because the 2026-11-02 witness ran at 2c6c21336a60 and files it speaks for have changed since, so the whole table was re-run fresh against this source; no earlier block was copied. Since 2c6c21336a60, drainloop effect.go, engine.go, handoff.go, item.go and journal.go are byte-identical. New drainloop files (budget.go, incarnation.go, ownership.go, their tests and the cell-checkpoint fixture) and the mutation script's new GE/16 mutants arrived through graph-execution/16 preparation work; none of them changes a line this brief delivered. Admission: deskdispatch --check-verifier exited 0 for this detached home and brief before any row ran, and again after this draft was written, with an identical binding. The runner is not the implementer. KUBECONFIG=/dev/null, no forge credential in any container environment, no commit, no push, no forge write.

- Rows 1, 2, 3, 4, 5, 10, 11, 12 and 13 (every check:ci row): statusgen verifyrun --open-bracket on the host (statusgen v1.0.81, release binary matching the house pin) at 08:37:08Z with a fresh empty module cache (receipt and cache outside the home), then statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,10,11,12,13 inside docker run --network none --read-only --cap-drop ALL --security-opt no-new-privileges with the verify-runner v1.0.81 image pinned by the digest in the release's verify-runner-image.txt (digest in the Container-Image line; linux/arm64, go1.27.3, git 2.56.0, statusgen v1.0.81), non-root uid 501:20, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, the module cache mounted read-only, tmpfs HOME, /tmp and build cache. The home was mounted read-only with only its drainloop directory writable, because row 3's mutation harness edits and restores a drainloop source file. Rows ran 08:37:30Z-08:37:44Z, the bracket closed at 08:37:54Z, and statusgen verifyrun --bracket-digest reported verdict=match. The second table below is the closed witness file, left as written.
- Rows 6, 7, 8 and 9 (class check, run on the darwin/arm64 host with statusgen v1.0.81; row 9 reads git history): the first table below is the tool's own write-mode statusgen verifyrun --rows 6,7,8,9 output, run 08:38:02Z-08:38:06Z after the container bracket closed, copied byte for byte from the tool's append; the home's brief was then restored and the home read clean.

Verification-Attestation: medici-finance/assay#6007 run=507898218940afb0c86e23cc3e64a088eaa00f7fa0423b24f2f2c2a7e94eaa06 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong


Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6007 run=507898218940afb0c86e23cc3e64a088eaa00f7fa0423b24f2f2c2a7e94eaa06 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=507898218940afb0c86e23cc3e64a088eaa00f7fa0423b24f2f2c2a7e94eaa06 source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:3ee1bd712de8ba884d07b28ff85418dd41ba9b6944eede6445c1bf059c894057 opened=2026-11-10T08:37:08Z closed=2026-11-10T08:37:54Z before=receipt after=check-verifier

**Supplemental observations (no acceptance credit; diagnostic only).** The witness records exit status and an output hash, so the Expect text of each row was read from a separate run of the same commands, 08:36:07Z-08:36:36Z, before the credited bracket opened. In the container, with the same image and mounts, row 2 printed "effect_test.go:98: RECONCILE records=1" and its named test PASS. Row 3 printed "KILLED receipt-bypassed (runtime assertion)", then "effect_test.go:96: records=2 kinds=map[CLAIM:2 EFFECT-DONE:1 EFFECT-INTENT:2 IDLE:2 LAND:2]" and "Totals: 1 killed, 0 survived, 0 compile-only", and git status was clean afterwards. Rows 4, 5 and 10-13 each printed PASS for every named test; row 12's six subtests all passed. The full mutation sweep killed all 16 of this brief's mutants and the first 3 GE/16 mutants by runtime assertion, then stopped with OSError on the 4th GE/16 mutant (contract-field-drift), which writes to a spec file outside the writable drainloop mount. The write was refused before any byte changed, and the home read clean. That mutant belongs to graph-execution/16 and no row of this brief runs it. On the host, row 6 counted 1 in effect.go, 2 in journal.go and 3 in README.md. Row 7 printed the enforcement-model line for "drainloop declared-effect recovery". Row 8 printed 5. Row 9 printed "summary: 5 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing". The credited row 1 and row 5 output hashes differ from the 2026-11-02 block. Both commands print go test timing, so the hash moves between runs while exit 0 holds.

**Risk-bearing values.** The brief's risk answers are all no and it is not irreversible; the enumeration still ran over the delivery diff (drainloop effect.go, handoff.go, engine.go, item.go, journal.go and the mutation script), whose delivered lines are unchanged at this source. Literals found: the operation-key format at drainloop/effect.go:48, the event kinds at drainloop/effect.go:131, 134, 145 and 166, the verdict bindings at drainloop/effect.go:122, 152, 159 and 161, and the mutation harness timeouts (go test -timeout 30s, subprocess timeout 45), now at drainloop/testdata/effect_mutations.py:237-238 after the GE/16 mutants were added above them, values unchanged. The timeouts are reversible test knobs and rank last. The new budget, ownership and incarnation files carry their own literals; they are graph-execution/16's deliverables and outside this item's diff, so they are not enumerated here.

- RISK-VALUE: DERIVED — OperationKey format = "effect-v1:%x" over sha256 of the JSON array [run, operation, target, subject] @ drainloop/effect.go:48 — the JSON array fixes coordinate boundaries, so no two coordinate tuples serialise to the same input; empty coordinates are refused (lines 39-42); sha256 makes a collision between distinct operations infeasible; the attempt identity is excluded, as the 2026-09-18 amendment requires, so a retry reuses the same key; and the version prefix keeps a later format distinguishable instead of silently missing a key a store already persisted.
- RISK-VALUE: DERIVED — event.Kind = "EFFECT-INTENT" @ drainloop/effect.go:145 (with "RECONCILE" @ drainloop/effect.go:131 and "EFFECT-DONE" @ drainloop/effect.go:134 and 166) — these are the exact kind names Task 3 fixes; the intent is recorded before Apply, giving the reconcile, intent, apply, done order Task 4 requires; and journal.go line 8 documents the same names.
- RISK-VALUE: DERIVED — receipt lookup error ⇒ VerdictHold "reconcile could-not-check" @ drainloop/effect.go:122; intent record error ⇒ VerdictError "effect intent journal" @ drainloop/effect.go:152 — Task 4 and Task 3 name these outcomes literally, and the three-state instrument rule forbids reading an unreadable lookup as not-found.
- RISK-VALUE: DERIVED — unclassified Apply error ⇒ VerdictHold "effect outcome unknown" @ drainloop/effect.go:161 (only a provider-proven failure maps to VerdictFail "effect failed", line 159) — the 2026-10-02 amendment says an unknown result holds and never licenses a blind retry, and holding is the only safe reading of an error that may have followed the external write.

Review-gate questions, for the reviewer: row 3 removes the receipt lookup while the journal intent stays in place, and the store then holds records=2, so the receipt lookup is the control that catches the duplicate. Row 4's first test shows a failed intent record yields zero effects, and row 11 shows an unreadable receipt holds with zero re-apply.

**VERIFY: PASS** — 13 of 13 rows pass at source 612750a12406: 9 check:ci rows in the closed container bracket and 4 host rows; all 13 rows executed.
### Correction to the 2026-11-10 re-witness — 2026-11-10 — claude-opus-5-5 (strong) as assay-verifier-app[bot]

Review of medici-finance/assay#6013 found that two sentences in the block above are false. Each claim below was re-derived in a full clone of this repository at the landed Evidence commit; none is copied from the review.

Retracted. The sentence on brief line 333 saying the graph-execution/16 preparation additions change no line this brief delivered is withdrawn. So is the sentence on brief line 366 saying the mutation script's delivered lines are unchanged at this source. Both are wrong for drainloop/testdata/effect_mutations.py. The other delivered files named there (drainloop effect.go, handoff.go, engine.go, item.go and journal.go) were checked again with git diff --quiet between 2c6c21336a60 and 612750a12406 and are byte-identical, so the claim stands for them.

What changed. git blame -s 2c6c21336a60 on the mutation script attributes two lines to the delivery commit 1746936e4: line 60, the guard that stops with "mutation site is not unique" when the mutation's old text occurs other than once in the source, and line 62, the write of source.replace(old, new) to the target file. git diff 2c6c21336a60 612750a12406 on the same file deletes exactly those two lines. Nothing else is deleted. In their place git blame at 612750a12406 attributes lines 229-233 and 235 to commit ed209c766, a graph-execution/16 preparation change. They build a list of edits, taking old itself when old is a list and otherwise the single pair (old, new). Then for each edit they apply the same uniqueness guard against the text built so far and replace it, and they write the result with path.write_text(mutated). Every other line of the run loop is still attributed to 1746936e4 at 612750a12406, now at lines 224-228 and 234-247: the read of the original bytes, the go test call with its 30s and 45 timeouts at lines 237-238, the kill test, and the finally clause that writes the original bytes back.

Equivalence for this brief's mutants. Parsing the first mutations list shows 16 entries, and none has a list as its old text. That covers every mutant this brief delivered, receipt-bypassed included, which occurs once. For a string old, the new loop runs one edit, (old, new), and checks mutated.count(old) on a text equal to the original source, which is the old count(old) guard. It then replaces old with new once, since the guard ensures one occurrence, and writes the same text the deleted line 62 wrote. The behaviour is therefore identical for every single-edit mutant; the list form is reached only by graph-execution/16 mutants. Row 3's credited container run in the closed bracket above runs only receipt-bypassed and passed with exit 0. Its output hash, sha256:12385f2e6e1b, is the same as the 2026-10-29, 2026-10-30 and 2026-11-02 blocks, all run before this rewrite. The diagnostic run before the bracket printed "KILLED receipt-bypassed (runtime assertion)" and "Totals: 1 killed, 0 survived, 0 compile-only", and the home's git status was empty after both runs, so the source was restored.

Row 9's output hash. It moved from sha256:ca8d6a8810bd on 2026-11-02 to sha256:7fccd2910bc2 here; 2026-10-29 and 2026-10-30 both read sha256:76cf4afdba5c. Re-running row 9's command in the clone with the installed statusgen v1.0.81 gave sha256:7fccd2910bc2 again, as the hash of the command's standard error followed by its standard output. Standard output is only the expected summary line, "summary: 5 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing", which the row's grep -Fx requires. Standard error carries 16 lines. 15 are assay-config lines echoing the operator's local roster configuration, and the last is statusgen's PRODUCER-DELIVERY: COULD-NOT-CHECK notice. The hash therefore moves whenever the statusgen version's notice text or the local roster configuration changes, while the row's pass condition does not. The 2026-11-02 run used statusgen v1.0.69, but no v1.0.69 binary and no copy of that day's standard error is retained here. The specific cause of the ca8d6a8810bd to 7fccd2910bc2 change is therefore not reproduced; it is consistent with the version or configuration change but remains unexplained in detail.

**VERIFY: PASS** — correction: the mutation script's run loop lost two delivered lines to a graph-execution/16 rewrite that is equivalent for all 16 of this brief's single-edit mutants; the 13-of-13 verdict above is unchanged.
### Non-implementer verifier re-witness — 2026-11-13 — claude-opus-5-5 (strong) as assay-verifier-app[bot]

Source f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e (merged main; the delivery 1746936e41cccd237d9bd9021cff1a128d3c1dfb is an ancestor). The whole table was re-run fresh against this source; no earlier block was copied. Between the 2026-11-10 re-witness source 612750a12406 and this source, git diff over drainloop and docs/enforcement-model.md is empty, and the only commits that touch this brief are its two Evidence landings. Admission: deskdispatch --check-verifier exited 0 for this detached home and brief before any row ran, and again after this draft was written, with an identical binding. The runner is not the implementer. KUBECONFIG=/dev/null, no forge credential in any container environment, no commit, no push and no forge write during the run.

- Rows 1, 2, 3, 4, 5, 10, 11, 12 and 13 (every check:ci row): statusgen verifyrun --open-bracket on the host (statusgen v1.0.83) at 04:39:24Z with a fresh module cache (receipt and cache outside the home), then statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,10,11,12,13 inside docker run --network none --read-only --cap-drop ALL --security-opt no-new-privileges on the verify-runner v1.0.83 image pinned by digest (Container-Image line; linux/arm64, go1.27.3, git 2.56.0, Python 3.11.2, statusgen v1.0.83), non-root uid 501:20, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, the module cache mounted read-only, tmpfs HOME, /tmp and build cache. The home was mounted read-only with only its drainloop directory writable, because row 3's mutation harness edits and restores a drainloop source file; the git directory was mounted read-only. Rows ran 04:39:24Z-04:39:33Z, the bracket closed at 04:39:36Z, statusgen verifyrun --bracket-digest reported verdict=match, and the home read clean afterwards. The second table below is the closed witness file, left as written.
- Rows 6, 7, 8 and 9 (class check, on the darwin/arm64 host with statusgen v1.0.83 and go1.27.4, under env -i with a minimal PATH holding the desk tools, go, git, jq and python3; row 9 reads git history): the first table below is the tool's own write-mode statusgen verifyrun --rows 6,7,8,9 append, run 04:40:41Z-04:40:46Z after the bracket closed, left as written. An earlier host attempt, 04:40:12Z-04:40:17Z, was discarded for an environment fault: the minimal PATH held a copied go binary that could not locate its GOROOT, so row 8's go run printed "go: cannot find GOROOT directory: 'go' binary is trimmed and GOROOT is not set" and the row's grep -c LAND exited 1. Rows 6, 7 and 9 passed in that attempt with the same output hashes as below. The PATH entry was repointed at the installed toolchain, the four rows ran again, and the discarded attempt's appended table was removed from this block.

Verification-Attestation: medici-finance/assay#6378 run=b1247ab1b91a54a2fbc131d348d56f43e0cea142bf07c0e94fbedacd941aca1f source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6378 run=b1247ab1b91a54a2fbc131d348d56f43e0cea142bf07c0e94fbedacd941aca1f source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b1247ab1b91a54a2fbc131d348d56f43e0cea142bf07c0e94fbedacd941aca1f source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:7c3a778c498f8066b02c8c9df57cec55715160da0bdcb9297322f6211f83dfa2 opened=2026-11-13T04:39:24Z closed=2026-11-13T04:39:36Z before=receipt after=check-verifier

**Supplemental observations (no acceptance credit; diagnostic only).** The witness records exit status and an output hash, so the Expect text of each row was read from a separate run of the same commands after the credited runs. In the container, with the same image and mounts, 04:41:08Z-04:41:11Z: row 2's test printed "effect_test.go:98: RECONCILE records=1" and its named test PASS. Row 3 printed "KILLED receipt-bypassed (runtime assertion)", then "effect_test.go:96: records=2 kinds=map[CLAIM:2 EFFECT-DONE:1 EFFECT-INTENT:2 IDLE:2 LAND:2]" and "Totals: 1 killed, 0 survived, 0 compile-only", and afterwards the home's git status showed only this Evidence edit, so the source was restored. Rows 4, 5 and 10-13 each printed PASS for every named test; row 12's six subtests all passed. On the host at 04:41:21Z, row 6 counted 1 in effect.go, 2 in journal.go and 3 in README.md. Row 7 printed line 213, the "drainloop declared-effect recovery" row: the adapter-specific idempotency/fencing guarantee depends on the provider's actual dedupe and ownership enforcement, unknown outcomes hold wherever deduplication or authoritative absence cannot be enforced, and bypasses are only attributed, never an unconditional exactly-once guarantee. Row 8's demo output counted 5 LAND lines, items 1 to 5 each landing verdict=pass. Row 9 printed "summary: 5 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing". The row 3, 6, 7, 8, 9 and 10 output hashes equal the 2026-11-10 block's; rows 1, 2, 4 and 5 print go test timing, so their hashes move between runs while exit 0 holds.

**Risk-bearing values.** The brief's risk answers are all no and it is not irreversible; the enumeration still ran over the delivery diff (drainloop effect.go, handoff.go, engine.go, item.go, journal.go and the mutation script), whose files are byte-identical to the 2026-11-10 source. Literals found, each re-read at this source: the operation-key format at drainloop/effect.go:48, the event kinds at drainloop/effect.go:131, 134, 145 and 166, the verdict bindings at drainloop/effect.go:122, 152, 159 and 161, and the mutation harness timeouts (go test -timeout 30s, subprocess timeout 45) at drainloop/testdata/effect_mutations.py:237-238. The key format and the hold bindings rank first: a wrong one produces a duplicate external effect, which no edit and redeploy can take back. The timeouts are reversible test knobs and rank last.

- RISK-VALUE: DERIVED — OperationKey format = "effect-v1:%x" over sha256 of the JSON array [run, operation, target, subject] @ drainloop/effect.go:48 — the JSON array fixes coordinate boundaries, so no two coordinate tuples serialise to the same input; empty coordinates are refused (lines 39-42); sha256 makes a collision between distinct operations infeasible; the attempt identity is excluded, as the 2026-09-18 amendment requires, so a retry reuses the same key; and the version prefix keeps a later format distinguishable instead of silently missing a key a store already persisted.
- RISK-VALUE: DERIVED — event.Kind = "EFFECT-INTENT" @ drainloop/effect.go:145 (with "RECONCILE" @ drainloop/effect.go:131 and "EFFECT-DONE" @ drainloop/effect.go:134 and 166) — these are the exact kind names Task 3 fixes; the intent is recorded before Apply, giving the reconcile, intent, apply, done order Task 4 requires; and journal.go line 8 documents the same names.
- RISK-VALUE: DERIVED — receipt lookup error ⇒ VerdictHold "reconcile could-not-check" @ drainloop/effect.go:122; intent record error ⇒ VerdictError "effect intent journal" @ drainloop/effect.go:152 — Task 4 and Task 3 name these outcomes literally, and the three-state instrument rule forbids reading an unreadable lookup as not-found.
- RISK-VALUE: DERIVED — unclassified Apply error ⇒ VerdictHold "effect outcome unknown" @ drainloop/effect.go:161 (only a provider-proven failure maps to VerdictFail "effect failed", line 159) — the 2026-10-02 amendment says an unknown result holds and never licenses a blind retry, and holding is the only safe reading of an error that may have followed the external write.

Review-gate questions, for the reviewer: row 3 removes the receipt lookup while the journal intent stays in place, and the store then holds records=2, so the receipt lookup is the control that catches the duplicate. Row 4's first test shows a failed intent record yields zero effects, and row 11 shows an unreadable receipt holds with zero re-apply.

**VERIFY: PASS** — 13 of 13 rows pass at source f9c836b11e51: 9 check:ci rows in the closed container bracket and 4 host rows; all 13 rows executed.
### Non-implementer verifier re-witness — 2026-11-13 (second, source 48e6fddbec36) — claude-opus-5-5 (strong) as assay-verifier-app[bot]

Source 48e6fddbec36ccf2e2b9e5da720244c450796021 (merged main; the delivery 1746936e41cccd237d9bd9021cff1a128d3c1dfb is an ancestor). The whole table was re-run fresh against this source; no earlier block was copied. Between the earlier 2026-11-13 re-witness source f9c836b11e51 and this source, git diff over drainloop and docs/enforcement-model.md is empty, and the only commit that touches this brief is that block's Evidence landing. Admission: deskdispatch --check-verifier exited 0 for this detached home and brief before any row ran, and again after this draft was written, with an identical binding. The runner is not the implementer. KUBECONFIG=/dev/null, no forge credential in any container environment, no commit, no push and no forge write during the run.

- Rows 6, 7, 8 and 9 (class check, on the darwin/arm64 host with statusgen v1.0.83 and go1.27.4, under env -i with a minimal PATH holding the desk tools, the installed go toolchain, git, jq and python3; row 9 reads git history): the first table below is the tool's own write-mode statusgen verifyrun --rows 6,7,8,9 append, run 23:31:50Z-23:31:58Z after the bracket closed, left as written.
- Rows 1, 2, 3, 4, 5, 10, 11, 12 and 13 (every check:ci row): statusgen verifyrun --open-bracket on the host (statusgen v1.0.83) with a fresh module cache (receipt and cache outside the home), opened 23:30:09Z, then statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,10,11,12,13 inside docker run --network none --read-only --cap-drop ALL --security-opt no-new-privileges on the verify-runner v1.0.83 image pinned by digest (Container-Image line; linux/arm64, go1.27.3, statusgen v1.0.83), non-root uid 501:20, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, the module cache mounted read-only, tmpfs HOME, /tmp and build cache. The home was mounted read-only with only its drainloop directory writable, because row 3's mutation harness edits and restores a drainloop source file; the git directory was mounted read-only. Rows ran 23:30:54Z-23:31:05Z, the bracket closed at 23:31:22Z, statusgen verifyrun --bracket-digest reported verdict=match, and the home read clean afterwards. The second table below is the closed witness file, left as written. One attempt, no discarded run.

Verification-Attestation: medici-finance/assay#6453 run=1b1003632dafcd290cca5dee9a1947c93765191ce46601744430ce9a7254a243 source=48e6fddbec36ccf2e2b9e5da720244c450796021 brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:7d04515fc1312b886caf67a8c15a983515f2798b2db96a0d9af223653ad34265
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6453 run=1b1003632dafcd290cca5dee9a1947c93765191ce46601744430ce9a7254a243 source=48e6fddbec36ccf2e2b9e5da720244c450796021 brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1b1003632dafcd290cca5dee9a1947c93765191ce46601744430ce9a7254a243 source=48e6fddbec36ccf2e2b9e5da720244c450796021 tree=sha256:7d04515fc1312b886caf67a8c15a983515f2798b2db96a0d9af223653ad34265 witness=sha256:9f1bc471693250620e8ade591adad3c0d5118951d93a7f35cd3f1fe313e525ae opened=2026-11-13T23:30:09Z closed=2026-11-13T23:31:22Z before=receipt after=check-verifier

**Supplemental observations (no acceptance credit; diagnostic only).** The witness records exit status and an output hash, so the Expect text of each row was read from a separate run of the same commands after the credited runs. In the container, with the same image and mounts, 23:32:06Z-23:32:10Z: row 2's test printed "effect_test.go:98: RECONCILE records=1" and its named test PASS. Row 3 printed "KILLED receipt-bypassed (runtime assertion)", then "effect_test.go:96: records=2 kinds=map[CLAIM:2 EFFECT-DONE:1 EFFECT-INTENT:2 IDLE:2 LAND:2]" and "Totals: 1 killed, 0 survived, 0 compile-only", and afterwards the home's git status showed only this Evidence edit, so the source was restored. Rows 4, 5 and 10-13 each printed PASS for every named test; row 12's six subtests all passed. On the host at 23:32:19Z, row 6 counted 1 in effect.go, 2 in journal.go and 3 in README.md. Row 7 printed line 213, the "drainloop declared-effect recovery" row: the adapter-specific idempotency/fencing guarantee depends on the provider's actual dedupe and ownership enforcement, unknown outcomes hold wherever deduplication or authoritative absence cannot be enforced, and bypasses are only attributed, never an unconditional exactly-once guarantee. Row 8's demo output counted 5 LAND lines, items 1 to 5 each landing verdict=pass. Row 9 printed "summary: 5 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing". The row 3, 6, 7, 8, 9, 10, 11, 12 and 13 output hashes equal the earlier 2026-11-13 block's; rows 1, 2, 4 and 5 print go test timing, so their hashes move between runs while exit 0 holds.

**Risk-bearing values.** The brief's risk answers are all no and it is not irreversible; the enumeration still ran over the delivery diff (drainloop effect.go, handoff.go, engine.go, item.go, journal.go and the mutation script), whose files are byte-identical to the earlier 2026-11-13 source. Literals found, each re-read at this source: the operation-key format at drainloop/effect.go:48, the event kinds at drainloop/effect.go:131, 134, 145 and 166, the verdict bindings at drainloop/effect.go:122, 152, 159 and 161, and the mutation harness timeouts (go test -timeout 30s, subprocess timeout 45) at drainloop/testdata/effect_mutations.py:237-238. The key format and the hold bindings rank first: a wrong one produces a duplicate external effect, which no edit and redeploy can take back. The timeouts are reversible test knobs and rank last.

- RISK-VALUE: DERIVED — OperationKey format = "effect-v1:%x" over sha256 of the JSON array [run, operation, target, subject] @ drainloop/effect.go:48 — the JSON array fixes coordinate boundaries, so no two coordinate tuples serialise to the same input; empty coordinates are refused (lines 39-42); sha256 makes a collision between distinct operations infeasible; the attempt identity is excluded, as the 2026-09-18 amendment requires, so a retry reuses the same key; and the version prefix keeps a later format distinguishable instead of silently missing a key a store already persisted.
- RISK-VALUE: DERIVED — event.Kind = "EFFECT-INTENT" @ drainloop/effect.go:145 (with "RECONCILE" @ drainloop/effect.go:131 and "EFFECT-DONE" @ drainloop/effect.go:134 and 166) — these are the exact kind names Task 3 fixes; the intent is recorded before Apply, giving the reconcile, intent, apply, done order Task 4 requires; and journal.go line 8 documents the same names.
- RISK-VALUE: DERIVED — receipt lookup error ⇒ VerdictHold "reconcile could-not-check" @ drainloop/effect.go:122; intent record error ⇒ VerdictError "effect intent journal" @ drainloop/effect.go:152 — Task 4 and Task 3 name these outcomes literally, and the three-state instrument rule forbids reading an unreadable lookup as not-found.
- RISK-VALUE: DERIVED — unclassified Apply error ⇒ VerdictHold "effect outcome unknown" @ drainloop/effect.go:161 (only a provider-proven failure maps to VerdictFail "effect failed", line 159) — the 2026-10-02 amendment says an unknown result holds and never licenses a blind retry, and holding is the only safe reading of an error that may have followed the external write.

Review-gate questions, for the reviewer: row 3 removes the receipt lookup while the journal intent stays in place, and the store then holds records=2, so the receipt lookup is the control that catches the duplicate. Row 4's first test shows a failed intent record yields zero effects, and row 11 shows an unreadable receipt holds with zero re-apply.

**VERIFY: PASS** — 13 of 13 rows pass at source 48e6fddbec36: 9 check:ci rows in the closed container bracket and 4 host rows; all 13 rows executed.

### Non-implementer verifier re-witness — 2026-11-19 (source 84af92982ad6) — claude-opus-5-5 (strong) as assay-verifier-app[bot]

Source 84af92982ad6ec1bbbd39473440bc7eba9833707 (merged main; the delivery 1746936e41cccd237d9bd9021cff1a128d3c1dfb, merged by medici-finance/assay#4788, is an ancestor). The whole table was re-run fresh; no earlier block was copied. Since the second 2026-11-13 source 48e6fddbec36, the only change under drainloop or docs/enforcement-model.md is the Go toolchain bump, which adds `toolchain go1.27.4` to drainloop/go.mod. Admission: deskdispatch --check-verifier exited 0 for this detached home and brief before any row ran. The runner is not the implementer. KUBECONFIG=/dev/null, no forge credential in any container environment, no commit, no push and no forge write during the run. The host steps ran under the kit's verifier Git environment, with the cwd at the home root and TMPDIR and GOCACHE outside the home.

- Rows 6, 7, 8 and 9 (class check, on the darwin/arm64 host, statusgen v1.0.88, go1.27.4, git 2.56.1): the first table below is the tool's own write-mode statusgen verifyrun --rows 6,7,8,9 append, run 14:29:03Z-14:29:11Z before the bracket opened, left as written.
- Rows 1, 2, 3, 4, 5, 10, 11, 12 and 13 (every check:ci row), run last: statusgen verifyrun --open-bracket on the host with a fresh module cache (receipt and cache outside the home), opened 14:29:35Z. Then statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,10,11,12,13 ran inside docker run --network none --read-only --cap-drop ALL --security-opt no-new-privileges on the verify-runner v1.0.88 image pinned by its index digest (Container-Image line; linux/arm64, go1.27.4, git 2.56.1, statusgen v1.0.88), as uid 501:20, with GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, the module cache mounted read-only and tmpfs HOME and /tmp. The home was mounted read-only with only its drainloop directory writable, because row 3's mutation harness edits and restores a drainloop source file. The git directory was mounted read-only. Rows ran 14:30:08Z-14:30:24Z, the bracket closed at 14:30:35Z, statusgen verifyrun --bracket-digest reported verdict=match, and the home read clean apart from this Evidence edit. The second table below is the closed witness file, left as written. Two attempts: the host selection (uncredited until landing) and then this bracket.

Verification-Attestation: medici-finance/assay#7196 run=c65710d33dadc2b6c7dcf7bbb6b6bbfac00302fea53c47ead5a00315833e502d source=84af92982ad6ec1bbbd39473440bc7eba9833707 brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:d35059bda18af0ffb125fba4f7de36ff342658e7941335e1e83292f205a745b5
Container-Image: sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7196 run=c65710d33dadc2b6c7dcf7bbb6b6bbfac00302fea53c47ead5a00315833e502d source=84af92982ad6ec1bbbd39473440bc7eba9833707 brief=docs/streams/graph-execution/brief-04-recovery-contract.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c65710d33dadc2b6c7dcf7bbb6b6bbfac00302fea53c47ead5a00315833e502d source=84af92982ad6ec1bbbd39473440bc7eba9833707 tree=sha256:d35059bda18af0ffb125fba4f7de36ff342658e7941335e1e83292f205a745b5 witness=sha256:9d9dda30817b3941454db4dae4608428ab4288c7cc2c7b9a3f905b29bbad9287 opened=2026-11-19T14:29:35Z closed=2026-11-19T14:30:35Z before=receipt after=check-verifier

**Supplemental observations (no acceptance credit; diagnostic only).** The witness records exit status and an output hash, so each row's Expect text was read from a separate run of the same commands after the bracket closed. In the container, with the same image and mounts, 14:30:47Z-14:30:51Z: row 2's test printed "effect_test.go:98: RECONCILE records=1" and its named test PASS. Row 3 printed "KILLED receipt-bypassed (runtime assertion)", then "effect_test.go:96: records=2 kinds=map[CLAIM:2 EFFECT-DONE:1 EFFECT-INTENT:2 IDLE:2 LAND:2]" and "Totals: 1 killed, 0 survived, 0 compile-only". Afterwards the home's git status showed only this Evidence edit, so the source was restored. Rows 4, 5 and 10-13 each printed PASS for every named test, and row 12's six subtests all passed. On the host at 14:31:01Z, row 6 counted 1 in effect.go, 2 in journal.go and 3 in README.md. Row 7 printed line 213, the "drainloop declared-effect recovery" row: the adapter-specific idempotency/fencing guarantee depends on the provider's actual dedupe and ownership enforcement, unknown outcomes hold wherever deduplication or authoritative absence cannot be enforced, and bypasses are only attributed, never an unconditional exactly-once guarantee. Row 8's demo output counted 5 LAND lines, items 1 to 5 each landing verdict=pass. Row 9 printed "summary: 5 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing". The output hashes for rows 3, 6, 7, 8, 9, 10, 11, 12 and 13 equal the 2026-11-13 blocks' hashes. Rows 1, 2, 4 and 5 print go test timing, so their hashes move between runs while exit 0 holds.

**Risk-bearing values.** The brief's risk answers are all no and it is not irreversible. The enumeration still ran over the delivery diff (drainloop effect.go, handoff.go, engine.go, item.go, journal.go and the mutation script), which is unchanged since 48e6fddbec36. Literals found, each re-read at this source: the operation-key format at drainloop/effect.go:48; the event kinds at drainloop/effect.go:131, 134, 145 and 166; the verdict bindings at drainloop/effect.go:122, 152, 159 and 161; the mutation harness timeouts (go test -timeout 30s, subprocess timeout 45) at drainloop/testdata/effect_mutations.py:237-238; and the new `toolchain go1.27.4` line in drainloop/go.mod. The key format and the hold bindings rank first, because a wrong one produces a duplicate external effect that no edit and redeploy can take back. The timeouts and the toolchain pin are reversible build and test knobs, so they rank last.

- RISK-VALUE: DERIVED — OperationKey format = "effect-v1:%x" over sha256 of the JSON array [run, operation, target, subject] @ drainloop/effect.go:48 — the JSON array fixes coordinate boundaries, so distinct coordinate tuples never serialise to the same input. Empty coordinates are refused (lines 39-42), and sha256 makes a collision between distinct operations infeasible. The attempt identity is excluded, as the 2026-09-18 amendment requires, so a retry reuses the same key. The version prefix keeps a later format distinguishable, so it cannot silently miss a key a store already persisted.
- RISK-VALUE: DERIVED — event.Kind = "EFFECT-INTENT" @ drainloop/effect.go:145 (with "RECONCILE" @ drainloop/effect.go:131 and "EFFECT-DONE" @ drainloop/effect.go:134 and 166) — these are the exact kind names Task 3 fixes. The intent is recorded before Apply, which gives the reconcile, intent, apply, done order Task 4 requires.
- RISK-VALUE: DERIVED — receipt lookup error ⇒ VerdictHold "reconcile could-not-check" @ drainloop/effect.go:122; intent record error ⇒ VerdictError "effect intent journal" @ drainloop/effect.go:152 — Tasks 3 and 4 name these outcomes literally, and the three-state instrument rule forbids reading an unreadable lookup as not-found.
- RISK-VALUE: DERIVED — unclassified Apply error ⇒ VerdictHold "effect outcome unknown" @ drainloop/effect.go:161 (only a provider-proven failure maps to VerdictFail "effect failed", line 159) — the 2026-10-02 amendment says an unknown result holds and never licenses a blind retry. Holding is the only safe reading of an error that may have followed the external write.

Review-gate questions, for the reviewer: row 3 removes the receipt lookup while the journal intent stays in place, and the store then holds records=2, so the receipt lookup is the control that catches the duplicate. Row 4's first test shows a failed intent record yields zero effects, and row 11 shows an unreadable receipt holds with zero re-apply.

**VERIFY: PASS** — 13 of 13 rows pass at source 84af92982ad6: 9 check:ci rows in the closed container bracket and 4 host rows; all 13 rows executed.

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
The reviewer answers, in the verdict: does any Verify row prove the receipt lookup catches the
duplicate with the journal layer bypassed (row 3), and does any row prove the journal intent
catches it with the store unreadable (row 4, second test)? Both must be yes.
