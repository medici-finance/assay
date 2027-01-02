# The enforcement model — what the identities enforce, and what they only attribute

This page states, in precise terms, what Assay's identity separation actually *enforces* versus
what it merely *attributes*. It is deliberately written in the same voice as
[`docs/adopting-assay.md`](adopting-assay.md) §1a: it refuses to overstate the gates. Read it before you describe the segregation-of-duties property to
anyone, and before you decide how few identities a given install can run with.

The short version, unchanged from §1a: **a review posted by the reviewer App is *attribution, not
authorization*.** It names a distinct identity that is answerable for the verdict and that a plain
implementer session cannot post as. That is strictly more than a self-written checkmark; it is not
proof the review was independent, thorough, or even happened.

## The identity set, and what breaks if each is merged into another

This enumeration is grounded in the code, not in prose: the desk boot preflight
(`tools/desk/internal/deskkit/preflight.go`) applies **one** required-duty list — `requiredDuties`:
`pull_requests: write`, `issues: write`, `contents: write` — identically to *every* role App, and
refuses to run a role whose App is missing any of the three. So the question a "minimal path" answers
is never "which App needs fewer permissions" (they all need the same three) — it is **how many
distinct App identities must exist at all.**

*(Reads are the exception to "the same three, identically". They are role-scoped and sit outside
`requiredDuties`, so the boot preflight does not check them: the roles that read CI need
`checks`/`statuses`/`actions: read`, and the **reviewer** — the identity that runs `deskflip` —
additionally needs **`administration: read`** to see the required status checks of a protected
branch whose required set is not expressed in a ruleset — classic protection, or a ruleset carrying
no `required_status_checks` rule. Missing, it costs no boot; it costs every ready-flip on such a
repo, which stays could-not-check forever. See `docs/adopting-assay.md` §3 `setup-reviewer-app`,
*Required checks a ruleset does not express*.)*

| Identity | What it does | If merged into another, what breaks |
|---|---|---|
| **implementer** (the machine account / worker App) | authors branches and commits; opens PRs | Merging it with the **reviewer** destroys the product. The implementer↔reviewer split is the one load-bearing separation: the identity that writes a change and the identity that certifies it must differ. Collapse it and there is no separation left to install. |
| **reviewer** (App) | posts the correctness verdict as a distinct login the author cannot post as | See above — merging with the implementer is the collapse the whole methodology exists to prevent. Merging the reviewer with the **verifier** loses a *distinct* non-author-verification claim (see below) but keeps the load-bearing implementer↔reviewer split intact. |
| **verifier** (App, today distinct) | runs the brief's Verify table on merged main and records Evidence | Both reviewer and verifier are *non-implementers*; sharing one identity between them is a real option with a real cost — it collapses "an independent identity re-verified the merged work" into "the reviewer also ran the checks." It does **not** touch the implementer↔reviewer floor. |
| **desk / loop role Apps** (worker-desk, review-desk, verify-desk, intake, …) | drive the loops; act as their role in the audit trail | Merging these loses **per-role attribution** in the trail — valuable for the audit story, but a *different kind* of value than the implementer↔reviewer separation. Nothing structural is lost; the segregation-of-duties floor is unaffected. |

The consequence the table makes explicit: **there is exactly one merge that destroys the central
claim (implementer into reviewer), and every other merge trades attribution for a smaller identity
set without touching that claim.** Which of those attribution-for-cost trades an install may make —
in particular whether the verifier may share the reviewer's identity, and whether a single-person,
single-repo adopter is supported at all — is a human decision recorded on `#463`, not a call any
model may make.

> **A note on this enumeration versus the decision it feeds.** The install runbook already states
> (§2, *automation identity*) that the **minimum** is one machine account plus the reviewer App it
> owns, and that role-App splitting is *optional*. So the smallest identity set that keeps the
> load-bearing separation — implementer + reviewer — is, on the evidence of the code and the current
> guide, **already the documented minimum**, not a new topology to invent. What `#463` decides is
> which *further* collapses (verifier-into-reviewer; single-person single-repo) become *supported and
> tested* choices, and how the audit-trail cost of each is disclosed.

## The two layers behind the load-bearing separation

