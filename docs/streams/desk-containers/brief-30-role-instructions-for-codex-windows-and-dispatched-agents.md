---
brief: assay:assay:desk-containers:30
title: Role instructions for Codex windows and dispatched agents
why: >-
  A project whose rules differ by desk role can already give each Claude Code role window its own
  instruction file through `CELL_ROLE_CONTEXT`. Two gaps stop it from moving role rules out of the
  one shared instruction file: a role that runs on Codex is refused outright, and the text never
  reaches the agents a desk dispatches, so a worker or reviewer that needs a rule would lose it.
  This brief binds the same file to Codex windows and lets a role name, per dispatch kit, a file
  that deskdispatch quotes verbatim into every prompt of that kit. A missing or changed file
  refuses rather than launching or dispatching without the rules.
wave: 0
depends: []
unblocks: []
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
authored: 2026-10-24 by the-desk (assay:author-brief, claude-opus-5-5; requested by human:<name>)
exec-tier: strong
exec-tier-why: "(a) the Codex binding is chosen at pickup from a probe; (b) one value crosses cellctl, the launch environment and deskdispatch; (c) it carries the rules dispatched agents follow, and a silent miss passes every happy-path test"
sources:
  - "Driver request 2026-10-24: split role-specific rules out of a project's shared instruction file into per-role files that reach each desk window and the agents it dispatches, on every harness the cell runs"
  - "docs/cellctl-role-context.md — the `instructions` key (\"Not passed to agents it dispatches\"), the custody rule (no declaration or named file under `<cell-dir>/worktrees/`, `<cell-dir>/memory/` or a tree a worktrees/ link leads to), the Refusals list (\"The role runs on a harness other than Claude Code and has a non-empty entry\")"
  - "tools/desk/cmd/cellctl/rolecontext.go — loadRoleContext / roleContextFor; the Claude binding (`--append-system-prompt`, inline `--settings`); the non-Claude refusal; roleContextVerified"
  - "tools/desk/cmd/cellctl/launch.go deskLaunch — the Codex argv (`codex <policy -c ...> ... -C <wt> -m <model> <role prompt>`), codexStandingPrompt for a standing window, and the launch environment, where the repair-admission key (deskkit.EnvRepairAdmission, `ASSAY_REPAIR_ADMISSION`) is the precedent for a value cellctl composes and deskdispatch reads"
  - "tools/desk/cmd/deskdispatch/prompt.go assemblePrompt, kits.go (commonKitPath, the closed kitFile map: worker, worker-objective, review, verifier), resume.go workerResume (a `--pr` run whose kit is neither review nor verifier)"
  - "tools/desk/internal/deskkit/dispatchrecord.go — DispatchKits() (the shared kit vocabulary, already asserted equal to deskdispatch's kit map by TestRecordKitsAgree) and the closed dispatch-record-v1 schema (DispatchRecord, ValidateDispatchRecord: no free text, no path grammar)"
  - "docs/research/codex-harness-capabilities.md §3.1 — Codex reads AGENTS.md from ~/.codex, the repo root and the working directory, 32 KiB combined; no inline instruction override is recorded there"
  - "tools/cellctl/tests/harness.test.sh — the Codex arm appends the resident-rules fragment to the role worktree's AGENTS.md; that file is session-writable, which is why this brief does not use it for role rules"
  - freshness-checked 2026-10-24 @ 032dfc79d (origin/main) — `instructions` binds only on Claude Code; a Codex role with any non-empty entry is refused; deskdispatch reads no role-context value and its prompt carries only the shipped kits
domain: complicated
outcome: none
consumers:
  - "tools/desk/cmd/cellctl/rolecontext.go (the declaration gains `dispatch_instructions`; the Codex refusal narrows to the keys with no Codex binding; the file-identity custody check, lines 323-403, moves to deskkit and cellctl calls the shared one): fixed-here"
  - "tools/desk/cmd/cellctl/launch.go (composes ASSAY_DISPATCH_INSTRUCTIONS into the window environment and scrubs an inherited one; the existing cell marker already stamps ASSAY_CELL_DIR, which deskdispatch now also reads; Codex argv carries `instructions`): fixed-here"
  - "tools/desk/internal/deskkit/dispatchinstructions.go (the ASSAY_DISPATCH_INSTRUCTIONS key name and the value grammar both binaries read; the cell directory key is the existing cellstop.EnvCellDir, ASSAY_CELL_DIR, not redefined): fixed-here"
  - "tools/desk/internal/deskkit/custody.go (the file-identity custody check, moved from cellctl, shared by cellctl and deskdispatch): fixed-here"
  - "tools/desk/cmd/deskdispatch/prompt.go (reads the key, verifies the digest, quotes the file after the class kit): fixed-here"
  - "tools/desk/internal/deskkit/dispatchrecord.go:115 DispatchKits() (the parser reads this existing kit vocabulary; it is not redefined): out-of-scope (read, not changed)"
  - "tools/desk/internal/deskkit/dispatchrecord.go (DispatchRecord and ValidateDispatchRecord, line 124 at authoring; gains the nullable `dispatch_instructions_sha256` field, 64 lowercase hex, never a path; a `released` line leaves it null): fixed-here"
  - "tools/desk/cmd/deskdispatch/dispatchrecord.go buildDispatchRecord (sets the digest on a `dispatched` line): fixed-here"
  - "tools/desk/README.md §The dispatch record (the key list gains `dispatch_instructions_sha256`): fixed-here"
  - "tools/desk/cmd/deskclaim-ref/claim.go (writes `released` lines): out-of-scope (a released line leaves the new field null, the Go zero value, so the writer is unchanged; row 9b proves the validator refuses a released line that sets it)"
  - "docs/cellctl-role-context.md (key table, Codex binding, dispatch delivery, refusals): fixed-here"
  - "tools/cellctl/examples/role-context.json (the shipped example names a review-kit dispatch file beside builtin:lean-reviewer): fixed-here"
  - "container and scrubbed cells: out-of-scope (CELL_ROLE_CONTEXT is refused there today and stays refused; this brief adds no binding for a launch composed inside a container)"
files:
    - tools/desk/cmd/cellctl/rolecontext.go
    - tools/desk/cmd/cellctl/launch.go
    - tools/desk/cmd/cellctl/check.go
    - tools/desk/cmd/cellctl/desk.go
    - tools/desk/cmd/cellctl/rolecontext_test.go
    - tools/desk/internal/deskkit/dispatchinstructions.go
    - tools/desk/internal/deskkit/dispatchinstructions_test.go
    - tools/desk/internal/deskkit/custody.go
    - tools/desk/cmd/deskdispatch/prompt.go
    - tools/desk/internal/deskkit/dispatchrecord.go
    - tools/desk/cmd/deskdispatch/dispatchrecord.go
    - tools/desk/internal/deskkit/dispatchrecord_test.go
    - tools/desk/README.md
    - tools/desk/cmd/deskdispatch/dispatchinstructions_test.go
    - docs/cellctl-role-context.md
    - tools/cellctl/examples/role-context.json
    - changelog/desk-containers-30-role-instructions.md
