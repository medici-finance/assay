# Adopting Assay — install runbook for an LLM agent

There are two ways to install Assay, easiest first **when the shape matches**:

1. **The turnkey `assay:install` skill (recommended for Claude Code, on GitHub or GitLab).** Add
   the plugin, invoke one skill, and it self-installs the whole setup, stopping only at the
   human-gated steps.
2. **The manual runbook (further down).** The full step-by-step PRIMITIVEs and three adoption
   scenarios that same skill wraps. Reach for it directly for a carve-out, a multi-repo suite, or
   any non-standard boot — and it is the ground truth the turnkey path delegates to.

**One install flow, two forge profiles.** Acquiring the pinned binaries (a plain HTTPS fetch
verified against `.assay-versions` — no forge CLI on either forge), the `statusgen init` scaffold
(which writes the CI half matching the target's forge: a GitHub workflow or a GitLab pipeline, and
neither when the forge cannot be resolved), the registers, the board and the desk verbs are the
same on GitHub and GitLab. What is still GitHub-shaped in THIS file is the per-forge half of
identity and protection — GitHub Apps, rulesets and their bypass lists, and the GitHub examples of
the human's settings-page acts. The GitLab half of exactly those — service accounts in place of
Apps, protected-branch push-access lists in place of ruleset bypass, the runner, the CI/CD
variables — is [`docs/adopting-assay-gitlab.md`](adopting-assay-gitlab.md); the two files are
the per-forge halves of one flow, and a GitLab adopter reads both. `gh` and `glab` are optional
convenience CLIs on their own forge and no install step requires either (see the `assay:install`
skill, *Optional forge CLIs*). **Cursor has no `/plugin` path**: it has its own plugin
marketplace route and a versioned copy-skills route; see [Running Assay on Cursor](#running-assay-on-cursor--a-second-first-class-harness). **Codex has
no Claude `/plugin` path either**, and its resident rules travel in `AGENTS.md` rather than a
session hook; use [Running Assay on Codex](#running-assay-on-codex). **Native
Windows** follows [Windows adopters](#windows-adopters) at the install step (release assets, or
a from-source pin).

### Pick the path that matches the adopter

| Forge | Harness | OS | Start here |
|---|---|---|---|
| GitHub | Claude Code | macOS / Linux | Turnkey `assay:install` below |
| GitHub | Claude Code | native Windows | Turnkey skill **plus** [Windows adopters](#windows-adopters) (channel E release, or channel D source) |
| GitLab (any edition you will actually run) | Claude Code | macOS / Linux | Turnkey `assay:install` below for the forge-neutral half (acquisition, `statusgen init` writing `.gitlab-ci.yml`, pins, instruction-file bindings) **plus** [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md) for the GitLab half (tier, service accounts, protected branch, runner, CI/CD variables) — read its tier ladder before provisioning anything. No `gh` and no `glab` needed. |
| GitLab | other harnesses | any | [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md) for the GitLab half, then this file for CORE and the harness row below |
| GitHub or GitLab | Cursor (IDE or `cursor-agent`) | any | [Cursor section](#running-assay-on-cursor--a-second-first-class-harness): versioned copy-skills + `references/` (pins a release), or a Cursor team-marketplace import (follows a branch) |
| GitHub or GitLab | Codex (CLI) | any | [Codex section](#running-assay-on-codex): skills into `.agents/skills/`, the `AGENTS.md` fragment, the dispatch config step; not the Claude `/plugin` commands |

A Windows + GitLab + Cursor boot is a **real combination**. It is three documented arms, not
"unsupported." What it is *not* is the three-line Claude marketplace install.

## What adopting Assay actually costs — read this before "three commands"

The turnkey path above is three shell lines, but the *setup it drives* is not free, and the cost
falls almost entirely on **identities**, not commands. State it plainly here so a reader learns the
true shape on this page and not at step four:

| What you must provide | Minimum | Why |
|---|---|---|
| **Principals** | **2** — one human, one automation | The human merges and rules on gates; the automation identity is what the fleet runs *as*. They must be distinct (the two-principals prerequisite; GitHub Apps or GitLab service accounts for the automation side). |
| **GitHub App identities** | **the implementer identity + a separate reviewer App** | This one pair is **load-bearing and non-negotiable**: the identity that *writes* a change and the identity that *approves* it must be different, and the forge will not let a PR author approve their own PR. Everything else is attribution, not separation — see **§1a** and [`docs/enforcement-model.md`](enforcement-model.md). |
| **Supported platform** | **GitHub** (this file's identity half); **GitLab** (its identity half is [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md)) | The install flow is shared; this page's identity and protection half is GitHub-shaped (Apps, rulesets). GitLab substitutes service accounts for Apps. Self-managed Community Edition is not the same as gitlab.com Free — read the GitLab doc's edition + read-back rules before claiming controls. |
| **Supported harness** | **Claude Code** (turnkey plugin); **Cursor** (copy-skills); **Codex CLI** (copy-skills + `AGENTS.md` fragment + the dispatch config step) | Desk CLIs are harness-neutral. `/plugin marketplace add` is Claude Code only — Cursor's plugin route is a team-marketplace import that follows a branch, and Codex's is its own `codex plugin marketplace` surface. Codex CLI's default `workspace-write` sandbox makes the implementer skills **refuse**; see the [Codex section](#running-assay-on-codex). |

**Per-App scope cost.** Every role App you *do* create must carry the **same three write duties** —
`pull_requests: write`, `issues: write`, `contents: write` (`requiredDuties`; see *The required duty
set* in §3 `setup-reviewer-app`). GitHub offers no narrower toggle, so "a reviewer that can only
comment" is not a provisionable thing; the boot preflight refuses a role missing any of the three.
On top of those three the **reviewer** App carries *role-scoped reads*: the CI-read trio, and
**`Administration: Read-only`**, without which `deskflip` cannot read the required status checks of
a protected branch whose required set is **not expressed in a ruleset** (classic protection, or a
ruleset carrying no `required_status_checks` rule) — and no PR on such a repo is ever flipped ready.
See *Required checks a ruleset does not express* in §3 `setup-reviewer-app`.

**Is there a smaller — "minimal" — supported path?** The larger fleet splits the machine identity
into per-role Apps (worker / verifier / desk / loop) for a per-role **audit trail**; that split is a
*decomposition, not a requirement* (§2, *automation identity*). The floor that keeps the product's
central claim is the implementer↔reviewer pair above. **Which further collapses are supported —
whether the verifier may share the reviewer's identity, and whether a single-person, single-repo
adopter is a supported configuration at all — is a live human decision (`medici-finance/assay#463`),
not yet settled.** Until it is ruled, this guide documents the true cost of the full path honestly
and does **not** publish a collapsed identity topology as "supported": doing so on a guess is exactly
what would put the segregation-of-duties claim at risk. What the run-time tooling *already* enforces
on any path — including a collapsed one — is described in
[`docs/enforcement-model.md`](enforcement-model.md).

## Fastest path — the turnkey `assay:install` skill (Claude Code, GitHub or GitLab)

For a **Claude Code** install on GitHub or GitLab, the fastest coherent boot is three steps: add
the plugin from the marketplace, install it, then invoke the installer skill. A GitLab adopter
also walks [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md) for the GitLab half the skill
hands back (identities, protected branch, runner, CI/CD variables). Cursor, Codex and from-source
Windows pins skip this block and use the chooser above.

```text
/plugin marketplace add medici-finance/assay
/plugin install assay@assay
```

For a writing project, select [the editorial plugin](../plugins/editorial/README.md) instead. It installs the writing skills independently and uses the `editorial:` namespace.

For methodology setup, invoke **`assay:install`** (the `install` skill, surfaced namespaced once the plugin is
installed). It self-installs the whole setup, driving each step itself and stopping only at the
never-autonomous escalation points below.

**Prerequisites.**

- **Claude Code**, with the plugin installed (the two `/plugin` commands above).
- **`curl` and a sha256 tool** (`sha256sum`, `shasum` or `openssl`) — the skill fetches the
  pinned statusgen release over HTTPS only (a non-HTTPS URL or redirect is refused) and verifies
  it against `.assay-versions`.
  **No forge CLI**: neither `gh` nor `glab` is needed, on either forge.
- **macOS, Linux, or native Windows.** The statusgen binary acquisition is Unix-first via that
  HTTPS fetch; on a **native Windows** host follow the **[Windows adopters](#windows-adopters)**
  section — the pinned `statusgen-windows-<arch>.exe` is acquired through the PowerShell
  bootstrap + Go-native `deskinstall` path (same sha256-verify-or-refuse control; a
  `deskinstall` built from this tree also refuses any asset whose build attestation does not
  verify — see that section), with the SessionStart-hook `bash`+`jq` workaround and the not-CI-proven caveat stated there.

**What the skill does** — it DELEGATES every PRIMITIVE and every human-gate to the manual runbook
below; the two are **one story with one mechanism**, not two implementations:

- **Detects + confirms the target repo** — names the absolute target path and detected `os-arch`
  back to you, and writes nothing until you confirm.
- **Scaffolds** via `statusgen init` — emits a lint-clean `docs/streams/` tree, the registers, and
  a bootstrap-safe CI half for the target's forge (a GitHub workflow or `.gitlab-ci.yml`).
- **Acquires a version-PINNED, sha256-verified statusgen binary** — the tag resolved from the
  plugin↔statusgen pairing in `plugins/assay/paired-versions.yaml`, **never** `latest`; the
  expected digest is read from the pin file only; a hash mismatch — or a digest that cannot be
  read — is a hard **REFUSE**, not a warning, so no unverified bytes are ever installed. It does
  this BEFORE the scaffold, since the scaffold is `statusgen init`.
- **Rehearses first** — `assay-install.sh rehearse` runs the autonomous half end to end against a
  scratch copy of the target (nothing written, pushed or opened) so a broken step shows before
  anything touches the repo.
- **Wires CI + the main-guard** — confirms the two-half single-writer workflow and the client-side
  commit guard rather than re-authoring them.
- **PROVES the install** — `statusgen --root <target> --lint` exits **0** and `statusgen --version`
  prints the **pinned tag**; if either check fails it reports the install **not proven** and stops,
  never a fabricated success.
- It is **idempotent**, REFUSES-not-clobbers an already-adopted repo, and opens **draft** PRs only.

**Three human-escalation points the skill stops at** — it hands you the exact values and waits,
never fabricating the outcome:

- **Private-repo CI auth** — the release-download token / module-privacy env a private repo's CI
  needs.
- **The reviewer identity** — creation + installation of the separate review identity a worker
  session cannot post as: a GitHub App, or a GitLab service account (attribution, not
  authorization — see **§1a** below).
- **Any write to `main`** — merge, `git push origin main`, the release tag, and the first
  ready-flip are the human's; the skill only opens draft PRs.

**When to skip the turnkey path** and walk the manual runbook below instead: a carve-out, a
multi-repo suite, or any non-standard boot. `assay:install` is the turnkey wrapper over the
runbook, not a replacement for it — the runbook is the ground truth it delegates to.

---

# The manual runbook

**Audience: an AI coding agent (Opus-class) that will EXECUTE these steps.** Human-readable
second. The guide is a runbook, not an essay: numbered imperative steps, exact paths and
commands, a **Verify:** check under each step, and explicit **ESCALATE** callouts where a step
crosses into human-gated territory (App creation, repo permissions, merge/push, history rewrite).

Three adoption scenarios, each composing the same install PRIMITIVEs defined in **CORE**:

1. **Green-field** — a brand-new repo (or small set of new repos) with no history to preserve.
2. **Existing suite** — Assay across two or more repos that already have code, history, and CI.
3. **Carve-out** — extract part of an existing project into its own Assay-tracked unit.

## How to use this guide (agent)

1. Read **CORE** fully — it defines what Assay is, the component inventory, and the named
   PRIMITIVEs (`install-statusgen`, `scaffold-streams`, `scaffold-registers`, `add-statusgen-ci`,
   `install-desk-plugin`, `configure-roster`, `create-labels`, `install-main-guard`, `first-board`,
   `setup-reviewer-app`) that the scenarios reference rather than re-explain.

   > **Renamed** (`vendor-statusgen` → `install-statusgen`). The old name encoded
   > the wrong default. Vendoring the source is no longer recommended in any scenario.
2. Pick the ONE scenario that matches the situation and follow it top to bottom.
3. Never skip a **Verify:** — each proves a PRIMITIVE landed before the next depends on it.
4. At every **ESCALATE** callout, stop and hand the named values to a human; never fabricate the
   outcome (a faked reviewer App or a self-granted permission defeats the mechanism it installs).
5. Carry the honest framing (CORE §1): the board is *derived from agent-authored artifacts with
   linting and independent re-verification*, not *measured from ground truth*. Claim the weaker
   true thing.

## Prerequisite: two distinct principals — the automation's, and yours

Before any step below, make sure **two distinct principals** exist on your forge and that you can
act as the second. The invariant is forge-neutral; the mechanism is not — on GitHub the automation
side is a machine account and its GitHub Apps, on GitLab it is a set of group service accounts
(provisioned per [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md) §1–§2). The per-forge
table, and the forge-qualified roster entry each principal produces, are in the `assay:install`
skill (*Per-forge prerequisites*); the entry grammar itself is defined once in
[`docs/streams/forge-neutral/identity.md`](streams/forge-neutral/identity.md). This section walks
the GitHub half:

1. **The automation account** — the identity the fleet *runs as*: it authors PRs, pushes branches, runs CI, mints the reviewer-App token, and posts App reviews. In a solo setup this is one machine account plus the reviewer GitHub App it owns; in a larger setup, the set of role Apps. Everything an agent does, it does as this identity.
2. **Your human account** — a *separate* personal GitHub account that is **you**, and whose credentials the automation never holds. It does the things only a human may: it is the `ASSAY_BLESS_LOGIN` (the authorization half of the trust gate — `configure-roster`), it posts the sign-off on a `gate:human` brief, it decides which public repositories the desk may write to (the `:public` allowed-repos entry), and it clicks **merge**.

**Why this is not optional.** Assay's gates separate *proposing* work (the agents) from *authorizing* it (a human). That separation is only real if the two are different principals on the forge. If the fleet runs as the same account that blesses, approves, and merges, the automation can bless, approve, and merge its *own* work — every human gate becomes self-satisfiable and the model is theater. Under one shared identity, bot-vs-human is undecidable: a verdict, a 👍, or a merge attributed to that account attributes to *both* (§1a). The human account is precisely what the automation must be unable to act as — that is what makes "a human approved this" a claim the fleet cannot forge.

**What it does *not* buy you** (the honest weaker claim, §1a): two accounts give you *attribution*, not enforcement — on a free/private plan the merge gate stays advisory until branch protection is on (public repos unlock it). Two accounts are the necessary floor, not the whole control.

> The reviewer **GitHub App** (`setup-reviewer-app`) is part of identity (1), the automation side — it makes a *review* attributable. It is **not** your human account and does not replace it: an App reviews, a human authorizes. Keep both.

## Human-gate quick reference (never autonomous)

| Act | Why it's human-gated | Where |
|-----|----------------------|-------|
| Reviewer GitHub App creation + install | Mints an irreversible public identity + grants repo perms; the bot login is what makes a review **attributable to an identity the author cannot post as** — attribution, not authorization (§1a) | CORE `setup-reviewer-app`, §1a |
| Choosing the roster VALUES — blessing authority, trusted logins, allowed repos | Names who the tools obey; `ASSAY_BLESS_LOGIN` is the authorisation half of the trust gate and must be a human. Writing the file is autonomous; picking the identities is not | CORE `configure-roster` |
| Repo creation + admin/collaborator grants | Irreversible public act; permission model is the distribution boundary | Scenario 3 §3a |
| Answering "What may be merged without you?" | The operator's own decision; the default is nothing. Agents ask and prepare the command | [`what-merges-without-you.md`](what-merges-without-you.md) |
| Merge to `main` / `git push origin main` / release tag / first ready-flip | The deploy/merge gate; agents open **draft** PRs only. The scaffolded CI's own push of the generated board is not an agent act; it and the other narrow automated writes are listed in [`autonomy-control-matrix.md`](autonomy-control-matrix.md) | CORE §4, every scenario |
| git history rewrite (`filter-repo`) for a carve-out | Destructive + irreversible; a squash loses the audit trail | Scenario 3 §3a |
| Private-repo CI auth (`GOPRIVATE`, cross-repo checkout token) | Credential provisioning | Scenario 2 §3 |

## Human post-install checklist — what you must do after `assay:install`

The skill does the autonomous parts — it scaffolds streams + registers, acquires the pinned
statusgen binary, wires CI, installs the plugin, and opens **draft** PRs — but it **STOPS at every
act that mints an identity, grants a permission, or authorizes a merge**. Those are yours, and the
skill cannot fake them without defeating the mechanism it installs. Here is the ordered list, so a
finished `assay:install` run hands you a checklist rather than the impression that nothing is left:

1. **Provision the two principals.** The automation identity the fleet runs as, and your own
   **separate human account** — the two are the trust boundary the whole model rests on. See the
   **two-principals prerequisite** (§2 `automation identity`); this checklist does not re-explain it.
2. **Create + install the automation identities** — on GitLab, the service accounts, protected
   branch and labels of [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md) §2 take the place of
   everything in this item; on GitHub, the **GitHub Apps** (creation, key-gen, and install are
   repo-admin-only):
   the **reviewer App** (`pull_requests: write`, `issues: write`, `contents: write` — the three
   write duties the desk tools' boot preflight requires of **every** role, see
   `setup-reviewer-app` in §3 — plus `checks`/`statuses`/`actions: read` so it can read CI to gate
   on it, plus **`administration: read`** so `deskflip` can read the required checks of a protected
   branch whose required set is not expressed in a ruleset; if you run the full desk pipeline, grant those same three
   read scopes to the worker + desk Apps, never to a verifier / inbound-lane App, and grant
   `administration: read` to the desk App too); an **auditor App** *only if you run
   `repohardenguard`* (`Metadata: read`, `Contents: read`, `Administration: read`, and **no write
   permission of any kind** — a dedicated READ-ONLY identity for the hardening-checklist reads;
   the rows GitHub shows only to a write-capable caller — `security_and_analysis.*`, a ruleset's
   `bypass_actors` — report `could-not-check` under this identity and are re-run by a repository
   admin, and the grant is **never** widened to make them readable); the **board-writer App**
   *only if you turn on branch protection* (`contents: write`
   only, added to the ruleset bypass — §3 `add-statusgen-ci`); and the **automation identity** the
   fleet runs as. For **each** App: generate the private key (PEM), store it at the config-home
   (`~/.config/assay/`, mode `0600` — the auditor's is `auditor-app.pem`) — **never in the repo
   tree or a committed env file** — install the App, and record its App ID + install IDs where the
   token minter reads them. The auditor is **not** added to any `--raised-by` attribution role —
   it never files. See the §2 App inventory rows and `setup-reviewer-app` for the per-App detail.
3. **Choose the roster VALUES** — naming who the tools obey is a human act, never autonomous: the
   **bless login** (must be your human account), the trusted logins, the allowed repos, and the
   risk-path triggers. Write them to the config-home roster file **and** set the org/repo Actions
   variables for the CI reporting half. The desk binaries read the config-home file **only**, never
   the environment (§3 `configure-roster`, failure mode 1).
4. **Set the repo/org variables + secrets.** Actions **variables** = the roster values for the
   reporting half; Actions **secrets** = the App private key(s) the workflows mint tokens from, plus
   any private-repo CI auth. **Never put a PEM or a token in the repo tree** — a committed key is a
   published key. (GitLab: the CI/CD variables `STATUSGEN_PUSH_TOKEN` and `STATUSGEN_ROSTER_ENV`,
   [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md) §2c and §2e.)
   **And answer one question: what may be merged without you?** *Nothing*: you merge everything
   yourself; this is the default. *Records and version pins*: reviewed records of checks and confirmed
   version updates are merged by themselves. *Also low-risk changes*: that, and changes that meet every
   point of one fixed definition; it needs the fleet and does nothing more without it. Everything else
   waits for you. **A new installation has nothing that merges by itself**, so until you set up
   [the lane for your own Apps](what-merges-without-you.md#the-lane-in-your-repository) every answer means
   *nothing*; you can answer in advance.
   [`what-merges-without-you.md`](what-merges-without-you.md) has the command to set or
   change it, and what is not there yet on GitLab.
5. **Branch protection (recommended-but-optional) + board-writer bypass.** If you enable protection
   on `main`, add the board-writer App to the protect-`main` ruleset bypass **and** — separately —
   to any required-check ruleset (e.g. a leak-sweep); bypassing one ruleset does not bypass another.
   Within one ruleset the bypass is **ruleset-wide**: GitHub lets a bypass actor skip every rule
   in that ruleset, so the App also bypasses any required status check that ruleset carries (a
   leak-sweep included). Its pushes to `main` are not gated by that check. Record that as an
   accepted exposure, and keep it bounded: grant the App `contents: write` only, and use it only
   for the generated board push. Optionally, run the same sweep on every push to `main` as well:
   it cannot block the App's push, but it shows you anything that push carried past the check.
   Then **confirm the ruleset actually lists the App** — a workflow can pass YAML review yet be
   rejected at runtime by a ruleset that never got the bypass (§3 `add-statusgen-ci`). (GitLab:
   the protected branch's push-access list naming the board-writer service account, which
   `tools/create-fleet-gitlab.sh` sets and reads back.)
6. **The ongoing human gates — not one-time.** The ready-flip is the desk's, but the **merge** (except
   what your answer in item 4 allows, once something follows it), the
   **push to `main`**, the **release tag** and any **history rewrite** are yours *every time*, not
   just at install. So is the decision to add a public repository to the allowed-repos set with
   the `:public` token (an instance-visible `internal` repository takes the `:internal` token
   instead, and is gated like a public one; the write gate tolerates a `:public` mislabel on
   it, but that label over-ranks the repository as a verifier cross-repo source and is
   reported as drift, so change it to `:internal`): it is a one-time, repository-scoped
   authorization that only you make,
   and a repository you have not listed stays refused. The quick-reference table above is the
   standing list.
7. **Optionally acquire the desk-tools.** If you run the automated desk pipeline, install the pinned
   desk-tools binaries — see the **desk-tools acquisition** (`install-desk-tools` in §3). Without
   them the desk skills fall back to raw `gh`/`git`; with them you get the guards, write-budgets,
   and roster/trust gates.

---

# CORE

*The foundation. The three scenario sections compose the named **PRIMITIVE**s defined here —
install them once, reference them by name.*

## 1. What Assay is (read before installing)

Assay is an operating model for running fleet-of-agents software work behind machine-checkable
gates. Four load-bearing parts: **briefs** (self-contained scope-and-DoD units with typed
dependencies, a risk-derived review gate, and executable checks — `docs/brief-template.md`);
**registers** (append-only FINDINGS / INTAKE / RETRO logs with tombstone-not-deletion and enforced
sequence-contiguity — `docs/registers.md`); a **lifecycle** (`todo → in-progress → implemented →
verified → done`, where `verified` is a distinct step a *non-implementer* runs — `docs/lifecycle.md`);
and **`statusgen`**, a repo-agnostic Go tool that is the **single writer** of the generated
`STATUS.md` board and computes a Next-up work queue. Around it sit the methodology's **loop roles** —
brief authoring, fan-out dispatch, PR review, post-merge verification, and desk coordination. The
public bundle ships two portable, domain-neutral skills (`assay:adopt`, `assay:author-brief`) plus a
growing set of desk-role skills carrying the *current house* methodology for those loop roles
(`assay:the-desk`, `assay:intake-desk`, `assay:batch-fanout`, `assay:review-desk`,
`assay:verify-desk` — see `install-desk-plugin`); an adopting team may run those as-is, fork them, or
author its own project-local equivalents instead. There
is also a **separate review identity** — a GitHub App whose bot login an author cannot post as
(attribution, not authorization; `setup-reviewer-app` in §3). Read **§1a** before you describe that
property to anyone; it is narrower than it sounds.

**The honest framing you must carry (do not overclaim):** the board is *derived from agent-authored
artifacts with consistency linting and independent re-verification* — **not** *measured from ground
truth*. `statusgen` parses markdown written by the same agents whose work it reports; it checks
internal consistency (sequence gaps, missing evidence, unresolved findings, malformed gates) and is
backstopped by adversarial spot-verification. The value is that drift, missing evidence, and register
tampering become *machine-visible* — not that agents become trustworthy. When you describe what you
installed, claim the weaker true thing.

## 1a. What the review gate actually gives you — say this, not more

This guide used to call the gates **tamper-evident**. They are not, so that
word is retired here — soften the
language and publish the honest weaker claim. Retire these phrases — *"tamper-evident"*,
*"cannot be forged"*, *"impossible to self-certify"* are all out; they overclaim.

**Say this:** *approval is posted by a separate identity the author cannot impersonate.*

That is a claim about GitHub App attribution, and it is true. Stronger claims are not. Three
recorded reasons:

- **A worker can mint the App token.** If an implementer session can mint the reviewer App's
  token, it can drive approve → ready-flip → merge on its own PR. The identity is genuine; the
  separation is not. Attribution is a property of the credential, and whoever holds the
  credential holds the property.
- **The merge gate is advisory, not enforced.** On a plan or setup without server-side branch
  protection, nothing on the server requires a merge to wait for the verdict. The App approval
  is always **attribution**, never **authorization**, and conflating the two is the actual
  defect.
- **Bot-vs-human is undecidable under one shared identity.** When agents and a human act
  through the same account, no downstream check can tell which one acted. A verdict attributed
  to that account attributes to *both*.

**What survives all three, and is the thing worth installing:** a review posted by the App is
*attributable* — it names a distinct identity that is answerable for the verdict, and a plain
worker session cannot post as it. That is strictly more than a self-written checkmark, which is
what most fleets have. It is not proof the review happened, was thorough, or was independent.

**When you install this, report it in those terms** — a stronger sentence in a handover note is
the failure mode the ruling exists to stop.

**Hardening once the repo is public.** The gate gets stronger by *other* means than better
adjectives, and those are the items to schedule rather than assert: make the shared machine
account **read-only** so it cannot merge or push; add **CODEOWNERS** so review by
the owning identity is required by the server rather than by convention; and note that going
public is itself what *unlocks* branch protection on a free plan, turning
the advisory merge gate into an enforced one. Branch protection is **recommended but optional**;
if you turn it on, the push-to-main board regen can no longer commit `STATUS.md` directly and
needs a dedicated **board-writer App** to push past protection — see §3 `add-statusgen-ci`. None
of these is done. Until they are, the honest sentence above is the whole of the claim.

## 2. Component inventory

| Component | What it is | Comes from (`assay`) | Lands in target repo |
|---|---|---|---|
| **statusgen** | Go module (stdlib + `yaml.v3`): generates `STATUS.md`, computes Next-up, lints sources | a **release binary** built from `statusgen/` | **no source in your repo** — a `.assay-versions` pin plus the installed binary on `PATH` |
| **statusgen CI** | Two-half workflow: PR-side `--lint`, main-side regenerate-and-commit | **not shipped** — house-specific CI you author yourself to the shape in §3 `add-statusgen-ci` | `.github/workflows/statusgen.yml` (you write it) |
| **streams layout + templates** | `docs/streams/<stream>/README.md` (frontmatter + brief table) and brief-v1 files | `docs/brief-template.md`, `docs/brief-rules.md`, `examples/adopter-scaffold/` | `docs/streams/<stream>/` |
| **registers** | Append-only FINDINGS / INTAKE / RETRO logs | `docs/registers.md`; scaffold's `findings/` and `intake/` (the board job writes `FINDINGS.md` and `INTAKE.md` from them) | `docs/streams/{findings/,intake/,RETRO.md}` |
| **mistake-proofing discipline** | Normative rules for the *devices* — how a check/gate/guard/scaffold is classified and kept honest (D1-D7), plus the brief-authoring rules (B1-B10) | `docs/mistake-proofing.md` — adopt it incrementally in the value-per-cost order of its **§5 adoption ladder**, which is the on-ramp | reference only — no file lands; the rules bind the checks you write |
| **methodology skills / plugin** | The two portable methodology skills (`assay:adopt`, `assay:author-brief`) plus the desk-role skills for the five-desk pipeline (`assay:the-desk`, `assay:intake-desk`, `assay:batch-fanout`, `assay:review-desk`, `assay:verify-desk`), namespaced `assay:<name>` | `.claude-plugin/marketplace.json`, `plugins/assay/` — see `install-desk-plugin` | installed via `/plugin`, cached under `~/.claude` |
| **desk-tools** | The desk-role **binaries** (`deskboard`, `deskpr`, `deskevidence`, `deskfile`, `deskpost`, …) the five desk-role skills drive as their **primary** path — they carry the guards, write-budgets, and roster + trust gates. **Optional-but-recommended**: without them the desk skills fall back to raw `gh`/`git` (works, but loses the guards). Acquired as a pinned, sha256-verified tarball — the **same mechanism as statusgen** | a **release tarball** (`desk-tools-<platform>.tar.gz`) from the same release as statusgen — see `install-desk-tools` | **no source in your repo** — a `.assay-versions` pin plus the installed binaries on `PATH`; config at the config-home (`~/.config/assay/`) |
| **reviewer GitHub App** | The separate review identity (§1a) — attribution, not authorization; `pull_requests: write`, `issues: write`, `contents: write` (the desk tools' required duty set — a reviewer without all three fails the boot preflight) plus **`checks`/`statuses`/`actions: read`** so it can read CI to gate on it, plus **`administration: read`** so `deskflip` can read required checks a ruleset does not express — classic protection, or a ruleset with no `required_status_checks` rule (§3 `setup-reviewer-app`) | CORE `setup-reviewer-app` (runbook) | GitHub org/account settings — **not a repo file** |
| **auditor GitHub App** | A dedicated **READ-ONLY** identity for `repohardenguard`'s repo-hardening reads (op 40 `RepoHardeningRead`) — `Metadata: read`, `Contents: read`, `Administration: read`, and **no write permission of any kind**. A write attempted with its token is refused by GitHub itself; the admin-gated rows it cannot see (`security_and_analysis.*`, ruleset `bypass_actors`) report `could-not-check` and are re-run by a repository admin — never bought back with a wider grant. Optional: only needed if you run `repohardenguard` | operator-provisioned (GitHub org/account), PEM at the config-home as `auditor-app.pem` | GitHub org/account settings — **not a repo file** |
| **cell-issues GitHub App** | A narrower, per-purpose "write-issues" identity (`issues: write`) — the model the auditor role above follows (inventory delta D2: a per-purpose identity carries the narrowest grant that serves the purpose). Selectable only by NAME (`desktoken --no-rotate cell-issues --repo …`); it is never a loop's default identity. Optional: only needed if a cell files issues under a narrower identity than its loop's own role | operator-provisioned (GitHub org/account) | GitHub org/account settings — **not a repo file** |
| **release-runner GitHub App** | A dedicated, single-purpose identity that `deskrun` starts workflow runs and clears deployment gates with. Dispatching needs **`Actions: write`** — which also grants cancelling runs, deleting run logs and disabling workflows repo-wide — which is exactly why it is its own App and never a worker/reviewer/verifier App repurposed (`deskrun` refuses a `release-runner` roster binding that shares another role's App). A repo is only automated when the roster binds it: `ASSAY_RUN_CREDENTIALS=<owner/name>=release-runner`; a repo bound `=human:<name>` stays a human action and `deskrun` refuses it. **`deskrun approve` on GitHub reports could-not-check under this App:** approving a pending deployment needs `Deployments: write`, and GitHub lets only an environment's required reviewers approve — required reviewers are users or teams, never an App — so the forge answers that the App may not approve and `deskrun` refuses before writing. Optional: only needed if you want a desk verb to dispatch runs | operator-provisioned (GitHub org/account), PEM at the config-home as `release-runner-app.pem`, minted by `desktoken release-runner --repo …` | GitHub org/account settings + the roster binding — **not a repo file** |
| **workflow GitHub App** | The workflow App: the **single** identity holding **`workflows: write`** — a capability that stands beside the desk-role Apps, **not** a desk role and **not** a tier: it is no desk loop's default identity. Scope is exactly **`contents: write` + `workflows: write` + `pull_requests: write` + `metadata: read`**, subscribed to **zero** webhook events; **withheld**, and checked as absent: `administration`, `actions`, `checks`/`statuses: write`, `members`, and secrets/variables. Its duty is to author a workflow-only PR (a diff touching `.github/workflows/**` and its own changelog fragment, nothing else) — `pull_requests: write` is what lets it open that PR; a human merges it. **Sole-holder invariant:** no other App — worker, desk, reviewer, verifier, any inbound-lane or loop App, or any single-purpose App — holds `workflows: write`. Its credentialled path runs only under a human-initiated invocation — an operator/desk run or an explicit `workflow_dispatch` (DR accepted entry 6) — never from a trigger an outside contributor can fire. Neither a `workflow_dispatch` nor a desk run is by itself proof that a human started the run, and who holds the App's key is not yet ruled; the DR's note says where the human-initiated property has to be enforced. Optional: only needed if workflow changes should land as their own reviewable PR instead of a staged copy a maintainer hand-promotes. Scope, duties and checks: [`workflow-app-scope.md`](streams/desk-supervision/workflow-app-scope.md); design: [`DR-workflow-app-landing`](streams/decisions/DR-workflow-app-landing.md) | operator-provisioned (GitHub org/account) | GitHub org/account settings — **not a repo file** |
| **automation identity** | The account (and/or role Apps) the fleet **runs as** — authors PRs, pushes branches, runs CI, mints tokens. Distinct from the human account (the two-accounts prerequisite). Minimum = one machine account plus the reviewer App it owns; larger fleets *optionally* split it into role Apps (worker / verifier / desk / loop) — a decomposition, **not** a requirement | operator-provisioned (GitHub org/account) | GitHub org/account settings — **not a repo file** |
| **board-writer GitHub App** | Needed **only** if `main` is branch-protected (§3 `add-statusgen-ci`): a dedicated App with **`contents: write` only**, added to the branch's ruleset bypass so the push-to-main statusgen regen can commit `STATUS.md` past protection. Not needed when protection is off | CORE `add-statusgen-ci` (when protection is on) | GitHub org/account settings + the branch's ruleset bypass — **not a repo file** |
| **.githooks main-guard** | `pre-commit` refusing `main` commits without `ASSAY_MAIN_COMMIT_OK` (worktree-isolation backstop) | parent-project hardening (not shipped in the toolkit) | `.githooks/pre-commit` + `core.hooksPath` |
| **trust roster** | The configured trust/authority surface the tools read: who is trusted, which repos are writable, which paths force a security review — held outside every ref, so a PR cannot widen its own gate. Governs repos the tools may **act** on, not the multi-repo board's own root-to-path map (separate, compiled-in — see `configure-roster`'s board caveat) | CORE `configure-roster` (mechanism) | **not a repo file** — org/repo Actions variables plus `~/.config/assay/roster.env` per operator (§3 `configure-roster`) |
| **adopter-scaffold example** | Minimal worked example: `STATUS.md` + two streams + registers | `examples/adopter-scaffold/` | reference only — copy the shape, don't vendor |

## 3. Core install primitives

Each primitive is idempotent (safe to re-run) and ends with a **Verify:** the agent runs to confirm
success. Scenarios compose these by name. `TARGET` = the repo you install into (absolute path);
`SRC` = a checkout of `assay`.

### PRIMITIVE: install-statusgen
Put the generator where the target can run it. **There is one recommended channel**, and it is
the one an adopting team should actually run:

- **(E) Pinned release binary, sha256-verified — DEFAULT for every scenario.** Commit a
  `.assay-versions` file at the target repo root with a line per platform you install on:
  `statusgen-<platform> <tag> <sha256>` (e.g. `statusgen-darwin-arm64 statusgen/v0.6.0 5985…`).
  Install by: detect platform → read the `statusgen-$platform` line of `.assay-versions` →
  **refuse if absent, or if its digest is not a readable 64-hex sha256** → fetch
  `https://github.com/medici-finance/assay/releases/download/$tag/statusgen-$platform` over plain
  HTTPS with `curl` (**HTTPS-only on the initial URL and on every redirect hop** — a non-HTTPS
  URL or redirect is refused with nothing written) → sha256 it → compare to the digest **in the
  pin file** → refuse on mismatch → only then `install -m 0755 … <bindir>/statusgen`. The shipped
  `plugins/assay/scripts/assay-install.sh acquire --pins "$TARGET/.assay-versions" --dest <bindir>`
  is exactly this, refusing (exit 5) on a mismatch, an unreadable digest, or a non-HTTPS URL or
  redirect, and reporting
  could-not-check (exit 6) on a failed fetch, installing nothing in every case. **No forge CLI is
  involved, on GitHub or GitLab**: the release assets are public, and the pin file — never
  anything fetched from the release home, `checksums.txt` included — is the single source of the
  expected digest. The pin file is one line per platform in the form
  above; the load-bearing rules are: match the **full** platform (os *and* arch, per the Verify
  below), refuse rather than guess when the line is absent, keep each pinned artifact name distinct
  from any CI-job name, and re-pin (never edit in place) on an upgrade so the bump shows in a diff.
  **Also carry the bare line** — `statusgen <tag> <sha256>` (same tag; the digest of the
  `statusgen-linux-amd64` asset). Linux-amd64 is the CI-runner platform, so a CI that reads the
  bare line verifies the right binary; `assay-install.sh pin` and `upgrade-assay` both fill it from
  that asset by name, whatever host they run on. It is the line the desk tools (`deskboard` and
  friends) read first; `statusgen init` scaffolds it alongside the per-platform lines. When it is
  absent the desk tools fall back to the host platform's `statusgen-<os>-<arch>` line (`.exe` on
  Windows), so a per-platform-only file still resolves — but a malformed bare line refuses rather
  than falling back. The CI that `statusgen init` scaffolds selects by platform with the trailing
  space, so for that CI the bare line is additive.

**Verify:** the pin line for the **fully detected platform** exists — match os *and* arch, not the
os family, or a `darwin-amd64`-only pin file passes on a `darwin-arm64` host while the install
correctly refuses:

```bash
plat="$(uname -s | tr A-Z a-z)-$(uname -m | sed 's/^x86_64$/amd64/; s/^aarch64$/arm64/')"
grep -q "^statusgen-$plat " "$TARGET/.assay-versions"   # trailing space: see the pin-file rules
```

Then `statusgen --version` prints the pinned tag; and re-running the install with a deliberately
corrupted digest **fails**, as does re-running it with the platform's pin line removed (proves the
hash check is live, not decorative, and that an unreadable digest is a refusal rather than a skip).
`assay-install.sh rehearse --target "$TARGET"` runs all of this end to end against a scratch copy.

#### Channels that are NOT the default (and why)

| | Channel | Status |
|---|---|---|
| **A** | **Vendor the source** — `cp -R "$SRC/statusgen/." "$TARGET/statusgen/"` | **RETIRED as a recommendation.** A vendored copy is a fork and forks rot silently: a real vendored `statusgen` fork **frozen** at an old commit, with no pin, missing `--budget` / `--changed` / multi-root — still gates a downstream repo's PRs. Use only if you genuinely cannot reach the release (fully air-gapped), and then record the fork and its base tag explicitly. |
| **B** | **Git submodule** — add `assay` as a submodule and build `statusgen` from it | **Never recommended, and not sanctioned.** Listed only so the A–E labels stay stable against the single-sourcing design that names the same four alternatives (submodule / published module / CI fetch-and-run / copy). It pins *source* like D, adds submodule-update failure modes to every clone and CI checkout, and still hash-checks nothing. |
| **C** | **Published Go module** — `go run github.com/medici-finance/assay/statusgen@<ver> --root .` | **Not sanctioned.** Rebuilds from source per run, so it verifies nothing by hash — a version resolves, but no artifact is ever checked, which is the same guarantee gap as B and D without D's excuse. |
| **D** | **CI fetch-and-run at a pinned ref** — check out `assay` at a pinned ref and `go run ./statusgen` | Was the recommendation for suites. Superseded by **E**: a pinned ref pins *source*, not the artifact, so the thing that runs is rebuilt each time and never hash-checked. Keep only where a runner cannot download release assets. |

Whichever you pick, **record it** — the per-repo invocation differs by where the tool is rooted,
and a suite that mixes channels is the inversion this doc exists to stop.

### PRIMITIVE: install-desk-tools — OPTIONAL
Acquire the desk-role **binaries** — the tools the five desk-role skills drive as their primary path
(they carry the guards, write-budgets, and roster + trust gates). **Optional**: install this only if
you run the automated desk pipeline; the desk skills otherwise fall back to raw `gh`/`git`, which
works but loses the guards. The mechanism is **channel-E, identical to `install-statusgen`** — a
`.assay-versions` pin plus a sha256-verified download — differing only in that the artifact is a
`.tar.gz` of binaries, not a single file.

**Optional for the repo, required for a desk.** A statusgen-only `.assay-versions` stays a complete
setup for an adopter that runs no desk. A desk role cannot boot on one: `deskboot`'s
`first-sweep-prereqs` step refuses (exit 6) unless the nearest `.assay-versions` carries a
`desk-tools`, `desk-tools-<os>-<arch>` or `desk-tools-<os>-<arch>.tar.gz` line (the last is the
spelling `assay-install.sh pin --kind desk-tools` writes), or a `desk-tools-source` line with a full commit —
the lines `deskboard`'s drift check reads. Matching statusgen lines on your branch and on main do
not count. The one exemption is the source tree itself, where `refs/remotes/origin/main:tools/desk`
resolves. So if you run desks, land this pin on main before the first boot:

- resolve the paired tag + per-platform sha256 from `plugins/assay/paired-versions.yaml`'s
  `desk-tools:` section (the desk-tools and statusgen are cut from the **same release**, so they pin
  the same tag) — **refuse if the pin line for the detected platform is absent**, never guess;
- fetch `desk-tools-$platform.tar.gz` of that tag over plain HTTPS, sha256 it, compare to the
  digest **in the pin file** → **refuse on a mismatch or an unreadable digest**;
- only then extract and install the binaries to a `bindir` on `PATH`. It must be a folder that only
  its owner can write, best one of its own: the tools and `statusgen` start each other only from
  there. On GitHub's hosted Linux runners every account can write `/usr/local/bin` and `/opt`, so a
  job makes a folder under `$RUNNER_TEMP` with `mkdir -m 0755`.

`assay-install.sh pin --kind desk-tools …` then `assay-install.sh acquire --kind desk-tools --pins
"$TARGET/.assay-versions" --dest <bindir>` does all three, with no forge CLI.

`deskdecision` and `deskclaim-ref` come with desk-tools too. They are the pure-Go ports of the
decision-gate and dispatch-claim helpers (`tools/decision-issue.sh`, `tools/dispatch-claim.sh`),
which no install path copies into your repo. `deskdispatch` tries each port on `PATH` before the
script, so a `gate: human` brief dispatches with desk-tools installed and no script and no
`--claim-root` (#6131). If you keep the scripts in a checkout and run without the ports, pass
`--claim-root <that checkout>`. With neither, a human-gated dispatch refuses (exit 6) and names
every place it looked.

`cellctl` comes with desk-tools (#850) — it is one of the extracted files, so nothing extra is
needed to obtain it; see `docs/cellctl.md` for what it does and its own `--version` check.
Before scaffolding a cell, ask the operator which kind they want. The table is in
`docs/cellctl.md` §"Choosing a cell kind". A `scrubbed` cell runs one desk at a time, so never pick
it without saying so.

Configuration is at the **config-home only** (`~/.config/assay/`) — the same roster file the acting
tools read everywhere (§3 `configure-roster`, failure mode 1); the environment is never a transport
for a desk binary.

**Verify:** the desk-tools pin line for the **fully detected platform** exists in `.assay-versions`
(`grep -E '^desk-tools(-[a-z0-9]+-[a-z0-9]+)? ' .assay-versions` prints it — a statusgen line is not it);
`deskboard --version` prints `releaseTag=<the pinned tag>` (the binaries on `PATH` are the pinned
set, not a stale one) and its `assay-config:` echo shows the roster present; a deliberately
corrupted digest makes the install **fail** (proves the hash check is live).

**The cluster-CLI shim (`clusterguard`) — optional, and only if your sessions run near a cluster.**
One of the installed binaries is a PATH shim rather than a verb you call. Install it by creating a
shim directory holding one symlink per shimmed CLI (`kubectl`, `flux`, `helm`, `talosctl`, `k9s`),
each pointing at the `clusterguard` binary, and prepending that directory to the `PATH` of every
agent session. Those CLI names then resolve to a guard that refuses by default, records every
attempt to `<config-home>/clusterguard.log`, and execs the real CLI only when the operator opt-in is
present. The opt-in, `ASSAY_ALLOW_CLUSTER`, is a **per-shell export a human makes deliberately** —
`=1` for read-only verbs, `=mutate` for everything — and an agent session must never export it, the
same rule as writeguard's shared-checkout token. Do **not** record it in `roster.env`: that file is
the trust roster, and putting the opt-in there does not grant it. A refusal is exit `5` and is not a
fallback trigger; the uninstall path is taking the shim directory back off `PATH`, not arming a kill
switch. Its limits are worth reading before you rely on it — an absolute-path invocation is never
intercepted, and it is not a network boundary — see **clusterguard — the cluster-CLI exec boundary**
in `tools/desk/README.md`.

### PRIMITIVE: scaffold-streams
Create the streams tree and one stream README with the required frontmatter + brief table (copy the
shape from `examples/adopter-scaffold/docs/streams/example-service/README.md`). Author the first
brief by copying `docs/brief-template.md` into `docs/streams/<stream>/brief-01-<slug>.md` and filling
**every** frontmatter field — empty `sources:` or a missing `risk:` answer is a gap, not a shortcut.
`gate` is *derived* (any `risk: yes` ⇒ `human`), never chosen.

`statusgen init` also writes the day-one agent-instruction files at the target root — a `CLAUDE.md`
carrying the ten invariants + the CI recipe + an unanswered bindings checklist, and an `AGENTS.md`
pointing at it (see *Your own instruction file* below). Both are skipped if already present: `init`
never overwrites, so an adopter that already has one keeps it byte-for-byte.

**Verify:** `statusgen --root "$TARGET" --lint` → exit 0.

### PRIMITIVE: scaffold-registers
Create the three append-only logs (`docs/streams/{FINDINGS,INTAKE,RETRO}.md`; formats in
`docs/registers.md`). `statusgen` consumes FINDINGS + INTAKE (findings hold affected briefs out of
Next-up until resolved); RETRO is the cadence log. Numbering must be gap-free; withdraw with a
tombstone (keep the number, flip disposition), never by deleting a heading.

A fourth register, **REQUIREMENTS** (`docs/streams/requirements/<slug>.md`, per-entry files),
records what the product was asked to do and links each ask to the briefs written against it via a
brief's `satisfies:` key. When it is populated, `--lint` checks both ends: `requirement-waits`
(NOTICE — an accepted requirement that no brief cites, the gravest first) and `ref-resolves`
(PROBLEM — a `satisfies:` naming a `REQ-<slug>` no entry defines). A NOTICE never changes the exit
code. There is no summary per release any more (`--requirements-rollup`). See `docs/registers.md` and
spec §6.

**Verify:** `--lint` exits 0; then delete a middle entry (`## I-02` between I-01/I-03) and re-run —
expect NON-zero (proves sequence-contiguity is live). Restore it.

### PRIMITIVE: add-statusgen-ci
Author a CI workflow at `$TARGET/.github/workflows/statusgen.yml` — this workflow is house-specific
and is **not** shipped in the toolkit, so write your own to the shape described here (adjust
`paths:` if `docs/streams/` isn't at the root). Two halves enforce single-writer: the **PR half**
runs `--lint` only and blocks any PR whose diff touches `STATUS.md`; the **push-to-main half**
regenerates and commits `STATUS.md`.

**The workflow set — statusgen is not the only one, be honest about which apply to you.** "Wire CI"
is more than one workflow, and conflating them leaves an adopter either missing the security gate or
copying release plumbing they have no use for. Enumerated:

- **`assay-statusgen`** (**required**) — the lint + regen halves above; this is the one this
  primitive installs.
- **`leaksweep-control` + `leaksweep-pattern`** (**recommended, especially for a public repo**) —
  the automated layered-defense gate that scans a diff for secrets before it can land. On a
  branch-protected repo this is a **required check**, which means it is one the **board-writer App
  must bypass** (see the board-writer note above) — the App's push-to-main board regen has to clear
  it, so the App needs the bypass on **that** ruleset too, not only the protect-`main` one.
- **`ci` / `release` / `docker-publish`** — these belong to the repo that **builds and releases the
  tools** (the release home), **not** to a consuming adopter. An adopter pins sha-verified binaries;
  it does not cut releases. Add these **only** if you host your own tool releases; a plain adopter
  does not, and copying them in is release plumbing with nothing to release.

**Branch protection changes how the regen half lands (recommended-but-optional).** Branch
protection on `main` is *recommended* — it turns the advisory merge gate into a server-enforced
one — but it is **optional**. Enabling it has a consequence the regen half must account for: the
push-to-main half commits the regenerated `STATUS.md` **directly** to `main`, and a protected
branch (a PR-required ruleset, required status checks, or classic protection) **rejects that
push**. So if you enable branch protection you also need a **board-writer GitHub App**:

- a dedicated App with **`contents: write` only** — least-privilege, NOT `github-actions[bot]`
  (whose broad Actions identity would let any workflow push to `main`);
- added to the branch's **ruleset bypass list** (identity-based, "Always") so its push is admitted
  while every other actor still goes through PRs. If a **required check** also guards the branch
  (e.g. a leak-sweep), the App needs the bypass on **that** ruleset too — bypassing one ruleset
  does not bypass another;
- the regen job mints the App's token and pushes as it. Validate two things *separately*: that the
  workflow YAML parses, AND that the target branch's ruleset actually lists the App — a job can
  pass YAML review yet be rejected at runtime by a ruleset that never got the bypass.

Without branch protection the regen half pushes as the automation account directly and no
board-writer App is needed. This is the one place the recommended hardening adds a *required
identity* — plan for it before you turn protection on, not after the board silently stops updating.

> **BOOTSTRAP-SAFE GUARD — required.** The regen step must guard on `git status --porcelain -- STATUS.md`,
> **not** `git diff --quiet -- STATUS.md`. `git diff` only sees *tracked* files, so on a repo with no
> `STATUS.md` yet the guard mis-fires ("nothing to commit") and the first board is **never created**.
> Make sure the workflow you author uses the `git status --porcelain` form here, **not**
> `git diff --quiet -- STATUS.md`.

> **BOOTSTRAP-SAFE GUARD (the `--lint` half) — required on day one.** A fresh adopter's
> `docs/streams/` is legitimately empty until the first stream is authored, and a bare
> `statusgen --lint` treats that empty root as a PROBLEM (*"docs/streams: exists and is
> readable but resolves to 0 streams — pass --allow-empty-root…"*), so the PR half reddens
> your very first PR's CI. While no streams exist yet, run the PR half as
> **`statusgen --lint --allow-empty-root`** so day-one CI is green. **Drop the flag the moment
> your first real stream lands** — that same empty-root diagnostic is what later catches a typo
> or rename that accidentally WIPES `docs/streams/`, so keeping the flag permanently would
> silence that guard.

> **TRUST ROSTER — both halves need the NON-secret half, or the Evidence-actor check is
> could-not-check on every run (#1110).** Under GitHub Actions `statusgen` reads its roster from
> the **environment** (repository/organization Actions **variables**, never secrets). A workflow
> that passes no `ASSAY_*` variable — which is what the scaffold did before #1110 — regenerates
> a board that *looks* clean while every roster-backed check (the Evidence-actor check on
> `verified`/`done` rows: which identity committed each brief's Evidence lines; the trust gates)
> reports could-not-check, and the job stays green. The scaffolded workflow now carries a
> workflow-level `env:` block passing the seven roster variables through from `vars.*` —
> `ASSAY_BLESS_LOGIN`, `ASSAY_TRUSTED_LOGINS`, `ASSAY_TRUSTED_BOT_SLUGS`, `ASSAY_ALLOWED_REPOS`,
> `ASSAY_HUMAN_LOGIN_MAP`, `ASSAY_STRONG_MODELS`, `ASSAY_VERIFIER_PUBKEY` — and a **Report trust-roster presence** step in each job that prints a
> `::notice::` naming the variables when `ASSAY_TRUSTED_BOT_SLUGS` is unset, so the gap is loud in
> the job log. Set them as Actions **Variables** (Settings > Secrets and variables > Actions >
> Variables) with the values from `configure-roster`; `ASSAY_TRUSTED_BOT_SLUGS` must bind
> `verifier=<slug>:<bot-user-id>` or the Evidence-actor check has nothing to compare against.
> They carry logins, numeric ids and role bindings **only** — a token or key never belongs in
> them. A GitLab adopter has a different transport — one CI/CD variable,
> `STATUSGEN_ROSTER_ENV`, materialised into the config-home file — and a different outcome when
> it is unset: see [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md), section "Trust roster
> for CI", for what each GitLab job does without it.

> **RECONCILE — how a merge gets on the board.** The workflow that `statusgen init` scaffolds also
> runs every hour. The `regen` job then first runs `statusgen reconcile --apply --signed`, which
> records what merged pull requests delivered and which briefs a person signed off, and commits the
> records together with the tables. It reads pull requests and issues through `deskread`, so
> `.assay-versions` needs the `desk-tools` line; without it the hourly run fails and says so. When
> main moves while the job runs, its push is refused and that run is red: nothing is lost, and the
> next hourly run records it.
>
> **A workflow from an earlier `statusgen init` does not do this**, and `init` never changes a file
> that is there. First raise the `statusgen` and `desk-tools` pins in `.assay-versions` to v1.0.109
> or later; an older `statusgen` does not know `--signed`. Then take over two things by hand from a
> workflow that `init` writes in an empty repository: the `schedule` trigger, and the whole `regen`
> job. Its `if:` is a part of that. With the older one, which names only `push`, the hourly run
> skips the job, records nothing and is not red.
> A workflow from a release before v1.0.109 also has to take over the whole `decision-gate` job, in
> the same pull request that raises the pins: the older job does not install `deskread`, which
> `statusgen` needs there from v1.0.109 on, so without this the check is red on every pull request.
>
> On GitLab the board job records a merge on the push that brings it, without a schedule: see
> [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md), section 2f-1. It does not record sign-offs.

> **DECISION-GATE HOLD — the PR check, and the admin act that makes it bind
> ([`lifecycle-v1.md`](../spec/lifecycle-v1.md) §4.5).** A `gate: human` brief may move to
> `implemented`, `verified` or `done` only once a human has ruled on its decision issue. The hold
> has two layers. **Layer one** is part of `statusgen --lint` and needs no network: a status
> move on a `gate: human` brief whose frontmatter lacks a `decision-issue:` number and a
> well-formed `ruling:` comment link is a PROBLEM. It checks only that a well-formed link is
> there, never who wrote the comment. **Layer two** is `statusgen --decision-gate --pr <N>`. It
> fetches the linked comment and refuses the change unless the comment sits on the brief's own
> decision issue, was written by a human login in `ASSAY_HUMAN_LOGIN_MAP`, and names the brief by
> its board id. `statusgen init` scaffolds layer two as the **`decision-gate`** job of the
> workflow, with `issues: read`. Three things are yours:
>
> - **Make `decision-gate` a required status check** on the default branch (Settings > Rules or
>   branch protection). Merging the workflow does not do that. Until a repository admin does it,
>   the job reports but does not block a merge.
> - **Set `ASSAY_HUMAN_LOGIN_MAP`** as an Actions variable (it is one of the six roster
>   variables above). Unset, layer two cannot tell a human from a bot and refuses every
>   `gate: human` status move. It fails closed, never open.
> - **Pin a statusgen that has `--decision-gate`.** The scaffolded job errors on an older pin
>   rather than passing silently.
>
> Both checks also judge the text of the pull request, so the workflow starts again when somebody
> edits it. A workflow you wrote yourself needs `edited` and `ready_for_review` among its
> `pull_request` types beside the three that GitHub uses by default.
>
> The check runs on the pull request that carries the status transition. It never runs at a
> PR's ready-flip: a draft PR that delivers a `gate: human` brief is reviewed and readied as
> usual, and only the board row's move waits on the ruling. `deskevidence` runs the same
> `--decision-gate` check before a landing that bypasses pull requests, judging the board as the
> target branch holds it (it reads the board files the branch changed since the landing
> checkout's commit and never moves the checkout; a changed board file the branch holds as a
> symbolic link or submodule, one whose served bytes are not shown to be the entry's own blob,
> or a checkout whose commit is not an ancestor of the branch tip, stops the landing as
> could-not-check), and `deskpr create`
> prepends a banner naming the decision issue to such a PR's body. The banner informs; it blocks
> nothing. On **GitLab**, layer two is not scaffolded, so the hold there is the well-formed-link
> check of layer one alone; and because GitLab serves no ref compare, `deskevidence` reports
> could-not-check (exit 6) on an evidence landing there unless either the landing checkout's
> HEAD is the target branch's tip (the same commit by full object id, never a prefix), when
> there is no difference to compare, or the tip descends exactly from that HEAD (GitLab's merge
> base of the two is the HEAD itself) and every file that differs is an Evidence path that was
> added or modified (the landing's target, a brief file, or a `docs/streams/verify-outcomes/`
> record, on a clean path), when a changed brief is read at the tip and judged. Diverged or
> unrelated history, a compare GitLab reports as timed out, a listing at the 300-file cap, a
> removal or rename, and any non-Evidence change stay could-not-check.

**Verify:** `grep -q 'skip-status-regen' …/statusgen.yml && grep -q 'STATUS.md is generated' …/statusgen.yml`; and `grep -F 'git status --porcelain -- STATUS.md' …/statusgen.yml` matches (bootstrap-safe). After first push to main, `STATUS.md` appears in one `[skip-status-regen]` commit; a PR editing `STATUS.md` fails lint. Roster: `grep -c 'vars.ASSAY_' …/statusgen.yml` is 5, and the regen job's log shows `role-bindings=` naming your `verifier=` binding rather than `(none bound)` — a `::notice::ASSAY_TRUSTED_BOT_SLUGS is not set` line in that log means the variables are not set yet.

### PRIMITIVE: install-desk-plugin
Install the methodology plugin so the skills surface namespaced (`assay:<name>`):
`/plugin marketplace add medici-finance/assay` then `/plugin install assay@assay`.

> **What the public bundle ships — two portable skills plus the desk-role skills.**
> `plugins/assay/skills/` ships the two portable, domain-neutral methodology skills — **`adopt`**
> (this install runbook, as a skill) and **`author-brief`** (the brief-authoring methodology) — and
> the five desk-role skills that carry the taught five-desk pipeline whole: **`the-desk`** (coordination),
> **`intake-desk`** (the front door), **`worker-desk`** (dispatch), **`review-desk`** (review),
> and **`verify-desk`** (post-merge verification). `plugins/assay/skills/README.md` names the current
> set — check it rather than this paragraph, which will drift; `ls plugins/assay/skills/*/SKILL.md`
> in a fresh checkout enumerates all seven.
>
> **The desk-role skills carry the current house methodology, published self-contained.**
> All five desk-role skills — `the-desk`, `intake-desk`, `worker-desk`, `review-desk` and
> `verify-desk` — ship scrubbed of internal repo slugs, issue numbers and names, the same as
> `adopt`/`author-brief`, and each reads as a self-contained account of its role that you can
> follow in another project. An adopting team may run them as-is, fork and rewrite them, or author
> its own project-local equivalents in the naming convention at `docs/skill-naming.md` instead —
> the method is in this guide and the shipped skill bodies, not a copied skill body you must use
> verbatim.

**Verify:** `/plugin` lists `assay` installed; `ls plugins/assay/skills/` enumerates the set
`plugins/assay/skills/README.md` currently names; and `assay:adopt` / `assay:author-brief` each
resolve in a fresh session. This primitive also installs a `SessionStart` hook whose blast radius is
wider than the repo you are adopting into — read **§3a** before you install it globally.

### PRIMITIVE: configure-roster

**Applicability — probe, don't assume.** The roster machinery landed in a recent release; this primitive applies from the
first `desk-tools` / `statusgen` release cut that carries it. On an older pin there is no roster
and nothing here has an effect. Inspect the installed tool's roster support with a local
configuration read, before configuring any board roots:

```bash
ASSAY_CONFIG_ECHO=full deskroster repos --scope write
echo "inspection exit=$?"
```

A supported build prints its `assay-config:` block to **stderr** and the effective write
scope to stdout. An absent or malformed roster, or an empty write scope, exits 6 with a
diagnostic; that means roster inspection could not succeed, not that this primitive can be
skipped. If the command is unavailable or prints no configuration block, check the installed
`desk-tools` pin and the diagnostic before deciding whether it predates roster support.
`deskboard --version` reports only the build stamp and reads no configuration, so it cannot
answer this applicability question.

Who is trusted, which repos the tools may write to, and which paths force a security review are
**adopter configuration**, deliberately held outside every ref the tools evaluate — so the pull
request being judged cannot widen its own gate. Formats, level (org vs repo), and what UNSET means
are called out with each surface as it appears below; this primitive is only what you
**do**, plus the two ways adopters get it wrong.

**ESCALATE the values, not the file.** Writing the file is autonomous. *Choosing* the blessing
authority is not — `ASSAY_BLESS_LOGIN` is the authorisation half of the trust gate and takes a
single **human** identity with a mandatory numeric id. Only that person may also accept a check that
could not run, or one in a cluster that nothing can show to fail without the work; list them in
`ASSAY_HUMAN_LOGIN_MAP` too, or nobody can. Hand the operator the list of surfaces and
ask for the logins and ids — on GitHub the REST read `GET /users/<login>` returns the `id` (an
App's is its **bot user**, `GET /users/<slug>%5Bbot%5D`; `gh api users/<login> --jq .id` is the
optional-CLI convenience form), on GitLab `GET /api/v4/users?username=<login>`. Never invent one, and never point it at a shared agent
account: the loader refuses `[bot]`-shaped logins, but a plain shared login is *accepted*, so that
constraint is yours to hold, not the code's.

#### Failure mode 1 — the two transports are not interchangeable

The transport is chosen by what a tool **does**, not where it runs:

| Tools | Transport |
|---|---|
| Every `desk-tools` binary (they all act — post, flip, dispatch, write a work item), and `statusgen --scan-issues` | the config-home file **only** — never the environment, in CI as well as locally |
| `statusgen` reporting modes (`--lint`, `--check`, `--record`) | the Actions variables when genuinely inside a runner; the same config-home **file** the acting tools use everywhere else, including a local `--lint` run |

So **setting the repository/organization variables does nothing for the desk binaries**, and
exporting `ASSAY_*` in a shell does nothing for them either — an acting tool driven by an agent
reading untrusted text is one injected sentence away from an env override, so that route is closed
unconditionally. Every operator needs the local file; a workflow that runs an acting tool has to
*write* that file in a setup step.

Two consequences worth stating before you debug them:

- Your CI `env:` block covers only the **five** variables the reporting modes use.
  `ASSAY_RISK_PATH_TRIGGERS_EXTRA` and `ASSAY_ROSTER_SCHEMA` exist but are not passed there.
- A stray unrecognised `ASSAY_*` key — a one-character typo, or a key a newer release added —
  is NOT applied: the desk tools print an `assay-config: NOTICE —` line naming the key and keep
  the rest of the roster, so whatever the key meant to configure keeps its unset behaviour (a
  misspelt trust key leaves that trust surface empty, which fails closed). A misspelt optional
  HARDENING key is different: its unset default is the weaker setting, so a NOTICE naming one
  means that control is off — `ASSAY_WITHHELD_IDENTIFIERS` (the withheld-identifier category of
  the public-body self-containment scan does not run), `ASSAY_RISK_PATH_TRIGGERS_EXTRA` and
  `ASSAY_RISK_CALLOUT` (risk classification uses the compiled patterns only),
  `ASSAY_WRITEGUARD_CALLOUT` (compiled indicators only) and `ASSAY_OUTBOUND_CALLOUT` with its
  `ASSAY_OUTBOUND_CALLOUT_REQUIRED` switch (no house outbound check). Read every such NOTICE. `statusgen` still
  refuses the whole configuration on such a key (see below). Keys outside the `ASSAY_` namespace
  are echoed and ignored, so a co-tenant tool may share the file.
- `ASSAY_HUMAN_LOGIN_MAP` is load-bearing for the trust-dependent checks in
  `statusgen --lint`. A configuration the loader refuses now exits **5** before
  evaluation, printing `LINT: REFUSED configuration; trust-dependent checks could-not-check`
  rather than PASS. A parsed but incomplete CI roster retains the existing per-check
  behavior; this does not require every reporting-mode roster to be fully configured.
  Land the CI `env:` passthrough in the same change that adds the roster so checks
  do not lose their human mapping.

**Keep the pinned binary compatible with the shared roster's keys.** Source-checked
examples: [v1.0.29's statusgen loader](https://github.com/medici-finance/assay/blob/v1.0.29/statusgen/rosterconfig.go)
does not recognize `ASSAY_OS_USER_LOGIN_MAP`, while
[v1.0.39's loader](https://github.com/medici-finance/assay/blob/v1.0.39/statusgen/rosterconfig.go)
recognizes that desk-only key. These examples are not a complete minimum-version
matrix. When an older binary refuses a newer roster key, deliberately re-pin to a
release whose loader recognizes the keys you use, following the release/checksum
procedure. Do not remove the key or substitute a reduced roster to obtain a green
lint. The desk tools downgraded an unknown `ASSAY_*` key to a NOTICE under the recorded
ruling on [#1261](https://github.com/medici-finance/assay/issues/1261); `statusgen --lint` still
refuses one, so an older statusgen pin still exits **5** on a newer roster key.

**Which models count as strong.** `ASSAY_STRONG_MODELS` lists them by their exact names, separated
by commas, without patterns. Set it in the roster file, for `deskdispatch`, and as an Actions
variable, for the gate: in a stream that keeps records, a brief that a person signs off or that
carries a risk counts as verified only by a run dispatched as one of these models. Unset, no model
is strong. The list is the owner's; `writeguard` refuses a session that tries to change it.

**The key for signed verdicts.** A project whose verifier signs its verdicts in issues sets
`ASSAY_VERIFIER_PUBKEY` to the public half of the key, as PEM or as base64 of it on one line: in the
roster file and as an Actions variable, for every job that runs the gate. Without it a signed verdict
reads "could not check" and verifies nothing. After a change of the key or of the verifier's account, older
verdicts no longer count, and their checks have to be run and signed again.

**A bad TRUST value still refuses everything; a bad EXTENSION value now refuses only its own
dependents.** The six fail-closed trust surfaces — `ASSAY_BLESS_LOGIN`, `ASSAY_TRUSTED_LOGINS`,
`ASSAY_TRUSTED_BOT_SLUGS`, `ASSAY_ALLOWED_REPOS`, `ASSAY_HUMAN_LOGIN_MAP`, `ASSAY_RUN_CREDENTIALS` —
refuse on a malformed value: every acting command refuses exactly as described above.
`ASSAY_RUN_CREDENTIALS` is a trust surface because it chooses which credential a desk write runs
as; a malformed entry refuses the whole roster, not only `deskrun` (unset stays valid: no repo is
bound and `deskrun` dispatches nothing). `ASSAY_VERIFIER_PREMERGE_REPOS` (comma-separated full
`owner/name` slugs) is a trust key for the same reason: it opts a repository in to pre-merge
verifier runs, whose Verify rows run an unmerged change head with the verifier's credential
(`deskdispatch --kit verifier --target-change/--target-head`). It is default off, it is read
from the roster file only, and a malformed entry refuses the whole roster. Opting in does not
yet make a pre-merge run possible: every pre-merge target is refused until a credential-less,
contained runner exists. A host-lane Verify row runs as the desk's OS user, so it can reach
every credential that user can (stored forge logins, App key files, the checkout's credential
helper, the ssh home, same-user sockets), not only the run's read-only one; see "What a run
may reach" in `docs/verify-row-strength.md`. The adopter-extension
surfaces — `ASSAY_REPO_ALIASES`, `ASSAY_REPO_FORGES`, `ASSAY_RISK_CALLOUT`,
`ASSAY_WRITEGUARD_CALLOUT`, `ASSAY_RELEASE_REPO`, `ASSAY_SCAN_REPOS`,
`ASSAY_OS_USER_LOGIN_MAP` — no longer collapse the
whole roster when one of them is malformed: the loader records the rejection against that ONE
key, the key's own feature falls back to its shipped default (exactly the unset behaviour), and
only the desk unit that actually declares a dependency on that key deactivates and reports why —
every unrelated acting command keeps running. This is the fix for the outage class the previous
paragraph's typo bullet describes for an **unrecognised** key name: in the desk tools a stray
unrecognised `ASSAY_*` key is now a NOTICE, and a **recognised** extension key's own bad VALUE
no longer collapses the whole roster either.

`ASSAY_OS_USER_LOGIN_MAP` carries comma-separated `osuser:login` entries binding an OS
account name to the roster login the scan-override audit row names (the desk tools'
`OverrideIdentity`). The login half must be a trusted human of the same roster — one
present in `ASSAY_TRUSTED_LOGINS`, never a configured App slug; anything else invalidates
the key. An OS account name containing a list separator (space, comma, semicolon) cannot
be expressed and always lands on the audit row's marked `os:<username>` fallback.

**A human whose username ends in `-bot` or `-app`: `ASSAY_ASSERTED_HUMANS`.** The loader refuses
any `ASSAY_TRUSTED_LOGINS` or `ASSAY_BLESS_LOGIN` entry whose login *looks* like a bot. Two of
the four clauses are structural — the forge itself renders an App as `<slug>[bot]` or
`app/<slug>` — and no configuration waives them. The other two (`-bot`, `-app` suffixes) are a
naming convention a human's own username can also match, and such a human otherwise cannot be
rostered at all. `ASSAY_ASSERTED_HUMANS` is the one statement that waives the name-shape check,
and it is deliberately narrow:

- **Pinned.** Comma-separated `login:id` entries; the id (the forge's numeric user id) is
  mandatory. A bare login is refused. The waiver applies only to a `ASSAY_TRUSTED_LOGINS` /
  `ASSAY_BLESS_LOGIN` entry carrying the **same login and the same id** — the same login with
  another id, a bare `login` entry, or the id under another login is still refused, so a
  re-registered username does not inherit the assertion.
- **Name shape only.** An entry for a `[bot]` / `app/` rendering, for a login the name check
  never refused, for a login the roster registers in `ASSAY_TRUSTED_BOT_SLUGS`, a repeated
  login or one id under two logins are all refused, and so is an assertion no entry uses.
  Every other key that refuses a bot-shaped login (`ASSAY_HUMAN_LOGIN_MAP`,
  `ASSAY_STAMP_TRUSTED_LOGINS`, …) keeps refusing it.
- **Echoed.** `assay-config: ASSAY_ASSERTED_HUMANS=<login>:<id> (name check waived for <keys>)`
  names every waiver and the keys it applied to, so it is part of the config digest; the
  one-line digest form adds `asserted=<n>`.
- **The forge's own bot flag still wins where it is readable.** The roster loader is offline: it
  reads the file or the CI variables and never calls a forge, so at load the pinned id is the
  whole check. At run time an asserted login that the forge marks as a bot is refused wherever
  the read carries the forge's actor kind: the desk tools' bless-then-edit trust read (GitHub
  `__typename` `Bot`, GitLab's `bot` field), the `deskread trust` envelope's `authorBot` field,
  and statusgen's issue-author and blessing checks that are handed the actor kind. Reads that
  carry only a login (and at most an id) — the login-only trusted-author checks and the
  escalation-clock readers — cannot see the flag, and there the pinned id is the control.
  The desk tools' human-only checks (the trusted-human and accountable-human predicates)
  still exclude every `-bot` / `-app` login, asserted or not.

A malformed `ASSAY_ASSERTED_HUMANS` refuses the whole roster, like the trust surfaces above.

**A refused roster loads nothing — and now says what it dropped.** Any `REFUSED` line still
discards the whole configuration (never a partial load). After the `REFUSED` lines, the echo adds
one `assay-config: DROPPED <KEY> — …` line per `ASSAY_` key that carried a value: `refused` when a
`REFUSED` line names that key's own value, `not applied: discarded with the refused roster` when
the key was well-formed and is empty only because of another key's refusal.

#### Failure mode 2 — a PARTIAL roster looks like a normal board, not an empty one

An absent roster fails loudly: a `REFUSED` line in the echo, and repo-scoped *acting* commands
(post, flip, dispatch) exit 5. A **partial** one does not — but not because it silently empties the
board. `deskboard nextup`'s board content comes from its configured-roots resolver, which reads
the compiled-in default root-to-path map whenever `DESK_ROOTS` is unset; `ASSAY_ALLOWED_REPOS`
never enters that path. The board is
**byte-identical** whether the roster is full, partial with `ASSAY_ALLOWED_REPOS` blank, or absent
altogether — it looks entirely normal. `ASSAY_ALLOWED_REPOS` gates *acting* commands only (the
exit-5 refusal above), never what the board lists.

That makes this worse than an empty board, not equivalent to one: an adopter told to watch for a
clean empty board will see a populated one and conclude the roster is fine. The configured-check
tests only that there are no validation problems, a blessing authority, and a non-empty login set —
it does **not** consider the repo set — so a roster carrying `ASSAY_BLESS_LOGIN` and
`ASSAY_TRUSTED_LOGINS` but no `ASSAY_ALLOWED_REPOS` reports `configured=true` and prints no
refusal. The gap only surfaces later, when a repo-scoped acting command runs against a repo
`ASSAY_ALLOWED_REPOS` never named. Fill every surface, and read the `assay-config:` echo rather
than either the exit code or the board's contents. Outside CI a desk tool prints that echo as one
digest line once it has shown the current configuration; set `ASSAY_CONFIG_ECHO=full` to read
every line, including the allowed-repo set.

**The board's root set is separate configuration, not roster-derived.** `deskboard nextup`'s
default roots (`defaultRoots`, same file) are compiled to a fixed default set of repos. Configuring the
roster correctly for your own repo does not add it to that map — you also need a `DESK_ROOTS`
entry for it (each entry's repo is validated against your `ASSAY_ALLOWED_REPOS`, but never
populated from it — see below for why one entry is not enough). Skip this and `deskboard nextup`
fails on a fresh adopter checkout with `exit=6`, `root .../assay for repo
medici-finance/assay is not readable` — naming a repo that is not yours. **This
primitive's own Verify below does not use `deskboard nextup` and does not need `DESK_ROOTS` at
all** — it uses `deskroster repos --scope write`, which reads and prints the effective
write scope and its `assay-config:` echo without resolving board roots or contacting a forge.
Read on only once you are ready to stand up the actual cross-repo board.

`DESK_ROOTS` is a **comma-separated list that replaces the defaults outright, not a single
override** — and `deskboard nextup` unconditionally
requires the primary repo among the resolved roots,
because the statusgen version pin (`.assay-versions`) it reads before building anything else lives
there. A `DESK_ROOTS` naming only your
own repo refuses with `exit=5`, `the primary repo is not among the configured
roots` — a **different, unrelated** exit-5, not failure mode 2's roster refusal. This board is
currently exercised only from inside the primary suite (the reference-consumer scenario); true
external self-serve is not yet shipped (the "Target architecture"): today's `DESK_ROOTS` always needs
both entries, e.g. `DESK_ROOTS="<primary>=<path-to-primary>,<owner>/<repo>=<path-to-your-checkout>"`.
And because each `DESK_ROOTS` entry is validated against **your own** `ASSAY_ALLOWED_REPOS` (never
the compiled default set), naming both repos in `DESK_ROOTS` only resolves if
the primary repo is *also* in your `ASSAY_ALLOWED_REPOS` — a real widening of
the same surface that gates what your desk tools may act on, purely to satisfy a version-pin
lookup. **Do not do that just to make `deskboard nextup` run.** This is a product-level gap; the roster template below
deliberately names only your own repo, and this primitive's Verify deliberately does not exercise
`deskboard nextup` for that reason.

**Do this.** Values from the escalation above; one line per surface, no blanks:

```bash
install -d -m 700 ~/.config/assay
umask 077
cat > ~/.config/assay/roster.env <<'EOF'
ASSAY_BLESS_LOGIN=<login>:<numeric-id>
ASSAY_TRUSTED_LOGINS=<login>:<id>
ASSAY_TRUSTED_BOT_SLUGS=reviewer=<slug>:<bot-user-id>
ASSAY_ALLOWED_REPOS=<owner>/<name>:ci:private
ASSAY_HUMAN_LOGIN_MAP=<name>:<login>
ASSAY_REPO_FORGES=<owner>/<name>=github
EOF
chmod 600 ~/.config/assay/roster.env
```

`ASSAY_ALLOWED_REPOS` lists this repo and every neighbour that a check reads beside it, each with its
visibility: `:public`, `:private` or `:internal`. A neighbour without one counts as private, so the
records of a public repo do not name it, and its board does not say how a brief, an issue or a pull
request there stands: a brief that waits for one is could-not-check on the board. A repo that does not
state its own counts as public. `queue`, `waiting`, `eligibility`, `decisions` and `launch`, run on your own
computer, do say it: what they print there stays with you, so keep it out of a public issue or pull request. In a job on GitHub
or GitLab they answer as the board does. Do not run them in the public log of any other CI system.
`statusgen verifyrun` says which entry is missing.

`ASSAY_REPO_FORGES` names which forge serves each repo a desk boots on or sweeps — `=github` or
`=gitlab`, one comma-separated `owner/name=<forge>` entry per repo. It is an extension key, so
leaving it out refuses nothing at write time, which is why it is easy to miss. But desk stop
inspection (`desksupervise status --stops`) resolves its endpoint from this key **alone**. It
never falls back to the checkout's origin host: in a cross-repo sweep that host belongs to another
repo, and guessing from it would choose the wrong credential. Without the entry, that read is exit
6, and `deskboot` refuses at `first-sweep-prereqs` before you get there. Ask the operator to
confirm the forge, as for every value here.

The mode is enforced, not advisory: a group- or world-writable file **or directory**, or one owned
by another user, is refused with the mode printed. Anything that can write that file names the
accounts the tools trust. Then set the Actions variables for the reporting half, and make sure
the `env:` passthrough reaches **both** `statusgen` steps — the PR `--lint` half **and** the
push-to-main regen half (the scaffolded workflow carries it at workflow level; a hand-written one
that passes it only to `--lint` leaves every regen's Evidence-actor check could-not-check, #1110).
On GitLab the same five values travel as one CI/CD variable, `STATUSGEN_ROSTER_ENV`, that the
scaffolded jobs write to this file — see [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md),
section "Trust roster for CI".

**Verify:** every surface is present — the configured-check covers only two of them, so assert all
six yourself, and that the forge entry names YOUR repo (a key naming only other repos is the same gap):

```bash
for k in ASSAY_BLESS_LOGIN ASSAY_TRUSTED_LOGINS ASSAY_TRUSTED_BOT_SLUGS \
         ASSAY_ALLOWED_REPOS ASSAY_HUMAN_LOGIN_MAP ASSAY_REPO_FORGES; do
  grep -q "^$k=." ~/.config/assay/roster.env || echo "MISSING: $k"
done
grep -qiE '^ASSAY_REPO_FORGES=(.*,)?<owner>/<name>=(github|gitlab)(,|$)' ~/.config/assay/roster.env \
  || echo "MISSING: ASSAY_REPO_FORGES entry for <owner>/<name>"
```

No output. Then inspect the effective values, retaining the inspection command's own exit
status rather than the status of a filtering pipeline:

```bash
roster_echo=$(mktemp)
ASSAY_CONFIG_ECHO=full deskroster repos --scope write 2>"$roster_echo"
roster_status=$?
grep -E 'configured=|role-bindings=|ASSAY_ALLOWED_REPOS=' "$roster_echo"
printf 'inspection exit=%s\n' "$roster_status"
```

Require `inspection exit=0`, `configured=true`, a **non-empty** `ASSAY_ALLOWED_REPOS=`, and
every `role=` you rely on in `role-bindings=` (an unbound role refuses the check it exists
for). Compare the printed write scope with the repos you intend to authorize; exit 0 alone
does not establish that every intended repo or role is present. On a nonzero exit, read the
full diagnostic in `"$roster_echo"` and correct the configuration before proceeding. A partial
roster with no allowed repos can still say `configured=true`; this inspection exits 6 for
that empty write scope.

This local scope read needs no `DESK_ROOTS` and does not contact a forge. It does not require
widening your own `ASSAY_ALLOWED_REPOS` with the maintainer's repo to inspect configuration
(see the caveat above). `deskboard` help and version remain offline and do not inspect the roster.
`ASSAY_CONFIG_ECHO=full` makes the check print the whole echo on every run; without it, a
run whose configuration was already shown prints only the one digest line, which carries no
`role-bindings=` or `ASSAY_ALLOWED_REPOS=`. The forced form reads and writes no echo state.

Finally, prove failure mode 2 is live rather than decorative — drop one surface and watch the tools
stay quiet:

```bash
# unset DESK_ROOTS for this demo — it must exercise the COMPILED DEFAULT roots, which is the
# path this failure mode is about. With DESK_ROOTS set, dropping ASSAY_ALLOWED_REPOS instead
# fails DESK_ROOTS' own repo check (exit=5, "outside the fixed set") before reaching the board
# at all — a different, unrelated refusal that does NOT reproduce the silent state below. This
# demo therefore only reproduces from inside the primary suite (sibling primary + adopter
# checkouts, run from the primary root) — see the DESK_ROOTS caveat above.
unset DESK_ROOTS
cp ~/.config/assay/roster.env ~/.config/assay/roster.env.full
grep -v '^ASSAY_ALLOWED_REPOS=' ~/.config/assay/roster.env.full > ~/.config/assay/roster.env
ASSAY_CONFIG_ECHO=full deskboard nextup 2>&1 >/dev/null | grep -E 'configured=|ASSAY_ALLOWED_REPOS='   # configured=true, repos EMPTY
deskboard nextup >/dev/null 2>&1; echo "exit=$?"                                # exit=0 — the silent state
cp ~/.config/assay/roster.env.full ~/.config/assay/roster.env && rm ~/.config/assay/roster.env.full
```

If that printed `configured=true`, `ASSAY_ALLOWED_REPOS=` empty, and `exit=0`, you have seen how
quiet a half-filled roster is: neither the echo's exit code nor `deskboard nextup`'s own output —
which never lists repos in the first place — tells you a surface is missing. The gap only shows up
later, when a repo-scoped acting command runs. If you have `DESK_ROOTS` set for your own day-to-day
board usage outside this primitive, restore it now and re-run the six-surface check before moving
on. (This demo only reproduces from inside the primary suite, per the comment above. On a
fresh, non-maintainer checkout the same steps do not reach this failure mode at all: with `DESK_ROOTS`
unset — as the demo instructs — `deskboard nextup` refuses first with `exit=6`, `root
.../assay for repo medici-finance/assay is not readable`, because the compiled
default roots are the maintainer's paths, not yours — measured, not `exit=5`. Pointing `DESK_ROOTS` at
your own checkout instead hits a *different* refusal the moment `ASSAY_ALLOWED_REPOS` is dropped —
`exit=5`, `... is outside the fixed set` — because every `DESK_ROOTS` entry re-validates against
`ASSAY_ALLOWED_REPOS` (the caveat above). Neither outcome reproduces this failure mode, and neither
is a substitute for reading the `assay-config:` echo.)

### PRIMITIVE: create-labels

The desk tools and the operating skills apply a small set of **labels** the repo does not have by
default. A label that is absent when a tool reaches for it is not an error the tool raises — it
degrades silently, and the information the label carried is lost (a provenance stamp is dropped;
a label write on a PR fails). So the labels are a **one-off per repo**, created once at adoption
(this primitive is the single home for that list; the operating skills point here rather than
re-listing it).

**Who creates them, per forge.** `deskfleet labels` (`windows-port/08`) is the **forge-neutral**
verb that creates the whole set natively on either forge — no `gh`/`glab`, no shell script, and no
Git-Bash/WSL, so it is also the Windows path:

```
deskfleet labels --forge github --repo <owner/repo>       --roles <role,role,…> --token-file <path> [--dry-run | --check]
deskfleet labels --forge gitlab --project <path-or-id>    --roles <role,role,…> --token-file <path> [--dry-run | --check]
```

`--roles` is the roster's role-bindings (the `role=` names on `ASSAY_TRUSTED_BOT_SLUGS`,
comma-separated): the role rows are built from it, so the set has a `raised-by:<role>` and a
`to:<role>` for exactly the roles `deskfile` accepts. Without `--roles` the verb uses the six
documented roles below and prints a NOTICE saying so. An existing label is a no-op. On GitLab a
label the project inherits from an ancestor group counts as present and is never re-created.
`--dry-run` enumerates every action with zero network calls. `--check` creates nothing: it reads the
target's labels (inherited group labels included) and names each missing one, exiting 1 when any
is missing and 6 (could-not-check) when the labels could not be read. An unread list is never
reported complete.

**The install path runs it.** `cellctl new --kind house … --labels-token-file <path>` runs the same
ensure on every `--roots` repo, with the roles derived from the cell's roster. `cellctl check`
then reports one labels row per repo: `ok`, `MISS` naming each missing label, or `?
could-not-check` when the labels cannot be read. See `docs/cellctl.md`, *House cells*. A step that
cannot finish never reads as done. That covers no credential given, a roster that binds no role
yet, a credential the forge denies, and any create that fails. Each prints `NOT ENSURED` with the
exact `deskfleet labels …` command that finishes it, and a credential that was given and failed
makes `new` exit 1.

Creating labels is an **operator act under the operator's own credential**: the file `--token-file`
/ `--labels-token-file` names holds a credential the operator chose, one that can write the
repo's labels. No desk role App is granted label-write for this, and no install step mints or
borrows one. The verb creates label *definitions* from the table and applies none. Whether a desk
role may ever create labels on its own is the open decision in #1559. This default does not settle
it. The
GitHub-native equivalent (for a human who prefers `gh` directly, or is not running the desk tools)
and the GitLab shell script remain as fallbacks:

- **GitHub** — create each label below at the repo's *Settings → Labels* page (or with the REST
  call `POST /repos/{owner}/{repo}/labels`, one per label). The `gh label create` lines below are
  an **optional convenience** for a human who has `gh`; no install step requires it. Creating an
  existing label is a harmless "already exists".
- **GitLab** — `tools/create-fleet-gitlab.sh` creates the same set, with the same names, colours
  and descriptions, under `--project` ([`adopting-assay-gitlab.md`](adopting-assay-gitlab.md) §3) —
  bash + curl + jq, kept as a labelled fallback (#1646), not a prerequisite.

On either forge `deskflip` also creates the PR-state pair on first use (the forge seam's label
write ensures a missing label exists before applying it); `deskfile` only *probes* for the
`raised-by:*` and `to:*` labels and never creates them.

**Four label families:**

- **`review-request`** — the review-dispatch token. The coordinator desk files a `review-request`
  issue when a review is needed and stops; a review session picks it up (the intake work-scanner
  *excludes* `review-request` issues, so they are dispatch tokens, not work items). If the label
  is missing when the desk files, the dispatch token is indistinguishable from a work item.
- **`raised-by:<role>`** — the provenance stamp. `deskfile new --raised-by <role>` records **which
  loop noticed** an issue, feeding the by-desk issue metric. `deskfile` **probes for the label
  first and, if it is absent, files the issue anyway UNSTAMPED with a NOTICE** — the provenance is
  silently dropped, so the metric goes blind unless the labels are pre-created. The roles are the
  roster's role-bindings (`role=` prefixes on `ASSAY_TRUSTED_BOT_SLUGS`), and `deskfile`
  **refuses** any role the roster does not bind, so the label set and the vocabulary are the same:
  `desk`, `worker`, `reviewer`, `verifier`, `issue-loop`, `intake-loop`. An omitted `--raised-by`,
  a missing label, or an unanswered probe all leave the issue **UNKNOWN** — never read UNKNOWN as
  "a human raised it".
- **`to:<role>`** — the addressee stamp. `deskfile new --to <role>` (and `deskfile attach --to`)
  addresses an issue to one desk role, whose inbox sweep picks it up. The `--to` vocabulary is the
  same roster projection as `--raised-by`, so the roles are the same list. `deskfile` **probes for
  the label first and, if it is absent, files the issue anyway UNADDRESSED** (`to=UNADDRESSED:label-missing`),
  and no desk's sweep finds it. The `to:*` labels must exist before the first addressed filing.
- **PR-state pair (`authorization-needed` / `approval-needed`)** — the review-loop's
  who-is-the-PR-waiting-on marker (`review-desk` skill, §PR-state labels). Exactly ONE of the
  two sits on a PR under review, sequentially: `authorization-needed` while the review lane has
  not yet approved at the current head (open findings or no approving verdict); swapped to
  `approval-needed` at the ready-flip (reviewer approved at head + findings met + checks green —
  now waiting on the HUMAN's merge approval); cleared when the PR merges. If the pair is missing,
  `gh pr edit --add-label` fails and the queue is readable only by opening every PR.

```bash
# OPTIONAL convenience (GitHub, with gh installed) — the same set can be created at Settings → Labels.
# Review-dispatch token
gh label create review-request --repo <owner/repo> --color d4c5f9 \
  --description "dispatch token: a review session picks this up, runs the skill, posts the verdict"

# Provenance stamps — one per roster role-binding (deskfile new --raised-by <role> applies them)
gh label create raised-by:desk        --repo <owner/repo> --color BFDADC --description "filed by the process desk (the-desk)"
gh label create raised-by:worker      --repo <owner/repo> --color BFDADC --description "filed by a worker (worker-desk)"
gh label create raised-by:reviewer    --repo <owner/repo> --color BFDADC --description "filed by the reviewer desk (review-desk)"
gh label create raised-by:verifier    --repo <owner/repo> --color BFDADC --description "filed by the verify desk (verify-desk)"
gh label create raised-by:issue-loop  --repo <owner/repo> --color BFDADC --description "filed by the intake/issue loop (intake-desk)"
gh label create raised-by:intake-loop --repo <owner/repo> --color BFDADC --description "filed by the intake loop (roster-bound; no skill stamps it yet)"

# Addressee stamps — one per roster role-binding (deskfile --to <role> applies them)
gh label create to:desk        --repo <owner/repo> --color C2E0C6 --description "addressed to the process desk (the-desk): its inbox sweep picks this up"
gh label create to:worker      --repo <owner/repo> --color C2E0C6 --description "addressed to a worker (worker-desk): its inbox sweep picks this up"
gh label create to:reviewer    --repo <owner/repo> --color C2E0C6 --description "addressed to the reviewer desk (review-desk): its inbox sweep picks this up"
gh label create to:verifier    --repo <owner/repo> --color C2E0C6 --description "addressed to the verify desk (verify-desk): its inbox sweep picks this up"
gh label create to:issue-loop  --repo <owner/repo> --color C2E0C6 --description "addressed to the intake/issue loop (intake-desk): its inbox sweep picks this up"
gh label create to:intake-loop --repo <owner/repo> --color C2E0C6 --description "addressed to the intake loop: its inbox sweep picks this up"

# PR-state pair — the review-loop keeps exactly ONE of these on each PR it is driving
gh label create authorization-needed --repo <owner/repo> --color FBCA04 \
  --description "review lane has not approved at head — waiting on a reviewer verdict / open findings"
gh label create approval-needed --repo <owner/repo> --color 5319E7 \
  --description "review lane fully approved; flipped ready — waiting on the human's merge approval"
```

> The `raised-by:*` and `to:*` labels track the roster, not this list: if `configure-roster` binds
> a role beyond those above, that suite needs the matching `raised-by:<role>` and `to:<role>`
> labels. `deskfleet labels --roles` and `cellctl new --kind house` derive them from the roster.

**Verify:** the repo's label list (its *Labels* page on either forge, or — as an optional
convenience — `gh label list` / `glab label list`) includes `review-request`, one `raised-by:*`
and one `to:*` label per roster role, and the PR-state pair `authorization-needed` +
`approval-needed`. `deskfleet labels … --check` (or `cellctl check` on a house cell) proves it
mechanically: exit 0 means every label is present, exit 1 names each missing one, and exit 6 means
the labels could not be read. The desk verb reads it the same way: `deskfile new … --raised-by
worker --to reviewer` on a test filing reports `raised-by=raised-by:worker` (stamped), **not**
`UNSTAMPED:label-missing`, and `to=reviewer`, **not** `to=UNADDRESSED:label-missing`.

### PRIMITIVE: install-main-guard
`cp <parent>/.githooks/pre-commit "$TARGET/.githooks/pre-commit" && chmod +x … && git -C "$TARGET"
config core.hooksPath .githooks`. The hook refuses any `main` commit unless `ASSAY_MAIN_COMMIT_OK=1`
is exported (sanctioned main-writers set it per shell; workers isolate into a worktree + branch). This
is optional-but-recommended client-side hardening; a server-side ruleset is the stronger future form.
The hook is plain git and identical on either forge. Its server-side counterpart is per forge and a
human act: a ruleset / branch protection on `main` on GitHub, a protected branch with a push-access
list on GitLab (set by `tools/create-fleet-gitlab.sh`, [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md)
§2); `repohardenguard` reads either back against a per-forge checklist.

**Verify:** on `main`, `git commit --allow-empty -m test` is refused with "refusing commit to 'main'";
with `ASSAY_MAIN_COMMIT_OK=1` it proceeds.

### PRIMITIVE: first-board
`statusgen --root "$TARGET" --lint && statusgen --root "$TARGET"`. Read `STATUS.md` —
roll-up, Next-up, awaiting-verification, unresolved-findings should reflect your streams/registers
(compare `examples/adopter-scaffold/STATUS.md`). Never commit this local `STATUS.md` on a branch.

**Verify:** `test -f "$TARGET/STATUS.md" && grep -q "Next up" "$TARGET/STATUS.md"`; `--lint` exited 0.

### PRIMITIVE: setup-reviewer-app — HUMAN-GATED
*This is the GitHub half. On GitLab the reviewer is a separate service account provisioned by the
human-run `tools/create-fleet-gitlab.sh` at the role in [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md)
§1 — the rest of this section does not apply there; `deskroster preflight` reads either grant back.*

Prepare the exact App name + permission toggles (`pull_requests: write`, `issues: write`,
`contents: write` — the three duties the desk tools require of every role — plus
**`checks: read`, `statuses: read`, `actions: read`** so
the reviewer can read CI to gate on it, plus **`administration: read`** so it can read required
checks a ruleset does not express), then **escalate**: App creation,
key generation, and installation are the GitHub-admin's. The App's bot login is what makes a verdict
**attributable to an identity the PR author cannot post as** — a placeholder or self-minted stand-in
defeats the entire point. Wait for the recorded App ID / install IDs before wiring anything that
depends on them.

**What the bot login buys, precisely.** No party without the App's private key can make a review
appear to come from that bot — that much holds on **GitHub's side**, and it is real. It does **not**
hold on *yours*: any process that can read the App's PEM can mint its token and post as it, so the
reviewer identity is **attribution plus an audit trail, not authorization**. Keep those two claims
separate in your own docs; conflating them is the single most common way an adopter ends up believing
it has a control it does not have. **§1a** gives the
sentence to use, and why this guide retires the stronger word — do not describe the install in
stronger terms when you report it.

**The required duty set — all three writes, on every role.** The desk tools run a boot preflight
before any work is claimed, and its `app-scopes-vs-duties` check compares the installation's granted
scopes against **one** required-duty list applied identically to every role:

| Permission | Level | The duty it covers |
|---|---|---|
| `pull_requests` | write | commenting on a PR thread (a review, or a plain comment) |
| `issues` | write | filing and commenting on issues |
| `contents` | write | landing commits (record files, board/status updates) |

The check **refuses to run a role whose App is missing any of them** — the source of truth is
[`tools/desk/internal/deskkit/preflight.go`](../tools/desk/internal/deskkit/preflight.go)
(`requiredDuties`), not this guide. Provision all three for the reviewer App, and for any other role
App you create. GitHub offers no narrower toggle: there is no separate "post a review" permission to
grant and no separate "comment without committing" one to withhold.

**Why the earlier `contents: read-only` recommendation is retired.** Revisions of this guide before
2026-09-02 told adopters to withhold `contents: write` from the reviewer, on the reasoning that a
reviewer that cannot commit keeps *author ≠ approver* mechanically true. Two things were wrong with
it, and both were paid for in real installs:

- **It does not boot.** A reviewer App at `contents: read` fails `app-scopes-vs-duties` and the
  preflight stops the role before it claims anything. An adopter following the old text provisions a
  reviewer that cannot run — which is what happened to a freshly provisioned cell on 2026-09-02
  (its verifier App failed the same check on `pull_requests: read`).
- **It was not buying the control it claimed.** *Author ≠ approver* comes from two things that have
  nothing to do with the `contents` scope: the reviewer is a **distinct identity** nobody without
  its private key can post as (§1a — attribution, and the audit trail that follows it), and **the
  forge itself rejects a self-approval** — GitHub will not let an App approve a pull request it
  authored. Withholding `contents: write` never touched review posting, which `pull_requests: write`
  governs; it only stopped the reviewer landing a commit. That is a *different* boundary, and one
  worth keeping — but keep it where it belongs: in branch protection / a ruleset that says who may
  push where, which binds every identity rather than one App's scope sheet.

If your deployment separates "may review" from "may land on the default branch", express that in
branch protection, not by starving a role of a scope its own tooling requires.

**CI-read scopes are separate from the three writes — and narrower.** The
reviewer reads CI check status to gate on it (it never approves or flips a PR over red CI), which
means the App needs **`checks: read`, `statuses: read`, and `actions: read`** — `checks`/`statuses`
for the `commits/<sha>/check-runs` + `statusCheckRollup` reads, `actions` for the failing run's
logs. These are the one part of the grant that **is** role-scoped: unlike the three writes above,
which every role needs, the CI-read trio goes only to the roles that actually read CI. Missing any
of them surfaces not as a clean error but as an
opaque **HTTP 403** on the CI-rollup read, after which the gate silently degrades. **If you run the
full desk pipeline** (a separate **worker** and/or **desk** App, via `install-desk-tools`), grant the
same three read scopes to those Apps too — they read CI to shepherd red PRs and to detect main-red.
Do **not** grant them to a verifier / inbound-lane App: those roles do not read CI. Like App
creation, the grant is the **GitHub-admin's** act — set the toggles in the App's *Permissions &
events* and re-consent the install; a tool cannot self-grant.

**Required checks a ruleset does not express need `Administration: Read-only` — the reviewer App's
fourth read.** `deskflip`'s checks-green gate has to know **which** checks the branch actually
requires before it can call a PR green. It reads that set through
[`GitHubForge.RequiredStatusChecks`](../tools/desk/internal/deskkit/forge_github.go)
(`forge_github.go:823`), which tries the **legacy** branch-protection endpoint FIRST —
`GET /repos/{owner}/{repo}/branches/{branch}/protection/required_status_checks` — and falls back to
the rulesets rules API (`GET /repos/{o}/{r}/rules/branches/{b}`) only when that legacy read answers
**403** (`forge_github.go:839-842`, `requiredChecksAdminFree` at `forge_github.go:868`).

The legacy endpoint requires the **`Administration` repository permission (Read-only is enough)**,
and it is the only one that can read a required-check set the **rules API cannot express**. The
rules API — the admin-free fallback — surfaces **rulesets only**, and within a ruleset only a
`required_status_checks` rule carries contexts. So the gate lands in the same place from **two**
different configurations, and they look identical to it (`protected: true`, no contexts named):

- the branch is under **classic** branch protection, which the rules API cannot see at all; or
- the branch is under a **ruleset that carries no `required_status_checks` rule** — a ruleset whose
  rules are, say, only `deletion` and `non_fast_forward`. The branch is genuinely protected, the
  repo's checks are genuinely required at merge time, and the rules API still names **no** contexts.

The second is the easier one to have by accident, and it is the more common one in practice. In
both, the gate fails **closed** by design — reading "no contexts named" as "nothing required" would
flip un-green PRs ready off an absent rollup — so the outcome is a permanent **could-not-check**:
the flip never happens and every PR on that repo waits for a human forever (`forge_github.go:920-930`
— the refusal names the permission; see `#1020`, message fixed in `#1021`). The code comment there
calls this the tell of classic protection; read the *condition*, not that one cause.

**Two remedies, both a human act — nothing in the tree can make either.**

1. **Grant the reviewer App `Administration: Read-only`** (the durable fix, and the only one that
   works for a branch genuinely under classic protection or for anything else a ruleset cannot
   express). GitHub → the App → *Permissions & events* → *Repository permissions* →
   **Administration: Read-only** → *Save*; then **accept the permission update on each
   installation** (the org's and the account's — an added permission stays *pending* until the
   installation owner accepts it). `Read-only` is the whole grant: `Administration: write` is a far
   larger power — it can rewrite branch protection itself — and this read does not call for it.
   Finally, **re-mint**: an already-issued installation token keeps the scopes it was minted under,
   and `desktoken` reuses a cached token for **50 minutes**
   ([`desktoken.go:42`](../tools/desk/cmd/desktoken/desktoken.go), `cacheMaxAge = 50 * time.Minute`),
   so a correct grant can look like it did nothing until the cache turns over — force it with
   `desktoken <role> --fresh`.
2. **Add a `required_status_checks` rule to the branch's ruleset**, naming the checks the repo
   actually requires. The admin-free fallback then reads the set with no permission change at all.
   This fixes only the ruleset case — it cannot help a branch under classic protection — and it
   changes what the forge enforces at merge time, so it is a protection decision, not a docs one.

Prefer (1) as the standing configuration and treat (2) as the per-repo fix where the ruleset should
have named its required checks anyway; they are not exclusive.

**Which roles.** The **reviewer** App — the identity that runs `deskflip` — **REQUIRES** the grant;
without it, no PR is ever flipped ready on a repo whose required checks the rules API cannot read.
**Every** reviewer-App instance needs it, including a per-cell twin running on its own installation:
the permission is held per App installation, so granting it to one App does nothing for another. The
**desk** App **SHOULD** have it (board reads of the required set, `deskboard` policy-drift). The
**worker**, **verifier** and **inbound-lane** Apps do **NOT** need it — they never read branch
protection.

**Verify:** the App appears in the repo's installed-Apps list; a probe PR receives a review authored
by the reviewer-App **bot**, not a user account; the install's granted permissions include all three
of `pull_requests: write`, `issues: write`, `contents: write` (read them back — an added permission
stays *pending* until the account owner accepts it, so a toggle set is not yet a grant held); for the
reviewer App the same read-back also shows `administration: read` in the install's `.permissions`
(a toggle saved but not yet accepted on the installation reads as absent, not as granted); and
the desk tools' boot preflight reports `app-scopes-vs-duties` **checked-clean** for the role. Re-mint
the role's token **fresh** before you trust that reading: a cached token carries the grant it was
minted under for the rest of its reuse window, so a preflight run against a stale token re-reads the
old scopes and stays red after a correct grant.

*(This Verify clause used to assert the opposite — that the App has **no** `contents: write`. That
check is retired: it now fails every correctly provisioned reviewer.)*

## Windows adopters

Assay runs on **native Windows** — a `windows/amd64` process, not WSL. The Go tools (`statusgen`
and the desk binaries) cross-compile for Windows and ship as pinned, sha256-verified release
assets **when a release exists**. This section is the **Windows arm of the install step** every
scenario's `install-statusgen` references; an adopter on Windows follows their scenario *and* this
section at the install step. **WSL is a noted fallback for local development only** — WSL is Linux,
so a WSL install is a Linux install and is never the native-Windows claim itself.

**What the stream delivered, and what it did not — read this before claiming parity.** The
delivery layer is real: a Windows release matrix (`statusgen-windows-<arch>.exe` +
`desk-tools-windows-<arch>.tar.gz`, checksummed), a Go-native install path with the
sha256-verify-or-refuse control intact, and a portability triage of every shell-assuming surface.
Two honesty caveats travel with it, spelled out below: the SessionStart hooks need a documented
`bash`+`jq` workaround, and **no CI job runs anything on native Windows** (the native-Windows CI
was retired, #4106; the `windows/arm64` native smoke never ran). Do not read "runs on Windows" as
"every surface is native and CI-green" — read the specifics.

### The three-command install (Cursor + GitLab, channel E)

This is the **recommended route** for an adopter on Cursor, on the published release channel. It
has **one open gap**: on a clean host no command in it installs `deskinstall` itself (see
**[The first `deskinstall` on a clean host](#the-first-deskinstall-on-a-clean-host--an-open-gap)**
below). Until that closes, it is three commands plus one interim step, not three commands as
written. The full manual route survives complete below as the
**[Manual appendix](#manual-appendix--the-fifteen-step-windows-path)**. It covers every one of the
fifteen steps this collapses, and it is both the fallback for an adopter who cannot use the three
commands and the reference for what each command below actually does.

**1. Acquire.** Bootstrap the first binary, then pull the rest. The sha256 values come from the
committed manifest, so nobody transcribes one by hand (`windows-port/06`):

```powershell
git clone https://github.com/medici-finance/assay.git; cd assay
powershell -ExecutionPolicy Bypass -File scripts/bootstrap-windows.ps1 -Tag vX.Y.Z
```

`-Tag` must be the tag `plugins/assay/paired-versions.yaml` pins for `statusgen` on your
`windows-<arch>` line. The script refuses any other tag. It writes `%LOCALAPPDATA%\Assay\bin` to
your **user** PATH, which already-open shells do not see. Open a new shell, `cd` back into the
clone, get a first `deskinstall` (see the gap below), then:

```powershell
deskinstall --manifest plugins/assay/paired-versions.yaml --dest $env:LOCALAPPDATA\Assay\bin
```

*What it proves:* in a new shell, `statusgen --version` prints the pinned tag. Each line refuses
rather than warning and continuing on a sha256 mismatch, but they signal it differently:
- The **bootstrap** throws a `REFUSED: …` error. It does this on a digest mismatch
  (`scripts/bootstrap-windows.ps1:108`) and on every manifest-resolve failure (`:52-96`). Under
  `powershell -File` that is a non-zero exit (not `5`), and nothing is placed.
  The message text names the cause (for example `sha256 mismatch`). No CI job runs this
  refusal on native Windows (see the CI status below).
- **`deskinstall`** exits `5` (refused, nothing placed). A `deskinstall` built from this tree
  runs a second check after the sha256 one: it downloads each asset's Sigstore build attestation
  (`<asset>.sigstore.json`, from the same release) and refuses unless it verifies as SLSA
  provenance for those exact bytes, signed by this repo's release workflow (run by the push of
  the pinned tag, or by `workflow_dispatch` from `main`) and recorded in the public transparency
  log. A missing or failing attestation is the same exit `5`, and no flag skips the check. A
  `deskinstall` taken from an older release runs the checks that release shipped (sha256 only).

#### One command for the operator's own machine

On macOS and Linux, a repository whose `.assay-versions` on main pins `desk-tools-<platform>` (or
`desk-tools-<platform>.tar.gz`), `statusgen-<platform>` and `qualgen-<platform>` at one release
installs it with

```bash
sudo /opt/desk-tools/bin/deskinstall --pinned <checkout>
```

from any folder. Only the `deskinstall` in that directory does this, not a copy elsewhere. The pin
is the one on main of the checkout's `origin`, whichever repository that is; the branch and the
unfinished work in the checkout don't count. Each asset must match its pinned sha256 and carry an
attestation of the release workflow, the new programs must start, and then the whole directory is
exchanged in one step: a run that stops earlier leaves the installed release as it was. An older pin
than the installed release needs `--allow-older`, and so does any other pin when the installed build
has no place in the release order. One install runs at a time; a second is refused. If a program of
the installed release or the `MANIFEST.sha256` there is missing, differs or has another mode or
owner than it was placed with, the same command installs the release again. If all files match that
list, it downloads nothing, checks no signature and says so; `make desk-manifest` rewrites that list
from whatever is installed, so don't run it to mend a mixed directory. git runs as you, but in a new
login session without a terminal. The fetch cannot ask for a user name or password there, and a
credential helper that needs the keychain or a prompt may not work, even when the same fetch works in
your own terminal. An `origin` with an SSH URL and a key file that needs neither an agent nor a
passphrase does not depend on them. Anyone who can read such a key file can use it, and a fetch needs
no more than read access, so a read-only deploy key for this one repository is enough. The host key
must already be known, because nobody can confirm it there. A login shell that closes the
descriptors it inherits, as tcsh does, cannot be used: the command is refused. After an interrupt
the command ends what it started as you before it lets another install run. It cannot end a program
that left its process group, as `timeout` does; it then waits 5 seconds and says that something may
still be running. If the commit carries a `tools/plugin-sync.sh`, it runs last, as you, with
`--repo <checkout> --at <commit>`. sudo drops the environment, so `--claude-config-dirs "<dir> ..."`
and `--cells-root <dir>` give that script `CLAUDE_CONFIG_DIRS` and `CELLS_ROOT`. Exit code 7 says
that the release is installed but this sync did not finish clean, which includes a script that ends
its own process group, as `kill 0` does; 5 is a refusal.
On macOS, a running `cellctl` desk shows one notification with this command for each newly pinned
release. A program in the directory that the release does not ship is kept as it is. If it is not a
plain file that only root can change, the command refuses until you correct or remove it.

#### The first `deskinstall` on a clean host — an open gap

The bootstrap places only `statusgen`: `statusgen-windows-<arch>.exe` plus a `statusgen.exe` copy.
`deskinstall.exe` ships only inside `desk-tools-windows-<arch>.tar.gz`, which is the asset
`deskinstall --manifest` itself downloads. The release publishes no standalone `deskinstall` asset,
and `statusgen` has no install verb. So on a clean host, step 1's second command and step 2 both
need a `deskinstall` that nothing above has placed. #1693 tracks closing this. Until it does, get a
first `deskinstall` **outside** `--dest`. It must be outside because `deskinstall` rewrites every
file it places in `--dest`, and Windows does not let a running `.exe` overwrite itself. Two ways:

- **With a Go 1.27 toolchain.** From the clone root, run
  `go build -C tools/desk -o $env:TEMP\deskinstall.exe ./cmd/deskinstall`, then run step 1's
  second command as `& $env:TEMP\deskinstall.exe --manifest …`. That run places the pinned,
  sha256-verified release build of the whole toolchain, `deskinstall.exe` included, into `--dest`,
  and that copy serves step 2. **Read before using this route:** a `deskinstall` built from the
  current tree also requires each asset's build attestation, and **no release pinned today
  publishes one**, so this build refuses every currently pinned release (exit `5`, the refusal
  names the missing `.sigstore.json`). It works again once the release workflow uploads the
  attestation bundles and the pins move to a release that carries them. Until then, use the
  route below, or build from the pinned release's tag
  (`git checkout <tag>` before `go build`), which builds the installer that release shipped.
- **Without Go.** Download the asset for the pinned tag from
  `https://github.com/medici-finance/assay/releases/download/<tag>/desk-tools-windows-<arch>.tar.gz`,
  where `<tag>` and the sha256 are the `desk-tools:` block's `windows-<arch>` line in
  `plugins/assay/paired-versions.yaml`. Check the digest with a comparison that throws, rather
  than by eye (`Get-FileHash` prints uppercase hex and the manifest pins lowercase; `-ne` ignores
  case):
  `if ((Get-FileHash -Algorithm SHA256 <file>).Hash -ne '<sha256 from the manifest>') { throw 'REFUSED: sha256 mismatch' }`.
  Stop if it throws. Unpack it into a scratch directory with Windows' bundled
  `tar -xzf <file> -C <scratch>`, then run step 1's second command as
  `& <scratch>\deskinstall.exe --manifest …`. This route brings back the operator-copied digest
  that step 1 otherwise removes. That is why it is an interim route, not the recommended one.

Neither route runs in CI today. Both are read from the tree (the bootstrap script, the release
workflow's asset list, and `deskinstall`'s own install code), not observed on a Windows host.

**2. Place the Cursor harness.** For a release that publishes the versioned bundle,
use its exact tag (replace `vX.Y.Z`):

```powershell
deskinstall --harness cursor --release vX.Y.Z --forge gitlab --repo C:\src\myrepo --fetch --dry-run
deskinstall --harness cursor --release vX.Y.Z --forge gitlab --repo C:\src\myrepo --fetch
deskinstall --harness cursor --release vX.Y.Z --forge gitlab --repo C:\src\myrepo --fetch --check
```

The last command must exit 0. See [the Cursor install contract](#running-assay-on-cursor--a-second-first-class-harness)
for offline materialization, integrity checks, ownership, upgrades, and the explicit
source route for legacy releases without a bundle.

**3. Run the turnkey install.** Invoke `assay:install` inside Cursor. It scaffolds
(`statusgen init`), wires CI, and proves itself (`--lint == 0`, `--version` prints the pinned tag);
every never-autonomous step (reviewer identity, permission grants, merge/push/tag, private-repo CI
auth) still escalates to a human — see [`plugins/assay/skills/install/SKILL.md`](../plugins/assay/skills/install/SKILL.md).

**No Git-Bash/WSL anywhere in this sequence.** GitLab **fleet provisioning** (the seven role
service accounts and their tokens) is a separate, forge-scoped verb. It mints live credentials and
is its own `gate: human` act; see **[GitLab fleet provisioning](#gitlab-fleet-provisioning-deskfleet)**
below. It is not folded into the three commands above, because an adopter re-running the install
against an already-provisioned fleet should not re-mint credentials by default. One GitLab
operation still needs Git-Bash or WSL after install: **bulk PAT renewal**. See **Prerequisites**.

### Two install lanes — do not mix them

| Lane | When | What you pin | Need Go? |
|---|---|---|---|
| **Channel E (release)** | Adopter wants the published tag (example: `v0.26.0`) | `statusgen-windows-<arch>.exe` + `desk-tools-windows-<arch>.tar.gz` **tag + sha256** in `.assay-versions` | **No.** Bootstrap + `deskinstall` download verified assets. |
| **Channel D (source SHA)** | Adopter asked for `main` (or any commit that is **not** a release asset) | the assay commit SHA your CI clones and rebuilds — recorded in CI config, **not** as a `-source` `.assay-versions` line (see the channel-D lane below) | **Yes.** A Go 1.27 toolchain, `go build` of `statusgen` and the desk-tools, and CI that clones that SHA and rebuilds. Copying a release sha256 onto a source lane is a lie. |

`gh` is not required to *install* either lane. GitHub-shaped *desk* work still wants `gh`; GitLab-shaped desk work wants `glab` / `--forge gitlab`, not a GitHub App PEM path.

### Prerequisites
- A **native 64-bit Windows host** (Windows 10 / 11 or Windows Server), `windows/amd64`. The
  `windows/arm64` binaries are published and checksummed; neither architecture is CI-run on
  native Windows (see **CI status**). An arm64 host installs the same way, with that caveat stated.
- **PowerShell** (ships with Windows) — for the ~5-line first-install bootstrap (channel E).
- **Channel E:** **No Go toolchain and no `gh` are required to install.** The adopter downloads the
  *pinned release binary*, not a from-source build: the bootstrap fetches over `Invoke-WebRequest`
  and the Go-native installer over `net/http`.
- **Channel D:** a **Go 1.27** toolchain on `PATH` (or a documented portable install) **is**
  required. There is no checksummed Windows asset for an unpublished SHA.
- **`git`** — needed to clone Assay (bootstrap script lives **in this repo**, not on a blank
  adopter machine) and to run desks. `gh` is GitHub-desk only.
- **Git-Bash (or WSL, local dev only): not needed to install, but two jobs still need it.**
  - Claude Code's **SessionStart hooks** need `bash` + `jq` (see **Known gaps**). **Cursor does not
    use those hooks.**
  - On GitLab, **bulk PAT renewal** needs it. Initial GitLab **fleet provisioning** is native Go
    on every OS, Windows included: `deskfleet provision` / `deskfleet labels` (`windows-port/08`,
    see **[GitLab fleet provisioning](#gitlab-fleet-provisioning-deskfleet)**). Routine per-role
    rotation while the fleet runs is native too (`desktoken --forge gitlab <role>`). But
    `deskfleet provision` mints a PAT only for an account it creates in that run, and the default
    lifetime is 7 days (`--pat-expiry-days`). Re-minting PATs for accounts that already exist, for
    example after an idle fleet's PATs expire, is
    `tools/renew-fleet-gitlab-tokens.sh` (bash + `glab`, the GitLab runbook §2g). That script
    has no native equivalent until `windows-port/16` ships `deskfleet renew`. A GitLab adopter on
    Windows therefore still needs Git-Bash or WSL for renewal, **on either harness**.

  `tools/create-fleet-gitlab.sh` is different. It survives only as a **labelled fallback** for
  initial provisioning (#1646), run from Git-Bash or WSL, never as a prerequisite. It is now a bash
  adapter onto the Go command `deskgitlab create`, which takes the same flags and runs natively.
  On Windows, token files it mints are **copied**, not `ln -s`'d (see the GitLab runbook).

### Config home, PATH, and child processes (Windows-specific)

- Place binaries in `%LOCALAPPDATA%\Assay\bin` and put that directory on the **user** PATH. A
  `deskinstall` that succeeds in one session does not update already-open shells.
- Config home is `%USERPROFILE%\.config\assay` (`os.UserHomeDir()`). Spawned mint/preflight
  children that drop `USERPROFILE` / `HOME` report the roster **absent** even when the parent
  already loaded it. Inherit both, or set `ASSAY_CONFIG_HOME` to the directory that holds
  `roster.env` and role tokens. A GitLab adopter should **not** be told to point that variable at
  GitHub App PEM files.
- **Roster / token-file permissions — use an owner-only ACL, not `chmod`.** Go reports NTFS
  files and directories with synthetic POSIX bits (a normal file reads `0666`), so the old
  group/world-writable mode check misfired on Windows. Do **not** document `chmod` as the Windows
  fix: a `chmod 600` that reports `0600` without tightening the DACL is not what the check wants.
  On native Windows the roster owner check is now **ACL-aware** (#640/#641) — it accepts a roster
  owned by the invoking user and writable by no principal but the owner (plus SYSTEM /
  Administrators) and refuses any foreign write-capable principal — and GitLab token custody uses
  the same owner-only ACL evaluation (#667), with read access held to the same bar as the Unix
  `0600` rule: a token file must be readable and writable only by its owner (plus SYSTEM /
  Administrators), so any other principal holding read access — a group such as Everyone,
  Authenticated Users or Users, or a grant inherited from the parent folder — is refused too.
  Lock the **folder** that holds the roster and role tokens (the config home, or your
  `ASSAY_CONFIG_HOME`) with an owner-only ACL that files created in it inherit, e.g.
  `icacls <dir> /inheritance:r /grant:r "%USERNAME%:(OI)(CI)F"`, then lock each file already in
  it the same way, e.g. `icacls <file> /inheritance:r /grant:r "%USERNAME%:F"`. The folder lock
  is the part that lasts: the desk tools re-create credential files (a GitLab token rotation
  replaces the file, and a GitHub App token is written fresh on first mint), and a new file takes
  its folder's inheritable ACL, so a lock placed on the file alone is lost the next time the tool
  re-creates it.

### Install path — the pinned, verify-or-refuse flow (channel E)
The Windows **release** install mirrors the Unix acquire→verify→place flow, with the
**sha256-verify-or-refuse control as the first post-download step** — a mismatch **refuses** and
places nothing; it never warns-and-continues.

1. **Clone or unpack this repo** so `scripts/bootstrap-windows.ps1` exists on disk. The script is
   not a standalone gist.
2. **Bootstrap the first binary** (solves the chicken-and-egg: you need a binary to run the
   installer). Run `scripts/bootstrap-windows.ps1`, passing the pinned tag and the sha256 copied
   from the release's `paired-versions.yaml` / `checksums.txt` — the bootstrap never invents a hash
   of its own:

   ```powershell
   powershell -ExecutionPolicy Bypass -File scripts/bootstrap-windows.ps1 `
     -Tag v0.26.0 -Arch amd64 `
     -Sha256 fa549fa1e19a0006ef109c61265aab397d528f7c69aa9181ee963a5f8d9b2f39
   ```

   It downloads `statusgen-windows-amd64.exe`, computes its SHA256, and **REFUSES on mismatch**
   ("no unverified bytes installed") before placing the verified binary in `%LOCALAPPDATA%\Assay\bin`.
3. **Install the rest with the Go-native installer.** `deskinstall` resolves the pinned tag +
   per-platform sha256 from the plugin-shipped `paired-versions.yaml` (never a floating ref),
   downloads `statusgen-windows-<arch>.exe` and `desk-tools-windows-<arch>.tar.gz`, **verifies each
   sha256 and refuses on any mismatch** (nothing placed on a bad hash), then — in a `deskinstall`
   built from this tree — **verifies each asset's build attestation** (`<asset>.sigstore.json`
   from the same release) **and refuses on any failure**, then installs the verified binaries
   into a `PATH`-resolvable dir:

   ```powershell
   deskinstall --manifest paired-versions.yaml --dest $env:LOCALAPPDATA\Assay\bin
   ```

   Exit `0` = installed & verified; exit `5` = refused (hash mismatch, missing or failing
   attestation, absent pin, or bad input).
   On a clean host nothing above has placed `deskinstall` itself (step 2 fetches only
   `statusgen`). See
   **[The first `deskinstall` on a clean host](#the-first-deskinstall-on-a-clean-host--an-open-gap)**
   for the interim routes.

The install fork — a **Go-native installer with a thin PowerShell bootstrap**, chosen over a pure
PowerShell script — was a maintainer decision: it keeps the security-critical hash-verify in one
tested Go implementation and confines PowerShell to a trivial, auditable download-and-verify.

### Running a brief's Verify table on Windows — the harness container is the supported runner
`statusgen verifyrun` executes each Verify row under `bash -o pipefail`. On native Windows a
pipefail bash is unreliable — `bash.exe` is often the WSL launcher, which with no distro installed
exits before the row runs — so verifyrun honestly records those rows **could-not-run**, not a false
pass and not a false fail. The **supported execution-witness runner on Windows is therefore the
Linux harness container, not a native shell**:

```powershell
statusgen verifyrun example-stream/01 --sandbox container --image ghcr.io/medici-finance/assay/desk-tools@sha256:<64 hex>
```

statusgen starts one container for each check, from the pinned image (take the `digest` of
`harness:` in `paired-versions.yaml`, never a floating `latest`), without network and with a
read-only root. It writes the result on the host. It needs Docker Desktop with the **Linux-container
backend**; the image is Linux whichever host launches it. A check that needs a login or a service
names it, and `--grant <NAME>` hands it over; no file of credentials is mounted.

**Bind-mount caveats, so a could-not-run row's cause is legible:**
- **NTFS mtime is coarse.** Nothing in this path keys a cache on mtime — the brief parse keys on
  content hash — so a coarse-mtime bind mount cannot serve a stale parse.
- **The exec bit may not survive the mount.** A row that runs a repo-local script directly
  (`./x.sh`) can hit exit 126 (found, not executable) if the mount does not preserve the POSIX
  executable bit; verifyrun records that as **could-not-run with the reason**, never a silent skip or
  a forced pass. Invoke the interpreter explicitly (`bash ./x.sh`) for a row that must stay runnable
  under the mount.

**Native-Windows-shell rows — the `Shell` column is the narrow exception, not the default.** A
Verify row that genuinely needs to test **Windows-native** shell behaviour (cmd/pwsh quoting, a
`.ps1` code path) marks itself with the per-row `Shell` column (#1427) so it runs under that shell
instead of bash. Use it ONLY when the row's subject *is* the native shell; the container above is the
default runner for everything else, including the ordinary offline Verify rows a brief carries.

### Pin the Windows assets in `.assay-versions`
**Channel E:** pin the Windows release exactly as any other platform (CORE `install-statusgen`): one
line per platform you install on, `<artifact> <tag> <sha256>`, re-pinned — never edited in place —
on an upgrade so the bump shows in a diff. The Windows artifact names carry `.exe`:

```
statusgen-windows-amd64.exe  v0.26.0  fa549fa1e19a0006ef109c61265aab397d528f7c69aa9181ee963a5f8d9b2f39
statusgen-windows-arm64.exe  v0.26.0  9b01f839841742634377dd1b8c70e07503fe905ed32b14f3e19345c722f313c6
```

(These are the `v0.26.0` pins from `plugins/assay/paired-versions.yaml`; the desk-tools tarballs
`desk-tools-windows-<arch>.tar.gz` pin the same way.) `windows/arm64` is pinned and checksummed
like any other platform; only a *native* `windows/arm64` run is missing (see below), never its
release asset.

### CI status — native Windows is not CI-proven

No CI job runs on a native Windows runner. The Windows CI leg (`windows-port/04`) and the other
native-Windows workflows were retired (#4106). Nothing in CI now executes `statusgen` or the desk
tools on Windows, runs the Windows PowerShell 5.1 parse check, or exercises
`bootstrap-windows.ps1`'s runtime sha256 refusal of a tampered download. The Windows claims in this
section rest on the Go code paths, the cross-compiled builds and earlier recorded runs, not on a
current CI run.

What CI still covers runs on Linux. The `windows/amd64` and `windows/arm64` release assets are
cross-compiled and checksummed in `release.yml`, and their sha256 pins in
`plugins/assay/paired-versions.yaml` are unchanged. `ci.yml`'s `desk-platform-compile` job vets
the desk tools and compiles their test binaries for `windows/amd64` without running them.
`winparity.yml` keeps the Windows build's
target set equal to the `Makefile`'s, and a build-test guard rejects any `*.ps1` carrying a
non-ASCII byte without a UTF-8 BOM. The native `windows/arm64` smoke was never run.

### Known gaps — documented workarounds
The portability audit (`docs/streams/windows-port/portability-audit.md`) triaged every
shell-assuming surface. Most run natively as-is: the `git`/`gh` shell-outs are argv-based (no shell
interpolation); the config home resolves via `os.UserHomeDir()` to `%USERPROFILE%\.config\assay`;
real filesystem paths go through `filepath.Join`. The one adopter-facing surface the audit triaged
**`documented-workaround`** — state the manual step honestly, do not assume it just works:

- **SessionStart hooks** (`plugins/assay/hooks/inject-resident-rules.sh`, `inject-board-state.sh`,
  wired via `plugins/assay/hooks/hooks.json`'s `bash "…"` command). The audit's disposition and
  note, verbatim:

  > Windows Claude Code ships no `bash`/`jq` by default. `hooks.json`'s `bash "…"` command string
  > is the load-bearing SessionStart mechanism (delivers the resident operating rules) and is
  > itself POSIX-only — rewriting it to a portable invocation is a plugin-host-level change, not a
  > per-hook fix, so the cheap near-term answer is a documented prerequisite (Git-Bash/WSL provides
  > `bash`+`jq`) rather than a port. Revisit if the plugin host ever supports a per-OS hook command.

  **Workaround for the adopter:** install **Git-Bash** (which ships `bash` + `jq`) so the hooks
  run; or run inside **WSL for local dev only** — never presented as the native-Windows claim
  itself.

The rest of the audit's `needs-port` rows were closed by the install path above (the
`sudo make desk-install` POSIX install and the push-guard shim / `/opt` assumptions) or are
internal to the desk pipeline, not surfaces an adopter touches directly.

### GitLab fleet provisioning (deskfleet)

`windows-port/08` replaced the bash+curl+jq `tools/create-fleet-gitlab.sh` dependency with a
native Go verb for a Windows (or any-OS) adopter on GitLab — **`gate: human`**, because it mints
and persists live credentials:

```powershell
deskfleet provision --group mygroup --prefix myorg --project mygroup/myproject `
  --owner-token-file $env:USERPROFILE\.config\assay\gitlab-owner.token
```

Keep the group-owner PAT file in the **config home** (`%USERPROFILE%\.config\assay`, or your
`ASSAY_CONFIG_HOME`), under the owner-only ACL described in **Config home, PATH, and child
processes**. Never keep it in a repo checkout, where a stray `git add` can commit it. A bare
relative `--owner-token-file gitlab-owner.token` resolves against the current directory.

It creates the seven role service accounts, their group memberships, and — for each account this
run created — one PAT, written **owner-only** to `gitlab-<role>.token` under `--out-dir` (default:
the config home, exactly where `desktoken --forge gitlab <role>` reads it) — no `ln -s`/copy step,
because the file already has the name the toolchain reads. With `--project` it also protects
`main`, sets MR approvals, protects release tags, and sets the pipeline/discussion merge checks.
`--dry-run` enumerates every action with zero network calls; always run it first. The label set is
`deskfleet labels --forge gitlab …` (see **create-labels**, above) — the same verb also creates the
GitHub set, forge-neutral. Requires `GITLAB_API_BASE` (the REST v4 base; no default host — see the
GitLab runbook). Full reference, custody rules, and the tier ladder:
[`adopting-assay-gitlab.md`](adopting-assay-gitlab.md).

The two bash scripts do not have the same standing:
- **`tools/create-fleet-gitlab.sh`** is a **labelled fallback** for initial provisioning, run from
  Git-Bash or WSL (#1646). It is not a prerequisite for a Windows adopter, and not the path this doc
  points a new adopter at.
- **`tools/renew-fleet-gitlab-tokens.sh`** is **not** a fallback. It is the **only** bulk renewal
  path today (bash + `glab`, the GitLab runbook §2g). `deskfleet` has no renew verb: a re-run of
  `deskfleet provision` against accounts that already exist mints nothing new for them. So once the
  fleet's PATs lapse (7 days by default), a Windows GitLab adopter re-mints them from Git-Bash or
  WSL. That stays true until `windows-port/16` (`deskfleet renew`) lands.

### Channel D — from-source Windows (when there is no release asset)

Channel D is the sanctioned source fallback (CI fetch-and-run at a pinned git ref): a runner clones assay at one immutable commit and rebuilds
the tools per run. It pins the **git ref your CI checks out**; it does **not** write a `-source`
line into `.assay-versions` (see the note below).

1. Clone this repository at the SHA the adopter named, and pin **that full 40-hex commit SHA** in
   your CI config as the ref CI checks out — an immutable commit, never a moving branch name.
2. `go build` `statusgen` and the desk-tool cmds into `%LOCALAPPDATA%\Assay\bin` (same dest as
   channel E). `statusgen --version` will print the bare string `dev` (no `-ldflags` version
   stamp on this lane, so no shortsha and no `v*` tag) — that is expected.
3. Scaffold with `statusgen init --forge <github|gitlab> --root <adopter>`. Your CI should
   **clone that SHA and `go build`**, not `gh release download` a tag the SHA never published.
4. Do **not** fill `.assay-versions` with `v0.26.0` (or any other release) sha256s for this lane;
   a source lane runs the commit you cloned, not a published binary.

> **Channel D does not use a `-source` `.assay-versions` pin line.** The `statusgen-source` /
> `desk-tools-source` pin is a *separate* mechanism — release provenance (#519) — whose grammar is
> `<artifact> <tag> <40-hex-commit-SHA>`: field 2 is a **published release tag** and field 3 is the
> **40-hex git commit** that tag was built from (`tools/desk/cmd/desksourceguard/verify.go`;
> `tools/desk/README.md`). An unpublished `main` SHA has no such tag, so it cannot be recorded as a
> `-source` line, and the literal string `channel-D` is never a field in that grammar. Pin the
> commit in CI (step 1) instead.

**How the board tools prove the binary on a source lane — and the stale-pin trap.** Because a
channel D `.assay-versions` carries **no** statusgen / desk-tools pin line at all (the `-source`
grammar above is release-only), there is nothing in `.assay-versions` for a board/dispatch tool
to resolve a pin from — a live channel D install that (wrongly) wrote `statusgen-source <sha>
channel-D` lines and then ran `deskboard dispatch` failed with **no statusgen pin**, because
those lines are not the release pin the tool reads. That is expected on this lane, not a
misconfiguration: **the running binary IS the provenance, and you prove it from the binary, not
from `.assay-versions`.** `statusgen --version` on this lane prints only the bare string `dev`
(no `-ldflags` stamp, so no sha at all) — there is nothing in that output to match against the
CI-pinned commit, and statusgen cannot be sha-pinned on a source lane this way. The desk-tools'
`--version` prints `sourceSHA=<shortsha>` — a **short** git SHA (`git rev-parse --short HEAD` at
build time) — which prefix-matches the 40-hex commit your CI clones and rebuilds (step 1); that
comparison is what establishes what ran, for desk-tools. A `-source` / `channel-D` line you find
in a source-lane `.assay-versions` still satisfies no `deskpins --check` rule, and it is not what
proves this lane — so prefer the CI-pinned commit of step 1 and do not fabricate a release pin
line to work around anything.

**The board tools no longer read a source-only pin file as "no pin" (#1122).** #896 asked whether
they should *accept* a source pin rather than only a release pin; for the statusgen pin the answer
is now yes. `deskboard dispatch` / `awaiting`, and the dispatch stage of `throughput`, look for the
bare `statusgen ` line, then this host's `statusgen-<os>-<arch>` line, and then a
`statusgen-source` line — so a pin file carrying only source lines resolves a pin and the board
runs, instead of exiting 6 and leaving Next-up could-not-check. The source line reports the release
tag it names when it has one (comparable against `statusgen --version`), else the 40-hex commit;
one that carries neither is refused with a reason that says so and names channel D, never with
"no statusgen pin". Two things this does **not** change: a release line still wins when the file
carries both, and a present-but-malformed release line still fails closed rather than being
quietly replaced by a source line. Nor does it move the provenance: on this lane the running
binary is still what you prove, per the paragraph above.

> **Never treat a `deskboard` pin-drift as an all-clear board.** A source-lane install can print
> `sourceSHA=<newer>` from a binary built more recently than the commit a role worktree was
> built or pinned at — the board tool and the worktree are then out of step. That is a
> **could-not-trust** state, not a pass: **rebuild the worktree's tools from the pinned commit,
> or re-pin in a dedicated PR** — never read a stale-pin `deskboard` as an authoritative board.

### Signing from-source Windows builds — opt-in Authenticode self-sign

From-source Windows builds (`scripts/build-windows.ps1 desk-build` / `desk-install`, and the
Channel D loop above) emit **unsigned** PE files into `%LOCALAPPDATA%\Assay\bin`. Host antivirus
sometimes quarantines or blocks a freshly written unsigned Go PE on first run — both the
inbound-scan tools that embed detector catalogs and, per a field report, ordinary desk-tool PEs
flagged by an ML heuristic (`Heur.AdvML.D`, "Risk Found / access denied"). That is a
false-positive class for unsigned binaries, **not** a claim the tools execute what they scan.

`build-windows.ps1` carries an **opt-in** `-Sign` switch that Authenticode-signs the built PEs
with a **local, self-signed code-signing certificate**. It is **off by default**: without `-Sign`
the build is byte-for-byte the previous unsigned behaviour and requires no cert, no network, and
no trust-store change. Signing runs **before** `desk-manifest` hashes the binaries, so
`MANIFEST.sha256` matches the signed bytes on disk (signing changes the sha256).

**One-time setup — create a code-signing cert and trust it on THIS machine only.** Use a
**code-signing** (EKU `1.3.6.1.5.5.7.3.3`), *not* a TLS/server-auth, certificate. The example
subject `CN=Assay local tools` is an example — pick your own; the script's last-resort lookup
matches that subject, or use `-CertThumbprint` / `$env:ASSAY_CODESIGN_THUMBPRINT` for any subject.

```powershell
# 1. Create a code-signing self-signed cert in your OWN user store:
$cert = New-SelfSignedCertificate `
  -Subject 'CN=Assay local tools' -Type CodeSigningCert `
  -CertStoreLocation Cert:\CurrentUser\My `
  -KeyUsage DigitalSignature -KeyExportPolicy NonExportable

# 2. Trust it on THIS machine only (per-user CurrentUser stores):
$cer = Join-Path $env:TEMP 'assay-codesign.cer'
Export-Certificate -Cert $cert -FilePath $cer | Out-Null
Import-Certificate -FilePath $cer -CertStoreLocation Cert:\CurrentUser\TrustedPublisher | Out-Null
Import-Certificate -FilePath $cer -CertStoreLocation Cert:\CurrentUser\Root | Out-Null  # Trusted Root (per-user)
Remove-Item $cer

# 3. Re-run the build after every rebuild, opting in:
pwsh -File scripts/build-windows.ps1 desk-install -Sign
```

The cert is resolved, in order, from `-CertThumbprint`, `$env:ASSAY_CODESIGN_THUMBPRINT`, then the
subject `CN=Assay local tools` in `Cert:\CurrentUser\My`. **If `-Sign` is set and no code-signing
cert is found the build fails closed** with this same snippet — it never silently ships unsigned
files past a `-Sign` request. (`desk-build` also removes-then-writes each `dist\*.exe`, so a
sign → rebuild → re-sign loop works where `go build -o <existing.exe>` would refuse to overwrite a
signed PE.)

**Trust implications — read before importing to Trusted Root.**

- Importing to `Cert:\CurrentUser\Root` makes **this user** trust anything the cert signs **as a
  root CA**. Scope it tightly: **code-signing EKU only**, **CurrentUser** store, **this machine
  only**. Keep the private key **NonExportable**; never copy it to another machine or the
  machine-wide `LocalMachine` store.
- **Removing the trust later:**

  ```powershell
  Get-ChildItem Cert:\CurrentUser\Root, Cert:\CurrentUser\TrustedPublisher, Cert:\CurrentUser\My `
    | Where-Object { $_.Subject -eq 'CN=Assay local tools' } | Remove-Item
  ```

- **Honest limit.** A self-signed publisher **names the publisher**; it does **not** guarantee host
  AV ignores the files, and it will **not** clear an ML/heuristic verdict such as `Heur.AdvML.D`.
  The control that actually silences that heuristic is a **per-machine folder exception** on the
  install dir (`%LOCALAPPDATA%\Assay\bin`, and `tools/desk/dist` if you run from `dist`) in your
  endpoint product. Signing is still the right default for a local PE — it names the publisher —
  but the exclusion is the thing that stops the quarantine. Do **not** use `chmod` as a Windows
  trust fix (see the Windows adopters section).

**Follow-on (not in this change): signing published release assets.** Authenticode-signing the
published `statusgen-windows-*.exe`, `qualgen-windows-*.exe`, and the PE files inside
`desk-tools-windows-*.tar.gz` **before** `checksums.txt` is written needs a **real (org or EV)
code-signing certificate** held as a release secret and a change to `.github/workflows/release.yml`
— both human acts. Until such a certificate exists the release assets stay **unsigned**; this
section does not pretend otherwise, and no pin claims a signature that is not there.

### Manual appendix — the fifteen-step Windows path

The **[three-command install](#the-three-command-install-cursor--gitlab-channel-e)** above is the
recommended route. Every step below still works standalone — this is both the fallback for an
adopter who cannot or does not want to run the three commands, and the reference for what each of
those commands actually does underneath. Nothing here is retired by the collapse above.

1. **Clone the repo.** `git clone https://github.com/medici-finance/assay.git; cd assay` —
   `scripts/bootstrap-windows.ps1` is not a standalone gist; it lives in this checkout.
2. **Bootstrap the first binary with a hand-copied sha256.** Copy the tag + sha256 for
   `windows-amd64` out of `plugins/assay/paired-versions.yaml` yourself and pass them explicitly:
   `powershell -ExecutionPolicy Bypass -File scripts/bootstrap-windows.ps1 -Tag v0.26.0 -Sha256
   <copied hash>` (the three-command route lets the script resolve both from the manifest
   instead). The sha256-verify-or-refuse control is unchanged either way.
3. **Put `%LOCALAPPDATA%\Assay\bin` on PATH by hand** (open a new shell after) — see **Config
   home, PATH, and child processes** above.
4. **Run `deskinstall` for the rest of the toolchain.** `deskinstall --manifest
   plugins/assay/paired-versions.yaml --dest $env:LOCALAPPDATA\Assay\bin` — downloads and
   sha256-verifies `desk-tools-windows-<arch>.tar.gz`, refusing on any mismatch, then (in a
   `deskinstall` built from this tree) verifies its build attestation, refusing on any failure. Step 2 does not
   place `deskinstall` itself. For how to get the first one, see
   **[The first `deskinstall` on a clean host](#the-first-deskinstall-on-a-clean-host--an-open-gap)**.
5. **Pin the Windows assets in `.assay-versions`** — see **Pin the Windows assets** above; one
   line per platform, `<artifact> <tag> <sha256>`.
6. **Install Git-Bash** for three things: the SessionStart hooks (Claude Code only), the GitLab
   fleet script on this manual route (step 12), and GitLab bulk PAT renewal on either route
   (`tools/renew-fleet-gitlab-tokens.sh`, until `windows-port/16`). See **Prerequisites** above.
7. **Scaffold with `statusgen init`** (the CORE `first-board` primitive).
8. **Copy `plugins/assay/skills/*` to `.cursor/skills/`** (or `.agents/skills/`) in the adopter
   repo — Cursor's `deskinstall --harness cursor` automates steps 8-10.
9. **Copy `plugins/assay/references/*.md`** alongside as a SIBLING of the skills root, so the
   skills' `../../references/*.md` includes resolve — copying only `skills/` leaves them dead.
10. **Write the `AGENTS.md` bindings** by hand (merge `plugins/assay/codex/AGENTS-assay.md`'s
    fragment between stable `assay:bindings` delimiters, so a re-run replaces the block instead of
    duplicating it), naming `glab`/`--forge gitlab` on GitLab, not bare `gh`.
11. **Put the desk binaries on PATH again for Cursor** — the same `%LOCALAPPDATA%\Assay\bin` entry
    step 3 wrote; Cursor does not add it for you.
12. **Run `tools/create-fleet-gitlab.sh` from Git-Bash or WSL.** Native PowerShell cannot run
    it (the bash adapter); `deskgitlab create` with the same flags runs natively. Read the owner PAT from its owner-only file in the config home, not typed inline, so it
    stays out of shell history:
    `GITLAB_TOKEN="$(cat <config-home>/gitlab-owner.token)" tools/create-fleet-gitlab.sh --group
    mygroup --prefix myorg --project mygroup/myproject`. `deskfleet provision` (see **GitLab fleet
    provisioning** above) replaces steps 12-14 in one native command. Step 15 still applies,
    because `deskfleet` reads `GITLAB_API_BASE` too.
13. **Copy each `<prefix>-<role>-bot.token` to `gitlab-<role>.token`** in the config home (no
    `ln -s` on Windows) — see [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md) §2.
14. **Lock each token file to an owner-only ACL** — `icacls <file> /inheritance:r /grant:r
    "%USERNAME%:F"` (and the folder that holds them, so a re-minted file inherits the lock) — see
    **Config home, PATH, and child processes** above.
15. **Export `GITLAB_API_BASE`** in the shell or session-bootstrap that invokes the desk verbs —
    no default host, and it is not a `roster.env` key (see [`adopting-assay-gitlab.md`](adopting-assay-gitlab.md)).

Plus the **create-labels** primitive (`deskfleet labels`, or the `gh label create` lines, or
the GitLab script) — not numbered above because it is shared with every adopter, Windows or not.

## 3a. What the bundle delivers by itself — and what you still have to write

The install leaves you with working skills and **two things that behave very differently**. Read
both before you tell anyone the adoption is finished.

### The `SessionStart` hook — the METHOD, delivered automatically, in every session

`install-desk-plugin` also installs `plugins/assay/hooks/`, which registers a `SessionStart` hook
injecting the method's portable resident rules — isolation, evidence-not-claims, neutral-dispatch
wording, push policy, attribution, and the rest — into the model's context, and shows you one line
saying so. **Do not copy those rules
into your own instruction file.** The hook is their single home; a duplicated copy is the overlap
the precedence rule below calls a bug.

**Scope — this fires in EVERY session, in EVERY project.** `hooks/hooks.json` registers with
`"matcher": "*"`. There is no per-project or per-skill narrowing: once the plugin is installed,
every session you start receives the payload, not only sessions that invoke an `assay:*` skill.
Measured on `main` as this is written: **10 numbered rules, 2795 characters (2807 bytes UTF-8)**
of `additionalContext` added to each of those sessions' context. `jq` must be on `PATH` — the script
fails closed (session starts with no rules) if it is missing. The opt-outs are recorded once, in
[`plugins/assay/hooks/README.md`](../plugins/assay/hooks/README.md): install per-project rather
than globally, or drop `hooks/` from your copy and rely on the `assay:*` skill bodies alone.
Adopt that trade deliberately; do not discover it.

**Verify:** `bash plugins/assay/hooks/inject-resident-rules.sh | jq -r '.hookSpecificOutput.additionalContext | length'`
prints the character count above (`| jq -j .hookSpecificOutput.additionalContext | wc -c` gives the byte count), and the
numbered rules in that output are the complete set your sessions receive.

### Your own instruction file — the LOCAL BINDINGS, which nothing can deliver for you

The hook carries method. It cannot carry **your repo's bindings**, because it does not know them.
That half goes in your repo's own agent instruction file (`AGENTS.md`, `CLAUDE.md`, or whatever
your harness reads) — a file that is **repo-local**: it documents how to work in *that* repo, and
adopters never clone this one.

#### Running Assay on Cursor — a second first-class harness

Assay is the method, not the harness: the CLI tooling, the `SKILL.md` skills, and the `AGENTS.md`
instructions run on any agent that reads them — the capability table in
[how-assay-works.md](./how-assay-works.md) gives the concrete mapping per harness. Capability
bindings: [`plugins/assay/references/cursor.md`](../plugins/assay/references/cursor.md).

**Cursor has no `/plugin marketplace add`.** Do not run the Claude Code `/plugin`
commands in Cursor and call the harness unsupported when they no-op. Cursor has two
routes of its own, and they track different things:

- **Versioned copy-skills (below) pins a release.** It places the bundle of one umbrella
  tag, and `.cursor/assay-managed.json` records that release's plugin `version`. Read the
  field to see what a repo holds; `upgrade-assay --harness cursor` moves it to the latest
  stable tag or a named one. Pick this route when you need to know which release you run.
- **The Cursor plugin follows a branch.** This repo carries a Cursor marketplace at
  `.cursor-plugin/marketplace.json`, pointing at `plugins/assay/.cursor-plugin/plugin.json`.
  Assay is not in the public Cursor Marketplace, so the route is a Teams/Enterprise
  **Import from Repo**. Cursor re-indexes the tracked branch on push (Auto Refresh) or
  on **Refresh**. It does not use the manifest `version` to decide on updates, and its
  docs describe no tag pinning. The default branch carries the *next* patch version
  after each release, so an import that tracks it reports that unreleased version.

The in-editor agent is the path most adopters actually use; headless `cursor-agent` remains the
automation/smoke surface (brief 13) and is **not** a prerequisite for copying skills.

**This is the authoritative account of the Cursor install.**
[`plugins/assay/references/cursor.md`](../plugins/assay/references/cursor.md) § **Install** links
back here rather than carrying a second copy of the steps (`windows-port/09`) — read that file for
the capability bindings, this section for the install steps.

**Versioned install.** Releases that publish `cursor-bundle.tar.gz` support placement
without an Assay checkout. Select a published umbrella version explicitly:

```sh
deskinstall --harness cursor --release vX.Y.Z --repo <repo> --forge github --fetch --dry-run
deskinstall --harness cursor --release vX.Y.Z --repo <repo> --forge github --fetch
deskinstall --harness cursor --release vX.Y.Z --repo <repo> --forge github --fetch --check
```

Use `--forge gitlab` for GitLab. Without `--fetch`, materialize the selected release's
`checksums.txt` as `releases/vX.Y.Z.checksums.txt` and its bundle as
`releases/vX.Y.Z.cursor-bundle.tar.gz`; `--releases <directory>` changes that location.
Every network request is opt-in and announces its exact target before contact.
The selected composition's SHA-256, the internal version, and a closed per-file
manifest must all match before any adopter file is written. This proves integrity
against that composition, **not build provenance**. Binary installation remains a
separate operation with its existing mandatory Sigstore verification.

Legacy releases without the bundle or its digest refuse; there is no fallback to a
floating checkout. The source route remains available explicitly:
`deskinstall --harness cursor --bundle <clone>/plugins/assay --repo <repo> --forge github`.
That route uses local source, without claiming release verification. It permits a
missing optional rule for older source trees; versioned bundles require the rule.
Both routes run before `assay:install`, because they place that skill into Cursor.

**Upgrade an existing adopter.** Use the existing version resolver and migration
runner through `upgrade-assay --root <repo> --harness cursor --to vX.Y.Z --fetch --dry-run`.
Omit `--to` to select the latest stable umbrella tag. The command prints the release
the inventory records beside the one selected. Inspect the plan, then apply the same
command without `--dry-run`; finish with `--check`. A Cursor upgrade places the verified bundle before advancing
`.assay-versions` and does not print Claude marketplace commands. `--check` is
read-only and reports drift with exit 1; unavailable or unverifiable bundles refuse.
A same-version upgrade still verifies the bundle and checks/repairs missing generated
files. It never silently overwrites local edits.

**Ownership.** `.cursor/skills/`, sibling `.cursor/references/`, and
`.cursor/rules/assay.mdc` come from the canonical bundle. Generated text identifies
its source. `.cursor/assay-managed.json` records owned file hashes and the placed plugin `version`
(absent only for a source tree with no plugin manifest); it is generated,
not an authorization boundary against a writer who can change the repository.
Sync retires only previously owned, unchanged files no longer in the source set.
Unrelated files and bytes outside the bounded `AGENTS.md` bindings are preserved.
Unmanaged collisions, edited owned files, malformed bindings, and symlinked paths
refuse before placement. Keep repository-specific instructions outside that block.
The operation is preflighted and retryable, not a cross-file transaction.

**Desk binaries on PATH** are still required (Windows:
`%LOCALAPPDATA%\Assay\bin`). Cursor does not need Claude's SessionStart hooks or
Git-Bash for resident rules. Its native `AGENTS.md` and `.cursor/rules` channels
carry them; `gh`/`glab` remain optional convenience CLIs.

**Isolation** — Cursor's background agents run in isolated git worktrees, so parallel workers
isolate natively there; on the headless CLI, worker isolation follows the same `git worktree`
discipline every harness uses, and where the sandbox cannot create a worktree the worker
**refuses** rather than working in a shared checkout — the isolation floor never degrades.

The one **parity** acceptance step is a live smoke run on a Cursor install, run against the
scripted Cursor smoke protocol checklist ([`cursor-smoke-protocol.md`](./cursor-smoke-protocol.md)) — a full desk loop
(dispatch → isolated worktree → draft PR → one review cycle) on both surfaces, headless-first,
not just a single skill invocation. That step and its Verify rows are specified in
[brief 13](./streams/harness-portability/brief-13-cursor-live-desk-smoke.md). Its signed run
log is the acceptance evidence; until a live Cursor environment exists the step is **blocked,
not skipped**. **Copying skills and running desk CLIs in the IDE is still the documented
install**; blocked smoke is not "Cursor unsupported."

#### Running Assay on Codex

Same method, a different set of mechanisms. Assay's method text names **capabilities**
(`capability:dispatch-worker`, `capability:isolate-workspace`, …) and never a harness's tool
names, so the `SKILL.md` bodies, the desk CLIs and the `AGENTS.md` bindings all run unchanged on
Codex. What changes is the container the bundle arrives in and the sandbox it runs under.
Capability bindings: [`plugins/assay/references/codex.md`](../plugins/assay/references/codex.md) —
the canonical, per-skill posture table. Measured capability ground truth (with its probe URLs and
retrieval dates): [`research/codex-harness-capabilities.md`](./research/codex-harness-capabilities.md).

**Target scope is Codex CLI.** The open-source `codex` terminal tool is the ruled v1 target; the
hosted Codex app is a later, separately-ruled surface and nothing below is written for it. Where a
step says "sandbox", it means the CLI's `sandbox_mode`.

**Do not run the Claude `/plugin marketplace add` / `/plugin install` commands here** — they are
Claude Code's. Codex has its own plugin surface, spelled `codex plugin marketplace …`.

##### 1. Install — two arms, and which one is actually proven

*Arm A — plugin/marketplace (demonstrated end to end on codex-cli 0.154.0).* Codex reads a local
marketplace manifest from `$REPO_ROOT/.agents/plugins/marketplace.json` or
`~/.agents/plugins/marketplace.json`, and — per OpenAI's current plugin docs — still recognises
`$REPO_ROOT/.claude-plugin/marketplace.json` as a **legacy** path. This repository ships exactly
that legacy file, with the methodology entry `assay` sourcing `./plugins/assay`, whose Codex manifest is
[`plugins/assay/.codex-plugin/plugin.json`](../plugins/assay/.codex-plugin/plugin.json) (generated
by `harnessgen codex`, byte-checked in CI, version-bound to the Claude manifest so the two can
never skew). So `codex plugin marketplace add medici-finance/assay` has a manifest to find.
**Read this as demonstrated**: on codex-cli 0.154.0, a clean Codex home ran the full arm against
this repository's legacy manifest end to end —

```
$ codex plugin marketplace add medici-finance/assay
Added marketplace `assay` from https://github.com/medici-finance/assay.git.
$ codex plugin add assay@assay
Added plugin `assay` from marketplace `assay`.
$ codex plugin list
PLUGIN       STATUS              VERSION
assay@assay  installed, enabled  1.0.7
```

with all twelve skills then discoverable, namespaced `assay:<name>`. OpenAI's current docs still
describe `.codex-plugin/plugin.json` as the legacy fallback to a portable root `plugin.json` —
which this repo does not ship — so a future Codex release could retire the legacy path; if the
marketplace arm stops resolving for you, that is a finding worth filing, not a reason to call the
harness unsupported: use arm B.

*Arm B — file placement (the arm that depends on nothing but `SKILL.md` discovery).* Codex scans
for `SKILL.md` skills in `$CWD/.agents/skills`, then parent folders up to the repo root, then
`$REPO_ROOT/.agents/skills`, then `$HOME/.agents/skills`, then `/etc/codex/skills`. So:

1. Copy the skill directories from this repository's `plugins/assay/skills/` into the **adopter
   repo** at `.agents/skills/`. The skills tree is shared, not per-harness — the same directories
   Claude Code and Cursor load.
2. Copy `plugins/assay/references/*.md` alongside them, into a sibling of `skills/`, so each
   body's `../../references/*.md` includes still resolve. Copying **only** `skills/` leaves those
   includes dead — the same failure the Cursor arm warns about.
3. Frontmatter is the open `SKILL.md` contract Codex requires anyway: `name` (must match the
   directory name) and `description`. Every bundled skill already satisfies it.
4. Optional, per skill: `agents/openai.yaml` with `allow_implicit_invocation` (default `true`).
   Leave the default for description-driven auto-trigger; set it `false` and the skill becomes
   explicit-invocation-only. **Invoke-by-name is the availability floor** — every skill must load
   when named, whatever the trigger ergonomics.

Either arm, put the desk binaries on `PATH` the same way every other harness does; nothing in
`statusgen` / `desk-tools` is harness-specific. On GitLab, the desk verbs resolve the forge
from the repo (`desktoken` takes `--forge gitlab`); neither `gh` nor `glab` is required (both are
optional convenience CLIs), and skill text that says `gh` is GitHub-shaped leftover, not a Codex
requirement.

##### 2. Resident rules — the `AGENTS.md` fragment

Codex has no Claude `SessionStart` hook to carry the method's resident rules, so on Codex they
travel in `AGENTS.md`. The bundle ships the fragment pre-generated at
[`plugins/assay/codex/AGENTS-assay.md`](../plugins/assay/codex/AGENTS-assay.md) — produced from
the single source `plugins/assay/resident-rules.md` by `harnessgen resident` and byte-compared in
CI. **Do not hand-edit it, and do not retype the rules into your own file**: the generator is
their one home, exactly as the hook is on Claude.

1. Append the fragment's contents to the adopter repo's root `AGENTS.md` (or drop it in as an
   `@`-included file — Codex resolves `@path/to/file.md` includes up to five levels deep).
2. Codex composes `~/.codex/AGENTS.md` → repo-root `AGENTS.md` → cwd `AGENTS.md`, concatenated
   root-to-leaf. Put the fragment at the level you want it to bind: repo root for "every session
   in this repo".
3. **Watch the cap.** The combined `AGENTS.md` total is truncated at `project_doc_max_bytes`
   (32 KiB by default, per OpenAI's config reference). The fragment is small, but an adopter with
   a long existing `AGENTS.md` can silently push the method's rules past the cut. Budget for it;
   do not discover it.
4. Verify the same way the Claude side does — start a session, and ask it to state resident rule 3
   (neutral-dispatch wording) without pasting any rule text. Getting the substance back is the
   check; "no such rule", or a request to be handed the rules, means the fragment is not landing.

##### 3. The dispatch config step — subagent tools and the concurrency cap

Desk fan-out — `worker-desk`'s pool, `the-desk`'s dispatch, `pr-shepherd`'s discovery mode — binds
`capability:dispatch-worker`, which on Codex CLI is the subagent tool set. There are two of them
(V1 and V2), and which one a session gets is decided by harness settings and the model, not by this
runbook; the binding file ([`codex.md`](../plugins/assay/references/codex.md)) states the order and
names each set's tools. What you configure in `~/.codex/config.toml` is the concurrency cap that
bounds how many children are open at once. The statements in this step were re-read from codex-cli
0.172.0 source and its `features list` output; **no child was spawned** to confirm them.

```toml
[features]
multi_agent = true    # deprecated on 0.172.0, default true; `cellctl check` reads its effective state

[agents]
max_concurrent_threads_per_session = 4   # caps open children (the primary thread is not counted)
```

- **`multi_agent` is not the switch for all subagent tools.** `codex features list` reports it
  `deprecated`, and a model whose catalog entry names a tool-set version gets that version whatever
  the flag says. `[agents] enabled = false` disables the tools unless `multi_agent_v2` is on.
- **`max_concurrent_threads_per_session`** (under `[agents]`; `max_threads` is its legacy alias)
  is what bounds parallelism. Assay does not require a particular value. A spawn past the cap is
  **refused** with an agent-limit error — nothing queues — so a desk pool width larger than this cap
  has to hold the excess item until a slot frees (on V1, until a finished child is closed). Setting
  it to `1` allows one child at a time.
- **Where parallel dispatch is unavailable, the fan-out degrades to serial — and that is a
  *stated* degradation, never a silent one.** The skill runs the fan-out **one item at a time,
  and says so in session.** A silent serial run is a defect in the skill body, not an acceptable
  posture.
- **A capped or serialized pool never weakens a gate.** Review still needs its reviewer, evidence
  still needs its command output, isolation still refuses. Serial fan-out is a convenience
  degradation; the three guarantees below are not degradable at all.

*V2.* `multi_agent_v2` is listed `stable` and off by default, but a session can be on V2 without it
(through the model's catalog entry). *Still could-not-check:* no live session has exercised the V2
tool set for this runbook, so V2 behaviour is unverified here.

##### 4. Sandbox posture — the one setting that changes which skills run

Under its default `workspace-write` sandbox, Codex CLI refuses writes to git's own metadata —
`git add`, `git commit`, `git checkout -b` and `git worktree add` all fail (probed on macOS with
codex-cli 0.172.0) — and network access is off by default, which takes `git push`, `gh pr create`
and every other forge write with it. `codex exec --worktree` ("Run the session in a new managed Git
worktree") makes a detached worktree before the session starts, outside the session's sandbox, but
a session under `workspace-write` still cannot commit in it, and a skill's own `git worktree add`
is refused as before.

The consequence is the isolation floor, and it is a **refusal, not a degradation**:

- Under **`workspace-write`**, `worker-desk` and `pr-shepherd` **refuse** rather than implement in
  the shared checkout. That is correct behaviour. Do not work around it.
- Under **`--sandbox danger-full-access`**, worktrees are creatable and both run normally. This is
  also the posture the `gh`-writing skills (`intake-desk`, `review-desk`'s posting and flip,
  `verify-desk`'s writes, `ask-decision`'s filing) need.
- On macOS, `network_access = true` inside `workspace-write` is reported broken at the Seatbelt
  level upstream, so "turn on network but keep the sandbox" is not a working middle ground today;
  `danger-full-access` is the documented workaround.

Pick the posture deliberately, per session, for the work in front of you — a desk window that
implements needs full access; a review or authoring window does not.

##### 5. Degradation expectations

The **per-skill** posture table is [`plugins/assay/references/codex.md`](../plugins/assay/references/codex.md)
and that file is canonical. It is deliberately **not** reproduced here: a second copy is a second
thing to keep true, and this one would rot against the binding file that CI and the smoke protocol
both judge against. Read it there. What this runbook fixes is the *rule* the table is an
application of:

- **Three guarantees never degrade on any harness** — **isolation**, **evidence-not-claims**, and
  **the review gates**. Where Codex cannot provide the underlying capability, the affected skill
  **refuses**; it never drops the guarantee quietly.
- **Only convenience may degrade** — parallel dispatch (§3) and a durable cross-turn wake signal
  are the two. Each degrades **explicitly and in session**: serial fan-out states itself; the
  missing durable monitor falls back to the event-driven plus fixed-cadence board sweep and says
  so.
- Everything else in the table is a **sandbox precondition**, not a degradation: a skill that
  needs a forge write under `workspace-write` states the write is blocked rather than half-running
  (§4).

So the table has exactly three kinds of cell — `runs`, `degrades` (with the degradation stated),
`refuses` — and if you ever see a fourth, "ran anyway, quietly, with less", that is the bug.

##### 6. Acceptance — what is proven, and what is still blocked

The split is deliberate, and stating it is part of the runbook:

- **Structural truth is proven in CI** — the neutrality lint over the skill bodies, the
  resident-rules byte-compare, and the Codex packaging coverage rule (every skill packaged or
  excluded-with-a-reason; an unaccounted skill is a hard error). These run on every PR and need no
  Codex. See [brief 06](./streams/harness-portability/brief-06-codex-packaging.md) and
  [`plugins/assay/codex/packaging.md`](../plugins/assay/codex/packaging.md).
- **Behavioural truth is proven only on a live Codex session** — that the rules arrive without
  pasting, that each body loads, and that each skill runs/degrades/refuses exactly as ruled. No
  in-repo command can corroborate that, and **no such run has happened yet.**

The scripted checklist for that run is [`codex-smoke-protocol.md`](./codex-smoke-protocol.md) —
seven minimum steps, each with an `Expect:` observable, each evidenced by a transcript excerpt
pasted into a run log under `docs/codex-smoke-runs/`. Its Step 1 is *this install path, executed
literally*: a documented command that fails there is a finding against this section, not a licence
to improvise around it. The signed run log is the acceptance evidence for
[brief 07](./streams/harness-portability/brief-07-adoption-live-smoke.md), and until a Codex
environment exists that step is **blocked, not skipped**.

**Copying the skills, placing the fragment, setting the flag and running the desk CLIs is still
the documented install.** Blocked smoke is not "Codex unsupported" — it is the one claim this
project will not make without evidence.

**You start with a stub, not a blank page.** `scaffold-streams` (`statusgen init`) writes a
starting `CLAUDE.md` plus an `AGENTS.md` that points at it. The stub carries the **ten invariants**
and the **CI recipe** — the universal floor, true of every adopter, and the part that must not be
paraphrased repo by repo — and then the bindings **checklist below, unanswered**. It is yours from
the moment it lands: `init` never overwrites an existing file, so an edited copy always survives a
re-run, and a repo that already has an instruction file keeps it untouched. The checklist is the
work; filling it in is step 6 of the post-`init` next-steps.

**Precedence, so drift doesn't decide it**: *the bundled skill is
authoritative on the METHOD; your repo file on THAT REPO's mechanics. An overlap is itself the
bug — resolve it by deleting one side, not by ranking them.*

Write down the bindings a session cannot infer, and nothing else:

- **Streams** — which streams exist, what each owns, and where `docs/streams/` is rooted if not
  the repo root.
- **Pinned tools** — which tools are pinned, in which pin file, and the install/upgrade command
  for this repo (`statusgen` at minimum; a suite pins one tag across every repo).
- **The human gate** — *who*, by account name, and which acts require them here: merge, the
  ready-flip, release tags, App creation. A session must be able to tell a real gate-holder from
  an agent claiming to be one.
- **The risk-path set** — the concrete file and directory globs in *this* repo that force
  `gate: human` when a diff touches them. `risk:` is answered per brief; the paths that make the
  answer `yes` are repo knowledge.
- **Generated / single-writer artifacts** — what agents must never hand-edit or commit on a
  branch (`STATUS.md` at minimum), and which job is the single writer of each.
- **Isolation mechanics here** — whether the checkout is shared, where worktrees go, the branch
  naming convention. The hook says *isolate*; only you can say *where*.
- **The review identity** — the reviewer App's bot login as it appears in this repo, so a worker
  can recognise a genuine verdict from a relayed or forged one.

**What does NOT belong there:** anything true of Assay in general. If you find yourself writing a
rule the hook already injects, that is the overlap — delete it and point at the skill instead.

**Verify:** every bullet above is either answered in your instruction file or explicitly recorded
as not-applicable; and a grep of that file for the hook's own rule text returns nothing.

> *The scaffolded stub is deliberately thin, and the line is drawn where the precedence rule draws
> it. What it ships is the part that is **identical in every adopter** — the ten invariants and the
> CI recipe — so it cannot drift by being re-worded repo by repo. What it does **not** ship is a
> single binding VALUE: the checklist names the categories, you supply the values, and a guide that
> guessed them would be inventing your repo's mechanics. If you run the plugin's `SessionStart`
> hook, its resident rules stay the single home for everything beyond that floor; the stub exists so
> a repo or harness WITHOUT the plugin is not left with a blank page on day one.*

## 4. Decision points: escalate vs. autonomous

**Autonomous** (reversible file/config the agent verifies before moving on): installing the pinned
statusgen release, scaffolding streams + registers, authoring briefs + READMEs, copying the CI workflow,
installing the plugin locally, installing the `.githooks` guard, writing the roster file once the values are in hand, running every
`--lint` / local board gen. **Escalate** (see the quick-reference table above): reviewer App creation,
**choosing the roster values** (blessing authority, trusted logins/Apps, allowed repos), repo
permission model, merge/push/release/ready-flip, git history rewrite, private-repo CI auth.

## 5. Multi-cell topology contract — one `topology.yaml` **per cell**

Past one team, an enterprise running Assay is **10–15 independent cells**: a lead plus its agent
fleet, each accountable for its own repos. This section is the contract that keeps them
independent. It is read before Scenario 2, because the multi-repo mechanics below assume it.

**One topology file per cell — never an enterprise registry.** `topology.yaml` is one cell's
statement about the repos *that cell* deals with. It is not a roster of every cell. A single
central file would route every cell's roster change through a PR against one repo, restoring the
exact coordination point cells exist to remove and making one repo's reviewers the gate on every
other cell's org chart. An adopting cell **copies the shipped `topology.yaml` worked example into
its own tree and edits it in place**; it does not send a PR to the toolkit.

**`relationship: owned | upstream`, stated per repo.** `owned` means this cell is the repo's owner.
`upstream` means this cell reads it and may **file issues** into it, but never modifies it and never
runs jobs against it. Absent reads as `upstream` — least authority, so a file that says nothing
grants nothing. An unrecognised value is a **parse error naming the line**, never a default: there
is no third legal value, so a present-but-unknown one is a typo, and a typo that quietly defaulted
would be indistinguishable from a stated fact.

The load-bearing case is the toolkit itself. Exactly **one** cell states `medici-finance/assay:
owned`; every other cell states it `upstream`. That is why the first edit an adopting cell makes to
the example is flipping that one line.

**Relationship is stated topology. It is NOT write authorisation.** It gates nothing, and nothing
should ever be built that reads it to decide whether a write is permitted — that would move the
write boundary into a tracked file. Write authorisation stays roster configuration
(`ASSAY_ALLOWED_REPOS`), which is already per-cell-shaped: each cell's deployment sets its own.
`deskroster repos` prints the two as **distinct sets** (write-authorisation, intake-read-scope,
stated-topology) precisely so nobody collapses them. A repo can be `owned` and outside the write
boundary; a repo can be inside the write boundary and `upstream`.

**One owner: a mechanism in-file, a convention across cells.** A repo is `owned` by at most one
cell. *Within* a file that is enforced — a duplicate slug is a loader error, so a repo appears once
and carries one relationship — and a file stating `owned` while naming no `cell:` is refused
outright, because an ownership claim with no claimant cannot be audited. *Across* cells it is an
**audit convention**: the toolkit cell reads other cells' files and reports a collision after the
fact. It cannot prevent one, and it is not a gate. Do not design as if it were.

**No global cross-cell registry — an explicit non-goal.** Cross-cell repo references ride GitHub's
already-global `owner/name`, so a registry would add nothing but a coordination point and a second
copy of facts each cell already states. Cross-org work is never fully clean; the contract is
tolerance of that, not a scheme to eliminate it.

**A human in N cells is N independent grants, not N copies of one fact.** Each cell decides its own
membership, so the same person appearing in several cells is several decisions that happen to agree
— derive-or-diff is not violated and there is nothing to single-source. If identity drift ever
needs checking, diff against **GitHub org membership**, never against a central identity file: a
tracked identity file is an org chart in a tree that gets published, which is what
`ASSAY_HUMAN_LOGIN_MAP` being operator configuration already prevents.

**What holds this together mechanically.** The schema is additive and stays `topology-v1`, and each
consuming module's compiled derivation is CI-diffed against the source. In statusgen that derivation
is the label sets in `statusgen/tree/brief.go`, bound to `topology.yaml` by
`TestLabelsAreThoseOfTheTopology`; it reads `risk_path_triggers` from the checkout itself. A module that ships its own
derivation adds its own drift test on the same source; a derivation with no such test is the defect.

### What config alone does NOT cover

Everything above says a cell is *data*. Measured against the tree, that is true of the **schema**
and false of the **runtime**, and an adopting cell needs both halves before it starts.

**True, and executed.** A second cell is expressible as a different instance of this file and
nothing else: a different `cell:`, its own `owned` repos, `medici-finance/assay` flipped to
`upstream`. The schema carries every field a second cell needs, and no code path is added to make
that work — the shipped `topology.yaml` exercises each field at least once so a second instance has
a complete worked reference to copy.

**False for the shipped binaries, and this is the part prose kept quiet.** The tools ship as pinned
standalone binaries that run from an arbitrary working directory, so they do not read
`topology.yaml` at run time — deliberately, because a gate that needs the filesystem fails open
when the filesystem is not the repo. They read a compiled derivation instead. So editing your
`topology.yaml` changes nothing any installed binary does until the derivation is edited and the
binaries are rebuilt.

These are the surfaces frozen at build time — what your cell cannot change with config alone:

| Frozen at build time in | What your cell cannot change with config alone |
|---|---|
| `statusgen/tree/brief.go` | the system-state and decision-owed label sets that `statusgen` reasons about |
| `tools/desk/cmd/issueboard/board.go` | the system-state and decision-owed label sets the board excludes and escalates on |
| `tools/desk/cmd/fanoutloop/inbox.go` | the system-state and decision-owed label sets the worker-desk inbox lane holds on |
| `tools/desk/cmd/deskroster/sets.go` | the cell name, per-repo relationship and App roles `deskroster repos` prints |
| `tools/desk/cmd/deskrelease/cut.go` | the default repo `deskrelease` cuts a release from |
| `tools/desk/cmd/desklabel/vocabulary.go` | the decision-owed label set that forms `desklabel`'s shared (any-role) escalation rows |
| `tools/desk/internal/deskkit/riskpath.go` | per-repo visibility and risk-path triggers, which decide a diff's risk class |
| `tools/desk/internal/deskkit/roots.go` | the repo → local checkout root map the multi-repo board walks |

Every one of those runs against an arbitrary working directory or `--root`, which is why none of
them can read the file at run time.

**So an adopting cell's topology change is four steps, not one.** Edit `topology.yaml`; mirror it
into each consuming module's compiled derivation — in this tree, `statusgen/tree/brief.go` (the
drift test names the field when you miss one); rebuild; re-pin your own binaries. Only the first is
config. If that is more than you want to carry, the alternative is to accept the toolkit cell's
compiled values for the surfaces above and use `topology.yaml` as documentation — which is a
legitimate choice, but make it knowingly rather than discovering it when an edit has no effect.

**What is genuinely per-cell with no rebuild** is the operator configuration these tools read from
the environment — `ASSAY_ALLOWED_REPOS`, `ASSAY_SCAN_REPOS`, `ASSAY_TRUSTED_LOGINS`,
`ASSAY_TRUSTED_BOT_SLUGS`, `ASSAY_HUMAN_LOGIN_MAP` (`tools/desk/internal/deskkit/rosterconfig.go`).
That is where the write boundary lives, and it was already per-cell-shaped. The split is worth
stating plainly: **authorisation is config; stated topology is compiled.**

**Running a cell on one machine** — the persistent `deskd`, a window per desk role, each resolving
the cell's own roster and App keys — is `cellctl`, the Go program in `tools/desk/cmd/cellctl`
shipped in the desk-tools tarball; see `docs/cellctl.md`.

---

# SCENARIO 1 — Green-field project(s)

**When to use.** The repo is brand-new (or a small set of brand-new repos) with no history worth
preserving. You are standing Assay up from zero and want the full loop firing on day one. If the repo
already carries streams, a legacy board, or in-flight work, use **Scenario 2** instead.

### Ordered steps (zero → exercised end-to-end)

1. **Initialize the repo.** `git init && git checkout -b main && git commit --allow-empty -m "chore: initial commit"`, then create the remote and push `main` (human does remote-create if org policy requires — see Step 7). **Verify:** `git rev-parse --abbrev-ref HEAD` = `main`; `git remote -v` shows `origin`.
2. **Run `install-statusgen`.** Green-field default: **channel E — the pinned release binary**. Commit `.assay-versions`, install, verify the sha256. The old "green-field default: vendor" advice is **retired**: a new repo has no update-propagation cost *on day one*, which is exactly how a fork starts, and every day after that it drifts (a frozen vendored fork is that story, still gating a repo's PRs). Starting pinned costs one file. On a **native Windows** host, take the install path from the **[Windows adopters](#windows-adopters)** section (the PowerShell bootstrap + `deskinstall`, pinning `statusgen-windows-<arch>.exe`) instead of the Unix `install -m 0755` flow — the rest of this step is unchanged. **Verify:** `statusgen --version` prints the pinned tag; the pin line for your platform exists in `.assay-versions`.
3. **Run `scaffold-registers` + `scaffold-streams`.** Create `docs/streams/{FINDINGS,INTAKE,RETRO}.md` and **exactly one** stream dir. **Verify:** `ls docs/streams/` shows the three registers + one stream; `yq eval '.' docs/streams/<stream>/README.md >/dev/null`.
4. **Run `add-statusgen-ci`.** Confirm `paths:` match your streams and the bootstrap-safe guard is present. **Verify:** both a `lint` (pull_request) and a `regen` (push→main) job exist; the porcelain guard is present.
5. **Run `install-desk-plugin` + `install-main-guard`, then write the local bindings (§3a).** The plugin's `SessionStart` hook fires in every session in every project — take that trade knowingly, per **§3a**. Then fill your repo's own instruction file with the §3a checklist; the hook delivers the method, not your streams / pins / gate-holder / risk paths. **Verify:** `assay:adopt` and `assay:author-brief` resolve; `git config core.hooksPath` returns the hooks path; every §3a bullet except the review identity (which step 7 establishes) is answered or recorded as not-applicable.
6. **Run `configure-roster`** — skip it only if the primitive's probe says your pin predates the roster. **ESCALATE** the values (blessing authority, trusted logins/Apps, allowed repos), then write `~/.config/assay/roster.env` and set the Actions variables. **Verify:** all six surfaces present, including the `ASSAY_REPO_FORGES` entry for this repo; `configured=true` with a **non-empty** `ASSAY_ALLOWED_REPOS=` and every `role=` you rely on bound — `configured=true` with an empty repo set is the silent half-configured state, not a pass.
7. **Run `setup-reviewer-app` — HUMAN-GATED.** **ESCALATE:** ask the operator to install the reviewer App on the new repo (and create the remote / grant access for a private repo). Report the exact repo + App name. Do not proceed to Step 10's ready-flip until the App can post a review.
8. **Seed the FIRST stream + first brief.** Run `statusgen newbrief`, which also adds the README table row, or copy `docs/brief-template.md` → `brief-01-<slug>.md`; fill every field. Keep it **effort: S, wave: 0, gate: model** — trivial on purpose. A good seed nails four things (per `docs/brief-rules.md`): **why** (`sources:` names a real origin), **gate** (derived from the four `risk` answers; all `no` ⇒ `model`), **shared-value handling** (none, deliberately), **checks** (literal commands runnable by a non-implementer). **Verify:** `yq eval '.schema' …brief-01-*.md` = `brief-v1`; the README row matches the frontmatter.
9. **Run `first-board`.** **Verify:** `--lint` exits 0; local `STATUS.md` lists brief `01` in **Next up**; `git status` does NOT stage `STATUS.md` on your branch.
10. **Open the first draft PR through the review loop.** Branch from fresh `origin/main` in an owned worktree, commit streams + brief + statusgen + CI + hooks, push, open a **draft** PR. **Verify:** `gh pr view <N> --json state,statusCheckRollup,reviews` shows lint green, no `STATUS.md` in the diff (`gh pr diff <N> --name-only | grep -qx STATUS.md && echo LEAK || echo clean`), and a reviewer-App review present. **ESCALATE:** the ready-flip is the desk's call and **merge is human-gated** — do not self-merge.

### The "hello-world" loop (proves the install)
Walk brief `01` through the full lifecycle once so every part fires exactly once:
1. **todo → in-progress** — a worker claims it off Next-up (not "next in stream").
2. **in-progress → implemented** — the worker does the task, runs the checks, opens the pull request with `Brief: <stream>/01` in its text, and STOPS (an implementer never sets `verified`). After the merge statusgen records the delivery and sets `implemented`.
3. **PR review + merge** — the draft PR carries it; the reviewer App reviews; findings get follow-up commits; the desk flips ready; **the human merges** (merging does NOT advance the brief past `implemented`).
4. **implemented → verified** — a **non-implementer** runs the checks on merged `main` with `statusgen verifyrun <stream>/01` and lands the record; `statusgen verifyflip` then sets `verified`.
5. **verified → done** — statusgen finds the review verdict on the forge (a model's approval for this `gate: model` seed; a `gate: human` brief needs a person, who closes its sign-off card).

**Verify (whole loop):** after main's CI regenerates, committed `STATUS.md` shows brief `01` `done` with dated Verified + Reviewed cells; the regen commit carries `[skip-status-regen]`; no branch ever committed `STATUS.md`. If all hold, the desks, board, reviewer App, and human-merge gate each fired once — install proven.

### Green-field-specific choices
- **Pin statusgen from day one** (channel E). Do not vendor "just for now" — the update-propagation cost you are deferring is what a frozen vendored fork becomes.
- **Start with ONE stream** (an empty stream is just staleness the board will nag about).
- **Don't add batch-fanout yet** — fan-out earns its keep only once Next-up regularly returns more than one session should carry. Day one has one brief; run it inline.

### Multi-new-repo note
Several green-field repos at once: run the steps **per repo** (each gets its own `.assay-versions` pin,
streams, CI, and human-gated reviewer-App install — one pinned release, N pins, never N copies of the source). Only the **cross-repo board + dispatch** differs —
forward-reference **Scenario 2's** multi-repo mechanics rather than inventing them here.

---

# SCENARIO 2 — Existing suite of projects (multi-repo)

**When to use.** Assay across **two or more repos that already have code, history, issues, and CI** —
a product suite dispatched, reviewed, and rolled up as one suite. Single fresh repo → Scenario 1.

The core problem is four asymmetries that appear once streams live in more than one repo: **per-repo
boards** (each repo generates its own Next-up; a repo with no board is invisible to dispatch);
**cross-repo dispatch** (the dispatcher must read *every* board-bearing repo, or half the fleet looks
staffed but is never picked up — a real defect where review was multi-repo but dispatch read one repo);
**one review identity fleet-wide** (a single reviewer App across all repos, not N per-repo bots); and
**an aggregate view** (one roll-up answering "what's next, anywhere"). **Do not** vendor N copies of the
tooling — one methodology source, one review identity, each repo contributing its own board.

### Steps

1. **Prove the single-repo loop on the highest-traffic repo first.** Run Scenario 1's primitives there end-to-end; confirm one brief goes `todo → … → done` with a real reviewer-App verdict **before** touching another repo. **Verify:** the primary repo has a `STATUS.md` on `main` with a populated Next-up; one brief reached `verified`/`done` with a bot review. **ESCALATE** if the board never appears on `main` — that's the bootstrap-guard bug; fix it before fanning out.
2. **Scaffold streams in each additional repo** (core primitives, per repo, in that repo's **own owned worktree** — isolation is per-repo). Run `scaffold-streams`, `install-main-guard`, `install-desk-plugin`. Do **not** run `install-statusgen` here (step 3 does it suite-wide), and do **not** re-run `configure-roster` per repo — the roster is **one file per operator**, not a per-repo artifact; adding a repo to the suite means adding it to `ASSAY_ALLOWED_REPOS`, and a repo missing from that value is refused by every desk tool. Write **each** repo's own local bindings (**§3a**): the method is shared suite-wide via one bundle and one hook, but streams, risk paths, single-writer artifacts and isolation mechanics are per-repo, and a session working in repo B cannot read repo A's instruction file. **Verify:** each repo has `docs/streams/` with a valid `brief-v1` stream README; `core.hooksPath` resolves; each repo's instruction file answers the §3a checklist.
3. **Install the pinned statusgen release into each repo (do not vendor N copies).** The tool comes from **one place — `assay/statusgen`** — so copies can't drift. Run `install-statusgen` per repo: **channel E**, a `.assay-versions` pin plus a sha256-verified release binary. Every repo in the suite should pin the **same tag**, and a suite-wide upgrade is then N one-line pin bumps you can see in a diff. Prior revisions of this doc recommended **D — CI fetch-and-run at a pinned ref**; that is now the fallback for a runner that cannot download release assets, because a pinned ref pins *source* and rebuilds it per run, so nothing is ever hash-checked. For any repo whose host is **native Windows**, run the install through the **[Windows adopters](#windows-adopters)** section (the pinned `.exe` + `deskinstall`), pinning `statusgen-windows-<arch>.exe` in that repo's `.assay-versions`.  Then run `add-statusgen-ci` per repo. **Verify:** `statusgen --root <adopter>` writes `<adopter>/STATUS.md`; every repo's `.assay-versions` names the same `statusgen` tag (`grep -h '^statusgen ' */.assay-versions | sort -u | wc -l` → 1); no repo carries a `statusgen/` source tree; after first merge, `STATUS.md` appears on `main`. **ESCALATE** private-repo CI auth (the release-download token) to the admin.
4. **Install ONE reviewer GitHub App across ALL repos** (`setup-reviewer-app`) — dual-installed on the account and the org with `repository_selection: all` so new repos are auto-covered; the token minter picks the install by the `owner/repo` slug. **Verify:** `gh api /app/installations` shows both installs with `all`; the App can post a review in a spot-checked repo per account; and each install's `.permissions` holds all three required duties — `pull_requests: write`, `issues: write`, `contents: write` — plus `administration: read`, without which `deskflip` cannot flip a PR ready on any repo in the suite whose required checks are not expressed in a ruleset (§3 `setup-reviewer-app`). **ESCALATE** — App creation is the admin's alone.
5. **Enable multi-repo dispatch in `batch-fanout`**: define the board-bearing **repo set in ONE place** in the skill; loop it, regenerating each repo's board to scratch with **that repo's** statusgen command and extracting its Next-up (skip a non-dispatchable repo **with a logged note**); merge into one **repo-tagged** batch preserving each board's per-stream cap + ordering; make every worker-dispatch carry the target repo + "isolate in an owned worktree of that repo, open the draft PR in that repo"; reconcile the PR-scan set with the board set. **Verify:** the skill names the repo set + both statusgen forms; a dry-run surfaces a pick whose repo is **not** the primary; worker-dispatch carries per-repo isolation.
6. **Aggregate / roll-up view (direction).** End state = a master board across the suite. Today the aggregate is the merged dispatch batch (step 5); the standalone master aggregator is a later direction. Keep the board-bearing repo set canonical in one place so a future aggregator has a single source. Don't block adoption on it.
7. **Fan out to the rest of the suite** — repeat steps 2–4 per repo, adding each to the board-bearing set (one line) **as it becomes dispatchable**. **Verify:** every intended repo has a `STATUS.md` on `main`; the App is an available reviewer in each; a full dispatch surfaces picks from more than one repo.

### Migration realities
- **Don't fight existing CI** — add `statusgen.yml` as a *new*, additive, path-filtered workflow; it gates only STATUS.md-on-a-branch and brief-source errors, never the repo's build/test.
- **Existing issues/PRs are untouched** — Assay adds a board + review identity; it doesn't migrate or renumber prior issues.
- **The bootstrap-safe board guard is mandatory** in every adopter workflow (`git status --porcelain -- STATUS.md`), or a repo with no `STATUS.md` yet never generates its first board. **Verify:** `grep -F 'git status --porcelain -- STATUS.md' .github/workflows/statusgen.yml` matches in each repo.
- **ESCALATE** if a repo's statusgen/streams live only on an unmerged branch (as an in-flight extraction's can) — coordinate with that branch's owner; do not edit another repo's in-flight branch to force it dispatchable.

*Source note: the earlier A–D option set (default D) is **superseded** by channel E — the sha256-pinned release binary. E is the channel to run; A–D are kept in the table above only so a repo already on one of them knows what to migrate off.*

---

# SCENARIO 3 — Carve a subsystem out of an existing project

Extract one part of an existing project — a service, module, or package that has grown its own
lifecycle — into its own board-bearing unit: **its own repo** (a "product cell"), or **its own
stream-set in place** as a staging step toward a later repo split.

**This is the highest-risk path.** Two steps fail loudly if rushed and quietly if skipped:
**enumerating the subsystem's consumers before moving anything** (a wrong boundary strands callers),
and **preserving git history across the move** (a history-free copy discards the audit trail the
methodology exists to keep). Slow down on both; everything else is mechanical. Real precedent to read:
an example-service carve-out from a monorepo into its own repo (run as a
dependency-ordered extraction stream whose briefs *are* the extraction), and the toolkit's own
extraction (its README records a history-free copy as a **known imperfection**, not a template).

### 1. Decide whether to carve out at all
Extract only when the subsystem has **independent lifecycle** — its own release cadence, its own
owners, a backlog that keeps colliding with the parent's board. If it's just a big directory that
ships with everything else, give it a stream, not a repo. **When unsure, do 3b (own stream-set) first**
— a stream-set is reversible; a repo split with rewritten history is not.

### 2. Decide the boundary FIRST — enumerate consumers before touching a file
Read-only investigation, written down before any move:
1. **Enumerate the moving set** — every path that moves (`git ls-files -- <subsystem paths> > /tmp/carve-moving.txt`). Too wide drags shared code out; too narrow leaves it non-compiling.
2. **Enumerate consumers — who imports it.** Grep the whole repo (and sibling suite repos) more than one way: import paths, package names, symbols, k8s manifest refs, CI job names. For each hit decide **move-with / stay-and-consume-across-the-boundary / sever-first**. A consumer that stays needs a seam (an interface it calls instead of reaching in).
3. **Decide stay vs. move explicitly**, per path — the contract the move briefs execute against.

**Verify (boundary complete):** the moving-set + consumer lists account for **every** grep hit — no reference unclassified. Record both lists in the tracking brief (§6) before proceeding. An un-triaged import is a strand waiting to happen.

### 3. Stand up the target — pick one shape
**3a. Own repo (product-cell shape).**
1. **Create the repo + grant access — HUMAN-GATED. STOP and escalate.** Hand the human: the slug/org, the Go module path (match the slug so no import rename is needed), the license, and the admin-grant request. Do not run `gh repo create` or set permissions. Wait for the repo + access confirmation.
2. **Move the code preserving history — HUMAN-GATED rewrite; never destructive-unattended.** Use `git filter-repo` on a **throwaway fresh clone** (never the working checkout): one `--path` per moving-set entry, `--path-rename` to the destination layout. Push the rewritten history to the empty repo. **Do NOT delete the source from the parent yet** — deletion is a separate, later, dependency-gated brief. **Verify (history survived):** `git log --oneline -- <a moved path>` in the new repo shows real historical commits, not one "initial import" squash; `git log --follow` crosses the rename. One commit ⇒ history dropped; stop and redo.
3. **Run the core primitives** in the new repo (`scaffold-streams`, `install-statusgen`, `add-statusgen-ci`, `install-desk-plugin`, `setup-reviewer-app`, `install-main-guard`). On a **native Windows** host, take `install-statusgen` from the **[Windows adopters](#windows-adopters)** section. **Verify:** `--lint` = 0; CI single-writes `STATUS.md`; the App is installed.
4. **Seed its streams from the real backlog** (§4).

**3b. Own stream-set in place (intermediate shape).** `docs/streams/<subsystem>/` with a stream README
via `scaffold-streams` — no new statusgen/CI/App (the parent already has them). Optionally carry an
`external:` frontmatter pointer to a reserved target repo (a carved-out stream does this). Treat as a
**staging state**, not the destination. **Verify:** the new stream appears in the parent's regenerated
`STATUS.md`; `--lint` stays green.

### 4. Backfill the registers — honestly
Capture reality: briefs at `todo`/`in-progress` for not-started/underway work; known defects as
`FINDINGS.md` entries (with `Affects:`); raw ideas as `INTAKE.md`. **Do NOT mark anything `verified`/
`done` that a non-implementer didn't independently verify on the carved-out unit** — backfilled status
is a claim, not evidence; carry it at `implemented` at most. **Verify:** every backfilled status matches
an artifact; `--lint` passes.

### 5. Wire it into the suite (own-repo shape)
Add the new repo to the multi-repo board-bearing set + shared reviewer App exactly as **Scenario 2**
describes. **Verify (defer to Scenario 2's checks):** the new repo is in the review desk's repo set; a
test PR draws a reviewer-App review.

### 6. Track the migration AS Assay work — the move is not exempt
Author the extraction as a stream of dependency-ordered move briefs run through the normal
branch → draft-PR → review → verify loop (structure: scaffold-seam → move-core → move-adapters → release-pipeline):
1. **Scaffold + seam** — land the destination layout + interface boundary (with a CI import-boundary guard) *before* any code moves.
2. **Move the core** — copy-and-**adapt** (imports/package names change, logic doesn't), gated by a **parity harness** (same fixtures → byte-identical output from moved vs. original); any needed behavior change is `NEEDS_CONTEXT`, never a silent fix.
3. **Move the platform/adapter layers** behind the seam.
4. **Release pipeline** — produce the versioned artifact the consumer depends on.
5. **Consume + delete** — cut parent consumers over to the released artifact, then a **later** brief that `depends:` on the release deletes the now-vendored source. Deletion is last and gated so a wrong boundary is recoverable up to that point.

**Verify:** each move brief has executable checks (tests green behind the seam, parity byte-identical, CI green at the landed SHA); the deletion brief `depends:` on the release brief; `--lint` = 0 on both repos.

**The two things that go wrong:** a boundary that stranded an un-enumerated consumer (§2), and a squash that discarded history (§3a.2). Both are cheap to prevent up front and expensive to discover after deletion.

## 8. Upgrading after install — the `assay:upgrade-assay` skill

Install and upgrade are **one story with one mechanism**: install writes the `.assay-versions` pin
(the per-artifact tags, plus the `assay <vX.Y.Z>` umbrella line when it pins a bare `vX.Y.Z` release
and every per-artifact line pins that tag), and upgrade moves it. The single supported upgrade
path is the **`assay:upgrade-assay`** skill (surfaced once the plugin is installed). Do **not**
hand-edit pins against a release page — that is precisely the drift the pin/umbrella model removes.
The distribution model this section implements is [`distribution.md`](distribution.md).

**If you run desks, type `cellctl upgrade`.** It does everything below and also the conversion, the tools, the
plugin and the restart, with one question and one request to merge
([`cellctl.md`](cellctl.md#cellctl-upgrade--a-cell-on-the-newest-release)). The rest of this section is for a repository without
a cell, and says how the pins move.

**What it does.** `assay:upgrade-assay` moves an adopter to the **latest stable** umbrella (the
highest published bare `vX.Y.Z` release) or to a **named** umbrella version, dry-run-first:

1. **Preview** — it asks the version marker (`deskversion`) what umbrella you are on, resolves the
   target, computes the artifact-version delta, selects the migrations that would run, and shows the
   **release notes** for the span — writing nothing.
2. **Apply on your confirmation** — it re-pins `.assay-versions` to the target umbrella and its
   artifact tags, and runs the migrations idempotently.
3. **Re-resolve** — it prints the `/plugin marketplace add …@<version>` + `/plugin update` commands
   for you to run; it never re-points the marketplace or edits the install cache itself.

**What it refuses** (each a distinct exit): an **undetermined** current version (exit 6 — it never
assumes latest). When the only cause is a pin file with **no umbrella line**, as written by an
install that predates the installer recording the line, re-run with `--adopt-umbrella-from-pins`.
That flag adopts the release the per-artifact lines pin only after every pinned sha256 matches that
release's published `checksums.txt`; a mismatch refuses with exit 5, and any other gap with exit 6
([`distribution.md`](distribution.md) § Adopting the umbrella line). Also refused: **inconsistent** records (exit 5 — it names the disagreeing pair), a
**per-artifact tag** where an umbrella version was required (exit 7 — the verb moves the whole
umbrella, e.g. `--to v0.13.0`, never `statusgen/v0.13.0`), and a target that names **no published
release** (exit 8 — never a nearest-match guess).

**There is no rollback.** The platform has no downgrade verb — `/plugin` updates but cannot
downgrade, and cached prior versions are pruned after about 14 days. Moving to an older named
version re-points and re-resolves; it is **not a rollback**, and an artifact older than roughly two
weeks may be unavailable. With no rollback to fall back on, `assay:upgrade-assay` refuses cleanly
rather than pretending otherwise.

**Where the composition comes from.** Both verbs need each umbrella's *composition* — which
components at which tag, and each asset's sha256. A release publishes no manifest for it; it
publishes `checksums.txt`, and that is what the tools read. In order:

1. `<repo>/releases/<vX.Y.Z>.yaml` — a **hand-authored** composition manifest, if you keep one. It
   wins when present; one that is present but unreadable **refuses** (never a silent fall-through).
2. `<repo>/releases/<vX.Y.Z>.checksums.txt` — the release's own `checksums.txt`, **materialised**
   locally. This is the offline / air-gapped path:
   `gh release download vX.Y.Z --repo medici-finance/assay --pattern checksums.txt -O
   releases/vX.Y.Z.checksums.txt`.
3. the release home — `https://github.com/medici-finance/assay/releases/download/vX.Y.Z/checksums.txt`,
   fetched for exactly that tag, **only when you pass `--fetch`**. Fetching is opt-in: without the
   flag neither tool touches the network, and when neither local source exists they refuse with a
   message naming `--fetch` (or materialise the file per step 2). Every fetch prints its exact URL
   to stderr immediately before contact, whatever the outcome. `--release-home <owner/repo>`
   re-points it at a mirror. Nothing fetched is cached or written into your repo.
   `upgrade-assay` also requires the release workflow's attestation on the fetched file, bound to
   that tag, and refuses with exit 11 otherwise. v1.0.62 is the first release with one, so if you
   are pinned at an older release, materialise its file (step 2) before you run with `--fetch`. A
   materialised file is not verified, so never save one by hand that was fetched and failed the check.

A derived composition names every component the release ships at the umbrella tag, with the
per-asset digests channel E pins — the same values you would copy from `checksums.txt` by hand, so
the trust boundary is unchanged (the download is still hash-verified against the pin at install).
Components you never installed (say, the quality report pack) are reported as *not pinned here*,
not as a disagreement. Re-pinning rewrites your `<artifact>-<platform>` lines with **that asset's**
digest, and each bare line (`statusgen`, `desk-tools`, …) — the CI-facing pin — with the
`<artifact>-linux-amd64` asset's digest, chosen by asset name, whatever host you run it on. If the
release's `checksums.txt` lists no `<artifact>-linux-amd64` asset for a bare line you carry, the
verb refuses before migrating or writing anything; it never fills that line from another platform.
A rewritten line keeps its trailing `# …` comment. A line the composition cannot digest is
carried forward with a warning, never fabricated. "Latest stable" resolves from what is
materialised under `releases/`, or — under `--fetch` — from the release the release home marks
latest.

**Verify:** after an upgrade, `deskversion --root <repo>` reports **known** at the new umbrella and
`deskpins --check` still passes.