The implementer↔reviewer separation is not left to a single control. It has two independent layers,
so that a failure of one does not silently destroy the property:

1. **The forge's own refusal (first layer).** GitHub will not let a PR author approve their own PR.
   This is server-side and keyed on **PR authorship**. On the full-Apps path it is the primary guard.
   Its limits are the ones §1a records: it is *attribution* (whoever holds the reviewer credential
   holds the property), and on a setup without server-side branch protection the merge gate is
   advisory.

2. **The run-time non-author verdict assertion (second layer).** Before the desk tool posts a
   verdict, it compares the **posting identity** against the **author of the head commit** and
   refuses to post on equality — naming both identities. This lives in a *different component* (the
   desk tool, `deskkit.AssertNonAuthorVerdict`, wired into `deskpost review` / `security-review`),
   fires at a *different time* (verdict-post time, not approve time), and keys on a *different signal*
   (identity equality against the certified head, not PR authorship). That independence is the point:
   it catches the case a collapsed identity path can create, where the forge's authorship-keyed
   refusal may not fire because the certifier and the code's author are one actor on a route the
   forge does not treat as self-approval.

   The assertion is **three-state**, per the project's three-state instrument rule: poster ≠ author
   is a permit, poster = author is a refusal, and an *unreadable* head-commit author is a
   could-not-check — it falls back to the PR author (always present) and warns, never a silent pass.
   A transient inability to read the commit author must not brick the reviewer loop, but it also must
   not be reported as a cleared separation.

Removing the second layer leaves a collapsed path with no verdict-time protection at all; that
property is pinned by a test whose mutation (deleting the identity comparison) reddens the
poster-equals-author case while leaving the distinct-author case green.

## What the minimal path enforces — and what it only attributes

The honest scorecard, so no handover note overclaims a smaller install:

- **What a minimal (implementer + reviewer) path still enforces:** the load-bearing separation —
  the certifier is a distinct identity the implementer cannot post as, backed by *both* layers above.
  The run-time non-author assertion applies on this path specifically because it is the path where
  the forge's own refusal is most likely not to fire.
- **What a minimal path gives up:** per-role **attribution** in the audit trail (who-did-what across
  the loop roles), and — if the verifier shares the reviewer's identity — the *distinctness* of the
  non-author-verification claim from the review claim.
- **What no path makes true:** none of this proves a review was independent, thorough, or unbiased.
  The gate is *attribution, not authorization*. A smaller identity set is **not** claimed to be as
  strong as the full one; it is claimed only to keep the one separation the product rests on, and to
  keep it behind two independent layers rather than one.

Nothing on this page provisions an identity or changes a permission: App creation and permission
grants are admin acts and are ESCALATE-only in the runbook. This page describes the model; the
runbook installs it, and `#463` decides how small the supported floor may be.

## A different layer: WHEN dispatch happens, not WHO may certify it

Everything above is identity enforcement — who may post which verdict. The eligibility
evaluator (`statusgen --eligibility`, `docs/dependency-graph-design.md` §3.7,
graph-execution/01) is a **separate, deterministic** enforcement layer that gates *when* a
brief may be dispatched at all, computed from the declared graph (`depends:`/`gates:`)
rather than from any identity: `eligible` (no hold), `held` (excluded from Next-up — a
`gates:` edge or an unsatisfied `depends:` blocks it), or `eligible-with-notice` (offered,
with a `feathers:` edge flagged but never excluding). It runs before any reviewer/verifier
identity is even in play, and it enforces the SAME verdict everywhere it is consulted
(Next-up, the drive frontier) — a brief the board hides can never be offered by the
frontier. It is a graph-shape gate, never an authorization: it says nothing about who
certified the work, only about whether its declared prerequisites are in force.

## A third layer: WHAT evidence must exist before the model lane may release

The eligibility evaluator above answers "may this brief be dispatched at all". The
**coverage rule** (graph-execution/03; `statusgen verifyclosure --brief <stream>/<NN>` answers it for
one brief, in place of `--coverage`) answers a different, later question: once a brief reaches
`verified`, did every claim it is required to make actually resolve `pass`, at the
text and revision it is being credited for? Like eligibility it is **deterministic**: it decides from
the brief's records. It is a THIRD, independent enforcement axis: identity (who may
certify), graph shape (when work may start), and now evidence completeness (whether the
record a certification rests on actually supports it).

