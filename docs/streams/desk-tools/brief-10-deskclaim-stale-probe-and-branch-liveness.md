---
brief: assay:assay:desk-tools:10
title: "`deskclaim stale` + branch-liveness on `acquire` — reclaim a dead session's claim through the tool, not by hand"
why: >-
  A 24-hour sweep of fifteen desk-role and worker session transcripts found one sweep hand-
  stealing a claim five times — "age 1206m, TTL 120m — stealing it" — by deleting the claim
  file and re-creating it. The library under `deskclaim` already holds fail-closed stale logic
  (never reclaim an unreadable claim; cannot-prove-inactive means do not steal). The reason the
  operator still stole by hand is in the CLI: it passes no branch-liveness probe, so every claim
  recorded with `--branch` is un-reclaimable through the tool at ANY age, and the only exit is
  the hand-delete that bypasses every one of those guards — including the flock that closes
  double-dispatch. This brief gives the CLI the probe, a read-only `stale` verb that states the
  verdict with its age and TTL, and an audit line that says "reclaimed" when it did.
wave: 1
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-02 by a worker-desk authoring session, from a 24-hour transcript sweep across
  fifteen desk-role and worker sessions (tallied per session)
sources:
  - "freshness-checked 2026-09-02 @ 547b708 — `tools/desk/cmd/deskclaim/claim.go` § cmdAcquire builds `ClaimConfig{ClaimsDir, StaleClaim}` with NO `BranchActive`; `tools/desk/internal/deskkit/claim.go` § isStale returns not-stale whenever a branch is recorded and `BranchActive == nil` (\"cannot prove inactive => conservative, do not steal\"); verbs are `acquire`, `release`, `list` only — no probe verb; the acquire audit line is identical for a fresh acquire and a reclaim."
  - "The engine that DOES wire the probe, and the comment warning that Branch alone makes claims un-reclaimable: `tools/desk/internal/loopengine/engine.go` (Config.BranchActive) and `tools/desk/internal/loopengine/claim.go`."
  - "The liveness evidence `deskwt` already reads for the same question: `tools/desk/cmd/deskwt/lockreclaim.go` § readSessionBeacon / judgeLock (a session's roster beacon), and `branchcollision.go` § branchHolders (a branch checked out in a registered worktree)."
  - "The library API this stays on top of: `deskkit.Acquire`, `deskkit.IsStale`, `deskkit.ReleaseMatching` (`claim.go`), which already serialise the whole create-or-reclaim decision under one flock."
  - "Brief and Verify shape: `spec/brief-v1.md`; status semantics: `spec/lifecycle-v1.md`."
exec-tier: strong
exec-tier-why: "(c) concurrency and safety plumbing — a liveness probe that answers \"inactive\"
  for a branch that is merely not checked out HERE steals a live claim on another machine, and
  every single-machine test passes."
version: 1
id: 6dbe4f63-1abf-4351-afb9-ec00d099fbcf
files:
    - tools/desk/cmd/deskclaim/claim.go
    - tools/desk/cmd/deskclaim/liveness.go
    - tools/desk/cmd/deskclaim/main.go
    - tools/desk/README.md
checks:
  - id: "1"
    class: ci
    run: cd tools/desk && go build ./... && go vet ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "8"
    class: ci
    run: cd tools/desk && go test ./internal/deskkit/ -run '^TestAcquire' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the library's existing acquire/race/fail-closed tests are unchanged and green with the extended return
  - id: "11"
    class: ci
    run: cd statusgen && go run . --root .. --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
---

# Brief 10 — `deskclaim stale` + branch-liveness on `acquire`

## Dependencies
None. The stale logic, the flock, and both liveness signals exist on main; this brief wires
them into the CLI.

## Context

single-point-of-failure: **the liveness probe's verdict** — a probe that says "inactive" is what
licenses the reclaim. Behind it stand two independent layers, both already present: the **age
floor** (no claim younger than its TTL is examined at all, whatever the probe says) and the
**in-place flock'd rewrite** in `deskkit.Acquire` (two reclaimers cannot both win; an
unreadable claim is never stolen). Independence: the probe fails on a wrong liveness signal,
the age floor on a wrong clock, the flock on a filesystem without locking — different reasons,
different components. This brief adds the probe and must not touch the other two.

