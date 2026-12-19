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
re-verifications from 2026-10-01 through 2026-12-03) are archived byte-for-byte, in order, in
[`evidence-archive-02.md`](./evidence-archive-02.md). The latest pass follows; append the next one
after it.

### Evidence — post-merge verification pass, 2026-12-04 (verifier: assay-verifier-app[bot], non-implementer, claude-opus-5-5)

Source under verification: `76a42880d7402753e595157fde2d17fc79b3b292` (merged main; delivery `08d96323a459d4f30a5ba2244d6e1109d7464b3a`, consumers and fail-first base `ca81ea0a960387bb34f9dbc22b188802097d5251`). Admission: `deskdispatch --check-verifier` rc=0 before any row (run `92438f460824`, attestation record medici-finance/assay#8405, model claude-opus-5-5, tier strong, desk tools v1.0.98), and rc=0 again after close. `deskpathguard rederive`: 17 rows, 0 author-added, all from-base.
Lane: `statusgen verifyrun --sandbox=container-netns --fail-first --delivering-commit 08d96323a459d4f30a5ba2244d6e1109d7464b3a`, all 17 rows, in pinned image `ghcr.io/medici-finance/verify-runner:v1.0.98@sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503` (linux/arm64, OrbStack engine, `--pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges`, run as the host UID/GID, home and receipt mounted read-only, module cache and git history from `--open-bracket` mounted read-only, history pack from the open step for the fail-first baseline, `GOPROXY=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly`, exec-capable tmpfs at /tmp), host-side open and close bracket, statusgen v1.0.98 on host and in the image. The open step's git-history mount lets row 12 run inside the bracket for the first time.

#### Execution witness (closed bracket, bytes verbatim from the container run and host close)

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go build ./... && go test ./cmd/deskapps/ -count=1 -timeout 300s > "$O" 2>&1 && grep -qE -e '^ok[[:space:]]+[^[:space:]]+/cmd/deskapps[[:space:]]' "$O"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 2 | `D=$(mktemp -d) && trap 'rm -rf "$D"' 0 && cd tools/desk && go build -o "$D/deskapps" ./cmd/deskapps && "$D/deskapps" init --tier team --org example --no-browser --dry-run > "$D/out" 2>&1 && grep -qE -e 'http://127\.0\.0\.1:[0-9]+/' "$D/out" && grep -q -e 'example-read' "$D/out" && grep -q -e 'example-act' "$D/out" && grep -cE -e 'http://127\.0\.0\.1:[0-9]+/' -e 'example-read' -e 'example-act' "$D/out" \| grep -x 3` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 3 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestManifestTierCountsAndDuties$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestTierCountsAndDuties' "$O" > /dev/null && grep -q -e 'family tier: 6 manifests' "$O" && grep -q -e 'team tier: 2 manifests' "$O" && grep -q -e 'requiredDuties covered' "$O" && grep -cE -e 'family tier: 6 manifests' -e 'team tier: 2 manifests' -e 'requiredDuties covered' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 4 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInPage$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInPage' "$O"` | pass exit=0 sandbox=container-netns | sha256:bc14b29c1b8a | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 5 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInLogs$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInLogs' "$O"` | pass exit=0 sandbox=container-netns | sha256:7aaea290a3ab | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 6 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestCallbackBadState$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestCallbackBadState' "$O"` | pass exit=0 sandbox=container-netns | sha256:be49afdfa481 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 7 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindLoopbackOnly$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindLoopbackOnly' "$O"` | pass exit=0 sandbox=container-netns | sha256:405e5ff56935 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 8 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemMode$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemMode' "$O"` | pass exit=0 sandbox=container-netns | sha256:b7fdf9f0a8b2 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 9 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindingsWritten$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindingsWritten' "$O" > /dev/null && grep -q -e 'REVIEWER_APP=example-act' "$O" && grep -q -e 'WORKER_APP=example-act' "$O" && grep -q -e 'READ_APP=example-read' "$O" && grep -cE -e 'REVIEWER_APP=example-act' -e 'WORKER_APP=example-act' -e 'READ_APP=example-read' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 10 | `grep -c -e '^## Measured$' docs/desk-tools/deskapps.md \| grep -x 1 && grep -q -e 'throttle' docs/desk-tools/deskapps.md && grep -q -e 'org owner' docs/desk-tools/deskapps.md && grep -q -e 'Enterprise Server' docs/desk-tools/deskapps.md && grep -cE -e 'throttle' -e 'org owner' -e 'Enterprise Server' docs/desk-tools/deskapps.md` | pass exit=0 sandbox=container-netns | sha256:70df52893449 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 11 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go run ./cmd/muhar -j 2 -spec cmd/deskapps/mutations.json > "$O" 2>&1 && grep -F -e 'Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$O"` | pass exit=0 sandbox=container-netns | sha256:17e923e0b29c | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 12 | `git merge-base --is-ancestor 08d96323a459d4f30a5ba2244d6e1109d7464b3a HEAD && o=$(statusgen --root . --consumers --brief apps-installer/02 --delivery 08d96323a459d4f30a5ba2244d6e1109d7464b3a --base ca81ea0a960387bb34f9dbc22b188802097d5251 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 3 corroborated, 0 disproved, 1 unchecked'` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 13 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestRunInitManifestAndTierMutuallyExclusive$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestAndTierMutuallyExclusive' "$O"` | pass exit=0 sandbox=container-netns | sha256:3942ab5528fe | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 14 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesRedirectURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesRedirectURL' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestRunInitManifestBadFileReportsAndExits$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestBadFileReportsAndExits' "$O"` | pass exit=0 sandbox=container-netns | sha256:3d020d691cd5 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=ca81ea0a9603 unproven · head=76a42880d740 |
| 15 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesHookURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesHookURL' "$O"` | pass exit=0 sandbox=container-netns | sha256:6dbf239688f8 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 16 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBuildManifestJSONOmitsHookAttributesTierPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBuildManifestJSONOmitsHookAttributesTierPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsManifestPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsManifestPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsWhenUnset$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsWhenUnset' "$O"` | pass exit=0 sandbox=container-netns | sha256:abd9db07cd85 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 17 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemNeverWrittenOnOrgOwnerMismatch$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemNeverWrittenOnOrgOwnerMismatch' "$O"` | pass exit=0 sandbox=container-netns | sha256:509e26ca871d | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
Tree-Digest: sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8405 run=92438f460824f00ad5d17e52d9aaee4d926fa414e47a5a958d94428ad8dedca7 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/apps-installer/brief-02-deskapps-manifest-flow.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=92438f460824f00ad5d17e52d9aaee4d926fa414e47a5a958d94428ad8dedca7 source=76a42880d7402753e595157fde2d17fc79b3b292 tree=sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a witness=sha256:2a195fa4f8ed105ba25029ee30cd78933bd0f5fccac1a88778749ad097c5cc87 opened=2026-12-04T22:33:31Z closed=2026-12-04T22:51:25Z before=receipt after=check-verifier

`statusgen verifyrun --bracket-digest --credit --source 76a42880d7402753e595157fde2d17fc79b3b292 --witness witness.md` → rc=0: `bracket=L24 header=L1 witness=sha256:2a195fa4f8ed105ba25029ee30cd78933bd0f5fccac1a88778749ad097c5cc87 recorded=sha256:2a195fa4f8ed105ba25029ee30cd78933bd0f5fccac1a88778749ad097c5cc87 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1 credit=could-not-check` (the witness file was not yet in a git work tree before landing); credit is read on the landed brief.

#### Rows outside the bracket

None. All 17 rows ran inside the closed bracket.

#### Fail-first

Fail-first selected row 14 (its Expect names an end-to-end path); the other 16 rows read `base=- not-selected`. Row 14 is `unproven` at base `ca81ea0a9603`: the base predates the deskapps command, so the row could not run there and was never shown to fail. Unproven is could-not-check, not red. The container run exited rc=2 for this reason alone; every head row exited 0.

#### Row accounting

- Rows in the Verify table: 17, all `check:ci` (rows 5 and 6 also `+mutation`).
- Run in the bracket: 17 (1–17). Passed at head: 17. Failed: 0. Could-not-run at head: 0. Fail-first baseline: row 14 unproven, 16 not selected.
- Attempt 1 (opened 2026-12-04T22:20:58Z; container 22:32:49Z to 22:32:57Z): the container refused admission with no Verify rows run, because the git history mounted was not the one the open step digested. Discarded (superseded): it was never closed and its receipt was not reused.
- Attempt 2 (open step from 2026-12-04T22:33:14Z, bracket opened 22:33:31Z; container 22:47:25Z to 22:50:33Z; closed 22:51:25Z), with the open step's own git history mounted. This attempt is the witness above. One close invocation from outside the home was refused with nothing appended (it resolved the brief path relative to its working directory); re-run from the home, the close succeeded.

#### Changes since the previous pass

- deskapps init now refuses before any write when the window carries the cell identity marker and the config home is not the cell's own (#5877). The PEM and apps.env writes resolve through the checked config-home write path and return its refusal instead of writing. A new test covers the refusal. The state nonce, the file modes, the loopback bind and the owner check are unchanged.
- The forge-ban allowlist gained four unresolved-argv allowances for cellctl. Its invocation ceiling is unchanged.
- Row 12 now runs in the credited container lane, because the open step supplies the git history (the earlier blocker, medici-finance/assay#4327, is still open as an issue but no longer stops this row).

#### Open obligations

- The Measured section of the deskapps desk-tools doc still records the three facts (throttle, org owner, Enterprise Server) as "Assumed, pending measurement". The Ground-rules measurement obligation stays open (medici-finance/assay#2811, open). Row 10's grep passes because it checks that the section exists, not that the facts were measured. Measuring needs a live GitHub App Manifest flow, which this offline verifier may not run.
- Row 14's fail-first baseline is unproven at base (above). It cannot be proven at this base, which has no deskapps command.

#### Risk-bearing values (enumerated at 76a42880; brief risk is all `no`, gate model)

RISK-VALUE: DERIVED — state nonce length `make([]byte, 24)` @ tools/desk/cmd/deskapps/records.go:28 — 192 bits from crypto/rand, so a callback's state cannot be guessed; this is the nonce layer the brief names.
RISK-VALUE: DERIVED — key directory mode `0o700` @ tools/desk/cmd/deskapps/records.go:39,42 — owner-only directory around the private keys, matching desktoken's credential-path discipline.
RISK-VALUE: DERIVED — PEM and apps.env mode `0o600` @ tools/desk/cmd/deskapps/records.go:50,53 — the brief's Records fact (PEM 0600, webhook secret 0600); row 8 checks it.
RISK-VALUE: DERIVED — listener `127.0.0.1:%d`, fallback `127.0.0.1:0` @ tools/desk/cmd/deskapps/server.go:390,395 — loopback-only bind, with the next free loopback port on failure, as the facts require; row 7 checks it.
RISK-VALUE: DERIVED — redirect `http://127.0.0.1:%d/callback` @ tools/desk/cmd/deskapps/server.go:161 — built from the port actually bound, per the facts.
RISK-VALUE: DERIVED — owner check `wantOwner == "" || cr.Owner.Login == "" || !strings.EqualFold(...)` @ tools/desk/cmd/deskapps/server.go:287 — an empty owner on either side refuses, so the independent owner layer fails closed; row 17 checks it.
RISK-VALUE: DERIVED — `branchProtectionRead = "administration:read"` @ tools/desk/cmd/deskapps/manifest.go:33, teamReadPerms and teamActPerms @ manifest.go:36-45 — the read-only grant and per-tier sets match the brief's tier facts exactly; no `administration:write`.
RISK-VALUE: DERIVED — `githubAPIBase = "https://api.github.com"` @ tools/desk/cmd/deskapps/convert.go:27 — the documented conversion endpoint, `POST /app-manifests/{code}/conversions`.
RISK-VALUE: DERIVED — `allowedInvocationCeiling = 6` @ tools/desk/internal/forgeban/allowlist.go:94 — unchanged by the four allowances added since the previous pass, which derived it.
RISK-VALUE: DERIVED — cell-identity refusal `deskkit.CheckCellIdentityHome()` returning `deskkit.ExitRefused` (5) @ tools/desk/cmd/deskapps/main.go:76-78 — runs after flag parsing and before any manifest is read, port bound or file written, so a mismatched config home refuses with nothing written.
RISK-VALUE: reversible knob — `maxConversionBytes = 1 << 20` @ tools/desk/cmd/deskapps/convert.go:23 — one App's credentials run to a few KiB, so 1 MiB leaves ample headroom, and an over-cap answer is refused rather than truncated.
RISK-VALUE: reversible knob — `throttleTimeout = 10 * time.Minute` @ tools/desk/cmd/deskapps/server.go:50 (brief fact; pending live measurement, medici-finance/assay#2811).
RISK-VALUE: reversible knob — sweep ticker `15 * time.Second` @ tools/desk/cmd/deskapps/server.go:351; client timeout `20 * time.Second` @ tools/desk/cmd/deskapps/convert.go:30; default port `41873` @ tools/desk/cmd/deskapps/main.go:66.

#### Verdict

**VERIFY: BLOCKED** — at merged main 76a42880d7402753e595157fde2d17fc79b3b292 the closed-bracket container witness (verdict=match) passes all 17 rows, row 12 included. Fail-first leaves row 14 unproven at a base that predates the command. The Ground-rules measurement obligation is still open (medici-finance/assay#2811). No product defect found.
### Evidence — post-merge verification pass, 2026-12-14 (verifier: assay-verifier-app[bot], non-implementer, claude-opus-5-5)

Source under verification: `56d93ff7ef6413fa00fea251a7375e4a7196caad` (merged main; delivering PR medici-finance/assay#1260, squash commit `08d96323a459d4f30a5ba2244d6e1109d7464b3a`, first parent and fail-first base `ca81ea0a960387bb34f9dbc22b188802097d5251`). Admission: `deskdispatch --check-verifier` rc=0 before any row (run `e44e65c88bdc`, attestation record medici-finance/assay#8828, model claude-opus-5-5, tier strong, desk tools v1.0.101), and rc=0 again after close. `deskpathguard rederive`: 17 rows, 0 author-added, all from-base.
Lane: `statusgen verifyrun --sandbox=container-netns --fail-first --delivering-commit 08d96323a459d4f30a5ba2244d6e1109d7464b3a --history-pack <open-step pack>`, all 17 rows, in pinned image `ghcr.io/medici-finance/verify-runner:v1.0.101@sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b` (linux/arm64, `--pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges`, run as the host UID/GID from the open step's `--user`, home and receipt mounted read-only, module cache and git history from `--open-bracket` mounted read-only, `GOPROXY=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly`, exec-capable tmpfs at /tmp), host-side open and close bracket, statusgen v1.0.101 on host and in the image.

#### Execution witness (closed bracket, bytes verbatim from the container run and host close)

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go build ./... && go test ./cmd/deskapps/ -count=1 -timeout 300s > "$O" 2>&1 && grep -qE -e '^ok[[:space:]]+[^[:space:]]+/cmd/deskapps[[:space:]]' "$O"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 2 | `D=$(mktemp -d) && trap 'rm -rf "$D"' 0 && cd tools/desk && go build -o "$D/deskapps" ./cmd/deskapps && "$D/deskapps" init --tier team --org example --no-browser --dry-run > "$D/out" 2>&1 && grep -qE -e 'http://127\.0\.0\.1:[0-9]+/' "$D/out" && grep -q -e 'example-read' "$D/out" && grep -q -e 'example-act' "$D/out" && grep -cE -e 'http://127\.0\.0\.1:[0-9]+/' -e 'example-read' -e 'example-act' "$D/out" \| grep -x 3` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 3 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestManifestTierCountsAndDuties$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestTierCountsAndDuties' "$O" > /dev/null && grep -q -e 'family tier: 6 manifests' "$O" && grep -q -e 'team tier: 2 manifests' "$O" && grep -q -e 'requiredDuties covered' "$O" && grep -cE -e 'family tier: 6 manifests' -e 'team tier: 2 manifests' -e 'requiredDuties covered' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 4 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInPage$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInPage' "$O"` | pass exit=0 sandbox=container-netns | sha256:bc14b29c1b8a | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 5 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInLogs$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInLogs' "$O"` | pass exit=0 sandbox=container-netns | sha256:7aaea290a3ab | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 6 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestCallbackBadState$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestCallbackBadState' "$O"` | pass exit=0 sandbox=container-netns | sha256:be49afdfa481 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 7 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindLoopbackOnly$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindLoopbackOnly' "$O"` | pass exit=0 sandbox=container-netns | sha256:405e5ff56935 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 8 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemMode$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemMode' "$O"` | pass exit=0 sandbox=container-netns | sha256:b7fdf9f0a8b2 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 9 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindingsWritten$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindingsWritten' "$O" > /dev/null && grep -q -e 'REVIEWER_APP=example-act' "$O" && grep -q -e 'WORKER_APP=example-act' "$O" && grep -q -e 'READ_APP=example-read' "$O" && grep -cE -e 'REVIEWER_APP=example-act' -e 'WORKER_APP=example-act' -e 'READ_APP=example-read' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 10 | `grep -c -e '^## Measured$' docs/desk-tools/deskapps.md \| grep -x 1 && grep -q -e 'throttle' docs/desk-tools/deskapps.md && grep -q -e 'org owner' docs/desk-tools/deskapps.md && grep -q -e 'Enterprise Server' docs/desk-tools/deskapps.md && grep -cE -e 'throttle' -e 'org owner' -e 'Enterprise Server' docs/desk-tools/deskapps.md` | pass exit=0 sandbox=container-netns | sha256:70df52893449 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 11 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go run ./cmd/muhar -j 2 -spec cmd/deskapps/mutations.json > "$O" 2>&1 && grep -F -e 'Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$O"` | pass exit=0 sandbox=container-netns | sha256:17e923e0b29c | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 12 | `git merge-base --is-ancestor 08d96323a459d4f30a5ba2244d6e1109d7464b3a HEAD && o=$(statusgen --root . --consumers --brief apps-installer/02 --delivery 08d96323a459d4f30a5ba2244d6e1109d7464b3a --base ca81ea0a960387bb34f9dbc22b188802097d5251 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 3 corroborated, 0 disproved, 1 unchecked'` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 13 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestRunInitManifestAndTierMutuallyExclusive$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestAndTierMutuallyExclusive' "$O"` | pass exit=0 sandbox=container-netns | sha256:3942ab5528fe | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 14 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesRedirectURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesRedirectURL' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestRunInitManifestBadFileReportsAndExits$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestBadFileReportsAndExits' "$O"` | pass exit=0 sandbox=container-netns | sha256:3d020d691cd5 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=ca81ea0a9603 unproven · head=56d93ff7ef64 |
| 15 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesHookURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesHookURL' "$O"` | pass exit=0 sandbox=container-netns | sha256:6dbf239688f8 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 16 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBuildManifestJSONOmitsHookAttributesTierPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBuildManifestJSONOmitsHookAttributesTierPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsManifestPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsManifestPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsWhenUnset$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsWhenUnset' "$O"` | pass exit=0 sandbox=container-netns | sha256:abd9db07cd85 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
| 17 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemNeverWrittenOnOrgOwnerMismatch$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemNeverWrittenOnOrgOwnerMismatch' "$O"` | pass exit=0 sandbox=container-netns | sha256:509e26ca871d | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef64 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=56d93ff7ef64 |
Tree-Digest: sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4
Container-Image: sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b
Module-Cache: sha256:60b06f0673d39369c3593655a8a78f352cd5366249188a71a7629639d5949134
Verification-Attestation: medici-finance/assay#8828 run=e44e65c88bdc7b51c14116a3423531533b8382079f9dd6bdca02922c7d69066b source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/apps-installer/brief-02-deskapps-manifest-flow.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=e44e65c88bdc7b51c14116a3423531533b8382079f9dd6bdca02922c7d69066b source=56d93ff7ef6413fa00fea251a7375e4a7196caad tree=sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4 witness=sha256:3dc8935fa934461f4b9d18bcaa53b73a4cd40c06e24119522921477cd159683d opened=2026-12-14T00:17:20Z closed=2026-12-14T00:29:01Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

`statusgen verifyrun --bracket-digest --witness witness.md` → `bracket=L24 header=L1 witness=sha256:3dc8935fa934461f4b9d18bcaa53b73a4cd40c06e24119522921477cd159683d recorded=sha256:3dc8935fa934461f4b9d18bcaa53b73a4cd40c06e24119522921477cd159683d verdict=match span-lines=tree-digest:1,container-image:1,attestation:1` (before landing); credit is read on the landed brief with `--credit --source 56d93ff7ef6413fa00fea251a7375e4a7196caad`.

#### Rows outside the bracket

None. All 17 rows ran inside the closed bracket.

#### Fail-first

Fail-first selected row 14 (its Expect names an end-to-end path); the other 16 rows read `base=- not-selected`. Row 14 is `unproven` at base `ca81ea0a9603`: the base predates the deskapps command, so the row could not run there and was never shown to fail. Unproven is could-not-check, not red. The container run exited rc=2 for this reason alone; every head row exited 0.

#### Row accounting

- Rows in the Verify table: 17, all `check:ci` (rows 5 and 6 also `+mutation`).
- Run in the bracket: 17 (1–17). Passed at head: 17. Failed: 0. Could-not-run at head: 0. Fail-first baseline: row 14 unproven, 16 not selected.
- Attempt 1 (bracket opened 2026-12-14T00:17:20Z after the module download that began 00:15:50Z; container 00:25:53Z to 00:28:48Z; closed 00:29:01Z): 17 rows run. This attempt is the witness above.

#### Changes since the previous pass

- No file under the deskapps command directory, the deskapps desk-tools doc or the muhar mutation harness changed between `76a42880` and `56d93ff7`.
- The forge-ban allowlist gained five unresolved-argv allowances and reworded one; its invocation ceiling is unchanged.
- Pinned image and desk tools moved from v1.0.98 to v1.0.101.

#### Open obligations

- The Measured section of the deskapps desk-tools doc still records the three facts (throttle, org owner, Enterprise Server) as "Assumed, pending measurement". The Ground-rules measurement obligation stays open (medici-finance/assay#2811, open). Row 10's grep passes because it checks that the section exists, not that the facts were measured. Measuring needs a live GitHub App Manifest flow, which this offline verifier may not run.
- Row 14's fail-first baseline is unproven at base (above). It cannot be proven at this base, which has no deskapps command.

#### Risk-bearing values (enumerated at 56d93ff7; brief risk is all `no`, gate model)

RISK-VALUE: DERIVED — state nonce length `make([]byte, 24)` @ tools/desk/cmd/deskapps/records.go:28 — 192 bits from crypto/rand, so a callback's state cannot be guessed; this is the nonce layer the brief names.
RISK-VALUE: DERIVED — key directory mode `0o700` @ tools/desk/cmd/deskapps/records.go:39,42 — owner-only directory around the private keys, matching desktoken's credential-path discipline.
RISK-VALUE: DERIVED — PEM and apps.env mode `0o600` @ tools/desk/cmd/deskapps/records.go:50,53 — the brief's Records fact (PEM 0600, webhook secret 0600); row 8 checks it.
RISK-VALUE: DERIVED — listener `127.0.0.1:%d`, fallback `127.0.0.1:0` @ tools/desk/cmd/deskapps/server.go:390,395 — loopback-only bind, with the next free loopback port on failure, as the facts require; row 7 checks it.
RISK-VALUE: DERIVED — redirect `http://127.0.0.1:%d/callback` @ tools/desk/cmd/deskapps/server.go:161 — built from the port actually bound, per the facts.
RISK-VALUE: DERIVED — owner check `wantOwner == "" || cr.Owner.Login == "" || !strings.EqualFold(...)` @ tools/desk/cmd/deskapps/server.go:287 — an empty owner on either side refuses, so the independent owner layer fails closed; row 17 checks it.
RISK-VALUE: DERIVED — `branchProtectionRead = "administration:read"` @ tools/desk/cmd/deskapps/manifest.go:33, teamReadPerms and teamActPerms @ manifest.go:36-45 — the read-only grant and per-tier sets match the brief's tier facts exactly; no `administration:write`.
RISK-VALUE: DERIVED — `githubAPIBase = "https://api.github.com"` @ tools/desk/cmd/deskapps/convert.go:27 — the documented conversion endpoint, `POST /app-manifests/{code}/conversions`.
RISK-VALUE: DERIVED — `allowedInvocationCeiling = 6` @ tools/desk/internal/forgeban/allowlist.go:94 — unchanged by the allowances added since the previous pass, which derived it.
RISK-VALUE: DERIVED — cell-identity refusal `deskkit.CheckCellIdentityHome()` @ tools/desk/cmd/deskapps/main.go:76 — runs after flag parsing and before any manifest is read, port bound or file written, so a mismatched config home refuses with nothing written.
RISK-VALUE: reversible knob — `maxConversionBytes = 1 << 20` @ tools/desk/cmd/deskapps/convert.go:23 — one App's credentials run to a few KiB, so 1 MiB leaves ample headroom, and an over-cap answer is refused rather than truncated.
RISK-VALUE: reversible knob — `throttleTimeout = 10 * time.Minute` @ tools/desk/cmd/deskapps/server.go:50 (brief fact; pending live measurement, medici-finance/assay#2811).
RISK-VALUE: reversible knob — sweep ticker `15 * time.Second` @ tools/desk/cmd/deskapps/server.go:351; client timeout `20 * time.Second` @ tools/desk/cmd/deskapps/convert.go:30; default port `41873` @ tools/desk/cmd/deskapps/main.go:66.

#### Verdict

**VERIFY: BLOCKED** — at merged main 56d93ff7ef6413fa00fea251a7375e4a7196caad the closed-bracket container witness (verdict=match) passes all 17 rows. Fail-first leaves row 14 unproven at a base that predates the command. The Ground-rules measurement obligation is still open (medici-finance/assay#2811). No product defect found.

### Evidence — post-merge verification pass, 2026-12-18 (verifier: assay-verifier-app[bot], non-implementer, claude-opus-5-5)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go build ./... && go test ./cmd/deskapps/ -count=1 -timeout 300s > "$O" 2>&1 && grep -qE -e '^ok[[:space:]]+[^[:space:]]+/cmd/deskapps[[:space:]]' "$O"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `D=$(mktemp -d) && trap 'rm -rf "$D"' 0 && cd tools/desk && go build -o "$D/deskapps" ./cmd/deskapps && "$D/deskapps" init --tier team --org example --no-browser --dry-run > "$D/out" 2>&1 && grep -qE -e 'http://127\.0\.0\.1:[0-9]+/' "$D/out" && grep -q -e 'example-read' "$D/out" && grep -q -e 'example-act' "$D/out" && grep -cE -e 'http://127\.0\.0\.1:[0-9]+/' -e 'example-read' -e 'example-act' "$D/out" \| grep -x 3` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestManifestTierCountsAndDuties$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestTierCountsAndDuties' "$O" > /dev/null && grep -q -e 'family tier: 6 manifests' "$O" && grep -q -e 'team tier: 2 manifests' "$O" && grep -q -e 'requiredDuties covered' "$O" && grep -cE -e 'family tier: 6 manifests' -e 'team tier: 2 manifests' -e 'requiredDuties covered' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInPage$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInPage' "$O"` | pass exit=0 sandbox=container-netns | sha256:bc14b29c1b8a | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestNoSecretInLogs$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestNoSecretInLogs' "$O"` | pass exit=0 sandbox=container-netns | sha256:7aaea290a3ab | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestCallbackBadState$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestCallbackBadState' "$O"` | pass exit=0 sandbox=container-netns | sha256:be49afdfa481 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindLoopbackOnly$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindLoopbackOnly' "$O"` | pass exit=0 sandbox=container-netns | sha256:405e5ff56935 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemMode$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemMode' "$O"` | pass exit=0 sandbox=container-netns | sha256:b7fdf9f0a8b2 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBindingsWritten$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBindingsWritten' "$O" > /dev/null && grep -q -e 'REVIEWER_APP=example-act' "$O" && grep -q -e 'WORKER_APP=example-act' "$O" && grep -q -e 'READ_APP=example-read' "$O" && grep -cE -e 'REVIEWER_APP=example-act' -e 'WORKER_APP=example-act' -e 'READ_APP=example-read' "$O"` | pass exit=0 sandbox=container-netns | sha256:1121cfccd591 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -c -e '^## Measured$' docs/desk-tools/deskapps.md \| grep -x 1 && grep -q -e 'throttle' docs/desk-tools/deskapps.md && grep -q -e 'org owner' docs/desk-tools/deskapps.md && grep -q -e 'Enterprise Server' docs/desk-tools/deskapps.md && grep -cE -e 'throttle' -e 'org owner' -e 'Enterprise Server' docs/desk-tools/deskapps.md` | pass exit=0 sandbox=container-netns | sha256:70df52893449 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go run ./cmd/muhar -j 2 -spec cmd/deskapps/mutations.json > "$O" 2>&1 && grep -F -e 'Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate' "$O"` | pass exit=0 sandbox=container-netns | sha256:17e923e0b29c | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `git merge-base --is-ancestor 08d96323a459d4f30a5ba2244d6e1109d7464b3a HEAD && o=$(statusgen --root . --consumers --brief apps-installer/02 --delivery 08d96323a459d4f30a5ba2244d6e1109d7464b3a --base ca81ea0a960387bb34f9dbc22b188802097d5251 2>&1) && printf '%s\n' "$o" \| grep -q '^summary: 3 corroborated, 0 disproved, 1 unchecked'` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestRunInitManifestAndTierMutuallyExclusive$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestAndTierMutuallyExclusive' "$O"` | pass exit=0 sandbox=container-netns | sha256:3942ab5528fe | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesRedirectURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesRedirectURL' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestRunInitManifestBadFileReportsAndExits$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestRunInitManifestBadFileReportsAndExits' "$O"` | pass exit=0 sandbox=container-netns | sha256:3d020d691cd5 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 15 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestLoadManifestFileRefusesHookURL$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestLoadManifestFileRefusesHookURL' "$O"` | pass exit=0 sandbox=container-netns | sha256:6dbf239688f8 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 16 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestBuildManifestJSONOmitsHookAttributesTierPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestBuildManifestJSONOmitsHookAttributesTierPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsManifestPath$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsManifestPath' "$O" > /dev/null && go test ./cmd/deskapps/ -run '^TestManifestJSONOmitsHookAttrsWhenUnset$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestManifestJSONOmitsHookAttrsWhenUnset' "$O"` | pass exit=0 sandbox=container-netns | sha256:abd9db07cd85 | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `O=$(mktemp) && trap 'rm -f "$O"' 0 && cd tools/desk && go test ./cmd/deskapps/ -run '^TestPemNeverWrittenOnOrgOwnerMismatch$' -count=1 -timeout 300s -v > "$O" 2>&1 && grep -F -e '--- PASS: TestPemNeverWrittenOnOrgOwnerMismatch' "$O"` | pass exit=0 sandbox=container-netns | sha256:509e26ca871d | 2026-12-18 | assay-verifier-app[bot] @ 8208c2662264 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:ab8102fad497ab23840a6f23b5eeca356bdaff2e4c7ba978116f5f9e4c4066a4
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9183 run=f8a33f102e261f24bb8abe6cfc2b3515878ddf1f333a958251e9e5d8e0031fb7 source=8208c2662264ec12ee8b43f9df567e37b5afa45a brief=docs/streams/apps-installer/brief-02-deskapps-manifest-flow.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=f8a33f102e261f24bb8abe6cfc2b3515878ddf1f333a958251e9e5d8e0031fb7 source=8208c2662264ec12ee8b43f9df567e37b5afa45a tree=sha256:ab8102fad497ab23840a6f23b5eeca356bdaff2e4c7ba978116f5f9e4c4066a4 witness=sha256:8970a91a97ffcce1bb69936d4d5ece980ad87a2227a9c18bb6ab67db6daaf5d2 opened=2026-12-18T16:30:18Z closed=2026-12-18T16:42:55Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Source under verification: `8208c2662264ec12ee8b43f9df567e37b5afa45a` (merged main; delivering PR medici-finance/assay#1260, squash commit `08d96323a459d4f30a5ba2244d6e1109d7464b3a`). This is a re-verify woken by changed inputs since the 2026-12-14 pass at `56d93ff7`. Admission: `deskdispatch --check-verifier` rc=0 before any row (run `f8a33f102e26`, attestation record medici-finance/assay#9183, model claude-opus-5-5, tier strong, desk tools v1.0.104), and rc=0 again after this Evidence edit.
Lane: `statusgen verifyrun --sandbox=container-netns`, all 17 rows, in pinned image `ghcr.io/medici-finance/verify-runner@sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5` (linux/arm64, `--pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges`, run as the host UID/GID from the open step's `--user`, home and receipt mounted read-only, module cache and git history from `--open-bracket` mounted read-only, `GOPROXY=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly`, exec-capable tmpfs for row scratch), with the open and close bracket on the host under statusgen v1.0.104.

`statusgen verifyrun --bracket-digest --witness witness.md` → `bracket=L24 header=L1 witness=sha256:8970a91a97ffcce1bb69936d4d5ece980ad87a2227a9c18bb6ab67db6daaf5d2 recorded=sha256:8970a91a97ffcce1bb69936d4d5ece980ad87a2227a9c18bb6ab67db6daaf5d2 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1` (before landing). With `--credit --source 8208c2662264ec12ee8b43f9df567e37b5afa45a` the same read printed `credit=could-not-check`, because the witness file was not yet in a git work tree; credit is read on the landed brief.

#### Rows outside the bracket

None. All 17 rows ran inside the closed bracket.

#### Fail-first

The brief's risk line is all `no`, so this pass ran without `--fail-first` and the witness has no Base column. Earlier passes selected row 14 for fail-first and recorded it unproven at base `ca81ea0a9603`. This pass makes no fail-first claim either way.

#### Row accounting

- Rows in the Verify table: 17, all `check:ci` (rows 5 and 6 also `+mutation`).
- Ran in the bracket: 17 (1–17). Passed at head: 17. Failed: 0. Could-not-run: 0.
- Attempt 1 (open step 2026-12-18T16:29:51Z, bracket opened 16:30:18Z after the module download; container 16:38:43Z to 16:42:44Z; closed 16:42:55Z): 17 rows. This attempt is the witness above. It is uncredited at hand-back because credit can only be read on the landed brief.
- One earlier open-step invocation, at about 16:29Z, was refused as a usage error before any receipt was written or any row ran: the git-history directory named on the command line already existed. Only that argument was corrected.

#### Changes since the previous pass

- `ad7800167e` (medici-finance/assay#8893) adds `actions_variables:read` to the family-tier `verifier` manifest and to the team-tier `<prefix>-act` manifest. It also adds a per-App permission table to the deskapps desk-tools doc and a new test, TestManifestActionsVarsRead. The grant is read-only; `actions_variables:write` appears only in a comment saying it is never granted.
- Nothing else changed under the deskapps command directory. The forge-ban allowlist gained seven lines of allowances; its invocation ceiling is unchanged at 6.
- The pinned image and desk tools moved from v1.0.101 to v1.0.104.

#### Divergence from the brief's facts (no Verify row affected)

The brief's Context facts give the tier manifests' permission sets: family-tier CI-read for reviewer, worker and desk, `administration:read` for reviewer and desk, and the team-tier `-act` set ending at `administration:read`. At this source the family `verifier` and the team `-act` manifests also carry `actions_variables:read`. No Verify row pins the exact sets: row 3 checks manifest counts and that requiredDuties are covered, and it passes. So no acceptance obligation fails. The facts predate medici-finance/assay#8893 (still open), and the desk may want to route an amendment to the facts.

#### Open obligations

- The Measured section of the deskapps desk-tools doc still records the three facts (throttle, org owner, Enterprise Server) as "Assumed, pending measurement". The Ground-rules measurement obligation stays open: medici-finance/assay#2811 read open on 2026-12-18. Row 10's grep passes because it checks that the section exists, not that the facts were measured. Measuring them needs a live GitHub App Manifest flow, which this offline verifier may not run.

#### Risk-bearing values (enumerated at 8208c266; brief risk is all `no`, gate model)

RISK-VALUE: DERIVED — state nonce length `make([]byte, 24)` @ tools/desk/cmd/deskapps/records.go:28 — 192 bits from crypto/rand, so a callback's state cannot be guessed; this is the nonce layer the brief names.
RISK-VALUE: DERIVED — key directory mode `0o700` @ tools/desk/cmd/deskapps/records.go:39,42 — owner-only directory around the private keys, matching desktoken's credential-path discipline.
RISK-VALUE: DERIVED — PEM and apps.env mode `0o600` @ tools/desk/cmd/deskapps/records.go:50,53 — the brief's Records fact (PEM 0600, webhook secret 0600); row 8 checks it.
RISK-VALUE: DERIVED — listener `127.0.0.1:%d`, fallback `127.0.0.1:0` @ tools/desk/cmd/deskapps/server.go:390,395 — loopback-only bind, falling back to the next free loopback port, as the facts require; row 7 checks it.
RISK-VALUE: DERIVED — redirect `http://127.0.0.1:%d/callback` @ tools/desk/cmd/deskapps/server.go:161 — built from the port actually bound, per the facts.
RISK-VALUE: DERIVED — owner check `wantOwner == "" || cr.Owner.Login == "" || !strings.EqualFold(...)` @ tools/desk/cmd/deskapps/server.go:287 — an empty owner on either side refuses, so the independent owner layer fails closed; row 17 checks it.
RISK-VALUE: DERIVED — `branchProtectionRead = "administration:read"` @ tools/desk/cmd/deskapps/manifest.go:33, teamReadPerms @ manifest.go:44-47 — read-only grant, matching the brief's tier facts; no `administration:write`.
RISK-VALUE: DERIVED — `actionsVariablesRead = "actions_variables:read"` @ tools/desk/cmd/deskapps/manifest.go:41, appended for the family `verifier` only @ manifest.go:127-129 and to teamActPerms @ manifest.go:50-54 — read-only. It lets the verifier read the repository Actions variable that names its sweep set, which GitHub otherwise answers with a 403. Write is never granted, so the App cannot rewrite the variable it trusts. This goes beyond the brief's tier facts (above).
RISK-VALUE: DERIVED — `githubAPIBase = "https://api.github.com"` @ tools/desk/cmd/deskapps/convert.go:27 — the documented conversion endpoint, `POST /app-manifests/{code}/conversions`.
RISK-VALUE: DERIVED — `allowedInvocationCeiling = 6` @ tools/desk/internal/forgeban/allowlist.go:94 — unchanged by the allowances added since the previous pass, which derived it.
RISK-VALUE: DERIVED — cell-identity refusal `deskkit.CheckCellIdentityHome()` returning `deskkit.ExitRefused` @ tools/desk/cmd/deskapps/main.go:76-78 — runs after flag parsing and before any manifest is read, port bound or file written, so a mismatched config home refuses with nothing written.
RISK-VALUE: reversible knob — `maxConversionBytes = 1 << 20` @ tools/desk/cmd/deskapps/convert.go:23 — one App's credentials run to a few KiB, so 1 MiB leaves ample headroom, and an over-cap answer is refused rather than truncated.
RISK-VALUE: reversible knob — `throttleTimeout = 10 * time.Minute` @ tools/desk/cmd/deskapps/server.go:50 (brief fact; pending live measurement, medici-finance/assay#2811).
RISK-VALUE: reversible knob — sweep ticker `15 * time.Second` @ tools/desk/cmd/deskapps/server.go:351; client timeout `20 * time.Second` @ tools/desk/cmd/deskapps/convert.go:30; default port `41873` @ tools/desk/cmd/deskapps/main.go:66.

#### Verdict

**VERIFY: BLOCKED** — at merged main 8208c2662264ec12ee8b43f9df567e37b5afa45a the closed-bracket container witness (verdict=match) passes all 17 rows. The Ground-rules measurement obligation is still open (medici-finance/assay#2811), a human action. No product defect found.

## Review
Gate: model. Reviewer records verdict + date in the stream README table. Reviewer answers the two
core-system questions: (1) the single control between a foreign callback and a written key is the
state nonce (the record-side match is that check; the loopback bind is a precondition, not a layer)
— is the owner check on the conversion result an acceptable independent second layer? (2) rows 6 and
7 break the nonce/bind layer; row 17 bypasses it with a valid `state` and a FOREIGN App's `code` —
does it prove the owner check catches the fault with the upper layer bypassed?
