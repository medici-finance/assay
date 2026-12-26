---
brief: assay:assay:graph-execution:45
title: A named consumer starts from a receipt for the producer's landed delivery
why: >-
  A consumer that only needs a producer's landed interface still waits for the producer's full
  verification, and the board cannot say why. A receipt that binds the landed revision and the
  passing contract test to one named consumer lets that consumer start, and shows the exact hold
  and its owner when it cannot.
wave: 1
depends: ["graph-execution/01"]
unblocks: ["desk-containers/29"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
id: fc944259-9638-46c7-9b52-5712c2e983bf
authored: 2026-12-08 by assay-desk-app[bot]
exec-tier: strong
exec-tier-why: The rule changes a dependency satisfaction across the board, eligibility and pickup, and must stay exact under stale and mismatched subjects.
domain: complicated
outcome: none
sources:
  - docs/streams/graph-execution/brief-01-eligibility-evaluator.md
  - docs/streams/build-less-brittle/design-delivery-binding.md
  - docs/consumer-delivery-checks.md
  - docs/streams/desk-containers/brief-29-qualify-the-kubernetes-desk-cell-and-operator-recovery-end-to-end.md
  - docs/streams/graph-execution/brief-25-publication-review-bridge.md
  - https://github.com/medici-finance/assay/issues/8598
  - freshness-checked 2026-12-08 @ a0163c29e9 (origin/main)
consumers:
  - "statusgen/evaluation/eligibility.go: fixed-here"
  - "statusgen/nextup.go: fixed-here"
  - "statusgen/flow.go: fixed-here (dependencySatisfiedAt and eligibleAt count a receipt-satisfied handoff edge as satisfied)"
  - "statusgen/drivefrontier.go: fixed-here (briefFrontierState shows the handoff hold, not a plain dependency wait)"
  - "statusgen/brieffile.go: fixed-here (parses and lints handoffs:)"
  - "schemas/brief-v2.json: fixed-here (admits handoffs:)"
  - "schemas/brief-v3.json: fixed-here (admits handoffs:, inherited from brief-v2)"
  - "schemas/brief-v4.json: fixed-here (admits handoffs:, inherited from brief-v3)"
  - "statusgen/evidenceactor.go: fixed-here (its blame and actor-classification helpers move into statusgen/evidenceattr, which the section-level check and the receipt's per-line check both call; the section-level check's verdicts are unchanged)"
  - "tools/desk/cmd/deskdispatch/pickup.go: fixed-here"
  - "spec/brief-v1.md: fixed-here"
  - "docs/lifecycle.md: fixed-here"
  - "docs/dependency-graph-design.md: fixed-here"
  - "docs/contracts.md: fixed-here (S-eligibility gains the receipt observation)"
  - "tools/desk/cmd/deskboard/admission.go: out-of-scope (pickup holds there are milestone-support/10 design work; this brief adds its recheck at pickupAdmit only)"
  - "merge-time delivery bindings: out-of-scope (not implemented; the receipt derives the delivery itself and reads a binding once one exists)"
  - "desk-containers/29 qualification journey: follow-up desk-containers/29 (consumes the receipt, holds and pickup recheck on a real profile)"
files:
    - statusgen/evaluation/eligibility.go
    - statusgen/nextup.go
    - statusgen/flow.go
    - statusgen/drivefrontier.go
    - statusgen/brieffile.go
    - schemas/brief-v2.json
    - schemas/brief-v3.json
    - schemas/brief-v4.json
    - statusgen/evidenceactor.go
    - statusgen/evidenceattr/
    - statusgen/transcribeverdict.go
    - statusgen/autoflip.go
    - statusgen/deliveryfiles.go
    - statusgen/briefdelivery.go
    - statusgen/consumerreceipt/
    - tools/desk/cmd/deskdispatch/pickup.go
    - spec/brief-v1.md
    - docs/lifecycle.md
    - docs/dependency-graph-design.md
    - docs/contracts.md
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd statusgen && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestConsumerReceiptDerive$'' ./... > "$o" && grep -q -- ''--- PASS: TestConsumerReceiptDerive'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: The receipt of a handoff no longer states the parent of the landed commit.
    text: A fixture repository with a merge commit yields one receipt naming the landing commit, its first parent, the delivering PR and the contract result with its source. Comparing the landing commit without its first parent makes the test fail.
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: cd statusgen && GOWORK=off go test ./board ./tree ./gate -run '^(TestHandoff|TestHandoffRunOnGitLab|TestHandoffOfWorkThatStands|TestOnlyAPassThatCounts|TestSinceLanding|TestPassIsBoundToCheckAndCode|TestNobodyVerifiesTheirOwnWork|TestOnlyAVerifierOrAPersonMayRun|TestHistoryIsAppendOnly|TestAForgeThatSignsNothing|TestARunWithoutWhatDoesNotCount|TestARowIsJudgedByWhoWroteIt)$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestHandoff \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestHandoffRunOnGitLab \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestHandoffOfWorkThatStands \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOnlyAPassThatCounts \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestSinceLanding \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPassIsBoundToCheckAndCode \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestNobodyVerifiesTheirOwnWork \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOnlyAVerifierOrAPersonMayRun \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestHistoryIsAppendOnly \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAForgeThatSignsNothing \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestHandoff/not_landed \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestHandoff/landed,_contract_not_run \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestHandoff/run_is_older_than_the_landing \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestHandoff/contract_failed \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestHandoff/contract_passed \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestPassIsBoundToCheckAndCode/code_from_before_the_delivery \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestPassIsBoundToCheckAndCode/code_that_never_landed \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestPassIsBoundToCheckAndCode/an_unnamed_commit \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestPassIsBoundToCheckAndCode/a_dirty_tree \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestPassIsBoundToCheckAndCode/the_delivery_before_the_latest \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestNobodyVerifiesTheirOwnWork/plainly \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestNobodyVerifiesTheirOwnWork/under_the_verifier''s_name \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestNobodyVerifiesTheirOwnWork/under_a_name_with_no_id \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestNobodyVerifiesTheirOwnWork/from_a_commit_whose_author_has_no_id \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestOnlyAVerifierOrAPersonMayRun/with_the_verifier''s_name \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestOnlyAVerifierOrAPersonMayRun/another_role \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestOnlyAVerifierOrAPersonMayRun/mapped_by_login_only \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestHistoryIsAppendOnly/turn_it_into_a_pass \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestAForgeThatSignsNothing/nobody_says_so \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestARunWithoutWhatDoesNotCount \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestARowIsJudgedByWhoWroteIt \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestPassIsBoundToCheckAndCode/a_short_hash \('}
    text: 'Each case yields one hold code and its owner: no delivery, a partial delivery, no contract Evidence row, a contract row recorded by a non-verifier identity or against another commit, a row whose commit claims the verifier''s login without its pinned numeric id, a row whose `Runner` SHA carries `+dirty` or `+unknown`, a verifier-owned Evidence section with a contract row added by the implementer, a contract row at the landing commit later rewritten to another subject, a same-name check run from another App on the landing commit offered as the result, contract failed, producer version bumped, delivery reverted, later delivery, other consumer. An unreadable forge yields could-not-check with its reason. A roster verifier entry without a numeric id, or a GitLab verifier, yields could-not-check with the reason `verifier-not-id-pinned`, never a receipt. An unrelated pending release check on the producer leaves the consumer admitted. Accepting any consumer id, a contract result from any identity, a section-level actor match in place of the row''s own lines, or a LOGIN-ONLY match makes the test fail.'
    unmatched:
      - 'That a check run of the same name by another app, or an open check of a release, changes nothing: the new statusgen reads no such check runs for a handoff.'
      - 'That a run on `<commit>+unknown` doesn''t count: only `+dirty` and a run without a commit are tested; both go the same way as any commit that isn''t in the history.'
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: '(cd statusgen && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestEligibilityHandoffEdge$'' ./... > "$o" && grep -q -- ''--- PASS: TestEligibilityHandoffEdge'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: No test shows that a drive gives the same answer about a handoff as the board, and the report that the rest of the check is about was dropped.
    text: An edge without a handoff still waits for verified. An edge with a valid receipt observation is satisfied, and the flow and frontier readers agree. With no observation the edge is could-not-check with reason `receipt-unavailable-offline` and unsatisfied. A second unsatisfied edge, a `gates:` entry or an undecided human gate still hold the consumer. Letting a receipt satisfy a release gate makes the test fail.
  - id: "4"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestPickupRechecksReceipt$'' ./cmd/deskdispatch/ > "$o" && grep -q -- ''--- PASS: TestPickupRechecksReceipt'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'A replay runs in order: waiting, receipt, pickup, first consumer test against the landing commit. A receipt made stale between snapshot and pickup, or one naming another consumer, holds pickup with no claim. A receipt, digest or contract result supplied in the dispatch request is ignored: with no valid derived receipt, pickup holds. Skipping the recheck, or trusting a supplied digest, makes the test fail.'
  - id: "5"
    class: ci
    tags: [flow, dereference]
    run: '(cd statusgen && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestBoardDeliveryWaits$'' ./... > "$o" && grep -q -- ''--- PASS: TestBoardDeliveryWaits'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: The board lists only handoffs that still wait, not the accepted ones with their receipt.
    text: The golden STATUS.md shows each waiting consumer with either the receipt digest and landing commit or the hold code and owner. A tree without `handoffs:` renders byte-identically to the pre-change golden.
  - id: "6"
    class: host
    tags: [flow]
    run: test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && statusgen --root . --consumers --brief graph-execution/45 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: only for the named landed delivery and its first parent; every fixed-here entry is touched by the delivery and every follow-up names an existing brief; record exact corroborated/disproved/unchecked counts, 0 disproved
  - id: "7"
    class: ci
    tags: [flow, mutation]
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      s="$d/r/docs/streams"; mkdir -p "$d/h/.config/assay" "$s/hx/records/01" "$d/r/web" && : > "$s/hx/records/01/import.jsonl" || exit 1
      (umask 077; printf '%s\n' ASSAY_BLESS_LOGIN=ada:20 ASSAY_TRUSTED_LOGINS=ada:20 > "$d/h/.config/assay/roster.env")
      export HOME="$d/h" GIT_CONFIG_NOSYSTEM=1
      echo '# Spec' > "$d/r/docs/spec.md"
      printf '%s\n' 'schema: graph-repos-v1' 'cell: acme' 'repos:' '  app: {cell: acme, repo: acme/app}' > "$s/graph-repos.yaml"
      printf '%s\n' --- 'stream: hx' 'title: Made up' 'serves: app' 'status: active' 'priority: P1' 'repo: acme/app' 'board: generated' --- '# Made up' '' '<!-- statusgen:briefs:begin -->' '<!-- statusgen:briefs:end -->' > "$s/hx/README.md"
      g() { git -C "$d/r" add -A && git -C "$d/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm "$1"; }
      page() {
        case $2 in brief-v1) n="hx/$1"; more=;; brief-v4) n="acme:app:hx:b-$1"; more="id: 0b8f2f0e-6f0e-4b52-9a56-0f6f3b1c2d$1
      version: 1
      reader-requirements: {schema: reader-requirements-v1, required: [{operation: syntax, schemas: [brief-v4], semantics: []}]}";; *) n="acme:app:hx:$1"; more=;; esac
        cat > "$s/hx/brief-$1-x.md" <<B
      ---
      schema: $2
      brief: $n
      depends: $3
      $4
      $more
      title: Made up
      authored: 2026-12-01
      wave: 1
      effort: S
      gate: model
      risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
      risk-why: nothing here can hurt
      exec-tier: any
      value: med
      issues: []
      unblocks: []
      outcome: none
      sources: ["docs/spec.md"]
      checks:
        - {id: c1, class: ci, run: "test -f web/fixed.go", expect: [{kind: exit, value: "0"}]}
      ---
      # Made up
      B
      }
      lint() { "$d/sg" --lint --root "$d/r" > "$d/all" 2>&1; grep -q '^LINT: ' "$d/all" || echo 'not linted'; grep -E '^(PROBLEM|NOTICE)' "$d/all" | grep -v '^NOTICE: these are the rules of statusgen ' > "$1"; }
      try() { # the lines that lint has more, or no longer, once brief 01 hands over to brief 02
        page 01 "$1" '[]' ''; page 02 "$1" "$3" ''; lint "$d/bare"
        page 01 "$1" '[]' "handoffs: [{consumer: hx/02, needs: the interface, contract: $4}]"; lint "$d/with"
        diff "$d/bare" "$d/with" | grep '^[<>]' > "$d/more"; echo "$1 $2: $(grep -c . "$d/more")"; sed "s/^/$1 $2: /" "$d/more"
      }
      page 01 brief-v2 '[]' ''; page 02 brief-v2 '[hx/01]' ''
      git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/acme/app.git && g start || exit 1
      for v in brief-v2 brief-v3 brief-v4; do try $v valid '[hx/01]' c1; try $v not-waiting '[]' c1; try $v no-such-check '[hx/01]' c9; done
      try brief-v1 valid '[hx/01]' c1
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'brief-v2 valid: 0'}
      - {kind: lines, op: contains, value: 'brief-v2 not-waiting: 1'}
      - {kind: lines, op: contains, value: 'brief-v2 no-such-check: 1'}
      - {kind: stdout, op: regex, value: '(?m)^brief-v2 not-waiting: > PROBLEM: .*does not list it in depends'}
      - {kind: stdout, op: regex, value: '(?m)^brief-v2 no-such-check: > PROBLEM: .*contract c9 is not a check of this brief'}
      - {kind: lines, op: contains, value: 'brief-v3 valid: 0'}
      - {kind: lines, op: contains, value: 'brief-v3 not-waiting: 1'}
      - {kind: lines, op: contains, value: 'brief-v3 no-such-check: 1'}
      - {kind: stdout, op: regex, value: '(?m)^brief-v3 not-waiting: > PROBLEM: .*does not list it in depends'}
      - {kind: stdout, op: regex, value: '(?m)^brief-v3 no-such-check: > PROBLEM: .*contract c9 is not a check of this brief'}
      - {kind: lines, op: contains, value: 'brief-v4 valid: 0'}
      - {kind: lines, op: contains, value: 'brief-v4 not-waiting: 1'}
      - {kind: lines, op: contains, value: 'brief-v4 no-such-check: 1'}
      - {kind: stdout, op: regex, value: '(?m)^brief-v4 not-waiting: > PROBLEM: .*does not list it in depends'}
      - {kind: stdout, op: regex, value: '(?m)^brief-v4 no-such-check: > PROBLEM: .*contract c9 is not a check of this brief'}
      - {kind: lines, op: contains, value: 'brief-v1 valid: 1'}
      - {kind: stdout, op: regex, value: '(?m)^brief-v1 valid: > PROBLEM: .*handoffs needs schema brief-v2 or later'}
      - {kind: stdout, op: excludes, value: not linted}
    text: Lint of two made-up briefs, with and without a handoff from the first to the second. A valid handoff adds no line under `brief-v2`, `brief-v3` and `brief-v4`. A handoff to a brief that doesn't depend on the first, one whose contract is no check of the first, and any handoff under `brief-v1` each add exactly one PROBLEM. So dropping the depends check, or refusing handoffs under `brief-v3`, fails this check
  - id: "8"
    class: ci
    tags: [dereference]
    run: grep -qF 'handoffs:' spec/brief-v1.md && grep -qF 'handoffs' schemas/brief-v2.json && grep -qF 'handoffs' schemas/brief-v3.json && grep -qF 'handoffs' schemas/brief-v4.json && grep -qF 'handoff' docs/dependency-graph-design.md && l=$(awk '/^- [*][*]Handoff edge/{on = 1; print; next} /^- |^#/{on = 0} on' docs/lifecycle.md | tr '\n' ' ' | tr -s ' ') && for w in '`handoffs:`' 'consumer receipt' '`statusgen --eligibility --json`' '`awaiting-delivery`' '`awaiting-contract-run`' '`contract-failed`' '`receipt-stale`' '`receipt-wrong-consumer`' '`could-not-check`'; do case $l in *"$w"*) ;; *) echo "docs/lifecycle.md doesn't say $w"; exit 1;; esac; done && grep -F '| S-eligibility |' docs/contracts.md | grep -qF 'A handoff receipt satisfies only the one `depends:` edge'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: each document carries the handoff edge, the receipt format or the could-not-check reasons
