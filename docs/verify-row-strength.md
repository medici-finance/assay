# Verify-row strength — the thirteen rules

A Verify row is evidence only if it can fail. Each rule below names one way a row passes whatever
the tree holds, the stable tag `statusgen --lint` reports it under, and the incident that earned the
rule. Rules are cited by **tag** in code and tests. The R-number is this page's ordering only.

**Severity.**

- **R1–R10** are *unfailable* rows. On a brief that **this branch closes** (the stream README says
  `verified`/`done`, and it did not at the merge-base of HEAD and `origin/main`), a finding is a
  lint **PROBLEM**: an unfailable row cannot be the basis of a new closure. On every other brief
  they stay a **NOTICE**. That includes the closures already on main, whose Verify tables are never
  rewritten to green a gate. When `origin/main` cannot be resolved, the lint cannot tell a new
  closure from an old one, so it holds nothing and says it is running degraded.
- **R11–R13** are *strength* heuristics. They flag weak rows rather than provably unfailable ones,
  so they are a **NOTICE** on every brief.

Separately from the shape rules, a **risk-bearing** row must be shown to fail. A row is
risk-bearing when the brief has any `risk:` answer `yes`, or the row is tagged risk-bearing, live,
mutating or end-to-end. See "Fail-first" at the end.

## R1 — `\|` inside `grep -E` (`ere-literal-pipe`)

In an extended regex `|` is alternation. Escaping it as `\|` makes it a literal pipe, so the
pattern matches almost nothing. A row gated on a count or a non-match then passes blind.
**Fix:** write `grep -E 'a|b'`. *Earned by #509.*

## R2 — `grep -c` gated on zero (`grep-zero-count`)

A row whose pass bar a zero count satisfies, such as `grep -c X file` with Expect `0` or `≥0`,
measures nothing: the file being absent or the pattern being misspelled pass the same way. When
zero IS the claim, assert it on a file the row first proves exists. `grep -c … || true` is the
sanctioned way to keep a zero count from exiting 1, and R11 exempts it. *Earned by #509.*

## R3 — a pipeline whose exit status is sunk (`pipeline-exit-sunk`)

`cmd | tail -1`, `cmd | tee log`: the shell reports the LAST stage's status. The command under test
can fail and the row still exits 0. **Fix:** assert on the output, or `set -o pipefail` where the
shell has it. *Earned by #509.*

## R4 — `\|` inside a `go test -run` / `-bench` selector (`rE2-literal-pipe`)

Go's selectors are RE2, where `\|` is a literal pipe. `-run 'TestA\|TestB'` matches no test, and
`go test` exits 0 with "no tests to run". **Fix:** `-run 'TestA|TestB'` plus a `--- PASS` assertion.
*Earned by #374.*

## R5 — an unsubstituted placeholder (`unsubstituted-metavar`)

A `<metavar>` left in the Command cell, such as `<path>` or `<sha>`, means the row cannot be run
as written. Whatever a runner substitutes is the runner's row, not the brief's. *Earned by #509.*

## R6 — `go run` under a specific non-zero exit (`gorun-exit`)

`go run` does not propagate the program's status. It prints `exit status N` and exits 1 itself, so a
row expecting exit 3 cannot tell 3 from any other failure. **Fix:** build the binary, then run it,
or assert on the printed `exit status N`. *Earned by #493.*

## R7 — a pipe in a basic-regex `grep` pattern (`bre-alternation`)

Without `-E`/`-P`, a portable `grep` compiles a basic regex, where `|` is an ordinary character. The
pattern looks for one long literal, and in a brief that quotes its own command the row counts its
own line. **Fix:** `grep -E 'a|b'`. *Earned by #262.*

## R8 — a raw `|` in the Command cell (`shredded-cell`)

The table splitter reads an unescaped `|` as a cell boundary. The command is truncated and every
later column shifts, so the row runs something other than what it shows. **Fix:** escape it as `\|`
inside the code span. *Earned by #374.*

## R9 — a diff base pinned to a moving ref (`moving-ref`)

`git diff main…` or `origin/main..HEAD` resolves differently tomorrow. The row's result drifts with
the branch, not with the change. **Fix:** compute the base once (`$(git merge-base HEAD origin/main)`)
or pin a SHA. *Earned by #639.*

## R10 — a GNU-only construct (`gnu-only`)

A construct the BSD/macOS userland reads differently. For example, process substitution `<(…)`
reaches BSD `grep` as an empty file, so a row returns 0 matches with the content plainly present.
**Fix:** a pipe, or an explicit OS marker on the row. *Earned by #650.*

## R11 — a trivially-green command (`trivially-green`)

The command exits 0 whatever the tree holds:

