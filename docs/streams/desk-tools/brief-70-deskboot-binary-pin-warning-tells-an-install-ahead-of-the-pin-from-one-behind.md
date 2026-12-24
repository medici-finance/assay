---
brief: assay:assay:desk-tools:70
title: deskboot binary-pin warning tells an install ahead of the pin from one behind
why: >-
  Several cells on one machine share one desk-tools install. When one cell installs a newer
  release, every other cell's deskboot prints "the installed desk tools lag the pin; install the
  pinned release". That is the wrong direction: the install is ahead and the repo's pin is behind.
  Following the advice would mean installing an older release machine-wide. The warning should say
  which side is behind and name the right remedy for each.
wave: 1
depends: []
unblocks: ["desk-tools/71"]
effort: S
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: >-
  It adds a release-tag order to deskkit, the desk's own gate package, and changes a boot warning
  every adopter's desks print. A human confirms the order rejects every non-release tag and that
  the shared hotfix-reader verdicts do not change.
issues: [9460]
decision-issue: 9611
ruling: "https://github.com/medici-finance/assay/issues/9611#issuecomment-7973159606"
design: DR-desk-tools-70
schema: brief-v2
version: 3
authored: 2026-12-21 by a scoping session for issue 9460
sources:
  - "medici-finance/assay#9460 — item 2 of the catch-up proposal: a direction-aware boot warning"
  - "tools/desk/cmd/deskboot/binarypin.go (binaryPinCheck, ownTagVerdict, binaryPinWarnLag) and binarypin_test.go (TestDeskbootHotfixReaders), read at c21c198038"
  - "tools/desk/internal/deskkit/hotfix.go (SameReleaseTag: equality only, no order), version.go (ReleaseTag, IsHotfix), internal/deskkit/testdata/hotfix-readers.json (the deskboot verdicts refuse/pinned/warn), read at c21c198038"
  - "tools/desk/cmd/upgrade-assay/main.go cmpSemver — the only semver order in the desk tools today, private to that command"
  - freshness-checked 2026-12-21 @ c21c198038 (origin/main)
consumers:
  - "tools/desk/internal/deskkit/releasetagorder.go: fixed-here (new CompareReleaseTags)"
  - "tools/desk/cmd/deskboot/binarypin.go: fixed-here (binaryPinWarnLag splits ahead from behind)"
  - "tools/desk/cmd/upgrade-assay/main.go: out-of-scope (desk-tools/71 moves its private cmpSemver onto CompareReleaseTags and changes the ahead remedy to --to-installed)"
---

# Brief 70 — deskboot binary-pin warning tells an install ahead of the pin from one behind

## Dependencies

None. desk-tools/71 builds on the comparator added here and changes the remedy text once its
verb exists.

## Context

files:
- **add** `tools/desk/internal/deskkit/releasetagorder.go` (planned) — `CompareReleaseTags`
- **add** `tools/desk/internal/deskkit/releasetagorder_test.go` (planned)
- `tools/desk/cmd/deskboot/binarypin.go` — `binaryPinWarnLag` (and its call in `binaryPinCheck`, which passes the pin root through)
- `tools/desk/cmd/deskboot/binarypin_test.go` — add `TestBinaryPinWarnDirection` (planned)
- **add** `changelog/deskboot-pin-direction.md` (planned)

facts:
- **The current code.** `ownTagVerdict(own, pin)` returns `refuse` for a hotfix-stamped deskboot,
  `pinned` when `deskkit.SameReleaseTag(own, pin)`, and `warn` for everything else.
  `binaryPinWarnLag(pin)` returns early when the pin or `deskkit.ReleaseTag` is empty or the
  verdict is not `warn`. Otherwise it prints one line whatever the direction: `the installed desk
  tools lag the pin; install the pinned release`.
- **ownTagVerdict is a shared contract.** `TestDeskbootHotfixReaders` checks it against
  `tools/desk/internal/deskkit/testdata/hotfix-readers.json`. Its three verdicts stay as they are, and the
  direction is decided inside `binaryPinWarnLag` only.
- **No order exists in deskkit.** `SameReleaseTag` strips a `<prefix>/` and tests equality.
  upgrade-assay's `cmpSemver` is private to that command.
- **The ahead remedy that works today** is `upgrade-assay --root <repo> --to <installed> --fetch`,
  which re-pins to a named umbrella. desk-tools/71 replaces it with `--to-installed`.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- The hotfix refusal and the matrix verdicts do not change. The ahead line never tells anyone to
  install, downgrade or re-run deskinstall.
