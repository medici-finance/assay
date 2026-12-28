---
brief: assay:assay:statusgen:52
title: "Read every Evidence hold through the run-scoped Result-cell reader: close-verify, autoflip, verify-gate card, human-gate witness and acceptance route"
why: >-
  The verified flip reads a row's hold state from the Result cell of the credited run. Six other
  readers of the same Evidence still scan the whole entry as text, so one Evidence entry can pass
  the flip and be held again at the next gate. Two headers (`Expect`, `Expected outcome`) naming
  could-not-check hold a row at one reader and not at another, and each new wording has been
  patched one rule at a time. One shared reader ends the disagreement and lets the per-pattern
  rules retire.
wave: 2
depends: ["statusgen/49"]
unblocks: []
effort: L
gate: human
decision-issue: 9778
ruling: "https://github.com/medici-finance/assay/issues/9778#issuecomment-8068492219"
design: DR-statusgen-52
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
gate-why: >-
  This reader is the self-certification gate for every stage after the flip: close-verify, the
  model autoflip and the human-gate sign-off. A reader that admits one form too many lets a held
  run through a close with no human reading it, and one that admits too few holds credited work.
  The four risk fields are no because a wrong close is reversible by a revert and touches no
  customer data, but the human confirms at sign-off the exact set of readers moved, the
  no-credited-run rule and the retirement list, against the corpus.
