---
brief: assay:assay:statusgen:37
title: "Content-bound witness schema v2: the writers and the desk readers"
why: "Once the reader exists, the two writers must produce v2 witnesses and verify-outcome records, and every tools/desk reader must judge them through statusgen's seam instead of commit reachability. This ends new squash-orphaned records (medici-finance/assay#3658) without changing a single v1 record."
wave: 2
depends: ["statusgen/36"]
feathers:
  - ref: "statusgen/40"
    type: ordering-gate
    reason: "The I-2 slice re-routes the protected transition audit, whose chain and combined-correction limits statusgen/40 defines. Landing statusgen/40 first avoids building I-2 on the one-link, one-column limits it replaces. This is a feather (a notice), not a hold: the rest of this brief does not need it."
unblocks: ["statusgen/38"]
effort: L
gate: human
decision-issue: 9778
ruling: "https://github.com/medici-finance/assay/issues/9778#issuecomment-8068486045"
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
issues: [2026, 3105, 3658]
regression-of: "medici-finance/assay#2304"
schema: brief-v3
withdrawn-date: "2026-12-25"
superseded-by: []
withdrawn-reason: "It writes the content-bound passes that statusgen/36 reads, and that brief is withdrawn with this one."
outcome: none
version: 5
authored: "2026-10-20 by the-desk (design brief for the witness-staleness class)"
gate-why: "It changes what evidence the verifier writes and how the desk loops read it. A writer that records the wrong scope or runs a row with network access while claiming none would feed stale passes to the reader."
decision-trigger: start
sources:
  - "docs/proposals/fixed-delivery-verification/README.md — fixed-delivery completion amendment, 2026-10-27; planning only"
  - "freshness-checked 2026-10-27 @ 9a58a792c; existing PR 4579 and source/caller work map"
  - "medici-finance/assay#3658 — squash-orphaned verify-outcome record shas; content binding chosen over required merge commits"
  - "medici-finance/assay#2026 — the witness-staleness class"
  - "docs/streams/statusgen/brief-36-content-bound-witness-schema-v2-reader.md — the schema, record layout, seams and judgment this brief writes to"
  - "docs/streams/decisions/DR-desk-tools-45.md — additive, versioned fields; a missing or unknown version is a gap"
  - "tools/desk/internal/deskkit/forge.go — the forge-neutral `Forge` interface (GitHub and GitLab adapters)"
  - "statusgen/verifyincontainer.go — the digest-pinned harness container runner"
  - "freshness-checked 2026-10-20 @ 75cc11f1423301ea8ba0b111d48c8d5b8a303537 (origin/main)"
  - "statusgen/40 (2026-11-10, #6064) — chained acceptance transitions and combined Command-and-Expect corrections; version 3 replaces 'command-only amendment limits' with the limits statusgen/40 defines"
  - "delivery-binding D1, ruled option a 2026-12-09: https://github.com/medici-finance/assay/issues/4380#issuecomment-7559924424"
  - "delivery-binding D2, ruled option a 2026-10-30: https://github.com/medici-finance/assay/issues/4381#issuecomment-6528600579"
  - "delivery-binding D3, ruled option a 2026-12-09: https://github.com/medici-finance/assay/issues/4380#issuecomment-7560992903"
  - "freshness-checked 2026-12-09 @ 2aadfc28673f; version 4 cites the three rulings, lifts the writer and custody hold they settle, and records that I-1 extends `statusgen delivery-bind --dry-run`"
  - "fixed-delivery FDV-SUBJECT, FDV-HISTORY and FDV-REUSE, each ruled approve: https://github.com/medici-finance/assay/issues/4380#issuecomment-7563265350"
  - "the decision request those three answer, with each option's policy delta: https://github.com/medici-finance/assay/issues/4380#issuecomment-7181235866"
  - "freshness-checked 2026-12-09 @ d46d8b07d6c0; version 5 cites the three fixed-delivery rulings, lifts the waits they settle, and states the policy changes I-2 applies"
exec-tier: strong
exec-tier-why: "Two writers in two Go modules, a hermetic runner mode, a forge read on two adapters and a version-skew proof across releases must agree with one reader."
domain: complicated
consumers:
  - "tools/desk/internal/deskkit/declaredscope_test.go: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/internal/deskkit/declaredscope.go: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - ".github/workflows/verify-gate-close.yml: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - "ci/staged-workflows/verify-gate-close.yml: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - ".github/workflows/assay-statusgen.yml: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - "ci/staged-workflows/assay-statusgen.yml: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - "ci/staged-workflows/declared-changes.json: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - "ci/staged-workflows/README.md: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - "ci/staged-workflows/delivery-binding.yml: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - "statusgen/deliverybinding_test.go: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - "statusgen/deliverybinding.go: follow-up statusgen/37 (fixed-delivery planning amendment; implementation owed)"
  - "docs/consumer-delivery-checks.md: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "docs/protected-paths.md: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "spec/lifecycle-v1.md: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "docs/contracts.md: follow-up statusgen/37 (S-evidence-coverage and R-original-table-closure rows, per the fixed-delivery rulings; implementation owed)"
  - "statusgen/deliveryfiles.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/autoflip.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/lifecycle.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/verifyflip.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/verifyclosure.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/acceptancetransition.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/protectedclosure.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/verifyrows.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/consumerderived_test.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/consumerdelivery.go: follow-up statusgen/37 (fixed-delivery planning amendment, I-2 re-homed from delivered statusgen/36; implementation owed)"
  - "statusgen/verifyrun.go and statusgen/verifyincontainer.go (v2 writer, hermetic container mode, `--cr` and `--bind-cr`): follow-up statusgen/37"
  - "tools/desk/cmd/deskevidence/ (outcomerecord.go, outcome.go, outcomejoin.go, landed.go, origin.go, plainread.go, verifiedgate.go, decisiongate.go, principalstamp.go, receiptvalidate.go, deskevidence.go): follow-up statusgen/37"
  - "tools/desk/internal/deskkit/ (verifyoutcomes.go, verifyoutcomejoin.go, verifywake.go, repairobligation.go, principal.go, forge.go and its GitHub and GitLab adapters): follow-up statusgen/37"
  - "tools/desk/cmd/verifyloop/briefscan.go and tools/desk/cmd/fanoutloop/repair.go: follow-up statusgen/37"
  - "tools/desk/cmd/deskdispatch/dispatch.go (mentions the `+dirty` witness mark; disposition per the census in statusgen/36): follow-up statusgen/37"
  - "plugins/assay/skills/verify-desk/SKILL.md and docs/evidence-bundle.md (how a witness is recorded): follow-up statusgen/37"
