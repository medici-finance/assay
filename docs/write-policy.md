# Shared write policy and the writeguard adapter

**Status:** source implementation contract, 2026-10-20, approved for bounded
extraction in [#3752](https://github.com/medici-finance/assay/issues/3752#issuecomment-6299695731).
Installed hooks, publication and managed qualification remain separate gates.
The exact source/API/profile/build handoff is in [the census](write-policy-consumers.md).

## Outcome and ownership

One importable evaluator owns write-isolation decisions. The package is
`github.com/medici-finance/assay/deskcore/writepolicy`, inside the existing pure
`deskcore` module. It is separate from `deskcore/policy`'s approved role/forge grants:
local workspace isolation cannot grant forge authority. Publish compatible module
versions and qualify actual external consumers; a repository-relative replace is
source integration, not release proof. Do not create a second shared-core module.

The `S-write-policy` row in [contracts.md](contracts.md) records the core owner;
its marker baseline and checked consumers move with the implementation. `S-worktree` remains allocation, identity and lifecycle;
process leases, scratch preservation, push authorization and credentials keep their
existing owners. A workspace allocation grants no additional permission.
Existing authorized Git effects may need allocation-specific administration/object/ref
writes outside the checkout. Their adapter retains that scoped authority; generic
agent writes to protected store/config/control paths do not inherit it. Qualify an
owned staged commit as well as refusal of foreign refs/config; do not make ordinary
Git work impossible by declaring the entire common directory unwritable.

## Core and adapters

| Layer | Owns | Forbidden capability |
|---|---|---|
| `deskcore/writepolicy` | Typed operation/path checks, pure shell-command classification, exemption rules, sentinel protection and structured outcomes/reasons | Reading environment/config/files, resolving symlinks through I/O, Git, clocks, process/callout execution, network or credentials |
| `cmd/writeguard` | Existing stdin/JSON hook protocol; configuration and activation; trusted Git/path/claim observations; optional callout execution; mapping outcomes to harness responses | A second policy implementation or new authority source |
| Managed launcher/harness adapter | Map validated allocation, repository, generation, session and sandbox roots into evaluator inputs | Inferring an allocation from cwd, path prefix or an agent-supplied identifier; widening sandbox roots to satisfy a hook |
| Harness/container | Actual write-access confinement | Treating a library verdict as a filesystem sandbox |

`Classify(Request, LexicalContext)` freezes explicit lexical context, path-like
command tokens and literal masking in an immutable classification.
`Evaluate(Evaluation)` accepts that classification with its ID, protected roots,
explicit path/claim/context/callout observations, and the named profile. It returns
`Outcome` with decision, reason, schema revision, details and outstanding observation
requests. [policy.go](../deskcore/writepolicy/policy.go) is the exact Go surface;
[census and handoff](write-policy-consumers.md#implemented-api-and-profile-handoff)
describes the request/observation round trip and versions.
No `workspace`, desk-internal or command import enters the core. Adapters map a
validated workspace record to values; the values do not authenticate themselves.

Classification cannot observe the filesystem or execute a shell to resolve an
expression. The adapter resolves the requested paths (including nearest existing
ancestors for new files), supplies those observations, and reports failed or dynamic
resolution explicitly. Independent tests must cover this round trip, not just a
lexical path comparison. Revalidate relevant identity at the effect boundary;
a pre-tool observation is not protection against all later filesystem races.

## Behavior and compatibility

The evaluator distinguishes `allow`, `deny` and `unknown`, with stable reason codes
and applicable policy/evaluator revisions. Unknown is not a clean evaluation. The
adapter owns protocol mapping, so extraction preserves these existing distinctions:

- Legacy malformed hook input or Git-discovery failure yields no decision, as today.
- A configured callout can only add refusals; timeout, invalid answer or execution
  failure blocks. Preserve configuration-source restrictions and report the existing
  invalid-roster/unconfigured fallback rather than silently claiming it fail-closed.
- The shared-homed exemption requires the current claim and home/cwd conditions.
  Sentinel writes are checked before the exemption. Preserve expiry, scoping and
  path-alias handling; do not let an agent mint or renew its own exemption.
- Compiled shell checks remain heuristic; unknown interpreter/script effects are
  not newly claimed as covered. Preserve activation and missing-binary behavior.
- Managed admission requires independently validated allocation/session/repository
  identity and compatible versions. Missing or conflicting mandatory evidence holds
  that managed operation with a reason; it never falls back to legacy permission.
  This source profile is not a qualified or activated managed deployment.

A deny from the core cannot be cleared by a callout or adapter. Keep existing hook
JSON/exit/stdout behavior, including structured JSON denial on exit zero. Managed
decisions do not replace OS/harness confinement or operator activation gates.

## Ambient forge-credential refusal

A Bash call whose text holds a word of the gh CLI's token read (`gh auth token`,
or gh asked to print its stored token) is refused while the hook's own environment
has `DESK_LOOP` or `DESK_SESSION` non-empty; with neither set the hook stays
silent. The stored gh login is whichever account last authenticated on the
machine, never the session's role identity. The refusal names `desktoken <role>`
as the only sanctioned path and says a failed or empty mint is a stop to report.

- **Split.** The core classifies (`Classification.ReadsAmbientForgeToken`, pure and
  lexical); the adapter reads the two variables and renders the refusal.
- **Placement.** It runs right after the Bash input decodes, before checkout
  discovery: it guards a credential, not a path, so a session outside any checkout
  is refused too. Malformed hook input or tool input stays a no-decision (fail open).
- **What refuses.** A trigger word anywhere in the command text refuses
  (`deskcore/writepolicy/forgetoken.go`), unless the whole call is one of the shapes
  under [Cleared shapes](#cleared-shapes). Apart from those and the one clearing described
  below, this match does not parse the shell: it has no lexer, no command positions
  and no quoting or heredoc model. Apart from that clearing, its one piece of shell
  modelling is the normalization below, and that keeps every reading it models
  instead of choosing one, so any reading that completes a trigger word refuses,
  unless the only trigger is the `gh` and `status` pair and the clearing applies.
  The trigger words are a whole word `auth`,
  `token`, `oauth_token` or `git-credential`, or the words `gh` and `status`
  together, matched case-insensitively. The `gh` and `status` pair is cleared
  only when every command in the text is a listed read spelled literally. That
  clearing is the one place the guard reads command positions: it takes the raw
  text, not the normalized reading, splits it at `;`, `&`, `|` and newlines, and
  reads the first words of each piece as the command, a word starting `-` as a
  flag and the other words as operands. The listed reads are
  `git status`, and `git -C <dir> status` with one `-C` whose dir is a literal
  path (only letters, digits and `._,/@-`, not starting `-`; another git option
  such as `-c` refuses); `unset` of variable names only, written without quotes (no
  flag such as `-f` or `-v`, no array element, no computed name, and never
  `GH_CONFIG_DIR` or a name an earlier role mint in the same text assigned, such as
  `T`, `TF` or `GH_TOKEN`, since either removal sends gh to its stored login); `gh pr view`, `list` or `checks`; `gh run view` or `list`;
  `gh issue view` or `list`, with flags from a closed list, so no `--web` or
  `--template`; `--jq` and `-q` take only a literal field path such as `.status` or
  `.a.b`, and `-R` takes only OWNER/REPO; a quoted blank or a single-quoted span closing against another `'` refuses; each word is read as
  the shell reads it, so a quote byte inside a span of the other kind stays in the word;
  `grep`,
  `head`, `tail` or `wc` with no file operand, no glob byte and no `^` or `#`
  outside quotes, where a number is an operand unless
  it follows a flag that takes a count (`head 123` opens a file, `head -n 5` does not);
  the role mint assigned to `GH_TOKEN`, `T` or `TF`, and a `GH_TOKEN=$(cat "$T")` or
  `GH_TOKEN=$(cat "$TF")` prefix, which clears only when a mint of that same variable
  comes earlier in the text, after nothing but `;` or a newline, before `;`, a newline
  or `&&`, and with no `#` before it. Use `&&` after the mint: with `;` or a newline, a
  mint that fails still runs `gh`, with an empty `GH_TOKEN`. So
  `gh run view 1 --json status,conclusion`, `gh pr checks 1 | grep status` and
  `git status --short && gh pr view 1` run, while `gh "$s" status "$f"`,
  `gh au status "$f"` and `git status && gh issue mine` refuse: a computed word
  or a gh alias could be the credential read. The clearing reads text only, so a
  listed read still runs whatever `PATH` or an earlier config step put behind its
  name. The `--json` field list of a listed gh read is not searched for `status`
  (#8202): when a command starts `gh` and a listed pair, spelled literally (after a
  `GH_TOKEN` prefix only where that prefix clears), the value after `--json` or
  `--json=` is a list of field names (letters, digits, `_`, commas and closed
  quotes), and no open quote or backslash comes before it, `status` in that value
  is not a word. Such a command is still that listed gh read whatever else the
  value says, and the credential reads it stands for start `gh auth`. Nothing is
  masked in a text holding `alias`, `function`, `eval`, `source`, a `.` where a
  command starts, or `gh` before `(`, since a shell function named gh could pass
  the list on as a subcommand. Nor is anything masked in a text that could carry a
  word of the list to another command or put another program behind `gh`: a `$`
  other than `$name`, `${name}` or `$(`, a `!` before a word, a subscript after a
  name, `functions`, `aliases`, `trap`, a function of any name, a `PATH` word,
  `hash`, `let`, `declare`, `((`, `[[` or a heredoc; nor after a `#` or inside a
  `(` left open before the read. So
  `gh run view 1 --json status,conclusion > f.json` and
  `gh pr view 1 --json headRefOid,status | python3 -I -c …` run, as field names
  such as `statusCheckRollup` and `mergeStateStatus` already did, while `status`
  elsewhere on the line still counts: `gh pr view 1 --json status | gh status`,
  a jq object shorthand `--jq '{status}'`, or `echo status` beside the read
  refuse. The words `auth`, `token`, `oauth_token` and `git-credential` are matched
  on the whole text, inside a field list too. Before matching, one pass drops quotes, a
  `$` before a quote, backslashes and line continuations, and decodes `\xHH`,
  `\uHHHH`, `\UHHHHHHHH` and octal escapes. A word starts and ends at a blank, a
  newline or one of ``;&|()<>`{},``, and at a backslash sequence that a shell,
  `echo -e` or printf may read as a boundary: a line continuation (a shell joins
  it mid-input but drops it at the end of its input, such as the last body line
  of a quoted heredoc fed to a shell), `\n`, `\t`, `\r`, `\cI`, `\cJ`, `\cM`, or a
  numeric escape that decodes to a blank, newline or operator byte. Each such
  sequence is read both ways, as part of the word and as a boundary. So
  `GH_TOKEN`, `desktoken`, `--token-file`, a path component such as `./auth/x`,
  and a test name holding `Token` do not match. The match is one pass per trigger
  word, linear in the command's length.
- **Accepted false refusals (desk-decided).** Text naming a trigger word as data is
  refused like a read by this match. A search, a note or a small program that names one
  now runs as a cleared shape, unless it also names gh or a credential store. The forms
  below refuse in the core match; a few of them run all the same when the call is a
  cleared shape under the role's token. Examples: `echo 'gh auth token'`,
  `grep -n 'gh auth token' notes.md`, `gh auth status`, `gh auth login`, `gh pr view token`,
  `git status && gh pr create -t title` (`pr create` is not a listed read),
  `gh status` and `gh api repos/x/y/pulls | grep status` (a gh alias could sit
  under either), `cd x && gh pr view 1 -s status` and
  `[ "$n" -lt 5 ] && gh run view 1 -s status` (any other command beside a
  listed read), `gh run view "$id" -s status` (a computed argument),
  `gh pr list -s status | head -5c` and `gh pr checks 1 | grep -3A 2 status`
  (a count flag read two ways by different tools),
  `gh run view 1 -s status --jq '.status | ascii_upcase'` and
  `gh pr list -s status | grep 'a;b'` (a quoted separator splits the text),
  `gh pr list -s status --search "it's"` (a quote byte reaches `gh` in the word),
  `gh run view 1 -s status --jq length` and
  `gh pr list -s status --jq '.[0].status'` (only literal field paths clear), `gh pr view 1 -s status --template x` (off the closed flag list),
  `gh issue list --search "a b" -s status` and
  `gh pr checks 1 | grep 'a b status'` (a quoted blank),
  `grep 'a''b'` beside the pair (a single-quoted span closing against another `'`),
  `gh pr list -s status | grep ^a` and `grep a#` beside it (`^` or `#` outside
  quotes on a filter operand; `grep '^a'` clears),
  `F=$(desktoken worker); gh pr view 1 -s status` (the mint under another name),
  `GH_TOKEN=$(cat "$T") gh pr view 1 --json status` with no mint earlier in the same
  text, and `git status && T=$(desktoken worker); GH_TOKEN=$(cat "$T") gh pr view 1
  --json status` (a mint a separator could skip),
  `GH_TOKEN=$(cat "$(desktoken worker --repo o/n)") gh pr view 1 --json status` (the
  nested form in `desktoken`'s own notice), `tokfile="$(desktoken --no-rotate "$role" --repo "$repo")"`
  then `GH_TOKEN="$(cat "$tokfile")" gh issue list -R "$repo" --limit 1 --json status`
  (the role recipe in `plugins/assay/references/desk-shell.md` and its `.cursor` twin;
  #5077 tracks both),
  `gh pr list --search is:open -s status`, `gh pr list -L5 -s status` (a
  short flag with an attached value), and a commit
  message, PR body or comment passed inline (`-m "…"`, `--body "…"`) that says
  "auth" or "token". The way through is a file: `git commit -F <file>`,
  `--body-file <file>`, or a pattern file (`grep -f <file>`). This departs from the
  policy's allow-and-log default and is recorded on the PR that added it.
- **Coverage.** The guard covers accidental or habitual ambient token reads through
  the gh CLI's commands by a cooperating session. It does not cover a credential
  read that bypasses those commands: through a git credential helper, the OS
  keychain, or a direct read of the gh CLI's config file. Deliberate evasion
  (dynamic evaluation, decoding, command names built from parts) is out of scope
  for this guard and is left to other layers: no operator credential in verify containers, and server-side App
  permissions. This scope is a relay of the driver's answer
  (https://github.com/medici-finance/assay/issues/4821#issuecomment-6523907010),
  which the driver's merge of the PR that added this section ratifies.

| # | Verify | Method | Expected |
|---|---|---|---|
| 1 | Hook-level refusal, variants, one test per form class, the accepted false refusals, trigger-free gh use allowed, silence and fail-open | `cd tools/desk && go test ./cmd/writeguard/ -run 'TestAmbientToken\|TestHookMentionsRefused' -count=1` | PASS |
| 2 | Core classification: trigger words anywhere, escapes decoded, trigger-free text allowed however nested | `cd deskcore && go test ./writepolicy/ -run 'TestAmbientForgeTokenClassify\|TestForgeANSICDecode\|TestForgeMentionsRefused\|TestForgeNoTriggerAllowed' -count=1` | PASS |
| 3 | Positive control: a matcher that never fires is caught | `cd tools/desk && go test ./cmd/writeguard/ -run 'TestWriteHookParity/production-mutations/ambient-token-unmatched' -count=1` | PASS (mutant caught) |
| 4 | Operator `!` input is untouched (paired control, manual; re-run after any harness change) | One session, hook armed, `DESK_LOOP` or `DESK_SESSION` set in the hook's environment. (a) The agent runs a control command through its Bash tool, e.g. `gh auth token >/dev/null`. (b) The operator types the identical command with the `!` prefix in the same session. | (a) refused with `ambient forge credential read`; (b) runs with no refusal. A refusal in (b) means the harness now routes operator input through PreToolUse: stop and re-decide the gate. |
| 5 | The match decides within a deadline on long inputs: wrapper chains, repeated ANSI-C spans, many heredoc operators, long runs of quoted spans, many substitutions, deep nesting and a megabyte of text, at the core and at the hook. The shared masking `Classify` runs first is not bounded while #4854 is open | `cd deskcore && go test ./writepolicy/ -run 'TestForgeWrapperChainLinear\|TestForgeScanWorkBounded' -count=1`; `cd tools/desk && go test ./cmd/writeguard/ -run 'TestAmbientTokenWrapperChain\|TestAmbientTokenScanDeadline' -count=1` | PASS |
| 6 | Shapes a shell lexer could misplace (heredoc delimiters, `((`, `$((`, `$[`, `${…}`, `name[…]`, substitutions, backquotes, process substitution, unclosed spans, quote forms) refused with a trigger word and allowed without, and the message idioms refused when they name one, at the core and at the hook | `cd deskcore && go test ./writepolicy/ -run 'TestForgeArithHeredoc\|TestForgeShiftSiblings\|TestUnmodeled\|TestForgeReviewShapes\|TestForgeIdiomOutcomes' -count=1`; `cd tools/desk && go test ./cmd/writeguard/ -run 'TestAmbientTokenArithHeredoc\|TestAmbientTokenSubstHeredoc\|TestHookUnmodeled\|TestHookReviewShapes\|TestHookIdiomOutcomes' -count=1` | PASS |
| 7 | One test per class the latest reviews found (word span, command prefix, dynamic arity, clobber operator, string run as a command, pass-through), each red on the earlier shell-model scan, at the core and at the hook | `cd deskcore && go test ./writepolicy/ -run 'TestForgeWordSpan\|TestForgeCommandPrefix\|TestForgeDynamicArity\|TestForgeClobberOperator\|TestForgeStringToCommand\|TestForgePassThrough' -count=1`; `cd tools/desk && go test ./cmd/writeguard/ -run 'TestHookReviewClasses' -count=1` | PASS |
| 8 | A backslash sequence read both ways: a line continuation a shell drops at the end of its input (the last body line of a quoted heredoc fed to it), and an escape decoding to a blank or a newline at a word's end or start, at the core and at the hook | `cd deskcore && go test ./writepolicy/ -run 'TestForgeWordBreak' -count=1`; `cd tools/desk && go test ./cmd/writeguard/ -run 'TestHookWordBreak' -count=1` | PASS |
| 9 | `gh` and `status` clear only as listed reads: those reads allowed, on their own or with the role mint and a command-scoped `GH_TOKEN`; computed words, gh aliases, other programs, flags off the closed list, anything but a literal field path for `--jq`, a quoted blank, a number that opens a file, an `unset` of `GH_CONFIG_DIR` or of a minted variable, and every literal `gh auth` form refused; a `--json` field list on a listed read, `status` included, allowed beside any other command (#8202), at the core and at the hook | `cd deskcore && go test ./writepolicy/ -run 'TestForgeStatusComputedForms\|TestForgeStatusAliasForms\|TestForgeStatusOtherCommands\|TestForgeStatusReadsAllowed\|TestForgeStatusKeepsAuthForms\|TestForgeStatusRetainedRefusals\|TestForgeStatusJqFieldPathsOnly\|TestForgeStatusQuotedBlank\|TestForgeStatusGhArgsClosed\|TestForgeStatusExpansionBesideRead\|TestForgeStatusQuotedSeparators\|TestForgeStatusBlankForms\|TestForgeStatusWebValueForms\|TestForgeStatusFilterNumbers\|TestForgeStatusClearedWordsSurviveExpansion\|TestForgeStatusFilterOperandQuotes\|TestForgeStatusWordsReadLikeTheShell\|TestForgeStatusClearedFiltersOpenNoFile\|TestForgeStatusClosedSets\|TestForgeStatusPrefixNeedsMint\|TestForgeStatusPrefixFormsRunTheMint\|TestForgeStatusGitDirReads\|TestForgeStatusUnsetNames\|TestForgeStatusDirUnsetNearMiss\|TestForgeStatusUnsetMinted\|TestForgeStatusFieldListCleared' -count=1`; `cd tools/desk && go test ./cmd/writeguard/ -run 'TestHookStatusReads\|TestHookStatusWordsReadLikeTheShell\|TestHookStatusGitDirUnset\|TestHookStatusUnsetMinted\|TestHookStatusFieldList' -count=1` | PASS |

### Cleared shapes

From July to December 2026 this rule and the filter rule below blocked about 3,100 calls
on one machine. About 40 ran a read of a stored login. The rest were searches and notes
that said "token", and gh reads made with the role's own token. A rule that is wrong 98
times in 100 teaches a session to work around it, so the guard now clears the shapes it
can show to be harmless and refuses the rest as before.

**Two designs were compared.**

- **Make the login unreachable, then relax.** Desk sessions would run with a gh
  configuration that holds no login. This does not hold on macOS. gh keeps the login in
  the keychain, and with an empty `GH_CONFIG_DIR` and no `GH_TOKEN` it still asks the
  keychain for the host's token (`ActiveToken` in gh's `internal/config`, read at 2.89.0;
  the same was found in #1145 and #1631). House cells keep the operator's gh configuration
  on purpose. The guard could confirm the condition only by asking the keychain on each
  call, and the honest answer there is that the login is reachable. Not chosen.
- **Clear a closed set of shapes.** Chosen. The guard decides from the call and from files
  it looks at itself, so it takes nothing on trust.

**How a call clears.** The match above runs first and is unchanged. Only a call it refuses
gets this far, so an ordinary call pays nothing. All of these must hold:

1. **The whole text is read** (`deskcore/writepolicy/shellstrict.go`). This is a
   recognizer for a small part of the shell that sh, dash, bash 3.2, bash 5 and zsh read
   alike. It does not skip what it does not know, which is how each earlier parser was
   tricked: one byte outside that part and the refusal stands. Backquotes, `$'…'`,
   arithmetic, `case`, functions, subshells, `&`, `>|`, arrays, brace and bracket
   expansion and stray backslashes are all outside it.
2. **No mention, even as data**, of gh (other than a gh command judged under 4), its
   configuration, `git credential`, the keychain, `oauth_token` or `$name auth`. So no
   text that spells a credential read clears by being quoted, echoed, commented out or
   written to a file.
3. **Every command is on a closed list** (`forgetools.go`) with arguments it admits:
   printing, searching, listing, copying and editing named files; `xargs` and
   `find -exec` of a reader, over names that `git ls-files`, `find` or a search with `-l`
   prints; `git` reads and `git add`, with no remote and no hook; `jq`, `awk` and `sed` programs that open no file
   and run nothing; a python program written out in the call that imports only listed
   modules and names each file it opens (`forgepython.go`); this repository's own forge
   verbs that never start gh. Long options are lists of what may stand, because GNU tools
   and git take any unambiguous start of an option's name. No file is written that git or
   python would take orders from, such as a `config` or a `.pth`. No command name is computed, and no argument has a value the
   text does not settle.
4. **Every gh command is an API command under the role's token**: `gh api`, or a listed
   pair such as `gh pr view`, with no other host named. `GH_TOKEN` must come from
   `$(cat …)` of the file `desktoken` printed, or of a token file named in the text, set
   on the command or exported before it on every path that reaches it.
5. **The guard has looked** (`cmd/writeguard/forgeobserve.go`). Each file is followed
   through its symlinks and must end outside the credential stores, and a directory that
   is searched must not contain one. The symlinks under a directory are looked at too, up
   to 20,000 entries or 0.4 seconds in all: one that leads to a store refuses. `diff`, `cp`,
   `mv`, `gofmt` and names handed to a reader open what such a link leads to, so for them
   the look must also be complete, with no relative link. `rg`, `grep -r` and `find` pass
   links by, so for them a look cut short is enough. A checkout git reads must not be the
   home directory or a partial clone, which fetches as it reads. A call that runs gh may
   not change or remove desktoken's own directory. A named token file must be one `desktoken` cached and
   must not be blank. Where the text would go on after a failed mint (`T=$(desktoken r);`),
   `desktoken` must have a usable token on disk for that role and account, with five minutes
   left; otherwise write `&&` or `|| exit` after the mint. No file in the current directory
   may take the place of a python module. gh must go to github.com, the host `GH_TOKEN`
   counts for: the checkout's remotes and the host names in gh's login file are looked at.

**Still refused, though harmless:** `for f in $(git diff --name-only)` and other loops over
names a command prints; `&>`; `{a,b}`; `$((…))`; `<(…)`; a script, `go test`, `make` or `node` beside one of the
words; `git commit -m "… token …"`, since a commit runs the repository's hooks (use
`-F <file>` in a call without the words); a note or a search that also names gh; text using
shell forms outside the recognizer. On Windows nothing clears.

**What a cleared call could still do.** The known limits, which hold just as well for a
call the match never refused:

- A listed name may not be the program it names, if `PATH`, an alias or a function was
  changed before the call. The same holds for the desk verbs, whose insides the guard
  takes from this repository's forge-CLI register (`tools/desk/internal/forgeban`).
- git runs the filters, text converters and monitors its configuration names.
- A file or link can change between the look and the run. In a very large directory a
  link that `rg` or `grep -r` would pass by may not be seen.
- A hard link to the login, or a copy of it under another name, is not recognized.
- A script file that reads the login inside is stopped here only when one of the words
  stands beside it. That was so before, and the other layers named under Coverage own it.

**Records.** Every block, by any rule of this hook, leaves one row in the audit ledger
(`tool: writeguard`, `verb: block`, `result: refused`, `detail: rule=<name>`) and, where
performance records are on, a performance row with the rule as its verb and `refused` as its
result. The hook itself still exits 0, since the harness reads its answer only then. A block
written on or just after an armed kill switch adds `after=disabled` to its detail, so the row
that says the switch was cleared is still written. No row holds any of the call. An allowed call writes no audit row. No write budget or breaker
counts these rows.

**Trying it on recorded calls.** The share of false alarms this removes is known only from
the calls a machine recorded; the shapes in `testdata/false-alarms.txt` were written for the
tests and show no share. `TestReplayRecordedCalls` judges recorded calls and runs none. It
needs the machine's own home and files, and writes no ledger row. Give it one JSON object
per line: the hook's `cwd`, `tool_name` and `tool_input`, with an `id`, an `expect` of
`refuse` or `allow` (or neither), and in `env` the session's `DESK_LOOP`:

```sh
cd tools/desk && WRITEGUARD_REPLAY=/path/calls.jsonl WRITEGUARD_REPLAY_OUT=/path/out.tsv \
  go test ./cmd/writeguard -run TestReplayRecordedCalls -count=1 -v
```

It prints counts and fails by id where `expect` does not hold. A worktree, file or token
that is gone since the call was made can turn a call that would have cleared into a refusal
marked `needs`.

| # | Verify | Method | Expected |
|---|---|---|---|
| 1 | Over 200 false alarms clear, and every shape from the earlier reviews, and over 350 aimed at the clearing itself, stay refused, bare, wrapped in the cleared shapes, or spliced into them at a random byte | `cd deskcore && go test ./writepolicy/ -run 'TestForgeFalseAlarmsClear\|TestForgeMustRefuse\|TestForgeWrapped\|TestForgeSpliced\|TestGhFilterWrapped\|TestForgeTricks\|TestForgeUncaught\|TestForgeNeeds' -count=1` | PASS |
| 2 | Real shells run cleared texts, chosen and random, with a decoy login and stub programs: gh never starts without the role's token, and the decoy is never printed | `cd deskcore && go test ./writepolicy/ -run 'TestForgeClearedInRealShells\|TestForgeRandomTexts' -count=1` | PASS |
| 3 | At the hook: links to the login and under searched directories, another configuration directory, checkouts, token files, mints, forge hosts, module names, deadlines and records | `cd tools/desk && go test ./cmd/writeguard/ -run 'TestHookClears\|TestHookKeeps\|TestHookFollows\|TestHookStore\|TestHookModule\|TestHookToken\|TestHookOther\|TestHookConfirms\|TestHookClearing\|TestHookRecords\|TestHookLinks\|TestDeepLinks\|TestHookGitReads\|TestReplay' -count=1`; `go test ./internal/deskkit -run TestBlockKeepsDisarmRow -count=1` | PASS |

## gh output filter check

In a desk session (the same two variables as above) a Bash call is refused when the
check finds in its text the word `gh` and a `--jq` or `-q` filter, written out in the
call, that reads beyond the JSON output. The list of what counts is in the code
(`deskcore/writepolicy/ghfilter.go`, `Classification.ReadsOutsideGhOutput`). Ordinary
selection and formatting filters keep working. The check runs on any gh command.

The reader tries to read the text as shell words the way those shells do. It tries to
take out the quotes and backslashes they remove and to step past redirections between
a flag and its value. Where the shells read a word differently, it tries to judge each
reading. These attempts do not always succeed, so text it gets wrong can still pass.

A string inside a filter is only taken as a string when the flag and the value are
plainly quoted. The reader tries to read again a quoted word that could hold a command,
and a substituted command. What the shell expands in a filter is not filter text. A
brace expansion it finds in a flag or a value is refused without being worked out.

Text the reader does not model can put it out of step with the shell. To recover, it
reads the text again, under a budget. A call that spends the budget is judged whole,
with no string taken as a string.

**Limit: this is not a complete control.** It reads against that list, which was
checked on gh 2.102.0 alone, and on `sh`, `dash`, `bash` and `zsh` with their usual
settings. These are out of scope:

- A read with no filter, and printing a variable with a plain shell command.
- Other commands in the call, and other gh flags.
- A flag, a filter or the gh word that the shell computes, decodes from an escape or
  matches against files, including one assembled from a variable.
- Words changed by the session's shell settings, aliases or functions from outside the call.
- Text the reader does not follow or reads wrongly, which can still hide a filter, even
  one written out in the call.

A finding stands unless the strict recognizer above can read the whole call and shows that
no gh filter in it names anything on the list (`ghfilterclear.go`). Then every gh command is
a listed one, its filters are read exactly, each other command either starts no program or
names nothing on the list, and gh is mentioned nowhere else. So `grep -q env` beside a gh
read, `now` in a file name, and two object filters in one call run. A filter that names one
of the words is refused as before, a key called `env` included.

Where that reading does not apply, the check reads words without parsing the shell or tying
a flag to its command. That has two costs. Some text that is not a gh filter is refused, and the refusal names the way
through. Some text the shell reads differently is silently missed, and nothing reports
that.

| # | Verify | Method | Expected |
|---|---|---|---|
| 1 | Core: refused and allowed rows, generated words checked against real shells, and work bounded on long inputs | `cd deskcore && go test ./writepolicy/ -run 'TestGhFilter' -count=1` | PASS |
| 2 | Hook: refused in a desk session, generated words, ordinary filters allowed, silent outside one | `cd tools/desk && go test ./cmd/writeguard/ -run 'TestHookGhFilter' -count=1` | PASS |
| 3 | Positive control: a matcher that never fires is caught | `cd tools/desk && go test ./cmd/writeguard/ -run 'TestWriteHookParity/production-mutations/gh-filter-unmatched' -count=1` | PASS (mutant caught) |

## Consumers and migration

| Consumer | Disposition / owner | Retirement proof |
|---|---|---|
| Existing `cmd/writeguard` and command-hook wiring | desktools-v2/66 extracts policy and retains binary/protocol | Old command-local decision functions removed; common fixtures exercise import and built binary |
| Target local harness adapter | graph-execution/22 consumes /66 directly | Actual adapter/library decisions and independent sandbox refusal remain required now that the legacy CLI parser work (desktools-v2/31) is withdrawn |
| CLI parsing of writeguard and other guards | Unchanged: the desktools-v2/31 parser port is withdrawn and writeguard keeps its current parser | The hook adapter reaches the same evaluator; other guards retain their own meanings |
| Managed launch, tool hooks and host/container path mapping | managed workspace harness integration | Admitted allocation flows to hook and sandbox; missing/stale/foreign context refuses before launch/write; legacy hook integration still works |
| Other actual duplicate write-isolation evaluators | /66 discovers and records each site; migrate bounded sites there or route a named follow-up | Source-bound census with no unowned site or competing policy; calling an allocator alone does not require a writepolicy import |
| Statusgen checkout/audit lifecycle | shared workspace-library migration | Uses the workspace owner, not a blanket import of write policy; only a discovered duplicate evaluator adds a migration obligation |
| Push, credential, scratch, process and retirement guards | Out of scope: independent semantic/trust boundaries | Existing tests and enforcement remain; no blanket consolidation |

The implementation census includes current and planned consumers, source/query
revisions, exclusions, adapter owner and retirement condition. It lives at the
`docs/write-policy-consumers.md`; it is a checked inventory of sites, not
another semantic-owner registry. Public census/contracts contain neutral source
locators only. Coordinated consumers require exact producer API/profile versions;
installed hook/pin activation follows separate adopter review.

## Acceptance and quality

Preserve the existing source-bound regression cases, including false positives and
known coverage limits. Use independent expected outcomes, then compare the direct
library and real built hook on identical observations: shared write denied, owned
worktree allowed, symlink/ancestor escape, leading cd, literal/heredoc text, unresolved
shell target, shared exemption, sentinel write and configured-callout failure.
Exercise POSIX and supported Windows semantics; unsupported native observations
remain unknown. Record path/Git/callout invocation counts and elapsed time for the
same fixture workload before/after; no performance saving or new budget is invented.

Core tests run without filesystem/environment/clock access. Boundary checks inspect
transitive imports and effect calls with a planted I/O helper as a negative control;
behavioral fixtures also prove explicit observations determine the answer. A separate
external-module consumer builds with `GOWORK=off`; library/hook/version fixtures
must fail on a skipped deny, callout clearing a deny, sentinel exemption reordering,
missing managed binding or a duplicate local evaluator. Qualify actual release
contents and supported sandbox integrations before activating managed consumers.
