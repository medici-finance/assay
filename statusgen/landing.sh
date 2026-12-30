# landing.sh — sourced by the jobs that put records on main without a pull request. HEAD is the
# commit that is to land; `statusgen --lint --landing` judges it. A brief that a problem stops is
# taken out of the commit and named in the job summary, and the rest lands. Any other answer than
# "yes" or "without these briefs" lands nothing and ends the job red, also when statusgen held every
# brief and there is no commit: a board that stands still must be seen.
#
# What the lint says of a brief comes as JSON, and only ids are taken from it: a commit message or an
# order to this script never holds words that somebody wrote into a brief.

landing_statusgen() { env -u BOARD_PUSH_TOKEN "${RUNNER_TEMP}/bin/statusgen" "$@"; }

# landing_named TITLE: puts the ids on stdin, one a line, into the summary under TITLE.
landing_named() {
  landing_lines="$(cat)"
  [ -n "$landing_lines" ] || return 0
  {
    echo "### $1"
    printf '%s\n' "$landing_lines" | sed 's/^/- /'
    echo
    echo "The log of this job says why."
  } >> "${GITHUB_STEP_SUMMARY:-/dev/null}"
}

landing_refuse() {
  echo "::error::nothing lands: $1"
  echo "**Nothing landed.** $1. The log of this job says more." >> "${GITHUB_STEP_SUMMARY:-/dev/null}"
  return 1
}

# landing_judge BASE: afterwards HEAD is the commit that may land. It is BASE when nothing is left.
# landing_left holds the ids of the briefs that were taken out.
landing_judge() {
  landing_out="${RUNNER_TEMP}/landing-out.json"
  landing_msg="${RUNNER_TEMP}/landing-msg.txt"
  landing_left=
  git log -1 --format=%B > "${landing_msg}.first" || return 1
  while :; do
    landing_rc=0
    landing_statusgen --root . --lint --base "$1" --landing --json --forge --ci-workflow-token > "$landing_out" || landing_rc=$?
    if [ "$landing_rc" -eq 0 ]; then
      echo "the lint takes what is to land"
      return 0
    fi
    if [ "$landing_rc" -ne 1 ]; then
      landing_refuse "The lint could not judge it (exit ${landing_rc})"
      return 1
    fi
    landing_ids="$(jq -r '.[0].landing.leaveOut[]' "$landing_out")" || landing_ids=
    if [ -z "$landing_ids" ] || printf '%s\n' "$landing_ids" | grep -qvE '^[A-Za-z0-9_-]+/[0-9]+[a-z]?$'; then
      landing_why="$(jq -r '.[0].landing.refused // empty' "$landing_out")" || landing_why=
      landing_refuse "${landing_why:-The lint does not say which briefs to leave out}"
      return 1
    fi
    for landing_id in $landing_ids; do
      case " $landing_left " in *" $landing_id "*)
        landing_refuse "${landing_id} was left out and is still in the commit"
        return 1 ;;
      esac
      landing_stream="docs/streams/${landing_id%%/*}"
      # Only what this commit adds: a record that main holds stays.
      landing_files="$(git diff --name-only --no-renames --diff-filter=A "$1" HEAD -- "${landing_stream}/records/${landing_id#*/}/")" || return 1
      if [ -n "$landing_files" ]; then
        printf '%s\n' "$landing_files" | git rm -q --pathspec-from-file=- || return 1
      fi
      # The table goes back to what main says; below it is rendered from the records that are left.
      git checkout -q "$1" -- "${landing_stream}/README.md" || return 1
      echo "::warning::${landing_id} is left out of this landing: a problem stops it, see above"
      landing_left="${landing_left}${landing_left:+ }${landing_id}"
    done
    printf '%s\n' "$landing_ids" | landing_named "Warning, left out: a problem stops these briefs"
    git reset -q --soft "$1" || return 1
    landing_statusgen regen --readmes --root . || return 1
    git add -u -- docs/streams || return 1
    if git diff --cached --quiet "$1"; then
      return 0
    fi
    { cat "${landing_msg}.first" && echo && echo "left out: ${landing_left}"; } > "$landing_msg" || return 1
    git commit -q -F "$landing_msg" || return 1
  done
}
