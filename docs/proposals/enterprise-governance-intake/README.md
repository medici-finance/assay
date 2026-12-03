# Enterprise governance intake: posture export, compatibility matrix, repository authorization and review playbook

Issue: #8304

**Status:** draft — a spec for owner review. It grants no implementation authority.

This document changes no code, command, gate, schema, configuration, allow-list or pin. It
settles the outcomes and boundaries for four separately briefable parts, lists the decisions
that remain with the owner, and proposes milestones. Briefs come after the owner approves it,
under the spec lifecycle in `spec/lifecycle-v1.md` §8.

Every citation below was read at public Assay commit
`7e38536815113179c656d63bacc1a1cfe31f403a` (main, 2026-12-03). Line numbers refer to that
commit. Main at `d68ece1cad4c6798ce3a1f0c094890c4d8d23859` changes only the top-level
`README.md` since then, so every cited code line is the same there. Anything not read in code
or tested is marked **unverified** or listed as an open item; it is never stated as fact.

## 1. Problem and scope

An adopting organization that takes Assay through internal AI, privacy, legal, open-source and
security reviews answers the same questions each time, by hand, from source files and runbooks
(#8304). Four pieces of work would shorten that:

| Part | What it delivers | Kind | Risk |
|---|---|---|---|
| A | A secret-free **posture export** of one cell's live configuration, for the adopter's internal review; every write a run can make is named (§3.2) | new reporting command + tests | medium: an export that could leak configuration, and an optional forge read-back that mints a credential |
| B | One **compatibility matrix** across forge and edition, runtime and harness | document + lint test | low |
| C | An optional **repository authorization binding** enforced by `deskroster preflight` | new fail-closed gate | **security-bearing, human-gated** |
| D | An **enterprise AI review playbook** mapping six recurring questions to mechanisms | document | low |

The intake triage on #8304 fixed the constraints this spec carries: every posture field comes
from a live read or says could-not-check; the no-secret rule is tested, not best effort; the
matrix is one document that #8295 and #8300 update; the authorization gate is off by default and
refuses on an expired or unreadable record; the playbook links #8296, #8299 and #8301 and follows
them.

**Out of scope.** The work owned by the overlapping issues is cited here, never restated or
redone:

| Issue / PR | Owns | How this spec uses it |
|---|---|---|
| #8295 | harness support in container and k8s cells | updates matrix rows (part B) |
| #8296, draft PR #8310 | autonomy and human-gate control matrix (`docs/autonomy-control-matrix.md`, not yet on main) | the posture export reports the state of the surfaces it lists (part A); the playbook links it (part D) |
| #8298 | network egress reference | the playbook links it for "where does data go" (part D) |
| #8299 | data inventory and personal-data minimization | privacy check for part C's record; the playbook links it (part D) |
| #8300 | GitLab status contradictions and version floor | updates matrix rows (part B) |
| #8301 | AI governance fact sheet and SBOM coverage | the playbook links it (part D) |
| #8292, draft PR #8309 | CLI telemetry posture; found the default `assay.guide` icon fetch | an open item in part D |
| #8294, draft PR #8311 | GitLab credential custody in containers | matrix rows for GitLab on container and k8s stay `unsupported` until it lands (part B) |

**Success, observable.** An adopter attaches one posture JSON document and one matrix link to
an internal review instead of hand-written claims; a cell whose operator turns the authorization
policy on cannot start desk work on a repository with no current approval record.

## 2. Current behaviour (observed at the pinned commit)

- **Preflight.** `deskroster preflight` is a pure read with six named checks, each answering
  checked-clean, checked-failed, could-not-check or not-applicable; any checked-failed or
  could-not-check result fails the whole pass with exit 6
  (`tools/desk/cmd/deskroster/preflight.go:23-67`; check names at
  `tools/desk/internal/deskkit/preflight.go:123-128`). A seventh check, `run-prerequisites`, is
  appended only when a caller asks for it (`tools/desk/internal/deskkit/preflight.go:129-132`).
  `deskroster` has no `check` subcommand (`tools/desk/cmd/deskroster/main.go:140-161`); the
  check verb is `cellctl check`.
- **Cell check.** `cellctl check` prints `ok`, `MISS`, `n/a`, `warn` and `?` (could-not-check)
  rows; a `?` row never closes "all preconditions met" (`tools/desk/cmd/cellctl/check.go:15-51`,
  `cmdCheck` at line 54). Its output is human-readable rows, not a schema.
- **Write scope.** `ASSAY_ALLOWED_REPOS` is the write-authorisation set, entries
  `owner/name[:ci|:no-ci][:public|:private|:internal]` or a bare `owner/*` pattern
  (`tools/desk/internal/deskkit/rosterconfig.go:95-101`). `deskroster repos` prints it beside
  the scan scope and the topology set (`tools/desk/cmd/deskroster/sets.go:33-56`). An empty set
  reads as "reads are COULD-NOT-CHECK, writes REFUSE" in the config echo
  (`tools/desk/internal/deskkit/rosterconfig.go:2195-2212`).
- **Config echo.** Trust-deciding tools echo the effective configuration once per run
  (`tools/desk/internal/deskkit/configecho.go:1-68`). The default is one line with a sha256
  digest. The full block prints instead when the configuration carries a problem, an
  unrecognised key or a NOTICE; when the run is in CI; when `ASSAY_CONFIG_ECHO` holds any value
  other than `compact`; when the digest differs from the last recorded one; or when that record
  cannot be read, as on the first run in a config home (`configecho.go:11-28`, `252-271`). So
  in CI the full block prints even on an unchanged configuration. Inside a `go test` binary it
  always prints the full block (`configecho.go:48-51`, `260-261`). `cellctl` writes this echo
  to stderr from its pre-run hook (`tools/desk/cmd/cellctl/cobra.go:476-487`, which calls
  `echoEffectiveConfig`, `main.go:85-91`). Two cases skip that hook's echo: a verb annotated
  `noEcho` (`cobra.go:266`, `481-483`; set at `cobra.go:510`, `cobra.go:550`, `hotfix.go:70`
  and `kube_compat_preparation.go:13`), and `deskd`, which echoes later, inside the selected
  cell's custody (`cobra.go:484-487`). The full block (`EffectiveConfigLines`,
  `rosterconfig.go:2100`) prints roster values verbatim. Among them are the trusted logins, the
  human-name login map, the OS-user login map and the GitLab session and role commit emails
  (`rosterconfig.go:2228`, `2237`, `2238`, `2253`, `2256`), which are personal data under
  #8299. It also prints operator configuration: the write and scan sets, repo aliases, repo
  forges and callout settings (`rosterconfig.go:2235-2248`). The compact line carries only
  counts and a digest (`configecho.go:226-238`). The echo records the digest it showed in a
  state file in the config home only when the full block was due on the stateful path and was
  written without error (`configecho.go:166-185`).