- `true`, `:`, `exit 0`, or a lone `echo` or `printf`;
- a trailing `|| true` or `|| echo …`, unless the row is R2's sanctioned `grep -c … || true`;
- `git log --grep <text>` with no count, which exits 0 whether or not anything matched;
- an existence test (`test -e`, `-f`, `-d`, `-s`, or `[ … ]`) on a path the brief's own `files:`
  declares, which the change itself creates.

An existence test followed by a content check (`test -e f && grep -c X f`) is not trivially green.
*Earned by the verify-row strength audit behind this page: rows of exactly these shapes stood in
closed Verify tables as the evidence for the closure.*

## R12 — `exit 0` with no output assertion (`no-output-assertion`)

The Expect cell is exactly `exit 0`, and the command produces output that nobody reads. The status
of `go test`, `make`, or a linter says little on its own (R4's "no tests to run" exits 0 too).
Quiet assertions are exempt: `test`, `[`, `grep -q`, `cmp -s`, `git diff --quiet`, and a pipeline
ending in one. **Sanctioned Expect forms:** `exit N; output contains "<literal>"`,
`exit N; <N> lines`, or a hash of the output. *Earned by the same audit as R11.*

## R13 — the table touches no declared path (`table-touches-no-files`)

None of the table's commands reference any path the brief's `## Context` `files:` declares. The
reference can be exact, an ancestor or descendant directory, a glob, or a Go package pattern. A
table that never reads what the change touched may prove nothing about the change. When `files:`
is present but yields no path, the result is **COULD-NOT-CHECK**, never a finding. An absent
`files:` is silent. *Earned by the same audit as R11.*

## Fail-first

`statusgen verifyrun --brief <path> --fail-first` runs each risk-bearing row twice. The first run
is on the base, checked out into a temporary worktree, with the same sandbox and `--ci` mode as the
head run. The second is the ordinary run at head. On an admitted run the base rows also get the
head rows' roster copy in their fresh `HOME` (see "What an admitted row can reach"), so a base row
that reads the roster (a desk tool, a `statusgen --lint`) is graded on the base code. Before the
host lane carried the copy, such a row went red at base only because it found no roster, and that
environmental red counted as an observed base red. The default base is the merge-base of HEAD and
`origin/main`. Without `--delivering-commit`, `--base <rev>` may name that merge-base and nothing
else: a branch commit, an older ancestor and an unknown object are all refused. A base that is
HEAD itself is refused on every arm, so after a merge, when the merge-base IS HEAD, the default
base and `--base HEAD` are both refused and the runner asks for `--delivering-commit`. When the
merge-base cannot be resolved (no `origin/main` in the clone), every arm is refused, `--base` and
`--delivering-commit` included, because the base cannot be checked against it; fetch
`origin/main` first.
A cross-repository run, admitted on a version 2 receipt, is the one exception. Its rows run in
the deliverable repository and its brief lives in the tracking repository, so no deliverable
commit holds the brief. For that run the brief-held check cannot apply, so a tighter rule
replaces it: the base must be the deliverable merge-base of HEAD and origin/main exactly. An
ancestor of it is refused, because it may predate the change; a later commit is refused, because
it carries part of the change. When that merge-base cannot be resolved the run is refused, with or
without `--base`. When that merge-base is HEAD itself (a post-merge deliverable clone, or the
container lane, whose imported history anchors origin/main to the admitted source), the run is
refused too, with or without `--base`: the base rows would run on the changed tree, where a green
says nothing and a red (for example from an ignored file only the home holds) would be false
credit. `--delivering-commit` is refused on a cross-repository run, because that arm binds the
base to the deliverable merge-base and not to a delivering commit. Every one of these refusals is
exit 2 and comes before any row runs. A discriminating cross-repository run needs a deliverable
clone whose HEAD is the delivering change and whose origin/main does not yet hold it. The
exception follows from the receipt and never from where the brief file sits: an unadmitted run
with a brief outside the root takes the same-repository check. There the brief path does not
resolve under the root, so only the merge-base itself is accepted; when the base is HEAD itself
it is refused too (exit 2, before any row runs, with or without `--base`, for the same reason as
above); and any `--base` is refused when the merge-base cannot be resolved.
The witness table gains a `Base` column, appended to the right of `Runner` (readers of Date and
Runner skip it):

    base=<sha> red rc=1 · head=<sha>
    base=<sha> red rc=1 · head=<sha> · delivering=<sha>

The base states are:

- **`red`**: the row failed at base. This is what a row that discriminates looks like.
- **`green`**: the row passed at base. If it also passes at head, it is **non-discriminating**:
  it passes with or without the change.
- **`absent`**: the row could not run at base, but it cannot pass there either: its command needs
  the `--- PASS: <name>` line of a Go test that no `.go` file at base names and some `.go` file at
  HEAD does. The gate treats it as red, and the base-binding checks below still apply. The runner
  records it only for a row that would otherwise be `unproven`, that runs under bash (no `cmd` or
  `pwsh` Shell), and only when the command has this shape.

  First, the command must lex in a small grammar whose meaning in bash is fixed, so the proof reads
  the same words bash passes. Outside quotes a word holds only letters, digits and `_ . / : = , + -`.
  `'…'` strings are literal. `"…"` strings may hold no `$`, backquote, backslash or `!`, except a
  whole `"$NAME"` or `"${NAME}"` word. The only other forms are the word `NAME=$(mktemp)`, the
  redirects `>` (or `1>`) followed by a target word and `2>&1`, the operator `&&`, and `(` / `)`
  around whole commands (never `((`). Any other byte outside quotes refuses the row: a backslash,
  `#`, `{`, `}`, `$` (so no `$'…'`), `~`, a glob, `!`, `|`, `;`, `<`, `&` on its own, a newline.
  Then every simple command must be one of these:
  - a `NAME=$(mktemp)` assignment;
  - a `cd` whose operand is a relative path of letters, digits, `_`, `.`, `/` and `-`, with no
    `..` component;
  - `trap 'rm -f "$NAME"' 0` (or `EXIT`);
  - a `go test` whose single `>` writes that file. Its package operands are `.` or start with
    `./`; Go reads any other operand (`strings`, `all`, `example.com/x`, a bare `sub`) as an
    import path whose tests are not in the tree. Its flags come from an allow-list: `-v`, `-short`,
    `-failfast`, `-json`, `-race`, `-run`, `-skip`, `-count`, `-timeout`, `-tags`, `-p`,
    `-parallel`, `-cpu` and `-shuffle`. Every other flag, such as `-exec`, `-toolexec`, `-C`,
    `-ldflags`, `-gcflags`, `-args` or one Go adds later, refuses the row. The only environment
    it may set is `GOWORK=off`, `CGO_ENABLED=0|1` and `GOTOOLCHAIN=local|auto|go1.N[.M]`;
  - a grep. One grep has no options but `-F`, `-q`, `-s`, `-e` and `--`, the single pattern
    `--- PASS: <name>` (an optional trailing space) and that file as its only operand.

  Every `"$NAME"` must name a mktemp variable assigned earlier in the same or an enclosing
  subshell. A row with any other command, operator, redirect, flag, environment value or
  reference, or with any syntax outside the grammar above, stays `unproven`. The proof trusts the
  base tree and the runner's own environment: it scans only `.go` files, so a symlink in the tree
  that leads out of it, or a `testdata`, assembly, cgo or embedded file that prints the line, is
  not modelled, and neither is a runner variable such as `GOFLAGS`, `BASH_ENV` or `CDPATH`. The
  cell carries no `rc=`: no exit code proved it.
- **`unproven`**: the row could not run at base.
- **`not-selected`**: the row is not risk-bearing, or `--ci` skips it, and it was not run at base.

For a same-repository run, **after the change has merged**, the merge-base of HEAD and `origin/main` is HEAD itself or a
commit that already contains the change, so every row is green. The verifier passes
`--delivering-commit <the commit that delivered the change>`: the merge commit, or the squash
commit, on main. It must be HEAD or an ancestor of HEAD, it must be the merge-base or an ancestor
of it (on main's history, not only HEAD's: a commit merged into an Evidence branch with `-s ours`
is refused), and it must have a parent, so the root commit cannot be named. Its first parent is
the base, and the Base cell records it as `· delivering=<sha>`. A `--base` given beside
it must name that same parent. Read the delivering commit from the forge, not from memory. The
brief file must be held at its current path by the base or by the delivering commit, so a brief
the delivering change itself added stays closable, while a delivering commit from before the brief
existed (neither it nor its parent holds the brief, so every row reds because the files are
missing) is refused. When only the delivering commit holds the brief, the base is the tree from
before the brief existed, which can be the root commit; see "What the base check does not prove". Only the latest witness of a row counts, and it
must carry the row's current command; a later plain run or an edited command drops the record.
One parser (`briefVerifyRows`) enumerates the rows for the gate, the risk selection and the
runner, and Verify-shaped text it cannot place on a closure is a PROBLEM (see "Verify text the
runner cannot place" below). A live, mutating or
end-to-end row runs a second time at base, so check it is safe to run twice.

For a same-repository run, the lint gate on a closure **this branch makes** treats each risk-bearing row as follows. A row is
a **PROBLEM** when it has no fail-first witness, its witness is `unproven`, its witness is
non-discriminating, its witness is for an earlier command or has been superseded by a later plain
run, or its witness names a base that is not bound to the change. With no delivering commit
recorded, the base must be the merge-base itself and must not be the head the row ran on. With
one recorded, the delivering commit must be HEAD or an ancestor of HEAD and the merge-base or an
ancestor of it, the base must be exactly its first parent, and the base or the delivering commit must hold the brief file at
its current path. These cases cover a red run on some other tree, on the branch itself, on an
older tree that no recorded delivering commit names, or on a tree from before the brief existed,
which proves nothing about this change. A non-risk-bearing row
that is non-discriminating is reported as a NOTICE and never blocks. `verifyrun --fail-first`
exits 1 when a risk-bearing row is non-discriminating and 2 when one could not run at base.

### Retaining base primary output

When a contract requires a particular base diagnostic, an exit code alone cannot establish it.
Use `--fail-first --base-log /absolute/path/to/new-directory` to retain the base rows' combined
stdout and stderr. The directory must be new, outside the execution home, and reached without
symlink or parent-traversal components. The runner creates it with owner-only permissions and
writes generated per-row files exclusively; it never overwrites an existing log. A destination
or write failure is could-not-check, rather than a successful fail-first witness.
If the platform cannot establish the required private directory/file modes, retention
fails closed; this does not affect runs without the option.

Each red or green base execution's `Base` cell also records its full output SHA-256 and generated log
filename. Read the retained bytes and compare their digest before crediting a required diagnostic;
the tool still does not interpret arbitrary prose in the contract. A hash or nonzero exit by itself
does not establish that the intended assertion failed. Skipped/unexecuted rows have no output
record; this includes executions whose Expect cannot be evaluated, such as a missing numeric
count. Without `--base-log`, existing witnesses and behavior are unchanged.

The retained files contain raw row output. Keep them under the verification evidence's existing
custody, outside the source checkout, and retain them before disposing of an execution container.
This option adds no mount, credential, network access or automatic publication. Its hashes bind
the recorded bytes; file permissions and exclusive creation do not prevent a same-user writer
from changing a file later. Existing `--check` and bracket-digest handling remain compatible;
independent primary-output inspection remains required.

### What the base check does not prove

The gate binds the base to the delivering commit the witness records, in code: that commit is on
HEAD's history and on main's (the merge-base or an ancestor of it), and the base is its parent.
It does not prove that the recorded commit is the one that delivered THIS change. Which commit on HEAD's history delivered the change is read from the
forge (the pull request's merge or squash commit) and recorded by the verifier, and the Base cell is
self-attested Evidence text, like every witness cell. The delivering commit is now named in the
witness, so a reviewer can check it against the pull request. When only the delivering commit holds
the brief, the base is the tree from before the brief existed; this is accepted because the
delivering change added the brief itself, and naming a commit that added only the brief is that
same attestation. This is wider than main, whose rule refuses any base that does not hold the
brief: such a witness names the pre-brief base and the `delivering=` commit, and a reviewer checks
that commit against the pull request.

An Evidence branch cut from main after the merge is a second limit. Its merge-base already holds
the change, but it is not HEAD (the Evidence commit is), so a witness that records that merge-base
with no delivering commit is accepted although every risk-bearing row ran on a tree with the
change. The code cannot tell that layout from a pre-merge branch. The verify-desk procedure, not
the gate, requires `--delivering-commit` after a merge.

### Cross-repository runs

When the latest PASS run binds a literal cross-repository (version 2) attestation, its Base cell
names a commit of the DELIVERABLE repository, which the tracking clone never holds. The closure
gate (lint, `brief --check-verified` and `verifyclosure`) then resolves the base in the deliverable
checkout the operator configured for the attestation's `source-repo=` (`DESK_ROOTS`, or
`--sibling-root <owner>/<repo>=<path>`), never in a path the tree supplies.

The base must equal the deliverable merge-base exactly: the one merge-base of the attested
`source=` commit and `origin/main` in that checkout. The attested `source=` must itself be a
commit object there: `git merge-base` peels a tag to its commit, so a tag id would never equal the
merge-base and would slip past the post-merge check below. An ancestor of the merge-base is refused,
because it may predate the change. Any later commit is refused, because it may carry part of it.
There is no ancestor fallback. When that merge-base is the source itself, because `origin/main`
already holds the change, every base is refused, the source included: the only base the rule
could accept is the changed tree, where a green says nothing and a red (for example from an
ignored file only one clone holds) would be false credit. The runner refuses the same case (a
cross-repository run whose deliverable merge-base is HEAD) before any row runs, as the Fail-first
section above says; this gate refuses the post-merge case on its own.

The rule fails closed. Each of these is a PROBLEM on every risk-bearing row:

- the deliverable repository has no configured checkout;
- the repository has more than one configured checkout under names that differ only in letter
  case;
- the checkout has no `origin/main`, does not hold the source, or the source and `origin/main` have
  more than one best merge-base;
- the attested `source=` is not a commit object in the checkout (for example an annotated tag's
  id);
- the merge-base is the source itself (`origin/main` already holds the change);
- the base is not a commit the checkout holds, or is not the merge-base;
- the Evidence holds a cross-repository attestation that the selected PASS run does not bind
  literally;
- the bound attestation is not for this brief: its `repo=` is not the brief's own repository, or
  its `brief=` is not the brief's repository-relative path (the same identity checks the
  brief-version read applies).

A refusal of the attestation itself asks for a run that records a binding attestation; a checkout
or `--base` change cannot clear it. The post-merge refusal gives the same hint as the runner's
refusal: no `--base` can fix it; run from a deliverable clone whose HEAD is the delivering change
and whose `origin/main` does not yet hold it. Same-repository runs keep the merge-base rule above
unchanged.

What this rule does not cover:

- **The brief-held rule is not applied.** No deliverable commit holds the tracking brief. The
  closure gate never reads the verifier receipt or compares a brief digest. The brief's bytes are
  checked against the receipt's `BriefSHA256` on `verifyrun`'s container lane and on the desk
  tools' verifier and landing paths, not here.
- **The merge-base is read at check time.** The checker's `origin/main` may have moved since the
  run. Once the checkout's `origin/main` holds the source, the merge-base is the source itself, and
  the gate refuses every risk-bearing row whatever base it records: a base recorded before the
  merge, and the source itself, alike. With `source=` held to a commit object, no
  cross-repository closure is credited after the merge. A
  discriminating cross-repository closure after the merge needs the base bound to the delivering
  change. The delivering-commit binding covers same-repository runs only, and the runner refuses
  `--delivering-commit` on a cross-repository run, so this is not yet possible.

### Verify text the runner cannot place

`verifyrun` runs the rows of a table whose header names a `Command` column. On a closure the
branch makes, `## Verify` text that looks like Verify rows and that the runner cannot place is a
PROBLEM, because it is never run, witnessed or held to a fail-first record. Three shapes count:

- a numbered row that lost its table header, usually because a prose paragraph split the table;
- a table headed `Expect` (or `Expected`) with no `Command` column;
- a row too short to reach the `Command` cell.

Other tables are not reported. The `Failure mode of the work | Caught by` map the author-brief
skill allows beside the Verify table, a `Row | The mutation that must redden it` map and a legend
(`Class | Meaning`) are not Verify-shaped, so they stay where the skill tells authors to put them.
Registry entry: `verify-unplaced-rows`.

### What an admitted row can reach

An admitted run (one with a verifier admission receipt) does not hand its rows the invoking
environment. Each row gets a fresh `HOME` and `TMPDIR` of its own. The `HOME` holds one file,
a copy of the invoking user's roster cut down to the keys statusgen reads (trusted identities,
the repository set, product keys) at `.config/assay/roster.env`, so a desk tool or `statusgen`
in the row loads its trust configuration. No other key, credential or file from the invoking
home is copied. A container-netns run hands its rows the copy its receipt names instead; a
container-netns run with no roster receipt leaves the `HOME` empty and prints no note, as before.
A host run with no usable roster (none at the config path, or one the loader refuses) leaves the
`HOME` empty and says why on stderr (`admitted rows get no roster in their HOME: <why>`). A
`--fail-first` run's base rows get the same copy as its head rows (see "Fail-first"). The row's environment is
built from an allow-list: an inherited variable reaches the row only when it is the search path
(`PATH`), the account and shell names (`USER`, `LOGNAME`, `SHELL`), the bare `CI` flag, a locale
or terminal setting (`LANG`, `LC_*`, `TERM`, `TZ` and similar), a Go toolchain
setting (`GOFLAGS`, `GOPROXY`, `GOMODCACHE`, `GOTOOLCHAIN` and the rest of the build settings), a
proxy or trust-root setting, a Windows system location, or a delivery coordinate
(`ASSAY_DELIVERY_SHA`, `ASSAY_DELIVERY_BASE_SHA`, or the unprefixed `DELIVERY_HEAD` and
`DELIVERY_BASE` that older consumer-diff rows read, and only while each holds a full commit id).
Every other variable is dropped, whatever its family: a forge token, another tool's config
pointer, an agent socket, a runtime directory, a Windows profile location and a CI runtime
variable (`GITHUB_ACTIONS`, `RUNNER_TEMP` and the like) alike. A listed proxy or module proxy whose
URL carries a user name is dropped too; one that carries a secret elsewhere in its URL (a path or
query) is not checked for it and passes. The run then adds what it hands the
row itself: the git narrowing settings, its row-read socket, and its read-only credential path for
a row that passes `--acceptance-forge`.

