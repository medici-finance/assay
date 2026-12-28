---
brief: assay:assay:desk-tools:57
title: Budget concurrent mutation work across the host
why: "Independent verify and review runs each size their mutation workers as if they own the machine, causing avoidable contention and misleading timeouts. A shared lease budget will bound total mutation work while preserving each run's complete mutation set."
wave: 1
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 2
authored: 2026-10-24 by maintainer-directed mutation review
sources:
  - medici-finance/assay#4359
  - tools/desk/cmd/muhar/main.go
  - freshness-checked 2026-10-24 @ 61eb62a4a (origin/main)
exec-tier: strong
exec-tier-why: "Cross-process locking, cancellation and launcher propagation require concurrency and lifecycle reasoning across components."
domain: complex
consumers:
  - "tools/desk/cmd/muhar/README.md: fixed-here (host lease, queue measurement and recovery contract)"
  - "tools/desk/cmd/cellctl/env.go: fixed-here (shared composition propagates explicit budget inputs)"
  - "tools/desk/cmd/cellctl/launch.go: fixed-here (host launch and dry-run compose explicit budget inputs)"
  - "tools/desk/cmd/cellctl/envkeys.go: fixed-here (both optional inputs classified without defaults)"
  - "docs/cellctl.md: fixed-here (shared directory, total and recovery documented)"
files:
    - tools/desk/cmd/muhar/main.go
    - tools/desk/cmd/muhar/budget.go
    - tools/desk/cmd/muhar/budget_test.go
    - tools/desk/cmd/muhar/README.md
    - tools/desk/cmd/cellctl/env.go
    - tools/desk/cmd/cellctl/launch.go
    - tools/desk/cmd/cellctl/envkeys.go
    - tools/desk/cmd/cellctl/budget_test.go
    - tools/desk/cmd/cellctl/envkeys_test.go
    - docs/cellctl.md
    - changelog/muhar-host-budget.md
checks:
  - id: "1"
    class: ci
    tags: [mutation, flow]
    run: 'cd tools/desk && go test ./cmd/muhar -run ''^TestBudget'' -count=1 -v > "${TMPDIR:-/tmp}/dt57-budget.log" 2>&1 && grep -F -- ''--- PASS: TestBudgetBoundsTotal '' "${TMPDIR:-/tmp}/dt57-budget.log" && grep -F -- ''--- PASS: TestBudgetReleases '' "${TMPDIR:-/tmp}/dt57-budget.log" && grep -F -- ''--- PASS: TestBudgetBadConfig '' "${TMPDIR:-/tmp}/dt57-budget.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: all three named PASS lines; two processes never exceed the configured total, two over-demanding processes both complete within the bound, and cancellation releases every slot
  - id: "2"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/cellctl -run ''^TestMuharBudgetEnv$'' -count=1 -v > "${TMPDIR:-/tmp}/dt57-cell.log" 2>&1 && grep -F -- ''--- PASS: TestMuharBudgetEnv '' "${TMPDIR:-/tmp}/dt57-cell.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; explicit values propagate in both the scrubbed allowlist and the non-scrubbed launch environment, and unset configuration stays unset
  - id: "3"
    class: ci
    tags: [neighbour]
    run: 'cd tools/desk && go test ./cmd/muhar -run ''^TestSpecAnchorsLand$'' -count=1 -v > "${TMPDIR:-/tmp}/dt57-anchors.log" 2>&1 && grep -F -- ''--- PASS: TestSpecAnchorsLand '' "${TMPDIR:-/tmp}/dt57-anchors.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: existing specs and mutation sets remain unchanged
  - id: "4"
    class: host
    tags: [flow, dereference]
    run: 'git merge-base --is-ancestor ecee257bd06719468d82522013ff160272e85c3e 18056ac181bcda0b96f2967950884cb63e64192a && ! grep -q -e ''[:] follow-up '' docs/streams/desk-tools/brief-57-budget-concurrent-mutation-work-across-the-host.md && o=$(mktemp) && trap ''rm -f "$o"'' 0 && statusgen --root . --consumers --brief desk-tools/57 --delivery 18056ac181bcda0b96f2967950884cb63e64192a --base ecee257bd06719468d82522013ff160272e85c3e > "$o" 2>&1 && grep -F -e ''summary: 5 corroborated, 0 disproved, 0 unchecked'' "$o"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: runner, launcher and operator documentation are all in the delivering diff
---

# Brief 57 — Budget concurrent mutation work across the host

## Context
files: tools/desk/cmd/muhar/main.go, tools/desk/cmd/muhar/budget.go, tools/desk/cmd/muhar/budget_test.go, tools/desk/cmd/muhar/README.md, tools/desk/cmd/cellctl/env.go, tools/desk/cmd/cellctl/launch.go, tools/desk/cmd/cellctl/envkeys.go, tools/desk/cmd/cellctl/budget_test.go, tools/desk/cmd/cellctl/envkeys_test.go, docs/cellctl.md, changelog/muhar-host-budget.md
facts:
- On 2026-10-24 three independent muhar processes and a full Go review suite overlapped on one 16-CPU host; per-process -j limits did not bound their sum.
- Existing -j 0 caps one process at two workers; it is not a host-wide budget.
- The lease must bound mutation count, not change which mutations run. Every run still executes its baseline, control and complete spec.
- The lock primitive is non-blocking (`deskkit.TryLockExclusive`), so acquisition is per-worker-start with release when that worker completes — no worker ever waits while holding a lease, and every held lease belongs to a worker making independent progress, which is what rules out the classic two-process wedge.
- Containerised runs are covered only when they explicitly share the lease directory and locking semantics; otherwise the configuration is could-not-check, not a claim of host coverage.

layering: Add one small lease owner used by muhar, with pure slot-count policy separated from OS lock effects. cellctl only propagates reviewed configuration; it does not become a second lock manager or scheduler.
design-fit:
  owner: muhar worker admission and cellctl's existing environment propagation
  contract: none — local lease files stay inside the existing tool boundary
  retires: [independent unbounded mutation worker pools on one host]
  weight: "Two opt-in environment values and invalid-config refusals; no new command or daemon."
  why-add: "A shared lease directory and total slot count are the minimum cross-process inputs; per-run flags alone cannot express a machine-wide limit."

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Do not evade a held lease by starting additional workers, using a second identity, or silently selecting a different lease directory.

