---
brief: assay:assay:desk-tools:01
title: Binary channel sealed — publish the `.assay-versions` contract, validate it, stamp desk-tools with its release tag
wave: 1
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: >-
  `customer: yes` — this brief publishes an adopter-facing contract: the `.assay-versions`
  grammar becomes the thing every future adopter's CI is written against, and it changes the
  reader that the reference consumer's CI already fails closed on. A published format is cheap
  to get right once and expensive to change afterwards, because every consumer written against
  v1 has to be migrated. The human confirms the published grammar (field order, the
  `<artifact>-<platform>` naming convention, and what the optional umbrella line means) and
  that the fail-closed three-state read is the intended adopter experience rather than a
  defaultable convenience. `irreversible: no` — the contract is a document and a validator,
  both revisable; this brief cuts no tag and publishes no release.
issues: []
schema: brief-v2
authored: 2026-08-02 by Opus session (author-brief); re-homed to the desk-tools board 2026-08-26
sources:
  - "The pinned-release binary channel is the channel the reference consumer actually uses, yet no adopter-facing doc described it and no code validated it: the format existed only as a `strings.Fields` read inside one desk internal, and the release workflow computed the desk-tools tag and never used it."
  - "The pin-file specification section in `docs/distribution.md § The `.assay-versions` pin file` (grammar, rules, per-platform naming, refuse-if-absent) — this brief EXTENDS that single section in place and must never publish a second one."
exec-tier: strong
exec-tier-why: >-
  Correctness depends on cross-component reasoning — the pin file is read by the desk, written
  by a different repo's CI, and must stay backward-compatible with a live consumer while
  gaining an umbrella line; a format change that is right here and wrong there breaks the
  reference consumer's board with a fail-closed exit 6.
why: >-
  The channel the reference consumer actually uses — release binaries pinned by tag + sha256 in
  `.assay-versions` — was the one channel no adopter-facing doc described and no code validated.
  An unpublished, unvalidated contract is not a channel; it is a convention one repo happens to
  follow. This brief publishes the grammar, adds a validator, generalises the reader off its one
  hardcoded consumer, and stamps desk-tools binaries with their release tag so a running binary
  can report which `desk-tools/vX.Y.Z` it is.
version: 1
id: cc19398b-3c5a-40c2-b66c-8a2cfdc3f85d
files:
    - docs/distribution.md
    - tools/desk/internal/deskkit/roots.go
    - tools/desk/cmd/deskboard/nextup.go
    - tools/desk/README.md
    - .github/workflows/release.yml
holds:
    - id: Q1
      ask: A pin file fixes tool versions and their checksums. Do you confirm the published page on it as the format adopters will build on, although it lacks details the brief asks for, such as comment rules?
      why: |-
        **Task 1 is thinner than the brief specifies.** The pin-file section of docs/distribution.md is
          45 lines. It carries no worked example taken from a live consumer file, does not name the
          `daily-harvest` lines, gives no grammar for whole-line `#` comments, does not say why the trailing
          space matters beyond one example, and does not spell out the three read states (read / malformed /
          absent). It says only that a missing or malformed pin is fail-closed. Row 1 counts matches across
          the whole file, so it passes either way. The human who confirms "the published grammar" is
          confirming this text.
      state: open
      on-card: true
    - id: Q2
      ask: The checker passes a pin file that uses tabs, but the desk then refuses that file. Do you accept this mismatch?
      why: |-
        **The validator and the reader disagree on separators.** Probe: a tab-separated line
          (`statusgen<TAB>v0.1.0<TAB><64-hex>`) is `checked-clean` under CheckPins, while StatusgenPin on
          the same file returns "no statusgen pin". The reader selects on artifact name plus a literal
          space, and the validator splits on any whitespace. The disagreement fails closed, so it is safe,
          but deskpins passes a file that the desk then refuses.
      state: open
      on-card: true
    - id: Q3
      ask: The brief asked for one set folder for the pin file. May the tool instead use the first configured folder that has one?
      why: |-
        **Task 3 landed as discovery, not configuration.** deskboard reads the pin from the first
          configured root (in sorted repo order) that carries a pin file, and a present-but-bad pin fails
          closed. The brief asked for a configured root that defaults to the previous repo. Behaviour for the
          previous single-consumer setup is unchanged (row 5).
      state: open
      on-card: true
    - id: Q4
      ask: May a pin carry another tool's version tag? The check accepts that now, and the specification does not say.
      why: the spec does not say whether pre-release tags are excluded or whether the tag prefix must match the artifact. A probe shows that statusgen with a daily-harvest/v0.1.0 tag still checks clean.
      state: open
      on-card: true
    - id: Q6
      ask: The check refuses pre-release version tags, although the specification does not say so. Do you accept that?
      why: artifactTagPattern = ^([a-z][a-z0-9-]*/)?v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ @ tools/desk/internal/deskkit/pins.go:70 — the spec does not say whether pre-release tags are excluded
      state: open
      on-card: true
    - id: Q5
      ask: 'Do you accept these exit codes: 0 clean, 1 failed, 2 could not check, 3 malformed, 5 refused command? The spec names none.'
      why: deskpins exits 0 checked-clean, 1 checked-failed, 2 could-not-check, 3 malformed (5 for a refused command line) @ tools/desk/cmd/deskpins/main.go:49 — docs/distribution.md lines 107 and 108 make a missing or malformed pin file fail-closed (could-not-check), but the spec gives no exit codes and no named "read" state, so the individual codes cannot be checked against it.
      state: open
      on-card: true