- The step stays a WARN in both directions. It never blocks boot.

## Task
1. Add `deskkit.CompareReleaseTags(a, b string) (cmp int, ok bool)`. It strips one `<prefix>/` as
   `SameReleaseTag` does and accepts only a bare `vX.Y.Z` with no leading zeros. Anything else
   (empty, `dev`, a hotfix tag, build metadata, a malformed tag) returns `ok == false`.
2. In `binaryPinWarnLag`, keep the early returns. Then branch on `CompareReleaseTags(own, pin)`:
   - **ahead** (own > pin): `deskboot: WARN binary-pin: the installed desk tools are <own>, ahead
     of this repo's pin <pin> — the pin is behind the install; re-pin this repo to <own>
     (upgrade-assay --root <root> --to <own> --fetch), never reinstall the older release`.
   - **behind** (own < pin): the existing line, unchanged.
   - **cannot order** (`ok == false`): one neutral line saying the two tags differ and could not be
     ordered, naming both.
3. Add the changelog fragment.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./internal/deskkit/ -run '^TestCompareReleaseTags$' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e '--- PASS: TestCompareReleaseTags ' "$L" && ! grep -F -e '--- FAIL' "$L"` | exit 0; table cases: `v1.0.9 < v1.0.10`, `desk-tools/v1.0.41 == v1.0.41`, and `dev`, `v1.0.41+hotfix-0123456789ab`, `v1.0.41+build.7`, `v01.0.0` and empty all `ok == false`. Red at base: the test does not exist |
| 2 | check:ci +flow +mutation | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/deskboot/ -run '^TestBinaryPinWarnDirection$' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e '--- PASS: TestBinaryPinWarnDirection ' "$L" && ! grep -F -e '--- FAIL' "$L"` | exit 0; with `deskkit.ReleaseTag` set above the pin, stderr has `ahead of this repo's pin`, names the re-pin command and does not contain `install the pinned release`. Below the pin it has `lag the pin`. At the pin it prints no WARN. With a malformed own tag it prints the neutral line. Red at base: the test does not exist. Mutation: swap the ahead and behind branches, and the test must fail |
| 3 | check:ci +neighbour | `cd tools/desk && go vet ./cmd/deskboot/ ./internal/deskkit/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/deskboot/ -count=1 -v -timeout 900s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L" && grep -F -e '--- PASS: TestDeskbootHotfixReaders ' "$L" && grep -F -e '--- PASS: TestBinaryPinWarnDirection ' "$L" && git diff --quiet "${DELIVERY_BASE:-origin/main}" "${DELIVERY_HEAD:-HEAD}" -- internal/deskkit/testdata/hotfix-readers.json` | exit 0; deskboot passes in full, `TestDeskbootHotfixReaders` and the new direction test included, and this brief's delivery leaves the shared matrix untouched. The diff spans this brief's delivery only (`DELIVERY_BASE` to `DELIVERY_HEAD`), so a later brief that adds its own reader, such as desk-tools/71, does not turn the row red. Red at base: the direction test does not exist |
| 4 | check +flow +dereference | `test -n "${DELIVERY_HEAD:-}" && test -n "${DELIVERY_BASE:-}" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-70-deskboot-binary-pin-warning-tells-an-install-ahead-of-the-pin-from-one-behind.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/70 --delivery "$DELIVERY_HEAD" --base "$DELIVERY_BASE" > "$o" 2>&1 && grep -F -e '0 disproved, 1 unchecked' "$o"` | exit 0; the summary reads `0 disproved, 1 unchecked`. The one unchecked entry is the `out-of-scope` consumer, which the tool leaves to the reviewer. Red at base: the consumers still read follow-up |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

### Verification run 2026-12-23 (attestation medici-finance/assay#9711, source c3f8cd4786d7)

Host witness (row 4):

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 4 | `test -n "${DELIVERY_HEAD:-}" && test -n "${DELIVERY_BASE:-}" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-70-deskboot-binary-pin-warning-tells-an-install-ahead-of-the-pin-from-one-behind.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/70 --delivery "$DELIVERY_HEAD" --base "$DELIVERY_BASE" > "$o" 2>&1 && grep -F -e '0 disproved, 1 unchecked' "$o"` | pass exit=0 | sha256:dd10e2d7ea38 | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=de77bdcbc35e red rc=1 · head=c3f8cd4786d7 · delivering=73e10c79a926 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
Verification-Attestation: medici-finance/assay#9711 run=0e2ec1270351abe21d32209fcd788c35d0da0b76ccc6b91215ed5dd9a11f41ef source=c3f8cd4786d7979f691fabf70c72cfa617fdaff2 brief=docs/streams/desk-tools/brief-70-deskboot-binary-pin-warning-tells-an-install-ahead-of-the-pin-from-one-behind.md model=claude-opus-5-6 tier=strong

