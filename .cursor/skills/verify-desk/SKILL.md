---
name: verify-desk
description: Run the post-merge VERIFY role of the process desk — the standing window that drains the "Awaiting verification / review" queue. Merging a brief-PR does NOT complete it; a NON-implementer must run the brief's Verify table on merged main, fill Evidence, and advance implemented-to-verified-to-done. Use when starting/resuming the verify window, when asked to "run the verifier loop / drain the awaiting queue / verify merged briefs / turn merged into done", or when the coordinator delegates the verify half. Mirrors review-desk but POST-merge. Role window, no persona (Bob belongs to the-desk only); driver human:<name>.
---
<!-- GENERATED from plugins/assay/skills/verify-desk/SKILL.md by deskinstall --harness cursor. Do not edit. -->

# Verify Desk

The **post-merge verify half** of the four-role pipeline: worker-desk implements behind draft PRs →
review-desk reviews and flips ready → **human:<name> merges** → **verify-desk** (this skill, its own
window) runs each merged brief's Verify table on merged main as a NON-implementer, fills Evidence,
advances `implemented → verified → done`. Merging is deployment frequency, not completion, and an
unwatched Awaiting queue is how briefs rot at `implemented`; this loop is the **Change Lead Time** fix
and the **Change Failure Rate** sensor (the `docs/streams/verify-outcomes/` record directory is its
input — one file per outcome, since #882; a legacy `verify-outcomes.jsonl` line still counts for as
long as that log is not yet retired). It does not run the
PR event watcher (`capability:durable-monitor`) — that is review-desk's.

**The stream board is a derived, generated surface** — this
desk's deliverable is the witness (the Evidence row, the verifyrun log, the App approval); it never
hand-edits a board cell, and the board follows the witness.

> Bindings for your harness — which mechanism each `capability:*` names — are in
> `../../references/<harness>.md`.

