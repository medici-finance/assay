#!/usr/bin/env bash
# scrubbed-cell.test.sh — cellctl's `--kind scrubbed` host-local harness cell (desk-containers/09):
# a per-cell environment fully COMPOSED (`env -i` plus an explicit allowlist — nothing from the
# launching shell leaks in), `smoke`, `status`, the two-layer session lock, and the stricter
# `check` rows a scrubbed cell needs (real, never-symlinked config home; 0600 PEMs; a roster
# scoped to exactly one repo; harness login under the cell's own home).
#
# `--case <name>` runs exactly one case (each Verify row in the brief names its case); with no
# flag, every case runs in sequence. Unknown case name: exit 2.
#
# No network, no real credentials, no live model: `claude`, `codex` are stubs on a private PATH;
# `tmux` is the REAL binary (a private socket per cell — proving isolation needs a real session).
# `deskwt` is a recording CANARY stub on that same PATH, and every case asserts it was never
# called (#2464): both launchers resolve `deskwt role-init` from the CALLER's PATH, never from
# the fixture's desk-tools directory, so on a host with the desk tools installed an unstubbed
# case calls the operator's real `deskwt` and writes a row to their live audit log.
# The assert strings are single-quoted on purpose (expanded by eval at assert time), and the
# variables they read look unused to a static pass.
# shellcheck disable=SC2016,SC2034
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# The binary under test. $CELLCTL lets the SAME suite run against either implementation
# (the bash oracle, the default, or the Go port) — desk-containers/10.
CELLCTL="${CELLCTL:-$HERE/../testdata/cellctl-shell-oracle.sh}"; [[ "$CELLCTL" == /* ]] || CELLCTL="$PWD/$CELLCTL"
# /tmp, never $TMPDIR: a scrubbed cell's session lives on a private UNIX-socket tmux server
# (`<cell>/run/tmux.sock`), and `sun_path` has a hard ~104-108 byte limit every platform enforces
# — macOS's default $TMPDIR (/var/folders/.../T/, ~50 bytes on its own) blows that budget once
# `cells/<longest-case-name>/run/tmux.sock` is appended; /tmp does not.
# Fail closed before the EXIT trap: on bash 3.2 `cd ""` succeeds, so a failed mktemp
# must never leave T at the caller's directory for the trap to delete (#6161).
made="$(mktemp -d "/tmp/cellctl-scrubbed.XXXXXX")" || exit 1
[ -n "$made" ] && [ -d "$made" ] || exit 1
T="$(cd "$made" && pwd -P)" || exit 1
[ -n "$T" ] || exit 1
trap 'rm -rf "$T"' EXIT
# The fixtures must not take mode bits from the host. Where /tmp carries the setgid bit, every
# directory made under it inherits that bit, and GNU chmod keeps it on a numeric `700`: the
# check-home-mode case would then hand the check a 2700 config home, not the 0700 it names
# (#9132). Clear it on this root once and stop if it will not clear. The 0700 rows are unchanged.
chmod g-s "$T" 2>/dev/null
[ ! -g "$T" ] || { echo "scrubbed-cell.test.sh: cannot clear the setgid bit on the fixture root $T" >&2; exit 2; }
fails=0
assert(){ if eval "$2"; then echo "  ok    $1"; else echo "  FAIL  $1"; fails=$((fails+1)); fi; }

# This shell may have inherited a live cell's exported CELL_*/DESK_* vars — unset them so the
# fixture below is the only source cellctl reads (harness.test.sh's own precaution).
unset CELL CELL_DIR CELL_HOME CELL_CONFIG CELL_KIND CELL_FORGE CELL_REPO CELL_ROOTS CELLS_CONFIG \
  CELL_HARNESS CELL_REPO_SLUG CELL_PATH DESKD DESKD_ADDR DESKD_INDEX DESKD_APP_PEM \
  DESKD_APP_ID_VAR ORGS ROLES FORGE_API_BASE GITLAB_API_BASE GITLAB_GROUP GITLAB_TOKEN_STORE \
  DESKD_GITLAB_TOKEN_FILE DESK_MODEL_DEFAULT DESK_MODEL_the_desk DESK_MODEL_worker_desk \
  DESK_ROOTS DESK_LOOP DESK_SESSION 2>/dev/null || true

# ---------------------------------------------------------------- shared fixture
export HOME="$T/home"; mkdir -p "$HOME/.config/gh" "$HOME/.claude"
printf '[user]\n\tname = Example Operator\n\temail = operator@example.invalid\n' > "$HOME/.gitconfig"
export GIT_CONFIG_NOSYSTEM=1
source "$HERE/quiet-git.sh"
quiet_git "$T" || exit 1
git init -q --bare -b main "$T/origin.git"
git clone -q "$T/origin.git" "$T/seed" 2>/dev/null
mkdir -p "$T/seed/docs/streams"; echo "# streams" > "$T/seed/docs/streams/README.md"
# The checkout's root AGENTS.md carries the resident rules (`check` reads it); cellctl reads the
# fragment itself from the installed plugin bundle, never from the checkout.
printf '## Assay resident operating rules\n\n1. EVIDENCE-NOT-CLAIMS: ...\n' > "$T/seed/AGENTS.md"
git -C "$T/seed" add -A && git -C "$T/seed" -c user.name=x -c user.email=x@example.invalid commit -q -m "seed"
git -C "$T/seed" push -q origin main
git clone -q "$T/origin.git" "$T/checkout"
REPO="$T/checkout"

export CELLS_ROOT="$T/cells"
export DESK_TOOLS_BIN="$T/desk-tools"; mkdir -p "$DESK_TOOLS_BIN" "$T/bin"
for v in deskboot deskroster deskwt deskboard deskdispatch deskpr deskfile deskpost desktoken; do
  printf '#!/usr/bin/env bash\nexit 0\n' > "$DESK_TOOLS_BIN/$v"; chmod +x "$DESK_TOOLS_BIN/$v"
done

# deskwt canary (#2464). The launcher looks `deskwt` up on ITS OWN PATH (git.go
# worktreeViaDeskwt; the oracle's worktree_via_deskwt), not in the desk-tools directory above, so
# the stub there is never the one called. This one sits first on the PATH the suite exports below,
# records every call (the log path is baked into the stub's SOURCE, like the claude/codex stubs)
# and REFUSES with exit 5 — the installed tool's own refusal shape — so a call can neither succeed
# quietly nor reach the operator's real `deskwt` and its audit log. The suite also sets
# CELLCTL_DESKWT=0 (cellctl's own worktree path) so a normal run never calls it at all.
DESKWT_CALLS="$T/deskwt-calls.log"; : > "$DESKWT_CALLS"
cat > "$T/bin/deskwt" <<EOF
#!/usr/bin/env bash
printf '%s\n' "deskwt \$*" >> "$DESKWT_CALLS"
exit 5
EOF
chmod +x "$T/bin/deskwt"
export CELLCTL_DESKWT=0

# Stub claude/codex. Output paths are baked into the stub's SOURCE (expanded when the heredoc is
# written), never read from an environment variable at run time — the whole point of the scrubbed
# launch is that `env -i` strips everything not on the allowlist, a test-only var included.
cat > "$T/bin/claude" <<EOF
#!/usr/bin/env bash
case "\${1:-}" in
  --version) echo "claude 0.0.0-test"; exit 0 ;;
esac
if [[ "\${1:-}" == "-p" ]]; then
  { echo "ARGS=\$*"; echo "HOME=\$HOME"; } > "\$HOME/claude-smoke.out"
  rc=0; [[ -f "\$HOME/claude-state/exit-code" ]] && rc="\$(cat "\$HOME/claude-state/exit-code")"
  if [[ -f "\$HOME/claude-state/answer" ]]; then cat "\$HOME/claude-state/answer"; else echo READY; fi
  exit "\$rc"
fi
{
  echo "PWD=\$(pwd -P)"
  for e in "\$@"; do echo "ARG=\$e"; done
  env | sort
} > "\$HOME/claude-launch.out"
sleep 3
EOF
chmod +x "$T/bin/claude"
cat > "$T/bin/codex" <<EOF
#!/usr/bin/env bash
case "\${1:-}" in --version) echo "codex-cli 0.1.0-test"; exit 0 ;; esac
case "\${1:-} \${2:-}" in
  "login status")
    [[ -f "\$HOME/codex-state/authed" ]] && exit 0 || exit 1 ;;
  # cellctl reads Codex's EFFECTIVE feature state from "codex features list" (one
  # "<name> <stage> <true|false>" row per feature), never a literal config read (f53fed97f, ea4f9842d).
  "features list")
    if [[ -f "\$HOME/codex-state/multiagent" ]]; then printf 'multi_agent stable %s\n' "\$(cat "\$HOME/codex-state/multiagent")"; fi
    exit 0 ;;
  "plugin --help") printf 'Commands:\n  list    list installed plugins\n'; exit 0 ;;
  "plugin list")
    if [[ -f "\$HOME/codex-state/skills" ]]; then cat "\$HOME/codex-state/skills"; else echo ""; fi
    exit 0 ;;
