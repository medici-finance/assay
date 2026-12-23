---
description: Show the inbox, look up one issue with --show, or deliver only actionable changes with --changes. Use --walk for a decision, --html for a page, and --flow for the pipeline.
argument-hint: "[--show owner/repo#issue | --changes [--consumer NAME] [--remind-after DURATION | --ack RECEIPT] | --walk [--item K] [--screened] | --html OUT.html | --flow [--html OUT.html]] [--no-screen] [owner/repo ...]"
---

# assay:inbox

The inbox reads the configured repositories. The manual table lists escalations in urgency and age order. Recurring notifications report changes to human-owned actions, including verification gates.

The Go `deskinbox` binary runs on Windows and Unix. Use it for the plain table, flow, delivery and named lookups. For a screened walk or HTML page, `../scripts/assay-inbox.sh` classifies the full queue and numbers only genuine decisions. Where the shell renderer cannot run, `deskinbox walk` and `deskinbox html` present the unscreened queue. The Go and shell renderers share the ordering and flow model.

The command leaves forge issues unchanged. `--changes` keeps receipts in local desk state. Shell issue discovery requires a loop identity or explicit `ASSAY_INBOX_READER=legacy` selection as described below.

## What it queries

The manual decision queue includes four escalation labels. `needs-decision` is created and owned by the escalation
contract; the other three are stock GitHub labels this inbox folds in alongside it:

- `urgent`
- `needs-decision`
- `question`
- `help wanted`

An issue carrying more than one of these is shown once, ranked by the most urgent label it
carries. Each row prints label, repo, `#number`, title, age, and the issue URL.

## Deliver changed human actions

Use `--changes` on recurring notification checks. A successful empty poll sends no message. A manual request for the whole queue uses the table, walk or HTML modes below.

1. Poll using a stable consumer name for the destination and its configured repositories. The launcher prints one JSON batch when it has events or `could_not_check` entries. Show each `could_not_check` entry as not verified, with its owner and act. A nonzero exit means no repository could be read. Keep the receipt pending and handle the diagnostic on the desk.
2. Read each event in order. A `withdrawn` event cancels the earlier instruction for that ID. For `ready`, `changed` or `reminder`, run `--show 'owner/repo#issue'` with the event's stable ID before presenting the act. Use the returned human-owned, ready act, its evidence, and the desk's verification. If the live act or its evidence differs from the event, the owner changes, or lookup fails, withhold the act and refresh the batch. Keep preparation and verification with their owners.
3. Deliver the entire batch to its destination. Use the receipt as a delivery idempotency key when the destination supports one. If presenting one decision at a time, keep the batch pending until every event has been presented or a fresh poll supersedes it. The act being delivered and the human carrying it out are separate events.
4. After the destination confirms successful delivery of the **entire original batch**, acknowledge its receipt with the same consumer and repo set. In conversation, match every event in that receipt, including withdrawals, to messages already visible in that conversation. A locally rendered draft, attempted send, partial send or timeout leaves the batch pending. Retry on the next poll without asking the human for a receipt. If acknowledgement refuses a superseded receipt, poll again and process the current events.

```sh
bash "${CLAUDE_PLUGIN_ROOT}/scripts/assay-inbox.sh" --changes --consumer team-inbox example-org/app
bash "${CLAUDE_PLUGIN_ROOT}/scripts/assay-inbox.sh" --show 'example-org/app#42'
# After confirmed delivery, using the exact receipt from the poll above:
bash "${CLAUDE_PLUGIN_ROOT}/scripts/assay-inbox.sh" --changes --consumer team-inbox --ack "$receipt" example-org/app
```

The launcher defaults to consumer `assay-inbox` for interactive use. Give each scheduled destination its own stable name, reuse its repo set on retries, and enable reminders only when the caller has a reminder policy. On a system without Bash or jq, use the native forms `deskinbox changes --consumer NAME [repos...]`, `deskinbox show 'owner/repo#issue'` and `deskinbox changes --consumer NAME --ack RECEIPT [repos...]`. Native polling returns a JSON object even for an empty `events` array. Suppress the notification for that result unless it carries `could_not_check`. Surface every `could_not_check` entry (its ID, owner and the act that clears it) as not verified, never as ready; `deskinbox changes` exits 6 only when no repository could be read, so one unverifiable issue or repository arrives as such an entry beside the verified events. A batch with no events needs no acknowledgement. On an older installation without `changes`, surface a newly actionable gate once through the project's escalation channel and keep the open item as its record. Use the existing authorized reader and screens. A failed typed read or rejected receipt leaves the batch pending. The full-queue modes remain available for an explicit manual request.

