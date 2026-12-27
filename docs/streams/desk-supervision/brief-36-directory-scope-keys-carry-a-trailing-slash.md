---
brief: assay:assay:desk-supervision:36
title: Directory scope keys in outcome records carry a trailing slash; readers accept both forms
why: >-
  An outcome record that declares a directory such as tools/desk/cmd/desktoken writes the key
  `scope:tools/desk/cmd/desktoken` beside a 64-hex digest, and the secret pattern sweep reads
  that as a token assignment, so honest Evidence PRs go red on four false positives. The driver
  ratified fixing the record's key shape rather than widening the scanner's allowlist: directory
  keys end in `/`, which the generic rule cannot match. Old records stay byte-identical and must
  keep reading, or every historical receipt would fall to could-not-check.
wave: 0
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [3807]
schema: brief-v2
version: 2
authored: 2026-10-21 by the-desk (coordinator session)
exec-tier: strong
exec-tier-why: >-
  (b) one key form is shared by the producer, the completeness check, the offline wake reader,
  the Source/Evidence admission binding and two contract docs; (c) a reader that silently
  returns an empty digest for a legacy key passes naive tests and wakes every held receipt.
domain: complicated
outcome: none
sources:
  - https://github.com/medici-finance/assay/issues/3807#issuecomment-6306541776
  - https://github.com/medici-finance/assay/issues/3807#issuecomment-6305484072
  - https://github.com/medici-finance/assay/pull/3816
  - https://github.com/medici-finance/assay/commit/c5faab976
  - docs/declared-input-scope.md
  - docs/streams/desk-supervision/verify-wake-v1.md
  - "fail-first probe 2026-10-21, gitleaks 8.30.1 + this repo's .gitleaks.toml @ 8121208a6: record keyed `scope:tools/desk/cmd/desktoken` exits 9; same record keyed `scope:tools/desk/cmd/desktoken/` exits 0"
  - "corpus count 2026-10-21 @ 8121208a6: 397 records under docs/streams/verify-outcomes/, 12 carry scope keys, 9 distinct literal-directory scope keys (11 occurrences), 0 ending in a credential keyword; 20 extensionless file:/scope: keys, 0 ending in a credential keyword"
  - "freshness-checked 2026-10-21 @ 8121208a6 (main): producer, completeness check and wake reader unchanged since 73530dcbf; no open PR touches declaredscope.go, verifywake.go, verifyoutcomes.go, outcomebinding.go, declared-input-scope.md or verify-wake-v1.md"
consumers:
  - "tools/desk/internal/deskkit/declaredscope.go (ResolveDeclaredScope key emission; CheckReceiptScope lookup): follow-up desk-supervision/36"
  - "tools/desk/internal/deskkit/verifywake.go (RootRevisionReader scope: case): follow-up desk-supervision/36"
  - "tools/desk/internal/deskkit/verifyoutcomes.go (BuildOutcomeRecord, inputs := scope.Shapes): out-of-scope (inherits the new keys from ResolveDeclaredScope unchanged)"
  - "tools/desk/cmd/deskevidence/outcomebinding.go (maps.Equal of Source and Evidence Shapes; maps.Equal of outcome.Inputs against the re-derived binding near line 128): out-of-scope (both sides use the same resolver, and a file/directory kind change between them stays refused; a record produced by a pre-change tool and bound by a post-change tool re-derives slash keys, so the inputs check refuses it, which fails closed and is remedied by re-producing the record with the current tool)"
  - "tools/desk/cmd/deskevidence/receiptvalidate.go (file: coverage only): out-of-scope (reads no scope: key)"
  - "tools/desk/cmd/verifyloop/testdata/wake-fixture-repo/ (scope keys are file literals only): out-of-scope (unchanged keys)"
  - "docs/declared-input-scope.md (Observation and reader contract): follow-up desk-supervision/36"
  - "docs/streams/desk-supervision/verify-wake-v1.md (input-key grammar and older-reader note): follow-up desk-supervision/36"
  - "docs/streams/verify-outcomes/**/*.json (landed records): out-of-scope (immutable; never rewritten)"
  - ".gitleaks.toml: out-of-scope (the ruling keeps it unchanged)"
files:
    - tools/desk/internal/deskkit/declaredscope.go
    - tools/desk/internal/deskkit/verifywake.go
    - tools/desk/internal/deskkit/declaredscope_test.go
    - tools/desk/internal/deskkit/scopekey_test.go
    - tools/desk/internal/deskkit/scopekey-mutations.json
    - docs/declared-input-scope.md
    - docs/streams/desk-supervision/verify-wake-v1.md
    - changelog/scope-key-directory-slash.md
checks:
  - id: "1"
    class: host
    run: '(cd tools/desk && o=$(mktemp) && go test ./internal/deskkit -run ''^TestScopeKeyDirectoryForm$'' -count=1 -timeout 120s -v > "$o" 2>&1; grep -F -- ''--- PASS: TestScopeKeyDirectoryForm'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: A literal directory gets `scope:<decl>/`; a literal file, an absent literal and a glob keep `scope:<decl>`; the digest equals a golden value pinned from the base for the same fixture tree
  - id: "2"
    class: host
    run: '(cd tools/desk && o=$(mktemp) && go test ./internal/deskkit -run ''^TestScopeKeyLegacyReceiptReads$'' -count=1 -timeout 120s -v > "$o" 2>&1; grep -F -- ''--- PASS: TestScopeKeyLegacyReceiptReads'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: A receipt with a legacy directory key passes `CheckReceiptScope`, reads unchanged on an unchanged tree, and wakes when a member is added
  - id: "3"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && o=$(mktemp) && go test ./internal/deskkit -run ''^TestScopeKeyAmbiguousForms$'' -count=1 -timeout 120s -v > "$o" 2>&1; grep -F -- ''--- PASS: TestScopeKeyAmbiguousForms'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: Both forms present is refused; `scope:x//`, `scope:/` and a slash-form glob key (`scope:<glob>/`) read could-not-check; a slash key whose path is now a file wakes
  - id: "4"
    class: host
    run: '(cd tools/desk && o=$(mktemp) && go test ./internal/deskkit -run ''^TestScopeKeyLayersIndependent$'' -count=1 -timeout 120s -v > "$o" 2>&1; grep -F -- ''--- PASS: TestScopeKeyLayersIndependent'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: With `CheckReceiptScope` bypassed, the wake reader alone still returns the original digest for a legacy key, and an empty digest never compares equal. With the wake reader stubbed, the completeness check alone still refuses a receipt that lacks the declaration in both forms
  - id: "5"
    class: host
    run: d=$(mktemp -d) && (cd tools/desk && SCOPE_KEY_FIXTURE_DIR="$d" go test ./internal/deskkit -run '^TestScopeKeyLeakSweepFixture$' -count=1 -timeout 120s) && p=docs/streams/verify-outcomes/scope-fixture/01-20261021T000000Z-000000000000.json && test -f "$d/new/$p" && test -f "$d/legacy/$p" && test -f "$d/planted/$p" && gitleaks version | grep -Fx 8.30.1 && cp .gitleaks.toml "$d/new/" && cp .gitleaks.toml "$d/legacy/" && cp .gitleaks.toml "$d/planted/" && { (cd "$d/new" && gitleaks dir . --config .gitleaks.toml --exit-code 9 --no-banner --redact >/dev/null 2>&1); a=$?; (cd "$d/legacy" && gitleaks dir . --config .gitleaks.toml --exit-code 9 --no-banner --redact >/dev/null 2>&1); b=$?; (cd "$d/planted" && gitleaks dir . --config .gitleaks.toml --exit-code 9 --no-banner --redact --report-format json --report-path "$d/planted.json" >/dev/null 2>&1); c=$?; echo "new=$a legacy=$b planted=$c"; test "$a" = 0 && test "$b" = 9 && test "$c" = 9 && jq -e 'length > 0 and all(.[]; .RuleID != "generic-api-key")' "$d/planted.json" >/dev/null && echo planted-rule-dedicated; }
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and prints `new=0 legacy=9 planted=9` then `planted-rule-dedicated`. The producer-built record is clean under pinned gitleaks with the unchanged repo config; its legacy twin is red (fail-first control); a dedicated-rule value as the value of the slash-form key `scope:tools/desk/cmd/desktoken/` is still caught, by a rule other than `generic-api-key` (pins the residual)
  - id: "6"
    class: host
    tags: [mutation, risk-bearing]
    run: 'a=''select(.state != "CLOSED")'' && v=''select((.author.login | sub("^app/";"") | sub("\\[bot\\]$";"")) != "assay-verifier-app")'' && b=''select(.body | test("(^|\\n)Brief: desk-supervision/36\\r?(\\n|$)"))'' && f=".[] | $a | $v | $b | .number" && m=".[] | $a | $b | .number" && k=''[{"number":1,"state":"OPEN","author":{"login":"app/assay-worker-app"},"body":"x\nBrief: desk-supervision/36\n"},{"number":2,"state":"MERGED","author":{"login":"assay-verifier-app[bot]"},"body":"Brief: desk-supervision/36\n"},{"number":3,"state":"MERGED","author":{"login":"app/assay-verifier-app"},"body":"x\nBrief: desk-supervision/36\r\n"},{"number":4,"state":"CLOSED","author":{"login":"app/assay-worker-app"},"body":"Brief: desk-supervision/36\n"}]'' && test "$(jq -nr "$k | $f" | paste -sd, -)" = 1 && test "$(jq -nr "$k | $m" | paste -sd, -)" = 1,2,3 && echo control-ok && M=65a2c1247eab4b5aae35b805900d45a679209e73 && git merge-base --is-ancestor "$M" HEAD && for n in 4628; do h="$(git rev-parse "$M^2")" && s="$(git rev-parse "$M^1")" && test "$h" = aa1e747a69b597a94b85fdf104b034a071d8461f && m="$(git merge-base "$s" "$h")" && test -z "$(git diff --no-renames --name-only "$m" "$h" | grep -vxF -e tools/desk/internal/deskkit/declaredscope.go -e tools/desk/internal/deskkit/verifywake.go -e tools/desk/internal/deskkit/declaredscope_test.go -e tools/desk/internal/deskkit/scopekey_test.go -e tools/desk/internal/deskkit/scopekey-mutations.json -e docs/declared-input-scope.md -e docs/streams/desk-supervision/verify-wake-v1.md -e changelog/scope-key-directory-slash.md -e changelog/desk-supervision-36-scope-key-authoring.md -e docs/streams/desk-supervision/README.md -e docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md)" && test -z "$(git diff --text --no-color --no-renames "$m" "$h" -- tools/ | grep -e ''^[-+].*EnvSweep'' -e ''^[-+].*Setenv'' -e ''^[-+].*os[.]Exit'' -e ''^[-+].*func TestMain'' -e ''^[-+].*func init[(]'' -e ''^[-+].*s2SweepExclusions'' -e ''^[-+].*corpusCopySetExempt'' -e ''^[-+].*corpusOperationalStreams'' -e ''^[-+].*leakShapeRules'' -e ''^[-+].*AllLeakShapes'' -e ''^[-+].*forgeSSHHosts'')" && test -z "$(git diff --no-renames --name-only --text -G ''gitleaks[:]allow'' "$m" "$h")" && echo "#$n untouched" || { echo "#$n TOUCHED"; exit 1; }; done && echo untouched'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: contains, value: control-ok}
    text: 'exit 0; prints `control-ok`, then one `#<N> untouched` line per delivery PR, then `untouched`. Scoped to the delivery, never to a pinned base, so later changes on main cannot turn it red: it finds every open or merged PR whose body carries the exact line `Brief: desk-supervision/36` and whose author is not the verifier App (none found is a failure, not a pass, so run it after the implementation PR exists, in a checkout whose `origin` is this repo). The verifier''s Evidence PRs carry the same trailer but are not deliveries: they add Evidence and outcome records by design, so selecting them would turn the row red for the wrong reason. The selector is proven before the live search: `control-ok` means that on four fixed PR records (a worker-authored open one, a verifier-authored merged one in each login spelling, a closed one) the selector returns only the worker-authored open PR, and the same selector with the verifier-author clause removed (the mutant) returns the verifier-authored ones too, so the control is sensitive to that clause. For each selected PR it diffs the merge-base of its base and head against its head. Each delivery PR must (a) change only the paths named in this brief''s `files:` plus this brief, the stream README and the authoring changelog fragment, so no sweep config, ignore file, `.gitattributes` at any depth, workflow, outcome record, other test file or other package can change at all; (b) add or remove no line under `tools/` naming a sweep environment knob, `Setenv`, `os.Exit`, `TestMain`, an `init` function or the sweep''s package-level state (`--text --no-color`, so an attribute cannot hide a line); and (c) add or remove no inline gitleaks allow marker anywhere (the regex brackets the colon so this row''s own text never matches). A red is fixed in the implementation, never passed by hand'
  - id: "7"
    class: ci
    run: '(cd tools/desk && o=$(mktemp) && go test ./internal/deskkit -run ''^(TestScopeKeyLegacyReceiptReads|TestScopeKeyLeakSweepFixture|TestDeclaredReceiptForms|TestDeclaredMembershipWakes|TestEvaluateWake_UnchangedHolds|TestEvaluateWake_RelevantChangeFires|TestEvaluateWake_UnreadableIsCouldNotCheck|TestEvaluateWake_LegacyAndIncompleteAreUnclassified|TestRootRevisionReader_OfflineAndContained|TestOutcomeRecordWritesReceipt|TestUnchangedThreeState)$'' -count=1 -timeout 240s -v > "$o" 2>&1 && go test ./cmd/deskevidence -run ''^(TestOutcomeBindingRequiresCurrentLandedEvidence|TestOutcomeBindingKeepsExistingIdenticalRecordIdempotent|TestOutcomeInputShapeChangeRequiresFreshVerification|TestOutcomeCannotLandWithoutCurrentEvidence|TestReceiptInputsCoverDeliverables)$'' -count=1 -timeout 240s -v >> "$o" 2>&1 && go test ./cmd/verifyloop -run ''^(TestPlanWakeFixture|TestWakeHoldTable|TestWakeNoTokenIsCouldNotCheckNotClosed)$'' -count=1 -timeout 240s -v >> "$o" 2>&1 && for t in TestScopeKeyLegacyReceiptReads TestScopeKeyLeakSweepFixture TestDeclaredReceiptForms TestDeclaredMembershipWakes TestEvaluateWake_UnchangedHolds TestEvaluateWake_RelevantChangeFires TestEvaluateWake_UnreadableIsCouldNotCheck TestEvaluateWake_LegacyAndIncompleteAreUnclassified TestRootRevisionReader_OfflineAndContained TestOutcomeRecordWritesReceipt TestUnchangedThreeState TestOutcomeBindingRequiresCurrentLandedEvidence TestOutcomeBindingKeepsExistingIdenticalRecordIdempotent TestOutcomeInputShapeChangeRequiresFreshVerification TestOutcomeCannotLandWithoutCurrentEvidence TestReceiptInputsCoverDeliverables TestPlanWakeFixture TestWakeHoldTable TestWakeNoTokenIsCouldNotCheckNotClosed; do grep -qF -- "--- PASS: $t (" "$o" || { echo "no PASS: $t"; exit 1; }; done && ! grep -qF -- ''--- FAIL'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: Admission binding, receipt validation, the producer and the wake fixtures stay green (the flow across all consumers)
  - id: "8"
    class: ci
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: LINT PASS
  - id: "9"
    class: ci
    run: 'git merge-base --is-ancestor 65a2c1247eab4b5aae35b805900d45a679209e73 HEAD && out=$(statusgen --root . --consumers --brief desk-supervision/36 --delivery 65a2c1247eab4b5aae35b805900d45a679209e73 --base 2e355f68913f0f253f1e206089ac394131106287 2>&1) && printf ''%s\n'' "$out" | grep -E ''^summary: '' && printf ''%s\n'' "$out" | grep -qE ''^summary: 4 corroborated, 0 disproved, '''
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the four follow-up rows are corroborated by the implementation diff
  - id: "10"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && o=$(mktemp) && go test ./internal/deskkit -run ''^TestScopeKeyValueMustBeDigest$'' -count=1 -timeout 120s -v > "$o" 2>&1; grep -F -- ''--- PASS: TestScopeKeyValueMustBeDigest'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: A 40-character base62 value under a slash-keyed directory key is refused as could-not-check; a well-formed digest is accepted
  - id: "11"
    class: host
    tags: [mutation]
    run: 'T=$(mktemp -d) && (cd tools/desk && go run ./cmd/muhar -spec internal/deskkit/scopekey-mutations.json > "$T/out" 2>&1); rc=$?; L=$(tail -1 "$T/out"); echo "$L"; [ $rc -eq 0 ] && [ "$L" = ''Totals: 3 caught, 0 NOT CAUGHT, 0 could-not-mutate.'' ]'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and prints exactly `Totals: 3 caught, 0 NOT CAUGHT, 0 could-not-mutate.` (the count is pinned; adding a mutant updates this literal in the same change). Baseline GREEN, positive control CAUGHT, and every mutation CAUGHT: the ambiguous-form refusal, the digest-format check and the slash-form glob refusal each have a test that fails without them'
  - id: "12"
    class: host
    tags: [risk-bearing]
    run: 'git merge-base --is-ancestor 65a2c1247eab4b5aae35b805900d45a679209e73 HEAD && d=$(mktemp -d) && git archive HEAD | tar -x -C "$d" && printf ''probe %s-%s\n'' example withheld-channel > "$d/docs/zz-sweep-plant.md" && { (cd "$d/tools/desk" && go test ./internal/deskkit/ -run ''^TestS2DisclosureSweepIsClean$'' -count=1 -v -timeout 300s > "$d/planted.log" 2>&1); p=$?; (cd tools/desk && go test ./internal/deskkit/ -run ''^TestS2DisclosureSweepIsClean$'' -count=1 -v -timeout 300s > "$d/clean.log" 2>&1 && go test ./internal/deskkit/ -run ''^TestS2ShapeRepoGate$'' -count=1 -v -timeout 300s >> "$d/clean.log" 2>&1 && go test ./internal/deskkit/ -run ''^TestCorpusHasNoWithheldStreamPaths$'' -count=1 -v -timeout 300s >> "$d/clean.log" 2>&1); c=$?; echo "planted=$p clean=$c"; test "$p" != 0 && grep -qF -- ''--- FAIL: TestS2DisclosureSweepIsClean'' "$d/planted.log" && grep -qF -- ''docs/zz-sweep-plant.md'' "$d/planted.log" && test "$c" = 0 && grep -qF -- ''--- PASS: TestS2DisclosureSweepIsClean'' "$d/clean.log" && grep -qF -- ''--- PASS: TestS2ShapeRepoGate'' "$d/clean.log" && grep -qF -- ''--- PASS: TestCorpusHasNoWithheldStreamPaths'' "$d/clean.log" && echo sweep-live; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'prints `planted=1 clean=0` then `sweep-live`. Behavioural: the control sweep''s own S2 tests, run over a copy of this tree with the S2 test-only token (assembled from two halves, so this row never carries it) planted in a scratch `docs/` file, must FAIL; the same S2 tests over the tree as-is, followed by the corpus tests as a second single-pattern run (one token per `-run`, never an alternation), must pass and print PASS lines, so a neutered sweep and a test binary that exits before any test runs are both red. Catches what a path or keyword check cannot see'
