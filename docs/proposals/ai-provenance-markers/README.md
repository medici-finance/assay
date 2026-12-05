# Policy-configured AI provenance markers on commits and changes

**Status:** draft — design proposal only; no approval is recorded and no implementation is authorized by this document.

Issue: #8297

This proposal scopes an optional, adopter-configured way to mark agent-authored work with
machine-readable provenance: a Git commit trailer naming the Assay role, and a label on the
draft pull or merge request `deskpr create` opens. It ships no code, workflow, script, manifest
or allow-list change. It records the problem as the source stands, the security controls the
feature must not weaken, the options with their costs, and the decisions the owner has to make
before an implementation brief is written.

All source citations are pinned to commit `7e38536815113179c656d63bacc1a1cfe31f403a` of this
repository, the `main` head the draft was last checked against.

## 1. Problem

Some adopters work under governance or transparency rules that require AI-authored changes to
carry a machine-readable marker on both the change request and the commits in it. Assay does not
offer a configurable marker today. What exists instead:

- **Commit identity.** Each role worktree commits as the role's own identity.
  `deskwt role-init` writes the worktree-scoped `user.name` and `user.email`
  (`tools/desk/cmd/deskwt/roleinit.go:797-801`). On GitLab the commit address is either a
  role service-account noreply address or a shared session-user address, bound per role
  through `ASSAY_GITLAB_ROLE_EMAILS` (`docs/adopting-assay-gitlab.md:184-216`). Under the
  session-user model, every role commits as the same human-looking address, so a commit
  author alone does not say that an agent wrote it.
- **Change-body trailers.** `deskpr` requires one link trailer (`Brief:`, `Authors:`,
  `Issue:` or `Cross-repo-brief:`; `tools/desk/internal/deskkit/trailer.go`) and appends an
  `On-behalf-of:` trailer naming the human principal to the body it sends
  (`tools/desk/cmd/deskpr/deskpr.go:404-411`; prefix defined at
  `tools/desk/internal/deskkit/principal.go:118`). Neither is a provenance marker, and neither
  reaches a commit.
- **Model and tier labels.** After a worker opens its draft, the coordinator applies an
  `authored-model:` / `authored-tier:` label pair under an attested stamp
  (`tools/desk/internal/deskkit/modelstamp.go:117-127`). That pair records which model wrote
  the change for Assay's own accounting. It is GitHub-label shaped, applied by a separate
  identity after creation, and its values are not adopter-chosen. It is not a policy marker.
- **Contributor prose.** The pull-request template asks "Automated assistance" as free text
  (`.github/PULL_REQUEST_TEMPLATE.md:20-23`). No tool reads the answer.
- **A standing rule against attribution lines.** Resident rule R5 forbids `Co-Authored-By`
  lines in commits and generated-with lines in change bodies, issues and comments
  (`plugins/assay/resident-rules.md:48-49`). A provenance trailer is close to that class.
  Section 5, decision D1, covers the conflict.

The issue names `writeguard` as one enforcement point. `writeguard` is the harness
pre-tool-use guard for file-write isolation; its decisions come from `deskcore/writepolicy`
(`tools/desk/cmd/writeguard/guard.go:11`) and it does not read commit content. The component
that already reads every commit message in a pushed range is the outbound-write check, run by
`deskpr` before its own push and by the `deskpushguard` pre-push hook on every push
(`tools/desk/internal/deskkit/outboundpush.go:1-18`, `:76`). This proposal places commit
enforcement there, or in CI, and not in `writeguard`. Decision D3 asks the owner to confirm
that placement.

### What the triage asked a brief to settle

The intake triage comment on the issue (a trusted identity) set four requirements. Each one is
carried into this design:

1. Off by default and configured per adopter. A project that sets nothing gets no markers and
   no new refusals (sections 3 and 4).
2. Trailer content limited to the role, plus an optional harness and tier, enforced by a value
   check rather than by convention (section 4.2).
3. Where enforcement lives. `deskpr` can stamp at create; commits made outside `deskpr` can
   only be checked (section 4.3).
