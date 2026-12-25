---
brief: assay:assay:forge-neutral:34
title: deskread CI workflow-token transport — an explicit, CI-only, read-only opt-in beside the App custody default
why: >-
  statusgen's CI-only modes (the pull-request corroboration job, the model auto-flip job, and
  the transcribe lanes an adopter runs) read the forge under the workflow's own job token today,
  through `gh`. forge-neutral/18 and forge-neutral/35 have to move every one of those reads onto `deskread`, but
  `deskread` only ever authenticates as a minted desk App role, and the CI jobs hold no desk
  role custody that `deskread` can resolve. So 18 cannot finish without either giving every CI
  job an App credential for a read role or giving `deskread` a narrow way to read under the token
  the job already holds. The driver's ruling on #2253 chose the second. This brief adds that way
  and fences it: opt-in per call, refused outside CI, refused for anything that writes, bound to
  the job's own repository, and recorded in the output, so the desk's no-ambient-token rule keeps
  holding everywhere else.
wave: 1
depends: []
unblocks: ["forge-neutral/18"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
design: DR-forge-neutral-34
gate-why: >-
  This brief relaxes a security posture on purpose. Today `deskread` refuses to read under any
  credential it did not mint for a named desk App, and that refusal is what keeps a read verb
  from silently running as whatever token happens to sit in its environment. The brief adds one
  exception: under an explicit flag, inside a CI job, for read-only kinds, against the job's own
  repository, `deskread` reads with the workflow's job token handed to it in a dedicated
  variable. That token is a credential (sensitive-data: yes). The human confirms five things.
  (1) The opt-in is explicit and never a fallback: no flag means the App custody path runs
  exactly as today, and a flag with no token is refused, not degraded. (2) The threat model is
  accidental or ambient use in an honest CI job, not a local caller who deliberately forges the
  CI environment. Against such a forger only the read-only forge and the closed
  `ciTransportKinds` read-kind set hold: the CI check, the repository binding, the run id and
  the environment roster all come from the same forgeable environment, the token-shape check proves only "not a personal or OAuth token" and passes every
  App installation token, and the job's read-only `permissions:` block binds only a genuine job
  token, and only in this repository's two statusgen jobs. The residual (reads, through
  `deskread`, under an installation token the forger already holds) is acceptable. (3) The
  identity record (transport, repository and run id in the envelope, never the token) tells which
  transport an honest CI read took; its repository and run id are unverified claims copied from
  the environment. (4) Under the flag inside CI, `deskread` loads its roster from the job's
  environment instead of the config-home file, so it can activate in a CI job with no config
  home. (5) The ambient-token ratchet rises from 4 to 5 permits against its stated target of 0.
decision-trigger: creation
decision-issue: 2315
issues: [2315]
schema: brief-v2
version: 6
outcome: none
id: a6651bd7-de82-48d4-b80e-38c7d6663222
authored: 2026-10-06 by forge-neutral authoring session (the #2253 ruling); revised 2026-10-06 for the correctness and security reviews of #2314
sources:
  - "medici-finance/assay#2475: definition revision 5 repairs the historical comparisons in rows 14 and 16 and aligns the source inventory with medici-finance/assay#2377; author validation does not replace fresh independent verification"
  - "#2253 comment 6013956713: the question this brief answers. statusgen's CI-only modes (`--corroborate`, `--auto-flip-model`, the transcribe lanes) read under the workflow's job token, `deskread` reads only under a minted App role, so moving those reads onto `deskread` needs a decision about which credential CI reads under"
  - "#2253 comment 6014345604: the driver's ruling on #2253, option (a). `deskread` gains an explicit, opt-in transport that authenticates with the CI workflow token, for read-only kinds only, so the CI-only modes can move their `gh` reads onto it. The ruling asks for this as its own gated brief"
  - "#2315: the decision issue that puts this brief's exact shape to the human"
  - "docs/streams/forge-neutral/brief-18-statusgen-off-gh-one-read-verb.md: Verify row 3 (forge-CLI launch sites in non-test statusgen: 2 until forge-neutral/35 lands, then 0), which the CI-lane sites cannot meet without this transport, and row 15 (`TestForgeSurfaceUnchangedByDeskread`), which this brief must keep green because it adds no `Forge` operation"
  - "#2313 (merged, forge-neutral/33): the `Forge` reads and `deskread` kinds statusgen's remaining sites need. Its scope fence leaves `deskread`'s identity untouched and defers the CI identity to #2253. This brief is the other half: it adds the identity, no reads"
  - "docs/streams/forge-neutral/README.md, 'Shared conventions the briefs inherit': refusal not fallback; negative-path rows are mandatory; no hand-built API call is evidence"
  - "tools/desk/cmd/deskread/forge.go:46-51: the only identity path today, `sessionRoleFn(\"deskread\")` (= `deskkit.SessionTokenRole`) then `deskkit.ForgeFor`, with an Unverifiable refusal that names 'never an ambient forge-CLI identity'; :19-24 and :28-35: `forgeAPIBase`, a test seam that is empty in production, handed to `deskkit.SetGitHubCustodyMinter`"
  - "tools/desk/cmd/deskread/main.go:74 (`readKinds`), :81 (`perIssueKinds`), :127 (`SetToolClass(ClassForTool(false))`, roster from the config-home file only), :129 (`CheckVerbActivation` before `run`)"
  - "tools/desk/internal/deskkit/activation.go:384 (`CheckVerbActivation`): refuses an inactive owning component; tools/desk/component.yaml requires `assay.roster.trust`, which resolves only when the roster loads as configured. Checked offline at e6cb7d2a0: `deskread issues` built from this tree, run from the checkout with an empty config home and the CI variables plus roster variables in the environment, exits 6 with `could-not-check: assay/desk-tools inactive — assay.roster.trust unset or malformed`"
  - "tools/desk/internal/deskkit/forgeresolve.go:289 (`SetGitHubCustodyMinter`), :302 (`custody`), :316 (`githubCustody`, whose base comes from the installed minter or is empty, meaning the default), :730 (`ForgeFor`), :743 (`ResolveForge`), :765-767 (the one construction site, each backend wrapped by `OutboundChecked`)"
  - "tools/desk/internal/deskkit/forge.go:37 (`GitHubAPIBase`, the single home of the GitHub host literal) and :46 (`GitHubBaseURLOrDefault`). deskkit has no GitHub Enterprise base configuration: an enterprise base reaches a backend only through an installed custody minter"
  - "tools/desk/internal/deskkit/outboundforge.go:14-22 (the write/read classification, as a doc comment only), :31 (`outboundForge` embeds `Forge`, so every method it does not override delegates), :39 (`OutboundChecked`); tools/desk/internal/deskkit/outbound_test.go:530 (`obClass`, the only machine-readable classification, test-only) and :567 (`TestOutboundForgeWrapsEveryWriteMethod`, which walks `Forge` by reflection)"
  - "tools/desk/internal/deskkit/ambienttoken_guard_test.go:38-41 (`ambientTokenVars`: GH_TOKEN, GITHUB_TOKEN, GH_ENTERPRISE_TOKEN, GITHUB_ENTERPRISE_TOKEN, GITLAB_TOKEN), :44-46 (the permit register, TARGET: 0), :61 (`ambientTokenReadCeiling = 4`), :63 (`TestNoAmbientEnvTokenRead`)"
  - "tools/desk/internal/deskkit/roletokenguard_test.go:66 (`githubMinterNames`) and :88 (`githubMinterAllow`): the confined-link register pattern Task 5 reuses for the new constructor"
  - "tools/desk/internal/deskkit/rosterconfig.go:960 (`InCI`, which checks GITHUB_ACTIONS only) and :1008 (`ClassForTool`, whose doc comment records the forged-`GITHUB_ACTIONS` residual for a ci-eligible tool)"
  - "tools/desk/internal/deskkit/forgeresolve_test.go:285 (`TestForgeSingleConstructionSite`); tools/desk/internal/deskkit/forge_surface_deskread_test.go:35 (`TestForgeSurfaceUnchangedByDeskread`)"
  - ".github/workflows/assay-statusgen.yml: workflow default `permissions: contents: read` (:66-67); job `corroborate` `contents: read, pull-requests: read` (:115-117), `GH_TOKEN: ${{ github.token }}` (:207), `--corroborate --pr` (:229); job `model-autoflip` `contents: read` (:347-348), an in-job board-writer App token minted at :350-355 (a second installation token in the same job), `GH_TOKEN` (:395), `--auto-flip-model` (:411)"
  - "statusgen/init.go:459-460: the scaffolded adopter workflow sets workflow-level `permissions: contents: write`, which its `regen` job needs to commit and push the board (:512-571, `git push` at :571). Its two `GH_TOKEN: ${{ github.token }}` lines (:482 in `lint`, :520 in `regen`) feed only the pinned-binary `gh release download` step; no scaffolded job hands the token to a CI-lane read today. An adopter's job token is therefore not read-scoped today"
  - "tools/desk/internal/deskkit/toolclass_test.go:143-181 (`TestEveryActingMainPassesFalse`): `reportClassMains` is empty, and for an unlisted main that calls `ClassForTool(` it asserts only that the source contains the string `ClassForTool(false)`. A main containing both `ClassForTool(true)` and `ClassForTool(false)` passes it unlisted. It reads the package constant `cmdDir` (echocoverage_test.go:26), so it cannot run over a fixture tree today"
  - "tools/desk/internal/deskkit: the GitHub backend refuses several zero-value write arguments before any request: `EditComment` with an empty id (forge_github.go:1802-1806), `ApplyLabels` with no target (`requireTarget`, forge.go:521-527, called at forge_github.go:1856), `PostCommentTyped` with an unknown kind (forge_github.go:2303-2307), `DeleteRef` with an empty ref (`ValidateRefPath`, forge_github.go:2415, forge_refpath.go:37-38); and `OutboundCheck` skips an empty text field (outbound.go:248-250). So a delegating decorator called with zero values can still return an error and send nothing"
  - "GitHub's documented token prefixes (installation tokens, including the Actions job token AND every other GitHub App installation token, begin `ghs_`; personal tokens `ghp_` / `github_pat_`; OAuth `gho_`; user-to-server `ghu_`). This is a review-only fact: no row can prove a vendor's prefix scheme, and tools/desk/internal/deskkit/bodycheck.go:16 already treats these prefixes as the token vocabulary"
  - "freshness-checked 2026-10-06 @ e6cb7d2a0 (origin/main): 22 `exec.Command(\"gh\"` sites in the CI-lane statusgen files (autoflip.go 8, corroborate.go 4, citationcorroborate.go 2, decisiongateanchor.go 1, trustgate.go 1, transcribescan.go 2, transcribeverdict.go 2, scanissues.go 2); `ambientTokenReadCeiling = 4`; `deskread` has three kinds (`issues`, `trust`, `comments`) and envelope schema 1"
exec-tier: strong
exec-tier-why: >-
  Questions (a) and (c). It decides which credential a desk verb may read under, and the
  dangerous failures pass every happy-path test: an env-only opt-in that turns on whenever CI
  exports a token, a base URL taken from the environment that sends the job token to another
  host, a read-only wrapper that misses a newly added write method, a refusal that quietly
  falls through to the custody path and reports success, or a second caller of the new
  constructor that skips every check.
domain: complicated
consumers:
  - "tools/desk/cmd/deskread: follow-up forge-neutral/34 (this brief's implementation: the `--ci-workflow-token` flag, the CI tool class, the CI-transport kind allowlist, the identity record in the envelope, and the refusals of Task 2-4)"
  - "tools/desk/internal/deskkit/forgeresolve.go: follow-up forge-neutral/34 (this brief's implementation: the second, read-only constructor beside `ResolveForge` with its own token-shape, repository-binding and forge-kind checks, Task 1; the `ciTransportKinds` read-kind check stays in `deskread`)"
  - "tools/desk/internal/deskkit/readonlyforge.go: follow-up forge-neutral/34 (this brief's implementation: the default-deny decorator, Task 1)"
  - "tools/desk/internal/deskkit/forgeresolve_test.go, tools/desk/internal/deskkit/roletokenguard_test.go, tools/desk/internal/deskkit/ambienttoken_guard_test.go, tools/desk/internal/deskkit/toolclass_test.go: follow-up forge-neutral/34 (this brief's implementation: each guard learns the new constructor, seam, variable or report-class entry and still fails on anything else, Task 5)"
  - "tools/desk/cmd/deskread/main.go `ciTransportKinds`: follow-up forge-neutral/18 (34 opens the set at `issues`, `trust`, `comments`. Every kind a CI-lane site needs beyond those, including the pull-request kinds forge-neutral/33 adds to `readKinds`, is added to `ciTransportKinds` by 18, one reviewed entry per kind, in the same diff that moves the site, with 18's own row asserting the kind is a read on `readKinds`. 33 does not touch this set; its scope fence leaves `deskread`'s identity alone)"
  - "docs/streams/forge-neutral/brief-18-statusgen-off-gh-one-read-verb.md: fixed-here (its `depends:` gains this brief, because its row 3 cannot reach its expected count for the CI-lane sites without this transport)"
  - "docs/streams/forge-neutral/README.md: fixed-here (the board row for this brief and the critical-path note `34 → 18`)"
  - "statusgen/forgeread.go, statusgen/autoflip.go, statusgen/corroborate.go, statusgen/citationcorroborate.go, statusgen/decisiongateanchor.go, statusgen/trustgate.go, statusgen/transcribescan.go, statusgen/transcribeverdict.go, statusgen/scanissues.go: follow-up forge-neutral/18 (moving each CI-lane site onto `deskread --ci-workflow-token` is 18's Task and row 3; a read of another repository lands in `partial` and 18 routes it to custody or could-not-check; this brief touches no statusgen file; the three sites forge-neutral/35 owns, in the next row, are not 18's)"
  - "statusgen/corroborate.go `:1481` (the one call that builds the ruling client), statusgen/transcribescan.go `ghCommentResolver`, statusgen/transcribeverdict.go `ghVerdictIssueResolver`: follow-up forge-neutral/35 (the human-ruling and verdict-issue reads move onto the read verb there, not in 18; the other CI-lane sites in those three files, `ghAuthorResolver` and `ghVerdictMainHealth` among them, stay with 18)"
  - ".github/workflows/assay-statusgen.yml: follow-up forge-neutral/18 (handing the job token to `deskread` in the dedicated variable, and supplying the roster variables `deskread` activates from, is 18's workflow edit; the token is never handed over in a `pull_request_target` or `workflow_run` job; this brief changes no workflow)"
  - "statusgen/init.go: follow-up forge-neutral/18 (the scaffold sets workflow-level `contents: write` at `:459-460`, which its `regen` job needs to commit and push the board; its `GH_TOKEN: ${{ github.token }}` lines, `:482` and `:520`, feed only the pinned-binary release download, and no scaffolded job hands the token to `deskread` today. When 18 adds or moves a scaffolded job onto the transport, it gives that job, and only a job that hands the token to `deskread`, a job-level read-only `permissions:` block, with a row of its own. The release-download steps and the `regen` job keep their scopes. Until then the server-side read-only layer is ABSENT for adopters, and this brief claims it only for this repository's two jobs)"
  - "statusgen/decisionruling.go: out-of-scope here (owned by forge-neutral/35, a human-gated brief split from forge-neutral/18 because moving the ruling resolver rewrites the inputs of the ruling-authenticity control: the resolver's comment read at `:262` and issue read at `:354` move onto the `comments` and `issue` kinds, and `rulingForgeClient` with its `gh auth token` fallback at `:643` goes with no replacement. In CI those two reads then reach this transport like the other `--corroborate` reads; 18 adds `issue` to `ciTransportKinds` under the entry above, and 35 consumes it. This brief touches no statusgen file)"
  - "adopter scan-transcribe workflows: out-of-scope (they live in adopter repositories; 18's scaffold change is what reaches them)"
---

# Brief 34 — deskread CI workflow-token transport

## Context

forge-neutral/18 moves statusgen off `gh` and onto `deskread`. Most of statusgen's remaining
`gh` calls sit in modes that only ever run inside CI:
- `--corroborate`, in the `corroborate` job of the statusgen workflow;
- `--auto-flip-model`, in its `model-autoflip` job;
- the transcribe lanes behind an adopter's scan-transcribe workflow.

Each of those jobs hands `gh` the workflow's own job token (`GH_TOKEN: ${{ github.token }}`).
`deskread` cannot read under that token. Its only identity path resolves this session's desk
App role and mints that App's installation token, and it refuses everything else by design
(`cmd/deskread/forge.go:46-51`). The CI jobs hold no custody for a desk read role. The one App
token a job mints today, the board-writer token in `model-autoflip`
(`assay-statusgen.yml:350-355`), is that job's write identity for the regenerated board, and
the ruling did not choose to reuse it for reads. So the CI-lane sites have nowhere to go, and
18's row 3 cannot reach its expected count (2 until 35 lands, then 0).

#2253 put that question to the driver. The driver's ruling on #2253 chose option (a):
`deskread` gains an explicit, opt-in transport that reads with the CI job token, for read-only
kinds only. This brief adds that transport and nothing else. It adds no `Forge` operation, no
`deskread` read kind, and it touches no statusgen file and no workflow. Moving the sites onto
the transport stays 18's job (35's for the three ruling and transcribe sites), and the reads statusgen still lacks are forge-neutral/33's.

