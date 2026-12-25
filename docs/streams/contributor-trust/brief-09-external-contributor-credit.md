---
brief: assay:assay:contributor-trust:09
title: "External-contributor credit in release notes — the aggregator names the author a fork change came from"
why: >-
  The release aggregator lifts fragment BULLETS and nothing else, so a fix merged from a fork
  is credited nowhere in the changelog or the release notes unless the contributor thought to
  write their own handle into the bullet — and on the fork path they often cannot, because the
  fragment is landed on their behalf by a maintainer. The project asks outside contributors
  for issue-first discipline, a claims checklist and a verification statement; giving nothing
  back in the one artifact anybody reads is the cheapest possible way to look ungrateful. The
  authorship is already recorded in git and on the pull request; this brief just stops
  throwing it away at aggregate time.
wave: 1
depends: ["contributor-trust/02"]
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-12 by a contributor-trust authoring session
sources:
  - "tools/changelog/aggregate.py (287 lines, measured 2026-09-12) — the release-time engine. Subcommands `unreleased-bullets`, `highlights`, `roll`; `_parse_bullets` reads a fragment into (bucket, entry) pairs; the module is pure over the filesystem and makes no network call, a property `aggregate_test.sh` relies on."
  - "tools/changelog/aggregate_test.sh (110 lines) — the offline, network-free harness, with the AGG_IMPL indirection (`AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh` reds the fragment cases) that is this repository's established fail-first evidence pattern."
  - ".github/workflows/release.yml — the `CHANGELOG discipline — aggregate fragments and require highlights` step (`python3 tools/changelog/aggregate.py highlights changelog CHANGELOG.md`) and the later `write the aggregated section and clear fragments` step. Measured 2026-09-12: NO checkout in this workflow sets `fetch-depth`, so every job runs on the default shallow clone."
  - "changelog/README.md § 'Fragment by proxy (fork PRs)' and tools/changelog/README.md § the PR_NUMBER input — the existing proxy path for a fork pull request whose branch maintainers cannot push to."
  - "contributor-trust/02 = assay:assay:contributor-trust:02 (docs/streams/contributor-trust/brief-02-trust-tiers-and-ledger.md) — the identity resolver this brief asks 'is this author external?' through, rather than re-deriving the answer from the raw roster."
  - "freshness-checked 2026-09-12 @ 6d4d8f0a (origin/main plus this stream's authoring commit) — aggregate.py contains no author, credit, thanks or PR-number handling of any kind; the word 'credit' does not appear in tools/changelog/."
exec-tier: strong
exec-tier-why: >-
  (b) correctness is a cross-artifact argument — a resolver spanning the fragment file, git
  history whose depth the workflow controls, the forge's view of the pull request, and the
  identity predicate — and the failure that matters (crediting the wrong person, or a
  maintainer, in a published artifact) passes every happy-path test on a fixture.
consumers:
  - "tools/changelog/aggregate.py: follow-up contributor-trust/09 (this brief; the credits map input and the credits resolver subcommand)"
  - "tools/changelog/aggregate_test.sh: follow-up contributor-trust/09 (this brief; the three new cases and their fail-first evidence)"
  - ".github/workflows/release.yml: follow-up contributor-trust/09 (this brief; the aggregate step gains the credit resolution, and the release job's checkout gains the history depth the resolver needs)"
  - "changelog/README.md: follow-up contributor-trust/09 (this brief; one sentence on the proxy recipe, and the opt-out marker)"
  - "tools/changelog/README.md: follow-up contributor-trust/09 (this brief; the credits map's shape and its three states)"
  - "tools/changelog/check.sh: out-of-scope (the PR-gate check decides whether a fragment EXISTS for a pull request; credit is an aggregate-time concern and the gate's verdict is unchanged — a fragment with no credit is exactly as valid as one with)"
  - "CHANGELOG.md sections already published: out-of-scope (forward-only by construction; a released section is a record of what was said at the time and is never rewritten to add a credit)"
version: 4
---

# Brief 09 — External-contributor credit in release notes

## Context

files:
- `tools/changelog/aggregate.py` — a new `credits` subcommand (fragment directory in, a fragment-to-pull-request map out, resolved from git alone), and an optional `--credits <file>` on `highlights` and `roll` that appends the credit suffix to every bullet of a credited fragment. The module stays pure over the filesystem and makes no network call.
- `tools/changelog/aggregate_test.sh` — three new cases, plus the `AGG_IMPL` fail-first evidence the harness already supports.
- `.github/workflows/release.yml` — the aggregate step resolves the credits map and passes it to `highlights`; the same map is passed to `roll` in the write step so the changelog section and the release body agree. The release job's checkout gains the history depth the git half of the resolution needs.
- `changelog/README.md` — one sentence in the proxy recipe, and the opt-out marker.
- `tools/changelog/README.md` — the credits map's shape and its three states.
- `changelog/contributor-trust-credit.md` (new).

facts:
- Today `aggregate.py` lifts bullet TEXT and nothing else. It has no notion of an author, a
  pull request or a credit, and `aggregate_test.sh` is offline and network-free — a property
  the design must not break, because it is what makes the engine testable at all.
- The split that preserves that: the git half (fragment path → the commit that added it → its
  merge commit → the pull-request number from the merge-commit subject) is pure git and lives
  in `aggregate.py credits`. The forge half (pull-request number → author login, whether that
  identity is external, whether the body carries the opt-out marker) needs the forge and lives
  in the workflow step, which writes the resulting map to a file. `highlights` and `roll` only
  ever READ the map.
- "External" is answered by the identity resolver `contributor-trust/02` supplies — the same
  single answer to the same question the rest of the stream uses. An identity the roster knows
  (a maintainer, a role automation account) is never credited: the credit exists to name
  somebody the project does not already list.
- **Measured constraint:** no checkout in `release.yml` sets `fetch-depth`, so the release job
  runs on a default shallow clone, where `git log` over a fragment path cannot reach the
  commit that added it. The resolver is therefore inert until the checkout is deepened, and
  deepening it is part of this brief rather than an assumption about the runner.
- Three states, and the third is the safe one: a fragment whose pull request cannot be
  resolved, whose author cannot be read, or whose identity cannot be classified, gets NO
  credit and a named could-not-check line in the step log. Silence is the fail-closed
  direction here — a wrong name in a published release is worse than a missing one, and no
  release is ever refused for want of a credit.
- The credit suffix is a configured form, defaulting to ` — thanks @<login>`, appended to each
  of that fragment's bullets. Appended, never rewritten into the bullet's middle, so a
  multi-line highlight's continuation lines are untouched.
- **Opt-out:** a documented marker on its own line in the pull-request body suppresses the
  credit for that pull request. The forge half already reads the body to find the author, so
  the marker costs no extra call. An opted-out fragment is credited to nobody and is otherwise
  aggregated exactly as before.
- **Forward-only:** only the cut being prepared is affected. A `## <tag>` section already
  written to `CHANGELOG.md`, and any release already published, are never rewritten to add a
  credit.
- The forge half reads a pull request's author and body, so the changelog jobs need
  `pull-requests: read`. Measured 2026-09-12: `release.yml` carries NO `pull-requests` scope
  today at any level, so this is a new scope and not a widening of an existing one. It is
  READ-only, it adds no trigger, and it changes no existing permission — the release job's
  standing `contents: write` (it pushes the tag) is untouched and is a separate concern.
- Risk answers against the declared paths: `.github/workflows/release.yml` is a release-path
  trigger and all four answers are nevertheless `no`. The change adds reads (history depth, a
  read-only pull-requests scope, an author lookup) and appends a string to text the step
  already emits. It grants nothing, authorizes nothing, changes no trigger and adds no write
  scope or artifact. Its worst failure is a wrong or missing name in release prose, which the
  forward-only rule bounds to one cut.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Keep `aggregate.py` pure: no network call from the module, so `aggregate_test.sh` stays
  offline. Anything needing the forge belongs to the workflow step.
- Never rewrite a published `CHANGELOG.md` section or an existing release body.
- Name no real external account anywhere — in the code, the fixtures, the tests or the
  documentation. Every example uses an invented login.
- A credit must never be able to fail a release. If resolution fails for every fragment, the
  cut proceeds uncredited.

## Task

1. `aggregate.py credits <fragment-dir>`: for each fragment, resolve the adding commit, its
   merge commit and the pull-request number from the merge-commit subject; emit a map, with an
   explicit unresolved marker per fragment rather than an omission, so a reader can tell "no
   pull request found" from "not looked at".
2. `--credits <file>` on `highlights` and `roll`: append the configured suffix to each bullet
   of a credited fragment. Unknown or unresolved entries append nothing.
3. `release.yml`: resolve the map (git half, then the forge half with the identity predicate
   and the opt-out marker), pass it to both the aggregate step and the write step, deepen the
   release job's checkout enough for the git half to reach the fragment's adding commit, and
   add `pull-requests: read` to the changelog jobs so the forge half can read a pull request's
   author and body. Read-only: add no `pull-requests: write`, and change no existing
   permission. Log a named could-not-check line per unresolved fragment.
4. `aggregate_test.sh`: the three cases in the Verify table, written to run against
   `AGG_IMPL=testdata/old-aggregate.py` as the committed fail-first evidence.
5. The sentence in the proxy recipe (the aggregator credits an external author automatically,
   so a proxy fragment need not carry a hand-written credit), the opt-out marker's
   documentation, and the credits-map shape in the tools README. Plus the changelog fragment.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect | Class |