Container witness (rows 1-3):

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./internal/deskkit/ -run '^TestCompareReleaseTags$' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e '--- PASS: TestCompareReleaseTags ' "$L" && ! grep -F -e '--- FAIL' "$L"` | pass exit=0 sandbox=container-netns | sha256:73668537cade | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=de77bdcbc35e red rc=1 · head=c3f8cd4786d7 · delivering=73e10c79a926 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
| 2 | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/deskboot/ -run '^TestBinaryPinWarnDirection$' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e '--- PASS: TestBinaryPinWarnDirection ' "$L" && ! grep -F -e '--- FAIL' "$L"` | pass exit=0 sandbox=container-netns | sha256:99f8534774ca | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=de77bdcbc35e red rc=1 · head=c3f8cd4786d7 · delivering=73e10c79a926 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000002.log |
| 3 | `cd tools/desk && go vet ./cmd/deskboot/ ./internal/deskkit/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/deskboot/ -count=1 -v -timeout 900s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L" && grep -F -e '--- PASS: TestDeskbootHotfixReaders ' "$L" && grep -F -e '--- PASS: TestBinaryPinWarnDirection ' "$L" && git diff --quiet "${DELIVERY_BASE:-origin/main}" "${DELIVERY_HEAD:-HEAD}" -- internal/deskkit/testdata/hotfix-readers.json` | pass exit=0 sandbox=container-netns | sha256:aa7e5476d05d | 2026-12-23 | assay-verifier-app[bot] @ c3f8cd4786d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=de77bdcbc35e red rc=1 · head=c3f8cd4786d7 · delivering=73e10c79a926 output=sha256:a636606fdb8de4d24971f6a4ddc53c678607c7068a1fcbf5992eedd6cd1cf001 log=row-000003.log |
Tree-Digest: sha256:e7016a2dbff913cb3f007a3ead849c9227bc9334d90adbc0fc213fcc7d71b21a
Container-Image: sha256:46d119ca0f89a0a8d7e39dece9d9221432c951f4313608a2b64781fcbd356c68
Module-Cache: sha256:b83184721a50616a069d3e71b5f3abf9205a288293c88b463208035f28686b03
Verification-Attestation: medici-finance/assay#9711 run=0e2ec1270351abe21d32209fcd788c35d0da0b76ccc6b91215ed5dd9a11f41ef source=c3f8cd4786d7979f691fabf70c72cfa617fdaff2 brief=docs/streams/desk-tools/brief-70-deskboot-binary-pin-warning-tells-an-install-ahead-of-the-pin-from-one-behind.md model=claude-opus-5-6 tier=strong
Admission-Bracket: run=0e2ec1270351abe21d32209fcd788c35d0da0b76ccc6b91215ed5dd9a11f41ef source=c3f8cd4786d7979f691fabf70c72cfa617fdaff2 tree=sha256:e7016a2dbff913cb3f007a3ead849c9227bc9334d90adbc0fc213fcc7d71b21a witness=sha256:b4661b1f7ea020ef69df8238ce88bc9cd3c1ad164fc8ed78999bef9e118d7d83 opened=2026-12-23T20:01:55Z closed=2026-12-23T20:18:55Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Result: 4 of 4 rows pass at merged main c3f8cd4786d7, and all four are red at the delivery's first parent. Rows 1 to 3 ran in one closed container bracket with the network off, and `--bracket-digest` reports `verdict=match`. Row 4 ran on the host before that bracket opened.