4. How the GitLab commit-author split interacts with a role trailer (section 4.4).

## 2. Scope

**In scope:** a configuration surface; a commit trailer with a closed value set; a check of
that trailer on agent-authored pushed commits; a label applied at `deskpr create` on GitHub
and GitLab; the failure semantics of each.

**Out of scope:** a cryptographic attestation of authorship (signing, SLSA-style provenance);
changing who may merge; editing the human pull-request template; any marker on issues or
comments; markers on commits a human authors (the session-user GitLab case, where a human's
commit cannot be told apart by author, is open decision D10 in section 4.4); rewriting commits
already pushed.

**Success observable:** on an adopter with the policy set to `require` and the C3 job enabled,
a change whose role-authored commits lack exactly one well-formed trailer fails that required
CI check. Where C3 cannot attribute commits to a role (a session-user GitLab adopter), it
fails as could-not-check instead, never passes (section 4.4). C3 is the only binding layer. C1 refuses such a push before it leaves the machine
when the pre-push hook runs, but it is advisory: a push the hook does not run for skips C1
(section 4.3). Every draft `deskpr create` opens carries the configured label. On an adopter
with the policy unset, behaviour is byte-identical to today.

## 3. Security-control boundaries that must not weaken

The feature adds a write path to every agent commit and every agent change. Each control below
stays exactly as strong as it is at the pinned commit. An implementation that cannot meet one
of these stops and escalates. It does not relax the control.

| Control | Where it lives | What must hold |
|---|---|---|
| Outbound-write check over commit messages, branch names and added lines | `tools/desk/internal/deskkit/outboundpush.go:1-18` | The trailer is scanned like any other commit text. No allow-list entry, scan exemption or override is added for trailer lines. |
| `deskpr` body scans (secret, self-containment, link trailer) | `tools/desk/cmd/deskpr/deskpr.go:282` (`scanWrite`) and `:297-308` (`SelfContainCheck`); the `On-behalf-of:` append runs after them at `:404-411` | The label adds no body text that bypasses a scan. If a body marker is added (option L2), it is appended the same way `On-behalf-of:` is, after the scans, and from a closed value set only. |
| Draft-only creation and the merge hold | `deskpr.go:424` (`CreateHeldDraftChange`) | Label application never opens a change ready and never resolves or skips the GitLab merge-hold thread. |
| Model-stamp authority | `modelstamp.go:117-127` | The worker never writes `authored-*` or `dispatched-*` labels. The provenance label uses a separate name with no overlap, and no capability floor, auto-lane or verifier admission reads it. |
| Trust gate | roster trust read | Trailer and label are self-asserted text. No trust, admission or gate decision reads them as identity. |
| Commit identity binding | `roleinit.go:797-801`; `docs/adopting-assay-gitlab.md:184-216` | The trailer supplements commit identity and never replaces it. `ASSAY_GITLAB_ROLE_EMAILS` validation and the commit-identity preflight are unchanged. |
| Off-by-default | new | With no policy key set, no refusal, stamp or label happens, and no unconfigured adopter is ever refused. A policy key that is set but invalid shows as `INVALID` in the effective-config block and is never read as `off`, because a typo in `require` would then turn enforcement off with no signal. What an invalid value refuses is open decision D11 (section 5), which needs a human ruling. The recommended default refuses only the act that key governs (section 4.1), so an invalid label name never refuses a push. The closest existing handling has the same per-act shape and refuses no push: an invalid `ASSAY_GITLAB_ROLE_EMAILS` makes every GitLab role refuse to stamp (exit 5) while the rest of the roster keeps working (`docs/adopting-assay-gitlab.md:210-211`). If the configuration cannot be read at all, the check reports could-not-check, never a pass. |
| Leak-sweep and secret-scan gates in CI | existing workflows | Unchanged. No trailer-shaped exemption is added to any pattern file. |
| No-force-push / merge-never-rebase | push guard | No option may rewrite commits that have already been pushed to add a trailer. |

### Rejected options (each weakens a control)

These were considered and are rejected. They are listed so a later brief does not reintroduce
them:

