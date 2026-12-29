# `cellctl` command-line compatibility

`cellctl` parses its command line with Cobra and resolves its per-run settings (`--model`,
`--cadence`, `--tick-budget`, `--session`, `--id`) through the shared desk adapter. This page lists
every way the operator-visible surface differs from the hand-written parser it replaced. The
generated command list is [cellctl-cli-reference.md](cellctl-cli-reference.md).

The rule the migration held to: a command line that worked before still works and does the same
thing, every refusal still refuses (in the domain code, below the parser), and anything that
differs is listed here. The non-help parity test replays a recorded transcript of the pre-migration
binary over every verb and refusal and fails on any difference that is not one of the rows below;
it also fails when a listed row stops differing, so this table cannot go stale in either direction.

## What did not change

- **Verbs, arguments and flags.** Every verb and flag keeps its name, its meaning and its exit
  code. A line that worked before still does what it did. A line the old parser refused is still
  refused, by the shape check below when the new parser would otherwise have accepted it. The
  exceptions are the recorded decision entries, under "What differs" and "Other deliberate
  differences", where two forms read as falling under an entry are also named (a false help flag,
  `--help=false`; the `scratch <cell> <action> -h` usage text). This is measured, not proven: the
  parity transcripts and the shape tests replay the lines listed on this page and the reviewers'
  differential sweeps against the pre-migration binary; a line outside them is not covered.
- **Command-line shape.** `cellctl [--cells-root <abs>] <verb> <positionals...> [flags]`: the
  selector is the separated `--cells-root <abs>`, and only as the first word; a verb's fixed
  positionals (its cell, role or action) come before its flags; the single-dash spelling of a long
  flag (`-apply`, `-max-age 1h`) is accepted by `scratch` only, which read its flags with the Go
  flag package. A line of any other shape is refused before anything runs: exit 3, the parser's
  wording, nothing on stdout and no roster echo (rows under "Refused shapes"). Every verb declares
  how many fixed positionals it takes, and a test plants a verb without that declaration and
  requires the guard to name it.
- **A relative selector** (`--cells-root <relative>`) is refused before anything else, on every
  line, help and version included: the roster echo, then
  `cellctl: --cells-root requires an absolute registry path and a command`, exit 3, as before.
  `deskd` is the exception inherited from main's custody repair: it prints this refusal without
  reading the operator roster. The selector is never applied. On successful execution, `deskd`
  reads and echoes the roster only after entering the selected cell's custody; other executing
  commands still echo in the command tree's pre-run hook.
- **An empty verb word, `-h` or `--help` in the verb's place** prints the usage, exit 0, and runs
  nothing, whatever follows (`-h --bogus`, `--help up <cell>`), as before.
- **Raw entrypoints.** `model-policy`, `cache-run`, `container-run` and `defaults` (four;
  `defaults` was added on `main` after this migration began and is ported into the tree here)
  receive the tokens after the verb verbatim; a flag-shaped token after one of these verbs belongs
  to the verb, including a `--cells-root` (it reaches the verb and is never applied as the
  selector). Only the separated selector in front of the verb is stripped. The hook verb keeps its
  own exit codes (a parse failure is 2, never the usage code 3). A line that is `model-policy hook
  ...` after the selector, the only form a launch installs, exits 2 whatever refuses it (decision
  entry 7); any other `model-policy` line keeps the exit it had.
