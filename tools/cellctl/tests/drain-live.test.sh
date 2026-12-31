#!/usr/bin/env bash
# drain-live.test.sh — `cellctl drain` against a really running house cell (#5472).
#
# A disposable house cell is brought up by the real cellctl in a real tmux server of its own. Its
# five desks are stand-ins: a `claude` stub that boots, reads its handoff record, idles, and on the
# drain's stop finishes its item, writes the record and ends its turn. worker-desk holds one fixture
# claim and lets go of it HOLD seconds after it sees the stop. The claim is a record in a fixture
# file, read by the real `desksupervise status` (--claims-fixture).
#
# What it proves (each an `assert` below):
#   up      every role up, its window open, its surface receipt written
#   silent  a drain of five idle desks that write no record waits once for all of them, not once
#           each: it asks for the confirm within its --timeout, names the desks, and changes nothing
#           when the confirm is declined; `resume` lifts the stop
#   drain   `cellctl drain <cell> --timeout 2m` at a terminal stops nothing while the claim is
#           held; then every desk's OWN handoff record is in (a fallback record is a failure), every
#           window is closed, every receipt removed, no recorded harness pid alive, no process of
#           the cell left, no `unfinished` in `cadence status`, the drain's own stop lifted
#   up      plain `cellctl up <cell>` again: exit 0, every role `up`, each desk reads its record
#   timeout a drain whose claim is never released ends at --timeout with exit 1, partial, the claim
#           still held and every desk still up; `resume` lifts the stop
#   down    the cell-wide down, with the cell's session open and with it gone, ends nothing else
#   cycle   a cycle of the only role that is up opens its window in the cell's session again
# Through all of it a second session, whose name starts with the name of the cell's, keeps its window.
#
# The confirm. The desks are interactive, so the drain stops them only after its confirm code is
# typed at the terminal. This suite types it itself, on a pseudo-terminal, for the cell it made and
# only after checking that every stand-in has ended its turn. It is a test of the mechanism, not an
# operator's confirm (spec/cell-op-v1.md section 7).
#
# Environment: CELLCTL and DESKSUPERVISE (binaries under test, both required), DRAIN_LIVE_HOLD
# (default 30), DRAIN_LIVE_LOG_DIR (keep the transcripts there), DRAIN_LIVE_LOCALE (default C, the
# harder one; see below) and DRAIN_LIVE_FAULT, a planted fault that must turn the suite red: `no-handoff`
# (verify-desk never writes its record), `silent` (no desk writes one) or `stuck-claim`
# (worker-desk never lets go of its claim).
#
# No network, no model, no credential, no operator state: a private HOME, a fixed PATH, and tmux
# only through sockets this run names. Exit 0 all held, 1 an assertion failed, 2 could not run.
# The assert strings are single-quoted on purpose (expanded by eval at assert time).
# shellcheck disable=SC2016,SC2034,SC2329
set -euo pipefail

cannot(){ echo "drain-live.test.sh: cannot run: $*" >&2; exit 2; }