---

# Brief 45 — A named consumer starts from a receipt for the producer's landed delivery

## Context

files: statusgen/evaluation/eligibility.go, statusgen/nextup.go, statusgen/flow.go, statusgen/drivefrontier.go, statusgen/brieffile.go, schemas/brief-v2.json, schemas/brief-v3.json, schemas/brief-v4.json, statusgen/evidenceactor.go, statusgen/evidenceattr/ (planned importable package), statusgen/transcribeverdict.go (read), statusgen/autoflip.go (read), statusgen/deliveryfiles.go (read), statusgen/briefdelivery.go (read), statusgen/consumerreceipt/ (planned importable package), tools/desk/cmd/deskdispatch/pickup.go, spec/brief-v1.md, docs/lifecycle.md, docs/dependency-graph-design.md, docs/contracts.md

facts:
- A `depends:` edge is satisfied only when its target is `done` or `verified`
  (docs/dependency-graph-design.md, "build-dep"; graph-execution/01 owns the evaluator).
  No edge can be satisfied at merge, so a consumer that only needs the producer's landed
  interface waits for the producer's whole Verify table. The same rule is applied again in
  statusgen/flow.go (`dependencySatisfiedAt`, `eligibleAt`) and statusgen/drivefrontier.go
  (`briefFrontierState`).