esac
if [[ "\${1:-}" == "exec" ]]; then
  { echo "ARGS=\$*"; echo "HOME=\$HOME"; } > "\$HOME/codex-smoke.out"
  rc=0; [[ -f "\$HOME/codex-state/exit-code" ]] && rc="\$(cat "\$HOME/codex-state/exit-code")"
  if [[ -f "\$HOME/codex-state/answer" ]]; then cat "\$HOME/codex-state/answer"; else echo READY; fi
  exit "\$rc"
fi
{
  echo "PWD=\$(pwd -P)"
  for e in "\$@"; do echo "ARG=\$e"; done
  env | sort
} > "\$HOME/codex-launch.out"
sleep 3
EOF
chmod +x "$T/bin/codex"
# tmux stays the REAL binary — resolved from the system PATH appended below.
export PATH="$T/bin:$PATH"

# fresh_deadpid: a pid that WAS real (so it is not accidentally reused by something else right
# now) and is now reaped — a dead pid without guessing a magic number.
fresh_deadpid(){ ( : ) & local p=$!; wait "$p" 2>/dev/null || true; printf '%s' "$p"; }

# new_scrubbed <cell> [new flags...]: a scrubbed cell whose own cell.env names the stub desk tools.
# The DESK_TOOLS_BIN exported above never reaches a scrubbed cell; without this line every case
# would run whatever the host has in the compiled default directory.
new_scrubbed(){
  local cell="$1"; shift
  "$CELLCTL" new "$cell" --kind scrubbed --repo "$REPO" --repo-slug example-org/example-repo "$@" >/dev/null
  printf 'DESK_TOOLS_BIN=%s\n' "$DESK_TOOLS_BIN" >> "$CELLS_ROOT/$cell/cell.env"
}

