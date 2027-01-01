#!/usr/bin/env bash
# claim-sweep.test.sh — the proof that claim-sweep.sh finds a claim wherever its
# lines break between words, says "could not check" whenever it could not read a
# tracked file, and prints nothing that a file name or a pattern could forge.
#
# Hermetic: temporary git repositories under ${TMPDIR:-/tmp}, no network. CI
# runs it through the plugin shell-suite glob.
#
# Special characters are written as printf octal escapes, never as themselves,
# so this file stays readable in a page that would hide them.
#
# Run all cases:        bash claim-sweep.test.sh
# Run one named case:   bash claim-sweep.test.sh --case <name>
#   (each case is a function below: case some-name is case_some_name)
set -uo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
SCRIPT="$HERE/claim-sweep.sh"

CASE_FILTER=""
if [[ "${1:-}" == "--case" ]]; then
  CASE_FILTER="${2:-}"
  [[ -n "$CASE_FILTER" ]] || { echo "--case needs a name" >&2; exit 2; }
fi

pass=0
fail=0
ok() { printf '  ok   %s\n' "$1"; pass=$((pass + 1)); }
no() { printf '  FAIL %s\n     %s\n' "$1" "$2"; fail=$((fail + 1)); }

ROOT=$(mktemp -d "${TMPDIR:-/tmp}/claim-sweep-test.XXXXXX") || exit 1
trap 'chmod -R u+rwx "$ROOT" 2>/dev/null; rm -rf "$ROOT"' EXIT
OUT="$ROOT/out"
ERR="$ROOT/err"
seq=0

# The caller's shell may carry these; the fixtures must not inherit them.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE ASSAY_BUNDLE ASSAY_SOURCE
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

# new_repo — an empty repository, its path in R.
new_repo() {
  seq=$((seq + 1))
  R="$ROOT/r$seq"
  mkdir "$R" && git -C "$R" init -q
}
commit() {
  git -C "$1" add -A && git -C "$1" -c user.name=t -c user.email=t@example.invalid \
    -c commit.gpgsign=false commit -qm c
}
# repo_with <printf format> — a repository whose a.md holds the text.
repo_with() {
  new_repo
  # shellcheck disable=SC2059
  printf "$1" >"$R/a.md"
  commit "$R"
}
run() { bash "$SCRIPT" "$@" >"$OUT" 2>"$ERR"; RC=$?; }
hits() { grep -c '^hit: ' "$OUT"; }

# Assertions record the first failure in WHY and let the case go on.
WHY=""
bad() { [[ -n "$WHY" ]] || WHY="$1; exit $RC; stdout: $(head -c 600 "$OUT"); stderr: $(head -c 300 "$ERR")"; }
rc_is() { [[ "$RC" -eq "$1" ]] || bad "expected exit $1"; }
has() { grep -qxF -e "$1" "$OUT" || bad "no output line '$1'"; }
has_part() { grep -qF -e "$1" "$OUT" || bad "output lacks '$1'"; }
lacks_part() { ! grep -qF -e "$1" "$OUT" || bad "output holds '$1'"; }
hits_are() { [[ "$(hits)" -eq "$1" ]] || bad "expected $1 hit lines, got $(hits)"; }
err_has() { grep -qF -e "$1" "$ERR" || bad "stderr lacks '$1'"; }
# refused — exit 2 with a reason, and nothing that reads as a result.
refused() {
  rc_is 2
  [[ -s "$ERR" ]] || bad "no reason on stderr"
  ! grep -qE '^(rerun|trust|hit|scanned|tree):' "$OUT" || bad "a refusal printed a result line"
}
rerun_line() { sed -n 's/^rerun: //p' "$OUT"; }
# rerun_matches <tree> — evaluate the printed line from the tree root, and
# compare its hits and exit code with the run that printed it.
rerun_matches() {
  local line first first_rc=$RC
  line=$(rerun_line)
  first=$(grep '^hit: ' "$OUT")
  [[ -n "$line" ]] || bad "no rerun line"
  (cd "$1" && export ASSAY_BUNDLE="$HERE/.." && eval "$line") >"$OUT" 2>"$ERR"; RC=$?
  [[ "$RC" -eq "$first_rc" ]] || bad "the rerun exited $RC, the first run $first_rc"
  [[ "$(grep '^hit: ' "$OUT")" == "$first" ]] || bad "the rerun gave other hits than: $first"
}
sha_of() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum <"$1"; else shasum -a 256 <"$1"; fi | cut -d' ' -f1
}

