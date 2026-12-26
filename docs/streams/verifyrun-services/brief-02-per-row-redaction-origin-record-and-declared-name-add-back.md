---
brief: assay:assay:verifyrun-services:02
title: Per-row redaction, origin record and declared-name add-back for admitted rows
why: "An admitted run strips every ASSAY_TEST_* value, so a row that needs a test service can never be credited. The D1 amendment lets a row's own service tag declare the names it receives, but only behind two controls verifyrun does not have today: a per-row redaction set and a record of where each value came from."
wave: 1
depends: []
unblocks: ["verifyrun-services/03"]
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Reopens the admitted-row scrub: a declared ASSAY_TEST_* value is added back to a tagged row after the scrub. The human confirms the add-back is reachable only through the redaction and origin path, that ASSAY_TEST_DOCKER_* never passes, and that untagged rows are unchanged."
decision-trigger: creation
decision-issue: 8271
ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427431967"
design: DR-verifyrun-pg-lane
issues: []
outcome: none
schema: brief-v2
version: 2
authored: 2026-12-03 by the-desk (assay:author-brief)
sources:
  - docs/streams/verifyrun-services/README.md (stream spec)
  - docs/proposals/verifyrun-disposable-postgres/README.md (Implementation stages, stage 2; Recommended shape step 1; Lifecycle steps 5 and 7; How admission and stripping are preserved; Existing tests the D1 change touches)
  - "D1 amendment: https://github.com/medici-finance/assay/issues/8271#issuecomment-7388359987"
  - "D4 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387134448"
  - freshness-checked 2026-12-03 @ 99918498be (origin/main)
exec-tier: strong
exec-tier-why: "Changes the admitted-row environment boundary and adds two security controls that must be complete before the add-back is reachable."
domain: complicated
consumers:
  - "statusgen/verifieradmission.go (admittedRowEnv add-back, admittedRowScrubbedRefs): fixed-here"
  - "statusgen/verifyrun.go (admittedScrubbedNote, the new declared-unset note, witness Result and note cells, captured-output and stderr redaction): fixed-here"
  - "statusgen/rowclass.go (rowEnvAllowedNameRe and the disposable-postgres lint): fixed-here"
  - "statusgen/admittedrowcred-mutations.json: fixed-here"
  - "docs/verify-row-strength.md (\"What an admitted row can reach\", :307-324, the allow-list statement statusgen/verifieradmission.go:214-216 relies on): fixed-here"
  - "server start and DSN injection: follow-up verifyrun-services/03"
---

# Brief 02 — Per-row redaction, origin record and declared-name add-back for admitted rows

## Context

files: statusgen/verifieradmission.go, statusgen/verifyrun.go, statusgen/rowclass.go, statusgen/admittedrowcred-mutations.json, docs/verify-row-strength.md, statusgen/ (new test files only)

facts:
- `admittedRowEnv` (`statusgen/verifieradmission.go:218`) drops every inherited `ASSAY_*`
  value, `ASSAY_TEST_*` included. The run already adds back two values after it: the
  read-only credential path and the checked replay input `ASSAY_COHORT_REPLAY`
  (`admittedReplayInputVar`, `:343`).
- `admittedRowScrubbedRefs` (`:479`) names the inputs a row reads that the scrub removed
  and the row's own environment lacks. `admittedScrubbedNote` (`statusgen/verifyrun.go:699`
  -`:707`) turns them into the could-not-run note, called at `:988`.
- The declared-name grammar is `service:<name>:<NAME>[,<NAME>…]`
  (`statusgen/rowclass.go:381`). The declarable-name allow-list is `DEVENV_[A-Z0-9_]+` only
  (`rowEnvAllowedNameRe`, `:431`), and a name outside it is a lint PROBLEM (`:494`).
  Declared names are allowed on `service:<name>` cells only (`:510`).
- verifyrun has **no redaction set** and **no per-variable origin record** today. The
  witness carries an output hash, and nothing in verifyrun replaces a value in what it
  writes (design page, Lifecycle step 7). The witness Result cell already carries
  `sandbox=<mode>` (`statusgen/verifyrun.go:231`).
