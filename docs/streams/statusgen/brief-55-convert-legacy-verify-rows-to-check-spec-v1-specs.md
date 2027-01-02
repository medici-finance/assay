---
brief: assay:assay:statusgen:55
title: Convert legacy Verify rows to check-spec-v1 specs
why: >-
  Hundreds of briefs already carry Verify tables written as shell strings. A typed check format
  helps only once those rows are in it, and converting them by hand is slow and invites guessed
  expectations. A dry-run converter that turns each mechanical row into a check-spec-v1 spec,
  marks what it cannot read instead of guessing, and reports the convertible fraction with the
  rest grouped by reason shows exactly how much of the corpus moves cleanly and what blocks the
  remainder, before anyone writes a file.
wave: 2
depends: ["statusgen/54"]
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  The converter copies text from existing Verify rows into new committed, public spec files. A
  row that names a credential variable or embeds a secret would carry it into a spec, and into
  every run of that spec, since check-spec-v1 passes the environment whole. The converter must
  never emit a credentials field and must route any credential-shaped content to a refusal, and
  statusgen/54's credential lint must refuse what slips through. The mapping must also keep two
  existing controls. A row that needs a host or service never lands on the lane CI re-runs. An
  unwitnessed risk-bearing row is never made valid by a guard. The human confirms the closed
  reason-code set and how an unwitnessed row's `discriminates` field is filled.
decision-trigger: start
issues: []
schema: brief-v2
version: 2
id: 3fd412d6-d120-4f60-a6e5-18becbdbcd39
outcome: none
authored: 2026-12-19 by an authoring worker (authoring-only PR)
sources:
  - 'statusgen: Convert legacy Verify rows to check-spec-v1 specs'
  - "freshness-checked 2026-12-19 @ 182915c2c5 (origin/main): no `checks` verb in statusgen/main.go; the row reader is briefdoc.VerifyTable / CompileVerification (statusgen/briefdoc/verification.go:716, :796); 679 tracked brief files under docs/streams/, whose first Verify-table headers take six shapes (`# | Class | Command | Expect` 382, `# | Command | Expect` 130, `# | Command | Expect | Class` 122, `# | Class | Shell | Command | Expect` 20, `# | Class | Env | Command | Expect` 17, `# | Command | Expect | Class | Shell` 8)"
exec-tier: strong
exec-tier-why: (a) mapping each row shape and Expect clause to a typed matcher, and choosing what is a refusal, is design the facts bound but do not fully specify; (b) correctness depends on agreeing with statusgen's existing row classifier and the check-spec-v1 validator across every row shape in the tree
consumers:
  - "statusgen/checksconvert.go: follow-up statusgen/55 (this brief; the converter and its report)"
  - "statusgen/main.go: follow-up statusgen/55 (this brief; dispatch for `statusgen checks convert`)"
  - "spec/check-spec-v1.md: follow-up statusgen/55 (this brief; a Conversion section documenting the recognisers and the closed reason-code set)"
  - "briefs whose rows are converted with `--write`: out-of-scope (this brief ships the verb and runs it dry; writing specs into a stream is that stream's own reviewed change)"
files:
    - statusgen/checksconvert.go
    - statusgen/checksconvert_test.go
    - statusgen/checksconvert-mutations.json
    - statusgen/testdata/checksconvert/
    - statusgen/main.go
    - spec/check-spec-v1.md
    - changelog/statusgen-55-checks-convert.md
