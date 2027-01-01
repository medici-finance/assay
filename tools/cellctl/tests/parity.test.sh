#!/usr/bin/env bash
# parity.test.sh — the cross-implementation ORACLE DIFF for cellctl (desk-containers/10).
#
# Two implementations, one fixture, one diff. For every cell in the matrix below this runs
# `DRY_RUN=1 <impl> <verb> <args>` under BOTH implementations against byte-identical fixtures,
# normalises the two things that legitimately differ (the implementation's own path, and the
# fixture root each copy was given), adds the explicitly declared Go extensions to
# the frozen oracle expectation (parity-extensions.sh), and diffs stdout+stderr and
# the exit code. Any difference is
# a divergence naming `<kind>/<harness>/<cockpit>/<verb>`, and the harness exits 1.
#
#   CELLCTL_A=tools/cellctl/testdata/cellctl-shell-oracle.sh CELLCTL_B=tools/desk/cellctl bash tools/cellctl/tests/parity.test.sh
#
# Both sides default to the bash oracle, so a bare run is the TRIVIAL pass that proves the harness
# itself is wired up (the state Task step 2 of the brief asks for, before the port exists).
#
# Matrix: kinds {k8s, house, container, scrubbed} × harness {claude, codex} × cockpit
# {tmux, herdr, orca} × verbs {check, desk, up, down, set, ls, smoke, status}, plus `new` per kind
# × forge {github, gitlab}, plus one nested-name `new` (`team/fresh`) per kind in NESTED_KINDS (empty since desk-containers/16).
# `new` has no dry run — parity there is the byte-diff of the tree each implementation scaffolds
# into its own CELLS_ROOT, mode bits included.
#
# `deskd` is DELIBERATELY absent: it has no DRY_RUN plan path in the oracle, so there is nothing
# to diff, and giving it one would mean editing the oracle (which this brief forbids). Its port is
# proven at the source level instead — see the brief's rows 10 and 15.
#
#   PARITY_ONLY=<kind>/<harness>/<cockpit>/<verb>   run exactly one cell (substring match on the
#                                                   cell id, so PARITY_ONLY=desk narrows to the
#                                                   desk verb across the whole matrix)
#   CELLCTL_PARITY_MUTATE=<key>                     passed through to BOTH sides untouched; the Go
#                                                   binary honours it only in a `-tags parity`
#                                                   build (the brief's row 5 negative control)
#
# NO live anything: the harness runs `env -i`-clean-ish with a private stub PATH (claude, codex,
# tmux, herdr, orca, curl, pkill and the desk verbs are all stubs), KUBECONFIG=/dev/null, and a
# throwaway git checkout per fixture. Nothing here reaches a network, a cluster or a real harness.
# shellcheck disable=SC2016

# POSIX preamble (#7068). Everything below it is bash: pipefail, [[ ]], arrays, process
# substitution. Run as `sh parity.test.sh`, this file reaches here under dash or under bash in
# POSIX mode (macOS sh), and both stop on bash syntax before any cell runs. So re-execute the
# same file under bash, once, with the same arguments and environment. Only the interpreter
# changes; the matrix, the normalisation and every exit code below are untouched. No bash on
# PATH, or a re-executed shell that still lands here, exits 2 and never reads as a pass.
parity_posix=no
case ":${SHELLOPTS:-}:" in *:posix:*) parity_posix=yes ;; esac
if [ -z "${BASH_VERSION:-}" ] || [ "$parity_posix" = yes ]; then
  if [ -n "${PARITY_BASH_REEXEC:-}" ]; then
    echo "parity: still not under bash (or still in POSIX mode) after re-exec; run it with bash" >&2
    exit 2
  fi
  command -v bash >/dev/null 2>&1 || { echo "parity: this harness needs bash, and none is on PATH" >&2; exit 2; }
  PARITY_BASH_REEXEC=1
  export PARITY_BASH_REEXEC
  unset POSIXLY_CORRECT
  exec bash "$0" "$@"
fi
unset PARITY_BASH_REEXEC parity_posix