## Four renderings of one queue (plus the flow model)

The ordering and the item format are computed ONCE and rendered the same way everywhere, so
the table, the walk and the page can never disagree about what is waiting or which item is
first — and the flow model is likewise computed ONCE for its own two renderings.

| Mode | What it does | Renderer |
|---|---|---|
| *(none)* | The terminal table — one row per item. The oracle's table adds a `class` column (it hides nothing); `deskinbox`'s has none. | `deskinbox` (or `assay-inbox.sh` for the class column) |
| `--walk` | Prints **one** GENUINE item in the five-part decision format: `<repo>#<N> — question k of n`, then **Context** (3–6 lines: what it is, why it is blocked on a human, what it unblocks, the evidence links), **Options** (lettered, recommended default first and labelled, at most four), **Reply shape** (what a one-word answer must contain, plus a `command:` line — the copy-pasteable, fail-closed ruling command for the recommended option where a trusted author's issue visibly states its ruling phrase, else `not derivable — desk to fill`; `deskinbox` reads no roster and always prints the latter), **Verification** (what the desk checks after the act, and what it moves to next). Prints the first genuine item, then the screen's tail line. | `assay-inbox.sh --walk` (`deskinbox walk` only where the oracle cannot run — unscreened, every item) |
| `--item K` | With `--walk`, and implying it: print the **K**th GENUINE item (1-based) instead of the first. Out of range (against the genuine count) is an error — never a silent empty. Under `deskinbox walk --item K`, `K` counts the whole queue instead, so it can name a different item. | `assay-inbox.sh --walk --item K` |
| `--screened` | With `--walk`: instead of one item, prints every item **the screen classified out** — repo#number, class, and the evidence — never a standalone mode. | `assay-inbox.sh --walk --screened` |
| `--html OUT.html` | Writes the whole queue to `OUT.html` as cards in that same five-part format, followed by the **Flow** section below. One self-contained file: inline CSS, no scripts, no external assets, light/dark via `prefers-color-scheme`. The only URLs on the page are the issue links. No server. The oracle's cards each carry a `Class:` line (it hides nothing); `deskinbox html`'s have none. | `assay-inbox.sh --html` (`deskinbox html OUT.html` only where the oracle cannot run — the `--no-screen` page) |
| `--flow` | A different question — *how is the system performing*. Prints the pipeline flow model as a terminal table and exits. See "The Flow page" below. | `deskinbox flow` (or `assay-inbox.sh --flow`) |
| `--flow --html OUT.html` | The same model as a left-to-right inline-SVG stage diagram, that section alone. | `deskinbox flow --html OUT.html` (or `assay-inbox.sh --flow --html`) |

**CLI shape note.** `deskinbox` spells these as SUBCOMMANDS (`walk`, `html OUT.html`, `flow`),
not the oracle's own `--walk`/`--html OUT.html`/`--flow` flags — `deskinbox`'s own `-h`/`--help`
is the authoritative usage text; `tools/desk/cmd/deskinbox/testdata/spec.md` records why.

`--walk` (and `deskinbox walk`) is **non-interactive by design**: it prints one item and
exits, never prompts, never blocks on a tty. The turn-taking — ask one, wait, record the ruling, ask the next — belongs to
the [`assay:ask-decision`](../skills/ask-decision/SKILL.md) skill. A subsequent lookup for a known issue uses its stable ID with `--show`, since queue positions can move. Keeping the loop out of the command is what lets an agent, a
human at a prompt, and a CI job all use the same renderer.

`--walk` and `--html` are alternative renderings of the decision queue; the oracle refuses
both together on the same invocation rather than silently resolving to one, and under
`deskinbox` the two are simply different subcommands, so the question does not arise.

**The screen.** `--walk` (bash oracle) classifies every item first and puts only a
*genuine* decision to the driver — an already-ruled, no-fork, or reversible-default item is
never asked, only counted in a tail line under the question (`--screened` lists them in
full); see the [`assay:ask-decision`](../skills/ask-decision/SKILL.md) skill for the four
classes and what the desk does with each. A class is entered only on evidence from a
trusted identity: `already-ruled` needs the **ratifying identity's** own unedited ruling
after the newest ask, and `no-fork` / `reversible-default` read the issue body only when its
author is a trusted roster human or App. The risk veto that blocks both (a `class:` line or a
one-way term) reads the body and every comment by a trusted author or roster App. The roster is read from the environment
(`ASSAY_BLESS_LOGIN`, `ASSAY_TRUSTED_LOGINS`, `ASSAY_TRUSTED_BOT_SLUGS`,
`ASSAY_HUMAN_LOGIN_MAP`), else from the owner-only
`${ASSAY_CONFIG_HOME:-~/.config/assay}/roster.env` the desk tools read — never from the
current directory. With no roster, no class is entered and the walk prints a NOTICE saying
which classes were switched off. `--no-screen` turns the screen off, one flag back to showing
every item exactly as before the screen existed.

### Where Context and Options come from

The oracle reads each issue's **author, body and comments** with one `gh issue view` per
queued item — in the table, `--walk` and `--html` alike, because the screen must read an item
to classify it (so a failed detail fetch makes any of them exit `2`). `--no-screen` restores
the old cost: no such call in the table, one in `--walk`. `deskinbox walk` and `deskinbox html`
read each issue's **body and latest desk/bot comment** (one extra detail fetch per rendered
item; the `deskinbox` table makes no such call). From what either reads it lifts:

- **Context** from a `## Context` / `## Situation` / `## Ask` / `## Summary` / `## Problem`
  section, else the body's opening prose — plus the escalation label it is blocked on, an
  `Unblocks:`/`Depends:` line if the issue states one, the latest desk note, and a gate line
  carrying the labels, the age and the URL.
- **Options** from a `## Options` section's lettered or numbered lines; at most four are
  shown. When exactly one `(recommended)` marker appears across them, its option is promoted
  to **A** and labelled; with none, or more than one, no option is labelled and the source
  order stands. The marker is the token `(recommended)` in any case, after a space (or
  opening the text) and before a space, the end, or one of `.,;:!?`, so `(recommended).` counts
  but "recommendation", `(not recommended)` and `— recommended` do not. Text inside an HTML
  comment is never read.

Neither is invented. An issue that states no options renders
`options not yet stated — desk to fill`, and the Reply shape degrades from "reply with one
letter" to "reply with the ruling in one line" — the desk is expected to fill the options in
before putting the question.

An issue carrying a brief's `<!-- decision-gate: … -->` marker takes a ruling only with its
`Ruling-Subject:` line, so there the Reply shape asks for both lines of the issue's "How to
reply" block instead of a letter, and the oracle's `command:` posts those two lines, copied from
the issue. An issue that prints no usable pair (filed before the line was printed, a pair for
another brief or outside its fenced block, or a second subject line) says so, names the brief, and gives the desk command that prints the reply; no line is guessed.
The pair is offered only while the brief, read from the default branch of the issue's repository,
still declares the version the line names. When the brief has moved to another version, or its
version could not be read, the Reply shape says not to use the printed reply and `command:` is
not derivable.

An issue whose body could not be read renders
`could-not-check: … the item is UNREAD, not empty` and the run exits non-zero (`deskinbox`:
unverifiable `6`; the oracle: `2`).

## The Flow page — where is the system stuck

`flow` answers the question the decision queue does not: *how is the system performing?* It
is the read to take **before** asking the driver anything, because it says whether the
question in front of them is the constraint or a symptom of one three stages upstream.

It is **derived, not probed.** Every number comes from a JSON emitter that already exists;
this command runs those readers and arranges what they say. It opens no new source, parses no
`STATUS.md`, and reaches nothing over the network that the readers do not reach themselves.

### The stages