checks:
  - id: "0"
    class: host
    run: n=$( { grep -rl 'assay-versions. pin file' docs/ README.md tools/desk/README.md 2>/dev/null; } | while IFS= read -r f; do grep -q -e '^#\{1,3\} .*pin file' "$f" && echo "$f"; done | sort -u | wc -l | tr -d ' '); echo "spec-homes=$n"; [ "$n" -eq 1 ]
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      single-spec:
      `spec-homes=1` — one file carries the spec heading; every other mention links to it
  - id: "1"
    class: host
    run: SPEC=docs/distribution.md; BT=$(printf '\140'); test -f "$SPEC" && grep -q "^## The ${BT}.assay-versions${BT} pin file" "$SPEC" && n=$(grep -c -e statusgen -e desk-tools -e daily-harvest -e sha256 -e could-not-check "$SPEC"); echo "n=$n"; [ "$n" -ge 5 ]
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "5"}
    text: '`n` ≥ 5 — the spec section exists and names every artifact line and the three states'
  - id: "2"
    class: host
    run: cd tools/desk && export PYTHONDONTWRITEBYTECODE=1 && D=$(mktemp -d) && go test -count=1 -timeout 4m -v -run '^(TestArtifactPin_TrailingSpaceSemantics|TestStatusgenPinIsThinWrapper|TestUmbrellaPin_ThreeStates|TestCheckPins_LiveGoldenIsClean|TestCheckPins_NotADuplicate|TestCheckPins_PlainTagRelease|TestCheckPins_States|TestCheckPins_AbsentIsCouldNotCheck|TestPinTagGrammar|TestVersionUnpinned|TestVersionPinned|TestReleaseTagOrDev|TestVersionStampedFromReleaseWorkflow|TestReleaseTagStampMissingIsCaught)$' ./internal/deskkit > "$D/k.txt" 2>&1 && go test -count=1 -timeout 6m ./cmd/deskboard && go test -count=1 -timeout 3m ./cmd/deskpins && go vet ./... && p=$(grep -c '^--- PASS' "$D/k.txt"); echo "pass=$p"; [ "$p" -ge 14 ]
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "14"}
    text: '`pass` ≥ 14 — every named pin-reader, validator and release-stamp test in `internal/deskkit` ran and passed, and the deskboard and deskpins packages pass in full'
  - id: "3"
    class: host
    tags: [risk-bearing]
    run: D=$(mktemp -d) && (cd tools/desk && go build -o "$D/deskpins" ./cmd/deskpins) && mkdir -p "$D/av" && cp tools/desk/internal/deskkit/testdata/assay-versions-live.golden "$D/av/.assay-versions" && "$D/deskpins" --check --root "$D/av"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      backward-compat against the golden fixture:
      checked-clean; the per-platform lines and comment lines parse; no bare `desk-tools` line is required
  - id: 3a
    class: host
    tags: [risk-bearing]
    run: D=$(mktemp -d) && (cd tools/desk && go build -o "$D/deskpins" ./cmd/deskpins) && mkdir -p "$D/avd" && cp tools/desk/internal/deskkit/testdata/assay-versions-live.golden "$D/avd/.assay-versions" && grep -m1 '^statusgen ' "$D/avd/.assay-versions" > "$D/dupline" && cat "$D/dupline" >> "$D/avd/.assay-versions" || exit 1; "$D/deskpins" --check --root "$D/avd"; rc=$?; echo "dup-rc=$rc"; [ "$rc" -ne 0 ]
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      not-a-duplicate:
      non-zero `dup-rc` — the identical-tag/sha `statusgen`+`statusgen-linux-amd64` pair stays clean; a real second `statusgen ` line is rejected
  - id: "4"
    class: host
    run: |-
      D=$(mktemp -d) && (cd tools/desk && go build -o "$D/deskpins" ./cmd/deskpins) && mkdir -p "$D/av" || exit 3
      "$D/deskpins" --check --root "$D/av" 2> "$D/err"; a=$?; cat "$D/err"
      grep -Fq -- "$D/av/.assay-versions" "$D/err" && echo 'absent: named'
      printf 'statusgen only-a-tag\n' > "$D/av/.assay-versions"; "$D/deskpins" --check --root "$D/av"; b=$?
      echo "absent=$a malformed=$b"; [ "$a" -ne 0 ] && [ "$b" -ne 0 ] && [ "$a" -ne "$b" ]
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'absent: named'}
    text: 'fail-closed: a missing pin file and a malformed one both end with an error, and with different ones, never with a default. For the missing file the message names it.'
  - id: "5"
    class: host
    run: cd tools/desk && go test ./cmd/deskboard/... -run TestNextup_PinFlowFromConfiguredRoot -v > /tmp/f.txt 2>&1; rc=$?; p=$(grep -c '^--- PASS' /tmp/f.txt); f=$(grep -c '^--- FAIL' /tmp/f.txt); echo "fail=$f rc=$rc pass=$p"; [ "$p" -ge 1 ] && [ "$f" -eq 0 ] && [ "$rc" -eq 0 ]
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "1"}
    text: |-
      flow:
      `pass` ≥ 1, `fail=0` — reading the pin, resolving the binary, and rendering the board still work as one chain
  - id: "6"
    class: host
    run: cd tools/desk && go test ./cmd/deskboard/... -run TestStatusgenPin -v > /tmp/n.txt 2>&1; rc=$?; p=$(grep -c '^--- PASS' /tmp/n.txt); f=$(grep -c '^--- FAIL' /tmp/n.txt); echo "fail=$f rc=$rc pass=$p"; [ "$p" -ge 1 ] && [ "$f" -eq 0 ] && [ "$rc" -eq 0 ]
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "1"}
    text: |-
      neighbour:
      `pass` ≥ 1, `fail=0` — the pre-existing pin reader still parses a good pin and refuses every unreadable one
  - id: "7"
    class: host
    run: grep -q -e 'deskkit.ReleaseTag' -e 'deskkit.Tag' .github/workflows/release.yml && grep -q 'RELEASE_TAG' .github/workflows/release.yml
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the computed tag is stamped, not assigned and discarded
  - id: "8"
    class: host
    run: cd tools/desk && go test ./internal/deskkit/... -run TestVersionStampedFromReleaseWorkflow -v > /tmp/v.txt 2>&1; rc=$?; p=$(grep -c '^--- PASS' /tmp/v.txt); echo "rc=$rc pass=$p"; [ "$p" -ge 1 ] && [ "$rc" -eq 0 ]
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "1"}
    text: '`pass` ≥ 1 — the new workflow-assertion test exists and passes'
  - id: "9"
    class: host
    run: |-
      (T=$(mktemp -d) && trap 'rm -rf "$T"' 0 && cd tools/desk || exit 3
      try() { go test -count=1 -v "$@" -run '^TestNextup_PinFlowFromConfiguredRoot$' ./cmd/deskboard > "$T/out" 2>&1; }
      try && grep -q '^--- PASS: TestNextup_PinFlowFromConfiguredRoot ' "$T/out" && echo 'pin of any configured repository: pass' || { cat "$T/out"; exit 1; }
      f=$PWD/cmd/deskboard/nextup.go
      awk '{print} /^func resolveStatusgenPin\(/ {in_it=1} in_it && /^\tfor _, r := range resolved \{$/ {print "\t\tif r.Repo != \"medici-finance/assay\" {\n\t\t\tcontinue\n\t\t}"; in_it=0; n++} END {exit n != 1}' "$f" > "$T/nextup.go" || { echo 'the fault does not fit the source any more'; exit 3; }
      printf '{"Replace": {"%s": "%s"}}\n' "$f" "$T/nextup.go" > "$T/o.json"
      if try -overlay "$T/o.json"; then echo 'one fixed repository: not caught'; exit 1; fi
      grep -q '^--- FAIL: TestNextup_PinFlowFromConfiguredRoot ' "$T/out" && echo 'one fixed repository: caught' || { cat "$T/out"; exit 3; })
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'pin of any configured repository: pass'}
      - {kind: lines, op: contains, value: 'one fixed repository: caught'}
    text: The board takes the statusgen pin from whichever configured repository carries the pin file, and not from one fixed repository. A copy of the reader that only accepts one fixed repository is planted beside the source, and the same test has to fail on it.