18 inherits five hand-offs from this brief, each named in `consumers:`:
1. move each CI-lane site onto `deskread --ci-workflow-token` (the three that 35 takes move there);
2. add each kind those sites need to the closed `ciTransportKinds` set, one reviewed entry per
   kind;
3. edit this repository's statusgen workflow to hand the job token over in the dedicated
   variable, with the roster variables, and never in a `pull_request_target` or `workflow_run`
   job;
4. give each scaffolded adopter job that hands the token to `deskread` a read-only
   `permissions:` block (not the release-download steps, and not the `regen` job, which commits
   the board and keeps `contents: write`);
5. route the cross-repository reads that land in `partial` to custody or could-not-check.

files:
- `tools/desk/cmd/deskread/main.go`: the flag, the tool-class selection, the CI-transport kind allowlist, the identity record in the envelope, the usage text.
- `tools/desk/cmd/deskread/ci.go`: CI admission, repository binding and the dedicated token read.
- `tools/desk/cmd/deskread/forge.go`: the transport switch between the custody path (default, unchanged) and the CI path.
- `tools/desk/internal/deskkit/forgeresolve.go`: the second constructor, `ReadOnlyForgeForCIToken` (name is a suggestion), beside `ResolveForge`, and its API-base test seam.
- `tools/desk/internal/deskkit/readonlyforge.go`: the default-deny decorator.
- `tools/desk/internal/deskkit/remoterepo.go`: `ValidRepoSlug`, shared by the CI admission checks.
- `tools/desk/cmd/deskread/ci_test.go`, `tools/desk/internal/deskkit/citransport_test.go`, `tools/desk/internal/deskkit/citransport_recorder_test.go`, `tools/desk/internal/deskkit/citoken_guard_test.go` — Tests beside each: `tools/desk/cmd/deskread/ci_test.go`, `tools/desk/internal/deskkit/citransport_test.go`, `tools/desk/internal/deskkit/citransport_recorder_test.go`, `tools/desk/internal/deskkit/citoken_guard_test.go`, and the existing guard tests named in Task 5.

This inventory names the implementation locations in PR #2377. The original design and
security requirements below remain the contract; the inventory correction adds no deliverable.

facts:
- **Identity today**: `deskread` calls `deskkit.SessionTokenRole("deskread")`, then
  `deskkit.ForgeFor(repo, role)` → `ResolveForge` → `custody` → `githubCustody`, which mints the
  role's App installation token. There is no other path and no ambient fallback.
- **Roster class and activation**: `deskread` declares `ClassForTool(false)` (`main.go:127`), so
  its roster comes from the config-home file only. `main` then calls `CheckVerbActivation`
  (`main.go:129`), which refuses with exit 6 when the owning component's required key
  `assay.roster.trust` does not resolve. A CI job supplies the roster only as environment
  variables, so today `deskread` exits 6 in a CI job with no config home before `run` is
  reached. Checked offline at e6cb7d2a0 (see `sources:`).
- **CI detection available today**: `deskkit.InCI()` (`rosterconfig.go:960`) checks
  `GITHUB_ACTIONS=true` and nothing else. Every environment variable, including
  `GITHUB_REPOSITORY` and `GITHUB_RUN_ID`, is forgeable by whoever runs the process.
- **Token shape**: every GitHub App installation token begins `ghs_`. That includes the Actions
  job token, a desk App token minted on a workstation, and the board-writer token minted inside
  the `model-autoflip` job. A prefix check therefore proves "not a personal, OAuth or
  user-to-server token" and nothing more.
- **The one construction site**: `ResolveForge` builds every backend and wraps each in
  `OutboundChecked` (`forgeresolve.go:765-767`). `TestForgeSingleConstructionSite` fails on a
  backend literal anywhere else. `ResolveForge` accepts no caller credential: it obtains tokens
  only through `custody`, and `custody` and `githubCustody` are confined links
  (`roletokenguard_test.go:66`, `:88`).