- `EvaluateEligibility` (statusgen/evaluation/eligibility.go) is a pure, offline function. It
  reports could-not-check for an edge that needs a forge fact (docs/contracts.md, S-eligibility).
- Held briefs are excluded from Next-up (docs/lifecycle.md). Their reasons appear only in
  `statusgen --eligibility`, and the hold record has no owner field. An operator cannot
  see from the board why a consumer waits or who acts next.
- `consumers:` routes readers of a shared value with a fixed-here, follow-up or
  out-of-scope disposition (spec/brief-v1.md). It names no contract test and no allowed
  use. `statusgen --consumers --delivery --base` pins a delivery commit and its first
  parent for a routing check. It is not producer identity (docs/consumer-delivery-checks.md).
- The delivering-PR resolver already exists for model auto-flip (statusgen/autoflip.go, with
  the brief-file match in statusgen/deliveryfiles.go). statusgen/briefdelivery.go removes PRs a
  brief declares a partial delivery, so a partial delivery yields no receipt.
  The merge-time delivery binding in the build-less-brittle/14 design is not implemented.
  Its writer and store are ruled. Its approval semantics are still open. This brief does
  not depend on it: the receipt is derived on demand and stored nowhere.
- The verdict re-execution lane that would re-run a `check:ci` row network-off ships inert at
  this revision (statusgen/transcribeverdict.go: it evaluates nothing until issue-flow ruling
  R-6 is signed off, and no workflow runs it). When armed it re-executes on the tree it checks
  out at transcription time, which is the landing commit only if nothing has landed since. An
  Evidence row's `Runner` cell is `<identity> @ <12-char HEAD SHA>`, suffixed `+dirty` or
  `+unknown` when the tree was modified or its state is unknown (docs/brief-rules.md).
