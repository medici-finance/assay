# check-spec-v1 — the typed check object and the checks lint verb

**Version:** v1.0-draft
**Status:** DRAFT, published for review. Part of the v1.0-draft specification set; breaking changes MAY be made without a major-version bump.
**Reference implementation:** `statusgen/checkspec.go` (the type, its strict decoder, the validator, `checkSpecRowCells` and the `statusgen checks lint` verb); corpus under `statusgen/testdata/checkspec/`.

## 1. Purpose and scope

A Verify row today is a shell string in a Markdown table cell. Every tool that reads it parses that string again with its own rules. A row breaks on a stray pipe, runs with an environment nobody declared, and can only state its expectation in prose.

A **check** is the typed replacement for one Verify row: a small YAML document, stored beside its brief at

```
docs/streams/<stream>/checks/<NN>/<row>.yaml
```

It states what runs (an argument array), where it runs (its lane and environment), who witnesses it, what it expects (typed matchers), and whether it must fail before the change. Tools read the check; nothing reads a rendered table back.

This document defines the check object (§2–§5), how a check renders into the four Verify-table cells (§6), the lint rules (§7) and the `statusgen checks lint` verb (§8). Converting existing rows, writing whole rendered tables and running a check are left to later work. This document defines their contract only.

Key words MUST, MUST NOT, SHOULD and MAY are used as in RFC 2119.

## 2. Fields

A check is one YAML mapping. Decoding is strict: a field not listed here MUST be refused (`unknown-field`). The table is the complete field list. Nested fields are written with dots. A list of mappings is not given a segment of its own: `sources.repo` is the `repo` of each `sources` entry.

| Field | Meaning |
|---|---|
| `apiVersion` | Exactly `assay.dev/check/v1`. |
| `id` | `<stream>/<NN>#<row>`. Stable and never reused. It MUST equal the id derived from the file's path `docs/streams/<stream>/checks/<NN>/<row>.yaml`. |
| `lane` | One of `offline`, `env`, `online`, `cluster`, `model`, `human` (§3). |
| `intent` | One sentence: what the check shows. |
| `environment` | Where the check runs. Absent exactly when `lane: human`. |
| `environment.kind` | One of `tree` (the checkout alone), `host`, `service`, `cluster`. |
| `environment.name` | `tree`: none. `host`: optional. `service` and `cluster`: required. Lower-case letters, digits, `.`, `_` or `-`. |
| `environment.declared` | The dev-env variable names a `service` check may receive. Empty for every other kind. Each name MUST pass the deny-by-default allow-list: `DEVENV_[A-Z0-9_]+` or `ASSAY_TEST_[A-Z0-9_]+`, never `ASSAY_TEST_DOCKER_*`. A `service` named `disposable-postgres` MUST declare `ASSAY_TEST_POSTGRES_DSN`. |
| `witness` | `ci` (CI re-runs it network-off on the checkout alone) or `non-implementer` (someone other than the implementer runs it where its environment exists). Required on every lane except `human`, and absent on `human`. A missing witness MUST be refused, never defaulted. |
| `risk-bearing` | Boolean. True exactly when the fail-first-closure gate would hold the row: the brief answers any risk question yes, or the row carries the risk-bearing tag. |
| `obligations` | Obligation words from the closed set `mutation`, `flow`, `dereference`, `neighbour`. |
| `image` | A runner-image **name** (never a digest or tag), resolved to a digest through the lock file (§4). MAY be empty, meaning the witness's own toolchain. |
| `sources` | The repositories the run sees. The first entry is the working directory. |
| `sources.repo` | `owner/repo`. |
| `sources.commit` | `subject` (the commit under test) or `pin:<name>` (a pin named in the adopter version file). |
| `sources.mount` | The mount path of the repository in the run. |
| `fixtures` | Inputs the run reads, each by git ref or OCI digest. |
| `fixtures.name` | The fixture's name. |
| `fixtures.git` | A git ref. |
| `fixtures.oci` | An OCI reference with its digest. |
| `run` | The command. Absent only when `lane: human`. |
| `run.argv` | A non-empty YAML sequence of strings. A scalar string MUST be refused. |
| `run.shell` | `true` when `run.argv` is a shell (`sh`, `bash`, `zsh`, `dash`, by basename) followed by `-c`. It is the visible mark of a shell string; it MUST be set for such an argv and MUST NOT be set for any other. |
| `run.env` | The whole environment of the run. The runner adds nothing and strips nothing, except the two delivery variables (§5). |
| `run.timeout` | A duration, for example `5m`. |
| `run.resources` | Resource limits. |
| `run.resources.cpu` | CPU limit. |
| `run.resources.memory` | Memory limit. |
| `expect` | A non-empty list of typed matchers (§2.1), unless `lane: human`. An absent `exit` matcher means `exit: 0`. |
| `expect.exit` | An integer or a list of integers, each 0–255. |
| `expect.stdout` | A stream matcher on standard output. |
| `expect.stderr` | A stream matcher on standard error. |
| `expect.stdout.equals`, `expect.stderr.equals` | The whole stream, exactly. |
| `expect.stdout.regex`, `expect.stderr.regex` | An RE2 regular expression the stream matches. |
| `expect.stdout.lines`, `expect.stderr.lines` | A line count: `op` and `count`. |
| `expect.stdout.lines.op`, `expect.stderr.lines.op` | `==`, `>=` or `<=`. |
| `expect.stdout.lines.count`, `expect.stderr.lines.count` | An integer, 0 or more. |
| `expect.jsonpath` | A value read from the standard-output JSON document. |
| `expect.jsonpath.expr` | The JSONPath expression. |
| `expect.jsonpath.equals` | The expected value, compared as text. |
| `expect.digest` | A file the run leaves, pinned by digest. |
| `expect.digest.path` | The file's path, relative to the working directory. |
| `expect.digest.sha256` | 64 lower-case hex. |
| `expect.compare_to` | The expected value of a stream, taken from a second command run at the same commit. |
| `expect.compare_to.stream` | `stdout` or `stderr`. |
| `expect.compare_to.argv` | The second command's argument array. It MUST differ from `run.argv`. The comparison command MUST exit 0 and print non-empty output, or the check fails. |
| `discriminates` | `base` (the check MUST fail at the delivery base) or `guard: "<reason>"` with a non-empty reason (a stated guard that passes at both). Required unless `lane: human`. A `risk-bearing: true` check MUST say `base`. |
| `discriminates.guard` | The guard's reason. |
| `triggers` | Path globs whose change makes the check relevant. |
| `credentials` | Empty unless `lane: online`, where each entry names a credential **grant**: a name, never a value (§5.2). |
| `converted-from` | Optional: the legacy Verify row the check was converted from. |