# ---------------------------------------------------------------- new
case_new(){
  local cell="case-new"
  "$CELLCTL" new "$cell" --kind scrubbed --repo "$REPO" --repo-slug example-org/example-repo >/dev/null
  local C="$CELLS_ROOT/$cell"
  assert "new: cell.env written" '[[ -f "$C/cell.env" ]]'
  assert "new: cell.env CELL_KIND=scrubbed" 'grep -qx "CELL_KIND=scrubbed" "$C/cell.env"'
  assert "new: cell.env CELL_REPO_SLUG is the --repo-slug value" 'grep -qx "CELL_REPO_SLUG=example-org/example-repo" "$C/cell.env"'
  assert "new: cell.env DESKD=0" 'grep -qx "DESKD=0" "$C/cell.env"'
  assert "new: home/.config/assay is a REAL directory (never a symlink)" '[[ -d "$C/home/.config/assay" && ! -L "$C/home/.config/assay" ]]'
  # GNU spelling first: GNU `stat -f` is --file-system, which prints the filesystem record and
  # exits non-zero, so a BSD-first probe returns that record glued to the mode on Linux.
  assert "new: home/.config/assay mode 0700" 'hn=home; cfgd="$C/$hn/.config/assay"; [[ "$(stat -c "%a" "$cfgd" 2>/dev/null || stat -f "%Lp" "$cfgd")" == "700" ]]'
  assert "new: roster scopes ASSAY_ALLOWED_REPOS to the slug" 'grep -qx "ASSAY_ALLOWED_REPOS=example-org/example-repo" "$C/home/.config/assay/roster.env"'
  assert "new: gitconfig present, empty, never linked to the operator's" '[[ -f "$C/home/.gitconfig" && ! -L "$C/home/.gitconfig" && ! -s "$C/home/.gitconfig" ]]'
  assert "new: gh config dir present, a REAL directory" '[[ -d "$C/home/.config/gh" && ! -L "$C/home/.config/gh" ]]'
  local rc=0
  "$CELLCTL" new "$cell" --kind scrubbed --repo "$REPO" --repo-slug example-org/example-repo >/dev/null 2>&1 || rc=$?
  assert "new: second new on the same name REFUSES (exit 3)" '[[ $rc -eq 3 ]]'
  rc=0; "$CELLCTL" new case-new-norepo --kind scrubbed --repo-slug example-org/x >/dev/null 2>&1 || rc=$?
  assert "new: refuses without --repo" '[[ $rc -ne 0 ]]'
  rc=0; "$CELLCTL" new case-new-noslug --kind scrubbed --repo "$REPO" >/dev/null 2>&1 || rc=$?
  assert "new: refuses without --repo-slug" '[[ $rc -ne 0 ]]'
}

# ---------------------------------------------------------------- check-pass
case_check_pass(){
  local cell="case-check-pass"
  new_scrubbed "$cell"
  local C="$CELLS_ROOT/$cell"
  local fixture_home="$C/home"
  printf 'CELL_HARNESS=codex\n' >> "$C/cell.env"
  printf 'fake pem\n' > "$fixture_home/.config/assay/worker-desk-app.pem"; chmod 600 "$fixture_home/.config/assay/worker-desk-app.pem"
  # FULLY provisioned means the roster hand step the scaffold's own README names has run too.
  # `cellctl new --kind scrubbed` writes ASSAY_ALLOWED_REPOS and a "fill in by hand" comment for
  # the rest, and a roster with no bless authority does not LOAD — the real `deskroster` exits 6
  # on one. Without these two lines the case was asserting "all preconditions met" on a cell
  # whose roster no desk verb would accept.
  printf 'ASSAY_BLESS_LOGIN=example-human:1\nASSAY_TRUSTED_LOGINS=example-human:1\n' >> "$fixture_home/.config/assay/roster.env"
  local CODEX_STATE="$fixture_home/codex-state"
  rm -rf "$CODEX_STATE"; mkdir -p "$CODEX_STATE"
  touch "$CODEX_STATE/authed"
  printf 'true\n' > "$CODEX_STATE/multiagent"
  printf '[{"id":"assay@assay","enabled":true}]\n' > "$CODEX_STATE/skills"
  local out rc=0
  out="$("$CELLCTL" check "$cell" 2>&1)" || rc=$?
  if [[ "${CELLCTL_EXPECT_MISSING_BWRAP:-}" == 1 ]]; then
    assert "check-pass: unavailable isolation fails the probe" '[[ $rc -eq 1 ]] && grep -q "MISS  codex --version" <<<"$out"'
    assert "check-pass: unavailable isolation cannot report login success" 'grep -q "MISS  harness login under the cell home" <<<"$out"'
    return
  fi
  assert "check-pass: exits 0 on a fully-provisioned scrubbed cell" '[[ $rc -eq 0 ]]'
  assert "check-pass: reports all preconditions met" 'grep -q "all preconditions met" <<<"$out"'
  assert "check-pass: PEM row ok" 'grep -q "ok    PEM .*worker-desk-app.pem is regular, mode 0600" <<<"$out"'
  assert "check-pass: roster ASSAY_ALLOWED_REPOS row ok" 'grep -q "ok    roster ASSAY_ALLOWED_REPOS is exactly example-org/example-repo" <<<"$out"'
  assert "check-pass: harness login row ok (codex, under the cell home)" 'grep -q "ok    harness login under the cell home: codex login status" <<<"$out"'
  assert "check-pass: config home real-directory row ok" 'grep -q "ok    config home is a REAL directory" <<<"$out"'
  assert "check-pass: config home mode 0700 row ok" 'grep -q "ok    config home mode 0700" <<<"$out"'
  assert "check-pass: generic codex harness block also passes (not n/a on a codex cell)" 'grep -q "ok    codex on PATH" <<<"$out" && grep -q "ok    codex authenticated" <<<"$out"'
}

