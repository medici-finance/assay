# Harness-portability ruling: targets, delivery channel, degradation matrix

**Brief**: [harness-portability/03](streams/harness-portability/brief-03-target-channel-ruling.md)

**Decision input**: the [Codex capability matrix](research/codex-harness-capabilities.md)
("HP/01" below), read from documentation and earlier findings on 2026-08-08 with no live
Codex environment. This document does not re-measure anything. Each `§` number below is a
section of that matrix.

**Status**: ruled. The driver, the human who holds this decision, chose A1, B3 and C on
2026-08-16.

## What the citations show

The driver made the three decisions on 2026-08-16 in a discussion that is not public. This
document was published later. Before publication, the driver confirmed the three `RULED:`
lines on the public decision issue by approving this brief as briefed, on 2026-12-21. Each
line below links to that approval.

So the date on each line is the date of the decision, and the link leads to the later
public confirmation. The linked comment is short: it approves the brief and does not repeat
the text of the three rulings.

## What has changed since the ruling

The options, facts, recommendations and matrix below have been shortened and reworded for
publication, and one skill's name is updated. The options offered, the two recommendations
(A1 and B3) and every verdict in the matrix are the same as in the text the driver ruled
on. Two things have moved since:

- **The skills.** The matrix covers the nine skills bundled at the time. The bundle has
  changed: `dailies` and `market-intelligence` are no longer in it, and the review skill has
  been renamed. This document uses its current name, `review-desk`.
- **The Codex facts.** Later checks revised some of them. For example, `codex exec
  --worktree` can now create a worktree before a session starts, and `git add` and
  `git commit` were found to be denied under the `workspace-write` sandbox. The refusal
  ruled for `worker-desk` still applies.

For current behaviour, read the
[Codex CLI bindings](../plugins/assay/references/codex.md). That file carries the current
per-skill table and dates each later check.

---

## Decision A: target surfaces for v1

**Question**: does v1 target the Codex CLI only, the Codex App only, or both?

| Option | What it commits |
|---|---|
| A1: CLI only | v1 ships for, and is smoke-tested against, the open-source `codex` terminal tool. The hosted App is a later surface with its own ruling. |
| A2: App only | v1 targets only the managed desktop App. The terminal tool is not supported. |
| A3: both | v1 must run, and be proven, on the CLI and the App together. |

**Facts that bear on it**

- The two surfaces differ most on workspace isolation (§3.9). It was `absent` on the CLI,
  where a skill must create its own worktrees, and `supported` on the App, which manages a
  worktree per task. Git inside the sandbox (§3.8) was `partial` on both, but the App adds a
  "Create branch" button that the CLI lacks.
- Everything needed to deliver the resident rules and the skills was `supported` on both:
  the resident-rules channel (§3.1), skills discovery (§3.2), auto-trigger (§3.3) and the
  install mechanism (§3.10). Delivery therefore did not decide between them.
- The App is a hosted product. Supporting it is a separate public commitment.
- No App-specific behaviour had been checked on a live App.

**Recommendation put to the driver**: A1. The CLI is open source and installs from npm or
Homebrew. Its one hard gap, isolation, can be closed inside the method, because a skill can
run `git worktree add` itself under a full-access sandbox. The App needs its own capability
analysis and delivery design, so it should have its own human-gated brief.

RULED: A1 — Codex CLI only for v1; the hosted App is a later, separately-ruled surface (→ HP/08). — 2026-08-16, the driver, https://github.com/medici-finance/assay/issues/9466#issuecomment-7928403427

"HP/08" is the number the ruling used for that App brief. No such brief is on the
[stream board](streams/harness-portability/README.md) yet.

---

## Decision B: delivery channel

**Question**: do adopters receive the Codex artifacts by bundle install, through the OpenAI
plugin marketplace, or through both in stages?

| Option | What it commits |
|---|---|
| B1: bundle install | Adopters get the Codex artifacts from the published `assay` repository through the `adopt` flow. No third party is involved. |
| B2: marketplace | A listing in `openai-codex-plugins`, made by a public pull request into a repository OpenAI controls. |
| B3: both, staged | Bundle install first. The marketplace listing follows after publication. |

**Facts that bear on it**