- Two existing tests pin the untagged-row scrub and stay **unchanged**:
  `statusgen/admittedrowcred_test.go:290`-`:305` (`TestAdmittedScrubbedInputCouldNotRun`)
  and `:451`-`:452` (two cases of `TestAdmittedRowScrubbedRefs`). Their rows carry no Env
  tag, so they remain the untagged-row pins. Any change to either is a `Retires-test:`
  departure named on the PR against the design page's "Existing tests the D1 change touches".

Design-fit: the D1 amendment. The run-wide scrub does not change. A per-row add-back after
it gives a tagged row the inherited value of each name its own tag declares, and nothing
else. The add-back is the third instance of the pattern the run already uses for the
credential path and the replay input. D4=A: the origin record lives in the row's existing
witness cells, with no bracket change.

## Human decision

D1 (as amended) and D4 are ruled. The human act at done is acceptance that the three parts
landed in one PR, in order, and that the add-back cannot be reached without the two
controls. No new option is open.

## Ground rules

- One PR, in this order inside it: (1) the redaction set and the origin record; (2) the
  grammar change and the could-not-run rules and notes; (3) the add-back. None of it is
  reachable without the rest.
- A row whose redaction set or origin record cannot be built is could-not-check, never
  pass and never its own fail.
- `ASSAY_TEST_DOCKER_*` is never added back, declared or not.
- No server, no generated value: brief 03 adds those through this path.

## Task

1. **Redaction set, per row.** Before the row starts, build the set of every declared value
   the row will receive. Replace each literal in the captured output, the output-hash input,
   the witness note and every stderr line verifyrun writes for the row. A set that cannot be
   built makes the row could-not-check. Document that a literal match protects against an
   accidental echo only and is not containment.
2. **Origin record, per row.** In the row's witness note cell, name every declared variable
   the row received and its origin, `inherited` or `generated`, never the value. An origin
   record that cannot be built makes the row could-not-check.
3. **Grammar.** `rowEnvAllowedNameRe` gains `ASSAY_TEST_[A-Z0-9_]+`, excluding every name that
   starts with `ASSAY_TEST_DOCKER_`. A declared `ASSAY_TEST_DOCKER_*` is a lint PROBLEM. A
   `service:disposable-postgres` cell that does not declare `ASSAY_TEST_POSTGRES_DSN` is a
   lint PROBLEM. A bare `service:<name>` cell stays well-formed and declares nothing. An
   `ASSAY_TEST_` name is never read from the dev-env file.
4. **Notes.** `admittedScrubbedNote` gains "unless the row's own service tag declares it" and
   keeps its "not permission to run it outside admission" text. Add the note "the row's
   service tag declares NAME, but this run has no value for it" for a tagged row whose
   declared name is unset; that row is could-not-run.
5. **Add-back.** After `admittedRowEnv`'s scrub, for a row whose Env cell declares names, add
   the inherited value of each declared name that is set, and nothing else, and only through
   steps 1 and 2.
6. Add the mutation entries for the tests below to `admittedrowcred-mutations.json`.
7. **Doc.** In `docs/verify-row-strength.md`, "What an admitted row can reach" (:307-324),
   add the declared-name add-back to what the run hands the row itself: the inherited value
   of an `ASSAY_TEST_*` name the row's own service tag declares, with its origin record and
   redaction. Every other variable is still dropped, so the statement
   `statusgen/verifieradmission.go:214-216` relies on stays true.