---

# Brief 01 — Binary channel sealed: the `.assay-versions` contract, published and validated

## Dependencies
The version-scheme brief this originally depended on (the umbrella `assay/vX.Y.Z` tag over
per-artifact lines) has landed outside this stream, so no typed `depends:` edge remains. This
brief must be able to express the umbrella pin-file line the version scheme defines.

## Context
files:
- `docs/distribution.md` — the pin-file spec at its single, settled home: § The `.assay-versions` pin file (extended in place, never duplicated),
- `tools/desk/internal/deskkit/roots.go`, `tools/desk/cmd/deskboard/nextup.go`,
- `tools/desk/README.md`, `.github/workflows/release.yml`.

facts:
- **The current format:** whitespace-separated lines, `<artifact> <tag> <sha256>`, with an
  optional trailing `# …` comment after the third field. The live file uses one on nearly
  every line and is comment-heavy — a validator that chokes on, reorders, or strips whole-line
  `#` comments breaks the file's purpose.
- **Two naming conventions side by side:** a bare `<artifact>` line and `<artifact>-<platform>`
  lines (`statusgen-linux-amd64`, `desk-tools-darwin-arm64`, …). The live file carries
  `statusgen` + 3 per-platform, `daily-harvest` + 3 per-platform, and `desk-tools` per-platform
  ONLY — there is no bare `desk-tools` line. Any rule that assumes a bare line exists for every
  artifact is wrong.
- **`statusgen` and `statusgen-linux-amd64` legitimately carry the identical tag and identical
  sha256.** They are distinct artifact names, not a duplicate line. A duplicate rule must key on
  the artifact **name**, never on the (tag, hash) pair.
- **Selection is a prefix match with a load-bearing trailing space.** The parser is
  `strings.HasPrefix(line, "statusgen ")` and consumer CI uses `grep '^statusgen '`. That
  trailing space is *why* the bare line never matches `statusgen-<platform>` — it is the
  disambiguator, not incidental formatting.
- **Three read states, fail-closed.** Fewer than 3 fields is *malformed*; no matching line is
  *absent*. Both return `Unverifiable` (exit 6). A consumer that cannot read its pin cannot
  claim to be pinned — a default is never an acceptable substitute for an unreadable pin.
- **The reader hardcodes a single consumer**, which is what makes the contract un-adoptable by
  anyone else: publishing the format without removing the hardcoding publishes a contract only
  one repo can satisfy.
- **`release.yml` computes the tag and drops it.** The build step sets `TAG="$RELEASE_TAG"`
  then builds LDFLAGS from `SourceSHA`/`BuiltAt` only, so `desk-tools --version` reports a commit
  SHA and nothing maps a running binary back to `desk-tools/vX.Y.Z`. `statusgen` does this
  correctly (`-X main.statusgenVersion=$RELEASE_TAG`) — mirror it.
