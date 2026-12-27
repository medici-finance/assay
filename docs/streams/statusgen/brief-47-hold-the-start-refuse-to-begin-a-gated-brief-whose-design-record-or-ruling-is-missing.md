---
brief: assay:assay:statusgen:47
title: 'Hold the start: refuse to begin a gated brief whose design record or ruling is missing'
why: "The design-approval gate (spec/lifecycle-v1.md section 4.4) binds the todo to in-progress move, and a dispatched worker never writes that move: it builds, merges, and leaves the row at todo. The pull-request lint now judges a delivery that carries a Brief: trailer (medici-finance/assay#5507), but dispatch still offers and starts a risk-gated brief that has no approved design record, so the work is built first and held after. This brief decides where the start is held and makes that hold bind."
wave: 1
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: >-
  `customer: yes`: the hold changes what every adopter's dispatch offers on their next pin bump.
  On this repository about 100 of the 119 open risk-gated briefs authored after the section 4.4
  cutover carry no design record today, so a dispatch-time hold removes them from Next-up until
  one is recorded. Which enforcement point to tighten, and whether to accept that throughput
  cost, is the driver's call. `irreversible: no`: the hold is a reader change a revert removes.
decision-trigger: creation
issues: [8008]
decision-issue: 9613
ruling: "https://github.com/medici-finance/assay/issues/9613#issuecomment-7978608608"
schema: brief-v2
version: 1
authored: 2026-12-01 by statusgen newbrief
sources:
  - "medici-finance/assay#8008, ask 2: hold the start, not only the finish"
  - "spec/lifecycle-v1.md section 4.4 (the gate is on todo to in-progress; an unreadable register is could-not-check) and section 4.5 (the hold binds the move to implemented)"
  - "spec/registers-v1.md section 7.5, condition 5: a ruling: link corroborates a design record only when the ruling comment names the record's DR id"
  - "medici-finance/assay#5145, option A: design records are back-filled only for held briefs that block other work"
  - "statusgen/decisiongatedelivery.go (medici-finance/assay#5507, merged 2026-11-05): the pull-request lint judges a Brief: trailer delivery as the move it causes"
  - "tools/desk/cmd/deskdispatch/briefadmission.go (medici-finance/assay#2744): dispatch holds a gate: human brief on an open, unruled decision issue, dispatches one with no decision issue yet, and never holds on a failed read"
  - freshness-checked 2026-12-01 @ c08f450727 (origin/main)
exec-tier: strong
exec-tier-why: "The hold spans the board's eligibility reader, the dispatcher's admission check and the pull-request lint, and each has its own three-state rule."
domain: complicated
outcome: none
consumers:
  - "statusgen/nextup.go (Next-up picks, --next-up, --roadmap and the eligibility API; changed under options B and C): follow-up statusgen/47"
  - "tools/desk/cmd/deskdispatch/briefadmission.go (fresh-worker admission; deskboard dispatch shares the reader; changed under options B and C): follow-up statusgen/47"
  - "tools/desk/internal/deskkit/briefadmission.go (deskkit's admission reader, which Task step 2 changes; its BriefDecisionWait ruling reader stays as it is; changed under options B and C): follow-up statusgen/47"
  - "statusgen/decisiongatedelivery.go (the pull-request lint's section 4.4 and 4.5 judgment of a delivery; widened under options A and C): follow-up statusgen/47"
  - "the reconcile's hold and the Delivered, record owed section (statusgen/46): out-of-scope (unchanged; this brief reads neither)"
files:
    - statusgen/nextup.go
    - statusgen/decisiongatedelivery.go
    - statusgen/decisiongatehold.go
    - statusgen/designgate_start.go
    - statusgen/designgate_start_test.go
    - tools/desk/internal/deskkit/briefadmission.go
    - tools/desk/cmd/deskdispatch/briefadmission.go
    - tools/desk/cmd/deskdispatch/briefadmission_test.go
    - changelog/statusgen-hold-the-start.md
