---
brief: assay:assay:desk-tools:55
title: Adopt parity-checked prune mutation selection
why: "Coverage selection and isolated workers already exist, but the prune lane runs every selected test serially for every mutation. A parity-gated selected lane can remove that repeated work while desk-tools/26 row 11's standing classic sweep of this manifest preserves broad mutation coverage."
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
  - tools/desk/cmd/muhar/selection.go
  - freshness-checked 2026-10-24 @ 61eb62a4a (origin/main)
  - https://github.com/medici-finance/assay/issues/7874#issuecomment-7296879463
exec-tier: strong
exec-tier-why: "Selection changes test execution semantics and requires host-portability and per-mutant parity reasoning."
domain: complex
consumers:
  - "tools/desk/cmd/deskwt/prune-mutations.json: fixed-here (Task 3 only: an empty, inert `select.always`; the selected lane is not adopted and classic stays this manifest's lane, ruled at https://github.com/medici-finance/assay/issues/7874#issuecomment-7296879463)"
  - "docs/streams/desk-tools/brief-26-deskwt-prune-one-walk-and-a-lock.md: out-of-scope (the selected lane is not adopted, so row 11 keeps its classic invocation unchanged and gains no selected pre-check, ruled at https://github.com/medici-finance/assay/issues/7874#issuecomment-7296879463)"
---

# Brief 55 — Adopt parity-checked prune mutation selection

> **Re-scoped 2026-12-01: the selected lane is not adopted.** Ruling: https://github.com/medici-finance/assay/issues/7874#issuecomment-7296879463
>
> The driver chose option A. This brief keeps the `-skip` support (Task 2), the path-spelling
> fix (Task 1), the manifest's empty `select.always` (Task 3) and the dated parity record
> (Tasks 5 and 6). It drops Task 4, Verify row 5 and the requirement that both consumer
> entries flip to `fixed-here`. Classic stays the lane for this manifest, and desk-tools/26
> row 11 is unchanged. Verify row 4 now checks the re-scoped routing instead of the flip.
>
> Why: at revision `05b554492543` both lanes gave identical per-mutant verdicts and 55 caught.
> But 5 mutants sit outside any function body and run the full command by design, which
> row 5 forbade, and the selected lane took about as long as classic (33 minutes against 32).
> The `retires:` claim below is withdrawn for the same reason.