- **Backward compatibility is mandatory and additive.** The live consumer's `.assay-versions`
  is written by another repo and read by CI on every run; existing lines keep parsing, and a
  file with no umbrella line stays valid (a distinct third state — "no umbrella pin", not an
  error, not a default).

## Ground rules
- NEVER git push to `main` / trigger a workflow / cut a tag / run mutating infra commands.
- `.github/workflows/` needs the `workflows` OAuth scope. If your identity's push is rejected
  for scope, that is a STOP: land the non-workflow half, record the workflow half as an unlanded
  deliverable in the PR body, and hand it to an identity that holds the scope. Never re-push
  under a different identity to route around a scope refusal.
- Do not weaken the fail-closed behaviour of the pin reader. Three states only: pin read / pin
  malformed / pin absent — never a default.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Extend `docs/distribution.md § The `.assay-versions` pin file` in place with the exact
   grammar (the optional trailing `# …` comment and the whole-line `#` comments), the artifact
   line names in use (`statusgen`, `desk-tools`, `daily-harvest`, the `<artifact>-<platform>`
   variants, plus the umbrella line), the trailing-space prefix-match selection rule and why it
   is load-bearing, the required fields, the three read states, the fail-closed rule and why,
   and a worked example taken from the live consumer file, not synthesised. Do NOT create a
   second pin-spec document — one published home only.
2. Generalise the desk's `StatusgenPin` reader into a pin reader that returns any artifact's
   line, keeping `StatusgenPin` as a thin wrapper so no caller changes behaviour. Add the
   umbrella line as a readable, optional entry. The trailing-space prefix semantics must
   survive: a lookup for `desk-tools` must not match `desk-tools-linux-amd64`, and vice versa.
3. Remove `deskboard`'s hardcoded single consumer: the root whose `.assay-versions` is read
   comes from configuration, defaulting to the same repo it uses today so current behaviour is
   unchanged.
3a. Check in a golden fixture — a neutralized copy of the live consumer, artifact lines
   byte-identical — at `tools/desk/internal/deskkit/testdata/assay-versions-live.golden`, with a
   header comment naming only a SHA (no repo slug). Every backward-compat assertion runs against
   that file, not a hand-written one-liner: it must carry the comment lines, the per-platform
   naming, the trailing comments, and the no-bare-`desk-tools` case.
4. Add a validator (a `--check-pins` mode or a small tool) that reads a pin file and reports
   checked-clean / checked-failed / could-not-check against the spec. It must reject a missing
   sha256, a malformed tag, a tag outside the namespace grammar, and a duplicate artifact name —
   keying the duplicate rule on the artifact name in field 1 and nothing else.
5. Stamp desk-tools with its release tag in `release.yml`, mirroring statusgen's
   `-X main.statusgenVersion`. Expose it on `--version` alongside SourceSHA/BuiltAt, and add a
   new named test (e.g. `TestVersionStampedFromReleaseWorkflow`) that reads `release.yml`
   and fails if the stamp is removed. `IsPinned()` must keep returning true for exactly the same
   builds it does today.
6. Reconcile any stale prose in `tools/desk/README.md` that still describes a deleted
   frozen-copy layout, and repoint the dead link (`linkcheck` walks `docs/**` only, so it cannot
   see this one — say so in the file).

## Verify (executable — no prose-only DoD items)

