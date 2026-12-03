---
stream: forge-neutral
repo: medici-finance/assay
serves: assay
status: active
priority: P1
track: platform
issues: []
board: generated
---

# forge-neutral Stream

Make the **desk verbs the only sanctioned forge write path, on GitHub and on GitLab
alike** — so that a session's writes are bounded by the verbs' guards rather than by
whatever its credential happens to allow.

Origin: the driver's direction of 2026-09-02 — *"we need a stream to have our tooling be
useful on both GitLab and GitHub. The curl/jq path is a boundary problem: it lets any
session do whatever the token allows, even though the Apps/PATs themselves limit
things."* The evidence that turned that direction into a plan is
[`forge-gitlab`'s live pilot report](../forge-gitlab/pilot-report.md) (run 2026-09-02
against a real GitLab group), whose §2 records that **every write in the round trip was a
hand-built `curl` call** because no desk verb has a GitLab backend, and whose deviations
D-1, D-2, D-3 and D-9 name the identity and substrate gaps this stream closes.

## Purpose

Three claims, each measured rather than assumed. The matrix below is the measurement.

**1. The verbs are the boundary; a raw API call has no boundary at all.**
`deskkit` is described in its own package doc as *"the shared safety plumbing for the
desk-tools suite … kill switch, audit log, rate limit, idempotency store, secret scan,
version stamp, and the canonical exit-code contract"*
(`tools/desk/internal/deskkit/doc.go:1-8`), and the forge surface those verbs reach through
is deliberately closed: fifteen enumerated operations, no generic `Do`/`Raw` method, no
caller-supplied endpoint (`tools/desk/internal/deskkit/forge.go:173-220`), with a
CI-enforced shell-exec ban and no-passthrough shape check
(`.github/workflows/forge-surface-control.yml:1-25`). A session that holds a role token file
and reaches the forge directly gets none of that: no audit line, no rate limit, no secret
scan of the body it posts, no enumerated operation set, no refusal it must respect. It can
perform any write the credential allows — including writes the verbs are built to refuse.
The App/PAT permission set is a *ceiling*, not the control; the verbs are the control. So:
**any forge the fleet runs on must be reachable THROUGH the verbs, and the verbs must
refuse rather than fall back to a raw call.** The pilot is the counter-example that proves
the point — on GitLab there was no verb to use, so the round trip ran on `curl`, and every
guard above was absent for the duration.

**2. Identity is forge-shaped, and today that shape is hardcoded.**
The trust roster keys identities as `[role=]slug[:id]` and then accepts exactly two
renderings of a login — `<slug>[bot]` and `app/<slug>`
(`tools/desk/internal/deskkit/rosterconfig.go:783-800`); the commit-identity preflight
requires the GitHub noreply form `<bot-user-id>+<slug>[bot]@users.noreply.github.com`
(`tools/desk/internal/deskkit/preflight.go:730,752-754`); statusgen's Evidence-actor lint
resolves an accepted verifier by parsing that same address
(`statusgen/evidenceactor.go:165,225-247`); `--auto-flip-model` composes the reviewer login
by appending a literal `"[bot]"` (`statusgen/autoflip.go:179-185`); and `verifyrun` derives
its `Runner` cell from `GITHUB_ACTIONS`/`GITHUB_ACTOR` or local git config
(`statusgen/verifyrun.go:621-645`). A GitLab service account is none of those things — it is
a numeric bot user with a `service_account_group_<id>_*@noreply.gitlab.com` commit address.
The consequence is measured, not predicted: on the pilot, with Evidence committed by a
distinct non-implementing verifier account, the lint reported *"0 row(s) are backed"* — **a
correctly verified row was indistinguishable from a self-attested one**
([pilot D-3](../forge-gitlab/pilot-report.md)), and the witness row named a host-derived
handle rather than the acting account ([D-9](../forge-gitlab/pilot-report.md)). A check that
cannot recognise the acting identity does not fail loudly; it fails open.

**3. The substrate around the verbs is GitHub-keyed too.**
`statusgen init` scaffolds `.github/workflows/assay-statusgen.yml` and nothing else
(`statusgen/init.go:84`), so a GitLab adopter's board has no single writer at all, while
`--lint` still exits `0` with a NOTICE (`statusgen/claimdecay.go:95-97`) — a silently
degraded check (`#349`). The cross-machine dispatch claim is a `refs/dispatch/*` ref whose
*release* has no GitLab expression: `DeleteRef` answers *"could-not-check: GitLab exposes no
general ref-delete endpoint … a claim held outside refs/heads has no CE equivalent and is
NOT reported released"* (`tools/desk/internal/deskkit/forge_gitlab.go:1227-1240`). `cellctl`
requires a GitHub App PEM and mints installation tokens against hardcoded `api.github.com`
(`tools/cellctl/cellctl:285,134-152`). The public leak gate's verdict is a GitHub **commit
status** (`.github/workflows/leaksweep-pattern.yml:1-27`). And the front door is the same
shape: the install skill has **zero** GitLab mentions, states *"Prerequisite: two GitHub
accounts"* (`plugins/assay/skills/install/SKILL.md:60`) and acquires its pinned binaries with
`gh release download` (`:90,:109`, and `plugins/assay/skills/adopt/SKILL.md:31`), so an
adopter on a GitLab-only box stalls at the front door, before any of the above is reached.

**How this stream measures itself.** The blockers are not this stream's discovery; they are
already enumerated in the tree. `tools/desk/internal/forgeban/allowlist.go` is a permit
register of the surviving forge-CLI call sites — 22 resolved `gh` rows plus 2 unresolved-argv
rows — locked by a ratchet (`const allowedInvocationCeiling = 24`, `allowlist.go:56`) that
fails both when the list grows *and* when a migration forgets to lower it. Its header reduces
every remaining row to two blocker shapes (`allowlist.go:21-40`): **(identity)** the tool
reaches the forge under the caller's ambient CLI credential by documented design, and both
backends refuse an unminted token *"so that no desk write can silently run as whatever
identity happens to be active"* — routing it through the seam is therefore a token-custody
decision, not a transport change; and **(no-op)** the operation has no enumerated `Forge`
method, and the freeze rule forbids adding one speculatively. This stream is the set of briefs
that answer those rows, and **the ceiling is its progress metric: 24 at `deae247`, 10 at the
end of wave 3.**

**Scope boundary.** [`forge-gitlab`](../forge-gitlab/README.md) built the seam and the two
backends; this stream **wires the fleet onto it** and makes the wiring the only path. It
does not re-litigate the GitLab security-parity ruling (that is `../forge-gitlab/spec.md` §1
and §3) and it adds no new forge backend.

## Measured matrix — verb × forge path × identity assumption

Measured on this branch's base, `deae247` (2026-09-02). `Forge` = reaches the forge through
`deskkit.Forge`; `gh` = shells the `gh` binary; `net/http` = hand-rolled requests against
`deskkit.GitHubAPIBase`; `git` = plain git, already forge-neutral.

### The head finding

**Nothing constructs a `Forge`.** Both backends are complete —
`GitHubForge` (`tools/desk/internal/deskkit/forge_github.go`) and `GitLabForge`
(`tools/desk/internal/deskkit/forge_gitlab.go`) implement all fifteen methods — and:

- `grep -rn 'GitHubForge{\|GitLabForge{' tools/ --include='*.go' | grep -v _test.go` → **0 hits**.
- No `NewForge` / `ForgeFor` / `ResolveForge` / `NewGitHubForge` / `NewGitLabForge`
  constructor exists anywhere in `deskkit`. There is no resolver to call.
- The only non-`deskkit` consumer of the interface is `fanoutloop`'s dispatch sink
  (`tools/desk/cmd/fanoutloop/land.go:70-97`), whose constructor
  `newForgeDispatchSink` is called **only from a test**
  (`cmd/fanoutloop/fanoutloop_test.go:561`); in production the field is nil and the sink
  returns *"no forge wired into the sink"* (`land.go:93-94`). The file says so itself:
  *"wired only at cutover, on the owner's call"* (`land.go:35`).
- The one `--forge` selector in the whole suite is a **session-settable flag** on
  `desktoken` (`tools/desk/cmd/desktoken/desktoken.go:454`), and it selects a *token-custody
  path*, not a backend — it never constructs a `GitLabForge` (`desktoken.go:475-482` →
  `cmd/desktoken/gitlab.go:163`). There is no `ASSAY_FORGE` anywhere, no `forge:` config key
  in any yaml/json/toml, and no verb reads a forge from repo config.