For a same-repository `--fail-first --delivering-commit <rev>` run, the runner also supplies
`ASSAY_DELIVERY_SHA` (the resolved commit) and `ASSAY_DELIVERY_BASE_SHA` (its first parent)
to both passes. If either inherited value conflicts with the resolved pair, the runner stops
before executing any row. See [consumer delivery checks](consumer-delivery-checks.md).

A row that reads a dropped variable by name (`$NAME`,
`${NAME}`, `$env:NAME` or `%NAME%`) is recorded could-not-run, never fail, with a note naming it:
it cannot run as written under admission, and its own guard on the missing value would otherwise
read as a defect in the delivery. That covers every `ASSAY_*` variable and every other variable the
allow-list drops that the row only reads, such as a kit path or a pull-request number the brief
tells the verifier to export. It leaves out a name the scrub already dropped before the allow-list
existed (a forge credential, `GIT_*`, `GH_*`), a name the shell or the run sets (`PWD`, `RANDOM`,
`TMPDIR`), a lower-case or mixed-case `$name` (a shell local; the `$env:` and `%NAME%` forms count
in any case), and a name the row also assigns or names bare (`NAME=...`, `for NAME in`,
`printenv NAME`). It also leaves out, for any dropped name, `ASSAY_*` included, a name the row
binds itself, because the row then sees its own value and never an inherited one: every read is a
non-empty default (`${NAME:-x}`, `${NAME:=x}`, `${NAME-x}`, `${NAME=x}`), or comes after the row's
own `NAME=value` or `export NAME=value` at the start of a top-level command, or after a
`${NAME:=x}` made in the row's own shell, or sits in a single-quoted script under a leading
`NAME=value cmd`. With no such binding, a read is not the row's own: a bare read, an empty default
(`${NAME:-}`), `${NAME:?}`, `${NAME:+x}`, a read before the assignment, or a read in the prefixed
command's own arguments. An `$env:NAME` or `%NAME%` read never is. An assignment made in a
subshell (`( )`, `$( )` or a backquote pair), a pipeline, after `||` or in the background binds
nothing, whether written `NAME=value` or `${NAME:=x}`, and neither does a `${NAME:=x}` behind an
escaped `$` in a child script. Quotes and `then`/`do`/`else` differ between the two forms.
`NAME=value` binds nothing inside a quoted string, or after `then`, `do` or `else` on the same
line. A double-quoted `"${NAME:=x}"` in the row's own shell does bind, one inside a single-quoted
string binds only for reads in that same string, and `then : "${NAME:=x}"` binds. The rule reads
the row's text, not the shell's parse or its control flow, so it can take an assignment the shell
skips or does not keep as binding: for example one after `false &&`; one after a `)` inside `( )`
or `$( )` that belongs to a `case` pattern or a comment; one inside a `$( )` in a double-quoted
string that holds double quotes of its own; one in a `{ }` group or loop that is piped or
backgrounded as a whole, in a pipeline continued on the next line, or in an `&&` list sent to the
background; or a `${NAME:=x}` written in a comment. Such a row runs and sees the name unset.
A row that reads a dropped variable some other way, or names it bare, runs and sees it unset. The note is not permission to run the row outside admission: which rows to
amend, or which inputs to carry in, is the author's call.