- **Words read as words.** `cadence`, `cache` and `comms` compare the words after the verb
  exactly, as before: `--confirm-stopped` confirms only as the one word after the action (or
  `cadence`'s role), so a repeated, misplaced or `--`-escaped confirmation is refused with the
  verb's own message and nothing recorded. `check` and `deskd` parse no flags: `check` takes the
  cell, then a `CLAUDE_CONFIG_DIR`, and ignores the rest; `deskd` takes the cell and ignores the
  rest, a flag-shaped word included. A flag ahead of their cell is still refused. `defaults`
  compares its words exactly too: `init` or `print` as its one word, anything else its own usage
  refusal, as before.
- **`--kind` on `desk`, `up` and `show`** is read as the old pre-scan read it: the first `--kind`
  among the verb's words ahead of a bare `--`, before the cell loads, whatever word comes before
  it. A `--kind` in another flag's value position is still the kind (`--model --kind house <dir>`
  runs house-kinded, as before) and is still validated (`--model --kind` is refused with
  `--kind needs a value`, exit 3, nothing run). A later `--kind` is skipped unread, with or
  without a value after it, so a word appended after a pinned kind never re-kinds a launch. The
  parity cases `kind-whole-line/*` replay these against the pre-migration binary. The old pre-scan
  matched the separate `--kind` word only, so `--kind=<k>` is the kind only where the parser reads
  it as a flag: in another flag's value position it is that flag's value
  (`--model --kind=house <dir>` on a scrubbed cell is refused, exit 3, not house-kinded;
  `--model --kind=bogus` runs with that model), and after a bare `--` it is a positional (cases
  `kind-equals-value-position/*`). The old parser refused that `--` itself; it is accepted now
  (decision entry 4), so `desk <scrubbed> <role> -- --kind=house <dir>` is refused by the scrubbed
  cell instead: exit 3, nothing run, not re-kinded (`kind-equals-value-position/2`). The separate
  spelling after that `--` is an operand too, never the kind: `desk <scrubbed> <role> -- --kind
  house <dir>` and `up <scrubbed> -- --kind house <dir>` are refused by the scrubbed cell, exit 3,
  nothing run, not re-kinded (`kind-after-terminator/0`, `kind-after-terminator/1`), where the old
  parser refused the `--`. A `--kind` ahead of the `--` is the kind as before, so
  `desk <scrubbed> <role> --kind house -- <dir>` runs house-kinded; the old parser refused that
  line only for its `--` (`kind-after-terminator/2`). A `--` that is another flag's value
  (`--model -- --kind house`) ends nothing, as the parser reads it.
- **`new` reads its whole line for help, and a missing last value as empty.** `-h` or `--help`
  anywhere on a `new` line prints the usage, exit 0, and writes nothing, also as another flag's
  value (`--orgs --help`), after a bare `--`, or with a `--cells-root` after the verb (`new <cell>
  --cells-root <abs> --help`), which any other line refuses. A value flag left last with no value
  is taken as empty, as before: a trailing `--forge` scaffolds a house cell and is refused for a
  k8s cell (`--forge must be github or gitlab, got ''`); `--launcher`, `--container-config` and
  `--repo-slug` are refused in their own words (cases `new-trailing-value/*`).
- **`scratch -- <cell> ...`** takes the `--` as the cell word and is refused
  `no cell '--' under <registry> (cell.env missing)`, exit 3, as before (cases
  `scratch-terminator/*`).
- **`scratch ... run` command boundary.** Everything after `scratch <cell> <action>` and the
  verb's own flags is the command, with or without `--`: the first word that is not a flag or a
  flag's value starts it, and nothing after that word is parsed as a `scratch` flag, `--help`,
  `--version` or `--cells-root`. A command that itself begins with `-` needs `--` before it, as
  it always did. A flag ahead of the action or the cell is refused, so it cannot move where the
  command starts. `TestScratchRunArgvBoundary` and `TestScratchRunFlagsBeforeVerb` run a child and
  check the argv it receives; the shared adapter also refuses any line whose opaque-argv command it
  did not reach by its own walk.
- **Setting precedence.** For `--model`, `--cadence` and `--tick-budget`: the flag, then the
  environment (the process environment with `cell.env` overlaid, so `cell.env` wins over the
  process), then the cell's own pin or default. An empty environment value counts as unset; an
  explicitly empty flag value is refused with the same message as before.
- **No new settings sources.** No setting reads a config file or an environment name it did not
  read before; a test fails if a binding opens one.
- **Admission.** The Opus refusal for `the-desk`, the role, harness and cockpit checks, the
  model-policy and `--set` refusals, and the `down` and `up` container refusals are unchanged and
  still live in the domain code. The parser grants nothing: a test calls the handlers with the
  parser bypassed and requires the same refusals.
- **`up` output.** The per-role command lines `up` prints still re-execute and reproduce the plan. A dry run still prints one line per absent role, byte for byte as before, and
  now also a disposition line for a role that is already up or stale; `up` itself converges (it
  no longer prompts to reconcile a stale role: a dead record is cleared by `up --plan` then
  `up --apply`, any other by the recover verb its row names).

## What differs