# ---------------------------------------------------------------- check-pem
case_check_pem(){
  local cell="case-check-pem"
  new_scrubbed "$cell"
  local C="$CELLS_ROOT/$cell"
  printf 'fake\n' > "$T/external.pem"; chmod 600 "$T/external.pem"
  ln -s "$T/external.pem" "$C/home/.config/assay/worker-desk-app.pem"
  local out rc=0
  out="$("$CELLCTL" check "$cell" 2>&1)" || rc=$?
  assert "check-pem: a symlink PEM is a MISS naming symlink" 'grep -q "MISS  PEM .*worker-desk-app.pem is a regular file (not a symlink)" <<<"$out"'
  assert "check-pem: exits 1 on a symlink PEM" '[[ $rc -eq 1 ]]'
  rm -f "$C/home/.config/assay/worker-desk-app.pem"
  printf 'fake\n' > "$C/home/.config/assay/worker-desk-app.pem"; chmod 644 "$C/home/.config/assay/worker-desk-app.pem"
  rc=0; out="$("$CELLCTL" check "$cell" 2>&1)" || rc=$?
  assert "check-pem: a regular 0644 PEM is a MISS naming 0600" 'grep -q "MISS  PEM .*worker-desk-app.pem is regular, mode 0600" <<<"$out"'
  assert "check-pem: exits 1 on a wrong-mode PEM" '[[ $rc -eq 1 ]]'
  chmod 600 "$C/home/.config/assay/worker-desk-app.pem"
  out="$("$CELLCTL" check "$cell" 2>&1)" || true
  assert "check-pem: a regular 0600 PEM is ok" 'grep -q "ok    PEM .*worker-desk-app.pem is regular, mode 0600" <<<"$out"'
}

# ---------------------------------------------------------------- check-roster
case_check_roster(){
  local cell="case-check-roster"
  new_scrubbed "$cell"
  local C="$CELLS_ROOT/$cell"
  printf 'ASSAY_ALLOWED_REPOS=example-org/example-repo,example-org/other\n' > "$C/home/.config/assay/roster.env"
  local out
  out="$("$CELLCTL" check "$cell" 2>&1)" || true
  assert "check-roster: multiple entries is a MISS" 'grep -q "MISS  roster ASSAY_ALLOWED_REPOS is exactly example-org/example-repo" <<<"$out"'
  printf 'ASSAY_ALLOWED_REPOS=\n' > "$C/home/.config/assay/roster.env"
  out="$("$CELLCTL" check "$cell" 2>&1)" || true
  assert "check-roster: an empty value is a MISS" 'grep -q "MISS  roster ASSAY_ALLOWED_REPOS is exactly example-org/example-repo" <<<"$out"'
  printf 'ASSAY_ALLOWED_REPOS=example-org/example-repo\n' > "$C/home/.config/assay/roster.env"
  out="$("$CELLCTL" check "$cell" 2>&1)" || true
  assert "check-roster: the exact slug is ok" 'grep -q "ok    roster ASSAY_ALLOWED_REPOS is exactly example-org/example-repo" <<<"$out"'
}

# ---------------------------------------------------------------- check-home-mode
case_check_home_mode(){
  local cell="case-check-home-mode"
  new_scrubbed "$cell"
  local C="$CELLS_ROOT/$cell"
  chmod 755 "$C/home/.config/assay"
  local out rc=0
  out="$("$CELLCTL" check "$cell" 2>&1)" || rc=$?
  assert "check-home-mode: 0755 config home is a MISS naming 0700" 'grep -q "MISS  config home mode 0700" <<<"$out"'
  assert "check-home-mode: exits 1" '[[ $rc -eq 1 ]]'
  chmod 700 "$C/home/.config/assay"
  out="$("$CELLCTL" check "$cell" 2>&1)" || true
  assert "check-home-mode: 0700 config home is ok" 'grep -q "ok    config home mode 0700" <<<"$out"'
}

# On a Linux host without bubblewrap, a real launch must fail before it
# creates any session state. The hosted qualification runs the success cases.
assert_launch_refused(){
  local cell="$1" out rc=0
  out="$("$CELLCTL" desk "$cell" worker-desk </dev/null 2>&1)" || rc=$?
  assert "$cell: isolation refusal" '[[ $rc -ne 0 ]] && grep -q "scrubbed launch refused: .*usr/bin/bwrap" <<<"$out"'
  assert "$cell: no lock or socket" '[[ ! -e "$CELLS_ROOT/$cell/run/lock.d" && ! -e "$CELLS_ROOT/$cell/run/tmux.sock" ]]'
}