**Declared test-service names.** One exception puts a scrubbed value back, and only on the row
that asks for it. A row whose `Env` cell is `service:<name>:<NAME>[,<NAME>…]` declares the
`ASSAY_TEST_*` names it reads, for example `service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN`.
After the scrub, the admitted run adds back the inherited value of each declared name, to that row
alone. The add-back never covers a name under `ASSAY_TEST_DOCKER_` (a container-engine pointer
that no row receives; `--lint` reports the declaration as a PROBLEM), any other `ASSAY_*` name, or
a name the row does not declare. An untagged row that reads `$ASSAY_TEST_*` is still could-not-run
with the note above. A `service:disposable-postgres` cell must declare `ASSAY_TEST_POSTGRES_DSN`.
Before a declared value reaches the row, the run builds two things for it:

- **A redaction set.** Every value the row receives is replaced by `[redacted NAME]`, by literal
  match, in the row's captured output (so the output hash is taken over the redacted bytes), its
  could-not-run reason, its witness note and the report verifyrun prints.
- **An origin record.** The witness note names each received value's source, for example
  `origin: ASSAY_TEST_POSTGRES_DSN=inherited`. It never holds the value.

If either cannot be built, the row is could-not-check: never pass, and never its own fail. That
happens when a value is shorter than 4 bytes (too short to replace without rewriting ordinary
text), when a value appears in its own placeholder, when the cell declares a name twice, or when
the inherited environment carries a name more than once. A declared name with no value, unset or
empty, makes the row could-not-run with the note "the row's service tag declares NAME, but this
run has no value for it". Redaction protects against an accidental echo only. A row that
re-encodes a value (base64, split, reversed) gets it past the literal match, so redaction is never
containment. The value also stays readable through the same-user routes listed below.

