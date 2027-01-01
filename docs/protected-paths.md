# Protected verifier paths

Brief: verify-integrity/01. A worker PR can edit the brief's own Verify table, a CI workflow,
a client-side guard or a golden fixture in the same diff as the code those things check —
and, absent this check, nothing notices. `deskpathguard check` is the reviewer-side control
that closes that gap; this page states the protected set, the exemptions and the boundary of
what the check does and does not do, once, so the check, `review-desk` and `verify-desk`
can all cite it rather than restate it.

## The protected set (initial)

A diff touches a protected path when it touches any of:

- a brief's `## Verify` table (detected from the diff itself — the hunk that changed a line
  between the `## Verify` heading and the next `## ` heading; see
  `tools/desk/cmd/deskpathguard/verifysection.go`)
- `.github/workflows/**`
- `.claude/guardrails/**`
- `tools/skillslint/**`
- any path under a `verify.d/**` scripted-rows directory
- golden fixtures under `**/testdata/**`

## The label rule

`deskpathguard check <owner/repo> <number>` applies the `wrote-to-the-test` label — and
prints a `gate-forced: wrote-to-the-test` line the status transition reads — when ALL of the
following hold:

1. the PR author is **not** the desk or verifier identity (the roster's `RoleBotIdentity`
   for those two roles) — this is a full exemption regardless of what the diff touches, so a
   desk- or verifier-authored regen/re-baseline PR is never labelled no matter which paths it
   carries;
2. the diff touches at least one protected path (above);
3. the diff also touches at least one file that is **neither** a brief file
   (`docs/streams/<stream>/brief-*.md`) **nor** a fixture file (`**/testdata/**`).

Condition 3 is what makes a pure-authoring diff (brief file(s) only, or a testdata-only
re-baseline) exempt on its own, without needing a separate identity check: a diff that touches
only brief and/or fixture files can never satisfy it.

A PR carrying a `regen:`-prefixed label is a fourth, independent exemption — it short-circuits
before the three conditions above are evaluated at all.

## Three states, never two

`deskpathguard check` reports one of `checked-clean`, `checked-failed` or `could-not-check` —
matching the verify-integrity stream's own rule. A diff that could not be read (a deleted or
unreadable head) is **`could-not-check`** (exit 6): it is never rendered as clean, and the
label is never applied on a could-not-check verdict. GitHub refuses the whole diff of a change
with more than 300 files. On that refusal alone, the check reads each brief's patch from the list
of changed files. A brief listed without a patch (a rename with no edit has none) makes the
answer `could-not-check`, and the reason names that file. `checked-clean` and `checked-failed` both
exit 0 when the check ran — so a caller reads the `state=` line, not the exit code alone, to tell
them apart (`checked-failed` also prints `gate-forced: wrote-to-the-test`). The exit code is still
a signal for the write: without `--dry-run`, a `checked-failed` check whose label write fails
after the state line exits 5 (refused) or 6 (could-not-check) and prints no `applied:` line — the
label is **not** on the PR, and a caller who read only the `state=` line would wrongly conclude
the gate was forced. A non-zero exit with no `state=` line means the check did not run, which is
`could-not-check`.

On GitLab, issues and merge requests are numbered in separate sequences, so one number can name
both. A bare `check <owner/repo> <number>` then refuses `could-not-check` (exit 6, no `state=`
line). `--kind mr` (`pr` is an alias) names the merge request: only it is read and evaluated,
never the issue, and the verdict, `state=` line and exit codes are the ones above. On GitHub the
flag is accepted and changes nothing. `--kind issue` is refused (exit 5): an issue has no diff.

## What this check does NOT do

- It does not run the house ruleset / branch-protection half — that is a repo-admin change
  out of this brief's scope, tracked separately, and lands once applied.
- It does not itself change what `deskflip` requires. A `wrote-to-the-test`-labelled PR is
  forced to `gate: human` at the STATUS TRANSITION (the brief's own status-machine, not the
  ready-flip) — per the 2026-09-09 ruling that a human-gate block sits at the status
  transition, never at the ready-flip. `deskflip`'s own conditions are unchanged; see
  `tools/desk/cmd/deskflip`'s test suite, which this brief adds no new case to (there is
  nothing there to change).
