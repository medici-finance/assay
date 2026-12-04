---
brief: assay:assay:apps-installer:02
title: "`deskapps init` — loopback page, tier manifests, the manifest→code→conversion flow, key and record writes"
why: >-
  Creating one GitHub App by hand is eight steps; the recommended adoption needs two Apps and the
  full suite six, against an account throttle. GitHub's App Manifest flow reduces creation to one
  click per App and hands the App ID and private key to a program, but only if a program is
  listening for the code and performs the exchange. This brief is that program: it turns the
  runbook adopters abandon into a page they click through in one sitting, and it keeps the private
  key on their machine.
wave: 1
depends: ["apps-installer/01"]
unblocks: ["apps-installer/03", "apps-installer/04", "apps-installer/06", "apps-installer/09"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-05 by apps-installer authoring session
sources:
  - "./design.md §1–§3, §6, §9 — the rules, the screens, the sequence of one App, the command surface, the three facts to measure first."
  - "GitHub App Manifest flow: an HTML form POSTs a `manifest` JSON field to `/settings/apps/new?state=` (personal) or `/organizations/<org>/settings/apps/new?state=` (org-owned); GitHub redirects to the manifest's `redirect_url` with `code` and `state`; `POST /app-manifests/{code}/conversions` returns id, slug, pem, webhook_secret, client_id, client_secret; the code is valid for one hour. Reference implementation: Probot's setup wizard."
  - "`tools/desk/cmd/desktoken/desktoken.go` — credential search path, apps.env, the 0600 discipline the new writes must match."
  - "apps-installer/01 — the `<ROLE>_APP=<app-name>` binding the installer writes, one per role."
  - "freshness-checked 2026-09-05 @ 38e96f7 (origin/main) — no `deskapps` command exists; `tools/desk/cmd/` has no loopback HTTP server; the adoption runbook's App primitive is a hand walkthrough."
exec-tier: strong
exec-tier-why: >-
  Question (a) — design decisions the facts do not fix (HTML form composition, state-nonce lifecycle,
  the exact record schema). Question (c) — a subtle error here leaks a private key to a log or
  serves it in HTML and survives happy-path tests; the negative tests are the point.
consumers:
  - "~/.config/assay/apps.env (format): fixed-here (new `<APP>_APP_ID`, `<APP>_INSTALL_ID`, `<ROLE>_APP` lines; existing readers unchanged)"
  - "tools/desk/README.md: fixed-here (new `deskapps` section)"
  - "docs/desk-tools/deskapps.md: fixed-here (new per-verb doc)"
  - "plugins/assay/skills/install/SKILL.md: follow-up apps-installer/07"
version: 2
id: 566d5440-7cb6-4731-9aea-d153ee6b16c8
---

# Brief 02 — `deskapps init`: the manifest flow

## Context
files:
- `tools/desk/cmd/deskapps/` (new)
- `tools/desk/internal/deskkit/` — reuse `Log`, exit codes, credential search path helpers; add nothing role-specific here.
- `tools/desk/README.md` (new § deskapps)
- `docs/desk-tools/deskapps.md` (planned)
- `tools/desk/cmd/deskapps/mutations.json` (new)

The new command directory holds `main.go`, `server.go` (loopback HTTP), `manifest.go` (tier →
manifests), `convert.go` (code exchange), `records.go` (apps.env / state writes), `page/`
(embedded HTML + CSS, no external assets) and `*_test.go`; the directory declaration above
covers every one of them.

single-point-of-failure: the `state` nonce keeps a callback from being accepted for a row it was
not issued for. The genuinely INDEPENDENT second layer is the owner check on the conversion
result: the App's real owner as GitHub reports it must equal the owner the operator named — their
`gh` login (personal-owned) or `--org` (org-owned) — before any key is written. It trips on a
different signal (the forge's reported owner, not the local state record) in a different component,
so it catches exactly the fault the nonce cannot: a callback carrying a valid `state` and a FOREIGN
App's code. The loopback bind is a PRECONDITION, not a second independent layer — `GET /run` serves
each pending row's live nonce to any local process, so "reached the listener" and "knows the nonce"
are one capability, not two. Rows 6 and 7 break the nonce/bind layer; row 17 breaks the owner
layer (foreign App's code on the org path → nothing written).

facts:
- Manifest fields used: `name`, `url`, `redirect_url` (`http://127.0.0.1:<port>/callback`),
  `public: false`, `default_permissions`, `default_events: []`. No `hook_attributes` key is
  posted: this flow never sets a webhook URL, and GitHub's manifest schema rejects a
  `hook_attributes` object with no `url` (even `{active: false}`), so a webhook-less App omits
  the key entirely (assay#1260).
- Tier manifests (this brief's data; permissions are the desk preflight's required set plus
  CI-read for the roles that read CI, plus `administration:read` for the roles that read branch
  protection):
  - `team`: `<prefix>-read` = metadata, contents:read, issues:read, pull_requests:read,
    checks:read, statuses:read, actions:read, administration:read. `<prefix>-act` = contents:write,
    issues:write, pull_requests:write, checks:read, statuses:read, actions:read,
    administration:read.
  - `family`: six manifests named `<prefix>-<role>-app`; every one carries contents:write,
    issues:write, pull_requests:write (the `requiredDuties` set); reviewer, worker and desk add
    checks:read, statuses:read, actions:read; reviewer and desk additionally carry
    administration:read.
  - `administration:read` is what lets `deskflip` read a branch's required status checks through the
    legacy branch-protection endpoint — the ONLY endpoint that can read a required set the rules API
    cannot express. The rules API surfaces rulesets only, and within a ruleset only a
    `required_status_checks` rule carries contexts, so BOTH a classically-protected branch AND a
    branch under a ruleset with no `required_status_checks` rule read as "protected, no contexts"
    and fail the gate closed. A reviewer App born without the permission flips nothing on such a
    repo: could-not-check forever (#1020). Read-only is the whole grant — never
    `administration:write`, which can rewrite protection itself. Because these manifests are what
    every future install is born with, the permission belongs in the manifest data, not in a
    post-install fix-up.
- Bindings written by tier (`<ROLE>_APP` lines, brief 01): `team` → all six roles → `<prefix>-act`
  except reads: `deskboard`/index paths use `<prefix>-read` via a `READ_APP=<prefix>-read` line
  (consumer: brief 03 decides which verbs mint the read App; this brief only writes the line).
  `family` → `<role>` → `<prefix>-<role>-app`.
- Records: `apps.env` gains `<APP>_APP_ID`, `<APP>_INSTALL_ID` (filled by brief 03),
  `<APP>_CLIENT_ID`, `<APP>_WEBHOOK_SECRET` (0600), plus the bindings. `apps.state.json` schema
  `deskapps-state-v1` per design §4. PEM at `<credential-search-path-head>/<app>.pem`, 0600.
- Identity: `gh api user` (login, email, avatar_url) at start; never a token of its own. (The
  `gh api user/memberships/orgs` owned-orgs lookup was dropped — `identity.go`'s `ghOwnedOrgs`,
  removed in `fcbe86aa6`: Screen 1 never rendered an owned-orgs list, so the call was dead.)
- Default port 41873; on bind failure take the next free loopback port and derive `redirect_url`
  from the port actually bound.
- Timeout for a Create click: 10 minutes without a callback flips the row to `paused` (the
  throttle) — this brief writes the state; brief 04 owns the resume.
- Console: every state change is one line on stdout (`<hh:mm:ss>  <app> → <state> · <detail>`).

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl.
- Stop at `implemented`.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- The PEM, client secret and webhook secret never appear in stdout, the audit log, or any served
  page. Tests assert it (rows 4, 5).
- No external assets in the page: CSS and JS inline, no CDN, no fonts fetched.
- **Measure design §9's three questions on a throwaway account before coding the conversion
  timing**, and record the answers in `docs/desk-tools/deskapps.md` (planned) § "Measured".

## Task
1. `deskapps init --tier team|family [--org L] [--owner org|me] [--prefix assay] [--port N]
   [--no-browser] [--dry-run]`: read identity (`gh api user`), write an initial `apps.state.json`
   with one `pending` row per App in the design's order, start the loopback server, open the
   browser (or print the URL). `--dry-run` prints the URL and the planned App rows and exits
   without serving.
2. Serve Screen 0 (tier, read-only reflection of `--tier`; switching redraws copy — the chooser
   content is the design §2 table verbatim), Screen 1 (identity strip, owner, names, permissions,
   avatar placeholders until brief 06), Screen 2 (run board; Create cell only in this brief — the
   Install and Verify cells render `after create` until brief 03).
3. Create: an auto-submitting form per row posting `manifest` + `state` to the owner-appropriate
   GitHub URL. `/callback` validates `state` against a pending row, converts immediately, writes
   PEM 0600 and records, flips the row to `keyed`, prints the console line. Conversion 404 → row
   stays `posted` with the "Create again" message.
4. Name collision (GitHub's error page carries "Name has already been taken"): the callback never
   fires; on the person's return the page offers `<name>-<org>` — accept or edit, never silent.
5. Identity mismatch: personal-owned, conversion `owner.login` ≠ `gh` login → red identity strip,
   nothing written, row re-armed.
6. `docs/desk-tools/deskapps.md` (planned) + README section: the verb, the files, the trust boundaries
   (design "Shared conventions"), the measured answers.
7. `mutations.json`: (a) drop the `state` check in `/callback`; (b) log the conversion response
   body. Rows 6 and 5 must go red respectively.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect | Class |
|---|---------|--------|-------|
| 1 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go build ./... && go test ./cmd/deskapps/ -count=1 -timeout 300s > "$O" 2>&1 && grep -qE -e '^ok[[:space:]]+[^[:space:]]+/cmd/deskapps[[:space:]]' "$O"` | exit 0 | check:ci |
| 2 | `D=$(mktemp -d) && trap 'rm -rf "$D"' 0 && cd tools/desk && go build -o "$D/deskapps" ./cmd/deskapps && "$D/deskapps" init --tier team --org example --no-browser --dry-run > "$D/out" 2>&1 && grep -qE -e 'http://127\.0\.0\.1:[0-9]+/' "$D/out" && grep -q -e 'example-read' "$D/out" && grep -q -e 'example-act' "$D/out" && grep -cE -e 'http://127\.0\.0\.1:[0-9]+/' -e 'example-read' -e 'example-act' "$D/out" \| grep -x 3` | 3 (URL printed, two App rows named) | check:ci |
| 3 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestManifestTierCountsAndDuties$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestTierCountsAndDuties' "$O" > /dev/null && grep -q -e 'family tier: 6 manifests' "$O" && grep -q -e 'team tier: 2 manifests' "$O" && grep -q -e 'requiredDuties covered' "$O" && grep -cE -e 'family tier: 6 manifests' -e 'team tier: 2 manifests' -e 'requiredDuties covered' "$O"` | ≥ 3 | check:ci |
| 4 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInPage$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInPage' "$O"` | exit 0 — served HTML for every route contains no PEM header, client secret, or webhook secret from the fake conversion | check:ci |
| 5 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInLogs$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInLogs' "$O"` | exit 0 — stdout and the deskkit audit line carry `app=`, `state=`, never key material | check:ci +mutation |
| 6 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestCallbackBadState$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestCallbackBadState' "$O"` | exit 0 — a callback with a foreign `state` is 403, no conversion attempted, row unchanged | check:ci +mutation |
| 7 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindLoopbackOnly$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindLoopbackOnly' "$O"` | exit 0 — listener address is `127.0.0.1:<port>`; `0.0.0.0` and `::` never appear | check:ci |
| 8 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemMode$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemMode' "$O"` | exit 0 — written key is mode 0600 and byte-equal to the fake conversion's `pem` | check:ci |
| 9 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindingsWritten$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindingsWritten' "$O" > /dev/null && grep -q -e 'REVIEWER_APP=example-act' "$O" && grep -q -e 'WORKER_APP=example-act' "$O" && grep -q -e 'READ_APP=example-read' "$O" && grep -cE -e 'REVIEWER_APP=example-act' -e 'WORKER_APP=example-act' -e 'READ_APP=example-read' "$O"` | ≥ 3 | check:ci |
| 10 | `grep -c -e '^## Measured$' docs/desk-tools/deskapps.md \| grep -x 1 && grep -q -e 'throttle' docs/desk-tools/deskapps.md && grep -q -e 'org owner' docs/desk-tools/deskapps.md && grep -q -e 'Enterprise Server' docs/desk-tools/deskapps.md && grep -cE -e 'throttle' -e 'org owner' -e 'Enterprise Server' docs/desk-tools/deskapps.md` | 1 then ≥ 3 | check:ci |
| 11 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go run ./cmd/muhar -j 2 -spec cmd/deskapps/mutations.json > "$O" 2>&1 && grep -F -e 'Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$O"` | exit 0 — both mutants are caught by rows 5 and 6 | check:ci |
| 12 | `git merge-base --is-ancestor 08d96323a459d4f30a5ba2244d6e1109d7464b3a HEAD && o=$(statusgen --root . --consumers --brief apps-installer/02 --delivery 08d96323a459d4f30a5ba2244d6e1109d7464b3a --base ca81ea0a960387bb34f9dbc22b188802097d5251 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 3 corroborated, 0 disproved, 1 unchecked'` | exit 0 (routing claims corroborated against the diff) | check:ci |
| 13 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestRunInitManifestAndTierMutuallyExclusive$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestAndTierMutuallyExclusive' "$O"` | exit 0 — `--manifest` together with an explicit `--tier` is refused, at the flag layer, before any manifest file is read or port bound; stderr names "mutually exclusive" | check:ci |
| 14 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesRedirectURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesRedirectURL' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestRunInitManifestBadFileReportsAndExits$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestBadFileReportsAndExits' "$O"` | exit 0 — a manifest carrying its own top-level `redirect_url` is refused with a clear error naming `redirect_url`, both at the loader (`LoadManifestFile`) and end-to-end through `deskapps init --manifest` (non-zero exit, nothing written) | check:ci |
| 15 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesHookURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesHookURL' "$O"` | exit 0 — a manifest carrying `hook_attributes.url` is refused with a clear error naming `hook_attributes.url`, the same way and for the same reason as `redirect_url` | check:ci |
| 16 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBuildManifestJSONOmitsHookAttributesTierPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBuildManifestJSONOmitsHookAttributesTierPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsManifestPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsManifestPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsWhenUnset$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsWhenUnset' "$O"` | exit 0 — neither the `--tier` nor the `--manifest` path emits a `hook_attributes` key in the posted manifest JSON (assay#1260) | check:ci |
| 17 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemNeverWrittenOnOrgOwnerMismatch$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemNeverWrittenOnOrgOwnerMismatch' "$O"` | exit 0 — a `/callback` with a valid `state` and a FOREIGN App's `code` on the org-owned path writes NO PEM and NO `apps.env` record, and re-arms the row (the owner layer catching the fault the nonce cannot) | check:ci |

## Evidence

Earlier passes (the implementer's feature-branch block and the non-implementer passes and container
re-verifications from 2026-10-01 through 2026-11-10) are archived byte-for-byte, in order, in
[`evidence-archive-02.md`](./evidence-archive-02.md). The latest pass follows; append the next one
after it.

### Evidence — post-merge verification pass, 2026-11-16 (verifier: assay-verifier-app[bot], non-implementer)

Source under verification: `b7c7b20e214d4cf5fa423ab0a590741ddccffe35` (merged main; delivery `08d96323a459d4f30a5ba2244d6e1109d7464b3a`, fail-first base `ca81ea0a960387bb34f9dbc22b188802097d5251`).
Lane: `statusgen verifyrun --sandbox=container-netns` in pinned image `ghcr.io/medici-finance/verify-runner:v1.0.85@sha256:271d9b171d01592693dc055717f2aa22661bae2ed2e6d59d6e50ecfc0fa5943a` (`--network none --read-only`, module cache mounted read-only, `GOPROXY=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly`), host-side open/close bracket, statusgen v1.0.85.

#### Execution witness (closed bracket, bytes verbatim from the container run + host close)

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go build ./... && go test ./cmd/deskapps/ -count=1 -timeout 300s > "$O" 2>&1 && grep -qE -e '^ok[[:space:]]+[^[:space:]]+/cmd/deskapps[[:space:]]' "$O"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 2 | `D=$(mktemp -d) && trap 'rm -rf "$D"' 0 && cd tools/desk && go build -o "$D/deskapps" ./cmd/deskapps && "$D/deskapps" init --tier team --org example --no-browser --dry-run > "$D/out" 2>&1 && grep -qE -e 'http://127\.0\.0\.1:[0-9]+/' "$D/out" && grep -q -e 'example-read' "$D/out" && grep -q -e 'example-act' "$D/out" && grep -cE -e 'http://127\.0\.0\.1:[0-9]+/' -e 'example-read' -e 'example-act' "$D/out" \| grep -x 3` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 3 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestManifestTierCountsAndDuties$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestTierCountsAndDuties' "$O" > /dev/null && grep -q -e 'family tier: 6 manifests' "$O" && grep -q -e 'team tier: 2 manifests' "$O" && grep -q -e 'requiredDuties covered' "$O" && grep -cE -e 'family tier: 6 manifests' -e 'team tier: 2 manifests' -e 'requiredDuties covered' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 4 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInPage$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInPage' "$O"` | pass exit=0 sandbox=container-netns | sha256:bc14b29c1b8a | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 5 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInLogs$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInLogs' "$O"` | pass exit=0 sandbox=container-netns | sha256:148a55b6e017 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 6 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestCallbackBadState$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestCallbackBadState' "$O"` | pass exit=0 sandbox=container-netns | sha256:be49afdfa481 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 7 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindLoopbackOnly$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindLoopbackOnly' "$O"` | pass exit=0 sandbox=container-netns | sha256:405e5ff56935 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 8 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemMode$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemMode' "$O"` | pass exit=0 sandbox=container-netns | sha256:b7fdf9f0a8b2 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 9 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindingsWritten$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindingsWritten' "$O" > /dev/null && grep -q -e 'REVIEWER_APP=example-act' "$O" && grep -q -e 'WORKER_APP=example-act' "$O" && grep -q -e 'READ_APP=example-read' "$O" && grep -cE -e 'REVIEWER_APP=example-act' -e 'WORKER_APP=example-act' -e 'READ_APP=example-read' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 10 | `grep -c -e '^## Measured$' docs/desk-tools/deskapps.md \| grep -x 1 && grep -q -e 'throttle' docs/desk-tools/deskapps.md && grep -q -e 'org owner' docs/desk-tools/deskapps.md && grep -q -e 'Enterprise Server' docs/desk-tools/deskapps.md && grep -cE -e 'throttle' -e 'org owner' -e 'Enterprise Server' docs/desk-tools/deskapps.md` | pass exit=0 sandbox=container-netns | sha256:70df52893449 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 11 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go run ./cmd/muhar -j 2 -spec cmd/deskapps/mutations.json > "$O" 2>&1 && grep -F -e 'Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$O"` | pass exit=0 sandbox=container-netns | sha256:17e923e0b29c | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 13 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestRunInitManifestAndTierMutuallyExclusive$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestAndTierMutuallyExclusive' "$O"` | pass exit=0 sandbox=container-netns | sha256:3942ab5528fe | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 14 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesRedirectURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesRedirectURL' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestRunInitManifestBadFileReportsAndExits$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestBadFileReportsAndExits' "$O"` | pass exit=0 sandbox=container-netns | sha256:3d020d691cd5 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=ca81ea0a9603 unproven · head=b7c7b20e214d |
| 15 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesHookURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesHookURL' "$O"` | pass exit=0 sandbox=container-netns | sha256:6dbf239688f8 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 16 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBuildManifestJSONOmitsHookAttributesTierPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBuildManifestJSONOmitsHookAttributesTierPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsManifestPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsManifestPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsWhenUnset$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsWhenUnset' "$O"` | pass exit=0 sandbox=container-netns | sha256:abd9db07cd85 | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
| 17 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemNeverWrittenOnOrgOwnerMismatch$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemNeverWrittenOnOrgOwnerMismatch' "$O"` | pass exit=0 sandbox=container-netns | sha256:509e26ca871d | 2026-11-16 | assay-verifier-app[bot] @ b7c7b20e214d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b7c7b20e214d |
Tree-Digest: sha256:c269d82a105cedc28fcc6ef082a387f24a4ecb883af793c9029f6c530822d4b8
Container-Image: sha256:271d9b171d01592693dc055717f2aa22661bae2ed2e6d59d6e50ecfc0fa5943a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6623 run=b8c2d73fd51a8b207ff1d66bb0037822a82ab08d9843bb48c76cda729a889dc2 source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 brief=docs/streams/apps-installer/brief-02-deskapps-manifest-flow.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b8c2d73fd51a8b207ff1d66bb0037822a82ab08d9843bb48c76cda729a889dc2 source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 tree=sha256:c269d82a105cedc28fcc6ef082a387f24a4ecb883af793c9029f6c530822d4b8 witness=sha256:b7072cb39607b9bbc922bb50a997dc3613db4438b5bb20e1259cad0a0f639490 opened=2026-11-16T16:46:12Z closed=2026-11-16T16:56:23Z before=receipt after=check-verifier

`statusgen verifyrun --bracket-digest --witness witness.md` → rc=0: `bracket=L23 header=L1 witness=sha256:b7072cb39607b9bbc922bb50a997dc3613db4438b5bb20e1259cad0a0f639490 recorded=sha256:b7072cb39607b9bbc922bb50a997dc3613db4438b5bb20e1259cad0a0f639490 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`

#### Rows not run in the bracket

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 12 | `git merge-base --is-ancestor 08d96323a459d4f30a5ba2244d6e1109d7464b3a HEAD && o=$(statusgen --root . --consumers --brief apps-installer/02 --delivery 08d96323a459d4f30a5ba2244d6e1109d7464b3a --base ca81ea0a960387bb34f9dbc22b188802097d5251 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 3 corroborated, 0 disproved, 1 unchecked'` | exit 0 (routing claims corroborated against the diff) | could-not-run in the credited lane: the row needs git history at HEAD and a network-off sandbox. The container-netns run mounts the home without `.git` history at head (the history pack serves only the fail-first base checkout), and the darwin host has no `unshare --net`. Not credited. | 2026-11-16 | assay-verifier-app[bot] (on-behalf-of human:ian) |

Supplemental host observation, NOT credited (no network-off sandbox, outside the bracket, run after close at 2026-11-16T16:56:35Z in the unmodified home with `GOPROXY=off`): the exact row-12 command exited rc=0; its `statusgen --consumers` output printed `summary: 3 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`. This matches the previous pass (2026-11-10, a3741ab4). The row-definition gap (row 12 cannot run in any sanctioned network-off lane on this host class) is medici-finance/assay#2810.

#### Row accounting

- Rows in the Verify table: 17 (all `check:ci`; rows 5 and 6 are `+mutation`). `deskpathguard rederive`: 17 rows, 0 author-added, base=b7c7b20e.
- Run in the bracket: 16 (1–11, 13–17). Passed: 16. Failed: 0. Could-not-run: 1 (row 12, above).
- The container run exited rc=2 only because row 12 was "not selected" and so has no witness (statusgen exit-code contract: 2 = a row with no witness). No selected row failed or could not run.

#### Fail-first

- Row 14 is the only row fail-first selected: `base=ca81ea0a9603 unproven`. Its cause is structural, not an environment gap: `tools/desk/cmd/deskapps` does not exist at the base (`git diff --stat ca81ea0a…08d96323 -- tools/desk/cmd/deskapps` = 22 files changed, 3251 insertions, all new), so the row's `go test ./cmd/deskapps/` cannot run there and the tool records unproven, never red. The base `tools/desk/go.mod` also declares `go 1.25.0` and head declares `go 1.27.0` / `toolchain go1.27.4`. Unchanged from the previous pass. A row testing a package the delivery creates cannot be shown red at the delivery's parent by this mechanism.
- All other rows: `base=- not-selected` (brief-wide risk is `no`; no per-row risk-bearing tag).

#### Open obligations

- `docs/desk-tools/deskapps.md` §Measured still records the three facts (throttle, org owner, Enterprise Server) as "Assumed, pending measurement". The brief's Ground-rules measurement obligation is open (medici-finance/assay#2811). Row 10's grep passes because it checks that the section is present, not that the facts were measured. Measuring needs a live GitHub App Manifest flow, which this verifier is forbidden to run (no live App or installation contact).

#### Risk-bearing values (re-read at b7c7b20e, unchanged since the previous pass)

RISK-VALUE: tools/desk/cmd/deskapps/records.go:28 state nonce `make([]byte, 24)` from crypto/rand — DERIVED (CSRF state entropy; brief fact)
RISK-VALUE: tools/desk/cmd/deskapps/records.go:39,42 key directory mode `0o700` — DERIVED (private-key custody)
RISK-VALUE: tools/desk/cmd/deskapps/records.go:50,53 PEM / apps.env record mode `0o600` — DERIVED (private-key custody)
RISK-VALUE: tools/desk/cmd/deskapps/server.go:390,395 bind `127.0.0.1:%d` / fallback `127.0.0.1:0` — DERIVED (loopback-only listener)
RISK-VALUE: tools/desk/cmd/deskapps/server.go:161 redirect `http://127.0.0.1:%d/callback` — DERIVED (loopback callback)
RISK-VALUE: tools/desk/cmd/deskapps/server.go:287 owner check `wantOwner == "" || cr.Owner.Login == "" || !strings.EqualFold(...)` — DERIVED ("" owner sentinel refuses; row 17 covers it)
RISK-VALUE: tools/desk/cmd/deskapps/manifest.go:33 `branchProtectionRead = "administration:read"`; teamReadPerms/teamActPerms at manifest.go:36-45 — DERIVED (least-privilege grants match brief facts)
RISK-VALUE: tools/desk/cmd/deskapps/convert.go:22 `githubAPIBase = "https://api.github.com"` — DERIVED (conversion endpoint)
RISK-VALUE: tools/desk/internal/forgeban/allowlist.go:94 `allowedInvocationCeiling = 6` (deskapps allowance key at :106) — DERIVED (forge-ban ceiling)
RISK-VALUE: tools/desk/cmd/deskapps/server.go:50 `throttleTimeout = 10 * time.Minute` — reversible knob (pending live measurement, medici-finance/assay#2811)
RISK-VALUE: tools/desk/cmd/deskapps/server.go:351 15s sweep ticker — reversible knob
RISK-VALUE: tools/desk/cmd/deskapps/convert.go:25 20s client timeout; convert.go:69 `1<<20` response read cap — reversible knobs
RISK-VALUE: tools/desk/cmd/deskapps/main.go:66 default port 41873 — reversible knob

#### Verdict

**VERIFY: BLOCKED** — 16/16 bracketed rows pass (bracket verdict=match), but row 12 could not run in any credited network-off lane on this host (medici-finance/assay#2810), row 14's fail-first base is structurally unproven, and the Ground-rules measurement obligation is still open (medici-finance/assay#2811). No product defect found.

### Evidence — post-merge verification pass, 2026-11-24 (verifier: assay-verifier-app[bot], non-implementer, claude-opus-5-5)

Source under verification: `769e2a8b3860f66445772dc066a9cac7a1d9ef08` (merged main; delivery `08d96323a459d4f30a5ba2244d6e1109d7464b3a`, consumers base `ca81ea0a960387bb34f9dbc22b188802097d5251`). Admission: `deskdispatch --check-verifier` rc=0 before any row (run `19df663e399d`, attestation record medici-finance/assay#7543, model claude-opus-5-5, tier strong, desk tools v1.0.92).
Lane: `statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,6,7,8,9,10,11,13,14,15,16,17` in pinned image `ghcr.io/medici-finance/verify-runner:v1.0.92@sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380` (`--network none --read-only`, home mounted read-only, module cache from `--open-bracket --module-cache` mounted read-only, `GOPROXY=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly`, exec-capable tmpfs at /tmp), host-side open and close bracket, statusgen v1.0.92. `deskpathguard rederive`: 17 rows, 0 author-added, all from-base.

#### Execution witness (closed bracket, bytes verbatim from the container run and host close)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go build ./... && go test ./cmd/deskapps/ -count=1 -timeout 300s > "$O" 2>&1 && grep -qE -e '^ok[[:space:]]+[^[:space:]]+/cmd/deskapps[[:space:]]' "$O"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `D=$(mktemp -d) && trap 'rm -rf "$D"' 0 && cd tools/desk && go build -o "$D/deskapps" ./cmd/deskapps && "$D/deskapps" init --tier team --org example --no-browser --dry-run > "$D/out" 2>&1 && grep -qE -e 'http://127\.0\.0\.1:[0-9]+/' "$D/out" && grep -q -e 'example-read' "$D/out" && grep -q -e 'example-act' "$D/out" && grep -cE -e 'http://127\.0\.0\.1:[0-9]+/' -e 'example-read' -e 'example-act' "$D/out" \| grep -x 3` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestManifestTierCountsAndDuties$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestTierCountsAndDuties' "$O" > /dev/null && grep -q -e 'family tier: 6 manifests' "$O" && grep -q -e 'team tier: 2 manifests' "$O" && grep -q -e 'requiredDuties covered' "$O" && grep -cE -e 'family tier: 6 manifests' -e 'team tier: 2 manifests' -e 'requiredDuties covered' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInPage$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInPage' "$O"` | pass exit=0 sandbox=container-netns | sha256:bc14b29c1b8a | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInLogs$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInLogs' "$O"` | pass exit=0 sandbox=container-netns | sha256:7aaea290a3ab | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestCallbackBadState$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestCallbackBadState' "$O"` | pass exit=0 sandbox=container-netns | sha256:be49afdfa481 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindLoopbackOnly$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindLoopbackOnly' "$O"` | pass exit=0 sandbox=container-netns | sha256:405e5ff56935 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemMode$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemMode' "$O"` | pass exit=0 sandbox=container-netns | sha256:b7fdf9f0a8b2 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindingsWritten$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindingsWritten' "$O" > /dev/null && grep -q -e 'REVIEWER_APP=example-act' "$O" && grep -q -e 'WORKER_APP=example-act' "$O" && grep -q -e 'READ_APP=example-read' "$O" && grep -cE -e 'REVIEWER_APP=example-act' -e 'WORKER_APP=example-act' -e 'READ_APP=example-read' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -c -e '^## Measured$' docs/desk-tools/deskapps.md \| grep -x 1 && grep -q -e 'throttle' docs/desk-tools/deskapps.md && grep -q -e 'org owner' docs/desk-tools/deskapps.md && grep -q -e 'Enterprise Server' docs/desk-tools/deskapps.md && grep -cE -e 'throttle' -e 'org owner' -e 'Enterprise Server' docs/desk-tools/deskapps.md` | pass exit=0 sandbox=container-netns | sha256:70df52893449 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go run ./cmd/muhar -j 2 -spec cmd/deskapps/mutations.json > "$O" 2>&1 && grep -F -e 'Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$O"` | pass exit=0 sandbox=container-netns | sha256:17e923e0b29c | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestRunInitManifestAndTierMutuallyExclusive$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestAndTierMutuallyExclusive' "$O"` | pass exit=0 sandbox=container-netns | sha256:3942ab5528fe | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesRedirectURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesRedirectURL' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestRunInitManifestBadFileReportsAndExits$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestBadFileReportsAndExits' "$O"` | pass exit=0 sandbox=container-netns | sha256:3d020d691cd5 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 15 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesHookURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesHookURL' "$O"` | pass exit=0 sandbox=container-netns | sha256:6dbf239688f8 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 16 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBuildManifestJSONOmitsHookAttributesTierPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBuildManifestJSONOmitsHookAttributesTierPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsManifestPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsManifestPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsWhenUnset$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsWhenUnset' "$O"` | pass exit=0 sandbox=container-netns | sha256:abd9db07cd85 | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemNeverWrittenOnOrgOwnerMismatch$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemNeverWrittenOnOrgOwnerMismatch' "$O"` | pass exit=0 sandbox=container-netns | sha256:509e26ca871d | 2026-11-24 | assay-verifier-app[bot] @ 769e2a8b3860 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:d09946237cf6b46d57be52f8b478d9d13a66ead67281643ebf57f10d95462cc8
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7543 run=19df663e399dee9d83f043a2f748574edf9d3864ddc6974f1f95e73bbf19ca9c source=769e2a8b3860f66445772dc066a9cac7a1d9ef08 brief=docs/streams/apps-installer/brief-02-deskapps-manifest-flow.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=19df663e399dee9d83f043a2f748574edf9d3864ddc6974f1f95e73bbf19ca9c source=769e2a8b3860f66445772dc066a9cac7a1d9ef08 tree=sha256:d09946237cf6b46d57be52f8b478d9d13a66ead67281643ebf57f10d95462cc8 witness=sha256:910f75c23e4738cd557a3bddf51054848b72f9bd64302ab88d1261c149d8f788 opened=2026-11-24T15:21:22Z closed=2026-11-24T15:24:12Z before=receipt after=check-verifier

`statusgen verifyrun --bracket-digest --witness witness.md` → rc=0: `bracket=L23 header=L1 witness=sha256:910f75c23e4738cd557a3bddf51054848b72f9bd64302ab88d1261c149d8f788 recorded=sha256:910f75c23e4738cd557a3bddf51054848b72f9bd64302ab88d1261c149d8f788 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`. Before landing, `--credit --source 769e2a8b3860f66445772dc066a9cac7a1d9ef08` answered `credit=could-not-check` (the witness file was not yet in a git work tree); credit is read on the landed brief.

#### Rows outside the bracket

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 12 | `git merge-base --is-ancestor 08d96323a459d4f30a5ba2244d6e1109d7464b3a HEAD && o=$(statusgen --root . --consumers --brief apps-installer/02 --delivery 08d96323a459d4f30a5ba2244d6e1109d7464b3a --base ca81ea0a960387bb34f9dbc22b188802097d5251 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 3 corroborated, 0 disproved, 1 unchecked'` | exit 0 (routing claims corroborated against the diff) | could-not-run in a credited lane: the row needs git history at HEAD and a network-off sandbox. The container-netns lane mounts the linked worktree without its git directory, and the darwin host has no unshare network namespace. Not credited (medici-finance/assay#2810, open). | 2026-11-24 | assay-verifier-app[bot] (on-behalf-of human:ian) |

Supplemental host observation, no acceptance credit (outside the bracket, no network-off sandbox, run after close at 2026-11-24T15:24:27Z in the unmodified home with the declared verifier Git environment and `GOPROXY=off`): the row-12 command exited rc=0, and its `statusgen --consumers` output printed `summary: 3 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`. This matches the 2026-11-16 pass at b7c7b20e.

#### Row accounting

- Rows in the Verify table: 17, all `check:ci` (rows 5 and 6 also `+mutation`).
- Run in the bracket: 16 (1–11, 13–17). Passed: 16. Failed: 0. Could-not-run: 0. Container run rc=0; close rc=0.
- Outside the bracket: row 12, could-not-run in any credited lane (above).
- One attempt (bracket opened 2026-11-24T15:21:22Z, closed 2026-11-24T15:24:12Z). No container launch was refused.

#### Changes since the previous pass

- One commit touched the deliverable between b7c7b20e and 769e2a8b: fbbf071e8a (medici-finance/assay#6755) moved the conversion read in convert.go from a truncating `io.LimitReader` to `deskkit.ReadForgeBodyUpTo`, which refuses an over-cap answer outright, and updated the row-11 mutant's anchor in mutations.json to match. Row 11 still reports `Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate`, so the log-the-body mutant still applies and rows 5 and 6 still catch it.

#### Open obligations

- The Measured section of the deskapps desk-tools doc still records the three facts (throttle, org owner, Enterprise Server) as "Assumed, pending measurement". The Ground-rules measurement obligation stays open (medici-finance/assay#2811, open). Row 10's grep passes because it checks that the section exists, not that the facts were measured. Measuring needs a live GitHub App Manifest flow, which this offline verifier may not run.

#### Risk-bearing values (enumerated at 769e2a8b; brief risk is all `no`, gate model)

RISK-VALUE: DERIVED — state nonce length `make([]byte, 24)` @ tools/desk/cmd/deskapps/records.go:28 — 192 bits from crypto/rand, so a callback's state cannot be guessed; this is the nonce layer the brief names.
RISK-VALUE: DERIVED — key directory mode `0o700` @ tools/desk/cmd/deskapps/records.go:39,42 — owner-only directory around the private keys, matching desktoken's credential-path discipline.
RISK-VALUE: DERIVED — PEM and apps.env mode `0o600` @ tools/desk/cmd/deskapps/records.go:50,53 — the brief's Records fact (PEM 0600, webhook secret 0600); row 8 checks it.
RISK-VALUE: DERIVED — listener `127.0.0.1:%d`, fallback `127.0.0.1:0` @ tools/desk/cmd/deskapps/server.go:390,395 — loopback-only bind, with the next free loopback port on failure, as the facts require; row 7 checks it.
RISK-VALUE: DERIVED — redirect `http://127.0.0.1:%d/callback` @ tools/desk/cmd/deskapps/server.go:161 — built from the port actually bound, per the facts.
RISK-VALUE: DERIVED — owner check `wantOwner == "" || cr.Owner.Login == "" || !strings.EqualFold(...)` @ tools/desk/cmd/deskapps/server.go:287 — an empty owner on either side refuses, so the independent owner layer fails closed; row 17 checks it.
RISK-VALUE: DERIVED — `branchProtectionRead = "administration:read"` @ tools/desk/cmd/deskapps/manifest.go:33, teamReadPerms and teamActPerms @ manifest.go:36-45 — the read-only grant and per-tier sets match the brief's tier facts exactly; no `administration:write`.
RISK-VALUE: DERIVED — `githubAPIBase = "https://api.github.com"` @ tools/desk/cmd/deskapps/convert.go:27 — the documented conversion endpoint, `POST /app-manifests/{code}/conversions`.
RISK-VALUE: DERIVED — `allowedInvocationCeiling = 6` @ tools/desk/internal/forgeban/allowlist.go:94 — unchanged since the previous pass, which derived it.
RISK-VALUE: reversible knob — `maxConversionBytes = 1 << 20` @ tools/desk/cmd/deskapps/convert.go:23 (new in fbbf071e8a) — one App's credentials run to a few KiB, so 1 MiB leaves ample headroom, and an answer over the cap is now refused instead of truncated; within the deskkit ceiling `MaxForgeBodyBytes = 32 << 20` @ tools/desk/internal/deskkit/forgebodycap.go:33.
RISK-VALUE: reversible knob — `throttleTimeout = 10 * time.Minute` @ tools/desk/cmd/deskapps/server.go:50 (brief fact; pending live measurement, medici-finance/assay#2811).
RISK-VALUE: reversible knob — sweep ticker `15 * time.Second` @ tools/desk/cmd/deskapps/server.go:351; client timeout `20 * time.Second` @ tools/desk/cmd/deskapps/convert.go:30; default port `41873` @ tools/desk/cmd/deskapps/main.go:66.

#### Verdict

**VERIFY: BLOCKED** — at merged main 769e2a8b3860f66445772dc066a9cac7a1d9ef08 the closed-bracket container witness (verdict=match) passes 16 of 16 bracketed rows (1–11, 13–17); row 12 could-not-run in any credited network-off lane on this darwin host (medici-finance/assay#2810), though a supplemental host run exits 0; the Ground-rules measurement obligation is still open (medici-finance/assay#2811). No product defect found.

### Evidence — post-merge verification pass, 2026-12-03 (verifier: assay-verifier-app[bot], non-implementer, claude-opus-5-5)

Source under verification: `8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb` (merged main; delivery `08d96323a459d4f30a5ba2244d6e1109d7464b3a`, consumers base `ca81ea0a960387bb34f9dbc22b188802097d5251`). Admission: `deskdispatch --check-verifier` rc=0 before any row (run `2cd46b1f6e75`, attestation record medici-finance/assay#8246, model claude-opus-5-5, tier strong, desk tools v1.0.97), and rc=0 again after close. `deskpathguard rederive`: 17 rows, 0 author-added, all from-base.
Lane: `statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,6,7,8,9,10,11,13,14,15,16,17` in pinned image `ghcr.io/medici-finance/verify-runner:v1.0.97@sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e` (linux/arm64, OrbStack engine, `--pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges`, run as the host UID/GID, home and receipt mounted read-only, module cache from `--open-bracket --module-cache` mounted read-only, `GOPROXY=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly`, exec-capable tmpfs at /tmp), host-side open and close bracket, statusgen v1.0.97 on host and in the image.

#### Execution witness (closed bracket, bytes verbatim from the container run and host close)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go build ./... && go test ./cmd/deskapps/ -count=1 -timeout 300s > "$O" 2>&1 && grep -qE -e '^ok[[:space:]]+[^[:space:]]+/cmd/deskapps[[:space:]]' "$O"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `D=$(mktemp -d) && trap 'rm -rf "$D"' 0 && cd tools/desk && go build -o "$D/deskapps" ./cmd/deskapps && "$D/deskapps" init --tier team --org example --no-browser --dry-run > "$D/out" 2>&1 && grep -qE -e 'http://127\.0\.0\.1:[0-9]+/' "$D/out" && grep -q -e 'example-read' "$D/out" && grep -q -e 'example-act' "$D/out" && grep -cE -e 'http://127\.0\.0\.1:[0-9]+/' -e 'example-read' -e 'example-act' "$D/out" \| grep -x 3` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestManifestTierCountsAndDuties$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestTierCountsAndDuties' "$O" > /dev/null && grep -q -e 'family tier: 6 manifests' "$O" && grep -q -e 'team tier: 2 manifests' "$O" && grep -q -e 'requiredDuties covered' "$O" && grep -cE -e 'family tier: 6 manifests' -e 'team tier: 2 manifests' -e 'requiredDuties covered' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInPage$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInPage' "$O"` | pass exit=0 sandbox=container-netns | sha256:bc14b29c1b8a | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInLogs$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInLogs' "$O"` | pass exit=0 sandbox=container-netns | sha256:7aaea290a3ab | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestCallbackBadState$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestCallbackBadState' "$O"` | pass exit=0 sandbox=container-netns | sha256:be49afdfa481 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindLoopbackOnly$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindLoopbackOnly' "$O"` | pass exit=0 sandbox=container-netns | sha256:405e5ff56935 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemMode$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemMode' "$O"` | pass exit=0 sandbox=container-netns | sha256:31fe932c9315 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindingsWritten$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindingsWritten' "$O" > /dev/null && grep -q -e 'REVIEWER_APP=example-act' "$O" && grep -q -e 'WORKER_APP=example-act' "$O" && grep -q -e 'READ_APP=example-read' "$O" && grep -cE -e 'REVIEWER_APP=example-act' -e 'WORKER_APP=example-act' -e 'READ_APP=example-read' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -c -e '^## Measured$' docs/desk-tools/deskapps.md \| grep -x 1 && grep -q -e 'throttle' docs/desk-tools/deskapps.md && grep -q -e 'org owner' docs/desk-tools/deskapps.md && grep -q -e 'Enterprise Server' docs/desk-tools/deskapps.md && grep -cE -e 'throttle' -e 'org owner' -e 'Enterprise Server' docs/desk-tools/deskapps.md` | pass exit=0 sandbox=container-netns | sha256:70df52893449 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go run ./cmd/muhar -j 2 -spec cmd/deskapps/mutations.json > "$O" 2>&1 && grep -F -e 'Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$O"` | pass exit=0 sandbox=container-netns | sha256:17e923e0b29c | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestRunInitManifestAndTierMutuallyExclusive$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestAndTierMutuallyExclusive' "$O"` | pass exit=0 sandbox=container-netns | sha256:3942ab5528fe | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesRedirectURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesRedirectURL' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestRunInitManifestBadFileReportsAndExits$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestBadFileReportsAndExits' "$O"` | pass exit=0 sandbox=container-netns | sha256:3d020d691cd5 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 15 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesHookURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesHookURL' "$O"` | pass exit=0 sandbox=container-netns | sha256:6dbf239688f8 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 16 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBuildManifestJSONOmitsHookAttributesTierPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBuildManifestJSONOmitsHookAttributesTierPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsManifestPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsManifestPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsWhenUnset$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsWhenUnset' "$O"` | pass exit=0 sandbox=container-netns | sha256:abd9db07cd85 | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemNeverWrittenOnOrgOwnerMismatch$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemNeverWrittenOnOrgOwnerMismatch' "$O"` | pass exit=0 sandbox=container-netns | sha256:509e26ca871d | 2026-12-03 | assay-verifier-app[bot] @ 8d4c6d5088dd (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:0bdb76c1fe1b07dea6094cc1c7c8ff609aee3c3c6330fba9a62bfe3dba622ca6
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8246 run=2cd46b1f6e75ec700eb2620828cf1268c50edd89d47ab71e8771a0dee4d4a14b source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb brief=docs/streams/apps-installer/brief-02-deskapps-manifest-flow.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=2cd46b1f6e75ec700eb2620828cf1268c50edd89d47ab71e8771a0dee4d4a14b source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb tree=sha256:0bdb76c1fe1b07dea6094cc1c7c8ff609aee3c3c6330fba9a62bfe3dba622ca6 witness=sha256:a999a9a337bfa0723bab79ee91f15e2184cdda52844273861d19924d77510374 opened=2026-12-03T14:23:12Z closed=2026-12-03T14:26:44Z before=receipt after=check-verifier

`statusgen verifyrun --bracket-digest --witness witness.md` → rc=0: `bracket=L23 header=L1 witness=sha256:a999a9a337bfa0723bab79ee91f15e2184cdda52844273861d19924d77510374 recorded=sha256:a999a9a337bfa0723bab79ee91f15e2184cdda52844273861d19924d77510374 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`. Before landing, `--credit --source 8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb` answered `credit=could-not-check` (the witness file was not yet in a git work tree); credit is read on the landed brief.

#### Rows outside the bracket

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 12 | `git merge-base --is-ancestor 08d96323a459d4f30a5ba2244d6e1109d7464b3a HEAD && o=$(statusgen --root . --consumers --brief apps-installer/02 --delivery 08d96323a459d4f30a5ba2244d6e1109d7464b3a --base ca81ea0a960387bb34f9dbc22b188802097d5251 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 3 corroborated, 0 disproved, 1 unchecked'` | exit 0 (routing claims corroborated against the diff) | could-not-run in a credited lane: the row needs git history at HEAD and a network-off sandbox. The container-netns lane mounts the linked worktree without its git directory (the history pack applies only to fail-first baselines), and the darwin host has no unshare network namespace. Not credited (medici-finance/assay#4327, open). | 2026-12-03 | assay-verifier-app[bot] (on-behalf-of human:ian) |

Supplemental host observation, no acceptance credit (outside the bracket, no network-off sandbox, run after close at 2026-12-03T14:26:51Z in the unmodified home with the declared verifier Git environment and `GOPROXY=off`): the row-12 command exited rc=0, and its `statusgen --consumers` output printed `summary: 3 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`. This matches the 2026-11-24 pass at 769e2a8b.

#### Row accounting

- Rows in the Verify table: 17, all `check:ci` (rows 5 and 6 also `+mutation`).
- Run in the bracket: 16 (1–11, 13–17). Passed: 16. Failed: 0. Could-not-run: 0. Container run rc=0; close rc=0.
- Outside the bracket: row 12, could-not-run in any credited lane (above).
- One attempt (bracket opened 2026-12-03T14:23:12Z, container 14:23:28Z to 14:26:28Z, closed 14:26:44Z). No container launch was refused.

#### Changes since the previous pass

- No commit touched tools/desk/cmd/deskapps or the deskapps desk-tools doc between 769e2a8b and 8d4c6d50. The muhar mutation harness changed (an internal direct build mode, kept off by default, and test commands started through a symlink-safe helper); row 11 still reports `Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate`. The forge-ban allowlist gained one unresolved-argv allowance for muhar's direct mode; its invocation ceiling is unchanged.

#### Open obligations

- The Measured section of the deskapps desk-tools doc still records the three facts (throttle, org owner, Enterprise Server) as "Assumed, pending measurement". The Ground-rules measurement obligation stays open (medici-finance/assay#2811, open). Row 10's grep passes because it checks that the section exists, not that the facts were measured. Measuring needs a live GitHub App Manifest flow, which this offline verifier may not run.

#### Risk-bearing values (enumerated at 8d4c6d50; brief risk is all `no`, gate model; deskapps source unchanged since 769e2a8b)

RISK-VALUE: DERIVED — state nonce length `make([]byte, 24)` @ tools/desk/cmd/deskapps/records.go:28 — 192 bits from crypto/rand, so a callback's state cannot be guessed; this is the nonce layer the brief names.
RISK-VALUE: DERIVED — key directory mode `0o700` @ tools/desk/cmd/deskapps/records.go:39,42 — owner-only directory around the private keys, matching desktoken's credential-path discipline.
RISK-VALUE: DERIVED — PEM and apps.env mode `0o600` @ tools/desk/cmd/deskapps/records.go:50,53 — the brief's Records fact (PEM 0600, webhook secret 0600); row 8 checks it.
RISK-VALUE: DERIVED — listener `127.0.0.1:%d`, fallback `127.0.0.1:0` @ tools/desk/cmd/deskapps/server.go:390,395 — loopback-only bind, with the next free loopback port on failure, as the facts require; row 7 checks it.
RISK-VALUE: DERIVED — redirect `http://127.0.0.1:%d/callback` @ tools/desk/cmd/deskapps/server.go:161 — built from the port actually bound, per the facts.
RISK-VALUE: DERIVED — owner check `wantOwner == "" || cr.Owner.Login == "" || !strings.EqualFold(...)` @ tools/desk/cmd/deskapps/server.go:287 — an empty owner on either side refuses, so the independent owner layer fails closed; row 17 checks it.
RISK-VALUE: DERIVED — `branchProtectionRead = "administration:read"` @ tools/desk/cmd/deskapps/manifest.go:33, teamReadPerms and teamActPerms @ manifest.go:36-45 — the read-only grant and per-tier sets match the brief's tier facts exactly; no `administration:write`.
RISK-VALUE: DERIVED — `githubAPIBase = "https://api.github.com"` @ tools/desk/cmd/deskapps/convert.go:27 — the documented conversion endpoint, `POST /app-manifests/{code}/conversions`.
RISK-VALUE: DERIVED — `allowedInvocationCeiling = 6` @ tools/desk/internal/forgeban/allowlist.go:94 — unchanged by the one allowance added since the previous pass, which derived it.
RISK-VALUE: reversible knob — `maxConversionBytes = 1 << 20` @ tools/desk/cmd/deskapps/convert.go:23 — one App's credentials run to a few KiB, so 1 MiB leaves ample headroom, and an over-cap answer is refused rather than truncated.
RISK-VALUE: reversible knob — `throttleTimeout = 10 * time.Minute` @ tools/desk/cmd/deskapps/server.go:50 (brief fact; pending live measurement, medici-finance/assay#2811).
RISK-VALUE: reversible knob — sweep ticker `15 * time.Second` @ tools/desk/cmd/deskapps/server.go:351; client timeout `20 * time.Second` @ tools/desk/cmd/deskapps/convert.go:30; default port `41873` @ tools/desk/cmd/deskapps/main.go:66.

#### Verdict

**VERIFY: BLOCKED** — at merged main 8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb the closed-bracket container witness (verdict=match) passes 16 of 16 bracketed rows (1–11, 13–17); row 12 could-not-run in any credited network-off lane on this darwin host (medici-finance/assay#4327), though a supplemental host run exits 0; the Ground-rules measurement obligation is still open (medici-finance/assay#2811). No product defect found.

## Review
Gate: model. Reviewer records verdict + date in the stream README table. Reviewer answers the two
core-system questions: (1) the single control between a foreign callback and a written key is the
state nonce (the record-side match is that check; the loopback bind is a precondition, not a layer)
— is the owner check on the conversion result an acceptable independent second layer? (2) rows 6 and
7 break the nonce/bind layer; row 17 bypasses it with a valid `state` and a FOREIGN App's `code` —
does it prove the owner check catches the fault with the upper layer bypassed?