checks:
  - id: "1"
    class: host
    run: cd tools/desk && go build ./... && go vet ./cmd/cellctl/ ./cmd/deskdispatch/ ./internal/deskkit/ && echo BUILD-OK
    expect:
      - {kind: stdout, op: contains, value: BUILD-OK}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `BUILD-OK`
  - id: "2"
    class: host
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestCodexRoleInstructions$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestCodexRoleInstructions'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestCodexRoleInstructions`. A Codex role whose entry names `instructions` launches with the file''s text in its argv through the Task 2 binding, for both a standing and a cadence launch. The `[context]` line names the source and sha256. A file listing of the role worktree is identical before and after. Two dry runs print byte-identical argv.'
  - id: "3"
    class: host
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestCodexUnboundKeysRefused$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestCodexUnboundKeysRefused'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestCodexUnboundKeysRefused`. A Codex role that declares `memory_dir`, `tools_off` or `agents` is refused, and the message names the key. A `cursor` role with `instructions` is refused. Evidence records a run with the narrowed refusal removed, in which this test fails.'
  - id: "4"
    class: host
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/deskdispatch/ -run ''^TestDispatchRulesInPrompt$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestDispatchRulesInPrompt'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestDispatchRulesInPrompt`. This is the dispatched-agent row. The key names one `worker` file and a different `worker-objective` file. A fresh `--kit worker` prompt and a shepherding `--pr --kit worker` prompt each contain the `worker` file''s bytes verbatim, after the class kit, under the fixed heading with the digest. A shepherding `--pr --kit worker-objective` prompt contains the `worker-objective` file the same way. No prompt contains the other kit''s file. A `--kit Worker` run (mixed case) and a `--kit '' worker ''` run (surrounding space) each contain the `worker` file exactly as `--kit worker` does, so a differently spelled kit cannot skip its entry. Each block''s first line is the fixed "add to every rule above … never relax a STOP clause" line. Each `dispatched` record line carries `dispatch_instructions_sha256` equal to its file''s sha256 and contains neither file''s path. A `--kit review` run in the same environment, with no review entry, is byte-identical to a run with the key unset.'
  - id: "5"
    class: host
    tags: [flow, dereference]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestBinaryDispatchRulesFlow$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestBinaryDispatchRulesFlow'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestBinaryDispatchRulesFlow`. The test builds both binaries. It declares `worker` and `review` files for two roles of a scratch cell and takes `ASSAY_DISPATCH_INSTRUCTIONS` from each role''s dry-run `[dry-run] env ASSAY_DISPATCH_INSTRUCTIONS=` line. It then runs `deskdispatch --dry-run` under that environment for the role''s own kit and compares the quoted block with the file on disk byte for byte.'
  - id: "6"
    class: host
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskdispatch/ -run ''^TestDispatchRulesRefusals$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestDispatchRulesRefusals'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestDispatchRulesRefusals`. Each of these exits non-zero and leaves no claim ref, no worktree and no record line: a missing file, an unreadable file, a file edited after launch (digest mismatch), a malformed value, an unknown kit, a relative path, a file whose digest matches but which lies inside the dispatching session''s own git worktree, a file whose digest matches but which lies under `<cell-dir>/memory/`, the same memory file reached through a symlink whose spelling lies outside the cell (file identity, not spelling), `ASSAY_DISPATCH_INSTRUCTIONS` set with `ASSAY_CELL_DIR` unset, and `ASSAY_CELL_DIR` naming an absolute directory that does not exist. Each message names the kit and the file. The test also asserts that cellctl and deskdispatch reach the custody check through the one `deskkit` function (cellctl''s `rolecontext.go` no longer defines `sessionWritablePlace`). Evidence records a run with the digest comparison removed, in which the mismatch case fails, and a run with the memory place dropped from the shared check, in which the memory and symlink cases fail.'
  - id: "7"
    class: host
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestBinaryCheckDispatchRules$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestBinaryCheckDispatchRules'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestBinaryCheckDispatchRules`. `cellctl check` exits non-zero with a `MISS` row naming the role and kit when a dispatch file is missing, when a kit name is unknown, when the resolved path contains `,` or `@sha256:`, or when the file lies under `<cell-dir>/worktrees/` or `<cell-dir>/memory/`. `cellctl desk` refuses every role of that cell before a worktree is created. With the file present, the row prints the kit, path, size and sha256. One file named for `worker`, for `worker-objective` and as the role''s `instructions` passes, with one row per kit.'
  - id: "8"
    class: host
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestDispatchKeyAbsent$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestDispatchKeyAbsent'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestDispatchKeyAbsent`. A role with no `dispatch_instructions` launches with no `ASSAY_DISPATCH_INSTRUCTIONS` in its environment, even when the launching shell exported one. When the launching shell exported `ASSAY_CELL_DIR` naming a different directory, every role''s environment, declared or not, carries `ASSAY_CELL_DIR` equal to the cell''s own directory. An undeclared cell''s argv and environment are unchanged from today.'
  - id: "9"
    class: host
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestParseDispatchInstructions$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestParseDispatchInstructions'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestParseDispatchInstructions`. A well-formed value with two kits parses. Each of these is a parse error: a path containing `,`, a path containing `@sha256:`, a repeated kit, a kit outside `DispatchKits()`, a relative path, and a digest that is not 64 lowercase hex. Evidence records a run with the last-`@sha256:` split replaced by a first-occurrence split, in which the `@sha256:`-in-path case fails.'
  - id: 9b
    class: host
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestDispatchRecordInstructionsDigest$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestDispatchRecordInstructionsDigest'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestDispatchRecordInstructionsDigest`. `ValidateDispatchRecord` accepts a `dispatched` line whose `dispatch_instructions_sha256` is null or 64 lowercase hex. It refuses an absolute path, a path with the digest appended, upper-case hex, 63 or 65 hex characters, a value with a space, and a `released` line that sets the field. Evidence records a run with the new `dispatch_instructions_sha256` case kept in `checkRecordField` but its grammar replaced by `ok = true`, in which the path, upper-case and length cases fail. Removing the case would not show this: the `default:` branch (`dispatchrecord.go:295-298`) still refuses the field, so the path case would stay refused for the wrong reason.'
  - id: "10"
    class: host
    tags: [dereference]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run ''^TestShippedExampleDispatchRules$'' -count=1 -v > "${TMPDIR:-/tmp}/r30.out" 2>&1 && grep -F -e ''--- PASS: TestShippedExampleDispatchRules'' "${TMPDIR:-/tmp}/r30.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output holds `--- PASS: TestShippedExampleDispatchRules`. The test is new; the existing `TestRoleContextShippedExample` passes on main without this brief, so it cannot show delivery. The new test asserts that the shipped example''s review role names a `review` entry under `dispatch_instructions` next to `builtin:lean-reviewer`, that the example loads through the real parser, and that the doc''s quoted `[dry-run] env ASSAY_DISPATCH_INSTRUCTIONS=` line matches what the binary prints for it.'
  - id: "11"
    class: host
    run: cd tools/desk && go test ./cmd/cellctl/ ./cmd/deskdispatch/ ./internal/deskkit/ -count=1 && echo PKG-OK
    expect:
      - {kind: stdout, op: contains, value: PKG-OK}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `PKG-OK`. The whole packages pass, including every existing role-context, prompt and kit-text test.
  - id: "12"
    class: model
    tags: [dereference]
    target: '`cellctl desk example-cell worker-desk`'
    text: |-
      What to look at: In a scratch house-kind cell run `worker-desk` on Codex and `pr-review-desk` on Claude Code, each with an `instructions` file holding its own sentinel sentence, and ask each window to quote its role instructions. Pass: each quotes its own sentinel; the Codex version and the binding used (inline key or prompt prefix) match `docs/cellctl-role-context.md`.
      — on a machine with Codex installed, in a scratch house-kind cell, run this role on Codex and a second role (`pr-review-desk`) on Claude Code. Give each an `instructions` file holding a unique sentinel sentence, launch each, and ask the window to quote its role instructions.
      Each window quotes its sentinel sentence. The Codex version and the binding used (inline key or prompt prefix) match what `docs/cellctl-role-context.md` records.
  - id: "13"
    class: host
    run: 'statusgen --root . --lint > "${TMPDIR:-/tmp}/r30-lint.out" 2>&1 && grep -q ''^LINT: PASS'' "${TMPDIR:-/tmp}/r30-lint.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the lint output ends `LINT: PASS`'
  - id: "14"
    class: host
    run: statusgen --root . --consumers --brief desk-containers/30 --delivery 0c5c8fef14f194aac0c7fc58b1a127d0b8f2eb42 --base 51376db7753ddb460a3caada7a30e219dc10e013
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: output, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved'}
    text: run pre-merge on the implementation branch; every declared implementation site and follow-up reference corroborates against the branch diff; the out-of-scope entries stay UNCHECKED and reviewer-owned
  - id: "15"
    class: host
    tags: [dereference]
    run: b=032dfc79d6425b7cdf248d01697991ef1c84d4f3; bad=0; for t in TestCodexRoleInstructions TestCodexUnboundKeysRefused TestDispatchRulesInPrompt TestBinaryDispatchRulesFlow TestDispatchRulesRefusals TestBinaryCheckDispatchRules TestDispatchKeyAbsent TestParseDispatchInstructions TestDispatchRecordInstructionsDigest TestShippedExampleDispatchRules; do if git grep -q "func $t(" "$b" -- tools; then echo "PREEXISTS $t"; bad=1; fi; git grep -q "func $t(" HEAD -- tools || { echo "ABSENT $t"; bad=1; }; done; test "$bad" = 0 && echo NAMES-CHECKED
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output is exactly `NAMES-CHECKED`. Any `PREEXISTS` or `ABSENT` line makes the row exit 1: no test that rows 2–10 (with 9b) name existed at the base, and every one exists at the implementation head.'
  - id: Q1
    class: model
    target: 'Does text bound through `developer_instructions` reach the model in the installed Codex? What settles it: a live role window in a scratch cell with a marker sentence in the instructions file, which the window quotes when asked, recorded with the Codex version (#5794).'
  - id: F1
    class: model
    target: 'Does check 6 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 6: Evidence records a run with the digest comparison removed, in which the mismatch case fails, and a run with the memory place dropped from the shared check, in which the memory and symlink cases fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 30 — Role instructions for Codex windows and dispatched agents

## Context
files:
- `tools/desk/cmd/cellctl/rolecontext.go` — parse and validate `dispatch_instructions`; Codex binding for `instructions`; narrow the non-Claude refusal
- `tools/desk/cmd/cellctl/launch.go` — compose `ASSAY_DISPATCH_INSTRUCTIONS` for the role; add the Codex `instructions` binding to the Codex argv
- `tools/desk/cmd/cellctl/check.go` — per-role `dispatch_instructions` rows; MISS on a missing or unreadable file or an unknown kit
- `tools/desk/cmd/cellctl/desk.go` — the dry-run lines for the new key and the Codex binding
- `tools/desk/cmd/cellctl/rolecontext_test.go` — new and extended tests named in Verify
- `tools/desk/internal/deskkit/dispatchinstructions.go` (planned) — `EnvDispatchInstructions`, the value's grammar and its parser, which reads the existing `deskkit.DispatchKits()`
- `tools/desk/internal/deskkit/dispatchinstructions_test.go` (planned)
- `tools/desk/internal/deskkit/custody.go` (planned) — the file-identity custody check, moved from cellctl and shared
- `tools/desk/cmd/cellctl/rolecontext.go` — `custodyStat`, `writablePlace`, `sessionWritablePlaces`, `sessionWritablePlace` and `refuseSessionWritable` (lines 307–403) move to `deskkit`; cellctl calls the shared one
- `tools/desk/cmd/cellctl/rolecontext_test.go` — lines 1022–1028 replace the moved `custodyStat` seam in `deskkit`
- `tools/desk/cmd/deskdispatch/prompt.go` — quote the file after the class kit
- `tools/desk/internal/deskkit/dispatchrecord.go` — the nullable `dispatch_instructions_sha256` field, its grammar in `checkRecordField`, and the released-line rule
- `tools/desk/cmd/deskdispatch/dispatchrecord.go` — set the digest on a `dispatched` line
- `tools/desk/internal/deskkit/dispatchrecord_test.go` — the digest-grammar test (row 9b)
- `tools/desk/README.md` — §The dispatch record key list
- `tools/desk/cmd/deskdispatch/dispatchinstructions_test.go` (planned)
- `docs/cellctl-role-context.md`
- `tools/cellctl/examples/role-context.json`
- `changelog/desk-containers-30-role-instructions.md` (planned)