## Context
files: tools/desk/cmd/muhar/selection.go, tools/desk/cmd/muhar/selection_test.go, tools/desk/cmd/deskwt/prune-mutations.json, docs/streams/desk-tools/brief-26-deskwt-prune-one-walk-and-a-lock.md, tools/desk/cmd/muhar/README.md, changelog/muhar-prune-selection.md
facts:
- The existing `-select` implementation narrows to tests that execute the mutated function and proves each distinct selected set green on pristine source.
- Selection documents a residual false-CAUGHT risk from shared test state and changed ordering; adoption therefore requires per-mutant parity, not merely a green selected run.
- On 2026-10-24 the untouched base's selection tests failed on macOS with zero mutated files instrumented; do not enable selection until those tests pass on the host lane.
- The desk-tools/59 brief (medici-finance/assay#4362, open) may add a `-skip` flag to this manifest. Selection must preserve that flag if present; pickup reconciles whether that change has landed rather than duplicating it.
- `.github/workflows/truth-suite.yml`'s spec matrix does not include `cmd/deskwt/prune-mutations.json`, and no other CI lane runs this manifest (checked 2026-10-25). The only classic sweep of these 55 mutations is desk-tools/26 row 11 itself, so adoption keeps that classic invocation standing and adds the selected lane beside it, never in its place.

design-fit:
  owner: muhar coverage selection and the prune verification command
  contract: none — this extends the existing selector; no new semantic owner
  retires: []
  weight: "No new CLI verb or flag; carry the manifest's `-skip` semantics (added by the desk-tools/59 brief, medici-finance/assay#4362) into selection."
  why-add: "The existing selector is the right owner; a second selection mechanism was rejected."

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Never treat a selected CAUGHT as sufficient without the classic parity required below. Do not remove or replace row 11's classic invocation of this manifest, and do not shorten timeout policy to obtain parity.

## Task
1. Diagnose and fix the current host-side selection failures, including temporary-module path handling and coverage attribution. Add regressions that fail on the untouched base and pass after the fix; do not silence the tests or accept zero instrumented files.
2. Teach selection to carry `go test -skip` with the same subset-preserving semantics as `-run`. Add `TestSelectCarriesSkip` proving skipped performance tests stay excluded and unknown flags remain loud refusals.
3. Configure the prune manifest's `select.always` list only for tests that can catch a mutation without executing the mutated function. Leave it empty when no such test exists; do not use it to re-add the broad suite.
4. Dropped by the 2026-12-01 re-scope (see the note at the top): desk-tools/26 row 11 gains no selected pre-check and keeps its classic invocation unchanged. Keep `.github/workflows/truth-suite.yml` unchanged.
5. On one immutable revision, run classic and selected sweeps and diff every per-mutant verdict. Require identical verdicts and exactly 55 caught in both, and record the result. The selected lane is not adopted whatever the result (see the note at the top).
6. Document the parity and re-parity triggers in `tools/desk/cmd/muhar/README.md`. The selected lane is not adopted, so route the consumers to match: the manifest is `fixed-here` for Task 3's empty `select.always` only, and desk-tools/26 is `out-of-scope`.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect | Class |
|---|---------|--------|-------|
| 1 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt55-cover.XXXXXX") && go test ./cmd/muhar -run '^TestCoverSelector' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestCoverSelectorEndToEnd ' "$L"` | exit 0; named PASS and mutated files are instrumented on the host | check:ci +mutation |
| 2 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt55-select.XXXXXX") && go test ./cmd/muhar -run '^TestSelect' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestSelectCarriesSkip ' "$L" && grep -F -- '--- PASS: TestSelectSubsetRedOnPristine ' "$L"` | exit 0; skip preservation and pristine-set refusal both pass | check:ci +mutation |
| 3 | `cd tools/desk && D=$(mktemp -d "${TMPDIR:-/tmp}/dt55.XXXXXX") && go run ./cmd/muhar -j 2 -spec cmd/deskwt/prune-mutations.json > "$D/classic.out" && go run ./cmd/muhar -j 2 -select -spec cmd/deskwt/prune-mutations.json > "$D/selected.out" && grep '^  [A-Z]' "$D/classic.out" \| sed -E 's/  \([^)]*\)$//' > "$D/classic.verdicts" && grep '^  [A-Z]' "$D/selected.out" \| sed -E 's/  \([^)]*\)$//' > "$D/selected.verdicts" && diff -u "$D/classic.verdicts" "$D/selected.verdicts" && grep -F 'Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate.' "$D/classic.out" && grep -F 'Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate.' "$D/selected.out"` | exit 0; byte-identical per-mutant verdict sequences (Result and mutation name, timeout and error suffixes stripped before the diff) and exact totals in both lanes | check +mutation +flow +dereference |
| 4 | `test -n "${DELIVERY_HEAD:-}" && test -n "${DELIVERY_BASE:-}" && test "$(git rev-parse HEAD)" = "$DELIVERY_HEAD" && git merge-base --is-ancestor "$DELIVERY_BASE" "$DELIVERY_HEAD" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-55-adopt-parity-checked-prune-mutation-selection.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/55 --base "$DELIVERY_BASE" > "$o" 2>&1 && grep -F -e 'summary: 1 corroborated, 0 disproved, 1 unchecked' "$o"` | exit 0; no consumer is still routed to this brief; the manifest's empty `select` block is in the delivery diff and corroborates, and the desk-tools/26 exclusion is the one UNCHECKED entry, weighed by the reviewer | check +flow +dereference |

## Evidence
<!-- Independent verifier appends exact commands, outputs, source/run identity, date and runner. This authoring PR claims no future implementation test executed. -->
### Independent verification — 2026-12-01 (source baea45615d12)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main baea45615d12e589746ca286ee9538ef880f5c1f. Delivery: PR #7860, merge 0ed3429957c4 (first parent afc01d2f9a24), an ancestor of the source; tools/desk/cmd/muhar and tools/desk/cmd/deskwt are unchanged between the merge and the source. Admitted by deskdispatch --check-verifier (rc 0, tool v1.0.96, darwin-arm64) before any row, at each bracket open and close, and again after the last row; the home stayed clean until this Evidence edit. The two lanes ran one after the other: the container bracket closed at 04:02:56Z and the host lane started at 04:03:16Z.

Container witness (rows 1 and 2, class check:ci, closed admission bracket, in verify-runner v1.0.96 sha256:5cc2c4576396 as its native linux/arm64 variant; module cache from a fresh empty directory, mounted read-only; home, git common dir and receipt mounted read-only; --network none, --read-only, --tmpfs /tmp:exec, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, GOCACHE=/tmp/gocache; bracket-digest verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1; 04:01:16Z to 04:02:56Z; bytes as emitted):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt55-cover.XXXXXX") && go test ./cmd/muhar -run '^TestCoverSelector' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestCoverSelectorEndToEnd ' "$L"` | pass exit=0 sandbox=container-netns | sha256:40e5f2277017 | 2026-12-01 | assay-verifier-app[bot] @ baea45615d12 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt55-select.XXXXXX") && go test ./cmd/muhar -run '^TestSelect' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestSelectCarriesSkip ' "$L" && grep -F -- '--- PASS: TestSelectSubsetRedOnPristine ' "$L"` | pass exit=0 sandbox=container-netns | sha256:73f704817ef5 | 2026-12-01 | assay-verifier-app[bot] @ baea45615d12 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:c4af407f64b019285925d878eea0dfb0329b7f7483932b0bdcd5fc5d0b69ac2a
Container-Image: sha256:5cc2c4576396265dd709999e3d87a8293a6b2192816ba53d5efc15b1d1092228
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7967 run=feb47d12da21437e4e2f1c995880e8702d4443f33db9316bf2399c27869fe5d6 source=baea45615d12e589746ca286ee9538ef880f5c1f brief=docs/streams/desk-tools/brief-55-adopt-parity-checked-prune-mutation-selection.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=feb47d12da21437e4e2f1c995880e8702d4443f33db9316bf2399c27869fe5d6 source=baea45615d12e589746ca286ee9538ef880f5c1f tree=sha256:c4af407f64b019285925d878eea0dfb0329b7f7483932b0bdcd5fc5d0b69ac2a witness=sha256:39aed7b7059bff896d657a31410fd53759956514c3cc5555a147a1ce89c3f976 opened=2026-12-01T04:01:33Z closed=2026-12-01T04:02:56Z before=receipt after=check-verifier

