---
brief: assay:assay:statusgen:50
title: Declared, path-checked row inputs for admitted verify rows
why: >-
  An admitted verify run removes every input a row did not get through a reviewed channel, so a
  row that needs the path of a sibling checkout (a second repository it compares against, or a
  map of named checkouts) is recorded could-not-run on every attempt. Several briefs are held this
  way, and each re-verify spends a strong-tier verifier run to learn nothing new. Today the only
  ways in are commit ids, one replay file and service names. This adds one reviewed channel: the
  row declares each name it needs, from one allow-listed namespace that no Go source or `.sh` script in this repository reads today, and the run
  passes a value only after checking that it is a real path inside a root the operator named.
  Nothing a row did not declare, no name outside the namespace, and no free-form string gets in.
wave: 1
depends: []
unblocks: []
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  This widens the admitted row environment, the boundary that keeps credentials and ambient tool
  configuration out of verify rows whose output lands in public Evidence. A name check that admits
  a name some tool reads, or a value check that lets a string through as a path, hands a row an
  input nobody reviewed. The host lane has no filesystem confinement: a host row can already read
  any path the verifier's account can, so this channel's marginal exposure is not file access but
  steering, an admitted value that repoints a tool at a directory of the row's choosing. The
  allow-listed namespace and the input-root rule are what bound that. The human confirms the
  declaration grammar, the name namespace, the input-root rule and the exclusion of fetched-content
  inputs.
decision-trigger: creation
decision-issue: 9407
ruling: "https://github.com/medici-finance/assay/issues/9407#issuecomment-7874825144"
design: DR-row-path-inputs
issues: []
schema: brief-v2
version: 2
id: fed5efed-1fa2-42aa-b43a-3872920d26a8
outcome: none
authored: 2026-12-14 by the intake desk (class brief for a held-row-input decision)
sources:
  - "#7471 (precedent: the cohort replay admission, one checked path input, decided on #7454)"
  - "#8271 (precedent: per-row declared names, origin record and redaction set; verifyrun-services/02)"
  - "freshness-checked 2026-12-14 @ 12b25035d3 (origin/main): admittedRowEnv still scrubs the whole ASSAY_* family; the only named inputs are the commit-id inputs, ASSAY_COHORT_REPLAY and declared ASSAY_TEST_* names on service rows; no verifyrun flag names an input root; declared names are legal on service:<name> cells only"
  - "freshness-checked 2026-12-14 @ c9121d15df (origin/main): no tracked Go source or shell script names ASSAY_INPUT_"
  - "freshness-checked 2026-12-15 @ 0ae6f0f6ac (origin/main): no tracked file other than this brief names ASSAY_INPUT_; the six non-test Go prefix matches that cover that namespace are the ones listed in Context facts; the release build sets CGO_ENABLED=0 (.github/workflows/release.yml:891)"
  - "freshness-checked 2026-12-15 @ 8122134039 (origin/main): the six prefix matches and the namespace fact still hold; main moved the admitted-env build, the declared-input call, the no-value note and relWithin, and the cites below follow"
  - "freshness-checked 2026-12-15 @ 8b9461d623 (origin/main): the six prefix matches, the namespace fact and the other cites still hold; main moved relWithin to statusgen/containerbracket.go:478"
exec-tier: strong
exec-tier-why: (b) the declaration grammar is read by the lint, the admission scrub and the row runner, which must agree; (c) it is admission plumbing, where a wrong containment check passes the brief's own happy-path tests
consumers:
  - "statusgen/rowclass.go: follow-up statusgen/50 (this brief; the Env-cell grammar gains kinded declarations on host:<name> cells, and the lint arm checks them)"
  - "statusgen/verifieradmission.go: follow-up statusgen/50 (this brief; the path-input check, the name namespace and the per-row add-back)"
  - "statusgen/verifyrun.go: follow-up statusgen/50 (this brief; the --input-root flag, the per-row wiring, the host-row no-value note and the container-lane note)"
  - "docs/brief-rules.md: follow-up statusgen/50 (this brief; rule 45 documents the host declaration form)"
  - "spec/brief-v1.md: follow-up statusgen/50 (this brief; the Env-cell grammar in the brief schema)"
  - "Verify rows in other repositories that read a sibling-checkout map or a capture directory: out-of-scope (each adopting row changes its own Env cell, renames each variable it reads into the namespace, and, for a capture directory, resolves each file below it and refuses one that resolves outside it, through its own repository's acceptance transition; this brief ships the channel, never an adopter's row)"
  - "a gate input whose file content is treated as an authoritative fetched copy of a deployed page: out-of-scope (a path check proves where a file is, never where its bytes came from; admitting one needs a provenance design, deferred to an unauthored follow-up)"
---

# Brief 50 — Declared, path-checked row inputs for admitted verify rows