facts:
- **What exists.** `CELL_ROLE_CONTEXT` names one operator-owned JSON declaration (`{"version":1,"roles":{<role>:{...}}}`). Its `instructions` key is a file whose text is appended to the role window's system prompt (`--append-system-prompt`). It is not passed to agents the window dispatches. An agent definition with `inherit_instructions: false` (the shipped `builtin:lean-reviewer`) starts without the project's instruction files too, so today a rule that lives only in a role file reaches no dispatched agent at all.
- **Codex today.** A role whose resolved harness is not Claude Code and whose entry is non-empty is refused ("only the Claude Code binding exists"). The Codex argv already carries `-c` overrides from the model policy and ends with the role prompt as its last argument.
- **Custody.** The whole Claude binding travels inline on the command line, which the harness ranks above every settings file a session can write. The declaration and every file it names are refused when they lie under `<cell-dir>/worktrees/`, `<cell-dir>/memory/`, or a tree a `worktrees/` entry leads to. cellctl decides this by file identity, never by spelling: `refuseSessionWritable` (`tools/desk/cmd/cellctl/rolecontext.go:323-403`) resolves the path and compares it and each directory above it with every such place through `os.SameFile`, and fails closed when a place cannot be examined. Writing role rules into a role worktree's `AGENTS.md` (the resident-rules precedent) would put them where the session can edit them, so this brief does not do that.
- **The dispatch side.** deskdispatch assembles each prompt in `assemblePrompt` from the common clauses and one class kit, quoted verbatim, chosen by `--kit` from a closed set (`worker`, `worker-objective`, `review`, `verifier`). A shepherding run is a `--pr` run whose kit is neither `review` nor `verifier` (`workerResume`, `resume.go:42-43`), so it runs with `--kit worker` or `--kit worker-objective`. The kit vocabulary is already shared: `deskkit.DispatchKits()` (`dispatchrecord.go:115`), held equal to the kit map by `TestRecordKitsAgree`. The dispatch record is the closed schema `dispatch-record-v1`. It promises no free-text field, and `ValidateDispatchRecord` enforces that: every string is a fixed token, an identifier or a closed-vocabulary value. An absolute operator path is free text (it carries the account name), so the record may hold the digest but never the path. Its readers tolerate an additive key (`LatestUsageDispatch`: "Unknown fields are tolerated"), so a new nullable field stays under `dispatch-record-v1`. deskdispatch reads no `CELL_*` value today. cellctl already composes one key for it, `ASSAY_REPAIR_ADMISSION` (`deskkit.EnvRepairAdmission`).
- **Codex inline instructions are unverified.** The capability survey records no Codex flag or `-c` key that adds developer instructions inline, and none is assumed here: no key name in this brief is a fact about Codex. That has to be checked against the installed Codex at pickup (Task 2); it is not assumed here.
- **Risk answers and `deskkit`.** The new `deskkit` files hold one env-key name, a value parser that reuses the existing `DispatchKits()` (no new kit list), and the custody check moved unchanged from cellctl. deskdispatch also reads the existing `ASSAY_CELL_DIR`. They handle no credential, token or customer data and make no external write, so the four risk answers stay `no`. The control this brief adds is fail-closed (a refusal when the rules cannot be delivered), and no existing refusal is loosened except the Codex one, which is narrowed to keys that now have a binding.
- **Role names.** Declaration role keys are cellctl's role names. desk-tools/53 plans a rename of one of them and keeps role-keyed cell state readable; the two briefs share no ordering edge. <!-- graph: no edge desk-tools/53 — a role-name rename is read through the same keys either way -->

layering: No new component. The declaration's owner (`cellctl` role context) gains one key and one harness binding. deskdispatch gains one reader. What both sides share (the env-key name, the value grammar and the file-identity custody check) lives in `deskkit` beside the existing `DispatchKits()`, so neither binary restates it (Task 1, Verify 6 and 9).

design-fit:
  owner: cellctl role context (`tools/desk/cmd/cellctl/rolecontext.go`) owns the declaration; deskdispatch owns prompt assembly
  contract: none — the declaration schema is documented in docs/cellctl-role-context.md and has no semantic-owner row; the new key is additive under `version: 1`
  retires: [the blanket "non-Claude harness with a non-empty entry" refusal, narrowed to keys that have no Codex binding]
  weight: verbs +0, flags +0, refusals +5 (deskdispatch - file unreadable, digest mismatch, malformed value (an `ASSAY_CELL_DIR` that is unset, relative or names no existing directory included), file in a session-writable place by the shared file-identity check; cellctl - unknown kit name or a path the value cannot carry; the custody check itself moves, it is not added), record fields +1 (a nullable digest, no free text), rule-text lines +0 (the kits are unchanged; the quoted text is operator-owned and not shipped)
  why-add: The dispatch-time refusals cannot live in cellctl, which has finished by the time a window dispatches; deskdispatch is the only reader at that moment. Two removals were considered. Having cellctl write the text into each dispatched home was rejected, because homes are created after launch and a worktree is session-writable. Leaving the window to paste its own instructions into a dispatch was rejected, because the text would no longer be quoted verbatim or carry a digest. The record field is the only durable trace of which rules a dispatched agent ran under; the prompt is not stored. It holds a digest, never a path, so the record keeps its no-free-text promise. Recording nothing was considered and rejected, because the digest is what ties an agent's behaviour back to an exact file revision.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **The shared value (`deskkit`).** Add `EnvDispatchInstructions = "ASSAY_DISPATCH_INSTRUCTIONS"` and a parser for the value. Add no cell-directory key: deskdispatch reads the existing `cellstop.EnvCellDir` (`ASSAY_CELL_DIR`), which `stampCellMarker` (`cmd/cellctl/reconcile.go:84`, called at `launch.go:141`) already sets on every role window from the cell's own directory, overwriting any inherited value. The custody check compares by file identity, so it needs no separately symlink-resolved spelling of the directory. Reuse the existing `deskkit.DispatchKits()` for the kit names; do not add a second list. Grammar: comma-separated `<kit>=<absolute path>@sha256:<64 lowercase hex>`. Each kit appears at most once, the kit must be in `DispatchKits()`, and the path must be absolute. The entry splits on the last `@sha256:`. A path that contains `,` or `@sha256:` cannot be carried, so the parser rejects any entry that does not split into exactly one kit, one path and one digest, and cellctl refuses to compose such a path (Task 3). Anything else is a parse error. No escaping is added. Then move cellctl's custody check into `deskkit` unchanged in behaviour: `sessionWritablePlaces`, `sessionWritablePlace` and `refuseSessionWritable` become exported `deskkit` functions, and the `writablePlace` type and the `custodyStat` test seam (`rolecontext.go:307-312`) move with them. The seam stays replaceable from tests, and `rolecontext_test.go:1022-1028`, which replaces it to make one directory impossible to examine, now replaces the `deskkit` seam; and the shared check takes the cell directory plus any extra places the caller adds, all compared by file identity. cellctl calls the shared one; no copy stays in cellctl.
2. **Codex binding for `instructions`.** Probe the installed Codex for a command-line way to add developer or system instructions inline.
   - Check explicitly for an inline developer-instructions config key: read `codex --help`, `codex exec --help` and the installed version's config reference for a flag or a `-c` key that sets developer or base instructions.
   - For each candidate, launch once with `-c <key>=<sentinel sentence>` and ask the session to quote its developer instructions. Count a key as bound only when the sentinel comes back; a key that is accepted but never reaches the model is not a binding.
   - Record the version probed, each candidate key and its result in `docs/cellctl-role-context.md`, beside the Claude Code version floor.
   - If an inline key exists, bind `instructions` to it.
   - If none does, bind it by putting the text ahead of the role prompt in the last argument, under a fixed heading that says it is the role's instructions. Do this for both the standing and the cadence form.
   - Either way, the binding is argv-only: nothing is written to disk, and the same declaration composes the same argv on every launch.
   - Narrow the non-Claude refusal: on Codex, `instructions` and `dispatch_instructions` are accepted. Every other non-empty key is still refused and named in the message. A `cursor` role keeps today's refusal for every key.
   - The `[context]` and `[dry-run] context` lines print the source and sha256 for Codex roles too.