- **R-a. Exempt trailer lines from the outbound-write check** so values such as a harness name
  cannot trip a scan. This weakens the outbound check, and the closed value set (section 4.2)
  makes it unnecessary.
- **R-b. Stamp by rewriting commits at push time** (amend or filter the range). This rewrites
  history and needs a force-push, both of which are denied.
- **R-c. Reuse the `authored-model:` / `authored-tier:` labels as the provenance marker** and
  let `deskpr` write them. This gives the worker a stamp authority it is refused today.
- **R-d. Refuse unmarked commits when the policy is unset**, as a safe-looking default. This
  breaks every adopter that has not opted in, which the triage named as a harm.
- **R-e. Read the trailer as an identity or trust signal** (for example, to admit a reviewer or
  skip a gate). Trailer text is forgeable by anyone who can commit.

## 4. Design

### 4.1 Configuration

A single policy key per concern, read from the adopter's config home through the existing
roster/config loader (`LoadConfig` at `tools/desk/internal/deskkit/rosterconfig.go:1131`, cached
by `EffectiveConfig` at `:1116`), with no repository-tracked file the agent could rewrite during
its own run. Each new key must also be admitted to the known-key schema: `knownRosterKeys`
(`rosterconfig.go:632`) delegates to `KnownRosterKeys` in `deskcore/trust/roster.go:9`. An
`ASSAY_` key missing there draws an unknown-key notice from the desk tools and a refusal of the
whole configuration from `statusgen` (`rosterconfig.go:612-617`). Listing a key there does not
make anything read it; the loader's parse must read it as well (`rosterconfig.go:623-628`).

- `ASSAY_PROVENANCE_TRAILER` = `off` (default) | `stamp` | `require`
- `ASSAY_PROVENANCE_TRAILER_KEY`: the trailer key, default `Assay-Role`, validated as a Git
  trailer token. A key in the reserved set is refused as invalid, compared case-insensitively.
  The reserved set holds at least `Co-authored-by` and `Signed-off-by` (R5 forbids the first,
  and forges and DCO tooling read both as authorship or sign-off), and the keys Assay already
  reads. Those are the change-body trailers `Brief`, `Authors`, `Issue`, `Cross-repo-brief` and
  `On-behalf-of`; the body line `Worker-Attestation`
  (`tools/desk/internal/deskkit/workerattestation.go:38`); and the commit trailer
  `Retires-test`, which the test ledger parses from commit messages
  (`tools/desk/internal/testledger/ledger.go:397-401`). This list is the minimum at the pinned
  commit, not a closed list: the implementing brief re-derives it from the trailer and body-line
  readers in `tools/desk` at its own head. So an adopter cannot configure the marker into a
  vendor attribution line the D1 ruling keeps forbidden, or into a key another tool already
  reads. Decision D2 may instead fix the key and drop this setting.
- `ASSAY_PROVENANCE_TRAILER_FIELDS`: a subset of `role,harness,tier`, default `role`
- `ASSAY_PROVENANCE_LABEL`: empty (default, no label) or a label name, validated against the
  forge's label-name rules

The key names are placeholders. Decision D2 asks the owner to confirm the namespace. The
effective-config block the desk tools already print shows each value, including `INVALID`,
the same way `ASSAY_GITLAB_ROLE_EMAILS` is shown today.

**An invalid value refuses only the act its key governs (recommended default; open decision
D11, which needs a human ruling).** The first three keys govern the trailer. An invalid
`ASSAY_PROVENANCE_TRAILER` refuses the trailer check's push at C1 (exit 5), fails C3 where an
adopter enabled it, and makes C2 stamp nothing, because the intended mode cannot be known. An
invalid `ASSAY_PROVENANCE_TRAILER_KEY` or `ASSAY_PROVENANCE_TRAILER_FIELDS` refuses what the
trailer policy in force would do with it: under `require`, the C1 push (exit 5) and C3; under
`stamp`, the C2 stamp only, reported, with no push refused; with the trailer policy unset or
`off`, nothing, and the value is only shown as `INVALID`. An invalid `ASSAY_PROVENANCE_LABEL` refuses only the label
step at `deskpr create`, reported the way a label-write failure is (section 4.5); it never
refuses a push or the trailer check. A push refusal for an invalid value is a refusal outside
D4's bound ("only when the adopter set `require`"), which is why D11 needs its own ruling.

