---
name: adopt
description: >-
  Use when installing or adopting the Assay methodology into a project — "install Assay",
  "adopt the streams/briefs methodology here", "set up the board/desks", "onboard this repo
  onto Assay", or standing Assay up across several repos, or carving a subsystem out of an
  existing project into its own Assay-tracked unit. Routes to the right adoption scenario
  (green-field / existing-suite / carve-out) and holds the install PRIMITIVEs + the
  human-gate escalation points. Read the full runbook at docs/adopting-assay.md.
---
<!-- GENERATED from plugins/assay/skills/adopt/SKILL.md by deskinstall --harness cursor. Do not edit. -->

# Adopt Assay — install runbook

You are installing the Assay methodology. This skill is the operational entry; the full,
step-by-step runbook with exact commands and a Verify check per step is
**`docs/adopting-assay.md`** in your `assay` checkout. Follow that guide — this skill routes
you and holds the non-negotiables so you don't miss them.

## 1. Pick ONE scenario
- **Green-field** — a brand-new repo (or small set), no history to preserve → guide **SCENARIO 1**.
- **Existing suite** — 2+ repos that already have code/history/CI → guide **SCENARIO 2**.
- **Carve-out** — extract part of an existing project into its own Assay-tracked unit → guide **SCENARIO 3**.

If unsure between a repo split and a stream-set, do the reversible thing first (a stream-set in place),
not the irreversible one (a repo split with rewritten history).

Scenario is one axis; **harness is the other** — the method text is harness-neutral, only the
container differs. **Claude Code** → the CORE PRIMITIVEs in §2. **Codex CLI** → §5 below plus the
guide's **"Running Assay on Codex"** section (the plugin-install primitive in §2 is the Claude Code
arm and does not run there). Cursor and any other harness the guide's table covers → route by that
table.

## 2. Install the CORE PRIMITIVEs (idempotent; run each one's Verify before the next)
`install-statusgen` · `scaffold-registers` · `scaffold-streams` · `add-statusgen-ci` · `install-desk-plugin`
· `install-main-guard` · `first-board` · `setup-reviewer-app`. Full commands + Verify checks: guide **CORE §3**.

> **`install-statusgen` installs the sha256-pinned release binary** — a plain HTTPS fetch of the
> pinned asset, verified against the digest in the target's `.assay-versions` and REFUSED on a
> mismatch or on a digest that cannot be read (`<bundle>/scripts/assay-install.sh acquire`). No
> forge CLI is involved, on GitHub or GitLab. It does **not** copy `statusgen/` source. Vendoring
> is retired as a recommendation; the primitive was named `vendor-statusgen` until 2026-08-02.

**Per forge.** Five of the eight are forge-neutral (`install-statusgen`, `scaffold-streams`,
`scaffold-registers`, `install-desk-plugin`, `first-board`). `add-statusgen-ci` is per forge but
delegated whole to `statusgen init`, which writes the GitHub workflow or `.gitlab-ci.yml` from the
target's `origin` — never re-author it. The three that need a forge act are expressed per forge,
never via a forge CLI:

