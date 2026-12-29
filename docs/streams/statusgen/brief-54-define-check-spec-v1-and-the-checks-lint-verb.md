---
brief: assay:assay:statusgen:54
title: Define check-spec-v1 and the checks lint verb
why: >-
  A Verify row today is a shell string in a Markdown table cell, and every reader (the lint, the
  runner, the fail-first audit, the consumer gate) re-parses that string with its own heuristics.
  Rows break on a stray pipe, run with an environment nobody declared, and cannot say what they
  expect except in prose. A typed check object stored beside the brief, with an argv array,
  typed matchers and a declared lane, makes each row one reviewed record that tools read instead
  of guess at. This brief writes that contract and the linter that refuses a malformed check, so
  later work (conversion, rendering, running) has one schema to build on.
wave: 1
depends: []
unblocks: ["statusgen/55"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  A check spec is a committed, public file whose run environment is passed whole, with no
  allow-list stripping. The spec is therefore the one place an unreviewed secret could enter a
  run, and a check whose output lands in public Evidence. The credential rule refuses credentials
  outside lane online, credential-shaped environment names, and credential-shaped values (a known
  token prefix, a PEM header) in any string field. It cannot recognise a secret that has no known
  shape, so it narrows the risk rather than closing it. The lane, environment and risk-bearing
  rules keep the existing controls: a row that needs a host or service is never put on the lane
  CI re-runs, and a risk-bearing row cannot drop its fail-first obligation, because its rendered
  Expect cell carries the tag where the fail-first gate reads it (pinned by row 8). The human confirms
  the field set, the lint rules, the credential rule, and that this brief, not the converter,
  owns the linter.
decision-trigger: start
issues: []
schema: brief-v2
version: 1
id: 5d304aa3-fbc9-4d9b-962a-4b7548558edf
outcome: none
authored: 2026-12-19 by an authoring worker (authoring-only PR)
sources:
  - 'statusgen: Define check-spec-v1 and the checks lint verb'
  - "freshness-checked 2026-12-19 @ 182915c2c5 (origin/main): no `checks` verb in statusgen/main.go (verbs dispatch on os.Args[1], for example `newbrief` at :1634 and `context` at :1570); no tracked file names `assay.dev/check` or `check-spec`; statusgen/checks.go holds the tree lint function `check()`, not a verb; no runner-image lock file is tracked"
exec-tier: strong
exec-tier-why: (a) the field set, the lane rules and the lock-file and delivery-variable semantics are a design the facts do not fully pre-specify; (b) the same schema is read by the linter, the later converter and a later renderer and runner, which must agree on it; (c) the credential and shell rules are safety plumbing, where a missed refusal still passes the happy-path corpus
consumers:
  - "spec/check-spec-v1.md: follow-up statusgen/54 (this brief; the new normative spec)"
  - "spec/README.md: follow-up statusgen/54 (this brief; one index row for the new spec)"
  - "statusgen/checkspec.go: follow-up statusgen/54 (this brief; the typed check object, its decoder and the validator)"
  - "statusgen/main.go: follow-up statusgen/54 (this brief; dispatch for `statusgen checks lint`)"
  - "statusgen/55 (the converter): follow-up statusgen/55 (it calls this brief's validator on every spec it emits)"
  - "rendering the Verify table from check specs between generated markers, and running a check spec: out-of-scope (the spec defines both; implementing them is an unauthored follow-up)"
  - "statusgen --lint (the tree gate): out-of-scope (wiring `checks lint` into the tree gate is an unauthored follow-up once specs exist in the tree)"
files:
    - spec/check-spec-v1.md
    - spec/README.md
    - statusgen/checkspec.go
    - statusgen/checkspec_test.go
    - statusgen/checkspec-mutations.json
    - statusgen/testdata/checkspec/
    - statusgen/main.go
    - changelog/statusgen-54-check-spec-v1.md
checks:
  - id: "1"
    class: ci
    tags: [dereference]
    run: 'cd statusgen && go test . -run ''^TestCheckSpecDocExample$'' -count=1 -v > "${TMPDIR:-/tmp}/sg54-r1.out" 2>&1 && grep -q -- ''--- PASS: TestCheckSpecDocExample'' "${TMPDIR:-/tmp}/sg54-r1.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestCheckSpecDocExample'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestCheckSpecDocExample" — the test reads `spec/check-spec-v1.md` (planned), extracts the fenced `yaml` block under `## Worked example`, and the validator returns no problems for it; every field name in the spec''s field list is a yaml tag of the Go type and every yaml tag is in the field list; every rule id in the spec''s lint-rule list is one the validator can emit, and the reverse'
  - id: "2"
    class: ci
    run: 'cd statusgen && go test . -run ''^TestCheckSpecValidCorpus$'' -count=1 -v > "${TMPDIR:-/tmp}/sg54-r2.out" 2>&1 && grep -q -- ''--- PASS: TestCheckSpecValidCorpus'' "${TMPDIR:-/tmp}/sg54-r2.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestCheckSpecValidCorpus'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestCheckSpecValidCorpus" — each file under `testdata/checkspec/valid/` (one per lane) validates clean'
  - id: "3"
    class: ci
    tags: [mutation, risk-bearing]
    run: 'cd statusgen && go test . -run ''^TestCheckSpecLintRefusals$'' -count=1 -v > "${TMPDIR:-/tmp}/sg54-r3.out" 2>&1 && grep -q -- ''--- PASS: TestCheckSpecLintRefusals'' "${TMPDIR:-/tmp}/sg54-r3.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestCheckSpecLintRefusals'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestCheckSpecLintRefusals" — each file under `testdata/checkspec/invalid/` is refused with exactly the rule id in its file name: scalar argv, `bash -c` without `shell: true`, `shell: true` without a shell argv, a free-text expectation, unanchored `go test -run`, credentials on lane offline, a `GH_TOKEN` env name, a PEM value in env, a prose-only offline check, an id that does not match its path, an unknown field, a wrong apiVersion, a guard with an empty reason, env setting `DELIVERY_HEAD`, an image absent from the lock, a `TODO(` value, a PEM value in argv, `lane: offline` with a `service` environment, `witness: ci` with a `host` environment, declared names on a `host` environment, a guard on a risk-bearing check, an unknown obligation word, a `compare_to` argv equal to `run.argv`, a lone `regex: ''.*''` matcher, an offline check with no `witness`, and a `lane: model` check with a `host` environment'
  - id: "4"
    class: host
    tags: [flow]
    run: 'd=$(mktemp -d "${TMPDIR:-/tmp}/sg54-lint.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" checks lint --root statusgen/testdata/checkspec/tree-clean && { "$d/statusgen" checks lint --root statusgen/testdata/checkspec/tree-bad > "$d/bad.out" 2>&1; test $? -eq 1; } && grep -q '': credentials-lane: '' "$d/bad.out" && grep -q '': argv-array: '' "$d/bad.out" && grep -q '': lane-environment: '' "$d/bad.out" && { "$d/statusgen" checks lint --root statusgen/testdata/checkspec/tree-nolock > "$d/nolock.out" 2>&1; test $? -eq 3; } && grep -q '': image-locked: could-not-check: '' "$d/nolock.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'The verb exits 0 on the clean tree. It exits 1 on the bad tree, naming the `credentials-lane`, `argv-array` and `lane-environment` rules in `path: rule-id: message` lines. It exits 3 (could-not-check), never 0, on the tree with no lock file, and the could-not-check line names the `image-locked` rule, so the exit is not from some other unreadable input'
  - id: "5"
    class: host
    tags: [mutation]
    run: 'd=$(mktemp -d "${TMPDIR:-/tmp}/sg54-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec checkspec-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE ''^Totals: 1[2-4] caught, 0 NOT CAUGHT, 0 could-not-mutate'' "$d/out"'
    expect:
      - {kind: stdout, op: contains, value: '0 NOT CAUGHT, 0 could-not-mutate'}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains "0 NOT CAUGHT, 0 could-not-mutate" — the twelve Task 5 mutants are each caught (the positive control is reported on its own line, not in `Totals`)
  - id: "6"
    class: ci
    run: 'grep -q ''](./check-spec-v1.md)'' spec/README.md && grep -q ''^apiVersion: assay.dev/check/v1$'' spec/check-spec-v1.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the spec index links the new spec, and the spec's worked example carries the exact apiVersion line
  - id: "7"
    class: host
    tags: [flow]
    run: test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && d=$(mktemp -d "${TMPDIR:-/tmp}/sg54-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/54 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, [0-9]+ unchecked, 0 brief\(s\) claiming nothing$'}
      - {kind: stdout, op: regex, value: '\A(?:[^ \n][^\n]*\n|\n| {16}[^\n]*\n|  CORROBORATED [^\n]*\n|  UNCHECKED [^\n]*: ?(?:out-of-scope)\b[^\n]*\n|  UNCHECKED [^\n]*: follow-up statusgen/55\b[^\n]*\n)*\z'}
      - {kind: exit, op: unknown, value: "2"}
    text: 'post-merge: `ASSAY_DELIVERY_SHA` is the merged delivery commit and `ASSAY_DELIVERY_BASE_SHA` its first parent. Each `consumers:` path routed to this brief is corroborated by the delivery diff; the statusgen/55 entry and the two out-of-scope entries stay review judgments'
    unmatched:
      - The entry for statusgen/55 and the two out-of-scope entries (reviewer).
  - id: "8"
    class: ci
    tags: [dereference, risk-bearing]
    run: 'cd statusgen && go test . -run ''^TestCheckSpecRenderedRiskTag$'' -count=1 -v > "${TMPDIR:-/tmp}/sg54-r8.out" 2>&1 && grep -q -- ''--- PASS: TestCheckSpecRenderedRiskTag'' "${TMPDIR:-/tmp}/sg54-r8.out"'
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestCheckSpecRenderedRiskTag'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains "--- PASS: TestCheckSpecRenderedRiskTag" — the test renders the risk-bearing check from `testdata/checkspec/valid/` with `checkSpecRowCells`, builds a one-row Verify table from the four cells, and parses it with the same row parser the gate uses. With a risk map whose answers are all no, `failFirstRiskyIDs` and `unrunFindings` both select that row. The obligation words come back from the Class cell. The same steps on a check with `risk-bearing: false` and no tag word in its argv or matchers select nothing, so the test fails if the tag is rendered only in the Class cell or not at all'
---

# Brief 54 — Define check-spec-v1 and the checks lint verb

## Context
files: spec/check-spec-v1.md (planned), spec/README.md, statusgen/checkspec.go (planned), statusgen/checkspec_test.go (planned), statusgen/checkspec-mutations.json (planned), statusgen/testdata/checkspec/** (planned), statusgen/main.go, changelog/statusgen-54-check-spec-v1.md (planned)
facts:
- Head, read at 182915c2c5: nothing to wait on. <!-- graph: encoded statusgen/54→statusgen/55 --> No check object, schema or verb exists, and this brief depends on no other brief. statusgen/55 (the converter) is the first consumer, which is why this brief, and not the converter, delivers the validator: the converter must emit specs that one validator already accepts.
- Today a Verify row is a Markdown table row. Columns are found by header name (`#`, `Class`, `Shell`, `Env`, `Command`, `Expect`) by `VerifyTable` and `CompileVerification` (`statusgen/briefdoc/verification.go:716`, `:796`). The command is the first code span of the Command cell, or the first `cmd:` span (`VerifyCommand`, `:444`). The Expect cell is free prose that `parseExpect` (`statusgen/verifyrun.go:595`) reads with a small grammar, and leaves undecided when no clause matches.
- The existing row lint is a set of shape heuristics over that string (`statusgen/verifyrows.go:1300`ff: `shredded-cell`, `unsubstituted-metavar`, `gotest-run-vacuous`, `prose-led-command`, `moving-ref`, `gnu-only`, and others). Most of them exist because the command is an untyped string; an argv array with typed matchers removes their cause.
- Statusgen verbs dispatch on `os.Args[1]` in `statusgen/main.go` (for example `newbrief` at `:1634`). `statusgen/checks.go` already exists and holds the tree lint function `check()`, so the new code goes in `statusgen/checkspec.go` (planned), not a file named for the verb.
- The delivery inputs a consumer row reads today are `ASSAY_DELIVERY_SHA` and `ASSAY_DELIVERY_BASE_SHA`.
  - `DELIVERY_HEAD` and `DELIVERY_BASE` are not new names. `admittedRowInputs` (`statusgen/verifieradmission.go:330`) already admits them as inherited row inputs, holding full commit ids, for older consumer-diff Verify rows.
  - The spec reserves that existing pair rather than inventing one: the runner sets it, and a spec may not set it.
- The spec's environment model differs from today's runner, and the difference is deliberate. A check declares its whole `env` and the runner passes it as given. Today the runner instead scrubs the inherited environment against an allow-list (`admittedRowEnv`, `verifieradmission.go:222`). Reconciling the two belongs to the later runner brief, not to this one.
- statusgen already depends on `gopkg.in/yaml.v3` (`statusgen/go.mod`), so the decoder needs no new module.
- Existing controls the object must keep (read at fbad97fb36):
  - `rowEnvKindProblem` (`statusgen/rowclass.go:630`) refuses a `check:ci` row whose Env cell names a host, service or cluster, because CI re-runs `check:ci` network-off on the checkout alone (issue #6065). In a table that has an Env column it also refuses a classed `check` or `check:cluster` row with an empty Env cell. The rule runs only for tables with an Env column (`rowEnvProblem`, `rowclass.go:539`, called when the table has one at `:756`), so today a classed `check` row in a table with no Env column passes.
  - `service:<name>:<NAME>,…` declares the dev-env names a row may receive. The names are checked against a deny-by-default allow-list (`rowclass.go:378`ff).
  - The fail-first-closure gate (`failFirstRiskyIDs`, `statusgen/failfirst.go:182`) holds a row when the brief answers any risk question yes, or when the row carries the risk-bearing tag (`riskBearingRowRe`, `statusgen/unrun.go:108`: `risk-bearing`, `live`, `mutating`, `end-to-end`).
  - The tag is read only from the Command and Expect cells, never from the Class cell. `failFirstRiskyIDs` matches `verifyRow.RiskText`, which is the Command cell plus the Expect cell (`statusgen/verifyrun.go:1979`, built at `:2055`). `unrunFindings` reads the same two cells (`parseVerifyItems`, `statusgen/unrun.go:202`, matched at `:335`). Obligation words after the class (`+mutation`, `+flow`, `+dereference`, `+neighbour`) are split by `SplitRowClassCell` (`statusgen/briefdoc/verification.go:679`).
  - A check object that dropped any of these would let a rendered table lose an input that one of these controls reads.
layering: no new component. One new spec document, one Go file in the existing statusgen package, one verb in the existing dispatcher.
design-fit:
  owner: spec/check-spec-v1.md for the contract; statusgen/checkspec.go for the one validator every reader calls
  contract: spec/check-spec-v1.md (new)
  retires: []
  weight: "verbs +1 (`checks lint`); flags +1 (`--root`); refusals: the lint rules listed in Task 2; spec documents +1"
  why-add: the alternative is to keep adding string heuristics to the row lint, one per new shell mistake. A typed object makes those mistakes unrepresentable, and one validator keeps the converter, a renderer and a runner from each growing their own reading.

## Human decision
Verify rows are shell strings in a Markdown table. The proposal replaces each row with a typed
check object: a small YAML file stored beside the brief, at
`docs/streams/<stream>/checks/<NN>/<row>.yaml`, from which the board would later render the
table (nothing reads the table back). Each check names its lane (offline, env, online,
cluster, model or human), the environment it needs (the checkout alone, a host, a service with
its declared names, or a cluster), who witnesses it (CI or a non-implementer), whether it is
risk-bearing, and its obligation words. CI re-runs only offline checks that need the checkout
alone; a check that needs a host or service is on the env lane and is witnessed where that
environment exists. A risk-bearing check must fail before the change; it can never be a stated
guard. Each check also has a one-sentence intent, a named runner image resolved to a digest through a lock
file, the source repositories at recorded commits, its fixtures, an argument array (never a
shell string, unless the check says `shell: true` where a reviewer can see it), its whole
environment, a timeout and resource limits, typed expectations (exit code, output equals or
matches or counts lines, a JSON path, a digest, or a value derived from a second command at the
same commit), whether it must fail before the change (`base`) or is a stated guard, the paths
that trigger it, and credentials. Credentials must be empty except on the online lane, which may
name a grant (a name, never a value). Because the environment is passed whole, a credential-shaped
name in it, or a credential-shaped value in any field, is refused on every lane: the file is
public, and so is the output of the run. A value with no recognisable shape is not caught.
A linter, `statusgen checks lint`, refuses a malformed check.

Options:
1. **This brief delivers the spec and the linter** (recommended). The converter in statusgen/55
   calls this validator, so a converted spec and a hand-written one pass the same rules.
2. **This brief delivers the spec only; statusgen/55 delivers the linter** with the converter.
   Smaller here, but the spec ships with no executable check of its own worked example.
3. **Spec only; the linter waits for an unauthored brief.** statusgen/55 then cannot report a
   valid-spec fraction and must wait too.

A second question rides on any option: should credentials on the online lane name a grant (as
proposed), or should the first version admit no credentials on any lane, leaving online checks
unrunnable until a grant design exists?

Default if no answer: none — blocks until answered.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- Do not convert, render or run any existing Verify row in this brief. Fixtures use synthetic checks.
- Never relax a lint rule in Task 2 to make a fixture pass. A rule that seems wrong is a NEEDS_CONTEXT report for the human gate.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Write `spec/check-spec-v1.md` (planned)** in the shape of the other `spec/*-v1.md` documents (version line, status DRAFT, scope, normative MUST/SHOULD text, conformance). It defines the check object:
   - `apiVersion: assay.dev/check/v1`; `id`: stable, never reused, of the form `<stream>/<NN>#<row>`, equal to the id derived from the file's path `docs/streams/<stream>/checks/<NN>/<row>.yaml`.
   - `lane`: one of `offline`, `env`, `online`, `cluster`, `model`, `human`.
     - `offline` needs the checkout alone.
     - `env` needs a host or a service (the `name` is optional, as in today's bare `host` Env) and is never re-run by CI.
   - `intent`: one sentence.
   - `environment`: `kind` (one of `tree`, `host`, `service`, `cluster`), an optional `name`, and `declared`. `declared` is the list of dev-env names a `service` check may receive, under the same deny-by-default allow-list `rowclass.go` applies to `service:<name>:<NAME>,…` today. `declared` is empty for every other kind.
   - `witness`: `ci` (CI re-runs it network-off on the checkout alone) or `non-implementer` (someone other than the implementer runs it where its environment exists). `witness` is required on every lane except `human`, and a missing `witness` is refused, never defaulted. In particular, every check whose `environment.kind` is not `tree` must say `witness: non-implementer`.
   - `risk-bearing`: a boolean, true exactly when the fail-first-closure gate would hold the row, meaning the brief answers any risk question yes or the row carries the risk-bearing tag. `obligations`: a list drawn from the closed set `mutation`, `flow`, `dereference`, `neighbour`.
   - `image`: a runner-image name (never a digest or tag), resolved to a digest through the lock file `check-images.lock` at the repository root, read at the commit under test.
   - `sources`: a list of repositories, each at a recorded commit (`subject`, meaning the commit under test, or a pin named in the adopter version file) with a mount path; the first entry is the working directory.
   - `fixtures`: each by git ref or OCI digest.
   - `run`: `argv` (an array of strings), optional `shell: true`, `env` (the whole environment of the run: the runner adds nothing and strips nothing, except the two delivery variables below), `timeout`, `resources` (`cpu`, `memory`).
   - `expect`: a list of typed matchers: `exit` (an integer or list); `stdout` / `stderr` with exactly one of `equals`, `regex`, or `lines` with an operator (`==`, `>=`, `<=`) and a count; `jsonpath` (an expression and an expected value); `digest` (a path and a digest); `compare_to` (an `argv`, run at the same commit, whose output is the expected value for a named stream).
     - The comparison command must exit 0 and print non-empty output, or the check fails.
     - Its argv must differ from `run.argv`.
   - `discriminates`: either `base` (the check must FAIL at the delivery base) or `guard: "<reason>"` with a non-empty reason. A `risk-bearing: true` check must use `base`.
   - `triggers`: path globs. `credentials`: empty unless `lane: online`, where it may name grants. `converted-from`: optional, the legacy row it came from.
   - **Delivery variables.** The runner injects immutable `DELIVERY_BASE` and `DELIVERY_HEAD`. The spec file is read from the head and supplied to the run separately from the source tree, so a brief added by its own delivering commit still gets a base run.
   - **Rendering.** statusgen renders a brief's Verify table from its checks between generated markers; nothing reads that table back. (Specified here; implemented by a later brief.)
     - The rendered Class cell carries the legacy class: `check:ci` for `witness: ci`, `check` for a non-implementer offline or env check, `check:cluster`, `gate:model`, `gate:human`.
     - The obligation words follow the class as `+<word>`. `SplitRowClassCell` reads them from there today.
     - The Env cell is rendered from `environment`.
     - The Expect cell begins with the rendered `exit N` clause. When `risk-bearing` is true, its last clause is the bare word `risk-bearing`. The tag goes in the Expect cell, not the Class cell, because the fail-first-closure gate and `unrunFindings` read only the Command and Expect cells (see facts). So the readers that key on these cells today still see every input.
     - This brief delivers the pure function that turns one check into its four cells (`checkSpecRowCells`, in `statusgen/checkspec.go` (planned)), so the rule is tested where it is defined (row 8). Writing whole tables between markers stays with the later brief.
   - **Worked example.** One complete check in a fenced `yaml` block under a heading `## Worked example`, with a `compare_to` matcher and `discriminates: base`.
   - **Lint rules** as a numbered list, one rule id each, matching Task 2.
2. **Validator, `statusgen/checkspec.go` (planned).** Decode strictly (unknown fields refused) and return every problem with a stable rule id. Rules:
   - `argv-array`: `run.argv` is a non-empty YAML sequence of strings; a scalar string is refused.
   - `shell-visible`: an argv whose first element is a shell (`sh`, `bash`, `zsh`, `dash`, by basename) followed by `-c` requires `run.shell: true`; `shell: true` without such an argv is also refused.
   - `matcher-typed`: every `expect` entry is one of the typed matchers with its required fields; a free-text expectation is refused; `expect` is non-empty unless `lane: human`.
   - `gotest-anchored`: an argv invoking `go test` must carry `-run` with a pattern anchored `^…$`.
   - `credentials-lane`: `credentials` non-empty outside `lane: online` is refused.
   - `credential-shaped`: in every lane, an `env` name with a credential-shaped part (`TOKEN`, `SECRET`, `PASSWORD`, `CREDENTIAL`, `PRIVATE`, a `_KEY` suffix) is refused. So is any string value anywhere in the check (`env`, `argv`, `compare_to.argv`, matcher literals, fixture refs) that looks like a credential (a known token prefix, a PEM header). The spec says plainly that a secret with no recognisable shape is not caught.
   - `lane-environment`:
     - `lane: offline` requires `environment.kind: tree`.
     - `witness: ci` requires `lane: offline` with `environment.kind: tree`. This mirrors the `check:ci` refusal in `rowclass.go:630`.
     - `lane: env` requires `environment.kind` `host` or `service` and `witness: non-implementer`.
     - `lane: cluster` requires `environment.kind: cluster` and `witness: non-implementer`.
     - `lane: online` requires `environment.kind` `tree`, `host` or `service` and `witness: non-implementer`. CI never re-runs an online check.
     - `lane: model` requires `environment.kind: tree` and `witness: non-implementer`.
     - `lane: human` must have no `environment` and no `witness`.
     - A missing `environment` or `witness` on any other lane is refused.
   - `declared-names`: `environment.declared` is non-empty only for `kind: service`, and every name passes the existing allow-list.
   - `guard-risk-bearing`: `discriminates: guard` on a `risk-bearing: true` check is refused. `risk-bearing-brief` (verb only, with `--root`): a check whose brief answers any risk question yes must say `risk-bearing: true`. When the brief cannot be read, the result is could-not-check.
   - `obligation-set`: every `obligations` entry is in the closed set.
   - `compare-nonvacuous`: a `compare_to` argv equal to `run.argv` is refused.
   - `matcher-vacuous`: refused when the only matchers can match anything: a `regex` that matches every string in the spec's fixed probe set, `lines >= 0`, or an `exit` list naming every code 0–255.
   - `prose-only`: a check with no `run` is refused unless `lane: human`.
   - `unknown-field`: strict decoding met a field the spec does not define. `id-path`: `id` matches its path; `api-version`: the exact string; `discriminates-set`: one of the two forms, a guard with an empty reason refused; `delivery-reserved`: `env` setting `DELIVERY_BASE` or `DELIVERY_HEAD` is refused; `image-locked`: `image` is a name present in the lock file (when the lock file is absent, could-not-check, never pass); `todo-marker`: any string value starting `TODO(` is refused.
3. **Verb.** `statusgen checks lint [--root DIR] [FILE…]` lints the named files, or every `docs/streams/*/checks/**/*.yaml` under the root. Exit 0 when every file is clean, 1 when any problem is found (one line each: `path: rule-id: message`), 3 when a file cannot be read, the lock file is absent for an `image-locked` check, or a brief needed by `risk-bearing-brief` cannot be read (could-not-check), 2 on a usage error. Each could-not-check also prints one line, `path: rule-id: could-not-check: reason`, naming the rule that could not decide. Exit 3 wins over exit 0: a run with any could-not-check never exits 0.
4. **Corpus.** Under `statusgen/testdata/checkspec/`:
   - `valid/`: one clean check per lane (the human one with no `run`), plus a risk-bearing check with `discriminates: base`.
   - `invalid/`: at least one file per rule. Each file name begins with the rule id it must trigger, followed by a short case name (for example `credential-shaped--pem-in-argv.yaml`). The strict-decoding refusal of an unknown field has its own rule id, `unknown-field`, listed in Task 2.
   - Three small trees:
     - `tree-clean/` and `tree-bad/`, each with a `check-images.lock` and a brief whose risk answers are all no.
     - `tree-nolock/`, holding one otherwise clean check that names an image, with no `check-images.lock`.
5. **Pin it.** `statusgen/checkspec-mutations.json` with the positive control and these twelve mutants:
   - accept a scalar argv
   - drop the `shell-visible` check
   - drop the `-run` anchor check
   - accept credentials outside lane online
   - drop the credential-shaped env check
   - accept a prose-only non-human check
   - drop the `todo-marker` check
   - accept `lane: offline` with a `host` or `service` environment
   - accept `witness: ci` off the tree environment
   - accept a guard on a risk-bearing check
   - read an absent lock file as clean
   - render the risk-bearing tag in the Class cell instead of the Expect cell
6. Add the index row to `spec/README.md`. Write the changelog fragment.

## Verify (executable — no prose-only DoD items)

Pre-mortem (what goes wrong if this ships wrong, and which row catches it):

| Failure mode | Caught by |
|---|---|
| The spec's worked example does not pass the spec's own validator, so the first adopter copies an invalid check | row 1 |
| The spec's field list or rule list drifts from the Go type and validator | row 1 |
| A shell string sneaks back in as a scalar argv, or `bash -c` hides one inside an array | rows 3, 5 |
| A credential is named on an offline check, so a secret reaches a row whose output is public | rows 3, 4, 5 |
| A token is pasted into `env`, which the runner passes whole, so a public file holds a secret | rows 3, 5 |
| A prose-only "check" passes the lint and becomes an unrunnable row | rows 3, 5 |
| A converter's TODO placeholder is counted as a valid spec | rows 3, 5 |
| The verb exits 0 on a bad tree, so a future CI wiring passes everything | row 4 |
| A lone missing lock file reads as clean | rows 4 (`tree-nolock` exits 3), 5 (absent-lock mutant). Row 3 covers only an image missing from a lock that exists |
| A check that needs a host or service is put on the offline lane, or marked `witness: ci`, so CI re-runs it where its environment does not exist and the non-implementer witness is lost | rows 3, 4, 5 |
| A risk-bearing check is written as a guard, so the fail-first-closure gate's row is satisfied without a base failure | rows 3, 5 |
| A rendered row puts the risk-bearing tag only in the Class cell, which the fail-first gate never reads, so a risk-bearing row of a risk-all-no brief closes with no fail-first witness | rows 8, 5 (Class-cell mutant) |
| A rendered row loses its obligation words | row 8 |
| A `compare_to` or a matcher that can match anything passes a check that tests nothing | row 3 |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter — a risk answer is yes). Human gate is MANDATORY. Reviewer records verdict + date in the stream README table.