### 2.1 Matchers

Each `expect` entry sets exactly one of `exit`, `stdout`, `stderr`, `jsonpath`, `digest`, `compare_to`. A `stdout` or `stderr` matcher sets exactly one of `equals`, `regex`, `lines`. A free-text expectation is refused.

The v1 linter does not check `intent`, `sources`, `fixtures`, `triggers`, `run.timeout` or `run.resources` beyond their YAML types; a runner reads them.

## 3. Lanes

| Lane | Environment kinds | Witness | Meaning |
|---|---|---|---|
| `offline` | `tree` | `ci` or `non-implementer` | Needs the checkout alone. The only lane CI re-runs. |
| `env` | `host`, `service` | `non-implementer` | Needs a host or service (the `name` is optional for `host`, as in today's bare `host` Env). Never re-run by CI. |
| `online` | `tree`, `host`, `service` | `non-implementer` | Needs the network, and MAY name credential grants. Never re-run by CI. |
| `cluster` | `cluster` | `non-implementer` | Needs a live cluster. |
| `model` | `tree` | `non-implementer` | Judged by a model. |
| `human` | none | none | Judged by a human. MAY have no `run` and no `expect`. |

`witness: ci` requires `lane: offline` with `environment.kind: tree`. Every check whose `environment.kind` is not `tree` MUST say `witness: non-implementer`. This keeps the existing refusal of a `check:ci` row whose environment names a host, service or cluster: CI re-runs `check:ci` network-off on the checkout alone, where such an environment does not exist.

## 4. Runner images and the lock file

`image` names a runner image. The name resolves to a digest through `check-images.lock` at the repository root, read at the commit under test:

```yaml
apiVersion: assay.dev/check-images/v1
images:
  <name>: <registry>/<path>@sha256:<64 hex>
```

An image name not in the lock, or a lock entry not pinned to a sha256 digest, MUST be refused. When the lock file is absent or cannot be parsed, a check that names an image is **could-not-check**, never clean.

## 5. Environment, delivery variables and credentials

### 5.1 Delivery variables

The runner injects the immutable `DELIVERY_BASE` and `DELIVERY_HEAD` (full commit ids). A check MUST NOT set either in `run.env`. The check file is read from the head and supplied to the run separately from the source tree, so a brief added by its own delivering commit still gets a base run.

This environment model is deliberately different from today's Verify runner, which scrubs the inherited environment against an allow-list. Reconciling the two belongs to the runner, not to this document.

### 5.2 Credentials

Because `run.env` is passed whole, and because the check file and the output of its run are public:

- `credentials` MUST be empty outside `lane: online`. On `lane: online` each entry MUST be a grant name: lower-case words joined by `-`, at most 63 characters, with no run of 16 or more letters and digits that mixes both (the shape of a pasted value).
- On every lane, an `env` name with a credential-shaped part MUST be refused: a `_`-separated part `TOKEN`, `SECRET`, `PASSWORD`, `PASSWD`, `CREDENTIAL` or `PRIVATE` (or their plurals), or a `_KEY` suffix, read case-insensitively.
- On every lane, any string value anywhere in the check (`env`, `argv`, `compare_to.argv`, matcher literals, fixture refs, grant names, and fields the spec does not define) that looks like a credential MUST be refused: a known token prefix followed by a token body, or a PEM `BEGIN` line of any label.

**A secret with no recognisable shape is not caught.** This rule narrows the risk of a secret entering a public check; it does not close it. Review still reads every check.

## 6. Rendering

statusgen renders a brief's Verify table from its checks, between generated markers. Nothing reads that table back. Writing whole tables is later work; the cell rule below is normative now and is implemented by `checkSpecRowCells`.

- **Class.** `gate:human` for `lane: human`, `gate:model` for `lane: model`, `check:cluster` for `lane: cluster`, `check:ci` for `witness: ci`, and `check` for any other check. Each obligation word follows as ` +<word>`, where the Class-cell reader takes it today.
- **Env.** From `environment`: `tree`, `host` or `host:<name>`, `service:<name>` with `:<NAME>,…` when names are declared, `cluster:<name>`. Empty for `lane: human`.
- **Command.** A code span holding `run.argv` joined with shell quoting, `|` escaped. Empty when there is no `run`.
- **Expect.** Begins with the rendered `exit N` clause (`exit 0` when no `exit` matcher is given), then one clause per other matcher, separated by `; `. A check with no `run` renders its `intent`. **When `risk-bearing` is true, the last clause is the bare word `risk-bearing`.**

The tag goes in the Expect cell, never the Class cell, because the fail-first-closure gate and the unrun audit read only the Command and Expect cells. Rendered there, every reader that keys on those cells today still sees it.

## Worked example

A check that a consumers report for a brief equals what a second command derives at the same commit, and that fails at the delivery base:

```yaml
apiVersion: assay.dev/check/v1
id: example/07#2
lane: offline
intent: The consumers report for brief example/07 lists exactly the paths the delivery diff touches.
environment:
  kind: tree
witness: ci
risk-bearing: true
obligations: [dereference]
image: go-builder
sources:
  - repo: example-org/example-repo
    commit: subject
    mount: /src
run:
  argv: [go, run, ./cmd/consumers, --brief, example/07, --format, paths]
  env:
    GOFLAGS: -mod=readonly
  timeout: 5m
  resources:
    cpu: "2"
    memory: 2Gi
expect:
  - exit: 0
  - compare_to:
      stream: stdout
      argv: [go, run, ./cmd/consumers-expected, --brief, example/07]
discriminates: base
triggers: ["cmd/consumers/**", "docs/streams/example/**"]
credentials: []
```

It renders as Class `check:ci +dereference`, Env `tree`, and an Expect cell ending `; risk-bearing`.

## 7. Lint rules

Each problem carries one stable rule id. The ids form a closed set:

1. `argv-array` — `run.argv` is a non-empty YAML sequence of strings; a scalar string is refused.
2. `shell-visible` — a shell argv (`sh`, `bash`, `zsh`, `dash` by basename, followed by `-c`, after any leading `env` and `NAME=value` words) requires `run.shell: true`, in `run.argv` and in `compare_to.argv`; `run.shell: true` without such a `run.argv` is refused.
3. `matcher-typed` — every `expect` entry is one typed matcher with its required fields; a free-text expectation is refused; `expect` is non-empty unless `lane: human`.
4. `gotest-anchored` — an argv invoking `go test` (directly or inside a shell script) carries `-run` with a pattern anchored `^…$`.
5. `credentials-lane` — `credentials` is refused outside `lane: online`; on `lane: online` an entry that is not a grant name is refused.
6. `credential-shaped` — a credential-shaped `env` name, or a credential-shaped string value anywhere in the check (§5.2).
7. `lane-environment` — the lane, environment kind, environment name and witness agree with §3; a missing `environment` or `witness` is refused on every lane except `human`, and either one present on `human` is refused.
8. `declared-names` — `environment.declared` is non-empty only for `kind: service`, and every name is well-formed, unique and on the allow-list.
9. `guard-risk-bearing` — `discriminates: guard` on a `risk-bearing: true` check is refused.
10. `risk-bearing-brief` — (verb only) a check whose brief answers any risk question yes must say `risk-bearing: true`; when the brief cannot be read, could-not-check.
11. `obligation-set` — every `obligations` entry is in the closed set.
12. `compare-nonvacuous` — a `compare_to.argv` equal to `run.argv` is refused.
13. `matcher-vacuous` — refused when every matcher can match anything: a `regex` that matches every string in the fixed probe set (below), `lines` with `>=` and count 0, or an `exit` list naming every code 0–255.
14. `prose-only` — a check with no `run` is refused unless `lane: human`.
15. `unknown-field` — strict decoding refused the document: a field the spec does not define, a value of the wrong type, a duplicate key, or text that is not one YAML mapping.
16. `id-path` — `id` equals the id derived from the file's path, and the path has the form of §1.
17. `api-version` — `apiVersion` is exactly `assay.dev/check/v1`.
18. `discriminates-set` — `discriminates` is `base` or a one-key `guard` mapping with a non-empty reason, and is present unless `lane: human`.
19. `delivery-reserved` — `run.env` setting `DELIVERY_BASE` or `DELIVERY_HEAD` is refused.
20. `image-locked` — `image` is a name present in the lock file and pinned there to a digest; when the lock file is absent or unparseable, could-not-check, never pass.
21. `todo-marker` — any string value starting `TODO(` is refused.

The `matcher-vacuous` probe set is: the empty string, `x`, `0`, `PASS`, `FAIL`, `ok`, a newline, `error: no such file`, `--- FAIL: TestX`, `{}`, and two spaces.

## 8. The `checks lint` verb

```
statusgen checks lint [--root DIR] [FILE...]
```

It lints the named files, or with no FILE every `docs/streams/*/checks/**/*.yaml` under the root. `--root` (default `.`) is where `check-images.lock` is read, and the root that `id-path` reads a FILE's path against.

- Each problem prints one line, `path: rule-id: message`.
- Each rule that could not decide prints one line, `path: rule-id: could-not-check: reason`. A file that cannot be read prints `path: read: could-not-check: reason`; `read` names the read, not a lint rule.
- Exit **0** when every file is clean; **1** when any problem is found; **3** when no problem is found but anything could not be checked (an unreadable file, an absent lock for a check naming an image, an unreadable brief for `risk-bearing-brief`); **2** on a usage error. A run with any could-not-check never exits 0.

## 9. Conformance

A conforming linter MUST refuse every case in §7 with the rule id given there, MUST decode strictly, and MUST report could-not-check instead of passing where §4, §7 and §8 say so. A conforming renderer MUST follow §6. A conforming runner MUST pass `run.env` whole, MUST inject `DELIVERY_BASE` and `DELIVERY_HEAD`, and MUST NOT re-run a check in CI unless it says `witness: ci`.

The reference corpus is `statusgen/testdata/checkspec/`: `valid/` holds one clean check per lane plus a risk-bearing and a shell check; each file in `invalid/` is named `<rule-id>--<case>.yaml` and is refused with exactly that rule id.