3. **`dispatch_instructions` key.** The value is an object mapping a kit name to a file, for example `{"worker": "rules/worker.md"}`.
   - Validate each file like `instructions`: the custody rule, the 64 KiB limit, readable, a regular file. Reject a kit outside `DispatchKits()`, a repeated kit, and a resolved path that contains `,` or `@sha256:` (the value cannot carry it; the message says to rename the file). One file may serve several kits, and may also be the role's `instructions` file: a role whose window and dispatched agents follow the same rules names one file once per use.
   - When the role's entry declares it, `cellctl desk` and `cellctl up` set `ASSAY_DISPATCH_INSTRUCTIONS` in the window environment. The value uses absolute resolved paths and the digest read at launch. Set it on every harness binding, Claude and Codex. The cell directory reaches deskdispatch through the existing `ASSAY_CELL_DIR` marker; nothing new is set for it. A dry run prints it on one line, `[dry-run] env ASSAY_DISPATCH_INSTRUCTIONS=<value> (role-context dispatch_instructions)`, so an adopter can feed the exact launch value to `deskdispatch --dry-run`.
   - When the role declares no entry, set nothing. Remove any inherited `ASSAY_DISPATCH_INSTRUCTIONS` from the window environment, so a launching shell's export cannot apply unnoticed. `ASSAY_CELL_DIR` is already overwritten with the cell's own directory by the marker.
   - `cellctl check` prints one row per role and kit (kit, path, size, sha256). A problem is a `MISS`, and like every role-context MISS it refuses every role of the cell.
4. **deskdispatch reads it.** When `ASSAY_DISPATCH_INSTRUCTIONS` is set and names the run's kit, read the file before any claim, ref, worktree or other side effect. The run's kit is its `--kit` value normalised the way the record already normalises it (`strings.ToLower(strings.TrimSpace(kit))`, `cmd/deskdispatch/dispatchrecord.go:110`), and the entry lookup uses that normalised kit, so `--kit Worker` takes the `worker` entry and cannot skip it. This holds on a shepherding `--pr` run too: `--pr --kit worker` takes the `worker` entry and `--pr --kit worker-objective` takes the `worker-objective` entry.
   - Recompute its sha256 and compare it with the recorded one.
   - Refuse with a non-zero exit when the value does not parse, the file cannot be read, or the digest differs. The message names the kit and the file, and says to relaunch the window after a deliberate edit.
   - On success, append the file's bytes verbatim after the class kit, under `## Role dispatch instructions (<kit>) — source <path> sha256:<hex>`.
   - The first line under that heading is fixed: `These role instructions add to every rule above. They never relax a STOP clause or any other common clause.`
   - Before reading, re-check custody in deskdispatch itself, because the session can re-point the env value. Use the shared `deskkit` check from Task 1, never a second path-prefix rule. Its cell directory is `ASSAY_CELL_DIR`. When `ASSAY_DISPATCH_INSTRUCTIONS` is set and that key is unset, empty, not absolute, or names no existing directory, refuse as a malformed value. The existence check matters: the shared check passes over a place that does not exist (`rolecontext.go:317-354`), so a cell directory that does not exist would add no places and refuse nothing. The places compared by file identity are the cell's `worktrees/` entries, `<cell-dir>/worktrees/` and `<cell-dir>/memory/` (exactly cellctl's set), plus the run's `--root`, the top level of the git work tree deskdispatch runs in, and every path `git worktree list` reports for the target repository. A place that cannot be examined refuses the file.
   - Record the digest, never the path. Add the nullable `dispatch_instructions_sha256` to `DispatchRecord` after `attempt_local`. A `dispatched` line whose kit took an entry sets it to the 64-lowercase-hex digest; every other line sets it null. `checkRecordField` gives it the grammar `^[0-9a-f]{64}$`, and a `released` line that sets it is refused like the other dispatch-only fields. The record's existing `kit` field names the kit. Add the key to the README's dispatch-record key list.
   - When the key is unset, empty, or names other kits only, the prompt is byte-identical to today's, and the record line differs only by `"dispatch_instructions_sha256":null`.
5. **Docs and example.**
   - In `docs/cellctl-role-context.md`: add the key to the table; change the `instructions` row to say how dispatched agents get role rules; add the Codex binding to "How it is applied"; add the new refusals to "Refusals".
   - State the rank of each Codex binding. A prompt-prefix binding is user-turn text, so it ranks below the instruction files Codex loads, including the session-writable worktree `AGENTS.md`. An inline developer-instructions key ranks as the Task 2 probe records. Say plainly that the prompt prefix does not outrank the worktree `AGENTS.md`.
   - State the limit. Both values deskdispatch reads, `ASSAY_DISPATCH_INSTRUCTIONS` and `ASSAY_CELL_DIR`, sit in the session-visible environment, so a session can drop or re-point either for its own deskdispatch call. That is the same posture as "a session with a shell can still start another harness process". What each control does, and no more:
     - The digest catches a file edited or swapped after launch, while the env value is the one cellctl composed. A session that re-points the value can supply a new path and a matching digest.
     - The custody re-check is a refuse-list. It refuses a file only when it lies in a listed place: the cell's role worktrees, `<cell-dir>/worktrees/`, `<cell-dir>/memory/`, the run's `--root`, the top level of the git work tree deskdispatch runs in, and the target repository's `git worktree list` paths. A session-writable place that is not on the list, such as a scratch directory the session makes, is never refused. A session that re-points `ASSAY_CELL_DIR` to another existing directory removes the cell's places from the list.
     - Neither control stops a session that drops the key. The record's digest shows which bytes a dispatched agent received, so a dispatch run without the launch file is visible after the fact.
   - Extend `tools/cellctl/examples/role-context.json` so the review role names a `review` dispatch file next to `builtin:lean-reviewer`. That is the pairing the doc says needs a self-contained prompt.
6. Add the changelog fragment.

## Verify (executable — no prose-only DoD items)

Every test a row names is new. None exists at 032dfc79d6425b7cdf248d01697991ef1c84d4f3, so each fails until the implementation adds it (row 15 checks this).


## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

Verification-Attestation: medici-finance/assay#5466 run=3daa53d6e6907f6b5bc23b96f0679d0a9340b57a5cb658fd5e36d77c0ef00674 source=06b5fd87c1f08931928d3aaf26ab1a59cff33b35 brief=docs/streams/desk-containers/brief-30-role-instructions-for-codex-windows-and-dispatched-agents.md model=claude-opus-5-5 tier=strong

Hand-run rows, mutation runs and diagnoses by the non-implementer verifier, on merged main at 06b5fd87c1f0 (merge 0c5c8fef14f1 delivered the implementation). Host darwin arm64, go 1.27.2, git 2.56.0, statusgen v1.0.73, codex-cli 0.166.0. No row is check:ci, so no container bracket was used. Rows marked "no credit" only explain the witness rows above; they do not satisfy the row.


RISK-VALUE: DERIVED — dispatchInstructionsDigestRe = ^[0-9a-f]{64}$ @ tools/desk/internal/deskkit/dispatchinstructions.go:30 — a sha256 is 32 bytes, which is 64 hex characters, and hex.EncodeToString emits lower case, so the grammar admits exactly the digests the writer produces and refuses any path. The 9b mutation confirms the test discriminates.
RISK-VALUE: DERIVED — dispatchInstructionsDigestSep = "@sha256:" with a LastIndex split @ tools/desk/internal/deskkit/dispatchinstructions.go:26 and :83 — a digest part never contains @, so the last occurrence is always the separator, and the digest grammar then refuses a path that contains the separator. The row 9 mutation confirms the test discriminates.
RISK-VALUE: NAMED, NOT DERIVED — codexInstructionsKey = "developer_instructions" @ tools/desk/cmd/cellctl/rolecontext.go:947 — the key is present in the installed codex-cli 0.166.0 binary, but only row 12's live window shows whether text bound through it reaches the model, and that row could not run here.
Also enumerated, ranked lower because each is a reversible knob or a name with no threshold: EnvDispatchInstructions (dispatchinstructions.go:22), cellMemoryRoot = "memory" (custody.go:20), codexBoundKeys (rolecontext.go:951), dispatchRulesFirstLine (deskdispatch dispatchinstructions.go:31), and the pre-existing roleContextMaxFile = 64<<10 and roleContextMaxArg = 96<<10 (rolecontext.go:62-63).

**VERIFY: BLOCKED** — no acceptance obligation failed. Rows 1-10 and 15 pass in the admitted witness, and the row 3, 6, 9 and 9b mutations each make their test fail. Row 12 (gate:model, live windows) could not run. Rows 11 and 13 could not be checked on this host: row 11 fails only in tests outside the diff, because of the TMPDIR path length, the claude substring in that path and the 10m timeout; row 13's lint is red on desk-tools/37 and desktools-v2/65, and on injected Git config inside the admitted run. Row 14 is pre-merge only; it corroborates against the merge diff.

### Re-verification 2026-11-08 at 2e1ddcbd72c2

Re-run by a non-implementer verifier on merged main at 2e1ddcbd72c2, after a change to the item's inputs. Host darwin arm64, go 1.27.3, git 2.56.0, statusgen v1.0.78, codex-cli 0.166.0. No row is check:ci, so no container bracket was used. The rows ran under statusgen verifyrun with a short scratch TMPDIR outside the home. The witness table below is verifyrun's own output.

Verification-Attestation: medici-finance/assay#5786 run=033532d4bf861e4b1b19397b09caa7d194832b83300821e50980e4fa7755d324 source=2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f brief=docs/streams/desk-containers/brief-30-role-instructions-for-codex-windows-and-dispatched-agents.md model=claude-opus-5-5 tier=strong

statusgen verifyrun --check on the table above: 13 pass, 3 fail, 0 could-not-run or missing, of 16 Verify rows. Rows 12, 13 and 14 are accounted for below. They receive no acceptance credit.