| Stage | What it holds | Where the count comes from |
|---|---|---|
| `intake` | the raw-intake front door, untriaged | `statusgen --intake-debt --json` (`.untriaged`) |
| `todo` | authored, not started | `statusgen --bottleneck --json` (`todo` WIP) |
| `in-progress` | dispatched, being worked | `statusgen --bottleneck --json` (`in-progress` WIP) |
| `review` | open PRs with no reviewer verdict at the current head | `deskboard throughput --json` (review depth) |
| `implemented` | merged, awaiting a verifier | `statusgen --bottleneck --json` (`implemented` WIP) |
| `verified` | verified, awaiting the done flip | `statusgen --bottleneck --json` (`verified` WIP) |
| `done` | exited the pipeline | `statusgen --bottleneck --json` (`done` WIP) |

`review` is the **forge lane** that runs alongside `in-progress`: a brief is in-progress while
its PR is open and reaches `implemented` when that PR merges. It sits between them for that
reason, and it is the one stage with no board status behind it.

**COUNT and QUEUE are different numbers, and both are shown.** COUNT is the board's WIP for
the stage. QUEUE is the depth the owning loop actually dispatches from — for `todo` that is
the *eligible, unclaimed* subset, not the whole column. The ratio is QUEUE/SLOTS, because that
is the ratio `deskboard throughput` defines and the one a "should this desk widen?" decision
turns on. SLOTS are the loop's resolved pool **capacity**, not a live count of working agents.

