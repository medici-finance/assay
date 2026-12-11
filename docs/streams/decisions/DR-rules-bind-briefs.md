---
id: DR-rules-bind-briefs
date: "2026-12-11"
title: "Every brief is judged against the decision-register rules in force at verification: a later register rule supersedes a conflicting delivered Expect clause without an acceptance transition, and only a maintainer-approved exception naming the rule keeps the clause"
consequence: major
decided-by: "human:<name>"
ruling: "https://github.com/medici-finance/assay/issues/8653#issuecomment-7624728329"
alternatives:
  - "Correct each conflicting delivered Expect clause through its own per-brief acceptance transition (the route the acceptance-transition bullet of DR-verifyrun-pg-lane and its D7 name). Not taken: a register rule would then bind a delivered brief only after a separate human approval of that brief's amended table, so a brief delivered against an overruled clause fails verification until someone drafts and lands the transition."
  - "Keep the register opt-in by citation: a ruling binds only the briefs that cite its record in design: or sources:. Not taken: nothing then holds a brief to a ruling it does not cite, so a later brief can assert the opposite of an accepted ruling, pass review and merge, and fail only at post-merge verification, which is the gap #8653 records."
accepted:
  - "Ruling A (amends immutable delivery): a brief's acceptance is its delivered Verify table plus the decision-register rules in force at verification. A later register rule supersedes a conflicting delivered Expect clause without an acceptance transition. The verdict records the clause as superseded by the rule, and the row is judged against the rule. Acceptance transitions remain only for changing a brief's own Command or Expect. This retires, for this purpose, the acceptance-transition bullet of docs/streams/decisions/DR-verifyrun-pg-lane.md and its D7."
  - "Ruling B (exceptions): every brief is bound by every register rule in force unless it declares an exception naming the rule. Only the maintainer approves an exception, in their own hand, corroborated like a ruling link. A rule with no machine check yet still binds, and the verifier judges it until a check exists."
---

**Status:** draft — awaiting approval by name on #8656

The maintainer ruled the substance in their own hand on #8653. That comment names
DR-verifyrun-pg-lane, not this record, and #8653 carries no decision-gate marker for it, so the
registers-v1 §7.5 check reports `record-not-named` on the pull request that adds it. #8656
carries this record's decision-gate marker; once the maintainer approves the record by name
there, `ruling:` is re-linked to that comment.

## Basis

The decision issue is #8653, which proposes making the decisions register the source every
brief is checked against. The maintainer answered it in their own hand with one comment,
https://github.com/medici-finance/assay/issues/8653#issuecomment-7624728329, which rules A and
B. The two `accepted:` entries carry those rulings in this repository's wording, with "the
maintainer" for the approving human; they change no substance. The linked comment is the
authority; where the two differ, the comment wins.

## What this record supersedes

Registers are append-only (registers-v1 §3.1), so
[DR-verifyrun-pg-lane](DR-verifyrun-pg-lane.md) is not edited. For the purpose Ruling A names,
this record supersedes two parts of it:

- its fifth `accepted:` entry, "Held briefs change their approved Verify tables through
  acceptance transitions after the lane ships", where the change a brief would need is only
  to stop asserting a clause a register rule in force has overruled;
- its D7 ruling, which routes each held brief's change through the existing
  acceptance-transition route, for the same case.

Everything else in DR-verifyrun-pg-lane stands. An acceptance transition is still the route
for changing a brief's own Command or Expect, including the Command or Env change a held
brief needs to run in the disposable-PostgreSQL lane.

## What changes

- **Verification.** A verifier reads the Verify table as delivered and the decision-register
  rules in force at the verified commit. Where an Expect clause conflicts with such a rule and
  the brief declares no exception naming the rule, the row is judged against the rule. The
  row's Observed cell quotes the superseded clause and the rule relied on, and names the
  record id and the ruling URL; the Expected cell stays as delivered. A row that holds under
  the rule passes. The Verify table text is not edited. A brief may still take an ordinary
  human-approved transition that drops the overruled clause from its own Expect.
- **In force.** A record is in force only when, at the verified commit, it is not withdrawn,
  any `**Status:**` first token is `approved` or `routed`, its `ruling:` link corroborates under
  registers-v1 §7.5 as the maintainer's own comment naming the record, and no later record in
  force supersedes it for the clause in question. Any other record supersedes nothing; a forge
  read that fails holds the row. This record itself binds only once the maintainer approves it
  by name on #8656 and `ruling:` is re-linked to that comment.
- **Exceptions.** A brief that declares an exception naming the rule keeps its clause. Until
  briefs gain an `exceptions:` key (a later step of #8653), an exception is a section in the
  brief that names the rule's `DR-` id and cites the maintainer's own-hand approval as an
  issue-comment URL passing registers-v1 §7.5 conditions 1 to 5. One that fails a condition is
  no exception; one that cannot be read holds the row.
- **Unchecked rules.** A rule that no tool checks yet still binds; the verifier judges it.

The normative statements are in `docs/protected-paths.md`
(§"Explicit human-approved acceptance transitions") and the `R-original-table-closure` row of
`docs/contracts.md`. The verifier procedure is in the verify-desk skill and the verifier
dispatch kit.

## What this record does not decide

It does not add the `governs:`, `supersedes:` or `exceptions:` keys, the lint matching of briefs
against records, or the propagation report #8653 proposes; those are later steps of that issue.
It does not decide whether the lint enforces an unacknowledged match as a problem or reports it
as a notice first. It changes no closure, admission or corroboration control: what those tools
accept or refuse today is unchanged by this record. Today `statusgen verifyrun` still judges a
row's delivered Expect, so a superseded clause that sets the required exit or a machine-read
output assertion records `fail`, and closure refuses that row. Teaching the tools to apply a
rule in force is later work on #8653; until then such a row stays open with the refusal
recorded.