# ---------------------------------------------------------------- env-scrub
case_env_scrub(){
  local cell="case-env-scrub"
  new_scrubbed "$cell" --roots "example-org/example-repo=$REPO"
  if [[ "${CELLCTL_EXPECT_MISSING_BWRAP:-}" == 1 ]]; then
    assert_launch_refused "$cell"
    return
  fi
  local C="$CELLS_ROOT/$cell"
  local fixture_home="$C/home"
  mkdir -p "$T/canary"; : > "$T/canary/canary-tool"; chmod +x "$T/canary/canary-tool"
  rm -f "$fixture_home/claude-launch.out"
  local expected_path="$C/shim:$DESK_TOOLS_BIN:$T/bin:/usr/bin:/bin:/usr/sbin:/sbin"
  # Every key a PATH element could come from is planted in the launching shell, as is the
  # stream-root map: the cell's own cell.env is the only source each of them has.
  (
    CELL_HARNESS=codex CELL_PATH="$T/canary" DESK_TOOLS_BIN="$T/canary" CELL_ROOTS="example-org/canary=$T/canary" \
    GH_TOKEN=canary-parent SSH_AUTH_SOCK=/nonexistent ANTHROPIC_API_KEY=canary CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION=true \
    PATH="$T/canary:$PATH" TERM="${TERM:-xterm-256color}" LANG="${LANG:-en_US.UTF-8}" \
    "$CELLCTL" desk "$cell" worker-desk </dev/null >"$T/env-scrub-desk.out" 2>&1
  )
  for i in $(seq 1 50); do [[ -s "$fixture_home/claude-launch.out" ]] && break; sleep 0.1; done
  local envf="$fixture_home/claude-launch.out"
  assert "env-scrub: the harness stub ran (launch happened)" '[[ -s "$envf" ]]'
  assert "env-scrub: no GH_TOKEN canary reaches the harness" '! grep -q "^GH_TOKEN=" "$envf"'
  assert "env-scrub: no SSH_AUTH_SOCK canary reaches the harness" '! grep -q "^SSH_AUTH_SOCK=" "$envf"'
  assert "env-scrub: no ANTHROPIC_API_KEY canary reaches the harness" '! grep -q "^ANTHROPIC_API_KEY=" "$envf"'
  assert "env-scrub: HOME is the cell home" 'grep -qxF "HOME=$fixture_home" "$envf"'
  assert "env-scrub: TMPDIR is the cell tmp dir" 'grep -qxF "TMPDIR=$C/tmp" "$envf"'
  assert "env-scrub: KUBECONFIG=/dev/null" 'grep -qx "KUBECONFIG=/dev/null" "$envf"'
  assert "env-scrub: GIT_TERMINAL_PROMPT=0" 'grep -qx "GIT_TERMINAL_PROMPT=0" "$envf"'
  assert "env-scrub: CLAUDE_CONFIG_DIR under the cell home (claude arm)" 'grep -qxF "CLAUDE_CONFIG_DIR=$fixture_home/.claude" "$envf"'
  assert "env-scrub: suggestions disabled despite parent true" 'grep -qx "CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION=false" "$envf"'
  assert "env-scrub: no CODEX_HOME on the claude arm (harness-namespaced, mutually exclusive)" '! grep -q "^CODEX_HOME=" "$envf"'
  assert "env-scrub: DESK_ROOTS exported from CELL_ROOTS" 'grep -qxF "DESK_ROOTS=example-org/example-repo=$REPO" "$envf"'
  assert "env-scrub: composed PATH is EXACTLY the 7 named elements, in order — no canary dir" 'grep -qxF "PATH=$expected_path" "$envf"'
  "$CELLCTL" down "$cell" >/dev/null 2>&1 || true
  # The same exports against a cell whose cell.env sets none of the keys: each falls back to its
  # default. A dry run is enough, since the plan prints the environment the launch composes.
  local bare="case-env-scrub-bare" plan
  local bare_home="$CELLS_ROOT/$bare/home"
  "$CELLCTL" new "$bare" --kind scrubbed --repo "$REPO" --repo-slug example-org/example-repo >/dev/null
  # `new` writes a CELL_HARNESS line; a cell.env without one is what the exported value could fill.
  grep -v '^CELL_HARNESS=' "$CELLS_ROOT/$bare/cell.env" > "$T/bare.env"; cat "$T/bare.env" > "$CELLS_ROOT/$bare/cell.env"
  plan="$(CELL_HARNESS=codex CELL_PATH="$T/canary" DESK_TOOLS_BIN="$T/canary" CELL_ROOTS="example-org/canary=$T/canary" \
    DRY_RUN=1 "$CELLCTL" desk "$bare" worker-desk 2>&1)"
  assert "env-scrub: with none of the keys in cell.env, PATH is the defaults and not the shell's values" \
    'grep -qxF "[plan] env PATH=$CELLS_ROOT/$bare/shim:/opt/desk-tools/bin:$T/bin:/usr/bin:/bin:/usr/sbin:/sbin" <<<"$plan"'
  assert "env-scrub: with no CELL_HARNESS in cell.env, the default harness is planned and not the shell's" \
    'grep -qxF "[plan] env CLAUDE_CONFIG_DIR=$bare_home/.claude" <<<"$plan" && ! grep -q "^\[plan\] env CODEX_HOME=" <<<"$plan"'
  assert "env-scrub: with no CELL_ROOTS in cell.env, the shell's reaches no DESK_ROOTS" '! grep -q "^\[plan\] env DESK_ROOTS=" <<<"$plan"'
}

