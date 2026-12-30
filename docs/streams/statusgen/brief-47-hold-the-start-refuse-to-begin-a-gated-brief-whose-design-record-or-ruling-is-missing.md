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
design: DR-statusgen-47
schema: brief-v2
version: 1
authored: 2026-12-01 by statusgen newbrief
sources:
  - "medici-finance/assay#8008, ask 2: hold the start, not only the finish"
  - "spec/lifecycle-v1.md section 4.4 (the gate is on todo to in-progress; an unreadable register is could-not-check) and section 4.5 (the hold binds the move to implemented)"
  - "spec/registers-v1.md section 7.5, condition 5: a ruling: link corroborates a design record only when the ruling comment names the record's DR id"
  - "medici-finance/assay#5145, option A: design records are back-filled only for held briefs that block other work"
  - "medici-finance/assay#5507, merged 2026-11-05: the pull-request lint judges a delivery as the move it causes; since the rebuild of statusgen that code is `delivering` in statusgen/gate/transitions.go"
  - "tools/desk/cmd/deskdispatch/briefadmission.go (medici-finance/assay#2744): dispatch holds a gate: human brief on an open, unruled decision issue, dispatches one with no decision issue yet, and never holds on a failed read"
  - "medici-finance/assay#10215: the files and tests that version 1 named went away when statusgen was rebuilt"
  - freshness-checked 2026-12-30 @ 3c4dc35979 (origin/main)
exec-tier: strong
exec-tier-why: "The hold spans the board's queue, the dispatcher's admission check and the gate that the lint shares, and offline and forge runs treat an unread fact differently."
domain: complicated
outcome: none
consumers:
  - "statusgen/board/queue.go (decide: the reasons behind Next-up and every view of it): follow-up statusgen/47"
  - "statusgen/board/board.go (the reason codes): follow-up statusgen/47"
  - "statusgen/board/eligibility.go (the holds that --eligibility prints): follow-up statusgen/47"
  - "statusgen/board/status.go (the words STATUS.md uses for a reason): follow-up statusgen/47"
  - "statusgen/board/wait.go (who a held brief waits for): follow-up statusgen/47"
  - "statusgen/gate/approval.go (the design and ruling judgments that the queue asks): follow-up statusgen/47"
  - "statusgen/gate/linked.go (ruledBy: which comment approves a design record): follow-up statusgen/47"
  - "tools/desk/cmd/deskdispatch/receiptpickup.go (the one call of statusgen --eligibility before a dispatch): follow-up statusgen/47"
  - "tools/desk/cmd/deskdispatch/briefadmission.go (fresh-worker admission): follow-up statusgen/47"
  - "statusgen/gate/transitions.go (delivering: the lint's judgment of every delivery): out-of-scope (it already asks for the design and the ruling on every path; this brief adds the test that proves it)"
  - "tools/desk/internal/deskkit/briefadmission.go (Guarded and BriefDecisionWait): out-of-scope (read as they are; the design judgment stays in statusgen)"
  - "tools/desk/cmd/deskboard/dispatch.go (its rows come from statusgen --next-up): out-of-scope (a held brief is gone from its input)"
  - "the reconcile's hold and the Delivered, record owed section (statusgen/46): out-of-scope (unchanged; this brief reads neither)"
files:
    - statusgen/board/queue.go
    - statusgen/board/board.go
    - statusgen/board/eligibility.go
    - statusgen/board/status.go
    - statusgen/board/wait.go
    - statusgen/board/start_hold_test.go
    - statusgen/board/testdata/start-hold-eligibility.json
    - statusgen/gate/approval.go
    - statusgen/gate/linked.go
    - statusgen/gate/start_hold_test.go
    - tools/desk/cmd/deskdispatch/receiptpickup.go
    - tools/desk/cmd/deskdispatch/briefadmission.go
    - tools/desk/cmd/deskdispatch/briefadmission_test.go
    - changelog/statusgen-hold-the-start.md
