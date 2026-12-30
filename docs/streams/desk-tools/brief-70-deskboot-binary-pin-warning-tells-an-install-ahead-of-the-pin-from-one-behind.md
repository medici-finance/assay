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
files:
    - tools/desk/internal/deskkit/releasetagorder.go
    - tools/desk/internal/deskkit/releasetagorder_test.go
    - tools/desk/cmd/deskboot/binarypin.go
    - tools/desk/cmd/deskboot/binarypin_test.go
    - changelog/deskboot-pin-direction.md
checks:
  - id: "1"
    class: ci
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && go test ./internal/deskkit/ -run ''^TestCompareReleaseTags$'' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e ''--- PASS: TestCompareReleaseTags '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'table cases: `v1.0.9 < v1.0.10`, `desk-tools/v1.0.41 == v1.0.41`, and `dev`, `v1.0.41+hotfix-0123456789ab`, `v1.0.41+build.7`, `v01.0.0` and empty all `ok == false`. Red at base: the test does not exist'
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && go test ./cmd/deskboot/ -run ''^TestBinaryPinWarnDirection$'' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e ''--- PASS: TestBinaryPinWarnDirection '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'with `deskkit.ReleaseTag` set above the pin, stderr has `ahead of this repo''s pin`, names the re-pin command and does not contain `install the pinned release`. Below the pin it has `lag the pin`. At the pin it prints no WARN. With a malformed own tag it prints the neutral line. Red at base: the test does not exist. Mutation: swap the ahead and behind branches, and the test must fail'
  - id: "3"
    class: ci
    tags: [neighbour]
    run: 'cd tools/desk && go vet ./cmd/deskboot/ ./internal/deskkit/ && L=$(mktemp) && trap ''rm -f "$L"'' 0 && go test ./cmd/deskboot/ -count=1 -v -timeout 900s > "$L" 2>&1 && ! grep -E -e ''^(--- )?FAIL'' "$L" && grep -F -e ''--- PASS: TestDeskbootHotfixReaders '' "$L" && grep -F -e ''--- PASS: TestBinaryPinWarnDirection '' "$L" && git diff --quiet "${DELIVERY_BASE:-origin/main}" "${DELIVERY_HEAD:-HEAD}" -- internal/deskkit/testdata/hotfix-readers.json'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'deskboot passes in full, `TestDeskbootHotfixReaders` and the new direction test included, and this brief''s delivery leaves the shared matrix untouched. The diff spans this brief''s delivery only (`DELIVERY_BASE` to `DELIVERY_HEAD`), so a later brief that adds its own reader, such as desk-tools/71, does not turn the row red. Red at base: the direction test does not exist'
  - id: "4"
    class: host
    tags: [flow, dereference]
    run: '! grep -q -e ''[:] follow-up '' docs/streams/desk-tools/brief-70-deskboot-binary-pin-warning-tells-an-install-ahead-of-the-pin-from-one-behind.md && o=$(mktemp) && statusgen --root . --consumers --brief desk-tools/70 --delivery 73e10c79a92673954d7ad686e9b32180bc1ca6cf --base de77bdcbc35eca3c7b9f40bfd04cf55ca85cdf7b > "$o" 2>&1; s=$?; tail -n 30 "$o"; test $s -eq 0 && grep -q -F -e ''0 disproved, 1 unchecked'' "$o"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the summary reads `0 disproved, 1 unchecked`. The one unchecked entry is the `out-of-scope` consumer, which the tool leaves to the reviewer. Red at base: the consumers still read follow-up'
  - id: F2
    class: model
    target: 'Does check 2 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 2: Mutation: swap the ahead and behind branches, and the test must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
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

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter; customer: yes, see `gate-why`). Reviewer records verdict + date in the stream README table.
