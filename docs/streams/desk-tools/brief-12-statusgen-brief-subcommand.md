---
brief: assay:assay:desk-tools:12
title: "`statusgen brief <stream/NN>` — resolve an item key to its file, frontmatter and board row, as JSON"
why: >-
  `verifyloop plan` and the dispatch verbs emit item KEYS — `<stream>/<NN>` — and every
  consumer then re-derives the same three facts by hand: which file the key names (a glob),
  what its `gate:` / `risk:` / `exec-tier:` say (an awk over frontmatter), and what the stream
  README's board row says its status is (a grep). A 24-hour sweep of fifteen desk-role and
  worker session transcripts found one verify loop hand-rolling the glob about 17 times and
  the awk and the grep 7 times each, per brief per cycle. Every one of those is a chance to
  read the wrong file (two briefs sharing a numeric prefix) or the wrong row. `statusgen`
  already parses both the frontmatter and the board table to lint them; printing what it
  parsed for one key is the whole verb.
wave: 1
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-02 by a worker-desk authoring session, from a 24-hour transcript sweep across
  fifteen desk-role and worker sessions (tallied per session)
sources:
  - "freshness-checked 2026-09-02 @ 547b708 — `statusgen/main.go` § positional subcommands lists `init, verifyrun, mergecheck, shardcheck, conform, backfill, reconcile, enforcement-status, version`; no subcommand resolves a key to a brief; the only `--brief` flag scopes `--consumers`. `tools/desk/cmd/verifyloop/main.go` § cmdPlan prints item IDs and prompts, nothing about the brief's frontmatter."
  - "The parsers this reuses: `statusgen/brieffile.go` § parseBriefFile (frontmatter → `BriefFile`, incl. `Gate`, `Risk`, `ExecTier`, `ExecTierWhy`, `Effort`, `Wave`, `Depends`, `Unblocks`); `statusgen/parse.go` § parseBriefTable (README rows → `Brief{Status, Verified, Reviewed, …}`); `statusgen/brieffile.go` § briefFilePaths / expectedBriefID (key ↔ filename)."
  - "The subcommand registration pattern and the unknown-subcommand refusal: `statusgen/main.go` § verifyrun/shardcheck interception (before flag parsing, owns its own flags) and `unknownsubcommand_test.go`."
  - "Brief and Verify shape: `spec/brief-v1.md`; status semantics: `spec/lifecycle-v1.md`."
version: 1
id: da063591-bdf4-4dca-aec2-6a3f633ad27b
files:
    - statusgen/main.go
    - statusgen/briefinfo.go
    - statusgen/briefinfo_test.go
    - statusgen/README.md
