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
files:
    - statusgen/verifieradmission.go
    - statusgen/verifyrun.go
    - statusgen/rowclass.go
    - statusgen/admittedrowcred-mutations.json
    - docs/verify-row-strength.md
    - statusgen/
checks:
  - id: "1"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && go test -run ''^TestDeclaredNameAddBack$'' -count=1 -v . > "$out" 2>&1 && grep -q -- ''--- PASS: TestDeclaredNameAddBack '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: Its tests went with the old statusgen. The new command is written and needs new tests, which come with the next change to statusgen.
    text: 'and named PASS; fail-first: absent at the base. An inherited value of a declared name reaches only the row whose tag declares it; an untagged row, and a tagged row for a name it does not declare, receive no `ASSAY_TEST_*` value; every other inherited `ASSAY_*` value is still stripped; mutations: add back an undeclared `ASSAY_TEST_*` name; add a declared name back on an untagged row; pass another `ASSAY_*` name through; each must fail the named test'
  - id: "2"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && go test -run ''^TestDeclaredDockerNameScrubbed$'' -count=1 -v . > "$out" 2>&1 && grep -q -- ''--- PASS: TestDeclaredDockerNameScrubbed '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: Its tests went with the old statusgen. The new command is written and needs new tests, which come with the next change to statusgen.
    text: 'and named PASS; fail-first: absent at the base. An inherited `ASSAY_TEST_DOCKER_HOST` is scrubbed on a row whose tag declares it, and `--lint` reports the declaration as a PROBLEM; mutation: drop the `ASSAY_TEST_DOCKER_` exclusion from the add-back, or from the allow-list, and the named test must fail'
  - id: "3"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && go test -run ''^TestDisposablePostgresDeclarationLint$'' -count=1 -v . > "$out" 2>&1 && grep -q -- ''--- PASS: TestDisposablePostgresDeclarationLint '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: Its tests went with the old statusgen. The new command is written and needs new tests, which come with the next change to statusgen.
    text: 'and named PASS; fail-first: absent at the base. A bare `service:disposable-postgres` cell receives nothing from the add-back, and a `disposable-postgres` cell that does not declare `ASSAY_TEST_POSTGRES_DSN` is a lint PROBLEM; mutation: accept the undeclared cell, and the named test must fail'
  - id: "4"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && go test -run ''^TestDeclaredNameCouldNotRun$'' -count=1 -v . > "$out" 2>&1 && grep -q -- ''--- PASS: TestDeclaredNameCouldNotRun '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: Its tests went with the old statusgen. The new command is written and needs new tests, which come with the next change to statusgen.
    text: 'and named PASS; fail-first: absent at the base. An untagged row reading `$ASSAY_TEST_POSTGRES_DSN` is could-not-run with the scrub note, with and without an inherited value; a tagged row that declares the name with no value is could-not-run with the "declares NAME, but this run has no value" note; neither records the row''s own fail; mutations: stop counting `ASSAY_TEST_*` in `admittedRowScrubbedRefs`; pass the run-wide env instead of the row''s to that call; let a declared, unset name run; each must fail the named test'
  - id: "5"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && go test -run ''^TestRowRedactionAndOrigin$'' -count=1 -v . > "$out" 2>&1 && grep -q -- ''--- PASS: TestRowRedactionAndOrigin '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: Its tests went with the old statusgen. The new command is written and needs new tests, which come with the next change to statusgen.
    text: 'and named PASS; fail-first: absent at the base. Every declared value the row receives is absent from the captured output, the output-hash input, the witness and stderr, and the witness note records each one''s origin (`inherited` here); a row whose redaction set or origin record cannot be built is could-not-check; mutations: leave an inherited value out of the redaction set; record a value with the wrong origin; add a value back without the redaction and origin path; each must fail the named test'
  - id: "6"
    class: ci
    run: '(cd statusgen && grep -q ''^func TestDeclaredNameAddBack('' declaredaddback_test.go && out=$(mktemp) && trap ''rm -f "$out"'' 0 && for t in TestAdmittedScrubbedInputCouldNotRun TestAdmittedRowScrubbedRefs TestAdmittedRowEnvShape TestAdmittedRowsDropForgeTokens TestAdmittedEnvDropsForgeTokens TestAdmittedEnvNarrowOnly; do if ! go test -run "^$t\$" -count=1 -v . > "$out" 2>&1; then exit 1; fi; if ! grep -q -- "--- PASS: $t " "$out"; then exit 1; fi; done)'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: Its tests went with the old statusgen. The new ones don't compare the whole environment that a check gets; such a test has to be written.
    text: each existing test is run alone and prints its own named PASS; the untagged-row scrub and the forge-credential stripping are unchanged
  - id: "7"
    class: host
    run: git merge-base --is-ancestor 8e2d03dbace4d691813d3a0e17d819313f58937d HEAD && ! git diff --quiet 42ba97dfdee40e6f2d1aa5350c057d964f332d07 8e2d03dbace4d691813d3a0e17d819313f58937d -- statusgen/declaredaddback_test.go && git diff --exit-code 42ba97dfdee40e6f2d1aa5350c057d964f332d07 8e2d03dbace4d691813d3a0e17d819313f58937d -- statusgen/admittedrowcred_test.go statusgen/admittedrowenv_test.go
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the delivery did not edit the existing scrub tests, so row 6's tests held the rules already in force then; later edits on main are outside this row (a non-empty diff is a `Retires-test:` departure the PR must name)
  - id: "8"
    class: ci
    run: '(grep -q ''^func TestDeclaredNameAddBack('' statusgen/declaredaddback_test.go && out=$(mktemp) && trap ''rm -f "$out"'' 0 && statusgen --root . --consumers --brief verifyrun-services/02 --delivery 8e2d03dbace4d691813d3a0e17d819313f58937d --base 42ba97dfdee40e6f2d1aa5350c057d964f332d07 > "$out" && grep -F ''summary: 6 corroborated, 0 disproved, 0 unchecked,'' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: Its tests went with the old statusgen. The new command is written and needs new tests, which come with the next change to statusgen.
    text: and the printed summary `6 corroborated, 0 disproved, 0 unchecked`; every declared site or follow-up reference corroborates; completeness is not proved
  - id: "9"
    class: host
    run: '(grep -Fx ''ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427431967"'' docs/streams/verifyrun-services/brief-02-per-row-redaction-origin-record-and-declared-name-add-back.md && m=8e2d03dbace4d691813d3a0e17d819313f58937d && git merge-base --is-ancestor "$m" HEAD && base=$(git merge-base "$m^1" "$m^2") && d=$(mktemp -d) && d=$(cd "$d" && pwd -P) && trap ''rm -rf "$d"'' 0 && git clone --quiet --shared --no-checkout . "$d/src" && git -C "$d/src" checkout --quiet --detach "$m^2" && git -C "$d/src" update-ref refs/remotes/origin/main "$m^1" && statusgen --root "$d/src" --lint --diff-base "$base" > "$d/log" 2>&1 && grep -E ''^diff-lint: [0-9]+ base-side problem[(]s[)] demoted to NOTICE, 0 diff-introduced problem[(]s[)]$'' "$d/log" && grep -F ''diff-lint: notice-ratchet: 0 new actionable notice(s)'' "$d/log")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and `0 diff-introduced problem(s)` when the lint of the delivered branch is replayed
  - id: F2
    class: model
    target: 'Do checks 1, 2, 3, 4 and 5 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: mutations: add back an undeclared `ASSAY_TEST_*` name; add a declared name back on an untagged row; pass another `ASSAY_*` name through; each must fail the named test. Check 2: mutation: drop the `ASSAY_TEST_DOCKER_` exclusion from the add-back, or from the allow-list, and the named test must fail. Check 3: mutation: accept the undeclared cell, and the named test must fail. Check 4: mutations: stop counting `ASSAY_TEST_*` in `admittedRowScrubbedRefs`; pass the run-wide env instead of the row''s to that call; let a declared, unset name run; each must fail the named test. Check 5: mutations: leave an inherited value out of the redaction set; record a value with the wrong origin; add a value back without the redaction and origin path; each must fail the named test. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
    waits: Its tests went with the old statusgen. The new command is written and needs new tests, which come with the next change to statusgen.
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

## Review

Security review owes: the order of the three parts and the reachability of the add-back,
the redaction coverage of every sink, and the `ASSAY_TEST_DOCKER_` exclusion in both the
allow-list and the add-back.
