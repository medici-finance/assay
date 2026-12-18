---
brief: assay:assay:statusgen:52
title: "Read every Evidence hold through the run-scoped Result-cell reader: close-verify, autoflip, verify-gate card, human-gate witness and acceptance route"
why: >-
  The verified flip reads a row's hold state from the Result cell of the credited run. Five other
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
decision-issue: 8244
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
schema: brief-v2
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
---

# Brief 52 — Read every Evidence hold through the run-scoped Result-cell reader: close-verify, autoflip, verify-gate card, human-gate witness and acceptance route

## Context
files: statusgen/flipreader.go, statusgen/verifyissues.go, statusgen/heldscope.go, statusgen/heldjoin.go, statusgen/acceptancerouteclose.go, statusgen/acceptanceroutesource.go, statusgen/humangatewitness.go, statusgen/awaiting_bucket.go, statusgen/autoflip.go, statusgen/holdreader_test.go (new), statusgen/holdcorpus_test.go (new), statusgen/holdreader-mutations.json (new), statusgen/testdata/holdcorpus/** (new), docs/witness-readers.md, changelog/statusgen-52-hold-reader.md
facts:
- Root invariant (#8244): a row's hold state is decided by the Result cell of the run being credited, read as data. Expectation cells, notes, Observed prose and free text never decide it. A table with no Result column decides nothing.
- The flip already holds it. `flipRunHeld` (statusgen/flipreader.go) reads every data row keyed to a Verify row, in every table of the credited run whose header has a `result` column, and takes the Result cell's leading token (`flipResultTokens`: `held`, `could-not-check` and `blocked` hold; `pass`, `fail`, `could-not-run`, `deferred`, `skip` and `author-added` do not; any other token refuses as could-not-check). A table with no Result column is skipped (`if result < 0 { continue }`). It is called by `flipHeldRefusal` (verifyflip and the reconcile fold) and by `selectedclosure.go`.
- Five other readers still run the whole-entry scan `scanHeldSignals` (statusgen/verifyissues.go) with `heldScanScope` rules 1-8 (statusgen/heldscope.go), each through a different entry point and flag set:
  - close-verify: `closeVerifyHeldRefusal` calls `heldRefusal`, which calls `unroutedHeldLine(evidence, false)`. Rule 3c is not read here.
  - model autoflip: `verifyPassHeldWitnessed` (called from statusgen/autoflip.go) runs `scanHeldSignals(evidence, false, false)`, then, only when `closureRunWitnesses` passes on the run `flipLatestPass` selects, re-reads with `unroutedHeldLine(evidence, true)` (rules 3c, 7).
  - verify-gate card: `unroutedHeldLine(bf.Evidence, false)` in the gate-card builder (statusgen/verifyissues.go), and `verifyPassHeldContradiction` in `signOffAct` (statusgen/awaiting_bucket.go).
  - human-gate witness: `humanGateHoldDecision` (statusgen/humangatewitness.go) calls `scanHeldRefusals(bf.Evidence, false)`.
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
- The acceptance route binds a refusal to the digest of an Evidence line (`acceptanceroutesource.go`). A row-keyed reader must therefore return the Evidence line number of the held row, and the digest of that line is what an adjudication binds to. This is why D3 exists.
- Not established from the code: the design note's origin issues #2098 (the `is held to` prose) and #6789 (emphasis and comment-split markers) appear in no comment of statusgen/heldscope.go or statusgen/verifyissues.go. A grep for "is held to" in the statusgen sources finds only unrelated comments. The comment-split and inch-mark code is commit a34d04c8e2, whose message carries no issue number. Both are left out of `issues:`, and Task 1 records the origin of each rule it retires from the code or its history.
- Owner: no semantic-owner row in docs/contracts.md names the hold reading (checked 2026-12-18). `S-evidence-coverage` is nearest and owns witness coverage, not hold state, so the owner below is a new in-package reader, not a contract row.
- Today's readers stay in force until this brief's replacement is reviewed and merged (#8244 ruling, https://github.com/medici-finance/assay/issues/8244#issuecomment-7704988973). That ruling predates this brief's id, so it is context and not a ruling on statusgen/52: a ruling naming statusgen/52 is still required before the brief moves to implemented. Per-issue fixes already in flight continue; where one lands first, its instance stays in the corpus.
design-fit:
  owner: statusgen/flipreader.go — the one reader of an Evidence run's hold state, now called by the flip and by the readers above
  contract: none — no semantic-owner index row covers hold state; this brief records the boundary in docs/witness-readers.md
  retires: [whole-entry held scan as a hold input at close-verify, the model autoflip, the verify-gate card, the human-gate witness and the acceptance route (heldscope.go rules 1-8 stop deciding any gate), the exact-name column maps in heldColumn, the comment-split and emphasis-inch read in heldjoin.go]
  weight: "verbs 0; flags 0; refusals: no new refusal class, the could-not-check refusal for an unreadable Result token is the flip's own; rule-text lines: net negative (eight prose-exclusion rules and four supersession rules stop applying; one run-scoped rule replaces them)"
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
- **A (default).** No credited run reads as could-not-check: the reader refuses, never clears. The refusal text is today's, where close-verify already refuses `implemented` Evidence with no strict PASS marker. A brief whose README row says verified but whose Evidence has no strict PASS therefore still refuses at close-verify.
- **B.** Read the last Evidence entry as the run. Rejected by default: an entry with no PASS marker is not a run anything credited, and reading it would let the whole-entry habit back in through the fallback.

Default if no answer: none — blocks until answered

**D3. What the acceptance route binds to.** The route binds each refusal to the SHA-256 of an Evidence line.
- **A (default).** The shared reader returns the Evidence line number of each held row, and the route digests that line exactly as it does today. A refusal for a row no longer held simply no longer exists; an adjudication bound to a line that the old scan read and the new reader does not is stale, and the route reports it as stale, never as satisfied.
- **B.** Digest the held row's Result cell only, so a Note edit does not stale an adjudication. Rejected by default: it widens what an adjudication binds to, which is a change to the route's trust boundary and needs its own ruling.

Default if no answer: none — blocks until answered

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- Never reword an existing Evidence entry in the tree to make a corpus case pass. Fixtures copy Evidence as it was landed.
- Do not loosen the flip. Every statusgen/49 corpus case (`TestFlipCorpusAdmit`, `TestFlipCorpusRefuse`) keeps its answer.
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
   - **Must admit and refuse:** a table with no Result column holding could-not-check anywhere in it decides nothing, while a table with a Result column in the same run still decides.
3. **Extend the reader** in `statusgen/flipreader.go`. Add one entry point that takes a Verify section and a run (the text and its first Evidence line) and returns every held row with its Evidence line number, the row key, its token and whether the token is unknown. `flipRunHeld` stays the first-row view of it, so the flip's answer does not change. Selection of the run stays `flipLatestPass`; a reader with no selectable run follows the D2 default.
4. **Route the six readers** through it: `closeVerifyHeldRefusal`, `verifyPassHeldWitnessed` (plain read and witnessed read), the verify-gate card's `unroutedHeldLine` call and `signOffAct`, `humanGateHoldDecision`, and `readAcceptanceSourceAt` with the D3 digest rule. Delete the hold decision from `scanHeldSignals`, `scanHeldRefusals`, `unroutedHeldLine` and `verifyPassHeldContradiction`; remove the rules on the retirement list from `heldscope.go` and `heldjoin.go`, and any helper left with no caller. The verdict readers (`lastVerifyVerdict`, `verdictFailAfterStrictPass`) are not hold readers and stay as they are.
5. **Pin the gate.** Write `statusgen/holdreader-mutations.json`: the harness's positive control plus exactly these four mutants: read an expectation cell as a result cell; read Observed prose for a hold; read a run before the credited one; make one reader call the old text scan again. Each must be caught by the corpus. `muhar` reports the positive control on its own line and leaves it out of `Totals`, so a conforming spec prints `Totals: 4 caught`; Verify row 6 enforces that floor of 4 in its command.
6. Update `docs/witness-readers.md` (the census) with the one hold reader and its callers. Write the changelog fragment.
7. Write `## Human decision` (decision-trigger: spec) before implementing Tasks 3-4, naming the exact retirement list and the D2 and D3 rules as options, with this brief's choice as the default.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci +mutation | `cd statusgen && go test . -run '^TestHoldCorpusAdmit$' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r1.out" 2>&1 && grep -E '^--- PASS: TestHoldCorpusAdmit \(' "${TMPDIR:-/tmp}/sg52-r1.out"` | exit 0; output contains "--- PASS: TestHoldCorpusAdmit" — every `want: admit` case is admitted at all six readers, including the #7910 negative-path row under each of the five expectation headers |
| 2 | check:ci +mutation | `cd statusgen && go test . -run '^TestHoldCorpusRefuse$' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r2.out" 2>&1 && grep -E '^--- PASS: TestHoldCorpusRefuse \(' "${TMPDIR:-/tmp}/sg52-r2.out"` | exit 0; output contains "--- PASS: TestHoldCorpusRefuse" — a credited run whose Result cell reads held, could-not-check, blocked or an unknown token refuses at every one of the six readers, not only the flip |
| 3 | check:ci +mutation | `cd statusgen && go test . -run '^TestHoldRunScope$' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r3.out" 2>&1 && grep -E '^--- PASS: TestHoldRunScope \(' "${TMPDIR:-/tmp}/sg52-r3.out"` | exit 0; output contains "--- PASS: TestHoldRunScope" — a superseded earlier run's hold does not leak into a later PASS, and a later HELD is not masked by an earlier PASS, at every reader; a table with no Result column decides nothing |
| 4 | check:ci +neighbour | `cd statusgen && go test . -run '^TestHoldReadersAgreeWithFlip$' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r4.out" 2>&1 && grep -E '^--- PASS: TestHoldReadersAgreeWithFlip \(' "${TMPDIR:-/tmp}/sg52-r4.out"` | exit 0; output contains "--- PASS: TestHoldReadersAgreeWithFlip" — on every statusgen/49 flip corpus case and every hold corpus case, each of the six readers gives the same hold answer as `flipRunHeld` |
| 5 | check:ci +dereference | `cd statusgen && go test . -run '^TestHoldReadersShareOne$' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r5.out" 2>&1 && grep -E '^--- PASS: TestHoldReadersShareOne \(' "${TMPDIR:-/tmp}/sg52-r5.out"` | exit 0; output contains "--- PASS: TestHoldReadersShareOne" — the test parses the package source and fails if any of the six call sites still reaches `scanHeldSignals`, `scanHeldRefusals`, `unroutedHeldLine` or `verifyPassHeldContradiction` for a hold decision, or if any retirement-list symbol still has a definition |
| 6 | check +mutation | `d=$(mktemp -d "${TMPDIR:-/tmp}/sg52-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec holdreader-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE '^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out" && ! grep -qE '^Totals: [0-3] caught' "$d/out" && sed -nE 's/^Totals: ([0-9]+) caught, .*/caught \1/p' "$d/out"` | exit 0; output contains `0 NOT CAUGHT, 0 could-not-mutate`; the last line reads `caught <n>` with n at least 4, the count taken from muhar's `Totals: <n> caught, 0 NOT CAUGHT, 0 could-not-mutate.` line (the four Task 5 mutants; the positive control is reported on its own line); the command itself exits non-zero on a `Totals` count below 4 |
| 7 | check:ci +neighbour | `cd statusgen && go test . -run '^TestFlipCorpusAdmit$' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r7.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusAdmit \(' "${TMPDIR:-/tmp}/sg52-r7.out" && go test . -run '^TestFlipCorpusRefuse$' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r7.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusRefuse \(' "${TMPDIR:-/tmp}/sg52-r7.out" && go test . -run '^TestCheckVerifiedAgrees$' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r7.out" 2>&1 && grep -E '^--- PASS: TestCheckVerifiedAgrees \(' "${TMPDIR:-/tmp}/sg52-r7.out"` | exit 0; output contains "--- PASS: TestCheckVerifiedAgrees" — the statusgen/49 flip corpus (admit and refuse) and the check-verified agreement test keep every answer, so the shared reader did not loosen or tighten the flip |
| 8 | check +dereference | `cd statusgen && go test . -run '^TestHoldCorpusSources$' -count=1 -v > "${TMPDIR:-/tmp}/sg52-r8.out" 2>&1 && grep -E '^--- PASS: TestHoldCorpusSources \(' "${TMPDIR:-/tmp}/sg52-r8.out"` | exit 0; output contains "--- PASS: TestHoldCorpusSources" — each non-planted fixture's `evidence.md` equals the Evidence section of `case.json`'s brief at `case.json`'s commit, read with git (needs full history, so not check:ci) |
| 9 | check +flow | `test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && d=$(mktemp -d "${TMPDIR:-/tmp}/sg52-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/52 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | exit 0, post-merge: `ASSAY_DELIVERY_SHA` is the merged delivery commit and `ASSAY_DELIVERY_BASE_SHA` its first parent. Each `consumers:` path routed to this brief is corroborated by the delivery diff |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->