**The disposable-PostgreSQL lane (`--service-lane witness-job`).** In the witness Job, the
runner's `witness.sh` passes `--service-lane witness-job`. A row whose cell is
`service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN` then gets a server started for it alone,
not an inherited DSN. The flag is refused unless `--sandbox=container-netns` and
`--admission-receipt` are also given. The lane starts a server only after the namespace helper's
loopback-only check passed for that run; it never infers the namespace from a nested `unshare`
that happens to work. For each tagged row, in order:

- The server runs from a fresh `0700` directory inside the row's scratch, under a nested user
  namespace (`unshare --user`, never `--net`) mapped to the image's `postgres` account. It listens
  on `127.0.0.1` only, on a free port, and its socket directory is the same private directory.
  `initdb` sets `scram-sha-256` for every connection. The bootstrap superuser's password is read
  from a private file, which is removed before the server starts.
- The row's role is created `LOGIN CREATEDB CREATEROLE NOSUPERUSER` with its own password, and
  the run checks that the role is not a superuser before the row starts.
- The row receives `ASSAY_TEST_POSTGRES_DSN` as a generated value. The origin record says
  `ASSAY_TEST_POSTGRES_DSN=generated`, and a generated value takes precedence over an inherited one.
  Both passwords are in the row's redaction set, under the labels `fixture role password` and
  `bootstrap password`.
