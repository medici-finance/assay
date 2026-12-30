#!/usr/bin/env bash
# review-desk-alias.test.sh — the review desk's retired name `pr-review-desk` is a permanent alias.
#
# What it proves (each an `assert` below), against whichever implementation $CELLCTL names:
#   desk     `DRY_RUN=1 cellctl desk <cell> pr-review-desk` boots review-desk: the plan names the
#            review-desk role and its `/assay:review-desk` prompt, never the retired name as the role
#   reuse    a worktree a cell already holds under worktrees/pr-review-desk is reused, and a model
#            pin recorded as DESK_MODEL_pr_review_desk still resolves for review-desk
#   ROLES    a cell.env ROLES list carrying both spellings boots one review window, not two
#   unknown  a role name that is neither spelling is still refused
#
# No network, no tmux, no real desk-tools: the same stub fixture as model-pin.test.sh.
# shellcheck disable=SC2016,SC2034
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# The binary under test. $CELLCTL lets the SAME suite run against either implementation
# (the bash oracle, the default, or the Go port) — desk-containers/10.
CELLCTL="${CELLCTL:-$HERE/../testdata/cellctl-shell-oracle.sh}"; [[ "$CELLCTL" == /* ]] || CELLCTL="$PWD/$CELLCTL"
# Fail closed before the EXIT trap: on bash 3.2 `cd ""` succeeds, so a failed mktemp
# must never leave T at the caller's directory for the trap to delete (#6161).
made="$(mktemp -d "${TMPDIR:-/tmp}/cellctl-review-alias.XXXXXX")" || exit 1
[ -n "$made" ] && [ -d "$made" ] || exit 1
T="$(cd "$made" && pwd -P)" || exit 1
[ -n "$T" ] || exit 1
trap 'rm -rf "$T"' EXIT
fails=0
assert(){ if eval "$2"; then echo "  ok    $1"; else echo "  FAIL  $1"; fails=$((fails+1)); fi; }

# This shell may have inherited a live cell's exported CELL_*/DESK_MODEL_*/DESK_ROOTS/DESK_LOOP/
# DESK_SESSION vars (a cellctl-booted session sets them for its own window) — unset them so the
# fixture below is the only source cellctl reads.
unset CELL CELL_DIR CELL_HOME CELL_CONFIG CELL_KIND CELL_FORGE CELL_REPO CELL_ROOTS CELLS_CONFIG \
  DESKD DESKD_ADDR DESKD_INDEX DESKD_APP_PEM DESKD_APP_ID_VAR ORGS ROLES FORGE_API_BASE \
  GITLAB_API_BASE GITLAB_GROUP GITLAB_TOKEN_STORE DESKD_GITLAB_TOKEN_FILE \
  DESK_MODEL_DEFAULT DESK_MODEL_the_desk DESK_MODEL_worker_desk DESK_ROOTS DESK_LOOP \
  DESK_SESSION 2>/dev/null || true

# ---------------------------------------------------------------- fixtures
export HOME="$T/home"; mkdir -p "$HOME/.config/gh"
printf '[user]\n\tname = Example Operator\n\temail = operator@example.invalid\n' > "$HOME/.gitconfig"
export GIT_CONFIG_NOSYSTEM=1
source "$HERE/quiet-git.sh"
quiet_git "$T" || exit 1
export ASSAY_CONFIG_HOME="$T/operator-config"; mkdir -p "$ASSAY_CONFIG_HOME"
printf 'ASSAY_BLESS_LOGIN=example-human:1\nASSAY_TRUSTED_LOGINS=example-human:1\n' > "$ASSAY_CONFIG_HOME/roster.env"
git init -q --bare -b main "$T/origin.git"
git clone -q "$T/origin.git" "$T/seed" 2>/dev/null
mkdir -p "$T/seed/docs/streams"; echo "# streams" > "$T/seed/docs/streams/README.md"
git -C "$T/seed" add -A && git -C "$T/seed" -c user.name=x -c user.email=x@example.invalid commit -q -m "seed"
git -C "$T/seed" push -q origin main
git clone -q "$T/origin.git" "$T/checkout"
REPO="$T/checkout"
ROOTS="example-org/example-repo=$REPO"
export DESK_TOOLS_BIN="$T/desk-tools"; mkdir -p "$DESK_TOOLS_BIN" "$T/bin"
for v in deskboot deskroster deskwt deskboard deskdispatch deskpr deskfile deskpost desktoken; do
  printf '#!/usr/bin/env bash\nexit 0\n' > "$DESK_TOOLS_BIN/$v"; chmod +x "$DESK_TOOLS_BIN/$v"
done
printf '#!/usr/bin/env bash\necho "$HOME" > "%s/deskroster.home"\nexit 0\n' "$T" > "$DESK_TOOLS_BIN/deskroster"
cat > "$T/bin/claude" <<'EOF'
#!/usr/bin/env bash
case "${1:-} ${2:-}" in
  "plugin enable") exit 0 ;;
  "plugin list") printf '[{"id":"assay@assay","version":"0.0.0","scope":"project","enabled":true}]\n'; exit 0 ;;