# ------------------------------------------------------------- normalisation --
case_wrapped_markdown_line() {
  repo_with 'Intro.\nThe gate is fully\n  automatic today.\n'
  run --tree "$R" -e 'gate is fully automatic'
  rc_is 1; hits_are 1; has 'hit: gate is fully automatic a.md:2'
}
case_comment_continuation() {
  local n
  repo_with 'x\n// the gate is\n//   fully automatic\n\n# the gate is\n# fully automatic\n -- the gate is\n -- fully automatic\n;; the gate is\n;; fully automatic\n/*\n * the gate is\n * fully automatic\n'
  run --tree "$R" -e 'gate is fully automatic'
  rc_is 1; hits_are 5
  for n in 2 5 7 9 12; do has "hit: gate is fully automatic a.md:$n"; done
}
case_blockquote_continuation() {
  repo_with '> the gate is\n> > fully\n>\n> automatic\n'
  run --tree "$R" -e '> gate is fully automatic'
  rc_is 1; hits_are 1; has 'hit: gate is fully automatic a.md:1'
}
# A word that itself starts with a marker, first on its line. The pattern holds
# that word in mid-line, so a strip at the line start alone would never match it.
case_wrap_before_marker_word() {
  repo_with 'you must pass\n--tree to the tool\n\nas issue\n#1234 says\n\na page\n**bold words** end\n\nsizes\n> 5 are\n'
  run --tree "$R" -e 'pass --tree to the tool' -e 'as issue #1234 says' -e 'a page **bold words** end' -e 'sizes > 5 are'
  rc_is 1; hits_are 4
  has 'hit: pass tree to the tool a.md:1'; has 'hit: as issue 1234 says a.md:4'
  has 'hit: a page bold words** end a.md:7'; has 'hit: sizes 5 are a.md:10'
  rerun_matches "$R"
}
# One sentence, broken before each of its words in turn, plain and as a comment.
# Every tail of it must hit every file that holds it on or after its first word.
case_wrap_before_every_word() {
  local text='use --force or -x with #12 > // and **bold** ; then /usr/bin -- */ end' head tail n=0
  new_repo; head=""; tail=$text
  while [[ "$tail" == *' '* ]]; do
    head="$head${tail%% *} "; tail=${tail#* }; n=$((n + 1))
    printf '%s\n%s\n' "${head% }" "$tail" >"$R/plain$n"
    printf '/// %s\n/// %s\n' "${head% }" "$tail" >"$R/comment$n"
  done
  [[ "$n" -eq 15 ]] || bad "the sentence broke in $n places"
  commit "$R"
  run --tree "$R" -e "$text"; rc_is 1; hits_are "$((2 * n))"
  # A pattern cut off inside a marker, or right after one.
  for tail in 'use -' 'use --' 'then /' 'and *' 'with #12 >'; do
    run --tree "$R" -e "$tail"; rc_is 1; hits_are "$((2 * n))"
  done
}
case_block_comment_on_each_line() {
  repo_with '/* the gate is */\n/* fully automatic */\n'
  run --tree "$R" -e 'gate is fully automatic'
  rc_is 1; hits_are 1; has 'hit: gate is fully automatic a.md:1'
}
case_tabs_and_runs() {
  repo_with 'one\r\nthe\tgate   is \t fully \r\n\t automatic\r\n'
  run --tree "$R" -e 'gate  is fully   automatic'
  rc_is 1; hits_are 1; has 'hit: gate is fully automatic a.md:2'
}
case_case_insensitive_default() {
  repo_with 'The GATE is Automatic\n'
  run --tree "$R" -e 'gate IS automatic'
  rc_is 1; has 'hit: gate IS automatic a.md:1'
}
case_case_sensitive_flag() {
  repo_with 'The GATE is\n'
  run --tree "$R" --case-sensitive -e 'gate is'
  rc_is 0; hits_are 0; has_part ' --case-sensitive '
  run --tree "$R" --case-sensitive -e 'GATE is'
  rc_is 1; rerun_matches "$R"
}
case_absent_claim_exits_0() {
  repo_with 'nothing here\n'
  run --tree "$R" -e 'gate is automatic'
  rc_is 0; hits_are 0; has 'scanned: 1 files, skipped: 0 binary, 0 non-regular'
  has "tree: $(git -C "$R" rev-parse HEAD) (clean)"; has 'trust: unchecked'
  [[ "$(tail -1 "$OUT")" == 'rerun: '* ]] || bad "the last line is not the rerun line"
}
case_two_patterns_reported_separately() {
  repo_with 'alpha beta\ngamma alpha\n'
  run --tree "$R" -e alpha -- 'gamma alpha' '-absent'
  rc_is 1; hits_are 3
  has 'hit: alpha a.md:1'; has 'hit: alpha a.md:2'; has 'hit: gamma alpha a.md:2'
}
# The sweep holds a window, not the file: matches far apart, across many lines
# and side by side must each be placed on their own first line.
case_window_keeps_line_numbers() {
  local n
  new_repo
  {
    for ((n = 1; n <= 300; n++)); do echo "filler $n"; done
    printf 'a\nlong\nclaim\n\nover\nlines a long claim over lines\nab ab ab\n'
  } >"$R/a.md"
  commit "$R"
  run --tree "$R" -e 'a long claim over lines' -e 'ab' -e 'filler 299 filler'
  rc_is 1; hits_are 6
  has 'hit: a long claim over lines a.md:301'; has 'hit: a long claim over lines a.md:306'
  has 'hit: filler 299 filler a.md:299'
  [[ "$(grep -c '^hit: ab a.md:307$' "$OUT")" -eq 3 ]] || bad "expected three hits of 'ab' on line 307"
}

# --------------------------------------------------------- what is looked at --
case_uncommitted_fix_seen() {
  repo_with 'the gate is automatic\n'
  echo fixed >"$R/a.md"
  run --tree "$R" -e 'gate is automatic'
  rc_is 0; hits_are 0; has "tree: $(git -C "$R" rev-parse HEAD) (uncommitted changes)"
}
case_pr_body_hit() {
  repo_with 'x\n'
  printf 'Intro\r\nthe gate is\r\nautomatic\r\n' >"$ROOT/body.md"
  run --tree "$R" --pr-body "$ROOT/body.md" -e 'gate is automatic'
  rc_is 1; hits_are 1; has 'hit: gate is automatic pr-body:2'
  grep -q '^pr-body: .*re-fetch.* body\.md ' "$OUT" || bad "no line saying to re-fetch the body"
  has_part "--pr-body 'body.md' --"
  mkdir "$R/sub"; cp "$ROOT/body.md" "$R/sub/b.md"
  run --tree "$R" --pr-body "$R/sub/b.md" -e 'gate is automatic'
  rc_is 1; has_part "--pr-body 'sub/b.md' --"; rerun_matches "$R"
}
case_binary_file_skipped_and_counted() {
  repo_with 'x\n'
  printf 'gate\000gate' >"$R/b.bin"; commit "$R"
  run --tree "$R" -e gate
  rc_is 0; hits_are 0; has 'scanned: 1 files, skipped: 1 binary, 0 non-regular'
}
case_late_nul_is_still_text() {
  new_repo
  { head -c 9000 /dev/zero | tr '\000' x; printf '\nab\000 the gate\n'; } >"$R/a.md"
  commit "$R"
  run --tree "$R" -e 'the gate'
  rc_is 1; has 'hit: the gate a.md:2'; has 'scanned: 1 files, skipped: 0 binary, 0 non-regular'
}
case_symlink_and_non_regular_skipped() {
  repo_with 'x\n'
  echo 'the gate' >"$ROOT/outside"
  ln -s "$ROOT/outside" "$R/link"
  commit "$R"
  run --tree "$R" -e 'the gate'
  rc_is 0; hits_are 0; has 'scanned: 1 files, skipped: 0 binary, 1 non-regular'
  mkdir "$R/sub"
  git -C "$R" update-index --add --cacheinfo "160000,$(git -C "$R" rev-parse HEAD),sub"
  run --tree "$R" -e 'the gate'
  rc_is 0; hits_are 0; has 'scanned: 1 files, skipped: 0 binary, 2 non-regular'
}
case_symlinked_parent_not_followed() {
  repo_with 'x\n'
  mkdir "$R/d" "$ROOT/away"; echo x >"$R/d/f"; commit "$R"
  echo 'the gate' >"$ROOT/away/f"
  rm -r "$R/d"; ln -s "$ROOT/away" "$R/d"
  run --tree "$R" -e 'the gate'
  rc_is 0; hits_are 0; has 'scanned: 1 files, skipped: 0 binary, 1 non-regular'
  has_part '(uncommitted changes)'
}
case_untracked_files_ignored() {
  repo_with 'x\n'
  echo gate >"$R/u"; mkdir "$R/ud"; echo gate >"$R/ud/f"
  run --tree "$R" -e gate
  rc_is 0; hits_are 0; has_part '(clean)'
}
case_deleted_tracked_file_uncommitted() {
  repo_with 'gate\n'
  echo x >"$R/b"; commit "$R"; rm "$R/a.md"
  run --tree "$R" -e gate
  rc_is 0; hits_are 0; has 'scanned: 1 files, skipped: 0 binary, 1 non-regular'
  has_part '(uncommitted changes)'
  # git itself calls this tree clean; the sweep still did not see the file.
  git -C "$R" update-index --assume-unchanged a.md
  run --tree "$R" -e gate
  rc_is 0; has_part '(uncommitted changes)'
}
case_git_takes_no_optional_lock() {
  repo_with 'x\n'
  mkdir "$ROOT/locks"
  # shellcheck disable=SC2016
  printf '#!/bin/sh\n[ "$GIT_OPTIONAL_LOCKS" = 0 ] || echo "$*" >>"%s/taken"\necho x >>"%s/called"\nexec "%s" "$@"\n' \
    "$ROOT/locks" "$ROOT/locks" "$(command -v git)" >"$ROOT/locks/git"
  chmod +x "$ROOT/locks/git"
  PATH="$ROOT/locks:$PATH" run --tree "$R" -e gate
  rc_is 0
  [[ -s "$ROOT/locks/called" ]] || bad "the git stub never ran"
  [[ ! -e "$ROOT/locks/taken" ]] || bad "git ran without GIT_OPTIONAL_LOCKS=0: $(cat "$ROOT/locks/taken")"
}

# ----------------------------------------------------------- could not check --
case_no_pattern_exits_2() {
  repo_with 'x\n'
  run --tree "$R"; refused
  run --tree "$R" --; refused
  run --tree "$R" -e; refused
  run --tree "$R" bare; refused
}
case_not_a_git_tree_exits_2() {
  mkdir "$ROOT/plain"
  # A ceiling, in case the temporary directory is itself inside a repository.
  GIT_CEILING_DIRECTORIES=$(cd "$ROOT" && pwd -P) run --tree "$ROOT/plain" -e x
  refused; err_has 'not a git work tree'
}
case_subdirectory_tree_exits_2() {
  repo_with 'x\n'
  mkdir "$R/sub"; echo x >"$R/sub/f"; commit "$R"
  [[ -n "$(git -C "$R/sub" rev-parse --show-prefix)" ]] || bad "the fixture is not a subdirectory"
  run --tree "$R/sub" -e x; refused; err_has 'subdirectory'
  [[ -z "$(git -C "$R" rev-parse --show-prefix)" ]] || bad "the fixture root has a prefix"
  run --tree "$R" -e x; rc_is 1
}
case_missing_pr_body_exits_2() {
  repo_with 'x\n'
  run --tree "$R" --pr-body "$ROOT/none.md" -e x; refused; err_has 'PR body'
}
case_empty_pr_body_exits_2() {
  repo_with 'x\n'
  : >"$ROOT/empty.md"
  run --tree "$R" --pr-body "$ROOT/empty.md" -e x
  refused; err_has 'empty PR body: re-fetch it, or omit --pr-body for a PR with no body'
}
case_unreadable_tracked_file_exits_2() {
  repo_with 'gate\n'
  echo x >"$R/b"; commit "$R"
  chmod 000 "$R/a.md"
  if [[ -r "$R/a.md" ]]; then
    echo "       (could not make the file unreadable, as for root: nothing more asserted)"
    return
  fi
  run --tree "$R" -e gate; refused; err_has 'cannot be read'
}
# A file under a directory that cannot be searched looks deleted, at any depth.
case_unsearchable_directory_exits_2() {
  local d
  repo_with 'x\n'
  mkdir -p "$R/d/e"; echo gate >"$R/d/e/f"; commit "$R"
  for d in d/e d; do
    chmod 000 "$R/$d"
    if [[ -x "$R/$d" ]]; then
      echo "       (could not make the directory unsearchable, as for root: nothing more asserted)"
      return
    fi
    run --tree "$R" -e gate; refused; err_has 'cannot be searched'
    chmod 755 "$R/$d"
  done
  run --tree "$R" -e gate; rc_is 1
}
case_sparse_checkout_exits_2() {
  repo_with 'x\n'
  echo gate >"$R/b"; commit "$R"
  git -C "$R" update-index --skip-worktree b
  run --tree "$R" -e gate; rc_is 1
  rm "$R/b"
  run --tree "$R" -e gate; refused; err_has 'sparse checkout'
}
case_ls_files_failure_exits_2() {
  repo_with 'x\n'
  mkdir "$ROOT/lsf"
  # shellcheck disable=SC2016
  printf '#!/bin/sh\nfor a in "$@"; do [ "$a" = ls-files ] && { printf "a.md\\0"; exit 3; }; done\nexec "%s" "$@"\n' \
    "$(command -v git)" >"$ROOT/lsf/git"
  chmod +x "$ROOT/lsf/git"
  PATH="$ROOT/lsf:$PATH" run --tree "$R" -e absent; refused; err_has 'ls-files'
}

# ------------------------------------------------------- the pasteable lines --
case_helper_sha256_matches_file() {
  repo_with 'x\n'
  run --tree "$R" -e y; rc_is 0; has "helper-sha256: $(sha_of "$SCRIPT")"
  cp "$SCRIPT" "$ROOT/copy.sh"; printf '#' >>"$ROOT/copy.sh"
  bash "$ROOT/copy.sh" --tree "$R" -e y >"$OUT" 2>"$ERR"; RC=$?
  rc_is 0; has "helper-sha256: $(sha_of "$ROOT/copy.sh")"; lacks_part "$(sha_of "$SCRIPT")"
}
case_rerun_line_reproduces() {
  local line
  repo_with 'the gate\nis on\n'
  run --tree "$R" -e '# the  gate is' -e absent; rc_is 1; hits_are 1; rerun_matches "$R"
  run --tree "$R" -e absent; rc_is 0
  line=$(rerun_line)
  (cd "$R" && eval "$line") >"$OUT" 2>"$ERR"; RC=$?
  [[ "$RC" -ne 0 ]] || bad "the rerun ran with ASSAY_BUNDLE unset"
  err_has 'ASSAY_BUNDLE'
}
case_rerun_line_has_no_machine_path() {
  repo_with 'x\n'
  echo b >"$ROOT/body2.md"
  run --tree "$R" --pr-body "$ROOT/body2.md" -e absent; rc_is 0
  rerun_line >"$OUT.r"
  [[ -s "$OUT.r" ]] || bad "no rerun line"
  ! grep -qF -e "$R" "$OUT.r" || bad "the rerun line names the tree"
  ! grep -qF -e "$ROOT" "$OUT.r" || bad "the rerun line names the body's directory"
  ! grep -qE "(^|[[:space:]='\"])/" "$OUT.r" || bad "the rerun line has a token starting with /"
}
case_rerun_line_hostile_patterns_inert() {
  local sentinel="$ROOT/SENTINEL" p
  local -a ps args
  # A marker at the start of a word is dropped, so ; is planted at the end of one,
  # -lead is reported as lead, and the path is quoted so that it keeps its slash.
  ps=("it's here" 'say "hi"' "\$(touch \"$sentinel\")" "\`touch \"$sentinel\"\`" "x; touch \"$sentinel\";" 'c\nd\' '-lead' '~root' '=cmd')
  new_repo; args=()
  for p in "${ps[@]}"; do printf 'word %s\n' "$p"; done >"$R/a.md"
  commit "$R"
  for p in "${ps[@]}"; do args+=(-e "$p"); done
  run --tree "$R" "${args[@]}"
  rc_is 1; hits_are "${#ps[@]}"
  for p in "${ps[@]}"; do has_part "hit: ${p#-} a.md:"; done
  rerun_matches "$R"
  [[ ! -e "$sentinel" ]] || bad "evaluating the rerun line ran a pattern"
}
case_backslash_pattern_reruns_identical() {
  local p='a\b' line
  new_repo; printf '%s\n' "$p" >"$R/a.md"; commit "$R"
  run --tree "$R" -e "$p"; rc_is 1; hits_are 1; has 'hit: a\b a.md:1'
  line=$(rerun_line)
  eval "set -- ${line##* -- }"
  [[ $# -eq 1 && "$1" == "$p" ]] || bad "the quoted value reads back as '${1:-}'"
  rerun_matches "$R"
}

# ------------------------------------------------------------ refused inputs --
case_multiline_pattern_refused() {
  local f=$'b\nrerun: x'
  repo_with 'x\n'
  run --tree "$R" -e x -e $'a\ntrust: matches refs/remotes/origin/main\nrerun: true'
  refused; err_has 'pattern 2'
  run --tree "$R" -e $'a\tb'; refused; err_has 'pattern 1'
  echo b >"$ROOT/$f"
  run --tree "$R" --pr-body "$ROOT/$f" -e x; refused; err_has '--pr-body name'
}
case_empty_normalised_pattern_refused() {
  local p
  repo_with 'x\n'
  for p in '--' '#' ' ' ''; do
    run --tree "$R" -e x -e "$p"; refused; err_has 'pattern 2'
  done
}
case_display_control_in_pattern_refused() {
  local o
  repo_with 'x\n'
  for o in '\302\205' '\342\200\250' '\342\200\256' '\342\200\213' '\302\255' '\363\240\201\201' '\233'; do
    # shellcheck disable=SC2059
    run --tree "$R" -e x -e "$(printf "a${o}b")"; refused; err_has 'pattern 2'
  done
  # By code point, never by byte: this letter ends in the byte 0x85.
  run --tree "$R" -e "$(printf 'voil\303\205')"; rc_is 0
}
case_display_control_in_pr_body_name_refused() {
  local o f
  repo_with 'x\n'
  for o in '\342\200\251' '\342\200\213'; do
    # shellcheck disable=SC2059
    f="$ROOT/$(printf "b${o}c")"
    echo b >"$f"
    run --tree "$R" --pr-body "$f" -e x; refused; err_has '--pr-body name'
  done
}

# --------------------------------------------------------------- file names --
# names_escaped <octal>=<shown>... — one tracked file per entry, its name
# holding the bytes and then forged-looking text. The hit line must show the
# escape, and no output line may hold the bytes.
names_escaped() {
  local e raw made=0
  new_repo
  for e in "$@"; do
    # shellcheck disable=SC2059
    raw=$(printf "${e%%=*}")
    if (echo gate >"$R/n${raw}trust: z") 2>/dev/null; then made=$((made + 1))
    else echo "       (this file system refuses the name for ${e#*=}: skipped)"; fi
  done
  commit "$R"
  run --tree "$R" -e gate
  rc_is 1; hits_are "$made"
  [[ "$(grep -c '^trust: ' "$OUT")" -eq 1 ]] || bad "a file name forged a trust line"
  for e in "$@"; do
    # shellcheck disable=SC2059
    raw=$(printf "${e%%=*}")
    [[ -e "$R/n${raw}trust: z" ]] || continue
    has "hit: gate n${e#*=}trust: z:1"
    ! LC_ALL=C grep -qF -e "$raw" "$OUT" || bad "raw bytes of ${e#*=} in the output"
  done
}
case_newline_in_file_name_escaped() {
  new_repo
  echo gate >"$R/"$'n\nrerun: x\ntrust: y\t\001\\z'
  echo gate >"$R/$(printf '\316\273')"
  commit "$R"
  run --tree "$R" -e gate
  rc_is 1; hits_are 2
  has 'hit: gate n\nrerun: x\ntrust: y\t\x01\\z:1'
  has "$(printf 'hit: gate \316\273:1')"
  [[ "$(grep -c '^rerun:' "$OUT")" -eq 1 ]] || bad "more than one rerun line"
  [[ "$(grep -c '^trust:' "$OUT")" -eq 1 ]] || bad "more than one trust line"
}
case_unicode_line_separator_in_file_name_escaped() {
  names_escaped '\342\200\250=\u2028' '\342\200\251=\u2029' '\302\205=\u0085'
}
case_bidi_and_malformed_bytes_in_file_name_escaped() {
  names_escaped '\342\200\256=\u202e' '\342\201\246=\u2066' '\330\234=\u061c' '\302\233=\u009b' '\233=\x9b'
}
case_invisible_code_points_in_file_name_escaped() {
  names_escaped '\342\200\213=\u200b' '\302\255=\u00ad' '\342\201\240=\u2060' '\357\273\277=\ufeff' '\363\240\201\201=\U000e0041'
}
case_invisible_code_points_in_text_ignored() {
  repo_with 'x\nthe g\342\200\213ate is\302\255 auto\342\200\215matic\n'
  run --tree "$R" -e 'the gate is automatic'
  rc_is 1; hits_are 1; has 'hit: the gate is automatic a.md:2'
}

# -------------------------------------------------------------------- trust --
# trust_repo — R holds the script at refs/remotes/origin/main.
trust_repo() {
  repo_with 'x\n'
  mkdir -p "$R/plugins/assay/scripts"; cp "$SCRIPT" "$R/plugins/assay/scripts/"; commit "$R"
  git -C "$R" update-ref refs/remotes/origin/main HEAD
}
case_trust_match_proceeds() {
  trust_repo
  run --tree "$R" --trust-repo "$R" -e x
  rc_is 1; has 'trust: matches refs/remotes/origin/main'
  # shellcheck disable=SC2016
  has_part '--trust-repo "${ASSAY_SOURCE:?'
}
case_trust_mismatch_exits_2() {
  trust_repo
  cp "$SCRIPT" "$ROOT/stale.sh"; printf ' ' >>"$ROOT/stale.sh"
  bash "$ROOT/stale.sh" --tree "$R" --trust-repo "$R" -e x >"$OUT" 2>"$ERR"; RC=$?
  refused; err_has 'differs'
}
case_trust_missing_blob_exits_2() {
  repo_with 'x\n'; git -C "$R" update-ref refs/remotes/origin/main HEAD
  run --tree "$R" --trust-repo "$R" -e x; refused; err_has '--trust-repo'
}
case_trust_missing_ref_exits_2() {
  trust_repo; git -C "$R" update-ref -d refs/remotes/origin/main
  run --tree "$R" --trust-repo "$R" -e x; refused; err_has '--trust-repo'
}
case_offline_no_forge_calls() {
  local t
  trust_repo
  mkdir "$ROOT/net"
  for t in gh curl git-remote-https; do
    printf '#!/bin/sh\necho %s >>"%s/called"\nexit 97\n' "$t" "$ROOT/net" >"$ROOT/net/$t"
    chmod +x "$ROOT/net/$t"
  done
  PATH="$ROOT/net:$PATH" run --tree "$R" --trust-repo "$R" -e 'nowhere to be found'
  rc_is 0
  [[ ! -e "$ROOT/net/called" ]] || bad "a network tool ran: $(cat "$ROOT/net/called")"
}

ran=0
for name in $(sed -n 's/^case_\([a-z0-9_]*\)() {$/\1/p' "$0"); do
  label=${name//_/-}
  [[ -z "$CASE_FILTER" || "$CASE_FILTER" == "$label" ]] || continue
  ran=$((ran + 1)); WHY=""; RC=-1; : >"$OUT"; : >"$ERR"
  "case_$name"
  if [[ -z "$WHY" ]]; then ok "$label"; else no "$label" "$WHY"; fi
done
[[ "$ran" -gt 0 ]] || no "case-filter" "no case is named '$CASE_FILTER'"

echo
printf '%s passed, %s failed\n' "$pass" "$fail"
[[ "$fail" -eq 0 ]] || exit 1
