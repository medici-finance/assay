---
brief: assay:assay:statusgen:50
title: Declared, path-checked row inputs for admitted verify rows
why: >-
  An admitted verify run removes every input a row did not get through a reviewed channel, so a
  row that needs the path of a sibling checkout (a second repository it compares against, or a
  map of named checkouts) is recorded could-not-run on every attempt. Several briefs are held this
  way, and each re-verify spends a strong-tier verifier run to learn nothing new. Today the only
  ways in are commit ids, one replay file and service names. This adds one reviewed channel: the
  row declares each name it needs, and the run passes a value only after checking that it is a real
  path inside a root the operator named. Nothing a row did not declare, and no free-form string,
  gets in.
wave: 1
depends: []
unblocks: []
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  This widens the admitted row environment, the boundary that keeps credentials and ambient tool
  configuration out of verify rows whose output lands in public Evidence. A name check that admits
  one class too many, or a value check that lets a string through as a path, hands a row an input
  nobody reviewed. The human confirms the declaration grammar, the refused-name classes, the
  input-root rule and the exclusion of fetched-content inputs.
decision-trigger: creation
issues: []
schema: brief-v2
version: 1
id: fed5efed-1fa2-42aa-b43a-3872920d26a8
outcome: none
authored: 2026-12-14 by the intake desk (class brief for a held-row-input decision)
sources:
  - "#7471 (precedent: the cohort replay admission, one checked path input, decided on #7454)"
  - "#8271 (precedent: per-row declared names, origin record and redaction set; verifyrun-services/02)"
  - "freshness-checked 2026-12-14 @ 12b25035d3 (origin/main): admittedRowEnv still scrubs the whole ASSAY_* family; the only named inputs are the commit-id inputs, ASSAY_COHORT_REPLAY and declared ASSAY_TEST_* names on service rows; no verifyrun flag names an input root; declared names are legal on service:<name> cells only"
exec-tier: strong
exec-tier-why: (b) the declaration grammar is read by the lint, the admission scrub and the row runner, which must agree; (c) it is admission plumbing, where a wrong containment check passes the brief's own happy-path tests
consumers:
  - "statusgen/rowclass.go: follow-up statusgen/50 (this brief; the Env-cell grammar gains kinded declarations on host:<name> cells, and the lint arm checks them)"
  - "statusgen/verifieradmission.go: follow-up statusgen/50 (this brief; the path-input check, the refused-name classes and the per-row add-back)"
  - "statusgen/verifyrun.go: follow-up statusgen/50 (this brief; the --input-root flag, the per-row wiring and the container-lane note)"
  - "docs/brief-rules.md: follow-up statusgen/50 (this brief; rule 45 documents the host declaration form)"
  - "spec/brief-v1.md: follow-up statusgen/50 (this brief; the Env-cell grammar in the brief schema)"
  - "Verify rows in other repositories that read a sibling-checkout path: out-of-scope (each adopting row changes its own Env cell through its own repository's acceptance transition; this brief ships the channel, never an adopter's row)"
  - "a gate input whose file content is treated as an authoritative fetched copy of a deployed page: out-of-scope (a path check proves where a file is, never where its bytes came from; admitting one needs a provenance design, deferred to an unauthored follow-up)"
---

# Brief 50 — Declared, path-checked row inputs for admitted verify rows