## Context
files: statusgen/rowclass.go, statusgen/verifieradmission.go, statusgen/verifyrun.go, statusgen/rowinput_test.go (planned), statusgen/rowinput-mutations.json (planned), statusgen/testdata/rowinput/** (planned), docs/brief-rules.md, spec/brief-v1.md, changelog/statusgen-50-declared-row-inputs.md (planned)
facts:
- Head (read 2026-12-15 @ 8122134039): the blocker is the admission scrub itself. `statusgen/verifyrun.go:3503` builds every admitted row's environment as `admittedRowEnv(environ)` plus the Go variables, and `admittedRowEnv` (`statusgen/verifieradmission.go:221`) strips the whole `ASSAY_*` family. A row reading a scrubbed name is could-not-run through `admittedRowScrubbedRefs` (`:513`). No row amendment can carry a sibling-checkout path today, because no channel exists for one.
- Precedent 1, one checked path: `admittedReplayInput` (`statusgen/verifieradmission.go:394`) reads `ASSAY_COHORT_REPLAY` by exact name, refuses an empty value, resolves it with `filepath.Abs` then `filepath.EvalSymlinks`, requires an existing regular file, refuses one inside the checkout (`relWithin`, `statusgen/containerbracket.go:478`), and passes `NAME=<resolved path>`. A refusal is printed once to stderr and leaves a row reading the name could-not-run.
- Precedent 2, per-row declared names: a `service:<name>:<NAME>[,<NAME>…]` Env cell (`splitRowEnvNames`, `rowEnvDeclared`, `statusgen/rowclass.go:588`) declares names. `admittedRowDeclaredInputs` (`statusgen/verifieradmission.go:652`) and its variant `admittedRowDeclaredInputsWith` (`:662`, called at `statusgen/verifyrun.go:1153`) add back only `ASSAY_TEST_*` names the row's own cell declares, refuse a name declared twice or inherited twice, build a literal redaction set and an origin record (`origin: NAME=inherited`, or `NAME=generated` for a value the disposable-PostgreSQL lane generates), and make a declared name with no value could-not-run. That existing channel is deny by default: only its named namespaces can be declared. This brief keeps that posture.
- Refused-name classes already exist: `rowEnvNameClass` (`statusgen/rowclass.go:495`) names path-and-home, dynamic-loader, interpreter-options, tool-configuration (including the forge credential set, `admittedRowForgeToken`), agent-socket and Assay. A deny-list of classes cannot be complete for path inputs: directory-valued configuration pointers such as `DOCKER_CONFIG`, `GNUPGHOME`, `CLOUDSDK_CONFIG` and `AZURE_CONFIG_DIR` fall in no class, and Assay tools in other modules read their own `ASSAY_*` directory pointers (`tools/desk/cmd/cellctl/homeresolve.go:77` reads `ASSAY_CONFIG_HOME`). So the channel admits names from one allow-listed namespace only (Task 3).
- Namespace (re-read 2026-12-15 @ 8122134039): `git grep -n 'ASSAY_INPUT'` matches only this brief, so no Go source in any of the repository's modules, no `.sh` script and no other tracked file names a variable under `ASSAY_INPUT_`. Non-test Go code does match environment or configuration keys by a literal prefix that covers the namespace. `git grep -nE '(HasPrefix|CutPrefix|TrimPrefix)\(.*"ASSAY_"' -- '*.go' ':!*_test.go'` finds six sites (the pattern allows parentheses inside the call, which an earlier `[^)]*` form missed), no other prefix of the namespace from `A` to `ASSAY_INPUT_` matches, and no non-test constant holds one. Each is listed here with what it does, and Task 3's structural test pins this list: `statusgen/verifieradmission.go:316` (`admittedRowCredential`, the scrub that drops `ASSAY_*`), `statusgen/verifieradmission.go:533` (`admittedRowScrubbedRefs`, which upper-cases a name a row references and treats an `ASSAY_` one as scrubbed; it can only leave a row could-not-run and passes no value), `statusgen/rowclass.go:508` (`rowEnvNameClass`, the lint class), `statusgen/rosterconfig.go:925` and `tools/desk/internal/deskkit/rosterconfig.go:1361` (refuse or report an unknown `ASSAY_` roster key; neither passes a value on), and `deskcore/trust/assert.go:184` (lists dropped roster keys by name). The roster environment overlay reads known keys by exact name only (`statusgen/rosterconfig.go:770`).
- Languages the structural test does not read (re-read 2026-12-15 @ 8122134039): the repository also tracks 107 `.py` files and three extensionless scripts that start with `#!` (`tools/desk/hooks/pre-push` and two under `testdata/`). Shell scripts walk every exported name with `compgen -e` (for example `images/verify-runner/witness.sh:119`, which unexports every name not on its allow-list); such a walk names no variable and does not read the namespace. Task 3's test reads Go sources and `*.sh` files only. These other classes are covered by review, not by the test.
- User-database home in the release build: the release workflow builds with `CGO_ENABLED: "0"` (`.github/workflows/release.yml:891`). In the Go standard library (read at go1.27.4), a Linux build without cgo takes the standard-library file lookup_stubs.go (build constraint `(!cgo && !darwin && !windows && !plan9) || android || (osusergo && !windows && !plan9)`). Its `current()` looks the uid up in `/etc/passwd` only (`lookupUserId` in the standard-library file lookup_unix.go), and when the account is not there, as with a directory-service account, it builds the user from `os.UserHomeDir()` (that is, `HOME`) and `USER`, and returns no error when both are set. `user.LookupId` does not avoid this: it first calls `Current()` and returns that cached result when the uid matches (the standard-library file lookup.go, `LookupId`). So on Linux neither `user.Current` nor `user.LookupId` on the account's own uid is a home that a launcher cannot set. A darwin build takes the standard-library file cgo_lookup_unix.go with or without cgo (constraint `(cgo || darwin) && !osusergo && unix && !android`), whose `current()` is `getpwuid_r` through the system library with no environment fallback.
- Adopter shapes (re-read 2026-12-15 against the adopting rows' own readers): four held rows, in another repository, each read one JSON object mapping two short lower-case aliases (`{"house": …, "public": …}`) to checkout directories; that is the `map` kind. One of the four, an evidence checker, also reads a second JSON object that maps upper-case source ids (`SRC-…`) to capture files kept off the repository. That second input is not a `map`: its keys fail the alias rule and its values are files, not directories. Under this brief it is declared as its own `dir` input, the directory that holds the captures; the reader resolves each capture file below that directory and refuses one that resolves outside it. Every adopting row runs a script (Python, in one case through a helper module) that reads the variable itself, so the row's command text never names the declared variable. Each adopting row renames the variables it reads into the namespace as part of its own amendment. A further input, a fetched page file whose content a gate treats as the authoritative deployed page, is excluded (see `consumers:`).
- The declared-name add-back keys on the row's Env cell, never on its command text: `admittedRowDeclaredInputsWith` adds back every declared name it finds a value for, whether or not the command names it, and `admittedRowScrubbedRefs` reads the command text only to leave a row that names an undeclared scrubbed variable could-not-run. A row whose command runs a script that reads the variable is therefore served by its declaration alone; Verify row 8 pins that for the new kinds.
- The no-value note `admittedDeclaredUnsetNote` (`statusgen/verifyrun.go:858`) reads "the row's service tag declares …", which is wrong for a `host` row; Task 2 makes it name the declaring cell's kind.
- The host lane has no filesystem confinement (`docs/verify-row-strength.md`, "What an admitted row can reach"): a host row can already read any path the verifier's account can, and print any path it can compute. This channel adds no file access; what it adds is a value a row receives, and what it records about that value.
- Single-point-of-failure note: without a second layer, the one control would be the runtime value check. This design keeps three independent layers: the lint refuses a bad declaration at authoring, before any run; the admission refuses a bad name or value at run time on its own copy of the rules, whatever the brief's lint state; the origin record and the input-root redaction make what a row received reviewable in the Evidence.
layering: no new component. One admission function beside `admittedReplayInput`, one lint arm beside `rowEnvNameProblems`, one verifyrun flag. The declaration stays in the reviewed Verify table, so a row's inputs change only through a reviewed brief edit.
design-fit:
  owner: statusgen/verifieradmission.go — the one owner of what an admitted row receives
  contract: none — the admitted-input set is documented in docs/brief-rules.md rule 45 and the admission source; no semantic-owner index row covers it yet
  retires: []
  weight: "verbs 0; flags +1 (--input-root); refusals: the root and value refusals in Task 2 and the name refusals in Task 3; one structural test with a reviewed prefix-match list; rule-text lines +1 grammar form"
  why-add: the refusals are the point of the channel. The removal considered was amending each held row to fetch its sibling itself; that hands a row network and credentials, a wider grant than a checked path. The other option, a run-wide pass-through of named variables, gives every row every value, which the per-row declaration prevents.

## Human decision
An admitted verify run passes a row only inputs that came through a reviewed channel. Some rows need
the location of another checkout on the verifier's machine (a second repository to compare against,
or a small map of named checkouts), and today they cannot run at all. The proposal is one new
channel. A row declares, in its own reviewed table cell, each variable name it needs and its kind: a
single directory, or a map from short lower-case alias names to directories. A row that reads named
files rather than checkouts declares the directory that holds them as a single-directory input and
resolves each file below it; the map never carries a file path or an upper-case key. Only names in one allow-listed
namespace, `ASSAY_INPUT_<NAME>`, can be declared. No Go source and no `.sh` script in this
repository reads a name in that namespace, and a structural test over every Go module and every
tracked `.sh` file keeps it so. That test does not cover the repository's Python files, its
extensionless scripts, or a shell loop that walks every exported name without naming one; none of
those reads the namespace today, and a review is what keeps it so. Every other name is refused,
including every other `ASSAY_*` name, every name a shell, loader, interpreter, version-control,
container or cloud tool reads, and every name the run already passes. A name in the namespace that
is shaped like a credential is refused too. At run time the operator names one input root. A value
is passed only if it resolves, after following symbolic links, to an existing directory inside that
root. The root must not be the filesystem root, and must not be or contain the operator's home
directory, taken both from `HOME` and from the account's user database, since a launcher can
override `HOME`. The database home is looked up by the account's numeric id through a route that
never reads `HOME` (the system's name service on Linux). If that lookup fails, every declared path
input in the run is refused; the run never falls back to `HOME` alone. Rows that did not declare a
name never see its value. The root, in both the form the operator gave and its resolved form, is
replaced by a placeholder in row output and in the recorded origin. Because a root that contains a
home directory is refused, what this channel records never shows the home directory or any path
above the root. Directory names below the root are recorded as they are, so the operator should
choose a root whose subdirectories carry no personal names. The host lane has no filesystem
confinement, so a row can still print any other path it can reach. That exposure exists today and
this channel does not change it. An input whose file content would be trusted as a fetched copy of a
live page is not admitted; that needs its own provenance design.

Options:
1. **Admit directories and alias maps, as above** — the four held rows can be amended, renaming
   their variables into the namespace, and run; the row that also reads capture files declares
   their directory as a second, single-directory input. A map is accepted only as a JSON object of
   at most eight short lower-case aliases, each value checked as a directory, and is passed on
   re-written in a fixed order.
2. **Admit single directories only** — simpler. Each of the four rows that uses an alias map must
   be rewritten to read one variable per alias before it can run.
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
2. **Root and value check, at run time.** Add `--input-root DIR` to `statusgen verifyrun`.
   - **The root.** Keep two forms: the given form (`filepath.Abs` of the flag) and the resolved form (`filepath.EvalSymlinks` of that). Refuse the root when it does not exist or is not a directory. Refuse it when either form is the filesystem root. Collect the home directories: `HOME` when set, and the account's user-database home, each in its given and resolved forms.
     - **The user-database home** is looked up by the numeric uid (`os.Getuid()`) through a route that never reads the environment (Context facts, user-database home). Never use `os/user.Current` or `os/user.LookupId` on Linux: in the release build without cgo both return a user built from `HOME` when the account is absent from `/etc/passwd`. On Linux, run the name-service lookup `getent passwd <uid>` by absolute path (`/usr/bin/getent`, then `/bin/getent`; never a `PATH` search), so a directory-service account is found too. Start it with a fixed minimal environment (`LC_ALL=C` and nothing else), never the inherited one, so no inherited loader or locale setting can change its output. Accept its output only as exactly one line of seven colon-separated fields whose third field is the uid and whose sixth field is a non-empty absolute path; that field is the database home. On darwin, `os/user.LookupId(strconv.Itoa(os.Getuid()))` is acceptable, because darwin's `os/user` reaches `getpwuid_r` through the system library with no environment fallback; a build with the `osusergo` tag loses that property and must not be used. On any other platform there is no accepted lookup. The lookup sits behind one package-level function variable and the `getent` path behind one package-level variable, so a test can replace each.
     - **When the database lookup fails** (no `getent` at either path, a non-zero exit, output of any other shape, a darwin lookup error, or another platform), the database home is undetermined, and every declared path input in the run is refused as could-not-check. Never fall back to `HOME` alone, and never pass. `HOME` unset with a database home found is not a failure; the root is then checked against the database home's forms only.
     - Refuse the root when either of its forms equals, or is an ancestor of, any collected home form (`relWithin` with the home inside the root). Also refuse it when its resolved form is the same file (`os.SameFile`) as any home form or any ancestor of one, so the rule holds by file identity as well as by spelling: a case-insensitive volume or a bind mount can give one directory two spellings that `relWithin` sees as unrelated. The same-file comparison sits behind one package-level function variable, so a test can make it report two unrelated spellings as one file and drive this refusal on every host, not only on one that has a case-insensitive volume. This check compares the root itself, not each directory below it: a directory below the root is checked by spelling (`relWithin`) only, so the operator names a root that holds no other path to a home directory.
     - Refuse the root when either form is not reproduced byte for byte by the map encoder: encode the form as a JSON string through a `json.Encoder` with `SetEscapeHTML(false)` and refuse when the text between the quotes differs from the form. In Go's `encoding/json` that refuses `"`, `\`, U+0000 to U+001F, U+2028, U+2029 and any invalid UTF-8 (which the encoder writes as U+FFFD). State the rule as this round trip, not as a fixed byte list, so a change in the encoder cannot reopen it. A re-serialised map value then carries the root byte for byte, and the literal redaction in Task 5 matches it.
   - **Per row**, for each declared name, read the inherited value and:
     - `dir`: refuse empty, a value holding NUL, newline or carriage return, a value that does not resolve, a value that is not a directory after resolution, and a value that is not inside the resolved root (`relWithin`), symbolic links included. Pass `NAME=<resolved path>`. A row that reads named files declares their directory this way; the admission checks the directory only, because it cannot see which files a row later opens, so keeping each file inside the directory is the reading row's own check (Context facts, adopter shapes).
     - `map`: refuse anything but one JSON object. Refuse duplicate keys (read with a token decoder; the default decoder keeps the last), more than eight entries, a key that is not `^[a-z][a-z0-9-]{0,15}$` (so an upper-case source id is refused), and a non-string value. Check each value as `dir`; one bad entry refuses the whole map. Pass the object re-serialised with sorted keys and resolved paths, written through a `json.Encoder` with `SetEscapeHTML(false)`, so that `<`, `>` and `&` in a path are not rewritten as `<`-style escapes that the literal redaction would miss.
   - Without `--input-root`, refuse every declared path input. A declared name with no inherited value is could-not-run with the existing no-value note, generalised to name the declaring cell's kind: a `service` row's note stays "the row's service tag declares NAME, but this run has no value for it", and a `host` row's note reads "the row's host tag declares NAME, but this run has no value for it".
   Every refusal leaves the row could-not-run with a note naming the name and the refusal, never pass and never fail. The value is never echoed in the note, and neither is the root.
3. **Names: one allow-listed namespace, checked at run time on admission's own copy.** A path input name must match `^ASSAY_INPUT_[A-Z][A-Z0-9_]{0,31}$`; every other name is refused. This one rule refuses every `rowEnvNameClass` class, every directory-valued configuration pointer whatever tool reads it, every other `ASSAY_*` name, and the `ASSAY_TEST_*` and `DEVENV_*` namespaces (they have their own channels). Inside the namespace, also refuse a name with a credential-shaped part (`TOKEN`, `SECRET`, `PASSWORD`, `CREDENTIAL`, `PRIVATE`, a `_KEY` suffix), and any name in `admittedRowPassNames`, `admittedRowInputs` or `admittedReplayInputVar`, so a later addition to one of those sets can never be shadowed or duplicated by a declaration. Keep the namespace unread with a structural test, `TestRowInputToolReads` (planned), over the non-test sources of every Go module in this repository (each tracked `go.mod`) and every tracked `*.sh` file outside `testdata/`. The test picks shell scripts by the `.sh` extension only. It does not read Python files, extensionless scripts, or any other language, and it cannot see a shell loop that walks every exported name (`compgen -e`, `${!ASSAY_@}`, `env | grep`) without naming the namespace; the Context facts record these classes, and review covers them:
   - a Go string literal or named constant whose value starts with `ASSAY_INPUT_` is flagged, whatever receives it (`os.Getenv`, `os.LookupEnv`, or an environment wrapper such as cellctl's `Env.Get` at `tools/desk/cmd/cellctl/homeresolve.go:77`). Constants are resolved, as `admittedReplayInputVar` (`statusgen/verifieradmission.go:377`) is a constant-named read today, so a read through a constant is not missed;
   - a Go prefix match (`strings.HasPrefix`, `strings.CutPrefix`, `strings.TrimPrefix`) whose literal or constant prefix is a non-empty prefix of `ASSAY_INPUT_` is flagged;
   - either kind of match is allowed only when its file and function are on a committed list beside the test, each entry with a one-line reason. At authoring time the list is exactly the six prefix sites in Context facts plus the admission's own namespace check that this brief adds. The test fails on a new match and on a list entry that no longer matches;
   - a `*.sh` file naming the namespace is flagged.
   The test's committed planted fixtures under `statusgen/testdata/rowinput/` (planned) hold a literal read, a constant-named read, an unlisted prefix match and a shell read, and the test must flag each.
4. **Per row only.** Add the admitted values to the declaring row's environment after the scrub, through the same per-row path as the service add-back. A row that did not declare a name never receives it, and a row reading an undeclared scrubbed name stays could-not-run as today.
5. **Record and redact.** Add both forms of the root to the row's literal redaction set, longest first, each written `<input-root>` in output and reason. Add one origin line per admitted name: `origin: NAME=dir:<input-root>/<relative path>` or `origin: NAME=map:{<alias>:<input-root>/<relative path>,…}`. The witness carries these lines as it carries the service origin record. What this channel records never shows the root or a path above it. A relative path below the root is shown as it is, and a row's own output of a path it computes outside the root is not redacted (Context facts, host lane).
6. **Container lane.** In the container-netns lane, a row declaring path inputs is could-not-run with a note that path inputs are admitted on the host lane only. This brief changes no lane's mounts.
7. **Pin it.** Write `statusgen/rowinput-mutations.json` (planned): the harness's positive control plus exactly these thirteen mutants: drop the containment check, skip symbolic-link resolution, add a value back to an undeclared row, admit a credential-shaped name, admit a name outside the namespace, accept a root that contains the home directory, skip the root redaction, redact only the resolved form of the root, turn HTML escaping back on in the map encoder, fall back to `HOME` when the user-database lookup fails, replace the Linux `getent` lookup with `os/user.LookupId` on the account's uid, drop the encoder round-trip check on the root, and drop the file-identity (`os.SameFile`) check on the root. Each must be caught; the file-identity mutant is caught by row 2's `file-identity` case, which replaces the comparison and so runs on every host. `muhar` reports the positive control on its own line and leaves it out of `Totals`, so a conforming spec prints `Totals: 13 caught`; Verify row 9 enforces that floor of 13 in its command and prints the caught count as its last line, so the grader's floor reads that count.
8. Document the host declaration form and the namespace in `docs/brief-rules.md` rule 45 and `spec/brief-v1.md`. Write the changelog fragment.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `cd statusgen && go test . -run '^TestRowInputDirAdmit$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r1.out" 2>&1 && grep -q -- '--- PASS: TestRowInputDirAdmit' "${TMPDIR:-/tmp}/sg50-r1.out"` | exit 0; output contains "--- PASS: TestRowInputDirAdmit" — a host row declaring `ASSAY_INPUT_<NAME>=dir` with a value inside the root receives the resolved path; a sibling row that does not declare it receives nothing; the origin line reads `<input-root>/…`; a row declaring one `map` name and one `dir` name receives both, with one origin line each; with the root given through a symbolic link, row output printing either the given or the resolved root shows `<input-root>` |
| 2 | check:ci +mutation | `cd statusgen && go test . -run '^TestRowInputValueRefusals$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r2.out" 2>&1 && grep -E -- '^ +--- PASS: TestRowInputValueRefusals/file-identity ' "${TMPDIR:-/tmp}/sg50-r2.out" && grep -E -- '^ +--- [A-Z]+: TestRowInputValueRefusals/case-volume ' "${TMPDIR:-/tmp}/sg50-r2.out" && grep -- '^--- PASS: TestRowInputValueRefusals ' "${TMPDIR:-/tmp}/sg50-r2.out"` | exit 0; output contains "--- PASS: TestRowInputValueRefusals/file-identity" and "--- PASS: TestRowInputValueRefusals"; the command prints go test's own result lines for the `file-identity` subtest, then the `case-volume` subtest, then the parent test, and exits non-zero when either named subtest has no result line. The `case-volume` line reads `--- PASS` on a host with a case-insensitive temporary volume and `--- SKIP` on a host with none; it is printed so the Evidence shows which, and no claim of this row rests on it — each refusal in Task 2 is could-not-run with its named note, never pass or fail, and no note holds the value or the root: empty; NUL or newline; unresolvable; a file declared `dir`; `..` escape; a symbolic link out of the root; no `--input-root`; root `/`; root equal to `HOME`; root an ancestor of `HOME`; root an ancestor of the user-database home while `HOME` points elsewhere; root reaching an ancestor of a home only through a symbolic link; the database lookup (replaced by the test) reports the uid absent while `HOME` is set and points elsewhere, so every declared path input is refused as could-not-check and none is checked against `HOME` alone; the Linux lookup run against a fake `getent` that exits 2 (uid not found), and against one printing a line whose uid field differs or whose home field is empty or relative, returns an error; a fake `getent` that prints its own environment shows only the fixed environment, whatever the parent's environment holds; a root that is the same directory as an ancestor of a home under another spelling is refused by file identity, in the `file-identity` subtest, which replaces the same-file comparison so that it reports the root and a home ancestor, under spellings `relWithin` sees as unrelated, as one file, and so runs on every host; the `case-volume` subtest repeats that case with the real comparison on a case-insensitive temporary volume where the host has one and calls `t.Skip` by name where it has none; with `HOME` unset and the database home found, a root containing that home is refused; a root form holding `"`, `\`, a control character, U+2028, U+2029 or invalid UTF-8 (each a form the map encoder does not reproduce byte for byte). A host row declaring a name with no inherited value carries the note "the row's host tag declares …", and a service row's note is unchanged |
| 3 | check:ci +mutation | `cd statusgen && go test . -run '^TestRowInputMapShape$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r3.out" 2>&1 && grep -q -- '--- PASS: TestRowInputMapShape' "${TMPDIR:-/tmp}/sg50-r3.out"` | exit 0; output contains "--- PASS: TestRowInputMapShape" — a valid map passes re-serialised with sorted keys and resolved paths; a map whose root path holds `<`, `>` and `&` passes with those bytes unescaped, and its echo in row output shows `<input-root>`; a map whose entry holds U+2028 in a directory name below the root passes, and its echo still shows `<input-root>` before the escaped part; a non-object, a duplicate key, nine entries, a bad key, an upper-case key, a non-string value, an entry whose value is a regular file and one out-of-root entry each refuse the whole map |
| 4 | check:ci +mutation | `cd statusgen && go test . -run '^TestRowInputNameDeny$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r4.out" 2>&1 && grep -q -- '--- PASS: TestRowInputNameDeny' "${TMPDIR:-/tmp}/sg50-r4.out"` | exit 0; output contains "--- PASS: TestRowInputNameDeny" — refused by the lint and, separately, by admission with the lint bypassed: PATH, an `LD_` name, a `GIT_` name, a `GH_` name, `DOCKER_CONFIG`, `GNUPGHOME`, `CLOUDSDK_CONFIG`, `AZURE_CONFIG_DIR`, `ASSAY_CONFIG_HOME`, an `ASSAY_TEST_` name, a `DEVENV_` name, a commit-id input, the replay input, `ASSAY_INPUT_` with an empty suffix, a credential-shaped name inside the namespace, and a name in `admittedRowPassNames`; a well-formed `ASSAY_INPUT_` name is accepted by both |
| 5 | check:ci +mutation +dereference | `cd statusgen && go test . -run '^TestRowInputToolReads$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r5.out" 2>&1 && grep -q -- '--- PASS: TestRowInputToolReads' "${TMPDIR:-/tmp}/sg50-r5.out"` | exit 0; output contains "--- PASS: TestRowInputToolReads" — across every Go module of the repository and every tracked `*.sh` file outside `testdata/`, every Go literal, constant or prefix match covering the `ASSAY_INPUT_` namespace is on the committed list (the six prefix sites in Context facts plus the admission's own check), every list entry still matches, and no `*.sh` file names the namespace; the planted fixtures under `statusgen/testdata/rowinput/` (planned) — a literal read, a constant-named read, an unlisted prefix match and a shell read — are each flagged |
| 6 | check:ci | `cd statusgen && go test . -run '^TestRowInputLint$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r6.out" 2>&1 && grep -q -- '--- PASS: TestRowInputLint' "${TMPDIR:-/tmp}/sg50-r6.out"` | exit 0; output contains "--- PASS: TestRowInputLint" — a well-formed host declaration lints clean; a missing kind, an unknown kind, names on a bare `host` cell, a duplicate and a `check:ci` row with a declaration are each a PROBLEM; an existing `service:` declaration lints as before |
| 7 | check:ci | `cd statusgen && go test . -run '^TestRowInputContainerLane$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r7.out" 2>&1 && grep -q -- '--- PASS: TestRowInputContainerLane' "${TMPDIR:-/tmp}/sg50-r7.out"` | exit 0; output contains "--- PASS: TestRowInputContainerLane" — in the container-netns lane a row declaring path inputs is could-not-run with the host-only note |
| 8 | check:ci +flow | `cd statusgen && go test . -run '^TestRowInputFlow$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r8.out" 2>&1 && grep -q -- '--- PASS: TestRowInputFlow' "${TMPDIR:-/tmp}/sg50-r8.out"` | exit 0; output contains "--- PASS: TestRowInputFlow" — verifyrun on a fixture brief whose host row runs `test -d "$ASSAY_INPUT_<NAME>/sub"`: with `--input-root` the row passes and the witness carries the origin line with `<input-root>`; without the flag the same row is could-not-run; a second host row whose command runs a committed helper script under `statusgen/testdata/rowinput/` (planned) and never names the variable, while the script reads one declared `dir` name and one declared `map` name and checks a file below the directory and a directory under each alias, passes with `--input-root` and its witness carries both origin lines; the lint, the admission and the witness agree |
| 9 | check +mutation | `d=$(mktemp -d "${TMPDIR:-/tmp}/sg50-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec rowinput-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE '^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out" && ! grep -qE '^Totals: [0-9] caught' "$d/out" && ! grep -qE '^Totals: 1[0-2] caught' "$d/out" && sed -nE 's/^Totals: ([0-9]+) caught, .*/caught \1/p' "$d/out"` | exit 0; output contains `0 NOT CAUGHT, 0 could-not-mutate`; the last line reads `caught <n>` with n at least 13, the count taken from muhar's `Totals: <n> caught, 0 NOT CAUGHT, 0 could-not-mutate.` line (the thirteen Task 7 mutants; the positive control is reported on its own line, not in `Totals`); the command itself exits non-zero on a `Totals` count below 13 |
| 10 | check +flow | `d=$(mktemp -d "${TMPDIR:-/tmp}/sg50-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/50 --delivery f10d1a53ed432cb95ba45708a700f603a3b8604f --base 0b09c0cb8ded686d792aaa1b403a082105f7699e` | exit 0, post-merge: `ASSAY_DELIVERY_SHA` is the merged delivery commit and `ASSAY_DELIVERY_BASE_SHA` its first parent. Each `consumers:` path routed to this brief is corroborated by the delivery diff; the two out-of-scope entries stay review judgments |