files:
    - statusgen/verifyrun.go
    - statusgen/verifyrun_test.go
    - statusgen/verifyincontainer.go
    - statusgen/main.go
    - tools/desk/cmd/deskevidence/outcomerecord.go
    - tools/desk/cmd/deskevidence/outcome.go
    - tools/desk/cmd/deskevidence/outcomejoin.go
    - tools/desk/cmd/deskevidence/landed.go
    - tools/desk/cmd/deskevidence/receiptvalidate.go
    - tools/desk/cmd/deskevidence/deskevidence.go
    - tools/desk/internal/deskkit/verifyoutcomes.go
    - tools/desk/internal/deskkit/verifyoutcomejoin.go
    - tools/desk/internal/deskkit/verifywake.go
    - tools/desk/internal/deskkit/repairobligation.go
    - tools/desk/internal/deskkit/forge.go
    - tools/desk/internal/deskkit/forge_gitlab.go
    - tools/desk/cmd/verifyloop/briefscan.go
    - tools/desk/cmd/fanoutloop/repair.go
    - tools/desk/internal/deskkit/witnessseam.go
    - tools/desk/internal/deskkit/testdata/witnessv2/
    - statusgen/witnesswriter-mutations.json
    - plugins/assay/skills/verify-desk/SKILL.md
    - docs/evidence-bundle.md
    - docs/witness-readers.md
    - changelog/statusgen-witness-v2-writers.md
    - statusgen/deliverybind.go
    - statusgen/deliverybind_test.go
    - statusgen/deliverybinding.go
    - statusgen/deliverybinding_test.go
    - ci/staged-workflows/delivery-binding.yml
    - ci/staged-workflows/README.md
    - ci/staged-workflows/declared-changes.json
    - ci/staged-workflows/assay-statusgen.yml
    - .github/workflows/assay-statusgen.yml
    - ci/staged-workflows/verify-gate-close.yml
    - .github/workflows/verify-gate-close.yml
    - tools/desk/internal/deskkit/declaredscope.go
    - tools/desk/internal/deskkit/declaredscope_test.go
    - statusgen/consumerdelivery.go
    - statusgen/consumerderived_test.go
    - statusgen/verifyrows.go
    - statusgen/protectedclosure.go
    - statusgen/acceptancetransition.go
    - statusgen/verifyclosure.go
    - statusgen/verifyflip.go
    - statusgen/lifecycle.go
    - statusgen/autoflip.go
    - statusgen/deliveryfiles.go
    - spec/lifecycle-v1.md
    - docs/protected-paths.md
    - docs/contracts.md
    - docs/consumer-delivery-checks.md
