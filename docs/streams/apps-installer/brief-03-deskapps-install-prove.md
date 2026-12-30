---
brief: assay:assay:apps-installer:03
title: "`deskapps` install + prove — installation poll, fresh mint, scopes-vs-duties, roster write"
why: >-
  A created App with no installation is a key that reaches nothing, and an installed App whose
  grant misses a duty is a role the desk preflight refuses to boot — today the adopter discovers
  both at the first desk boot, hours after the setup they thought was done. Closing the run with
  the same check the preflight runs, on the same freshly minted token, means the install is proven
  before the browser closes.
wave: 3
depends: ["apps-installer/01", "apps-installer/02", "apps-installer/09"]
unblocks: ["apps-installer/07"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-05 by apps-installer authoring session
sources:
  - "./design.md §2 Screen 2 (Install, Verify cells), Screen 3 (Prove), §3 (poll, mint, check), §8 (installed on the wrong account; scopes ≠ duties; cross-org cell)."
  - "`tools/desk/internal/deskkit/preflight.go` — `CheckAppScopes` (`app-scopes-vs-duties`), `requiredDuties` (pull_requests:write, issues:write, contents:write), the `.perms` sidecar written on a FRESH mint, `desktoken <role> --fresh`."
  - "`tools/desk/cmd/deskroster/preflight.go` — the check is already surfaced by `deskroster preflight`; this brief invokes the same code, never a copy."
  - "`docs/adopting-assay.md` roster section: `ASSAY_TRUSTED_BOT_SLUGS=[role=]slug:<bot-user-id>`; the bot USER id is what commits and trust matching key on."
  - "freshness-checked 2026-09-05 @ 38e96f7 (origin/main) — no code polls `/app/installations` with an App JWT; the roster is hand-written by the adopter."
exec-tier: strong
exec-tier-why: >-
  Question (b) — cross-artifact: the bot USER id (for the roster) is a different number from the
  App id (for apps.env) and from the installation id; the three are read from three endpoints and a
  swap passes every local test and breaks trust matching in production.
consumers:
  - "~/.config/assay/roster.env: fixed-here (writes `ASSAY_TRUSTED_BOT_SLUGS` role bindings; refuses to overwrite an existing file — appends a `# deskapps` block only when the keys are absent)"
  - "~/.config/assay/apps.env: fixed-here (`<APP>_INSTALL_ID` filled)"
  - "tools/desk/internal/deskkit/preflight.go: out-of-scope (called, not changed)"
version: 1
id: f474eb0c-4e03-4c10-9199-d3e0e609bc66
files:
    - tools/desk/cmd/deskapps/install.go
    - tools/desk/cmd/deskapps/page/
    - docs/desk-tools/deskapps.md
    - tools/desk/cmd/deskapps/prove.go
    - tools/desk/cmd/deskapps/roster.go
checks:
  - id: "1"
    class: host
    run: cd tools/desk && go build ./... && go test ./cmd/deskapps/ -run Install -count=1 && go test ./cmd/deskapps/ -run Prove -count=1 && go test ./cmd/deskapps/ -run Roster -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: cd tools/desk && go test ./cmd/deskapps/ -run 'TestInstallPollWrongOrg' -count=1 -v 2>&1 | grep -cE -e 'installed on other-org' -e 'still waiting'
    expect:
      - {kind: stdout, op: '>=', value: "2"}
  - id: "3"
    class: host
    run: cd tools/desk && go test ./cmd/deskapps/ -run 'TestProveMissingGrant' -count=1 -v 2>&1 | grep -cE -e 'contents=read \(want write' -e 'exit 5'
    expect:
      - {kind: stdout, op: '>=', value: "2"}
  - id: "4"
    class: host
    run: cd tools/desk && go test ./cmd/deskapps/ -run 'TestRosterBlock' -count=1 -v 2>&1 | grep -cE -e 'reviewer=example-review:4444' -e 'worker=example-act:4242' -e 'read=example-read:4343'
    expect:
      - {kind: stdout, op: excludes, value: reviewer=example-act}
      - {kind: stdout, op: '>=', value: "3"}
    text: ≥ 3 (4242/4343/4444 are the fake bot USER ids, not the fake App ids 1/2/3); the same output never contains `reviewer=example-act`
  - id: "5"
    class: host
    run: cd tools/desk && go test ./cmd/deskapps/ -run 'TestRosterNeverOverwrites' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: an existing `ASSAY_TRUSTED_BOT_SLUGS` line is untouched and the block is printed instead
  - id: "6"
    class: host
    run: cd tools/desk && go test ./cmd/deskapps/ -run 'TestPreflightCatchesSkippedProve' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: with `--skip-prove` and a fake grant missing `issues:write`, a subsequent `deskroster preflight` (in-process) reports `app-scopes-vs-duties` FAILED (the independent lower layer)
  - id: "7"
    class: host
    run: cd tools/desk && go test ./cmd/deskapps/ -run 'TestPerOrgInstallIDs' -count=1 -v 2>&1 | grep -cE -e 'EXAMPLE_ACT_INSTALL_ID=' -e 'EXAMPLE_ACT_INSTALL_ID_ORG2='
    expect:
      - {kind: stdout, op: '>=', value: "2"}
  - id: "8"
    class: host
    run: grep -cE -e '^## Install' -e '^## Prove' docs/desk-tools/deskapps.md
    expect:
      - {kind: stdout, op: ==, value: "2"}
  - id: "9"
    class: host
    run: cd tools/desk && go test ./cmd/deskapps/ -run 'Mutation' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the id-swap mutant is caught by row 4
  - id: "10"
    class: host
    run: statusgen --root . --consumers --brief apps-installer/03
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (routing claims corroborated against the diff)
  - id: "11"
    class: host
    run: 'cd tools/desk && go test ./cmd/deskapps/ -run ''TestProveDistinctApps'' -count=1 -v 2>&1 | grep -c -- ''--- PASS: TestProveDistinctApps'''
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: ≥ 1 — a fake `GET /apps/<slug>` returning the same `id` for `example-act` and `example-review` exits 5 naming both; a permissions set differing from the manifest exits 5 naming the permission
---

# Brief 03 — Install and prove

## Context
files:
- `tools/desk/cmd/deskapps/install.go` (new), `prove.go` (new), `roster.go` (new), tests.
- `tools/desk/cmd/deskapps/page/` — Install and Verify cells, Screen 3.
- `docs/desk-tools/deskapps.md` (planned) — § Install, § Prove.

single-point-of-failure: the scopes check is the ONE control that says the App can do its duties.
The independent lower layer is the desk preflight itself, which runs the identical check at every
role boot from a different process on the token it mints then — a wrong pass here is caught at
first boot, and a wrong fail here cannot mask a real pass there. Row 6 proves the lower layer with
the upper one bypassed (a `--skip-prove` run followed by `deskroster preflight`).

facts:
- Installation URL: `https://github.com/apps/<slug>/installations/new`. After the click, poll
  `GET /app/installations` authenticated with the App JWT (RS256 over the PEM, 9-minute expiry —
  `desktoken` already builds this JWT; reuse, do not re-implement) every 5 s for up to 10 min; an
  installation whose `account.login` equals the target org completes the row; any other login
  renders "installed on `<login>`" with an uninstall link and keeps waiting.
- Bot USER id: `GET /users/<slug>%5Bbot%5D` → `.id` (the roster's `<bot-user-id>`); App id is
  from the conversion; installation id from the poll. Three numbers, three sources.
- Roster block written (only when `ASSAY_TRUSTED_BOT_SLUGS` is absent in `roster.env`; otherwise
  print the block and do not write): `team` → `reviewer=<p>-review:<uid>` plus
  `worker=<p>-act:<uid>,…` for the other five roles plus `read=<p>-read:<uid>` (apps-installer/09:
  the reviewer role has its own App on this tier, so the roster never binds reviewer and worker
  to one login); `family` → one `role=<slug>:<uid>` per role.
  Mode 0600 preserved; a group- or world-writable file is refused (the tools refuse it anyway).
- Prove: `desktoken <role> --fresh` per bound role (three mints for `team` — read, act, review — six for `family`),
  then `deskkit.CheckAppScopes` per role. Tile values per design §2 Screen 3. Exit 0 on a full
  pass; exit 5 with the missing grant named when any role fails; exit 6 when the grant could not
  be read.
- Installation scope tile: `GET /installation/repositories` with the minted token →
  `repository_selection` (`all` or `selected`) and count.
- Distinct-App proof (added 2026-10-15): GitHub's 2026-10-13 App-management changes let
  `GET /apps/<slug>` read a PRIVATE App owned by the same account. Before minting, read each
  created App this way and refuse (exit 5) when two rows share an `id`, or when an App's
  `permissions` differ from its manifest. Measure first which credential the call accepts for a
  private App (the operator's `gh` token, or an App JWT) and record it in
  `docs/desk-tools/deskapps.md` § Prove; if neither works, report NEEDS_CONTEXT, never skip it.
- Cross-org: `--org` may repeat; the install step runs once per org and the bindings gain a
  per-org install id (`<APP>_INSTALL_ID_<ORG>`); a single `<APP>_INSTALL_ID` remains for the
  first org so existing readers keep working.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl.
- Stop at `implemented`.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Never widen a grant, never edit an installation's permissions, never call `gh workflow run`.
- Never overwrite an existing `roster.env` value.

## Task
1. Install cell: open the installation URL for the row's App; poll; render the found org, the
   wrong-org case, and the timeout ("still waiting — click Install, then come back").
2. Records: `<APP>_INSTALL_ID` (and per-org variant), bot user id, into `apps.env` and the state
   file; row → `installed`.
3. Verify cell + Screen 3: fresh mint per bound role via `desktoken … --fresh`, `CheckAppScopes`
   per role, tiles, and the console line per row.
4. Roster write per the facts; print the block when it cannot write.
5. `deskapps init` exit code follows the prove result; `--skip-prove` exists only for row 6 and
   says so in its help text.
6. Docs: § Install, § Prove in `docs/desk-tools/deskapps.md` (planned).
7. `mutations.json`: swap App id and bot user id in the roster write → row 4 red.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time -->

## Review
Gate: model. Reviewer records verdict + date in the stream README table.