- statusgen/evidenceactor.go already establishes who committed Evidence lines, from `git
  blame` and each line's commit object. It asks only whether ANY current line of a brief's
  Evidence section is owned by the configured verifier, so it cannot say who wrote one row.
  It pins the verifier by numeric id and names an impostor that claims the verifier's login
  without that id. When the roster's verifier entry has no numeric id, and always on GitLab,
  it degrades to a LOGIN-ONLY match and says so (`idPinned`, `matchStrengthNote`). It calls
  itself tamper-evident, not tamper-proof: whoever can land a commit can set the verifier's
  noreply address, id included. Its blame and classify helpers (`blameEvidenceAuthors`,
  `blameRawLines`, `evidenceActorPolicy.classify`) live in statusgen's main package today.
- `pickupAdmit` already uses "receipt" for the context-handoff receipt (`--context-receipt`).
- `deskdispatch` already runs a pickup assessment before claim (`pickupAdmit` in
  tools/desk/cmd/deskdispatch/pickup.go). milestone-support/10 has an open design for
  typed pickup holds. This brief adds its receipt recheck at that same boundary and
  routes its hold codes to that owner.
- A container pilot showed the gap end to end. Two separate roles took a draft through
  finding, repair and fresh review. After the human merge, a hand-issued receipt let one
  consumer's worker accept pickup. Nothing on the board explained the wait before it, and
  the run stopped at dispatch, so the consumer never ran a test against the delivery.

layering: statusgen owns the receipt and the satisfaction rule. A forge-reading adapter in the
importable package `statusgen/consumerreceipt` (as `statusgen/contexthandoff` is for
`pickupAdmit`) derives the receipt and hands it to the pure evaluator as an observation. The
board regeneration, `statusgen --eligibility --consumer-receipts` (planned flag; it runs the
adapter against the configured `--forge`) and `deskdispatch` pickup call the same adapter and
evaluator. Without that flag `--eligibility` stays offline by construction. Code, logs and
output call it the "consumer receipt", to keep it distinct from the context-handoff receipt.
No daemon, store, queue or new forge permission is added.

design-fit:
  owner: "statusgen eligibility evaluator (graph-execution/01)"
  contract: S-eligibility
  retires: ["hand-issued consumer receipts", "reading pod or worker logs to learn why a dependent brief waits"]
  weight: "New binaries 0; new services 0; one frontmatter key, one read-only verb, one board section, five typed hold codes."
  why-add: "Satisfaction belongs in the eligibility owner. A separate controller or stored receipt would be a second owner of whether work may start. Waiting for full verification was considered, and it is what consumers do today."

single-point-of-failure: a wrong receipt starts the wrong work. The pickup recheck, the claim and the consumer's own CI and review still refuse at their own boundaries.

## Read first