set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=parity-extensions.sh
source "$HERE/parity-extensions.sh" || exit 2
abspath(){ case "$1" in /*) printf '%s\n' "$1";; *) printf '%s\n' "$PWD/$1";; esac; }
CELLCTL_A="$(abspath "${CELLCTL_A:-$HERE/../testdata/cellctl-shell-oracle.sh}")"
CELLCTL_B="$(abspath "${CELLCTL_B:-$HERE/../testdata/cellctl-shell-oracle.sh}")"
[[ -x "$CELLCTL_A" ]] || { echo "parity: CELLCTL_A is not executable: $CELLCTL_A" >&2; exit 2; }
[[ -x "$CELLCTL_B" ]] || { echo "parity: CELLCTL_B is not executable: $CELLCTL_B" >&2; exit 2; }

# /tmp, never $TMPDIR: a scrubbed fixture's cell dir carries `run/tmux.sock`, and `sun_path` has a
# hard ~104-byte limit macOS's default $TMPDIR blows on its own (scrubbed-cell.test.sh's note).
# Fail closed before the EXIT trap: on bash 3.2 `cd ""` succeeds, so a failed mktemp
# must never leave T at the caller's directory for the trap to delete (#6161).
made="$(mktemp -d /tmp/cellctl-parity.XXXXXX)" || exit 1
[ -n "$made" ] && [ -d "$made" ] || exit 1
T="$(cd "$made" && pwd -P)" || exit 1
[ -n "$T" ] || exit 1
trap 'rm -rf "$T"' EXIT
# The fixtures must not take mode bits from the host. Where /tmp carries the setgid bit (a
# runner whose /tmp is a group-owned volume), every directory made under it inherits that bit.
# GNU chmod and mkdir keep it on a numeric `700`, Go's os.Chmod clears it, and both sides' trees
# then differ for a reason neither implementation chose (#9132). Clear it on this root once, as
# macOS already behaves, and stop if it will not clear. Every mode comparison stays as it is.
chmod g-s "$T" 2>/dev/null
[ ! -g "$T" ] || { echo "parity: cannot clear the setgid bit on the fixture root $T" >&2; exit 2; }

# Linux qualification may never count an absent launcher as a passing run.
missing_bwrap=0
if [[ "$OSTYPE" == linux* && ! -e /usr/bin/bwrap ]]; then
  if [[ "${ASSAY_REQUIRE_BWRAP:-}" == 1 ]]; then
    echo "parity: qualification requires /usr/bin/bwrap" >&2
    exit 2
  fi
  missing_bwrap=1
elif [[ "$OSTYPE" == linux* ]] && ! why="$(LC_ALL=C /usr/bin/bwrap --unshare-user --ro-bind / / /bin/true 2>&1)" &&
  [[ "$why" == *"setting up uid map: Read-only file system"* ]]; then
  # The suite runs inside a sandbox, where bubblewrap cannot start another one: for a confined
  # cell this is a host without it. A bubblewrap that is broken in any other way still diverges.
  # Its own words are not repeated: the runner of the checks takes them for the reason of a failure.
  if [[ "${ASSAY_REQUIRE_BWRAP:-}" == 1 ]]; then
    echo "parity: qualification requires a /usr/bin/bwrap that can start a sandbox" >&2
    exit 2
  fi
  echo "parity: inside a sandbox, so confined cells are compared as on a host without /usr/bin/bwrap"
  missing_bwrap=1
fi

ONLY="${PARITY_ONLY:-}"
cells=0; divergent=0; divergent_names=()

# -------------------- stubs
# Each fixture has the same stub behaviour. A stub's own path normalises away with its fixture root.
mk_stubs(){
  local b="$1"
  mkdir -p "$b"
  cat > "$b/claude" <<'EOF'
#!/usr/bin/env bash
case "${1:-}" in
  --version) echo "1.0.0 (stub)"; exit 0;;
  plugin)
    case "${2:-}" in
      list) echo '[{"id":"assay@assay","enabled":true}]'; exit 0;;
      enable) echo 'Plugin "assay@assay" is already enabled'; exit 1;;
    esac; exit 0;;
esac
echo "[stub claude] $*"
exit 0
EOF
  cat > "$b/codex" <<'EOF'
#!/usr/bin/env bash
case "${1:-}" in
  --version) echo "codex 0.154.0 (stub)"; exit 0;;
  features) [[ "${2:-}" == list ]] && { echo 'multi_agent stable true'; exit 0; }; exit 2;;
  login) echo "Logged in (stub)"; exit 0;;
  config) case "${2:-}" in --help) echo "Usage: codex config <get|set>"; exit 0;; get) echo true; exit 0;; esac; exit 0;;
  plugin) case "${2:-}" in --help) echo "Usage: codex plugin <list>"; exit 0;; list) echo "assay@assay"; exit 0;; esac; exit 0;;
esac
echo "[stub codex] $*"
exit 0
EOF
  # tmux: never a real server. `has-session` always says no; everything else is a quiet no-op.
  cat > "$b/tmux" <<'EOF'
#!/usr/bin/env bash
for a in "$@"; do case "$a" in has-session) exit 1;; list-panes) echo 4242; exit 0;; esac; done
exit 0
EOF
  cat > "$b/herdr" <<'EOF'
#!/usr/bin/env bash
last="${*: -1}"
if [[ "$last" == "--help" ]]; then
  case "${1:-}" in
    tab)       echo "Usage: herdr tab <create|list|close>";;
    pane)      echo "Usage: herdr pane <run|read>";;
    workspace) echo "Usage: herdr workspace <create|list>";;
    *)         echo "Usage: herdr <tab|pane|workspace|agent>";;
  esac
  exit 0
fi
case "${1:-} ${2:-}" in
  "workspace list") echo '{"result":{"workspaces":[{"workspace_id":"ws-stub"}]}}'; exit 0;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"ws-stub"},"tab":{"tab_id":"tab-default"}}}'; exit 0;;
  "tab list") echo '{"result":{"tabs":[]}}'; exit 0;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"pane-stub"}}}'; exit 0;;
esac
exit 0
EOF
  cat > "$b/orca" <<'EOF'
#!/usr/bin/env bash
last="${*: -1}"
if [[ "$last" == "--help" ]]; then
  case "${1:-} ${2:-}" in
    "terminal create") echo "Usage: orca terminal create --worktree <selector> --name <n> --command <cmd>";;
    "terminal close")  echo "Usage: orca terminal close --worktree <selector> --all";;
    "terminal --help") echo "Usage: orca terminal <create|list|close>";;
    "automations create") echo "Usage: orca automations create --name --repo --trigger --precheck --prompt --provider";;
    "automations --help") echo "Usage: orca automations <create|list|delete>";;
    "repo --help") echo "Usage: orca repo <add|list>";;
    *) echo "Usage: orca <repo|terminal|automations>";;
  esac
  exit 0
fi
exit 0
EOF
  # curl: deskd_up's health probe must FAIL deterministically (there is no deskd here).
  printf '#!/usr/bin/env bash\nexit 7\n' > "$b/curl"
  # pkill: never touches a real process from a test.
  printf '#!/usr/bin/env bash\nexit 1\n' > "$b/pkill"
  # deskwt: worktree_via_deskwt probes `deskwt role-init --help`; refuse it so the oracle and the
  # port both take cellctl's own worktree path (which is not reached under DRY_RUN anyway).
  printf '#!/usr/bin/env bash\nexit 1\n' > "$b/deskwt"
  chmod +x "$b"/*
}

# mk_roster <file> <slug> — a roster that actually LOADS, not a one-line stub.
#
# `check`'s "roster parses" row is the oracle shelling to `deskroster repos --scope scan`, and
# the REAL deskroster exits 6 on an unconfigured roster (verified: a file carrying only
# ASSAY_ALLOWED_REPOS is refused). The Go port asks deskkit the same question in-process. A
# fixture roster too thin to load would therefore make the row disagree only because the STUB
# here always exits 0 — a harness artefact, not a divergence — so the fixture carries a roster a
# real cell would carry: a bless authority, trusted logins, forge-qualified bot bindings and the
# write scope.
mk_roster(){
  local f="$1" slug="$2"
  cat > "$f" <<ROSTER
ASSAY_BLESS_LOGIN=example-operator:1001
ASSAY_TRUSTED_LOGINS=example-operator:1001
ASSAY_TRUSTED_BOT_SLUGS=github:example-worker-app:2001,github:example-reviewer-app:2002
ASSAY_REPO_FORGES=$slug=github
ASSAY_ALLOWED_REPOS=$slug
ASSAY_SCAN_REPOS=$slug
ROSTER
  chmod 600 "$f"
}

mk_deskbin(){
  local b="$1" v
  mkdir -p "$b"
  for v in deskboot deskroster deskwt deskboard deskdispatch deskpr deskfile deskpost desktoken; do
    printf '#!/usr/bin/env bash\nexit 0\n' > "$b/$v"
    chmod +x "$b/$v"
  done
}

# -------------------- fixture
# mk_fixture <root> <kind> <harness> <cockpit> <forge> — a complete, self-contained world: a HOME,
# an operator config home, a git checkout, a stub PATH, a desk-tools bindir and one cell named
# `cell`. Written by HAND, never by `cellctl new`: the fixture must not depend on the
# implementation under test.
mk_fixture(){
  local root="$1" kind="$2" harness="$3" cockpit="$4" forge="$5"
  local home="$root/home" real="$root/realconfig" repo="$root/repo"
  # Two `local` lines, never `local cells=… d="$cells/cell"`: in ONE `local` statement the
  # expansion of $cells is resolved before `cells` itself is assigned (the same bash gotcha
  # cmd_desk's mvar/model pair is split for) — under `set -u` that aborts the fixture build
  # silently, and every cell then compares two identical "no such cell" refusals.
  local cellsdir="$root/cells"
  local d="$cellsdir/cell"
  mkdir -p "$home/.config/gh" "$home/.claude" "$home/.codex" "$real" "$cellsdir"
  printf '[user]\n\tname = Example Operator\n\temail = operator@example.invalid\n' > "$home/.gitconfig"
  printf '[features]\nmulti_agent = true\n' > "$home/.codex/config.toml"
  mk_roster "$real/roster.env" example-org/example-repo
  printf 'DESK_APP_ID=1\n' > "$real/apps.env"
  mk_stubs "$root/bin"
  mk_deskbin "$root/deskbin"
  printf '#!/usr/bin/env bash\nexit 0\n' > "$root/bin/launcher"; chmod +x "$root/bin/launcher"
  # The cell's checkout. One commit, an origin pointing at itself, docs/streams so a stream-root
  # row resolves, AGENTS.md + .agents/skills so the codex harness rows resolve.
  mkdir -p "$repo/docs/streams" "$repo/.agents/skills/assay"
  printf 'Assay resident operating rules\n' > "$repo/AGENTS.md"
  git init -q -b main "$repo" >/dev/null 2>&1
  # No automatic maintenance: the detached `git maintenance run --auto` the commit would fork
  # removes objects/maintenance.lock while fresh_verb_fixture copies the tree, and the strict
  # `cp -pRP` fails (#9740). In the fixture's own config, before its first commit.
  git -C "$repo" config maintenance.auto false
  git -C "$repo" config gc.auto 0
  [[ "$(git -C "$repo" config --local --get maintenance.auto)" == false &&
     "$(git -C "$repo" config --local --get gc.auto)" == 0 ]] ||
    { echo "parity: the fixture repository lacks maintenance.auto=false or gc.auto=0: $repo" >&2; exit 2; }
  git -C "$repo" -c user.name=t -c user.email=t@example.invalid add -A >/dev/null 2>&1
  git -C "$repo" -c user.name=t -c user.email=t@example.invalid commit -qm init >/dev/null 2>&1
  git -C "$repo" remote add origin "$repo" >/dev/null 2>&1
  mkdir -p "$d/home/.config/assay" "$d/worktrees" "$d/index" "$d/bin"
  local roots="example-org/example-repo=$repo"
  local common="ROLES=\"the-desk review-desk verify-desk intake-desk worker-desk\"
CELL_COCKPIT=$cockpit
DESK_MODEL_DEFAULT=sonnet
DESK_MODEL_the_desk=fable
CELL_HARNESS=$harness"
  case "$kind" in
    k8s)
      ln -s "$home/.config/gh" "$d/home/.config/gh"
      ln -s "$home/.gitconfig" "$d/home/.gitconfig"
      printf 'DESK_APP_ID=1\n' > "$d/home/.config/assay/apps.env"
      mk_roster "$d/home/.config/assay/roster.env" example-org/example-repo
      # Deliberately NOT a PEM-shaped literal: `check`'s row only asserts the file is readable
      # ([[ -r ]]), nothing here ever parses a key, and a real BEGIN/END block in a committed
      # fixture is exactly what the outbound-write scan refuses.
      printf 'stub deskd app key placeholder (never parsed)\n' > "$d/home/.config/assay/deskd-app.pem"
      printf 'cells: []\n' > "$d/cells-cell.yaml"
      if [[ "$forge" == "gitlab" ]]; then
        printf 'stub\n' > "$d/home/.config/assay/gitlab-deskd.token"
        cat > "$d/cell.env" <<EOF
CELL=cell
CELL_KIND=k8s
CELL_FORGE=gitlab
CELL_REPO=$repo
CELL_ROOTS=$roots
CELLS_CONFIG=$d/cells-cell.yaml
FORGE_API_BASE=https://gitlab.example.invalid/api/v4
GITLAB_API_BASE=https://gitlab.example.invalid/api/v4
GITLAB_GROUP=example-group
GITLAB_TOKEN_STORE=$d/home/.config/assay
DESKD_GITLAB_TOKEN_FILE=$d/home/.config/assay/gitlab-deskd.token
DESKD_ADDR=127.0.0.1:8787
DESKD_INDEX=$d/index/index.db
$common
EOF
      else
        cat > "$d/cell.env" <<EOF
CELL=cell
CELL_KIND=k8s
CELL_FORGE=github
CELL_REPO=$repo
CELL_ROOTS=$roots
CELLS_CONFIG=$d/cells-cell.yaml
FORGE_API_BASE=https://api.github.example.invalid
DESKD_ADDR=127.0.0.1:8787
DESKD_INDEX=$d/index/index.db
DESKD_APP_PEM=$d/home/.config/assay/deskd-app.pem
DESKD_APP_ID_VAR=DESK_APP_ID
ORGS=example-org
$common
EOF
      fi
      ;;
    house)
      # The common part above created .config/assay as a DIRECTORY; a house cell's is a SYMLINK
      # to the operator's own config home, so the directory is removed first — otherwise `ln -s`
      # lands a link INSIDE it and the cell has no roster at all.
      rmdir "$d/home/.config/assay"
      ln -s "$real" "$d/home/.config/assay"
      ln -s "$home/.config/gh" "$d/home/.config/gh"
      ln -s "$home/.gitconfig" "$d/home/.gitconfig"
      cat > "$d/cell.env" <<EOF
CELL=cell
CELL_KIND=house
CELL_FORGE=github
CELL_REPO=$repo
CELL_ROOTS=$roots
FORGE_API_BASE=https://api.github.example.invalid
$common
DESKD=0
DESKD_ADDR=127.0.0.1:8787
EOF
      ;;
    container)
      cat > "$d/cell.env" <<EOF
CELL=cell
CELL_KIND=container
CELL_REPO=$repo
CELL_CONTAINER_LAUNCHER=$root/bin/launcher
ROLES="the-desk"
CELL_ROOTS=$roots
CELL_COCKPIT=$cockpit
DESK_MODEL_DEFAULT=sonnet
DESK_MODEL_the_desk=fable
CELL_HARNESS=$harness
DESKD=0
EOF
      ;;
    scrubbed)
      mkdir -p "$d/tmp" "$d/run" "$d/home/.config/gh" "$d/home/.claude" "$d/home/.codex"
      : > "$d/home/.gitconfig"
      mk_roster "$d/home/.config/assay/roster.env" example-org/example-repo
      chmod 700 "$d/home" "$d/home/.config" "$d/home/.config/assay" "$d/tmp"
      chmod 600 "$d/home/.config/assay/roster.env"
      cat > "$d/cell.env" <<EOF
CELL=cell
CELL_KIND=scrubbed
CELL_REPO=$repo
CELL_REPO_SLUG=example-org/example-repo
CELL_ROOTS=$roots
DESK_TOOLS_BIN=$root/deskbin
$common
DESKD=0
EOF
      ;;
  esac
}

# -------------------- run + normalise
# The ONLY things normalised: the implementation's own path (each copy is at a different path by
# construction), the fixture root (each copy gets its own), and the two clock-derived tokens the
# oracle itself stamps into a session name / backup filename (`<8>T<6>Z`, `<8>-<6>`) plus the
# scaffold date. Everything else is compared byte for byte.
normalise(){
  local root="$1" impl="$2"
  # ROOT FIRST, then the implementation path. The other order is a real bug: a build placed at
  # /tmp/cellctl-parity is a PREFIX of a fixture root at /private/tmp/cellctl-parity.XXXX, so
  # substituting the implementation first eats half of every root path and the two sides diff on
  # paths that are actually identical.
  # Both SPELLINGS of the implementation path, longest first. The oracle re-invokes itself by a
  # path it resolved for itself ($SELF: dirname, cd, pwd), which is not the string CELLCTL_A was
  # given when that string goes through a symlink or a `tests/../` hop — and `up`'s per-role
  # command lines print exactly that resolved form.
  local implreal; implreal="$(cd "$(dirname "$impl")" && pwd -P)/$(basename "$impl")"
  # The P3 effective-config echo is deskkit's, not cellctl's grammar. Every roster-reading main in
  # tools/desk writes it to stderr once per run — one `assay-config: … digest=sha256:…` line by
  # default, the full block in CI, on a change, on a refusal or on ASSAY_CONFIG_ECHO=full; both
  # forms carry the same prefix, so the one rule below drops either — and the Go port is one of
  # those mains: it consults
  # the cell home's roster for `check`'s write-authorisation rows, so
  # TestEveryRosterReadingMainDeclaresClassAndEchoes requires the echo (the alternative — a name
  # that hides the read from that guard's detector — was ruled out). The shell oracle predates the
  # echo and makes no in-process trust decision, so it emits none of these lines.
  #
  # Dropping them here is therefore the same kind of normalisation as <ts> and <root>: it removes
  # what is NOT part of the contract being compared, so the diff keeps saying what it is for —
  # whether the two implementations agree on cellctl's own plans, refusals and verb output. It is
  # applied to BOTH sides, so it can only ever hide a line the oracle never prints; it cannot mask
  # a divergence in cellctl's own output, none of which is prefixed "assay-config: ".
  #
  # The `[defaults] created` line is the same case: the machine-wide defaults file exists only in
  # the Go program, whose `new` writes it into a cells root that has none and says so in one
  # line. The oracle has no such file and prints no such line, and the file itself sits beside
  # the cells, outside the cell directory tree_manifest compares. What the file does is asserted
  # by Go tests, not by this diff.
  #
  # The `host:` rows of `check` are the same case again: only the Go program prints
  # them, and what they say depends on the host, not on the fixture. Go tests assert them.
  sed \
    -e '/^assay-config: /d' \
    -e '/^\[defaults\] created /d' \
    -e '/^  [a-z?]*  *\(could-not-check: \)*host: /d' \
    -e "s#$root#<root>#g" \
    -e "s#$implreal#<cellctl>#g" \
    -e "s#$impl#<cellctl>#g" \
    -e 's#[0-9]\{8\}T[0-9]\{6\}Z#<ts>#g' \
    -e 's#[0-9]\{8\}-[0-9]\{6\}#<ts>#g' \
    -e 's#scaffolded [0-9]\{4\}-[0-9]\{2\}-[0-9]\{2\}#scaffolded <date>#g'
}

# run_impl <root> <impl> <outfile> <kind> <harness> <verb-and-args...>
run_impl(){
  local root="$1" impl="$2" out="$3" kind="$4" harness="$5"; shift 5
  local rc=0
  # The frozen oracle predates confinement. On an unprovisioned Linux
  # host, leave its harness discoverable but make every probe fail. The
  # Go side keeps a working stub so an unconfined fallback would diverge.
  if [[ $missing_bwrap == 1 && "$kind/$1" == scrubbed/check && "$impl" -ef "$HERE/../testdata/cellctl-shell-oracle.sh" ]]; then
    printf '#!/bin/sh\nexit 1\n' > "$root/bin/$harness" || exit 2
  fi
  env -i \
    HOME="$root/home" \
    PATH="$root/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
    SHELL=/bin/bash \
    TERM=xterm-256color \
    LANG=C \
    TMPDIR="$root/tmp" \
    KUBECONFIG=/dev/null \
    GIT_CONFIG_NOSYSTEM=1 \
    GIT_TERMINAL_PROMPT=0 \
    CELLS_ROOT="$root/cells" \
    DESK_TOOLS_BIN="$root/deskbin" \
    ASSAY_CONFIG_HOME="$root/realconfig" \
    CELLCTL_ORCA_TIMEOUT=1 \
    CELLCTL_DESKWT=0 \
    ${CELLCTL_PARITY_MUTATE:+CELLCTL_PARITY_MUTATE="$CELLCTL_PARITY_MUTATE"} \
    DRY_RUN=1 \
    "$impl" "$@" > "$out.raw" 2>&1 < /dev/null || rc=$?
  if ! normalise "$root" "$impl" < "$out.raw" | expect_extensions "$impl" "$kind" "$harness" "$@" > "$out"; then
    echo "parity: could not construct expected output for $kind/$harness/$1" >&2
    exit 2
  fi
  printf 'exit=%d\n' "$rc" >> "$out"
}

# tree_manifest <root> <impl> <dir> — the byte-diff surface for `new`: every path under <dir>,
# its mode bits, and (for a regular file) its normalised content.
tree_manifest(){
  local root="$1" impl="$2" dir="$3" p mode
  [[ -d "$dir" ]] || { echo "<no tree>"; return 0; }
  while IFS= read -r p; do
    mode="$(stat -c '%a' "$p" 2>/dev/null || stat -f '%Lp' "$p" 2>/dev/null)"
    printf '%s %s %s\n' "$(printf '%s' "${p#$dir}")" "$mode" "$( [[ -L "$p" ]] && echo link || ( [[ -d "$p" ]] && echo dir || echo file ) )"
    if [[ -f "$p" && ! -L "$p" ]]; then
      normalise "$root" "$impl" < "$p" | sed 's/^/    | /'
    fi
  done < <(find "$dir" | LC_ALL=C sort) | normalise "$root" "$impl"
}

# fixture_ok <id> <rootA> <rootB> — a fixture that failed to build makes BOTH sides print the same
# "no such cell" refusal, which diffs clean. That is a green lamp wired to nothing, so the build is
# asserted here and a broken one is a DIVERGENT cell, never a silent pass.
fixture_ok(){
  local id="$1" a="$2" b="$3"
  if [[ -f "$a/cells/cell/cell.env" && -f "$b/cells/cell/cell.env" && -d "$a/repo/.git" && -d "$b/repo/.git" ]]; then
    return 0
  fi
  echo "  DIVERGENT  $id — fixture did not build (no cell.env or no checkout under $a / $b)"
  cells=$((cells+1)); divergent=$((divergent+1)); divergent_names+=("$id(fixture)")
  return 1
}

# verdict <id> — diff the two captured transcripts, count the cell, and (PARITY_DEBUG=1) show what
# was actually compared, so a cell that is "ok" because BOTH sides printed nothing is visible
# rather than silently green.
verdict(){
  local id="$1"
  if [[ "${PARITY_DEBUG:-0}" == "1" ]]; then
    echo "----- $id (A) -----"; sed 's/^/  A| /' "$T/outA"
  fi
  if diff -u "$T/outA" "$T/outB" > "$T/diff" 2>&1; then
    echo "  ok    $id"
  else
    echo "  DIVERGENT  $id"
    sed 's/^/      /' "$T/diff" | head -40
    divergent=$((divergent+1)); divergent_names+=("$id")
  fi
}

# -------------------- one matrix cell
# All eight verbs for a kind/harness/cockpit start from the same state. Build
# that state once per side. Give every verb its own copy, including Git files,
# mode bits and symlinks. Root-relative configuration and the fixture's own
# absolute symlinks resolve at the same path whenever the copy is restored.
fresh_verb_fixture(){
  local root="$1"; shift
  if [[ -e "$root" ]]; then
    echo "parity: previous fixture still exists: $root" >&2
    return 1
  fi
  if [[ -d "$root.pristine" ]]; then
    cp -pRP "$root.pristine" "$root"
  else
    mkdir -p "$root" || return 1
    mk_fixture "$root" "$@" github || return 1
    cp -pRP "$root" "$root.pristine"
  fi
}

# cell_case <id> <kind> <harness> <cockpit> <verb-and-args...>
cell_case(){
  local id="$1" kind="$2" harness="$3" cockpit="$4"; shift 4
  [[ -z "$ONLY" || "$id" == *"$ONLY"* ]] || return 0
  local key="$kind-$harness-$cockpit"
  local rootA="$T/a/$key" rootB="$T/b/$key"
  fresh_verb_fixture "$rootA" "$kind" "$harness" "$cockpit" || exit 2
  fresh_verb_fixture "$rootB" "$kind" "$harness" "$cockpit" || exit 2
  fixture_ok "$id" "$rootA" "$rootB" || return 0
  run_impl "$rootA" "$CELLCTL_A" "$T/outA" "$kind" "$harness" "$@"
  run_impl "$rootB" "$CELLCTL_B" "$T/outB" "$kind" "$harness" "$@"
  cells=$((cells+1))
  verdict "$id"
  rm -rf "$rootA" "$rootB"
}

# new_case <kind> <forge> [<cell>] — `new` has no dry run, so parity is the tree each side
# scaffolds. <cell> defaults to `fresh`; a NESTED name (`team/fresh`) is its own cell, because the
# oracle makes a nested cell's parents with `mkdir -p` and a port that creates the cell directory
# non-recursively refuses it — the tree diffed is then the top-level entry, parents included.
new_case(){
  local kind="$1" forge="$2" cell="${3:-fresh}" id="$1/$2/-/new"
  [[ "$cell" == fresh ]] || id="$kind/$forge/-/new-nested"
  [[ -z "$ONLY" || "$id" == *"$ONLY"* ]] || return 0
  local rootA="$T/a/$cells" rootB="$T/b/$cells"
  mkdir -p "$rootA" "$rootB"
  mk_fixture "$rootA" "$kind" claude tmux "$forge"
  mk_fixture "$rootB" "$kind" claude tmux "$forge"
  fixture_ok "$id" "$rootA" "$rootB" || return 0
  local -a args=()
  case "$kind" in
    k8s)       args=(new "$cell" --kind k8s --forge "$forge" --repo "REPO" --cells-yaml "ROOT/cells/cell/cells-cell.yaml")
               if [[ "$forge" == github ]]; then args+=(--orgs example-org --deskd-app-pem "ROOT/cells/cell/home/.config/assay/deskd-app.pem")
               else args+=(--group example-group); fi ;;
    house)     args=(new "$cell" --kind house --repo "REPO" --roots "example-org/example-repo=REPO") ;;
    container) args=(new "$cell" --kind container --repo example-org/example-repo --launcher "ROOT/bin/launcher") ;;
    scrubbed)  args=(new "$cell" --kind scrubbed --repo "REPO" --repo-slug example-org/example-repo --roots "example-org/example-repo=REPO") ;;
  esac
  # Two substitutions per argument, into a scalar, THEN appended. Never `arr[-1]=`: a negative
  # array subscript is bash 4.2+, and macOS ships bash 3.2 as /bin/bash — where that line is a
  # "bad array subscript" error that, without `set -e`, skipped every `new` cell and still
  # printed `parity: 0 cells, 0 divergent` and exited 0. A green run with no coverage is the
  # exact failure this harness exists to catch, so it is now impossible twice over: the code is
  # portable, and the cell-count assertion at the end refuses a short run.
  local -a argsA=() argsB=()
  local a sa sb
  for a in "${args[@]}"; do
    sa="${a//ROOT/$rootA}"; sa="${sa//REPO/$rootA/repo}"; argsA+=("$sa")
    sb="${a//ROOT/$rootB}"; sb="${sb//REPO/$rootB/repo}"; argsB+=("$sb")
  done
  run_impl "$rootA" "$CELLCTL_A" "$T/outA" "$kind" claude "${argsA[@]}"
  run_impl "$rootB" "$CELLCTL_B" "$T/outB" "$kind" claude "${argsB[@]}"
  tree_manifest "$rootA" "$CELLCTL_A" "$rootA/cells/${cell%%/*}" >> "$T/outA"
  tree_manifest "$rootB" "$CELLCTL_B" "$rootB/cells/${cell%%/*}" >> "$T/outB"
  cells=$((cells+1))
  verdict "$id"
  rm -rf "$rootA" "$rootB"
}

# -------------------- the matrix
KINDS="k8s house container scrubbed"
HARNESSES="claude codex"
COCKPITS="tmux herdr orca"
VERBS="check desk up down set ls smoke status"
FORGES="github gitlab"
# No nested-name `new` cells (desk-containers/16): the port narrowed the cell-name rule to ONE
# directory spelled [a-z0-9-] (the rule the cell-scoped stop flags name a cell by), so it now
# REFUSES `team/fresh` for every kind where the frozen oracle still scaffolds it — an intended
# divergence the oracle, which this brief forbids editing, cannot follow. The port's refusal is
# held by its own tests (cmd/cellctl cellname_test.go). The list is kept, empty, so the matrix
# count below stays derived from it.
NESTED_KINDS=""
# The count the matrix DECLARES, computed from the same lists the loops walk — never a literal,
# which would drift the moment an axis grows.
n_kinds=$(set -- $KINDS; echo $#); n_harn=$(set -- $HARNESSES; echo $#)
n_cock=$(set -- $COCKPITS; echo $#); n_verbs=$(set -- $VERBS; echo $#)
n_forges=$(set -- $FORGES; echo $#); n_nested=$(set -- $NESTED_KINDS; echo $#)
EXPECTED_CELLS=$(( n_kinds * n_harn * n_cock * n_verbs + n_kinds * n_forges + n_nested ))

echo "parity: A=$CELLCTL_A"
echo "parity: B=$CELLCTL_B"
echo "parity: matrix declares $EXPECTED_CELLS cells"
for kind in $KINDS; do
  for harness in $HARNESSES; do
    for cockpit in $COCKPITS; do
      base="$kind/$harness/$cockpit"
      cell_case "$base/check"  "$kind" "$harness" "$cockpit" check cell
      cell_case "$base/desk"   "$kind" "$harness" "$cockpit" desk cell the-desk
      cell_case "$base/up"     "$kind" "$harness" "$cockpit" up cell --no-attach
      cell_case "$base/down"   "$kind" "$harness" "$cockpit" down cell
      cell_case "$base/set"    "$kind" "$harness" "$cockpit" set cell DESK_MODEL_DEFAULT=haiku
      cell_case "$base/ls"     "$kind" "$harness" "$cockpit" ls
      cell_case "$base/smoke"  "$kind" "$harness" "$cockpit" smoke cell
      cell_case "$base/status" "$kind" "$harness" "$cockpit" status cell
    done
  done
done
for kind in $KINDS; do
  for forge in $FORGES; do
    # Only a k8s cell has a forge axis at `new`; the other kinds scaffold one shape, so their
    # gitlab leg is the SAME call and proves the flag is refused/ignored identically.
    new_case "$kind" "$forge"
  done
done
# One nested-name `new` per kind in NESTED_KINDS (empty: the port refuses a nested name, the
# frozen oracle does not — see NESTED_KINDS above).
for kind in $NESTED_KINDS; do
  new_case "$kind" github team/fresh
done

echo "parity: $cells cells, $divergent divergent"

# COVERAGE FIRST, verdict second. A harness that ran fewer cells than its matrix declares has
# lost coverage — a shell too old for a construct used here, a fixture that would not build, an
# axis quietly emptied — and reporting "0 divergent" on a short run is a green lamp wired to
# nothing. That is refused with its own exit code (2), distinct from a real divergence (1), so a
# caller can tell "the two implementations differ" from "this run did not actually look".
if [[ "$cells" -eq 0 ]]; then
  echo "parity: COVERAGE LOSS — 0 cells ran. Nothing was compared; this is NOT a pass." >&2
  echo "parity: (bash in use: ${BASH_VERSION:-unknown}) — check the errors above." >&2
  exit 2
fi
if [[ -z "$ONLY" && "$cells" -ne "$EXPECTED_CELLS" ]]; then
  echo "parity: COVERAGE LOSS — ran $cells cells, the matrix declares $EXPECTED_CELLS." >&2
  echo "parity: a full run must cover every declared cell; a short one is NOT a pass." >&2
  echo "parity: (bash in use: ${BASH_VERSION:-unknown})" >&2
  exit 2
fi
if [[ "$divergent" -gt 0 ]]; then
  echo "parity: divergent cells: ${divergent_names[*]}" >&2
  exit 1
fi
exit 0
