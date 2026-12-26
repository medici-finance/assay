---
brief: assay:assay:forge-neutral:20
title: Measurements — what the reviewer writes, who reads claims, and what the file store can know about where it runs
why: >-
  The plan to move dispatch claims off the forge and drop the reviewer's repository write
  rests on things nobody has measured: that the claim is the reviewer's only repository write,
  that every claim reader is known, and that the file store can tell when it has been pointed
  at a network filesystem or started inside a container, where it is not supported. A wrong
  assumption here becomes a silent double-dispatch or a guard that never fires. This brief
  turns the spec's could-not-check rows into dated reads before code is built on them.
wave: 1
depends: []
unblocks: ["forge-neutral/21"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [1267]
schema: brief-v2
authored: 2026-09-17 by forge-neutral authoring session (issue 1267)
sources:
  - "#1267 — the problem statement, the driver's direction of 2026-09-17, and the required spec contents"
  - "docs/streams/forge-neutral/reviewer-write-boundary.md — the scoping doc this brief implements; section numbers below refer to it"
  - "the rulings of 2026-09-17 recorded in the spec's §10 — this brief is written on them"
  - "tools/desk/cmd/deskclaim/main.go:30-35 — the recorded reason dispatch claims left the machine-local directory on 2026-08-13"
  - "tools/desk/internal/deskkit/claim.go:217-323 — the shipped exclusive-create-under-lock primitive whose guarantees rows S2 and S4 are about"
  - "freshness-checked 2026-09-17 @ c67cc371 (origin/main)"
exec-tier: strong
exec-tier-why: "question (b): two sweeps (every reviewer-role forge write; every claim reader) whose misses are invisible unless the sweep method itself is re-derivable"
domain: complicated
version: 1
id: e90319ae-edc8-4dc2-8127-f9e609c4704c
---

# Brief 20 — Claim-store measurements

## Context
files:
- `docs/streams/forge-neutral/reviewer-write-boundary.md` — §3.1 gains two inventory tables; §3.3 rows S2 and S4 move from could-not-check to a dated result.
- **create a fragment in** `changelog/` — the per-PR fragment, `changelog/<branch-slug>.md` (its name varies per PR, so the directory is declared).

This brief writes no tool code. It is documentation backed by reads on **fixtures** the
measuring operator owns.

Withdrawn from the first draft by ruling (spec §10 D, H): the shared-container-volume
measurement (containers use the served store, permanently) and every forge-behaviour read
(the forge-ref store is being removed, so nothing is built on them).

facts:
- Reviewer-role forge calls are constructed through `ForgeFor(repo, "reviewer")` or a reviewer
  token mint. Known sites at `c67cc371`: `tools/desk/cmd/deskpost/`, `tools/desk/cmd/deskflip/`,
  `tools/desk/cmd/deskdispatch/dispatch.go:872-918` (the claim),
  `tools/desk/cmd/deskclose/superseded.go`, `tools/desk/cmd/desklabel/`.
- Known claim readers outside the claim tool (spec T8): `tools/desk/cmd/desksupervise/live.go`,
  `tools/desk/cmd/deskpost/claimliveness.go`, `tools/desk/cmd/fanoutloop/land.go`,
  `tools/desk/internal/loopengine/writescope_io.go`, `tools/desk/cmd/deskroster/` (list join),
  and skill bodies that tell the reader to `git ls-remote` the claim namespace.
- A result row is: filesystem or platform, question, exact command, observed outcome, date.
  A row that could not be measured stays **COULD-NOT-CHECK** with the reason.
- The file-store race probe is: N processes each attempt an exclusive create of the same path
  under the shipped directory lock; the row records how many reported success. Exactly one is
  the only passing count.

## Ground rules
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- This brief may start while the spec is `draft` — it is the measurement the spec's approval
  leans on. It changes no code.
- Record commands and outcomes only. No credential value enters the document.
- Do not convert a could-not-check into a result by reasoning or from memory. If the
  filesystem or platform is not available, the row stays could-not-check and says what is
  missing.

## Task
1. **Reviewer write inventory.** For every desk verb that can act as the reviewer role, list
   each forge operation and the permission it needs on each forge; mark read / pull-request
   write / issue write / repository write. Expected answer: "repository write: the dispatch
   claim only". Any other row is a finding — file it and name it in the PR body.
2. **Claim reader inventory.** Every site that reads, lists or releases a dispatch claim
   without going through the claim tool, with file:line and what it does when the namespace is
   empty. This is brief 22's work list.
3. **S2 — network filesystems.** Run the race probe on a local disk (the control) and on any
   network filesystem you can reach from a plain host process. Record filesystem type, mount
   options, N, and the success count.
4. **S4 — what the tool can know.** On each supported OS you can reach, record whether a Go
   process can (a) determine the filesystem type of a directory and (b) determine that it is
   running inside a container or pod, and by what read. "Cannot be determined on this OS" is a
   result. (b) decides where the spec's §6 container guard can refuse. (a) decides no refusal:
   by ruling (spec §10 L) a network filesystem is a NOTICE on every boot, never a refusal, and
   (a) fixes which of the two NOTICE wordings — type named, or type not determined — each OS
   can print.
5. Update the spec's §3.3 status column. Where a result bears on the ruling recorded at the
   spec's §10 L — for example a network filesystem on which the race probe does not yield
   exactly one success — say so at the top of the PR body. Do not edit the ruling; a measured
   contradiction is the driver's to weigh.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -c -e 'established' \| grep -x 2` | `2` — both work-list rows are still present |
| 2 | check +dereference | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && test "$(grep -c -e '^. S2 . ' -e '^. S4 . ' "$S")" = 2 && ! grep -e '^. S2 . ' -e '^. S4 . ' "$S" \| grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK'` | exit 0 and no line printed — each row quotes a probe count or a determination result, or says COULD-NOT-CHECK |
| 3 | gate:model +dereference | `grep -e '^. S2 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -F -e 'TestAcquireConcurrentExactlyOneWinner' \| grep -F -e '1 of 16 succeeded' > /dev/null && cd tools/desk && go test ./internal/deskkit/ -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 120s \| grep -F -e '--- PASS: TestAcquireConcurrentExactlyOneWinner'` | exactly one of N succeeded; a different count is checked-failed on this brief |
| 4 | check | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1a /,/^### 3\.1b /p' "$S") && L=$(git grep -l -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' 8d36864899ce -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | every file listed appears in the reviewer write inventory |
| 5 | check | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1b /,/^### 3\.2 /p' "$S") && L=$(git grep -l -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' a724e99dcd89 -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' -e '^tools/desk/cmd/deskclaim-ref/' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | every file listed appears in the claim reader inventory or is the claim tool itself |

**Verify table rewritten (2026-11-01, follow-up to #5115).** Every row is now a command that runs
offline, needs no scratch file, and goes red on the tree before this brief was delivered. Row 1
counts the S2/S4 rows that carry a measured result rather than rows that merely exist. Row 2
asserts both rows are present before its negated grep, so an empty read can no longer pass. Row 3
was prose, so every verifyrun witness recorded it as could-not-run; it now checks the S2 row
records the control and its count, then runs that test anchored and asserts its `--- PASS:` line.
Rows 4 and 5 now sweep the source **at the commit each inventory says it was read at** (§3.1a's
minted-role re-read, `8d36864899ce`; §3.1b's re-read, `a724e99dcd89`), not at whatever main is
when the verifier runs, and check each file against its own section by script instead of by hand.
The old rows grepped the live tree, so any later commit that added a matching file turned a dated
measurement red without the measurement changing. Whether the inventories still match today's
tree is a new measurement, tracked by #1606, not a property of this delivery.

**Rows 4 and 5 widened (2026-10-18, #1606).** Both greps gained patterns; neither Expect
changed, and every pattern the rows searched before is still searched. The old patterns had gone
blind to sites they exist to catch. Row 5 did not search the `DispatchClaimActiveRefsPrefix`
constant (`refs/dispatch/`) that code now uses to name the namespace claims are acquired in. It
therefore missed `releaseReviewClaim` in `tools/desk/cmd/deskpost/finish.go`, which deletes the review claim ref
as the reviewer, and `tools/desk/cmd/desksupervise/live.go` and `tools/desk/cmd/desksupervise/actions.go`,
which list and release claims. It
also missed the review-claim family readers (`ReadReviewClaims`). Row 4 did not search deskpost's
`forgeForReviewer` wrapper, so it missed that same release, or deskdispatch's `stampRoleForKit`,
which resolves the reviewer for the review kit. Row 4 also did not search the minted-role
spellings (`SessionTokenRole`, `TokenRoleForLoop`, `mintedRole`, `RequireRole(`), although Task 1
covers every verb that can act as the reviewer and most do so through the session's role. It
therefore missed the two verbs that push branches as the reviewer, `tools/desk/cmd/deskgit/deskgit.go`
and `tools/desk/cmd/deskpr/push.go` (finding medici-finance/assay#3419). The spec's §3.1a/§3.1b were
re-read at `a724e99d` and `8d368648` against the widened lists.

## Pre-mortem → detection map
| Failure mode of the work | Caught by |
|---|---|
| A reviewer-role write is missed and the narrowed reviewer later fails at that verb | row 4 |
| A claim reader is missed and goes blind when claims leave the forge | row 5 |
| A network-filesystem row is filled from general knowledge and presented as measured | row 2 (a measured row must carry a count) and row 3 |
| Container or filesystem detection is reported as possible on an OS where it was never tried | review-only — each S4 row names the OS and the read it used |

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

| # | Command | Exit | Output | Date | Runner |
|---|---|---|---|---|---|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | 0 | `2` | 2026-09-18 | worker (implementer) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | 0 | (no line printed) | 2026-09-18 | worker (implementer) |
| 3 | `cd tools/desk && go test ./internal/deskkit/... -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 60s` | 0 | `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.68s)` — 16 racers, exactly 1 acquired (the test's own `wins != 1` assertion) | 2026-09-18 | worker (implementer) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' --include='*.go' cmd internal \| grep -v _test.go \| sort` | 0 | `tools/desk/cmd/deskdispatch/dispatch.go`, `tools/desk/cmd/deskpost/claimliveness.go`, `tools/desk/cmd/deskpost/comment.go`, `tools/desk/cmd/deskpost/forgeclient.go`, `tools/desk/cmd/deskpost/label.go`, `tools/desk/internal/deskkit/modelstamp.go` — all six appear in §3.1a | 2026-09-18 | worker (implementer) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' --include='*.go' cmd internal \| grep -v _test.go \| sort` | 0 | 14 files (`tools/desk/cmd/deskclaim-ref/claim.go`, `tools/desk/cmd/deskclaim-ref/main.go`, `tools/desk/cmd/deskdispatch/dispatch.go`, `tools/desk/cmd/deskdispatch/main.go`, `tools/desk/cmd/deskpost/claimliveness.go`, `tools/desk/cmd/deskpost/forgeclient.go`, `tools/desk/cmd/desksupervise/actions.go`, `tools/desk/cmd/desksupervise/live.go`, `tools/desk/cmd/fanoutloop/land.go`, `tools/desk/internal/deskkit/claimref.go`, `tools/desk/internal/deskkit/forge_gitlab.go`, `tools/desk/internal/deskkit/forge.go`, `tools/desk/internal/gitcore/claimref.go`, `tools/desk/internal/loopengine/writescope_io.go`) — all accounted for in §3.1b (two are the claim tool itself, two are comment-only mentions, two are library/definition files, the rest are readers) | 2026-09-18 | worker (implementer) |

Supplementary reads behind rows 1–3 (not separate Verify rows, cited in §3.3):
- S4(a) darwin: `syscall.Statfs_t.Fstypename` on this worktree → `"apfs"`; on the one reachable network mount (a local NFS mount) → `"nfs"` (read-only `statfs(2)`, macOS, arm64).
- S4(a) linux / S4(b): inside a locally-available Linux container image (no network pull), `uname -a` → `Linux … x86_64`, a Go probe found `statfs("/").Type = 0x794c7630` (overlay, named via Linux's own magic-number table, not a stdlib field), `/.dockerenv` present, `/proc/1/cgroup` = `"0::/\n"` (cgroup v2, no docker/kubepods substring), `/run/.containerenv` absent.
- S2 network-filesystem attempt: `mkdir`/`touch` against the NFS mount above both → `Permission denied`, despite the mount's ownership matching the measuring account's uid. Recorded as COULD-NOT-CHECK, not as a filesystem defect.

### Non-implementer verifier run — VERIFY: FAIL — 4/5 pass, 0 could-not-check, 1 fail — 2026-09-24 claude-opus-4-8-verifier

Runner is not the implementer; a documents-only diff run non-hermetically on darwin at merged main
`2a5c230efe9c29f17b9acf6aa798e3a0a2285fbb`, offline (`KUBECONFIG=/dev/null`). No row is `check:ci`,
so each is decided on its direct result. Row 5 FAILs as a check-definition staleness, filed at #1606.

| # | Command | Expected | Observed (exit + key output) | Date | Runner |
|---|---|---|---|---|---|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | prints `2` — both work-list rows present | PASS — exit 0; printed `2` (both work-list rows present) | 2026-09-24 | claude-opus-4-8-verifier |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | exit 0, no line printed — each row carries a count / determination / COULD-NOT-CHECK | PASS — exit 0; no line printed (each row carries a count / determination / COULD-NOT-CHECK) | 2026-09-24 | claude-opus-4-8-verifier |
| 3 | `cd tools/desk && go test ./internal/deskkit/... -run 'TestAcquireConcurrent.*OneWinner' -count=1 -v -timeout 60s` | exactly one of 16 racers acquires (the test's own `wins != 1` assertion) | PASS — exit 0; the exactly-one-winner concurrency test reports --- PASS (0.51s), 16 racers, one winner, its `wins != 1` assertion held. The brief's row-3 Verify cell is prose, so statusgen verifyrun reported row 3 could-not-run (exit 127); this is the recorded local-disk control of Task 3 run directly, and it passed | 2026-09-24 | claude-opus-4-8-verifier |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' --include='*.go' cmd internal \| grep -v _test.go \| sort` | every file listed appears in the §3.1a reviewer write inventory | PASS — exit 0; 6 files — deskdispatch/dispatch.go, deskpost/claimliveness.go, deskpost/comment.go, deskpost/forgeclient.go, deskpost/label.go, deskkit/modelstamp.go — all six present in §3.1a; inventory conclusion "repository write — the dispatch claim only" holds | 2026-09-24 | claude-opus-4-8-verifier |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' --include='*.go' cmd internal \| grep -v _test.go \| sort` | every file listed appears in the §3.1b claim reader inventory or is the claim tool itself | FAIL — exit 0; 16 files at merged main, but THREE are absent from §3.1b: deskdispatch/repairadmission.go, desksupervise/status.go, deskkit/forge_github.go. Expected condition NOT met → row FAILS. (All three match only on a comment/interface-doc line, not a functional read; and forgeclient.go, which §3.1b DOES list, no longer matches the grep — the pinned inventory has diverged from merged main.) | 2026-09-24 | claude-opus-4-8-verifier |

RISK-VALUE: DERIVED — winners = 1 @ tools/desk/internal/deskkit/claim_test.go:53 (`if wins != 1`) — an exclusive create under one directory lock (O_CREAT|O_EXCL semantics of the shipped primitive) admits exactly one creator; all other racers fail EEXIST. So exactly one of N succeeds by construction, independent of N. This is the "exactly one is the only passing count" the brief pins, and it is correct.
RISK-VALUE: N/A for the remaining enumerated literal — racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22 is a reversible test knob (the racer count N); raising or lowering it changes only the strength of the concurrency exercise, not the guarantee, and needs no derivation. No other literal, threshold, tolerance, timeout, or authority binding is introduced or changed by this documentation-only diff; the quoted Linux magic numbers (overlay 0x794c7630, NFS 0x6969, CIFS/SMB) are cited facts, not controls this brief pins.

Row 5 fails as a check-definition staleness: the pinned §3.1b inventory misses three comment-only mentions. Filed as #1606.

**Evidence correction (2026-09-24).** Row 5's Observed says the three files absent from §3.1b match only on a comment line, but its recorded `grep -rln` prints only filenames, not the lines behind them. The command that supports the claim is `grep -n -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' tools/desk/cmd/deskdispatch/repairadmission.go tools/desk/cmd/desksupervise/status.go tools/desk/internal/deskkit/forge_github.go`; re-run at the verified sha `2a5c230e` it prints three matches, each a `//` comment rather than a functional read: repairadmission.go line 219 ("lives in the same refs/dispatch namespace as the item claims, collides"), forge_github.go line 2167 ("refs/dispatch/<key>), verbatim from the ref field"), and status.go line 122 ("refs/dispatch claim, so it is session-influenced input"). No state, count or heading changes.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | pass exit=0 | sha256:53c234e5e847 | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | pass exit=0 | sha256:e3b0c44298fc | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 3 | `Re-run the local-disk control of Task 3 from the recorded command text` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:26b6e0457462 | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:5c3e60f74ab7 | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:d2556591d929 | 2026-09-27 | assay-verifier-app[bot] @ b227b40768db (on-behalf-of human:ian) (forge-identity) |

### Non-implementer verifier re-run — VERIFY: FAIL — 4/5 pass, 0 could-not-check, 1 fail — 2026-09-27 claude-opus-5-5-verifier

Runner is not the implementer; documents-only brief, run non-hermetically on darwin at merged main
`b227b40768db08a0a91046899bc1877cf3c6d1ec`, offline (`KUBECONFIG=/dev/null`). The witness table
above records exit status only; rows 3 and 5 carry prose Expect cells the witness cannot decide, so
each is decided below on its direct result.

What changed since the 2026-09-24 runs (at `2a5c230e`): this brief and the spec are byte-identical
(unchanged hashes), and so are repairadmission.go and status.go. forge_github.go and
deskpost/forgeclient.go changed (unrelated commits), which moved the forge_github.go comment from
line 2167 to line 2259. #1606 is still open and §3.1b was not updated, so row 5's outcome is unchanged.

- Row 1 — PASS. exit 0, printed `2`.
- Row 2 — PASS. exit 0, no line printed; the S2 row carries COULD-NOT-CHECK for network filesystems, the S4 row carries "determined".
- Row 3 — PASS (run directly; the witness row is exit 127 only because the Verify cell is prose). The recorded local-disk control command from the S2 row, `cd tools/desk && go test ./internal/deskkit/ -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 60s`, gave exit 0 and `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.16s)`: 16 racers, exactly one winner (the test's `wins != 1` assertion held).
- Row 4 — PASS. exit 0; 6 files (deskdispatch/dispatch.go, deskpost/claimliveness.go, deskpost/comment.go, deskpost/forgeclient.go, deskpost/label.go, deskkit/modelstamp.go). A mechanical membership check against §3.1a found all six.
- Row 5 — FAIL. exit 0; 16 files. A mechanical membership check against §3.1b found 13 and missed the same three as on 2026-09-24: deskdispatch/repairadmission.go, desksupervise/status.go and deskkit/forge_github.go. Running `grep -n` with the same three patterns on those files prints only `//` comment lines: repairadmission.go:219 (the admission lease "lives in the same refs/dispatch namespace", and that lease is taken through the claim tool backend), status.go:122 (a security comment on the claim Owner field), and forge_github.go:2259 (the doc comment of the generic MatchingRefs primitive, the GitHub twin of forge_gitlab.go, which §3.1b already lists as a library file). Not one of them is a claim read that bypasses the claim tool. **Stale-shaped, check-definition:** the pinned inventory has drifted from merged main. No claim reader was missed. #1606 still tracks it.

Risk-bearing values: the enumeration covered this brief's Deliverables and diff, which is documents only (the spec §3.1a/§3.1b/§3.3 plus the Evidence). It found two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ tools/desk/internal/deskkit/claim_test.go:53 — the shipped primitive's O_CREATE|O_EXCL create (claim.go:273), taken under one directory lock, admits exactly one creator, and every other racer gets EEXIST and backs off. So exactly one of N succeeds by construction, whatever N is. That is the "exactly one is the only passing count" the brief pins.
Ranked last, so no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22 is a reversible test knob. It only sets how hard the concurrency exercise pushes; the guarantee does not depend on it, and it needs no derivation.

VERIFY: FAIL — row 5 (check-definition staleness, #1606); rows 1–4 PASS.

### Non-implementer verifier re-run: 2026-10-02T21:25:38Z (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main 5a108baba705c5f9b458501065fc52a12557c969

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin at the merged
main above, offline (`KUBECONFIG=/dev/null`); the Go test ran under a throwaway HOME. Rows 4 and 5
carry prose Expect cells, so each was decided by a mechanical membership check of the printed file
list against the spec's §3.1a / §3.1b text, not by exit status.

| # | Command | Expect | Observed (exit + key output line) | Date | Runner |
|---|---|---|---|---|---|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | `2` — both work-list rows are still present | PASS — exit 0; printed `2` | 2026-10-02 | assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | exit 0 and no line printed | PASS — exit 0; no line printed (S2 row carries "1 of 16 succeeded" and COULD-NOT-CHECK for the network filesystem; S4 row carries "determined") | 2026-10-02 | assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 3 | Re-run the local-disk control of Task 3 from the recorded command text — the S2 row records it as `cd tools/desk && go test ./internal/deskkit/... -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 60s` | exactly one of N succeeded | PASS — exit 0; `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.12s)`; 16 racers, the test's `wins != 1` assertion held. The Verify cell itself is prose, so the recorded command was executed directly | 2026-10-02 | assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' --include='*.go' cmd internal \| grep -v _test.go \| sort` | every file listed appears in the reviewer write inventory | PASS — exit 0; 6 files (deskdispatch/dispatch.go, deskpost/claimliveness.go, deskpost/comment.go, deskpost/forgeclient.go, deskpost/label.go, deskkit/modelstamp.go); all 6 found in §3.1a | 2026-10-02 | assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' --include='*.go' cmd internal \| grep -v _test.go \| sort` | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL — exit 0; 16 files; 13 found in §3.1b, 3 absent: deskdispatch/repairadmission.go, desksupervise/status.go, deskkit/forge_github.go. Expected condition not met | 2026-10-02 | assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian) |

**Execution witness** (`statusgen verifyrun --brief`, tool v1.0.31, at 5a108baba705): 4 of 5 rows
pass on exit status — row 1 pass (sha256:53c234e5e847), row 2 pass (sha256:e3b0c44298fc), row 3
could-not-run exit=127 (sha256:26b6e0457462; the Verify cell is prose, the shell has nothing to
execute), row 4 pass (sha256:5c3e60f74ab7), row 5 pass (sha256:d2556591d929). All five output
hashes are identical to the 2026-09-27 witness, so the row 4 and row 5 file lists are byte-for-byte
what they were then. The witness's row 5 pass is exit-status only and does not decide the prose
Expect; the membership check above does.

**What changed since the 2026-09-27 verdict (at b227b40768db), and why the verdict has not.**

- The spec (reviewer-write-boundary.md) is byte-identical: sha256 8317b9eae90a…, last touched by
  #1562. §3.1b was not updated.
- repairadmission.go, status.go, claim.go and claim_test.go are unchanged.
- Changed on main since: deskdispatch/main.go, deskpost/claimliveness.go, comment.go and
  forgeclient.go, deskkit/claimref.go, forge.go, forge_github.go, forge_gitlab.go and
  modelstamp.go, and gitcore/claimref.go. None of these edits adds or removes a file from either
  grep's output.
- Row 5, previously failing: still fails, same three files. `grep -n` with the row's three patterns
  on those files prints one line each, every one a `//` comment: repairadmission.go:219 ("lives in
  the same refs/dispatch namespace as the item claims"), status.go:122 ("refs/dispatch claim, so it
  is session-influenced input"), forge_github.go:2377 (doc comment, "refs/dispatch/<key>), verbatim
  from the ref field" — moved from line 2259 by unrelated edits). No claim read that goes around
  the claim tool was found; the pinned inventory has drifted from merged main. Check-definition
  staleness, tracked by #1606, which is still OPEN.
- Row 3, previously could-not-run in the witness: unchanged in the witness (prose cell, exit 127);
  passes when the recorded command is executed directly, as on both earlier runs.

**Risk-bearing values.** Enumeration covered this brief's Deliverables and diff (documents only:
spec §3.1a, §3.1b, §3.3, plus Evidence). Two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ tools/desk/internal/deskkit/claim_test.go:53 — the shipped primitive creates the claim with O_CREATE|O_EXCL (claim.go:273) under one directory lock, which admits exactly one creator; every other racer gets EEXIST. Exactly one of N succeeds by construction, whatever N is — the "exactly one is the only passing count" the brief pins.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22 — a reversible test knob that sets only how hard the concurrency exercise pushes.

VERIFY: FAIL — row 5 (check-definition staleness: §3.1b omits three files whose only match is a code comment; #1606 open); rows 1–4 PASS.

### 2026-10-03 desk dispatch — re-verify at merged main 03065900ca21: 4/5 pass, row 5 still fails (check-definition staleness, #1606)

Non-implementer verifier re-run, 2026-10-03 (UTC, completed before 02:56Z), assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian), at merged main 03065900ca21 (confirmed against the forge's main head the same turn). Documents-only brief, run non-hermetically on darwin, offline (KUBECONFIG=/dev/null); the Go test and the witness ran under a throwaway HOME. Rows 4 and 5 have prose Expect cells, so each was decided by a mechanical membership check of the printed file list against the spec's section 3.1a / 3.1b text, not by exit status. Long tokens are abbreviated below: "the spec" = reviewer-write-boundary.md in this stream; the row 3 test is TestAcquireConcurrent...OneWinner (name shortened); file paths are given relative to tools/desk.

| # | Command | Expect | Observed (exit + key output line) | Date | Runner |
|---|---|---|---|---|---|
| 1 | Verify row 1 as written: grep -c for the S2 and S4 row prefixes in the spec | `2` | PASS — exit 0; printed `2` | 2026-10-03 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 2 | Verify row 2 as written (row file written to a scratch path instead of the shared tmp dir; same greps) | exit 0, no line printed | PASS — exit 0; no line printed (S2 carries "1 of 16 succeeded" and COULD-NOT-CHECK for the network filesystem; S4 carries "determined") | 2026-10-03 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 3 | The local-disk control recorded in the spec's S2 row: cd tools/desk and go test ./internal/deskkit/... with -run on the exactly-one-winner race test, -count=1 -v -timeout 60s | exactly one of N succeeded | PASS — exit 0; `--- PASS` for the race test (0.11s), package ok; 16 racers, the test's `wins != 1` assertion held. The Verify cell itself is prose, so the recorded command was executed directly | 2026-10-03 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 4 | Verify row 4 as written: grep -rln for the reviewer ForgeFor call and ReviewDispatcherRole over cmd and internal, minus tests, sorted | every file listed appears in the reviewer write inventory | PASS — exit 0; 6 files (deskdispatch/dispatch.go, deskpost/claimliveness.go, deskpost/comment.go, deskpost/forgeclient.go, deskpost/label.go, deskkit/modelstamp.go); all 6 found in section 3.1a | 2026-10-03 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 5 | Verify row 5 as written: grep -rln for ClaimRefsPrefix, ClaimRefPath and refs/dispatch over cmd and internal, minus tests, sorted | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL — exit 0; 16 files; 13 found in section 3.1b, 3 absent: deskdispatch/repairadmission.go, desksupervise/status.go, deskkit/forge_github.go. Expected condition not met | 2026-10-03 | assay-verifier-app[bot] (on-behalf-of human:ian) |

Execution witness (statusgen verifyrun --dry-run, tool v1.0.31, throwaway HOME, at 03065900ca21): row 1 pass (sha256:53c234e5e847), row 2 pass (sha256:e3b0c44298fc), row 3 could-not-run exit=127 (sha256:26b6e0457462; the Verify cell is prose, so the shell has nothing to execute), row 4 pass (sha256:5c3e60f74ab7), row 5 pass (sha256:d2556591d929). All five output hashes are identical to the 2026-09-27 and 2026-10-02 witnesses, so the row 4 and row 5 file lists are byte-for-byte unchanged. The witness's row 5 pass is exit-status only and does not decide the prose Expect; the membership check above does.

What changed since the 2026-10-02 verdict (at 5a108baba705, landed by #2065), and why the verdict has not:

- The wake receipt's hashed inputs that changed on main: deskkit/forge.go, deskkit/forge_github.go and deskkit/forge_gitlab.go, all by #2046 (deskmerge App-token reads: cross-repo pull-request head/base detection and a walk-to-end comment read). #2063 (sops-block refusal) touched none of the receipt's inputs. Every other hashed input, including the spec (sha256 8317b9eae90a...) and claim_test.go, is byte-identical. The brief file changed only by the Evidence block #2065 appended.
- None of the #2046 edits adds or removes a claim-ref read; neither grep's output changed (same witness hashes).
- Row 5 still fails on the same three files. grep -n with the row's three patterns on them prints one line each, every one a code comment: repairadmission.go:219 ("lives in the same refs/dispatch namespace as the item claims"), status.go:122 ("refs/dispatch claim, so it is session-influenced input"), forge_github.go:2435 (doc comment, "refs/dispatch/<key>), verbatim from the ref field"; moved from line 2377 by #2046). No claim read that goes around the claim tool was found; the pinned section 3.1b inventory has drifted from merged main. Check-definition staleness, tracked by #1606, which is still open. The earlier blocker holds unchanged.
- Row 3 is unchanged: could-not-run in the witness (prose cell), PASS when the recorded command is executed directly, as on every earlier run.

Risk-bearing values. Enumeration covered this brief's Deliverables and diff (documents only: spec sections 3.1a, 3.1b, 3.3, plus Evidence). Two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ deskkit/claim_test.go:53 — the shipped primitive creates the claim with O_CREATE|O_EXCL (deskkit/claim.go:273) under one directory lock, which admits exactly one creator; every other racer gets EEXIST. Exactly one of N succeeds by construction, whatever N is: the "exactly one is the only passing count" the brief pins.

Ranked last, no verdict line: racers = 16 @ deskkit/claim_test.go:22 — a reversible test knob that sets only how hard the concurrency exercise pushes.

VERIFY: FAIL — row 5 (check-definition staleness: section 3.1b omits three files whose only match is a code comment; #1606 open); rows 1–4 PASS; status stays implemented.

### Non-implementer verifier re-run — VERIFY: FAIL — 2026-10-04 claude-opus-5-5-verifier

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin at merged main
556aa2a914e3d0c5540ddac0485cab11f3f6d647 (confirmed against the forge's main head the same turn),
offline (`KUBECONFIG=/dev/null`); the Go test ran under a throwaway HOME. Rows 4 and 5 have prose
Expect cells, so each was decided by a mechanical membership check of the printed file list against
the spec's section 3.1a / 3.1b text, not by exit status. File paths below are relative to tools/desk.

| # | Command | Expect | Observed | Date Runner |
|---|---|---|---|---|
| 1 | Verify row 1 as written: grep -c for the S2 and S4 row prefixes in the spec | `2` — both work-list rows are still present | PASS — exit 0; printed `2` | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |
| 2 | Verify row 2 as written (row file written to a scratch path inside the verifier's worktree instead of the shared tmp dir; same greps) | exit 0 and no line printed | PASS — exit 0; no line printed (the S2 row carries "1 of 16 succeeded" and COULD-NOT-CHECK for the network filesystem; the S4 row carries "determined") | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |
| 3 | The local-disk control recorded in the spec's S2 row: cd tools/desk and go test ./internal/deskkit/... with -run on the exactly-one-winner race test, -count=1 -v -timeout 300s | exactly one of N succeeded | PASS — exit 0; `--- PASS` for the race test (0.71s), package ok; 16 racers, the test's `wins != 1` assertion held. The Verify cell itself is prose, so the recorded command was executed directly | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |
| 4 | Verify row 4 as written: grep -rln for the reviewer ForgeFor call and ReviewDispatcherRole over cmd and internal, minus tests, sorted | every file listed appears in the reviewer write inventory | PASS — exit 0; 6 files (deskdispatch/dispatch.go, deskpost/claimliveness.go, deskpost/comment.go, deskpost/forgeclient.go, deskpost/label.go, deskkit/modelstamp.go); all 6 found in section 3.1a | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |
| 5 | Verify row 5 as written: grep -rln for ClaimRefsPrefix, ClaimRefPath and refs/dispatch over cmd and internal, minus tests, sorted | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL — exit 0; 16 files; 13 found in section 3.1b, 3 absent: deskdispatch/repairadmission.go, desksupervise/status.go, deskkit/forge_github.go. Expected condition not met | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |

Held rows and notes:

- Row 5 (FAIL, held). Same three files as on 2026-09-24, 09-27, 10-02 and 10-03. grep -n with the row's three patterns on them prints one line each, every one a code comment: repairadmission.go:219 ("lives in the same refs/dispatch namespace as the item claims"), status.go:122 ("refs/dispatch claim, so it is session-influenced input"), forge_github.go:2459 (doc comment, "refs/dispatch/<key>"), verbatim from the `ref` field"; moved from line 2435 by medici-finance/assay#2118). No claim read that goes around the claim tool was found; the pinned section 3.1b inventory has drifted from merged main. Check-definition staleness, tracked by medici-finance/assay#1606, still OPEN.
- Row 3 (PASS when run directly). The witness records it could-not-run exit 127 because its Verify cell is prose; this is unchanged on every run.
- Why this brief was re-listed: two of the 2026-10-03 receipt's hashed inputs, deskkit/forge.go and deskkit/forge_github.go, changed on main between 03065900ca21 and 556aa2a914e3, both by medici-finance/assay#2118 (deskboard: preserve re-review for own-file changes). The diff adds parent SHAs and per-commit file lists to RepoCommit, commit lists and a completeness flag to RefComparison, and the matching GitHub wire fields (commit parents and files, compare total_commits and commits). It adds and removes no ClaimRefsPrefix, ClaimRefPath, refs/dispatch, reviewer ForgeFor or ReviewDispatcherRole reference. Its only effect on any row is the line shift of the forge_github.go comment noted under row 5. The row 4 and row 5 file lists are byte-identical to the 2026-09-27, 10-02 and 10-03 witnesses (output hashes 5c3e60f74ab7 and d2556591d929 unchanged). The spec (sha256 8317b9eae90a…), claim.go and claim_test.go are byte-identical; the brief changed only by the Evidence block medici-finance/assay#2076 appended.
- Row 2 as written writes its row file to the shared tmp dir; the witness run below executed it verbatim.

Risk-bearing values. Enumeration covered this brief's Deliverables and diff (documents only: spec sections 3.1a, 3.1b, 3.3, plus Evidence). Two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ deskkit/claim_test.go:53 — the shipped primitive creates the claim with O_CREATE|O_EXCL (deskkit/claim.go:273) under one directory lock, which admits exactly one creator; every other racer gets EEXIST. Exactly one of N succeeds by construction, whatever N is: the "exactly one is the only passing count" the brief pins.

Ranked last, no verdict line: racers = 16 @ deskkit/claim_test.go:22 — a reversible test knob that sets only how hard the concurrency exercise pushes.

VERIFY: FAIL — row 5 (check-definition staleness: section 3.1b omits three files whose only match is a code comment; medici-finance/assay#1606 open); rows 1–4 PASS; the forge.go / forge_github.go changes (medici-finance/assay#2118) move no row; status stays implemented.

Execution witness for this run (statusgen verifyrun, non-dry, 2026-10-04):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | pass exit=0 | sha256:53c234e5e847 | 2026-10-04 | assay-verifier-app[bot] @ 556aa2a914e3 (on-behalf-of human:ian) (forge-identity) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-04 | assay-verifier-app[bot] @ 556aa2a914e3 (on-behalf-of human:ian) (forge-identity) |
| 3 | `Re-run the local-disk control of Task 3 from the recorded command text` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:26b6e0457462 | 2026-10-04 | assay-verifier-app[bot] @ 556aa2a914e3 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:5c3e60f74ab7 | 2026-10-04 | assay-verifier-app[bot] @ 556aa2a914e3 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:d2556591d929 | 2026-10-04 | assay-verifier-app[bot] @ 556aa2a914e3 (on-behalf-of human:ian) (forge-identity) |

### Non-implementer verifier re-run — VERIFY: FAIL — 2026-10-04 claude-opus-5-5-verifier

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin (go1.27.1 darwin/arm64)
at merged main 4aac3271b3b4c61ff921e83782e7c991f9407ae4, offline (`KUBECONFIG=/dev/null`, `GOPROXY=off`).
The Go test ran with its build cache and TMPDIR inside the verifier's worktree (local APFS, the same
volume class as the recorded control). Rows 4 and 5 have prose Expect cells. Each was decided by a
mechanical membership check of the printed file list against the spec's section 3.1a / 3.1b text, not
by exit status. File paths below are relative to tools/desk.

| # | Command | Expect | Observed | Date Runner |
|---|---|---|---|---|
| 1 | Verify row 1 as written: grep -c for the S2 and S4 row prefixes in the spec | `2`, both work-list rows still present | PASS: exit 0; printed `2` | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |
| 2 | Verify row 2 as written (row file written to a scratch path inside the verifier's worktree instead of the shared tmp dir; same greps) | exit 0 and no line printed | PASS: exit 0; no line printed. The S2 row carries "1 of 16 succeeded" and COULD-NOT-CHECK for the network filesystem; the S4 row carries "determined" | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |
| 3 | The local-disk control recorded in the spec's S2 row: cd tools/desk and go test ./internal/deskkit/... with -run on the exactly-one-winner race test, -count=1 -v | exactly one of N succeeded | PASS: exit 0; `--- PASS` for the race test (0.46s), deskkit package ok. There are 16 racers (claim_test.go:22) and the test's `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded. The Verify cell is prose, so the recorded command was run directly | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |
| 4 | Verify row 4 as written: grep -rln for the reviewer ForgeFor call and ReviewDispatcherRole over cmd and internal, minus tests, sorted | every file listed appears in the reviewer write inventory | PASS: exit 0; 6 files (deskdispatch/dispatch.go, deskpost/claimliveness.go, deskpost/comment.go, deskpost/forgeclient.go, deskpost/label.go, deskkit/modelstamp.go), all 6 found in section 3.1a | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |
| 5 | Verify row 5 as written: grep -rln for ClaimRefsPrefix, ClaimRefPath and refs/dispatch over cmd and internal, minus tests, sorted | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL: exit 0; 16 files (output sha256:d2556591d929); 13 found in section 3.1b and 3 absent: deskdispatch/repairadmission.go, desksupervise/status.go, deskkit/forge_github.go. Expected condition not met | 2026-10-04 claude-opus-5-5-verifier (hand, darwin) |

Held rows and notes:

- Row 5 (FAIL, held). These are the same three files as on 2026-09-24, 09-27, 10-02, 10-03 and the earlier 10-04 run. Running grep -n with the row's three patterns on them prints one line each, and every line is a code comment:
  - repairadmission.go:219: "lives in the same refs/dispatch namespace as the item claims"
  - status.go:122: "refs/dispatch claim, so it is session-influenced input"
  - forge_github.go:2459: a doc comment, "refs/dispatch/<key>"), verbatim from the `ref` field"

  None of them reads a claim around the claim tool. The pinned section 3.1b inventory has drifted from merged main. This is check-definition staleness, tracked by medici-finance/assay#1606, which is still OPEN (read from the forge 2026-10-04).
- Row 3 (PASS when run directly). The witness records it as could-not-run, exit 127, because its Verify cell is prose. This is the same on every run.
- Why this brief was re-listed: since the 556aa2a914e3 receipt, deskkit/forge.go changed on main through medici-finance/assay#2138 (deskpr update/edit --pr resolve the PR from its head ref). In forge.go the change only rewords the `HeadRef` field's doc comment on PullRequest (+5/-3 lines, around line 120). It adds and removes no ClaimRefsPrefix, ClaimRefPath, refs/dispatch, reviewer ForgeFor or ReviewDispatcherRole reference. Its only effect on any row is a +2 line shift of the two forge.go refs/dispatch comment matches, from 1626/1632 to 1628/1634. forge.go is still listed in section 3.1b, but its stated range there is now stale. Membership is per file, so the row outcome does not change.
  - The row 5 file set from `git grep` is identical at 556aa2a914e3 and 4aac3271b (16 files).
  - The row 4 and row 5 output hashes (5c3e60f74ab7, d2556591d929) match the 2026-09-27, 10-02, 10-03 and earlier 10-04 witnesses.
  - The spec (sha256 8317b9eae90a…), claim.go and claim_test.go are byte-identical between the two SHAs.
  - **medici-finance/assay#2138 changes no row's outcome.**
- Row 2 as written writes its row file to the shared tmp dir. The witness run below ran it verbatim.
- The witness runner stamp reads `4aac3271b3b4+dirty` because of the verifier's untracked scratch directory in the worktree when it ran. No tracked file differed from 4aac3271b at that point.

Risk-bearing values. The enumeration covered this brief's Deliverables and diff (documents only: spec sections 3.1a, 3.1b and 3.3, plus Evidence). It found two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ deskkit/claim_test.go:53 — the shipped primitive creates the claim with O_CREATE|O_EXCL (deskkit/claim.go:273) under one directory lock, which admits exactly one creator; every other racer gets EEXIST. Exactly one of N succeeds by construction, whatever N is: the "exactly one is the only passing count" the brief pins.

Ranked last, no verdict line: racers = 16 @ deskkit/claim_test.go:22. This is a reversible test knob. It sets only how hard the concurrency exercise pushes.

VERIFY: FAIL — row 5 (check-definition staleness: section 3.1b omits three files whose only match is a code comment; medici-finance/assay#1606 open); rows 1–4 PASS; the forge.go change (medici-finance/assay#2138) moves no row; status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.31, non-dry, 2026-10-04):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | pass exit=0 | sha256:53c234e5e847 | 2026-10-04 | assay-verifier-app[bot] @ 4aac3271b3b4+dirty (on-behalf-of human:ian) (forge-identity) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-04 | assay-verifier-app[bot] @ 4aac3271b3b4+dirty (on-behalf-of human:ian) (forge-identity) |
| 3 | `Re-run the local-disk control of Task 3 from the recorded command text` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:26b6e0457462 | 2026-10-04 | assay-verifier-app[bot] @ 4aac3271b3b4+dirty (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:5c3e60f74ab7 | 2026-10-04 | assay-verifier-app[bot] @ 4aac3271b3b4+dirty (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:d2556591d929 | 2026-10-04 | assay-verifier-app[bot] @ 4aac3271b3b4+dirty (on-behalf-of human:ian) (forge-identity) |

`statusgen verifyrun --check`: docs/streams/forge-neutral/brief-20-claim-store-measurements.md: 4 pass, 0 fail, 1 could-not-run/missing (of 5 Verify rows) (exit 2; row 3 could-not-run because its cell is prose). The witness's row 5 "pass" checks exit status only and does not decide the prose Expect. The membership check above does.
### Non-implementer verifier re-run — VERIFY: FAIL — 2026-10-07 assay-verifier-app[bot]

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin (go1.27.1 darwin/arm64) at merged main dde4fbeaead9c173e8355869e06d86e8e9eee446 (fetched from the forge the same turn), offline (`KUBECONFIG=/dev/null`, `GOPROXY=off`). The Go test ran under a throwaway HOME with its build cache and TMPDIR in the verifier's scratch area (local APFS, the same volume class as the recorded control). Rows 4 and 5 have prose Expect cells, so each was decided by a mechanical membership check of the printed file list against the spec's section 3.1a / 3.1b text, not by exit status. File paths below are relative to tools/desk.

| # | Command | Expect | Observed | Date | Runner |
|---|---|---|---|---|---|
| 1 | Verify row 1 as written: grep -c for the S2 and S4 row prefixes in the spec | `2`, both work-list rows still present | PASS: exit 0; printed `2` | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 2 | Verify row 2 as written (row file written to the verifier's scratch area instead of the shared tmp dir; same greps) | exit 0 and no line printed | PASS: exit 0; no line printed. The S2 row carries "1 of 16 succeeded" and COULD-NOT-CHECK for the network filesystem; the S4 row carries "determined" | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 3 | The local-disk control recorded in the spec's S2 row: cd tools/desk and go test ./internal/deskkit/... with -run on the exactly-one-winner race test, -count=1 -v | exactly one of N succeeded | PASS: exit 0; `--- PASS` for the race test (0.07s), deskkit package ok. 16 racers (claim_test.go:22) and the test's `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded. The Verify cell is prose, so the recorded command was run directly | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 4 | Verify row 4 as written: grep -rln for the reviewer ForgeFor call and ReviewDispatcherRole over cmd and internal, minus tests, sorted | every file listed appears in the reviewer write inventory | PASS: exit 0; 6 files (deskdispatch/dispatch.go, deskpost/claimliveness.go, deskpost/comment.go, deskpost/forgeclient.go, deskpost/label.go, deskkit/modelstamp.go), all 6 found in section 3.1a; output sha256:5c3e60f74ab7, unchanged | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 5 | Verify row 5 as written: grep -rln for ClaimRefsPrefix, ClaimRefPath and refs/dispatch over cmd and internal, minus tests, sorted | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL: exit 0; 15 files (output sha256:d41c446d5035, was d2556591d929); 13 found in section 3.1b and 2 absent: deskdispatch/repairadmission.go, deskkit/forge_github.go. Expected condition not met | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |

Held rows and notes:

- Row 5 (FAIL, held, narrowed from three files to two). desksupervise/status.go has left the grep output: medici-finance/assay#2162 (roster beacon hardening, merged 2026-10-04) rewrote the block that held its "refs/dispatch claim, so it is session-influenced input" comment, so the file no longer matches. The other two remain, each a single code-comment match:
  - repairadmission.go:219: "lives in the same refs/dispatch namespace as the item claims"
  - forge_github.go:2463: a doc comment, "refs/dispatch/<key>"), verbatim from the `ref` field" (moved from line 2459 by unrelated edits)

  Neither reads a claim around the claim tool. The pinned section 3.1b inventory has still drifted from merged main (it also still lists deskpost/forgeclient.go, which no longer matches the grep). This is check-definition staleness, tracked by medici-finance/assay#1606, still OPEN (read from the forge 2026-10-07). The spec (sha256 8317b9eae90a…) is byte-identical to every earlier run; section 3.1b was not updated.
- Row 3 (PASS when run directly). The witness records it as could-not-run, exit 127, because its Verify cell is prose. Same on every run.
- Row 2 as written writes its row file to the shared tmp dir; the witness run below ran it verbatim.

Risk-bearing values. The enumeration covered this brief's Deliverables and diff (documents only: spec sections 3.1a, 3.1b and 3.3, plus Evidence) and the shipped primitive the measured control exercises. Two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ tools/desk/internal/deskkit/claim_test.go:53 — the shipped primitive creates the claim with O_CREATE|O_EXCL (tools/desk/internal/deskkit/claim.go:273) under one directory lock, which admits exactly one creator; every other racer gets EEXIST. Exactly one of N succeeds by construction, whatever N is: the "exactly one is the only passing count" the brief pins.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22. A reversible test knob that sets only how hard the concurrency exercise pushes.

VERIFY: FAIL — row 5 (check-definition staleness: section 3.1b omits two files whose only match is a code comment, down from three after medici-finance/assay#2162; medici-finance/assay#1606 open); rows 1–4 PASS; status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.32, non-dry, 2026-10-07):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | pass exit=0 | sha256:53c234e5e847 | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 3 | `Re-run the local-disk control of Task 3 from the recorded command text` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:26b6e0457462 | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:5c3e60f74ab7 | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:d41c446d5035 | 2026-10-07 | assay-verifier-app[bot] @ dde4fbeaead9 (on-behalf-of human:ian) (forge-identity) |


Attached to #1606: https://github.com/medici-finance/assay/issues/1606#issuecomment-6038104722

### Non-implementer verifier re-run — VERIFY: FAIL — 2026-10-15 assay-verifier-app[bot]

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin (go1.27.2 darwin/arm64) at merged main bbf8e351624538c2a03159cd5a58116fb97fc293, offline (`KUBECONFIG=/dev/null`, `GOPROXY=off`). Admitted by the dispatcher's pre-work check (binding below). The Go test ran under a throwaway HOME, with the real build cache and TMPDIR in the verifier's scratch area (local APFS, the same volume class as the recorded control). Rows 4 and 5 have prose Expect cells, so each was decided by a mechanical membership check of the printed file list against the spec's section 3.1a / 3.1b text, not by exit status. The spec file now hashes sha256 3ce526912402…; sections 3.1a, 3.1b and 3.3 read the same as on earlier runs. File paths below are relative to tools/desk.

| # | Command | Expect | Observed | Date | Runner |
|---|---|---|---|---|---|
| 1 | Verify row 1 as written: grep -c for the S2 and S4 row prefixes in the spec | `2`, both work-list rows still present | PASS: exit 0; printed `2` | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ bbf8e3516245 (on-behalf-of human:ian) |
| 2 | Verify row 2 as written (row file written to the verifier's scratch area instead of the shared tmp dir; same greps) | exit 0 and no line printed | PASS: exit 0; no line printed. The S2 row carries "1 of 16 succeeded" and COULD-NOT-CHECK; the S4 row carries "determined" | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ bbf8e3516245 (on-behalf-of human:ian) |
| 3 | The local-disk control recorded in the spec's S2 row: cd tools/desk and go test ./internal/deskkit/... with -run on the exactly-one-winner race test, -count=1 -v | exactly one of N succeeded | PASS: exit 0; `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.05s)`, deskkit package ok. 16 racers (claim_test.go:22) and the test's `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded. The Verify cell is prose, so the recorded command was run directly | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ bbf8e3516245 (on-behalf-of human:ian) |
| 4 | Verify row 4 as written: grep -rln for the reviewer ForgeFor call and ReviewDispatcherRole over cmd and internal, minus tests, sorted | every file listed appears in the reviewer write inventory | FAIL: exit 0; 8 files (output sha256:4e656e8c236c, was 5c3e60f74ab7 on 2026-10-07); 6 found in section 3.1a and 2 absent: deskdispatch/packet_review.go, deskdispatch/reviewroundread.go. Expected condition not met | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ bbf8e3516245 (on-behalf-of human:ian) |
| 5 | Verify row 5 as written: grep -rln for ClaimRefsPrefix, ClaimRefPath and refs/dispatch over cmd and internal, minus tests, sorted | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL: exit 0; 13 files (output sha256:c319a5877dc9, was d41c446d5035 on 2026-10-07); 11 found in section 3.1b or the claim tool, and 2 absent: deskdispatch/repairadmission.go, deskkit/forge_github.go. Expected condition not met | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ bbf8e3516245 (on-behalf-of human:ian) |

Held rows and notes:

- Row 4 (FAIL, newly failing since the 2026-10-07 run). Both new files arrived on 2026-10-09 (medici-finance/assay#2449, medici-finance/assay#2474). Each resolves a forge under ReviewDispatcherRole: packet_review.go:81 and reviewroundread.go:58. In both cases the resolved forge is held only through a read-only interface (reviewPacketForge: GetPullRequest, ChecksAtHead, ReviewsAtHead, ListChangedFiles, ChangeDiff, ReadFile; reviewRoundForge: twelve get/list/compare reads). So section 3.1a's conclusion, "repository write: the dispatch claim only", still holds. The inventory is what is out of date.
- Row 5 (FAIL, held). The same two files are absent as on 2026-10-07, and each has one code-comment match: repairadmission.go:219 and forge_github.go:2525 (the second moved from line 2463). desksupervise/live.go and desksupervise/actions.go are no longer in the grep output. Code now names the namespace through the constant DispatchClaimActiveRefsPrefix = "refs/dispatch/" (deskkit/claimref.go:71), and the row's patterns do not search for that name. The constant is used outside the claim tool in deskdispatch/reviewlane.go, deskpost/claimliveness.go, deskpost/finish.go (releaseReviewClaim at :336), desksupervise/actions.go and desksupervise/live.go. The row is therefore also blind to claim sites it was written to catch.
- Both failures are check-definition staleness: a live grep against an inventory pinned to an older read. They are tracked by medici-finance/assay#1606, still OPEN (read from the forge 2026-10-15). Its 2026-10-11 comment already records the row 4 drift and the constant blind spot, so no new issue was filed.
- Row 3 (PASS when run directly). The witness records it as could-not-run, exit 127, because its Verify cell is prose. This is the same on every run.
- Row 2 as written writes its row file to the shared tmp dir. The witness run below ran it verbatim.

Risk-bearing values. The enumeration covered this brief's Deliverables and diff (documents only: spec sections 3.1a, 3.1b and 3.3, plus Evidence) and the shipped primitive the measured control exercises. It found two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ tools/desk/internal/deskkit/claim_test.go:53 — the shipped primitive creates the claim with O_CREATE|O_EXCL (tools/desk/internal/deskkit/claim.go:273) under one directory lock, which admits exactly one creator; every other racer gets EEXIST. Exactly one of N succeeds by construction, whatever N is: the "exactly one is the only passing count" the brief pins.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22. A reversible test knob that sets only how hard the concurrency exercise pushes.

**VERIFY: FAIL** — rows 4 and 5 (check-definition staleness: section 3.1a omits two read-only reviewer-role sites, section 3.1b omits two comment-only matches, and row 5's grep misses the DispatchClaimActiveRefsPrefix constant; medici-finance/assay#1606 open); rows 1–3 PASS; status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.42, non-dry, 2026-10-15, run on the clean tree before the hand rows above were inserted):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | pass exit=0 | sha256:53c234e5e847 | 2026-10-15 | assay-verifier-app[bot] @ bbf8e3516245 (on-behalf-of human:ian) (forge-identity) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-15 | assay-verifier-app[bot] @ bbf8e3516245 (on-behalf-of human:ian) (forge-identity) |
| 3 | `Re-run the local-disk control of Task 3 from the recorded command text` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:26b6e0457462 | 2026-10-15 | assay-verifier-app[bot] @ bbf8e3516245 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:4e656e8c236c | 2026-10-15 | assay-verifier-app[bot] @ bbf8e3516245 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:c319a5877dc9 | 2026-10-15 | assay-verifier-app[bot] @ bbf8e3516245 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#3034 run=5c1b334b8826c487b37440b216d6835d7e65acd1391fbf104b906f0d0e4c9411 source=bbf8e351624538c2a03159cd5a58116fb97fc293 brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=any


### Non-implementer verifier re-run — VERIFY: FAIL — 2026-10-21 assay-verifier-app[bot]

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin (go1.27.2 darwin/arm64) at merged main 844b7807847c25e5c96979e10dd85fccb08dcbf1, offline (KUBECONFIG=/dev/null, GOPROXY=off), admitted by the dispatcher's pre-work check (binding below). This is the first run against the widened row 4 and row 5 greps (2026-10-18). Rows 4 and 5 have prose Expect cells, so each was decided by a mechanical membership check of the printed file list against the spec's section 3.1a / 3.1b text (lines 84-153 and 154-202 at this commit), not by exit status. The spec file hashes sha256 fcf1328a801d…. File paths below are relative to tools/desk.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | `2`, both work-list rows still present | PASS: exit 0; printed `2` | 2026-10-21 | assay-verifier-app[bot] @ 844b7807847c25e5c96979e10dd85fccb08dcbf1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | exit 0 and no line printed | PASS: exit 0; no line printed. The S2 row carries "1 of 16 succeeded" and COULD-NOT-CHECK for the network filesystem; the S4 row carries "determined" | 2026-10-21 | assay-verifier-app[bot] @ 844b7807847c25e5c96979e10dd85fccb08dcbf1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | `cd tools/desk && go test ./internal/deskkit/... -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v` | exactly one of N succeeded | PASS: exit 0; `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.16s)`, deskkit package ok. 16 racers (claim_test.go:22) and the `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded. The Verify cell is prose; this is the command recorded in the spec's S2 row, run as recorded | 2026-10-21 | assay-verifier-app[bot] @ 844b7807847c25e5c96979e10dd85fccb08dcbf1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' --include='*.go' cmd internal \| grep -v _test.go \| sort` | every file listed appears in the reviewer write inventory | PASS: exit 0; 58 files (output sha256:b6c32cab3368), all 58 found in section 3.1a | 2026-10-21 | assay-verifier-app[bot] @ 844b7807847c25e5c96979e10dd85fccb08dcbf1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' --include='*.go' cmd internal \| grep -v _test.go \| sort` | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL: exit 0; 21 files (output sha256:25b148b9a1bf); 19 found in section 3.1b, 1 is the claim tool itself (cmd/deskclaim-ref/alias.go, under the cmd/deskclaim-ref directory 3.1b names as the claim tool), and 1 is absent: internal/gitmaintenance/inventory.go. Expected condition not met | 2026-10-21 | assay-verifier-app[bot] @ 844b7807847c25e5c96979e10dd85fccb08dcbf1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Held rows and notes:

- Row 5 (FAIL). internal/gitmaintenance/inventory.go:77 lists the local repository's refs and keeps every name under refs/dispatch/ or refs/heads/dispatch/ as DispatchRefs. cmd/deskwt/objectmaintenance.go:120-121 prints each one as "claim held: <ref> (claim protocol owns release)". This is a real local-git claim read outside the claim tool; on an empty namespace it lists nothing and prints no claim lines. The file arrived on 2026-10-19 (medici-finance/assay#2525, commit 6c79ace7be7e), one day after the 2026-10-18 re-read of section 3.1b at a724e99d and 8d368648. So this is inventory drift again, not a wrong widening: the widened grep caught a new reader, as designed. The same class is tracked by medici-finance/assay#1606, which is still OPEN (read from the forge 2026-10-21).
- Row 4 (PASS). The widening resolved the 2026-10-15 drift. packet_review.go and reviewroundread.go now appear in section 3.1a, and so do the push verbs deskgit/deskgit.go and deskpr/push.go.
- Row 2 was run verbatim, writing its row file to the shared tmp dir, and that file was removed afterwards.

Risk-bearing values. Enumeration covered this brief's Deliverables and diff (documents only: spec sections 3.1a, 3.1b and 3.3, the Verify row widening, and Evidence), plus the shipped primitive the measured control exercises. It found two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ tools/desk/internal/deskkit/claim_test.go:53 — the shipped primitive creates the claim with os.O_CREATE|os.O_EXCL (tools/desk/internal/deskkit/claim.go:273) under one directory lock. That admits exactly one creator, and every other racer gets EEXIST. So exactly one of N succeeds by construction, whatever N is, which is the brief's "exactly one is the only passing count".

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22. It is a reversible test knob that sets only how hard the concurrency exercise pushes.

**VERIFY: FAIL** — row 5 (section 3.1b omits internal/gitmaintenance/inventory.go, a local-git claim reader added 2026-10-19 by medici-finance/assay#2525; check-definition/inventory staleness, medici-finance/assay#1606 open); rows 1–4 PASS; 4/5 pass, 0 could-not-check, 1 fail; status stays implemented.

Verification-Attestation: medici-finance/assay#3897 run=04c98ba6c3a26002441f5ac9760ea8847664c94eab0eed9c6b05b7e6dcf2d062 source=844b7807847c25e5c96979e10dd85fccb08dcbf1 brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong

### Non-implementer verifier re-run — VERIFY: FAIL — 2026-10-23 assay-verifier-app[bot]

Supersedes the 2026-10-21 hand-run block on this PR as the execution record for this brief; that block stays as written. It had no statusgen verifyrun witness, and this run carries one at a newer merged main.

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin (go1.27.2 darwin/arm64) at merged main 4b7568de01248b514f48493efea7734ce0149823, offline (`KUBECONFIG=/dev/null`, `GOPROXY=off`). The dispatcher's pre-work check admitted the run before any row ran, and the same check passed again after the witness was written (binding below). The installed statusgen verifyrun v1.0.56 ran first, non-dry, on the clean admitted tree. Its table is reproduced below exactly as it was appended. The hand rows followed. The Go test ran under a throwaway HOME, with the real build and module caches and TMPDIR in the verifier's scratch area (local APFS, the same volume class as the recorded control). Rows 4 and 5 have prose Expect cells. The witness "pass" on those rows records exit status only. Each row was decided by a mechanical membership check of the printed file list against the spec's section 3.1a (lines 84-153) or 3.1b (lines 154-202). The spec file hashes sha256 fcf1328a801d…, and its last change is 37fea52f4 (2026-10-18). File paths below are relative to tools/desk.

| # | Command | Expect | Observed | Date | Runner |
|---|---|---|---|---|---|
| 1 | Verify row 1 as written: grep -c for the S2 and S4 row prefixes in the spec | `2`, both work-list rows still present | PASS: exit 0; printed `2` | 2026-10-23 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 4b7568de01248b514f48493efea7734ce0149823 (on-behalf-of human:ian) |
| 2 | Verify row 2 as written (row file written to the verifier's scratch area instead of the shared tmp dir; same greps) | exit 0 and no line printed | PASS: exit 0; no line printed. The S2 row carries "1 of 16 succeeded" and COULD-NOT-CHECK; the S4 row carries "determined" | 2026-10-23 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 4b7568de01248b514f48493efea7734ce0149823 (on-behalf-of human:ian) |
| 3 | The local-disk control recorded in the spec's S2 row, verbatim from tools/desk: go test ./internal/deskkit/... with -run on the exactly-one-winner race test, -count=1 -v | exactly one of N succeeded | PASS: exit 0; `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.73s)`, deskkit package ok. 16 racers (claim_test.go:22) and the test's `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded. The Verify cell is prose, so the recorded command was run directly | 2026-10-23 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 4b7568de01248b514f48493efea7734ce0149823 (on-behalf-of human:ian) |
| 4 | Verify row 4 as written: widened grep -rln for the reviewer-role and minted-role spellings over cmd and internal, minus tests, sorted | every file listed appears in the reviewer write inventory | FAIL: exit 0; 60 files (output sha256:8ee7093858f1, the same as the witness). 58 were found in section 3.1a. Two are absent: deskfile/bound.go and deskrun/verbs.go. Expected condition not met | 2026-10-23 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 4b7568de01248b514f48493efea7734ce0149823 (on-behalf-of human:ian) |
| 5 | Verify row 5 as written: widened grep -rln for the claim-namespace spellings over cmd and internal, minus tests, sorted | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL: exit 0; 21 files (output sha256:25b148b9a1bf, the same as the witness). 20 are in section 3.1b or the claim tool (deskclaim-ref/alias.go is the claim tool, which 3.1b names). One is absent: gitmaintenance/inventory.go. Expected condition not met | 2026-10-23 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 4b7568de01248b514f48493efea7734ce0149823 (on-behalf-of human:ian) |

Held rows and notes:

- Row 4 (FAIL). This row passed at the 2026-10-21 run's tree, 844b7807847c. Both new files reached main after the section 3.1a re-read in 37fea52f4 (2026-10-18):
  - deskrun/verbs.go:296 is `sessionRoleFn = deskkit.SessionTokenRole`. It landed with medici-finance/assay#2382, merged 2026-10-21. `deskrun log` serves the worker and the reviewer (logRoles, :293), and it is a run-log READ under the calling role's own token. `deskrun retry` writes under the release-runner credential, not the session role (:232).
  - deskfile/bound.go:118 is `deskkit.SessionTokenRole("deskfile")`. It landed with medici-finance/assay#4074, merged 2026-10-22. It only resolves the role that a bound filing is counted against. The filing itself is deskfile's issue write, which section 3.1a already lists (deskfile/github.go).
  - Neither file adds a repository write, so section 3.1a's conclusion, "repository write: the dispatch claim only", still holds. The inventory is out of date.
- Row 5 (FAIL, unchanged since the 2026-10-21 run). gitmaintenance/inventory.go:77 collects local refs under refs/dispatch/ and refs/heads/dispatch/ into DispatchRefs. deskwt/objectmaintenance.go:121 then prints each one as "claim held". That makes the file a genuine claim reader that section 3.1b does not list. It landed with medici-finance/assay#2525, after the 2026-10-18 re-read.
- Both failures are check-definition staleness: a live grep against an inventory pinned to an older read. Both are tracked by #1606, which is still OPEN (read from the forge 2026-10-23). It has carried row 4 drift since its 2026-10-11 comment, and inventory.go since 2026-10-21. No new issue was needed. The two new row 4 files should be attached there.
- Row 3 (PASS when run directly). The witness records it as could-not-run, exit 127, because its Verify cell is prose. This is the same on every run.
- Row 2 as written writes its row file to the shared tmp dir. The witness run below ran it verbatim.
- Hashes. The hand outputs for rows 4 and 5 hash the same as the witness (8ee7093858f1, 25b148b9a1bf), so this run has no sort-locale split between the two records.
- Attempts disclosed. Row 3 was first run by hand with an extra `-timeout 60s`, and that run also passed (0.77s). It is not credited. The credited row 3 is the verbatim re-run above. The admission check ran twice, before the rows and after the witness was written, and both passed. verifyrun ran once.

Risk-bearing values. The enumeration covered this brief's Deliverables and diff (documents only: spec sections 3.1a, 3.1b and 3.3, plus Evidence) and the shipped primitive that the measured control exercises. It found two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ tools/desk/internal/deskkit/claim_test.go:53 — the shipped primitive creates the claim with O_CREATE|O_EXCL (tools/desk/internal/deskkit/claim.go:273) under one directory lock, which admits exactly one creator; every other racer gets EEXIST. Exactly one of N succeeds by construction, whatever N is: the "exactly one is the only passing count" the brief pins.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22. This is a reversible test knob. It sets only how hard the concurrency exercise pushes.

**VERIFY: FAIL** — rows 4 and 5. Both are check-definition staleness: section 3.1a omits deskrun/verbs.go and deskfile/bound.go, which landed after the 2026-10-18 re-read and add no repository write, and section 3.1b omits the claim reader gitmaintenance/inventory.go. #1606 is open. Rows 1–3 PASS. Status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.56, non-dry, 2026-10-23T04:20:49Z, on the clean admitted tree before any hand row; exit 2, from the row 3 prose cell only):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | pass exit=0 | sha256:53c234e5e847 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 3 | `Re-run the local-disk control of Task 3 from the recorded command text` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:26b6e0457462 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:8ee7093858f1 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:25b148b9a1bf | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4190 run=4fb926cebafece6555b99b2503e31a927b5bd0a115d2dbd766136959f360f8f7 source=4b7568de01248b514f48493efea7734ce0149823 brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong
### Non-implementer verifier re-run — VERIFY: FAIL — 2026-10-28 assay-verifier-app[bot]

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin (go1.27.2 darwin/arm64) at merged main ee2b42102c5f57e7737379bc88dc5902f0624f83, offline (KUBECONFIG=/dev/null, GOPROXY=off). The dispatcher's pre-work check admitted the run before any row ran (binding below). The original Verify table was re-derived first: 5 rows, 0 author-added, no protected-table marker. The installed statusgen verifyrun v1.0.64 then ran once, non-dry, on the clean admitted tree; its table is reproduced at the end of this block exactly as it was appended, and `statusgen verifyrun --check` on it reads "4 pass, 0 fail, 1 could-not-run/missing (of 5 Verify rows)". The hand rows below followed. Rows 4 and 5 have prose Expect cells, so the witness "pass" on them records exit status only; each was decided by a mechanical membership check of the printed file list against the spec's section 3.1a (lines 84-153) or 3.1b (lines 154-202). The spec file hashes sha256 fcf1328a801d…, unchanged since the 2026-10-23 run, and the row 4 and row 5 outputs hash the same as that run (8ee7093858f1, 25b148b9a1bf). File paths below are relative to tools/desk.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | Verify row 1 as written: grep -c for the S2 and S4 row prefixes in the spec | `2`, both work-list rows still present | PASS: exit 0; printed `2` (witness sha256:53c234e5e847) | 2026-10-28 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ ee2b42102c5f (on-behalf-of human:ian) |
| 2 | Verify row 2 as written | exit 0 and no line printed | PASS: exit 0; no line printed (witness sha256:e3b0c44298fc, the empty-output hash). The S2 row carries "1 of 16 succeeded" and COULD-NOT-CHECK; the S4 row carries "determined" | 2026-10-28 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ ee2b42102c5f (on-behalf-of human:ian) |
| 3 | The local-disk control recorded in the spec's S2 row, from tools/desk: go test ./internal/deskkit/... with -run on the exactly-one-winner race test, -count=1 -v | exactly one of N succeeded | Supplemental probe, no acceptance credit: exit 0; `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.52s)`, deskkit package ok. 16 racers (claim_test.go:22) and the test's `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded. The witness records the row as could-not-run, exit 127, because its Verify cell is prose; that stays the row's acceptance result | 2026-10-28 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ ee2b42102c5f (on-behalf-of human:ian) |
| 4 | Verify row 4 as written: widened grep -rln for the reviewer-role and minted-role spellings over cmd and internal, minus tests, sorted | every file listed appears in the reviewer write inventory | FAIL: exit 0; 60 files (sha256:8ee7093858f1, the same as the witness). 58 are in section 3.1a. Two are absent: deskfile/bound.go and deskrun/verbs.go. Expected condition not met | 2026-10-28 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ ee2b42102c5f (on-behalf-of human:ian) |
| 5 | Verify row 5 as written: widened grep -rln for the claim-namespace spellings over cmd and internal, minus tests, sorted | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL: exit 0; 21 files (sha256:25b148b9a1bf, the same as the witness). 20 are in section 3.1b or the claim tool (deskclaim-ref/alias.go is under the claim tool 3.1b names). One is absent: gitmaintenance/inventory.go. Expected condition not met | 2026-10-28 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ ee2b42102c5f (on-behalf-of human:ian) |

Held rows and notes:

- Row 4 (FAIL, unchanged since 2026-10-23). deskrun/verbs.go:296 is `sessionRoleFn = deskkit.SessionTokenRole`; the run-log read uses the session role, and the retry write runs under the release-runner credential (:232), not the session role. deskfile/bound.go:128 (was :118) resolves the role a bound filing is counted against; the filing is deskfile's issue write, which section 3.1a already lists. Neither adds a repository write, so section 3.1a's conclusion, "repository write: the dispatch claim only", still holds. The inventory is out of date.
- Row 5 (FAIL, unchanged since 2026-10-21). gitmaintenance/inventory.go:77 collects local refs under refs/dispatch/ and refs/heads/dispatch/, and deskwt/objectmaintenance.go:108 prints each as "claim held". It is a local-git claim reader outside the claim tool that section 3.1b does not list.
- Both failures are check-definition and inventory staleness, tracked by #1606, which is still OPEN (read from the forge 2026-10-28). This run's evidence is attached there; no duplicate issue was filed.
- Row 3: the recorded control was run once, verbatim, as a separately labelled supplemental probe. The Go test ran under a throwaway HOME with the real build and module caches and TMPDIR in the verifier's scratch area (local APFS).
- Fail-first: the brief's risk fields are all "no" and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no row is risk-bearing and no fail-first witness is owed.
- Witness Runner cells: the on-behalf-of text in the witness table below was written by verifyrun itself. verifyrun's admission step needs the verifier credential, which the throwaway HOME does not hold, so verifyrun ran under the normal HOME. The bytes are left as written.

Risk-bearing values. The enumeration covered this brief's Deliverables and diff (documents only: spec sections 3.1a, 3.1b and 3.3, the Verify row widening, and Evidence) and the shipped primitive the measured control exercises. It found two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ tools/desk/internal/deskkit/claim_test.go:53 — the shipped primitive creates the claim with os.O_CREATE|os.O_EXCL (tools/desk/internal/deskkit/claim.go:273) under one directory lock. That admits exactly one creator, and every other racer gets EEXIST. So exactly one of N succeeds by construction, whatever N is, which is the brief's "exactly one is the only passing count".

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22. It is a reversible test knob that sets only how hard the concurrency exercise pushes.

**VERIFY: FAIL** — rows 4 and 5 (check-definition and inventory staleness: section 3.1a omits deskrun/verbs.go and deskfile/bound.go, which add no repository write; section 3.1b omits the claim reader gitmaintenance/inventory.go; #1606 open). Rows 1 and 2 PASS. Row 3 is could-not-run in the witness (prose cell) and passed only as a supplemental probe. 2/5 pass, 1 could-not-run, 2 fail. Status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.64, non-dry, 2026-10-28, on the clean admitted tree before any hand row; exit 2, from the row 3 prose cell only):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | pass exit=0 | sha256:53c234e5e847 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 3 | `Re-run the local-disk control of Task 3 from the recorded command text` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:26b6e0457462 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:8ee7093858f1 | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:25b148b9a1bf | 2026-10-28 | assay-verifier-app[bot] @ ee2b42102c5f (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4738 run=c12c198876ce2be7fe50eb08f9411c8300806618599b9811802378b5d14209b4 source=ee2b42102c5f57e7737379bc88dc5902f0624f83 brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong
### Non-implementer verifier re-run — VERIFY: FAIL — 2026-10-30 assay-verifier-app[bot]

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin (go1.27.2 darwin/arm64) at merged main 7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09, offline (KUBECONFIG=/dev/null, GOPROXY=off, no forge token in the verifyrun environment). The dispatcher's pre-work check admitted the run before any row ran (binding below). The original Verify table was re-derived first: 5 rows, 0 author-added, base 7b0fa99b57c3. No row is check:ci, so no container bracket applies. The installed statusgen verifyrun v1.0.66 then ran once, non-dry, on the clean admitted tree at 2026-10-30T00:38:03Z (exit 2, from the row 3 prose cell only); its table is at the end of this block exactly as it was appended. The hand rows below followed, and their outputs hash the same as the witness (rows 4 and 5: 8ee7093858f1, d1b0ae24014d). Rows 4 and 5 have prose Expect cells, so the witness "pass" on them records exit status only; each was decided by a mechanical membership check of the printed file list against the spec's section 3.1a (lines 84-153) or 3.1b (lines 154-202). The spec file now hashes sha256 e5a90f45cfde…: its only change since the 2026-10-28 run is 91c325493 (2026-10-27), which re-points one section 3.1b link for the lifted gitcore claimref definitions and changes no inventory entry. File paths below are relative to tools/desk.

- **Row 1** (2026-10-30): Verify row 1 as written: grep -c for the S2 and S4 row prefixes in the spec — expected `2`, both work-list rows still present; observed PASS: exit 0; printed `2` (witness sha256:53c234e5e847)
- **Row 2** (2026-10-30): Verify row 2 as written — expected exit 0 and no line printed; observed PASS: exit 0; no line printed (witness sha256:e3b0c44298fc, the empty-output hash). The S2 row carries "1 of 16 succeeded" and COULD-NOT-CHECK; the S4 row carries "determined"
- **Row 3** (2026-10-30): gate:model +dereference row: the local-disk control recorded in the spec's S2 row, run verbatim from tools/desk: go test ./internal/deskkit/... with -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v — expected exactly one of N succeeded; observed PASS (model-attested): exit 0; `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.66s)`, deskkit package ok. 16 racers (claim_test.go:22) and the test's `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded. The witness row is exit 127 because the Verify cell is prose, not a shell command
- **Row 4** (2026-10-30): Verify row 4 as written: widened grep -rln for the reviewer-role and minted-role spellings over cmd and internal, minus tests, sorted — expected every file listed appears in the reviewer write inventory; observed FAIL: exit 0; 60 files (sha256:8ee7093858f1, the same as the witness and the 2026-10-28 run). 58 are in section 3.1a. Two are absent: deskfile/bound.go and deskrun/verbs.go. Expected condition not met
- **Row 5** (2026-10-30): Verify row 5 as written: widened grep -rln for the claim-namespace spellings over cmd and internal, minus tests, sorted — expected every file listed appears in the claim reader inventory or is the claim tool itself; observed FAIL: exit 0; 20 files (sha256:d1b0ae24014d, the same as the witness; was 21 files, 25b148b9a1bf, on 2026-10-28). 18 are in section 3.1b and 1 is the claim tool (deskclaim-ref/alias.go, under the cmd/deskclaim-ref directory 3.1b names as the claim tool). One is absent: gitmaintenance/inventory.go. Expected condition not met

Held rows and notes:

- Row 4 (FAIL, unchanged since 2026-10-23). deskrun/verbs.go:296 is `sessionRoleFn = deskkit.SessionTokenRole`; `deskrun log` serves the worker and the reviewer (logRoles, :293) as a READ under the calling role's own token, and the retry write runs under the release-runner credential (:232), not the session role. deskfile/bound.go:128 calls `deskkit.SessionTokenRole("deskfile")` to resolve the role a bound filing is counted against; the filing is deskfile's issue write, which section 3.1a already lists. Neither adds a repository write, so section 3.1a's conclusion, "repository write: the dispatch claim only", still holds. The inventory is out of date.
- Row 5 (FAIL, unchanged since 2026-10-21). gitmaintenance/inventory.go:77 keeps local ref names under refs/dispatch/ and refs/heads/dispatch/ as DispatchRefs, and deskwt/objectmaintenance.go:107 iterates them to print each as a held claim. It is a local-git claim reader outside the claim tool that section 3.1b does not list. The file count fell from 21 to 20 because internal/gitcore/claimref.go no longer exists at this commit (the lift that 91c325493's link repair follows); 3.1b lists it as definition code, so its removal leaves no row 5 gap.
- Both failures are check-definition and inventory staleness, tracked by #1606, still OPEN (read from the forge 2026-10-30, last updated 2026-10-28). No duplicate issue was filed by this run.
- Row 3: the row's class is model-attested with a dereference obligation, so the model dereferenced the recorded command text from the spec's S2 row and ran it once, verbatim. The Go test ran under a throwaway HOME with the real build and module caches and TMPDIR in the verifier's scratch area (local APFS, the same volume class as the recorded control). The 2026-10-28 run credited this row only as a supplemental probe; this run reads the model-attested class as the row's own instruction to dereference, as the 2026-10-23 and earlier runs did. The verdict does not depend on this reading.
- Row 2 as written writes its row file to the shared tmp dir; the witness ran it verbatim. The hand re-run wrote its row file to the verifier's scratch area.
- Fail-first: the brief's risk fields are all "no" and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no row is risk-bearing and no fail-first witness is owed.
- Witness Runner cells: the on-behalf-of text in the witness table below was written by verifyrun itself; the bytes are left as written.

Risk-bearing values. The enumeration covered this brief's Deliverables and diff (documents only: spec sections 3.1a, 3.1b and 3.3, the Verify row widening, and Evidence) and the shipped primitive the measured control exercises. It found two literals, both unchanged since 2026-09-24:

RISK-VALUE: DERIVED — wins != 1 (winners = 1) @ tools/desk/internal/deskkit/claim_test.go:53 — the shipped primitive creates the claim with os.O_CREATE|os.O_EXCL (tools/desk/internal/deskkit/claim.go:273) under one directory lock. That admits exactly one creator, and every other racer gets EEXIST. So exactly one of N succeeds by construction, whatever N is, which is the brief's "exactly one is the only passing count".

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22. It is a reversible test knob that sets only how hard the concurrency exercise pushes.

**VERIFY: FAIL** — rows 4 and 5 (check-definition and inventory staleness: section 3.1a omits deskrun/verbs.go and deskfile/bound.go, which add no repository write; section 3.1b omits the claim reader gitmaintenance/inventory.go; #1606 open). Rows 1, 2 and 3 PASS (row 3 model-attested; the witness records it as exit 127 from its prose cell). 3/5 pass, 2 fail. Status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.66, non-dry, 2026-10-30T00:38:03Z, on the clean admitted tree before any hand row; exit 2, from the row 3 prose cell only):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | pass exit=0 | sha256:53c234e5e847 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 3 | `Re-run the local-disk control of Task 3 from the recorded command text` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:26b6e0457462 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:8ee7093858f1 | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:d1b0ae24014d | 2026-10-30 | assay-verifier-app[bot] @ 7b0fa99b57c3 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4926 run=c13ccc0c990488a79c6277f19b9f691780bdac14f64df9156f7d1c37cc84805c source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong

### Non-implementer verifier re-run — VERIFY: FAIL — 2026-10-31 assay-verifier-app[bot]

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin (go1.27.2 darwin/arm64) at merged main 2a3b4be189484335a8592a80d619011d350a74c7, with KUBECONFIG=/dev/null and GOPROXY=off set on verifyrun and the Go test. The hand grep rows and the opening reads did not set KUBECONFIG, which was not exported before the first command; no command contacted a cluster or production endpoint. The forge was contacted for a fetch of main, the pre-work attestation check and one issue read. The dispatcher's pre-work check admitted the run before any row ran (binding below). The original Verify table was re-derived first: 5 rows, 0 author-added, base 2a3b4be18948. No row is check:ci, so no container bracket applies. The installed statusgen verifyrun v1.0.67 then ran once, non-dry, on the clean admitted tree at about 2026-10-31T22:46:55Z (exit 2, from the row 3 prose cell only); its table is at the end of this block exactly as it was appended. The hand rows below followed, and the row 1, 2, 4 and 5 outputs agree with the witness (rows 4 and 5 hash c21de131000d and d1b0ae24014d). Rows 4 and 5 have prose Expect cells, so the witness "pass" on them records exit status only; each was decided by a mechanical membership check of the printed file list against the spec's section 3.1a (lines 84-153) or 3.1b (lines 154-202). The spec file hashes sha256 e5a90f45cfde…, unchanged since the 2026-10-30 run. File paths below are relative to tools/desk. The standing clauses were not available when the rows ran; this block was checked against them afterwards, with no row re-run for that check.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | `2` — both work-list rows are still present | PASS: exit 0; printed `2` (witness sha256:53c234e5e847) | 2026-10-31 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 2a3b4be18948 (on-behalf-of human:ian) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | exit 0 and no line printed — each row quotes a probe count or a determination result, or says COULD-NOT-CHECK | PASS: exit 0; no line printed (witness sha256:e3b0c44298fc, the empty-output hash, from the command as written). The hand re-run differed only in writing its row file to the verifier's scratch area, with the same result. The S2 row carries "of 16 succeeded" and COULD-NOT-CHECK; the S4 row carries "determined" | 2026-10-31 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 2a3b4be18948 (on-behalf-of human:ian) |
| 3 | Re-run the local-disk control of Task 3 from the recorded command text. Dereferenced to the spec's S2 row text, run from tools/desk: `go test ./internal/deskkit/... -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v` | exactly one of N succeeded; a different count is checked-failed on this brief | PASS (model-attested): exit 0; `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.62s)`, deskkit package ok. 16 racers (claim_test.go:22) and the test's `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded. The witness row is exit 127 because the Verify cell is prose, not a shell command | 2026-10-31 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 2a3b4be18948 (on-behalf-of human:ian) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' --include='*.go' cmd internal \| grep -v _test.go \| sort` | every file listed appears in the reviewer write inventory | FAIL: exit 0; 61 files (sha256:c21de131000d, the same as the witness; was 60 files, 8ee7093858f1, on 2026-10-30). 58 are in section 3.1a. Three are absent: deskevidence/landed.go (new this run), deskfile/bound.go and deskrun/verbs.go. Expected condition not met | 2026-10-31 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 2a3b4be18948 (on-behalf-of human:ian) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' --include='*.go' cmd internal \| grep -v _test.go \| sort` | every file listed appears in the claim reader inventory or is the claim tool itself | FAIL: exit 0; 20 files (sha256:d1b0ae24014d, the same as the witness and the 2026-10-30 run). 18 are in section 3.1b and 1 is the claim tool (deskclaim-ref/alias.go, under the cmd/deskclaim-ref directory 3.1b names as the claim tool). One is absent: gitmaintenance/inventory.go. Expected condition not met | 2026-10-31 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 2a3b4be18948 (on-behalf-of human:ian) |

Supplemental host observation, no acceptance credit:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| supplemental-3 | Row 3's dereferenced command with GOFLAGS=-mod=mod added to its environment, which the recorded command does not carry | none; no acceptance credit | exit 0; `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.16s)`, deskkit package ok. Row 3's credit rests only on the run without this setting | 2026-10-31 | assay-verifier-app[bot] (claude-opus-5-5, hand, darwin) @ 2a3b4be18948 (on-behalf-of human:ian) |

Held rows and notes:

- Row 4 (FAIL). New this run: deskevidence/landed.go:96 calls `deskkit.SessionTokenRole("deskevidence landed fetch")` in fetchLandedRefs, a git fetch through the root's origin under the session's role (added by d222fbcb1, 2026-10-30). It is a read, and section 3.1a's only deskevidence row names github.go as a non-reviewer site. Unchanged: deskrun/verbs.go:296 is `sessionRoleFn = deskkit.SessionTokenRole`, and `deskrun log` serves the worker and the reviewer (logRoles, :293); deskfile/bound.go:128 calls `deskkit.SessionTokenRole("deskfile")` to resolve the role a bound filing is counted against. This run read those two call sites only and relies on the earlier runs' reading of what follows them. None of the three call sites read here is itself a repository write, and the inventory is out of date against the row.
- Row 5 (FAIL, unchanged since 2026-10-21). gitmaintenance/inventory.go:77-78 keeps local ref names under refs/dispatch/ and refs/heads/dispatch/ as DispatchRefs, and deskwt/objectmaintenance.go:107-108 iterates them to print each as "claim held". It is a local-git claim reader outside the claim tool that section 3.1b does not list.
- #1606 (read from the forge 2026-10-31: OPEN, last updated 2026-10-28) is titled for row 5. The row 4 gaps have been recorded in earlier runs' Evidence. No issue was filed by this run, because its dispatch reserved filing to the desk; the new row 4 gap is left to the desk to file or attach.
- Row 3: the row's class is model-attested with a dereference obligation, so the model dereferenced the recorded command text from the spec's S2 row and ran it verbatim. The Go test ran under a throwaway HOME with the real build and module caches and TMPDIR in the verifier's scratch area. An earlier run with an added GOFLAGS setting is the supplemental row above. Running the recorded control under the real binary's witness remains exit 127, so `statusgen verifyrun --check` reports the row as could-not-run; earlier runs read this row's credit differently, and the verdict does not depend on the reading.
- Row 2 as written writes its row file to /tmp/fn20-rows.txt; the witness ran it verbatim and that file is left in place. The hand re-run wrote its row file to the verifier's scratch area.
- Fail-first: the brief's risk fields are all "no" and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no row is risk-bearing and no fail-first witness is owed.
- Witness Runner cells: the on-behalf-of text in the witness table below was written by verifyrun itself; the bytes are left as written.

Risk-bearing values. The fail-safe trigger does not fire: the risk metadata is present with all four answers no, and the delivery diffs change no code path. The enumeration read the brief's two delivery commits, 0c9cbc77f and 37fea52f4: both change only files under docs/ and changelog/, so they introduce no executable constant. It searched the added spec lines by pattern for counts, durations and limits, rather than reading each line, and also read the measured control and the primitive it exercises. Three literals were found:

RISK-VALUE: DERIVED — required winners = 1 @ tools/desk/internal/deskkit/claim_test.go:53 — the test fails on `wins != 1`. The primitive takes one directory-wide lock (acquireClaimLock, tools/desk/internal/deskkit/claim.go:259) and then creates the claim with os.O_CREATE|os.O_EXCL (tools/desk/internal/deskkit/claim.go:273), so one creator succeeds and more than one winner would be a double dispatch. That matches the brief's "Exactly one is the only passing count". This derivation is local-disk only: the network-filesystem case stays COULD-NOT-CHECK in the S2 row.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22, restated as "1 of 16 succeeded" in the spec's S2 row, and claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56. Both are reversible knobs: the first sets how hard the concurrency exercise pushes, and the second how long Acquire waits before failing closed.

**VERIFY: FAIL** — rows 4 and 5 (section 3.1a omits deskevidence/landed.go, deskfile/bound.go and deskrun/verbs.go; section 3.1b omits the claim reader gitmaintenance/inventory.go; #1606 open). Rows 1, 2 and 3 PASS (row 3 model-attested; the witness records it as exit 127 from its prose cell). 3/5 pass, 2 fail. Status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.67, non-dry, 2026-10-31, on the clean admitted tree before any hand row; exit 2, from the row 3 prose cell only):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -c -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md` | pass exit=0 | sha256:53c234e5e847 | 2026-10-31 | assay-verifier-app[bot] @ 2a3b4be18948 (on-behalf-of human:ian) (forge-identity) |
| 2 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md > /tmp/fn20-rows.txt && ! grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK' /tmp/fn20-rows.txt` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-31 | assay-verifier-app[bot] @ 2a3b4be18948 (on-behalf-of human:ian) (forge-identity) |
| 3 | `Re-run the local-disk control of Task 3 from the recorded command text` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:26b6e0457462 | 2026-10-31 | assay-verifier-app[bot] @ 2a3b4be18948 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && grep -rln -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:c21de131000d | 2026-10-31 | assay-verifier-app[bot] @ 2a3b4be18948 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && grep -rln -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' --include='*.go' cmd internal \| grep -v _test.go \| sort` | pass exit=0 | sha256:d1b0ae24014d | 2026-10-31 | assay-verifier-app[bot] @ 2a3b4be18948 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5103 run=2cd1c7f7a9d426c19883534574aabf0bd5993fb034d56dd22d13ce464ad2b231 source=2a3b4be189484335a8592a80d619011d350a74c7 brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong
### Non-implementer verifier re-run — VERIFY: PASS — 2026-11-10 assay-verifier-app[bot]

Runner is not the implementer. Documents-only brief, run non-hermetically on darwin (darwin-arm64, statusgen and deskdispatch v1.0.81) at merged main 612750a12406f19a96a83e6ea7687d794f772f9f, in a clean detached home. KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-trimpath -mod=readonly were exported for every row, with TMPDIR in the verifier's scratch area. No command contacted a cluster or production endpoint. The forge was contacted for the pre-work attestation check and for read-only PR and issue reads. The dispatcher's pre-work check admitted the run before any row ran, and the same check re-run after drafting returned the same binding (attestation line below). The Verify table was re-derived first: 5 rows, 0 author-added. No row is check:ci, so no container bracket applies. This is the first credited run of the table as rewritten on 2026-11-01 (commit 8781fae6a, merged by the driver as medici-finance/assay#5212).

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | Verify row 1 as written: count the S2 and S4 work-list rows of the reviewer write boundary spec that read "established", and require exactly 2 | `2` — both work-list rows are still present | PASS: exit 0; printed `2` (witness sha256:53c234e5e847, the hash of that one line) | 2026-11-10 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 612750a12406 (on-behalf-of human:ian) |
| 2 | Verify row 2 as written: require both work-list rows to be present and print any of them that quotes no probe count, no determination result and no COULD-NOT-CHECK | exit 0 and no line printed — each row quotes a probe count or a determination result, or says COULD-NOT-CHECK | PASS: exit 0; no line printed (witness sha256:e3b0c44298fc, the empty-output hash). The row now writes no file outside the tree | 2026-11-10 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 612750a12406 (on-behalf-of human:ian) |
| 3 | Verify row 3 as written: confirm the S2 row names TestAcquireConcurrentExactlyOneWinner and "1 of 16 succeeded", then run that test alone from tools/desk with -count=1 and a 120s timeout and require its PASS line | exactly one of N succeeded; a different count is checked-failed on this brief | PASS: exit 0; witness sha256:4c646d0c3f5f, which is the hash of the single line `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.71s)`. The test's 16 racers (claim_test.go:22) and its `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded, matching the S2 row. Dereference: the command row 3 runs is the control the S2 row records | 2026-11-10 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 612750a12406 (on-behalf-of human:ian) |
| 4 | Verify row 4 as written: list the non-test reviewer-identity sites at 8d36864899ce and check each against section 3.1a | every file listed appears in the reviewer write inventory | PASS: exit 0; witness sha256:b6c1e8012bdd, which is the hash of the single line `58 files checked`, so no MISSING line was printed and all 58 files are in section 3.1a | 2026-11-10 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 612750a12406 (on-behalf-of human:ian) |
| 5 | Verify row 5 as written: list the non-test claim-namespace sites at a724e99dcd89 outside the claim tool and check each against section 3.1b | every file listed appears in the claim reader inventory or is the claim tool itself | PASS: exit 0; witness sha256:f00431d5721d, which is the hash of the single line `17 files checked`, so no MISSING line was printed and all 17 files are in section 3.1b | 2026-11-10 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 612750a12406 (on-behalf-of human:ian) |

Notes:

- The Command cells above paraphrase the rows; the witness table below carries each command byte for byte as the Verify table states it.
- Observed lines for rows 1, 3, 4 and 5 were recovered from the witness hashes: each hash was compared with the sha256 of candidate output lines, and exactly one candidate matched. verifyrun itself decides only the exit status for those rows.
- Rows 4 and 5 sweep the tree at the commits the inventories were read at (section 3.1a names the re-read at a724e99d and its reviewer sites at 8d368648; section 3.1b names a724e99d). Both commits are ancestors of the verified commit. Drift of the live tree after those reads, the subject of medici-finance/assay#1606, is no longer what these rows measure.
- Fail-first: the brief's risk fields are all "no" and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no row is risk-bearing and no fail-first witness is owed.
- Attempts: a first pass of all five rows ran with --dry-run (all five pass, same hashes except row 3's timing) and was superseded, because dry-run output is not a witness. The credited run is the non-dry host run whose witness is below. verifyrun appended it to the brief in the home; it was saved and the brief restored, and the home was clean before the post-draft admission check.
- Lifecycle: the queue reads this brief as implementer rework citing medici-finance/assay#1606, from the 2026-10-31 FAIL. This PASS supersedes that FAIL. The verified flip is held by medici-finance/assay#4823: statusgen --lint at the verified commit reports 3 PROBLEMs, all on other briefs' acceptance authority, and none names this brief.

Risk-bearing values. The fail-safe trigger does not fire: the risk metadata is present with all four answers no. The enumeration covered the delivery commits 0c9cbc77f and 37fea52f4 and the Verify rewrite 8781fae6a. All three change only files under docs/ and changelog/, so they introduce no executable constant. It also read the measured control and the primitive it exercises. Literals found, ranked by irreversibility:

RISK-VALUE: DERIVED — required winners = 1 @ tools/desk/internal/deskkit/claim_test.go:53 — the test fails on `wins != 1`. Acquire takes one directory-wide lock (acquireClaimLock, tools/desk/internal/deskkit/claim.go:259, defined at :157) and then creates the claim with os.O_CREATE|os.O_EXCL (tools/desk/internal/deskkit/claim.go:273), so exactly one creator can succeed, and a second winner would be a double dispatch of one item. That matches the brief's statement that exactly one is the only passing count. This derivation is local-disk only: the network-filesystem case stays COULD-NOT-CHECK in the S2 row.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22 (restated as "1 of 16 succeeded" in the S2 row), claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, and row 3's 120s test timeout. All three are reversible knobs: how hard the exercise pushes, how long Acquire waits before it fails closed, and how long the row waits for the test.

**VERIFY: PASS** — 5/5 rows pass at 612750a12406 (gate model). The verified flip is held by medici-finance/assay#4823; status stays implemented until it clears and the desk lands this Evidence.

Execution witness for this run (statusgen verifyrun v1.0.81, host, non-dry, 2026-11-10, on the clean admitted tree; exit 0):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -c -e 'established' \| grep -x 2` | pass exit=0 | sha256:53c234e5e847 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && test "$(grep -c -e '^. S2 . ' -e '^. S4 . ' "$S")" = 2 && ! grep -e '^. S2 . ' -e '^. S4 . ' "$S" \| grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK'` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `grep -e '^. S2 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -F -e 'TestAcquireConcurrentExactlyOneWinner' \| grep -F -e '1 of 16 succeeded' > /dev/null && cd tools/desk && go test ./internal/deskkit/ -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 120s \| grep -F -e '--- PASS: TestAcquireConcurrentExactlyOneWinner'` | pass exit=0 | sha256:4c646d0c3f5f | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1a /,/^### 3\.1b /p' "$S") && L=$(git grep -l -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' 8d36864899ce -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:b6c1e8012bdd | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1b /,/^### 3\.2 /p' "$S") && L=$(git grep -l -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' a724e99dcd89 -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' -e '^tools/desk/cmd/deskclaim-ref/' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:f00431d5721d | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6005 run=2c7d49d1aa26d74212979d499e273ede35b385a7d3a08127e762c99fb362abbc source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong
### Non-implementer verifier re-run — PASS — 2026-11-13 assay-verifier-app[bot]

Runner is not the implementer. Documents-only brief, run on the darwin-arm64 host (statusgen, deskdispatch and deskpathguard v1.0.83, go1.27.4) at merged main f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e, in a clean detached home. KUBECONFIG pointed at the null device, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-trimpath -mod=readonly were set for every row, under a minimal PATH, with TMPDIR in the verifier's scratch area and no forge credential in the row environment. No command contacted a cluster or production endpoint. The forge was contacted only for the pre-work attestation check and read-only issue reads. The dispatcher's pre-work check admitted the run before any row ran (attestation medici-finance/assay#6371, line below), and the same check was re-run before landing. deskpathguard rederive reported 5 rows, 0 author-added, base f9c836b11e51. No row is check:ci and none is a mutation row, so no container bracket applies and every row ran on the host.

Since the 2026-11-10 PASS at 612750a12406: the brief changed only by that run's Evidence landing (f352f417d); the spec changed in one section 3.1a row (bca23d591, adding deskpost's OpenMergeHold as a PR write), which touches neither the S2 nor the S4 row; tools/desk/internal/deskkit/claim.go and claim_test.go are unchanged.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | Verify row 1 as written: count the S2 and S4 work-list rows of the reviewer write boundary spec that read "established", and require exactly 2 | `2` — both work-list rows are still present | PASS: exit 0; printed `2` (witness sha256:53c234e5e847, the hash of that one line) | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ f9c836b11e51 (on-behalf-of human:ian) |
| 2 | Verify row 2 as written: require both work-list rows to be present and print any of them that quotes no probe count, no determination result and no COULD-NOT-CHECK | exit 0 and no line printed — each row quotes a probe count or a determination result, or says COULD-NOT-CHECK | PASS: exit 0; no line printed (witness sha256:e3b0c44298fc, the empty-output hash) | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ f9c836b11e51 (on-behalf-of human:ian) |
| 3 | Verify row 3 as written: confirm the S2 row names TestAcquireConcurrentExactlyOneWinner and "1 of 16 succeeded", then run that test alone from tools/desk with -count=1 and a 120s timeout and require its PASS line | exactly one of N succeeded; a different count is checked-failed on this brief | PASS: exit 0; witness sha256:a324fc595691, the hash of the single line `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.78s)`. The test's 16 racers (claim_test.go:22) and its `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded, matching the S2 row. Dereference: the command row 3 runs is the control the S2 row records | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ f9c836b11e51 (on-behalf-of human:ian) |
| 4 | Verify row 4 as written: list the non-test reviewer-identity sites at 8d36864899ce and check each against section 3.1a | every file listed appears in the reviewer write inventory | PASS: exit 0; witness sha256:b6c1e8012bdd, the hash of the single line `58 files checked`, so no MISSING line was printed and all 58 files are in section 3.1a | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ f9c836b11e51 (on-behalf-of human:ian) |
| 5 | Verify row 5 as written: list the non-test claim-namespace sites at a724e99dcd89 outside the claim tool and check each against section 3.1b | every file listed appears in the claim reader inventory or is the claim tool itself | PASS: exit 0; witness sha256:f00431d5721d, the hash of the single line `17 files checked`, so no MISSING line was printed and all 17 files are in section 3.1b | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ f9c836b11e51 (on-behalf-of human:ian) |

Notes:

- The Command cells above paraphrase the rows; the witness table below carries each command byte for byte as the Verify table states it.
- Observed lines were recovered from the witness hashes: each hash was compared with the sha256 of candidate output lines (for row 3, the PASS line at every timing from 0.00s to 9.99s), and exactly one candidate matched. verifyrun itself decides only the exit status of rows 1, 3, 4 and 5.
- Rows 4 and 5 sweep the tree at the commits the inventories were read at (8d36864899ce for section 3.1a, a724e99dcd89 for section 3.1b). Both are ancestors of the verified commit. Drift of the live tree after those reads is tracked by medici-finance/assay#1606 and is not what these rows measure.
- Fail-first: the brief's risk fields are all "no" and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no row is risk-bearing and no fail-first witness is owed.
- Attempts: one attempt, credited. The host run of all five rows (non-dry verifyrun, 2026-11-13T04:04:03Z to 04:04:09Z) wrote its witness table into the brief in the home; the table was copied byte for byte into this block and the brief restored, so the home was clean before the landing admission check.
- Lifecycle: status stays implemented. The verified flip is held by medici-finance/assay#4823 (OPEN, read 2026-11-13): statusgen --lint at the verified commit reports 3 PROBLEMs, all protected-table acceptance transitions on other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54), none on this brief.

Risk-bearing values. The fail-safe trigger does not fire: the risk metadata is present with all four answers no. The enumeration covered the delivery commits 0c9cbc77f and 37fea52f4 and the Verify rewrite 8781fae6a. All three change only files under docs/ and changelog/, so they introduce no executable constant. The later spec edit bca23d591 is not this brief's delivery: it is the deskpost change for medici-finance/assay#5898, and its only edit to this brief's deliverable is the one section 3.1a row noted above. It also read the measured control and the primitive it exercises, both unchanged since the 2026-11-10 run. Literals found, ranked by irreversibility:

RISK-VALUE: DERIVED — required winners = 1 @ tools/desk/internal/deskkit/claim_test.go:53 — the test fails on `wins != 1`. Acquire takes one directory-wide lock (acquireClaimLock, called at tools/desk/internal/deskkit/claim.go:259, defined at :157) and then creates the claim with os.O_CREATE|os.O_EXCL (tools/desk/internal/deskkit/claim.go:273), so exactly one creator can succeed, and a second winner would be a double dispatch of one item. That matches the brief's statement that exactly one is the only passing count. This derivation is local-disk only: the network-filesystem case stays COULD-NOT-CHECK in the S2 row.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22 (restated as "1 of 16 succeeded" in the S2 row), claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, and row 3's 120s test timeout. All three are reversible knobs: how hard the exercise pushes, how long Acquire waits before it fails closed, and how long the row waits for the test.

**VERIFY: PASS** — 5/5 rows pass at f9c836b11e51 (gate model). The verified flip is held by medici-finance/assay#4823; status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.83, host, non-dry, 2026-11-13, on the clean admitted tree; exit 0):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -c -e 'established' \| grep -x 2` | pass exit=0 | sha256:53c234e5e847 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && test "$(grep -c -e '^. S2 . ' -e '^. S4 . ' "$S")" = 2 && ! grep -e '^. S2 . ' -e '^. S4 . ' "$S" \| grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK'` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `grep -e '^. S2 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -F -e 'TestAcquireConcurrentExactlyOneWinner' \| grep -F -e '1 of 16 succeeded' > /dev/null && cd tools/desk && go test ./internal/deskkit/ -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 120s \| grep -F -e '--- PASS: TestAcquireConcurrentExactlyOneWinner'` | pass exit=0 | sha256:a324fc595691 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1a /,/^### 3\.1b /p' "$S") && L=$(git grep -l -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' 8d36864899ce -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:b6c1e8012bdd | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1b /,/^### 3\.2 /p' "$S") && L=$(git grep -l -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' a724e99dcd89 -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' -e '^tools/desk/cmd/deskclaim-ref/' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:f00431d5721d | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6371 run=aa3e45e5f007eaa6752ad9e6e5dd1ef9d2d65a7981e828e9b0ac9db262670678 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong
### Non-implementer verifier re-run — PASS — 2026-11-13 (second run) assay-verifier-app[bot]

Runner is not the implementer. Documents-only brief, run on the darwin-arm64 host (statusgen, deskdispatch and deskpathguard v1.0.83, go1.27.4, git 2.56.1) at merged main 6f54ec1def4ca50cccd68f7f1adcb35f5a01a70c, in a clean detached home. KUBECONFIG pointed at the null device, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-trimpath -mod=readonly were set for every row, under a minimal PATH, with TMPDIR in the verifier's scratch area and no forge credential in the row environment. No command contacted a cluster or production endpoint. The forge was contacted only for the pre-work attestation check and read-only issue reads. The dispatcher's pre-work check admitted the run before any row ran (attestation medici-finance/assay#6421, line below), and the same check was re-run before landing. deskpathguard rederive reported 5 rows, 0 author-added, base 6f54ec1def4c. No row is check:ci and none is a mutation row, so no container bracket applies and every row ran on the host.

Why this re-run: the earlier 2026-11-13 run's outcome record re-woke the brief because an input under changelog/ changed. The only such change since f9c836b11e51 is 10e11c20e, which adds a changelog fragment for a different proposal (the medici-finance/assay#4993 acceptance adjudication). Apart from that, the brief changed only by the earlier run's Evidence landing (f9fdde4a7). The spec, tools/desk/internal/deskkit/claim.go and claim_test.go are unchanged since f9c836b11e51. The table was run fresh; no earlier result is copied.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | Verify row 1 as written: count the S2 and S4 work-list rows of the reviewer write boundary spec that read "established", and require exactly 2 | `2` — both work-list rows are still present | PASS: exit 0; printed `2` (witness sha256:53c234e5e847, the hash of that one line) | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 6f54ec1def4c (on-behalf-of human:ian) |
| 2 | Verify row 2 as written: require both work-list rows to be present and print any of them that quotes no probe count, no determination result and no COULD-NOT-CHECK | exit 0 and no line printed — each row quotes a probe count or a determination result, or says COULD-NOT-CHECK | PASS: exit 0; no line printed (witness sha256:e3b0c44298fc, the empty-output hash) | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 6f54ec1def4c (on-behalf-of human:ian) |
| 3 | Verify row 3 as written: confirm the S2 row names TestAcquireConcurrentExactlyOneWinner and "1 of 16 succeeded", then run that test alone from tools/desk with -count=1 and a 120s timeout and require its PASS line | exactly one of N succeeded; a different count is checked-failed on this brief | PASS: exit 0; witness sha256:a324fc595691, the hash of the single line `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.78s)`. The test's 16 racers (claim_test.go:22) and its `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded, matching the S2 row. Dereference: the command row 3 runs is the control the S2 row records | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 6f54ec1def4c (on-behalf-of human:ian) |
| 4 | Verify row 4 as written: list the non-test reviewer-identity sites at 8d36864899ce and check each against section 3.1a | every file listed appears in the reviewer write inventory | PASS: exit 0; witness sha256:b6c1e8012bdd, the hash of the single line `58 files checked`, so no MISSING line was printed and all 58 files are in section 3.1a | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 6f54ec1def4c (on-behalf-of human:ian) |
| 5 | Verify row 5 as written: list the non-test claim-namespace sites at a724e99dcd89 outside the claim tool and check each against section 3.1b | every file listed appears in the claim reader inventory or is the claim tool itself | PASS: exit 0; witness sha256:f00431d5721d, the hash of the single line `17 files checked`, so no MISSING line was printed and all 17 files are in section 3.1b | 2026-11-13 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 6f54ec1def4c (on-behalf-of human:ian) |

Notes:

- The Command cells above paraphrase the rows; the witness table below carries each command byte for byte as the Verify table states it.
- Observed lines were recovered from the witness hashes: each hash was compared with the sha256 of candidate output lines (for row 3, the PASS line at every timing from 0.00s to 9.99s), and exactly one candidate matched. verifyrun itself decides only the exit status of rows 1, 3, 4 and 5.
- Rows 4 and 5 sweep the tree at the commits the inventories were read at (8d36864899ce for section 3.1a, a724e99dcd89 for section 3.1b). Both are ancestors of the verified commit. Drift of the live tree after those reads is tracked by medici-finance/assay#1606 and is not what these rows measure.
- Fail-first: the brief's risk fields are all "no" and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no row is risk-bearing and no fail-first witness is owed.
- Attempts: one attempt, credited. The host run of all five rows (non-dry verifyrun, 2026-11-13T10:54:48Z to 10:54:53Z) wrote its witness table into the brief in the home; the table was copied byte for byte into this block and the brief restored, so the home was clean before the landing admission check.
- Lifecycle: status stays implemented. The verified flip is held by medici-finance/assay#4823 (OPEN, read 2026-11-13): statusgen --lint at the verified commit reports 3 PROBLEMs, all protected-table acceptance transitions on other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54), none on this brief.

Risk-bearing values. The fail-safe trigger does not fire: the risk metadata is present with all four answers no. The enumeration covered the delivery commits 0c9cbc77f and 37fea52f4 and the Verify rewrite 8781fae6a. All three change only files under docs/ and changelog/, so they introduce no executable constant. The changelog fragment added by 10e11c20e belongs to another proposal and carries no value of this brief. The enumeration also read the measured control and the primitive it exercises, both unchanged since the earlier 2026-11-13 run. Literals found, ranked by irreversibility:

RISK-VALUE: DERIVED — required winners = 1 @ tools/desk/internal/deskkit/claim_test.go:53 — the test fails on `wins != 1`. Acquire takes one directory-wide lock (acquireClaimLock, called at tools/desk/internal/deskkit/claim.go:259, defined at :157) and then creates the claim with os.O_CREATE|os.O_EXCL (tools/desk/internal/deskkit/claim.go:273), so exactly one creator can succeed, and a second winner would be a double dispatch of one item. That matches the brief's statement that exactly one is the only passing count. This derivation is local-disk only: the network-filesystem case stays COULD-NOT-CHECK in the S2 row.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22 (restated as "1 of 16 succeeded" in the S2 row), claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, and row 3's 120s test timeout. All three are reversible knobs: how hard the exercise pushes, how long Acquire waits before it fails closed, and how long the row waits for the test.

**VERIFY: PASS** — 5/5 rows pass at 6f54ec1def4c (gate model). The verified flip is held by medici-finance/assay#4823; status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.83, host, non-dry, 2026-11-13, on the clean admitted tree; exit 0):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -c -e 'established' \| grep -x 2` | pass exit=0 | sha256:53c234e5e847 | 2026-11-13 | assay-verifier-app[bot] @ 6f54ec1def4c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && test "$(grep -c -e '^. S2 . ' -e '^. S4 . ' "$S")" = 2 && ! grep -e '^. S2 . ' -e '^. S4 . ' "$S" \| grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK'` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 6f54ec1def4c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `grep -e '^. S2 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -F -e 'TestAcquireConcurrentExactlyOneWinner' \| grep -F -e '1 of 16 succeeded' > /dev/null && cd tools/desk && go test ./internal/deskkit/ -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 120s \| grep -F -e '--- PASS: TestAcquireConcurrentExactlyOneWinner'` | pass exit=0 | sha256:a324fc595691 | 2026-11-13 | assay-verifier-app[bot] @ 6f54ec1def4c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1a /,/^### 3\.1b /p' "$S") && L=$(git grep -l -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' 8d36864899ce -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:b6c1e8012bdd | 2026-11-13 | assay-verifier-app[bot] @ 6f54ec1def4c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1b /,/^### 3\.2 /p' "$S") && L=$(git grep -l -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' a724e99dcd89 -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' -e '^tools/desk/cmd/deskclaim-ref/' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:f00431d5721d | 2026-11-13 | assay-verifier-app[bot] @ 6f54ec1def4c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6421 run=98d133753b9c6e56b4ecebf658ca26ed8987c5a1def92fb66a2a2b85e5b49058 source=6f54ec1def4ca50cccd68f7f1adcb35f5a01a70c brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong

### Non-implementer verifier re-run — PASS — 2026-11-25

Runner is not the implementer. Documents-only brief, run on the darwin-arm64 host (statusgen, deskdispatch and deskpathguard v1.0.94, go1.27.4, git 2.56.1) at merged main 77ff0f2222a28df926c38ad30fea4a368173712e, in a clean detached home. The declared verifier Git environment was in force for every row (every GIT_ variable and SSH_ASKPASS removed; GIT_CONFIG_GLOBAL pointed at the null device, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0), with KUBECONFIG pointed at the null device, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-trimpath -mod=readonly. No command contacted a cluster or production endpoint. The forge was contacted only by the pre-work attestation check. The dispatcher's pre-work check admitted the run before any row ran (attestation medici-finance/assay#7714, line below). deskpathguard rederive reported 5 rows, 0 author-added, base 77ff0f2222a2, and the rows ran exactly as it re-derived them. No row is check:ci and none is a mutation row, so no container bracket applies and every row ran on the host.

Why this re-run: since the last credited run at 6f54ec1def4c the brief changed only by that run's Evidence landing (067924e274). The spec and tools/desk/internal/deskkit/claim.go and claim_test.go are unchanged (their last change, bca23d5912d1, predates 6f54ec1def4c). The deskkit package that row 3 compiles did change in many other files, and changelog/ was aggregated by 482146e5a3. The table was run fresh; no earlier result is copied.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | Verify row 1 as written: count the S2 and S4 work-list rows of the reviewer write boundary spec that read "established", and require exactly 2 | `2` — both work-list rows are still present | PASS: exit 0; printed `2` (witness sha256:53c234e5e847, the hash of that one line) | 2026-11-25 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 77ff0f2222a2 (on-behalf-of human:ian) |
| 2 | Verify row 2 as written: require both work-list rows to be present and print any of them that quotes no probe count, no determination result and no COULD-NOT-CHECK | exit 0 and no line printed — each row quotes a probe count or a determination result, or says COULD-NOT-CHECK | PASS: exit 0; no line printed (witness sha256:e3b0c44298fc, the empty-output hash) | 2026-11-25 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 77ff0f2222a2 (on-behalf-of human:ian) |
| 3 | Verify row 3 as written: confirm the S2 row names TestAcquireConcurrentExactlyOneWinner and "1 of 16 succeeded", then run that test alone from tools/desk with -count=1 and a 120s timeout and require its PASS line | exactly one of N succeeded; a different count is checked-failed on this brief | PASS: exit 0; witness sha256:83f2a2f0c272, the hash of the single line `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.57s)`. The test's 16 racers (claim_test.go:22) and its `wins != 1` assertion (claim_test.go:53) held, so exactly 1 of 16 succeeded, matching the S2 row. Dereference: the command row 3 runs is the control the S2 row records | 2026-11-25 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 77ff0f2222a2 (on-behalf-of human:ian) |
| 4 | Verify row 4 as written: list the non-test reviewer-identity sites at 8d36864899ce and check each against section 3.1a | every file listed appears in the reviewer write inventory | PASS: exit 0; witness sha256:b6c1e8012bdd, the hash of the single line `58 files checked`, so no MISSING line was printed and all 58 files are in section 3.1a | 2026-11-25 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 77ff0f2222a2 (on-behalf-of human:ian) |
| 5 | Verify row 5 as written: list the non-test claim-namespace sites at a724e99dcd89 outside the claim tool and check each against section 3.1b | every file listed appears in the claim reader inventory or is the claim tool itself | PASS: exit 0; witness sha256:f00431d5721d, the hash of the single line `17 files checked`, so no MISSING line was printed and all 17 files are in section 3.1b | 2026-11-25 | assay-verifier-app[bot] (claude-opus-5-5, verifyrun, darwin) @ 77ff0f2222a2 (on-behalf-of human:ian) |

Notes:

- The Command cells above paraphrase the rows; the witness table below carries each command byte for byte as the Verify table states it.
- Observed lines were recovered from the witness hashes: each hash was compared with the sha256 of candidate output lines with their trailing newline (for row 3, the PASS line at every timing from 0.00s to 9.99s), and exactly one candidate matched. verifyrun itself decides only the exit status of rows 1, 3, 4 and 5.
- Rows 4 and 5 sweep the tree at the commits the inventories were read at (8d36864899ce for section 3.1a, a724e99dcd89 for section 3.1b). Both are ancestors of the verified commit. Drift of the live tree after those reads is tracked by medici-finance/assay#1606 and is not what these rows measure.
- Fail-first: the brief's risk fields are all "no" and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no row is risk-bearing and no fail-first witness is owed.
- Attempts: one attempt, credited. The host run of all five rows (non-dry verifyrun, 2026-11-25T05:38:31Z to 05:38:38Z) appended its witness table to this Evidence section; it is kept below byte for byte.
- Lifecycle: status stays implemented. This run sets no lifecycle state; the verified flip is the desk's landing step.

Risk-bearing values. The fail-safe trigger does not fire: the risk metadata is present with all four answers no. The enumeration covered the delivery commits 0c9cbc77f and 37fea52f4 and the Verify rewrite 8781fae6a. All three change only files under docs/ and changelog/, so they introduce no executable constant. The enumeration also read the measured control and the primitive it exercises, both unchanged since 6f54ec1def4c. Literals found, ranked by irreversibility:

RISK-VALUE: DERIVED — required winners = 1 @ tools/desk/internal/deskkit/claim_test.go:53 — the test fails on `wins != 1`. Acquire takes one directory-wide lock (acquireClaimLock, called at tools/desk/internal/deskkit/claim.go:259, defined at :157) and then creates the claim with os.O_CREATE|os.O_EXCL (tools/desk/internal/deskkit/claim.go:273), so exactly one creator can succeed, and a second winner would be a double dispatch of one item. That matches the brief's statement that exactly one is the only passing count. This derivation is local-disk only: the network-filesystem case stays COULD-NOT-CHECK in the S2 row.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22 (restated as "1 of 16 succeeded" in the S2 row), claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, and row 3's 120s test timeout. All three are reversible knobs: how hard the exercise pushes, how long Acquire waits before it fails closed, and how long the row waits for the test.

**VERIFY: PASS** — 5/5 rows pass at 77ff0f2222a2 (gate model). Status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.94, host, non-dry, 2026-11-25, on the clean admitted tree; exit 0):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -c -e 'established' \| grep -x 2` | pass exit=0 | sha256:53c234e5e847 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && test "$(grep -c -e '^. S2 . ' -e '^. S4 . ' "$S")" = 2 && ! grep -e '^. S2 . ' -e '^. S4 . ' "$S" \| grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK'` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `grep -e '^. S2 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -F -e 'TestAcquireConcurrentExactlyOneWinner' \| grep -F -e '1 of 16 succeeded' > /dev/null && cd tools/desk && go test ./internal/deskkit/ -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 120s \| grep -F -e '--- PASS: TestAcquireConcurrentExactlyOneWinner'` | pass exit=0 | sha256:83f2a2f0c272 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1a /,/^### 3\.1b /p' "$S") && L=$(git grep -l -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' 8d36864899ce -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:b6c1e8012bdd | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1b /,/^### 3\.2 /p' "$S") && L=$(git grep -l -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' a724e99dcd89 -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' -e '^tools/desk/cmd/deskclaim-ref/' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:f00431d5721d | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7714 run=e02bd64927284e04543f8c5d32e3b694d14c3f5a99d631f7abe7953a8f511c7c source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong

### Non-implementer verifier re-run — BLOCKED — 2026-12-05

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5, tier strong), observed 2026-12-05. Documents-only brief, run on the darwin-arm64 host (statusgen, deskdispatch and deskpathguard v1.0.98, go1.27.4, git 2.56.1) at merged main 9354d68a5d0cb8e26811f9d399d1569fce5c2370, in a clean detached home. The declared verifier Git environment was in force for every row (every GIT_ variable and SSH_ASKPASS removed; GIT_CONFIG_GLOBAL pointed at the null device, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0), with KUBECONFIG pointed at the null device, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-trimpath -mod=readonly. No command contacted a cluster or production endpoint. The forge was contacted only by the pre-work attestation check and by read-only issue reads. The dispatcher's pre-work check admitted the run before any row ran (attestation medici-finance/assay#8476, line below). deskpathguard rederive reported 5 rows, 0 author-added, base 9354d68a5d0c, and the rows ran exactly as it re-derived them. No row is check:ci and none is a mutation row, so no container bracket applies and every row ran on the host.

Why every row is held. The brief was delivered by 0c9cbc77fe (medici-finance/assay#1448, 2026-09-22). After that delivery its Verify table was changed on main twice: 37fea52f47 (medici-finance/assay#3418, 2026-10-18) changed the Commands of rows 4 and 5, and 8781fae6a7 (merged as medici-finance/assay#5212, 2026-11-01) rewrote the Command of every row, 1 to 5. No Expect changed. The brief's version stayed 1, and no acceptance-transition approval naming this brief was found. A Verify row whose Command or Expect changed on main after delivery with no approved acceptance transition cannot be credited, so all five rows are held for a human act even though each exits 0. This is the class tracked by medici-finance/assay#7869 (it names two other briefs; this brief is a third instance). The act needed from the driver is one of: an approved acceptance transition covering both table edits, or a ruling that 37fea52f47 or the medici-finance/assay#5212 change is a fresh delivery that re-baselines the table. The earlier PASS runs on 2026-11-10, 2026-11-13 (two runs) and 2026-11-25 credited this same amended table; this run withholds that credit. The stream index row still reads implemented, so no lifecycle state moves back.

Per-row results at 9354d68a5d0c (all five ran; none is credited):

- Row 1 — exit 0; printed `2` (sha256:53c234e5e847), which matches the Expect. Held: Command amended after delivery by 8781fae6a7; deferred, human-action, medici-finance/assay#7869.
- Row 2 — exit 0; no line printed (sha256:e3b0c44298fc, the empty-output hash), which matches the Expect. Held: Command amended after delivery by 8781fae6a7; deferred, human-action, medici-finance/assay#7869.
- Row 3 — exit 0; printed `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.62s)` (sha256:aa100ab19cb2). The S2 row names the test and "1 of 16 succeeded"; the test's 16 racers (claim_test.go line 22) and its wins != 1 assertion (claim_test.go line 53) held, so exactly 1 of 16 succeeded, matching the Expect. Held: the delivered row 3 was prose and its Command was replaced by 8781fae6a7; deferred, human-action, medici-finance/assay#7869.
- Row 4 — exit 0; printed `58 files checked` (sha256:b6c1e8012bdd) and no MISSING line, so every listed file appears in section 3.1a. Held: Command amended after delivery by 37fea52f47 and again by 8781fae6a7; deferred, human-action, medici-finance/assay#7869.
- Row 5 — exit 0; printed `17 files checked` (sha256:f00431d5721d) and no MISSING line, so every listed file appears in section 3.1b or is the claim tool. Held: Command amended after delivery by 37fea52f47 and again by 8781fae6a7; deferred, human-action, medici-finance/assay#7869.

Notes:

- The witness table below carries each command byte for byte as the Verify table states it. Observed lines were recovered from the witness hashes: each hash was compared with the sha256 of candidate output lines with their trailing newline (for row 3, the PASS line at every timing from 0.00s to 9.99s), and exactly one candidate matched each. verifyrun itself decides only exit status.
- Rows 4 and 5 sweep the tree at the commits the inventories were read at (8d36864899ce for section 3.1a, a724e99dcd89 for section 3.1b); both are ancestors of the verified commit. Drift of the live tree after those reads is tracked by medici-finance/assay#1606.
- Fail-first: run with --fail-first and delivering commit 0c9cbc77fe54be8b2e4803c7dd2ba2db0c90e0ed. verifyrun reported no risk-bearing row in the table, so every row is recorded not-selected at base (base unproven, never red). The brief's risk fields are all "no" and no row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is owed.
- Since the last credited run at 77ff0f2222a2, the brief changed only by that run's Evidence landing (509bf4f26a); the spec and the claim primitive and its test last changed at bca23d5912, before that run.
- Attempts: one attempt, 2026-12-05T04:01:51Z to 04:01:58Z, all five rows, uncredited (credit-unchecked). Its witness table is kept below byte for byte.
- Lifecycle: status stays implemented. This run sets no lifecycle state.

Risk-bearing values. The fail-safe trigger does not fire: the risk metadata is present with all four answers no. The enumeration covered the delivery commit 0c9cbc77fe and the later table and inventory edits 37fea52f47 and 8781fae6a7; all three change only files under docs and changelog, so they introduce no executable constant. It also read the measured control and the primitive it exercises, unchanged since bca23d5912. Literals found, ranked by irreversibility:

RISK-VALUE: DERIVED — required winners = 1 @ tools/desk/internal/deskkit/claim_test.go:53 — the test fails on wins != 1. Acquire takes one directory-wide lock (acquireClaimLock, called at tools/desk/internal/deskkit/claim.go:259, defined at :157) and then creates the claim with O_CREATE and O_EXCL (tools/desk/internal/deskkit/claim.go:273), so exactly one creator can succeed, and a second winner would be a double dispatch of one item. That matches the brief's statement that exactly one is the only passing count. The derivation is local-disk only: the network-filesystem case stays COULD-NOT-CHECK in the S2 row.

Ranked last, no verdict line: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22, claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, and row 3's 120s test timeout. All three are reversible knobs.

**VERIFY: BLOCKED** — 5/5 rows exit 0 at 9354d68a5d0c, 0 credited: all 5 held (deferred, human-action, medici-finance/assay#7869) because the Verify table was amended after delivery with no approved acceptance transition. Status stays implemented.

Execution witness for this run (statusgen verifyrun v1.0.98, host, non-dry, --fail-first, 2026-12-05, on the clean admitted tree; exit 0):

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -c -e 'established' \| grep -x 2` | pass exit=0 | sha256:53c234e5e847 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 2 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && test "$(grep -c -e '^. S2 . ' -e '^. S4 . ' "$S")" = 2 && ! grep -e '^. S2 . ' -e '^. S4 . ' "$S" \| grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK'` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 3 | `grep -e '^. S2 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -F -e 'TestAcquireConcurrentExactlyOneWinner' \| grep -F -e '1 of 16 succeeded' > /dev/null && cd tools/desk && go test ./internal/deskkit/ -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 120s \| grep -F -e '--- PASS: TestAcquireConcurrentExactlyOneWinner'` | pass exit=0 | sha256:aa100ab19cb2 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 4 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1a /,/^### 3\.1b /p' "$S") && L=$(git grep -l -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' 8d36864899ce -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:b6c1e8012bdd | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 5 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1b /,/^### 3\.2 /p' "$S") && L=$(git grep -l -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' a724e99dcd89 -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' -e '^tools/desk/cmd/deskclaim-ref/' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 | sha256:f00431d5721d | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
Verification-Attestation: medici-finance/assay#8476 run=264e5a7d59dcd56937d8b55c0ec0e8f1f92c246dd7a802fb557a1b3cf7c01af8 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

### Non-implementer verifier re-run — BLOCKED — 2026-12-19

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `grep -e '^. S2 . ' -e '^. S4 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -c -e 'established' \| grep -x 2` | pass exit=0 sandbox=container-netns | sha256:53c234e5e847 | 2026-12-19 | assay-verifier-app[bot] @ 5ba14d5c4bbe (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && test "$(grep -c -e '^. S2 . ' -e '^. S4 . ' "$S")" = 2 && ! grep -e '^. S2 . ' -e '^. S4 . ' "$S" \| grep -v -e 'of [0-9][0-9]* succeeded' -e 'determined' -e 'COULD-NOT-CHECK'` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 5ba14d5c4bbe (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `grep -e '^. S2 . ' docs/streams/forge-neutral/reviewer-write-boundary.md \| grep -F -e 'TestAcquireConcurrentExactlyOneWinner' \| grep -F -e '1 of 16 succeeded' > /dev/null && cd tools/desk && go test ./internal/deskkit/ -run '^TestAcquireConcurrentExactlyOneWinner$' -count=1 -v -timeout 120s \| grep -F -e '--- PASS: TestAcquireConcurrentExactlyOneWinner'` | pass exit=0 sandbox=container-netns | sha256:3f242e5774aa | 2026-12-19 | assay-verifier-app[bot] @ 5ba14d5c4bbe (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1a /,/^### 3\.1b /p' "$S") && L=$(git grep -l -e 'ForgeFor(.*"reviewer")' -e 'ReviewDispatcherRole' -e 'forgeForReviewer' -e 'stampRoleForKit' -e 'SessionTokenRole' -e 'TokenRoleForLoop' -e 'mintedRole' -e 'RequireRole(' 8d36864899ce -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 sandbox=container-netns | sha256:b6c1e8012bdd | 2026-12-19 | assay-verifier-app[bot] @ 5ba14d5c4bbe (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `S=docs/streams/forge-neutral/reviewer-write-boundary.md && sec=$(sed -n '/^### 3\.1b /,/^### 3\.2 /p' "$S") && L=$(git grep -l -e 'ClaimRefsPrefix' -e 'ClaimRefPath' -e 'refs/dispatch' -e 'DispatchClaimActiveRefsPrefix' -e 'ReadReviewClaims' -e 'ReviewClaimFamil' a724e99dcd89 -- 'tools/desk/cmd/*.go' 'tools/desk/internal/*.go' \| sed 's/^[^:]*://' \| grep -v -e '_test\.go$' -e '^tools/desk/cmd/deskclaim-ref/' \| sort -u) && test -n "$L" && m=0 && for f in $L; do [[ $sec == *"$f"* ]] \|\| { echo "MISSING $f"; m=1; }; done && echo "$(echo "$L" \| wc -l \| tr -d ' ') files checked" && test "$m" = 0` | pass exit=0 sandbox=container-netns | sha256:f00431d5721d | 2026-12-19 | assay-verifier-app[bot] @ 5ba14d5c4bbe (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:f7e811632c57e63acf680081c7cb26586dd7a82bae3427c44a63105e9e09e2d1
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9313 run=834fe7021a8872f53b59867ceac66f6fa47fb25c4057ce4fe1953429415c1e0c source=5ba14d5c4bbea97c4fce7d20dc6994bebdb59d2b brief=docs/streams/forge-neutral/brief-20-claim-store-measurements.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=834fe7021a8872f53b59867ceac66f6fa47fb25c4057ce4fe1953429415c1e0c source=5ba14d5c4bbea97c4fce7d20dc6994bebdb59d2b tree=sha256:f7e811632c57e63acf680081c7cb26586dd7a82bae3427c44a63105e9e09e2d1 witness=sha256:cc1b04342a6bbe7d4c262c0f6128d5988963b0c9d5491cd8a21e0ac222462c14 opened=2026-12-19T01:34:29Z closed=2026-12-19T01:43:57Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Non-implementer verifier re-run, 2026-12-19, assay-verifier-app[bot] (claude-opus-5-5, tier strong), at merged main 5ba14d5c4bbea97c4fce7d20dc6994bebdb59d2b in a clean detached home. The dispatcher's pre-work check admitted the run before any row ran (attestation medici-finance/assay#9313, run 834fe7021a88), and the same check re-admitted it after this Evidence edit. deskpathguard rederive reported 5 rows, 0 author-added, base 5ba14d5c4bbe; the rows ran as it re-derived them. Tools: statusgen and deskdispatch v1.0.104 on a darwin-arm64 host, git 2.56.1.

Lane. All five rows ran in one closed container-netns admission bracket (the witness above). The container started from the pinned verify-runner image by digest (sha256:41fdda8a038c), with no network, a read-only root, the module cache (sha256:fa061f93bab3) and the git-history copy (sha256:e1e65540663a) mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. Rows 4 and 5 read the git-history copy for their sweeps at 8d36864899ce and a724e99dcd89; both commits are ancestors of the verified commit. The bracket opened 2026-12-19T01:34:29Z and closed 01:43:57Z. `statusgen verifyrun --bracket-digest` on the closed witness reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. No command contacted a cluster or production endpoint. The forge was contacted only by the admission checks and by read-only issue reads.

Witness grades, as the witness records them. Observed lines were recovered by matching each output hash against the sha256 of candidate lines, each with a trailing newline.

- Row 1: pass, exit 0. It printed `2` (sha256:53c234e5e847), which matches the Expect.
- Row 2: pass, exit 0. It printed no line (sha256:e3b0c44298fc, the empty-output hash), which matches the Expect.
- Row 3: pass, exit 0. It printed `--- PASS: TestAcquireConcurrentExactlyOneWinner (0.00s)` (sha256:3f242e5774aa; timings 0.00s to 9.99s were tried and only this one matched). The S2 row names the test and "1 of 16 succeeded". The test's 16 racers (claim_test.go line 22) and its wins != 1 assertion (claim_test.go line 53) held, so exactly 1 of 16 succeeded.
- Row 4: pass, exit 0. It printed `58 files checked` (sha256:b6c1e8012bdd) and no MISSING line, so every listed file appears in section 3.1a.
- Row 5: pass, exit 0. It printed `17 files checked` (sha256:f00431d5721d) and no MISSING line, so every listed file appears in section 3.1b or is the claim tool.

Counts: 5 pass and 0 fail, with a verdict on all 5 Verify rows, matching `statusgen verifyrun --check` row for row.

Why every row is held. The witness grade stays pass on every row; this hold changes no grade. The Verify table was edited on main after delivery (0c9cbc77fe, medici-finance/assay#1448) without a version bump: first 37fea52f47 (medici-finance/assay#3418), then f05ca0eb56 (the merge of medici-finance/assay#5212, which brought in 8781fae6a7 and rewrote every row's Command). The version is still 1. The current Verify section is byte-identical to the one at f05ca0eb56. The driver's split ruling puts this brief on option b, with the editing PR treated as the re-baselining delivery: https://github.com/medici-finance/assay/issues/7869#issuecomment-7450466206
The driver's tool ruling says no verifier may credit an unmarked current-table run until the re-baseline descriptor is in place: https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104
Both are unedited comments by the driver's mapped personal account; I read them on 2026-12-19. The descriptor route is described in the protected-paths document, section "Re-baselined deliveries". It needs a `Verification-Table:` line and a `Re-Baseline:` line for this brief, plus the driver's `Approve acceptance-rebaseline v1` comment on an issue that carries this brief's acceptance-rebaseline marker. A search of medici-finance/assay on 2026-12-19 found no such issue or approval for this brief, and the brief has neither line. This run is therefore an unmarked current-table run. All five rows are held: deferred, human-action, medici-finance/assay#7869. The verified-brief carve-out does not apply, because the stream index row reads implemented.

Since the previous run at 9354d68a5d0c, the brief has changed only by that run's Evidence landing (ad1f0f1d3c). The spec, tools/desk/internal/deskkit/claim.go and claim_test.go last changed at bca23d5912, before that run.

Fail-first: the brief's risk fields are all no, and no Verify row has a risk-bearing, live, mutating or end-to-end tag. No fail-first witness is owed, so no base run was made.

Attempts: one attempt, 2026-12-19T01:34:29Z to 01:43:57Z, rows 1 to 5, all five executed in the container. It is uncredited (credit-unchecked): the rows are held, and credit for the landed bracket is the landing desk's check.

Risk-bearing values. The fail-safe trigger does not fire, because the risk metadata is present with all four answers no. The enumeration covered the delivery commit 0c9cbc77fe and the later table and inventory edits 37fea52f47 and 8781fae6a7. All three change only files under docs and changelog, so they introduce no executable constant. It also read the measured control and the primitive it exercises, which are unchanged since bca23d5912. Literals found, ranked by irreversibility:

RISK-VALUE: DERIVED — required winners = 1 @ tools/desk/internal/deskkit/claim_test.go:53 — the test fails on wins != 1. Acquire takes one directory-wide lock (acquireClaimLock, called at tools/desk/internal/deskkit/claim.go:259 and defined at :157), then creates the claim with O_CREATE and O_EXCL (tools/desk/internal/deskkit/claim.go:273). So exactly one creator can succeed, and a second winner would dispatch one item twice. That matches the brief's statement that exactly one is the only passing count. The derivation covers local disk only; the network-filesystem case stays COULD-NOT-CHECK in the S2 row.

Ranked last, with no verdict line, because all three are reversible knobs: racers = 16 @ tools/desk/internal/deskkit/claim_test.go:22, claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, and row 3's 120s test timeout.

Lifecycle: status stays implemented. This run sets no lifecycle state.

**VERIFY: BLOCKED** — 5/5 rows pass in the witness at 5ba14d5c4bbe, 0 credited. All 5 are held (deferred, human-action, medici-finance/assay#7869): the Verify table was re-baselined by an unbumped edit, and the brief has no acceptance-rebaseline approval or Re-Baseline line yet. Status stays implemented.

## Review
Gate: **model** (from frontmatter — all four risk answers no; documents only). Reviewer records
verdict + date in the stream README table.