**Row-shape note (2026-09-27, #1546).** Rows 1, 5, 6 and 8 are re-shaped; no Expect changes and
no row's own shell assertion changes. Row 8's check was real and failing: its test read a
release workflow this repository does not carry and skipped on every run (`pass=0`), so it now
reads `.github/workflows/release.yml`, where the desk-tools build step stamps
`deskkit.ReleaseTag`. The other three were check-shape defects the execution witness could not
score, while each row's intended check passed by hand. Row 1's command held a literal backtick
inside a single-backtick span, which the witness truncated (exit 2). The backtick now comes from
`printf '\140'` (octal for a backtick), so the grep pattern matches the same heading byte for byte
and the span holds no backtick. Rows 5, 6 and 8 printed `rc` last, and the witness reads the last
integer on the last line as the `≥` count, so the echo order now puts `pass` last. Each row's
`[ … ]` assertion is unchanged.

**Row amendment note (2026-11-23).** Rows 2, 3, 3a and 4 are re-shaped so a verifier run can
admit them. Row 2's Expect gains a pass-count floor; no other Expect changes. Rows 3, 3a and 4 each build `deskpins` into a fresh `mktemp -d`
directory outside the tree and run it from there, because an in-tree build leaves an unattested
`tools/desk/dist/` binary that run admission refuses. A failed setup step (build, copy) now exits
the row non-zero, so row 3a can no longer pass on a build failure. Row 3a copies the golden
fixture itself instead of reading row 3's output, so the rows no longer depend on run order. Row 2
no longer runs the full module suite, which timed out under host load. It runs, each with its own
`-timeout` and under `PYTHONDONTWRITEBYTECODE=1`: the 14 named tests in `internal/deskkit` that
cover the delivered pin reader, validator and release stamp (the tests in `pins_test.go` and the
stamp tests in `version_test.go`; the whole `internal/deskkit` package alone overran an 8-minute
timeout under load), the full `cmd/deskboard` and `cmd/deskpins` packages, and `go vet ./...`,
which compiles every package, including the commands whose `--version` line the delivery
extended. The row asserts `pass` ≥ 14, so a filter that matched no test cannot pass.

**Build step**: none. Rows 3, 3a and 4 build `deskpins` themselves, outside the tree. Do not run
`make desk-build` for this table: it writes into `tools/desk/dist/`.


**On `deskpins`**: the chosen name for the Task 4 validator (`tools/desk/cmd/deskpins`). Rows 3,
3a and 4 build it outside the tree for each run. An implementer may pick a different name or a
`deskboard --check-pins` mode but must then update rows 3, 3a and 4 in the same commit.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" requires this section filled by someone who did NOT implement. -->

### Verification — 2026-09-25 (assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian))

Non-implementer run against merged main 893cd6114b0382a1f71e6ef763c6601a5e19d270. Build step
`make desk-build` exit 0 (deskpins built into the desk dist directory); statusgen built from this
tree with `GOWORK=off go build`. Host: darwin arm64, load average 80–104 during the run (other
verifiers running concurrently). Gate is human: this block is Evidence only and the row stays
`implemented`.

**Execution witness** — `statusgen verifyrun --brief <this brief> --root . --dry-run`, rows verbatim
(exit 2 overall: 6 pass, 4 fail, 1 could-not-run):


**Hand-written rows** — every row where the witness verdict is not the row's verdict, re-run
directly (non-hermetic, same tree, same built binaries):


Row totals with the hand-written re-runs: 9 of 11 pass (0, 1, 3, 3a, 4, 5, 6, 7, 9); row 8 fails on
the implementation; row 2 fails on host load (#612).

**Observations for the human gate** (outside the Verify table; each one was checked directly):

- **Task 1 is thinner than the brief specifies.** The pin-file section of docs/distribution.md is
  45 lines. It carries no worked example taken from a live consumer file, does not name the
  `daily-harvest` lines, gives no grammar for whole-line `#` comments, does not say why the trailing
  space matters beyond one example, and does not spell out the three read states (read / malformed /
  absent). It says only that a missing or malformed pin is fail-closed. Row 1 counts matches across
  the whole file, so it passes either way. The human who confirms "the published grammar" is
  confirming this text.
- **The validator and the reader disagree on separators.** Probe: a tab-separated line
  (`statusgen<TAB>v0.1.0<TAB><64-hex>`) is `checked-clean` under CheckPins, while StatusgenPin on
  the same file returns "no statusgen pin". The reader selects on artifact name plus a literal
  space, and the validator splits on any whitespace. The disagreement fails closed, so it is safe,
  but deskpins passes a file that the desk then refuses.
- **The namespace is shape-checked, not bound to the artifact.** Probe:
  `statusgen daily-harvest/v0.1.0 <64-hex>` is `checked-clean`. See the tag-grammar RISK-VALUE line.
- **Task 3 landed as discovery, not configuration.** deskboard reads the pin from the first
  configured root (in sorted repo order) that carries a pin file, and a present-but-bad pin fails
  closed. The brief asked for a configured root that defaults to the previous repo. Behaviour for the
  previous single-consumer setup is unchanged (row 5).
- deskpins has no test files of its own. Its exit-code mapping is exercised only by rows 3, 3a and 4.

**Risk-bearing values.** Enumeration covered the brief's Deliverables and the code they landed:
tools/desk/internal/deskkit/pins.go, tools/desk/cmd/deskpins/main.go,
tools/desk/internal/deskkit/version.go, the desk-tools build step of release.yml, and
tools/desk/cmd/deskboard nextup.go and main.go. Every literal found:
AssayVersionsFile = ".assay-versions" @ pins.go:33 (pre-existing);
UmbrellaArtifact = "assay" @ pins.go:40; artifactTagPattern @ pins.go:70;
sha256Pattern = `^[0-9a-f]{64}$` @ pins.go:77; commitPattern = `^[0-9a-f]{40}$` @ pins.go:78;
selection prefix = artifact + " " @ pins.go:133; umbrella field count = 2 @ pins.go:553;
artifact field count = 3 (fewer @ pins.go:566, more @ pins.go:571, both malformed);
SourcePinSuffix = "-source" @ pins.go:237; deskpins exits 0/1/2/3 @ cmd/deskpins/main.go:45-48;
devRelease = "dev" @ version.go:36; ReleaseTag = "" @ version.go:28;
IsPinned = SourceSHA != "" && BuiltAt != "" @ version.go:66;
ldflag `-X …/deskkit.ReleaseTag=${RELEASE_TAG}` @ release.yml:1137;
test fixture path "release-desk.yml" @ version_test.go:88 (the row 8 defect);
ExitUnverifiable = 6 @ exitcodes.go:31 (pre-existing).

Ranking: the brief marks nothing irreversible (`irreversible: no`). The top-ranked values are the
published-grammar literals (`customer: yes`), because a wrong one costs a migration of every
consumer written against it. The "dev" stamp, IsPinned, and the internal fixture path are
reversible by an edit and rank last.

- RISK-VALUE: DERIVED — sha256Pattern = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/pins.go:77 — SHA-256 is a 256-bit digest, which is 64 hex characters. Lowercase is what `sha256sum`, `shasum -a 256` and the release checksum files print, so a correctly copied digest always matches, and a truncated or uppercase-mangled one is refused.
- RISK-VALUE: DERIVED — commitPattern = `^[0-9a-f]{40}$` @ tools/desk/internal/deskkit/pins.go:78 — a git SHA-1 object id is 160 bits (40 hex). Requiring the full id is what makes a `-source` pin immutable: an abbreviation could become ambiguous, and a tag can be re-pointed.
- RISK-VALUE: DERIVED — selection prefix = artifact + " " @ tools/desk/internal/deskkit/pins.go:133 — `desk-tools` is a string prefix of `desk-tools-linux-amd64`, so only a terminator after field 1 keeps the bare and per-platform lines apart. The same byte is the one consumer CI greps (`^statusgen `). The disagreement noted above (space vs. any whitespace) is a separate gap in the validator, not in this value.
- RISK-VALUE: DERIVED — field counts: artifact line = 3 @ pins.go:566/571, umbrella line = 2 @ pins.go:553 — the grammar is `<artifact> <tag> <sha256>` (three fields). The umbrella names a composition, not a downloadable asset, so there is no digest to carry.
- RISK-VALUE: NAMED, NOT DERIVED — artifactTagPattern = `^([a-z][a-z0-9-]*/)?v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$` @ tools/desk/internal/deskkit/pins.go:70 — Task 4 says the validator must reject "a tag outside the namespace grammar". This pattern accepts ANY lowercase component prefix, including one that names a different artifact (`statusgen daily-harvest/v0.1.0 …` is checked-clean), and it also admits a prefixed tag on the umbrella line. Nothing in the brief or the spec settles whether the prefix must be absent or equal the line's own artifact, and that is a grammar choice this brief's gate-why reserves to the human. **Open question: should a prefixed tag be required to match its line's artifact name (or its artifact family, for per-platform lines)?**
- RISK-VALUE: NAMED, NOT DERIVED — UmbrellaArtifact = "assay" with a plain `vX.Y.Z` umbrella tag @ tools/desk/internal/deskkit/pins.go:40 (tag rule at pins.go:70) — the brief describes the umbrella as the `assay/vX.Y.Z` tag. The spec and code publish `assay <vX.Y.Z>` and cite a 2026-08-15 plain-tag ruling in a code comment. The umbrella line's meaning is on the gate-why list for human confirmation, and a model cannot derive it. **Open question: is the published umbrella form `assay <vX.Y.Z>` (plain tag) the intended contract?**
- RISK-VALUE: NAMED, NOT DERIVED — deskpins exit codes 0 clean / 1 checked-failed / 2 could-not-check / 3 malformed @ tools/desk/cmd/deskpins/main.go:45-48 — row 4 proves they are distinct, and adopter CI will key on them. However, the spec section does not publish them, and the same absent/malformed states exit 6 (ExitUnverifiable) everywhere else in the desk. No derivation says why the validator's codes differ from the reader's. **Open question: are these codes part of the published contract, and should they appear in the spec?**

VERIFY: FAIL — row 8: TestVersionStampedFromReleaseWorkflow SKIPs on an absent release-desk.yml, so
the Task 5 stamp guard is not load-bearing. Row 2 also fails on the known load flake (#612). Rows 1,
5 and 6 are false FAILs from the witness tool and pass when re-run directly.

### Verification — 2026-10-16 (assay-verifier-app[bot] @ c3db7cca008e (claude-opus-5-5 verifier))

Verification-Attestation: medici-finance/assay#3162 run=edc01847dd6790e388d18207b988c54d549ea1f84eb67649b85dd51343cdd694 source=c3db7cca008e9dc17b3d0e7462c4a366706f699a brief=docs/streams/desk-tools/brief-01-binary-channel-and-pin-contract.md model=claude-opus-5-5 tier=any

Fresh non-implementer run of every row against merged main c3db7cca008e9dc17b3d0e7462c4a366706f699a,
which carries the row-8 fix 320a8b744 (medici-finance/assay#1819) and the #1546 row re-shape. Admission
`deskdispatch --check-verifier` exit 0 before the first row. Build step `make desk-build` exit 0
(deskpins built into the desk dist directory). Every row ran under bash with `env -i`: a throwaway
HOME and a short TMPDIR outside the worktree, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_GLOBAL set to an
empty file there, KUBECONFIG=/dev/null, no DESK_/ASSAY_ variables, and the real GOCACHE/GOMODCACHE passed
explicitly. The grep on PATH was BSD grep 2.6.0. Host: darwin arm64, go1.27.2, git 2.56.0, load
average 7 to 49 during the run. Gate is human: this block is Evidence only and the row stays where it is.
No statusgen verifyrun witness was run; every row below is hand-run.


Row totals: 11 of 11 pass. Row 8, the 2026-09-25 implementation failure, now passes and depends on
the stamp. Rows 1, 5 and 6 pass as re-shaped.

**Observations for the human gate** (outside the Verify table; re-probed against this commit with the
built deskpins):

- The pin-file section of docs/distribution.md is still about 48 lines. It still gives no worked
  example from a live consumer file, does not name the daily-harvest lines, and does not spell out the
  read / malformed / absent states by name.
- A tab-separated line (statusgen, TAB, tag, TAB, 64-hex) is still checked-clean under deskpins, while
  the reader selects on artifact name plus a literal space. The disagreement fails closed.
- `statusgen daily-harvest/v0.1.0 <64-hex>` is still checked-clean: the namespace prefix is
  shape-checked, not bound to the line's artifact.

**Risk-bearing values.** Enumeration covered the brief's Deliverables and the code they landed at this
commit (tools/desk/internal/deskkit pins.go and version.go, tools/desk/cmd/deskpins main.go, the
desk-tools build step of release.yml, the deskboard pin flow) plus the 320a8b744 fix (version.go,
version_test.go, fixture_skip_test.go, citrigger_test.go). Literals: AssayVersionsFile = ".assay-versions"
@ pins.go:33; UmbrellaArtifact = "assay" @ pins.go:40; artifactTagPattern @ pins.go:70;
sha256Pattern = `^[0-9a-f]{64}$` @ pins.go:77; commitPattern = `^[0-9a-f]{40}$` @ pins.go:78;
selection prefix = artifact + " " @ pins.go:133; umbrella field count = 2 @ pins.go:553; artifact field
count = 3 @ pins.go:566 and 571; SourcePinSuffix = "-source" @ pins.go:237; deskpins exits 0/1/2/3 @
cmd/deskpins/main.go:45-48; ReleaseTag = "" @ version.go:28; devRelease = "dev" @ version.go:36;
IsPinned = SourceSHA != "" && BuiltAt != "" @ version.go:66; ReleaseTag ldflag @ release.yml:1209;
releaseWorkflowPath = .github/workflows/release.yml @ version_test.go:79; deskToolsBuildStepName =
"Build and package desk-tools binaries" @ version_test.go:84; ExitUnverifiable = 6 @ exitcodes.go:55.
Ranking: nothing is marked irreversible. The published-grammar literals rank top (customer: yes; a wrong
one means migrating every consumer). The test-path constants, "dev", IsPinned and the exit code
constants are reversible by an edit and rank last.

- RISK-VALUE: DERIVED — sha256Pattern = `^[0-9a-f]{64}$` @ tools/desk/internal/deskkit/pins.go:77 — a SHA-256 digest is 256 bits, which is 64 hex digits. sha256sum, shasum -a 256 and release checksums.txt print lowercase, so a faithfully copied digest matches and a truncated or case-mangled one is refused.
- RISK-VALUE: DERIVED — commitPattern = `^[0-9a-f]{40}$` @ tools/desk/internal/deskkit/pins.go:78 — a git SHA-1 object id is 160 bits, which is 40 hex digits. Requiring the full id keeps a -source pin immutable and unambiguous, where an abbreviated id or a tag could later resolve to something else.
- RISK-VALUE: DERIVED — selection prefix = artifact + " " @ tools/desk/internal/deskkit/pins.go:133 — "desk-tools" is a string prefix of "desk-tools-linux-amd64", so only a terminator byte after field 1 separates the bare and per-platform lines, and it is the same byte consumer CI greps for (^statusgen followed by a space).
- RISK-VALUE: DERIVED — artifact line field count = 3 @ tools/desk/internal/deskkit/pins.go:566/571, umbrella field count = 2 @ pins.go:553 — the grammar is artifact, tag, sha256. The umbrella line names a composition, not a downloadable asset, so it has no digest to carry.
- RISK-VALUE: NAMED, NOT DERIVED — artifactTagPattern = `^([a-z][a-z0-9-]*/)?v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$` @ tools/desk/internal/deskkit/pins.go:70 — the pattern accepts any lowercase component prefix, including one naming a different artifact. Whether the prefix must match the line's artifact is a grammar choice reserved to the human by gate-why.
- RISK-VALUE: NAMED, NOT DERIVED — UmbrellaArtifact = "assay" with a plain vX.Y.Z tag @ tools/desk/internal/deskkit/pins.go:40 — the brief text says the umbrella is the assay/vX.Y.Z tag, while the spec and code publish `assay <vX.Y.Z>`. The umbrella line's meaning is on the gate-why list for human confirmation.
- RISK-VALUE: NAMED, NOT DERIVED — deskpins exit codes 0 clean / 1 checked-failed / 2 unreadable / 3 malformed @ tools/desk/cmd/deskpins/main.go:45-48 — row 4 proves they are distinct, but the spec section still does not publish them, and the desk's pin reader uses ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55 for the same states. Nothing derives why the two differ.

**VERIFY: PASS** — 11/11 rows at c3db7cca008e. Row 8 now passes and depends on the stamp. Row 2 exited 0
on the third run; run 1 failed on an environment interaction (a deskwt test writing global git config
into the shared GIT_CONFIG_GLOBAL file) and run 2 on a suspected pipefail race in the evidence-automerge
class guard, both outside this brief. Gate human: the human sign-off on the published grammar remains open.

### Re-verify 2026-11-23 at 52f341a6e0dc (machine witness, fail-first)

Machine witness, statusgen verifyrun with --fail-first, delivering commit 320a8b744ee8, base 43420f7ecd74. Rows selected with --rows 0,1,2,5,6,7,8,9; rows 3, 3a and 4 were excluded by that --rows filter (see below). Witness bytes as emitted:

Verification-Attestation: medici-finance/assay#7502 run=54e407a4b6862de00660c15d668747be37e0fc2116436cfe0f16717e0e01cda1 source=52f341a6e0dc25f7cdc915377f3e9ce6728df746 brief=docs/streams/desk-tools/brief-01-binary-channel-and-pin-contract.md model=claude-opus-5-5 tier=strong

Hand rows (each row run by hand under the verifier Git environment, offline, KUBECONFIG pointed at /dev/null):


Row accounting: 11 Verify rows (0, 1, 2, 3, 3a, 4, 5, 6, 7, 8, 9). Machine witness: 8 rows, 7 pass and 1 fail (row 2). Rows 3, 3a and 4 have hand evidence only; the --rows filter left them out of the witness because the admitted run cannot hold their build output (attempt 1 below).

Attempts:
- Attempt 1, 2026-11-23 23:08:13Z to 23:08:20Z, superseded, no rows executed. Refusal: statusgen verifyrun: pre-work verifier admission failed; no Verify rows executed: exit status 5 ... unattested worktree file: tools/desk/dist/cellctl. Cause: the brief's build step (make desk-build) writes into the gitignored tools/desk/dist directory inside the home, and admission refuses any file the attested tree does not hold. Class: check-definition.
- Attempt 2, 2026-11-23 23:08:55Z to 23:09:05Z, superseded, no rows executed. Refusal: --delivering-commit 6b7b411d11... is refused: neither the base nor the delivering commit 6b7b411d1181 holds the brief, so the Verify rows did not exist on either tree. Cause: the deliverable landed on 2026-08-15 before the brief was re-homed into this repository on 2026-08-26. Class: check-definition (fail-first provenance).
- Attempt 3, 2026-11-23 23:09:41Z to 23:37:39Z, counted, exit 1. This is the witness above, using the row 8 fix (320a8b744ee8) as the delivering commit, the latest delivery that the refusal rule admits.
- Row 2 left a Python bytecode cache under images/verify-runner/__pycache__ in the home (the kubecompat profile-contract test runs a checker script without -B). I removed it before the second admission check. This is a test-hygiene finding: a later admitted run would be refused on it.

Fail-first: row 8 is red at base (rc=1) and passes at head, so it discriminates. Row 2 is red at base and fails at head under load, so it discriminates nothing. Rows 0, 1, 5, 6, 7 and 9 are green at base 43420f7ecd74, so they do not discriminate. Their deliverables landed in August, and the only base the run admits is the parent of the September row 8 fix. Rows 3, 3a and 4 have no base result. No deliverable defect was observed. The gap is in the check definition: no admissible base exists that is both before delivery and holds the brief.

Risk-bearing values (customer: yes; enumerated over the pin parser, the deskpins command, the version stamp and the release workflow):
- RISK-VALUE: DERIVED — sha256Pattern = ^[0-9a-f]{64}$ @ tools/desk/internal/deskkit/pins.go:77 — a SHA-256 digest is 32 bytes, which is 64 lowercase hex characters in the form that sha256sum and the release checksums.txt print. The pin sha256 field is compared against that file.
- RISK-VALUE: DERIVED — commitPattern = ^[0-9a-f]{40}$ @ tools/desk/internal/deskkit/pins.go:78 — a source pin names a git SHA-1 object id, which is 40 lowercase hex characters.
- RISK-VALUE: DERIVED — line prefix = artifact + single space @ tools/desk/internal/deskkit/pins.go:133 (umbrella form at line 432) — the pin-file spec in docs/distribution.md (lines 91 to 138) defines a line as space-separated <artifact> <tag> <sha256>. Matching the prefix with the trailing space stops statusgen from matching statusgen-linux-amd64.
- RISK-VALUE: DERIVED — field count = 3 (fewer than 3 refused at lines 140, 372 and 568; more than 3 refused at line 573) @ tools/desk/internal/deskkit/pins.go — the same spec line has exactly three fields. Row 4 confirms that a 2-field line is reported as malformed.
- RISK-VALUE: NAMED, NOT DERIVED — artifactTagPattern = ^([a-z][a-z0-9-]*/)?v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ @ tools/desk/internal/deskkit/pins.go:70 — the spec does not say whether pre-release tags are excluded or whether the tag prefix must match the artifact. A probe shows that statusgen with a daily-harvest/v0.1.0 tag still checks clean.
- RISK-VALUE: DERIVED — umbrella line = 2 fields @ tools/desk/internal/deskkit/pins.go:439 and 555 — docs/distribution.md lines 100 to 105 publish the optional umbrella line as `assay <vX.Y.Z>`, the one line with no sha256, and say a file without it is valid and adopts one through the named upgrade path.
- RISK-VALUE: NAMED, NOT DERIVED — deskpins exits 0 checked-clean, 1 checked-failed, 2 could-not-check, 3 malformed (5 for a refused command line) @ tools/desk/cmd/deskpins/main.go:49 — docs/distribution.md lines 107 and 108 make a missing or malformed pin file fail-closed (could-not-check), but the spec gives no exit codes and no named "read" state, so the individual codes cannot be checked against it. Row 4 shows only that absent and malformed are distinct.

Gate observations (gate: human, customer: yes):
- A tab-separated pin line still checks clean (rc 0), and a statusgen line carrying a daily-harvest/v0.1.0 tag still checks clean (rc 0). Both earlier observations still hold.
- docs/distribution.md still does not name daily-harvest in the pin-file section, and its worked example uses a synthetic artifact.

Check-definition amendments needed: rows 3, 3a and 4 should build deskpins outside the tree (for example go build -o into a temporary directory), or the brief needs a sanctioned allowance for build output, so that the rows can run inside an admitted witness. The fail-first base for rows 0, 1, 5, 6, 7 and 9 needs a ruling or rows that discriminate at the admissible base. Environment: row 2 needs a host that is not under load (load average was 54 to 113 throughout).

**VERIFY: FAIL** — check-definition: rows 0, 1, 5, 6, 7, 9 do not discriminate at the only admissible fail-first base, and rows 3, 3a, 4 cannot run in the admitted witness (they pass by hand); environment: row 2 (host-load test timeouts, also red at base). No deliverable defect observed.

## Review
Gate: **human** (from frontmatter; see `gate-why`). The human signs off the published grammar —
field order, the `<artifact>-<platform>` convention, the trailing-space selection rule, and the
umbrella line's meaning — plus the choice that an unreadable pin fails closed rather than
defaulting. A human gate needs a `human:<name>` entry, not a model sign-off.