## Verify

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestDeclaredNameAddBack$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestDeclaredNameAddBack ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. An inherited value of a declared name reaches only the row whose tag declares it; an untagged row, and a tagged row for a name it does not declare, receive no `ASSAY_TEST_*` value; every other inherited `ASSAY_*` value is still stripped; mutations: add back an undeclared `ASSAY_TEST_*` name; add a declared name back on an untagged row; pass another `ASSAY_*` name through; each must fail the named test |
| 2 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestDeclaredDockerNameScrubbed$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestDeclaredDockerNameScrubbed ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. An inherited `ASSAY_TEST_DOCKER_HOST` is scrubbed on a row whose tag declares it, and `--lint` reports the declaration as a PROBLEM; mutation: drop the `ASSAY_TEST_DOCKER_` exclusion from the add-back, or from the allow-list, and the named test must fail |
| 3 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestDisposablePostgresDeclarationLint$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestDisposablePostgresDeclarationLint ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. A bare `service:disposable-postgres` cell receives nothing from the add-back, and a `disposable-postgres` cell that does not declare `ASSAY_TEST_POSTGRES_DSN` is a lint PROBLEM; mutation: accept the undeclared cell, and the named test must fail |
| 4 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestDeclaredNameCouldNotRun$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestDeclaredNameCouldNotRun ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. An untagged row reading `$ASSAY_TEST_POSTGRES_DSN` is could-not-run with the scrub note, with and without an inherited value; a tagged row that declares the name with no value is could-not-run with the "declares NAME, but this run has no value" note; neither records the row's own fail; mutations: stop counting `ASSAY_TEST_*` in `admittedRowScrubbedRefs`; pass the run-wide env instead of the row's to that call; let a declared, unset name run; each must fail the named test |
| 5 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestRowRedactionAndOrigin$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestRowRedactionAndOrigin ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. Every declared value the row receives is absent from the captured output, the output-hash input, the witness and stderr, and the witness note records each one's origin (`inherited` here); a row whose redaction set or origin record cannot be built is could-not-check; mutations: leave an inherited value out of the redaction set; record a value with the wrong origin; add a value back without the redaction and origin path; each must fail the named test |
| 6 | check:ci | `(cd statusgen && grep -q '^func TestDeclaredNameAddBack(' declaredaddback_test.go && out=$(mktemp) && trap 'rm -f "$out"' 0 && for t in TestAdmittedScrubbedInputCouldNotRun TestAdmittedRowScrubbedRefs TestAdmittedRowEnvShape TestAdmittedRowsDropForgeTokens TestAdmittedEnvDropsForgeTokens TestAdmittedEnvNarrowOnly; do if ! go test -run "^$t\$" -count=1 -v . > "$out" 2>&1; then exit 1; fi; if ! grep -q -- "--- PASS: $t " "$out"; then exit 1; fi; done)` | exit 0; each existing test is run alone and prints its own named PASS; the untagged-row scrub and the forge-credential stripping are unchanged |
| 7 | check | `git merge-base --is-ancestor 8e2d03dbace4d691813d3a0e17d819313f58937d HEAD && git diff --exit-code 42ba97dfdee40e6f2d1aa5350c057d964f332d07 8e2d03dbace4d691813d3a0e17d819313f58937d -- statusgen/admittedrowcred_test.go statusgen/admittedrowenv_test.go` | exit 0; the delivery did not edit the existing scrub tests, so row 6's tests held the rules already in force then; later edits on main are outside this row (a non-empty diff is a `Retires-test:` departure the PR must name) |
| 8 | check:ci | `(grep -q '^func TestDeclaredNameAddBack(' statusgen/declaredaddback_test.go && out=$(mktemp) && trap 'rm -f "$out"' 0 && statusgen --root . --consumers --brief verifyrun-services/02 --delivery 8e2d03dbace4d691813d3a0e17d819313f58937d --base 42ba97dfdee40e6f2d1aa5350c057d964f332d07 > "$out" && grep -F 'summary: 6 corroborated, 0 disproved, 0 unchecked,' "$out")` | exit 0 and the printed summary `6 corroborated, 0 disproved, 0 unchecked`; every declared site or follow-up reference corroborates; completeness is not proved |
| 9 | check | `(grep -Fx 'ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427431967"' docs/streams/verifyrun-services/brief-02-per-row-redaction-origin-record-and-declared-name-add-back.md && m=8e2d03dbace4d691813d3a0e17d819313f58937d && git merge-base --is-ancestor "$m" HEAD && base=$(git merge-base "$m^1" "$m^2") && d=$(mktemp -d) && d=$(cd "$d" && pwd -P) && trap 'rm -rf "$d"' 0 && git clone --quiet --shared --no-checkout . "$d/src" && git -C "$d/src" checkout --quiet --detach "$m^2" && git -C "$d/src" update-ref refs/remotes/origin/main "$m^1" && statusgen --root "$d/src" --lint --diff-base "$base" > "$d/log" 2>&1 && grep -E '^diff-lint: [0-9]+ base-side problem[(]s[)] demoted to NOTICE, 0 diff-introduced problem[(]s[)]$' "$d/log" && grep -F 'diff-lint: notice-ratchet: 0 new actionable notice(s)' "$d/log")` | exit 0 and `0 diff-introduced problem(s)` when the lint of the delivered branch is replayed |

