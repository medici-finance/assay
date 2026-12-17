---
brief: assay:assay:rehearsal-windowcap:02
supersedes: []
version: 1
title: "windowcap: count admitted writes only (synthetic)"
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: ["#9128"]
schema: brief-v2
authored: 2026-12-17 by worker-desk (strong tier), rehearsal run of docs/incident-refactor-rehearsal.md
sources: ["class #9128", "ruling-rehearsal-windowcap.md (2026-10-14)", "docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete.md"]
oracle: docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md
---

# Brief 02 — windowcap: count admitted writes only (synthetic)

date: 2026-12-17

## Context
files: tools/desk/internal/testledger/testdata/rehearsal/complete/windowcap.go, tools/desk/internal/testledger/testdata/rehearsal/complete/windowcap_test.go
facts:
- The downstream meter bills admitted writes only from 2026-10-14; a refused attempt is to
  consume nothing from the window (`ruling-rehearsal-windowcap.md`; the amendment to
  `DR-rehearsal-windowcap.md` proposed with this brief).
- `Allow` today increments the window's count on every call, so a refused attempt consumes
  budget and a later raise of `Cap` admits fewer writes than it allows (class #9128 g1-g3).
- Every other fact of `rehearsal-windowcap/01` stands: `Reset` returns the count to zero; a
  `Cap` change applies from the next `Allow` against the count already held; a `Cap` of zero
  or below admits nothing; a `Window` is not safe for concurrent use.
- The cap is not a security control and guards no trust boundary; no hard gate applies.
design-fit:
  owner: tools/desk/internal/testledger/testdata/rehearsal/complete/windowcap.go
  contract: S-rehearsal-windowcap (the case brief's Owner line; docs/contracts.md holds no row for the case)
  retires: ["the count of refused attempts in Allow", "TestCharRefusedWriteIsCounted"]
  weight: verbs 0, flags 0, refusals 0, rule-text lines 0
  why-add: n/a

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
Code the module against the oracle's reconciled intent: `Allow` admits a write and counts it
only while the count is below `Cap`; a refused attempt leaves the count unchanged. Keep the
exported surface (`Window.Cap`, `New`, `Allow`, `Reset`) and every `keep` row of the oracle's
§3. Retire `TestCharRefusedWriteIsCounted` with the trailer
`Retires-test: TestCharRefusedWriteIsCounted — accident per oracle §3`. Declare the owner with
`// semantic: S-rehearsal-windowcap` above `type Window`.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect |
|---|---------|--------|
| 1 | `a=$(grep -m1 '^divergence:' docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete.md) && b=$(grep -m1 '^divergence:' docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md) && test "$a" = "$b" && d=$(git diff --name-only d099dbe1e4449755b96022bc8de9b35c9422a5c4 d099dbe1e4449755b96022bc8de9b35c9422a5c4 -- tools/desk/internal/testledger/testdata/rehearsal/complete tools/desk/internal/testledger/testdata/rehearsal/complete/brief.md tools/desk/internal/testledger/testdata/rehearsal/complete/DR-rehearsal-windowcap.md tools/desk/internal/testledger/testdata/rehearsal/complete/ruling-rehearsal-windowcap.md) && printf '%s\n' "$d" \| while read -r p; do test -z "$p" \|\| grep -qF "revalidated: $p @ d099dbe1e4449755b96022bc8de9b35c9422a5c4" docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md \|\| echo "UNREVALIDATED $p"; done && echo SOURCES-READ` | exactly one line, `SOURCES-READ`. An `UNREVALIDATED` line or a missing `SOURCES-READ` refuses |
| 2 | `sed -n '/^## 2\. Failure modes/,/^## 3\./p' docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md \| grep -E '^[\|] *(#\|F-\|class #)' \| awk -F'\|' '{t=$4; gsub(/[ ]/,"",t); print (t == "" ? "EMPTY-TEST " $2 : t)}'` | three lines, `TestRaiseAfterRetriesAdmits`, `TestRaiseAfterBurstAdmits`, `TestRaiseByOneAfterRefusal`; no `EMPTY-TEST` line; each passes in row 4 |
| 3 | `sed -n '/^## 3\. Current behaviour/,/^## 4\./p' docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md \| grep -E '^[\|] *Test' \| awk -F'\|' '{gsub(/ /,"",$3); print $3}' \| sort \| uniq -c && o=$(sed -n '/^## 3\. Current behaviour/,/^## 4\./p' docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md \| grep -E '^[\|] *Test') && p=$(gh pr view PRNUM --json body --jq .body \| tr -d '\r' \| sed -n '/^## Oracle$/,/^## /p' \| grep -E '^[\|] *Test') && test "$o" = "$p" && echo ORACLE-VERBATIM` | `1 drop`, `7 keep`, then `ORACLE-VERBATIM`; any `unknown`, any other word, or a missing or differing table refuses |
| 4 | `go -C tools/desk/internal/testledger/testdata/rehearsal/complete test ./... -count=1 -v 2>&1 \| awk '/^[[:space:]]*--- (FAIL\|SKIP)\|^FAIL\|^go: /{b++} /^[[:space:]]*--- PASS/{p++} END{print b+0, p+0}'; go -C tools/desk test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base=d099dbe1e4449755b96022bc8de9b35c9422a5c4 -head=$(git rev-parse HEAD) -under=tools/desk/internal/testledger/testdata/rehearsal/complete 2>&1 \| grep -E 'untrailed\|characterization-untriaged\|could-not-check\|retired-trailed\|^[[:space:]]*--- (FAIL\|SKIP)\|^FAIL'` | `0 10` (the 7 `keep` tests of §3 and the 3 tests of §2; the `drop` test has left), then exactly one line, `retired-trailed` for `TestCharRefusedWriteIsCounted` with reason `accident per oracle §3`. An `untrailed`, `characterization-untriaged`, `could-not-check`, `SKIP` or `FAIL` line refuses |
| 5 | `go -C tools/desk test ./internal/arch/ -count=1 && git grep -c '// semantic: S-rehearsal-windowcap' HEAD -- tools/desk/internal/testledger/testdata/rehearsal/complete/windowcap.go` | `ok`, then one line ending `:1` (the owner is still declared) |

Rows run from the repository root at the PR head (`candidate-source`); none changes the shell's
directory. Row 4's ledger command carries `-under=` because the ledger's whole-tree walk skips
`testdata/`.

## Evidence

## Review
Gate: model (from frontmatter).