RISK-VALUE: DERIVED — dispatchInstructionsDigestRe = ^[0-9a-f]{64}$ @ tools/desk/internal/deskkit/dispatchinstructions.go:30 — a sha256 is 32 bytes, which is 64 hex characters, and hex.EncodeToString emits lower case, so the grammar admits exactly the digests the writer produces and refuses any path. Unchanged since the earlier 9b mutation showed the test discriminates.
RISK-VALUE: DERIVED — dispatchInstructionsDigestSep = "@sha256:" with a LastIndex split @ tools/desk/internal/deskkit/dispatchinstructions.go:26 and :83 — a digest part never contains @, so the last occurrence is always the separator, and the digest grammar then refuses a path that contains the separator. Unchanged since the earlier row 9 mutation.
RISK-VALUE: NAMED, NOT DERIVED — codexInstructionsKey = "developer_instructions" @ tools/desk/cmd/cellctl/rolecontext.go:947 — only row 12's live window shows whether text bound through this key reaches the model, and that row was not run here.
Also enumerated, ranked lower because each is a reversible knob or a name with no threshold: EnvDispatchInstructions (deskkit dispatchinstructions.go:22), cellMemoryRoot = "memory" (custody.go:20), codexBoundKeys (rolecontext.go:951), dispatchRulesFirstLine (deskdispatch dispatchinstructions.go:31), and the pre-existing roleContextMaxFile = 64<<10 and roleContextMaxArg = 96<<10 (rolecontext.go:62-63).

**VERIFY: BLOCKED** — no acceptance obligation failed. Rows 1-11 and 15 pass in the witness at 2e1ddcbd72c2. Row 12 (gate:model, live interactive windows) was not run. Row 13 is red only on three other briefs' protected tables, which the lint could not examine inside the run. Row 14 is pre-merge only.
### Re-verification 2026-11-10 at 612750a12406

Re-run by a non-implementer verifier on merged main at 612750a12406. Host darwin arm64, go 1.27.3, git 2.56.0, statusgen v1.0.81, codex-cli 0.167.0. No row is check:ci, so no container bracket was used. The rows ran under statusgen verifyrun with a scratch TMPDIR outside the home, given by its resolved path (no symlink). The witness table below is verifyrun's own output. An earlier attempt the same day is discarded (row 11 note below).

Verification-Attestation: medici-finance/assay#5967 run=7193ff5bcc5c788e5c628d2d55c415766131e1423d8c04344f74fe69874cb422 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-containers/brief-30-role-instructions-for-codex-windows-and-dispatched-agents.md model=claude-opus-5-5 tier=strong

statusgen verifyrun on the table above: 13 pass, 2 fail, 1 not selected, of 16 Verify rows. Rows 12, 13 and 14 are accounted for below. They receive no acceptance credit.


RISK-VALUE: DERIVED — dispatchInstructionsDigestRe = ^[0-9a-f]{64}$ @ tools/desk/internal/deskkit/dispatchinstructions.go:30 — a sha256 is 32 bytes, which is 64 hex characters, and hex.EncodeToString emits lower case, so the grammar admits exactly the digests the writer produces and refuses any path. The 9b mutation, re-run at this head, shows the test discriminates.
RISK-VALUE: DERIVED — dispatchInstructionsDigestSep = "@sha256:" with a LastIndex split @ tools/desk/internal/deskkit/dispatchinstructions.go:26 and :83 — a digest part never contains @, so the last occurrence is always the separator, and the digest grammar then refuses a path that contains the separator. The row 9 mutation, re-run at this head, shows the test discriminates.
RISK-VALUE: NAMED, NOT DERIVED — codexInstructionsKey = "developer_instructions" @ tools/desk/cmd/cellctl/rolecontext.go:947 — only row 12's live window shows whether text bound through this key reaches the model; that row was not run, and the installed codex-cli (0.167.0) is newer than the version the doc records its probe on (0.166.0).
Also enumerated, ranked lower because each is a reversible knob or a name with no threshold: EnvDispatchInstructions (deskkit dispatchinstructions.go:22), cellMemoryRoot = "memory" (custody.go:20), codexBoundKeys (rolecontext.go:951), dispatchRulesFirstLine (deskdispatch dispatchinstructions.go:31), and the pre-existing roleContextMaxFile = 64<<10 and roleContextMaxArg = 96<<10 (rolecontext.go:62-63).

**VERIFY: BLOCKED** — no acceptance obligation failed. Rows 1-11, 9b and 15 pass in the witness at 612750a12406 (13 of 16), and the row 3, 6, 9 and 9b mutations each make their test fail. Row 12 (gate:model, live interactive windows) was not run. Row 13 is red only on three other briefs' protected tables, which the offline lint could not examine. Row 14 is pre-merge only.

### Re-verification 2026-11-19 at 44a02f3dc7ab

statusgen verifyrun v1.0.88 on darwin arm64 (go1.27.4, git 2.56.1, codex-cli 0.170.0), host rows only. No row is check:ci, so no container bracket was used. An earlier attempt the same day, which ran beside the mutation runs, was superseded by the witness below.

Verification-Attestation: medici-finance/assay#7153 run=a5317e470f9b3365945f899d9d4826dace14675b2312f10f2adfdbfbff12392b source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desk-containers/brief-30-role-instructions-for-codex-windows-and-dispatched-agents.md model=claude-opus-5-5 tier=strong

statusgen verifyrun --check on the table above: 12 pass, 4 fail, 0 could-not-run/missing, of 16 Verify rows. Rows 11 to 14 are accounted for below. They receive no acceptance credit.


RISK-VALUE: DERIVED — dispatchInstructionsDigestRe = ^[0-9a-f]{64}$ @ tools/desk/internal/deskkit/dispatchinstructions.go:30 — a sha256 is 64 lower-case hex characters as hex.EncodeToString writes it, so the grammar admits exactly the writer's digests and refuses any path. The 9b mutation, re-run at this head, shows the test discriminates.
RISK-VALUE: DERIVED — dispatchInstructionsDigestSep = "@sha256:" with a LastIndex split @ tools/desk/internal/deskkit/dispatchinstructions.go:26 and :83 — a digest never contains @, so the last occurrence is always the separator. The row 9 mutation, re-run at this head, shows the test discriminates.
RISK-VALUE: NAMED, NOT DERIVED — codexInstructionsKey = "developer_instructions" @ tools/desk/cmd/cellctl/rolecontext.go:946 — only row 12's live window shows whether text bound through this key reaches the model. That row was not run, and the installed codex-cli (0.170.0) is newer than the doc's probe version (0.166.0).
Also enumerated, ranked lower because each is a reversible knob or a name with no threshold: EnvDispatchInstructions (deskkit dispatchinstructions.go:22), cellMemoryRoot = "memory" (custody.go:20), codexBoundKeys (rolecontext.go:950), dispatchRulesFirstLine (deskdispatch dispatchinstructions.go:31), and the pre-existing roleContextMaxFile = 64<<10 and roleContextMaxArg = 96<<10 (rolecontext.go:62).