- The `## Verify`-table detection (condition 1's first bullet) starts from the diff text:
  `verifyDiff` in `tools/desk/cmd/deskpathguard/verifysection.go` reads each hunk's heading
  context. Before listing files, the check reads the base and head commit IDs once. When
  a mixed change needs a comparison, `resolveBriefs` in `verifycomparison.go` reads the IDs
  again after the diff. These two reads cover all uncertain briefs. If either ID changed
  or could not be read, those briefs stay protected without any file reads. Otherwise,
  the check reads each brief at both commits and clears it only when the whole `## Verify`
  section text is identical, so a Shell or Env cell edit still counts. An unreadable file
  or table stays protected. Each compared brief prints a `verify-comparison:` line
  with its outcome. The next section covers verify-desk's merge-base re-derivation.

## The re-derivation step (verify-desk)

`deskpathguard rederive --root <checkout> --brief <path/to/brief.md>` is verify-desk's
pre-change re-read on a labelled brief: it resolves the merge-base of `HEAD` and
`origin/main`, reads the brief's `## Verify` table as it stood there, and compares it against
the table at `HEAD`. Every row present at `HEAD` whose `#` cell also exists at the merge-base
runs with the **merge-base row's own command and expect** — an edit to an existing row's
command at `HEAD` is bypassed, never trusted. A row whose `#` cell has no match at the
merge-base is reported **`author-added`**, never `pass` — the row the worker itself added is
never treated as a witness of anything.

This is the single-point-of-failure's second layer (see the brief's `facts:`): the reviewer
check above is the ONE control until the house ruleset lands; this re-derivation is what
catches an edit the check missed, because it reads git history rather than a label.

### Recording closure after re-derivation

A delivered brief is closed on checks that somebody other than their author has read. A check that
changed after the delivery counts only after somebody else approved the change and the check ran again.

**In a stream that keeps records** (`docs/streams/<stream>/records/` exists) statusgen holds both
facts itself. Every run names the hash of each check it ran, so a pass counts only for the check as
it is worded now. The person who changes a check of a delivered brief records why, in the same pull
request, with

```sh
statusgen check-change example-stream/01 --reason 3="the flag was renamed"
```

It prints the comment that approves the change. The lint and the gate refuse such a brief until that
comment is there and the check has passed again. In a brief with a risk or with `gate: human` a person
writes it. In any other brief a second agent may, if it neither made the change nor delivered the work. Whoever
opened the pull request, wrote a commit in it, or is named there as co-author with a GitHub noreply
address made the change.
A change that brings work beside the edit of the check always needs a person.

A check that the delivery itself added, changed or dropped is **`author-added`**: its pass does not count,
because whoever did the work may have fitted the check to it. A dropped check holds the whole brief. The work can still be merged and the
brief be `implemented`. It becomes `verified` when somebody else has read the checks and says so on
the decision issue or on the pull request that delivered the work:

```text
approve example-stream/01 check-change <digest>
```

`statusgen verifyclosure --brief example-stream/01` prints the line with the digest. It covers all
checks of the brief as they stand, so one line is enough, and a later change of any of them needs a new one.
A person writes it. Only in a brief without a risk and without `gate: human`, whose work the desk or a
verifier delivered, may another agent do so. statusgen takes that from who delivered it and not from the
label, which anybody with write access can remove. A check stays `author-added` when somebody changes it
later, or gives it another number.

The last line `On-behalf-of: human:<name>`, which the [desk tools](on-behalf-of.md) put under everything they
post, is not read as a part of an app's comment. It is still the comment of that app, never of the person it
names. A comment by a person's account that ends with this line approves nothing: software wrote it.

A check that changed or went away after a delivery without such an approval on record is **`changed-since`** and
waits for the same line. In a brief without a risk and without `gate: human` a second agent may write
it, as above; when the forge and the history do not show who made each change, or the brief had another stream or
number at the delivery, a person does. A new title in the file name changes nothing. In a brief that was delivered in several steps, statusgen looks
at every step and at what happened between them.