### 4.2 Trailer value check

The trailer is one line, `<Key>: <role>[; harness=<h>][; tier=<t>]`. Each field comes from a
closed set that already has one owner in the source, and the check reads that owner rather than
restating it:

- **role:** the bound roster role names.
- **tier:** the exec-tier vocabulary `execTierValues`
  (`tools/desk/internal/deskkit/modelstamp.go:183`), read through `CanonicalDispatchTier`
  (`modelstamp.go:200`), the one normalisation every tier reader already uses.
- **harness:** `cellctl`'s `harnessValues` (`tools/desk/cmd/cellctl/cell.go:31`: `claude`,
  `codex`, `cursor`). That list is the one owner of the harness vocabulary: the cell loader,
  `set`, `show`, `desk`, `up` and `smoke` all validate against it (`cell.go:595`, `set.go:49`,
  `set.go:486`, `show.go:34`, `desk.go:79`, `up.go:330`, `smoke.go:36`). The trailer check adds
  no list of its own. `cellctl` is a command package, so the outbound check cannot import the
  variable where it stands. The implementation moves that one definition, unchanged, into an
  internal package that both `cellctl` and the check import, so the vocabulary is still
  defined once. A parity test between two copies is the fallback only if that move is refused
  (decision D9).

  The harness vocabulary already has drift that this proposal does not fix and does not add
  to: `envkeys.go:179` restates the three values as a literal; the native container plan
  accepts only `claude` and `codex` with its own literal test
  (`tools/desk/internal/cellcontainer/config.go:357-358`); and the refusal text at
  `desk.go:80`, `up.go:331` and `smoke.go:37` says "claude or codex" while the check above it
  admits all three values. The trailer admits every value in `harnessValues`, because the
  field records the harness that made the commit, and `cursor` is a supported harness on house
  cells. Decision D9 asks the owner to confirm that set.

Any other value is refused. Free text is never admitted, so paths, hostnames, account names,
session ids, model credentials and token material cannot appear by construction. The outbound
check still runs over the line as the second layer (R-a).

Model ids are excluded from the default field set. Decision D5 covers that.

### 4.3 Where enforcement lives

`deskpr` does not create commits. Workers commit with `git` directly, so `deskpr` cannot stamp
a commit. The options:

| Option | Mechanism | Covers | Cost |
|---|---|---|---|
| **C1. Check at push** (recommended) | `OutboundCheckPush` gains a policy pass: in `require`, each commit in base..head authored by a role identity must carry exactly one valid trailer | `deskpr` pushes and every hook-guarded push | Client-side and advisory like every hook. A raw `git push --no-verify`, or a checkout whose `core.hooksPath` does not point at the committed shim (`tools/desk/cmd/deskpushguard/hookinstall.go:2`), skips it. Only the house `deskgit` wrapper refuses `--no-verify` (`tools/desk/cmd/deskgit/transportexec.go:92`). |
| **C2. Stamp locally** | A `prepare-commit-msg` hook, installed by the same installer as the pre-push shim (`tools/desk/cmd/deskpushguard/hookinstall.go`, pre-push only today), appends the trailer in `stamp` mode | Commits made in an installed role worktree | A new hook surface and an install-time change. `git commit --no-verify` skips it, and C1 behind it is skipped the same way by `git push --no-verify` or an unset `core.hooksPath`. Neither binds; only C3 does. |
| **C3. Required CI check** | A workflow job reads the change's commit range and fails on a missing or malformed trailer for role-authored commits | Everything that reaches the forge | Server-side and binding, but it adds a required check (a gate change for each adopter) and needs the role-identity list available in CI. |