| Case key | Before | Now | Why |
|---|---|---|---|
| `version-flag/0` | `--version` printed the version after the effective-configuration (roster) echo on stderr | `--version` prints the version and nothing else | Help and version are introspection: they read no cell, no credential and no roster. |
| `version-verb/0` | `version` printed the same echo first | `version` prints the version only | Same. |
| `unknown-verb/0` | an unknown verb printed `cellctl: unknown verb 'x' (try --help)`, exit 3, after the roster echo | Cobra's wording (`unknown command "x" for "cellctl"` and a pointer to `cellctl --help`), exit 3, no roster echo | Parse failures happen before any effect, so nothing is read or echoed. |
| `show-refusals/3` | `show <cell> --model` (no value) died with `cellctl: --model needs a value` after the echo, exit 3 | Cobra's `flag needs an argument: --model`, exit 3, no echo | A missing flag value is a parse failure. |
| `desk-refusals/6` | `desk <cell> <role> --model` (no value): same | same change | same |
| `set-refusals/9` | `set <cell> --harness` (no value): same | same change | same |
| `scratch/10` | `scratch <cell> sweep --max-age bogus` exited **2** (Go flag package, which also printed the whole flag list) | Cobra's `invalid argument "bogus" for "--max-age" flag: ...`, exit **3** | One usage exit code for the whole command; the only verb that used 2 for a parse failure was `scratch`. The hook verb keeps 2. |
| `cells-root/3` | `--cells-root` with no value: `cellctl: --cells-root requires an absolute registry path and a command` after the echo, exit 3 | Cobra's `flag needs an argument: --cells-root`, exit 3, no echo | Parse failure. |

## Refused shapes

The old parser refused each of these lines (exit 3) and the new parser on its own would have run
them. They are refused again, exit 3 and nothing run, by the shape check; what changed is the
wording and the missing roster echo, which decision entry 10 accepts for refusals of this kind and
entry 1 for the echo. The parity test replays each against the recorded transcript of the
pre-migration binary.

| Case key | Line | Before (exit 3, after the echo) | Now (exit 3, no echo) |
|---|---|---|---|
| `flags-before-positionals/0` | `scratch <cell> --apply sweep` | `unknown scratch operation "--apply"` | `scratch: flag "--apply" comes before the command's positional arguments; flags follow them` |
| `flags-before-positionals/1` | `cadence <cell> --confirm-stopped recover <role>` | `cadence: unknown role "recover"` | the same "comes before" refusal |
| `flags-before-positionals/2` | `desk <cell> --model m <role>` | `unknown role '--model'` | the same "comes before" refusal |
| `flags-before-positionals/3` | `show --harness h <cell>` | `no cell '--harness' ...` | the same "comes before" refusal |
| `single-dash-outside-scratch/0` | `desk <cell> <role> -model x` | `CLAUDE_CONFIG_DIR not a directory: ...` | `desk: single-dash flag "-model" (only scratch takes that spelling; write --model)` |
| `single-dash-outside-scratch/1` | `show <cell> -harness x` | `show: unexpected argument '-harness'` | the same single-dash refusal |
| `single-dash-outside-scratch/2` | `-version` | `unknown verb '-version' (try --help)` | `unknown command "-version" for "cellctl"` |
| `single-dash-outside-scratch/3` | `version extra` | `unknown verb 'version'` | `unknown command "extra" for "cellctl version"` |
| `cells-root-spellings/0`, `cells-root-spellings/1`, `cells-root-spellings/2` | `--cells-root=<abs> <verb>`, `-cells-root <abs> <verb>` | `unknown verb '--cells-root=...'` / `unknown verb '-cells-root'` | `unknown command "..." for "cellctl"` |
| `cells-root-spellings/3`, `cells-root-spellings/4` | the same spellings in front of `model-policy hook ...` | the same unknown verb, exit 3 | the same refusal, but exit **2**: a refused line that names the hook verb exits with the hook's blocking code (decision entry 7, below) |
| `completion-entrypoints/0`, `completion-entrypoints/1`, `completion-entrypoints/2` | `__complete ...`, `__completeNoDesc ...` | `unknown verb '__complete'` | `unknown command "__complete" for "cellctl"`; the parser's hidden completion entrypoint is replaced so it never answers |

Also refused, with no recorded case of its own: a `--cells-root` anywhere after the verb (`ls
--cells-root <abs>`; on a `new` help line the help is read first, above), a flag or a lone `-` in
the verb's place (`-- ls`, `--bogus`, `- ls`), a flag ahead of the cell of `check` or `deskd`
(`check --bogus <cell>`), `help` with more than one word or with a hidden or unknown verb (`help
__complete`, `help completion`), and `version` with any word but `-h`/`--help`.
`TestCLILegacyShapeRefusals` and `TestCLILegacyWordsRestored` pin these and the lines under "What
did not change" that read as they did.