---

# Brief 36 — Directory scope keys in outcome records carry a trailing slash; readers accept both forms

## Context

files:
- `tools/desk/internal/deskkit/declaredscope.go`
- `tools/desk/internal/deskkit/verifywake.go`
- `tools/desk/internal/deskkit/declaredscope_test.go`
- `tools/desk/internal/deskkit/scopekey_test.go` (planned)
- `tools/desk/internal/deskkit/scopekey-mutations.json` (planned)
- `docs/declared-input-scope.md`
- `docs/streams/desk-supervision/verify-wake-v1.md`
- `changelog/scope-key-directory-slash.md` (planned)

facts:
- ruling (2026-10-21, driver's own comment, sources line 1): option A — the outcome-record producer
  writes literal-directory `scope:` keys with a trailing `/`; `.gitleaks.toml` stays unchanged.
- producer @ 8121208a6: `declaredscope.go:18` `const InputKeyScopePrefix = "scope:"`;
  `declaredscope.go:519` `result.Shapes[InputKeyScopePrefix+decl] = Sha256Hex(...)`, where `decl`
  is the canonical declaration. Canonicalisation strips a trailing slash
  (`docs/declared-input-scope.md` "A trailing slash is normalized") and `ResolveDeclaredScope`
  refuses a non-canonical declaration (`canonical[0] != decl`, about line 438). So the slash is a
  property of the KEY, decided by the observed path kind, never of the declaration.
- kind source @ 8121208a6: inside `ResolveDeclaredScope`, `tree.PathKind(p)` returns `""` (absent),
  `"blob"` or `"tree"`. A literal declaration (no `*?[`) whose kind is `"tree"` gets the slash key.
  Literal files, absent literals and globs keep today's key exactly.
- readers @ 8121208a6: `CheckReceiptScope` (`declaredscope.go:573`) requires
  `receipt.Inputs[InputKeyScopePrefix+decl] != ""`; the offline wake reader (`verifywake.go:521-527`)
  strips the prefix, resolves `[]string{decl}` and returns `scope.Shapes[input]`. With a slash key
  `decl` would be non-canonical and refused; with a legacy directory key the lookup would miss and
  return `""`. Each is a silent failure: could-not-check, or a spurious wake.
- gitleaks: the pattern sweep (`.github/workflows/leaksweep-pattern.yml`, `GITLEAKS_VERSION: "v8.30.1"`)
  runs rule `generic-api-key` over the whole tree. The record allowlist (`.gitleaks.toml`, block
  "#1804 A′") only admits keys ending in a file extension (`\.[a-z]{1,5}":"[0-9a-f]{64}`), so an
  extensionless key ending in a credential keyword trips. A `/` after the keyword breaks the rule's
  keyword-then-operator match, so the slash form passes without any allowlist.
- compatibility: a new record read by a reader older than this change hits the non-canonical
  refusal or the missing key, so it reports could-not-check, never unchanged. Fail-closed, and the
  same release carries both producer and reader. `verify-wake-v1.md` already says older readers
  report could-not-check on unfamiliar `scope:` keys.
- residual, measured not widened: keys that keep the no-slash form still trip the sweep when they
  end in a credential keyword — an extensionless FILE literal (`scope:x/token` naming a file), an
  ABSENT literal, and a glob whose last segment ends in a credential keyword. Count on main @ 8121208a6 is 0; record
  it in the contract doc, do not fix it here.

single-point-of-failure: the producer's key form is the only thing keeping directory keys clear of
`generic-api-key`. Behind it, the pattern sweep still scans every record and fails closed: a
regression goes red, never silently green. On the read side, the completeness check and the wake
reader are separate functions that fail on different inputs (key presence vs digest
recomputation), and each is tested with the other bypassed.

## Read first

- `docs/declared-input-scope.md` §"Supported path forms" and §"Observation and reader contract".
- `docs/streams/desk-supervision/verify-wake-v1.md` lines 45-85 (inputs grammar) and the
  older-reader note near line 217.
- `tools/desk/internal/deskkit/declaredscope.go` `ResolveDeclaredScope` and `CheckReceiptScope`;
  `tools/desk/internal/deskkit/verifywake.go` `RootRevisionReader` (the `scope:` case).

## Ground rules

- NEVER git push to main, trigger workflows or run mutating infrastructure commands. Branch + draft PR only.
- Stop at `implemented`; a different identity verifies.
- Never rewrite a landed record under `docs/streams/verify-outcomes/`, and never commit a file
  that holds a legacy directory key beside a 64-hex value: the pattern sweep scans the whole tree.
  Negative-control fixtures are generated under a temp dir at test time.
- `.gitleaks.toml` and the leak-sweep workflows are untouched. If greening anything seems to
  need them changed, stop: NEEDS_CONTEXT.
- If anything contradicts repo state, report NEEDS_CONTEXT; don't guess.

## Task

1. **One key helper.** Add `ScopeInputKey(decl, kind string) string` (slash form exactly when `decl`
   is a literal and `kind == "tree"`) and `ParseScopeInputKey(key string) (decl string, dirForm bool, ok bool)`.
   `ok` is false for an empty declaration, a double slash, a non-`scope:` key, or a slash form whose
   declaration is a glob (`scope:<glob>/` is never emitted, so it is refused, never normalised). The parser strips
   at most one trailing `/` and returns the canonical declaration. Use the helper at
   `declaredscope.go:519`. The digest value and its shape terms are unchanged byte for byte.
2. **Completeness check accepts both forms.** `CheckReceiptScope` treats a declaration as covered
   when exactly one of `scope:<decl>` or `scope:<decl>/` is present and non-empty. The `scope:<decl>/`
   alternative exists only for a literal declaration; for a glob, only `scope:<decl>` counts. If both are
   present, refuse with an "ambiguous scope key" error, which reads as could-not-check. Also refuse
   (could-not-check) the value of every `scope:` key, in either form, that is not exactly the digest
   format the producer writes at `declaredscope.go:519`. Once a directory key ends in `/`, the pattern
   sweep's generic rule no longer inspects that value position. This check only REFUSES TO READ such a
   record; it runs at read time and cannot stop a non-digest value from being published. A lint over
   landed records would be a separate, later layer and is not part of this brief.
3. **Wake reader keys on the declaration, not the key string.** In `verifywake.go`'s `scope:` case,
   parse the key with `ParseScopeInputKey`, resolve the canonical declaration, and return the one
   digest that resolution produced, whichever key form it emitted. Then:
   - an unchanged directory read through a legacy key returns the original digest (unchanged);
   - a member added or removed returns a different digest (wake);
   - a path that changed kind returns a different digest (wake);
   - an unparseable key returns `("", false)` (could-not-check).
4. **Contract docs.** In `declared-input-scope.md`, state the two key forms and when each is
   emitted, that readers accept both, that "ambiguous" means both forms present, and the measured
   residual: at a slash-keyed position the generic pattern rule matches no value, dedicated provider
   rules still fire, and readers refuse to read any non-digest value (after publication, not before); and the no-slash keys that can still
   trip the sweep (extensionless file literals, absent literals, globs ending in a credential keyword). Add one sentence after the "A trailing slash is normalized" line saying that
   normalisation applies to declarations and that keys re-add the slash for directories. In
   `verify-wake-v1.md`, extend the input-key grammar to `scope:<canonical-declaration>[/]` and keep
   the older-reader note true: older readers report could-not-check on slash keys.
5. **Tests** in `scopekey_test.go` (planned) with hermetic tree fixtures: `TestScopeKeyDirectoryForm`,
   `TestScopeKeyLegacyReceiptReads`, `TestScopeKeyAmbiguousForms`, `TestScopeKeyLayersIndependent`,
   `TestScopeKeyValueMustBeDigest`, `TestScopeKeyLeakSweepFixture`. `TestScopeKeyValueMustBeDigest`
   asserts a 40-character base62 value under a slash-keyed directory key is refused, and a well-formed
   digest is accepted. No test source commits a token-shaped literal: the base62 value is generated
   at test time, and the golden digest of row 1 is pinned in a form the pinned gitleaks config does not
   flag: one constant whose identifier carries no credential keyword (e.g. `goldenDirDigest`; never split
   a value across constants, which is the shape of a real evasion), checked by
   running the pre-push sweep over the changed files. `TestScopeKeyLeakSweepFixture` builds a real record through `BuildOutcomeRecord` over
   a fixture tree that declares the directory `tools/desk/cmd/desktoken`. When
   `SCOPE_KEY_FIXTURE_DIR` is set, it writes that record to
   `$SCOPE_KEY_FIXTURE_DIR/new/docs/streams/verify-outcomes/scope-fixture/01-20261021T000000Z-000000000000.json`,
   and the same record with the directory key's slash removed to the same path under `legacy/`.
   It also writes, under `planted/` at the same path, the new-form record with the value of the slash-form
   directory key `scope:tools/desk/cmd/desktoken/` replaced by a value that a dedicated provider rule of the pinned gitleaks config matches. That value
   is generated at test time and never committed.
   When the variable is unset it still asserts the producer emitted `scope:tools/desk/cmd/desktoken/`.
   Add a mutation spec, `scopekey-mutations.json` (planned), beside the code in the house format
   (`"test"`, a `"control"` positive control, and `"mutations"`, each `{name,file,old,new}`), whose
   `"test"` runs the rows 3 and 10 tests. It carries exactly these three mutants of `declaredscope.go` (row 11 pins the count): the
   both-forms refusal removed, the digest-format check removed, and the slash-form glob refusal removed.
   Test code calls no `Setenv` or `os.Exit`, defines no `TestMain` or `init`, and reads or writes none of the
   leak sweeps' package-level state: row 6 refuses any such line, and row 12 proves the control sweep still bites.
6. **Changelog.** `changelog/scope-key-directory-slash.md` (planned) under `### Fixed`: outcome records key
   declared directories with a trailing slash so the secret sweep stops flagging them, and old
   records still read.

## Verify (executable — no prose-only DoD items)

Run from the repository root; Go rows run inside the `tools/desk` module.


## Pre-mortem

| Failure mode | Caught by |
|---|---|
| Slash is added to the declaration, so the resolver refuses it as non-canonical | 1, 3 |
| Producer changes the digest value as well as the key, so every legacy receipt wakes | 1 (pinned golden digest), 2 |
| Wake reader still indexes `Shapes[input]`, so legacy directory keys return `""` and wake forever | 2, 4 |
| Completeness check only knows the new form, so historical receipts go could-not-check | 2 |
| Both forms in one receipt accepted silently | 3, 11 (the refusal is load-bearing) |
| Fix proven only on a hand-written key, not on what the producer actually emits | 5 (record built through BuildOutcomeRecord) |
| Fixture is green because gitleaks never ran or ran a different version | 5 (file existence, version pin, legacy twin must be red) |
| Allowlist, ignore-fingerprint file, inline allow marker, `.gitattributes`, control-sweep exclusion, sweep environment knob, early exit or test file, or leak-sweep workflow or job quietly widened or added to get green, by any commit of the delivery | 6 (every delivery PR changes only the declared paths, and adds no knob, exit, initializer or sweep-state line); 12 (the control sweep still fails on a planted token and still runs its tests) |
| Mutant quietly dropped from the spec, so row 11 stays green on fewer mutants | 11 (Totals line pinned to a literal count) |
| Slash key hides a token from the generic pattern rule | 5 (`planted=9`, dedicated rule id: dedicated rules still fire before publication); 10 (readers refuse to read a non-digest value after publication; not a pre-publication control) |
| Glob or file keys change shape by accident | 1 |
| Contract docs describe the wrong grammar | review-only: reviewer reads the two doc edits against rows 1-3 |

## Evidence

<!-- appended at implementation time -->
### Independent verification on desk tools v1.0.65 — 2026-10-29, assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main 5729430698d44ffd874bb25275d056f5a5404dc6, in a detached verifier home. The delivery is PR #4628 (merged as two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, merge-base 62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8), which lies on the first-parent chain of the verified source. The authoring PR is #3824 (0d125de06f8f2223845f8d650702bcbec3b8a9ed). The Verify section is byte-identical at the authoring merge, the merge-base, the first parent, the delivery and the verified source, and `deskpathguard rederive` reports all 12 rows from-base with 0 author-added. Admission (`deskdispatch --check-verifier`, v1.0.65) exited 0 before any row ran and again before this Evidence was written. statusgen on PATH and in the runner image report v1.0.65. Environment: Darwin 27.0.0 host (go1.27.2, gitleaks 8.30.1), KUBECONFIG=/dev/null. No cluster, production or billed endpoint was contacted. Forge reads were read-only (PR state and commit objects of this repo). Logs are kept in scratch outside the home.

Rows 7, 8 and 9 are check:ci rows, which the darwin host cannot sandbox, so they ran in the closed admission bracket: host `statusgen verifyrun --open-bracket` (tree sha256:14caf0ea5681), then the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.65 (digest sha256:1af55e60c922; statusgen v1.0.65, git 2.56.0, go1.27.3 inside; linux/amd64 under emulation), then host `--close-bracket`. The container ran with `--network none --read-only --cap-drop ALL`, no-new-privileges and uid 501; only lo and tunl0 exist inside it. The run root was a no-hardlinks clone of the home at the verified source, mounted read-only at the home's own path, and its tree digest equals the receipt's. HOME was a read-only copy of the roster file, which holds no credentials, and no token entered the container. `statusgen verifyrun --bracket-digest` on the closed witness reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The closed witness, verbatim:


Tree-Digest: sha256:14caf0ea56811f25c67d30cc8f736f33e114ece3a6504c05fc4a241f9def8d9f
Container-Image: sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f
Verification-Attestation: medici-finance/assay#4815 run=463af40eb8a96cfba2455ef5f39b91c26c4b4250ea4d8b36f13209b74bc3a10b source=5729430698d44ffd874bb25275d056f5a5404dc6 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=463af40eb8a96cfba2455ef5f39b91c26c4b4250ea4d8b36f13209b74bc3a10b source=5729430698d44ffd874bb25275d056f5a5404dc6 tree=sha256:14caf0ea56811f25c67d30cc8f736f33e114ece3a6504c05fc4a241f9def8d9f witness=sha256:f04318352e195c64a21086dd323e6934cd805e957f8fff1fa72a82a7db532220 opened=2026-10-29T17:02:53Z closed=2026-10-29T17:23:00Z before=receipt after=check-verifier

Rows 1 to 6 and 10 to 12 are `check` rows, so they ran on the host. The host witness below is from `statusgen verifyrun --rows 1,2,3,4,5,6,10,11,12 --dry-run` in the home, after the bracket closed (17:26Z to 17:28Z). The table was printed, not written into the home. Its bytes, verbatim:

Verification-Attestation: medici-finance/assay#4815 run=463af40eb8a96cfba2455ef5f39b91c26c4b4250ea4d8b36f13209b74bc3a10b source=5729430698d44ffd874bb25275d056f5a5404dc6 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

verifyrun records only an exit status and an output hash. Rows 1 to 5 and 10 to 12 each assert their own Expect inside the command (the PASS-line grep, the new/legacy/planted exit codes and rule check, the exact Totals line, the planted/clean exit codes and PASS lines), so exit 0 discharges the stated output. The row 11 output hash equals the sha256 of the exact line `Totals: 3 caught, 0 NOT CAUGHT, 0 could-not-mutate.` and the row 12 hash equals that of `planted=1 clean=0` followed by `sweep-live`. The key lines below come from separate captures of the same commands. Those captures are supplemental and earn no row credit.


Verification-Table: delivery=65a2c1247eab4b5aae35b805900d45a679209e73 base=62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8 original=0d125de06f8f2223845f8d650702bcbec3b8a9ed

Risk-bearing values: every risk field is `no` and the gate is model, but the delivery touches tools/desk/internal/deskkit/, so the procedure applies. The enumeration covered the delivery diff 2e355f68913f..65a2c1247eab, which has 7 files: declaredscope.go, verifywake.go, scopekey_test.go, scopekey-mutations.json, two contract docs and a changelog fragment. These are the literals it found, ranked by what they gate:
1. the scope digest format `^[0-9a-f]{64}$` at declaredscope.go:21, which gates receipt acceptance;
2. the three golden digests at scopekey_test.go:17, :20 and :21;
3. the ambiguity and shape counts `len(canonical) != 1` at declaredscope.go:53 and `len(scope.Shapes) != 1` at verifywake.go:530;
4. the glob metacharacters `*?[` at declaredscope.go:23 and the directory kind `tree` with its `/` suffix at declaredscope.go:29-30;
5. the planted-token shapes at scopekey_test.go:299 and :350;
6. the 120s test timeouts in the mutation spec, which are operational and rank last.

- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21 — the only writer of a scope value (declaredscope.go:648) is Sha256Hex (audit.go:287), the lowercase hex encoding of a 32-byte sha256 sum, which is exactly 64 characters of [0-9a-f].
- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21 — the first-parent producer, run over the same fixture tree, writes exactly these values, so the pins come from the base and not from the changed code.
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:530 — a declaration must resolve to exactly one canonical path and one shape. That is the brief's both-forms-refused rule, and row 3 together with its row 11 mutant (`if plain && dir {`) shows the check is live.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30 — both are the same values the first-parent file already used for glob detection (line 443) and for the directory kind (lines 492 and 621), so the keying rule does not change what counts as a glob or a directory.
- RISK-VALUE: DERIVED — planted token `ghp_` + 36 base62 @ scopekey_test.go:350 — this is the classic GitHub personal-token shape. The row 5 capture shows gitleaks attributes it to github-pat alone. The 40-character base62 value at :299 is the generic-api-key shape the brief keeps out of digest positions, and row 10 shows it is refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json — an operational time budget chosen by the author. It bounds runtime only and gates no acceptance value.

**VERIFY: BLOCKED** 8/12 @ 5729430698d4 — rows 1-5 and 10-12 pass, and the closed bracket reports verdict=match. Rows 6, 7, 8 and 9 are COULD-NOT-CHECK, with no obligation observed failing. Row 6: the admitted run strips the forge token the row needs. Row 7: the package test budget of 300s is exceeded under emulation. Row 8: lint red on desktools-v2/65 without `--acceptance-forge`, outside this brief. Row 9: delivery not derivable until this Evidence's Verification-Table marker lands. Leave the lifecycle at implemented.

### Independent verification on desk tools v1.0.67 — 2026-10-30, assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main 011f14965ef2cf173ee6be4ec3d4f319bb55ccae, in a detached verifier home. The delivery is PR #4628 (merged as two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, merge-base 62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8). The authoring PR is #3824. `deskpathguard rederive` over this home reports 12 rows, 0 author-added. The verifier did not implement this brief. Host: darwin-arm64, go1.27.2, git 2.56.0, gitleaks 8.30.1.

Rows 7, 8 and 9 are check:ci rows, so they ran in the closed admission bracket, in the arm64 image of ghcr.io/medici-finance/verify-runner:v1.0.67 (digest sha256:5fa242b9d02a). The bracket opened at 23:08:05Z and closed at 23:14:40Z. `statusgen verifyrun --bracket-digest` reports `verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`. Its bytes, verbatim:

Tree-Digest: sha256:8efeda67ba2e48ea5955b3b46beac792fba116f581ab6029ab97c0c654ca294d
Container-Image: sha256:5fa242b9d02a5f769fe9d541f5a8ad33ae291e418a735617faf4812ef21e8629
Verification-Attestation: medici-finance/assay#5062 run=9fbf4e41b2ec1fa6e45eff4016c74f41b26c218270568173094b49e6f33dfd61 source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=9fbf4e41b2ec1fa6e45eff4016c74f41b26c218270568173094b49e6f33dfd61 source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae tree=sha256:8efeda67ba2e48ea5955b3b46beac792fba116f581ab6029ab97c0c654ca294d witness=sha256:31cd7e1ae28e2ff25417cdcfc4adfdf2544eb2ddb81ab2e963f0b20ee8404f7a opened=2026-10-30T23:08:05Z closed=2026-10-30T23:14:40Z before=receipt after=check-verifier

Rows 1 to 6 and 10 to 12 are `check` rows, so they ran on the host. The host witness below is from `statusgen verifyrun --rows 1,2,3,4,5,6,10,11,12 --dry-run` in the home, after the bracket closed. The table was printed, not written into the home. Its bytes, verbatim:

Verification-Attestation: medici-finance/assay#5062 run=9fbf4e41b2ec1fa6e45eff4016c74f41b26c218270568173094b49e6f33dfd61 source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

verifyrun records only an exit status and an output hash, so each Observed cell below says how far that goes for its row.


Disclosures:

- **Refused first bracket.** The first bracket attempt was refused before any row ran, with this message: `statusgen verifyrun: container admission refused; no Verify rows executed: the mounted root <verifier home> digests to sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855, not the sha256:8efeda67ba2e48ea5955b3b46beac792fba116f581ab6029ab97c0c654ca294d the host recorded at the open step. The container is not running the admitted home`. The home was mounted at its own host path, which came up empty under this host's container runtime; e3b0c442 is the sha256 of empty input. Its close and digest steps then refused on the missing witness. The second attempt ran the same check unchanged, with the home mounted at another path, and the digest matched the true tree. The coordinating desk's reading is that a refused empty-mount digest, followed by the same unchanged check passing on the true tree, is not a bypass. The reader should weigh that reading; the verifier did not decide it alone.
- **Mount.** The admitted bracket ran with `--network none --read-only --cap-drop ALL --security-opt no-new-privileges` as a non-root user, with a tmpfs at /tmp. The home was mounted read-only at /work, a gitfile read-only over /work/.git pointing at /gitc, and the git common dir read-only at /gitc. The module cache, the receipt and a roster copy were read-only. `GOPROXY=off`, `GOSUMDB=off`, `GOFLAGS=-mod=readonly`, `--root /work`.
- **Sibling scratch.** The verifier took this mount recipe from a sibling verifier's scratch directory and read other sibling verifiers' scratch and task output in the same search. Those verifiers were working other briefs in the same session. The verifier also ran read-only probe containers to find the mount that works. None of this is credited as evidence for any row.
- **Early report.** The verifier sent the desk an early report before this run finished, at the desk's request. The desk then told it to finish under the same dispatch. The rows above come from the finished run.
- **Row 6 credential.** The host invocation set no forge token variable, and an admitted verifyrun removes those variables from each row. The row's `gh` still authenticated. statusgen's own source documents this path: a row that runs the forge CLI itself still finds the stored login, and the cell shim also supplies an ambient copy of it. So row 6 read the forge with a stored login, not a verifier App token; the witness does not record which login. The row's reads are read-only. Its pass is recorded as the run shows it. No token supplement was run for this row. On 2026-10-29 the same row exited 1 under a different credential environment, so its result depends on the runner's credentials, and a desk that requires the verifier's own identity for forge reads may wish to re-run it.

Supplemental probes, no credit (rows 7 and 8, run in the same image and mounts, outside the bracket):

- Row 7 as written, under host load near 40 on 6 CPUs: exit 1, `panic: test timed out after 5m0s` in deskkit at 300.053s with TestS2SweepControlIsLive running, 0 `--- FAIL` lines. untrustcorpus, deskevidence (164.355s) and verifyloop (24.120s) were `ok`.
- Deskkit package alone with `-timeout 1500s`, once the load had fallen: exit 0, `ok` in 200.974s. That is inside the row's 300s budget, so a re-run on a quieter host may discharge row 7 as written. This probe does not discharge it.
- Row 8 as written: exit 1, and its output hash equals the witness hash sha256:b6ed4f3e3c85. The single PROBLEM is `desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, followed by `LINT: FAIL 1 problem(s)`. The string desk-supervision/36 appears nowhere in the capture.

Risk-bearing values: every risk field is `no` and the gate is model, but the delivery touches tools/desk/internal/deskkit/, so the procedure applies. The literals were enumerated at the verified source and ranked by what they gate.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21 — recomputed outside the toolchain from the first-parent producer's shape format (declaredscope.go lines 487, 509 and 519 at 2e355f68913f: sorted `kind:path` entries, NUL-joined, sha256 hex) over the test's fixture, and all three match the pins.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21 — the only writer of a scope value (declaredscope.go:730) is Sha256Hex (audit.go:287), the lowercase hex of a 32-byte sum, which is exactly 64 characters of [0-9a-f].
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30 — the first-parent file already uses the same values (lines 443 and 446 for globs, lines 492 and 621 for the directory kind), so the keying rule does not change what counts as either.
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:535 — a declaration must resolve to exactly one canonical path and one shape, which is the brief's both-forms-refused rule. Rows 3 and 11 pass in this run.
- RISK-VALUE: DERIVED — planted token `ghp_` + 36 base62 @ scopekey_test.go:350 — this is the classic GitHub personal-token shape, and row 5 requires that no planted finding is attributed to generic-api-key. The 40-character base62 value at :299 is the shape row 10 shows refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2 — an operational budget chosen by the author. It bounds runtime only and gates no acceptance value.

**VERIFY: BLOCKED** 10/12 @ 011f14965ef2 — rows 1-6 and 9-12 pass, and the closed bracket reports verdict=match. Rows 7 and 8 are could-not-run, with no acceptance obligation observed failing.

Uncovered rows:

- Row 7: `(cd tools/desk && go test ./internal/deskkit/... ./cmd/deskevidence/... ./cmd/verifyloop/... -count=1 -timeout 300s)`. Could-not-run reason: the deskkit package exhausted its 300s budget under concurrent host load. Blocker: environment time budget, the same class as #4179. Needed capability: a fresh bracket on a host with spare capacity. Next actor: the desk, by re-dispatching when load is lower.
- Row 8: `statusgen --root . --lint`. Could-not-run reason: lint is red on desktools-v2/65 because the network-off lane cannot read human authority without `--acceptance-forge`. Blocker: #4823. Needed capability: a resolution of #4823 or a row definition that can run in this lane. Next actor: the driver or desk owning #4823.

### Independent verification on desk tools v1.0.75 — 2026-11-06, assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main 75c8d54da108ba3706f4b23ff3491fa94dad5a05, in a detached verifier home. The delivery is PR #4628 (two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, second parent aa1e747a69b597a94b85fdf104b034a071d8461f, merge-base 62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8). The authoring PR is #3824. `deskpathguard rederive` over this home reports 12 rows, 0 author-added. The verifier did not implement this brief. Host: darwin-arm64, go1.27.2, statusgen v1.0.75, gitleaks 8.30.1, `KUBECONFIG=/dev/null`.

Rows 7, 8 and 9 are check:ci rows, so they ran in the closed admission bracket, in the arm64 image of ghcr.io/medici-finance/verify-runner:v1.0.75 (digest sha256:732786a33ebf). The container had no network, a read-only root and no capabilities. The home, its git directory and the host module cache were mounted read-only, with `GOPROXY=off`. The bracket opened at 16:40:21Z and closed at 16:48:16Z, and `--bracket-digest` reports verdict=match. Its bytes, verbatim:

Tree-Digest: sha256:926ed845203f0c8d3f003a640060f788c08bb1479f53c5da88469c9b334ed2cb
Container-Image: sha256:732786a33ebfa6dc1d80d396781df1f31c5331f67a8c0bd97518785f5a72b173
Verification-Attestation: medici-finance/assay#5600 run=d7214d036e54b995174b6c46207f60ff265720b4827c6ba1f0da0deb21cdefbb source=75c8d54da108ba3706f4b23ff3491fa94dad5a05 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d7214d036e54b995174b6c46207f60ff265720b4827c6ba1f0da0deb21cdefbb source=75c8d54da108ba3706f4b23ff3491fa94dad5a05 tree=sha256:926ed845203f0c8d3f003a640060f788c08bb1479f53c5da88469c9b334ed2cb witness=sha256:c5172e7766bea1dbf3c9af433dfd1156f978627a1c4f5685acdb53e35ea17dc4 opened=2026-11-06T16:40:21Z closed=2026-11-06T16:48:16Z before=receipt after=check-verifier

Verification-Table: delivery=65a2c1247eab4b5aae35b805900d45a679209e73 base=62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8 original=0d125de06f8f2223845f8d650702bcbec3b8a9ed

Rows 1-6 and 10-12 are check rows. They ran on the host under the verifier's normal HOME, with no forge variable set:

Verification-Attestation: medici-finance/assay#5600 run=d7214d036e54b995174b6c46207f60ff265720b4827c6ba1f0da0deb21cdefbb source=75c8d54da108ba3706f4b23ff3491fa94dad5a05 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

- **Row 6 is red because of its Verify definition, not because of the delivery.** The row's forge search selects every PR that is not closed, whose body carries `Brief: desk-supervision/36`, and whose author is not the verifier App. On 2026-11-06 that set is #3824 (the authoring PR), #4628 (the delivery) and the open draft #5221 (worker App, "Verify table runs offline and fails first", head 70d90999735f). #5221 edits this brief and adds `changelog/desk-supervision-36-verify-table.md`. That path is not in the row's allowlist, so the loop reports #5221 as touched and exits 1. The body of #5221 predicts this exact selection. I identified #5221 with a read-only PR listing on the stored forge login, which is the same login the row itself uses (#5081). That listing was diagnosis, not a row run. Supplemental local check, no credit and no forge read: I ran the row's three tests over the delivery itself, from merge-base 62a8a9915e3c to PR head aa1e747a69b5. They found 0 paths outside the allowlist, 0 matching lines under `tools/` and 0 files that change an inline allow marker.
- **Row 7, supplemental probe, no credit.** The probe ran the row as written, in the same image and mounts but outside the bracket, with a host load average between 10 and 27. It exited 1 with `panic: test timed out after 5m0s`, and deskkit reported `FAIL` at 300.038s while TestCalloutTimeout was still running. There were 0 `--- FAIL` lines. untrustcorpus passed (0.007s), as did deskevidence (146.837s) and verifyloop (17.037s). This is a time budget, not a failed assertion, and it is the same class as #4179.
- **Row 8, supplemental probe, no credit.** Same image and mounts. The probe exited 1 with `LINT: FAIL 2 problem(s)`. Both problems are protected-table acceptance transitions on other briefs, desk-tools/37 and desktools-v2/65, and both need `--acceptance-forge` to read human approval in the network-off lane (#4823). The string desk-supervision/36 does not appear anywhere in the capture.
- **Fail-first does not apply.** The risk frontmatter answers no to all four questions. The row classes are check, check +mutation and check:ci. No row carries a risk-bearing, live, mutating or end-to-end tag, so `--fail-first` selects no row.
- **#5221 rewrites rows 6, 7, 8, 9 and 12.** Its new rows pin the delivery, name the tests and drop the forge read. It is waiting on a human `acceptance-transition` approval. These Verify-definition reds clear when it lands.

Risk-bearing values. Every risk field is `no` and the gate is model, but the delivery touches tools/desk/internal/deskkit/, so I re-enumerated the literals at 75c8d54da108.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21 — recomputed with shasum, outside the toolchain, from the first-parent producer's shape format (declaredscope.go lines 487, 509 and 519 at 2e355f68913f: sorted `kind:path` entries, NUL-joined, sha256 hex) over the test's fixture; all three match the pins.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21 — the only writer of a scope value (declaredscope.go:868) is Sha256Hex (audit.go:287), the lowercase hex of a 32-byte sum, which is exactly 64 characters from [0-9a-f]. The non-digest refusal is at :924 and the file digest check at :928.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30 — the first-parent file already uses the same values (lines 443 and 446 for globs, lines 492 and 621 for the directory kind), so the keying rule does not change what counts as either.
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:568 — a declaration must resolve to exactly one canonical path and exactly one shape, which is the brief's rule that both forms are refused. Rows 3 and 11 pass in this run.
- RISK-VALUE: DERIVED — planted `ghp_` + 36 base62 @ scopekey_test.go:350 — this is the classic GitHub personal secret shape, and row 5 requires that no planted finding is attributed to generic-api-key. The 40-character base62 value at :299 is the shape row 10 shows refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2 — an operational budget the author chose. It bounds runtime only and gates no acceptance value.

#### Correction — 2026-11-06 rework

The row 6 bullet above names the wrong selection set. The row's selector keeps a PR only when its body has a line that is exactly `Brief: desk-supervision/36`, and the body of #3824 (the authoring PR) has no `Brief:` line at all, so the body clause drops it. On 2026-11-06 the set the row selects is #4628 (the delivery) and the open draft #5221. The raw forge search matches #3824 by its text, but the row's body clause removes it. This was checked by reading the three PR bodies and applying the row's own body test to each, without running the row: #3824 false, #4628 true, #5221 true. This agrees with the 2026-10-29 Evidence for this row, where the selector picked #4628 only. The conclusion stands as written: the loop reports #5221 as touched and exits 1, which the witness hash 8e4666ce23ec records, and #4628 is clean under all three checks. The selector has no second defect.

**VERIFY: BLOCKED** 9/12 @ 75c8d54da108 — rows 1-5 and 9-12 pass, and the closed bracket reports verdict=match. Rows 6, 7 and 8 are red, and none of them traces to the delivery. Row 6: the selector now catches the open Verify-table PR #5221, while the delivery #4628 itself is clean under all three of the row's checks. Row 7: the 300s package budget ran out under host load with no failed assertion (#4179 class). Row 8: lint is red only on two other briefs' acceptance transitions (#4823). Blocker: check-definition. #5221 is the fix and is waiting on a human acceptance transition. Leave the lifecycle at implemented.

### Independent verification on desk tools v1.0.78 — 2026-11-08, assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main d725ec020dd66d4ff160ff8c02abbab6bb117631, in a detached verifier home. The delivery is PR #4628 (two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, merge-base 62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8). The Verify table is unchanged since the 2026-11-06 run; only Evidence was added. `deskpathguard rederive` over this home reports 12 rows, all from-base, 0 author-added. The verifier did not implement this brief. Admission (`deskdispatch --check-verifier`) exited 0 before any row ran. Host: darwin-arm64, go1.27.2, git 2.56.0, statusgen v1.0.78, gitleaks 8.30.1, `KUBECONFIG=/dev/null`.

Rows 7, 8 and 9 are check:ci rows, so they ran in the closed admission bracket, in the linux/arm64 image of ghcr.io/medici-finance/verify-runner:v1.0.78 (index sha256:c56e458da79c, arm64 manifest sha256:3cb0014a71fa). The container had no network, a read-only root, no capabilities and no-new-privileges, and ran as a non-root user. The home, its git directory, the host module cache, the receipt and a roster-only HOME were mounted read-only, with `GOPROXY=off`. The bracket opened at 00:26:27Z and closed at 00:41:19Z, and `--bracket-digest` reports verdict=match. A first container attempt in the same bracket ran without a row filter and was stopped by SIGTERM after about 280s, before it wrote any witness. It is discarded and earns no credit. A supplemental probe container (a diagnostic, not a table row) was refused by the client-side write guard before it started, and was not run. The second container ran rows 7, 8 and 9 only. The closed bracket's witness bytes, verbatim:

Tree-Digest: sha256:a47c4a328abb105b6dbe7c122b78f65f9f4f830c2d85185e933fcfeb1628424a
Container-Image: sha256:3cb0014a71faf50db03e13189af8e2505a310473e41111c24c559e5dee2a519b
Verification-Attestation: medici-finance/assay#5716 run=5f69f4d4dc8b6ce09e95c7992023b226fc1f6a4b754b4c906077392fdb19bcd9 source=d725ec020dd66d4ff160ff8c02abbab6bb117631 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5f69f4d4dc8b6ce09e95c7992023b226fc1f6a4b754b4c906077392fdb19bcd9 source=d725ec020dd66d4ff160ff8c02abbab6bb117631 tree=sha256:a47c4a328abb105b6dbe7c122b78f65f9f4f830c2d85185e933fcfeb1628424a witness=sha256:f879f989be26d7ffca33752cf459eb63af4820a035420c0849a3c36544a36c96 opened=2026-11-08T00:26:27Z closed=2026-11-08T00:41:19Z before=receipt after=check-verifier

Verification-Table: delivery=65a2c1247eab4b5aae35b805900d45a679209e73 base=62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8 original=0d125de06f8f2223845f8d650702bcbec3b8a9ed

Rows 1-6 and 10-12 are check rows. They ran on the host under the verifier's normal HOME, with no forge variable set:

Verification-Attestation: medici-finance/assay#5716 run=5f69f4d4dc8b6ce09e95c7992023b226fc1f6a4b754b4c906077392fdb19bcd9 source=d725ec020dd66d4ff160ff8c02abbab6bb117631 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

- **Row 6 is red for the same reason as on 2026-11-06, which is the Verify definition, not the delivery.** Its output digest this run, sha256:8e4666ce23ec, is byte-identical to the 2026-11-06 witness. That witness recorded the selector picking the delivery #4628 (untouched) and the open draft #5221, which the loop reports as touched. I made no forge read in this run, and the row ran only through verifyrun. Supplemental local check, no credit and no forge read: I ran the row's three diff tests over the delivery itself, from merge-base 62a8a9915e3c to PR head aa1e747a69b5. They found 0 paths outside the allowlist, 0 matching lines under `tools/` and 0 files that change an inline allow marker. The blocker is still #5081.
- **Row 7 exited 1 inside the bracket.** Its output digest (sha256:3026a3118496) differs from 2026-11-06, and the container log has only verifyrun's summary lines, so this run did not show the failing test's text. I did not re-run the row. Whether it is again the 300s package budget, as on 2026-11-06, is not confirmed by this run.
- **Row 8, supplemental diagnostic, no credit.** I ran the row's command once on the host, over this home with its Evidence edit. It exited 1 with `LINT: FAIL 2 problem(s)`. Both problems are protected-table acceptance transitions on other briefs, desk-tools/37 and desktools-v2/65, which need `--acceptance-forge` to check human authority. Neither names this brief. This is the #4823 class, as on 2026-11-06.
- **Fail-first selects row 12, and the reason is a tag match, not risk.** `statusgen verifyrun --fail-first --base 2e355f68913f --dry-run --rows 1,2,3,4,5,10,11,12` (no witness written) marked rows 1-5, 10 and 11 not-selected, and ran row 12 at base: `base=2e355f68913f green rc=0`. It then flagged row 12 as non-discriminating. The risk fields are all no and row 12's class is check. It is selected only because the risk-tag pattern `\b(risk-bearing|live|mutating|end-to-end)\b` matches `live` inside the row's `sweep-live` echo marker. Row 12 proves that the disclosure sweep is live, and the delivery does not change that, so it is green at base by design. The open draft #5221's rewritten table still carries `sweep-live` in row 12. Rows 6, 7, 8 and 9 were left out of this dry run: row 6 reads the forge, and 7-9 are check:ci rows, so the dry run would have re-run them outside the bracket. None of the four carries a risk tag.
- **`statusgen verifyrun --check` on this brief exits 2.** It refuses the protected table on a verdict mismatch: the latest recorded verdict is not PASS. The verdict below is the same, so the refusal stands.
- **Admission.** `deskdispatch --check-verifier` exited 0 again after the host run, with this Evidence in place, binding run 5f69f4d4dc8b and source d725ec020dd6.

Risk-bearing values. Every risk field is `no` and the gate is model, but the delivery touches tools/desk/internal/deskkit/, so I re-enumerated the literals at d725ec020dd6.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21 — recomputed with shasum, outside the toolchain, as the sha256 of the sorted, NUL-joined kind:path terms (the first-parent producer's format). All three match.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21 — the only writer of a scope value (declaredscope.go:868) is Sha256Hex (audit.go:287), the lowercase hex of a sha256, which is exactly 64 hex characters.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30 — these are the same values the first-parent file uses for globs and for the directory kind.
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:568 — a declaration must resolve to exactly one canonical path and exactly one shape, which is the brief's rule that both forms of one path are refused.
- RISK-VALUE: DERIVED — planted `ghp_` + 36 base62 @ scopekey_test.go:350, and the 40-character base62 non-digest @ scopekey_test.go:299 — the first is the classic GitHub personal secret shape, and the second is a value that is not a digest but has digest-like length, so it must be refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2 — an operational budget the author chose. It bounds runtime only and gates no acceptance value.

**VERIFY: BLOCKED** 9/12 @ d725ec020dd6 — rows 1-5 and 9-12 pass, and the closed bracket reports verdict=match. Rows 6, 7 and 8 are red, and none of them traces to the delivery. Row 6: the selector still catches the open draft #5221, which is #5081. Row 7: the package run exited 1, and this run did not show the cause. Row 8: two lint problems on other briefs (#4823 class). Separately, fail-first flags row 12 as non-discriminating only because `live` matches inside `sweep-live`.

### Independent verification on desk tools v1.0.78 — 2026-11-08 (run 03761bc54c64), assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main 6a5906851eb0b9dbc640d15aa35f10b70f7bc7a8, in a detached verifier home. This is a re-verification under v1.0.78; the outcome record from the previous run (36-20261108T005242Z) landed on main via #5733 (6652c129) and stands; this run writes its own record beside it. The delivery is PR #4628 (two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, second parent aa1e747a69b597a94b85fdf104b034a071d8461f, merge-base 62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8). Since d725ec020dd6 the delivery's paths are unchanged; the only commits touching related paths land Evidence on this brief and on another brief. The Verify table is unchanged. `deskpathguard rederive` over this home reports 12 rows, all from-base, 0 author-added. The verifier did not implement this brief. Admission (`deskdispatch --check-verifier`) exited 0 before any row ran. Host: darwin-arm64, go1.27.3, git 2.56.0, statusgen v1.0.78, gitleaks 8.30.1, `KUBECONFIG=/dev/null`.

Rows 7, 8 and 9 are check:ci rows, so they ran in a closed admission bracket, in the linux/arm64 image of ghcr.io/medici-finance/verify-runner:v1.0.78 (index sha256:c56e458da79c, arm64 manifest sha256:3cb0014a71fa; go1.27.3 linux/arm64, git 2.56.0 inside). The container had no network, a read-only root, no capabilities and no-new-privileges, and ran as a non-root user. The home, its git directory, the host module cache, the receipt, a roster-only HOME and a synthetic passwd/group pair naming the runner's uid were mounted read-only, with `GOPROXY=off`.

A first bracket (opened 02:09:53Z) ran rows 7, 8 and 9 without the synthetic passwd/group pair. Row 7 failed there for an environmental reason: the runner uid had no passwd entry, so `user.Current()` failed in `TestOverrideIdentityResolvesRosterLogin`, and that test's skip guard then dereferenced the nil user (tools/desk/internal/deskkit/scanoverride_identity_test.go:105) and panicked. That attempt is discarded as an environment fault (#4329) and earns no credit. The second bracket opened at 02:17:50Z and closed at 02:21:52Z with the passwd/group pair mounted, ran rows 7, 8 and 9 only, and `--bracket-digest` reports verdict=match. The closed bracket's witness bytes, verbatim:

Tree-Digest: sha256:d74519925e630a6905b48624f5600539db39683b4d8f8f86d6150ed5bb21da79
Container-Image: sha256:3cb0014a71faf50db03e13189af8e2505a310473e41111c24c559e5dee2a519b
Verification-Attestation: medici-finance/assay#5745 run=03761bc54c64120d7ddb04913f8c0142ec7d95559a2301db4e426e7802377b4b source=6a5906851eb0b9dbc640d15aa35f10b70f7bc7a8 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=03761bc54c64120d7ddb04913f8c0142ec7d95559a2301db4e426e7802377b4b source=6a5906851eb0b9dbc640d15aa35f10b70f7bc7a8 tree=sha256:d74519925e630a6905b48624f5600539db39683b4d8f8f86d6150ed5bb21da79 witness=sha256:9a162f79f100571ea4829fab89b01d013ec499c0e0c962350c9ecd3197a91634 opened=2026-11-08T02:17:50Z closed=2026-11-08T02:21:52Z before=receipt after=check-verifier

Verification-Table: delivery=65a2c1247eab4b5aae35b805900d45a679209e73 base=62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8 original=0d125de06f8f2223845f8d650702bcbec3b8a9ed

Rows 1-6 and 10-12 are check rows. They ran on the host through `statusgen verifyrun` (02:25:29Z to 02:26:54Z), under the verifier's normal HOME, with no forge variable set:

Verification-Attestation: medici-finance/assay#5745 run=03761bc54c64120d7ddb04913f8c0142ec7d95559a2301db4e426e7802377b4b source=6a5906851eb0b9dbc640d15aa35f10b70f7bc7a8 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

- **Row 6 is red for the same reason as on 2026-11-06 and the earlier 2026-11-08 run, which is the Verify definition, not the delivery.** Its output digest this run, sha256:8e4666ce23ec, is byte-identical to both earlier witnesses, which recorded the selector picking the delivery #4628 (untouched) and the open draft #5221, which the loop reports as touched. #5221 is still a draft that rewrites rows 6, 7, 8, 9 and 12 and waits on a human acceptance transition. I made no forge read in this run, and the row ran only through verifyrun. The blocker is still #5081.
- **Row 7 exited 1 inside the bracket, and the failing test is outside the delivery.** Diagnostic probes (not table rows, no credit) ran the row's command in the same image with the same mounts. With a plain `sh` environment it exited 0 (deskkit 171.8s, deskevidence 63.1s, verifyloop 7.6s). With `bash -o pipefail` and the same row environment verifyrun admits (forge and shell-startup variables stripped, and the `GIT_CONFIG_NOSYSTEM`, `GIT_ATTR_NOSYSTEM`, `GIT_NO_REPLACE_OBJECTS`, `GIT_TERMINAL_PROMPT`, `GIT_ASKPASS` and `GIT_CONFIG_COUNT` grep pins appended) it exited 1, with `--- FAIL: TestLandedApprovalContext` at tools/desk/cmd/deskevidence/landed_test.go:537: `closure docs/streams/verify-outcomes/vf/01-test.json lost repository authority: origin="" err=gitcore: remote-url origin: no URL configured`, and the same message for `docs/streams/verify-outcomes.jsonl`. The test adds an origin remote with `git remote add` and then reads it back through gitcore from the landed closure tree, and that read returns no URL under the admitted environment. The test and `landedClosureTree` belong to deskevidence, which the delivery does not touch. In that probe the delivery's own deskkit packages pass (`ok` 164.7s) and verifyloop passes; deskevidence is the only failing package, and `TestLandedApprovalContext` is its only failing test.
- **Row 8, supplemental diagnostic, no credit.** I ran the row's command once in the image outside the bracket. It exited 1 with `LINT: FAIL 2 problem(s)`. Both problems are protected-table acceptance transitions on other briefs, desk-tools/37 and desktools-v2/65, which need `--acceptance-forge` to check human authority. Neither names this brief. This is the #4823 class, as in both earlier runs.
- **Fail-first selects row 12, and the reason is a tag match, not risk.** `statusgen verifyrun --fail-first --base 2e355f68913f --dry-run --rows 1,2,3,4,5,10,11,12` (02:32:34Z to 02:34:17Z, exit 1, no witness written) marked rows 1-5, 10 and 11 not-selected, and ran row 12 at base: `base=2e355f68913f green rc=0`, then `pass exit=0` at head. It flagged row 12 as non-discriminating. Every risk field is no and row 12's class is check. It is selected only because the risk-tag pattern matches `live` inside the row's `sweep-live` echo marker. Row 12 proves that the disclosure sweep is live, and the delivery does not change that, so it is green at base by design. Rows 6, 7, 8 and 9 were left out of this dry run: row 6 reads the forge, and 7-9 are check:ci rows that would have re-run outside the bracket. None of the four carries a risk tag.
- **`statusgen verifyrun --check` on this brief exits 2.** It refuses the protected table on a verdict mismatch: the latest recorded verdict is not PASS. The verdict below is the same, so the refusal stands. `--bracket-digest` reports verdict=match for all five recorded brackets, this run's included.
- **Admission.** `deskdispatch --check-verifier` exited 0 again after the host run, with this Evidence in place, binding run 03761bc54c64 and source 6a5906851eb0.
- **Attempts.** Attempt 1: the first bracket's container run of rows 7-9 without a passwd entry for the runner uid, discarded as an environment fault, cause #4329. Attempt 2: diagnostic probe of rows 7 and 8 in the image outside any bracket, superseded. Attempt 3, credited: the second bracket (rows 7-9) plus the host run (rows 1-6 and 10-12), 12 rows. The row 7 probes after the second bracket are diagnostics only.

Risk-bearing values. Every risk field is `no` and the gate is model, but the delivery touches tools/desk/internal/deskkit/, so I re-enumerated the literals at 6a5906851eb0. The deskkit files are unchanged since d725ec020dd6.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21 — recomputed again with shasum, outside the toolchain, as the sha256 of the sorted, NUL-joined kind:path terms (the first-parent producer's format). All three match.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21 — the only writer of a scope value (declaredscope.go:868) is Sha256Hex (audit.go:287), the lowercase hex of a sha256, which is exactly 64 hex characters.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30 — these are the same values the first-parent file uses for globs and for the directory kind.
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:568 — a declaration must resolve to exactly one canonical path and exactly one shape, which is the brief's rule that both forms of one path are refused.
- RISK-VALUE: DERIVED — planted `ghp_` + 36 base62 @ scopekey_test.go:350, and the 40-character base62 non-digest @ scopekey_test.go:299 — the first is the classic GitHub personal secret shape, and the second is a value that is not a digest but has digest-like length, so it must be refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2 — an operational budget the author chose. It bounds runtime only and gates no acceptance value.

**VERIFY: BLOCKED** 9/12 @ 6a5906851eb0 — rows 1-5 and 9-12 pass, and the closed bracket reports verdict=match. Rows 6, 7 and 8 are red, and none of them traces to the delivery. Row 6: the selector still catches the open draft #5221, which is #5081. Row 7: deskevidence's `TestLandedApprovalContext` cannot read back its fixture's origin URL under verifyrun's admitted row environment, and passes in the same image without it. Row 8: two lint problems on other briefs (#4823 class). Separately, fail-first flags row 12 as non-discriminating only because `live` matches inside `sweep-live`.
### Independent verification on desk tools v1.0.83 — 2026-11-13 (run 6d0023dfb0e4), assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e, in a detached verifier home. The delivery is PR #4628 (two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, second parent aa1e747a69b597a94b85fdf104b034a071d8461f, merge-base 62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8). Since the 2026-11-08 source 6a5906851eb0, git log over declaredscope.go, verifywake.go, scopekey_test.go, scopekey-mutations.json and audit.go in tools/desk/internal/deskkit is empty. The brief itself changed: #5221 (merge d99d4cd4f9af) rewrote Verify rows 6, 7, 9 and 12, so that row 6 pins the delivery #4628 offline, row 7 names the tests it requires, row 9 passes `--delivery` and `--base`, and rows 9 and 12 first check that the delivery is an ancestor of HEAD. Row 8 was left as authored. The only other commits on the brief land or correct Evidence. `deskpathguard rederive` over this home reports 12 rows, all from-base, 0 author-added. The verifier did not implement this brief. Admission (`deskdispatch --check-verifier`) exited 0 before any row ran. The outcome records from earlier runs stand; this run writes its own record beside them.

Rows 1-10 and 12 ran in a closed admission bracket, in the linux/arm64 verify-runner v1.0.83 image pinned by digest (Container-Image line; go1.27.3, git 2.56.0, gitleaks 8.30.1, statusgen v1.0.83 inside). The container had no network, a read-only root, no capabilities and no-new-privileges, and ran as a non-root uid with a synthetic passwd/group pair naming it. The home, its git directory, a fresh module cache, the receipt and a roster-only HOME were mounted read-only, with `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`. The bracket opened at 05:45:32Z and closed at 05:46:53Z, and `--bracket-digest` reports verdict=match. The home stayed clean through the bracket. The closed bracket's witness bytes, verbatim:

Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6394 run=6d0023dfb0e40d585002325196e55ed9add373f2e64529fe16ecb14ce99df37c source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=6d0023dfb0e40d585002325196e55ed9add373f2e64529fe16ecb14ce99df37c source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:e70b2501c8beabbce44de7c258eb3931406ff4cfc8524b28a53df0b61d19cf7e opened=2026-11-13T05:45:32Z closed=2026-11-13T05:46:53Z before=receipt after=check-verifier

Verification-Table: delivery=65a2c1247eab4b5aae35b805900d45a679209e73 base=62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8 original=0d125de06f8f2223845f8d650702bcbec3b8a9ed

Row 11 is the mutation row. Its harness writes mutants into the source tree, which the bracket mounts read-only, so it ran on the host through `statusgen verifyrun --rows 11` (05:47:03Z to 05:47:38Z) from the same clean source, under a minimal PATH (Go 1.27.4, git 2.56.1) and with no forge variable set:

Verification-Attestation: medici-finance/assay#6394 run=6d0023dfb0e40d585002325196e55ed9add373f2e64529fe16ecb14ce99df37c source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

- **Row 8 is red only on other briefs.** In the bracket, `statusgen --root . --lint` exited 1. As a supplemental diagnostic (not a table row, no credit), I ran the same command once on the host from the home after the run (05:49Z). It exited 1 with `LINT: FAIL 3 problem(s)`. All three are protected-table acceptance transitions on other briefs, desk-tools/37, desktools-v2/65 and forge-neutral/54, which report "could-not-check human authority: --acceptance-forge is required". None names this brief. This is the medici-finance/assay#4823 class, as in the earlier runs. This brief draws NOTICEs only, and none of them is a PROBLEM.
- **Rows 6, 7, 9 and 12 pass as rewritten by #5221.** Row 6 printed control-ok, then `#4628 untouched`. It read no forge. Row 7's output hash is the hash of empty output, because the row writes all test output to a temporary file and prints only on a missing `--- PASS` line or on a `--- FAIL` line. It found every one of its 19 named tests passing. Row 9 met its `summary: 4 corroborated, 0 disproved` assertion. Row 12 planted the probe, saw the disclosure sweep fail on it, and saw the clean tree pass.
- **Environment.** No row failed on git configuration (medici-finance/assay#6389 did not bite), and no row in this table runs the deskdecision tests (medici-finance/assay#6279). No fail-first run was made, because every risk field is no and no row carries a risk tag.
- **Admission.** `deskdispatch --check-verifier` exited 0 before the bracket, and again after this Evidence was in place, binding run 6d0023dfb0e4 and source f9c836b11e51.
- **Attempts.** Attempt 1, credited (started 05:45:17Z, finished 05:47:38Z): the bracket (rows 1-10 and 12) plus the host run (row 11), 12 rows. The row 8 lint run after it is a diagnostic only.

Risk-bearing values. Every risk field is `no` and the gate is model, but the delivery touches tools/desk/internal/deskkit/, so I re-enumerated the literals at f9c836b11e51. The deskkit delivery files are unchanged since 6a5906851eb0.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21 — recomputed again with shasum, outside the toolchain, as the sha256 of the sorted, NUL-joined kind:path terms (the first-parent producer's format). All three match.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21 — the only writer of a scope value (declaredscope.go:868) is Sha256Hex (audit.go:287), the lowercase hex of a sha256, which is exactly 64 hex characters.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30 — these are the same values the first-parent file uses for globs and for the directory kind.
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:568 — a declaration must resolve to exactly one canonical path and exactly one shape, which is the brief's rule that both forms of one path are refused.
- RISK-VALUE: DERIVED — planted `ghp_` + 36 base62 @ scopekey_test.go:350, and the 40-character base62 non-digest @ scopekey_test.go:299 — the first is the classic GitHub personal secret shape, and the second is a value that is not a digest but has digest-like length, so it must be refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2 — an operational budget the author chose. It bounds runtime only and gates no acceptance value.

**VERIFY: BLOCKED** 11/12 @ f9c836b11e51 — rows 1-7 and 9-12 pass, and the closed bracket reports verdict=match. Row 8 is red only on three protected-table acceptance-transition problems on other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54), the medici-finance/assay#4823 class. No row traces a failure to the delivery.

### Independent verification on desk tools v1.0.88 — 2026-11-19 (run ae84af76a088), assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main e021ccecc762bf0153db6fecbb14de731ae66cd4, in a detached verifier home. The delivery is still PR #4628 (two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, second parent aa1e747a69b597a94b85fdf104b034a071d8461f, merge-base 62a8a9915e3cdb452ed3e96eb6175f2a0666e8f8). Since the last landed source f9c836b11e51, only two commits change the delivery's paths: da221b9cb5 (IsFailedOrBlocked in verifywake.go reads the outcome through the shared outcome parser; scope-key parsing and rendering untouched, the single-shape check moves from line 568 to line 565) and 7b2d7eac79 (a contended result in audit.go). Between 62a6169dc364 and this source, git diff shows no change under tools/desk or statusgen and no change to this brief. The Verify table is unchanged. The verifier did not implement this brief. Admission (`deskdispatch --check-verifier`) exited 0 before any row ran, binding run ae84af76a088 and source e021ccecc762.

Rows 1-10 and 12 ran in a closed admission bracket, in the linux/arm64 verify-runner v1.0.88 image pinned by digest (Container-Image line; go1.27.4, git 2.56.1, gitleaks 8.30.1, statusgen v1.0.88 inside). The container had no network (loopback only), a read-only root, no capabilities and no-new-privileges, and ran as a non-root uid with a synthetic passwd/group pair naming it. The home, its git directory, a fresh module cache, the receipt and the open step's roster copy were mounted read-only, with `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`. The open step ran with `--roster-copy`, so each admitted row's fresh HOME had the roster (keys statusgen reads only, no credential). The bracket opened at 03:01:48Z and closed at 03:04:39Z, and `--bracket-digest` reports verdict=match. The home stayed clean through the bracket. The closed bracket's witness bytes, verbatim:

Tree-Digest: sha256:358c3b180e1c1cb0a64d0eac9b87f58c5fee77ee194b42d6b301379eedaebf8d
Container-Image: sha256:86978934e561b637b0cf58887d75581f87d6aa18b2c83a0708080ddec1deba95
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7127 run=ae84af76a088552dc842679ce97f11b9b93ae0e03e942caf6b14d60003dc28a5 source=e021ccecc762bf0153db6fecbb14de731ae66cd4 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ae84af76a088552dc842679ce97f11b9b93ae0e03e942caf6b14d60003dc28a5 source=e021ccecc762bf0153db6fecbb14de731ae66cd4 tree=sha256:358c3b180e1c1cb0a64d0eac9b87f58c5fee77ee194b42d6b301379eedaebf8d witness=sha256:50311e3fccab787e73653b12668c96bf68f6e2adb933b3d2bf0500fdd1c53896 opened=2026-11-19T03:01:48Z closed=2026-11-19T03:04:39Z before=receipt after=check-verifier

Row 11 is the mutation row. Its harness writes mutants into the source tree, which the bracket mounts read-only, so it ran on the host through `statusgen verifyrun --rows 11` (03:07:17Z to 03:08:12Z) from the same clean source, after the bracket closed, with no forge variable set:

Verification-Attestation: medici-finance/assay#7127 run=ae84af76a088552dc842679ce97f11b9b93ae0e03e942caf6b14d60003dc28a5 source=e021ccecc762bf0153db6fecbb14de731ae66cd4 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

- **Row 8 ran the lint this time, and it is red on other briefs.** With the roster in the row's HOME, `statusgen --lint` evaluated the tree and exited 1, where the v1.0.87 pass exited 5 on a refused configuration. As supplemental diagnostics (no credit), I ran the same command once on the host from the home (03:04:49Z) and once in the same pinned image with the roster copy installed as the container HOME's roster (no admission). Both exited 1 with `LINT: FAIL 3 problem(s)`. All three are protected-table acceptance transitions on other briefs, desk-tools/37, desktools-v2/65 and forge-neutral/54, which report "could-not-check human authority: --acceptance-forge is required". None names this brief, which draws NOTICEs only. This is the medici-finance/assay#4823 class (still open), as in the earlier runs.
- **Output hashes.** Rows 1-4, 6, 7, 9, 10, 11 and 12 have the same output hashes as the 2026-11-13 run. Row 7's hash is the hash of empty output, as before. Row 5 passes, and its hash differs only because its output includes go test's package summary line, which carries a run time. A supplemental, unadmitted rerun of row 5 in the same pinned image printed the same four lines with `0.014s` and hashed to the 2026-11-13 value e25a323e56f5. The same four lines with `0.016s` hash to this run's 0c58efeb6d93. Row 8's hash differs because the row now runs the lint.
- **Environment.** The image was resolved once from the registry by tag (a read-only registry read, outside the bracket), then pulled and pinned by its linux/arm64 digest. The open step's module download is the only other network use, and it is outside the bracket. No fail-first run was made, because every risk field is no and no row carries a risk tag.
- **Admission.** `deskdispatch --check-verifier` exited 0 before the bracket, and the close step re-ran it and re-admitted the run.
- **Attempts.** One attempt (started 03:01:32Z, finished 03:08:12Z): the bracket (rows 1-10 and 12) plus the host run (row 11), 12 rows. The attempt is uncredited until the Evidence lands: before landing, `statusgen verifyrun --bracket-digest --credit --source e021ccecc762bf0153db6fecbb14de731ae66cd4` printed for this bracket `bracket=L597: credit=not-credited: provenance: L580 differs from HEAD; an uncommitted line has no author`, with verdict=match on the witness digest. The lint runs after the bracket are diagnostics only.

Risk-bearing values. Every risk field is `no` and the gate is model, but the delivery touches tools/desk/internal/deskkit/, so I re-enumerated the literals at e021ccecc762. Each one sits at the same line as on 62a6169dc364.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21 — recomputed again with shasum, outside the toolchain, as the sha256 of the sorted, NUL-joined kind:path terms the producer builds (declaredscope.go:834,857,867): blob:tools/pkg/one.go, blob:tools/pkg/sub/two.go, tree:tools/pkg for the directory; blob:tools/a.go for the file; :tools/planned.go for the absent literal. All three match.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21 — the only writer of a scope value (declaredscope.go:868) is Sha256Hex (audit.go:297), the lowercase hex of a sha256, which is exactly 64 hex characters.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30 — these are the same values the first-parent file uses for globs and for the directory kind.
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:565 — a declaration must resolve to exactly one canonical path and exactly one shape, which is the brief's rule that both forms of one path are refused.
- RISK-VALUE: DERIVED — planted `ghp_` + 36 base62 @ scopekey_test.go:350, and the 40-character base62 non-digest @ scopekey_test.go:299 — the first is the classic GitHub personal secret shape, and the second is a value that is not a digest but has digest-like length, so it must be refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2 — an operational budget the author chose. It bounds runtime only and gates no acceptance value.

**VERIFY: BLOCKED** 11/12 @ e021ccecc762 — rows 1-7 and 9-12 pass, and the closed bracket reports verdict=match. Row 8 ran the lint inside the bracket with a roster and exited 1, red only on three protected-table acceptance-transition problems on other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54), the medici-finance/assay#4823 class. No row traces a failure to the delivery.

### Independent verification on desk tools v1.0.90 — 2026-11-21 (run 3e61c351e3ce), assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main f8a8dad43f8d7c3ce50c9ec196126d0a89bcda98, in a detached verifier home. The delivery is still PR #4628 (two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, second parent aa1e747a69b597a94b85fdf104b034a071d8461f). Between the last verified source e021ccecc762 and this source, only one commit changes the delivery's paths: 9cfb77d0d3 rewrites declaredscope.go so the lexical reading of Verify rows and Context declarations comes from statusgen/briefdoc (maxScopePaths now aliases briefdoc.MaxScopePaths). The scope-key forms, the digest check and the shape construction are still in declaredscope.go. This brief changes only by the two earlier Evidence commits (def101e152, a24d0f9684), and `deskpathguard rederive` reports 12 rows, 0 author-added, base f8a8dad43f8d. The verifier did not implement this brief. Admission (`deskdispatch --check-verifier`) exited 0 before any row ran, binding run 3e61c351e3ce and source f8a8dad43f8d.

Rows 1-10 and 12 ran in a closed admission bracket, in the linux/arm64 verify-runner v1.0.90 image pinned by digest (Container-Image line; the release's verify-runner-image.txt asset, checked against its checksums.txt; go1.27.4, git 2.56.1, gitleaks 8.30.1, statusgen v1.0.90 inside). The container had no network, a read-only root, no capabilities and no-new-privileges, and ran as non-root uid 501 with a synthetic passwd/group pair naming it. The home, its git directory, the module cache, the receipt and the open step's roster copy were mounted read-only, with `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`. The open step ran with `--module-cache` and `--roster-copy`. The bracket opened at 19:27:17Z and closed at 19:31:04Z, and `--bracket-digest` reports verdict=match. The home stayed clean through the bracket. The closed bracket's witness bytes, verbatim:

Tree-Digest: sha256:f7547b5f941d9e923b299c8059e1e6ca9c72cb052fb28dbced711e3319afaee7
Container-Image: sha256:b7808f66f88a5655908527cf33563151cbb2e4a60c0574d9ef054e57585f24e7
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7387 run=3e61c351e3ceb04c683299c1af013f157ba746163495309dc2a7c38a558038a1 source=f8a8dad43f8d7c3ce50c9ec196126d0a89bcda98 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=3e61c351e3ceb04c683299c1af013f157ba746163495309dc2a7c38a558038a1 source=f8a8dad43f8d7c3ce50c9ec196126d0a89bcda98 tree=sha256:f7547b5f941d9e923b299c8059e1e6ca9c72cb052fb28dbced711e3319afaee7 witness=sha256:7dc4444a02c13d0760d8093081f24d60b57dd5d36b5afe25b8bcdeb746992ed3 opened=2026-11-21T19:27:17Z closed=2026-11-21T19:31:04Z before=receipt after=check-verifier

After the bracket closed, the host ran `statusgen verifyrun --rows 8,11 --rule51` (19:31:49Z to 19:33:38Z) from the same clean source, with no forge variable set. Row 8 went through the rule-51 lane this time. Row 11 is the mutation row: its harness writes mutants into the source tree, which the bracket mounts read-only, so it runs on the host:

Verification-Attestation: medici-finance/assay#7387 run=3e61c351e3ceb04c683299c1af013f157ba746163495309dc2a7c38a558038a1 source=f8a8dad43f8d7c3ce50c9ec196126d0a89bcda98 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

- **Row 8 could not run through the rule-51 lane on this host.** The host run classified row 8 could-not-run (no exit, sandbox=unshare): check:ci rows need `unshare --net`, which a darwin host lacks. The lane never fired, and no rule-51 stamp was written. Row 8 is not credited, and stays blocked on medici-finance/assay#4823. The last witness for row 8 is this host row. Inside the bracket, the earlier witness recorded row 8 as fail exit=1.
- **Supplemental lint diagnostic (no credit).** I ran `statusgen --root . --lint` once on the host from the home at 19:33:47Z. It exited 1 with `LINT: FAIL 3 problem(s)` (output sha256:a8acb367f635). All three problems are protected-table acceptance transitions on other briefs, desk-tools/37, desktools-v2/65 and forge-neutral/54, each reporting "could-not-check human authority: --acceptance-forge is required". None names this brief. This is the same class as the 2026-11-19 runs.
- **Output hashes.** Rows 1-4, 6, 7, 9, 10, 11 and 12 have the same output hashes as the 2026-11-19 run. Row 7's hash is the hash of empty output, as before. Row 5 passes. Its hash (cfd916c375a6) differs from 2026-11-19 (0c58efeb6d93), and its output includes go test's package summary line, which carries a run time; I did not rerun it to reproduce that this time. In the bracket, row 8's hash (723b036abed3) differs from 2026-11-19 (e81d7d9517ae); the lint evaluates the whole tree, which has 498 more commits.
- **Environment.** The image was resolved from the v1.0.90 release asset verify-runner-image.txt and checked against checksums.txt. It was pulled outside the bracket and pinned by its linux/arm64 digest. The open step's module download is the only other network use, and it is outside the bracket. No fail-first run was made, because every risk field is no and no row carries a risk tag.
- **Admission.** `deskdispatch --check-verifier` exited 0 before the bracket, and the close step re-ran it and re-admitted the run. After this entry was written, at 19:39:48Z, `deskdispatch --check-verifier --root <home> --brief docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md` exited 0 again. Its Binding line names Run 3e61c351e3ceb04c683299c1af013f157ba746163495309dc2a7c38a558038a1, Source f8a8dad43f8d7c3ce50c9ec196126d0a89bcda98, Model claude-opus-5-5 and Tier strong.
- **Attempts.** One attempt (started 19:26:44Z, finished 19:33:38Z): the bracket (rows 1-10 and 12) plus the host run (rows 8 and 11), 12 rows. The attempt is uncredited until the Evidence lands. Before landing, `statusgen verifyrun --bracket-digest --credit --source f8a8dad43f8d7c3ce50c9ec196126d0a89bcda98` printed this for the bracket: `bracket=L646: credit=not-credited: provenance: L629 differs from HEAD; an uncommitted line has no author`. The witness digest showed verdict=match. The lint run after the host run is a diagnostic only.

Risk-bearing values. Every risk field is `no` and the gate is model, but declaredscope.go changed since the last verified source, so I re-enumerated the literals at f8a8dad43f8d.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21. Recomputed again with shasum, outside the toolchain. Each is the sha256 of the sorted, NUL-joined kind:path terms the producer builds (declaredscope.go:316,339,349-350). The terms are: blob:tools/pkg/one.go, blob:tools/pkg/sub/two.go and tree:tools/pkg for the directory; blob:tools/a.go for the file; :tools/planned.go for the absent literal. All three match.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21. The scope-value writer (declaredscope.go:350) and DirInputDigest (declaredscope.go:235) both return Sha256Hex (audit.go:297). That is the lowercase hex of a sha256, exactly 64 hex characters.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30. These match the values that briefdoc's declared reader uses for globs (statusgen/briefdoc/declared.go:484) and that the producer switches on for directories (declaredscope.go:322).
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:565. A declaration must resolve to exactly one canonical path and exactly one shape. That is the brief's rule that both forms of one path are refused.
- RISK-VALUE: DERIVED — planted `ghp_` + 36 base62 @ scopekey_test.go:350, and the 40-character base62 non-digest @ scopekey_test.go:299. The first is the classic GitHub personal secret shape. The second is not a digest but has digest-like length, so it must be refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2. This is an operational budget the author chose. It bounds runtime only and gates no acceptance value.

**VERIFY: BLOCKED** 11/12 @ f8a8dad43f8d — rows 1-7 and 9-12 pass, and the closed bracket reports verdict=match. Row 8 went through the rule-51 lane on the host and was could-not-run: the host is darwin, and check:ci rows need `unshare --net`. No rule-51 stamp exists, so row 8 stays blocked on medici-finance/assay#4823. No row traces a failure to the delivery.


### Independent verification on desk tools v1.0.92 — 2026-11-24 (run d890e99c6765), assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main 4c4ac6e5d650ff91ea809e92c4df602e5565ea75, in a detached verifier home. The delivery is still PR #4628 (two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, second parent aa1e747a69b597a94b85fdf104b034a071d8461f). Between the last verified source f8a8dad43f8d and this source, the net diff over the delivery's paths touches two files. verifywake.go takes the row-result vocabulary and its IsFailedOrBlocked test from the shared evaluation package (ee047b5e5f), and its repo-source case resolves the checkout through CheckoutForRepo (b36ccf1830). declared-input-scope.md gains a section on authoring-time lint of file declarations (03fd36c89e). The scope-key helpers, the both-forms refusal, the digest-format check and the producer's key emission are unchanged. This brief changes only by the earlier Evidence commit 34ffe5b72b. The Verify table is unchanged. The verifier did not implement this brief. Admission (`deskdispatch --check-verifier`) exited 0 before any row ran, binding run d890e99c6765 and source 4c4ac6e5d650.

Rows 1-10 and 12 ran in a closed admission bracket, in the linux/arm64 verify-runner v1.0.92 image pinned by digest (Container-Image line). The container had no network, a read-only root, no capabilities and no-new-privileges, and ran as non-root uid 501 with a synthetic passwd/group pair naming it. The home, its git directory, the module cache, the receipt and the open step's roster copy were mounted read-only, with `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`. The open step ran with `--module-cache` and `--roster-copy`. The bracket opened at 18:02:29Z and closed at 18:07:58Z, and `--bracket-digest` reports verdict=match. The home stayed clean through the bracket. The closed bracket's witness bytes, verbatim:

Tree-Digest: sha256:6153fc9ee484c2e05f59ebb03f39c3831eaaacf83dac67d356a7b679c5472efd
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7581 run=d890e99c6765ed60f776fa0766dea1a8d5fddea00be4db7cb7d9840aebe18fa8 source=4c4ac6e5d650ff91ea809e92c4df602e5565ea75 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d890e99c6765ed60f776fa0766dea1a8d5fddea00be4db7cb7d9840aebe18fa8 source=4c4ac6e5d650ff91ea809e92c4df602e5565ea75 tree=sha256:6153fc9ee484c2e05f59ebb03f39c3831eaaacf83dac67d356a7b679c5472efd witness=sha256:67cbf5c4d2496d389791e695cae15469d0017f8f43503413ad2cda895765217d opened=2026-11-24T18:02:29Z closed=2026-11-24T18:07:58Z before=receipt after=check-verifier

After the bracket closed, the host ran `statusgen verifyrun --rows 11` (18:13:31Z to 18:18:05Z) from the same clean source, with the Git environment sanitized and no forge variable set. Row 11 is the mutation row: its harness writes mutants into the source tree, which the bracket mounts read-only, so it runs on the host. The harness restored the tree; the home showed no change besides this Evidence section afterwards.

Verification-Attestation: medici-finance/assay#7581 run=d890e99c6765ed60f776fa0766dea1a8d5fddea00be4db7cb7d9840aebe18fa8 source=4c4ac6e5d650ff91ea809e92c4df602e5565ea75 brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

- **Row 8 fails in the bracket only on other briefs.** Inside the bracket, row 8 (`statusgen --root . --lint`, check:ci) recorded fail exit=1. Row 8 was not re-run through the rule-51 lane: this host is darwin, which lacks `unshare --net`, and the 2026-11-21 attempt showed that lane classes it could-not-run here. Row 8 is not credited, and stays blocked on medici-finance/assay#4823.
- **Supplemental lint diagnostic (no credit).** I ran `statusgen --root . --lint` once on the host from the home at 18:08:12Z, after the bracket closed and before this entry was written. It exited 1 with `LINT: FAIL 3 problem(s)` (output sha256:4e64f2e5e47e). All three problems are protected-table acceptance transitions on other briefs, desk-tools/37, desktools-v2/65 and forge-neutral/54, each reporting "could-not-check human authority: --acceptance-forge is required". None names this brief. The notices that name this brief are advisory: the security-path cross-read for declaredscope.go, and the vacuous-run and literal-pipe notices on row 7. This is the same class as the 2026-11-19 and 2026-11-21 runs.
- **Output hashes.** Rows 1, 3, 4, 6, 7, 9, 10, 11 and 12 have the same output hashes as the 2026-11-21 run. Row 7's hash is the hash of empty output, as before. Row 2 passes; its hash (2a8a4fefb126) differs from 2026-11-21 (ea0eb234ce75) because its grep also matches the two subtest PASS lines, and each carries a run time. Three host re-runs of row 2 (no credit) printed three different time sets and three different hashes. Row 5 passes; its hash (672b0362a54d) differs from 2026-11-21 (cfd916c375a6), and its output includes go test's package summary line, which carries a run time. Row 8's hash (4acd17ec39c7) differs from 2026-11-21 (723b036abed3); the lint evaluates the whole tree, which has 435 more commits.
- **Environment.** The verify-runner v1.0.92 linux/arm64 image was pulled outside the bracket and pinned by its digest. The open step's module download is the only other network use, and it is outside the bracket. No fail-first run was made, because every risk field is no and no row carries a risk tag.
- **Admission.** `deskdispatch --check-verifier` exited 0 before the bracket, and the close step re-ran it and re-admitted the run. After this entry was written, at 18:19:59Z, `deskdispatch --check-verifier` on the verifier home and this brief exited 0 again. Its Binding line names Run d890e99c6765ed60f776fa0766dea1a8d5fddea00be4db7cb7d9840aebe18fa8, Source 4c4ac6e5d650ff91ea809e92c4df602e5565ea75, Model claude-opus-5-5 and Tier strong.
- **Attempts.** One attempt (started 18:01:57Z, finished 18:18:05Z): the bracket (rows 1-10 and 12) plus the host run (row 11), 12 rows. The row-2 re-runs and the lint run are diagnostics only.

Risk-bearing values. Every risk field is `no` and the gate is model. declaredscope.go, scopekey_test.go and scopekey-mutations.json are unchanged since f8a8dad43f8d; verifywake.go changed, so I re-enumerated the literals at 4c4ac6e5d650.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21. Recomputed again with shasum, outside the toolchain. Each is the sha256 of the sorted, NUL-joined kind:path terms the producer builds (declaredscope.go:316,339,349-350). The terms are: blob:tools/pkg/one.go, blob:tools/pkg/sub/two.go and tree:tools/pkg for the directory; blob:tools/a.go for the file; :tools/planned.go for the absent literal. All three match.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21. The scope-value writer (declaredscope.go:350) and DirInputDigest (declaredscope.go:235) both return Sha256Hex (audit.go:297). That is the lowercase hex of a sha256, exactly 64 hex characters.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30. These match the values that briefdoc's declared reader uses for globs and that the producer switches on for directories (declaredscope.go:322).
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:561 (line 565 at f8a8dad43f8d; the check is unchanged). A declaration must resolve to exactly one canonical path and exactly one shape. That is the brief's rule that both forms of one path are refused.
- RISK-VALUE: DERIVED — planted `ghp_` + 36 base62 @ scopekey_test.go:350, and the 40-character base62 non-digest @ scopekey_test.go:299. The first is the classic GitHub personal secret shape. The second is not a digest but has digest-like length, so it must be refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2. This is an operational budget the author chose. It bounds runtime only and gates no acceptance value.

**VERIFY: BLOCKED** 11/12 @ 4c4ac6e5d650 — rows 1-7 and 9-12 pass, and the closed bracket reports verdict=match. Row 8 fails in the bracket only on three protected-table acceptance transitions on other briefs, and the darwin host cannot run its rule-51 lane, so row 8 stays blocked on medici-finance/assay#4823. No row traces a failure to the delivery.


### Independent verification on desk tools v1.0.97 — 2026-12-04 (run 2f800cdc1c68), assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main f76229fe6e1c59cbef47548fcbde6c13be02440e, in a detached verifier home. The delivery is still PR #4628 (two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, second parent aa1e747a69b597a94b85fdf104b034a071d8461f). Between the last verified source 4c4ac6e5d650 and this source, only two commits touch the delivery's paths. One is the previous Evidence commit. The other is a briefdoc change that adds a NEW marker: it edits the declared-input-scope doc and adds two lines to declaredscope_test.go. declaredscope.go, verifywake.go, scopekey_test.go and scopekey-mutations.json are unchanged.

The host ran row 11 first, with `statusgen verifyrun --rows 11` (11:39:49Z to 11:40:49Z), from the clean source. The Git environment was sanitized, HOME and the build cache pointed outside the home, the module proxy was off, and no forge variable was set. Row 11 is the mutation row. Its harness writes mutants into the source tree, which the bracket mounts read-only, so it runs on the host. The harness restored the tree, and the home showed no change besides this Evidence.

Verification-Attestation: medici-finance/assay#8384 run=2f800cdc1c68f90b801fa325780100426ed416024bfca20075a0c6bdc19a7f92 source=f76229fe6e1c59cbef47548fcbde6c13be02440e brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

Rows 1-10 and 12 then ran in a closed admission bracket, using `--rows 1,2,3,4,5,6,7,8,9,10,12`. They ran in the linux/arm64 verify-runner v1.0.97 image, pinned by digest (Container-Image line) and run natively. The container had no network, a read-only root, no capabilities and no-new-privileges. It ran as non-root uid 501, with a synthetic passwd/group pair naming it. The home, its git directory, the module cache, the receipt and the open step's roster copy were mounted read-only. /tmp was a private tmpfs, holding HOME and the Go build cache. The bracket opened at 11:41:17Z and closed at 11:44:13Z. The close step re-ran the verifier admission check and appended the Admission-Bracket line below. `statusgen verifyrun --bracket-digest` on the closed witness reports verdict=match.

Tree-Digest: sha256:bfb0a3a2b779011a7997d4b501795d6c686d1f5c59108a1c560cf72c1f9af15d
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8384 run=2f800cdc1c68f90b801fa325780100426ed416024bfca20075a0c6bdc19a7f92 source=f76229fe6e1c59cbef47548fcbde6c13be02440e brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=2f800cdc1c68f90b801fa325780100426ed416024bfca20075a0c6bdc19a7f92 source=f76229fe6e1c59cbef47548fcbde6c13be02440e tree=sha256:bfb0a3a2b779011a7997d4b501795d6c686d1f5c59108a1c560cf72c1f9af15d witness=sha256:63b321a236dd3b4f780e8334d717876ab0fc9f107a1386b0049d92f74d28d59f opened=2026-12-04T11:41:17Z closed=2026-12-04T11:44:13Z before=receipt after=check-verifier

- **Row 8 fails in the bracket only for reasons outside the delivery.** Inside the bracket, row 8 (`statusgen --root . --lint`, check:ci) recorded fail exit=1. Row 8 was not re-run through the rule-51 lane: this host is darwin, which lacks `unshare --net`, so that lane is could-not-run here. Row 8 gets no credit and stays blocked on medici-finance/assay#4823.
- **Supplemental lint diagnostic (no credit).** After the bracket closed, I ran `statusgen --root . --lint` once on the host from the home, with a scratch HOME holding only the open step's roster copy. It exited 1 with `LINT: FAIL 7 problem(s)` (output sha256:29d388a09b52). Six problems are protected-table acceptance transitions on other briefs: agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. Each reports `could-not-check human authority: --acceptance-forge is required`, which is the medici-finance/assay#4823 class. The seventh is this brief's unlanded row-11 witness above. It reports that the App runner has no on-behalf-of principal, a stamp the landing step adds. None names the delivery's code.
- **Output hashes.** Rows 1, 6, 7, 9, 11 and 12 have the same output hashes as in the discarded first attempt below. Row 7's hash is the hash of empty output, as before. Row 11's hash (0f8741a6cd7b) is the same in all three host runs. Rows 2, 3, 4, 5 and 10 print Go test run times, so their hashes differ from run to run. All of them pass.
- **Environment.** The verify-runner v1.0.97 linux/arm64 image was already present locally and is pinned by its digest. The open step's module download is the only other network use, and it is outside the bracket. No VM was used. No fail-first run was made, because every risk field is no and no row carries a risk tag.
- **Admission.** `deskdispatch --check-verifier` exited 0 before any row, and the close step re-ran it and re-admitted the run. After this entry was written, at 11:48:27Z, `deskdispatch --check-verifier` on the verifier home and this brief exited 0 again. Its Binding line names Run 2f800cdc1c68f90b801fa325780100426ed416024bfca20075a0c6bdc19a7f92 and Source f76229fe6e1c59cbef47548fcbde6c13be02440e.
- **Attempts.** There were three attempts, and only the last one is recorded above. Attempt 1 (11:26:48Z to 11:33:52Z) ran host row 11 and then all twelve rows in the bracket. In the bracket, row 11 failed, because its mutants cannot be written into the read-only mount. I discarded that bracket unclosed and removed its host witness. Attempt 2 (11:34:55Z to 11:38:56Z) ran host row 11 and the bracket with `--rows`. A writable bind mount at /tmp in the container did not work, so most Go rows failed with empty output. A by-hand check with /tmp on tmpfs showed the toolchain working. I discarded that attempt unclosed and removed its host witness. Attempt 3 (11:39:49Z to 11:44:13Z) ran 12 rows and is the one recorded above. It is uncredited until the Evidence lands: before landing, `--bracket-digest --credit` reported credit=could-not-check, because the witness file is outside a git work tree.

Risk-bearing values. Every risk field is `no` and the gate is model. declaredscope.go, verifywake.go, scopekey_test.go and scopekey-mutations.json are unchanged since 4c4ac6e5d650, and I re-checked each literal at f76229fe6e1c.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21. Recomputed again with shasum, outside the toolchain. Each is the sha256 of the sorted, NUL-joined kind:path terms the producer builds (declaredscope.go:316,339,349-350). The terms are: blob:tools/pkg/one.go, blob:tools/pkg/sub/two.go and tree:tools/pkg; blob:tools/a.go; and the absent term :tools/planned.go.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21. The scope-value writer (declaredscope.go:350) and DirInputDigest both return Sha256Hex. That is the lowercase hex of a sha256, exactly 64 hex characters.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30. These match the values that briefdoc's declared reader uses for globs and that the producer switches on for directories (declaredscope.go:322).
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:561. A declaration must resolve to exactly one canonical path and exactly one shape. That is the brief's rule that both forms of one path are refused.
- RISK-VALUE: DERIVED — planted `ghp_` + 36 base62 @ scopekey_test.go:350, and the 40-character base62 non-digest @ scopekey_test.go:299. The first is the classic GitHub personal secret shape. The second is not a digest but has digest-like length, so it must be refused.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2. This is an operational budget the author chose. It bounds runtime only and gates no acceptance value.

**VERIFY: BLOCKED** 11/12 @ f76229fe6e1c — rows 1-7 and 9-12 pass, and the closed bracket reports verdict=match. Row 8 fails in the bracket only on other briefs' protected-table acceptance transitions and on this brief's own pre-landing stamp. The darwin host cannot run its rule-51 lane, so row 8 stays blocked on medici-finance/assay#4823. No row traces a failure to the delivery.

### Independent verification on desk tools v1.0.104 — 2026-12-18 (run 98abbd555443), assay-verifier-app[bot] (claude-opus-5-5, strong)

Verified source: main 6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe, in a detached verifier home. The delivery is still medici-finance/assay#4628 (two-parent merge 65a2c1247eab4b5aae35b805900d45a679209e73, first parent 2e355f68913f0f253f1e206089ac394131106287, second parent aa1e747a69b597a94b85fdf104b034a071d8461f). Between the last verified source f76229fe6e1c and this source, one commit touches the delivery's paths: 4e1ee97b60 (fix(verifyloop): read held state from the Evidence verdict through one reader), which edits verifywake.go. declaredscope.go, scopekey_test.go and scopekey-mutations.json are unchanged. This run re-checks the delivery against that change.

The host ran row 11 first, with `statusgen verifyrun --rows 11` (19:30:08Z to 19:31:33Z), from the clean source. The Git environment was sanitized, HOME and the build cache pointed outside the home, and no forge variable was set. Row 11 is the mutation row. Its harness writes mutants into the source tree, which the bracket mounts read-only, so it runs on the host. It passed, and its output hash (0f8741a6cd7b) is the same as in every earlier host run.

Verification-Attestation: medici-finance/assay#9241 run=98abbd5554437ab39526243f6417ca279ada4f5eb1701ea0020b31f362a65a10 source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong

Rows 1-10 and 12 then ran in a closed admission bracket, using `--rows 1,2,3,4,5,6,7,8,9,10,12` (container 19:52:04Z to 20:01:25Z). They ran in the linux/arm64 verify-runner image, pinned by digest (Container-Image line), with `--pull never`. The container had no network, a read-only root, no capabilities and no-new-privileges. It ran as non-root uid 501, with /tmp on an exec tmpfs as HOME and the Go build cache. The home, the open step's module cache, its git-history copy and its roster copy were mounted read-only. The module proxy was off and the toolchain was local. The bracket opened at 19:32:10Z and closed at 20:03:10Z.

Tree-Digest: sha256:a28b3989ce530991be04136cb0fa584da7eea35b49c67d11061f8a83421f34c7
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9241 run=98abbd5554437ab39526243f6417ca279ada4f5eb1701ea0020b31f362a65a10 source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe brief=docs/streams/desk-supervision/brief-36-directory-scope-keys-carry-a-trailing-slash.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=98abbd5554437ab39526243f6417ca279ada4f5eb1701ea0020b31f362a65a10 source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe tree=sha256:a28b3989ce530991be04136cb0fa584da7eea35b49c67d11061f8a83421f34c7 witness=sha256:7ac379cfe9af3e172fa940f61d23e408d55dae44a01a30690ee615527e594891 opened=2026-12-18T19:32:10Z closed=2026-12-18T20:03:10Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

- **Row 8 is fail, and the witness grade binds.** Inside the bracket, row 8 (`statusgen --root . --lint`, check:ci) recorded fail exit=1, "exit 1, expected 0". Under the §37 grading rule (medici-finance/assay#9230) that stays fail. The suspected cause is outside the delivery: the repo-wide lint is red on other briefs, as the diagnostic below shows. Row 8 was not re-run through the rule-51 lane, because this host is darwin and lacks `unshare --net`, so that lane is could-not-run here. Row 8 gets no credit.
- **Supplemental lint diagnostic (no credit).** After the bracket closed, I ran `statusgen --root . --lint` once on the host from the home, with a scratch HOME holding only the open step's roster copy. It exited 1 with `LINT: FAIL 6 problem(s)` (output sha256:fe26e3149971). All six are protected-table acceptance transitions on other briefs: agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. Each reports `could-not-check human authority: --acceptance-forge is required`, which is the medici-finance/assay#4823 class. None names this brief or the delivery's code. The seventh problem from the 2026-12-04 run (this brief's unlanded row-11 witness without an on-behalf-of stamp) is gone, because the host row-11 witness above now carries that stamp.
- **Verify-row amendment request (row 8).** Row 8's check is the repo-wide lint, so other briefs' unlanded acceptance transitions turn it red while the delivery is intact. This is a suspected check-definition problem: the row cannot discriminate this delivery inside a bracket that has no forge. I am reporting it as an amendment request for the driver, not regrading it. The two options are a lint scoped to this brief, or running the row through a lane that can pass `--acceptance-forge`. It stays tracked at medici-finance/assay#4823.
- **The change to verifywake.go.** Commit 4e1ee97b60 moved the single-shape check from verifywake.go:561 to verifywake.go:611. Its value is unchanged (`len(scope.Shapes) != 1`). Rows 2 and 4 test the wake reader's scope case, and row 7 runs the wake fixtures. All three pass at this source.
- **Output hashes.** Rows 1, 2, 3, 4, 6, 7, 9, 10 and 12 have the same output hashes as in the 2026-12-04 bracket. Row 7's hash is the hash of empty output, as before. Row 11's hash (0f8741a6cd7b) is the same in every host run. Row 5's hash differs (0b862b703a21, was ef92e9b6f869), and it passes. Row 8's hash differs (98df72bc24ed, was d0282dd94d4f). The witness keeps only the hash; the host diagnostic below lists the problems.
- **Environment.** The pinned verify-runner image was already present locally. The open step's module download, outside the bracket, is the only network use. No VM was used. No fail-first run was made, because every risk field is no and no row carries a risk tag.
- **Bracket digest.** `statusgen verifyrun --bracket-digest` on the closed witness reported `verdict=match` (witness sha256:7ac379cfe9af, recorded sha256:7ac379cfe9af). Before landing, `--credit` reported credit=could-not-check, because the witness file is outside a git work tree.
- **Witness audit.** After this entry was written, `statusgen verifyrun --check` on this brief exited 2 and printed `refused — protected table: refusing: verdict mismatch: the latest recorded verdict is VERIFY: FAIL, not PASS`. This brief's Verify table is protected (Verification-Table marker), and the audit's protected-table reader accepts only a run that ends in PASS, so it gives no row counts for a FAIL. The counts here are read from the witness cells: 11 pass, 1 fail (row 8), 0 could-not-run of 12.
- **Admission.** `deskdispatch --check-verifier` exited 0 before any row, and the close step re-ran it and re-admitted the run. Its Binding line names Run 98abbd5554437ab39526243f6417ca279ada4f5eb1701ea0020b31f362a65a10 and Source 6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe.
- **Attempts.** There was one attempt (19:30:08Z to 20:03:10Z). It ran 12 rows: row 11 on the host and eleven rows in the bracket. It is uncredited until the Evidence lands.

Risk-bearing values. Every risk field is `no` and the gate is model. I re-checked each literal at 6c9b2bdfe7d7.

- RISK-VALUE: DERIVED — golden digests 3baaf58d5c0c…064c / 7531a10303cc…12c0 / 4524e523bad6…8e0f @ tools/desk/internal/deskkit/scopekey_test.go:17,20,21. Recomputed again with shasum, outside the toolchain. Each is the sha256 of the sorted, NUL-joined kind:path members (`blob:tools/pkg/one.go`, `blob:tools/pkg/sub/two.go`, `tree:tools/pkg`), of `blob:tools/a.go`, and of the absent form `:tools/planned.go`.
- RISK-VALUE: DERIVED — scope digest format = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/declaredscope.go:21. The scope-value writer (declaredscope.go:350) returns Sha256Hex, the lowercase hex of a sha256, which is exactly 64 hex characters.
- RISK-VALUE: DERIVED — glob metacharacters `*?[` and directory kind `tree` @ declaredscope.go:23,30. These match the values the declared reader uses for globs and the kind the producer writes for directories (declaredscope.go:316).
- RISK-VALUE: DERIVED — single-form counts (`!= 1`) @ declaredscope.go:53 and verifywake.go:611. A declaration must resolve to exactly one canonical path and exactly one shape. That is the brief's rule that both forms of one path are refused.
- RISK-VALUE: DERIVED — planted `ghp_` + 36 base62 @ scopekey_test.go:350, and the 40-character base62 non-digest @ scopekey_test.go:299. The first is the classic GitHub personal secret shape. The second has digest-like length but is not a digest, so the digest format must reject it.
- RISK-VALUE: NAMED, NOT DERIVED — mutation and test timeouts 120s @ scopekey-mutations.json:2. This is an operational budget the author chose. It bounds runtime only and gates no acceptance value.

**VERIFY: FAIL** 11/12 @ 6c9b2bdfe7d7 — rows 1-7 and 9-12 pass, and the closed bracket reports verdict=match. Row 8 (repo-wide lint) is a witness fail. Its suspected cause is other briefs' protected-table acceptance transitions (medici-finance/assay#4823), not the delivery. A Verify-row amendment is requested for row 8. Status stays implemented.


## Review

Gate: model. All four risks are no. The change is reversible, touches source and docs only,
leaves the secret-scanner configuration untouched (row 6), and keeps landed records
byte-identical. The reviewer answers two questions. First, does any reader path treat a missing
or empty digest as unchanged? Row 4 must prove that it does not. Second, does any committed
fixture contain a legacy directory key beside a 64-hex value?