- spec/brief-v1.md (`depends:`, `gates:`, `consumers:`)
- docs/dependency-graph-design.md and docs/lifecycle.md (eligibility and Next-up)
- docs/contracts.md (S-eligibility)
- docs/consumer-delivery-checks.md (delivery and first-parent pins)
- docs/streams/build-less-brittle/design-delivery-binding.md ("Recommended design")
- tools/desk/cmd/deskdispatch/pickup.go

## Ground rules

- NEVER git push, trigger workflows or run mutating infrastructure commands. Commit only per
  the task instructions.
- Stop at `implemented`. A different, non-implementing identity sets verified and done.
- If anything is unclear or contradicts repository state, report NEEDS_CONTEXT. Do not guess.
- Never let a receipt satisfy anything except the one `depends:` edge it names.

## Roles

The worker builds, tests and repairs on its own PR. An independent reviewer owns approval of
the current head against the recorded base, and a new head or base needs a fresh review. The
read-only controller reads CI and review state and holds no worker credential. For an enrolled
PR it may ask the worker to mark the PR ready. The worker first rechecks enrollment,
independent approval of the current head against the recorded base, and passing required CI
for that head. Missing or stale evidence keeps the PR in draft, with the reason on the board.
The human merges. graph-execution/25 §Ready transition owns this rule, from the maintainer's
ruling on #8598, and defines enrollment. This brief adds the step after the merge: a derived
receipt that one named consumer's pickup checks.

## Task

1. **Producer declaration.** Add an optional `handoffs:` frontmatter key to spec/brief-v1.md
   and schemas/brief-v2.json. Each entry names one `consumer:` (a typed brief id), `needs:` (one
   line: what the consumer builds on) and `contract:` (the producer Verify row number that
   proves it). Lint refuses an entry whose consumer does not `depends:` on the producer, whose
   contract row does not exist, or that appears under `brief-v1`. `handoffs:` is admitted under
   `brief-v2` and every schema that inherits its rules (`brief-v3` and `brief-v4` today), and
   schemas/brief-v3.json and schemas/brief-v4.json admit it too. A
   producer without `handoffs:` keeps today's semantics. A reader that predates the key ignores
   it, so a consumer can only wait longer under an older reader, never start early.
2. **Receipt.** Add a read-only `statusgen receipt --producer <id> --consumer <id> [--json]`
   (planned). It derives a `consumer-receipt-v1` record with the existing delivering-PR
   resolver. The record holds:
   - the producer id and `version:`, and the consumer id and `needs:`;
   - the delivering PR, the mainline first-parent landing commit and that commit's first parent;
   - the contract row and the contract result from Task 3, with its source;
   - the main head it was derived against, and a digest of the fields above.

   It writes nothing. When the build-less-brittle delivery binding exists, it reads the
   binding first and keeps the same output.
3. **Contract result.** The receipt takes the contract result from one source: the producer
   brief's Evidence row for its `contract:` row, recorded by a non-implementing verifier at the
   landing commit. The verifier may record that row before the rest of the table. The row's
   subject is its `Runner` cell: its 12-character SHA must be the landing commit's prefix, and
   a cell suffixed `+dirty` or `+unknown` is refused.
   - **The row's own lines.** The receipt blames the contract row's own line or lines, not the
     section, and every one of them must be owned by the configured verifier. It reuses the
     existing helpers: `blameEvidenceAuthors` over that row's line range, read through
     `blameRawLines`, then `evidenceActorPolicy.classify`. Move those helpers into the
     importable package `statusgen/evidenceattr` so the receipt adapter and the existing
     section-level check call one implementation; the section-level check's verdicts do not
     change. A contract row added by another identity to a section that also holds
     verifier-owned lines holds `awaiting-contract-run`.
   - **Id-pinned only.** An author name alone never qualifies, so the receipt accepts only an
     id-pinned match: a GitHub verifier entry that carries its numeric id. When the match
     would be LOGIN-ONLY (the verifier entry has no numeric id, or the forge is GitLab, whose
     commit address cannot carry the id), the edge is could-not-check with the reason
     `verifier-not-id-pinned`. It never satisfies, and the consumer waits as it does today.
     The existing section-level lint keeps its own login-only behaviour.
   - **Current section, not history.** The receipt reads the Evidence section at the main
     head it is derived against, never an earlier revision. When the verifier later records
     the full table, the landing-commit row stays in place and still qualifies. If that row is
     removed or rewritten to another subject, the edge returns to `awaiting-contract-run` for
     any consumer not yet picked up.
   - **Limit.** The actor check is tamper-evident, not tamper-proof. Whoever can land a commit
     on main can set the verifier's noreply address, numeric id included. This check is the
     receipt's only identity anchor, so a forged row would still need a change that lands on
     main, and it would only let one named consumer's pickup start early; that consumer's own
     review, CI and human merge still apply. Closing the gap needs a server-side rule on who
     may push to main. No brief or issue in this repo tracks that rule at this revision.

   The same rule applies to every contract class, `check:ci` included. A row from any other identity, a row whose subject is
   another commit, or a result supplied by the caller is ignored. Until a valid result exists,
   the edge holds `awaiting-contract-run`, owned by the verifier, who can always clear it.
   Requiring the verdict re-execution lane to clear a `check:ci` contract row as well is a
   later tightening, for a follow-up brief once that lane is armed under R-6. No brief or
   issue tracks that tightening yet (checked 2026-12-09).