- **`create-labels`** — an operator act under the operator's own label-write credential, on
  either forge: `deskfleet labels --roles <the roster's role= names>` (the set is the guide's
  CORE §3 `create-labels`: `review-request`, a `raised-by:<role>` and a `to:<role>` per roster
  role, the PR-state pair), or `cellctl new --kind house … --labels-token-file <file>`, which
  ensures it on every `--roots` repo. `--check` / `cellctl check` reads it back. On GitLab,
  provisioning (`tools/create-fleet-gitlab.sh`) also creates it for the six documented roles; a
  roster role beyond those gets its rows from `deskfleet labels --roles` or `cellctl new`.
  `deskflip` creates the PR-state pair on first use on either forge. No desk role App gets
  label-write. Whether a desk role may create labels on its own stays open (#1559).
- **The reviewer grant (`setup-reviewer-app`)** — GitHub: a reviewer GitHub App; GitLab: a reviewer
  service account (`tools/create-fleet-gitlab.sh`). Both human; `deskroster preflight` reads the
  grant back.
- **`install-main-guard`** — the client hook is plain git on either forge; the server-side
  counterpart (GitHub ruleset / branch protection, GitLab protected branch push-access list) is
  human, and `repohardenguard` reads it back.

The full table, with the two-principals prerequisite per forge, is in `assay:install` (*CORE
primitives per forge*, *Per-forge prerequisites*). `gh` / `glab` are optional convenience reads
only — no primitive requires either.

> **BOOTSTRAP-SAFE GUARD (required in `add-statusgen-ci`):** the regen step must guard on
> `git status --porcelain -- STATUS.md`, **never** `git diff --quiet -- STATUS.md` — the latter can't
> see the untracked first board, so a fresh repo never generates one.
>
> **IGNORED-BOARD CHECK (`add-statusgen-ci`, `first-board`):** if the target's `.gitignore` matches
> `STATUS.md` or `docs/streams`, git refuses to stage the board and every regen run on the default
> branch fails. `statusgen init` refuses on that tree naming the rule, and `statusgen --lint`
> reports it as a PROBLEM; neither edits `.gitignore` nor force-adds. Prove it before calling CI
> installed: lint exits 0 with no ignore PROBLEM.

## 3. NEVER autonomous — STOP and escalate to a human
- **Reviewer identity** creation/install (a GitHub App, or a GitLab service account) — the identity
  that posts approvals, which a plain worker session cannot post as; a placeholder or self-minted stand-in defeats the entire mechanism.
  Claim only that (**not** "tamper-evident" — a retired overclaim): guide **§1a** has the three
  recorded reasons the stronger claim is false; "tamper-evident" and kin are retired as overclaims.
- **Repo creation** + admin/permission grants.
- **Merge to main / `git push origin main` / release tag / the first ready-flip.**
- **What may be merged without the operator.** Ask once: nothing (the default) / only records of checks
  and version pins / also low-risk changes. Say what each means and that everything else waits for them
  (`docs/what-merges-without-you.md`), and that a new installation has nothing that merges by itself
  until they set up the lane for their own Apps ("The lane in your repository" there). Prepare the command, and
  that lane's workflow file as a draft pull request; the App, its key and the variables are theirs. No answer means nothing.
- **git history rewrite** (`filter-repo`) for a carve-out.
- **Private-repo CI auth** (`GOPRIVATE` / cross-repo checkout token).

Hand the human the exact values (identity name + permissions, repo slug + module path, etc.), wait for
confirmation, and never fabricate the outcome. The agent authors branches and opens **draft** PRs only.

## 4. Prove the install
Walk ONE trivial seed brief across the FULL lifecycle — `todo → in-progress → implemented → verified →
done` — so the desks, the board, the reviewer identity, and the human-merge gate each fire exactly once
(guide's "hello-world loop"). If that completes, the machinery works.

## 5. Codex CLI — the second-harness install arm

Same method, different container. The guide's **"Running Assay on Codex"** section owns the exact
commands and the per-step Verify; hold these non-negotiables:

- **Not the plugin commands.** The §2 plugin-install primitive is the Claude Code arm. Codex CLI has
  its own plugin/marketplace arm (demonstrated end to end on codex-cli 0.154.0) and a plain
  file-placement arm — pick per the guide's Codex §1, never by transplanting Claude commands.
- **File-placement arm copies BOTH directories**: `plugins/assay/skills/` into the adopter repo at
  `.agents/skills/` **and** `plugins/assay/references/` as its sibling — the bodies'
  `../../references/*.md` includes go dead if only `skills/` is copied.
- **Resident rules travel in `AGENTS.md`, not a hook.** Install the bundle's generated fragment
  `plugins/assay/codex/AGENTS-assay.md` into the adopter repo's root `AGENTS.md` — append it, or drop
  it in as an `@`-include. It is GENERATED from the single resident-rules source (`harnessgen
  resident`, byte-checked in CI): never hand-edit it, never retype the rules into your own file.
  Mind the composition cap — Codex truncates the combined `AGENTS.md` (32 KiB by default), so a long
  existing file can silently push the method's rules past the cut. Verify the way the guide's Claude
  side does: start a session and ask it to state a resident rule without being handed the text.
- **The dispatch-config step is part of the install** (guide Codex §3 + the binding file): which
  subagent tools a Codex session gets is decided by harness settings and the model, and has changed
  between CLI versions. The per-session concurrency cap bounds the pool: a spawn past it is refused,
  not queued (read from codex-cli 0.172.0 source), so a desk pool wider than the cap holds the excess
  item until a slot frees, and a cap of 1 serializes the pool. Exact config keys live in the binding
  file, not here. The non-negotiable is the *stated* degradation: where parallel dispatch is
  unavailable, the fan-out runs serially, one item at a time, and says so in session — never
  silently.
- **Sandbox floor.** Under the default `workspace-write` sandbox, branch/ref writes and network are
  blocked, so skills that must create isolated worktrees or write to the forge REFUSE rather than
  half-run. That refusal is correct behaviour — do not work around it; those windows need the
  full-access sandbox posture the guide names.
- Per-skill posture — `runs` / `degrades` / `refuses` — is canonical in
  [`plugins/assay/references/codex.md`](../../references/codex.md). Read it there; never reproduce
  the table.

## Carry the honest framing
The board is *derived from agent-authored artifacts with linting + independent re-verification* — **not**
measured from ground truth. When you report what you installed, claim the weaker true thing.