- **Extension keys.** An invalid roster extension key does not refuse the configuration; it
  deactivates the components that require it (`tools/desk/internal/deskkit/rosterconfig.go:919-931`).
  That is fail-open for a gate, and part C must not reuse it (§5.3).
- **Topology.** `topology.yaml` is never read at run time by the shipped binaries; consumers carry
  a compiled derivation diffed by `TestTopologyValuesMatchSource` (`topology.yaml:26-44`). It
  carries no secrets and no credential locations (`topology.yaml:48`).
- **Forge read-back.** `repohardenguard` reads a repository's live hardening settings under the
  fixed read-only `auditor` identity and reports checked-ok, checked-wrong or could-not-check per
  row (`tools/desk/cmd/repohardenguard/main.go:1-37`, `forge.go:12-111`). Its default checklist
  path `docs/repo-hardening-checklist.md` (`main.go:66`) is **not present in the public tree**; an
  adopter supplies one with `--checklist`. GitLab edition-gated reads degrade to `not available`
  or could-not-check (`tools/desk/internal/deskkit/forge.go:1437-1459`,
  `tools/desk/internal/deskkit/forge_gitlab.go:1615-1647`).
- **The forge read-back mints a credential.** The reader is GET-only against the forge, but on
  a GitHub-resolved repo it first mints the `auditor` App installation token in-process
  (`tools/desk/cmd/repohardenguard/forge.go:38-54`, `81-101`). The call chain is
  `deskkit.GitHubRoleToken`, then `RoleTokenForOwner`
  (`tools/desk/internal/deskkit/roletoken.go:390-435`), then `providerMint`
  (`tools/desk/internal/deskkit/credentialprovider.go:196-229`). That mint writes two
  things into the operator's config home: the cached installation token file, whose path the
  minter returns and `RoleTokenForOwner` reads back (`roletoken.go:406-424`), and an audit row
  appended to the audit ledger (`credentialprovider.go:210-217`; `deskkit.Log`,
  `audit.go:308-314`). A reuse of a valid cached token writes no audit row
  (`credentialprovider.go:197-199`). A refused mint, for example with no App ID, still writes
  its audit row (`credentialprovider.go:218-221`). The `auditor` App's private key comes from
  `<PREFIX>_PEM` or from `<app-name>.pem` on the App-credential search path
  (`credentialprovider.go:43-70`, `79-106`). A cell's configuration does not provision that key
  today. With no minted token the reader refuses and never falls back to an ambient forge
  identity (`forge.go:48-51`).
- **Runtime and harness values.** Cell kinds are `k8s`, `house`, `container`, `scrubbed`;
  harnesses are `claude`, `codex`, `cursor` (`tools/desk/cmd/cellctl/cell.go:29-31`,
  validated at lines 558 and 594-596). Code restrictions: Cursor requires a house cell
  (`tools/desk/cmd/cellctl/cursor.go:72-74`, also `cell.go:599`, `desk.go:110`); model policy
  requires a house or k8s cell (`check.go:76`); host comms and cadence require a house cell
  (`comms.go:73`, `comms_init.go:45`, `cadence.go:37`). No `agy` or `gemini` harness exists.