One ordering is also held: the `desk` role is validated before any flag, as the old parser did, so
a bad role is refused first whatever flags follow (`refusal-order/0` replays it unchanged).

## Other deliberate differences

- `--flag=value` and a bare `--` terminator are now accepted by every non-raw verb (decision
  entry 4): `cadence <cell> recover <role> --confirm-stopped=true` confirms, and
  `cadence <cell> status <role> --` and `check <cell> --` run. A `--confirm-stopped=<value>` in any
  other place, or with a false value, is refused as before. The `=` form includes a false help
  flag: `--help=false` (and, on `scratch`, `-h=false`) is read as "no help" and the line runs,
  where the old parser refused it (exit 3; on a `scratch` action, that action's usage and exit 2).
  `-h=false` outside `scratch` is still refused as a single-dash long flag, and `check` and
  `deskd` still read the word by position, as before. This is read as part of
  entries 4 and 9, which accept the `=` spelling and the help flag after the verb; no driver
  answer names this form on its own.
- `-h` and `--help` after the verb mean help (decision entry 9), `check <cell> --help` and
  `deskd <cell> -h` included; on `new`, anywhere on the line (above). On a verb that parses flags, a single-dash token that is not a known
  long flag is an error (decision entry 4); a single-dash long flag outside `scratch` is refused
  (above). `check` and `deskd` parse no flags, so such a word after their cell is still theirs.
  `defaults -h` and `defaults --help` (the help word as its only word) print the verb's help, exit
  0, with no roster echo; before, they printed the whole usage after the echo. A help word with
  anything else on a `defaults` line is still its usage refusal.
- No roster echo is printed for `help`, `-h`, `--help`, `--version`, `version` or a parse failure
  (decision entry 1).
- `cadence recover` without a role is refused (decision entry 4).
- `show` ignores `DESK_MODEL_OVERRIDE` in the environment, exactly as before: it reports pins, not
  one-run overrides.
- Environment names match the platform's own rule: case-insensitive on Windows, exact elsewhere.

These seven cannot be restored by a refusal. Each is one of decision entries 5 to 11, which the
driver's second answer on #2240 accepted (`1 — DR-cellctl-cobra`, accepting all seven items of
the question put to it). Entry 10's "Before" was misstated when it was put to the driver; the
corrected before for `desk` (exit 1, not 3) was put again and the driver's third answer on #2240
accepted exit 3 (`1 — DR-cellctl-cobra`).

| Decision entry | Line | Before | Now |
|---|---|---|---|
| 5 | `ls --bogus`, `status <cell> --bogus` | exit 0, the word ignored | exit 3, `unknown flag` |
| 6 | `ls --cells-root <abs>`, `ls --cells-root=<abs>` | exit 0, lists the default registry and ignores the words | exit 3, refused |
| 7 | a refused or relative selector in front of `model-policy hook ...` (`--cells-root relative`, `--cells-root=<abs>`, `-cells-root <abs>`, a repeated selector) | exit 3, which the hook's caller reads as non-blocking | exit 2, the hook's blocking code (fail-closed) |
| 8 | `help`, `help <verb>` | `unknown verb 'help'`, exit 3 | the usage or the verb's help, exit 0 |
| 9 | `<verb> --help`, `<verb> -h` (for example `desk --help`, `ls -h`) | the word taken as a cell or role, or ignored | the verb's help, exit 0 |
| 10 | `-help`, `cadence <cell> status --bogus` and similar refusals | exit 3 with the tool's own wording after the echo | exit 3 with the parser's wording and no echo |
| 10 | `desk -help`, `desk --bogus`, `desk -x` (a flag-shaped word where `desk` takes its cell) | exit **1**, the `desk` usage line after the echo | exit **3**, the parser's wording, no echo |
| 11 | `scratch <cell> <action> --nosuch` and other `scratch` flag-parse failures except `--max-age bogus` | exit 2 (Go flag package) | exit 3 |

One residual difference has no entry of its own. `scratch <cell> <action> -h` (or `--help`,
`-help`) still loads the cell and its scratch policy first and exits 2 with nothing on stdout, as
before, but the usage it prints on stderr is the verb's help, not the Go flag package's flag list,
and the roster echo is not printed before it (decision entry 1). A help flag before the action
(`scratch <cell> -h`) is the verb's help, exit 0 (decision entry 9).

