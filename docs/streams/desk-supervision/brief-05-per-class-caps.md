---
brief: assay:assay:desk-supervision:05
title: Per-class concurrency reservation — fresh / resume / rework caps in the planner
why: >-
  The worker desk's pool is one number per loop. The rule that resuming started work
  outranks a fresh brief, and that the per-stream cap must never idle a slot, is prose the
  model is asked to hold under a full pool — the exact place the drain-engine finding says
  prose does not hold. Symphony's max_concurrent_agents_by_state makes that priority a
  scheduler knob. A reservation of R slots for resume and rework classes, read by the
  planner, enforces the ordering in code and makes it visible in the plan output.
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-02 by desk-supervision authoring session
sources:
  - "OpenAI Symphony SPEC.md §5.3.5 (`max_concurrent_agents_by_state`) and §8.3 (per-state slots) — https://github.com/openai/symphony/blob/main/SPEC.md"
  - "tools/desk/internal/deskkit/width.go + widthstore.go — THE one place a loop's width is declared; role-keyed, bounded by the write budget and token-concurrency trip, 60-minute decay"
  - "tools/desk/cmd/fanoutloop/main.go — `plan` already orders orphan resumes first, then Next-up rows; no class cap exists"
  - "plugins/assay/skills/worker-desk/SKILL.md §The pool — 'resuming started work outranks a fresh brief' and 'the 4-per-stream cap must never idle a slot' are prose"
  - "freshness-checked 2026-09-02 @ 30c9934"
consumers:
  - "tools/desk/internal/deskkit/width.go / widthstore.go: fixed-here (a reservation is stored beside the width, bounded by the same policy, and decays on the same TTL)"
  - "tools/desk/cmd/fanoutloop/main.go plan: fixed-here (the plan output states the reservation and the per-class counts)"
  - "tools/desk/cmd/deskroster/width.go: fixed-here (`width --role L --reserve resume=N,rework=M` sets it; `width --role L` prints it)"
  - "tools/desk/cmd/deskboard/throughput.go (uses width as the depth/slot denominator): fixed-here (the denominator is unchanged; the reservation is reported as an extra column, not subtracted)"
  - "plugins/assay/skills/worker-desk/SKILL.md §The pool: follow-up desk-supervision/05 (the prose keeps the rule and points at the reservation as its enforcement, edited in the implementation PR)"
version: 1
id: 80ee2e96-602b-4831-a70e-c188b85f3944
files:
    - tools/desk/internal/deskkit/width.go
    - tools/desk/internal/deskkit/widthstore.go
    - tools/desk/cmd/deskroster/main.go
    - tools/desk/cmd/fanoutloop/main.go
    - tools/desk/README.md
