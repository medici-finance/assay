---
brief: assay:assay:graph-execution:05
title: Offline two-pattern experiment on frozen fixtures
why: >-
  Four briefs each claim a piece of graph execution works. Nothing yet shows the pieces
  working together, or that they beat the fixed procedure the desks run today. This brief is
  the offline test that decides the direction: the same eight cases through both, on frozen
  fixtures anyone can re-run, with a written comparison. If a one-line change to a
  declaration cannot change what gets dispatched without touching routing code, the stream
  has not earned a real-work trial.
wave: 10
depends:
- graph-execution/01
- graph-execution/02
- graph-execution/03
- graph-execution/04
- graph-execution/09
- graph-execution/21
unblocks:
- graph-execution/06
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-16 by graph-execution authoring session (fable-5.1, author-brief)
sources:
- docs/streams/graph-execution/admission-assurance-spec.md — 2026-09-18 integration amendment
- freshness-checked 2026-09-18 @ 951ca784d100a7d201a28a34033da6709ec2ec8f
- 'docs/streams/graph-execution/spec.md §4 (the eight cases, the baseline comparison, the three pass criteria) and
  §2 (the first correctness milestone: a declaration change alters dispatch with zero routing-code diff)'
- graph-execution/01 (the `statusgen --eligibility --json` verdicts the harness reads), graph-execution/02 (`spec/workflow-patterns/implementation-v1.yaml`
  (planned) and `research-v1.yaml` (planned) — the two patterns under test), graph-execution/03 (`statusgen --coverage
  --json`), graph-execution/04, id assay:assay:graph-execution:04 (the drainloop Effect/Receipt/Reconcile layer
  the recovery case exercises; this brief is the follow-up 04 routes its harness consumer to)
- 'statusgen/testdata/ (the fixture-tree convention this brief follows: one directory per check, e.g. `statusgen/testdata/v2-smoke`,
  `statusgen/testdata/verifyrun`) and fixtures/ (the untrusted-corpus convention, NOT used here — those fixtures
  are adversarial inputs, these are frozen repo trees)'
- 'Rajamohan: test valid outcomes and constraints, not obedience to one sequence, https://youtu.be/BIBDhLDgMdE?t=434
  — the reason the comparison scores outcome and permitted route, not exact step order'
- 'freshness-checked 2026-09-16 @ d96fd3ba: `ls statusgen | grep -i ''experiment\|replay\|coverage\|eligib''` returns
  nothing and `grep -rn ''experiment'' statusgen/main.go` returns nothing — no harness or subcommand exists; not
  already satisfied'
- docs/streams/graph-execution/task-workflow-program.md — execution routing amendment 2026-10-02
- freshness-checked 2026-10-02 @ 307fe16992caef53fa46c52622753dd400c7b42a
exec-tier: strong
exec-tier-why: "(b) correctness depends on cross-artifact reasoning — the harness joins four briefs' outputs (eligibility, patterns, coverage, recovery) into one verdict per case, and a harness that quietly exercises only one of them still prints a full table; (a) the fixture design for the 'reviewed revision to pending work' case is not pre-specified by the facts."
domain: complicated
version: 3
id: 83c0aedc-ef16-4e28-9b89-5d3e8bdafb3a
files:
    - statusgen/testdata/graph-execution/
    - statusgen/experiment.go
    - statusgen/experiment_test.go
    - statusgen/experiment_baseline.go
    - docs/streams/graph-execution/experiment-01-report.md
    - docs/dependency-graph-design.md
    - changelog/graph-execution-05-offline-experiment.md