Host witness (rows 3 and 4, statusgen verifyrun --rows 3,4 --dry-run --timeout 180m, 04:03:16Z to 05:21:54Z; row 3 is the two full mutation sweeps and row 4 reads git history, so both ran on the host; DELIVERY_HEAD=baea45615d12e589746ca286ee9538ef880f5c1f and DELIVERY_BASE=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff; bytes as emitted):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 3 | `cd tools/desk && D=$(mktemp -d "${TMPDIR:-/tmp}/dt55.XXXXXX") && go run ./cmd/muhar -j 2 -spec cmd/deskwt/prune-mutations.json > "$D/classic.out" && go run ./cmd/muhar -j 2 -select -spec cmd/deskwt/prune-mutations.json > "$D/selected.out" && grep '^  [A-Z]' "$D/classic.out" \| sed -E 's/  \([^)]*\)$//' > "$D/classic.verdicts" && grep '^  [A-Z]' "$D/selected.out" \| sed -E 's/  \([^)]*\)$//' > "$D/selected.verdicts" && diff -u "$D/classic.verdicts" "$D/selected.verdicts" && grep -F 'Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate.' "$D/classic.out" && grep -F 'Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate.' "$D/selected.out"` | pass exit=0 | sha256:2ae903f511fe | 2026-12-01 | assay-verifier-app[bot] @ baea45615d12 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `test -n "${DELIVERY_HEAD:-}" && test -n "${DELIVERY_BASE:-}" && test "$(git rev-parse HEAD)" = "$DELIVERY_HEAD" && git merge-base --is-ancestor "$DELIVERY_BASE" "$DELIVERY_HEAD" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-55-adopt-parity-checked-prune-mutation-selection.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/55 --base "$DELIVERY_BASE" > "$o" 2>&1 && grep -F -e 'summary: 1 corroborated, 0 disproved, 1 unchecked' "$o"` | pass exit=0 | sha256:904b2bd0b2fb | 2026-12-01 | assay-verifier-app[bot] @ baea45615d12 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7967 run=feb47d12da21437e4e2f1c995880e8702d4443f33db9316bf2399c27869fe5d6 source=baea45615d12e589746ca286ee9538ef880f5c1f brief=docs/streams/desk-tools/brief-55-adopt-parity-checked-prune-mutation-selection.md model=claude-opus-5-5 tier=strong

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: go test -run ^TestCoverSelector exit 0 in the container, and the log carries "--- PASS: TestCoverSelectorEndToEnd". Supplemental host observation, no acceptance credit: the same go test on the darwin host (macOS TMPDIR reached through the /var symlink) exits 0 with TestCoverSelectorEndToEnd and all three TestCoverSelectorRootSpellings subtests (relative-root, symlinked-root, abs-file-via-link) passing, 05:22:45Z to 05:22:57Z.
- Row 2, pass: go test -run ^TestSelect exit 0, and the log carries both "--- PASS: TestSelectCarriesSkip" and "--- PASS: TestSelectSubsetRedOnPristine".
- Row 3, pass: exit 0 after about 78 minutes. The classic -j 2 sweep and the -select -j 2 sweep of the prune manifest gave identical per-mutant verdict lists (diff -u empty), and both outputs carry "Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate."
- Row 4, pass: HEAD equals DELIVERY_HEAD, DELIVERY_BASE is its ancestor, the brief carries no follow-up line, and the consumers run reports "summary: 1 corroborated, 0 disproved, 1 unchecked".

