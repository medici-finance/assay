---
brief: assay:assay:statusgen:49
title: Read the latest Verify run as data at the verified flip, with a two-direction regression corpus
why: >-
  The step that moves a brief from implemented to verified decides by scanning the whole Evidence
  entry as free text. Each wording it misreads has been patched one at a time, and new wordings keep
  arriving: on 2026-12-03 eleven briefs with a credited non-implementer PASS could not reach
  verified, and one past defect credited a row from an earlier run. A reader that takes only the
  latest run's rows as data ends the class, and a corpus built from every known instance, in both
  directions, keeps the gate from loosening or tightening silently.
wave: 1
depends: []
unblocks: []
effort: L
gate: human
decision-issue: 8983
ruling: "https://github.com/medici-finance/assay/issues/8983#issuecomment-7748156468"
design: DR-statusgen-49
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
gate-why: >-
  This is the anti-self-certification gate. A reader that admits one form too many lets a brief
  reach verified on a run that does not support it, and a reader that admits too few holds credited
  work. The human confirms, at sign-off, the exact Runner forms the new grammar admits, the run
  boundary rule, and the flip/outcome ordering rule, against the corpus.
decision-trigger: spec
issues: [4200, 4721, 7910, 7578, 6767, 7591, 5429, 5530, 4451, 7994, 7048, 6734]
regression-of: "#6638 (held-scan rule 7, merged 2026-11-16), the latest of the per-pattern fixes this brief replaces"
schema: brief-v2
outcome: none
version: 1
authored: 2026-12-14 by the intake desk (class brief answering #8244)
sources:
  - "#8244 (class decision; the driver ruled proceed on 2026-12-14, with today's reader in force until this brief's replacement is reviewed and merged)"
  - "#4200, #4721, #7910, #7578 (group 1: prose read as a live hold)"
  - "#6767, #7591, #5429 (group 2: reads beyond the latest run, both directions)"
  - "#5530, #4451 (group 3: Runner-cell grammar)"
  - "#7994 and its merged fix #8000 (group 4: mixed-lane attestation)"
  - "#7048, #6734 (group 5: flip and outcome record ordering)"
  - "freshness-checked 2026-12-14 @ 29427b769b (origin/main): all twelve issues open; #8000 and #6638 merged; runnerDescQualRe still lacks the `(<model>, strong tier)` form; the paired verifier landing (8b03d63366, 2026-11-25) exists, and the mutual wait was still reported after it (#4721, 2026-12-03)"
exec-tier: strong
exec-tier-why: "(a) the reader's run boundary and Runner grammar are design decisions; (b) verifyflip, check-verified, the reconcile fold and the outcome writer must agree; (c) a subtle loosening survives ordinary tests and lets an unverified brief flip."
domain: complicated
consumers:
  - "statusgen/verifyflip.go: follow-up statusgen/49 (this brief; the latest-PASS selection, Date/Runner row read and held check route through the new reader)"
  - "statusgen/verifyissues.go: follow-up statusgen/49 (this brief; flipHeldRefusal reads Result cells of the latest run only)"
  - "statusgen/heldscope.go: follow-up statusgen/49 (this brief; the whole-entry rules stop deciding the flip and stay only for the readers listed out-of-scope below)"
  - "statusgen/runnercell.go: follow-up statusgen/49 (this brief; one Runner grammar derived from the forms the writers emit)"
  - "statusgen/reconcilefold.go: follow-up statusgen/49 (this brief; the fold reaches the reader through flipHeldRefusal)"
  - "statusgen/briefinfo.go: follow-up statusgen/49 (this brief; brief --check-verified agrees with verifyflip on every corpus case)"
  - "tools/desk/cmd/deskevidence/outcomeflip.go: follow-up statusgen/49 (this brief; the paired landing is the one sanctioned order for the flip and the verified outcome record)"
  - "close-verify and the autoflip contradiction check (closeVerifyHeldRefusal, verifyPassHeldContradiction): out-of-scope (the ruling scopes this brief to the verified flip; moving them onto the reader is deferred to an unauthored follow-up once this reader merges)"
  - "desk-tools/65 (typed row disposition written by the verifier tooling): out-of-scope (it would have changed what the writer records; it had its own decision, #9609, and was withdrawn on 2026-12-22)"
id: 4ab809b9-d177-4545-b32c-6a50ff6ef699
---

# Brief 49 — Read the latest Verify run as data at the verified flip, with a two-direction regression corpus

## Context
files: statusgen/verifyflip.go, statusgen/verifyissues.go, statusgen/heldscope.go, statusgen/runnercell.go, statusgen/reconcilefold.go, statusgen/briefinfo.go, statusgen/flipreader.go (new), statusgen/flipreader_test.go (new), statusgen/flipcorpus_test.go (new), statusgen/flipreader-mutations.json (new), statusgen/testdata/flipcorpus/** (new), tools/desk/cmd/deskevidence/outcomeflip.go, tools/desk/cmd/deskevidence/main.go, docs/witness-readers.md, changelog/statusgen-49-run-scoped-flip-reader.md
facts:
- Class (2026-12-14, #8244): `statusgen verifyflip` decides by reading the whole Evidence entry as text. Every instance below is that scan reading too much or too little. Each per-pattern fix added another rule to the scan.
- Group 1, prose read as a live hold (must FLIP): #4200 (desktools-go-git/06, a risk-value cell reading "maps to could-not-check"), #4721 (graph-execution/29, prose naming a mutation or a past hold; on 2026-12-03 the same shape held desktools-v2/23, desktools-v2/72, desktools-v2/44 and forge-gitlab/13), #7910 (asserted system states such as "held as unknown" or "pending" in a PASS row note), #7578 (composability/01, a `<a verb …>` witness placeholder read as an open HTML tag).
- Group 2, reads beyond the latest run: #6767 (desk-supervision/13 and /34, a superseded HELD line refuses a later PASS; on 2026-12-03 also desktools-v2/13) and #7591 (build-less-brittle/12, an older supplemental Runner cell with no sha; on 2026-12-03 also desk-tools/38) must FLIP. #5429 (a Date (UTC) row from an earlier run at another sha is credited) must REFUSE: an earlier run's row is never credited.
- Group 3, Runner grammar: #5530's residual (2026-12-03T12:13Z) is harness-portability/17, whose 13/13 PASS is refused because `runnerDescQualRe` in statusgen/runnercell.go (`^(?:model verifier(?: [a-z0-9][a-z0-9.-]*)?|[a-z0-9][a-z0-9.-]* verifier)$`) does not admit the desk-verb-stamped `(<model>, strong tier)` qualifier; it must FLIP. #4451 (a Runner cell without `@ <sha>` that lint and deskevidence accept) is decided by the same grammar. Every near-miss pinned on #5530 must still REFUSE: a different login, a different sha, a different on-behalf-of principal, a tree suffix that differs (`+dirty` against bare or `+unknown`), a contradicting identity source, or the implementer's identity.
- Group 4: #7994 (a mixed host/container PASS carries the attestation line twice; held desktools-v2/21, graph-execution/34, statusgen/26 and statusgen/18 on 2026-12-03). Its fix #8000 merged 2026-12-03. The corpus still carries it, so the new reader cannot reopen it.
- Group 5, ordering: #7048 — verifyflip refuses with "outcome record revision mismatch" when the newest landed outcome record (a `blocked` or `verify-fail` record) names an earlier source, and `deskevidence` refuses a verified record while the brief is `implemented`, so each waits on the other. A paired landing exists (commit 8b03d63366, `deskevidence` outcomeflip.go; `verifyflip --plan-outcome`), and the wait was still reported after it (#4721, 2026-12-03T10:02Z). #6734: verifyflip does not cross-check the outcome record against the flip.
- Runner agreement on main today (statusgen/runnercell.go header): login and sha (exact prefix of at least the tree-sha length) must match; the tree suffix must match; a descriptive qualifier may differ by row; an identity source (the constants verifyrun writes) may be omitted by a row but never contradicted; any other qualifier (such as the on-behalf-of principal) must be the same list in the same order. The stamp carries only what every row carries.
- Writers of Runner cells: `runnerCellText` and `runnerCellWithReads` in statusgen/verifyrun.go, and the `deskevidence` landing verbs. These define "every form the desk verbs stamp".
- Today's reader stays in force until this brief's replacement is reviewed and merged. Per-issue fixes already in flight continue and are not blocked by this brief; where one lands first, its instance stays in the corpus.
- Single point of failure today: one text scan over the whole Evidence entry decides the flip. After this brief, three independent layers decide it (see Task 3).
design-fit:
  owner: statusgen/flipreader.go (new) — the one reader of a Verify run for the verified flip
  contract: none — the flip reads a brief's own Evidence; no semantic-owner index row covers the run boundary yet, and this brief records the boundary in docs/witness-readers.md
  retires: [whole-entry held scan as a flip input (heldscope.go rules 1-7 stop deciding verifyflip), the separate latest-PASS selectors in verifyflip.go, the "outcome record revision mismatch" refusal for a record older than the credited run]
  weight: "verbs 0; flags 0; refusals -1 (revision mismatch on an older record) +0; rule-text lines: net negative (seven prose-exclusion rules stop applying to the flip; one run-boundary rule and one grammar replace them)"
  why-add: n/a
layering: one new in-package reader (statusgen/flipreader.go) that parses the latest run into typed rows; verifyflip, check-verified and the reconcile fold call it. No new process or trust boundary. The outcome writer keeps its own check and calls the same reader through statusgen (Task 4), so the two tools cannot disagree.

## Human decision
<!-- decision-trigger: spec. Written by the executor at pickup from the design step (Tasks 1-2).
     The class decision itself (proceed) is recorded on #8244. -->
The human confirms three choices at sign-off. Each one lists the options, and the first option is
the default this brief implements.

**D1. Runner forms the grammar admits.** A Runner cell reads
`<login> @ <sha>[<tree suffix>][ <reads>][ (<qualifier>)]…`. Login, sha (an exact prefix of at
least the tree-sha length), tree suffix, the on-behalf-of principal and any identity qualifier must
agree across the run's rows. An identity source may be left out by a row but never contradicted.
A descriptive qualifier may differ from row to row.
- **A (default).** The descriptive qualifiers are the closed table in `statusgen/flipreader.go`,
  which both the writers and the reader use. It holds `model verifier`, `model verifier <model>`,
  `<model> verifier` and `<model>, <tier> tier`, where `<tier>` is an `exec-tier:` value (`any` or
  `strong`). Any other parenthesised text is an identity qualifier and must agree exactly. A sha-less
  cell inside the credited run refuses, as it does today (#4451). A sha-less cell outside the
  credited run is never read (#7591).
  Note for the gate: no code writer emits the `<model>, <tier> tier` form today. Verifiers stamp it
  by hand, and the deskevidence verbs stamp only the principal. The table is therefore the single
  source, and `runnerVerifierQual` renders the form from it.
- **B.** No grammar extension. harness-portability/17 (#5530) stays refused until it is re-run with
  one form throughout.
- **C.** Treat any parenthesised qualifier as descriptive. Rejected: it lets a contradicting
  identity through. This is mutant 3 of Task 5.

Default if no answer: none — blocks until answered

**D2. Run boundary.**
- **A (default).** The credited run is the one latestPassSpan and latestPassRunFrom select today: it
  runs from the verdict before the latest strict PASS, or from the latest entry heading when that
  reads as one run. The reader reads only that run's tables. Within it, Date/Runner rows come only
  from tables keyed by a row column (`#`, `item` or `row`). An execution-witness row that the reader
  does not read as a Date/Runner row refuses, so the run reader and the witness reader agree on
  which tables are witness tables (#5429). Hold state comes only from Result cells, read as a
  leading token: `pass`, `fail`, `could-not-run`, `deferred`, `skip` and the protected writer's
  `author-added` (credited only by the protected closure) are not holds; `held`,
  `could-not-check` and `blocked` refuse; any other token refuses as could-not-check. Notes,
  Observed, Output and prose decide nothing. A `fail` row is left to the witness check, which owns
  coverage. Only rows keyed to a Verify row are read for hold state: a supplemental row (such as
  an `S1` reading) earns no credit, so it decides nothing either.
- **B.** Keep today's whole-entry hold scan alongside the Result-cell layer. Rejected by the class
  decision on #8244, because it keeps every group 1 and group 2 instance refused.

Default if no answer: none — blocks until answered

**D3. Ordering rule for the flip and the verified outcome record (#7048, #6734).**
- **A (default).** The flip and its verified record land together as one paired landing (`deskevidence`
  with `--outcome-record` and `--flip-verified`, through `verifyflip --plan-outcome`).
  - verifyflip judges the candidate record from the landing.
  - A landed record whose source is an ancestor of the credited source is superseded. It is never a
    revision mismatch. Without a candidate it reads as "no record at the credited source", and that
    refusal names the paired landing.
  - Any landed record at the credited source whose outcome is not a pass refuses, as does a
    candidate whose outcome is not a pass.
  - `deskevidence` accepts a verified record for an `implemented` brief only inside the paired
    landing.
- **B.** Only the newest record at the credited source counts. A later pass record at the same
  source then supersedes an earlier blocked record there. This is looser than the brief's rule; the
  gate may choose it if same-source re-runs after an environment block are common.

Default if no answer: none — blocks until answered

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- Never reword an existing Evidence entry in the tree to make a corpus case pass. Fixtures copy Evidence as it was landed.
- If a corpus case can only pass by admitting something looser than the facts above allow (same login, same sha, same tree suffix, same principal, no contradicting identity source), STOP and report NEEDS_CONTEXT. That is a decision for the human gate, not the implementer.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Re-check each instance on fresh main.** For every issue in `issues:`, take the named brief's Evidence as landed and run today's `statusgen verifyflip --dry-run` against it. Record, per instance, today's result and the result the facts require (FLIP or REFUSE). An instance already fixed on main stays in the corpus.
2. **Build the corpus.** Under `statusgen/testdata/flipcorpus/` (planned), one directory per case: `evidence.md` (the Evidence section copied verbatim from the brief file at a named commit), `case.json` (`issue`, `brief`, `commit`, `sha`, `runner`, `want`: `flip` or `refuse`, and for `refuse` the refusal class). Cover every instance in Context `facts:`, including each #5530 near-miss as its own `refuse` case and #5429 as a `refuse` case. Add one positive-control case per group that plants a second instance of the defect in a new wording not seen in any issue (rule 14 fail-first plant).
3. **Write the reader** in `statusgen/flipreader.go` (planned), with three independent layers:
   - **Run boundary.** Select the latest run by its own header (the run's verdict line and its Date/Runner table). Read nothing outside it: no earlier run, no prose between runs, no superseded HELD line.
   - **Row result from the Result cell.** Each row's result is the Result cell's leading token, read as data. Notes, Observed and any other prose never decide a row. A Result cell that does not read as a known token refuses as could-not-check, never as PASS.
   - **One Runner grammar.** Generate the admitted forms from the writers in Context `facts:` (one table both writers and the reader share), so the reader admits exactly the forms a writer emits, including `(<model>, strong tier)`, and nothing more. Keep main's agreement rule unchanged.
   Route `verifyflip`, `flipHeldRefusal`, the reconcile fold and `brief --check-verified` through it. Delete the flip's use of the whole-entry scan; leave the scan in place for the readers listed out-of-scope in `consumers:`.
4. **One ordering rule for the flip and the outcome record (#7048, #6734).** The flip and its verified outcome record are one paired landing (the existing `deskevidence` outcome-flip path with `verifyflip --plan-outcome`). In it:
   - verifyflip judges the candidate record from the landing, not the newest landed record;
   - a landed record whose source predates the credited run is superseded by the candidate and is never a mismatch;
   - a landed or candidate record at the credited source that disagrees with the flip refuses (#6734);
   - `deskevidence` accepts a verified record for an `implemented` brief only inside that paired landing, after the same reader admits the run.
   No other order is sanctioned. Write this rule once, in `docs/witness-readers.md`, and cite it from both tools' usage text.
5. **Pin the gate.** Write `statusgen/flipreader-mutations.json` (planned): the harness's positive control plus exactly these five mutants: read past the run boundary; read a hold from Notes prose; admit any parenthesised qualifier; let the identity source differ; accept an older outcome record at the credited source. Each must be caught by the corpus. `muhar` reports the positive control on its own line and leaves it out of `Totals`, so a conforming spec prints `Totals: 5 caught`; Verify row 8 enforces that floor of 5 in its command and prints the caught count as its last line, so the grader's floor reads that count.
6. Update `docs/witness-readers.md` (the census) with the new reader and the run-boundary rule. Write the changelog fragment.
7. Write `## Human decision` (decision-trigger: spec) before implementing Tasks 3-4. Name the exact admitted Runner forms and the ordering rule as options, with this brief's choice as the default.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `cd statusgen && go test . -run '^TestFlipCorpusAdmit$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r1.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusAdmit \(' "${TMPDIR:-/tmp}/sg49-r1.out"` | exit 0; output contains "--- PASS: TestFlipCorpusAdmit" — every `want: flip` case flips, including desktools-v2/23, /72, /44, forge-gitlab/13, desktools-v2/13, desk-tools/38 and harness-portability/17 |
| 2 | check:ci +mutation | `cd statusgen && go test . -run '^TestFlipCorpusRefuse$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r2.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusRefuse \(' "${TMPDIR:-/tmp}/sg49-r2.out"` | exit 0; output contains "--- PASS: TestFlipCorpusRefuse" — every `want: refuse` case refuses with its named class, including #5429's earlier-run row and each #5530 near-miss |
| 3 | check:ci +mutation | `cd statusgen && go test . -run '^TestFlipCorpusPlants$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r3.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusPlants \(' "${TMPDIR:-/tmp}/sg49-r3.out"` | exit 0; output contains "--- PASS: TestFlipCorpusPlants" — each per-group planted wording is decided as its case says (positive control) |
| 4 | check:ci +neighbour | `cd statusgen && go test . -run '^TestCheckVerifiedAgrees$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r4.out" 2>&1 && grep -E '^--- PASS: TestCheckVerifiedAgrees \(' "${TMPDIR:-/tmp}/sg49-r4.out"` | exit 0; output contains "--- PASS: TestCheckVerifiedAgrees" — `brief --check-verified` and verifyflip give the same answer on every corpus case (#6767) |
| 5 | check:ci +flow | `cd statusgen && go test . -run '^TestFlipOutcomeOrder$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r5.out" 2>&1 && grep -E '^--- PASS: TestFlipOutcomeOrder \(' "${TMPDIR:-/tmp}/sg49-r5.out"` | exit 0; output contains "--- PASS: TestFlipOutcomeOrder" — a brief with an older blocked record and a credited PASS reaches verified in one paired landing; a disagreeing record at the credited source refuses |
| 6 | check:ci +flow | `cd tools/desk && GOWORK=off go test ./cmd/deskevidence/ -run '^TestPairedFlipOrder$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r6.out" 2>&1 && grep -E '^--- PASS: TestPairedFlipOrder \(' "${TMPDIR:-/tmp}/sg49-r6.out"` | exit 0; output contains "--- PASS: TestPairedFlipOrder" — the writer accepts the verified record inside the paired landing and refuses it outside |
| 7 | check:ci +mutation | `cd statusgen && go test . -run '^TestRunnerGrammarWriters$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r7.out" 2>&1 && grep -E '^--- PASS: TestRunnerGrammarWriters \(' "${TMPDIR:-/tmp}/sg49-r7.out"` | exit 0; output contains "--- PASS: TestRunnerGrammarWriters" — every form the writers emit parses, and a qualifier no writer emits refuses |
| 8 | check +mutation | `d=$(mktemp -d "${TMPDIR:-/tmp}/sg49-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec flipreader-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE '^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out" && ! grep -qE '^Totals: [0-4] caught' "$d/out" && sed -nE 's/^Totals: ([0-9]+) caught, .*/caught \1/p' "$d/out"` | exit 0; output contains `0 NOT CAUGHT, 0 could-not-mutate`; the last line reads `caught <n>` with n at least 5, the count taken from muhar's `Totals: <n> caught, 0 NOT CAUGHT, 0 could-not-mutate.` line (the five Task 5 mutants; the positive control is reported on its own line, not in `Totals`); the command itself exits non-zero on a `Totals` count below 5 |
| 9 | check +dereference | `cd statusgen && go test . -run '^TestFlipCorpusSources$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r9.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusSources \(' "${TMPDIR:-/tmp}/sg49-r9.out"` | exit 0; output contains "--- PASS: TestFlipCorpusSources" — each fixture's `evidence.md` equals the Evidence section of `case.json`'s brief at `case.json`'s commit, read with git (needs full history, so not check:ci) |
| 10 | check +flow | `test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && d=$(mktemp -d "${TMPDIR:-/tmp}/sg49-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/49 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | exit 0, post-merge: `ASSAY_DELIVERY_SHA` is the merged delivery commit and `ASSAY_DELIVERY_BASE_SHA` its first parent. Each `consumers:` path routed to this brief is corroborated by the delivery diff; the two out-of-scope entries stay review judgments |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test . -run '^TestFlipCorpusAdmit$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r1.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusAdmit \(' "${TMPDIR:-/tmp}/sg49-r1.out"` | pass exit=0 sandbox=container-netns | sha256:9cc82a868c80 | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test . -run '^TestFlipCorpusRefuse$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r2.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusRefuse \(' "${TMPDIR:-/tmp}/sg49-r2.out"` | pass exit=0 sandbox=container-netns | sha256:3c75a3074713 | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test . -run '^TestFlipCorpusPlants$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r3.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusPlants \(' "${TMPDIR:-/tmp}/sg49-r3.out"` | pass exit=0 sandbox=container-netns | sha256:f717985a9668 | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test . -run '^TestCheckVerifiedAgrees$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r4.out" 2>&1 && grep -E '^--- PASS: TestCheckVerifiedAgrees \(' "${TMPDIR:-/tmp}/sg49-r4.out"` | pass exit=0 sandbox=container-netns | sha256:057e885b8c5d | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test . -run '^TestFlipOutcomeOrder$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r5.out" 2>&1 && grep -E '^--- PASS: TestFlipOutcomeOrder \(' "${TMPDIR:-/tmp}/sg49-r5.out"` | pass exit=0 sandbox=container-netns | sha256:9ab8a4c176b7 | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOWORK=off go test ./cmd/deskevidence/ -run '^TestPairedFlipOrder$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r6.out" 2>&1 && grep -E '^--- PASS: TestPairedFlipOrder \(' "${TMPDIR:-/tmp}/sg49-r6.out"` | pass exit=0 sandbox=container-netns | sha256:6f654d456064 | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd statusgen && go test . -run '^TestRunnerGrammarWriters$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r7.out" 2>&1 && grep -E '^--- PASS: TestRunnerGrammarWriters \(' "${TMPDIR:-/tmp}/sg49-r7.out"` | pass exit=0 sandbox=container-netns | sha256:7450e877cfb6 | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:6c13ff9305e71ba7254990655c0099bff219c1e97dd3e2da68a7942b0ebb09b4
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9148 run=1104e111707918c6e01938cb5555ddb7047099c8be591a6e689e569a435536bf source=796b690b4e6ce6bf65dcea4f8cb2dc4660cb4307 brief=docs/streams/statusgen/brief-49-run-scoped-flip-reader.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1104e111707918c6e01938cb5555ddb7047099c8be591a6e689e569a435536bf source=796b690b4e6ce6bf65dcea4f8cb2dc4660cb4307 tree=sha256:6c13ff9305e71ba7254990655c0099bff219c1e97dd3e2da68a7942b0ebb09b4 witness=sha256:2d4bb528b148c65b5bb17fb8b7d789d5941a9009c3f4c9bc1d0ae9d793e81b1f opened=2026-12-18T14:15:54Z closed=2026-12-18T14:20:01Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 8 | `d=$(mktemp -d "${TMPDIR:-/tmp}/sg49-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec flipreader-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE '^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out" && ! grep -qE '^Totals: [0-4] caught' "$d/out" && sed -nE 's/^Totals: ([0-9]+) caught, .*/caught \1/p' "$d/out"` | pass exit=0 | sha256:e808c14dc4f9 | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=796b690b4e6c |
| 9 | `cd statusgen && go test . -run '^TestFlipCorpusSources$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r9.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusSources \(' "${TMPDIR:-/tmp}/sg49-r9.out"` | pass exit=0 | sha256:c2c09beecf48 | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=796b690b4e6c |
| 10 | `test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && d=$(mktemp -d "${TMPDIR:-/tmp}/sg49-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/49 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | pass exit=0 | sha256:3d0b1b6c12bb | 2026-12-18 | assay-verifier-app[bot] @ 796b690b4e6c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=796b690b4e6c |
Verification-Attestation: medici-finance/assay#9148 run=1104e111707918c6e01938cb5555ddb7047099c8be591a6e689e569a435536bf source=796b690b4e6ce6bf65dcea4f8cb2dc4660cb4307 brief=docs/streams/statusgen/brief-49-run-scoped-flip-reader.md model=claude-opus-5-5 tier=strong

Verifier notes, 2026-12-18, claude-opus-5-5 at strong tier, admitted by deskdispatch --check-verifier (run 1104e111707918c6e01938cb5555ddb7047099c8be591a6e689e569a435536bf, source 796b690b4e6ce6bf65dcea4f8cb2dc4660cb4307, attestation record medici-finance/assay#9148). The delivering change is PR #8979, merge commit 0ff7235b71923c06f13ec45ca98eebd14cd7675d (first parent 7c931a651060349f33baab342723744c531a4018), read from the forge. Rows 1 to 7 (check:ci) ran in the rule-45 container bracket on the pinned verify-runner v1.0.104 image (sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5), network none, with `--rows 1,2,3,4,5,6,7`; the bracket digest reports verdict=match. Rows 8 to 10 (check) ran on the darwin host with `--rows 8,9,10 --fail-first --delivering-commit 0ff7235b71923c06f13ec45ca98eebd14cd7675d --timeout 30m`; no row is risk-bearing, so no base run happened, and the delivering commit supplied the delivery coordinates row 10 reads. `statusgen verifyrun --check` on this brief reports 10 pass, 0 fail of 10 Verify rows.

RISK-VALUE: DERIVED — runnerDescForms `<model>, <tier> tier` = runnerModelSlug + `, (?:any|strong) tier` @ statusgen/flipreader.go:58, tiers from validExecTier = {"any": true, "strong": true} @ statusgen/brieffile.go:326 — the closed table holds exactly the four forms DR-statusgen-49 D1 A accepts, and the tier alternation is the brief's exec-tier vocabulary, so no other tier word is admitted.
RISK-VALUE: DERIVED — flipResultTokens @ statusgen/flipreader.go:121 — the decided and refusing sets are exactly the two lists in DR-statusgen-49 D2 A, and a word outside the map refuses, as that decision requires.
RISK-VALUE: DERIVED — flipRowKeyCols = {"#": true, "item": true, "row": true} @ statusgen/flipreader.go:97 — the row-key columns DR-statusgen-49 D2 A names, and no others.
Lower-ranked, reversible, not derived further: runnerModelSlug = `[a-z0-9][a-z0-9.-]*` @ statusgen/flipreader.go:49 (unchanged from the regex main carried before this change) and the muhar suite `-timeout 300s` @ statusgen/flipreader-mutations.json:2 (an operational limit).

This brief is `gate: human`: this PASS is a model stamp only, and sign-off of the grammar, the run boundary and the ordering rule stays with the driver.

**VERIFY: PASS** — 10/10 rows pass (rows 1-7 container bracket, rows 8-10 host)


| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test . -run '^TestFlipCorpusAdmit$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r1.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusAdmit \(' "${TMPDIR:-/tmp}/sg49-r1.out"` | pass exit=0 sandbox=container-netns | sha256:011c23eec929 | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test . -run '^TestFlipCorpusRefuse$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r2.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusRefuse \(' "${TMPDIR:-/tmp}/sg49-r2.out"` | pass exit=0 sandbox=container-netns | sha256:ed6b32bef4a3 | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test . -run '^TestFlipCorpusPlants$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r3.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusPlants \(' "${TMPDIR:-/tmp}/sg49-r3.out"` | pass exit=0 sandbox=container-netns | sha256:f717985a9668 | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test . -run '^TestCheckVerifiedAgrees$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r4.out" 2>&1 && grep -E '^--- PASS: TestCheckVerifiedAgrees \(' "${TMPDIR:-/tmp}/sg49-r4.out"` | pass exit=0 sandbox=container-netns | sha256:6cf77a8b5cce | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test . -run '^TestFlipOutcomeOrder$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r5.out" 2>&1 && grep -E '^--- PASS: TestFlipOutcomeOrder \(' "${TMPDIR:-/tmp}/sg49-r5.out"` | pass exit=0 sandbox=container-netns | sha256:ef9a508fdec3 | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOWORK=off go test ./cmd/deskevidence/ -run '^TestPairedFlipOrder$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r6.out" 2>&1 && grep -E '^--- PASS: TestPairedFlipOrder \(' "${TMPDIR:-/tmp}/sg49-r6.out"` | pass exit=0 sandbox=container-netns | sha256:84a0765217a2 | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd statusgen && go test . -run '^TestRunnerGrammarWriters$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r7.out" 2>&1 && grep -E '^--- PASS: TestRunnerGrammarWriters \(' "${TMPDIR:-/tmp}/sg49-r7.out"` | pass exit=0 sandbox=container-netns | sha256:7450e877cfb6 | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:e7016a2dbff913cb3f007a3ead849c9227bc9334d90adbc0fc213fcc7d71b21a
Container-Image: sha256:46d119ca0f89a0a8d7e39dece9d9221432c951f4313608a2b64781fcbd356c68
Module-Cache: sha256:b83184721a50616a069d3e71b5f3abf9205a288293c88b463208035f28686b03
Verification-Attestation: medici-finance/assay#9710 run=db43c6684cd7dda5511ee8a8d2f1428fa8a4e2d09cb71ce525e40bfbed1ab177 source=c3f8cd4786d7979f691fabf70c72cfa617fdaff2 brief=docs/streams/statusgen/brief-49-run-scoped-flip-reader.md model=claude-opus-5-6 tier=strong
Admission-Bracket: run=db43c6684cd7dda5511ee8a8d2f1428fa8a4e2d09cb71ce525e40bfbed1ab177 source=c3f8cd4786d7979f691fabf70c72cfa617fdaff2 tree=sha256:e7016a2dbff913cb3f007a3ead849c9227bc9334d90adbc0fc213fcc7d71b21a witness=sha256:efcdfc79466d2d431a5637d420d6f743bac54bdf6f123303aff2e7742bdef91f opened=2026-12-23T19:57:13Z closed=2026-12-23T19:59:32Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 8 | `d=$(mktemp -d "${TMPDIR:-/tmp}/sg49-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec flipreader-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE '^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out" && ! grep -qE '^Totals: [0-4] caught' "$d/out" && sed -nE 's/^Totals: ([0-9]+) caught, .*/caught \1/p' "$d/out"` | pass exit=0 | sha256:110d5fbbdeee | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c3f8cd4786d7 |
| 9 | `cd statusgen && go test . -run '^TestFlipCorpusSources$' -count=1 -v > "${TMPDIR:-/tmp}/sg49-r9.out" 2>&1 && grep -E '^--- PASS: TestFlipCorpusSources \(' "${TMPDIR:-/tmp}/sg49-r9.out"` | pass exit=0 | sha256:d0154f29c60c | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c3f8cd4786d7 |
| 10 | `test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && d=$(mktemp -d "${TMPDIR:-/tmp}/sg49-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/49 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | pass exit=0 | sha256:3899841902ad | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c3f8cd4786d7 |
Verification-Attestation: medici-finance/assay#9710 run=db43c6684cd7dda5511ee8a8d2f1428fa8a4e2d09cb71ce525e40bfbed1ab177 source=c3f8cd4786d7979f691fabf70c72cfa617fdaff2 brief=docs/streams/statusgen/brief-49-run-scoped-flip-reader.md model=claude-opus-5-6 tier=strong

### Verification, 2026-12-23, at merged source c3f8cd4786d7979f691fabf70c72cfa617fdaff2

Verifier: claude-opus-5-6 at strong tier, admitted by deskdispatch --check-verifier (run db43c6684cd7dda5511ee8a8d2f1428fa8a4e2d09cb71ce525e40bfbed1ab177, attestation record medici-finance/assay#9710). This entry replaces the 2026-12-18 one because the reader changed after it: PR #9656 (merge commit 295b3916e4fad3972a0e555c2c44451b859539e2, issue #9653) closed a gap in how the flip reads a row's Result cell. That merge and the delivery, PR #8979 (merge commit 0ff7235b71923c06f13ec45ca98eebd14cd7675d, first parent 7c931a651060349f33baab342723744c531a4018), are both ancestors of the source. The Verify table is the one delivered, the brief is version 1, and every result here comes from this pass's own runs.

Rows 1 to 7 (check:ci) ran in the rule-45 container bracket on the pinned verify-runner v1.0.107 image (sha256:46d119ca0f89a0a8d7e39dece9d9221432c951f4313608a2b64781fcbd356c68), network none, home mounted read-only, with `--rows 1,2,3,4,5,6,7`; the bracket digest reports verdict=match. Rows 8 to 10 (check) ran on the darwin host, before the bracket opened, with `--rows 8,9,10 --fail-first --delivering-commit 0ff7235b71923c06f13ec45ca98eebd14cd7675d --timeout 30m`. Every risk answer is no and no row is tagged risk-bearing, so the tool made no base run and the Base cells say so. Row 9 read a full-history checkout. Row 10's two delivery values were supplied by verifyrun itself from `--delivering-commit`, which sets the delivery commit and its first parent; nothing was exported by hand. Row 8's output digest is that of `Totals: 18 caught, 0 NOT CAUGHT, 0 could-not-mutate.` followed by `caught 18`: the five Task 5 mutants and those #9656 added.

Beyond the ten rows, a temporary test in a throwaway copy of the tree called the reader the way the flip does, on the four row layouts the reader document describes by width (execution witness row, row as wide as its header, wider row, narrower row), and the same test ran at the first parent of the #9656 merge (cc345ba71ed76b6525c2b95000b475626451c18f):

- Control: a plain pass flips in an execution witness row, in a row as wide as its header and in a wider row that is not a witness row. A row narrower than its header refuses whatever it says, as documented.
- A Result cell that opens with one of the three hold words and then carries pass text refuses on all four layouts. One that opens with an unknown word refuses in an execution witness row, the kind of row that carries the credit.
- Writer direction: rows rendered by verifyrun's own writer, for its host, unshare and container lanes, with and without a Base column, all flip.
- What changed: at that parent, the same hold-word and unknown-word cells were admitted in execution witness rows, and hold words in some wider rows. At this source they refuse, and the writer's rows flip at both.

These statements cover the layouts and words named here; the full matrix is in the verifier's report to the desk.

Four mutations of the reader that the committed mutation file does not name were applied one at a time in the same throwaway copy: ignore a witness row the reader cannot place, drop `blocked` from the hold words, let an unknown leading word through, and take the row key from the first cell always. The tests were green without them and caught all four. TestFlipCorpusRefuse caught each one; two were caught by it alone.

RISK-VALUE: DERIVED — witnessCellResult = 2 @ statusgen/verifyrun.go:386, read by the flip at statusgen/flipreader.go:286 — the third cell is the one the writer fills with the result and the one the witness check credits, so the hold check and the credit now read the same cell, as DR-statusgen-49 D2 A requires.
RISK-VALUE: DERIVED — flipResultTokens @ statusgen/flipreader.go:121 — six decided words and three hold words, exactly the two lists in DR-statusgen-49 D2 A; a word outside the map is not known.
RISK-VALUE: DERIVED — runnerDescForms `<model>, <tier> tier` @ statusgen/flipreader.go:58, tiers from validExecTier = {"any": true, "strong": true} @ statusgen/brieffile.go:326 — the closed table holds the four forms DR-statusgen-49 D1 A accepts, and the tier words are the brief's exec-tier vocabulary.
RISK-VALUE: DERIVED — flipRowKeyCols = {"#": true, "item": true, "row": true} @ statusgen/flipreader.go:97 — the row-key columns DR-statusgen-49 D2 A names, and no others.
Lower-ranked, reversible, not derived further: runnerModelSlug = `[a-z0-9][a-z0-9.-]*` @ statusgen/flipreader.go:49 (a descriptive model name, never an identity) and the mutation suite `-timeout 300s` @ statusgen/flipreader-mutations.json:2 (an operational limit).

Correction, 2026-12-24, to row 10 of this run. The witness row above is unchanged and records what the runner saw: exit 0. The first text of this entry counted that as a pass without comparing the printed summary with Expect. The same command, run again on 2026-12-24 with the same delivery (0ff7235b71923c06f13ec45ca98eebd14cd7675d) and base (7c931a651060349f33baab342723744c531a4018), printed `summary: 5 corroborated, 0 disproved, 4 unchecked, 0 brief(s) claiming nothing` and exited 0. The checker states that unchecked entries are not passes. Expect allows two of them, the out-of-scope entries. The other two are paths routed to this brief that the delivery diff does not touch, so Expect is not met as written and row 10 is graded fail:

- `statusgen/heldscope.go`: the flip stopped using the whole-entry rules because `flipHeldRefusal` in `statusgen/verifyissues.go` now calls `flipRunHeldRefusal`. The rules stay for close-verify, so this file needed no edit.
- `statusgen/briefinfo.go`: `brief --check-verified` reaches the reader through `checkSelectedClosure` in `statusgen/selectedclosure.go`, which the delivery changed. Row 4 (`TestCheckVerifiedAgrees`) tests that agreement and passes.

Neither path shows a defect in the delivered code. The cause is the check definition: the row's exit code cannot show this, and its Expect does not name the two untouched paths. The repair and the fresh run it needs are tracked on medici-finance/assay#9745.

This brief is `gate: human`. Sign-off of the grammar, the run boundary and the ordering rule stays with the driver, and it is not ready to be asked for until row 10 is repaired and run again.

**VERIFY: FAIL** — 9/10 rows pass (rows 1-7 container bracket, rows 8-9 host); row 10 fails on its check definition, medici-finance/assay#9745

## Review
Gate: human (set by hand; all four risk answers are no, and the gate is raised because this is the anti-self-certification control). The reviewer checks the corpus against the issues in `issues:` and the admitted Runner forms against the writers. The human signs off the grammar, the run boundary and the ordering rule.