- **API base**: `githubCustody` takes its base from the installed custody minter, which for
  `deskread` is `forgeAPIBase`, a test seam that is empty in production (`forge.go:19-24`).
  Empty resolves to `GitHubAPIBase` (`deskkit/forge.go:37`, `:46`). deskkit has no GitHub
  Enterprise base setting.
- **Write classification**: there is no runtime classification table. The write/read split is a
  doc comment (`outboundforge.go:14-22`) plus the test-only `obClass` map
  (`outbound_test.go:530`). `outboundForge` embeds `Forge` and overrides only the text-checked
  writes (`outboundforge.go:31`), so the no-text writes and every read reach the backend through
  the embedding. `TestOutboundForgeWrapsEveryWriteMethod` fails when a `Forge` method has no
  `obClass` row.
- **Ambient-token guard**: `TestNoAmbientEnvTokenRead` fails on any function under `tools/desk`
  that reads GH_TOKEN, GITHUB_TOKEN, GH_ENTERPRISE_TOKEN, GITHUB_ENTERPRISE_TOKEN or
  GITLAB_TOKEN, outside a ratcheted register of 4 permits whose stated target is 0.
- **Server-side layer**: in this repository's statusgen workflow the default is
  `contents: read`; the `corroborate` job holds `contents: read, pull-requests: read`; the
  `model-autoflip` job holds `contents: read`. A genuine job token minted under those blocks
  cannot write repository content, pull requests or issues, whatever the client does. The layer
  binds only a genuine job token, and only in those two jobs: the adopter scaffold sets
  workflow-level `contents: write` (`statusgen/init.go:459-460`), which its `regen` job needs to
  push the board. The scaffold's `GH_TOKEN` lines (`:482`, `:520`) feed only the release
  download; no scaffolded job hands the token to a CI-lane read today.
- **Report-class source guard**: `TestEveryActingMainPassesFalse` (`toolclass_test.go:143-181`)
  lists no report-class main, and for an unlisted main it checks only that the source contains
  `ClassForTool(false)`. A main that contains both `ClassForTool(true)` and
  `ClassForTool(false)`, as `deskread`'s will under Task 2, passes it unlisted.
- **Zero-value writes**: the GitHub backend refuses several writes called with zero values
  before sending anything (an empty comment id, a label change with no target, an unknown
  comment kind, an empty ref; see `sources:`). "Refused, zero requests" on a zero-value call
  therefore does not show that the decorator refused it rather than delegating it.
- **Exit codes** (shared `deskkit`): 0 ok, 3 disabled, 5 refused (`ExitRefused`), 6 unverifiable
  (`ExitUnverifiable`).