checks:
  - id: "1"
    class: ci
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldEligibility$'' ./board > "$out" && grep -F -- "--- PASS: TestStartHoldEligibility " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'PASS line printed. The world of the test has the forge read. A todo brief that needs a design is held, absent from Next-up and named once with its owner when it has no `design:`, when its `design:` names a record that does not exist, when its record has no approval, when the ruling of its record names only the brief although that record has landed, when a person took the approval back, and (as could-not-check) when the thread of the ruling was not read. A brief whose landed record has a ruling that names the record, a brief authored on or before the cutover, and a brief without risk are offered. The same brief at in-progress keeps its place in the queue, with the reason shown as advisory'
  - id: "2"
    class: ci
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestDispatchHoldsNoDesign$'' ./cmd/deskdispatch/ > "$out" && grep -F -- "--- PASS: TestDispatchHoldsNoDesign " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'PASS line printed. A fresh worker dispatch of a guarded brief is refused with the hold marker, the brief and the reason, before any claim, when the eligibility output has a design hold for it, when that output cannot be read and when it has no row for the brief. It is refused in a tree that declares no handoff too. A `--pr` resume, a review dispatch and a brief that is not guarded run no such read and go ahead; a hold of type `ruling` alone does not refuse, because dispatch asks that question itself'
  - id: "3"
    class: ci
    tags: [dereference]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldDelivery$'' ./gate > "$out" && grep -F -- "--- PASS: TestStartHoldDelivery " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'PASS line printed. A change that delivers a gated brief is refused, naming the missing item, in all four cases: the brief is named only in the text of the pull request or only in an unlanded commit, and it lacks its design record or the ruling on its decision issue. With the text or the history unread the change is could-not-check, not a pass'
  - id: "4"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldMutation$'' ./board > "$out" && grep -F -- "--- PASS: TestStartHoldMutation " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'PASS line printed. With the design condition switched off through its test seam the row-1 brief without a record is offered, and with the ruling condition switched off the row-8 brief without a ruling is offered; the test asserts both, and that each is held again with the condition on'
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
    run: grep -n '^func TestStartHoldMutation(' statusgen/board/start_hold_test.go && git cat-file -e "$ASSAY_DELIVERY_SHA:docs/streams/statusgen/brief-47-hold-the-start-refuse-to-begin-a-gated-brief-whose-design-record-or-ruling-is-missing.md" && echo "follow-ups=$(git show "$ASSAY_DELIVERY_SHA:docs/streams/statusgen/brief-47-hold-the-start-refuse-to-begin-a-gated-brief-whose-design-record-or-ruling-is-missing.md" | grep -c -e '[:] follow-up statusgen/47')" && statusgen --root . --consumers --brief assay:assay:statusgen:47 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)func TestStartHoldMutation\('}
      - {kind: lines, op: contains, value: follow-ups=0}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: 'pre-merge, on the authoring branch: exit 0; summary 0 corroborated, 0 disproved, 13 unchecked. The delivery PR re-routes each `follow-up statusgen/47` entry to `fixed-here` and pins this row to `--delivery` (its merge commit) and `--base` (that commit''s first parent); it then expects every one of those paths to be corroborated, none disproved'
    unmatched:
      - The implementer creates TestStartHoldMutation, which row 4 of the brief names; it is not in the tree today.
  - id: "8"
    class: ci
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldRulingEligibility$'' ./board > "$out" && grep -F -- "--- PASS: TestStartHoldRulingEligibility " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'PASS line printed. A `gate: human` brief with `decision-issue:` and no ruling is absent from Next-up and named once with the driver as owner, with and without the forge; one with no `decision-issue:` is offered; one whose `ruling:` link points at another issue is held with that reason; one with a well-formed `ruling:` link to its decision issue is offered without the forge, and with it when the comment rules'
  - id: "9"
    class: ci
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldOffline$'' ./board > "$out" && grep -F -- "--- PASS: TestStartHoldOffline " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'PASS line printed. Without the forge, a brief whose landed design record is approved is offered and carries one advisory reason that says two things were not read: whether the ruling names the record, and whether the approval was taken back; a brief with no `design:`, and one whose record nobody approved, are held as with the forge'
  - id: "10"
    class: ci
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestRulingNamesTheRecord$'' ./gate > "$out" && grep -F -- "--- PASS: TestRulingNamesTheRecord " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'PASS line printed. A new design record whose ruling comment names only a brief that cites it is refused, and the refusal quotes the words to write. A comment that names the `DR-` id is accepted with no `Ruling-Subject:` line and also with one for a brief that cites the record. In the lint of a pull request, a record that landed before the change with a ruling that names only the brief is not judged again; the same record does not count at the start of a brief'
  - id: "11"
    class: ci
    tags: [flow]
    run: '(out=$(mktemp) && trap ''rm -f "$out"'' 0 && (cd statusgen && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldWire$'' ./board) > "$out" && (cd tools/desk && GOWORK=off go test -count=1 -timeout 900s -v -run ''^TestStartHoldWire$'' ./cmd/deskdispatch/) >> "$out" && test "$(grep -c -F -- "--- PASS: TestStartHoldWire " "$out")" = 2 && echo both-ends)'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: both-ends}
    text: 'both ends of the wire agree on one file. In statusgen the test makes the eligibility of a held brief from the board and compares it with `statusgen/board/testdata/start-hold-eligibility.json`; in tools/desk the test feeds that same file to the dispatcher, which refuses the brief'