## Task
1. Add opt-in `MUHAR_LEASE_DIR` and `MUHAR_TOTAL_SLOTS`. When both are set, acquire one OS-backed slot lease per worker as that worker starts — the first lease gates baseline/control preflight — and release each lease when its worker completes; no worker ever waits while holding a lease. A worker takes its lease before any of its own build work (including the schemata setup a worker with index > 0 performs), and once the shared mutation channel is drained, a worker still polling for a lease stops and finishes rather than holding the run open for a lease it no longer needs. The lease count follows the harness's effective worker count (`Harness.Run` clamps it to the mutation count, and to 1 without a workspace), and if that count exceeds `MUHAR_TOTAL_SLOTS`, clamp the effective workers to the total and echo the clamp on stderr rather than waiting forever or refusing. Unset configuration preserves current behaviour; partial, non-positive, or unreadable configuration refuses loudly.
2. Bound the sum of workers across independent processes, including -j 0 and explicit -j N. Waiting for a lease is observable in stderr and distinct from build/test duration. Never shard, skip, or reorder mutations to fit the budget.
3. Use the existing cross-platform exclusive-lock primitives (`deskkit.TryLockExclusive`/`UnlockFile` in `tools/desk/internal/deskkit`) and automatic close-on-exit release. Kill process groups and release every lease on normal return, harness failure, SIGINT and SIGTERM (Unix process groups as today; on Windows the existing top-process-only kill remains, as `process_windows.go` documents). Refuse multiple owners of one slot; stale files alone must not prove a live holder. Document the uncatchable-kill limitation: a SIGKILL or OOM kill releases the lock fds while suite process groups keep running leaseless, so the host total can be exceeded until they exit; inheriting the lease fd into suite children (`ExtraFiles`) is an implementer option to close that gap.
4. Extend cellctl with reviewed per-cell propagation of the two values through BOTH launch environments: the `--kind scrubbed` allowlist (`env.go`) and the non-scrubbed `deskLaunch` composition (`launch.go`, following the `repairAdmissionValue` model, including its dry-run echo). Classify both keys in `envkeys.go`'s registry — `TestEnvKeyRegistryIsComplete` enforces completeness. Document how independent roles share one host lease directory and total, and the explicit limitation for containers without a shared lock filesystem. Do not set a new default for existing cells.
5. Add `TestBudgetBoundsTotal`, `TestBudgetReleases`, and `TestBudgetBadConfig` using two independent processes and a fixture that records peak concurrent work. `TestBudgetBoundsTotal` must also prove that two processes whose combined demand exceeds the total both complete within a stated bound (no wedge) and that `-j N` beyond the total clamps with a stderr echo rather than waiting forever. Add `TestMuharBudgetEnv` proving cellctl propagates only explicitly configured values, in both the scrubbed allowlist and the non-scrubbed launch environment.
6. Document queue-wait measurement and operator recovery. Change every consumer entry (all five) to `fixed-here` in the implementation PR.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- Independent verifier appends exact commands, outputs, source/run identity, date and runner. This authoring PR claims no future implementation test executed. -->
### Verification, 2026-11-10, at merged source 612750a12406f19a96a83e6ea7687d794f772f9f

Verification-Table: delivery=18056ac181bcda0b96f2967950884cb63e64192a base=a7e2f320f8a76a9cee5cef98cecc40b7a432e782 original=a7e2f320f8a76a9cee5cef98cecc40b7a432e782

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 612750a12406f19a96a83e6ea7687d794f772f9f under desk tools v1.0.81. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#5955) is named on both witnesses below. Delivery, re-derived on the home: merge 18056ac181bcda0b96f2967950884cb63e64192a (#5922) is on HEAD's first-parent chain; its parents ecee257bd067 and 4ef4dffade4a have the single merge base a7e2f320f8a7. The Verify section hashes identically at that merge base, at the first parent, at the PR head, at the delivery and at this source, so the marker above names the merge base as both base and original. deskpathguard rederive reported 4 rows, 0 author-added. None of the 14 commits after the delivery changes a path under tools/desk/cmd/muhar/, tools/desk/cmd/cellctl/, docs/cellctl.md or this brief. Host: darwin/arm64, statusgen v1.0.81, git 2.56.0, KUBECONFIG=/dev/null, no GitHub access variable in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken.

Rows 1-3 are check:ci rows. This host has no unshare network sandbox, so they ran in the container admission bracket, selected with --rows 1,2,3: host open, container run, host close, with no edit to the home between the steps. The open step used --module-cache with a new empty directory outside the home; it downloaded the 14 listed module roots against their go.sum and recorded Module-Cache sha256:7f8fa9800956. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.81@sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59; the v1.0.81 release's verify-runner-image.txt names that exact reference and its sha256 (bf09d07939b5) matches the release checksums. Its native linux/arm64 entry carries go1.27.3, and it was started with the flags the open step printed: --network none, --read-only, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. It ran as the host uid:gid. The home and its git directory were mounted read-only, the receipt read-only, the only writable bind mount was a new directory for the witness file, and /tmp (holding the Go build cache, HOME and the rows' log files) was a fresh tmpfs. No Verify row was attempted outside the bracket, and no attempt was discarded.

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all three rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5955 run=30090ecb45f25241f56d59aefcf17d193bac8d2b409e369dc801dff9e6cfd4ad source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-tools/brief-57-budget-concurrent-mutation-work-across-the-host.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=30090ecb45f25241f56d59aefcf17d193bac8d2b409e369dc801dff9e6cfd4ad source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:fbc8386fdf50f744ac9cfcea7fb4d3d749fdd4f4f391d2805e9c3758cb286755 opened=2026-11-10T05:03:23Z closed=2026-11-10T05:04:40Z before=receipt after=check-verifier

Row 4 is a host row (check, not check:ci). It ran on the unedited home after the bracket closed, with statusgen verifyrun --rows 4 --dry-run, which printed the table and attestation line below (reproduced unchanged; nothing was written to the home). The row needs two inputs. DELIVERY_HEAD was set to 612750a12406f19a96a83e6ea7687d794f772f9f, the admitted source this pass verifies; the row's own guard requires it to equal the home's HEAD, so the delivery merge itself cannot be named there in a post-merge run. DELIVERY_BASE was set to ecee257bd06719468d82522013ff160272e85c3e, the actual first parent of the delivering merge, which is an ancestor of the source. Because no later commit touches the five consumer files, the base..source diff routes them exactly as the delivering diff does. A supplemental hand capture (no acceptance credit) of the same statusgen command printed "summary: 5 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing"; the same command with --delivery 18056ac181bc added reported the immutable delivered snapshot ecee257bd067..18056ac181bc and the same summary, all five entries CORROBORATED. statusgen --lint carries a NOTICE on row 4's definition, the same at this source with or without this Evidence: its consumers command pins a fixed base but no --delivery snapshot. The delivery-pinned capture above shows that gap changes no count here.

Verification-Attestation: medici-finance/assay#5955 run=30090ecb45f25241f56d59aefcf17d193bac8d2b409e369dc801dff9e6cfd4ad source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-tools/brief-57-budget-concurrent-mutation-work-across-the-host.md model=claude-opus-5-5 tier=strong

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:4854f02aacac. The command ends in three grep -F checks, so exit 0 means the PASS lines for TestBudgetBoundsTotal, TestBudgetReleases and TestBudgetBadConfig were all present. TestBudgetBoundsTotal runs two independent muhar child processes (-j 7 and -j 0) against one lease directory with MUHAR_TOTAL_SLOTS=2, requires both to finish within 15 seconds, requires the recorded peak concurrent work to equal 2, requires the -j 7 clamp echo on stderr, and requires a queue-wait line.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:f20a692f12e1. Exit 0 of the trailing grep means the named PASS line for TestMuharBudgetEnv was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:11ed77d4bb53. Exit 0 of the trailing grep means the named PASS line for TestSpecAnchorsLand was present.
- Row 4: pass exit=0, output sha256:95e9eac78778. The brief carries no colon-prefixed follow-up marker, and the consumers check reported 5 corroborated, 0 disproved, 0 unchecked.