checks:
  - id: "1"
    class: host
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run 'Width|Reserve' -count=1
    expect:
      - {kind: stdout, op: contains, value: ok}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `ok`
  - id: "2"
    class: host
    run: cd tools/desk && GOWORK=off go test ./cmd/fanoutloop/ -run TestPlanReservationCapsFreshWhenResumeWaits -v -count=1
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPlanReservationCapsFreshWhenResumeWaits \('}
      - {kind: exit, op: ==, value: '0'}
    text: 'exit 0; output contains `--- PASS: TestPlanReservationCapsFreshWhenResumeWaits`'
  - id: "3"
    class: host
    run: cd tools/desk && GOWORK=off go test ./cmd/fanoutloop/ -run TestPlanReservationNeverIdlesASlot -v -count=1
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPlanReservationNeverIdlesASlot \('}
      - {kind: exit, op: ==, value: '0'}
    text: 'exit 0; output contains `--- PASS: TestPlanReservationNeverIdlesASlot`'
  - id: "4"
    class: host
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run TestReserveRefusedWhenItSwallowsWidth -v -count=1
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestReserveRefusedWhenItSwallowsWidth \('}
      - {kind: exit, op: ==, value: '0'}
    text: 'exit 0; output contains `--- PASS: TestReserveRefusedWhenItSwallowsWidth`'
  - id: "5"
    class: host
    run: cd tools/desk && GOWORK=off go build ./cmd/deskroster && ./deskroster width --help
    expect:
      - {kind: stdout, op: contains, value: --reserve}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `--reserve`
  - id: "6"
    class: host
    run: cd tools/desk && GOWORK=off go run ./cmd/fanoutloop plan --help
    expect:
      - {kind: stdout, op: contains, value: reservation}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `reservation`
  - id: "7"
    class: host
    run: |-
      D=c2863cd5374228ab71e0e72acae29a4ea99ce69e
      P=docs/streams/desk-supervision/brief-05-per-class-caps.md
      git cat-file -e "$D^{commit}" || exit 3
      T=$(mktemp -d) || exit 3
      trap 'rm -rf "$T"' 0
      git clone -q --shared --no-checkout . "$T/r" && git -C "$T/r" checkout -q --detach "$D" && cp "$P" "$T/r/$P" || exit 3
      git -C "$T/r" -c user.name=check -c user.email=check@example.invalid -c commit.gpgsign=false commit -q --amend --no-edit "$P" || exit 3
      statusgen --root "$T/r" --consumers --brief desk-supervision/05 --delivery "$(git -C "$T/r" rev-parse HEAD)"
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: exit, op: unknown, value: '2'}
      - {kind: exit, op: unknown, value: '3'}
      - {kind: lines, op: contains, value: 'summary: 5 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing'}
      - {kind: output, op: excludes, value: DISPROVED}
    text: 'exit 0; output does not contain `DISPROVED` (run on the implementing branch: corroborates the `consumers:` routing against the diff)'
---

# Brief 05 — Per-class concurrency reservation

## Context

files:
- `tools/desk/internal/deskkit/width.go`, `tools/desk/internal/deskkit/widthstore.go` — `WidthEntry` gains `Reserve map[string]int` (`resume`, `rework`); the bound admits a reservation only when `sum(reserve) < width`.
- `tools/desk/cmd/deskroster/main.go` — `width --role L --reserve resume=N,rework=M`.
- `tools/desk/cmd/fanoutloop/main.go` — and its `SelectQueue` — classify each item (`resume` = orphan/CONFLICTING/red-check PR resume; `rework` = awaiting-implementer-rework row; `fresh` = everything else) and cap `fresh` at `width − sum(reserve)` when any reserved-class item is waiting; when none is waiting, the reservation does not idle a slot.
- `tools/desk/README.md` — width row note.

facts:
- Width today: `deskroster width --role LOOP` reads the stored entry or the shipped
  default in `width.go`; a SET width decays after 60 minutes (`WidthTTL`). The reservation
  rides in the same entry and decays with it.
- The Symphony rule is a hard per-state cap; the house rule is the inverse — a floor for
  the resume classes — because the failure this closes is fresh work crowding out resumes,
  never the reverse. A reservation never idles a slot: with no reserved-class item waiting,
  fresh may fill the whole width.
- `fanoutloop plan` is read-only and offline-testable with an injected board; the plan
  header line already states the item count and the ordering rule.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task

1. Extend `WidthEntry` with `Reserve`; validate in the width bound; default reservation
   for `worker-desk` is `resume=2` (shipped in `width.go`'s table, beside the width).
2. `deskroster width --role L --reserve resume=N,rework=M` sets; plain `width` prints
   `width=8 reserve=resume:2,rework:0 (source=default|set, expires=...)`.
3. `fanoutloop plan`: classify, apply the floor, and print
   `classes: resume=<n> rework=<n> fresh=<n> (fresh capped at <k> by reservation)` or
   `(no reservation applied: no reserved-class item waiting)`.
4. Tests: floor applies only when a reserved-class item waits; sum(reserve) ≥ width is
   refused with the maximum named; decay clears the reservation with the width.

## Verify (executable — no prose-only DoD items)

Pre-mortem → detection: "reservation idles slots on an empty resume queue" → row 3; "a
coordinator reserves the whole width and the pool starves" → row 4; "the plan applies the
floor but does not say so, so an operator cannot tell throttled from drained" → row 2's
asserted output line. Review-only: the default of two.

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

Run 2026-09-02 by assay-worker-app[bot] on the implementing branch (offline;
`KUBECONFIG=/dev/null`).


Notes on row 7, both runs: BEFORE the prior Evidence commit landed the brief file in the
diff, `--consumers` reported `COULD-NOT-CHECK: desk-supervision/05 is not in the diff
against e71a671720061cc7b963a27e2552e81fa5c81f66` (exit 2) — the brief's own file was not
yet part of the diff for the tool to anchor on (`--brief` requires the named brief's FILE,
not just the files its `consumers:` entries name, to appear in the branch diff; see
statusgen/consumers.go's `runConsumers`). AFTER that commit (which put the brief file in
the diff), it reports `0 corroborated, 0 disproved, 5 unchecked` (exit 0) — every one of
the five `consumers:` entries is `UNCHECKED` with reason `unchanged since the
merge-base`, because this PR never edits the `consumers:` YAML list itself
(`statusgen/consumers.go`'s corroboration treats an entry's TEXT, not the files it
names, as what "changed" means; the frontmatter's `consumers:` entries were authored —
and merged to main — prospectively, before this implementation existed, so their text
necessarily predates this branch even though the FILES they name genuinely did change in
this branch's diff — confirmed directly: `git diff e71a671...HEAD --stat -- tools/desk/internal/deskkit/width.go
tools/desk/internal/deskkit/widthstore.go tools/desk/cmd/fanoutloop/main.go
tools/desk/cmd/deskroster/width.go tools/desk/cmd/deskboard/throughput.go
plugins/assay/skills/worker-desk/SKILL.md` shows real hunks for all six). Both runs
satisfy this row's literal Expect bar (exit 0, no `DISPROVED`); UNCHECKED is a
could-not-check, reported as itself rather than rounded to "corroborated" — the same
`consumers.go` mechanic desk-supervision/06 hit first (see its row 8 notes), recorded
here independently for this brief.

Also ran the full `tools/desk` suite (`go test ./...`, all packages including
`internal/deskkit`, `cmd/fanoutloop`, `cmd/deskroster`, `cmd/deskboard`) green after
this change, and confirmed by stashing the non-test source changes (width.go,
widthstore.go, adapter.go, board.go, fanoutloop/main.go, deskboard/throughput.go)
while keeping the new/changed tests in place: every new or changed test asserting
this brief's behaviour (Reserve tests in `internal/deskkit`, the `Rework`-field tests
in `cmd/fanoutloop`, the `--reserve` tests in `cmd/deskroster`, the reserve-column
test in `cmd/deskboard`) fails to compile against the unfixed source — the fail-first
evidence for clause 9, quoted in the PR body.
### Non-implementer verifier run — VERIFY: PASS — 2026-09-04 opus-4.8[1m]-verifier (verify-desk dispatch), merged main 4e500df

Runner != implementer. Offline (KUBECONFIG=/dev/null). gate: model, risk {all no}, irreversible: no. Merged at c2863cd.


**VERIFY: PASS** — all 7 rows satisfy their Expect (row 7 resolved on the item's actual merge diff, 0 DISPROVED).

**RISK-VALUE: DERIVED** — DefaultReserve["resume"] = 2 @ tools/desk/internal/deskkit/width.go:217 — holds 2 of the worker-desk width-8 pool for resume-class items, under the width-1=7 max the CheckReserve bound enforces, leaving 6 fresh; encodes "resuming outranks a fresh brief" as a scheduler floor; decays with the 60-min WidthTTL and is operator-adjustable, so reversible.
**RISK-VALUE: DERIVED** — reserve-sum bound = width-1 (refuse when sum(reserve) >= width) @ tools/desk/internal/deskkit/width.go:193-197 — a reservation must never idle a slot, so reserved sum must be strictly < width; max admissible = width-1; verified by row 4.

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