decision-trigger: spec
issues: [7910, 4200, 4721, 4993, 6767, 9117, 8244]
regression-of: "#7910 (a negative-path row refused by the whole-entry scan), the second point fix in the held-scan class after statusgen/49"
schema: brief-v3
withdrawn-date: "2026-12-25"
superseded-by: []
withdrawn-reason: "It moves six readers of holds in Evidence prose onto one structured reader, and the rebuilt statusgen (medici-finance/assay#9769) keeps results as records, so none of those readers is left."
outcome: none
version: 1
authored: 2026-12-18 by the worker desk (design brief answering #8244, ruling proceed)
sources:
  - "#8244 (class decision; the driver ruled proceed on 2026-12-14, with today's reader in force until the replacement is reviewed and merged)"
  - "statusgen/49 (merged via #8979): applied the run-scoped reader to the verified flip only, and deferred close-verify and the autoflip contradiction check to an unauthored follow-up. This brief is that follow-up."
  - "#7910 (the negative-path row shape that started this brief)"
  - "#4200, #4721, #4993, #6767, #9117 (per-pattern rules of the whole-entry scan this brief retires)"
  - "freshness-checked 2026-12-18 @ cc23629afd (origin/main): flipRunHeld, scanHeldSignals, heldColumn, heldCoverColumn and the six consumer call sites read as cited in Context facts; the header disagreements were reproduced by calling unroutedHeldLine on a planted table"
exec-tier: strong
exec-tier-why: "(a) the no-credited-run rule and the acceptance route's digest binding are design decisions; (b) six readers across statusgen must agree with the flip; (c) a loosening survives ordinary tests and lets a held run close with no human reading it."
domain: complicated
consumers:
  - "statusgen/verifyissues.go: follow-up statusgen/52 (this brief; closeVerifyHeldRefusal, verifyPassHeldContradiction, verifyPassHeldWitnessed, unroutedHeldLine and the verify-gate card's call route through the shared reader)"
  - "statusgen/acceptancerouteclose.go: follow-up statusgen/52 (this brief; closeVerifyAdjudicatedHold reaches the reader through humanGateHoldDecision and closeVerifyHeldRefusal)"
  - "statusgen/acceptanceroutesource.go: follow-up statusgen/52 (this brief; the acceptance-route signal list is built from the shared reader's held rows)"
  - "statusgen/humangatewitness.go: follow-up statusgen/52 (this brief; humanGateHoldDecision reads held rows from the shared reader)"
  - "statusgen/awaiting_bucket.go: follow-up statusgen/52 (this brief; signOffAct reads the shared reader)"
  - "statusgen/autoflip.go: follow-up statusgen/52 (this brief; decideModelFlip reaches the reader through verifyPassHeldWitnessed)"
  - "statusgen/heldscope.go: follow-up statusgen/52 (this brief; the rules that decided holds from text are removed as the retirement list names)"
  - "statusgen/flipreader.go: follow-up statusgen/52 (this brief; flipRunHeld becomes the first-row view of the one shared reader)"
  - "docs/witness-readers.md: follow-up statusgen/52 (this brief; the census lists one hold reader)"
id: c2a71f8b-35a3-4542-8276-f50f785d7e39
files:
    - statusgen/flipreader.go
    - statusgen/verifyissues.go
    - statusgen/heldscope.go
    - statusgen/heldjoin.go
    - statusgen/acceptancerouteclose.go
    - statusgen/acceptanceroutesource.go
    - statusgen/humangatewitness.go
    - statusgen/awaiting_bucket.go
    - statusgen/autoflip.go
    - statusgen/holdreader_test.go
    - statusgen/holdcorpus_test.go
    - statusgen/holdreader-mutations.json
    - statusgen/testdata/holdcorpus/
    - statusgen/flipreader-mutations.json
    - statusgen/autoflip-mutations.json
    - statusgen/heldscope-mutations.json
    - statusgen/heldrisk-mutations.json
    - statusgen/heldjoin-mutations.json
    - statusgen/acceptancerouteintegration_test.go
    - statusgen/heldannot_test.go
    - statusgen/heldbrief02_test.go
    - statusgen/heldcarry_7578_test.go
    - statusgen/heldinlinecode_test.go
    - statusgen/heldjoin_test.go
    - statusgen/heldlatest_consumers_test.go
    - statusgen/heldlatest_readers_test.go
    - statusgen/heldlatest_scope_test.go
    - statusgen/heldnonzero_test.go
    - statusgen/heldprotected_test.go
    - statusgen/heldquotedmsg_test.go
    - statusgen/heldrefusals_test.go
    - statusgen/heldscansite_guard_test.go
    - statusgen/heldscope_test.go
    - statusgen/heldsupersede_test.go
    - statusgen/heldwitness_test.go
    - statusgen/supersededheld_test.go
    - statusgen/verifyissues_test.go
    - statusgen/verifyissuesadjudication_test.go
    - statusgen/heldlatest_test.go
    - statusgen/verifieradmission_test.go
    - statusgen/failfirst_absent_test.go
    - statusgen/failfirst_delivering_test.go
    - docs/witness-readers.md
    - changelog/statusgen-52-hold-reader.md
checks:
  - id: "1"
    class: ci
    tags: [mutation]
    run: 'cd statusgen && go test . -run ''^TestHoldCorpusAdmit$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r1.out" 2>&1 && grep -E ''^--- PASS: TestHoldCorpusAdmit \('' "${TMPDIR:-/tmp}/sg52-r1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestHoldCorpusAdmit'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestHoldCorpusAdmit" — every `want: admit` case is admitted at all six readers, including the #7910 negative-path row under each of the five expectation headers'
  - id: "2"
    class: ci
    tags: [mutation]
    run: 'cd statusgen && go test . -run ''^TestHoldCorpusRefuse$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r2.out" 2>&1 && grep -E ''^--- PASS: TestHoldCorpusRefuse \('' "${TMPDIR:-/tmp}/sg52-r2.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestHoldCorpusRefuse'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestHoldCorpusRefuse" — a credited run whose Result cell reads held, could-not-check, blocked or an unknown token refuses at every one of the six readers, not only the flip'
  - id: "3"
    class: ci
    tags: [mutation]
    run: 'cd statusgen && go test . -run ''^TestHoldRunScope$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r3.out" 2>&1 && grep -E ''^--- PASS: TestHoldRunScope \('' "${TMPDIR:-/tmp}/sg52-r3.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestHoldRunScope'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestHoldRunScope" — a superseded earlier run''s hold does not leak into a later PASS, and a later HELD is not masked by an earlier PASS, at every reader; a table with no Result column decides nothing'
  - id: "4"
    class: ci
    tags: [neighbour]
    run: 'cd statusgen && go test . -run ''^TestHoldReadersAgreeWithFlip$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r4.out" 2>&1 && grep -E ''^--- PASS: TestHoldReadersAgreeWithFlip \('' "${TMPDIR:-/tmp}/sg52-r4.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestHoldReadersAgreeWithFlip'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestHoldReadersAgreeWithFlip" — on every statusgen/49 flip corpus case and every hold corpus case, each of the six readers gives the same hold answer as `flipRunHeld`'
  - id: "5"
    class: ci
    tags: [dereference]
    run: 'cd statusgen && go test . -run ''^TestHoldReadersShareOne$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r5.out" 2>&1 && grep -E ''^--- PASS: TestHoldReadersShareOne \('' "${TMPDIR:-/tmp}/sg52-r5.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestHoldReadersShareOne'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestHoldReadersShareOne" — the test parses the package source and fails if any of the six call sites still reaches `scanHeldSignals`, `scanHeldRefusals`, `unroutedHeldLine` or `verifyPassHeldContradiction` for a hold decision, or if any retirement-list symbol still has a definition'
  - id: "6"
    class: host
    tags: [mutation]
    run: 'd=$(mktemp -d "${TMPDIR:-/tmp}/sg52-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec holdreader-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE ''^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate'' "$d/out" && ! grep -qE ''^Totals: [0-9] caught'' "$d/out" && ! grep -qE ''^Totals: 1[01] caught'' "$d/out" && sed -nE ''s/^Totals: ([0-9]+) caught, .*/caught \1/p'' "$d/out"'
    expect:
      - {kind: stdout, op: contains, value: '0 NOT CAUGHT, 0 could-not-mutate'}
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "12"}
    text: 'exit 0; output contains `0 NOT CAUGHT, 0 could-not-mutate`; the last line reads `caught <n>` with n at least 12, the count taken from muhar''s `Totals: <n> caught, 0 NOT CAUGHT, 0 could-not-mutate.` line (the twelve Task 5 mutants, including the D2 and D3 mutants, the two re-homed `latestPassRunFrom` mutants, the autoflip witness-drop mutant and the three re-homed #3841 line-ending mutants; the positive control is reported on its own line); the command itself exits non-zero on a `Totals` count below 12'
  - id: "7"
    class: ci
    tags: [neighbour]
    run: 'cd statusgen && go test . -run ''^TestFlipCorpusAdmit$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r7.out" 2>&1 && grep -E ''^--- PASS: TestFlipCorpusAdmit \('' "${TMPDIR:-/tmp}/sg52-r7.out" && go test . -run ''^TestFlipCorpusRefuse$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r7.out" 2>&1 && grep -E ''^--- PASS: TestFlipCorpusRefuse \('' "${TMPDIR:-/tmp}/sg52-r7.out" && go test . -run ''^TestCheckVerifiedAgrees$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r7.out" 2>&1 && grep -E ''^--- PASS: TestCheckVerifiedAgrees \('' "${TMPDIR:-/tmp}/sg52-r7.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestCheckVerifiedAgrees'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestCheckVerifiedAgrees" — the statusgen/49 flip corpus (admit and refuse) and the check-verified agreement test keep every answer, so the shared reader did not loosen or tighten the flip'
  - id: "8"
    class: host
    tags: [dereference]
    run: 'cd statusgen && go test . -run ''^TestHoldCorpusSources$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r8.out" 2>&1 && grep -E ''^--- PASS: TestHoldCorpusSources \('' "${TMPDIR:-/tmp}/sg52-r8.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestHoldCorpusSources'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestHoldCorpusSources" — each non-planted fixture''s `evidence.md` equals the Evidence section of `case.json`''s brief at `case.json`''s commit, read with git (needs full history, so not check:ci)'
  - id: "9"
    class: host
    tags: [flow]
    run: test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && d=$(mktemp -d "${TMPDIR:-/tmp}/sg52-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/52 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'post-merge: `ASSAY_DELIVERY_SHA` is the merged delivery commit and `ASSAY_DELIVERY_BASE_SHA` its first parent. Each `consumers:` path routed to this brief is corroborated by the delivery diff'
  - id: "10"
    class: ci
    tags: [mutation]
    run: 'cd statusgen && go test . -run ''^TestHoldNoCreditedRun$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r10.out" 2>&1 && grep -E ''^--- PASS: TestHoldNoCreditedRun \('' "${TMPDIR:-/tmp}/sg52-r10.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestHoldNoCreditedRun'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestHoldNoCreditedRun" — on Evidence where `flipLatestPass` selects no run, close-verify refuses on both the `verified` and the `implemented` path, the verify-gate card reports the brief held and the sign-off card offers no sign-off; a reader that clears on no credited run fails it (D2, Task 5 mutant 5)'
  - id: "11"
    class: ci
    tags: [mutation]
    run: 'cd statusgen && go test . -run ''^TestHoldRouteDigest$'' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r11.out" 2>&1 && grep -E ''^--- PASS: TestHoldRouteDigest \('' "${TMPDIR:-/tmp}/sg52-r11.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestHoldRouteDigest'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestHoldRouteDigest" — the acceptance route''s refusal for a held row carries that row''s Evidence line and the SHA-256 of exactly that line, and an adjudicated close bound to a refusal the shared reader no longer makes refuses as stale, never closes (D3, Task 5 mutant 6)'
  - id: "12"
    class: host
    tags: [mutation]
    run: 'd=$(mktemp -d "${TMPDIR:-/tmp}/sg52-sg49muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec flipreader-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE ''^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate'' "$d/out" && ! grep -qE ''^Totals: [0-4] caught'' "$d/out" && sed -nE ''s/^Totals: ([0-9]+) caught, .*/caught \1/p'' "$d/out"'
    expect:
      - {kind: stdout, op: contains, value: '0 NOT CAUGHT, 0 could-not-mutate'}
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "5"}
    text: exit 0; output contains `0 NOT CAUGHT, 0 could-not-mutate`; the last line reads `caught <n>` with n at least 5 — statusgen/49's mutation spec, as its Verify row 8 runs it, still compiles and catches every mutant after the retired scan is gone (Task 4's rewrite of its whole-entry mutant)
  - id: "13"
    class: host
    tags: [mutation]
    run: 'd=$(mktemp -d "${TMPDIR:-/tmp}/sg52-hsmuhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec heldscope-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE ''^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate'' "$d/out" && ! grep -qE ''^Totals: [0-9] caught'' "$d/out" && ! grep -qE ''^Totals: [1-5][0-9] caught'' "$d/out" && sed -nE ''s/^Totals: ([0-9]+) caught, .*/caught \1/p'' "$d/out"'
    expect:
      - {kind: stdout, op: contains, value: '0 NOT CAUGHT, 0 could-not-mutate'}
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "60"}
    text: 'exit 0; output contains `0 NOT CAUGHT, 0 could-not-mutate`; the last line reads `caught <n>` with n at least 60, the count taken from muhar''s `Totals: <n> caught, 0 NOT CAUGHT, 0 could-not-mutate.` line — the trimmed heldscope-mutations.json (Task 4), whose 60 mutants edit the code this brief keeps (`heldRunFrom` and what it reaches, the package data `heldCarryView` reads, and `heldRowKey`), still compiles and is caught by tests that survive this brief; the command itself exits non-zero on a `Totals` count below 60'