---

# Brief 47 — Hold the start: refuse to begin a gated brief whose design record or ruling is missing

## Context

files: `statusgen/board/queue.go`, `statusgen/board/board.go`, `statusgen/board/eligibility.go`, `statusgen/board/status.go`, `statusgen/board/wait.go`, `statusgen/board/start_hold_test.go` (planned), `statusgen/board/testdata/start-hold-eligibility.json` (planned), `statusgen/gate/approval.go`, `statusgen/gate/linked.go`, `statusgen/gate/start_hold_test.go` (planned), `tools/desk/cmd/deskdispatch/receiptpickup.go`, `tools/desk/cmd/deskdispatch/briefadmission.go`, `tools/desk/cmd/deskdispatch/briefadmission_test.go`, `changelog/statusgen-hold-the-start.md` (planned)

facts (3c4dc35979, 30 December 2026):
- The ruling is option C, both: https://github.com/medici-finance/assay/issues/9613#issuecomment-7978608608
- Section 4.4 is a start gate: a risk-gated brief authored after the cutover (5 September 2026) "may
  not move to in-progress" without an approved design record. Section 4.5 binds the finish: a
  `gate: human` brief may not move to implemented while its decision issue has no ruling.
- A dispatched worker never writes the in-progress move. It builds and merges, and the board job
  records the delivery from the `Brief:` trailer. So nothing holds the start.
- The finish is held already. `delivering` in `statusgen/gate/transitions.go` asks for the design
  and the ruling of every brief that the text of the pull request or an unlanded commit names. The
  board job records by trailer only: a delivery that is only told from history is not written. No
  delivery path is left unjudged; what is missing is a test that says so.
- The queue does not ask. `decide` in `statusgen/board/queue.go` calls `Gate.Ruled` for a brief with a
  decision issue and keeps only a refusal (`approval-refused`, `approval-mixed`).
- `Gate.Ruled` in `statusgen/gate/approval.go` joins two judgments, `designed` and `ruled`. The second
  covers every guarded brief, so the queue cannot use the joined answer: a brief whose decision
  issue is not filed yet must stay on offer.
- Without the forge `designed` never passes. For an approved record that has landed it ends in
  `forge-unread`, because whether the approval was taken back is on the forge. `statusgen` builds
  STATUS.md and Next-up without the forge; `deskboard dispatch` adds `--forge` only in a tree that
  declares handoffs.