So the seam is real, its backends are real, and the fleet does not touch it —
`tools/desk/internal/deskkit/forge.go:169` calls `Forge` *"the single seam every desk tool
reaches a forge through"*, which is the design intent, not the measured state. `#274` reports
the same thing from the other side (the `go-gh` migration's call-site half did not land);
measured from this side it is stronger: **the seam has no production consumer at all**, so
"which forge" is not yet a question any verb can be asked.

Two properties sit **deliberately outside** the interface and must be bound elsewhere
(`forge.go:10-17`): token minting/identity — *"a `Forge` is handed an already-minted token;
it never mints one"* — and the budget/rate-limit/breaker/body-check wrappers the calling verb
applies around a call. Brief 01 is where those bindings are specified; getting them wrong is
how a resolver quietly becomes a way to act as the wrong identity.

### Write verbs

| Verb | Forge path | Forge-selectable? | Identity assumption |
|---|---|---|---|
| `deskpr` | `gh` — `runCmd(dir, "gh", …)` (`cmd/deskpr/exec.go:87`), PR create at `cmd/deskpr/deskpr.go:294` | no | `GH_TOKEN` injected into the shelled `gh` (`cmd/deskpr/exec.go:54`); App-minted worker token |
| `deskreply` | `gh` (`cmd/deskreply/exec.go:79`, token at `:43`) | no | same as `deskpr` |
| `deskflip` | `gh` — `pr ready` (`cmd/deskflip/flip.go:325`), `pr edit` (`:675,:681`), `gh api …/pulls/<n>/reviews` (`:870`), checks (`:453,:914`) | no | reviewer App login; GitHub review-state vocabulary |
| `deskfile` | `gh` (`cmd/deskfile/exec.go:50`), issue create at `cmd/deskfile/deskfile.go:473` | no | `--raised-by <role>` resolved against the roster |
| `deskclose` | `gh` — `runGH` (`cmd/deskclose/exec.go:48`), close at `cmd/deskclose/github.go:195`, authority read at `cmd/deskclose/authority.go:129` | no | roster `worker=`/`reviewer=` bindings (`cmd/deskclose/superseded.go:39`) |
| `deskpost` | `net/http` — `apiBaseURL = deskkit.GitHubAPIBase`, *"deliberately NO env var or flag override"* (`cmd/deskpost/github.go:26-33`); App installation mint at `:185` | no | GitHub App JWT → installation token |
| `deskevidence` | `net/http` — same binding (`cmd/deskevidence/github.go:25-29`); installation mint at `:220`; Evidence written via the **Contents API** (`:358`) | no | verifier App bot login (`cmd/deskevidence/github.go:44-46`); GitHub App custody end to end |
| `deskrelease` | `net/http` (`cmd/deskrelease/github.go:23,109`); creates tag refs at `:194-196` | no | `desktoken desk --repo <slug>` installation token (`github.go:38`) |
| `deskdigest`, `deskdisposition`, `deskmerge`, `deskdispatch`, `scanloop` | `gh` (`cmd/deskdigest/exec.go:47`; `cmd/deskdisposition/exec.go:30`; `cmd/deskmerge/exec.go:56` + `git push` at `merge.go:322`; `cmd/deskdispatch/dispatch.go:631-632`; `cmd/scanloop/lane.go:275`) | no | mixed: `TrustedAuthorID`, ambient credential, or none |
| `desktoken` | GitHub App mint **or** GitLab PAT rotate (`cmd/desktoken/gitlab.go:163`) | **yes — but by flag, and it is a custody switch, not a backend switch** (`cmd/desktoken/desktoken.go:454,475-482`) | GitHub side needs `AppID(role)` + PEM (`desktoken.go:493`); GitLab side needs neither, and reads `GITLAB_API_BASE` with no fallback (`gitlab.go:54-55`) |

### Read verbs and loops

| Verb | Forge path | Forge-selectable? | Identity assumption |
|---|---|---|---|
| `deskboard` | `gh` (`cmd/deskboard/board.go:143`) | no | role App installation token per account; roster bots + `ASSAY_HUMAN_LOGIN_MAP` (`board.go:39,1750`) |
| `issueboard` | `gh` (`cmd/issueboard/board.go:147`) | no | roster logins |
| `scanloop` | `gh` (`cmd/scanloop/trust.go:159`, `cmd/scanloop/lane.go:275`) | no | trust gate over GitHub logins |
| `reviewloop` / `verifyloop` / `commsloop` | via `loopengine` + the verbs they drive | no | inherited from the driven verb |
| `deskdispatch` | `gh` for labels (`cmd/deskdispatch/dispatch.go:631-632`); claim delegated to the consumer repo's dispatch-claim script (`:54`, argv at `:440`) | no | claim key grammar `<repo>--<stream>--<NN>` (`:667`) |
| `fanoutloop` | `git` for local claim reads (`internal/loopengine/writescope_io.go:47`); **`Forge.DeleteRef`** for release (`cmd/fanoutloop/land.go:99`) | n/a — forge is nil in production | `refs/dispatch/*` namespace (`land.go:107`) |
| `deskroster`, `deskpushguard`, `deskadvisory`, `repohardenguard` | `gh` (`cmd/deskroster/roster.go:214,231`; `cmd/deskpushguard/main.go:401`; `cmd/deskadvisory/advisory.go:183` — `gh auth token`, i.e. the **ambient** credential; `cmd/repohardenguard/check.go:46` — rulesets and App permissions) | no | GitHub logins, ruleset and App-permission vocabulary with no GitLab analogue yet |
| `deskgit` | `git` only, host deliberately **not** bound to `github.com` (`cmd/deskgit/deskgit.go:320`) | n/a | holds no credentials (`cmd/deskgit/main.go:58`) — the one already-neutral verb |
| `deskclaim`, `deskcomms`, `deskscanbody`, `desksourceguard`, `deskverdict`, `deskversion`, `deskmigrate`, `deskpins`, `deskwt`, `verifyloop`, `commsloop`, `opmetrics`, `muhar`, `upgrade-assay`, `writeguard` | `local` — no forge reach | n/a | `deskwt` builds the bot commit identity `<botUserID>+<slug>[bot]@…` (`cmd/deskwt/roleinit.go:44,143-144`) |

**The register, not a grep, is the authoritative count.** `forgeban` permits **22 resolved
`gh` call sites** plus 2 unresolved-argv rows, ceiling **24**
(`tools/desk/internal/forgeban/allowlist.go:56`), each with a `TODO(forge-surface)` naming its
blocker. Distribution: `deskflip` 6 · `deskroster` 2 · `deskadvisory`, `deskboard`,
`deskclose`, `deskdigest`, `deskdispatch`, `deskdisposition`, `deskfile`, `deskmerge`,
`deskpr`, `deskpushguard`, `deskreply`, `issueboard`, `repohardenguard`, `scanloop` 1 each ·
plus `cmd/scanloop/lane.go::RealExec` and `internal/askassay/probe.go::execRead` as
unresolved-argv rows (`allowlist.go:227,240`).

### statusgen

| Surface | Forge path | Identity assumption |
|---|---|---|
| `--auto-flip-model` | `gh pr view` (`statusgen/autoflip.go:518`) + `gh api repos/<r>/pulls/<n>/reviews` (`:528`), commit→PR at `:397` | reviewer login composed as `<slug>` + literal `"[bot]"` (`:179-185`) |
| `verifyrun` | none (local) | `GITHUB_ACTIONS`/`GITHUB_ACTOR`, else git config; GitHub noreply parsed at `verifyrun.go:641-645`; runner derived at `:1152`, refusal at `:1154` |
| Evidence-actor lint | `git blame` only (`statusgen/evidenceactor.go:443`) — already forge-neutral in *mechanism* | accepted actor = roster `verifier=<slug>[:<id>]` (`:238`) matched against the GitHub noreply address regex (`:165`); could-not-check wrapper at `:527-529`; noted dead in CI at `:128-131` |
| `init` | writes `.github/workflows/assay-statusgen.yml` only (`statusgen/init.go:84`); workflow body at `:274` shells `gh release download` (`:311,:340`) | commits as `statusgen@users.noreply.github.com` (`:349`) |
| dead-claim decay | `gh pr list` (`statusgen/claimdecay.go:43`); NOTICE at `:95-97`, `LINT: PASS` regardless | — |
| `--scan-issues`, `--transcribe-*`, `--dora`, trust gate, corroborate | `gh api` / `gh issue list` / `gh api graphql` (`scanissues.go:102,810`; `transcribescan.go:72,104,132`; `doratiming.go:644,670,705`; `trustgate.go:204`; `corroborate.go:618,646,753`) | GitHub URL and GraphQL shapes hardcoded |
| network client | `const githubAPIBase = "https://api.github.com"` — *"the ONLY network code in statusgen"* (`statusgen/ghfetch.go:3,45`) | — |

### Substrate

| Surface | State at `deae247` |
|---|---|
| Dispatch claim | Ref namespace `refs/dispatch/*` (`cmd/fanoutloop/land.go:107`). **Create/read are plain git** — `for-each-ref` (`internal/loopengine/writescope_io.go:47`), `git ls-remote origin 'refs/dispatch/*'` in the skills — so already forge-neutral. **Release is not**: `DeleteRef` maps only `heads/<branch>` on GitLab and refuses the `dispatch/` namespace as could-not-check (`internal/deskkit/forge_gitlab.go:1227-1240`; op 15 in `../forge-gitlab/inventory.md:46`) |
| `cellctl` | `--deskd-app-pem` is a **required** flag on `new` (`tools/cellctl/cellctl:285,287-288`); `deskd` signs an RS256 App JWT (`:134-138`) and mints per-org installation tokens against `https://api.github.com` (`:140,147-150,152`); `new` symlinks the operator's `gh` config (`:293`) |
| Leak gate | Two GitHub workflows; the strong control half runs privately and posts its verdict as the `leak-sweep` **commit status** (`.github/workflows/leaksweep-pattern.yml:1-27`). No merge-request equivalent exists |
| Forge-surface enforcement | `.github/workflows/forge-surface-control.yml` — shell-exec ban, no-passthrough shape check, permit-register ratchet. **This is the control this stream extends**, not one it replaces |
| GitLab CI | **No `.gitlab-ci.yml` anywhere in the repo** (`git ls-files \| grep -c gitlab-ci` → `0`) |
| Install path | `plugins/assay/skills/install/SKILL.md` — **0** GitLab mentions; *"Prerequisite: two GitHub accounts"* (`:60`); binaries via `gh release download` (`:90,:109`). `plugins/assay/skills/adopt/SKILL.md:28` lists the eight CORE primitives, `:31` binds `install-statusgen` to `gh release download`. `docs/adopting-assay.md:12` declares itself *"GitHub-shaped throughout (Apps, rulesets, `gh`)"*. `statusgen/init.go` — **0** GitLab references |

## Briefs

<!-- statusgen:briefs:begin -->
| # | Brief | Wave | Effort | Status | Verified | Reviewed |
|---|-------|------|--------|--------|----------|----------|
| 01 | [Forge resolution contract — the forge comes from repo config, and refusal is the only fallback](brief-01-forge-resolution-contract.md) | 1 | M | implemented | — | — |
| 02 | [Forge-qualified identity — roster entries, bot renderings, review corroboration](brief-02-forge-qualified-identity.md) | 2 | M | implemented | — | — |
| 03 | [Write verbs A — deskpost, deskreply and deskflip onto the resolver](brief-03-write-verbs-comment-and-flip.md) | 2 | M | done | 2026-09-10 opus-4.8[1m]-verifier (assay a91bffd0; rows 1-12 + mutation 14 PASS; forgeban ceiling=9 DERIVED; row 13 statusgen could-not-check) | 2026-09-11 assay-reviewer-app[bot] (approved PR #820 @ 9e2e252827ca8df6736d7eebd6cfb12156366486) |
| 04 | [Write verbs B — deskpr, deskfile, deskclose and deskevidence onto the resolver](brief-04-write-verbs-issues-and-evidence.md) | 2 | M | implemented | — | — |
| 05 | [Claim layer — the GitLab shape of refs/dispatch/* and its release](brief-05-claim-layer-forge-shape.md) | 2 | M | done | 2026-09-10 opus-4.8[1m]-verifier (assay 48b978bb; rows 1-10 + mutation 12 PASS; ClaimRefNamespace DERIVED; row 11 statusgen could-not-check) | 2026-09-11 assay-reviewer-app[bot] (approved PR #828 @ 922a5f1e7860313962aba4a177f9c5ed901a31e3) |
| 06 | [Read verbs — deskboard, issueboard, scanloop and the loop planners on the seam](brief-06-read-verbs-on-the-seam.md) | 3 | M | done | 2026-09-10 opus-4.8[1m]-verifier (assay 48b978bb; rows 1-11 PASS; ceiling=9 DERIVED, rows 4/7b superseded by merged fn/12-13; row 12 statusgen could-not-check) | 2026-09-11 assay-reviewer-app[bot] (approved PR #829 @ 39d10e68256e8b1c497f4397456535ebbb23a849) |
| 07 | [statusgen acting identity — Evidence-actor and verifyrun name the forge identity that acted](brief-07-statusgen-acting-identity.md) | 3 | M | implemented | — | — |
| 08 | [statusgen forge-aware — init's CI scaffold, auto-flip corroboration, honest claim decay](brief-08-statusgen-forge-aware.md) | 4 | M | done | 2026-09-18 sonnet-5-verifier (forge-neutral/08 dispatched verifier; 12/13 rows checked-clean direct, row 13 could-not-check — pre-existing tool limitation tracked #1281; risk-value N/A) | 2026-09-19 assay-reviewer-app[bot] (approved PR #1331 @ fcd22ac3e204c6e953923b5dcd8b1821b76413d8) |
| 09 | [Substrate — the leak gate's verdict on merge requests, and cellctl's forge-aware new/up](brief-09-substrate-leakgate-and-cellctl.md) | 3 | M | implemented | — | — |
| 10 | [Conformance — one round trip driven entirely by desk verbs, and the writes they refuse](brief-10-conformance-round-trip.md) | 5 | M | todo | — | — |
| 11 | [Install without `gh` — binary acquisition, forge-neutral prerequisites, per-forge primitives](brief-11-install-without-gh.md) | 5 | M | implemented | — | — |
| 12 | [deskboard non-board reads onto the seam](brief-12-deskboard-non-board-reads-onto-the-seam.md) | 4 | L | done | 2026-09-10 opus-4.8[1m]-verifier (assay 48b978bb; rows 1-9 PASS; deskboard gh=0, ceiling=9 DERIVED; row 10 statusgen could-not-check) | 2026-09-11 assay-reviewer-app[bot] (approved PR #831 @ ab2b73a6065dd206ec7d65c78346a45880c64a29) |
| 13 | [Write verbs C — deskpr, deskfile and deskclose onto the resolver](brief-13-write-verbs-c-deskpr-deskfile-deskclose.md) | 3 | M | implemented | — | — |
| 14 | [Run and gate-approval verbs — RunWorkflow, ApproveGate and deskrun on the resolver](brief-14-run-and-gate-approval-verbs-deskrun.md) | 2 | M | implemented | — | — |
| 15 | [desklabel — a role-keyed label verb](brief-15-desklabel-role-keyed.md) | 2 | M | verified | 2026-12-03 assay-verifier-app[bot] @ 3cc6967ba3da (forge-identity) | — |
| 16 | [deskclose widened lanes — author-App self-withdraw, verifier reopen+close on verify-gate, and manifest as the documented human-ruled batch lane](brief-16-deskclose-widened-lanes.md) | 4 | M | implemented | — | — |
| 17 | [deskrun log and retry — read-only run-log access broadly, retry roster-bound like dispatch](brief-17-deskrun-log-retry.md) | 2 | M | implemented | — | — |
| 18 | [statusgen off gh — one desk-tools read verb on the seam, offline lint by default, one git walk](brief-18-statusgen-off-gh-one-read-verb.md) | 5 | L | in-progress | — | — |
| 19 | [Human-only surfaces made server-side — merge, workflow-file pushes, rulesets, variables, App installs](brief-19-human-only-surfaces-server-side.md) | 1 | M | implemented | — | — |
| 20 | [Measurements — what the reviewer writes, who reads claims, and what the file store can know about where it runs](brief-20-claim-store-measurements.md) | 1 | M | implemented | — | — |
| 21 | [Claim store seam — one interface in deskkit, resolved from cell configuration, refusing rather than falling back](brief-21-claim-store-seam-and-resolver.md) | 2 | M | implemented | — | — |
| 22 | [Claim readers onto the seam — the supervisor, the verdict stamp, the fan-out release and the roster read the resolved store](brief-22-claim-readers-onto-the-seam.md) | 3 | M | todo | — | — |
| 23 | [File claim store — claims in a directory on the cell's host, with the single-host declaration and the container, filesystem and mixed-store guards](brief-23-file-claim-store-and-guards.md) | 3 | M | todo | — | — |
| 24 | [Served claim store — the same directory store behind a small HTTP serve mode, member-initiated, holding no forge credential](brief-24-served-claim-store.md) | 4 | L | todo | — | — |
| 25 | [Store-aware duties — the reviewer needs repository read once the cell's store is set, and the boot check names the store](brief-25-store-aware-duties.md) | 3 | M | todo | — | — |
| 28 | [Scaffold defaults — a fresh host cell gets the file store and the declaration, a container cell gets the served store; existing cells are left alone](brief-28-scaffold-claim-store-defaults.md) | 5 | M | todo | — | — |
| 29 | [Adopter docs and store-neutral skills — supported topologies, the reviewer at repository read, and the removal window](brief-29-docs-and-store-neutral-skills.md) | 6 | M | todo | — | — |
| 30 | [Release-N cutover — ship, prove the narrowed reviewer on a live cell, then the operator narrows the grant](brief-30-cutover-and-lower-layer-proof.md) | 7 | M | todo | — | — |
| 31 | [Remaining roles' write audit — what the desk, worker, verifier and loop roles actually write, measured after the reviewer change is live](brief-31-remaining-roles-write-audit.md) | 8 | M | todo | — | — |
| 32 | [Release-N+1 deletion — the forge claim store is removed and an unset store key is refused](brief-32-forge-store-deletion.md) | 8 | M | todo | — | — |
| 33 | [Forge reads for statusgen's remaining sites — four operations and their result fields, each consumed by a deskread kind](brief-33-forge-reads-for-statusgen-s-remaining-sites.md) | 1 | L | implemented | — | — |
| 34 | [deskread CI workflow-token transport — an explicit, CI-only, read-only opt-in beside the App custody default](brief-34-deskread-ci-workflow-token-transport.md) | 1 | M | implemented | — | — |
| 35 | [Human-ruling resolvers onto the read verb — the decision-record ruling check, the transcribe lanes' sign-off check and their verdict-issue read go through deskread; the two ruling checks accept only a User author, the verdict-issue read keeps its Bot pin, and none holds a credential of its own](brief-35-ruling-resolver-onto-the-read-verb.md) | 6 | M | todo | — | — |
| 36 | [Importable fact reader SDK and first shared read](brief-36-importable-fact-reader-sdk-and-first-shared-read.md) | 1 | L | implemented | — | — |
| 37 | [Scoped forge mirror with persisted freshness, coverage and polling repair](brief-37-scoped-forge-mirror-with-persisted-freshness-coverage-and-polling-repair.md) | 7 | L | todo | — | — |
| 38 | [Forge event adapter, feedback observations and durable reevaluation demand](brief-38-forge-event-adapter-feedback-observations-and-durable-reevaluation-demand.md) | 8 | L | todo | — | — |
| 39 | [Typed forge service contract and scoped client SDK](brief-39-typed-forge-service-contract-and-scoped-client-sdk.md) | 3 | M | implemented | — | — |
| 40 | [Authenticated forge serving and role executor custody](brief-40-authenticated-forge-serving-and-role-executor-custody.md) | 9 | L | todo | — | — |
| 41 | [Write-through forge receipts and read-after-write projection](brief-41-write-through-forge-receipts-and-read-after-write-projection.md) | 10 | L | todo | — | — |
| 42 | [SHA-bound source queries and immutable result caching](brief-42-sha-bound-source-queries-and-immutable-result-caching.md) | 10 | L | todo | — | — |
| 43 | [Incremental forge indexes and dependency-aware invalidation](brief-43-incremental-forge-indexes-and-dependency-aware-invalidation.md) | 11 | M | todo | — | — |
| 44 | [Shared Git object and fetch reuse qualification trial](brief-44-shared-git-object-and-fetch-reuse-qualification-trial.md) | 11 | M | todo | — | — |
| 45 | [Forge service fault simulation and scoped cutover qualification](brief-45-forge-service-fault-simulation-and-scoped-cutover-qualification.md) | 12 | L | todo | — | — |
| 46 | [Pure read-only mirror kernel and conformance](brief-46-pure-read-only-mirror-kernel-and-conformance.md) | 2 | M | implemented | — | — |
| 47 | [Admitted incremental forge readers for mirror ingestion](brief-47-admitted-incremental-forge-readers-for-mirror-ingestion.md) | 2 | M | implemented | — | — |
| 48 | [Bound native mirror response allocation before decoding](brief-48-bound-native-mirror-response-allocation-before-decoding.md) | 3 | M | implemented | — | — |
| 49 | [Retire claim-decay stored GitHub login fallback](brief-49-retire-claim-decay-stored-github-login-fallback.md) | 0 | S | implemented | — | — |
| 50 | [Join admitted incremental reads to mirror observations](brief-50-join-admitted-incremental-reads-to-mirror-observations.md) | 4 | M | implemented | — | — |
| 51 | [Store-injected mirror read-through coordinator and shared refresh gate port](brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md) | 3 | M | implemented | — | — |
| 52 | [Canonical PostgreSQL mirror store without execution dependencies](brief-52-canonical-postgresql-mirror-store-without-execution-dependencies.md) | 3 | L | todo | — | — |
| 53 | [Qualified native mirror attempt accounting and retry metadata](brief-53-qualified-native-mirror-attempt-accounting-and-retry-metadata.md) | 5 | L | todo | — | — |
| 54 | [Canonical PostgreSQL refresh gate and admitted read-through integration](brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md) | 6 | L | done | 2026-11-07 assay-verifier-app[bot] @ 5142af8c66f4 (on-behalf-of human:ian) (forge-identity) | 2026-11-08 human:reviewer |
| 55 | [Operator provisioning of known read-only refresh profiles](brief-55-operator-provisioning-of-known-read-only-refresh-profiles.md) | 7 | L | implemented | — | — |
| 56 | [Read-only forge serving behind qualified caller authority](brief-56-read-only-forge-serving-behind-qualified-caller-authority.md) | 8 | L | todo | — | — |
| 57 | [Qualified local read-only caller authority and current-state producer](brief-57-qualified-local-read-only-caller-authority-and-current-state-producer.md) | 4 | L | implemented | — | — |
| 58 | [Refresh the forge cache from GitHub and GitLab CI hints](brief-58-refresh-the-forge-cache-from-github-and-gitlab-ci-hints.md) | 9 | M | todo | — | — |
<!-- statusgen:briefs:end -->

## Critical path

```
                                                              ┌─> forge-neutral/10
forge-neutral/01 ─> forge-neutral/02 ─> forge-neutral/07 ─> 08 ┤   (verbs-only round trip)
 (resolver +         (forge-qualified     (Evidence-actor +  │ │
  custody +           roster + review      verifyrun name    │ ├─> forge-neutral/11
  refusal)            corroboration)       who acted)        │ │   (install on a box
                                          (08 = init scaffold +   with no `gh`)
                                           auto-flip corroboration)
                                                             │ └─> forge-neutral/18
                                                             │     (statusgen off `gh`
                                                             │      onto `deskread`)
```

One chain, forking only at the last hop. **10** is the pacing item for the *fleet* claim; **11**
is the pacing item for the *adopter* claim. Neither may be pre-credited from the other: a fleet
that round-trips a brief on GitLab still leaves a GitLab-only adopter unable to install, and an
install that completes proves nothing about whether the verbs then work.

**18 is the third fork, and it is the one that closes the stream's last self-reaching tool.**
Every other fork consumer reaches a forge through a verb; statusgen is a separate Go module
that does not import `deskkit` and still carries its own forge CLI shell-outs, so the
enumerated surface, the refusal-instead-of-fallback rule and the per-forge backend all stop at
its module boundary. 18 closes that by adding to desk-tools exactly the read statusgen needs —
`deskread`, a read-only verb over operations the seam already enumerates, so the frozen surface
is CONSUMED rather than widened — and by making `--lint` offline by default, so the check that
gates every change stops reaching a forge at all unless asked. Re-measured 2026-09-14 on this
repository at `e428134c` (24 streams, 165 briefs): a `--lint` spends 16.7 s of its 23.7 s inside
11 forge-CLI subprocesses, 13.9 s of that fetching every issue ever opened across ten configured
repos to print one advisory line whose inputs are open issues only; with the CLI simply absent
from `PATH` the same run reaches the same verdict in 6.05 s. The remaining 6 s is 254 git
subprocesses over 165 briefs, which is 18's second half: one whole-tree authorship walk (0.03 s,
replacing 144 `git log` plus 62 `git blame` invocations), a memo over the 3,351 brief parses
that today re-read 172 files up to 23 times each, and a batched object read. Forge-neutrality
and speed are the same change here, not two asks: the reads that belong to a forge leave, and
what is left is local.

**33 sits in front of 18's last slice.** 18 consumes the frozen surface and adds no operation,
but its precheck on #2025 found that part of statusgen's remaining forge-CLI sites ask
for reads the surface does not carry: all-state issue lists with close times, an issue's closer
and close/reopen history, a change's own commits, its merge commit, author and fork facts, per-file
patches, and the repository's default branch. The routing on #2025 kept 18's row 3 whole and
put those reads in their own brief under the freeze rule. 33 adds them as four operations plus
result fields, each with both backends, goldens, inventory rows 55–58 and a `deskread` kind as its
consumer, so `33 → 18`. 33 touches no statusgen file and no workflow, and it does not decide which
identity CI reads under (#2253).

**34 sits in front of 18's CI-lane sites.** Most of statusgen's remaining forge-CLI calls run
only inside CI (`--corroborate`, `--auto-flip-model`, the transcribe lanes), under the
workflow's own job token. `deskread` reads only as a minted desk App, and a CI job holds no
desk-role custody for it to resolve, so 18's row 3 cannot reach its expected count (2 until 35 lands) for those sites. The
driver's ruling on #2253 chose an explicit, opt-in `deskread` transport that reads with the
job token, for read-only kinds only.
34 adds it: a `--ci-workflow-token` flag, refused outside CI, refused for a personal or OAuth
token, bound to the job's own repository, built on a default-deny forge that refuses every write
method, and recorded in the envelope's identity. Under the flag in CI, `deskread` activates from
the job's environment roster. Its threat model is accidental or ambient use in an honest CI job:
against a caller who forges the CI environment, only the read-only forge and the closed
`ciTransportKinds` read-kind set hold, and the identity record's repository and run id are
unverified. It is gated human because it relaxes the no-ambient-token rule (ratchet 4 → 5),
and it touches no statusgen file and no workflow, so `34 → 18`. 18 inherits five hand-offs,
each named in 34's `consumers:`: move each CI-lane site onto `deskread --ci-workflow-token` (the three that 35 takes move there);
add each kind those sites need to the closed `ciTransportKinds` set by reviewed diff; edit this
repository's statusgen workflow to hand the job token over in the dedicated variable with the
roster variables, never in a `pull_request_target` or `workflow_run` job; give each scaffolded
adopter job that hands the token to `deskread` a read-only `permissions:` block (the
release-download steps and the `regen` job, which commits the board, keep their scopes); and
route cross-repository reads (which land in `partial`) to custody or could-not-check.

**35 sits behind 18 and 33.** 18 moves no human-ruling resolver; 35 moves both, and the transcribe lanes'
verdict-issue read with them. The first is
the decision-record ruling resolver in `decisionruling.go`, including its `gh auth token`
fallback. Moving its two reads onto `deskread` rewrites the inputs of the ruling-authenticity
control (deleted-comment detection, the comment-to-issue binding, edit detection, the bot check)
and the credential it reads under. The second is `ghCommentResolver` in `transcribescan.go`, the
sign-off check both transcribe lanes' enactment gates read; moving it changes how the comment is
found and where its author type comes from. The verdict-issue read, `ghVerdictIssueResolver` in
`transcribeverdict.go`, feeds both lanes' author, signature and edit checks and takes its author
type from the same source, so it moves with the sign-off read. Either resolver is enough to make the work its own brief,
human-gated, needing an approved design record before dispatch. 35 consumes 33's comment fields
and `issue` kind and the `issue` entry 18 adds to `deskread`'s CI-transport kind set, so
`{18, 33} → 35`. 18's row 3 excludes `decisionruling.go` by path and counts the two lines left in the transcribe
lanes, so its completion Expect is `2`: 18's row 19 pins the one in `transcribescan.go` to
`ghCommentResolver`, and its row 20 the one in `transcribeverdict.go` to `ghVerdictIssueResolver`.
35's row 5 runs the same count with no exclusion and takes it to 0.

The chain is real, not conventional. 08's auto-flip has to recognise a reviewer identity on the
configured forge, which is 07's roster-parity deliverable inside statusgen; 07's actor matching
needs 02's forge-qualified grammar; and 02 has nothing to agree with until 01 has decided which
forge serves a repo. Break any link and the one after it is describing an identity no code path
can resolve.

**Smallest unblocking move:** add a single resolver in `deskkit` that takes a repo and
returns the `Forge` for it, sourced from repo configuration, and route **one** write verb
through it end to end.

**The head is 01, and the reason is measured, not assumed.** The tempting first step is the
identity work — the pilot's loudest failure is D-3, a correctly-verified row reading as
self-attested — and the second most tempting is "give the verbs a `--forge` flag". Both are
dead ends at `deae247`:

- A `--forge` flag is the wrong shape *and* has nothing to bind to. Verified:
  `grep -rn 'GitHubForge{\|GitLabForge{' tools/ --include='*.go' | grep -v _test.go`
  returns nothing, no `New*Forge` constructor exists in `deskkit`, and the interface's only
  production consumer (`cmd/fanoutloop/land.go:70-97`) is reached solely from a test and
  errors with *"no forge wired into the sink"* when it is not. Two complete backends, zero
  callers. Until a verb can **obtain** a Forge, "which forge" is not a question the code can
  be asked.
- Identity work (02) is real but it is downstream: the Evidence-actor lint and `verifyrun`
  must name *the identity that acted through a verb*, and no verb acts through the seam yet.
  Fixing the roster first would leave the roster describing identities no code path
  consults.

01 is genuinely unblocked: both backends are in this repository, the enumerated surface is
frozen and CI-enforced (`.github/workflows/forge-surface-control.yml`), and nothing upstream
gates writing a resolver.

**Pacing items: 10 and 11.** Nothing may claim the fleet runs on GitLab until one brief
round-trips `todo → done` with every forge write performed by a desk verb and **zero**
hand-built API calls — the exact property the 2026-09-02 pilot could not have
(`pilot-report.md` §2), and the only check that distinguishes "the verbs support GitLab" from
"GitLab support was described". And nothing may claim the *tooling* is useful on GitLab until
the install completes on a box with no `gh` on `PATH` (11), since today the very first
primitive is `gh release download`.

**What the ratchet reads at each step** (the value is `const allowedInvocationCeiling` in
`tools/desk/internal/forgeban/allowlist.go`; each step is a set of permit rows whose `reason:`
names its own exit condition — read the reasons, not a wave count):

- **24** at `deae247` — the starting census.
- **17** after 03 — `deskreply`'s one helper and `deskflip`'s six rows came off with the write
  wiring (both already minted an App token, so their identity question was already answered).
- **16** after 04 — 04 is a PARTIAL step: it added the Evidence read/write ops
  (`WriteFile`/`ReadFile`) and re-homed `deskevidence`'s mint onto the resolver, but retired
  NO permit row, because `deskpr`/`deskfile`/`deskclose` still ship a documented ambient-
  identity fallback; migrating them is the follow-on `04b`, not 04.
- **13** after 06 — `issueboard`'s `ghRun` and `scanloop`'s two gh sites (`lane.go`'s
  coalesced title/body refresh, now the sanctioned `deskpr edit` verb; `trust.go`'s probe, now
  the seam) came off. `deskboard`'s row is NARROWED, not removed: its two hand-authored GraphQL
  reads moved to typed ops, its five peripheral read categories stay behind that one row, whose
  exit is the deskboard non-board-reads follow-up brief. 06 also removed the now-stale
  `scanloop lane.go::RealExec` unresolved-argv LEDGER row (its argv[0] resolves at compile time
  now).
- **10** once `04b` retires `deskpr`/`deskfile`/`deskclose` (their ambient-fallback flags gone).
- **9** once the deskboard non-board-reads follow-up puts the five peripheral read categories on
  the interface and retires deskboard's narrowed row.

The **rows that remain after 06 are declared out of scope and named** by their own `reason:`,
not left implicit: `deskadvisory`, `deskdigest`, `deskdisposition`, `deskmerge` (identity — each
runs under an ambient credential by documented design, so migrating them is a custody decision
this stream does not take), `deskroster` ×2, `deskpushguard`, `repohardenguard`, `deskdispatch`
(no-op — branch→PR resolution, ruleset and App-permission reads, and the label-timeline read
have no enumerated `Forge` method and no settled GitLab mapping), plus `deskpr`/`deskfile`/
`deskclose` (04b) and `deskboard` (the non-board-reads follow-up). The `askassay/probe.go::
execRead` unresolved-argv row remains in the LEDGER, not the permit list. Each is a follow-up
brief, not a silent remainder.

**Related open work, not on this path.** `#274` (the `go-gh` call-site migration for
`deskpr`/`deskfile`/`deskclose`) overlaps brief 04's GitHub half: 04 subsumes it for those
verbs by routing them through the resolver, and cites it. `#349` (statusgen's GitHub-only
scaffold and silently-degraded claim decay) is brief 08. `#346` (provisioner defects) and
`#348` (adopter doc) are `forge-gitlab`'s and are not re-opened here.

### Second path — the reviewer write boundary (briefs 20–25, 28–32, #1267)

Spec: [`reviewer-write-boundary.md`](reviewer-write-boundary.md) — **Status: draft**. Its design
questions were all ruled by the driver on 2026-09-17 (spec §10); approval of the spec is still the
driver's own act. No brief on this path other than 20 starts until it is approved; every
implementing brief's Verify row 1 checks that. Briefs 26 and 27 were withdrawn with the
forge-ref claim store; the numbering gap is kept.

```
spec approved ─> 20 ─> 21 ─┬─> 22 ───────────────┐
 (human)      (measure) (seam + │  (readers on the    │
                        resolver)│   seam — BEFORE any ├─> 28 ─> 29 ─> 30 ──────────────┬─> 32
                                │   writer switches)  │ (scaffold (docs) (release N:      │  (release N+1: delete
                                ├─> 23 ─> 24 ─────────┘  defaults)       ship, prove on  │   the forge store —
                                │  (file   (served                        a live cell;   │   its own human gate)
                                │  store)   store)                        THEN the       │
                                └─> 25 (store-aware duties) ────────────> operator       └─> 31
                                                                          narrows the       (audit the
                                                                          grant — human)     other roles)
```

One-line path: `20 → 21 → 23 → 24 → 28 → 29 → 30 → 32`, with 22 and 25 joining before 28, 29
and 30. 31 forks off 30 beside 32 and is not on the path to the deletion.

**30 and 32 are two briefs by ruling (2026-09-17).** 30 is the release-N cutover only: the
release ships, the narrowed reviewer is proven on a live cell pinned to it, and then the
operator narrows the grant. 32 is the release-N+1 deletion of the forge store — `gate: human`,
depending on 30, with its own Verify table — so the half that cannot be half-done is signed
off after a release of evidence, and one brief stays one pull request. 32 is the pacing item
for "no reviewer holds repository write on any forge": until it lands, a cell that has not
switched still resolves to the forge store.

**31 waits on 30, not on 32.** The ruling sequences the other roles' audit "once it is live",
and the reviewer change is live at the release-N cutover. Holding the audit for the deletion
would cost a release and change nothing it measures except one window-only write, which 31
records as removed by 32.

**The head is 20, and the reason is checked, not assumed.** The tempting first step is 25 —
make the duty list role-keyed so the reviewer can drop repository write. It is a dead end on
its own: at `c67cc371` the review dispatch takes its claim as the `reviewer` role by writing a
forge ref (`tools/desk/cmd/deskdispatch/dispatch.go:872-918`), so a reviewer that boots
without repository write fails at its first dispatch. The second tempting step is 23 — add a
file store. Also a dead end alone: the supervisor, the verdict stamp and the fan-out release
read claims straight off the forge (`tools/desk/cmd/desksupervise/live.go:35`,
`tools/desk/cmd/deskpost/claimliveness.go:41-61`, `tools/desk/cmd/fanoutloop/land.go:81-154`),
so with claims elsewhere they would report every held slot free — which is why 22 is an edge
into 28 and 30, not a suggestion. 21 is genuinely unblocked in code — the store interface
already exists behind the claim tool (`tools/desk/cmd/deskclaim-ref/claim.go:97-119`) — but it
rests on two inventories and on what the file store can know about where it runs, which is 20.

**Smallest unblocking move:** approve the spec, then run 20.

**Two things on this path are not briefs.** Narrowing the reviewer's grant on a real
installation is a human, admin-side act, performed during the release-N window after 30's
proof and after that cell has switched store; no tool performs or prompts it, and it is a
step of no brief — 32 does not wait on it. And cutting
releases N and N+1 is the existing human-gated release process.

**31 is a placeholder head for a follow-on wave**, by ruling: every other role is audited and
narrowed after the reviewer change is live. The per-role duties briefs are authored from 31's
findings and do not exist yet.

## Dependency waves

- **Wave 1** — `forge-neutral/01`. The resolver, the per-forge custody binding, and the
  refusal contract. Everything else depends on it.
- **Wave 1 (beside 01)** — `forge-neutral/33` (the `Forge` reads statusgen's remaining sites
  need; depends on nothing, since the seam it extends already exists on `main`).
- **Wave 1 (beside 01)** — `forge-neutral/34` (the CI workflow-token transport in `deskread`;
  depends on nothing, since the read verb and the seam it builds on already exist on `main`).
  18 depends on 08, 33 and 34 and stays in wave 5.
- **Wave 1 (beside 01)** — `forge-neutral/36` (the importable fact-reader module and its first
  shared read, human-gated; depends on nothing and unblocks nothing — its library-first
  premise was ruled on #2395 for offline and frozen inputs only, `DR-forge-neutral-36`, since
  superseded by `DR-forge-library`, and it keeps its own human gate; no other brief waits on it).
- **Wave 2** — `forge-neutral/02`, `03`, `04`, `05` (all depend only on 01, all
  parallelizable): identity, the two write-verb wiring briefs, and the claim layer.
- **Wave 3** — `forge-neutral/06` (reads; depends on 01 + 03 for the established wiring
  shape), `forge-neutral/07` (statusgen's acting identity; depends on 01 + 02),
  `forge-neutral/09` (substrate; depends on 01 + 02).
- **Wave 4** — `forge-neutral/08` (statusgen's CI scaffold and auto-flip; depends on 01, 02
  and 07, whose roster parity inside statusgen it consumes).
- **Wave 5** — `forge-neutral/10` (conformance round trip; depends on 03, 04, 05, 06, 07, 08,
  09), `forge-neutral/11` (install without `gh`; depends on 01, 02, 08), and
  `forge-neutral/18` (statusgen off `gh`; depends on 08, whose forge-aware read path it
  re-homes onto the desk-tools read verb). 18 sits in wave 5 rather than 4 by the tree's own
  derivation rule — a brief's `depends:` must point to strictly-earlier waves
  (`statusgen/brieffile.go:1492-1522`), and 08 is wave 4.
- **Wave 6** — `forge-neutral/35` (both human-ruling resolvers and the verdict-issue read onto the read verb, human-gated; its
  `depends:` names `forge-neutral/18` and `forge-neutral/33`).

One-line path: `01 → 02 → 07 → 08 → {10, 11, 18}`, with `{33, 34} → 18` and `{18, 33} → 35`;
`36` stands alone.

**Reviewer write boundary (briefs 20–25, 28–32)** — waves are derived from `depends:` like
every other brief here, so they interleave with the numbers above rather than restarting:

- **Wave 1** — `forge-neutral/20` (measurements; may run while the spec is draft).
- **Wave 2** — `forge-neutral/21` (store seam + resolver).
- **Wave 3** — `forge-neutral/22` (readers onto the seam), `23` (file store + guards), `25`
  (store-aware duties); all depend only on 21, all parallelizable.
- **Wave 4** — `forge-neutral/24` (served store; depends on 23).
- **Wave 5** — `forge-neutral/28` (scaffold defaults; depends on 22, 23, 24).
- **Wave 6** — `forge-neutral/29` (docs + store-neutral skills; depends on 25, 28).
- **Wave 7** — `forge-neutral/30` (the release-N cutover: ship, prove on a live cell, then the
  operator narrows the grant; depends on 22, 23, 24, 25, 29).
- **Wave 8** — `forge-neutral/32` (the release-N+1 deletion of the forge store; human-gated;
  depends on 30) and `forge-neutral/31` (the other roles' write audit; depends on 30, not on
  32). Parallelizable: 31 changes documents only.

One-line path: `20 → 21 → 23 → 24 → 28 → 29 → 30 → 32`, with 31 beside 32.

**Forge mirror (non-CI R6, briefs 37–38)**: waves are derived from `depends:` on graph-execution
briefs, so the numbers interleave with those above:

- **Wave 7** — `forge-neutral/37` (scoped mirror, persisted freshness and coverage, conditional
  refresh, polling repair; human-gated; depends on graph-execution/28, /29 and /19, and on the
  implemented forge-neutral/33 and /36 and the verified desktools-v2/09 it builds on).
- **Wave 8** — `forge-neutral/38` (authenticated event adapter, feedback observations and durable
  reevaluation demand; human-gated; depends on 37 and on graph-execution/28, /29, /19 and /04).

One-line path: `{graph-execution/28 → 29, graph-execution/19} → 37 → 38`, toward R7 once R7 has
briefs.

## Shared conventions the briefs inherit

- **Refusal, never fallback.** Every forge-touching path that cannot be served on the
  configured forge returns a `deskkit.Unverifiable` could-not-check naming the gap — the
  shape `GitLabForge.DeleteRef` already uses
  (`tools/desk/internal/deskkit/forge_gitlab.go:1233-1238`). Silently doing the GitHub thing,
  or dropping to a raw request, is the failure this stream exists to remove.
- **The surface stays closed.** No brief adds a generic/passthrough method or a new
  `gh`/`glab` shell-out; `forge-surface-control.yml`'s three controls must stay green, and a
  brief that needs a new operation adds it to the frozen inventory with its consuming verb.
- **Negative-path rows are mandatory.** Every guard gets a Verify row that proves it fires,
  not only one that proves the happy path completes.
- **No hand-built API call is evidence.** A pilot or Verify row satisfied by `curl` proves
  the forge works, not that the verbs do — which is precisely the gap
  [`pilot-report.md` §2](../forge-gitlab/pilot-report.md) records.

## Library-first work — 2026-10-08

Ruled on #2395 for offline and frozen inputs only (`DR-forge-neutral-36`): `forge-neutral/36`
(human-gated) extracts the first SDK read slice. The ruling makes it eligible for pick-up and is
not its sign-off. It blocks nothing. /18 keeps its dependencies and its `deskread` transport for
every online read, and /35 retains its control-specific human gate. Final no-forge-CLI
enforcement in desktools-v2/08 waits for both /18 and /35.
See [the component contract](../../library-first.md). Existing completed history is unchanged.

**Superseded 2026-10-25 (`DR-forge-library`).** The driver's later ruling on #2395 replaces the
offline-and-frozen limit: one shared forge library for reads and writes, built by
desktools-v2/75, which statusgen links for its forge calls (desktools-v2/77), with the credential
held privately by the library. For this stream: /18 and /35 still move statusgen's reads onto its
injected reader seam, and still add no credential of statusgen's own; their transport-specific
checks (/18 rows 21 to 23) are restated so they hold for either transport, and desktools-v2/77
swaps the seam from `deskread` to the library after both land. /36's delivered module and
Evidence stand.

## Non-CI coordination applicability — 2026-10-13

The ratified non-CI target (medici-finance/assay#2500, revision 23f655f5d) puts runtime
coordination for the non-CI runtime in the cell's PostgreSQL database, owned by
graph-execution/19 with operator incarnation in graph-execution/16 (package R2 in the
[amendment manifest](../../proposals/non-ci-architecture/20-amendment-manifest.md), lines 49 and
101–102). This note dispositions this stream's claim store against that record. **It is an
applicability note only.** No brief here is retired, reprioritised or re-gated, and no Task,
Verify or Evidence text changes.

- **Supported legacy path.** forge-neutral/22–32 (claim readers on the seam, the file and
  served claim stores, their guards, scaffold defaults, docs, cutover and the release-N+1
  deletion) stay the supported claim path for the existing desk tools, building on the
  implemented seam (/20, /21). Urgent claim fixes continue to land here.
- **Not the coordination owner.** This claim store is not the non-CI runtime's lease or
  attempt authority. No `workflow/` or `loopadmin/` code binds to it as lease authority; the
  coordination record lives in graph-execution/19's store.
- **/32 keeps its gate.** Its human gate and scope are unchanged.
- **Retirement is decided later.** Whether this path is retired, migrated or adapted is decided
  in R8 against the installed-consumer inventory, the release and pin migration and the recovery
  window ([delivery sequence](../../proposals/non-ci-architecture/16-delivery-sequence.md),
  lines 98–104). Until then a command break fails clearly and never falls back silently to a
  different state store.

## Forge mirror (non-CI R6) — 2026-10-13

The maintainer ratified the whole non-CI target on medici-finance/assay#2500 (23f655f5d). The
step-3 manifest (`docs/proposals/non-ci-architecture/20-amendment-manifest.md`, landed in
medici-finance/assay#2739) gives R6, the forge mirror and shared observations, to this stream as
new briefs. `forge-neutral/37` and `forge-neutral/38` are those briefs. Approval activates nothing;
activation stays gated per `docs/proposals/non-ci-architecture/16-delivery-sequence.md`.

- **R1 and R2 edges.** Both depend on graph-execution/28 and /29 (R1) and on graph-execution/19,
  the store the R2 follow-up amends to PostgreSQL coordination. 38 also depends on
  graph-execution/04 for the intent and outbox handoff R2 amends. Neither brief builds a store,
  a demand table or an outbox of its own. Each stops with NEEDS_CONTEXT if the R2 amendment it
  needs has not landed.
- **forge-neutral/18 is not rebound.** /18 stays in progress with its Task, Verify, sites,
  dependencies and `deskread` transport unchanged. Each new brief states this in a dated note
  and pins it with a Verify row that keeps statusgen off every `forgeread` subpackage.
- **Toward R7.** R7 has no owner yet, so 37 and 38 name no R7 brief in `unblocks:` (the lint
  refuses an edge to a brief that does not exist). Each carries a dated note naming what R7
  consumes. When R7's briefs are authored, their `depends:` add the inverse edge here.
- **Frozen surface.** 37 adds exactly two read operations to the frozen inventory on both
  backends. Their consuming call site is the mirror source composition, not a verb, and 37's
  human review covers that. 38 adds no operation.

## Write-through forge service and source queries — 2026-10-14

Extend the existing R6 mirror/event owners with the bounded Scion-inspired architecture
amendment in the accompanying architecture PR. It supplies caller/executor authentication,
write-through receipts, exact-SHA queries, immutable reuse and incremental query indexes.
The query database stays view-only to consumers; provider-confirmed effects update it through
the existing effect ledger. GitHub/GitLab remain authoritative, and no role gains another's
credential or approval authority. Private cached content, existence and counts require current
permission plus the exact source admission. Approval/implementation activates nothing.

The existing R6 draft is merged with main's landed R2 amendments in this authoring branch;
37 is wave 7 and 38 is wave 8. Reciprocal edges are unioned without changing historical Task,
Verify, Evidence, human retention decisions or dated source accounts. This resolves the prior
merge-order prerequisite; it does not certify any R1/R2 implementation or deployed runtime.

| Brief | Bounded delivery | Current implementation state |
|---|---|---|
| 39 | Typed service contract and credential-free client surface | Authored; no service implementation |
| 40 | Authenticated serving and isolated role executor | Authored; needs current incarnation/ownership contract |
| 41 | Confirmed write receipts, mirror transaction and observation-token reads | Authored; depends on qualified mirror/store/effect implementations |
| 42 | Exact-SHA FileAt/Diff/MergeBase and immutable result reuse | Authored; existing Git readers are reuse input |
| 43 | Incremental derived indexes with input/access/time invalidation | Authored; domain evaluators unchanged |
| 44 | Shared Git-object/fetch reuse experiment and go/no-go report | Authored; no production daemon authorized |
| 45 | Served fault/recovery/cutover qualification | Authored; actual R3/R4 proofs required before write activation |

**Critical path:** R1 contracts/regression and R2 store -> 37 mirror -> 41 write-through -> 45.
Parallel authority path: graph-execution/16 -> 40 -> 41; source path: 39 -> 40 -> 42 ->
43/44 -> 45. Event 38 also feeds 45. Contract 39 is the independently useful first delivery;
a source-query fixture needs no live forge, cell deployment or newly provisioned credential.
The real managed-service blockers are qualified R1/R2 and R3/R4 custody, not a shared-cache
performance experiment. The trial may complete with a no-go result.

**Waves:** 39 at 3; 57 at 4; 37 and 55 at 7; 38 and 56 at 8; 40 at 9; 41 and 42 at 10; 43 and 44 at 11; 45 at 12. These numbers
follow current cross-stream dependencies; workers refresh them at dispatch. No new capacity
allocation is requested here, and in-progress forge-neutral/18 remains unchanged. The new
local surface is a narrow R6/R4 capability; full remote OIDC ingress/cockpit remains R7.

**Rollout:** qualify contracts and synthetic boundaries; shadow authorized reads; qualify
real local SQL/executor/recovery; inventory old publishers; accept read and write release
separately; perform one operator-controlled repository cutover. No direct/raw fallback on
service failure, no SQL UPDATE publication path and no inferred permission from cache warmth.

### Verification packaging correction — 2026-10-14

The mirror/event source checker and compiler fixtures now live in
`tools/forge-import-check/`, outside the shipped desk tree. Their exact Verify commands
are updated (brief versions 2); the source-only harness still compiles and runs every
selected literal/escaped import case. The desk bridge reads this neutral helper path,
and its CI registry declares the whole stream-root input without publishing a withheld
stream name. Disclosure/secret guards retain their rules and negative controls. These
command-path corrections supersede the earlier unchanged-Verify statement for these two
rows only; existing human decisions and historical Evidence remain intact.

## Workflow-efficiency contract amendment — 17 October 2026

The approved workflow-efficiency spec adds review/issue consumer acceptance to /37–45. /39 maps the qualified desk-tools/39 contract through a legal public API; /45 requires desk-tools/43–44 caller/cost qualification. Direct-reader /38–44 in desk-tools do not depend on this service path. See the [delivery map](../../desk-workflow-efficiency-change-map.md#authored-delivery-routing). Existing Evidence and activation gates remain unchanged.

## Performance reuse — 2026-10-16

The immediate local lane remains desktools-v2/58–62 plus statusgen/26. This stream keeps
the shared online ownership: /37 refresh coalescing and coverage, /38 event hints, /40
isolated role executors, /43 incremental recomputation, /44 Git reuse trial and /45
served qualification. /40 now explicitly consumes /58–59's internal provider; /45 consumes
/62's matched workload. Their existing later waves and activation gates remain. No
local credential/startup fix is made dependent on the service or PostgreSQL.

## Query/cache performance observations — 19 October 2026

The [perf-v3 boundary contract](../../performance-attribution-spec.md#querycache-service-and-passthrough-boundaries)
uses /37–45's existing service owners. /39 defines typed client diagnostic context, /37–38
refresh/poll/event origins, /40–41 service/executor/passthrough, /42–43 query/cache outcomes
and /45 the served 50-query/three-page/coalescing/report flow. Client, handler and provider
measurements stay separately named; shared upstream cost is observed once and missing
instrumentation is a gap. These remain planned todo packages at inspected main 2e02111ed,
not claims of deployment. Reuse /63–65's local contract/adapters without creating a new
measurement service or making local v3 depend on the future forge service.

## Read-only mirror acceleration — 3 November 2026

The source at `7c62923293d0b640ec90afbf318cae2497908f28` contains the admitted read adapters
and shared reader API, but no mirror package or workflow store. Source inspection, not the stale
completion labels, establishes that the small kernel and provider-reader contributions can start.
The PostgreSQL adapter, its transaction proof and the permission-loss retention decision remain the
head of the assembled mirror's critical path.

The early path is `36's shipped admitted-read capability → 46 kernel + 47 provider readers → 37
joined persistent mirror → existing service/consumer qualification`. Briefs 46 and 47 are wave 2
and can run independently; 37 retains its existing wave and dependencies and additionally consumes
both. No generated lifecycle row is hand-maintained.

The contribution/acceptance map is in 37's dated amendment. Existing criteria, risks, human
decisions, completed Evidence and later rollout gates remain. The early supported outcome is a
source-bound offline consumer, not a deployed service or a fleet-saving claim. Read-only serving
will reuse the approved shared forge library direction; the write-through service does not become
a prerequisite for these two pure/read-adapter contributions.

### Persistence and cutover continuation — 3 November 2026

Fresh main `678d7ea5` includes the kernel and incremental-reader deliveries and their
verification-contract follow-up. It has no workflow store or populated mirror service.
The next independent contribution is
[48 — native response bounds](brief-48-bound-native-mirror-response-allocation-before-decoding.md).

| Delivery | Stage | Source state at this read | Unblocks |
|---|---|---|---|
| graph-execution/16 ownership and budgets | A | Passive preparation exists; runtime algorithms and boundary evidence owed | graph-execution/19 |
| forge-neutral/48 native mirror response bound | A | Authored; implementation and independent acceptance owed | One native transport prerequisite of /37 |
| graph-execution/19 PostgreSQL coordination | B | No workflow module; all declared prerequisites still apply, including /03 | Durable adapter for /37 |
| forge-neutral/37 joined persistent mirror | C | Held on store and human gate; consumes /46, /47 and /48 | Existing service and consumer qualification briefs |
| Consumer cutover and service fault qualification | D | Existing /38–45 and shared-library /75,/77 retain their own scope and gates | Measurable reduction in repeated forge reads |

Critical path: `graph-execution/16 → graph-execution/19 → forge-neutral/37 → scoped consumer qualification`.
Stage A contributions can proceed independently; B requires its whole dependency graph,
C requires B plus /48 and the retention gate. D follows each consumer's actual prerequisites;
some related source-query work is independent of the joined mirror.
Do not substitute another database or one poller per tool to make this path appear shorter.
The requested purge-to-tombstones direction has a canonical human decision record at
medici-finance/assay#5380; this bot-authored direction is not human ratification or activation.
All 23 existing /37 Class/Command pairs remain unchanged.

### Claim-decay stored-login contribution — 3 November 2026

[49](brief-49-retire-claim-decay-stored-github-login-fallback.md) extracts only the
claim-decay credential selector's CLI lookup and stored-login fallback from /18.
The unchanged forge-ban instrument at main 678d7ea5 counts statusgen class a at 31
and all statusgen sites at 39; after this contribution its counts are 30 and 38.
That instrument counts the subprocess; the parent quoted-gh-line census separately
loses two lines (one executable lookup and one possible subprocess). This retires
neither every remaining forge read nor the parent contribution.
Explicit token inputs and host separation remain until /77's migration. /18 remains
partial and retains every original acceptance row and remaining read/CI obligation.

## Read-only PostgreSQL persistence split — 3 November 2026

The durable read critical path is canonical PostgreSQL foundation graph-execution/36 →
[mirror Store52](brief-52-canonical-postgresql-mirror-store-without-execution-dependencies.md)
→ [canonical shared Gate /54](brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md)
and its admitted source/coordinator SQL join. Full /37 consumes those owners at trusted
deskkit composition and retains its independent persisted acceptance. Source mapping
and store-injected coordinator fixtures proceed independently. No edge
on this bounded path waits for execution claims, admission, effects or outbox delivery.
Full /19 and /37 acceptance, retention, authenticated serving and activation remain owed.
The smallest unblocking move is the actual /36 migration and container harness, never a
second database. Generated lifecycle cells carry no hand-authored delivery claim.

### Read-only observation mapper contribution — 3 November 2026

Fresh main `863c43db` contains the kernel, admitted readers and native response bound.
[50](brief-50-join-admitted-incremental-reads-to-mirror-observations.md) joins those
existing ports with conservative field presence and coverage, using synthetic native
transports and the reference Store. Its wave is 4 (`46 + 47 + 48 → 50`); no SQL,
execution or serving dependency is needed to prepare this source adapter. The
PostgreSQL foundation and shared read-through coordination remain separate work.
The smallest unblock is the typed mapper and its presence semantics: source inspection
found no mirror.Source implementation, and Observation lacks the readers' BodyKnown.
This contribution retains /37's full 23-row acceptance, including persisted row 23,
and every existing retention, independent verification and activation gate.

### Read-through coordinator contribution — 3 November 2026

[51](brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md)
authors a store-injected coordinator over the existing mirror kernel and admitted source
ports. It separates offline fake-gate/reference-store qualification from the later
canonical R2 PostgreSQL gate/store integration. The shared gate owns refresh acquisition,
completion and failure eligibility; callers never install their own fallback poller.
This contribution does not deliver full /37, its persisted row 23, retention selection,
remote custody, reader cutover or activation. Its typed offline start prerequisite is the existing kernel (`46 → 51`, wave3).
Mapper50 is a compatible Source implementation for later real-source integration,
not a prerequisite for synthetic coordinator fixtures. Real R2 gate/store and joined
mapper qualification remain later acceptance requirements. Existing lifecycle and
acceptance cells are unchanged.

## Durable read-through continuation — 3 November 2026

Fresh main214b4c830 has no canonical workflow implementation. Tested feature source now
exists for foundation36, Store52, mapper50 and coordinator51; feature availability is not
mainline delivery, independent acceptance or activation. The true remaining API head is
[53](brief-53-qualified-native-mirror-attempt-accounting-and-retry-metadata.md): safe native
attempt grants/receipts and retry knowledge, including a lower pre-request authority seam.
[54](brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md)
then implements that authority and the shared Gate in the single R2 database and joins
actual admitted source, coordinator and Store with synthetic transports. No new join-only
brief, provider walker, local quota owner or execution prerequisite is introduced.

| Read-only wave | Work | Pickup condition | Evidence boundary |
|---|---|---|---|
| 5 | 53 native attempt/retry metadata | Genuine published50 and repaired51 APIs; no invented working-tree port | Actual native leaf and typed flow; stateful test authority only |
| 6 | 54 canonical SQL Gate and joined fixture | Actual53 plus52 and repaired51, using36's same ledger/harness | Real PostgreSQL generations/budgets/atomic completion and synthetic native requests |
| Parent | Full37 acceptance and existing service/cutover path | Its complete dependency/risk graph plus the explicit54 precursor ordering | Retention, remaining joined row23 conditions, authenticated serving and activation remain owed |

Critical path for this bounded implementation is `50 + repaired51 → 53`, then
`36 → 52` together with `53 + repaired51 → 54`. Authoring54 can run while53 is built;
SQL implementation may consume53's actual tested immutable port/propagation source while native work continues; final joined delivery consumes completed qualified53. Typed waves/reciprocal edges are generated
from those dependencies. A mixed stronger-query miss keeps51's single base fill and
separate Requirements-qualified backoff; SQL design must consume its actual repaired API.
Absent/unreadable/unknown shared usage or retry metadata holds. No default allowance is
created on restart, and no source-response total can retroactively bound HTTP work.
All original23 full37 and13 fullGE19 Verify Class/Command pairs and gates remain intact.

## Shared-cache read-through — 3 November 2026

Cold or insufficient admitted queries fill inside the shared read owner; clients need no
provider fallback. Equivalent misses and failures coalesce. Bounded failure-cache cooldown
returns explicit unavailable or permitted stale coverage, then one eligible retry can
recover. The [architecture contract](../../proposals/non-ci-architecture/22-forge-service-and-source-queries.md)
and /37, /39, /40, /42, /43 and /45 carry the source, client, authorization and served-fault
acceptance. Every prior Class/Command pair remains; no persistent service or activation is
claimed by this requirements amendment.

### Authoring review reconciliation — 4 November 2026

Current main includes the read-through requirements amendment and the generated49
implementation witness. The current51,53 and54 contract texts are adopted from their
qualified feature revisions; adoption does not place runtime code or acceptance on main.
The explicit `54 → 37` dependency now orders the full parent behind the bounded source,
coordinator, Store and Gate contributions, preserving every other parent prerequisite.
Later full37 integration consumes those owners rather than dispatching a second mapper
or SQL Gate concurrently.

The ordinary PostgreSQL-less desk shards may report only an explicitly unqualified
outer joined-test skip when no DSN is supplied. Qualifying54 evidence remains in the
declared PostgreSQL workflow: nonempty explicit DSN, strict canonical fixture and exact
named joined-test PASS are required. Missing, malformed, unreachable or skipped qualifying
fixtures fail; this does not relax foundation/Store qualification.

## Read-only profile and serving continuation — 4 November 2026

The durable read owner deliberately has no production initializer. [55](brief-55-operator-provisioning-of-known-read-only-refresh-profiles.md)
extends that same R2 owner with explicit known operator inputs and actual SQL role separation.
It does not wait for a caller issuer or a write executor. [56](brief-56-read-only-forge-serving-behind-qualified-caller-authority.md)
then consumes the actual39 wire/client and qualified shared read owner for mirror-query only.
Its actual authentication/current-authority producer and custody profile are still missing;
that is a real production pickup blocker, not a port that authoring may assume exists.
Offline handler/fixture preparation is unqualified and supplies no authenticated-serving credit.

| Read-only wave | Work | Actual prerequisite | Remaining boundary |
|---|---|---|---|
| 4 | 57 local caller/current-state producer | Qualified39 and actual supported claims/custody/current-state source | Concrete producer/profile qualification required; no inferred issuer or entitlement |
| 7 | 55 operator known-profile/accounting provisioning | Qualified54 and the same migration/codec/fixture owner | No production GRANT, credential or policy value selected |
| 8 | 56 bounded mirror-query handler | Qualified39+55 and an actual independently qualified R3 producer/profile | Missing producer holds; no issuer, TTL or authentication inferred |
| 9 | Full40 consumes56 | Every original custody/executor prerequisite remains | Full parent Tasks, seven Verify rows and gates remain owed |

The bounded path is `36 → 52`, `50 + 51 → 53`, then `52 + 53 + 51 → 54 → 55`.
Read serving additionally requires `39 → 57`, then `57 + 55 → 56`;
full40 consumes56 afterward. Neither55 nor56 depends on the full write/execution delivery.
No selected issuer, implementation or approval is fabricated to make this graph ready.
Source50 lacks facts needed by existing desk-read/review projections and complete review
coverage, so these units do not qualify full45 tool cutover, retention purge or full37 acceptance.


### Earlier local authority producer

[57](brief-57-qualified-local-read-only-caller-authority-and-current-state-producer.md) owns the missing canonical R3 local producer/current-state/custody qualification. Its actual source/profile precedes56; full40 consumes56 afterward, so no producer is hidden behind the downstream executor.55 remains independently implementable. Retained21 external caller requirements,22's local launcher capability and R7 remote login have distinct scope;57 must demonstrate concrete local compatibility and custody rather than invent a crypto/issuer/TTL choice. Missing producer/profile remains NEEDS_CONTEXT and unqualified, with no premature acceptance fork.

### CI wake-ups after the cache pilot

The wave 9 [CI hint follow-on](brief-58-refresh-the-forge-cache-from-github-and-gitlab-ci-hints.md)
starts after the [read-only serving path](brief-56-read-only-forge-serving-behind-qualified-caller-authority.md)
has a working pilot and the [shared hint intake](brief-38-forge-event-adapter-feedback-observations-and-durable-reevaluation-demand.md)
is available. The pilot is the first check: its served-flow row requires the real client, handler,
admitted source and PostgreSQL store. A warm-up fixture alone gives no evidence of that path.
GitHub Actions and GitLab CI will then be able to request a refresh before the review desk wakes.
The broker uses an outbound stream. Read-through and inventory repair cover missed signals.