- **Telemetry switches.** `ASSAY_TELEMETRY` (`perfdata/consent.go:17`, `perfrec/perfrec.go:47`),
  `ASSAY_PERFDATA_PROFILE` (`perfdata/consent.go:20`) and `ASSAY_PERF_PROFILE`
  (`tools/desk/cmd/cellctl/envkeys.go:296`). The cellctl env-key registry is held complete by
  `TestEnvKeyRegistryIsComplete` (`envkeys.go:1-17`).
- **Existing redaction is pattern scrubbing.** The deskkit redactors are tested per shape
  (`TestScrubRedactsEveryTransportShape`, `tools/desk/internal/deskkit/trace_test.go:310-312`).
  That is a deny-list: it removes shapes it knows. Part A needs the opposite, an allow-list.

**Quality evidence.** No complexity or churn measurement was taken for this spec
(could-not-check). The relevant seams are `deskkit/preflight.go` (part C adds one check beside
six) and `cellctl` (part A adds one verb). Neither part needs a refactor first.

## 3. Part A: posture export

### 3.1 Owner command

**Proposed:** a new reporting verb on `cellctl`, `cellctl posture <cell> --json`. No new binary.
`cellctl` already owns the cell reads the export needs (kind, harness, model policy, telemetry
pass-through, `cell.env`) and already reads the roster write set (`check.go:551`). The forge
read-back is composed from `repohardenguard`'s existing reader under the `auditor` identity, not a
second reader. That reader mints a credential (§2), so whether and how a posture run may use it
is open decision **D9**, and its writes are named in §3.2. `deskroster` owns roster sets and preflight, not cell configuration; putting the
export there would make it read `cell.env`, which it does not do today. The alternatives are
decision **D1** (§8).

### 3.2 Behaviour

- **Writes, named.** The verb is not read-only, and this spec does not call it that. It writes
  nothing to the cell, the roster or the forge. Two records in the operator's config home can
  still be written during a run:
  1. **The P3 echo's digest record** (`configecho.go:166-185`), written only when the full
     block was due on the stateful path. Every `cellctl` verb that echoes shares it; the
     posture verb adds nothing to it.
  2. **The `auditor` credential mint, only if the forge read-back runs.** Reading
     `forge[].capabilities` through `repohardenguard`'s reader mints the `auditor` App
     installation token in-process. That writes the cached token file and an audit-ledger row
     (§2; `forge.go:81-101`, `roletoken.go:390-435`, `credentialprovider.go:196-229`). A refused
     mint also writes its audit row. The verb never prints, stores or forwards the token.
- **Forge read-back is off unless decided otherwise (D9).** Where the `auditor` key is held for a
  posture run is an open decision for the human driver (**D9**, §8). This spec does not settle
  it. Whatever D9 rules, two things hold. First, with no `auditor` key present, every
  `forge[].capabilities` row reads `could-not-check` and the run exits 6 (AC-2); the reader
  never falls back to another identity (`forge.go:48-51`). Second, until D9 is ruled the
  brief's default is that the verb does not call the reader at all: those rows read
  `could-not-check` with reason `forge-readback-off`, and no mint is attempted, so no token
  file or audit row is written.
- **The P3 config echo is unchanged and out of the export.** `posture` is not annotated
  `noEcho`, so the `cellctl` pre-run hook writes the P3 config echo to **stderr** before the
  verb starts (`cobra.go:476-487`; `noEcho` verbs and `deskd` are the exceptions, §2). The verb
  does not suppress, bypass or alter it, and this spec adds no exemption to P3. That echo is
  the compact digest line or the full block under the conditions in §2, and the full block
  names logins, login maps and commit emails. **The posture document is stdout only.** stderr
  is not part of the export. The no-secret rule (§3.4) covers stdout in full and, on stderr,
  everything except the one P3 echo block at its head. Whether the posture verb should instead
  suppress or reduce the echo is decision **D8** (§8).
- **Audience: internal only.** The posture document names the adopter's repository slugs,
  private and internal ones included, its provider host names and its forge settings. It is
  meant for the adopter's own internal review. It is not a public attachment, and the schema
  marks it so (a fixed `"audience": "internal"` leaf).
- **Live or could-not-check.** Every field is a value read at run time or the literal state
  `could-not-check` with a fixed reason token. A field never falls back to a compiled default.
  A key that is legitimately unset reads `unset`, which is a read result, not a default.
- **Deterministic.** The same inputs give byte-identical output: object keys in schema order,
  arrays sorted, no wall-clock field, no host name, no absolute path. The reader records when it
  ran, outside the document.
- **Versioned schema.** `schemas/posture-v1.json`, `"schema": "posture-v1"` as the first key.
  The shape follows the extensible JSON contract proposal
  (`docs/proposals/non-ci-architecture/29-extensible-json-contracts.md`) where that has shipped;
  otherwise a plain versioned schema with a reader-first rule for v2.