- Measured by asking `designed` without the forge about every open brief that needs a design: 152
  briefs. 135 have no `design:`, 7 name a record that nobody approved, 10 name an approved one and come
  out as `forge-unread`. Of the 13 briefs on offer that day, 6 have no design and leave the queue; 1
  has an approved one and must stay. No brief on offer waits for a ruling.
- `Eligibility` in `statusgen/board/eligibility.go` prints the reasons of five edge codes only, each as
  `{ref, type, reason, state, owner}`. A reason with a new code is not printed until it is added there.
- `ruledBy` in `statusgen/gate/linked.go` accepts a design record's ruling that names only a brief that
  cites the record. That is wider than spec/registers-v1.md section 7.5, condition 5, and than the
  decided text below. A record that has landed is not judged by it again, so today the start of a
  brief would pass on such a ruling.
- Of the 10 open briefs whose record was approved, 4 rest on a ruling that does not name the record:
  desktools-v2/75, /76 and /77 and forge-neutral/56, all on DR-forge-library. None of them can start
  today for other reasons. One comment of the driver that names DR-forge-library, linked as the
  `ruling:` of that record, frees all four.
- `deskdispatch` runs `statusgen --eligibility --consumer-receipts --forge --json` in
  `runConsumerReceiptEligibility` (`receiptpickup.go`), for a fresh worker dispatch and only in a
  tree that declares handoffs. That one subprocess call is an audited entry of the guard list.
- For the ruling, `deskdispatch` asks deskkit's `BriefDecisionWait`, which holds on an open, unruled
  decision issue and never on a failed read. The ruling keeps that as it is.
- The ruling on medici-finance/assay#5145 (option A) back-fills design records only for HELD
  briefs that block other work. This brief adds no back-fill duty: it binds new starts.

layering: no new component. statusgen's gate stays the one judge of a design: the queue asks it, and
the dispatcher reads the answer from the eligibility output instead of judging again. The two
layers fail for different reasons: the hold at the start reads the board, and the lint judges the
change itself, so work started by hand is still caught before it merges (check 3).

design-fit:
  owner: statusgen/gate (what an approved design and a ruling are); statusgen/board and deskdispatch only ask
  contract: none — the semantic-owner index has no row for it; spec/lifecycle-v1.md section 4.4 is the rule
  retires: ["a design record's ruling that names only the brief: at the start for every record, in the lint for records that have not landed"]
  weight: "verbs 0, flags 0, refusals +1 (dispatch: design not approved), reason codes +1, rule-text lines about +10"
  why-add: "section 4.4 binds a move that never happens in practice, so today nothing holds the start; a second judge in deskkit was considered and left out"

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

## Read first

- spec/lifecycle-v1.md sections 4.4 and 4.5; spec/registers-v1.md section 7.5.
- `statusgen/board/queue.go` `decide`, `statusgen/board/eligibility.go`, and
  `TestWorkUnderWayIsStillHeld` in `statusgen/board/holds_test.go`.
- `statusgen/gate/approval.go`: `ruled`, `designed`, `recorded`, `designExempt`, `Ruled`;
  `statusgen/gate/linked.go`: `takenBack`, `ruledBy`.
- `statusgen/gate/transitions.go`: `delivering`, `carried`; `TestAPullRequestNamesWhatItDelivers` in
  `statusgen/gate/change_test.go`.
- `tools/desk/cmd/deskdispatch/receiptpickup.go` and `briefadmission.go`.

## Ground rules

- The ruling is option C. Build that and nothing of the other options.
- Never weaken section 4.4 or section 4.5. The grandfathering cutover (section 4.4) stays: a
  brief authored on or before it is never held by this change.
- Three-state (section 4.4): an unreadable design record or ruling is could-not-check, shown with
  its reason, and never a pass. Where the forge was asked, such a brief is not handed out. It never
  fails other briefs.