Discarded attempt, kept for the record: the first container bracket (03:58:26Z to 03:59:25Z, same image, same flags without a GOCACHE setting) recorded rows 1 and 2 fail exit=1 with an empty output hash. The admitted row environment sets GOCACHE to the user cache dir when it is unset, which in the read-only container is /root/.cache/go-build. A supplemental probe in the same image reproduced it: "failed to initialize build cache at /root/.cache/go-build: mkdir /root/.cache: read-only file system". That bracket was discarded as an environment fault and re-run with a writable GOCACHE under /tmp; no row command changed. No open medici-finance/assay issue has this cause as its subject.

Credit: statusgen verifyrun --bracket-digest --credit --source baea45615d12e589746ca286ee9538ef880f5c1f printed credit=not-credited for the container witness (stderr: the attestation names the brief path, not the out-of-home witness copy). For the host witness it printed no credit line (it carries no Admission-Bracket line, exit 2).

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff afc01d2f9a24 to 0ed3429957c4 in tools/desk/cmd/muhar/selection.go and tools/desk/cmd/deskwt/prune-mutations.json, plus the muhar README parity record. Literals introduced or relied on: select.always = [] @ tools/desk/cmd/deskwt/prune-mutations.json:342; the modelled filter flags "-run" and "-skip" @ tools/desk/cmd/muhar/selection.go:176; the subtest separator "/" refusal @ selection.go:193; the carried form "-skip="+val @ selection.go:204; the containment test rel != ".." and the "../" prefix @ selection.go:408; the -skip filter on -test.list output @ selection.go:491; filepath.EvalSymlinks in canonicalDir @ selection.go:738; the row 3 total of 55. Ranked by what breaks if wrong: nothing here is irreversible, and the selected lane is not adopted for this manifest (classic stays its lane), so a wrong value can at worst mislead a later adoption decision. Ranked first are the values that decide which tests a narrowed run executes.