checks:
  - id: "1"
    class: ci
    run: cd statusgen && go build ./... && go vet ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: ci
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      s="$d/r/docs/streams/sample"; mkdir -p "$d/h/.config/assay" "$s" && (umask 077; echo '# nobody is trusted' > "$d/h/.config/assay/roster.env") || exit 1
      printf '%s\n' --- 'stream: sample' 'status: active' 'priority: P1' 'track: platform' --- '' '# Sample' '' '| # | Brief | Wave | Status | Verified | Reviewed | Effort |' '|---|-------|------|--------|----------|----------|--------|' '| 01 | [First](brief-01-first.md) | 1 | implemented | — | [#7](https://example/pull/7) | M |' > "$s/README.md"
      printf '%s\n' --- 'brief: sample/01' 'title: First sample brief' 'wave: 1' 'depends: [sample/00]' 'unblocks: [sample/09]' 'effort: M' 'gate: model' 'risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}' 'issues: [42]' 'schema: brief-v1' 'authored: 2026-09-02 by fixture' 'sources: ["made up"]' 'exec-tier: strong' 'exec-tier-why: needs careful cross-file reasoning' --- '' '# Brief 01 - first sample brief' '' '## Verify' '| # | Command | Expect |' '|---|---------|--------|' '| 1 | `go test ./...` | exit 0 |' > "$s/brief-01-first.md"
      git init -q -b main "$d/r" && git -C "$d/r" add -A && git -C "$d/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm start || exit 1
      env HOME="$d/h" "$d/sg" --root "$d/r" brief sample/01
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: '  "key": "sample/01",'}
      - {kind: lines, op: contains, value: '  "file": "docs/streams/sample/brief-01-first.md",'}
      - {kind: lines, op: contains, value: '  "schema": "brief-v1",'}
      - {kind: lines, op: contains, value: '  "wave": 1,'}
      - {kind: lines, op: contains, value: '  "effort": "M",'}
      - {kind: lines, op: contains, value: '  "gate": "model",'}
      - {kind: stdout, op: regex, value: '(?m)^  "risk": \{\n    "customer": "no",\n    "irreversible": "no",\n    "regulatory": "no",\n    "sensitive-data": "no"\n  \},$'}
      - {kind: lines, op: contains, value: '  "exec_tier": "strong",'}
      - {kind: lines, op: contains, value: '  "exec_tier_why": "needs careful cross-file reasoning",'}
      - {kind: stdout, op: regex, value: '(?m)^  "depends": \[\n    "sample/00"\n  \],$'}
      - {kind: stdout, op: regex, value: '(?m)^  "unblocks": \[\n    "sample/09"\n  \],$'}
      - {kind: stdout, op: regex, value: '(?m)^  "issues": \[\n    "42"\n  \],$'}
      - {kind: stdout, op: regex, value: '(?m)^  "row": \{\n    "status": "implemented",\n(    .*\n)*    "effort": "M"\n  \}$'}
    text: gate, risk, exec-tier, effort and the row's status match the sample brief; so do its key, its path without a machine path, schema, wave, edges and issue
  - id: "3"
    class: ci
    run: cd statusgen && go test . -run '^TestBriefInfoDuplicatePrefixIsAnError$' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: For two files with one number the command answers for one of them, and only the lint reports the pair.
    text: two `brief-03-*` files → exit 2 naming both, no JSON body
  - id: "4"
    class: ci
    run: cd statusgen && go test . -run '^TestBriefInfoLegacyAndMissingRow$' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: For a brief in the oldest format the command no longer says legacy.
    text: 'legacy → `schema: legacy`; no row → `row: null`; both exit 0'
  - id: "5"
    class: ci
    run: cd statusgen && go test . -run '^TestBriefInfoMultiKeyPartialFailure$' -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: When one of three briefs can't be found, the command no longer reports on the other two.
    text: one bad key among three → exit 2, every key reported
  - id: "6"
    class: ci
    tags: [risk-bearing]
    run: 'cd statusgen && go run . brief desk-tools/12 --root .. --json > /tmp/bi.json; rc=$?; grep -q ''"gate": *"model"'' /tmp/bi.json; g=$?; grep -q ''"status"'' /tmp/bi.json; h=$?; [ "$rc" -eq 0 ] && [ "$g" -eq 0 ] && [ "$h" -eq 0 ]'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: this brief resolves against the live tree with its own gate and a board row
  - id: "7"
    class: ci
    run: cd statusgen && go test . -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the full statusgen suite, including the unknown-subcommand test with `brief` added to the known list
  - id: "8"
    class: ci
    run: gofmt -l statusgen/briefinfo.go statusgen/briefinfo_test.go > /tmp/sg-fmt.out; test ! -s /tmp/sg-fmt.out
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: The files it searches are gone with the switch, so it finds nothing and would pass. The check has to look at the files that do this work now. That is put right in the next pull request.
    text: the brief's touched files only; the unrelated pre-existing `statusgen` files flag only under a newer local gofmt, not the CI toolchain (#555's module-wide drift), and are out of scope.
  - id: "9"
    class: ci
    run: cd statusgen && go run . --root .. --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
---

# Brief 12 — `statusgen brief <stream/NN>`: resolve an item key to its file, frontmatter and board row

## Dependencies
None.

## Context

files:
- `statusgen/main.go` (register the positional subcommand; extend the known-subcommand list)
- `statusgen/briefinfo.go` (planned) — resolve, assemble, render
- `statusgen/briefinfo_test.go` (planned) — against `statusgen/testdata` fixture streams
- `statusgen/README.md` (usage)

facts:
- key grammar: `<stream>/<NN>`; the file is `docs/streams/<stream>/brief-<NN>-*.md` under
  `--root` (`expectedBriefID` is the existing key↔file rule). **Exactly one** file must match:
  zero → exit 2 with `no brief file for <key>`; more than one → exit 2 naming both (this is the
  numeric-prefix collision the hand-rolled glob could not detect).
- frontmatter via `parseBriefFile`; a legacy brief with no `schema:` is reported with
  `"schema": "legacy"` and empty frontmatter fields, exit 0 — resolving a legacy brief is not
  an error.
- board row via `parseBriefTable` on `docs/streams/<stream>/README.md`; the row whose `#`
  equals `<NN>`. A missing row is reported as `"row": null` with exit 0 — a brief file with no
  row is a lint finding elsewhere, not a resolution failure. (Three-state: the JSON says the
  row is absent; it never invents a status.)
- output (`--json`, the default; `--text` renders the same as `key: value` lines):
  `{"key","file","schema","title","wave","effort","gate","risk":{…},"exec_tier","exec_tier_why",
  "depends":[…],"unblocks":[…],"issues":[…],"row":{"status","verified","reviewed","wave","effort"}}`
  — file path RELATIVE to `--root`, so the output carries no machine path.
- multiple keys are accepted (`statusgen brief a/01 b/02`) and emit a JSON array in argument
  order; one unresolvable key fails the whole call (exit 2) after reporting every key's
  outcome, so a consumer never acts on a partial array read as complete.
- the subcommand reads files only: no STATUS.md write, no network, no `gh`.
- fixture: `statusgen/testdata` already carries stream fixtures; add one stream with a
  brief-v1 brief, a legacy brief, a brief with no README row, and two files sharing `brief-03-`.

## Ground rules
- Read-only: the subcommand must not touch STATUS.md or any generated file.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

1. **Register** `brief` as a positional subcommand intercepted before the parent flag parse
   (the `verifyrun` pattern), with its own `--root` (default `.`), `--json` / `--text`.