4. **Satisfaction.** In the eligibility evaluator, a `depends:` edge whose target declares a
   handoff to this consumer is satisfied by a valid receipt even before the target is
   `verified`. The receipt reaches the pure evaluator as an observation in its input. Callers
   derive it with the adapter from Task 2. Otherwise the edge is held with exactly one code and
   owner:

   | Hold code | Owner |
   |---|---|
   | `awaiting-delivery` | the producer's worker |
   | `awaiting-contract-run` | the verifier, who records the contract row at the landing commit |
   | `contract-failed` | the producer's repair, through the existing verifier blocker route |
   | `receipt-stale` | the producer, after a version bump, revert or later delivery |
   | `receipt-wrong-consumer` | the producer's author, who corrects `handoffs:` |

   could-not-check never satisfies an edge and carries no hold code. It keeps the evaluator's
   reason. Offline, with no receipt observation, a handoff edge is could-not-check with the
   reason `receipt-unavailable-offline`, so offline `statusgen --eligibility` reports the edge
   as unchecked and the consumer waits as it does today.

   Every other `depends:` edge, every `gates:` entry, a `gate: human` decision, milestone
   holds and every release gate are evaluated exactly as before. A receipt never satisfies a
   release gate. A producer's pending release qualification does not hold the consumer.
   statusgen/flow.go and statusgen/drivefrontier.go read the same evaluator result, so lead
   time and the frontier agree with the board.
5. **Pickup.** Before claim, `pickupAdmit` derives each receipt that admitted the consumer
   again against current main. It ignores any receipt, digest or contract result supplied by
   the caller or carried in the dispatch request. A receipt that is no longer the current one,
   or that names another consumer, holds pickup with its hold code and creates no claim.
   Admitted pickup prints the receipt digest, landing commit and contract result once, and
   records the digest in the dispatch record. The consumer's first test runs against the
   landing commit.
6. **Board.** Add a generated "Waiting on a delivery" section to STATUS.md and the same rows to
   `statusgen --eligibility`. It lists each consumer held or admitted by a handoff edge: the
   consumer, producer, receipt digest and landing commit or the hold code, the owner, and the
   next act. A consumer admitted by a receipt appears in Next-up with the receipt digest.
7. **Docs.** Update docs/lifecycle.md and docs/dependency-graph-design.md with the handoff
   edge. Show it as an extra satisfaction path for one edge, not a new lifecycle state. Add the
   receipt observation and the could-not-check reasons `receipt-unavailable-offline` and
   `verifier-not-id-pinned` to S-eligibility in docs/contracts.md.

## Stage assignment and failure classes

This table is informative. Each obligation is owned and verified by the brief its row names.
Each obligation runs at the earliest stage that can prove it. A failure before merge holds
only the PR. After merge, a failure holds a named consumer, belongs in daily system checks,
or holds release.