Risk-bearing values. The enumeration covers the delivery diff ecee257bd067..18056ac181bc (the muhar budget, harness, runner, selection and main sources, the cellctl budget, env, launch and envkeys sources, and the delivered tests) and the brief's Task list; the lines below were re-read at this source:
- the non-positive refusal, total <= 0 @ tools/desk/cmd/muhar/budget.go:35
- the slot lock name, "slot-%d.lock" with mode 0600 @ tools/desk/cmd/muhar/budget.go:47 and tools/desk/cmd/muhar/budget.go:105
- the lease poll interval, 25 * time.Millisecond @ tools/desk/cmd/muhar/budget.go:126
- the interrupt exit code, code = 130 @ tools/desk/cmd/muhar/main.go:334 and return 130 @ tools/desk/cmd/muhar/main.go:489
- both keys classed envMachine in envGroupHarness @ tools/desk/cmd/cellctl/envkeys.go:101 and tools/desk/cmd/cellctl/envkeys.go:103
- test-only values: MUHAR_TOTAL_SLOTS=2 @ tools/desk/cmd/muhar/budget_test.go:117, the 15 * time.Second completion bound @ tools/desk/cmd/muhar/budget_test.go:139, the expected peak=2 and calls=38 @ tools/desk/cmd/muhar/budget_test.go:154, 8 mutations @ tools/desk/cmd/muhar/budget_test.go:106

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: the slot lock name (a different name in another binary would let two processes lock different files and exceed the total), then the non-positive refusal, then the key classification; the poll interval, exit code and test-only values are operational or test knobs and rank last.

RISK-VALUE: DERIVED — slot lock name = "slot-%d.lock" @ tools/desk/cmd/muhar/budget.go:47 — admission is decided only by an exclusive OS lock on a stable file per slot index 0..total-1, so every process sharing the directory must compute the same names. The same format string is used at validation (line 47) and at acquisition (line 105), the file is never unlinked (the type comment at lines 17-19 says why), and the README states that independent roles on one host must use the same directory and total; TestBudgetBoundsTotal observes a peak of exactly 2 across two processes under a total of 2.
RISK-VALUE: DERIVED — non-positive refusal = total <= 0 @ tools/desk/cmd/muhar/budget.go:35 — the brief requires partial, non-positive or unreadable configuration to refuse loudly. A total of 0 or less would admit no worker and wait forever, so refusing it, together with a missing key or a non-integer value, is exactly the stated contract; the error is printed and muhar exits 1 before any work.

**VERIFY: PASS** — 4 of 4 rows pass with admitted witnesses at merged source 612750a12406. Rows 1-3 passed network-off inside a closed admission bracket (verdict=match), and row 4 passed on the host as written. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.

### Verification, 2026-11-12, at merged source d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16

Verification-Table: delivery=18056ac181bcda0b96f2967950884cb63e64192a base=a7e2f320f8a76a9cee5cef98cecc40b7a432e782 original=a7e2f320f8a76a9cee5cef98cecc40b7a432e782

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16 under desk tools v1.0.82. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#6241) is named on both witnesses below. Delivery, re-derived on the home: merge 18056ac181bcda0b96f2967950884cb63e64192a (#5922) is on HEAD's first-parent chain; its parents ecee257bd067 and 4ef4dffade4a have the single merge base a7e2f320f8a7. The Verify section hashes identically at that merge base, at both parents, at the delivery and at this source, so the marker above names the merge base as both base and original. deskpathguard rederive reported 4 rows, 0 author-added. Since the earlier pass at 612750a12406, later merges changed muhar's harness, main, runner, selection and process sources, added a state module, rewrote one mutation anchor in the muhar budget mutation set (the runner exit classification it targets moved to resourceSignal), added one unrelated key to the cellctl envkeys registry, and extended the muhar README and docs/cellctl.md; budget.go and both budget tests are unchanged. This pass re-runs every row against that newer source. Host: darwin/arm64, statusgen v1.0.82, git 2.56.0, KUBECONFIG=/dev/null, no GitHub access variable in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken.

Rows 1-3 are check:ci rows. This host has no unshare network sandbox, so they ran in the container admission bracket, selected with --rows 1,2,3: host open, container run, host close, with no edit to the home between the steps. The open step used --module-cache with a new empty directory outside the home; it downloaded the 14 listed module roots against their go.sum and recorded Module-Cache sha256:7f8fa9800956. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.82@sha256:43db6da8cd159b2c822af62bb859f1a305637c066ea1a750df16dfd5d7b99563; the v1.0.82 release's verify-runner-image.txt names that exact reference and its sha256 (9348566bea37) matches the release checksums. Inside it, statusgen reports v1.0.82, go1.27.3 linux/arm64 and git 2.56.0. It was started with the flags the open step printed: --network none, --read-only, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. It ran as the host uid:gid. The home and its git directory were mounted read-only, the receipt read-only, the only writable bind mount was a new directory for the witness file, and /tmp (holding the Go build cache, HOME and the rows' log files) was a fresh tmpfs. No Verify row was attempted outside the bracket, and no attempt was discarded.

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all three rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

Tree-Digest: sha256:9d575d81778df39a1804c49056099ccef0011403da6d98578900f884a2afaaa1
Container-Image: sha256:43db6da8cd159b2c822af62bb859f1a305637c066ea1a750df16dfd5d7b99563
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6241 run=3229854876d2dcb52fa0f71dfa4cb928d4557c30b03a4ecfbc35f6bcc2218b73 source=d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16 brief=docs/streams/desk-tools/brief-57-budget-concurrent-mutation-work-across-the-host.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=3229854876d2dcb52fa0f71dfa4cb928d4557c30b03a4ecfbc35f6bcc2218b73 source=d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16 tree=sha256:9d575d81778df39a1804c49056099ccef0011403da6d98578900f884a2afaaa1 witness=sha256:b81578cf98606bc946412ab128f6737c77227b010835ba4c3ed4291ae2c4aa6f opened=2026-11-12T00:58:38Z closed=2026-11-12T00:59:39Z before=receipt after=check-verifier

Row 4 is a host row (check, not check:ci). It ran on the unedited home after the bracket closed, with statusgen verifyrun --rows 4 --dry-run, which printed the table and attestation line below (reproduced unchanged; nothing was written to the home). The row needs two inputs. DELIVERY_HEAD was set to d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16, the admitted source this pass verifies; the row's own guard requires it to equal the home's HEAD, so the delivery merge itself cannot be named there in a post-merge run. DELIVERY_BASE was set to ecee257bd06719468d82522013ff160272e85c3e, the actual first parent of the delivering merge, which is an ancestor of the source. Later commits do touch three of the five consumer files (envkeys.go, the muhar README and docs/cellctl.md), so the base..source diff is wider than the delivering diff. A supplemental hand capture (no acceptance credit) with --delivery 18056ac181bcda0b96f2967950884cb63e64192a added pins the immutable delivered snapshot ecee257bd067..18056ac181bc and printed "summary: 5 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing", all five entries CORROBORATED. So the delivering diff alone corroborates every consumer, and the wider range changes no count. statusgen --lint at this source still carries the NOTICE on row 4's definition that the earlier pass recorded (its consumers command pins a fixed base but no --delivery snapshot), plus an outcome-absent NOTICE on the frontmatter; both are notices, and the delivery-pinned capture above shows the first changes no count here.

Verification-Attestation: medici-finance/assay#6241 run=3229854876d2dcb52fa0f71dfa4cb928d4557c30b03a4ecfbc35f6bcc2218b73 source=d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16 brief=docs/streams/desk-tools/brief-57-budget-concurrent-mutation-work-across-the-host.md model=claude-opus-5-5 tier=strong

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:d27c9a9fa2bd. The command ends in three grep -F checks, so exit 0 means the PASS lines for TestBudgetBoundsTotal, TestBudgetReleases and TestBudgetBadConfig were all present. TestBudgetBoundsTotal runs two independent muhar child processes (-j 7 and -j 0) against one lease directory with MUHAR_TOTAL_SLOTS=2, requires both to finish within 15 seconds, requires the recorded peak concurrent work to equal 2, and requires the -j 7 clamp echo on stderr.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:f20a692f12e1. Exit 0 of the trailing grep means the named PASS line for TestMuharBudgetEnv was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:72b8db876554. Exit 0 of the trailing grep means the named PASS line for TestSpecAnchorsLand was present.
- Row 4: pass exit=0, output sha256:95e9eac78778. The brief carries no colon-prefixed follow-up marker, and the consumers check reported 5 corroborated, 0 disproved, 0 unchecked.

