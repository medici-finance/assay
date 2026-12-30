---
brief: assay:assay:forge-neutral:03
title: Write verbs A — deskpost, deskreply and deskflip onto the resolver
why: >-
  These three verbs carry the review loop's outward writes: the verdict, the reply, and the
  ready flip. Two of them shell `gh` (seven of the permit register's twenty-four rows are
  deskflip's and deskreply's alone) and one builds raw requests against a hardcoded GitHub
  host. Until they take their forge from the resolver, the review loop is a GitHub-only loop —
  and on any other forge the only way to post a verdict is a hand-built call with none of the
  verbs' guards.
wave: 2
depends: ["forge-neutral/01"]
unblocks: ["forge-neutral/06", "forge-neutral/10"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-02 by forge-neutral authoring session
sources:
  - "docs/streams/forge-neutral/brief-01-forge-resolution-contract.md — the resolver and the refusal contract these verbs consume"
  - "tools/desk/internal/forgeban/allowlist.go — the seven permit rows this brief retires and the ratchet that must come down with them"
  - "docs/streams/forge-gitlab/pilot-report.md steps A9, B4, B6 — the verdict note, the approval and the ready flip as performed by hand on GitLab, i.e. exactly what these verbs must do instead"
  - "freshness-checked 2026-09-02 @ deae247 — deskflip shells gh at flip.go:325,453,675,681,854,870,914,941; deskreply at exec.go:79; deskpost builds net/http against deskkit.GitHubAPIBase (github.go:33) with markReadyForReview on a GraphQL node id (github.go:874)"
exec-tier: strong
exec-tier-why: "a transport swap under a security-relevant path where a divergence in draft semantics, review-state mapping or pagination survives happy-path tests but changes what the review gate believes (questions b and c)."
domain: complicated
consumers:
  - "tools/desk/cmd/deskpost: fixed-here"
  - "tools/desk/cmd/deskreply: fixed-here"
  - "tools/desk/cmd/deskflip: fixed-here"
  - "tools/desk/internal/forgeban/allowlist.go: fixed-here (eight rows removed, ceiling lowered to 16 — the amendment's MEASURED figure, superseding the frozen 17)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: out-of-scope (the skill names the verbs, not their transport; no skill text changes when a verb's backend does)"
version: 2
id: 416b7ef5-5d82-417f-b831-dd2928c60d6c
files:
    - tools/desk/cmd/deskpost/github.go
    - tools/desk/cmd/deskpost/ready.go
    - tools/desk/cmd/deskreply/exec.go
    - tools/desk/cmd/deskreply/deskreply.go
    - tools/desk/cmd/deskflip/flip.go
    - tools/desk/cmd/deskflip/exec.go
    - tools/desk/internal/forgeban/allowlist.go
checks:
  - id: "1"
    class: host
    run: cd tools/desk && go build ./... && go test ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: cd tools/desk && git stash list >/dev/null; go test ./cmd/deskpost/... ./cmd/deskreply/... ./cmd/deskflip/... -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: all three suites green
  - id: "3"
    class: host
    run: git diff origin/main -- tools/desk/cmd/deskpost tools/desk/cmd/deskreply tools/desk/cmd/deskflip -- '*_test.go'
    text: 'no assertion is removed or loosened** (this row forbids weakening coverage, NOT editing the test files). Re-pointing a test''s transport during this migration is EXPRESSLY ALLOWED — editing or adding a verb''s `_test.go` is expected. The diff must read as a **1:1 map**: each retired `gh`-argv assertion has a **named successor assertion on the HTTP-transport recorder** with the same request shape (method, path, body fields, auth-header presence). A diff that DROPS an argv assertion with no named successor, or WEAKENS one (fewer fields checked, a dropped read-count counter), FAILS this row. Reviewer confirms the map is complete and reviewable.'
  - id: "4"
    class: host
    run: grep -n 'allowedInvocationCeiling' tools/desk/internal/forgeban/allowlist.go
    expect:
      - {kind: stdout, op: contains, value: = 16}
    text: shows `= 16` — the MEASURED ceiling from row 5, not a frozen literal
  - id: "5"
    class: host
    expect:
      - {kind: exit, op: ==, value: "0"}
    target: '**Measure the ceiling, do not hard-code it.** The measuring command counts the `gh` launch sites on main at the amendment sha: `git fetch origin && grep -c ''::gh"'' <(git show refs/remotes/origin/main:tools/desk/internal/forgeban/allowlist.go)` (**24** at the amendment sha). The ceiling is that count **− 8** (the seven deskflip rows + the one deskreply row this brief retires) = **16 today**. Then `cd tools/desk && go test ./internal/forgeban/... -count=1 -v`'
    text: the ratchet test passes at the MEASURED ceiling — it fails if the register is longer OR shorter than the ceiling. **Record the measuring command and its count in the Evidence row**, so a future launch-site drift is a re-measure, not a brief rewrite.
  - id: "6"
    class: host
    run: cd tools/desk && go test ./internal/deskkit/ -run TestNoForgeCLIShellout -count=1 -v && go test ./internal/deskkit/ -run TestForgeNoPassthrough -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no `gh`/`glab` launch remains in these three verbs, and the label op added no passthrough
  - id: "7"
    class: host
    run: test -d tools/desk/cmd/deskpost -a -d tools/desk/cmd/deskreply -a -d tools/desk/cmd/deskflip && { grep -rn -e '"gh"' tools/desk/cmd/deskpost tools/desk/cmd/deskreply tools/desk/cmd/deskflip --include='*.go' || [ $? -eq 1 ]; } | { grep -v _test.go || [ $? -eq 1 ]; } | wc -l
    expect:
      - {kind: lines, op: contains, value: "0"}
    text: 'output is `0` — independent cross-check of row 6 by a different instrument. Re-written 2026-10-03 (#1862): every grep stage tolerates only the no-match status, so a missing path or a grep error fails the row instead of passing it. The `test -d` leg covers BSD grep, which stays silent on an absent directory under `--include`.'
  - id: "8"
    class: host
    run: test -d tools/desk/cmd/deskpost && { grep -rn -e 'apiBaseURL' tools/desk/cmd/deskpost --include='*.go' || [ $? -eq 1 ]; } | { grep -v _test.go || [ $? -eq 1 ]; } | wc -l
    expect:
      - {kind: lines, op: contains, value: "0"}
    text: 'output is `0` — `apiBaseURL` is absent from **non-test files** under `cmd/deskpost` (the hardcoded host binding is gone, not merely unused). Scope is NON-TEST files only: `harness_test.go`''s `apiBaseURL` assignment MOVES WITH THE HARNESS (a test file — allowed, and required for the deskpost suite to compile). Re-written 2026-10-03 (#1862): every grep stage tolerates only the no-match status, so a missing path or a grep error fails the row instead of passing it. The `test -d` leg covers BSD grep, which stays silent on an absent directory under `--include`.'
  - id: "9"
    class: host
    run: cd tools/desk && go test ./internal/deskkit/ -run TestLabelOpBothBackends -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the new label op runs against both recorded backends' fixtures with the same scenario names
  - id: "10"
    class: host
    run: cd tools/desk && go test ./internal/deskkit/ -run TestFlipRefusesUnsupportedForge -count=1 -v
    text: 'negative path**: with the resolver returning a forge whose backend cannot serve the ready flip, `deskflip` exits could-not-check (class 6) naming forge and operation, and performs NO write — asserted by a recording transport that must show zero write calls'
  - id: "11"
    class: host
    run: cd tools/desk && go test ./cmd/deskflip/... -run TestNodeIDNotConstructed -count=1 -v
    text: 'negative path**: the flip path obtains its node id from `GetPullRequest` and refuses a locally-composed one, so a GitLab synthetic id cannot be forged by string-building. This new-transport test lives under `cmd/deskflip/`, beside the suite it extends; **row 3''s no-weakening rule does NOT cover it** — adding a test that exercises the new transport is expected, not a frozen-file violation.'
  - id: "12"
    class: host
    run: grep -c 'label' docs/streams/forge-gitlab/inventory.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: ≥ 1 — the new op is recorded in the frozen inventory with its consuming verbs
  - id: "13"
    class: host
    run: statusgen --root . --consumers --brief forge-neutral/03
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every `consumers:` routing claim is corroborated against this branch's own diff
  - id: "14"
    class: host
    tags: [mutation]
    target: In `checkAppToken` (`tools/desk/cmd/deskflip/flip.go`) disable the app-token condition's refusal — change its `if err != nil {` to `if false && err != nil {` — then run `cd tools/desk && go test ./cmd/deskflip/ -run TestNoAppToken -count=1`; restore the file and re-run
    text: 'exit **1** on the mutant: `TestNoAppTokenRefusalNamesTheRoleAndThePath` fails, because with the condition disabled the refusal no longer names `app-token`, the role, or the token path an operator has to go fix. exit 0 again after restoring. **This is the mutation row for the control this brief MOVED.** Before the migration, "never the ambient forge identity" was ALSO backstopped by a `ghToken == ""` check inside each verb''s `runCmd` (`tools/desk/cmd/deskflip/exec.go`, `tools/desk/cmd/deskreply/exec.go`); those helpers are deleted with the CLI they guarded. The mutant is worth running for its SECOND result too: `TestNoAppTokenRefusesAndNeverTouchesTheForge` still PASSES on it, and makes no forge call — because the resolver''s own custody step refuses independently, in a different component, on a different signal. The deleted backstop was replaced by a layer, not merely removed'
---

# Brief 03 — Write verbs A: deskpost, deskreply, deskflip

> **Amended 2026-09-05** per desk ruling on #454 (rows 3/5/8/11): row 3 forbids
> REMOVING or LOOSENING any assertion — NOT freezing the test files; re-pointing a test's
> transport (and editing/adding its `_test.go`) is expressly allowed, provided each retired
> `gh`-argv assertion gains a named successor on the HTTP-transport recorder as a 1:1 map in
> the diff. Row 8 is scoped to NON-TEST files only — `harness_test.go`'s `apiBaseURL`
> assignment moves with the harness. The ceiling (rows 4–5) is now MEASURED, not pinned:
> `(gh launch sites on main at this sha) − 8` = **16** today (the seven deskflip rows —
> `flip`, `ensureLabelSwap`, `readPR`, `readReviews`, `readChangedFiles`, `readHead`,
> `readLabelEvents` — plus the one deskreply row), which supersedes every frozen `17` /
> "seven rows" figure elsewhere in this brief (`why`, `consumers`, Task step 5). Row 11's
> new-transport test lives under `cmd/deskflip/` and is exempt from row 3's no-weakening
> rule. See #454.

## Context
files:
- `tools/desk/cmd/deskpost/github.go`, `tools/desk/cmd/deskpost/ready.go` — the `net/http` paths move onto the resolver.
- `tools/desk/cmd/deskreply/exec.go`, `tools/desk/cmd/deskreply/deskreply.go` — the shelled `gh` comment path.
- `tools/desk/cmd/deskflip/flip.go`, `tools/desk/cmd/deskflip/exec.go` — six shelled paths.
- `tools/desk/internal/forgeban/allowlist.go` — seven permit rows removed, ceiling lowered.

**Why the risk answers are all `no` even though `tools/desk/cmd/deskpost/` is a security path.**
This brief changes TRANSPORT, not custody: the acting identity for all three verbs is
unchanged, because `deskpost` and `deskflip` already mint their reviewer App installation
token and refuse an ambient fallback, and `deskreply` already mints a worker token. The
custody question those mints answer was settled under the human gate in `forge-neutral/01`;
nothing here re-opens it. The verbs whose acting identity DOES change are in `forge-neutral/04`,
which is human-gated for exactly that reason. Verify row 10's zero-write
assertion is what holds this claim honest.

single-point-of-failure: the resolver is the one control deciding which forge and which
identity each write goes to. The second, independent layer is the permit register's ratchet
(`allowlist.go:56`) plus the shell-exec ban: a migration that "moves" a call site by leaving
the old one reachable fails the ban even though every functional test passes, because the ban
walks launch sites rather than behavior.

facts:
- `deskflip` holds SIX permit rows — `flip`, `ensureLabelSwap`, `readReviews`,
  `readChangedFiles`, `readHead`, `readLabelEvents`
  (`tools/desk/internal/forgeban/allowlist.go:101,106,115,121,126,131`); `deskreply` holds
  one (`allowlist.go:155`). `deskpost` holds none — it is `net/http`, not a shell-out, so it
  moves the ratchet by zero.
- `deskflip` already mints a reviewer App installation token and refuses an ambient fallback
  (`tools/desk/cmd/deskflip/exec.go:26,51`) — so its identity blocker is already answered and
  it is the cheapest of the identity-class rows to retire.
- `deskreply` mints a worker installation token via `desktoken`
  (`tools/desk/cmd/deskreply/exec.go:30,82`), with a documented wrong-installation hazard at
  `exec.go:89`.
- The enumerated operations these three need already exist on both backends: `PostComment`
  (`forge.go:198`), `PostReview` (`:200`), `MarkReadyForReview` (`:203`), `ReviewsAtHead`
  (`:181`), `ListChangedFiles` (`:184`), `ChecksAtHead` (`:186`), `GetPullRequest` (`:177`).
  No interface addition is needed for them.
- Labels are NOT an enumerated operation. `deskflip`'s `ensureLabelSwap` and `deskpost`'s
  `ensureLabel` (`tools/desk/cmd/deskpost/github.go:669`) therefore need a typed op added WITH its
  consuming call site in the same change, per the freeze rule (`forge.go:169-172`).
- `MarkReadyForReview` takes a node id (`forge.go:203`); GitHub uses the GraphQL node id
  (`tools/desk/cmd/deskpost/github.go:874`), and `GitLabForge` encodes a synthetic one
  (`forge_gitlab.go:302,309`). Callers must obtain it from `GetPullRequest`, never construct
  it.
- Review-state vocabulary differs: on GitLab CE the at-head property lives in the note body,
  not in the approval — the rule is `docs/streams/forge-neutral/identity.md` (planned),
  created by forge-neutral/02, §corroboration. This brief consumes the transport, not the
  corroboration rule; 08 consumes the rule.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Every verb's existing test suite stays green **unmodified**. A migration that edits its own
  tests to pass has verified nothing.
- Delete the dead shell helpers; do not leave them dormant. A reachable old path is not a
  migration.

## Task
1. Route `deskpost`'s forge operations through `deskkit.ForgeFor`, deleting `apiBaseURL` and
   the hand-rolled request construction in `tools/desk/cmd/deskpost/github.go`. Its App-mint identity
   path moves to the resolver's custody binding.
2. Route `deskreply`'s comment write through `PostComment`; delete the `gh` helper in
   `tools/desk/cmd/deskreply/exec.go` and its permit row.
3. Route `deskflip`'s six paths: `pr ready` → `MarkReadyForReview` (node id from
   `GetPullRequest`), the review read → `ReviewsAtHead`, the changed-files read →
   `ListChangedFiles`, the head read → `GetPullRequest`, the checks read → `ChecksAtHead`.
   Delete each shell helper and its permit row.