- RISK-VALUE: DERIVED — select.always = [] @ tools/desk/cmd/deskwt/prune-mutations.json:342 — The muhar README says always is only for tests that catch a mutant without executing the mutated function, and to leave it empty when none exists. Row 3 at this source shows the selected lane's per-mutant verdicts equal the classic lane's for all 55 mutants, so no such test is needed; an empty list and an absent block leave the selector with no always-run names (README, parity record), so the block is inert.
- RISK-VALUE: DERIVED — -skip handling @ tools/desk/cmd/muhar/selection.go:204 and :491 — go test's -test.list applies the list pattern but not -skip, so a skip-matched name would otherwise be attributed and run alone, which the full command never does. Dropping those names and carrying -skip unchanged keeps every narrowed command a subset of the full one. Row 2 (TestSelectCarriesSkip) shows the carried -skip.
- RISK-VALUE: DERIVED — subtest separator "/" @ tools/desk/cmd/muhar/selection.go:193 — go test splits -run and -skip on "/" into per-level patterns, and selection models top-level test names only, so any pattern containing "/" is refused rather than mis-modelled. The refusal is conservative: it can reject a pattern it could have handled, never accept one it cannot.
- RISK-VALUE: DERIVED — rel != ".." and the "../" prefix @ tools/desk/cmd/muhar/selection.go:408 — filepath.Rel spells a directory outside the root as ".." or "../…", so this test admits exactly the directories under the root (a name such as "..x" stays inside) and leaves outside directories in their canonical absolute spelling. Row 1 (TestCoverSelectorRootSpellings, all three spellings) shows the files are instrumented.
- RISK-VALUE: DERIVED — Totals 55 in Verify row 3 — prune-mutations.json carries exactly 55 entries in mutations (the control is separate), so "55 caught, 0 NOT CAUGHT, 0 could-not-mutate" means every mutant was caught in both lanes.

**VERIFY: PASS** — 4/4 rows pass at baea45615d12. Rows 1 and 2 ran in the closed container-netns bracket (verdict=match). Rows 3 and 4 ran on the host. gate: model, risk all no, not irreversible.

### Independent verification — 2026-12-03 (source 3cc6967ba3da)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main 3cc6967ba3daa2abefce10f94aa99440555a42cb. Delivery: PR #7860, merge 0ed3429957c4 (first parent afc01d2f9a24), an ancestor of the source. Since the earlier pass at baea45615d12, tools/desk/cmd/muhar gained new direct-build code and tests and tools/desk/cmd/deskwt changed; selection.go and prune-mutations.json are byte-identical to the delivery merge, and every row below ran again at this source. Admitted by deskdispatch --check-verifier (rc 0, tool v1.0.97, darwin-arm64) before any row, again before the final bracket, and at each bracket open and close; the home stayed clean, ignored files included, until this Evidence edit.

Host witness (rows 3 and 4, class check, statusgen verifyrun --rows 3,4 --dry-run --timeout 180m, 05:39:23Z to 06:55:31Z; row 3 is the two full mutation sweeps and row 4 reads git history, so both ran on the host with a fresh per-row HOME and TMPDIR, a build cache and module cache outside the home, GOPROXY=off and GOFLAGS=-mod=readonly; DELIVERY_HEAD=3cc6967ba3daa2abefce10f94aa99440555a42cb and DELIVERY_BASE=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff; bytes as emitted):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 3 | `cd tools/desk && D=$(mktemp -d "${TMPDIR:-/tmp}/dt55.XXXXXX") && go run ./cmd/muhar -j 2 -spec cmd/deskwt/prune-mutations.json > "$D/classic.out" && go run ./cmd/muhar -j 2 -select -spec cmd/deskwt/prune-mutations.json > "$D/selected.out" && grep '^  [A-Z]' "$D/classic.out" \| sed -E 's/  \([^)]*\)$//' > "$D/classic.verdicts" && grep '^  [A-Z]' "$D/selected.out" \| sed -E 's/  \([^)]*\)$//' > "$D/selected.verdicts" && diff -u "$D/classic.verdicts" "$D/selected.verdicts" && grep -F 'Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate.' "$D/classic.out" && grep -F 'Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate.' "$D/selected.out"` | pass exit=0 | sha256:be9f0a541379 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `test -n "${DELIVERY_HEAD:-}" && test -n "${DELIVERY_BASE:-}" && test "$(git rev-parse HEAD)" = "$DELIVERY_HEAD" && git merge-base --is-ancestor "$DELIVERY_BASE" "$DELIVERY_HEAD" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-55-adopt-parity-checked-prune-mutation-selection.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/55 --base "$DELIVERY_BASE" > "$o" 2>&1 && grep -F -e 'summary: 1 corroborated, 0 disproved, 1 unchecked' "$o"` | pass exit=0 | sha256:904b2bd0b2fb | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8203 run=c406e3a54dfdabd41447f81c0c68aa08d3ba07585038be01f68ff0a179cac9c6 source=3cc6967ba3daa2abefce10f94aa99440555a42cb brief=docs/streams/desk-tools/brief-55-adopt-parity-checked-prune-mutation-selection.md model=claude-opus-5-5 tier=strong

