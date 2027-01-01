---
id: DR-milestone-support-10
date: "2026-12-09"
title: "Approve the bounded milestone dispatch and pickup admission, with eligibility source A and loop option (b)"
consequence: major
decided-by: "human:ian"
ruling: "https://github.com/medici-finance/assay/issues/8432#issuecomment-7440635840"
alternatives:
  - "Option 1 with eligibility source B: statusgen --eligibility --json gains the source commit and subject version, and deskdispatch takes that output as a supplied receipt. Ruled out by the choice of source A. Under B the receipt's verdicts are trusted from the caller, and opted-in work holds whenever main moves between the receipt and the claim."
  - "Request corrections (option 2): hold implementation for a revised rule, call site, consumer or preserved rule, for example comparing the whole-tree commit as well as the brief subject revision. The driver accepted the proposal as written."
  - "Hold (option 3): leave /10 at todo pending further evidence or ownership. The driver authorized implementation."
  - "Q1 (a): an unset loop admission hook adds no milestone check. Ruled out: nothing would enforce the hook on a loop that can claim opted-in work."
  - "Q1 (c): loopengine.Claim holds every brief-shaped item when no hook is set. Ruled out: it changes legacy brief loops, which contradicts the legacy-unchanged rule."
accepted:
  - "Implement the bounded design in the appendix of brief 10 as reviewed in PR #8434 at 95289b7ee96eaa0da7933dacc020d1d7c61c7554: one pure deskkit MilestoneAdmission decision with closed admit, hold and refuse reasons, applied first-match in the appendix's rule order."
  - "The check applies to brief-shaped work only: a worker-kit dispatch, fresh or resumed, that passes --brief; a loop item with a non-empty BriefPath; and a deskboard brief row. Issue-only, review-kit and verifier-kit dispatches and non-brief loop items and board rows never reach it."
  - "Legacy brief work is admitted by this check before any rule that needs the eligibility source. An unreadable stream index or brief holds. The parked-source hold applies to opted-in brief work only. These narrow the unedited Task 1, Task 2 and Verify row 1 wording, as the appendix's decision block names."
  - "The subject that can hold work is the brief's workref subject revision plus repository equality. Commit and path are recorded for audit and not compared."
  - "Eligibility source A: move the statusgen tree-to-eligibility host adapter out of package main into an importable package, with statusgen output unchanged, so statusgen and deskdispatch call one adapter in process."
  - "Q1 (b): a loop whose roots contain any opted-in or unknown-class stream refuses to start without the admission hook. Loops over legacy-only roots are unchanged."
  - "The actor, subject, revocation and effect-admission rules stated in the appendix are preserved. The check only subtracts; it advertises no capability, accepts no milestone outcome and does not activate the agentic admission evaluator. tools/desk/internal/dispatchkit/ is not created."
---

**Status:** routed — ruled by the driver in their own login on #8432, and cited by brief
10's `design:` and `ruling:`. `ruling:` links the option comment, which names this record.

**Routes-to:** docs/streams/milestone-support/

## Basis

The decision text comes from the appendix "Proposed milestone dispatch and pickup admission"
of [milestone-support/10](../milestone-support/brief-10-enforce-milestone-capabilities-at-dispatch-and-pickup.md),
as reviewed in PR #8434 at `95289b7ee96eaa0da7933dacc020d1d7c61c7554`. The ruling is two
unedited comments by the configured human driver on #8432.

The first chose the option and the eligibility source
(https://github.com/medici-finance/assay/issues/8432#issuecomment-7440635840). Its creation
and update timestamps are both `2026-12-05T15:40:28Z`. It reads:

> milestone-support/10: 1 — accept DR-milestone-support-10 in PR #8434 at 95289b7ee96eaa0da7933dacc020d1d7c61c7554, with eligibility source A

The second answered open question Q1
(https://github.com/medici-finance/assay/issues/8432#issuecomment-7539089337). Its creation
and update timestamps are both `2026-12-09T03:17:03Z`. It reads:

> milestone-support/10 Q1: b — a loop whose roots contain any opted-in or unknown-class stream refuses to start without the admission hook; loops over legacy-only roots are unchanged. Applies to DR-milestone-support-10 in PR #8434 at 95289b7ee96eaa0da7933dacc020d1d7c61c7554.

Q2 (receipt integrity under source B) does not apply, because source A was chosen. Q3 (the
decision hold's existing fail-open read) needed no answer: this record neither ratifies nor
changes that read.

This transcription creates no new approval.

## Consequences

Implementation proceeds on a new branch and PR against the ruled design. That PR carries the
`TestMilestoneDispatch` and `TestMilestonePickupRecheck` acceptance cases and mutations named
in the appendix, with the Q1 case pinned to option (b), and replaces the brief's `follow-up`
consumer entries with their dispositions. The statusgen host adapter moves into an importable
package with byte-identical output, proved by a guarded test.

## What this record does not decide

It does not stand in for the `gate: human` acceptance at done, record Evidence, or advance the
brief's lifecycle status. It does not advertise `milestone-v1`; that is milestone-support/14.
It does not change the decision hold's fail-open read or the scope of the existing
deskdispatch brief gates. It does not extend the check to work that reaches an opted-in brief
only through an issue-only dispatch.