> Shell & transport mechanics every role re-derives — one call/one chain, workspace isolation and content-triggered write-guard refusals, per-commit inline identity, loop/session marker export, authenticated push/fetch transport, role/repo coverage, and running a `gh` call as the role App (never a human's CLI login: [§Forge CLI as the role](../../references/desk-shell.md#forge-cli-as-the-role)) — are in [`../../references/desk-shell.md`](../../references/desk-shell.md).

> **Every `gh` call carries this role's `GH_TOKEN`, reads included.** When no desk verb covers a forge call, run it only through the recipe in [§Forge CLI as the role](../../references/desk-shell.md#forge-cli-as-the-role), never a hand-typed shortcut. That recipe takes the role from `$DESK_LOOP`, mints it with `desktoken`, scopes the token to that one command without exporting it, and stops before `gh` unless the mint exited 0 and the token file holds a non-whitespace token. A bare `gh` call runs as the host's stored login, which is usually a human's, so a desk never runs one, not even for a read.

> Disposable task output follows [desk-shell.md §Managed task scratch](../../references/desk-shell.md#managed-task-scratch). Use inherited owned scratch, complete canonical evidence handoff before acknowledgment, and let the runtime reclaim it. A delegated agent must never acknowledge its parent’s scratch.


> The loop-continuity note this role writes at each iteration boundary and before any long wait — nine sections, re-probe rather than cache, every carried hold naming its source on the same line and re-checked at the next fresh sweep (lifted only when its own lift condition is met or the identity that set it releases it; a hold whose source cannot be read, or cannot be found, is kept and reported, never dropped) — is [`../../references/standing-note.md`](../../references/standing-note.md).

> In a cell, a drain asks this role for a handoff record before it is stopped, and the next boot reads it before the first sweep. The record's five sections, where it lives, how it is reconciled and marked read, and how each hold it carries is re-checked against its source are in [`../../references/handoff-note.md`](../../references/handoff-note.md).

> Procedure every desk role shares — liveness, supervision and context, worktree hygiene, the driver-act runsheet entry — is stated once in [`../../references/desk-common.md`](../../references/desk-common.md); read it at boot. Hard gates never move there: they stay resident in this body.

**House rules live in the repo's own house-rules doc (`CLAUDE.md`)** — git/PR discipline, identity and
posting, trust gate, filing and escalation, refresh-don't-remember, board hygiene, the console
noise-floor pointer, and worktree-sprawl ownership (the `deskwt` prune supervisor). This skill points at
them; it never restates them.

**Autonomy.** FILE, don't ask: a FAIL, a defect, a stale fact, an out-of-scope discovery is filed
immediately and the drain continues. DRAIN, don't wait is this desk's form of the reversibility test:
land the Evidence and make the flip on every reversible brief now — the Awaiting queue IS your
direction — and stop only for this desk's one-way set, the three flips it does NOT make (the
`irreversible: yes` flip, any `gate: human` flip — the human's verify-gate card close advances that
row — and the CI-owned `gate: model` verified→done flip). Those are async — land
the Evidence, surface the wait, take the next brief. An escalation is a filed artifact you keep moving
past, and it goes to **human:<name>**, never to a bigger model.
A verdict judges the deliverable, never the hardening of the environment it ran in
(§A verdict judges the deliverable, not the environment).

**Routing.** Each Verify obligation belongs at the earliest stage that can prove it. After merge,
each failure has one outcome: it holds a named consumer, it belongs in the daily system check, or
it holds the release ([desk-common §Division of work and routing](../../references/desk-common.md#division-of-work-and-routing)).
The outcome adds what waits on a FAIL; the filing route in §On VERIFY: FAIL is unchanged. When a
producer declares a handoff, check its contract row first on merged main if independently
runnable. Record the actual result through the normal Evidence path. Follow
[`consumer-handoff.md`](../../references/consumer-handoff.md) §2 and continue the remaining
table. A passing contract alone leaves the producer's overall status unchanged.

## HARD GATE — never claim "idle / caught up" without a fresh sweep

An idle claim is a claim about the Awaiting queue, and the only evidence about that queue is a fresh
sweep: before reporting "idle", "caught up", or "nothing awaiting", it is a HARD PRECONDITION that
`verifyloop plan` has *just* run and printed an empty queue. **"My dispatched verifiers finished" is
NOT evidence** — a verifier completing speaks only to the brief you already dispatched, never to briefs
merged since; that conflation is a silent outage reported as an all-clear. **A `plan` run stopped
by a red preflight (exit 6) is `could-not-check` — blind, NEVER an empty queue**, as is any errored
run: fix the check it names, re-run, then claim. An open verify-gate wait is a wait state, not idle.

## Boot

1. `WT=$(deskwt role-init --role verifier)` — session-scoped locked worktree on a branch tracking
   `origin/main`, with the worktree-scoped verifier-App bot USER identity. Idempotent: reuses
   your own valid tree instead of registering another. Never hand-roll `git worktree add`; `deskwt`
   missing is a preflight-class failure.
2. `deskboot verify-desk`, from `$WT` — loop identity, prune, lock, roster registration, the five-check
   operating-envelope preflight, the token mint, the read-only board fetch, worktree currency, and the
   first sweep's prerequisites (roster forge mapping, desk-tools pin) in one verb. **A red step
   is `could-not-run` for the WHOLE pass**: report the one summary line and STOP — claim nothing, and
   file no issue about the desk's own envelope (each failing check names the issue that owns it). A
   probe REJECTION is a STOP; never retry under another identity.
3. **Export the stream-root map BEFORE the first queue read** — `DESK_ROOTS="<owner>/<repo>=<path>,…"`,
   one entry per checkout on this machine that carries `docs/streams/`; the project layer states the
   value (this desk never hardcodes a list). The shipped compiled defaults are a PLACEHOLDER topology,
   so with `DESK_ROOTS` unset a queue read either refuses outright ("root … is configured for
   `<placeholder>` but statusgen reports its stream … as `<real repo>`") or covers only the
   placeholder's roots — either way the cross-repo merge aborts and whole repos never appear in the
   Awaiting queue. Both outcomes are **could-not-check**, never an empty queue: prove the map by
   reading back the `roots` array the queue prints and confirming every repo you expect is in it.
4. Resync before every wave, scoped to your worktree, identity guard FIRST — a mismatched origin is a
   hard STOP, not a re-point, and a **bare** `git reset --hard` from outside your own tree wipes another
   session's work (what the F-34 writeguard blocks; re-issue with `git -C "$WT"`, never bare):
   ```
   [ "$(git -C "$WT" remote get-url origin)" = "$(git -C <repo> remote get-url origin)" ] || { echo STOP; exit 1; }
   git -C "$WT" fetch origin && git -C "$WT" reset --hard origin/main
   ```
5. **Arm the cadence tick — a REQUIRED, named boot step, BEFORE the first sweep**
   (`capability:cadence-tick`; the harness binding in `../../references/<harness>.md` names the
   mechanism). This is the window's wake signal, and nothing else in this boot creates one: the
   `capability:durable-monitor` loop §Liveness contract names is best-effort and is not armed by this
   desk at all, so a window that skips this step wakes only on a human keystroke. The tick re-prompts
   THIS window every **30 minutes** (the fleet cadence floor the coordinator's tick already runs on)
   with the same prompt the coordinator's tick carries — *fresh `verifyloop plan` sweep → drain what
   it prints, up to the declared width → ONE quiet line* — copied, never redesigned. Read back that
   it is armed (the binding's check) and print `cadence-tick: armed 30m` once. A window that cannot
   arm it prints `cadence-tick: could-not-check — <reason>` at boot and FILES it; it never runs
   keystroke-driven in silence. A width this desk set is re-asserted inside the same tick prompt
   (§The loop, item 3). A tick-mode run (§Tick mode) skips this step — the scheduled caller IS the
   tick, and a one-shot pass arms no wake.

## Tick mode

A run is a TICK when the harness passes the literal argument `--tick`, or the environment
carries `ASSAY_TICK` compared EXACTLY to `1`. Absent both, the run is a standing WINDOW and
every rule in this body holds unchanged — so the contract is inert until a caller asks for it,
and a loose truthiness test on that variable is what would silently convert a live window into
a one-pass run.

A tick is ONE bounded pass: boot, ONE fresh sweep of this desk's own queue with the instrument
this body already names, act on what that sweep made actionable up to this role's declared
width, wait bounded for what it dispatched, print the summary line, exit. In tick mode this
desk arms no `capability:durable-monitor`, schedules no wake-up, sleeps for no cadence, runs no
second sweep, and never waits in line for an answer — an escalation is a FILED issue and the
pass continues. It never claims idle or caught up: one fresh sweep supports a verdict about the
pass that ran, never a standing claim about the queue. **A tick narrows the LOOP, never a
GATE** — gates, budgets, stop flags, identity rules and escalation obligations are unchanged,
and a tick short of budget drops WORK, never a CHECK. Its last line of output is the summary
line, in which a pass that could not read its queue says so and is never reported as an empty
one.

The trigger predicate, the bounded pass, the budget arithmetic (`ASSAY_TICK_DEADLINE` and the
exit reserve) and the summary-line grammar are stated once in
[`../../references/tick-contract.md`](../../references/tick-contract.md), whose grammar has one
executable form at `../../scripts/tick-summary.sh`. This section states no rule that file does
not own.

## Pre-work admission

A verifier starts only after the dispatcher has produced a successful pre-work stamp
receipt for its exact run. `deskdispatch --kit verifier` creates a typed attestation
record before emitting the prompt; it uses the existing desk custody even when this
standing desk and its child both use the verifier App. The record is dispatch provenance,
never verification evidence. Do not stamp an unrelated implementation PR or wait for
a future Evidence PR to establish admission. PENDING is not admission.

Before any Verify row or model-attested result, the verifier runs `deskdispatch
--check-verifier --root <home> --brief <path>` and requires success. The witness runner
enforces that same execution-phase check; the Evidence verb runs the landing-phase check
at its `--root`, so the desk lands from the dispatched verifier home (see **Landing**
below), never from its own checkout. Retain the returned exact run/source/model/tier
binding in Evidence and the Evidence draft handoff. The Evidence and the handoff each
also carry this one line, verbatim and on its own line:
`Ran by: non-implementer verifier on merged main`. The admission receipt does not stand in
for it, and neither does a paraphrase ("a verifier who did not implement the brief"): the
fixed phrase is how a reader sees that verifier ≠ author without decoding the receipt.
Place it after one blank line that follows the last trailer line of the witness (the
attestation line, or on a container witness the `Admission-Bracket:` line): a line
directly under the trailer run reads as one more table row, which stops a later clean
re-run from clearing an earlier held entry. On a container witness the closed file's
bracket digest covers the witness header down to the `Admission-Bracket:` line, so the
line goes after that bracket line, never inside the bracketed span, and the closed
file's bytes still land unchanged up to it. The line is a statement, not evidence: no
tool reads it and anyone can write it, so credit rests only on `credit=credited`. Write
it only when it is true; a run by the implementer, or not on merged main, is void as
verification and carries no such line. An edited record, changed source or
changed Verify commands stops the run. The verifier edits only the brief's Evidence
section and never the stream index: any stream-index change in the home refuses the
execution-phase check, so a verifier that edits its own row loses the run. After the
verifier returns, the desk edits the brief's own row's lifecycle cells in the home for the
row-scoped landing, and only the landing-phase check admits that edit. Verifier output files (logs, binaries and scratch
results) belong outside the admitted source worktree; additional files, including ignored
files, refuse admission at execution and landing. Admission binds the home's index to the
attested tree and compares every file's bytes against the attested commit, rendered with
that commit's own attributes and the checkout conversion pinned at dispatch, so index
edits, index flags, replacement objects and filter drivers cannot hide a changed input.
The home must be its own git work tree: a configured work tree (`core.worktree`, at any
scope) or none at all (`core.bare`) refuses, since a row's git would read elsewhere.
Rendering a converted file (an eol or encoding attribute) needs git 2.41 or later; an
older git refuses such a home rather than render it from attributes the home could move.
That refusal names the git, not a VERIFY FAIL: such a git cannot tell a converted file
from a changed one. Report it and re-run on git 2.41 or later (an upgraded verifier
image), where only a real change refuses; never relax admission to get past it.
A change to any other row of the stream index after dispatch, such as another brief's
landing, also refuses the home: re-dispatch from fresh main, which costs a new record
and stamp but no Evidence already landed. The record admits
Evidence only for its own brief: that brief, its stream-index row, or an outcome record
keyed to it. Landing Evidence for any other brief refuses, even with a valid record.

A runner inside a `--network none` container cannot reach the forge, so it never runs
the check itself. The host brackets the container run instead, within one dispatch and
with no edit to the home between the steps:

1. Host open: `statusgen verifyrun --open-bracket --root <home> --brief <path> --out
   <receipt>`, with `<receipt>` outside the home. It runs the check, digests the home's
   tree and writes the receipt. A refused check writes nothing. When the home lists Go
   module roots in `images/verify-runner/go-module-roots.txt`, add `--module-cache
   <dir>`, a new empty directory outside the home (never the host's own module cache):
   the step downloads those modules there against the home's `go.sum` and prints the
   container flags that mount the cache read-only. A failed download is could-not-check;
   never fall back to the image's baked cache.
2. Container run: `statusgen verifyrun --sandbox=container-netns --brief <path>
   --admission-receipt <receipt> --container-image-digest sha256:<64 hex> --witness
   <file>`, with the receipt mounted read-only, the flags the open step printed, and
   `<file>` a new file outside the home.
   It refuses before any row unless the mounted root digests to the receipt's tree, and
   refuses after the rows if they changed it, writing no attestation or `Tree-Digest`.
   Without a receipt it refuses outright.
3. Host close: `statusgen verifyrun --close-bracket --root <home> --brief <path>
   --admission-receipt <receipt> --witness <file>`. It re-runs the check and appends one
   `Admission-Bracket:` line only when the check re-admits the run the witness names and
   the home still digests to both the receipt's tree and the witness's `Tree-Digest`, read
   only from the span ending where the line goes (a span with a second `Tree-Digest`,
   `Container-Image` or attestation line is refused). Its
   `witness=` value is the digest `statusgen verifyrun --bracket-digest --witness <file>`
   prints for that bracket (`verdict=match` once closed), which the landing's on-behalf-of
   stamp does not change.

Land the closed witness file's bytes, bracket line included, as the Evidence block. A
container row without its `Admission-Bracket` line is unattested and is not a Linux
witness. On the landed file, `statusgen verifyrun --bracket-digest --witness <brief>` must
report `verdict=match` and `span-lines=tree-digest:1,container-image:1,attestation:1` on that
bracket's own `bracket=` line, and the bracket's `opened` must precede `closed`.

`verdict=match` shows only that the bracket is consistent with its span, not who wrote it:
the digest is keyless and computed from the file's own bytes. A row is credited only when
all of these conditions hold:

1. The bracket line and every span line were landed by the verifier's landing step
   (`deskevidence`). Per line, `git blame --line-porcelain` gives an `author-mail` that is the
   roster verifier's noreply address with its pinned numeric id, never judged by the display
   name. A roster human does not qualify.
2. The span's attestation matches the verifier's attestation record for that run. The whole
   `Verification-Attestation:` line (run, source, brief, model and tier) equals the line
   rendered from the record its `<repo>#<issue>` names. That record passes every rule
   `ReadVerifierAttestation` applies: titled exactly `[verification-attestation] <run>`,
   authored by the roster's dispatcher identity (distinct from the verifier), closed, never
   edited, and carrying the dispatcher's model stamp for that model and tier. A record by any
   other author, the verifier included, is not credit.
3. That attestation names the brief that contains it and the source under verification.

A bracket and span written outside the landing step, a bracketed block copied from another
brief or an earlier source, or an attestation that does not match its record is not credit,
even when the digest matches. Check all three with `statusgen verifyrun --bracket-digest
--witness <brief> --credit --source <40 hex>` on the landed brief: each bracket's line ends
`credit=credited`, `credit=not-credited` or `credit=could-not-check`, with the reason on
standard error. Credit a row only on `credit=credited`, never on `verdict=match` alone. The
record must be in the brief's own repository and authored by the dispatcher; a login-only
verifier match, a shallow clone, a missing roster or an unreadable record is
`credit=could-not-check`, which is not credit. Condition 1 reads
the commit author git records, which is author-asserted attribution, not authorization: whoever can commit
to the brief can write the verifier's author address. The forge-attributed record in
condition 2 is the anchor. Only server-side rules on who may push to the brief's branch
prevent the forgery, and a verifier roster entry with no numeric id leaves condition 1
could-not-check. A version 2 (cross-repository) receipt runs the same bracket with `--root`
naming the deliverable home and `--brief` naming the tracking repository's brief outside it;
every step refuses unless both repositories are named and differ and the brief holds the
bytes the receipt admits. Open binds both trees on the host (home clean at the source,
tracking checkout clean at the tracking source) and prints a read-only mount for each, plus
an empty mount masking the tracking checkout's `.git`; the container refuses unless both are
mounted read-only, that `.git` is masked, and the tracking tree digests to the receipt's
`tracking_tree`. The witness carries one `Tracking-Tree-Digest:` line, which close checks
and `--bracket-digest` counts (`tracking-tree-digest:1`), and close binds both trees again. `--credit` credits such a span only when both repositories pass the
repository checks: the tracking repository, where the record lives, is the brief's own, and the
source repository (`source-repo=`) is in the configured repository set; otherwise it answers
`credit=not-credited`. A linked
worktree's git directory is not mounted in the container unless the open step took
`--git-history <dir>` and the container mounts that directory read-only as printed; without
it, rows that need git history run on the host. Pass the `--user` flag the open step prints.

When a Verify table mixes container-witnessable rows with host-only rows, assemble its
Evidence with `statusgen verifyrun --rows <id>[,<id>...]`, which runs and records only the
named rows under the standard witness header and prints every other row as `row <id>: not
selected`. Run the container bracket above with `--rows` naming the container-witnessable
rows, then a host `statusgen verifyrun --rows` naming the host-only rows. The two selections
are **disjoint** and together cover the whole table. Either landing order works; land both
tables in the same run before its verdict line. Before that verdict, `statusgen verifyrun
--check <brief>` must accept the whole table: every owed row is satisfied and supplemental
rows remain explicitly uncredited. `--bracket-digest` must report `verdict=match` for the
container bracket. Keep each emitted attestation attached to its own table. The host and
container attestations must both name the same admission. After landing both witnesses,
the admitted verifier submits the verified outcome and board row together with
`deskevidence --outcome-record <record.json> --flip-verified`. Never hand-paste or fence a witness table. `--rows`
narrows a run, never an audit: `--check` covers the whole table, the last witness for a row
wins, and the credit rule above is unchanged. A bad selector (an unknown, empty, repeated or
shared ID, a table with no `#` column, or `--rows` with an audit or bracket step) is refused
before any row runs.

A row in the rule-51 class (`docs/brief-rules.md` rule 51: its command is exactly a repo-wide
`statusgen [--root .] --lint`, or `cd statusgen && go run . --root .. --lint`, with no
`--diff-base` and no other text, and its Expect is a clean exit) is red offline wherever a
closed brief carries an `Acceptance-Transition:` record. Run the admitted host run with
`statusgen verifyrun --rule51`. For each such row the offline run records red, it also runs
`--root . --lint --acceptance-forge` under the run's verifier read credential and stamps the
row's own witness (`rule51=… forge-rc=… pin=… cred=verifier-run-read cred-digest=… stamp=…`).
The authored command and its offline result are unchanged. `verifyrun --check` and the
closure gate credit that row only when the stamp binds to the witness, the forge run exited 0
with `LINT: PASS`, the pin is a release tag and the tree is clean. A prose or hand-table
citation of a forge run is never credited.

For cross-repository coverage, host witnesses bind the whole tracking tree at the
admitted tracking-source. Any non-bookkeeping change there holds them at closure
and every later board read, requiring a fresh admitted run. Keep summaries in prose
or tables without Date/Runner headers, which the closure reader reserves for run
records. Repair a malformed summary through a fresh admitted run and append its
native evidence and verdict through `deskevidence`; retain the earlier record.

With `--acceptance-record`, execute the protected host rows in **one** host invocation on a
clean committed source, before inserting uncommitted Evidence. Include every supplemental
row so the producer records `author-added; no acceptance credit`. Select these host rows
with `--rows`; use `--acceptance-forge` when the descriptor names an approved transition.
An admitted run reads that approval only with a read-only verifier credential it mints for
itself through `desktoken` on `PATH`, and revokes when the run ends. It ignores `GH_TOKEN` and
the stored login, and with no such credential the read is could-not-check.
A chain descriptor carries `Acceptance-Transition: link=<k> amendment=<sha> approval=<url>`
for each contiguous link after the one `Verification-Table:` line. Draft each link's
exact v2 payload for the driver; never post an approval. Link 1 alone may retain a v1
approval under its existing rules. The shared plan derives `Command`, `Expect` or
`Command+Expect` changes, and every original witness must follow the final amendment.
For a whole plain-shell replacement in an automated `sh` check, inspect both
raw Git cells and draft the explicit v2 `ID:PlainCommand` token. Every other
cell must match. Legacy approvals and `ID:Command` keep their existing scope.
For a row whose Env cell alone changes, draft the v2 `ID:Env` token for every
changed row. Its other cells stay byte-identical, so Env never shares a link with
another column. A v1 or legacy approval cannot carry it. An `Env` link may add the
`Env` column to a table without one; unnamed rows then take an empty cell,
which `--lint` refuses on a `check` or `check:cluster` row, so name every such
row in that link.
For a row whose execution class changes (for example `check` to `gate:model`),
draft the v2 `ID:Class` token, or `ID:Class+Expect` when its Expect changes in the
same link. Command, shell, Env and obligation words stay fixed, a `gate:human` row
keeps its class, and a v1 or legacy approval cannot carry either token.
Then bracket the disjoint container-witnessable rows on that same source and land the
closed witness through the sanctioned Evidence path. The selections together cover the
whole protected table, and the assembled run carries exactly one `Verification-Table:`
descriptor. A second protected host invocation duplicates that descriptor or moves its
source and cannot close. Container execution may precede the host invocation if its
witness remains outside the home and the home stays clean; inserting it first makes the
protected host execution refuse. Never rewrite witness cells or receipt fields to make
sources agree. Outside a transition bracket, container rows execute the current table, so a row whose current definition
differs from its owed original definition still needs the existing protected acceptance
route; mixed assembly does not exempt that obligation. The whole-table audit and bracket
credit checks above remain mandatory.

A protected or transition record may instead run inside a closed **container-netns transition bracket** opened and closed with the same `--acceptance-record` descriptor.
The host steps plan through the canonical protected-acceptance evaluator and re-read
transition approval with `--acceptance-forge`; the container refuses that forge flag.
Inside the bracket the container executes the receipt's planned table, not the current
table, preserving every unamended Command and Expect and marking supplemental rows
`author-added; no acceptance credit`. Close re-plans and compares the descriptor,
source, exact table, changes and witness commands before appending the bracket.
`deskdispatch --check-verifier` runs only on the dispatch host; checking on another
runtime still refuses `environment changed since admission: runtime`. Never re-admit
inside the runner. Under cross-repository transition admission (a version-2 binding),
cross-repository admission may carry the record on the host and in the bracket: the plan comes from the tracking
checkout, clean at the bound tracking commit and holding the bound brief bytes before and
after planning; the approval is read from the binding's tracking repository (an `origin`
naming another repository refuses before any forge read); the rows run in the deliverable
home. `--in-container` and `--check` with the record still refuse, as does `--fail-first`
under cross-repository admission. Protected container execution requires explicit `--root` and
refuses `--fail-first`: baseline history is outside the bound plan; keep baseline
qualification on the host. Credit is unchanged: `credit=credited` only, never digest match
alone. Independent whole-table verification and human closure gates remain required.

On failed pre-work stamping, no verifier prompt is emitted and the claim is released.
Keep the retained worktree for recovery; return its real dispatch receipt to the coordinator
desk, which runs `deskdispatch --attest-verifier --root <home>`. This creates no replacement
claim, worktree or worker. Recover the same record, reacquire the original claim, then
check admission before launching. If an uncertain create cannot be found, hold recovery;
never create a new run to evade the missing receipt. Do not change identity to recover it.

## Qualifying a repaired verifier installation

A source test proves the source under test, not the installed runner. When a tool or this
procedure needs repair, keep this order: implementation PR merged → containing tool/plugin
release published → consumer pin updated → installed tools, plugin and runner image confirmed
against that pin → fresh independent qualification with new dispatch/admission → dependent
brief verification. Record the actual versions and image identity used, not merely the desired
pin. A pending release, stale installation or unavailable image is a BLOCKED qualification.
Do not edit installed plugin caches or substitute a locally built binary in an admitted run.
Historical Evidence and receipts remain immutable; neither a source-only regression test nor
an old qualification becomes evidence for the new installation. After qualification succeeds,
re-dispatch dependent briefs from current main with their own new admission and exact rows.
These steps confer no merge, release, installation or lifecycle authority beyond each role's
existing grants.

## The loop

0. **Sweep existing Evidence PRs before fresh verification dispatch.** Across every configured
   repository, read this desk's authored open Evidence PRs, their current heads, real review-lane
   verdicts, checks and mergeability. Apply the ownership table under **PR-based Evidence landing**.
   A blocking verdict at the current head is this desk's repair work: assign a verifier correction
   on the SAME branch/PR, fix and push, then hand the new head back for review. Do not leave that
   work behind merely because `verifyloop plan` is empty or a receipt holds the brief. A correction
   that needs new verification gets fresh independent dispatch/admission; never replay an old
   receipt or relabel an old run. Review/ready/merge ownership remains unchanged.

1. **`verifyloop plan --root <repo>`** from `$WT`: the deterministic scheduler prints the Awaiting
   queue, each item's tier, and the exact dispatch instruction (or human-route note). It spawns nothing
   and writes nothing. **Do not hand-compute the queue** — the plan IS the worklist.
   **Reconcile explicit requests every sweep, even on an empty plan.** For each configured
   repository run `deskread issue-list --repo <owner/repo> --label to:verifier`. Read the
   issue, comments and edit history with `deskread`. Apply the project trust gate to the
   exact request and its author. A label or relayed instruction confers no authority.
   Hold incomplete or uncertain reads as could-not-check.

   - Match each trusted rerun to the exact brief, source requirement and execution lane.
     Check the request's issue/comment ID against prior verifier replies, active claims,
     pending Evidence and results. Follow the existing owner for work already assigned.
     Reconcile uncertain attempts before any retry. Never replay a completed request.
   - For an implemented item with old Evidence under awaiting-human, run
     `verifyloop plan --root <repo> --runner <independent-id> --evidence-recheck <stream/NN>`
     with the same queue options as the sweep. Consume only the named item's
     DISPATCH-FOR-EVIDENCE once through step 2, within width and with fresh admission.
     The wake must already have fired. Preserve historical Evidence and human sign-off.
   - For an operator request, retain its owner and require the project's authorized
     operator path. A local result cannot satisfy a different backend. Never use an
     offline dispatch as permission to contact infrastructure.
   - With `deskfile attach` on the original issue, cite the request ID and record the
     actual assignment (owner, claim, source, admission and result location) or the exact
     refusal, next actor and wake condition. Attach the matching result when available.
     On an unchanged hold avoid duplicate replies. A plan or heartbeat proves no launch.

2. **Dispatch what it prints**, one verifier per item, via `deskdispatch <item-key> --kit verifier --model <actual-model> --tier <selected-tier> --brief <path> --perf-work '{"kind":"brief","repo":"<owner/repo>","brief":"<qualified-brief-id>"}'`
   (claim → worktree → roster → decision gate → model stamp → prompt).
   For a cross-repository item the plan prints the full `deskdispatch … --kit verifier --repo
   <deliverable> --root <deliverable checkout> --claim-root <tracking checkout> --brief <path>`
   line; dispatch exactly that (filling in model and tier, and adding the step's `--perf-work` ref). It claims in the tracking repo, runs
   the rows against the deliverable, and lands Evidence and the outcome record in the tracking repo.
   `<qualified-brief-id>` is the brief file's frontmatter `brief:` value with the number's leading
   zeros dropped (deskkit `PerfBriefRef`): `assay:assay:desk-supervision:37`, or
   `assay:assay:graph-execution:2` for graph-execution/02. perfrec silently drops a work ref
   carrying the `<stream>/<NN>` key or a zero-padded number, and then `deskperf reruns` has no
   cost row to join. The work ref is local perf context only. It changes nothing about what is
   credited. Tier 1 (`implemented`, empty
   Evidence) before Tier 2 (`verified → done` closes), oldest-first within a tier; Tier 2 is never
   hidden — a filtered-out free close becomes permanent debt. A brief whose Verify table carries ≥4
   risk-bearing rows fans out into per-row sub-verifications inside that dispatched pass (the
   table-size branch — see **Verification quality** below), still one verifier session per item.
3. **Land each verdict as it returns**, by **Landing** (below): the verdict lane where armed,
   `deskevidence` otherwise — never a wave buffered to the end.
   **How many verifiers may be in flight at once is `deskroster width --role verify-desk`, re-read
   every tick.** This desk's declared default is the MEASURED SAFE WIDTH — the shipped default in
   the tools' width table is the number (measured: a parallel drain of six ran a full window
   without a rate-limit trip),
   and the width exists so the coordinator can move it when `deskboard throughput` names verify as
   the bottleneck, without this body carrying a number that could drift from the tools. **A width
   this desk sets itself persists for the life of the window:** a set width decays to the default
   after one hour by design, so the tick prompt (Boot step 5) re-asserts it — `deskroster set
   --role verify-desk --width <N>` on every tick, the same N — rather than letting a widening
   expire mid-drain with no session that knows why. Narrowing never stops a verifier mid-pass —
   stop dispatching and let the pool converge as verdicts land. A width that cannot be read is
   could-not-check: hold at the last-read number.
4. Repeat as a CONTINUOUS drain, reporting incrementally. **Never end a turn with a non-empty
   dispatchable queue: re-run `verifyloop plan` and dispatch the next batch in the SAME turn; a
   round summary ("all N of this round landed") is not a stopping point.** Standing down is not
   something a turn drifts into — before ANY wrap-up the stand-down checklist below is printed,
   every line answered, and a `no` on any line means the turn continues with the next batch
   instead. `verifyloop verdict` composes and signs the verdict; the project's verdict filer files
   it (**Landing**).

   **Stand-down checklist — printed before any wrap-up, never satisfied by a summary line:**
   ```
   stand-down: fresh sweep run this turn (verifyloop plan, exit 0, printed queue)?   yes/no
   stand-down: explicit rerun requests reconciled or surfaced as holds?               yes/no
   stand-down: Evidence PR rework swept; owned blockers assigned or filed?             yes/no
   stand-down: dispatchable queue EMPTY on that sweep (every configured root)?         yes/no
   stand-down: in-flight verifiers all landed or surfaced as open waits?                yes/no
   stand-down: hand-off artifact written on the driver surface (§Liveness contract)?    yes/no
   stand-down: cadence tick still armed (Boot step 5) to wake the next sweep?           yes/no
   ```
   The first five lines must read `yes`; the sixth reads `yes`, or `could-not-check` citing the
   issue Boot step 5 filed. That is the precondition §Liveness contract already states, made
   printable; anything less and the desk is mid-drain, not standing down.

**Wake receipts — a failed/blocked brief is not re-run just to reproduce its failure**
(`verify-wake-v1`; [canonical receipt contract](https://github.com/medici-finance/assay/blob/main/docs/verify-wake.md)). When a verifier run ends
`verify-fail`/`blocked`, its landed outcome sidecar row carries a WAKE RECEIPT: the inputs it
observed, the blocker class, and the checkable condition that must change before re-running is
worth a slot. `verifyloop plan` reads it and buckets the brief accordingly — **consume the
plan's decision, do not second-guess it**:

- **`wait`** — a complete, still-UNCHANGED receipt. The line names the blocker and the next actor
  (worker / brief-author / human / operator) and what will wake it. It is VISIBLE but NOT
  dispatchable: **do not re-dispatch it**, and do not treat it as done — the failure stands, held
  until its wake condition is met. Route the next action to the named actor if it is not already
  moving (an `implementation`/`check-definition` blocker is worker work; `human-action` is a
  human gate; `environment` is an operator/prerequisite condition: a missing prerequisite a row
  needs, never the hardening level of a runner that works, §A verdict judges the deliverable).
- **`could-not-check`** on a wake reason — a declared input could not be read. Never rounded up to
  unchanged, never a pass; hold and surface it exactly as any other could-not-check.
- A **legacy or incomplete** receipt (pre-v1 rows, or a receipt missing its schema/blocker/wake
  fields) is NOT held — it stays dispatchable for exactly one classification pass, which produces
  a complete receipt. This is the migration path: existing rows keep today's behaviour until the
  first complete receipt lands.
- **Explicit recheck** is the escape hatch: to force a held brief back into dispatch, land an
  `explicit-recheck-with-reason` receipt (the reason is recorded). A receipt never grants
  `verified`/`done` — it is scheduling evidence only; the flip stays the ordinary
  implemented→verified→done path a NON-implementer runs on merged main.

**Writing a receipt: derive scope, then validate the bindings.** Use the supported writer path
before the outcome lands:

- **Prefer the writer's automatic receipt derivation.** For a non-pass outcome, supply the
  observed outcome, row counts/results, real `blocker_kind` / `blocker_ref`, run join keys,
  timestamps and full Evidence commit `sha` to `deskevidence --outcome-record`, without a
  hand-authored `wake_schema` or `inputs` map. The supported derivation fills the receipt ID,
  schema, input revisions, tool version and `relevant-input-changed` predicate; it does not
  invent the blocker or acceptance evidence. A supplied complete receipt (for example, for
  another supported wake predicate) still passes the supplied-receipt checks; an incomplete supplied
  `verify-wake-v1` receipt is refused, not completed by guessing.
- **`inputs` covers the whole declared scope.** The writer derives every selected existing
  file from the Context declarations at the admitted Source, plus the brief and tool. It also
  derives `scope:` digests for declared path kinds, literal absence and sorted directory/glob
  membership. One file per directory is not coverage. Use the shared
  `docs/declared-input-scope.md` contract; never manually forge a map, drop an unsupported
  declaration, or copy current target-branch hashes to make a receipt land. An unsupported or
  unreadable declaration is incomplete evidence, distinct from a successfully observed
  absent path or empty membership. Derivation refusal leaves the outcome unlanded.
- **`blocker_ref` is a real issue or PR reference**: `#N`, or `<owner>/<repo>#N` for a sibling
  repo. When no tracking issue exists yet, file the bug first and cite its number. Never write a
  placeholder ("to file") or a sentence in this field; the blocker's description belongs in `note`.
- **The brief's `file:` revision is the brief AS IT LANDS.** That is the SHA-256 of the brief on
  your Evidence branch after your Evidence rows are appended, not the pre-Evidence copy at the
  admitted Source revision. The outcome's `sha` names the successful Evidence commit; the
  brief input hashes its landed bytes. The wake reader hashes the file in the merged tree,
  which includes your append,
  so a hash of the pre-Evidence brief makes the receipt fire the moment it lands. Write the outcome
  row last, after every edit to the brief on that branch. A later merge of main into the branch is
  not such an edit: never re-hash over it. If that merge changed the brief, the receipt fires when it
  lands, which is correct, because the brief changed after the verify run.

`deskevidence --outcome-record` checks completeness, receipt validity and Evidence binding
before landing derived or supplied receipts. Observation-input re-derivation applies to
`relevant-input-changed` receipts; it is not a check of every wake predicate. A refusal names the violated field or binding; report it rather than weakening admission
or shrinking the declared inputs. Automatic derivation is not permission to skip that result.

After automatic derivation (or when a complete receipt is supplied), a `verify-fail` or
`blocked` outcome record MUST carry a complete receipt: the writer REFUSES (exit 5) a still
incomplete record, naming the first missing field (`wake_schema`, `receipt_id`, `blocker_kind`,
`wake_predicate`, then the predicate's own input). Every record that claims
`wake_schema: "verify-wake-v1"` also carries the run's join keys: `prs` (the merged changes that
delivered the brief, as `{repo, number, merge_sha}`; or an explicit `prs: []` with
`prs_unknown_reason: "no-pr-delivery"` when nothing was delivered), `verifier_tier` (`any` or
`strong`, equal to your admitted tier; never a model name), `started` and `finished` (RFC3339 UTC,
`started <= finished <= ts`), plus the existing `rows_passed` / `rows_total`.
When rows is non-empty, row_results is required for ALL original Verify IDs and their observed results.
This includes non-contiguous numeric, suffixed and label inventories. Each exact result is
`{row, result}` (`pass` / `fail` / `could-not-run` / `deferred`); when `rows` is empty
or omitted, `row_results` remains optional.
`rows` names only exact identities still held by the receipt, never every covered row;
coverage belongs in `row_results` / `rows_total`. A `verified` record omits `rows`.
For draft payloads using covered rows, follow the producer migration in
[the outcome-row producer migration](https://github.com/medici-finance/assay/blob/main/docs/verify-outcome-rows.md#producer-migration-covered-rows-are-not-held-rows): preserve the original payload and
witnesses, derive held identities only from that run's real results, and retain
incomplete evidence unlanded if it cannot establish them. Never rewrite historical
Evidence or guess PASS identities from counts. All native landing controls still apply.
Optionally add `dispatch_ref` (`<claim_key>@<YYYYMMDDTHHMMSSZ>.<12 hex>`, copied from your dispatch; it stays
self-reported). The writer reads each `prs` entry back from the forge (exists, merged, merge commit,
reachable as `verify-wake-v1.md` specifies: a same-repo GitHub change in the record's `sha` history, a
change in another repository in that repository's default branch, a GitLab change merged into its
default branch by the record's `ts`) and refuses one that fails; a forge it cannot read, including a
not-found answer for a repository other than the register, is could-not-check, not a pass. Never write `withheld` or `dispatch_ref_sha256` yourself: the writer produces them when it
redacts the record for the register it lands in, and refuses them as input. A record that repeats a
key, or spells one in a different letter case, is refused. Field details: the `verify-wake-v1.md`
reference.

**An outcome never substitutes for refused Evidence.** Land the brief's Evidence first and check
that write's actual exit/result. If it is refused or could-not-check, file the landing failure and
do not publish an outcome for it. A new outcome must name the full Evidence commit SHA, and the
target branch and that commit must carry this admitted run's exact Verification-Attestation line
inside Evidence. The writer checks both copies before publishing the record. Refresh the brief
from the successfully landed branch before deriving its input hashes; an older Evidence block or
receipt from a previous run does not satisfy this check. An existing identical record remains an
idempotent no-op.

**Sibling repos are in scope** (human:<name>, 2026-07-10, F-23): a brief whose deliverables land
cross-repo is verified in the sibling checkout — read the set from `deskroster repos`, never a
hardcoded list; an uncloned repo is **could-not-check** for that row, never a fail. Resync the
sibling, run its rows there, record sibling repo + SHA in Evidence beside the in-repo row.
**"Resync" means confirmed-current, not merely attempted**: `git -C <sibling> fetch origin` can
fail silently (a rewritten remote, a dead credential) and leave the tree exactly as stale as
before the fetch ran, and comparing the checkout's own `HEAD` to its own `origin/main` afterward
proves nothing — a silently-stale fetch moves neither, so they still agree. Cross-check instead
against an INDEPENDENT read of the same ref: `git -C <sibling> rev-parse origin/main` compared
against `gh api repos/<owner>/<repo>/commits/main --jq .sha` (a different protocol, so a rewrite
that misroutes the git fetch does not also misroute the API call). A mismatch this desk cannot
resolve is could-not-check for that row, never a row run against whatever the tree happened to
hold. The SHA recorded in Evidence is the one the cross-check confirmed, not the one requested.

## The verifier dispatch — the moat

- **ALWAYS dispatch; NEVER verify inline; never the implementer.** An inline verdict lives in session
  context and dies with it (an afternoon of correct verification, `capability:dispatch-worker`
  calls **0**, zero artifacts). A dispatched verifier returns a **written** verdict that outlives your
  context even if you never act on it. "It's only a one-liner, I'll just run it" is the failure mode,
  not an exception to it. Verifier ≠ author — a fresh agent, always (brief-16 attribution).
- **Isolation** (`capability:isolate-workspace`): its own TEMPORARY worktree under `/private/tmp` off
  `origin/main` at the merged head, never the shared checkout, removed when the pass ends. PRs via
  `deskpr`, replies via `deskreply` — never a raw forge call.
- **Evidence is `command → exit code → real observed output`**, one row per Verify item, dated and
  runner-attributed, never a bare ✓ and never a claim. A row that cannot run is recorded EXPLICITLY
  unrun with its reason — never silently skipped, never assumed-pass. Every submitted execution
  row has separate `Date` and `Runner` cells, including BLOCKED/unrun rows and supplemental
  host observations. For unrun rows they identify observation of the blocker, not execution.
  A dated heading or commit author is insufficient. Recover missing attribution from retained
  run records or rerun; never infer it. Preflight every submission with `deskevidence … --dry-run`
  before publishing its Evidence PR; repair any refusal without advancing the brief.
- **The emitted verifier kit owns command preflight, row coverage and verdict spelling.**
  Its sections 2 and 5 carry the execution procedure; dispatch it verbatim. This desk checks
  the returned accounting and routes the outcome as described below.
- **Run `statusgen verifyrun --brief <path>` — it IS the execution witness, not an optional extra.**
  verifyrun re-executes each Verify row in a fresh subshell at the repo root and writes back the
  command, exit code, an output hash, the date and the runner identity; that witness table is what
  turns an Evidence row from prose into something a reviewer can re-run and compare.
  In a `--network none` container, run it only inside the admission bracket (§Pre-work
  admission); the closed witness file, `Admission-Bracket` line included, is what lands.
  A `verified`/`done` closure this branch makes with no witness for a Verify row is a hard lint
  PROBLEM, not the softer per-stream NOTICE the inherited backlog still gets.
- **Fail-first: a risk-bearing row must red on the base.** When the table has a risk-bearing row
  (any `risk:` answer `yes`, or a row tagged risk-bearing, live, mutating or end-to-end), run
  `statusgen verifyrun --brief <path> --fail-first` before landing the Evidence, not the plain
  run. It checks a base out into a temporary worktree, runs each risk-bearing row there with the
  same sandbox and `--ci` mode as the head run, then runs the table at head, and the witness
  gains a `Base` column (`base=<sha> red|green|absent|unproven · head=<sha>`) as its LAST column. A row
  green at base and at head is **non-discriminating**: it passes with or without the change, so
  it proves nothing about it. `absent` is a row that could not run at base but needs the PASS
  line of a Go test the base does not name; the gate reads it as red (docs/verify-row-strength.md).
  **Name the delivering commit.** The default base is the merge-base of HEAD and `origin/main`.
  In this desk's flow the change is already merged, so the default base already CONTAINS the
  change and every row would be green. Pass `--delivering-commit <oid>`, where `<oid>` is the
  commit that delivered the change on main. Resolve it from the forge, not from memory:
  `gh pr view <N> --json mergeCommit --jq .mergeCommit.oid` names it, for a merge commit or a squash
  merge. The runner checks that it is HEAD or an ancestor of HEAD, is on main's history (the
  merge-base or an ancestor of it), and has a parent, runs the base
  at its first parent, and records `· delivering=<sha>` in the Base cell. A `--base` passed beside
  it must name that same parent.
  **What the check does not prove.** With no delivering commit, the runner and the lint accept only
  the merge-base itself; an older ancestor, a base on the branch, HEAD and an object this clone does
  not hold are refused (after a merge the merge-base is HEAD, so the default base is refused too).
  An Evidence branch cut after the merge has a merge-base that holds the change but is not HEAD:
  the code accepts that base, so naming the delivering commit after a merge is YOUR step, not
  the lint's. With one, the base must be exactly the delivering commit's first parent, and
  the base or the delivering commit must hold the brief file at its current path, so a brief the
  delivering change added stays closable while a commit from before the brief is refused. When only
  the delivering commit holds the brief, the base is the pre-brief tree; that is accepted, so a
  wrong `delivering=` there is caught only by a reviewer reading it against the PR. The lint
  does NOT check that the delivering commit you named is the one that delivered THIS change: that
  is your attestation, and the Base cell is self-attested Evidence text like every witness cell.
  So take the pull request's own merge or squash commit, never a convenient one, and if you cannot
  resolve the delivering change, record the row `unproven` rather than guess. Only the LATEST
  witness for a row counts, and it must be for the row's current command: a later plain run, or an
  edited command, drops the fail-first record.
  Exit 1 means at least one risk-bearing row is non-discriminating. That is a VERIFY: FAIL on the
  row, not on the code: route it back to the implementer to strengthen the row
  (`docs/verify-row-strength.md`). Never land a closure on it. Exit 2 means a row could not run at
  base, which is could-not-check, not a pass. The lint refuses a new closure whose risk-bearing row
  has no current fail-first witness, is non-discriminating, or names a base that is neither the
  merge-base nor the parent of a recorded delivering commit on the default branch's history.
  **Side effects run twice.** A live, mutating or end-to-end row is executed once more at base,
  so read each such row for side effects before running fail-first; a row that cannot safely run
  twice is recorded `unproven` with its reason, never skipped silently.
- **Tier — the two-stamp model.** The routine drain runs at the **LOCAL SESSION MODEL, never a
  stronger external/paid tier** (human:<name>, 2026-07-15). A risk-clear brief (gate `model`, all
  risk answers `no`) is the normal path and most of the queue, and the local tier is its only
  stamp. A **risk-flagged** brief (`gate: human` or any `yes`) may have its Verify table RUN for
  the Evidence but **cannot be signed off by a model** — route it to the human gate — and a
  `gate: human` brief carries TWO stamps before the human closes it: the drain's
  local-tier PASS (first stamp), then ONE floor-tier re-verify (second stamp), the single sanctioned
  pass above the local tier, one per human-gated brief. Neither stamp flips the row; it stays
  `implemented` until the human's card close — see "`gate: human` — the two stamps" below.
  Read each brief's own frontmatter; never default the queue to one treatment.
- **The prompt is a KIT, not prose written here.** `deskdispatch --kit verifier` emits the common-clauses
  kit (isolation floor, no-evasion, offline envelope, three-state instruments, escalate-durably) plus the
  verifier kit — Evidence format, run-every-row, and the **risk-bearing value ENUMERATE → rank → derive**
  procedure, verbatim. Declared source, in this package's tool home and embedded in the binary
  (`deskdispatch --kits`): `tools/desk/cmd/deskdispatch/references/verifier-prompt.md` and
  `common-clauses.md`. Never paraphrase a kit clause at dispatch time — the wording IS the fix.

## Verification quality — ground before you read, fan out, trace every row

Three procedures harden the verify pass against the failure modes a single sequential verifier
holding the whole table in one context is prone to. Each fails on a DIFFERENT signal, so they
layer rather than duplicate; each is neutral procedure — no new tooling, no new value — and the
one threshold below is a default the adopter tunes.

- **Ground in the base branch — derive what SHOULD exist BEFORE you read the work.** Before the
  verifier reads any diff, PR discussion, or the implementer's tests, it derives from the **brief
  text + `origin/main`** what the merged work should produce — the files, behaviours, and outputs
  the brief's Task and DoD call for — and writes that expectation down. Only THEN does it run the
  rows against merged main and compare. Reading order is the control: grounding first in the diff
  biases the verifier toward whatever solution the implementer happened to choose, so a
  wrong-but-plausible implementation reads back as correct. The expectation derived from the base
  branch is what each Evidence row is checked against.

- **Per-row fan-out — one isolated sub-verification per risk-bearing row when the table is large.**
  A Verify table with **≥4 risk-bearing rows** (default; the adopter may tune the threshold) is run
  as independent per-row — or per-cluster-of-related-rows — sub-verifications rather than one pass
  over the whole table. Each sub-verification receives ONLY the brief text and its own row(s); it
  never sees a sibling row's outcome. The verifier session collects the sub-verdicts and lands them
  as one Evidence set. Below the threshold, run the table inline as a single pass, as before.
  Rationale: one context degrades across a long table — later rows get a rotted read of the brief
  and requirements get skipped; per-row isolation gives every row a fresh, full read of its own
  requirement, and a per-row fan-out is exactly the moat's dispatch shape applied within the pass.

- **Scope traceability — every Evidence row names the Verify row it discharges.** When writing
  Evidence, each row cites the Verify row (and thus the DoD line) it satisfies. Verified work that
  maps to **no** Verify row is **invented scope** — reported in the verdict as a finding, never a
  silent pass; the verifier confirms the requirements the brief STATES, not requirements it
  imagines. The converse — a Verify row with no Evidence row — stays the existing unrun discipline:
  silence reads as unrun, never as pass.

**Anti-gaming — re-derive expected values, never copy them from the work.** Where a brief's DoD
gives example `input → expected` pairs, the verifier re-derives each expected value from the
**brief text** and compares; it never lifts the expected value out of the implementer's test code
or output. A value copied from the work under test verifies only that the work agrees with itself.

- **`wrote-to-the-test` labelled brief — re-derive the table from the merge-base, never as
  merged.** On a brief whose delivering PR carries `review-desk`'s `wrote-to-the-test` label
  (see `docs/protected-paths.md`), run `deskpathguard rederive --root <this checkout> --brief
  <path/to/brief.md>` BEFORE running any row. It reads the `## Verify` table as it stood at the
  merge-base of the delivering PR with `origin/main` and diffs it against the table at HEAD: a
  row present only in the post-change table is `author-added`, and is reported that way in
  Evidence — **never** `pass`, whatever it asserts. Every other row runs using the merge-base
  row's own command/expect text, not the (possibly edited) HEAD text — an edit to an existing
  row's assertion is bypassed rather than trusted. This is the SECOND layer the check's
  single-point-of-failure note names: the reviewer's `deskpathguard check` is the one control
  until the paths land in branch protection, and this re-derivation catches an edit the check
  missed because it reads git history, not a label.
  The desk treats zero re-derived rows, a missing original row, or a filtered run with no
  required-row coverage as incomplete evidence regardless of exit status; it cannot land a
  passing verdict on that accounting.
  Before recording closure, follow `docs/protected-paths.md` § "Recording closure after
  re-derivation" for the immutable table marker and explicit uncredited supplemental rows.

## Risk-bearing value — desk-side routing

The gate essence, so the desk can read a verdict: a green Verify table proves the code matches the pinned
value, not that the value is right — **green test ≠ correct constant** — and **naming a property,
invariant, or guard is NOT naming a risk-bearing value**; the entry is the literal *inside* the guard, at
a `file:line`. The trigger is **fail-safe**: `irreversible: yes`, OR **no `risk:` block at all** (an
ABSENT field is not a `no` — reading it as one is the F-28 failure shape itself), OR a risk-classed path
in the diff (the repo's own list — `auth/`, `billing/`, `deploy/` and the like), OR a value CLAUDE.md
pins as a hard constraint wherever it lives. Recover an already-merged diff from the PR number in the
stream-README notes cell or the Evidence (`gh pr diff <N>`); none recorded → `git log --oneline -- <brief
path>`, then `git show`. Every verdict returns a `RISK-VALUE:` line, and the desk acts on it **before any
status flip**:

- `NAMED, NOT DERIVED` + **`irreversible: yes`** → value, `file:line`, and the missing derivation go
  **verbatim into the Evidence on the brief**; the verify-gate issue lifts Evidence into its body, so the
  open question reaches the human on the sign-off card. That issue IS the artifact.
- `NAMED, NOT DERIVED` + **`gate: model, irreversible: no`** → **file a `question` issue under the
  verifier App FIRST** (brief, value, `file:line`, derivation needed), **link it in the Evidence row,
  then flip**. The brief still advances — never invent a gate it does not carry — but the un-interrogated
  number carries a durable pointer instead of vanishing into a green row. **A flag with no artifact is
  the F-28 failure shape wearing the fix's clothes.**
- `DERIVED` / `N/A` → record in Evidence and proceed; no issue.

## A verdict judges the deliverable, not the environment

Whether a brief's Verify rows pass is a question about the deliverable. Whether the runner or
container this desk uses is hardened enough is a question about the project's infrastructure: a real
one, tracked on its own, and **never a hold on a verdict**. Authority: the driver's standing ruling
(2026-10-19), which applies to future cases too.

- **Close on substance.** A `gate: model` brief with no `risk: yes`, held only because of where it
  could run, closes `verified` when every Verify row passes with 0 fail on a working runner. The
  execution witness is a mechanical re-run: no re-review and no new hold. The witness names the
  runner class it actually used, never one it did not.
- **The environment is part of the claim only when a row says so.** A row whose own assertion is
  about the environment (it refuses network egress, it runs with no network) must run where that
  assertion can be exercised. That is substance, not posture; a row that could not run there is
  recorded unrun, as any other unrun row. Network is otherwise allowed where a row needs it.
- **Still held, and asked as a one-line yes/no, "does it work?":** a row that fails or never ran,
  `gate: human`, any `risk: yes`, a tool refusal. This rule loosens none of them, nor the
  admission, two-stamp, irreversible-brief and risk-bearing-value rules above and below, nor the
  limits on live-cluster, production and billed endpoints (cluster rows and live probe rows, below).
- **A blocked outcome names a missing row, capability, definition or provenance.** The hardening
  level of a runner that works is none of those: it is filed with the infrastructure work it
  belongs to and records no blocker, wake receipt or hold on the brief.

## A register rule in force supersedes a conflicting Expect clause

A brief's acceptance is its delivered Verify table plus the decision-register rules in force at the
verified commit (record `DR-rules-bind-briefs`, ruling #8653). A record is in force only when all
four of these hold as it stands at the verified commit:

1. It is not withdrawn.
2. Every `**Status:**` line it carries has first token `approved` or `routed`. A record with no
   Status line is judged on its ruling alone; one whose Status line carries any other token,
   `accepted` included, supersedes nothing until that line is corrected.
3. Its `ruling:` link corroborates under registers-v1 §7.5, all six conditions (an unedited
   comment by a personal account that the human-login map resolves to the driver, whose text
   names the record's `DR-` id, on an issue whose decision-gate marker names the record or names a
   brief whose `design:` cites it).
4. No later record in force supersedes it for the clause in question.

A draft, proposed, unclassified or withdrawn record, a record with no `ruling:` link, and a record
whose ruling fails a condition supersede nothing, and the row is judged against the delivered
clause. Corroborate the ruling yourself before applying the record; a failed forge read is
could-not-check, so hold the row, never treat it as "no rule".

When an Expect clause conflicts with a rule in force and the brief declares no valid exception
naming that rule, judge the row against the rule, not the clause: the row still runs its delivered
Command, and a row that holds under the rule passes. The Evidence cell quotes the superseded clause
and the record's `accepted:` entry (or rule sentence) relied on, and names the record id, the ruling
URL and that you corroborated it, so a later reader can check the conflict without re-deriving it.
Write that note in the Observed cell and leave the Expected cell as delivered. Quote the clause in a
code span. In a row that passes, the note's own words must not use unrun, not run, deferred,
skipped, HELD or could-not-check, which the board reads as markers. If the quoted clause itself
contains HELD or could-not-check, do not quote it: cite the Verify row number and the clause's
position in its Expect cell instead, since the board reads those two even inside a code span. No
acceptance transition is needed and the Verify text is not edited; transitions remain only for
changing a brief's own Command or Expect. Supersession does not forbid one: a brief may still take
an ordinary human-approved transition that drops the overruled clause from its own Expect.

A brief that declares a valid exception naming the rule keeps its clause. Until briefs gain an
`exceptions:` key, an exception is a section in the brief that names the rule's `DR-` id and cites
the driver's own-hand approval as an issue-comment URL. That comment must pass registers-v1 §7.5
conditions 1 to 5: unedited, a personal account, mapped to the driver, its text naming the rule's
`DR-` id. Its text must also name the brief, by path or `<stream>/<NN>` id, and grant it the
exception. The rule's own `ruling:` comment is never an exception approval. One without such a URL,
or whose comment fails any of these, is no exception and the rule binds; one whose comment cannot be
read is could-not-check, so hold the row.

A rule no tool checks yet still binds, and you judge it. The tools do not apply supersession yet:
`statusgen verifyrun` judges the delivered Expect, so a superseded clause that sets the exit or a
machine-read output assertion records `fail` and closure refuses the row. That is a tool refusal:
record it and hold, never edit the witness or route around it.

## Classify the observed result before landing

Keep the verdict, Evidence prose, row accounting and outcome record consistent:

| Observed obligations | Verdict and outcome | Next action |
|---|---|---|
| An acceptance obligation was actually checked and failed, including an observed non-discriminating risk-bearing row | Strict `**VERIFY: FAIL**`; `verify-fail` | Name the failed obligation and primary output; retain any other unrun rows separately |
| No obligation failed, but required evidence is unavailable or incomplete | Exact `**VERIFY: BLOCKED**`; `blocked` | Name every uncovered row and the capability, definition or provenance needed to run it |
| Every required obligation has current admissible evidence and closure gates allow advancement | Strict `**VERIFY: PASS**`; `verified` only after the closure lands | Follow the landing and closure checks below |

Write the one verdict marker you reached and no other `VERIFY:` token in this run's Evidence or
deliverable: not negated, not in inline code, not as "no PASS marker". The readers are lexical.
The strict gate matches `**VERIFY: PASS**` inside backticks, and the board reader takes the last
token it sees, so "No strict `**VERIFY: PASS**` marker" under a FAIL reads as a PASS to both.
Say what the verdict is not in words that carry no token ("this is not a pass").

For BLOCKED, retain command → could-not-run → reason for each uncovered obligation, file the
blocker and land the available Evidence without a lifecycle flip. Use the same admitted
Evidence-first outcome path below with `outcome: blocked` and a complete wake receipt. If the
Evidence landing itself refuses, retain the diagnostic and file the landing blocker; publish
no outcome in its place. A nonzero process exit alone does not decide which obligation failed,
and an exit 0 alone establishes neither row coverage nor qualification.

A BLOCKED or could-not-check re-run of a verified brief is recorded in the outcome record only;
only a reproducing FAIL or a fresh PASS earns an Evidence append. `deskevidence` refuses that
Evidence append on a verified or done brief; land the run with
`--outcome-record <file> --outcome-only`, whose record states
`"evidence_withheld":"non-decisive-verdict-on-verified-brief"` and names the admitted
observation commit as its `sha`, and open no Evidence PR.

## On VERIFY: FAIL — a Change Failure, filed not buried

**First, is it a STALE row rather than a Change Failure?** A large share of FAILs are the same
shape — a row pins a path, a count, or a tool idiom the tree moved out from under it, so the table
fails AS WRITTEN while the work it checks is intact. On a FAIL whose row matches that stale shape,
run `deskrebaseline <brief> --row K` **before filing**. It classifies the row against a narrow safe
set and fails CLOSED: a `safe:*` verdict (add `--open`, run from a clean checkout at the fetched
`refs/remotes/origin/main` with `--root` set to the brief's own checkout — it refuses otherwise)
opens a one-row re-baseline draft PR — as the verifier App, reviewed and human-merged like any PR, never landed on main by the verb — and a
`refused:*` verdict means this is NOT a stale oracle. On any `refused:*` (or a non-stale FAIL), file
the issue exactly as below, carrying the verb's reason. See `docs/rebaseline.md` for the safe/refusal
sets and the PR shape.

Otherwise the brief does NOT advance. File a `bug` immediately (`deskfile new -R <owner/repo> --raised-by verifier
--label bug`) with the failing command and its real output, then **continue the drain** — the filed issue
IS the report. The body carries each failed row in the Evidence form, one line per row:
`` `<command>` → exit <N> → <verbatim output> ``. That is the triple the fixer re-runs and compares
against, so never split it into prose ("its exit code, 6") or drop the exit code. **In addition** write one outcome record and land it with `deskevidence --outcome-record` (since
#882: one NEW file per outcome, landed under `docs/streams/verify-outcomes/<stream>/`, single-writer = this
desk; the `VERIFY FAIL` commit-subject convention is grep-fragile, so bounce-back rate is not
computable from prose). Write the record to the dispatcher-named outcome path from your prompt —
never invent one, and never write it inside the home, where it is an untracked file that refuses
admission; with `--root`, `deskevidence` refuses a relative or in-home `--outcome-record`. Before landing, run
`deskevidence check <record-file>` and fix what it names: it applies the landing's record-only gates to that file
alone and writes nothing, and a pass is not a landing verdict. The record carries
`attempts`: one entry per run of the Verify table in the dispatch, as the verifier reported them (window,
`rows_run`, disposition and reason; a discarded run keeps its entry). `deskperf reruns` counts them. A record a newer record for the same brief supersedes leaves the tree only through `deskevidence
--remove-superseded <record> --superseded-by <newer record>`: one pinned, conditional forge commit
under the same identity and attestation, refused for any path that is not a superseded outcome
record. Never remove a record with a local commit. On a strict PASS for a reversible, model-gated
brief at `implemented`, land its Evidence first, then land the outcome record with `--flip-verified`.
Use `"outcome":"verified"` and put the full admitted observation SHA in `source_sha`.
The verb derives the dated stamp from the admitted PASS and commits the record and status row
together on a pinned GitHub branch head. For other briefs, including human-gated and irreversible
work, wait until the authorized transition has landed. The ordinary `--outcome-record` form
checks that the target branch already holds the verified or done closure. Both forms run
the landed-tree closure check described under **Landing** below. If the Verify table itself
requires clean repo-wide lint, credit that row only under brief rule 51, with a clean
host run at the witnessed revision using the pinned statusgen and `--acceptance-forge`.
Before writing,
refresh only the brief in the verifier home from the target branch
(`git -C <home> fetch origin <branch>`, then `git -C <home> show FETCH_HEAD:<path> > <home>/<path>`).
Use the full `git -C <home> rev-parse FETCH_HEAD` as the record's Evidence commit SHA.
The writer binds that commit to this run's landed Evidence, while deriving deliverable input
hashes from the admission's Source commit, which is the tree the verifier actually observed.
The brief input still hashes its landed Evidence bytes. An existing-file content repair between observation and Evidence therefore wakes the failure.
If the declared paths, path kinds or directory file membership change between Source and
Evidence, the outcome writer requires fresh independent verification on the current target
branch. Re-dispatch and rerun the Verify table before retrying the outcome; never add hashes
for files the old run did not observe, or treat a refused record as landed.
Supplied input-change receipts must describe the same admitted inputs. Never check out, pull or merge in
the home, because moving its detached HEAD refuses admission. Leave the stream README as the run left it: its attested bytes plus this brief's own
row's lifecycle cells, which the row-scoped landing already put on the target branch. Admission
refuses any other change to it (another row, prose, or this row's authoring cells), and before
execution it refuses any change at all. With `--flip-verified`, leave the README unchanged in
the home; the verb plans the row from the pinned target tree. For an ordinary verified record,
`deskevidence --root <home>` checks the closure and compares
the brief and stream README with the target branch; if another row of that README moved on the
target branch after dispatch, the outcome record refuses, and the brief is re-dispatched from the
current target branch rather than the README being refreshed. Evidence-only landings that leave Status `implemented` MUST NOT record a
verified outcome. A PASS awaiting a closure gate is not yet a completed verification; `verify-fail`
recording is unchanged. Records are immutable — a correction is a NEW record (a fresh `ts`), never an
edit of one already landed.

Core outcome fields below are schematic, not a complete writer input: add the real blocker
and run join keys described above for automatic non-pass derivation. Use `blocked` instead of
`verify-fail` when no acceptance obligation failed.

```
{"ts":"<ISO8601Z>","brief":"<brief-key>","outcome":"verify-fail","rows_passed":<n>,"rows_total":<N>,"sha":"<full-evidence-commit-sha>","attempts":[{"attempt":1,"disposition":"discarded","reason":"env-fault","cause_ref":"<owner/repo#N>","started":"<ISO8601Z>","finished":"<ISO8601Z>","rows_run":<k>},{"attempt":2,"disposition":"credited","started":"<ISO8601Z>","finished":"<ISO8601Z>","rows_run":<N>}]}
```

`<brief-key>` is the register's own `<stream>/<NN>` key (the record's file path derives from it),
never the qualified `--perf-work` brief id.

**A failed/blocked verify also creates a durable REPAIR OBLIGATION** (`repair-obligation-v1`;
`docs/streams/desk-supervision/repair-obligation-v1.md`) — a versioned marker in the sibling
`docs/streams/repair-obligations.jsonl` projection, keyed by (repo, brief, source receipt, failing
rows) so a re-land of the same failure reconciles to the SAME obligation, never a second. It is the
durable unit that stops a filed failure from sitting unassigned while new briefs consume workers: an
`implementation`/`check-definition` blocker becomes worker rework (worker-desk row 5b), a
`human-action`/`environment` blocker stays `waiting-external` with its exact required action, and an
`unknown` blocker is explicit triage — never an invented implementation bug. **A merge WAKES
reverification, it does not resolve the obligation:** only a valid INDEPENDENT verification at the
repaired revision resolves it (a same-actor or wrong-revision pass is refused) — which is this desk's
own reverification pass, run as a NON-implementer on merged main. In the reference/interim build the
obligation-creating sink is a SAFE dry-run default; the real filing sink is the human-gated cutover.

## Landing — a verdict lands by signed verdict issue; `deskevidence` is break-glass

**Where the project has armed the verdict-transcription lane, a verdict lands by signed verdict issue,
and no session pushes `main` on this path.** In order:

1. **Compose and sign.** The verifier session's `verifyrun` rows are composed and signed by
   `verifyloop verdict` (or composed unsigned and signed on the host; either way the body is signed by
   the time it is filed).
2. **File.** The project's **verdict filer** files that signed body as a verify-verdict issue. The
   verdict filer is a capability the project binds; `verifyloop verdict` composes and signs the body
   and does not file it.
3. **Transcribe.** The project's transcription workflow runs `statusgen --transcribe-verdict`, which
   re-checks the issue's author, the signature and that the body was never edited, re-runs the
   `check:ci` rows network-off, and is the sole writer of the resulting Evidence and `gate: model`
   flip on `main`.

**The lane's limits.** It carries PASS only. Evidence that is not PASS (a FAIL row, or a
could-not-check or HELD row such as a cluster row's) is never put in a verdict, because one non-PASS
entry makes the lane refuse the whole verdict; in an armed project it takes the residual route below,
and the FAIL route in **On VERIFY: FAIL** (bug plus outcome record) is otherwise unchanged. A
`gate: human` brief gets Evidence only, never a flip. A `risk.irreversible: yes` brief and any
`human:` stamp are refused, so irreversible-brief Evidence and outcome records take the residual route
too.

**Where the project has not armed the lane** (its enactment sign-off does not resolve, or no verdict
filer is bound), `deskevidence` stays this desk's standing landing path exactly as before (Break-glass,
below, holds its interface and guards). A read of that state that is could-not-check is neither armed
nor unarmed: the landing HOLDS and is surfaced as could-not-check, and never falls through to the
direct `deskevidence` write.

**The witness lands WITH the Evidence, in the same file, same invocation.** `verifyrun`'s output rows
(Result/Output/Date/Runner) ARE the Evidence table's rows — there is no separate landing step for the
witness. Commit it alongside the Evidence row it backs; an Evidence row landed without first running
`verifyrun` is the self-report this desk exists to replace.

**A PASS is a flip signal only when its own Evidence agrees.** A PASS whose Evidence still carries an
un-deferred HELD/could-not-check line is not a flip signal. Clear every such line first, in one of two
ways. **Run it, then strike the old line through:** a later run does not clear an earlier hold by
itself, because the tooling does not infer that the new row supersedes the old one, so wrap the
earlier HELD/could-not-check text in `~~…~~` and name the run that settled it (`~~could-not-check — no
runner online~~ superseded by the 2026-07-10 run below`). **Or formally defer it:** route it to a named
follow-up with a reference (`deferred to <stream>/<NN>` or `#N`). A bare "deferred", or a row left
HELD, is neither. The read is lexical: the words HELD and could-not-check anywhere in unstruck,
unquoted Evidence prose count, so do not use them for status wording such as a run heading. Fenced
code, blockquotes and inline code spans are quotation and do not count, except a span holding only
the word itself (`HELD`), which reads as your own status token; a disposition of yours inside a
longer span is not read, so keep it out of code formatting. Land
`implemented → verified` only once every such line is cleared. The tooling refuses the same
contradiction downstream: the model autoflip, the verify-gate card, and `statusgen --close-verify`
from `verified` as well as from `implemented`. On the `verified` close the row's own status is the pass
claim, so a loosely worded PASS or no marker at all does not switch the read off, and a FAIL counts
until a later strict `**VERIFY: PASS**` marker answers it. A flip over an open hold only parks the
brief at `verified` with a refused close.

**Land as each verdict arrives.** A PASS in hand and not on main within one landing cycle is a defect:
the board shows phantom verification debt, other sessions re-report "stuck" briefs, and merged→verified
lead time inflates by pure reporting latency. The Age column measures exactly that. Everything else this
desk posts goes out under the role App via the desk verbs (`deskpr` / `deskreply` /
`deskfile --raised-by verifier`), resolved with `desktoken --no-rotate verifier --repo <slug>` —
never a bare forge call.
For comments, use `deskfile attach` on issues or `deskreply` on this desk's own PRs;
`deskpost comment` is reserved for `review-desk`.

### Break-glass — `deskevidence`

In an armed project, `deskevidence` lands to `main` only when the lane is down, on the driver's explicit
say-so for that landing, recorded on the brief's Evidence as break-glass: a note beside the landed rows, never an edit to a
witnessed row or its Runner cell, says it was a break-glass landing and links the driver's go. The go must be checkable afterwards as the driver's own
act: link the comment or issue the driver wrote for that landing. A go relayed by a bot, an App or
another desk does not count, and without a linkable go there is no break-glass landing. In a project
that has not armed the lane it is the standing landing path, unchanged.

**The whole fleet is branch + draft PR; push-to-main and merge are human-gated. The one exception, and it
is this desk's alone: `deskevidence` Evidence-row landings and the status flips that accompany them
commit straight to `main` as the verifier App — human:<name>'s authorization of 2026-07-09, restated
2026-08-24 (audit ruling 3) — now held to two uses: break-glass in a project that has armed the lane,
plus the unarmed-project standing path.** Nothing else, nobody else: not another verb, not another file
class, not another desk, not a wider branch grant.

Interface: `deskevidence --help` — positional `<owner/repo> <branch>`, then one of the landing forms
below. The verb **mints
its own verifier App token in-process and does NOT read `GH_TOKEN`** (prefixing it with a token `cat`
only misleads). Set `VERIFIER_MAIN_OK=1`. Every landing passes `--root <the dispatched verifier home>`,
where admission is checked. The admitted forms are:
- Evidence rows: `--brief-path <brief> --evidence-file <absolute fragment path>`, with the fragment written to the desk's own scratch OUTSIDE the home (a fragment inside the home is an untracked file and refuses admission).
- Stream-index flip: edit the home's tracked `README.md` row, then `--evidence-file docs/streams/<stream>/README.md --row <NN>`.
- Outcome record: `--outcome-record <absolute file outside the home>`.
- Verified flip and outcome record: `--outcome-record <absolute file outside the home> --flip-verified`
  after the strict PASS Evidence lands on the same branch.
For GitHub, pass `--acceptance-forge` explicitly on every form and on `deskevidence flip`
on the host. The full landed closure lint may need fresh corroboration of an approved
transition; the emitted outcome command carries that permission too. An outcome record
refuses on a lint PROBLEM naming the brief it closes or naming no brief; a PROBLEM naming
another brief prints as a notice and is that brief's to fix, never this record's to block.
It supplies no approval or acceptance credit and does not alter authored Verify commands
or network-off execution. Unknown repository authority, an unavailable approval read and
a refuted approval for the closure being recorded still hold or refuse it. Keep the diagnostic and route the
missing capability; never retry by stripping Git configuration, changing the origin or
borrowing a stored human login. Diagnose the run environment separately from the missing
opt-in, because the flag cannot resolve an authority-bearing Git include.
Opted-in approval audits and recorded human rulings use the landing invocation's own
minted GitHub verifier credential; missing, foreign or unknown forge custody is withheld
before the child starts. Without opt-in, audits receive only a noncredential refusal marker
that closes stored-login fallback; a decision gate requiring a recorded ruling remains held
because it cannot authenticate. Local flip corroboration
requires the existing verifier session's own authority and a proven authorized origin,
and never changes a worker's role.
Other forges retain the ordinary landing path; unsupported GitHub approval reads remain held.
Release the home only after the last landing for its run.

**Leave Runner cells unannotated; `deskevidence` owns the on-behalf-of principal.** Never type an
`on-behalf-of` annotation into a Runner cell; pre-check with `deskevidence … --dry-run` instead.
The tool stamps the roster's principal into every App-run row the landing adds. It restamps a
planted or non-principal annotation, and refuses (nothing written) a row naming a different roster
human. The dry-run runs every refusing gate on the stamped content and prints each stamped row. Do not
pre-check by linting the home, where App rows read as unstamped PROBLEMs that the landing itself fixes.

**A sanctioned channel is not a way around a blocked write.** `deskevidence` is where the real guards
live and fire — `VERIFIER_MAIN_OK`, the repo allowlist, the BodyCheck secret/impersonation scan, the
outward-write rate limit, the post-commit attribution check (author = the App's bot USER id), the
audit line — so use it *because* it enforces those. A guard- or classifier-BLOCKED `git push` is a
STOP-and-escalate; never route the same write through another tool to get past a block.

### Public repo (PR-required main) — Evidence lands by PR

**This is also the residual route.** In an armed project, the Evidence the verdict lane does not carry
(non-PASS Evidence, outcome records and irreversible-brief Evidence) lands through this subsection, as a
branch plus a draft PR, never a direct `main` push. Its recorded-ruling precondition below applies to
that use as written: where no ruling names the repo, the item is surfaced as awaiting a decision.

Some repos' `main` refuses a direct App push outright: a branch ruleset requires a pull request, an
approving review that is not the last pusher, and a named status check, with the verifier App on no
bypass list. `deskevidence`'s direct-to-main commit is REJECTED there (`GH013`), and that rejection is
a STOP — never a prompt to seek a bypass grant. The carve-out above is **not widened** by this
subsection: it stays exactly what it was, and on these repos this desk does not push `main` at all.

**Precondition — a recorded ruling.** This lane is available for a repo only when a human ruling on the
record names that repo and this landing shape. Without one the brief is surfaced as awaiting a decision
and the drain moves on; do not open Evidence PRs on a repo speculatively.

Once the ruling exists, land each verdict as a PR instead of a push — same `deskevidence`, same guards,
a branch as the target instead of `main`:

**The tool can open the lane itself.** With `VERIFIER_MAIN_OK` unset, an Evidence row or outcome
record aimed at `main` with `--root` goes to a side branch `evidence/<file>-<digest>` and a draft PR
under the verifier App, which does steps 0 and 2. Pass the branch it prints in place of `main` for
every further landing of the run. `--flip-verified`, `--remove-superseded` and a verified outcome
record are refused on `main`; they need that branch. The tool cannot see the ruling, so the
precondition above still binds: where none names the repo, do not run the landing to open the lane.

0. **Cutting by hand: cut the branch FIRST, server-side, from the current main.** Cutting from the
   fetched remote head keeps the Evidence off a tip that has already moved:

   ```
   git push origin refs/remotes/origin/main:refs/heads/verify-desk/<stream>-<NN>-evidence-<YYYYMMDD>-<HHMM>
   ```

   Spell the source `refs/remotes/origin/main` in full: a bare `origin/main` resolves to a stray LOCAL
   branch of that name wherever one exists, and the push then silently seeds the branch from a stale
   commit.

   The name must be unique to THIS pass. `<YYYYMMDD>` alone is not: a second landing on one brief on
   the same day derives the name of the change that already merged. Add a time of day or a pass
   counter (`...-evidence-<YYYYMMDD>-<HHMM>`) and, before cutting, read that no merged or closed change
   used the name. `deskevidence` backs this up: it refuses a landing on a branch that backs a merged
   change, or a closed one with no open change beside it. A refusal means cut a fresh name, never
   push to the old branch again.

1. Use the `deskevidence` forms above with `--root <verifier home>` and target
   `verify-desk/<stream>-<NN>-evidence-<YYYYMMDD>-<HHMM>`. Land the brief's
   `## Evidence` rows (`--evidence-file` plus `--brief-path`), then the stream README row flip
   `implemented → verified`. On a strict model-gated PASS, use the paired
   `--outcome-record <file> --flip-verified` form for the flip. **Both land on the SAME branch and ride in the SAME PR** — an Evidence PR
   that carries the rows but not the flip leaves the board lying, and a flip without the rows is a
   stamp. **A `gate: human` or `irreversible: yes` brief is the exception: it gets no flip.** Its
   Evidence PR carries the Evidence rows and the outcome record only, and the row stays
   `implemented` (`statusgen verifyflip` refuses both; the human's verify-gate card close advances
   the row — "`gate: human` — the two stamps" and "Irreversible briefs" below). For these briefs
   the rows without the flip are the complete landing, not a board that lies. `VERIFIER_MAIN_OK` is a main-push switch and is irrelevant here; every other guard (repo
   allowlist, BodyCheck, the outward-write rate limit, the bot-USER attribution check, the audit line)
   fires exactly as before.
2. **Open the DRAFT PR under THIS DESK'S OWN token.** The PR's AUTHOR identity is load-bearing: an
   Evidence-landing lane keys on the verifier App having authored the PR, so a PR opened under any
   other role's identity is not an Evidence PR and will not be treated as one. Check what your PR verb
   authenticates as before you use it — where it mints a FIXED role's token rather than the session's,
   it is the wrong tool here, and the stopgap is a plain forge `pr create --draft` with the verifier
   token exported. Title `verify(<stream>/<NN>): evidence + implemented→verified`, or
   `verify(<stream>/<NN>): evidence` for a `gate: human` or `irreversible: yes` brief; body carrying
   EXACTLY ONE `Brief: <stream>/<NN>` trailer. On a public repo the body must be SELF-CONTAINED — no
   private repo names, no internal ids, no local paths — and the stopgap path has no body scan in
   front of it, so run the project's own leak sweep over the body and the branch tree yourself before
   opening. Read back the PR's author login and confirm it is the verifier App; anything else is a
   STOP, not a "close enough".
3. **Hand off and move on.** The review desk owns the verdict and the ready-flip; this desk never
   approves, never flips ready, never merges. Where the project has armed an Evidence auto-merge lane,
   merge follows the reviewer's approval and the required status with no further action; where it has
   not, the PR waits on a human merge. Either way a model-gated brief's row is `verified` the moment
   the Evidence PR merges, and the `gate: model` verified→done flip stays CI's (see below). A
   `gate: human` or `irreversible: yes` brief's row is still `implemented` after the merge; its next
   move is the human's card close.
4. **Keep a reviewed Evidence PR mergeable: every state has exactly one owner.** Since #882, an
   Evidence PR that writes ONLY the per-file layout no longer conflicts on outcomes: each writes
   one NEW file under `docs/streams/verify-outcomes/<stream>/`, named by a pure function of its own
   content, so two PRs only ever add the same path when they carry byte-identical content, and two
   identical adds merge cleanly with no driver. (Before #882, every Evidence PR appended to one
   shared outcomes log, and the forge computed mergeability and performed the merge server-side
   with no `.gitattributes` driver applied — the log's `merge=union` resolved a LOCAL merge only —
   so an open Evidence PR went `CONFLICTING` whenever a sibling landed. That class is closed FOR
   NEW WORK using the per-file layout.) For such a PR, a `CONFLICTING` verdict now means a REAL
   content conflict — two PRs editing the same brief's `## Evidence` section, or an unrelated file
   — never the outcomes shape.

   **Transition window:** the shared `docs/streams/verify-outcomes.jsonl` log stays on disk,
   unretired, until every open PR still touching it has landed (#882's follow-up, #1802) — a PR
   still appending to it still conflicts with every sibling PR that also touches it, exactly as
   before #882. Resolve that the pre-#882 way: merge main locally and push (the `merge=union`
   driver resolves a LOCAL merge). A receipt correction on such a PR is a NEW `--outcome-record`
   record with a later `ts`, never an edit of the existing log line.

   Read each of your open Evidence PRs against the table below and act on the rows this desk owns:
   merge main and push, merge-never-rebase, resolve whatever conflicts for real (or, for a
   still-on-the-shared-log PR, resolve via the local merge above), and say so on the PR.

A PR's state is three facts. **Verdict:** `none` (some required review lane has never given a
verdict and none is blocking), `blocking` (any lane's latest verdict is a CHANGES_REQUESTED, an open
finding or a security fail), or `clear` (every required lane's latest verdict passes). **At head:**
whether the current head is the head that latest verdict was given at. A push after the verdict, a
fix or a merge of main, makes it `no`. **Mergeable:** `MERGEABLE`, `CONFLICTING` or `UNKNOWN`, as the
forge reports it. Read the rows top to bottom; the first match is the state.

| # | State | Owner | Next move |
|---|---|---|---|
| 1 | Merged or closed | nobody | done |
| 2 | Mergeable `UNKNOWN` | whoever reads it | nothing: re-read on the next pass |
| 3 | Verdict `none` | review desk | first review of each missing lane, at any mergeability |
| 4 | Verdict `blocking`, at head `yes` (not yet answered by a push) | this desk | fix and push |
| 5 | `CONFLICTING`, and verdict `clear`, or at head `no` (answered by a push, awaiting re-review) | this desk | merge main and push, whether or not an approval is at the current head |
| 6 | `MERGEABLE`, at head `no` | review desk | re-review the delta |
| 7 | `MERGEABLE`, verdict `clear`, at head `yes` | review desk | flip |

The rows are exclusive, because the first match wins, and exhaustive. Over the 18 combinations of
verdict × at head × mergeable: the 6 `UNKNOWN` ones are row 2; the 4 `none` ones are row 3;
`blocking` at head, `MERGEABLE` or `CONFLICTING`, are row 4; the 3 other `CONFLICTING` ones
(`blocking` not at head, `clear` at head, `clear` not at head) are row 5; the 2 `MERGEABLE` ones
not at head are row 6; `clear` at head `MERGEABLE` is row 7. 6 + 4 + 2 + 3 + 2 + 1 = 18.

A PR whose fix is pushed and which re-conflicts before its re-review is row 5, not row 4: the
finding still stands formally, but it has been answered, so this desk merges main. **One at a time:**
merge main into the oldest row-5 PR only. Take the next one only after that PR has been flipped,
merged or closed, or has gone back to row 4. When it re-conflicts, merge it again at once. **Stop
condition:** stop merging main into a PR once it is `MERGEABLE`, while it is in row 4 (fix first),
and once it is merged or closed. Never merge main into a PR in any other row: a row-3 PR is reviewed
as it is, and an extra merge only adds another re-review round.

**Land-as-each-verdict-arrives still applies** — the PR replaces the push, not the cadence. Buffering a
wave of Evidence PRs to the end of the pass is the same defect as buffering pushes: a PASS in hand and
not on a branch within one landing cycle is phantom verification debt. One brief = one branch = one
draft PR, as everywhere else in the fleet.

## `gate: human` — the two stamps: local-tier drain, floor-tier re-verify, THEN the sign-off card

A human `done` close on a `gate: human` brief needs TWO stamps, in this order (operator ruling, the
two-stamp model, #1170). Model-gated briefs are unchanged: one local-tier stamp, CI flips `done`.

1. **First stamp — the routine drain, at the local tier.** The dispatched non-implementer verifier
   runs the full Verify table at the local session model and lands the Evidence (dated,
   runner-attributed, one row per Verify item) through the sanctioned landing above. Its PASS does
   NOT flip the row: the board row stays `implemented`, the first stamp is the Evidence itself, and
   the verify-outcome record reads blocked/human-action with the Evidence PR as its ref. `statusgen
   verifyflip` refuses every `gate: human` brief ("a human-gated brief is closed by the human
   sign-off path, never by this verb"), so never attempt that flip. The human's close of the card
   (step 3) advances `implemented → done` in one write and stamps the Verified cell FROM the
   Evidence's recorded runner. Every Evidence row names the local-tier runner that actually ran
   the rows — never a runner that did not. A risk-flagged row already landed at `verified` by
   an earlier path is read by the `--lint` verifier floor (methodology/19) as well as a `done`
   row: a below-floor stamp there is a lint PROBLEM naming this same remedy. The row is not
   wrong, it is WAITING on the second stamp, and the second stamp is what clears it.
2. **Second stamp — ONE floor-tier re-verify, BEFORE the card is filed.** A verify-gate card whose
   Verified cell names a runner below the verifier floor is a card the human will close and
   `verify-gate-close.yml` will REFUSE: `statusgen --close-verify` reads the cell the `done` row would
   carry — the README cell, or on the implemented→done path the cell it stamps from the brief file's
   Evidence — plus the brief's Evidence rows, before it writes; the workflow relays the refusal (runner,
   floor, remedy) onto the card and REOPENS it, and nothing lands. So do not hand the human that card
   yet: dispatch one more non-implementer verifier at a runner that clears the floor (a strong-tier
   model, or a confirmed human), re-run the table, and append its rows to the Evidence under their own
   dated table, ending in a strict **VERIFY: PASS**. On the `implemented` path that appended table IS
   the second stamp: the README Verified cell stays empty and this desk does not write it, because
   the close stamps it from the latest strict PASS run's Date/Runner rows — so the floor-tier run
   must be the LATEST strict PASS in the Evidence. Only on a row an earlier path already landed at
   `verified` is there a cell to re-stamp: `YYYY-MM-DD <runner>` with that pass LEADING the cell
   (the earlier local-tier stamp may trail it after `;`, the same `; prior` shape the Reviewed cell
   already uses). The floor reads the FIRST runner in the cell and each row's LATEST runner in the
   Evidence, so a re-stamped cell with no re-run rows behind it is refused too. Land it exactly as the
   first stamp was landed. This is the one sanctioned pass above the local tier — one per
   human-gated brief, never a routine tier for the drain.
3. **Only then the card.** `statusgen --verify-issues` files the verify-gate issue (the Verify table +
   Evidence lifted into the body as the review packet) and the allowlisted human closing it IS the
   review: `verify-gate-close.yml` writes the `human:<name>` Reviewed stamp and flips `done` on main.
   Where the project's `verify-gate-open` emitter files cards on every push, the card may exist before
   the second stamp has landed — it is not ready for the human until the floor-tier PASS is on main
   (in the Evidence, and on a `verified` row also leading the cell). A card
   the close workflow refused and reopened is THIS desk's work item: land the second stamp, then the
   human closes it again. When every card for the brief is already CLOSED and a later PASS
   has landed with the row still `implemented`, the close event must fire again: run
   `deskclose verify-gate-refire` on the latest card once that Evidence is on main ("Re-firing a
   cycle", next section), and report the reopened card as the human's wait. Never hand-edit the cell to a runner that did not run the rows — the
   Evidence-actor and runner-agreement checks read that as a forgery, not a fix. **The card carries
   the act:** closing it is the human's act, so the card holds an Act block (`ask-decision` §"Act — the shape of the fifth part")
   — where the generated packet has none, this desk attaches it (`deskfile attach`) when the card is
   ready for the human. Before reporting that sign-off is owed, read the open card and the
   landed evidence for this brief. Link the ready card directly. If the card or a required
   stamp is missing, the verifier owns the next step.

## Irreversible briefs (`risk.irreversible: yes`) — the model records Evidence, a HUMAN flips

The broad gate blocks any `irreversible: yes` brief from `verified`/`done` unless Reviewed names a
`human:<name>`. A model flip of one would fail `--lint` and redden main CI, and the verdict lane
refuses an irreversible brief outright. So the model path STOPS short of the flip:

1. **Still dispatch the non-implementer verifier and run the full Verify table** — the mechanical
   verification is real and worth recording. **Write the Evidence rows (in an armed project, by the
   residual route in Landing); leave the status at
   `implemented`** (allowed — the gate bars only the `verified` cell). Check `risk.irreversible` BEFORE
   flipping any status, and never stamp a model runner in Reviewed: a model cannot close, or pre-close,
   an unfixable change.
2. **Never open a human-review checkpoint PR.** A Verified/Reviewed cell gaining a `human:<name>` stamp
   on ANY branch is a hard `--lint` PROBLEM: the sole permitted writer is `verify-gate-close.yml`, which
   writes straight to main where the branch-vs-main guard is disarmed (methodology-metrics/43); four
   checkpoint PRs opened under the stale doctrine were dead on arrival.
3. **The sanctioned mechanism.** With Evidence landed per step 1 — including the verifier's full
   `RISK-VALUE:` line(s), a `NAMED, NOT DERIVED` verdict **verbatim and called out as the open question
   the human is being asked to settle** (burying it is the F-28 miss) — `statusgen --verify-issues` files
   a verify-gate issue lifting the Verify table + Evidence into its body as the review packet, and **the
   allowlisted human closing that issue IS the review**: `verify-gate-close.yml` writes the `human:<name>`
   stamp to main and advances `implemented → verified → done` in one step — stamping the Verified cell
   FROM the Evidence's recorded runner, which is why the second stamp (the floor-tier re-verify rows,
   previous section) must be in the Evidence before the human closes: the close refuses a below-floor
   runner rather than landing it. Surface the open wait in the
   report, with the card's Act block (step 3 of the previous section). Where that wiring is not deployed, the brief stays at `implemented` with Evidence — a
   documented wait state, never a checkpoint PR.
   **Re-firing a cycle.** When a CLOSED verify-gate card must fire its close event again (the
   Evidence row it lifted was corrected; the flip did not land), this desk runs
   `deskclose verify-gate-refire -R <repo> <N> --reason "<why>"` under its own verifier token:
   the tool reopens, comments (the reason, and that this is NOT the sign-off), and re-closes, and
   refuses any other role, any issue without `verify-gate`, and any pull request. It does not and
   cannot complete the human sign-off — `verify-gate-close.yml` reopens a bot's close
   unconditionally — so the wait it re-arms is still the human's.
4. For THIS section's rules, `gate: human` is a hint; the authoritative trigger is **`irreversible:
   yes` alone** (human:<name>'s broad-scope call) — `regulatory` / `customer` do not change it. A
   `gate: human` brief stays at `implemented` regardless, by the previous section: `statusgen
   verifyflip` refuses every one.

## `gate: model` verified→done — CI owns the flip; this desk WATCHES

**The desk never flips a `gate: model` row** (audit ruling 4). Main CI does: the auto-flip job
on every push to main runs `statusgen --root . --auto-flip-model`, reads the reviewer App's APPROVED
review object on the PR that merged the work, requires it at that PR's **merged head SHA**, then stamps
Reviewed (date + App + PR# + SHA) and flips the row to `done` in one write.

A `gate: model` row still at `verified` after a main-CI run — or a verify-gate issue closed with no flip
landed — is a **STUCK row**, and stuck rows ARE this desk's work: read that run's `REFUSED` /
`COULD-NOT-CHECK` line and **file it**. Nothing flips on a "probably"; a stuck row is a finding to
investigate, never a stamp to write by hand over the automation. The desk's remaining done-close work is
the `gate: human` half — route it to the verify-gate issue.

## Cluster rows — the offline→online hand-off (a `check` row this desk hands off, never a dead end)

A **cluster row** — a `check` row that runs a documented probe script (`kubectl exec …`) against live
in-cluster infrastructure — has a runner that MUST be the privileged **admin pod** (the sole holder of the
cluster's admin credential; a raw `curl` / direct token chain is prohibited even read-only). This desk
runs OFFLINE by contract (the offline envelope, common-clauses kit, `KUBECONFIG=/dev/null`), so it **can
never run a cluster row itself**. Left as-is, a brief whose local rows all PASS but which carries one
cluster row rots at `implemented` — one live confirmation from `verified`, unreachable by any offline
verifier. A cluster row is therefore a **hand-off to the online/pod verify lane** (`docs/streams/verdict-lane/`,
brief `verdict-lane/07`, human:<name>'s Option A ruling), **not a permanent park.**

On a `gate: model` brief whose non-cluster Verify rows all PASS and whose only unrun rows are cluster rows
(the cluster row class, `verdict-lane/08`), the offline desk:

1. **Lands the passing-row Evidence by Landing** (the verdict lane where armed, `deskevidence`
   otherwise) — the offline half of the verification is real and worth recording. In an armed project
   the step-2 could-not-check rows are not PASS, so they land by the residual route.
2. **Records each cluster row `could-not-check` with the EXACT probe command** to run — never a bare
   "cluster". That stable, greppable marker is what the online runner's worklist (the `verdict-lane/08`
   cluster-pending queue) keys on.
3. **Leaves the status at `implemented`.** The online/pod verify runner (`verdict-lane/09`), resident in
   the admin pod, owns the cluster-row Evidence **and** the completion flip.

This desk **NEVER runs the cluster row itself** (the offline envelope) and **NEVER flips a brief over a
could-not-check cluster row** — a could-not-check is not a pass (the three-state instrument), and signing
off a cluster row is the online lane's alone, never this desk's. This is already what a careful verifier
does; writing it as a contract keeps the two halves of the lane meeting instead of drifting.

## Live / billed / externally-authenticated probe rows — a Phase-0 implementer obligation, not a Verify gate

A **live / billed / externally-authenticated probe row** — a Verify row reproducible **only by the
implementer**, because it needs an external API key, meters real billed spend, or opens a paid/subscription
session (the triggering case: a live Anthropic ACP session — adapter negotiation, metered cost, negotiated
params). Unlike a cluster row it has **no online hand-off lane**: no second non-implementer runner holds the
credential or can be charged the spend. Left under the plain Verify contract (a non-implementer re-runs
every row) such a brief rots at `implemented` forever and needs a bespoke human ruling — a class that has
already stranded briefs at `implemented` and recurs across several streams (any `<stream>/<NN>` whose only
unrun Verify row is the live probe).

human:<name> ruled (2026-08-27) that this class is handled by **Option 2**:
the probe is a **Phase-0 implementer obligation**, recorded as Evidence **at implementation time** (adapter
version, exit code, metered cost, negotiated params) — it is **NOT** a non-implementer Verify-table gate.
The offline verify contract is unchanged for every OTHER row (the offline surface — build/test/grep + the
derived risk-bearing values — is re-run as always). For the probe row the non-implementer's job is narrowed:

1. **Never re-run the billed probe.** The offline envelope forbids it anyway (no external/billed endpoint,
   `KUBECONFIG=/dev/null`), and a second run would meter a **second real charge**. Re-running is not the
   verification here.
2. **Confirm the implementer's Phase-0 record EXISTS and is well-formed** — the recorded adapter version,
   exit code, metered cost and negotiated params are present, internally consistent, and pinned to the
   merged head. Record THAT confirmation as the row's Evidence (`command → what was read → PASS/FAIL on
   presence + well-formedness`), never a re-run and never a bare ✓. A missing or malformed Phase-0 record
   is a **FAIL**, filed like any Change Failure — it does not silently pass.
3. **The vouch-by-record boundary.** The implementer's recorded result is **single-sourced by construction**
   (only they can produce it), so this contract is a **vouch-by-record** — acceptable **only** for the
   **reversible, non-risk-bearing** billed surface. A **risk-bearing** live probe (a risk-classed path,
   `irreversible: yes`, or a value CLAUDE.md pins) still owes the full derivation and routes through the
   risk-bearing-value / verify-gate path above — a model never signs off a risk-bearing probe on the
   implementer's word alone.

**The author-side + tooling half lives in the public spec, not here.** For authors to mark such rows at
authoring time, and for statusgen/lint to distinguish a Phase-0-implementer row from a non-implementer
Verify row (a marker so lint does not demand non-implementer Evidence for it — cf. the `‡`/UNRUN
derivation), the brief-authoring contract (`assay/spec/brief-v1.md`) and `statusgen` — both de-housed to
public `medici-finance/assay` — carry the companion change; that half is tracked separately. This section is the
verify-side contract only. Until the marker lands, record the Phase-0-record confirmation as the row's
Evidence per step 2 and surface any brief that cannot advance without it — never a re-run, never a bespoke
human ruling re-derived from scratch each time.

## Rows that need a project secret or a live service — witnessed by an operator, never by the implementer's report

A Verify row that needs a project credential or a live non-production service (a database, an API, a
staging deployment) — its `Env` cell names `service:<name>`, or its command plainly reaches one — is
NOT the Phase-0 class above. That class covers a credential **only the implementer can hold**. A
project secret is held by the project, so a non-implementer can hold it, and the implementer's own
report of the run (a pasted output, a "passed locally", a record in the PR body) is never this row's
Evidence.

A channel that brings a project secret to a verifier window now exists on one surface only. A native
container cell can bind a project role secret into worker and verifier containers as a read-only file
named by `ASSAY_ROLE_SECRET_<SERVICE>_FILE` (`containers/secrets.md` §4.4). It changes who can hold the
environment, not the rule below. Until the signed verdict lane is enacted, a `service:` row still goes
through the Environment-blocked queue. A verifier window that holds the path for the row's service is
one place the queue's operator can run the row: the operator is the queue's human owner, never this
desk and never a dispatched agent, so a run inside a holding window by an agent is a run report, not
Evidence. The operator runs the row verbatim, on merged main, never on a PR head. Only the row's
command reads the file, and its value never reaches Evidence, a comment or a log. A window holding
such a path cannot hand the row to a dispatched child: `deskdispatch` refuses there every
dispatch it cannot show to be trusted from forge data, and in this release that includes every
brief-keyed and verifier-kit dispatch. On every surface, holding window or not, this desk follows the
steps below:

1. **Records the row could-not-check with the EXACT command** and the environment it needs, never a
   bare "needs creds". That places the brief in the board's **Environment-blocked** queue
   (`docs/board.md` row 4), whose owner is an operator.
2. **Leaves the status at `implemented`.** The operator who holds that environment, and is not the
   implementer, runs the row verbatim on merged main and records it as any non-implementer Evidence.
3. **Never asks for the secret, never puts one in a dispatched environment, never runs a PR head
   with one.**

A row classed `check:ci` that needs such an environment is mis-classed (`statusgen --lint` reddens it
when the table carries an `Env` column); file it against the brief as a check-definition blocker,
never "fix" it by an Evidence-only edit.

## Rules (inherited)

- **Receipt on a human-typed message.** After ANY human-typed message, the FIRST line of your turn is
  `deskack --repo <repo> "<your reading in at most 12 words>"`
  (role from `$DESK_LOOP`; omit `--repo <repo>` when no repo is named), then act.
  Put flags before the quoted text. A usage error (exit 2) writes no receipt: correct the
  flags or shorten the text and re-run before continuing. Guard, identity, and storage
  failures still stop the pass; never bypass them.
  It is the ONE acknowledgement line the silent output floor permits — not narration,
  and a second acknowledgement line is a violation. Say what you UNDERSTOOD, never a quote, so a
  misread is corrected on your next turn. To hand work to another desk, address its LANE —
  `deskcomms send --to <role> --verb <verb>` for a routine hand-off (§Cross-desk hand-offs),
  `deskfile new --to <role> …` for the durable tracker state that desk's own sweep leads with —
  never a typed relay through the human, and never a message to its session.
- **Blocker-evidence gate + correction capture — see `worker-desk` §HARD GATE (one definition, not
  restated here).** A blocker claim (`BLOCKED-ON-HUMAN`, `needs-decision`, `help wanted`, `question`,
  a blocking `could-not-check`) needs a `### Evidence` fence exactly as an idle claim needs a sweep,
  and `deskfile new` REFUSES an evidence-less escalation on those labels (exit 5). And a human
  CORRECTION right after your receipt is a free `skill-bug` report — obey it, then file ONE via
  `deskfile new --raised-by <role> --label skill-bug --to desk --correction "<the message>" --section
  "<skill + section>" --reading "<what it should have said>"` (the tool composes it from your last
  receipt; NOT for a `no` that answers an options question you just asked).
- **Insight-routing:** a systemic/process insight produced in passing (a wrap-up, a dispatch or drain
  note, an Evidence aside, a "this keeps recurring" observation) MUST also be filed as an issue in the
  project's own toolkit/methodology repo — commentary is not a register. Include the triggering
  evidence and affected loops. Repo-specific defects still go to that repo's own tracker (label `bug`).
  Before submitting an upstream issue or attaching a cross-boundary comment, apply R7: remove
  internal locators from the title, body and evidence; use opaque role+number refs instead.
- **Escalation labels:** any desk/loop may label a PR or issue `question` (needs an answer from the
  driver or a stronger-tier model — the item PARKS only when the fork is one-way; a reversible item proceeds on its
  stated default with the label riding on it) or `help wanted` (the desk hit its capability/authority edge). Both are
  GitHub default labels — they exist in every repo, no setup. Discipline: a bare label is unanswerable — the labeler
  MUST comment what it needs and from whom when labeling; whoever answers removes the label with their response. A
  `question` that matures into a formal decision fork promotes to `needs-decision` with the pros/cons template.
  Labeled items are WAITING-ON-INPUT: they join the human/escalation queue and are NOT orphans for the worker sweep.
- **Driver-act runsheet entry** — an escalation that is an ACT only the driver can perform: see
  [`../../references/desk-common.md`](../../references/desk-common.md) §Driver-act runsheet entry.
- **File-and-exit, never block** (desk-hardening/13): after filing, the run does not hold — an open
  verify-gate wait is surfaced and the run moves past it. A loop that blocks in-run is undebuggable in a
  pod; its blocked state must be an at-rest filed issue anyone can inspect.
- **WRITE FIRST — a question is a filed artifact, not a halt.** With a verdict in hand, land it before
  asking: a question over unwritten work means that if the answer never comes the work is **gone**, not
  delayed (4 parked questions, write/commit calls **0**). Unsure between two actions? Do the
  reversible one and say so — the fleet-wide reversibility test: a wrong reversible move is caught by a
  gate the driver still holds. Unable to land at all? Then the artifact IS the question.
- **Evidence-not-claims, applied hardest here** — the verifier's report is itself a claim; the value is
  the recorded output, and the runner must be attributable and ≠ author. A self-verify is void. Own temp
  worktree; never mutate the shared checkout; never `git restore`/`clean`; no STATUS.md on a branch.
- No attribution lines anywhere: no `Co-Authored-By`, no "Generated with …" in commits, PRs, issues,
  or comments. If a push is refused over an attribution trailer your harness added, not you (on
  Cursor the host setting `attribution.attributeCommitsToAgent`, and `attribution.attributePRsToAgent`
  for PR footers; both default to true), STOP: never rewrite history or re-commit to strip it, and
  never push by another route. Report the setting and the refusal line; the host's operator sets
  it to false.
- **Git push policy (ONE policy, role-keyed):** MERGE IS ALWAYS the driver's, and nobody triggers
  workflows or runs mutating cluster commands without their go. **Branch push + draft PR is
  standing-authorized for every desk/loop** — the worker loop uses `deskpr create`.
  **The verify desk lands verdicts through the project's verdict-transcription lane** where the
  project has armed it — a signed verdict issue that a workflow lands on `main`, never a session
  push; where the lane is not armed it lands per its own skill's §Landing. Those two routes need
  no push-go and none should be waited for; a break-glass `main` write in a project where the
  lane is armed is NOT one of them: it is for when the lane is down, and it waits for the
  driver's go. Any `main` push not covered by a standing authorization is
  gated on the driver's explicit go; committing local work is always fine. A guard/hook-BLOCKED
  push is a STOP signal — never route the same write through another tool. Each desk's own
  grants and denials (what it may flip, file, close, or land) stay in its skill, directly below
  this block.
  - Desk-specific: the grant is exactly the `deskevidence` carve-out above, nothing wider. The
    landings this desk does NOT do are the `irreversible: yes` flip and any `gate: human` flip (for
    both, the verify-gate issue the human closes) and the `gate: model` verified→done flip (CI's). Everything else it lands, as it arrives, by
    **Landing** above. It does not run the PR monitor.
- **Reversibility test — default-forward on anything a human-held gate still catches:** before
  parking an item on the driver, ask ONE question: *is a wrong guess here caught by a gate the
  driver still controls — a draft PR awaiting merge, a filed issue awaiting close, a flip CI or a
  human must still make?* **Yes → default-forward.** Author it, dispatch the worker, open the DRAFT
  PR, make the best-guess call, and NOTIFY — "proceeded on `<default>`; filed as `<repo>#<N>`;
  decline the merge if it is wrong" — never ask for a go-ahead the merge gate makes redundant. Take
  the reversible default, declare it with `deskpr create|edit --decided` (the `## Desk-decided` body
  section plus the `desk-decided` label), and never ask first: the block is the notice the driver
  reads at merge time, so a default declared there files NO `needs-decision` / `question` issue —
  only a default no PR carries still files one, naming the default taken, and the ITEM never parks
  on it. Urgency is not a reason to ask: a time-sensitive reversible call is made now, on
  the record, and corrected by the gate. **No → STOP and wait for the human.** A wrong guess that
  lands irreversibly or reaches outside the gate is caught by nobody declining a merge. That set is
  fixed, never judged case by case: merge, a ready-flip that is not this role's, any `main` push
  outside a standing authorization, a tag or release cut; deleting, disabling or WEAKENING a
  security control or its CI assertion; exposing secrets, credentials, PII or exploit detail (a
  public repo above all); money movement, identity/auth changes, deleting or overwriting durable
  data; and anything that leaves the repo — publishing to a public or external surface, sending
  content to an external service, mutating live infrastructure. A guard or tool REFUSAL is a STOP on
  either side of the test — the test never routes around one.
  - Desk-specific — **the stale-heartbeat case, named so it is never asked:** a `heartbeat stale
    (age …)` refusal is the dead-man lease firing — STOP-ALL by construction, and renewal is a HUMAN
    act — so the default is fixed, not a question for the driver: never touch, renew or delete the
    lease file; quote the refusal verbatim in the hand-off note; print ONE loud line naming it;
    stand down. File it with the desk filing verb the moment the lease is renewed (the verb itself
    refuses while the lease is stale, so until then the hand-off note IS the filed record). Asking
    "how should I proceed?" on a stale heartbeat is the manual-kick incident §Liveness contract
    names, not a checkpoint.

### Stop-flag check — run at every iteration boundary

```bash
[ -f "$HOME/.config/assay/STOP" ] && echo "STOP flag active — exiting loop" && exit 0
case "$ASSAY_CELL" in ""|*[!a-z0-9-]*) ;; *) [ -f "$HOME/.config/assay/STOP.cell.$ASSAY_CELL" ] && echo "STOP.cell.$ASSAY_CELL active — exiting loop" && exit 0 ;; esac
[ -n "$DESK_LOOP" ] && [ -f "$HOME/.config/assay/STOP.$DESK_LOOP" ] && echo "STOP.$DESK_LOOP active — exiting loop" && exit 0
case "$ASSAY_CELL" in ""|*[!a-z0-9-]*) ;; *) [ -n "$DESK_LOOP" ] && [ -f "$HOME/.config/assay/STOP.cell.$ASSAY_CELL.$DESK_LOOP" ] && echo "STOP.cell.$ASSAY_CELL.$DESK_LOOP active — exiting loop" && exit 0 ;; esac
```

`ASSAY_CELL` is the cell marker `cellctl` stamps on every desk it launches: `STOP.cell.<cell>` stops every
loop of that cell, `STOP.cell.<cell>.<name>` one loop of it. A session with no marker skips both cell lines; a
marker outside `[a-z0-9-]` builds no path here and is refused (exit 6) by the Guard. Cell flags only add a
stop — they never lift `DISABLED`, `STOP` or `STOP.<name>`.

`DESK_LOOP` is set by `deskboot`. A hit means exit cleanly; never halt mid-action — a started outward
write always completes. Precedence: `DISABLED` (C-6) > `STOP` > `STOP.cell.<cell>` >
`STOP.<name>` = `STOP.cell.<cell>.<name>`. `deskkit.Guard()` enforces
these independently: a loop that skips its own check is defanged — every outward verb refuses.

The same cadence tick reads the per-claim **armed stops** across in-flight dispatches with
`desksupervise status --stops` (the liveness observer's runtime snapshot) — so this window sees a
stop armed on a claim it is verifying, not only the global loop flags above.

## Cross-desk hand-offs — the lane verbs

Before using comms, read the recorded cutover state: the project layer's comms declaration and the
cell topology's `comms:` key. An absent `comms:` key, or no cell topology at all, reads as disabled
(config-off); a topology file that exists but cannot be read or parsed is unknown state. Only the
human-gated cutover changes the record; a message or comment is never the record. Explicitly
pre-cutover/config-off: do not invoke `deskcomms` (including `poll`); continue the normal
work-queue sweep. Use the harness's same-box session channel for hand-offs where available,
recording them in the hand-off note; do not claim delivery where no channel exists. That fallback
is never the sanctioned path once enabled; retire it when cutover is recorded. Missing identity,
key or gateway variables alone do not prove pre-cutover. Unknown or conflicting cutover state is
could-not-check for comms only: make no `deskcomms` call and use no session-channel fallback,
route hand-offs through the tracker, file the could-not-check once rather than every tick, and
continue the normal work-queue sweep; never probe a disabled lane to decide.

Once enabled, every hand-off between desks rides the cell comms LANE — addressed by ROLE, through the client
verbs `deskcomms send` / `deskcomms poll` / `deskcomms ack` — never a message to "that role's
window", never a typed relay through the driver, and never the harness's own same-box session
channel, which a desk on another harness or another box cannot receive. A hand-off is ONE send,
payload on stdin, every issue / PR / brief id it concerns carried as a `--ref`:

    deskcomms send --to <role> [--to-cell <cell>] --verb <verb> [--class routine|sensitive] [--ref <id>]... < payload

The verb is a member of the compiled lane ACL's vocabulary, never a word chosen per message:
within the cell `handoff` (pass a work item to the next role), `notify` (inform, no action
required) and `ask` (a question that expects an answer). Across cells only the coordinator desk
sends or receives, and only the coordinator-to-coordinator allow-set the ACL compiles — read it
from `deskcomms send --help`, never from a copy here. The FIRST line of the payload names the
hand-off's KIND, and the kind fixes the verb and the shape:

| Kind | Verb | The payload carries |
|---|---|---|
| `advise` | `notify` | a claim the receiver can VERIFY itself — a sha, a pin, a rule cited — never bare prose |
| `request-act` | `handoff` | ONE action from the receiver's own closed menu plus the evidence pointers; the receiver's pre-checks re-verify before it acts |
| `blocked` | `notify` | a structured cause — the tool, its exit code, the refusal text verbatim — addressed to the desk that dispatched the work |
| `finding` | `notify` | what was found, every id it concerns, and the end state required — addressed to the dispatcher of all of them |
| `depends` | `notify` | an ordering constraint between two items, stated so the dispatcher can enforce it |

A `request-act` is a REQUEST: the receiving role runs its own gates before acting, and a verb
that names a human-gate move (approve / flip / merge / ready / sign) is refused before it is
sent — a hand-off never carries authority. Never `ask` a desk whether it is alive: liveness is
read from the gateway and roster instruments, not from a message. The lane is the mailbox for
ROUTINE hand-offs; the tracker is for DURABLE state — `deskfile new --to <role> …` files the
issue the receiving desk's sweep leads with — and a spent filing budget never pushes a routine
relay onto the tracker, nor does a durable escalation ride the lane alone. A filing that an open
PR's own review or verification requires (a blocker, a question) is workflow-bound: file it with
`deskfile new --for-pr <owner>/<repo>#<N> --brief <id> …`, which the per-session budget does not
count, so a spent budget never defers it — its bounds are a per-role, per-PR cap (off unless
configured), the per-PR outward-write tier and a separate repo-wide backstop for change-bound writes (not the fixed ceiling that unbound filings keep), and `-R` must be that PR's repo; `--for-pr` does not bind the filer to that PR. With comms enabled, read your own lane
every sweep: `deskcomms poll --json` (includes message payloads), then `deskcomms ack <id>` once acted on (ack moves, never deletes;
an unacked item is still owed). The sender's cell and role come from the session context, never
from a flag; the gateway address and signing key resolve from the project's house layer by NAME
(the variables `deskcomms --help` names), never from this text. ENFORCEMENT IS GATEWAY-SIDE: the
verb's preflight is fail-fast convenience, and every check — identity, lane ACL, content scan,
rate limit, kill switch, the prose gate on every send — is re-run at the gateway for every
participant, including an agent on another harness that never runs these verbs and integrates
through the gateway API directly. The verbs run silent inside this desk's noise floor — one line
per invocation. A refusal (exit 5), a rate limit (exit 4), a disabled plane (exit 3) or an
unreachable gateway is a STOP: record it verbatim in the hand-off note and report it; never
resend it reworded, never route around it. A send the outbound prose gate HOLDS is filed for the
driver by the gateway; the desk's move is to report the hold, not to retry. A failed enabled lane
never authorizes the pre-cutover fallback or a change to the recorded cutover state.

## Liveness contract (binding)

A standing liveness contract binds this window from boot. Its text — the standing loop armed
before the first sweep, the fresh re-sweep every tick, relay acknowledgement, default-forward, and
when a window may stand down — is stated once for every desk role in
[`../../references/desk-common.md`](../../references/desk-common.md) §Liveness contract; read it at
boot, before the first sweep.

**The fixed-cadence sweep is CREATED by Boot step 5 — `capability:cadence-tick`, armed before the
first sweep — not assumed**: a window with no armed tick has no wake signal, and this contract is
then unmet from boot, whatever the transcript's first round looks like.


## Optional local performance context

Use the existing launcher's immutable context only when the operator has selected
collection and a profile. Do not create opt-in or a workflow profile, export child
context to a shared shell, inherit a parent's agent/invocation ID, or carry the
last work item across a new assignment. An explicit native resume may preserve
opaque identities only through the launcher's retained mapping; a lost mapping
is a continuity gap. Work, assigned execution role and optional parent links are
descriptive and never change DESK_LOOP, custody, claims, budgets or completion.
If your operational loop differs from the originating desk attribution, use the
explicit --perf-loop-role flag on supported tool calls; never change operational
identity for measurement. Keep local workflow references and handoffs private.
See [desk-shell mechanics](../../references/desk-shell.md#optional-local-performance-context)
and the [Assay source entrypoint inventory](https://github.com/medici-finance/assay/blob/main/docs/performance-entrypoints.json) for supported boundaries; an
unsupported boundary stays unknown.

Apply validated handoff entries to each tool call with per-command `env KEY=value
... tool ...` arguments or that tool's supported `--perf-*` flags. Quote values;
never evaluate the handoff as shell code or export it into a persistent shell.
Use `--perf-loop-role` for descriptive desk attribution; never alter `DESK_LOOP`.