Risk-bearing values. The enumeration covers the delivery diff ecee257bd067..18056ac181bc (the muhar budget, harness, runner, selection and main sources, the cellctl budget, env, launch and envkeys sources, and the delivered tests), the brief's Task list, and the later changes to those paths listed above; the lines below were re-read at this source:
- the non-positive refusal, total <= 0 @ tools/desk/cmd/muhar/budget.go:35
- the slot lock name, "slot-%d.lock" with mode 0600 @ tools/desk/cmd/muhar/budget.go:47 and tools/desk/cmd/muhar/budget.go:105
- the lease poll interval, 25 * time.Millisecond @ tools/desk/cmd/muhar/budget.go:126
- the interrupt exit code, code = 130 @ tools/desk/cmd/muhar/main.go:339 and return 130 @ tools/desk/cmd/muhar/main.go:526
- both keys classed envMachine in envGroupHarness @ tools/desk/cmd/cellctl/envkeys.go:101 and tools/desk/cmd/cellctl/envkeys.go:103
- test-only values: MUHAR_TOTAL_SLOTS=2 @ tools/desk/cmd/muhar/budget_test.go:117, the 15 * time.Second completion bound @ tools/desk/cmd/muhar/budget_test.go:139, the expected peak=2 and calls=38 @ tools/desk/cmd/muhar/budget_test.go:154

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: the slot lock name (a different name in another binary would let two processes lock different files and exceed the total), then the non-positive refusal, then the key classification; the poll interval, exit code and test-only values are operational or test knobs and rank last.

RISK-VALUE: DERIVED — slot lock name = "slot-%d.lock" @ tools/desk/cmd/muhar/budget.go:47 — admission is decided only by an exclusive OS lock on a stable file per slot index 0..total-1, so every process sharing the directory must compute the same names. The same format string is used at validation (line 47) and at acquisition (line 105), budget.go is unchanged since the delivery, and TestBudgetBoundsTotal observes a peak of exactly 2 across two independent processes under a total of 2.
RISK-VALUE: DERIVED — non-positive refusal = total <= 0 @ tools/desk/cmd/muhar/budget.go:35 — the brief requires partial, non-positive or unreadable configuration to refuse loudly. A total of 0 or less would admit no worker and wait forever, so refusing it, together with a missing key, an empty directory or a non-integer value on the same line, is exactly the stated contract; TestBudgetBadConfig covers 0, -2, a non-integer and each partial pair.

**VERIFY: PASS** — 4 of 4 rows pass with admitted witnesses at merged source d10d7fd1f275. Rows 1-3 passed network-off inside a closed admission bracket (verdict=match), and row 4 passed on the host as written. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.

### Verification, 2026-11-13, at merged source f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e

Verification-Table: delivery=18056ac181bcda0b96f2967950884cb63e64192a base=a7e2f320f8a76a9cee5cef98cecc40b7a432e782 original=a7e2f320f8a76a9cee5cef98cecc40b7a432e782

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e under desk tools v1.0.83. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#6409) is named on both witnesses below. Delivery, re-derived on the home: merge 18056ac181bcda0b96f2967950884cb63e64192a (#5922) is on HEAD's first-parent chain; its parents ecee257bd067 and 4ef4dffade4a have the single merge base a7e2f320f8a7. The Verify section hashes identically at that merge base, at the delivery and at this source, so the marker above names the merge base as both base and original. deskpathguard rederive reported 4 rows, 0 author-added. Since the 2026-11-12 pass at d10d7fd1f275, 230 commits landed. None of them changes a path under tools/desk/cmd/muhar/, the cellctl env, launch, envkeys or budget sources and tests, or the deskkit file-lock sources that budget.go calls. Under tools/desk/cmd/cellctl/ only the cell-operation, cobra, down-settle and plan-id code and tests changed, and docs/cellctl.md gained one paragraph on plan ids. The only change to this brief is the earlier pass's Evidence. This pass re-runs every row against the newer source. Host: darwin/arm64, statusgen v1.0.83, git 2.56.1, KUBECONFIG=/dev/null, no GitHub access variable in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken. Row 1's +mutation tag is a class marker on a plain go test command; the row invokes no muhar mutation run.