Recommended shape: C1 always when the policy is `require`; C2 as the `stamp` mode; C3 offered
as an adopter-enabled job, not on by default. Deciding which commits count as "agent-authored"
uses the role commit identities the roster already binds. A human's commits are not checked
where the author field tells them apart from role commits. On a session-user GitLab adopter
the author field cannot tell them apart. What C1 does there is open decision D10 (section
4.4). A human on such an adopter commits from their own checkout, not inside a role worktree.

**Residual: a human can mark their own work as agent work.** The trailer is self-asserted
text (R-e). Anyone who can commit can add it to a commit they wrote, and the commit then
claims agent provenance it does not have. Where role commits are attributable by author, the
author field still shows the human. On a session-user adopter nothing does. No option here
closes this. The trailer records what the committer asserted, not who wrote the change, and
no reader may treat it as proof of either.

**Merge commits and squash.** A merge the worker makes (merge-never-rebase) is a role commit
and gets the trailer like any other. A forge squash-merge composes a new commit the tool never
sees. Whether that commit keeps the trailer depends on the forge's squash-message template.
Decision D6 covers this.

### 4.4 GitLab commit-author split

Under the session-user model in `docs/adopting-assay-gitlab.md:184-216`, every role commits as
one session-user address, so "authored by a role identity" cannot be read from the author
field. Two consequences:

- In `require` mode on a session-user adopter, C1 and C3 cannot tell an agent commit from a
  human commit by author, and no binding C1 or C3 reads names the role either. C3 reports
  could-not-check for commits it cannot attribute, never a pass. C1's behaviour is open
  decision D10, below.

**The CI conclusion of a C3 could-not-check.** A required check whose run ends `neutral` or
`skipped` satisfies GitHub branch protection, and a GitLab job marked `allow_failure` does not
block a merge, so either would turn could-not-check into a pass in effect. C3 therefore ends a
could-not-check run with a failing conclusion: check-run conclusion `failure` on GitHub, and a
failed job not marked `allow_failure` on GitLab. Its summary says could-not-check and names the
unattributable commits, so a reader can tell it from a missing or malformed trailer. The job
never uses `neutral`, `skipped`, `continue-on-error` or `allow_failure` for this case. The
consequence on a session-user adopter: with C3 enabled in `require` mode, every change whose
commits C3 cannot attribute fails C3, so C3 there blocks by blanket refusal until the attribution
gap is closed. That is why enabling C3 is part of D3, which needs a human ruling, and why an
adopter on the session-user model is told this before enabling it (brief 5).
- Under the per-role service-account model (`ASSAY_GITLAB_ROLE_EMAILS` bound), the author
  address identifies the role, and the trailer's role field must agree with it. A mismatch is
  refused.

The trailer never substitutes for fixing the identity split. That remains the existing
preflight's concern.

**What the push check can attribute today.** The pre-push hook has no worktree role binding
to read. Its only role input is `OutboundPush.Role`
(`tools/desk/internal/deskkit/outboundpush.go:69-70`). The hook fills that field from
`SessionTokenRole` and leaves it empty when that call fails
(`tools/desk/cmd/deskpushguard/outbound.go:52-55`). `SessionTokenRole` resolves the role from
the session's `DESK_LOOP` environment variable (`tools/desk/internal/deskkit/roletoken.go:116-130`;
the variable name is at `tools/desk/internal/deskkit/killswitch.go:19`). That signal has three
limits:

- It is self-asserted. The package documents its own use of the variable as "not a boundary:
  a session controls its own environment" (`roletoken.go:145-151`). An agent can clear or
  change it, and a human shell that sets it is read as that role.