- The install mechanism (§3.10) was `supported` on both surfaces, through the marketplace
  and through a git-based install pinned to a branch or tag. Bundle install therefore does
  not depend on a marketplace listing.
- A marketplace listing is a public act in someone else's repository. It has to wait for
  the publication review of the content it would list.
- Bundle install does not wait on that marketplace gate. Nothing in this stream publishes
  to the marketplace.

**Recommendation put to the driver**: B3. Bundle install depends on no third party. The
marketplace listing should be a later brief, opened only after publication, so that it
cannot run ahead of the publication review.

RULED: B3 — staged: bundle-install first, marketplace as a post-publication follow-up brief. — 2026-08-16, the driver, https://github.com/medici-finance/assay/issues/9466#issuecomment-7928403427

---

## Decision C: degradation matrix

**Question**: on the target surface, does each bundled skill run, degrade (and how), or
refuse (and why)?

**The floor.** Three guarantees never degrade:

1. **Worktree isolation.** A harness that cannot isolate an implementer refuses the work.
   It never works in a shared checkout instead.
2. **Evidence, not claims.** Verification records real command output, never a claim.
3. **The review gates.** A review verdict, the draft-to-ready flip and the merge gate are
   upheld, or the skill refuses. A gate is never silently dropped.

Gaps in convenience may degrade, and the session must say so. For example, a harness
without parallel dispatch runs a fan-out one item at a time and states that it is doing so.

The Codex CLI column is the v1 target. The Codex App column is for information only and
commits v1 to nothing.

| Bundled skill (2026-08-16) | Codex CLI (v1 target) | Codex App (information only) |
|---|---|---|
| `adopt` | runs. It needs only the resident-rules channel (§3.1), skills discovery (§3.2) and the install mechanism (§3.10), all `supported`. | runs |
| `author-brief` | runs. It writes planning text and needs no dispatch, isolation or gate. | runs |
| `dailies` | runs. Reports are generated in sequence. Any fan-out degrades to serial, stated in the session. | runs |
| `intake-desk` | runs. `gh` writes need the `danger-full-access` sandbox (§3.8). That is a precondition, not a weaker gate. | runs |
| `market-intelligence` | runs. It researches and reads, and needs no dispatch, isolation or gate. | runs |
| `review-desk` | runs. The verdict never degrades. Posting it, and the draft-to-ready flip, need `danger-full-access` (§3.8). The gate is upheld or the skill refuses. | runs |
| `the-desk` | runs. If `multi_agent` is off (§3.5), worker fan-out degrades to serial, stated in the session. The human still merges. Isolating implementers is left to `worker-desk`. | runs |
| `verify-desk` | runs. It runs the Verify table and records real command output. `gh` writes need `danger-full-access` (§3.8). | runs |
| `worker-desk` | refuses under `workspace-write`. The CLI has no built-in worktree management (§3.9), and that sandbox blocks the branch writes needed to create a worktree (§3.8). It refuses rather than implement in the shared checkout. Under `danger-full-access` it runs. Without parallel dispatch, the pool degrades to one brief at a time, stated in the session. | runs, using App-managed worktrees (§3.9) |

**Check against the floor**

- Isolation: `worker-desk` refuses when it cannot isolate.
- Evidence: `verify-desk` runs with real evidence.
- Review gates: `review-desk` and `the-desk` uphold them, and the human merges.
- The only degradation is dispatch, in `worker-desk`, `the-desk` and `dailies`. It becomes
  serial and is always stated.

RULED: C — non-negotiable floor: isolation, evidence, and the review gates never degrade (no-isolation ⇒ refuses); degrade-with-statement only for convenience gaps. — 2026-08-16, the driver, https://github.com/medici-finance/assay/issues/9466#issuecomment-7928403427

---

## Who did what

A model prepared the options, the facts, the recommendations and the draft matrix. The
driver made the three decisions. A model may not record a `RULED:` line on its own
authority, and an instruction repeated by a model does not count as a ruling.

## What follows from the ruling

- The Codex bindings and packaging target the CLI only for v1.
- The marketplace listing waits for its own brief after publication.
- The App waits for its own human-gated brief, with its own capability matrix.
- The bindings carry the matrix: they refuse rather than weaken any of the three
  guarantees, and degrade only for convenience, with a statement.