Delivery inputs: `DELIVERY_HEAD` is 73e10c79a92673954d7ad686e9b32180bc1ca6cf (the merge of PR #9615) and `DELIVERY_BASE` is de77bdcbc35eca3c7b9f40bfd04cf55ca85cdf7b (its first parent). An admitted run passes these two names through to a row while each holds a full 40-hex commit id. For rows 1 to 3 they were set with `--env` on the container; for row 4 they were exported in the shell that started `statusgen verifyrun`. No Command was edited.

What row 3 compared: de77bdcbc35e against 73e10c79a926, on the shared hotfix-readers matrix only. The row prints nothing about its operands, so this rests on the documented pass-through and on both values being full commit ids. The same diff run by hand on the host with those two ids spelled out also exits 0, and the path is tracked, so the result is not an empty match.

Base reasons, read at de77bdcbc35e:

- Rows 1 and 2: neither test, nor `CompareReleaseTags`, exists there, so the PASS line is never printed.
- Row 3: the retained base log shows `--- PASS: TestDeskbootHotfixReaders` and nothing after it. The package builds and passes there, and the row stops at the missing direction test.
- Row 4: the first two consumer entries still name this brief as their route, which the row's third clause refuses. For releasetagorder.go the route reads "follow-up desk-tools/70 (this brief; new CompareReleaseTags)"; for binarypin.go it reads "follow-up desk-tools/70 (this brief; binaryPinWarnLag splits ahead from behind)".

Row 4 unchecked entry: the same `statusgen --consumers` command was read separately. Its summary is `2 corroborated, 0 disproved, 1 unchecked`. The unchecked one is upgrade-assay's main.go, declared out-of-scope for desk-tools/71. That brief (status todo) does carry the work: its Task moves the `cmpSemver` callers onto `CompareReleaseTags` and changes this ahead remedy to `--to-installed`, and its consumers name both files.

Mutation named in row 2, applied in a throwaway copy with a green baseline:

- Ahead and behind branches swapped: caught by TestBinaryPinWarnDirection subtests ahead, ahead_by_number, ahead_with_a_prefix and behind.

Mutations of my own, each applied alone in the same copy:

- Numbers ordered as plain text: caught by TestCompareReleaseTags (v1.0.9 against v1.0.10, and three more pairs) and by TestBinaryPinWarnDirection/ahead_by_number.
- Hotfix and build-metadata tags both accepted: caught by TestCompareReleaseTags and TestBinaryPinWarnDirection/malformed.
- Build metadata alone accepted: caught by the same two.
- Hotfix tag alone accepted: caught by TestCompareReleaseTags.
- Cannot-order line also says to install the pinned release: caught by TestBinaryPinWarnDirection/malformed.
- Cannot-order line also names upgrade-assay: caught by TestBinaryPinWarnDirection/malformed.
- `--fetch` dropped from the printed command: caught by the three ahead subtests.
- Cannot-order line also says to re-run deskinstall: SURVIVED. The test refuses two remedy wordings, not every one.
- Ahead line also says to re-run deskinstall: SURVIVED, for the same reason.

The two survivors are gaps in the test, not in the code: neither line on main contains such advice. No row's Expect names them.

By reading, on merged main:

- The delivery leaves the hotfix refusal and the three `ownTagVerdict` verdicts byte-identical; only a comment above the function changed.
- The step never blocks boot in any direction: `binaryPinWarnLag` returns nothing and only prints to stderr, and every direction subtest fails if the step returns an error.
- The ahead line tells nobody to install, downgrade or re-run deskinstall. It says to re-pin, and ends "never reinstall the older release".
- The printed command parses: upgrade-assay defines `--root`, `--to` and `--fetch`, and `--to` takes only a bare vX.Y.Z, which is why the line drops an artifact prefix. The command was not executed.

Later commits: this run covers the current code, which includes e379a99b46 (a test only) and 9c262074d5 (the printed repo path is now shell-quoted). An ordinary path prints as before, and no promised behaviour changed.

Direction-blind advice elsewhere: deskboard's drift and statusgen lines and the verifier pre-flight now choose the remedy by direction through `PinRemedy`. One place on main still does not: the by-hand drift check in the desk tools README tells the reader to re-run `sudo make desk-install` on any difference. The description text in the hotfix-readers matrix also still calls every deskboot warning an install lagging a re-pin.

RISK-VALUE: DERIVED — ahead and behind conditions = order > 0, order < 0 @ tools/desk/cmd/deskboot/binarypin.go:331 — the call is `CompareReleaseTags(own, pin)`, documented as +1 when the first argument is newer, so a positive order means the install is newer
RISK-VALUE: DERIVED — compared groups = 2 to 4 @ tools/desk/internal/deskkit/releasetagorder.go:21 — the pin grammar's group 1 is the optional artifact prefix and groups 2, 3 and 4 are X, Y and Z, most significant first
RISK-VALUE: DERIVED — refusal value = 0, false @ tools/desk/internal/deskkit/releasetagorder.go:17 — the grammar is anchored at both ends and forbids leading zeros, so every non-release tag lands here and the caller prints the neutral line

**VERIFY: PASS** — 4 of 4 rows pass at c3f8cd4786d7.

## Review
Gate: human (from frontmatter; customer: yes, see `gate-why`). Reviewer records verdict + date in the stream README table.