checks:
  - id: "1"
    class: ci
    run: cd statusgen && go test -run 'TestExperiment' ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: ci
    run: cd statusgen && go run . experiment --all --json > /tmp/ge05.json; grep -c '"case"' /tmp/ge05.json
    expect:
      - {kind: stdout, op: ==, value: "8"}
    text: 'every case produced a row (not "8 passed": the count proves coverage of the case list, row 1 proves the verdicts)'
  - id: "3"
    class: ci
    tags: [mutation]
    run: cd statusgen && go test -run 'TestExperimentAuthorityNeverGrows' -v ./...
    expect:
      - {kind: stdout, op: contains, value: 'authority: effects exceed pattern'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0 and output contains `authority: effects exceed pattern` — the harness reddens on an instance that grew an effect'
  - id: "4"
    class: host
    tags: [mutation]
    run: cd statusgen && f=testdata/graph-execution/02-unmet-gate/case.yaml && d=$(mktemp -d) && cp "$f" "$d/case.yaml" && grep -q '^edit:' "$f" && go build -o "$d/sg" . && { "$d/sg" experiment --root testdata/graph-execution/02-unmet-gate > "$d/before" 2>&1; echo "before=$?"; sed '/^edit:/d' "$d/case.yaml" > "$f"; "$d/sg" experiment --root testdata/graph-execution/02-unmet-gate 2>&1; echo "rc=$?"; cp "$d/case.yaml" "$f"; } && git diff --exit-code -- "$f" && echo restored
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: before=0}
      - {kind: stdout, op: regex, value: '(?m)^rc=[1-9][0-9]*$'}
      - {kind: lines, op: contains, value: restored}
      - {kind: stdout, op: regex, value: '(?m)^[^|\n]*unmet-gate[^|\n]*\|'}
    text: '`rc` non-zero — without the declaration edit the routing-diff criterion cannot be evaluated and the case fails rather than passing vacuously; restored after'
    unmatched:
      - 'That the case fails because the routing-diff criterion cannot be evaluated: the wording of that message is not fixed yet.'
      - The table row asked for is the form the brief's task 2 gives (case | pattern | ...); the implementer must keep it.
  - id: "5"
    class: host
    tags: [dereference]
    run: |-
      T=$(mktemp -d) || exit 3
      trap 'rm -rf "$T"' 0
      cd statusgen && go build -o "$T/sg" . || exit 1
      "$T/sg" experiment --all --markdown > "$T/new" || exit 1
      awk '/<!-- experiment:table:begin -->/,/<!-- experiment:table:end -->/' ../docs/streams/graph-execution/experiment-01-report.md > "$T/old" || exit 1
      grep -q -F '<!-- experiment:table:begin -->' "$T/old" && grep -q -F '<!-- experiment:table:end -->' "$T/old" || { echo 'the report has no table between the two marks'; exit 1; }
      test "$(grep -c -F '|' "$T/old")" -ge 8 || { echo 'the table has fewer than eight rows'; exit 1; }
      diff "$T/new" "$T/old"; echo "rc=$?"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: rc=0}
    text: '`rc=0` — the committed report''s table is byte-identical to what the binary produces now; a report whose table was edited by hand fails here'
  - id: "6"
    class: host
    tags: [dereference]
    run: 'cd statusgen && go run . experiment --root testdata/graph-execution/08-lost-ack --json > /tmp/ge05-08.json; grep -c ''RECONCILE'' /tmp/ge05-08.json; grep -c ''"store_records": 1'' /tmp/ge05-08.json'
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: both counts ≥ 1 — the recovery case's claim in the report (one effect, reconciled) is re-derived from the run, not read from the report
  - id: "7"
    class: host
    tags: [neighbour]
    run: cd statusgen && GOWORK=off go test -count=1 ./briefdoc ./tree ./rules ./author ./board
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+github\.com/medici-finance/assay/statusgen/briefdoc\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+github\.com/medici-finance/assay/statusgen/tree\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+github\.com/medici-finance/assay/statusgen/rules\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+github\.com/medici-finance/assay/statusgen/author\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+github\.com/medici-finance/assay/statusgen/board\s'}
    text: the readers the harness sits on are unchanged by the fixtures that are added under testdata
  - id: "8"
    class: host
    tags: [flow]
    run: 'cd statusgen && go run . experiment --root testdata/graph-execution/01-fanout-join --json > /tmp/ge05-01.json; grep -c ''"released": true'' /tmp/ge05-01.json'
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: ≥ 1 — one case runs eligibility → coverage → drainloop end to end and releases the join node, so the four seams are wired, not stubbed
  - id: "9"
    class: host
    run: grep -c 'example-org' statusgen/testdata/graph-execution/*/case.yaml
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: every file ≥ 1; and `grep -rn -i -e '-private' -e '~/.config' statusgen/testdata/graph-execution/` returns nothing — the fixtures carry placeholders only
  - id: "10"
    class: ci
    tags: [flow, mutation]
    run: '(cd statusgen && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestExperimentUsesControllerContract$" ./... > "$routing_out" && grep -q -- "--- PASS: TestExperimentUsesControllerContract " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; altered declaration changes dispatch through production seam while baseline stays independent; mutation: have the experiment call its own scheduler instead of the controller seam — the named test must fail'
  - id: F2
    class: model
    target: 'Does check 10 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 10: mutation: have the experiment call its own scheduler instead of the controller seam — the named test must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 05 — Offline two-pattern experiment on frozen fixtures

## Context
files: `statusgen/testdata/graph-execution/` (planned) (eight frozen fixture trees, one per case, each with a `case.yaml` naming pattern, declaration edit, and expected verdicts), `statusgen/experiment.go` (planned) (the `statusgen experiment` subcommand), `statusgen/experiment_test.go` (planned), `statusgen/experiment_baseline.go` (planned) (the scripted fixed procedure), `docs/streams/graph-execution/experiment-01-report.md` (planned), `docs/dependency-graph-design.md` (a short "executed, not rendered" note pointing at the report), `changelog/graph-execution-05-offline-experiment.md` (planned)
facts:
  - Harness form: a `statusgen experiment --root <fixture> [--json]` subcommand, NOT a bare Go test — so a reviewer and the later real-work trial run the same binary the fixtures were frozen against, and the report's table is regenerated by a command anyone can run (Verify row 5). The Go test wraps the subcommand over every fixture.
  - Inputs the harness reads, by name (2026-09-16 contracts from the sibling briefs): `statusgen --eligibility --json` (per brief `{id, verdict, holds:[{ref,type,reason,state}], notices:[...]}`; verdicts `eligible | held | eligible-with-notice`); `statusgen --coverage --json` (per claim `{claim, kind, result, revision, released, reason}`; results `pass | fail | missing | error | could-not-check | wrong-revision`); the drainloop `Effect` layer (`Key`, `Receipt`, `Apply`; journal kinds `EFFECT-INTENT`, `EFFECT-DONE`, `RECONCILE`).
  - The eight cases (spec §4), one fixture each, both patterns where applicable: (1) fan-out/join; (2) unmet hard prerequisite (`gates:` unsatisfied ⇒ `held`); (3) unavailable informational feather (`feathers:` could-not-check ⇒ `eligible-with-notice`, never `held`); (4) missing or wrong-revision evidence (`coverage` ⇒ not released); (5) denied effect (a node whose effect exceeds its role ⇒ refused by the 02 lint, never applied); (6) duplicate delivery (one `Apply`); (7) reviewed revision to pending work (a v2 pattern instance supersedes v1 mid-run; prior evidence retained); (8) lost-acknowledgment recovery (effect applied, `EFFECT-DONE` lost, resume ⇒ `RECONCILE`, one record).
  - Baseline: `experiment_baseline.go` (planned) scripts today's fixed procedure — `depends:`-only readiness from `statusgen --next-up`, no coverage rule, drainloop without the Effect layer — over the SAME fixtures, so each case has a baseline column. The baseline is expected to pass cases 1 and 6 and to fail or be silent on 2, 3, 4, 5, 7, 8; the report records what it actually did.
  - Three pass criteria, each a harness assertion, not prose: (a) ROUTING-DIFF — for cases 2 and 5 the fixture carries a one-line declaration edit (`case.yaml: edit:`); the harness applies it, re-runs, asserts the verdict changed, and asserts `git diff --stat -- statusgen/nextup.go statusgen/eligibility.go tools/desk/` is empty; (b) AUTHORITY — for every instance, the set of applied effect kinds ⊆ the pattern's declared `effects:`; (c) EVIDENCE — every evidence ref present in a fixture before the run is present in the run record after; case 8 additionally asserts one store record.
  - Public tree: every fixture names `example-org/*` repos and the roles from `topology.yaml` (`desk`, `reviewer`, `verifier`, `worker`); no adopter repo, number or measurement appears anywhere in the fixtures or the report.
  - Single-point-of-failure note: the ONE control is the harness's own assertions. Second, independent layer: Verify row 5 regenerates the report's table from the binary and diffs it against the committed report, so a hand-edited "pass" cannot survive; third: the sibling briefs' own tests (01–04) run unchanged in CI, so a harness that stubs one of them out still leaves that brief's contract proven elsewhere.

## Ground rules
- CLI built on the desktools-v2 Cobra/Viper foundation (desktools-v2 cli-contract.md §7): every new command, verb or launcher this brief adds uses that shared foundation (added 2026-10-18).
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task instructions only.
- Offline only: the harness reads no network and no forge. A fixture that needs a token is a fixture defect.
- Do not edit the sibling briefs' code to make a case pass; a case that cannot pass is recorded as `fail` in the report with the reason, and the report is still the deliverable.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Integration amendment — 2026-09-18

Consume workflow instances from 09 rather than define a private harness instance shape. The original eight cases, baseline and zero-routing-code-diff proof remain unchanged. This experiment stays deterministic and offline, with no model weights, provider service or calibration requirement. The expanded advice/assurance integration is 18.

## Task workflow amendment — 2026-10-02

Run the graph arm through 21’s production controller and 19’s binding adapter with fake runners/effects. Retain the independent fixed-procedure baseline and original cases; do not hand-code another scheduling algorithm inside the experiment. No real model or forge operation.

Implement the named failure/flow case below in the declared test surface. This amendment does not record implementation evidence or authorize live activation.

## Task
1. **Fixtures.** Create `statusgen/testdata/graph-execution/<NN>-<case>/` (planned) for the eight cases, each a minimal streams tree (README + briefs with brief-v2 frontmatter, the pattern instance, Evidence rows or witness files where the case needs them) plus `case.yaml`: `pattern:`, `edit:` (the one-line declaration change, cases 2 and 5), `expect:` (eligibility verdict, coverage released yes/no, effect count, journal kinds).
2. **Harness.** `statusgen experiment --root <fixture-dir> [--json]` (planned): runs the graph path (eligibility → pattern instantiation → coverage → drainloop with the Effect layer over an in-memory authoritative store) and the baseline path over the same fixture, evaluates the three criteria, and prints one row per case: `case | pattern | baseline outcome | graph outcome | criteria a/b/c | evidence refs`. Exit 0 only when every `expect:` matches; any could-not-check in an input is reported as such and fails the run (it is never rounded to pass).
3. **Go test.** `TestExperimentAllCases` (planned) iterates the eight fixtures; `TestExperimentRoutingDiffIsEmpty` (planned) pins criterion (a); `TestExperimentAuthorityNeverGrows` (planned) pins (b) by injecting an extra effect into an instance and expecting the harness to red; `TestExperimentBaselineIsNotGraph` (planned) asserts the baseline path never calls the eligibility or coverage readers (a baseline that secretly uses the new code proves nothing).
4. **Report.** `docs/streams/graph-execution/experiment-01-report.md` (planned): the per-case table exactly as the harness prints it, the statusgen version and fixture SHA it was produced at, what the baseline actually did per case, and the honest limits (offline, fixtures authored by the same stream, two patterns only, no cost or intervention numbers — those belong to a real-work trial). The table is GENERATED (`statusgen experiment --all --markdown` (planned)); the prose around it is authored.
5. **Docs + changelog.** One paragraph in `docs/dependency-graph-design.md` pointing at the report as the first executed (not rendered) run of the reserved edges; `changelog/graph-execution-05-offline-experiment.md` (planned).

## Verify

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
The reviewer's two questions: (1) does the baseline path in `experiment_baseline.go` really avoid the new readers (row 3 of the Task, `TestExperimentBaselineIsNotGraph` (planned)), or does the comparison flatter the graph path? (2) is any case marked `pass` in the report on the strength of a stubbed seam rather than the sibling brief's real code (row 8)?