Rows 1-3 are check:ci rows. This host has no unshare network sandbox, so they ran in the container admission bracket, selected with --rows 1,2,3: host open, container run, host close, with no edit to the home between the steps. The open step used --module-cache with a new empty directory outside the home; it downloaded the 14 listed module roots against their go.sum and recorded Module-Cache sha256:7f8fa9800956. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.83@sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4, the reference the house image lock copies from the published v1.0.83 verify-runner-image.txt. Inside it, statusgen reports v1.0.83, go1.27.3 linux/arm64 and git 2.56.0. It was started with the flags the open step printed: --network none, --read-only, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly, plus all capabilities dropped and no-new-privileges. It ran as the host uid:gid. The home and its git directory were mounted read-only, the receipt read-only, the only writable bind mount was a new directory for the witness file, and /tmp (holding the Go build cache, HOME and the rows' log files) was a fresh tmpfs. No Verify row was attempted outside the bracket, and no attempt was discarded.

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all three rows passed. In the row 1 log, TestBudgetBoundsTotal passed in 1.28s, TestBudgetReleases in 0.12s and TestBudgetBadConfig in 0.00s. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6409 run=e3a14a9ef4c41c717c30a1d3fbbbfd4f0de3205a47c9f3ca56981294a82e543f source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/desk-tools/brief-57-budget-concurrent-mutation-work-across-the-host.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=e3a14a9ef4c41c717c30a1d3fbbbfd4f0de3205a47c9f3ca56981294a82e543f source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:787cc7de3e7d9d54ce7af1c5bb7fae7096e4e2c4a220731586b89b1635407541 opened=2026-11-13T07:25:53Z closed=2026-11-13T07:26:49Z before=receipt after=check-verifier

Row 4 is a host row (check, not check:ci). It ran on the unedited home after the bracket closed, with statusgen verifyrun --rows 4 --dry-run, which printed the table and attestation line below (reproduced unchanged; nothing was written to the home, and the home's status stayed clean). The row needs two inputs. DELIVERY_HEAD was set to f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e, the admitted source this pass verifies; the row's own guard requires it to equal the home's HEAD, so the delivery merge itself cannot be named there in a post-merge run. DELIVERY_BASE was set to ecee257bd06719468d82522013ff160272e85c3e, the actual first parent of the delivering merge, which is an ancestor of the source. Commits after the delivery touch three of the five consumer files (envkeys.go, the muhar README and docs/cellctl.md), so the base..source diff is wider than the delivering diff. A supplemental hand capture (no acceptance credit) with --delivery 18056ac181bcda0b96f2967950884cb63e64192a added pins the immutable delivered snapshot ecee257bd067..18056ac181bc and printed "summary: 5 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing", all five entries CORROBORATED. So the delivering diff alone corroborates every consumer, and the wider range changes no count. statusgen --lint at this source carries the same two NOTICEs on this brief that the earlier passes recorded: consumer-delivery-range on row 4's definition (its consumers command pins a fixed base but no --delivery snapshot) and outcome-absent on the frontmatter. Both are notices, and the delivery-pinned capture above shows the first changes no count here. The lint's three PROBLEMs are all on other briefs.

Verification-Attestation: medici-finance/assay#6409 run=e3a14a9ef4c41c717c30a1d3fbbbfd4f0de3205a47c9f3ca56981294a82e543f source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/desk-tools/brief-57-budget-concurrent-mutation-work-across-the-host.md model=claude-opus-5-5 tier=strong

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:ddf7dadd177f. The command ends in three grep -F checks, so exit 0 means the PASS lines for TestBudgetBoundsTotal, TestBudgetReleases and TestBudgetBadConfig were all present. TestBudgetBoundsTotal runs two independent muhar child processes (-j 7 and -j 0) against one lease directory with MUHAR_TOTAL_SLOTS=2, requires both to finish within 15 seconds, requires the recorded peak concurrent work to equal 2, and requires the -j 7 clamp echo on stderr.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:f20a692f12e1. Exit 0 of the trailing grep means the named PASS line for TestMuharBudgetEnv was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:d298d0c8c250. Exit 0 of the trailing grep means the named PASS line for TestSpecAnchorsLand was present.
- Row 4: pass exit=0, output sha256:95e9eac78778. The brief carries no colon-prefixed follow-up marker, and the consumers check reported 5 corroborated, 0 disproved, 0 unchecked.

Risk-bearing values. The enumeration covers the delivery diff ecee257bd067..18056ac181bc (the muhar budget, harness, runner, selection and main sources, the cellctl budget, env, launch and envkeys sources, and the delivered tests), the brief's Task list, and the later changes to those paths described above. The lines below were re-read at this source:
- the non-positive refusal, total <= 0 @ tools/desk/cmd/muhar/budget.go:35
- the slot lock name, "slot-%d.lock" with mode 0600 @ tools/desk/cmd/muhar/budget.go:47 and tools/desk/cmd/muhar/budget.go:105
- the lease poll interval, 25 * time.Millisecond @ tools/desk/cmd/muhar/budget.go:126
- the interrupt exit code, code = 130 @ tools/desk/cmd/muhar/main.go:339 and return 130 @ tools/desk/cmd/muhar/main.go:526
- both keys classed envMachine in envGroupHarness @ tools/desk/cmd/cellctl/envkeys.go:101 and tools/desk/cmd/cellctl/envkeys.go:103
- test-only values: MUHAR_TOTAL_SLOTS=2 @ tools/desk/cmd/muhar/budget_test.go:117, the 15 * time.Second completion bound @ tools/desk/cmd/muhar/budget_test.go:139, the expected peak=2 and calls=38 @ tools/desk/cmd/muhar/budget_test.go:154, the clamp echo @ tools/desk/cmd/muhar/budget_test.go:162

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: the slot lock name comes first, because a different name in another binary would let two processes lock different files and exceed the total. The non-positive refusal comes next, then the key classification. The poll interval, exit code and test-only values are operational or test settings and rank last.

RISK-VALUE: DERIVED — slot lock name = "slot-%d.lock" @ tools/desk/cmd/muhar/budget.go:47 — admission is decided only by an exclusive OS lock on a stable file per slot index 0..total-1, so every process sharing the directory must compute the same names. The same format string is used at validation (line 47) and at acquisition (line 105), budget.go is unchanged since the delivery, and TestBudgetBoundsTotal observes a peak of exactly 2 across two independent processes under a total of 2.
RISK-VALUE: DERIVED — non-positive refusal = total <= 0 @ tools/desk/cmd/muhar/budget.go:35 — the brief requires partial, non-positive or unreadable configuration to refuse loudly. A total of 0 or less would admit no worker and wait forever. The same line also refuses a missing key, an empty directory or a non-integer value, which is exactly the stated contract; TestBudgetBadConfig covers 0, -2, a non-integer and each partial pair.

**VERIFY: PASS** — 4 of 4 rows pass with admitted witnesses at merged source f9c836b11e51. Rows 1-3 passed network-off inside a closed admission bracket (verdict=match), and row 4 passed on the host as written. No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.

### Verification, 2026-11-18, at merged source 1f539222547137c23506430312be206ceebea566

Verification-Table: delivery=18056ac181bcda0b96f2967950884cb63e64192a base=a7e2f320f8a76a9cee5cef98cecc40b7a432e782 original=a7e2f320f8a76a9cee5cef98cecc40b7a432e782

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 1f539222547137c23506430312be206ceebea566 under desk tools v1.0.87. Admission (deskdispatch --check-verifier) returned exit 0 before any row ran; the attestation it bound (medici-finance/assay#7011) is named on the witness below. Delivery, re-derived on the home: merge 18056ac181bcda0b96f2967950884cb63e64192a (#5922) is on HEAD's first-parent chain; its parents ecee257bd067 and 4ef4dffade4a have the single merge base a7e2f320f8a7. The Verify section hashes identically at that merge base, at both parents, at the delivery and at this source, so the marker above names the merge base as both base and original. deskpathguard rederive reported 4 rows, 0 author-added. Since the 2026-11-13 pass at f9c836b11e51, 1531 commits landed. None of them changes budget.go, either budget test, the cellctl env source, or the deskkit file-lock sources (filelock_unix.go, filelock_windows.go) whose TryLockExclusive, UnlockFile and ErrLockBusy budget.go calls. Among the brief's other files: launch.go now wraps the unchanged muharBudgetEnv composition in a role-secret unset and adds a session-root step; envkeys.go gained three unrelated keys and a comment; runner.go and one README table cell gained the rule for building in a leading cd directory, with no lease line touched; muhar gained a new mutation set and a classification test; docs/cellctl.md grew. The only change to this brief is the earlier pass's Evidence. This pass re-runs every row against the newer source. Host: darwin/arm64, statusgen v1.0.87, git 2.56.1, KUBECONFIG=/dev/null, no GitHub access variable in the run environment.

Fail-first: no row is risk-bearing. The brief-wide risk block answers no to all four questions, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is required and none was taken. Row 1's +mutation tag is a class marker on a plain go test command; the row invokes no muhar mutation run.

All four rows ran in the container admission bracket, selected with --rows 1,2,3,4: host open, container run, host close, with no edit to the home between the steps. Rows 1-3 are check:ci rows and this host has no unshare network sandbox. Row 4 is a check row; this window's lane runs every Verify row in the container and no host verifyrun, so row 4 ran inside the same bracket and its Result records sandbox=container-netns. The open step used --module-cache with a new empty directory outside the home; it downloaded the 14 listed module roots against their go.sum and recorded Module-Cache sha256:7f8fa9800956. The container ran the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.87@sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1, the exact reference the published v1.0.87 verify-runner-image.txt names; that file's sha256 (8a601fc4d1cd) matches the release checksums. Inside it, statusgen reports v1.0.87, go1.27.4 linux/arm64 and git 2.56.1. It was started with the flags the open step printed: --network none, --read-only, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly, plus all capabilities dropped and no-new-privileges. It ran as the host uid:gid with the declared verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0). The home was mounted read-only at its host path, and so was its git directory (the linked worktree's metadata and the common directory it points to), so row 4's git reads resolve inside the container. The receipt was mounted read-only, the only writable bind mount was a new directory for the witness file, and /tmp (holding the Go build cache, HOME and the rows' log files) was a fresh tmpfs. Row 4 needs two inputs. DELIVERY_HEAD was set to 1f539222547137c23506430312be206ceebea566, the admitted source; the row's own guard requires it to equal the home's HEAD, so the delivery merge itself cannot be named there in a post-merge run. DELIVERY_BASE was set to ecee257bd06719468d82522013ff160272e85c3e, the actual first parent of the delivering merge, which is an ancestor of the source. Before the bracketed run, one supplemental container probe (no acceptance credit) in the same image and mounts printed HEAD 1f539222547137c23506430312be206ceebea566, confirmed the ancestry check and printed the consumers summary; it wrote nothing to the home. No Verify row was attempted outside the bracket, and no attempt was discarded.

The container step admitted the home (its tree digest equalled the one recorded at the open step) and all four rows passed. The close step appended the Admission-Bracket line. statusgen verifyrun --bracket-digest on the witness then reported verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The block below is that file's bytes, unchanged.

Tree-Digest: sha256:5846db16e271cf29d457ac6db440e41e878b2ad2a9afe9af07d254bbbb2d0fe4
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7011 run=3c18b2b0ececbdaa4c45a373ac7fc8a0eff493be7a0ff13666010c4eff039a0b source=1f539222547137c23506430312be206ceebea566 brief=docs/streams/desk-tools/brief-57-budget-concurrent-mutation-work-across-the-host.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=3c18b2b0ececbdaa4c45a373ac7fc8a0eff493be7a0ff13666010c4eff039a0b source=1f539222547137c23506430312be206ceebea566 tree=sha256:5846db16e271cf29d457ac6db440e41e878b2ad2a9afe9af07d254bbbb2d0fe4 witness=sha256:5209ec46d0169f521483e1fbc3ff7bbb402f34eab354f55e0ca88e65110bfa5f opened=2026-11-18T19:35:02Z closed=2026-11-18T19:38:03Z before=receipt after=check-verifier

Observed result per row:
- Row 1: pass exit=0 sandbox=container-netns, output sha256:e7c9dbc01541. The command ends in three grep -F checks, so exit 0 means the PASS lines for TestBudgetBoundsTotal, TestBudgetReleases and TestBudgetBadConfig were all present. TestBudgetBoundsTotal runs two independent muhar child processes (-j 7 and -j 0) against one lease directory with MUHAR_TOTAL_SLOTS=2, requires both to finish within 15 seconds, requires the recorded peak concurrent work to equal 2, and requires the -j 7 clamp echo on stderr.
- Row 2: pass exit=0 sandbox=container-netns, output sha256:f20a692f12e1. Exit 0 of the trailing grep means the named PASS line for TestMuharBudgetEnv was present.
- Row 3: pass exit=0 sandbox=container-netns, output sha256:08ab9454dc52. Exit 0 of the trailing grep means the named PASS line for TestSpecAnchorsLand was present.
- Row 4: pass exit=0 sandbox=container-netns, output sha256:95e9eac78778. The brief carries no colon-prefixed follow-up marker, and the consumers check reported 5 corroborated, 0 disproved, 0 unchecked.

Row 4 ranges. Commits after the delivery touch three of the five consumer files (envkeys.go, the muhar README and docs/cellctl.md), so the base..source diff the row reads is wider than the delivering diff. A supplemental container capture (no acceptance credit, same image and read-only mounts) of the same statusgen command with --delivery 18056ac181bcda0b96f2967950884cb63e64192a added pinned the immutable delivered snapshot ecee257bd067..18056ac181bc and printed "summary: 5 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing", all five entries CORROBORATED. So the delivering diff alone corroborates every consumer, and the wider range changes no count.

Risk-bearing values. The enumeration covers the delivery diff ecee257bd067..18056ac181bc (the muhar budget, harness, runner, selection and main sources, the cellctl budget, env, launch and envkeys sources, and the delivered tests), the brief's Task list, and the later changes to those paths described above. The lines below were re-read at this source:
- the non-positive refusal, total <= 0 @ tools/desk/cmd/muhar/budget.go:35
- the slot lock name, "slot-%d.lock" with mode 0600 @ tools/desk/cmd/muhar/budget.go:47 and tools/desk/cmd/muhar/budget.go:105
- the lease poll interval, 25 * time.Millisecond @ tools/desk/cmd/muhar/budget.go:126
- the interrupt exit code, code = 130 @ tools/desk/cmd/muhar/main.go:339 and return 130 @ tools/desk/cmd/muhar/main.go:526
- both keys classed envMachine in envGroupHarness @ tools/desk/cmd/cellctl/envkeys.go:101 and tools/desk/cmd/cellctl/envkeys.go:103
- test-only values: MUHAR_TOTAL_SLOTS=2 @ tools/desk/cmd/muhar/budget_test.go:117, 8 mutations @ tools/desk/cmd/muhar/budget_test.go:106, the 15 * time.Second completion bound @ tools/desk/cmd/muhar/budget_test.go:139, the expected peak=2 and calls=38 @ tools/desk/cmd/muhar/budget_test.go:154, the clamp echo @ tools/desk/cmd/muhar/budget_test.go:162

All are reversible, and the item is marked irreversible: no. Ranked by what breaks if wrong: the slot lock name comes first, because a different name in another binary would let two processes lock different files and exceed the total. The non-positive refusal comes next, then the key classification. The poll interval, exit code and test-only values are operational or test settings and rank last.

RISK-VALUE: DERIVED — slot lock name = "slot-%d.lock" @ tools/desk/cmd/muhar/budget.go:47 — admission is decided only by an exclusive OS lock on a stable file per slot index 0..total-1, so every process sharing the directory must compute the same names. The same format string is used at validation (line 47) and at acquisition (line 105), budget.go and the file-lock primitives it calls are unchanged since the delivery, and TestBudgetBoundsTotal observes a peak of exactly 2 across two independent processes under a total of 2.
RISK-VALUE: DERIVED — non-positive refusal = total <= 0 @ tools/desk/cmd/muhar/budget.go:35 — the brief requires partial, non-positive or unreadable configuration to refuse loudly. A total of 0 or less would admit no worker and wait forever. The same line also refuses a missing key, an empty directory or a non-integer value, which is exactly the stated contract; TestBudgetBadConfig covers 0, -2, a non-integer, each partial pair, a missing directory and a relative directory.

**VERIFY: PASS** — 4 of 4 rows pass with admitted witnesses at merged source 1f5392225471, all four network-off inside one closed admission bracket (verdict=match). No row is risk-bearing, so no fail-first witness is required. The gate is model, and all risk answers are no.

### Verification, 2026-11-25, at merged source 77ff0f2222a28df926c38ad30fea4a368173712e

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 77ff0f2222a28df926c38ad30fea4a368173712e under desk tools v1.0.94, darwin/arm64, git 2.56, KUBECONFIG=/dev/null, with the declared verifier Git environment. Admission (deskdispatch --check-verifier) returned exit 0 before any step ran. Its binding: attestation record medici-finance/assay#7680, run=6322334b79e4fadeb313b48ab3dc21483cf44f46149d8ff7ea5e2b10695542ef, source=77ff0f2222a28df926c38ad30fea4a368173712e, model=claude-opus-5-5, tier=strong.

What changed since the 2026-11-18 pass. The Verify table is no longer the delivered table. Row 4 was rewritten after delivery by commit 74c46b2b97b4, which landed on the first-parent chain as merge 27151ae744db90b695147dcd6e074a5859f5d29c and moved version from 1 to 2. The new row 4 pins --delivery 18056ac181bc and --base ecee257bd067 as literals and drops the DELIVERY_HEAD and DELIVERY_BASE guards. Its Expect and class are unchanged, so this is a Command-only correction of row 4. The Verify section hashes the same at the merge base a7e2f320f8a7, at the delivery 18056ac181bc and at the amendment's first parent 657bbb08f114. It hashes differently at the amendment 27151ae744db and at this source, and those two agree. deskpathguard rederive reported 4 rows, 0 author-added. Since 1f5392225471, 1250 commits landed. None of them touches budget.go, either budget test, the muhar budget sources, the cellctl env, launch or budget sources, or the deskkit file-lock sources. envkeys.go gained unrelated keys, docs/cellctl.md grew, and three unrelated muhar tests changed.

Protected acceptance route. Because the current table differs from the delivered one, rows can be credited only through an approved acceptance transition, run in a closed container-netns transition bracket. Two host open steps were tried. Both refused before any row ran or any receipt was written, the module-cache download never started, and the home stayed clean.
- Transition descriptor: a delivery=18056ac181bcda0b96f2967950884cb63e64192a, base=a7e2f320f8a76a9cee5cef98cecc40b7a432e782, original=a7e2f320f8a76a9cee5cef98cecc40b7a432e782 table line, plus one transition line with amendment=27151ae744db90b695147dcd6e074a5859f5d29c and approval=https://github.com/medici-finance/assay/issues/4560#issuecomment-7012397400 (the ruling the amendment commit cites). The descriptor was kept outside the home and passed to statusgen verifyrun --open-bracket with --acceptance-record, --acceptance-forge and --source-acceptance. The first try had no read credential and stopped at could-not-check: "no forge token variable is set and the stored forge login is not used where verifier admission is required". The second try used the verifier role App credential, minted with desktoken and passed only to that command. It read the comment and refused: "statusgen verifyrun --open-bracket: refused, no receipt written: protected table: acceptance transition: human approval could not be corroborated: comment 7012397400 on medici-finance/assay does not name the record acceptance-transition — the ruling comment must name the record it rules on".
- Protected-record descriptor (the table line only): the same open step refused with "protected table: current Verify section differs from immutable delivery", as the contract requires for an amended row.

Observed result per row (date 2026-11-25; runner: this dispatched verifier run, admission run=6322334b79e4 at source 77ff0f2222a2):
- Row 1: could-not-run. The protected transition plan was refused before execution because no corroborated acceptance-transition approval exists, so the bracket never opened.
- Row 2: could-not-run, for the same reason as row 1.
- Row 3: could-not-run, for the same reason as row 1.
- Row 4: could-not-run, for the same reason as row 1. This is the amended row the missing approval must cover.
- Supplemental, no acceptance credit, discharges no row: on the host, the current row 4 command was run by hand on the clean home, outside verifyrun. It exited 0 and printed "summary: 5 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing", with all five entries CORROBORATED. This only shows that the amended command passes as written; it is a reading aid.

Needed to unblock (next actor: the driver). Post an unedited comment carrying the exact acceptance-transition payload on a same-repository decision issue whose body carries the acceptance-transition marker for this brief's path. The comment must name delivery 18056ac181bcda0b96f2967950884cb63e64192a, base and original a7e2f320f8a76a9cee5cef98cecc40b7a432e782, amendment 27151ae744db90b695147dcd6e074a5859f5d29c and rows=4: v1 form, or v2 with link=1, predecessor=18056ac181bcda0b96f2967950884cb63e64192a and rows=4:Command. Then dispatch fresh. The cited ruling approved the change, but its comment is not in that form, so the transition owner cannot corroborate it. The covering issue is medici-finance/assay#4560.

Risk-bearing values. The enumeration covers the delivery diff ecee257bd067..18056ac181bc (the muhar budget, harness, runner, selection and main sources, the cellctl budget, env, launch and envkeys sources, and the delivered tests), the brief's Task list, and the row 4 amendment. The lines below were re-read at this source:
- the non-positive refusal, total <= 0 @ tools/desk/cmd/muhar/budget.go:35
- the slot lock name, "slot-%d.lock" with mode 0600 @ tools/desk/cmd/muhar/budget.go:47 and tools/desk/cmd/muhar/budget.go:105
- the lease poll interval, 25 * time.Millisecond @ tools/desk/cmd/muhar/budget.go:126
- both keys classed envMachine in envGroupHarness @ tools/desk/cmd/cellctl/envkeys.go:101 and tools/desk/cmd/cellctl/envkeys.go:103
- the row 4 pins, --delivery 18056ac181bcda0b96f2967950884cb63e64192a and --base ecee257bd06719468d82522013ff160272e85c3e, in the brief's Verify row 4
- test-only values, unchanged since the 2026-11-18 pass (budget_test.go is untouched)

All are reversible, and the item is marked irreversible: no. The slot lock name ranks first, then the non-positive refusal, then the row 4 pins, then the key classification. The poll interval and the test-only values rank last.

RISK-VALUE: DERIVED — slot lock name = "slot-%d.lock" @ tools/desk/cmd/muhar/budget.go:47 — admission is decided only by an exclusive OS lock on a stable file per slot index 0..total-1, so every process sharing the directory must compute the same names. The same format string is used at validation (line 47) and at acquisition (line 105), and budget.go and the file-lock primitives it calls are unchanged since the delivery.
RISK-VALUE: DERIVED — non-positive refusal = total <= 0 @ tools/desk/cmd/muhar/budget.go:35 — the brief requires partial, non-positive or unreadable configuration to refuse loudly. A total of 0 or less would admit no worker and wait forever. The same line also refuses a missing key, an empty directory or a non-integer value.
RISK-VALUE: DERIVED — row 4 delivery and base = 18056ac181bcda0b96f2967950884cb63e64192a and ecee257bd06719468d82522013ff160272e85c3e @ the brief's Verify row 4 — 18056ac181bc is on this source's first-parent chain, its parents are ecee257bd067 and 4ef4dffade4a, and ecee257bd067 is its first parent, so the pins name the delivering merge and its pre-merge main.

**VERIFY: BLOCKED** — 0 of 4 rows credited at merged source 77ff0f2222a2. No obligation failed. All four rows are could-not-run because no corroborated acceptance-transition approval exists yet for the post-delivery row 4 amendment 27151ae744db, and an amended protected table runs only on that approval. Blocker: human-action, covered by medici-finance/assay#4560. Gate: model. All risk answers are no.

### Verification, 2026-12-18, at merged source 5e66e739c4529dd7bf911333ccdf8ea378fd5810

Tree-Digest: sha256:c86405f14682fddcec9ef84c4283ebf000140365719e30120c89b0d92e9f648d
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9289 run=3e0190c466da21882378ce81434b35ad8021dc29baf24047c715d445590accd8 source=5e66e739c4529dd7bf911333ccdf8ea378fd5810 brief=docs/streams/desk-tools/brief-57-budget-concurrent-mutation-work-across-the-host.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=3e0190c466da21882378ce81434b35ad8021dc29baf24047c715d445590accd8 source=5e66e739c4529dd7bf911333ccdf8ea378fd5810 tree=sha256:c86405f14682fddcec9ef84c4283ebf000140365719e30120c89b0d92e9f648d witness=sha256:57e0dfc187e38f9a0f9f1a61ad8990597f7eec24bef7420b9a6285bc376d5dc2 opened=2026-12-18T23:04:13Z closed=2026-12-18T23:17:56Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Independent verifier pass (claude-opus-5-5, strong tier, not the implementer) at merged main 5e66e739c4529dd7bf911333ccdf8ea378fd5810 under desk tools v1.0.104, darwin/arm64, KUBECONFIG=/dev/null, with the declared verifier Git environment. Admission (deskdispatch --check-verifier) returned exit 0 before any step ran. Its binding: attestation record medici-finance/assay#9289, run=3e0190c466da21882378ce81434b35ad8021dc29baf24047c715d445590accd8, source=5e66e739c4529dd7bf911333ccdf8ea378fd5810, model=claude-opus-5-5, tier=strong. deskpathguard rederive reported 4 rows, 0 author-added, all four from the base table at this source.

Lane. All four rows ran in one closed container-netns admission bracket with no edit to the home between the steps: the host open step (with a fresh module cache, a git-history copy and a roster copy, all outside the home), a container run started by digest from the pinned verify-runner image sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5 with --pull never, --network none, --read-only and the flags the open step printed, and the host close step. Rows 1-3 are check:ci rows and this host has no unshare network sandbox. Row 4 reads git history, so the bracket took --git-history. statusgen verifyrun --bracket-digest on the closed witness reported verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1 (witness sha256:57e0dfc187e3). The table above is that witness file's bytes, unchanged.

Fail-first: none taken. The brief-wide risk block answers no to all four questions (regulatory, customer, irreversible, sensitive-data), so no row needs a base run.

Observed result per row (date 2026-12-18; runner: this dispatched verifier run, admission run=3e0190c466da at source 5e66e739c452). Each row has a passing witness verdict; none is credited, for the protected-table reason below:
- Row 1: witness pass, held deferred (human-action). exit 0 in the container; the row's own grep steps found the three named PASS lines for TestBudgetBoundsTotal, TestBudgetReleases and TestBudgetBadConfig (output sha256:304ebc7af6f2). The row's +mutation tag names the behaviour the tests cover; the row runs no mutation harness.
- Row 2: witness pass, held deferred (human-action). exit 0; the named PASS line for TestMuharBudgetEnv was found (output sha256:f20a692f12e1).
- Row 3: witness pass, held deferred (human-action). exit 0; the named PASS line for TestSpecAnchorsLand was found (output sha256:4082cb0c7b0e).
- Row 4: witness pass, held deferred (human-action). exit 0 on the amended command; 18056ac181bc descends from ecee257bd067, the brief carries no follow-up consumer entry, and statusgen --consumers printed the expected summary of 5 corroborated, 0 disproved, 0 unchecked (output sha256:95e9eac78778). This is the amended row the missing approval must cover.

Totals from the witness: 4 pass, 0 fail, 0 could-not-run; 0 credited, 4 held deferred on human action (outcome record: all four rows deferred, rows_passed 0).

Protected closure. statusgen verifyrun --check refuses this run, exit 2. On a draft of this entry ending in a PASS line it refused with "refused — protected table: the current run has no Verification-Table marker". On this entry, ending in the BLOCKED line below, it refuses with "refused — protected table: refusing: verdict mismatch: the latest recorded verdict is VERIFY: BLOCKED, not PASS" (the protected-table verdict-mismatch refusal, medici-finance/assay#9248), so the counts above are taken from the witness. The run has no marker because a protected run could not be opened. The Verify section at this source equals the one at amendment 27151ae744db, not the delivered section at 18056ac181bc (base and original a7e2f320f8a7). A fresh host open step with the protected-record descriptor (the Verification-Table line only, delivery=18056ac181bc, base and original a7e2f320f8a7) refused before any receipt was written: "statusgen verifyrun --open-bracket: refused, no receipt written: protected table: current Verify section differs from immutable delivery". The transition route needs a corroborable machine-form driver approval of the row 4 Command amendment. As read on 2026-12-18, the decision issue medici-finance/assay#7712 (open, needs-decision, carrying this brief's acceptance-transition marker) has no comments. The prose approval cited on 2026-11-25 (medici-finance/assay#4560, now closed) does not name the record, so a transition open would refuse as it did on 2026-11-25. The run was not repeated with that descriptor. The code under test passes; only the closure authority for the amended table is missing.

Needed to unblock (next actor: the driver). Post the v1 or v2 approval payload that medici-finance/assay#7712 sets out, unedited, on that issue. Then dispatch fresh, and run the bracket with the transition descriptor and --acceptance-forge.

What changed since the 2026-11-25 pass. 2902 commits landed since 77ff0f2222a2. Among the delivered files, budget.go is unchanged; budget_test.go changed one line (TestBudgetSelector now starts its child through startIn instead of setting cmd.Dir); cellctl env.go and launch.go were restructured but still call muharBudgetEnv; envkeys.go gained one unrelated key (CELL_SCRATCH_ACK_ON_CLOSE). The Verify section is unchanged since the 2026-11-25 pass.

Risk-bearing values. The enumeration covers the delivery diff ecee257bd067..18056ac181bc (the muhar budget, harness and main sources, the cellctl env, launch and envkeys sources, and the delivered tests), the brief's Task list and the row 4 pins. Re-read at this source:
- the non-positive refusal, total <= 0 @ tools/desk/cmd/muhar/budget.go:35
- the slot lock name, "slot-%d.lock" with mode 0600 @ tools/desk/cmd/muhar/budget.go:47 and tools/desk/cmd/muhar/budget.go:105
- the lease poll interval, 25 * time.Millisecond @ tools/desk/cmd/muhar/budget.go:126
- both keys classed envMachine in envGroupHarness @ tools/desk/cmd/cellctl/envkeys.go:101 and tools/desk/cmd/cellctl/envkeys.go:103
- the row 4 pins, --delivery 18056ac181bcda0b96f2967950884cb63e64192a and --base ecee257bd06719468d82522013ff160272e85c3e, in the brief's Verify row 4

All are reversible by an edit and a redeploy, and the item is marked irreversible: no. The slot lock name ranks first, then the non-positive refusal, then the row 4 pins. The key classification and the poll interval rank last.

RISK-VALUE: DERIVED — slot lock name = "slot-%d.lock" @ tools/desk/cmd/muhar/budget.go:47 — admission is decided only by an exclusive OS lock on one stable file per slot index 0..total-1, so every process sharing the directory must compute the same names. The same format string is used at validation (line 47) and at acquisition (line 105).
RISK-VALUE: DERIVED — non-positive refusal = total <= 0 @ tools/desk/cmd/muhar/budget.go:35 — the brief requires partial, non-positive or unreadable configuration to refuse loudly. A total of 0 or less would admit no worker and wait forever. The same line also refuses a missing key, an empty directory or a non-integer value.
RISK-VALUE: DERIVED — row 4 delivery and base = 18056ac181bcda0b96f2967950884cb63e64192a and ecee257bd06719468d82522013ff160272e85c3e @ the brief's Verify row 4 — 18056ac181bc is on this source's first-parent chain, and its parents are ecee257bd067 (first) and 4ef4dffade4a, so the pins name the delivering merge and its pre-merge main.

**VERIFY: BLOCKED** — 0 of 4 rows credited at merged source 5e66e739c452. All four rows pass on a closed container-netns witness (verdict=match), and no obligation failed. All four are held deferred: protected closure is held because the post-delivery row 4 amendment 27151ae744db has no corroborable acceptance-transition approval yet. Blocker: human-action, tracked by medici-finance/assay#7712. Gate: model. All risk answers are no.

## Failure map
- Two runs each exceed the host total: TestBudgetBoundsTotal records the excess and fails.
- Cancellation leaves capacity wedged: TestBudgetReleases fails.
- A bad or partial configuration silently disables budgeting: TestBudgetBadConfig fails.
- cellctl invents a default or drops the explicit setting, or the values reach only the scrubbed allowlist: TestMuharBudgetEnv fails.
- Two over-demanding processes wedge instead of completing: TestBudgetBoundsTotal's completion bound fails.
- The runner works but launcher/docs are omitted: row 4 fails.

## Review
Gate: model. Check lock ownership, process-group cancellation and actual cross-process coverage; per-process -j tests alone are insufficient.