**In a stream that still has Verify tables** a brief whose checks never changed closes as before.
One whose checks changed after delivery, or that carries a `Verification-Table:`,
`Acceptance-Transition:`, `Re-Baseline:` or `Evidence-Repair:` line, cannot be closed or run under
those lines any more: no current statusgen reads them as an authority. Convert the stream first,
with `statusgen migrate records-v1`. The conversion reads the recorded approvals as history. When a person merges it as a
merge commit, that merge approves the changed and dropped checks that its list names one by one, as they
are there; not in work of their own, and nothing that changes later. Neither
the line nor a comment it links to is taken as proof; the gate looks the comment up again.

Where a person has to approve, whoever drafts the approval drafts it for them. No tool, agent or label
gives one, and merging the edit does not either.

### A rule that came later

A later decision-register rule is not a change of a check, and it needs no approval of one.
Ruling A (https://github.com/medici-finance/assay/issues/8653#issuecomment-7624728329): a brief's acceptance is its delivered Verify table plus the decision-register rules in force at verification.
A later register rule supersedes a conflicting delivered Expect clause without an
such an approval. The verdict records the clause as superseded by the rule, and
the row is judged against the rule. That approval remains only for changing a
brief's own Command or Expect. A brief that declares an exception naming the rule,
approved by the driver in their own hand, keeps its clause (Ruling B, the same
comment). The record is
[DR-rules-bind-briefs](streams/decisions/DR-rules-bind-briefs.md). Supersession edits
nothing: the delivered Verify text stays as delivered, and every original row still
runs its original Command.

A record is in force only when, as it stands at the verified commit, it is not
withdrawn, every `**Status:**` line it carries has first token `approved` or `routed`
(a record with no Status line is judged on its ruling alone; any other token, `accepted`
included, supersedes nothing), its `ruling:` link corroborates under all six
registers-v1 §7.5 conditions (an unedited comment by a personal account that the
human-login map resolves to the driver, naming the record's `DR-` id, on an issue whose
decision-gate marker names the record or a brief whose `design:` cites it), and no
later record in force supersedes it for the clause in question. Any other record,
including one with no `ruling:` link, supersedes nothing, and the row is judged against
its delivered clause. A forge read that fails is could-not-check and holds the row; it
never counts as "no rule". An exception counts only when its cited approval is an
issue-comment URL passing the same §7.5 conditions 1 to 5, naming the rule's `DR-` id,
and also naming the brief (path or `<stream>/<NN>` id) and granting it the exception;
the rule's own `ruling:` comment is never an exception approval. One that fails any of
these is no exception, and one that cannot be read holds the row. The verifier writes
the supersession note in the row's Observed cell, quoting the superseded clause in a
code span (a clause containing HELD or could-not-check is cited by row number and
position instead) and the rule relied on with the record id and ruling URL, and leaves
the Expected cell as delivered. Supersession does not forbid a change: a brief may still take an
ordinary human-approved one that drops the overruled clause from its own Expect.

The tools do not apply supersession. `statusgen verifyrun` judges the delivered Expect, so where the
superseded clause sets the required exit or an assertion on the output, the check fails and the
brief stays open with the refusal recorded, until its check is changed with an approval. Nobody edits
a run or routes around the refusal. A clause the tools do not read is judged by the verifier under
the rule today.

### Controlled comparisons for preservation and delivery ranges

A failed consumer command on the parent can mean that the delivery was
unreadable there. The exit code cannot establish a missing route. Keep the
original result and pins. An empty Go test selection ends with exit 0, so it
establishes no failure by itself. A check that requires the `--- PASS:` line of
the named test does fail while that test is missing, and that failure counts
(rule 27 in [brief rules](brief-rules.md)).

[Option 1b](streams/decisions/DR-fail-first-proof.md) requires a merged,
independently reviewed fault list, then an unedited human approval for that
specific check, runner digest, fault and delivery. Two fresh runs must use
different verifier issues and different models, at least one strong. Both must
pass on clean input, detect exactly the named fault and pass again after
restoration. Recheck the review, approvals and runs whenever reading the
evidence. The current run record does not carry this proof. A pod result, a
historical failure or a design decision alone cannot supply it. All amendment,
coordinator and final acceptance requirements remain in force.