- It is often absent. An operator's shell has no `DESK_LOOP`, so its pushes resolve to no role.
- It names the session, not the worktree. The pre-push check reads no worktree-scoped role
  value, and none exists in a form it could read. `deskwt role-init` writes two kinds of
  worktree-scoped configuration. The first is the commit identity, `user.name` and `user.email`
  (`tools/desk/cmd/deskwt/roleinit.go:797-801`). On a session-user adopter that is the address
  the human also commits as (`docs/adopting-assay-gitlab.md:212-213`). The second is the role's
  Git transport, written through `wireRoleTransport` (`roleinit.go:417`): the worktree's origin
  fetch and push URLs (`tools/desk/cmd/deskwt/transport.go:240-248`, `:284`), a reset of the
  unscoped `credential.helper` chain (`roleinit.go:535`, `:560`), and a host-scoped credential
  helper built from the role (`roleCredentialPath(role, ...)` at `roleinit.go:544`, the helper
  at `:554-557`, written at `:563`). Git consults that helper when the worktree pushes over
  https, so a per-worktree value derived from the role does sit on the push path. It is still
  not a role binding C1 can read. It holds a shell command and the path of a credential file,
  not a role name; nothing in the pre-push check parses it; reading a role back out of a
  credential command would couple provenance to credential wiring; and a session can rewrite
  its own worktree configuration, the same weakness option B of D10 names below.

So `DESK_LOOP` is not an identity signal, consistent with R-e and the Trust gate row in
section 3. On a session-user adopter, an empty role is not evidence that a push is a human's,
and the check must not read it as "not a role push, so nothing to check".

**Open decision D10: C1 on a session-user adopter. Owner: the driver (a human). Status: OPEN.
This draft does not choose.**

- **Option A (recommended): report could-not-check.** In `require` mode on a session-user
  adopter, C1 reports could-not-check for every push whose commits it cannot attribute to a
  role, never a pass. It is recommended because it adds no identity surface and can be
  reversed. Cost: on such an adopter C1 enforces nothing, and how the hook acts on that
  could-not-check follows its existing handling (today it announces, audits and allows the
  push: `tools/desk/cmd/deskpushguard/main.go:251-264`). C3 cannot attribute those commits
  either. Where the adopter has not enabled C3, `require` is therefore not enforced on such an
  adopter, only made visible. Where the adopter has enabled C3, its could-not-check fails the
  check (see "The CI conclusion of a C3 could-not-check" above and example 5), so `require`
  there blocks every unattributable change rather than checking it.
- **Option B: specify a new worktree role binding.** A role value written into the worktree's
  scoped configuration at `role-init`, read by C1 in place of `DESK_LOOP`. This is a new
  identity signal, so it is a human-ruled identity decision. The brief would have to say who
  may write the binding and why a session cannot rewrite its own, since today nothing stops a
  session editing its worktree configuration. The role-derived credential helper `role-init`
  already writes (above) does not remove that need: it does not name the role in a form C1
  reads, and it has the same rewrite weakness.

### 4.5 Change label

| Option | Mechanism | Cost |
|---|---|---|
| **L1. Label at create** (recommended) | After `CreateHeldDraftChange` returns, `deskpr create` applies `ASSAY_PROVENANCE_LABEL` through `Forge.ApplyLabels`, which already exists for GitHub and GitLab (`forge_github.go:2489`, `forge_gitlab.go:4142`). This is the same create-if-missing path the `desk-decided` label uses (`tools/desk/cmd/deskpr/decided.go:82-92`). | A label write can fail after the change exists. Report that loudly, as the `desk-decided` failure does; it does not undo the change. |
| **L2. Label plus body trailer** | L1, and also append a body line with the same closed-set value, after the scans, the same way `On-behalf-of:` is appended | A second marker to keep consistent. Useful where a policy reads bodies, not labels. |

`deskpr edit` never removes the label. Whether a later `deskpr update` re-applies a removed
label is decision D7.

## 5. Open decisions for the owner

Each open decision has a recommended default. "Human ruling" means the decision belongs to the
fixed human-gated set (a security control, a resident rule, a required check, or identity) and
cannot be taken as a reversible desk default. D1 is decided; D2 to D11 remain open.

