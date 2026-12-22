# statusgen

**Provenance**: a **history-free copy** — no upstream git history carried over.

Consumers do not vendor it — they install the pinned release binary and verify
its sha256 against their `.assay-versions` pin file.

Module path: `github.com/medici-finance/assay/statusgen`. The module path
intentionally differs from the repo slug.

## What it does

`statusgen` generates a `STATUS.md` from a repo's `docs/streams/*/README.md`
brief tables plus two registers, `docs/streams/FINDINGS.md` and
`docs/streams/INTAKE.md`. Each stream directory's `README.md` frontmatter and
brief-row table are parsed, findings are cross-applied to the streams they
affect (flagging affected briefs until resolved), and a single aggregated
view — including a priority/staleness-ranked "Next-up" batch — is emitted.
It supports three modes: default (write `STATUS.md`), `--lint` (run every
source check and build the view, but never read or write `STATUS.md` — the
PR-side gate), and `--check` (verify the committed `STATUS.md` byte-matches a
fresh regen — the drift gate). The model is **single-writer**: only one CI
job (typically triggered on push to the default branch) ever commits
`STATUS.md`; every other context (PRs, local runs) only reads or lints.

After evaluating sources, both gate modes end stdout with exactly one
machine-parseable verdict line: `LINT: PASS` / `LINT: FAIL <n> problem(s)` for
`--lint`, and `CHECK: PASS` / `CHECK: DRIFT <n>` for `--check`.
A run that an internal error stopped first (for example a stream directory with
no `README.md`) also prints `statusgen: stopped before the checks ran` on stderr.

A configuration refusal stops `--lint` **before evaluation**, with exit **5**
and exactly `LINT: REFUSED configuration; trust-dependent checks could-not-check`
on stdout. The existing `assay-config: REFUSED` diagnostics and a summary on
stderr explain the unavailable trust axis. This also applies to repeated
`--root` and `--diff-base`; a refusal is never a demotable source problem.
Under `--diff-base`, a head or base lint that does not complete (for example a
tree statusgen cannot load, including a base with no `docs/streams`) stops the
run with exit **1**: stderr names that tree as could-not-check and no
base-vs-diff comparison is made. It is never read as a tree with no problems.
A plain `--lint` still judges the head on its own.
Ordinary lint success remains exit **0**, source problems exit **1**, and
argument/usage errors exit **2**. Check the exit status from the same invocation;
`go run` wraps a binary's nonzero status, so use the built binary when the exact
code matters. See [the caller inventory](../docs/statusgen-lint-refusal.md).

## Layout

This package is its own Go module, rooted at `statusgen/` (not at the repo
root) — see "Standalone layout" below for why.

```
statusgen/
├── go.mod, go.sum       # module github.com/medici-finance/assay/statusgen
├── *.go, *_test.go      # single `main` package
└── testdata/            # fixture repos used by the test suite
```

## Invocation

Run against any target repo root that follows the `docs/streams/` convention
(the target repo need not be this one — pass `--root` to point elsewhere):

```bash
cd statusgen

# Regenerate STATUS.md at the target repo root (default mode).
go run . --root /path/to/target-repo

# PR gate: run every check (streams, brief schema, findings, links) and build
# the view, but never touch STATUS.md.
go run . --root /path/to/target-repo --lint

# Drift gate: fail if the committed STATUS.md doesn't match a fresh regen.
go run . --root /path/to/target-repo --check

# consumers: gate — corroborate the routing claims of the briefs THIS BRANCH
# touches against its own three-dot diff (brief-rules.md rule 9).
go run . --root /path/to/target-repo --consumers --base origin/main
```

### `verifyrun` — the execution witness

`statusgen verifyrun` is a positional sub-command (like `init`), with its own flag
namespace — the parent parser's `--check` and `--brief` mean something else.

```bash
# Run every Verify row of a brief and APPEND a witness row per row to its Evidence.
statusgen verifyrun --brief docs/streams/<stream>/brief-NN-<slug>.md

# Same, but print the table instead of writing it back.
statusgen verifyrun --brief docs/streams/<stream>/brief-NN-<slug>.md --dry-run

# Audit an existing witness table. Runs nothing.
statusgen verifyrun --check docs/streams/<stream>/brief-NN-<slug>.md
```

