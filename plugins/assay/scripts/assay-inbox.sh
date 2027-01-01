#!/usr/bin/env bash
# assay-inbox.sh — the "inbox": a derived gh query, not a stored roll-up.
#
# Queries open issues across the configured repos for the escalation-contract
# labels, merges the results, sorts urgency-then-age, and renders them in one of three
# forms — all three off ONE ordering and ONE format builder, so they cannot drift:
#
#   (default)          the terminal table (one row per item)
#   --walk [--item k]  ONE item in the five-part decision format (see below)
#   --html <out>       the whole queue as cards in that same format, one self-contained file
#
# And ONE further rendering, of a different question — "how is the system performing":
#
#   --flow             the pipeline FLOW model as a terminal table
#   --flow --html <o>  the same model as a left-to-right inline-SVG stage diagram
#
# The flow model is DERIVED, never probed: every number comes from a JSON emitter that
# already exists (`statusgen --bottleneck/--intake-debt/--net-flow --json`, `deskboard
# throughput --json`). This script runs those readers and arranges their output; it opens no
# new source, parses no STATUS.md, and reaches no cluster. A reader that fails leaves its
# stage `could-not-check` — never 0. See "the flow model" below.
#
# The five-part format is the `ask-decision` skill's contract
# (`../skills/ask-decision/SKILL.md`): Header / Context / Options / Reply shape / Verification.
# This script RENDERS it; the skill drives the turn-taking, records the ruling, and moves the
# label. `--walk` is deliberately NON-interactive — it prints one item and exits, so the agent
# holding the conversation owns the turn boundary and nothing here ever blocks on a tty.
#
# Read-only: shells `gh issue list`, and `gh issue view` once per queued item for the author,
# body and comments that Context/Options and the screen are derived from (the table, --walk
# and --html all classify; `--no-screen` restores the old cost — no detail call in the
# table, one in --walk). Never writes to any issue.
# Terminal-agnostic — works with plain git + gh + any terminal.
#
# Repo resolution order:
#   1. repo args on the command line (owner/name ...)
#   2. ./.assay/repos.txt (one owner/name per line; blank lines and #-comments ignored)
#   3. the current repo's `origin` remote, parsed to owner/name
#
# Exit codes (a queue tool that cannot distinguish "nothing waiting" from "the query
# died" is worse than no tool at all — a review found this early on):
#   0  every query succeeded (the printed table is complete)
#   1  manual modes: gh/jq missing, bad arguments, or no repos resolvable
#   2  at least one gh query FAILED; the table, if any, is PARTIAL
#   5  --changes/--show refused an argument or a producer precondition
#   6  delivery capability unavailable, invalid batch, or unavailable discovery identity
# A producer failure under --changes/--show retains its code and diagnostic.
#
# PORTABILITY: bash 3.2 (stock /bin/bash on macOS) is a supported target — the brief's
# premise is "plain git + gh + any terminal". No bash-4-only builtins (mapfile/readarray,
# associative arrays, ${var^^}). assay-inbox.test.sh pins this.
set -euo pipefail

# The four escalation label tokens this inbox folds into one view.
#
# PROVENANCE, precisely (an earlier review left this unchecked; diffed since):
# the escalation contract creates and owns exactly ONE of these — `needs-decision`, whose
# spelling matches it verbatim. The other three are stock GitHub labels folded into the same
# inbox; the contract does not define them, so do not "re-sync" them against it and find them
# missing.
#
# These are the interface seam — keep `needs-decision` in exact sync with the escalation
# contract; do not add/reorder the set without re-reading that contract.
LABELS=("urgent" "needs-decision" "question" "help wanted")

# `gh issue list` defaults to --limit 30 and keeps the THIRTY NEWEST, discarding everything
# older. This tool's whole ordering is oldest-first-within-rank, so the default cap discards
# precisely the items it exists to surface (caught in review). Query well
# above any realistic per-label ceiling, and shout if we ever hit it.
LIMIT="${ASSAY_INBOX_LIMIT:-500}"