The job that moves briefs on (`--auto-flip-model`) asks this question again before it moves a brief
to `done`, together with everything else that state needs; it takes no stamp in a table as given. A
brief that lacks a passing check stays where it is. The question never weakens the
implementer↔reviewer separation or the eligibility gate. It adds one that neither of them asks: not
"who", not "when", but "did what was required actually happen, and does this exact text still stand
behind it".

A pass counts only when somebody who did not write the work ran the check as it reads now, on landed
code that holds the work, and when the forge confirms the account behind the record. The board, the
queue, the sign-off cards, `verifyrun --check`, `brief --check-verified` and `verifyclosure` all use that
one rule. Without the forge (`--forge`, or `--forge-snapshot <file>`) a recorded pass is "could not
check". One thing stands in for a pass: a person's sign-off on a `done` brief, which has to be on the
forge like every approval. `verifyclosure` then accepts the brief and names the checks that did not pass.

A run has to show that the work made a difference. On a brief with a yes among its risk answers, or
with a check tagged `risk-bearing`, `live`, `mutating` or `end-to-end`, the checks that owe this must
fail on the code without the work. A question that a model or a person answers cannot be asked of the
old code, so such a brief also needs one command that failed there. Without one no agent's verdict makes
it `verified`; a person's approval of the delivery does. A brief with `gate: human` and neither of the
two may become `verified` without that proof. Its sign-off card then says that no check shows that the
work made a difference, and nothing that depends on the brief starts before a person has accepted it.

**On GitLab** the read of a commit does not say who made it, and an address in a commit only names who is
meant. Who ran the checks is proven by a comment of that account, or of a mapped person, on the merge
request that delivered the work: `approve <brief> run <digest>`. The refusal prints the whole line. The
roster must bind the addresses of the service accounts in `ASSAY_GITLAB_ROLE_EMAILS`.

**What a person says on the forge.** The newest word of a person decides, and no account of an agent
outweighs a person's no, however often it repeats its own yes. A yes is read strictly and a no
generously:

- **A yes** counts on the brief's decision issue and on its sign-off card. On a pull request that
  delivered the work it counts only for a run (`approve <brief> run <digest>`), for changed checks
  (`approve <brief> check-change <digest>`) and for `unshown` and `own-brief`, each with its digest, and `own-brief` with its reason. The comment holds nothing but such lines, answers to the
  questions of a card (`accept Q1 Q2 Q5`, which the card prints complete) and the line
  `Ruling-Subject:`. The last line that the [desk tools](on-behalf-of.md) add, for whom the account works,
  is not read in what an app posted; in a comment by a person it spoils the yes, because software wrote it. Any other word beside them may be a condition, so the comment then approves nothing,
  and an earlier yes to the same thing ends. Send the line alone, in a new comment.
- **An entry of a register** that says who decided needs that person on the pull request that changes it:
  a finding that is parked (`parked-by:`), or that is resolved, narrowed or loses its ack
  (`authorized-by:`), a deploy (`authority:`, `rollback-approver:`) and a drive (`declared-by:`). The person
  approves the pull request as it stands, or comments `approve <entry> entry <digest>`; the refusal prints
  the whole line. The digest is that of the file, so a later change to it needs a new yes. The last word
  of this person counts: a request for changes ends an earlier yes, and a new yes ends the request. Anybody
  else on the roster stops the entry with a no that names it; their request for changes is about the pull
  request and not about the entry. What is on main already needs nothing. A comment or a review does not
  start the check: after the yes somebody runs the red job again, and a no after a green run is seen only
  when the job runs next.