| # | Decision | Recommended default | Needs a human ruling? |
|---|---|---|---|
| D1 | Does an opt-in provenance trailer and label conflict with resident rule R5 (no attribution lines)? Should R5 be clarified to exempt a policy-configured marker? | **Decided: option A.** R5 is clarified: vendor and harness attribution lines (`Co-Authored-By`, generated-with) stay forbidden, and an adopter-configured role marker from a closed value set, off by default, is allowed. This repository's own policy stays `off`. Ruling: https://github.com/medici-finance/assay/issues/8297#issuecomment-7390436116 | **Yes**, and it is recorded. R5 is a resident rule shipped to every adopter. |
| D2 | Config key namespace and trailer key default (`ASSAY_PROVENANCE_*`, `Assay-Role`) | As in 4.1, with the reserved-key refusal. Alternative: fix the key and drop `ASSAY_PROVENANCE_TRAILER_KEY`. | No. Reversible naming before release. |
| D3 | Commit enforcement point: C1 / C2 / C3 combination, and confirmation that `writeguard` is not the place | C1 for `require`, C2 for `stamp`, C3 opt-in; `writeguard` unchanged | **Yes** for C1 and C3: the first changes the pre-push guard and the second adds a required check. C2 alone would be a reversible default. |
| D4 | Does `require` mode refuse at the hook (exit 5) or warn and leave the decision to CI? | Refuse at the hook, but only when the adopter set `require` | Yes, as part of D3. A new refusal in a guard is a control change. What a set but invalid value refuses is D11. |
| D5 | Are model ids allowed as a trailer field? | No. Role, harness and tier only. A model id is not a secret, but it changes often and is already recorded by the attested `authored-model:` label. | No. Reversible scope choice. |
| D6 | Squash-merge: require adopters to configure a squash template that keeps trailers, or document the gap? | Document the gap and recommend merge commits or a template. Do not enforce it. | No. Documentation. |
| D7 | Label lifecycle after create: re-apply on `deskpr update` if removed? | No. Apply once at create. Removal is a visible human act. | No. |
| D8 | L1 or L2 (label only, or label plus body line)? | L1 | No. |
| D9 | Harness field: which values, and how the check reads them | Every value in `cellctl`'s `harnessValues` (`claude`, `codex`, `cursor`). The one definition moves, unchanged, to an internal package that `cellctl` and the check both import. Alternatives: admit only the `claude`/`codex` subset the native container plan accepts; or keep the list in `cellctl` and pin a second copy to it with a parity test. | No. Reversible; no control or identity changes. |
| D10 | C1 on a session-user GitLab adopter, where no signal attributes a push to a role (section 4.4). **OPEN; owner: the driver.** | Not chosen. Option A, recommended: report could-not-check, never a pass, because it adds no identity surface and can be reversed. Option B: specify a new worktree role binding. | **Yes.** Option B is a new identity signal, so the decision belongs to a human. |
| D11 | A policy key set to an invalid value (a typo such as `requrie`, a reserved trailer key, a bad label name): what does it refuse? (section 4.1, section 3 Off-by-default row) | Never read as `off`; always shown as `INVALID`. Refuse only the act the key governs: an invalid trailer policy refuses the C1 push (exit 5), fails C3 where enabled and stops C2; an invalid trailer key or field list refuses what the trailer policy in force would do; an invalid label name refuses only the label step at `deskpr create`, never a push. Alternatives: refuse every push while any key is invalid (broader than the problem, and an invalid label would stop every push); or report could-not-check at the hook and leave refusal to C3 (an invalid `require` then enforces nothing client-side). | **Yes.** An invalid-value push refusal is a new guard refusal outside D4's bound (D4 refuses only when the adopter set `require`), so it is a control change. |

## 6. Acceptance examples for the eventual briefs

These are the conditions the implementation briefs' Verify tables should prove. Each runs
hermetically against fixture repositories and fake forges. None needs a live service.

1. Policy unset: a push of unmarked role commits passes the outbound check exactly as before,
   and `deskpr create` applies no label. Regression guard for R-d.
2. `require` set: a role commit without the trailer is refused, naming the commit and the key.
   Where role commits are attributable by author (GitHub, or GitLab with
   `ASSAY_GITLAB_ROLE_EMAILS` bound), a human-authored commit in the same range is not refused.
   On a session-user GitLab adopter, no push is attributed to a role by author or by
   `DESK_LOOP`, and a push with `DESK_LOOP` unset is never read as a human push that needs no
   check. The rest of that arm waits on decision D10. Under option A, C1 reports
   could-not-check for the push, never a pass. Under option B, the brief that specifies the
   binding writes this arm (section 4.4).
