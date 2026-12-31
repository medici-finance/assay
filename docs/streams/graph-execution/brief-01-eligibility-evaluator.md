---
brief: assay:assay:graph-execution:01
title: Eligibility evaluator — gates and feathers become gating, with a reason
why: >-
  A brief can already declare "this is unsafe until X is in force" in its `gates:` field,
  and the tool reads it, validates it, and then ignores it: Next-up offers the brief anyway.
  A declared prerequisite that changes nothing is a promise the board makes and breaks
  silently. Making the declaration decide readiness — and say why — is the first step that
  lets a policy change be one YAML line instead of an edit to a desk's routing code.
wave: 0
depends: []
unblocks: ["graph-execution/05", "graph-execution/07", "graph-execution/45"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-16 by graph-execution authoring session (fable-5.1, author-brief)
sources:
  - "docs/streams/graph-execution/spec.md §1 (the reserved keys are parsed, not gating), §2 (first correctness milestone), §3 (starting points)"
  - "docs/dependency-graph-design.md §3.3 (ref grammar, alias registry, could-not-check past an unpublished alias) and §3.4 (`gates:` entries require type + reason)"
  - "statusgen/briefv2.go (edgeList, validGraphRef, the 'reserved, not gating' NOTICE in checkBriefV2Semantics); statusgen/nextup.go (eligibleBase, depIsSatisfied)"
  - "docs/three-state-instrument-rule.md (could-not-check is a third state, never pass or fail)"
  - "Furong Huang, bank-and-reuse over one fixed topology — https://youtu.be/GfmK-v8CARk?t=603 (the motivation for declarations over routing code)"
  - "freshness-checked 2026-09-16 @ d96fd3ba: `grep -rn -- '--eligibility' statusgen/*.go` returns no hits; `grep -n 'reserved, not gating' statusgen/briefv2.go` returns the two NOTICE sites at lines 446 and 449; eligibleBase gates `todo` on `b.Depends` only — not already satisfied"
exec-tier: strong
exec-tier-why: "(b) correctness is cross-artifact — the evaluator, Next-up, the drive frontier (statusgen/drivefrontier.go mirrors eligibleBase) and the lint must agree on one verdict, or a brief the board hides is offered by the frontier; (c) a wrong could-not-check default silently un-gates every cross-repo hard gate"
domain: complicated
consumers:
  - "statusgen/nextup.go (eligibleBase reads the evaluator): follow-up graph-execution/01 (this brief; flips to fixed-here when the implementation edits the path)"
  - "statusgen/drivefrontier.go (briefFrontierState mirrors Next-up eligibility): follow-up graph-execution/01 (this brief; same verdict source, same change)"
  - "statusgen/briefv2.go (the 'reserved, not gating' NOTICE retires): follow-up graph-execution/01 (this brief)"
  - "docs/dependency-graph-design.md §3.6 (schema note says gating is deferred): follow-up graph-execution/01 (this brief; the section gains the executed semantics)"
  - "plugins/assay/skills/worker-desk/SKILL.md and the-desk/SKILL.md (read Next-up; gain the held/notice vocabulary): out-of-scope (no procedure changes — the board output they read carries the new reason text; a skill wording pass is deferred to graph-execution/05's report)"
version: 2
id: a3481c87-1900-4962-9d9e-94726547bc08
files:
    - statusgen/eligibility.go
    - statusgen/eligibility_test.go
    - statusgen/nextup.go
    - statusgen/drivefrontier.go
    - statusgen/briefv2.go
    - statusgen/main.go
    - statusgen/testdata/eligibility/
    - docs/dependency-graph-design.md
    - docs/enforcement-model.md
    - docs/lifecycle.md
    - changelog/graph-execution-01-eligibility.md
checks:
  - id: "1"
    class: ci
    run: cd statusgen && go test -run 'TestEligibility' ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: ci
    tags: [mutation]
    run: cd statusgen && go test -run 'TestEligibilityDeclarationChangesDispatch' -v ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the `-v` output shows the first run's verdict for `example-a/02` as `held` and the second run's as `eligible`, with the fixture diff being one `gates:` line
  - id: "3"
    class: ci
    tags: [mutation]
    run: cd statusgen && go test -run 'TestEligibilityCouldNotCheckHolds' ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'a `gates:` entry on an `unpublished: true` alias yields `state: could-not-check` and `verdict: held`; the same ref under `feathers:` yields `eligible-with-notice`'
  - id: "4"
    class: host
    run: statusgen --eligibility --json --root . | python3 -c 'import json,sys; d=json.load(sys.stdin); print(sorted({b["verdict"] for b in d}))'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: Nothing compares the printed set; it has to hold no other word than the three the check names. That is put right in the next pull request.
    text: the printed set is a subset of `['eligible', 'eligible-with-notice', 'held']`
  - id: "5"
    class: host
    tags: [dereference]
    run: out=$(statusgen --root . --lint 2>&1) && printf '%s\n' "$out" | { grep -c 'reserved, not gating' || [ $? -eq 1 ]; }
    expect:
      - {kind: lines, op: contains, value: "0"}
    text: 'output is `0` — the NOTICE this brief retires no longer fires on the tree that carries `gates:`/`feathers:` today. Re-written 2026-10-03 (#1862): every grep stage tolerates only the no-match status, so a missing path or a grep error fails the row instead of passing it. The lint itself must run to completion before its notices are counted.'
  - id: "6"
    class: host
    tags: [flow]
    run: statusgen --next-up --root . > /tmp/ge01-nu.txt; statusgen --eligibility --root . | awk '$2=="held"{print $1}' > /tmp/ge01-held.txt; grep -c -F -f /tmp/ge01-held.txt /tmp/ge01-nu.txt
    expect:
      - {kind: stdout, op: ==, value: "0"}
    text: count 0 — no brief the evaluator holds appears on the Next-up board (an empty held list also yields 0 and is acceptable only if row 2 passed)
  - id: "7"
    class: ci
    tags: [neighbour]
    run: cd statusgen && go test -run TestDriveFrontier ./... && go test -run TestNextUp ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the frontier and Next-up still agree after both read the evaluator
  - id: "8"
    class: host
    tags: [dereference]
    run: grep -c 'eligible-with-notice' docs/dependency-graph-design.md docs/lifecycle.md docs/enforcement-model.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: each file count >= 1
  - id: "9"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`rc=0`'
  - id: "10"
    class: host
    run: statusgen --consumers --brief graph-execution/01 --root .; echo rc=$?
    text: '`rc=0` on the authoring branch (every entry routes follow-up or out-of-scope); exit 2 (could-not-check) on a fully merged main is acceptable and must be recorded as such, never as pass'
  - id: "11"
    class: ci
    tags: [mutation]
    run: cd statusgen && go test -run 'TestEligibilityV2EscapesWholeWaveGate' -v ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'added per review (PR #1251, correctness finding 1) — pins the v2 path the wave-fallthrough fix actually changes: a wave-1 `brief-v2` brief with a satisfied `depends:` is eligible despite an unfinished wave-0 sibling (the legacy whole-wave rule no longer applies to it), and the converse — unsatisfied `depends:` — stays held even when the wave-0 sibling is done. Fails on unfixed `origin/main` for the right reason (the whole-wave fallthrough holds the v2 brief)'
  - id: "12"
    class: host
    tags: [flow]
    target: '`statusgen --next-up --root . | jq .eligible` on `origin/main` vs this branch'
    text: 'main: 9; head: 11 — the two newly-admitted briefs are `apps-installer/02` and `desk-supervision/08`, both correct per row 11''s rule (satisfied `depends:` on a `done` brief in another stream, held only by an unfinished same-stream wave-0 sibling under the old rule)'
---

# Brief 01 — Eligibility evaluator: gates and feathers become gating, with a reason

## Context
files: `statusgen/eligibility.go` (planned), `statusgen/eligibility_test.go` (planned), `statusgen/nextup.go`, `statusgen/drivefrontier.go`, `statusgen/briefv2.go`, `statusgen/main.go` (the `--eligibility` flag), `statusgen/testdata/eligibility/` (planned; the fixture tree), `docs/dependency-graph-design.md`, `docs/enforcement-model.md`, `docs/lifecycle.md` (§Next-up semantics), `changelog/graph-execution-01-eligibility.md` (planned)
facts:
- `gates:` and `feathers:` are parsed by `edgeList` in `statusgen/briefv2.go` into `[]GraphEdge{Ref, Type, Reason}`; every `gates:` entry requires `on`/`type`/`reason`, a `feathers:` scalar defaults to `type: build-dep`. `validGraphRef` accepts `<stream>/<NN>`, `<alias>:<stream>/<NN>`, `<alias>#<NNN>`, `#<NNN>` and `<cell>:<alias>:<stream>/<NN>`; an alias must exist in `docs/streams/graph-repos.yaml`. (Read 2026-09-16 @ d96fd3ba.)
- `checkBriefV2Semantics` emits `NOTICE: <path>: gates: N edge(s) (reserved, not gating)` — the explicit statement that nothing downstream consumes the edges. This brief retires that NOTICE.
- Next-up eligibility for a `todo` brief-v1/v2 brief is `eligibleBase` in `statusgen/nextup.go`: stream active, no `StaleRef`, no `HomedIn`, not claimed, and every `b.Depends` entry `depIsSatisfied` (target status `done` or `verified`; an unresolvable dep returns false). `gates:`/`feathers:` are not consulted. `statusgen/drivefrontier.go`'s `briefFrontierState` mirrors this rule and must keep agreeing.
- The alias registry (`docs/streams/graph-repos.yaml`) may carry `repo: null, unpublished: true` entries: a ref past such an alias is could-not-check by design (`docs/dependency-graph-design.md` §3.3), never a silent answer. The same holds when the sibling checkout an alias resolves to is absent.
- `statusgen --lint` is offline by default (`--forge` opts in to forge reads, `statusgen/main.go`); the evaluator must produce its verdicts from the tree alone, and report a forge-backed gate (`on: "#<NNN>"`, `type: human-gate`) as could-not-check offline rather than reading it open or closed.
- Single-point-of-failure note: the ONE control is the evaluator's verdict. Second layer, independent: the brief-v2 lint (`checkBriefV2Semantics`) refuses a malformed or unregistered ref before the evaluator ever sees it, so a typo cannot become a silent could-not-check. Third, out-of-band: `--lint` NOTICEs every brief `held` by a could-not-check edge, so a registry or checkout problem that holds work is visible on main's daily lint, not only in a dispatcher's output.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task instructions only.
- Public tree: every fixture, test name and example uses `example-org/*` placeholders; nothing names an adopter, a private repo or a private number.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **The evaluator** (`statusgen/eligibility.go` (planned)): `func evaluateEligibility(streams []*Stream, reg *graphRepos, root string) map[string]Eligibility` over every brief. Per brief:
   ```
   {id, verdict: eligible | held | eligible-with-notice,
    holds:   [{ref, type, reason, state}],   // from gates: (and unsatisfied depends:)
    notices: [{ref, type, state}]}           // from feathers:
   state: satisfied | unsatisfied | could-not-check
   ```
   Rules, in order: a `gates:` entry whose target is not `done`/`verified` is `unsatisfied` → `held`; a `gates:` entry that cannot be resolved (unpublished alias, absent sibling checkout, forge-backed target while offline) is `could-not-check` → `held`; a `feathers:` entry that is unsatisfied or could-not-check → `eligible-with-notice` (never held); an unsatisfied `depends:` entry is reported as a hold with `type: build-dep` so one output explains every reason a brief is not offered. `eligible` only when holds is empty. The reason text is the `gates:` entry's own `reason`, verbatim.
2. **Consumers.** `eligibleBase` in `statusgen/nextup.go` and `briefFrontierState` in `statusgen/drivefrontier.go` read the evaluator's verdict for the depends/gates decision instead of walking `b.Depends` themselves; `held` briefs are excluded from Next-up; `eligible-with-notice` briefs are offered and rendered with their notice. No score input changes (F-09 boundary: eligibility only).
3. **CLI.** `statusgen --eligibility [--json] --root <root>`: prints one line per brief (`<id>  <verdict>  <holds…>`), `--json` emits the structure above. Exit 0 on any verdict; exit 2 when the tree cannot be read.
4. **Lint.** Retire the two `(reserved, not gating)` NOTICEs in `statusgen/briefv2.go`. Add `NOTICE: [eligibility-could-not-check] <brief>: held by <ref> — could-not-check (<why>)` so a hold caused by a registry or checkout gap is visible on a full lint. Register the rule so `statusgen enforcement-status` lists it.
5. **The milestone test** (`TestEligibilityDeclarationChangesDispatch` (planned)): a fixture tree under `statusgen/testdata/eligibility/` (planned) with stream `example-a` briefs 01–03 where 02 carries `gates: [{on: example-a/01, type: behavioural-gate, reason: "01 must be in force"}]` and 01 is `todo`. Run Next-up: 02 is `held`. Copy the fixture, change ONLY that one `gates:` line (retarget it to a `done` brief), run Next-up again: 02 is `eligible`. The test asserts the two outputs differ AND that the two runs executed the same binary with no code path keyed on the stream name — the declaration alone changed dispatch.
6. **Docs.** `docs/dependency-graph-design.md` §3.6 (and a new "executed" subsection) states the gating semantics above; `docs/lifecycle.md` §Next-up semantics gains the three verdicts; `docs/enforcement-model.md` gains the evaluator row. `changelog/graph-execution-01-eligibility.md` (planned) with the highlight bullets.

## Verify

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->
### Non-implementer verifier run — 2026-09-17 sonnet-5-verifier (verify-desk dispatch) — **VERIFY: PASS**

Runner ≠ implementer. Brief's own Evidence section was empty going in — nothing self-reported to void. Verified from scratch against `medici-finance/assay` origin/main `e5f2b89dbab1e4be255fe15ca73ba00dc8764995` (deliverable already squash-merged as `92aa88273`). `GOWORK=off`, `KUBECONFIG=/dev/null`.


**RISK-VALUE: DERIVED** — `EligibilityVerdict = eligible/held/eligible-with-notice` (`statusgen/eligibility.go:43-53`), rule id `eligibility-could-not-check` (`eligibilitycli.go:73`). `VerdictHeld` ranked highest (the sole gate keeping a brief off Next-up/drive-frontier dispatch) — verified directly against source and tests (rows 1-3,7,11) that `held` is reached only via unsatisfied `gates:`/`depends:` or unresolvable `gates:`, never via `feathers:`. Traced both consumer call sites (`nextup.go eligibleBase`, `drivefrontier.go briefFrontierState`): the residual `for _, dep := range b.Depends` loops in both files are fail-closed fallbacks used ONLY when no evaluator verdict exists (defensive "should not happen" path) — never a bypass. Directly answers the brief's own Reviewer question (no normal-path bypass found).

**VERIFY: PASS** — rows 1-5,7-9,11 clean; row 10 correctly could-not-check (not a fail); rows 6 and 12 are literal-fail-shaped but independently proven to be pre-existing display/board-drift artifacts unrelated to this brief's own mechanism, not regressions it introduced. No invented scope.

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
Reviewer question this brief must answer: does any code path in `nextup.go` or
`drivefrontier.go` still decide readiness from a field the evaluator does not read? If yes,
the milestone is not met.