- After the row finishes (pass, fail or timeout), the server is stopped (`pg_ctl -m immediate`),
  the directory is removed, and the run confirms that no `postgres` process survives. Any
  survivor is killed. A teardown the run cannot confirm withdraws the row's verdict: the row is
  could-not-check. The next row does not start until teardown is complete.

The witness note records the server version, the runner image digest and the teardown outcome
(`service-lane: <version>; Container-Image <digest>; teardown confirmed`), and the Result cell
carries `service-lane=witness-job`. Every step fails closed. A missing binary or account, a
refused nested namespace, a failed `initdb`, a start or readiness failure, a server not on
loopback, a `pg_hba.conf` line without a password method, or a role that comes back a superuser
makes the row could-not-check, and no command from the row runs. Outside the Job lane (the host
lane, or an admitted run without the flag), a `service:disposable-postgres` row that declares
`ASSAY_TEST_POSTGRES_DSN` is could-not-check and does not run: it never receives an inherited DSN.
Rows with other service tags keep the inherited add-back above.

What a row can still reach today, because it runs as the invoking user:

- **Files by path.** The scrub removes pointers, not files. A row can open any file the user can,
  a stored forge login or a key file included, at a path it already knows.
- **Git configuration in the checkout.** A credential helper configured in the checkout's own git
  config still applies to the row's git.
