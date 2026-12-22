# Skills — assay methodology skills

The Assay methodology skills, each as `<name>/SKILL.md`. When the plugin is
installed they surface **namespaced** as `assay:<name>` — that namespacing is
deliberate: it structurally prevents a personal `~/.claude` skill of the same
bare name from shadowing the plugin one.

**Naming:** skill names follow [`docs/skill-naming.md`](../../../docs/skill-naming.md) —
kebab-case; `<role>-desk` for standing roles, `verb-noun` for actions,
`<domain>-<thing>` for project subsystems; methodology skills here are
domain-neutral, project skills carry a domain token; descriptions are triggers only.

## The methodology skills

| Skill | Namespaced as | Role |
|-------|---------------|------|
| install | `assay:install` | Turnkey installer — invoke → self-installs the whole project setup (Unix-first) |
| adopt | `assay:adopt` | Install/adopt runbook — scenario routing + PRIMITIVEs the turnkey installer wraps |
| author-spec | `assay:author-spec` | Create, adopt or revise a sufficient specification before brief decomposition |
| adversarial-review | `assay:adversarial-review` | Challenges a whole body of work (documents, product, application, methodology) for contradictions, unsupported claims and gaps; records source-checked findings in the project's register or `adversarial.md`, and never edits the reviewed text |
| author-brief | `assay:author-brief` | Brief authoring methodology (portable core) |
| cut-release | `assay:cut-release` | Cuts a versioned release and carries it to every consumer pin — four preconditions, both release runs (dry run first, then the publish) and their approvals handed to the driver as exact commands, hashes harvested only from the published `checksums.txt`, fix forward, never move a tag |
| article-craft | `assay:article-craft` | Draft or review a long-form article against its genre, evidence and intended reader’s task |
| prose-cadence | `assay:prose-cadence` | Revise rhythm and pacing while preserving the meaning and limits of the verified draft |
| system-demo | `assay:system-demo` | Storyboard or build a seekable system demonstration around one user outcome, with explicit evidence provenance |
| ask-decision | `assay:ask-decision` | Puts the pending human decisions to the driver one at a time — context, options with a recommended default, reply shape, verification — and relays each ruling back onto its issue |
| human-runsheet | `assay:human-runsheet` | Writes the acts owed to the driver — not decisions, acts only the driver can perform — as exact `! <command>` lines with why, what was done instead, and the resume step |
| session-coach | `assay:session-coach` | Reviews a session's own history and writes a three-part coaching note (what was worked on, what it cost with one cheaper routing choice, one process correction) outside any repository, never committed and never into a memory file |
| trace-path-to-live | `assay:trace-path-to-live` | Turns an objective into its prerequisite brief graph across every stream root — live status, gate, PR, claim, eligibility, critical path — and a ranked move list per owning role, rendered as one self-contained page; read-only |

Writers can also install the [standalone editorial plugin](../../editorial/README.md). The two writing skills above remain available under the `assay:` namespace for existing installations.

These are the portable, domain-neutral methodology skills every Assay bundle ships. A project
authoring its own project-local skills follows the same naming convention above and keeps them in
the repo's own `.claude/skills/`.

`ask-decision` is the one any of the five desk roles below may invoke: it is how a desk that has
accumulated human gates hands them over, one at a time, instead of narrating them. It carries the
presentation and relay contract only — the escalation-label vocabulary and the close authority stay
where they already live, in `intake-desk` and `the-desk`. It shares its rendering with the
[`assay:inbox`](../commands/inbox.md) command's `--walk` and `--html` modes, so the skill, the
terminal and the page cannot state the queue differently.

The row above is the companion for the opposite shape: not a decision the driver chooses among,
but an act only the driver can perform (a guard refusal, a scope the role's token lacks, a
permission its App must not hold, a human-only gate override). Each of the five desk roles below
points at that skill from its own escalation step; it accompanies the filed escalation issue and
never replaces it.

## The desk-role skills

| Skill | Namespaced as | Role |
|-------|---------------|------|
| the-desk | `assay:the-desk` | Coordinator desk — cadence, register discipline, cross-desk state |
| intake-desk | `assay:intake-desk` | Front door — converts inbound issues/ideas into one of five tracked exits |
| worker-desk | `assay:worker-desk` | Dispatches workers against the Next-up batch |
| review-desk | `assay:review-desk` | Reviews PRs leaving the system and flips them ready |
| pr-review-desk | `assay:pr-review-desk` | Deprecated alias of `review-desk`: a redirect stub kept for at least one release |
| verify-desk | `assay:verify-desk` | Drains `implemented → verified` with independent re-verification |

These five carry the current house methodology for running the five-desk pipeline
(`intake-desk → worker-desk → review-desk → verify-desk`, coordinated by `the-desk`). All five
are present and scrubbed for the public plugin — house repo slugs, issue numbers and names removed.
Unlike the two portable methodology skills above they still carry house-specific operating prose, so
read a skill's own `SKILL.md` before relying on its exact wording in another project.

## The worker-side role skills

| Skill | Namespaced as | Role |
|-------|---------------|------|
| pr-shepherd | `assay:pr-shepherd` | Adopts an EXISTING open PR and drives it to mergeable — merge-current, CI green, every reviewer finding addressed |

`pr-shepherd` is not a desk — it is the **worker** seat opposite `review-desk`. The desk
writes the verdict and owns the ready flip; the shepherd fixes the findings, keeps the branch
current, drives CI green, and never flips, merges or closes. Where `worker-desk` dispatches a
worker against a *brief*, a shepherd is dispatched against an *existing PR* someone else may
have abandoned. Authoring new work is neither of those — that is a brief and a fresh branch.