Each row runs in a fresh subshell at the repo root. The command is the Command
cell's first code span, or — in a cell that mixes prose and spans — the first span
marked `cmd:` (`` `cmd: go test ./pkg/ -count=1` ``), which always wins over the first
span (issue #1805; `--lint` NOTICEs a prose cell whose first span is not a command as
`prose-led-command`, and `verifyrun` records such a row could-not-run without
executing it — the mention is not the check, and a word like `gh` exits 0; the per-row
NOTICE covers open briefs, and a closed brief's rows collapse into one summary line;
the check:ci verdict re-execution lane refuses such a row unrun, and `--check` does not
audit an old pass witness on it as pass).
A Command cell whose lifted command is only a shell comment is the same case (issue
#2684): a row that asks a reviewer to inspect `## Coverage` requires the review
evidence, but lifted as a command the heading is a comment — it exits 0 with no output
and used to witness a pass for a check that never looked. A lifted command whose first
non-blank character is `#` is now flagged `prose-led-command` ("a shell comment")
whatever surrounds it — even as the cell's only span, and even as the command a `cmd:`
marker names (a marker names the command to run, and a comment runs nothing) — so
`verifyrun` records the row could-not-run without executing it, `--check` does not audit
an old pass witness on it as pass, and the check:ci re-execution lane refuses it. The
tools/desk executors agree cell for cell: `verifyloop` records such a row as a non-zero
(127) could-not-run without executing it, and `deskrebaseline` does not probe it. They
judge the raw cell on statusgen's lift (the marked command, else the first code span)
as well as on their own legacy lift (the whole unwrapped cell, which is what they run),
so a cell like `` `## Coverage`: confirm it `` — which `sh` would run as the `:` no-op
once the comment-only substitution expands to nothing — is refused there too, and a
cell whose own text opens with `#` before a real span is refused by them though
statusgen runs its span (they are never the looser executor). The rule (`#` first) and
the whole-cell verdicts are held to `testdata/shell-comment-vectors.json` (`vectors` and
`cells`) in both modules. Commands that merely contain `#` — a trailing ` # comment`, a
quoted `'#'`, `a#b` — and every `cmd:`-marked real command are unchanged. Mark an actual
executable check with `cmd:` where one exists; otherwise retain the manual procedure
and its evidence obligation, and do not replace a procedure with a command that merely
exits zero; a marked comment is fixed by replacing it with the command that performs the
check. Sibling shapes left as they were, deliberately: a multi-word prose first span
that is not a comment (`resolved: no→yes`) is not flagged and lands could-not-run as exit
127 when executed, never a pass, so it needs no new arm. `--dry-run` runs rows, so
investigate a suspect procedure in an isolated fixture, never by running the real brief.

A marked command that cannot fail (`true`, `:`, `exit 0`, a lone `echo`) is NOTICEd as
`cmd-marker-vacuous`. A marker counts only where the rendered table shows it as code:
spans are found as CommonMark renders them (escaped backticks are literal), and a cell
whose prose carries an unescaped `<` or `[`, a dollar in any spelling (`$`, `\$`, `&#36;`:
math) or any character reference, or a span whose opening backticks are fused to the text
before them (an autolink, `~~`), honours no marker; the marker span itself must be set apart
by whitespace or the cell edge (plain punctuation may follow it) (`--lint` NOTICEs it as
`cmd-marker-not-honoured`; a marker that replaces a command-shaped first span is
`cmd-marker-overrides-command`). The tools/desk executors (`verifyloop`,
`deskrebaseline`) apply the same rule, held to the shared vectors in
`testdata/cmd-marker-vectors.json`. The witness records the
command (fenced with a longer backtick run when it contains backticks, so `--check`
reads back the whole command), the exit code, a sha256 fingerprint of the combined output, the date, the
executing identity, and the tree it ran against. The format and its rules live in
[`../docs/brief-rules.md`](../docs/brief-rules.md) (rules 25–26).

For fail-first contracts that require a named base diagnostic, add
`--fail-first --base-log /absolute/path/to/new-directory`. It retains each executed base row's
combined output in an owner-only directory outside the source home and binds the file's digest
in the Base witness cell. Inspect those bytes before crediting the diagnostic. See
[base-output retention](../docs/verify-row-strength.md#retaining-base-primary-output) for custody,
path restrictions and the limits of that evidence. This option does not change existing runs,
grant acceptance credit, publish logs or broaden the execution fence.

Three exit codes, and they must not be collapsed: **0** every row witnessed,
matching and passing · **1** a row failed · **2** COULD-NOT-RUN — a row has no
witness, produced no verdict, or carries a witness for a command the Verify row no
longer has. 1 says the work is wrong; 2 says the instrument did not look.

The **runner is derived from the executing identity** — `GITHUB_ACTOR` under
GitHub Actions, otherwise the repo's git identity. There is no flag for it, and
passing one is refused: a witness you can caption is a witness you can forge. With
no derivable identity `verifyrun` writes nothing and exits 2.

`--lint` never executes anything. For a `verified`/`done` brief whose Evidence
carries no witness it is **merge-base scoped** (see `spec/lifecycle-v1.md` §2.4): a
closure already on `main` at the merge-base is a NOTICE (the inherited corpus lacks
witnesses by construction), while a NEW closure made after statusgen v1.0.13 with no
witness behind one or more Verify rows is a hard PROBLEM, one line per stream.

`--consumers` has three exit codes, and the third is the point of it:
**0** nothing was disproved · **1** a routing claim is contradicted by the diff ·
**2** COULD-NOT-CHECK — the diff could not be taken, or `--brief` named a brief this
diff carries no evidence about (the post-merge re-run). "Could not check" never
renders as "checked clean". Branch mode reports entries unchanged since the
merge-base as `UNCHECKED`. Delivery mode checks those claims against the
original change.
For same-repository post-merge rows, run `verifyrun --fail-first --delivering-commit <landed-sha>`
with the brief path. Use `--consumers --brief <id> --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"`
in the row to check the delivery against its first parent.
See [consumer delivery checks](../docs/consumer-delivery-checks.md) for fail-first guards,
exact summary counts and the fallback for bare commands.

Omit `--root` to default to `.` (run from the target repo's root instead of
passing the flag).

**Comparing `--lint` output across two tree states (e.g. "is this failure
pre-existing, or did my branch cause it?") — use a real worktree, not `git
archive`.** `git archive HEAD | tar -x` is the natural-looking way to get "the
tree at commit X", but the extraction has no `.git` directory at all, and every
check that reads git history (register-ID grandfathering, the register
tombstone/field-gutting guards, the human-stamp gate, claim filtering) then
runs degraded or is skipped outright — visibly, via a `NOTICE: git metadata
unavailable …` line and per-check NOTICEs, but the set of checks that ran is
still not the same set CI runs, so the PROBLEM/NOTICE count is not comparable.
Use a real worktree instead, which keeps `.git` and resolves
`origin/main` normally:

```bash
git worktree add /tmp/at-<sha> <commit-or-branch>
go run . --root /tmp/at-<sha> --lint
git worktree remove /tmp/at-<sha>   # when done
```

`statusgen --version` prints the release tag the binary was built from
(`statusgen/vX.Y.Z`), or `dev` for an unstamped local build. Consumers pin
statusgen by tag + sha256; this is how they can CHECK the pin rather than assume
it — a stale install otherwise produces a stale board with no signal. The tag is
stamped at link time by `release-statusgen.yml`
(`-ldflags "-X main.statusgenVersion=<tag>"`).

### Replay coverage at an earlier commit

```sh
statusgen --coverage --brief <stream>/<NN> --coverage-replay-at <full-commit-sha> --json
```

The offline comparison applies the existing coverage evaluator to the checkout's
Verify and Evidence sections at both `HEAD` and a named local ancestor. Each
side reports per-row results, reasons and any available execution revision. Use
an ancestor that contains the Evidence records to examine the effect of later
pin or input changes. For example, a v2 record introduced after the supplied
commit will still report a missing record there. Cross-repository attestations
require separate source history and are outside this comparison.

The output is advisory. No Verify rows run, and the command grants no closure
credit. Omit `--json` for a text report.

### Preview a prospective delivery binding

`statusgen delivery-bind --dry-run --brief STREAM/NN --pr NUMBER --delivery SHA`
checks one GitHub merge against checkout `HEAD` and the checkout's `origin/main`
tip. Use `--root DIR` to name a checkout and supply an authorized `GH_TOKEN` for
the forge reads. The command uses the existing PR attribution and exact-head
review checks. It reads the brief's version and Verify table from the delivered
tree, and reports the declared paths shared by the PR and the landed diff.
It handles two-parent merges and one-parent landings of single-commit PRs. A
one-parent landing of a multi-commit PR needs an independently recorded main
tip from before the integration to distinguish squash from rebase.

The JSON is a preview. The protected tag writer and binding admission for
closeout will consume the corroborated fields after their own checks. The
command creates no ref, allows no historical backfill, and grants no credit.

### `reconcile` — derive lifecycle state from PRs, witnesses and approvals

`statusgen reconcile` is a positional sub-command (like `verifyrun`) that derives
each brief's lifecycle cell instead of trusting a hand-edited one. The only
PR→brief edge it reads is the `Brief:` trailer (no title or branch-name guessing);
a merged PR carrying the trailer makes the brief `implemented` at the merge SHA, an
open PR makes it `in-progress`, and a search that ran and found nothing makes it
`todo` — always with the witness it read, so a negative is never a bare default.

Not every merged trailer PR is the implementation. A PR that only authored the
brief (it adds the brief's file and touches only board READMEs, brief files and
changelog fragments) is dropped from the fold (`briefauthoring.go`). A merge the
brief's own `delivery:` list declares partial —
`{in: "<alias>#<N>", covers: partial, note: ...}` with the alias resolving
through `graph-repos.yaml` to the reconciled `--repo`, and no `covers: full`
entry for the same PR — is work in progress: it derives `in-progress`, never
`implemented`, in the trailer fold, in the `--backfill` match and in `regen`'s
drift comparator alike (`briefdelivery.go`). Use it for a skeleton or one slice
of a multi-PR delivery. A claim naming another repo is the sibling-merge
detector's, not this one's. A partial claim whose alias cannot be resolved here
(unknown, withheld, or no registry) makes the brief `unknown` and refuses
`--apply`.

Evidence-only and status-only PRs are excluded by the same diff classifier the
approval/provenance resolver uses (`evidenceshape.go`): Evidence sections,
verify-outcome records and status cells are bookkeeping, not implementation.
A potentially Evidence-shaped change whose patch or head could not be read makes
the brief `unknown` and refuses `--apply`. Every requested derived row passes
admission, including completed rows in full audits and the drift comparator.
Trailer-only apply explicitly scopes its observations to movable rows (below).
File lists and additional shape reads are cached per
PR for the run and shared with backfill. Ordinary code PRs and declared partials
need no additional shape read. A VERIFY FAIL alone never removes a delivery.

```bash
# Online: read the repo's PRs over the REST API and derive.
statusgen reconcile --root . --repo medici-finance/assay --json

# Offline: touch no network; every PR-derived cell is unknown(offline).
statusgen reconcile --root . --offline --json
```

It is the **only verb that reads the network**, and its own network layer uses only
read-only REST endpoints (`GET /pulls`, `GET /issues`) — never GraphQL. The token
comes from `--token-file` or `GITHUB_TOKEN`. Every fetch is three-state: a failure is
`lookedAt: false` with the HTTP status as the reason, never an empty board that
reads like "nothing found". The verify-witness / approval fold that lifts a cell to
`verified`/`done` is the pure engine in `lifecycle.go`; online runs wire its inputs
from real reads (`reconcilefold.go`, shared with `regen`'s drift comparator so the
two derive identically), each by the rule the state's own writer already obeys —
the fold owns no rule of its own:

- **`verified`** — the brief's latest strict `**VERIFY: PASS**` run (the reader
  `statusgen verifyflip` uses), refused by an unrouted HELD row or a FAIL as `closeVerify`
  refuses it, audited by the `verifyrun --check` closure path, with the PASS lines
  committed by the roster's verifier (not the implementer), the brief version read
  from the brief as it stood at the run's sha, and the evidence-coverage verdict.
  A `**VERIFY: BLOCKED**` run is not a PASS.
- **`done`, gate:model** — the auto-flip decision (`decideModelFlip`): the PR that
  delivered the brief, the roster-bound reviewer App, its approval at that PR's
  merged head. Its PR reads go through the `gh` CLI under the caller's own `gh`
  credential, as `--auto-flip-model` does (including that owner's one GraphQL read
  of a PR body's last edit); with no `gh` access the decision is could-not-check.
- **`done`, gate:human** — the README Reviewed cell's `human:<name>` stamp, read by
  the anchored stamp reader the human-stamp guard uses; on-behalf-of relays, a bare
  `human:`, and a substring such as `superhuman:` never count.
- **`blocked`** — one paged open-issues read (PR entries dropped) mapped onto each
  brief's `issues:` list.

A read that could not be made never renders as a state: a failed or capped
open-issues read makes each brief with linked issues `unknown`, and a verified/done
decision that could not be made is `unknown` with the reason, whatever the PR
base (a `todo` or `in-progress` base included). The table prints that reason per
cell. Every such read is disclosed on stderr and in the JSON's `unread` list, and
`--apply` refuses (exit 3, nothing written) while any is present — one undecidable
brief holds the write for the whole board, by design: a scheduled writer then
writes nothing rather than a partial board. A passing witness with no merged PR on
record is `unknown` too — the fold cannot settle that contradiction; under
`--backfill` a branch/body-matched merged PR is that merge, and the cell is
re-derived over it by the same overlay a trailer merge gets. A branch/body match
whose own link trailer points elsewhere (it names a different brief, is
`Authors:` only, or is `Issue:` with no `Brief:`) is a mention, not this brief's
delivery: the backfill walk passes it, under the same predicate the trailer fold
uses, and takes the next older candidate. A trailerless match is never passed,
and a candidate whose file list cannot be read ends the walk `unknown`. The demotions
(a reverted merge, a red witness, a dismissed approval, a stale-version witness)
fall back to the highest state still witnessed. `--root` may point anywhere inside
the repo — reconcile walks up to the board root (the nearest `docs/streams`).

`--backfill --apply` writes a witnessed `todo`/`in-progress` → `implemented`
Status cell (a trailer or branch/body-matched merged PR on record, with or without
a verify witness over it) back into the stream README and lists the rows it wrote under
`applied`. `--backfill` WITHOUT `--apply` is the read-only form: it writes no stream
README — and nothing else either, unless `--report` is also given, which writes
`docs/streams/board-drift-<date>.md` in that run too (its table output then says so
instead of calling the run read-only). It lists, under `wouldApply`, the rows
`--apply` would write on the same tree — computed by the same function that
writes, so the two cannot disagree (per README path string: two stream names
differing only in letter case reach one file on a case-insensitive filesystem).
Each row carries `id`, `readme`, `from`, `to`, `witness`, and the whole table line before and
after the edit (`rowBefore`, `rowAfter`).
Both forms take one whole-run admission decision: when `--apply` on the same run
would refuse and write nothing (exit 3 — the raw pull list, the PR read, or any
fold read in `unread` could not be made), the read-only form lists no row,
reports the reason as `wouldRefuse`, and says could-not-check on stderr — it
never lists a row the writer would refuse. `wouldApply` is present only when the
run looked — no such refusal, and a `docs/streams` board was found — so `[]`
means "looked and found nothing". It is absent when the run could not look
(`--offline`, no `--repo`, an HTTP error or refused connection, a failed fold
read, a `--root` with no board), when `--backfill` was not given, and when
`--apply` was. Read it together with `lookedAt` and `wouldRefuse`, never alone:
an absent `wouldApply` is not zero rows.

`--apply` WITHOUT `--backfill` is trailer-only: it writes only rows witnessed by a
merged PR's trailer, never a branch or body match — the mode the scheduled
reconcile job runs. This mode requests PR admission and approval reads only for
the `todo`/`in-progress` rows it can move. All other rows remain in the output as
`unknown`, with an explicit "outside trailer-writer scope" reason and no witness
or merged-PR provenance. This deliberate scope exclusion is not a failed read
in `unread`; an actual failed requested read still holds the whole write. The
run's `reason` and text output disclose the scope. Read-only reconcile, every
`--backfill` run (including `--apply` and `--report`), and online regen drift
continue to classify every derived row. Use those modes for a full audit.
No persistent verdict cache or token-tier assumption is made: the writer's read
set grows with eligible rows, not the history of completed rows. The synthetic
687-candidate regression models 209 upstream requests for the writer and 1,589
for the full audit, including their shared pull/issue pages; it is a fixture
bound, not a universal API-budget guarantee or a live corpus measurement.

Either way, a row whose move would add a lint PROBLEM (a
risk-gated brief with no design record, say) is held: listed under `held` with the
PROBLEM it would cause, never written. The read-only form reports the same `held`
rows, decided the same way with nothing written. When the pulls cannot be read,
`--apply` exits 3 and writes nothing.

A move on a driven stream changes generated output too: the drive-snapshot
region of each `docs/roadmap/drives/<slug>.md` page whose drive names it. By
default such a move is held on its `drive-region-drift`, and `--apply` writes
stream READMEs only — what the scheduled reconcile job and `deskreconcile`
commit; each refuses a run that changed any other path. With the `--regenerate`
opt-in (alongside `--apply` or `--backfill`), the
hold judges the complete proposed output — the README edit plus each such region
re-rendered (`statusgen --drive-snapshot <slug>`) against the moved board — with
every lint rule, the drive-region drift check included. A clean move lists the
regions it re-renders under the row's `generated` (`path`, `drive`,
`regionBefore`, `regionAfter`, the text between the fences); `--apply` writes
them beside the README, keeping the begin marker's `@<sha> <date>` stamp as it
was, and the read-only form writes neither. A region that was already drifting
(a hand edit inside the fences) is never re-rendered by the writer. A caller
that passes `--regenerate` with `--apply` must be ready to commit the plan page
beside the README; neither in-repo landing caller passes it.

```bash
# Read-only: which board rows would --apply promote? No stream README is written
# (add --report and the drift report file is written too).
statusgen reconcile --backfill --root . --repo medici-finance/assay --token-file "$TOKEN_FILE" --json
```

### `brief` — resolve an item key to its file, frontmatter and board row

`statusgen brief <stream>/<NN>` is a positional sub-command (like `verifyrun`) that
turns an item KEY — the `<stream>/<NN>` form the dispatch and verify verbs emit —
into the three facts every consumer otherwise re-derives by hand: which file the key
names, what its frontmatter (`gate:` / `risk:` / `exec-tier:` …) says, and what the
stream README's board row reports for its status. It reuses the SAME parsers the
lint uses (`parseBriefFile` for the frontmatter, `parseBriefTable` for the row), so
the answer it prints and the answer `--lint` validates can never disagree.

```bash
# JSON (the default) — one object for one key, an array for several.
statusgen brief desk-tools/12 --root .
statusgen brief a/01 b/02 --root .          # JSON array, argument order

# key: value lines instead of JSON.
statusgen brief desk-tools/12 --root . --text
```

It is **read-only**: it never writes STATUS.md or any generated file, touches no
network; optional closure checks may read local Git history. Resolution is exact — exactly one brief file
must match the key: zero files, or more than one (the numeric-prefix collision a
hand-rolled glob cannot detect), is an error naming what it found, exit 2, and no
JSON body — so a consumer never reads a partial or wrong answer as success. A legacy
brief (no `schema:` frontmatter) resolves with `"schema": "legacy"` and empty
frontmatter fields; a brief with no README row resolves with `"row": null` — absence
is reported as itself, never invented as a status. The emitted `file` path is
RELATIVE to `--root`, so the output carries no machine path.

`statusgen brief --root . --check-verified <stream>/<NN>` additionally requires
`verified` or `done`, a dated Verified stamp, and a passing execution witness for
every applicable original Verify row. Risk-bearing rows must also carry a current
fail-first witness that reds at an acceptable base, using the same per-brief
validator as the flip lint gate. Missing Base cells, unproven or green base runs,
stale witnesses and invalid base provenance refuse the closure. Protected-table
supplemental rows use the immutable snapshot marker and receive no acceptance credit; see
[recording closure after re-derivation](../docs/protected-paths.md#recording-closure-after-re-derivation).
It returns exit 1 with no JSON when that closure check fails;
resolution/usage failures remain exit 2. This check does not grandfather missing
witnesses or fail-first requirements and does not replace `statusgen --lint`. Both
`brief --check-verified` and `verifyclosure` use `checkSelectedClosure`, including
non-empty Verify rows and human stamps for `gate:human` rows. The sidecar check
preserves its exit codes: 0 accepted, 1 refused, 2 could-not-check. Attribution
remains the separate `--check-attribution` opt-in and landing authorization stays
with the caller.

Adding `--check-attribution` (requires `--check-verified`) also requires an accepted
Evidence author under the same roster policy and Git blame judge as lint, without
lint's historical severity classification. A known rejected identity returns 1;
unavailable policy/history or a graft-hidden attribution returns 2. Both suppress
JSON. Default resolution and `--check-verified` alone retain their behavior.
`deskevidence` requests both flags and full lint before a new verified outcome; it refuses
on a lint PROBLEM naming the brief it closes or naming no brief, and prints a PROBLEM naming
another brief as a notice, which that brief must fix (#4823).
Its release must be paired with a statusgen release supporting this flag; an older
statusgen returns an unknown-flag error and publication fails closed.

### `milestone-report` — one milestone's progress, open work and history

`statusgen milestone-report --root <checkout> --tz <zone> --milestone <stream>:m-NN@V` writes one
`milestone-report/v1` document to standard output. It reads the same graph, readiness,
projection and history readers as the other verbs, writes nothing in the checkout, and is a
reading: it never accepts a milestone. What it could not read is listed in the document, and an
incomplete reading makes the longest sequence of work provisional. It covers one root, so a
prerequisite in another root is could-not-check. The shape is described in
[the stream-view contract](../docs/stream-view-contract.md); `deskboard milestones --html`
renders it as a page.

### `phantoms` — the sibling-merge-unreconciled dedicated exit code

A brief tracked on one repo's board can be delivered by a PR merged in a
**sibling** repo (the convention where code briefs land via sibling PRs): the
worker can write only there, so the home row never moves and Next-up keeps
offering work that has already landed. `--lint`'s board-honesty detector
(`boardhonesty.go`) surfaces this as its seventh phantom class,
`sibling-merge-unreconciled` — but `--lint` never changes exit code for ANY
board-honesty class (severity is NOTICE, deliberately, to avoid redding every
unrelated PR against an already-drifted backlog). `statusgen phantoms` is the
dedicated, narrow door for a CI row or a desk sweep that wants to go red on
this one class without arming that against the whole board:

```bash
statusgen phantoms --root . --class sibling-merge-unreconciled
```

Exit `0` clean, `1` at least one checked-failed row (a change naming a `todo`
or `in-progress` brief already merged in a sibling and nobody has recorded
what it covered), `2` any could-not-check and no checked-failed (a registered
sibling the operator's sibling-root map does not name, an absent, shallow, or
unreadable sibling checkout, or an unresolvable `deliverable_repo:` alias). A finding is a **prompt to read the merged change Task by Task, never
proof of delivery** — it never claims "implemented" or "delivered" and it
never writes a lifecycle cell itself; two of the six real-world merges this
class was built from turned out to be partial deliveries.

A brief names its sibling via `homed-in: <owner>/<repo>`, `deliverable_repo:
<alias>` (both resolved through `docs/streams/graph-repos.yaml`), or a
`../<basename>/` path prefix matching a registered sibling's checkout
basename — a brief declaring none of the three is simply out of scope for this
class, not a could-not-check. The board's own repo is never one of its
siblings: the registry's `self:` key names it, else the streams' `repo:`
frontmatter does, and any entry matching that name is dropped. As a backstop,
a sibling whose mapped path resolves to `--root` itself is skipped.

**The sibling read is opt-in on the default paths.** `--lint`, the STATUS.md
regen, `--next-up` and `--roadmap` read no other checkout unless the operator
passes `--sibling-merge` or sets `ASSAY_SIBLING_MERGE=1` (compared exactly to
`1`; `true` or `yes` leave it off). Without the opt-in, `--lint` prints at
most one `not-checked:` NOTICE when a `todo`/`in-progress` row names a
sibling, so a skipped read is never mistaken for a clean one, and no row is
held out of Next-up. `statusgen phantoms --class sibling-merge-unreconciled`
needs no opt-in: running that verb is the opt-in.

Do not pass `--sibling-merge`, set `ASSAY_SIBLING_MERGE=1`, or run `phantoms`
with a sibling map over a tree you do not trust: the tree chooses which
commits of the mapped repos are printed.

**Only siblings in the operator's map are ever read.** The map is
`--sibling-root <owner>/<repo>=<path>` (repeatable) plus the same
comma-separated `<owner>/<repo>=<path>` list in the `DESK_ROOTS` environment
variable the desk tools already use; the flag wins on a collision. The
tree's `graph-repos.yaml` can only narrow that set: a registered sibling the
operator's map does not name is a could-not-check, never read, and there is
no fallback path derived from the registry. A registry `repo:` value must be
a strict `<owner>/<name>` (ASCII letters, digits, `-`, `_`, `.`; no `.` or
`..` segment; no control characters) before it is used at all; an entry that
fails is skipped with a NOTICE naming its index, never its value. Every
NOTICE this class prints has control characters and line separators escaped,
so it stays on one line. A structured
`delivery:` claim in the brief's own frontmatter (`{in: "<alias>#<N>",
covers: full|partial}`) acknowledges a specific merged PR: `covers: partial`
releases the hold (the rest is real work), `covers: full` with the cell still
`todo`/`in-progress` keeps the hold with a quieter "claimed delivered, cell
not landed" NOTICE instead. A checked-failed `todo` row is additionally held
out of Next-up (`MergedElsewhere`, the same shape `homed-in`'s
`HomedElsewhere` already uses) and listed in STATUS.md's "Merged in a sibling
repo — check before dispatch" section; an `in-progress` row is surfaced but
never excluded — hiding what someone already holds is not the same as not
handing it out.

The sibling is read at its checked-out HEAD. A checkout parked on an
unmerged feature branch reports that branch's commits as matches too, so a
finding means "named in the history this checkout has", not "merged"; keep
mapped siblings on their default branch.

Matching walks the sibling's first-parent history (both the commit subject
and its full body, so an id named only in a trailer is still caught) for
either of two keys. The first is the brief id itself — `<stream>/<NN>` or
`<stream>-<NN>`, word-bounded — appearing anywhere in the commit message.
The second, `tracked-in: <alias>#<N>` frontmatter, exists for a PUBLIC
sibling PR that deliberately withholds the brief id from its own history (a
self-containment rule working as intended, not a bug to route around): such
a PR instead carries an `Issue: #<N>` trailer or a GitHub closing keyword
(`closes #<N>`, `fixes #<N>`, and their variants) naming the tracked issue.
**Without a `tracked-in:` entry naming that sibling, a PR shaped this way is
a checked-clean miss** — the detector reads the sibling's history, finds no
matching key, and reports nothing dispatchable-wise, even though the work
already landed. Declaring `tracked-in:` for the sibling alias is what turns
that miss into a checked-failed finding instead.

## Multi-root (a board that spans repos)

`--root` is **repeatable**. Give it more than once and statusgen emits **one
`STATUS.md` per root**, each filtered to that root's own streams:

```bash
cd statusgen

# One board per repo, each covering only its own streams.
go run . --root /path/to/repo-a --root /path/to/repo-b

# Lint both roots in one run — every check runs against every root.
go run . --root /path/to/repo-a --root /path/to/repo-b --lint

# Committed synthetic fixture, if you want to see it work without a second repo:
go run . --root .. --root testdata/stubroot
```

Rules, all of them load-bearing:

- **A stream lives in exactly one repo.** The same stream name under two roots
  is an authoring error and a **hard error** — never a silent merge. A silent
  merge would let one repo's rows overwrite another's, and a stream quietly
  vanishing from Next-up is invisible by construction. The message names the
  colliding stream **and both root paths**; only the colliding roots fail (see
  the transactionality rule below). `statusgen init` names its starter stream
  after the target repo's directory, so two freshly scaffolded repos do not
  collide before their owners have authored anything.
- **Everything derived is per-root.** Findings, intake alarms, awaiting ages,
  per-brief staleness, Next-up counts, register integrity, the word-budget
  check and the link/register-ref lint all read *that root's* registers,
  historian and doc tree. Nothing is computed from the first root and applied
  to the rest.
- **Single-root is unchanged.** A 1-arg (or no-arg) run takes the original code
  path and produces byte-identical output; the multi-root driver only wraps it.
- **Sub-commands refuse multi-root.** `--dora`, `--autonomy`, `--ladder`, `--trend`, `--cynefin`, `--code`,
  `--alarms`, `--bottleneck`, `--roadmap`, `--launch`, `--gate-scores`,
  `--verify-issues`, `--decision-issues`, `--owed-issues`, `--scan-issues`, `--close-verify`,
  `--auto-flip-model`,
  `--consumers`, `--register-links` and `init` are one-repo tools; with several `--root`s they
  exit 2 rather than quietly using the first. Run them once per root.
- **One verdict line.** A multi-root `--lint`/`--check` still ends with exactly
  one `LINT:`/`CHECK:` line, summing every root; each root's block on stderr is
  introduced by a `statusgen: === root <path> ===` banner.
- **Coverage is stated, not inferred.** The run ends with
  `statusgen: N/M root(s) completed without error` on stderr. The per-root
  banners are printed *before* each root is attempted, so on their own they
  enumerate configured roots, not successful ones — this line is how a
  partially-failed run is legible at a glance. It counts roots that exited 0, and
  does not distinguish "could not load" from "read fine, found problems".
- **Multi-root writes are not transactional, and failure is per-root.**
  Ownership problems (a duplicate stream name or a duplicate `repo:` across
  roots) are caught in a pre-pass, which **quarantines only the colliding
  roots**: their boards are deliberately left untouched, every uninvolved root
  is boarded normally, and the run still exits non-zero. Each quarantined root
  gets its own stderr line saying its `STATUS.md` was **not** regenerated and is
  now stale — an untouched board looks exactly as current as a fresh one, so the
  staleness has to be stated rather than inferred. Any other failure is per-root
  too: with a good first root and a failing second, the first root's `STATUS.md`
  has already been rewritten when the run exits non-zero. That is intended —
  root A's board is correct for root A — but it means a failed multi-root run
  can leave updated boards behind. Re-run after fixing; do not assume a non-zero
  exit means nothing was written.
- **A root that resolves to zero streams is a hard PROBLEM, not a silent
  pass.** A `docs/streams` that exists and reads cleanly but has
  no stream subdirectories (or only `findings`/`intake` registers) looks
  identical to a typo'd, renamed, or mid-restructure path — exactly the
  "invisible by construction" failure mode above — so it fails closed the
  same way a missing or unreadable `docs/streams` already does. Pass
  `--allow-empty-root` for a root that has genuinely adopted the methodology
  but not authored a stream yet; that downgrades the diagnostic to a NOTICE
  so the state stays visible instead of reading as clean.

`--version` is recognised only as the **sole** argument. `statusgen --version`
prints the tag; `statusgen --root . --version` is a usage error (exit 2) — a
version query combined with real work has no defined meaning, and the pin-check
contract only ever invokes it alone.

### `repo:` stream frontmatter

A stream README may declare the repo it belongs to:

```yaml
---
stream: my-stream
status: active
priority: P1
repo: medici-finance/assay
---
```

Optional — a single-repo house never needs it. When present it is **live**, not
decoration:

- validated for form (`<owner>/<name>`);
- every stream under one root must agree (one root is one repo);
- two roots may not declare the same repo;
- it is rendered as a banner under the `# Project Status` heading, and carried
  as a `repo` field on every `--gate-scores` JSON row so a cross-repo aggregator
  attributes a brief from the data rather than from whichever root it invoked.

A malformed or conflicting declaration is a hard `--lint` PROBLEM.

### The `testdata/stubroot/` fixture

`statusgen/testdata/stubroot/` is a committed, **populated, synthetic** second
root — one stream (`multiroot-fixture`), three briefs across three lifecycle
states, plus its own findings and intake registers. It is synthetic on purpose:
duplicate stream names across roots are exactly what multi-root rejects, so a
fixture copied from a live stream would demand the thing the tool forbids. Its
generated boards are gitignored, not committed.

### Declared fixture corpora (`.statusgen-fixtures`)

An **eval or fixture corpus** is a directory of committed run-outputs — captured
`.md` transcripts kept verbatim as measurement data. Such content legitimately
carries forward-references a hand-authored brief never would: deliverable paths
the captured run *will* create, links to siblings that do not exist, and literal
`human:<name>` strings demonstrating sign-off notation. Scanned as if it were a
live brief it reds `--lint` (dead links, non-existent backticked paths) and
`--corroborate` (a stamp that maps to no login) on content that is correct
exactly as captured — and the only alternatives are hand-editing the fixtures,
which stops them being honest measurement data, or moving them out of `docs/`,
which silences the link check but not the whole-diff stamp scan.

A corpus therefore **declares itself**, by dropping an (ordinarily empty) marker
file at its root:

```
docs/streams/<stream>/<corpus>/.statusgen-fixtures
```

The marker is a **file, not frontmatter**. Frontmatter is per-file: it would have
to be added to every captured output — editing the very artifacts the mechanism
exists to keep verbatim — and it would be re-litigated on every new capture. The
marker is one artifact per corpus, at the directory boundary the exemption
actually has, and it is the same signal both surfaces read.

**What it does.** Every file at or under the marker's directory is skipped by
exactly two scans:

- the `--lint` link check — dead markdown links, the strict backticked-path
  convention, identifier dereference and register-ref checks, all of which key
  off the same `docs/**` file set; and
- `--corroborate`'s `human:<name>` stamp scan.

**What it does not do.** Nothing else changes. The leak sweep, the register
lints, brief and stream numbering-collision detection, and the board generator
itself all keep reading those files. The marker narrows two source-quality
checks; it does not remove a subtree from the repo's controls.

**Three properties keep it an exemption rather than a bypass:**

1. **Declared, never inferred.** Only the marker's presence on disk triggers it.
   No path-name convention (`testdata`, `fixtures`, `examples`) and no heuristic
   does. Absent the marker, a subtree is scanned exactly as before.
2. **Bounded.** The marker is honoured **only strictly under
   `docs/streams/<corpus>/`**. A marker at the repo root, over `docs/`, or over
   `docs/streams/` itself would switch both scans off for every stream at once —
   a bypass, not an exemption. Such a marker is **inert** (the resolver ignores
   it, so `--corroborate` is unaffected even though no lint ran) *and* refused
   out loud: `--lint` reports it as a PROBLEM naming the marker and where it
   belongs. Ambiguity fails closed in both directions.
3. **Visible.** Every honoured corpus is announced on **every** run, by `--lint`
   and by `--corroborate` alike:

   ```
   NOTICE: fixture corpus exempted: docs/streams/<stream>/<corpus> (92 files) — declared by .statusgen-fixtures. …
   ```

   A silent skip is how evidence goes missing; the count is what makes the line
   reviewable. A tree that declares no corpus prints nothing, so the mechanism is
   invisible until it is used.

One pre-existing exclusion predates the marker and is kept: the tutorial-skeleton
prefix in `corroborate.go`, which teaches the `human:<name>` notation itself with
fictional personas. It is a named constant, reviewed on its own terms, and it
needs no marker.

### Preview prospective sign-offs (`preview-stamps`)

`statusgen preview-stamps` shows the human sign-off claims in the diff from the
local merge base to the committed branch head. Commit the edits you intend to
push before running it. The preview prints both revisions and reads decisions
and fixture declarations from the committed tree. The default base ref is
`refs/remotes/origin/main`. Set `--base-ref refs/remotes/origin/<branch>` to
match the intended PR target. The preview prints the destination file and line of
each added stamp, and identifies the decision field for an edited decision record.
Exit 0 means zero stamp claims need online corroboration, 1 lists prospective
claims, and 2 means the preview could not read the requested revisions or diff,
or the invocation was invalid. If the preview cannot establish a fixture or
decision-record exemption, it retains the candidate for online corroboration.
The online check also examines the PR's human evidence, register transitions,
citations and decision gates.

### Quoted notation is not a claim (`--corroborate`)

`--corroborate` reads the pull request's added lines as claims that a human
acted. Some added lines only quote the notation, and it does not read them as
claims (`corroboratescope.go`):

- **The removed side of an embedded patch.** In a committed `.patch` or `.diff`
  file, a line the patch deletes arrives as `+-…`. Neither the stamp scan nor
  the citation scan reads a `-` line inside one of the patch's hunks. The
  patch's added side, its context lines, and any text outside a hunk (such as a
  `git format-patch` commit-message preamble) are still read.
- **Stamp-shaped text on a surface no stamp reader parses.** This applies to the
  stamp scan only. It skips **test** source files: a file whose extension is on
  a closed list (`.go .sh .bash .zsh .ps1 .py .js .mjs .cjs .ts .rb .rs`) and
  whose name follows a test-file convention (`x_test.go`, `x.test.sh`,
  `x_test.py`, ...). It also skips YAML lines whose first non-blank character is
  `#`: outside a block scalar that is a YAML comment, and inside one it is value
  text, but statusgen never parses YAML for stamps. statusgen reads stamps only
  from record files: Markdown boards, briefs, decision records and registers,
  and JSONL ledgers. So a `human:<name>` in a test's fixture data is never a
  sign-off. A non-test program or script is scanned as before, because it may be
  the thing that writes a stamp into a record. The citation scan still reads all
  of these files, because a ruling claim in a code comment is prose that a
  reader may trust.

Every rule is decided by the file's own name and format, never by a directory
name, and each one fails closed. Any other extension, every non-test program or
script, every YAML value line, and every Markdown line, bullets starting with
`-` included, are scanned as before. Each
skip is **visible**: the run ends with a
`# quoted notation — NOT read as a claim` section that lists every stamp or
citation a skipped line would have produced (`human:<name> in <file>
NOT-A-CLAIM — <reason>`). All three `--corroborate` lanes read the diff through
one walker (`walkAddedDiffLines`). `TestCorroborateDiffWalkersShareOneWalker`
fails if another function in the package walks the diff with its own loop.

## Standalone layout

The module lives **at `statusgen/`**, not at this repo's root. There is
(deliberately) no root `go.mod` or `go.work` in this extraction — that's a
decision for whoever assembles the rest of the assay repo (brief-v1
template, register-convention docs, etc.) around this package. Until then,
the standard way to build/test/vet this package standalone is to `cd` into
it first:

```bash
cd statusgen
go test ./...
go vet ./...
gofmt -l .   # expect no output
```

Running `go test ./statusgen/...` from a parent directory that has no
enclosing module will fail with "directory prefix statusgen does not contain
main module" — that's expected for a standalone nested module; `cd statusgen`
first (as the example CI workflow does).

## Cutting a release

Releases are built by `.github/workflows/release-statusgen.yml`, which has **two
entry paths**. `release-desk.yml` and `release-example.yml` have the same
two, with the same `version` and `dry_run` inputs.

### `workflow_dispatch` — name a version in the Actions UI

Run the workflow from `main` with `version: v0.6.0` (the `statusgen/` prefix is
added for you). The tag is cut **inside the same run** that builds and
publishes, under GitHub's own auth: no local git credentials are involved, and
the run records who dispatched it.

**Set `dry_run` first.** It resolves the version, proves the tag is still free,
and runs the guard — then stops. Nothing is built, nothing is tagged, nothing is
published. Run it before committing to a version, because a tag that has
produced a release is **not recoverable**: `deskrelease` has no delete, force,
or move verb and never re-points an existing tag, and the rule is to fix
**forward** with the next patch version (`deskrelease --help`). A wrong cut
costs that version number permanently.

On a real dispatch the tag is pushed at the **last possible moment** — after the
guard has passed and the artifacts are built and checksummed — so a guard
refusal or a build failure leaves no tag anywhere and burns no version.

Why the tag is cut inside this workflow rather than by a separate "cut a tag"
one: a tag pushed by a workflow using the default `GITHUB_TOKEN` does **not**
trigger other workflows (GitHub's recursion guard). The separate-workflow design
therefore fails *silently* — the tag appears, nothing builds, nothing errors.

### Tag push — the original path, unchanged

**Tag main's head, from a checkout you have just fetched:**

```bash
git fetch origin
git tag statusgen/v0.6.0 origin/main
git push origin statusgen/v0.6.0
```

This remains the path for a release that needs an annotated tag of your own
composition — a `Release-Override:` waiver (below) can only be written this way.
The dispatch path composes its own annotation
(`statusgen <version> (dispatched by <actor>)`), so a dispatched tag can carry no
trailers.

### The guard, and what a refusal leaves behind

Before anything is built, the `guard` job runs
`tools/releaseguard`, which refuses a tag that is not a
sane release point — not on `main`, behind `main`, sorting below an existing
release, or shipping a `statusgen/` tree identical to the previous release's.
A refusal produces **no artifacts and no release**.

On the dispatch path there is nothing to clean up: the tag was never pushed.
Correct the version and dispatch again.

On the tag-push path the tag exists but published nothing, so it is free to
move:

```bash
git push origin :refs/tags/statusgen/v0.6.0   # drop it
git fetch origin && git tag statusgen/v0.6.0 origin/main && git push origin statusgen/v0.6.0
```

That is the *only* case in which a tag may be dropped and re-cut at the same
number. Once a tag has published a release, gap 1 below applies and the number
is spent.

**Dispatched tags are annotated.** The dispatch path creates the tag with
`git tag -a`, so `statusgen/v0.8.0` and later report `object.type == "tag"`
where `statusgen/v0.7.0` and earlier — pushed as lightweight refs — report
`commit`. One consequence worth knowing before you reach for a re-cut: a tag
created with `git tag -a` is an annotated object, and a re-cut guard reads the
ref and treats anything that is not a commit object as **unverifiable**. So a
re-cut aimed at an already-annotated tag fails loudly rather than nooping
quietly — nothing is written, and the tag does not move.

A deliberate release off an older line (a patch for a pinned consumer, cut from
a commit that is on `main` but no longer its head) waives the checks it trips —
explicitly, in an **annotated** tag, one trailer per check:

```bash
git tag -a statusgen/v0.4.1 <sha-on-main> -m "0.4.x patch
Release-Override: behind-main patch for consumers pinned to the 0.4 line
Release-Override: version-order 0.5.0 is already out on the main line"
```

Overrides are read only from an annotated tag object (`git tag -a`), never from
a commit message, and every waiver is echoed into the job log, the job summary,
and this repo's release history as a warning. `on-main` cannot be waived.

The **durable** record of a waiver is the tag object itself, not the job log —
Actions logs age out with the run, the tag does not:

```bash
git cat-file tag statusgen/v0.4.1     # the reason, as the releaser wrote it
```

If the releases API is unreachable when the guard runs, the job ERRORs and
nothing is published. That is deliberate — the guard fails closed rather than
publishing on a view it could not verify — and the recovery is to re-run the
workflow once the API is back. The release job is
idempotent (it creates the release if absent, otherwise re-uploads with
`--clobber`), so a re-run after any `ERROR` is safe and needs no cleanup.

### What the guard does not cover

It is **accident prevention, not an authorization boundary**. Four of the five
checks are satisfiable or waivable by the person cutting the tag, alone:

- `behind-main`, `version-order` and `tree-unchanged` are waivable outright, by
  a trailer that person writes. The 8-character minimum reason is a speed bump,
  not an approval — nobody else is asked.
- `version-order` and `tree-unchanged` are movable **even without a waiver**:
  both are measured against the tags on the remote, and anyone who can push a
  tag can delete one. Deleting the tag that sets the bar lowers the bar.
- `on-main` is the only check a releaser cannot satisfy unilaterally — it needs
  the commit merged to `main` through a PR. It is also unwaivable. That is the
  one real constraint here.

Three specific gaps worth knowing:

1. **Burned version numbers are re-cuttable.** `version-order` compares against
   what exists on the remote *right now* — remote tags unioned with published
   releases. A version whose tag **and** release have both been deleted leaves
   no trace in either, so the guard cannot see it and will pass a re-cut of the
   same number at a different commit. This is the same property that makes the
   legitimate `v0.2.1` re-cut work, and it is load-bearing; the cost is that
   burning the *highest* tag (the usual case — you burn the release you just
   cut) and re-using its number is not detected. Detecting it needs a durable
   burn record, which this tool does not have. **Re-cut with a fresh number,
   the way `v0.2.1` did — never re-use a burned one.**
2. **On the tag-push path, a tag cut at a commit that predates the guard skips
   it entirely.** For `on: push: tags`, GitHub resolves the workflow file from
   the *pushed ref's own tree*. Tagging a commit from before this guard merged
   runs that commit's version of `release-statusgen.yml`, which has no `guard`
   job, and publishes. This is inherent to Actions and cannot be fixed in-repo —
   only a tag protection rule or an org-level required check closes it. It bites
   exactly the population the guard targets, since a stale checkout is the
   likeliest thing to be sitting on a pre-guard commit.

   **The `workflow_dispatch` path does not have this gap.** A dispatched run
   resolves the workflow file from the branch it was started from (`main`), and
   the tag does not exist when the guard runs — it is materialised locally for
   the guard to judge and pushed only after it passes. So the guard that runs is
   always `main`'s current one, whatever commit is being released. Preferring
   dispatch is the practical mitigation for this gap.
3. **Consumer-side pinning is out of scope.** A release cut correctly from
   main's head, that simply does not yet contain a fix someone is waiting on,
   is a *sane release point* and the guard passes it — correctly. Whether a
   consumer should pin it is a question about the consumer's `.assay-versions`,
   and no release-time check can see it.

## CI

`.github/workflows/statusgen.yml` (repo root) is an example workflow for
adopters — and also serves as this repo's own CI. It runs `--lint` on every
pull request, and on push to `main` regenerates and commits `STATUS.md`
(guarded by a `[skip-status-regen]` commit-message check to avoid a
self-triggering loop). Adopters wiring this into their own repo should copy
the workflow and adjust the `docs/streams/**` path filters if their stream
docs live elsewhere.

### Prospective delivery lifecycle check

`statusgen lifecycle-preflight --root <PR-merge-checkout> --repo owner/name --pr N --expected-head <40-character-PR-head-SHA> [--base-rev <commit>] --json`

This read-only GitHub check tests the lifecycle transition an implementation PR
would establish before it merges. It reads the authoritative PR body and complete
changed-file list, then evaluates only its `Brief:` delivery edges using the same
authoring/Evidence classifier, structured `delivery:` partial declarations and
in-memory lint hold as reconciliation. `Authors:` and `Issue:` carriers create no
implementation edge. Partial deliveries keep `to` equal to `from`: the check proposes no implementation
transition for them. Every declared brief, including a partial delivery, requires a
readable complete file list. An unresolved partial claim,
unreadable input, missing brief/board row, or changed head cannot pass.

A full delivery is evaluated prospectively at `implemented`, even if the board
still says `todo`. The human decision gate uses its existing two-layer evaluator
with its base layer and the alias registry (`docs/streams/graph-repos.yaml`) read
as committed at the judged base, never from the tree under judgment, so a delivery
cannot downgrade its own brief's gate or widen which markers rule on it. The
judged base is `--base-rev` when given; otherwise `--root` must be the PR merge
checkout (`HEAD^2` equal to `--expected-head`) and the base is `HEAD^1`. Any other
root is could-not-check. Any `Cross-repo-brief:` carrier, alone or beside a
`Brief:`, is could-not-check (the maintainer lane in docs/lifecycle-preflight.md), as is a delivering brief that cites a `design:` record while its
`authored:` date does not parse;
a referenced risk-gated design record uses the existing register validator, and a
present ruling URL uses the existing network ruling resolver. Optional ruling URLs
remain optional under the existing PR-anchor policy. The tool neither approves a
design nor advances verification or writes a generated board. Its human-authority
reads confirm provenance, with the same limitations as `--decision-gate` and
`--corroborate`; review still judges whether a recorded design reflects the ruling.

JSON schema `lifecycle-preflight-v1` returns `repo`, `pr`, `headSha`, `lookedAt`,
`passed`, `briefs` (each with `id`, `classification`, `from`, `to`, and any
`problems`), and an optional `reason`. Classifications are `delivery`, `partial`,
and `authoring-or-evidence`. Exit codes: **0** admitted or genuinely exempt,
**1** lifecycle refusal, **2** invalid arguments, **3** could-not-check. Consumers
must require exit 0 and the expected repository, PR and immutable head, never infer
success from an empty list. Authentication is read-only through `GITHUB_TOKEN` or
`--token-file`; roster human-login configuration follows existing network modes.

CI must run a trusted checker against a materialized tree for that PR head (or its
merge with the intended base), and keep the head-bound check result required for
merge. Do not execute PR-authored checker code with forge credentials. `deskflip`
consumes the current-head `lifecycle-preflight` check result rather than copying
lifecycle policy into desk tooling.

### CI rate-limit recovery

In GitHub Actions (`GITHUB_ACTIONS=true`), statusgen's read-only REST client
and the four PR corroboration CLI reads retry a rate-limited read once with the
same credential. REST waits require `Retry-After` or an exhausted
`X-RateLimit-Remaining` with a valid reset. CLI reads preserve the provider's
error and, only for a rate-limit error, consult `/rate_limit` for the relevant
REST or GraphQL reset. Ordinary permission/authentication errors never retry.

HTTP and CLI reads share a 65-minute wait budget for the whole process: one
hourly quota window plus a small reset margin. A repeated denial, missing or
unusable reset, cancellation or exhausted wait budget still fails closed.
Outside GitHub Actions these reads keep their immediate failure behavior. No
stored-login fallback, additional token, permission, stale response cache or
clean result is introduced. CLI diagnostics redact explicit credential values.
This recovery does not reduce the request count of full-history reconciliation;
its cadence and query cost remain separate operational concerns.