3. A trailer carrying a value outside the closed set (a path, a hostname, a free-text harness)
   is refused by the value check and, independently, still scanned by the outbound check.
4. A trailer whose role disagrees with the bound GitLab role address is refused.
5. On a session-user GitLab adopter, C3 reports could-not-check for an unattributable commit,
   never a pass: the run ends with conclusion `failure` on the GitHub fake (never `neutral` or
   `skipped`) and as a failed job not marked `allow_failure` on the GitLab fake, and its summary
   names could-not-check and the commit (section 4.4).
6. `deskpr create` with a label configured applies it on both forge fakes. A label-write failure
   after creation is reported and leaves the draft and its merge hold intact.
7. The provenance label never matches any reader of `authored-*` or `dispatched-*`.
8. A trailer key set to a reserved key in any letter case (`co-authored-by`, `SIGNED-OFF-BY`,
   `On-Behalf-Of`, `retires-test`) shows as `INVALID` and is never used as the trailer key.
   What is refused waits on D11. Under its recommended default: with the trailer policy at
   `require`, the push is refused at C1 (exit 5) naming the key; at `stamp`, C2 stamps nothing
   and says so, and no push is refused; at `off` or unset, nothing is refused (section 4.1).
9. A policy key set to an invalid value shows as `INVALID` and is never treated as `off`
   (section 3, Off-by-default row). What it refuses waits on D11. Under its recommended
   default: `ASSAY_PROVENANCE_TRAILER=requrie` refuses the push at C1 (exit 5) naming the key;
   an invalid `ASSAY_PROVENANCE_LABEL` with the trailer policy unset refuses no push, and
   `deskpr create` opens the draft, applies no label and reports the invalid label key.

## 7. How implementation follows

This document is `draft`. Under `spec/lifecycle-v1.md` section 8.4 it becomes `approved` only
in the change that lands the owner's ruling. Under section 8.3 an `approved` document must
also carry `Routes-to:`.

D1 is ruled (section 5), but this change does not edit R5. The R5 wording change belongs in an
implementation brief once this draft is approved, so the rule text and the feature it admits
land together.

D3 and D4 are still open. They touch a client-side guard and possibly a required check, and
the R5 change touches a resident rule. Briefs that implement them are therefore expected to be
risk-gated. Under `spec/lifecycle-v1.md` section 4.4, such a brief cannot move from `todo` to
`in-progress` until it cites an approved `DR-<slug>` design-decision record carrying a dated
human `decided-by` stamp. No such record exists for this proposal, and the D1 ruling is not
one. This draft does not create a record and asserts no ruling beyond D1.

D10 is also open and belongs to the driver. Until it is ruled, brief 2 does not specify C1's
behaviour on a session-user adopter. D11 is open and needs a human ruling too. Until it is
ruled, briefs 1 to 3 do not specify what an invalid value refuses beyond showing it as
`INVALID` and never reading it as `off`.

Once approved, a likely decomposition is:

1. Configuration keys, validation and effective-config display (no behaviour change when unset).
2. Trailer value check and the C1 pre-push policy pass. This brief also moves `harnessValues`
   to the shared internal package (D9), so the check reads the same single list `cellctl` does.
3. `deskpr create` label (L1) on both forges.
4. Optional: the C2 `prepare-commit-msg` stamp and the C3 CI job, each gated on its own ruling.
5. Adopter documentation, including the GitLab identity interaction, what C3 does on a
   session-user adopter (section 4.4), and the squash gap.
6. The R5 wording change that carries the D1 ruling, in `plugins/assay/resident-rules.md`.

Brief 6 lands no later than brief 2, so no adopter can turn on a marker that R5 still forbids.
Brief 1 is independent. Briefs 2 and 3 depend on 1. Brief 4 depends on 2.