One effect of a refusal is smaller. A `scratch` line refused before the action is read (a flag
or a bare `--` ahead of the action) used to create the cell's scratch state (`run/scratch` with its
`owner` and `sweep.lock`) before it refused; it now refuses before creating it. Exit code and streams are as listed above;
nothing that ran before runs less.

## Co-execution notes for the human gate

Nothing in this migration changes who may do what, which credentials a launched window sees, or
what reaches a forge. The decision recorded for the migration concerns only the operator-visible
differences above.

## Maintenance commands

`cache-enabled/0`, `cache-enabled/1` and `cache-enabled/2` preserve their refusal
exit codes, roster echo and empty stdout. Their usage diagnostic adds `wipe` to
`status|clean|wipe|recover`, reflecting the new supported cache action. The parity
test requires every other byte of those recorded diagnostics to stay identical.

`cache-enabled/3` (`cache example status`) and `cache-enabled/4`
(`cache example clean`) keep their exit codes and stderr. Their JSON report adds
the policy's compiler-cache trim age (`build_max_age_seconds`, 86400 by
default) and the age trim's counts (`trimmed_build_entries`,
`trimmed_build_bytes`); a pass that trimmed also carries its `low_water_trim`
outcome. The low-water mark and trim safety floor are serialized only when set
away from their defaults. See [managed Go caches](cellctl-go-cache.md). The parity
test requires every other byte of those reports to stay identical.

The `cache-enabled` fixture also pins `CELL_GO_CACHE_MIN_FREE=0` and
`CELL_GO_CACHE_BYTES=1048576` in its cell.env, so the reports' `minimum_free_bytes` and
`budget_bytes` read 0 and 1048576 where the recording read the defaults. That is test
hermeticity, not a product difference. With the default floor, `cache example clean` reports
`storage-deferred` (exit 6) on any host with less than 10 GiB free. With the default budget,
the reports add a `launch_shortfall` on any host with less than the floor plus 2 GiB free.
Either way the transcript would depend on the runner's disk. The deferral itself is unchanged.

`reset` and `comms init` are additional commands. The contained `comms-reader`
entrypoint consumes an opaque argv. See [cell maintenance](cellctl-maintenance.md).

## Interactive Codex desks

Issue #2696 changes the default after harness resolution. `desk-house/8` and
`desk-set-round-trip/3`, and `desk-policy/4` omit the former implicit five-minute cadence diagnostic;
`up/4` removes those implicit cadence arguments from each role command;
all other output and persistence behavior remains identical. `desk-scrubbed/2`
selects `workspace-write` and supplies native Goal admission and readback in the skill prompt.
The original pre-migration transcripts are retained, and every other byte still
must match. Explicit cadence durations and other harnesses keep their behavior.
See [the cadence contract](cellctl-cadence.md) for continuation limits.

## Cells without a deskd

Issue #2881 drops the placeholder `cell` window that `up` opened on a cell with no deskd (on a
house cell, `DESKD` unset or `0`). That window only echoed a note and then sat at an idle shell,
which read as a deskd window that had failed to start. `up` now opens only the role windows (and
the comms window when comms is configured); on tmux, the comms window or else the first role window
creates the session. With nothing at all to open, `up` says so on stderr and exits 0 without
creating a session.
The one-line note (`[cell] <cell> is a house cell with no deskd (DESKD=1 in cell.env to stand
one)`) is printed once to `up`'s own stderr instead.

In the dry-run transcripts, `up/0`, `up/1`, `up/2`, `up/3`, `up/4`, `kind-whole-line/1` and
`kind-whole-line/9` lose their `[dry-run] cell: echo '…'` line from stdout and end their
stderr with that note. Every other byte still must match. `DESKD=1` behaviour is unchanged.

## Scrubbed display reporting

`check/2` replaces exactly `cockpit: herdr (auto: on PATH)` with
`cockpit: tmux (scrubbed auto: private socket)`. A scrubbed cell with no explicit
cockpit has always launched private tmux. With cell-owned provider/Herdr support,
`check` now reports that actual surface; Herdr is explicit opt-in. Exit status,
all other stdout and all stderr remain byte-identical in the fixture. The frozen
pre-migration transcript remains unchanged.

## The intake role's scaffolded pin