checks:
  - id: "1"
    class: ci
    tags: [dereference, risk-bearing]
    run: 'cd statusgen && go test . -run ''^TestChecksConvertGolden$'' -count=1 -v > "${TMPDIR:-/tmp}/sg55-r1.out" 2>&1 && grep -E ''^--- PASS: TestChecksConvertGolden \('' "${TMPDIR:-/tmp}/sg55-r1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestChecksConvertGolden'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestChecksConvertGolden" — every golden brief converts to byte-identical expected specs and report; every emitted spec passes statusgen/54''s validator; the corpus covers each Class value, each Shell value, each Env kind, a script row, a `cmd:` marker row, and each decided Expect clause kind, and the test fails if any of those is missing from the corpus. A `gate:model` golden row emits `lane: model`, `witness: non-implementer` and `environment: {kind: tree}`, and that spec passes the validator. Golden rows contain no row that resolves to a reason code; those live under `negative/` (row 2)'
  - id: "2"
    class: ci
    tags: [mutation, risk-bearing]
    run: 'cd statusgen && go test . -run ''^TestChecksConvertRefusals$'' -count=1 -v > "${TMPDIR:-/tmp}/sg55-r2.out" 2>&1 && grep -E ''^--- PASS: TestChecksConvertRefusals \('' "${TMPDIR:-/tmp}/sg55-r2.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestChecksConvertRefusals'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestChecksConvertRefusals" — each negative brief''s malformed rows are listed with exactly their reason code and none is counted convertible; a `credential-reference` row produces no spec text; an undecided Expect produces a `TODO(convert:expect-undecided)` field, never a guessed matcher; a `check:ci` row with a `host` Env is listed under `class-env-conflict`; a classed `check` row with no Env cell, and every row of a legacy table with no Class column, are listed under `environment-unstated`; an unwitnessed `live`-tagged row, and an unwitnessed row of a brief answering a risk question yes, are both listed under `risk-bearing-unwitnessed` and never carry a guard. Golden asserts in the same test: a `check` row with Env `service:pg-local:DEVENV_PGHOST,DEVENV_PGPORT` converts to `lane: env` with both declared names; no emitted spec from a `host` or `service` Env row has `lane: offline`'
  - id: "3"
    class: ci
    tags: [dereference]
    run: 'cd statusgen && go test . -run ''^TestChecksConvertReasonSet$'' -count=1 -v > "${TMPDIR:-/tmp}/sg55-r3.out" 2>&1 && grep -E ''^--- PASS: TestChecksConvertReasonSet \('' "${TMPDIR:-/tmp}/sg55-r3.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestChecksConvertReasonSet'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestChecksConvertReasonSet" — the reason codes listed in the spec''s Conversion section equal the Go constant list, in order, and every code is produced by at least one negative fixture'
  - id: "4"
    class: ci
    run: 'cd statusgen && go test . -run ''^TestChecksConvertNoExec$'' -count=1 -v > "${TMPDIR:-/tmp}/sg55-r4.out" 2>&1 && grep -E ''^--- PASS: TestChecksConvertNoExec \('' "${TMPDIR:-/tmp}/sg55-r4.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestChecksConvertNoExec'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestChecksConvertNoExec" — after a dry run and a `--write` over the golden corpus with `CONVERT_MARKER` set to a temporary path, the marker file does not exist; `checksconvert.go` imports neither `os/exec` nor `syscall`'
  - id: "5"
    class: ci
    tags: [mutation]
    run: 'cd statusgen && go test . -run ''^TestChecksConvertWrite$'' -count=1 -v > "${TMPDIR:-/tmp}/sg55-r5.out" 2>&1 && grep -E ''^--- PASS: TestChecksConvertWrite \('' "${TMPDIR:-/tmp}/sg55-r5.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestChecksConvertWrite'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestChecksConvertWrite" — a dry run writes no file; `--write` writes the expected paths; a second `--write` exits 1 naming the existing path and changes nothing; `--write --overwrite` rewrites byte-identical files; two dry runs print identical bytes'
  - id: "6"
    class: host
    tags: [flow]
    run: 'd=$(mktemp -d "${TMPDIR:-/tmp}/sg55-cv.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" checks convert --root . --root statusgen/testdata/checksconvert/root-b > "$d/out" 2>&1 && grep -qE ''^convertible: [0-9]+/[0-9]+ \([0-9.]+%\)$'' "$d/out" && grep -qE ''^remainder [a-z-]+: [0-9]+$'' "$d/out" && grep -qE ''^root statusgen/testdata/checksconvert/root-b: [0-9]+/[0-9]+$'' "$d/out" && test -z "$(git status --porcelain -- docs statusgen/testdata)" && grep -E ''^convertible: '' "$d/out" && grep -E ''^remainder '' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a dry run over this repository's tree and a second root prints the convertible fraction, at least one remainder line, and the per-root line, writes nothing, and the last lines show the fraction and remainder by reason
  - id: "7"
    class: host
    tags: [mutation]
    run: 'd=$(mktemp -d "${TMPDIR:-/tmp}/sg55-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec checksconvert-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE ''^Totals: 1[1-3] caught, 0 NOT CAUGHT, 0 could-not-mutate'' "$d/out"'
    expect:
      - {kind: stdout, op: contains, value: '0 NOT CAUGHT, 0 could-not-mutate'}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains "0 NOT CAUGHT, 0 could-not-mutate" — the eleven Task 7 mutants are each caught (the positive control is reported on its own line, not in `Totals`)
  - id: "8"
    class: host
    tags: [flow]
    run: test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && d=$(mktemp -d "${TMPDIR:-/tmp}/sg55-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/55 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, [0-9]+ unchecked, 0 brief\(s\) claiming nothing$'}
      - {kind: stdout, op: regex, value: '\A(?:[^ \n][^\n]*\n|\n| {16}[^\n]*\n|  CORROBORATED [^\n]*\n|  UNCHECKED [^\n]*: ?(?:out-of-scope)\b[^\n]*\n)*\z'}
      - {kind: exit, op: unknown, value: "2"}
    text: 'post-merge: `ASSAY_DELIVERY_SHA` is the merged delivery commit and `ASSAY_DELIVERY_BASE_SHA` its first parent. Each `consumers:` path routed to this brief is corroborated by the delivery diff; the out-of-scope entry stays a review judgment'
    unmatched:
      - The out-of-scope entry (reviewer).
---

# Brief 55 — Convert legacy Verify rows to check-spec-v1 specs

## Context
files: statusgen/checksconvert.go (planned), statusgen/checksconvert_test.go (planned), statusgen/checksconvert-mutations.json (planned), statusgen/testdata/checksconvert/** (planned), statusgen/main.go, spec/check-spec-v1.md, changelog/statusgen-55-checks-convert.md (planned)
facts:
- Head: statusgen/54. <!-- graph: encoded statusgen/54→statusgen/55 --> This verb validates every spec it emits with statusgen/54's validator and counts a spec as convertible only when that validator accepts it, so it cannot start before /54 lands. Nothing else blocks it.
- Row reading (read 2026-12-19 @ 182915c2c5). The converter reuses statusgen's own readers and adds no second parser. These are the recognisers it must cover, each from the real classifier:
  - **Table and columns.** `VerifyTable` / `CompileVerification` (`statusgen/briefdoc/verification.go:716`, `:796`) find columns by header name (`#`, `Class`, `Shell`, `Env`, `Command`, `Expect`) in any order. A table with no Command column yields no rows; a row shorter than the header is skipped.
  - **Class.** `resolveRowClass` (`statusgen/rowclass.go:227`): `check:ci`, `check`, `check:cluster`, `gate:model`, `gate:human`; a table with no Class column means every row is `check`. Obligation tokens after the class (`+mutation`, `+flow`, `+dereference`, `+neighbour`) are split by `SplitRowClassCell` (`verification.go:679`).
  - **Shell.** `resolveRowShell` (`statusgen/rowclass.go:317`): `sh` (default), `cmd`, `pwsh`.
  - **Env.** `tree`, `host[:<name>]`, `service:<name>[:<NAME>,…]` (declared names split by `splitRowEnvNames`, `rowclass.go:474`), `cluster:<name>`. `rowEnvKindProblem` (`rowclass.go:630`, issue #6065) refuses a `check:ci` row with a non-tree Env, because CI re-runs that class network-off on the checkout alone. In a table that has an Env column it also refuses a classed `check` or `check:cluster` row with an empty Env cell. The rule runs only for tables with an Env column (`rowclass.go:539`), so today a classed `check` row in a table with no Env column passes.
  - **Script rows.** `docs/streams/<stream>/verify.d/brief-NN/row-K.sh` (`statusgen/rowclass.go:41`).
  - **Command.** `VerifyCommand` (`verification.go:444`): the first `cmd:` span, else the first code span. `ProseLedCommandWhy` (`:539`) refuses a prose mention, a shell comment or a shell no-op (`ShellNoOp`, `ShellCommentOnly`, `:596`, `:630`).
  - **Expect.** `parseExpect` (`statusgen/verifyrun.go:595`): a leading or marked `exit N`; `output is \`X\`` (exact line); `output is \`N\` or more` / `≥ N` / `>= N` / `at least N` (a floor); `exit N (could-not-check)`; output, stdout or stderr contains or does not contain literals (`statusgen/expectcontains.go:77`, with `--- PASS: Name` anchored); prose alone leaves the result undecided.
  - **Row tags and gates.** The risk-bearing tag regex (`statusgen/unrun.go:108`), fail-first witnesses in Evidence (`statusgen/failfirst.go`), and consumer-gate rows that run `statusgen --consumers` (`consumerRangeWhy`, `statusgen/consumerdelivery.go:123`).
- Corpus size: 679 brief files, six header shapes (see `sources:`). Every shape above occurs in the tree, so a converter that skips one silently drops a measurable share.
- A legacy row records no intent sentence and, unless its Evidence holds a fail-first witness, no claim that it fails before the change. Both fields are required by check-spec-v1, so how they are filled is a rule the converter states, not a guess it makes (Task 3).
layering: no new component. One Go file in the statusgen package beside statusgen/54's validator, one verb in the existing dispatcher, one section added to the spec.
design-fit:
  owner: statusgen/checksconvert.go
  contract: spec/check-spec-v1.md, Conversion section (added here)
  retires: []
  weight: "verbs +1 (`checks convert`); flags +3 (`--root` repeatable, `--write`, `--overwrite`); refusals: the closed reason-code set in Task 4"
  why-add: hand conversion of several thousand rows guesses expectations and cannot be measured; a converter that refuses rather than guesses gives the measured fraction this format needs before anyone commits to it.

## Human decision
A converter will turn each existing Verify row into a typed check file. Two of the fields a check
needs are not written in any legacy row. The intent sentence is copied word for word from the
row's Expect cell (the descriptive text after its first ` — `, or the whole cell), never
paraphrased. The other field says whether the check must fail before the change. Where the brief's
Evidence holds a recorded fail-first witness for the row (red at base), the converter writes
`discriminates: base`. A risk-bearing row with no witness is never given a guard, under either
option. A row is risk-bearing when the fail-first-closure gate holds it: its brief answers a risk
question yes, or the row carries the risk-bearing tag. Such a row gets a
`TODO(convert:risk-bearing-unwitnessed)` field and is counted as not convertible, because the
gate it answers to needs a base failure that no recorded fact supplies. For every other row with
no witness, the converter must do one of two things.

Options:
1. **Write a fixed guard reason** (recommended): `discriminates: {guard: "legacy row: no
   fail-first witness recorded"}`. The spec is valid and the reason is a recorded fact, visible
   to every reviewer, not a claim about the row. The convertible fraction then reflects what the
   converter could read.
2. **Write a TODO and count the row as not convertible** under reason
   `discriminates-unrecorded`. Stricter, but most of the corpus would then report as not
   convertible for a reason no tool can fix, which hides the reasons that can be fixed.

Under either option, expect a large `environment-unstated` remainder. A `check` row says nothing about its environment unless the table has an Env column, and many legacy tables have none. Every row in a table with no Class column is legacy `check` and also has no Env. The converter does not guess the checkout alone is enough for those rows, so they count as not convertible until someone states their environment.

Default if no answer: none — blocks until answered.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- Never execute a row command, a script row or anything a row names. The converter reads text only.
- Never guess a matcher from prose. A cell `parseExpect` leaves undecided becomes a marked TODO and a reason code.
- Never emit a `credentials` field. Never run `--write` against a real stream in this brief; the golden corpus is synthetic.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Verb.** `statusgen checks convert --root DIR [--root DIR…] [--write [--overwrite]]`. Dry run by default: print each spec it would write and the report, and write nothing. `--write` writes each spec to `docs/streams/<stream>/checks/<NN>/<row>.yaml` under its root, and refuses (exit 1, naming the path) when the file exists, unless `--overwrite`. Output is deterministic: roots, streams, briefs and rows in sorted order, maps written with sorted keys, so two runs print identical bytes and a second `--write --overwrite` rewrites identical files.
2. **Recognisers.** Read rows only through `VerifyTable` / `CompileVerification`, `resolveRowClass`, `resolveRowShell`, `splitRowEnvNames`, `VerifyCommand`, `ProseLedCommandWhy` and `parseExpect`, and cover every shape in Context facts. Map class and Env as follows. `check` and `check:ci` stay distinct, and no row whose Env names a host or service ever reaches `lane: offline`:
   - `check:ci` with Env `tree`, or with no Env column → `lane: offline`, `witness: ci`, `environment: {kind: tree}`.
   - `check:ci` with a `host`, `service` or `cluster` Env → no spec; reason `class-env-conflict`. `rowclass.go:630` refuses this row today.
   - `check` with Env `tree` → `lane: offline`, `witness: non-implementer`, `environment: {kind: tree}`.
   - `check` with Env `host[:<name>]` → `lane: env`, `witness: non-implementer`, `environment: {kind: host, name}`.
   - `check` with Env `service:<name>[:<NAME>,…]` → `lane: env`, `witness: non-implementer`, `environment: {kind: service, name, declared: [<NAME>…]}`. Every declared name is carried, never dropped.
   - `check` with no Env cell, or an unclassed row (legacy `check`) → `TODO(convert:environment-unstated)`. Nothing in the row says whether the checkout alone is enough, and the converter does not guess.
   - `check:cluster`, or a `cluster:` Env cell on a `check` row → `lane: cluster`, `witness: non-implementer`, `environment: {kind: cluster, name}`.
   - `gate:model` with Env `tree` or no Env → `lane: model`, `witness: non-implementer`, `environment: {kind: tree}`. A model judgment reads the checkout and needs no host. `gate:model` with any other Env → no spec; reason `class-env-conflict`.
   - `gate:human` → `lane: human` with no `run`.
   - The obligation words split from the Class cell become `obligations`. `risk-bearing` is true when the brief answers any risk question yes or the row matches the risk-bearing tag (the same predicate as `failFirstRiskyIDs`, `statusgen/failfirst.go:182`).

   A command with no shell operator becomes a plain argv; any other command becomes `argv: [sh, -c, <command>]` with `shell: true` (`pwsh` / `cmd` rows use their own interpreter's flag). A script row becomes `argv: [sh, <script path>]`. Each decided `parseExpect` clause becomes its typed matcher (`exit`, `stdout.equals`, `stdout.lines >=`, `stdout.regex` for an anchored contains, and so on). Every spec carries `converted-from: <stream>/<NN>#<row>`.
3. **Fields no row states.** `intent` is copied verbatim per the Human decision. `discriminates` is `base` when the brief's Evidence holds a fail-first witness red at base for the row. A risk-bearing row with no witness gets `TODO(convert:risk-bearing-unwitnessed)` under either option. Any other row follows the decided option. `image` is the lock file's default runner image name; `sources` is `[{repo: subject, mount: .}]`; `triggers` is empty.
4. **Refusals and TODOs.** A row that yields no spec, or whose spec statusgen/54's validator refuses, is listed as `<stream>/<NN>#<row>: <reason>`. A non-mechanical field is written as `TODO(convert:<reason>)`, which the validator refuses, so the row is counted under that reason. The reasons are a closed set, documented in the spec's Conversion section and mirrored by one Go constant list: `table-no-command-column`, `row-short`, `command-missing`, `command-prose-led`, `command-metavar` (an unsubstituted `<placeholder>`), `class-env-conflict`, `environment-unstated`, `risk-bearing-unwitnessed`, `expect-undecided`, `gotest-unanchored`, `credential-reference` (the command or Expect names a credential-shaped variable or holds a credential-shaped value; the row gets no spec text at all), `spec-invalid` (the validator refused for another rule; its rule id is printed).
5. **Report.** After the specs: `convertible: <valid>/<rows> (<pct>%)` over all roots, then one `remainder <reason>: <n>` line per reason with a non-zero count, in the closed set's order, then the per-root line `root <path>: <valid>/<rows>`. Exit 0 on a completed dry run whatever the fraction; exit 1 only for a refused overwrite; 2 on usage; 3 when a root cannot be read.
6. **Corpus.** Under `statusgen/testdata/checksconvert/`: `golden/` (synthetic briefs covering every recogniser in Task 2, each with its expected specs and report), `negative/` (one brief per reason code, each with malformed rows), and `root-b/` (a second root for the multi-root report). One golden row's command is `touch "$CONVERT_MARKER"`.
7. **Pin it.** `statusgen/checksconvert-mutations.json` with the positive control and these eleven mutants:
   - map an undecided Expect to `exit 0`
   - drop the prose-led refusal
   - overwrite without `--overwrite`
   - emit a `credentials` field
   - skip the validator when counting
   - drop `converted-from`
   - iterate rows in map order
   - map a `host` or `service` Env row to `lane: offline`
   - drop the declared service names
   - write the guard for a risk-bearing unwitnessed row
   - drop the obligation words
8. Add the Conversion section to `spec/check-spec-v1.md` (planned). Write the changelog fragment.

## Verify (executable — no prose-only DoD items)

Pre-mortem (what goes wrong if this ships wrong, and which row catches it):

| Failure mode | Caught by |
|---|---|
| A prose Expect is turned into `exit 0`, so a converted check passes on anything | rows 2, 7 |
| A row shape the classifier knows is skipped, so the fraction silently drops part of the tree | row 1 (coverage assertion) |
| A credential named in a legacy row is copied into a public spec | rows 2, 7 (and statusgen/54's credential lint on every emitted spec) |
| The converter runs a row command while reading it | row 4 |
| A second `--write` clobbers a hand-edited spec | rows 5, 7 |
| Output order varies between runs, so a re-run shows spurious diffs | rows 5, 7 |
| A spec the validator refuses is counted as convertible | rows 1, 7 |
| The documented reason codes drift from the ones the code emits | row 3 |
| The multi-root report cannot be computed by running the verb | row 6 |
| A host- or service-bound row is put on the offline lane or loses its declared names, so CI re-runs it without its environment and nobody witnesses it where the environment exists | rows 2, 7 (and statusgen/54's `lane-environment` rule on every emitted spec) |
| An unwitnessed risk-bearing row becomes a valid guard spec, so the fail-first-closure gate's row is satisfied without a base failure | rows 2, 7 (and statusgen/54's `guard-risk-bearing` rule) |
| The obligation words or the risk-bearing tag are dropped in conversion | rows 1, 7 |
| A class mapping emits a spec that statusgen/54's own rules refuse (for example a `gate:model` row with no environment), so that class can never count as convertible | row 1 (the `gate:model` golden row must validate) |
| Rows with no stated environment are guessed onto the offline lane, which inflates the fraction | row 2 (`environment-unstated`, including the table with no Class column) |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter — a risk answer is yes). Human gate is MANDATORY. Reviewer records verdict + date in the stream README table.