Container witness (rows 1 and 2, class check:ci, closed admission bracket, in the release-pinned verify-runner v1.0.97 index digest sha256:06f160b2470a run natively as linux/arm64 with no platform override; module cache from a fresh empty directory, mounted read-only; roster copy, home, git common dir and receipt mounted read-only; --network none, --read-only, all capabilities dropped, no-new-privileges, host uid, --tmpfs /tmp:exec, HOME=/tmp/home, GOCACHE=/tmp/gocache, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly; bracket-digest verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1; opened 06:56:18Z, closed 06:57:25Z; bytes as emitted):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt55-cover.XXXXXX") && go test ./cmd/muhar -run '^TestCoverSelector' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestCoverSelectorEndToEnd ' "$L"` | pass exit=0 sandbox=container-netns | sha256:0fec04c16af7 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt55-select.XXXXXX") && go test ./cmd/muhar -run '^TestSelect' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestSelectCarriesSkip ' "$L" && grep -F -- '--- PASS: TestSelectSubsetRedOnPristine ' "$L"` | pass exit=0 sandbox=container-netns | sha256:487bee45a90d | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:314960a6e7c2a78f836a91bef9fe64ffef16b80593a3d12c0962af06b19a812c
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8203 run=c406e3a54dfdabd41447f81c0c68aa08d3ba07585038be01f68ff0a179cac9c6 source=3cc6967ba3daa2abefce10f94aa99440555a42cb brief=docs/streams/desk-tools/brief-55-adopt-parity-checked-prune-mutation-selection.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c406e3a54dfdabd41447f81c0c68aa08d3ba07585038be01f68ff0a179cac9c6 source=3cc6967ba3daa2abefce10f94aa99440555a42cb tree=sha256:314960a6e7c2a78f836a91bef9fe64ffef16b80593a3d12c0962af06b19a812c witness=sha256:8117af766502e25eda56f9c5abcb5f601d4077844cab5ede923d33562aec7d0a opened=2026-12-03T06:56:18Z closed=2026-12-03T06:57:25Z before=receipt after=check-verifier

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: go test -run ^TestCoverSelector exit 0 in the container, and the log carries "--- PASS: TestCoverSelectorEndToEnd".
- Row 2, pass: go test -run ^TestSelect exit 0 in the container, and the log carries both "--- PASS: TestSelectCarriesSkip" and "--- PASS: TestSelectSubsetRedOnPristine".
- Row 3, pass: exit 0 after about 76 minutes. The classic -j 2 sweep (about 43 minutes) and the -select -j 2 sweep (about 33 minutes) of the prune manifest gave identical per-mutant verdict lists (diff -u empty), and both outputs carry "Totals: 55 caught, 0 NOT CAUGHT, 0 could-not-mutate."
- Row 4, pass: HEAD equals DELIVERY_HEAD, DELIVERY_BASE is its ancestor, the brief carries no follow-up line, and the consumers run reports "summary: 1 corroborated, 0 disproved, 1 unchecked".

