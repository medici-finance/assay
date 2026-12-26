---
brief: assay:assay:statusgen:36
title: "Content-bound witness schema v2: the reader and the one digest owner"
why: "Coverage still binds an execution witness to commit ancestry, so a squash merge orphans a valid witness and a whole-tree scope refuses witnesses whose real inputs never changed. Thirty verified briefs are stuck this way. This brief makes a witness's identity the delivering change request (provenance) plus a digest of the content the row read (staleness), judged in one pure library, with the existing v1 rule kept unchanged and any unknown schema refused."
wave: 1
depends: []
unblocks: ["statusgen/37"]
effort: L
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
issues: [2026, 3105, 3658]
regression-of: "medici-finance/assay#2304"
schema: brief-v3
withdrawn-date: "2026-12-25"
superseded-by: []
withdrawn-reason: "In the rebuilt statusgen (medici-finance/assay#9769) a pass stays valid until its check or the delivery of its brief changes, and a nightly job is to repeat the checks, so a pass bound to the content of the files its check read is no longer needed; DR-statusgen-36 ends with this."
outcome: none
version: 4
authored: "2026-10-20 by the-desk (design brief for the witness-staleness class)"
gate-why: "It narrows a verification control. A v2 witness is released on content equality instead of commit ancestry, so a wrong digest scope or a wrong environment rule would release a stale pass. The driver signs off on the release policy in Human decision."
decision-trigger: start
decision-issue: 4394
ruling: "https://github.com/medici-finance/assay/issues/4394#issuecomment-6673302154"
design: DR-statusgen-36
sources:
  - "medici-finance/assay#2026 — witnesses refused as wrong-revision: cause 1 squash-orphaned witness commits, cause 2 the whole-tree scope when no dependency manifest exists"
  - "medici-finance/assay#3105 — the stuck verified-to-done report (twelve briefs at filing)"
  - "medici-finance/assay#3658 — 95 of 379 verify-outcome record shas unreachable from main after squash merges; options content binding, merge commits, classification"
  - "medici-finance/assay#2304 — the earlier fix: the landed-witness search and the Verify-row command parser (coverage_repo.go witnessLanded, coverage_inputs.go)"
  - "medici-finance/assay#3429 — merged 2026-10-19; the shared `files:` grammar in docs/declared-input-scope.md"
  - "docs/contracts.md — S-evidence-coverage (owner: statusgen/evaluation, EvaluateCoverage)"
  - "docs/streams/graph-execution/work-input-amendment.md — WI-2: conservative invalidation first; file non-overlap alone is insufficient"
  - "docs/streams/decisions/DR-desk-tools-45.md — additive, versioned output fields; a missing or unknown version is a gap"
  - "`statusgen --root . --auto-flip-model --dry-run` at 75cc11f14: 30 REFUSED, 0 flipped, 267 wrong-revision claims"
  - "freshness-checked 2026-10-20 @ 75cc11f1423301ea8ba0b111d48c8d5b8a303537 (origin/main)"
exec-tier: strong
exec-tier-why: "It changes what releases a verification gate. Negative controls (a changed byte, a missing digest, an unknown schema, an old reader) must each be shown to refuse at more than one site, and the v1 rule must be proven byte-for-byte unchanged."
domain: complicated
consumers:
  - "statusgen/evaluation/ (coverage_api.go, coverage.go, coverage_inputs.go, declared_api.go, coverage_repo.go; new witness.go): fixed-here"
  - "statusgen/coverage.go, statusgen/coverage_repo.go, statusgen/coverage_repomemo.go (adapter: batched per-revision listing, one dependency source for all call sites): fixed-here"
  - "statusgen/autoflip.go and statusgen/reconcilefold.go (two of the three evaluateCoverage call sites, none of which passes Dependencies today; the third, coverage.go, is routed on the line above): fixed-here"
  - "statusgen/verifyrun.go (reader side only: witnessCells and witnessTreeOf hand the cell to the library; the writer is statusgen/37): fixed-here"
  - "statusgen/main.go (the `witnessdigest --json` verb and the versioned witness field on `--coverage --json`): fixed-here"
  - "statusgen readers of the Runner cell or witness state — attribution.go, citationcorroborate.go, evidenceactor.go, principal.go, verifyflip.go, verifyissues.go, verifyclosure.go, verifyoutcomes.go, outcomessplit.go, awaiting_bucket.go, evidenceshape.go, protectedclosure.go, failfirst.go, acceptancetransition.go, lifecycle.go, load.go, verifysandbox.go, verifiedrunneragree.go: fixed-here (each gets a disposition in the reader census)"
  - "docs/contracts.md (S-evidence-coverage row and a new R-witness-schema row): fixed-here"
  - "spec/brief-v1.md, docs/brief-template.md and docs/declared-input-scope.md (the `inputs:` Context field): fixed-here"
  - "tools/desk readers and writers: follow-up statusgen/37"
files:
    - statusgen/evaluation/coverage_api.go
    - statusgen/evaluation/coverage.go
    - statusgen/evaluation/coverage_inputs.go
    - statusgen/evaluation/coverage_repo.go
    - statusgen/evaluation/declared_api.go
    - statusgen/evaluation/witness.go
    - statusgen/evaluation/witness_test.go
    - statusgen/coverage.go
    - statusgen/coverage_repo.go
    - statusgen/coverage_repomemo.go
    - statusgen/autoflip.go
    - statusgen/reconcilefold.go
    - statusgen/verifyrun.go
    - statusgen/main.go
    - statusgen/witnessv2_test.go
    - statusgen/testdata/witnessv2/
    - statusgen/witnessv2-mutations.json
    - docs/witness-readers.md
    - docs/contracts.md
    - docs/declared-input-scope.md
    - docs/brief-template.md
    - spec/brief-v1.md
    - changelog/statusgen-witness-v2-reader.md