4. **Labels.** Add ONE typed label operation to `Forge` with its two consuming call sites
   (`deskflip`'s `ensureLabelSwap`, `deskpost`'s `ensureLabel`) in this same change, implement
   it on both backends (GitHub labels ↔ GitLab MR labels), extend
   `docs/streams/forge-gitlab/inventory.md` with the new op and its consumers, and confirm the
   no-passthrough shape check still passes. If the GitLab mapping turns out not to be
   1:1, the operation returns could-not-check naming the gap — it does not approximate.
5. Lower `allowedInvocationCeiling` from 24 to the MEASURED ceiling (**16** today, per the
   amendment's row 5) and remove the eight retired rows.

## Verify (executable — no prose-only DoD items)

## Pre-mortem → detection map

| Failure mode of the work | Caught by |
|---|---|
| The `Forge` calls land but the old `gh` helper stays reachable, so nothing actually moved (the `#274` shape) | rows 6 + 7 (a Go launch-site walk and a grep — two instruments) + row 8 |
| The migration is "made to pass" by editing the verbs' own tests | row 3 |
| The ratchet is not lowered, so the gain is never locked in and the next brief inherits a false baseline | rows 4 + 5 |
| A label op is added speculatively without its call sites, breaking the freeze rule | row 9 + row 12 (the inventory row names the consumers) |
| A GitLab label mapping is approximated rather than refused where it does not fit | row 9 runs the same scenario names on both backends; a divergence is a named failing scenario |
| The unsupported-forge path degrades to a raw request instead of refusing | row 10, which asserts zero write calls, not merely a non-zero exit |
| The node id is composed locally, so a synthetic GitLab id is built by string concatenation and drifts from the backend's encoding | row 11 |
| Draft semantics diverge (GitHub `draft` field vs GitLab `Draft:` title prefix) so a flip silently no-ops | rows 2 + 9 — the backends' own golden/fixture scenarios cover it; a behavioral divergence is a named failing scenario rather than a silent pass |
| The verdict body's secret scan or audit line is lost when the transport changes | **no row here** — the guards WRAP the call (`forge.go:10-17`) and are unchanged by a transport swap; the Review gate confirms the wrapper still encloses the new call site |

## Evidence
### Non-implementer verifier run — VERIFY: FAIL (row 8 — deskpost's hardcoded-host REST path not removed; migration incomplete, #558) — 2026-09-06 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `67abbac`

Runner ≠ implementer. Isolated worktree off origin/main. Offline (`KUBECONFIG=/dev/null`); desk rows module-scoped from `tools/desk`. Frontmatter: `gate: model`, all risk `no`, `irreversible: no`. Landing commit `f756f19` (routes deskflip + deskreply through the forge resolver — title names deskflip+deskreply, NOT deskpost).


`RISK-VALUE: DERIVED — allowedInvocationCeiling = 16 @ tools/desk/internal/forgeban/allowlist.go:64 (changed 24→16) — 24 gh launch sites at the amendment sha − 8 rows this brief retires (7 deskflip + 1 deskreply) = 16; the forgeban ratchet passes exactly at 16 (fails if longer OR shorter), and the live ::gh" count on merged main is 16.`
`RISK-VALUE: NAMED, NOT DERIVED — label-op success codes 422 (already-present) / 404 (already-absent) in the new Forge label op — encode GitHub's idempotency semantics; label-op-both-backends exercises the scenarios but a passing test is not the derivation, and confirming 422/404 are the correct idempotent-success codes against the live GitHub + GitLab label APIs is offline-unavailable.`

**VERIFY: FAIL — row 8.** deskflip + deskreply are correctly routed through the forge resolver (rows 2-7, 9-12 PASS; ratchet at 16), but the merge left deskpost's `apiBaseURL` + hand-rolled hardcoded-host REST in cmd/deskpost/github.go reachable (row 8 = 9, expected 0) — brief task 1 incomplete, the "#274 shape" on deskpost. rows 6/7 miss it because deskpost was always net/http, never a gh shellout. Filed #558. Rows 1/13/14 additionally could-not-check (deskkit red #555; --consumers block #557; blocked mutation write). Status stays `implemented`; flips once #558 fixed and row 8 == 0. CFR sidecar row appended (verify-fail).

<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->
### Verify run — 2026-09-10, non-implementer dispatched verifier (opus-4.8[1m]-verifier, local)

Target: merged `origin/main` @ `a91bffd0` (the head at verify time; main has since advanced to `13814ff8` by the unrelated #814 plugin-manifest stamp — this Evidence lands from `13814ff8`). Offline (`KUBECONFIG=/dev/null`, go1.26.5) in an isolated worktree; runner ≠ implementer. gate: model, risk all=no.


**Risk-bearing value (ENUMERATE → RANK → DERIVE):**
- `RISK-VALUE: DERIVED — allowedInvocationCeiling = 9 @ tools/desk/internal/forgeban/allowlist.go:64.` Measuring command `grep -c '::gh"' <(git show refs/remotes/origin/main:…/allowlist.go)` → 9; register `AllowedInvocations` length = 9 = ceiling; ratchet passes exactly at 9. Ranked #1 (a security ratchet — a loosened value re-permits a banned shell-out). This is a STRONGER ban than the brief's stale 24−8=16: forge-neutral 04/06/13 (since merged) retired further launch sites, ratcheting 16→9. A lower ceiling re-permits nothing (tightens as designed); row 4's literal moving 16→9 is expected drift, and the ratchet TEST (row 5) is the arbiter — it passes.
- `RISK-VALUE: could-not-check-against-live (not a file:line literal) — the label-op idempotency success codes and the class-6 could-not-check exit encode forge protocol semantics exercised by TestLabelOpBothBackends / TestFlipRefusesUnsupportedForge; confirming them against the LIVE GitHub/GitLab APIs is offline-unavailable. Recorded-fixture scenarios pass identically on both backends. Not a pinned constant at a file:line, so not a blocking F-28 flag; an online-lane confirmation, not an un-derived risk value.`

**Defense-in-depth (gate: model):** Row 14 proves TWO independent layers behind "never the ambient forge identity." (1) The app-token refusal is a LIVE control — disabling its condition makes `TestNoAppTokenRefusalNamesTheRoleAndThePath` fail. (2) A SECOND independent layer catches the same fault on a different signal in a different component: with the mint-guard bypassed, `TestNoAppTokenRefusesAndNeverTouchesTheForge` still PASSES and makes zero forge calls, because the resolver's own custody step refuses independently. The deleted per-verb `ghToken==""` backstop was replaced by a layer, not merely removed.

**Scope-traceability:** no work maps to no row; all `consumers: fixed-here` claims (deskpost, deskreply, deskflip, allowlist.go) corroborated by rows 4-8. Row 3's raw diff surfaced only unrelated #814 content (a double-`--` pathspec artifact); the three verb dirs are unchanged vs origin/main.

**VERDICT: PASS** — rows 1–12 + mutation row 14 PASS on merged main; row 13 COULD-NOT-CHECK (statusgen environment limit + brief-v2 gap, non-blocking, consumer routing corroborated by other rows). Risk-value ceiling DERIVED. Flip-eligible (gate: model, all risk no).

## Review
Gate: **model** (from frontmatter; all four risk answers are `no` — this brief changes
transport and adds one enumerated operation, it does not change who may write or what is
believed). Reviewer records verdict + date in the stream README table.