single-point-of-failure: against a deliberately forged CI environment, the read-only forge decorator together with the closed `ciTransportKinds` set — behind it, NONE that a forger cannot also satisfy. In front of it sit layers that stop accidental and ambient use in an honest CI job, not a forger: the explicit flag and dedicated variable (no accidental activation), the token-shape check (refuses a person's or an OAuth credential, passes every App installation token), and the CI check, the repository binding and the job's read-only `permissions:` block (the first two read the same forgeable environment; the last binds only a genuine job token, and only in this repository's `corroborate` and `model-autoflip` jobs). NONE is stated rather than designed away: the one signal a forger cannot produce, an Actions OIDC token signed by the forge, needs `id-token: write` on every job that uses the transport (a permissions widening this brief rules out) and a network key fetch before the check. The residual is bounded: through `deskread`, reads only, of the kinds on the list, under an installation token the caller already holds and could use directly.

### Threat model

The transport defends against **accidental or ambient use in an honest CI job**: a job token
that ends up in `deskread`'s environment without anyone asking for it, a person's token handed
over by mistake, a later kind that writes or reads widely becoming CI-eligible without review,
a job token sent to a host the environment names, and a refusal that quietly degrades onto the
custody path. Each of those has a layer and a row below.

It does **not** defend against a local caller who deliberately forges `GITHUB_ACTIONS`,
`GITHUB_RUN_ID` and `GITHUB_REPOSITORY` and passes the flag with an installation token it
already holds, for example a desk App token minted on a workstation. That caller passes the CI
check, the shape check and the repository binding, because it chose the "own" repository. What
still holds is that `deskread` will only read, only the listed kinds, and never under a
personal or OAuth token. The envelope's identity record then says `ci-workflow-token` with the
forger's repository and run id: those two fields are claims copied from the environment and are
never verified.

The roster is forgeable input too. Under the flag inside CI, `deskread` loads its roster
(trusted logins, bot slugs, allowed repositories) from the same environment (Task 2), so a
forger also chooses the roster that `deskread` classifies against, and a `trust` read in that
run reports the forger's own trust decisions. That buys the forger nothing it lacks: the output
goes to the forger's own process, and the roster grants no write. In an honest CI job the roster
variables come from the repository's Actions variables, which only a repository administrator
sets.

### Risk-files cross-read

The declared paths sit under `tools/desk/internal/deskkit/` and `tools/desk/cmd/deskread/`, both
security-trigger paths, and the brief touches credential handling. The four answers were read
against them, not defaulted:
- **sensitive-data: yes.** The brief handles a credential: it reads the job token from an
  environment variable and sends it as an `Authorization` header. It never prints, logs or
  stores it, and Verify rows 2 and 10 prove it does not appear in stdout or stderr.
- **regulatory: no.** No regulated data, no compliance surface; the reads are issue, comment and
  review metadata a CI job can already read with `gh`.
- **customer: no.** No customer-facing behaviour changes. Without the flag every byte of
  `deskread`'s behaviour is today's.
- **irreversible: no.** The change is a flag and a constructor, removable by revert. The
  transport cannot write, so nothing it does needs undoing.

gate: human follows from sensitive-data: yes, and independently from the fact that this
relaxes a stated security rule.

## Human decision

A read tool used by the automation today refuses to read under any credential except one
minted for a named automation account. That refusal is what stops it from silently running as
whatever token happens to be in its environment. Several checks that only run inside CI jobs
cannot use this tool, because a CI job holds no such account for reading; they use the job's
own short-lived token through a separate command-line client instead. In this repository those
jobs' tokens are read-only on the server. In the workflow the install scaffold writes for
adopters they are not, because its board job needs write access to commit the board; the
follow-on change gives read-only access to each job that hands the token to the tool, and
leaves the board job as it is. The previous ruling chose to let
the tool read under the CI job token, for reads only. This decision ratifies the exact shape of
that exception before it is built.

As briefed, the exception applies only when all of these hold: the caller passes an explicit
flag; the token arrives in a dedicated variable, never the usual token variables; the process
sees the CI environment markers; the token has the shape of an app installation token, not a
personal or OAuth one; the repository read is the one the environment names as the job's own;
the job was not started by a `pull_request_target` event; and the read is one of the read-only
kinds on a fixed list. The forge client it builds refuses every write, and refuses any method
nobody has classified yet.

What those checks are worth is not uniform. The flag and the dedicated variable stop the token
being used by accident. The shape check stops a person's own token, but every app installation
token passes it. The CI markers, the "own repository" and the run id all come from the
environment, so anyone running the tool on their own machine can set them. Against that person,
the only things that still hold are "reads only" and "only the listed kinds". They would be
reading with an installation token they already hold and could use directly, so the exception
gives them nothing new. The output records that the CI token was used, with the repository and
run id; those two values are copied from the environment and are not verified.

Two further relaxations come with the shape and are named here so they are ratified, not
inferred:
- Under the flag inside CI, the tool reads its configuration of trusted accounts from the job's
  environment instead of from a file in the home directory, because a CI job has no such file
  and the tool otherwise refuses to start. Without the flag, it stays file-only.
- The register of functions allowed to read a token from the environment grows from 4 entries
  to 5, against a stated target of 0. The new entry is the one function that reads the
  dedicated variable.

Without the flag, nothing changes.

Options:
1. **Approve as briefed.** The transport is built exactly as above; the CI checks then move
   onto the tool in a follow-on change.
2. **Approve with changes.** Name the change (for example: require a signed CI identity token
   so a forged environment is refused, which needs one more permission on each job; keep the
   tool file-only and have the workflow write the configuration file instead; drop the
   token-shape check; widen to other repositories). The brief is revised before dispatch.
3. **Hold.** The CI checks keep using the separate command-line client; the follow-on change
   cannot finish its last step.

Default if no answer: none — blocks until answered.

## Ground rules

- NEVER git push, trigger workflows, or call a live forge. Every forge interaction in this
  brief's tests is an `httptest` server.
- Stop at `implemented`. You do not set verified or done.
- Add no `Forge` operation and no `deskread` read kind. `TestForgeSurfaceUnchangedByDeskread`
  stays green with its `want` list unedited.
- Touch no file under `statusgen/` and no file under `.github/workflows/`. Moving sites onto the
  transport is forge-neutral/18's work.
- Change nothing on the custody path. Without `--ci-workflow-token`, `deskread`'s identity
  resolution, roster class and output stay byte-identical to the base, except for the additive
  `identity` object in Task 4.
- Never read GH_TOKEN, GITHUB_TOKEN or any other name in `ambientTokenVars`. Never take the API
  base URL from the environment or a flag.
- If anything is unclear or contradicts repo state, report NEEDS_CONTEXT. Do not bypass
  activation, and do not guess.

## Library-first amendment — 2026-10-08

Read `docs/library-first.md`. **This amendment adds no deliverable and changes no
transport.** Keep this brief's existing identity ruling, kinds, explicit opt-in,
host/repository binding, token checks and negative tests unchanged. This brief has no
edge to forge-neutral/36 and does not call its shared read implementation, whether or not
/36 has landed. Routing the CI admission constructor onto the shared module would be a later
/36-class change under its own human gate, with its own Verify rows; if that happens, CI
admission stays out of the generic Reader API. The CLI remains a supported composition. This
brief does not authorize moving the CI credential into another process, an ambient fallback
or reuse of a role-owned token.

## Task

### 1. A read-only constructor and a default-deny decorator in `deskkit`

Add, in `forgeresolve.go`, a second constructor beside `ResolveForge`:

```go
func ReadOnlyForgeForCIToken(repo ForgeRepo, jobRepo, token string) (Forge, ForgeResolution, error)
```

It reads no environment variable itself, and it holds its own checks so that a caller cannot
skip them. In order, each before any network call:
1. **Token shape**: refuses (`Refused`) a token that does not begin `ghs_`. The reason names
   what the check proves: "not an app installation token (a personal, OAuth or user-to-server
   token is never accepted)".
2. **Repository binding**: refuses unless `repo.Slug()` equals `jobRepo`, case-insensitive, and
   `jobRepo` is a non-empty `owner/name`.
3. **Forge kind**: resolves it with the same `resolveForgeKind` (no caller-supplied forge) and
   refuses any kind other than GitHub. A GitLab job token is a different credential with
   different scopes, and is out of this brief.
4. **API base**: `GitHubBaseURLOrDefault(ciTokenAPIBase)`, where `ciTokenAPIBase` is an
   unexported package variable, empty in production. Its only setter is
   `SetCITokenAPIBaseForTest(base string) (restore func())`, exported so `deskread`'s flow tests
   can point it at an `httptest` server, and confined to `_test.go` callers by Task 5. No
   environment variable, flag or config key reaches it. `GITHUB_API_URL` is never read.
5. Returns `ReadOnly(OutboundChecked(&GitHubForge{Token: token, BaseURL: base}, "ci-workflow-token"))`.

The constructor's own checks are the token shape, the repository binding and the forge kind
(GitHub only). It never sees a `deskread` read kind, so the `ciTransportKinds` check (Task 3,
refusal 5) is `deskread`'s alone: a second caller of the constructor would skip it. What stops a
second caller is the confinement guard of Task 5 (row 19), and what still holds for such a
caller is the decorator below.

Add `readonlyforge.go`: a `ReadOnly(Forge) Forge` decorator, **default-deny by construction**:
- The decorator type holds the inner forge in a NAMED field. It does not embed `Forge`, so it
  delegates nothing implicitly. A `var _ Forge = (*readOnlyForge)(nil)` assertion makes a method
  added to `Forge` later a compile error in this file until someone writes it out and decides.
- It implements every `Forge` method explicitly. Each method the `obClass` table marks `read`
  delegates to the inner forge. Every other method returns a `Refused` error naming the method
  and "the CI workflow-token transport is read-only", and never touches the inner forge.
- The classification is not derived at runtime. Completeness comes from the compiler (no
  embedding) plus row 5, which runs the decorator over a recording inner forge, checks every
  method's behaviour against `obClass`, and fails when a method classified as a write reaches
  the inner forge or returns anything but the decorator's own refusal, or when the type gains an
  embedded field.

### 2. The opt-in and activation in `deskread`

- Add a boolean flag `--ci-workflow-token`. It is the only switch. No environment variable,
  config key or roster entry turns the transport on.
- Under the flag, read the token from exactly one dedicated variable,
  `DESKREAD_CI_WORKFLOW_TOKEN` (the workflow sets it to `${{ github.token }}`). Empty or unset →
  `ExitRefused` with the `no-token` reason (Task 3), naming the variable. Never read GH_TOKEN or
  GITHUB_TOKEN as a substitute.
- Without the flag, a set `DESKREAD_CI_WORKFLOW_TOKEN` is ignored: the custody path runs, and
  one stderr line says the variable was ignored because the flag was absent. That line names the
  variable, never its value. The token is never used implicitly.
- Under the flag, there is no fallback to custody. A refusal is a refusal.
- **Tool class.** Replace `SetToolClass(ClassForTool(false))` with
  `SetToolClass(toolClassFor(os.Args[1:]))`. `toolClassFor`, defined in `main.go`, returns `ClassForTool(true)` when
  the arguments contain `--ci-workflow-token`, and `ClassForTool(false)` otherwise. Because
  `ClassForTool(true)` is `ClassCI` only when `InCI()` holds, the roster comes from the
  environment only under the flag inside CI. Without the flag the class is exactly today's.
  Under the CI transport `deskread` resolves no acting role, so this does not touch the rule
  that acting tools stay file-only. `CheckVerbActivation` stays where it is and is never
  bypassed: under the flag in CI it now sees the environment roster the job supplies.

### 3. Refusals, all before any network call

Under `--ci-workflow-token`, refuse with `ExitRefused` and one reason line on stderr of the form
`deskread: refused [ci-transport:<layer>]: <reason>`. The `<layer>` tag is fixed per refusal, so
each Verify row asserts its own tag and cannot pass on another layer's refusal:
1. `no-token`: `DESKREAD_CI_WORKFLOW_TOKEN` is empty or unset (Task 2).
2. `outside-ci`: `deskkit.InCI()` is false, or `GITHUB_RUN_ID` is not a non-empty run of
   digits, or `GITHUB_REPOSITORY` is not a non-empty `owner/name`. The reason states that CI is
   detected by these variables and that they are not proof.
3. `event`: `GITHUB_EVENT_NAME` is `pull_request_target`. This is a guard against honest misuse
   (handing the token to a binary in a job that runs on behalf of a fork), not against a forger.
4. `token-shape`: the token does not begin `ghs_`. A `ghp_`, `github_pat_`, `gho_` or `ghu_`
   token, or anything else, is refused. `deskread` checks this before building the forge, and
   the constructor checks it again (Task 1).
5. `kind`: the kind is not on `ciTransportKinds`, a closed set in `main.go` separate from
   `readKinds`. At authoring it holds `issues`, `trust` and `comments` (every current kind is a
   read). A kind added to `readKinds` later is NOT on it until a reviewed diff adds it, and a
   test pins that every entry is also in `readKinds`. forge-neutral/18 owns each addition its
   CI-lane sites need (see `consumers:`).
6. `repository`: every target repository must equal `GITHUB_REPOSITORY` (case-insensitive). A
   `--repo` that names any other repository is not read: it lands in the envelope's `partial`
   list with reason "the CI workflow-token transport reads only the job's own repository", and
   is never sent the token. A per-issue kind whose `--issue` names another repository is refused
   outright with this tag. The constructor's own binding (Task 1) refuses the same mismatch if
   `deskread`'s check is ever bypassed.

### 4. The identity record

Add an additive, omitempty `identity` object to the envelope. Schema stays 1: statusgen's
envelope struct declares only the fields it consumes, so an added field is ignored by the
existing consumer.
- Custody path: `{"transport": "app-custody", "role": "<role>"}`.
- CI path: `{"transport": "ci-workflow-token", "repository": "<GITHUB_REPOSITORY>", "runId": "<GITHUB_RUN_ID>"}`.

Write one stderr line naming the transport, the same way, on every run. The token value never
appears in stdout, stderr or the envelope. Update the usage text: the identity paragraph names
both transports, states that the CI one is opt-in, CI-only, read-only and same-repository, and
states that its repository and run id are copied from the environment and are not verified.

### 5. Guards learn the new path and still fail on anything else

- `TestForgeSingleConstructionSite`: allow exactly the one new literal in
  `ReadOnlyForgeForCIToken`, and require it to be wrapped by both `OutboundChecked` and
  `ReadOnly`. Any other backend literal still fails.
- `roletokenguard_test.go`: `custody` and `githubCustody` stay confined to their present callers.
  The new constructor must not call either, nor any other name in `githubMinterNames`.
- **New confinement guard, `TestCITokenConstructorConfined` (planned)**, in the same pattern as
  `githubMinterNames` / `githubMinterAllow`: walk `tools/desk` and fail on any reference to
  `ReadOnlyForgeForCIToken` outside its own definition, except one allow-list entry for the one
  `deskread` function on the CI path. Fail also on any reference to `SetCITokenAPIBaseForTest`
  from a non-`_test.go` file. The scan reads non-`_test.go` files only: the constructor's own
  tests (rows 6, 7) call it directly and are not callers in this sense. The scanner takes its
  root as a parameter, so the negative case runs it over a fixture tree with a planted second
  caller in another `cmd` package and asserts it is reported.
- `TestEveryActingMainPassesFalse` (`toolclass_test.go`): add `deskread` to `reportClassMains`
  as a reasoned entry. The reason states that it is flag-gated: `ClassForTool(true)` is chosen
  only under `--ci-workflow-token`, the class is `ClassCI` only inside CI, and the CI path
  resolves no acting role. Add a check that fails any UNLISTED main whose source contains
  `ClassForTool(true)`, whether or not it also contains `ClassForTool(false)`; the base check
  passes such a main on the `false` string alone. Move the scan into a helper that takes the
  `cmd` root and the report-class map as parameters, so a new test,
  `TestActingMainGuardRefusesUnlistedTrueBranch` (planned), runs it over a fixture tree and
  asserts that an unlisted fixture main containing both strings is reported (row 20).
- `ambienttoken_guard_test.go`: add `DESKREAD_CI_WORKFLOW_TOKEN` to `ambientTokenVars`, and add
  exactly one reasoned permit for the one `deskread` function that reads it. Raise
  `ambientTokenReadCeiling` from 4 to 5 in the same diff (ratified by the human decision above).
  The permit's reason names the flag, the CI check and the read-only constructor. This keeps
  the new read visible in the ratchet, not hidden behind an unlisted name.
- `TestForgeSurfaceUnchangedByDeskread`: unchanged and green.

## Verify (executable — no prose-only DoD items)

Definition revision 5 repairs rows 14 and 16 after medici-finance/assay#2475. Prior
Evidence does not attest these revised commands; a fresh admitted verification run is
required. Historical Evidence, outcomes, lifecycle and the human gate are unchanged.

The two rows answer different historical questions. Row 14 checks only the implementation
landing of PR #2377 (`1e4fead60`) against its parent (`3960ba2b7`). Row 16 checks the routing
claims introduced by authoring PR #2314 (`e399dc816`) against its parent (`2f9a5991b`).
The implementation did not rewrite the authoring claims: its self-targeted follow-ups
still describe the plan, not a claim that every implementation consumer is complete.
Row 16 therefore requires the admitted consumers block to equal the authoring block,
builds statusgen from the admitted source, and evaluates a clean historical clone at the
authoring landing. Later main changes cannot supply evidence for those claims. Three entries remain UNCHECKED: the follow-up to forge-neutral/35 (its historical
brief lacks a back-reference to this brief), plus the two out-of-scope entries. They
remain review obligations; exit 0 is not universal corroboration. The 11/0/2 result
reported in #2475 used a later main tree, whose /35 back-reference was added later;
that later change is not evidence in this bounded authoring comparison.
Both rows validate the recorded parent and ancestry and fail on unavailable history.
Row 16 needs Git, Go and a writable TMPDIR outside the admitted source; all new files go
in a unique directory there. It neither fetches the forge nor changes the admitted tree.

The Class column uses the stream's convention:
- `check:ci` runs in CI.
- `check` is a local or grep-level assertion.
- `+dereference` resolves a claim instead of counting presence.
- `+flow` exercises verb → constructor → backend against an `httptest` server.
- `+mutation` is a mutation demonstration.

Every negative row below sets the environment so that every layer EXCEPT the one under test is
satisfied (flag present, an installation-shaped test token in `DESKREAD_CI_WORKFLOW_TOKEN`,
`GITHUB_ACTIONS=true`, a digit `GITHUB_RUN_ID`, `GITHUB_REPOSITORY` equal to the target, a kind
on `ciTransportKinds`, no `pull_request_target` event), and asserts its own
`[ci-transport:<layer>]` tag on stderr as well as exit 5 and zero server requests. Exit 5 and
zero requests alone are shared by every refusal and prove nothing about which layer fired. In
every CI-transport row, `deskread` level and `deskkit` level alike, `SetCITokenAPIBaseForTest`
points the API base at that row's `httptest` server, so a request sent by a mutant that skips a
check is recorded there, and never goes to the live API host.

Test names are this brief's planned deliverables:
- `TestCITransportRefusedWithoutFlag` (planned)
- `TestCITransportRefusedOutsideCI` (planned)
- `TestCITransportRefusesWriteMethods` (planned)
- `TestCITransportRefusesUnlistedKind` (planned)
- `TestCITransportRefusesNonInstallationToken` (planned)
- `TestCITransportBindsJobRepository` (planned)
- `TestCustodyPathUnchangedByCITransport` (planned)
- `TestCITransportRecordsIdentityNotToken` (planned)
- `TestReadOnlyForgeRefusesEveryWriteMethod` (planned)
- `TestCITransportFlagWithoutTokenRefused` (planned)
- `TestCITransportPinsAPIBase` (planned)
- `TestCITransportToolClass` (planned)
- `TestCITransportActivatesWithEnvRoster` (planned)
- `TestCITokenConstructorConfined` (planned)
- `TestActingMainGuardRefusesUnlistedTrueBranch` (planned)

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `cd tools/desk && go build ./... && go vet ./cmd/deskread/ ./internal/deskkit/ && go test ./...` | exit 0 |
| 2 | check:ci +flow | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportRefusedWithoutFlag$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r2.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusedWithoutFlag' "${TMPDIR:-/tmp}/b34-r2.out"` | exit 0, `--- PASS:` printed. **Negative path (a), no opt-in**: every other layer satisfied (CI variables, matching repository, listed kind, `DESKREAD_CI_WORKFLOW_TOKEN` set to an installation-shaped test token), but no flag. The run takes the custody path. The `httptest` server's recorded `Authorization` headers never contain the CI token. Stderr carries the "ignored" line, which names the variable and does not contain the token value |
| 3 | check:ci | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportRefusedOutsideCI$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r3.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusedOutsideCI' "${TMPDIR:-/tmp}/b34-r3.out"` | exit 0, `--- PASS:` printed. **Negative path (b), outside CI**: every other layer satisfied (flag, installation-shaped token, listed kind, `--repo` equal to the repository the case sets where it sets one). Table cases `GITHUB_ACTIONS` unset, `GITHUB_ACTIONS=false`, `GITHUB_RUN_ID` empty, `GITHUB_RUN_ID=abc`, `GITHUB_REPOSITORY` empty: each exits 5 with the `[ci-transport:outside-ci]` tag and the `httptest` server records zero requests. One more case, `GITHUB_EVENT_NAME=pull_request_target` with every CI variable valid, exits 5 with the `[ci-transport:event]` tag and zero requests |
| 4 | check:ci +mutation | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCITransportRefusesWriteMethods$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r4a.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusesWriteMethods' "${TMPDIR:-/tmp}/b34-r4a.out" && go test ./cmd/deskread/ -run '^TestCITransportRefusesUnlistedKind$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r4b.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusesUnlistedKind' "${TMPDIR:-/tmp}/b34-r4b.out"` | exit 0, both `--- PASS:` lines printed. **Negative path (c), write kind**: on a forge built by `ReadOnlyForgeForCIToken` with its API base on the row's `httptest` server, `PostComment`, `FileIssue`, `ApplyLabels`, `CloseIssue`, `DeleteRef` and `EditComment` are each called with valid, non-zero arguments that the backend would send (an issue number, a non-empty title and body, a `TargetIssue` label change adding one label, a namespaced `heads/` ref, a non-empty comment id). Each returns a `Refused` error whose text names the method and contains `the CI workflow-token transport is read-only`, and the server records zero requests. Zero-value arguments would not do: the backend refuses several of them itself without a request (`facts:`), so a delegating decorator would pass. **Unlisted kind**: every other layer satisfied, a kind registered in a test-only `readKinds` entry but absent from `ciTransportKinds` exits 5 with the `[ci-transport:kind]` tag and zero requests. Mutations M1 and M1b turn its write part red |
| 5 | check:ci +mutation | `cd tools/desk && go test ./internal/deskkit/ -run '^TestReadOnlyForgeRefusesEveryWriteMethod$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r5.out" 2>&1 && grep -F -e '--- PASS: TestReadOnlyForgeRefusesEveryWriteMethod' "${TMPDIR:-/tmp}/b34-r5.out"` | exit 0, `--- PASS:` printed. The test wraps a recording inner forge in `ReadOnly` and walks `Forge` by reflection. The recording forge is written for this test: it implements every `Forge` method itself, embeds no `Forge`, records each call by method name and returns zero values, so a delegated call is counted, never lost in a nil-pointer panic or a backend's own refusal. Every method `obClass` does not mark `read` is called with zero-value arguments and must return an error whose text names the method and contains `the CI workflow-token transport is read-only`, with zero calls recorded for that method. Every `read` method must be recorded exactly once. It also asserts that the decorator's struct type has no embedded (anonymous) field. Mutations M1 and M1b turn it red |
| 6 | check:ci +mutation | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportRefusesNonInstallationToken$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r6.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusesNonInstallationToken' "${TMPDIR:-/tmp}/b34-r6.out"` | exit 0, `--- PASS:` printed. **Negative path**: every other layer satisfied (flag, valid CI variables, matching repository, listed kind). Tokens prefixed `ghp_`, `github_pat_`, `gho_`, `ghu_` and an unprefixed string each exit 5 with the `[ci-transport:token-shape]` tag and zero server requests. A deskkit-level case calls `ReadOnlyForgeForCIToken` directly with a `ghp_` token and a matching `jobRepo`, and gets `Refused` with zero requests, so the constructor holds with `deskread` bypassed. Every case, at both levels, points the API-base seam at the row's `httptest` server, so a token that a mutant lets through is recorded there. Mutation M4 turns it red |
| 7 | check:ci +flow +mutation | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportBindsJobRepository$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r7.out" 2>&1 && grep -F -e '--- PASS: TestCITransportBindsJobRepository' "${TMPDIR:-/tmp}/b34-r7.out"` | exit 0, `--- PASS:` printed. **Negative path**: every other layer satisfied. With `GITHUB_REPOSITORY=o/a` and `--repo o/a,o/b`, the server sees requests for `o/a` only, and `o/b` appears in `partial` with the binding reason. A `trust` read whose `--issue` names `o/b` exits 5 with the `[ci-transport:repository]` tag. A deskkit-level case calls `ReadOnlyForgeForCIToken` for `o/b` with `jobRepo` `o/a` and gets `Refused` with zero requests. Every case, at both levels, points the API-base seam at the row's `httptest` server, so a request for `o/b` that a mutant lets through is recorded there. Mutation M5 turns it red |
| 8 | check:ci | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportFlagWithoutTokenRefused$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r8a.out" 2>&1 && grep -F -e '--- PASS: TestCITransportFlagWithoutTokenRefused' "${TMPDIR:-/tmp}/b34-r8a.out" && go test ./internal/deskkit/ -run '^TestCITransportPinsAPIBase$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r8b.out" 2>&1 && grep -F -e '--- PASS: TestCITransportPinsAPIBase' "${TMPDIR:-/tmp}/b34-r8b.out"` | exit 0, both `--- PASS:` lines printed. **Negative path**: every other layer satisfied, the flag with `DESKREAD_CI_WORKFLOW_TOKEN` unset exits 5 with the `[ci-transport:no-token]` tag, even with `GH_TOKEN` and `GITHUB_TOKEN` set to valid-shaped tokens, and the custody minter seam is never called. In the deskkit test, with `ciTokenAPIBase` empty the built backend's base field is `GitHubAPIBase`, read off the built value with no request sent. Then, with the seam on `httptest` server A and `GITHUB_API_URL` naming a second server B, one read is made: A must record at least one request (the precondition; without it B's count proves nothing), and B records zero |
| 9 | check:ci +dereference | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCustodyPathUnchangedByCITransport$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r9.out" 2>&1 && grep -F -e '--- PASS: TestCustodyPathUnchangedByCITransport' "${TMPDIR:-/tmp}/b34-r9.out"` | exit 0, `--- PASS:` printed. Without the flag, `sessionRoleFn` and the custody minter seam are each called once per run, the server sees the minted token, and the envelope minus `identity` is byte-equal to a golden captured at the base |
| 10 | check:ci +flow | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportRecordsIdentityNotToken$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r10.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRecordsIdentityNotToken' "${TMPDIR:-/tmp}/b34-r10.out"` | exit 0, `--- PASS:` printed. A successful CI-transport read's envelope carries `identity.transport == "ci-workflow-token"`, the repository and the run id; the custody run's carries `"app-custody"` and the role. The token string appears in neither stdout nor stderr of either run |
| 11 | check:ci | `cd tools/desk && go test ./internal/deskkit/ -run '^TestNoAmbientEnvTokenRead$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r11a.out" 2>&1 && grep -F -e '--- PASS: TestNoAmbientEnvTokenRead' "${TMPDIR:-/tmp}/b34-r11a.out" && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r11b.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b34-r11b.out" && go test ./internal/deskkit/ -run '^TestForgeSurfaceUnchangedByDeskread$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r11c.out" 2>&1 && grep -F -e '--- PASS: TestForgeSurfaceUnchangedByDeskread' "${TMPDIR:-/tmp}/b34-r11c.out" && go test ./internal/deskkit/ -run '^TestOutboundForgeWrapsEveryWriteMethod$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r11d.out" 2>&1 && grep -F -e '--- PASS: TestOutboundForgeWrapsEveryWriteMethod' "${TMPDIR:-/tmp}/b34-r11d.out"` | exit 0, each `--- PASS:` line printed. The guards pass with the new constructor and permit, and the `Forge` surface is unchanged |
| 12 | check | `grep -n -E 'ambientTokenReadCeiling = 5' tools/desk/internal/deskkit/ambienttoken_guard_test.go && grep -c -F '"DESKREAD_CI_WORKFLOW_TOKEN"' tools/desk/internal/deskkit/ambienttoken_guard_test.go` | exit 0; the ceiling line prints, and the count is at least 1 (the variable is in the guarded set) |
| 13 | check +dereference | `awk '/^  [A-Za-z0-9_-]+:[ \t]*$/{j=""; p=0} /^  (corroborate\|model-autoflip):$/{j=$1} j && /^    permissions:/{p=1; next} p && /^      [a-z-]+:/{print j, $0; next} p && !/^      /{p=0}' .github/workflows/assay-statusgen.yml > "${TMPDIR:-/tmp}/b34-r13.out" && grep -q '^corroborate: ' "${TMPDIR:-/tmp}/b34-r13.out" && grep -q '^model-autoflip: ' "${TMPDIR:-/tmp}/b34-r13.out" && ! grep -v ': read$' "${TMPDIR:-/tmp}/b34-r13.out"` | exit 0: each of the two jobs prints at least one permission line (so a renamed job key fails the row instead of passing it vacuously), and every printed line ends in `read`. Every job header clears the job variable, so a job with no `permissions:` block of its own prints nothing and fails the row, instead of being credited with a later job's block. Portable awk: same output under BSD awk and GNU awk. This proves the server-side layer for this repository's two jobs only; adopter jobs are 18's (see `consumers:`). Run at the implementing head; this brief does not change the file |
| 14 | check | `test "$(git rev-parse 1e4fead60abd3482356446a22a54041186d4311f^1)" = 3960ba2b76a60daa10ddcec19541ae76c0d91209 && git merge-base --is-ancestor 1e4fead60abd3482356446a22a54041186d4311f HEAD && b34_changed=$(git diff --name-only 3960ba2b76a60daa10ddcec19541ae76c0d91209 1e4fead60abd3482356446a22a54041186d4311f -- statusgen .github/workflows) && test -z "$b34_changed"` | exit 0: the implementation landing is an ancestor of the admitted source, and its own parent-to-landing diff changes neither `statusgen` nor `.github/workflows`. Missing history or a failed diff fails the row; later main commits cannot turn this comparison into `HEAD..HEAD` |
| 15 | check:ci | `statusgen --root . --lint` | exit 0 |
| 16 | check:ci | `( b34_root=$(pwd -P) && b34_base=$(cd "${TMPDIR:-/tmp}" && pwd -P) && case "$b34_base/" in "$b34_root/"*) exit 2;; esac && b34_tmp=$(mktemp -d "$b34_base/b34-consumers.XXXXXX") && b34_author=e399dc816b72dd46fbbd79f08215bb041abc7c73 && b34_parent=2f9a5991b3a0efe61b142b1b10af1b4d882c3a08 && b34_brief=docs/streams/forge-neutral/brief-34-deskread-ci-workflow-token-transport.md && test "$(git rev-parse "$b34_author^1")" = "$b34_parent" && git merge-base --is-ancestor "$b34_author" HEAD && git show "$b34_author:$b34_brief" > "$b34_tmp/authored.md" && sed -n '/^consumers:/,/^---$/p' "$b34_tmp/authored.md" > "$b34_tmp/authored-consumers" && sed -n '/^consumers:/,/^---$/p' "$b34_brief" > "$b34_tmp/admitted-consumers" && cmp "$b34_tmp/authored-consumers" "$b34_tmp/admitted-consumers" && (cd statusgen && GOWORK=off go build -o "$b34_tmp/statusgen" .) && git clone --quiet --shared --no-checkout "$b34_root" "$b34_tmp/source" && git -C "$b34_tmp/source" checkout --quiet --detach "$b34_author" && test "$(git -C "$b34_tmp/source" rev-parse HEAD)" = "$b34_author" && b34_dirty=$(git -C "$b34_tmp/source" status --porcelain) && test -z "$b34_dirty" && "$b34_tmp/statusgen" --root "$b34_tmp/source" --consumers --brief forge-neutral/34 --base "$b34_parent" > "$b34_tmp/consumers.out" && cat "$b34_tmp/consumers.out" && grep -F -x 'summary: 10 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing' "$b34_tmp/consumers.out" )` | exit 0; the exact summary prints: 10 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing. The historical authoring claims are evaluated against their own diff, with a newly built binary and unchanged admitted claims. The /35 follow-up and two out-of-scope entries are not passes; their truth remains a reviewer judgment. Missing history, changed claims, a failed build or a disproved claim fails the row |
| 17 | check:ci +mutation | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportToolClass$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r17.out" 2>&1 && grep -F -e '--- PASS: TestCITransportToolClass' "${TMPDIR:-/tmp}/b34-r17.out"` | exit 0, `--- PASS:` printed. `toolClassFor` returns `ClassCI` for flag plus `GITHUB_ACTIONS=true`, and `ClassWrite` for flag without CI, CI without flag, and neither. **Negative path**: the CI-without-flag case keeps the custody path file-only. Mutation M6 turns it red |
| 18 | check:ci +flow | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportActivatesWithEnvRoster$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r18.out" 2>&1 && grep -F -e '--- PASS: TestCITransportActivatesWithEnvRoster' "${TMPDIR:-/tmp}/b34-r18.out"` | exit 0, `--- PASS:` printed. The test builds `deskread` and runs it from a checkout with an empty config home, the CI variables and a roster in the environment. With the flag and a deliberately non-installation token it exits 5 with the `[ci-transport:token-shape]` tag and no `inactive` line: activation passed and `run` was reached, with no network call. **Negative path**: the same environment without the flag exits 6 with the `assay/desk-tools inactive` line, as at the base |
| 19 | check:ci | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCITokenConstructorConfined$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r19.out" 2>&1 && grep -F -e '--- PASS: TestCITokenConstructorConfined' "${TMPDIR:-/tmp}/b34-r19.out"` | exit 0, `--- PASS:` printed. The scan covers non-`_test.go` files only. In them, the real tree has exactly the one allowed caller of `ReadOnlyForgeForCIToken` and no caller of `SetCITokenAPIBaseForTest`. **Negative path**: over a fixture tree with a planted second caller in another `cmd` package, and a planted non-test call to the seam, the scanner reports both |
| 20 | check:ci +mutation | `cd tools/desk && go test ./internal/deskkit/ -run '^TestEveryActingMainPassesFalse$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r20a.out" 2>&1 && grep -F -e '--- PASS: TestEveryActingMainPassesFalse' "${TMPDIR:-/tmp}/b34-r20a.out" && go test ./internal/deskkit/ -run '^TestActingMainGuardRefusesUnlistedTrueBranch$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r20b.out" 2>&1 && grep -F -e '--- PASS: TestActingMainGuardRefusesUnlistedTrueBranch' "${TMPDIR:-/tmp}/b34-r20b.out"` | exit 0, both `--- PASS:` lines printed. On the real tree, `deskread` is listed in `reportClassMains` with its flag-gated reason, and no unlisted main contains `ClassForTool(true)`. **Negative path**: over a fixture `cmd` tree, an unlisted `main.go` that contains both `ClassForTool(true)` and `ClassForTool(false)` is reported, and a listed fixture main with no `ClassForTool(true)` is still reported. Mutations M7 and M8 turn it red |

## Acceptance amendment — 2026-12-25 (version 6)

Version 6 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong, except the
whole-board scan, which CI runs.

- **Row 15 (Command+Expect).** It only runs the whole-board check, which the build server runs.

## Named mutations

- **M1**, rows 5 and 4: the decorator embeds `Forge` instead of holding it in a named field,
  and its `EditComment` method is deleted, so `EditComment` delegates through the embedding.
  Row 5 must go red on the embedded-field assertion, on the recording forge's `EditComment`
  call and on the missing refusal text. Row 4 must go red on the server request, because its
  `EditComment` call carries a valid id.
- **M1b**, rows 5 and 4: `EditComment` is written out but delegates to the inner forge. Row 5
  must go red on the recording forge's `EditComment` call and on the missing refusal text; row
  4 on the server request. Before rows 4 and 5 used a recording forge and valid arguments, this
  mutant survived: the backend refuses an empty comment id itself, without a request.
- **M2**, row 2: the opt-in is read from the environment alone (`DESKREAD_CI_WORKFLOW_TOKEN` set
  ⇒ transport on). Row 2 must go red, because the CI token would reach the server without the
  flag.
- **M3**, row 8: the CI path falls back to custody when the variable is empty. Row 8 must go red
  on the custody-minter call.
- **M4**, row 6: the shape check is removed from both `deskread` and the constructor. Row 6 must
  go red, because a `ghp_` token reaches the server.
- **M5**, row 7: the repository binding is removed from both `deskread` and the constructor. Row
  7 must go red, because `o/b` is requested under the token.
- **M6**, row 17: `toolClassFor` returns `ClassForTool(true)` whatever the arguments. Row 17
  must go red on the CI-without-flag case.
- **M7**, row 20: the new unlisted-`ClassForTool(true)` check is removed, so the guard is back
  to the base's `ClassForTool(false)` string test. Row 20 must go red on the fixture case,
  because the unlisted fixture main containing both strings passes.
- **M8**, row 20: `deskread`'s entry is removed from `reportClassMains`. Row 20 must go red on
  the real tree, because `deskread`'s `main.go` contains `ClassForTool(true)` unlisted.

## Pre-mortem → detection map

*"This shipped and was wrong. What went wrong?"*

| Failure mode of the work | Caught by |
|---|---|
| The transport turns on whenever CI exports a token, with no flag | rows 2, M2 |
| A forged `GITHUB_ACTIONS=true` on a workstation lets a person's token through | row 6 (shape, with the CI check passing), M4. The CI check itself is row 3. The repository binding is NOT a layer against this fault: it reads the same forged environment |
| A forged CI environment plus an App installation token the caller already holds | **accepted residual**, named in the SPOF note and the human decision: reads only (rows 4, 5) and listed kinds only (row 4). The identity record carries the forger's repository and run id, which the usage text and the brief state are unverified |
| A newly added negative row passes on another layer's refusal | every negative row asserts its own `[ci-transport:<layer>]` tag with every other layer satisfied (rows 3, 4, 6, 7, 8) |
| The job token is sent to a host named in the environment | row 8 |
| A write method added to `Forge` later is not refused by the decorator | the compiler (no embedding; row 1) and rows 5, M1, M1b |
| The decorator delegates a write, but the call still returns an error and sends nothing, because the backend refuses the test's zero-value arguments itself | row 5 counts calls on a recording inner forge and requires the decorator's own refusal text; row 4 calls each write with valid arguments against a real backend (M1, M1b) |
| An acting main gains a `ClassForTool(true)` branch beside its `false` one, or `deskread`'s report-class listing is dropped, and the source guard stays green on the `ClassForTool(false)` string | row 20, M7, M8 |
| A request a mutant lets through goes to the live API host, so no row observes it | every CI-transport row points the API-base seam at its own `httptest` server (rows 4, 6, 7, 8); row 8 also requires that server to record a request before it counts the second one |
| A new `deskread` kind that writes or reads widely becomes CI-eligible without review | row 4 (`ciTransportKinds` is separate and closed); 18 adds each kind it needs by reviewed diff |
| Another `cmd` package builds a token-bearing forge and skips every check | the constructor holds its own token-shape, repository-binding and forge-kind checks (rows 6, 7), but not the `ciTransportKinds` check, which is `deskread`'s; row 19 confines its callers, and the decorator still refuses every write (rows 4, 5) |
| The CI path quietly falls back to custody, or custody quietly gains a CI fallback | rows 8, 9, M3 |
| Activation refuses a roster-less CI runner, so the transport never runs | rows 17, 18 |
| The custody path starts reading its roster from the environment | rows 17, 18 (negative paths), M6 |
| The job token is handed to `deskread` in a `pull_request_target` job | row 3 (`event` case); 18's workflow edit never hands it over in such a job (`consumers:`) |
| The auto-flip mode reads another repository (the owning repo of a brief) under the job token | row 7. The read lands in `partial`, which forge-neutral/18 must route to custody or could-not-check; that routing is 18's concern, named in `consumers:` so 18's author sees it |
| The token leaks into output, a log line or the envelope | rows 2, 10 |
| The ambient-token guard is satisfied by an unlisted variable name, hiding the new read | row 12 |
| The guard tests are weakened instead of extended | rows 11, 19; Review reads the test diff |
| This brief moves statusgen sites or edits a workflow ahead of forge-neutral/18 | row 14 |
| The job's `permissions:` block is widened later, so the server-side layer weakens | row 13 at this head only; a later widening is a workflow change that review must catch |
| An adopter's job token is write-scoped, so the server-side layer is absent there | **no row here**: stated in `facts:` and the SPOF note, and handed to 18 (a read-only block on each scaffolded job that hands the token to `deskread`, with its own row; the release download and the `regen` job keep their scopes; `consumers:`) |
| GitHub changes its token-prefix scheme | **no row**. Review-only: the prefix fact is the vendor's, cited in `sources:` |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

### Non-implementer verifier run (evidence-only) — **VERIFY: PASS** on behaviour, held for the human gate: 18/20 rows pass by hand, row 1 has no single all-green run (out-of-diff flake/timeout), row 16 could-not-check, witness 3/20 on darwin — 2026-10-11 claude-opus-5-5-verifier

Target: medici-finance/assay merged main @ a4bc0c0cfe0634bef4a4c52c1b7078f1b3f7fd3c (equal to the remote main head at run time, checked with ls-remote). The implementing change is #2377 (squash 1e4fead60abd). Runner: claude-opus-5-5, a verify-desk dispatch, not the implementer. Detached worktree, clean before the run; this section and the witness table below are the only edits. Host: darwin/arm64, go1.27.1, git 2.56.0. KUBECONFIG=/dev/null, GOFLAGS=-count=1, and TMPDIR set to a short scratch directory outside the tree for every row. No live forge or cluster was used.

**gate: human + sensitive-data: yes.** These rows were run for Evidence only. This brief is never flip-eligible by a model, the status stays implemented, and the flip belongs to the human.

Attestation binding (from the admission check, repeated after this edit): run d8be1a8902cbb89d30e0bc39b46b6bc483c94f98d5068b975e738ae3866774a7, source a4bc0c0cfe0634bef4a4c52c1b7078f1b3f7fd3c, model claude-opus-5-5, tier any, issue #2528. The Verification-Attestation line under the witness table carries the same binding.

| # | Command (abridged; the full text is in Verify) | Expect | Observed | Date · runner |
|---|---|---|---|---|
| 1 | build + vet + go test ./... in tools/desk | exit 0 | **no single all-green run.** Build and vet exit 0 every time. go test ./... exit 1 in all four runs, each time in a package outside this brief's diff: (a) ambient shell env: 7 packages red on host-environment causes (unix-socket path too long under a long TMPDIR, an advisory lock held by a live cell on the host, a scanner positive control tripped by the scratch path's name); (b) env -i, default TMPDIR: 104 ok, cmd/cellctl red (TestDeskdCustodyOverridesCachedOperatorRosterAndRestores fails a Getwd comparison across the macOS temp-dir symlink, then leaks its cwd into later tests); (c) env -i, short TMPDIR: 104 ok, internal/deskkit red on one subtest, TestGuardStopFlags "HEARTBEAT exactly at boundary → not stale" (`HEARTBEAT stale (age 24h0m0s > 24h0m0s)`), which passed 5/5 in an isolated re-run with -count=5; (d) same env as (c): 104 ok, cmd/deskwt hit the 10m package timeout in TestRoleInitNonGitHubOriginHostRefusedBeforeMint at a host load average of about 80; deskwt passed in runs a, b and c (307 s to 518 s). cmd/deskread was ok in all four runs, internal/deskkit in runs b and d, and every package passed in at least one run | 2026-10-11 · claude-opus-5-5 |
| 2 | TestCITransportRefusedWithoutFlag | exit 0, PASS | exit 0, `--- PASS: TestCITransportRefusedWithoutFlag` | 2026-10-11 · claude-opus-5-5 |
| 3 | TestCITransportRefusedOutsideCI | exit 0, PASS | exit 0, `--- PASS: TestCITransportRefusedOutsideCI`. Subtests: actions unset/false, run_id empty and not numeric, repository empty, malformed, bad charset and dot-segment, fork-triggered event | 2026-10-11 · claude-opus-5-5 |
| 4 | TestCITransportRefusesWriteMethods (deskkit) + TestCITransportRefusesUnlistedKind (deskread) | exit 0, both PASS | exit 0, both `--- PASS:` lines | 2026-10-11 · claude-opus-5-5 |
| 5 | TestReadOnlyForgeRefusesEveryWriteMethod | exit 0, PASS | exit 0, `--- PASS: TestReadOnlyForgeRefusesEveryWriteMethod` | 2026-10-11 · claude-opus-5-5 |
| 6 | TestCITransportRefusesNonInstallationToken | exit 0, PASS | exit 0, `--- PASS: TestCITransportRefusesNonInstallationToken` | 2026-10-11 · claude-opus-5-5 |
| 7 | TestCITransportBindsJobRepository | exit 0, PASS | exit 0, `--- PASS: TestCITransportBindsJobRepository` | 2026-10-11 · claude-opus-5-5 |
| 8 | TestCITransportFlagWithoutTokenRefused + TestCITransportPinsAPIBase | exit 0, both PASS | exit 0, both `--- PASS:` lines | 2026-10-11 · claude-opus-5-5 |
| 9 | TestCustodyPathUnchangedByCITransport | exit 0, PASS | exit 0, `--- PASS: TestCustodyPathUnchangedByCITransport` | 2026-10-11 · claude-opus-5-5 |
| 10 | TestCITransportRecordsIdentityNotToken | exit 0, PASS | exit 0, `--- PASS: TestCITransportRecordsIdentityNotToken` | 2026-10-11 · claude-opus-5-5 |
| 11 | the four ambient-token / construction-site / surface / outbound guards | exit 0, four PASS | exit 0, PASS for TestNoAmbientEnvTokenRead, TestForgeSingleConstructionSite, TestForgeSurfaceUnchangedByDeskread and TestOutboundForgeWrapsEveryWriteMethod | 2026-10-11 · claude-opus-5-5 |
| 12 | grep for the ceiling line and the variable count | ceiling line, count ≥ 1 | exit 0, `68:const ambientTokenReadCeiling = 5`, then `1` | 2026-10-11 · claude-opus-5-5 |
| 13 | awk over the statusgen workflow's two job permission blocks | both jobs print, all lines `read` | exit 0, `corroborate: contents: read`, `corroborate: pull-requests: read`, `model-autoflip: contents: read` | 2026-10-11 · claude-opus-5-5 |
| 14 | diff count under statusgen and .github/workflows vs freshly fetched main | `0` | exit 0, `0`. At merged main this is trivially 0 (FETCH_HEAD = HEAD), so the implementing squash was also checked: its diff against its parent touches 0 files under those paths | 2026-10-11 · claude-opus-5-5 |
| 15 | build statusgen, then --lint | exit 0, LINT: PASS | exit 0, `LINT: PASS` (data-quality NOTICEs only, none on this stream) | 2026-10-11 · claude-opus-5-5 |
| 16 | statusgen --consumers --brief forge-neutral/34 against the merge base | exit 0 | **could-not-check**, exit 2: `COULD-NOT-CHECK: assay:assay:forge-neutral:34 is not in the diff against a4bc0c0…, so this run carries no evidence about its claims — no entry was corroborated and none was disproved.` A re-run at the implementing squash against its parent also exits 2 with COULD-NOT-CHECK, because that diff does not touch this brief file. Manual dereference of the two fixed-here claims: forge-neutral/18's depends lists forge-neutral/34, and the stream index carries the critical-path line `34 → 18`. Nothing was disproved | 2026-10-11 · claude-opus-5-5 |
| 17 | TestCITransportToolClass | exit 0, PASS | exit 0, `--- PASS: TestCITransportToolClass` | 2026-10-11 · claude-opus-5-5 |
| 18 | TestCITransportActivatesWithEnvRoster | exit 0, PASS | exit 0, `--- PASS: TestCITransportActivatesWithEnvRoster` | 2026-10-11 · claude-opus-5-5 |
| 19 | TestCITokenConstructorConfined | exit 0, PASS | exit 0, `--- PASS: TestCITokenConstructorConfined` | 2026-10-11 · claude-opus-5-5 |
| 20 | TestEveryActingMainPassesFalse + TestActingMainGuardRefusesUnlistedTrueBranch | exit 0, both PASS | exit 0, both `--- PASS:` lines | 2026-10-11 · claude-opus-5-5 |