checks:
  - id: "1"
    class: ci
    tags: [mutation, flow]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r1.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessV2DigestRelease$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessV2DigestRelease '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. Negative control for cause 1: a witness whose commit was squash-merged (absent from the object store and not an ancestor of the item) with unchanged inputs releases. Because that commit is unreadable, a v2 path that reaches `witnessTreeApplies`, `depFingerprintSame` or v1''s Expect read at the witness''s base cannot release, so row 14''s three routing mutants are caught here, and the release proves the dispatch sits in `resolveVerifyClaim` ahead of `classifyRevisionDetail` (row 18 proves it sits ahead of the Command check). The released claim''s revision is the record''s `informational.commit`, never `[w2]`; a record whose `informational.commit` is abbreviated or not hex releases with an empty revision, which catches row 14''s malformed-revision mutant. With every input unchanged, a WI-2 manifest `build` path changed at R refuses with `witness-input-changed`, and a changed `environment` dependency refuses with `witness-environment-changed` (`wrong-revision`), which catches row 14''s mutant that skips that comparison. A whole-tree-scope witness releases only when the whole-tree digest is unchanged.'
  - id: "2"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r2.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessV2ByteChange$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessV2ByteChange '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. One changed byte in a declared input refuses with `witness-input-changed` naming the path. Deleted and missing inputs are row 22's.
  - id: "3"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r3.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessV2MissingDigest$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessV2MissingDigest '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. A missing record, a record with an input whose digest is absent or malformed, a record whose id does not match the cell, and a `pending` change request each refuse with their named gap.
  - id: "4"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r4.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessSchemaUnknown$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessSchemaUnknown '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. `[w3]`, `[w]` and `[w2x]` cells are named coverage gaps, never read as v1 or v2.
  - id: "5"
    class: host
    tags: [mutation, flow]
    run: 'd=; trap ''test -n "$d" && git worktree remove --force "$d/old" 2>/dev/null; test -n "$d" && rm -rf "$d"'' EXIT; d=$(mktemp -d "${TMPDIR:-/tmp}/sg36-skew.XXXXXX") && test "$(git rev-parse --verify refs/tags/v1.0.64)" = 638c088ceb1ddee30f69855d6a7e45ec7a9ab2b0 && test "$(git rev-parse --verify ''refs/tags/v1.0.64^{commit}'')" = 0f2b208cebc30af31269e7482b8b9159b602867d && git worktree add --detach "$d/old" 0f2b208cebc30af31269e7482b8b9159b602867d && (cd "$d/old/statusgen" && GOWORK=off go build -o "$d/sg-old" .) && (cd statusgen && SG_OLD_BIN="$d/sg-old" GOWORK=off go test -count=1 -v -run ''^TestWitnessSkewOldReader$'' . > "$d/out" 2>&1) && grep -F -- ''--- PASS: TestWitnessSkewOldReader '' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. A fixture brief that the new reader releases on a v2 witness is REFUSED by the release before this brief (v1.0.52 at authoring; the implementer re-pins to the latest tag that does not contain this brief's merge). The test fails, never skips, when `SG_OLD_BIN` is unset.
  - id: "6"
    class: host
    tags: [mutation]
    run: 'd=; trap ''test -n "$d" && git worktree remove --force "$d/old" 2>/dev/null; test -n "$d" && rm -rf "$d"'' EXIT; d=$(mktemp -d "${TMPDIR:-/tmp}/sg36-v1.XXXXXX") && test "$(git rev-parse --verify refs/tags/v1.0.64)" = 638c088ceb1ddee30f69855d6a7e45ec7a9ab2b0 && test "$(git rev-parse --verify ''refs/tags/v1.0.64^{commit}'')" = 0f2b208cebc30af31269e7482b8b9159b602867d && git worktree add --detach "$d/old" 0f2b208cebc30af31269e7482b8b9159b602867d && (cd "$d/old/statusgen" && GOWORK=off go build -o "$d/sg-old" .) && (cd statusgen && SG_OLD_BIN="$d/sg-old" GOWORK=off go test -count=1 -v -run ''^TestWitnessV1Unchanged$'' . > "$d/out" 2>&1) && grep -F -- ''--- PASS: TestWitnessV1Unchanged '' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. The baseline is the release binary built in this command (v1.0.52 at authoring; the implementer re-pins it to the latest tag that does not contain this brief''s merge, as in row 5), never the changed code or a golden file the changed code produced. The frozen corpus (`statusgen/testdata/witnessv2/v1corpus/`, planned) is a fixture repository with its git history, holding main''s briefs at the authoring base and the commits their v1 cells name, not a bare copy of the files; it includes at least one v1 claim that the baseline releases. Non-vacuity check first: the test fails unless `$SG_OLD_BIN` releases at least one claim and refuses at least one. Over that corpus every v1 claim''s verdict and reason string from `$SG_OLD_BIN --coverage --json` equal the new binary''s, including the Expect-changed refusals, and the v1 witness that main refuses is still refused. The test fails, never skips, when `SG_OLD_BIN` is unset.'
  - id: "7"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r7.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessImplicitInputs$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessImplicitInputs '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. With every declared input unchanged, a `go.sum` change on an input's module path refuses, a changed harness digest or statusgen tag in the pin file refuses, and a changed `eol` attribute on an input refuses. A `go.sum` change in an unrelated module does not.
  - id: "8"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r8.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessEnvRerunOwed$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessEnvRerunOwed '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. An `+env` row, a host row naming a network tool, a host row whose command cannot be read, and a recorded tool with no pin at R each report `witness-rerun-owed` with unchanged inputs, under the policy the Human decision selects. Under option 4 a `scope: declared` record with every digest unchanged also reports `witness-rerun-owed`, and a whole-tree record releases.'
  - id: "9"
    class: ci
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r9.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessDigestPortable$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessDigestPortable '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. The same content checked out with LF and with CRLF (`core.autocrlf=true`, `eol=crlf` attributes) yields the same digest from the committed listing and from the working tree; a path given with a backslash is refused, not normalised silently.
  - id: "10"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r10.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^(TestWitnessDigestOneOwner|TestWitnessOwnerFlagsPlant)$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessDigestOneOwner '' "$out" && grep -F -- ''--- PASS: TestWitnessOwnerFlagsPlant '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'both PASS. Class guard (fail-first): no non-test Go file in statusgen or tools/desk outside `statusgen/evaluation` parses a Runner cell''s `@` token, calls `ls-tree`, `hash-object` or `check-attr` for witness purposes, or reads a record''s `inputs` map, except entries on a committed allow-list with a reason. The plant fixture (a second parser outside the library) is flagged. The Evidence records the pre-fix red run with a planted site.'
  - id: "11"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r11.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestCoverageGitCallsBounded$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestCoverageGitCallsBounded '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. Over a fixture of 20 briefs × 10 rows at 3 revisions, git invocations through the `Repo` port are at most 3 per distinct revision plus a constant, independent of row count.
  - id: "12"
    class: host
    run: 'root=$(pwd -P); d=; trap ''test -n "$d" && git worktree remove --force "$d/wt-base" 2>/dev/null; test -n "$d" && git worktree remove --force "$d/harness" 2>/dev/null; test -n "$d" && rm -rf "$d"'' EXIT; d=$(mktemp -d "${TMPDIR:-/tmp}/sg36-perf.XXXXXX") && test "$(git rev-parse --verify refs/tags/v1.0.64)" = 638c088ceb1ddee30f69855d6a7e45ec7a9ab2b0 && test "$(git rev-parse --verify ''refs/tags/v1.0.64^{commit}'')" = 0f2b208cebc30af31269e7482b8b9159b602867d && git worktree add --detach "$d/wt-base" 0f2b208cebc30af31269e7482b8b9159b602867d && git worktree add --detach "$d/harness" b12abbe425d9c031e9094bddbe7ab20d4abb75e3 && (cd "$d/wt-base/statusgen" && GOWORK=off go build -o "$d/sg-base" .) && (cd statusgen && GOWORK=off go build -o "$d/sg-new" .) && (cd "$d/harness/statusgen" && SG_OLD_BIN="$d/sg-base" SG_NEW_BIN="$d/sg-new" SG_PERF_ROOT="$root" GOWORK=off go test -tags witnessperf -count=1 -timeout 1800s -v -run ''^TestWitnessPerf'' . > "$d/out" 2>&1); rc=$?; cat "$d/out"; if grep -Fq -- ''coverage sample failed:'' "$d/out"; then exit 3; fi; test "$rc" -eq 0 && grep -F -- ''--- PASS: TestWitnessPerfMedian '' "$d/out" && grep -F -- ''--- PASS: TestWitnessPerfEnv '' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'prints both medians. The base is a fixed release tag, not a merge-base: v1.0.52 at authoring, re-pinned by the implementer to the latest tag that does not contain this brief''s merge and recorded in Evidence, so the row compares two different binaries before and after merge. `--coverage` is offline by construction, so the timing includes no forge or network latency. Every run of both binaries must exit 0 (exit 3 otherwise). The new binary''s median wall-clock over five runs on this tree is at most 1.10× the base binary''s.'
  - id: "13"
    class: ci
    tags: [dereference]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r13.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessReaderCensus$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessReaderCensus '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. Every non-test file in statusgen and tools/desk that matches the census grep (Runner-cell parse, witness record, verify-outcome record fields, claim revision) is listed in `docs/witness-readers.md` (planned) with a disposition, and every listed file exists.
  - id: "14"
    class: host
    tags: [mutation]
    run: 'd=; trap ''test -n "$d" && rm -rf "$d"'' EXIT; d=$(mktemp -d "${TMPDIR:-/tmp}/sg36-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec witnessv2-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE ''^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate'' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: The failing control is caught and every mutant is caught, with no survivors.
  - id: "15"
    class: host
    run: 'd=; trap ''test -n "$d" && rm -rf "$d"'' EXIT; d=$(mktemp -d "${TMPDIR:-/tmp}/sg36-lint.XXXXXX") && (cd statusgen && GOWORK=off go test -count=1 -v -run ''^TestBriefInputsLint$'' . > "$d/out" 2>&1) && grep -F -- ''--- PASS: TestBriefInputsLint '' "$d/out" && grep -F -- ''fixture lint output: LINT: PASS'' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`LINT: PASS`. The `inputs:` field parses in the brief template and in every fixture brief.'
  - id: "16"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r16.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessV2AttributionUnchanged$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessV2AttributionUnchanged '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. For a table of identities (the implementer, the verifier App, a human on whose behalf an App ran, a below-floor runner), each identity read gives the same answer on a v2 cell as on the equivalent v1 cell: `implementerAttributed`, `evidenceHasIndependentRow`, `belowFloorRunner`, `humanRunnerName` and `runnerKey`. An implementer-run v2 row is never counted as independent. A v2 cell is never read as its runner class. Each read has a mutant in row 14 that takes the token after `@`, and each is caught. `--coverage --json` reports the same `runner` and `independent` values for the v1 and v2 cell of each identity, and `evidence_actor` matches the Evidence-actor check for the fixture''s authoring commit.'
  - id: "17"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r17.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessV2Replay$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessV2Replay '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. Negative controls for replay: a valid record cited from another Verify row of the same brief, from another brief with the same Command and inputs, and from its own row with a different Result, output digest or Date each refuse with `witness-record-replayed`; a cell whose identity differs from the record''s `runner` refuses with `witness-runner-mismatch`. The unaltered citation releases.'
  - id: "18"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r18.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^(TestWitnessV2AcceptanceChanged|TestWitnessV2CommandCellAgrees)$'' ./evaluation/ . > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessV2AcceptanceChanged '' "$out" && grep -F -- ''--- PASS: TestWitnessV2CommandCellAgrees '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: both PASS. With every input unchanged, an Expect loosened after the run refuses with `witness-expect-changed`, a changed Class with `witness-class-changed`, and a changed Command with `witness-command-changed`. The Command fixture is a consistent record (its `command_sha256` matches its own Evidence Command cell) cited by a Verify row whose Command changed after the run, so it passes only when the dispatch precedes v1's Command check (L348); each reason starts with its gap name. An inconsistent record, whose `command_sha256` matches the current Verify row but not its own Evidence Command cell, refuses as `error` with `witness-command-cell-mismatch` (step 3, the v2 form of v1's Command check), and `TestWitnessV2CommandCellAgrees` (statusgen package, planned) runs the inconsistent-record and the consistent-record Command fixtures through `--coverage --json`, `checkWitnesses` and the witness gate's `latestFailFirst` and asserts that all three refuse each, which catches row 14's mutant that skips the step-3 Command comparison. This is v1's Expect-changed guard, kept for v2. A v2 cell recording a failure reports `fail` with `witness-outcome-fail`, one recording could-not-run reports `could-not-check` with `witness-outcome-could-not-run`, one whose Result is unparseable reports `error` with `witness-outcome-unparseable`, and a v2 pass on a prose-led row reports `could-not-check` with `witness-prose-led`. A cell recording a failure whose Verify row's Command changed after the run reports `witness-command-changed`, because step 5 applies to every outcome. A cell recording a failure whose record is missing reports `could-not-check` with `witness-record-missing`, not `fail`, as Recorded outcome states. With an acceptance revision supplied, a record whose `expect_sha256` matches the current Expect still refuses when the Expect at that revision differs, and an unreadable acceptance revision is could-not-check.
  - id: "19"
    class: ci
    tags: [mutation, flow]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r19.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessV2CRVerified$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessV2CRVerified '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. A record landed by a merge commit or a squash commit that names its `cr` (GitHub forms) and by a GitLab merge commit releases. Each of these refuses: a cell `cr` that differs from the record''s, a landing commit naming a different change request, a landing commit whose diff does not change the citing brief, a rebase-merged landing with no recognised form (offline: `witness-cr-unverified`), a record not yet on R''s first-parent history, a single-parent commit carrying a merge-commit subject, a two-parent commit carrying only a squash suffix, a two-parent merge commit whose first parent already holds the record, a two-parent merge commit whose second parent lacks it, and (offline) a record whose adding commit names its `cr` in a merge-style subject but lies on a feature branch rather than the default branch''s first-parent history. With the fake forge, a GitLab fast-forward landing of a branch''s own merge commit carrying another merge request''s trailer refuses. A default branch named `trunk` with no `origin/HEAD` refuses offline with a reason naming `git remote set-head origin --auto`, and releases after it. A shallow clone whose boundary is the landing commit, and a replace ref that gives the landing commit a different parent, are each `could-not-check` with `witness-unestablished`, never a release.'
  - id: "20"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r20.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessV2DirtyOutsideInputs$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessV2DirtyOutsideInputs '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. A record whose `dirty_paths` holds a path outside the required set refuses with `witness-dirty-outside-inputs`, even when every input digest matches. A dirty edit to a declared input that later landed byte-identical releases; one that landed differently refuses with `witness-input-changed`.
  - id: "21"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r21.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessLiteralPathBound$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessLiteralPathBound '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. A Verify row whose Command names a package path or file outside `inputs:` is a `--lint` PROBLEM and refuses with `witness-input-undeclared`; the same row with the path declared passes lint and releases. A command the library cannot read adds no bound and is not itself a failure.
  - id: "22"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg36-r22.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessV2InputSetEqual$'' ./evaluation/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessV2InputSetEqual '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. With every remaining digest unchanged: a file deleted under a declared directory, a removed `go.sum` and a removed `go.work` each refuse with `witness-input-set-changed` naming the path; a required path with no recorded key refuses with `witness-input-undeclared-at-record`; a record carrying `absent` for an input, and a declared file missing at R, each refuse with `witness-input-absent` naming the path; a declared input that is a symlink whose target changed refuses with `witness-input-symlink`; a whole-tree record carrying an `inputs` key refuses with `witness-input-set-changed`. The unaltered fixture releases. Row 14''s subset-test and `absent` mutants are each caught here.'
  - id: "23"
    class: host
    tags: [dereference]
    run: 'd=; root=$(git rev-parse --show-toplevel); trap ''if test -n "$d"; then git worktree remove --force "$d/helper" >/dev/null 2>&1; git worktree remove --force "$d/legacy" >/dev/null 2>&1; rm -rf "$d"; fi'' EXIT; d=$(mktemp -d "${TMPDIR:-/tmp}/sg36-consumer.XXXXXX") && git worktree add --detach "$d/helper" fdfd791e3de6263381c41704b6db9f4c3889986d && git worktree add --detach "$d/legacy" 0f2b208cebc30af31269e7482b8b9159b602867d && (cd "$root/statusgen" && GOWORK=off go build -o "$d/new" .) && (cd "$d/legacy/statusgen" && GOWORK=off go build -o "$d/old" .) && (cd "$d/helper/statusgen" && SG_CONSUMER_ROOT="$root" SG_NEW_BIN="$d/new" SG_LEGACY_BIN="$d/old" GOWORK=off go test -tags witnessflow -count=1 -timeout 300s -v -run ''^TestWitnessConsumerFlow$'' . > "$d/out" 2>&1); rc=$?; if test -f "$d/out"; then cat "$d/out"; fi; test "$rc" -eq 0 && grep -F -- ''--- PASS: TestWitnessConsumerFlow '' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named TestWitnessConsumerFlow PASS: both actual current callers consume two real v2 claims, refuse changed source/module/lock/tool pins, invalid or unlanded records and a bad latest witness; each independently fails when rewired to the immutable pre-v2 reader. Audit the exact original delivery/base/declaration and retain its strict report (7 corroborated, 1 disproved, 1 unchecked; exit 1) as disproved history, never retroactive adoption credit. Every unchecked disposition still requires substantive reviewer judgment under `docs/consumer-delivery-checks.md`. The immutable behavioral probe fails semantically on original delivery and pre-repair source.'
---

# Brief 36 — Content-bound witness schema v2: the reader and the one digest owner

> **Withdrawn 2026-12-25.** In the rebuilt statusgen (medici-finance/assay#9769) a pass stays
> valid until its check or the delivery of its brief changes, and a nightly job is to repeat the
> checks, so a pass bound to the content of the files its check read is no longer needed;
> DR-statusgen-36 ends with this. Not executable.
>
> The question to the driver was: may a pass stay valid when a file it names changes later, with a
> nightly job that repeats the checks instead? The driver's merge of the change that adds this
> note is the decision. Evidence and stamps below stay as they are.

## Context

files:
- `statusgen/evaluation/coverage_api.go`
- `statusgen/evaluation/coverage.go`
- `statusgen/evaluation/coverage_inputs.go`
- `statusgen/evaluation/coverage_repo.go`
- `statusgen/evaluation/declared_api.go`
- statusgen/evaluation/witness.go (planned)
- statusgen/evaluation/witness_test.go (planned)
- `statusgen/coverage.go`
- `statusgen/coverage_repo.go`
- `statusgen/coverage_repomemo.go`
- `statusgen/autoflip.go`
- `statusgen/reconcilefold.go`
- `statusgen/verifyrun.go`
- `statusgen/main.go`
- statusgen/witnessv2_test.go (planned)
- statusgen/testdata/witnessv2/ (planned)
- statusgen/witnessv2-mutations.json (planned)
- docs/witness-readers.md (planned)
- `docs/contracts.md`
- `docs/declared-input-scope.md`
- `docs/brief-template.md`
- `spec/brief-v1.md`
- changelog/statusgen-witness-v2-reader.md (planned)

facts (source and date in frontmatter):
- The class. A witness is judged against the item's revision through commit history: the witness commit must be in the object store, share an ancestor with the item, and (since medici-finance/assay#2304) have a landed twin whose tree matches outside `docs/streams/**` and `STATUS.md`. Every instance of the defect is a witness whose inputs are unchanged but whose commit is unreachable (squash merge) or whose scope is wider than its inputs (no manifest, so every path outside bookkeeping counts). #2304 closed instances (a landing search, a command-text parser) and left the class open.
- At 75cc11f14, `statusgen --root . --auto-flip-model --dry-run` refuses 30 verified briefs with 0 flipped, all on coverage, with 267 wrong-revision claims. The first differing paths are bookkeeping-adjacent files no Verify row reads: `.assay-surfaces` (103 claims), `.cursor/assay-managed.json` (78), `.claude-plugin/marketplace.json` (77), `.gitattributes` (7), plus one SKILL.md and `docs/contracts.md`. Four claims, all in build-less-brittle 04, 05, 06 and 09, are real: the Verify row's command changed after the witness.
- The worker design note on #2026 buckets the refused rows at an earlier main as 76 underivable (the command parser cannot read the command, for example a `$` in a `-run` pattern), 48 `+dirty`, 6 `.gitattributes` and 4 command-edited.
- `evaluateCoverage` has three production call sites (`autoflip.go:1077`, `reconcilefold.go:138`, `coverage.go:323`). None passes `Dependencies`, so `DependencyManifest`/`WorkInputDep` are never populated. The existing claim path cannot judge a witness whose commit is gone (checked in `statusgen/evaluation/coverage.go` at b267d1120). `resolveVerifyClaim` (L339) first calls `classifyRevisionDetail` (L362, defined at L555), which compares the witnessed commit's tree with the item's through `witnessTreeApplies` (called at L587, defined at L954); `forRow` (L644) adds every `source` dependency path to that scope (L654). After a match, `resolveVerifyClaim` reads the row's Expect at the witness's base commit, or at a supplied acceptance revision (L385–405). Its WI-2 loop (L410–423) then skips `source` dependencies (L412) and calls `depFingerprintSame` (L415, defined at L900), which compares a `policy` or `build` path as `x.objectAt(base, p)` against `x.objectAt(target, p)` and reads `Recorded` only for `environment` dependencies.
- #3658: 95 of 379 verify-outcome records name a `sha` unreachable from main because of squash merges. The records already carry an `inputs` map (sha256 of the brief file and the tool tag) and a `prs` list.
- The `files:` grammar from #3429 (`docs/declared-input-scope.md`) lives in `tools/desk/internal/deskkit`, an internal package of another Go module, so statusgen cannot import it. It parses the implementation-touch set, not a row's read set, and refuses 302 of 485 briefs. Its grammar is reusable as a specification; its parser is not a source for this brief.
- A Runner cell is `<runner> @ <commit-short>[+dirty|+unknown]`, optionally followed by an on-behalf-of and a runner-source parenthetical (`statusgen/verifyrun.go`, the cell writer). Today's reader lifts the token after `@` with `@\s*([^\s(]+)` and resolves it as a git object; a token that is not a valid object name cannot release.
- v1 guards that v2 must keep. Coverage refuses a witness when the Verify row's Expect text at the witness commit differs from the current Expect (`statusgen/evaluation/coverage.go`, TestCoverageExpectChangedSinceWitnessRan). The identity reads take the token before `@`: `implementerAttributed` and `evidenceHasIndependentRow` (`statusgen/attribution.go`), the verifier floor (`belowFloorRunner`, `humanRunnerName`, same file) and `runnerKey` (`statusgen/verifiedrunneragree.go`, which drops everything from the first parenthesis). The `+dirty` tolerance is documented in `coverage.go` as a witness-trust gap that only a witness-format change can close.
- Evidence authorship is checked by `statusgen/evidenceactor.go`, which describes itself as tamper-evident, not tamper-proof.
- The existing `--coverage --json` output is the cross-module seam tools/desk already reads; DR-desk-tools-45 governs it: fields are additive and versioned, and a missing or unknown version is a gap.

layering: the pure library `statusgen/evaluation` owns the v2 schema, digest computation and the v1/v2 judgment, reading git only through its `Repo` port. The statusgen adapter supplies one batched, memoized listing per revision. Cross-module consumers read the result through `statusgen --coverage --json` or `statusgen witnessdigest --json`, never by importing statusgen or re-parsing cells. No new module, service or daemon.

trust-assumption: v2 detects staleness, not forgery. The writer computes every digest and self-reports `runner_class`, `network`, `tools` and the outcome, so anyone who can write a record the reader parses can write one it accepts. A record's authenticity rests on the same controls as a v1 cell today: who authored the Evidence change (`evidenceactor.go`, tamper-evident, not tamper-proof), review of the Evidence change request, and the change request's verified landing (judgment step 2). v2 therefore must not weaken any v1 identity, acceptance-text or dirty-tree check, and binds the executing identity, the acceptance text and the outcome inside the record id so that a record cannot be replayed onto another row or outcome.

single-point-of-failure: the author's `inputs:` declaration, checked only by human review of the brief, is the one control against an under-declared source file: a file the row reads but the declaration omits is not hashed, so a change to it cannot refuse the witness. Behind it for that fault: NONE in this split. The other layers cover different faults and do not catch this one: implicit inputs cover module and lock files, attributes and tool pins; the whole-tree digest applies only when `inputs:` is absent or unparseable; the environment rule covers network, forge and cluster rows. The mechanical lower bound below (every path the Command cell names literally must be declared) catches only the omission of a path the command itself names, not of a file it reads transitively. A second layer for transitive reads is not feasible in this brief: a shell command's read set cannot be derived statically (the #2304 command parser could not read 76 rows), and the alternative, recording the files a row actually opened, needs the network-less container runner that statusgen/37 builds plus a file-access tracer on every supported host. That observed-read check is the named follow-up. Until it exists, Human decision option 2 keeps host and back-filled runs from releasing, which narrows who can produce a releasable record but does not detect under-declaration.

design-fit:
  owner: statusgen/evaluation (S-evidence-coverage)
  contract: "R-witness-schema, a new contract row owned by S-evidence-coverage: witness schema v2 (verified change-request id, executing identity, acceptance-text digests, outcome, dirty paths, per-input blob-id map, implicit inputs, tool and runner class) judged by digest equality plus the v1 identity, acceptance-text and dirty-tree guards; schema v1 judged by the unchanged ancestry rule; any other schema a named coverage gap"
  retires: ["the #2304 command-text parser as a staleness authority for v2 witnesses", "the `+dirty` base-commit tolerance for v2 witnesses (the digest is of what was read, and a dirty path outside the required set refuses)", "commit-ancestry, object-presence and landed-twin checks for v2 witnesses (the commit becomes informational)"]
  weight: "verbs +1 (`witnessdigest`, JSON only); flags +0; one versioned field on `--coverage --json`; one Context field (`inputs:`); one lint check (literal command paths inside `inputs:`); one contract row; no new module, service or daemon"
  why-add: "Ancestry cannot survive squash merges and cannot narrow scope; content equality does both. The addition is the schema, the one digest owner and one comparison function that reads only the record and the item's revision. The existing dependency path is not reused for it because it reads the witnessed commit or its base (see Interface contract), which is exactly what a squash merge removes."
  reuse-check: "Reuses the WorkInputDep kinds and the manifest's `environment` comparison (graph-execution WI-2 owner; do not fork), the memoRepo pattern in coverage_repomemo.go, the existing `--coverage --json` seam and the `files:` grammar as a written specification. Does not route v2 through `depFingerprintSame` or `witnessTreeApplies`, which read the witnessed commit or its base. Does not reuse the deskkit parser (wrong module, wrong set)."

## Human decision

A v2 witness records a digest of the files a Verify row read and the change request that delivered it. Coverage releases the row when every recorded digest still equals the content at the item's revision. A digest cannot capture a row that depends on the network, a code-hosting service or a cluster, so those rows are never released by digest and are reported as needing a re-run. The open question is which runs count as environment-free.

Options:
1. Recommended: a run counts as environment-free when it ran in the pinned, network-less container runner, or when it ran on a host (or was back-filled) and its row is neither marked environment-dependent by its author nor names a network tool in a form the library can read. A host row whose command cannot be read is reported as needing a re-run.
2. Strictest: only runs in the pinned, network-less container runner count. Host runs and back-filled records are recorded for audit but always reported as needing a re-run.
3. Widest (not recommended): any run not marked environment-dependent by its author counts, including commands the library cannot read.
4. Option 2, and in addition declared scope does not release yet: a v2 record releases only at whole-tree scope until the observed-read check exists. `inputs:` is still parsed, linted and recorded, but narrowing a row's scope then needs a later ruling rather than this brief's merge.

Default if no answer: option 2 after 2026-11-03.

Option 2 is the strictest environment choice, so no wider release is inferred while the question is open. Under options 1 to 3, merging this brief approves the scope narrowing that each brief's `inputs:` declares, checked by human review of that brief; option 4 withholds that approval, at the cost of keeping refused every stuck brief whose cause is whole-tree scope.

## Read first

Read `EvaluateCoverage`, `CoverageInput`, `DependencyManifest` and `WorkInputDep` in `statusgen/evaluation/coverage_api.go`; `resolveVerifyClaim` (where v2 dispatches), `classifyRevisionDetail`, `witnessScope`, `newWitnessScope`, `depFingerprintSame` and `witnessTreeApplies` in `statusgen/evaluation/coverage.go` (the last three to see why v2 cannot route through them); `witnessLanded` in `statusgen/evaluation/coverage_repo.go`; `forVerifyRow` in `statusgen/evaluation/coverage_inputs.go`; `memoRepo` in `statusgen/coverage_repomemo.go`; `observeBrief` in `statusgen/coverage.go`; `witnessCells`, `witnessTreeOf` and `treeSHA` in `statusgen/verifyrun.go`; and `docs/declared-input-scope.md`. Re-run `statusgen --root . --auto-flip-model --dry-run` on fresh main and record the refused set in the PR. The set is expected to drift as Evidence lands (some of the 30 briefs have received Evidence since 75cc11f14), so a smaller or different set is not a stop condition. Report NEEDS_CONTEXT only if no brief is refused on coverage any more, or if a refusal reason appears that is outside the causes in Context (squash-orphaned commit, whole-tree scope, `+dirty`, attributes, command changed).

## Ground rules

- Feature branch and draft PR only. Never push to main, merge, release or dispatch a workflow. Merge main in, never rebase.
- Stop at `implemented`. A different, non-implementing identity owns verification and Evidence.
- Fixture repositories only; no network in tests.
- Schema v1 is never loosened. Every existing witness is judged exactly as today. A change that releases any v1 witness that main refuses is a defect.
- Do not edit any Evidence row, verify-outcome record or lifecycle cell. Records are append-only.
- If anything is unclear or contradicts repo state, report NEEDS_CONTEXT. Do not guess.

## Interface contract

**Schema marker.** A v2 Runner cell is `<runner> @ [w2] cr:<id> rec:<record-id>`, followed by the same on-behalf-of and runner-source parentheticals a v1 cell carries. `<runner>` is the executing identity exactly as verifyrun writes it in a v1 cell today, so every identity read (`implementerAttributed`, `evidenceHasIndependentRow`, the verifier floor, `runnerKey`) keeps working unchanged. The runner class is recorded in the record, never in place of the identity. `<record-id>` is the full 64-hex id; there is no prefix resolution. The bracketed marker is not a valid git object name or ref, so a reader that predates v2 lifts `[w2]`, fails to resolve it, and refuses (the version-skew rule). A cell with any other `[w<N>]` marker is an unknown schema. A cell with no bracketed marker is v1.

**Witness record (v2).** One JSON file per run at `docs/streams/witnesses/<stream>/<NN>/<record-id>.json`, keys sorted, written by statusgen/37 and parsed here. Every field below is inside the record id:

- `schema: 2`, `brief` (the brief id), `row` (the Verify row id),
- `command_sha256`, `expect_sha256`, `class_sha256` (SHA-256 of the Verify row's Command, Expect and Class cell text at the revision the run read; the Command text is first normalised by `NormalizeCommandText`, the normaliser v1's Command check uses, so step 3 and step 5 compare it the way v1 does),
- `runner` and `runner_source` (the executing identity and its source, as written in the cell),
- `runner_class` (for example `host`, `harness-container`, `k8s-pod`), `network` (`none` or `available`), `tools` (statusgen and desk-tools release, Go version, harness image digest when containerised) and `tools_source` (`observed`, `inferred-from-pins`, or `none` when the tools are unknown),
- `origin` (`run`, or `backfill` for a record derived by statusgen/38); a back-filled record also carries `source_cr` (the merged change request whose commit list held the witnessed commit) and `source_cell` (the v1 cell text),
- `result` (the Result cell, which carries the exit status), `exit`, `output_sha256` (the output digest cell) and `date`,
- `cr` (the forge's change-request id that delivers this record, or `pending`),
- `scope` (`declared` or `whole-tree`),
- `inputs` (repo-relative, slash-separated path → git blob id; a required path missing at the revision read is written `absent`, which step 9 refuses, so no record of a missing input ever releases),
- `implicit` (the same shape, for implicit inputs), `attributes` (path → SHA-256 of the resolved attribute set), and `tree_digest` for whole-tree scope: the SHA-256 of the sorted `<mode> <blob id> <path>` lines for every non-bookkeeping file in the tree read (`git ls-tree -r` at a revision; tracked and untracked, non-ignored files in a working tree),
- `dirty_paths` (every non-bookkeeping path that was modified, deleted or untracked in the working tree when the row ran; empty for a clean tree),
- `informational` (`commit`, `dirty`); never read by the judgment, though inside the id. `commit` is the full object id of the commit the run read: 40 or 64 lowercase hex characters, never abbreviated.

`record-id` is the SHA-256 of the canonical record. Because `cr` is inside it, binding a `pending` record to its change request writes a new record and a new id (statusgen/37's `--bind-cr`, allowed only before the record reaches the default branch). The reader recomputes the id and refuses on mismatch.

**Digest.** A git blob id of the normalised content: for a committed revision, the id from `git ls-tree -r`; for a working tree, `git hash-object --stdin-paths` (which applies the repository's clean filters and end-of-line attributes). CRLF checkouts and Windows path separators therefore produce the same digest. Paths are repo-relative and slash-separated. In a working tree a symlink's digest is the blob id of its link text, the id `git add` would store, never of its target, so committed and working-tree digests agree. Because that id does not change when the link's target changes, a required path that is a symlink (mode `120000`) is refused on both sides: the writer records no passing witness and the reader refuses (`witness-input-symlink: <path>`, step 9). An author declares the target instead. At whole-tree scope the link text and an in-repo target are both inside the tree digest; an out-of-repo target is outside every digest, like any other read from outside the repository (single-point-of-failure).

**Declared inputs.** A new `## Context` field `inputs:` lists the files and directories the Verify rows read, in the `files:` grammar of `docs/declared-input-scope.md`, reimplemented in `statusgen/evaluation` against the same fixtures. Paths under `docs/streams/**` and `STATUS.md` stay bookkeeping exactly as today and are a lint PROBLEM inside `inputs:`. An absent or unparseable `inputs:` means scope `whole-tree`. At declared scope the required set at a revision is: each declared file path, whether or not it exists there; every file that exists there under each declared directory, bookkeeping paths excluded; and the implicit inputs below. Under Human decision option 4 a `scope: declared` record is `witness-rerun-owed` whatever its digests, and statusgen/37's writer records whole-tree scope for every run.

**Literal-path lower bound.** Every repo-relative path that a Verify row's Command cell names literally and that the library can read (a `cd` target, a package path such as `./evaluation/`, a file argument) must lie inside the declared set. `--lint` reports a violation as a PROBLEM, and the reader refuses with `witness-input-undeclared`. This is a partial check: it catches an omitted path the command names, not a file the command reads transitively (see single-point-of-failure).

**Implicit inputs**, derived by the library, never declared. The module and lock files are those that exist at the revision read (the working tree for the writer, R for the reader); a candidate name that does not exist there is not in the set: for every input path, each `go.mod`, `go.sum`, `go.work`, `go.work.sum`, `package.json`, `package-lock.json`, `pnpm-lock.yaml`, `yarn.lock`, `Cargo.toml`, `Cargo.lock`, `pyproject.toml`, `uv.lock`, `poetry.lock` and `requirements*.txt` on the path from that input to the root; the resolved git attributes of each input (`git check-attr -a --source=<rev>`); `plugins/assay/paired-versions.yaml` (the tool and harness pins); and every `policy` or `build` path in the brief's WI-2 dependency manifest that applies to the row. The pin file and the WI-2 paths are required whether or not they exist, like a declared file, so a missing one is `witness-input-absent`. Because the module and lock files enter the set only where they exist, one removed after recording is `witness-input-set-changed` and one added after recording is `witness-input-undeclared-at-record` (step 7).

**Judgment of a v2 claim at revision R** (all must hold, else the named gap; the first step that fails, in the order below, names it, so under option 2 or 4 a host or back-filled record reports step 6's `witness-rerun-owed` before any input comparison):
1. The record exists, parses, and its id matches the cell (`witness-record-missing`, `witness-record-mismatch`).
2. `cr` is set, not `pending`, equal in the cell and the record, and verified: the first-parent commit on R's history that added the record names that change request in a recognised landing form, and its diff also changes the citing brief (`witness-cr-unbound`, `witness-cr-mismatch`, `witness-cr-unverified`). The recognised landing forms are one table in the library: the GitHub merge-commit subject, the GitHub squash subject suffix, and the GitLab merge-commit trailer. Each form also fixes the commit's shape. The two merge-commit forms need exactly two parents, with the record present at the second parent and absent at the first; the squash form needs exactly one parent. A commit whose text matches a form but whose shape does not is `witness-cr-unverified`. Every form remains a textual proof wherever the forge can put a branch's own commit on the default branch's first-parent history. Offline, a rebase-landed single-parent commit whose subject ends `(#N)` cannot be told apart from a squash of change request N; and under GitLab's fast-forward or semi-linear merge method, a branch's own two-parent commit carrying another merge request's `See merge request` trailer passes both the shape check and the text check. Such a commit still reached the default branch through some merged change, so the residual risk is a misattributed change request, not an unreviewed landing. Only `--forge` closes it, by confirming that change request N's landed commit is the adding commit. A landing in no recognised form (a fast-forward or rebase merge, for example) is `witness-cr-unverified` offline; with `--forge`, the forge seam may confirm that the change request is merged and that its landed commit is the adding commit. The offline proof that the change request merged is that the adding commit lies on the default branch's first-parent history and is an ancestor of R. The default branch is `refs/remotes/origin/HEAD`; else, with `--forge`, the branch the forge reports as default; else `refs/remotes/origin/main`, else the local `main`. A `witness-cr-unverified` caused by no default branch resolving says so and names the remedy (`git remote set-head origin --auto`), so a repository whose default branch has another name and no `origin/HEAD` gets a one-command fix rather than a silent refusal of every offline claim. When none resolves, or the adding commit is on R's first-parent history but not on the default branch's (a feature branch whose own commit carries a merge-style subject), the offline judgment is `witness-cr-unverified`; only `--forge` can then confirm the merge. This ancestry read concerns the record's landing, not the witnessed commit.
3. The record's `brief` and `row` equal the citing brief and Verify row, and the citing witness row's Result, output-digest and Date cells equal the record's `result`, `output_sha256` and `date` (`witness-record-replayed`). The SHA-256 of the citing witness row's Command cell, normalised as in `command_sha256`, equals the record's `command_sha256` (`witness-command-cell-mismatch`). This is the v2 form of v1's Command check (L348–350), which compares the citing Evidence row's Command cell with the Verify row's: step 3 ties that cell to the record, and step 5 ties the record to the current Verify row, so a v2 cell that passes both has an Evidence Command cell equal to the current Command. A record whose `command_sha256` matches the current Verify row but not its own Evidence Command cell (for example a hand-landed row whose verifier ran an adapted command and recorded that command in the cell) is refused here, as v1 refuses it.
4. The record's `runner` equals the cell's identity token (`witness-runner-mismatch`).
5. `command_sha256`, `expect_sha256` and `class_sha256` equal the current Command, Expect and Class cells (`witness-command-changed`, `witness-expect-changed`, `witness-class-changed`). This keeps v1's Expect-changed refusal: a loosened Expect never releases an old pass.
6. The environment rule per Human decision (`witness-rerun-owed`); a row whose Class carries `+env` is always `witness-rerun-owed`.
7. The recorded `inputs` and `implicit` keys equal the required set at R (declared plus implicit, or whole-tree) as sets, and the `attributes` keys equal the recorded input paths. A required path with no recorded key is `witness-input-undeclared-at-record: <first path>`; a recorded key that is no longer required (a file deleted under a declared directory, a removed `go.sum` or `go.work`) is `witness-input-set-changed: <first path>`. A subset test is not enough, because a key that leaves the required set would otherwise never be compared. At whole-tree scope the required `inputs` and `attributes` sets are empty and the required `implicit` set is the pin file plus the WI-2 `policy` and `build` paths, compared by blob id even though the tree digest covers them, so a dependency under a bookkeeping path is not lost; any other recorded key is `witness-input-set-changed`, and the tree digest stands for every other file, `.gitattributes` files included. The literal-path lower bound also holds (`witness-input-undeclared`).
8. Every entry of `dirty_paths` lies inside the required set; otherwise `witness-dirty-outside-inputs`. A dirty edit to a recorded input is covered by its digest; a dirty edit anywhere else refuses.
9. No entry on either side is `absent`: a recorded `absent` value, or a required path missing at R, is `witness-input-absent: <path>`. No required path is a symlink at R (`witness-input-symlink: <path>`). Then every required path's blob id at R equals the recorded one; every attribute digest matches; the whole-tree digest matches for whole-tree scope (`witness-input-changed: <first path>`).
10. The recorded tools agree with the pins in `plugins/assay/paired-versions.yaml` at R: the harness image digest for a containerised run; the statusgen and desk-tools release for any run (`witness-tool-changed`). A tool with no pin at R, or a record with `tools_source: none`, is `witness-rerun-owed`.

**Recorded outcome.** Steps 1–5 apply to a v2 cell whatever its Result, so a changed Command, Expect or Class is reported by step 5 for every outcome, and an Evidence Command cell that differs from its record by step 3. This is intended: a recorded failure whose record is missing, mismatched, replayed or not yet bound (`pending`, or a landing step 2 cannot verify, including an Evidence change request that has not merged) reports that step's gap, which is `could-not-check` or, for steps 3 and 5, `error`, not `fail`. v1 reports `fail` whatever the binding, so for such a cell the leading reason on the board (`coverageResultOrder`, `statusgen/coverage.go` L83, ranks `fail` first) becomes the binding gap. The claim is held either way, and `checkWitnesses` still reports the recorded failure; a failure is reported as a v2 outcome only once its record is bound to the row it cites. After step 5, a cell that does not record a pass reports its outcome and stops: a recorded failure is `fail` with `witness-outcome-fail`, a recorded could-not-run is `could-not-check` with `witness-outcome-could-not-run`, and a Result that parses to no known state is `error` with `witness-outcome-unparseable`. A recorded pass on a row now flagged prose-led is `could-not-check` with `witness-prose-led: <the row's prose-led note>`, as v1's demotion (L359–361) is. Steps 6–10 apply only to a recorded pass on a row that is not prose-led. These are the v2 forms of v1's `StateFail`, `StateCouldNotRun` and unparseable-Result branches (L434–442) and of its prose-led demotion, which a v2 cell never reaches.

**The v2 comparison is its own function, dispatched before any v1 code reads a revision.** On main (`statusgen/evaluation/coverage.go` at b267d1120), a passing witness is judged in `resolveVerifyClaim` (L339). Its `classifyRevisionDetail` call (L362) relates the witnessed commit to the item's revision, through `witnessTreeApplies` for a scope that includes every `source` dependency. After a match it reads the row's Expect at the witness's base commit (L385–405), and its WI-2 loop compares each `policy`, `build` or `environment` dependency through `depFingerprintSame` at that base (L410–423). Each of those reads needs the witnessed commit, so a v2 claim reaching any of them would be could-not-check whenever that commit was squash-orphaned. v2 therefore adds `judgeWitnessV2` in `witness.go`. `resolveVerifyClaim` dispatches to it on the parsed cell schema right after it selects the latest witness (L347) and before the Command check (L348–350), so the dispatch also precedes the state switch, the prose-led demotion (L359–361) and the `classifyRevisionDetail` call at L362; an unknown schema returns its named gap at the same point. None of v1's checks from L348 on runs for a v2 or unknown-schema cell. The Command check, the `StateFail`, `StateCouldNotRun` and unparseable-Result branches and the prose-led demotion each have a v2 form inside `judgeWitnessV2` (steps 3 and 5 and Recorded outcome above), so a v2 claim's every reason carries a v2 gap name. The Command check's v2 form is the pair of step 3 (Evidence Command cell against the record) and step 5 (record against the current Verify row); step 5 alone compares a different pair and would not refuse a cell whose Evidence Command differs from the Verify row. `checkWitnesses` (`statusgen/verifyrun.go` L1529) and the witness gate's `latestFailFirst` (`statusgen/witnessgate.go` L327) compare the Evidence Command cell with the Verify row for every cell, v2 included, and stay unchanged; with steps 3 and 5, coverage refuses every v2 cell they refuse on that comparison, so the board, `--coverage --json` and auto-flip never release a row those two refuse. Coverage can refuse more (a record that matches neither its Evidence cell nor the Verify row while those two agree), which holds the claim. The empty-witness case before the dispatch (L340–342) is unchanged, because it has no cell to dispatch on. A v1 cell reaches L348 exactly as today. `judgeWitnessV2` returns `resolveVerifyClaim`'s own `(result, reason, revision)` triple, so `evaluateCoverage` (`coverage_api.go` L221), the board, `--coverage --json` and auto-flip read v2 verdicts unchanged. For a v2 claim:
- `revision` is the record's `informational.commit`, the commit the run read, so the receipt keeps the revision the row ran at. It is not the cell's token after `@`, which for a v2 cell is `[w2]`. It is empty when the record cannot be read (step 1), when the schema is unknown, and when `informational.commit` is not a full object id (exactly 40 or 64 lowercase hex characters), so a writer-supplied string of any other form never reaches `Claim.Revision` or `--coverage --json`. It is informational and never read by the judgment, so a malformed value empties the revision without changing the result.
- Step 5's `expect_sha256` comparison replaces v1's Expect read at the witness's base. When the caller supplies an acceptance revision (`CoverageInput.AcceptanceRevision`, or a per-row approved amendment), the row's Expect read at that revision must also equal the current Expect, exactly as v1 checks it (L386–392, L400–405). That revision is a protected, immutable definition, not the witnessed commit or a base of it, so a squash merge does not remove it; an unreadable one is could-not-check.
- The brief's WI-2 dependencies are judged inside `judgeWitnessV2`, not in the L410 loop. A `policy` or `build` path is an implicit input compared by blob id at R. An `environment` dependency compares the caller-supplied `Recorded` and `Current` fingerprints (`coverage_api.go` L138–146) by the rule `depFingerprintSame` applies today (L902–906), with no revision involved: either value empty is could-not-check, and unequal values are `witness-environment-changed: <name>`. The record does not carry environment fingerprints, so, as for v1, this check is live only where a caller supplies a manifest (none does today; see Context).
- `judgeWitnessV2` compares each recorded `inputs` and `implicit` blob id against the memoized `ListTree(R)`, each attribute digest against `CheckAttr(R)`, and the tree digest for whole-tree scope. It reads no object at the witnessed commit or at any base, and never calls `classifyRevisionDetail`, `witnessTreeApplies` or `depFingerprintSame`.

The v1 path, from L348 on, is unchanged (row 6). The witnessed commit, its ancestry and the landed-twin search are not consulted for v2 (step 2's ancestry read is of the record's landing commit). Steps 1–8, step 9's `absent` and symlink checks and step 10 are gates in front of the comparison inside `judgeWitnessV2`, not a second judge. Because step 7 makes the recorded and required key sets equal, every recorded key reaches it.

**Results and unreadable states.** Every v2 outcome is one of `resolveVerifyClaim`'s results, and its reason starts with the gap name; only a release is `pass`. `witness-input-changed`, `witness-input-set-changed`, `witness-input-undeclared-at-record`, `witness-environment-changed` and `witness-tool-changed` are `wrong-revision`, as a changed WI-2 dependency is today: the claim is held until it is re-run, and the receipt keeps its revision. `witness-command-cell-mismatch`, `witness-command-changed`, `witness-expect-changed` and `witness-class-changed` are `error`, as v1's acceptance-definition guard (including its Command check at L348) is, and so is `witness-outcome-unparseable`. `witness-outcome-fail` is `fail`. Every other gap is `could-not-check`. This holds for a changed Command too: the dispatch precedes v1's Command check, so a consistent record whose Command digest matches its own Evidence Command cell, cited by a Verify row whose Command changed after the run, reports `witness-command-changed`, never v1's command reason; an inconsistent record, whose `command_sha256` matches the current Verify row but not its own Evidence Command cell, reports `witness-command-cell-mismatch` at step 3. An unreadable state is `could-not-check` with `witness-unestablished: <what>`, never a match: a `Repo` port error inside `judgeWitnessV2` or step 2 (`ListTree`, `CheckAttr`, the first-parent log, an ancestry read); a landing commit whose parent is missing from the object store, as in a shallow or partial clone (`witness-unestablished: shallow`); and an acceptance revision that cannot be read. Every v2 git read runs with replace objects disabled (`GIT_NO_REPLACE_OBJECTS=1`), so a replace ref cannot give a landing commit a parent shape or an ancestry it does not have, and a landing commit at a shallow boundary is never judged by its grafted parents.

**Seams.** `statusgen --coverage --json` gains, per claim, `witness: {schema: 1|2, judgment, gap, cr, runner, independent, evidence_actor}` with a top-level `witness_schema_version: 1`. `runner` is the cell's identity token; `independent` is the verdict of the existing offline identity reads for that row (the independent-row read and the verifier floor); `evidence_actor` is the existing Evidence-actor classification of the commit that authored the citing Evidence line (`verifier`, `other` or `unknown`). These are reported from the reads statusgen already has, so no consumer parses a Runner cell or runs `git blame` itself. For a v1 claim the field also carries `landing_cr`: the change request named, per step 2's landing-form table, by the first-parent commit that landed the citing Evidence line (empty when the landing is in no recognised form). `statusgen witnessdigest --json --brief <path> [--rev <rev> | --worktree] [--row <id>]` prints the canonical v2 content fields (`inputs`, `implicit`, `attributes`, `tree_digest`, and `dirty_paths` with `--worktree`) and, with `--row`, that Verify row's `command_sha256` (of the normalised Command text), `expect_sha256` and `class_sha256` at the same revision, computed by the library; it never prints a releasable record. Cross-module consumers use only these.

**Performance budget.** One `git ls-tree -r`, one `git check-attr --stdin` and one `git log --first-parent --diff-filter=A` over `docs/streams/witnesses/` per distinct revision per run (the default-branch tip counts as one more revision), memoized in the existing `memoRepo`; no per-row git process. The offline `statusgen --root . --coverage` over the corpus stays within 1.10× the wall-clock median of the pinned release before this brief.

## Task

1. Add `witness.go` to `statusgen/evaluation`: the cell parser (v1, v2, unknown), the record parser and id check, the `inputs:` parser, the implicit-input derivation, the digest computation over the `Repo` port, the landing-form table and the step-2 change-request check, the identity, replay, Evidence Command cell, acceptance-text and dirty-path gates, the `informational.commit` form check for the reported revision, the literal-path lower bound, and `judgeWitnessV2` (the comparison against R in the Interface contract), dispatched from `resolveVerifyClaim` before its Command check (L348), so none of v1's Command check, state branches, prose-led demotion, Expect read at the witness's base or WI-2 loop runs for a v2 claim, and each has its v2 form with a gap name (step 5 and Recorded outcome). Every v2 git read runs with replace objects disabled. Extend the `Repo` port with batched `ListTree(rev)`, `CheckAttr(rev, paths)` and `HashWorktree(paths)`; implement them in `statusgen/coverage_repo.go` and memoize them in `coverage_repomemo.go`.
2. Route the three `evaluateCoverage` call sites through one function that builds `CoverageInput` with the library's witness-record reader, so no call site judges a v2 claim without its record by omission. The `Dependencies` each call site passes for v1 claims is unchanged.
3. Move Runner-cell parsing out of `verifyrun.go` into the library; `witnessTreeOf` becomes a thin call. v1 judgment is unchanged, including `witnessLanded`, `forVerifyRow` and the Expect-changed guard. The identity reads in `attribution.go` and `verifiedrunneragree.go` keep taking the token before `@` and need no change for v2 cells; row 16 pins that.
4. Add the `witnessdigest` verb and the versioned `witness` field on `--coverage --json`, and add the literal-path lower bound to `--lint` as a PROBLEM.
5. Write `docs/witness-readers.md` (planned): every non-test file in statusgen and tools/desk that reads a Runner cell, a witness record, a verify-outcome record or a claim's revision (`Claim.Revision`, the revision field of `--coverage --json`), each with a disposition (judges through the library, reads informational fields only, or migrates in statusgen/37). `TestWitnessReaderCensus` (planned) fails when a file matches the census grep but is not listed.
6. Add the `R-witness-schema` contract row under S-evidence-coverage in `docs/contracts.md`, the `inputs:` field to `spec/brief-v1.md` and `docs/brief-template.md`, and a pointer from `docs/declared-input-scope.md`.
7. Build `statusgen/testdata/witnessv2/` fixture repositories with a squash-merged witness, a one-byte change, a missing record, a mismatched record id, a `pending` change request, an unknown `[w3]` schema, a `go.sum` change, a pin change, a CRLF checkout, an attribute change on an input, an `+env` row, a v1 witness that main refuses, a record cited from a different row and from a different brief, a citing row whose Result or Date differs from the record, a cell whose identity differs from the record's `runner`, a v2 cell written by the implementer identity, an Expect loosened after the run, a Class changed after the run, a consistent record (its `command_sha256` matching its own Evidence Command cell) cited by a Verify row whose Command changed after the run, an inconsistent record (its `command_sha256` matching the current Verify row but not its own Evidence Command cell), a record whose `informational.commit` is abbreviated or not hex, v2 cells recording a failure, a could-not-run and an unparseable Result, a v2 pass on a prose-led row, a dirty path outside the declared inputs, a `cr` that the landing commit does not name, a rebase-merged landing, a record landed only on a feature branch whose commit carries a merge-style subject, a command that names an undeclared path, a file deleted under a declared directory, a removed `go.sum` and a removed `go.work` (each with every other digest unchanged), a record carrying `absent` for an input, a declared file missing at R, a WI-2 manifest whose `build` path changed at R and one whose `environment` dependency changed, a single-parent commit carrying a merge-commit subject, a two-parent commit carrying only a squash suffix, a two-parent merge commit whose first parent already holds the record, a two-parent merge commit whose second parent lacks the record (the merge itself adds it), a GitLab fast-forward landing of a branch's own merge commit carrying another merge request's trailer (judged with a fake forge), a default branch named `trunk` with no `origin/HEAD`, a shallow clone whose boundary is the landing commit, a replace ref that gives a landing commit a different parent, a declared input that is a symlink whose target, outside the required set, changed, a whole-tree record carrying an `inputs` key, an acceptance revision whose Expect differs from the current one while the record's `expect_sha256` matches, and the frozen v1 corpus `v1corpus/` with its git history (row 6).
8. Write `statusgen/witnessv2-mutations.json` for `tools/desk/cmd/muhar`: a failing control, and mutants that skip the record-id check, accept `pending`, skip the landing-commit check on `cr`, skip the parent-count check on a landing form, route the v2 comparison through `witnessTreeApplies`, route it through `depFingerprintSame`, run v1's Expect read at the witness's base on the v2 path, dispatch v2 after v1's Command check, report a v2 cell's recorded failure or could-not-run through v1's shared branches, skip the prose-led demotion on the v2 path, skip the `environment` dependency comparison in `judgeWitnessV2`, skip the acceptance-revision Expect check on the v2 path, skip the record-presence check on a merge commit's parents, accept a symlink input, treat a `Repo` port error as an empty listing, read with replace objects enabled, skip the brief and row replay check, skip the outcome comparison, skip the Evidence Command cell comparison in step 3, report a malformed `informational.commit` as the revision, skip the runner match, skip the Expect digest, drop the implicit set, skip the attribute digest, skip the dirty-path gate, restore the subset test in step 7 (accept recorded keys outside the required set), accept a recorded `absent`, accept a required path missing at R, drop the default-branch condition from step 2, skip the literal-path lower bound, treat an unknown schema as v1, skip the tool pin check, and release an `+env` row; and, for each identity read (`implementerAttributed`, `evidenceHasIndependentRow`, `belowFloorRunner`, `humanRunnerName`, `runnerKey`), a mutant that takes the token after `@` instead of before it. Each must be caught by a named test.
9. Add changelog/statusgen-witness-v2-reader.md. Replace each `follow-up statusgen/36` entry in `consumers:` with `fixed-here` in the same change.

## Verify

Named tests, fixtures, the census and the mutation manifest are planned deliverables. A missing selector is a failure.


## Pre-mortem and detection

- A squash-merged witness still refuses because some ancestry check survived on the v2 path, because v2 was routed through `witnessTreeApplies` or `depFingerprintSame`, or because the dispatch sat after `classifyRevisionDetail` so v1's Expect read at the witness's base still ran. Caught by row 1 and its routing mutants in row 14.
- The dispatch sits after v1's Command check or state switch, so a changed Command, a recorded failure or a could-not-run on a v2 cell reports v1's reason with no gap name and `--coverage --json` has no `gap` for it. Caught by row 18 and its mutants in row 14.
- With the dispatch ahead of v1's Command check, nothing binds the citing Evidence Command cell, so a record whose `command_sha256` matches the current Verify row releases a row whose Evidence names a different command, and coverage releases what `checkWitnesses` and the witness gate refuse. Caught by row 18's inconsistent-record fixture (`witness-command-cell-mismatch`) and its mutant in row 14.
- A malformed `informational.commit` reaches `Claim.Revision` and `--coverage --json`. Caught by row 1 and its mutant in row 14.
- A symlinked input's target changes outside the required set and the link's unchanged blob id releases a stale pass. Caught by row 22 (`witness-input-symlink`).
- A `Repo` port error, a shallow boundary or a replace ref is read as a match or as a parent shape. Caught by row 19's shallow and replace-ref fixtures and row 14's mutants.
- A changed input releases (scope too narrow, digest computed at the wrong revision). Caught by row 2 and by the mutants in row 14.
- A recorded input leaves the required set (a file deleted under a declared directory, a removed `go.sum` or `go.work`) and is never compared, or an `absent` entry is treated as a matching digest. Caught by row 22 and by row 14's subset-test and `absent` mutants.
- A missing or tampered record releases, or `pending` is treated as bound. Caught by row 3.
- A future schema is read as v1 or v2. Caught by row 4.
- An older reader releases a v2 witness during a version skew. Caught by row 5, against a real prior release binary.
- The change loosens v1 by accident while sharing code. Caught by row 6's frozen-corpus comparison, whose non-vacuity check stops it passing on a corpus where both binaries refuse everything.
- A dependency or tool bump passes a stale witness. Caught by row 7.
- A network-dependent row is released by digest. Caught by row 8, within the selected policy. An unmarked host row whose network use the library cannot see remains possible under option 1; that is the stated residual risk, and option 2 closes it.
- CRLF or Windows paths change the digest, so witnesses refuse on another platform. Caught by row 9.
- A second parser or digest site appears outside the library. Caught by row 10's allow-list and plant.
- The board slows down with per-row git calls. Caught by rows 11 and 12; row 12's base is a fixed release tag, so it still compares two binaries after merge.
- A v2 cell hides the executing identity, so an implementer-run row counts as independent. Caught by row 16 and its per-read mutants.
- A valid record is replayed onto another row, brief or outcome. Caught by row 17.
- An Expect is loosened after a pass and v2 releases it. Caught by row 18.
- `cr` is a label nobody checked, a feature-branch commit with a merge-style subject passes as a landing, or a commit's subject matches a landing form its parent count contradicts. Caught by row 19. A rebase-landed single-parent commit whose subject mimics a squash suffix, or a GitLab fast-forward landing of a branch's own merge commit carrying another merge request's trailer, is not caught offline; the residual is a misattributed change request on a commit that did land, and only `--forge` closes it.
- A dirty edit outside the declared inputs hides behind matching digests. Caught by row 20.
- A reader of cells or records is missed and keeps its own interpretation. Caught by row 13's census.
- An author under-declares `inputs:` and a stale pass is released on a file the row read but did not declare. Caught only when the command names the omitted path literally (row 21). A transitively read file is not caught by any row here: human review of the declaration is the only control, and the observed-read check is the follow-up that would catch it (see single-point-of-failure).
- A record is forged by someone who can write Evidence. Out of scope by the trust assumption: v2 detects staleness, not forgery; authorship and review of the Evidence change request are the controls, as for v1.
- Rows whose subject is `docs/streams/**` content are judged with bookkeeping excluded, as today. Carried-over limit; review only.

## Evidence

<!-- Independent verifier records the subject revision, environment, command, exit, named result and date. This authoring change executes no implementation check. -->

### Verifier run at merged main 5142af8c66f4: check:ci rows in the container-netns admission bracket, with fail-first

Runner image ghcr.io/medici-finance/verify-runner v1.0.75, linux/arm64 manifest sha256:576cb2e49407, `--network none`, statusgen v1.0.75 in the image; `--fail-first --base c288fd881e7f` (first parent of the delivering merge 3b2235af1af6, PR #4409), with the bracket's `--history-out` pack imported by `--history-pack`; rows selected with `--rows 1,2,3,4,7,8,9,10,11,13,16,17,18,19,20,21,22`.

Tree-Digest: sha256:a45db11d4bffc3f40f29c060e503274a3912aafbbb7aaded88ea20c181f1c3cf
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5699 run=932aee1ddb74bb1e80a5cae6254e77c27377110f4961cba708897e8093d169e3 source=5142af8c66f4671d7cb3c575d5b65d5eadd6275b brief=docs/streams/statusgen/brief-36-content-bound-witness-schema-v2-reader.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=932aee1ddb74bb1e80a5cae6254e77c27377110f4961cba708897e8093d169e3 source=5142af8c66f4671d7cb3c575d5b65d5eadd6275b tree=sha256:a45db11d4bffc3f40f29c060e503274a3912aafbbb7aaded88ea20c181f1c3cf witness=sha256:184c4734cdefd6b0c1f9f8a95253649c3b4a85065de6d636d9f2a36da06d600d opened=2026-11-07T23:41:24Z closed=2026-11-07T23:46:23Z before=receipt after=check-verifier

Verification-Attestation: medici-finance/assay#5699 run=932aee1ddb74bb1e80a5cae6254e77c27377110f4961cba708897e8093d169e3 source=5142af8c66f4671d7cb3c575d5b65d5eadd6275b brief=docs/streams/statusgen/brief-36-content-bound-witness-schema-v2-reader.md model=claude-opus-5-5 tier=strong


### Verifier notes: host rows, fail-first, risk values and row accounting

Verifier assay-verifier-app[bot], model claude-opus-5-5 (tier strong), non-implementer, at merged main 5142af8c66f4. The table above, after the container bracket, is the host lane: rows 5, 6, 12, 14, 15 and 23 on the darwin-arm64 host with host statusgen v1.0.78, under the normal HOME, KUBECONFIG=/dev/null, run once as `statusgen verifyrun --rows 5,6,12,14,15,23 --fail-first --base c288fd881e7f --timeout 60m`. The fail-first base c288fd881e7f is the first parent of the delivering merge 3b2235af1af6 (PR #4409). The row definitions changed by #5689 are the ones at head.

- Rows 1-4, 7-11, 13 and 16-22 (`check:ci`, container bracket, bracket-digest `verdict=match`): pass at head; fail-first red at base, pass at head for every one.
- Rows 5, 6, 14, 15 (host): pass at head, exit 0; fail-first red at base, rc=1 each.
- Row 23 (host): the witness records exit 0 at head and rc=2 at base, but this row is the brief's provisional pre-merge command. Its Expect says "pre-merge only" and asks for the delivery and first-parent pins at implementation, which were never set. On merged main, `git merge-base` of the mainline ref and HEAD is HEAD itself once the mainline ref is current, so the diff is empty and the command exits 2 (`--consumers: COULD-NOT-CHECK`). The head pass depends on the state of the mainline ref, and the base rc=2 is that same could-not-check exit. Neither discriminates the delivery, so row 23 is not credited. With the delivery base pinned (`--base c288fd881e7f`), the command exits 0 with `7 corroborated, 0 disproved, 2 unchecked` (reviewer re-run on #5732). Recorded on #5684 beside row 12.
- Row 12 (host): pass at head, exit 0, output sha256:8706b5a40dc8. Fail-first is green at base: verifyrun reports `row 12: non-discriminating — green at base c288fd881e7f and pass at head; it passes with or without the change (if the change is already merged, pass --base <the parent of the delivering merge>)`, and the base used is that parent. The row compares the binary built from the tree under test against a fixed release tag (v1.0.52, never re-pinned). At the delivery base the tree-under-test binary is the code before this brief, so it meets the 1.10x budget whether or not the change is present. The row cannot go red at the base, so it does not discriminate. This is a check-definition defect in the row, recorded on #5684.

Risk-bearing literals, enumerated (id = literal @ file:line):

- V1 = `WitnessPolicyDefault WitnessPolicy = 0`, resolved to `WitnessPolicyReadableHost` (option 1) @ statusgen/evaluation/witness.go:146, :163
- V2 = `WitnessRunnerContainer = "harness-container"` @ statusgen/evaluation/witness.go:75
- V3 = `networkTools` command set and `networkGitVerbs` @ statusgen/evaluation/witness.go:934, :942
- V4 = `ObligationEnv = "env"` @ statusgen/evaluation/witness.go:66
- V5 = `objectIDRe = ^([0-9a-f]{40}|[0-9a-f]{64})$` @ statusgen/evaluation/witness.go:303
- V6 = `hex64Re = ^[0-9a-f]{64}$` @ statusgen/evaluation/witness.go:302
- V7 = `WitnessRecordDir = "docs/streams/witnesses/"` @ statusgen/evaluation/witness.go:59
- V8 = `WitnessPinFile = "plugins/assay/paired-versions.yaml"` @ statusgen/evaluation/witness.go:62
- V9 = `1.10` @ this brief's Performance budget (line 185) and Verify row 12
- V10 = `perRevision = 3`, `constant = 4` @ statusgen/witnessv2_rows_test.go:298-299
- V11 = `maxShellNesting = 3` @ statusgen/evaluation/witness.go:1072

Ranked by what a wrong value would release: V1, V2, V3, V4, V5, V6 (top-ranked: a wrong value releases a stale or environment-dependent pass), then V7, V8, V9, V10, V11.

RISK-VALUE: V1 — DERIVED. docs/streams/decisions/DR-statusgen-36.md records the driver's ruling on issue 4394 as option 1, and the brief's option 1 text (Human decision) is the rule `WitnessPolicyReadableHost` implements at witness.go:1917-1926.
RISK-VALUE: V2 — DERIVED. The brief's `runner_class` field names `harness-container` as the container class (Interface contract, witness record), and the release branch requires it together with `network` `none`, per option 1's "pinned, network-less container runner".
RISK-VALUE: V3 — NAMED, NOT DERIVED. The brief and the ruling name "a network tool in a form the library can read" but list no tool set; the membership of the set is the implementer's. Row 8 shows a host row naming a network tool reports `witness-rerun-owed`.
RISK-VALUE: V4 — DERIVED. The brief's Human decision and its environment rule (step 6) name the `+env` Class obligation as always needing a re-run; witness.go:1912 applies it before any policy.
RISK-VALUE: V5 — DERIVED. The brief's Review list requires an `informational.commit` to be a full 40- or 64-hex object id.
RISK-VALUE: V6 — DERIVED. The brief's Schema marker states `<record-id>` is the full 64-hex id with no prefix resolution.

Attempts: 1, container bracket with `--fail-first` over the 17 `check:ci` rows (17 rows run); 2, host run with `--fail-first` over the 6 host rows (6 rows run). Row accounting over 23 Verify rows: 21 credited; row 12 green at base (non-discriminating); row 23 a provisional pre-merge command whose result on merged main depends on the mainline ref (not credited); 0 not run. `statusgen verifyrun --check`: 23 pass, 0 fail, 0 missing of 23 Verify rows. The verdict follows the fail-first rule: a risk-bearing row green at the delivery base does not discriminate.

**VERIFY: FAIL** — row 12 is green at the delivery base c288fd881e7f (non-discriminating): its perf comparison is against a fixed release tag, so the pre-change tree meets the 1.10x budget too; recorded on #5684. Row 23 is still the brief's provisional pre-merge command, and on merged main it cannot discriminate the delivery (also recorded on #5684). The other 21 rows pass at head and are red at base.

## Review

Gate: human. The reviewer answers, in the verdict, which single control stands between an under-declared input and a stale release (the declaration and its human review; NONE mechanical for transitive reads), and whether any Verify row proves a lower layer catches a fault with the upper one bypassed (rows 7, 8, 18 and 20 are the candidates, each for its own fault class). Reject any of these:
- a v1 witness that main refuses being released;
- a v2 release that consults the witnessed commit's ancestry;
- a v2 judgment that reads any object at the witnessed commit or a base revision, whether through `witnessTreeApplies`, `depFingerprintSame`, v1's Expect read at the witness's base or otherwise, or a v2 dispatch placed after `resolveVerifyClaim`'s Command check at L348 (the acceptance-revision Expect read is kept, because that revision is a protected definition, not a base);
- a `Repo` port error, shallow boundary or replace ref that yields anything but `could-not-check`, or a symlink input that releases;
- a v2 cell or record without the executing identity, or an identity read that gives a different answer for a v2 cell than for the equivalent v1 cell;
- a record released for a row, brief or outcome other than the one it records;
- a changed Expect, Class or Command that does not refuse, or a v2 outcome whose reason does not start with its gap name;
- a v2 cell whose citing Evidence Command cell, normalised, does not match its record's `command_sha256` and does not refuse, or any cell that coverage releases while `checkWitnesses` or the witness gate refuses it on the Command comparison;
- a v2 revision reported from an `informational.commit` that is not a full 40- or 64-hex object id;
- a `cr` released without the landing check, or offline on a landing commit that is not on the default branch's first-parent history;
- recorded and required keys compared as a subset rather than as equal sets, or an `absent` entry on either side that does not refuse;
- a dirty path outside the required set that does not refuse;
- a missing digest, an unbound change request or an unknown schema that does not refuse;
- a digest computed outside `statusgen/evaluation`;
- an environment-dependent row released by digest.