- **The account's home directory.** A tool that resolves home from the user's account record
  rather than from `HOME` (ssh does) finds the real one.
- **The user's Windows temp directory.** On a Windows host, `TEMP` and `TMP` are on the pass
  list, so a row inherits the invoking user's temp directory (under the user profile); only
  `TMPDIR` is replaced per row.
- **Same-user local endpoints.** An agent socket, another run's row-read socket, or any other
  local service the user can connect to, at a path the row knows or can list.
- **Other processes' environments.** A same-user process can generally read another's startup
  environment (`ps -E` on macOS, `/proc/<pid>/environ` on Linux), including the invoking
  process's, which still holds every variable the scrub removed.

So a row that looks for a credential on purpose can still find one; the scrub stops one being
found by default. The container lane narrows some of this (a fresh filesystem and no network),
not all of it.

**Design note: a credential-less runner.** Containment needs a runner that holds no credential
but the verifier's own run-scoped read-only one. The intended shape: rows execute as a separate,
unprivileged identity (a dedicated user or a user namespace) that owns no stored login, no key
file and no home of the invoking user, in a filesystem view where the invoking user's home and
runtime directories are absent, not merely unnamed. The verifier's process stays outside that
boundary and answers forge reads over the run's row-read socket, which is the only endpoint
mounted in. Process listing across the boundary is denied, so the invoking process's environment
is out of reach. The open questions are portability (macOS has no user namespaces, so the host
lane needs a separate user or the container lane), how a row's Go build and module caches are
provided without sharing the invoking user's, and whether host-lane admitted runs are retired in
favour of the container lane. Until that runner exists, the reach listed above stands, and no
change here widens it.

## Notice ratchet on changed briefs (`--diff-base`)

`statusgen --lint --diff-base <ref>` compares problems: a problem the diff introduces fires, one
already at the merge-base is demoted. That left a gap for findings that are NOTICEs. A branch
could add a brief, or edit one, and introduce a second broken Verify row or an unrouted
`consumers:` entry; every one of them printed as a NOTICE and the run stayed green, so the same
defects came back after each cleanup.

The ratchet closes that gap on the briefs the diff adds or edits, in the same differential, not a
new command. A finding is **actionable** when it is a member of the set below, it sits on a brief
file the diff added, edited or renamed, and the brief's merge-base copy did not carry it. An
actionable finding the base did not carry is reported as
`PROBLEM: [notice-ratchet] new actionable finding on a changed brief, absent at the merge-base`
and counts toward the exit code. One carried over from the base stays a NOTICE and is counted in
the summary line `diff-lint: notice-ratchet: N new actionable notice(s) promoted to PROBLEM across
M compared changed brief(s), K already at the base stay NOTICE`. A changed brief that was closed
at the base is not compared finding by finding (see below), so it is left out of `M` and reported on
its own line: `diff-lint: notice-ratchet: H changed brief(s) closed at the base not counted as
compared`.