|---|---------|--------|-------|
| 1 | `cd tools/changelog && if grep -q -e 'C5 credits resolves' aggregate_test.sh; then ./aggregate_test.sh; rc=$?; echo rc=$rc; exit $rc; else exit 3; fi` | output contains `rc=0`; output does not contain `FAIL` | check |
| 2 | `cd tools/changelog && if grep -q -e 'C1 external-authored' aggregate_test.sh; then AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; rc=$?; echo rc=$rc; test "$rc" != 0; else exit 3; fi` | output does not contain `rc=0`; output contains `FAIL` (the committed fail-first evidence: the new credit cases red against the retired engine) | check +mutation |
| 3 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C1 ' <<<"$out"` | exit 0; output contains `C1` and `thanks` (an external-authored fragment's bullets carry the credit) | check |
| 4 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C2 ' <<<"$out"` | exit 0; output contains `C2` (a roster-authored fragment gets no credit: the negative control) | check +mutation |
| 5 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C3 ' <<<"$out"` | exit 0; output contains `C3` (the opt-out marker suppresses the credit) | check +mutation |
| 6 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C4 ' <<<"$out"` | exit 0; output contains `C4` (an unresolvable fragment aggregates uncredited and the run still exits 0: a credit never fails a cut) | check +mutation |
| 7 | `cd tools/changelog && out=$(python3 aggregate.py highlights testdata-none CHANGELOG-none --credits testdata-none.map 2>&1); rc=$?; case $out in *'nothing to aggregate'*) echo "rc=$rc"; test "$rc" = 2 ;; *) echo "rc=other:$rc"; exit 1 ;; esac` | output contains `rc=2` (positive control: the existing empty-fragments refusal is unchanged) | check +neighbour |
| 8 | `cd tools/changelog && git -C ../.. grep -q -e '_resolve_fragment_pr' -- tools/changelog/aggregate.py && git -C ../.. grep -h -c 'import ' -- tools/changelog/aggregate.py` | exit 0; output is `3` or fewer (the module gained no network or forge import; it still stands on os, re and sys) | check +dereference |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | exit 0; at least one matching line (the release job's checkout is deep enough for the git half to resolve a fragment's adding commit) | check +dereference |
| 10 | `grep -n -i 'need not credit the contributor by hand' changelog/README.md` | exit 0; at least one matching line (the proxy recipe says the aggregator credits an external author automatically) | check |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | exit 0; at least one matching line from each | check |
| 12 | `cd tools/changelog && ./check_test.sh && python3 aggregate.py credits testdata-none >/dev/null; rc=$?; echo rc=$rc; exit $rc` | output contains `rc=0` (neighbour: the PR-gate check's own suite is untouched by the aggregate-time change) | check +neighbour |
| 13 | `cd tools/changelog && test -x testdata/make-credits-fixture.sh && ./testdata/make-credits-fixture.sh >/dev/null && out=$(python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1) && printf '%s\n' "$out" && grep -q -E '^never-merged[.]md[[:space:]]+unresolved$' <<<"$out"` | exit 0; output contains `unresolved` (a fragment with no merge commit reports an explicit unresolved marker, not an omission) | check +flow |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | exit 0; at least one matching line (the forge half can read a pull request's author and body) | check +dereference |
| 15 | `if git -C . grep -q 'pull-requests: read' -- .github/workflows/release.yml; then git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml; else exit 3; fi` | exit 1; no matching line (negative control: the pull-requests scope added is READ-only. The release job already carries `contents: write` to push the tag; that is unchanged and is not what this row is about) | check +mutation |
| 16 | `o=$(mktemp) && statusgen --root . --consumers --brief contributor-trust/09 --delivery c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d > "$o" 2>&1; s=$?; grep -e '^summary: ' -e DISPROVED -e COULD-NOT "$o"; test $s -eq 0 && grep -q -E -e '^summary: [1-9][0-9]* corroborated, 0 disproved' "$o"` | exit 0; the summary line reads at least one corroborated and 0 disproved | check |

Pre-mortem to detection map. "The credit lands on the wrong person because the merge-commit
subject's pull-request number is parsed loosely" is caught by row 13's explicit unresolved
marker plus row 4's negative control — a resolution that cannot be made confidently produces
no name at all. "A maintainer or a role automation account is thanked in the release notes" is
caught by row 4. "The opt-out is documented but not wired" is caught by rows 5 and 11. "A
failed resolution fails the release, so an unrelated forge outage blocks a cut" is caught by
rows 6 and 7. "Somebody adds a forge API call inside `aggregate.py` and the offline test
silently starts needing the network" is caught by row 8. "The resolver ships but is inert on
the shallow clone the release job actually runs on, so nobody is ever credited and nothing
reports it" is caught by row 9 — the exact failure the measured `fetch-depth` fact exists to
prevent. "The pull-requests scope is widened from read to write while nobody is looking, so a release-note nicety carries a credential that can alter pull requests" is caught by rows 14 and 15, which assert the scope that is there and the scope that must not be. "Published releases are rewritten to backfill credits" — no row; forward-only is a
property of what the change does not do, and a check cannot prove a negative here. The
reviewer confirms `roll` writes only the section for the tag being cut, as it does today.
"The credit wording reads as grudging or as over-familiar" — no row; wording is the review
gate's judgement, and the form is configurable precisely so an adopter can change it.

## Acceptance amendment — 2026-12-25 (version 4)

Version 4 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 16 (Command+Expect).** Pinned to the delivery commit and its parent, because without them the tool compares with a moving base; it attests the delivery itself so it cannot fail on the old code.

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

### Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 3cea6aa621ec (rows 1 to 15 pass; row 16 could-not-check as written)

Verification-Attestation: medici-finance/assay#3843 run=6f1180d3dfc608c1fc2145ed195e0f6bd8f8135eb24a7ac100cb8b8a1e3c20d0 source=3cea6aa621ec0364fb7a6cbd1196141829ba6c4c brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d

Fresh non-implementer pass on merged main 3cea6aa621ec, admitted by the dispatcher check (exit 0, binding above). The re-derivation reports 16 rows, 0 author-added, and the Verify table is unchanged between the delivery's parent a906f6200ed1 and this commit (only the Context files list was re-wrapped). The work landed in three first-parent commits: c856fec8136b (#941, engine, tests, docs, identity helper), cc4f9e22 (#949, the release workflow wiring) and 95898d14d90c (#980, the resolver follow-up). The marker above names #941 as the delivery. All rows ran on darwin with KUBECONFIG=/dev/null, statusgen v1.0.54, and each run left the home tree clean. Logs were kept in a scratch directory outside the home.

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 1 | `cd tools/changelog && ./aggregate_test.sh; echo rc=$?` | rc=0, no FAIL | pass: `aggregate_test: 14 passed, 0 failed` then `rc=0`; zero FAIL lines | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | `cd tools/changelog && AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; echo rc=$?` | no rc=0, contains FAIL | pass: `aggregate_test: 3 passed, 11 failed` then `rc=1`; 11 FAIL lines, with C3, C4, C5, C6 and C7 among the failing cases | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | exit 0, contains C1 and thanks | pass: exit 0; `ok   - C1 external-authored fragment: bullets carry the 'thanks @<login>' credit` | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | exit 0, contains C2 | pass: exit 0; `ok   - C2 roster-authored fragment is NOT credited (negative control)` and `ok   - C2b an unlisted [bot] login is never credited`. Mutation: the same case reds against the retired engine (row 2) | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | exit 0, contains C3 | pass: exit 0; `ok   - C3 the opt-out marker suppresses the credit`. Mutation: C3 is FAIL against the retired engine (row 2) | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 6 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | exit 0, contains C4 | pass: exit 0; `ok   - C4 unresolvable fragment aggregates uncredited, exit 0`. Mutation: C4 is FAIL against the retired engine (row 2) | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 7 | `cd tools/changelog && python3 aggregate.py highlights testdata-none CHANGELOG-none 2>&1; echo rc=$?` | contains rc=2 | pass: `changelog: nothing to aggregate — no fragment files under the changelog/ directory and no residual '## Unreleased' bullets.` then `rc=2` | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 8 | `cd tools/changelog && git -C ../.. grep -n -c 'import ' -- tools/changelog/aggregate.py` | exit 0, count 3 or fewer | pass: exit 0; `tools/changelog/aggregate.py:3`. Dereferenced by hand: the three lines are `import os`, `import re`, `import sys` (lines 75 to 77); there is no from-import, importlib or dunder-import. Git is reached through os.popen with every interpolated value single-quoted by the module's own quoting helper | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | exit 0, at least one line | pass: exit 0; three lines, release.yml lines 886, 1509 and 1824, each `fetch-depth: 0`. Line 886 carries the contributor-trust/09 comment explaining the shallow-clone failure it prevents | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 10 | `grep -n -i 'thanks' changelog/README.md` | exit 0, at least one line | pass: exit 0; line 89 names the appended ` — thanks @<login>` suffix for an external author | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | exit 0, a line from each file | pass: exit 0; changelog README line 110 (`**Opt-out.** A contributor who would rather not be named ...`) and tools/changelog README lines 266, 271, 281, 284 and 296 | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 12 | `cd tools/changelog && ./check_test.sh; echo rc=$?` | contains rc=0 | pass: `check_test: 23 passed, 0 failed` then `rc=0` | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 13 | `cd tools/changelog && python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1` | exit 0, contains unresolved | pass: exit 0; four lines: merged-via-merge-commit.md 4242, merged-via-squash.md 4343, never-merged.md `unresolved`, squash-then-unrelated-merge.md 5151 | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | exit 0, at least one line | pass: exit 0; permission lines 133, 868 and 1814 plus two comment lines (958, 1897). Line 868 sits under the credit job's permissions with a READ-ONLY comment naming contributor-trust/09 | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 15 | `git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml` | exit 1, no line | pass: exit 1, no output | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | exit 0, no DISPROVED, no COULD-NOT-CHECK, contains corroborated | could-not-check exit=2: `--consumers: COULD-NOT-CHECK: assay:assay:contributor-trust:09 is not in the diff against 3cea6aa621ec..., and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery.` The command derives its pin only from a marker committed at HEAD, and before this Evidence lands none exists. It can be re-run as written once the marker above is on main | 2026-10-21 | assay-verifier-app[bot] @ 3cea6aa621ec0364fb7a6cbd1196141829ba6c4c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Supplemental probes for row 16. These are diagnostics only and earn no acceptance credit for the row.
- (a) `statusgen --root . --consumers --brief assay:assay:contributor-trust:09 --delivery c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d` exits 0 with `summary: 5 corroborated, 0 disproved, 2 unchecked`. The two unchecked entries are the out-of-scope claims (check.sh and published CHANGELOG sections), which stay the reviewer's call.
- (b) The same pinning against 95898d14d90c and its parent gives the same summary.
- (c) In a throwaway clone outside the home, the row's exact command ran with HEAD equal to the clone's origin/main and the Verification-Table line above committed into this section. It exits 0 with `5 corroborated, 0 disproved, 2 unchecked`. So row 16 as written is expected to pass after this Evidence lands, but this run has not observed that.

Enumeration (risk-bearing values) over the delivery diff (#941), the workflow wiring (#949), the follow-up (#980) and the Deliverables:
- CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91
- UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95
- _MERGE_PR_RE = r"^Merge pull request #(\d+) " @ tools/changelog/aggregate.py:100
- _SQUASH_PR_RE = r"\(#(\d+)\)\s*$" @ tools/changelog/aggregate.py:101
- _LOGIN_RE repeat bound {0,38} @ tools/changelog/aggregate.py:106
- OPT_OUT_MARKER = '<!-- changelog-credit: no -->' @ tools/changelog/credit-identity.sh:46
- the bot-suffix and app-prefix patterns that never credit an App login @ tools/changelog/credit-identity.sh:116 and :117
- fetch-depth: 0 @ .github/workflows/release.yml:886, :1509 and :1824
- pull-requests: read @ .github/workflows/release.yml:868 and :1814
- curl --retry 3 @ .github/workflows/release.yml:963 and :1902 (the credit steps)

The brief's frontmatter says irreversible: no. Ranked by what breaks: the PR-number regexes and the roster/bot predicate decide WHO is named in published release prose. A wrong name can be corrected in the release body by an edit, but the changelog section is forward-only by policy, so these rank first. The login regex and the opt-out marker rank next. fetch-depth, the read scope, the suffix wording and the retry count are reversible operational knobs and rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = r"^Merge pull request #(\d+) " @ tools/changelog/aggregate.py:100 — this is GitHub's fixed merge-commit subject (`Merge pull request #N from owner/branch`). The match is anchored at the start and needs a space after the digits, so the number is the whole token. The squash form _SQUASH_PR_RE = r"\(#(\d+)\)\s*$" @ tools/changelog/aggregate.py:101 is anchored at the end, matching GitHub's default squash title `<title> (#N)`. Any other subject is unresolved and credits nobody, which is the brief's fail-closed direction. Fixture cases C5 to C7 and row 13 confirm the merge, squash, never-merged and later-unrelated-merge shapes.

RISK-VALUE: DERIVED — _LOGIN_RE bound {0,38} @ tools/changelog/aggregate.py:106 — one leading alphanumeric plus up to 38 more characters gives at most 39, which is GitHub's maximum login length. Hyphens must be single and internal, matching GitHub's login rules. A value outside that form is never rendered as a credit.

RISK-VALUE: NAMED, NOT DERIVED — OPT_OUT_MARKER = '<!-- changelog-credit: no -->' @ tools/changelog/credit-identity.sh:46 — an arbitrary documented token. It is correct as long as it matches the documentation (tools/changelog README line 296 documents it) and is matched as a whole line (`grep -qxF`, line 83). There is no first-principles value to derive. The roster/bot predicate at credit-identity.sh lines 94 to 123 depends on the operator's configured roster, so this run cannot evaluate it against a live roster. Test cases C2 and C2b cover its logic offline.

**VERIFY: BLOCKED** — 15 of 16 rows pass. Row 16 is could-not-check as written: the bare post-merge `--consumers --brief` derives its delivery only from a committed Verification-Table marker, and none was committed at 3cea6aa621ec. Supplemental probes show 0 disproved and 5 corroborated once it is pinned. Next actor: the desk lands this Evidence (with the marker), then a fresh verifier re-runs row 16 as written on main. Status stays `implemented`.

### Non-implementer verifier re-run — 2026-10-23, merged main 4b7568de01248b514f48493efea7734ce0149823

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#4187. Admission: `deskdispatch --check-verifier` admitted the run at the source above, with the home clean, before any row ran. The first check after the run refused, because the rows leave behind the suite's git-ignored fixture repository ("unattested worktree file" under tools/changelog/testdata/credits-fixture-repo). After that generated fixture was removed, the check admitted again with the same binding. The witness below comes from the installed `statusgen verifyrun` (release binary v1.0.56, not a build from this tree) on the host (darwin), offline (`KUBECONFIG=/dev/null`). Every row ran against this commit. This section supersedes the earlier hand-run section on this PR as the execution record; that section stays as it is.

Attempts, all disclosed: one `statusgen verifyrun --dry-run` invocation produced the witness table below (the table was printed, not written back, and is pasted here unchanged). The verifier then ran rows 1-3 and 7-16 once more by hand, at the same commit, to read their output against each Expect cell (rows 4-6 share row 3's command and its output); that pass earns no witness credit. Two supplemental probes, one for row 13 and one for row 16, are described below; neither discharges a row. Nothing was retried and no table was discarded.

- Rows 1-7 and 9-15 meet their Expect cells. Row 1: `aggregate_test: 14 passed, 0 failed`, then `rc=0`, and no `FAIL` line. Row 2 (fail-first, retired engine): `aggregate_test: 3 passed, 11 failed`, then `rc=1`, with `FAIL - C1` through `FAIL - C7` lines. Rows 3-6: exit 0, with `ok - C1 external-authored fragment: bullets carry the 'thanks @<login>' credit`, `ok - C2 roster-authored fragment is NOT credited (negative control)`, `ok - C3 the opt-out marker suppresses the credit` and `ok - C4 unresolvable fragment aggregates uncredited, exit 0`. Row 7: the empty-fragments refusal, then `rc=2`. Row 9: three `fetch-depth: 0` lines in the release workflow (lines 886, 1509 and 1824). Row 10: changelog README line 89 names the `thanks @<login>` credit. Row 11: changelog README line 110 and tools/changelog README lines 266, 271, 281, 284 and 296. Row 12: `check_test: 23 passed, 0 failed`, then `rc=0`. Row 13: exit 0, with the line `never-merged.md` then a tab then `unresolved`. Row 14: `pull-requests: read` at release workflow lines 133, 868 and 1814 (plus two comment lines). Row 15: exit 1, no output.
- Row 13 depends on row order. Its fixture repository is built by the suite in rows 1-6 and is git-ignored. The witness hash for row 13 (9d69237515e7) matches the four-line output the verifier read by hand on the built fixture, so the witnessed run read the real fixture. On a clean tree, with the fixture removed, the same command alone prints only `testdata/credits-fixture-repo/changelog` then `unresolved` and exits 0 (output hash 69bfacbd63d1). That meets the Expect cell's words without testing anything, so a standalone run of row 13 is not a discriminating witness. This is advisory: row 13's credit here rests on the in-order witness. The fixture the rows built was removed from the home after the run, so the home is back at its attested state for landing.
- Row 8 is a check-definition mismatch, not a code failure. `git grep -n -c` on a named path prints `tools/changelog/aggregate.py:3`. The import count is 3 (os, re, sys at aggregate.py lines 75-77), so the stated purpose holds: no network or forge import. But no output line is the bare `3` the Expect cell asks for, and the installed witness records `fail exit=0` ("no output line equals 3"). The row cannot pass its witness as written. It needs a reviewed definition repair, for example `git grep -h -c`, which prints the count alone. This pass does not replace the command. The row gets no acceptance credit, and no implementation bug is claimed.
- Row 16 exits 2. The output is `COULD-NOT-CHECK: assay:assay:contributor-trust:09 is not in the diff against 4b7568de01248b514f48493efea7734ce0149823, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery`. This is the post-merge `--consumers --brief` class with no `--base` (#1915). Supplemental probe, no credit: `statusgen --root . --consumers --brief assay:assay:contributor-trust:09 --delivery c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d` (the #941 merge and its first parent) exits 0 with `summary: 5 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing`.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/changelog && ./aggregate_test.sh; echo rc=$?` | pass exit=0 | sha256:a08856c967fe | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/changelog && AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; echo rc=$?` | pass exit=0 | sha256:0d6c992bf00b | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:f7a549113b38 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:f7a549113b38 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:f7a549113b38 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:f7a549113b38 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/changelog && python3 aggregate.py highlights testdata-none CHANGELOG-none 2>&1; echo rc=$?` | pass exit=0 | sha256:4b99d8c85889 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/changelog && git -C ../.. grep -n -c 'import ' -- tools/changelog/aggregate.py` | fail exit=0 | sha256:8cd12913a8fe | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:b0b7da998f02 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -n -i 'thanks' changelog/README.md` | pass exit=0 | sha256:bba28cf1d3ae | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:872ea634c095 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/changelog && ./check_test.sh; echo rc=$?` | pass exit=0 | sha256:35cf6117b62a | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/changelog && python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1` | pass exit=0 | sha256:9d69237515e7 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:378e0da216e4 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 15 | `git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml` | pass exit=1 | sha256:e3b0c44298fc | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | fail exit=2 | sha256:0bd2e16412c7 | 2026-10-23 | assay-verifier-app[bot] @ 4b7568de0124 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4187 run=7571a06362b9cf9592ddf85bacdd78df39d8a09e20a7481b71bc592d16574f22 source=4b7568de01248b514f48493efea7734ce0149823 brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at 4b7568de0124. The frontmatter answers `no` to every risk question, including irreversible. The work arrived in #941 (aggregator, resolver, docs) and #949 (release workflow). Each literal those changes introduced that is still on main:

1. pull-requests = read @ .github/workflows/release.yml:868 (release job) and :1814 (CHANGELOG roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106.
5. fetch-depth = 0 @ .github/workflows/release.yml:886 and :1824.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46.
7. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95.
8. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91.

Ranking. A published release body that thanks the wrong person is the hardest of these to undo. It ranks entries 2-4 first, then entry 1 (a widened scope is a credential exposure while it lasts), then 5 and 6. Entries 7 and 8 are a sentinel and wording, both reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:868 — the forge half only reads a pull request's author and body, and the read scope covers that. Nothing in the credit path writes to a pull request. Row 15 confirms no `pull-requests: write` anywhere in the workflow.
RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100 — this is the forge's fixed subject for a merge-commit landing ("Merge pull request #N from owner/branch"). It is anchored at the start and needs a trailing space, so a PR number cannot be read from elsewhere in a subject.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101 — a squash landing's default subject ends "<title> (#N)". The end anchor stops a `(#M)` inside the title from being taken. Test C6 covers the squash-then-unrelated-merge case.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never a leading, trailing or doubled hyphen. One leading alphanumeric plus up to 38 more is a maximum of 39, and the lookahead rules out a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:886 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and its merge, which a shallow clone cannot reach. The same value is at :1824 for the roll job.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs tell people to use (changelog README line 114, tools/changelog README line 300). A contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91 (wording, configurable by design).

**VERIFY: BLOCKED** — 14 of 16 rows witnessed passing, and no acceptance obligation was observed to fail. Two rows hold the item. Row 8's witness fails on its wording, not the code: `git grep -c` prints `path:3`, never a bare count, so it needs a definition repair. Row 16 is COULD-NOT-CHECK: an unpinned post-merge `--consumers --brief`, class #1915. Status stays where it is.

Blockers: row 8 definition repair is filed as #4193. Row 16 is held on #1915.
### Non-implementer verifier re-run — 2026-10-27, merged main b1d3c0a44a01a8fbf65f030c5e08a1e520037e07

Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#4638. Admission: `deskdispatch --check-verifier` admitted the run at the source above, with the home clean, before any row ran. The witness below comes from one invocation of the installed `statusgen verifyrun` (release binary v1.0.63, not a build from this tree), run on the host (darwin) and offline (`KUBECONFIG=/dev/null`), with `--fail-first --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d --dry-run`. The table was printed, not written back, and is pasted here unchanged. The base is the exact parent of the delivering squash merge c856fec8136b (#941), resolved from the forge's merge_commit_sha. The work also includes #949 (cc4f9e22, release workflow wiring) and #980 (95898d14d90c, resolver follow-up). Both are on this HEAD's first-parent chain. `deskpathguard rederive` reports 16 rows and 0 author-added rows. The Verify section at a906f6200ed1 is byte-identical to the section at this commit.

Fail-first: the brief's risk answers are all `no`, and no row carries a risk-bearing, live, mutating or end-to-end tag. The tool therefore reported `--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base`. The brief's own fail-first evidence is row 2, which runs the suite against the retired engine at this commit.

After the witness, the verifier ran every row once more by hand at the same commit and compared its output with the Expect cell. This hand pass earns no witness credit. Nothing was retried and no table was discarded. Rows 4-6 share row 3's command and its output.

- Row 1: `aggregate_test: 16 passed, 0 failed`, then `rc=0`, with no `FAIL` line.
- Row 2 (retired engine): `aggregate_test: 4 passed, 12 failed`, then `rc=1`. The FAIL lines include C1 through C7.
- Rows 3-6: exit 0, with these lines:
  - `ok - C1 external-authored fragment: bullets carry the 'thanks @<login>' credit`
  - `ok - C2 roster-authored fragment is NOT credited (negative control)`
  - `ok - C2b an unlisted [bot] login is never credited`
  - `ok - C3 the opt-out marker suppresses the credit`
  - `ok - C4 unresolvable fragment aggregates uncredited, exit 0`
- Row 7: the empty-fragments refusal, then `rc=2`.
- Row 9: three `fetch-depth: 0` lines in the release workflow, at lines 886, 1514 and 1920.
- Row 10: changelog README line 94 names the `thanks @<login>` credit.
- Row 11: changelog README line 115, and tools/changelog README lines 266, 271, 281, 284 and 296.
- Row 12: `check_test: 30 passed, 0 failed`, then `rc=0`.
- Row 13: exit 0 and four lines. The line `never-merged.md` is followed by a tab and `unresolved`. The other three fragments resolve to 4242, 4343 and 5151.
- Row 14: `pull-requests: read` at release workflow lines 133, 868 and 1910, plus two comment lines.
- Row 15: exit 1, no output.
- Row 16: exit 0, with `summary: 5 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing` and no DISPROVED or COULD-NOT-CHECK line. The two unchecked entries are the brief's own out-of-scope claims. The Verification-Table marker committed by the 2026-10-21 run now lets the unpinned command derive its delivery, which clears the earlier row 16 hold.
- Row 13 depends on row order: its git-ignored fixture repository is built by the suite in rows 1-6. The witness hash for row 13 (9d69237515e7) matches the four-line output read by hand, so the witnessed run read the real fixture. The fixture the rows built was removed from the home after the run, and admission was checked again (exit 0) before landing.
- Row 8 is the same check-definition mismatch recorded on 2026-10-23, still open as #4193. `git grep -n -c` on a named path prints `tools/changelog/aggregate.py:3`. The import count is 3: `import os`, `import re` and `import sys` at aggregate.py lines 75-77, with no from-import, importlib or dunder import. So the stated purpose holds, and the module gained no network or forge import. No output line is the bare `3` the Expect cell asks for, and the installed witness records `fail exit=0` ("no output line equals 3"). This pass does not replace the command. The row gets no acceptance credit, and no implementation bug is claimed.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `cd tools/changelog && ./aggregate_test.sh; echo rc=$?` | pass exit=0 | sha256:9bf1261379b6 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 2 | `cd tools/changelog && AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; echo rc=$?` | pass exit=0 | sha256:40b792a0d2fb | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 3 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:2ce3b43a4f7d | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 4 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:2ce3b43a4f7d | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 5 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:2ce3b43a4f7d | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 6 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:2ce3b43a4f7d | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 7 | `cd tools/changelog && python3 aggregate.py highlights testdata-none CHANGELOG-none 2>&1; echo rc=$?` | pass exit=0 | sha256:4b99d8c85889 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 8 | `cd tools/changelog && git -C ../.. grep -n -c 'import ' -- tools/changelog/aggregate.py` | fail exit=0 | sha256:8cd12913a8fe | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:cac3cd80764d | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 10 | `grep -n -i 'thanks' changelog/README.md` | pass exit=0 | sha256:e50798027f82 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:bdf000160195 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 12 | `cd tools/changelog && ./check_test.sh; echo rc=$?` | pass exit=0 | sha256:9351acdf621c | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 13 | `cd tools/changelog && python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1` | pass exit=0 | sha256:9d69237515e7 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:35491d0ccda7 | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 15 | `git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml` | pass exit=1 | sha256:e3b0c44298fc | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | pass exit=0 | sha256:ca7e1d84312f | 2026-10-27 | assay-verifier-app[bot] @ b1d3c0a44a01 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=b1d3c0a44a01 |
Verification-Attestation: medici-finance/assay#4638 run=7b75cdfbb5978ac89bf190d4348e9d65979dcf81c959a44a37b5f24609e20eae source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at b1d3c0a44a01. The frontmatter answers `no` to every risk question, including irreversible. Literals introduced by #941, #949 and #980 that are still on main:

1. pull-requests = read @ .github/workflows/release.yml:868 (credit resolution in the release job) and :1910 (CHANGELOG roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106.
5. fetch-depth = 0 @ .github/workflows/release.yml:886 and :1920.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91.
10. curl --retry 3 @ .github/workflows/release.yml:963 (a credit step).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because the changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope is a credential exposure for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100 — the forge always writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only a leading `Merge pull request #N ` token, never a number later in the subject. It does not make the subject's author the forge: the resolver tries the subject of the commit that added the fragment before it reads the landing merge (tools/changelog/aggregate.py:287-291), and on a merge landing the contributor writes that subject, so a contributor-written subject of this shape is read as the PR number. A subject that matches neither pattern is unresolved and credits nobody, which is the brief's fail-closed direction.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101 — a squash landing's default subject ends "<title> (#N)". The end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen that is not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views. Matching both shapes means no App login is ever thanked, whether or not the roster lists it. Any other automation account, such as a machine user with an ordinary login, is credited unless the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:868 — the forge half only reads a pull request's author and body, and the read scope covers that. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:886 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, and a shallow clone cannot reach them. The roll job has the same value at :1920.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — it is byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 300), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:963.

**VERIFY: BLOCKED** — 15 of 16 rows have a witness that passed, and no acceptance obligation was observed to fail. Row 16 now passes as written. Row 8 alone holds the item: its witness fails on its wording, not on the code (`git grep -c` prints `path:3`, never a bare count). It needs a reviewed definition repair, open as #4193, followed by fresh dispatch. Status stays where it is.
### Non-implementer verifier re-run — 2026-10-29, merged main aa37efc5ce7a5fe5c835299a46287b887ee1d14a

Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#4861. Admission: `deskdispatch --check-verifier` admitted the run at the source above, with the home clean, before any row ran. The witness below comes from one invocation of the installed `statusgen verifyrun` (release binary v1.0.65, not a build from this tree), run on the host (darwin) and offline (`KUBECONFIG=/dev/null`), with `--fail-first --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d --dry-run`. No row in this table is classed check:ci, so the container bracket does not apply. The table was printed, not written back, and is pasted here unchanged. The base is the parent of the delivering squash merge c856fec8136b (#941); that commit's only parent is a906f6200ed1. The work also includes #949 (release workflow wiring) and #980 (resolver follow-up), both on this HEAD's first-parent chain. `deskpathguard rederive` reports 16 rows and 0 author-added rows. The Verify section at a906f6200ed1 is byte-identical to the section at this commit. Since the 2026-10-27 run at b1d3c0a44a01, the brief changed only by that run's Evidence, and the release workflow changed only in unrelated arm64 image jobs, which shifted line numbers.

Fail-first: the brief's risk answers are all `no`, and no row carries a risk-bearing, live, mutating or end-to-end tag. The tool reported `--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base`. The brief's own fail-first evidence is row 2, which runs the suite against the retired engine at this commit.

After the witness, the verifier ran every row once more by hand at the same commit and compared its output with the Expect cell. This hand pass earns no witness credit. Nothing was retried and no table was discarded. Rows 4-6 share row 3's command and its output.

- Row 1: `aggregate_test: 16 passed, 0 failed`, then `rc=0`, with no `FAIL` line.
- Row 2 (retired engine): `aggregate_test: 4 passed, 12 failed`, then `rc=1`. The FAIL lines include C1 through C7.
- Rows 3-6: exit 0, with these lines:
  - `ok - C1 external-authored fragment: bullets carry the 'thanks @<login>' credit`
  - `ok - C2 roster-authored fragment is NOT credited (negative control)`
  - `ok - C2b an unlisted [bot] login is never credited`
  - `ok - C3 the opt-out marker suppresses the credit`
  - `ok - C4 unresolvable fragment aggregates uncredited, exit 0`
- Row 7: the empty-fragments refusal, then `rc=2`.
- Row 9: three `fetch-depth: 0` lines in the release workflow, at lines 905 (artifacts job, the credit resolution), 1644 (release job) and 2060 (changelog-roll job).
- Row 10: changelog README line 94 names the `thanks @<login>` credit.
- Row 11: changelog README line 115, and tools/changelog README lines 266, 271, 281, 284 and 296.
- Row 12: `check_test: 30 passed, 0 failed`, then `rc=0`.
- Row 13: exit 0 and four lines. The line `never-merged.md` is followed by a tab and `unresolved`. The other three fragments resolve to 4242, 4343 and 5151.
- Row 14: `pull-requests: read` at release workflow lines 140, 887 and 2050, plus two comment lines (977, 2133).
- Row 15: exit 1, no output.
- Row 16: exit 0, with `summary: 5 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing` and no DISPROVED or COULD-NOT-CHECK line. The two unchecked entries are the brief's own out-of-scope claims.
- Row 13 depends on row order: its git-ignored fixture repository is built by the suite in rows 1-6. The witness hash for row 13 (9d69237515e7) matches the four-line output read by hand, so the witnessed run read the real fixture. The fixture the rows built was removed from the home after the run, and admission was checked again (exit 0) before this Evidence was handed back.
- Row 8 is the same check-definition mismatch recorded on 2026-10-23 and 2026-10-27, still open as #4193. `git grep -n -c` on a named path prints `tools/changelog/aggregate.py:3`. The import count is 3: `import os`, `import re` and `import sys` at aggregate.py lines 75-77, with no from-import, importlib or dunder import. So the stated purpose holds, and the module gained no network or forge import. No output line is the bare `3` the Expect cell asks for, and the installed witness records `fail exit=0` ("no output line equals 3"). This pass does not replace the command. The row gets no acceptance credit, and no implementation bug is claimed.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `cd tools/changelog && ./aggregate_test.sh; echo rc=$?` | pass exit=0 | sha256:de4fff44bd40 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 2 | `cd tools/changelog && AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; echo rc=$?` | pass exit=0 | sha256:16ff28d88611 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 3 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:5e1ee46d83c7 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 4 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:5e1ee46d83c7 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 5 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:5e1ee46d83c7 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 6 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:5e1ee46d83c7 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 7 | `cd tools/changelog && python3 aggregate.py highlights testdata-none CHANGELOG-none 2>&1; echo rc=$?` | pass exit=0 | sha256:4b99d8c85889 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 8 | `cd tools/changelog && git -C ../.. grep -n -c 'import ' -- tools/changelog/aggregate.py` | fail exit=0 | sha256:8cd12913a8fe | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:27f822550549 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 10 | `grep -n -i 'thanks' changelog/README.md` | pass exit=0 | sha256:e50798027f82 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:bdf000160195 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 12 | `cd tools/changelog && ./check_test.sh; echo rc=$?` | pass exit=0 | sha256:eee6479d460d | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 13 | `cd tools/changelog && python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1` | pass exit=0 | sha256:9d69237515e7 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:494d67b56663 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 15 | `git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml` | pass exit=1 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | pass exit=0 | sha256:0854f86891a2 | 2026-10-29 | assay-verifier-app[bot] @ aa37efc5ce7a (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=aa37efc5ce7a |
Verification-Attestation: medici-finance/assay#4861 run=56d0dd7381302ae3d84021b68b34c7905094dc57af30e97c6a3262158da1136d source=aa37efc5ce7a5fe5c835299a46287b887ee1d14a brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at aa37efc5ce7a. The frontmatter answers `no` to every risk question, including irreversible. Literals introduced by #941, #949 and #980 that are still on main:

1. pull-requests = read @ .github/workflows/release.yml:887 (artifacts job, the credit resolution) and :2050 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106.
5. fetch-depth = 0 @ .github/workflows/release.yml:905 and :2060.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91.
10. curl --retry 3 @ .github/workflows/release.yml:982 and :2138 (the credit steps).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because the changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope is a credential exposure for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only a leading `Merge pull request #N ` token, never a number later in the subject. The resolver tries the adding commit's own subject before the landing merge (tools/changelog/aggregate.py:287-291), so a contributor-written subject of that exact shape is read as the PR number; any subject matching neither pattern is unresolved and credits nobody, the brief's fail-closed direction.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101 — a squash landing's default subject ends "<title> (#N)". The end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen that is not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is ever thanked, whether or not the roster lists it. A machine user with an ordinary login is credited unless the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:887 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:905 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2060.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 300), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:982.

**VERIFY: BLOCKED** — 15 of 16 rows have a witness that passed, and no acceptance obligation was observed to fail. Row 8 alone holds the item, unchanged since 2026-10-23: its witness fails on its wording, not on the code (`git grep -c` prints `path:3`, never a bare count). It needs the reviewed definition repair open as #4193, followed by fresh dispatch. Status stays where it is.
### Non-implementer verifier re-run — 2026-10-30, merged main c887e24dd9521953b29d79414f95bc3757029719

Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#5051. Admission: `deskdispatch --check-verifier` admitted the run at the source above, with the home clean, before any row ran. The witness below comes from one invocation of the installed `statusgen verifyrun` (release binary v1.0.67, not a build from this tree), run on the host (darwin) and offline (`KUBECONFIG=/dev/null`), with `--fail-first --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d --dry-run`. No row in this table is classed check:ci, so the container bracket does not apply. The table was printed, not written back, and is pasted here unchanged. The base is the only parent of the delivering squash merge c856fec8136b (#941). The work also includes #949 and #980, as recorded in the earlier runs. `deskpathguard rederive` reports 16 rows and 0 author-added rows, and the Verify section at a906f6200ed1 is byte-identical to the section at this commit. Since the 2026-10-29 run at aa37efc5ce7a, of the delivered paths only this brief changed, by that run's Evidence.

Fail-first: the tool reported `--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base`. The brief's own fail-first evidence is row 2, which runs the suite against the retired engine at this commit.

After the witness, the verifier ran the rows once more by hand at the same commit and compared the output with each Expect cell. This hand pass earns no witness credit. Nothing was retried and no table was discarded. Rows 4-6 share row 3's command and its output.

- Row 1: `aggregate_test: 16 passed, 0 failed`, then `rc=0`, with no `FAIL` line.
- Row 2 (retired engine): `aggregate_test: 4 passed, 12 failed`, then `rc=1`. The FAIL lines include C1 through C7.
- Rows 3-6: exit 0, with these lines:
  - `ok - C1 external-authored fragment: bullets carry the 'thanks @<login>' credit`
  - `ok - C2 roster-authored fragment is NOT credited (negative control)`
  - `ok - C2b an unlisted [bot] login is never credited`
  - `ok - C3 the opt-out marker suppresses the credit`
  - `ok - C4 unresolvable fragment aggregates uncredited, exit 0`
- Row 7: the empty-fragments refusal, then `rc=2`.
- Row 9: three `fetch-depth: 0` lines in the release workflow, at lines 905 (artifacts job), 1644 (release job) and 2060 (changelog-roll job).
- Row 10: changelog README line 94 names the `thanks @<login>` credit.
- Row 11: changelog README line 115, and tools/changelog README lines 266, 271, 281, 284 and 296.
- Row 12: `check_test: 30 passed, 0 failed`, then `rc=0`.
- Row 13: exit 0 and four lines. The line `never-merged.md` is followed by a tab and `unresolved`. The other three fragments resolve to 4242, 4343 and 5151.
- Row 14: `pull-requests: read` at release workflow lines 140, 887 and 2050, plus two comment lines (977, 2133).
- Row 15: exit 1, no output.
- Row 16: exit 0, with `summary: 5 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing` and no DISPROVED or COULD-NOT-CHECK line.
- Row 13 depends on row order: its git-ignored fixture repository is built by the suite in rows 1-6. The witness hash for row 13 (9d69237515e7) matches the four-line output read by hand. The fixture was removed from the home after the run, and admission was checked again (exit 0) before this Evidence was handed back.
- Row 8 is the same check-definition mismatch recorded since 2026-10-23, still open as #4193. `git grep -n -c` on a named path prints `tools/changelog/aggregate.py:3`. The import count is 3: `import os`, `import re` and `import sys` at aggregate.py lines 75-77, with no from-import, importlib or dunder import. So the stated purpose holds. No output line is the bare `3` the Expect cell asks for, and the installed witness records `fail exit=0` ("no output line equals 3"). This pass does not replace the command. The row gets no acceptance credit, and no implementation bug is claimed for it. `deskrebaseline --row 8` (dry run) answers `refused:behaviour-changed`, so the safe re-baseline verb does not repair it; the repair stays with #4193.

Supplemental observation, no acceptance credit, and no Verify row covers it: on a merge-commit landing the resolver prefers the adding commit's own subject to the landing merge's (tools/changelog/aggregate.py:287-291). In a throwaway repository outside the home, an adding commit with subject `fix: thing (#7)` landed by `Merge pull request #8 from example/side` makes `aggregate.py credits` print `f.md`, a tab and `7`, exit 0. The change landed as #8. The contributor wrote that subject, so this can name the wrong pull request's author. The 2026-10-27 and 2026-10-29 runs noted this ordering for the merge-subject form; this run reproduced the trailing `(#N)` form. Filing it was refused by the session's rate limit (`deskfile new-issue rate exhausted`, 3 per 24h), so it is handed to the desk to file.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `cd tools/changelog && ./aggregate_test.sh; echo rc=$?` | pass exit=0 | sha256:a8e8d9c60ac0 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 2 | `cd tools/changelog && AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; echo rc=$?` | pass exit=0 | sha256:dcc18046237d | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 3 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:9e106888bd80 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 4 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:9e106888bd80 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 5 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:9e106888bd80 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 6 | `cd tools/changelog && ./aggregate_test.sh 2>&1` | pass exit=0 | sha256:9e106888bd80 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 7 | `cd tools/changelog && python3 aggregate.py highlights testdata-none CHANGELOG-none 2>&1; echo rc=$?` | pass exit=0 | sha256:4b99d8c85889 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 8 | `cd tools/changelog && git -C ../.. grep -n -c 'import ' -- tools/changelog/aggregate.py` | fail exit=0 | sha256:8cd12913a8fe | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:27f822550549 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 10 | `grep -n -i 'thanks' changelog/README.md` | pass exit=0 | sha256:e50798027f82 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:bdf000160195 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 12 | `cd tools/changelog && ./check_test.sh; echo rc=$?` | pass exit=0 | sha256:8f6f400a5752 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 13 | `cd tools/changelog && python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1` | pass exit=0 | sha256:9d69237515e7 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:494d67b56663 | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 15 | `git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml` | pass exit=1 | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | pass exit=0 | sha256:8495aa19d23f | 2026-10-30 | assay-verifier-app[bot] @ c887e24dd952 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=c887e24dd952 |
Verification-Attestation: medici-finance/assay#5051 run=4b5e858954c786ad2d242666044b995892730d485a99661937c554b954618faa source=c887e24dd9521953b29d79414f95bc3757029719 brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at c887e24dd952. The frontmatter answers `no` to every risk question, including irreversible. Literals introduced by #941, #949 and #980 that are still on main:

1. pull-requests = read @ .github/workflows/release.yml:887 (artifacts job, the credit resolution) and :2050 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106.
5. fetch-depth = 0 @ .github/workflows/release.yml:905 and :2060.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91.
10. curl --retry 3 @ .github/workflows/release.yml:982 and :2138 (the credit steps).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because the changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope is a credential exposure for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only a leading token. The literal is right; the order it is consulted in is the supplemental observation above.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge. The literal is right for a squash landing; it also matches a contributor's branch commit, per the supplemental observation above.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. A machine user with an ordinary login is credited unless the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:887 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:905 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2060.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 300), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:982.

**VERIFY: BLOCKED** — 15 of 16 rows have a witness that passed, and no acceptance obligation was observed to fail. Row 8 alone holds the item, unchanged since 2026-10-23: its witness fails on its wording, not on the code (`git grep -c` prints `path:3`, never a bare count). It needs the reviewed definition repair open as #4193, followed by fresh dispatch. Status stays where it is.

### Non-implementer verifier re-run — 2026-11-06, merged main 7ded001837854dcc54ac5a242a4a28235064770e

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#5572. Admission: `deskdispatch --check-verifier` admitted the run at the source above (exit 0), with the home clean, before any row ran. The witness below was written by one invocation of the installed `statusgen verifyrun` (release binary v1.0.75, not a build from this tree), run on the host (darwin), offline (`KUBECONFIG=/dev/null`) and with no forge read access in its environment. No row is classed check:ci, so the container bracket does not apply.

This is the first run against the version 2 Verify table. The table was amended after delivery by d52059b2c5a8, landed by the two-parent merge f6d3a9570e1b (#5206), which changed the Command cell of rows 1-8, 10, 12, 13 and 15 and left rows 9, 11, 14 and 16 as delivered. `deskpathguard rederive` reports 16 rows and 0 author-added rows. Of the delivered paths (aggregate.py, aggregate_test.sh, credit-identity.sh, release.yml, both READMEs), none changed since the 2026-10-30 run at c887e24dd952; only this brief's Verify table and Evidence did.

Every row ran and every row passed on its current command, row 8 included: with `git grep -h -c` it now prints the bare count `3`.

The protected-table closure path is what stops this run. The delivery marker from the earlier runs (delivery=c856fec8136b, base=a906f6200ed1, original=a906f6200ed1), passed as a coordinate-only `--acceptance-record`, refused before any row ran: `protected table: current Verify section differs from immutable delivery`. Under the protected-paths contract an amended table closes only through an explicit human-approved acceptance transition. That needs an `Acceptance-Transition: amendment=<sha> approval=<comment URL>` line in the record and a `--acceptance-forge` run, which reads the approval from the forge. This dispatch has no approval URL and runs with no forge read access, so that run was not attempted. The witness below therefore records the current table's rows without a `Verification-Table` marker, and it closes nothing alone.

Fail-first: `statusgen verifyrun --fail-first --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d --dry-run` (exit 0) reported `--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base`. The brief's own fail-first evidence is row 2, which runs the suite against the retired engine at this commit.

After the witness, the verifier ran the rows once more by hand at the same commit and compared the output with each Expect cell. This hand pass earns no witness credit. Rows 4-6 share row 3's command and output.

- Row 1: `aggregate_test: 16 passed, 0 failed`, then `rc=0`, with no `FAIL` line.
- Row 2 (retired engine): `aggregate_test: 4 passed, 12 failed`, then `rc=1`, and the command exits 0. The FAIL lines include C1 through C7 and F1. No line reads `rc=0`.
- Rows 3-6: suite exit 0, with these lines:
  - `ok   - C1 external-authored fragment: bullets carry the 'thanks @<login>' credit`
  - `ok   - C2 roster-authored fragment is NOT credited (negative control)`
  - `ok   - C2b an unlisted [bot] login is never credited`
  - `ok   - C3 the opt-out marker suppresses the credit`
  - `ok   - C4 unresolvable fragment aggregates uncredited, exit 0`
- Row 7: aggregate.py exits 2 with `changelog: nothing to aggregate — …`, and the row prints `rc=2`.
- Row 8: the `_resolve_fragment_pr` guard matches, and the count prints `3`. The imports are `import os`, `import re` and `import sys` at aggregate.py lines 75-77, with no from-import, importlib or dunder import.
- Row 9: three `fetch-depth: 0` lines in the release workflow, at lines 905, 1644 and 2060.
- Row 10: changelog README line 92, `**You need not credit the contributor by hand.** At release time the aggregator`.
- Row 11: changelog README line 115, and tools/changelog README lines 266, 271, 281, 284 and 296.
- Row 12: `check_test: 30 passed, 0 failed`, then `rc=0`.
- Row 13: exit 0 and four lines. The line `never-merged.md` is followed by a tab and `unresolved`. The other three fragments resolve to 4242, 4343 and 5151.
- Row 14: `pull-requests: read` at release workflow lines 140, 887 and 2050, plus two comment lines (977, 2133).
- Row 15: exit 1, no output.
- Row 16: the witness hash (51c94f57e6d9) was taken on the clean tree, before the witness was appended. Once this Evidence is in the working tree the bare command reads the uncommitted brief as the diff and prints `0 corroborated, 0 disproved, 7 unchecked` (hash a5fa656526c2, the value the fail-first dry run recorded). A supplemental pinned probe (`--delivery c856fec8136b… --base a906f6200ed1…`, no acceptance credit) prints `summary: 5 corroborated, 0 disproved, 2 unchecked`, and no entry is marked disproved.
- Rows 1-6 and 13 build the git-ignored fixture repository under tools/changelog/testdata. It was removed from the home after each pass. One protected-record attempt refused on the leftover fixture (`unattested worktree file: tools/changelog/testdata/credits-fixture-repo/.git/COMMIT_EDITMSG`) before any row ran, and was repeated on the clean home.

Supplemental observation, no acceptance credit, carried from the 2026-10-30 run and unchanged: on a merge-commit landing the resolver prefers the adding commit's own subject to the landing merge's (tools/changelog/aggregate.py:287-291). A contributor-written `(#N)` subject can therefore name the wrong pull request's author. No Verify row covers it, and it is handed to the desk to file if no issue exists yet.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/changelog && if grep -q -e 'C5 credits resolves' aggregate_test.sh; then ./aggregate_test.sh; rc=$?; echo rc=$rc; exit $rc; else exit 3; fi` | pass exit=0 | sha256:6d597efc52ad | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/changelog && if grep -q -e 'C1 external-authored' aggregate_test.sh; then AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; rc=$?; echo rc=$rc; test "$rc" != 0; else exit 3; fi` | pass exit=0 | sha256:12b73c62ce82 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C1 ' <<<"$out"` | pass exit=0 | sha256:e981a3aff3fe | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C2 ' <<<"$out"` | pass exit=0 | sha256:e981a3aff3fe | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C3 ' <<<"$out"` | pass exit=0 | sha256:e981a3aff3fe | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C4 ' <<<"$out"` | pass exit=0 | sha256:e981a3aff3fe | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/changelog && out=$(python3 aggregate.py highlights testdata-none CHANGELOG-none --credits testdata-none.map 2>&1); rc=$?; case $out in *'nothing to aggregate'*) echo "rc=$rc"; test "$rc" = 2 ;; *) echo "rc=other:$rc"; exit 1 ;; esac` | pass exit=0 | sha256:9830ce9d4090 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/changelog && git -C ../.. grep -q -e '_resolve_fragment_pr' -- tools/changelog/aggregate.py && git -C ../.. grep -h -c 'import ' -- tools/changelog/aggregate.py` | pass exit=0 | sha256:1121cfccd591 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:27f822550549 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -n -i 'need not credit the contributor by hand' changelog/README.md` | pass exit=0 | sha256:342c54e810d3 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:bdf000160195 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/changelog && ./check_test.sh && python3 aggregate.py credits testdata-none >/dev/null; rc=$?; echo rc=$rc; exit $rc` | pass exit=0 | sha256:e1dec2cfa6c1 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/changelog && test -x testdata/make-credits-fixture.sh && ./testdata/make-credits-fixture.sh >/dev/null && out=$(python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1) && printf '%s\n' "$out" && grep -q -E '^never-merged[.]md[[:space:]]+unresolved$' <<<"$out"` | pass exit=0 | sha256:9d69237515e7 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:494d67b56663 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 15 | `if git -C . grep -q 'pull-requests: read' -- .github/workflows/release.yml; then git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml; else exit 3; fi` | pass exit=1 | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | pass exit=0 | sha256:51c94f57e6d9 | 2026-11-06 | assay-verifier-app[bot] @ 7ded00183785 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5572 run=c259066b8d34802908a75ba9fe7ddd7ba3a500c41685e93e1f9a217e5f40fea9 source=7ded001837854dcc54ac5a242a4a28235064770e brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at 7ded00183785. The frontmatter answers `no` to every risk question, including irreversible, but the diff touches the release workflow, so the step applies. The amendment since the last run changed only Verify commands and introduced no literal. Literals introduced by #941, #949 and #980 that are still on main:

1. pull-requests = read @ .github/workflows/release.yml:887 (artifacts job, the credit resolution) and :2050 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106.
5. fetch-depth = 0 @ .github/workflows/release.yml:905 and :2060.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91.
10. curl --retry 3 @ .github/workflows/release.yml:982 and :2138 (the credit steps).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because a changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope exposes write access for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only that leading token. The literal is right; the order it is consulted in is the supplemental observation above.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge. The literal is right for a squash landing; it also matches a contributor's branch commit, per the supplemental observation above.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:887 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:905 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2060.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 300), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:982.

**VERIFY: BLOCKED** — all 16 rows ran and passed on the version 2 table, and no acceptance obligation was observed to fail. The item stays where it is because its Verify table is protected and was amended after delivery (rows 1-8, 10, 12, 13 and 15, by f6d3a9570e1b, #5206). Closure needs the human-approved acceptance-transition run: a record carrying `Acceptance-Transition: amendment=<sha> approval=<comment URL>` and a `statusgen verifyrun --acceptance-forge` run with forge read access. The coordinate-only record refused with `protected table: current Verify section differs from immutable delivery`. Next actor: the desk confirms the driver's approval comment for that amendment exists, then dispatches a transition run that can read it. Status stays `implemented`.

### Non-implementer verifier re-run — 2026-11-08, merged main d725ec020dd66d4ff160ff8c02abbab6bb117631

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#5718. This re-run was woken by a change to the item's inputs. Admission: `deskdispatch --check-verifier` admitted the run at the source above (exit 0), with the home clean, before any row ran. The witness below was written by one invocation of the installed `statusgen verifyrun` (release binary v1.0.78, not a build from this tree), run on the host (darwin arm64), offline (`KUBECONFIG=/dev/null`) and with no forge read access in its environment. No row is classed check:ci, so the container bracket does not apply.

What changed since the 2026-11-06 run at 7ded00183785: one commit outside this brief touched a delivered path. 847d5cee66d5 (perf(release): compress the hosted ARM64 image artifact) changed one line of the release workflow, `compression-level: 0` to `compression-level: 1` at line 1618, in the native ARM64 image upload step. That line is not part of this item's work and moves no line any row or risk value reads. Every other delivered path (aggregate.py, aggregate_test.sh, credit-identity.sh, both READMEs) is byte-identical to 7ded00183785. The brief changed only by the 2026-11-06 Evidence landing. Its Verify section is unchanged, and `deskpathguard rederive` reports 16 rows and 0 author-added rows.

Every row ran and every row passed on its current command. Each output hash equals the 2026-11-06 hash for the same row.

The earlier blocker is unchanged. The table is still the version 2 table, amended after delivery by d52059b2c5a8 (on main's history, landed by the two-parent merge f6d3a9570e1b, #5206). The same coordinate-only record as before (delivery=c856fec8136b, base=a906f6200ed1, original=a906f6200ed1), passed as `--acceptance-record` with `--dry-run`, again refused before any row ran: `protected table: current Verify section differs from immutable delivery` (exit 2). This dispatch was given no approval comment URL and runs with no forge read access, so a `--acceptance-forge` transition run was not attempted. The witness below records the current table's rows without a `Verification-Table` marker, and it closes nothing alone.

Fail-first: `statusgen verifyrun --fail-first --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d --dry-run` (exit 0) reported `--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base`. The brief's own fail-first evidence is row 2, which runs the suite against the retired engine at this commit.

After the witness, the verifier ran the rows once more by hand at the same commit and compared the output with each Expect cell. This hand pass earns no witness credit. Rows 4-6 share row 3's command and output.

- Row 1: `aggregate_test: 16 passed, 0 failed`, then `rc=0`, with no `FAIL` line.
- Row 2 (retired engine): `aggregate_test: 4 passed, 12 failed`, suite exit 1, and the command exits 0. The FAIL lines include A1-A4, C1-C7 and F1. No line reads `rc=0`.
- Rows 3-6: suite exit 0, with these lines:
  - `ok   - C1 external-authored fragment: bullets carry the 'thanks @<login>' credit`
  - `ok   - C2 roster-authored fragment is NOT credited (negative control)`
  - `ok   - C2b an unlisted [bot] login is never credited`
  - `ok   - C3 the opt-out marker suppresses the credit`
  - `ok   - C4 unresolvable fragment aggregates uncredited, exit 0`
- Row 7: aggregate.py exits 2 with `changelog: nothing to aggregate — …`, and the row prints `rc=2`.
- Row 8: the `_resolve_fragment_pr` guard matches, and the count prints `3`. The imports are `import os`, `import re` and `import sys` at aggregate.py lines 75-77, with no from-import, importlib or dunder import.
- Row 9: three `fetch-depth: 0` lines in the release workflow, at lines 905, 1644 and 2060.
- Row 10: changelog README line 92, `**You need not credit the contributor by hand.** At release time the aggregator`.
- Row 11: changelog README line 115, and tools/changelog README lines 266, 271, 281, 284 and 296.
- Row 12: `check_test: 30 passed, 0 failed`, then `rc=0`.
- Row 13: exit 0 and four lines. The line `never-merged.md` is followed by a tab and `unresolved`. The other three fragments resolve to 4242, 4343 and 5151.
- Row 14: `pull-requests: read` at release workflow lines 140, 887 and 2050, plus two comment lines (977, 2133).
- Row 15: exit 1, no output.
- Row 16: the witness hash (51c94f57e6d9) was taken on the clean tree, before the witness was appended, and equals the 2026-11-06 clean-tree hash. With this Evidence in the working tree the bare command reads the uncommitted brief as the diff, so the fail-first dry run recorded a different hash (e56eb95d286b). A supplemental pinned probe (`--delivery c856fec8136b… --base a906f6200ed1…`, no acceptance credit) exits 0 and prints `summary: 5 corroborated, 0 disproved, 2 unchecked`, and no entry is marked disproved.
- Rows 1-6 and 13 build the git-ignored fixture repository under tools/changelog/testdata. It was removed from the home after the witness run and again after the fail-first dry run, before the protected-record probe and before admission was checked again.

Supplemental observation, no acceptance credit, carried from the 2026-10-30 run and unchanged: on a merge-commit landing the resolver prefers the adding commit's own subject to the landing merge's (tools/changelog/aggregate.py:287-291). A contributor-written `(#N)` subject can therefore name the wrong pull request's author. No Verify row covers it, and it is handed to the desk to file if no issue exists yet.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/changelog && if grep -q -e 'C5 credits resolves' aggregate_test.sh; then ./aggregate_test.sh; rc=$?; echo rc=$rc; exit $rc; else exit 3; fi` | pass exit=0 | sha256:6d597efc52ad | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/changelog && if grep -q -e 'C1 external-authored' aggregate_test.sh; then AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; rc=$?; echo rc=$rc; test "$rc" != 0; else exit 3; fi` | pass exit=0 | sha256:12b73c62ce82 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C1 ' <<<"$out"` | pass exit=0 | sha256:e981a3aff3fe | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C2 ' <<<"$out"` | pass exit=0 | sha256:e981a3aff3fe | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C3 ' <<<"$out"` | pass exit=0 | sha256:e981a3aff3fe | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C4 ' <<<"$out"` | pass exit=0 | sha256:e981a3aff3fe | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/changelog && out=$(python3 aggregate.py highlights testdata-none CHANGELOG-none --credits testdata-none.map 2>&1); rc=$?; case $out in *'nothing to aggregate'*) echo "rc=$rc"; test "$rc" = 2 ;; *) echo "rc=other:$rc"; exit 1 ;; esac` | pass exit=0 | sha256:9830ce9d4090 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/changelog && git -C ../.. grep -q -e '_resolve_fragment_pr' -- tools/changelog/aggregate.py && git -C ../.. grep -h -c 'import ' -- tools/changelog/aggregate.py` | pass exit=0 | sha256:1121cfccd591 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:27f822550549 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -n -i 'need not credit the contributor by hand' changelog/README.md` | pass exit=0 | sha256:342c54e810d3 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:bdf000160195 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/changelog && ./check_test.sh && python3 aggregate.py credits testdata-none >/dev/null; rc=$?; echo rc=$rc; exit $rc` | pass exit=0 | sha256:e1dec2cfa6c1 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/changelog && test -x testdata/make-credits-fixture.sh && ./testdata/make-credits-fixture.sh >/dev/null && out=$(python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1) && printf '%s\n' "$out" && grep -q -E '^never-merged[.]md[[:space:]]+unresolved$' <<<"$out"` | pass exit=0 | sha256:9d69237515e7 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:494d67b56663 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 15 | `if git -C . grep -q 'pull-requests: read' -- .github/workflows/release.yml; then git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml; else exit 3; fi` | pass exit=1 | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | pass exit=0 | sha256:51c94f57e6d9 | 2026-11-08 | assay-verifier-app[bot] @ d725ec020dd6 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5718 run=fed58aedaf825ddb3e37cb94033458b87dd8783329f5251387a147bb005409c1 source=d725ec020dd66d4ff160ff8c02abbab6bb117631 brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at d725ec020dd6. The frontmatter answers `no` to every risk question, including irreversible, but the work touches the release workflow, so the step applies. No literal of this item changed since the last run. The one new literal on a delivered path, `compression-level: 1` at .github/workflows/release.yml:1618, belongs to the ARM64 image upload, not to this item, and is a reversible artifact setting. Literals introduced by #941, #949 and #980 that are still on main, each re-read at its line:

1. pull-requests = read @ .github/workflows/release.yml:887 (artifacts job, the credit resolution) and :2050 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106.
5. fetch-depth = 0 @ .github/workflows/release.yml:905 and :2060.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91.
10. curl --retry 3 @ .github/workflows/release.yml:982 and :2138 (the credit steps).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because a changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope exposes write access for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:100 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only that leading token. The literal is right; the order it is consulted in is the supplemental observation above.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:101 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge. The literal is right for a squash landing; it also matches a contributor's branch commit, per the supplemental observation above.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:106 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:887 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:905 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2060.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 300), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:95; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:91 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:982.

**VERIFY: BLOCKED** — all 16 rows ran and passed on the version 2 table at d725ec020dd6, and no acceptance obligation was observed to fail. The blocker from the 2026-11-06 run still stands: the Verify table is protected and was amended after delivery (rows 1-8, 10, 12, 13 and 15, by f6d3a9570e1b, #5206), and the coordinate-only record again refused with `protected table: current Verify section differs from immutable delivery`. Closure needs a human-approved acceptance-transition run: a record carrying `Acceptance-Transition: amendment=<sha> approval=<comment URL>` and a `statusgen verifyrun --acceptance-forge` run with forge read access. Next actor: the desk confirms the driver's approval comment for that amendment exists, then dispatches a transition run that can read it. Status stays `implemented`.

### Non-implementer verifier re-run — 2026-11-08, merged main 61e68411ff93f1aa3f2a955b505f2f77ec046c20, acceptance-transition run

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#5762. This re-run was woken by a change to the item's inputs. Admission: `deskdispatch --check-verifier` admitted the run at the source above (exit 0), with the home clean, before any row ran. The witness below was written by one host invocation of the installed `statusgen verifyrun` (release binary v1.0.78, not a build from this tree) on darwin arm64, offline (`KUBECONFIG=/dev/null`), with `--acceptance-record <descriptor> --acceptance-forge --rows 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16`. The descriptor file sat outside the home. The forge read was scoped to that one process for the approval lookup, and admitted rows ran under the pinned row-environment strip (#4612). No row is classed check:ci, so the container bracket does not apply and no container run was made; the host selection covers the whole table.

Acceptance transition. The driver approved the amendment of rows 1, 2, 3, 4, 5, 6, 7, 8, 10, 12, 13 and 15 in a comment on #5728 (amendment f6d3a9570e1b, the two-parent merge of #5206). The descriptor binds delivery=c856fec8136b (#941), base=a906f6200ed1 (its parent) and original=a247bec9993c (#935, the stream's authoring commit, an ancestor of base). The earlier runs' coordinate-only records named a906f6200ed1 as original; this run uses the approved coordinates. The runner read the approval, accepted the descriptor before any row ran, and wrote the `Acceptance-Changes`, `Verification-Table` and `Acceptance-Transition` lines below itself. `deskpathguard rederive` reports 16 rows and 0 author-added rows.

What changed since the 2026-11-08 run at d725ec020dd6: #5701 (fix/2605-roll-at-tag) and #5703 changed four delivered paths. aggregate.py gained `roll --at-ref <ref>` and `--clear` with exit codes 3 and 4, aggregate_test.sh gained the R cases, the tools/changelog README documents them, and the release workflow's changelog-roll step now passes `--at-ref "refs/tags/${RELEASE_TAG}" --clear`. Commit dec477ef4 (in #5701) added `import subprocess` at aggregate.py:101, used at lines 509 and 521 for `git rev-parse` and `git ls-tree` in `_fragments_at_ref`. credit-identity.sh and the changelog README are byte-identical to d725ec020dd6.

Result. Fifteen rows pass. Row 8 fails its acceptance obligation. Its command exits 0 and prints `4`, and verifyrun records `fail exit=0` with `no output line equals "3"`. The Expect is `output is 3 or fewer (the module gained no network or forge import; it still stands on os, re and sys)`. The four import lines are `import os`, `import re`, `import subprocess` and `import sys` at aggregate.py lines 99-102. The new import runs local git only and opens no network connection, but the row asserts a count of 3 or fewer and a module that stands on os, re and sys alone, and neither holds at this commit. The module's own docstring (aggregate.py:220) still says it reaches git through os.popen with no new dependency. This item's delivery did not cause the failure; the later change dec477ef4 regressed the obligation. The remedy is either to route `_fragments_at_ref` through the module's existing os.popen helper, or a reviewed definition repair of row 8 through a new approved amendment.

Fail-first: run once before the transition run, as `statusgen verifyrun --fail-first --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d --dry-run` (exit 1, from row 8 at head). It reported `--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base`. The brief's own fail-first evidence is row 2, which runs the suite against the retired engine at this commit.

Primary-output inspection. After the witness, the verifier ran supplemental probes at the same commit and compared them with each Expect cell. They earn no acceptance credit. Rows whose output hash equals the d725ec020dd6 hash for the same row (7, 10, 12, 13, 14, 15, 16) printed byte-identical output.

- Rows 1 and 3-6 (same suite): `aggregate_test: 27 passed, 0 failed`, exit 0, no `FAIL` line, one `thanks` line, and `ok` lines for C1, C2, C2b, C3, C4, C5, C6 and C7. Row 1 then prints `rc=0`.
- Row 2 (retired engine): `aggregate_test: 5 passed, 13 failed`, suite exit 1, so the row prints `rc=1` and exits 0. The FAIL lines are A1-A4, C1-C7, F1 and R6. No line contains `rc=0`.
- Row 7: aggregate.py exits 2 with `changelog: nothing to aggregate — …`, and the row prints `rc=2`.
- Row 8: the `_resolve_fragment_pr` guard matches (aggregate.py:275), and the count prints `4`, as above.
- Row 9: `fetch-depth: 0` at release workflow lines 905, 1644 and 2060, plus a comment line at 2226.
- Row 10: changelog README line 92, `**You need not credit the contributor by hand.** At release time the aggregator`.
- Row 11: changelog README line 115, and tools/changelog README lines 275, 280, 290, 293 and 305.
- Row 12: `check_test: 30 passed, 0 failed`, and `aggregate.py credits testdata-none` exits 0, so the row prints `rc=0`.
- Row 13: four lines, each a fragment name, a tab and a value: `merged-via-merge-commit.md` 4242, `merged-via-squash.md` 4343, `never-merged.md` `unresolved`, `squash-then-unrelated-merge.md` 5151.
- Row 14: `pull-requests: read` at release workflow lines 140, 887 and 2050, plus two comment lines (977, 2133).
- Row 15: exit 1, no output.
- Row 16: the witness hash (51c94f57e6d9) was taken on the clean tree and equals the clean-tree hash of the two earlier runs. A supplemental pinned probe (`--delivery c856fec8136b… --base a906f6200ed1…`) exits 0 and prints `summary: 5 corroborated, 0 disproved, 2 unchecked`; no entry is marked disproved.
- Rows 1-6 and 13 build the git-ignored fixture repository under tools/changelog/testdata. It was removed from the home after the fail-first dry run (before the transition run) and after each probe.

Supplemental observation, no acceptance credit, carried from the 2026-10-30 run and unchanged: on a merge-commit landing the resolver prefers the adding commit's own subject to the landing merge's (now tools/changelog/aggregate.py:312-316). A contributor-written `(#N)` subject can therefore name the wrong pull request's author. No Verify row covers it.

Acceptance-Changes: 1=Command,2=Command,3=Command,4=Command,5=Command,6=Command,7=Command,8=Command,10=Command,12=Command,13=Command,15=Command
Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a247bec9993cb2c36bb62b7e9cb4adc6eb50f035
Acceptance-Transition: amendment=f6d3a9570e1bbef78be930c19235c443a9e89369 approval=https://github.com/medici-finance/assay/issues/5728#issuecomment-6715531769

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/changelog && if grep -q -e 'C5 credits resolves' aggregate_test.sh; then ./aggregate_test.sh; rc=$?; echo rc=$rc; exit $rc; else exit 3; fi` | pass exit=0 | sha256:cbae60c1cf29 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/changelog && if grep -q -e 'C1 external-authored' aggregate_test.sh; then AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; rc=$?; echo rc=$rc; test "$rc" != 0; else exit 3; fi` | pass exit=0 | sha256:b244ca74c0db | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C1 ' <<<"$out"` | pass exit=0 | sha256:51047c0b2994 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C2 ' <<<"$out"` | pass exit=0 | sha256:51047c0b2994 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C3 ' <<<"$out"` | pass exit=0 | sha256:51047c0b2994 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C4 ' <<<"$out"` | pass exit=0 | sha256:51047c0b2994 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/changelog && out=$(python3 aggregate.py highlights testdata-none CHANGELOG-none --credits testdata-none.map 2>&1); rc=$?; case $out in *'nothing to aggregate'*) echo "rc=$rc"; test "$rc" = 2 ;; *) echo "rc=other:$rc"; exit 1 ;; esac` | pass exit=0 | sha256:9830ce9d4090 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/changelog && git -C ../.. grep -q -e '_resolve_fragment_pr' -- tools/changelog/aggregate.py && git -C ../.. grep -h -c 'import ' -- tools/changelog/aggregate.py` | fail exit=0 | sha256:7de1555df0c2 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:6ffff039d11b | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -n -i 'need not credit the contributor by hand' changelog/README.md` | pass exit=0 | sha256:342c54e810d3 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:3f3ff3c937db | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/changelog && ./check_test.sh && python3 aggregate.py credits testdata-none >/dev/null; rc=$?; echo rc=$rc; exit $rc` | pass exit=0 | sha256:e1dec2cfa6c1 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/changelog && test -x testdata/make-credits-fixture.sh && ./testdata/make-credits-fixture.sh >/dev/null && out=$(python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1) && printf '%s\n' "$out" && grep -q -E '^never-merged[.]md[[:space:]]+unresolved$' <<<"$out"` | pass exit=0 | sha256:9d69237515e7 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:494d67b56663 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 15 | `if git -C . grep -q 'pull-requests: read' -- .github/workflows/release.yml; then git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml; else exit 3; fi` | pass exit=1 | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | pass exit=0 | sha256:51c94f57e6d9 | 2026-11-08 | assay-verifier-app[bot] @ 61e68411ff93f1aa3f2a955b505f2f77ec046c20 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5762 run=9cfd7a50878d72183225530e388ef4cd2a13e3bc82a8d0d9b2c18c1df20b1f16 source=61e68411ff93f1aa3f2a955b505f2f77ec046c20 brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at 61e68411ff93. The frontmatter answers `no` to every risk question, including irreversible, but the work touches the release workflow, so the step applies. No literal of this item changed since the last run; the lines moved. Literals introduced by #941, #949 and #980 that are still on main, each re-read at its current line:

1. pull-requests = read @ .github/workflows/release.yml:887 (artifacts job, the credit resolution) and :2050 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:125.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:126.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:131.
5. fetch-depth = 0 @ .github/workflows/release.yml:905 and :2060.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:120.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:116.
10. curl --retry 3 @ .github/workflows/release.yml:982 and :2138 (the credit steps).

The later change #5701 added EXIT_DUPLICATE_TAG = 3 and EXIT_BAD_REF = 4 @ tools/changelog/aggregate.py:460-461. They belong to the roll pinning, not to this item, and are reversible exit codes.

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because a changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope exposes write access for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:125 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only that leading token. The literal is right; the order it is consulted in is the supplemental observation above.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:126 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge. The literal is right for a squash landing; it also matches a contributor's branch commit, per the supplemental observation above.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:131 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:887 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:905 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2060.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 309), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:120; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:116 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:982.

**VERIFY: FAIL** — row 8: the acceptance-transition run at 61e68411ff93 accepted the approved descriptor and ran all 16 rows. Fifteen passed. Row 8 prints `4`, not `3` or fewer, because dec477ef4 (#5701) added `import subprocess` at tools/changelog/aggregate.py:101. The item does not advance; the failure is routed as a bug. Status stays `implemented`.

### Non-implementer verifier re-run — 2026-11-10, merged main 612750a12406f19a96a83e6ea7687d794f772f9f, acceptance-transition run

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#5946. The run was woken by a change to the item's inputs. Admission: `deskdispatch --check-verifier` admitted the run at the source above (exit 0), with the home clean, before any row ran. The witness below was written by one host invocation of the installed `statusgen verifyrun` (release binary v1.0.81, not a build from this tree) on darwin arm64, offline (`KUBECONFIG=/dev/null`), with `--acceptance-record <descriptor> --acceptance-forge --rows 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16`. The descriptor sat outside the home and carries the same coordinates and approval as the 2026-11-08 run: delivery=c856fec8136b (#941), base=a906f6200ed1, original=a247bec9993c, amendment f6d3a9570e1b, approval on #5728. The runner read the approval, accepted the descriptor before any row ran, and wrote the `Acceptance-Changes`, `Verification-Table` and `Acceptance-Transition` lines below itself. The forge read was scoped to that one process, and admitted rows ran under the pinned row-environment strip. No row is classed check:ci, so no container run was made. `deskpathguard rederive` reports 16 rows and 0 author-added rows. Each Runner cell carries `reads could-not-check: recorder is Linux-only (darwin)`: v1.0.81's read recorder does not run on this platform, so no per-row read record exists. That annotation is the runner's own and changes no row result.

What changed since the 2026-11-08 run at 61e68411ff93: #5773 (for #5770) changed two delivered paths. Commit 74c2ec60b removed `import subprocess` from aggregate.py and routed `_fragments_at_ref` through a new `_git_bytes` helper over os.popen (aggregate.py:275-294). Both commits added aggregate_test.sh cases (R3d-R3g: a shell-shaped ref, git not runnable, and quoted work-tree and fragment-dir paths), so the suite now runs 31 cases, up from 27. The release workflow, credit-identity.sh, check.sh and both READMEs are byte-identical to 61e68411ff93.

Result. Rows 1-15 pass, and row 8's earlier failure is repaired. Row 16 is could-not-check. verifyrun records it as `fail exit=2` because the Expect needs exit 0, but the instrument reports COULD-NOT-CHECK and says that no routing claim was corroborated and none was disproved. Its output, reproduced at this commit in a clean checkout, is `statusgen: --consumers: COULD-NOT-CHECK: assay:assay:contributor-trust:09 is not in the diff against 612750a12406f19a96a83e6ea7687d794f772f9f, and the brief's delivery could not be derived: the committed Evidence names more than one delivery; this instrument does not choose between them.` The cause is in statusgen: `deriveConsumerDelivery` (statusgen/consumerdelivery.go:199-216) compares the whole (delivery, base, original) triple of every committed `Verification-Table:` marker. The four coordinate-only markers from earlier runs name original=a906f6200ed1, and the transition marker landed by the 2026-11-08 run names the approved original=a247bec9993c. Delivery and base are the same in all five. That landing created the second triple, which is why row 16 passed in that run and does not pass in this one. Appending another marker cannot clear the refusal. In a scratch clone at this commit, setting the older markers' original= to a247bec9993c makes the same command exit 0 with `summary: 5 corroborated, 0 disproved, 2 unchecked`. The blocker is filed as medici-finance/assay#5949. It needs either a statusgen fix (derive from delivery= and base= only, or prefer the transition marker) or a reviewed, approved definition repair of row 16 that pins `--delivery`/`--base`.

Primary-output inspection. After the witness, the verifier ran supplemental probes at the same commit and compared them with each Expect cell. They earn no acceptance credit. Rows whose output hash equals the 61e68411ff93 hash for the same row (7, 9, 10, 11, 13, 14, 15) printed byte-identical output. Row 12's hash differs because check_test.sh prints the absolute path of the checkout it ran in.

- Rows 1 and 3-6 (same suite): `aggregate_test: 31 passed, 0 failed`, exit 0, no `FAIL` line, one `thanks` line, and `ok` lines for C1, C2, C2b, C3, C4, C5, C6 and C7. Row 1 then prints `rc=0`.
- Row 2 (retired engine): `aggregate_test: 5 passed, 13 failed`, suite exit 1, so the row prints `rc=1` and exits 0. The FAIL lines are A1-A4, C1-C7, F1 and R6. No line contains `rc=0`.
- Row 7: aggregate.py exits 2 with `changelog: nothing to aggregate — …`, and the row prints `rc=2`.
- Row 8: the `_resolve_fragment_pr` guard matches (aggregate.py:305), and the count prints `3`. The three import lines are `import os`, `import re` and `import sys` at aggregate.py lines 99-101. The module docstring (aggregate.py:219) says it reaches git through os.popen, which now holds.
- Row 9: `fetch-depth: 0` at release workflow lines 905, 1644 and 2060, plus a comment line at 2226.
- Row 10: changelog README line 92, `**You need not credit the contributor by hand.** At release time the aggregator`.
- Row 11: changelog README line 115, and tools/changelog README lines 275, 280, 290, 293 and 305.
- Row 12: `check_test: 30 passed, 0 failed`, and `aggregate.py credits testdata-none` exits 0, so the row prints `rc=0`.
- Row 13: four lines, each a fragment name, a tab and a value: `merged-via-merge-commit.md` 4242, `merged-via-squash.md` 4343, `never-merged.md` `unresolved`, `squash-then-unrelated-merge.md` 5151.
- Row 14: `pull-requests: read` at release workflow lines 140, 887 and 2050, plus two comment lines (977, 2133).
- Row 15: exit 1, no output.
- Row 16: the witness hash (262f0b7c1282) was taken on the clean tree and equals the hash of a clean-tree reproduction. A supplemental pinned probe (`--delivery c856fec8136b… --base a906f6200ed1…`) exits 0 and prints `summary: 5 corroborated, 0 disproved, 2 unchecked`; no entry is marked disproved. This is not acceptance credit for row 16, whose command as written takes no pin.
- Rows 1-6 and 13 build the git-ignored fixture repository under tools/changelog/testdata. It was removed from the home after the run and after each probe.

Supplemental observation, no acceptance credit, carried from the 2026-10-30 run and unchanged: on a merge-commit landing the resolver prefers the adding commit's own subject to the landing merge's (now tools/changelog/aggregate.py:342-346). A contributor-written `(#N)` subject can therefore name the wrong pull request's author. No Verify row covers it; it is tracked as #5080.

Acceptance-Changes: 1=Command,2=Command,3=Command,4=Command,5=Command,6=Command,7=Command,8=Command,10=Command,12=Command,13=Command,15=Command
Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a247bec9993cb2c36bb62b7e9cb4adc6eb50f035
Acceptance-Transition: amendment=f6d3a9570e1bbef78be930c19235c443a9e89369 approval=https://github.com/medici-finance/assay/issues/5728#issuecomment-6715531769

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/changelog && if grep -q -e 'C5 credits resolves' aggregate_test.sh; then ./aggregate_test.sh; rc=$?; echo rc=$rc; exit $rc; else exit 3; fi` | pass exit=0 | sha256:75ac9702390b | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/changelog && if grep -q -e 'C1 external-authored' aggregate_test.sh; then AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; rc=$?; echo rc=$rc; test "$rc" != 0; else exit 3; fi` | pass exit=0 | sha256:5b5af0c1fc73 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C1 ' <<<"$out"` | pass exit=0 | sha256:585e44de1e89 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C2 ' <<<"$out"` | pass exit=0 | sha256:585e44de1e89 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C3 ' <<<"$out"` | pass exit=0 | sha256:585e44de1e89 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C4 ' <<<"$out"` | pass exit=0 | sha256:585e44de1e89 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/changelog && out=$(python3 aggregate.py highlights testdata-none CHANGELOG-none --credits testdata-none.map 2>&1); rc=$?; case $out in *'nothing to aggregate'*) echo "rc=$rc"; test "$rc" = 2 ;; *) echo "rc=other:$rc"; exit 1 ;; esac` | pass exit=0 | sha256:9830ce9d4090 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/changelog && git -C ../.. grep -q -e '_resolve_fragment_pr' -- tools/changelog/aggregate.py && git -C ../.. grep -h -c 'import ' -- tools/changelog/aggregate.py` | pass exit=0 | sha256:1121cfccd591 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:6ffff039d11b | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -n -i 'need not credit the contributor by hand' changelog/README.md` | pass exit=0 | sha256:342c54e810d3 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:3f3ff3c937db | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/changelog && ./check_test.sh && python3 aggregate.py credits testdata-none >/dev/null; rc=$?; echo rc=$rc; exit $rc` | pass exit=0 | sha256:08a4eb9004ab | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/changelog && test -x testdata/make-credits-fixture.sh && ./testdata/make-credits-fixture.sh >/dev/null && out=$(python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1) && printf '%s\n' "$out" && grep -q -E '^never-merged[.]md[[:space:]]+unresolved$' <<<"$out"` | pass exit=0 | sha256:9d69237515e7 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:494d67b56663 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 15 | `if git -C . grep -q 'pull-requests: read' -- .github/workflows/release.yml; then git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml; else exit 3; fi` | pass exit=1 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | fail exit=2 | sha256:262f0b7c1282 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406f19a96a83e6ea7687d794f772f9f (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5946 run=d0f56cf7556eda42baaeb95f69f5eafb5af348f863d8318e7f18c7d81ccefa62 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at 612750a12406. The frontmatter answers `no` to every risk question, including irreversible, but the work touches the release workflow, so the step applies. No literal of this item changed since the last run. The aggregate.py literals moved up one line when `import subprocess` was removed. Literals introduced by #941, #949 and #980 that are still on main, each re-read at its current line:

1. pull-requests = read @ .github/workflows/release.yml:887 (artifacts job, the credit resolution) and :2050 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130.
5. fetch-depth = 0 @ .github/workflows/release.yml:905 and :2060.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115.
10. curl --retry 3 @ .github/workflows/release.yml:982 and :2138 (the credit steps).

Later changes outside this item: EXIT_DUPLICATE_TAG = 3 and EXIT_BAD_REF = 4 @ tools/changelog/aggregate.py:490-491 (#5701), and _SHELL_NOT_FOUND = 127 @ tools/changelog/aggregate.py:275 (#5773). They belong to the roll pinning and its git helper, not to this item, and are reversible exit codes.

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because a changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope exposes write access for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only that leading token. The literal is right; the order it is consulted in is the supplemental observation above.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge. The literal is right for a squash landing; it also matches a contributor's branch commit, per the supplemental observation above.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:887 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:905 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2060.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 309), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:982.

**VERIFY: BLOCKED** — row 16 could-not-check: the acceptance-transition run at 612750a12406 accepted the approved descriptor and ran all 16 rows. Rows 1-15 pass, including row 8, which #5773 repaired. Row 16's instrument exits 2 with COULD-NOT-CHECK because the committed Evidence's `Verification-Table:` markers disagree on `original=` alone, and `statusgen --consumers` will not choose between them. It corroborated nothing and disproved nothing. The blocker is filed as medici-finance/assay#5949, for a statusgen fix or an approved repair of row 16. No obligation was observed to fail. Status stays `implemented`.

### Non-implementer verifier re-run — 2026-11-15, merged main aed2e35c4c87940456c723e428d2a9356718346b, acceptance-transition run

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#6526. The run was woken by a change to the item's declared inputs: the Go toolchain bump 1.27.3 to 1.27.4 (#6258) and later merges. Admission: `deskdispatch --check-verifier` admitted the run at the source above (exit 0), with the home clean, before any row ran. The witness below was written by one host invocation of the installed `statusgen verifyrun` (release binary v1.0.84, not a build from this tree) on darwin arm64, offline (`KUBECONFIG=/dev/null`), with `--acceptance-record <descriptor> --acceptance-forge --rows 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16`. The descriptor sat outside the home and carries the same coordinates and approval as the 2026-11-08 and 2026-11-10 runs: delivery=c856fec8136b (#941), base=a906f6200ed1, original=a247bec9993c, amendment f6d3a9570e1b, approval on #5728. The runner read the approval, accepted the descriptor before any row ran, and wrote the `Acceptance-Changes`, `Verification-Table`, `Acceptance-Transition` and `Verification-Attestation` lines below itself. The forge read was scoped to that one process, and admitted rows ran under the pinned row-environment strip. No row is classed check:ci, so no container run was made. `deskpathguard rederive` reports 16 rows and 0 author-added rows. Each Runner cell carries `reads could-not-check: recorder is Linux-only (darwin)`: v1.0.84's read recorder does not run on this platform, so no per-row read record exists. That annotation is the runner's own and changes no row result.

Two earlier invocations in this dispatch refused before any row ran, because the approval read had no usable forge credential (first none set, then a malformed one). Neither ran a row or wrote a witness.

What changed since the 2026-11-10 run at 612750a12406: of the delivered paths, only the release workflow changed, and only in its `GO_VERSION` and three `GO_SHA256` lines (b20a5b453, #6258). aggregate.py, aggregate_test.sh, credit-identity.sh, check.sh, check_test.sh and both READMEs are byte-identical to 612750a12406. statusgen/consumerdelivery.go also changed on main (6eae1603b, 3ec6e55e0), but row 16 runs the installed v1.0.84 binary, which still refuses as described below.

Result. Rows 1-15 pass. Row 16 is could-not-check, on the same cause as the 2026-11-10 run. verifyrun records it as `fail exit=2` because the Expect needs exit 0, but the instrument reports COULD-NOT-CHECK and says that no routing claim was corroborated and none was disproved. Reproduced at this commit in a clean scratch clone, its message is `statusgen: --consumers: COULD-NOT-CHECK: assay:assay:contributor-trust:09 is not in the diff against 876ca4bca37c465d80158bc8c11a5f9346736ef0, and the brief's delivery could not be derived: the committed Evidence names more than one delivery; this instrument does not choose between them. No routing claim was corroborated and none was disproved.` The committed `Verification-Table:` markers still disagree on original= alone (four coordinate-only markers name a906f6200ed1, the two transition markers name a247bec9993c), which is the refusal filed as medici-finance/assay#5949, still open. It needs either a statusgen fix or a reviewed, approved definition repair of row 16 that pins `--delivery`/`--base`.

Primary-output inspection. After the witness, the verifier ran supplemental probes in a clean scratch clone at the same commit and compared them with each Expect cell. They earn no acceptance credit. Rows 7, 8, 9, 10, 11, 13, 14 and 15 have the same witness hash as the 2026-11-10 run for the same row and printed the same output. The hashes for rows 1-6 and 12 differ from that run because the suites print the absolute path of the checkout they ran in. Row 16's hash differs because the diff base named in its message moved with main; the clone's reproduction does not repeat the witness hash, because the config echo line it prints differs between the two checkouts.

- Rows 1 and 3-6 (same suite): `aggregate_test: 31 passed, 0 failed`, exit 0, no `FAIL` line, one `thanks` line, and `ok` lines for C1, C2, C2b, C3, C4, C5, C6 and C7. Row 1 then prints `rc=0`.
- Row 2 (retired engine): `aggregate_test: 5 passed, 13 failed`, suite exit 1, so the row prints `rc=1` and exits 0. The FAIL lines are A1-A4, C1-C7, F1 and R6. No line contains `rc=0`.
- Row 7: aggregate.py exits 2 with `changelog: nothing to aggregate — …`, and the row prints `rc=2`.
- Row 8: the `_resolve_fragment_pr` guard matches (aggregate.py:305), and the count prints `3`. The three import lines are `import os`, `import re` and `import sys` at aggregate.py lines 99-101.
- Row 9: `fetch-depth: 0` at release workflow lines 905, 1644 and 2060, plus a comment line at 2226.
- Row 10: changelog README line 92, `**You need not credit the contributor by hand.** At release time the aggregator`.
- Row 11: changelog README line 115, and tools/changelog README lines 275, 280, 290, 293 and 305.
- Row 12: `check_test: 30 passed, 0 failed`, and `aggregate.py credits testdata-none` exits 0, so the row prints `rc=0`.
- Row 13: four lines, each a fragment name, a tab and a value: `merged-via-merge-commit.md` 4242, `merged-via-squash.md` 4343, `never-merged.md` `unresolved`, `squash-then-unrelated-merge.md` 5151.
- Row 14: `pull-requests: read` at release workflow lines 140, 887 and 2050, plus two comment lines (977, 2133).
- Row 15: exit 1, no output.
- Rows 1-6 and 13 build the git-ignored fixture repository under tools/changelog/testdata. It was removed from the home after the witness run.

Supplemental observation, no acceptance credit, carried from the 2026-10-30 run and unchanged: on a merge-commit landing the resolver prefers the adding commit's own subject to the landing merge's (tools/changelog/aggregate.py:342-346). A contributor-written `(#N)` subject can therefore name the wrong pull request's author. No Verify row covers it; it is tracked as #5080.

Acceptance-Changes: 1=Command,2=Command,3=Command,4=Command,5=Command,6=Command,7=Command,8=Command,10=Command,12=Command,13=Command,15=Command
Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a247bec9993cb2c36bb62b7e9cb4adc6eb50f035
Acceptance-Transition: amendment=f6d3a9570e1bbef78be930c19235c443a9e89369 approval=https://github.com/medici-finance/assay/issues/5728#issuecomment-6715531769

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/changelog && if grep -q -e 'C5 credits resolves' aggregate_test.sh; then ./aggregate_test.sh; rc=$?; echo rc=$rc; exit $rc; else exit 3; fi` | pass exit=0 | sha256:d1fed230dffa | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/changelog && if grep -q -e 'C1 external-authored' aggregate_test.sh; then AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; rc=$?; echo rc=$rc; test "$rc" != 0; else exit 3; fi` | pass exit=0 | sha256:92cdbc84795d | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C1 ' <<<"$out"` | pass exit=0 | sha256:e605c334a0f4 | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C2 ' <<<"$out"` | pass exit=0 | sha256:e605c334a0f4 | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C3 ' <<<"$out"` | pass exit=0 | sha256:e605c334a0f4 | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C4 ' <<<"$out"` | pass exit=0 | sha256:e605c334a0f4 | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/changelog && out=$(python3 aggregate.py highlights testdata-none CHANGELOG-none --credits testdata-none.map 2>&1); rc=$?; case $out in *'nothing to aggregate'*) echo "rc=$rc"; test "$rc" = 2 ;; *) echo "rc=other:$rc"; exit 1 ;; esac` | pass exit=0 | sha256:9830ce9d4090 | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/changelog && git -C ../.. grep -q -e '_resolve_fragment_pr' -- tools/changelog/aggregate.py && git -C ../.. grep -h -c 'import ' -- tools/changelog/aggregate.py` | pass exit=0 | sha256:1121cfccd591 | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:6ffff039d11b | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -n -i 'need not credit the contributor by hand' changelog/README.md` | pass exit=0 | sha256:342c54e810d3 | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:3f3ff3c937db | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/changelog && ./check_test.sh && python3 aggregate.py credits testdata-none >/dev/null; rc=$?; echo rc=$rc; exit $rc` | pass exit=0 | sha256:8779a9247e6b | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/changelog && test -x testdata/make-credits-fixture.sh && ./testdata/make-credits-fixture.sh >/dev/null && out=$(python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1) && printf '%s\n' "$out" && grep -q -E '^never-merged[.]md[[:space:]]+unresolved$' <<<"$out"` | pass exit=0 | sha256:9d69237515e7 | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:494d67b56663 | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 15 | `if git -C . grep -q 'pull-requests: read' -- .github/workflows/release.yml; then git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml; else exit 3; fi` | pass exit=1 | sha256:e3b0c44298fc | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | fail exit=2 | sha256:3c39a0c1cd7f | 2026-11-15 | assay-verifier-app[bot] @ aed2e35c4c87940456c723e428d2a9356718346b (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6526 run=2f85fa7bcc00ab1921a35aa90c801cef265cb3d43da652f718401950ccda8284 source=aed2e35c4c87940456c723e428d2a9356718346b brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at aed2e35c4c87. The frontmatter answers `no` to every risk question, including irreversible, but the work touches the release workflow, so the step applies. No literal of this item changed since the 2026-11-10 run, and each is at the same line. The only change on a delivered path is the release workflow's GO_VERSION = "1.27.4" and its three GO_SHA256 pins (#6258), which belong to the toolchain install, not to this item. Literals introduced by #941, #949 and #980 that are still on main, each re-read at its current line:

1. pull-requests = read @ .github/workflows/release.yml:887 (artifacts job, the credit resolution) and :2050 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130.
5. fetch-depth = 0 @ .github/workflows/release.yml:905 and :2060.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115.
10. curl --retry 3 @ .github/workflows/release.yml:982 and :2138 (the credit steps).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because a changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope exposes write access for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only that leading token. The literal is right; the order it is consulted in is the supplemental observation above.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge. The literal is right for a squash landing; it also matches a contributor's branch commit, per the supplemental observation above.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:887 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:905 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2060.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 309), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:982.

**VERIFY: BLOCKED** — row 16 could-not-check: the acceptance-transition run at aed2e35c4c87 accepted the approved descriptor and ran all 16 rows. Rows 1-15 pass. Row 16's instrument exits 2 with COULD-NOT-CHECK because the committed Evidence's `Verification-Table:` markers disagree on `original=` alone, and `statusgen --consumers` will not choose between them. It corroborated nothing and disproved nothing. The blocker is medici-finance/assay#5949, still open, for a statusgen fix or an approved repair of row 16. No obligation was observed to fail. Status stays `implemented`.

### Non-implementer verifier re-run — 2026-11-18, merged main 283b024f33318f1d811b8e0f42df6f7f63608fa8, acceptance-transition run

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#6905. Admission: `deskdispatch --check-verifier` admitted the run at the source above (exit 0), with the home clean, before any row ran. The witness below was written by one host invocation of the installed `statusgen verifyrun` (release binary v1.0.87, not a build from this tree) on darwin arm64, offline (`KUBECONFIG=/dev/null`), started 2026-11-18T15:09:02Z and finished 2026-11-18T15:09:57Z, with `--acceptance-record <descriptor> --acceptance-forge --rows 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16`. The descriptor sat outside the home and carries the same coordinates and approval as the 2026-11-08, 2026-11-10 and 2026-11-15 runs: delivery=c856fec8136b (#941), base=a906f6200ed1 (its only parent), original=a247bec9993c, amendment f6d3a9570e1b, approval on #5728. The runner read the approval, accepted the descriptor before any row ran, and wrote the `Acceptance-Changes`, `Verification-Table`, `Acceptance-Transition` and `Verification-Attestation` lines below itself. The forge read was scoped to that one process. No row is classed check:ci, so the container bracket does not apply and no container run was made; the host selection covers the whole table. `deskpathguard rederive` reports 16 rows and 0 author-added rows. The Runner cells' `reads could-not-check: recorder is Linux-only (darwin)` annotation is the runner's own and changes no row result. This was the only attempt in this dispatch.

What changed since the 2026-11-15 run at aed2e35c4c87: of the delivered paths, only the release workflow changed, by seven added lines in the desk-tools tarball staging loop (564de5008, #6604, MANIFEST.sha256). Every workflow line after line 1309 moved down by seven. aggregate.py, aggregate_test.sh, credit-identity.sh, check.sh, check_test.sh, both READMEs and statusgen/consumerdelivery.go are byte-identical to aed2e35c4c87. medici-finance/assay#5949 is still open.

Result. Rows 1-15 pass. Row 16 is could-not-check, on the same cause as the 2026-11-10 and 2026-11-15 runs. verifyrun records it as `fail exit=2` because the Expect needs exit 0, but the instrument reports COULD-NOT-CHECK and says that no routing claim was corroborated and none was disproved. Reproduced at this commit in a clean scratch clone, its message is `statusgen: --consumers: COULD-NOT-CHECK: assay:assay:contributor-trust:09 is not in the diff against 1db3085ddbdc8314ab46cdcd8a0ac4e256580d68, and the brief's delivery could not be derived: the committed Evidence names more than one delivery; this instrument does not choose between them. No routing claim was corroborated and none was disproved.` The committed Evidence at this commit holds seven `Verification-Table:` markers: four name original=a906f6200ed1 and three name original=a247bec9993c, with delivery and base the same in all seven. This run's marker adds a fourth of the second kind, so it cannot clear the refusal by itself.

Supplemental observations at the same commit, in a clean scratch clone outside the home. They earn no acceptance credit. Rows 7, 8, 10, 11, 13 and 15 have the same witness hash as the 2026-11-15 run. Rows 9 and 14 differ only because the workflow's line numbers moved. Rows 1-6 and 12 differ because the suites print the absolute path of the checkout they ran in, and row 16 because its diff base moved with main.

| Observation | Result | Date | Runner |
|-------------|--------|------|--------|
| Rows 1 and 3-6 suite output (no acceptance credit) | `aggregate_test: 31 passed, 0 failed`, exit 0, no line starting FAIL, `ok` lines for C1, C2, C2b, C3, C4, C5, C6 and C7; C1's line carries the thanks credit | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 2 retired-engine output (no acceptance credit) | `aggregate_test: 5 passed, 13 failed`, suite exit 1, so the row prints rc=1 and exits 0; FAIL lines are A1-A4, C1-C7, F1 and R6; no line contains rc=0 | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 7 output (no acceptance credit) | aggregate.py exits 2 with `changelog: nothing to aggregate — …`, the row prints rc=2 | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 8 output (no acceptance credit) | the guard matches at aggregate.py line 305; the count prints 3; the import lines are os, re and sys at aggregate.py lines 99-101 | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 9 output (no acceptance credit) | `fetch-depth: 0` at release workflow lines 905, 1651 and 2067, plus a comment line at 2233 | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 10 output (no acceptance credit) | changelog README line 92, `**You need not credit the contributor by hand.** At release time the aggregator` | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 11 output (no acceptance credit) | changelog README line 115, and tools/changelog README lines 275, 280, 290, 293 and 305 | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 12 output (no acceptance credit) | `check_test: 30 passed, 0 failed`; `aggregate.py credits testdata-none` exits 0, so the row prints rc=0 | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 13 output (no acceptance credit) | four tab-separated lines: merged-via-merge-commit.md 4242, merged-via-squash.md 4343, never-merged.md unresolved, squash-then-unrelated-merge.md 5151 | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 14 output (no acceptance credit) | `pull-requests: read` at release workflow lines 140, 887 and 2057, plus two comment lines (977, 2140) | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 15 output (no acceptance credit) | exit 1, no output | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 16 pinned probe (no acceptance credit) | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09 --delivery c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d` exits 0 with `summary: 5 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing`; the two unchecked entries are the brief's own out-of-scope claims | 2026-11-18 | assay-verifier-app[bot] (on-behalf-of human:ian) |

Rows 1-6 and 13 build the git-ignored fixture repository under tools/changelog/testdata. It was removed from the home after the witness run.

Supplemental observation, no acceptance credit, carried from the 2026-10-30 run and unchanged: on a merge-commit landing the resolver prefers the adding commit's own subject to the landing merge's (tools/changelog/aggregate.py:342-346). It is tracked as #5080.

Acceptance-Changes: 1=Command,2=Command,3=Command,4=Command,5=Command,6=Command,7=Command,8=Command,10=Command,12=Command,13=Command,15=Command
Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a247bec9993cb2c36bb62b7e9cb4adc6eb50f035
Acceptance-Transition: amendment=f6d3a9570e1bbef78be930c19235c443a9e89369 approval=https://github.com/medici-finance/assay/issues/5728#issuecomment-6715531769

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/changelog && if grep -q -e 'C5 credits resolves' aggregate_test.sh; then ./aggregate_test.sh; rc=$?; echo rc=$rc; exit $rc; else exit 3; fi` | pass exit=0 | sha256:728a9c0940dd | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/changelog && if grep -q -e 'C1 external-authored' aggregate_test.sh; then AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; rc=$?; echo rc=$rc; test "$rc" != 0; else exit 3; fi` | pass exit=0 | sha256:cab31ff99e6e | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C1 ' <<<"$out"` | pass exit=0 | sha256:eac64001cb48 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C2 ' <<<"$out"` | pass exit=0 | sha256:eac64001cb48 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C3 ' <<<"$out"` | pass exit=0 | sha256:eac64001cb48 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C4 ' <<<"$out"` | pass exit=0 | sha256:eac64001cb48 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/changelog && out=$(python3 aggregate.py highlights testdata-none CHANGELOG-none --credits testdata-none.map 2>&1); rc=$?; case $out in *'nothing to aggregate'*) echo "rc=$rc"; test "$rc" = 2 ;; *) echo "rc=other:$rc"; exit 1 ;; esac` | pass exit=0 | sha256:9830ce9d4090 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/changelog && git -C ../.. grep -q -e '_resolve_fragment_pr' -- tools/changelog/aggregate.py && git -C ../.. grep -h -c 'import ' -- tools/changelog/aggregate.py` | pass exit=0 | sha256:1121cfccd591 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:bd27a810056d | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -n -i 'need not credit the contributor by hand' changelog/README.md` | pass exit=0 | sha256:342c54e810d3 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:3f3ff3c937db | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/changelog && ./check_test.sh && python3 aggregate.py credits testdata-none >/dev/null; rc=$?; echo rc=$rc; exit $rc` | pass exit=0 | sha256:cfa634526fb6 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/changelog && test -x testdata/make-credits-fixture.sh && ./testdata/make-credits-fixture.sh >/dev/null && out=$(python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1) && printf '%s\n' "$out" && grep -q -E '^never-merged[.]md[[:space:]]+unresolved$' <<<"$out"` | pass exit=0 | sha256:9d69237515e7 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:bbf7aa063271 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 15 | `if git -C . grep -q 'pull-requests: read' -- .github/workflows/release.yml; then git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml; else exit 3; fi` | pass exit=1 | sha256:e3b0c44298fc | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | fail exit=2 | sha256:327c44e29243 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f33318f1d811b8e0f42df6f7f63608fa8 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6905 run=dd9a2ed1910186499c2911269b1f51871357baf104bd03a765f379ce15f78655 source=283b024f33318f1d811b8e0f42df6f7f63608fa8 brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at 283b024f3331. The frontmatter answers `no` to every risk question, including irreversible, but the work touches the release workflow, so the step applies. No literal of this item changed since the 2026-11-15 run. The only change on a delivered path is the seven-line MANIFEST.sha256 addition to the release workflow (#6604), which belongs to the desk-tools tarball staging, not to this item; it moved the workflow lines after 1309 down by seven. Literals introduced by #941, #949 and #980 that are still on main, each re-read at its current line:

1. pull-requests = read @ .github/workflows/release.yml:887 (artifacts job, the credit resolution) and :2057 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130.
5. fetch-depth = 0 @ .github/workflows/release.yml:905 and :2067.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115.
10. curl --retry 3 @ .github/workflows/release.yml:982 and :2145 (the credit steps).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because a changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope exposes write access for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only that leading token. The literal is right; the order it is consulted in is the supplemental observation above.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:887 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:905 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2067.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 309), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:982.

**VERIFY: BLOCKED** — row 16 could-not-check: the acceptance-transition run at 283b024f3331 accepted the approved descriptor and ran all 16 rows. Rows 1-15 pass. Row 16's instrument exits 2 with COULD-NOT-CHECK because the committed Evidence's `Verification-Table:` markers disagree on `original=` alone, and `statusgen --consumers` (v1.0.87) will not choose between them. It corroborated nothing and disproved nothing; the pinned supplemental probe shows 5 corroborated, 0 disproved. The blocker is medici-finance/assay#5949, still open, for a statusgen fix or an approved repair of row 16. No obligation was observed to fail. Status stays `implemented`.

### Non-implementer verifier re-run — 2026-11-19, merged main 44a02f3dc7ab850eec2143981f060769ca9b492c, acceptance-transition run

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#7149. Admission: `deskdispatch --check-verifier` admitted the run at the source above (exit 0), with the home clean, before any row ran. The witness below was written by one host invocation of the installed `statusgen verifyrun` (release binary v1.0.88, not a build from this tree) on darwin arm64, offline (`KUBECONFIG=/dev/null`), started 2026-11-19T04:54:19Z and finished 2026-11-19T04:54:50Z, with `--acceptance-record <descriptor> --acceptance-forge --rows 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16`. The descriptor sat outside the home and carries the same coordinates and approval as the 2026-11-08 to 2026-11-18 transition runs: delivery=c856fec8136b (#941), base=a906f6200ed1 (its only parent), original=a247bec9993c, amendment f6d3a9570e1b, approval on #5728. Re-checked here: the delivery is on HEAD's first-parent chain, the original is an ancestor of the base, the Verify section is identical at the original, the base and the delivery, and it is identical at the amendment and at HEAD. The runner read the approval, accepted the descriptor before any row ran, and wrote the `Acceptance-Changes`, `Verification-Table`, `Acceptance-Transition` and `Verification-Attestation` lines below itself. The forge read was scoped to that one process. No row is classed check:ci, so the container bracket does not apply and no container run was made; the host selection covers the whole table. `deskpathguard rederive` reports 16 rows and 0 author-added rows. The Runner cells' `reads could-not-check: recorder is Linux-only (darwin)` annotation is the runner's own and changes no row result. This was the only attempt in this dispatch.

What changed since the 2026-11-18 run at 283b024f3331: of the delivered paths, only the release workflow changed, in the CI test-matrix comments and legs (88654b8889, a muhar-bodycheck leg split out), which moved every workflow line after line 524 down by two. Everything under tools/changelog (aggregate.py, aggregate_test.sh, credit-identity.sh, check.sh, check_test.sh, its README) and the changelog README are byte-identical to 283b024f3331. medici-finance/assay#5949 is still open (read from the forge this run).

Result. Rows 1-15 pass. Row 16 is could-not-check, on the same cause as the 2026-11-10, 2026-11-15 and 2026-11-18 runs. verifyrun records it as `fail exit=2` because the Expect needs exit 0, but the instrument reports COULD-NOT-CHECK and says that no routing claim was corroborated and none was disproved. Reproduced at this commit in a clean scratch clone, its message is `statusgen: --consumers: COULD-NOT-CHECK: assay:assay:contributor-trust:09 is not in the diff against c5df2f7f09bb355c9fcd4aad94994a781112c191, and the brief's delivery could not be derived: the committed Evidence names more than one delivery; this instrument does not choose between them. No routing claim was corroborated and none was disproved.` The committed Evidence still holds `Verification-Table:` markers that differ only in original= (a906f6200ed1 against a247bec9993c), and this run's marker adds another of the second kind, so it cannot clear the refusal by itself.

Supplemental observations at the same commit, in a clean scratch clone outside the home at a canonical (non-symlinked) path. They earn no acceptance credit. Row 1-6 output assertions (no line starting FAIL, rc=0 absent on the retired engine, C1 carrying thanks) were inspected here because the witness records only an output hash.

| Observation | Result | Date | Runner |
|-------------|--------|------|--------|
| Rows 1 and 3-6 suite output (no acceptance credit) | `aggregate_test: 31 passed, 0 failed`, exit 0, no line starting FAIL, `ok` lines for C1, C2, C2b, C3, C4, C5, C6 and C7; C1's line carries the thanks credit | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 2 retired-engine output (no acceptance credit) | `aggregate_test: 5 passed, 13 failed`, suite exit 1, so the row prints rc=1 and exits 0; FAIL lines are A1-A4, C1-C7, F1 and R6; no line contains rc=0 | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 7 output (no acceptance credit) | aggregate.py exits 2 with `changelog: nothing to aggregate — …`, the row prints rc=2 | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 8 output (no acceptance credit) | the guard matches at aggregate.py line 305; the count prints 3; the import lines are os, re and sys at aggregate.py lines 99-101 | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 9 output (no acceptance credit) | `fetch-depth: 0` at release workflow lines 907, 1653 and 2069, plus a comment line at 2235 | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 10 output (no acceptance credit) | changelog README line 92, `**You need not credit the contributor by hand.** At release time the aggregator` | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 11 output (no acceptance credit) | changelog README line 115, and tools/changelog README lines 275, 280, 290, 293 and 305 | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 12 output (no acceptance credit) | `check_test: 30 passed, 0 failed`; `aggregate.py credits testdata-none` exits 0, so the row prints rc=0 | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 13 output (no acceptance credit) | four tab-separated lines: merged-via-merge-commit.md 4242, merged-via-squash.md 4343, never-merged.md unresolved, squash-then-unrelated-merge.md 5151 | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 14 output (no acceptance credit) | `pull-requests: read` at release workflow lines 140, 889 and 2059, plus two comment lines (979, 2142) | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 15 output (no acceptance credit) | exit 1, no output | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 16 pinned probe (no acceptance credit) | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09 --delivery c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 --base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d` exits 0 with `summary: 5 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing`; the two unchecked entries are the brief's own out-of-scope claims | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Symlinked-path suite run (no acceptance credit) | the same suite run from the scratch clone through a symlinked parent (/tmp, which resolves to /private/tmp) reports `28 passed, 3 failed`: C5, C6 and C7 fail because `credits` marks every fixture fragment unresolved. Run from the canonical path it reports 31 passed. The home is at a canonical path, so the witness is unaffected; the failure is in the fail-closed direction (no credit, never a wrong one) | 2026-11-19 | assay-verifier-app[bot] (on-behalf-of human:ian) |

Rows 1-6 and 13 build the git-ignored fixture repository under tools/changelog/testdata. It was removed from the home after the witness run.

Supplemental observation, no acceptance credit, carried from the 2026-10-30 run and unchanged: on a merge-commit landing the resolver prefers the adding commit's own subject to the landing merge's (tools/changelog/aggregate.py:342-346). It is tracked as #5080.

Acceptance-Changes: 1=Command,2=Command,3=Command,4=Command,5=Command,6=Command,7=Command,8=Command,10=Command,12=Command,13=Command,15=Command
Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a247bec9993cb2c36bb62b7e9cb4adc6eb50f035
Acceptance-Transition: amendment=f6d3a9570e1bbef78be930c19235c443a9e89369 approval=https://github.com/medici-finance/assay/issues/5728#issuecomment-6715531769

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/changelog && if grep -q -e 'C5 credits resolves' aggregate_test.sh; then ./aggregate_test.sh; rc=$?; echo rc=$rc; exit $rc; else exit 3; fi` | pass exit=0 | sha256:866d36c760c5 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/changelog && if grep -q -e 'C1 external-authored' aggregate_test.sh; then AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; rc=$?; echo rc=$rc; test "$rc" != 0; else exit 3; fi` | pass exit=0 | sha256:a75f46222da2 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C1 ' <<<"$out"` | pass exit=0 | sha256:1a3b95f5bd75 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C2 ' <<<"$out"` | pass exit=0 | sha256:1a3b95f5bd75 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C3 ' <<<"$out"` | pass exit=0 | sha256:1a3b95f5bd75 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C4 ' <<<"$out"` | pass exit=0 | sha256:1a3b95f5bd75 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/changelog && out=$(python3 aggregate.py highlights testdata-none CHANGELOG-none --credits testdata-none.map 2>&1); rc=$?; case $out in *'nothing to aggregate'*) echo "rc=$rc"; test "$rc" = 2 ;; *) echo "rc=other:$rc"; exit 1 ;; esac` | pass exit=0 | sha256:9830ce9d4090 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/changelog && git -C ../.. grep -q -e '_resolve_fragment_pr' -- tools/changelog/aggregate.py && git -C ../.. grep -h -c 'import ' -- tools/changelog/aggregate.py` | pass exit=0 | sha256:1121cfccd591 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:5f8365e7cab4 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -n -i 'need not credit the contributor by hand' changelog/README.md` | pass exit=0 | sha256:342c54e810d3 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:3f3ff3c937db | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/changelog && ./check_test.sh && python3 aggregate.py credits testdata-none >/dev/null; rc=$?; echo rc=$rc; exit $rc` | pass exit=0 | sha256:281e006dbac7 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/changelog && test -x testdata/make-credits-fixture.sh && ./testdata/make-credits-fixture.sh >/dev/null && out=$(python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1) && printf '%s\n' "$out" && grep -q -E '^never-merged[.]md[[:space:]]+unresolved$' <<<"$out"` | pass exit=0 | sha256:9d69237515e7 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:1f1dd6018f8d | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 15 | `if git -C . grep -q 'pull-requests: read' -- .github/workflows/release.yml; then git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml; else exit 3; fi` | pass exit=1 | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | fail exit=2 | sha256:45b1510bd4ee | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab850eec2143981f060769ca9b492c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7149 run=7b9cd3241b129d6a7cd264ee566574417a06a3e69c2000422b091bf527ad86e3 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Risk-value enumeration, read at 44a02f3dc7ab. The frontmatter answers `no` to every risk question, including irreversible, but the work touches the release workflow, so the step applies. No literal of this item changed since the 2026-11-18 run. The only change on a delivered path is the CI test-matrix edit to the release workflow (88654b8889), which belongs to the test legs, not to this item; it moved the workflow lines after 524 down by two. Literals introduced by #941, #949 and #980 that are still on main, each re-read at its current line:

1. pull-requests = read @ .github/workflows/release.yml:889 (artifacts job, the credit resolution) and :2059 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130.
5. fetch-depth = 0 @ .github/workflows/release.yml:907 and :2069.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115.
10. curl --retry 3 @ .github/workflows/release.yml:984 and :2147 (the credit steps).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because a changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope exposes write access for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only that leading token. The literal is right; the order it is consulted in is the supplemental observation above.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:889 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:907 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2069.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 309), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:984.

**VERIFY: BLOCKED** — row 16 could-not-check: the acceptance-transition run at 44a02f3dc7ab accepted the approved descriptor and ran all 16 rows. Rows 1-15 pass. Row 16's instrument exits 2 with COULD-NOT-CHECK because the committed Evidence's `Verification-Table:` markers disagree on `original=` alone, and `statusgen --consumers` (v1.0.88) will not choose between them. It corroborated nothing and disproved nothing; the pinned supplemental probe shows 5 corroborated, 0 disproved. The blocker is medici-finance/assay#5949, still open, for a statusgen fix or an approved repair of row 16. No obligation was observed to fail. Status stays `implemented`.
### Non-implementer verifier re-run — 2026-12-14, merged main 56d93ff7ef6413fa00fea251a7375e4a7196caad, acceptance-transition run

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#8830. Admission: `deskdispatch --check-verifier` admitted the run at the source above (exit 0), with the home clean, before any row ran, and admitted it again after the run with the home clean. The witness below was written by one host invocation of the installed `statusgen verifyrun` (release binary v1.0.101, not a build from this tree) on darwin arm64, offline (`KUBECONFIG=/dev/null`), started 2026-12-14T00:16:32Z and finished 2026-12-14T00:17:02Z, with `--acceptance-record <descriptor> --acceptance-forge --rows 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16 --dry-run`, so the table was printed and not written into the brief. The descriptor sat outside the home and carries the same coordinates and approval as the 2026-11-08 to 2026-11-19 transition runs: delivery=c856fec8136b (#941), base=a906f6200ed1 (its only parent), original=a247bec9993c, amendment f6d3a9570e1b, approval on #5728. Re-checked here: the delivery is on HEAD's first-parent chain, the original is an ancestor of the base, and the amendment is an ancestor of HEAD. The runner read the approval, accepted the descriptor before any row ran, and wrote the `Acceptance-Changes`, `Verification-Table`, `Acceptance-Transition` and `Verification-Attestation` lines below itself. No row is classed check:ci, so the container bracket does not apply and no container run was made; the host selection covers the whole table. `deskpathguard rederive` reports 16 rows, 0 author-added, base 56d93ff7ef64. The Runner cells' `reads could-not-check: recorder is Linux-only (darwin)` annotation is the runner's own and changes no row result. This was the only attempt in this dispatch.

What changed since the 2026-11-19 run at 44a02f3dc7ab: under tools/changelog only changelog-check.yml and check_test.sh changed (the PR-gate check and its suite, outside this brief's deliverables); aggregate.py, aggregate_test.sh, credit-identity.sh, the fixture script and both READMEs are byte-identical. The release workflow changed one line (a statusgen go test timeout, line 585), which moved no line this brief's literals sit on. The installed statusgen moved from v1.0.88 to v1.0.101.

Result. Rows 1-15 pass. Row 16 is could-not-check on its check definition. With v1.0.101 the delivery derivation no longer refuses on the committed `Verification-Table:` markers that differ in original= (the medici-finance/assay#5949 cause does not reproduce at this commit). The row's command now evaluates the delivery a906f6200ed1..c856fec8136b, exits 0, and prints `summary: 4 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing`. But every evaluated delivery also prints the instrument's standing stderr qualification `PRODUCER-DELIVERY: COULD-NOT-CHECK — producer identity and implementation completeness are not evaluated` (docs/consumer-delivery-checks.md, the paragraph beginning "Every evaluated delivery writes", added 2026-11-03 in d7151932f1). Row 16's Expect forbids that token in the output, so verifyrun records `fail exit=0` and closure refuses the row. The instrument reports that it could not check producer identity, which is the third state, not an observed failure; the routing obligations the row names hold (exit 0, 0 disproved, corroborated present). No decision-register record in force at this commit supersedes the clause, so the row is held for a check-definition repair through an approved acceptance transition.

Producer delivery, established independently (no acceptance credit): the brief was delivered by c856fec8136b (#941, single-parent squash commit, first-parent on main), which shipped aggregate.py, aggregate_test.sh, credit-identity.sh, the fixture script, both READMEs and the release-workflow change as a patch file, and by cc4f9e22ca89 (#949), which applied that change to the release workflow. Row 16's UNCHECKED entry for the release workflow is that split: #941's diff does not touch the workflow. The other two UNCHECKED entries are the brief's own out-of-scope claims.

Supplemental observations at the same commit, in a scratch clone outside the home at a canonical (non-symlinked) path, started 2026-12-14T00:18:51Z and finished 2026-12-14T00:19:15Z. They earn no acceptance credit. Each row's exact command was run with bash from the clone root; every exit code equals the witness, and every output hash equals the witness hash once the clone's absolute path is replaced by the home's (rows 1-6 and 12 print the implementation path). The output assertions were inspected here because the witness records only an output hash.

| Observation | Result | Date | Runner |
|-------------|--------|------|--------|
| Rows 1 and 3-6 suite output (no acceptance credit) | `aggregate_test: 31 passed, 0 failed`, exit 0, no line contains FAIL, row 1 prints rc=0; `ok` lines for C1, C2, C2b, C3, C4, C5, C6 and C7; the only line carrying `thanks` is C1's | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 2 retired-engine output (no acceptance credit) | `aggregate_test: 5 passed, 13 failed`, suite exit 1, so the row prints rc=1 and exits 0; FAIL lines are A1-A4, C1-C7, F1 and R6; no line contains rc=0 | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 7 output (no acceptance credit) | the row prints rc=2 (aggregate.py's empty-fragments refusal matched `nothing to aggregate`) | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 8 output (no acceptance credit) | the guard matches; the count prints 3 | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 9 output (no acceptance credit) | `fetch-depth: 0` at release workflow lines 907, 1653 and 2069, plus a comment line at 2235 | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 10 output (no acceptance credit) | changelog README line 92, `**You need not credit the contributor by hand.** At release time the aggregator` | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 11 output (no acceptance credit) | changelog README line 115, and tools/changelog README lines 275, 280, 290, 293 and 305 | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 12 output (no acceptance credit) | `check_test: 31 passed, 0 failed`; `aggregate.py credits testdata-none` exits 0, so the row prints rc=0 | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 13 output (no acceptance credit) | four tab-separated lines: merged-via-merge-commit.md 4242, merged-via-squash.md 4343, never-merged.md unresolved, squash-then-unrelated-merge.md 5151 | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 14 output (no acceptance credit) | `pull-requests: read` at release workflow lines 140, 889 and 2059, plus two comment lines (979, 2142) | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 15 output (no acceptance credit) | exit 1, empty output | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| Row 16 output (no acceptance credit) | exit 0; first line `PRODUCER-DELIVERY: COULD-NOT-CHECK — producer identity and implementation completeness are not evaluated; …`; then `consumers corroboration — base a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d..c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 (immutable delivered snapshot)`; CORROBORATED aggregate.py, aggregate_test.sh, changelog README, tools/changelog README; UNCHECKED release workflow (self-route the delivery diff does not touch), check.sh and published CHANGELOG sections (both out-of-scope); `summary: 4 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing`; hash equals the witness sha256:ff24c8cbf654 | 2026-12-14 | assay-verifier-app[bot] (on-behalf-of human:ian) |

Rows 1-6 and 13 build the git-ignored fixture repository under tools/changelog/testdata. It was removed from the home after the witness run, and the home was admitted clean afterwards.

Supplemental observation, no acceptance credit, carried from the 2026-10-30 run and unchanged: on a merge-commit landing the resolver prefers the adding commit's own subject to the landing merge's (tools/changelog/aggregate.py:342-346). It is tracked as #5080.

Acceptance-Changes: 1=Command,2=Command,3=Command,4=Command,5=Command,6=Command,7=Command,8=Command,10=Command,12=Command,13=Command,15=Command
Verification-Table: delivery=c856fec8136b2ca3ff22ec8f63c2c27ed10b4cc8 base=a906f6200ed11b573bc7c8f6ae2a506bb0b29f1d original=a247bec9993cb2c36bb62b7e9cb4adc6eb50f035
Acceptance-Transition: amendment=f6d3a9570e1bbef78be930c19235c443a9e89369 approval=https://github.com/medici-finance/assay/issues/5728#issuecomment-6715531769

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/changelog && if grep -q -e 'C5 credits resolves' aggregate_test.sh; then ./aggregate_test.sh; rc=$?; echo rc=$rc; exit $rc; else exit 3; fi` | pass exit=0 | sha256:c5682be6882b | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/changelog && if grep -q -e 'C1 external-authored' aggregate_test.sh; then AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh; rc=$?; echo rc=$rc; test "$rc" != 0; else exit 3; fi` | pass exit=0 | sha256:a4693884e3de | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C1 ' <<<"$out"` | pass exit=0 | sha256:5fdefebdff0d | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C2 ' <<<"$out"` | pass exit=0 | sha256:5fdefebdff0d | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C3 ' <<<"$out"` | pass exit=0 | sha256:5fdefebdff0d | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/changelog && out=$(./aggregate_test.sh 2>&1); rc=$?; printf '%s\n' "$out"; test "$rc" = 0 && grep -q -E '^ok +- C4 ' <<<"$out"` | pass exit=0 | sha256:5fdefebdff0d | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/changelog && out=$(python3 aggregate.py highlights testdata-none CHANGELOG-none --credits testdata-none.map 2>&1); rc=$?; case $out in *'nothing to aggregate'*) echo "rc=$rc"; test "$rc" = 2 ;; *) echo "rc=other:$rc"; exit 1 ;; esac` | pass exit=0 | sha256:9830ce9d4090 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/changelog && git -C ../.. grep -q -e '_resolve_fragment_pr' -- tools/changelog/aggregate.py && git -C ../.. grep -h -c 'import ' -- tools/changelog/aggregate.py` | pass exit=0 | sha256:1121cfccd591 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `git -C . grep -n 'fetch-depth' -- .github/workflows/release.yml` | pass exit=0 | sha256:5f8365e7cab4 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 10 | `grep -n -i 'need not credit the contributor by hand' changelog/README.md` | pass exit=0 | sha256:342c54e810d3 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 11 | `grep -n -i 'opt-out' changelog/README.md tools/changelog/README.md` | pass exit=0 | sha256:3f3ff3c937db | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/changelog && ./check_test.sh && python3 aggregate.py credits testdata-none >/dev/null; rc=$?; echo rc=$rc; exit $rc` | pass exit=0 | sha256:4670ac062dcf | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/changelog && test -x testdata/make-credits-fixture.sh && ./testdata/make-credits-fixture.sh >/dev/null && out=$(python3 aggregate.py credits testdata/credits-fixture-repo/changelog 2>&1) && printf '%s\n' "$out" && grep -q -E '^never-merged[.]md[[:space:]]+unresolved$' <<<"$out"` | pass exit=0 | sha256:9d69237515e7 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 14 | `git -C . grep -n 'pull-requests: read' -- .github/workflows/release.yml` | pass exit=0 | sha256:1f1dd6018f8d | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 15 | `if git -C . grep -q 'pull-requests: read' -- .github/workflows/release.yml; then git -C . grep -n 'pull-requests: write' -- .github/workflows/release.yml; else exit 3; fi` | pass exit=1 | sha256:e3b0c44298fc | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 16 | `statusgen --root . --consumers --brief assay:assay:contributor-trust:09` | fail exit=0 | sha256:ff24c8cbf654 | 2026-12-14 | assay-verifier-app[bot] @ 56d93ff7ef6413fa00fea251a7375e4a7196caad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8830 run=5e5be97a2ceb4e24ae192ab433b62e29ee7e404e6f503d03a62e1481f6147978 source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/contributor-trust/brief-09-external-contributor-credit.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Risk-value enumeration, read at 56d93ff7ef64. The frontmatter answers `no` to every risk question, including irreversible, but the work touches the release workflow, so the step applies. No literal of this item changed since the 2026-11-19 run, and none moved line. Literals introduced by #941, #949 and #980 that are still on main, each re-read at its current line:

1. pull-requests = read @ .github/workflows/release.yml:889 (artifacts job, the credit resolution) and :2059 (changelog-roll job).
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130.
5. fetch-depth = 0 @ .github/workflows/release.yml:907 and :2069.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115.
10. curl --retry 3 @ .github/workflows/release.yml:984 and :2147 (the credit steps).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because a changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope exposes write access for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only that leading token. The literal is right; the order it is consulted in is the #5080 observation above.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:889 — the forge half only reads a pull request's author and body, which the read scope covers. Row 15 confirms the workflow has no `pull-requests: write` anywhere.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:907 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2069.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 309), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:984.

**VERIFY: BLOCKED** — row 16 could-not-check (check-definition): the acceptance-transition run at 56d93ff7ef64 accepted the approved descriptor and ran all 16 rows. Rows 1-15 pass. With statusgen v1.0.101 row 16 now evaluates the delivery, exits 0 and reports 4 corroborated, 0 disproved, 3 unchecked, but the output carries the instrument's standing `PRODUCER-DELIVERY: COULD-NOT-CHECK` qualification, which the delivered Expect forbids; verifyrun records `fail exit=0` and closure refuses the row. That token states that producer identity was not evaluated, not that an obligation failed. The row needs an approved check-definition repair (for example the pinned --delivery/--base form with an exact summary line, as docs/consumer-delivery-checks.md recommends). No obligation was observed to fail. Status stays `implemented`.

### Non-implementer verifier re-run — 2026-12-18, merged main cc23629afd1dcb132ebc59674cbcd84214de8e52, container-netns bracket (no witness written)

Run by a fresh, non-implementer verifier (claude-opus-5-5, strong tier) under attestation medici-finance/assay#9192 (run dccf8b71b534, source cc23629afd1d). This re-verify was woken by changed inputs. `deskdispatch --check-verifier` admitted the run at the source above (exit 0), with the home clean, before any row ran, and admitted it again after this Evidence edit. Every attempt used the installed `statusgen verifyrun` release binary v1.0.104 (not a build from this tree), offline (`KUBECONFIG=/dev/null`), in the host admission bracket with the container run on verify-runner digest sha256:41fdda8a038c (`--pull never --network none --read-only`). The image's own statusgen is also v1.0.104. The risk line is `no` on every question, so the run was not taken fail-first.

What changed since the 2026-12-14 run at 56d93ff7ef64:

- 17842dfb27 changed row 16's Expect from `COULD-NOT-CHECK` to `COULD-NOT-CHECK:` and moved the frontmatter `version: 2` to `3`. It landed through medici-finance/assay#8985 as merge 3cd12ef8f416, first-parent on main. That PR carries the acceptance-transition marker for this brief and asks for link 2 of the ordered chain: predecessor f6d3a9570e1b, amendment 3cd12ef8f416, `rows=16:Expect`.
- e02747c370 (medici-finance/assay#9121) added a `fetch-depth: 0` line for the release workflow's test-matrix job. That shifted the workflow's later literals by four lines. None of this brief's literals changed value.
- tools/changelog and changelog/README.md are byte-identical to 56d93ff7ef64.

Forge reads, each made with a verifier-App token scoped to one command:

- medici-finance/assay#5728 holds the link-1 approval: amendment f6d3a9570e1b, rows 1-8, 10, 12, 13 and 15.
- No approval comment for link 2 was found on medici-finance/assay#8985, on medici-finance/assay#8832 (open, no comments) or on any issue that carries the marker.

Admission refusal before any row (2026-12-18T16:59:20Z to 16:59:29Z, 0 rows run, so the outcome record does not count it as an attempt). It used `--open-bracket` with the link-1 descriptor (delivery c856fec8136b, base a906f6200ed1, original a247bec9993c, amendment f6d3a9570e1b, approval on medici-finance/assay#5728) and `--acceptance-forge`. It was refused before any receipt was written, exit 2: `statusgen verifyrun --open-bracket: refused, no receipt written: protected table: acceptance transition: current Verify differs from the approved amendment`. That is the expected answer while row 16's Expect amendment has no approved link 2.

Attempt 1 (2026-12-18T16:59:36Z to 17:17:57Z, all 16 rows ran, none credited). It used `--open-bracket` without a descriptor, with a fresh empty module cache, a git-history copy and a roster copy, all outside the home. The bracket opened at 16:59:58Z on tree sha256:b450fd4c7ec7 (module cache sha256:3c2a7f823efd, roster copy sha256:f95257488efc, git history sha256:a4e2512f7a13). The container run used exactly the flags the bracket printed. It ran the rows, then refused, exit 2: `statusgen verifyrun: the rows changed the mounted home (tree sha256:b450fd4c7ec7a0ac1d6c87323d72b416682b9bab7d0d1ef6c2161f6f1899fb96 before the rows, sha256:1a064d0d2ea8fa1b9a88cfac53d2b4f5fb54f33dd60d809df206a4e529c040af after, <nil>); no witness written`.

The only change in the home was the git-ignored fixture repository tools/changelog/testdata/credits-fixture-repo. The brief's own rows build it: rows 1-6 run aggregate_test.sh, which calls testdata/make-credits-fixture.sh, and row 13 calls that script directly. The verifier removed that row-generated fixture, and the home's tree read sha256:b450fd4c7ec7 again.

Attempt 2 (2026-12-18T17:19:07Z to 17:32:18Z, all 16 rows ran, none credited) repeated attempt 1 to test whether the refusal is deterministic. The bracket opened at 17:19:39Z on the same tree sha256:b450fd4c7ec7 (module cache sha256:3c2a7f823efd, roster copy sha256:f95257488efc, git history sha256:bb47fd8ff7a2). The container refused the same way, exit 2: `statusgen verifyrun: the rows changed the mounted home (tree sha256:b450fd4c7ec7a0ac1d6c87323d72b416682b9bab7d0d1ef6c2161f6f1899fb96 before the rows, sha256:f77028e67368c24675109da19d5da6d51648a504ab7ea304d1f560d358790b2e after, <nil>); no witness written`. The after-digest differs from attempt 1 because the fixture's commits carry fresh timestamps. The verifier removed the fixture again, and the home is clean.

Result. No witness exists, so the witness grades no row: all 16 rows are missing from any witness and are recorded as could-not-run, with no row result, output hash or bracket digest. No witness grade is reclassified here. Two independent blockers hold the brief:

1. Acceptance (human action). Row 16's Expect amendment (link 2: amendment 3cd12ef8f416, predecessor f6d3a9570e1b, `rows=16:Expect`) has no recorded approval. Until the driver posts the v2 approval on an issue that carries this brief's acceptance-transition marker, no run can earn closure credit for the amended table. The descriptor run is refused at admission, and a run without a descriptor cannot credit rows changed since the delivery.
2. Admission lane (check definition). The container-netns bracket mounts the home and refuses when the rows change it. Rows 1-6 and 13 always write the git-ignored fixture into tools/changelog/testdata, so this table cannot pass the bracket as written. The refusal is the tool's admission check, not a row result, so it is could-not-run, not a FAIL. Repair options are for the desk to choose: have the fixture script build into a temporary directory instead of the tree, or give the bracket a sanctioned allowance for named git-ignored scratch.

Earlier entries are unchanged. In the 2026-12-14 run, rows 1-15 passed, and row 16 failed only on the standing `PRODUCER-DELIVERY: COULD-NOT-CHECK` stderr notice. The amended Expect (`COULD-NOT-CHECK:` with the colon) no longer matches that notice. No deliverable defect was observed in this dispatch.

Ran by: non-implementer verifier on merged main

Risk-value enumeration, read at cc23629afd1d. The frontmatter answers `no` to every risk question, including irreversible, but the work touches the release workflow, so the step still applies. No literal changed value since the 2026-12-14 run. The release workflow lines below 546 moved by four. Literals introduced by medici-finance/assay#941, medici-finance/assay#949 and medici-finance/assay#980 that are still on main, each re-read at its current line:

1. pull-requests = read @ .github/workflows/release.yml:893 (artifacts job, the credit resolution) and :2063 (changelog-roll job). The job-level line at :140 is unchanged.
2. _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124.
3. _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125.
4. _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130.
5. fetch-depth = 0 @ .github/workflows/release.yml:911 and :2073. The new line at :546 belongs to the test-matrix job (medici-finance/assay#9121) and is not this brief's literal.
6. OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46, matched as a whole line by `grep -qxF` at line 83.
7. The bot patterns `*'[bot]'` and `app/*` → `skip:bot` @ tools/changelog/credit-identity.sh:116 and :117.
8. UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119.
9. CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115.
10. curl --retry 3 @ .github/workflows/release.yml:988 and :2151 (the credit steps).

Ranking. The hardest thing to undo is a published release that thanks the wrong person, because a changelog section is forward-only. That puts entries 2-4 and 7 first. Entry 1 comes next, since a widened scope exposes write access for as long as it lasts. Entries 5 and 6 follow. Entries 8-10 are a sentinel, wording and a retry count, all reversible with an edit, so they rank last.

RISK-VALUE: DERIVED — _MERGE_PR_RE = `^Merge pull request #(\d+) ` @ tools/changelog/aggregate.py:124 — the forge writes a merge-commit landing's subject as "Merge pull request #N from owner/branch". The pattern is anchored at the start and needs a trailing space, so it reads only that leading token. The order in which it is consulted is still the medici-finance/assay#5080 observation.
RISK-VALUE: DERIVED — _SQUASH_PR_RE = `\(#(\d+)\)\s*$` @ tools/changelog/aggregate.py:125 — a squash landing's default subject ends "<title> (#N)", and the end anchor stops a `(#M)` inside the title from being read. Cases C6 and C7 cover a squash landing followed by an unrelated later merge.
RISK-VALUE: DERIVED — _LOGIN_RE = `^@[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$` @ tools/changelog/aggregate.py:130 — forge logins are 1 to 39 characters: alphanumerics and single hyphens, never leading, trailing or doubled. One leading alphanumeric plus at most 38 more gives 39 at most, and the lookahead rejects a hyphen not followed by an alphanumeric.
RISK-VALUE: DERIVED — `*'[bot]'` / `app/*` → skip:bot @ tools/changelog/credit-identity.sh:116-117 — the forge renders an App's login as `<slug>[bot]` over REST and as `app/<slug>` in other views, so no App login is thanked, whether or not the roster lists it. Case C2b covers an unlisted `[bot]` login.
RISK-VALUE: DERIVED — pull-requests = read @ .github/workflows/release.yml:893 — the forge half only reads a pull request's author and body, which the read scope covers. A read at cc23629afd1d finds no `pull-requests: write` anywhere in the workflow.
RISK-VALUE: DERIVED — fetch-depth = 0 @ .github/workflows/release.yml:911 — 0 is the checkout action's full-history setting. The resolver walks back to each fragment's adding commit and the commit that landed it, which a shallow clone cannot reach. The changelog-roll job has the same value at :2073.
RISK-VALUE: DERIVED — OPT_OUT_MARKER = `<!-- changelog-credit: no -->` @ tools/changelog/credit-identity.sh:46 — byte-identical to the marker the contributor docs give (changelog README line 119, tools/changelog README line 309), so a contributor who follows the docs is matched.
RISK-VALUE: reversible knob, ranked last, no derivation owed — UNRESOLVED = "unresolved" @ tools/changelog/aggregate.py:119; CREDIT_SUFFIX = " — thanks %s" @ tools/changelog/aggregate.py:115 (configurable wording, by design); curl --retry 3 @ .github/workflows/release.yml:988.

**VERIFY: BLOCKED** — rows 1-16 could-not-run, no witness written at cc23629afd1d. The descriptor run was refused at admission because row 16's Expect amendment (link 2, 3cd12ef8f416, `rows=16:Expect`, medici-finance/assay#8985) has no recorded approval; that is the driver's act. Two container-netns attempts without a descriptor were each refused with "the rows changed the mounted home": rows 1-6 and 13 build the git-ignored fixture under tools/changelog/testdata, so this table cannot pass the bracket until the fixture builds outside the tree or the bracket allows it. No deliverable defect was observed. Status stays `implemented`.

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