| Obligation | Earliest stage | A failure holds |
|---|---|---|
| This brief's rows 1 to 5, 7 and 8 (receipt, holds, eligibility, pickup replay, board, lint, docs) | PR CI, offline fixtures | the PR |
| A producer's handoff `contract:` row at the landing commit | the verifier records it at the landing commit | that named consumer only |
| Receipt still current at pickup | consumer pickup | that named consumer only |
| The consumer's first test against the landing commit | consumer worker, after pickup | that consumer's PR; a producer defect goes to the producer's repair route |
| This brief's row 6 and desk-containers/29 row 5 (consumer routing on the landed delivery) | verification after merge | daily system check |
| desk-containers/12 row 11 (two separated roles, idle tick makes no model call) | PR CI; then rerun daily | the PR; afterwards daily system check |
| graph-execution/25 rows 6 to 9 (fresh review on a new head or base; the worker's ready recheck; the ready gate admitting the enrolled worker under its own App) | PR CI | the PR |
| desk-containers/29 row W1 (offline worker-to-reviewer-to-consumer journey) | PR CI; then each release candidate | the PR; afterwards release |
| desk-containers/29 row 4 (the same journey on the authorized profile) | release qualification | release, never a consumer |
| Credential, fixture or profile drift in the container roles | daily system check | neither, until it fails a stage above |

## Interface contract

`consumer-receipt-v1` is JSON with the fields in Task 2 and a `digest`. Hold codes are the
five in Task 4. Both are additive: a tree without `handoffs:` renders and evaluates
byte-identically to today.

## Verify

For row 6, the independent verifier obtains the actual implementation delivery from the merged
PR, records its full immutable SHA in `ASSAY_DELIVERY_SHA`, and records that commit's actual
first-parent SHA in `ASSAY_DELIVERY_BASE_SHA`. Neither value defaults to HEAD, origin/main or
this authoring PR. Both commits must be available in the verification checkout; absent or
unknown provenance fails closed.


## Pre-mortem and dispatch check

- A receipt is trusted beyond its edge: row 3 pins that it satisfies one `depends:` edge only.
- The board says ready while pickup refuses: both call the same function, and row 4 replays the
  divergence.
- Work starts on a reverted delivery: row 2 covers the revert and later-delivery cases.
- A forged or caller-supplied contract result admits a consumer: rows 2 and 4.
- The controller marks a PR ready: graph-execution/25 row 7 owns that refusal.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->
### Verification 2026-12-13: non-implementer verifier on merged main 56d93ff7ef64

Row 6 (check +flow, host) ran with ASSAY_DELIVERY_SHA=1a42d8eeb03289c4db5d5a75749be24c464a4b5d (merge of #8626) and ASSAY_DELIVERY_BASE_SHA=85829134a0b2c6ef9df4b7663d0e950319236a8b (its first parent):

Verification-Attestation: medici-finance/assay#8819 run=ea68766f895df4936010eaf93f63f75bf9049984ec1a30882c3f1e4ca9ccee18 source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/graph-execution/brief-45-a-named-consumer-starts-from-a-receipt-for-the-producer-s-landed-delivery.md model=claude-opus-5-5 tier=strong

Rows 1-5, 7 and 8 (check:ci) ran in one closed admission bracket. The witness bytes follow, unedited:

Tree-Digest: sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4
Container-Image: sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b
Module-Cache: sha256:60b06f0673d39369c3593655a8a78f352cd5366249188a71a7629639d5949134
Verification-Attestation: medici-finance/assay#8819 run=ea68766f895df4936010eaf93f63f75bf9049984ec1a30882c3f1e4ca9ccee18 source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/graph-execution/brief-45-a-named-consumer-starts-from-a-receipt-for-the-producer-s-landed-delivery.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ea68766f895df4936010eaf93f63f75bf9049984ec1a30882c3f1e4ca9ccee18 source=56d93ff7ef6413fa00fea251a7375e4a7196caad tree=sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4 witness=sha256:adfab2d830b163ffe3b831efe439bdb3c8c8014a4d6c0848170edfc1240c1a58 opened=2026-12-13T23:20:45Z closed=2026-12-13T23:31:30Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

All 8 of 8 Verify rows pass at 56d93ff7ef64. Row 6 ran on the host through `statusgen verifyrun --rows 6`. A hand run of the same command reports 15 corroborated, 0 disproved and 2 unchecked, and the 2 unchecked entries are out-of-scope notes. The same command with the base set to a commit that is not the delivery's first parent exits 2 with COULD-NOT-CHECK, so the row can fail. Rows 1-5, 7 and 8 ran as follows:
- `statusgen verifyrun --open-bracket` on the host at 23:20:45Z.
- One `docker run --network none --read-only --cap-drop ALL --security-opt no-new-privileges`, as a non-root user, of the image.lock-pinned verify-runner v1.0.101 by digest. Inside it ran `statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,7,8`. The home, the bracket's git-history snapshot and the module cache were mounted read-only, with GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly.
- `--close-bracket` on the host at 23:31:30Z.

`--bracket-digest` reports verdict=match. A first container attempt also set GOSUMDB=off, an extra variable the bracket did not print. Admission refused it before any row ran, so it produced no witness. The run above uses only the printed flags.

Drift note, which does not change these rows: Task 3 says the contract row's Runner SHA "must be the landing commit's prefix". After this delivery, #8652 (Issue #8649) changed `contractRow` so that a row naming any commit on main's first-parent chain from the landing commit to the head also qualifies, and a landing-commit row is still preferred. At this head, row 2's "against another commit" case uses a side-branch commit, which still holds. The brief text is therefore narrower than the shipped rule.

RISK-VALUE: DERIVED — five hold codes `awaiting-delivery`, `awaiting-contract-run`, `contract-failed`, `receipt-stale`, `receipt-wrong-consumer` @ statusgen/evaluation/handoff.go:29-33 — the brief and docs/lifecycle.md name these exact strings, and row 2 asserts each one.
RISK-VALUE: DERIVED — `ReasonReceiptUnavailableOffline = "receipt-unavailable-offline"` @ statusgen/evaluation/handoff.go:38 and `ReasonVerifierNotIDPinned = "verifier-not-id-pinned"` @ statusgen/consumerreceipt/consumerreceipt.go:42 — the brief names both reasons, docs/contracts.md carries them (row 8), and they are could-not-check reasons that never satisfy an edge.
RISK-VALUE: DERIVED — `Schema = "consumer-receipt-v1"` @ statusgen/consumerreceipt/consumerreceipt.go:37 — the brief names this record name, and docs/lifecycle.md carries it (row 8).
RISK-VALUE: DERIVED — Runner grammar `[0-9a-f]{12}` with `+dirty`/`+unknown` refused @ statusgen/consumerreceipt/consumerreceipt.go:305 — this is the brief's "12-character SHA" and its refused suffixes, and row 2 covers both refusals.
RISK-VALUE: NAMED, NOT DERIVED — digest grammar `cr1-` + 24 hex @ statusgen/consumerreceipt/consumerreceipt.go:87,91 (mirrored @ tools/desk/cmd/deskdispatch/receiptpickup.go:59) — a reversible format choice that the brief does not fix. Row 1 checks that the digest is the seal, and the seal covers the first parent.
RISK-VALUE: NAMED, NOT DERIVED — `ContractSource = "evidence-row"` @ statusgen/consumerreceipt/consumerreceipt.go:80 — a label for the brief's single contract source (the Evidence row). It is reversible and not security-bearing, because acceptance comes from the row blame and the id pin, not from this string.

**VERIFY: PASS** — 8 of 8 rows pass at 56d93ff7ef64: row 6 on the host, and rows 1-5, 7 and 8 in one closed container-netns admission bracket (bracket-digest verdict=match).

### Verification 2026-12-15: non-implementer verifier on merged main 4272e5091d00

A fresh run of the whole Verify table under desk-tools v1.0.102. No result from the 2026-12-13 block above is carried over.

Row 6 (check +flow) ran on the host through `statusgen verifyrun --rows 6`. ASSAY_DELIVERY_SHA=1a42d8eeb03289c4db5d5a75749be24c464a4b5d is the mainline merge of #8626, the first-parent commit that added statusgen/consumerreceipt/. ASSAY_DELIVERY_BASE_SHA=85829134a0b2c6ef9df4b7663d0e950319236a8b is that merge's own first parent, read from the commit object:

Verification-Attestation: medici-finance/assay#8976 run=78bb3e3354c15c9702a1db457ecb7aaa4e02d91f60efddd103ea47379a7bae36 source=4272e5091d0048b0c4d648e7afa8c838d05f453e brief=docs/streams/graph-execution/brief-45-a-named-consumer-starts-from-a-receipt-for-the-producer-s-landed-delivery.md model=claude-opus-5-5 tier=strong

Rows 1-5, 7 and 8 (check:ci) ran in one closed admission bracket. The witness bytes follow, unedited:

Tree-Digest: sha256:9ba5dda173f0c710d58c0e9600252e8d9e32b5c3740af4c5e9b89eda0f40fc94
Container-Image: sha256:76763eba817411284ea7a54d2b773d67753743150ef38a212cc4e6fd1347e88c
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#8976 run=78bb3e3354c15c9702a1db457ecb7aaa4e02d91f60efddd103ea47379a7bae36 source=4272e5091d0048b0c4d648e7afa8c838d05f453e brief=docs/streams/graph-execution/brief-45-a-named-consumer-starts-from-a-receipt-for-the-producer-s-landed-delivery.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=78bb3e3354c15c9702a1db457ecb7aaa4e02d91f60efddd103ea47379a7bae36 source=4272e5091d0048b0c4d648e7afa8c838d05f453e tree=sha256:9ba5dda173f0c710d58c0e9600252e8d9e32b5c3740af4c5e9b89eda0f40fc94 witness=sha256:eb827540a55d8ef70a29c3d8791a34c0f690d6862a9910cba4d5b23e054c77c2 opened=2026-12-15T04:13:28Z closed=2026-12-15T04:26:00Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

How rows 1-5, 7 and 8 ran:
- `statusgen verifyrun --open-bracket` on the host at 04:13:28Z, with `--module-cache` and `--git-history` (both new directories outside the home).
- One `docker run --pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges`, as a non-root user, of the release-pinned verify-runner v1.0.102 image, by digest. Inside it ran `statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,7,8 --timeout 12m`. The home, the git-history snapshot, the module cache and the receipt were mounted read-only, with the printed GOPROXY=off, GOTOOLCHAIN=local and GOMODCACHE settings. A writable build cache was mounted from outside the home, with GOFLAGS=-mod=readonly -count=1 -timeout=9m. The container ran from 04:24:34Z to 04:25:30Z.
- `--close-bracket` on the host at 04:26:00Z. `--bracket-digest` on the closed witness reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1.

Row 6 detail: a hand run of the same command at this head reports 15 corroborated, 0 disproved and 2 unchecked. Every fixed-here entry is touched by the delivery, and the one follow-up (desk-containers/29) names an existing brief. The 2 unchecked entries are the brief's two out-of-scope notes. As a supplemental probe with no acceptance credit, the same command with the base set to the merge's second parent (adb4067faf1b) exits 2 and refuses because that base is not the delivery's first parent. The row can therefore fail.

Drift note, which does not change these rows: Task 3 says the contract row's Runner SHA "must be the landing commit's prefix". At this head, `contractRow` (statusgen/consumerreceipt/consumerreceipt.go:306-314) also accepts a row naming any commit on main's first-parent chain from the landing commit to the head. That change came from #8652, merged after the delivery. A commit off that chain, such as one on a merged side branch, still does not qualify, so the brief text is narrower than the shipped rule.

RISK-VALUE: DERIVED — five hold codes `awaiting-delivery`, `awaiting-contract-run`, `contract-failed`, `receipt-stale`, `receipt-wrong-consumer` @ statusgen/evaluation/handoff.go:29-33 — Task 4's hold table names exactly these five strings, each with one owner. docs/lifecycle.md carries them, and row 2 asserts one code per case.
RISK-VALUE: DERIVED — `ReasonReceiptUnavailableOffline = "receipt-unavailable-offline"` @ statusgen/evaluation/handoff.go:38 and `ReasonVerifierNotIDPinned = "verifier-not-id-pinned"` @ statusgen/consumerreceipt/consumerreceipt.go:42 — Tasks 3 and 4 name these two reasons verbatim, and Task 7 requires both in S-eligibility (row 8 greps docs/contracts.md for them). The code returns them as unsatisfied results that never admit an edge (consumerreceipt.go:246-247 for the id-pin case).
RISK-VALUE: DERIVED — `Schema = "consumer-receipt-v1"` @ statusgen/consumerreceipt/consumerreceipt.go:37 — the Interface contract names this record type, and docs/lifecycle.md carries it (row 8).
RISK-VALUE: DERIVED — `runnerRe` with `[0-9a-f]{12}` and optional `+dirty|+unknown` @ statusgen/consumerreceipt/consumerreceipt.go:305, with a suffixed match skipped @ consumerreceipt.go:380-382 — the 12 is the brief-rules Runner grammar (a 12-character HEAD SHA), and Task 3 refuses both suffixes. Row 2 covers both refusals.
RISK-VALUE: NAMED, NOT DERIVED — digest grammar `cr1-` + the first 24 hex of a sha256 @ statusgen/consumerreceipt/consumerreceipt.go:87,91, mirrored @ tools/desk/cmd/deskdispatch/receiptpickup.go:59 — the brief fixes no digest length, so this is a reversible format choice. Pickup re-derives the receipt and never trusts a supplied digest (row 4), so the length is not a security bound here.
RISK-VALUE: NAMED, NOT DERIVED — `ContractSource = "evidence-row"` @ statusgen/consumerreceipt/consumerreceipt.go:80 — a label for Task 3's single contract source. It is reversible and carries no authority, because acceptance comes from per-line blame to the id-pinned verifier, not from this string.

**VERIFY: PASS** — 8 of 8 rows pass at 4272e5091d00: row 6 on the host, and rows 1-5, 7 and 8 in one closed container-netns admission bracket (bracket-digest verdict=match).

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