Pre-mortem (what goes wrong if this ships wrong, and which row catches it):

| Failure mode | Caught by |
|---|---|
| Containment checked on the unresolved path, so a symbolic link inside the root points out | rows 2, 9 |
| The root is an ancestor of the home directory, so every credential store under it is admissible | rows 2, 9 |
| `HOME` is overridden by a launcher, so a root containing the real home passes a check against `HOME` alone | rows 2, 9 |
| The database home is read through `os/user`, which in the release build without cgo returns `HOME` for an account absent from `/etc/passwd`, or a failed lookup falls back to `HOME`, so the `HOME`-override defence does nothing | rows 2, 9 (fall-back-to-`HOME` and `LookupId` mutants) |
| An inherited environment setting changes the `getent` lookup's output | row 2 (fixed-environment case) |
| The root names an ancestor of a home by another spelling of the same directory, so a spelling-only check passes it | rows 2, 9 (row 2's `file-identity` subtest, which replaces the same-file comparison and runs on every host, and the file-identity mutant) |
| The value reaches every row, not only the declaring one | rows 1, 9 |
| A directory-valued configuration pointer, or a name some tool reads, is admitted because a deny-list missed it | rows 4, 9 (outside-namespace mutant) |
| A credential-shaped or tool-steering name is admitted because the lint passed and admission trusted it | rows 4, 9 |
| A Go source or `*.sh` file starts reading a name in the namespace, directly, through a constant or through a prefix match | row 5 (structural, with planted fixtures) |
| A Python file, an extensionless script or a shell loop over every exported name starts reading the namespace | no row: outside the structural test (Context facts); review only |
| The operator's root path lands in public Evidence because a row printed the other form of it | rows 1, 9 (one-form redaction mutant) |
| The JSON encoder escapes `<`, `>` or `&` in the root, so the literal redaction misses it | rows 3, 9 (HTML-escape mutant) |
| The root holds U+2028, U+2029 or invalid UTF-8, which the encoder rewrites whatever its settings, so the literal redaction misses the re-serialised root | rows 2, 9 (round-trip mutant) |
| A map smuggles a string through a non-path entry or a duplicate key | row 3 |
| The map kind is widened to carry file paths or upper-case ids, so a row's file map passes without a directory check | row 3 (upper-case key and file-valued entry refuse the map) |
| A row whose command runs a script that reads the declared name never receives it, because the add-back is keyed on the command text | row 8 (helper-script row) |
| The lint and admission disagree on one declaration | rows 4, 8 |
| A container-lane row silently runs without its input and fails as a defect | row 7 |
| The adopting rows still cannot run after merge | no row here: adopting rows change in their own repositories; this is review-only for this brief |

## Acceptance amendment — 2026-12-25 (version 2)

Version 2 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 10 (Command).** It took the commit from the environment; it now names the delivered commit and its parent.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `cd statusgen && go test . -run '^TestRowInputDirAdmit$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r1.out" 2>&1 && grep -q -- '--- PASS: TestRowInputDirAdmit' "${TMPDIR:-/tmp}/sg50-r1.out"` | fail exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=1 · head=b9e66accc2de · delivering=f10d1a53ed43 |
| 2 | `cd statusgen && go test . -run '^TestRowInputValueRefusals$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r2.out" 2>&1 && grep -E -- '^ +--- PASS: TestRowInputValueRefusals/file-identity ' "${TMPDIR:-/tmp}/sg50-r2.out" && grep -E -- '^ +--- [A-Z]+: TestRowInputValueRefusals/case-volume ' "${TMPDIR:-/tmp}/sg50-r2.out" && grep -- '^--- PASS: TestRowInputValueRefusals ' "${TMPDIR:-/tmp}/sg50-r2.out"` | pass exit=0 sandbox=container-netns | sha256:f06447f1ce57 | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=1 · head=b9e66accc2de · delivering=f10d1a53ed43 |
| 3 | `cd statusgen && go test . -run '^TestRowInputMapShape$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r3.out" 2>&1 && grep -q -- '--- PASS: TestRowInputMapShape' "${TMPDIR:-/tmp}/sg50-r3.out"` | fail exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=1 · head=b9e66accc2de · delivering=f10d1a53ed43 |
| 4 | `cd statusgen && go test . -run '^TestRowInputNameDeny$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r4.out" 2>&1 && grep -q -- '--- PASS: TestRowInputNameDeny' "${TMPDIR:-/tmp}/sg50-r4.out"` | fail exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=1 · head=b9e66accc2de · delivering=f10d1a53ed43 |
| 5 | `cd statusgen && go test . -run '^TestRowInputToolReads$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r5.out" 2>&1 && grep -q -- '--- PASS: TestRowInputToolReads' "${TMPDIR:-/tmp}/sg50-r5.out"` | fail exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=1 · head=b9e66accc2de · delivering=f10d1a53ed43 |
| 6 | `cd statusgen && go test . -run '^TestRowInputLint$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r6.out" 2>&1 && grep -q -- '--- PASS: TestRowInputLint' "${TMPDIR:-/tmp}/sg50-r6.out"` | fail exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=1 · head=b9e66accc2de · delivering=f10d1a53ed43 |
| 7 | `cd statusgen && go test . -run '^TestRowInputContainerLane$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r7.out" 2>&1 && grep -q -- '--- PASS: TestRowInputContainerLane' "${TMPDIR:-/tmp}/sg50-r7.out"` | fail exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=1 · head=b9e66accc2de · delivering=f10d1a53ed43 |
| 8 | `cd statusgen && go test . -run '^TestRowInputFlow$' -count=1 -v > "${TMPDIR:-/tmp}/sg50-r8.out" 2>&1 && grep -q -- '--- PASS: TestRowInputFlow' "${TMPDIR:-/tmp}/sg50-r8.out"` | fail exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=1 · head=b9e66accc2de · delivering=f10d1a53ed43 |
| 9 | `d=$(mktemp -d "${TMPDIR:-/tmp}/sg50-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && (cd statusgen && "$d/muhar" -spec rowinput-mutations.json -j 4 > "$d/out" 2>&1); rc=$?; tail -1 "$d/out"; test "$rc" -eq 0 && grep -qE '^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate' "$d/out" && ! grep -qE '^Totals: [0-9] caught' "$d/out" && ! grep -qE '^Totals: 1[0-2] caught' "$d/out" && sed -nE 's/^Totals: ([0-9]+) caught, .*/caught \1/p' "$d/out"` | fail exit=1 sandbox=container-netns | sha256:56791ceb0343 | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=1 · head=b9e66accc2de · delivering=f10d1a53ed43 |
| 10 | `test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && d=$(mktemp -d "${TMPDIR:-/tmp}/sg50-sg.XXXXXX") && (cd statusgen && go build -o "$d/statusgen" .) && "$d/statusgen" --root . --consumers --brief statusgen/50 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | pass exit=0 sandbox=container-netns | sha256:7afab7edfb69 | 2026-12-20 | assay-verifier-app[bot] @ b9e66accc2de (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=0b09c0cb8ded red rc=2 · head=b9e66accc2de · delivering=f10d1a53ed43 |
Tree-Digest: sha256:6a21967245daaf18173c1e30414081ee76e927835a6e3fc1de5c639ff3913786
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9449 run=efa8961bc9492fef277966b95f2887f98a9f216a82f71dd4c6656faaa7535dc1 source=b9e66accc2de0bc490b4c0cdbde971f1826f2717 brief=docs/streams/statusgen/brief-50-declared-path-checked-row-inputs-for-admitted-verify-rows.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=efa8961bc9492fef277966b95f2887f98a9f216a82f71dd4c6656faaa7535dc1 source=b9e66accc2de0bc490b4c0cdbde971f1826f2717 tree=sha256:6a21967245daaf18173c1e30414081ee76e927835a6e3fc1de5c639ff3913786 witness=sha256:8c7086c79f88901bb37ef66c653842df9b5a5d0d29b21b09a3b97819134b5356 opened=2026-12-20T16:05:23Z closed=2026-12-20T16:20:28Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Non-implementer verifier (attestation medici-finance/assay#9449, claude-opus-5-5, strong) at merged main b9e66accc2de, delivery merge f10d1a53ed43 (medici-finance/assay#9412, base 0b09c0cb8ded). All ten rows ran once in one closed container-netns admission bracket: the pinned verify-runner image above, `--pull never --network none --read-only`, a read-only module cache (digest above) and a read-only git history. `statusgen verifyrun --bracket-digest` reads verdict=match. `deskdispatch --check-verifier` exited 0 before any row and again after this entry was written.

Fail-first: the risk answer sensitive-data is yes, so every row also ran at the base commit 0b09c0cb8ded in the same run. All ten rows are red at base (rows 1-9 rc=1, row 10 rc=2).

Per row. The witness grade binds (medici-finance/assay#9230); a cause given below is context, not a regrade.

| Row | Witness grade | Base | Cause / note |
|-----|---------------|------|--------------|
| 1 | fail exit=0 | red rc=1 | check-definition, medici-finance/assay#9063 |
| 2 | pass exit=0 | red rc=1 | pass, discriminating |
| 3 | fail exit=0 | red rc=1 | check-definition, medici-finance/assay#9063 |
| 4 | fail exit=0 | red rc=1 | check-definition, medici-finance/assay#9063 |
| 5 | fail exit=0 | red rc=1 | check-definition, medici-finance/assay#9063 |
| 6 | fail exit=0 | red rc=1 | check-definition, medici-finance/assay#9063 |
| 7 | fail exit=0 | red rc=1 | check-definition, medici-finance/assay#9063 |
| 8 | fail exit=0 | red rc=1 | check-definition, medici-finance/assay#9063 |
| 9 | fail exit=1 | red rc=1 | environment, medici-finance/assay#9177 |
| 10 | pass exit=0 | red rc=2 | pass, discriminating |

Totals: 2 pass, 8 fail, 0 could-not-run.

- Rows 1 and 3-8: each command sends the `go test` output to a file and then asserts with `grep -q`. The row therefore prints nothing (output sha256:e3b0c44298fc is the empty string), and its Expect, output containing `--- PASS: TestRowInput…`, cannot be met from the row's own output. Exit 0 means the test passed and grep found the line in the file, but that is not the graded assertion. This is the defect class tracked by medici-finance/assay#9063 (related: medici-finance/assay#7389). Verify-row amendment request: print the matched line, for example by dropping `-q` as row 2 does. Row 2 shows that shape grades correctly.
- Row 9: muhar finished with rc 0, and the row failed on its `0 NOT CAUGHT` assertion. A supplemental probe (no credit; same pinned image, read-only, no network) re-ran the muhar step with its full output kept:
  - muhar found the tree read-only and mutated an isolated copy, so the medici-finance/assay#9274 read-only cause did not apply;
  - "Harness healthy: baseline GREEN, positive control CAUGHT";
  - "Totals: 27 caught, 1 NOT CAUGHT, 0 could-not-mutate".

  The surviving mutant is "replace Linux getent with os/user.LookupId", which breaks a Task 2 obligation. The test that should catch it, TestRowInputValueRefusals's getent control, needs os/user.LookupId to succeed for the run uid. In the container, uid 501 has no passwd entry (`getent passwd 501` exits 2), so LookupId fails and the mutant falls back to the original getent path. That makes the mutant equivalent in this lane. The missing run-uid passwd entry is a container-lane gap tracked by medici-finance/assay#9177. No deliverable defect was observed. A runner whose uid has a user-database entry is needed to grade this row green.

No acceptance obligation was observed to fail. Every non-pass row is a check-definition defect (rows 1 and 3-8) or a lane gap (row 9).

Risk-bearing values (the diff is reversible, with irreversible: no; sensitive-data: yes). Enumerated from the diff and the Deliverables:
- `rowInputSuffixRe` (statusgen/verifieradmission.go:831)
- `rowInputCredentialParts` (:835)
- the `ASSAY_INPUT_` prefix (:845)
- the `_KEY` suffix (:854)
- `rowInputRootPlaceholder` (:873)
- `rowInputMapMax` (:877)
- `rowInputAliasRe` (:879)
- `rowInputGetent` (:894)
- `rowInputGetentTimeout` (:1001)
- `rowInputGetentCap` (:1003)
- the getent environment `LC_ALL=C` (:1031)

Ranked: the name namespace, the credential parts, the map bound and alias grammar, and the getent paths decide what a row can receive. They come first and are derived below. The timeout, the output cap and the placeholder are reversible operational knobs, so they rank last.

RISK-VALUE: DERIVED — rowInputSuffixRe = `^[A-Z][A-Z0-9_]{0,31}$` (after the `ASSAY_INPUT_` prefix) @ statusgen/verifieradmission.go:831 — Task 3 fixes the name grammar as `^ASSAY_INPUT_[A-Z][A-Z0-9_]{0,31}$` (the name namespace is one of the points put to the human on decision issue medici-finance/assay#9407); the namespace is the one the Context facts show no Go source or script reads, so the allow-list cannot shadow a tool's own variable.
RISK-VALUE: DERIVED — rowInputCredentialParts = `{"TOKEN","SECRET","PASSWORD","CREDENTIAL","PRIVATE"}` plus the `_KEY` suffix @ statusgen/verifieradmission.go:835 and :854 — Task 3 lists exactly these parts; refusing a credential-shaped name inside the namespace keeps a secret-carrying variable from being declared as a path input, which is the sensitive-data risk this brief carries.
RISK-VALUE: DERIVED — rowInputMapMax = `8` @ statusgen/verifieradmission.go:877 — Task 2 and Option 1 set at most eight aliases; the adopting rows each need two, so eight bounds the input without blocking them.
RISK-VALUE: DERIVED — rowInputAliasRe = `^[a-z][a-z0-9-]{0,15}$` @ statusgen/verifieradmission.go:879 — Task 2 fixes this key grammar so an upper-case source id is refused; the adopters' aliases are short lower-case words.
RISK-VALUE: DERIVED — rowInputGetent = `{"/usr/bin/getent","/bin/getent"}` @ statusgen/verifieradmission.go:894 — Task 2 requires these absolute paths in this order and never a PATH search, so an inherited PATH cannot substitute the user-database lookup.

**VERIFY: BLOCKED** — no obligation observed to fail; rows 1 and 3-8 check-definition (medici-finance/assay#9063), row 9 lane gap (medici-finance/assay#9177)

## Review
Gate: human (from frontmatter — a risk answer is yes). Human gate is MANDATORY. Reviewer records verdict + date in the stream README table.
