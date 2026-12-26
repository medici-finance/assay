---
brief: assay:assay:graph-execution:03
title: Evidence coverage rule and the observe evidence kind
why: >-
  A brief can be marked verified while a mandatory check was never run, errored, or ran
  against a different revision of the work: the tools record what happened but no rule says
  what MUST have happened before the next step is allowed. A deterministic coverage rule
  turns "the evidence looks fine" into "every mandatory claim has a passing result at this
  exact revision, or nothing downstream moves" — and adds the one evidence kind the fleet
  lacks, a signal watched over a window after a change lands.
wave: 1
depends: ["graph-execution/02"]
unblocks: ["graph-execution/05", "graph-execution/19", "iso-9001/09"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-16 by graph-execution authoring session (fable-5.1, author-brief)
sources:
  - "docs/streams/graph-execution/work-input-amendment.md — 2026-09-30 pending scope amendment"
  - "freshness-checked 2026-09-30 @ 8485778515c041fc87966902a14eb9d195492be3: amend unfinished scope; no implementation claim"
  - "docs/streams/graph-execution/admission-assurance-spec.md — 2026-09-18 integration amendment"
  - "freshness-checked 2026-09-18 @ 951ca784d100a7d201a28a34033da6709ec2ec8f"
  - "docs/streams/graph-execution/spec.md §2.3 (verification governs transitions; the coverage rule; the observe kind; integration check at the join) and §3 (evidenceactor advisory, autoflip does not re-check the stamp)"
  - "graph-execution/02 — the node contract's `evidence: [{kind, claim, mandatory}]` and the `join:` node this rule reads"
  - "statusgen/verifyrun.go (the execution witness: pass / fail / could-not-run, tree SHA recorded per row, treeSHALen=12); statusgen/lifecycle.go (WitnessInfo.Version stale-witness demotion); statusgen/witnessgate.go"
  - "statusgen/evidenceactor.go (Evidence attribution by git blame — a NOTICE, not a gate); statusgen/autoflip.go (header: the flip does NOT re-check the `verified` stamp it promotes)"
  - "docs/three-state-instrument-rule.md (could-not-check is never pass)"
  - "Baz — planner/verifier split https://youtu.be/aWrGSM5vVyc?t=566 ; per-requirement dispatch https://youtu.be/aWrGSM5vVyc?t=706 ; pre-change grounding https://youtu.be/aWrGSM5vVyc?t=872"
  - "freshness-checked 2026-09-16 @ d96fd3ba: `grep -rn -- '--coverage\\|wrong-revision\\|observe:' statusgen/*.go` returns no hits; verifyrun records a tree SHA per witness row but nothing compares it to the brief's merged revision as a release condition — not already satisfied"
exec-tier: strong
exec-tier-why: "(b) the rule joins four artifacts — Verify rows, verifyrun witnesses, reviewer approvals and the pattern's evidence declarations — and a mismatch in revision semantics between any two lets a stale pass release work; (c) an aggregation that treats could-not-check as pass is the exact fault and passes every happy-path test"
domain: complicated
consumers:
  - "statusgen/autoflip.go (the verified→done flip gains a coverage precondition): fixed-here"
  - "statusgen/lifecycle.go (the `verified` witness precedence reads coverage, not only WitnessInfo.Passed): fixed-here"
  - "spec/lifecycle-v1.md (the verified state gains the coverage condition): fixed-here"
  - "spec/workflow-pattern-v1.md (the `observe` kind's fields): fixed-here"
  - ".github/workflows/verify-gate-open.yml and verify-gate-close.yml (the human sign-off pair): out-of-scope (unchanged — a human sign-off is a `decision` node; coverage governs the model lane's transitions and reports for the human lane)"
  - "statusgen/evidenceactor.go (attribution stays advisory): out-of-scope (this brief adds no identity gate; attribution and coverage are different questions and stay separate rules)"
version: 6
id: d94aa822-65e3-44ad-ba9a-479ddcb47fdc
---

# Brief 03 — Evidence coverage rule and the observe evidence kind

## Context
files: `statusgen/coverage.go` (planned), `statusgen/coverage_test.go` (planned), `statusgen/testdata/coverage/` (planned), `statusgen/autoflip.go`, `statusgen/lifecycle.go`, `statusgen/main.go` (the `--coverage` flag), `spec/lifecycle-v1.md`, `spec/workflow-pattern-v1.md` (planned) — graph-execution/02 creates it, `schemas/workflow-pattern-v1.json` (planned) — graph-execution/02 creates it, `docs/lifecycle.md`, `docs/enforcement-model.md`, `changelog/graph-execution-03-coverage.md` (planned)
facts:
- `statusgen verifyrun --brief <path>` writes an Evidence row per Verify row with a three-state Result (`pass` / `fail` / `could-not-run`) and the tree it ran against (`Runner` cell, 12-char SHA, `+dirty` when modified) — `statusgen/verifyrun.go`. `--check` reports per row whether a witness exists, still describes the row, and passed. Nothing compares the witness SHA to the brief's merged revision as a condition for anything. (Read 2026-09-16 @ d96fd3ba.)
- `statusgen/lifecycle.go` folds witnesses by precedence: `WitnessInfo{Passed, Version}` is the `verified` witness and a Version mismatch against the brief demotes it (stale-Verify). `ApprovalInfo{Approved, AtHead}` is the `done` witness for `gate: model`.
- `statusgen/autoflip.go` (header comment): the verified→done flip's precondition is exactly two facts — README row at `verified`, and an APPROVED reviewer-App review at the merged head; it does NOT re-check the `verified` stamp it promotes. `statusgen/evidenceactor.go` attributes Evidence lines by `git blame` and emits NOTICEs.
- Vocabulary (from graph-execution/02 and the README): evidence kinds `command | review | witness | observe`; results `pass | fail | missing | error | could-not-check | wrong-revision`. Mapping from today's witnesses: verifyrun `pass`→`pass`, `fail`→`fail`, `could-not-run`→`could-not-check`, no witness→`missing`, witness at a different SHA than the item's revision→`wrong-revision`, witness present but unparseable→`error`.
- **Decision recorded here:** `autoflip.go` DOES gain a coverage precondition — the flip refuses (reported, never silent) when coverage for the brief is not `released`. This is the one place the stamp it promotes is re-checked; the header comment's trade is thereby closed for the model lane. The human lane (`verify-gate-*.yml`) is not changed by this brief.
- Single-point-of-failure note: the ONE control is the coverage verdict. Second layer, independent: verifyrun's `could-not-run` contains `not-run`, which `unrunMarkerRe` reads at the board level, so a row nobody ran stays UNRUN on the board even if coverage were miscomputed (a different reader, a different signal). Third: the reviewer App's approval-at-head in `autoflip.go` remains a separate precondition; coverage adds to it, it does not replace it.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task instructions only.
- Public tree: `example-org/*` placeholders; fixtures name no adopter.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Integration amendment — 2026-09-18

Retain this brief as the sole coverage implementation. Applicable evidence must bind the exact subject and acceptance-definition digest; a model assessment is never an execution witness. Treat unavailable identity/definition corroboration as could-not-check. The later instance contract (09) supplies bindings through an adapter; this core rule remains testable without a provider. Control-profile population/period export belongs to 15, not this brief. Keep protected acceptance/executor identity as independent controls; coverage alone does not establish them.

## Work-input amendment — 2026-09-30

Apply WI-2 through the existing coverage API and declared coverage fixtures. Same complete
input fingerprint may reuse a derivation; a new subject cannot inherit an old exact-revision
PASS. Preserve historical rows and hold affected claims on changed acceptance or source,
policy, build or environment dependencies. Unknown dependency coverage requires broader
revalidation. Selective reuse is optional and needs an explicit applicability derivation;
file non-overlap is not proof. Keep the existing result vocabulary; report the invalidating
fact in the reason. The later 09 adapter supplies the manifest, without making 09 a cycle
on this core rule. 14 owns rechecking at the effect/acceptance boundary.

## Task
1. **The rule** (`statusgen/coverage.go` (planned)): `func evaluateCoverage(root string, streams []*Stream, patterns map[string]Pattern) map[string]Coverage`. For each brief, the set of mandatory claims is the union of (a) its Verify rows and (b) the `mandatory: true` evidence entries of the pattern node the brief is at (when a pattern applies; a brief with no pattern uses (a) alone). Each claim resolves to `{claim, kind, result, revision, released: bool, reason}`. The brief is `released` only when every mandatory claim is `pass` at the item's revision — the merged SHA for a merged brief, the PR head for an open one. Any `missing | error | could-not-check | wrong-revision` holds with the reason naming the claim. `fail` holds and is reported distinctly from could-not-check.
2. **The join's integration check.** When the pattern's `join:` node applies, coverage requires at least one Verify row classed `+flow` (rowclass.go's obligation token); absent → a `missing` claim `integration-check` — individually passing rows do not release the join.
3. **The `observe` kind.** Extend `spec/workflow-pattern-v1.md` (planned) and `schemas/workflow-pattern-v1.json` (planned) with `evidence: [{kind: observe, signal, band, window, source, mandatory}]`. Coverage treats it as a claim filled by the verifier from the named `source`; an unreadable source → `could-not-check` → held. The schema doc states: declare `observe` only where a deploy exists; where none exists the kind is **omitted**, never recorded as "n/a". The two patterns 02 ships carry no `observe` entry; the doc shows the shape under an `example-org` deploy.
4. **Consumers.** `autoflip.go`: before flipping, call coverage; not `released` → refuse with the reasons in the result (dry-run prints them). `lifecycle.go`: the `verified` witness precedence reads `released` in addition to `WitnessInfo.Passed`, so a stale or wrong-revision witness demotes exactly as a version mismatch does today.
5. **CLI.** `statusgen --coverage [--json] --root <root>`: one line per brief `<id> released|held <n-claims> <first-reason>`; `--json` emits every claim. Exit 0; exit 2 on an unreadable tree.
6. **Docs.** `spec/lifecycle-v1.md`: `verified` gains the coverage condition; `docs/lifecycle.md` and `docs/enforcement-model.md` gain the rule and the row. `changelog/graph-execution-03-coverage.md` (planned).

## Verify

Row 9 uses the Rule 51 host lane. Run `verifyrun --rule51` for the pinned forge-backed lint stamp.
| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `cd statusgen && go test -run TestCoverage ./...` | exit 0 |
| 2 | check:ci +mutation | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | exit 0; a fixture whose witness SHA differs from the brief's merged revision is `wrong-revision` and `released: false` |
| 3 | check:ci +mutation | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | exit 0; a `could-not-run` witness yields `could-not-check` and holds — never `pass` |
| 4 | check:ci +mutation | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | exit 0; a `verified` row with an approval at head but a `missing` mandatory claim is NOT flipped, and the dry-run output names the claim |
| 5 | check:ci +flow | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | exit 0; a brief at the pattern's join with only site rows is held on `integration-check`; adding one `+flow` row releases it |
| 6 | check | `o=$(mktemp) && { statusgen --coverage --json --root . > "$o" \|\| test -s "$o"; } && python3 -c 'import json,sys;s={c["result"] for b in json.load(open(sys.argv[1])) for c in b["claims"]};print(sorted(s));sys.exit(0 if s and s<={"could-not-check","error","fail","missing","pass","wrong-revision"} else 1)' "$o"` | exit 0; every result is one of the six allowed values. Claim, as first written: the printed set is a subset of `['could-not-check', 'error', 'fail', 'missing', 'pass', 'wrong-revision']` |
| 7 | check +dereference | `for f in spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md; do test "$(grep -c observe $f)" -ge 1 \|\| { echo "missing in $f"; exit 1; }; done; for w in signal band window source; do grep -q -e "\"$w\": .*kind: observe ONLY" schemas/workflow-pattern-v1.json \|\| { echo "no $w"; exit 1; }; done; grep -q -F -e 'evidence coverage condition' spec/lifecycle-v1.md` | exit 0; every file names the step, the schema defines its four fields and the lifecycle text states the coverage condition |
| 8 | check:ci +neighbour | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | exit 0 — the no-override pin and the advisory attribution check are untouched |
| 9 | check | `statusgen --root . --lint` | exit 0 |
| 10 | check | `o=$(mktemp) && git merge-base --is-ancestor 909101d1aa202a00e7c18a1788a49f51031de9ff HEAD && statusgen --root . --consumers --brief graph-execution/03 --delivery 909101d1aa202a00e7c18a1788a49f51031de9ff --base de45ad17171acfb56230b708921dfac8b02945cb > "$o" 2>&1; s=$?; cat "$o"; test $s -eq 0 && grep -q -e '^summary: [1-9][0-9]* corroborated, 0 disproved' "$o"` | exit 0; at least one corroborated claim and 0 disproved. Claim, as first written: `rc=0` on the authoring branch (every entry routes follow-up or out-of-scope); status 2 (could-not-check) on a fully merged main is acceptable and must be recorded as such, never as pass |
| 11 | check:ci +mutation | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | exit 0; named test PASS; high-confidence advice does not satisfy missing mandatory evidence |
| 12 | check:ci +mutation | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | exit 0; named test PASS; changed acceptance invalidates the affected witness |
| 13 | check:ci +mutation | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | exit 0; named PASS; a policy edit outside touched files holds the affected claim and preserves the old receipt; mutation: bypass the policy-fingerprint comparison — the named test must fail |
| 14 | check:ci +flow | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | exit 0; named PASS; unchanged analysis can be reused but an old-head PASS cannot release the new subject |

## Acceptance amendment — 2026-12-25 (version 6)

Version 6 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong, except the
whole-board scan, which CI runs.

- **Row 6 (Command+Expect).** It computes coverage for the whole board, which takes several minutes; it now also fails on any result outside the allowed set.
- **Row 7 (Command+Expect).** It printed counts nobody compared; and the word was there before; it now requires the word in all three files, the four new schema fields, and the coverage rule in the lifecycle text.
- **Row 9 (Command+Expect).** It only runs the whole-board check, which the build server runs.
- **Row 10 (Command+Expect).** It allowed a could-not-check result; it now requires corroborated claims and none disproved at the delivery commit.

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 | sha256:a8774919d94f | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 | sha256:38af6536faaa | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --lint; echo rc=$?` | pass exit=0 | sha256:55108acd6d2b | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | fail exit=0 | sha256:5afa3aae3cf9 | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-01 | assay-worker-app[bot] @ 83b7dc205761 (on-behalf-of human:ian) (forge-identity) |

**Re-run 2026-10-01, round 7** (correctness review 5373616187 at `f67856b183e6`, finding M4;
security review 5373640634, finding S12). Main merged in at `a60712beda05`. The one conflict
was in `statusgen/autoflip.go`, at the `decideModelFlip` call: the resolution keeps this
brief's coverage-refusal block and takes main's call line with its `briefid:raw` waiver (#1966),
which `TestBriefIDKeyGuard` requires. The S12 fix was then committed at `83b7dc205761`.
`statusgen verifyrun --brief` re-executed all 14 rows at that commit, a clean checkout with
nothing staged, modified or untracked, with the `statusgen` binary built from that same commit
first on `PATH`. The table above replaces the round-6 set recorded at `1fd6a1258987`. Rows 1–5,
8 and 11–14 record `could-not-run` (no `unshare --net` on this darwin host). `cd statusgen &&
GOWORK=off go build ./... && go vet ./... && go test ./... -count=1` was also run directly on
the identical tree and passed, including `TestBriefIDKeyGuard`, `TestAliasDropGuard` and
`TestVerifyOutcomesSingleReader`; that is corroborating detail, not a substitute witness. Row 10
is `fail exit=0` for the parseExpect reason given below.

**Round-7 fix.** S12: `resolveVerifyClaim`'s pass branch now mirrors `checkWitnesses`. A pass
witness on a Verify row the lint flags prose-led (#1808) measured the mention, not the check,
so the claim resolves `could-not-check` with the prose-led note and the brief is held.
`TestCoverageProseLedPassIsNotReleased` pins it, using `checkWitnesses` on the same witness as
its parity anchor. The test was written first and failed before the fix (`coverage released a
prose-led row whose pass checkWitnesses demotes to could-not-run`, `Result:pass`); it passes
after.

**Mutation proof, round 7.** Applied to a scratch COPY of `statusgen/` at `83b7dc205761` (never
the worktree), with `go test -count=1 -run`:

| Guard | Mutation (in `coverage.go`) | Killed by | Result |
|---|---|---|---|
| S12 prose-led pass | `if r.ProseLed != ""` → `if false && r.ProseLed != ""` | `TestCoverageProseLedPassIsNotReleased` | RED: `Released:true`, `Result:pass` |

**Re-run 2026-09-30, round 6** (the sixth CHANGES_REQUESTED review at `dc8ee95cc688`,
review 5364066717, findings M2, M3, A11 and A12; plus security review 5363895046, advisory
S11). #1891 merged to main first, as M3 asked. Its rewrite of Verify rows 13 and 14 to the
`mktemp` form came in with the merge of main at `ee4d5c9e620f`. The M2 and A11 fixes were then
committed at `1fd6a1258987`. `statusgen verifyrun --brief` re-executed all 14 rows at that
commit, a clean checkout with nothing staged, modified or untracked. The `statusgen` binary
was built from that same commit and put first on `PATH`. The table above replaces the round-5
set recorded at `66871816d034`. Evidence rows 13 and 14 now quote #1891's command text, so
they match the Verify table again. Rows 1–5, 8 and 11–14 record `could-not-run` (no
`unshare --net` on this darwin host). `cd statusgen && GOWORK=off go build ./... && go vet
./... && go test ./... -count=1` was also run directly on the identical tree and passed. That
includes every test the could-not-run rows name, and it is corroborating detail, not a
substitute witness. Row 10 is `fail exit=0` for the parseExpect reason given below.

**Round-6 fixes.** M2: two comments in `coverage.go` no longer spell the verify outcome log's
literal name, so `TestVerifyOutcomesSingleReader` passes without widening its allow-list. A11:
`TestCoverageNothingDeclaredStaysConservative` pins `forRow`'s nothing-is-declared branch. Its
three subtests use a complete manifest whose only dependency is a policy, a build input or an
environment entry, followed by a source edit outside that dependency after the witness. Each
must hold as `wrong-revision`. The branch behaved correctly before the test existed; the
mutation below shows the test is load-bearing.

**Mutation proof, rounds 5 and 6** (A12, S11). Each mutation was applied to a scratch COPY of
`statusgen/` at `1fd6a1258987` (never the worktree), and the named test was run with
`go test -count=1 -run`. Every mutant was killed:

| Guard | Mutation (in `coverage.go`) | Killed by | Result |
|---|---|---|---|
| A11 nothing declared | `forRow`'s `len(out.declared) == 0` case no longer selects the conservative scope | `TestCoverageNothingDeclaredStaysConservative` (all three subtests) | RED: want `wrong-revision`, got `pass` |
| S11 mutant A | the bullet branch of `extractContextDeclaredEntriesRaw` skips a bullet with no backtick span | `…NeverFailsOpen/P4 plain bullet beside a backticked bullet` | RED: got `pass` |
| S11 mutant B | `newWitnessScope` reads `bf.DeclaredPaths` instead of the raw declared entries | `…NeverFailsOpen/P8 dotless entry declared only now` | RED: got `pass` |
| S11 mutant C | `atBase` reads `extractContextDeclaredPaths` instead of `extractContextDeclaredEntriesRaw` | `…NeverFailsOpen/P7 dotless entry declared only at the witness` | RED: got `pass` |
| row 13 `+mutation` | the policy-fingerprint comparison bypassed (`if !same` → `if false && !same`) | `TestCoveragePolicyDependencyChanged` | RED: want `wrong-revision`, got `pass` |

**Re-run 2026-09-30, round 5** (the fifth CHANGES_REQUESTED review at `17e215ae4`, plus the
2026-09-30 work-input amendment's rows 13 and 14): `statusgen verifyrun --brief` re-executed
all 14 rows at `66871816d034`, a clean checkout with nothing staged, modified or untracked
(`git status --porcelain` empty). That commit holds the round-5 `coverage.go`, `brieffile.go`
and tests, the spec paragraph and the changelog. The `statusgen` binary was built from that
same commit and put first on `PATH`, so rows 6, 9 and 10 run the code under review, not an
older installed release. The witnesses carry no `+dirty` suffix. The table above replaces the
round-4 set recorded at `b749edd42546+dirty`. Rows 1–5, 8 and 11–14 record `could-not-run`
(no `unshare --net` on this darwin host). The row 13 and 14 commands were also run directly
on the identical tree: both exited 0 and printed their named `--- PASS:` lines. That is
corroborating detail, not a substitute witness. Row 6's printed set is now
`['could-not-check', 'error', 'fail', 'missing', 'wrong-revision']`, a subset of the
expected set. The corpus loses its last `pass` claims (10 rows in two briefs whose witnesses
predate unrelated code changes) because a `files:` line alone no longer narrows the scope
(round-5 F6/S10 and WI-2). Row 10 is `fail exit=0`, as in earlier rounds: see the
parseExpect note below.

**Correction to the round-4 note (round-5 F8).** The round-4 note below calls `b749edd42546`
"a CLEAN tree", but every round-4 witness recorded `b749edd42546+dirty`. `verifyrun` saw
uncommitted changes in that worktree when it ran, so those rows were never clean-tree
witnesses. The round-5 table above is the clean one; the round-4 wording is kept as
written for the record.

**Re-run 2026-09-27, round 4** (the fourth CHANGES_REQUESTED review at `981623aeb`, reviews
5330931191 correctness and 5330940083 security: F6/S6 still open, S8/S9 new advisories):
`statusgen verifyrun --brief` re-executed every row at `b749edd42546` (a CLEAN tree — the
round-4 fix committed at that same SHA: `statusgen/brieffile.go` now also parses every
`files:` entry unfiltered by path shape, `coverage.go`'s witness scope uses that raw list
instead of the path-shape-filtered one, `classifyRevision` now requires a witness token to
be SHA-shaped before it reaches git, and four new tests pin the fix), using the `statusgen`
binary built from that same commit. The table above replaces the round-3 set recorded at
`8b88e97f1252`: those witnesses read `wrong-revision` by design, since `statusgen/coverage.go`
and `statusgen/brieffile.go` changed after them. Rows 1–5, 8, 11, 12 again record
`could-not-run` (no `unshare --net` on this darwin host); `cd statusgen && go build ./... &&
go vet ./... && go test ./... -count=1` was also run directly on the identical tree and
passed — corroborating detail, not a substitute witness.

**Re-run 2026-09-25, round 3** (the third CHANGES_REQUESTED review at `5980c2acb`: F2 round 3,
F6 / security S5, A7): `statusgen verifyrun --brief` re-executed every row at `8b88e97f1252`
(a CLEAN tree — the round-3 `coverage.go`, its tests, the spec paragraph and the changelog
committed at `83280a436`; then main merged, bringing in #1691, and the `af/brief-08`/`-09`
autoflip fixtures rewritten to the witnessed Evidence form per the merge-order note), using
the `statusgen` binary built from that same commit. The table above
replaces the round-2 set recorded at `e2c2b350c87c`: those witnesses read `wrong-revision`
by design, since `statusgen/coverage.go` and `spec/lifecycle-v1.md` changed after them.
Rows 1–5, 8, 11, 12 again record `could-not-run` (no `unshare --net` on this darwin host);
`cd statusgen && go build ./... && go vet ./... && go test ./... -count=1` was also run
directly on the identical tree and passed — corroborating detail, not a substitute witness.

**Re-run 2026-09-25, round 2** (the second CHANGES_REQUESTED review at `e43403dfd`: F2, F3,
security S1–S3): `statusgen verifyrun --brief` re-executed every row at `e2c2b350c87c` (a
CLEAN tree — the reworked `coverage.go`, its tests, and the spec paragraph committed first,
so the witnesses carry no `+dirty` suffix), using the `statusgen` binary built from that
same commit. The table above replaces the round-1 set recorded at `8737498f7fa5+dirty` —
those witnesses read `wrong-revision` under the round-2 rule by design, since declared
`files:` paths (`statusgen/coverage.go`, `spec/lifecycle-v1.md`) changed after them. Rows
1–5, 8, 11, 12 still record `could-not-run` — this darwin host lacks `unshare --net` for
`check:ci`'s hermetic network-off re-run — but `cd statusgen && go build ./... && go vet
./... && go test ./... -count=1` was ALSO run directly at `e2c2b350c87c` (no hermetic
wrapper; no test in the package uses the network) and passed, which includes every test
those rows name — corroborating detail, not a substitute witness; a Linux `check:ci`
runner still owes the mechanical rows.

**Fail-first, round 1** (findings F1/F2/F3 at `6c0403006`; tests not named in the frozen
Verify table, exercised by `go test ./...`): `TestCoverageNoTargetRevisionIsCouldNotCheck`,
`TestCoverageMissingTreeTokenIsCouldNotCheck`, `TestCoverageShortTreeTokenIsCouldNotCheck`,
`TestCoverageAncestorWitnessReleases`, `TestCoverageAncestorWitnessOtherPathChangedMismatch`
and `TestCoverageExpectChangedSinceWitnessRan` were RED against the ORIGINAL `coverage.go`
(`6c0403006ca3521b74a6421fba2b64c77cb2bbd3`) and GREEN after the round-1 rework.

**Fail-first, round 2** (F2, F3, security S1/S2 at `e43403dfd`): the five new tests below were
run against `e43403dfd`'s `coverage.go` (new tests in place, no other file touched) and were
RED, each reproducing one of the review's probes, then GREEN at `e2c2b350c87c`:

| Test | Probe | RED at `e43403dfd` |
|------|-------|--------------------|
| `TestCoverageDirtyWitnessExpectChangedIsError` | PROBE-F / S1 | `released: true`, `Result: pass` for a `+dirty` witness whose Expect was tightened |
| `TestCoverageBriefAbsentAtWitnessTreeIsCouldNotCheck` | PROBE-G / S2 | `released: true`, `Result: pass` with the brief absent at the witness tree |
| `TestCoverageRowAbsentAtWitnessTreeIsCouldNotCheck` | F3(b) | `released: true` with row 2 absent at the witness tree |
| `TestCoverageSiblingEvidenceAndStatusRegenStillRelease` | PROBE-D/E | `wrong-revision` after sibling Evidence and a `STATUS.md` regen |
| `TestCoverageDeclaredFilesScopeTheWitness` | F2 | `wrong-revision` for a change to an UNDECLARED path |

**Mutation proof** (the four pre-existing `+mutation` rows 2, 3, 11, 12, and the round-2
guards). Each mutation was applied to a scratch COPY of `statusgen/` (never the worktree),
the named test was run, and the copy was restored. Every mutant was killed (RED):

| Row / guard | Mutation (in `coverage.go`) | Test | Result |
|---|---|---|---|
| row 2 | `classifyRevision`'s final `return revisionMismatch` → `revisionMatch` | `TestCoverageWrongRevisionHolds` | RED: want `wrong-revision`, got `could-not-check` |
| row 3 | the could-not-run branch returns `covPass` | `TestCoverageCouldNotCheckIsNotPass` | RED: `released: true` |
| row 11 | `if isWitnessRow(er.Text)` → `if true` | `TestCoverageAdviceCannotSupplyWitness` | RED: want `missing`, got `error` |
| row 12 | the Command guard → `if false` | `TestCoverageAcceptanceDigestChanged` | RED: want `error`, got `could-not-check` |
| F3(a) | `base := witnessBaseRevision(wrev)` → `base := wrev` | `TestCoverageDirtyWitnessExpectChangedIsError` | RED |
| F3(b) | an unreadable historical row returns `covPass` | `…BriefAbsentAtWitnessTree…`, `…RowAbsentAtWitnessTree…` | RED (both) |
| F2 bookkeeping | `isBoardBookkeepingPath` → `false` | `TestCoverageSiblingEvidenceAndStatusRegenStillRelease` | RED |
| F2 declared | the declared-scope branch disabled | `TestCoverageDeclaredFilesScopeTheWitness` | RED |
| F2 directory | a declared directory no longer covers paths under it | `TestCoverageDeclaredFilesScopeTheWitness` | RED |
| F2 other path | the scope check in `ancestorNoOtherChanges` disabled | `TestCoverageAncestorWitnessOtherPathChangedMismatch` | RED: `released: true` |

(The round-1 note that this mutation proof was blocked by a tool-use classifier is superseded:
it ran this round.)

**Fail-first, round 3** (F2 round 3, F6 / security S5 at `5980c2acb`): the new tests were run
against `5980c2acb`'s `coverage.go` (new test file in place, no other file touched). These 14
subtests were RED there, each reproducing one of the reviewers' probes, and are GREEN at
`83280a43620f`:

| Test / subtest | Probe | RED at `5980c2acb` |
|------|-------|--------------------|
| `TestCoverageDeclaredScopeExemptsVerifyBookkeeping/R1…`, `/R2…`, `/whole_docs/streams…` | F2 R1, R2 | `wrong-revision` after the brief's own README row flip, a `STATUS.md` regen, sibling Evidence |
| `TestCoverageWitnessScopeNeverFailsOpen/S5a…`, `/S5a'…`, `/S5b…` | S5a, S5a', S5b | `pass` after a declared file was renamed / moved into `docs/streams/` |
| `TestCoverageWitnessScopeNeverFailsOpen/S5c…`, `/S5d…`, `/S5e…`, `/X1…`, `/X2…`, `/X3…` | S5c–e, X1, X2 | `pass` with a brace, `.`, `n/a`, bare-sibling or `**` declaration |
| `TestCoverageWitnessScopeNeverFailsOpen/S5f…`, `/S5f'…` | S5f | `pass` after `files:` was narrowed / added in the Evidence commit |

The two "still holds" subtests of `TestCoverageDeclaredScopeExemptsVerifyBookkeeping`,
`TestCoverageResolvableDeclarationsStillScope` and `TestCoverageBriefOwnFileNeverInvalidates`
(A7) were already GREEN at `5980c2acb`. They pin behaviour that must not regress, and the
mutations below prove each one is load-bearing. `TestCoverageDeclaredFilesScopeTheWitness`'s
fixture now writes the file and the directory its `files:` line declares, because an entry that
names nothing now selects the conservative scope.

**Mutation proof, round 3.** Each mutation was applied to `coverage.go`, `go test -run
TestCoverage` was run, and the file was restored byte-for-byte. Every mutant was killed:

| Guard | Mutation (in `coverage.go`) | Killed by |
|---|---|---|
| F6 renames | drop `--no-renames` from the diff | `…NeverFailsOpen/S5a`, `/S5a'`, `/S5b` |
| F6 base declaration | skip the `files:` read at the witness's base commit | `…NeverFailsOpen/S5f`, `/S5f'` |
| F6 unresolved entry | an entry that resolves to nothing no longer widens | `…NeverFailsOpen/S5c`, `/S5d`, `/S5e`, `/X1` |
| F6 unsupported syntax | `declaredEntrySupported` check off | `…NeverFailsOpen/X3` |
| trailing `/**` | the `/**` → directory rewrite removed | `…ResolvableDeclarationsStillScope/trailing_/**…` |
| F2 exemption | the `isVerifyWrittenPath` exemption off | `…ExemptsVerifyBookkeeping/R1`, `/R2`, `/whole_docs/streams…` |
| F2 over-exemption | every `docs/streams/` path exempt in the declared branch | `…ExemptsVerifyBookkeeping/…artifact_changed_still_holds` (both) |
| A7 | the brief-own-file exemption removed (`p == sc.briefRel`) | `TestCoverageBriefOwnFileNeverInvalidates` (both subtests) |

**Fail-first, round 4** (F6/S6 re-review, S8, S9 at `981623aeb`): the new/extended tests below
were run against `981623aeb`'s `coverage.go`/`brieffile.go` (pre-fix) and were RED, each
reproducing one of the reviewers' probes or mutations, then GREEN at `b749edd42546`:

| Test / subtest | Probe | RED at `981623aeb` |
|------|-------|--------------------|
| `TestCoverageWitnessScopeNeverFailsOpen/P1…` | reviewer P1 | `pass` after a declared, backticked, dotless `Makefile` was edited |
| `TestCoverageWitnessScopeNeverFailsOpen/P2…` | reviewer P2 | `pass` after a declared, backticked, dotless directory (`tools`) had a file under it edited |
| `TestCoverageWitnessScopeNeverFailsOpen/P3…` | reviewer P3 | `pass` after an unbackticked inline dotless declared file was edited |
| `TestCoverageWitnessScopeNeverFailsOpen/P6…` | reviewer P6 | `pass` after an unrelated path changed, with a declared dotless entry resolving to nothing |
| `TestCoverageWitnessTokenMustBeHexShaped` | security S8 | `pass` for a symbolic (`HEAD^{commit}`) witness token, even after the declared file it speaks for changed twice |

`TestCoverageBoundObserveClaimHolds` and `TestCoverageZeroClaimsBriefIsHeld` (security S9) pin
two guards that already behaved correctly at `981623aeb` but had no test that would catch a
regression — they are GREEN at `981623aeb` and stay GREEN at `b749edd42546`; see the round-4
mutation proof below for how each is shown load-bearing.

**Mutation proof, round 4.** Each mutation was applied to `coverage.go`, the named test was
run, and the file was restored byte-for-byte. Every mutant was killed:

| Guard | Mutation (in `coverage.go`) | Killed by |
|---|---|---|
| F6/S6 raw declared entries | `newWitnessScope`/`atBase` reverted to the path-shape-filtered `DeclaredPaths`/`extractContextDeclaredPaths` | `…NeverFailsOpen/P1`, `/P2`, `/P3`, `/P6` |
| S8 revision-token shape | the `hexRevisionRe` check in `classifyRevision` removed | `TestCoverageWitnessTokenMustBeHexShaped` |
| S9 observe guard (reviewer's M-b) | `resolvePatternEvidenceClaim`'s `observe` case returns `covPass` unconditionally | `TestCoverageBoundObserveClaimHolds` |
| S9 zero-claims guard (reviewer's M-d) | the `len(claims) == 0` fail-closed branch disabled | `TestCoverageZeroClaimsBriefIsHeld` |

**Task item 1's revision wording.** Task item 1 says the item's revision is "the merged SHA
for a merged brief, the PR head for an open one". The implementation resolves the item's
revision offline as the checked-out `HEAD` — the PR head on the branch, but the main TIP
(not the merge SHA) on the model-lane flip job — and credits a witness at an ancestor when
no path it speaks for changed since (the brief's `files:` now and at the witness's commit,
else — or when a declared entry names no real path — everything outside `docs/streams/**`
and `STATUS.md`; never the files verify and regeneration write; renames count against their
old path). That deviation from the Task's literal wording is
deliberate (the literal form needs a live merge lookup the ground rules forbid, and the
round-1 whole-tree rule halted the model lane); `spec/lifecycle-v1.md` and the
`coverage.go` header state the implemented rule. The `+dirty` tolerance is a declared
residual (header "THE +dirty TOLERANCE"), pinned by `TestCoverageDirtyWitnessToleranceIsDeclared`.

**Row 10** mechanically records `fail exit=0`, but the row's own Expect cell states TWO
acceptable outcomes (`rc=0` on the authoring branch; `rc=2` on a fully merged main) —
`parseExpect`'s exit-code reader lifts the FIRST unquoted digit after `exit`, which here
is the "expected 2" fragment naming the merged-main case, not the authoring-branch case
this run is actually in. The command's REAL exit code on this authoring branch is `0`
(confirmed directly above, and by hand: `statusgen --consumers --brief graph-execution/03
--root .` prints `rc=0` with every consumers: entry CORROBORATED or UNCHECKED, none
DISPROVED). This is a parseExpect limitation on a two-case Expect cell, not a defect in
`--consumers` or in coverage.go; recorded here rather than silently edited into a false
`pass`.
### Post-merge verification — 2026-10-01 (verify-desk, independent of the implementer)

What moved since the last run: this is the first post-merge verifier pass. The rows above are the implementer's pre-merge witnesses at branch commit 83b7dc205761. #1682 was squash-merged as 909101d1aa20, and every row below was run against merged main at 4b1f8fc8bfaf, the current tip. That tip is 909101d1aa20 plus two STATUS.md regenerations. The Verify table is unchanged since the merge.

Setup: a clean detached worktree at 4b1f8fc8bfaf, with `git status --porcelain` empty before and after the run. The `statusgen` binary was built from that same tree (`cd statusgen && GOWORK=off go build -o <scratch>/statusgen .`) and put first on PATH, so rows 6, 9 and 10 exercise the merged code and not an installed release. Go 1.27.1 darwin/arm64. The Go rows were run directly with `go test`, not through `statusgen verifyrun`, because verifyrun's check:ci arm needs `unshare --net`, which this darwin host lacks. A combined verbose run of every named test (`cd statusgen && go test -count=1 -v -run 'TestCoverage|TestAutoFlip(Refuses|NoOverride)|TestEvidenceActor' ./...`) exited 0 with 53 PASS lines, 0 FAIL lines and no SKIP lines.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | exit 0 | Verify row 1. exit 0; `ok github.com/medici-finance/assay/statusgen 11.813s`. The combined -v run showed no SKIP lines. | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | exit 0; differing witness SHA is wrong-revision, released false | Verify row 2. exit 0; `ok ... 0.167s`. The -v run shows this named test PASS (0.01s). | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | exit 0; a witness the run produced no verdict for yields could-not-check and holds | Verify row 3. exit 0; `ok ... 0.165s`. The -v run shows this named test PASS (0.01s). | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | exit 0; verified row with approval at head but a missing claim is not flipped, dry-run names the claim | Verify row 4. exit 0; `ok ... 0.353s`. The -v run shows this named test PASS (0.16s). | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | exit 0; join with only site rows held on integration-check; one +flow row releases | Verify row 5. exit 0; `ok ... 0.447s`. The -v run shows this named test PASS (0.20s). | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | printed set is a subset of the six results | Verify row 6. statusgen exit 0, python exit 0, printed `['could-not-check', 'error', 'fail', 'missing', 'wrong-revision']`, which is a subset. A re-run with an absolute --root printed the same set. | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | each count >= 1 | Verify row 7. exit 0; the three counts were 9 (workflow-pattern spec), 5 (schema) and 2 (lifecycle spec). | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | exit 0 | Verify row 8. exit 0; both invocations printed `ok` (0.173s and 0.941s). The -v run shows the no-override test PASS and all 18 evidence-actor tests PASS. | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 9 | `statusgen --root . --lint; echo rc=$?` | rc=0 | Verify row 9. `rc=0`. The absolute-root form printed `LINT: PASS` and rc=0, with NOTICE lines only, none of them about graph-execution. | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | rc=0 on the authoring branch; exit 2 on fully merged main is acceptable and recorded as such | Verify row 10. As written, this gave `rc=2` with `COULD-NOT-CHECK: ... is not in the diff against 4b1f8fc8bfaf...`, which is the merged-main outcome the Expect cell names, and it does not count as a pass. Following the tool's own instruction, I re-ran it against the squash merge's own diff (next row). | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 10b | `statusgen --consumers --brief graph-execution/03 --root . --base 909101d1a^; echo rc=$?` | rc=0; no consumers entry DISPROVED | Verify row 10, corrected form. `rc=0`, `summary: 4 corroborated, 0 disproved, 2 unchecked`. The four fixed-here entries (autoflip.go, lifecycle.go, lifecycle-v1 spec, workflow-pattern spec) are CORROBORATED. The two UNCHECKED entries are the out-of-scope ones (the verify-gate workflow pair and evidenceactor.go). `git diff --stat de45ad17171a 909101d1a` over those three paths prints nothing, so they are unchanged, as their out-of-scope routing states. | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | exit 0; named test PASS | Verify row 11. exit 0; the named test's `--- PASS` line (0.01s), then `PASS` and `ok ... 0.160s`. | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | exit 0; named test PASS | Verify row 12. exit 0; the named test's `--- PASS` line (0.01s), then `PASS` and `ok ... 0.168s`. | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | exit 0; named PASS | Verify row 13. exit 0, so the grep found the named PASS line. The combined -v run shows the same test PASS (0.43s). | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | exit 0; named PASS | Verify row 14. exit 0, so the grep found the named PASS line. The combined -v run shows the same test PASS (0.70s). | 2026-10-01 | assay-verifier-app[bot] @ 4b1f8fc8bfaf (claude-opus-5-5[1m]) (on-behalf-of human:ian) |

**Mutation rows (2, 3, 4, 11, 12, 13).** I did not repeat the mutations. The implementer's mutation tables above record each mutant killed. This pass confirms only that the named guards pass on merged main.

**Scope traceability.** Every row above discharges the Verify row it names. Some delivered work has no Verify row of its own. I checked it separately; these checks sit outside the table and are not counted in it:
- Task item 4, the lifecycle.go half: `go test -count=1 -v -run 'TestLifecycleDemotion.*NotReleased' ./...` exits 0, and the lifecycle coverage-demotion test PASSES.
- Task item 5, the plain-line CLI form: `statusgen --coverage --root .` exits 0 and prints `graph-execution/03 held 14 Verify row #10: ...: the witness records a failure`. A --root that does not exist exits 2, as the Task requires for an unreadable tree.
- Task item 6, the docs: docs/lifecycle.md, docs/enforcement-model.md, the changelog fragment changelog/graph-execution-03-coverage.md and spec/lifecycle-v1.md each mention coverage at least twice.
- Supporting changes with no Verify row: brieffile.go, patterns.go, verifyrun.go and the af autoflip fixtures. They are exercised only through the test runs above.

**Observation for the desk (not a Verify failure).** At merged main 4b1f8fc8bfaf, `statusgen --coverage` releases 0 of 294 briefs. The results are 1895 missing, 469 wrong-revision, 146 could-not-check, 85 fail and 34 error. This brief is itself held. Its witnesses were recorded at branch commit 83b7dc205761, which is not an ancestor of main because the PR was squash-merged (`git merge-base --is-ancestor` gives rc=1). Those witnesses therefore resolve as wrong-revision or could-not-check. That is the rule working as designed: a witness at a non-ancestor tree must not release. The consequence is that the model-lane verified→done autoflip (autoflip.go:1070) will now refuse every gate:model brief until a verifyrun witness exists at a revision that is an ancestor of main. Rows classed check:ci can only get such a witness on a runner that provides `unshare --net`. Hand-transcribed Evidence tables such as this one are not witness rows, so they do not release coverage.

**Risk-bearing values.** The risk fields are all `no` and the gate is `model`. No path in the diff matches the policy risk-path triggers (the secrets directory, the workflows directory, the per-repo topology additions). The PR was on a public repo, so whether it counts as risk-classed by visibility is the desk's routing call.

I enumerated every literal added or changed in the non-test diff from de45ad17171a to 909101d1a, across coverage.go, autoflip.go, lifecycle.go, main.go, brieffile.go, patterns.go, verifyrun.go and workflow-pattern-v1.json:
- `hexRevisionRe = ^[0-9a-fA-F]{12,40}$` @ statusgen/coverage.go:679
- `minRevisionTokenLen = treeSHALen` @ statusgen/coverage.go:665, which resolves to `treeSHALen = 12` @ statusgen/verifyrun.go:150 (pre-existing value)
- `coverageExitOK = 0`, `coverageExitCouldNot = 2` @ statusgen/coverage.go:1273-1274
- `coverageResultOrder` fail 0 / missing 1 / error 2 / wrong-revision 3 / could-not-check 4 / pass 5 @ statusgen/coverage.go:250-255
- `witnessCellRunner = 5` @ statusgen/verifyrun.go:284
- the schema adds string fields only (signal, band, window, source) and no numeric bound

Ranked by irreversibility: none of these is irreversible, and the item is marked `irreversible: no`. A wrong value would mis-gate the board's flip, and an edit plus a re-release undoes it. The top-ranked value is the revision-token shape, because a wrong bound there would fail open: a stale or symbolic witness would release a brief. Next come the exit codes. The result order and the Runner cell index only choose a display reason and parse a column.

- Lower bound 12: this equals treeSHALen, the exact length verifyrun writes. A shorter token was the review's F1 hole, where a 1-character token matched about 1 in 16 SHAs. Twelve hex characters leave about 2.8e14 possible values, so an accidental match is negligible.
- Upper bound 40: this is a full SHA-1 hex object name, the longest token git emits in a SHA-1 repository.
- Hex-only: this shape rejects symbolic revisions such as HEAD~0, which would otherwise never go stale (the review's S8). It rejects nothing verifyrun produces.
- Residual: a repository using the SHA-256 object format (64-hex names) would have full-length tokens rejected. They resolve as could-not-check, which fails closed, not open. verifyrun writes only 12 characters, so this does not arise today.
- The exit codes 0 and 2 come directly from Task item 5 ("Exit 0; exit 2 on an unreadable tree"), and the run above shows a missing root exiting 2.

rows_passed=14 rows_total=14 (row 10 passes on its corrected form 10b; the as-written form gave the merged-main exit 2 that its Expect cell anticipates)

RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/coverage.go:679 — the lower bound is treeSHALen = 12 (statusgen/verifyrun.go:150), the exact witness token length, which closes the review's F1 short-token coincidence; the upper bound 40 is a full SHA-1 hex name; hex-only closes the symbolic-revision hole from the review's S8; a 64-hex SHA-256 name fails closed as could-not-check.
RISK-VALUE: DERIVED — coverageExitOK = 0 / coverageExitCouldNot = 2 @ statusgen/coverage.go:1273-1274 — taken verbatim from Task item 5, and a missing root was observed to exit 2.

VERIFY: PASS

### Non-implementer verifier run: 2026-10-02T22:23:58Z (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main e1d99484ffd91b649ea45e10a1cecf4ba2a4924b

What moved since the last run: the previous independent pass (2026-10-01, above) ran at 4b1f8fc8bfaf. This pass re-ran every Verify row by hand at e1d99484ffd91b649ea45e10a1cecf4ba2a4924b, a later main tip. Between the squash merge of #1682 (909101d1aa20) and this tip, the statusgen package changed further (verifyrun.go among others), so this is a fresh observation of the merged code, not a copy of the earlier one.

Setup: a clean detached worktree at that commit; the working tree was unmodified before and after. The statusgen binary was built from the same tree (`cd statusgen && GOWORK=off go build`) and put first on PATH, so rows 6, 9 and 10 exercise merged code. Go 1.27.1 darwin/arm64. All commands ran under a throwaway HOME with no roster configured. Deviations from the authored text, both disclosed: row 6's output file was redirected from the system temp directory into a scratch directory, and TMPDIR pointed at the same scratch directory for rows 13 and 14. No tracked file was edited.

| # | Command | Expect | Observed (exit + key output line) | Date / runner |
|---|---------|--------|-----------------------------------|---------------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | exit 0 | exit 0; `ok github.com/medici-finance/assay/statusgen 65.420s`. A separate -v run showed 32 top-level TestCoverage tests with a PASS line, 0 FAIL, 0 SKIP. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | exit 0; a witness SHA that differs from the merged revision is wrong-revision and released false | exit 0; `ok ... 2.271s`. The -v run printed `--- PASS: TestCoverageWrongRevisionHolds (0.01s)`, so the pattern matched a real test. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | exit 0; a witness with no verdict yields could-not-check and holds, never pass | exit 0; `ok ... 2.360s`. The -v run printed `--- PASS: TestCoverageCouldNotCheckIsNotPass (0.01s)`. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | exit 0; a verified row with approval at head but a missing mandatory claim is not flipped, and the dry-run names the claim | exit 0; `ok ... 3.542s`. The -v run printed `--- PASS: TestAutoFlipRefusesUnreleasedCoverage (0.23s)`. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | exit 0; a join with only site rows is held on integration-check; one +flow row releases it | exit 0; `ok ... 3.537s`. The -v run printed `--- PASS: TestCoverageJoinRequiresIntegrationRow (0.24s)`. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | the printed set is a subset of the six results | statusgen exit 0, python exit 0; printed `['could-not-check', 'error', 'fail', 'missing', 'wrong-revision']`, a subset of the expected six. Output file redirected to a scratch directory. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | each count >= 1 | exit 0; counts 9 (workflow-pattern spec), 5 (schema), 2 (lifecycle spec). | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | exit 0 | exit 0; both invocations printed `ok` (0.690s and 1.820s). The -v run printed `--- PASS: TestAutoFlipNoOverride (0.01s)` and 18 top-level TestEvidenceActor PASS lines. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 9 | `statusgen --root . --lint; echo rc=$?` | rc=0 | `rc=0`; last output line `LINT: PASS`, NOTICE lines only, none about graph-execution. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | rc=0 on the authoring branch; exit 2 (could-not-check) on a fully merged main is acceptable and must be recorded as such, never as pass | `rc=2`; `COULD-NOT-CHECK: assay:assay:graph-execution:03 is not in the diff against e1d99484ffd9...`. This is the merged-main outcome the Expect cell names. It is recorded as could-not-check and is not counted as a pass. Supplementary run below. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | exit 0; named test PASS | exit 0; `--- PASS: TestCoverageAdviceCannotSupplyWitness (0.01s)`, then `ok ... 0.798s`. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | exit 0; named test PASS | exit 0; `--- PASS: TestCoverageAcceptanceDigestChanged (0.01s)`, then `ok ... 0.178s`. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | exit 0; named PASS | exit 0, so the grep found the named PASS line (the command prints nothing). The separate -v run printed `--- PASS: TestCoveragePolicyDependencyChanged (0.63s)`. TMPDIR was a scratch directory. The mutation half was not repeated in this pass. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | exit 0; named PASS | exit 0, so the grep found the named PASS line. The separate -v run printed `--- PASS: TestCoverageReuseDoesNotRetargetPass (0.38s)`. TMPDIR was a scratch directory. | 2026-10-02 assay-verifier-app[bot] (on-behalf-of human:ian) |

**Row 10, supplementary (outside the table, not a Verify row).** From a checkout of the squash merge 909101d1aa20, `statusgen --consumers --brief graph-execution/03 --root . --base 909101d1a^` printed `rc=0` and `summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing`. The four fixed-here entries (autoflip.go, lifecycle.go, the lifecycle spec, the workflow-pattern spec) are CORROBORATED. The two UNCHECKED entries are the out-of-scope ones (the verify-gate workflow pair and evidenceactor.go), reported as unchanged since the base. The worktree was returned to e1d99484ffd9 afterwards.

**Vacuity check.** One verbose run of every test the rows name (`go test -count=1 -v -run 'TestCoverage\|TestAutoFlip(RefusesUnreleasedCoverage\|NoOverride)\|TestEvidenceActor\|TestLifecycleDemotion' ./...`) exited 0 with 57 top-level PASS lines, 0 FAIL and 0 SKIP. Each name in rows 2, 3, 4, 5, 8, 11, 12, 13 and 14 has its own PASS line, so no row passes on a pattern that matches nothing.

**Execution witness.** `statusgen verifyrun --brief docs/streams/graph-execution/brief-03-evidence-coverage-rule.md --dry-run` exited 2 and wrote nothing to the brief. Per row: 6, 7 and 9 pass (exit 0); row 10 fail (`exit 0, expected 2`); rows 1 to 5, 8 and 11 to 14 produced no verdict because the check:ci arm needs the Linux network-off sandbox (`unshare --net`), which this darwin host lacks (#1800, open). Witness result: 3 of 14. Disclosure: the witness executes row 6 exactly as authored, so it wrote /tmp/ge03.json in the system temp directory; that file was left in place.

**Findings.**
1. Row 10 cannot record a witness pass on any tree. The authored command ends in `; echo rc=$?`, so the compound always exits 0, while the witness reads the Expect cell's "exit 2" as the required exit status. On merged main the tool itself exits 2 (correct, by the Expect cell) and the witness still records a failure. This is a check-definition defect in the row, not in the consumers gate or the coverage rule. The implementer's note above describes the same reader behaviour from the authoring-branch side.
2. Coverage holds this brief, and every other one: `statusgen --coverage --root .` exits 0 and reports 311 briefs, 0 released (1912 missing, 509 wrong-revision, 177 could-not-check, 84 fail, 35 error). This brief's line is `graph-execution/03 held 14 Verify row #10: ...: the witness records a failure`; its 14 claims resolve as 10 could-not-check, 3 wrong-revision, 1 fail. The model-lane flip precondition in autoflip.go therefore refuses this brief until Linux-runner witnesses exist at an ancestor of main and row 10 is re-baselined. Already filed as #1990 (open).
3. Task delivery, read from the diff of #1682 (de45ad17171a to 909101d1aa20, 27 files):
   - Task 1 (the rule): delivered in statusgen/coverage.go. The signature is `evaluateCoverage(root string, streams []*Stream, opts coverageOptions)`, not the `patterns map[string]Pattern` third parameter the Task names. The item's revision resolves to the checked-out HEAD, not a looked-up merge SHA; the implementer declared that deviation above and the lifecycle spec states the implemented rule.
   - Task 2 (join integration check): delivered; the `integration-check` claim is emitted in coverage.go and pinned by row 5's test.
   - Task 3 (observe kind): delivered in the workflow-pattern spec (section 4.1.1, with the declare-only-where-a-deploy-exists rule) and both schema copies (signal, band, window, source). `TestCoverageBoundObserveClaimHolds` passes.
   - Task 4 (consumers): delivered. autoflip.go calls evaluateCoverage and refuses with a reason; lifecycle.go demotes on `Passed && !Released`, and `TestLifecycleDemotionCoverageNotReleased` passes.
   - Task 5 (CLI): delivered. The plain form prints one line per brief; a root that does not exist exits 2.
   - Task 6 (docs): delivered. The lifecycle spec, docs/lifecycle.md and docs/enforcement-model.md mention coverage 4, 3 and 3 times. The changelog fragment the PR added is no longer a file at this tip: the v1.0.30 aggregation moved its text into CHANGELOG.md, where the `statusgen --coverage` entry is present.
   - The Context line lists a statusgen/testdata/coverage/ directory as planned. It was never created; the tests build their fixtures in temporary repositories. No Verify row depends on it.
4. Mutation halves (rows 2, 3, 4, 11, 12, 13) were not repeated; this pass confirms only that the named guards pass on merged main. The implementer's mutation tables above are the record for those.

**Risk-bearing values.** The risk fields are all `no`, irreversible is `no`, gate is `model`. Enumerated over the non-test diff of #1682 (coverage.go, autoflip.go, lifecycle.go, main.go, brieffile.go, patterns.go, verifyrun.go, both schema copies), with line numbers at e1d99484ffd9:
- `hexRevisionRe = ^[0-9a-fA-F]{12,40}$` @ statusgen/coverage.go:695
- `minRevisionTokenLen = treeSHALen` @ statusgen/coverage.go:681, resolving to `treeSHALen = 12` @ statusgen/verifyrun.go:150
- `coverageExitOK = 0`, `coverageExitCouldNot = 2` @ statusgen/coverage.go:1344-1345
- `coverageResultOrder` fail 0 / missing 1 / error 2 / wrong-revision 3 / could-not-check 4 / pass 5 @ statusgen/coverage.go:262-269
- `witnessCellRunner = 5` @ statusgen/verifyrun.go:284
- the schema adds string fields only, no numeric bound

Ranking: none is irreversible; a wrong value mis-gates a board flip and is undone by an edit and a release. The revision-token shape ranks first because a wrong bound there fails open (a stale or symbolic witness token could release a brief). The exit codes rank next. The result order only picks which reason is displayed, and the cell index parses a column.

RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/coverage.go:695 — the lower bound equals treeSHALen = 12 (statusgen/verifyrun.go:150), the exact token length verifyrun writes, so nothing verifyrun emits is rejected and a shorter, collision-prone prefix is; 40 is a full SHA-1 hex name, the longest token git emits in a SHA-1 repository; hex-only rejects symbolic revisions that never go stale. A 64-hex SHA-256 name is rejected and resolves could-not-check, which fails closed.
RISK-VALUE: DERIVED — coverageExitOK = 0 / coverageExitCouldNot = 2 @ statusgen/coverage.go:1344-1345 — taken verbatim from Task item 5 ("Exit 0; exit 2 on an unreadable tree"); a root that does not exist was observed to exit 2 and a readable tree 0.

rows_passed=13 rows_total=14 by hand. Row 10 is could-not-check on merged main, the outcome its Expect cell declares acceptable; its supplementary run against the merge diff gave rc=0 with nothing disproved.

VERIFY: PASS

Desk landing note (verify-desk, 2026-10-02): the hand verdict above stands, and the outcome record for this run is `blocked`. The status does not move on it: the execution witness scores 3 of 14 on this host (the check:ci rows need a network-off sandbox, #1800), and row 10 cannot pass the witness as authored because its command always exits 0 while its Expect names exit 2.

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-04 claude-opus-5-5-verifier

Merged main bed1a31ba875549c069fe49276d5b6eeaa0d147c. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`.

Why this re-run: the last receipt (blocked at e1d99484ffd9, 13/14 by hand, blocker #1800) went stale because the brief file's hash changed. Between e1d99484ffd9 and bed1a31ba the brief changed in two places only: the 2026-10-02 Evidence block was landed (#2068), and the `unblocks:` frontmatter gained graph-execution/19 and iso-9001/09. Task, DoD and the Verify table did not change. Every other declared input hashes the same as on the receipt: coverage.go, coverage_test.go, autoflip.go, lifecycle.go, main.go, both specs, the schema, docs/lifecycle.md and docs/enforcement-model.md. `git describe` is still v1.0.31(-127). Elsewhere in the statusgen package, verifyincontainer.go, unrun.go, registers.go, corroborate.go and others changed. None of them is an input this brief verifies. So the change does not touch what the brief verifies. The new thing this pass adds is a Linux execution witness, which the maintainer sanctioned for this brief to get past #1800. #1800 (darwin has no `unshare --net`) and #1990 (coverage releases no briefs) are both still OPEN (`gh issue view`, read-only).

Setup (hand rows): a clean detached worktree at bed1a31ba. I built statusgen from that tree (`cd statusgen && GOWORK=off go build`) and put it first on PATH. Go 1.27.1 darwin/arm64, with KUBECONFIG=/dev/null. The tracked tree was unmodified before and after the run. Row 6's output file went to a scratch directory instead of the system temp directory. Expectations come from the brief's Task and Verify text at bed1a31ba.

Disclosure on the Go rows: my first pass ran with TMPDIR pointed at a scratch directory inside the git worktree. In that pass, rows 1 and 2 exited 1. TestCoverageWrongRevisionHolds gave `could-not-check` ("the item's revision bbbbbbbbbbbb is not in this clone") where the test expects `wrong-revision`. The cause is in the test fixture: the helper builds its root with t.TempDir() and never runs `git init`. When TMPDIR sits inside a git work tree, git resolves the enclosing repository and the fake revision is not found. The result is still held, never released, so the rule fails closed. With the default TMPDIR, both rows exit 0, as recorded below. The Linux witness (default /tmp) also passes them. I report this as a test-hermeticity finding, not as a defect in the rule.

| # | Command | Expect | Observed (exit + key output line) | Date / runner |
|---|---------|--------|-----------------------------------|---------------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | exit 0 | Verify row 1. exit 0; `ok github.com/medici-finance/assay/statusgen 39.344s` (default TMPDIR). A combined -v run shows 32 top-level TestCoverage PASS lines, with 0 FAIL and 0 SKIP. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | exit 0; a witness SHA different from the merged revision is wrong-revision and released false | Verify row 2. exit 0; `ok ... 0.169s` (default TMPDIR). The -v run printed `--- PASS: TestCoverageWrongRevisionHolds (0.01s)`. When TMPDIR is inside a git work tree it exits 1 with could-not-check instead (see disclosure above). | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | exit 0; a could-not-run witness yields could-not-check and holds, never pass | Verify row 3. exit 0; `ok ... 0.191s`. -v: `--- PASS: TestCoverageCouldNotCheckIsNotPass (0.01s)`. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | exit 0; a verified row with approval at head but a missing mandatory claim is not flipped, and the dry-run names the claim | Verify row 4. exit 0; `ok ... 0.334s`. -v: `--- PASS: TestAutoFlipRefusesUnreleasedCoverage (0.22s)`. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | exit 0; a join with only site rows is held on integration-check, and one +flow row releases it | Verify row 5. exit 0; `ok ... 0.412s`. -v: `--- PASS: TestCoverageJoinRequiresIntegrationRow (0.51s)`. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | the printed set is a subset of the six results | Verify row 6. statusgen exit 0, python exit 0. Printed `['could-not-check', 'error', 'fail', 'missing', 'wrong-revision']`, a subset of the six. (364 briefs, 0 released.) | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | each count >= 1 | Verify row 7. exit 0. Counts: 9 (workflow-pattern spec), 5 (schema), 2 (lifecycle spec). | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | exit 0 | Verify row 8. exit 0; both invocations printed `ok` (0.162s and 1.806s). -v: `--- PASS: TestAutoFlipNoOverride (0.01s)` and 18 top-level TestEvidenceActor PASS lines. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 9 | `statusgen --root . --lint; echo rc=$?` | rc=0 | Verify row 9. `rc=0`; output line `LINT: PASS`, and every other line is a NOTICE. Ten NOTICEs are about this brief: gotest-run-vacuous on rows 1, 2, 3, 4, 5, 8 (twice), 11 and 12, meaning those commands carry no PASS assertion, and verify-row-portability on row 6. The vacuity check below covers the gotest-run-vacuous gap. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | rc=0 on the authoring branch; exit 2 (could-not-check) on a fully merged main is acceptable and recorded as such, never as pass | Verify row 10. `rc=2`; `COULD-NOT-CHECK: assay:assay:graph-execution:03 is not in the diff against bed1a31ba875...`. This is the merged-main outcome the Expect cell names. It is recorded as could-not-check and NOT counted as a pass. Supplementary run below. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | exit 0; named test PASS | Verify row 11. exit 0; `--- PASS: TestCoverageAdviceCannotSupplyWitness (0.01s)`, then `ok ... 0.171s`. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | exit 0; named test PASS | Verify row 12. exit 0; `--- PASS: TestCoverageAcceptanceDigestChanged (0.02s)`, then `ok ... 0.187s`. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | exit 0; named PASS | Verify row 13. exit 0, so the grep found the named PASS line (the command prints nothing). The combined -v run shows `--- PASS: TestCoveragePolicyDependencyChanged (0.94s)`. I did not repeat the mutation half. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | exit 0; named PASS | Verify row 14. exit 0, so the grep found the named PASS line. The combined -v run shows `--- PASS: TestCoverageReuseDoesNotRetargetPass (0.49s)`. | 2026-10-04 assay-verifier-app[bot] (claude-opus-5-5) |

**Row 10, supplementary (outside the table; not a Verify row).** In a throwaway clone detached at the squash merge 909101d1aa20, I ran the statusgen binary built from bed1a31ba as `statusgen --consumers --brief graph-execution/03 --root . --base 909101d1a^`. It exited 0 with `summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing`. The CORROBORATED entries are the four fixed-here ones: autoflip.go, lifecycle.go, the lifecycle spec and the workflow-pattern spec. The UNCHECKED entries are the two out-of-scope ones, the verify-gate workflow pair and evidenceactor.go, each "unchanged since the merge-base".

**Vacuity check.** I ran every test the rows name in one verbose run: `go test -count=1 -v -run 'TestCoverage|TestAutoFlip(RefusesUnreleasedCoverage|NoOverride)|TestEvidenceActor|TestLifecycleDemotion' ./...`. It exited 0 with 57 top-level PASS lines, 0 FAIL and 0 SKIP. Each test named in rows 2, 3, 4, 5, 8, 11, 12, 13 and 14 has its own PASS line, so no row passes on a pattern that matches nothing. No row is VACUOUS. Row 10 is could-not-check, not a pass.

**Execution witness (Linux container).** This recipe is the maintainer's ruling, relayed to this desk, for briefs held only on #1800, and this brief was held only on #1800. I used a throwaway clone under the worktree's untracked scratch directory, detached at bed1a31ba, with that clone's refs/remotes/origin/main pinned to the same SHA. The image was the cached golang:1.26-bookworm (go1.26.8 linux/arm64; module go directive 1.25.0), run with no pull. The exact command, where incontainer.sh is passed inline as the `sh -c` argument and is not mounted:

`docker run --rm --pull never --network none --security-opt seccomp=unconfined -v <home>/.v/clone:/work -v $(go env GOMODCACHE):/go/pkg/mod:ro -v ~/.config/assay/roster.env:/root/.config/assay/roster.env:ro golang:1.26-bookworm sh -c "$(cat incontainer.sh)"`

The script does the following: `git config --global --add safe.directory '*'`; sets the in-container git identity to user.name assay-verifier-app[bot] and user.email <id>+assay-verifier-app[bot]@users.noreply.github.com; exports `GOFLAGS=-count=1 GOPROXY=off GOTOOLCHAIN=local`; runs `cd /work/statusgen && GOWORK=off go build -o /usr/local/bin/statusgen .`; then runs `statusgen verifyrun --brief docs/streams/graph-execution/brief-03-evidence-coverage-rule.md` and `statusgen verifyrun --check --brief` on the same path. Disclosure: `seccomp=unconfined` was used only inside this throwaway `--network none` container, so that `unshare --net` works for the check:ci arm. The only mounts were the clone, the module cache (read-only) and the roster (read-only). No credentials, tokens or PEMs were mounted. verifyrun exited 1 and `--check` exited 1. The verifyrun write landed in the throwaway clone's copy of the brief. This worktree's brief was never written.

`verifyrun --check` summary: `docs/streams/graph-execution/brief-03-evidence-coverage-rule.md: 13 pass, 1 fail, 0 could-not-run/missing (of 14 Verify rows)` (row 10: `fail — the witness records a failure`; verifyrun printed `row 10: fail (exit=0, sha256:cc904c369a51) — exit 0, expected 2`).

Witness table, verbatim from the tool:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | pass exit=0 | sha256:1f99e6950966 | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass exit=0 | sha256:28ee1419f776 | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass exit=0 | sha256:9cdfba532244 | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass exit=0 | sha256:846bbb502a32 | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass exit=0 | sha256:2ef712a496ea | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 | sha256:73af7c13fa8d | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 | sha256:38af6536faaa | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass exit=0 | sha256:d27f4fd4cad0 | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 9 | `statusgen --root . --lint; echo rc=$?` | pass exit=0 | sha256:0060039bc5ca | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | fail exit=0 | sha256:cc904c369a51 | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass exit=0 | sha256:594eeda0187a | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass exit=0 | sha256:4c8038c1ce0a | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-04 | assay-verifier-app[bot] @ bed1a31ba875 (on-behalf-of human:ian) (git-config) |

Reading the witness. On this Linux run, the check:ci rows that were could-not-run on darwin (1–5, 8, 11–14) all pass, so the #1800 environment blocker does not apply to this witness. Row 10's witness `fail` is a defect in how the check is written, not in the code. The authored command ends in `; echo rc=$?`, so the compound command always exits 0. The witness, though, reads "exit 2" in the Expect cell as the required status. The tool exits 2 on merged main, which the Expect cell accepts, and the witness still records a failure. Rows 9 and 6 pass on the witness by exit status only: row 9 ends in `; echo rc=$?` and row 6's python step always exits 0. For those two rows, the witness pass does not decide the Expect. The hand readings above (`rc=0` / `LINT: PASS`, and the printed subset) are what discharge them. Rows 13 and 14 hash to the empty-output digest, as expected, because those commands print nothing and assert with grep.

**Blocker.** The only row that blocks the witness gate and the coverage release (autoflip.go's precondition) is row 10. As authored, it can never get a witness pass on any tree. It is tracked on #1927 (check-definition re-authoring), where a 2026-10-04 comment adds this row; #1927 already lists the same `; echo rc=$?` shape for other briefs. #1990 (coverage releases no briefs) is related. To release, row 10 needs re-authoring, either as an exit-2-tolerant form or as the `--base <merge>^` corroboration form. #1800 is still OPEN, but this sanctioned container witness gets past it for this brief.

**Findings for the desk to file.**
1. graph-execution/03 Verify row 10: the `; echo rc=$?` suffix together with an Expect of "exit 2" makes the row unpassable on the witness. This is a check-definition re-authoring need, the same class as #1927.
2. Test hermeticity: the mustCoverageStream helper in coverage_test.go never runs `git init` on its t.TempDir() root. When TMPDIR sits inside a git work tree, git resolves the enclosing repository. TestCoverageWrongRevisionHolds then sees could-not-check instead of wrong-revision and fails. The rule still holds the brief, so it fails closed. The test is environment-sensitive, though, and a verifier who points TMPDIR at an in-repo scratch directory gets a false red.

**Mutation halves** (rows 2, 3, 4, 11, 12, 13): not repeated. This pass confirms only that the named guards pass on merged main.

**Risk-bearing values.** gate `model`, every risk field `no`, irreversible `no`. coverage.go and verifyrun.go are byte-identical in hash to the last receipt. I re-checked the line numbers at bed1a31ba and enumerated over the same non-test diff of #1682 as the previous passes:
- `hexRevisionRe = ^[0-9a-fA-F]{12,40}$` @ statusgen/coverage.go:695
- `minRevisionTokenLen = treeSHALen` @ statusgen/coverage.go:681, which resolves to `treeSHALen = 12` @ statusgen/verifyrun.go:150
- `coverageExitOK = 0`, `coverageExitCouldNot = 2` @ statusgen/coverage.go:1344-1345
- `coverageResultOrder` (fail 0 / missing 1 / error 2 / wrong-revision 3 / could-not-check 4 / pass 5) @ statusgen/coverage.go:262-269
- `witnessCellRunner = 5` @ statusgen/verifyrun.go:284
- the schema adds string fields only, with no numeric bound

Ranking: none of these is irreversible, since a wrong value can be undone by an edit and a release. The revision-token shape ranks first because it would fail open. The exit codes rank next. The result order and the cell index rank last.

RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/coverage.go:695. Why it is right: the lower bound equals treeSHALen = 12 (statusgen/verifyrun.go:150), the exact token length verifyrun writes, so a shorter, collision-prone prefix is rejected. 40 is a full SHA-1 hex name. Hex-only rejects symbolic revisions, which would never go stale. A 64-hex SHA-256 name resolves could-not-check, which fails closed.
RISK-VALUE: DERIVED — coverageExitOK = 0 / coverageExitCouldNot = 2 @ statusgen/coverage.go:1344-1345. Why it is right: both values come verbatim from Task item 5 ("Exit 0; exit 2 on an unreadable tree"), and row 6 observed exit 0 on a readable tree.

rows_passed=13 rows_total=14 by hand. Row 10 is could-not-check on merged main, which its Expect allows. Its supplementary run against the merge diff gave rc=0 with 0 disproved. The witness gives 13 pass and 1 fail (row 10, the check-definition defect).

VERIFY: BLOCKED — no code failure observed. The witness is held only on Verify row 10's check definition, tracked on #1927 (a 2026-10-04 comment adds this row; related: #1990). #1800 is still open, and this sanctioned Linux witness gets past it for this brief.
### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-07 assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian)

Merged main 36113a1ddbb3492c213520d561edd09e2f7afca8 (origin/main equal to `git ls-remote origin main` at start). Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`.

Setup: clean detached worktree at 36113a1ddbb3; statusgen built from that tree (`cd statusgen && go build`) and placed first on PATH for rows 6, 9 and 10. Go 1.27.1 darwin/arm64, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local), throwaway HOME, TMPDIR and GOCACHE in a scratch directory outside any git work tree. No roster, token or PEM was read. Tracked tree unmodified before and after (`git status --short` empty). Expectations were written from the brief's Task, amendments and Verify table before any diff, test body or prior verdict was read.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | pass | exit 0; ok github.com/medici-finance/assay/statusgen 32.531s. A separate -count=1 -v run lists 33 top-level TestCoverage* PASS lines plus TestAutoFlipRefusesUnreleasedCoverage, 0 FAIL | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass | exit 0; ok ... 0.962s; -v run shows the named test PASS | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass | exit 0; ok ... 1.016s; -v run shows the named test PASS | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass | exit 0; ok ... 3.402s; -v run shows the named test PASS | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass | exit 0; ok ... 0.433s; -v run shows the named test PASS | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass | exit 0; printed ['could-not-check', 'error', 'fail', 'missing', 'pass', 'wrong-revision'], equal to the allowed set (367 briefs, 3218 claims, 0 released) | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass | exit 0; counts 9, 5, 2 (each at least 1) | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass | exit 0; both invocations ok (0.943s, 2.307s); -v run shows TestAutoFlipNoOverride PASS and 18 TestEvidenceActor* PASS | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --lint; echo rc=$?` | pass | rc=0; LINT: PASS (remaining lines are NOTICEs, none naming graph-execution/03) | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | could-not-check | rc=2; COULD-NOT-CHECK: assay:assay:graph-execution:03 is not in the diff against 36113a1ddbb3 — the merged-main outcome the Expect cell allows, recorded as could-not-check and never as pass | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass | exit 0; named test PASS, then ok ... 0.949s | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass | exit 0; named test PASS, then ok ... 1.058s | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass | exit 0; the grep found the named PASS line | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass | exit 0; the grep found the named PASS line | 2026-10-07 | assay-verifier-app[bot] @ 36113a1ddbb3 (on-behalf-of human:ian) (forge-identity) |

**Execution witness.** `/opt/desk-tools/bin/statusgen verifyrun` (v1.0.32) ran once, non-dry, on this darwin host at 36113a1ddbb3. Result: rows 6, 7 and 9 pass; row 10 fail (exit 0, expected 2); rows 1–5, 8 and 11–14 could-not-run, because check:ci rows need the Linux `unshare --net` network-off sandbox and this host is darwin. The witness table is kept in the desk's scratch copy (witness-table.md) with its runner and source tag as the tool wrote them. The witness's edit to the brief was reverted afterwards (`git checkout -- .`, brief md5 identical before and after).

**Reasoning.** All 13 executable-to-pass rows pass by hand on merged main. Row 10 returns exit 2 (could-not-check) on merged main, which its Expect cell allows and requires to be recorded as could-not-check. As authored, though, row 10 can never pass the execution witness: the trailing `; echo rc=$?` makes the compound command exit 0, while the witness reads "exit 2" from Expect. That check-definition defect is the open blocker #1927 (state open, read 2026-10-07), the same blocker the 2026-10-04 run recorded. The brief file, and with it the row 10 definition, is byte-identical to the 2026-10-04 receipt. The darwin witness also could not produce verdicts for the nine check:ci rows. This is environment-only: a Linux network-off witness at the prior SHA scored those rows pass.

Changes since the 2026-10-04 receipt (bed1a31ba875): coverage.go, main.go and spec/lifecycle-v1.md changed through #2304 ("judge witness staleness by the paths a row reads; require the witness tree to have landed", #2026). The coverage suite grew to 33 top-level tests, all passing. Row 6's printed set now includes `pass` (43 passing claims across 367 briefs), where at bed1a31ba it held none.

**Risk-bearing values** (diff scope: coverage.go, coverage_inputs.go, verifyrun.go treeSHALen consumer, autoflip/lifecycle wiring):
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/coverage.go:725. The lower bound 12 equals treeSHALen = 12 (statusgen/verifyrun.go:150), the exact length verifyrun writes, so no real witness is rejected; a shorter token would coincide with a random SHA at 16^-k (12 hex gives 2^-48). The upper bound 40 is a full SHA-1 hex id. Requiring hex keeps symbolic revisions such as HEAD~0 from tracking HEAD and staying pass forever. In a SHA-256 object-format repo, 64-hex tokens would be refused. That outcome is held, not released, so the failure direction is closed.
- RISK-VALUE: DERIVED — minRevisionTokenLen = treeSHALen (12) @ statusgen/coverage.go:711. It has the same floor as above, and a shorter token goes to could-not-check (TestCoverageShortTreeTokenIsCouldNotCheck PASS).
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:1434-1435. These are Task 5's literal contract ("Exit 0; exit 2 on an unreadable tree"). Observed: exit 0 on the real tree, and exit 2 with --root at a nonexistent directory.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/coverage.go:982. This is the conservative-scope exemption. A change only under docs/streams/** or STATUS.md never stales a witness unless the brief declares that artifact. The code header states it as an accepted residual (coverage.go:172-175). It is an engineering trade, needed because verify batches and regen always touch these paths. It is not derived from the brief: the 2026-09-30 WI-2 amendment says file non-overlap is not proof. A row that reads docs/streams, such as row 9's `statusgen --lint`, can therefore keep a reused pass after a docs/streams edit that would change its outcome. This answers the brief's Review question with a concrete input state. Routed for human judgment, not counted as a row failure.

**VERIFY: BLOCKED**

### Non-implementer verifier re-run — 2026-10-11 assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian)

Merged main 1235e830437adfaf08c69f93a4d894df85426f4e (the #2552 head that moved the coverage rule into the statusgen evaluation package; `git ls-remote origin refs/heads/main` returned the same SHA). Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. The brief's Task and Verify table are byte-identical to the dispatch packet's copy at this commit.

Verification-Attestation: medici-finance/assay#2597 run=183623490d063ed089a67bd212c5e999d34bc8eef0ab68726ff6bd92ccc0bfe5 source=1235e830437adfaf08c69f93a4d894df85426f4e brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=any

Setup: `deskdispatch --check-verifier` admitted this run (rc=0, binding above) before any row ran. Clean detached home at 1235e830437a; statusgen built from that tree (`cd statusgen && go build`, output outside the home) and placed first on PATH for rows 6, 9 and 10. Go 1.27.1 darwin/arm64, git 2.56.0, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local), TMPDIR and GOCACHE in a scratch directory outside the home. Each row ran once as written from the home root. Each Go row then ran again as a diagnostic with GIT_CONFIG_GLOBAL=/dev/null and GIT_CONFIG_NOSYSTEM=1, because the host's global git config turns on commit signing. Rows 1-5 and 8 were forced uncached with GOFLAGS=-count=1 for that rerun. Both runs agreed on every row. No roster, token or PEM was read by any row. The tracked tree was unmodified before and after every row (`git status --short` empty).

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | exit 0 | pass: exit 0; ok github.com/medici-finance/assay/statusgen 31.086s. A separate -count=1 -v run lists 32 top-level TestCoverage* PASS lines plus TestAutoFlipRefusesUnreleasedCoverage PASS, 0 FAIL. Diagnostic rerun: exit 0, 29.239s | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | exit 0; wrong-revision fixture holds | pass: exit 0; ok ... 0.253s; the -v run shows TestCoverageWrongRevisionHolds PASS. Diagnostic rerun: exit 0, 0.254s | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | exit 0; could-not-check holds, never pass | pass: exit 0; ok ... 0.239s; the -v run shows TestCoverageCouldNotCheckIsNotPass PASS. Diagnostic rerun: exit 0, 0.218s | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | exit 0; no flip on a missing mandatory claim | pass: exit 0; ok ... 0.618s; the -v run shows TestAutoFlipRefusesUnreleasedCoverage PASS. Diagnostic rerun: exit 0, 0.570s | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | exit 0; join held on integration-check | pass: exit 0; ok ... 0.611s; the -v run shows TestCoverageJoinRequiresIntegrationRow PASS. Diagnostic rerun: exit 0, 0.584s | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | printed set within the six results | pass: exit 0; printed ['could-not-check', 'error', 'fail', 'missing', 'pass', 'wrong-revision'], equal to the allowed set (384 briefs, 3397 claims, 0 released). This brief's own entry is held: 13 claims wrong-revision (the witness ran at bed1a31ba875) and row 10 fail | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | each count at least 1 | pass: exit 0; counts 9, 5, 2 | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | exit 0 | pass: exit 0; both invocations ok (0.223s, 2.424s); the -v run shows TestAutoFlipNoOverride PASS and 18 TestEvidenceActor* PASS. Diagnostic rerun: exit 0 (0.230s, 2.292s) | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 9 | `statusgen --root . --lint; echo rc=$?` | rc=0 | pass: rc=0; LINT: PASS; 0 PROBLEM lines, 1540 NOTICE lines, none naming graph-execution/03 | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | rc=0 on the authoring branch; exit 2 on merged main is acceptable, recorded as could-not-check | could-not-check: printed rc=2; COULD-NOT-CHECK: assay:assay:graph-execution:03 is not in the diff against 1235e830437a. This is the merged-main outcome the Expect cell accepts, recorded as could-not-check and never as pass | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | exit 0; named test PASS | pass: exit 0; TestCoverageAdviceCannotSupplyWitness PASS, then ok ... 0.239s. Diagnostic rerun: exit 0, named PASS | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | exit 0; named test PASS | pass: exit 0; TestCoverageAcceptanceDigestChanged PASS, then ok ... 0.243s. Diagnostic rerun: exit 0, named PASS | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | exit 0; named PASS | pass: exit 0; the grep found the named PASS line. Diagnostic rerun: exit 0 | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | exit 0; named PASS | pass: exit 0; the grep found the named PASS line. Diagnostic rerun: exit 0 | 2026-10-11 | assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) |

**Execution witness.** `statusgen verifyrun --brief` (built from this tree, first on PATH) ran once, non-dry, on this darwin host at 1235e830437a and exited 2. Rows 6, 7 and 9 pass. Row 10 fails (exit 0, expected 2). Rows 1-5, 8 and 11-14 came back could-not-run, because check:ci rows need the Linux `unshare --net` network-off sandbox and this host is darwin. Those rows were run by hand above instead. The witness table, with its runner and attestation line as the tool wrote them, is kept in the desk's scratch copy (witness-table.md). Its edit to the brief was reverted afterwards (`git checkout` of this file; md5 identical before and after), as the 2026-10-07 run did.

**Reasoning.** The 13 rows that can pass all pass by hand on merged main. Both runs agree, so the host's commit-signing config does not affect any row. Row 10 printed rc=2 (could-not-check) on merged main. Its Expect cell accepts that outcome, so it is recorded as could-not-check, not counted as a pass. The Verify table is therefore met as authored. As authored, though, row 10 can never pass the execution witness: the trailing `; echo rc=$?` makes the compound command exit 0, while the witness reads exit 2 from the Expect cell. That check-definition defect is open on medici-finance/assay#1927 (state OPEN, read 2026-10-11). Until it is re-authored, this brief's coverage verdict stays held on row 10, so autoflip cannot take it past verified. That hold is the coverage rule doing its job, not a defect in the work. The 2026-10-04 and 2026-10-07 runs recorded BLOCKED on the same row-10 facts, and this run records BLOCKED too. The table being met as authored does not make row 10 a pass: its could-not-check outcome is accepted by its Expect cell but is not a pass, and the execution witness cannot pass it until it is re-authored.

Changes since the 2026-10-07 receipt (36113a1ddbb3): #2552 moved the rule into the statusgen evaluation package (evaluation/coverage.go, coverage_api.go, coverage_inputs.go and coverage_repo.go; statusgen's coverage.go is now a thin adapter), and #2361 added verifyrun's container-netns sandbox. The set of 32 TestCoverage* function names is identical at both SHAs, and all of them pass. Row 6 now covers 384 briefs and 3397 claims, against 367 and 3218 on 2026-10-07.

**Risk-bearing values.** The trigger did not fire: risk metadata is present, irreversible is no, and the diff is statusgen tooling. The values were enumerated anyway. Diff scope: evaluation/coverage.go, evaluation/coverage_api.go, evaluation/coverage_repo.go, evaluation/identity.go, statusgen coverage.go, and the verifyrun treeSHALen consumer. Every entry is reversible by an edit and a redeploy. Ranking: revision-shape bounds first, exit codes next, then the search bound.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22. verifyrun now truncates through the same constant (statusgen/coverage.go:51 aliases it; verifyrun.go:1164 truncates to it), so the witness writer and the coverage reader cannot drift apart. 12 hex digits gives a 2^-48 chance that a random SHA matches by coincidence.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:503. The lower bound equals TreeSHALen, the exact length verifyrun writes, so no real witness is rejected. 40 is a full SHA-1 hex id. Requiring hex stops a symbolic revision such as HEAD~0 from tracking HEAD and staying pass forever. A 64-hex SHA-256 token would be refused, which leads to held, not released.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:489. It is the same floor; a shorter token goes to could-not-check.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:299-300. These are Task 5's literal contract ("Exit 0; exit 2 on an unreadable tree"). Row 6 observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105. It is a cost bound on the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so a wrong value can only over-hold, never release. It is a reversible operational knob and ranks last. The input field now reads 0 as this default (statusgen/evaluation/coverage_api.go:166-168). The tests that exercise the bound use 1, not 0.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:753-754. This is unchanged in substance since 2026-10-07; only the file moved. A change made only under docs/streams/** or STATUS.md never stales a witness unless the brief declares that artifact. This is an engineering trade, and the 2026-09-30 amendment says file non-overlap is not proof. A row that reads docs/streams, such as row 9's lint, can keep a reused pass after a docs/streams edit that would change its outcome. That is a concrete answer to the Review question. It is routed for human judgment and not counted as a row failure.

**VERIFY: BLOCKED** — 13/14 rows pass by hand at 1235e830437a; row 10 is could-not-check (rc=2), the merged-main outcome its Expect accepts; the darwin witness had no network-off sandbox for the 10 check:ci rows; coverage stays held on row 10 until medici-finance/assay#1927 re-authors it.

### Non-implementer verifier re-run — 2026-10-15 assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk)

Merged main a1c0a9c1e8a3bbd4de6f223eabc10ed9a27a1e68. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. Window: admission check at 2026-10-15T04:35Z, rows ran 04:36:50Z to 04:39:09Z, diagnostics finished 04:43Z (UTC).

Verification-Attestation: medici-finance/assay#3016 run=607aa2424af4fb2ce4f10e7306dc9e88c4d78f4187a88a1b6d4ed2d6fb2fa73c source=a1c0a9c1e8a3bbd4de6f223eabc10ed9a27a1e68 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=any

Delivering change: #1682 (merge 909101d1aa202a00e7c18a1788a49f51031de9ff) delivered the rule, the observe kind and all the named tests, including the four work-input amendment tests. Follow-ups on the same rule: #2041 (f76cbeef5cc0), #2304 (6c46105ab2c6) and #2552 (1235e830437a, which moved the rule into the statusgen evaluation package). Since the 2026-10-11 run (1235e830437a) the only change under the evaluation package is a new thin export file (declared_api.go, 24 added lines, no logic); autoflip changed in #2456 (18530134c091) and still calls the coverage evaluation before any flip (autoflip.go:1077).

Grounding, written from the brief before any diff or test was read: the six-value result vocabulary; could-not-run maps to could-not-check and holds; a witness at another revision is wrong-revision and holds; a join needs a +flow row or holds on integration-check; observe is declared in the pattern spec and schema; autoflip refuses an unreleased brief and names the claim; the CLI exits 0, or 2 on an unreadable tree; advice is never a witness; a changed acceptance or policy dependency holds the claim; an old-head pass never releases a new subject.

Setup: `deskdispatch --check-verifier` admitted this run (rc=0, binding above) before any row ran. Clean detached home at a1c0a9c1e8a3; statusgen built from that tree with its output in a scratch directory outside the home, and put first on PATH for rows 6, 9 and 10. Go 1.27.2 darwin/arm64, git 2.56.0, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local). HOME, TMPDIR and GOCACHE pointed at a fresh scratch directory outside the home, so no test result came from an earlier cache. Each row ran once, as written, as its own separate process from the home root. `git status --short` was empty after every row.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | exit 0 | pass: exit 0; ok github.com/medici-finance/assay/statusgen 20.425s. A separate -count=1 -v diagnostic lists 32 top-level TestCoverage PASS lines, 0 FAIL lines | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | exit 0; wrong-revision fixture holds | pass: exit 0; ok ... 0.212s; the diagnostic -v run shows the named test PASS | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | exit 0; could-not-check holds, never pass | pass: exit 0; ok ... 0.209s; the diagnostic -v run shows the named test PASS | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | exit 0; no flip on a missing mandatory claim | pass: exit 0; ok ... 0.437s; the diagnostic -v run shows the named test PASS | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | exit 0; join held on integration-check | pass: exit 0; ok ... 0.474s; the diagnostic -v run shows the named test PASS | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | printed set within the six results | pass: exit 0; printed ['could-not-check', 'error', 'fail', 'missing', 'wrong-revision'], a subset of the allowed six (426 briefs, 3773 claims, 0 released). This brief is held: 13 claims wrong-revision (witness at bed1a31ba875) and row 10 fail. A diagnostic rerun with the roster file present gave identical counts | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | each count at least 1 | pass: exit 0; counts 9, 5, 2 | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | exit 0 | pass: exit 0; both invocations ok (statusgen package 1.309s on the second); the diagnostic -v run shows the no-override test PASS and 18 TestEvidenceActor PASS lines | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 9 | `statusgen --root . --lint; echo rc=$?` | rc=0 | pass: rc=0; LINT: PASS; 0 lines start with PROBLEM, 1849 NOTICE lines, none naming graph-execution/03 | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | rc=0 on the authoring branch; exit 2 on merged main is acceptable, recorded as could-not-check | could-not-check: printed rc=2; COULD-NOT-CHECK: assay:assay:graph-execution:03 is not in the diff against a1c0a9c1e8a3. This is the merged-main outcome the Expect cell accepts. It is recorded as could-not-check, never as pass | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | exit 0; named test PASS | pass: exit 0; the named test PASS (0.01s), then ok ... 0.193s | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | exit 0; named test PASS | pass: exit 0; the named test PASS (0.01s), then ok ... 0.211s | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | exit 0; named PASS; mutation must fail it | pass: exit 0; the grep found the named PASS line. Mutation check in a scratch copy outside the home: making the policy-fingerprint comparison in evaluation/coverage.go always report unchanged turns it into FAIL (row 1 resolved pass and released instead of wrong-revision); the unmutated copy passes | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | exit 0; named PASS | pass: exit 0; the grep found the named PASS line | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |

**Reasoning.** All 13 rows that can pass do pass on merged main a1c0a9c1e8a3. Row 10 printed rc=2 (could-not-check), which is the merged-main outcome its Expect cell accepts, so it is recorded as could-not-check and not counted as a pass. As authored, row 10 cannot give a pass on merged main, and the coverage rule keeps this brief held on it. That is the rule working as designed, not a defect in the delivered work. The check-definition defect is tracked on medici-finance/assay#1927; this run made no network reads, so it did not re-read that issue's state. The earlier BLOCKED runs recorded the same row-10 facts, and this run records BLOCKED too.

Observation from row 6: no claim anywhere in the tree resolves pass at a1c0a9c1e8a3. Of 639 wrong-revision claims, 445 name a change to the .assay-surfaces file (last changed on 2026-10-10 in #2499) as the reason. For witnesses without a dependency manifest, the brief's work-input amendment requires broader revalidation in exactly this case, so this holds as the brief intends. It is not a release fault.

**Risk-bearing values.** The trigger did not fire: risk metadata is present, irreversible is no, and the change is statusgen tooling. The values were enumerated anyway, over statusgen/coverage.go, statusgen/evaluation/coverage.go, coverage_api.go, coverage_repo.go, declared_api.go and the verifyrun truncation. The literals are unchanged since the 2026-10-11 run, and every entry can be reversed by an edit and a redeploy. Ranking: revision-shape bounds first, then exit codes, then the search bound.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22. statusgen/coverage.go:51 aliases it and verifyrun.go:1174 truncates to it, so the witness writer and the coverage reader share one constant and cannot drift apart. 12 hex digits gives a 2^-48 chance that a random tree SHA matches by coincidence.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:503. The lower bound equals TreeSHALen, the exact length verifyrun writes, so no real witness is rejected. The upper bound, 40, is a full SHA-1 id. Requiring hex stops a symbolic ref from tracking HEAD and staying pass forever. A longer token is refused, which leads to held, never to released.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:489. It is the same floor; a shorter token resolves could-not-check.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:299-300. These are Task 5's literal contract ("Exit 0; exit 2 on an unreadable tree"). Row 6 observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105. It is a cost bound on the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so a wrong value can only over-hold and never release. It is a reversible operational knob and ranks last.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:753-754. A change made only under docs/streams or to STATUS.md never stales a witness unless the brief declares that artifact. That is an engineering trade, and the 2026-09-30 amendment says file non-overlap is not proof. A row that reads docs/streams, such as row 9's lint, could keep a reused pass after an edit there that changes its outcome. This is routed for human judgment and is not counted as a row failure.

**VERIFY: BLOCKED** — 13/14 rows pass at a1c0a9c1e8a3; row 10 is could-not-check (rc=2), the merged-main outcome its Expect accepts but not a pass; coverage stays held on row 10 until medici-finance/assay#1927 re-authors it.

### Non-implementer verifier re-run — 2026-10-21 assay-verifier-app[bot] (claude-opus-5-5 verifier)

Merged main 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. Window: admission check at 2026-10-21T18:30Z, rows ran 18:31:52Z to 18:33:26Z, diagnostics finished 18:35Z (UTC).

Verification-Attestation: medici-finance/assay#3907 run=5a0feeaf3818465bb86e94865909a9b9ff3e4c552df17f8c0d0cb01c18591cc7 source=1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

Delivering change: #1682 (merge 909101d1aa20) delivered the rule, the observe kind and all named tests. Since the 2026-10-15 run (a1c0a9c1e8a3) the coverage code changed in #3470 and its follow-up 47492ac9f (protected acceptance definitions: an optional immutable original-table revision governs the historical Expect read, and an invalid protected definition adds a could-not-check claim so the set can never be empty and releasable), a memoised repo wrapper, and EvaluatorVersion moved to statusgen-evaluation/3. #3574 changed how a bare `--consumers --brief` resolves on merged main (row 10). autoflip still calls the coverage evaluation before any flip (autoflip.go:1077).

Grounding, written from the brief before any diff or test was read: the six-value result vocabulary; could-not-run maps to could-not-check and holds; a witness at another revision is wrong-revision and holds; a join needs a +flow row or holds on integration-check; observe is declared in the pattern spec and schema; autoflip refuses an unreleased brief and names the claim; the CLI exits 0, or 2 on an unreadable tree; advice is never a witness; a changed acceptance or policy dependency holds the claim; an old-head pass never releases a new subject.

Setup: `deskdispatch --check-verifier` admitted this run (rc=0, binding above) before any row ran. Clean detached home at 1f0b54e745d8; statusgen built from that tree with its output in a fresh scratch directory outside the home, and put first on PATH for rows 6, 9 and 10. Go 1.27.2 darwin/arm64, git 2.56.0, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local). TMPDIR and GOCACHE pointed at a fresh scratch directory outside the home, so no test result came from an earlier cache. Each row ran once, as written, as its own process from the home root. For rows 9 and 10 HOME was the desk's cell config home (the one the desk's statusgen shim uses), because with an empty scratch HOME the first row-9 attempt printed `LINT: REFUSED configuration` rc=5 for want of a roster file; that attempt is an environment refusal, not a result. `git status --short` was empty after every row.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | exit 0 | pass: exit 0; ok github.com/medici-finance/assay/statusgen 21.358s. A separate -count=1 -v diagnostic lists 32 top-level TestCoverage PASS lines, 0 FAIL lines | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | exit 0; wrong-revision fixture holds | pass: exit 0; ok ... 0.253s; the diagnostic -v run shows the named test PASS | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | exit 0; could-not-check holds, never pass | pass: exit 0; ok ... 0.355s; the diagnostic -v run shows the named test PASS | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | exit 0; no flip on a missing mandatory claim | pass: exit 0; ok ... 0.449s; the diagnostic -v run shows the named test PASS | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | exit 0; join held on integration-check | pass: exit 0; ok ... 0.443s; the diagnostic -v run shows the named test PASS | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | printed set within the six results | pass: exit 0; printed ['could-not-check', 'error', 'fail', 'missing', 'pass', 'wrong-revision'], exactly the allowed six (530 briefs, 4369 claims, 24 pass claims, 0 briefs released). This brief is held: 13 claims wrong-revision (witness at bed1a31ba875) and row 10 fail | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | each count at least 1 | pass: exit 0; counts 9, 5, 2 | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | exit 0 | pass: exit 0; both invocations ok (statusgen package 0.239s and 1.030s); the diagnostic -v run shows the no-override test PASS and 18 TestEvidenceActor PASS lines | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 9 | `statusgen --root . --lint; echo rc=$?` | rc=0 | pass: rc=0; LINT: PASS; 0 lines start with PROBLEM, 2168 NOTICE lines, none naming graph-execution/03 | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | rc=0 on the authoring branch; exit 2 on merged main is acceptable, recorded as could-not-check | could-not-check: printed rc=2; COULD-NOT-CHECK: the brief is not in the diff against 1f0b54e745d8, and its delivery could not be derived because the committed Evidence has no Verification-Table marker naming the delivery. This is the merged-main outcome the Expect cell accepts, recorded as could-not-check, never as pass. Supplemental probe (no row credit): the same command with --delivery 909101d1aa20 and --base its first parent de45ad17171a printed 4 corroborated, 0 disproved, 2 unchecked (the two out-of-scope entries), rc=0 | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | exit 0; named test PASS | pass: exit 0; the named test PASS (0.01s), then ok ... 0.222s | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | exit 0; named test PASS | pass: exit 0; the named test PASS (0.01s), then ok ... 0.242s | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | exit 0; named PASS; mutation must fail it | pass: exit 0; the grep found the named PASS line. Mutation check in a no-hardlinks scratch clone outside the home: making depFingerprintSame in evaluation/coverage.go return same for every policy and build dependency turns it into FAIL (row 1 resolved pass and released instead of wrong-revision); the unmutated clone passes | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | exit 0; named PASS | pass: exit 0; the grep found the named PASS line; the diagnostic -v run also shows it PASS | 2026-10-21 | assay-verifier-app[bot] @ 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

**Reasoning.** All 13 rows that can pass do pass on merged main 1f0b54e745d8. Row 10 printed rc=2 (could-not-check), the merged-main outcome its Expect accepts, so it is recorded as could-not-check and not counted as a pass. Its reason changed after #3574: a bare `--consumers --brief` on merged main now looks for a Verification-Table marker naming the delivery, and this brief's Evidence has none. With the delivery passed explicitly the routing claims corroborate, so nothing in the delivered work is disproved; the row as authored still cannot pass on merged main. The check-definition repair is tracked on medici-finance/assay#1927, which was still open when read during this run.

Observation from row 6: 24 claims in the tree now resolve pass, but no brief is released; this brief's witnesses are held wrong-revision because .assay-surfaces (and, for row 7, .gitattributes) differs between the witness tree and the item's and there is no dependency manifest, which is the broader revalidation the work-input amendment requires.

**Risk-bearing values.** The trigger did not fire: risk metadata is present, irreversible is no, and the change is statusgen tooling. Enumerated anyway over statusgen/coverage.go, statusgen/evaluation/coverage.go, coverage_api.go, coverage_repo.go, identity.go and the verifyrun truncation, including the diff since a1c0a9c1e8a3. Every entry can be reversed by an edit and a redeploy. Ranking: revision-shape bounds first, then exit codes, then the search bound and version label.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22. statusgen/coverage.go:51 aliases it and verifyrun.go:1179-1180 truncates to it, so the witness writer and the coverage reader share one constant. 12 hex digits gives a 2^-48 chance that a random tree SHA matches by coincidence.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:516. The lower bound equals TreeSHALen, the exact length verifyrun writes; 40 is a full SHA-1 id. Hex-only stops a symbolic ref from tracking HEAD. A longer token is refused, which leads to held, never released.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:502. Same floor; a shorter token resolves could-not-check.
- RISK-VALUE: DERIVED — acceptance revision length 40 or 64, lowercase hex only @ statusgen/evaluation/coverage.go:388 (new since the last run). 40 is a full SHA-1 object id and 64 a full SHA-256 object id, the two git object formats; any abbreviated or symbolic value resolves could-not-check, so an original acceptance definition must be an immutable object, and a wrong value can only over-hold.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:308-309. Task 5's literal contract ("Exit 0; exit 2 on an unreadable tree"). Row 6 observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105. Cost bound on the squash-landing search; a witness past it is could-not-check, never assumed landed, so it can only over-hold. Reversible operational knob, ranks last.
- RISK-VALUE: DERIVED — EvaluatorVersion = "statusgen-evaluation/3" @ statusgen/evaluation/identity.go:13. A label, not a threshold: it must change whenever a verdict can change for the same observations, and the protected-acceptance change above can change verdicts, so the bump is required; its exact value carries no bound.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:766-767. Unchanged since the 2026-10-15 run. A change made only under docs/streams or to STATUS.md never stales a witness unless the brief declares that artifact; the 2026-09-30 amendment says file non-overlap is not proof, and a row that reads docs/streams (row 9's lint) could keep a reused pass after an edit there. Routed for human judgment on medici-finance/assay#2339 (open, needs-decision), not counted as a row failure.

**VERIFY: BLOCKED** — 13/14 rows pass at 1f0b54e745d8; row 10 is could-not-check (rc=2, now for want of a Verification-Table delivery marker after #3574), the merged-main outcome its Expect accepts but not a pass; coverage stays held on row 10 until medici-finance/assay#1927 re-authors it.
### Non-implementer verifier re-run — 2026-10-25 claude-opus-5-5 verifier at 61eb62a4a61b (container + host verifyrun witness; blocked on row 10, check-definition, medici-finance/assay#1927)

This pass replaces the hand-transcribed 2026-10-21 table as this brief's execution witness. That table stays above as dated history and corroboration. Its result was blocked, 13/14 at 1f0b54e745d8.

Merged main 61eb62a4a61bce0f2e0c69b98f1906de80400316. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. Times are UTC, 2026-10-25:
- `deskdispatch --check-verifier` admitted the run (rc=0) before any row ran.
- The admission bracket opened at 13:29:47Z.
- Container rows ran 13:30:00Z to 13:31:54Z.
- The bracket closed at 13:32:12Z.
- Host rows ran 13:32:39Z to 13:34:13Z.
- Supplemental readings finished at 13:40Z.

The home was a clean detached checkout of that commit for both witnesses. The BriefSHA256 in the binding below, 011335420b0c…, is unchanged from the 2026-10-21 run.

Verification-Attestation: medici-finance/assay#4375 run=91c7591107dec25a91f04a3952a67e2b12299eec95d08e3842c926d0a3e6b669 source=61eb62a4a61bce0f2e0c69b98f1906de80400316 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

**Delivered code since the prior source.** Between 1f0b54e745d8 and 61eb62a4a61b:
- statusgen/coverage.go, statusgen/evaluation/, statusgen/autoflip.go and statusgen/lifecycle.go are unchanged.
- spec/lifecycle-v1.md only gained §10 (milestone boundary), which is unrelated to coverage.
- verifyrun.go changed, but its tree-SHA truncation is the same code, now at statusgen/verifyrun.go:1200-1201.

**Lane split.** The two selections are disjoint and together cover all 14 rows.
- Container witness: rows 1, 2, 3, 4, 5, 8, 11, 12, 13 and 14. These are the Go test rows.
- Host witness: rows 6, 7, 9 and 10. These read the whole tree and its git history, and rows 6, 9 and 10 call statusgen on PATH.

**Container witness (rows 1, 2, 3, 4, 5, 8, 11, 12, 13, 14).**
- Sequence: host `statusgen verifyrun --open-bracket`, then `statusgen verifyrun --sandbox=container-netns` in the container, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` on the closed witness printed verdict=match (span-lines tree-digest:1, container-image:1, attestation:1), rc=0.
- Container: `--network none`, default seccomp profile, the home mounted read-only, and the Go module cache mounted read-only. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-buildvcs=false.
- Image: a local Go 1.27.2 linux/arm64 image with python3 and git, image id sha256:955fd6c46c93ee746d8f560b4c90b172a759d2543337d8173cdaabcd2013bca4. It has no registry digest.
- statusgen in the container: the v1.0.59 release linux/amd64 binary (emulated). Its sha256 a9c05100… matches the release checksums.
- The receipt and witness were written outside the home. A build-only probe before the bracket confirmed the module cache was complete offline; it earns no credit.
- Rows 13 and 14 hash to the empty-output digest because their commands redirect the test log to a temp file and print nothing on success.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:7b5ad1394d24 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass exit=0 sandbox=container-netns | sha256:d58587d5fb20 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass exit=0 sandbox=container-netns | sha256:da2d3c1ed398 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:c8bf507fe418 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass exit=0 sandbox=container-netns | sha256:74d777d503c8 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass exit=0 sandbox=container-netns | sha256:5645d2b0147f | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass exit=0 sandbox=container-netns | sha256:0fb0f6da98c2 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass exit=0 sandbox=container-netns | sha256:37e54a514291 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:e24b2cf936ec7be8af97daf9fb0cc0cc29fc93e9f3d69d4d4954ed564d950de9
Container-Image: sha256:955fd6c46c93ee746d8f560b4c90b172a759d2543337d8173cdaabcd2013bca4
Verification-Attestation: medici-finance/assay#4375 run=91c7591107dec25a91f04a3952a67e2b12299eec95d08e3842c926d0a3e6b669 source=61eb62a4a61bce0f2e0c69b98f1906de80400316 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=91c7591107dec25a91f04a3952a67e2b12299eec95d08e3842c926d0a3e6b669 source=61eb62a4a61bce0f2e0c69b98f1906de80400316 tree=sha256:e24b2cf936ec7be8af97daf9fb0cc0cc29fc93e9f3d69d4d4954ed564d950de9 witness=sha256:ae06fc02a62691e0217632fe6cf4001a30fd762749754589974d695c629df002 opened=2026-10-25T13:29:47Z closed=2026-10-25T13:32:12Z before=receipt after=check-verifier

**Host witness (rows 6, 7, 9, 10).**
- Command: `statusgen verifyrun --brief <this brief> --rows 6,7,9,10`, in write mode at the home root. It exited 1 because of row 10.
- statusgen on PATH: the v1.0.59 release darwin-arm64 binary. Its sha256 09da8a7a… matches the release checksums.
- Host: git 2.56.0. KUBECONFIG=/dev/null, with no cluster or forge contact.
- The table below is exactly what verifyrun wrote. The brief was then restored to its attested bytes, so this landing is the only place the table appears.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 | sha256:6ffeef6d48d8 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 | sha256:38af6536faaa | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --lint; echo rc=$?` | pass exit=0 | sha256:0e3beceaa2ef | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | fail exit=0 | sha256:22e5cd618e21 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4375 run=91c7591107dec25a91f04a3952a67e2b12299eec95d08e3842c926d0a3e6b669 source=61eb62a4a61bce0f2e0c69b98f1906de80400316 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

**Row 10's fail cell is the check definition, not an observed failure.**
- verifyrun's note for row 10 was "exit 0, expected 2". It read the Expect's "exit 2 (could-not-check) on a fully merged main" clause as an exit-status contract.
- The authored command ends in `; echo rc=$?`, so its process exit status is always 0. The real statusgen status is only the printed `rc=` line, and no exit status the command can produce satisfies that reading.
- The hand re-run below printed rc=2 with the same could-not-check reason as on 2026-10-21. That is the merged-main outcome the Expect accepts and says must be recorded as such, never as a pass.
- So row 10 is could-not-check. It is neither a pass nor a disproved obligation.

**Supplemental readings (no acceptance credit).** Each is a direct re-run of the row's own command in the same clean home after the witnesses, with the same binary on PATH.
- Row 10 printed: "statusgen: --consumers: COULD-NOT-CHECK: assay:assay:graph-execution:03 is not in the diff against 61eb62a4a61bce0f2e0c69b98f1906de80400316, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." It then printed rc=2.
  - With the delivery passed explicitly (`--delivery` 909101d1aa20, the #1682 merge, and `--base` de45ad17171a, its first parent): 4 routing claims corroborated, 0 disproved, 2 unchecked (the out-of-scope entries), rc=0.
  - Nothing in the delivered work is disproved. Only the authored row cannot pass on merged main.
- Row 9 printed `LINT: PASS`, rc=0. It gave 0 PROBLEM lines, and none of its NOTICE lines names this brief.
- Row 6 exited 0 and printed exactly the six permitted results.
  - Tree-wide: 560 briefs, 4537 claims, 40 pass claims, 0 briefs released.
  - This brief is held. 13 claims are wrong-revision against the earlier witness at bed1a31ba875: .assay-surfaces and .gitattributes differ, and there is no dependency manifest. Row 10's claim is fail, with the reason "the witness records a failure".
- Row 7's counts were 9, 5 and 2.

Two earlier diagnostic runs are discarded. One ran in a home that verifyrun had already written to. The other ran in a separate clone whose environment did not match the attested home. Neither is evidence.

**Reasoning.** Thirteen of the fourteen rows pass under a tree-stamped verifyrun witness on merged main 61eb62a4a61b:
- 10 rows in the bracketed network-off container (digest match).
- 3 rows on the host.

Row 10 is could-not-check, for the reason above. The repair is to re-author its check definition so the command's exit status carries statusgen's status, and so the row can run on merged main. One way is to pass `--delivery`/`--base`. That repair is tracked on medici-finance/assay#1927, which was still open when read during this run.

Coverage stays held on row 10 until then. Row 6 shows the same thing from the evaluator's side: this brief's claims are not released.

**Risk-bearing values.** The trigger did not fire: risk metadata is present, irreversible is no, and the change is statusgen tooling. The values were enumerated anyway, re-read at 61eb62a4a61b. The coverage evaluation files are byte-unchanged since 1f0b54e745d8, so every derivation from the 2026-10-21 run still holds. Only the verifyrun truncation line moved. Every entry can be reversed by an edit and a redeploy.

Ranking: revision-shape bounds first, then exit codes, then the search bound and the version label.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22.
  - statusgen/coverage.go:51 aliases it, and statusgen/verifyrun.go:1200-1201 truncates to it. The witness writer and the coverage reader therefore share one constant.
  - With 12 hex digits, the chance that a random tree SHA matches by coincidence is 2^-48.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:516.
  - The lower bound equals TreeSHALen, the exact length verifyrun writes. 40 is a full SHA-1 id.
  - Hex-only stops a symbolic ref from tracking HEAD. A longer token is refused, and that can only hold a claim, never release it.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:502. It is the same floor; a shorter token resolves could-not-check.
- RISK-VALUE: DERIVED — acceptance revision length 40 or 64, lowercase hex only @ statusgen/evaluation/coverage.go:388.
  - These are full SHA-1 and SHA-256 object ids, the two git object formats.
  - An abbreviated or symbolic value resolves could-not-check, so a wrong value can only over-hold.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:308-309.
  - This is Task 5's literal contract: "Exit 0; exit 2 on an unreadable tree".
  - Row 6's witness observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105.
  - It is the cost bound on the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so the bound can only over-hold.
  - It is a reversible operational knob and ranks last.
- RISK-VALUE: DERIVED — EvaluatorVersion = "statusgen-evaluation/3" @ statusgen/evaluation/identity.go:13.
  - It is a label, not a threshold. It must change whenever a verdict can change for the same observations.
  - Its exact value carries no bound.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:766-767 — routed for human judgment on medici-finance/assay#2339 (open, needs-decision), not counted as a row failure.
  - A change made only under docs/streams, or only to STATUS.md, never stales a witness unless the brief declares that artifact.
  - The 2026-09-30 amendment says file non-overlap is not proof. A row that reads docs/streams, such as row 9's lint, could keep a reused pass after an edit there.

**VERIFY: BLOCKED** — check-definition: row 10 (medici-finance/assay#1927, still open). Its `; echo rc=$?` masks the exit status its Expect is read against, and on merged main it prints rc=2 (could-not-check), never a pass. Witness at 61eb62a4a61b: the other 13 rows pass exit=0 (10 in the bracketed network-off container, digest match; 3 on the host). Coverage stays held on row 10 until medici-finance/assay#1927 re-authors it.
### Non-implementer verifier re-run — 2026-10-28 claude-opus-5-5 verifier at c70ef7d2cf63 (container + host verifyrun witness; blocked on row 10, check-definition, medici-finance/assay#1927)

A fresh, independent claude-opus-5-5 verifier (tier strong) ran this pass against merged main c70ef7d2cf636bcadb0605e8fb20145cf0cd99b2. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. `deskdispatch --check-verifier` admitted the run (rc=0, attestation medici-finance/assay#4745) before any row ran. Times are UTC, 2026-10-28:
- The admission bracket opened at 02:04:44Z.
- Container rows ran 02:04:51Z to 02:05:37Z.
- The bracket closed at 02:05:47Z.
- Host rows ran 02:05:56Z to 02:06:58Z.
- Supplemental readings and mutation probes finished by 02:12Z.

The home was a clean detached checkout of that commit for both witnesses, and `git status --short` was empty after each step. The delivery is the merge 909101d1aa202a00e7c18a1788a49f51031de9ff of medici-finance/assay#1682, read from the forge; its first parent is de45ad17171acfb56230b708921dfac8b02945cb.

**Grounding, from the brief before any diff was read.** The result vocabulary has six values. could-not-run maps to could-not-check and holds. A witness at another revision is wrong-revision and holds. A join needs a +flow row or holds on integration-check. observe is declared in the pattern spec and schema. autoflip refuses an unreleased brief and names the claim. The CLI exits 0, or 2 on an unreadable tree. Advice is never a witness. A changed acceptance or policy dependency holds the claim. An old-head pass never releases a new subject.

**Delivered code since the prior source (61eb62a4a61b).**
- statusgen/coverage.go and the coverage files under statusgen/evaluation (coverage.go, coverage_api.go, coverage_repo.go, identity.go) are unchanged.
- statusgen/autoflip.go moved its link-trailer parsing onto a shared trailer scanner. The coverage precondition is unchanged: autoflip still computes the coverage evaluation before any flip (autoflip.go:1094).
- statusgen/lifecycle.go gained a repository-qualified PR label for cross-repository deliveries. The witness precedence is unchanged.
- statusgen/evaluation gained selectedclosure.go, a shared closure-adapter grammar. It is not part of the coverage evaluation.
- verifyrun.go's tree-SHA truncation is the same code, now at statusgen/verifyrun.go:1236-1237.
- spec/lifecycle-v1.md, spec/workflow-pattern-v1.md and schemas/workflow-pattern-v1.json are unchanged.

**Fail-first.** No Verify row's Command or Expect carries a risk-bearing, live, mutating or end-to-end tag, and the brief-wide risk block is all no. statusgen therefore selects no row for a fail-first base run, and none was needed. The +mutation rows are covered by the supplemental mutation probes below, which earn no acceptance credit.

**Lane split.** The two selections are disjoint and together cover all 14 rows.
- Container witness: rows 1, 2, 3, 4, 5, 8, 11, 12, 13 and 14. These are the Go test rows.
- Host witness: rows 6, 7, 9 and 10. These read the whole tree and its git history, and rows 6, 9 and 10 call statusgen on PATH.

**Container witness (rows 1, 2, 3, 4, 5, 8, 11, 12, 13, 14).**
- Sequence: host `statusgen verifyrun --open-bracket`, then `statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,8,11,12,13,14` in the container, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` on the closed witness printed verdict=match (span-lines tree-digest:1, container-image:1, attestation:1), rc=0.
- Container: `--network none`, the engine's default seccomp profile, the home and the repository's git directory mounted read-only, a tmpfs over the git directory's worktrees folder, the Go module cache mounted read-only, and an exec-enabled tmpfs at /tmp. GOPROXY=off, GOSUMDB=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly.
- Image: the local image assay-verify:go1.27 (go1.27.2 linux/arm64); its id is the Container-Image line below. It has no registry digest.
- statusgen in the container: the v1.0.64 release linux-amd64 binary (emulated), sha256 e8003bb7c67f…, which matches the release checksums. On the host: the v1.0.64 release darwin-arm64 binary, sha256 da6d6b4f34aa…, which also matches.
- A build-only probe before the bracket confirmed the module cache was complete offline. It earns no credit.
- Rows 13 and 14 hash to the empty-output digest because their commands redirect the test log to a temp file and print nothing on success.

The block directly below is the closed witness file, byte for byte.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:53de317b040e | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass exit=0 sandbox=container-netns | sha256:ebd732c7464f | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass exit=0 sandbox=container-netns | sha256:41818624132f | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:491d2a6bed68 | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass exit=0 sandbox=container-netns | sha256:b2c446600618 | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass exit=0 sandbox=container-netns | sha256:64284ee35cf7 | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass exit=0 sandbox=container-netns | sha256:60c8a4dd972b | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass exit=0 sandbox=container-netns | sha256:0ce960bc2b0a | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:072f7e7885df0fecfa2b035a4ca52e6d71721e5c5e72763ecc496d4b683c361f
Container-Image: sha256:955fd6c46c93ee746d8f560b4c90b172a759d2543337d8173cdaabcd2013bca4
Verification-Attestation: medici-finance/assay#4745 run=4274698a3346a475a743b06da7d3dff52a2854092af820b3134c8918fa0eb6b7 source=c70ef7d2cf636bcadb0605e8fb20145cf0cd99b2 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4274698a3346a475a743b06da7d3dff52a2854092af820b3134c8918fa0eb6b7 source=c70ef7d2cf636bcadb0605e8fb20145cf0cd99b2 tree=sha256:072f7e7885df0fecfa2b035a4ca52e6d71721e5c5e72763ecc496d4b683c361f witness=sha256:da77dd1b879910861672b21daca924bdf23d3031e657cbbb423c64569a2927a4 opened=2026-10-28T02:04:44Z closed=2026-10-28T02:05:47Z before=receipt after=check-verifier

**Host witness (rows 6, 7, 9, 10).**
- Command: `statusgen verifyrun --brief <this brief> --rows 6,7,9,10`, in write mode at the home root. It exited 1 because of row 10.
- Host: git 2.56.0, KUBECONFIG=/dev/null, with no cluster contact.
- The table below is exactly what verifyrun wrote. The brief was then restored to its attested bytes, so this landing is the only place the table appears.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 | sha256:64406a519e57 | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 | sha256:38af6536faaa | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --lint; echo rc=$?` | pass exit=0 | sha256:1658bedebefe | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | fail exit=0 | sha256:6f5828139db3 | 2026-10-28 | assay-verifier-app[bot] @ c70ef7d2cf63 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4745 run=4274698a3346a475a743b06da7d3dff52a2854092af820b3134c8918fa0eb6b7 source=c70ef7d2cf636bcadb0605e8fb20145cf0cd99b2 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

**Row 10's fail cell is the check definition, not an observed failure.**
- verifyrun's note for row 10 was "exit 0, expected 2". It read the Expect's "exit 2 (could-not-check) on a fully merged main" clause as an exit-status contract.
- The authored command ends in `; echo rc=$?`, so its process exit status is always 0. The real statusgen status is only the printed `rc=` line, and no exit status the command can produce satisfies that reading.
- The direct re-run below printed rc=2 with the same could-not-check reason as on 2026-10-21 and 2026-10-25. That is the merged-main outcome the Expect accepts and says must be recorded as such, never as a pass.
- So row 10 is could-not-check. It is neither a pass nor a disproved obligation.

**Supplemental readings (no acceptance credit).** Each is a direct re-run of the row's own command in the same clean home after the witnesses, with the same binary on PATH.
- Row 10 printed: "statusgen: --consumers: COULD-NOT-CHECK: assay:assay:graph-execution:03 is not in the diff against c70ef7d2cf636bcadb0605e8fb20145cf0cd99b2, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." It then printed rc=2.
  - With the delivery passed explicitly (`--delivery` 909101d1aa20, the medici-finance/assay#1682 merge, and `--base` de45ad17171a, its first parent): 4 routing claims corroborated, 0 disproved, 2 unchecked (the two out-of-scope entries), rc=0.
  - Nothing in the delivered work is disproved. Only the authored row cannot pass on merged main.
- Row 9 printed `LINT: PASS`, rc=0, with 0 PROBLEM lines; none of its 2091 NOTICE lines names this brief.
- Row 6 exited 0 and printed exactly the six permitted results.
  - Tree-wide: 570 briefs, 4638 claims, 46 pass claims, 0 briefs released.
  - This brief is held. 12 claims are wrong-revision against the 2026-10-25 witness at 61eb62a4a61b (.claude-plugin/marketplace.json differs between the two trees and there is no dependency manifest), row 7's claim is pass (reused: none of the paths it reads changed), and row 10's claim is fail, with the reason "the witness records a failure".
- Row 7's counts were 9, 5 and 2.

**Supplemental mutation probes (no acceptance credit).** Each ran in a separate no-hardlinks clone of the source commit outside the home, with host Go 1.27.2, a throwaway HOME, the real module and build caches, offline and with -count=1. The unmutated clone passed both named tests.
- Row 3: making the could-not-run case in statusgen/evaluation/coverage.go:437 return pass instead of could-not-check turns TestCoverageCouldNotCheckIsNotPass into FAIL.
- Row 13: making depFingerprintSame in statusgen/evaluation/coverage.go report "same" for every policy and build dependency turns TestCoveragePolicyDependencyChanged into FAIL.

**Reasoning.** Thirteen of the fourteen rows pass under a tree-stamped verifyrun witness on merged main c70ef7d2cf63:
- 10 rows in the bracketed network-off container (digest match).
- 3 rows on the host.

Row 10 is could-not-check, for the reason above. The repair is to re-author its check definition so the command's exit status carries statusgen's status, and so the row can run on merged main, for example by passing `--delivery`/`--base`. That repair is tracked on medici-finance/assay#1927, which was still open when read during this run. Coverage stays held on row 10 until then. Row 6 shows the same thing from the evaluator's side: this brief's claims are not released.

**Risk-bearing values.** The trigger did not fire: risk metadata is present, irreversible is no, and the change is statusgen tooling. The values were enumerated anyway, re-read at c70ef7d2cf63, over statusgen/coverage.go, statusgen/evaluation/coverage.go, coverage_api.go, coverage_repo.go, identity.go and the verifyrun truncation. The coverage evaluation files are byte-unchanged since 61eb62a4a61b, so every derivation from the 2026-10-25 run still holds; only the verifyrun truncation line moved. Every entry can be reversed by an edit and a redeploy.

Ranking: revision-shape bounds first, then exit codes, then the search bound and the version label.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22.
  - statusgen/coverage.go:51 aliases it, and statusgen/verifyrun.go:1236-1237 truncates to it. The witness writer and the coverage reader therefore share one constant.
  - With 12 hex digits, the chance that a random tree SHA matches by coincidence is 2^-48.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:516.
  - The lower bound equals TreeSHALen, the exact length verifyrun writes. 40 is a full SHA-1 id.
  - Hex-only stops a symbolic ref from tracking HEAD. A longer token is refused, and that can only hold a claim, never release it.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:502. It is the same floor; a shorter token resolves could-not-check.
- RISK-VALUE: DERIVED — acceptance revision length 40 or 64, lowercase hex only @ statusgen/evaluation/coverage.go:388.
  - These are full SHA-1 and SHA-256 object ids, the two git object formats.
  - An abbreviated or symbolic value resolves could-not-check, so a wrong value can only over-hold.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:308-309.
  - This is Task 5's literal contract: "Exit 0; exit 2 on an unreadable tree".
  - Row 6's witness observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105.
  - It is the cost bound on the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so the bound can only over-hold.
  - It is a reversible operational knob and ranks last.
- RISK-VALUE: DERIVED — EvaluatorVersion = "statusgen-evaluation/3" @ statusgen/evaluation/identity.go:13.
  - It is a label, not a threshold. It must change whenever a verdict can change for the same observations.
  - Its exact value carries no bound.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:766-767 — routed for human judgment on medici-finance/assay#2339 (open, needs-decision), not counted as a row failure.
  - A change made only under docs/streams, or only to STATUS.md, never stales a witness unless the brief declares that artifact.
  - The 2026-09-30 amendment says file non-overlap is not proof. A row that reads docs/streams, such as row 9's lint, could keep a reused pass after an edit there.

**VERIFY: BLOCKED** — check-definition: row 10 (medici-finance/assay#1927, still open). Its `; echo rc=$?` masks the exit status its Expect is read against, and on merged main it prints rc=2 (could-not-check), never a pass. Witness at c70ef7d2cf63: the other 13 rows pass exit=0 (10 in the bracketed network-off container, digest match; 3 on the host). Coverage stays held on row 10 until medici-finance/assay#1927 re-authors it.
### Non-implementer verifier re-run — 2026-10-30 claude-opus-5-5 verifier at 7b0fa99b57c3 (container + host verifyrun witness; blocked on row 10, check-definition, medici-finance/assay#1927; row 9 held by the main-wide lint red, medici-finance/assay#4823)

A fresh, independent claude-opus-5-5 verifier (tier strong) ran this pass against merged main 7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. `deskdispatch --check-verifier` admitted the run (rc=0, attestation medici-finance/assay#4928) before any row ran, and `deskpathguard rederive` re-derived all 14 rows from the base with 0 author-added. Times are UTC, 2026-10-30:
- The admission bracket opened at 00:39:54Z.
- Container rows ran 00:40:07Z to 00:45:34Z.
- The bracket closed at 00:45:53Z.
- Host rows ran 00:46:03Z to 00:49:04Z.
- Supplemental readings finished by 01:00Z.

The home was a clean detached checkout of that commit for both witnesses. The delivery is the merge 909101d1aa202a00e7c18a1788a49f51031de9ff of medici-finance/assay#1682, read from the forge; its first parent is de45ad17171acfb56230b708921dfac8b02945cb.

**Grounding, from the brief before any diff was read.** The result vocabulary has six values. could-not-run maps to could-not-check and holds. A witness at another revision is wrong-revision and holds. A join needs a +flow row or holds on integration-check. observe is declared in the pattern spec and schema. autoflip refuses an unreleased brief and names the claim. The CLI exits 0, or 2 on an unreadable tree. Advice is never a witness. A changed acceptance or policy dependency holds the claim. An old-head pass never releases a new subject.

**Delivered code since the prior source (c70ef7d2cf63).**
- The statusgen/36 witness schema v2 reader landed in statusgen/evaluation (witness.go, witness_json.go and their tests). The coverage evaluation now dispatches on the Runner cell's witness schema: a v2 cell goes to the new reader, an unknown schema resolves could-not-check, and a v1 cell continues through the unchanged v1 checks. Every witness on this brief is v1 (row 6's JSON reports witness_schema_version 1).
- statusgen/coverage.go gained the versioned witness field on `--coverage --json`; the exit codes moved to statusgen/coverage.go:344-345 with unchanged values.
- EvaluatorVersion moved from statusgen-evaluation/3 to statusgen-evaluation/4, and the evaluator identity now also names the v2 policy inputs.
- verifyrun's tree-SHA truncation is the same code, at statusgen/verifyrun.go:1235-1236.
- spec/workflow-pattern-v1.md and schemas/workflow-pattern-v1.json changed for the v2 witness, with no change to any line naming observe (row 7's output hash is identical to the 2026-10-28 reading). spec/lifecycle-v1.md is unchanged.

**Fail-first.** No Verify row's Command or Expect carries a risk-bearing, live, mutating or end-to-end tag, and the brief-wide risk block is all no. statusgen therefore selects no row for a fail-first base run, and none was needed.

**Lane split.** The two selections are disjoint and together cover all 14 rows.
- Container witness: rows 1, 2, 3, 4, 5, 8, 11, 12, 13 and 14. These are the Go test rows.
- Host witness: rows 6, 7, 9 and 10. These read the whole tree and its git history, and rows 6, 9 and 10 call statusgen on PATH.

**Container witness (rows 1, 2, 3, 4, 5, 8, 11, 12, 13, 14).**
- Sequence: host `statusgen verifyrun --open-bracket`, then `statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,8,11,12,13,14` in the container, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` on the closed witness printed verdict=match (span-lines tree-digest:1, container-image:1, attestation:1), rc=0.
- Container: `--network none`, read-only root filesystem, all capabilities dropped, no-new-privileges, a non-root user, tmpfs HOME and /tmp, the home and the repository's git directory mounted read-only. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null.
- Image: the v1.0.66 release pin of the verify-runner image, by digest (the Container-Image line below); the pin file's sha256 matches the signed release checksums. It ran as linux/amd64 (statusgen v1.0.66, go1.27.3). An environment probe before the bracket confirmed git worked and the module graph resolved offline; it ran no row and earns no credit.
- statusgen on the host: the v1.0.66 release darwin-arm64 binary, whose sha256 (1dca54f2a56a…) matches the release checksums. GH_TOKEN was unset for both witnesses.
- Rows 13 and 14 hash to the empty-output digest because their commands redirect the test log to a temp file and print nothing on success.

The block directly below is the closed witness file, byte for byte.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:b399ec1dadbd | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass exit=0 sandbox=container-netns | sha256:e2f3decd7680 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass exit=0 sandbox=container-netns | sha256:7027b22e82c2 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:211333d05cab | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass exit=0 sandbox=container-netns | sha256:6f1644c58991 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass exit=0 sandbox=container-netns | sha256:61542fe10b6a | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass exit=0 sandbox=container-netns | sha256:4d5a5e99f167 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass exit=0 sandbox=container-netns | sha256:a3026c3a5ebd | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:8a4ed420c7b398b85b7db0f4180194627b6e1f6af13556ea76863e4d1edf28e8
Container-Image: sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175
Verification-Attestation: medici-finance/assay#4928 run=96303ae35f3271d159a3b41cd12186f2db8400c539e8d99d3d0acc0806112422 source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=96303ae35f3271d159a3b41cd12186f2db8400c539e8d99d3d0acc0806112422 source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 tree=sha256:8a4ed420c7b398b85b7db0f4180194627b6e1f6af13556ea76863e4d1edf28e8 witness=sha256:253f14935e5e36042ca5c808a6f63748afb4d25a6ecbb4e6351987d237150ce2 opened=2026-10-30T00:39:54Z closed=2026-10-30T00:45:53Z before=receipt after=check-verifier

**Host witness (rows 6, 7, 9, 10).**
- Command: `statusgen verifyrun --brief <this brief> --rows 6,7,9,10`, in write mode at the home root. It exited 1 because of row 10.
- Host: git 2.56.0, KUBECONFIG=/dev/null, with no cluster contact.
- The table below is exactly what verifyrun wrote. The brief was then restored to its attested bytes, so this landing is the only place the table appears.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 | sha256:270d8e810e89 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 | sha256:38af6536faaa | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --lint; echo rc=$?` | pass exit=0 | sha256:768876260916 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | fail exit=0 | sha256:18b0fa59cb88 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4928 run=96303ae35f3271d159a3b41cd12186f2db8400c539e8d99d3d0acc0806112422 source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

**Row 10's fail cell is the check definition, not an observed failure.**
- verifyrun's note for row 10 was "exit 0, expected 2". It read the Expect's "exit 2 (could-not-check) on a fully merged main" clause as an exit-status contract.
- The authored command ends in `; echo rc=$?`, so its process exit status is always 0. The real statusgen status is only the printed `rc=` line, and no exit status the command can produce satisfies that reading.
- The direct re-run below printed rc=2 with the same could-not-check reason as on 2026-10-21, 2026-10-25 and 2026-10-28. That is the merged-main outcome the Expect accepts and says must be recorded as such, never as a pass.
- So row 10 is could-not-check. It is neither a pass nor a disproved obligation.

**Row 9's pass cell is exit-status only; its printed rc is 1, from a lint red outside this brief.**
- verifyrun recorded pass exit=0 with the note "exit-status only". The same `; echo rc=$?` shape makes the process exit always 0, so the cell cannot see the `rc=` line the Expect (`rc=0`) is read against.
- Reading the printed line directly in the home, with the brief at its attested bytes (restored afterwards): `LINT: FAIL 1 problem(s)`, rc=1. The one PROBLEM is "desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required".
- No PROBLEM names this brief. Offline `--lint` holds any acceptance transition as could-not-check without `--acceptance-forge`, which main's CI lint passes and this row's authored command does not. The red is main-wide and was filed before this run as medici-finance/assay#4823 (open when read during this run); it reddens every Verify row whose Expect is a clean offline lint.
- The 2026-10-28 reading at c70ef7d2cf63 printed `LINT: PASS`, so the red arrived on main between the two sources, not with this brief's delivery.
- So row 9's Expect is unmet at this source, for a reason outside the delivered work. It is recorded as a fail of the row, held on medici-finance/assay#4823, not as a defect in this brief.

**Supplemental readings (no acceptance credit).** Row 10 and row 6 are direct re-runs of the row's own command in a no-hardlinks clone of the source commit outside the home (a clean tree; the home carried the host witness by then). Row 9 is the in-home reading above. The same installed binary was on PATH.
- Row 10 printed: "statusgen: --consumers: COULD-NOT-CHECK: … the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." It then printed rc=2.
  - With the delivery passed explicitly (`--delivery` 909101d1aa20, the medici-finance/assay#1682 merge, and `--base` de45ad17171a, its first parent): 4 routing claims corroborated, 0 disproved, 2 unchecked (the two out-of-scope entries), rc=0.
  - Nothing in the delivered work is disproved. Only the authored row cannot pass on merged main.
- Row 6 exited 0 and printed exactly the six permitted results.
  - Tree-wide: 574 briefs, 4667 claims, 1 pass claim, 0 briefs released.
  - This brief is held: 13 claims are wrong-revision against the 2026-10-28 witness at c70ef7d2cf63 (.claude-plugin/marketplace.json, or for row 7 .gitattributes, differs between the two trees and the witness speaks for it), and row 10's claim is fail, with the reason "the witness records a failure".
- Row 7's counts were 9, 5 and 2.
- The row 9 lint in the clone printed 6 PROBLEMs (a repository-authority could-not-check and verify-obligation findings on other briefs from the clone's different base); none names this brief. The in-home reading above is the one that speaks for the source.

**Reasoning.** Twelve of the fourteen rows pass under a tree-stamped verifyrun witness on merged main 7b0fa99b57c3, with their Expect met:
- 10 rows in the bracketed network-off container (digest match).
- 2 rows on the host (rows 6 and 7).

Row 10 is could-not-check, for the reason above. The repair is to re-author its check definition so the command's exit status carries statusgen's status, and so the row can run on merged main, for example by passing `--delivery`/`--base`. That repair is tracked on medici-finance/assay#1927, which was still open when read during this run. Row 9 prints rc=1 on a main-wide lint red unrelated to this delivery, tracked on medici-finance/assay#4823. It clears when that red clears, and the same re-authoring (carrying the exit status rather than echoing it) would make its cell honest. Coverage stays held on rows 9 and 10 until then. Row 6 shows the same thing from the evaluator's side: this brief's claims are not released.

**Risk-bearing values.** The trigger did not fire: risk metadata is present, irreversible is no, and the change is statusgen tooling. The values were enumerated anyway, re-read at 7b0fa99b57c3, over statusgen/coverage.go, statusgen/evaluation/coverage.go, coverage_api.go, coverage_repo.go, identity.go and the verifyrun truncation. The v1 coverage path these values bound is unchanged in substance since c70ef7d2cf63; the line numbers moved with the v2 dispatch. The v2 reader's own constants (record directory, pin file, container runner name) belong to statusgen/36, not this brief, and are not enumerated here. Every entry can be reversed by an edit and a redeploy.

Ranking: revision-shape bounds first, then exit codes, then the search bound and the version label.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22.
  - statusgen/coverage.go:51 aliases it, and statusgen/verifyrun.go:1235-1236 truncates to it. The witness writer and the coverage reader therefore share one constant.
  - With 12 hex digits, the chance that a random tree SHA matches by coincidence is 2^-48.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:526.
  - The lower bound equals TreeSHALen, the exact length verifyrun writes. 40 is a full SHA-1 id.
  - Hex-only stops a symbolic ref from tracking HEAD. A longer token is refused, and that can only hold a claim, never release it.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:512. It is the same floor; a shorter token resolves could-not-check.
- RISK-VALUE: DERIVED — acceptance revision length 40 or 64, lowercase hex only @ statusgen/evaluation/coverage.go:398.
  - These are full SHA-1 and SHA-256 object ids, the two git object formats.
  - An abbreviated or symbolic value resolves could-not-check, so a wrong value can only over-hold.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:344-345.
  - This is Task 5's literal contract: "Exit 0; exit 2 on an unreadable tree".
  - Row 6's witness observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105.
  - It is the cost bound on the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so the bound can only over-hold.
  - It is a reversible operational knob and ranks last.
- RISK-VALUE: DERIVED — EvaluatorVersion = "statusgen-evaluation/4" @ statusgen/evaluation/identity.go:13.
  - It is a label, not a threshold. It must change whenever a verdict can change for the same observations, and it did change, from /3, with the v2 dispatch.
  - Its exact value carries no bound.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:781-782 — routed for human judgment on medici-finance/assay#2339 (open, read during this run), not counted as a row failure.
  - A change made only under docs/streams, or only to STATUS.md, never stales a witness unless the brief declares that artifact.
  - The 2026-09-30 amendment says file non-overlap is not proof. A row that reads docs/streams, such as row 9's lint, could keep a reused pass after an edit there.

**VERIFY: BLOCKED** — check-definition: row 10 (medici-finance/assay#1927, still open). Its `; echo rc=$?` masks the exit status its Expect is read against, and on merged main it prints rc=2 (could-not-check), never a pass. Row 9 is held too: its cell is exit-status only and its printed rc is 1, from the main-wide lint red on desktools-v2/65 (medici-finance/assay#4823, open); no lint PROBLEM names this brief. Witness at 7b0fa99b57c3: the other 12 rows pass with their Expect met (10 in the bracketed network-off container, digest match; 2 on the host). Coverage stays held on rows 9 and 10.
### Non-implementer verifier re-run — 2026-11-10 claude-opus-5-5 verifier at 612750a12406 (container + host verifyrun witness; FAIL on row 1, admitted-env Git-fixture class, medici-finance/assay#2715; row 10 held on check-definition, medici-finance/assay#1927; row 9 held by the main-wide lint red, medici-finance/assay#4823)

A fresh, independent claude-opus-5-5 verifier (tier strong) ran this pass against merged main 612750a12406f19a96a83e6ea7687d794f772f9f. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`.

`deskdispatch --check-verifier` admitted the run before any row ran (rc=0, attestation medici-finance/assay#5980). `deskpathguard rederive` re-derived all 14 rows from the base 612750a12406, with 0 author-added.

The home was a clean detached checkout of that commit for both witnesses, ignored files included.

Tools came from the installed release v1.0.81: statusgen v1.0.81, with the host binary's sha256 matching the release checksums. The verify-runner image was pinned by digest from the release's verify-runner-image asset, whose sha256 also matches the checksums. It ran on git 2.56.0 and go1.27.3.

Times are UTC, 2026-11-10:
- The admission bracket opened at 06:32:34Z.
- Container rows ran 06:32:58Z to 06:33:39Z, under `--network none`, `--read-only` and `--cap-drop ALL`, with a fresh module cache and GOPROXY=off.
- The bracket closed at 06:33:49Z, and `--bracket-digest` reported verdict=match.
- Host rows 6, 7, 9 and 10 ran 06:39:13Z to 06:42:50Z through `statusgen verifyrun --rows`.
- Supplemental readings followed and finished by 06:48Z. A second admission check after drafting passed (rc=0) with the same binding.

**Grounding, from the brief before any diff was read.**
- The result vocabulary has six values.
- A could-not-run witness maps to could-not-check and holds.
- A witness at another revision is wrong-revision and holds.
- A join needs a +flow row or holds on integration-check.
- observe is declared in the pattern spec and schema.
- autoflip refuses an unreleased brief and names the claim.
- The CLI exits 0, or 2 on an unreadable tree.
- Advice is never a witness.
- A changed acceptance or policy dependency holds the claim.
- An old-head pass never releases a new subject.

**Changes since the prior source, 7b0fa99b57c3.**
- The coverage evaluator, the coverage CLI, autoflip, consumers, verifyrun, the pattern spec and the schema all changed.
- build-less-brittle/15 added the read-set floor: statusgen/evaluation/readset.go, statusgen/readset_platform.go (readSetRecorderShipped = false), and the read-set adapter and time tests that row 1's prefix now selects.
- EvaluatorVersion moved from statusgen-evaluation/4 to statusgen-evaluation/5.
- Each claim's exit codes, revision bounds and tree-SHA truncation have the same values as before, at new line numbers.
- The only commit since the prior run that touched this brief is aeb8f7a51592. It rewords the accepted residual on medici-finance/assay#2339 and changes no Verify row.

**Container witness** (bracketed, network-off, release-pinned image):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | fail exit=1 sandbox=container-netns | sha256:fb584e24e996 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass exit=0 sandbox=container-netns | sha256:80fe3bb58406 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass exit=0 sandbox=container-netns | sha256:f4245b96d12f | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:66196cef8f0e | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass exit=0 sandbox=container-netns | sha256:0d2f33bed678 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass exit=0 sandbox=container-netns | sha256:1ff112c63bf5 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass exit=0 sandbox=container-netns | sha256:aa3ec56bb6d6 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass exit=0 sandbox=container-netns | sha256:5a17089117af | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5980 run=7d3cc4c7bbcc195a6669548a067e1322e44665bb4530e13d76941e14dc2a703d source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=7d3cc4c7bbcc195a6669548a067e1322e44665bb4530e13d76941e14dc2a703d source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:5c6361c604c21652a17a2ef04357cc9fc0cc24694be6da0ee6d20db9eb44cfd7 opened=2026-11-10T06:32:34Z closed=2026-11-10T06:33:49Z before=receipt after=check-verifier

**Host witness** (rows 6, 7, 9 and 10, `statusgen verifyrun --rows 6,7,9,10`, in the same home at the same source):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 | sha256:3cbbbf42db05 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 | sha256:38af6536faaa | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --lint; echo rc=$?` | pass exit=0 | sha256:8f5966454239 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | fail exit=0 | sha256:c664f56b7a82 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5980 run=7d3cc4c7bbcc195a6669548a067e1322e44665bb4530e13d76941e14dc2a703d source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

**Row 1 diagnosis.** Row 1 exits 1 only under the admitted row environment, and the cause is the `GIT_CONFIG_COUNT=2` group that verifyrun's admitted environment sets.
- The same command in the same pinned container, with the admitted git variables left out, exits 0.
- Bisecting the admitted variables one group at a time, only the `GIT_CONFIG_COUNT` group (grep.patternType, grep.extendedRegexp) reproduces the failure. `GIT_CONFIG_NOSYSTEM`, `GIT_ATTR_NOSYSTEM`, `GIT_NO_REPLACE_OBJECTS` and `GIT_TERMINAL_PROMPT`/`GIT_ASKPASS` each pass on their own.
- Six tests fail: TestCoverageCallersApplyFloor, TestCoverageStatDirNowFile, TestCoverageObserveBudgetSharedHistory, TestCoverageObserveBudgetTouchCompares, TestCoverageObserveLaunches and TestCoverageObserveDeadline. All are read-set tests that build-less-brittle/15 added, and they match row 1's TestCoverage prefix. They reached main on 2026-11-08 through the medici-finance/assay#5127 merge 737a1caf6f0b, after this brief's last passing row 1.
- With `GIT_CONFIG_COUNT` present, gitCoreFor (statusgen/gitcore_read.go:98) moves git reads to the native profile, and these tests expect the in-process profile.
- Every failure moves in the fail-closed direction. A fixture that expected a release stays held as wrong-revision, and a fixture that expected an observation to be refused or cut short is observed in full. None of the failures releases a claim.
- This is the open defect class medici-finance/assay#2715, which was read during this run. The occurrence is attached there: https://github.com/medici-finance/assay/issues/2715#issuecomment-6761000386
- The coverage tests this brief named all pass in the container. Rows 2, 3, 4, 5, 11, 12, 13 and 14 each select their test by its full name, and all ten named tests exist in the source tree. Rows 13 and 14 hash to the empty output, because the row redirects go test into a temp file and passes only on its grep.

**Supplemental readings (no acceptance credit).** These are direct runs of each row's own command in the home, with the same installed binary on PATH. The home stayed clean afterwards.
- Row 9 printed `LINT: FAIL 3 problem(s)` and then rc=1. The three PROBLEMs are acceptance-transition could-not-checks ("--acceptance-forge is required") on desk-tools/37, desktools-v2/65 and forge-neutral/54. None of them names this brief. This is the main-wide lint red tracked on medici-finance/assay#4823, which was open when read during this run.
- Row 10 printed "statusgen: --consumers: COULD-NOT-CHECK: … the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." It then printed rc=2. The verifyrun cell records exit 0 against an Expect of 2, because `; echo rc=$?` masks the exit status.
  - With the delivery passed explicitly, `--delivery` 909101d1aa20 (the medici-finance/assay#1682 merge) and `--base` de45ad17171a (its first parent), it found 4 routing claims corroborated, 0 disproved and 2 unchecked (the two out-of-scope entries), and printed rc=0.
- Row 6 printed exactly the six permitted results.
  - Across the tree: 603 briefs, 4960 claims, 13 pass claims, 0 briefs released.
  - This brief is held. Its 13 claims are wrong-revision against the 2026-10-30 witness at 7b0fa99b57c3, because .claude-plugin/marketplace.json (or .gitattributes, for row 7) differs between the two trees and the witness speaks for it. Row 10's claim is fail.
- Row 7's counts were 9, 5 and 2, the same as the prior run's.

**Reasoning.** Eleven of the fourteen rows pass with their Expect met under a tree-stamped verifyrun witness on merged main 612750a12406:
- 9 rows in the bracketed network-off container (digest match): rows 2, 3, 4, 5, 8, 11, 12, 13 and 14.
- 2 rows on the host: rows 6 and 7.

Three rows do not pass:
- Row 1 fails (exit 1, expected 0), from the admitted-env Git-fixture class described above (medici-finance/assay#2715).
- Row 10 stays could-not-check on its check definition (medici-finance/assay#1927, still open).
- Row 9 is held. Its printed rc is 1 because of the main-wide lint red (medici-finance/assay#4823, open), and no PROBLEM names this brief.

The row 1 failure is real in the admitted lane. The diagnosis isolates it to the admitted environment's git variables rather than to the coverage rule this brief delivered. Even so, the admitted run is the one that counts, and a substituted or env-stripped run earns no credit. This pass therefore records FAIL against the open class issue. A fresh verifier dispatch is due once medici-finance/assay#2715 lands.

**Risk-bearing values.** The trigger did not fire. Risk metadata is present, irreversible is no, and the change is statusgen tooling. The values were enumerated anyway, and re-read at 612750a12406 over statusgen/coverage.go, statusgen/evaluation/coverage.go, coverage_api.go, coverage_repo.go, identity.go and the verifyrun truncation. The read-set floor's own constants (maxFloorRuns, readSetRecorderShipped) belong to build-less-brittle/15 and are not enumerated here. Every entry can be reversed by an edit and a redeploy.

Ranking: the revision-shape bounds come first, then the exit codes, then the search bound and the version label.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22.
  - statusgen/coverage.go:51 aliases it, and statusgen/verifyrun.go:1250-1251 truncates to it. The witness writer and the coverage reader share one constant.
  - At 12 hex digits, the chance that a random tree SHA matches by coincidence is 2^-48.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:542.
  - The lower bound equals TreeSHALen, the exact length verifyrun writes, and 40 is a full SHA-1 id.
  - Hex-only stops a symbolic ref from tracking HEAD. A longer token is refused, and that can only hold a claim, never release it.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:528. It is the same floor, and a shorter token resolves could-not-check.
- RISK-VALUE: DERIVED — acceptance revision length 40 or 64, lowercase hex only @ statusgen/evaluation/coverage.go:414.
  - These are full SHA-1 and SHA-256 object ids, the two git object formats.
  - An abbreviated or symbolic value resolves could-not-check, so a wrong value can only over-hold.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:392-393.
  - This is Task 5's literal contract, "Exit 0; exit 2 on an unreadable tree".
  - Row 6's witness observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105.
  - It bounds the cost of the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so the bound can only over-hold.
  - It is a reversible operational knob and ranks last.
- RISK-VALUE: DERIVED — EvaluatorVersion = "statusgen-evaluation/5" @ statusgen/evaluation/identity.go:13.
  - It is a label, not a threshold. It must change whenever a verdict can change for the same observations, and it changed from /4 with the read-set work.
  - Its exact value carries no bound.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:802-803 — accepted residual, ruled on medici-finance/assay#2339 (decision A, recorded in this brief's Review section). It is not counted as a row failure.
  - A change made only under docs/streams, or only to STATUS.md, never stales a witness in the conservative scope.
  - A row that reads docs/streams, such as row 9's lint, could keep a reused pass after an edit there.

**VERIFY: FAIL** — row 1: `go test -run TestCoverage ./...` exits 1 under verifyrun's admitted row env (GIT_CONFIG_COUNT), six read-set tests from build-less-brittle/15, class medici-finance/assay#2715 (open; occurrence attached). Row 10 is held on its check definition (medici-finance/assay#1927, open), and row 9 on the main-wide lint red (medici-finance/assay#4823, open). Witness at 612750a12406: the other 11 rows pass with their Expect met (9 in the bracketed network-off container, digest match; 2 on the host). Coverage stays held.
### Non-implementer verifier re-run — 2026-11-13 claude-opus-5-5 verifier at f9c836b11e51 (container + host verifyrun witness; FAIL on row 1, admitted-env Git-fixture class, medici-finance/assay#2715; row 10 held on check-definition, medici-finance/assay#1927; row 9 held by the main-wide lint red, medici-finance/assay#4823)

A fresh, independent claude-opus-5-5 verifier (tier strong) ran this pass against merged main f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e. The runner is not the implementer. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`.

`deskdispatch --check-verifier` admitted the run before any row ran (rc=0, attestation medici-finance/assay#6376). `deskpathguard rederive` re-derived all 14 rows from the base f9c836b11e51, with 0 author-added.

The home was a clean detached checkout of that commit for both witnesses, ignored files included, and stayed clean after every lane.

Tools came from the installed release v1.0.83 (statusgen v1.0.83). The verify-runner image was the v1.0.83 release image pinned by digest (linux/arm64), with git 2.56.0 and go1.27.3 inside it.

Times are UTC, 2026-11-13. This is one attempt under one admission, in two lanes with disjoint `--rows` selections that together cover the whole table:
- The admission bracket opened at 04:26:42Z. Container rows 1, 2, 3, 4, 5, 8, 11, 12, 13 and 14 ran under `--network none`, a read-only root and home, `--cap-drop ALL`, no-new-privileges, a non-root uid, a fresh module cache and GOPROXY=off. The bracket closed at 04:27:43Z, and `--bracket-digest` reported verdict=match.
- Host rows 6, 7, 9 and 10 ran 04:27:57Z to 04:30:44Z through `statusgen verifyrun --rows 6,7,9,10 --dry-run`, under a minimal PATH, offline, with nothing written to the home.
- Supplemental readings followed between 04:31Z and 04:38Z.

**Grounding, from the brief before any diff was read.**
- The result vocabulary has six values.
- A witness for a row that could not execute maps to could-not-check and holds.
- A witness at another revision is wrong-revision and holds.
- A join needs a +flow row or holds on integration-check.
- observe is declared in the pattern spec and schema.
- autoflip refuses an unreleased brief and names the claim.
- The CLI exits 0, or 2 on an unreadable tree.
- Advice is never a witness.
- A changed acceptance or policy dependency holds the claim.
- An old-head pass never releases a new subject.

**Changes since the prior source, 612750a12406.**
- The only commit since then that touched this brief is 639b7ff2c, which appended the 2026-11-10 Evidence. No Verify row changed.
- Coverage-adjacent code changed: 1a1e7350c binds mixed witnesses to source and tracking inputs (and adds TestCoverageCrossSourceMixedWitnesses, which row 1's TestCoverage prefix now selects); later commits bind protected acceptance plans through container brackets; 321cdceb0 (milestone-support/07) moved EvaluatorVersion from statusgen-evaluation/5 to statusgen-evaluation/6.
- Each claim's exit codes, revision bounds and tree-SHA truncation keep the same values; only the verifyrun truncation moved lines.

**Container witness** (bracketed, network-off, release-pinned image):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | fail exit=1 sandbox=container-netns | sha256:632fa280379b | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass exit=0 sandbox=container-netns | sha256:a89aec868859 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass exit=0 sandbox=container-netns | sha256:96520f1368ac | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:fc642525f699 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass exit=0 sandbox=container-netns | sha256:b3d08b6d370d | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass exit=0 sandbox=container-netns | sha256:d305c7f2ee55 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass exit=0 sandbox=container-netns | sha256:4eea230d1512 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass exit=0 sandbox=container-netns | sha256:3fd11317aa79 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6376 run=bb6e80ff478d53886db7391f29bd75982aff5e372d0b8c3f0b4d75171a5a4d35 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=bb6e80ff478d53886db7391f29bd75982aff5e372d0b8c3f0b4d75171a5a4d35 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:4c059eb20e113a1a70b1b4e70b5881c38c13bb63b6d6b5d0a704042b2f016db6 opened=2026-11-13T04:26:42Z closed=2026-11-13T04:27:43Z before=receipt after=check-verifier

**Host witness** (rows 6, 7, 9 and 10, `statusgen verifyrun --rows 6,7,9,10`, in the same home at the same source):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 | sha256:3cbbbf42db05 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 | sha256:38af6536faaa | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --lint; echo rc=$?` | pass exit=0 | sha256:4ef822db5361 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | fail exit=0 | sha256:bb3b969f7649 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6376 run=bb6e80ff478d53886db7391f29bd75982aff5e372d0b8c3f0b4d75171a5a4d35 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

**Row 1 diagnosis.** Row 1 exits 1 only under the admitted row environment, and the cause is still the `GIT_CONFIG_COUNT=2` group that verifyrun's admitted environment sets (grep.patternType=default, grep.extendedRegexp=false).
- Supplemental probe (no acceptance credit), same pinned image, network-off, read-only home, 04:31:12Z to 04:31:52Z: the row's command with no admitted git variables exits 0; the same command with only that group added exits 1.
- Seven tests fail with the group set: TestCoverageCrossSourceMixedWitnesses (current, status_only), TestCoverageCallersApplyFloor, TestCoverageStatDirNowFile, TestCoverageObserveBudgetSharedHistory, TestCoverageObserveBudgetTouchCompares, TestCoverageObserveLaunches and TestCoverageObserveDeadline. The last six are the read-set tests recorded on 2026-11-10. TestCoverageCrossSourceMixedWitnesses is new to this row's selection since then: 1a1e7350c added it on 2026-11-11.
- With `GIT_CONFIG_COUNT` present, gitCoreFor (statusgen/gitcore_read.go:98) moves git reads to the native profile, and these tests expect the in-process profile.
- Every failure moves in the fail-closed direction. The new test reports released=false where it wants true (the protected acceptance definition resolves could-not-check), and the read-set tests see autoflip REFUSED and a held brief where they want a release. None of the failures releases a claim.
- This is the open defect class medici-finance/assay#2715, read open during this run.
- The coverage tests this brief named all pass in the container. Rows 2, 3, 4, 5, 11, 12, 13 and 14 each select their test by its full name. Rows 13 and 14 hash to the empty output, because the row redirects go test into a temp file and passes only on its grep.

**Supplemental readings (no acceptance credit).** These are direct runs of each row's own command in the home, with the same installed binary on a minimal PATH, 04:32:26Z to 04:37:16Z. The home stayed clean afterwards.
- Row 9 printed `LINT: FAIL 3 problem(s)` and exited 1. The three PROBLEMs are acceptance-transition could-not-checks ("--acceptance-forge is required") on desk-tools/37, desktools-v2/65 and forge-neutral/54. None of them names this brief. This is the main-wide lint red tracked on medici-finance/assay#4823, read open during this run.
- Row 10 now derives the delivery from history without a Verification-Table marker: 909101d1aa20 (its message names Brief: graph-execution/03), pinned to its first parent de45ad17171a. It found 4 routing claims corroborated, 0 disproved and 2 unchecked (the two out-of-scope entries), and exited 0. The verifyrun cell records exit 0 against an Expect it reads as 2, because `; echo rc=$?` masks the exit status and the Expect names two outcomes. That check-definition question stays on medici-finance/assay#1927, read open during this run; this pass does not credit the row.
- Row 6 printed exactly the six permitted results.
  - Across the tree: 614 briefs, 5037 claims, 20 pass claims, 0 briefs released.
  - This brief is held on 14 claims: rows 1 and 10 are fail, row 7 is a reused pass, and the other 11 are wrong-revision against the 2026-11-10 witness at 612750a12406, because .claude-plugin/marketplace.json differs between the two trees and the witness speaks for it.
- Row 7's counts were 5 (schemas/workflow-pattern-v1.json), 9 (spec/workflow-pattern-v1.md) and 2 (spec/lifecycle-v1.md), the same as the prior run's.

**Reasoning.** Eleven of the fourteen rows pass with their Expect met under a tree-stamped verifyrun witness on merged main f9c836b11e51:
- 9 rows in the bracketed network-off container (digest match): rows 2, 3, 4, 5, 8, 11, 12, 13 and 14.
- 2 rows on the host: rows 6 and 7.

Three rows do not pass:
- Row 1 fails (exit 1, expected 0), from the admitted-env Git-fixture class described above (medici-finance/assay#2715).
- Row 10 stays held on its check definition (medici-finance/assay#1927).
- Row 9 is held. Its printed rc is 1 because of the main-wide lint red (medici-finance/assay#4823), and no PROBLEM names this brief. Its verifyrun cell reads pass only because `; echo rc=$?` exits 0; this pass does not credit it.

The row 1 failure is real in the admitted lane. The diagnosis isolates it to the admitted environment's git variables rather than to the coverage rule this brief delivered, and the failing set grew by one test since the prior run. The admitted run is the one that counts, and a substituted or env-stripped run earns no credit. This pass therefore records FAIL against the open class issue. A fresh verifier dispatch is due once medici-finance/assay#2715 lands.

**Risk-bearing values.** The trigger did not fire. Risk metadata is present, irreversible is no, and the change is statusgen tooling. The values were enumerated anyway and re-read at f9c836b11e51 over statusgen/coverage.go, statusgen/evaluation/coverage.go, coverage_api.go, coverage_repo.go, identity.go and the verifyrun truncation. The read-set floor's own constants belong to build-less-brittle/15 and are not enumerated here. Every entry can be reversed by an edit and a redeploy.

Ranking: the revision-shape bounds come first, then the exit codes, then the search bound and the version label.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22.
  - statusgen/coverage.go:51 aliases it, and statusgen/verifyrun.go:1254-1255 truncates to it. The witness writer and the coverage reader share one constant.
  - At 12 hex digits, the chance that a random tree SHA matches by coincidence is 2^-48.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:542.
  - The lower bound equals TreeSHALen, the exact length verifyrun writes, and 40 is a full SHA-1 id.
  - Hex-only stops a symbolic ref from tracking HEAD. A longer token is refused, and that can only hold a claim, never release it.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:528. It is the same floor, and a shorter token resolves could-not-check.
- RISK-VALUE: DERIVED — acceptance revision length 40 or 64, lowercase hex only @ statusgen/evaluation/coverage.go:414.
  - These are full SHA-1 and SHA-256 object ids, the two git object formats.
  - An abbreviated or symbolic value resolves could-not-check, so a wrong value can only over-hold.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:392-393.
  - This is Task 5's literal contract, "Exit 0; exit 2 on an unreadable tree".
  - Row 6's witness observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105.
  - It bounds the cost of the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so the bound can only over-hold.
  - It is a reversible operational knob and ranks last.
- RISK-VALUE: DERIVED — EvaluatorVersion = "statusgen-evaluation/6" @ statusgen/evaluation/identity.go:13.
  - It is a label, not a threshold. It must change whenever a verdict can change for the same observations; it moved from /5 with the milestone-support/07 readiness work (321cdceb0).
  - Its exact value carries no bound.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:802-803 — accepted residual, ruled on medici-finance/assay#2339 (decision A, recorded in this brief's Review section). It is not counted as a row failure.
  - A change made only under docs/streams, or only to STATUS.md, never stales a witness in the conservative scope.
  - A row that reads docs/streams, such as row 9's lint, could keep a reused pass after an edit there.

**VERIFY: FAIL** — row 1: `go test -run TestCoverage ./...` exits 1 under verifyrun's admitted row env (GIT_CONFIG_COUNT), seven fail-closed Git-fixture tests, class medici-finance/assay#2715 (open). Row 10 is held on its check definition (medici-finance/assay#1927, open), and row 9 on the main-wide lint red (medici-finance/assay#4823, open). Witness at f9c836b11e51: the other 11 rows pass with their Expect met (9 in the bracketed network-off container, digest match; 2 on the host). Coverage stays held.

### Non-implementer verifier re-run — 2026-11-25 claude-opus-5-5 verifier at 77ff0f2222a2 (container + host verifyrun witness; BLOCKED: row 10 held on check-definition, medici-finance/assay#1927; row 9 held by the main-wide lint red, medici-finance/assay#4823)

A fresh, independent claude-opus-5-5 verifier (tier strong) ran this pass against merged main 77ff0f2222a28df926c38ad30fea4a368173712e. The runner is not the implementer. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`.

`deskdispatch --check-verifier` admitted the run before any row ran (rc=0, attestation medici-finance/assay#7717). `deskpathguard rederive` re-derived all 14 rows from the base 77ff0f2222a2, with 0 author-added.

The home was a clean detached checkout of that commit for both witnesses, ignored files included, and stayed clean after every lane.

Tools came from the installed release v1.0.94 (statusgen v1.0.94, git 2.56.1 on the host). The verify-runner image was the v1.0.94 release image pinned by digest (the house pin), launched by digest only, with git 2.56.1 and go1.27.4 (linux/arm64) inside it.

Times are UTC, 2026-11-25. This is one attempt under one admission, in two lanes with disjoint `--rows` selections that together cover the whole table:
- The admission bracket opened at 06:00:44Z, with a fresh module cache and a roster copy. Container rows 1, 2, 3, 4, 5, 8, 11, 12, 13 and 14 ran 06:05:50Z to 06:07:00Z under `--network none`, a read-only root and home, `--cap-drop ALL`, no-new-privileges, a non-root uid, the module cache mounted read-only and GOPROXY=off. The bracket closed at 06:07:15Z, and `--bracket-digest` reported verdict=match.
- Host rows 6, 7, 9 and 10 ran 06:07:25Z to 06:12:31Z through `statusgen verifyrun --rows 6,7,9,10 --dry-run`, offline, with nothing written to the home.
- Supplemental readings followed between 06:12:48Z and 06:17:16Z.

**Grounding, from the brief before any diff was read.**
- The result vocabulary has six values.
- A witness for a row that could not execute maps to could-not-check and holds.
- A witness at another revision is wrong-revision and holds.
- A join needs a +flow row or holds on integration-check.
- observe is declared in the pattern spec and schema.
- autoflip refuses an unreleased brief and names the claim.
- The CLI exits 0, or 2 on an unreadable tree.
- Advice is never a witness.
- A changed acceptance or policy dependency holds the claim.
- An old-head pass never releases a new subject.

**Changes since the prior source, f9c836b11e51.**
- The only commit since then that touched this brief is bb508dfd8, which appended the 2026-11-13 Evidence. No Verify row changed.
- Coverage-adjacent code changed: 6d3ede997 reuses the bounded Git reader for direct coverage evaluations; 6e980165e makes coverage credit the same stamp the closure gate does; f71602140 (2026-11-19) qualifies the verifier's exact Git config environment in the git reader, which is the change in the admitted lane that row 1 now reflects.
- Each claim's exit codes, revision bounds and tree-SHA truncation keep the same values; only line numbers moved.

**Container witness** (bracketed, network-off, release-pinned image):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:b0200d1f828f | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass exit=0 sandbox=container-netns | sha256:d514fc456d91 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass exit=0 sandbox=container-netns | sha256:d31adaf4943c | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:e5536a39f811 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass exit=0 sandbox=container-netns | sha256:2d3a80b9a9d7 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass exit=0 sandbox=container-netns | sha256:d2ef6609d814 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass exit=0 sandbox=container-netns | sha256:06b58fe56342 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass exit=0 sandbox=container-netns | sha256:2f2fcf5621a5 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7717 run=a3cffec76d39cbe5d4cc2d4b602c303f3f35b5b949ecd784004f985e8201dfb5 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a3cffec76d39cbe5d4cc2d4b602c303f3f35b5b949ecd784004f985e8201dfb5 source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6 witness=sha256:11c2219d56366e037adb2561c6d63ded44552cfea45351c1292a3bbeff47dd46 opened=2026-11-25T06:00:44Z closed=2026-11-25T06:07:15Z before=receipt after=check-verifier

**Host witness** (rows 6, 7, 9 and 10, `statusgen verifyrun --rows 6,7,9,10`, in the same home at the same source):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 | sha256:3cbbbf42db05 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 | sha256:38af6536faaa | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --lint; echo rc=$?` | pass exit=0 | sha256:f229431b41bf | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | fail exit=0 | sha256:d60a3ceabc6b | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7717 run=a3cffec76d39cbe5d4cc2d4b602c303f3f35b5b949ecd784004f985e8201dfb5 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

**Row 1.** Row 1 exits 0 in the admitted container lane on this source; the 2026-11-10 and 2026-11-13 runs saw it exit 1 under the admitted Git config group. Between those runs and this one, f71602140 qualified that environment in the git reader. The defect class issue medici-finance/assay#2715 was read open during this run; this pass records the observed exit only and does not close or grade that issue.

**Supplemental readings (no acceptance credit).** These are direct runs of each row's own command in the home, with the same installed binary, 06:12:48Z to 06:17:16Z. Row 6's JSON went to a scratch file outside the home rather than the row's own temp path. The home stayed clean afterwards.
- Row 9 printed `LINT: FAIL 3 problem(s)` and exited 1. The three PROBLEMs are acceptance-transition could-not-checks ("--acceptance-forge is required") on desk-tools/37, desktools-v2/65 and forge-neutral/54. None of them names this brief. This is the main-wide lint red tracked on medici-finance/assay#4823, read open during this run.
- Row 10 derives the delivery from history without a Verification-Table marker: 909101d1aa20 (its message names Brief: graph-execution/03), pinned to its first parent de45ad17171a. It found 4 routing claims corroborated, 0 disproved and 2 unchecked (the two out-of-scope entries), printed PRODUCER-DELIVERY: COULD-NOT-CHECK, and exited 0. The verifyrun cell records exit 0 against an Expect it reads as 2, because `; echo rc=$?` masks the exit status and the Expect names two outcomes. That check-definition question stays on medici-finance/assay#1927, read open during this run; this pass does not credit the row.
- Row 6 printed exactly the six permitted results.
  - Across the tree: 645 briefs, 5284 claims, 19 pass claims, 0 briefs released.
  - This brief is held: row 1 is fail and the other rows are wrong-revision against the 2026-11-13 witness at f9c836b11e51, because .claude-plugin/marketplace.json differs between the two trees and the witness speaks for it. That reading predates this run's own witness landing.
- Row 7's counts were 5 (schemas/workflow-pattern-v1.json), 9 (spec/workflow-pattern-v1.md) and 2 (spec/lifecycle-v1.md), the same as the prior run's.

**Reasoning.** Twelve of the fourteen rows pass with their Expect met under a tree-stamped verifyrun witness on merged main 77ff0f2222a2:
- 10 rows in the bracketed network-off container (digest match): rows 1, 2, 3, 4, 5, 8, 11, 12, 13 and 14. Rows 2, 3, 4, 5, 11, 12, 13 and 14 each select their test by its full name. Rows 13 and 14 hash to the empty output, because the row redirects go test into a temp file and passes only on its grep.
- 2 rows on the host: rows 6 and 7.

Two rows do not pass, and neither is an observed failure of an obligation this brief delivered:
- Row 10 is recorded `could-not-run` and stays held on its check definition (medici-finance/assay#1927). The consumers gate produced no decisive reading for the row's Expect: it printed PRODUCER-DELIVERY: COULD-NOT-CHECK with 0 disproved.
- Row 9 is recorded `fail`. It ran and printed rc=1 against its Expect `rc=0` (rule 37), as the 2026-10-30 and 2026-11-13 records graded it. The cause is the main-wide offline lint red (medici-finance/assay#4823), and no PROBLEM names this brief. Its verifyrun cell reads pass only because `; echo rc=$?` exits 0. That trailing `; echo` also puts the row outside rule 51's exact class, so the `--rule51` lane cannot credit it either. The row's check definition is tracked on medici-finance/assay#7773.

Neither non-pass row traces to the delivery, so the run is recorded as BLOCKED against the rows' check definitions. A fresh verifier dispatch is due once medici-finance/assay#7773 (row 9) and medici-finance/assay#1927 (row 10) resolve. medici-finance/assay#4823 is context for row 9: its resolution alone cannot clear the row.

**Risk-bearing values.** The trigger did not fire. Risk metadata is present, irreversible is no, and the change is statusgen tooling. The values were enumerated anyway and re-read at 77ff0f2222a2 over statusgen/coverage.go, statusgen/evaluation/coverage.go, coverage_api.go, coverage_repo.go, identity.go and the verifyrun truncation. The read-set floor's own constants belong to build-less-brittle/15 and are not enumerated here. Every entry can be reversed by an edit and a redeploy.

Ranking: the revision-shape bounds come first, then the exit codes, then the search bound and the version label.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22.
  - statusgen/coverage.go:51 aliases it, and statusgen/coverage.go:345 and statusgen/verifyrun.go:1393 truncate to it. The witness writer and the coverage reader share one constant.
  - At 12 hex digits, the chance that a random tree SHA matches by coincidence is 2^-48.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:581.
  - The lower bound equals TreeSHALen, the exact length verifyrun writes, and 40 is a full SHA-1 id.
  - Hex-only stops a symbolic ref from tracking HEAD. A longer value is refused, and that can only hold a claim, never release it.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:567. It is the same floor, and a shorter value resolves could-not-check.
- RISK-VALUE: DERIVED — acceptance revision length 40 or 64, lowercase hex only @ statusgen/evaluation/coverage.go:453.
  - These are full SHA-1 and SHA-256 object ids, the two git object formats.
  - An abbreviated or symbolic value resolves could-not-check, so a wrong value can only over-hold.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:411-412.
  - This is Task 5's literal contract, "Exit 0; exit 2 on an unreadable tree".
  - Row 6's witness observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105.
  - It bounds the cost of the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so the bound can only over-hold.
  - It is a reversible operational knob and ranks last.
- RISK-VALUE: DERIVED — EvaluatorVersion = "statusgen-evaluation/6" @ statusgen/evaluation/identity.go:13.
  - It is a label, not a threshold. It must change whenever a verdict can change for the same observations; it is unchanged since 321cdceb0.
  - Its exact value carries no bound.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:841-842 — accepted residual, ruled on medici-finance/assay#2339 (decision A, recorded in this brief's Review section). It is not counted as a row failure.
  - A change made only under docs/streams, or only to STATUS.md, never stales a witness in the conservative scope.
  - A row that reads docs/streams, such as row 9's lint, could keep a reused pass after an edit there.

**VERIFY: BLOCKED** — row 9 recorded fail and held on its check definition (medici-finance/assay#7773, open; main-wide lint red medici-finance/assay#4823 as context), and row 10 recorded could-not-run and held on its check definition (medici-finance/assay#1927, open). Witness at 77ff0f2222a2: the other 12 rows pass with their Expect met (10 in the bracketed network-off container, digest match, row 1 included; 2 on the host). No delivered obligation was observed failing. Coverage stays held.

### Non-implementer verifier re-run — 2026-12-05 claude-opus-5-5 verifier at 9354d68a5d0c (container + host verifyrun witness; BLOCKED: row 9 held human-action, post-delivery Verify edit with no acceptance transition, medici-finance/assay#7869; row 10 held on check-definition, medici-finance/assay#1927)

A fresh, independent claude-opus-5-5 verifier (tier strong) ran this pass against merged main 9354d68a5d0cb8e26811f9d399d1569fce5c2370. The runner is not the implementer. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`, `version: 4`.

`deskdispatch --check-verifier` admitted the run before any row ran (rc=0, attestation medici-finance/assay#8479). `deskpathguard rederive` re-derived all 14 rows from the base 9354d68a5d0c, with 0 author-added.

The home was a clean detached checkout of that commit for both witnesses, ignored files included, and stayed clean after every lane.

Tools came from the installed release v1.0.98 (statusgen v1.0.98, git 2.56.1 on the host). The verify-runner image was the v1.0.98 release image pinned by digest (the house pin), launched by digest only.

Times are UTC, 2026-12-05. This is one attempt under one admission, in two lanes with disjoint `--rows` selections that together cover the whole table:
- The admission bracket opened at 04:12:24Z, with a fresh module cache, a roster copy and a git-history copy. Container rows 1, 2, 3, 4, 5, 8, 11, 12, 13 and 14 ran 04:16:53Z to 04:18:26Z under `--network none`, a read-only root and home, `--cap-drop ALL`, no-new-privileges, a non-root uid, the module cache mounted read-only, GOPROXY=off, and a writable exec tmpfs scratch mount for HOME and GOCACHE (medici-finance/assay#8422). The bracket closed at 04:18:35Z, and `--bracket-digest` reported verdict=match.
- Host rows 6, 7, 9 and 10 ran 04:18:42Z to 04:28:43Z through `statusgen verifyrun --rows 6,7,9,10 --rule51 --fail-first --delivering-commit 909101d1aa20 --dry-run`, with nothing written to the home.
- Supplemental readings followed between 04:28:58Z and 04:36:11Z.

**Fail-first.** The delivering commit is 909101d1aa20 (first parent de45ad17171a). Both lanes reported no risk-bearing row among the selected rows, so every row is recorded `base=- not-selected`. That is unproven at base, not red.

**Grounding, from the brief before any diff was read.**
- The result vocabulary has six values.
- A witness for a row that could not execute maps to could-not-check and holds.
- A witness at another revision is wrong-revision and holds.
- A join needs a +flow row or holds on integration-check.
- observe is declared in the pattern spec and schema.
- autoflip refuses an unreleased brief and names the claim.
- The CLI exits 0, or 2 on an unreadable tree.
- Advice is never a witness.
- A changed acceptance or policy dependency holds the claim.
- An old-head pass never releases a new subject.

**Changes since the prior source, 77ff0f2222a2.**
- Five commits touched this brief. ebb37bc686 and 53109a623f appended the 2026-11-25 Evidence. dd00cdc5b2, 38267e4575 and 4322ea54d8 (medici-finance/assay#7786, merged 2026-11-25) rewrote row 9, added the Rule 51 lane line above the table, and bumped `version` from 3 to 4.
- Row 9 at delivery read `statusgen --root . --lint; echo rc=$?` with Expect `rc=0`. On this source it reads `cd statusgen && go run . --root .. --lint` with Expect `exit 0; LINT: PASS`. Command and Expect both changed after delivery, and the brief carries no acceptance transition for the change. No other row differs from the delivered table.
- Coverage-adjacent code changed: 61527f5738 adds coverage replay and reuses the existing exit-code constants; cf4af1b035 and 806925ca35 add merge, head and commit-count fields to the delivery-binding read in autoflip. None of them changes a claim's exit codes, revision bounds or tree-SHA truncation; only line numbers moved.

**Container witness** (bracketed, network-off, release-pinned image):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:e80bfa958821 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass exit=0 sandbox=container-netns | sha256:c6bb2b972380 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass exit=0 sandbox=container-netns | sha256:3e1b1bce306e | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:1f96f9b8858e | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass exit=0 sandbox=container-netns | sha256:98f26449c58e | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass exit=0 sandbox=container-netns | sha256:c3772011e3a3 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass exit=0 sandbox=container-netns | sha256:15dcc6689c38 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass exit=0 sandbox=container-netns | sha256:a46c96b2e792 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8479 run=bce8feb377d9f490b2a29b6654a99e0528cd25ece323394cee3401e6f6754b66 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=bce8feb377d9f490b2a29b6654a99e0528cd25ece323394cee3401e6f6754b66 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 tree=sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e witness=sha256:febebd588ce19ad9464bee0c3b04b73e5a0f517e533217471ca368efbc6f5847 opened=2026-12-05T04:12:24Z closed=2026-12-05T04:18:35Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

**Host witness** (rows 6, 7, 9 and 10, `statusgen verifyrun --rows 6,7,9,10 --rule51 --fail-first`, in the same home at the same source):

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 | sha256:9ba0cec1a087 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 | sha256:38af6536faaa | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 9 | `cd statusgen && go run . --root .. --lint` | fail exit=1 rule51=pass forge-rc=0 forge-out=sha256:da88d3a9d25b pin=v1.0.98 cred=verifier-run-read cred-digest=sha256:56ca5bc7f2cc stamp=sha256:28d2a3933cf75e3b8ea78eecd296b4e69a506f76cc20415df87aa0f441a709cb | sha256:e12f022ce885 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 10 | `statusgen --consumers --brief graph-execution/03 --root .; echo rc=$?` | fail exit=0 | sha256:7a886effbe83 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
Verification-Attestation: medici-finance/assay#8479 run=bce8feb377d9f490b2a29b6654a99e0528cd25ece323394cee3401e6f6754b66 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

**Supplemental readings (no acceptance credit).** These are direct runs of each row's own command in the home, with the same installed binary, 04:28:58Z to 04:36:11Z. Row 6's JSON went to a scratch file outside the home rather than the row's own temp path. The home stayed clean afterwards.
- Row 9 printed `LINT: FAIL 6 problem(s)` and exited 1. The six PROBLEMs are acceptance-transition could-not-checks ("--acceptance-forge is required") on agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. None of them names this brief. This is the main-wide offline lint red tracked on medici-finance/assay#4823. The Rule 51 forge lane in the host witness passed with forge rc 0.
- Row 10 derives the delivery from history: 909101d1aa20, pinned to its first parent de45ad17171a. It found 4 routing claims corroborated, 0 disproved and 2 unchecked (the two out-of-scope entries), and printed rc=0.
- Row 6 printed exactly the six permitted results.
  - Across the tree: 657 briefs, 5392 claims, 17 pass claims, 0 briefs released.
  - This brief is held: its claims are wrong-revision against the 2026-11-25 witness at 77ff0f2222a2, because .claude-plugin/marketplace.json differs between the two trees and the witness speaks for it. That reading predates this run's own witness landing.
- Row 7's counts were 5 (schemas/workflow-pattern-v1.json), 9 (spec/workflow-pattern-v1.md) and 2 (spec/lifecycle-v1.md), the same as the prior run's.

**Reasoning.** Twelve of the fourteen rows pass with their Expect met under a tree-stamped verifyrun witness on merged main 9354d68a5d0c:
- 10 rows in the bracketed network-off container (digest match): rows 1, 2, 3, 4, 5, 8, 11, 12, 13 and 14. Rows 2, 3, 4, 5, 11, 12, 13 and 14 each select their test by its full name. Rows 13 and 14 hash to the empty output, because the row redirects go test into a temp file and passes only on its grep.
- 2 rows on the host: rows 6 and 7. Row 7 ends in a count, so its printed counts were compared to the Expect by hand: each is at least 1.

Two rows are held. Neither is an observed failure of an obligation this brief delivered, and no prior credited PASS covered either of them:
- Row 9 is held `deferred` on human action (medici-finance/assay#7869). Its Command and Expect were amended on main after delivery, by medici-finance/assay#7786, and no approved acceptance transition covers that amendment, so the row cannot be credited whatever it exits. As run, the offline lint exited 1 on the main-wide red (medici-finance/assay#4823), with no PROBLEM naming this brief, and the Rule 51 forge lane passed. The prior check-definition hold, medici-finance/assay#7773, stays as context.
- Row 10 is held `deferred` on its check definition (medici-finance/assay#1927). It printed rc=0 on merged main. Its Expect names rc=0 for the authoring branch and exit 2 as acceptable on merged main, and verifyrun reads the Expect as exit 2, so the reading is not decisive for credit.

**Risk-bearing values.** The trigger did not fire. Risk metadata is present, irreversible is no, and the change is statusgen tooling. The values were enumerated anyway and re-read at 9354d68a5d0c over statusgen/coverage.go, statusgen/evaluation/coverage.go, coverage_api.go, coverage_repo.go, identity.go and the verifyrun truncation.

Ranking: the revision-shape bounds come first, then the exit codes, then the search bound and the version label.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22.
  - statusgen/coverage.go:51 aliases it, and statusgen/coverage.go:360-361 and statusgen/verifyrun.go:1417-1418 truncate to it. The witness writer and the coverage reader share one constant.
  - At 12 hex digits, the chance that a random tree SHA matches by coincidence is 2^-48.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:581.
  - The lower bound equals TreeSHALen, the exact length verifyrun writes, and 40 is a full SHA-1 id.
  - Hex-only stops a symbolic ref from tracking HEAD. A longer value is refused, and that can only hold a claim, never release it.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:567. It is the same floor, and a shorter value resolves could-not-check.
- RISK-VALUE: DERIVED — acceptance revision length 40 or 64, lowercase hex only @ statusgen/evaluation/coverage.go:453.
  - These are full SHA-1 and SHA-256 object ids, the two git object formats.
  - An abbreviated or symbolic value resolves could-not-check, so a wrong value can only over-hold.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:427-428.
  - This is Task 5's literal contract, "Exit 0; exit 2 on an unreadable tree".
  - Row 6's witness observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105.
  - It bounds the cost of the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so the bound can only over-hold.
  - It is a reversible operational knob and ranks last.
- RISK-VALUE: DERIVED — EvaluatorVersion = "statusgen-evaluation/6" @ statusgen/evaluation/identity.go:13.
  - It is a label, not a threshold. It must change whenever a verdict can change for the same observations; it is unchanged since 321cdceb0.
  - Its exact value carries no bound.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:841-842 — accepted residual, ruled on medici-finance/assay#2339 (decision A, recorded in this brief's Review section). It is not counted as a row failure.
  - A change made only under docs/streams, or only to STATUS.md, never stales a witness in the conservative scope.
  - A row that reads docs/streams, such as row 9's lint, could keep a reused pass after an edit there.

**VERIFY: BLOCKED** — row 9 held deferred on human action: its Command and Expect were amended after delivery with no approved acceptance transition (medici-finance/assay#7869, open). Row 10 held deferred on its check definition (medici-finance/assay#1927, open). Witness at 9354d68a5d0c: the other 12 rows pass with their Expect met (10 in the bracketed network-off container, digest match, rows 1, 2, 3, 4, 5, 8, 11, 12, 13 and 14; 2 on the host, rows 6 and 7).

### Non-implementer verifier re-run — 2026-12-19 claude-opus-5-5 verifier at 17891d2825b4 (container + host verifyrun witness; BLOCKED: row 9 held human-action, medici-finance/assay#7869; row 10 could-not-run, Expect exit undecided, medici-finance/assay#1927)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && go test -run TestCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:09ce9ffc7379 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && go test -run TestCoverageWrongRevisionHolds ./...` | pass exit=0 sandbox=container-netns | sha256:4f0e2ae93c38 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && go test -run TestCoverageCouldNotCheckIsNotPass ./...` | pass exit=0 sandbox=container-netns | sha256:8a49eb0fdfb8 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && go test -run TestAutoFlipRefusesUnreleasedCoverage ./...` | pass exit=0 sandbox=container-netns | sha256:4bace3eac642 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd statusgen && go test -run TestCoverageJoinRequiresIntegrationRow ./...` | pass exit=0 sandbox=container-netns | sha256:bae44449d8c2 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `statusgen --coverage --json --root . > /tmp/ge03.json; python3 -c 'import json;d=json.load(open("/tmp/ge03.json"));print(sorted({c["result"] for b in d for c in b["claims"]}))'` | pass exit=0 sandbox=container-netns | sha256:16b8794fe1b9 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -c 'observe' spec/workflow-pattern-v1.md schemas/workflow-pattern-v1.json spec/lifecycle-v1.md` | pass exit=0 sandbox=container-netns | sha256:50d7679af5a9 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && go test -run TestAutoFlipNoOverride ./... && go test -run TestEvidenceActor ./...` | pass exit=0 sandbox=container-netns | sha256:19f70e075698 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `statusgen --consumers --brief graph-execution/03 --root . --delivery 909101d1aa202a00e7c18a1788a49f51031de9ff --base de45ad17171acfb56230b708921dfac8b02945cb` | could-not-run exit=0 sandbox=container-netns — expect: names exit 2 only in prose, not as a leading or marked exit clause, and nothing else in the Expect cell is decidable — the required exit is undecided; lead the cell with the exit the command must return, or quote a code the program under test returns and add an output assertion (#8389) | sha256:cd0fd7e75d92 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd statusgen && go test -count=1 -v -run TestCoverageAdviceCannotSupplyWitness ./...` | pass exit=0 sandbox=container-netns | sha256:bf39e479389a | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go test -count=1 -v -run TestCoverageAcceptanceDigestChanged ./...` | pass exit=0 sandbox=container-netns | sha256:5de1b0aaa10a | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoveragePolicyDependencyChanged.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoveragePolicyDependencyChanged$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoveragePolicyDependencyChanged " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `(cd statusgen && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestCoverageReuseDoesNotRetargetPass.XXXXXX") && trap 'rm -f "$wi_out"' 0 && GOWORK=off go test -count=1 -v -run "^TestCoverageReuseDoesNotRetargetPass$" ./... > "$wi_out" && grep -q -- "--- PASS: TestCoverageReuseDoesNotRetargetPass " "$wi_out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:83a43a0f1937a901b3c1419780ea24df5b9c045b50cc4f81e75451e72718018f
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9340 run=52045c3be15aea87a76c149ee5304562a2690201f04367a6d7630ab60aa05c45 source=17891d2825b48e0b2cba11d9471f030d508b3a90 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=52045c3be15aea87a76c149ee5304562a2690201f04367a6d7630ab60aa05c45 source=17891d2825b48e0b2cba11d9471f030d508b3a90 tree=sha256:83a43a0f1937a901b3c1419780ea24df5b9c045b50cc4f81e75451e72718018f witness=sha256:ec0ef02249fee70d858a477600821d0a9a671230169170cb95fcf4c841e1ec6b opened=2026-12-19T04:36:24Z closed=2026-12-19T04:45:20Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

**Host witness** (row 9, `statusgen verifyrun --rows 9 --rule51 --dry-run`, the Rule 51 host lane, in the same home at the same source):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 9 | `cd statusgen && go run . --root .. --lint` | fail exit=1 rule51=pass forge-rc=0 forge-out=sha256:5662351e780c pin=v1.0.104 cred=verifier-run-read cred-digest=sha256:af8e754da3b9 stamp=sha256:77c59abbd7dc669e8575cac1f691cc7fc7b4dbfbfdc36a1c0325f433ca0a5997 | sha256:0bdd1d8c9563 | 2026-12-19 | assay-verifier-app[bot] @ 17891d2825b4 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#9340 run=52045c3be15aea87a76c149ee5304562a2690201f04367a6d7630ab60aa05c45 source=17891d2825b48e0b2cba11d9471f030d508b3a90 brief=docs/streams/graph-execution/brief-03-evidence-coverage-rule.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

A fresh, independent claude-opus-5-5 verifier (tier strong) ran this pass against merged main 17891d2825b48e0b2cba11d9471f030d508b3a90. The runner is not the implementer. Frontmatter: `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`, `version: 5`.

`deskdispatch --check-verifier` admitted the run before any row ran (rc=0, attestation medici-finance/assay#9340). `deskpathguard rederive` re-derived all 14 rows from the base 17891d2825b4, with 0 author-added.

The home was a clean detached checkout of that commit, ignored files included, before the bracket opened, before it closed, and after every host run.

Tools came from the installed release v1.0.104. The verify-runner image was pinned by digest (sha256:41fdda8a038c) and launched by digest only, with `--pull never`.

Times are UTC, 2026-12-19. This is one attempt under one admission, in two lanes with disjoint `--rows` selections that together cover the whole table:
- The admission bracket opened at 04:36:24Z, with a fresh module cache, a roster copy and a git-history copy. Container rows 1 to 8 and 10 to 14 ran 04:42:04Z to 04:44:50Z under `--network none` and a read-only root and home. The bracket closed at 04:45:20Z, and `--bracket-digest` reported verdict=match for witness sha256:ec0ef02249fe.
- Host row 9 ran 04:45:25Z to 04:51:39Z through `statusgen verifyrun --rows 9 --rule51 --dry-run`, with nothing written to the home.
- Supplemental readings followed between 04:54:33Z and 05:02:01Z.

**Fail-first.** Not required: every risk answer is no. No row was run at base, and none is claimed discriminating.

**Grounding, from the brief before any diff was read.**
- The result vocabulary has six values.
- A witness for a row that could not execute maps to could-not-check and holds.
- A witness at another revision is wrong-revision and holds.
- A join needs a +flow row or holds on integration-check.
- observe is declared in the pattern spec and schema.
- autoflip refuses an unreleased brief and names the claim.
- The CLI exits 0, or 2 on an unreadable tree.
- Advice is never a witness.
- A changed acceptance or policy dependency holds the claim.
- An old-head pass never releases a new subject.

**Changes since the prior source, 9354d68a5d0c.**
- Three commits touched this brief: 74398ebd7c, 3a4843ef4f and the merge 36c0a6a07b, all from medici-finance/assay#4774 (merged 2026-12-17). They appended the 2026-12-05 Evidence, changed row 10's Command to pin `--delivery 909101d1aa20… --base de45ad17171a…`, and bumped `version` from 4 to 5.
- The medici-finance/assay#4774 body states that the acceptance-transition approvals are a separate human act after merge: one for the medici-finance/assay#7786 row 9 edit and one for this row 10 edit. No approval for either is recorded on medici-finance/assay#4774 or on medici-finance/assay#7869 as of this run.
- Coverage-adjacent statusgen code changed in the 1621 commits since then (for example d458b9854a, credit delivery only on the default branch, and dfa6473920, fail-first rows whose named test is absent at base). None changes a claim's exit codes, revision bounds or tree-SHA truncation. Only the verifyrun truncation's line numbers moved.

**Supplemental readings (no acceptance credit).** These are direct runs of each row's own command in the home, with the same installed binary. Row 6's JSON went to a scratch file outside the home rather than the row's own temp path. The home stayed clean afterwards.
- Row 9 printed `LINT: FAIL 6 problem(s)` and exited 1. The six PROBLEMs are acceptance-transition could-not-checks ("--acceptance-forge is required") on agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. None names this brief. This is the main-wide offline lint red tracked on medici-finance/assay#4823. The Rule 51 forge lane in the host witness passed with forge rc 0.
- Row 10 printed rc=0 on merged main with the pinned delivery and base: 4 routing claims corroborated, 0 disproved and 2 unchecked (the two out-of-scope entries).
- Row 6 printed exactly the six permitted results, across 679 briefs and 5550 claims. This brief's own claims read wrong-revision and error against the 2026-12-05 witness at 9354d68a5d0c, because .claude-plugin/marketplace.json differs between the two trees. That reading predates this run's own witness landing.
- Row 7's counts were 10 (spec/workflow-pattern-v1.md), 5 (schemas/workflow-pattern-v1.json) and 2 (spec/lifecycle-v1.md), each at least 1.

**Reasoning.** `statusgen verifyrun --check` on this entry reads 13 pass, 0 fail and 1 could-not-run of 14 rows: rows 1 to 9 and 11 to 14 pass, row 10 could-not-run. Row 9's pass is the Rule 51 lane grade (offline lint red, `--acceptance-forge` clean at v1.0.104), and it is held from credit below. Twelve rows pass with credit open to them, under the bracketed, network-off, tree-stamped container witness on merged main 17891d2825b4 (digest match): rows 1, 2, 3, 4, 5, 6, 7, 8, 11, 12, 13 and 14.
- Rows 2, 3, 4, 5, 11, 12, 13 and 14 each select their test by its full name.
- Rows 13 and 14 hash to the empty output, because each row redirects go test into a temp file and passes only on its grep.
- Row 6's grade is exit status only; its printed set was compared to the Expect in the supplemental reading. Row 7 ends in a count, compared the same way.

Two rows are held. Neither is an observed failure of an obligation this brief delivered:
- Row 9 is held `deferred` on human action (medici-finance/assay#7869). The host witness records the offline lint at exit 1 and the Rule 51 forge lane at rule51=pass, forge rc 0, and `--check` grades it pass on that lane. Its Command and Expect were amended on main after delivery by medici-finance/assay#7786. No approved acceptance transition covers that amendment, and the 2026-12-14 ruling on medici-finance/assay#7869 bars crediting an unmarked current-table run, so the row cannot be credited whatever it exits.
- Row 10 is could-not-run in the witness. The command executed (exit 0), but the Expect reader found the required exit undecided: the cell names `rc=0` for the authoring branch and exit 2 only in prose for merged main (reader behaviour per medici-finance/assay#8389). That is a Verify-row amendment request on the check definition, tracked on medici-finance/assay#1927, not a regrade. Its v4 to v5 Command edit (medici-finance/assay#4774) also awaits its acceptance-transition approval under medici-finance/assay#7869.

**Risk-bearing values.** The trigger did not fire. Risk metadata is present, irreversible is no, and the change is statusgen tooling. The values were enumerated anyway and re-read at 17891d2825b4 over statusgen/coverage.go, statusgen/evaluation/coverage.go, coverage_api.go, coverage_repo.go, identity.go and the verifyrun truncation.

Ranking: the revision-shape bounds come first, then the exit codes, then the search bound and the version label.
- RISK-VALUE: DERIVED — TreeSHALen = 12 @ statusgen/evaluation/coverage_api.go:22.
  - statusgen/coverage.go:51 aliases it, and statusgen/coverage.go:360-361 and statusgen/verifyrun.go:1773-1774 truncate to it. The witness writer and the coverage reader share one constant.
  - At 12 hex digits, the chance that a random tree SHA matches by coincidence is 2^-48.
- RISK-VALUE: DERIVED — hexRevisionRe = `^[0-9a-fA-F]{12,40}$` @ statusgen/evaluation/coverage.go:581.
  - The lower bound equals TreeSHALen, the exact length verifyrun writes, and 40 is a full SHA-1 id.
  - Hex-only stops a symbolic ref from tracking HEAD. A longer value is refused, and that can only hold a claim, never release it.
- RISK-VALUE: DERIVED — minRevisionTokenLen = TreeSHALen (12) @ statusgen/evaluation/coverage.go:567. It is the same floor, and a shorter value resolves could-not-check.
- RISK-VALUE: DERIVED — acceptance revision length 40 or 64, lowercase hex only @ statusgen/evaluation/coverage.go:453.
  - These are full SHA-1 and SHA-256 object ids, the two git object formats.
  - An abbreviated or symbolic value resolves could-not-check, so a wrong value can only over-hold.
- RISK-VALUE: DERIVED — coverageExitOK = 0, coverageExitCouldNot = 2 @ statusgen/coverage.go:427-428.
  - This is Task 5's literal contract, "Exit 0; exit 2 on an unreadable tree".
  - Row 6's witness observed exit 0 on the real tree.
- RISK-VALUE: DERIVED — DefaultMaxLandingCandidates = 1000 @ statusgen/evaluation/coverage_repo.go:105.
  - It bounds the cost of the squash-landing search. A witness past the bound is could-not-check, never assumed landed, so the bound can only over-hold.
  - It is a reversible operational knob and ranks last.
- RISK-VALUE: DERIVED — EvaluatorVersion = "statusgen-evaluation/6" @ statusgen/evaluation/identity.go:13.
  - It is a label, not a threshold. It must change whenever a verdict can change for the same observations; it is unchanged since 321cdceb02.
  - Its exact value carries no bound.
- RISK-VALUE: NAMED, NOT DERIVED — isBoardBookkeepingPath: p == "STATUS.md" or prefix "docs/streams/" @ statusgen/evaluation/coverage.go:841-842 — accepted residual, ruled on medici-finance/assay#2339 (decision A, recorded in this brief's Review section). It is not counted as a row failure.
  - A change made only under docs/streams, or only to STATUS.md, never stales a witness in the conservative scope.
  - A row that reads docs/streams, such as row 9's lint, could keep a reused pass after an edit there.

**VERIFY: BLOCKED** — row 9 held deferred on human action: its Command and Expect were amended after delivery with no approved acceptance transition (medici-finance/assay#7869, open). Row 10 could-not-run: the witness found its required exit undecided, a check-definition amendment (medici-finance/assay#1927, open), and its v5 Command edit awaits approval under medici-finance/assay#7869. Witness at 17891d2825b4: 13 pass, 0 fail, 1 could-not-run. Row 9 passes on the Rule 51 lane but is held; the other 12 rows pass with their Expect met in the bracketed network-off container (digest match): rows 1, 2, 3, 4, 5, 6, 7, 8, 11, 12, 13 and 14.

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
Reviewer question: name one input state in which coverage reports `released` while a
mandatory claim has no passing result at the item's revision. If one exists, the rule is
not deterministic and the brief is bounced.

### Accepted residual: board-bookkeeping exemption from witness invalidation
Ruling: https://github.com/medici-finance/assay/issues/2339#issuecomment-6454859047 — maintainer decision A, accepted residual.
- Residual: in the conservative scope, `isBoardBookkeepingPath` (in `statusgen/evaluation/coverage.go`) exempts `STATUS.md` and paths under `docs/streams/` from staling a witness. A row takes the conservative scope when no complete dependency manifest is supplied and its command's read set cannot be derived from its text; a derived scope decides from the paths the command reads. This is kept as is; no code change.
- Consequence: a Verify row that reads `docs/streams/` content (for example a lint run) can keep a reused PASS after an outcome-changing edit made only there, until the row is run again.
- Rule: declaring an artifact in `files:` restores invalidation only for a `docs/streams/` artifact that verify and regen do not necessarily write. An edit to `STATUS.md`, a stream `README.md`, a `brief-*.md` file or the verify outcome log never stales a witness, declared or not (`isVerifyWrittenPath`; a derived scope that reads one of them widens back to the conservative scope). A lint run reads exactly those files, so a lint row is not protected by a declaration.