**The bottleneck** is `deskboard throughput`'s: the largest queue/slots ratio among the stages
it read, translated into the stage names above (its `verify` is this model's `implemented`).
The dwell-weighted Theory-of-Constraints constraint (`statusgen --bottleneck`'s WIP × dwell)
is reported *beside* it, not instead of it — they answer different questions and can disagree.

**Flow for the window** is arrivals into the pipeline and completions out of it, from
`statusgen --net-flow --json`. The steps *between* stages are `could-not-check`: no reader in
the tree emits per-stage transition counts for a window, and a delta inferred from two board
reads would be a measurement this system does not take. Those arrows are drawn dashed.

### Honesty rules

- **Every number carries its source** — the emitter that produced it and the board sha it was
  read at.
- **A stage whose reader could not be read renders `could-not-check`, never `0`.** A `0` reads
  as *drained*, which is the opposite of *unread*. The reader's own diagnostic is carried onto
  the render and onto stderr, and `flow` exits unverifiable (`6`).
- **A fleet count summed over cells that were not all read is flagged `AT LEAST`**, never
  printed as a total.
- **The diagram renders authored status.** The board lints consistency between status cells,
  Evidence and PRs; it does not measure whether the work is done. The page says so in one line.

### Cells

A cell is one statusgen root — a checkout carrying `docs/streams`. Resolution order:

1. `--root PATH` (repeatable) — each path is one cell.
2. `./.assay/cells.txt` — one cell per line as `NAME PATH` (or a bare `PATH`); blank lines and
   `#`-comments ignored. This is the inbox's flat mirror of `cells.yaml`'s `name` /
   `streams_root` pairs, exactly as `.assay/repos.txt` is its flat mirror of the repo roster.
3. `.` — the current directory, as a single cell.

The fleet row is always printed. Per-cell row blocks appear only when more than one cell
resolves — with one cell they would repeat the fleet row verbatim. Pool width is resolved
fleet-wide, so SLOTS appear on the fleet row only; per-cell rows say so rather than repeating
a number that does not describe them.

`--since YYYY-MM-DD` sets the flow window (default: the reader's own).

### If a reader is missing or too old

`statusgen` and `deskboard` are looked up on `PATH` (override with `ASSAY_STATUSGEN` /
`ASSAY_DESKBOARD`; under `deskinbox` an override must still name a `statusgen` / `deskboard`
binary — it picks which build runs, never a different program, and anything else is refused). A binary that predates one of these flags refuses it, and that refusal
becomes a `could-not-check` stage carrying the binary's own message — for example
`flag provided but not defined: -net-flow`. That is the expected reading against a pinned
build older than the flag, and it is reported as itself rather than as an empty queue.

## Shell discovery identity

The shell renderer defaults to `ASSAY_INBOX_READER=auto`, which requires a nonempty
`DESK_LOOP` before any issue-discovery probe or read. A human terminal can explicitly
select `ASSAY_INBOX_READER=legacy` for ambient `gh` discovery. `ASSAY_DESKINBOX` names
the typed producer. Missing auto identity exits 6 before reading; it is an unavailable
queue, not an empty one. Do not set a desk identity merely to bypass this requirement.
Flow-only shell modes read no issues and require neither identity nor reader selection.

## A failed query is never shown as an empty inbox

The run always ends with a summary line — `deskinbox: N item(s) across M repo(s)` (in `flow`,
`deskinbox: flow across N cell(s)`; the oracle's is `assay-inbox: N item(s) across M
repo(s)`) — so "nothing is waiting" is *positively* stated rather than inferred from silence.
If any read fails (expired token, missing repo, rate limit, a stale `statusgen`/`deskboard`),
the renderer prints the failure's own diagnostic to stderr, marks the summary INCOMPLETE, and
exits non-zero.

**`deskinbox` uses the shared desk-tools exit-code taxonomy across every mode** — 0 ok, 5
refused (bad arguments/preconditions), 6 unverifiable (a read failed — output, if any, is
partial). The shell launcher keeps its older codes for manual modes. Delivery modes use the typed producer’s codes.

| Exit | Meaning | `deskinbox` | `assay-inbox.sh` |
|---|---|---|---|
| ok | every read succeeded — the output is complete | `0` | `0` |
| refused / precondition | no repos/cells resolvable, or bad arguments (unknown flag, non-numeric or out-of-range `--item`, a malformed `--since`, `html` with no output path; for the oracle also `gh`/`jq` missing, or `--walk` together with `--html` or with `--flow`) | `5` | `1` manual, `5` for `--changes` or `--show` |
| unverifiable / partial | one or more reads FAILED — the output is **partial**, see stderr. In `--walk`/`--html` this includes an issue whose body could not be read: it is rendered as `could-not-check`, never as an item with nothing to say. In `--flow`/`--flow --html` it includes any flow reader that could not be read | `6` | `2` manual, producer code for delivery |
| delivery capability or invalid batch | Required verb unavailable or invalid poll output. The launcher suppresses partial batches and preserves a failing producer’s exit code and stderr. | n/a | `6` for unavailable capability or invalid batch |
| unavailable auto discovery | no nonempty loop identity; no queue read attempted; explicitly select `ASSAY_INBOX_READER=legacy` for an ambient read | n/a | `6` |

A blind Flow section on the `--html` page does **not** redden that run. The exit code of the
decision modes is a statement about the *decision queue* — a caller checking it is asking
whether it saw all the decisions — so a stale `statusgen` is reported in the summary line and
on the page instead. Where the flow *is* the output (`--flow`), a blind reader exits
unverifiable (`deskinbox`: `6`; the oracle: `2`).

Per-repo-per-label fetch cap is `ASSAY_INBOX_LIMIT` (default 500) for the bash oracle;
`deskinbox` reads each repo's open issues once (see `tools/desk/cmd/deskinbox/testdata/spec.md`
for the two mechanisms' truncation-threshold divergence, which needs a repo with several
thousand open issues to matter).

## Repo resolution (in order)

1. **Arguments** — pass one or more `owner/repo` pairs: `/assay:inbox owner/repo1 owner/repo2`.
2. **`./.assay/repos.txt`** — if no arguments are given and this file exists in the current
   directory, it is read as a flat newline-delimited list of `owner/repo` (blank lines and
   `#`-comments ignored). This is the inbox's repo config — a flat list, nothing more.
3. **Origin default** — if neither of the above applies, the command falls back to the
   current repo's `origin` git remote.

## Usage

```
/assay:inbox                          # uses .assay/repos.txt, else origin
/assay:inbox example-org/app example-org/service   # one or more repos
/assay:inbox --changes --consumer team-inbox example-org/app  # quiet recurring delivery
/assay:inbox --show example-org/app#42  # live action for this exact issue
/assay:inbox --walk                   # ask me about the first decision
/assay:inbox --walk --item 3          # ask me about the third GENUINE decision
/assay:inbox --walk --screened        # what did the screen classify out, and why?
/assay:inbox --no-screen              # the screen misjudged — show everything, as before
/assay:inbox --html ~/inbox.html      # write the whole queue as a page
/assay:inbox --flow                   # where is the pipeline stuck?
/assay:inbox --flow --root ../app --root ../service   # two cells, plus the fleet total
/assay:inbox --flow --html ~/flow.html                # the stage diagram as a page
```

(The slash command accepts the `--walk`/`--html`/`--flow` spelling above; step 2 below says
which renderer runs each, and translates the ones `deskinbox` runs into its subcommand form.)

## Instructions for the agent running this command

1. Before running **any mode**, parse `$ARGUMENTS` as data. Validate every repository against `^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`. For `--show`, require that repository followed by `#` and a positive decimal issue number (`[1-9][0-9]*`). For `--consumer` and `--ack`, require a token matching `^[A-Za-z0-9][A-Za-z0-9._-]*$`. Use the configured Go duration for `--remind-after`. Refuse malformed values and unknown options with a reason. Pass each validated value as its own quoted argument or argv element. Never interpolate the raw argument string into shell source or expand a bare unquoted `$ARGUMENTS`.
2. For `--changes` or `--show`, follow the delivery instructions above. On explicitly requested `--show`, report the named issue's current status and owner. For manual modes, select the renderer below.

   **Table (no flags) and `--flow`** run the `deskinbox` verb directly (it is a compiled
   binary, not a script — no `bash` wrapper), translating `$ARGUMENTS`' own `--flow` spelling
   into the subcommand form:
   ```
   deskinbox "owner/repo1" "owner/repo2"                      # table (no flags)
   deskinbox flow --root ../app --root ../service              # --flow --root ... --root ...
   deskinbox flow --html "$HOME/flow.html" --root ../app        # --flow --html OUT.html --root ...
   ```
   If `deskinbox` is not on `PATH` (an adopter who has not yet acquired the desk-tools
   build carrying it), run the bash oracle with its own flag spelling instead and say you
   are doing so.

   **`--walk`/`--item K`, `--screened`, `--no-screen` and `--html`** run the bash oracle — it
   screens the whole walk or page:
   ```
   bash "${CLAUDE_PLUGIN_ROOT}/scripts/assay-inbox.sh" --walk --item 2 "owner/repo1"
   bash "${CLAUDE_PLUGIN_ROOT}/scripts/assay-inbox.sh" --walk --screened "owner/repo1"
   bash "${CLAUDE_PLUGIN_ROOT}/scripts/assay-inbox.sh" --html "$HOME/inbox.html" "owner/repo1"
   bash "${CLAUDE_PLUGIN_ROOT}/scripts/assay-inbox.sh" --flow --root ../app   # deskinbox-less fallback
   ```
   Only where the oracle cannot run (no `bash`/`jq`), fall back to `deskinbox walk --item K`
   or `deskinbox html OUT.html` and say so: both present every item unscreened (the page is
   the oracle's `--no-screen` page, with no class line) and `walk` numbers the whole queue, so
   the `ask-decision` skill's two floors become manual checks for that walk.
   (`CLAUDE_PLUGIN_ROOT` resolves to this plugin's installed root; if unset, resolve the
   script relative to this command file's own `../scripts/assay-inbox.sh`.)
3. Print the renderer's table output verbatim to the user — do not summarize away rows, do
   not edit, close, or comment on any issue found. If it errors (missing auth, no repos
   resolvable), surface the error message as-is; do not guess at issue state.
4. **Check the exit code** — the meaning depends on which binary ran (`deskinbox` vs the
   bash oracle fallback; see the exit-code table above). A non-zero exit means the inbox you
   are looking at is incomplete or absent — say so plainly and relay the stderr diagnostic.
   Never report "nothing is waiting" on a non-zero exit; that is the failure mode this
   command exists to avoid.
5. **In `walk`, print the item and STOP.** Ask that one question and wait for the answer;
   do not run `--item 2` in the same turn, and do not act on the recommended default in place
   of an answer. When the answer comes back, record it on the issue as a **relay** and move
   the escalation label before presenting the next item — the
   [`assay:ask-decision`](../skills/ask-decision/SKILL.md) skill holds that contract, the
   relay wording, and the verification step. This command only renders.
6. **In `html`, report the path you wrote and the item count**, and hand the file over. Do
   not paste the page's markup into the conversation.
7. **In `flow`, print the table verbatim and read the bottleneck line.** Do not summarize
   away the `could-not-check` rows — an unread stage is the one thing the reader most needs to
   see, and it is exactly what a summary drops. If the run exits unverifiable, say which
   readers were blind before quoting any number from the rest.