---

# Brief 52 — Read every Evidence hold through the run-scoped Result-cell reader: close-verify, autoflip, verify-gate card, human-gate witness and acceptance route

> **Withdrawn 2026-12-25.** It moves six readers of holds in Evidence prose onto one structured
> reader, and the rebuilt statusgen (medici-finance/assay#9769) keeps results as records, so none
> of those readers is left. Not executable.
>
> The question to the driver was: may the briefs whose subject the rebuilt statusgen no longer has
> be withdrawn? The driver's merge of the change that adds this note is the decision. Evidence and
> stamps below stay as they are.

## Context
files: statusgen/flipreader.go, statusgen/verifyissues.go, statusgen/heldscope.go, statusgen/heldjoin.go, statusgen/acceptancerouteclose.go, statusgen/acceptanceroutesource.go, statusgen/humangatewitness.go, statusgen/awaiting_bucket.go, statusgen/autoflip.go, statusgen/holdreader_test.go (new), statusgen/holdcorpus_test.go (new), statusgen/holdreader-mutations.json (new), statusgen/testdata/holdcorpus/** (new), statusgen/flipreader-mutations.json, statusgen/autoflip-mutations.json, statusgen/heldscope-mutations.json (trimmed), statusgen/heldrisk-mutations.json (removed), statusgen/heldjoin-mutations.json (removed), statusgen/acceptancerouteintegration_test.go, statusgen/heldannot_test.go, statusgen/heldbrief02_test.go, statusgen/heldcarry_7578_test.go, statusgen/heldinlinecode_test.go, statusgen/heldjoin_test.go, statusgen/heldlatest_consumers_test.go, statusgen/heldlatest_readers_test.go, statusgen/heldlatest_scope_test.go, statusgen/heldnonzero_test.go, statusgen/heldprotected_test.go, statusgen/heldquotedmsg_test.go, statusgen/heldrefusals_test.go, statusgen/heldscansite_guard_test.go, statusgen/heldscope_test.go, statusgen/heldsupersede_test.go, statusgen/heldwitness_test.go, statusgen/supersededheld_test.go, statusgen/verifyissues_test.go, statusgen/verifyissuesadjudication_test.go, statusgen/heldlatest_test.go, statusgen/verifieradmission_test.go, statusgen/failfirst_absent_test.go, statusgen/failfirst_delivering_test.go, docs/witness-readers.md, changelog/statusgen-52-hold-reader.md
facts:
- Root invariant (#8244): a row's hold state is decided by the Result cell of the run being credited, read as data. Expectation cells, notes, Observed prose and free text never decide it. A table with no Result column decides nothing.
- The flip already holds it. `flipRunHeld` (statusgen/flipreader.go) reads every data row keyed to a Verify row, in every table of the credited run whose header has a `result` column, and takes the Result cell's leading token (`flipResultTokens`: `held`, `could-not-check` and `blocked` hold; `pass`, `fail`, `could-not-run`, `deferred`, `skip` and `author-added` do not; any other token refuses as could-not-check). A table with no Result column is skipped (`if result < 0 { continue }`). It is called by `flipHeldRefusal` (verifyflip and the reconcile fold) and by `selectedclosure.go`.
- Six other readers still run the whole-entry scan `scanHeldSignals` (statusgen/verifyissues.go) with `heldScanScope` rules 1-8 (statusgen/heldscope.go), each through a different entry point and flag set. They are listed under five headings because the verify-gate card and the sign-off card share one; "the six readers" below means exactly these six: close-verify, the model autoflip, the verify-gate card, the sign-off card, the human-gate witness and the acceptance route.
  - close-verify: `closeVerifyHeldRefusal` calls `heldRefusal`, which calls `unroutedHeldLine(evidence, false)`. Rule 3c is not read here.
  - model autoflip: `verifyPassHeldWitnessed` (called from statusgen/autoflip.go) runs `scanHeldSignals(evidence, false, false)`, then, only when `closureRunWitnesses` passes on the run `flipLatestPass` selects, re-reads with `unroutedHeldLine(evidence, true)` (rules 3c, 7).
  - verify-gate card and sign-off card: `unroutedHeldLine(bf.Evidence, false)` in the gate-card builder (statusgen/verifyissues.go), and `verifyPassHeldContradiction` in `signOffAct` (statusgen/awaiting_bucket.go).
  - human-gate witness: `humanGateHoldDecision` (statusgen/humangatewitness.go) calls `scanHeldRefusals(bf.Evidence, false)`. Behind it, `humanGateRows` (humangatewitness.go:37) and `resolvedHumanGateRows` (:252) each call `heldScanScope(evidence, false)` directly and read a held line's row key from `scope.lines[line].key` (:134, :284). That row scope is built by rules 3a and 3b, which are on the retirement list.
  - acceptance route: `readAcceptanceSourceAt` (statusgen/acceptanceroutesource.go) calls `scanHeldRefusals(evidence, false)` and binds each signal to the SHA-256 of its Evidence line (or of the whole section when the signal has no line). `closeVerifyAdjudicatedHold` (statusgen/acceptancerouteclose.go) reaches the scan through `humanGateHoldDecision` and `closeVerifyHeldRefusal`.
- So one Evidence entry can pass the flip and be held again at the next gate (#8244, group 1).
- Reproduced on main at cc23629afd by calling `unroutedHeldLine` on a planted table (`| # | Class | Command | <H> | Result | Observed | Date | Runner |`, one row, Result `pass`):
  - `<H>` = `Expect`, Expect cell naming could-not-check, Observed `ok`: not held. Rule 1 blanks the exact header `expect`.
  - `<H>` = `Expect`, Observed cell `the product prints could-not-check`: HELD. This is the #7910 shape. The Observed cell is a Result-type cell that rule 4's closed grammar does not admit. The flip reader admits the same table, because its Result cell reads `pass`.
  - `<H>` = `Expected outcome`, `Expected result` or `Pass criteria`, Expect cell naming could-not-check, Observed `ok`: HELD. `heldColumn` (statusgen/heldscope.go) blanks only `expect` and `expected` (`heldOtherColumns`), so these read as result cells. `heldCoverColumn` in the same file classes the same headers as expectations through `heldExpectColumnRe`. Two readers in one file disagree about one header.
  - `<H>` = `Expected`: not held.
- Why not a point fix: widening `heldColumn` to `heldExpectColumnRe` fixes only the second shape. The first shape needs a new Observed-cell exception, which loosens a refusal the whole-entry scan makes by design. Either is the second point fix in the class after statusgen/49, and the worker rules treat that as a design brief.
- Retirement candidates, each with the rule that carries it today:
  - rule 4 observed-output grammar (`heldObserveSubject`, `heldObserveVerbRe`, `heldObserveHead`, `heldObserveTail`; #4294);
  - rule 5 sourced definitions (`heldRiskDefinition`; #4536, #4200);
  - rule 6 structured signals only (`heldProseSignal`; #4721 ruling A);
  - rule 7 double-quoted output on the flip read (`heldQuotedOutput`; #4721) and rule 8 quoted message on a prose line (`heldQuotedMessage`; #9117);
  - rule 3c latest-run read (`heldLatestClean`, `heldCorroboratedNote`, `heldWitnessInLatest`; #4294, #6767) and rule 3d superseded entries (`heldPassSupersedes`; #4993), plus rules 3a and 3b whole-entry and row-by-row supersession (#1894, #3841);
  - the exact-name column maps in `heldColumn` (`heldKeyColumns`, `heldOtherColumns`);
  - the comment-split and emphasis-inch reads in statusgen/heldjoin.go (commit a34d04c8e2), which exist because a text scan sees markers a page renders differently.
- The reader has no run to read at some call sites. `flipHeldRefusal` is handed the run `flipLatestPass` selected. close-verify on the `verified` path, the gate card and the sign-off card also run on Evidence with no strict PASS marker, where `flipLatestPass` refuses. The shared reader needs a stated rule there (Human decision D2).
- Close-verify's two paths differ today on a missing strict PASS (statusgen/verifyissues.go, `closeVerify`). The `implemented` path refuses Evidence with no `**VERIFY: PASS**` marker (around :1868). The `verified` path (around :1843-1863) does not: it runs `closeVerifyAdjudicatedHold`, `closeVerifyFailRefusal` and `closeVerifyFloorRefusal` and requires no strict PASS. So D2's default adds a refusal on the `verified` path: a brief whose README row reads `verified` but whose Evidence has no strict PASS marker refuses at close-verify, where today it can close. Checked 2026-12-18: every README row marked `verified` under docs/streams carries a literal strict PASS marker in its Evidence, so no row closable today is refused by it.
- The acceptance route binds a refusal to the digest of an Evidence line (`acceptanceroutesource.go`; the whole section when a signal has no line). A row-keyed reader must therefore return the Evidence line number of the held row, and the digest of that line is what an adjudication binds to. This is why D3 exists. An adjudication stays valid only while the route's current refusal list equals the one it recorded: `closeVerifyAdjudicatedHold` refuses unless the source is deep-equal to the adjudication's (acceptancerouteclose.go:28), and the manifest check compares each disposition's line and digest with the current refusal (acceptanceroutemanifest.go:45-50). A refusal that moves, appears or disappears therefore makes the adjudication stale, and today that path refuses rather than closes.
- Blast radius of the retirement list beyond the production call sites (grepped at 6c9b2bdfe7, origin/main on 2026-12-18):
  - Tests: 17 test files call `scanHeldSignals`, `scanHeldRefusals`, `unroutedHeldLine`, `verifyPassHeldContradiction`, `heldRefusal` or `heldScanScope` directly (125 test functions in those files). Three more name a retirement-list helper without calling those six: heldjoin_test.go (`heldCommentJoins`), heldscope_test.go and heldwitness_test.go (`heldWitnessInLatest`). Four more name a helper that the retirement leaves with no non-test caller, because its only production use is inside the `heldScanScope` tree (rules 3a-3d): `heldPassRule` (heldscope.go, the rule-3d toggle) in heldlatest_test.go; `heldWitnessTrailerRes` (heldscope.go, read only by `heldWitnessTrailerEnd` inside `heldScanScope`, rule 3a) in verifieradmission_test.go; and `heldBaseCellRe` (heldscope.go, read only by `heldFailFirstBase`, which only `heldCoverRowsAs` calls for the rule 3b/3c cover reads) in failfirst_absent_test.go and failfirst_delivering_test.go (two uses). That is 24 files in all, listed in `files:`. Recount, 2026-12-18 at 63c2e36858 (origin/main): every top-level identifier defined in heldscope.go and heldjoin.go was grepped across statusgen's test files; outside these 24, only closelatestpass_test.go names two of them (`heldCreditedAbove`, `heldRunDated`), and only as string keys in an allowlist map, which is no compile dependency. The first review counted 18 and the first revision of this brief 20; the 20 left out the four files above. heldscansite_guard_test.go holds a scope guard (`heldScopeCallersIn`) that requires hold sites to consult `heldScanScope`; after this brief it guards a function that no longer exists.
  - Mutation specs: heldrisk-mutations.json mutates only heldscope.go rules on the retirement list. heldscope-mutations.json has 324 mutants: 301 on heldscope.go and 23 on other files. Its 301 heldscope.go mutants split by the code they edit (each mutant's `old` text occurs once; mapped to its enclosing declaration at 5e66e739c4 with go/types-resolved references, 2026-12-18). 60 edit code this brief keeps. 57 of those are in functions `heldRunFrom` reaches: `heldRender` (7), `heldHTMLLines` (8), `heldCommentEnd` (2), `heldContainerStrip` (2), `heldTagScan` (4), `heldHTMLUnclosed` (7), `heldHTMLOpenEnd` (2), `heldHTMLKind6` (2), `heldElementName` (1), `heldCloseTag` (2), `heldEntryHeading` (1), `heldBoundaryDoubt` (4), `heldCarryElement` (2), `heldRunFrom` (1) and `heldCarryView` (12). Two are in package data that `heldCarryView` reads: the `heldWitnessHeaders` map (1) and the `init` that fills `heldCellEscapeTags` (1). One is in `heldRowKey` (1), which `humanGateRows` keeps calling for its witness-table index (humangatewitness.go:91). The 60 include "#3841: a carriage return is no render doubt" (heldscope.go:1136), the rule the lone-carriage-return case before the latest heading and mutants 10-12 rest on, "#4294 run: an uncertain heading still narrows the run" (heldRunFrom, :2599) and the four "#4294 3c: ... is not boundary doubt" mutants on `heldBoundaryDoubt`. The other 241 edit code this brief removes: the retirement-list rules and the helpers only the `heldScanScope` tree or the retired scan calls (the spec's positive control, in `heldScope.supersedes`, is among that code). Of the 23, 18 are on statusgen/verifyissues.go and all of them edit code reached only from the retired scan or its call sites: `scanHeldSignals` and the occurrence-negation helpers it alone calls (`heldZeroCueAllowed`, `heldCountRatioRe`), the six call sites' calls into the scan (`closeVerifyHeldRefusal`, `verifyPassHeldContradiction`, `verifyPassHeldWitnessed`, `scanHeldRefusals`), and `flipHeldRefusal`'s body swapped for the whole-entry scan (the same edit as statusgen/49's whole-entry mutant below). Two are on `latestPassRunFrom` in statusgen/verifyflip.go (a narrowed re-read that fails is admitted; the run is never narrowed to the latest heading), which is not retired: the flip and the shared reader both select the credited run through it. Three are the #3841 line-ending fix in statusgen/brieffile.go, statusgen/verifyrun.go and statusgen/awaiting_bucket.go (`splitFrontmatter` handed the raw text so CRLF is rewritten once); the comment at brieffile.go says the single rewrite exists so a lone carriage return reaches `heldRender`, which renders no line live from the first such line on. `heldRender` keeps callers that this brief does not retire (grepped 2026-12-18 at 5e66e739c4): `heldRunFrom` calls it directly (heldscope.go:2583) and again through `heldBoundaryDoubt` → `heldCarryElement` → `heldCarryView` (:2487); `latestPassRunFrom` (verifyflip.go:778) calls `heldRunFrom` to narrow the credited run to the latest entry heading, and the flip (verifyflip.go:697), `evidenceVerifierInfo` (verifyissues.go:1251) and the shared reader all select the run through it; and `humanGateRows` calls it at humangatewitness.go:36 for its witness-table index, which Task 4 keeps (Task 4 removes only that function's `heldScanScope` call). A lone carriage return before the latest entry heading leaves that heading not live, `heldRunFrom` returns not-ok, and `latestPassRunFrom` keeps its first refusal. The three mutants erase such a carriage return (a second CRLF rewrite turns `\r\r\n` into `\n`), so they still change which run is credited after this brief; Task 4 re-homes them. heldjoin-mutations.json mutates heldjoin.go, the emphasis-inch rules in heldscope.go and the settled-join check in `scanHeldSignals`, all retired. autoflip-mutations.json keeps 58 mutants outside the hold read and has two that target it: one rewrites `verifyPassHeldWitnessed`'s witness branch, one swaps the autoflip's held read for `unroutedHeldLine(evidence, true)`. Today no Verify row of any brief and no workflow runs heldscope-, heldrisk-, heldjoin- or autoflip-mutations.json (grep of the tree); only comments in heldwitness_test.go name heldscope-mutations.json. No mutant in heldrisk- or heldjoin-mutations.json edits code this brief keeps (same mapping). After this brief, Verify row 13 runs the trimmed heldscope-mutations.json (Task 4).
  - statusgen/49's flipreader-mutations.json has the mutant "held layer scans prose of the whole entry", which replaces `flipHeldRefusal`'s body with `heldRefusal(briefID, "implemented", run, true)`. Brief statusgen/49's Verify row 8 runs that spec and requires at least 5 caught, 0 NOT CAUGHT and 0 could-not-mutate; its README row reads `implemented` and row 8's Evidence is landed. Once Task 4 removes `heldRefusal` (or the whole-entry scan behind it), that mutant fails to compile, muhar counts it could-not-mutate, and re-running brief 49's row 8 fails. This brief does not edit brief 49; it rewrites the spec's mutant (Task 4) and pins brief 49's row-8 command (Verify row 12).
- Not established from the code: the design note's origin issues #2098 (the `is held to` prose) and #6789 (emphasis and comment-split markers) appear in no comment of statusgen/heldscope.go or statusgen/verifyissues.go. A grep for "is held to" in the statusgen sources finds only unrelated comments. The comment-split and inch-mark code is commit a34d04c8e2, whose message carries no issue number. Both are left out of `issues:`, and Task 1 records the origin of each rule it retires from the code or its history.
- Owner: no semantic-owner row in docs/contracts.md names the hold reading (checked 2026-12-18). `S-evidence-coverage` is nearest and owns witness coverage, not hold state, so the owner below is a new in-package reader, not a contract row.
- Today's readers stay in force until this brief's replacement is reviewed and merged (#8244 ruling, https://github.com/medici-finance/assay/issues/8244#issuecomment-7704988973). That ruling predates this brief's id, so it is context and not a ruling on statusgen/52: a ruling naming statusgen/52 is still required before the brief moves to implemented. Per-issue fixes already in flight continue; where one lands first, its instance stays in the corpus.
design-fit:
  owner: statusgen/flipreader.go — the one reader of an Evidence run's hold state, now called by the flip and by the readers above
  contract: none — no semantic-owner index row covers hold state; this brief records the boundary in docs/witness-readers.md
  retires: [whole-entry held scan as a hold input at close-verify, the model autoflip, the verify-gate card, the sign-off card, the human-gate witness and the acceptance route (heldscope.go rules 1-8 stop deciding any gate), the exact-name column maps in heldColumn, the comment-split and emphasis-inch read in heldjoin.go]
  weight: "verbs 0; flags 0; refusals: no new refusal class, the could-not-check refusal for an unreadable Result token is the flip's own, but one existing refusal reaches a new path: under D2's default, close-verify's `verified` path refuses Evidence with no credited run (no strict PASS), which it does not refuse today (a tightening; no row closable today is affected, see Context); rule-text lines: net negative (eight prose-exclusion rules and four supersession rules stop applying; one run-scoped rule replaces them)"
  why-add: n/a
layering: one in-package reader (statusgen/flipreader.go) that returns the held rows of a named run with their Evidence line numbers. The six call sites call it; none keeps a text scan for a hold decision. No new process, flag or trust boundary. The credited-run selection stays `flipLatestPass`.

## Human decision
<!-- decision-trigger: spec. Written by the executor at pickup from the design step (Tasks 1-2).
     The class decision itself (proceed) is recorded on #8244. -->
The human confirms three choices at sign-off. The first option of each is the default this brief
implements.

**D1. Which readers move onto the shared reader.**
- **A (default).** All of them: close-verify, the model autoflip (plain read and witnessed read), the verify-gate card and sign-off card, the human-gate witness and the acceptance route. After this brief no call site decides a hold from `scanHeldSignals`, `scanHeldRefusals`, `unroutedHeldLine` or `verifyPassHeldContradiction`.
- **B.** Move the human-less readers only (close-verify and the autoflip) and keep the whole-entry scan for the cards and the acceptance route. Rejected by default: it keeps the group 1 disagreement at the gates a human reads.

Default if no answer: none — blocks until answered

**D2. A reader with no credited run.** Close-verify on the `verified` path, the gate card and the sign-off card can run on Evidence where `flipLatestPass` selects no run.
- **A (default).** No credited run reads as could-not-check: the reader refuses, never clears. The refusal text is today's, where close-verify already refuses `implemented` Evidence with no strict PASS marker. On close-verify's `verified` path this is a tightening, not a continuation: that path requires no strict PASS today (verifyissues.go, around :1843-1863), so a brief whose README row says verified but whose Evidence has no strict PASS refuses there for the first time. No README row marked `verified` lacks the marker today (checked 2026-12-18), so nothing closable today stops closing. At the gate card and the sign-off card, refuse means the card reports the brief held and offers no sign-off. Pinned by Verify row 10.
- **B.** Read the last Evidence entry as the run. Rejected by default: an entry with no PASS marker is not a run anything credited, and reading it would let the whole-entry habit back in through the fallback.

Default if no answer: none — blocks until answered

**D3. What the acceptance route binds to.** The route binds each refusal to the SHA-256 of an Evidence line.
- **A (default).** The shared reader returns the Evidence line number of each held row, and the route digests that line exactly as it does today. A refusal for a row no longer held simply no longer exists; an adjudication bound to a line that the old scan read and the new reader does not is stale, and the route reports it as stale, never as satisfied. Today's mechanism already does this: an adjudicated close re-reads the source at the adjudicated revision and refuses unless it equals the recorded one (acceptancerouteclose.go:28, acceptanceroutemanifest.go:45-50). The no-credited-run refusal of D2 has no row line and keeps today's line-0 form (the digest of the whole Evidence section). Pinned by Verify row 11.
- **B.** Digest the held row's Result cell only, so a Note edit does not stale an adjudication. Rejected by default: it widens what an adjudication binds to, which is a change to the route's trust boundary and needs its own ruling.

Default if no answer: none — blocks until answered

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- Never reword an existing Evidence entry in the tree to make a corpus case pass. Fixtures copy Evidence as it was landed.
- Do not loosen the flip. Every statusgen/49 corpus case (`TestFlipCorpusAdmit`, `TestFlipCorpusRefuse`) keeps its answer.
- Do not break statusgen/49's mutation spec. Do not edit brief statusgen/49 or any of its Verify rows or Evidence. Rewrite only the flipreader-mutations.json mutant that calls the retired scan (Task 4), so that brief 49's row-8 command still exits 0 with at least 5 caught, 0 NOT CAUGHT and 0 could-not-mutate (Verify row 12). If no rewrite is caught by brief 49's own test list, STOP and report NEEDS_CONTEXT.
- Do not loosen through test retirement. A retired test's assertion is either carried into the hold corpus with the same answer, or recorded as no longer applicable with the reason, before the test is deleted. A test that asserts a refusal the Result column does not carry is the NEEDS_CONTEXT stop below, not a deletion. Every deleted or renamed test function carries a `Retires-test:` trailer, and the PR body carries the test-ledger report.
- If a corpus case can only pass by admitting a Result cell that reads `held`, `could-not-check` or `blocked`, or an unknown token, STOP and report NEEDS_CONTEXT. That is a decision for the human gate, not the implementer.
- If a retired rule is the only thing that refuses a real held run in the corpus (a hold the Result column does not carry), STOP and report NEEDS_CONTEXT with the case. Do not keep the rule silently.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Re-check each instance on fresh main.** For #7910 and every issue in `issues:`, take the named brief's Evidence as landed and run each of the six readers on it. Record, per instance and per reader, today's result and the result the invariant requires (ADMIT or REFUSE). For every rule on the retirement list, record the origin issue or commit from the code or its history, and which other reader, if any, still covers the case the rule covered. A rule whose case nothing else covers is a NEEDS_CONTEXT stop (Ground rules).
2. **Build the corpus.** Under `statusgen/testdata/holdcorpus/`, one directory per case: `evidence.md` (the Evidence section copied verbatim from a brief file at a named commit, or a planted table marked `planted`), `case.json` (`issue`, `brief`, `commit`, `want`: `admit` or `refuse`, and per reader the expected answer). Include at least:
   - **Must admit:** a negative-path row whose expectation cell names could-not-check, under each header `Expect`, `Expected`, `Expected outcome`, `Expected result` and `Pass criteria`, with a Result cell `pass` and an Observed cell that quotes a product notice containing could-not-check (the #7910 shape).
   - **Must refuse:** a credited run whose Result cell reads `held`, `could-not-check`, `blocked` or an unknown token, at EVERY one of the six readers.
   - **Must admit:** a superseded earlier run's hold with a later credited PASS run that re-ran the row.
   - **Must refuse:** a later credited run whose Result cell reads `held`, with an earlier PASS run above it.
   - **Must refuse (skipped held row):** an earlier run whose Result cell for row N reads `held`, then a later credited strict PASS run that has no row N at all. The model autoflip refuses it through its witness check (Task 4). Each other reader's answer is the one Verify row 4 requires (the same as `flipRunHeld` together with the flip's closure check on that run); Task 1 records each reader's answer today.
   - **Must refuse (lone carriage return, planted):** a credited run whose held row follows a lone carriage return that the page renders as a line ending, read through each reader's own file reader (brieffile.go, verifyrun.go, awaiting_bucket.go), at every one of the six readers. If the shared reader can only admit it, STOP and report NEEDS_CONTEXT (Ground rules).
   - **Must refuse (lone carriage return before the latest heading, planted):** a CRLF file in which an earlier run's held row lies in the span the latest strict PASS bounds, so the first read of that span refuses and `latestPassRunFrom` tries to narrow the run to the latest entry heading, and a line ending in a lone carriage return (`\r\r\n`) sits before that heading. `heldRender` reads no line live from there on, `heldRunFrom` returns not-ok, and every reader refuses. Read it through each reader's own file reader (brieffile.go, verifyrun.go, awaiting_bucket.go). This case is what catches Task 5 mutants 10-12: under each, the carriage return is erased, the run narrows past the earlier hold, and the reader admits. If the case cannot be built so that each of mutants 10, 11 and 12 changes a reader's answer, STOP and report NEEDS_CONTEXT; do not drop the mutant.
   - **Must admit and refuse:** a table with no Result column holding could-not-check anywhere in it decides nothing, while a table with a Result column in the same run still decides.
   - **Must refuse (D2):** Evidence where `flipLatestPass` selects no run (no strict PASS marker), with every Result cell reading `pass`. close-verify refuses on the `verified` path and on the `implemented` path, the verify-gate card reports the brief held, and the sign-off card offers no sign-off. Include one case whose README status is `verified`: this is the D2 tightening of close-verify's `verified` path.
   - **Acceptance route (D3):** a credited run with one held row. The route's refusal carries that row's own Evidence line number and the SHA-256 of exactly that line. A second case holds an adjudication recorded against a refusal the old scan made and the new reader does not (the #7910 shape at the adjudicated revision): the adjudicated close refuses as stale, never closes.
3. **Extend the reader** in `statusgen/flipreader.go`. Add one entry point that takes a Verify section and a run (the text and its first Evidence line) and returns every held row with its Evidence line number, the row key, its token and whether the token is unknown. `flipRunHeld` stays the first-row view of it, so the flip's answer does not change. Selection of the run stays `flipLatestPass`; a reader with no selectable run follows the D2 default.
4. **Route the six readers** through it: `closeVerifyHeldRefusal`, `verifyPassHeldWitnessed` (plain read and witnessed read), the verify-gate card's `unroutedHeldLine` call and `signOffAct`, `humanGateHoldDecision`, and `readAcceptanceSourceAt` with the D3 digest rule. Delete the hold decision from `scanHeldSignals`, `scanHeldRefusals`, `unroutedHeldLine` and `verifyPassHeldContradiction`; remove the rules on the retirement list from `heldscope.go` and `heldjoin.go`, and any helper left with no caller. `heldRunFrom` is not on the list and keeps its caller, `latestPassRunFrom`, so it and every helper it reaches stay, even where today the retired scan calls them too: `heldRender`, `heldFenced`, `heldHTMLLines`, `heldEntryHeading`, `heldBoundaryDoubt` (its comment names rule 3c, but it bounds the credited run and decides no hold), `heldHTMLUnclosed`, `heldContainerFence`, `heldCarryElement`, `heldCarryView` and their own helpers in heldscope.go, verifyissues.go, verifyrun.go and failfirst.go (none in heldjoin.go, and none on the retirement list; checked at main 5e66e739c4 by walking `heldRunFrom`'s references). Tests of those helpers assert code that stays and are kept, never deleted under (c) below: heldcarry_7578_test.go, `TestHeldCarryElement` and `TestHeldContainerFence` in heldlatest_scope_test.go, and the `heldHTMLUnclosed` case in heldscope_test.go. The verdict readers (`lastVerifyVerdict`, `verdictFailAfterStrictPass`) are not hold readers and stay as they are. Then repair what depends on the removed code:
   - **Autoflip witness check.** `verifyPassHeldWitnessed` keeps its witness check (`closureRunWitnesses` on the credited run, verifyissues.go around :964) and runs it on every candidate, whether or not the shared reader finds a held row in that run. When the check fails (a witness refusal, no findings, or an exit code other than PASS) or could not run (no brief path, or the brief's Verify section cannot be read) the autoflip refuses: it returns held with the shared reader's reason for the first held row, or, when that run holds no row, a reason naming the witness failure or why the check could not run. It never falls through to the shared reader's answer. This keeps today's rule: a failed witness check keeps the hold (verifyissues.go around :964-967), and so does a check that could not run, because today the function returns held before the check when the path is empty or `briefSections` fails (around :953-963). A credited run that cannot be selected is D2's refusal. Every non-test caller of `decideModelFlip` passes a brief path (autoflip.go around :1182, reconcilefold.go around :294); consumerreceipts.go around :136 passes empty Evidence, which returns not held before any read. Today the check runs only when the whole-entry scan finds a hold, and that scan counts a hold in an earlier run that a later PASS supersedes (rule 3d). The shared reader reads only the credited run, so with the old trigger a later PASS that skips a row an earlier run held would clear. Running the check on every candidate closes that gap. For a candidate with no hold anywhere it repeats the flip's own closure check on the same run (statusgen/flipreader.go, around :308), so it refuses nothing the flip admitted on the same Evidence. If a corpus or live case shows a verified candidate that this rule newly refuses, STOP and report NEEDS_CONTEXT.
   - **Human-gate row scope.** `humanGateRows` and `resolvedHumanGateRows` take each held row's key from the row key the shared reader returns with it, and no longer call `heldScanScope`. `resolvedHumanGateRows` repairs a hold in a run earlier than the latest PASS; under the shared reader every hold lies in the credited run. Task 1 records whether any landed Evidence still reaches that repair path. If one does, STOP and report NEEDS_CONTEXT with the case; do not keep `heldScanScope` for it.
   - **Tests (the 24 test files in `files:`).** For each test function in the first 20 that calls a removed symbol, one of three, recorded in the PR body: (a) re-point: the case moves into the hold corpus with the same answer at the readers it named; (b) keep: the test stays and calls the shared reader or a routed reader, with the same assertion; (c) delete: only when the assertion is about a retired rule's internal shape and the corpus holds the same Evidence with its answer (name the case), with a `Retires-test:` trailer. heldscansite_guard_test.go's scope guard is replaced by `TestHoldReadersShareOne` (Verify row 5); its positive-control plant moves with it.
   - **The three helpers left with no non-test caller, and the four test files that name them.** Delete `heldPassRule`, `heldWitnessTrailerRes` (with `heldWitnessTrailerEnd`) and `heldBaseCellRe` (with `heldFailFirstBase`) with the `heldScanScope` tree. Each test keeps its function and its other assertions; no test function is deleted, so none needs a `Retires-test:` trailer:
     - heldlatest_test.go, `TestVerifyflipLatestFailedRowRefuses` (keep): delete the `heldPassRule` toggle and the second `vfRefuses` call after it. The first `vfRefuses` call asserts the same refusal text on the same Evidence and stays, so no refusal is lost; the toggle only showed that rule 3d did not change the flip, and rule 3d no longer exists.
     - verifieradmission_test.go, `TestNpmStagingWitnessLine` (re-point): the check that the `Npm-Staging` line is a witness trailer moves from `heldWitnessTrailerRes` to the reader that consumes that line after this brief, `flipRunBinding` in statusgen/verifyflip.go, which accepts it only when it starts with `npmStagingPrefix` and the rest matches `sha256DigestRe`. The test asserts that form on the written line, so the writer/reader agreement is still checked against a live reader. Its three malformed-digest refusals are untouched.
     - failfirst_absent_test.go, `TestFFAbsentTestIsRed`, and failfirst_delivering_test.go, `TestVerifyrunRecordsDeliveringCommit` and `TestFailFirstDeliveringCellGrammar` (keep, `heldBaseCellRe` assertions dropped): these regex-agreement checks compare verifyrun's Base-cell writer (`failFirstCell`) with the held scan's grammar for it. After this brief no hold reader reads a Base cell, so that half has nothing left to agree with. The surviving Base-cell reader is `failFirstOf` (statusgen/failfirst.go, through `failFirstCellRe`), which the closure gate uses, and each of these tests already reads the written cell back through `failFirstOf` next to the `heldBaseCellRe` line. The must-refuse cases stay: in `TestFailFirstDeliveringCellGrammar` the three cells `heldBaseCellRe` refuses ("delivering twice", "delivering on an unproven base", "delivering not hex") are the same three `failFirstOf` refuses (`ok` false) in the same table, and that assertion stays. The other two tests hold no must-refuse case for `heldBaseCellRe`.
   - **Mutation specs.** Delete heldrisk-mutations.json and heldjoin-mutations.json with the code they mutate: every mutant in them edits code this Task removes. Trim heldscope-mutations.json; do not delete it. Only the mutants on code this Task removes go. Of its 301 mutants on heldscope.go (Context), delete the 241 on removed code and keep the 60 on kept code unchanged: the 57 in functions `heldRunFrom` reaches, the two in the package data `heldCarryView` reads (`heldWitnessHeaders` and the `init` that fills `heldCellEscapeTags`), and the one in `heldRowKey`. Replace its positive control, which edits `heldScope.supersedes` (removed here), with a control on kept code that the spec's tests must catch. Narrow its `test` selector to tests that still exist after this Task; it must still select the kept helper tests named above. A conforming trimmed spec prints `Totals: 60 caught` with 0 NOT CAUGHT and 0 could-not-mutate, which Verify row 13 enforces. If no surviving test catches one of the 60, STOP and report NEEDS_CONTEXT; do not drop the mutant. Of heldscope-mutations.json's 23 mutants on files other than heldscope.go (Context), none stays in the trimmed spec: the 18 on verifyissues.go are dropped, because each edits code this Task deletes, and Task 5 mutants 1-4 cover their regressions in the shared reader (`flipHeldRefusal`'s whole-entry swap is the statusgen/49 mutant rewritten below, pinned by Verify row 12); the 2 on `latestPassRunFrom` are re-homed into holdreader-mutations.json as Task 5 mutants 7 and 8, unchanged; the 3 #3841 line-ending mutants are re-homed into holdreader-mutations.json as Task 5 mutants 10-12, unchanged, because the lone carriage return they keep intact is still read by `heldRender` through `heldRunFrom` and `latestPassRunFrom`, which select the credited run for the flip and the shared reader (Context). In autoflip-mutations.json, rewrite the two mutants that target the hold read so they mutate the autoflip's call into the shared reader (one passes the whole Evidence entry in place of the credited run; one drops the witness check), and keep the other 58 unchanged. In statusgen/49's flipreader-mutations.json, rewrite only "held layer scans prose of the whole entry" as an edit that compiles after this Task: one that keeps `flipHeldRefusal`'s call and adds an inline, standard-library whole-entry match, for example `if strings.Contains(strings.ToLower(run), "could-not-check") { return fmt.Errorf(...) }`, ahead of it. Keep its name and leave the other mutants as they are.
5. **Pin the gate.** Write `statusgen/holdreader-mutations.json`: the harness's positive control plus exactly these twelve mutants, each a self-contained edit that compiles after Task 4 (a mutant that fails to compile is could-not-mutate, which row 6 refuses):
   1. read an expectation cell as a result cell;
   2. read Observed prose for a hold;
   3. read a run before the credited one;
   4. one reader decides from the whole entry again: inline in `closeVerifyHeldRefusal` a standard-library text match for `held` or `could-not-check` over the whole Evidence string (not the credited run), ahead of its call into the shared reader. It names no symbol Task 4 removes;
   5. no credited run clears: where `flipLatestPass` selects no run, the shared reader's caller returns not-held instead of could-not-check (D2);
   6. the acceptance route digests the whole Evidence section for a held row instead of that row's own line (D3);
   7. re-homed from heldscope-mutations.json unchanged, "a narrowed re-read that fails is admitted" (`latestPassRunFrom`, statusgen/verifyflip.go);
   8. re-homed from heldscope-mutations.json unchanged, "the run is never narrowed to the latest heading" (`latestPassRunFrom`). Mutants 7 and 8 are meant to be caught by `TestHoldRunScope` (Verify row 3): a later HELD under an earlier PASS, and a superseded hold under a later PASS;
   9. the autoflip's witness check is dropped: in `verifyPassHeldWitnessed`, a failed `closureRunWitnesses` result falls through to the shared reader's answer instead of refusing. Caught by `TestHoldCorpusRefuse` (Verify row 2) on the skipped-held-row case. This mutant lives here and not in autoflip-mutations.json because no Verify row of this brief runs that spec, and its `test` list selects the attribution and approval tests, not the hold corpus. Adding a row that runs all 60 autoflip mutants would gate this brief on the attribution guard, which it does not change;
   10. re-homed from heldscope-mutations.json unchanged, "#3841: the brief reader rewrites line endings twice" (brieffile.go, `splitFrontmatter(content)` in place of `splitFrontmatter(string(raw))`);
   11. re-homed unchanged, "#3841: the section reader rewrites line endings twice" (verifyrun.go, `briefSectionsOf`);
   12. re-homed unchanged, "#3841: the awaiting reader rewrites line endings twice" (awaiting_bucket.go, `awaitInputs`). Mutants 10-12 are meant to be caught by `TestHoldCorpusRefuse` (Verify row 2) on the lone-carriage-return-before-the-latest-heading case (Task 2).
   Each must be caught by the spec's `test` list, which names the tests of Verify rows 1-3, 10 and 11. `muhar` reports the positive control on its own line and leaves it out of `Totals`, so a conforming spec prints `Totals: 12 caught`; Verify row 6 enforces that floor of 12 in its command. If mutant 7, 8, 9, 10, 11 or 12 is not caught by that list, STOP and report NEEDS_CONTEXT; do not drop it.
6. Update `docs/witness-readers.md` (the census) with the one hold reader and its callers. Write the changelog fragment.
7. Write `## Human decision` (decision-trigger: spec) before implementing Tasks 3-4, naming the exact retirement list and the D2 and D3 rules as options, with this brief's choice as the default.

## Threat model

This brief is `gate: human`, so it is risk-gated (spec/brief-v1.md section 4.7). The single point of failure is the shared reader together with the credited-run selection (`flipLatestPass`): every gate after the flip now trusts one answer. The layers behind it are the corpus run at every reader (rows 1-4, 10, 11), the source-level routing check (row 5) and the mutation runs (rows 6, 12, 13).

| Failure mode | Caught by |
|---|---|
| A reader still decides a hold from the whole-entry text scan, directly or through a helper | 5, 6 (mutant 4) |
| A reader admits a credited run whose Result cell reads `held`, `could-not-check`, `blocked` or an unknown token | 2, 4, 6 |
| An expectation cell or Observed prose holds a row the Result cell passes (the #7910 over-hold) | 1, 6 (mutants 1, 2) |
| The wrong run is read: a superseded hold leaks into a later PASS, or a later HELD is masked by an earlier PASS | 3, 6 (mutants 3, 7, 8) |
| A later PASS that skips a row an earlier run held clears the model autoflip, or a failed witness check falls through to an admit | 2, 6 (mutant 9) |
| A held row placed after a lone carriage return is read as part of the line above and admitted | 2, 4 |
| A file reader erases a lone carriage return before the latest entry heading, so the credited run is narrowed past an earlier hold | 2, 6 (mutants 10, 11, 12) |
| A kept render or run-boundary rule regresses (`heldRender`'s carriage-return doubt, `heldRunFrom`, `heldBoundaryDoubt`, the carry view), so `latestPassRunFrom` narrows the credited run where the page does not show a live heading | 13 (the 60 kept heldscope-mutations.json mutants) |
| No credited run clears instead of refusing, at close-verify, the gate card or the sign-off card (the fallback gate-why names) | 10, 6 (mutant 5) |
| The acceptance route digests a line other than the held row's own, or a stale adjudication closes | 11, 6 (mutant 6) |
| The shared reader changes the flip's own answer | 4, 7 |
| Retiring statusgen/49's whole-entry mutant breaks brief 49's row-8 command | 12 |
| A corpus fixture is reworded so a case passes | 8 |
| A `consumers:` path is not actually routed in the delivery | 9 |
| Retiring a test drops a refusal that only that test asserted | no row; review-only (Task 4's per-test record and the test-ledger report in the PR body; the Ground rules make it a NEEDS_CONTEXT stop) |
| A real held run is refused today only by a retired rule, and the Result column does not carry the hold | no row; review-only (Task 1's per-rule coverage record; NEEDS_CONTEXT stop) |

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->