CELLCTL="${CELLCTL:-}"; DESKSUPERVISE="${DESKSUPERVISE:-}"
[[ -n "$CELLCTL" && -x "$CELLCTL" ]] || cannot "CELLCTL names no executable"
[[ -n "$DESKSUPERVISE" && -x "$DESKSUPERVISE" ]] || cannot "DESKSUPERVISE names no executable"
[[ "$CELLCTL" == /* ]] || CELLCTL="$PWD/$CELLCTL"
[[ "$DESKSUPERVISE" == /* ]] || DESKSUPERVISE="$PWD/$DESKSUPERVISE"
# cellctl refuses a state change in a desk session. That guard is kept, never cleared here.
for v in ASSAY_CELL DESK_LOOP DESK_SESSION; do
  [[ -z "${!v:-}" ]] || cannot "$v is set: this is a desk session"
done
REAL_TMUX="$(command -v tmux)" || cannot "tmux is not installed"
REAL_GIT="$(command -v git)" || cannot "git is not installed"
command -v ps >/dev/null || cannot "ps is not installed"
FAULT="${DRAIN_LIVE_FAULT:-none}"
case "$FAULT" in none|no-handoff|silent|stuck-claim) ;; *) cannot "unknown DRAIN_LIVE_FAULT '$FAULT'" ;; esac
HOLD="${DRAIN_LIVE_HOLD:-30}"
LOG_DIR="${DRAIN_LIVE_LOG_DIR:-}"
# tmux rewrites control characters in what a -F format prints to a client without a UTF-8 locale.
# cellctl must find its windows there too, so C is the default and C.UTF-8 is the other run.
LOCALE="${DRAIN_LIVE_LOCALE:-C}"
[[ -z "$LOG_DIR" || "$LOG_DIR" == /* ]] || LOG_DIR="$PWD/$LOG_DIR"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Fail closed before the EXIT trap, as every suite here does (#6161).
made="$(mktemp -d "${TMPDIR:-/tmp}/drain-live.XXXXXX")" || exit 1
[ -n "$made" ] && [ -d "$made" ] || exit 1
T="$(cd "$made" && pwd -P)" || exit 1
[ -n "$T" ] || exit 1
# Run from the scratch folder: inside a checkout that turns the desk tools on, desksupervise also
# asks for that checkout's roster, and the fixture cell has none there.
cd "$T"

CELL=drainlive
ROLES="the-desk intake-desk worker-desk review-desk verify-desk"
KEY=example-repo--fixture--01
# Another session in the cell's tmux server. Its name starts with the name of the cell's session, so
# tmux takes it for a bare "$CELL-cell" whenever that session is not there.
NEIGHBOUR="$CELL-cell2"
SOCK="drain-live-cell-$$"; OPSOCK="drain-live-op-$$"

# owned_pids: the processes of this run, found by the scratch path in their arguments (and, where
# /proc is readable, in their environment). The path is unique to this run. The loop starts nothing
# in the background: under a first process that does not take note of ended programs, each one would
# stay in /proc, and the next call would start one more for it.
owned_pids(){
  local p
  ps -axo pid=,args= | awk -v t="$T" -v me="$$" 'index($0,t) && $1!=me && $0 !~ /awk -v t=/ {print $1}'
  for p in /proc/[0-9]*; do
    [[ -r "$p/environ" && "${p#/proc/}" != "$$" ]] || continue
    if grep -qzxF "ASSAY_CELL_DIR=$T/cells/$CELL" "$p/environ" 2>/dev/null; then echo "${p#/proc/}"; fi
  done
}
finish(){
  local status=$? pids i
  set +e
  if [[ -n "$LOG_DIR" ]]; then
    mkdir -p "$LOG_DIR" && cp "$T"/log/* "$LOG_DIR"/ 2>/dev/null
  fi
  "$REAL_TMUX" -L "$OPSOCK" kill-server 2>/dev/null
  "$REAL_TMUX" -L "$SOCK" kill-server 2>/dev/null
  for i in 1 2 3 4 5 6 7 8 9 10; do
    pids="$(owned_pids | sort -u)"; [[ -z "$pids" ]] && break
    # shellcheck disable=SC2086
    [[ "$i" -ge 6 ]] && kill $pids 2>/dev/null
    sleep 1
  done
  pids="$(owned_pids | sort -u)"
  if [[ -n "$pids" ]]; then echo "drain-live.test.sh: processes left after cleanup: $pids" >&2; status=1; fi
  rm -f "${TMUX_TMPDIR:-/tmp}/tmux-$(id -u)/$SOCK" "${TMUX_TMPDIR:-/tmp}/tmux-$(id -u)/$OPSOCK"
  rm -rf "$T"
  exit "$status"
}
trap finish EXIT

fails=0
began=$SECONDS
note(){ printf '  %4ds %s\n' "$((SECONDS - began))" "$1"; }
assert(){ if eval "$2"; then echo "  ok    $1"; else echo "  FAIL  $1"; fails=$((fails+1)); fi; }
# until_true <seconds> <expression>: poll once a second.
until_true(){ local end=$((SECONDS + $1)); while ! eval "$2"; do [[ $SECONDS -lt $end ]] || return 1; sleep 1; done; }
verdict(){
  echo
  if [[ "$fails" -eq 0 ]]; then echo "drain-live.test.sh: OK"; exit 0; fi
  echo "drain-live.test.sh: $fails FAILED"; exit 1
}
abort(){ echo "  FAIL  $1"; fails=$((fails+1)); verdict; }

# ---------------------------------------------------------------- fixtures
# Nothing of the launching shell reaches the cell but the names below.
for v in $(compgen -e); do
  case "$v" in PWD|SHLVL|_|TMUX_TMPDIR) ;; *) export -n "${v?}" ;; esac
done
export HOME="$T/home" TMPDIR="$T/tmp" SHELL=/bin/sh TERM=xterm LC_ALL="$LOCALE" GIT_CONFIG_NOSYSTEM=1 GIT_TERMINAL_PROMPT=0
mkdir -p "$HOME/.config/gh" "$TMPDIR" "$T/bin" "$T/log" "$T/op" "$T/desk-tools"
printf '[user]\n\tname = Example Operator\n\temail = operator@example.invalid\n' > "$HOME/.gitconfig"
source "$HERE/quiet-git.sh"
quiet_git "$T" || cannot "no quiet git template"
export ASSAY_CONFIG_HOME="$T/operator-config"; mkdir -p "$ASSAY_CONFIG_HOME"
printf 'ASSAY_BLESS_LOGIN=example-human:1\nASSAY_TRUSTED_LOGINS=example-human:1\n' > "$ASSAY_CONFIG_HOME/roster.env"

# A fixed PATH, so no host cockpit, forge client or model harness is found. Every tmux call of the
# cell goes to this run's own server; the forge clients and herdr/orca only record that they ran.
printf '#!/bin/sh\nexec %s -L %s -f /dev/null "$@"\n' "$REAL_TMUX" "$SOCK" > "$T/bin/tmux"
ln -s "$REAL_GIT" "$T/bin/git"
for c in gh glab curl deskwt; do
  printf '#!/bin/sh\necho "%s $*" >> %s/log/forbidden.log\nexit 5\n' "$c" "$T" > "$T/bin/$c"
done
export CELLCTL_DESKWT=0
export PATH="$T/bin:/usr/bin:/bin:/usr/sbin:/sbin"

"$REAL_GIT" init -q --bare -b main "$T/origin.git"
"$REAL_GIT" clone -q "$T/origin.git" "$T/seed" 2>/dev/null
mkdir -p "$T/seed/docs/streams"; echo "# streams" > "$T/seed/docs/streams/README.md"
"$REAL_GIT" -C "$T/seed" add -A
"$REAL_GIT" -C "$T/seed" commit -q -m seed
"$REAL_GIT" -C "$T/seed" push -q origin main
"$REAL_GIT" clone -q "$T/origin.git" "$T/checkout"

# The claims inventory: the real desksupervise, reading the fixture file instead of the forge.
echo '[]' > "$T/claims.json"
echo '{}' > "$T/observations.json"
export DESK_TOOLS_BIN="$T/desk-tools"
for v in deskboot deskroster deskwt deskboard deskdispatch deskpr deskfile deskpost desktoken; do
  printf '#!/bin/sh\nexit 0\n' > "$DESK_TOOLS_BIN/$v"
done
cat > "$DESK_TOOLS_BIN/desksupervise" <<EOF
#!/bin/sh
exec "$DESKSUPERVISE" "\$@" --claims-fixture "$T/claims.json" --observations-fixture "$T/observations.json"
EOF

# The stand-in desk. It idles on a builtin read, never on a child: a child of the harness reads as
# work in flight.
cat > "$T/bin/claude" <<EOF
#!/usr/bin/env bash
T="$T" KEY="$KEY" HOLD="$HOLD" FAULT="$FAULT"
EOF
cat >> "$T/bin/claude" <<'EOF'
case "${1:-} ${2:-}" in
  "plugin enable") exit 0 ;;
  "plugin list") printf '[{"id":"assay@assay","version":"0.0.0","scope":"project","enabled":true}]\n'; exit 0 ;;
esac
role="$ASSAY_CELL_ROLE"; rec="$ASSAY_CELL_DIR/run/handoff/$role.md"
flags="$ASSAY_CELL_DIR/home/.config/assay/STOP.cell.$ASSAY_CELL"
say(){ echo "[$role] $1"; echo "$(date +%s) $1" >> "$T/log/desk-$role.log"; }
put_claims(){ printf '%s\n' "$1" > "$T/claims.json.$$"; mv "$T/claims.json.$$" "$T/claims.json"; }
say "boot session=$DESK_SESSION"
if [[ -f "$rec" ]]; then
  say "read-handoff $(cksum < "$rec")"
  mv "$rec" "${rec%.md}.read.md"
else
  say "no-handoff-record"
fi
held=no
take_claim(){
  now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  put_claims "[{\"key\":\"$KEY\",\"item\":\"fixture/01\",\"owner\":\"$DESK_SESSION\",\"repo\":\"example-org/example-repo\",\"branch\":\"fixture-01\",\"tier\":\"session\",\"state\":\"dispatched\",\"dispatchedAt\":\"$now\"}]"
  held=yes; say "claim-taken $KEY"
}
rm -f "$T/idle.$role"; mkfifo "$T/idle.$role"; exec 9<>"$T/idle.$role"
stopped=no
while :; do
  if [[ "$role" == worker-desk && "$held" == no && -e "$T/take-claim" ]]; then rm -f "$T/take-claim"; take_claim; fi
  if [[ -e "$flags" && "$stopped" == no ]]; then
    stopped=yes; seen=$SECONDS; say "stop-seen"
    if [[ "$held" == yes ]]; then
      if [[ "$FAULT" == stuck-claim || -e "$T/keep-claim" ]]; then say "item-not-finished"; continue; fi
      while (( SECONDS - seen < HOLD )); do read -r -t 1 -u 9 _ || true; done
      put_claims "[]"; held=no; say "claim-released $KEY"
    fi
    if [[ -e "$T/say-nothing" || "$FAULT" == silent || ( "$FAULT" == no-handoff && "$role" == verify-desk ) ]]; then say "handoff-refused"; continue; fi
    mkdir -p "${rec%/*}"
    cat > "$rec.part" <<REC
# Handoff: $role in cell $ASSAY_CELL

- time: $(date -u +%Y%m%dT%H%M%SZ)
- written-by: $DESK_SESSION

## Claims
none held at stop

## Open PRs
none

## Pending decision
none
no holds

## Activity
Stand-in desk: it finished its item and stopped.
REC
    mv "$rec.part" "$rec"; say "handoff-written"
    say "turn-ended"
  elif [[ ! -e "$flags" && "$stopped" == yes ]]; then
    stopped=no; say "stop-lifted"
  fi
  read -r -t 1 -u 9 _ || true
done
EOF
chmod +x "$T/bin/tmux" "$T/bin/gh" "$T/bin/glab" "$T/bin/curl" "$T/bin/deskwt" "$T/bin/claude" "$DESK_TOOLS_BIN"/*

export CELLS_ROOT="$T/cells" CLAUDE_CONFIG_DIR="$T/claude-config"; mkdir -p "$CLAUDE_CONFIG_DIR"
C="$CELLS_ROOT/$CELL"

# --- the operator's terminal: a tmux server apart from the cell's, one session per command.
op_start(){ # <name> <argv...>
  local name="$1"; shift
  mkfifo "$T/op/$name.go"
  {
    echo '#!/usr/bin/env bash'
    echo 'unset TMUX TMUX_PANE'
    printf 'read -r _ < %q\n' "$T/op/$name.go"
    printf 'date +%%s > %q\n' "$T/op/$name.started"
    printf '%q ' "$@"; echo
    echo 'rc=$?'
    printf 'date +%%s > %q\n' "$T/op/$name.ended"
    echo 'sleep 1'
    printf 'echo "$rc" > %q\n' "$T/op/$name.rc"
  } > "$T/op/$name.sh"
  : > "$T/log/$name.log"
  "$REAL_TMUX" -L "$OPSOCK" -f /dev/null new-session -d -s "$name" -x 200 -y 50 "bash '$T/op/$name.sh'"
  "$REAL_TMUX" -L "$OPSOCK" pipe-pane -t "=$name:" "cat >> '$T/log/$name.log'"
  echo go > "$T/op/$name.go"
}
op_done(){ [[ -s "$T/op/$1.rc" ]]; }
op_took(){ echo $(( $(cat "$T/op/$1.ended") - $(cat "$T/op/$1.started") )); }
op_type(){ "$REAL_TMUX" -L "$OPSOCK" send-keys -t "=$1:" -l "$2"; "$REAL_TMUX" -L "$OPSOCK" send-keys -t "=$1:" Enter; }

prompted(){ grep -q "Type the confirm code to apply:" "$T/log/$1.log"; }
all_windows(){ tmux list-windows -a -F '#{window_id} #{session_name} #{window_name}' 2>/dev/null || true; }
windows(){ all_windows | grep -v " $NEIGHBOUR " || true; }
field(){ sed -n 's/^ *"'"$2"'": "\{0,1\}\([^",]*\)"\{0,1\},\{0,1\}$/\1/p' "$1" | head -1; }
receipt(){ echo "$C/run/cadence/$1/surface.json"; }
desk_at(){ awk -v e="$2" '$2==e {t=$1} END {print t}' "$T/log/desk-$1.log" 2>/dev/null; }
said(){ [[ -n "$(desk_at "$1" "$2")" ]]; }
all_roles(){ local r; for r in $ROLES; do eval "$1" || return 1; done; } # expression over $r
rows_up(){ all_roles 'grep -Eq "^\[up\] $r +up +" <<<"$(tr -d "\r" < "$T/log/'"$1"'.log")"'; }
claim_held(){ grep -q "\"key\":\"$KEY\"" "$T/claims.json"; }

# answer types the newest confirm code of a command each time it is asked for one.
typed=0
answer(){
  local n; n="$(grep -c "Type the confirm code to apply:" "$T/log/$1.log" || true)"
  if [[ "$n" -gt "$typed" ]]; then
    typed="$n"; op_type "$1" "$(tr -d '\r' < "$T/log/$1.log" | sed -n 's/^confirm code: //p' | tail -1)"
  fi
}

# ---------------------------------------------------------------- up
echo "[up]"
tmux new-session -d -s "$NEIGHBOUR" -n neighbour "exec sleep 3600"
neighbour="$(all_windows)"
neighbour_whole(){ [[ -n "$neighbour" && "$(all_windows | grep " $NEIGHBOUR ")" == "$neighbour" ]]; }
"$CELLCTL" new "$CELL" --kind house --repo "$T/checkout" --roots "example-org/example-repo=$T/checkout" > "$T/log/new.log" 2>&1 \
  || { cat "$T/log/new.log"; abort "cellctl new"; }
op_start up1 "$CELLCTL" up "$CELL" --no-attach
until_true 600 'op_done up1' || { cat "$T/log/up1.log"; abort "the first up did not end within 600s"; }
note "first up ended, exit $(cat "$T/op/up1.rc")"
assert "the first up exits 0 with every role up" '[[ "$(cat "$T/op/up1.rc")" == 0 ]] && rows_up up1'
assert "every role has a surface receipt naming an open window" \
  'all_roles '\''[[ -f "$(receipt "$r")" ]] && grep -qx "$(field "$(receipt "$r")" surface) $(field "$(receipt "$r")" session) $CELL-$r" <<<"$(windows)"'\'
[[ "$fails" -eq 0 ]] || { cat "$T/log/up1.log"; verdict; }
: > "$T/before"
for r in $ROLES; do
  pid="$(field "$(receipt "$r")" harness_pid)"
  echo "$r $pid $(field "$(receipt "$r")" surface) $(ps -o lstart= -p "$pid")" >> "$T/before"
done
assert "the process search finds the cell's processes (its control for later)" '[[ "$(owned_pids | sort -u | wc -l)" -ge 10 ]]'
# Each half of the search on its own finds a process the other half cannot see.
probe(){ # <name> <command...>: starts it, waits for the exec, and looks for it
  local pid; pid="$("$REAL_TMUX" -L "$OPSOCK" -f /dev/null new-session -d -P -F '#{pane_pid}' -s "$1" "$2")"
  sleep 1; grep -qx "$pid" <<<"$(owned_pids)"; local found=$?
  "$REAL_TMUX" -L "$OPSOCK" kill-session -t "=$1:"; return "$found"
}
assert "the search finds a process by its arguments alone" 'probe byargs "exec tail -f '\''$T/before'\''"'
if [[ -r /proc/self/environ ]]; then
  assert "the search finds a process by its environment alone" 'probe byenv "ASSAY_CELL_DIR='\''$C'\'' exec sleep 60"'
fi
assert "every recorded harness pid is alive" 'awk "NF<8{bad=1} END{exit bad || NR!=5}" "$T/before"'

# ---------------------------------------------------------------- five silent desks
# One after another they would take five handoff waits, 125s. The bound leaves room for a slow host.
echo "[drain --timeout 30s --handoff-wait 25s, no desk writes a record]"
: > "$T/say-nothing"
op_start silent "$CELLCTL" drain "$CELL" --timeout 30s --handoff-wait 25s
until_true 240 'prompted silent || op_done silent' || abort "the drain of silent desks neither asked nor ended within 240s"
asked=$(( $(date +%s) - $(cat "$T/op/silent.started") ))
if prompted silent; then
  note "drain asks for the confirm after ${asked}s"
  assert "it waited for the five desks at once: at least one handoff wait, far less than five" '[[ "$asked" -ge 25 && "$asked" -lt 75 ]]'
  assert "the plan names every silent desk" 'all_roles '\''grep -Eq "\[$CELL\] stop:$r: .*wrote no handoff record" "$T/log/silent.log"'\'
  assert "every silent desk has a fallback record" 'all_roles '\''grep -q "^- written-by: cellctl drain (fallback" "$C/run/handoff/$r.md"'\'
  op_type silent declined
  until_true 60 'op_done silent' || abort "the drain did not end within 60s of the wrong code"
  assert "a wrong code stops nothing" '[[ "$(cat "$T/op/silent.rc")" == 5 && "$(windows | wc -l)" -eq 5 ]]'
else
  sed "s#$T#<scratch>#g; s/^/        /" "$T/log/silent.log"
  assert "a drain of idle desks asks for its confirm" false
fi
op_start resume0 "$CELLCTL" resume "$CELL"
until_true 60 'all_roles '\''said "$r" stop-lifted'\' || abort "the desks did not see the stop lifted"
rm -f "$T/say-nothing"
for r in $ROLES; do mv "$T/log/desk-$r.log" "$T/log/desk-$r.silent.log"; done

: > "$T/take-claim"
until_true 60 'claim_held && said worker-desk claim-taken' || abort "the fixture claim was not taken"
assert "desksupervise reports the claim as held by this cell's worker-desk" \
  'grep -Eq "\"holder\": *\"$CELL-worker-desk-" <<<"$("$DESK_TOOLS_BIN/desksupervise" status --json --repo example-org/example-repo 2>/dev/null)"'

# ---------------------------------------------------------------- drain
echo "[drain --timeout 2m, the claim released ${HOLD}s after the stop]"
op_start drain "$CELLCTL" drain "$CELL" --timeout 2m
until_true 60 'said worker-desk stop-seen || op_done drain' || true
note "worker-desk sees the stop, claim held"
if claim_held; then
  assert "while the claim is held every window is open and nothing is asked" \
    '[[ "$(windows | wc -l)" -eq 5 ]] && ! prompted drain'
else
  assert "the claim was still held when the drain began" false
fi
until_true 420 'prompted drain || op_done drain' || abort "the drain neither asked nor ended within 420s"
asked=$(date +%s)
if prompted drain; then
  note "drain asks for the confirm"
  assert "the drain asked only after the claim was released" '! claim_held && [[ "$(desk_at worker-desk claim-released)" -le "$asked" ]]'
  assert "nothing was stopped before the confirm" '[[ "$(windows | wc -l)" -eq 5 ]]'
  assert "the plan names each role and says harness idleness was not measured" \
    'all_roles '\''grep -Eq "\[$CELL\] stop:$r: .*harness idleness was NOT measured" "$T/log/drain.log"'\'
  if [[ "$FAULT" == none ]]; then
    assert "every stand-in has ended its turn, so the confirm is true" 'all_roles '\''said "$r" turn-ended'\'
  fi
  code="$(tr -d '\r' < "$T/log/drain.log" | sed -n 's/^confirm code: //p' | tail -1)"
  op_type drain "$code"
  until_true 240 'op_done drain' || abort "the drain did not end within 240s of the confirm"
fi
note "drain ended, exit $(cat "$T/op/drain.rc"), $(op_took drain)s"
sed -n '/^cellctl: drain/,$p' "$T/log/drain.log" | tr -d '\r' | sed "s#$T#<scratch>#g; s/^/        /"
assert "the drain exits 0, outcome ok" '[[ "$(cat "$T/op/drain.rc")" == 0 ]] && grep -q "^cellctl: drain $CELL: ok" "$T/log/drain.log"'
assert "the claim is released" '! claim_held && said worker-desk claim-released'
assert "the drain took at least the ${HOLD}s hold and less than its 2m timeout" '[[ "$(op_took drain)" -ge "$HOLD" && "$(op_took drain)" -lt 120 ]]'
# A program ends a moment after its window is closed, so give it that moment before looking. One in
# state Z has ended, too: only the machine's first process has not taken note of it yet.
until_true 10 '[[ -z "$(owned_pids)" ]]' || true
for r in $ROLES; do
  h="$C/run/handoff/$r.md"
  assert "$r handed over: its own record, all five sections" \
    '[[ -f "$h" ]] && grep -q "^- written-by: $CELL-$r-" "$h" && grep -q "handoff:$r ok: .*(written by the desk)" "$T/log/drain.log" &&
     grep -q "^# Handoff: $r in cell $CELL" "$h" && grep -q "^## Claims" "$h" && grep -q "^## Open PRs" "$h" && grep -q "^## Pending decision" "$h" && grep -q "^## Activity" "$h"'
  assert "$r stopped: receipt removed, harness pid gone" \
    '[[ ! -e "$(receipt "$r")" ]] && was="$(awk -v r="$r" "\$1==r" "$T/before")" && pid="$(cut -d" " -f2 <<<"$was")" && now="$(ps -o lstart= -p "$pid" || true)" && [[ -z "$now" || "$was" != *"$now" || "$(ps -o stat= -p "$pid" || true)" == Z* ]]'
done
assert "every window of the cell is closed" '[[ -z "$(windows)" ]]'
assert "the neighbour session is untouched by the drain" neighbour_whole
"$CELLCTL" down "$CELL" --cockpit tmux > "$T/log/down0.log" 2>&1 || true
assert "a down with the cell's session gone says so, and ends no other" \
  'grep -q "no session $CELL-cell$" "$T/log/down0.log" && neighbour_whole'
assert "no process of the cell is left" '[[ -z "$(owned_pids)" ]]'
"$CELLCTL" cadence "$CELL" status > "$T/log/status.log" 2>&1 || true
assert "cadence status lists every role stopped, none unfinished" \
  '! grep -q unfinished "$T/log/status.log" && all_roles '\''grep -q "role=$r supervisor=stopped .*running=false" "$T/log/status.log"'\'
assert "the drain lifted its own stop" '[[ -z "$(find "$ASSAY_CONFIG_HOME" -name "STOP*")" ]]'
if [[ "$fails" -ne 0 ]]; then echo "  the drain did not hold; the second up is not tried"; verdict; fi

# ---------------------------------------------------------------- up again
echo "[up again]"
for r in $ROLES; do cksum < "$C/run/handoff/$r.md" > "$T/op/$r.sum"; done
# The row's own command line: with no --no-attach, `up` attaches this terminal, and ends when the
# operator detaches.
op_start up2 "$CELLCTL" up "$CELL"
until_true 600 'op_done up2 || [[ -n "$(tmux list-clients 2>/dev/null || true)" ]]' || abort "the second up neither ended nor attached within 600s"
session="$(field "$(receipt the-desk)" session)"
op_done up2 || { tmux detach-client -s "=$session:"; until_true 30 'op_done up2' || abort "the second up did not end on detach"; }
note "second up ended, exit $(cat "$T/op/up2.rc")"
assert "the second up exits 0 with every role up" '[[ "$(cat "$T/op/up2.rc")" == 0 ]] && rows_up up2'
assert "five windows are open again, all in the cell's own session" \
  '[[ "$(windows | grep -c " $CELL-cell ")" -eq 5 && "$(windows | wc -l)" -eq 5 ]] && neighbour_whole'
until_true 30 'all_roles '\''grep -q " read-handoff " "$T/log/desk-$r.log"'\' || true
for r in $ROLES; do
  assert "$r reports reading the record it left, and marks it read" \
    'grep -q " read-handoff $(cat "$T/op/$r.sum")$" "$T/log/desk-$r.log" && [[ -f "$C/run/handoff/$r.read.md" && ! -e "$C/run/handoff/$r.md" ]]'
done

# ---------------------------------------------------------------- timeout
echo "[drain --timeout 20s, the claim never released]"
: > "$T/keep-claim"; : > "$T/take-claim"
until_true 60 'claim_held' || abort "the second fixture claim was not taken"
op_start drain2 "$CELLCTL" drain "$CELL" --timeout 20s
until_true 240 'op_done drain2 || prompted drain2' || abort "the timed-out drain did not end within 240s"
if prompted drain2; then
  assert "a drain with a claim in flight asks for no stop" false
else
  note "drain ended, exit $(cat "$T/op/drain2.rc"), $(op_took drain2)s"
  assert "it exits 1, partial, naming the role in flight" \
    '[[ "$(cat "$T/op/drain2.rc")" == 1 ]] && grep -q "^cellctl: drain $CELL: partial (role-busy)" "$T/log/drain2.log" && grep -q "wait:worker-desk not-run.*holds claim $KEY" "$T/log/drain2.log"'
  assert "it waited its 20s and not much longer" '[[ "$(op_took drain2)" -ge 20 && "$(op_took drain2)" -lt 60 ]]'
  assert "it names drain --now and resume" 'grep -q "next: cellctl drain $CELL --now" "$T/log/drain2.log" && grep -q "next: cellctl resume $CELL" "$T/log/drain2.log"'
fi
assert "nothing was cancelled: the claim is held and every desk is up" \
  'claim_held && [[ "$(windows | wc -l)" -eq 5 ]] && all_roles '\''[[ -f "$(receipt "$r")" ]] && kill -0 "$(field "$(receipt "$r")" harness_pid)"'\'
op_start resume "$CELLCTL" resume "$CELL"
until_true 60 'op_done resume' || abort "resume did not end within 60s"
assert "resume exits 0 and lifts the stop" '[[ "$(cat "$T/op/resume.rc")" == 0 && -z "$(find "$ASSAY_CONFIG_HOME" -name "STOP*")" ]]'

# ---------------------------------------------------------------- down
echo "[down]"
"$CELLCTL" down "$CELL" > "$T/log/down.log" 2>&1 && rc=0 || rc=$?
until_true 20 '[[ -z "$(owned_pids)" ]]' || true
assert "the cell-wide down leaves no window and no process" '[[ $rc -eq 0 && -z "$(windows)" && -z "$(owned_pids)" ]]'
assert "the neighbour session is untouched by the cell-wide down" neighbour_whole

# ---------------------------------------------------------------- cycle
# The one window of the cell closes and opens again, so in between only the neighbour's session is
# there. The harness here has no plugin to check, so the cycle ends could-not-check, exit 6.
echo "[cycle, one role up]"
rm -f "$T/keep-claim"; echo '[]' > "$T/claims.json" # the claim the last drain left held
op_start up3 "$CELLCTL" up "$CELL" --role worker-desk --no-attach
until_true 120 'op_done up3' || abort "the up of one role did not end within 120s"
was="$(windows)"
op_start cycle "$CELLCTL" cycle "$CELL" worker-desk --drain-timeout 60s --handoff-wait 2s --heartbeat-wait 30s
until_true 200 'answer cycle; op_done cycle' || abort "the cycle did not end within 200s"
note "cycle ended, exit $(cat "$T/op/cycle.rc")"
assert "the cycle restarts the role" \
  '[[ "$(cat "$T/op/cycle.rc")" == 6 ]] && grep -q "restart:worker-desk ok" "$T/log/cycle.log" && grep -q "heartbeat:worker-desk ok" "$T/log/cycle.log"'
assert "its window is a new one, in the cell's own session" \
  '[[ -n "$was" && "$(windows)" != "$was" && "$(windows)" =~ ^@[0-9]+\ $CELL-cell\ $CELL-worker-desk$ ]]'
"$CELLCTL" down "$CELL" > "$T/log/down2.log" 2>&1 || true
until_true 20 '[[ -z "$(owned_pids)" ]]' || true
assert "after another down only the neighbour session is left, untouched" '[[ -z "$(windows)" && -z "$(owned_pids)" ]] && neighbour_whole'
assert "no forge client was called" '[[ ! -s "$T/log/forbidden.log" ]]'
verdict