## Context
files: statusgen/rowclass.go, statusgen/verifieradmission.go, statusgen/verifyrun.go, statusgen/rowinput_test.go (planned), statusgen/rowinput-mutations.json (planned), statusgen/testdata/rowinput/** (planned), docs/brief-rules.md, spec/brief-v1.md, changelog/statusgen-50-declared-row-inputs.md (planned)
facts:
- Head (read 2026-12-14 @ 12b25035d3): the blocker is the admission scrub itself. `statusgen/verifyrun.go:3296` builds every admitted row's environment as `admittedRowEnv(environ)` plus the Go variables, and `admittedRowEnv` (`statusgen/verifieradmission.go:219`) strips the whole `ASSAY_*` family. A row reading a scrubbed name is could-not-run through `admittedRowScrubbedRefs` (`:511`). No row amendment can carry a sibling-checkout path today, because no channel exists for one.
- Precedent 1, one checked path: `admittedReplayInput` (`statusgen/verifieradmission.go:392`) reads `ASSAY_COHORT_REPLAY` by exact name, refuses an empty value, resolves it with `filepath.Abs` then `filepath.EvalSymlinks`, requires an existing regular file, refuses one inside the checkout (`relWithin`, `statusgen/containerbracket.go:455`), and passes `NAME=<resolved path>`. A refusal is printed once to stderr and leaves a row reading the name could-not-run.
- Precedent 2, per-row declared names: a `service:<name>:<NAME>[,<NAME>…]` Env cell (`splitRowEnvNames`, `rowEnvDeclared`, `statusgen/rowclass.go:588`) declares names. `admittedRowDeclaredInputs` (`statusgen/verifieradmission.go:641`, called at `statusgen/verifyrun.go:1036`) adds back only `ASSAY_TEST_*` names the row's own cell declares, refuses a name declared twice or inherited twice, builds a literal redaction set and an origin record (`origin: NAME=inherited`), and makes a declared name with no value could-not-run.
- Refused-name classes already exist: `rowEnvNameClass` (`statusgen/rowclass.go:495`) names path-and-home, dynamic-loader, interpreter-options, tool-configuration (including the forge credential set, `admittedRowForgeToken`) and agent-socket.
- No Go source in this module reads the four adopter names held today (a sibling-checkout root, a tracking-checkout root, a canonical-checkout root, an alias-to-checkout map), read 2026-12-14 with `git grep -l '"<NAME>"' -- '*.go'`. So admitting them changes no Assay tool's behaviour; Task 3 makes that a checked rule, not a one-time read.
- Adopter shapes (2026-12-14): three rows each need one directory (a checkout root); one row needs a JSON object mapping short aliases to checkout directories, and resolves `{"house": …, "public": …}`-style aliases through it. A fifth input, a fetched page file whose content a gate treats as the authoritative deployed page, is excluded (see `consumers:`).
- Single-point-of-failure note: without a second layer, the one control would be the runtime value check. This design keeps three independent layers: the lint refuses a bad declaration at authoring, before any run; the admission refuses a bad name or value at run time on its own copy of the rules, whatever the brief's lint state; the origin record and the input-root redaction make what a row received reviewable in the Evidence.
layering: no new component. One admission function beside `admittedReplayInput`, one lint arm beside `rowEnvNameProblems`, one verifyrun flag. The declaration stays in the reviewed Verify table, so a row's inputs change only through a reviewed brief edit.
design-fit:
  owner: statusgen/verifieradmission.go — the one owner of what an admitted row receives
  contract: none — the admitted-input set is documented in docs/brief-rules.md rule 45 and the admission source; no semantic-owner index row covers it yet
  retires: []
  weight: "verbs 0; flags +1 (--input-root); refusals +9 (the value and name refusals in Task 2-3); rule-text lines +1 grammar form"
  why-add: the refusals are the point of the channel. The removal considered was amending each held row to fetch its sibling itself; that hands a row network and credentials, a wider grant than a checked path. The other option, a run-wide pass-through of named variables, gives every row every value, which the per-row declaration prevents.

## Human decision
An admitted verify run passes a row only inputs that came through a reviewed channel. Some rows
need the location of another checkout on the verifier's machine (a second repository to compare
against, or a small map of named checkouts), and today they cannot run at all. The proposal is one
new channel. A row declares, in its own reviewed table cell, each variable name it needs and its
kind: a single directory, or a map from short alias names to directories. At run time the operator
names one input root. A value is passed only if it resolves, after following symbolic links, to an
existing directory inside that root. The root must not be the filesystem root or the operator's
home directory. Names that steer a shell, loader, interpreter, version-control or forge tool, names
shaped like credentials, and names any Assay tool reads are refused. Rows that did not declare a
name never see its value. The root's real location is replaced by a placeholder in row output and
in the recorded origin, so no personal path reaches public evidence. An input whose file content
would be trusted as a fetched copy of a live page is not admitted; that needs its own provenance
design.

Options:
1. **Admit directories and alias maps, as above** — the four held rows can be amended and run. A
   map is accepted only as a JSON object of at most eight short lower-case aliases, each value
   checked as a directory, and is passed on re-written in a fixed order.
2. **Admit single directories only** — simpler. The row that uses an alias map must be rewritten
   to read one variable per alias before it can run.
3. **Do not admit path inputs** — each held row must be rewritten to work without them, or stays
   unrunnable under admission.

Default if no answer: none — blocks until answered.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- Never admit a name or a value form that Task 2-3 does not list. A held row that needs one is a NEEDS_CONTEXT report for the human gate, not a widening.
- Never change an adopter's Verify row in this brief. Fixtures use synthetic names.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Grammar and lint.** Allow a declared-names segment on `host:<name>` Env cells, written `host:<name>:<NAME>=<kind>[,<NAME>=<kind>…]`, with `<kind>` one of `dir` or `map`. `service:<name>` declarations keep their current form and meaning. In `rowEnvProblem`, report as a PROBLEM: a host declaration without a kind or with an unknown kind; a bare `host` cell carrying names; a name refused by Task 3; a name declared twice. A row declaring path inputs must not be `check:ci` (the existing Env-kind rule already refuses it; keep a test that proves so).
2. **Value check, at run time.** Add `--input-root DIR` to `statusgen verifyrun`. Resolve the root with `filepath.Abs` and `filepath.EvalSymlinks`; refuse it when it does not exist, is not a directory, or is the filesystem root or the running user's home directory. Then, per row, for each declared name, read the inherited value and:
   - `dir`: refuse empty, a value holding NUL, newline or carriage return, a value that does not resolve, a value that is not a directory after resolution, and a value that is not inside the resolved root (`relWithin`), symbolic links included. Pass `NAME=<resolved path>`.
   - `map`: refuse anything but one JSON object. Refuse duplicate keys (read with a token decoder; the default decoder keeps the last), more than eight entries, a key that is not `^[a-z][a-z0-9-]{0,15}$`, and a non-string value. Check each value as `dir`; one bad entry refuses the whole map. Pass the object re-serialised with sorted keys and resolved paths.
   - Without `--input-root`, refuse every declared path input. A declared name with no inherited value is could-not-run with the existing "declares NAME, but this run has no value" note.
   Every refusal leaves the row could-not-run with a note naming the name and the refusal, never pass and never fail. The value is never echoed in the note.
3. **Refused names, at run time, on admission's own copy.** Refuse as a path input: every class `rowEnvNameClass` names except `Assay`; any name with a credential-shaped part (`TOKEN`, `SECRET`, `PASSWORD`, `CREDENTIAL`, `PRIVATE`, a `_KEY` suffix); the `ASSAY_TEST_*` and `DEVENV_*` namespaces (they have their own channels); the commit-id inputs and the replay input; and any name a non-test Go source in this module reads through `os.Getenv`, `os.LookupEnv` or an environ lookup. Enforce the last with a structural test over the module's sources, with a committed planted fixture that the test must flag.
4. **Per row only.** Add the admitted values to the declaring row's environment after the scrub, through the same per-row path as the service add-back. A row that did not declare a name never receives it, and a row reading an undeclared scrubbed name stays could-not-run as today.
5. **Record and redact.** Add the resolved root to the row's literal redaction set, written `<input-root>` in output and reason. Add one origin line per admitted name: `origin: NAME=dir:<input-root>/<relative path>` or `origin: NAME=map:{<alias>:<input-root>/<relative path>,…}`. The witness carries these lines as it carries the service origin record.
6. **Container lane.** In the container-netns lane, a row declaring path inputs is could-not-run with a note that path inputs are admitted on the host lane only. This brief changes no lane's mounts.
7. **Pin it.** Write `statusgen/rowinput-mutations.json` (planned): a control mutant plus mutants that drop the containment check, skip symbolic-link resolution, add a value back to an undeclared row, admit a credential-shaped name, admit a tool-read name, and skip the root redaction. Each must be caught.
8. Document the host declaration form in `docs/brief-rules.md` rule 45 and `spec/brief-v1.md`. Write the changelog fragment.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `cd statusgen && go test . -run '^TestRowInputDirAdmit$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r1.out" 2>&1 && grep -q -- '--- PASS: TestRowInputDirAdmit' "${TMPDIR:-/tmp}/sg50-r1.out"` | exit 0; output contains "--- PASS: TestRowInputDirAdmit" — a host row declaring `NAME=dir` with a value inside the root receives the resolved path; a sibling row that does not declare it receives nothing; the origin line reads `<input-root>/…` |
| 2 | check:ci +mutation | `cd statusgen && go test . -run '^TestRowInputValueRefusals$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r2.out" 2>&1 && grep -q -- '--- PASS: TestRowInputValueRefusals' "${TMPDIR:-/tmp}/sg50-r2.out"` | exit 0; output contains "--- PASS: TestRowInputValueRefusals" — each refusal in Task 2 (empty; NUL or newline; unresolvable; a file declared `dir`; `..` escape; a symbolic link out of the root; no `--input-root`; root `/`; root equal to the home) is could-not-run with its named note, never pass or fail, and no note holds the value |
| 3 | check:ci +mutation | `cd statusgen && go test . -run '^TestRowInputMapShape$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r3.out" 2>&1 && grep -q -- '--- PASS: TestRowInputMapShape' "${TMPDIR:-/tmp}/sg50-r3.out"` | exit 0; output contains "--- PASS: TestRowInputMapShape" — a valid map passes re-serialised with sorted keys and resolved paths; a non-object, a duplicate key, nine entries, a bad key, a non-string value and one out-of-root entry each refuse the whole map |
| 4 | check:ci +mutation | `cd statusgen && go test . -run '^TestRowInputNameDeny$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r4.out" 2>&1 && grep -q -- '--- PASS: TestRowInputNameDeny' "${TMPDIR:-/tmp}/sg50-r4.out"` | exit 0; output contains "--- PASS: TestRowInputNameDeny" — PATH, an `LD_` name, a `GIT_` name, a `GH_` name, a credential-shaped name, an `ASSAY_TEST_` name, a `DEVENV_` name, a commit-id input and the replay input are refused by the lint and, separately, by admission with the lint bypassed |
| 5 | check:ci +mutation | `cd statusgen && go test . -run '^TestRowInputToolReads$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r5.out" 2>&1 && grep -q -- '--- PASS: TestRowInputToolReads' "${TMPDIR:-/tmp}/sg50-r5.out"` | exit 0; output contains "--- PASS: TestRowInputToolReads" — every environment name a non-test Go source of the module reads is refused as a path input, and the planted fixture reader under `statusgen/testdata/rowinput/` (planned) is flagged |
| 6 | check:ci | `cd statusgen && go test . -run '^TestRowInputLint$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r6.out" 2>&1 && grep -q -- '--- PASS: TestRowInputLint' "${TMPDIR:-/tmp}/sg50-r6.out"` | exit 0; output contains "--- PASS: TestRowInputLint" — a well-formed host declaration lints clean; a missing kind, an unknown kind, names on a bare `host` cell, a duplicate and a `check:ci` row with a declaration are each a PROBLEM; an existing `service:` declaration lints as before |
| 7 | check:ci | `cd statusgen && go test . -run '^TestRowInputContainerLane$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r7.out" 2>&1 && grep -q -- '--- PASS: TestRowInputContainerLane' "${TMPDIR:-/tmp}/sg50-r7.out"` | exit 0; output contains "--- PASS: TestRowInputContainerLane" — in the container-netns lane a row declaring path inputs is could-not-run with the host-only note |
| 8 | check:ci +flow | `cd statusgen && go test . -run '^TestRowInputFlow$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r8.out" 2>&1 && grep -q -- '--- PASS: TestRowInputFlow' "${TMPDIR:-/tmp}/sg50-r8.out"` | exit 0; output contains "--- PASS: TestRowInputFlow" — verifyrun on a fixture brief whose host row runs `test -d "$NAME/sub"`: with `--input-root` the row passes and the witness carries the origin line with `<input-root>`; without the flag the same row is could-not-run; the lint, the admission and the witness agree |
| 9 | check +mutation | `d=$(mktemp -d "${TMPDIR:-/tmp}/sg50-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec rowinput-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE '^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out"` | exit 0; last line reads `Totals: <n> caught, 0 NOT CAUGHT, 0 could-not-mutate` with n at least 7 |
| 10 | check +flow | `test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && d=$(mktemp -d "${TMPDIR:-/tmp}/sg50-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/50 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | exit 0, post-merge: `ASSAY_DELIVERY_SHA` is the merged delivery commit and `ASSAY_DELIVERY_BASE_SHA` its first parent. Each `consumers:` path routed to this brief is corroborated by the delivery diff; the two out-of-scope entries stay review judgments |

Pre-mortem (what goes wrong if this ships wrong, and which row catches it):

| Failure mode | Caught by |
|---|---|
| Containment checked on the unresolved path, so a symbolic link inside the root points out | rows 2, 9 |
| The value reaches every row, not only the declaring one | rows 1, 9 |
| A credential-shaped or tool-steering name is admitted because the lint passed and admission trusted it | rows 4, 9 |
| A later tool starts reading an admitted name, so a row can steer it | row 5 (structural, with planted fixture) |
| The operator's home path lands in public Evidence | rows 1, 8, 9 (redaction mutant) |
| A map smuggles a string through a non-path entry or a duplicate key | row 3 |
| The lint and admission disagree on one declaration | rows 4, 8 |
| A container-lane row silently runs without its input and fails as a defect | row 7 |
| The adopting rows still cannot run after merge | no row here: adopting rows change in their own repositories; this is review-only for this brief |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter — a risk answer is yes). Human gate is MANDATORY. Reviewer records verdict + date in the stream README table.