**VERIFY: BLOCKED** — no acceptance obligation failed. Rows 1-10, 9b and 15 pass in the witness at 44a02f3dc7ab (12 of 16), and the row 3, 6, 9 and 9b mutations each make their test fail. Row 12 (gate:model, live interactive windows) was not run (medici-finance/assay#5794). Row 11 fails only under verifyrun's admitted row env, in tests outside this brief's diff, and passes on the host. Row 13 is red only on three other briefs' protected tables. Row 14 is pre-merge only.

### Re-verification 2026-11-24 at 034614a8c462

Host: darwin arm64, go1.27.4, git 2.56.1, statusgen v1.0.92, codex-cli 0.171.0. Since 44a02f3dc7ab two of this brief's deliverable files changed. tools/desk/cmd/deskdispatch/dispatchrecord.go gained 24 lines (recordClaimNamespace), which this brief's rows do not exercise. tools/desk/README.md changed by 154 insertions and 7 deletions, and none of its hunks touches the dispatch-record key list this brief owns (lines 7675 and 7769 at 034614a8c462). Row 12 was left out of the verifyrun selection with --rows, because it launches a live interactive window.

Verification-Attestation: medici-finance/assay#7570 run=52faf4d112e370d9a77e24ed03c17be655665c133ec327809dfb3236fd99b938 source=034614a8c462b094fa7ec9396c4d70f6e6595a80 brief=docs/streams/desk-containers/brief-30-role-instructions-for-codex-windows-and-dispatched-agents.md model=claude-opus-5-5 tier=strong

statusgen verifyrun --check on the table above: 12 pass, 4 fail, 0 could-not-run/missing, of 16 Verify rows. The check counts row 12, which this run did not select, among the four failures. Rows 11 to 14 receive no acceptance credit. The notes below explain them. They are host checks for explanation only and carry no credit.

Row 11 (exit 1 in the witness). The same go test, run on the host from a scratch clone of 034614a8c462 with TMPDIR set to a long scratch path, passes deskdispatch and deskkit. It fails two cellctl tests, and both failures come from the host. TestRemoveStoppedEndpoint cannot bind its unix socket ("bind: invalid argument") because the long TMPDIR pushes the socket path past the platform's length limit. TestResetSymlinkedTMPDIR builds its fixtures under the host's GOTMPDIR, which is outside the symlinked TMPDIR the test expects ("fixture not beneath symlinked TMPDIR"). With a short TMPDIR and GOTMPDIR cleared, both tests pass (ok, exit 0). Neither test file (comms_unix_test.go, reset_paths_test.go) is among the files the delivering merge 0c5c8fef14f1 changed. Remaining act: make these two tests pass under the admitted row environment's TMPDIR and GOTMPDIR (environment, next actor the operator). Open medici-finance/assay#3214 tracks both failure classes. could-not-check.

Row 12 (not selected). This row is a live interactive launch in two role windows (medici-finance/assay#5794). No example-cell exists under this host's cells root. The installed codex-cli is 0.171.0, but docs/cellctl-role-context.md line 188 records its probe on 0.166.0. could-not-run.

Row 13 (exit 1 in the witness, empty output). The same lint on the host exits 1 and ends "LINT: FAIL 3 problem(s)". All three problems name other briefs: desk-tools/37, desktools-v2/65 and forge-neutral/54. For each, the protected-table acceptance transition could not check human authority without --acceptance-forge. No lint line names desk-containers/30. Remaining act: settle each of those three briefs' acceptance authority (environment, next actor the operator). medici-finance/assay#4823 tracks desktools-v2/65, medici-finance/assay#4599 tracks desk-tools/37, and forge-neutral/54 has no tracking issue yet. could-not-check.

Row 14 (exit 2 in the witness). The row is pre-merge only. After the merge, the merge base with origin/main equals HEAD, and on the host all 13 consumer entries report UNCHECKED, unchanged since the merge base. For explanation only, the same command was run in a scratch clone at the delivering merge's second parent 087b1b4b6938, with base db25edeff214 (the merge base of 0c5c8fef14f1's parents). It reported 10 corroborated, 0 disproved and 3 unchecked, exit 0. Remaining act: the brief author gives row 14 a post-merge form (check-definition, next actor the brief author). The class issue medici-finance/assay#6099 tracks it (this instance reported there 2026-11-24). could-not-check.

Mutation checks, run in a scratch clone of 034614a8c462 outside the home. Each unmutated baseline passed (exit 0). Each of the following mutations made its row's test fail (exit 1):
- Row 3: codexUnboundKeys in cellctl rolecontext.go returns nil at once. Failing subtests: memory_dir, tools_off, agents.
- Row 6, mutation a: the digest comparison in the deskdispatch dispatch-rules resolver is disabled. Failing subtest: edited_after_launch.
- Row 6, mutation b: the memory place is removed from the deskkit custody writable places. Failing subtests: under_memory, memory_through_an_outside_symlink.
- Row 9: the last-occurrence split on @sha256: becomes a first-occurrence split. Failing subtest: path_with_@sha256:.
- Row 9b: the dispatch_instructions_sha256 grammar check is replaced by ok = true. Failing subtests: refuses absolute path, refuses path with digest, refuses upper-case hex, refuses 63 hex, refuses 65 hex, refuses space.

Fail-first: no row is risk-bearing. All four frontmatter risk answers are no, and no Verify row carries a risk-bearing tag, so fail-first has no row to run.

RISK-VALUE: DERIVED — dispatchInstructionsDigestRe = ^[0-9a-f]{64}$ @ tools/desk/internal/deskkit/dispatchinstructions.go:30 — hex.EncodeToString writes a sha256 as 64 lower-case hex characters, so the grammar admits exactly the writer's digests and refuses any path. The row 9b mutation at this head shows the test catches a change here.
RISK-VALUE: DERIVED — dispatchInstructionsDigestSep = "@sha256:" with a LastIndex split @ tools/desk/internal/deskkit/dispatchinstructions.go:26 and :83 — a digest never contains @, so the last occurrence is always the separator. The row 9 mutation at this head shows the test catches a change here.
RISK-VALUE: NAMED, NOT DERIVED — codexInstructionsKey = "developer_instructions" @ tools/desk/cmd/cellctl/rolecontext.go:947 — only row 12's live window shows whether text bound through this key reaches the model. That row was not run, and the installed codex-cli (0.171.0) is newer than the doc's probe version (0.166.0).
Also enumerated, ranked lower because each is either a reversible setting or a name with no threshold to derive: EnvDispatchInstructions (deskkit dispatchinstructions.go:22), cellMemoryRoot = "memory" (custody.go:20), codexBoundKeys (rolecontext.go:951), dispatchRulesFirstLine (deskdispatch dispatchinstructions.go:31), and the pre-existing roleContextMaxFile = 64<<10 and roleContextMaxArg = 96<<10 (rolecontext.go:62-63).

**VERIFY: BLOCKED** — no acceptance obligation failed. In the witness at 034614a8c462, 12 of 16 rows pass: rows 1-10, 9b and 15. The row 3, 6, 9 and 9b mutations each make their test fail. Row 12 (live interactive windows) was not run (medici-finance/assay#5794). Row 11's two host failures come from the host's TMPDIR and GOTMPDIR, are in test files outside this brief's diff, and pass with a short TMPDIR. Row 13 is red only because of three other briefs' protected tables. Row 14 is pre-merge only. The outcome record names medici-finance/assay#5794 as its one blocker, because it allows only one. The notes for rows 11, 13 and 14 above name each row's remaining act and its tracking issue.

### Re-verification 2026-12-05 at 9354d68a5d0c

Container lane: verify-runner v1.0.98 (image sha256:0355cf391177), network off, read-only root, home mounted read-only, Go 1.27.4 linux arm64; host darwin arm64, git 2.56.1, statusgen v1.0.98, codex-cli 0.174.0. The admission bracket was opened on the host with the module cache, git history and roster copy, the rows ran in the container with a tmpfs /tmp as HOME and GOCACHE (medici-finance/assay#8422), and the bracket was closed on the host; --bracket-digest reports verdict=match. Since the 2026-11-24 pass at 034614a8c462, this brief's deliverable files changed for two reasons. The review-desk role rename (desk-tools/53) added role-key folding to loadRoleContext, a roleStatePath call for the role worktree, and renamed fixtures and doc examples. The review-checkout retirement work changed the review kit's session tag and home stamping in the deskdispatch dispatch record file and added WorktreeReviewLeaseIdentity to the deskkit one. None of these changes touches the codex binding, the dispatch-rules resolver, the instructions parser or the dispatch_instructions_sha256 grammar that the rows and mutations below exercise. Row 12 was left out of the selection with --rows, because it launches live interactive windows.

Tree-Digest: sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8435 run=f3da8c75a7e39439cb13922117c5235595868091966be72356c81037fd7814f9 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desk-containers/brief-30-role-instructions-for-codex-windows-and-dispatched-agents.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=f3da8c75a7e39439cb13922117c5235595868091966be72356c81037fd7814f9 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 tree=sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e witness=sha256:3623bca6d37e06964f981cf4cc7adeefc9cbb7dfd681501eaf9c2b25f0702548 opened=2026-12-05T00:52:17Z closed=2026-12-05T01:14:12Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

In the container witness at 9354d68a5d0c, 12 of the 15 selected rows pass: rows 1 to 10, 9b and 15. Rows 11, 13 and 14 fail and receive no acceptance credit. Row 12 was not selected. statusgen verifyrun --check on this brief reports 12 pass, 4 fail and 0 could-not-run or missing, of 16 Verify rows, and counts the unselected row 12 among the four failures. The notes below explain the four held rows. Their diagnostics are explanation only and carry no credit.

Row 11 (exit 1 in the witness). The ten tests this brief names all pass as rows 2 to 10 in the same container. For explanation, the same go test was rerun in the same image, with the same flags, on a scratch copy of 9354d68a5d0c outside the home. It exits 1, and every failing test is outside this brief's test list. Three causes were seen. TestOwnIdentityRawGitNoOperatorCredential fails because ssh -G finds no passwd entry for the container's run uid. The version-verb and version-flag subtests of TestCLINonHelpParity and TestKubeCompatParity read "dev" where they expect a stamped "dev-<BUILD>". The deskdispatch review-dispatch and stamp tests (TestReviewDispatchBindsAcquisitionToTheCheckout and the tests listed with it) exit 6 under the container's environment. These match open issues: medici-finance/assay#7192 (the tools/desk suite is red in the offline verify-runner lane), medici-finance/assay#4329 (no passwd entry for the run uid), and class medici-finance/assay#6300 (test suites inherit the caller's environment). The 2026-11-24 host pass failed this row for a different reason, the host TMPDIR (medici-finance/assay#3214).

Row 12 (not selected, could-not-run). This row is a live interactive launch in two role windows (medici-finance/assay#5794). No example-cell exists under this host's cells root. The installed codex-cli is now 0.174.0, but docs/cellctl-role-context.md line 188 still records its probe on codex-cli 0.166.0.

Row 13 (exit 1 in the witness, empty output). The same lint on the host from the home exits 1 and ends "LINT: FAIL 6 problem(s)". All six problems name other briefs: agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. Each problem says the protected-table acceptance transition could not check human authority without --acceptance-forge. No lint line names desk-containers/30. medici-finance/assay#4823 tracks desktools-v2/65 and medici-finance/assay#4599 tracks desk-tools/37. This pass did not look up tracking for the other four.

Row 14 (exit 2 in the witness). The row is pre-merge only. After the merge, the merge base with origin/main is HEAD itself. On the host the command reports COULD-NOT-CHECK, because desk-containers/30 is not in the diff against 9354d68a5d0c, and exits 2. The 2026-11-24 pass reproduced the row's intended form at the delivering merge's second parent 087b1b4b6938 and got 10 corroborated, 0 disproved and 3 unchecked, exit 0. Remaining act: the brief author gives row 14 a post-merge form (class issue medici-finance/assay#6099).

Mutation checks were run at 9354d68a5d0c in a scratch copy outside the home. Each unmutated baseline passed (exit 0), and each mutation below made its row's test fail (exit 1):
- Row 3: codexUnboundKeys in cellctl rolecontext.go returns nil at once. Failing subtests: memory_dir, tools_off and agents.
- Row 6, mutation a: the digest comparison in the deskdispatch dispatch-rules resolver is disabled. Failing subtest: edited_after_launch.
- Row 6, mutation b: the memory place is removed from the deskkit custody writable places. Failing subtests: under_memory and memory_through_an_outside_symlink.
- Row 9: the last-occurrence split on @sha256: becomes a first-occurrence split. Failing subtest: path_with_@sha256:.
- Row 9b: the dispatch_instructions_sha256 grammar check is replaced by ok = true. Failing subtests: refuses absolute path, refuses path with digest, refuses upper-case hex, refuses 63 hex, refuses 65 hex and refuses space.

Fail-first, with the delivering commit 0c5c8fef14f1 (merge of medici-finance/assay#5228): no row is risk-bearing. All four frontmatter risk answers are no, and no Verify row carries a risk-bearing tag, so every row reads base=- not-selected and no base result was produced.

RISK-VALUE: DERIVED — dispatchInstructionsDigestRe = ^[0-9a-f]{64}$ @ tools/desk/internal/deskkit/dispatchinstructions.go:30 — hex.EncodeToString writes a sha256 as 64 lower-case hex characters, so the grammar admits exactly the writer's digests and refuses any path. The row 9b mutation at this head shows the test catches a change here.
RISK-VALUE: DERIVED — dispatchInstructionsDigestSep = "@sha256:" with a LastIndex split @ tools/desk/internal/deskkit/dispatchinstructions.go:26 and :83 — a digest never contains @, so the last occurrence is always the separator. The row 9 mutation at this head shows the test catches a change here.
RISK-VALUE: NAMED, NOT DERIVED — codexInstructionsKey = "developer_instructions" @ tools/desk/cmd/cellctl/rolecontext.go:950 — only row 12's live window shows whether text bound through this key reaches the model. That row was not run, and the installed codex-cli (0.174.0) is newer than the doc's probe version (0.166.0).
Also enumerated, and ranked lower because each is either a reversible setting or a name with no threshold to derive: EnvDispatchInstructions (deskkit dispatchinstructions.go:22), cellMemoryRoot = "memory" (custody.go:20), codexBoundKeys (rolecontext.go:954), dispatchRulesFirstLine (deskdispatch dispatchinstructions.go:31), and the pre-existing roleContextMaxFile = 64<<10 and roleContextMaxArg = 96<<10 (rolecontext.go:62-63).

**VERIFY: BLOCKED** — no acceptance obligation failed. In the container witness at 9354d68a5d0c, 12 of 16 rows pass: rows 1 to 10, 9b and 15. The row 3, 6, 9 and 9b mutations each make their test fail. Row 12 (live interactive windows) was not run (medici-finance/assay#5794). Row 11 is red because of container-lane failures in tests outside this brief's list (medici-finance/assay#7192). Row 13 is red only because of six other briefs' protected tables. Row 14 is pre-merge only (medici-finance/assay#6099). The outcome record names medici-finance/assay#5794 as its one blocker, because it allows only one.

### Re-verification 2026-12-18 at 6c9b2bdfe7d7

Container lane: verify-runner image sha256:41fdda8a038c, network off, read-only root, home mounted read-only, Go 1.27.4 linux arm64; host darwin arm64, git 2.56.1, statusgen v1.0.104, codex-cli 0.179.0. The admission bracket was opened on the host with a new, empty module cache, the git history and the roster copy. The rows ran in the container with a tmpfs /tmp as HOME and GOCACHE (medici-finance/assay#8422). The bracket was then closed on the host, and --bracket-digest reports verdict=match. Since the 2026-12-05 pass at 9354d68a5d0c, this brief's deliverable files changed in three ways:
- The stream README changed.
- cellctl check.go and launch.go isolate the scrubbed launch.
- The deskkit and deskdispatch dispatch-record files and prompt.go add a consumer_receipt_digest field and extend the released-line rule to it.

None of these changes touches the codex binding, the dispatch-rules resolver, the instructions parser or the dispatch_instructions_sha256 grammar that rows 2 to 10 and 9b exercise. Row 12 was left out of the selection with --rows, because it launches live interactive windows.

Tree-Digest: sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9218 run=a580a22c16f1b4b71de92bdbb95190b714ba20724b603d838ab0374699d64caa source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe brief=docs/streams/desk-containers/brief-30-role-instructions-for-codex-windows-and-dispatched-agents.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a580a22c16f1b4b71de92bdbb95190b714ba20724b603d838ab0374699d64caa source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe tree=sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af witness=sha256:afe8e8891b80675da0b1679a225d7290b1834661917ba21f9e8a47b2c434fbb5 opened=2026-12-18T18:26:24Z closed=2026-12-18T18:51:23Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

In the container witness at 6c9b2bdfe7d7, 12 of the 15 selected rows pass: rows 1 to 10, 9b and 15. Rows 11, 13 and 14 fail in the witness. Under brief-rules §37, a witness fail stays a fail, so these three rows earn no acceptance credit, and this pass's verdict is FAIL. Row 12 was not selected, so the witness has no result for it. statusgen verifyrun --check on this brief reports 12 pass, 4 fail and 0 could-not-run or missing, of 16 Verify rows. It counts rows 11, 12, 13 and 14 as the four failures. The causes given below are context only: the diagnostics behind them earn no credit and change no grade.

Row 11 (fail, exit 1 in the witness). All ten tests that this brief names pass as rows 2 to 10 and 9b in the same container. For context, the same go test was run again in the same image with the same flags. It ran on a scratch copy of 6c9b2bdfe7d7 outside the home, and that copy has no git metadata. It exits 1, and every failing test is outside this brief's test list:
- The version-verb subtests of TestCLINonHelpParity and TestKubeCompatParity read "dev" where they expect a stamped "dev-<BUILD>".
- The deskdispatch review-dispatch and stamp tests exit 6. Examples are TestReviewDispatchBindsAcquisitionToTheCheckout, TestDispatchStampKeepsReview and the TestStampOnly family. They cannot resolve which forge serves the repository from the caller's roster and origin remote.
- TestSharedReadLowerScope cannot resolve which forge serves the repository for the same reason.
- TestWorldRecheckRuntime/same-runtime reports a broken pipe.

The witness does not keep the row's output, so the scratch-copy list is the suspected cause, not a proven one. It matches these open issues:
- medici-finance/assay#7192: the tools/desk suite is red in the offline verify-runner lane.
- medici-finance/assay#6300 (class): test suites inherit the caller's environment.

Row 12 (fail per --check: not selected, so the witness has no result). This row needs a live interactive launch in two role windows (medici-finance/assay#5794). No example-cell exists under this host's cells root. The installed codex-cli is now 0.179.0, but docs/cellctl-role-context.md line 188 still records its probe on codex-cli 0.166.0.

Row 13 (fail, exit 1 in the witness, empty output). On the host, the same lint run from the home exits 1 and ends "LINT: FAIL 6 problem(s)". All six problems name other briefs: agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. Each says the protected-table acceptance transition could not check human authority without --acceptance-forge. No lint line names desk-containers/30. medici-finance/assay#4823 tracks desktools-v2/65, and medici-finance/assay#4599 tracks desk-tools/37. Verify-row amendment request: row 13 depends on lint being clean across the whole repository, so other briefs' state decides its grade.

Row 14 (fail, exit 2 in the witness). The row is written to run pre-merge only. After the merge, the merge base with origin/main is HEAD itself. On the host, the command reports COULD-NOT-CHECK, because desk-containers/30 is not in the diff against 6c9b2bdfe7d7, and it exits 2. The 2026-11-24 pass reproduced the row's intended form at the delivering merge's second parent, 087b1b4b6938, and got 10 corroborated, 0 disproved and 3 unchecked, exit 0. Verify-row amendment request: give row 14 a post-merge form, for example --delivery with the delivering merge and --base with its first parent (class issue medici-finance/assay#6099).

No mutation was run again in this pass. The code that rows 3, 6, 9 and 9b test has not changed since 9354d68a5d0c, and at that head each mutation made its row's test fail.

Fail-first with the delivering commit 0c5c8fef14f1 (the merge of medici-finance/assay#5228) does not apply, because no row is risk-bearing. All four frontmatter risk answers are no, and no Verify row carries a risk-bearing tag. Every row therefore reads base=- not-selected, and no base result was produced.

RISK-VALUE: DERIVED — dispatchInstructionsDigestRe = ^[0-9a-f]{64}$ @ tools/desk/internal/deskkit/dispatchinstructions.go:30 — hex.EncodeToString writes a sha256 as 64 lower-case hex characters. The grammar therefore admits exactly the digests the writer produces and refuses any path. This line has not changed since the row 9b mutation showed that the test catches a change here.
RISK-VALUE: DERIVED — dispatchInstructionsDigestSep = "@sha256:" with a LastIndex split @ tools/desk/internal/deskkit/dispatchinstructions.go:26 and :83 — a digest never contains @, so the last occurrence is always the separator. This code has not changed since the row 9 mutation showed that the test catches a change here.
RISK-VALUE: NAMED, NOT DERIVED — codexInstructionsKey = "developer_instructions" @ tools/desk/cmd/cellctl/rolecontext.go:950 — only row 12's live window shows whether text bound through this key reaches the model. That row was not run, and the installed codex-cli (0.179.0) is newer than the doc's probe version (0.166.0).
Also enumerated, and ranked lower because each is either a reversible setting or a name with no threshold to derive:
- EnvDispatchInstructions (deskkit dispatchinstructions.go:22)
- cellMemoryRoot = "memory" (custody.go:20)
- codexBoundKeys (rolecontext.go:954)
- dispatchRulesFirstLine (deskdispatch dispatchinstructions.go:31)
- the pre-existing roleContextMaxFile = 64<<10 and roleContextMaxArg = 96<<10 (rolecontext.go:62-63)

**VERIFY: FAIL** — in the container witness at 6c9b2bdfe7d7, 12 of 16 rows pass: rows 1 to 10, 9b and 15. Four rows fail. Rows 11, 13 and 14 fail in the witness. Row 12 was not run, and --check counts it as a fail. Suspected causes, given as context:
- Row 11: container-lane failures in tests outside this brief's list (medici-finance/assay#7192).
- Row 13: other briefs' protected tables.
- Row 14: the row runs pre-merge only (medici-finance/assay#6099).
- Row 12: it needs live interactive windows (medici-finance/assay#5794).

### Re-verification 2026-12-20 at 1b51cc91c062

Tree-Digest: sha256:0b655944ede2f424b195958c05d8e6ae293e366074c18ba2ccec7f0633e9924b
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9432 run=d4e8ec8db27b76f1692919f0cd467617fdc1d1377aacf7ecefcd159bd7cdfae4 source=1b51cc91c062feaf67deee732e5e70b4e2db36dd brief=docs/streams/desk-containers/brief-30-role-instructions-for-codex-windows-and-dispatched-agents.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d4e8ec8db27b76f1692919f0cd467617fdc1d1377aacf7ecefcd159bd7cdfae4 source=1b51cc91c062feaf67deee732e5e70b4e2db36dd tree=sha256:0b655944ede2f424b195958c05d8e6ae293e366074c18ba2ccec7f0633e9924b witness=sha256:66739eaf8cb0af907930c501aee82521fbdc06a81f478713f960fe88251d4a07 opened=2026-12-20T00:10:55Z closed=2026-12-20T00:43:37Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

In the container witness at 1b51cc91c062, 12 of the 15 selected rows pass: rows 1 to 10, 9b and 15. Rows 11, 13 and 14 fail in the witness. Under brief-rules §37 the witness grade binds, so these three rows earn no acceptance credit. Row 12 was not selected, so the witness has no result for it. The causes below are context only: the diagnostics behind them earn no credit and change no grade.

This is a wake re-verify. Since the 2026-12-18 pass at 6c9b2bdfe7d7, the only deliverable file of this brief that changed is tools/desk/README.md, by one line: the BodyCheck benign-shape registry gains lower-ident-assign (medici-finance/assay#9406). The README's dispatch-record key list is unchanged. rolecontext.go and both dispatchinstructions.go files are unchanged since 9354d68a5d0c. The three packages that row 11 runs did change in 47 files, none of them the code that rows 2 to 10 and 9b test.

Lane: verify-runner image sha256:41fdda8a038c, network off, read-only root, home mounted read-only, tmpfs /tmp as HOME and GOCACHE; host darwin arm64, statusgen v1.0.104. The bracket was opened on the host with a new, empty module cache, the git history and the roster copy, closed on the host, and --bracket-digest reports verdict=match. Row 12 was left out with --rows: its command is a cmd:-marked comment, which close-bracket refuses in a container table (medici-finance/assay#9270).

Two attempts ran on the same admission receipt. In attempt 1 (00:18:54Z to 00:35:34Z, 15 rows executed), row 11 timed out after 10m0s with no verdict while the host was loaded by other verifiers' containers. Under the desk's timeout rule the full selection was re-run once with --timeout 30m as attempt 2 (00:35:53Z to 00:43:06Z, 15 rows executed). Attempt 1 is discarded and its witness was never closed. The table above is attempt 2. Its rows 1 to 10, 9b, 13, 14 and 15 grade the same as in attempt 1.

Row 11 (fail, exit 1 in the witness). All ten tests that this brief names pass as rows 2 to 10 and 9b in the same witness. The witness does not keep the row's output, so the failing tests are not known. For context, the same go test command was run three more times in the same image with the same mounts and module cache, outside verifyrun: once with the container's environment, once with only the variables an admitted row keeps (a fresh HOME and TMPDIR, the git pins), and once with that HOME also holding the roster copy. All three exit 0 with ok for cellctl, deskdispatch and deskkit. So the failure did not reproduce outside the admitted verifyrun row, and its cause is not identified. This differs from the scratch-copy failures the 2026-12-18 pass listed. The open issue that tracks the tools/desk suite in the verify-runner lane is medici-finance/assay#7192. Because the cause is not established as the lane, the fail stands as a fail.

Row 12 (could-not-run: not selected, no witness verdict). The row needs live interactive Codex and Claude Code role windows (medici-finance/assay#5794). The installed codex-cli is 0.179.0, but docs/cellctl-role-context.md line 188 still records its probe on codex-cli 0.166.0.

Row 13 (fail, exit 1 in the witness, empty output). For context, the same lint run in the same image, with the same git-history mount and a roster copy, exits 1 and ends "LINT: FAIL 6 problem(s)". All six problems name other briefs: agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. Each says the protected-table acceptance transition could not check repository authority because origin has no single fetch URL (medici-finance/assay#4823). On the host, the same lint from the home names the same six briefs, there because human authority needs --acceptance-forge (medici-finance/assay#4823; medici-finance/assay#4599 tracks desk-tools/37). No lint PROBLEM names desk-containers/30. Verify-row amendment request: row 13 depends on lint being clean for the whole repository, not for this brief.

Row 14 (fail, exit 2 in the witness). The row is written to run pre-merge only. After the merge, the merge base with origin/main is HEAD itself. On the host the command reports "COULD-NOT-CHECK: assay:assay:desk-containers:30 is not in the diff against 1b51cc91c062…" and exits 2 (medici-finance/assay#6099). Verify-row amendment request: give row 14 a post-merge form, for example --delivery with the delivering merge and --base with its first parent.

statusgen verifyrun --check on this brief reports 12 pass, 4 fail and 0 could-not-run or missing, of 16 Verify rows. It counts rows 11, 12, 13 and 14 as the four failures: row 12 has no witness row, and --check counts it as a fail. The counts match this table row for row.

No mutation was run again in this pass. The code that rows 3, 6, 9 and 9b test has not changed since 9354d68a5d0c, and at that head each mutation made its row's test fail.

Fail-first with the delivering commit 0c5c8fef14f1 (the merge of medici-finance/assay#5228) does not apply, because no row is risk-bearing. All four frontmatter risk answers are no, and no Verify row carries a risk-bearing tag.

RISK-VALUE: DERIVED — dispatchInstructionsDigestRe = ^[0-9a-f]{64}$ @ tools/desk/internal/deskkit/dispatchinstructions.go:30 — hex.EncodeToString writes a sha256 as 64 lower-case hex characters, so the grammar admits exactly the digests the writer produces and refuses any path. Unchanged since the row 9b mutation showed that the test catches a change here.
RISK-VALUE: DERIVED — dispatchInstructionsDigestSep = "@sha256:" with a LastIndex split @ tools/desk/internal/deskkit/dispatchinstructions.go:26 and :83 — a digest never contains @, so the last occurrence is always the separator. Unchanged since the row 9 mutation showed that the test catches a change here.
RISK-VALUE: NAMED, NOT DERIVED — codexInstructionsKey = "developer_instructions" @ tools/desk/cmd/cellctl/rolecontext.go:950 — only row 12's live window shows whether text bound through this key reaches the model. That row was not run, and the installed codex-cli (0.179.0) is newer than the doc's probe version (0.166.0).
Also enumerated, and ranked lower because each is either a reversible setting or a name with no threshold to derive:
- EnvDispatchInstructions = "ASSAY_DISPATCH_INSTRUCTIONS" (deskkit dispatchinstructions.go:22)
- cellMemoryRoot = "memory" (custody.go:20)
- codexBoundKeys (rolecontext.go:954)
- dispatchRulesFirstLine (deskdispatch dispatchinstructions.go:31)
- the pre-existing roleContextMaxFile = 64<<10 and roleContextMaxArg = 96<<10 (rolecontext.go:62-63)

**VERIFY: FAIL** — in the container witness at 1b51cc91c062, 12 of 16 rows pass: rows 1 to 10, 9b and 15. Four rows fail: rows 11, 13 and 14 fail in the witness, and row 12 was not run and --check counts it as a fail. Context, not regrade:
- Row 11: suite fail inside the admitted row only; it passes in the same image outside verifyrun; cause not identified (lane tracker medici-finance/assay#7192).
- Row 13: other briefs' protected tables, could-not-check (medici-finance/assay#4823).
- Row 14: the row runs pre-merge only (medici-finance/assay#6099).
- Row 12: needs live interactive windows (medici-finance/assay#5794).

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