usage() {
  cat <<'EOF'
Usage: assay-inbox.sh [--walk [--item K] [--screened] | --html OUT.html] [--no-screen] [owner/repo ...]
       assay-inbox.sh --flow [--html OUT.html] [--root PATH ...] [--since YYYY-MM-DD]
       assay-inbox.sh --show owner/repo#issue
       assay-inbox.sh --changes [--consumer NAME] [--remind-after DURATION | --ack RECEIPT] [owner/repo ...]

Prints open issues across the given repos (or ./.assay/repos.txt, or the current repo's
origin remote) carrying any of the escalation-contract labels: urgent, needs-decision,
question, help wanted. Sorted urgency-then-age (most urgent, then oldest, first).

Delivery modes require a deskinbox build with the named verb:
  --show ID         look up the live owner, act, and evidence by stable issue ID.
  --changes         emit one JSON batch, or nothing when the poll found no events and
                    nothing it could not check. Surface each could_not_check entry (ID,
                    owner, act; also on stderr) to the reader: those items were not
                    verified and are held, never offered as ready. The local cursor
                    belongs to --consumer (default: assay-inbox) and the repository set.
                    Use --ack only after the destination confirmed the entire batch; a
                    batch with no events needs no --ack. A failed delivery replays on
                    the next poll.

Modes (the first three share one ordering and one format builder):
  (none)            the terminal table — one row per item. Carries a `class` column
                    (screen off with --no-screen) — see "The screen" below.
  --walk            print ONE item in the five-part decision format: Header / Context /
                    Options / Reply shape / Verification. Prints item 1 and exits. Only
                    GENUINE items (see "The screen" below) are ever printed this way;
                    "question k of n" counts genuine items only.
  --item K          with --walk (and implying it): print the Kth GENUINE item instead of
                    the first. 1-based; out of range is an error, never a silent empty.
  --screened        with --walk: instead of one item, print the full list of items this
                    run screened OUT — repo#number, class, and the evidence that put it
                    there. Nothing is ever dropped; this is how the whole list is seen.
  --html OUT.html   write the whole queue to OUT.html as cards in that same format —
                    one self-contained file: inline CSS, no scripts, no external assets,
                    light/dark via prefers-color-scheme. The only URLs are the issue links.
                    The page also carries the Flow section described below. --html hides
                    nothing — every item is a card, each one carrying its class.
  --no-screen       turn the screen off: every item is presented (or listed) exactly as
                    it was before the screen existed — no class column, no tail line, no
                    --screened list. One flag back to the old behaviour if the screen
                    misjudges.

The screen — --walk puts only GENUINE decisions to the driver. Every item is classified
first: already-ruled (the ratifying identity's own unedited ruling after the newest ask) /
no-fork (a trusted author's one-option issue) / reversible-default (a trusted author's item
already proceeding behind a still-held gate) / genuine; only "genuine" is ever asked. The
other three classes are never silently dropped: --walk prints one tail line of counts after
every question ("screened: a already-ruled · b no-fork · c reversible-default — run with
--screened to list them"), --screened lists them in full, and the table/--html renderings
show every item's class and hide nothing. An item this tool cannot read, or cannot classify
(no roster: ASSAY_BLESS_LOGIN / ASSAY_TRUSTED_LOGINS / ASSAY_TRUSTED_BOT_SLUGS /
ASSAY_HUMAN_LOGIN_MAP, from the environment or the owner-only
${ASSAY_CONFIG_HOME:-~/.config/assay}/roster.env), is always treated as genuine — screening
only ever happens on POSITIVE evidence from a trusted identity.
  --flow            print the pipeline FLOW model as a terminal table and exit: per stage,
                    the count now, the loop's own queue depth against its pool slots, the
                    ratio, the dwell, and the bottleneck. Fleet total always; one row block
                    per cell when more than one cell resolves.
  --flow --html O   write that model to O as a left-to-right inline-SVG stage diagram —
                    the flow section ALONE, same file rules as above.

Cell (statusgen root) resolution for --flow, in order:
  1. --root PATH        repeatable; each path is one cell.
  2. ./.assay/cells.txt one cell per line as `NAME<space or tab>PATH` (or just PATH).
                        Blank lines and #-comments ignored. This is the inbox's flat mirror
                        of cells.yaml's name/streams_root pairs, exactly as .assay/repos.txt
                        is its flat mirror of the repo roster.
  3. `.`                the current directory, as a single cell.

--walk is NON-interactive by design: it never prompts and never blocks on a tty. The
turn-taking (one decision per turn, record the ruling, move to the next) belongs to the
`ask-decision` skill, which shells this with an incrementing --item.

Read-only — this never writes to any issue, and --flow writes no file but OUT.html.

Environment:
  ASSAY_INBOX_READER  auto (default), typed or legacy for issue discovery. Auto requires
                     a nonempty DESK_LOOP before probing. For an ambient terminal read,
                     explicitly set ASSAY_INBOX_READER=legacy. Flow modes do no discovery.
  ASSAY_DESKINBOX     typed inbox binary (default: deskinbox on PATH).
  ASSAY_INBOX_LIMIT   per-repo-per-label fetch cap passed to `gh issue list` (default 500).
  ASSAY_STATUSGEN     statusgen binary for --flow (default: `statusgen` on PATH).
  ASSAY_DESKBOARD     deskboard binary for --flow (default: `deskboard` on PATH).

Exit codes:
  0  successful                     1  manual mode: gh/jq missing, no repos, or bad arguments
  2  one or more queries FAILED — the output is partial; see stderr. In --flow and
     --flow --html this includes any flow reader that could not be read. On the OTHER modes
     the exit code stays a statement about the DECISION queue: a blind flow section on the
     --html page is reported in the summary line and on the page, and does not redden the
     run, because a caller checking this code is asking whether it saw all the decisions.
  5  --changes or --show refused an argument or producer precondition.
  6  delivery capability unavailable or invalid batch. Producer read failures retain
     the producer's exit code and diagnostic: --changes exits 6 only when no repository
     could be read; one unreadable issue or repository is a could_not_check entry. In manual modes, 6 means
     auto discovery lacks a loop identity — no queue read was attempted. Explicitly set
     ASSAY_INBOX_READER=legacy for ambient discovery. Flow modes do not require it.
EOF
}

# The delivery verbs run before the legacy renderer resolves a roster or reads any
# issue. An older binary can exit successfully with root help for an unknown verb.
typed_inbox() {
  local verb="$1" producer="${ASSAY_DESKINBOX:-deskinbox}" help
  shift
  if ! help=$("$producer" "$verb" --help) ||
      ! grep -Eq "^  deskinbox ${verb} .*\[flags\]$" <<< "$help"; then
    echo "assay-inbox: delivery requires deskinbox $verb; the manual inbox modes remain available" >&2
    return 6
  fi
  "$producer" "$verb" "$@"
}

case "${1:-}" in
  --show)
    shift
    if [[ $# -ne 1 || ! "$1" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+#[1-9][0-9]*$ ]]; then
      echo 'assay-inbox: --show needs one owner/repo#issue' >&2; exit 5
    fi
    typed_inbox show -- "$1"; exit ;;
  --changes)
    shift
    consumer=assay-inbox
    ack=""
    remind_after=""
    repos=()
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --consumer|--ack|--remind-after)
          if [[ $# -lt 2 || -z "$2" || "$2" == --* ]]; then
            echo "assay-inbox: $1 needs a value" >&2; exit 5
          fi
          if [[ "$1" != --remind-after && ! "$2" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]]; then
            echo "assay-inbox: $1 needs a token starting with a letter or digit, followed by letters, digits, period, underscore or hyphen" >&2
            exit 5
          fi
          case "$1" in
            --consumer) consumer="$2" ;;
            --ack) ack="$2" ;;
            --remind-after) remind_after="$2" ;;
          esac
          shift 2 ;;
        *)
          if [[ ! "$1" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]]; then
            echo "assay-inbox: expected a repository in owner/repo form" >&2; exit 5
          fi
          repos+=("$1"); shift ;;
      esac
    done
    opts=("--consumer=$consumer")
    if [[ -n "$ack" ]]; then
      if [[ -n "$remind_after" ]]; then
        echo "assay-inbox: --remind-after applies only to polling" >&2; exit 5
      fi
      typed_inbox changes "${opts[@]}" "--ack=$ack" -- ${repos[@]+"${repos[@]}"}; exit
    fi
    [[ -z "$remind_after" ]] || opts+=("--remind-after=$remind_after")
    # Validate the complete producer response before emitting anything. A read
    # failure, broken pipe, or failed downstream delivery never calls --ack.
    batch=$(typed_inbox changes "${opts[@]}" -- ${repos[@]+"${repos[@]}"}) || exit $?
    jq -cs '
      def valid_event:
        (.id | type == "string" and test("^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+#[1-9][0-9]*\\z")) and
        (if .kind == "withdrawn" then .action == null
         else (.kind == "ready" or .kind == "changed" or .kind == "reminder") and
              .action.owner == "human" and (.action.act | type == "string" and length > 0) end);
      def valid_unchecked:
        (.id | type == "string" and length > 0) and (.owner | type == "string") and
        (.act | type == "string" and length > 0);
      if length != 1 or (.[0].events | type) != "array" then error("invalid inbox batch")
      elif (.[0].events | all(.[]; valid_event) | not) then error("invalid inbox event")
      elif ((.[0].could_not_check // []) | type != "array" or (all(.[]; valid_unchecked) | not))
        then error("invalid could_not_check entry")
      elif (.[0].events | length) == 0 and ((.[0].could_not_check // []) | length) == 0 then empty
      elif (.[0].events | length) > 0 and ((.[0].receipt | type) != "string" or .[0].receipt == "")
        then error("missing inbox receipt")
      else .[0] end
    ' <<< "$batch" || exit 6
    exit ;;
esac

# ------------------------------------------------------------------ arguments --
# Everything that is not a flag is a repo token. Parsed before anything else runs so a
# typo'd flag is refused up front rather than queried as a repo name.
MODE="table"
WALK_ITEM=1
HTML_OUT=""
WANT_WALK=0
WANT_HTML=0
WANT_FLOW=0
WANT_SCREENED=0
NO_SCREEN=0
FLOW_SINCE=""
ROOT_ARGS=()
ARGS=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    -h|--help) usage; exit 0 ;;
    --walk) WANT_WALK=1; shift ;;
    --screened) WANT_SCREENED=1; shift ;;
    --no-screen) NO_SCREEN=1; shift ;;
    --flow) WANT_FLOW=1; shift ;;
    --item)
      [[ $# -ge 2 ]] || { echo "assay-inbox: --item needs a 1-based item number" >&2; exit 1; }
      WALK_ITEM="$2"; WANT_WALK=1; shift 2 ;;
    --root)
      [[ $# -ge 2 ]] || { echo "assay-inbox: --root needs a path" >&2; exit 1; }
      ROOT_ARGS+=("$2"); shift 2 ;;
    --since)
      [[ $# -ge 2 ]] || { echo "assay-inbox: --since needs a YYYY-MM-DD date" >&2; exit 1; }
      FLOW_SINCE="$2"; shift 2 ;;
    --html)
      [[ $# -ge 2 ]] || { echo "assay-inbox: --html needs an output path" >&2; exit 1; }
      WANT_HTML=1; HTML_OUT="$2"; shift 2 ;;
    --) shift; while [[ $# -gt 0 ]]; do ARGS+=("$1"); shift; done ;;
    -*) echo "assay-inbox: unknown option '$1'" >&2; usage >&2; exit 1 ;;
    *) ARGS+=("$1"); shift ;;
  esac
done

# --walk and --html are separate renderings of the same queue; asking for both in one run is
# ambiguous about what stdout should carry, so refuse rather than silently pick one.
if [[ "$WANT_WALK" -eq 1 && "$WANT_HTML" -eq 1 ]]; then
  echo "assay-inbox: --walk and --html are alternative renderings; pass one, not both" >&2
  exit 1
fi
# --flow answers a DIFFERENT question from --walk (how is the system performing, vs which
# decision is next). Combining them is ambiguous about what stdout carries, so it is refused
# on the same grounds — and for the same reason it is NOT refused with --html, where the flow
# section and the decision cards are two sections of one page.
if [[ "$WANT_WALK" -eq 1 && "$WANT_FLOW" -eq 1 ]]; then
  echo "assay-inbox: --walk and --flow answer different questions; pass one, not both" >&2
  exit 1
fi
# --screened is a --walk reporting mode (the screened-out list), not a standalone one — it
# names what --walk hid, and only --walk hides anything.
if [[ "$WANT_SCREENED" -eq 1 && "$WANT_WALK" -ne 1 ]]; then
  echo "assay-inbox: --screened requires --walk" >&2
  exit 1
fi
if [[ "$WANT_SCREENED" -eq 1 && "$NO_SCREEN" -eq 1 ]]; then
  echo "assay-inbox: --screened and --no-screen contradict each other" >&2
  exit 1
fi
if [[ "$WANT_WALK" -eq 1 ]]; then MODE="walk"; fi
if [[ "$WANT_HTML" -eq 1 ]]; then MODE="html"; fi
if [[ "$WANT_FLOW" -eq 1 ]]; then
  MODE="flow"
  [[ "$WANT_HTML" -eq 1 ]] && MODE="flowhtml"
fi

if [[ ! "$WALK_ITEM" =~ ^[1-9][0-9]*$ ]]; then
  echo "assay-inbox: --item must be a positive integer (got '$WALK_ITEM')" >&2
  exit 1
fi

# The date reaches a subprocess argv, so it is validated here rather than trusted downstream —
# same rule as the repo tokens below.
if [[ -n "$FLOW_SINCE" && ! "$FLOW_SINCE" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]]; then
  echo "assay-inbox: --since must be YYYY-MM-DD (got '$FLOW_SINCE')" >&2
  exit 1
fi

# origin_to_slug <url> -- reduce a GitHub remote URL to owner/name. Handles every
# supported github.com form: https/http/git/ssh/git+ssh with
# an optional user[:password]@ and an optional :port, the scp-style
# git@github.com:owner/name, a trailing slash and a trailing .git. A URL it does
# not recognise passes through unchanged so the owner/name validator rejects it
# loudly (never a silent skip). Pure bash regex: bash 3.2 safe.
origin_to_slug() {
  local u="$1" p
  if [[ "$u" =~ ^(https|http|git|ssh|git\+ssh)://([^/@]*@)?github\.com(:[0-9]+)?/(.*)$ ]]; then
    p="${BASH_REMATCH[4]}"
  elif [[ "$u" =~ ^([^/@:]*@)?github\.com:(.*)$ ]]; then
    p="${BASH_REMATCH[2]}"
  else
    p="$u"
  fi
  while [[ "$p" == */ ]]; do p="${p%/}"; done
  p="${p%.git}"
  printf '%s\n' "$p"
}

# Display only: remove userinfo even when a malformed URL failed parsing. Keep
# the scheme and suffix after the last @; no escaped replacement (bash 3.2).
origin_display() {
  local u="$1" prefix=""
  if [[ "$u" == *@* ]]; then
    if [[ "$u" =~ ^([A-Za-z][A-Za-z0-9+.-]*://) ]]; then prefix="${BASH_REMATCH[1]}"; fi
    u="$prefix${u##*@}"
  fi
  printf '%s' "$u"
}

resolve_repos() {
  if [[ $# -gt 0 ]]; then
    printf '%s\n' "$@"
    return
  fi

  if [[ -f "./.assay/repos.txt" ]]; then
    grep -vE '^[[:space:]]*(#|$)' "./.assay/repos.txt"
    return
  fi

  local origin_url owner_name
  origin_url=$(git remote get-url origin 2>/dev/null || true)
  if [[ -z "$origin_url" ]]; then
    # Runs in a process-substitution subshell — `exit` here only ends the subshell, so just
    # emit nothing; the caller detects an empty REPOS array and reports + exits.
    return
  fi
  owner_name=$(origin_to_slug "$origin_url")
  printf '%s\n' "$owner_name"
}

# resolve_cells — the CELL list for --flow, emitted as `NAME<TAB>PATH` lines.
#
# A cell is one statusgen ROOT: a checkout carrying docs/streams. `.assay/cells.txt` is the
# flat mirror of cells.yaml's name/streams_root pairs, exactly as `.assay/repos.txt` is the
# flat mirror of the repo roster — the inbox reads flat lists and nothing else, so it never
# grows a YAML parser it would then have to keep in step with the schema.
#
# A line may be `NAME PATH`, `NAME<TAB>PATH`, or a bare `PATH` (named by its basename).
resolve_cells() {
  local line name path
  # The `+x` guard is the bash-3.2-safe form: `${#ROOT_ARGS[@]}` on an empty array trips
  # `set -u` there, the same landmine the REPOS check below documents.
  if [[ -n "${ROOT_ARGS[*]+x}" && ${#ROOT_ARGS[@]} -gt 0 ]]; then
    for path in "${ROOT_ARGS[@]}"; do
      printf '%s\t%s\n' "$(cell_name_for "$path")" "$path"
    done
    return
  fi
  if [[ -f "./.assay/cells.txt" ]]; then
    while IFS= read -r line; do
      [[ -z "${line//[[:space:]]/}" ]] && continue
      case "$line" in \#*) continue ;; esac
      name=$(printf '%s' "$line" | awk '{print $1}')
      path=$(printf '%s' "$line" | awk '{ $1=""; sub(/^[[:space:]]+/, ""); print }')
      if [[ -z "$path" ]]; then path="$name"; name=$(basename "$path"); fi
      printf '%s\t%s\n' "$name" "$path"
    done < "./.assay/cells.txt"
    return
  fi
  printf '%s\t%s\n' "$(cell_name_for .)" "."
}

# cell_name_for <path> — a cell's display name: its origin repo where the path is a checkout
# (the name the operator already uses for it), else the directory basename. A worktree
# basename like `tracker-<item>` names the WORKTREE, not the cell, so the remote wins.
cell_name_for() {
  local url
  url=$(git -C "$1" remote get-url origin 2>/dev/null || true)
  if [[ -n "$url" ]]; then
    origin_display "$(origin_to_slug "$url")"
    return
  fi
  basename "$(cd "$1" 2>/dev/null && pwd || printf '%s' "$1")"
}

# ------------------------------------------------------------- the screen's roster --
# The screen (attention-budget/15) enters a class other than "genuine" only on POSITIVE
# evidence, and what counts as evidence depends on WHO wrote it. It reads three sets:
#
#   RATIFIER  the ratifying identity (`ASSAY_BLESS_LOGIN`, one `login[:id]`) — the ONLY
#             login whose own comment can put an item in `already-ruled`. Never every
#             human in the map: ratification is the driver's act, in the driver's own
#             identity, and a second human's "+1" is not it.
#   TRUSTED   the authors whose ISSUE BODY is evidence for `no-fork` / `reversible-default`:
#             the ratifier, `ASSAY_TRUSTED_LOGINS`, the logins of `ASSAY_HUMAN_LOGIN_MAP`,
#             and the roster Apps of `ASSAY_TRUSTED_BOT_SLUGS` in the two forms an issue
#             author renders as (`<slug>[bot]`, `app/<slug>`). Anyone can open an issue on a
#             public repo, so an untrusted author's body text is never evidence. The body's
#             EDITOR needs no separate check: only the author, or someone with write access
#             to the repo, can edit an issue body, so a trusted author's body stays trusted.
#   APPS      the roster App slugs. A comment by one of them is an "ask" (a relay, or the
#             options put again) and moves the already-ruled anchor. `gh issue view` reports
#             an App comment's author as the BARE slug (no `[bot]`), so the bare slug is
#             accepted here too — safe, because the anchor can only narrow: a ruling still
#             has to be the ratifier's own comment AFTER it.
#
# Source: each variable from the environment, else from the roster file the desk tools
# read, ${ASSAY_CONFIG_HOME:-$HOME/.config/assay}/roster.env — and that file only when it
# and its directory are owned by the invoking user and not group/world-writable (the rule
# the Go roster reader applies). Nothing is read from the current directory: a checkout of
# someone else's branch must never choose whose comment counts as a ruling. Lists split on
# , ; space tab newline and compare lowercased, like the canonical parser; an entry that
# does not parse is skipped, and a list with no valid entry is the same as an absent one.
# Neither set known is could-not-classify, never "nothing to screen": the walk prints a
# NOTICE naming exactly the classes that were switched off.
RATIFIER=""
TRUSTED_JSON="[]"
APPS_JSON="[]"
TRUSTED_KNOWN=0
ROSTER_FILE="${ASSAY_CONFIG_HOME:-${HOME:-}/.config/assay}/roster.env"
ROSTER_FILE_OK=0

# roster_file_ok <path> — the owner-only rule. `find -H` follows a symlinked path given on
# the command line (a linked config home is normal), so the mode tested is the target's.
roster_file_ok() {
  local f="$1" d
  d=$(dirname "$f")
  [[ -f "$f" && -O "$f" && -d "$d" && -O "$d" ]] || return 1
  [[ -z "$(find -H "$f" "$d" -prune \( -perm -020 -o -perm -002 \) -print 2>/dev/null)" ]]
}

# roster_value <KEY> — the environment's value, else the roster file's (last KEY= line wins,
# an `export ` prefix and surrounding quotes stripped, as the Go dotenv reader does).
roster_value() {
  local key="$1" v
  v="${!key:-}"
  if [[ -n "${v//[[:space:]]/}" ]]; then printf '%s' "$v"; return 0; fi
  [[ "$ROSTER_FILE_OK" -eq 1 ]] || return 0
  sed -nE "s/^[[:space:]]*(export[[:space:]]+)?${key}[[:space:]]*=[[:space:]]*//p" "$ROSTER_FILE" \
    | tail -n 1 | sed -E "s/[[:space:]]+\$//; s/^[\"']//; s/[\"']\$//"
}

# split_list — one lowercased entry per line, split the way the canonical parser splits.
# The appended newline matters: a value with no trailing newline would otherwise leave its
# LAST entry unterminated, and `while read` silently drops an unterminated final line.
split_list() { { cat; printf '\n'; } | tr ',;[:space:]' '\n' | tr '[:upper:]' '[:lower:]' | sed '/^$/d'; }

looks_like_bot() { [[ "$1" == *"[bot]" || "$1" == app/* ]]; }

resolve_roster() {
  local raw entry login head rest
  local -a trusted apps
  trusted=()
  apps=()
  roster_file_ok "$ROSTER_FILE" && ROSTER_FILE_OK=1

  # The ratifier is ONE identity; a value carrying a separator is refused outright, exactly
  # as the Go reader refuses it — blessing the first entry of a list would silently grant
  # the authority the variable exists to restrict.
  raw=$(roster_value ASSAY_BLESS_LOGIN | sed -E 's/^[[:space:]]+//; s/[[:space:]]+$//')
  if [[ -n "$raw" && "$raw" != *[,\;[:space:]]* ]]; then
    login=$(printf '%s' "${raw%%:*}" | sed 's/^@//' | tr '[:upper:]' '[:lower:]')
    if [[ -n "$login" ]] && ! looks_like_bot "$login"; then
      RATIFIER="$login"
      trusted+=("$login")
    fi
  fi

  while IFS= read -r entry; do
    [[ "$entry" == *:* ]] || continue
    login="${entry#*:}"
    [[ -n "${entry%%:*}" && -n "$login" ]] || continue
    looks_like_bot "$login" || trusted+=("$login")
  done < <(roster_value ASSAY_HUMAN_LOGIN_MAP | split_list)

  while IFS= read -r entry; do
    login="${entry%%:*}"
    login="${login#@}"
    [[ -n "$login" ]] || continue
    looks_like_bot "$login" || trusted+=("$login")
  done < <(roster_value ASSAY_TRUSTED_LOGINS | split_list)

  # [role=][forge:]slug[:id] — this tool reads GitHub only, so a gitlab: entry or an
  # unrecognised forge contributes no login (the Go reader's fail-close for the same case).
  while IFS= read -r entry; do
    [[ "$entry" == *=* ]] && entry="${entry#*=}"
    head="${entry%%:*}"
    rest=""
    [[ "$entry" == *:* ]] && rest="${entry#*:}"
    if [[ "$head" == "github" ]]; then
      entry="$rest"
    elif [[ "$head" == "gitlab" ]]; then
      continue
    elif [[ "$rest" == *:* && ! "$head" =~ ^[0-9]+$ ]]; then
      continue
    fi
    login="${entry%%:*}"
    [[ -n "$login" && "$login" != *"[bot]" && "$login" != */* ]] || continue
    apps+=("$login")
    trusted+=("${login}[bot]" "app/${login}")
  done < <(roster_value ASSAY_TRUSTED_BOT_SLUGS | split_list)

  [[ ${#trusted[@]} -gt 0 ]] && TRUSTED_KNOWN=1
  TRUSTED_JSON=$(printf '%s\n' ${trusted[@]+"${trusted[@]}"} | jq -R -s 'split("\n") | map(select(length > 0)) | unique')
  APPS_JSON=$(printf '%s\n' ${apps[@]+"${apps[@]}"} | jq -R -s 'split("\n") | map(select(length > 0)) | unique')
}

# roster_notice — the one NOTICE line for a roster that switched classes off, or nothing.
roster_notice() {
  if [[ "$TRUSTED_KNOWN" -eq 0 ]]; then
    printf '%s\n' "NOTICE: no roster configured (ASSAY_BLESS_LOGIN / ASSAY_TRUSTED_LOGINS / ASSAY_TRUSTED_BOT_SLUGS / ASSAY_HUMAN_LOGIN_MAP unset in the environment and in ${ROSTER_FILE}, or not parseable) — the screen can enter no class this run; every item is presented"
  elif [[ -z "$RATIFIER" ]]; then
    printf '%s\n' "NOTICE: no ratifying identity configured (ASSAY_BLESS_LOGIN) — already-ruled cannot be entered this run, so a ruled item is presented as genuine; no-fork and reversible-default still screen"
  fi
}

command -v gh >/dev/null 2>&1 || { echo "assay-inbox: gh CLI not found" >&2; exit 1; }
command -v jq >/dev/null 2>&1 || { echo "assay-inbox: jq not found" >&2; exit 1; }

# --flow reads no issues, so it resolves cells instead of repos. Requiring an origin remote
# (or a repos.txt) for a question about pipeline depth would refuse the tool in exactly the
# checkout where it is most useful — a streams root that is not itself a GitHub repo.
CELL_NAMES=()
CELL_PATHS=()
REPOS=()
if [[ "$MODE" == "flow" || "$MODE" == "flowhtml" ]]; then
  while IFS=$'\t' read -r _cname _cpath; do
    [[ -z "$_cpath" ]] && continue
    CELL_NAMES+=("$_cname")
    CELL_PATHS+=("$_cpath")
  done < <(resolve_cells)
  if [[ -z "${CELL_PATHS[*]+x}" || ${#CELL_PATHS[@]} -eq 0 ]]; then
    echo "assay-inbox: no cells to read (no --root, no ./.assay/cells.txt)" >&2
    exit 1
  fi
else
  # bash 3.2 has no `mapfile`; a `while read` fed by process substitution (NOT a pipe) keeps
  # the appends in the current shell, so REPOS survives the loop.
  while IFS= read -r _line; do
    [[ -z "${_line//[[:space:]]/}" ]] && continue
    REPOS+=("$_line")
  done < <(resolve_repos ${ARGS[@]+"${ARGS[@]}"})

  # `${#REPOS[@]}` on an empty array trips `set -u` on bash < 4.4; the +x guard is the
  # portable form.
  if [[ -z "${REPOS[*]+x}" || ${#REPOS[@]} -eq 0 ]]; then
    echo "assay-inbox: no repos to query (no repo args, no ./.assay/repos.txt, and no git origin remote found)" >&2
    exit 1
  fi
fi

# Every repo token is validated before any gh call (a review finding): a metacharacter-laden token must never reach a shell, and garbage from a
# non-GitHub origin remote is clearer rejected here than as a gh failure downstream.
# The charset is GitHub's own owner/name alphabet.
for _repo in ${REPOS[@]+"${REPOS[@]}"}; do
  if [[ ! "$_repo" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]]; then
    echo "assay-inbox: invalid repo '$(origin_display "$_repo")' (expected owner/name)" >&2
    exit 1
  fi
done

TMP_JSON=$(mktemp)
TMP_ERR=$(mktemp)
TMP_TSV=$(mktemp)
TMP_SORTED=$(mktemp)
TMP_ITEMS=$(mktemp)
TMP_ONE=$(mktemp)
TMP_DETAIL=$(mktemp)
TMP_FMT=$(mktemp)
TMP_WALK=$(mktemp)
TMP_HTML=$(mktemp)
TMP_RAW=$(mktemp)
TMP_FLOW=$(mktemp)
TMP_FLOWFMT=$(mktemp)
TMP_CLASSFILE=$(mktemp)
trap 'rm -f "$TMP_JSON" "$TMP_ERR" "$TMP_TSV" "$TMP_SORTED" "$TMP_ITEMS" "$TMP_ONE" "$TMP_DETAIL" "$TMP_FMT" "$TMP_WALK" "$TMP_HTML" "$TMP_RAW" "$TMP_FLOW" "$TMP_FLOWFMT" "$TMP_CLASSFILE"' EXIT
echo "[]" > "$TMP_JSON"
echo "null" > "$TMP_FLOW"

query_failures=0
truncated=0
# Flow readers are counted SEPARATELY from issue queries, because the exit code of the
# decision modes is a statement about the DECISION QUEUE. On `--html` the flow section is
# context beside the cards: a stale `statusgen` that cannot answer `--net-flow` must not make
# a complete, correctly-rendered decision page report itself as an incomplete inbox — the
# caller contract is that a non-zero exit means "the decisions you are looking at are not all
# of them", and reddening it for a blind sidebar would train callers to ignore it. In `--flow`
# and `--flow --html`, where the flow IS the output, the two counters are folded together and
# a blind reader reddens the run exactly as a failed query does.
flow_failures=0

# Flow reads only the existing flow emitters, never an issue population. Keep
# all discovery selection, identity checks and probes out of both flow renderers.
if [[ "$MODE" != flow && "$MODE" != flowhtml ]]; then
# The new producer is selected BEFORE any discovery. Never retry a partial typed
# read through the legacy per-label fanout: that would duplicate collection and
# could conceal the permission/page failure. Explicit legacy is the rollback.
INBOX_READER="${ASSAY_INBOX_READER:-auto}"
INBOX_PRODUCER="${ASSAY_DESKINBOX:-deskinbox}"
case "$INBOX_READER" in
  auto|typed|legacy) ;;
  *) echo "assay-inbox: ASSAY_INBOX_READER must be auto, typed or legacy" >&2; exit 1 ;;
esac
use_typed=0
# Presence is only a selection prerequisite, never an App-role grant: the typed
# producer still performs its canonical role resolution and fails closed.
reader_loop="${DESK_LOOP:-}"
if [[ "$INBOX_READER" == auto && -z "${reader_loop//[[:space:]]/}" ]]; then
  echo "assay-inbox: auto discovery requires a loop identity; queue could-not-check. Select ASSAY_INBOX_READER=legacy explicitly for an ambient read." >&2
  exit 6
fi
if [[ "$INBOX_READER" != legacy ]]; then
  producer_version=""
  if command -v "$INBOX_PRODUCER" >/dev/null 2>&1; then
    producer_version=$("$INBOX_PRODUCER" --version 2>/dev/null) || producer_version=""
  fi
  if [[ "$producer_version" == *" issue-discovery-v1"* ]]; then
    use_typed=1
  elif [[ "$INBOX_READER" == typed ]]; then
    echo "assay-inbox: typed discovery requires a compatible deskinbox (issue-discovery-v1); no discovery attempted" >&2
    exit 1
  fi
fi
if [[ "$use_typed" -eq 1 ]]; then
  if hits=$("$INBOX_PRODUCER" discovery "${REPOS[@]}" 2>"$TMP_ERR"); then
    :
  else
    query_failures=$((query_failures + 1))
  fi
  cat "$TMP_ERR" >&2
  requested_repos=$(printf '%s\n' "${REPOS[@]}" | jq -Rsc 'split("\n") | map(select(length > 0))')
  if printf '%s' "$hits" | jq -e --argjson repos "$requested_repos" '
    type == "array" and all(.[];
      . as $row | (.repo | type) == "string" and ($repos | index($row.repo)) != null
      and (.number | type) == "number" and .number > 0 and (.number | floor) == .number
      and (.title | type) == "string" and (.createdAt | type) == "string"
      and (.url | type) == "string" and (.labels | type) == "array"
      and all(.labels[]; (.name | type) == "string"))' >/dev/null; then
    printf '%s' "$hits" > "$TMP_JSON"
  else
    echo "assay-inbox: invalid typed discovery output; queue could-not-check" >&2
    query_failures=$((query_failures + 1))
  fi
else
for repo in ${REPOS[@]+"${REPOS[@]}"}; do
  [[ -z "$repo" ]] && continue
  for label in "${LABELS[@]}"; do
    # `if hits=$(...)` puts the command in a condition context, so `set -e` does not fire and
    # we get to inspect the status ourselves. gh's diagnostics are CAPTURED, not discarded —
    # they are the only thing that tells an operator their token expired.
    if hits=$(gh issue list --repo "$repo" --state open --label "$label" \
        --limit "$LIMIT" --json number,title,labels,createdAt,url 2>"$TMP_ERR"); then
      :
    else
      gh_status=$?
      query_failures=$((query_failures + 1))
      printf 'assay-inbox: QUERY FAILED for %s [%s] (gh exit %s): %s\n' \
        "$repo" "$label" "$gh_status" "$(tr '\n' ' ' <"$TMP_ERR")" >&2
      continue
    fi
    [[ -z "$hits" ]] && hits="[]"

    n=$(printf '%s' "$hits" | jq 'length')
    if [[ "$n" -ge "$LIMIT" ]]; then
      truncated=$((truncated + 1))
      printf 'assay-inbox: WARNING %s [%s] returned %s items == --limit %s; results are TRUNCATED (oldest dropped). Raise ASSAY_INBOX_LIMIT.\n' \
        "$repo" "$label" "$n" "$LIMIT" >&2
    fi

    merged=$(jq -s --arg repo "$repo" \
      '.[0] + (.[1] | map(. + {repo: $repo}))' "$TMP_JSON" <(printf '%s' "$hits"))
    printf '%s' "$merged" > "$TMP_JSON"
  done
done
fi

fi

# Dedupe by repo+number (an issue can carry more than one contract label), rank by the most
# urgent label it carries (lower rank = more urgent), sort urgency-then-age (oldest createdAt
# first within the same rank — waiting longest surfaces first), print a table. urgent-labeled
# items (rank 0) are marked so they're visually first even at a glance.
#
# Display hygiene (a review finding): issue titles and labels are
# attacker-supplied for any repo where a stranger can open an issue, and `@tsv` escapes only
# tab/LF/CR/backslash — so a raw ESC (0x1b) in a title would otherwise reach the operator's
# terminal intact. clean() strips every C0/DEL byte (gsub \p{Cc}); rank is still computed on
# the un-cleaned label names, so cleaning is display-only. Titles are also cut to the
# 60-column field — %-60s pads but never truncates — so an over-long title cannot break the
# layout.
#
# ONE ordering, THREE renderings. The sort lands in $TMP_SORTED and every mode reads from
# there — the table, --walk and --html cannot disagree about which item is #1, which is the
# property the walk mode's "question k of n" depends on.
jq --argjson rankorder '["urgent","needs-decision","question","help wanted"]' '
  unique_by(.repo + "#" + (.number | tostring))
  | map(. + {
      rank: ([ .labels[].name | ascii_downcase | gsub("^\\s+|\\s+$"; "") | . as $n | ($rankorder | index($n)) ] | map(select(. != null)) | min // 99)
    })
  | sort_by([.rank, .createdAt])
' "$TMP_JSON" > "$TMP_SORTED"

jq -r '
  def clean: gsub("\\p{Cc}|\\p{Cf}";"");
  .[]
  | [.rank, ([ .labels[].name | clean ] | join(",")), .repo, ("#" + (.number|tostring)),
     (.title | clean | if length > 57 then .[:57] + "..." else . end), .createdAt, .url]
  | @tsv
' "$TMP_SORTED" > "$TMP_TSV"

item_count=$(jq 'length' "$TMP_SORTED")

# render_table [classfile] — the terminal table. With a classfile (one class string per
# line, in the SAME order as $TMP_TSV — both are built off $TMP_SORTED, so the orders
# cannot drift), a `class` column is inserted; --no-screen calls this with no classfile,
# which is the table exactly as it rendered before the screen existed.
render_table() {
  local classfile="${1:-}"
  local -a class_arr
  class_arr=()
  if [[ -n "$classfile" ]]; then
    while IFS= read -r _cl; do class_arr+=("$_cl"); done < "$classfile"
  fi
  local idx=0
  # Read from a FILE, not a pipe: a `while read` on the right of `|` runs in a subshell, so
  # any count accumulated inside it would be lost.
  while IFS=$'\t' read -r rank labelnames repo number title createdat url; do
    now_epoch=$(date -u +%s)
    created_epoch=$(date -u -d "$createdat" +%s 2>/dev/null || date -u -j -f "%Y-%m-%dT%H:%M:%SZ" "$createdat" +%s 2>/dev/null || echo "")
    if [[ -n "$created_epoch" ]]; then
      age_days=$(( (now_epoch - created_epoch) / 86400 ))
      age="${age_days}d"
    else
      age="$createdat"
    fi
    marker="  "
    [[ "$rank" == "0" ]] && marker="**"
    if [[ -n "$classfile" ]]; then
      printf '%s %-14s %-45s %-8s %-60s %-5s %-18s %s\n' \
        "$marker" "$labelnames" "$repo" "$number" "$title" "$age" "${class_arr[$idx]:-genuine}" "$url"
    else
      printf '%s %-14s %-45s %-8s %-60s %-5s %s\n' \
        "$marker" "$labelnames" "$repo" "$number" "$title" "$age" "$url"
    fi
    idx=$((idx + 1))
  done < "$TMP_TSV"
}

# ------------------------------------------------- the five-part format builder --
# Written to a temp file rather than held in a shell variable: the program contains both
# quote characters and an em dash, and a heredoc quoted <<'JQFMT' passes every byte through
# untouched — no shell expansion, no quoting to get wrong.
#
# It is ONE program, and --walk and --html both render its output. That is the point: the
# format is the `ask-decision` skill's contract, and a second copy of it in a second renderer
# is how two surfaces of one contract drift apart.
write_format_program() {
  cat > "$TMP_FMT" <<'JQFMT'
# in:  [ <sorted queue item>, <issue detail: {body, comments} or {detailUnavailable:true}> ]
# out: one rendered item object — header/context/options/reply/verification.
def clean: gsub("\\p{Cc}|\\p{Cf}"; "");
# Control characters only. The ruling-command derivation reads its phrase through this one, so
# a format character in the phrase still reaches the Cf refusal below instead of being
# quietly removed from a command the desk would post. The screen also reads field keys
# (option:, default:, caught-by:, class:) and ruling lines through this one, as the Go
# reader does: a format character before a key keeps it from reading as that key in both.
def cleanctl: gsub("\\p{Cc}"; "");
# The risk-declaration veto (class: field, class table row, one-way / irreversible), read
# after the text is normalised: entities decoded, zero-width and bidi format characters
# dropped (spaced in the spaced views), fullwidth forms and lookalike colons, dashes and
# spaces folded to ASCII, emphasis, code and escape marks removed, and the text read both
# as written and with HTML comments and tags cut out. Mirror of tools/desk/cmd/deskinbox/show_risk.go — one
# case table (TestShowRiskVetoParity) runs through both; change them together. The veto is
# $baseVeto OR riskdeclared (see the screen below), so it is never narrower than $baseVeto.
def riskchr: if . > 0 and . <= 1114111 and (. < 55296 or . > 57343) then ([.] | implode) else "" end;
def riskents:
  {"colon":":","lowbar":"_","ast":"*","nbsp":" ","amp":"&","lt":"<","gt":">","quot":"\"","apos":"'","ndash":"\u2013","mdash":"\u2014","hyphen":"\u2010","dash":"\u2010","shy":"","num":"#","bsol":"\\","grave":"`","vert":"|","verbar":"|"} as $names
  | def pass:
      gsub("&#(?<d>[0-9]{1,7});"; (.d | tonumber | riskchr))
      | gsub("&#[xX](?<h>[0-9A-Fa-f]{1,6});"; (.h | ascii_downcase | explode | reduce .[] as $c (0; . * 16 + (if $c >= 97 then $c - 87 else $c - 48 end)) | riskchr))
      | gsub("&(?<n>[A-Za-z]{2,8});"; ($names[.n] // ("&" + .n + ";")));
    pass | pass;
def riskfold($space):
  gsub("\\p{Cf}"; if $space then " " else "" end) | gsub("\\r"; "") | gsub("[*~`\\\\]"; if $space then " " else "" end)
  | explode
  | map(if . >= 65281 and . <= 65374 then . - 65248
        elif . == 720 or . == 8758 or . == 42889 or . == 65043 or . == 65109 then 58
        elif (. >= 8208 and . <= 8213) or . == 8722 or . == 65112 or . == 65123 then 45
        elif . == 133 or . == 160 or . == 5760 or (. >= 8192 and . <= 8202) or . == 8232 or . == 8233 or . == 8239 or . == 8287 or . == 12288 then 32
        else . end)
  | implode;
def riskcut: gsub("<!--[\\s\\S]*?-->"; "") | sub("<!--[\\s\\S]*$"; "") | gsub("<[^<>\\n]*>"; "");
def riskline:
  test("(?:^|[^A-Za-z0-9])_*class_*[ \\t]*:"; "i")
  or test("(?:^|\\|)[ \\t]*_*class_*[ \\t]*\\|"; "i")
  or test("(?:^|[^A-Za-z0-9])(?:one(?:[ \\t]+|[ \\t]*-[ \\t]*)way|irreversible)(?:$|[^A-Za-z0-9])"; "i");
# The raw text, as written and with bold markers and backticks removed (demd), is also read
# with the Go reader's two earlier patterns. That adds vetoes; it is $baseVeto below, the
# earlier screen run unchanged, that keeps the veto from ever being narrower. Every view
# is read with marks dropped, with marks and format characters spaced, and with both
# spaced and entities left as written: a decoded entity, a dropped mark or a dropped format
# character can glue a letter to the keyword and erase the boundary the patterns need.
def riskbase:
  test("(?:^|[^A-Za-z0-9])_*class_*[ \\t]*:"; "i")
  or test("(?:^|[^A-Za-z0-9_])(?:one[-\u2010\u2011]way|irreversible)(?:$|[^A-Za-z0-9_])"; "i");
def riskdeclared:
  (. // "") as $raw
  | any(($raw, ($raw | gsub("\\*\\*"; "") | gsub("`"; "")) | split("\n") | .[]); riskbase)
    or any(([($raw | riskents | riskfold(false)), ($raw | riskents | riskfold(true)), ($raw | riskfold(true))]
            | .[] | (., riskcut) | split("\n") | .[]); riskline);
def lines: (. // "") | gsub("\r"; "") | split("\n");
def strip: sub("^[[:space:]]+"; "") | sub("[[:space:]]+$"; "");
def nonblank: map(select(test("[^[:space:]]")));
def isheading: test("^[[:space:]]*#{1,6}[[:space:]]");
def demd: gsub("\\*\\*"; "") | gsub("`"; "");
# HTML comments are cut but their line breaks are kept, so the text either side of a
# multi-line comment stays on its own line (deskkit's per-line scan reads it the same way).
def visiblelines($text):
  ($text // "") | gsub("\r"; "")
  | gsub("<!--(?<c>[\\s\\S]*?)-->"; (.c | gsub("[^\n]"; "")))
  | sub("<!--(?<c>[\\s\\S]*)$"; (.c | gsub("[^\n]"; ""))) | split("\n");
# Check on the raw body lines before a reply is offered; in doubt it answers true and no reply is
# offered. Fences and comments are followed line by line, and only their plain forms pass. Within
# a line, a bracketed placeholder (`<words>`) that names no markup element is skipped. Mirror of
# deskkit's decisionMayHide; the name list is the same string there.
def elementnames: "a|abbr|acronym|address|annotation|applet|area|article|aside|audio|b|base|basefont|bdi|bdo|bgsound|big|blink|blockquote|body|br|button|canvas|caption|center|cite|code|col|colgroup|command|comment|content|data|datalist|dd|del|details|dfn|dialog|dir|div|dl|dt|element|em|embed|fencedframe|fieldset|figcaption|figure|font|footer|form|frame|frameset|geolocation|h1|h2|h3|h4|h5|h6|head|header|hgroup|hr|html|i|iframe|ilayer|image|img|input|ins|isindex|kbd|keygen|label|layer|legend|li|link|listing|main|map|mark|marquee|math|menu|menuitem|meta|meter|multicol|nav|nextid|nobr|noembed|noframes|nolayer|noscript|object|ol|optgroup|option|output|p|param|permission|picture|plaintext|portal|pre|progress|q|rb|rbc|rp|rt|rtc|ruby|s|samp|script|search|section|select|selectedcontent|server|shadow|slot|small|source|spacer|span|strike|strong|style|sub|summary|sup|svg|table|tbody|td|template|textarea|tfoot|th|thead|time|title|tr|track|tt|u|ul|var|video|wbr|xml|xmp";
def mayhide:
  any(.[]; test("\r."))
  or (reduce (.[] | gsub("\r"; "")) as $l ({at: "text", bad: false, text: []};
        if .at == "fence" then
          if $l == "```" then .at = "text" else .bad = (.bad or ($l | test("<!--|^ {0,3}```"))) end
        elif .at == "comment" then
          if $l | contains("-->") then .at = "text" | .bad = (.bad or ($l | test("-->[ \\t]*$") | not)) else . end
        elif $l | test("^```(?:|text|txt|console|sh|bash|shell|go|json|yaml|yml|diff|markdown|md)$") then .at = "fence"
        elif $l | test("```|~~~") then .bad = true
        elif $l | test("^ {0,3}<!--(?!-?>)") then
          if $l | contains("-->") then .bad = (.bad or ($l | test("^[^>]*-->[ \\t]*$") | not)) else .at = "comment" end
        elif $l | contains("<!--") then .bad = true
        else .text += [$l] end)
      | .bad or .at == "comment"
        or (.text
            | (if any(.[]; test("\\\\`|``") or ((gsub("[^`]"; "") | length) % 2 == 1))
               then . else map(gsub("`[^`]*`"; "`")) end)
            | any(.[]; test("\\$\\$|\\$`|`\\$|\\$.*%|%.*\\$"))
              or (any(.[]; contains("$")) and any(.[]; test("\\\\[A-Za-z]")))
              or any(.[]; gsub("<https?://[!-;=?-_a-~]*>"; "")
                  | (if test("^[ \\t>*+.)0-9-]*<[^<>]*>[ \\t]*$") then .
                     else gsub("<(?!/?(?i:" + elementnames + ")(?![A-Za-z0-9_]))/?[A-Za-z][ !#-&(-;@-_a-~]*>"; "") end)
                  | test("<[A-Za-z/!?]"))));
# Loose match for a `Ruling-Subject:` line, as written and with emoji names, links and emphasis
# taken out; a link that ends just before "subject" counts too. Mirror of deskkit's
# decisionSubjectish.
def subjectish:
  def loose:
    gsub("<[^<>]*>"; "") as $cut
    | (($cut | gsub("[^A-Za-z]+"; "") | ascii_downcase | startswith("rulingsubject"))
       or (contains("<") and (gsub("[^A-Za-z]+"; "") | ascii_downcase | contains("rulingsubject")))
       or ($cut | test("^[^\\p{L}\\p{N}]*[Rr\u00e9][Uu\u00e9][LlIi1\u00e9][LlIi1\u00e9][Nn\u00e9][Gg\u00e9][^\\p{L}\\p{N}]*[Ss\u00e9][Uu\u00e9][Bb\u00e9][Jj\u00e9][Ee\u00e9][Cc\u00e9][Tt\u00e9](?:[^\\p{L}]|$)")));
  gsub("[\\p{Cf}\\p{M}]"; "") | gsub("&#?[A-Za-z0-9]+;"; "\u00e9")
  | gsub("(?![A-Za-z])[\\p{L}\\p{Nl}\\x{24B6}-\\x{24E9}\\x{1F110}-\\x{1F189}]"; "\u00e9")
  | loose
    or test("[\\])][^\\p{L}\\p{N}]*[Ss\u00e9][Uu\u00e9][Bb\u00e9][Jj\u00e9][Ee\u00e9][Cc\u00e9][Tt\u00e9][^\\p{L}\\p{N}]*:")
    or (gsub(":[a-z0-9_+-]+:"; "")
        | gsub("\\]\\((?:[^()\"]|\"[^\"]*\"|\\([^()]*\\))*\\)|\\]\\[[^\\[\\]]*\\]|[\\[\\]!*_~`\\\\]"; "") | loose);
# Keep only what a reader of the page surely sees: a paragraph is cut from its first `[` (a link,
# an image, a definition, a footnote) or table bar on, and an indented line is blanked. Line
# numbers are kept. A heading or a bullet with text starts a new paragraph.
def surelines:
  reduce .[] as $l ({out: [], run: false};
      (if $l | test("^[ \\t]*$|^ {0,3}(?:#{1,6}[ \\t]|[-*+][ \\t]+[^ \\t])") then .run = false else . end)
      | .out += [if .run or ($l | test("^(?: {4}| {0,3}\\t)")) then "" else ($l | sub("[\\[|].*$"; "")) end]
      | .run = (.run or ($l | contains("["))))
  | .out;
def sectionin($ls; $re):
  ($ls | to_entries | map(select(.value | test($re; "i"))) | first) as $h
  | if $h == null then []
    else ($ls[($h.key + 1):]) as $rest
      | ($rest | map(isheading) | index(true)) as $stop
      | (if $stop == null then $rest else $rest[:$stop] end)
    end;
def optionsin($ls):
  sectionin($ls; "^[[:space:]]*#{1,6}[[:space:]]*Options?\\b") | nonblank | map(strip)
  | map(select(test("^(?:[-*][[:space:]]*)?(?:\\*\\*)?[A-Da-d1-4][.)][[:space:]]")))
  | map(capture("^(?:[-*][[:space:]]*)?(?:\\*\\*)?(?<let>[A-Da-d1-4])[.)][[:space:]]*(?<txt>.+)$"))
  | .[0:4];
# The standalone marker: `(recommended)` in any case, opening the text or after one space or
# tab, and ending the text or followed by a space, a tab or one of .,;:!? (a lookahead, so
# adjacent markers each count). A match also takes a `—`/`–`/`-` separator directly before
# it when whitespace precedes that separator, so cutting it leaves no dangling dash.
# ASCII whitespace only: deskkit.decMarkerSpans implements this same grammar.
def recmark: "(?:[ \\t]+[—–-])?(?:^|[ \\t])\\(recommended\\)(?=$|[ \\t.,;:!?])";
def markcount:
  demd | clean | [match(recmark; "gi")] | length;  # not scan/2: jq 1.6 does not have it
def exact_recommendation($opts):
  ($opts | to_entries | map(. + {markCount: (.value.txt | markcount)})) as $marked
  | ([$marked[].markCount] | add // 0) as $count
  | if $count == 1 then ($marked | map(select(.markCount == 1)) | first) else null end;
def cleanoption:
  demd | clean | strip | gsub(recmark; ""; "i") | strip;

# The screen's roster input (resolve_roster: the ratifying identity, the trusted authors,
# the roster App slugs) travels through the ENVIRONMENT ($ENV), not --argjson: this program
# is extracted verbatim and run standalone by tools/desk/cmd/deskinbox's parity test
# (jq -s --argjson k … --argjson n … -f prog …, with NO other args) — a new required
# --argjson would be a compile error there, on a program that test never asked to change.
# Reading via $ENV means an invocation that never sets these variables (the parity test, or
# any older caller) degrades exactly like "no roster": no class can be entered, nothing
# crashes.
def loginlist: (try fromjson catch [])
  | if type == "array" then map(select(type == "string") | ascii_downcase) else [] end;
(($ENV.ASSAY_INBOX_RATIFIER // "") | ascii_downcase) as $ratifier
| (($ENV.ASSAY_INBOX_TRUSTED_JSON // "[]") | loginlist) as $trusted
| (($ENV.ASSAY_INBOX_APPS_JSON // "[]") | loginlist) as $apps

| .[0] as $it
| .[1] as $draw
# A detail fetch that "succeeded" but did not return an object (a stub, or a future gh
# regression) must never crash the render — it is read exactly like a failed fetch: blind.
| (($draw | type) != "object") as $shapeBlind
| (if $shapeBlind then {} else $draw end) as $d
| ($shapeBlind or ($d.detailUnavailable // false)) as $blind
# HTML comments are the marker channel the desk tools write into issue bodies; they are not
# prose for the driver, so they never become Context.
| ((($d.body // "") | lines | map(select(test("^[[:space:]]*<!--") | not)))) as $bl
| (visiblelines($d.body)) as $optionLines
| (($d.body // "") | split("\n") | mayhide) as $mayHide
| def section($re): sectionin($bl; $re);

  (section("^[[:space:]]*#{1,6}[[:space:]]*(Context|Situation|Ask|Summary|Problem)\\b")) as $csec
| (if ($csec | nonblank | length) > 0 then $csec else ($bl | map(select(isheading | not))) end
   | nonblank | map(strip | demd | clean)
   | map(select(test("^[|>]") | not))
   | .[0:2]) as $ctxraw
# A detail fetch that did not land is reported AS ITSELF. An unread item is not a clear one,
# and rendering it with an empty Context would read exactly like an issue that said nothing.
| (if $blind then
     ["could-not-check: this issue's body and comments could not be read (detail fetch failed) — the item is UNREAD, not empty"]
   elif ($ctxraw | length) > 0 then $ctxraw
   else ["context not stated in the issue body — desk to fill before asking"]
   end) as $ctx
| ((($it.labels // []) | map(.name | clean))) as $labelnames
| (($labelnames | map(select(. == "urgent" or . == "needs-decision" or . == "question" or . == "help wanted"))) as $esc
   | "blocked on the driver: carries "
     + (if ($esc | length) > 0 then ($esc | join(", ")) else "no escalation label" end)) as $blocked
# The unblocks line is what makes the ordering rule legible to the driver, so it is lifted
# out even when it did not fall inside the Context section — but never twice: when the two
# body lines already carry it, adding it again just burns one of the six.
| (($bl | nonblank | map(strip | demd | clean)
    | map(select(test("^(unblocks|blocks|depends|gates)\\b"; "i")))
    | map(select(. as $x | ($ctx | index($x)) == null))
    | .[0:1])) as $unb
| ((($d.comments // []) | map(select(.body != null)))) as $cs
| ((($cs | map(select((.author.login // "") | test("\\[bot\\]$|desk"; "i"))) | last) // ($cs | last))) as $lc
| (if $lc == null then []
   else ["latest desk note (" + (($lc.author.login // "?") | clean) + "): "
         + ((($lc.body | lines | nonblank | map(strip | demd) | .[0:2] | join(" ") | clean))[0:180])]
   end) as $note
| ((($it.createdAt // "") | (try fromdateiso8601 catch null)) as $c
   | if $c == null then null else (((now - $c) / 86400) | floor) end) as $age
| ("gate: " + ($labelnames | join(", "))
   + " · age " + (if $age == null then "unknown" else (($age | tostring) + "d") end)
   + " · " + (($it.url // "") | clean)) as $gate
# 3–6 lines, by construction: at least the Context line, the blocked-on line and the gate
# line; at most two body lines plus unblocks, the desk note and the gate line.
| (($ctx + [$blocked] + $unb + $note + [$gate]) | .[0:6]) as $context

| (sectionin($optionLines; "^[[:space:]]*#{1,6}[[:space:]]*Options?\\b")) as $osec
| (optionsin($optionLines)) as $oraw
# One exact marker controls both display order and command authority; zero or multiple
# markers leave every option unlabelled and preserve source order.
| (exact_recommendation($oraw)) as $rec
| ($oraw | to_entries
   | sort_by(if ($rec != null) and (.key == $rec.key) then 0 else 1 end, .key)
   | map(.key as $sourceIndex | (.value.txt | cleanoption) as $txt
         | select($txt != "") | {sourceIndex:$sourceIndex, text:$txt})
   | to_entries
   | map(.key as $i | .value as $opt
         | {letter: (["A", "B", "C", "D"] | .[$i]), text: $opt.text,
            recommended: (($rec != null) and ($opt.sourceIndex == $rec.key))})
  ) as $opts
| (if ($opts | length) > 0 then $opts
   else [{letter: "A", text: "options not yet stated — desk to fill", recommended: false}]
   end) as $options
| (($opts | length) > 0) as $stated

# A decision-gate issue takes a ruling only with its own `Ruling-Subject:` line, so a bare
# letter is never offered there. A decision record (DR-) is ruled by naming the record.
# Mirror of deskkit's DecisionReplyShape — one wording.
| ([(($d.body // "") | scan("<!--\\s*decision-gate:\\s*(\\S+?)\\s*-->") | .[0])
    | select(startswith("DR-") | not)] | first) as $gateBrief
# The pair is usable only in the fenced block the composer prints, only for the marker's own
# brief, only as the one subject line of the issue (counted loosely, see subjectish), and only
# when mayhide clears the issue. The accepted characters are ASCII only: the lines reach a shell
# command.
| (def briefpath: gsub(":"; "/") | sub("/b-(?<n>[^/]+)\\z"; "/" + .n);
   if $gateBrief == null then null
   else [$optionLines | to_entries[]
         | select(.value | subjectish) | .key]
     | if (length != 1) or (.[0] < 2) then null
       else .[0] as $at | $optionLines[$at] as $line
       | ($line | capture("^Ruling-Subject: (?<ref>[A-Za-z0-9._:/-]+)@[0-9]+ card=(?:none|sha256:[0-9a-f]{64})\\z") // null) as $s
       | ($optionLines[$at - 1] | capture("^(?<id>[A-Za-z0-9._-]+/[A-Za-z0-9._-]+): <option>\\z") // null) as $b
       | if ($s != null) and ($b != null)
            and ($optionLines[$at - 2] == "```text") and ($optionLines[$at + 1] == "```")
            and (($s.ref | briefpath) == ($gateBrief | briefpath))
            and (("/" + ($gateBrief | briefpath)) | endswith("/" + $b.id))
            and ($mayHide | not)
         then {board: $b.id, line: $line, version: ($line | capture("@(?<v>[0-9]+) card=") | .v)} else null end
       end
   end) as $printedPair
# The gate judges the brief's current version, so the pair is offered only when the brief's own
# file ($d.briefFile, read by build_item) declares that same version; unread is not the same.
| (def briefpath: gsub(":"; "/") | sub("/b-(?<n>[^/]+)\\z"; "/" + .n);
   if $printedPair == null then null
   else (($d.briefFile // "") | gsub("\r"; "") | split("\n")) as $f
     | (if $f[0] != "---" then null else ($f[1:] | index("---")) end) as $close
     | if $close == null then null
       else $f[1:$close + 1] as $fm
       | [$fm[] | select(startswith("version:"))] as $vs
       | [$fm[] | select(startswith("brief:"))] as $bs
       | if ($vs | length) != 1 or ($bs | length) != 1 then null
         else ($vs[0] | capture("^version:[ \t]+(?<v>[1-9][0-9]*)(?:[ \t]+#.*)?[ \t]*\\z") // null) as $v
         | ($bs[0] | capture("^brief:[ \t]+[\"']?(?<b>[A-Za-z0-9._:/-]+)[\"']?(?:[ \t]+#.*)?[ \t]*\\z") // null) as $b
         | if $v == null or $b == null then null
           else ("/" + ($b.b | briefpath)) as $x | ("/" + ($gateBrief | briefpath)) as $y
           | if ($x | endswith($y)) or ($y | endswith($x)) then $v.v else null end
           end
         end
       end
   end) as $briefVersion
| (if $printedPair != null and $printedPair.version == $briefVersion then $printedPair else null end) as $gatePair
| (if $gatePair != null
   then "a bare letter is not accepted on this issue: comment with both lines of its \"How to reply\" block, replacing only <option> with the option as the issue numbers it and keeping the Ruling-Subject: line exactly, on its own line."
   elif $gateBrief != null
   then (if $printedPair == null
         then "this issue prints no usable Ruling-Subject: line, and a reply without one is refused. "
         elif $briefVersion == null
         then "do not use the reply this issue prints yet: its Ruling-Subject: line names version " + $printedPair.version + " of the brief, and the version the brief has now could not be confirmed. "
         else "do not use the reply this issue prints: its Ruling-Subject: line names version " + $printedPair.version + " of the brief, which is now at version " + $briefVersion + ", so a reply with that line is refused. "
         end) + "Ask the desk for the two-line reply for brief " + ($gateBrief | clean) + "; the desk prints it with: deskdecision ensure <brief-file> --at spec --dry-run"
   elif $stated
   then "reply with one letter (" + ($options | map(.letter) | join("/")) + ") — nothing else is needed."
   else "reply with the ruling in one line; the desk restates it as lettered options before acting."
   end) as $reply
| (if ($k + 1) < $n then "presents question " + (($k + 2) | tostring) + " of " + ($n | tostring) + "."
   else "reports the queue drained."
   end) as $next
| ("the desk records the ruling on " + $it.repo + "#" + ($it.number | tostring)
   + " as a relayed decision (never in the driver's voice), moves the escalation label per the"
   + " vocabulary, re-reads the issue to confirm the label moved, then ") as $verificationBase
| ($verificationBase + $next) as $verification

# ------------------------------------------------------------- the screen (attention-budget/15) --
# Four classes, tested in THIS order; the first that holds on POSITIVE evidence wins,
# otherwise the item is genuine. An unread item is always genuine (rendered
# could-not-check above already) — screening never fires on the absence of evidence, and
# never on evidence written by someone the roster does not trust.

# Who wrote the BODY. Only a trusted author's body is evidence for no-fork /
# reversible-default (see resolve_roster for why the body's editor needs no second check).
| ((($d.author.login // "") | ascii_downcase)) as $bodyAuthor
| (($bodyAuthor != "") and ($trusted | any(. == $bodyAuthor))) as $bodyTrusted

# --- 1. already-ruled ----------------------------------------------------------------------
# The ANCHOR is the newest ask: the last comment by a roster App (a relay, or the options put
# again), else — when no App ever commented — the body itself, and only if the body states
# options. No anchor, no ruling. to_entries FIRST, so `.key` is the comment's ORIGINAL
# position in $cs — filtering before entering would renumber the survivors and misplace it.
| def isapp: ((. // "") | ascii_downcase) as $l
    | ($apps | any(. as $s | $l == $s or $l == ($s + "[bot]") or $l == ("app/" + $s)));
  (($cs | to_entries | map(select(.value.author.login | isapp)) | last | .key) // null) as $appAnchor
| (if $appAnchor != null then $appAnchor elif $stated then -1 else null end) as $anchor
# The risk veto is $baseVeto OR riskdeclared. $baseVeto is the screen's veto as it stood
# before riskdeclared existed, lifted unchanged: the class line of the body's lines, cleaned
# of control characters only, and the one-way / irreversible term of the body. It still runs
# on the input it read then, so the veto is never narrower than that screen by
# construction. riskdeclared only adds vetoes: it reads the body AND every comment a roster
# App or trusted author wrote, since a revised proposal can declare the risk the original
# body did not. A veto only ever sends an item to the driver, so it errs the safe way.
| ((($bl | nonblank | map(strip | demd | cleanctl) | map(select(test("^class:"; "i"))) | length) > 0)
   or ($bl | join(" ") | test("\\b(one-way|irreversible)\\b"; "i"))) as $baseVeto
| ($baseVeto or
   (([($d.body // "")] + ($cs | map(select(((.author.login // "") | ascii_downcase) as $l
                                           | ($l | isapp) or ($trusted | any(. == $l)))
                                   | .body)))
    | join("\n") | riskdeclared)) as $riskVeto
# The letters a ruling may name: the body's own option letters AND the walk's re-lettering
# (the recommended option is promoted to A), so either reading of "B" is recognised.
| ((($oraw | map(.let | ascii_upcase)) + ($options | map(.letter))) | unique) as $offered
# A ruling is POSITIVE content, and nothing else: its first line names one offered option
# ("A", "B.", "Option C — …") or ratifies ("ratified", "I ratify", "approved"). A question,
# a refusal or a hold ("?", no/not/hold/wait/…), or a comment edited after posting, is not
# a ruling, whatever else it says.
| def isruling:
    ((.body // "") | lines | map(select(test("^[[:space:]]*<!--") | not))
      | nonblank | map(strip | demd | cleanctl)) as $ls
    | ($ls | join(" ")) as $all
    | ($ls[0] // "") as $first
    | ([$first | capture("^(?:[Oo]ption[[:space:]]+)?(?<l>[A-D1-4])(?:$|[.)!:,]|[[:space:]]*[—–-])")]
        | first | .l?) as $letter
    | ((.includesCreatedEdit // false) == true) as $edited
    | ($all | test("\\?")) as $asks
    | ($all | test("\\b(?:no|not|don'?t|didn'?t|won'?t|hold|wait|later|undecided|unsure|pending)\\b|n't\\b"; "i")) as $negates
    | (($edited or $asks or $negates) | not)
      and ((($letter != null) and $stated and ($offered | any(. == $letter)))
           or ($first | test("^(?:i[[:space:]]+)?(?:ratif(?:y|ied)|approved?)\\b"; "i")));
  (if ($ratifier == "") or ($ratifier | test("\\[bot\\]$|^app/")) or ($anchor == null) then []
   else ($cs | to_entries | map(select(.key > $anchor))
         | map(select(((.value.author.login // "") | ascii_downcase) == $ratifier)))
   end) as $ratifierAfter
# The ratifier's LATEST word after the anchor decides: "A" followed by "actually, hold" is
# not a ruling.
| (($ratifierAfter | last | .value) // null) as $lastRatifier
| (($lastRatifier != null) and ($lastRatifier | isruling)) as $isRuled
| (if $isRuled then $lastRatifier else null end) as $rulingComment

# --- 2. no-fork ----------------------------------------------------------------------------
# An Options section that parses to ONE entry and holds no second list line, or — only when
# there is NO Options section — a fork-test block with exactly one `option:` line. A stray
# "Option:" prose line never overrides a parsed Options section.
| (($optionLines | map(select(test("^[[:space:]]*#{1,6}[[:space:]]*Options?\\b"; "i"))) | length) > 0) as $hasOptionsHeading
| ($osec | nonblank | map(strip)
   | map(select(test("^(?:[-*+][[:space:]]|(?:\\*\\*)?[A-Za-z0-9][.)])"))) | length) as $osecListLines
| ($hasOptionsHeading and (($opts | length) == 1) and ($osecListLines <= 1)) as $optionsSingle
| ($optionLines | nonblank | map(strip | demd | cleanctl) | map(select(test("^option:"; "i"))) | length) as $forkOptionCount
| (($hasOptionsHeading | not) and ($forkOptionCount == 1)) as $forkSingle
| ($bodyTrusted and ($optionsSingle or $forkSingle) and ($riskVeto | not)) as $isNoFork

# --- 3. reversible-default -----------------------------------------------------------------
| ($bl | nonblank | map(strip | demd | cleanctl)) as $blc
| ($blc | map(select(test("^caught-by:"; "i"))) | .[0:1]) as $caughtByLines
| ((($caughtByLines[0] // "") | sub("^caught-by:[[:space:]]*"; ""; "i") | .[0:60])) as $caughtByValue
| ((($caughtByLines | length) > 0) and ($caughtByValue != "")
   and (($caughtByValue | test("^nothing\\b"; "i")) | not)) as $hasCaughtByNonNothing
| ($blc | map(select(test("^default:"; "i"))) | .[0:1]) as $defaultLines
| ((($defaultLines[0] // "") | sub("^default:[[:space:]]*"; ""; "i") | .[0:60])) as $defaultValue
| ((($defaultLines | length) > 0) and ($defaultValue != "")) as $hasDefaultLine
| (($blc | map(select(test("^class:"; "i"))) | length) == 0) as $noClassLine
| (($bl | join(" ") | test("\\b(one-way|irreversible)\\b"; "i")) | not) as $noOneWayTerm
| ($bodyTrusted and $hasCaughtByNonNothing and $hasDefaultLine and $noClassLine and $noOneWayTerm and ($riskVeto | not)) as $isReversibleDefault

| (if $blind then "genuine"
   elif $isRuled then "already-ruled"
   elif $isNoFork then "no-fork"
   elif $isReversibleDefault then "reversible-default"
   else "genuine"
   end) as $class

# The evidence line names what put the item there, from the item itself: the ruling
# comment's date and author, the PARSED default and its gate — never a guessed letter.
| (if $class == "already-ruled" then
     "ruled — flag for relabel/close (" + (($rulingComment.createdAt // "date unknown") | clean)
     + ", by " + (($rulingComment.author.login // "?") | clean) + ")"
   elif $class == "no-fork" then
     "no fork — desk proceeds or re-routes"
   elif $class == "reversible-default" then
     "proceeding on default " + ($defaultValue | clean) + "; veto by declining the gate (caught-by: " + ($caughtByValue | clean) + ")"
   else ""
   end) as $classEvidence

# ------------------------------------------------- the recommended option's command --
# Reply shape carries a copy-pasteable command that records the RECOMMENDED option, but only
# where a TRUSTED author's issue visibly states the ruling phrase. Every gate must hold, else
# the line is `not derivable — desk to fill`: this program never composes a ruling, and never
# turns text a stranger wrote, or text the issue page does not show, into one.
#   a. the body author is trusted ($bodyTrusted): anyone can open an issue on a public repo,
#      so an untrusted body is never evidence (see resolve_roster);
#   b. there is a recommended letter, and the ruling names it. The letter is the ORIGINAL
#      letter (the walk re-letters it A) of the one visible option carrying the exact
#      standalone "(recommended)" marker; the visible Options equal the ones the walk shows.
#      With no Options section, the recommendation is a fork-test `default:` naming one of
#      the block's own `option:` letters. The ruling is the first double-quoted phrase in a "How to
#      answer" (or "How to reply" / "How to respond") section that names that letter
#      ("A", "B — drop it", "ratify B"), else the fork-test default when its letter is the
#      recommended one, verbatim;
#   c. the phrase is VISIBLE: HTML comments (multi-line and unterminated ones included) and
#      Markdown link-reference definitions, which GitHub does not render, are cut out of
#      the body first; then mayhide must clear the issue, and every line the ruling rests on
#      must read the same after surelines. These two checks only withdraw a command: they
#      never choose another phrase, option or default line;
#   d. the ruling holds no \p{Cf} format character (a bidi override or zero-width
#      character makes the displayed command differ from the posted bytes) and no
#      `<placeholder>` (template text is not a ruling).
# The command fails CLOSED on identity: it reads the driver's own token into a variable and
# runs `gh` only when that read succeeded with a non-empty token. An empty GH_TOKEN makes gh
# fall back to whichever account is active, so the bare `GH_TOKEN="$(…)" gh …` form would
# post under that account when the lookup fails; this form posts nothing instead. The login
# comes from $DRIVER_LOGIN when it is set and login-shaped (\z: a trailing newline is not);
# otherwise the `<driver-login>` placeholder stays for the desk to fill. The ruling is
# single-quoted for the shell (@sh), so a `$`, a backtick or a quote inside it stays text.
| def optletter:
    [capture("^(?:[Oo]ption[[:space:]]+)?(?<l>[A-Da-d1-4])(?:$|[.)!:,]|[[:space:]]*[—–-])") | .l | ascii_upcase] | first;
  def phraseletter:
    sub("^(?:[Ii][[:space:]]+)?(?:[Rr]atif(?:y|ied)|[Aa]pproved?)[[:space:]:,]+"; "") | optletter;
  # The first phrase naming letter $l in the answer section of $ls, with its line number.
  def answerin($ls; $l):
    "^[[:space:]]*#{1,6}[[:space:]]*How[[:space:]]+to[[:space:]]+(answer|reply|respond)\\b" as $re
    | (($ls | map(test($re; "i")) | index(true)) // 0) as $h
    | [sectionin($ls; $re) | to_entries[] | .key as $i | .value
        | demd | cleanctl
        | scan("[\"“]([^\"“”]+)[\"”]") | .[0] | strip
        | select(. != "")
        | select(phraseletter == $l) | {at: ($h + 1 + $i), text: .}] | first;
  def forkletters: map(strip | demd | cleanctl | select(test("^option:"; "i")) | sub("^option:[[:space:]]*"; ""; "i") | optletter | select(. != null));
  # Option marks as the page numbers them: A, B, C… or 1, 2, 3…, each once and in order.
  def inorder($ls):
    [sectionin($ls; "^[[:space:]]*#{1,6}[[:space:]]*Options?\\b")[]
      | capture("^[[:space:]]*(?:[-*+][[:space:]]*)?(?:\\*\\*)?(?<m>[A-Za-z]|[0-9]+)[.)][[:space:]]") | .m | ascii_upcase] as $m
    | ($m == [range(1; ($m | length) + 1) | tostring]) or ($m == [range(65; ($m | length) + 65) | [.] | implode]);
  # Visible lines only: HTML comments and Markdown link-reference definitions
  # (`[//]: # "…"`) are not rendered by GitHub.
  ($optionLines | map(if test("^ {0,3}\\[[^\\]]+\\]:") then "" else . end)) as $vis
| ($optionLines | surelines) as $sure
| ($vis | nonblank | map(strip | demd | cleanctl)) as $visc
| ($vis | forkletters) as $forkLetters
| ((($visc | map(select(test("^default:"; "i"))) | .[0]) // "") | sub("^default:[[:space:]]*"; ""; "i") | strip) as $defaultFull
| ($defaultFull | optletter) as $defaultLetter
| (($vis | map(strip | demd | cleanctl | test("^default:"; "i")) | index(true)) // -1) as $defaultAt
| (($defaultLetter != null) and ($forkLetters | any(. == $defaultLetter))) as $defaultNamesFork
| optionsin($vis) as $voraw
| (exact_recommendation($voraw)) as $visibleRec
# The command uses the same visible parse and exact-marker helper as the walk. A mismatch or
# ambiguous/missing marker fails closed rather than composing a command for an invented choice.
| (if ($voraw != $oraw) or ($visibleRec != $rec) then null
   elif ($visibleRec != null) and (($visibleRec.value.txt | cleanoption) != "")
   then ($visibleRec.value.let | ascii_upcase)
   elif (($voraw | length) == 0) and $defaultNamesFork then $defaultLetter
   else null
   end) as $recLetter
| (if $recLetter == null then null else answerin($vis; $recLetter) end) as $answer
| (optionsin($sure)) as $sraw
| (if ($voraw | length) == 0 then ($sure | forkletters | any(. == $recLetter)) and ($sure[$defaultAt] == $vis[$defaultAt])
   else ($sraw | map(.let)) == ($voraw | map(.let)) and (exact_recommendation($sraw) | .key?) == ($visibleRec | .key?) and inorder($vis)
   end) as $sureRec
| (if ($bodyTrusted | not) or ($recLetter == null) or $mayHide or ($sureRec | not) then null
   elif $answer != null then (if answerin($sure; $recLetter) == $answer then $answer.text else null end)
   elif $defaultNamesFork and ($defaultLetter == $recLetter) and ($sure[$defaultAt] == $vis[$defaultAt]) then $defaultFull
   else null
   end
   | if (. != null) and ((test("\\p{Cf}") or test("<[^>]*>")) | not) then . else null end) as $rulingText
| (($ENV.DRIVER_LOGIN // "") as $dl
   | if ($dl | test("^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})\\z")) then $dl else "<driver-login>" end) as $driverLogin
# On a decision-gate issue the body is the issue's own two-line reply ($gatePair): its board id
# line with the ruling in place of `<option>`, then its subject line copied whole; without that
# pair there is no command. The lines are separate printf arguments, so the command stays on one
# line. They go through a variable because an interactive bash 3.2 (macOS) expands `!` even in
# single quotes once those sit inside double quotes: ruling text must never be placed there.
| (if $rulingText == null then null
   elif $gateBrief == null then {pre: "", arg: ($rulingText | @sh)}
   elif $gatePair == null then null
   else {pre: ("b=$(printf '%s\\n' " + (($gatePair.board + ": " + $rulingText) | @sh) + " " + ($gatePair.line | @sh) + ") && "),
         arg: "\"$b\""}
   end) as $commandBody
| (if $commandBody == null then "not derivable — desk to fill"
   else $commandBody.pre + "t=\"$(gh auth token --user " + $driverLogin + ")\" && [ -n \"$t\" ] && GH_TOKEN=\"$t\" gh issue comment "
        + ($it.number | tostring) + " -R " + $it.repo + " --body " + $commandBody.arg
   end) as $command

| {
    repo: $it.repo,
    number: $it.number,
    url: (($it.url // "") | clean),
    title: ((($it.title // "") | clean | demd)),
    labels: $labelnames,
    ageDays: $age,
    index: ($k + 1),
    total: $n,
    header: ($it.repo + "#" + ($it.number | tostring)
             + " — question " + (($k + 1) | tostring) + " of " + ($n | tostring)),
    context: $context,
    options: $options,
    optionsStated: $stated,
    reply: $reply,
    command: $command,
    verificationBase: $verificationBase,
    verification: $verification,
    unread: $blind,
    class: $class,
    classEvidence: $classEvidence
  }
JQFMT
}

# add_brief_file <owner/repo> <number> — add to $TMP_DETAIL, as .briefFile, the file of the brief
# the issue's decision-gate marker names, read at the default branch of the issue's repository.
# The stream README's one link names the file. A brief that cannot be read is said so on stderr
# and left out: the program then offers no reply line for the item, and the item still renders.
add_brief_file() {
  local repo="$1" number="$2" id stream num dir readme file text
  : > "$TMP_ERR"
  id=$(jq -r '[(.body // "") | scan("<!--\\s*decision-gate:\\s*(\\S+?)\\s*-->") | .[0]
               | select(startswith("DR-") | not)] | (first // "")
              | gsub(":"; "/")
              | (capture("(?:^|/)(?<s>[A-Za-z0-9][A-Za-z0-9._-]*)/(?:b-)?(?<n>[0-9]+[a-z]?)\\z") // null)
              | if . == null then "" else .s + " " + .n end' "$TMP_DETAIL") || id=""
  [[ -n "$id" ]] || return 0
  stream=${id% *} num=${id#* }
  dir="repos/$repo/contents/docs/streams/$stream"
  if readme=$(gh api -H 'Accept: application/vnd.github.raw' "$dir/README.md" 2>"$TMP_ERR") \
     && file=$(printf '%s\n' "$readme" | grep -oE "\]\((\./)?brief-$num-[A-Za-z0-9._-]+\.md" \
               | sed -e 's/^](//' -e 's|^\./||' | sort -u) \
     && [[ "$file" != *$'\n'* ]] \
     && text=$(gh api -H 'Accept: application/vnd.github.raw' "$dir/$file" 2>"$TMP_ERR") \
     && text=$(printf '%s' "$text" | jq -Rs '{briefFile: .}' | jq -s '.[0] + .[1]' "$TMP_DETAIL" -); then
    printf '%s' "$text" > "$TMP_DETAIL"
  else
    printf 'assay-inbox: could not read brief %s/%s for %s#%s, so its reply line is not confirmed: %s\n' \
      "$stream" "$num" "$repo" "$number" "$(tr '\n' ' ' <"$TMP_ERR" | grep . || echo 'the stream README links no single file for it')" >&2
  fi
}

# build_item <0-based index> — fetch the issue detail (author, body, comments) and append the
# rendered item to $TMP_ITEMS. A detail fetch is a READ (`gh issue view`), one per item. The
# screen needs every item READ to classify it, so every mode that classifies — the table,
# --walk and --html — makes one such call per queued item; only `--no-screen` (table: none;
# --walk: just the one item printed) and --flow skip them. A failed detail fetch leaves that
# item unread (genuine, could-not-check) and makes the run exit 2, in the table too.
build_item() {
  local idx="$1" repo number detail gh_status one merged
  repo=$(jq -r --argjson i "$idx" '.[$i].repo' "$TMP_SORTED")
  number=$(jq -r --argjson i "$idx" '.[$i].number' "$TMP_SORTED")
  jq --argjson i "$idx" '.[$i]' "$TMP_SORTED" > "$TMP_ONE"

  if detail=$(gh issue view "$number" --repo "$repo" --json author,body,comments 2>"$TMP_ERR"); then
    :
  else
    gh_status=$?
    query_failures=$((query_failures + 1))
    printf 'assay-inbox: DETAIL FETCH FAILED for %s#%s (gh exit %s): %s\n' \
      "$repo" "$number" "$gh_status" "$(tr '\n' ' ' <"$TMP_ERR")" >&2
    detail=""
  fi
  [[ -z "$detail" ]] && detail='{"detailUnavailable":true}'
  printf '%s' "$detail" > "$TMP_DETAIL"
  case "$detail" in *Ruling-Subject:*) add_brief_file "$repo" "$number" ;; esac

  # The screen's inputs ride the ENVIRONMENT ($ASSAY_INBOX_RATIFIER / _TRUSTED_JSON /
  # _APPS_JSON), not a new --argjson: this exact invocation shape (jq -s --argjson k …
  # --argjson n … -f prog itemfile detailfile) is what tools/desk/cmd/deskinbox's parity
  # test replicates against the extracted program, and it passes none of them — see the
  # program's own comment.
  one=$(ASSAY_INBOX_RATIFIER="$RATIFIER" \
        ASSAY_INBOX_TRUSTED_JSON="$TRUSTED_JSON" \
        ASSAY_INBOX_APPS_JSON="$APPS_JSON" \
        jq -s --argjson k "$idx" --argjson n "$item_count" -f "$TMP_FMT" "$TMP_ONE" "$TMP_DETAIL")
  merged=$(jq -s '.[0] + [.[1]]' "$TMP_ITEMS" <(printf '%s' "$one"))
  printf '%s' "$merged" > "$TMP_ITEMS"
}

render_walk() {
  jq -r '
    .[0]
    | [ .header,
        "",
        "Context",
        (.context[] | "  - " + .),
        "",
        "Options",
        (.options[] | "  " + .letter + ". " + .text
                      + (if .recommended then "   [recommended]" else "" end)),
        "",
        "Reply shape",
        "  " + .reply,
        "  command: " + (.command // "not derivable — desk to fill"),
        "",
        "Verification",
        "  " + .verification
      ] | .[]
  ' "$TMP_ITEMS"
}

# render_walk_genuine <k 1-based> <n genuine-total> — the screened walk's rendering: the
# Kth GENUINE item in $TMP_ITEMS (built over the WHOLE queue), renumbered so "question k of
# n" counts genuine items only, per the screen's own numbering rule. header/verification are
# rebuilt from scratch here rather than reused from the per-item build, which numbered
# against the FULL queue — .verificationBase (the sentence up to "... then ") is the seam
# that lets this reuse the rest of that sentence without a fragile string edit.
render_walk_genuine() {
  local k="$1" n="$2"
  jq -r --argjson k "$k" --argjson n "$n" '
    [.[] | select(.class == "genuine")] as $g
    | $g[$k - 1] as $item
    | ($item.repo + "#" + ($item.number | tostring)
       + " — question " + ($k | tostring) + " of " + ($n | tostring)) as $header
    | (if $k < $n then "presents question " + (($k + 1) | tostring) + " of " + ($n | tostring) + "."
       else "reports the queue drained."
       end) as $next
    | ($item.verificationBase + $next) as $verification
    | [ $header,
        "",
        "Context",
        ($item.context[] | "  - " + .),
        "",
        "Options",
        ($item.options[] | "  " + .letter + ". " + .text
                      + (if .recommended then "   [recommended]" else "" end)),
        "",
        "Reply shape",
        "  " + $item.reply,
        "  command: " + ($item.command // "not derivable — desk to fill"),
        "",
        "Verification",
        "  " + $verification
      ] | .[]
  ' "$TMP_ITEMS"
}

# render_screened — the full list of items THIS run screened out (--walk --screened): one
# line per item, repo#number / class / the evidence line that put it there. Never filters
# by anything but class != genuine — nothing screened is ever left off this list.
render_screened() {
  jq -r '
    .[] | select(.class != "genuine")
    | (.repo + "#" + (.number | tostring)) as $ref
    | [$ref, .class, .classEvidence] | @tsv
  ' "$TMP_ITEMS" | while IFS=$'\t' read -r ref cls ev; do
    printf '%-28s %-20s %s\n' "$ref" "$cls" "$ev"
  done
}

# The page is ONE file with no dependencies: inline CSS, no <script>, no src=, no @import,
# no url() — the only URLs it carries are the issue links themselves. That is what lets the
# desk hand the driver a file (or publish it) with nothing else attached, and it is asserted
# by the test suite rather than left as an intention.
write_html_program() {
  cat > "$TMP_HTML" <<'JQHTML'
def esc: tostring | @html;

# ------------------------------------------------------------------ the flow diagram --
# An INLINE SVG, drawn from the same flow model the terminal table reads. It carries no
# script, no external asset and no url() — every colour is a CSS custom property defined in
# the page's own <style>, so the diagram follows prefers-color-scheme with the rest of the
# page and needs no second palette.
#
# The SVG is never the only carrier: an equivalent <table> follows it with the same numbers.
# A diagram a screen reader cannot read is a diagram half the audience does not get, and
# `role="img"` plus a <title>/<desc> pair only names the picture — it does not convey seven
# stages of figures.
def BOXW: 116; def GAP: 36; def PITCH: 152; def BOXH: 66; def GUTTER: 132; def ROWH: 96;
def svgw: GUTTER + (7 * BOXW) + (6 * GAP) + 12;

def num($v): if $v == null then "n/a" else ($v | tostring) end;
def rat($v): if $v == null then "n/a" else ((($v * 100) | round) / 100 | tostring) end;

# Arrow thickness is the last period's flow, clamped so one busy window cannot draw a bar
# across the page. A weight that could not be read is drawn DASHED and thin — visibly not a
# measurement, rather than a thin line that reads as "almost nothing moved".
def stroke($w):
  if $w == null then 1.2
  else ((if $w < 0 then -$w else $w end) as $m
        | 1.4 + (if $m > 24 then 24 else $m end) / 24 * 4.6)
  end;

def stagebox($s; $k; $top):
  (GUTTER + ($k * PITCH)) as $x
  | (if $s.isBottleneck then "box bneck"
     elif $s.count == null and ($s.na // "") != "" then "box na"
     elif $s.count == null then "box blind"
     else "box" end) as $cls
  | [ "<g>",
      "<rect class=\"" + $cls + "\" x=\"\($x)\" y=\"\($top)\" width=\"\(BOXW)\" height=\"\(BOXH)\" rx=\"7\"/>",
      "<text class=\"st\" x=\"\($x + BOXW / 2)\" y=\"\($top + 17)\">" + ($s.stage | esc) + "</text>",
      (if $s.count == null and ($s.na // "") != "" then
         "<text class=\"nat\" x=\"\($x + BOXW / 2)\" y=\"\($top + 41)\">n/a here</text>"
       elif $s.count == null
       then "<text class=\"cnc\" x=\"\($x + BOXW / 2)\" y=\"\($top + 41)\">could-not-check</text>"
       else "<text class=\"ct\" x=\"\($x + BOXW / 2)\" y=\"\($top + 44)\">"
            + ($s.count | esc) + (if $s.countPartial then "+" else "" end) + "</text>" end),
      "<text class=\"sub\" x=\"\($x + BOXW / 2)\" y=\"\($top + 58)\">"
        + (if $s.slots == null then "no pool"
           elif ($s.queueBlind // "") != "" then ("? of " + num($s.slots) + " slots")
           else (num($s.queue) + "/" + num($s.slots) + " · r " + rat($s.ratio)) end | esc)
        + "</text>",
      (if $s.isBottleneck
       then "<text class=\"tag\" x=\"\($x + BOXW / 2)\" y=\"\($top - 4)\">bottleneck</text>"
       else empty end),
      "</g>" ];

# The arrowhead is an explicit <path>, not a <marker> + marker-end. A marker reference is
# spelled `url(#id)`, and the page's self-containedness test forbids `url(` outright — a
# blunt rule, but the right one to keep blunt: it is the assertion that nothing on this page
# can fetch anything, and weakening it to admit same-document fragments would make it a rule
# about syntax rather than about fetching. Two more path elements is a cheap price.
def arrow($a; $k; $top):
  (GUTTER + ($k * PITCH) + BOXW) as $x1
  | (GUTTER + (($k + 1) * PITCH)) as $x2
  | ($top + (BOXH / 2)) as $y
  | [ "<line class=\"" + (if $a.weight == null then "arr dash" else "arr" end) + "\""
      + " x1=\"\($x1)\" y1=\"\($y)\" x2=\"\($x2 - 8)\" y2=\"\($y)\""
      + " stroke-width=\"\(stroke($a.weight))\"/>",
      "<path class=\"ahp\" d=\"M \($x2 - 9) \($y - 4.5) L \($x2) \($y) L \($x2 - 9) \($y + 4.5) z\"/>",
      (if $a.weight == null then empty
       else "<text class=\"wt\" x=\"\(($x1 + $x2) / 2)\" y=\"\($y - 6)\">" + ($a.weight | esc) + "</text>"
       end) ];

def flowrow($row; $i):
  (12 + ($i * ROWH) + 18) as $top
  | [ "<text class=\"cell\" x=\"8\" y=\"\($top + BOXH / 2)\">"
      + ((if $row.fleet then "fleet" else $row.cell end) | esc) + "</text>",
      ($row.stages | to_entries | map(stagebox(.value; .key; $top)) | flatten | .[]),
      ($row.arrows | to_entries | map(arrow(.value; .key; $top)) | flatten | .[]) ];

def flowsvg($f):
  ($f.rows | length) as $n
  | (12 + ($n * ROWH) + 14) as $h
  | [ "<svg class=\"flow\" viewBox=\"0 0 \(svgw) \($h)\" role=\"img\""
      + " aria-labelledby=\"flowt flowd\" preserveAspectRatio=\"xMinYMin meet\">",
      "<title id=\"flowt\">Pipeline flow by stage</title>",
      "<desc id=\"flowd\">Seven stages left to right — intake, todo, in-progress, review, "
      + "implemented, verified, done — each box carrying the count now, the owning loop's "
      + "queue against its pool slots, and the ratio. The same figures follow in the table "
      + "below this diagram.</desc>",
      ($f.rows | to_entries | map(flowrow(.value; .key)) | flatten | .[]),
      "</svg>" ];

def flowtable($f):
  [ ($f.rows[]
     | "<h3>" + ((if .fleet then "fleet" else "cell " + .cell end) | esc)
       + (if .sha == "" then "" else " <span class=\"sha\">board " + (.sha | esc) + "</span>" end)
       + "</h3>",
       "<div class=\"scroll\"><table>",
       "<caption>Stage counts" + (if .fleet then " across every cell read" else " for this cell" end)
       + " — the same figures the diagram draws.</caption>",
       "<thead><tr><th scope=\"col\">Stage</th><th scope=\"col\">What it holds</th>"
       + "<th scope=\"col\">Count</th><th scope=\"col\">Queue</th><th scope=\"col\">Slots</th>"
       + "<th scope=\"col\">Ratio</th><th scope=\"col\">Dwell</th><th scope=\"col\">Source</th></tr></thead>",
       "<tbody>",
       (.stages[]
        | "<tr" + (if .isBottleneck then " class=\"bn\"" else "" end) + ">"
          + "<th scope=\"row\">" + (.stage | esc) + (if .isBottleneck then " <span class=\"rec\">bottleneck</span>" else "" end) + "</th>"
          + "<td>" + (.label | esc) + "</td>"
          + "<td class=\"n\">" + (if .count == null and (.na // "") != "" then "<span class=\"nax\">n/a</span>"
                                  elif .count == null then "<span class=\"cncx\">could-not-check</span>"
                                  else (.count | esc) + (if .countPartial then " <abbr title=\"at least: one or more cells were unread\">+</abbr>" else "" end) end) + "</td>"
          + "<td class=\"n\">" + (if (.queueBlind // "") != ""
                                  then "<span class=\"cncx\" title=\"" + (.queueBlind | esc) + "\">could-not-check</span>"
                                  else (num(.queue) | esc) end) + "</td>"
          + "<td class=\"n\">" + (num(.slots) | esc) + "</td>"
          + "<td class=\"n\">" + (rat(.ratio) | esc) + "</td>"
          + "<td class=\"n\">" + ((if .dwell == "" then "—" else .dwell end) | esc) + "</td>"
          + "<td class=\"src\">" + ((if .count == null and (.na // "") != "" then .na
                                     elif .count == null then .blind
                                     elif .countSource == "" then (.capacityNote // "")
                                     else .countSource end) | esc) + "</td></tr>"),
       "</tbody></table></div>",
       (if (.capacityNote // "") == "" then empty
        else "<p class=\"flowmeta\">" + (.capacityNote | esc) + "</p>" end),
       "<p class=\"flowmeta\">Flow in the window: arrivals <b>" + (num(.arrivals) | esc)
       + "</b> into the pipeline, completions <b>" + (num(.completions) | esc) + "</b> out of it"
       + (if .flowBlind == "" then "" else " — <span class=\"cncx\">" + (.flowBlind | esc) + "</span>" end)
       + ". Interior steps: <span class=\"cncx\">"
       + ((.arrows | map(select(.from == "todo")) | first | .blind) | esc) + "</span></p>",
       "<p class=\"flowmeta\">Dwell-weighted constraint (Theory of Constraints, WIP × dwell): <b>"
       + ((if .constraint == "" then "n/a" else .constraint end) | esc) + "</b> — "
       + (.constraintSource | esc) + "</p>") ];

def flowsection($f):
  [ "<section class=\"flow-sec\">",
    "<h2>Flow — how the system is performing</h2>",
    "<p class=\"meta\">asOf " + ($f.asOf | esc) + " · window " + ($f.since | esc)
      + " · read " + ($f.stagesRead | esc) + " of " + ($f.stagesTotal | esc)
      + " capacity stages · " + ($f.cellCount | esc) + " cell(s)</p>",
    (flowsvg($f) | .[]),
    "<p class=\"legend\">Arrow thickness is the flow measured for the window; a dashed arrow "
      + "is a step no reader measures. A box outlined in the alert colour is a stage whose "
      + "reader failed — could-not-check, never zero. A faintly dotted box is a figure that "
      + "does not exist at that granularity, which is not the same thing.</p>",
    ("<p class=\"advice\"><b>" + ($f.bottleneck | if . == "" then "no bottleneck named" else . end | esc)
      + "</b> — " + ($f.advice | esc) + "</p>"),
    (flowtable($f) | .[]),
    "<h3>Where these numbers come from</h3>",
    "<ul>",
    ($f.sources[] | "<li>" + esc + "</li>"),
    "</ul>",
    (if ($f.blind | length) > 0 then
       "<h3>Could not check</h3>", "<ul class=\"cnclist\">", ($f.blind[] | "<li>" + esc + "</li>"), "</ul>"
     else empty end),
    "<p class=\"honest\">" + ($f.note | esc) + "</p>",
    "</section>" ];

# The model arrives via --slurpfile rather than --argjson: it is a whole document, and
# `--argjson flow "$(cat …)"` would push every byte of it through argv.
($flowdoc[0]) as $flow
|
[
  "<!doctype html>",
  "<html lang=\"en\">",
  "<head>",
  "<meta charset=\"utf-8\">",
  "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">",
  ("<title>" + (if $flowonly then "Assay inbox — pipeline flow" else "Assay inbox — decisions waiting" end) + "</title>"),
  "<style>",
  ":root{color-scheme:light dark;--bg:#fbfaf7;--fg:#1b1a17;--card:#fff;--line:#e3e0d8;--muted:#6b6860;--accent:#8a5a2b;--recfg:#12603a;--recbg:#e3f3e9;--bnfg:#8c3b12;--bnbg:#fbe9de;--cnc:#8c3b12;--grid:#cfcbc1}",
  "@media (prefers-color-scheme:dark){:root{--bg:#131310;--fg:#eae7e0;--card:#1d1d18;--line:#34332c;--muted:#a09c92;--accent:#d9a066;--recfg:#8ad9ac;--recbg:#1b3327;--bnfg:#f0a97a;--bnbg:#3a2317;--cnc:#f0a97a;--grid:#4a483f}}",
  "*{box-sizing:border-box}",
  "body{margin:0;padding:2rem 1rem;background:var(--bg);color:var(--fg);font:16px/1.55 ui-sans-serif,system-ui,-apple-system,\"Segoe UI\",Roboto,Helvetica,Arial,sans-serif}",
  "main{max-width:54rem;margin:0 auto}",
  "h1{font-size:1.5rem;margin:0 0 .25rem}",
  "p.meta{margin:0 0 2rem;color:var(--muted);font-size:.85rem}",
  "article.card{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:1.1rem 1.25rem;margin:0 0 1.25rem}",
  "article.card h2{font-size:1.05rem;margin:0 0 .1rem;font-weight:650}",
  "article.card h2 a{color:var(--accent);text-decoration:none}",
  "article.card h2 a:hover{text-decoration:underline}",
  "p.title{margin:0 0 .9rem;color:var(--muted);font-size:.9rem}",
  "h3{font-size:.72rem;letter-spacing:.09em;text-transform:uppercase;color:var(--muted);margin:1rem 0 .35rem;font-weight:700}",
  "ul{margin:0;padding-left:1.15rem}",
  "ul li{margin:.15rem 0}",
  "ul.opts{list-style:none;padding-left:0}",
  "ul.opts li{margin:.3rem 0}",
  "span.rec{color:var(--recfg);background:var(--recbg);border-radius:999px;padding:.05rem .5rem;font-size:.72rem;font-weight:700;white-space:nowrap}",
  "p.unread{color:var(--accent);font-weight:600}",
  "p.cls{color:var(--muted);font-size:.82rem;margin:0 0 .8rem}",
  "p.empty{color:var(--muted)}",
  "section.flow-sec{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:1.1rem 1.25rem;margin:2rem 0 1.25rem}",
  "section.flow-sec h2{font-size:1.15rem;margin:0 0 .2rem}",
  "svg.flow{display:block;width:100%;height:auto;margin:.9rem 0 .3rem;overflow:visible}",
  "svg.flow .box{fill:var(--bg);stroke:var(--line);stroke-width:1.2}",
  "svg.flow .box.bneck{stroke:var(--bnfg);stroke-width:2.4;fill:var(--bnbg)}",
  "svg.flow .box.blind{stroke:var(--cnc);stroke-dasharray:5 4;fill:none}",
  "svg.flow .box.na{stroke:var(--line);stroke-dasharray:2 4;fill:none}",
  "svg.flow text{font:11px ui-sans-serif,system-ui,sans-serif;fill:var(--fg)}",
  "svg.flow .st{font-size:10.5px;fill:var(--muted);text-anchor:middle;letter-spacing:.03em}",
  "svg.flow .ct{font-size:21px;font-weight:700;text-anchor:middle}",
  "svg.flow .cnc{font-size:9.5px;fill:var(--cnc);text-anchor:middle;font-weight:700}",
  "svg.flow .nat{font-size:9.5px;fill:var(--muted);text-anchor:middle}",
  "svg.flow .sub{font-size:9.5px;fill:var(--muted);text-anchor:middle}",
  "svg.flow .tag{font-size:9px;fill:var(--bnfg);text-anchor:middle;font-weight:700;letter-spacing:.06em}",
  "svg.flow .cell{font-size:11px;fill:var(--muted);font-weight:600}",
  "svg.flow .arr{stroke:var(--grid);fill:none}",
  "svg.flow .arr.dash{stroke-dasharray:4 4}",
  "svg.flow .ahp{fill:var(--grid);stroke:none}",
  "svg.flow .wt{font-size:9px;fill:var(--muted);text-anchor:middle}",
  "div.scroll{overflow-x:auto;margin:.5rem 0 .2rem}",
  "table{border-collapse:collapse;width:100%;font-size:.82rem}",
  "caption{caption-side:top;text-align:left;color:var(--muted);font-size:.76rem;padding:.2rem 0 .4rem}",
  "th,td{border-bottom:1px solid var(--line);padding:.3rem .5rem;text-align:left;vertical-align:top}",
  "thead th{color:var(--muted);font-size:.72rem;text-transform:uppercase;letter-spacing:.06em}",
  "td.n,th.n{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}",
  "td.src{color:var(--muted);font-size:.74rem}",
  "tr.bn th,tr.bn td{background:var(--bnbg)}",
  "tr.bn span.rec{color:var(--bnfg);background:transparent;padding:0}",
  "span.cncx{color:var(--cnc);font-weight:600}",
  "span.nax{color:var(--muted)}",
  "span.sha{color:var(--muted);font-weight:400;font-size:.78rem}",
  "p.legend,p.flowmeta{color:var(--muted);font-size:.78rem;margin:.35rem 0}",
  "p.advice{margin:.5rem 0 .2rem;font-size:.88rem}",
  "p.honest{color:var(--muted);font-size:.78rem;font-style:italic;margin:.9rem 0 0;border-top:1px solid var(--line);padding-top:.7rem}",
  "ul.cnclist li{color:var(--cnc)}",
  "</style>",
  "</head>",
  "<body>",
  "<main>",
  (if $flowonly then empty else "<h1>Decisions waiting on the driver</h1>" end),
  (if $flowonly then empty else ("<p class=\"meta\">" + ($summary | esc) + "</p>") end),
  (if $flowonly then "<h1>Pipeline flow</h1>" else empty end),
  (if $flowonly or length > 0 then empty
   else "<p class=\"empty\">Nothing is waiting on the driver right now.</p>" end),
  ( if $flowonly then empty else .[] end
    | "<article class=\"card\">",
      ("<h2><a href=\"" + (.url | esc) + "\">" + (.repo | esc) + "#" + (.number | esc)
        + "</a> — question " + (.index | esc) + " of " + (.total | esc) + "</h2>"),
      ("<p class=\"title\">" + (.title | esc) + "</p>"),
      (if .unread then "<p class=\"unread\">could-not-check: this item was not read</p>" else empty end),
      (if .class then
         "<p class=\"cls\">Class: " + (.class | esc)
         + (if (.classEvidence // "") != "" then " — " + (.classEvidence | esc) else "" end) + "</p>"
       else empty end),
      "<h3>Context</h3>",
      "<ul>",
      (.context[] | "<li>" + esc + "</li>"),
      "</ul>",
      "<h3>Options</h3>",
      "<ul class=\"opts\">",
      (.options[]
        | "<li><b>" + (.letter | esc) + ".</b> " + (.text | esc)
          + (if .recommended then " <span class=\"rec\">recommended</span>" else "" end)
          + "</li>"),
      "</ul>",
      "<h3>Reply shape</h3>",
      ("<p>" + (.reply | esc) + "</p>"),
      ("<p class=\"cmd\">command: <code>" + ((.command // "not derivable — desk to fill") | esc) + "</code></p>"),
      "<h3>Verification</h3>",
      ("<p>" + (.verification | esc) + "</p>"),
      "</article>"
  ),
  (if $flow == null then empty else (flowsection($flow) | .[]) end),
  "</main>",
  "</body>",
  "</html>"
] | .[]
JQHTML
}

# ============================================================================ the flow ==
# "How is the system performing" — a rendering of AUTHORED STATUS, derived from the JSON
# emitters that already exist. Three properties are load-bearing and every one of them is
# asserted by the test suite rather than left as an intention:
#
#   DERIVED, NOT PROBED.   Nothing here opens a new source. Each number is lifted from one
#                          reader (named on the page beside it), and a number no reader
#                          emits is absent, not estimated.
#   BLIND IS NOT ZERO.     A reader that failed leaves its stage `could-not-check`, carrying
#                          the reader's own diagnostic. It is never rounded to 0 — a stage
#                          shown as 0 reads as DRAINED, which is the opposite of unread.
#   A RENDERING OF STATUS. The board lints consistency; it does not measure truth. Every
#                          count here is as good as the status cell somebody authored, and
#                          the page says so in one line rather than implying a measurement.
#
# THE STAGE MODEL, and where each stage's numbers come from:
#
#   intake       raw-intake front door        count: statusgen --intake-debt (.untriaged)
#   todo         authored, not started        count: statusgen --bottleneck (wip todo)
#   in-progress  dispatched, being worked     count: statusgen --bottleneck (wip in-progress)
#   review       open PRs, no verdict at head count: deskboard throughput (review depth)
#   implemented  merged, awaiting a verifier  count: statusgen --bottleneck (wip implemented)
#   verified     verified, awaiting the flip  count: statusgen --bottleneck (wip verified)
#   done         exited the pipeline          count: statusgen --bottleneck (wip done)
#
# `review` is the FORGE lane that runs alongside `in-progress`: a brief is in-progress while
# its PR is open, and reaches `implemented` when that PR merges. It is placed between them
# for that reason, and it is the one stage with no board status behind it.
#
# COUNT and QUEUE are two different numbers and both are printed. COUNT is the board's WIP
# for the stage. QUEUE is the depth the owning LOOP actually dispatches from — which for
# `todo` is the ELIGIBLE, unclaimed subset, not the whole column. The ratio is QUEUE/SLOTS,
# because that is the ratio `deskboard throughput` defines and the one the widen decision
# turns on; using COUNT there would name a bottleneck nobody is working.
#
# SLOTS are fleet-wide CAPACITY (the loop's resolved pool width), so they appear on the
# fleet row only. A per-cell slots figure would have to be invented — pool width is not
# resolved per cell — and per-cell rows say so rather than repeating the fleet number.

STATUSGEN_BIN="${ASSAY_STATUSGEN:-statusgen}"
DESKBOARD_BIN="${ASSAY_DESKBOARD:-deskboard}"

# read_json <label> <outfile> <verdictfile> <cmd...> — run a reader, capture its stdout to
# <outfile>, and write a JSON `{ok, err}` verdict to <verdictfile>.
#
# The verdict goes to a FILE, not to stdout, precisely so that callers do not have to wrap
# this in `$(...)`: a command substitution runs in a subshell, and `query_failures` bumped
# inside one is discarded when it exits — the exact mechanism that made a dead query look
# like an empty inbox (F1) and the reason render_table already reads from a file rather than
# a pipe. Every flow reader must be able to redden the exit code, so none of them may run in
# a subshell.
#
# A reader is only OK when it exited 0 AND its stdout parses as JSON: a binary too old for
# the flag exits non-zero with a usage dump, and one that half-wrote its output leaves
# unparseable bytes. Both are could-not-check, and both carry the reader's own first stderr
# line so the operator can see WHY. `assay-config:` provenance lines are the desk tools'
# routine banner, not a diagnostic, so the first line past them is the one quoted. Because that
# stderr is captured, the reader runs with ASSAY_CONFIG_ECHO=full: it prints the full banner and
# records no config digest as seen, since nobody sees it here.
read_json() {
  local label="$1" out="$2" verdict="$3"; shift 3
  local rc detail
  if ASSAY_CONFIG_ECHO=full "$@" > "$out" 2>"$TMP_ERR"; then rc=0; else rc=$?; fi
  if [[ "$rc" -ne 0 ]]; then
    # The reader status is captured above; an empty/banner-only diagnostic must not let
    # pipefail + errexit skip the explicit fallback and the could-not-check render.
    detail=$(grep -v '^assay-config' "$TMP_ERR" 2>/dev/null | sed -n 1p | LC_ALL=C tr -d '\000-\037' || true)
    [[ -z "$detail" ]] && detail="exit ${rc}, no diagnostic"
    flow_failures=$((flow_failures + 1))
    printf 'assay-inbox: FLOW READER FAILED %s (exit %s): %s\n' "$label" "$rc" "$detail" >&2
    jq -nc --arg e "$detail" '{ok:false, err:$e}' > "$verdict"
    # A refused reader leaves a usage dump (or a half-written object) in $out, and the model
    # builder slurps that file unconditionally — unparseable bytes there would abort the whole
    # render rather than degrade one stage. Blanking it to `null` is what keeps ONE dead
    # reader from taking the other six down with it.
    echo "null" > "$out"
    return
  fi
  if ! jq -e . "$out" >/dev/null 2>&1; then
    flow_failures=$((flow_failures + 1))
    printf 'assay-inbox: FLOW READER %s exited 0 but did not emit JSON\n' "$label" >&2
    jq -nc '{ok:false, err:"reader exited 0 but its output is not JSON"}' > "$verdict"
    echo "null" > "$out"
    return
  fi
  jq -nc '{ok:true, err:""}' > "$verdict"
}

# collect_flow — run every reader once per cell (statusgen refuses multi-root for these
# sub-commands, so one invocation per root is the contract, not a workaround) plus ONE
# fleet-wide `deskboard throughput`, and assemble the RAW reader output into $TMP_RAW.
#
# The raw document is deliberately a dumb envelope: each reader's own JSON verbatim, beside
# the verdict on reading it. All interpretation happens in ONE jq program below, so the text
# table and the SVG page cannot disagree about a single number — the same discipline the
# five-part format builder already enforces for the decision queue.
collect_flow() {
  local i=0 n name path sha
  local sg_out id_out nf_out tp_out sg_v id_v nf_v tp_v cells_f
  sg_out=$(mktemp); id_out=$(mktemp); nf_out=$(mktemp); tp_out=$(mktemp)
  sg_v=$(mktemp); id_v=$(mktemp); nf_v=$(mktemp); tp_v=$(mktemp); cells_f=$(mktemp)
  echo "[]" > "$cells_f"

  n=${#CELL_PATHS[@]}
  while [[ "$i" -lt "$n" ]]; do
    name="${CELL_NAMES[$i]}"
    path="${CELL_PATHS[$i]}"
    # The board sha is the provenance stamp the honesty rule asks for: it says WHICH revision
    # of the board these counts were read off. Unreadable (not a git checkout) is stated, not
    # silently blank.
    sha=$(git -C "$path" rev-parse --short HEAD 2>/dev/null || printf 'could-not-check')

    read_json "statusgen --bottleneck (${name})" "$sg_out" "$sg_v" \
      "$STATUSGEN_BIN" --root "$path" --bottleneck --json
    read_json "statusgen --intake-debt (${name})" "$id_out" "$id_v" \
      "$STATUSGEN_BIN" --root "$path" --intake-debt --json
    if [[ -n "$FLOW_SINCE" ]]; then
      read_json "statusgen --net-flow (${name})" "$nf_out" "$nf_v" \
        "$STATUSGEN_BIN" --root "$path" --net-flow --json --since "$FLOW_SINCE"
    else
      read_json "statusgen --net-flow (${name})" "$nf_out" "$nf_v" \
        "$STATUSGEN_BIN" --root "$path" --net-flow --json
    fi

    jq -n \
      --arg cell "$name" --arg root "$path" --arg sha "$sha" \
      --slurpfile cells "$cells_f" \
      --slurpfile bnv "$sg_v" --slurpfile idv "$id_v" --slurpfile nfv "$nf_v" \
      --slurpfile bn "$sg_out" --slurpfile id "$id_out" --slurpfile nf "$nf_out" \
      '$cells[0] + [{
          cell: $cell, root: $root, sha: $sha,
          bottleneck:    (if $bnv[0].ok then ($bn[0] // null) else null end),
          bottleneckErr: $bnv[0].err,
          intake:        (if $idv[0].ok then ($id[0] // null) else null end),
          intakeErr:     $idv[0].err,
          netflow:       (if $nfv[0].ok then ($nf[0] // null) else null end),
          netflowErr:    $nfv[0].err
        }]' > "${cells_f}.next"
    mv "${cells_f}.next" "$cells_f"
    i=$((i + 1))
  done

  # ONE throughput read for the whole fleet: its depths and slots are resolved across the
  # repo/root set as a whole, so calling it per cell would report the same fleet numbers N
  # times under N different cell names — a coverage claim the reader does not make.
  if [[ -n "${PR_MONITOR_REVIEW_OBSERVATION:-}" ]]; then
    read_json "deskboard throughput" "$tp_out" "$tp_v" "$DESKBOARD_BIN" throughput --json --review-observation "$PR_MONITOR_REVIEW_OBSERVATION"
  else
    read_json "deskboard throughput" "$tp_out" "$tp_v" "$DESKBOARD_BIN" throughput --json
  fi

  jq -n \
    --arg asOf "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    --arg since "$FLOW_SINCE" \
    --slurpfile cells "$cells_f" --slurpfile tpv "$tp_v" --slurpfile tp "$tp_out" \
    '{asOf: $asOf, since: $since, cells: $cells[0],
      throughput: (if $tpv[0].ok then ($tp[0] // null) else null end),
      throughputErr: $tpv[0].err}' > "$TMP_RAW"

  rm -f "$sg_out" "$id_out" "$nf_out" "$tp_out" "$sg_v" "$id_v" "$nf_v" "$tp_v" "$cells_f"
}

# write_flow_program — the ONE interpreter. Raw reader output in, the flow model out.
#
# Everything the two renderers know about the pipeline is decided here: the stage list and
# its order, which reader owns which number, what makes a stage blind, how the fleet row
# aggregates, and which stage is the bottleneck. Two copies of that in two renderers is how
# a terminal table and a page start quoting different depths for the same queue.
write_flow_program() {
  cat > "$TMP_FLOWFMT" <<'JQFLOW'
# in:  the raw reader envelope written by collect_flow
# out: the flow model — { asOf, since, note, bottleneck, advice, rows[], sources[], blind[] }

# The stage list, in pipeline order. `tp` names the `deskboard throughput` stage that owns
# this stage's QUEUE and SLOTS; "" means no loop owns it and both are legitimately absent
# (not blind — nothing failed to read, there is nothing to read).
def stagedefs: [
  {stage:"intake",      label:"raw-intake front door",           tp:"intake"},
  {stage:"todo",        label:"authored, not started",           tp:"dispatch"},
  {stage:"in-progress", label:"dispatched, being worked",        tp:""},
  {stage:"review",      label:"open PRs, no verdict at head",    tp:"review"},
  {stage:"implemented", label:"merged, awaiting a verifier",     tp:"verify"},
  {stage:"verified",    label:"verified, awaiting the flip",     tp:""},
  {stage:"done",        label:"exited the pipeline",             tp:""}
];

def interiorNote:
  "could-not-check: no reader in the tree emits per-stage transition counts for a window. "
  + "`--net-flow` measures arrivals INTO the pipeline and completions OUT of it, not the "
  + "steps between, and a delta inferred from two board reads would be a measurement this "
  + "system does not take.";

def sgstage($bn; $name):
  if $bn == null then null else (($bn.stages // []) | map(select(.stage == $name)) | first) end;

def tpstage($tp; $name):
  if $tp == null or $name == "" then null
  else (($tp.stages // []) | map(select(.stage == $name)) | first) end;

# `deskboard throughput` names its bottleneck in ITS stage vocabulary; this is the one place
# that vocabulary is translated into the flow model's.
def tp2flow($n):
  {"dispatch":"todo", "review":"review", "verify":"implemented", "intake":"intake"}[$n] // "";

def blindtext($err; $fallback): if ($err // "") == "" then $fallback else $err end;

# One cell's COUNT for one stage, with the reason when there is none. A missing number is
# ALWAYS accompanied by the reason it is missing — never a bare null.
#
# Two DIFFERENT reasons, kept apart. `blind` is could-not-check: a reader was asked and did
# not answer. `na` is not-applicable: nothing failed, the figure legitimately does not exist
# at this granularity. Collapsing the second into the first would cry wolf on every per-cell
# row and teach the reader to skip the word that matters.
def cellcount($c; $sd):
  if $sd.stage == "intake" then
    (if $c.intake == null
     then {count:null, na:"", blind:("statusgen --intake-debt: " + blindtext($c.intakeErr; "not read"))}
     elif (($c.intake.state // "") != "measured")
     then {count:null, na:"", blind:("statusgen --intake-debt reported state=" + ($c.intake.state // "absent"))}
     else {count: $c.intake.untriaged, na:"", blind:""} end)
  elif $sd.stage == "review" then
    {count:null, blind:"",
     na:"read fleet-wide by `deskboard throughput`, which resolves no per-cell figure"}
  else
    (sgstage($c.bottleneck; $sd.stage) as $s
     | if $s == null
       then {count:null, na:"",
             blind:("statusgen --bottleneck: " + blindtext($c.bottleneckErr; "stage not emitted"))}
       else {count: $s.wip, na:"", blind:""} end)
  end;

def celldwell($c; $sd):
  sgstage($c.bottleneck; $sd.stage) as $s
  | if $s == null then {dwell:"", unknownDwell:null}
    else {dwell: ($s.median_dwell // ""), unknownDwell: ($s.unknown_dwell // null)} end;

def cellflow($c):
  if $c.netflow == null then
    {arrivals:null, completions:null,
     flowBlind:("statusgen --net-flow: " + blindtext($c.netflowErr; "not read"))}
  elif (($c.netflow.state // "") != "ok") then
    {arrivals:null, completions:null,
     flowBlind:("statusgen --net-flow reported state=" + ($c.netflow.state // "absent"))}
  else
    (($c.netflow.streams // [])
     | {arrivals: (map(.arrivals) | add // 0), completions: (map(.completions) | add // 0),
        flowBlind:""})
  end;

def arrows($arr; $comp; $flowBlind):
  [ {from:"intake", to:"todo", weight:$arr, blind:$flowBlind,
     source:"statusgen --net-flow --json (.streams[].arrivals, summed)"},
    {from:"todo", to:"in-progress", weight:null, blind:interiorNote, source:""},
    {from:"in-progress", to:"review", weight:null, blind:interiorNote, source:""},
    {from:"review", to:"implemented", weight:null, blind:interiorNote, source:""},
    {from:"implemented", to:"verified", weight:null, blind:interiorNote, source:""},
    {from:"verified", to:"done", weight:$comp, blind:$flowBlind,
     source:"statusgen --net-flow --json (.streams[].completions, summed)"} ];

.asOf as $asOf
| .since as $since
| .throughput as $tp
| (.throughputErr // "") as $tperr
| .cells as $cells
| (if $tp == null then tp2flow("") else tp2flow($tp.bottleneck // "") end) as $bneck

# ---- per-cell rows -------------------------------------------------------------------
| ( $cells | map(
    . as $c
    | cellflow($c) as $f
    | { cell: $c.cell, root: $c.root, sha: $c.sha, fleet: false,
        constraint: (if $c.bottleneck == null then "" else ($c.bottleneck.constraint // "") end),
        constraintSource: "statusgen --bottleneck --json (.constraint — WIP x dwell, the ToC locator)",
        arrivals: $f.arrivals, completions: $f.completions, flowBlind: $f.flowBlind,
        arrows: arrows($f.arrivals; $f.completions; $f.flowBlind),
        stages: (stagedefs | map(
          . as $sd
          | cellcount($c; $sd) as $cc
          | celldwell($c; $sd) as $cd
          | { stage: $sd.stage, label: $sd.label,
              count: $cc.count, countPartial: false, blind: $cc.blind, na: $cc.na,
              countSource: (if $sd.stage == "intake"
                            then "statusgen --intake-debt --json (.untriaged) @ " + $c.sha
                            elif $sd.stage == "review" then ""
                            else "statusgen --bottleneck --json (.stages[].wip) @ " + $c.sha end),
              dwell: $cd.dwell, unknownDwell: $cd.unknownDwell,
              # Capacity is resolved fleet-wide, so a per-cell row states that rather than
              # repeating the fleet's slots under a cell name it does not describe.
              queue: null, queueBlind: "", queueSource: "", slots: null, slotsSource: "", ratio: null,
              maxSlots: null, boundBy: "",
              # Said ONCE per cell block (`capacityNote` on the row itself), not on all seven
              # rows: a note repeated down a whole column stops being read.
              capacityNote: "",
              isBottleneck: false })),
        capacityNote: "pool width is resolved fleet-wide, so this block carries no slots or ratio — see the fleet row" }
  )) as $cellrows

# ---- the fleet row -------------------------------------------------------------------
# Counts are summed over the cells that WERE read; a stage where any cell was blind is
# flagged `countPartial`, because a sum over an unknown subset is a LOWER BOUND and must
# not be printed as a total.
| ( stagedefs | map(
    . as $sd
    | ($cellrows | map(.stages[] | select(.stage == $sd.stage))) as $ss
    | ($ss | map(select(.count != null) | .count)) as $known
    | ($ss | map(select(.count == null))) as $unknown
    | tpstage($tp; $sd.tp) as $t
    | (if $sd.stage == "review"
       then (if $t == null then null else $t.depth end)
       elif ($known | length) == 0 then null
       else ($known | add) end) as $count
    | { stage: $sd.stage, label: $sd.label,
        count: $count,
        na: "",
        countPartial: (($unknown | length) > 0 and ($known | length) > 0 and $sd.stage != "review"),
        blind: (if $count != null then ""
                elif $sd.stage == "review"
                then "deskboard throughput: " + blindtext($tperr; (if $t == null then "stage not emitted" else ($t.blind // "depth not read") end))
                else (($unknown | map(.blind) | map(select(. != "")) | first) // "no reader supplied this stage") end),
        countSource: (if $sd.stage == "intake" then "statusgen --intake-debt --json (.untriaged), summed over cells"
                      elif $sd.stage == "review" then "deskboard throughput --json (review depth)"
                      else "statusgen --bottleneck --json (.stages[].wip), summed over cells" end),
        dwell: (if ($cellrows | length) == 1 then ($ss[0].dwell // "") else "" end),
        unknownDwell: (if ($cellrows | length) == 1 then $ss[0].unknownDwell else null end),
        queue: (if $t == null then null else $t.depth end),
        # A blank QUEUE beside a real SLOTS figure is the confusing case: capacity resolved,
        # depth did not. It gets its own reason rather than an unexplained n/a, because a
        # reader who cannot tell "no queue" from "queue unread" will read the first.
        queueBlind: (if $sd.tp == "" then ""
                     elif $t == null then blindtext($tperr; "deskboard throughput not read")
                     elif $t.depth == null then ($t.blind // "depth not read")
                     else "" end),
        queueSource: (if $t == null then "" else ("deskboard throughput --json: " + ($t.depthNote // "")) end),
        slots: (if $t == null then null else $t.slots end),
        slotsSource: (if $t == null then "" else ($t.slotsSource // "") end),
        ratio: (if $t == null then null else $t.ratio end),
        maxSlots: (if $t == null then null else $t.maxSlots end),
        boundBy: (if $t == null then "" else ($t.boundBy // "") end),
        capacityNote: (if $sd.tp == "" then "no loop owns this stage — it has no pool to size" else "" end),
        isBottleneck: ($sd.stage == $bneck and $bneck != "") }
  )) as $fleetstages

| ( $cellrows | map(.arrivals) | map(select(. != null)) ) as $arrs
| ( $cellrows | map(.completions) | map(select(. != null)) ) as $comps
| ( $cellrows | map(select(.flowBlind != "") | .flowBlind) | first // "" ) as $fleetFlowBlind
| (if ($arrs | length) == 0 then null else ($arrs | add) end) as $fleetArr
| (if ($comps | length) == 0 then null else ($comps | add) end) as $fleetComp

| { asOf: $asOf,
    since: (if $since == "" then "the reader's default window" else $since end),
    bottleneck: $bneck,
    bottleneckSource: "deskboard throughput --json (.bottleneck — the largest queue/slots ratio among the stages it read)",
    advice: (if $tp == null
             then "COULD-NOT-CHECK: `deskboard throughput` was not read (" + blindtext($tperr; "no diagnostic")
                  + "), so no stage here carries a queue, a slot count or a ratio, and NO bottleneck is named. Blind is not idle."
             else ($tp.advice // "") end),
    stagesRead: (if $tp == null then 0 else ($tp.stagesRead // 0) end),
    stagesTotal: (if $tp == null then 4 else ($tp.stagesTotal // 4) end),
    # Parenthesised so the string concatenation is a single Term: jq 1.6's object-value
    # grammar (ExpD) rejects a bare `+` at the top level of an object entry — every other
    # renderer here already runs under that jq, so this one field was the lone offender.
    note: ("This diagram RENDERS AUTHORED STATUS. The board lints consistency between status "
          + "cells, Evidence and PRs; it does not measure whether the work is done. Every count "
          + "here is exactly as good as the status somebody wrote."),
    rows: ([{ cell: "fleet", root: "", sha: "", fleet: true,
              constraint: (if ($cellrows | length) == 1 then ($cellrows[0].constraint // "") else "" end),
              constraintSource: (if ($cellrows | length) == 1
                                 then "statusgen --bottleneck --json (.constraint — WIP x dwell, the ToC locator)"
                                 else "per cell only: the ToC constraint is computed per root and is not summable" end),
              arrivals: $fleetArr, completions: $fleetComp, flowBlind: $fleetFlowBlind,
              arrows: arrows($fleetArr; $fleetComp; $fleetFlowBlind),
              capacityNote: "",
              stages: $fleetstages }]
           + (if ($cellrows | length) > 1 then $cellrows else [] end)),
    cellCount: ($cellrows | length),
    sources: ([ "statusgen --bottleneck --json — per-stage board WIP and median dwell, one call per cell",
                "statusgen --intake-debt --json — the intake front-door depth and its oldest entry",
                "statusgen --net-flow --json — arrivals into and completions out of the pipeline for the window",
                "deskboard throughput --json — per-stage queue depth against resolved pool width, and the bottleneck" ]),
    blind: ([ (if $tp == null then "deskboard throughput: " + blindtext($tperr; "not read") else empty end),
              ($fleetstages[] | select(.queueBlind != "") | ("queue depth for `" + .stage + "` — " + .queueBlind)),
              ($cellrows[] | select(.flowBlind != "") | (.cell + " — " + .flowBlind)),
              ($cellrows[] | .stages[] | select(.blind != "" and .stage != "review") | (.stage + " — " + .blind)) ] | unique) }
JQFLOW
}

# render_flow_text — the terminal form. Same model, same numbers, paste-able into a hand-off.
render_flow_text() {
  jq -r '
    # `" " * 0` is null in jq, and "x" + null is an error — so every pad goes through here.
    def pad($s; $w): ($s | tostring) as $t
      | $t + (if ($w - ($t | length)) > 0 then (" " * ($w - ($t | length))) else "" end);
    def n($v): if $v == null then "n/a" else ($v | tostring) end;
    def r($v): if $v == null then "n/a" else (($v * 100 | round) / 100 | tostring) end;
    def rowline($a; $b; $c; $d; $e; $f; $g):
      "  " + pad($a; 12) + " " + pad($b; 7) + " " + pad($c; 7) + " " + pad($d; 6)
           + " " + pad($e; 6) + " " + pad($f; 9) + " " + $g;
    [ "pipeline flow — asOf " + .asOf + " · window " + .since,
      "",
      (.rows[]
       | . as $row
       | ("== " + (if .fleet then "FLEET" else "cell " + .cell + " (" + .root + ")" end)
          + (if .sha == "" then "" else "  board " + .sha end)),
         rowline("STAGE"; "COUNT"; "QUEUE"; "SLOTS"; "RATIO"; "DWELL"; "NOTE"),
         (.stages[]
          | rowline(
              (.stage + (if .isBottleneck then " *" else "" end));
              n(.count); n(.queue); n(.slots); r(.ratio);
              (if .dwell == "" then "-" else .dwell end);
              (if .count == null and (.na // "") != "" then "n/a — " + .na
               elif .count == null then "could-not-check: " + .blind
               elif .countPartial then "AT LEAST — some cells unread"
               elif (.queueBlind // "") != "" then "queue could-not-check (see below)"
               else (.capacityNote // "") end))),
         (if ($row.capacityNote // "") == "" then empty else "  " + $row.capacityNote end),
         "",
         ("  flow in window: arrivals " + n($row.arrivals) + " -> ... -> completions " + n($row.completions)
          + (if $row.flowBlind == "" then "" else "   [" + $row.flowBlind + "]" end)),
         ("  interior steps: " + ($row.arrows | map(select(.from == "todo")) | first | .blind)),
         ("  dwell-weighted constraint (ToC): "
          + (if $row.constraint == "" then "n/a — " + $row.constraintSource else $row.constraint end)),
         ""),
      "bottleneck (largest queue/slots ratio): "
        + (if .bottleneck == "" then "none named" else .bottleneck + " *" end)
        + "   read " + (.stagesRead | tostring) + " of " + (.stagesTotal | tostring) + " stages",
      "advice: " + .advice,
      "",
      "sources:",
      (.sources[] | "  - " + .),
      (if (.blind | length) > 0 then "could-not-check:" else empty end),
      (.blind[] | "  - " + .),
      "",
      .note
    ] | .[]
  ' "$TMP_FLOW"
}

# A TERMINATING SUMMARY is what makes "0 items" positively distinguishable from "the run
# died before printing anything" — without it the two are byte-identical (finding 1).
finish() {
  local summary
  if [[ "$MODE" == "flow" || "$MODE" == "flowhtml" ]]; then
    summary="assay-inbox: flow across ${#CELL_PATHS[@]} cell(s)"
    query_failures=$((query_failures + flow_failures))
  else
    summary="assay-inbox: ${item_count} item(s) across ${#REPOS[@]} repo(s)"
    # Stated, never silent: the decision page's exit code stays about the decisions, but the
    # operator is still told the flow section on it is partial.
    [[ "$flow_failures" -gt 0 ]] && summary="${summary}; the Flow section is INCOMPLETE (${flow_failures} reader(s) could not be read — see stderr)"
  fi
  [[ "$truncated" -gt 0 ]] && summary="${summary}; ${truncated} query(s) TRUNCATED at --limit ${LIMIT}"
  if [[ "$query_failures" -gt 0 ]]; then
    echo "${summary}; ${query_failures} query(s) FAILED — THIS INBOX IS INCOMPLETE (see stderr)"
    exit 2
  fi
  echo "$summary"
}

# summary_text — the same sentence the page prints in its header. Recomputed rather than
# captured so an incomplete run says so ON THE PAGE, not only on the terminal.
summary_text() {
  local s="assay-inbox: ${item_count} item(s) across ${#REPOS[@]} repo(s)"
  [[ "$truncated" -gt 0 ]] && s="${s}; ${truncated} query(s) TRUNCATED at --limit ${LIMIT}"
  [[ "$query_failures" -gt 0 ]] && s="${s}; ${query_failures} query(s) FAILED — INCOMPLETE"
  [[ "$flow_failures" -gt 0 ]] && s="${s}; the Flow section below is INCOMPLETE (${flow_failures} reader(s) could not be read)"
  printf '%s' "$s"
}

# build_flow — collect, then interpret, leaving the finished model in $TMP_FLOW. Both flow
# renderings and the flow section of the decision page go through here, so there is exactly
# one path from readers to model.
build_flow() {
  write_flow_program
  collect_flow
  if ! jq -f "$TMP_FLOWFMT" "$TMP_RAW" > "${TMP_FLOW}.next"; then
    echo "assay-inbox: failed to build the flow model from the readers' output" >&2
    exit 1
  fi
  mv "${TMP_FLOW}.next" "$TMP_FLOW"
}

case "$MODE" in
  table)
    if [[ "$NO_SCREEN" -eq 1 || "$item_count" -eq 0 ]]; then
      # --no-screen: exactly today's table, no detail fetch, no class column. An empty
      # queue needs no classification either — there is nothing to build.
      render_table
      finish
    else
      resolve_roster
      write_format_program
      echo "[]" > "$TMP_ITEMS"
      i=0
      while [[ "$i" -lt "$item_count" ]]; do
        build_item "$i"
        i=$((i + 1))
      done
      jq -r '.[].class' "$TMP_ITEMS" > "$TMP_CLASSFILE"
      render_table "$TMP_CLASSFILE"
      finish
    fi
    ;;

  walk)
    if [[ "$item_count" -eq 0 ]]; then
      # Nothing to ask. The summary is the answer, and it is a POSITIVE statement of
      # emptiness rather than silence — same contract as the table. `finish` exits 2 by
      # itself when a query failed; otherwise fall through to a clean exit here.
      finish
      exit 0
    fi

    if [[ "$NO_SCREEN" -eq 1 ]]; then
      # --no-screen: exactly today's --walk — one lazily-fetched item, numbered against
      # the whole queue, no tail line, no classes.
      if [[ "$WALK_ITEM" -gt "$item_count" ]]; then
        echo "assay-inbox: --item ${WALK_ITEM} is out of range (the queue holds ${item_count} item(s))" >&2
        exit 1
      fi
      write_format_program
      echo "[]" > "$TMP_ITEMS"
      build_item "$((WALK_ITEM - 1))"
      render_walk
      echo
      finish
    else
      # The screen: every item must be READ to be classified, so --walk now builds the
      # whole queue (like --html always has) rather than lazily fetching just the one
      # item asked for — the cost the screen's correctness requires.
      resolve_roster
      write_format_program
      echo "[]" > "$TMP_ITEMS"
      i=0
      while [[ "$i" -lt "$item_count" ]]; do
        build_item "$i"
        i=$((i + 1))
      done

      already_ruled_n=$(jq '[.[] | select(.class == "already-ruled")] | length' "$TMP_ITEMS")
      no_fork_n=$(jq '[.[] | select(.class == "no-fork")] | length' "$TMP_ITEMS")
      reversible_n=$(jq '[.[] | select(.class == "reversible-default")] | length' "$TMP_ITEMS")
      genuine_n=$(jq '[.[] | select(.class == "genuine")] | length' "$TMP_ITEMS")
      tail_line="screened: ${already_ruled_n} already-ruled · ${no_fork_n} no-fork · ${reversible_n} reversible-default — run with --screened to list them"
      notice_line=$(roster_notice)

      if [[ "$WANT_SCREENED" -eq 1 ]]; then
        # A reporting mode, not a question — the header-on-line-1 convention only binds
        # the one-item render below, so the NOTICE (if any) is safe to lead with here.
        [[ -n "$notice_line" ]] && echo "$notice_line"
        render_screened
        finish
      elif [[ "$genuine_n" -eq 0 ]]; then
        [[ -n "$notice_line" ]] && echo "$notice_line"
        echo "$tail_line"
        finish
      else
        if [[ "$WALK_ITEM" -gt "$genuine_n" ]]; then
          echo "assay-inbox: --item ${WALK_ITEM} is out of range (the queue holds ${genuine_n} genuine item(s))" >&2
          exit 1
        fi
        # The header MUST stay on stdout's first line — the ask-decision skill (and W3's own
        # ordering check) reads line 1 as "<repo>#<N> — question k of n". The NOTICE and tail
        # are trailing information, never a preamble in front of it.
        render_walk_genuine "$WALK_ITEM" "$genuine_n"
        echo
        [[ -n "$notice_line" ]] && echo "$notice_line"
        echo "$tail_line"
        finish
      fi
    fi
    ;;

  html)
    # The page classifies with the SAME roster the walk uses, so the two cannot disagree
    # about an item's class; --no-screen drops the class from every card, as before.
    resolve_roster
    write_format_program
    write_html_program
    echo "[]" > "$TMP_ITEMS"
    i=0
    while [[ "$i" -lt "$item_count" ]]; do
      build_item "$i"
      i=$((i + 1))
    done
    if [[ "$NO_SCREEN" -eq 1 ]]; then
      jq 'map(del(.class, .classEvidence))' "$TMP_ITEMS" > "$TMP_CLASSFILE"
      cat "$TMP_CLASSFILE" > "$TMP_ITEMS"
    fi
    # The decision page carries the Flow section too: "which decision is next" and "where is
    # the system stuck" are the two halves of one hand-off, and a driver reading the page
    # should not have to open a second one to see whether the queue in front of them is the
    # constraint. `--flow --html` renders the same section alone.
    #
    # The flow model here is built over the CURRENT root only (`.`): the decision page's own
    # repo list is a repo axis, not a cell axis, and inventing a cell list from it would
    # claim a coverage no reader was given. `--flow --root ...` is the multi-cell form.
    CELL_NAMES=("$(cell_name_for .)")
    CELL_PATHS=(".")
    build_flow
    if ! jq -r --arg summary "$(summary_text)" --argjson flowonly false \
         --slurpfile flowdoc "$TMP_FLOW" -f "$TMP_HTML" "$TMP_ITEMS" > "$HTML_OUT"; then
      echo "assay-inbox: failed to write ${HTML_OUT}" >&2
      exit 1
    fi
    echo "assay-inbox: wrote ${item_count} card(s) to ${HTML_OUT}"
    finish
    ;;

  flow)
    build_flow
    render_flow_text
    finish
    ;;

  flowhtml)
    write_html_program
    build_flow
    echo "[]" > "$TMP_ITEMS"
    if ! jq -r --arg summary "" --argjson flowonly true \
         --slurpfile flowdoc "$TMP_FLOW" -f "$TMP_HTML" "$TMP_ITEMS" > "$HTML_OUT"; then
      echo "assay-inbox: failed to write ${HTML_OUT}" >&2
      exit 1
    fi
    echo "assay-inbox: wrote the flow diagram to ${HTML_OUT}"
    finish
    ;;
esac