- **Exit codes** follow the deskkit convention: 0 every field read; 6 at least one field
  could-not-check (the document is still printed, complete, with those fields marked); 5 refused
  (bad flags, unknown cell).

### 3.3 Field list

Each field names its source. "Enum" means the value is one of a fixed list in the schema.

| Field | Source (live read) | Value shape |
|---|---|---|
| `cell.kind` | `cell.env` `CELL_KIND` | enum `k8s`/`house`/`container`/`scrubbed` |
| `cell.harness` | `cell.env` `CELL_HARNESS` | enum `claude`/`codex`/`cursor` |
| `model.policy` | `cellModelPolicy` (`provider_defaults.go:162`): a loaded policy, or nil for legacy behaviour; a load error is could-not-check | enum `present`/`legacy`/`could-not-check` |
| `model.policy_digest` | `ModelPolicy.SHA256` (`cellctl/policy.go:84`, set at `policy.go:225`) | `sha256:` + 64 lower hex; `unset` when `model.policy` is `legacy` |
| `model.pins[]` | the loaded policy's tier models (`PolicyTier.Model`, `policy.go:52-56`) | model ids matching a fixed id pattern |
| `audience` | fixed by the schema | the literal `internal` (§3.2) |
| `provider.host` | `CELL_PROVIDER_<NAME>_BASE_URL` (`cellctl/envkeys.go:395-400`), read the way `providerCredential` reads it (`cellctl/provider.go:88`). The verb parses the host only. It never reads `CELL_PROVIDER_<NAME>_TOKEN_ENV` or the variable that key names, so it never calls `providerCredential`, which reads that token (`provider.go:89`, `98`) | DNS host name only: no scheme user-info, path, query or port beyond a number |
| `forge[].repo` | `ASSAY_ALLOWED_REPOS` entries | `owner/name` or `owner/*` slug pattern |
| `forge[].backend` | forge resolution per repo | enum `github`/`gitlab` |
| `forge[].capabilities` | `repohardenguard` rows under `auditor`, only when the forge read-back runs (§3.2, D9); otherwise every row reads `could-not-check` | per row: enum `checked-ok`/`checked-wrong`/`not-available`/`could-not-check` |
| `scope.write`, `scope.scan` | `deskroster repos` sets | slug lists |
| `trust.counts` | roster | integers (humans, bots, roles). **Never logins** |
| `autonomy[]` | one entry per surface listed by #8296's matrix | enum `off`/`on`/`could-not-check`, plus the surface id |
| `telemetry` | `ASSAY_TELEMETRY`, `ASSAY_PERFDATA_PROFILE`, `ASSAY_PERF_PROFILE` | enum per key: `unset`/`armed`/a known profile name/`unrecognized` |
| `pins[]` | `.assay-versions` and image references | artifact id enum + `sha256:` 64-hex |
| `repo_authorization` | part C policy and records | enum `off`/`on`; per repo `current`/`expired`/`missing`/`unreadable`, expiry date. **No record ids** (D5) |

There is no model "mode" field. `ModelPolicy` has no mode (`policy.go:74-85`) and `cellctl` has
no pinned-versus-auto model setting to read, so the export reports only whether a policy is
loaded, its digest and its tier models. A mode field would first need a new policy key, which
is a change to the model-policy schema that its owner, `cellctl`'s model-policy loader
(`policy.go`), would have to add. This spec does not propose that key.

The autonomy list is not authored here. Each surface (Evidence auto-merge, the auto-approve lane,
`--auto-flip-model`, `comms:` mode, the deskd chat backend and the others #8310 lists) is read
where #8296's matrix says its setting lives. A surface whose setting lives on the forge (a
workflow file, a ruleset bypass) is read through the forge or reads could-not-check.

### 3.4 No-secret rule (tested)

**Requirement A-NS.** No byte of any secret-class input (item 2) appears in the posture
document (stdout). An emitted-by-design input appears only in the leaf the field list assigns
it. No byte of any input appears in any stderr line the verb writes. The one stderr content
outside the rule is the P3 config echo block that `cellctl` prints before the verb runs (§3.2).
It is named as a residual below. The rule is an **allow-list of emitted shapes**, never
redaction:

1. Every leaf in `posture-v1` is one of: a schema enum value, an integer, a `sha256:` + 64 lower
   hex digest, a repo slug matching the `ASSAY_ALLOWED_REPOS` grammar, a DNS host name, an ISO
   date, a model id matching a fixed pattern, or the literal `could-not-check`/`unset`. The schema
   has **no free-form string field**. A diagnostic string, an error message or a raw config value
   is never emitted; a reason is a fixed token.