- A run without the forge is not a failed read. It holds what the tree alone shows to be missing,
  and takes a landed, approved record and a well-formed ruling link at their word, with an advisory
  reason that says what was not read. Otherwise every gated brief leaves the queue on such a run, the approved ones too.
- Approval means a design record whose `ruling:` comment names its `DR-<slug>`
  (spec/registers-v1.md section 7.5, condition 5) and is written by a person. At the start of a brief
  this holds for every record, landed or not: the ruling makes no exception. Only the lint of a pull
  request leaves a landed record as it was judged when it landed (section 7.5), so that no merged
  record turns red.
- Add no back-fill duty for already-delivered held rows (medici-finance/assay#5145, option A).
- Isolated branch and draft PR. Stop at `implemented`; a different identity verifies.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

1. **Ask the gate.** In `statusgen/gate/approval.go`, add one exported method that answers for the
   start of a brief: the design judgment always, and the ruling judgment only for a `gate: human`
   brief with a `decision-issue:`. For the design it reads the ruling comment of the record also when
   the record has landed, by the rule of step 4 (`decided`, not only `takenBack`). Return the two apart, so that a reader can tell which is missing.
   `Ruled` and its other callers stay as they are.
2. **Hold in the queue.** In `decide`, add those reasons to an open brief under one new code, with
   the edge type `design` or `ruling`, the record or decision issue as the reference, and the
   gate's own owner: the author when no record is named, the driver when an approval or a ruling is
   missing. This replaces the present use of `Ruled` there, and a refusal still holds as it does
   today. A brief at in-progress keeps its place, so its reason is advisory. Apply the rule for a run
   without the forge from the Ground rules. Print the code from `Eligibility`, where it holds work
   under way too, and give it words in `status.go` and `wait.go`. A held brief is named once.
3. **Refuse at dispatch.** For a fresh worker dispatch of a stream brief that deskkit reads as
   `Guarded`, use the existing `runConsumerReceiptEligibility`, whether or not the tree declares
   handoffs, and run it once per dispatch. Refuse on a hold of type `design`, on output that cannot
   be read and on a missing row for the brief, with a marker that names the brief and the reason.
   Ignore a hold of type `ruling`: `BriefDecisionWait` keeps that question. Resume (`--pr`), review and
   verify dispatches are not held.
4. **Name the record.** In `ruledBy`, stop accepting a comment that names only a brief that cites
   the record. A comment that names the `DR-` id counts with or without a `Ruling-Subject:` line. In the
   lint, leave the path of a landed record alone. `decided` also reads the link of a citing brief for a
   record without its own, so compare the lint and the queue of this repository before and after: no
   record that landed may turn red, and the only briefs with an approved record that the queue with
   the forge newly holds are those whose ruling does not name it.
5. **Prove the finish.** Add the test of check 3. Expect no change of `transitions.go`; if a path
   turns out not to be judged, report NEEDS_CONTEXT with the path.
6. Add the tests of the other checks, with a seam that switches each new condition off for check 4,
   and the changelog fragment. The fragment tells adopters that open briefs without an approved
   design leave the queue.

## Deliverables

- The hold in the queue, in the eligibility output and at dispatch, and the narrower reading of a
  design record's ruling, in the files named in Context, with tests.
- `statusgen/board/testdata/start-hold-eligibility.json` (planned), which both ends of check 11 read.
- `changelog/statusgen-hold-the-start.md` (planned).

## Verify

Commands run from this repository root. A check that runs one named test greps its exact PASS line,
so a selector that matches nothing fails the check.


## DoD

- Every check passes on the merged head.
- No brief authored on or before the section 4.4 cutover is held by the change.
- On this repository, Next-up without the forge still offers each brief whose landed design record
  is approved, if nothing else holds it.
- With the forge, no brief is offered or dispatched on a ruling that does not name its design record.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter: customer: yes). The driver rules on the Human decision before the
work starts; a reviewer records verdict and date in the stream README table.