# ---------------------------------------------------------------- plan-grammar
case_plan_grammar(){
  local cell="case-plan-grammar"
  new_scrubbed "$cell" --roots "example-org/example-repo=$REPO"
  local out
  # TERM, LANG and ASSAY_TELEMETRY are composed only when the launching shell carries them
  # (ASSAY_TELEMETRY since c893a16f2), so set each here: the KEY-set row below must not depend on
  # the host shell.
  out="$(TERM=xterm-256color LANG=en_US.UTF-8 ASSAY_TELEMETRY=0 DRY_RUN=1 "$CELLCTL" desk "$cell" the-desk 2>&1)"
  local lines; lines="$(printf '%s\n' "$out" | grep -E '^\[dry-run\]|^\[plan\]')"
  assert "plan-grammar: the existing [dry-run] line comes first" '[[ "$(head -n1 <<<"$lines")" == \[dry-run\]* ]]'
  local env_keys; env_keys="$(grep '^\[plan\] env ' <<<"$lines" | sed -E 's/^\[plan\] env //; s/=.*$//')"
  local env_keys_sorted; env_keys_sorted="$(sort <<<"$env_keys")"
  assert "plan-grammar: [plan] env lines are sorted by KEY" '[[ "$env_keys" == "$env_keys_sorted" ]]'
  local n_env; n_env="$(grep -c '^\[plan\] env ' <<<"$lines")"
  local argv_line_no; argv_line_no="$(grep -n '^\[plan\] argv' <<<"$lines" | head -n1 | cut -d: -f1)"
  # +2: the leading [dry-run] line (1) plus every [plan] env line, then argv is the next one.
  assert "plan-grammar: [plan] argv follows every [plan] env line" '[[ -n "$argv_line_no" && "$argv_line_no" -eq $((n_env + 2)) ]]'
  assert "plan-grammar: [plan] cwd present, right after argv" '[[ "$(sed -n "$((argv_line_no+1))p" <<<"$lines")" == \[plan\]\ cwd* ]]'
  assert "plan-grammar: [plan] lock present, last" '[[ "$(tail -n1 <<<"$lines")" == \[plan\]\ lock* ]]'
  # Dereferencing: the set of [plan] env KEYs must equal the script's own SCRUBBED_ENV_KEYS, minus
  # the INACTIVE harness's namespaced var (the-desk here boots the default claude harness, so
  # CODEX_HOME never appears) — a KEY added to one and not the other fails right here.
  # The declared allowlist is read from the SHELL ORACLE's source, at its fixed path, not from
  # "$CELLCTL": the suite runs against either implementation (desk-containers/10) and a compiled
  # binary has no source to grep. The oracle stays in the tree as the reference until the cutover,
  # so this keeps the dereference honest for BOTH — the Go port has to emit the same set the
  # declared allowlist names, which is exactly the claim worth proving.
  local want; want="$(grep -oE 'SCRUBBED_ENV_KEYS="[^"]*"' "$HERE/../testdata/cellctl-shell-oracle.sh" | sed -E 's/^SCRUBBED_ENV_KEYS="//; s/"$//' | tr ' ' '\n' | grep -vx 'CODEX_HOME' | sort)"
  local got; got="$(sort <<<"$env_keys")"
  assert "plan-grammar: [plan] env KEY set equals SCRUBBED_ENV_KEYS minus the inactive harness var" '[[ "$got" == "$want" ]]'
}

assert_smoke_refused(){
  local cell="$1" fixture_home="$2" out rc
  local harness
  for harness in claude codex; do
    rc=0
    out="$("$CELLCTL" smoke "$cell" --harness "$harness" 2>&1)" || rc=$?
    assert "$cell: $harness smoke refused" '[[ $rc -ne 0 ]] && grep -q "scrubbed smoke refused: .*usr/bin/bwrap" <<<"$out"'
    assert "$cell: $harness did not run" '[[ ! -e "$fixture_home/$harness-smoke.out" ]]'
  done
}

# ---------------------------------------------------------------- smoke-ready
case_smoke_ready(){
  local cell="case-smoke-ready"
  new_scrubbed "$cell"
  local C="$CELLS_ROOT/$cell"
  local fixture_home="$C/home"
  local CLAUDE_STATE="$fixture_home/claude-state" CODEX_STATE="$fixture_home/codex-state"
  rm -rf "$CLAUDE_STATE" "$CODEX_STATE"; mkdir -p "$CLAUDE_STATE" "$CODEX_STATE"
  printf 'READY\n' > "$CLAUDE_STATE/answer"; printf 'READY\n' > "$CODEX_STATE/answer"
  rm -f "$fixture_home/claude-smoke.out" "$fixture_home/codex-smoke.out"
  local out rc=0
  if [[ "${CELLCTL_EXPECT_MISSING_BWRAP:-}" == 1 ]]; then
    assert_smoke_refused "$cell" "$fixture_home"
    return
  fi
  out="$("$CELLCTL" smoke "$cell" --harness claude 2>&1)" || rc=$?
  assert "smoke-ready(claude): exits 0" '[[ $rc -eq 0 ]]'
  assert "smoke-ready(claude): prints READY" '[[ "$(tail -n1 <<<"$out")" == "READY" ]]'
  assert "smoke-ready(claude): invoked with -p (claude arm)" 'grep -q -- "-p" "$fixture_home/claude-smoke.out"'
  assert "smoke-ready(claude): under the cell home" 'grep -qxF "HOME=$fixture_home" "$fixture_home/claude-smoke.out"'
  rc=0
  out="$("$CELLCTL" smoke "$cell" --harness codex 2>&1)" || rc=$?
  assert "smoke-ready(codex): exits 0" '[[ $rc -eq 0 ]]'
  assert "smoke-ready(codex): prints READY" '[[ "$(tail -n1 <<<"$out")" == "READY" ]]'
  assert "smoke-ready(codex): invoked with exec --ephemeral --sandbox read-only (codex arm)" 'grep -q -- "--ephemeral --sandbox read-only" "$fixture_home/codex-smoke.out"'
  assert "smoke-ready(codex): under the cell home" 'grep -qxF "HOME=$fixture_home" "$fixture_home/codex-smoke.out"'
}

# ---------------------------------------------------------------- smoke-not-ready
case_smoke_not_ready(){
  local cell="case-smoke-not-ready"
  new_scrubbed "$cell"
  local fixture_home="$CELLS_ROOT/$cell/home"
  local CLAUDE_STATE="$fixture_home/claude-state"
  rm -rf "$CLAUDE_STATE"; mkdir -p "$CLAUDE_STATE"
  printf 'READY\n' > "$CLAUDE_STATE/answer"; printf '2\n' > "$CLAUDE_STATE/exit-code"
  local out rc=0
  if [[ "${CELLCTL_EXPECT_MISSING_BWRAP:-}" == 1 ]]; then
    assert_smoke_refused "$cell" "$fixture_home"
    return
  fi
  out="$("$CELLCTL" smoke "$cell" --harness claude 2>&1)" || rc=$?
  assert "smoke-not-ready: READY-but-nonzero-exit → exit 1" '[[ $rc -eq 1 ]]'
  assert "smoke-not-ready: READY-but-nonzero-exit → 'smoke: not ready:' line" 'grep -q "smoke: not ready:" <<<"$out"'
  rm -rf "$CLAUDE_STATE"; mkdir -p "$CLAUDE_STATE"
  printf 'I cannot\n' > "$CLAUDE_STATE/answer"; printf '0\n' > "$CLAUDE_STATE/exit-code"
  rc=0
  out="$("$CELLCTL" smoke "$cell" --harness claude 2>&1)" || rc=$?
  assert "smoke-not-ready: a wrong-but-well-formed answer → exit 1" '[[ $rc -eq 1 ]]'
  assert "smoke-not-ready: names what it said instead" 'grep -q "smoke: not ready: I cannot" <<<"$out"'
}

# ---------------------------------------------------------------- lock
case_lock(){
  local cell="case-lock"
  new_scrubbed "$cell"
  if [[ "${CELLCTL_EXPECT_MISSING_BWRAP:-}" == 1 ]]; then
    assert_launch_refused "$cell"
    return
  fi
  local C="$CELLS_ROOT/$cell"
  "$CELLCTL" desk "$cell" worker-desk </dev/null >/dev/null 2>&1
  for i in $(seq 1 50); do [[ -f "$C/run/lock.d/pid" ]] && break; sleep 0.1; done
  local out rc=0
  out="$("$CELLCTL" desk "$cell" worker-desk </dev/null 2>&1)" || rc=$?
  assert "lock: a second desk while the pid is alive exits 4" '[[ $rc -eq 4 ]]'
  assert "lock: names the exact refusal" 'grep -q "is already running (pid" <<<"$out"'
  assert "lock: names cellctl down as the release" 'grep -q "cellctl down $cell to release" <<<"$out"'
  "$CELLCTL" down "$cell" >/dev/null 2>&1
  local dead; dead="$(fresh_deadpid)"
  mkdir -p "$C/run/lock.d"; printf '%s' "$dead" > "$C/run/lock.d/pid"
  # stdout-only, exactly as case_status: `stale-lock <pid>` is the status stdout contract, so this
  # capture must not merge the Go port's stderr P3 echo (see the note above case_status).
  out="$("$CELLCTL" status "$cell")"
  assert "lock: status reports stale-lock on a dead pid" '[[ "$out" == "stale-lock $dead" ]]'
  "$CELLCTL" down "$cell" >/dev/null 2>&1
  assert "lock: down clears the stale lock" '[[ ! -d "$C/run/lock.d" ]]'
  rc=0
  "$CELLCTL" desk "$cell" worker-desk </dev/null >/dev/null 2>&1 || rc=$?
  assert "lock: after down, desk proceeds" '[[ $rc -eq 0 ]]'
  "$CELLCTL" down "$cell" >/dev/null 2>&1
}

# ---------------------------------------------------------------- status
# `status` has a MACHINE-READABLE stdout contract — exactly one token per state (`stopped`,
# `running <session>`, `stale-lock <pid>`) — so these captures assert stdout alone and do NOT
# merge stderr with `2>&1`. The Go port writes deskkit's P3 effective-config echo to stderr once
# per run, like every roster-reading desk main; the bash oracle writes none. Merging stderr into
# an EXACT-MATCH capture was the bug: it is not part of the status contract, and dropping the
# `2>&1` is what asserts the contract, not a filter over a polluted stream. The grep-based
# captures elsewhere in this file keep their `2>&1` on purpose — they assert on refusal text that
# cellctl prints to stderr, and a substring match tolerates the echo lines.
case_status(){
  local cell="case-status"
  new_scrubbed "$cell"
  if [[ "${CELLCTL_EXPECT_MISSING_BWRAP:-}" == 1 ]]; then
    assert_launch_refused "$cell"
    return
  fi
  local out
  out="$("$CELLCTL" status "$cell")"
  assert "status: a fresh cell is stopped" '[[ "$out" == "stopped" ]]'
  "$CELLCTL" desk "$cell" worker-desk </dev/null >/dev/null 2>&1
  out="$("$CELLCTL" status "$cell")"
  assert "status: a live cell reports running <session>" '[[ "$out" == "running ${cell}-cell" ]]'
  "$CELLCTL" down "$cell" >/dev/null 2>&1
  out="$("$CELLCTL" status "$cell")"
  assert "status: after down, stopped again" '[[ "$out" == "stopped" ]]'
}

# ---------------------------------------------------------------- down
case_down(){
  local cell="case-down"
  new_scrubbed "$cell"
  if [[ "${CELLCTL_EXPECT_MISSING_BWRAP:-}" == 1 ]]; then
    assert_launch_refused "$cell"
    return
  fi
  local C="$CELLS_ROOT/$cell"
  "$CELLCTL" desk "$cell" worker-desk </dev/null >/dev/null 2>&1
  local wt="$C/worktrees/worker-desk"
  assert "down: the role worktree exists before down" '[[ -e "$wt/.git" ]]'
  "$CELLCTL" down "$cell" >/dev/null 2>&1
  assert "down: the private-socket tmux session is gone" '! tmux -S "$C/run/tmux.sock" has-session -t "=${cell}-cell:" 2>/dev/null'
  assert "down: the lock dir is cleared" '[[ ! -d "$C/run/lock.d" ]]'
  assert "down: the worktree under <cell>/worktrees/ is KEPT" '[[ -e "$wt/.git" ]]'
}

# ---------------------------------------------------------------- legacy-kinds
case_legacy_kinds(){
  local cell="case-legacy-local"
  mkdir -p "$CELLS_ROOT/$cell/home/.config/assay"
  printf 'CELL=%s\nCELL_KIND=local\nCELL_REPO=%s\n' "$cell" "$REPO" > "$CELLS_ROOT/$cell/cell.env"
  local rc=0
  "$CELLCTL" check "$cell" >/dev/null 2>&1 || rc=$?
  assert "legacy-kinds: a retired CELL_KIND=local registration still refuses (exit 3)" '[[ $rc -eq 3 ]]'
  local out; out="$("$CELLCTL" check "$cell" 2>&1)" || true
  assert "legacy-kinds: names every known kind, scrubbed included" 'grep -q "k8s|house|container|scrubbed" <<<"$out"'
  local kcell="case-legacy-k8s"
  mkdir -p "$CELLS_ROOT/$kcell/home/.config/assay"
  printf 'CELL=%s\nCELL_REPO=%s\n' "$kcell" "$REPO" > "$CELLS_ROOT/$kcell/cell.env"
  : > "$CELLS_ROOT/$kcell/home/.config/assay/roster.env"
  out="$(DRY_RUN=1 "$CELLCTL" desk "$kcell" the-desk 2>&1)"
  assert "legacy-kinds: cell.env without CELL_KIND still loads as k8s (untouched neighbour)" 'grep -q "kind=k8s" <<<"$out"'
}

# ---------------------------------------------------------------- deskwt-canary
# Positive control for the per-case guard in run_case: the canary really is what `deskwt` resolves
# to on this suite's PATH (the lookup both launchers do), and a call really is recorded — so an
# empty log means "never called", not "the recorder is broken or shadowed".
case_deskwt_canary(){
  assert "deskwt-canary: deskwt on PATH resolves to the recording stub" '[[ "$(command -v deskwt)" == "$T/bin/deskwt" ]]'
  local rc=0
  deskwt role-init --help >/dev/null 2>&1 || rc=$?
  assert "deskwt-canary: the stub refuses like the installed tool (exit 5)" '[[ $rc -eq 5 ]]'
  assert "deskwt-canary: a call is recorded" 'grep -qx "deskwt role-init --help" "$DESKWT_CALLS"'
  : > "$DESKWT_CALLS"   # the control's own call is not a finding for the per-case guard
  # A real launch with CELLCTL_DESKWT=1 DOES look deskwt up on this PATH and the stub records it:
  # the guard sees a real launch, not just a hand call.
  local cell="case-deskwt-canary"
  new_scrubbed "$cell"
  CELLCTL_DESKWT=1 "$CELLCTL" desk "$cell" worker-desk </dev/null >/dev/null 2>&1 || true
  assert "deskwt-canary: with CELLCTL_DESKWT=1 a real launch IS recorded" '[[ -s "$DESKWT_CALLS" ]]'
  "$CELLCTL" down "$cell" >/dev/null 2>&1 || true
  : > "$DESKWT_CALLS"
}

# ---------------------------------------------------------------- driver
run_case(){
  : > "$DESKWT_CALLS"
  run_case_body "$1"
  # Every case: the installed deskwt (here the canary shadowing it) was never called. A stub
  # nothing reads is silent, so this is the check that it cannot go unused again.
  assert "$1: deskwt never called (no write to the operator's audit log)" '[[ ! -s "$DESKWT_CALLS" ]]'
}

run_case_body(){
  case "$1" in
    new) case_new ;;
    check-pass) case_check_pass ;;
    check-pem) case_check_pem ;;
    check-roster) case_check_roster ;;
    check-home-mode) case_check_home_mode ;;
    env-scrub) case_env_scrub ;;
    plan-grammar) case_plan_grammar ;;
    smoke-ready) case_smoke_ready ;;
    smoke-not-ready) case_smoke_not_ready ;;
    lock) case_lock ;;
    status) case_status ;;
    down) case_down ;;
    legacy-kinds) case_legacy_kinds ;;
    deskwt-canary) case_deskwt_canary ;;
    *) echo "scrubbed-cell.test.sh: unknown --case '$1'" >&2; exit 2 ;;
  esac
}

if [[ "${1:-}" == "--case" ]]; then
  [[ -n "${2:-}" ]] || { echo "scrubbed-cell.test.sh: --case needs a name" >&2; exit 2; }
  echo "[case $2]"
  run_case "$2"
else
  for c in new check-pass check-pem check-roster check-home-mode env-scrub plan-grammar \
           smoke-ready smoke-not-ready lock status down legacy-kinds deskwt-canary; do
    echo "[case $c]"
    run_case "$c"
  done
fi

echo
if [[ "$fails" -eq 0 ]]; then echo "scrubbed-cell.test.sh: OK"; else echo "scrubbed-cell.test.sh: $fails FAILED"; exit 1; fi