A freshly scaffolded cell pins the intake role to a strong tier: `cellctl new` writes
`DESK_MODEL_intake_desk=opus` after the coordinator pin (see *Pinned models* in [cellctl](cellctl.md)).
`new-house/1` and `new-trailing-value/2` run `show` on such a cell, and differ in exactly one stdout
line: `[show] model intake-desk=sonnet (cell.env DESK_MODEL_DEFAULT)` is now `[show] model
intake-desk=opus (cell.env DESK_MODEL_intake_desk)`. They keep exit 0, and every other byte and all
stderr still must match.

## The house cell's forge label set

Issue #6127 makes `new --kind house` ensure the desk tools' forge label set on every `--roots`
repo, and makes `check` report it (see *House cells* in [cellctl](cellctl.md)). The fixture
world's cell roster binds no role yet, so the set cannot be derived there. `new-house/0`,
`new-trailing-value/0`, `new-trailing-value/1`, `new-trailing-value/3`, `new-trailing-value/4`
and `new-trailing-value/5` add exactly one stdout line after the scaffold line: `[new] labels:
NOT ENSURED on o/r — …; finish with: deskfleet labels …`, naming the command that finishes the
step. They keep exit 0, because a deferred labels step is not a failed install. `check/0` and
`check/1` add exactly one `?  could-not-check: labels: …` row after the `docs/streams/` row,
because a set that cannot be derived is never reported clean. They keep exit 1, and their summary
line does not change, since the run already has `MISS` rows. Every other byte and all stderr
still must match.

The same-suite harness `tools/cellctl/tests/house-cell.test.sh` runs a house `check` on a cell
that has roots and a roster but no `CELL_LABELS_TOKEN_FILE`. Against the shell oracle it closes
`[check] all preconditions met`. Against the Go port each labels row is could-not-check, so the
run keeps exit 0 and closes `[check] every checked precondition met; N could-not-check row(s) (?)
— not clean until each is checked`. The case accepts that line only when every could-not-check
row is a labels row.

The shell matrix (`tools/cellctl/tests/parity.test.sh`) uses the same no-role label
expectations as the pre-migration Go transcript test, under
`tools/cellctl/testdata/parity/`. Its adapter adds these exact expected lines to
only the frozen oracle's house fixture output; it leaves Go output untouched.
On a clean house fixture it also expects the one-unknown-row summary above.
Neither label errors nor arbitrary diagnostics are filtered. Exit codes, plans,
scaffold bytes and every other output byte retain the existing comparison.
The Go test runs the full 200-cell matrix and plants unexpected label text,
changed label states, a false clean summary, an unrelated diagnostic, a changed
exit code and changed plan bytes; each must produce a named divergence.

On Linux without `/usr/bin/bwrap`, the six scrubbed `check` comparisons keep
the oracle's active harness on PATH but make its probe return failure. The
Go binary still has a working stub and must report the missing prerequisite
through the same failed rows and exit status. Both transcripts remain intact.
Setting `ASSAY_REQUIRE_BWRAP=1` makes the missing executable a fixture error.
The same holds inside another sandbox, where bubblewrap ends with `setting up uid
map: Read-only file system`. A bubblewrap that fails in any other way is not
treated as missing, so these comparisons still diverge.

## A pin outside the active harness namespace

The intake-pin delivery (source `48f213f2e`) adds a post-write notice when
a model pin belongs to another harness. The shell matrix's `set` writes
`DESK_MODEL_DEFAULT=haiku` on every kind. Its twelve Codex cells therefore add
exactly the notice in `testdata/parity/set-codex.txt` after the value-change line:
the pin was written but Codex reads its own namespace. The expected-output
adapter adds that line only to the oracle's Codex `set` fixture. The write,
backup, exit code and all other bytes are unchanged; an additional unknown
notice still fails parity. This is the second instance of the declared Go
extension class covered by the matrix test.

## The peer kind in the kind list

Issue #5877 adds the `peer` cell kind, so every refusal that lists the kinds now names it.
`show-refusals/2`, `desk-refusals/4`, `set-refusals/6` and `kind-whole-line/4` read
`k8s|house|container|scrubbed|peer, got '<value>'`. `kind-whole-line/3`, `kind-whole-line/7`,
`kind-whole-line/8`, `kind-whole-line/10` and `kind-whole-line/11` read `--kind needs a value
(k8s|house|container|scrubbed|peer)`. `new-refusals/1` and `new-trailing-value/10` read `k8s,
house, container, scrubbed or peer, got '<value>'`. Each keeps exit 3, and every other byte
still must match.