files:
- `tools/desk/cmd/deskclaim/claim.go` (`cmdAcquire` wires `BranchActive`; new `cmdStale`)
- `tools/desk/cmd/deskclaim/liveness.go` (planned) — the probe, composed from the two signals
- `tools/desk/cmd/deskclaim/main.go` (usage, `stale` dispatch)
- `tools/desk/cmd/deskclaim/*_test.go`
- `tools/desk/README.md` (contract)

facts:
- claims are machine-local JSON files under the config home's `claims/` dir (`deskclaim`
  header); kinds `route|file|close|verify` gate a single session's own actions; the `dispatch`
  kind's cross-machine form lives on the forge as `refs/dispatch/*` and is OUT OF SCOPE here
  (its reclaim is a forge-side decision with no TTL in this library).
- TTL: `deskkit.DefaultStaleClaim` = 120 minutes; the CLI has no `--ttl` and this brief adds
  none — a caller-chosen TTL is how a live claim gets stolen by a caller in a hurry.
- `isStale` (`tools/desk/internal/deskkit/claim.go`): age ≤ TTL → not stale; unreadable → Unverifiable; branch
  recorded and `BranchActive == nil` → not stale; branch recorded and `BranchActive(branch)` →
  not stale; else stale. The CLI today always lands on the third arm for any `--branch` claim.
- the probe (`liveness.go`), **fail-closed composition — a branch is INACTIVE only when every
  signal it can read says so, and unreadable means ACTIVE**:
  1. the branch is checked out in a registered worktree of `--repo` (`git worktree list
     --porcelain`, the `branchHolders` reading) → ACTIVE;
  2. the claim's `owner` session has a live roster beacon (the `readSessionBeacon` reading from
     `tools/desk/cmd/deskwt/lockreclaim.go`, same beacon dir) → ACTIVE;
  3. `--repo` absent or not a git repo, or the beacon dir unreadable → ACTIVE (cannot prove).
  It never contacts the forge: a branch that exists only on the remote is invisible here, and
  that is accepted because a claim recorded with a branch is protected by the beacon signal too.
- `deskclaim stale --item I [--repo R]`: **read-only**; prints one line
  `item=<I> age=<m>m ttl=<m>m branch=<B or ->  holder=<owner> verdict=<stale|live|unreadable>
  because=<age-under-ttl|branch-checked-out:<path>|beacon-live|no-repo-cannot-prove|old-no-live-signal>`;
  exit **0 stale**, **5 live**, **6 unreadable / missing** (a missing claim is not stale — there
  is nothing to reclaim — and is reported as such). It calls `deskkit.IsStale` with the probe
  wired; it never acquires, releases or rewrites.
- `acquire` audit line distinguishes the two successes: `fresh` vs `reclaimed age=<m>m
  ttl=<m>m prior-owner=<o> because=<…>`; stdout says `reclaimed` when it did. `deskkit.Acquire`
  returns only `acquired bool` today — extend it with a reclaim report (a small struct or a
  second return) WITHOUT changing the create-or-reclaim decision or its locking.
- tests: temp claims dir + temp git repo with a worktree; beacon dir pointed at a temp dir;
  clock via file mtimes (`os.Chtimes`), never sleeps.

## Ground rules
- Never weaken `isStale`'s three fail-closed arms; the probe only supplies the signal the
  fourth arm needs.
- No forge contact from any test or Verify row.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

1. **`liveness.go`**: `branchActiveProbe(repo, beaconDir, owner string) func(branch string)
   bool` composed per the facts, fail-closed; a `because` string alongside for the audit line.
2. **`acquire`**: accept `--repo <path>` (default: the current directory if it is a git repo,
   else no repo → probe answers ACTIVE); wire the probe into `ClaimConfig.BranchActive`;
   extend `deskkit.Acquire` to report fresh-vs-reclaimed with the age; audit + stdout per the
   facts.
3. **`stale` verb**: the read-only probe with the 0/5/6 contract and the one-line report.
4. **Tests**: `--branch` claim older than TTL with the branch checked out → `stale` exits 5,
   `acquire` refuses; same with the worktree removed and no beacon → `stale` exits 0,
   `acquire` reclaims and the audit line says `reclaimed`; younger than TTL → live regardless
   of signals; unreadable claim file (mode 000, skipped as root) → exit 6 from both verbs;
   missing claim → `stale` exits 6 with "no claim"; `--repo` pointing at a non-repo → live;
   a beacon for the owner session present → live even with no worktree; and the NEGATIVE
   control that a concurrent reclaim still yields exactly one winner (the existing
   `Acquire` race test, re-run with the probe wired).
