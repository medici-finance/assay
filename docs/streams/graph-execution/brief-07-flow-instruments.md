---
brief: assay:assay:graph-execution:07
title: Flow instruments — service/wait split, CI-slot saturation, gate catch/override
why: >-
  Today's bottleneck reading is WIP multiplied by how long an item has sat in its current
  stage. That number cannot tell "the verifier is busy" from "the item waited for a human",
  so every capacity decision made from it is a guess. Before anyone widens dispatch or adds
  an admission cap, the fleet needs the four durations that separate scheduling delay from
  service time, plus the two numbers that distinguish throughput from churn: how saturated
  the CI slots are, and whether gates are catching defects or being waived.
wave: 1
depends: ["graph-execution/01"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v3
withdrawn-date: "2026-12-25"
superseded-by: []
withdrawn-reason: "The --flow report on service and waiting time is dropped from the rebuilt statusgen (medici-finance/assay#9769), so nothing is left for its checks to test."
authored: 2026-09-16 by graph-execution authoring session (fable-5.1, author-brief)
sources:
  - "docs/streams/graph-execution/spec.md §2.6 (the seven durations, CI-slot saturation, gate catch/override, environment identity on every comparison) and §3 (stage-age heuristic row)"
  - "graph-execution/01 — `statusgen --eligibility` and the eligible-at instant this brief measures FROM"
  - "statusgen/history.go (the historian: ts is the REGEN run that observed the change, not the event), statusgen/briefefficiency.go (--flow-efficiency: the existing touch/wait PROXY from historian dwell, gtSmallN thin-data rule), statusgen/gatetelemetry.go (--gate-telemetry: override-rate / catch-rate / ceremonial-gate families, exit-code contract 0/1/2/3), statusgen/doratiming.go (.dora-timing.jsonl: PR commit→merge lead time and restore episodes, single-writer), statusgen/bottleneck.go (WIP × stage-age, NOT replaced here)"
  - "Rajamohan, trajectory consistency vs aggregate task performance, https://youtu.be/BIBDhLDgMdE?t=434 (measure valid outcomes and constraints, not obedience to one sequence)"
  - "freshness-checked 2026-09-16 @ d96fd3ba: `grep -rn 'ci_slot\\|ci-slot\\|slot saturation' statusgen/*.go docs/*.md` returns zero hits; `--flow-efficiency` and `--gate-telemetry` exist (statusgen/main.go) and are REUSED, not re-implemented"
exec-tier: strong
exec-tier-why: "(b) correctness depends on joining three independent logs (.history.jsonl, .dora-timing.jsonl, forge checks/reviews) on one brief identity without fabricating an interval; (a) which observed instant stands in for each unrecorded event is a design decision the facts do not pre-specify"
domain: complicated
consumers:
  - "docs/iso9001-mapping.md (the 9.1.1 monitoring-and-measurement row that names --bottleneck / --gate-telemetry as monitoring instruments): fixed-here (this brief's implementation adds the --flow instrument to that row)"
  - "statusgen/bottleneck.go (the stage-age score): out-of-scope (deliberately NOT replaced — this brief joins it with a second reading; replacing the score is a later decision from data this brief produces)"
version: 3
id: 76e53f95-97ce-4244-9a45-e88cb56244ec
files:
    - statusgen/flow.go
    - statusgen/flow_test.go
    - statusgen/testdata/flow/
checks:
  - id: "1"
    class: ci
    run: 'cd statusgen && go test -run ''^TestFlow'' -count=1 -v ./... > "${TMPDIR:-/tmp}/flow-row1.out" 2>&1 && grep -F -e ''--- PASS: TestFlow'' "${TMPDIR:-/tmp}/flow-row1.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and prints the `--- PASS:` lines — the TestFlow family (TestFlow, TestFlowRefusesOpenInterval, TestFlowWindowExcludesOutOfRange, TestFlowForgeGatedOnFlagNotToken) ran and passed, never "no tests to run"
  - id: "2"
    class: ci
    tags: [mutation]
    run: 'cd statusgen && go test -run ''^TestFlowRefusesOpenInterval$'' -count=1 -v ./... > "${TMPDIR:-/tmp}/flow-row2.out" 2>&1 && grep -F -e ''--- PASS: TestFlowRefusesOpenInterval'' "${TMPDIR:-/tmp}/flow-row2.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and prints the `--- PASS:` line; the fixture holds a brief whose current stage has no closing record and the report emits `could-not-check` for it, never a duration
  - id: "3"
    class: host
    tags: [flow, dereference]
    run: cd statusgen && f="$(mktemp)" && go run . --root testdata/flow/window-a --flow --since 2026-08-01 --until 2026-09-20 --json > "$f"; jq -e '.environment.statusgen_version != "" and .resolution.seconds > 0 and (.briefs[] | select(.id=="example-app/02") | .eligible_to_start.status=="measured")' "$f"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and jq prints `true` — the numbers come from the fixture''s records, not from the report''s own defaults; the window is pinned to the fixture''s own range so the row never depends on the clock (the default 28-day window no longer covers the fixture''s August 2026 instants). The JSON is captured to a fresh per-run file and jq reads that file, never a pipeline: the report exits 3 (a source is could-not-check without `--forge`) and `go run` flattens that to 1, which a pipefail shell would report as the row''s status whatever jq decided. The capture file comes from `mktemp`, so jq can never read a file this run did not write (a failed `cd` or `mktemp` leaves `f` empty and jq fails the row)'
  - id: "4"
    class: host
    tags: [neighbour]
    run: cd statusgen && go run . --root testdata/flow/window-a --bottleneck --bottleneck-out "$(mktemp -d)" | grep -c 'constraint'
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: count >= 1 — the existing stage-age report still renders unchanged beside the new one
  - id: "5"
    class: host
    run: cd statusgen && f="$(mktemp)" && env -u GH_TOKEN -u GITHUB_TOKEN go run . --root testdata/flow/window-a --flow --forge --json > "$f"; jq -e '.ci_slot_saturation.status == "could-not-check"' "$f"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and jq prints `true` — `--forge` set but no token ⇒ the forge-derived term is unread, never zero; jq -e fails the row on any other status. Per-run `mktemp` file capture, not a pipeline, for the same pipefail and stale-file reasons as row 3
  - id: "6"
    class: ci
    tags: [mutation]
    run: 'cd statusgen && go test -run ''^TestFlowForgeGatedOnFlagNotToken$'' -count=1 -v ./... > "${TMPDIR:-/tmp}/flow-row6.out" 2>&1 && grep -F -e ''--- PASS: TestFlowForgeGatedOnFlagNotToken'' "${TMPDIR:-/tmp}/flow-row6.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and prints the `--- PASS:` line; the test sets `GH_TOKEN`/`GITHUB_TOKEN` in the test environment, installs an `http.RoundTripper` stub that fails the test if `RoundTrip` is ever called, runs `--flow --json` WITHOUT `--forge`, and asserts both `ci_slot_saturation.status=="could-not-check"` AND the stub recorded zero calls — proves the read is gated on the flag, never on credential presence, so a plain `--flow` in an environment that happens to carry a token still starts no forge process and makes no network call
  - id: "7"
    class: host
    run: cd statusgen && d="$(mktemp -d)" && go build -o "$d/statusgen" . && "$d/statusgen" --root testdata/flow/window-a --flow --json > /dev/null; rc=$?; echo rc=$rc; test "$rc" -eq 3
    expect:
      - {kind: lines, op: contains, value: rc=3}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0 and output is `rc=3` — the binary exits 3 when any source is could-not-check (always the case without `--forge`: ci_slot_saturation is unread), `rc=0` only when every source was read — the gate-telemetry exit contract carried through. The exit code is read from the built binary (built into a fresh `mktemp -d` directory), never through `go run`, which prints `exit status N` but itself exits 1 for any non-zero child. The trailing `test` carries the status, so any exit other than 3 fails the row under the execution witness as well as by hand'
  - id: "8"
    class: host
    run: statusgen --root . --consumers --brief assay:assay:graph-execution:07 --base 983327a4aee06a0435ccd0c8c3b50cdde0c72a66; rc=$?; echo rc=$rc; test "$rc" -eq 0
    expect:
      - {kind: lines, op: contains, value: rc=0}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0 and output is `rc=0` — the base is pinned to the implementing commit's parent (983327a4, a SHA, so the row is a function of the tree and never of when it runs); the iso9001 row flipped to fixed-here is CORROBORATED by the implementing diff and the bottleneck out-of-scope entry is listed UNCHECKED for the reviewer. (`--consumers` takes `--base`; `--diff-base` is a `--lint`-only flag it ignores). The trailing `test` carries the status, so a DISPROVED entry fails the row under the execution witness
  - id: "9"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: stdout, op: contains, value: 'LINT: PASS'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "LINT: PASS" — the repo-wide lint is clean, so a lint PROBLEM fails the row under the execution witness'
---

# Brief 07 — Flow instruments

> **Withdrawn 2026-12-25.** The --flow report on service and waiting time is dropped from the
> rebuilt statusgen (medici-finance/assay#9769), so nothing is left for its checks to test. Not
> executable.
>
> The question to the driver was: may the briefs whose subject the rebuilt statusgen no longer has
> be withdrawn? The driver's merge of the change that adds this note is the decision. Evidence and
> stamps below stay as they are.

## Context
files: `statusgen/flow.go` (planned), `statusgen/flow_test.go` (planned), `statusgen/testdata/flow/` (planned) — fixture historian + timing + checks JSON, `example-org/*` names only), `statusgen/main.go` (the `--flow` flag and its `--json` / `--since` / `--until` reuse), `statusgen/gatetelemetry.go` (read-only; its report is CONSUMED for the catch/override families), `statusgen/briefefficiency.go` (read-only; its completed-dwell walker is REUSED), `docs/iso9001-mapping.md` (the monitoring-instrument row gains `--flow`), `docs/dependency-graph-design.md` (one paragraph: which instants the lifecycle graph now records), `changelog/graph-execution-07-flow-instruments.md` (planned)

facts:
- **What timestamps exist today (2026-09-16, this repo's main).** `.history.jsonl` records `ts` as the regen run that OBSERVED a status change, never the event itself (`statusgen/history.go` header). `.dora-timing.jsonl` records per-PR commit→merge lead time and restore episodes, single-writer from main's regen (`statusgen/doratiming.go`). There is NO recorded work-start event and NO recorded eligible-at instant (`statusgen/briefefficiency.go` lines 3–11 say so and ship a proxy). Brief 01 adds the eligible-at instant to the evaluator's output; this brief is the first consumer of it.
- **Four durations, and the instant each is measured between.** eligible-to-start delay = 01's eligible-at → the historian's first `in-progress` observation; active work time = `in-progress` dwell (the existing --flow-efficiency touch proxy, reused verbatim); external wait = `implemented` dwell that overlaps an open human-gate issue or a `blocked` row, else counted as verification wait; verification time = `implemented` → `verified` dwell. Every interval is counted only when COMPLETE (a later record closes it), the same no-fabricated-interval discipline `briefefficiency.go` and `doratiming.go` already keep.
- **Observation, not event: say so in the output.** Because `ts` is a regen instant, every duration carries a `resolution` field = the median regen cadence observed in the window; a duration shorter than one cadence is reported as `< resolution`, never as a number.
- **CI-slot saturation** = (merged PRs per day × median CI wall-clock per PR) ÷ available CI hours per day. The first two terms come from forge check-run timestamps, read ONLY when `--forge` is passed — the existing offline-by-default opt-in this repo already defines (`statusgen/main.go`'s `forgeMode` flag: without `--forge` statusgen starts no forge process and makes no network call, and every forge-backed check reports `could-not-check` as itself). The gate is the flag, never credential presence: `--flow` without `--forge` reports `could-not-check` for this term even when a token is set in the environment. When `--forge` IS set, the read goes through the sanctioned seam — `ghfetch.go`'s `ghClient` (the desk-tools `deskread` verb over `net/http`), never a `gh` subprocess — and `--flow --forge` prints the read target (`owner/repo`) before first contact. The divisor is a declared value in the report's input (`--ci-hours-per-day`, no default — absent ⇒ `could-not-check`, never an invented number).
- **Gate catch/override** = the `--gate-telemetry` override-rate and catch-rate families, CONSUMED from `gatetelemetry.go`'s report over the same window, re-emitted under `--flow` with their existing three-state semantics and exit codes (0 / 1 malformed / 3 could-not-check). Nothing about a gate is re-measured here.
- **Environment identity on every number:** `statusgen_version` (the build's own version string, as `docs/telemetry.md` already defines it), the window bounds, the historian's regen cadence, and `model_versions: could-not-check` unless a run-record source (a later brief) supplies them. A number without an environment stamp is a lint PROBLEM in the fixture test.
- **The stage-age score is not replaced.** `--bottleneck` keeps its current output; `--flow` is a second reading beside it. A reader that wants one number is told there is not one.
- Single-point-of-failure note: the ONE control is the fixture test that asserts every emitted duration is closed by a later record. Second, independent layer: the `resolution` field, computed in a different function from a different input (regen cadence), makes a sub-cadence number visibly unreliable even if the closing check regresses. Third, out-of-band: `--gate-telemetry`'s own three-state exit code propagates, so an unread source cannot read as zero.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task instructions only.
- Public tree: fixtures and tests use `example-org/*` names; no adopter's numbers appear anywhere.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. `statusgen --flow [--forge] [--json] [--since --until] [--ci-hours-per-day N]`: per brief, the four durations from the facts, each with `status: measured | < resolution | could-not-check` and the instants it was measured between; a `resolution` field per window; fleet-level medians only over `measured` rows and only when the count ≥ `gtSmallN` (reuse the constant).
2. `ci_slot_saturation` and `gate_catch_override` blocks per the facts, three-state, with the source each read (the forge check-run read, via `ghfetch.go`'s `ghClient`, gated on `--forge` and never on credential presence alone; `gatetelemetry` report) or the reason it could not.
3. `environment` block on every report; the fixture test fails the report if it is absent or any field is empty rather than `could-not-check`.
4. Docs: the `docs/iso9001-mapping.md` instrument row; one paragraph in `docs/dependency-graph-design.md` naming the instants the lifecycle graph records after 01 + this brief, and the ones it still does not (a true work-start event).
5. Changelog fragment.

## Verify

## Verify command amendment — 2026-12-15

Version 2 corrects only row 9's Command and Expect, under issue #8825. Version 1 ran `statusgen --root . --lint; rc=$?; echo rc=$rc; test "$rc" -eq 0` and expected `rc=0`. A clean repo-wide lint row is credited only through brief rule 51, and rule 51's class is exact: `statusgen` with `--lint` and at most one `--root .`, with no `;`, `$` or other shell text, and an Expect that decides on exit 0 with no required line but `LINT: PASS`. The version 1 row is outside that class on both counts, so `statusgen verifyrun --rule51` cannot stamp it and no lane can credit it as authored. The amended row is the bare lint, and its Expect requires exit 0 and the `LINT: PASS` line, so a lint PROBLEM still fails it. Rows 1 to 8, the Task and all historical Evidence are unchanged. Row 8's separate check-definition hold is not touched. This definition repair is not acceptance or independent verification. After it lands, the explicit human-approved acceptance-transition route in [Protected verifier paths](../../protected-paths.md#explicit-human-approved-acceptance-transitions) must bind this landed amendment and row 9 before a fresh independent run can earn credit.

## Verify command amendment — 2026-12-18

Version 3 corrects only row 4's Command. Version 2 ran `cd statusgen && go run . --root testdata/flow/window-a --bottleneck | grep -c 'constraint'`. The text `--bottleneck` run writes its dated report under the `--root` tree (`docs/reports/factory-floor/<date>.md`), so the row failed on a read-only checkout: `statusgen: bottleneck: mkdir testdata/flow/window-a/docs/reports: read-only file system`, exit 1, before any report was printed. It also left an untracked file in every checkout that ran it (Evidence note N4 records this). The amended command adds `--bottleneck-out` with a fresh `mktemp -d` directory, so the report is written outside the tree. Everything else about the run is unchanged: the same fixture, the same stdout report, and shift detection still reads the fixture's own prior reports. Row 4's Expect and class, rows 1 to 3 and 5 to 9, the Task, and all historical Evidence are unchanged. This definition repair is not acceptance or independent verification. After it lands, the explicit human-approved acceptance-transition route in [Protected verifier paths](../../protected-paths.md#explicit-human-approved-acceptance-transitions) must bind this landed amendment and row 4 before a fresh independent run can earn credit.

## Evidence
<!-- appended at implementation time: one row per Verify item — (command, exit code, output line(s) or hash, date, runner). "verified" requires this section filled by someone who did NOT implement. -->


### Non-implementer verifier run — 2026-09-27 claude-opus-5-5 (verify-desk dispatch), offline — **VERIFY: FAIL (check-definition: rows 3 and 7)**

Pin: `medici-finance/assay` main `9585b4b6cc2ea8d35d367fb912e7c8216a765ba3` (git rev-parse == gh api commits/main). Implementing commit `5ea3f4a8b` (PR #1347, squash, merged 2026-09-20). `gate: model`, `risk {all no}`, `irreversible: no`. `KUBECONFIG=/dev/null`; no forge call made by any row.

**Witness-table caveat.** The Command cells of rows 3, 4, 5, 7, 8 and 9 contain an unescaped pipe, so the witness above ran each of them TRUNCATED at the first pipe (the table cell split). Its pass/fail for those rows judges the truncated command, not the row: rows 7, 8 and 9 read `pass exit=0` only because the retained `; echo rc=$?` always exits 0, and rows 3 and 5 read `exit=1` because `go run` maps the program's exit 3 to 1. Rows 1, 2 and 6 are check:ci and the witness could not run them on a darwin host (no `unshare --net`). The per-row results below are from running each FULL row command directly at the pinned SHA.

**Per-row real output (full commands, run directly):**
1. `go test -count=1 -run 'TestFlow' ./...` → exit 0; `ok github.com/medici-finance/assay/statusgen`; four tests ran and passed: TestFlow, TestFlowRefusesOpenInterval, TestFlowWindowExcludesOutOfRange, TestFlowForgeGatedOnFlagNotToken. **PASS.**
2. `go test -count=1 -v -run 'TestFlowRefusesOpenInterval' ./...` → exit 0; `--- PASS: TestFlowRefusesOpenInterval`. **PASS.**
3. Full pipeline → jq printed `false`, exit 1. **FAIL as written.** The report's own reason for example-app/02: `eligible_to_start: could-not-check — in-progress instant falls outside the requested [since, until) window`. With no `--since/--until`, the window defaults to the 28 days preceding the run (defaultDoraWindowDays = 28), which on the run date starts Aug 30 2026. The fixture's in-progress instant for example-app/02 is Aug 7 2026, so it falls outside that window. With the window pinned to the fixture's own range (`--since` Aug 1 2026, `--until` Sep 20 2026), the same jq expression prints `true`, exit 0 (environment.statusgen_version `dev`, resolution.seconds 86400, example-app/02 eligible_to_start `measured`). The unit tests already pin their window. **Stale-shaped (check-definition):** the command is clock-sensitive. It stopped holding when the PR's window-scoping commit (9e445b118, merged with the PR on Sep 20 2026) began enforcing the default window. At merge time the window already started Aug 23 2026, so the row as written could not pass on merged main. The implementation is correct.
4. Full pipeline → prints `2`, exit 0 (count ≥ 1). **PASS.** Side effect: the non-JSON `--bottleneck` run writes a dated factory-floor report into the fixture tree (docs/reports/factory-floor/ under testdata/flow/window-a), which leaves the checkout dirty with an untracked file. The verifier moved the file out.
5. Full pipeline with GH_TOKEN/GITHUB_TOKEN unset → prints `could-not-check`. **PASS.**
6. `go test -count=1 -v -run 'TestFlowForgeGatedOnFlagNotToken' ./...` → exit 0; `--- PASS`. **PASS.** Mutation check: with the `!forgeMode` early return disabled, the test FAILS with `RoundTrip was called 1 time(s) with forgeMode=false`, so the stub really does detect a network call. The source was restored afterwards. Scope note: the test calls computeCISlotSaturation directly with forgeMode=false and does not drive the whole `--flow --json` CLI path. The rest of computeFlowReport reads only local files. The one network path is inside computeCISlotSaturation, behind the flag check.
7. `go run . --root testdata/flow/window-a --flow --json; echo rc=$?` → `rc=1`. **FAIL as written** (expected `rc=3`). The program itself exits 3: `go run` prints `exit status 3`, and a binary built from the same source returns `rc=3` directly. **Stale-shaped (check-definition):** `go run` never passes a child's non-zero exit code through; it always exits 1. So the row, as authored, can never observe `rc=3`. The exit contract is implemented correctly.
8. As written on merged main → `COULD-NOT-CHECK: ... is not in the diff against 9585b4b6...`, rc=2. That result is expected, because the Expect cell says "on the implementing branch". Re-run in a detached checkout of the implementing commit with `--base 983327a4` (its parent; `--diff-base` is a `--lint`-only flag and `--consumers` ignores it): rc=0, `CORROBORATED docs/iso9001-mapping.md ... fixed-here`, `UNCHECKED statusgen/bottleneck.go ... out-of-scope` (unchanged since the merge-base, as the brief intends: not replaced). **PASS on the implementing diff.** Authoring note: the row should say `--base`, not `--diff-base`.
9. `statusgen --root . --lint; echo rc=$?` → `rc=0`, zero PROBLEM lines. **PASS.**

**Review question (from ## Review).** Can `--flow` reach the forge without `--forge`? No. computeCISlotSaturation returns before it resolves a token or builds a client whenever forgeMode is false. The token is read only from GH_TOKEN/GITHUB_TOKEN, and only after the flag check. Row 6 proves that zero network calls are made, and the mutation above shows the proof has teeth.

**Deliverable gap (observation, not a row failure).** Task 2 asks for `ci_slot_saturation` computed from the forge check-run read. The implementation reads merged PRs through ghClient but has no check-run reader for the median-CI-wall-clock term. It therefore reports could-not-check even under `--forge` with a token and `--ci-hours-per-day`. The implementer disclosed this in the commit and in a code comment. Consequences: `ci_slot_saturation.status` is never `ok`, and `flowExitCode` can never return 0, so the "rc=0 only when every source was read" half of row 7 cannot be reached today. No Verify row covers a measured saturation. This needs a follow-up item.

**Risk-bearing value enumeration** (diff scope: flow.go and the main.go flag additions in 5ea3f4a8b, plus the constants they reuse):
- `ci-hours-per-day` flag default = `0` @ statusgen/main.go:1591, guard `ciHoursPerDay <= 0` → could-not-check @ statusgen/flow.go:470
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72, returned by flowExitCode @ statusgen/flow.go:631,634; `return 0` @ statusgen/flow.go:636; malformed-input `return 1` @ statusgen/flow.go:645,650
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused by the fleet-median gate `len(secs) < gtSmallN` @ statusgen/flow.go:448
- minimum distinct regen instants for a resolution: `len(seen) < 2` @ statusgen/flow.go:423
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (pre-existing and unchanged; it sets the default `--flow` window and is the cause of row 3's clock dependence)

Ranking: this is a read-only reporting instrument, and every value is reversible with an edit and a redeploy. None is irreversible, so the trigger does not fire on irreversibility. The top-ranked entries below are the ones external consumers key on.
- `RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief's facts require --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through verbatim; flow.go returns the shared constant rather than a new literal, so the two instruments cannot drift apart.`
- `RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1591 — the brief specifies "no default — absent ⇒ could-not-check, never an invented number"; 0 is the absent sentinel, and the <= 0 guard at flow.go:470 turns it (and any negative value) into could-not-check before any division happens.`
- `RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:423 — from first principles: the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.`
- `RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does, so the implementation matches the spec. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it; that derivation is outside this item's scope and was not re-done here.`

**Verdict.** Rows 1, 2, 4, 5, 6, 8 and 9 pass. Rows 3 and 7 fail as written. Both failures are check-definition defects: row 3 depends on the clock through the default 28-day window, and row 7 captures the exit code through `go run`. The implementation behaves correctly under the corrected commands. The item should not advance until the Verify table is re-authored: pin `--since/--until` on row 3, build or `go build` the binary before capturing the exit code on row 7, use `--base` on row 8, and escape the pipes so the witness runs the full commands.

VERIFY: FAIL
### Verification — 2026-09-30 (assay-verifier-app[bot] @ b0088804294b (claude-opus-5-5) (on-behalf-of human:ian)) — 2026-09-30 claude-opus-5-5-verifier

Non-implementer verification on merged main b0088804294b8b68ad8d06f341e6f0fd9dd2637d, gate: model, all four risk answers no. First table: the `statusgen verifyrun` execution witness, landed verbatim; it ran on Linux (golang:1.25-bookworm pinned by digest, `--network none`, `unshare --net` available), statusgen built in-container from a clone pinned to this SHA. Second table: the hand run.



RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged; flowExitCode (statusgen/flow.go:629-636) returns the shared constant, so the two instruments cannot drift apart.
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1612 — the brief says "no default — absent ⇒ could-not-check, never an invented number"; 0 is the absent sentinel, and the guard ciHoursPerDay <= 0 @ statusgen/flow.go:470 turns it (and any negative value) into could-not-check before any division.
RISK-VALUE: DERIVED — minimum regen instants len(seen) < 2 @ statusgen/flow.go:423 — the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 (used at statusgen/flow.go:448) — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it; that derivation is outside this item's diff and was not re-done here.

Notes:
- BLOCKED (check-definition), not a product failure. Hand rows 1, 2, 4, 5, 6, 8 and 9 pass; rows 3 and 7 fail as authored and pass by hand (row 3 depends on the clock: the default 28-day window no longer covers the fixture instants, and `--since 2026-08-01 --until 2026-09-20` prints true, exit 0; row 7 runs under `go run`, which exits 1 whatever the program returns, while a built binary returns rc=3). This Linux witness clears the earlier could-not-run on rows 1, 2 and 6; it records rows 3 and 5 as fail because the witness cuts each Command cell at the first pipe. `statusgen brief --check-verified` with a hypothetical flip exits 1 (rows 3 and 5). Advancing needs rows 3, 5, 7, 8 and 9 re-authored (row 8 to `--base`, since `--consumers` ignores `--diff-base`), tracked with the other row re-authors at #1927. The NAMED, NOT DERIVED gtSmallN value belongs to the gate-telemetry brief that introduced it; a question is not yet routed.
- N1 (verdict reason: check-definition failures). Row 3 fails as written: it relies on the default 28-day window, and today that window excludes the August 2026 fixture instants. With --since/--until pinned to the fixture range it passes. Row 7 fails as written because go run always exits 1 on a non-zero child; a built binary returns rc=3. Row 5 passes by hand, but the witness records it as fail, because verifyrun still splits the Command cell at the first pipe and runs a truncated go run, which exits 1. For the same reason, the witness passes on rows 7, 8 and 9 only prove that the retained "; echo rc=$?" ran; they are not evidence for those rows. The implementation behaves correctly under corrected commands. This is the same shape as the 2026-09-27 FAIL, and the Verify table on main has not been re-authored since.
- N2 (re-authoring needed before this item can close): row 3 needs --since 2026-08-01 --until 2026-09-20 (or a fixed clock); row 7 needs to go build the binary, then run it and capture rc; row 8 should use --base, not --diff-base (--consumers ignores --diff-base); rows 3, 4, 5, 7, 8 and 9 need their pipes escaped so the witness executes the whole command. Lint also flags rows 1, 2 and 6 as gotest-run-vacuous (NOTICE): anchor the selectors and assert the --- PASS line.
- N3 (deliverable gap, carried from 2026-09-27, still open on main): Task 2 specifies ci_slot_saturation from forge check-run timestamps. flow.go:491-499 reads merged PRs through ghClient but has no check-run reader for the median-CI-wall-clock term. So ci_slot_saturation is never ok, and flowExitCode can never return 0; the "rc=0 only when every source was read" half of row 7 is unreachable. The implementer disclosed this. No follow-up brief referencing a check-run reader was found in docs/streams on main. It needs a routed follow-up item.
- N4 (hygiene): row 4 (non-JSON --bottleneck) writes a dated report into the fixture tree, which leaves any checkout that runs the Verify table dirty. The witness's own post-run lint and any later +dirty stamp inherit this.
- N5 (review question): --flow cannot reach the forge without --forge. computeCISlotSaturation returns at flow.go:463 before it resolves a token or builds a client. Row 6's stub counts zero RoundTrip calls, and the mutation above shows the test has teeth. The test calls computeCISlotSaturation directly and does not drive the full CLI. The rest of computeFlowReport reads only local files.
- N6 (environment): the Linux witness ran rows 1, 2 and 6 with no loopback-related failure; these tests use a RoundTripper stub, not an httptest server. Both statusgen binaries were built from main source (--version dev), not the pinned release.

VERIFY: BLOCKED

### Non-implementer verifier re-run: 2026-10-02T22:19:29Z (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main e1d99484ffd91b649ea45e10a1cecf4ba2a4924b

Hand run of every Verify row as authored, on a darwin host, offline (`KUBECONFIG=/dev/null`; no row contacted the forge), go1.27.1, with HOME and the temp directory pointed at a throwaway scratch directory. The `statusgen` on PATH for rows 8 and 9 reports v1.0.31; rows 3, 4, 5 and 7 build from main source (`statusgen_version` dev). `gate: model`, all four risk answers no. The Verify table and the flow source are byte-for-byte what the 2026-09-27 and 2026-09-30 runs saw: the last commit touching the flow source, its test or its fixture is still the implementing commit 5ea3f4a8b (#1347), and the only later commits to this brief are Evidence landings.


**Execution witness (`statusgen verifyrun --brief docs/streams/graph-execution/brief-07-flow-instruments.md --dry-run`, v1.0.31, darwin, nothing written to the brief):** exit 2; 4 of 9 rows pass, 2 fail, 3 could-not-run.

- Rows 1, 2, 6: could-not-run — check:ci rows need the network-off sandbox (`unshare --net`, a Linux facility); this host is darwin. The hand run above executed all three and they pass.
- Row 3: fail, exit 1, sha256:aac39c608090. Row 5: fail, exit 1, sha256:36b992122e74.
- Row 4: pass, exit 0, sha256:a63d7b84a2b8. Row 7: pass, exit 0, sha256:962becdf1d7b. Row 8: pass, exit 0, sha256:43ef2d468198. Row 9: pass, exit 0, sha256:5993e2a6183d.
- The witness still cuts each Command cell at its first pipe: its own table shows row 3 as `go run . --root testdata/flow/window-a --flow --json` with no jq stage, and rows 7, 8 and 9 ending at `echo rc=$?`. So its row 5 fail is the truncated `go run` exiting 1 (the full row passes by hand), and its passes on rows 7, 8 and 9 show only that the trailing echo ran. The witness's row-4 run left the untracked factory-floor report in the fixture tree; the verifier removed that one untracked directory afterwards and the checkout is clean at the same sha.

**Has the 2026-09-27 verdict changed? No.** Each of the four points cited on #1740, checked against this sha:

- F1 — row 3, clock-dependent window: NOT fixed. The row is unchanged and still carries no `--since/--until`; it fails as written (exit 1, false) and passes with the window pinned to the fixture range. The default 28-day window moves further from the August fixture every day, so this row cannot recover on its own.
- F2 — row 7, exit code read through `go run`: NOT fixed. The row is unchanged; observed rc=1, built binary rc=3.
- F3 — unescaped pipes truncating the witness: NOT fixed. Rows 3, 4, 5, 7, 8 and 9 still carry unescaped pipes in the Command cell, and verifyrun v1.0.31 still splits there (see the witness note above).
- F4 — `ci_slot_saturation` check-run reader (deliverable gap): NOT fixed. The flow source is unchanged since the implementing commit; the comment at flow.go:491-499 still states the median-CI-wall-clock term "has no check-run reader in this brief". `ci_slot_saturation.status` can therefore never be ok, flowExitCode can never return 0, and the rc=0 half of row 7 stays unreachable. No follow-up item for the reader was found: a search of issues for the term returns only #1740.
- #1740 is OPEN. The re-authoring tracker the 2026-09-30 notes point at, #1927, is also OPEN, and its title does not list this brief.
- The inputs that changed on main since the 2026-09-27 record are not the ones that matter here: the brief changed only by Evidence landings, and the flow source, test and fixture did not change at all.

**Other findings:**

- F5 (row 6 mutation depends on a resolvable repo). In a scratch copy that is not a git checkout, the same mutation leaves the test passing: with the flag check disabled the function returns at "no target repo resolved" before any network call, so the stub counts zero. In a git clone whose origin names a forge repo the mutation is caught as recorded in row 6. The test proves the gate only where the target repo resolves; setting `GITHUB_REPOSITORY` inside the test would make it independent of the checkout.
- F6 (row 8 flag). `--consumers` takes `--base`; `--diff-base` is a `--lint` flag. The row passes in its stated context because the default base did the work.
- F7 (row 4 hygiene). The non-JSON `--bottleneck` run writes a dated report into the fixture tree, so any checkout that runs the Verify table ends dirty.
- F8 (review question). `--flow` cannot reach the forge without `--forge`: computeCISlotSaturation returns at flow.go:463 before it resolves a token or builds a client, and row 6's stub plus its mutation show the check has teeth (subject to F5).

**Risk-bearing values** (enumerated over the flow source and the main.go flag additions of 5ea3f4a8b, plus the constants they reuse; all reversible by an edit and a redeploy — this is a read-only reporting instrument, nothing irreversible):

- `ci-hours-per-day` default = `0` @ statusgen/main.go:1694; guard `ciHoursPerDay <= 0` @ statusgen/flow.go:470
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72, returned by flowExitCode @ statusgen/flow.go:629-636; `return 0` @ statusgen/flow.go:636
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, used by `len(secs) < gtSmallN` @ statusgen/flow.go:448
- `len(seen) < 2` @ statusgen/flow.go:423
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (pre-existing, unchanged; the cause of row 3's clock dependence)

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged; flowExitCode returns the shared constant rather than a new literal, so the two instruments cannot drift apart. Observed: the built binary returns 3 on the fixture.
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1694 — the brief says "no default — absent ⇒ could-not-check, never an invented number"; 0 is the absent sentinel and the guard at statusgen/flow.go:470 turns it, and any negative value, into could-not-check before any division.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:423 — the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant and the flow source does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it; that derivation is outside this item's diff and was not re-done here.

**Verdict.** By hand, 7 of 9 rows pass (1, 2, 4, 5, 6, 9, and 8 in its stated implementing-branch context); rows 3 and 7 fail as authored. Both failures are check-definition defects, and the implementation behaves correctly under corrected commands. Nothing has moved since 2026-09-27: the item stays at implemented until the Verify table is re-authored (pin `--since 2026-08-01 --until 2026-09-20` on row 3; build the binary before capturing the exit code on row 7; `--base` on row 8; escape the pipes in rows 3, 4, 5, 7, 8 and 9) and the check-run reader is routed as a follow-up item. Blocker: #1740 (open).

VERIFY: FAIL — check-definition: rows 3 and 7 fail as authored (clock-dependent default window; exit code read through go run); unchanged since 2026-09-27, #1740 open
### Non-implementer verifier re-run: 2026-10-07 (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main 36113a1ddbb3492c213520d561edd09e2f7afca8

Hand run of every Verify row as authored on merged main 36113a1ddbb3 (worktree HEAD == origin/main == git ls-remote origin main), darwin host, go1.27.1, offline (KUBECONFIG=/dev/null, GOPROXY=off, GH_TOKEN/GITHUB_TOKEN unset, throwaway HOME and TMPDIR; no row contacted the forge). Rows 3, 4, 5 and 7 build from main source (statusgen_version dev); rows 8 and 9 use statusgen v1.0.32. gate: model, all four risk answers no, irreversible: no.


**Execution witness** (statusgen verifyrun --brief, non-dry, v1.0.32, darwin; table saved verbatim, brief edit reverted): exit 2. Rows 1, 2, 6 could-not-run (check:ci needs unshare --net, Linux only; the hand run above executed all three and they pass). Row 3 fail exit=1 sha256:1ee9532f1fd6; row 5 fail exit=1 sha256:7b04ee152e12; rows 4, 7, 8, 9 pass exit=0 (d2f1c7e54e0c, 77302fee610f, 3612718686e8, 8cd0be58a3c9). The witness still cuts each Command cell at the first pipe, so its row 5 fail is the truncated go run exiting 1 (full row passes by hand) and its passes on rows 7, 8, 9 show only that the trailing echo ran.

**Changed since the 2026-10-02 record (e1d99484):** the brief, flow_test.go, the fixture, gatetelemetry.go, roadmapdora.go, bottleneck.go and both docs are byte-identical. flow.go changed by one reason string (551a403d, #2312: "no target repo resolved" text, since doratiming.go's doraTargetRepo no longer shells gh repo view); main.go and doratiming.go changed in the same and unrelated commits; statusgen tool v1.0.31 to v1.0.32. None of these touches rows 3 or 7. The blocker #1740 is still OPEN (read 2026-10-07, public API); the re-authoring tracker #1927 is still OPEN and its title still does not list this brief.

**Risk-bearing values** (enumerated over flow.go and the main.go flag additions of 5ea3f4a8, plus the constants they reuse; read-only reporting instrument, every value reversible by an edit and a redeploy, nothing irreversible):
- ci-hours-per-day default = 0 @ statusgen/main.go:1701; guard ciHoursPerDay <= 0 @ statusgen/flow.go:470
- gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72, returned by flowExitCode @ statusgen/flow.go:631,634; return 0 @ statusgen/flow.go:636; malformed return 1 @ statusgen/flow.go:645,650,655,663
- gtSmallN = 5 @ statusgen/gatetelemetry.go:76, used by len(secs) < gtSmallN @ statusgen/flow.go:448
- len(seen) < 2 @ statusgen/flow.go:423
- defaultDoraWindowDays = 28 @ statusgen/roadmapdora.go:37 (pre-existing, unchanged; the cause of row 3's clock dependence)

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged; flowExitCode returns the shared constant, so the two instruments cannot drift. Observed: the built binary returns 3 on the fixture.
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1701 — the brief says "no default — absent ⇒ could-not-check, never an invented number"; 0 is the absent sentinel and the guard at statusgen/flow.go:470 turns it, and any negative value, into could-not-check before any division.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:423 — the resolution is the median gap between distinct regen instants; at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant and flow.go does; why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, outside this item's diff.

**Verdict.** By hand, 7 of 9 rows pass (1, 2, 4, 5, 6, 9, and 8 in its stated implementing-branch context); rows 3 and 7 fail as authored. Both are check-definition defects, unchanged since 2026-09-27: row 3 relies on the default 28-day window, which no longer covers the August 2026 fixture (passes with --since 2026-08-01 --until 2026-09-20); row 7 reads the exit code through go run, which exits 1 for any non-zero child (the built binary returns 3). The implementation behaves correctly under corrected commands. Re-authoring still needed: pin the window on row 3, build the binary before capturing rc on row 7, --base instead of --diff-base on row 8, escape pipes in rows 3, 4, 5, 7, 8, 9. The ci_slot_saturation check-run reader (Task 2 deliverable gap) is still absent (flow.go comment at lines 489-497), so the rc=0 half of row 7 stays unreachable. Status stays implemented. Blocker: #1740 (open).

**VERIFY: FAIL** — check-definition: rows 3 and 7 fail as authored (clock-dependent default window; exit code read through go run); unchanged since 2026-09-27, #1740 open

### Non-implementer verifier run on the re-authored Verify table: 2026-10-11 (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m], verify-desk dispatch) (on-behalf-of human:ian), merged main a4bc0c0cfe0634bef4a4c52c1b7078f1b3f7fd3c

Execution witness (statusgen verifyrun --brief, non-dry, statusgen v1.0.37, darwin, GOFLAGS=-count=1, row scratch files outside the tree):

Verification-Attestation: medici-finance/assay#2527 run=7cbb8d2989d00708245e21af1443d1b7848e2fbb11a6e082707e0bd87a9b1e24 source=a4bc0c0cfe0634bef4a4c52c1b7078f1b3f7fd3c brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=any

Pin: `medici-finance/assay` main `a4bc0c0cfe0634bef4a4c52c1b7078f1b3f7fd3c`. Implementing commit `5ea3f4a8b` (PR #1347). Since then flow.go has changed only in a reason string (551a403df) and a doc comment (5710f4de2). Frontmatter: `gate: model`, risk `{regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. `KUBECONFIG=/dev/null`. No row contacted the forge: rows 5 and 6 unset or stub the token path. The pre-work `deskdispatch --check-verifier` admission returned rc=0, and its binding is the Verification-Attestation line above.

**Witness summary:** verifyrun exit 2. Rows 3, 4, 5, 7, 8 and 9 show `pass exit=0`. Rows 1, 2 and 6 show could-not-run because they are check:ci rows and the witness needs `unshare --net`, which is Linux-only, while this host is darwin. All nine Verify Command cells now escape their pipes, so the witness ran every row as written, not cut off at a pipe.

**Hand run, every row as written at the pin** (go1.27.1 darwin/arm64, same commands, run directly):


**Mutation checks for the `+mutation` rows.** These ran on an out-of-tree copy of statusgen taken with git archive at the pin. The admitted tree was not edited.
- Row 2. The mutation made flowTransitionEdges fabricate a closing edge, 24 h after the last record, for each brief's open interval. TestFlowRefusesOpenInterval then FAILED: `example-app/03 active_work_time = {Status:measured Seconds:86400 …}, want could-not-check`. The test therefore has teeth.
- Row 6. The mutation disabled the `!forgeMode` early return in computeCISlotSaturation. With a resolvable target repo (GITHUB_REPOSITORY=example-org/example-repo), TestFlowForgeGatedOnFlagNotToken FAILED: `RoundTrip was called 1 time(s) with forgeMode=false`. The test therefore has teeth when the target repo resolves. **Caveat (advisory):** with GITHUB_REPOSITORY unset and no git origin, which is the case in the archive copy, the same mutation PASSES. computeCISlotSaturation returns `no target repo resolved` before it builds a client. So the test only detects the mutation if the ambient environment resolves a repo, either through GITHUB_REPOSITORY or through `git remote get-url origin` on the fixture directory. That holds in any git checkout with an origin remote, which includes CI and this verification. Hardening: the test should pin GITHUB_REPOSITORY with t.Setenv so that it stays hermetic. This does not fail the row: as written, it runs in a checkout and the mutation is caught.

**Review question.** Can `--flow` reach the forge without `--forge`? No. computeCISlotSaturation, at flow.go:471, returns could-not-check before it reads a token or builds a client whenever forgeMode is false. The ghClient uses http.DefaultTransport, which row 6's stub replaces. Row 6 asserts zero RoundTrip calls, and the mutation above shows that assertion fails once the gate is removed.

**Deliverable gap (carried, still open; observation, not a row failure).** Task 2 specifies that ci_slot_saturation comes from forge check-run timestamps. On main, flow.go reads merged PRs through ghClient but has no check-run reader for the median-CI-wall-clock-per-PR term, as the in-code comment after the merged-PR count says. The consequences: ci_slot_saturation is never `ok`, flowExitCode can never return 0, and the `rc=0 only when every source was read` half of row 7's Expect cannot be reached today. No Verify row covers a measured saturation, so the re-authored table does not cover this.

**Risk-bearing values.** Enumerated over flow.go and the main.go flag additions of 5ea3f4a8b, plus the constants they reuse. This is a read-only reporting instrument, and every value can be reversed by an edit and a redeploy.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72. flowExitCode returns it at statusgen/flow.go:639 and :642; `return 0` @ statusgen/flow.go:644; `return 1` (malformed or unreadable input) @ statusgen/flow.go:653, :658, :663, :671
- `ci-hours-per-day` flag default = `0` @ statusgen/main.go:1719, guard `ciHoursPerDay <= 0` → could-not-check @ statusgen/flow.go:478
- `len(seen) < 2` (minimum distinct regen instants for a resolution) @ statusgen/flow.go:431
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:456
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37. This predates the brief and is unchanged. It sets the default `--flow` window, which is why row 3 now pins `--since/--until`.

Ranking: none of these values is irreversible. The exit-code contract ranks first because external consumers key on it. The divisor sentinel and the resolution floor come next, then the thin-data floor. The default window ranks last: it is an operational knob.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to pass the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged. flowExitCode returns the shared constant rather than a new literal, so the two instruments cannot drift apart. Observed: the built binary returns 3 on the fixture (row 7).
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1719 — the brief says "no default — absent ⇒ could-not-check, never an invented number". 0 is the absent sentinel, and the `<= 0` guard at statusgen/flow.go:478 turns it, and any negative value, into could-not-check before any division happens.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:431 — the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it. That is outside this item's diff and was not re-derived here.

**Verdict.** All nine rows of the re-authored Verify table pass by hand at the pin. The execution witness passes rows 3, 4, 5, 7, 8 and 9. It records rows 1, 2 and 6 as could-not-run, because check:ci needs a Linux network-off sandbox, and the hand run executed and passed all three. The two earlier check-definition failures are resolved by the re-authoring: row 3 now pins the window, and row 7 reads the exit code from a built binary. Two items stay open as advisory follow-ups, and neither is a row failure: the ci_slot_saturation check-run reader (the deliverable gap) and making TestFlowForgeGatedOnFlagNotToken hermetic.

**VERIFY: PASS** — 9/9 rows pass by hand at a4bc0c0c; witness 6 pass + 3 check:ci could-not-run (darwin, no unshare); advisory: ci_slot_saturation check-run reader still absent
### Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at 0cb90058470f (VERIFY: BLOCKED — environment, rows 1, 2 and 6 witness on medici-finance/assay#1800)

Verification-Attestation: medici-finance/assay#2895 run=797e5c21e7ca1833aa2aeff914745addf0958b9ef830815fcdac3fd50fc7e148 source=0cb90058470f9608f76b96e2055e7327d9c5c178 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong

This is a fresh non-implementer pass against merged main 0cb90058470f9608f76b96e2055e7327d9c5c178 in the attested detached home. The pre-work admission check returned rc=0 before the first row and again after the last row. The home was clean afterwards, ignored files included. Host: darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.41 on PATH for rows 8 and 9. `KUBECONFIG=/dev/null`. No row contacted the forge.

Scratch output (test logs, mktemp captures, the row 7 binary) went outside the home. Row 4 ran in a `--no-hardlinks` scratch clone at the same commit, because the non-JSON bottleneck report writes a dated file under the fixture's docs/reports directory. Since the previous pin a4bc0c0cfe06, flow.go, flow_test.go and the flow fixture are byte-unchanged. The only change in the brief's files is in main.go, and it is unrelated: the verify-integrity/03 lint checks, the --intake-exits flag, and the --check help text.


**Execution witness.** No witness table was produced this pass. Rows 1, 2 and 6 are check:ci rows. The witness re-executes them network-off under `unshare --net`, which is Linux-only, and this host is darwin (medici-finance/assay#1800, still OPEN at this date). A dry-run witness in the scratch clone refused before running any row, because that clone holds no pre-work attestation. Running it in the attested home would let row 4 write its report file into the tree. Every row passed by hand.

**Carried advisories (observations, not row failures).**
- The ci_slot_saturation check-run reader is still absent. flow.go reads merged PRs, but it has no reader for the median-CI-wall-clock-per-PR term. ci_slot_saturation therefore never reaches ok, and the "rc=0 only when every source was read" half of row 7's Expect cannot be reached.
- TestFlowForgeGatedOnFlagNotToken only catches a missing forge gate when a target repo resolves. It should pin GITHUB_REPOSITORY with t.Setenv to stay hermetic.

**Risk-bearing values.** The enumeration covered flow.go, the --flow and --ci-hours-per-day flag additions in main.go, and the constants they reuse. The brief is gate: model with risk all `no`, and it is a read-only reporting instrument: every value can be reversed by an edit and a redeploy.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72. flowExitCode returns it at statusgen/flow.go:639 and :642; `return 0` @ statusgen/flow.go:644; `return 1` @ statusgen/flow.go:653, :658, :663, :671
- `ci-hours-per-day` default `0` @ statusgen/main.go:1730, with the guard `ciHoursPerDay <= 0` @ statusgen/flow.go:478
- `len(seen) < 2` @ statusgen/flow.go:431
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:456
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (predates the brief; operational knob)

Ranking: the exit-code contract first, because consumers key on it. Then the divisor sentinel, then the resolution floor, then the thin-data floor. The default window ranks last.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged. flowExitCode returns the shared constant rather than its own literal, so the two instruments cannot drift. Observed: the built binary returns 3 on the fixture (row 7).
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1730 — the brief says "no default — absent ⇒ could-not-check, never an invented number". 0 is the absent sentinel, and the `<= 0` guard at statusgen/flow.go:478 turns it, and any negative value, into could-not-check before any division.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:431 — the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, which is outside this item's diff; it was not re-derived here. Reversible operational floor.

Still open at this date: medici-finance/assay#1800 (darwin host has no network-off sandbox for the check:ci witness), the same hold the 2026-10-11 outcome record carried.

**VERIFY: BLOCKED** — all 9 rows pass by hand at 0cb90058470f, and both mutation checks are caught. The check:ci witness for rows 1, 2 and 6 needs a Linux network-off runner (environment, medici-finance/assay#1800, still open). gate: model; status stays implemented.

### Non-implementer execution witness — 2026-10-20 claude-opus-5-5 verifier at 22c0ca20c477 (container, network none; VERIFY: BLOCKED — check-definition, row 8 on medici-finance/assay#1915)

Verification-Attestation: medici-finance/assay#3588 run=904f33303c3cf3ffcfcf009adc11e0dd63bb0f8739b3fa261c8831e08eecf20c source=22c0ca20c477ed745a3bc3bae7c81d654e951189 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong

This is a mechanical execution witness against merged main 22c0ca20c477ed745a3bc3bae7c81d654e951189 in the attested detached home. The pre-work admission check returned rc=0 before the witness and again after it. Runner class: a local docker container, image assay-verify:go1.27 (id sha256:955fd6c46c93, built from golang:1.27.2-trixie, git 2.47), started with `--network none`, GOPROXY=off and GOTOOLCHAIN=local, under the engine's default seccomp profile. statusgen and the desk tools were built inside the container from the same tree, and `statusgen verifyrun --sandbox container-netns` (non-dry) produced the table below: 9 pass, 0 fail, 0 could-not-run. This runner clears the environment hold the 2026-10-14 pass carried (medici-finance/assay#1800), under the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). It supersedes the unmerged Evidence in medici-finance/assay#3184, which recorded the same by-hand result at f005cb98440a and the same environment hold. Since 0cb90058470f, flow.go, flow_test.go, the flow fixture, gatetelemetry.go and briefefficiency.go are byte-unchanged, and the Verify table is unchanged.


The substance is the by-hand Evidence block of 2026-10-14 at source 0cb90058470f9608f76b96e2055e7327d9c5c178 above, where all 9 rows passed with 0 failures and both mutation checks were caught; its risk-bearing value lines stand unchanged, because those literals are unchanged at this source.

**VERIFY: BLOCKED** — check-definition: row 8 [consumer-delivery-range] (medici-finance/assay#1915); the closing-time lint refuses a verified flip on it because it pins `--base` but no `--delivery` snapshot, so it needs re-authoring. All 9 rows pass with 0 fail in the network-off container witness at 22c0ca20c477, matching the 9/9 by-hand pass of 2026-10-14, so the environment hold (medici-finance/assay#1800) is cleared; row 8's check definition is the remaining hold.

### Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 1f0b54e745d8 (VERIFY: BLOCKED — check-definition, row 8 on medici-finance/assay#1915)

Verification-Attestation: medici-finance/assay#3908 run=9e2137c1cd4d3faff9c49f1ae28bcf99a3cf45b0f65623dae64976e527b84bac source=1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong

This is a fresh non-implementer pass against merged main 1f0b54e745d84a9f58d15f5d4bb2f9e84a5b52a1 in the attested detached home. The pre-work admission check returned rc=0 before the first row and again after the last row; the home was clean afterwards, ignored files included. Host: darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.54 on PATH for rows 8 and 9. `KUBECONFIG=/dev/null`. No row contacted the forge. TMPDIR pointed at a scratch directory outside the home, so the row 1/2/6 logs, the mktemp captures and the row 7 binary landed there. Row 4 ran in a `--no-hardlinks` scratch clone at the same commit, because the non-JSON bottleneck report writes a dated file under the fixture's docs/reports directory. Since 22c0ca20c477, flow.go, flow_test.go, the flow fixture, gatetelemetry.go and briefefficiency.go are byte-unchanged and the Verify table is unchanged; main.go gained only perf-stage timing calls in the board run path, unrelated to --flow.


**Execution witness.** Rows 1, 2 and 6 are check:ci rows; the network-off container witness of 2026-10-20 at 22c0ca20c477 above covers them, and the code they exercise is byte-unchanged at this source. This pass is by hand on darwin.

**Carried advisories (observations, not row failures).**
- The ci_slot_saturation check-run reader is still absent (no median-CI-wall-clock-per-PR reader), so ci_slot_saturation never reaches ok and the "rc=0 only when every source was read" half of row 7's Expect cannot be reached.
- TestFlowForgeGatedOnFlagNotToken catches a missing forge gate only when a target repo resolves; it should pin GITHUB_REPOSITORY with t.Setenv to stay hermetic.

**Risk-bearing values.** The enumeration covered flow.go, the --flow and --ci-hours-per-day flags in main.go, and the constants they reuse. gate: model, risk all `no`, a read-only reporting instrument; every value is reversible by an edit and a redeploy.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72, returned by flowExitCode at statusgen/flow.go:639 and :642; `return 0` @ statusgen/flow.go:644; `return 1` @ statusgen/flow.go:653, :658, :663, :671
- `ci-hours-per-day` default `0` @ statusgen/main.go:1844, guard `ciHoursPerDay <= 0` @ statusgen/flow.go:478
- `len(seen) < 2` @ statusgen/flow.go:431
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:456
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (predates the brief; operational knob)

Ranking: exit-code contract first (consumers key on it), then the divisor sentinel, the resolution floor, the thin-data floor; the default window last.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged; flowExitCode returns the shared constant, so the two instruments cannot drift. Observed: the built binary returns 3 on the fixture (row 7).
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1844 — the brief says "no default — absent ⇒ could-not-check, never an invented number"; 0 is the absent sentinel and the `<= 0` guard at statusgen/flow.go:478 turns it, and any negative value, into could-not-check before any division.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:431 — the resolution is the median gap between distinct regen instants; two instants are the minimum that form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant and flow.go does; why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, outside this item's diff. Reversible operational floor.

**VERIFY: BLOCKED** — check-definition: row 8 [consumer-delivery-range] (medici-finance/assay#1915, still open); it pins `--base` but no `--delivery` snapshot, so it needs re-authoring before a verified flip. All 9 rows pass by hand at 1f0b54e745d8 (9/9, 0 fail) and both mutation checks are caught. gate: model; status stays implemented.

### Corrective re-pass — 2026-10-22 claude-opus-5-5 verifier at 05dc9fbc88f2 (verifyrun witness; VERIFY: BLOCKED — environment rows 1, 2 and 6 on medici-finance/assay#1800, check-definition row 8 on medici-finance/assay#1915)

This addendum supersedes the 2026-10-21 section above (the section headed "Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 1f0b54e745d8", lines 390-428 at the Evidence PR head 5fa72d4cb). That section is left as landed; the corrections are listed below. It answers the correctness review on medici-finance/assay#3914 (findings F1, F2 and A1).

This is a fresh non-implementer pass against merged main 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 in the attested detached home. The pre-work `deskdispatch --check-verifier` admission returned rc=0 before the witness and again after it; its binding is the Verification-Attestation line under the table. Host: darwin/arm64, go1.27.2, git 2.56.0. `KUBECONFIG=/dev/null`. No row contacted the forge. `refs/remotes/origin/main` resolved to the source commit.

**Delivered code since the prior source.** `git diff --stat 1f0b54e745d8..HEAD` over the brief's delivered paths (statusgen/flow.go, statusgen/flow_test.go, statusgen/testdata/flow, statusgen/main.go, statusgen/gatetelemetry.go, statusgen/briefefficiency.go, docs/iso9001-mapping.md, docs/dependency-graph-design.md, the changelog fragment, the brief) prints only `statusgen/main.go | 10 +++++++++-`. That change adds a `context` subcommand dispatch and its name in the unknown-subcommand help line. It does not touch `--flow`; it moves the `ci-hours-per-day` flag from main.go:1844 to main.go:1852.

**Tools, built from the verified tree (A1).** Every tool a row invokes was built from this source into a scratch directory outside the home, and that directory was first on PATH for the witness. No installed release binary ran a row.

- `cd statusgen && go build -o <scratch>/bin/statusgen .` (exit 0; `--version` prints `dev`). Rows 8 and 9 call `statusgen`, and the witness itself is `statusgen verifyrun`. Rows 3, 4, 5 and 7 use `go run` / `go build` on the tree as written.

**Execution witness (F1).** The witness was run once, in non-dry write mode, at the home root: `PATH=<scratch>/bin:$PATH TMPDIR=<scratch>/tmp statusgen verifyrun --brief docs/streams/graph-execution/brief-07-flow-instruments.md --root <home>`. verifyrun exited 2: rows 3, 4, 5, 7, 8 and 9 pass, and rows 1, 2 and 6 are could-not-run. Those three are check:ci rows, and the witness re-executes them network-off under `unshare --net`, which is Linux-only; this host is darwin (medici-finance/assay#1800, still open). This follows the darwin precedent of the 2026-10-11 section (lines 264-322). The table below is the tool's own output, copied from what it wrote into the Evidence section, with its Runner cells unchanged. Row 4's non-JSON bottleneck run wrote a dated factory-floor report under the fixture's docs/reports directory; the verifier moved that file out of the home after the witness, as the 2026-10-11 pass did.

Verification-Attestation: medici-finance/assay#4015 run=3cd162f4aebfaf21a0e5391ddf6b074957649a3189174d8dbb8fd1141e12d17a source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong

Rows 1, 2 and 6 have no passing witness from this host. The latest witness that covers them is the 2026-10-20 network-off container witness at 22c0ca20c477 (lines 368-388), where all nine rows passed. flow.go, flow_test.go and the flow fixture are byte-unchanged between 22c0ca20c477 and this source. That is context, not acceptance credit for this pass.

**Supplemental probe (no acceptance credit).** Rows 1, 2 and 6 were also run directly with the same commands on the host shell, outside the witness. All three exited 0. Row 1 printed `--- PASS: TestFlow`, `--- PASS: TestFlowRefusesOpenInterval`, `--- PASS: TestFlowWindowExcludesOutOfRange`, `--- PASS: TestFlowForgeGatedOnFlagNotToken`; its prefix also matches TestFlowQueue, which passed. Row 2 printed `--- PASS: TestFlowRefusesOpenInterval`, and row 6 printed `--- PASS: TestFlowForgeGatedOnFlagNotToken`. The statusgen package reported `ok`. The row 2 and row 6 mutation checks were last exercised at 1f0b54e745d8 (lines 399 and 403), and the code they mutate is byte-unchanged since then. For reading the hashes: row 3's report has statusgen_version `dev`, regen_cadence `86400`, model_versions `could-not-check`, resolution.seconds 86400, and example-app/02 eligible_to_start measured at 259200 s (2026-08-04 to 2026-08-07). Row 8's summary is "1 corroborated, 0 disproved, 1 unchecked": CORROBORATED for the iso9001-mapping 9.1.1 row and UNCHECKED for the bottleneck.go stage-age score. Row 9 printed `LINT: PASS` with zero PROBLEM lines. Its NOTICEs naming this brief are row 8 [consumer-delivery-range], the one-sided graph-execution/18 depends edge, and ordering-gate prose at line 163.

**Corrections to the 2026-10-21 section (PR head line numbers).**
- Line 394, "statusgen v1.0.54 on PATH for rows 8 and 9": superseded. At this source, rows 8 and 9 ran on a statusgen built from the verified tree (A1).
- Lines 396-406, the hand-transcribed row table, and line 408, "This pass is by hand on darwin": superseded by the verifyrun witness above (F1). Rows 3, 4, 5, 7, 8 and 9 are witnessed `pass exit=0`. Rows 1, 2 and 6 are could-not-run on this host (medici-finance/assay#1800). Their latest passing witness is the 2026-10-20 container run, which this pass does not count as its own.
- Lines 416 and 424, `ci-hours-per-day` default @ statusgen/main.go:1844: those lines were correct at 1f0b54e745d8. At this source the literal is at statusgen/main.go:1852.
- Line 426, the gtSmallN RISK-VALUE line: it now cites medici-finance/assay#1934, the open `question` issue that asks for exactly this derivation (F2). No new question issue is owed for this value.
- Follow-up only, not corrected here: the older gtSmallN NAMED, NOT DERIVED lines at 124, 160, 223, 258, 319 and 362 (PR head numbering) do not cite medici-finance/assay#1934 either. This addendum leaves them as landed.

**Risk-bearing values.** The enumeration covered flow.go, the --flow and --ci-hours-per-day flags in main.go, and the constants they reuse. The brief is gate: model with risk all `no`, and it is a read-only reporting instrument: every value can be reversed by an edit and a redeploy. Each literal was re-read at this source.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72. flowExitCode returns it at statusgen/flow.go:639 and :642; `return 0` @ statusgen/flow.go:644; `return 1` @ statusgen/flow.go:653, :658, :663, :671
- `ci-hours-per-day` default `0` @ statusgen/main.go:1852, with the guard `ciHoursPerDay <= 0` @ statusgen/flow.go:478
- `len(seen) < 2` @ statusgen/flow.go:431
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:456
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (predates the brief; operational knob)

Ranking: the exit-code contract first, because consumers key on it. Then the divisor sentinel, then the resolution floor, then the thin-data floor. The default window ranks last.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged. flowExitCode returns the shared constant rather than its own literal, so the two instruments cannot drift. Observed: the built binary returns 3 on the fixture (row 7, witnessed).
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1852 — the brief says "no default — absent ⇒ could-not-check, never an invented number". 0 is the absent sentinel, and the `<= 0` guard at statusgen/flow.go:478 turns it, and any negative value, into could-not-check before any division.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:431 — the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, outside this item's diff. The open question medici-finance/assay#1934 tracks that derivation. Reversible operational floor.

**Carried advisories (observations, not row failures).**
- The ci_slot_saturation check-run reader is still absent. ci_slot_saturation therefore never reaches ok, and the "rc=0 only when every source was read" half of row 7's Expect cannot be reached.
- TestFlowForgeGatedOnFlagNotToken catches a missing forge gate only when a target repo resolves. It should pin GITHUB_REPOSITORY with t.Setenv to stay hermetic.

**VERIFY: BLOCKED** — witness at 05dc9fbc88f2: rows 3, 4, 5, 7, 8 and 9 pass exit=0; rows 1, 2 and 6 are could-not-run on darwin (environment, medici-finance/assay#1800); row 8's check definition needs a `--delivery` snapshot (check-definition, medici-finance/assay#1915). No obligation failed. gate: model; status stays implemented.

### Non-implementer verifier run — 2026-10-24 claude-opus-5-5 verifier at cb059eb8c567 (container + host verifyrun witness; VERIFY: BLOCKED — check-definition, row 8 on medici-finance/assay#1915)

Prior attempts, all left as landed: 2026-09-27 at 9585b4b6cc2e FAIL (check-definition, rows 3 and 7), 2026-09-30 at b0088804294b BLOCKED, 2026-10-02 at e1d99484ffd9 FAIL, 2026-10-07 at 36113a1ddbb3 FAIL, 2026-10-11 at a4bc0c0cfe06 PASS by hand, 2026-10-14 at 0cb90058470f BLOCKED (environment, medici-finance/assay#1800), 2026-10-20 at 22c0ca20c477 BLOCKED (row 8, medici-finance/assay#1915), 2026-10-21 at 1f0b54e745d8 BLOCKED (row 8), and the 2026-10-22 corrective re-pass at 05dc9fbc88f2 BLOCKED (rows 1, 2 and 6 environment; row 8 check-definition).

This is a fresh non-implementer pass against merged main cb059eb8c567caa08c557fe7e10b3c01d008f00f in the attested detached home, which was clean for both witnesses. The pre-work `deskdispatch --check-verifier` admission returned rc=0; its binding is the Verification-Attestation line under each table. Host: darwin/arm64, go1.27.2, git 2.56.0. `KUBECONFIG=/dev/null`; GH_TOKEN and GITHUB_TOKEN unset; no row contacted the forge.

**Delivered code since the prior source.** `git diff --stat 05dc9fbc88f2..HEAD` over the brief's delivered paths prints only `statusgen/main.go | 79`. That change adds notice-report `--all`, lint `--json`, the ruling-record flags, a closed-at-base record index, phantom holds and a drive-region claim read. It does not touch `--flow`; it moves the `ci-hours-per-day` flag from main.go:1852 to main.go:1879. flow.go, flow_test.go, the flow fixture, gatetelemetry.go, briefefficiency.go and roadmapdora.go are byte-unchanged.

**Lane split.** Rows 1, 2, 6 and 7 ran in the network-off container witness. Rows 3, 4, 5, 8 and 9 ran in the host witness. The two selections are disjoint and cover all nine rows. Rows 8 and 9 need git history and the full tree. Row 4's non-JSON bottleneck run writes a dated report under the fixture root, which a read-only container mount refuses. Rows 3 and 5 pipe into jq, and the runner image carries no jq. An earlier container attempt in this session also selected rows 3 and 5; both came back could-not-run exit 127 for that reason. Its bracket was never closed and its witness was discarded. A fresh bracket was opened for rows 1, 2, 6 and 7 only.

**Container witness (rows 1, 2, 6, 7).** `statusgen verifyrun --sandbox=container-netns` inside the pinned verify-runner image (linux/amd64, emulated), started with `--network none --read-only --cap-drop ALL`, the home mounted read-only, and no git identity injected. The bracket was opened on the host before the run and closed after it with the home still clean. `statusgen verifyrun --bracket-digest --witness <witness>` returned verdict=match. The witness file follows byte for byte:

Tree-Digest: sha256:47f77b22488dce514f5ae0b66c2af6734cc3a9f12b2e4c658211cc9338eee870
Container-Image: sha256:c2e32c7ff99f67951174e8ff835d928d8999b1bb2ecdc7c63d3775528178640e
Verification-Attestation: medici-finance/assay#4341 run=7cf5a470622ba51fb46e610efc4ee76e87db8613a38f1aa48541fc5e167533c0 source=cb059eb8c567caa08c557fe7e10b3c01d008f00f brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=7cf5a470622ba51fb46e610efc4ee76e87db8613a38f1aa48541fc5e167533c0 source=cb059eb8c567caa08c557fe7e10b3c01d008f00f tree=sha256:47f77b22488dce514f5ae0b66c2af6734cc3a9f12b2e4c658211cc9338eee870 witness=sha256:8b69c0d0aad0cc28f16299c248fee8208244d8495947168024c734d1cf6c5902 opened=2026-10-24T19:50:25Z closed=2026-10-24T19:51:23Z before=receipt after=check-verifier

**Host witness (rows 3, 4, 5, 8, 9).** `PATH=<scratch>/bin:$PATH statusgen verifyrun --brief docs/streams/graph-execution/brief-07-flow-instruments.md --root <home> --rows 3,4,5,8,9` in non-dry write mode at the home root, exit 0. The statusgen on PATH was built from this source into a scratch directory outside the home (`--version` prints `dev`). The table below is what the tool wrote, with its Runner cells unchanged. Row 4's dated factory-floor report was moved out of the home after the witness, as earlier passes did.

Verification-Attestation: medici-finance/assay#4341 run=7cf5a470622ba51fb46e610efc4ee76e87db8613a38f1aa48541fc5e167533c0 source=cb059eb8c567caa08c557fe7e10b3c01d008f00f brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong

**Supplemental readings (no acceptance credit).** These were read from direct reruns of the same commands outside the witness. Row 3: `go run` exits through statusgen's exit 3 as expected. The report has statusgen_version `dev`, regen_cadence `86400`, model_versions `could-not-check`, resolution measured at 86400 s, and example-app/02 eligible_to_start measured at 259200 s (2026-08-04 to 2026-08-07). Row 4 counts 2 constraint lines. Row 5: ci_slot_saturation is could-not-check, with the reason "no GH_TOKEN/GITHUB_TOKEN in the environment — the forge-derived term is unread, never zero". Row 8 summary: "1 corroborated, 0 disproved, 1 unchecked". The iso9001-mapping 9.1.1 row is CORROBORATED (fixed-here). The bottleneck.go stage-age score is UNCHECKED (out-of-scope, unchanged since the merge-base). Row 9 printed `LINT: PASS` with zero PROBLEM lines. Its NOTICEs naming this brief include row 8 [consumer-delivery-range]. The row 2 and row 6 mutation checks were last exercised at 1f0b54e745d8, and the code they mutate is byte-unchanged since then.

**Risk-bearing values.** The enumeration covered flow.go, the --flow and --ci-hours-per-day flags in main.go, and the constants they reuse. The brief is gate: model with risk all `no`, and it is a read-only reporting instrument: every value can be reversed by an edit and a redeploy. Each literal was re-read at this source.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72. flowExitCode returns it at statusgen/flow.go:639 and :642; `return 0` @ statusgen/flow.go:644; `return 1` @ statusgen/flow.go:653, :658, :663, :671
- `ci-hours-per-day` default `0` @ statusgen/main.go:1879, with the guard `ciHoursPerDay <= 0` @ statusgen/flow.go:478
- `len(seen) < 2` @ statusgen/flow.go:431
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:456
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (predates the brief; operational knob)

Ranking: the exit-code contract first, because consumers key on it. Then the divisor sentinel, then the resolution floor, then the thin-data floor. The default window ranks last.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged. flowExitCode returns the shared constant rather than its own literal, so the two instruments cannot drift. Observed: the built binary returns 3 on the fixture (row 7, container witness).
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1879 — the brief says "no default — absent ⇒ could-not-check, never an invented number". 0 is the absent sentinel, and the `<= 0` guard at statusgen/flow.go:478 turns it, and any negative value, into could-not-check before any division.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:431 — the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, outside this item's diff. The open question medici-finance/assay#1934 tracks that derivation. Reversible operational floor.

**Carried advisories (observations, not row failures).**
- The ci_slot_saturation check-run reader is still absent. ci_slot_saturation therefore never reaches ok, and the "rc=0 only when every source was read" half of row 7's Expect cannot be reached.
- TestFlowForgeGatedOnFlagNotToken catches a missing forge gate only when a target repo resolves. It should pin GITHUB_REPOSITORY with t.Setenv to stay hermetic.

**VERIFY: BLOCKED** — check-definition: row 8 [consumer-delivery-range] (medici-finance/assay#1915, still open); it pins `--base` but no `--delivery` snapshot, so it needs re-authoring before a verified flip. Witness at cb059eb8c567: all 9 rows pass exit=0 (rows 1, 2, 6 and 7 in the network-off container, rows 3, 4, 5, 8 and 9 on the host), 0 fail, so the 2026-10-22 environment hold on rows 1, 2 and 6 (medici-finance/assay#1800) no longer applies to this source. No obligation failed. gate: model; status stays implemented.
### Non-implementer verifier run — 2026-10-28 claude-opus-5-5 verifier at 9363e5df55fa (container + host verifyrun witness; VERIFY: BLOCKED — check-definition, row 8 on medici-finance/assay#4729)

This fresh non-implementer pass replaces the earlier re-verify on medici-finance/assay#4732. That run was admitted under the prior tool release, and its follow-up could not be admitted. This pass runs against merged main 9363e5df55fa6f6a9b39cf87d83e4f5648fa6065 in the attested detached home, which was clean for both witnesses. The pre-work `deskdispatch --check-verifier` admission returned rc=0, and its binding is the Verification-Attestation line under each table. Host: darwin/arm64, go1.27.2, git 2.56.0, installed statusgen v1.0.64. `KUBECONFIG=/dev/null`; GH_TOKEN and GITHUB_TOKEN unset for every witness; no row contacted the forge.

**Delivery and delivered code.** Implementation PR #1347 merged as commit 5ea3f4a8bbd6e84527cd55887889f231245aeed3 (first parent 983327a4aee06a0435ccd0c8c3b50cdde0c72a66), read from the forge. Since the previous re-verify source 558f3e56d95e, `git diff --stat` over the brief's delivered paths is empty: flow.go, flow_test.go, the flow fixture, gatetelemetry.go, briefefficiency.go, roadmapdora.go, bottleneck.go, ghfetch.go, main.go and both docs. Since the 2026-10-24 source cb059eb8c567, the only changes are in main.go, ghfetch.go and iso9001-mapping.md. The ghfetch.go change moves the Brief-trailer scan to a shared trailer package, and none of the three changes touches `--flow`. The `ci-hours-per-day` flag is now at main.go:1884.

**Lane split.** Rows 1, 2, 6 and 7 (check:ci) ran in the network-off container witness. Rows 3, 4, 5, 8 and 9 ran in the host witness. The two `--rows` selections are disjoint and cover all nine rows. The runner image has no jq (rows 3 and 5). Rows 8 and 9 need git history. Row 4 writes a dated report under the fixture root, which the read-only mount refuses.

**Container witness (rows 1, 2, 6, 7).** The image is the release-pinned runner `ghcr.io/medici-finance/verify-runner:v1.0.64@sha256:a00e65af51fd8d6d7ddcfd71627486f08d70c7a9bd6bd136f944d1ff526957a0`, the reference named in the v1.0.64 release asset verify-runner-image.txt (its sha256 matches checksums.txt). It ran as linux/amd64 (emulated) under `--network none --read-only --cap-drop ALL` with tmpfs scratch, GOPROXY=off, a read-only module cache, and no git identity injected. The home was mounted read-only. The bracket was opened on the host before the run and closed after it with the home still clean. `statusgen verifyrun --bracket-digest --witness <witness>` returned verdict=match. One earlier container attempt in this pass mounted the home at a path the container engine does not share. verifyrun refused it before any row ("the mounted root ... digests to sha256:e3b0c44298fc..., not the sha256:8b30031d1d49... the host recorded at the open step"), so no rows executed and that attempt wrote no witness. The witness file follows byte for byte:

Tree-Digest: sha256:8b30031d1d490423aa97a887a460fd5d1ed2f777cc502d0b467548ce39497595
Container-Image: sha256:a00e65af51fd8d6d7ddcfd71627486f08d70c7a9bd6bd136f944d1ff526957a0
Verification-Attestation: medici-finance/assay#4753 run=a6ef9df7cd9e935a0bb26a94b88ae522713f24a6a01272ab4e6d5d3dfa578f6a source=9363e5df55fa6f6a9b39cf87d83e4f5648fa6065 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a6ef9df7cd9e935a0bb26a94b88ae522713f24a6a01272ab4e6d5d3dfa578f6a source=9363e5df55fa6f6a9b39cf87d83e4f5648fa6065 tree=sha256:8b30031d1d490423aa97a887a460fd5d1ed2f777cc502d0b467548ce39497595 witness=sha256:972151c7aa77754e47576b33b45bbaa37424ba2ba11233f68b2a4e4c344fd873 opened=2026-10-28T13:51:23Z closed=2026-10-28T13:53:10Z before=receipt after=check-verifier

**Host witness (rows 3, 4, 5, 8, 9).** `statusgen verifyrun --brief docs/streams/graph-execution/brief-07-flow-instruments.md --root <home> --rows 3,4,5,8,9 --dry-run` ran at the home root with the installed statusgen v1.0.64 and exited 0. The table below is the tool's printed witness, copied mechanically with its Runner cells unchanged. After the witness, row 4's dated factory-floor report was moved out of the fixture root, as earlier passes did.

Verification-Attestation: medici-finance/assay#4753 run=a6ef9df7cd9e935a0bb26a94b88ae522713f24a6a01272ab4e6d5d3dfa578f6a source=9363e5df55fa6f6a9b39cf87d83e4f5648fa6065 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong

**Supplemental readings (no acceptance credit).** These come from direct reruns of the same commands outside the witnesses.
- Row 3: `go run` exits through statusgen's exit 3 as expected, and jq prints `true`. The report has statusgen_version `dev`, regen_cadence `86400` and model_versions `could-not-check`. resolution is measured at 86400 s. example-app/02 eligible_to_start is measured at 259200 s (2026-08-04 to 2026-08-07).
- Row 4: the bottleneck report counts 2 constraint lines.
- Row 5: ci_slot_saturation is could-not-check, with the reason "no GH_TOKEN/GITHUB_TOKEN in the environment — the forge-derived term is unread, never zero".
- Row 8: the summary reads "1 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing". The iso9001-mapping 9.1.1 row is CORROBORATED (fixed-here). The bottleneck.go stage-age score is UNCHECKED (out-of-scope, unchanged since the merge-base). The header reads "base 983327a4aee0... (committed diff + uncommitted working tree)".
- Row 8 with both pins, `--delivery 5ea3f4a8bbd6e84527cd55887889f231245aeed3 --base 983327a4aee06a0435ccd0c8c3b50cdde0c72a66`: "base 983327a4...5ea3f4a8... (immutable delivered snapshot)" and the same 1 / 0 / 1 summary.
- Row 9: `LINT: PASS` with zero PROBLEM lines. statusgen v1.0.64 still prints a NOTICE for this brief: "Verify row 8 [consumer-delivery-range] consumer command has no immutable delivery snapshot (a fixed base alone still reads the latest tree and inherited claims); post-merge consumer checks must name --brief and pin both --delivery and its first-parent --base."

**Supplemental mutation probes (no acceptance credit).** These ran on a scratch export of this source, outside the home, offline.
- Row 2: flow.go:352 was mutated to return a measured 259200 s duration for an open in-progress interval. The mutant is caught: "example-app/03 active_work_time = {Status:measured Seconds:259200 ...}, want could-not-check".
- Row 6: flow.go:471 was mutated from `if !forgeMode {` to `if false {`.
  - With no resolvable target repository (no GITHUB_REPOSITORY and no git directory), the mutant survives and the test reports `ok`.
  - With `GITHUB_REPOSITORY=example-org/example-app`, the mutant is caught: "RoundTrip was called 1 time(s) with forgeMode=false".
  - So row 6's container witness cannot detect a missing flag gate. The row is not risk-bearing (risk all `no`, no risk-bearing tag), so this is an advisory, not a failed obligation. It is already recorded on medici-finance/assay#4729.

**Risk-bearing values.** The enumeration covered flow.go, the --flow and --ci-hours-per-day flags in main.go, and the constants they reuse. The brief is gate: model with risk all `no`. It is a read-only reporting instrument, so every value can be reversed by an edit and a redeploy. Each literal was re-read at this source.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72; flowExitCode returns it at statusgen/flow.go:639 and :642; `return 0` @ statusgen/flow.go:644; `return 1` @ statusgen/flow.go:653, :658, :663, :671
- `ci-hours-per-day` default `0` @ statusgen/main.go:1884, with the guard `ciHoursPerDay <= 0` @ statusgen/flow.go:478
- `len(seen) < 2` @ statusgen/flow.go:431
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:456
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (predates the brief; operational knob)

Ranking: the exit-code contract ranks first, because consumers key on it. The divisor sentinel comes next, then the resolution floor and the thin-data floor. The default window ranks last.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged. flowExitCode returns the shared constant rather than its own literal, so the two instruments cannot drift. Observed: the built binary returns 3 on the fixture (row 7, container witness).
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1884 — the brief says "no default — absent ⇒ could-not-check, never an invented number". 0 is the absent sentinel. The `<= 0` guard at statusgen/flow.go:478 turns 0, and any negative value, into could-not-check before any division.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:431 — the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, outside this item's diff. The open question medici-finance/assay#1934 tracks that derivation. Reversible operational floor.

**Carried advisories (observations, not row failures).**
- The ci_slot_saturation check-run reader is still absent. ci_slot_saturation therefore never reaches ok, and the "rc=0 only when every source was read" half of row 7's Expect cannot be reached.
- Row 6 is non-discriminating without a resolvable target repository (probe above). Pinning `t.Setenv("GITHUB_REPOSITORY", "example-org/example-app")` in TestFlowForgeGatedOnFlagNotToken would make it discriminate wherever it runs (medici-finance/assay#4729).

**Blockers.**
- medici-finance/assay#4729 — blocker_kind check-definition. Row 8 pins only `--base` and no `--delivery` snapshot. It needs a reviewed Command-only amendment that pins `--delivery 5ea3f4a8bbd6e84527cd55887889f231245aeed3 --base 983327a4aee06a0435ccd0c8c3b50cdde0c72a66`, followed by fresh dispatch. Next actor: the brief author.

**VERIFY: BLOCKED** — check-definition: row 8 [consumer-delivery-range] (medici-finance/assay#4729). Witness at 9363e5df55fa: all 9 rows pass exit=0 (rows 1, 2, 6 and 7 in the closed network-off container bracket; rows 3, 4, 5, 8 and 9 on the host), 0 fail, 0 could-not-run. Rows 1, 2 and 6 were observed in that bracket, so the earlier environment hold (medici-finance/assay#1800) no longer applies. No obligation failed. gate: model; status stays implemented.
### Non-implementer verifier run — 2026-10-30 claude-opus-5-5 verifier at 7b0fa99b57c3 (container + host verifyrun witness; VERIFY: FAIL — rows 1 and 9, implementation, on medici-finance/assay#2715 and medici-finance/assay#4823)

This fresh non-implementer pass runs against merged main 7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 in the attested detached home, which was clean for both witnesses. The pre-work `deskdispatch --check-verifier` admission returned rc=0, and its binding is the Verification-Attestation line under each table. Host: darwin/arm64, git 2.56.0, installed statusgen v1.0.66, docker 29.8.2. `KUBECONFIG=/dev/null`; GH_TOKEN and GITHUB_TOKEN unset for every witness; no row contacted the forge.

**Delivery and delivered code.** Implementation PR #1347 merged as commit 5ea3f4a8bbd6e84527cd55887889f231245aeed3 (first parent 983327a4aee06a0435ccd0c8c3b50cdde0c72a66). Since the previous source 9363e5df55fa, the only change among the brief's delivered paths is in statusgen main.go (the verify-queue type alias, the witness-inputs lint and the witnessdigest verb); none touches `--flow`. The `ci-hours-per-day` flag is now at main.go:1871. A new test, TestFlowCard in flow_52_test.go (commit c8f2b8d71d88, after the delivery), also matches row 1's `^TestFlow` selector.

**Lane split.** Rows 1, 2, 6 and 7 (check:ci) ran in the network-off container witness. Rows 3, 4, 5, 8 and 9 ran in the host witness. The two `--rows` selections are disjoint and cover all nine rows. The runner image has no jq (rows 3 and 5), rows 8 and 9 need git history, and row 4 writes a dated report under the fixture root, which the read-only mount refuses. That report was moved out of the home after the host witness so the home holds only this Evidence edit.

**Container witness (rows 1, 2, 6, 7).** The image is the release-pinned runner `ghcr.io/medici-finance/verify-runner:v1.0.66@sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175`, the reference named in the v1.0.66 release asset verify-runner-image.txt (its sha256 matches checksums.txt). It ran as linux/amd64 (emulated) under `--network none --read-only --cap-drop ALL --security-opt no-new-privileges` as a non-root user, with tmpfs scratch, GOPROXY=off, GOFLAGS=-mod=readonly and no git identity injected. The home and its git directory were mounted read-only. The bracket was opened on the host before the run and closed after it with the home still clean. `statusgen verifyrun --bracket-digest --witness <witness>` returned verdict=match (span-lines tree-digest:1, container-image:1, attestation:1). The witness file follows byte for byte:

Tree-Digest: sha256:8a4ed420c7b398b85b7db0f4180194627b6e1f6af13556ea76863e4d1edf28e8
Container-Image: sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175
Verification-Attestation: medici-finance/assay#4929 run=09f9c2de1c5044b2bcf3e07b66f6a96ab64e09b5e31a6d1f2b4a42266a5bc6c5 source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=09f9c2de1c5044b2bcf3e07b66f6a96ab64e09b5e31a6d1f2b4a42266a5bc6c5 source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 tree=sha256:8a4ed420c7b398b85b7db0f4180194627b6e1f6af13556ea76863e4d1edf28e8 witness=sha256:4f4e91a804c34afb954ee298aee4fe9bd32af6a4e136aa18308fc2434347b1c4 opened=2026-10-30T00:41:30Z closed=2026-10-30T00:46:13Z before=receipt after=check-verifier

**Host witness (rows 3, 4, 5, 8, 9).** `statusgen verifyrun --rows 3,4,5,8,9` (non-dry, rc=1) on the host wrote this table:

Verification-Attestation: medici-finance/assay#4929 run=09f9c2de1c5044b2bcf3e07b66f6a96ab64e09b5e31a6d1f2b4a42266a5bc6c5 source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong

**Row readings.**
- Row 1 FAIL (exit=1, empty stdout). verifyrun's admitted row environment always sets GIT_CONFIG_COUNT (with GIT_CONFIG_NOSYSTEM, GIT_NO_REPLACE_OBJECTS and the grep pattern pins). Under it, TestFlowCard/identity_and_revisions fails at flow_52_test.go:66: "missing revision/decision links: {... SourceRevision: ... Unavailable:source revision unavailable or brief differs from HEAD}". So `go test` exits 1 and the `&&` chain never reaches the grep. The four tests this brief delivered (TestFlow, TestFlowRefusesOpenInterval, TestFlowWindowExcludesOutOfRange, TestFlowForgeGatedOnFlagNotToken) pass in every run. The failing test is outside this brief's diff, but the obligation as written failed. This is the open non-hermetic git-fixture class on medici-finance/assay#2715. TestFlowCard is a new member of that class and #2715 does not name it yet.
- Rows 2, 6, 7 pass. Row 7's built binary returns rc=3 (could-not-check) on the fixture.
- Rows 3, 4, 5 pass on the host.
- Row 8 pass exit=0: "summary: 1 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing" (the docs/iso9001-mapping.md row is CORROBORATED; statusgen/bottleneck.go is UNCHECKED and out-of-scope, unchanged since the merge-base). The check-definition defect on medici-finance/assay#4729 still stands: lint still prints "Verify row 8 [consumer-delivery-range] consumer command has no immutable delivery snapshot". Row 8's exit is recorded as observed, and the definition repair is still owed.
- Row 9 FAIL (exit=1): `LINT: FAIL 1 problem(s)`. The only PROBLEM is in another brief: "desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required". No PROBLEM names graph-execution/07. This is the main-wide lint red tracked on medici-finance/assay#4823 (open).

**Supplemental probes (no acceptance credit; diagnosis only).**
- Row 1, same command, same pinned image, network off, without the admitted row environment: rc=0. All six `TestFlow*` tests pass (TestFlowQueue, TestFlowCard, TestFlow, TestFlowRefusesOpenInterval, TestFlowWindowExcludesOutOfRange, TestFlowForgeGatedOnFlagNotToken).
- The same run with the admitted row variables added gives rc=1 and `--- FAIL: TestFlowCard/identity_and_revisions` (flow_52_test.go:66).
- On the darwin host, `go test -run '^TestFlowCard$'` passes when run plain. With GIT_CONFIG_COUNT=1 as the only addition, it fails the same way. Any GIT_CONFIG_COUNT moves statusgen's git reads onto the native git profile, and that profile does not resolve the fixture's source revision.
- Row 9: a plain `statusgen --root . --lint` on the clean home before this Evidence edit gave rc=1 with the same single desktools-v2/65 PROBLEM.

**Risk-bearing values.** The enumeration covered flow.go, the --flow and --ci-hours-per-day flags in main.go, and the constants they reuse. The brief is gate: model with risk all `no`. It is a read-only reporting instrument, so every value can be reversed by an edit and a redeploy. Each literal was re-read at this source.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72; flowExitCode returns it at statusgen/flow.go:639 and :642; `return 0` @ statusgen/flow.go:644; `return 1` @ statusgen/flow.go:653, :658, :663, :671
- `ci-hours-per-day` default `0` @ statusgen/main.go:1871, with the guard `ciHoursPerDay <= 0` @ statusgen/flow.go:478
- `len(seen) < 2` @ statusgen/flow.go:431
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:456
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (predates the brief; operational knob)

Ranking: the exit-code contract ranks first, because consumers key on it. The divisor sentinel comes next, then the resolution floor and the thin-data floor. The default window ranks last.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged. flowExitCode returns the shared constant rather than its own literal, so the two instruments cannot drift. Observed: the built binary returns 3 on the fixture (row 7, container witness).
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1871 — the brief says "no default — absent ⇒ could-not-check, never an invented number". 0 is the absent sentinel. The `<= 0` guard at statusgen/flow.go:478 turns 0, and any negative value, into could-not-check before any division.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:431 — the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, outside this item's diff. The open question medici-finance/assay#1934 tracks that derivation. Reversible operational floor.

**Carried advisories (observations, not row failures).**
- The ci_slot_saturation check-run reader is still absent. ci_slot_saturation therefore never reaches ok, and the "rc=0 only when every source was read" half of row 7's Expect cannot be reached.
- Row 6 cannot detect a missing forge gate unless a target repository resolves. Pinning `t.Setenv("GITHUB_REPOSITORY", "example-org/example-app")` in TestFlowForgeGatedOnFlagNotToken would fix that wherever it runs (medici-finance/assay#4729).
- Row 1's unanchored `^TestFlow` selector now also captures TestFlowQueue and TestFlowCard, which come from later briefs. Any failure in them reds this row.

**Blockers.**
- medici-finance/assay#2715 — blocker_kind implementation (row 1). Git-fixture tests fail under verifyrun's admitted row environment. TestFlowCard/identity_and_revisions should be attached to that issue as a further instance. Next actor: the owner of TestFlowCard, or of the admitted-env profile.
- medici-finance/assay#4823 — blocker_kind implementation (row 9). Main-wide lint red on desktools-v2/65's acceptance transition. Next actor: the owner of that transition.
- medici-finance/assay#4729 — check-definition (row 8, carried). Row 8 needs a reviewed Command-only amendment that pins `--delivery 5ea3f4a8bbd6e84527cd55887889f231245aeed3 --base 983327a4aee06a0435ccd0c8c3b50cdde0c72a66`. Next actor: the brief author.

**VERIFY: FAIL** — implementation: row 1 (TestFlowCard under the admitted row environment, medici-finance/assay#2715) and row 9 (main-wide lint PROBLEM on desktools-v2/65, medici-finance/assay#4823); row 8 check-definition still owed (medici-finance/assay#4729). Witness at 7b0fa99b57c3: 7 of 9 rows pass, 2 fail, 0 could-not-run (rows 1, 2, 6 and 7 in the closed network-off container bracket; rows 3, 4, 5, 8 and 9 on the host). The tests this brief delivered pass, and neither failing row names this brief's code. gate: model; status stays implemented.
### Non-implementer verifier run — 2026-11-11 claude-opus-5-5 verifier at 6a950da71703 (container + host verifyrun witness; VERIFY: FAIL — rows 1 and 9, implementation, on medici-finance/assay#2715 and medici-finance/assay#4823)

This fresh non-implementer pass runs against merged main 6a950da71703892fb2fc82e6947cf2c22916c812 in the attested detached home, which was clean for both witnesses. The wake was a change to statusgen/flow_test.go (commit 238a462d08bf, which pins GITHUB_REPOSITORY in TestFlowForgeGatedOnFlagNotToken for medici-finance/assay#4729) and the desk-tools release. The pre-work `deskdispatch --check-verifier` admission returned rc=0 before the witnesses and again after them, and its binding is the Verification-Attestation line under each table. `deskpathguard rederive` found 9 rows, all from-base, 0 author-added. Host: darwin/arm64, git 2.56.0, installed statusgen v1.0.82, docker 29.9.3. `KUBECONFIG=/dev/null`; GH_TOKEN and GITHUB_TOKEN unset for every witness; no row contacted the forge.

**Delivery and delivered code.** Implementation PR #1347 merged as commit 5ea3f4a8bbd6e84527cd55887889f231245aeed3 (first parent 983327a4aee06a0435ccd0c8c3b50cdde0c72a66). Since the previous source 7b0fa99b57c3, statusgen/flow.go, gatetelemetry.go and roadmapdora.go are unchanged. statusgen main.go moved, and the `ci-hours-per-day` flag now sits at main.go:1887. The only change to this brief's tests is the row 6 pin above.

**Lane split.** Rows 1, 2, 6 and 7 (check:ci) ran in the network-off container witness. Rows 3, 4, 5, 8 and 9 ran in the host witness. The two `--rows` selections are disjoint and cover all nine rows. The host run used `--dry-run`, so the home holds no Evidence edit; the table below is its printed output. Row 4 writes a dated report under the fixture root. That report was moved out of the home after the host witness, and the home was clean again before the closing admission check.

**Container witness (rows 1, 2, 6, 7).** The image is the release-pinned runner `ghcr.io/medici-finance/verify-runner:v1.0.82@sha256:43db6da8cd159b2c822af62bb859f1a305637c066ea1a750df16dfd5d7b99563`, the reference named in the v1.0.82 release asset verify-runner-image.txt (its sha256 matches checksums.txt). It ran natively as linux/arm64 under `--network none --read-only --cap-drop ALL --security-opt no-new-privileges` as a non-root user. It had tmpfs scratch, a throwaway HOME, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, and the bracket's module cache mounted read-only. The home and its git directory were mounted read-only. The bracket was opened on the host before the run and closed after it with the home still clean. `statusgen verifyrun --bracket-digest --witness <witness>` returned verdict=match (span-lines tree-digest:1, container-image:1, attestation:1). The witness file follows byte for byte:

Tree-Digest: sha256:3044a374fcb6c2511323cfd61bae3ba0546a1269c7a924250311114ad6ce1230
Container-Image: sha256:43db6da8cd159b2c822af62bb859f1a305637c066ea1a750df16dfd5d7b99563
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6164 run=21a0c5e4e9e16ef1fe9ac25df196824bdfce252d35c95f064db9533f514e358e source=6a950da71703892fb2fc82e6947cf2c22916c812 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=21a0c5e4e9e16ef1fe9ac25df196824bdfce252d35c95f064db9533f514e358e source=6a950da71703892fb2fc82e6947cf2c22916c812 tree=sha256:3044a374fcb6c2511323cfd61bae3ba0546a1269c7a924250311114ad6ce1230 witness=sha256:93993b47a4ffb9da1795ef3749af50f8f674778345e52ae3c038dfd57abc254b opened=2026-11-11T18:15:48Z closed=2026-11-11T18:16:51Z before=receipt after=check-verifier

**Host witness (rows 3, 4, 5, 8, 9).** `statusgen verifyrun --rows 3,4,5,8,9 --dry-run` (rc=1) on the host printed this table:

Verification-Attestation: medici-finance/assay#6164 run=21a0c5e4e9e16ef1fe9ac25df196824bdfce252d35c95f064db9533f514e358e source=6a950da71703892fb2fc82e6947cf2c22916c812 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong

**Row readings.**
- Row 1 FAIL (exit=1, empty stdout). verifyrun's admitted row environment sets GIT_CONFIG_COUNT. Under it, TestFlowCard/identity_and_revisions fails at statusgen/flow_52_test.go:66 with "missing revision/decision links: {... SourceRevision: ... Unavailable:source ...}". So `go test` exits 1 and the `&&` chain never reaches the grep. This is the same failure as the 2026-10-30 run. The four tests this brief delivered (TestFlow, TestFlowRefusesOpenInterval, TestFlowWindowExcludesOutOfRange, TestFlowForgeGatedOnFlagNotToken) pass. The failing test is outside this brief's diff, but the obligation as written failed. This is the open non-hermetic git-fixture class on medici-finance/assay#2715, which already carries TestFlowCard as an instance in its comments.
- Rows 2, 6 and 7 pass. Row 7's built binary returns rc=3 (could-not-check) on the fixture.
- Rows 3, 4 and 5 pass on the host.
- Row 8 pass exit=0: "summary: 1 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing". The docs/iso9001-mapping.md row is CORROBORATED. statusgen/bottleneck.go is UNCHECKED and out-of-scope, unchanged since the merge-base. The check-definition defect on medici-finance/assay#4729 still stands: lint still prints a NOTICE, "Verify row 8 [consumer-delivery-range] consumer command has no immutable delivery snapshot".
- Row 9 FAIL (exit=1): `LINT: FAIL 3 problem(s)`. All three PROBLEMs are in other briefs and are the same acceptance-transition class: "desk-tools/37", "desktools-v2/65" and "forge-neutral/54", each "protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required". No PROBLEM names graph-execution/07. This is the main-wide lint red tracked on medici-finance/assay#4823 (open). That issue names desktools-v2/65; desk-tools/37 and forge-neutral/54 are further instances.

**Supplemental probes (no acceptance credit; diagnosis only).** Each probe ran in the same pinned image, network off.
- Row 1 command run without the admitted row environment: rc=0, and all nine `TestFlow*` tests pass. The same command with only GIT_CONFIG_COUNT=1 added: rc=1, `--- FAIL: TestFlowCard/identity_and_revisions` (flow_52_test.go:66).
- Row 6 mutation: in an exported copy of this source with no .git, the `--forge` gate at statusgen/flow.go:471 was disabled. TestFlowForgeGatedOnFlagNotToken then FAILS: "RoundTrip was called 1 time(s) with forgeMode=false". On the unmutated source it passes (row 6). The GITHUB_REPOSITORY pin therefore makes row 6 discriminating in a hermetic tree, which settles the row 6 half of medici-finance/assay#4729.
- Row 2 mutation: the open-interval branch at statusgen/flow.go:352 was made to return a measured 3600-second duration. TestFlowRefusesOpenInterval then FAILS at flow_test.go:123 ("want could-not-check (open in-progress interval, no closing record)").
- Row 9: a plain `statusgen --root . --lint` on the clean home gave rc=1 with the same three PROBLEMs.

**Risk-bearing values.** The enumeration covered flow.go, the --flow and --ci-hours-per-day flags in main.go, and the constants they reuse. The brief is gate: model with risk all `no`. It is a read-only reporting instrument, so every value can be reversed by an edit and a redeploy. Each literal was re-read at this source.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72; flowExitCode returns it at statusgen/flow.go:639 and :642; `return 0` @ statusgen/flow.go:644; `return 1` @ statusgen/flow.go:653, :658, :663, :671
- `ci-hours-per-day` default `0` @ statusgen/main.go:1887, with the guard `ciHoursPerDay <= 0` @ statusgen/flow.go:478
- `len(seen) < 2` @ statusgen/flow.go:431
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:456
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (predates the brief; operational knob)

Ranking: the exit-code contract ranks first, because consumers key on it. The divisor sentinel comes next, then the resolution floor and the thin-data floor. The default window ranks last.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged. flowExitCode returns the shared constant rather than its own literal, so the two instruments cannot drift. Observed: the built binary returns 3 on the fixture (row 7, container witness).
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1887 — the brief says "no default — absent ⇒ could-not-check, never an invented number". 0 is the absent sentinel. The `<= 0` guard at statusgen/flow.go:478 turns 0, and any negative value, into could-not-check before any division.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:431 — the resolution is the median gap between distinct regen instants, and at least two instants are needed to form one gap.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, outside this item's diff. The open question medici-finance/assay#1934 tracks that derivation. Reversible operational floor.

**Carried advisories (observations, not row failures).**
- The ci_slot_saturation check-run reader is still absent. ci_slot_saturation therefore never reaches ok, and the "rc=0 only when every source was read" half of row 7's Expect cannot be reached.
- Row 1's unanchored `^TestFlow` selector now captures nine tests, five of them from later briefs (TestFlowCompat, TestFlowContext, TestFlowWaits, TestFlowQueue, TestFlowCard). Any failure in them reds this row.

**Blockers.**
- medici-finance/assay#2715 — blocker_kind implementation (row 1). Git-fixture tests fail under verifyrun's admitted row environment; TestFlowCard/identity_and_revisions is the instance here. Next actor: the owner of TestFlowCard, or of the admitted-env profile.
- medici-finance/assay#4823 — blocker_kind implementation (row 9). Main-wide lint red on the acceptance transitions of desk-tools/37, desktools-v2/65 and forge-neutral/54. Next actor: the owners of those transitions.
- medici-finance/assay#4729 — check-definition (row 8, carried). Row 8 needs a reviewed Command-only amendment that pins `--delivery 5ea3f4a8bbd6e84527cd55887889f231245aeed3 --base 983327a4aee06a0435ccd0c8c3b50cdde0c72a66`. Next actor: the brief author. Its row 6 half is now settled (see the mutation probe).

**VERIFY: FAIL** — implementation: row 1 (TestFlowCard under the admitted row environment, medici-finance/assay#2715) and row 9 (main-wide lint PROBLEMs on three other briefs' acceptance transitions, medici-finance/assay#4823); row 8 check-definition still owed (medici-finance/assay#4729). Witness at 6a950da71703: 7 of 9 rows pass, 2 fail, 0 could-not-run (rows 1, 2, 6 and 7 in the closed network-off container bracket; rows 3, 4, 5, 8 and 9 on the host). The tests this brief delivered pass, both mutation checks are caught, and neither failing row names this brief's code. gate: model; status stays implemented.
### Non-implementer verifier run — 2026-12-14 claude-opus-5-5 verifier at af683a2dfcd0 (container + host verifyrun witness; VERIFY: FAIL — row 9, check-definition: the authored row is outside the rule-51 class)

This fresh non-implementer pass ran against merged main af683a2dfcd041f36b9a0a210cb3e69009bdc867 in the attested detached home, bound by medici-finance/assay#8851. `deskdispatch --check-verifier` admitted the home before the run and again after it (rc=0 both times). Row 4's `--bottleneck` run writes a dated factory-floor report under the fixture's docs/reports directory. That file was moved out of the home before each later step, so the tree was clean when the bracket opened and when it closed.

**Delivery and delivered code.** Implementation PR #1347 merged as commit 5ea3f4a8bbd6e84527cd55887889f231245aeed3 (first parent 983327a4aee06a0435ccd0c8c3b50cdde0c72a66). Since the previous source 6a950da71703, statusgen/flow.go changed only through graph-execution/45 (commits 6e043f0f14 and 0afce09c73, 26 lines added and 5 removed). Those commits add receipt-satisfied depends: edges to eligibleAt. statusgen/flow_test.go has not changed.

**Lane split.** The current table classes rows 1, 2 and 6 as check:ci, so they ran in the network-off container witness. Rows 3, 4, 5, 7, 8 and 9 are check rows and ran in the host witness, before the bracket opened. The two `--rows` selections are disjoint and together cover all nine rows. The host run used `--dry-run`, so the home holds no Evidence edit. Fail-first selected no rows: no row's text names a risk-bearing, live, mutating or end-to-end obligation, and every risk answer in the brief is `no`.

**Container witness (rows 1, 2, 6).** The image is the release-pinned runner `ghcr.io/medici-finance/verify-runner:v1.0.101@sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b`. It ran with `--network none --read-only --cap-drop ALL --security-opt no-new-privileges` under the host uid, plus the module-cache, git-history and GOPROXY=off / GOTOOLCHAIN=local / GOFLAGS=-mod=readonly flags that `--open-bracket` printed. The home was mounted read-only, /tmp was an exec tmpfs, and GOCACHE was on that tmpfs. `--bracket-digest` returned verdict=match (span-lines=tree-digest:1,container-image:1,attestation:1).

Tree-Digest: sha256:96ab83aeaba40a753bec7729c75b8ec5f6bd703cb2ea58a39f4338863c9a709c
Container-Image: sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#8851 run=bcd5ae1e31cc75a9245115b58b836ea3273c502cb55f72fc8bc01660e893d8be source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=bcd5ae1e31cc75a9245115b58b836ea3273c502cb55f72fc8bc01660e893d8be source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 tree=sha256:96ab83aeaba40a753bec7729c75b8ec5f6bd703cb2ea58a39f4338863c9a709c witness=sha256:facdaf5b65bd80890e6cbdbe5c568e8e13a263d5a55e8b76ddf0f2c7317f190c opened=2026-12-14T02:15:46Z closed=2026-12-14T02:29:46Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

**Host witness (rows 3, 4, 5, 7, 8, 9).** On the host, `statusgen verifyrun --rows 3,4,5,7,8,9 --dry-run` (rc=1) printed this table:

Verification-Attestation: medici-finance/assay#8851 run=bcd5ae1e31cc75a9245115b58b836ea3273c502cb55f72fc8bc01660e893d8be source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong

**Row readings.**
- Rows 1, 2 and 6 pass in the container (exit=0). Row 1's `^TestFlow` selector passes under the admitted row environment at this source. The failure recorded on 2026-11-11 under medici-finance/assay#2715 does not reproduce here.
- Rows 3, 4 and 5 pass on the host. Row 3's jq returns true over the window-a fixture, and row 4 counts 2 `constraint` lines. Row 5 shows ci_slot_saturation as could-not-check with the forge variables unset.
- Row 7 passes: the built binary returns rc=3 (could-not-check) on the fixture.
- Row 8 passes with exit=0: "summary: 1 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing". The docs/iso9001-mapping.md row is CORROBORATED. statusgen/bottleneck.go is UNCHECKED, out of scope, and unchanged since the merge-base. Lint still prints NOTICE [consumer-delivery-range]: the row carries no immutable delivery snapshot (medici-finance/assay#4729, carried).
- Row 9 FAILS with exit=1: `LINT: FAIL 6 problem(s)`. All six PROBLEMs are in other briefs and share one class, "protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required". The briefs are agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. None is in this brief.
  Rule 51 credits a clean-lint row only through `statusgen verifyrun --rule51`, and only when the row command is in the exact rule-51 class. This row's authored command, `statusgen --root . --lint; rc=$?; echo rc=$rc; test "$rc" -eq 0`, carries `;` and `$`. rule51CommandClass (statusgen/rule51.go:86) therefore puts it outside the class, and no admitted run can stamp it.
  The row needs a reviewed protected-row repair to the class form, `statusgen --root . --lint` with Expect exit 0 / `LINT: PASS`, before it can be credited.

**Supplemental probes (no acceptance credit; diagnosis only).**
- Row 9 diagnostic. This was a forge-enabled hand run, recorded here for a reader only. It is not a rule-36 witness and rule 51 never credits it.

```
command: statusgen --root . --lint --acceptance-forge   (host, clean home at af683a2dfcd0, verifier read credential)
date: 2026-12-14 (02:30:03Z to 02:35:15Z)   ran by: non-implementer verifier (as stated, not derived)
exit: 0   state: pass   primary output: LINT: PASS
approval reads: 40 stderr lines "acceptance transition: reading approval <url>"
combined output: sha256:2332933051c8991f3409d1a3b94f645a176c2d8f3c0ecff45538134c3053d903
```

The probe shows that all six offline PROBLEMs come from the approval read, which only works against the forge. None is a defect in this brief's deliverable. What still blocks the row is its form.

**Risk-bearing values.** The enumeration covered flow.go, the --flow and --ci-hours-per-day flags in main.go, and the constants they reuse. The brief is gate: model with risk all `no`. It is a read-only reporting instrument, so every value can be reversed by a code change, and none is a money, credential or production knob.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72; flowExitCode returns it at statusgen/flow.go:660 and :663; `return 0` @ statusgen/flow.go:665; `return 1` @ statusgen/flow.go:674, :679, :684, :692
- `ci-hours-per-day` default `0` @ statusgen/main.go:1898, with the guard `ciHoursPerDay <= 0` @ statusgen/flow.go:498
- the `!forgeMode` gate @ statusgen/flow.go:491
- `len(seen) < 2` @ statusgen/flow.go:451
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:476
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (predates the brief; an operational knob)

Ranking: the exit-code contract ranks first, because consumers key on it. The forge gate is second, then the divisor sentinel, the resolution floor and the thin-data floor. The default window is last.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged. flowExitCode returns the shared constant rather than a second literal, and row 7 witnesses rc=3.
RISK-VALUE: DERIVED — !forgeMode gate @ statusgen/flow.go:491 — the brief's reviewer question requires that only an explicit --forge reaches the network. The gate keys on the flag alone, never on the environment. Row 6 (TestFlowForgeGatedOnFlagNotToken) passes in the network-off container.
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1898 — the brief says "no default — absent ⇒ could-not-check, never an invented number". 0 is the absent sentinel, and the `<= 0` guard at statusgen/flow.go:498 turns 0 or any negative value into could-not-check.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:451 — the resolution is the median gap between distinct regen instants, and forming one gap takes at least two instants.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, outside this item's diff.
RISK-VALUE: N/A — defaultDoraWindowDays = 28 @ statusgen/roadmapdora.go:37 — it predates this brief and is not in its diff.

**Carried advisories (observations, not row failures).**
- The ci_slot_saturation check-run reader is still absent. ci_slot_saturation therefore never reaches ok, and the "rc=0 only when every source was read" half of row 7's Expect cannot be reached.
- Row 1's unanchored `^TestFlow` selector also captures later briefs' TestFlow* tests, so a failure in any of them reds this row.

**Blockers.**
- Row 9, check-definition. The authored row command sits outside the rule-51 class, so a clean forge-enabled lint cannot be credited. It needs a reviewed protected-row repair to `statusgen --root . --lint` (Expect exit 0 / `LINT: PASS`). Next actor: the brief author. Related: medici-finance/assay#4823 (rule 51) and medici-finance/assay#8825 (the same row shape on another brief).
- medici-finance/assay#4729, check-definition (row 8, carried; row 8 passes). Row 8 still needs a reviewed Command-only amendment that pins `--delivery 5ea3f4a8bbd6e84527cd55887889f231245aeed3 --base 983327a4aee06a0435ccd0c8c3b50cdde0c72a66`. Next actor: the brief author.

**VERIFY: FAIL** — row 9 failed (exit=1). The authored clean-lint row is outside the rule-51 class, so it cannot be credited even though the forge-enabled lint passes. 8 of 9 rows pass, and row 1 no longer fails under medici-finance/assay#2715 at this source.

### Non-implementer verifier run — 2026-12-19 claude-opus-5-5 verifier at 6f549ff8c23d (container-netns verifyrun witness; VERIFY: BLOCKED — rows 4 and 9 could-not-run, environment)

Tree-Digest: sha256:e5ef2a261a338d785bfac6b0580e222fc05a08e296b9fe8fd641c4760d1c86b2
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9327 run=b539cf6c51883b85d9327e24190a2aa169a711b1e2dcef77d7f463d77889262d source=6f549ff8c23d443de19e7d56d1335afa0b1767d7 brief=docs/streams/graph-execution/brief-07-flow-instruments.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b539cf6c51883b85d9327e24190a2aa169a711b1e2dcef77d7f463d77889262d source=6f549ff8c23d443de19e7d56d1335afa0b1767d7 tree=sha256:e5ef2a261a338d785bfac6b0580e222fc05a08e296b9fe8fd641c4760d1c86b2 witness=sha256:82ebb9867726103407075a385926f135debdbfceff9bc3966ab3a10f69bd6a9b opened=2026-12-19T03:10:04Z closed=2026-12-19T03:22:41Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

This fresh non-implementer pass ran against merged main 6f549ff8c23d443de19e7d56d1335afa0b1767d7 in the attested detached home, bound by medici-finance/assay#9327 (claude-opus-5-5, tier strong). `deskdispatch --check-verifier` admitted the home before any row (rc=0). `deskpathguard rederive` derived 9 original rows from the base and 0 author-added rows, and the delivered table matches them. Every risk answer in the brief is `no`, so fail-first was not required.

**Delivery and delivered code.** Implementation PR medici-finance/assay#1347 merged as commit 5ea3f4a8bbd6e84527cd55887889f231245aeed3 (first parent 983327a4aee06a0435ccd0c8c3b50cdde0c72a66). Since the previous source af683a2dfcd0, statusgen/flow.go changed in one commit, 7ed6b384ab (milestone-support/12). That commit swaps `LoadHistory(historyAbsPath(root))` for `flowHistory(root)`, which joins history rows on the latest spelling of the brief identity. statusgen/flow_test.go and the flow fixtures are unchanged. The brief itself changed only through the row 9 amendment (version 2, merged in medici-finance/assay#8999 under the defect report medici-finance/assay#8825).

**Lane.** All nine rows ran in one closed container-netns bracket. The image is the pinned runner `ghcr.io/medici-finance/verify-runner@sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5` (statusgen v1.0.104 inside), started with `--pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges`. It used every flag `--open-bracket` printed: the module cache read-only with GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly; the roster copy read-only; the `--git-history` directory read-only at the home's gitdir; and the printed `--user` flag, so rows ran as the host uid. HOME and GOCACHE were on an exec tmpfs. The home was mounted read-only. The bracket opened at 03:10:04Z and closed at 03:22:41Z; the rows ran from 03:19:11Z to 03:22:15Z. `--bracket-digest` reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1.

**Row readings.** `statusgen verifyrun --check` reads the witness exit codes as 7 pass and 2 fail. A nonzero exit alone does not decide which obligation failed. For rows 4 and 9 the lane refused before the row's obligation could be observed, so no acceptance obligation was checked and failed. Both rows are graded could-not-run below.
- Rows 1, 2 and 6 pass (exit=0). Row 1's `^TestFlow` family passes under the admitted row environment, and rows 2 and 6 pass their anchored tests.
- Rows 3 and 5 pass (exit=0). Row 3's jq expression holds over the window-a fixture. Row 5 reads ci_slot_saturation as could-not-check with `--forge` set and the token variables removed.
- Row 7 passes: the built binary returns rc=3 on the fixture.
- Row 8 passes (exit=0), with `--git-history` supplying the history behind its pinned `--base`.
- Row 4: `cd statusgen && go run . --root testdata/flow/window-a --bottleneck | grep -c 'constraint'` → could-not-run → the read-only bracket refused the report write before the stage-age report rendered. The witness records exit=1. A supplemental probe (below) printed `statusgen: bottleneck: mkdir testdata/flow/window-a/docs/reports: read-only file system` and exited 1, so `grep -c 'constraint'` counted 0. `--bottleneck` creates its dated factory-floor report under the fixture's docs/reports directory inside `--root`, and the bracket mounts the home read-only. The obligation, that the existing stage-age report still renders, was never observed. On 2026-12-14 the same command passed in a host witness. Tracked by draft medici-finance/assay#9335, which adds `--bottleneck-out` and amends row 4 so it runs on a read-only root; the acceptance transition for that amendment is carried on medici-finance/assay#9342.
- Row 9: `statusgen --root . --lint` → could-not-run → the lint's repository-authority reads could not be checked in the container. The witness records exit=1. The same supplemental probe printed `LINT: FAIL 6 problem(s)`. All six PROBLEMs are in other briefs, each "protected table: acceptance transition: could-not-check repository authority: repository origin authority is unavailable: origin has no single fetch URL". The briefs are agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. None names graph-execution/07. The cause is that the container's `--git-history` copy carries no origin fetch URL. That is the main-wide lint red class tracked on medici-finance/assay#4823, here with a different trigger. It is not a fail of this brief's deliverable.
  The version 2 row command is in the rule-51 class, but the rule-51 lane (`statusgen verifyrun --rule51`) runs only as an admitted host run. It is refused with `--sandbox container-netns` and the bracket steps, so it was outside this container dispatch. The 2026-12-15 amendment also says an explicit human-approved acceptance transition must bind the amended row 9 before a fresh run can earn credit. At this source the brief carries no Verification-Table or Acceptance-Transition line; that transition is carried on medici-finance/assay#9342.

**Supplemental probes (no acceptance credit; diagnosis only).** After the bracket closed, rows 4 and 9 ran again by hand in a second container. It used the same pinned image, flags, module cache, git-history mount and read-only home, with the roster copy as the row HOME's roster, so the output could be read. Neither probe is a witness, and neither discharges a row. Row 4 probe rc=1 with the read-only mkdir error quoted above. Row 9 probe rc=1 with the six PROBLEMs listed above.

**Risk-bearing values.** The enumeration covered statusgen/flow.go, the `--flow` and `--ci-hours-per-day` flags in statusgen/main.go, and the constants they reuse. The one change since af683a2dfcd0 (7ed6b384ab) adds no literal; it only moved line numbers. The brief is gate: model with every risk answer `no`. It is a read-only reporting instrument, so every value can be reversed by a code change, and none is a money, credential or production knob.
- `gtExitCouldNotCheck = 3` @ statusgen/gatetelemetry.go:72; flowExitCode returns it at statusgen/flow.go:661 and :664; `return 0` @ statusgen/flow.go:666; `return 1` @ statusgen/flow.go:675, :680, :685, :693
- `ci-hours-per-day` default `0` @ statusgen/main.go:1905, with the guard `ciHoursPerDay <= 0` @ statusgen/flow.go:499
- the `!forgeMode` gate @ statusgen/flow.go:492
- `len(seen) < 2` @ statusgen/flow.go:452
- `gtSmallN = 5` @ statusgen/gatetelemetry.go:76, reused as `len(secs) < gtSmallN` @ statusgen/flow.go:477
- `defaultDoraWindowDays = 28` @ statusgen/roadmapdora.go:37 (predates the brief; an operational knob)

Ranking: the exit-code contract ranks first, because consumers key on it. The forge gate is second, then the divisor sentinel, the resolution floor and the thin-data floor. The default window is last.

RISK-VALUE: DERIVED — gtExitCouldNotCheck = 3 @ statusgen/gatetelemetry.go:72 — the brief requires --flow to carry the --gate-telemetry exit contract (0 / 1 malformed / 3 could-not-check) through unchanged. flowExitCode returns the shared constant rather than a second literal, and row 7 witnesses rc=3 in this bracket.
RISK-VALUE: DERIVED — !forgeMode gate @ statusgen/flow.go:492 — the brief's reviewer question requires that only an explicit --forge reaches the network. The gate is the first branch of computeCISlotSaturation, before the token read and before any client exists, so it keys on the flag alone. Row 6 (TestFlowForgeGatedOnFlagNotToken) passes in the network-off container.
RISK-VALUE: DERIVED — ci-hours-per-day default = 0 @ statusgen/main.go:1905 — the brief says "no default — absent ⇒ could-not-check, never an invented number". 0 is the absent sentinel, and the `<= 0` guard at statusgen/flow.go:499 turns 0 or any negative value into could-not-check.
RISK-VALUE: DERIVED — len(seen) < 2 @ statusgen/flow.go:452 — the resolution is the median gap between distinct regen instants, and forming one gap takes at least two instants.
RISK-VALUE: NAMED, NOT DERIVED — gtSmallN = 5 @ statusgen/gatetelemetry.go:76 — the brief says to reuse this constant, and flow.go does. Why 5 is the right thin-data floor belongs to the gate-telemetry brief that introduced it, outside this item's diff.
RISK-VALUE: N/A — defaultDoraWindowDays = 28 @ statusgen/roadmapdora.go:37 — it predates this brief and is not in its diff.

**Carried advisories (observations, not row failures).**
- The ci_slot_saturation check-run reader is still absent. ci_slot_saturation therefore never reaches ok, and the "rc=0 only when every source was read" half of row 7's Expect cannot be reached.
- Row 1's unanchored `^TestFlow` selector also captures later briefs' TestFlow* tests, so a failure in any of them reds this row.

**Blockers.**
- Row 9, environment: in the container bracket the lint's acceptance-transition reads on six other briefs are could-not-check because the git-history copy has no origin fetch URL (medici-finance/assay#4823). Crediting row 9 also needs the rule-51 host lane and the human-approved acceptance transition for the version-2 amendment, carried on medici-finance/assay#9342.
- Row 4, environment: the read-only bracket refuses `--bottleneck`'s report write into the fixture. Draft medici-finance/assay#9335 adds `--bottleneck-out` and amends row 4's Command (version 3) so the report is written outside `--root`. The acceptance transition for that amendment is carried on medici-finance/assay#9342. Next actor: medici-finance/assay#9335 merges and a human approves the version-3 link on medici-finance/assay#9342; then row 4 re-runs as amended.
- Row 8, check-definition (carried; row 8 passes): medici-finance/assay#4729. It still needs a reviewed Command-only amendment that pins `--delivery 5ea3f4a8bbd6e84527cd55887889f231245aeed3`.

**VERIFY: BLOCKED** — rows 4 and 9 could-not-run in the closed container bracket at 6f549ff8c23d; no acceptance obligation was checked and failed. Row 4: the read-only bracket refused `--bottleneck`'s report write (medici-finance/assay#9335, transition medici-finance/assay#9342). Row 9: the lint's authority reads were could-not-check because the container history has no origin fetch URL (medici-finance/assay#4823, transition medici-finance/assay#9342). 7 of 9 rows pass. gate: model; status stays implemented.

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
Reviewer question this brief must answer: can `--flow` reach the forge without an explicit
`--forge` opt-in, under any combination of environment variables or default flag values — and
does Verify row 6 actually prove it cannot (not merely that the report reads `could-not-check`,
but that zero network calls were attempted)?
