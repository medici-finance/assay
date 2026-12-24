package board

// The texts init writes. ´ stands for a backquote and {{name}} for what fillScaffold puts there.

const (
	scaffoldStreams = `# streams/

Each initiative is a **stream** — a directory under ´docs/streams/<stream>/´ with a
README (frontmatter + a brief table) and self-contained ´brief-NN-*.md´ files.
Append-only registers live alongside: ´FINDINGS.md´ (knowledge that invalidates a
brief) and ´INTAKE.md´ (raw ideas).

´statusgen´ reads these to generate the ´STATUS.md´ board and to lint the set in CI.
See the ´{{stream}}/´ stream for the shape; delete it once you have your own.
`

	scaffoldFindings = `# Findings

Append-only log of knowledge that invalidates or updates existing briefs. Sequence
contiguity is enforced by statusgen; withdrawal is a tombstone entry, never deletion.

## F-01 — 2026-01-01 — Example resolved finding

Delete this example. A real finding records what was learned and which briefs it affects.

Affects: {{stream}}/brief-01
Resolved: yes
`

	scaffoldIntake = `# Intake

Front door for raw ideas. Same append-only + sequence rules as FINDINGS.

## I-01 — 2026-01-01 — Example intake entry

Delete this example. A real entry captures an idea and its disposition.

Disposition: scoped → {{stream}}
`

	scaffoldRetro = `# Retro — cadence retrospective

Append-only cadence log (weekly to start). Inputs are generated/logged only — no
prose status narrative: a retro that reads its own narrative measures the
narrator, not the system. ´statusgen´ does NOT parse this file — it is the human
cadence log alongside the ´statusgen´-consumed FINDINGS + INTAKE registers.

Each retro walks: STATUS totals delta since last entry; streams untouched since
last retro (the staleness / rabbit-hole list); gate yield (what reviewers caught);
FINDINGS age; INTAKE entries still new; open bugs; branch/worktree hygiene; knob
tuning. ONE process change max per retro, recorded as an intake/finding/brief and
never enacted inline. Numbering is gap-free; withdraw with a tombstone (keep the
number, note the reversal), never by deleting a heading.

## R-01 — 2026-01-01 — Example retro

Delete this example. A real entry records the checklist walked (with numbers) and
the one process change (or "none"), with links.
`

	scaffoldStream = `---
stream: {{stream}}
status: active
priority: P2
track: platform
---

# {{stream}}

A starter stream so the board renders and lint passes. Replace it with your own work,
then delete this directory.

## Briefs

| # | Brief | Wave | Effort | Status | Verified | Reviewed |
|---|-------|------|--------|--------|----------|----------|
| 01 | [Your first brief](./brief-01-first-brief.md) | 0 | S | todo | — | — |

## Critical path
Brief 01 is standalone.

## Dependency waves
- Wave 0: 01
`

	scaffoldBrief = `---
brief: {{stream}}/01
title: Your first brief
why: A worked example so the board renders and lint passes. Replace it with a real brief
  whose motivation a non-engineer could justify in one to three lines.
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v1
authored: 2026-01-01 by statusgen init
sources: ["{{stream}}"]
---

# Brief 01 — Your first brief

## Context
files: (list the files this brief touches)
facts:
- Replace this brief with your own. Keep it self-contained: scope, rules, task, Verify.

## Ground rules
- NEVER git push / trigger workflows. Commit per the task instructions only.
- Stop at ´implemented´ — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Replace this with the actual work.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect |
|---|---------|--------|
| 1 | ´go test ./...´ | exit 0 |

## Evidence
<!-- appended at implementation time by a NON-implementer. -->

## Review
Gate: model (from frontmatter).
`

	scaffoldPins = `# statusgen pin for this repo's lint/regen CI — channel E, the sha256-pinned
# release binary (medici-finance/assay docs/adopting-assay.md § install-statusgen).
# One line per platform you install on, in the form:
#
#     statusgen-<platform>  <tag>  <sha256>
#
# PLACEHOLDER — fill in a REAL release tag + per-platform sha256 before the first
# CI run. Pick the statusgen release you want to pin, download its checksums.txt
# from the medici-finance/assay releases, and replace each REPLACE_WITH_* token
# with the tag and the digest for that artifact. Match the FULL platform (os AND
# arch). Re-pin (never edit in place) on an upgrade so the bump shows in a diff.
# The install step refuses rather than guesses on an absent or placeholder line.
statusgen-darwin-arm64  REPLACE_WITH_TAG  REPLACE_WITH_SHA256_FROM_RELEASE_CHECKSUMS
statusgen-darwin-amd64  REPLACE_WITH_TAG  REPLACE_WITH_SHA256_FROM_RELEASE_CHECKSUMS
statusgen-linux-amd64   REPLACE_WITH_TAG  REPLACE_WITH_SHA256_FROM_RELEASE_CHECKSUMS
#
# The BARE line is the one the desk tools (deskboard and friends) read first: same
# tag as the platform lines, and the digest of statusgen-linux-amd64, the CI-runner
# platform, so a CI that reads the bare line verifies the right binary. The installer
# and upgrade-assay fill it from that asset by name, whatever host they run on. The
# CI this init scaffolds selects by platform with the trailing space
# (grep '^statusgen-<platform> '), so for that CI this line is additive. When it is
# absent the desk tools fall back to this host's platform line above; keep it so
# every reader agrees on one tag.
statusgen               REPLACE_WITH_TAG  REPLACE_WITH_SHA256_FROM_RELEASE_CHECKSUMS
`

	scaffoldClaude = `# CLAUDE.md

Scaffolded by ´statusgen init´ — this file is yours to edit: keep the invariants,
replace everything else with your own repo's bindings.

## The ten invariants

These hold in every repo running the methodology, whatever the language, harness
or team. They are the floor, not the whole manual.

1. Evidence or it didn't happen — a claim of done/verified without a recorded command + exit code + real output is an unverified claim, never a fact.
2. Non-implementer verify — whoever verifies a piece of work is not who implemented it; a second person or a second session.
3. Derived, not declared — board/register state is computed from evidence; silence reads as unverified, never as success; never edit generated state by hand.
4. Draft-PR-first; the human merges — all work lands on a branch behind a draft PR; direct pushes to main and self-merges are out.
5. One logical change = one branch = one PR — merged or closed = done; follow-up work is a new branch.
6. Merge, never rebase, never force-push a branch anyone else may have.
7. A red check is a work item, never a wait state — reproduce, fix, push; "flake" needs evidence posted on the PR.
8. A blocked action is a stop signal — never route around a guard, gate, or refusal; escalate to the human instead.
9. Removing a security control is a human decision, always — leave the gate red, escalate with evidence.
10. No attribution lines in commits, PRs, or comments.

## CI recipe

1. Install the pinned statusgen release binary: detect the platform, read its line
   from ´.assay-versions´ (´statusgen-<platform>  <tag>  <sha256>´), download that
   release asset, and check its sha256 against the pinned digest. An absent pin
   line or a digest mismatch is a REFUSAL, never a guess — nothing unverified is
   ever installed. Re-pin (never edit in place) on an upgrade, so the bump shows
   in a diff.
2. Run ´statusgen --lint´ on every pull request. A red lint is a work item, not
   a wait state.
3. Regenerate the board on main only: the push-to-main half runs
   ´statusgen --root .´ and commits STATUS.md. STATUS.md has a SINGLE writer —
   never commit it on a branch.
4. Run ´statusgen --decision-gate --pr <N>´ on every pull request (GitHub): the
   network layer of the decision-gate hold, which reads who wrote a ´gate: human´
   brief's ruling. It binds only once a repository admin makes it a REQUIRED
   status check; a merged workflow does not do that.

The scaffolded workflow already does all four. If you rewrite it, keep those
four properties; they are what make the board derived rather than declared.

## This repo's bindings — fill these in

The invariants are universal; this section is not. Write down what a session
cannot infer about THIS repo, and nothing else. Answer each line or record it as
not applicable — an unanswered line is a guess waiting to happen.

- Streams — which streams exist, what each owns, and where the streams tree is
  rooted if not at the repo root.
- Pinned tools — which tools are pinned, in which pin file, and the install and
  upgrade commands for this repo.
- The human gate — who, by account name, and which acts require them here: merge,
  the ready-flip, release tags.
- Risk paths — the concrete file and directory globs in this repo that force a
  human gate when a diff touches them.
- Generated / single-writer artifacts — what must never be hand-edited or
  committed on a branch, and which job is the single writer of each.
- Isolation mechanics — whether the checkout is shared, where worktrees go, and
  the branch-naming convention.
- The review identity — the reviewing account as it appears in this repo, so a
  worker can tell a genuine verdict from a relayed or forged one.
`

	scaffoldAgents = `# AGENTS.md

Scaffolded by ´statusgen init´ — this file is yours to edit.

This repo keeps its agent instructions in CLAUDE.md at the repo root: the ten
methodology invariants, the CI recipe, and this repo's own local bindings. Read
that file first.

CLAUDE.md is the SINGLE home for those rules. Do not copy them here — two files
carrying the same rules is drift with a start date, and the overlap is itself the
bug. If your harness reads only AGENTS.md, MOVE the content across and delete
CLAUDE.md, so there is still exactly one instruction file.
`

	nextSteps = `
Scaffolded the streams structure. Next:

  1. Fill .assay-versions: replace the REPLACE_WITH_TAG / REPLACE_WITH_SHA256 tokens
     with a real statusgen release tag + per-platform sha256 (from that release's
     checksums.txt on medici-finance/assay). CI installs the pinned binary and
     refuses on a placeholder line, so this is the one required bootstrap step.
  2. Lint the set:         statusgen --root . --lint
  3. Generate the board:   statusgen --root .          writes STATUS.md at the repo root
  4. Replace docs/streams/{{stream}}/ with your own stream, then delete it.
  5. Commit {{cifile}} — the two-half single-writer CI
     is already bootstrap-safe (porcelain STATUS.md guard, [skip-status-regen] marker).
  6. Fill in the "This repo's bindings" section of the scaffolded CLAUDE.md. The
     ten invariants above it are universal and stay as they are; the bindings are
     the half nothing can write for you. AGENTS.md points at that one file.
`

	nextStepsNoCI = `
Scaffolded the streams structure. NO CI half was written.

  The origin remote's host is {{host}}, which is neither github nor gitlab, so
  statusgen could not tell which CI half to scaffold. It does NOT guess GitHub: a
  GitHub workflow on another forge is inert and would leave the board with no single
  writer. Resolve the forge one of two ways, then re-run init to write the CI half:

    * point the origin remote at your forge (a github or gitlab host), OR
    * re-run with an explicit half:   statusgen init --forge github|gitlab --root .

  Everything else was scaffolded. Next:

  1. Fill .assay-versions: replace the REPLACE_WITH_TAG / REPLACE_WITH_SHA256 tokens
     with a real statusgen release tag + per-platform sha256 (from that release's
     checksums.txt on medici-finance/assay).
  2. Lint the set:         statusgen --root . --lint
  3. Generate the board:   statusgen --root .          writes STATUS.md at the repo root
  4. Replace docs/streams/{{stream}}/ with your own stream, then delete it.
  5. Fill in the "This repo's bindings" section of the scaffolded CLAUDE.md.
`

	nextStepsEnd = `
STATUS.md has a SINGLE writer (main's CI): regenerate it locally freely to preview,
but never commit it on a branch. The scaffolded example stream keeps docs/streams/
non-empty, so --lint is green from the first commit — no --allow-empty-root needed.
`

	gitlabRunnerNote = `
GitLab runner — REQUIRED before CI can be called installed:

  * These jobs are UNTAGGED and Assay registers no runner for you. You need a Linux
    Docker (or Kubernetes) executor that will pick them up: EITHER a runner with
    run_untagged = true, OR add your instance's required tag(s) to each job's tags:
    (see the commented "ADOPTER: runner" placeholder in .gitlab-ci.yml). Do not
    hardcode a tag from another instance — the required set is instance-local.
  * Verify by watching the first merge-request (or default-branch) pipeline: a job
    must reach running or a terminal non-stuck failure (e.g. STATUSGEN_PUSH_TOKEN
    unset — a LATER red). A job left in pending / stuck_pending_no_matching_runners
    is could-not-check, NOT "CI installed". See docs/adopting-assay-gitlab.md,
    section "Runners and job tags".
`

	checkoutStep = `      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
`

	installStep = `      - name: Install pinned statusgen (channel E — sha256-verified release binary)
        env:
          GH_TOKEN: ${{ github.token }}
        run: |
          set -euo pipefail
          plat="$(uname -s | tr A-Z a-z)-$(uname -m | sed 's/^x86_64$/amd64/; s/^aarch64$/arm64/')"
          line="$(grep "^statusgen-$plat " .assay-versions || true)"
          if [ -z "$line" ]; then
            echo "::error::no .assay-versions pin for platform $plat — refusing rather than guessing"
            exit 1
          fi
          tag="$(printf '%s' "$line" | awk '{print $2}')"
          sha="$(printf '%s' "$line" | awk '{print $3}')"
          gh release download "$tag" --repo medici-finance/assay --pattern "statusgen-$plat" -O /tmp/statusgen
          echo "${sha}  /tmp/statusgen" | shasum -a 256 -c -
          sudo install -m 0755 /tmp/statusgen /usr/local/bin/statusgen
`

	rosterStep = `      # LOUD, not silent: an unset roster is reported here by name, because
      # statusgen itself only echoes configured=false and role-bindings=(none bound).
      - name: Report trust-roster presence
        run: |
          if [ -z "${ASSAY_TRUSTED_BOT_SLUGS:-}" ]; then
            echo "::notice::ASSAY_TRUSTED_BOT_SLUGS is not set — no trust roster for this run. Every roster-backed statusgen check (the Evidence-actor check on verified/done rows) reports could-not-check, which is NOT a pass. Set the repository Actions VARIABLES ASSAY_BLESS_LOGIN, ASSAY_TRUSTED_LOGINS, ASSAY_TRUSTED_BOT_SLUGS (with its verifier= binding), ASSAY_ALLOWED_REPOS and ASSAY_HUMAN_LOGIN_MAP — the NON-secret roster, never a token or key."
          else
            echo "trust roster present: ASSAY_TRUSTED_BOT_SLUGS is set (statusgen echoes the effective role-bindings= below)"
          fi
`

	githubCI = `# statusgen CI — the two-half single-writer shape (medici-finance/assay
# docs/adopting-assay.md, section: add-statusgen-ci). The PR half runs --lint
# only; the push-to-main half regenerates STATUS.md and commits it. STATUS.md is
# generated by this workflow on main and has a SINGLE writer: never commit
# STATUS.md on a branch.
#
# statusgen comes from ONE place — the sha256-pinned release binary named in
# .assay-versions (channel E), installed and hash-verified below. Vendoring the
# source is retired: a vendored copy is an unpinned fork that rots silently. Fill
# .assay-versions with a real tag + per-platform digest before the first run; the
# install step refuses rather than guesses on a placeholder/absent pin line.
#
# TRUST ROSTER — the NON-secret half, from repository (or organization) Actions
# VARIABLES, never secrets. Under Actions statusgen reads the roster from the
# environment, so without the env block below every roster-backed check (the
# Evidence-actor check on verified/done rows — which identity committed each
# brief's Evidence lines — and the trust gates) reports could-not-check on every
# run while the job stays green: a silent gap, not a pass. Set the five variables
# under Settings > Secrets and variables > Actions > Variables. They carry logins,
# numeric ids and role bindings only (ASSAY_TRUSTED_BOT_SLUGS must bind
# verifier=<slug>:<bot-user-id> for the Evidence-actor check to run); a token or
# key never belongs in any of them. Each job below reports whether the roster was
# present, so an unset roster is LOUD in the job log. See
# docs/adopting-assay.md, section: configure-roster.
name: statusgen
on:
  pull_request:
  push:
    branches: [main]
permissions:
  contents: write
env:
  ASSAY_BLESS_LOGIN: ${{ vars.ASSAY_BLESS_LOGIN }}
  ASSAY_TRUSTED_LOGINS: ${{ vars.ASSAY_TRUSTED_LOGINS }}
  ASSAY_TRUSTED_BOT_SLUGS: ${{ vars.ASSAY_TRUSTED_BOT_SLUGS }}
  ASSAY_ALLOWED_REPOS: ${{ vars.ASSAY_ALLOWED_REPOS }}
  ASSAY_HUMAN_LOGIN_MAP: ${{ vars.ASSAY_HUMAN_LOGIN_MAP }}
jobs:
  lint:
    if: github.event_name == 'pull_request'
    runs-on: ubuntu-latest
    steps:
      # Full history, not the default one-commit checkout: --lint compares the
      # findings register with the version at the merge-base of HEAD and
      # refs/remotes/origin/main, and refuses register transitions (one PROBLEM)
      # when that ref is absent. fetch-depth: 0 fetches every branch into
      # refs/remotes/origin/*, so the base resolves.
{{checkout}}
{{install}}
      # A freshly-init'd tree ships an example stream, so docs/streams/ is never
      # empty on day one and --lint is green WITHOUT --allow-empty-root. If you
      # delete the example before authoring your own stream, add --allow-empty-root
      # to the line below for that transitional window ONLY — do not leave it on, or
      # the empty-root PROBLEM can never fire for a genuine regression.
{{roster}}
      - name: statusgen --lint
        run: statusgen --lint
  regen:
    # STATUS.md is generated on main only, never on a branch (single writer).
    if: github.event_name == 'push'
    runs-on: ubuntu-latest
    steps:
      # Full history here too, not only in lint: the regen runs the same checks,
      # and the ones that read git history (a changelog fragment a release has
      # consumed, Evidence staleness) are could-not-check on a shallow checkout.
      # A consumed fragment a brief names then stays a PROBLEM and the regen
      # fails on the default branch while the PR lint passed.
{{checkout}}
{{install}}
{{roster}}
      - name: Regenerate STATUS.md
        run: statusgen --root .
      # Regenerate every board: generated stream README's Briefs table (its
      # authoring columns), the same single-writer discipline as STATUS.md. A
      # README without board: generated is left hand-maintained (NOTICE only).
      - name: Regenerate stream README tables
        run: statusgen regen --readmes --root .
      # ONLINE DRIFT COMPARATOR (opt-in). When this repo grants the regen job
      # ´pull-requests: read´ and ´issues: read´ and passes ´--repo <owner>/<name>´,
      # ´statusgen regen --readmes --repo …´ folds the PR witnesses through the
      # lifecycle derivation and prints a NOTICE for every board cell that
      # disagrees with the derived state. It is READ-ONLY (the reconcile verb
      # touches only read endpoints) and never fires offline — a could-not-check
      # is not a drift. Uncomment and add the permissions to enable it:
      #   run: statusgen regen --readmes --root . --repo ${{ github.repository }}
      - name: Commit generated board surfaces if they changed
        run: |
          set -euo pipefail
          # IGNORED-PATH GUARD (#2915): board_add, defined just below (statusgen's
          # boardadd.sh, embedded verbatim), stages the board — or, when this repo's
          # .gitignore makes git refuse a path, prints an ::error:: naming the rule
          # and the fix and fails. It never force-adds over your ignore rules.
{{boardadd}}          git config user.name  'statusgen'
          git config user.email 'statusgen@users.noreply.github.com'
          # Path-scoped add: STATUS.md plus the generated stream README tables.
          board_add STATUS.md docs/streams
          # BOOTSTRAP-SAFE GUARD: guard on ´git status --porcelain´ for the paths,
          # NOT ´git diff --quiet´. git diff sees only TRACKED files, so on a repo
          # with no STATUS.md yet the diff guard mis-fires ("nothing to commit")
          # and the first board is NEVER created; porcelain reports the new/staged file.
          if [ -n "$(git status --porcelain -- STATUS.md docs/streams)" ]; then
            git commit -m 'chore(status): regenerate [skip-status-regen]'
            git push
          fi
  # DECISION-GATE HOLD (spec/lifecycle-v1.md section 4.5), the network layer. A
  # gate: human brief this PR moves to implemented, verified or done, relabels
  # away from human, or drops needs a ruling: link to an unedited comment, on its
  # decision issue, by a login ASSAY_HUMAN_LOGIN_MAP maps to a human (never a bot
  # or app), naming the brief by its board id. --lint above carries the offline
  # layer, which checks only that a well-formed link is there. This job is what
  # tells a desk relay from a human ruling, so it binds a merge only once a
  # repository admin makes it a REQUIRED status check (Settings > Branches >
  # branch protection, or a ruleset). Merging this workflow does not do that.
  # It never runs at a PR's ready-flip. With ASSAY_HUMAN_LOGIN_MAP unset every
  # ruling is refused (fail-closed).
  decision-gate:
    if: github.event_name == 'pull_request'
    runs-on: ubuntu-latest
    permissions:
      contents: read
      pull-requests: read
      issues: read
    steps:
      # Full history: the hold judges the PR against its merge-base.
{{checkout}}
{{install}}
      - name: statusgen --decision-gate
        env:
          GH_TOKEN: ${{ github.token }}
          PR_NUMBER: ${{ github.event.pull_request.number }}
        run: |
          set -euo pipefail
          # A pinned statusgen older than the hold has no such flag: that is
          # could-not-check, so the job fails rather than passing unchecked.
          if ! statusgen --help 2>&1 | grep -q -- '-decision-gate'; then
            echo "::error::the pinned statusgen predates the decision-gate hold — re-pin .assay-versions to a release that has --decision-gate"
            exit 1
          fi
          statusgen --root . --decision-gate --pr "$PR_NUMBER"
`

	runnerNote = `  # ADOPTER: runner — this job is UNTAGGED, so a runner with run_untagged = true
  # will pick it up. If your instance's runners are tagged (run_untagged = false),
  # uncomment tags: and list the tag(s) your Linux Docker/Kubernetes executor
  # requires. Do NOT copy a tag from elsewhere — the required set is instance-local.
  # tags: [REPLACE_WITH_YOUR_RUNNER_TAG]
`

	gitlabCI = `# statusgen CI — the two-half single-writer shape on GitLab, mirroring the GitHub
# workflow (medici-finance/assay docs/adopting-assay.md, section: add-statusgen-ci).
# The merge-request half runs --lint only; the default-branch half regenerates
# STATUS.md and commits it. STATUS.md is generated by this pipeline on the default
# branch and has a SINGLE writer: never commit STATUS.md on a branch.
#
# statusgen comes from ONE place — the sha256-pinned release binary named in
# .assay-versions (channel E). Its release assets live on the medici-finance/assay
# GitHub releases even when THIS project is on GitLab, so the install step fetches
# them over HTTPS and hash-verifies below (no ´gh´ needed). Fill .assay-versions
# with a real tag + per-platform digest before the first run; the install step
# refuses rather than guesses on a placeholder/absent pin line.
#
# The regen job pushes STATUS.md back to the default branch. GitLab's default CI
# job token cannot push, so create a project (or group) access token with the
# write_repository scope and set it as a MASKED and PROTECTED CI/CD variable named
# STATUSGEN_PUSH_TOKEN. Protected means only pipelines on protected refs receive
# it, so the default branch this job runs on must be a protected branch. A
# masked-only variable is still injected into merge-request pipelines, which run
# the MR branch's own CI file — anyone who can open an MR could then read the
# token and push to the default branch past the merge gate. Until it is set the
# regen job stops with a clear message rather than pushing. Before it regenerates,
# the job checks the token (GitLab self-introspection, then a dry-run push); a
# failed push is classified, so an EXPIRED, REVOKED or under-scoped token says so
# instead of reading as a moved default branch. See
# docs/adopting-assay-gitlab.md, section "Board-push credential" for the token
# kind, minimum role, variable visibility, and the failure classes.
#
# TRUST ROSTER — the NON-secret half, as the CI/CD variable STATUSGEN_ROSTER_ENV.
# On a GitLab runner statusgen reads its roster from ${HOME}/.config/assay/roster.env
# (there is no GITHUB_ACTIONS environment transport here), and nothing writes that
# file on a fresh runner. A missing roster file is a REFUSED configuration, not a
# partial one, so without this variable the merge-request job's statusgen --lint
# refuses (LINT: REFUSED configuration, exit 5) and that job FAILS; the regen job
# still writes the board, but every roster-backed check on it (the Evidence-actor
# check on verified/done rows: which identity committed each brief's Evidence
# lines; the trust gates) reports could-not-check, which is not a pass. Set
# STATUSGEN_ROSTER_ENV to the roster.env CONTENTS (Variable type, multi-line) or
# as a File-type variable; both jobs materialise it into that path with
# owner-only permissions before statusgen runs, and print a NOTICE naming the
# variable and each job's outcome when it is unset. It holds logins,
# numeric ids, and role bindings ONLY (ASSAY_TRUSTED_BOT_SLUGS must bind
# verifier=<forge>:<slug>[:<id>] for the Evidence-actor check to run) — never a
# token, key, or password: it is NOT masked and NOT protected, so the merge-request
# --lint half receives it too, and a secret-shaped key makes the job refuse. See
# docs/adopting-assay-gitlab.md, section "Trust roster for CI".
#
# DEAD-CLAIM DECAY — the regen job also decays dead claims: a branch whose merge
# request has already merged or closed is dropped before it can consume its
# stream's dispatch cap. That read is the project's merge-request listing over the
# v4 API, and it uses the predefined CI_API_V4_URL, CI_PROJECT_ID and CI_JOB_TOKEN
# every job already has — nothing to configure. If your instance does not expose
# the merge_requests endpoint to the job token, set a project access token with the
# read_api scope as the CI/CD variable STATUSGEN_GITLAB_TOKEN and it is used
# instead. When the listing cannot be read, the run prints
# "could-not-check: claims not decayed" and the generated board carries the same
# line: the job still succeeds, because an undecayed claim set holds briefs back
# rather than handing the same brief to two sessions. Read it as work possibly
# hidden, never as a clean board. See docs/adopting-assay-gitlab.md, section
# "Dead-claim decay credential".
#
# DECISION-GATE HOLD (spec/lifecycle-v1.md section 4.5). The offline layer runs
# inside --lint below: a gate: human brief moved to implemented, verified or done,
# relabelled or dropped needs a well-formed decision-issue: and ruling: link. The
# network layer (statusgen --decision-gate), which reads WHO wrote the ruling and
# refuses a bot's, reads GitHub issues only and is not scaffolded here. On GitLab
# the hold is therefore the well-formed-link check alone; review must catch a
# relayed ruling.
#
# RUNNER — a GitLab pipeline needs a runner that will PICK UP these jobs, and Assay
# neither installs nor configures one for you. Unlike GitHub's hosted
# ´runs-on: ubuntu-latest´, a self-hosted GitLab instance has no default executor.
# The jobs below carry NO ´tags:´, so only a runner configured to take untagged
# jobs (´run_untagged = true´) will run them. Where an instance's runners are
# tagged with ´run_untagged = false´ (a common default), an untagged job sits in
# ´pending´ / ´stuck_pending_no_matching_runners´ and never starts — the pipeline
# fires but nothing eligible picks it up. You need a Linux Docker (or Kubernetes)
# executor and ONE of:
#   (a) a runner with ´run_untagged = true´, or
#   (b) the instance's required tag(s) added to each job's ´tags:´ list (see the
#       commented ADOPTER: runner placeholder under each job).
# The install is NOT proven while a job is still ´pending´: CI counts as installed
# only once a job has LEFT pending (reached ´running´, or a terminal non-stuck
# failure such as an unset STATUSGEN_PUSH_TOKEN). Registering a runner is
# instance-admin work, outside Assay's scope. See docs/adopting-assay-gitlab.md,
# section "Runners and job tags".
stages: [statusgen]

.statusgen-install: &statusgen-install
  - |
    set -euo pipefail
    plat="$(uname -s | tr A-Z a-z)-$(uname -m | sed 's/^x86_64$/amd64/; s/^aarch64$/arm64/')"
    line="$(grep "^statusgen-$plat " .assay-versions || true)"
    if [ -z "$line" ]; then
      echo "no .assay-versions pin for platform $plat — refusing rather than guessing"
      exit 1
    fi
    tag="$(printf '%s' "$line" | awk '{print $2}')"
    sha="$(printf '%s' "$line" | awk '{print $3}')"
    curl -fsSL "https://github.com/medici-finance/assay/releases/download/$tag/statusgen-$plat" -o /tmp/statusgen
    echo "${sha}  /tmp/statusgen" | sha256sum -c -
    install -m 0755 /tmp/statusgen /usr/local/bin/statusgen

# Materialise the NON-secret trust roster (see TRUST ROSTER above). LOUD when
# absent: statusgen itself only echoes configured=false / role-bindings=(none
# bound), which reads as a clean board unless you know to look.
.statusgen-roster: &statusgen-roster
  - |
    set -euo pipefail
    if [ -z "${STATUSGEN_ROSTER_ENV:-}" ]; then
      echo "NOTICE: STATUSGEN_ROSTER_ENV is not set — no trust roster for this job."
      echo "statusgen reads the roster from ${HOME}/.config/assay/roster.env, which nothing has written. A missing roster file is a REFUSED configuration, not a partial one."
      echo "Merge-request job: statusgen --lint refuses it — it prints 'LINT: REFUSED configuration; trust-dependent checks could-not-check' and exits 5, so the merge-request job FAILS until the variable is set."
      echo "Default-branch regen job: the board is still generated, but every roster-backed check on it (the Evidence-actor check on verified/done rows, the trust gates) reports could-not-check. That is NOT a pass."
      echo "Set a CI/CD variable named STATUSGEN_ROSTER_ENV holding the NON-secret roster lines (ASSAY_TRUSTED_BOT_SLUGS with its verifier= binding, ASSAY_TRUSTED_LOGINS, ASSAY_BLESS_LOGIN, ASSAY_ALLOWED_REPOS, ASSAY_HUMAN_LOGIN_MAP) — never a token, key, or password. See docs/adopting-assay-gitlab.md, section Trust roster for CI."
    else
      install -d -m 700 "${HOME}/.config/assay"
      umask 077
      if [ -f "${STATUSGEN_ROSTER_ENV}" ]; then
        # File-type variable: the value is the path of a temp file holding the contents.
        cp "${STATUSGEN_ROSTER_ENV}" "${HOME}/.config/assay/roster.env"
      else
        # Variable-type variable: the value IS the contents.
        printf '%s\n' "${STATUSGEN_ROSTER_ENV}" > "${HOME}/.config/assay/roster.env"
      fi
      chmod 600 "${HOME}/.config/assay/roster.env"
      # The roster is the NON-secret half. A secret-shaped key means a credential was
      # pasted where logins and ids belong: refuse rather than let it near a job log.
      if grep -Eiq '^[[:space:]]*(export[[:space:]]+)?[A-Za-z0-9_]*(TOKEN|SECRET|PASSWORD|PRIVATE_KEY)[A-Za-z0-9_]*=' "${HOME}/.config/assay/roster.env"; then
        echo "STATUSGEN_ROSTER_ENV carries a secret-shaped key (TOKEN/SECRET/PASSWORD/PRIVATE_KEY). The roster is the NON-secret half — logins, ids, role bindings — never a token, key, or password. Refusing rather than guessing."
        rm -f "${HOME}/.config/assay/roster.env"
        exit 1
      fi
      echo "trust roster materialised from STATUSGEN_ROSTER_ENV: $(grep -c '^ASSAY_' "${HOME}/.config/assay/roster.env" || true) ASSAY_ key(s) at ${HOME}/.config/assay/roster.env"
    fi

{{anchors}}statusgen-lint:
  stage: statusgen
{{runner}}
  rules:
    - if: '$CI_PIPELINE_SOURCE == "merge_request_event"'
  # Full history, not a shallow clone: --lint compares the findings register with
  # the version at the merge-base of HEAD and refs/remotes/origin/main, and
  # refuses register transitions (one PROBLEM) when that ref is absent. A
  # merge-request pipeline fetches only the pipeline ref, so the script fetches
  # main into refs/remotes/origin/main before statusgen runs.
  variables:
    GIT_DEPTH: "0"
  script:
    - *statusgen-install
    # A freshly-init'd tree ships an example stream, so docs/streams/ is never
    # empty on day one and --lint is green WITHOUT --allow-empty-root. If you
    # delete the example before authoring your own stream, add --allow-empty-root
    # to the line below for that transitional window ONLY — do not leave it on, or
    # the empty-root PROBLEM can never fire for a genuine regression.
    - *statusgen-roster
    # If the project has no main branch the fetch fails and the job goes on:
    # statusgen then decides, refusing register transitions when findings exist.
    - git fetch --no-tags origin "+refs/heads/main:refs/remotes/origin/main" || echo "NOTICE - could not fetch main into refs/remotes/origin/main, and statusgen --lint refuses findings-register transitions without it"
    - statusgen --lint

statusgen-regen:
  # STATUS.md is generated on the default branch only, never on a branch (single
  # writer). The first rule stops the job re-firing on its OWN regen commit: the
  # push carries the [skip-status-regen] marker, so this pipeline does not loop.
  stage: statusgen
{{runner}}
  rules:
    - if: '$CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH && $CI_PIPELINE_SOURCE == "push" && $CI_COMMIT_MESSAGE =~ /\[skip-status-regen\]/'
      when: never
    - if: '$CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH && $CI_PIPELINE_SOURCE == "push"'
  # Full history, as in statusgen-lint: the regen runs the same checks, and the
  # ones that read git history (a changelog fragment a release has consumed,
  # Evidence staleness) are could-not-check on a shallow clone, so a consumed
  # fragment a brief names would fail this job.
  variables:
    GIT_DEPTH: "0"
  script:
    - *statusgen-install
    - |
      if [ -z "${STATUSGEN_PUSH_TOKEN:-}" ]; then
        echo "STATUSGEN_PUSH_TOKEN is not set — cannot push the regenerated board."
        echo "Create a project access token with the write_repository scope and set it as a masked and protected CI/CD variable named STATUSGEN_PUSH_TOKEN (protected: the default branch must be a protected branch). Refusing rather than guessing."
        exit 1
      fi
    # CREDENTIAL PREFLIGHT, before the board is regenerated: GitLab is asked about
    # the token itself, then a dry-run push authenticates without writing. An
    # expired, revoked or under-scoped token stops HERE with its own message. The
    # token is read by an inline credential helper, never put in a URL or argument.
    - *statusgen-pushcred
    - |
      PUSHCRED_FORGE=gitlab
      PUSHCRED_TOKEN_VAR=STATUSGEN_PUSH_TOKEN
      board_remote="https://${CI_SERVER_HOST}/${CI_PROJECT_PATH}.git"
      pushcred_preflight "statusgen board regen" "$board_remote" "HEAD:${CI_DEFAULT_BRANCH}" || exit 1
    - *statusgen-roster
    - statusgen --root .
    # IGNORED-PATH GUARD (#2915): board_add stages the board, or names the
    # .gitignore rule that stops git staging it, and fails. Never a force-add.
    - *statusgen-boardadd
    - |
      set -euo pipefail
      git config user.name  'statusgen'
      git config user.email 'statusgen@users.noreply.gitlab.com'
      board_add STATUS.md
      # BOOTSTRAP-SAFE GUARD: guard on ´git status --porcelain -- STATUS.md´, NOT
      # ´git diff --quiet -- STATUS.md´. git diff sees only TRACKED files, so on a
      # repo with no STATUS.md yet the diff guard mis-fires ("nothing to commit")
      # and the first board is NEVER created; porcelain reports the new/staged file.
      if [ -n "$(git status --porcelain -- STATUS.md)" ]; then
        git commit -m 'chore(status): regenerate [skip-status-regen]'
        # One classified attempt: a moved default branch reads as exactly that
        # (the next push to it regenerates the board); every credential class
        # fails with its own message. git's output is shown masked.
        if ! pushcred_push "$board_remote" "HEAD:${CI_DEFAULT_BRANCH}"; then
          pushcred_fail "$(pushcred_classify)" "statusgen board regen"
          exit 1
        fi
      fi
`
)
