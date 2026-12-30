#!/usr/bin/env bash
# claim-sweep.sh — is this claim still written anywhere in the tree?
#
# One whitespace- and comment-normalised fixed-string sweep over every tracked
# file (and, optionally, a PR body), so a claim that was wrapped or reflowed
# over two lines is still found, and so a "the claim is gone" verdict can paste
# a command that anyone can run again. Run --help for the contract.
#
# Needs bash 3.2 or later, git, a POSIX awk, tr, cat, and sha256sum or shasum.
# Offline, and it writes no file: every git call runs with GIT_OPTIONAL_LOCKS=0,
# so it never takes the index lock of the tree it reads. One command it does not
# choose can run: git diff applies a clean filter that your own git configuration
# defines, if the tree's attributes select it. The tree cannot define one.
#
# Three states. Exit 0 = no normalised match, 1 = at least one hit, 2 = could
# not check. Results are held back until the whole sweep has finished, so an
# exit 2 never leaves lines behind that read as a result.
set -uo pipefail

usage() {
  cat <<'USAGE'
usage: claim-sweep.sh [flags] -e PATTERN [-e PATTERN]...
       claim-sweep.sh [flags] -- PATTERN...

Looks for each PATTERN, a fixed string, in every tracked file of a git tree.

  -e, --pattern PATTERN  a phrasing of the claim; repeatable. Every argument
                         after a bare -- is a pattern too.
  --tree DIR             the root of the work tree to sweep. Default: the top
                         level of the current directory. A subdirectory is
                         refused.
  --pr-body FILE         sweep FILE as well; its hits read pr-body:<line>. An
                         empty FILE is refused. The bare name is printed, so
                         choose a neutral one, such as body.md.
  --case-sensitive       match case. Default: ASCII letters match either case.
  --trust-repo DIR       an Assay source checkout: refuse to run unless this
                         script is byte-identical to its copy at
                         refs/remotes/origin/main there. This catches a stale
                         copy by accident, not a hostile one.
  -h, --help             print this text.

Text and patterns are normalised the same way: lines are joined with one space,
each run of whitespace becomes one space, and any of / # > * - ; at the start of
a word is dropped. A claim is therefore found wherever its lines break between
words, but --force and force, or /tmp and tmp, count as the same word: read the
hits. Bidirectional controls and invisible code points are deleted from the text.
A pattern that holds a control byte, one of those code points or malformed UTF-8
is refused.

Known misses: a non-breaking space; emphasis markers (* _ `) other than * at the
start of a word; a line break inside a word, as after a hyphen; and anything else
between two lines of the claim, such as a | or <!-- at the start of a line or the
quotes of a string split over lines. Pass such a spelling, or a part of the claim
that lies on one line, as a pattern of its own. Symlinks, submodules, untracked
files and binary files are not swept.

Exit: 0 no normalised match (never proof that the claim is gone), 1 at least one
hit, 2 could not check.
USAGE
}

die() { printf 'claim-sweep: could-not-check: %s\n' "$1" >&2; exit 2; }

LC_ALL=C; export LC_ALL                       # bytes, in the shell and in awk
GIT_OPTIONAL_LOCKS=0; export GIT_OPTIONAL_LOCKS
unset CDPATH
# --tree and --trust-repo name the repositories. An inherited override would
# make git answer for another one.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY \
  GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_NAMESPACE GIT_PREFIX

# ---------------------------------------------------------------- arguments --
patterns=(); npat=0
tree=""; have_tree=0; body=""; have_body=0; trust=""; have_trust=0; exact=0
addpat() { patterns[npat]=$1; npat=$((npat + 1)); }
while [ $# -gt 0 ]; do
  case $1 in
    -e | --pattern | --tree | --pr-body | --trust-repo)
      [ $# -ge 2 ] || die "$1 needs a value"
      case $1 in
        -e | --pattern) addpat "$2" ;;
        --tree) tree=$2; have_tree=1 ;;
        --pr-body) body=$2; have_body=1 ;;
        --trust-repo) trust=$2; have_trust=1 ;;
      esac
      shift 2 ;;
    --case-sensitive) exact=1; shift ;;
    -h | --help) usage; exit 0 ;;
    --) shift; while [ $# -gt 0 ]; do addpat "$1"; shift; done ;;
    *) die 'unknown argument; pass each pattern with -e, or after a bare --' ;;
  esac
done
[ "$npat" -gt 0 ] || die 'no pattern given'

# --------------------------------------------------------------- the program --
# Strings reach awk only as operands, each with a one-character prefix: -v would
# process backslash escapes, and an operand could be read as an assignment.
# shellcheck disable=SC2016
AWK_PROG='
function init(  i) {
  # Everything below is written in bytes. An awk that counts characters here
  # would mis-measure and mis-delete, so refuse it rather than sweep with it.
  if (length("\342\200\213") != 3) { print "awk is not byte-oriented in the C locale"; exit 3 }
  for (i = 1; i < 256; i++) ord[sprintf("%c", i)] = i
}
# hidden(cp): bidirectional controls and invisible code points, which are
# deleted from swept text. special(cp) adds the ones that only break lines.
function hidden(cp) {
  return cp == 173 || cp == 1564 || (cp >= 8203 && cp <= 8207) || (cp >= 8234 && cp <= 8238) || \
    (cp >= 8288 && cp <= 8292) || (cp >= 8294 && cp <= 8297) || cp == 65279 || (cp >= 917504 && cp <= 917631)
}
function special(cp) { return (cp >= 128 && cp <= 159) || cp == 8232 || cp == 8233 || hidden(cp) }
# esc(s): s on one line, safe to display. Sets UNSAFE when anything other than a
# backslash needed escaping.
function esc(s,  n, i, k, b, x, cp, need, lo, hi, out) {
  UNSAFE = 0
  if (s !~ /[^ -~]/ && !index(s, "\\")) return s
  n = length(s); out = ""
  for (i = 1; i <= n; i++) {
    b = ord[substr(s, i, 1)]
    if (b == 92) { out = out "\\\\"; continue }
    if (b >= 32 && b < 127) { out = out substr(s, i, 1); continue }
    if (b == 10) { out = out "\\n"; UNSAFE = 1; continue }
    if (b == 9) { out = out "\\t"; UNSAFE = 1; continue }
    need = 0; lo = 128; hi = 191; cp = 0
    if (b >= 194 && b <= 223) { need = 1; cp = b - 192 }
    else if (b >= 224 && b <= 239) { need = 2; cp = b - 224; if (b == 224) lo = 160; if (b == 237) hi = 159 }
    else if (b >= 240 && b <= 244) { need = 3; cp = b - 240; if (b == 240) lo = 144; if (b == 244) hi = 143 }
    for (k = 1; k <= need; k++) {
      x = (i + k <= n) ? ord[substr(s, i + k, 1)] : 0
      if (x < lo || x > hi) { need = 0; break }
      cp = cp * 64 + x - 128; lo = 128; hi = 191
    }
    if (!need) { out = out sprintf("\\x%02x", b); UNSAFE = 1; continue }
    if (special(cp)) { out = out sprintf(cp > 65535 ? "\\U%08x" : "\\u%04x", cp); UNSAFE = 1 }
    else out = out substr(s, i, need + 1)
    i += need
  }
  return out
}
# norm(s): one line, with hidden code points, whitespace runs and the markers at
# the start of each word removed. Word by word, never only at the start of the
# line: the text and the pattern break their lines in different places, so a rule
# that looked at the line start would treat the same word in two ways. Single
# characters, not // and --, so that a pattern cut off inside a marker still fits.
function norm(s) {
  if (s ~ /[\200-\377]/)
    gsub(/(\302\255|\330\234|\342\200[\213-\217\252-\256]|\342\201[\240-\244\246-\251]|\357\273\277|\363\240[\200\201][\200-\277])/, "", s)
  s = " " s
  gsub(/[ \t\r\v\f]+/, " ", s)
  gsub(/ [\/#>*;-][ \/#>*;-]*/, " ", s)
  return substr(s, 2)
}
# sweep(path, label): one file, as one long line held in a window just wide
# enough for the longest pattern. Offsets are counted from the start of the file.
function sweep(path, label,  r, raw, s, nr, buf, base, old, i, p, m, from, at, k, h, t, pos, keep) {
  buf = ""; base = 0; nr = 0; h = 1; t = 0
  for (i = 1; i <= np; i++) done[i] = 0
  while ((r = (getline raw < path)) > 0) {
    nr++
    s = norm(raw)
    if (s == "") continue
    if (!exact) s = tolower(s)
    if (buf != "" && substr(buf, length(buf), 1) != " ") buf = buf " "
    old = length(buf)
    t++; qpos[t] = base + old; qline[t] = nr
    buf = buf s
    for (i = 1; i <= np; i++) {
      p = key[i]; m = length(p)
      from = base + old - m + 1                # the first start that ends in s
      if (from < done[i]) from = done[i]
      if (from < base) from = base
      while ((at = index(substr(buf, from - base + 1), p)) > 0) {
        pos = from + at - 1
        for (k = t; k > h && qpos[k] > pos; k--) ;
        print "hit: " pat[i] " " label ":" qline[k]
        from = pos + m; done[i] = from
      }
    }
    keep = length(buf) - widest
    if (keep > 0) { buf = substr(buf, keep + 1); base += keep }
    while (h < t && qpos[h + 1] <= base) { delete qpos[h]; delete qline[h]; h++ }
  }
  if (r < 0) { print "cannot read " label; exit 3 }
  close(path)
}
BEGIN {
  init()
  if (ARGV[1] == "patterns") {
    # Refuse before normalising: normalising would hide what is refused.
    for (i = 2; i < ARGC; i++) {
      s = substr(ARGV[i], 2)
      esc(s)
      if (UNSAFE) { print "pattern " (i - 1) " holds a control byte, a display control, an invisible code point or malformed UTF-8"; exit 3 }
      s = norm(s)
      sub(/ $/, "", s)                         # the text may end before that space
      if (s == "") { print "pattern " (i - 1) " is empty once markers and whitespace are stripped"; exit 3 }
      print s
    }
    exit 0
  }
  if (ARGV[1] == "label") { print esc(substr(ARGV[2], 3)); exit 0 }
  if (ARGV[1] == "name") { esc(substr(ARGV[2], 2)); exit(UNSAFE ? 3 : 0) }
  # sweep EXACT LABEL COUNT PATTERN... FILE...
  exact = ARGV[2] + 0; fixed = substr(ARGV[3], 2); np = ARGV[4] + 0; widest = 0
  for (i = 1; i <= np; i++) {
    pat[i] = substr(ARGV[4 + i], 2)
    key[i] = exact ? pat[i] : tolower(pat[i])
    if (length(key[i]) > widest) widest = length(key[i])
  }
  for (f = 5 + np; f < ARGC; f++) sweep(ARGV[f], fixed != "" ? fixed : esc(substr(ARGV[f], 3)))
  exit 0
}'

# ------------------------------------------------------------------ helpers --
if command -v sha256sum >/dev/null 2>&1; then sha() { sha256sum; }
else sha() { shasum -a 256; }; fi
# hash256: stdin's sha256 in REPLY, or failure.
hash256() {
  local out
  out=$(sha 2>/dev/null) || return 1
  REPLY=${out%% *}
  [ "${#REPLY}" -eq 64 ]
}
# physdir DIR: DIR's physical path in REPLY. The trailing "x" keeps a newline at
# the end of the name, which $(...) would drop.
physdir() {
  local d=$1
  case $d in /*) ;; *) d=./$d ;; esac
  REPLY=$(cd -P -- "$d" 2>/dev/null && pwd -P && printf x) || return 1
  REPLY=${REPLY%?x}
  [ -n "$REPLY" ]
}
# quote STRING: STRING in POSIX single quotes, in REPLY.
quote() {
  local rest=$1 q="'\\''"
  REPLY="'"
  while :; do
    case $rest in
      *\'*) REPLY=$REPLY${rest%%\'*}$q; rest=${rest#*\'} ;;
      *) REPLY="$REPLY$rest'"; return ;;
    esac
  done
}

# ----------------------------------------------------------------- patterns --
args=(); i=0
while [ "$i" -lt "$npat" ]; do args[i]="=${patterns[i]}"; i=$((i + 1)); done
out=$(awk -- "$AWK_PROG" patterns "${args[@]}" 2>/dev/null) ||
  die "${out:-the pattern check did not run}"
args=(); i=0
while IFS= read -r line; do args[i]="=$line"; i=$((i + 1)); done <<<"$out"
[ "$i" -eq "$npat" ] || die 'the pattern check lost a pattern'

# ----------------------------------------------------------- this script's id --
self=$0
case $self in
  */*) ;;
  *) [ -f "$self" ] || self=$(command -v -- "$self") || die 'cannot find this script to hash it' ;;
esac
[ -r "$self" ] && hash256 <"$self" || die 'cannot compute helper-sha256'
self_sha=$REPLY

trust_line='trust: unchecked'
if [ "$have_trust" -eq 1 ]; then
  ref=refs/remotes/origin/main
  blob=$ref:plugins/assay/scripts/claim-sweep.sh
  physdir "$trust" || die '--trust-repo: cannot open the directory'
  git -C "$REPLY" cat-file -e "$blob" 2>/dev/null ||
    die "--trust-repo: $blob cannot be read there"
  # In a function so that pipefail reports a failed git as well as a failed hash.
  trusted_sha() { git -C "$1" cat-file blob "$blob" 2>/dev/null | { hash256 && printf '%s\n' "$REPLY"; }; }
  want=$(trusted_sha "$REPLY") || die "--trust-repo: cannot hash $blob"
  [ "$want" = "$self_sha" ] ||
    die "--trust-repo: this script differs from $blob"
  trust_line="trust: matches $ref"
fi

# --------------------------------------------------------------- the two inputs --
if [ "$have_body" -eq 1 ]; then
  { [ -f "$body" ] && [ -r "$body" ]; } || die 'the PR body file cannot be read'
  [ -s "$body" ] || die 'empty PR body: re-fetch it, or omit --pr-body for a PR with no body'
  body_name=${body##*/}
  case $body in */*) body_dir=${body%/*}/ ;; *) body_dir=. ;; esac
  physdir "$body_dir" || die 'the PR body directory cannot be opened'
  body_dir=$REPLY
  body_path=${body_dir%/}/$body_name
fi

if [ "$have_tree" -eq 0 ]; then
  tree=$(git rev-parse --show-toplevel 2>/dev/null) && [ -n "$tree" ] ||
    die 'the current directory is not in a git work tree; pass --tree'
fi
physdir "$tree" || die '--tree: cannot open the directory'
cd -P -- "$REPLY" || die '--tree: cannot open the directory'
[ "$(git rev-parse --is-inside-work-tree 2>/dev/null)" = true ] ||
  die '--tree is not a git work tree'
prefix=$(git rev-parse --show-prefix && printf x) || die '--tree: git rev-parse failed'
case $prefix in
  x | $'\nx') ;;
  *) die "--tree is a subdirectory; pass the work tree's top level: $(git rev-parse --show-toplevel)" ;;
esac
head=$(git rev-parse --verify --quiet 'HEAD^{commit}') && [ -n "$head" ] ||
  die '--tree has no HEAD commit'

if [ "$have_body" -eq 1 ]; then
  # In the tree by file identity: a second spelling of the path (a symlink, or
  # another case) must not turn an in-tree body into an outside one.
  shown=$body_name; d=$body_dir; inside=0
  while :; do
    if [ "$d" -ef . ]; then inside=1; break; fi
    [ -n "$d" ] && [ "$d" != / ] || break
    shown=${d##*/}/$shown; d=${d%/*}
  done
  [ "$inside" -eq 1 ] || shown=$body_name
  awk -- "$AWK_PROG" name "=$shown" >/dev/null 2>&1 ||
    die 'the --pr-body name holds a control byte, a display control, an invisible code point or malformed UTF-8'
fi

# ---------------------------------------------------------------- the sweep --
hits=""
run_awk() { # LABEL FILE...: append the hits of one awk run
  local label=$1 out
  shift
  out=$(awk -- "$AWK_PROG" sweep "$exact" "=$label" "$npat" "${args[@]}" "$@" 2>/dev/null) ||
    die "the sweep failed: ${out##*$'\n'}"
  [ -z "$out" ] || hits=$hits$out$'\n'
}
# count_nul FILE...: how many NUL bytes the files hold, in REPLY.
count_nul() {
  REPLY=$(cat -- "$@" 2>/dev/null | tr -dc '\000' | wc -c) ||
    die 'a tracked file cannot be read'
  REPLY=$((REPLY))
}
# is_binary FILE: a NUL in the first 8 KiB. read stops at a NUL or at 8192 bytes.
is_binary() {
  local head8k=""
  IFS= read -r -d '' -n 8192 head8k <"$1" && [ "${#head8k}" -lt 8192 ]
}

batch=(); nbatch=0; batch_len=0
scanned=0; binary=0; irregular=0; missing=0
# One cat per batch settles the common case, no NUL anywhere, without a process
# per file. Only a batch that holds one is looked at file by file.
flush() {
  local f text ntext
  [ "$nbatch" -gt 0 ] || return 0
  count_nul "${batch[@]}"
  if [ "$REPLY" -eq 0 ]; then
    run_awk "" "${batch[@]}"; scanned=$((scanned + nbatch))
  else
    text=(); ntext=0
    for f in "${batch[@]}"; do
      if is_binary "$f"; then binary=$((binary + 1))
      else text[ntext]=$f; ntext=$((ntext + 1)); fi
    done
    if [ "$ntext" -gt 0 ]; then
      count_nul "${text[@]}"
      if [ "$REPLY" -eq 0 ]; then run_awk "" "${text[@]}"
      else for f in "${text[@]}"; do sweep_nul "$f"; done; fi
      scanned=$((scanned + ntext))
    fi
  fi
  batch=(); nbatch=0; batch_len=0
}
# sweep_nul FILE [LABEL]: a text file with a NUL further in. Some awks end the
# line at a NUL, which would hide the rest of it, so the NULs are dropped first.
sweep_nul() {
  local label=${2:-} out
  if [ -z "$label" ]; then
    label=$(awk -- "$AWK_PROG" label "$1") || die 'cannot print a file name'
  fi
  out=$(tr -d '\000' <"$1" | awk -- "$AWK_PROG" sweep "$exact" "=$label" "$npat" "${args[@]}" - 2>/dev/null) ||
    die "the sweep failed: ${out##*$'\n'}"
  [ -z "$out" ] || hits=$hits$out$'\n'
}
# behind_link PATH: some parent directory of PATH is a symlink, so opening PATH
# could leave the tree. git lists files by directory, so one answer is kept.
# A parent that cannot be searched makes every file under it look deleted, so it
# ends the sweep here.
last_dir=""; last_link=1
behind_link() {
  local dir rest at=""
  case $1 in */*) dir=${1%/*} ;; *) return 1 ;; esac
  [ "$dir" = "$last_dir" ] && return "$last_link"
  last_dir=$dir; last_link=1; rest=$dir/
  while [ -n "$rest" ]; do
    at=$at${rest%%/*}; rest=${rest#*/}
    if [ -L "$at" ]; then last_link=0; break; fi
    [ ! -d "$at" ] || [ -x "$at" ] || die 'a directory that holds a tracked file cannot be searched'
    at=$at/
  done
  return "$last_link"
}

# Each record is a one-letter tag, a space and a path; S marks a path that a
# sparse checkout leaves out. The last record is git's exit status, and its
# leading slash keeps it apart from any tag.
listed=""; prev=""
while IFS= read -r -d '' f <&3; do
  case $f in /rc=*) listed=${f#/rc=}; continue ;; esac
  tag=${f%% *}; f=${f#* }
  [ "$f" != "$prev" ] || continue             # an unmerged path is listed per stage
  prev=$f
  if behind_link "$f"; then irregular=$((irregular + 1)); missing=1; continue; fi
  if [ -L "$f" ] || [ ! -f "$f" ]; then
    irregular=$((irregular + 1))
    if [ ! -e "$f" ] && [ ! -L "$f" ]; then
      [ "$tag" != S ] || die 'a sparse checkout leaves out a tracked file'
      missing=1
    fi
    continue
  fi
  [ -r "$f" ] || die 'a tracked file cannot be read'
  batch[nbatch]=./$f; nbatch=$((nbatch + 1)); batch_len=$((batch_len + ${#f} + 3))
  if [ "$nbatch" -ge 500 ] || [ "$batch_len" -ge 60000 ]; then flush; fi
done 3< <(git ls-files -z -t 2>/dev/null; printf '/rc=%s\0' "$?")
[ "$listed" = 0 ] || die 'git ls-files failed'
flush
[ "$scanned" -gt 0 ] || die 'zero files were scanned'
[ "$have_body" -eq 0 ] || sweep_nul "$body_path" pr-body

# ------------------------------------------------------------------- report --
state=clean
git diff --quiet --no-ext-diff --ignore-submodules=dirty HEAD -- 2>/dev/null
case $? in 0) ;; 1) state='uncommitted changes' ;; *) die 'git diff failed' ;; esac
[ "$missing" -eq 0 ] || state='uncommitted changes'

# shellcheck disable=SC2016
rerun='bash "${ASSAY_BUNDLE:?set to a bundle root whose scripts/claim-sweep.sh has the helper-sha256 above}/scripts/claim-sweep.sh" --tree .'
# shellcheck disable=SC2016
[ "$have_trust" -eq 0 ] ||
  rerun=$rerun' --trust-repo "${ASSAY_SOURCE:?set to an Assay checkout with refs/remotes/origin/main fetched}"'
[ "$exact" -eq 0 ] || rerun="$rerun --case-sensitive"
body_line=""
if [ "$have_body" -eq 1 ]; then
  quote "$shown"; rerun="$rerun --pr-body $REPLY"
  if [ "$inside" -eq 1 ]; then body_line="pr-body: swept $shown, a file inside the tree"$'\n'
  else body_line="pr-body: swept; before a rerun, re-fetch the PR body to $shown in the tree root"$'\n'; fi
fi
rerun="$rerun --"
for a in "${args[@]}"; do quote "${a#=}"; rerun="$rerun $REPLY"; done

printf '%s%s\n%s\n%s\n%s\n%s%s\n' "$hits" \
  "scanned: $scanned files, skipped: $binary binary, $irregular non-regular" \
  "$trust_line" "tree: $head ($state)" "helper-sha256: $self_sha" \
  "$body_line" "rerun: $rerun" || die 'cannot write the result'
[ -z "$hits" ] || exit 1
exit 0