Superseded attempt, kept for the record: an earlier closed bracket for rows 1 and 2 in the same image with the same flags (opened 05:36:22Z, closed 05:38:24Z, verdict=match) passed both rows. It was superseded by the bracket above so that the bracketed container run is the last attempt of this dispatch; no row command or flag changed between them.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff afc01d2f9a24 to 0ed3429957c4 in tools/desk/cmd/muhar/selection.go and tools/desk/cmd/deskwt/prune-mutations.json, plus the muhar README parity record; both code files are unchanged from the delivery merge to this source, so the line numbers below hold at 3cc6967ba3da. Literals introduced or relied on: select.always = [] @ tools/desk/cmd/deskwt/prune-mutations.json:342; the modelled filter flags "-run" and "-skip" @ tools/desk/cmd/muhar/selection.go:176; the subtest separator "/" refusal @ selection.go:193; the carried form "-skip="+val @ selection.go:204; the containment test rel != ".." and the "../" prefix @ selection.go:408; the -skip filter on -test.list output @ selection.go:491; filepath.EvalSymlinks in canonicalDir @ selection.go:738; the row 3 total of 55. Ranked by what breaks if wrong: nothing here is irreversible, and the selected lane is not adopted for this manifest (classic stays its lane), so a wrong value can at worst mislead a later adoption decision. Ranked first are the values that decide which tests a narrowed run executes.

- RISK-VALUE: DERIVED — select.always = [] @ tools/desk/cmd/deskwt/prune-mutations.json:342 — The muhar README says always is only for tests that catch a mutant without executing the mutated function, and to leave it empty when none exists. Row 3 at this source shows the selected lane's per-mutant verdicts equal the classic lane's for all 55 mutants, so no such test is needed, and an empty list adds no always-run names, so the block is inert.
- RISK-VALUE: DERIVED — "-skip="+val @ tools/desk/cmd/muhar/selection.go:204 and the skip.MatchString filter @ selection.go:491 — go test's -test.list applies the list pattern but not -skip, so a skip-matched name would otherwise be attributed and run alone, which the full command never does. Dropping those names and carrying -skip unchanged keeps every narrowed command a subset of the full one. Row 2 (TestSelectCarriesSkip) shows the carried -skip.
- RISK-VALUE: DERIVED — subtest separator "/" @ tools/desk/cmd/muhar/selection.go:193 — go test splits -run and -skip on "/" into per-level patterns, and selection models top-level test names only, so any pattern containing "/" is refused rather than mis-modelled. The refusal is conservative: it can reject a pattern it could have handled, never accept one it cannot.
- RISK-VALUE: DERIVED — rel != ".." and the "../" prefix @ tools/desk/cmd/muhar/selection.go:408 — filepath.Rel spells a directory outside the root as ".." or "../…", so this test admits exactly the directories under the root (a name such as "..x" stays inside) and leaves outside directories in their canonical absolute spelling. Row 1 (TestCoverSelectorEndToEnd) shows the mutated files are instrumented.
- RISK-VALUE: DERIVED — Totals 55 in Verify row 3 — prune-mutations.json carries exactly 55 entries in mutations (the control is separate), so "55 caught, 0 NOT CAUGHT, 0 could-not-mutate" means every mutant was caught in both lanes.

**VERIFY: PASS** — 4/4 rows pass at 3cc6967ba3da. Rows 1 and 2 ran in the closed container-netns bracket (verdict=match). Rows 3 and 4 ran on the host. gate: model, risk all no, not irreversible.

## Failure map
- Selection silently instruments nothing: row 1 fails, because `TestCoverSelectorRootSpellings` and `TestCoverSelectorEndToEnd` require the mutated files to be instrumented rather than falling back to a deceptively green full run. The former row 5, which required every mutant of this manifest to narrow, is dropped by the re-scope: 5 mutants outside any function body run the full command by design.
- The skip flag disappears during narrowing: row 2 fails.
- Shared state or ordering changes a verdict: row 3's per-mutant diff fails; totals alone are insufficient.
- A consumer is left routed to this brief, or a routing contradicts the delivery diff: row 4 fails.
- A speed improvement removes the independent broad control: review rejects any change that removes or replaces row 11's classic invocation of this manifest. The selected lane is not adopted for this manifest; classic stays its lane.

## Review
Gate: model. Review the portability fix and every parity result; a faster selected run is not evidence by itself.