2. **Resolve + assemble** per the facts, reusing `parseBriefFile` and `parseBriefTable`.
3. **Tests**: happy path fields match the fixture; legacy brief resolves with `schema:
   legacy`; missing row → `row: null`, exit 0; duplicate prefix → exit 2 naming both files;
   unknown key → exit 2; multi-key array order; `--text` renders every key the JSON carries;
   the run leaves the fixture tree byte-identical.
4. **README** usage paragraph, and the one-line note in `tools/desk/cmd/verifyloop`'s usage
   text that the item keys `plan` prints resolve with `statusgen brief <key>`.
5. **Nothing else.** No lint change; no new frontmatter fields.

## Verify


Pre-mortem → detection map:

| Failure mode of the work | Caught by |
|---|---|
| The glob matches `brief-1*` for key `/1` and returns the wrong brief | row 3 (the duplicate fixture is the same class) + row 2 (exact key) |
| A missing row rendered as `status: todo` | row 4 |
| A partial array printed with exit 0 | row 5 |
| Output carries an absolute path | row 6 (`grep` for a leading `/` in `"file"` is added to the test in row 2) |
| Subcommand accidentally regenerates STATUS.md | row 7's byte-identical fixture assertion |

## Evidence
### Non-implementer verifier run — VERIFY: PASS on brief-attributable rows (1-7,9); HELD on row 8 (too-broad whole-dir gofmt, external pre-existing files + go1.26-vs-CI-go1.25 toolchain drift) — 2026-09-06 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `5d20ff9`
Runner ≠ implementer (first non-implementer run; prior Evidence was implementer-only). Isolated worktree off origin/main. Offline; statusgen built from this worktree's source, not PATH. `gate: model`, all risk `no`.


`RISK-VALUE: DERIVED — briefInfoExitResolve = 2 @ statusgen/briefinfo.go:44 — matches the brief's exit contract (zero/duplicate/unresolvable → exit 2) and statusgen's standing usage/refusal=2 convention; proven by rows 3 and 5. Remaining literals (exit-0, default root ".", key grammar, "legacy" sentinel, 2-part split) are reversible operational constants, rank last.`
**VERIFY: PASS on all brief-attributable rows (1-7,9); HELD on row 8 only.** Row 8's whole-dir gofmt flags 6 external pre-existing files under a go1.26/go1.25 toolchain drift; brief-12's own files are gofmt-clean. Not a brief-12 defect (no CFR row); held pending a row-8 re-baseline (scope to the brief's diff) and/or the whole-dir gofmt drift being fixed. Side finding: the whole-dir gofmt drift is growing (4 files 2026-09-04 → 6 now) — worth a one-time `gofmt -w statusgen` under go1.25 or a pinned-gofmt CI check.

<!-- appended at implementation time: one witness row per Verify row —
     (command, exit code, output line(s), date, runner). -->

### Non-implementer verifier re-run — 2026-09-16 verify-desk (desk-tools/12 dispatched verifier) — **VERIFY: PASS**

Runner ≠ implementer. Own detached temp worktree off `origin/main`, offline (`KUBECONFIG=/dev/null`). Fresh, independent run — not a duplicate: the prior 2026-09-06 `opus-4.8[1m]-verifier` pass recorded PASS on rows 1-7/9 but HELD row 8, so the item never advanced past `implemented`. Merged main `a4700d2b`.


No invented scope, no unrun rows. The row-8 HELD from the prior pass is corrected here: the brief's literal command scopes `gofmt -l` to the two touched files only, never a whole-dir sweep — run as written, it passes. `main.go:1233` intercepts `brief` before flag parsing (verifyrun pattern); `main.go:1316` known-subcommand list includes it. README usage paragraph at `statusgen/README.md:167`; verifyloop usage note at `tools/desk/cmd/verifyloop/main.go:215`. Duplicate-prefix fixture confirmed at `statusgen/testdata/briefinfo/docs/streams/sample/brief-03-{alpha,beta}.md`. `TestBriefInfoLeavesFixtureByteIdentical` covers the byte-identical pre-mortem requirement.

**Risk-bearing value.** Enumerated: `briefInfoExitOK = 0` / `briefInfoExitResolve = 2` (`briefinfo.go:44`, exit-code contract), the `itemKeyNumRe` grammar regex, default `root = "."`, `"legacy"` schema sentinel. Only the exit-code contract is authority-binding (what downstream consumers branch on to decide whether the JSON is trustworthy); the rest are reversible operational defaults/labels.

**RISK-VALUE: DERIVED** — `briefInfoExitResolve = 2` @ `statusgen/briefinfo.go:44` — matches the brief's explicit Facts contract (zero/multiple matches, or one unresolvable multi-key entry → exit 2) and statusgen's existing refusal=2 convention across other subcommands; independently confirmed by rows 3 and 5 (duplicate-prefix and partial multi-key failure both produce exit 2 with no JSON body).

**VERIFY: PASS** — all 9 rows pass on merged main as written in the brief. No HELD rows remain.

## Review

Gate: model (all four risk answers no). The reviewer confirms the subcommand is read-only and
that rows 3 and 5 are the rows that make a wrong-file or partial answer impossible to read as
success.