- **A no** is every line that names the brief, a run, a change or a question and has a word in it that
  refuses: `reject`, `hold`, `stop`, `wait`, `not`, `decline`, `withdraw`, `send back` and the like, or
  `no` at its start or before `to`. What else it says does not matter, so a harmless remark can count as a no; that
  costs one more yes. On the brief's own decision issue and on its card a line that starts with such a
  word needs no name. In comments from before December 2026 the word has to start the line, and on an
  issue the line has to name the brief. The full id of a known commit is not the digest of a run or a
  change. On a pull request, and in what an app writes, a line that holds one and names
  neither the brief nor such a digest is about that commit, and does not refuse the brief. What a person writes on the issue or on the card is about the
  brief, also with such an id in it. A no that
  does not say to what holds the whole brief. It counts in the same places and on every pull request that
  delivers the brief, except a no to `lift-hold`, `delivered-by` or `relabel`: which pull requests
  deliver the brief can depend on those, so say such a no on the issue. A no stands until a person says
  yes later, and the refusal prints the line that does it.
- **A later no stops the next move**, whatever it says that it is about: the start of the work, the
  delivery, `verified`, and `done` after a sign-off. That holds for a no to a run, to changed checks or to
  a security review too. Before the sign-off, one that names a run or a list of checks by its digest is
  about that alone.
- **A linked ruling is read by people.** The `ruling:` of a brief or of a design record links to a comment.
  statusgen checks the facts: a person who may rule wrote it, from their own account; nobody edited it; it
  names the brief or the record; and since December 2026 it has the line
  `Ruling-Subject: <brief>@<revision> card=<digest or none>` with the present revision. Whoever asks for the
  ruling prints this line, so nobody has to type it. A decision record has no revision, and a brief without
  `version:` has revision 1. Any words may stand around the decision. The ruling is refused only when the
  decision itself is a no: the first word that decides, at the start of the comment or behind the name.
- **A linked ruling has to fit the act.** To withdraw a brief it says so: "withdraw", "drop", "close",
  "stop", "retire", "cancel", "abandon", "superseded" or "not needed", said of the brief. Such a ruling is no
  yes to the work, and a yes to the work or a plain no withdraws nothing. `approve <brief> withdraw` always does.
- **Conditions are a reader's job.** The full text of a linked ruling stands on the sign-off card and in
  the output of `--decision-gate`, beside the words "read whether this carries a condition". Whoever reviews
  the change that links it, or signs the work, answers for having read it. A linked question or a "yes, but
  only if" passes the program.
- **A link silences no no.** It makes the yes of a comment count for the design, and nothing else. What a
  linked comment says beside its decision is not taken for a no to work that came after it.
- **A no stands until a yes** that the program understands: an approval line, or a linked ruling whose
  decision is a yes or an option. A linked question or any other comment does not end it. The refusal links
  to the comment with the no. Where only the linked ruling ended it, it is shown beside that ruling.
- **After a ruling** a no stops the work when its first word that decides refuses, or when it says "changed
  my mind" or "on second thought". Other words of a person about the brief stop nothing before `verified`,
  because no program knows what they mean. The move, `--decision-gate` and the card show them:
  "<person> wrote on this brief after the ruling: <link>".

While one of these places cannot be read, the answer is "could not check".

**A verdict that the verifier signed in an issue** counts by its signature, and not by who put its record
on the board. The record names the issue. The gate reads it there each time: the verifier's app wrote it,
its signature fits `ASSAY_VERIFIER_PUBKEY`, nobody edited it, and every answer in it is a pass. The gate then
builds the record again from the issue and from the checks as they stood at the signed commit, and a
record that differs does not count. The verdict may leave out the digest of an output, except for a
check of class `ci`. It names no model, so it cannot verify a brief that has a risk or that a person signs off.

**Whoever wrote a brief does not verify it alone.** They chose its checks too, so before a brief is
`verified` somebody else has to have run at least one check that counts. The author is the account of the
commit that brought the page in. A run by somebody else goes on counting when the author runs the checks
again after it, on four conditions: it has a record of its own, not one that came with the conversion or stands
in a table; the check still reads the same and the run counts in full; the history and the forge show that
somebody else made it; and since then no run by anybody ended that check in anything but a pass. A mapped
person who did not write the brief can accept the runs as they are, and says why:
`approve <brief> own-brief <digest> because <reason>`, on one line, in the places where a yes to a run
counts. The refusal prints the line without the reason; another run or another revision needs a new one. A
line without a reason accepts nothing. Nor does one whose reason holds a question mark or a word from a fixed list of
conditions, requests and refusals, such as `if`, `after`, `pending`, `as long as`, `but`, `not` or `wait`. No list
knows every way to set a limit, and one in other words is not seen, so a reason sets none. The reason
stands on the board, for everybody to see. The change to `verified` keeps
who accepted it and why, and the board, the lint and `statusgen verifyclosure` show it. Where the history
names no account for the page, only an address, or the finished briefs name nobody else, nobody can be
told apart, and the lint says so in a notice.
This is asked beside the rule that whoever did the work does not verify it.