5. **README**: the verdict table, the `because` vocabulary, and the sentence that a hand-delete
   of a claim file bypasses the flock and is never the remedy.
6. **Nothing else.** No `--ttl`, no `--force`, no forge-side reclaim.

## Verify


Pre-mortem → detection map:

| Failure mode of the work | Caught by |
|---|---|
| Probe answers "inactive" when it merely could not look | row 5 |
| Probe ignores the beacon and steals a claim whose worktree is on another machine | row 6 |
| Age floor bypassed by a probe that runs first | row 4 |
| `stale` verb mutates (rewrites mtime, acquires) | row 7 + a row-2 assertion that the claim file's bytes and mtime are unchanged after `stale` |
| Extending `Acquire`'s return breaks the race guarantee | row 8 |
| Audit line says `fresh` for a reclaim | row 3 |
| Forge-side `refs/dispatch/*` claims assumed covered | review-only — the README states the scope boundary in one sentence |

## Evidence
### Non-implementer verifier run — VERIFY: PASS on brief-attributable rows (1-8,11); HELD on rows 9-10 (external whole-module test #555 + whole-dir gofmt drift, git-proven outside the diff) — 2026-09-06 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `5d20ff9`
Runner ≠ implementer (first non-implementer run). Isolated worktree off origin/main. Offline; statusgen from source, not PATH. `gate: model`, all risk `no`, `irreversible: no`. Landing commit `349776b`.


