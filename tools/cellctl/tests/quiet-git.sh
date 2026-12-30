# shellcheck shell=bash
# quiet-git.sh — sourced by the scripts in this directory that create git repositories, never run
# on its own. Without the two settings below, `git commit` (and fetch, merge, and receive-pack on a
# local push) forks a detached `git maintenance run --auto` that keeps writing inside .git while the
# script copies or removes the tree (#9740, #1608).
#
# quiet_git <scratch dir> writes a git template under <scratch dir> and exports GIT_TEMPLATE_DIR,
# so every repository `git init` or `git clone` creates from then on, bare remotes included, gets
# maintenance.auto=false and gc.auto=0 in its OWN config. No global or system config is written.
# The Go fixtures do the same through gitquiet.TemplateDir.
quiet_git(){
  [[ -n "${1:-}" && -d "$1" ]] || { echo "quiet_git: not a directory: ${1:-}" >&2; return 1; }
  local tmpl="$1/quiet-git-template"
  # hooks/ and info/exclude are what a default template provides, without the sample hooks.
  mkdir -p "$tmpl/hooks" "$tmpl/info" || return 1
  : > "$tmpl/info/exclude" || return 1
  printf '[maintenance]\n\tauto = false\n[gc]\n\tauto = 0\n' > "$tmpl/config" || return 1
  export GIT_TEMPLATE_DIR="$tmpl"
}