Pre-mortem (threat model):
- The add-back lands before or without the controls, so a declared value is written in
  clear or with no origin. Row 5 (the third mutation) catches it.
- A Docker endpoint pointer reaches a row through a declaration. Row 2 catches it.
- An untagged row starts receiving `ASSAY_TEST_*` values, or stops being could-not-run.
  Rows 1, 4 and 6 catch it.
- The note reads as permission to run outside admission. Row 6 (`TestAdmittedScrubbedInputCouldNotRun`
  checks the "not permission" text) catches it.
- A re-encoded value escapes redaction. Accepted residual risk (design page, Lifecycle
  step 7): redaction is never counted as containment.

The implementation must create the exact named tests. An empty go-test match is not a PASS.

## Evidence

<!-- Independent verifier appends one row per Verify command after implementation. -->

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestDeclaredNameAddBack$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestDeclaredNameAddBack ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=42ba97dfdee4 red rc=1 · head=88010b489dc5 · delivering=8e2d03dbace4 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestDeclaredDockerNameScrubbed$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestDeclaredDockerNameScrubbed ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=42ba97dfdee4 red rc=1 · head=88010b489dc5 · delivering=8e2d03dbace4 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000002.log |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestDisposablePostgresDeclarationLint$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestDisposablePostgresDeclarationLint ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=42ba97dfdee4 red rc=1 · head=88010b489dc5 · delivering=8e2d03dbace4 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000003.log |
| 4 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestDeclaredNameCouldNotRun$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestDeclaredNameCouldNotRun ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=42ba97dfdee4 red rc=1 · head=88010b489dc5 · delivering=8e2d03dbace4 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000004.log |
| 5 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestRowRedactionAndOrigin$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestRowRedactionAndOrigin ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=42ba97dfdee4 red rc=1 · head=88010b489dc5 · delivering=8e2d03dbace4 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000005.log |
| 6 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && for t in TestAdmittedScrubbedInputCouldNotRun TestAdmittedRowScrubbedRefs TestAdmittedRowEnvShape TestAdmittedRowsDropForgeTokens TestAdmittedEnvDropsForgeTokens TestAdmittedEnvNarrowOnly; do if ! go test -run "^$t\$" -count=1 -v . > "$out" 2>&1; then exit 1; fi; if ! grep -q -- "--- PASS: $t " "$out"; then exit 1; fi; done)` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=42ba97dfdee4 green rc=0 · head=88010b489dc5 · delivering=8e2d03dbace4 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000006.log |
| 7 | `git diff --exit-code $(git merge-base refs/remotes/origin/main HEAD) -- statusgen/admittedrowcred_test.go statusgen/admittedrowenv_test.go` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=42ba97dfdee4 green rc=0 · head=88010b489dc5 · delivering=8e2d03dbace4 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000007.log |
| 8 | `statusgen --consumers --brief verifyrun-services/02 --base $(git merge-base origin/main HEAD)` | fail exit=2 sandbox=container-netns | sha256:688b16d0308a | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=42ba97dfdee4 red rc=2 · head=88010b489dc5 · delivering=8e2d03dbace4 output=sha256:413ed9afd18dbd41472656460ae64b73d34c3db3f04508314b0284be6677e803 log=row-000008.log |
| 9 | `statusgen --root . --lint --diff-base $(git merge-base refs/remotes/origin/main HEAD)` | fail exit=1 sandbox=container-netns | sha256:35f18ec95705 | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=42ba97dfdee4 red rc=1 · head=88010b489dc5 · delivering=8e2d03dbace4 output=sha256:2097fa75f0bc525435bae508f7bff65a63ae921870e0a4058c48c607ab929fdc log=row-000009.log |
Tree-Digest: sha256:c3cb717127f19af03518904251d2b2bdebfa13350c400cc1c1e00c5f9bbfcbc4
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:caad7b7f90e696bbca8d62d6a78719a90fd3710b7401341624667d2befd808d7
Verification-Attestation: medici-finance/assay#9170 run=a0125d77fe63e12d09f3c48ab36217364b62707db0dc55048d04bb44150e5070 source=88010b489dc5d848198fd92876209cd34c5ecc73 brief=docs/streams/verifyrun-services/brief-02-per-row-redaction-origin-record-and-declared-name-add-back.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a0125d77fe63e12d09f3c48ab36217364b62707db0dc55048d04bb44150e5070 source=88010b489dc5d848198fd92876209cd34c5ecc73 tree=sha256:c3cb717127f19af03518904251d2b2bdebfa13350c400cc1c1e00c5f9bbfcbc4 witness=sha256:34f81e39eec9ffdc1582c06ba13097f431b072c9a26764fc335a45dad9a9cc1b opened=2026-12-18T15:34:35Z closed=2026-12-18T16:03:16Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

- Rows 1-5 (`check:ci +mutation`): each named test prints its own PASS at head on merged main and is red at the delivering commit's first parent (`base=42ba97dfdee4 red rc=1`, `delivering=8e2d03dbace4`, the merge of #8562). All five are fail-first discriminating. Supplemental mutation witness (no acceptance credit; muhar from the v1.0.104 release, on a `git archive` copy of 88010b48, the suite being each row's own named test): row 1 mutations 56-58 3/3 CAUGHT; row 2 mutations 59-60 2/2 CAUGHT; row 3 mutation 61 1/1 CAUGHT; row 4 mutations 62-65 4/4 CAUGHT; row 5 mutations 66-68 3/3 CAUGHT. Every harness reported baseline GREEN and positive control CAUGHT. 13 of 13 listed mutations were caught.
- Row 6 (`check:ci`, the unchanged scrub tests): witness grade pass, non-discriminating (green at base). This is a failed obligation. Exit 0 at head and green at base (`base=42ba97dfdee4 green rc=0`), so the row gives no fail-first witness. Basis, as context: the brief answers `sensitive-data: yes`, so every row is risk-bearing. A risk-bearing row that is green at base fails its fail-first obligation. That makes it a VERIFY: FAIL on the row, in the Verify-row definition and not in the delivered code. The row pins behaviour the delivery must leave unchanged, and it needs a fail-first form or a reclass by the brief owner.
- Row 7 (`check`): witness grade pass, non-discriminating (green at base). This is a failed obligation, and the row is uncovered: on merged main it cannot fail. Exit 0 at head and green at base (`base=42ba97dfdee4 green rc=0`), so the row gives no fail-first witness. It fails the same risk-bearing fail-first obligation as row 6. Basis, as context: the Expect scopes this row to the implementation branch before merge; on merged main `git merge-base refs/remotes/origin/main HEAD` resolves to HEAD (88010b48), so the diff is empty by construction at base and at head. Diagnostic only, no credit: `git diff --exit-code 42ba97dfdee4 8e2d03dbace4 -- <the two test files>` exits 0, so the delivery itself did not edit the existing scrub tests. Two later commits on main (55adc0359a, a5a81420c6) touch those files after the delivery, outside this brief.
- Row 8 (`check:ci`): witness grade fail (exit 2 at head; red at base too, `rc=2`). The row ran and contradicted its Expect of exit 0, but it observed no acceptance obligation (check-definition: scoped to pre-merge, refusal class medici-finance/assay#6099). Basis, as context: exit 2 is the instrument's own refusal, `statusgen: --consumers: COULD-NOT-CHECK: assay:assay:verifyrun-services:02 is not in the diff against <base>, so this run carries no evidence about its claims — no entry was corroborated and none was disproved.` (refusal class medici-finance/assay#6099). The command's `--base $(git merge-base origin/main HEAD)` resolves to HEAD on merged main, so the row is scoped to pre-merge (a check-definition defect). Diagnostic only, no credit: the form the tool names for a merged brief, `statusgen --consumers --brief assay:assay:verifyrun-services:02 --delivery 8e2d03dbace4 --base 42ba97dfdee4`, exits 0 with `6 corroborated, 0 disproved, 0 unchecked`.
- Row 9 (`check`): witness grade fail (exit 1 at head; red at base too, `rc=1`). The row ran and contradicted its Expect of exit 0, but it observed no acceptance obligation (check-definition: scoped to pre-merge). Basis, as context: the Expect scopes this row to the implementation branch before merge. On merged main the diff base resolves to HEAD, and the lint reports `diff-lint could-not-check: base (...) resolves to HEAD — nothing to diff against`. It then runs a full lint, which fails only on PROBLEMs in other briefs: protected-table acceptance transitions that need an `--acceptance-forge` / origin-authority read, which the `--network none` container cannot make. None of the reported PROBLEMs names a file this delivery changed.

RISK-VALUE: the brief answers `sensitive-data: yes`. The values this delivery adds, ranked by consequence, are listed below.
1. `rowEnvDockerPrefix = "ASSAY_TEST_DOCKER_"` (the exclusion that keeps Docker endpoint pointers out of an add-back), DERIVED from the brief's Task / Ground rules text that names `ASSAY_TEST_DOCKER_*` as never added back.
2. `rowEnvAllowedNameRe` = `^(DEVENV_[A-Z0-9_]+|ASSAY_TEST_[A-Z0-9_]+)$` and `rowEnvTestPrefix = "ASSAY_TEST_"`, DERIVED from the brief's declared-name rule (only `ASSAY_TEST_*` names are added back).
3. `rowEnvPostgresService = "disposable-postgres"` and `rowEnvPostgresDSN = "ASSAY_TEST_POSTGRES_DSN"`, DERIVED from the brief's Task text and the DR-verifyrun-pg-lane ruling.
4. `rowOriginInherited = "inherited"` / `rowOriginGenerated = "generated"`, DERIVED from the brief's origin-record task.
5. `rowRedactMinLen = 4`, NAMED, NOT DERIVED: the brief gives no minimum length for redaction. The value fails closed, because a declared value shorter than it makes the row could-not-check and never writes the value in clear.
6. The placeholder format `[redacted <name>]`, reversible formatting, ranked last.
Mutations 56-68 exercise ranks 1-4 and the redaction path.

**VERIFY: FAIL** — witness grades: 7 pass, 2 fail, 0 could-not-run, of 9. Row accounting: rows 1-5 are checked clean (fail-first, with mutation witnesses). Rows 6 and 7 are the failed obligations. Both are risk-bearing rows (`sensitive-data: yes`) that are green at base, so their fail-first obligation was checked and failed. The failure is in row strength, that is the Verify-row definition, not the delivered code. Row 7 is also uncovered, because on merged main it cannot fail. Rows 8 and 9 are witness-grade fail with no acceptance obligation observed (check-definition: scoped to pre-merge; row 8 is the instrument's COULD-NOT-CHECK refusal, class medici-finance/assay#6099). The FAIL rests on rows 6 and 7. Before any closure, the brief owner must give rows 6 and 7 a fail-first form or reclass them, and must re-scope rows 8 and 9 for post-merge verification (name the delivering range, or class them as pre-merge checks).


## Review

Security review owes: the order of the three parts and the reachability of the add-back,
the redaction coverage of every sink, and the `ASSAY_TEST_DOCKER_` exclusion in both the
allow-list and the add-back.