**A delivery is on the files of its brief.** A merge can name a brief and do something else. Before a brief
is `done` without a person's signature, at least one of its deliveries has to change a file that the brief
names under `files`. If the work ended up elsewhere, somebody corrects the list, or a person signs.

**Whose work a delivery is.** Everybody who made a commit of a delivery counts as one who did the work, and so
do those who opened its pull requests. If one commit names no account, it is not known who did the work.
Then no yes to a changed check, no run, no review and no security review of that brief counts, whoever gives
it.

A merge commit counts as nobody's work only when git makes the same files from its sides. That goes for a merge
inside a delivery and for the merge commit that lands it. The rule is one for open and for landed changes. Two
things have to hold. Git makes exactly the same files again from the two sides, without a conflict and without
any setting, attribute or driver, and no step of it rests on a guess that a file was renamed. And each side
was on the default branch before the delivery landed, or is judged with it. Every other merge counts like any
commit, as work of its author: one that settled a conflict or has a change of its own, one of more than two
sides, one whose sides parted at more than one commit or at none (two branches that had merged each other
before), and one that cannot be made again, for example because a part of the history is missing or git is
older than 2.38. "Could not check" never means "wrote nothing". So whoever presses the merge button did none of
the work, unless the merge commit holds something of its own.

In two cases the answer can be stricter than the rule. An older git looks for renames although it is told not
to, so where files moved it can call a merge work that a newer one calls nobody's. And in an open change, a
squash that has such a merge without an account among its parts leaves open who wrote it, which it does not
once it has landed.

A merge that is somebody's work counts with the files that it wrote itself: those that differ from what git
makes of its sides, and those on which the sides are in conflict. Where git makes nothing of the sides, or
makes the same files only by a guess or from several commits where they parted, they are the files that differ
from any side. A merge whose files cannot be read counts as one that touched every file. This decides who
changed a page or its checks, who wrote a brief, and who wrote or took away a result in a file of its own. The
rows in the table of a page are looked up line by line. What a landing did to the default branch, for example
to the files of its brief, is everything that its commits and its merge commit changed there. Inside a landed
delivery any other merge that names an account counts as work of that account in any case.

**The page of a delivered brief changes only with a review.** Its fields say what the delivery is judged by:
the files, the risk, what it depends on, its version, which merge is a part. Before `done`, every change of
such a field since the first delivery needs the approval of somebody who neither wrote it nor did the work,
or a person signs afterwards. `title`, `wave`, `effort`, `sources`, `unblocks`, `why`, `gate-why` and
`exec-tier-why` decide nothing and are free. So is a `version` that goes up: a person's yes and a handoff name
the version they were given for, and end with it. The checks have a stricter rule of their own.

**What is still open for a person is on the card.** A run can pass and still name something that a person has
to do. On a brief that a person signs off, such a run counts, and the sign-off counts only on a card that
names each of these items. A new item makes an earlier yes too old. An item ends when the
checks that it stopped have passed, or when no check rests on the run that named it any more; that somebody
closed an issue does not end it.

**Passes from before the conversion to records** are those that the first merge of the conversion
brought to the default branch. They are read from that commit, not from today's `import.jsonl`. A line
that came into the file later counts for nothing, and the lint reports it. In a stream that still keeps
its evidence in tables, a pass is judged by the accounts that wrote its rows, its verdict and its
outcome record. If one of them did the work, the pass does not count. A result that did not pass can be
taken off the page only by whoever wrote it, also when the page gets another name; when somebody else does, the pass before it does not count
again until the check has been run anew, and the lint names the change. That needs the forge too, so
`brief --check-verified` and `verifyclosure` answer "could not check" for such a stream without it.