checks:
  - id: "1"
    class: ci
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldEligibility$'' . > "$out" && grep -F -- "--- PASS: TestStartHoldEligibility " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: PASS line printed. A post-cutover risk-gated brief with no record, with a record whose ruling names only the brief, and with an unreadable register is absent from Next-up and named once with its owner; a brief with a record whose ruling names its DR id, and a pre-cutover brief, are offered
  - id: "2"
    class: ci
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestDispatchHoldsMissingDesignRecord$'' ./cmd/deskdispatch/ > "$out" && grep -F -- "--- PASS: TestDispatchHoldsMissingDesignRecord " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: PASS line printed. A fresh worker dispatch of a held brief is refused with the hold marker before any claim; a `--pr` resume of it is not
  - id: "3"
    class: ci
    tags: [flow, dereference]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldBackfillDelivery$'' . > "$out" && grep -F -- "--- PASS: TestStartHoldBackfillDelivery " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: PASS line printed. A pull_request event whose body has no `Brief:` trailer but which the reconcile's backfill match credits to a gated brief missing its record is refused by `--lint`, naming the missing key
  - id: "4"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldMutation$'' . > "$out" && grep -F -- "--- PASS: TestStartHoldMutation " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: PASS line printed. With each new condition switched off through its test seam, the row-1, row-3 or row-8 fixture (whichever the ruling selected) is offered or passes, and the test asserts that it does
  - id: "5"
    class: ci
    tags: [neighbour]
    run: cd statusgen && GOWORK=off go test -count=1 -timeout 900s ./board ./gate && GOWORK=off go test ./cli -run '^TestDecisions$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+github\.com/medici-finance/assay/statusgen/board\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+github\.com/medici-finance/assay/statusgen/gate\s'}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestDecisions \('}
    text: the existing tests of Next up, of the decision gate and of the design gate still pass
  - id: "6"
    class: host
    run: '(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-47" .) && (out=$(mktemp) && trap ''rm -f "$out"'' 0 && { "${TMPDIR:-/tmp}/sg-47" --root . --lint > "$out" 2>&1; grep -E ''^LINT: '' "$out" && ! grep -e ''^PROBLEM: statusgen/47:'' -e ''^PROBLEM: docs/streams/statusgen/brief-47'' "$out"; })'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'a LINT summary line is printed and no PROBLEM line names this brief. The summary is not the assertion: offline, without `--acceptance-forge`, pre-existing "acceptance transition: could-not-check repository authority" PROBLEMs on other briefs can make it `LINT: FAIL`; CI''s run with that flag is the whole-corpus gate'
  - id: "7"
    class: host
    run: grep -n '^func TestStartHoldMutation(' statusgen/*_test.go && git cat-file -e "$ASSAY_DELIVERY_SHA:docs/streams/statusgen/brief-47-hold-the-start-refuse-to-begin-a-gated-brief-whose-design-record-or-ruling-is-missing.md" && echo "follow-ups=$(git show "$ASSAY_DELIVERY_SHA:docs/streams/statusgen/brief-47-hold-the-start-refuse-to-begin-a-gated-brief-whose-design-record-or-ruling-is-missing.md" | grep -c -e '[:] follow-up statusgen/47')" && statusgen --root . --consumers --brief assay:assay:statusgen:47 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)func TestStartHoldMutation\('}
      - {kind: lines, op: contains, value: follow-ups=0}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: 'pre-merge, on the authoring branch: exit 0; summary 0 corroborated, 0 disproved, 5 unchecked. The delivery PR re-routes each `follow-up statusgen/47` entry to `fixed-here` and pins this row to `--delivery` (its merge commit) and `--base` (that commit''s first parent); it then expects every code path named here to be corroborated, none disproved'
    unmatched:
      - 'Which of the four code paths the ruled option changes: the implementer routes the others as out of scope, and the reviewer confirms that.'
      - The implementer creates TestStartHoldMutation, which row 4 of the brief names; it is not in the tree today.
  - id: "8"
    class: ci
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldRulingEligibility$'' . > "$out" && grep -F -- "--- PASS: TestStartHoldRulingEligibility " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'PASS line printed. Through `eligibleBase`, a `gate: human` brief with `decision-issue:` and no `ruling:` is absent from Next-up and named once with the driver as owner; one with no `decision-issue:` is offered; one whose `ruling:` link the offline reader refuses is held as could-not-check with that reason; one with a well-formed `ruling:` link to its decision issue is offered'
---

# Brief 47 — Hold the start: refuse to begin a gated brief whose design record or ruling is missing

## Context

files: `statusgen/nextup.go`, `statusgen/decisiongatedelivery.go`, `statusgen/decisiongatehold.go`, `statusgen/designgate_start.go` (planned), `statusgen/designgate_start_test.go` (planned), `tools/desk/internal/deskkit/briefadmission.go`, `tools/desk/cmd/deskdispatch/briefadmission.go`, `tools/desk/cmd/deskdispatch/briefadmission_test.go`, `changelog/statusgen-hold-the-start.md` (planned)

facts (c08f450727, 1 December 2026):
- Section 4.4 is a start gate: a risk-gated brief authored after the cutover "may not move to
  in-progress" without an approved design record. Section 4.5 binds the finish: a `gate: human`
  brief may not move to implemented while its decision issue has no ruling.
- A dispatched worker never writes the in-progress move. It builds, merges with a `Brief:`
  trailer, and the scheduled reconcile computes todo to implemented. The 2026-11-25 reconcile
  held 15 such rows; every one of those deliveries merged before 2026-11-05.
- Since 2026-11-05 the pull-request lint judges a `Brief:` trailer delivery under both gates
  (medici-finance/assay#5507). It does not judge a delivery the reconcile credits without a
  trailer (the declared backfill match), so that path still reaches the reconcile's hold.
- Dispatch (`deskdispatch` and `deskboard dispatch`, through deskkit's admission reader) holds a
  `gate: human` brief whose decision issue is open and unruled. It dispatches one with no
  decision issue yet, so the worker files it, and a failed read never holds
  (medici-finance/assay#2744). No dispatch reader checks section 4.4.
- Next-up's eligibility does not read either gate.
- A frontmatter scan on 1 December 2026: 119 open (todo or in-progress) risk-gated briefs were
  authored after the section 4.4 cutover; about 100 carry no `design:` key.
- A design record's `ruling:` link counts only when the ruling comment names its `DR-<slug>`
  (spec/registers-v1.md section 7.5, condition 5). A record whose ruling names only the brief is
  not approved for this hold.
- The ruling on medici-finance/assay#5145 (option A) back-fills design records only for HELD
  briefs that block other work. This brief adds no back-fill duty: it binds new starts.

layering: no new component. The hold is one more condition in the existing eligibility and
admission readers, and one more delivery path in the existing pull-request gate judgment.

design-fit:
  owner: statusgen (eligibility and lint) with deskkit (dispatch admission)
  contract: "a held brief is absent from Next-up and refused by dispatch with a named reason; a lint refusal names the missing key"
  retires: []
  weight: "verbs 0, flags 0, refusals 1 (dispatch: design record missing), rule-text lines about 10"
  why-add: "section 4.4 binds a move that never happens in practice, so today nothing holds the start"

## Human decision

Some planned work items need a human-approved design before anyone builds them, and some need a
human ruling before they count as finished. In practice neither rule fires at the right time.
Workers are handed the item, build it and merge it, and only afterwards does the tooling notice
that the approval is missing. The finished work then sits unrecognised until someone writes the
approval down. Since early November the merge check catches most new cases at the pull request,
so the work waits there instead. It is still built before the design is approved, and one
delivery path is not checked at all. The question is where the start is held.

Pick one:

A. **Check at the pull request only.** Extend the existing merge check to every delivery path the
   tooling credits, not only the one it checks today. Nothing changes at hand-out.
   Pros: no work drops out of the queue; the worker is still on the pull request when the check
   names the missing approval. Cons: work is still built before its design is approved, which is
   what the design gate exists to prevent; a rejected design wastes the build; the pull request
   waits on the human with a worker attached.
B. **Check at hand-out only.** The queue stops offering, and the dispatcher refuses, an item that
   needs an approved design and has none. The queue also stops offering an item whose ruling
   question has been filed and has no recorded answer; the dispatcher already refuses that item
   today, and keeps doing so unchanged. An item whose question has not been filed yet is still
   offered, so the worker can file it. When the approval cannot be read, the item is shown as
   could-not-check and is not handed out.
   Pros: nothing is built before its design is approved; this is where the written rule already
   says the gate applies. Cons: about 100 of the 119 open items that need a design record have
   none today, so the queue shrinks at once and those items wait on the human. Work started by
   hand, outside the dispatcher, is not caught.
C. **Both (recommended).** Hold at hand-out exactly as in B: the design approval at the queue and
   the dispatcher, and the filed-but-unanswered ruling question at the queue, with the
   dispatcher's existing ruling check unchanged. Add A's merge check on every delivery path as
   the backstop for hand-started work and for rulings. Pros: the start is held where the rule says, and nothing
   escapes through an unchecked path. Cons: B's queue shrink, plus a second check to maintain.
D. **Change nothing.** Rely on the existing merge check and on the board now naming each held
   item with its owner. Pros: no new rule. Cons: work keeps being built ahead of its design, and
   one delivery path stays unchecked.

In every option an approval counts only if the human's ruling names the design record itself; a
ruling that names only the work item does not. No option adds a duty to write records for items
already finished and waiting, beyond the existing ruling that limits that to items blocking
other work.

Recommendation: **C.** The design gate's purpose is design before build, and only a hand-out
hold delivers that; the merge check is kept because it is the only point that also sees work
started by hand. The queue shrink is real and is the cost of the rule as written: the board
names each held item and its owner, so the missing approvals become a visible list for the
human rather than a silent backlog.

Default if no answer: none — blocks until answered.
This tightens a gate for every adopter, so it waits for a ruling.

**Ruled 2026-12-23: option C, check at both hand-out and merge.** The ruling is
https://github.com/medici-finance/assay/issues/9613#issuecomment-7978608608

The ruling names this brief and not a design record. The proposed record is
`docs/streams/decisions/DR-statusgen-47.md`; the `design:` key is added once the driver approves
that record by name.

## Read first

- spec/lifecycle-v1.md sections 4.4 and 4.5; spec/registers-v1.md section 7.5.
- `statusgen/decisiongatedelivery.go` (the whole header comment) and `statusgen/decisiongatehold.go`
  lines 1 to 160.
- `tools/desk/cmd/deskdispatch/briefadmission.go` and deskkit's `briefadmission.go`.
- `statusgen/nextup.go` `eligibleBase`.

## Ground rules

- Do not start until the decision issue carries the driver's ruling naming the chosen option.
  Implement only the chosen option; options not chosen stay out of the diff.
- Never weaken section 4.4 or section 4.5. The grandfathering cutover (section 4.4) stays: a
  brief authored on or before it is never held by this change.
- Three-state (section 4.4): an unreadable design register or ruling is could-not-check, shown
  with its reason. It is never a pass. Under B or C it is not dispatched; it never fails other
  briefs.
- Approval means a design record whose `ruling:` comment names its `DR-<slug>`
  (spec/registers-v1.md section 7.5, condition 5) and is authored by a human. A record present
  without that is not approved.
- Add no back-fill duty for already-delivered held rows (medici-finance/assay#5145, option A).
- Isolated branch and draft PR. Stop at `implemented`; a different identity verifies.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

Steps 1 and 2 apply under options B and C; step 3 under A and C; steps 4 and 5 always.

1. **Board eligibility.** In `eligibleBase`, hold a risk-gated brief authored after the section
   4.4 cutover whose `design:` is absent, names no existing record, or names a record without an
   approving ruling as in the Ground rules. Name each held brief once on the Next-up board with
   the missing item and the driver as owner. Under B and C alike, a `gate: human` brief is also
   held while its decision issue is filed and unruled; one with no decision issue yet is not
   held. Next-up is built offline, so it reads this from the brief's own frontmatter with the
   offline reader of `statusgen/decisiongatehold.go` (its layer one): `decision-issue:` present
   and `ruling:` absent is held as unruled; no `decision-issue:` is offered; a `ruling:` link
   layer one refuses (malformed, or pointing at another issue) is could-not-check, held and
   named with that reason. It does not read whether the issue is open on the forge: a closed
   decision issue with no `ruling:` link is still held, as the section 4.5 hold would hold its
   delivery. Dispatch keeps its forge reader for the same question, deskkit's
   `BriefDecisionWait`, unchanged.
2. **Dispatch admission.** Add the same design-record condition to deskkit's admission reader so
   `deskdispatch` refuses a fresh worker dispatch with a marker naming the brief and the missing
   record, and `deskboard dispatch` drops the same rows. Resume (`--pr`), review and verify
   dispatches are not held. A read failure holds the dispatch as could-not-check; it does not
   fall through to dispatch.
3. **Every delivery path at lint.** Widen the pull-request judgment in
   `decisiongatedelivery.go` from the `Brief:` trailer to every reader the reconcile uses to
   credit a pull request (the trailer and the declared backfill match), so a delivery that would
   be held after merge is refused before it.
4. Unit tests for each chosen step, including a mutation row that removes the new condition and
   shows the test fail.
5. Add the changelog fragment.

## Deliverables

- The chosen option's code in the files named in Context, with tests.
- `changelog/statusgen-hold-the-start.md` (planned).
- The ruling's option letter recorded in this brief's `## Human decision` section.

## Verify

Commands run from this repository root. Rows 1, 2 and 8 apply under B and C, row 3 under A and C;
the implementer marks a row "not selected by the ruling" when the chosen option excludes it.
Each row greps the exact PASS line, so a selector that matches nothing fails the row.


## DoD

- The decision issue carries the driver's ruling, and this brief records the chosen option.
- Every Verify row the ruling selects passes on the merged head; the others are marked not
  selected by the ruling.
- No brief authored on or before the section 4.4 cutover is held by the change.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter: customer: yes). The driver rules on the Human decision before the
work starts; a reviewer records verdict and date in the stream README table.