2. **`TestPostureNoSecret`** (in `tools/desk/cmd/cellctl`) builds a fixture cell and plants a
   distinct canary value in **every** input. The inputs fall into two classes, and the test
   carries the classification as a table:
   - **Emitted by design.** An input whose value a field prints: `ASSAY_ALLOWED_REPOS` entries
     and the scan set (`forge[].repo`, `scope.write`, `scope.scan`), the policy's tier models
     (`model.pins[]`), the host of `CELL_PROVIDER_<NAME>_BASE_URL` (`provider.host`) and the
     `.assay-versions` digests (`pins[]`). Each gets a **shape-valid** canary: a valid slug, a
     valid model id, a valid host, a valid digest. The test asserts each one appears in its
     designated leaf and nowhere else on stdout.
   - **Secret class.** Every other input: every other key of `roster.env` and `cell.env`
     (logins, login maps and commit emails included), the provider catalogue, every process
     environment variable the verb reads, and every forge read-back fixture response body. It
     also covers credentials the verb must never read. The variable each
     `CELL_PROVIDER_<NAME>_TOKEN_ENV` names (`envkeys.go:395-400`) holds a canary token. So do
     the role credential fixtures: an `auditor` App key file on the fixture's App-credential
     search path, a `<PREFIX>_TOKEN` cached-token file, and the token file whose path a stub minter
     returns (`deskkit.SetRoleTokenMinter`, `roletoken.go:242-248`). The test asserts none of these
     canaries appears anywhere on stdout.
   - **Non-vacuity.** A canary that a loader refuses or does not apply turns its field into
     `could-not-check`, and the test would then pass without the emit path running. So the test
     asserts that the fixture configuration carries no problem, unrecognised key or NOTICE
     (`configecho.go:14-16`, `253`). It also asserts that every field the fixture feeds reads a
     value, never `could-not-check` or `unset`, and that every emitted-by-design canary was
     found in its leaf. If D9 keeps a forge read-back, this case turns it on against a stub
     forge and the stub minter, so `forge[].capabilities` is read too.
   - **stderr, positional.** The test captures **both** streams. On stderr it expects the P3
     echo as **one contiguous block at the head of stderr, before any verb output**, equal line
     for line to the fixture's `EffectiveConfigLines` (a test binary always prints the full
     block, `configecho.go:48-51`). It asserts that the block occurs exactly once, removes that
     one block only, and asserts that no canary appears in what remains. A later line that
     repeats an echo line, such as a forwarded child's stderr, is not removed, so a leak through
     it still fails the test.
   - **Registry-driven.** The test enumerates its inputs from the same registries the code reads
     (`TestEnvKeyRegistryIsComplete`'s table and the roster key list). A new input key with no
     canary and no class fails the test.
   A second case runs with the forge read-back off (§3.2). It asserts that the stub minter is
   never called and that no token file or audit row appears in the fixture config home.
3. **`TestPostureShapeAllowList`** validates every leaf of the fixture output against the
   allow-list above and fails on any leaf that matches no shape.
4. **Fail-first.** A committed mutation entry (the package's `<name>-mutations.json` convention,
   for example `tools/desk/cmd/cellctl/budget-mutations.json`) that
   makes one field echo its raw input must turn `TestPostureNoSecret` red. The brief quotes that
   red run.

Logins and personal names are not secrets but are personal data (#8299). The posture document
emits counts only. `ASSAY_HUMAN_LOGIN_MAP` and the trusted-login keys are secret-class inputs
in the canary test, so the test covers them on stdout.

**Residual, stated: the stderr echo.** The P3 echo on the same run's stderr prints the full block
under any condition listed in §2: a configuration problem, an unrecognised key or a NOTICE; a run
in CI; `ASSAY_CONFIG_ECHO` set to anything but `compact`; a changed digest; or a state record
that cannot be read (`configecho.go:11-28`, `252-271`). That block names the trusted logins, the
login maps and the GitLab commit emails verbatim, along with the write and scan sets, repo
aliases, repo forges and callout settings (§2). The posture export does not cover it. An
adopter attaches stdout only. A caller that captures stderr in a log keeps that data in the
log, as it does today for every other echoing `cellctl` verb. The compact form, a digest and
counts, prints only outside CI, on an unchanged configuration with a readable record and no
problem or NOTICE. Decision **D8** records the alternative of having the posture verb suppress
or reduce the echo.

## 4. Part B: compatibility matrix

### 4.1 One document

**Path:** `docs/compatibility-matrix.md`. It is the single support statement; #8295 and #8300 edit
its rows rather than adding a table elsewhere. `docs/docker.md`, `containers/k8s/README.md`,
`docs/adopting-assay-gitlab.md` and `docs/kubernetes-compatibility-qualification.md` link to it
and keep their procedures. The website copy is outside this repository; its update is a follow-up
the site owner schedules.

### 4.2 Axes and states

- **Forge and edition:** GitHub; GitLab Free/CE, Premium, Ultimate (self-managed and SaaS are
  separate rows where behaviour differs, `forge_gitlab.go:1615-1647`).
- **Runtime:** `house` (host), `container`, `k8s`, and `scrubbed` (the code's fourth kind,
  `cell.go:29`; the issue's three axes plus the one the code has).
- **Harness:** `claude`, `codex`, `cursor`. `agy` and `gemini` appear as `unsupported` rows until
  #8295 adds them to `harnessValues` (`cell.go:31`).
- **States (from #8304):** `supported`, `integration-built`, `core-lane with compensating
  controls`, `unsupported`.
- **Evidence column, every cell:** a test name, a `file:line` code location, or a cited doc
  section. A cell with none is marked `unverified` beside its state. `unverified` is an evidence
  marker, not a fifth state.

Cells the code already decides, as examples: Cursor on `k8s`, `container` or `scrubbed` is
`unsupported` (`cursor.go:72-74`); GitLab on `container` and `k8s` is `unsupported` until #8294's
custody design lands (`containers/entrypoint.sh` requires the App PEM, per #8311's analysis).

### 4.3 Kept current by lint

**Proposed:** hand-authored, lint-checked. The support state is a judgement backed by evidence and
cannot be generated from code, but a code restriction can be checked against it.
**`TestCompatMatrixMatchesCode`** (in `tools/desk/cmd/cellctl`) parses the matrix and fails when:

- a kind or harness in `kindValues`/`harnessValues` has no row, or a row names a value the code
  does not have (except rows explicitly marked `unsupported`);
- a cell claims anything other than `unsupported` for a combination the code refuses, found by
  calling the restriction functions (`cursorConfigurationError` and the house-only checks) for
  each combination rather than by matching strings;
- an evidence cell names a test or file that does not exist.

Generation is the alternative in decision **D3**.

## 5. Part C: repository authorization binding (security-bearing)

**This part adds a security gate. Its approval is human-gated.** Its briefs will be `gate: human`
and risk-gated, so before any of them moves from `todo` to `in-progress` the design-approval gate
in `spec/lifecycle-v1.md` §4.4 (lines 277-322) requires an approved `DR-<slug>` design-decision
record with a dated `human:<name>` `decided-by` stamp. **This spec asserts no ruling and authors
no record.** It is a design for the owner to rule on.

### 5.1 The record

An optional record per repository or per group pattern, held in operator configuration:

| Field | Shape | Rule |
|---|---|---|
| `match` | a repo slug or `owner/*`, same grammar as `ASSAY_ALLOWED_REPOS` | must also be in the write set |
| `approval-id` | opaque token, `[A-Za-z0-9._-]{1,64}` | the organization's own record id; never a URL |
| `approver-role` | short role token, `[a-z0-9-]{1,40}` | a role, never a person (§5.5) |
| `expires` | ISO date | evaluated as UTC end of day |

**Where it lives.** In the owner-only operator config home beside the roster, not in
`topology.yaml`: the shipped binaries do not read topology at run time (`topology.yaml:26-44`),
and a gate that needs the repository checkout to read its input fails open when run elsewhere.
The exact key or file name is decision **D4**.

### 5.2 The policy and the check

- A cell turns the gate on with a policy setting (the issue's `require-repo-authorization`).
  **Off by default.** With no policy set, preflight is unchanged: the new check is not appended,
  following the `run-prerequisites` precedent (`deskkit/preflight.go:129-132`). Exit code,
  summary line and verbose rows are byte-identical to today.
- With the policy on, `deskroster preflight` appends one check, `repo-authorization`, evaluated
  for the repo the preflight targets (`--repo`, or the one derived from the landing remote).
- **Fail closed.** Under the policy, each of these makes the check checked-failed or
  could-not-check, and so fails the pass with exit 6: no matching record; an expired record; an
  unreadable records source; a malformed record; a record whose `match` is outside the write set;
  an unrecognized policy value. It never warns and never degrades to a NOTICE.
- **Not the extension-key path.** An invalid extension key deactivates components rather than
  refusing (`rosterconfig.go:919-931`). The policy setting must refuse on an invalid value, so it
  is parsed as a trust-surface value (refusal on problem), not as an extension key.

### 5.3 What it does not cover (residual, stated)

- It gates **preflight**, which a desk runs before claiming work. It is not a per-write check on
  `IsAllowedRepo` call sites. Measured at the pinned commit with
  `git grep -n 'IsAllowedRepo(' -- 'tools/desk/*.go' ':!*_test.go'`, 62 lines in 45 Go
  files match. One is the definition (`tools/desk/internal/deskkit/config.go:154`), which
  leaves 61 call lines: 17 in `internal/deskkit` and 44 across 24 commands under
  `tools/desk/cmd`. The same grep without the `*.go` filter gives 65 lines in 47 files,
  because it also matches one line of `tools/desk/README.md` and two lines of a mutation
  script under `internal/deskkit/testdata`. A code comment at `rosterconfig.go:2206` says
  "~13"; that figure is stale. A tool run without preflight is not gated. Extending the gate to every write is decision
  **D6**.
- A record that expires during a running session is caught at the next preflight, not mid-run.
- It does not control which model endpoint receives repository context; that is the harness and
  provider configuration (part A reports it; #8298 lists the egress).

### 5.4 Blast radius and recovery

- **Misconfigured policy** (records file missing, unreadable or malformed): every desk role in
  that cell fails preflight with exit 6 and claims no work. No write is made, so nothing is half
  done. Other cells are unaffected: each has its own roster. The effect is a stopped cell, never
  a widened one.
- **Recovery:** the operator fixes or renews the record in the config home and reruns preflight.
  Turning the policy off is also an operator edit, and it removes a security control, so it is a
  human act recorded on the cell's tracker, never a desk action.
- **Diagnosis:** the check's detail names the repo and the reason token (`missing`, `expired`,
  `unreadable`, `malformed`, `out-of-scope`, `bad-policy`) and never prints the record contents.

### 5.5 No personal names

The record carries an approver **role**, never a name, login or email. This matches #8299's
minimization goal: `ASSAY_HUMAN_LOGIN_MAP` already carries personal data and the record must not
add a second store. The loader refuses an `approver-role` that contains `@` or whitespace, or that
equals any name or login in `ASSAY_HUMAN_LOGIN_MAP` or the trusted-login keys. Whether the
`approval-id` is itself sensitive is decision **D5**; the posture export emits status and expiry,
never the id, until it is decided.

## 6. Part D: enterprise AI review playbook

**Docs only.** Path: `docs/enterprise-ai-review-playbook.md`. It **follows** #8296, #8299 and #8301:
the playbook links their documents and is written after they merge, so it never restates them.
Every answer cites a mechanism; a claim the code does not back is listed as an open item.

| # | Question (#8304) | Mechanism to cite | Open items found while scoping |
|---|---|---|---|
| 1 | Vendor and licence split: Assay, agent CLI, model endpoint | `LICENSE`, `NOTICE`; #8301's fact sheet and SBOM; part A's `provider.host` | "Zero data sent to upstream maintainers" is **not** backed: `deskgitlab` fetches role icons from `https://assay.guide/assets` by default (`tools/desk/cmd/deskgitlab/tables.go:54`), found in #8309. Until #8298 changes the default, the playbook states it with the opt-out flags |
| 2 | Bias and automated decisions | `docs/contributor-provenance.md` (what the card never measures); non-author verification (`spec/lifecycle-v1.md` §2.3-§2.4, lines 84-97) | none found |
| 3 | Copyright and IP in generated code | draft-only PRs and the human merge (#8296's matrix) | "mandatory CI licence and dependency scanning" is an adopter CI choice; this repository ships no such gate for adopters. Open item, not a statement |
| 4 | Repeatability around non-deterministic models | `statusgen` lint, `verifyrun` witnesses, `muhar` mutation gates (`tools/desk/cmd/muhar/`), three-state could-not-check | none found |
| 5 | Developer git metadata as personal data | #8299's inventory; `docs/telemetry.md`; part A's `telemetry` and `trust.counts` fields | none beyond #8299 |
| 6 | Switching harnesses without changing controls | part B's matrix; the harness-neutral gates | `agy`/`gemini` are not harnesses today (`cell.go:31`); the playbook cannot claim them until #8295 lands |

## 7. Milestones and order

Milestone records (`spec/milestone-v1.md`) are a draft contract with no shipped reader
(`spec/milestone-v1.md:3-4`), so these are **proposals in prose**, not operational records. IDs
use the intended form; the stream name `enterprise-governance` is proposed.

| Milestone | Outcome | Acceptance (§9) | Depends on |
|---|---|---|---|
| `assay:assay:enterprise-governance:m-01` | One compatibility matrix, lint-checked against code | AC-5, AC-6 | none; #8295 and #8300 then edit it |
| `assay:assay:enterprise-governance:m-02` | `cellctl posture` emits `posture-v1`, secret-free by test | AC-1, AC-2, AC-7 | #8296 merged (the autonomy surface list); m-01 not required |
| `assay:assay:enterprise-governance:m-03` | Repository authorization binding at preflight, off by default | AC-3, AC-4, AC-8 | an approved `DR-<slug>` (§5); m-02 reports its state, so m-02 first is preferred, not required |
| `assay:assay:enterprise-governance:m-04` | Review playbook | AC-9 | #8296, #8299, #8301 merged; m-01, m-02 |

**Order.** m-01 and m-02 can run in parallel. m-03 waits for the owner's design ruling and does
not block the others. m-04 is last. #8294 and #8298 change rows and open items but block nothing
here. Proposed brief split, one per milestone (`:b-01` to `:b-04`), with m-03 `gate: human`.

## 8. Open decisions

Each needs the owner. Nothing here is chosen silently; the recommendation is a default to rule on.

| ID | Decision | Options | Recommendation |
|---|---|---|---|
| D1 | Owner command for the export | (a) `cellctl posture`; (b) `cellctl check --json`; (c) `deskroster posture` | (a): `check` mixes exit-on-MISS rows with a report, and `deskroster` does not read `cell.env` |
| D2 | Export scope: one cell or every cell on a host | (a) one cell; (b) all cells | (a); a host view is a loop over (a) |
| D3 | Matrix upkeep | (a) hand-authored + `TestCompatMatrixMatchesCode`; (b) generated from a YAML source | (a): states are evidence-backed judgements, not derivable |
| D4 | Where the authorization records live and their key names | (a) a separate owner-only file in the config home named by a roster key; (b) inline roster.env key | (a): records are multi-field and change on their own cadence |
| D5 | Is `approval-id` sensitive | (a) treat as sensitive, never emitted; (b) emit in posture | (a) until the owner says otherwise |
| D6 | Enforcement point | (a) preflight only; (b) preflight + every `IsAllowedRepo` write. Option (b) touches 61 call lines in `deskkit` and 24 commands (§5.3), or it puts the check inside `IsAllowedRepo` itself. The empty-set echo says reads also depend on the set (`rosterconfig.go:2211`), so a check there could stop reads too. Which read paths call it was not inventoried (**unverified**) | (a) for v1, residual stated in §5.3. Option (b) is a change to every write tool, and it would be its own brief |
| D7 | Part C design approval | the `DR-<slug>` ruling under lifecycle §4.4 | human only; no recommendation substitutes for it |
| D8 | The P3 config echo on a posture run | (a) leave the echo unchanged on stderr; the export is stdout only and the echo is a stated residual (§3.2, §3.4); (b) the posture verb suppresses the echo or prints only the counts-and-digest form, with that exemption pinned by a test like the help-screen opt-in set (`configecho.go:104-126`). `cellctl` already has a per-verb opt-out, the `noEcho` annotation (`cobra.go:266`, `481-483`), which (b) could reuse | (a), the default this spec takes: it adds no exemption to P3 and can be changed later. (b) narrows a trust-surface echo, so it needs the owner's ruling |
| D9 | **Open, for the human driver.** `auditor` key custody for the posture forge read-back. Reading `forge[].capabilities` mints the `auditor` App installation token, which writes a cached token file and an audit-ledger row (§2, §3.2). A cell's configuration does not hold that App's key today | (a) no forge read-back in `cellctl posture`: `forge[].capabilities` always reads `could-not-check`, and the adopter runs `repohardenguard` separately where the `auditor` key already lives; (b) an explicit per-run opt-in flag that uses the `auditor` key only if the operator has already placed it on the App-credential search path, with `could-not-check` when it is absent; (c) provision the `auditor` key into every cell's config home so posture always reads the forge | (a) for v1: no App credential is added to any cell's custody and the posture run makes no mint. (b) is the smallest widening if the driver wants live forge rows; (c) widens custody for every cell. This is a credential-custody decision, so it is the human driver's to rule; this spec takes none of the options. Until it is ruled, a brief implements the §3.2 interim default (no read-back, no mint). That default behaves like (a) but is not a ruling on it |

## 9. Acceptance examples

| ID | Condition | Expected | Kind |
|---|---|---|---|
| AC-1 | A canary planted in `roster.env` and in every other input, the `_TOKEN_ENV` target and the role credential fixtures included | a secret-class canary is absent from posture stdout; an emitted-by-design canary is in its designated leaf only, and every fixture-fed field read a value. On stderr, the one P3 echo block at the head is present exactly once and is removed; no canary is in what remains (`TestPostureNoSecret`, §3.4) | failure case |
| AC-2 | The forge read-back is off (the §3.2 default), or on with no `auditor` key, or the forge answers 403 | `forge[].capabilities` rows read `could-not-check`; exit 6; nothing defaulted. When it is off, no mint is attempted and no token file or audit row is written | failure case |
| AC-3 | Policy on, record expired yesterday (UTC) | `deskroster preflight` exits 6, check `repo-authorization` checked-failed, reason `expired` | failure case |
| AC-4 | No policy set | preflight output and exit code byte-identical to the pre-change binary on the same fixture | boundary |
| AC-5 | The matrix marks Cursor on `k8s` as `supported` | `TestCompatMatrixMatchesCode` fails, naming the cell and `cursor.go` | failure case |
| AC-6 | Every matrix cell has evidence or `unverified` | lint passes; an empty evidence cell fails | positive |
| AC-7 | Same fixture, two runs | byte-identical `posture-v1` output | positive |
| AC-8 | Policy on, records file unreadable | exit 6, reason `unreadable`, never a NOTICE | failure case |
| AC-9 | Each playbook answer | cites a file, test or merged doc; unbacked claims sit under "Open items" | review check |

All are hermetic tests against fixtures except AC-9 (a review check). None needs a live forge,
cluster or database.

## 10. Next authorized step

The owner reviews this spec. On approval, `author-brief` decomposes it into the four briefs of §7.
Part C's brief stays at `todo` until its `DR-<slug>` record is approved. This document starts no
implementation.