**What only the merge of the conversion can approve** stands in its import records, and counts as long as
nobody touches them afterwards: checks that a second reader compared with the ones from before the work,
and the accounts that pushed commits which name none. Where the person who merged the conversion also did
the work, the record must name the reader. A reviewer who wrote neither the work nor a later change of
its checks must also have approved the conversion before the merge.

**When the forge does not list the merged pull requests**, a merge that git shows under the name of the
brief is enough to call the work delivered. To call it verified the list is needed in a stream of
tables, because a pull request that only its description ties to the brief may be the verifier's own.

Known limits of this rule are kept with the maintainers.

## A fourth layer: HOW MUCH an agent may do, and which gates that adds

Agentic admission (`spec/agentic-admission-v1.md`, `tools/desk/internal/deskkit/admission.go`,
graph-execution/13) asks a different question: given a subject in an owner-admitted category
of work, how much of it may an agent do right now? It answers with one of five dispositions:
`bounded-agent-work`, `supervised-agent`, `human-led`, `discovery-only`, `blocked`. Like the
two layers above it is deterministic and makes no model call. It reads hard facts and
recorded advice. It is NOT a fourth identity: it never decides who may certify, and it
leaves the reviewer/verifier separation and the eligibility gate untouched.

The admission layer has four rules:

- **Facts decide.** Advice only restricts. A failed authority or data-handling check is
  `blocked`. A failed readiness check is capped at `human-led` or stricter; a policy that
  maps one to an agent lane is refused. Unknown readiness permits at most `discovery-only`,
  and only under a separately authorized discovery grant whose read scope covers the
  subject. Every path to `discovery-only` is held to that grant, and with no covering grant
  the result is `blocked`. Calibrated advice is folded in monotonically toward `blocked`,
  so no confidence level can enlarge permission.
- **It adds gates and never removes them.** Each disposition maps to a workflow-pattern
  risk-input verdict. The work's mandatory gates are the union of that verdict's gates and
  the brief's own, so a high score cannot delete a required node.
- **Human floors stand.** `merge`, `release` and `deploy` are never an agent operation at
  any disposition.
- **There is no single score.** The result is a disposition plus reason codes. It stays
  separate from `AssayScore` and from control assurance (GEA-11).

The dispatch path can now consult it, and does so for nobody yet. `deskdispatch` and the loop
engine call one binding (`GraphBinding`, `tools/desk/internal/deskkit/graphadmission.go`,
graph-execution/14), which applies only to a cohort that somebody has configured. No command
configures one, and turning one on is a separate human decision. Until then it changes no
behaviour, and the three layers above remain the whole of what is enforced.

For a configured cohort the binding runs the same checks at four points:

| Point | What is refused there |
|---|---|
| Admit, before a reservation | A stale claim, another backend, an ineligible or changed instance, an evaluation that is no longer current, an uncorroborated or dependent principal, a disposition below the permitted lane. |
| Launch, before the run starts | The same, read again, and a second launch of one dispatch. |
| Effect, where the provider acts | The same, and any caller without a launched dispatch at the authority, an effect the node does not declare, and every human operation. |
| Accept, in the step that lands the result | The same, and a result for another head. The artifacts are kept and the work is queued to be judged again. |

A check that cannot be made is a hold that names the check and the age of its source. A node
whose output or effect target is a merge commit, a release or a deployment is asked for the human
operation of that name, whatever its effect is called, so no lane admits it to an agent.

What this does not cover:

- **An act that does not come through it.** An agent that holds a forge credential and merges
  directly is bounded by the scope of that credential, not by this layer.
- **The provider's own act.** The effect check is only as strong as the provider that makes it.
  The effect happens after the check and is not in one transaction with it.
- **The sources.** The composition that supplies the facts and the authority is trusted. The
  binding compares what they say; it does not authenticate them.

## What evidence provenance does and does not prove

Evidence provenance (`spec/evidence-provenance-v1.md`,
graph-execution/31) records, for one evidence item, who requested it, whom it represented,
which provider identity executed it, the principal accountable for it and the principals
who delegated to that one. Duty independence is then compared on those accountable
principals. Its limits:

- **Different keys, Apps or issuers are not independence.** Two duties performed under two
  keys of one principal, or by an agent whose delegation leads back to the author, are not
  independent. A shared issuer does not make two distinct principals dependent either.
- **A sponsor is not a delegator.** Being accountable for the work does not put a principal
  in every actor's lineage.
- **A bot acting for a person is not a human act.** A provider App or agent session stays
  that kind even when it represents a human.
- **A label is not proof.** The effective proof class rises only with corroborated
  dimensions. A claimed signature, a self-report or a withheld fact holds a duty that needs
  more. Nothing here verifies a signature, qualifies hardware-backed approval or threshold
  signing, or proves custody; those need separately qualified evidence.
- **Environment identity is not reproducibility.** The environment manifest digest makes
  evidence attributable and comparable. It does not show the run can be repeated.
- **No waiver.** An unsatisfied independent duty is not relaxed here. Any exception is a
  retained human decision recorded by its existing owner.

The contract is a text. No code decodes its documents: the reference decoder went with the package it
lived in, and nothing had used it. The comparison of duties (`EvaluateDuty` in `statusgen/domain`) has one
caller, the dispatch binding above, and no cohort is configured for it. What is enforced is what stands above
it on this page: who committed a run, who delivered the work, and whether the roster knows them. The decision to require more is
[DR-evidence-provenance](streams/decisions/DR-evidence-provenance.md).

## Effect recovery boundary

| Contract | Enforced boundary and attribution limit |
|---|---|
| drainloop declared-effect recovery | Before every Apply, reconcile the authoritative receipt; require durable EFFECT-INTENT (or an atomic intent/claim-generation handoff), then record completion. The adapter-specific idempotency/fencing guarantee depends on the provider's actual dedupe and ownership enforcement. Unknown outcomes hold wherever deduplication or authoritative absence cannot be enforced; stale pending generations reconcile or hold. Bypasses are only attributed, never an unconditional exactly-once guarantee. |

### GE/16 record-contract preparation

The passive Cell checkpoint and operator-incarnation contracts are not active
enforcement layers. The pure record comparison in drainloop is exercised through
an offline fake boundary; no dispatch, launch, live effect or credential path calls
it. Current operator custody, signature authentication, durable ownership and
reservation transactions, real provider fencing and restore admission remain
required implementation/qualification. Existing human gates and the whole GE/16
Verify table stand; these tests are not independent acceptance Evidence.


### GE/16 store-neutral admission seam

The Cell library now couples ownership, reservations and effect intent through the
existing coordination authority's `CellStore` transaction and adapts the existing
transactional journal with `CellJournal`. An unqualified/non-durable required
adapter refuses. `CheckEffect` is a contract for a separately enforcing provider
inside its atomic apply/dedupe boundary; a check-before-unrestricted-write wrapper
supplies no fencing guarantee. Current incarnation, authenticated capability and
independent reset/usage sources are explicit trusted ports, not installed services.

Offline tests exercise a test-only sync/rename filesystem fixture, a separate fake
provider and actual processes sharing retained intents after cache loss/restarts.
Production PostgreSQL, signing/control custody, actual provider restrictions and
legacy credential cutover remain consumer/profile qualifications. No runtime
backend or live effect path is activated. Human activation gates remain binding;
implementation tests are not independent accepted Verify Evidence.


The Cell/group ownership generation and each work-item claim generation remain
distinct. `CellState.Claims` is the existing claim authority's current per-item
record, not a second lease: `CellJournal.Generation(item)` reads that claim, and
both admission and the independent effect check require its exact original work,
attempt, Cell owner and claim generation. A current Cell tuple cannot revive a
released or transferred item claim; reevaluation identity remains separate.


The added resolution port independently fences an old writer, then proves absence
and known usage. Retirement and usage settlement commit together; unknowns hold.
Fresh attempts retain original-work charges and cannot reuse retired request
lineage. Signed request phase and the injected authority clock constrain admission
and provider checks. Full semantics live in the
[checkpoint contract](../spec/cell-checkpoint-v1.md#store-neutral-transaction-and-accounting-seam).
The concrete resolution/profile source is not installed.