checks:
  - id: "1"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r1.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestVerifyrunWritesV2$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestVerifyrunWritesV2 '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. The cell carries the executing identity before `@`, then `[w2]` and the full 64-hex record id; the record holds every statusgen/36 field, its `runner`, `result`, `exit`, `output_sha256` and `date` equal the cell and the witness row, its acceptance digests equal the Verify row, its `command_sha256` equals the digest of the witness row's own normalised Command cell, and its `informational.commit` is the full object id of the commit read; the same binary's reader accepts it. A deliberately unreadable record makes verifyrun exit could-not-run and write nothing, and so does a declared input missing from the working tree, with `witness-input-absent` naming it, and a declared input that is a symlink, with `witness-input-symlink` naming it.
  - id: "2"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r2.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestVerifyrunDirtyDigest$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestVerifyrunDirtyDigest '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. On a dirty tree the recorded digest is of the edited file as read and `dirty_paths` lists it; committing that edit and squash-merging it releases, and committing a different edit refuses. A dirty edit outside the required set is listed in `dirty_paths`, printed by verifyrun, and refused by the reader with `witness-dirty-outside-inputs`.
  - id: "3"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r3.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestVerifyrunHermetic$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestVerifyrunHermetic '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. The composed docker arguments for `--hermetic` contain `--network none`, no `--env-file`, and a read-only bind for each git config file of the mounted repository; a run without `--hermetic` records `network: available`. Fixture repositories whose config holds a credential helper, an `http.extraheader`, a URL-scoped `http.<url>.extraheader`, or a remote URL with embedded userinfo each make `--hermetic` refuse with `hermetic-config-credentials` naming the key, and the output contains no fixture secret value; one whose config holds an `include.path` refuses with `hermetic-config-include`.'
  - id: "4"
    class: ci
    tags: [flow]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r4.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestVerifyrunBindCR$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestVerifyrunBindCR '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. Against a fake forge, `--bind-cr` writes a new record whose only changed field is `cr`, gives it a new id, rewrites only the matching `cr:pending` cells and removes the pending record; the digests are unchanged. Each is refused with a named reason and writes nothing: a change request that is closed or merged, targets another branch, whose head lacks the commit that added the record, or whose diff does not change both the record and the brief; a forge that cannot be read; an identity that differs from the record''s `runner`; a run on the default branch or for a record reachable from it; and a cell already bound to another id.'
  - id: "5"
    class: ci
    tags: [flow, mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r5.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessSquashFlow$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessSquashFlow '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. End to end in a fixture repository: write a witness on a branch, bind the change request, squash-merge, delete the branch and prune; `--auto-flip-model --dry-run` releases the brief. Repeating with a one-byte change to a declared input on main refuses.'
  - id: "6"
    class: ci
    tags: [mutation]
    run: '(cd tools/desk && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r6.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestOutcomeRecordV2$'' ./cmd/deskevidence/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestOutcomeRecordV2 '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. A new record carries `verify-wake-v2`, `schema: 2`, `cr`, digests matching `statusgen witnessdigest --json` for the same tree, and no top-level `sha`.'
  - id: "7"
    class: ci
    tags: [mutation]
    run: '(cd tools/desk && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r7.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestLandedCommitBothForges$'' ./internal/deskkit/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestLandedCommitBothForges '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. Against fake GitHub and GitLab servers, a merge-committed and a squash-merged change both resolve `LandedCommit`; an open change resolves none and is not an error.
  - id: "8"
    class: ci
    tags: [mutation]
    run: '(cd tools/desk && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r8.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestDeskReadsV2ViaSeam$'' ./internal/deskkit/ ./cmd/verifyloop/ ./cmd/fanoutloop/ ./cmd/deskevidence/ > "$out" 2>&1 && grep -c -- ''--- PASS: TestDeskReadsV2ViaSeam '' "$out" | grep -qx 4)'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: four named PASS lines, one per package (deskkit, verifyloop, fanoutloop, deskevidence). Each reader matches a v2 record by `(cr, record-id)` through a stub seam; a missing or unknown `witness_schema_version` is a named could-not-check, and a v1 record is read as today.
  - id: "9"
    class: ci
    tags: [mutation]
    run: '(cd tools/desk && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r9.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^(TestDeskWitnessSeamOnly|TestDeskSeamFlagsPlant)$'' ./internal/arch/ > "$out" 2>&1 && grep -F -- ''--- PASS: TestDeskWitnessSeamOnly '' "$out" && grep -F -- ''--- PASS: TestDeskSeamFlagsPlant '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'both PASS. Class guard (fail-first): no tools/desk package other than `deskkit/witnessseam.go` (planned) invokes `statusgen witnessdigest` or `--coverage --json`, and none parses a Runner cell or computes a digest. The plant fixture is flagged. The Evidence records the pre-fix red run with a planted site.'
  - id: "10"
    class: host
    tags: [mutation, flow]
    run: 'd=; trap ''test -n "$d" && git worktree remove --force "$d/old" 2>/dev/null; test -n "$d" && rm -rf "$d"'' EXIT; d=$(mktemp -d "${TMPDIR:-/tmp}/sg37-skew.XXXXXX") && git worktree add --detach "$d/old" v1.0.52 && (cd "$d/old/tools/desk" && GOWORK=off go build -o "$d/" ./cmd/verifyloop ./cmd/deskevidence) && (cd tools/desk && DESK_OLD_BIN_DIR="$d" GOWORK=off go test -count=1 -v -run ''^TestDeskSkewOldReader$'' ./internal/deskkit/ > "$d/out" 2>&1) && grep -F -- ''--- PASS: TestDeskSkewOldReader '' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. The release before this brief (v1.0.52 at authoring; re-pin at implementation) reads a fixture v2 record and refuses or reports could-not-check; it never counts it as a pass. The test fails, never skips, when `DESK_OLD_BIN_DIR` is unset.
  - id: "11"
    class: host
    tags: [mutation]
    run: 'd=; trap ''test -n "$d" && rm -rf "$d"'' EXIT; d=$(mktemp -d "${TMPDIR:-/tmp}/sg37-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec witnesswriter-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE ''^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate'' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: The failing control and every mutant are caught.
  - id: "12"
    class: ci
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r12.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestWitnessReaderCensus$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestWitnessReaderCensus '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. Every census entry's disposition matches the code after the migration, with no entry left at "migrates in statusgen/37".
  - id: "13"
    class: host
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r13.XXXXXX") && docker info > /dev/null 2>&1 && SG_REQUIRE_DOCKER=1 GOWORK=off go test -count=1 -v -run ''^TestVerifyrunHermeticEgress$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestVerifyrunHermeticEgress '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    needs: [containers]
    text: 'named PASS. Real docker, the pinned harness image. The test opens a TCP listener on the host and mounts a static probe binary it builds into the container. Under `--in-container --hermetic` the probe''s connections to `host.docker.internal` and to the bridge gateway on the listener''s port both fail, and the listener records no connection. Control: the same probe without `--hermetic` connects, so the probe itself works. Inside the hermetic container no variable named in the credential env-file is set, and a write to the mounted repository''s git config fails. Without docker the row exits non-zero, and with `SG_REQUIRE_DOCKER=1` the test fails rather than skips.'
  - id: "14"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg37-r14.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestVerifyrunInputsChangedDuringRun$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestVerifyrunInputsChangedDuringRun '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. A fixture row whose command edits one of its own declared inputs makes verifyrun write no passing witness and exit could-not-run with `witness-inputs-changed-during-run` naming that path; the same row without the edit writes a passing witness.
  - id: "15"
    class: host
    tags: [dereference]
    run: statusgen --root . --consumers --brief statusgen/37 --base "$(git merge-base refs/remotes/origin/main HEAD)"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: pre-merge only; . The implementation diff corroborates the routing in `consumers:`. At implementation replace this provisional command with the actual delivery and first-parent pins and exact summary counts, per `docs/consumer-delivery-checks.md`.
---

# Brief 37 — Content-bound witness schema v2: the writers and the desk readers

> **Withdrawn 2026-12-25.** It writes the content-bound passes that statusgen/36 reads, and that
> brief is withdrawn with this one. Not executable.
>
> The question to the driver was: may a pass stay valid when a file it names changes later, with a
> nightly job that repeats the checks instead? The driver's merge of the change that adds this
> note is the decision. Evidence and stamps below stay as they are.

## Context

files:
- `statusgen/verifyrun.go`
- `statusgen/verifyrun_test.go`
- `statusgen/verifyincontainer.go`
- `statusgen/main.go`
- `tools/desk/cmd/deskevidence/outcomerecord.go`
- `tools/desk/cmd/deskevidence/outcome.go`
- `tools/desk/cmd/deskevidence/outcomejoin.go`
- `tools/desk/cmd/deskevidence/landed.go`
- `tools/desk/cmd/deskevidence/receiptvalidate.go`
- `tools/desk/cmd/deskevidence/deskevidence.go`
- `tools/desk/internal/deskkit/verifyoutcomes.go`
- `tools/desk/internal/deskkit/verifyoutcomejoin.go`
- `tools/desk/internal/deskkit/verifywake.go`
- `tools/desk/internal/deskkit/repairobligation.go`
- `tools/desk/internal/deskkit/forge.go`
- `tools/desk/internal/deskkit/forge_gitlab.go`
- `tools/desk/cmd/verifyloop/briefscan.go`
- `tools/desk/cmd/fanoutloop/repair.go`
- tools/desk/internal/deskkit/witnessseam.go (planned)
- tools/desk/internal/deskkit/testdata/witnessv2/ (planned)
- statusgen/witnesswriter-mutations.json (planned)
- `plugins/assay/skills/verify-desk/SKILL.md`
- `docs/evidence-bundle.md`
- docs/witness-readers.md (planned, statusgen/36)
- changelog/statusgen-witness-v2-writers.md (planned)
- `statusgen/deliverybind.go`
- `statusgen/deliverybind_test.go`
- `statusgen/deliverybinding.go` (planned)
- `statusgen/deliverybinding_test.go` (planned)
- `ci/staged-workflows/delivery-binding.yml` (planned)
- `ci/staged-workflows/README.md`
- `ci/staged-workflows/declared-changes.json`
- `ci/staged-workflows/assay-statusgen.yml`
- `.github/workflows/assay-statusgen.yml` (maintainer promotion only)
- `ci/staged-workflows/verify-gate-close.yml`
- `.github/workflows/verify-gate-close.yml` (maintainer promotion only)
- `tools/desk/internal/deskkit/declaredscope.go`
- `tools/desk/internal/deskkit/declaredscope_test.go`
- `statusgen/consumerdelivery.go`
- `statusgen/consumerderived_test.go`
- `statusgen/verifyrows.go`
- `statusgen/protectedclosure.go`
- `statusgen/acceptancetransition.go`
- `statusgen/verifyclosure.go`
- `statusgen/verifyflip.go`
- `statusgen/lifecycle.go`
- `statusgen/autoflip.go`
- `statusgen/deliveryfiles.go`
- `spec/lifecycle-v1.md`
- `docs/protected-paths.md`
- `docs/contracts.md`
- `docs/consumer-delivery-checks.md`

facts (source and date in frontmatter):
- verifyrun writes the witness row as `| id | command | result | sha256:<output> | date | <runner> @ <commit-short>[+dirty|+unknown] (on-behalf-of) (source) |` from `treeSHA`; the identity before `@` is what the attribution reads use. The container runner (`--in-container`) is digest-pinned but passes a credential env-file and does not set `--network none`, so today no run is provably network-free.
- deskevidence writes verify-outcome records under `docs/streams/verify-outcomes/` in per-stream subdirectories with `wake_schema: verify-wake-v1`, a top-level `sha`, an `inputs` map (SHA-256 of the brief file, the tool tag) and `prs: [{merge_sha, number, repo}]`. deskkit's readers join records by `sha`; #3658 counts 95 of 379 such shas unreachable from main.
- `deskkit.Forge.GetPullRequest` returns head, state and mergeability for GitHub and GitLab, but no landed (merge or squash) commit.
- tools/desk is a separate Go module and cannot import statusgen's `package main`. statusgen/36 adds the seams: `statusgen witnessdigest --json` and the versioned `witness` field on `statusgen --coverage --json`.
- Desk tools and statusgen ship together in one release, so a version skew means an older release reading a newer record.

layering: statusgen's verifyrun writes v2 witness cells and records with digests from the `statusgen/evaluation` library. deskevidence writes v2 outcome records with digests obtained from `statusgen witnessdigest --json`. Every tools/desk reader judges through `statusgen --coverage --json` and keeps its own code to transport only. The forge-neutral `Forge` interface verifies a change-request binding before it is written (open, targets the default branch, contains the record and the brief) and resolves its landed commit, which is recorded as informational.

single-point-of-failure: the runner's network isolation decides whether a run is recorded `network: none`; a runner that claims isolation it does not have would mark an environment-dependent row as releasable. Behind it: (1) row 13 proves at runtime, with real docker, that a connection attempted from inside the hermetic container fails while the same probe succeeds without `--hermetic`, so the composed arguments are tested by their effect and not only by their text; (2) the row's own `+env` mark and statusgen/36's environment rule refuse such rows independently of the runner's claim. A forged `network: none` written by hand is out of scope by statusgen/36's trust assumption (staleness, not forgery).

design-fit:
  owner: statusgen verifyrun (witness writer) and tools/desk deskevidence (outcome-record writer), both through the statusgen/evaluation digest owner
  contract: "R-witness-schema (statusgen/36): the cell keeps the executing identity, and the record binds identity, outcome, acceptance digests, dirty paths and a forge-verified `cr` inside its id; verify-wake-v2 records: `schema: 2`, `cr`, the witness record ids, `informational.commit` in place of a top-level `sha`"
  retires: ["joining verify-outcome records by commit reachability", "the top-level `sha` as a join key for new records", "per-reader parsing of Runner cells in tools/desk"]
  weight: "flags +3 (`verifyrun --cr`, `verifyrun --bind-cr`, `verifyrun --hermetic`); one Forge read field (landed commit); one record schema value; no new verb, module or service"
  why-add: "The reader in statusgen/36 can only release what a writer records; without these writers every new record is still squash-fragile."
  reuse-check: "Reuses the digest-pinned harness runner, the Forge interface's existing GitHub and GitLab adapters, and statusgen/36's seams. Does not add a desk-side digest implementation."

## Human decision

New verification runs will record which change request delivered them and a digest of what each row read. A run is marked network-free only when it ran in the pinned container with networking switched off and no credentials passed in. The question is the default runner for the verifier.

Options:
1. Recommended: the verifier runs rows in the network-less container by default and on the host only when asked. Host runs are still recorded, and the release policy decided for the reader governs them.
2. The verifier keeps the host as its default and uses the container only when asked.
3. Hold the writers until the observed-read check exists.

Default if no answer: option 2 after 2026-11-03.

Under option 2 the writers record v2 and no runner default changes. Under statusgen/36's default policy, host runs then never release by digest, so the verifier must ask for the container to produce a releasable record.

## Read first

Read statusgen/36 in full, then `runVerifyrun`, `treeSHA` and the cell writer in `statusgen/verifyrun.go`, the identity reads in `statusgen/attribution.go` and `statusgen/verifiedrunneragree.go` that the cell must keep serving, `composeDockerArgs` in `statusgen/verifyincontainer.go`, the record writer in `tools/desk/cmd/deskevidence/outcomerecord.go`, the join in `tools/desk/internal/deskkit/verifyoutcomejoin.go`, and the `Forge` interface and `PullRequest` type in `tools/desk/internal/deskkit/forge.go`. If statusgen/36 has not merged, or its seams differ from its Interface contract, report NEEDS_CONTEXT.

## Ground rules

- Feature branch and draft PR only. Never push to main, merge, release or dispatch a workflow. Merge main in, never rebase.
- Stop at `implemented`. A different, non-implementing identity owns verification and Evidence.
- Fixture repositories and fake forges only; no network in tests.
- Never rewrite a verify-outcome record, witness record or Evidence row that is on the default branch. The only rewrite allowed is `--bind-cr` replacing a `pending` record and its cell on an unmerged Evidence branch. v1 records are read exactly as today.
- No tools/desk package computes a digest or parses a Runner cell; it calls the statusgen seams.
- statusgen/36's v1 guard binds the I-2 work in the amendment below: schema v1 is never loosened, every existing witness is judged exactly as today, and a change that releases any v1 witness that main refuses is a defect.
- FDV-SUBJECT is ruled approve (Fixed-delivery policy rulings, below), and version 5 is the contract amendment the earlier hold required. It reconciles this section, Review and the pre-mortem, and reaches the Verify table through row 11's mutation manifest without editing the table. The delivery-acceptance callers that I-2 names move from current main H to the admitted delivery D under the approved criteria A; health callers keep H. The cutover changes which revision delivery acceptance names, never how a v1 witness is compared with a given revision, so the v1 guard above still holds for the same explicit revision. A missing, ambiguous or forged binding still holds, as I-2 says.
- If anything is unclear or contradicts repo state, report NEEDS_CONTEXT. Do not guess.

## Interface contract

- **verifyrun.** Writes only v2 from this release on, and only after a self-check that the same binary's reader accepts the record it wrote (round trip). The cell is `<runner> @ [w2] cr:<id> rec:<record-id>` followed by the on-behalf-of and runner-source parentheticals, exactly as statusgen/36 specifies. `<runner>` is the same executing identity verifyrun writes in a v1 cell today, so the attribution, independence, verifier-floor and runner-agreement reads are unchanged. Per row it writes the full statusgen/36 record, with every field inside the id:
  - `runner` and `runner_source`, equal to the cell;
  - `result`, `exit`, `output_sha256` and `date`, equal to the witness row's own cells;
  - `command_sha256`, `expect_sha256` and `class_sha256` of the Verify row as the run read it, the Command text normalised as statusgen/36 specifies. The witness row's Command cell is written from the same Command text the run executed and digested, so statusgen/36's step 3 (`witness-command-cell-mismatch`) holds for every record verifyrun writes, and the round-trip self-check refuses one where it does not;
  - `informational.commit`, the full object id of the commit the run read (40 or 64 hex characters, never abbreviated; statusgen/36 reports any other form as an empty revision);
  - the input digests, computed by the library at the working tree it ran on (`git hash-object --stdin-paths`, so a dirty tree is hashed as read). A required path missing from that tree writes no passing witness: statusgen/36 refuses a recorded `absent`, so verifyrun exits could-not-run with `witness-input-absent: <path>` instead. Likewise a required path that is a symlink writes no passing witness (`witness-input-symlink: <path>`), because statusgen/36 refuses it: its blob id is the link text, which does not change when the target does. Under statusgen/36 Human decision option 4, every record is written at whole-tree scope with its `tree_digest`;
  - `dirty_paths`: every non-bookkeeping path modified, deleted or untracked when the row ran. verifyrun prints each one that lies outside the row's required set, because statusgen/36 refuses that record (`witness-dirty-outside-inputs`); the record is still written, so the refusal is visible rather than silent.
- **Inputs changed during the run.** verifyrun digests the required set immediately before and immediately after each row. If any digest differs, it writes no passing witness for that row and exits could-not-run with `witness-inputs-changed-during-run: <first path>`.
- **Change-request binding.** `--cr <id>` and `--bind-cr <id> --brief <path>` set `cr` only to a value verified through the deskkit `Forge` adapter (GitHub and GitLab): the change request is open, targets the default branch, its head contains the commit that added the record being bound, and its diff changes both that record and the citing brief. The identity verifyrun would write now must equal the record's `runner`, so only the identity that ran the row binds it. `--bind-cr` is refused on the default branch and for any record already reachable from the default branch. Because `cr` is inside the record id, binding writes a new record file and a new id, rewrites the matching `cr:pending rec:<old-id>` cells in that brief, removes the pending record, and changes nothing else. Without `--cr` the cell says `cr:pending`. When the forge cannot be read, or any check fails, the flag refuses with a named reason and writes nothing; it never writes an unverified value. statusgen/36's reader re-verifies the binding offline from the landing commit, so this is the first of two independent checks.
- **Hermetic container mode.** `--in-container --hermetic` adds `--network none`, passes no credential env-file, and binds the mounted repository's git config files read-only over the read-write work mount. Before starting, it reads that config with includes followed and refuses with `hermetic-config-credentials: <key>` (the key only, never its value) when it holds a `credential.*` key, an `http.extraheader` or URL-scoped `http.<url>.extraheader`, or a remote or `url.*` value with embedded userinfo. It refuses with `hermetic-config-include: <key>` when the config holds any `include.path` or `includeIf.*.path` key, because an included file is neither bound read-only nor covered by the bind. It records `runner_class: harness-container`, `network: none` and the image digest. Every other run records `network: available`. The no-credentials claim covers exactly these two sources, the credential env-file and the repository's git config; a secret in a working-tree file is outside it.
- **Outcome records.** deskevidence writes `wake_schema: verify-wake-v2` with `schema: 2`, `cr: {repo, id}` set by the same forge-verified rule as `--bind-cr` (else `pending`), the ids of the witness records it covers, the v2 digest fields from `statusgen witnessdigest --json`, and `informational: {commit, landed_commit}`. There is no top-level `sha`, so a v1-only reader cannot join a v2 record by commit and refuses it.
- **Change-request resolution (#3658).** `PullRequest` gains `LandedCommit` (GitHub merge-commit sha, GitLab `merge_commit_sha` or `squash_commit_sha`), filled by both adapters. It is informational and never a join key.
- **Desk readers.** verifyloop, fanoutloop, deskevidence and deskkit judge records and witnesses through `statusgen --coverage --json` and match records by `(cr, record-id)`. A missing or unknown `witness_schema_version` or record schema is a named could-not-check, never a pass.

## Task

### Fixed-delivery completion amendment — 2026-10-27

This is a planning amendment under [fixed-delivery
verification](../../proposals/fixed-delivery-verification/README.md), not runtime implementation or
activation. Preserve the original Verify table and Evidence. The changed fixed-subject,
historical-subject and row-reuse policy waited for its own authority decisions. Those are now
ruled (Fixed-delivery policy rulings, below); an older decision grants none of these changes.
Existing approved work retains its original contract.
At pickup, pin this brief/version, the controlling contracts, actual producer/consumer versions and
open PRs; adapt or hold only the affected slice. No new evaluator, record store, desk, tracer or
qualification stage is authorized.

**Owner: binding production and fixed-source execution/recording (I-1 and I-3).** Consume the
admitted-subject contract of the I-2 slice below; do not duplicate its evaluation. Reuse the existing delivering-PR
resolver and the binding design's protected annotated-ref store. Implement the already-designed
writer in the existing statusgen command owner and prepare its staged CI/configuration
documentation. No separate binding service or permission grant is part of this brief.

- Freeze prospective D only after the reviewed delivery lands, with exact parent, brief/acceptance
  version and attribution grounds. Walk past authoring, Evidence-only, partial or wrongly linked
  candidates using the shared resolver. For a real repair use an explicitly attributed successor
  delivery/version; never move the original immutable binding or call repaired code the old D.
  Writer and custody are ruled (Delivery-binding rulings, below). Any correction policy beyond
  the successor rule above stays an affected hold, not a guessed convention. - Own the historical binding-production path as well: replay eligible first-parent
  delivery boundaries chronologically, corroborate original reviewed provenance and account for
  partial/multi-PR delivery. Neither today's newest match nor the oldest mere mention suffices.
  Missing past reviewed provenance or multiple plausible subjects requires the existing independent
  review/decision route. /38 consumes this path; it must not invent another binder. - Execute
  approved A against isolated D using the existing runner, then record real W and admitted
  conditions at E through the existing Evidence/outcome writers. Current tools may control
  execution; never overlay current product/test source onto D. Support approved criteria amendments
  newer than D without falsely naming the amendment as execution source, and retain
  execution/admission provenance after approval. - Finish authoritative invocation consistency in
  the existing CI/staged owners, including verifier identity binding and canonical brief/root
  resolution (issues 4596/4246). Coordinate the existing PR 4371 rather than duplicate its
  correction. Source staging does not activate workflows or change writer permissions. Preserve all
  unrelated staged differences and existing offline contracts. - Finish declared-scope/outcome
  compatibility in the existing deskkit grammar (3697/3708/4199), without treating implementation
  `files:` as a complete test-input manifest. Make the existing outcome-record dry run validate/plan
  without a write (4554). /31 owns uncertain metadata disposition; /47 consumes the resulting
  truthful/idempotent writer behavior. - Extend existing writer/runner and cross-module fixtures:
  independently bind D, execute at D, record at later E, advance H, and read the same acceptance
  through the I-2 evaluator below. A forged source, unauthorized writer, contradictory marker, partial delivery, lost
  approval or dry run attempting an effect must fail before effects. Record no historical witness
  invented from counts. Complete the existing v2 writer duties below; this amendment adds no witness
  schema beyond that already planned.

**Owner: binding admission and the common acceptance evaluator (I-2), re-homed from statusgen/36.**
statusgen/36's reader was delivered by PR 4409 (merged 2026-10-28) under its original contract, so
this slice is owed here and /36 is not reopened. Extend the existing `statusgen/evaluation` owner
that /36 delivered and its statusgen adapters; do not add a second evaluator. In delivery
acceptance, the existing explicit revision R means independently admitted delivery D; approved
original/amended criteria A, actual execution W, recording E and current main H remain distinct.
Health callers retain H. Do not reinterpret the v2 record's delivering change request as D: that
request can deliver the Evidence record rather than the product.

- Admit the binding produced above using the existing delivery resolver, protected-table
  coordinates, git graph and approved custody contract. Missing, ambiguous, conflicting, untrusted
  or locally forged bindings hold; no convenient W or newest follow-up may be selected as D. Return
  typed inputs through the existing coverage seam, not another verdict owner. - Own consumer
  checker/range-lint integration for the previously designed symbolic binding. Keep the exact
  first-parent range, declared-route evaluation, nonzero corroboration and unchecked judgments. A
  bare historical row changes effective subject. FDV-HISTORY approves that compatibility policy
  (rulings below): the row's unscoped consumer command is rerun on the admitted subject. An
  empty-diff exit zero cannot become delivery coverage. - Route coverage, auto-flip, reconciliation,
  protected closure/transition audit and all witness-reading callers through admitted D/A and the
  same observation selection. Within one D/A/condition context the last applicable result wins,
  including FAIL or could-not-run; later H health observations cannot replace D proof. Do not search
  backward for a convenient pass. - Own the canonical lifecycle and protected-acceptance policy
  update: compare witness applicability to D, and after an approved command amendment retain
  unchanged applicable rows while requiring fresh proof for affected rows. Replace the
  old full-table/descendant-source requirement as FDV-REUSE authorizes (rulings below). Keep the shared resolver's
  amendment limits as statusgen/40 defines them (chained links, each approved, and the
  per-row column rules), exact approval, independent actor/admission and human gates. - Extend the existing
  reader/caller fixture suites with a wrong delivery, forged binding, changed parent, changed A,
  same-context later failure, unrelated H/E advance and agreement among real callers. Test
  unchanged v1 behavior for the SAME explicit revision; do not confuse a later authorized subject
  cutover with weakening its comparison algorithm.
- Acceptance route, without editing the Verify table: add the I-2 mutants to Task item 6's planned
  `statusgen/witnesswriter-mutations.json` (accept a wrong delivery as D, admit a forged or locally
  created binding, ignore a changed parent, ignore a changed A, let an earlier pass win over a
  same-context later failure or could-not-run, let an unrelated H or E advance replace D proof,
  route one real caller around admitted D/A, judge a v1 claim differently for the same explicit
  revision, and the fixed-delivery policy mutants listed under the rulings below), each caught by a named test in the statusgen module. Verify row 11 runs `muhar` over
  that manifest: its baseline run executes those named tests on pristine source, and every mutant
  must be caught, so this brief cannot reach `verified` with I-2 absent. Row 15's consumers check
  corroborates the I-2 paths in `consumers:`.

### Delivery-binding rulings — 2026-12-09

The three decisions that the [delivery-binding
design](../build-less-brittle/design-delivery-binding.md#decisions-owed) puts before I-1 to I-3
are ruled, each option a. This brief was amended before they were ruled. They settle the
following.

- **D1, approval semantics.** Ruling:
  https://github.com/medici-finance/assay/issues/4380#issuecomment-7559924424
  A new row whose Command reads `--delivery bound` counts as a complete, unchanged original
  obligation once a merge-time binding fixes what it names. This holds for new rows only.
- **D2, binding writer and store.** Ruling:
  https://github.com/medici-finance/assay/issues/4381#issuecomment-6528600579
  The main-branch CI workflow identity writes annotated delivery-binding tags in a reserved
  namespace. A tag ruleset allows creation by that identity only and blocks update and deletion.
- **D3, existing bare-form rows.** Ruling:
  https://github.com/medici-finance/assay/issues/4380#issuecomment-7560992903
  The evaluation of existing rows is unchanged. A binding affects only rows that name it.

What this changes here:

- I-1 and I-3 no longer wait on writer or custody. I-1 writes bindings in the D2 shape, and I-3
  stages the CI job and documents the tag ruleset for it. Because the ruleset blocks update and
  deletion, a repair is the attributed successor binding named above, never a moved tag.
  Activating the job and the ruleset stays the maintainer's.
- I-2 accepts `--delivery bound` on new rows as an unchanged original obligation (D1). It leaves
  the evaluation of every existing bare-form row unchanged (D3). Under D3 option a, I-2 does not
  change the derived-path behaviour that build-less-brittle/14's Verify rows 4 and 5 pin, so the
  design record's ordering note does not hold I-2.
- I-1 extends the existing `statusgen delivery-bind --dry-run` in `statusgen/deliverybind.go`
  (#7877). That command already plans one binding. It attributes the delivery by the PR body,
  requires reviewer approval at the merged head, checks the first parent and the overlap with the
  declared files, and writes no ref. I-1 adds the write path to that command and adds no verb.
  The design record's "new binder verb" is read as this extension.

These rulings do not settle the fixed-subject, historical-subject and row-reuse policy in the
amendment above, or the FDV-SUBJECT hold that Ground rules carried. Those are separate
decisions, ruled in the next section. The D1 and D3 replies keep only their original questions.
The Verify table and Evidence are unchanged.

### Fixed-delivery policy rulings — 2026-12-09

The maintainer approved the three fixed-delivery decisions that the amendment above waited on,
one reply line each, in an unedited comment:
https://github.com/medici-finance/assay/issues/4380#issuecomment-7563265350

The request those lines answer states each option's policy change:
https://github.com/medici-finance/assay/issues/4380#issuecomment-7181235866

- **FDV-SUBJECT-20261125: approve.** Delivery acceptance and the `verified` to `done`
  transition use the authenticated delivery D and the exact approved criteria A, while CI keeps
  checking current main H. The resolver identifies D independently of any test result, and
  execution W and recording E stay separate from D. I-2 applies it in two documents, in the same
  change as the callers that enforce it:
  - `spec/lifecycle-v1.md`, evidence coverage: for delivery acceptance, the item's revision is
    the admitted D under approved A, not the checked-out revision (on the model-lane flip, the
    main tip). How a witness's applicability is compared with a revision does not change; it is
    compared with D.
  - `docs/contracts.md`, S-evidence-coverage: "valid at the item's revision" means, for
    delivery acceptance, valid at the admitted D under approved A. The owner is unchanged and
    receives D as its explicit revision.
- **FDV-HISTORY-20261125: approve.** Review and verification may bind open historical work to
  its original delivery through a bounded chronological replay of eligible first-parent
  boundaries and independently corroborated review context. This is I-1's historical
  binding-production path, and the historical classes in the proposal apply. An unscoped
  consumer command is rerun on the admitted subject; a binding never re-credits an earlier
  result. More than one plausible delivery, a wrong explicit range, unprovable provenance or a
  changed obligation still takes the existing amendment or repair path. Completed records are
  preserved. This changes no row's Command text, and D3 keeps its original question.
  statusgen/38 keeps the compatibility assessment and backfill it owns.
- **FDV-REUSE-20261125: approve.** After an approved acceptance transition, only affected or
  unproven rows need fresh evidence, and execution against the admitted D counts even when D
  predates the amendment. I-2 applies it in two documents and the shared audit, in one change:
  - `docs/protected-paths.md`: each rule that every original row needs a fresh witness at or
    after the amendment becomes this rule. A retained row keeps evidence only if that evidence
    independently applies to D and A. An affected or unproven row needs a fresh result whose
    execution follows the exact human approval of the changed criteria and which records its
    actual execution revision. A later applicable failure holds credit.
  - `docs/contracts.md`, R-original-table-closure: its "every original witness" freshness
    requirement becomes the same rule.
  - The shared transition audit in `statusgen/acceptancetransition.go` stops requiring each
    original row's execution revision to descend from the amendment. It proves execution after
    approval from recorded execution provenance instead, because D may predate the amendment.

  The allowed amendment scope does not change, including the exact approval that a combined
  Command and Expect correction needs under statusgen/40. Every other identity, environment,
  admission and closure gate stays.

What this changes here:

- The FDV-SUBJECT hold in Ground rules is lifted.
- The I-2 acceptance route adds these mutants to the planned
  `statusgen/witnesswriter-mutations.json`, each caught by a named test in the statusgen module, so
  that Verify row 11 reaches them: evaluate a health caller at D instead of H; credit an affected
  row without a fresh result; credit a retained row whose evidence does not apply to D and A;
  credit a rerun whose execution precedes the exact approval of the changed criteria; bind
  historical work that has more than one plausible delivery; and credit a bare historical
  consumer row with a result not rerun on the admitted subject.
- The three policy documents change in I-2's implementation, together with the code that
  enforces them. This amendment edits none of them, so none describes behaviour the tools do not
  have yet.

What these rulings do not settle: any correction policy beyond the successor rule in I-1, the
activation of the binding job and its tag ruleset (the maintainer's), and the default-runner
Human decision above. The Verify table and Evidence are unchanged.

### Existing task obligations

1. Implement the v2 writer (identity in cell and record, outcome fields, acceptance digests, `dirty_paths`, before-and-after input digests), the forge-verified `--cr` and `--bind-cr`, and `--hermetic` in statusgen, using only the library from statusgen/36 and the deskkit `Forge` adapters through a statusgen-side interface that tests replace with a fake forge.
2. Add `LandedCommit` to `PullRequest` and fill it in the GitHub and GitLab adapters.
3. Switch deskevidence's record writer to verify-wake-v2 and add `witnessseam.go` in deskkit as the only caller of the statusgen seams.
4. Move the readers named in `consumers:` to the seam, keeping v1 behaviour unchanged. Update `docs/witness-readers.md` (planned) dispositions.
5. Update `plugins/assay/skills/verify-desk/SKILL.md` and `docs/evidence-bundle.md` to describe v2 recording and `--bind-cr`.
6. Write `statusgen/witnesswriter-mutations.json`: a failing control, and mutants that drop `--network none`, keep the env-file, drop the read-only git config bind, skip the git config credential check, skip the git config include refusal, write a passing witness for a symlink input, hash the committed tree instead of the working tree, skip the round-trip self-check, write a top-level `sha`, write the runner class in place of the identity in the cell, omit `runner` from the record, omit the outcome fields, digest a Command text other than the one written in the witness row's Command cell, omit `dirty_paths`, skip the after-run digest, bind `cr` without the forge check, and bind under an identity other than the record's `runner`. Each must be caught by a named test.
7. Add changelog/statusgen-witness-v2-writers.md. Replace each `follow-up statusgen/37` entry in `consumers:` with `fixed-here` in the same change.

## Verify

Named tests, fixtures and the mutation manifest are planned deliverables. A missing selector is a failure.


## Pre-mortem and detection

- verifyrun writes v2 before a reader that understands it ships. Prevented by `depends: statusgen/36` and caught by row 1's round-trip self-check.
- The writer hashes the committed tree while the row read edited files. Caught by row 2.
- A run claims `network: none` but had network or credentials. Caught at runtime by row 13 (a real connection attempt from inside the container fails, with a control that connects, and the git config is not writable) and at argument level by row 3, which also refuses a git config holding credentials. A secret in a working-tree file is outside the claim and not caught; statusgen/36's environment rule refuses `+env` rows regardless.
- The writer drops the executing identity from the cell or the record, so an implementer's run counts as independent. Caught by row 1 and its mutants, and by statusgen/36 row 16.
- A row edits its own inputs and the after-state is recorded as what was read. Caught by row 14.
- A dirty edit outside the declared inputs is invisible. Caught by row 2 and statusgen/36's `witness-dirty-outside-inputs`.
- `--bind-cr` writes an unverified change request, binds under another identity, alters digests, runs after landing, or rebinds an already bound witness. Caught by row 4; statusgen/36's offline landing-commit check refuses an unverified binding independently.
- The squash flow still fails end to end because one piece consults the commit. Caught by row 5.
- A new record still keys on `sha`, so #3658 recurs. Caught by row 6.
- Change-request resolution works on one forge only. Caught by row 7.
- A desk reader keeps its own interpretation, or treats an unknown version as a pass. Caught by rows 8 (all four reader packages) and 9.
- An older desk release counts a v2 record as a pass. Caught by row 10.
- A guard can never fire. Caught by row 11.
- The fixed-subject cutover changes the v1 comparison instead of the subject, or moves a health caller to D. Caught by the I-2 mutants under row 11.
- Row reuse credits a retained row whose evidence does not apply to D and A, or an affected row without a fresh result after the exact approval. Caught by the FDV-REUSE mutants under row 11.
- A historical binding picks one of several plausible deliveries. Caught by the FDV-HISTORY mutant under row 11.
- A policy document changes ahead of, or without, the code that enforces it. Caught by review.

## Evidence

<!-- Independent verifier records the subject revision, environment, command, exit, named result and date. This authoring change executes no implementation check. -->

## Review

Gate: human. The reviewer answers which single control stands between a run with network access and a `network: none` record, and whether row 13 (runtime) or statusgen/36's environment rule proves the lower layer refuses with the upper one bypassed. Reject any of these:
- a tools/desk digest or Runner-cell parser;
- a v2 record with a top-level `sha` used as a join key;
- a writer that can emit a schema its own reader rejects;
- a v1 record or Evidence row rewritten, or any record rewritten once it is on the default branch;
- a cell or record without the executing identity;
- a `cr` written without forge verification, or bound by an identity other than the record's `runner`;
- a hermetic claim proven only by argument inspection.
- a hermetic run whose git config is writable inside the container, holds credentials, or includes another file;
- a passing witness written for a required path missing from the working tree;
- a delivery-acceptance caller still evaluated at H, or a health caller moved to D;
- a change to `spec/lifecycle-v1.md`, `docs/contracts.md` or `docs/protected-paths.md` that lands without the code that enforces it, or the reverse;
- a retained row credited without evidence that applies to D and A, or an affected row credited without a fresh run after the exact approval;
- a historical binding chosen among several plausible deliveries without the existing review route.
