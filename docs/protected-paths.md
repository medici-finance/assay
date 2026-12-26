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
label is never applied on a could-not-check verdict. `checked-clean` and `checked-failed` both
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

The independent verifier puts one live marker in the current Evidence run, before
its final verdict (full immutable Git object IDs, not branch names):

```text
Verification-Table: delivery=<sha> base=<sha> original=<sha>
```

`delivery` is the landed implementation commit on the observed HEAD's first-parent
chain. Other reachable commits do not establish mainline delivery. For a squash delivery, `base` is
its exact parent; for a two-parent merge, it is the parents' unique merge-base.
Before using a two-parent merge baseline, the evaluator also requires the first-parent
main acceptance table to equal the divergence table; otherwise independent
re-derivation is required.
`original` is the actual pre-change re-derivation revision. It must be an ancestor
of `base`, and its complete parsed Verify table must equal the table at `base`.
If main changed that table while the delivery was in flight, closure refuses;
retain the independent re-derivation and resolve the discrepancy explicitly.
Missing objects, root/octopus deliveries and ambiguous merge bases refuse too.

The current Verify section must still equal the delivered section. Every original
row ID remains mandatory, with its original Command, Expect and class; removing or
renumbering one refuses. An edited command needs a witness of the original command,
and an edited Expect cannot change the required original process exit. As with
ordinary witnesses, output assertions require independent inspection of the recorded
output hash and primary output. The audit does not reconstruct output from a hash.
Unchanged delivered text does not freeze the judgement of an Expect clause: under Ruling A (https://github.com/medici-finance/assay/issues/8653#issuecomment-7624728329), a later decision-register rule in force at verification supersedes a conflicting delivered Expect clause without an acceptance transition; see
[Explicit human-approved acceptance transitions](#explicit-human-approved-acceptance-transitions).

Each added row's latest matching witness reports `author-added; execution exit=0
sandbox=unshare; no acceptance credit` (with the actual observed exit and sandbox).
It is a supplemental disposition, never a passing acceptance witness. Retain the
normal witness columns and primary execution evidence. A later pass claim does not
override this accounting. The execution command does not automatically rewrite a
current-table run into a re-derived run: the verifier must retain the original
commands and results before producing the closure record.

When the delivery added supplemental rows but changed no original row, the
independent verifier records that run with a protected record: a file holding
only the `Verification-Table:` line above, passed as `--acceptance-record` (same-repository host execution or the closed bracket below; no `--acceptance-forge`, since it
reads no approval):

```sh
statusgen verifyrun --root . --brief docs/streams/example/brief-01-example.md \
  --acceptance-record record.txt
```

It refuses before any row runs unless the current Verify section equals the
delivered one and every original row's delivered definition (command, Expect,
class) equals its original definition; a changed original row is an acceptance
transition (below) with its own approval. Which rows are supplemental is derived
from git at the recorded coordinates, never read from the record, and a record
with any other line refuses. The run writes the marker, witnesses the original
rows on their delivered (and original) commands, and labels every supplemental
row `author-added; … no acceptance credit`. The audit above then applies unchanged:
original credit still needs a fresh passing witness of each original row, and a
supplemental witness reworded as a pass, or a run without the marker, does not close.

`verifyrun --check`, `brief --check-verified`, `verifyclosure`, the verified flip,
the reconciliation fold and lint use the same protected-table evaluator. Lint's
fail-first and row-strength checks retain the original acceptance table. Human row
gates, verifier authorship, admission and full closure lint remain required. The
marker proves local immutable object contents and ancestry; it is not a forge
identity attestation, permission or a replacement for independent verification.
This local history proof is relative to the checked HEAD: the independent verifier
still identifies the actual delivery; it does not bind that identity to a forge PR.
Run protected closure from a landed-mainline checkout; a branch that imports it
only through a merge can fail closed.

Coverage observes the same original acceptance rows. Its typed
`AcceptanceRevision` records the validated original definition revision; the
evaluator reads that actual historical Expect and compares it to the selected
original Expect. The witness keeps its execution revision and all content and
dependency checks. Invalid provenance creates an explicit held claim, including
when a separate pattern supplies other passing claims.

Retain previous Evidence runs. Each protected run contains its own marker and
witnesses, followed by its final strict `**VERIFY: PASS**` verdict. Closure,
audit, coverage, flip, reconciliation and lint select that same latest run, never
borrowing an earlier marker or witness. Duplicate live markers within one run, a latest failed or
malformed verdict, and unfinished live content after the last PASS refuse
closure. A caller with an already-selected run retains full Evidence through
the shared context adapter: earlier protection still requires current provenance,
while ordinary unmarked records audit only their selected run. Passing the selected
text alone loses that context and is not a valid protected closure input.

Marker classification and validation use the same canonical marker scan.
The shared selected-run audit preserves full-record classification: protected
records retain full history, ordinary records audit only their selected run, and
a selected string that would newly classify as protected refuses as ambiguous.
Ordinary canonical auditing can normalize selected text internally; no assumption
that comment removal is idempotent grants an exemption or older-row credit.

### Explicit human-approved acceptance transitions

The immutable-delivery rule above remains the default. A versioned brief may opt
into later, separately landed command or Expect corrections. This is a new human act,
not an authority inferred from merging a source edit, incrementing `version:`, a
label, a local record, an APPROVED review, or a bot relaying a person's words.

On a pull request, `statusgen --lint` refuses an edit to the Verify section of a
brief the board shows `implemented`, `verified` or `done` at the merge-base unless
the edit is declared as a transition (#7870). A declared transition raises the
brief-v2 `version:` by exactly one, and the pull request body carries the decision
issue's marker line for that brief, `<!-- acceptance-transition: <brief path> -->`.
An edit that returns the section byte-for-byte, with `version:` equal, to the
accepted state passes without one. The accepted state is the latest delivery (a
row demoted and delivered again anchors on the re-delivery) or the last link; the
state before the latest link also passes, so a declined link can be backed out.
Whether a link was approved is a forge fact this check cannot see, so after a
single link the delivered table is still reachable this way; the post-merge checks
below judge it. A return two or more links back is refused. The check is keyed on
the board row, not the path: a pull request that adds, removes or moves a
delivered row's brief file is refused, except an approved archive move of an
unchanged file (the same blob) to the stream's `done/` directory or to
`docs/archive/<stream>/`, alone or with the whole stream. A move that also edits the
file is refused. An archived brief's Verify table is guarded like any other, with
the same round trip anchored on its archive move, and the row's status is read
from the live or the archived stream README, whichever shows it delivered. Non-regular brief files
fail closed. The check reads the pull request event and the merge-base history.
It fails closed when either cannot be read, so the lint job needs full history
(`fetch-depth: 0`). Outside a pull request it does nothing. Passing it does not
approve anything. The human approval names the merged amendment commit, so it
follows the merge, and the post-merge checks below still require it.

A later decision-register rule is not such a correction, and it needs no transition.
Ruling A (https://github.com/medici-finance/assay/issues/8653#issuecomment-7624728329): a brief's acceptance is its delivered Verify table plus the decision-register rules in force at verification.
A later register rule supersedes a conflicting delivered Expect clause without an
acceptance transition. The verdict records the clause as superseded by the rule, and
the row is judged against the rule. Acceptance transitions remain only for changing a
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
the Expected cell as delivered. Supersession does not forbid a transition: a brief may still take an
ordinary human-approved transition that drops the overruled clause from its own Expect.

The closure tools do not apply supersession yet. `statusgen verifyrun` judges the
delivered Expect, so where the superseded clause sets the required exit or a
machine-read output assertion, the row records `fail`, and closure, `verifyflip` and
`--lint` refuse it. Such a row stays open with the refusal recorded until #8653 lands
supersession in the tools; nobody edits a witness or routes around the refusal to
close it. A clause the tools do not read (prose beyond the exit and the
machine-read output forms) is judged by the verifier under the rule today.

The legacy one-line transition supports a command-only or an Expect-only correction to an existing
original row. A command correction retains its exact Expect, class, shell, order and
obligations. It must occupy one unambiguous code span with byte-identical surrounding
context, and its delivered row must still match the complete original definition.
An Expect-only correction retains the complete original Command, class, shell, order
and obligations. A command and Expect cannot both change in the same approved row.
Original rows cannot be added, dropped or renumbered; tables retain the explicit
first-column `#` IDs. Supplemental rows cannot change or gain acceptance credit.

Every command correction must be named by the exact human approval's `rows=` list.
That list may also explicitly name original rows whose only difference from the
original is their Expect, including an Expect strengthened at delivery. An older
command-only approval does **not** acquire that new scope: an unnamed Expect change
continues to owe the original Expect. Unknown, supplemental, duplicate, reordered
row IDs and an omitted command correction refuse. The immutable amendment SHA binds
the exact columns and values; no approval of an arbitrary future assertion is inferred.
Coverage records the original revision for retained obligations and the approved
amendment for explicitly selected corrections.

The runner prints a derived diagnostic such as
`Acceptance-Changes: 2=Expect,3=Command` in its generated closure record. This names
the approved columns in table order; it is output only, never descriptor input or
an authority supplied by a witness. Audits still derive effective obligations from
immutable Git snapshots and re-corroborate the exact approval.
The amendment must be on the observed HEAD's first-parent chain after delivery.
A squash amendment has one parent. A two-parent amendment needs a unique merge
base whose acceptance table equals pre-merge main. Intermediate acceptance edits,
ambiguous bases and octopus merges refuse. The amendment increments the existing
brief-v2 `version:` by exactly one; the current version and Verify section must
still match it. Historical Evidence must survive unchanged through amendment and
remain a prefix of the current record. No earlier result receives new credit.
The delivery-to-pre-amendment prefix check has one bounded exception, approved in
[the #4563 ruling](https://github.com/medici-finance/assay/issues/4563#issuecomment-6528575948):
when the complete delivered Evidence is exactly the generated comment
`<!-- Independent verifier appends one row per Verify command after implementation. -->`
(ignoring surrounding whitespace), that same exact comment may survive as a
Markdown quotation in pre-amendment history. A missing or edited placeholder,
another comment, or any substantive delivered result still requires the ordinary
byte prefix. The amendment must still preserve its parent's entire Evidence
exactly, and current Evidence must still retain that entire history as its prefix.
This exception grants no witness, approval, admission or lifecycle credit.

A human recognized by the existing external human-login roster posts an unedited
comment on a same-repository decision issue. That issue contains
`<!-- acceptance-transition: docs/streams/example/brief-01-example.md -->`.
The comment contains exactly the following payload, with actual full Git IDs and
every changed Command row and each Expect-only row being approved, in table order.
An unnamed Expect-only row retains its original assertion:

```text
Approve acceptance-transition v1
repo=example-org/example-repo
brief=docs/streams/example/brief-01-example.md
delivery=<sha>
base=<sha>
original=<sha>
amendment=<sha>
rows=2,3
```

The existing ruling resolver reads the comment and its parent issue directly.
It verifies repository, issue membership, unedited timestamps and the mapped
non-bot author. The transition owner additionally requires that exact payload, normalizing only
CRLF line endings to LF before comparison. Approval reads are bound to github.com;
other origin hosts refuse before contact, even when owner/repository names match.
GitHub HTTPS, SCP-style SSH and SSH URL origins remain supported.
Missing, edited, stale, bot-authored, cross-brief or unverifiable approval refuses.
The human approves a specific immutable amendment, not arbitrary future changes.

A coordinate-only transition descriptor contains these two literal lines:

```text
Verification-Table: delivery=<sha> base=<sha> original=<sha>
Acceptance-Transition: amendment=<sha> approval=https://github.com/example-org/example-repo/issues/42#issuecomment-123
```

The independent verifier can execute it with:

```sh
statusgen verifyrun --root . --brief docs/streams/example/brief-01-example.md \
  --acceptance-record transition.txt --acceptance-forge
```

Keep the descriptor outside the clean execution checkout. The host checks admission
and the immutable approved plan before executing. It runs every original obligation
(including unchanged original commands) plus supplemental rows, emits actual output
hashes and full immutable execution revisions, and labels supplementals without
acceptance credit. The verifier still inspects primary output and appends the strict
final verdict. Execution alone never creates an independent closure verdict.
Every original row needs a fresh witness at or after amendment; the shared audit
requires committed independent provenance and preserves source/admission checks.
For example, `sh check.sh` may become `sh check.sh --no-pull` with identical Expect.
This does not authorize pulling images or network access during execution.

`--acceptance-forge` permits read-only approval lookups; it grants no approval.
The target is printed before first contact. It is available on the main statusgen
lint/coverage/status paths and `brief`, `verifyrun --check`, `verifyclosure`,
`verifyflip`, and `reconcile`. Use the same flag on `deskevidence` (including
`flip`): its production child audits, outcome check and lint receive it explicitly
in argv. No environment variable enables these reads. Without opt-in, transitioned
records remain held while unamended records retain their existing offline behavior.
Each authoritative evaluation corroborates the ruling afresh; there is no local
approval cache or supplied approval boolean.
A Verify row that expects a clean repo-wide lint is credited by the forge-enabled
run, as [brief-rules rule 51](brief-rules.md) states.

Before promoting a transitioned brief, the adopting repository must upgrade its
pinned binary and explicitly enable `--acceptance-forge` on **every authoritative
CI invocation** that will read that record: lint, coverage/status regeneration,
model auto-flip, reconciliation and their retry commands. Supply the existing
`GH_TOKEN`/`GITHUB_TOKEN` read credential and external mapped-human configuration
through that workflow's established credential boundary; do not expose privileged
credentials to untrusted branch code. Those two variables are the ruling read's
only credential inside an admitted `statusgen verifyrun` and in any process its
Verify rows start: there it never falls back to a stored forge login (`gh auth
token` or the cell's ambient copy of it), and with neither variable set the read
is a could-not-check. The same holds wherever verifier admission would be
required, even with no verifyrun running: a `DESK_LOOP` naming a verify loop, or
a working repository holding the verifier attestation file. Where none of those
signals holds, the stored-login fallback is unchanged. The repository's workflow approval is the
opt-in. A desk command's flag does not change later CI jobs. An old pinned binary
cannot receive this flag, and a default offline CI invocation will hold the record
or fail lint. Verify the upgraded workflow can corroborate the exact ruling before
committing a final transition verdict. This source change does not activate any
repository's workflows or provide any actual amendment approval.

A protected or transition record may run inside a closed **container-netns transition bracket**
opened and closed with the same `--acceptance-record` descriptor. The dispatch host
performs the protected plan and clean-source checks at open, re-reads transition approval
with `--acceptance-forge`, and binds the exact planned table, row IDs, source and changes
in the receipt. By default the container takes the same descriptor and executes the
table carried in the receipt. For a table byte-identical to admitted source, the host
may add `--source-acceptance` at open. The receipt then carries the approval coordinates
and table digest. The container takes only the receipt and reads the table from its
explicit `--root`, checking both digests before any row runs. Both forms keep approval
reads on the host.
Close re-plans with a fresh approval read and compares the complete receipt plan,
byte-exact table and witness descriptor, changes and commands before appending anything.
`deskdispatch --check-verifier` runs only on the dispatch host. A different-runtime
runner still refuses `environment changed since admission: runtime`; the runtime
recheck is unchanged and the container is never re-admitted. Protected container
execution requires explicit `--root`. It runs `--fail-first` for the complete
comparison of an approved transition, described below; cross-repository admission
refuses it. Credit is unchanged:
`credit=credited` only, never a matching bracket digest alone.

For an approved transition, an independently admitted verifier on the same
repository's host can run the full table with these options (#9386).

```text
statusgen verifyrun --root <home> --brief <path> --acceptance-forge \
  --acceptance-record <record> --fail-first --delivering-commit <full-delivery> \
  --base <full-first-parent> --base-log <new-absolute-directory-outside-home>
```

Use the authenticated delivery's **first parent** for the comparison. The
Verification-Table marker retains its own base, which can differ after a merge.
This requires a clean checkout of the strongly admitted source and one numbered
table without supplemental rows. Each risk-bearing command runs against the
parent before the complete approved table runs at head. Partial runs, ambiguous
commands, missing output and changes to admission, approval or source stop the run.
Keep output private and inspect it for missing prerequisites or authority failures
before relying on a red result. A check that passes on both trees fails the
comparison. Rule 51 still applies only at head. This grants no closure credit by
itself and does not change the cross-repository rules.

The same comparison runs in the container-netns bracket (#9487). Open the bracket
with the approved record and export the history. When the home has Go module
roots, also name the comparison at open, so the module cache holds the first
parent's modules too:

```text
statusgen verifyrun --open-bracket --root <home> --brief <path> --out <receipt> \
  --acceptance-forge --acceptance-record <record> --history-out <pack> \
  [--module-cache <new-directory> --fail-first --base <full-first-parent> --delivering-commit <full-delivery>]

statusgen verifyrun --root <home> --brief <path> --sandbox=container-netns \
  --admission-receipt <receipt> --container-image-digest <digest> --witness <new-file> \
  --acceptance-record <record> --fail-first --base <full-first-parent> \
  --delivering-commit <full-delivery> --history-pack <pack> \
  --base-log <new-absolute-directory-outside-home>
```

The open step authenticates the delivery and its first parent and records both in
the receipt. The container reads no host Git and no forge, so it takes them from
the receipt only. The container run needs `--history-pack`, `--base-log`, `--base`
and `--delivering-commit`. It refuses any other base or delivery, a receipt
without the recorded pair, `--rows`, `--dry-run`, supplemental rows, a
source-acceptance receipt and a cross-repository receipt.
The approved table runs at the first parent and then at head. Close the bracket
with the same record and `--acceptance-forge`: close re-reads the approval. When
the witness carries Base cells, close refuses, appending nothing, unless every
risk-bearing row records the first parent, the delivery, a red or green base
result and its retained output. A witness with no Base cell closes as a
head-only run, and the closure gate still refuses a risk-bearing row that has no
Base cell. The pinned container runner must hold this support; a newer host binary alone does
not.

Under cross-repository transition admission (a version-2 binding), cross-repository
admission may carry an acceptance record on the host and in the bracket. Every coordinate
resolves in the tracking repository. The plan is computed from the tracking checkout, which
must be clean at the binding's tracking commit and hold the bound brief bytes before and
after planning. The approval, and any Evidence-Repair approval, is read from the binding's
tracking repository; a tracking `origin` naming another repository refuses before any forge
read. The rows run in the deliverable home at the bound source. A version-2 receipt's
acceptance member also carries the tracking commit and brief digest, each equal to the
binding's; the container refuses a member whose values differ, and close re-plans both.
Source acceptance is refused for a version-2 receipt. Execution with `--acceptance-record`
and `--in-container` or `--check` still refuses, as does `--fail-first` under
cross-repository admission. The fenced runner gains no network access.
Row retirement, shell changes, a class change outside an ordered v2 `Class` link
(see below), row add/delete/renumber, supplemental amendment or promotion, and table-layout migrations other than the `Env`-column addition of an
ordered `Env` link remain unsupported. Human closure gates, independent review and release/pin
requirements remain separate; this mechanism performs none of those actions.

#### Ordered approval chains

A descriptor may instead follow its one `Verification-Table:` line with contiguous
chain markers in order, starting at 1. It cannot mix chain and legacy markers,
repeat an approval URL, or include another line:

```text
Acceptance-Transition: link=1 amendment=<sha1> approval=<url1>
Acceptance-Transition: link=2 amendment=<sha2> approval=<url2>
```

Each link has its own unedited mapped-human approval on the same repository's
marked issue. Its exact payload is (CRLF may be normalized to LF). Leading or
trailing whitespace, including a final newline after the rows value, is refused:


```text
Approve acceptance-transition v2
repo=<owner/repo>
brief=<brief path>
delivery=<sha>
base=<sha>
original=<sha>
link=<k>
predecessor=<previous amendment; delivery for link 1>
amendment=<sha>
rows=<id>:<Command|Expect|Command+Expect|PlainCommand|CommandMarker|Env|Class|Class+Expect>,...
```

Rows appear in table order with their exact changed-column token. Every changed
Command must be named. An unnamed Expect drift retains the prior effective Expect.
Each link is applied to the preceding effective rows, so a previously corrected row
may be corrected again. A `Command+Expect` approval may replace the whole Command
cell, including prose and multiple spans; row ID, order, class, shell and obligations
remain fixed. The `Command` token retains the one-span/context rule. Link 1
alone may reuse a v1 approval under the unchanged v1 rules, without combined cells.
Legacy one-line descriptors retain their original rules and refusal verdicts,
except that they refuse any Env change (see `Env` below).

An ordered v2 link may use the exact payload suffix `rows=none` for an amendment
that increments the brief version by one and leaves the Verify section byte-identical.
The planner compares section bytes after CRLF normalization at the preceding
approved revision, the amendment's first parent, the amendment and, for merges,
the unique divergence base. It derives eligibility from Git before granting
authority to the payload. The ordinary ancestry, version, historical Evidence and
fresh witness requirements still apply. The existing marked issue and a separate
unedited mapped-human v2 approval are required for the exact link. An empty row
list, a v1 approval or a changed Verify section cannot authorize this link form.
It carries the effective table forward unchanged without assigning any row a new
acceptance revision. Later row corrections still require their own exact links.
[Design ruling](https://github.com/medici-finance/assay/issues/8440#issuecomment-7438858510)

Use `CommandMarker` only on an ordered v2 link that inserts exactly
`cmd:` and one space at the start of a single existing visible code span.
The old cell must have multiple spans and no unambiguous executable command.
The marked command must be the text of that same span and must check
something: a vacuous command such as `true` refuses. A second marker, hidden
markup, selection that overrides a command-shaped first span, or any other
change to the row refuses this approval. The delivered row must still equal
its prior accepted definition, every raw cell included. The approved full cell
is installed and parsed again. Its receipt records the changed column as
`Command`, the same net column diff as any other command change; the approval
itself names `CommandMarker`. Neither a prior `Command` approval nor a v1
approval grants this scope.
[Split ruling](https://github.com/medici-finance/assay/issues/9389#issuecomment-7869934989)

One pinned exception lets the delivered Command cell differ from the prior
accepted one. In desk-containers/27, the first-parent delivery of #8542 already
carried the approved RustFS drill while the original cell still described
MinIO. Only link 2 for row 9 of that exact Assay delivery may cross this
difference. The planner pins both historical Command cells by digest, the
delivery, the repository and brief path, and the drill executable. The only
further edit to the delivered cell may be the marker, and every other cell of
the row must match the prior accepted definition. A separate human v2 approval
must name `9:CommandMarker` and the actual predecessor after the amendment
lands. This does not admit a baseline run, authorize an amended expectation or
confer any verification credit. `markerDrill` in `statusgen/markerdrill.go`
owns these coordinates.
[Exception ruling](https://github.com/medici-finance/assay/issues/9389#issuecomment-7876091806)

Use `PlainCommand` in a v2 approval when both Git revisions contain an entire
unformatted shell command in an explicitly classed `check` or `check:ci` row
using `sh`. Inspect both raw cells at the immutable revisions named in the
approval. Each must equal the command the runner extracts. This form excludes
backticks, hash signs, markup-like tags, links and character references, and
invisible formatting. Shell variables, redirections and table-escaped pipes
can be part of the command. Every other cell, including Expect, environment
and obligation annotations, must agree across the original effective row, the
predecessor and the amendment. For example, `rows=5:PlainCommand` approves
only that replacement. The receipt reports the affected column as `Command`.

Use `Env` (`rows=<id>:Env`) in a v2 approval for a row whose Env cell alone
changes (human ruling D7 on https://github.com/medici-finance/assay/issues/8271).
Every changed Env must be named; an unnamed Env change refuses, and every
unnamed row keeps its prior effective Env. Every other cell of an `Env` row
(Command, Expect, class, shell, obligations and any extra column) must stay
byte-identical, so a row cannot change Env together with another column in one
link; correct the other column in its own link. A v1 approval, including one
reused by link 1, and a legacy one-line descriptor refuse any Env change. One
layout change is admitted: an `Env` link may add the `Env` column to a table that
has none. The amendment header must equal the prior header with exactly one
`Env` cell inserted, the link must name at least one `Env` row, and every unnamed
row takes an empty Env cell, which is the meaning it had without the column. A
non-empty Env on an unnamed row refuses, and every other header change still
refuses as "table-layout changes are unsupported". The transition admits an empty
Env on an unnamed row, but `statusgen --lint` refuses one on a `check` or
`check:cluster` row once the column exists, so the link that adds the column must
name every env-bound row. An `Env` link earns no
credit: every original row still needs a fresh witness at or after the final
amendment. The receipt below names each net Env change as `Env`.

Use `Class` (`rows=<id>:Class`) in a v2 approval for a row whose execution class
alone changes, for example `check +dereference` to `gate:model +dereference`.
Use `Class+Expect` when the same row's Expect changes in the same link, for
example to name the lane that now decides the row. The Command cell, shell, Env
and every obligation word stay fixed. Obligation words are compared as written,
so a word the resolver does not know cannot be added or dropped either. The new
class must be a known row class. A `gate:human` row keeps its class: a human
decides that row, and a transition does not move that decision. A change to
`gate:human` is admitted. Every changed class must be named; an unnamed class
change refuses with "human approval omits a changed Class". The delivered row
must still carry its complete prior effective definition. A row whose Command or
Env changes in the same link keeps its existing refusal, so correct those in
their own links. A v1 approval, including one reused by link 1, and a legacy
one-line descriptor refuse any class change. The effective table rewrites only
the named rows' Class cells (and Expect cells for `Class+Expect`). A `Class` link
earns no credit: the row runs as its new class directs, and every original row
still needs a fresh witness at or after the final amendment, as for every other
link. The receipt names the change as `Class` or `Class+Expect`.

Every first-parent Verify or version change from delivery through HEAD must be
exactly one ordered amendment, with one exception, the byte-identical round trip
(human ruling on #6599). A span of unlinked first-parent changes that leaves the
accepted state, which is the delivery (or its re-baselining commit) or the last link, is a no-op when it returns
to that state before the next link. The return must make the Verify section
byte-identical to the accepted one and `version:` equal to the accepted version.
Byte-identical means equal after the walk's existing normalization: CRLF line
endings become LF and only the Verify section is compared. No other trimming
applies, so a restore with reordered rows, a changed space or tab, an added blank
line, or a different version still refuses as `link <k> missing at <12-hex>`,
naming the span's first revision. The span must close before the next link: a link
that lands while a span is still open refuses. The next link's predecessor stays the
accepted revision, so a collapsed span never yields a version step and an approval
must still name that revision as predecessor. A round trip after the final link has
no later link to close against and refuses. Each parent table and unique two-parent merge base
must match the preceding table; the version increases by one at each amendment.
Evidence preservation, including only the existing empty-placeholder exception,
stays unchanged. Immutable history and row-shape checks precede approval reads.
Retention of an unnamed Expect depends on the actual prior approvals: if a later
Command correction uses a parent row carrying that unapproved Expect, it refuses
with "a changed command must still carry its complete prior definition", after
reading earlier approvals. Explicitly approving the earlier Expect allows the later
Command-only correction against that effective prior row. A later combined approval
does not repair the missing prior definition.

Refusals name the link; a missing amendment names `link <k> missing at <12-hex>`.
A fetch failure is could-not-check and grants no credit. A directly observed HTTP
404 or 410 refuses as "human approval could not be corroborated" through the shared
ruling reader; neither result grants acceptance credit.
There is no chain-length cap and no approval cache. The complete first-parent walk
reads each commit's table and version, so its cost grows with history since delivery.
It deliberately retains the complete walk rather than applying path-history
simplification that could omit an acceptance edit.

#### Versions before a brief-v2 migration

A brief delivered as brief-v1 has no `version:`. Moving its header to brief-v2 adds
`version: 1`, which is a schema change and not a change to the acceptance
definition ([#9517](https://github.com/medici-finance/assay/issues/9517)). Both
planners, the acceptance transition and the [re-baseline](#re-baselined-deliveries),
read versions through one function, which counts a revision without `version:` as
version 1 only when all of these hold:

- it is the delivery or a later commit on the delivery's first-parent chain, before
  the first revision that declares a `version:`;
- that first declared version is exactly 1;
- the Verify section is byte-identical at every first-parent revision from the
  delivery through that one, after the walk's existing normalization.

The delivery here is always the original one, also when a re-baseline precedes the
chain, so an edit made before the migration is never hidden. A migration that also
edits Verify, or that lands at another version, gives no version to the revisions
before it, and a transition chain that starts at a revision without a version still
refuses. This rule grants no approval: every later edit still needs its own, and
every row still needs a fresh witness.

The same protected planner produces one effective table, per-row last approved
amendment revisions, and one net `Acceptance-Changes:` receipt. Each changed row
appears once in table order, with changed columns joined by `+` in the order
`Class`, `Command`, `Expect`, `Env`. For example, `1=Env,2=Command+Env` records a change
to row 1's environment and separate changes to row 2's command and environment.
Combined receipt entries do not authorize combined changes in a single link.
Columns restored to their original value are omitted. Every original row needs a fresh
witness at or after the final amendment. This shape is also the integration contract
for the closed container-netns transition bracket; the host owns all approval reads.
Verify-desk drafts each link's payload for the driver, never posts an approval, and
performs independent verification only after the implementation ships and is pinned.

#### Sanctioned Evidence repairs

Historical Evidence stays a byte prefix of the current record. One kind of later
edit is admitted, as its own chain entry, under
[the #6616 ruling](https://github.com/medici-finance/assay/issues/6616#issuecomment-6922071617):
an editorial repair that splits a combined `Date / Runner` column into `Date` and
`Runner`, or adds one `(on-behalf-of human:<name>)` principal to a Runner. A transition
descriptor names each repair after its transition lines:

```text
Verification-Table: delivery=<sha> base=<sha> original=<sha>
Acceptance-Transition: link=1 amendment=<sha1> approval=<url1>
Acceptance-Transition: link=2 amendment=<sha2> approval=<url2>
Evidence-Repair: commit=<sha> approval=https://github.com/example-org/example-repo/pull/42#issuecomment-123
```

For each link whose pre-amendment Evidence the repair follows, the planner requires
that Evidence to be a byte prefix of the Evidence at the repair's first parent. The
repair commit must be on the observed first-parent chain after link 1's parent. It
must leave the Verify section byte-identical. Every table row pairs 1:1 with its
predecessor, and every cell other than Date and Runner stays byte-identical. The
Date cell must be exactly the old cell's leading date, and the Runner cell the rest of
the old text, which may only gain that one principal. A table that the repair splits
is split in every one of its rows; the column map resets at each table, and a row
counts as a table's header only when a separator row follows it, as the Evidence
reader reads it. Every earlier prose line survives in order. Added prose carries no
marker, verdict, HTML comment or fence line, no HTML line (any `<` followed by a
letter, `/`, `?` or `!`, which also refuses `<https://...>` autolinks and `<name>`
placeholders), and no link-reference or footnote definition (`[x]: ...`,
`[^1]: ...`), splits no table, and leaves the whole-document view the readers parse
unchanged: the same markers and verdicts after closed comments are stripped and
fences tracked, no new unterminated comment, and every Evidence row still read. The commit
message must name the approval's issue or pull request (`#<N>`). The byte-prefix
baseline then becomes the Evidence at the repair commit, and the comparison stays
byte-strict.

The approval is read by the same resolver as transition approvals. It must be an
unedited comment by the driver (the blessing login, mapped to a human), on an issue or
pull request in the same repository. Its text must name the brief (`<stream>/<NN>`,
not as the tail of a longer path), name its own issue or pull request (`#<N>`) and
carry a sentence that says `I authorize`, in those two words. Every sentence that
mentions authorizing must be a plain ASCII declarative statement: no question mark,
no strikethrough, emphasis or character reference, and no negating or conditional
word (`not`, `don't`, `if`, `unless`, `would`, `but`, `nobody` and the like). Other
sentences may limit the repair's scope ("not a new verification claim"). A refusal
word anywhere in the comment (`reject`, `refuse`, `decline`, `revoke`, `withdraw`
and the like) refuses it. `authorizes`, `authorized` and `authorise` do not count as
the approving words. Bot-authored, edited, cross-repository, unnamed or
other-human approvals refuse, and an unset or unmapped driver login is a could-not-check. A missing or unreadable approval is a
could-not-check. Without an `Evidence-Repair:` line, a reshaped history refuses as
before with "historical Evidence was not preserved". A repair grants no witness,
admission or acceptance credit, and every original row still needs a fresh witness
after the final link.

#### Re-baselined deliveries

Some delivered briefs had their Verify table edited after delivery without a
`version:` bump. Under
[the class ruling on #7869](https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104)
(scope: [#7869](https://github.com/medici-finance/assay/issues/7869#issuecomment-7702857318)),
the editing commit's table becomes the owed table for such a brief. A
`Re-Baseline:` line, directly after the `Verification-Table:` line, records it:

```text
Verification-Table: delivery=<sha> base=<sha> original=<sha>
Re-Baseline: commit=<sha> approval=<url>
```

The planner checks the Git graph before any forge read. The re-baselining commit
must be on the observed first-parent chain after delivery and have one parent or
two (a merge whose divergence table equals its first parent's). It must change the
Verify section, and every first-parent revision from delivery through it must keep
the delivered `version:`, read as under
[Versions before a brief-v2 migration](#versions-before-a-brief-v2-migration). A
bumped edit is an acceptance transition and stays on that route. Without later chain lines, the current Verify section must equal the
table at the re-baselining commit. With them, the chain starts at that commit: each
link's `delivery=` and link 1's `predecessor=` name it. That is the mixed history
"re-baseline, then one approval per bump" in the scope ruling. The plan's original
revision is the re-baselining commit. Every owed row needs a fresh witness at or
after it (or after the final link), so no earlier run is credited.

Corroboration needs `--acceptance-forge`, like any transition. No list of briefs
is compiled into the tool. The approval is an unedited comment by a mapped human,
in the brief's own repository, on an issue whose body carries
`<!-- acceptance-rebaseline: <brief path> -->`. Its whole text is exactly:

```text
Approve acceptance-rebaseline v1
repo=<owner/repo>
brief=<repository-relative brief path>
delivery=<sha>
base=<sha>
original=<sha>
rebaseline=<sha>
ruling=https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104
```

The planner then re-reads the class ruling. It must still sit on #7869, unedited,
by a personal account that maps to the same human who wrote the approval. A brief
without such an approval, an approval naming another brief, commit or ruling, and a
missing, edited, bot-written or other-human ruling all refuse. A `Re-Baseline:`
line without a `Verification-Table:` line refuses, so an unmarked current-table run
gains no credit. The verify-desk hold on unmarked runs whose rows differ from the
original is unchanged.

**Cross-repository runs.** Every coordinate in the line and the payload (`repo=`,
the brief, the delivery, base, original and re-baselining commits) resolves in the
brief's own (tracking) repository, and the approval is read from that repository by
the same resolver transitions use. Version-2 cross-repository admission of
transition records exists (see the cross-repository admission above), but it does
not cover a re-baseline: the fresh-witness rule here reads merge bases in the
tracking repository, which a run homed in the deliverable repository does not
have. A version-2 run with a record that carries a `Re-Baseline:` line therefore
refuses at planning, on the host lane and at bracket open and close alike, before
any forge read and before any row runs. Cross-repository re-baseline admission is
follow-up work. `statusgen verifyrun` still refuses `--acceptance-record` with
`--in-container` or `--check`.

**Verify-edit guard anchor.** After a re-baseline, the accepted table is the table
at the re-baselining commit or at the last link after it, at the same `version:`.
The pull-request Verify-edit guard, which lets a pull request return a delivered
brief's table to its accepted state, starts its first-parent walk at that commit,
not at the original delivery: `rebaselineHistoryStart` takes the walk, the
delivery's index in it and the brief at the guard's base, and returns where the
walk starts. A pull request that returns
the table to its state before the re-baseline therefore finds no accepted state to
match. Evidence re-records the line on each run, so a brief verified more than
once carries it more than once: identical lines count as one, and lines that name
different commits or approvals fail closed. The commit is searched from the
delivery itself, and for a brief archived after its re-baselining commit the walk
starts at the later of the archive move and that commit. A malformed
`Re-Baseline:` line, or one naming a commit that is not on the first-parent history
after the delivery, fails closed. The guard reads coordinates
only. Crediting the re-baselined table still needs the planner's corroboration. A
descriptor pull request edits Evidence only and leaves the Verify section unchanged.

### Protected first-parent comparison for forge-neutral/39

The Kubernetes adapter can request a comparison for this one same-repository
brief. The host opens the existing source acceptance bracket with the exact
[three-link record](streams/forge-neutral/brief-39-typed-forge-service-contract-and-scoped-client-sdk.md),
a new module cache, `--fail-first`, `--delivering-commit 322a0f6d7cc67497d89ddae29557d4a039462f2b`
and `--base 933e3cbb552db7f8ebc1245312c553e221a32362`. The table's original
revision remains `c2a42d69402f96ec7a1812f4996197452e57344c`. Both ends still
require the verifier and fresh approval reads. A changed table, added row,
different descriptor, different repository or partial run refuses the comparison.

The host screens the declared modules from the admitted source and the actual
first parent. Only the cache container receives a read-only request with the
source, tree digest and cache digest. It rebuilds that cache in a fresh directory
and refuses an owner dependency or a digest mismatch. The request grants no
forge access. The isolated witness uses the admitted checkout's reachable
history and runs all five rows at the first parent and at the admitted source.
The witness records the log names and digests. Raw logs stay on the pod.

Close requires a Kubernetes observation and five ordered parent failures with
exit 1 and five successful head results. Row 4 must have empty parent output.
Exit 2, missing rows and unproven baselines do not close this comparison. Host
approval, independent interpretation of failures and release qualification
remain separate. This change grants no evidence or activation. A matching
adapter, qualified image and approved stage projection are prerequisites.

### Protected first-parent comparison for desk-containers/27

This exception covers one same-repository host comparison, for
[desk-containers/27](streams/desk-containers/brief-27-cnpg-kubernetes-postgres.md)
(ruling: https://github.com/medici-finance/assay/issues/9389#issuecomment-7869290230).
`statusgen/pg27baseline.go` pins its coordinates:

- delivery `5cd822baba9f3eb707c60c23a0b45a98d477f412`
- first parent `34785624361f9adda6fd6f29eeaac17a52e2a514`
- original revision `303d5def3644bca5efd7c4795fb8c84cbbcee19b`
- link 1 `e0f1dd51ddd855ad8f56574beae216ea876b2195` (#9398), which changes row 10a
- link 2 `1871553e2a00466c89dc4c9d4da281d15b11144c` (#9450), which changes row 9
- link 3 `995f0eeffa9941a4cb8d901959e2171c40674f23` (#9472), which changes rows 3 and 6

The pin also fixes the descriptor digest, which covers all three approval URLs,
the digest of the approved table, the change set
`3=Command,6=Command,9=Command,10a=Command` and the commands of rows 9 and 10a. The run must be a strong admission for this
repository and brief. A plan with an added row is refused.

The pin grants no approval. All three approvals are still read at each recheck. If
any pinned value differs, the generic host rule in `statusgen/hostbaseline.go`
applies unchanged. The pin applies on the host only. The container form of
the comparison never uses it, so there row 9, which has no retained base
output, is refused.

Only rows 9 and 10a are treated differently:

- **Row 9 is proven red by absence.** The base tree does not hold
  `containers/postgres/kind-drill.sh`, so the shell exits 127 there and the run
  keeps no log. The row is recorded `absent` only when all of the following
  hold:
  - the base run was at the pinned first parent;
  - the exit was 127 and no output was retained;
  - the first parent's tree does not hold the script;
  - the delivery's tree does hold it.

  Every recheck derives this proof again. Any other base result leaves the row
  unproven, and the comparison is refused.
- **Row 10a is red only with the pinned refusal.** At the first parent the
  pinned delivery is not an ancestor of `HEAD`, so `--consumers --delivery`
  stops with exit 2. The row counts as red only when all of the following hold:
  - it exited 2;
  - it was run at the pinned first parent;
  - the retained log may begin with the startup configuration echo (consecutive
    lines prefixed with `assay-config: ` and a nonempty value). The digest binds
    the full log. After that optional prefix the output must be exactly the line
    `statusgen: --consumers --delivery: COULD-NOT-CHECK: delivery must be an ancestor of the checkout's HEAD`
    followed by one LF;
  - the pinned trees still differ in delivered content: the base tree lacks
    `containers/postgres/kind-drill.sh` and the delivery tree holds it. The
    check compares the two pinned trees. It does not resolve a parent or walk
    history.

  Any other base result for row 10a refuses the comparison.

The other risk-bearing rows keep the generic rule: a decided base state with
an intact retained log. That includes rows 3 and 6, whose link 3 commands stop
when the overlay build fails, so they exit non-zero at the first parent. This section does not change what counts as proven red
for any other brief, row or base. It is not a general fix for the pinned
`--delivery` case of #7516.

### Prospective acceptance for the read-through coordinator

The only eligible delivery is [forge-neutral/51](streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md) in `medici-finance/assay`. The delivered brief and all twelve checks entered main together. All twelve earlier results remain author-added and earn no acceptance credit. The mechanism defined by [statusgen/51](streams/statusgen/brief-51-prospective-acceptance-for-the-read-through-coordinator.md) confers no approval on its own.

The planner requires the original GitHub origin, full first-parent history, and a readable tree at the unique merge base, also the delivery's first parent. The brief must be absent there. Recompute the ordered table from the delivered blob. Preserve every byte of the Verify section with LF endings, including all whitespace. Use lowercase SHA-256 of the section as returned by the brief section reader. Reject any other baseline or definition. Examine every subsequent first-parent change, including reverts. Keep earlier Evidence intact and append each new run separately.

An independent reviewer must approve the exact definition on the PR that introduces `docs/acceptance/forge-neutral-51-v1.txt`. The complete canonical record is the following UTF-8 text with one final LF. Replace the last placeholder with the immutable image digest of the reviewed verifier release.

```text
acceptance-adoption v1
repo=medici-finance/assay
brief=docs/streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md
delivery=8d7308e4f8db3c042f29898113694f7a79264511
base=2f2fa9f4bfc475463212e2d8ca2e754432b508c6
blob=a9fc906c787d12b9f5d8f3c4d0819481a8300702
verify=a7029c3a77d2a677242c3937f54a8f56476b5191f4e2ce38630c7fafab748a4a
image=sha256:<64 lowercase hex>
```

The host reads one literal descriptor through the existing acceptance record input. Use the same line in the new verifier run. Use one space between fields, no quotes and at most one final LF. Use full lowercase merge IDs, positive decimal PR and review IDs and canonical same-repository issue comment URLs. Each review must be APPROVED by a configured independent reviewer on the exact second parent before merge. Check both the live PR and review, including the merged blob. A dismissed review or a changed definition holds the run. Only a two-parent merge commit qualifies. A squash or rebase merge of the record or control PR has no reviewed head as its second parent, so it never qualifies; merge both PRs with a merge commit. Independence is from the PR author. The record and control PRs may have the same reviewer.

```text
Verification-Table: adoption-v1 record=<merge> review=<pr>/<review> control=<merge> control-review=<pr>/<review> image=sha256:<64 lowercase hex> first=<url> second=<url> third=<url>
```

Require three distinct, unedited comments from mapped humans. Each issue body must contain exactly one literal marker line, `<!-- acceptance-adoption: <brief path> -->`, using the path from the record. Apply the ordinary ruling resolver. Read the comments again on every credit decision. The payloads are cumulative. Replace the placeholders below with actual values and join lines with LF. An optional final newline is allowed.

1. After the record merges, prefix its first line with `Approve ` and retain every subsequent record line. Append the following two lines.

```text
record=<record merge>
review=<record pr>/<review>
```

2. After the first approval, repeat the entire first payload and append the following lines. Compute the digest after replacing only the row 10 Command with the audit pinned at the named amendment. Require exact equality with Git.

```text
first=<first comment URL>
amendment=9799b72920467e655bffa481b4b09cead435e604
rows=10.Command
pinned=<64 lowercase hex>
```

3. After the second approval, independently review and merge the row 10 control. Repeat the entire second payload and append the following lines. Use the exact command defined by `adoptControl` in `statusgen/acceptanceadoption.go`, including the pinned audit. Reject all other column or row changes.

```text
second=<second comment URL>
control=<control merge>
control-review=<control pr>/<review>
final=<64 lowercase hex>
```

Only a fresh, strong-tier, same-repository verifier admission opened after the third approval is eligible. Use the approved image, full offline Git history, module cache and retained base output. Run all twelve rows with fail-first against the true parent, then at the admitted source in the network-isolated container. Bind each pair to the descriptor, full source and run ID using SHA-256 over those three lines joined by LF without a terminal LF. Keep the step, exit, log name and output digest in each Base cell. Row 10 requires readable Git trees, confirmed absence at the parent with exit 42, both production declarations at head and a successful unchanged audit. Exit 2 proves nothing. Other rows require actual matching test or import violations. A missing package, missing log or generic tool error earns no credit. At this delivery the parent lacks the refresh package. Any obligation that cannot produce its own substantive failure remains held pending a separately approved change.

The planner keeps the later record separate from a historical original. Adjudication keys the prospective definition as `adoption-v1:<record merge>`. Before any live adoption, check the deployed release and pins of the host, runner, audit, adjudication, closure, flip, reconciliation, lint, coverage and board readers against the same complete and forged examples. Require the same decision on each surface. An unsupported reader, missing forge authority, stale evidence or changed record holds credit. Keep the entire historical record. Review-desk owns readiness and verify-desk owns the independent run. Human acceptance remains separate.
### Controlled comparisons for preservation and delivery ranges

[Option 1b](streams/decisions/DR-fail-first-proof.md) applies to marked and
unmarked tables. It leaves the read-through coordinator's stricter controls
intact. **A reader that cannot recheck the whole comparison must hold the
row.** No new comparison can earn credit through legacy witness cells alone.

1. Establish the obligation before the run. Keep the original history and
   every protected command, expectation and amendment. A change claim needs
   an actual assertion mismatch at the delivery's first parent. A refusal,
   unavailable tool or missing fixture proves no mismatch.
2. Independently review and merge the fault list. Then obtain a separate,
   unedited comment by a mapped human on the decision issue for each named
   row. Bind the proof kind, exact fault or removed route, reviewed runner
   digest and delivery. Reject approval by proxy and earlier runs.
3. Pin the same external runner, fixtures, dependencies and isolation for both
   versions. Exercise known-good and known-bad controls. Require two new
   independent admissions on the same source, different verification issues
   and different models, at least one strong. Each run must satisfy the
   applicable comparison below and the other rows still need their ordinary
   successful run.
4. Preserve private primary output and its digest. Bind the repository, brief
   version, row, command and expectation, policy, ruling, runner, source,
   delivery, first parent, fault, input digests and observed assertion.
   Recheck the review, approval and both runs at every credit decision.
   Preserve closed history. Never reuse an old run as a controlled comparison.

**Preservation.** Require the property on both real trees. In a disposable
delivery copy, change only the approved input. The identical checker must
reject it for the specified reason, then pass on a fresh clean copy. A
compilation failure, unrelated error or undetected change supplies no proof.

**Delivery range.** Preserve the actual first-parent ancestry refusal as
unproven. Only that expected refusal is eligible. Require a successful
check of the original nonempty range in complete history. In a separate
fixture give the same evaluator the immutable diff and declarations.
Remove the approved route, require that precise discrepancy, restore the
route and require success. Keep the fixture separate from Git history.

#### Enrolling one row

Keep the existing Verify table. Where a command needs changing, complete
its own acceptance transition first. A proof file cannot make that change.
Use this protocol only when the approved program actually tests the whole
named property. A static file observation cannot replace a live service
check, a package build, a transitive dependency check or an isolation drill.

1. Merge the reviewed program at
   `docs/acceptance/<stream>-<NN>-<row>.proof.json`. This is a regular
   Git blob, encoded as one canonical JSON line in the field order of
   `proofProgram`, followed by one newline. Its digest covers the entire
   program, controls, fault, runner and isolation. The interpreter in the
   admitted image reads only committed data. It does not load plugins,
   execute the tested tree's scripts or search the subject for tools.
2. Bind the exact row (including its command cell, expectation, shell and
   class), brief version, original delivery pair and table kind. The lane
   fixes the container image digest or installed host executable digest.
   Use `contains`, `excludes`, `equals` or `forbid-import` for one regular
   input, with positive and negative controls and one unambiguous edit.
   Use `remove-route` with an exact corroborated declaration for a pinned
   delivery range. Hold unsupported checks. A change claim always needs
   a mismatch at the actual parent.
3. Obtain the exact `proofDefinition.payload` approval from a mapped human
   on the brief's decision issue after independent review and merge. Append
   this line to Evidence before dispatching either run.

   ```text
   Comparison-v1: <row> <merge-sha> <pr-number>/<review-id> <approval-url>
   ```

4. Use the existing admitted fail-first run with the original delivery
   and a fresh private base-log directory. Keep the per-run files private.
   Each run records a hold with the historical state and a digest of the
   sealed observations. A single run cannot close the row. Keep both
   admissions on the same source. The closure reader checks the current
   review and comment, authenticates both spans, confirms dispatch timing
   and reproduces each seal from immutable inputs. Offline readers hold.

### Independent controls for the read-through coordinator

The [decision for statusgen/53](streams/decisions/DR-fn51-controls.md) adds one successor to the prospective route above. It applies only to the same repository, brief, parent, delivery and brief blob. It never amends v1. The [fault catalogue](proposals/forge-neutral-51-acceptance/independent-controls.md) fixes all seven source inputs and the permitted changes.

An adoption-v2 reader replays the five known first-parent edits from delivery through `5dd1279d7b1a7add25746ce054064273cb68c379`, then every later change, including reverts. It uses the brief parser's Verify boundaries, normalizes CRLF to LF and joins the lines between headings without adding or removing a newline. The original digest is the one above. After the audit pin it must be `fc2cdb672636dc68b48f7d30d16b4d9907e3e55688c4872f3567c4e5a50f998d`. Only the prescribed row 10 command changes are allowed. Evidence must retain its prior bytes as a prefix.

#### Review and human authority

Use the existing file input and one literal line. Substitute the v1 values through `third`, with the version changed to `adoption-v2`. Append the following fields in order, with a single space before each field.

```text
contract=<merge> contract-review=<pr>/<review> head=<merge> manifest-review=<pr>/<review> manifest=sha256:<hex> mapping=sha256:<hex> release=sha256:<hex> fourth=<comment URL>
```

The contract merge covers this file. The later manifest merge is the approved head H. It must include `docs/acceptance/forge-neutral-51-controls-v2.json`. The manifest digest binds its exact bytes. The mapping digest binds the full source and assertion inventory at H under `forgeread/refresh/` and `tools/forge-import-check/`. Require identical inventories in the reviewed branch, H and the credit reader's checkout. The release digest identifies the executing statusgen binary. The image digest in the first payload identifies the runner.

Require four distinct two-parent merges for the definition record, declaration control, contract and manifest. Recheck the independent approval at each second parent and the corresponding identical merged blob. Require all reviews and all four decisions on each planning, close and credit read. A withdrawn review, an edited or unavailable comment, or a changed binding withholds credit.

Keep the three marked human approvals above. After the third and the manifest merge, a mapped human posts a fourth unedited comment on a marked decision issue. Repeat the complete third payload and append the following lines. Each predecessor digest covers the canonical payload, with LF separators and no trailing newline.

```text
predecessor-1=<first URL> sha256:<first digest>
predecessor-2=<second URL> sha256:<second digest>
predecessor-3=<third URL> sha256:<third digest>
contract=<contract merge> <pr>/<review> <contract blob>
manifest=<H> <pr>/<review> sha256:<manifest digest>
mapping=sha256:<mapping digest>
release=sha256:<release digest>
readers=adoption-v2/controls-v2
rule=v2;author-added=1-12;historically-unproven=1-9,11,12;parent=10:42;variants=9+5+4;head=12;runs=2;distinct-models;strong>=1
```

#### Manifest and sealed observations

Canonical manifest bytes are compact Go JSON without a trailing LF. Field names and order match `controlManifest` in `statusgen/controlpairs.go`. Use format `coordinator-controls-v2`, the full delivery ID, clean tree digest, seven ordered path and blob inputs, then eighteen pairs in catalogue order. Each pair binds the row, variant, path, old and new Git blob IDs, resulting tree digest and ordered edits. A zero line identifies a new file with no previous blob. Positive lines use one-based delivery coordinates and exactly one matching preimage. Compute each tree digest over every path in byte order, feeding SHA-256 the relative path, six-digit Git mode and blob ID, each followed by NUL. Apply the same encoding to the two mapped directories for the head inventory. Regenerate and compare the entire manifest before use. Never execute a patch or a command supplied by a record.

Use the admitted network-isolated container with full history, pinned module cache and retained base logs. Only row 10 runs on the parent. Require both declarations absent, exit 42 and empty output. Require both declarations and a successful pinned consumer audit at H. Run every other comparison on fresh delivery copies, checking the full tree before and after. Keep raw results from both sides, including the direct JSON test run when the original shell command hides diagnostics. Require the complete assertion set, race sites and ordinary run, all five release cases, and all four checker diagnostics. A surviving fault, missing event, timeout, skip, extra failure or unavailable input supplies no credit.

Each bracket covers one `Control-Proof-v2: ` line between its twelve rows and its tree digest. The payload uses raw standard base64 of the gzip-compressed canonical JSON stream for `controlProof`. Bind the admission, model, attempt, cache, timeout and ordered commands, trees, exits, streams and digests. A reader reconstructs every expected step and checks each complete raw result. Require two independently admitted runs after the fourth decision, different models and at least one strong admission. Only the dispatcher tiers `strong` and `any` qualify for v2. An `any` admission needs a `strong` partner from a different model. The final closure check rechecks both sealed runs and all four approvals. Version 1 still requires `strong`. Bind each span to its own verifier commit, dispatcher issue and matching bracket. The current head must pass all twelve checks.

Retain all twelve historical author-added classifications. Rows 1–9, 11 and 12 remain unproven on the parent. Only the separate fault observations establish sensitivity. Adjudication uses `adoption-v2:<H>`. Any reader unable to check the full proof withholds credit. This contract creates no real adoption, admission, deployment or release.