`RISK-VALUE: DERIVED — beaconFreshWindow = 60 * time.Minute @ tools/desk/cmd/deskclaim/liveness.go:36 — INTRODUCED here; byte-identical to the established beacon window @ tools/desk/cmd/deskwt/lockreclaim.go:73 which the brief requires it to mirror, so one definition of "session still there" governs both worktree-lock reclaim and claim reclaim; a divergent value would let one path judge a session live while the other steals its claim. Backed by two layers (the 120m age floor DefaultStaleClaim @ claim.go:49 + the flock'd in-place rewrite). DefaultStaleClaim is pre-existing (not introduced), out of derivation scope.`
**VERIFY: PASS on all brief-attributable rows (1-8,11); HELD on rows 9-10 only.** The stale verb's fail-closed probe, age floor, 0/5/6 contract, and reclaim audit are verified; dt10's own files pass build/vet/test/gofmt. Rows 9-10 fail exclusively on git-proven external files (whole-module #555; whole-dir gofmt drift). Not a dt10 defect (no CFR row). SPILLOVER (not dt10's): #555's deskinstall-unregistered red + audittoolkey.go gofmt-uncleanliness look like a LIVE regression from commit 1c239ef (2026-09-06) — attribute to that change's owner.

<!-- appended at implementation time: one witness row per Verify row —
     (command, exit code, output line(s), date, runner). -->

Runner: opus-4.8[1m] worker (assay--desk-tools--10), 2026-09-04, macOS, `KUBECONFIG=/dev/null`.


**Fail-first (clause 9).** With the fix stashed (old `claim.go`/`main.go`, no `liveness.go`) and only the new `liveness_test.go` in place, the two behaviour tests fail on the unfixed code:
`refused: unknown verb stale (want one of: acquire, release, list)` → `TestStaleVerdictOldBranchCheckedOut` FAIL (`stale line = ""`) and `TestAcquireReclaimsOldUnheldBranchClaim` FAIL (`stale rc = 5, want 0`). The verb and the branch-claim reclaim did not exist before this change.
### Non-implementer verifier re-run — 2026-09-16 verify-desk (desk-tools/10 dispatched verifier) — **VERIFY: PASS**

Runner ≠ implementer. Own detached temp worktree off `origin/main`, offline (`KUBECONFIG=/dev/null`). Fresh, independent run — not a duplicate: the prior 2026-09-06 `opus-4.8[1m]-verifier` pass (commit `8245fd97`) recorded PASS on rows 1-8/11 but HELD rows 9-10 pending PR #547 (deskinstall registration) and #550 (model-stamp floor re-base). Both have since merged (`62c6bf7c`, `19de8341`), resolving the HELD condition. Merged main `a4700d2b`.


No invented scope, no unrun rows. README (`tools/desk/README.md` §"deskclaim — the flock-backed claimable-action lock") carries the verdict table, `because` vocabulary, hand-delete sentence, forge-scope-boundary sentence. No `--ttl`/`--force` flags anywhere in `cmd/deskclaim/*.go` (ground-rule compliance). Row 2's test explicitly asserts the claim file's ModTime/bytes are unchanged after `stale` (a read-only verb, per its own contract).

**Risk-bearing value.**

**RISK-VALUE: DERIVED** — `beaconFreshWindow = 60 * time.Minute` @ `tools/desk/cmd/deskclaim/liveness.go:36` — introduced by this brief, confirmed byte-identical to the established worktree-lock beacon window (`tools/desk/cmd/deskwt/lockreclaim.go:73`, current main), so one definition of "session still there" governs both worktree-lock reclaim and claim reclaim; a divergent value would let one reclaim path judge a session live while the other steals its claim. Backed by two independent layers per the brief's own SPOF note: the pre-existing 120m age floor (`DefaultStaleClaim` @ `internal/deskkit/claim.go:49`, not introduced here) and the flock'd `deskkit.Acquire` rewrite (verified green, rows 8/9). No other literal constants introduced — exit codes and `because` strings are pre-existing/vocabulary tokens, not risk-bearing magnitudes.

**VERIFY: PASS** — all 11 rows pass on merged main, including rows 9-10 which were previously HELD; their blocking condition has resolved. No FAIL.

## Review

Gate: model (all four risk answers no). The reviewer records verdict + date in the stream README
table and answers: (1) the single control is the probe's verdict; rows 4 and 8 prove the age
floor and the flock catch a wrong verdict independently; (2) row 5 is the negative-path row —
the probe with its inputs removed must answer LIVE, and a green there is what makes a green on
row 3 meaningful.

## Withdrawn checks

Nobody has to do these any more, and none of them holds the brief up. What they last answered stays in its records.

- **Check 2:** The command `deskclaim` is deleted (#9765), and this check tests it. The check asked that an old claim is not given away while a worktree still has its branch checked out: `stale` exits 5 and says `because=branch-checked-out:`, and `acquire` refuses. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.
- **Check 3:** The command `deskclaim` is deleted (#9765), and this check tests it. The check asked that an old claim whose worktree is gone, and whose owner gives no sign of life, can be taken over: `stale` exits 0, `acquire` succeeds, and its audit line has `reclaimed age=` and `prior-owner=`. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.
- **Check 4:** The command `deskclaim` is deleted (#9765), and this check tests it. The check asked that a claim younger than its time limit counts as live, even when nothing else says so. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.
- **Check 5:** The command `deskclaim` is deleted (#9765), and this check tests it. The check asked that a claim counts as live, never as stale, when `--repo` is missing or the folder with the beacons can't be read. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.
- **Check 6:** The command `deskclaim` is deleted (#9765), and this check tests it. The check asked that a live beacon of the owner's session is enough to keep a claim. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.
- **Check 7:** The command `deskclaim` is deleted (#9765), and this check tests it. The check asked that a claim that is missing or can't be read exits 6 and is not called stale. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.
- **Check 9:** The command `deskclaim` is deleted (#9765), and this check runs its tests together with those of two libraries. The check asked that all tests of the command, of `tools/desk/internal/deskkit` and of `tools/desk/internal/loopengine` pass, except two that it left out. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.
- **Check 10:** The command `deskclaim` is deleted (#9765), and this check looks at its files and at one more. The check asked that they and `tools/desk/internal/deskkit/claim.go` are formatted as `gofmt` does it. Without the folder of the command the check would even go on passing, because it looks only at the files that `gofmt` lists, not at its exit status. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.

**What still watches the rest.** CI runs all tests of both libraries for every pull request, also the two that check 9 left out, and so does check 9 of desk-tools/08. Check 8 above still tests the claim functions of `tools/desk/internal/deskkit`, and check 7 of desk-tools/19 all of `tools/desk/internal/loopengine`. `TestGofmtClean` tests the format of every Go file in `tools/desk` outside its test data; CI and check 9 of desk-tools/08 run it too.

**What nothing watches any more** is what the command itself did: how it judged an old claim, its exit codes and its audit line. That goes with the command. One part stays in the library without a user or a test: `AcquireDetailed` in `tools/desk/internal/deskkit/claim.go` also reports whether a claim was taken over, from whom and how old it was. Only this command read that.

The numbers in the table under Verify and in the questions under Review are those of the checks at the delivery.