**Execution witness** (statusgen verifyrun --brief, non-dry, exit 2): rows 12, 13 and 14 pass. The 17 check:ci rows record could-not-run, because this darwin host has no network-off sandbox (#1800). The witness rows below are verbatim.

Code spot-check (read, not run): the read-only decorator holds its inner forge in a named field, not an embedded one (readonlyforge.go:35-37), and asserts it implements Forge at :39. Every write method refuses with the read-only text at :31, and only the read methods delegate. The constructor checks run in this order: token shape, slug validity, case-insensitive repository binding, GitHub only, then API base.

Risk-bearing values, enumerated over the diff's constants and ranked by blast radius (credential destination first):
1. ciTokenAPIBase (empty in production) @ tools/desk/internal/deskkit/forgeresolve.go:784, resolved at :833 to GitHubAPIBase = "https://api.github.com" @ tools/desk/internal/deskkit/forge.go:37
2. ciTokenPrefix = "ghs_" @ tools/desk/internal/deskkit/forgeresolve.go:796, mirrored in deskread @ tools/desk/cmd/deskread/ci.go:95
3. ciTransportKinds = {issues, trust, comments} @ tools/desk/cmd/deskread/main.go:213
4. ambientTokenReadCeiling = 5 @ tools/desk/internal/deskkit/ambienttoken_guard_test.go:68, with the variable in the guarded set at :41
5. event refusal "pull_request_target" @ tools/desk/cmd/deskread/ci.go:92
6. names only: ciTokenEnv = "DESKREAD_CI_WORKFLOW_TOKEN" @ ci.go:28 and ciWorkflowTokenFlag = "--ci-workflow-token" @ ci.go:25 (reversible, no derivation needed)

RISK-VALUE: DERIVED — ciTokenAPIBase = "" → "https://api.github.com" @ tools/desk/internal/deskkit/forgeresolve.go:784/:833 — the job token can only go to the public GitHub API host. No environment variable or flag sets the base: the only setter is a test seam, which row 19 proves no non-test file calls, and row 8 proves that GITHUB_API_URL naming a second server gets zero requests.
RISK-VALUE: DERIVED — ciTokenPrefix = "ghs_" @ tools/desk/internal/deskkit/forgeresolve.go:796 — "ghs_" is GitHub's documented prefix for App installation tokens, which is what a workflow's job token is. It refuses personal (ghp_, github_pat_), OAuth (gho_) and user-to-server (ghu_) tokens, which row 6 shows at both levels. It also admits any App installation token, a residual the brief names: the shape check stops only a personal or OAuth token.
RISK-VALUE: DERIVED — ciTransportKinds = {issues, trust, comments} @ tools/desk/cmd/deskread/main.go:213 — exactly the three read kinds the brief opens the set with. Widening the set is forge-neutral/18's job, one reviewed entry per kind (see consumers). Row 4 proves an unlisted kind is refused.
RISK-VALUE: DERIVED — ambientTokenReadCeiling 4 → 5 @ tools/desk/internal/deskkit/ambienttoken_guard_test.go:68 — one new permit for the one function that reads the dedicated variable. The Human decision names this relaxation explicitly ("grows from 4 entries to 5"). A verifier cannot ratify it; its acceptance belongs to the human gate (design: DR-forge-neutral-34).

Findings for the desk (none in this brief's deliverables):
- Row 1 cannot reach exit 0 on a darwin host under load, because of tests outside this diff: the cellctl temp-dir-symlink test that leaks its cwd, the deskkit heartbeat-boundary timing flake, and the deskwt package exceeding the default 10m timeout under load.
- Row 16's instrument always returns could-not-check when the implementing diff does not include the brief file, so no fixed-here claim can be corroborated mechanically after merge.

statusgen verifyrun witness rows (verbatim):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./cmd/deskread/ ./internal/deskkit/ && go test ./...` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportRefusedWithoutFlag$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r2.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusedWithoutFlag' "${TMPDIR:-/tmp}/b34-r2.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportRefusedOutsideCI$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r3.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusedOutsideCI' "${TMPDIR:-/tmp}/b34-r3.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCITransportRefusesWriteMethods$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r4a.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusesWriteMethods' "${TMPDIR:-/tmp}/b34-r4a.out" && go test ./cmd/deskread/ -run '^TestCITransportRefusesUnlistedKind$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r4b.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusesUnlistedKind' "${TMPDIR:-/tmp}/b34-r4b.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestReadOnlyForgeRefusesEveryWriteMethod$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r5.out" 2>&1 && grep -F -e '--- PASS: TestReadOnlyForgeRefusesEveryWriteMethod' "${TMPDIR:-/tmp}/b34-r5.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportRefusesNonInstallationToken$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r6.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRefusesNonInstallationToken' "${TMPDIR:-/tmp}/b34-r6.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportBindsJobRepository$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r7.out" 2>&1 && grep -F -e '--- PASS: TestCITransportBindsJobRepository' "${TMPDIR:-/tmp}/b34-r7.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportFlagWithoutTokenRefused$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r8a.out" 2>&1 && grep -F -e '--- PASS: TestCITransportFlagWithoutTokenRefused' "${TMPDIR:-/tmp}/b34-r8a.out" && go test ./internal/deskkit/ -run '^TestCITransportPinsAPIBase$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r8b.out" 2>&1 && grep -F -e '--- PASS: TestCITransportPinsAPIBase' "${TMPDIR:-/tmp}/b34-r8b.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCustodyPathUnchangedByCITransport$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r9.out" 2>&1 && grep -F -e '--- PASS: TestCustodyPathUnchangedByCITransport' "${TMPDIR:-/tmp}/b34-r9.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportRecordsIdentityNotToken$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r10.out" 2>&1 && grep -F -e '--- PASS: TestCITransportRecordsIdentityNotToken' "${TMPDIR:-/tmp}/b34-r10.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestNoAmbientEnvTokenRead$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r11a.out" 2>&1 && grep -F -e '--- PASS: TestNoAmbientEnvTokenRead' "${TMPDIR:-/tmp}/b34-r11a.out" && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r11b.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b34-r11b.out" && go test ./internal/deskkit/ -run '^TestForgeSurfaceUnchangedByDeskread$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r11c.out" 2>&1 && grep -F -e '--- PASS: TestForgeSurfaceUnchangedByDeskread' "${TMPDIR:-/tmp}/b34-r11c.out" && go test ./internal/deskkit/ -run '^TestOutboundForgeWrapsEveryWriteMethod$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r11d.out" 2>&1 && grep -F -e '--- PASS: TestOutboundForgeWrapsEveryWriteMethod' "${TMPDIR:-/tmp}/b34-r11d.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 12 | `grep -n -E 'ambientTokenReadCeiling = 5' tools/desk/internal/deskkit/ambienttoken_guard_test.go && grep -c -F '"DESKREAD_CI_WORKFLOW_TOKEN"' tools/desk/internal/deskkit/ambienttoken_guard_test.go` | pass exit=0 | sha256:a40a46bc9267 | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 13 | `awk '/^  [A-Za-z0-9_-]+:[ \t]*$/{j=""; p=0} /^  (corroborate\|model-autoflip):$/{j=$1} j && /^    permissions:/{p=1; next} p && /^      [a-z-]+:/{print j, $0; next} p && !/^      /{p=0}' .github/workflows/assay-statusgen.yml > "${TMPDIR:-/tmp}/b34-r13.out" && grep -q '^corroborate: ' "${TMPDIR:-/tmp}/b34-r13.out" && grep -q '^model-autoflip: ' "${TMPDIR:-/tmp}/b34-r13.out" && ! grep -v ': read$' "${TMPDIR:-/tmp}/b34-r13.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 14 | `git fetch -q origin main && git diff --name-only "$(git merge-base FETCH_HEAD HEAD)" HEAD -- statusgen .github/workflows \| wc -l` | pass exit=0 | sha256:4eff2db4bada | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd statusgen && go build -o "${TMPDIR:-/tmp}/b34-statusgen" . && cd .. && "${TMPDIR:-/tmp}/b34-statusgen" --root . --lint` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 16 | `git fetch -q origin main && "${TMPDIR:-/tmp}/b34-statusgen" --root . --consumers --brief forge-neutral/34 --base "$(git merge-base FETCH_HEAD HEAD)"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportToolClass$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r17.out" 2>&1 && grep -F -e '--- PASS: TestCITransportToolClass' "${TMPDIR:-/tmp}/b34-r17.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 18 | `cd tools/desk && go test ./cmd/deskread/ -run '^TestCITransportActivatesWithEnvRoster$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r18.out" 2>&1 && grep -F -e '--- PASS: TestCITransportActivatesWithEnvRoster' "${TMPDIR:-/tmp}/b34-r18.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCITokenConstructorConfined$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r19.out" 2>&1 && grep -F -e '--- PASS: TestCITokenConstructorConfined' "${TMPDIR:-/tmp}/b34-r19.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestEveryActingMainPassesFalse$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r20a.out" 2>&1 && grep -F -e '--- PASS: TestEveryActingMainPassesFalse' "${TMPDIR:-/tmp}/b34-r20a.out" && go test ./internal/deskkit/ -run '^TestActingMainGuardRefusesUnlistedTrueBranch$' -count=1 -v > "${TMPDIR:-/tmp}/b34-r20b.out" 2>&1 && grep -F -e '--- PASS: TestActingMainGuardRefusesUnlistedTrueBranch' "${TMPDIR:-/tmp}/b34-r20b.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ a4bc0c0cfe06 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#2528 run=d8be1a8902cbb89d30e0bc39b46b6bc483c94f98d5068b975e738ae3866774a7 source=a4bc0c0cfe0634bef4a4c52c1b7078f1b3f7fd3c brief=docs/streams/forge-neutral/brief-34-deskread-ci-workflow-token-transport.md model=claude-opus-5-5 tier=any


## Review

Gate: human (from frontmatter; sensitive-data: yes). The human decision above, tracked on
#2315, is ratified before dispatch, and an approved design record (`design: DR-forge-neutral-34`)
is added to this brief's frontmatter from that ratification, as the design-approval gate
requires before the brief can move to in-progress.

A reviewer of this core change answers both questions in the verdict:
1. What is the single control between a forged environment and a read under the wrong
   credential, and is it acceptable? (Expected answer: against a deliberate forger, the
   read-only decorator with the closed `ciTransportKinds` read-kind set; the shape check stops
   only a personal or OAuth token; the CI check, the repository binding and the server-side job scope defend honest CI,
   not a forger. Acceptable because the residual is reads under a token the forger already
   holds.)
2. Does any Verify row prove a lower layer catches the fault with the upper layer bypassed?
   (Expected: rows 3, 4, 6, 7 and 8 each satisfy every other layer and assert their own refusal
   tag; rows 6 and 7 also call the constructor directly with `deskread` bypassed, so they prove
   its token-shape and repository checks, not the read-kind check, which only `deskread` runs;
   rows 4 and 5 prove the decorator refuses writes however the forge was reached, row 4 with
   valid arguments against a real backend and row 5 with a recording inner forge, so a
   delegating write is observed (M1, M1b).)

The reviewer also confirms from the diff that no file under `statusgen/` or
`.github/workflows/` changed, and that `TestForgeSurfaceUnchangedByDeskread`'s `want` list is
unedited.