esac
echo "ARGS=$*" > "${CELLCTL_TEST_OUT:-/dev/null}"
EOF
chmod +x "$T/bin/claude"
# shellcheck source=SCRIPTDIR/private-path.sh
source "$HERE/private-path.sh"
private_path "$T/bin"
export CELLS_ROOT="$T/cells" CLAUDE_CONFIG_DIR="$T/claude-config"; mkdir -p "$CLAUDE_CONFIG_DIR"
# A minimal cells.yaml + App PEM for the k8s/github and k8s/gitlab paths.
printf 'cells: []\n' > "$T/cells.yaml"
# `cellctl new`'s github path only checks --deskd-app-pem is a non-empty path string (cmd_new
# never reads the file), so a placeholder with no PEM-shaped content is enough here.
printf 'placeholder, not a real key\n' > "$T/app.pem"


CELL="$CELLS_ROOT/house-cell"
"$CELLCTL" new house-cell --kind house --repo "$REPO" --roots "$ROOTS" >/dev/null
set_env(){ grep -v "^$1=" "$CELL/cell.env" > "$CELL/cell.env.tmp" || true; [[ -z "${2:-}" ]] || printf '%s=%s\n' "$1" "$2" >> "$CELL/cell.env.tmp"; mv "$CELL/cell.env.tmp" "$CELL/cell.env"; }

echo "[desk: retired name boots review-desk]"
out="$(DRY_RUN=1 "$CELLCTL" desk house-cell pr-review-desk 2>&1)" && rc=0 || rc=$?
assert "desk pr-review-desk exits 0" '[[ $rc -eq 0 ]]'
assert "the plan boots the review-desk role in its own worktree" 'grep -q " role=review-desk " <<<"$out" && grep -q "worktrees/review-desk " <<<"$out" && ! grep -q "pr-review-desk" <<<"$out"'

echo "[reuse: old worktree and old pin]"
mkdir -p "$CELL/worktrees/pr-review-desk"
set_env DESK_MODEL_review_desk ""
set_env DESK_MODEL_pr_review_desk haiku
out="$(DRY_RUN=1 "$CELLCTL" desk house-cell review-desk 2>&1)" && rc=0 || rc=$?
assert "an old DESK_MODEL_pr_review_desk pin still resolves" '[[ $rc -eq 0 ]] && grep -q "model=haiku" <<<"$out"'
assert "the old worktree directory is the one the plan uses" 'grep -q "worktrees/pr-review-desk" <<<"$out"'
set_env DESK_MODEL_review_desk sonnet
out="$(DRY_RUN=1 "$CELLCTL" desk house-cell review-desk 2>&1)" && rc=0 || rc=$?
assert "a pin under the new name wins over the old one" '[[ $rc -eq 0 ]] && grep -q "model=sonnet" <<<"$out"'
set_env DESK_MODEL_pr_review_desk ""
rm -rf "$CELL/worktrees/pr-review-desk"

echo "[ROLES: both spellings, one window]"
set_env ROLES '"the-desk review-desk pr-review-desk"'
out="$(DRY_RUN=1 "$CELLCTL" up house-cell 2>&1)" && rc=0 || rc=$?
assert "up plans exactly one review window" '[[ $rc -eq 0 ]] && [[ "$(grep -c "^\[dry-run\] review-desk: " <<<"$out")" -eq 1 ]] && ! grep -q "pr-review-desk" <<<"$out"'
set_env ROLES ""

echo "[unknown role]"
out="$(DRY_RUN=1 "$CELLCTL" desk house-cell reviewer-desk 2>&1)" && rc=0 || rc=$?
assert "a name that is neither spelling is refused" '[[ $rc -ne 0 ]] && grep -q "unknown role" <<<"$out"'

echo
if [[ "$fails" -eq 0 ]]; then echo "review-desk-alias.test.sh: OK"; else echo "review-desk-alias.test.sh: $fails FAILED"; exit 1; fi