**What is compared.** A single classifier turns each NOTICE into a structured finding: the rule,
the repository-relative path, the Verify row number (or, for a brief-level finding, the
identifier, declared path or consumers entry it names). Two findings are the same when those
agree. Message wording and the absolute root of the tree that rendered them are not part of the
identity, so rewording a message, or checking the base out under another directory, creates no
finding. A renamed brief is compared with the copy at its old path. The classifier is the only
place that reads rendered text, and the test matrix drives every included emitter.

A could-not-check is recognised by the emitter-owned shape of the line (the start of the message
after its tag and path), never by the token appearing anywhere in the line. Row rules echo the
row's own Command cell, so a new defective row whose command mentions `COULD-NOT-CHECK` is still a
finding and is promoted.

The identity is the rule, the Verify row number and the subject, with no count. Two consequences
are accepted and stated here. First, a second instance of a subject-less rule on the same row, or
of a brief-level rule with the same subject, adds nothing when the base already carries one, so the
comparison is lenient by at most one instance. Second, the row number is the whole `#` cell, spaces
and brackets included (`3 (DEREFERENCING)` is one row id): renumbering
the rows of an edited brief makes carried debt read as new and reports it as a PROBLEM, which is
stricter, not a bypass. An author who renumbers will see findings on rows they did not otherwise
change. In a lint line the cell is written with `[` as `\x5b` and each backslash doubled, so a
bracketed token in the cell (`1 [trivially-green]`) names its own row and is never read as the
line's rule tag. Third, a brief already closed (verified or done) at the merge-base is a historical
record: without `--all` the lint reports its findings only as path-less `[historical-notices]`
totals, and those totals are left as NOTICE like every other historical summary. An edit to such a
record is therefore not compared finding by finding unless the run passes `--all`, which lists each
finding and compares it. A brief closed on the branch itself is never historical and is always
compared. Under `--diff-base` the closed-at-base lookup reads that run's own merge-base; a plain
`--lint` reads the merge-base with `origin/main`. If the lookup fails, nothing is treated as
historical and every finding is listed. A brief file the branch adds is never historical, even when
it reuses the stream and number of a closed record; a record renamed with only its slug changed is
the same record. The dot-root side fix in `normalizeDiffProblem` also changes one outcome: with the
default `--root .`, a base-side PROBLEM whose line contains a dot used to miss its match and fire at
full strength, and is now demoted to NOTICE as the `--diff-base` contract documents; no
diff-introduced PROBLEM gets weaker.

**Actionable (family A and B of the public rule-family inventory in the statusgen README).**

- Structural Verify-row rules: `ere-literal-pipe`, `grep-zero-count`, `pipeline-exit-sunk`,
  `rE2-literal-pipe`, `unsubstituted-metavar`, `gorun-exit`, `bre-alternation`, `shredded-cell`,
  `moving-ref`, `gnu-only`, `gotest-run-vacuous`, `prose-led-command`, the `cmd-marker-*` rules,
  `grep-pipe-zero-count` and `verify-row-portability`.
- Row strength and dereference: `trivially-green`, `no-output-assertion`,
  `table-touches-no-files`, `id-dereference`.
- Risk and rationale metadata: `risk-files-crossread`, a brief with no `why:`, a `why:` that fails
  the substance floor, and `exec-tier: strong` with no `exec-tier-why`.
- Consumers routing: `consumers-unrouted`, `consumers-followup-no-target`,
  `consumers-followup-one-way`, `consumers-prose`, `consumers-no-verify-row` and
  `consumers-out-of-scope-no-reason`.

**Classified and left as NOTICE, so they cannot fail a run by accident.** Every `COULD-NOT-CHECK`
line of any rule (an unknown is reported as unknown, never as a finding); the heuristic
`consumers-missing-list` prompt; `consumer-delivery-range`; closed-record and historical summary
lines; the ordering-gate, no-outcome and decision-issue notices; eligibility unknowns; the
board-ownership and attribution rules (family C); and any line with no brief path. Adding a rule
to the ratchet is an amendment of the inventory, not an edit of the classifier alone.

**When the comparison cannot be made.** If the base cannot be resolved, resolves to `HEAD`, or the
list of changed briefs cannot be read, nothing is promoted and the run prints
`NOTICE: notice-ratchet could-not-check` and `notice-ratchet comparison UNAVAILABLE`; it never
prints a "0 new notices" line it did not compute. The existing full-strength problem behaviour
for an unavailable base is unchanged. A head or base lint that does not complete is different:
the run stops as could-not-check and nothing is compared, problems included. Untouched briefs are never gated, so the frozen history of
closed records stays as it is: this ratchet stops new debt on the briefs a branch touches and does
not retire the debt already in the register.
