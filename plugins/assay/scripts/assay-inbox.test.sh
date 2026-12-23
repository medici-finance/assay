#!/usr/bin/env bash
# assay-inbox.test.sh — regression suite for assay-inbox.sh.
#
# Every case here pins a finding from a code review of the script. Each one was
# REPRODUCED against the pre-fix script first and FAILS without its fix:
#
#   F1  a failed gh query printed an empty inbox and exited 0 — byte-identical to a
#       genuinely empty inbox (`2>/dev/null || echo "[]"` swallowed a live 401)
#   F2  `gh issue list` had no --limit, so the default 30 silently kept the NEWEST 30
#       and discarded the older items this tool's ordering exists to surface
#   F3  `mapfile` is bash 4+; stock /bin/bash on macOS is 3.2 and died with exit 127
#   F4  `--json url` was fetched and never emitted
#   F5  C0 control bytes in issue titles/labels reached the operator's terminal raw — an
#       ESC (0x1b) sequence in an issue title is attacker-supplied input for any repo
#       where a stranger can file issues, and `@tsv` escapes only tab/LF/CR/backslash.
#       The F5 cases (control stripping, title truncation, and repo-token validation —
#       the delta review's findings A and B) are red against the pre-fix script.
#
# No network and no token: `gh` is stubbed on PATH per case, so the suite is hermetic
# and runs in CI. Run:  bash plugins/assay/scripts/assay-inbox.test.sh
set -uo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
SCRIPT="$HERE/assay-inbox.sh"

pass=0
fail=0

ok() {
  printf '  ok   %s\n' "$1"
  pass=$((pass + 1))
}

no() {
  printf '  FAIL %s\n     %s\n' "$1" "$2"
  fail=$((fail + 1))
}

# check <condition-result> <name> <failure-detail>
check() {
  if [[ "$1" -eq 0 ]]; then ok "$2"; else no "$2" "$3"; fi
}

# make_gh <dir> <exit_code> <stdout_payload> <stderr_payload>
# Writes a stub `gh` into <dir> that records its argv to <dir>/argv.log.
make_gh() {
  local dir="$1" code="$2" out="$3" err="$4"
  mkdir -p "$dir"
  {
    printf '#!/usr/bin/env bash\n'
    printf 'printf "%%s\\\\n" "$*" >> %s\n' "$(printf '%q' "$dir/argv.log")"
    if [[ -n "$err" ]]; then
      printf 'printf "%%s\\\\n" %s >&2\n' "$(printf '%q' "$err")"
    fi
    if [[ -n "$out" ]]; then
      printf 'printf "%%s" %s\n' "$(printf '%q' "$out")"
    fi
    printf 'exit %s\n' "$code"
  } > "$dir/gh"
  chmod +x "$dir/gh"
}

# issue_json <n> — an n-element issue array, all carrying needs-decision.
issue_json() {
  jq -nc --argjson n "$1" '[range($n) | {
    number: (100 + .),
    title: ("issue " + (. | tostring)),
    labels: [{name: "needs-decision"}],
    createdAt: "2026-01-01T00:00:00Z",
    url: ("https://github.com/o/r/issues/" + (100 + . | tostring))
  }]'
}

# run_case <workdir> <args...> — sets RC / OUT / ERR.
run_case() {
  local wd="$1"; shift
  OUT=$(PATH="$wd:$PATH" bash "$SCRIPT" "$@" 2>"$wd/stderr")
  RC=$?
  ERR=$(cat "$wd/stderr")
}

# contains <haystack> <needle>  -> 0 if present
contains() {
  case "$1" in (*"$2"*) return 0 ;; esac
  return 1
}

# row_has <text> <row-needle> <class>  -> 0 if a line carrying <row-needle> carries <class>.
# The row is read into a variable first: under `pipefail`, a `grep -q` reader that exits at its
# first match can leave the stage before it dying of SIGPIPE, and the pipeline then reports
# failure for a line that DID match (the screen-relay-only flake). No early-exit reader here
# is ever a pipe stage; a producer is read to the end or fed to the reader as a here-string.
row_has() {
  local row
  row=$(grep -F -- "$2" <<<"$1")
  contains "$row" "$3"
}

TMPROOT=$(mktemp -d)
trap 'rm -rf "$TMPROOT"' EXIT

# Hermetic roster. The screen reads the ratifying identity and the trusted authors from the
# environment, else from ${ASSAY_CONFIG_HOME:-$HOME/.config/assay}/roster.env. Clear the
# environment and point the config home at an empty directory, so a developer's own roster
# never leaks into a case; the screen cases set exactly the roster each one needs.
export ASSAY_CONFIG_HOME="$TMPROOT/empty-config-home"
mkdir -p "$ASSAY_CONFIG_HOME"
unset ASSAY_BLESS_LOGIN ASSAY_TRUSTED_LOGINS ASSAY_TRUSTED_BOT_SLUGS ASSAY_HUMAN_LOGIN_MAP
# Reply shape's command line names the driver's login from DRIVER_LOGIN; a developer's own
# value must not leak into the output the cases compare.
unset DRIVER_LOGIN
export ASSAY_INBOX_READER=legacy # baseline arm must not discover a developer-installed producer

echo "assay-inbox regression suite (bash $BASH_VERSION)"

# ---------------------------------------------------------------- F1 --------
echo "F1 — a failed query must not masquerade as an empty inbox"

w="$TMPROOT/f1-fail"
make_gh "$w" 1 "" 'non-200 OK status code: 401 Unauthorized body: "{ "message": "Bad credentials" }"'
run_case "$w" medici-finance/assay
check "$([[ "$RC" -ne 0 ]] && echo 0 || echo 1)" \
  "gh failure => non-zero exit (got $RC)" \
  "exit was 0 — a dead query reads as an empty inbox"
check "$(contains "$ERR" "Bad credentials" && echo 0 || echo 1)" \
  "gh's own diagnostic reaches stderr" "stderr was: ${ERR:-<empty>}"
check "$(contains "$OUT" "FAILED" && echo 0 || echo 1)" \
  "stdout summary flags the run as incomplete" "stdout was: ${OUT:-<empty>}"

w="$TMPROOT/f1-empty"
make_gh "$w" 0 '[]' ""
run_case "$w" medici-finance/assay
check "$([[ "$RC" -eq 0 ]] && echo 0 || echo 1)" "genuinely empty inbox => exit 0" "got $RC"
check "$(contains "$OUT" "0 item(s) across 1 repo(s)" && echo 0 || echo 1)" \
  "empty success prints a terminating summary" "stdout was: ${OUT:-<empty>}"

# The whole point of F1: the failed run and the empty run must NOT be identical.
check "$([[ "$(cat "$TMPROOT/f1-fail/stderr")" != "$(cat "$TMPROOT/f1-empty/stderr")" ]] && echo 0 || echo 1)" \
  "failed run is distinguishable from empty run" "both produced identical stderr"

# A partial failure must still print the rows it did get, and still exit 2.
w="$TMPROOT/f1-partial"
mkdir -p "$w"
cat > "$w/gh" <<'STUB'
#!/usr/bin/env bash
case "$*" in
  *"--label urgent"*) echo 'unauthorized' >&2; exit 1 ;;
esac
printf '%s' '[{"number":7,"title":"t","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://x/7"}]'
STUB
chmod +x "$w/gh"
run_case "$w" o/r
check "$([[ "$RC" -eq 2 ]] && echo 0 || echo 1)" "partial failure => exit 2" "got $RC"
check "$(contains "$OUT" "#7" && echo 0 || echo 1)" \
  "partial failure still prints the rows it did fetch" "stdout: $OUT"

# ---------------------------------------------------------------- F2 --------
echo "F2 — the default 30-item cap must not silently drop the oldest"

w="$TMPROOT/f2-limit"
make_gh "$w" 0 '[]' ""
run_case "$w" o/r
if grep -q -- "--limit" "$w/argv.log"; then
  lim=$(sed -n 's/.*--limit \([0-9]*\).*/\1/p' "$w/argv.log" | sed -n 1p)
  ok "an explicit --limit is passed to gh (--limit $lim)"
  check "$([[ "$lim" -gt 30 ]] && echo 0 || echo 1)" \
    "--limit ($lim) exceeds gh's silent default of 30" "got --limit $lim"
else
  no "an explicit --limit is passed to gh" \
    "argv never contained --limit: $(head -1 "$w/argv.log")"
fi

# Hitting the cap must be announced, not swallowed.
w="$TMPROOT/f2-trunc"
make_gh "$w" 0 "$(issue_json 5)" ""
OUT=$(PATH="$w:$PATH" ASSAY_INBOX_LIMIT=5 bash "$SCRIPT" o/r 2>"$w/stderr")
ERR=$(cat "$w/stderr")
check "$(contains "$ERR" "TRUNCATED" && echo 0 || echo 1)" \
  "hitting the cap warns on stderr" "stderr: ${ERR:-<empty>}"
check "$(contains "$OUT" "TRUNCATED" && echo 0 || echo 1)" \
  "truncation is recorded in the summary line" "stdout: $OUT"

# ---------------------------------------------------------------- F3 --------
echo "F3 — must run on bash 3.2 (stock /bin/bash on macOS)"

for builtin in mapfile readarray; do
  if grep -qE "^[^#]*\\b$builtin\\b" "$SCRIPT"; then
    no "no bash-4-only builtin '$builtin'" "found in $SCRIPT"
  else
    ok "no bash-4-only builtin '$builtin'"
  fi
done

# The same bash-4 line also brought associative arrays — pin both declaration forms so a
# `declare -A`/`local -A` regression cannot ride in under the mapfile guard above.
for decl in "declare -A" "local -A"; do
  if grep -qE "^[^#]*$decl" "$SCRIPT"; then
    no "no bash-4-only associative-array declaration '$decl'" "found in $SCRIPT"
  else
    ok "no bash-4-only associative-array declaration '$decl'"
  fi
done

# And case-modification expansion (${var^^}, ${var,,}, ${var^}, ${var,}) — bash 4 only.
# `^[^#]*` skips the header comment, which names ${var^^} on purpose.
if grep -qE '^[^#]*\$\{[A-Za-z_][A-Za-z0-9_]*[,^]{1,2}\}' "$SCRIPT"; then
  no "no bash-4-only case-modification expansion" "found in $SCRIPT"
else
  ok "no bash-4-only case-modification expansion"
fi

# Opportunistic execution check: it only proves bash 3.2 where /bin/bash IS 3.2 (stock
# macOS). On CI runners /bin/bash is bash 5, so the source greps above are the real guard.
if [[ -x /bin/bash ]]; then
  bver=$(/bin/bash -c 'echo $BASH_VERSINFO' 2>/dev/null || echo "?")
  w="$TMPROOT/f3"
  make_gh "$w" 0 '[]' ""
  PATH="$w:$PATH" /bin/bash "$SCRIPT" o/r >"$w/out" 2>"$w/err"
  rc=$?
  check "$([[ "$rc" -eq 0 ]] && echo 0 || echo 1)" \
    "/bin/bash (major $bver) runs the script cleanly" "exit $rc: $(cat "$w/err")"
fi

# The empty-array + `set -u` path is the other bash-3.2 landmine: no repos resolvable.
w="$TMPROOT/f3-empty"
make_gh "$w" 0 '[]' ""
mkdir -p "$w/norepo"
OUT=$(cd "$w/norepo" && PATH="$w:$PATH" bash "$SCRIPT" 2>"$w/stderr")
RC=$?
ERR=$(cat "$w/stderr")
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" "no resolvable repos => exit 1" "got $RC"
if contains "$ERR" "unbound variable"; then
  no "no-repo path is bash-3.2 safe under set -u" "set -u tripped: $ERR"
else
  check "$(contains "$ERR" "no repos to query" && echo 0 || echo 1)" \
    "no-repo path reports clearly" "stderr: ${ERR:-<empty>}"
fi

# ---------------------------------------------------------------- origin ----
# regression: #2724
echo "origin — the origin fallback resolves every github.com URL form"
w="$TMPROOT/origin"
make_gh "$w" 0 '[]' ""
n=0
for url in "https://github.com/o/r.git" "https://github.com:443/o/r.git" "https://u:pw@github.com:443/o/r" \
           "ssh://git@github.com/o/r.git" "ssh://git@github.com:22/o/r" "git@github.com:o/r.git"; do
  n=$((n + 1)); rd="$w/repo-$n"; mkdir -p "$rd"; git -C "$rd" init -q 2>/dev/null
  git -C "$rd" remote add origin "$url"; rm -f "$w/argv.log"
  (cd "$rd" && PATH="$w:$PATH" bash "$SCRIPT" >"$w/out" 2>"$w/err"); rc=$?
  check "$([[ "$rc" -eq 0 ]] && grep -q -- 'o/r' "$w/argv.log" 2>/dev/null && echo 0 || echo 1)" \
    "origin '$url' resolves to o/r and is queried" "rc=$rc argv=$(cat "$w/argv.log" 2>/dev/null) stderr=$(cat "$w/err")"
done

# regression: #2724
w="$TMPROOT/origin-display"
make_gh "$w" 0 '[]' ""
run_case "$w" 'https://user:pw@example.com/o/r'
check "$([[ "$RC" -eq 1 && "$ERR" == "assay-inbox: invalid repo 'https://example.com/o/r' (expected owner/name)" && ! -s "$w/argv.log" ]] && echo 0 || echo 1)" \
  "invalid repo display strips userinfo before refusal without a forge read" "rc=$RC stderr=$ERR"

# ---------------------------------------------------------------- F4 --------
echo "F4 — the fetched url must actually be emitted"

w="$TMPROOT/f4"
make_gh "$w" 0 '[{"number":42,"title":"t","labels":[{"name":"urgent"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://github.com/o/r/issues/42"}]' ""
run_case "$w" o/r
check "$(contains "$OUT" "https://github.com/o/r/issues/42" && echo 0 || echo 1)" \
  "issue url appears in the table" "stdout: $OUT"

# ---------------------------------------------------------------- F5 --------
echo "F5 — display fields must not carry terminal control bytes (delta finding A)"

# Case 1: a title and label carrying C0 controls. The raw bytes are built at runtime
# (printf %b), then JSON-encoded with jq exactly the way real `gh` emits them — as the
# printable six-character escapes, which jq decodes back to raw bytes downstream.
w="$TMPROOT/f5-controls"
title=$(printf '%b' 'Hi \033[31mRED\033[0m \033]0;HIJACK\007 \033[2Jtail')
label=$(printf '%b' 'urgent\033[31m')
payload=$(jq -nc --arg t "$title" --arg l "$label" \
  '[{number:9, title:$t, labels:[{name:$l}], createdAt:"2026-01-01T00:00:00Z", url:"https://x/9"}]')
make_gh "$w" 0 "$payload" ""
run_case "$w" o/r
stripped=$(printf '%s' "$OUT" | LC_ALL=C tr -d '\000-\010\013\014\016-\037\177')
check "$([[ "$stripped" == "$OUT" ]] && echo 0 || echo 1)" \
  "stdout contains zero C0/DEL bytes" \
  "control bytes survived: $(printf '%s' "$OUT" | LC_ALL=C tr -d '\000-\010\013\014\016-\037\177' | od -An -tx1 | sed -n 1,2p)"
check "$(contains "$OUT" "RED" && echo 0 || echo 1)" \
  "harmless text survived (RED)" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" "[31m" && echo 0 || echo 1)" \
  "harmless text survived ([31m — ESC stripped, content kept)" "stdout was: ${OUT:-<empty>}"

# Case 2: %-60s pads but never truncates — an over-long title must be cut to fit the column.
w="$TMPROOT/f5-long"
long_title=$(printf 'x%.0s' {1..100})
payload=$(jq -nc --arg t "$long_title" \
  '[{number:10, title:$t, labels:[{name:"urgent"}], createdAt:"2026-01-01T00:00:00Z", url:"https://x/10"}]')
make_gh "$w" 0 "$payload" ""
run_case "$w" o/r
check "$(contains "$OUT" "..." && echo 0 || echo 1)" \
  "over-long title is truncated with ..." "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" "$long_title" && echo 1 || echo 0)" \
  "the full 100-char title does not appear" "full title present in: ${OUT:-<empty>}"

# Case 3: repo tokens are validated before any gh call (delta finding B) — a token
# carrying shell metacharacters must be rejected, not interpolated into a command line.
w="$TMPROOT/f5-repoarg"
make_gh "$w" 0 '[]' ""
run_case "$w" 'o/r;touch "$w/pwned"'
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" \
  "invalid repo token => exit 1" "got $RC (stderr: ${ERR:-<empty>})"
check "$(contains "$ERR" "invalid repo" && echo 0 || echo 1)" \
  "stderr names the invalid repo" "stderr was: ${ERR:-<empty>}"
check "$([[ ! -e "$w/pwned" ]] && echo 0 || echo 1)" \
  "the token never reaches a shell (no file created)" "pwned marker file EXISTS"

# --------------------------------------------------- ranking (no regression) --
echo "Ranking/dedupe (guard against regressing what the review found sound)"

w="$TMPROOT/rank"
mkdir -p "$w"
cat > "$w/gh" <<'STUB'
#!/usr/bin/env bash
case "$*" in
  *"--label urgent"*)
    printf '%s' '[{"number":1,"title":"urgent one","labels":[{"name":"urgent"},{"name":"needs-decision"}],"createdAt":"2026-05-01T00:00:00Z","url":"https://x/1"}]' ;;
  *"--label needs-decision"*)
    printf '%s' '[{"number":1,"title":"urgent one","labels":[{"name":"urgent"},{"name":"needs-decision"}],"createdAt":"2026-05-01T00:00:00Z","url":"https://x/1"},{"number":2,"title":"older nd","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://x/2"},{"number":3,"title":"newer nd","labels":[{"name":"needs-decision"}],"createdAt":"2026-03-01T00:00:00Z","url":"https://x/3"}]' ;;
  *) printf '%s' '[]' ;;
esac
STUB
chmod +x "$w/gh"
run_case "$w" o/r
order=$(printf '%s\n' "$OUT" | sed -n 's/.*\(#[0-9][0-9]*\).*/\1/p' | tr '\n' ' ')
check "$([[ "$order" == "#1 #2 #3 " ]] && echo 0 || echo 1)" \
  "urgency-then-oldest order preserved (#1 #2 #3)" "got: $order"
marked=$(grep -c '^\*\*' <<<"$OUT")
check "$([[ "$marked" -eq 1 ]] && echo 0 || echo 1)" \
  "the urgent item is marked once (dedupe held)" "urgent-marked rows: $marked"
check "$(contains "$OUT" "3 item(s) across 1 repo(s)" && echo 0 || echo 1)" \
  "summary counts deduped items" "stdout: $OUT"

# ============================================================================
# The five-part decision format — `--walk` and `--html` (issue #224).
#
# One fixture queue, rendered in all three forms. The assertions below are the FORMAT's
# contract, not the current wording of any one line: the five required sections per item,
# the ordering shared with the table, the recommended-first rule, the stated fallbacks, and
# the self-containedness of the page. Every case here is red against the pre-#224 script,
# which had no --walk/--html and rejected both as invalid repo tokens.
# ============================================================================

# make_gh_walk <dir> — a stub serving BOTH `gh issue list` (the fixture queue) and
# `gh issue view` (each issue's body + comments). Three issues, deliberately shaped:
#   #1  urgent, newest    — Context + Options where the RECOMMENDED option is listed SECOND
#   #2  needs-decision, oldest — a plain body: no Context heading, no Options at all
#   #3  needs-decision, middle — hostile title/body: markup that must be escaped in HTML
make_gh_walk() {
  local dir="$1"
  mkdir -p "$dir"
  cat > "$dir/gh" <<'WALKSTUB'
#!/usr/bin/env bash
b1='## Context

The public leak-sweep gate holds every PR in the queue.
Unblocks: three in-flight PRs plus the release cut.

## Options

A. Loosen the sweep pattern — faster, but weaker detection
B. Keep the gate and fire it on approve — the queue drains, detection unchanged (recommended)
C. Do nothing — the queue stays held indefinitely
'
b3='Some prose. <script>alert(1)</script> & an ampersand.'
case "$*" in
  *"issue view"*)
    case "$*" in
      *" 1 "*) jq -nc --arg b "$b1" '{body:$b, comments:[{author:{login:"assay-desk-app[bot]"}, body:"Desk note: the sweep is house-side and stays there."}]}' ;;
      *" 3 "*) jq -nc --arg b "$b3" '{body:$b, comments:[]}' ;;
      *)       jq -nc '{body:"A plain body with no headings and no options.", comments:[]}' ;;
    esac
    ;;
  *"--label urgent"*)
    printf '%s' '[{"number":1,"title":"leak-sweep gate holds the queue","labels":[{"name":"urgent"}],"createdAt":"2026-05-01T00:00:00Z","url":"https://example.test/o/r/issues/1"}]' ;;
  *"--label needs-decision"*)
    printf '%s' '[{"number":2,"title":"oldest decision","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://example.test/o/r/issues/2"},{"number":3,"title":"<script>alert(1)</script> & more","labels":[{"name":"needs-decision"}],"createdAt":"2026-03-01T00:00:00Z","url":"https://example.test/o/r/issues/3"}]' ;;
  *) printf '%s' '[]' ;;
esac
WALKSTUB
  chmod +x "$dir/gh"
}

# The five section markers every rendered item must carry, in this order.
SECTIONS_RE='question [0-9]+ of [0-9]+'

# ordered_contains <text> <a> <b> — 0 if <a> appears before <b>.
ordered_contains() {
  local ia ib
  ia=$(grep -n -- "$2" <<<"$1" | sed -n 1p | cut -d: -f1)
  ib=$(grep -n -- "$3" <<<"$1" | sed -n 1p | cut -d: -f1)
  [[ -n "$ia" && -n "$ib" && "$ia" -lt "$ib" ]]
}

# ---------------------------------------------------------------- W1 --------
echo "W1 — --walk renders ONE item carrying all five required sections, in order"

w="$TMPROOT/w1"
make_gh_walk "$w"
run_case "$w" --walk o/r
check "$([[ "$RC" -eq 0 ]] && echo 0 || echo 1)" "--walk exits 0 on a healthy queue" "got $RC (stderr: ${ERR:-<empty>})"
check "$(grep -Eq "^o/r#1 — $SECTIONS_RE\$" <<<"$OUT" && echo 0 || echo 1)" \
  "header is '<repo>#<N> — question k of n'" "stdout was: ${OUT:-<empty>}"
for section in "Context" "Options" "Reply shape" "Verification"; do
  check "$(grep -Fxq "$section" <<<"$OUT" && echo 0 || echo 1)" \
    "section '$section' is present" "stdout was: ${OUT:-<empty>}"
done
check "$(ordered_contains "$OUT" "^Context\$" "^Options\$" && echo 0 || echo 1)" \
  "Context precedes Options" "stdout was: ${OUT:-<empty>}"
check "$(ordered_contains "$OUT" "^Options\$" "^Reply shape\$" && echo 0 || echo 1)" \
  "Options precedes Reply shape" "stdout was: ${OUT:-<empty>}"
check "$(ordered_contains "$OUT" "^Reply shape\$" "^Verification\$" && echo 0 || echo 1)" \
  "Reply shape precedes Verification" "stdout was: ${OUT:-<empty>}"
# Exactly ONE item per invocation — the turn boundary belongs to the skill, not the script.
# Counted on the HEADER SHAPE anchored at both ends, not on the phrase: the Verification
# line names the next question ("presents question 2 of 3"), and a loose match counts it.
headers=$(grep -Ec '^[A-Za-z0-9._/-]+#[0-9]+ — question [0-9]+ of [0-9]+$' <<<"$OUT" || true)
check "$([[ "$headers" -eq 1 ]] && echo 0 || echo 1)" \
  "exactly one item is rendered per --walk invocation" "found $headers item headers"
# The context is the 3-6 lines the format asks for, never an empty section.
ctxlines=$(printf '%s\n' "$OUT" | sed -n '/^Context$/,/^$/p' | grep -c '^  - ' || true)
check "$([[ "$ctxlines" -ge 3 && "$ctxlines" -le 6 ]] && echo 0 || echo 1)" \
  "Context carries 3-6 lines (got $ctxlines)" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- W2 --------
echo "W2 — the recommended option is FIRST and labelled, whatever order the issue listed it in"

# The fixture lists the recommended option SECOND. Recommended-first is the format's rule,
# so the renderer must reorder — and must relabel: the option that lands at A is the one
# marked [recommended].
firstopt=$(sed -n '/^Options$/,/^$/p' <<<"$OUT" | grep '^  A\. ' | sed -n 1p)
check "$(contains "$firstopt" "Keep the gate" && echo 0 || echo 1)" \
  "the recommended option is promoted to A" "option A was: ${firstopt:-<none>}"
check "$(contains "$firstopt" "[recommended]" && echo 0 || echo 1)" \
  "option A is labelled [recommended]" "option A was: ${firstopt:-<none>}"
recount=$(grep -c '\[recommended\]' <<<"$OUT" || true)
check "$([[ "$recount" -eq 1 ]] && echo 0 || echo 1)" \
  "exactly one option is labelled recommended" "labelled options: $recount"
# Never more than four.
optcount=$(printf '%s\n' "$OUT" | sed -n '/^Options$/,/^$/p' | grep -Ec '^  [A-D]\. ' || true)
check "$([[ "$optcount" -ge 1 && "$optcount" -le 4 ]] && echo 0 || echo 1)" \
  "at most four options are offered (got $optcount)" "stdout was: ${OUT:-<empty>}"
# The reply must be answerable in one word.
check "$(contains "$OUT" "reply with one letter" && echo 0 || echo 1)" \
  "Reply shape asks for a single letter when options are stated" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- W3 --------
echo "W3 — --walk ordering is the table's ordering, and --item selects within it"

w="$TMPROOT/w3"
make_gh_walk "$w"
run_case "$w" o/r
table_order=$(printf '%s\n' "$OUT" | sed -n 's/.*\(#[0-9][0-9]*\).*/\1/p' | tr '\n' ' ')
check "$([[ "$table_order" == "#1 #2 #3 " ]] && echo 0 || echo 1)" \
  "table order is #1 #2 #3 (urgency then age)" "got: $table_order"

walk_order=""
for k in 1 2 3; do
  run_case "$w" --walk --item "$k" o/r
  walk_order="${walk_order}$(printf '%s\n' "$OUT" | sed -n '1s/.*\(#[0-9][0-9]*\).*/\1/p') "
  check "$(grep -Eq "question $k of 3" <<<"$OUT" && echo 0 || echo 1)" \
    "--item $k announces itself as 'question $k of 3'" "stdout head: $(sed -n 1p <<<"$OUT")"
done
check "$([[ "$walk_order" == "#1 #2 #3 " ]] && echo 0 || echo 1)" \
  "--walk walks the SAME order as the table" "got: $walk_order"

# The last item's Verification says the queue drains; earlier ones name the next question.
check "$(contains "$OUT" "reports the queue drained" && echo 0 || echo 1)" \
  "the final item's Verification states the queue drains" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- W4 --------
echo "W4 — an issue that states no options says so; it never invents them"

run_case "$w" --walk --item 2 o/r
check "$(contains "$OUT" "options not yet stated" && echo 0 || echo 1)" \
  "missing Options falls back to 'options not yet stated — desk to fill'" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" "reply with the ruling in one line" && echo 0 || echo 1)" \
  "Reply shape degrades to a one-line ruling when no options are stated" "stdout was: ${OUT:-<empty>}"
# Even with nothing to quote, the five sections still stand.
for section in "Context" "Options" "Reply shape" "Verification"; do
  check "$(grep -Fxq "$section" <<<"$OUT" && echo 0 || echo 1)" \
    "section '$section' survives an empty issue body" "stdout was: ${OUT:-<empty>}"
done

# ---------------------------------------------------------------- W5 --------
echo "W5 — bad --item / empty queue: refused or positively empty, never a fake question"

run_case "$w" --walk --item 9 o/r
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" "--item past the end exits 1" "got $RC"
check "$(contains "$ERR" "out of range" && echo 0 || echo 1)" \
  "stderr says the item is out of range" "stderr was: ${ERR:-<empty>}"

run_case "$w" --walk --item 0 o/r
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" "--item 0 exits 1" "got $RC"
run_case "$w" --walk --item abc o/r
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" "a non-numeric --item exits 1" "got $RC"
run_case "$w" --walk --html /dev/null o/r
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" "--walk with --html is refused, not silently resolved" "got $RC"
run_case "$w" --bogus o/r
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" "an unknown flag exits 1 instead of being queried as a repo" "got $RC"

w="$TMPROOT/w5-empty"
make_gh "$w" 0 '[]' ""
run_case "$w" --walk o/r
check "$([[ "$RC" -eq 0 ]] && echo 0 || echo 1)" "--walk on an empty queue exits 0" "got $RC"
check "$(contains "$OUT" "0 item(s) across 1 repo(s)" && echo 0 || echo 1)" \
  "--walk on an empty queue prints the terminating summary" "stdout was: ${OUT:-<empty>}"
check "$(grep -Eq 'question [0-9]+ of' <<<"$OUT" && echo 1 || echo 0)" \
  "--walk on an empty queue asks nothing" "an item header was rendered: $OUT"

# ---------------------------------------------------------------- W6 --------
echo "W6 — an unreadable issue is could-not-check, never a clean item"

# The list query succeeds; the DETAIL fetch fails. The item must still render (the driver
# needs to see that it is waiting) but must say it was not read, and the run must exit 2 —
# an instrument that did not look has not cleared anything.
w="$TMPROOT/w6"
mkdir -p "$w"
cat > "$w/gh" <<'STUB'
#!/usr/bin/env bash
case "$*" in
  *"issue view"*) echo 'HTTP 403: Resource not accessible' >&2; exit 1 ;;
  *"--label urgent"*) printf '%s' '[{"number":5,"title":"unreadable","labels":[{"name":"urgent"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://example.test/5"}]' ;;
  *) printf '%s' '[]' ;;
esac
STUB
chmod +x "$w/gh"
run_case "$w" --walk o/r
check "$(contains "$OUT" "could-not-check" && echo 0 || echo 1)" \
  "an unread issue renders as could-not-check" "stdout was: ${OUT:-<empty>}"
check "$([[ "$RC" -eq 2 ]] && echo 0 || echo 1)" \
  "a failed detail fetch exits 2 (the render is INCOMPLETE)" "got $RC"
check "$(contains "$ERR" "403" && echo 0 || echo 1)" \
  "gh's own diagnostic reaches stderr" "stderr was: ${ERR:-<empty>}"

# ---------------------------------------------------------------- H1 --------
echo "H1 — --html renders the same queue, same order, same five sections per card"

w="$TMPROOT/h1"
make_gh_walk "$w"
HTML="$w/inbox.html"
run_case "$w" --html "$HTML" o/r
check "$([[ "$RC" -eq 0 ]] && echo 0 || echo 1)" "--html exits 0 on a healthy queue" "got $RC (stderr: ${ERR:-<empty>})"
check "$([[ -s "$HTML" ]] && echo 0 || echo 1)" "--html writes a non-empty file" "no file at $HTML"
PAGE=$(cat "$HTML" 2>/dev/null || true)

cards=$(grep -c '<article class="card">' "$HTML" || true)
check "$([[ "$cards" -eq 3 ]] && echo 0 || echo 1)" "one card per queue item (got $cards, want 3)" "cards: $cards"
for section in "Context" "Options" "Reply shape" "Verification"; do
  n=$(grep -c "<h3>$section</h3>" "$HTML" || true)
  check "$([[ "$n" -eq 3 ]] && echo 0 || echo 1)" \
    "every card carries a '$section' section (got $n of 3)" "count: $n"
done
html_order=$(grep -o 'issues/[0-9]*">' "$HTML" | sed 's#issues/##; s#">##' | tr '\n' ' ')
check "$([[ "$html_order" == "1 2 3 " ]] && echo 0 || echo 1)" \
  "the page preserves the queue order (1 2 3)" "got: $html_order"
check "$(contains "$PAGE" "question 1 of 3" && contains "$PAGE" "question 3 of 3" && echo 0 || echo 1)" \
  "cards carry the same 'question k of n' header as --walk" "page head: $(head -c 200 "$HTML")"
check "$([[ "$(grep -c '<span class="rec">recommended</span>' "$HTML" || true)" == 1 ]] && echo 0 || echo 1)" \
  "only the card with one explicit marker labels a recommended option" "count: $(grep -c '<span class="rec">recommended</span>' "$HTML" || true)"

# ---------------------------------------------------------------- H2 --------
echo "H2 — the page is SELF-CONTAINED: no scripts, no external assets, issue links only"

for forbidden in "<script" " src=" "@import" "url(" "<iframe" "<link "; do
  check "$(grep -qF -- "$forbidden" "$HTML" && echo 1 || echo 0)" \
    "the page contains no '$forbidden'" "found '$forbidden' in $HTML"
done

# Every href must be one of the fixture's own issue URLs — nothing else may be fetched.
stray=0
while IFS= read -r href; do
  case "$href" in
    https://example.test/o/r/issues/1|https://example.test/o/r/issues/2|https://example.test/o/r/issues/3) ;;
    *) stray=$((stray + 1)); echo "     stray href: $href" ;;
  esac
done < <(grep -o 'href="[^"]*"' "$HTML" | sed 's/^href="//; s/"$//')
check "$([[ "$stray" -eq 0 ]] && echo 0 || echo 1)" \
  "every href is one of the queue's own issue links" "$stray stray href(s)"

check "$(contains "$PAGE" "prefers-color-scheme" && echo 0 || echo 1)" \
  "light/dark is handled with prefers-color-scheme" "no media query in $HTML"

# ---------------------------------------------------------------- H3 --------
echo "H3 — the page is well-formed and escapes attacker-supplied text"

check "$([[ "$(head -1 "$HTML")" == "<!doctype html>" ]] && echo 0 || echo 1)" \
  "the file opens with a doctype" "first line: $(head -1 "$HTML")"
check "$([[ "$(tail -1 "$HTML")" == "</html>" ]] && echo 0 || echo 1)" \
  "the file closes </html>" "last line: $(tail -1 "$HTML")"
for tag in article ul li p h2 h3; do
  # Braces are load-bearing: "<$tag[ >]" reads as an array subscript to the shell's parser.
  o=$(grep -o "<${tag}[ >]" "$HTML" | wc -l | tr -d ' ')
  c=$(grep -o "</${tag}>" "$HTML" | wc -l | tr -d ' ')
  check "$([[ "$o" -eq "$c" ]] && echo 0 || echo 1)" \
    "<$tag> tags balance ($o open / $c close)" "unbalanced <$tag>"
done

# Issue #3's title and body carry markup. It must arrive escaped — the fixture's only
# <script string is the escaped one, so a raw match means the escaping failed.
check "$(grep -qF '&lt;script&gt;alert(1)&lt;/script&gt;' "$HTML" && echo 0 || echo 1)" \
  "attacker-supplied markup is HTML-escaped" "no escaped script tag found in $HTML"
check "$(grep -qF '&amp;' "$HTML" && echo 0 || echo 1)" \
  "ampersands are escaped" "no &amp; found in $HTML"

# ---------------------------------------------------------------- H4 --------
echo "H4 — an empty queue still yields a valid page, not a broken or absent one"

w="$TMPROOT/h4"
make_gh "$w" 0 '[]' ""
HTML="$w/empty.html"
run_case "$w" --html "$HTML" o/r
check "$([[ "$RC" -eq 0 ]] && echo 0 || echo 1)" "--html on an empty queue exits 0" "got $RC"
check "$([[ -s "$HTML" ]] && echo 0 || echo 1)" "--html on an empty queue still writes a page" "no file at $HTML"
check "$(grep -qF 'Nothing is waiting' "$HTML" && echo 0 || echo 1)" \
  "the empty page says so positively" "page: $(head -c 200 "$HTML" 2>/dev/null)"
check "$(grep -qF '<article' "$HTML" 2>/dev/null && echo 1 || echo 0)" \
  "the empty page renders no cards" "a card was rendered"

# ============================================================================
# The screen (attention-budget/15) — --walk classifies every item first and puts only
# GENUINE decisions to the driver. Every case is a fixture-shaped `gh` stub, exactly like
# the W-series above. The roster the screen reads (the ratifying identity, the trusted
# authors, the App logins) is exported/unset around each run with roster_on/roster_off,
# since it is read straight from the environment; the suite's own ASSAY_CONFIG_HOME points
# at an empty directory, so no developer roster file ever leaks into a case.
#
# PRODUCTION SHAPES. `gh issue view --json comments` reports an App comment's author as the
# BARE slug (`assay-desk-app`, never `assay-desk-app[bot]`), and `--json author` reports an
# App issue author as `app/<slug>` with is_bot true. The fixtures use exactly those shapes —
# a fixture in the `[bot]` form is a shape production never produces.
# ============================================================================

TRUSTED_APP_AUTHOR='{"is_bot":true,"login":"app/assay-desk-app"}'
STRANGER_AUTHOR='{"is_bot":false,"login":"stranger"}'

roster_on() {
  export ASSAY_BLESS_LOGIN="ada:101"
  export ASSAY_TRUSTED_BOT_SLUGS="desk=assay-desk-app:201,worker=assay-worker-app:202"
  export ASSAY_HUMAN_LOGIN_MAP="alex:ada,bo:bob2"
}
roster_off() {
  unset ASSAY_BLESS_LOGIN ASSAY_TRUSTED_LOGINS ASSAY_TRUSTED_BOT_SLUGS ASSAY_HUMAN_LOGIN_MAP
}

# cmt <login> <createdAt> <body> [edited:true|false] — one comment in the gh shape.
cmt() {
  jq -nc --arg l "$1" --arg d "$2" --arg b "$3" --argjson e "${4:-false}" \
    '{author:{login:$l}, createdAt:$d, includesCreatedEdit:$e, body:$b}'
}
# thread <comment-json ...> — the comments array.
thread() {
  if [[ $# -eq 0 ]]; then echo '[]'; return; fi
  printf '%s\n' "$@" | jq -sc '.'
}

# screen_gh <dir> <comments-json> <body> [author-json] — one needs-decision item (#10),
# with the given comments array, body, and issue author (a roster App by default).
screen_gh() {
  local dir="$1" comments="$2" body="$3" author="${4:-$TRUSTED_APP_AUTHOR}"
  mkdir -p "$dir"
  {
    printf '#!/usr/bin/env bash\n'
    printf 'case "$*" in\n'
    printf '  *"issue view"*) jq -nc --arg b %s --argjson c %s --argjson a %s '"'"'{author:$a, body:$b, comments:$c}'"'"' ;;\n' \
      "$(printf '%q' "$body")" "$(printf '%q' "$comments")" "$(printf '%q' "$author")"
    printf '  *"--label needs-decision"*) printf %s %s ;;\n' \
      "$(printf '%q' '%s')" \
      "$(printf '%q' '[{"number":10,"title":"screen fixture","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://example.test/o/r/issues/10"}]')"
    printf '  *) printf %s %s ;;\n' "$(printf '%q' '%s')" "$(printf '%q' '[]')"
    printf 'esac\n'
  } > "$dir/gh"
  chmod +x "$dir/gh"
}

# presented — the item was put to the driver as question 1 of 1.
presented() { grep -Eq '^o/r#10 — question 1 of 1$' <<<"$OUT"; }

BODY_2OPT='## Options

A. keep it as-is
B. change it
'
BODY_1OPT='## Options

A. the only workable choice
'
BODY_NOOPT='Some prose with no Options heading and no fork-test block.'
BODY_REVDEFAULT='caught-by: a live check, not nothing
default: A
'
BODY_REVDEFAULT_B='## Options

A. keep it as-is
B. change it

caught-by: ci
default: B
'
BODY_REVDEFAULT_CLASSED='caught-by: a live check, not nothing
default: A
class: reversible-default
'
BODY_MIXED='## Options

A. ship it now
B. hold a week
C. drop it

Option: A is what the desk would pick.
'
BODY_FORKTEST_ONE='The fork test for this item.

option: A — the only workable choice
'

RELAY_TEXT='Ruling relayed from the driver (2026-01-10). Chosen option: A. This comment is a relay record, not the ruling. Awaiting ratification by the driver.'
RELAY=$(cmt assay-desk-app 2026-01-10T00:00:00Z "$RELAY_TEXT")
RELAY_ONLY=$(thread "$RELAY")
RELAY_THEN_HUMAN=$(thread "$RELAY" "$(cmt ada 2026-01-11T00:00:00Z 'ratified')")

# ---------------------------------------------------------------- SCR1 ------
echo "SCR1 — screen-already-ruled: a relay then the ratifying identity's ratification is not presented"

w="$TMPROOT/scr-already-ruled"
screen_gh "$w" "$RELAY_THEN_HUMAN" "$BODY_2OPT"
roster_on
run_case "$w" --walk o/r
roster_off
# One consolidated check, named exactly "screen-already-ruled" and nothing else that
# would match it: the Verify table greps the suite's own output for this exact name and
# wants a count of 1.
check "$([[ "$RC" -eq 0 ]] \
        && ! grep -Eq 'question [0-9]+ of' <<<"$OUT" \
        && contains "$OUT" "screened: 1 already-ruled" \
        && echo 0 || echo 1)" \
  "screen-already-ruled" \
  "exit $RC; stdout was: ${OUT:-<empty>}; stderr: ${ERR:-<empty>}"

# ---------------------------------------------------------------- SCR2 ------
echo "SCR2 — screen-relay-only: a bare desk relay, with no ratifying reply, is still PRESENTED"

w="$TMPROOT/scr-relay-only"
screen_gh "$w" "$RELAY_ONLY" "$BODY_2OPT"
roster_on
run_case "$w" --walk o/r
roster_off
check "$(presented && contains "$OUT" "screened: 0 already-ruled" && echo 0 || echo 1)" \
  "screen-relay-only" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR3 ------
echo "SCR3 — screen-no-fork-one-option: a trusted Options section of exactly one entry is no-fork"

w="$TMPROOT/scr-no-fork"
screen_gh "$w" "[]" "$BODY_1OPT"
roster_on
run_case "$w" --walk o/r
roster_off
check "$(grep -Eq 'question [0-9]+ of' <<<"$OUT" && echo 1 || echo 0)" \
  "screen-no-fork-one-option: a one-option item is never presented as a question" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" "screened: 0 already-ruled · 1 no-fork" && echo 0 || echo 1)" \
  "screen-no-fork-one-option: the tail counts it as no-fork" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR4 ------
echo "SCR4 — screen-no-options-stated: no Options section is not positive evidence — stays genuine"

w="$TMPROOT/scr-no-options"
screen_gh "$w" "[]" "$BODY_NOOPT"
roster_on
run_case "$w" --walk o/r
roster_off
check "$(presented && echo 0 || echo 1)" \
  "screen-no-options-stated: an item with no Options heading at all is PRESENTED" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" "options not yet stated — desk to fill" && echo 0 || echo 1)" \
  "screen-no-options-stated: the placeholder options line is unchanged" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR5 ------
echo "SCR5 — screen-reversible-default: caught-by (not nothing) + default + no class: line"

w="$TMPROOT/scr-revdefault"
screen_gh "$w" "[]" "$BODY_REVDEFAULT"
roster_on
run_case "$w" --walk o/r
roster_off
check "$(grep -Eq 'question [0-9]+ of' <<<"$OUT" && echo 1 || echo 0)" \
  "screen-reversible-default: a reversible-default item is never presented as a question" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" "1 reversible-default" && echo 0 || echo 1)" \
  "screen-reversible-default: the tail counts it as reversible-default" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR6 ------
echo "SCR6 — screen-class-named-is-genuine: a class: line disqualifies reversible-default"

w="$TMPROOT/scr-classed"
screen_gh "$w" "[]" "$BODY_REVDEFAULT_CLASSED"
roster_on
run_case "$w" --walk o/r
roster_off
check "$(presented && echo 0 || echo 1)" \
  "screen-class-named-is-genuine: a caught-by/default item carrying its own class: line is PRESENTED, not screened" \
  "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR7 ------
echo "SCR7 — screen-humans-unknown: with no roster at all, no class can be entered"

w="$TMPROOT/scr-humans-unknown"
screen_gh "$w" "$RELAY_THEN_HUMAN" "$BODY_2OPT"
roster_off
run_case "$w" --walk o/r
check "$(presented && contains "$OUT" "NOTICE" && echo 0 || echo 1)" \
  "screen-humans-unknown" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR8 ------
echo "SCR8 — screen-unread-is-genuine: an item the screen cannot read stays genuine, presented"

w="$TMPROOT/scr-unread"
mkdir -p "$w"
cat > "$w/gh" <<'STUB'
#!/usr/bin/env bash
case "$*" in
  *"issue view"*) echo 'HTTP 403: Resource not accessible' >&2; exit 1 ;;
  *"--label needs-decision"*) printf '%s' '[{"number":11,"title":"unreadable","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://example.test/11"}]' ;;
  *) printf '%s' '[]' ;;
esac
STUB
chmod +x "$w/gh"
roster_on
run_case "$w" --walk o/r
roster_off
check "$(grep -Eq '^o/r#11 — question 1 of 1$' <<<"$OUT" && contains "$OUT" "could-not-check" && echo 0 || echo 1)" \
  "screen-unread-is-genuine: an unread item is genuine — presented, and says could-not-check" \
  "stdout was: ${OUT:-<empty>}"
check "$([[ "$RC" -eq 2 ]] && echo 0 || echo 1)" \
  "screen-unread-is-genuine: the failed detail fetch still reddens the run" "got $RC"

# ---------------------------------------------------------------- SCR9 ------
echo "SCR9 — screen-numbering: question k of n counts GENUINE items only"

# make_gh_numbering <dir> — four items: #1 already ruled, #2 one-option (no-fork), #3 and
# #4 genuine. Every body is authored by a roster App (production author shape).
make_gh_numbering() {
  local dir="$1"
  mkdir -p "$dir"
  cat > "$dir/gh" <<NUMSTUB
#!/usr/bin/env bash
a='$TRUSTED_APP_AUTHOR'
case "\$*" in
  *"issue view"*)
    case "\$*" in
      *" 1 "*) jq -nc --argjson a "\$a" --argjson c '$RELAY_THEN_HUMAN' --arg b '$BODY_2OPT' '{author:\$a, body:\$b, comments:\$c}' ;;
      *" 2 "*) jq -nc --argjson a "\$a" --arg b '$BODY_1OPT' '{author:\$a, body:\$b, comments:[]}' ;;
      *" 3 "*) jq -nc --argjson a "\$a" --arg b '$BODY_NOOPT' '{author:\$a, body:\$b, comments:[]}' ;;
      *)       jq -nc --argjson a "\$a" --arg b 'A second plain genuine item.' '{author:\$a, body:\$b, comments:[]}' ;;
    esac
    ;;
  *"--label needs-decision"*)
    printf '%s' '[{"number":1,"title":"ruled","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://example.test/1"},{"number":2,"title":"no fork","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-02T00:00:00Z","url":"https://example.test/2"},{"number":3,"title":"genuine one","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-03T00:00:00Z","url":"https://example.test/3"},{"number":4,"title":"genuine two","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-04T00:00:00Z","url":"https://example.test/4"}]'
    ;;
  *) printf '%s' '[]' ;;
esac
NUMSTUB
  chmod +x "$dir/gh"
}

w="$TMPROOT/scr-numbering"
make_gh_numbering "$w"
roster_on
run_case "$w" --walk --item 1 o/r
first_header=$(sed -n 1p <<<"$OUT")
run_case "$w" --walk --item 2 o/r
second_header=$(sed -n 1p <<<"$OUT")
run_case "$w" --walk --item 3 o/r
third_rc="$RC"
roster_off
check "$([[ "$first_header" == "o/r#3 — question 1 of 2" ]] && echo 0 || echo 1)" \
  "screen-numbering: --item 1 is the first GENUINE item, numbered 1 of 2 (not 1 of 4)" \
  "got: $first_header"
check "$([[ "$second_header" == "o/r#4 — question 2 of 2" ]] && echo 0 || echo 1)" \
  "screen-numbering: --item 2 is the second genuine item, numbered 2 of 2" "got: $second_header"
check "$([[ "$third_rc" -eq 1 ]] && echo 0 || echo 1)" \
  "screen-numbering: --item 3 is out of range against the GENUINE count (2), not the raw queue (4)" \
  "got $third_rc"

# ---------------------------------------------------------------- SCR10 -----
echo "SCR10 — no-screen-flag: --no-screen is byte-identical to the pre-screen rendering"

w="$TMPROOT/scr-no-screen"
make_gh_walk "$w"
roster_on
run_case "$w" --walk --item 1 o/r
screened_out="$OUT"
run_case "$w" --walk --no-screen --item 1 o/r
legacy_out="$OUT"
roster_off
# On this fixture nothing is actually screened out, so the ONLY difference screening
# makes is the one inserted tail line — removing exactly that (it always starts
# "screened:", a token that never otherwise appears in the format's own text) from the
# screened output must reproduce the legacy one, byte for byte. One consolidated check,
# named exactly "no-screen-flag" for the Verify table's grep -c 1.
screened_minus_tail=$(grep -v '^screened:' <<<"$screened_out")
check "$(! contains "$legacy_out" "screened:" \
        && [[ "$screened_minus_tail" == "$legacy_out" ]] \
        && echo 0 || echo 1)" \
  "no-screen-flag" \
  "legacy: ${legacy_out}
screened-minus-tail: ${screened_minus_tail}"

# ============================================================================
# Review round 2 — the cases that pin each wrong entry into a screened class the first
# implementation allowed. Every one is PRESENTED (or, for the positive controls, screened)
# and each was red against that implementation.
# ============================================================================

# ---------------------------------------------------------------- SCR11 -----
echo "SCR11 — screen-ruled-question: a clarifying question from the ratifying identity is not a ruling"

w="$TMPROOT/scr-ruled-question"
screen_gh "$w" "$(thread "$(cmt ada 2026-01-11T00:00:00Z 'Which one do you recommend? Not deciding yet.')")" "$BODY_2OPT"
roster_on
run_case "$w" --walk o/r
check "$(presented && contains "$OUT" "screened: 0 already-ruled" && echo 0 || echo 1)" \
  "screen-ruled-question: no desk comment + a question from the ratifier is PRESENTED" "stdout was: ${OUT:-<empty>}"
screen_gh "$w" "$(thread "$(cmt ada 2026-01-11T00:00:00Z 'What does B cost? I need that before I decide.')")" "$BODY_2OPT"
run_case "$w" --walk o/r
roster_off
check "$(presented && echo 0 || echo 1)" \
  "screen-ruled-question: a question naming an option (B) is still not a ruling — PRESENTED" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR12 -----
echo "SCR12 — screen-ruled-refusal: 'I did not rule this, hold' after a relay is not a ruling"

w="$TMPROOT/scr-ruled-refusal"
screen_gh "$w" "$(thread "$RELAY" "$(cmt ada 2026-01-11T00:00:00Z 'No - I did not rule this, hold.')")" "$BODY_2OPT"
roster_on
run_case "$w" --walk o/r
roster_off
check "$(presented && echo 0 || echo 1)" \
  "screen-ruled-refusal: a refusal from the ratifier after the relay is PRESENTED" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR13 -----
echo "SCR13 — screen-ruled-not-ratifier: a second mapped human is not the ratifying identity"

w="$TMPROOT/scr-ruled-not-ratifier"
screen_gh "$w" "$(thread "$RELAY" "$(cmt bob2 2026-01-11T00:00:00Z '+1 to watching this')")" "$BODY_2OPT"
roster_on
run_case "$w" --walk o/r
check "$(presented && echo 0 || echo 1)" \
  "screen-ruled-not-ratifier: '+1' from a non-ratifying mapped human is PRESENTED" "stdout was: ${OUT:-<empty>}"
screen_gh "$w" "$(thread "$RELAY" "$(cmt bob2 2026-01-11T00:00:00Z 'A')")" "$BODY_2OPT"
run_case "$w" --walk o/r
roster_off
check "$(presented && echo 0 || echo 1)" \
  "screen-ruled-not-ratifier: even a bare letter from a non-ratifying mapped human is PRESENTED" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR14 -----
echo "SCR14 — screen-ruled-app-relay-anchors: a relay by ANY roster App (bare-slug shape) moves the anchor"

w="$TMPROOT/scr-ruled-app-anchor"
screen_gh "$w" "$(thread \
  "$(cmt ada 2026-01-09T00:00:00Z 'Which one do you recommend?')" \
  "$(cmt assay-worker-app 2026-01-10T00:00:00Z 'Relay: awaiting ratification by the driver.')")" "$BODY_2OPT"
roster_on
run_case "$w" --walk o/r
roster_off
check "$(presented && echo 0 || echo 1)" \
  "screen-ruled-app-relay-anchors: a ratifier question BEFORE a non-desk App's relay is PRESENTED" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR15 -----
echo "SCR15 — screen-ruled-letter: the ratifier answering with an offered letter IS a ruling; an edited one is not"

w="$TMPROOT/scr-ruled-letter"
screen_gh "$w" "$(thread "$RELAY" "$(cmt ada 2026-01-11T00:00:00Z 'A')")" "$BODY_2OPT"
roster_on
run_case "$w" --walk o/r
check "$(! presented && contains "$OUT" "screened: 1 already-ruled" && echo 0 || echo 1)" \
  "screen-ruled-letter: relay then the ratifier's bare 'A' is already-ruled" "stdout was: ${OUT:-<empty>}"
screen_gh "$w" "$(thread "$RELAY" "$(cmt ada 2026-01-11T00:00:00Z 'A' true)")" "$BODY_2OPT"
run_case "$w" --walk o/r
roster_off
check "$(presented && echo 0 || echo 1)" \
  "screen-ruled-letter: the same comment, EDITED after posting, is not positive evidence — PRESENTED" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR16 -----
echo "SCR16 — screen-ruled-older-ask: a ruling on an OLDER ask does not rule a newer one"

w="$TMPROOT/scr-ruled-older-ask"
screen_gh "$w" "$(thread \
  "$(cmt ada 2026-01-09T00:00:00Z 'A')" \
  "$(cmt assay-desk-app 2026-01-10T00:00:00Z 'The options changed; asking again with the revised set.')")" "$BODY_2OPT"
roster_on
run_case "$w" --walk o/r
roster_off
check "$(presented && echo 0 || echo 1)" \
  "screen-ruled-older-ask: a ruling followed by a newer desk ask is PRESENTED" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR17 -----
echo "SCR17 — screen-untrusted-body: body-derived classes need a trusted issue author"

w="$TMPROOT/scr-untrusted-body"
screen_gh "$w" "[]" "$BODY_REVDEFAULT_B" "$STRANGER_AUTHOR"
roster_on
run_case "$w" --walk o/r
check "$(presented && contains "$OUT" "0 reversible-default" && echo 0 || echo 1)" \
  "screen-untrusted-body: caught-by/default lines typed by an untrusted author are PRESENTED" "stdout was: ${OUT:-<empty>}"
screen_gh "$w" "[]" "$BODY_1OPT" "$STRANGER_AUTHOR"
run_case "$w" --walk o/r
roster_off
check "$(presented && contains "$OUT" "0 no-fork" && echo 0 || echo 1)" \
  "screen-untrusted-body: a one-option body by an untrusted author is PRESENTED" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR18 -----
echo "SCR18 — screen-default-evidence: the evidence line names the PARSED default, not option A"

w="$TMPROOT/scr-default-evidence"
screen_gh "$w" "[]" "$BODY_REVDEFAULT_B"
roster_on
run_case "$w" --walk --screened o/r
roster_off
check "$(contains "$OUT" "reversible-default" && contains "$OUT" "proceeding on default B" \
        && ! contains "$OUT" "proceeding on default A" && echo 0 || echo 1)" \
  "screen-default-evidence: 'default: B' is reported as default B" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR19 -----
echo "SCR19 — screen-no-fork-mixed: a stray 'Option:' prose line never overrides a parsed Options section"

w="$TMPROOT/scr-no-fork-mixed"
screen_gh "$w" "[]" "$BODY_MIXED"
roster_on
run_case "$w" --walk o/r
check "$(presented && contains "$OUT" "0 no-fork" && echo 0 || echo 1)" \
  "screen-no-fork-mixed: a three-option Options section plus one 'Option:' line is PRESENTED" "stdout was: ${OUT:-<empty>}"
screen_gh "$w" "[]" "$BODY_FORKTEST_ONE"
run_case "$w" --walk o/r
roster_off
check "$(! presented && contains "$OUT" "1 no-fork" && echo 0 || echo 1)" \
  "screen-no-fork-mixed: a fork-test block with ONE option: line and no Options section is still no-fork" \
  "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR20 -----
echo "SCR20 — screen-roster-parse: the map splits like the canonical parser; a malformed map is could-not-classify"

w="$TMPROOT/scr-roster-parse"
screen_gh "$w" "[]" "$BODY_1OPT" '{"is_bot":false,"login":"bob2"}'
roster_off
export ASSAY_HUMAN_LOGIN_MAP="alex:ada bo:BOB2"
run_case "$w" --walk o/r
roster_off
check "$(! presented && contains "$OUT" "1 no-fork" && echo 0 || echo 1)" \
  "screen-roster-parse: a SPACE-separated map is split, and logins compare case-insensitively" "stdout was: ${OUT:-<empty>}"
export ASSAY_HUMAN_LOGIN_MAP="bo=bob2"
run_case "$w" --walk o/r
roster_off
check "$(presented && contains "$OUT" "NOTICE" && echo 0 || echo 1)" \
  "screen-roster-parse: a map with no valid name:login entry counts as no roster — PRESENTED, with the NOTICE" \
  "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR21 -----
echo "SCR21 — screen-notice-accurate: the NOTICE names exactly the classes it switched off"

w="$TMPROOT/scr-notice-accurate"
screen_gh "$w" "[]" "$BODY_1OPT"
roster_off
export ASSAY_TRUSTED_BOT_SLUGS="desk=assay-desk-app:201"
run_case "$w" --walk o/r
roster_off
check "$(contains "$OUT" "NOTICE" && contains "$OUT" "already-ruled cannot be entered" \
        && ! contains "$OUT" "every item is presented" && contains "$OUT" "1 no-fork" \
        && echo 0 || echo 1)" \
  "screen-notice-accurate: no ratifying identity switches off already-ruled ONLY, and says so" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR22 -----
echo "SCR22 — screen-config-file: the roster is read from the trusted config home, never a loose one"

w="$TMPROOT/scr-config-file"
screen_gh "$w" "$RELAY_THEN_HUMAN" "$BODY_2OPT"
cfg="$TMPROOT/scr-config-home"
mkdir -p "$cfg"
chmod 700 "$cfg"
printf 'ASSAY_BLESS_LOGIN=ada:101\nASSAY_TRUSTED_BOT_SLUGS=desk=assay-desk-app:201\n' > "$cfg/roster.env"
chmod 600 "$cfg/roster.env"
roster_off
ASSAY_CONFIG_HOME="$cfg" run_case "$w" --walk o/r
check "$(! presented && contains "$OUT" "screened: 1 already-ruled" && echo 0 || echo 1)" \
  "screen-config-file: an owner-only roster.env in ASSAY_CONFIG_HOME supplies the ratifying identity" "stdout was: ${OUT:-<empty>}"
chmod 666 "$cfg/roster.env"
ASSAY_CONFIG_HOME="$cfg" run_case "$w" --walk o/r
check "$(presented && contains "$OUT" "NOTICE" && echo 0 || echo 1)" \
  "screen-config-file: a world-writable roster.env is refused — PRESENTED, with the NOTICE" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR23 -----
echo "SCR23 — screen-cwd-roster-ignored: a humans list in the CURRENT directory chooses nothing"

w="$TMPROOT/scr-cwd-roster"
screen_gh "$w" "$RELAY_THEN_HUMAN" "$BODY_2OPT"
mkdir -p "$w/.assay"
printf 'ada\n' > "$w/.assay/humans.txt"
roster_off
OUT=$(cd "$w" && PATH="$w:$PATH" bash "$SCRIPT" --walk o/r 2>"$w/stderr")
RC=$?
check "$(presented && contains "$OUT" "NOTICE" && echo 0 || echo 1)" \
  "screen-cwd-roster-ignored: ./.assay/humans.txt in the checkout being run from is not a roster — PRESENTED" \
  "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR24 -----
echo "SCR24 — screen-screened-list: --walk --screened lists every screened item and only those"

w="$TMPROOT/scr-screened-list"
make_gh_numbering "$w"
roster_on
run_case "$w" --walk --screened o/r
roster_off
check "$([[ "$RC" -eq 0 ]] \
        && grep -Eq '^o/r#1 +already-ruled +ruled — flag for relabel/close' <<<"$OUT" \
        && grep -Eq '^o/r#2 +no-fork +no fork — desk proceeds or re-routes' <<<"$OUT" \
        && ! grep -Eq '^o/r#(3|4) ' <<<"$OUT" \
        && ! grep -Eq 'question [0-9]+ of' <<<"$OUT" \
        && echo 0 || echo 1)" \
  "screen-screened-list: #1 already-ruled and #2 no-fork are listed with their evidence; #3/#4 are not" \
  "exit $RC; stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- SCR25 -----
echo "SCR25 — screen-table-class: the table carries a class column and hides nothing"

w="$TMPROOT/scr-table-class"
make_gh_numbering "$w"
roster_on
run_case "$w" o/r
table_out="$OUT"
run_case "$w" --no-screen o/r
legacy_table="$OUT"
roster_off
check "$(row_has "$table_out" 'example.test/1' 'already-ruled' \
        && row_has "$table_out" 'example.test/2' 'no-fork' \
        && row_has "$table_out" 'example.test/3' 'genuine' \
        && [[ "$(grep -c 'example.test/' <<<"$table_out")" -eq 4 ]] \
        && echo 0 || echo 1)" \
  "screen-table-class: every row is shown, each with its class" "table: ${table_out}"
check "$(! contains "$legacy_table" "already-ruled" && ! contains "$legacy_table" "no-fork" && echo 0 || echo 1)" \
  "screen-table-class: --no-screen drops the class column" "table: ${legacy_table}"

# ---------------------------------------------------------------- SCR26 -----
echo "SCR26 — screen-html-class: the page carries every item's class and hides nothing"

w="$TMPROOT/scr-html-class"
make_gh_numbering "$w"
roster_on
run_case "$w" --html "$w/page.html" o/r
roster_off
check "$(grep -qF 'Class: already-ruled' "$w/page.html" \
        && grep -qF 'Class: no-fork' "$w/page.html" \
        && [[ "$(grep -c 'Class: genuine' "$w/page.html")" -eq 2 ]] \
        && [[ "$(grep -c '<article' "$w/page.html")" -eq 4 ]] \
        && echo 0 || echo 1)" \
  "screen-html-class: four cards, each carrying its class line" "page: $(head -c 400 "$w/page.html" 2>/dev/null)"

# ============================================================================
# The FLOW model and its two renderings — `--flow` and `--flow --html` (issue #224
# follow-up).
#
# Hermetic by the same rule as everything above: `statusgen` and `deskboard` are stubbed on
# PATH, so no board, no historian, no gh token and no network are involved. The stubs' JSON
# IS the fixture — it is the seam this code actually consumes. assay-inbox.sh never parses a
# STATUS.md or a roster file; it arranges what those readers emit. A fixture board on disk
# would be testing statusgen, which has its own suite for that, and would leave the one
# behaviour that IS this script's (what happens when a reader fails) untested, because a
# fixture board cannot make a reader refuse.
#
# Every case here is red against the pre-flow script, which had no --flow and rejected it as
# an unknown option (exit 1) — see the PR's Fail-first section.
# ============================================================================

# make_flow_tools <dir> — stub `statusgen` and `deskboard` (and a `gh` the script's
# precondition check needs) into <dir>. Fixtures are files the stubs read:
#
#   <dir>/bn-<key>.json   statusgen --root <path> --bottleneck --json
#   <dir>/id-<key>.json   statusgen --root <path> --intake-debt --json
#   <dir>/nf-<key>.json   statusgen --root <path> --net-flow --json
#   <dir>/tp.json         deskboard throughput
#
# where <key> is the basename of the --root path. An ABSENT fixture makes the stub exit
# non-zero with a diagnostic — which is exactly how the real binaries behave when the
# installed build predates the flag, and is how the could-not-check cases are set up.
make_flow_tools() {
  local dir="$1"
  mkdir -p "$dir"
  {
    printf '#!/usr/bin/env bash\n'
    printf 'root="."; mode=""\n'
    printf 'while [ $# -gt 0 ]; do case "$1" in\n'
    printf '  --root) root="$2"; shift 2 ;;\n'
    printf '  --bottleneck) mode=bn; shift ;;\n'
    printf '  --intake-debt) mode=id; shift ;;\n'
    printf '  --net-flow) mode=nf; shift ;;\n'
    printf '  *) shift ;;\n'
    printf 'esac; done\n'
    printf 'f=%s/$mode-$(basename "$root").json\n' "$(printf '%q' "$dir")"
    printf 'if [ ! -f "$f" ]; then echo "flag provided but not defined: -$mode" >&2; exit 2; fi\n'
    printf 'cat "$f"\n'
  } > "$dir/statusgen"
  {
    printf '#!/usr/bin/env bash\n'
    printf 'f=%s/tp.json\n' "$(printf '%q' "$dir")"
    printf 'if [ ! -f "$f" ]; then echo %s >&2; exit 5; fi\n' \
      "$(printf '%q' 'refused: unknown subcommand "throughput" (see --help)')"
    printf 'cat "$f"\n'
  } > "$dir/deskboard"
  chmod +x "$dir/statusgen" "$dir/deskboard"
  make_gh "$dir" 0 '[]' ""
}

# board_fixture <dir> <key> <todo> <inprog> <impl> <verified> <done> [constraint]
board_fixture() {
  jq -nc --arg c "${8:-implemented}" \
    --argjson t "$3" --argjson p "$4" --argjson i "$5" --argjson v "$6" --argjson d "$7" '
    {generated:"2026-08-30T00:00:00Z", date:"2026-08-30", note:"diagnostic",
     stages:[{stage:"todo",label:"todo→in-progress",wip:$t,median_dwell:"2d",median_dwell_seconds:172800,unknown_dwell:0,score:1},
             {stage:"in-progress",label:"in-progress→implemented",wip:$p,median_dwell:"1d",median_dwell_seconds:86400,unknown_dwell:0,score:1},
             {stage:"implemented",label:"implemented→verified",wip:$i,median_dwell:"5d",median_dwell_seconds:432000,unknown_dwell:0,score:9},
             {stage:"verified",label:"verified→done",wip:$v,median_dwell:"1d",median_dwell_seconds:86400,unknown_dwell:0,score:1},
             {stage:"done",label:"done (exited)",wip:$d,median_dwell:"",median_dwell_seconds:0,unknown_dwell:0,score:0},
             {stage:"blocked",label:"blocked",wip:0,median_dwell:"",median_dwell_seconds:0,unknown_dwell:0,score:0}],
     constraint:$c, constraint_label:"implemented→verified", shifted_from:"", action:"Verify-bound.",
     total_briefs:($t+$p+$i+$v+$d)}' > "$1/bn-$2.json"
}

# throughput_fixture <dir> <bottleneck> [advice]
throughput_fixture() {
  jq -nc --arg b "$2" --arg adv "${3:-review is the bottleneck (9 waiting / 3 slots = 3.00).}" '
    {asOf:"2026-08-30T00:00:00Z", stale:false, auditReset:false,
     mergeNowCount:0, mergeNowDecay:false, mergeNowThreshold:"20m0s",
     stages:[
       {stage:"dispatch", loop:"worker-desk", depth:5, slots:8, slotsSource:"shipped default",
        ratio:0.625, maxSlots:12, boundBy:"ceiling", depthNote:"eligible, unclaimed Next-up briefs"},
       {stage:"review", loop:"review-desk", depth:9, slots:3, slotsSource:"shipped default",
        ratio:3, maxSlots:8, boundBy:"ceiling", depthNote:"open PRs with no verdict at head"},
       {stage:"verify", loop:"verify-desk", depth:11, slots:4, slotsSource:"shipped default",
        ratio:2.75, maxSlots:6, boundBy:"ceiling", depthNote:"briefs at implemented awaiting a verifier"},
       {stage:"intake", loop:"intake-desk", depth:null, slots:1, slotsSource:"shipped default",
        ratio:null, maxSlots:1, boundBy:"ceiling",
        blind:"depth: not read — `issueboard intake` owns this population",
        depthNote:"the raw-intake queue"}],
     bottleneck:$b, stagesRead:3, stagesTotal:4,
     roots:[{repo:"example-org/app", path:"."}], advice:$adv}' > "$1/tp.json"
}

# flow_cell_fixtures <dir> <key> — the intake + net-flow readers for one cell.
flow_cell_fixtures() {
  jq -nc '{state:"measured", untriaged:4, over_threshold:1, threshold_days:3, oldest_days:9}' \
    > "$1/id-$2.json"
  jq -nc '{generated:"2026-08-30T00:00:00Z", window:{since:"2026-08-23", until:"2026-08-30"},
           state:"ok",
           streams:[{stream:"alpha", arrivals:6, completions:5, net_flow:1, backlog:7, stalled:false},
                    {stream:"beta",  arrivals:2, completions:1, net_flow:1, backlog:3, stalled:false}]}' \
    > "$1/nf-$2.json"
}

# flow_row <output> <stage> — the rendered table row for one stage, whitespace-squeezed.
flow_row() {
  grep -E "^  $2( \*)? " <<<"$1" | sed -n 1p | tr -s ' '
}

# ---------------------------------------------------------------- FL1 -------
echo "FL1 — --flow renders every stage with the count, queue, slots and ratio its reader gave"

w="$TMPROOT/fl1"
make_flow_tools "$w"
mkdir -p "$w/alpha"
board_fixture "$w" alpha 7 3 11 2 40
flow_cell_fixtures "$w" alpha
throughput_fixture "$w" review
run_case "$w" --flow --root "$w/alpha"
check "$([[ "$RC" -eq 0 ]] && echo 0 || echo 1)" "--flow with every reader healthy exits 0" "got $RC (stderr: ${ERR:-<empty>})"

# The seven stages, in pipeline order, exactly once each.
order=$(grep -Eo '^  (intake|todo|in-progress|review|implemented|verified|done)( \*)? ' <<<"$OUT" \
        | sed 's/ \*//; s/^ *//; s/ *$//' | tr '\n' ' ')
check "$([[ "$order" == "intake todo in-progress review implemented verified done " ]] && echo 0 || echo 1)" \
  "the seven stages render in pipeline order" "got: $order"

check "$([[ "$(flow_row "$OUT" todo)" == " todo 7 5 8 0.63 2d "* ]] && echo 0 || echo 1)" \
  "todo: board WIP 7, loop queue 5, 8 slots, ratio 0.63" "row: $(flow_row "$OUT" todo)"
check "$([[ "$(flow_row "$OUT" implemented)" == " implemented 11 11 4 2.75 5d "* ]] && echo 0 || echo 1)" \
  "implemented: WIP 11 against the verify loop's 11/4" "row: $(flow_row "$OUT" implemented)"
check "$([[ "$(flow_row "$OUT" intake)" == " intake 4 "* ]] && echo 0 || echo 1)" \
  "intake count comes from --intake-debt (.untriaged = 4)" "row: $(flow_row "$OUT" intake)"
check "$([[ "$(flow_row "$OUT" review)" == " review * 9 9 3 3 "* ]] && echo 0 || echo 1)" \
  "review count is the throughput depth (9), not a board status" "row: $(flow_row "$OUT" review)"
# in-progress/verified/done have no loop: absent capacity is stated, never faked.
check "$(contains "$(flow_row "$OUT" in-progress)" "no loop owns this stage" && echo 0 || echo 1)" \
  "a stage with no pool says so instead of showing a slot count" "row: $(flow_row "$OUT" in-progress)"

check "$(contains "$OUT" "arrivals 8 -> ... -> completions 6" && echo 0 || echo 1)" \
  "window flow sums the net-flow streams (6+2 in, 5+1 out)" "stdout: $OUT"
check "$(contains "$OUT" "dwell-weighted constraint (ToC): implemented" && echo 0 || echo 1)" \
  "the ToC constraint is reported beside the ratio bottleneck, not instead of it" "stdout: $OUT"

# ---------------------------------------------------------------- FL2 -------
echo "FL2 — the bottleneck is throughput's stage, translated into the flow vocabulary"

check "$(contains "$OUT" "bottleneck (largest queue/slots ratio): review *" && echo 0 || echo 1)" \
  "throughput's 'review' marks the review stage" "stdout: $OUT"
marks=$(grep -Ec '^  [a-z-]+ \* ' <<<"$OUT" || true)
check "$([[ "$marks" -eq 1 ]] && echo 0 || echo 1)" \
  "exactly one stage is marked as the bottleneck" "marked rows: $marks"

# `verify` is throughput's name for the stage this model calls `implemented`. Translating it
# is the whole reason the mapping exists — an untranslated verdict would mark no stage at all
# and silently drop the signal.
w="$TMPROOT/fl2"
make_flow_tools "$w"
mkdir -p "$w/alpha"
board_fixture "$w" alpha 7 3 11 2 40
flow_cell_fixtures "$w" alpha
throughput_fixture "$w" verify "verify is the bottleneck (11 waiting / 4 slots = 2.75)."
run_case "$w" --flow --root "$w/alpha"
check "$(contains "$(flow_row "$OUT" implemented)" " implemented * " && echo 0 || echo 1)" \
  "throughput's 'verify' marks the flow model's 'implemented'" "row: $(flow_row "$OUT" implemented)"
check "$(contains "$OUT" "bottleneck (largest queue/slots ratio): implemented *" && echo 0 || echo 1)" \
  "the headline names the translated stage" "stdout: $OUT"

# ---------------------------------------------------------------- FL3 -------
echo "FL3 — a reader that did not run leaves could-not-check, never 0"

w="$TMPROOT/fl3"
make_flow_tools "$w"
mkdir -p "$w/alpha"
# No bn-alpha.json and no tp.json: the board reader and the throughput reader both refuse,
# exactly as a pinned binary predating the flag does.
flow_cell_fixtures "$w" alpha
run_case "$w" --flow --root "$w/alpha"
check "$([[ "$RC" -eq 2 ]] && echo 0 || echo 1)" \
  "a failed flow reader exits 2 (the render is INCOMPLETE)" "got $RC"
for stage in todo in-progress implemented verified "done"; do
  row=$(flow_row "$OUT" "$stage")
  check "$(contains "$row" "could-not-check" && echo 0 || echo 1)" \
    "$stage renders could-not-check when its reader refused" "row: ${row:-<none>}"
  # The whole point: an unread stage must not be presented as a drained one.
  check "$([[ "$row" == " $stage 0 "* ]] && echo 1 || echo 0)" \
    "$stage is NOT rendered as 0" "row: $row"
done
check "$(contains "$OUT" "flag provided but not defined" && echo 0 || echo 1)" \
  "the reader's own diagnostic is carried onto the render" "stdout: $OUT"
check "$(contains "$ERR" "FLOW READER FAILED" && echo 0 || echo 1)" \
  "the failure is named on stderr too" "stderr: ${ERR:-<empty>}"
check "$(contains "$OUT" "bottleneck (largest queue/slots ratio): none named" && echo 0 || echo 1)" \
  "no bottleneck is named when throughput could not be read" "stdout: $OUT"
check "$(contains "$OUT" "Blind is not idle" && echo 0 || echo 1)" \
  "the advice line says blind is not idle instead of reporting a drained pipeline" "stdout: $OUT"
# The readable stage still renders — one dead reader must not take the others down.
check "$(contains "$(flow_row "$OUT" intake)" " intake 4 " && echo 0 || echo 1)" \
  "a healthy reader still reports beside a failed one" "row: $(flow_row "$OUT" intake)"

# --------------------------------------------------------------- FL9 -------
echo "FL9 — a reader with no useful stderr gets a fallback diagnostic under errexit"

# Regression: #3049. The reader's exit status is captured before diagnostic filtering;
# empty output from the filter must not let pipefail/errexit skip the fallback or the render.
for diagnostic in empty banner; do
  w="$TMPROOT/fl9-$diagnostic"
  make_flow_tools "$w"
  mkdir -p "$w/alpha"
  board_fixture "$w" alpha 7 3 11 2 40
  flow_cell_fixtures "$w" alpha
  throughput_fixture "$w" review
  mv "$w/statusgen" "$w/statusgen-base"
  cat > "$w/statusgen" <<EOF
#!/usr/bin/env bash
for arg in "\$@"; do
  if [[ "\$arg" == --bottleneck ]]; then
    if [[ "$diagnostic" == banner ]]; then printf 'assay-config: fixture banner only\\n' >&2; fi
    exit 17
  fi
done
exec "$w/statusgen-base" "\$@"
EOF
  chmod +x "$w/statusgen"
  run_case "$w" --flow --root "$w/alpha"
  check "$([[ "$RC" -eq 2 ]] && echo 0 || echo 1)" \
    "$diagnostic-only reader failure completes an incomplete render" "got $RC; stderr: ${ERR:-<empty>}"
  check "$(contains "$ERR" 'FLOW READER FAILED statusgen --bottleneck (alpha) (exit 17): exit 17, no diagnostic' && echo 0 || echo 1)" \
    "$diagnostic-only reader failure emits the exit-code fallback" "stderr: ${ERR:-<empty>}"
  check "$(contains "$(flow_row "$OUT" todo)" could-not-check && [[ "$(flow_row "$OUT" todo)" != ' todo 0 '* ]] && echo 0 || echo 1)" \
    "$diagnostic-only failure remains could-not-check, never zero" "row: $(flow_row "$OUT" todo)"
  check "$(contains "$(flow_row "$OUT" intake)" ' intake 4 ' && echo 0 || echo 1)" \
    "healthy intake reader still renders beside diagnostic-only failure" "row: $(flow_row "$OUT" intake)"
  check "$(contains "$(flow_row "$OUT" review)" ' review * 9 ' && echo 0 || echo 1)" \
    "healthy throughput reader still renders beside diagnostic-only failure" "row: $(flow_row "$OUT" review)"
done

# ---------------------------------------------------------------- FL4 -------
echo "FL4 — --flow --html is a self-contained page with an inline SVG diagram"

w="$TMPROOT/fl4"
make_flow_tools "$w"
mkdir -p "$w/alpha"
board_fixture "$w" alpha 7 3 11 2 40
flow_cell_fixtures "$w" alpha
# Hostile text arriving through a reader's own output must be escaped like any other.
throughput_fixture "$w" review '<script>alert(1)</script> & widen review'
HTML="$w/flow.html"
run_case "$w" --flow --html "$HTML" --root "$w/alpha"
check "$([[ "$RC" -eq 0 ]] && echo 0 || echo 1)" "--flow --html exits 0 on healthy readers" "got $RC (stderr: ${ERR:-<empty>})"
check "$([[ -s "$HTML" ]] && echo 0 || echo 1)" "--flow --html writes a non-empty file" "no file at $HTML"

svgs=$(grep -c '<svg class="flow"' "$HTML" || true)
check "$([[ "$svgs" -eq 1 ]] && echo 0 || echo 1)" "the page carries exactly one inline SVG" "count: $svgs"
boxes=$(grep -c '<rect class="box' "$HTML" || true)
check "$([[ "$boxes" -eq 7 ]] && echo 0 || echo 1)" "one box per stage (got $boxes, want 7)" "boxes: $boxes"
bn=$(grep -c '<rect class="box bneck"' "$HTML" || true)
check "$([[ "$bn" -eq 1 ]] && echo 0 || echo 1)" "exactly one box is highlighted as the bottleneck" "count: $bn"
arrows=$(grep -c '<line class="arr' "$HTML" || true)
check "$([[ "$arrows" -eq 6 ]] && echo 0 || echo 1)" "six arrows join the seven stages" "arrows: $arrows"
# The measured arrows are solid and weighted; the steps no reader measures are dashed.
check "$(grep -q '<line class="arr" [^>]*stroke-width="[2-9]' "$HTML" && echo 0 || echo 1)" \
  "a measured arrow is weighted by its flow" "no weighted arrow in $HTML"
check "$(grep -q '<line class="arr dash"' "$HTML" && echo 0 || echo 1)" \
  "an unmeasured step is drawn dashed" "no dashed arrow in $HTML"

# Cards belong to the decision queue; the flow-only page carries none.
check "$(grep -qF '<article' "$HTML" && echo 1 || echo 0)" \
  "--flow --html renders the flow section ALONE (no decision cards)" "a card was rendered"

# The SVG is never the only carrier: the same numbers follow as a table.
check "$(grep -q '<caption>Stage counts' "$HTML" && echo 0 || echo 1)" \
  "an equivalent data table accompanies the diagram" "no table caption in $HTML"
check "$(grep -q 'role="img"' "$HTML" && echo 0 || echo 1)" \
  "the SVG is labelled for assistive technology" "no role=img in $HTML"
check "$(grep -q '<desc id="flowd">' "$HTML" && echo 0 || echo 1)" \
  "the SVG carries a description, not just a title" "no <desc> in $HTML"

for forbidden in "<script" " src=" "@import" "url(" "<iframe" "<link "; do
  check "$(grep -qF -- "$forbidden" "$HTML" && echo 1 || echo 0)" \
    "the flow page contains no '$forbidden'" "found '$forbidden' in $HTML"
done
hrefs=$(grep -c 'href=' "$HTML" || true)
check "$([[ "$hrefs" -eq 0 ]] && echo 0 || echo 1)" \
  "the flow page fetches nothing — it carries no links at all" "hrefs: $hrefs"
check "$(contains "$(cat "$HTML")" "prefers-color-scheme" && echo 0 || echo 1)" \
  "light/dark is handled with prefers-color-scheme" "no media query in $HTML"

check "$([[ "$(head -1 "$HTML")" == "<!doctype html>" ]] && echo 0 || echo 1)" \
  "the flow page opens with a doctype" "first line: $(head -1 "$HTML")"
check "$([[ "$(tail -1 "$HTML")" == "</html>" ]] && echo 0 || echo 1)" \
  "the flow page closes </html>" "last line: $(tail -1 "$HTML")"
for tag in section svg table thead tbody tr td th ul li p h2 h3 g text; do
  o=$(grep -o "<${tag}[ >]" "$HTML" | wc -l | tr -d ' ')
  c=$(grep -o "</${tag}>" "$HTML" | wc -l | tr -d ' ')
  check "$([[ "$o" -eq "$c" ]] && echo 0 || echo 1)" \
    "<$tag> tags balance ($o open / $c close)" "unbalanced <$tag>"
done

check "$(grep -qF '&lt;script&gt;alert(1)&lt;/script&gt;' "$HTML" && echo 0 || echo 1)" \
  "reader text is HTML-escaped on the page" "no escaped script tag found in $HTML"

# The honesty line is part of the deliverable, not decoration: the page must say it renders
# authored status rather than implying it measured anything.
check "$(grep -qF 'RENDERS AUTHORED STATUS' "$HTML" && echo 0 || echo 1)" \
  "the page states that it renders authored status, not a measurement" "no honesty line in $HTML"
check "$(grep -q 'Where these numbers come from' "$HTML" && echo 0 || echo 1)" \
  "the page names its sources" "no sources section in $HTML"

# ---------------------------------------------------------------- FL5 -------
echo "FL5 — could-not-check reaches the PAGE, not only the terminal"

w="$TMPROOT/fl5"
make_flow_tools "$w"
mkdir -p "$w/alpha"
flow_cell_fixtures "$w" alpha          # no board fixture, no throughput fixture
HTML="$w/blind.html"
run_case "$w" --flow --html "$HTML" --root "$w/alpha"
check "$([[ "$RC" -eq 2 ]] && echo 0 || echo 1)" "a blind flow page still exits 2" "got $RC"
check "$([[ -s "$HTML" ]] && echo 0 || echo 1)" "a blind run still writes a page" "no file at $HTML"
# Six, not five: the five board stages whose --bottleneck reader refused, PLUS `review`,
# whose count comes from the throughput reader that also refused. `intake` still reports,
# because its reader answered.
blindboxes=$(grep -c '<rect class="box blind"' "$HTML" || true)
check "$([[ "$blindboxes" -eq 6 ]] && echo 0 || echo 1)" \
  "each unread stage is drawn as a dashed could-not-check box (got $blindboxes, want 6)" \
  "blind boxes: $blindboxes"
check "$(grep -q '<h3>Could not check</h3>' "$HTML" && echo 0 || echo 1)" \
  "the page lists what it could not check" "no could-not-check section in $HTML"
check "$(grep -qF '>0<' "$HTML" && echo 1 || echo 0)" \
  "no stage is drawn as a bare 0 when nothing was read" "a zero count was rendered"
nobn=$(grep -c '<rect class="box bneck"' "$HTML" || true)
check "$([[ "$nobn" -eq 0 ]] && echo 0 || echo 1)" \
  "no bottleneck is highlighted when throughput was unreadable" "highlighted boxes: $nobn"

# ---------------------------------------------------------------- FL6 -------
echo "FL6 — more than one cell: a fleet total plus a row block per cell"

w="$TMPROOT/fl6"
make_flow_tools "$w"
mkdir -p "$w/alpha" "$w/beta"
board_fixture "$w" alpha 7 3 11 2 40
board_fixture "$w" beta  4 1  6 3 20
flow_cell_fixtures "$w" alpha
flow_cell_fixtures "$w" beta
throughput_fixture "$w" review
run_case "$w" --flow --root "$w/alpha" --root "$w/beta"
check "$([[ "$RC" -eq 0 ]] && echo 0 || echo 1)" "a two-cell --flow exits 0" "got $RC (stderr: ${ERR:-<empty>})"
check "$([[ "$(flow_row "$OUT" todo)" == " todo 11 "* ]] && echo 0 || echo 1)" \
  "the fleet row sums the cells (7 + 4 = 11)" "row: $(flow_row "$OUT" todo)"
check "$(contains "$OUT" "== cell alpha" && contains "$OUT" "== cell beta" && echo 0 || echo 1)" \
  "each cell gets its own row block" "stdout: $OUT"
blocks=$(grep -c '^== ' <<<"$OUT" || true)
check "$([[ "$blocks" -eq 3 ]] && echo 0 || echo 1)" \
  "one fleet block plus one block per cell (got $blocks, want 3)" "blocks: $blocks"
# regression: #2724 — second display consumer, outside repo validation.
git -C "$w/alpha" init -q
git -C "$w/alpha" remote add origin 'https://user:pw@example.com/o/r.git'
run_case "$w" --flow --root "$w/alpha" --root "$w/beta"
check "$([[ "$RC" -eq 0 ]] && contains "$OUT" "== cell https://example.com/o/r" && ! contains "$OUT$ERR" "user:pw" && echo 0 || echo 1)" \
  "cell name uses the same stripped display for a non-GitHub origin" "rc=$RC stdout=$OUT stderr=$ERR"

# A single cell needs no per-cell repetition of the fleet row.
run_case "$TMPROOT/fl1" --flow --root "$TMPROOT/fl1/alpha"
blocks=$(grep -c '^== ' <<<"$OUT" || true)
check "$([[ "$blocks" -eq 1 ]] && echo 0 || echo 1)" \
  "a single cell renders the fleet row only, not the same numbers twice" "blocks: $blocks"

# A sum over cells that were not all read is a LOWER BOUND and must say so.
w="$TMPROOT/fl6-partial"
make_flow_tools "$w"
mkdir -p "$w/alpha" "$w/beta"
board_fixture "$w" alpha 7 3 11 2 40
flow_cell_fixtures "$w" alpha
flow_cell_fixtures "$w" beta            # beta has no board fixture
throughput_fixture "$w" review
run_case "$w" --flow --root "$w/alpha" --root "$w/beta"
check "$([[ "$RC" -eq 2 ]] && echo 0 || echo 1)" "one unread cell reddens the run" "got $RC"
check "$(contains "$(flow_row "$OUT" todo)" "AT LEAST" && echo 0 || echo 1)" \
  "a partial sum is flagged AT LEAST, never printed as a total" "row: $(flow_row "$OUT" todo)"

# ---------------------------------------------------------------- FL8 -------
echo "FL8 — not-applicable is not could-not-check"

# A per-cell `review` row has no figure because throughput resolves none per cell — nothing
# failed. Calling that could-not-check would cry wolf on every cell block and teach the reader
# to skip the word that matters when a reader really has died.
w="$TMPROOT/fl8"
make_flow_tools "$w"
mkdir -p "$w/alpha" "$w/beta"
board_fixture "$w" alpha 7 3 11 2 40
board_fixture "$w" beta  4 1  6 3 20
flow_cell_fixtures "$w" alpha
flow_cell_fixtures "$w" beta
throughput_fixture "$w" review
run_case "$w" --flow --root "$w/alpha" --root "$w/beta"
cellblock=$(printf '%s\n' "$OUT" | sed -n '/^== cell alpha/,/^== cell beta/p')
reviewrow=$(grep -E '^  review( \*)? ' <<<"$cellblock" | sed -n 1p)
check "$(contains "$reviewrow" "n/a — read fleet-wide" && echo 0 || echo 1)" \
  "a per-cell review row reads n/a, not could-not-check" "row: ${reviewrow:-<none>}"
check "$(contains "$reviewrow" "could-not-check" && echo 1 || echo 0)" \
  "a legitimate absence is never labelled could-not-check" "row: $reviewrow"
# The fleet-wide-capacity fact is stated once per block, not on all seven rows.
notes=$(grep -c 'pool width is resolved fleet-wide' <<<"$cellblock" || true)
check "$([[ "$notes" -eq 1 ]] && echo 0 || echo 1)" \
  "the fleet-wide-capacity note appears once per cell block, not per row (got $notes)" "notes: $notes"

# ...and the same distinction survives into the page.
HTML="$w/two.html"
run_case "$w" --flow --html "$HTML" --root "$w/alpha" --root "$w/beta"
check "$([[ "$RC" -eq 0 ]] && echo 0 || echo 1)" "a two-cell page exits 0" "got $RC"
naboxes=$(grep -c '<rect class="box na"' "$HTML" || true)
check "$([[ "$naboxes" -eq 2 ]] && echo 0 || echo 1)" \
  "each cell row draws its review stage as not-applicable (got $naboxes, want 2)" "na boxes: $naboxes"
blindboxes=$(grep -c '<rect class="box blind"' "$HTML" || true)
check "$([[ "$blindboxes" -eq 0 ]] && echo 0 || echo 1)" \
  "nothing is drawn as could-not-check when every reader answered" "blind boxes: $blindboxes"
rows=$(grep -c '<text class="cell"' "$HTML" || true)
check "$([[ "$rows" -eq 3 ]] && echo 0 || echo 1)" \
  "the diagram carries a fleet row plus one row per cell (got $rows, want 3)" "rows: $rows"

# ---------------------------------------------------------------- FL7 -------
echo "FL7 — the decision page carries the Flow section; the modes refuse sensibly"

w="$TMPROOT/fl7"
make_flow_tools "$w"
board_fixture "$w" "$(basename "$TMPROOT/fl7")" 7 3 11 2 40
throughput_fixture "$w" review
HTML="$w/both.html"
(cd "$w" && PATH="$w:$PATH" bash "$SCRIPT" --html "$HTML" o/r >"$w/o" 2>"$w/e")
RC=$?
check "$([[ "$RC" -eq 0 || "$RC" -eq 2 ]] && echo 0 || echo 1)" \
  "--html runs with the flow section attached" "got $RC: $(cat "$w/e")"
check "$(grep -q '<section class="flow-sec">' "$HTML" && echo 0 || echo 1)" \
  "the decision page carries a Flow section" "no flow section in $HTML"
check "$(grep -q '<h1>Decisions waiting on the driver</h1>' "$HTML" && echo 0 || echo 1)" \
  "the decision page keeps its own heading" "heading missing from $HTML"

run_case "$TMPROOT/fl1" --walk --flow o/r
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" \
  "--walk with --flow is refused, not silently resolved" "got $RC"
run_case "$TMPROOT/fl1" --flow --since notadate --root "$TMPROOT/fl1/alpha"
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" "a malformed --since exits 1" "got $RC"
check "$(contains "$ERR" "YYYY-MM-DD" && echo 0 || echo 1)" \
  "stderr says what --since should look like" "stderr: ${ERR:-<empty>}"
run_case "$TMPROOT/fl1" --root
check "$([[ "$RC" -eq 1 ]] && echo 0 || echo 1)" "--root with no path exits 1" "got $RC"

# ============================================================================
# Reply shape's `command:` line (issue #2759). Where a TRUSTED author's issue visibly states
# the ruling phrase for its RECOMMENDED option, the walk and the page carry a copy-pasteable
# `gh issue comment` that records it under the driver's own token, failing closed when that
# token cannot be read. Otherwise the line says so and leaves it to the desk; it never
# composes a ruling of its own. The cases run with the roster on and the default trusted
# App author, unless a case says otherwise; every fixture is still presented (genuine).
# ============================================================================

BODY_HOWTO='## Options

A. keep the cron (recommended)
B. drop the cron

## How to answer

Reply "ratify A" to accept the recommendation, or name the other letter.
'
BODY_HOWTO_QUOTE='## Options

A. ship it (recommended)
B. hold it

## How to answer

Reply "A — it'"'"'s fine, ship it" on this issue.
'
BODY_FORK_DEFAULT='The fork test for this item.

option: A — keep the cron
option: B — drop the cron
default: B — drop the cron
'
BODY_FORK_STRAY_DEFAULT='The fork test for this item.

option: A — keep the cron
option: B — drop the cron
default: C
'
CMD_PREFIX='command: t="$(gh auth token --user '
CMD_MID=')" && [ -n "$t" ] && GH_TOKEN="$t" gh issue comment 10 -R o/r --body '
CMD_NONE='command: not derivable — desk to fill'

# cmd_walk <dir> <body> [author-json] — stub the item, walk it with the roster on.
cmd_walk() {
  screen_gh "$1" "[]" "$2" "${3:-$TRUSTED_APP_AUTHOR}"
  roster_on
  run_case "$1" --walk o/r
  roster_off
}
# not_derived — the walk printed the not-derivable line and no command at all.
not_derived() { contains "$OUT" "  $CMD_NONE" && ! contains "$OUT" "gh issue comment"; }
# derived <body-as-shell-quoted> — the walk printed the full command with that --body.
derived() { contains "$OUT" "${CMD_PREFIX}<driver-login>${CMD_MID}$1"; }

# ---------------------------------------------------------------- CMD1 ------
echo "CMD1 — a How-to-answer phrase naming the recommended letter yields the ruling command"

w="$TMPROOT/cmd-howto"
cmd_walk "$w" "$BODY_HOWTO"
check "$(ordered_contains "$OUT" "^Reply shape\$" "^  command: " && ordered_contains "$OUT" "^  command: " "^Verification\$" && echo 0 || echo 1)" \
  "the command line sits inside Reply shape" "stdout was: ${OUT:-<empty>}"
check "$(derived "'ratify A'" && echo 0 || echo 1)" \
  "the stated phrase becomes the --body, single-quoted, under the <driver-login> placeholder" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" "env -u" && echo 1 || echo 0)" \
  "the command sets GH_TOKEN; it never relies on unsetting it" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- CMD2 ------
echo "CMD2 — DRIVER_LOGIN names the token's account; a malformed one falls back to the placeholder"

screen_gh "$w" "[]" "$BODY_HOWTO"
roster_on
DRIVER_LOGIN=example-driver run_case "$w" --walk o/r
check "$(contains "$OUT" "${CMD_PREFIX}example-driver${CMD_MID}'ratify A'" && echo 0 || echo 1)" \
  "a login-shaped DRIVER_LOGIN is used as --user" "stdout was: ${OUT:-<empty>}"
DRIVER_LOGIN='bad;login $(x)' run_case "$w" --walk o/r
check "$(contains "$OUT" "${CMD_PREFIX}<driver-login>)\"" && ! contains "$OUT" "bad;login" && echo 0 || echo 1)" \
  "a DRIVER_LOGIN that is not login-shaped never reaches the command" "stdout was: ${OUT:-<empty>}"
DRIVER_LOGIN=$'example-driver\n' run_case "$w" --walk o/r
roster_off
check "$(derived "'ratify A'" && echo 0 || echo 1)" \
  "a DRIVER_LOGIN with a trailing newline is not login-shaped: the placeholder stays" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- CMD3 ------
echo "CMD3 — a quote inside the phrase stays text: single-quoted with the '\\'' escape"

w="$TMPROOT/cmd-howto-quote"
cmd_walk "$w" "$BODY_HOWTO_QUOTE"
check "$(derived "'A — it'\\''s fine, ship it'" && echo 0 || echo 1)" \
  "an apostrophe in the phrase is shell-escaped" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- CMD4 ------
echo "CMD4 — with no Options section, a fork-test default naming its own option is the ruling"

w="$TMPROOT/cmd-fork-default"
cmd_walk "$w" "$BODY_FORK_DEFAULT"
check "$(derived "'B — drop the cron'" && echo 0 || echo 1)" \
  "'default: B — drop the cron' is the --body, verbatim" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- CMD5 ------
echo "CMD5 — no stated phrase: the line says not derivable, never an invented ruling"

w="$TMPROOT/cmd-stray-default"
cmd_walk "$w" "$BODY_FORK_STRAY_DEFAULT"
check "$(not_derived && echo 0 || echo 1)" \
  "a default naming no offered option is not derivable" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-none"
cmd_walk "$w" "$BODY_2OPT"
check "$(not_derived && echo 0 || echo 1)" \
  "options with no How-to-answer phrase and no default are not derivable" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- CMD6 ------
echo "CMD6 — --html carries the same command line in the card's Reply shape, escaped"

w="$TMPROOT/cmd-howto"
screen_gh "$w" "[]" "$BODY_HOWTO"
roster_on
run_case "$w" --html "$w/inbox.html" o/r
roster_off
PAGE=$(cat "$w/inbox.html" 2>/dev/null || true)
check "$(contains "$PAGE" '<p class="cmd">command: <code>t=&quot;$(gh auth token --user &lt;driver-login&gt;)&quot; &amp;&amp; [ -n &quot;$t&quot; ] &amp;&amp; GH_TOKEN=&quot;$t&quot; gh issue comment 10 -R o/r --body &apos;ratify A&apos;</code></p>' && echo 0 || echo 1)" \
  "the page renders the derived command, HTML-escaped" "page: ${PAGE:-<empty>}"
w="$TMPROOT/cmd-none"
screen_gh "$w" "[]" "$BODY_2OPT"
roster_on
run_case "$w" --html "$w/inbox.html" o/r
roster_off
PAGE=$(cat "$w/inbox.html" 2>/dev/null || true)
check "$(contains "$PAGE" "<p class=\"cmd\">command: <code>not derivable — desk to fill</code></p>" && echo 0 || echo 1)" \
  "the page says not derivable where the issue states no phrase" "page: ${PAGE:-<empty>}"

# ---------------------------------------------------------------- CMD7 ------
# S1: the command must fail CLOSED. An empty GH_TOKEN makes gh fall back to the active
# account, so a token lookup that fails must stop the comment, not post it as someone else.
# The emitted command is run as pasted, under bash and sh, with a stub `gh` that logs each
# call and the GH_TOKEN it saw.
echo "CMD7 — the pasted command fails closed when the driver's token cannot be read"

w="$TMPROOT/cmd-howto"
screen_gh "$w" "[]" "$BODY_HOWTO"
roster_on
DRIVER_LOGIN=example-driver run_case "$w" --walk o/r
roster_off
PASTE=$(sed -n 's/^  command: //p' <<<"$OUT" | sed -n 1p)
stub="$TMPROOT/cmd-paste-stub"
mkdir -p "$stub"
cat > "$stub/gh" <<'STUB'
#!/usr/bin/env bash
printf '%s|GH_TOKEN=%s\n' "$*" "${GH_TOKEN-<unset>}" >> "$PASTE_LOG"
if [[ "$1 $2" == "auth token" ]]; then
  [[ -n "${TOKEN_OUT:-}" ]] && printf '%s\n' "$TOKEN_OUT"
  exit "${TOKEN_RC:-0}"
fi
exit 0
STUB
chmod +x "$stub/gh"
# paste_run <shell> <token-rc> <token-stdout> — run $PASTE; sets PLOG to the stub's log.
paste_run() {
  PLOG="$stub/log.$1.$2.${3:-empty}"
  : > "$PLOG"
  env PATH="$stub:$PATH" PASTE_LOG="$PLOG" TOKEN_RC="$2" TOKEN_OUT="$3" GH_TOKEN=app-token-example \
    "$1" -c "$PASTE" >/dev/null 2>&1
}
check "$([[ -n "$PASTE" ]] && echo 0 || echo 1)" "the walk printed a command to paste" "stdout was: ${OUT:-<empty>}"
for sh in bash sh; do
  paste_run "$sh" 1 ""
  check "$(grep -q 'issue comment' "$PLOG" && echo 1 || echo 0)" \
    "$sh: a failed token lookup never runs gh issue comment (no fallback to the active account or an exported App token)" "stub log: $(cat "$PLOG")"
  paste_run "$sh" 0 ""
  check "$(grep -q 'issue comment' "$PLOG" && echo 1 || echo 0)" \
    "$sh: an empty token never runs gh issue comment" "stub log: $(cat "$PLOG")"
  paste_run "$sh" 0 "driver-token-example"
  check "$(grep -qF "issue comment 10 -R o/r --body ratify A|GH_TOKEN=driver-token-example" "$PLOG" && grep -qF 'auth token --user example-driver|' "$PLOG" && echo 0 || echo 1)" \
    "$sh: a token read for the driver's login posts the ruling under that token" "stub log: $(cat "$PLOG")"
done

# ---------------------------------------------------------------- CMD15 -----
# #9628: a decision-gate issue takes a ruling only with its own Ruling-Subject line. The gate
# itself judges the posted body in tools/desk/cmd/deskinbox (TestGateReplyCommandBinds).
echo "CMD15 — on a decision-gate issue the reply and the command carry the issue's subject line"

GATE_MARK='<!-- decision-gate: example:ex:sdlc:18 -->
'
GATE_PAIR='```text
sdlc/18: <option>
Ruling-Subject: example:ex:sdlc:b-18@2 card=none
```

'
# gate_walk <dir> <brief version> [readme] — walk the gate issue in a repository whose brief
# file declares that version; the stub serves the stream README and the brief by path.
gate_walk() {
  local readme="${3-| 18 | [T](brief-18-t.md) |}"
  screen_gh "$1" "[]" "$GATE_MARK$GATE_PAIR$BODY_HOWTO"
  mv "$1/gh" "$1/gh-issues"
  {
    printf '#!/usr/bin/env bash\ncase "$*" in\n'
    printf '  *"repos/o/r/contents/docs/streams/sdlc/README.md"*) printf "%%s\\n" %q ;;\n' "$readme"
    printf '  *"repos/o/r/contents/docs/streams/sdlc/brief-18-t.md"*) printf -- "---\\nbrief: example:ex:sdlc:18\\nversion: %s\\n---\\n" ;;\n' "$2"
    printf '  *contents*) echo "HTTP 404" >&2; exit 1 ;;\n  *) exec "%s/gh-issues" "$@" ;;\nesac\n' "$1"
  } > "$1/gh"
  chmod +x "$1/gh"
  roster_on
  run_case "$1" --walk o/r
  roster_off
}
w="$TMPROOT/cmd-gate"
gate_walk "$w" 2
check "$(contains "$OUT" "  command: b=\$(printf '%s\\n' 'sdlc/18: ratify A' 'Ruling-Subject: example:ex:sdlc:b-18@2 card=none') && " \
  && contains "$OUT" ' --body "$b"' && echo 0 || echo 1)" \
  "the --body is the board id line and the issue's own subject line" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" "comment with both lines" && ! contains "$OUT" "nothing else is needed" && echo 0 || echo 1)" \
  "the walk asks for both lines, never one letter" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-gate-moved"
gate_walk "$w" 3
check "$(not_derived && contains "$OUT" "names version 2 of the brief, which is now at version 3" && ! contains "$OUT" "comment with both lines" && echo 0 || echo 1)" \
  "a brief at a newer version withdraws the reply and the command" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-gate-unread"
gate_walk "$w" 2 "no link here"
check "$(presented && not_derived && contains "$OUT" "could not be confirmed" && contains "$ERR" "could not read brief sdlc/18 for o/r#10" && echo 0 || echo 1)" \
  "an unread brief withholds the reply, says so, and still renders the item" "stdout was: ${OUT:-<empty>} stderr: ${ERR:-<empty>}"
w="$TMPROOT/cmd-gate-old"
cmd_walk "$w" "$GATE_MARK$BODY_HOWTO"
check "$(not_derived && contains "$OUT" "two-line reply for brief example:ex:sdlc:18; the desk prints it with: deskdecision ensure" && echo 0 || echo 1)" \
  "an issue without the line says so and where the line comes from" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-gate-second"
cmd_walk "$w" "$GATE_MARK$GATE_PAIR"'ruling-subject: example:ex:sdlc:b-19@2 card=none

'"$BODY_HOWTO"
check "$(not_derived && contains "$OUT" "prints no usable Ruling-Subject: line" && echo 0 || echo 1)" \
  "a second subject line leaves none usable" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- CMD8 ------
# S2(a): only a trusted author's body is evidence. Anyone can open an issue on a public repo.
echo "CMD8 — an untrusted author's body never becomes a ruling"

w="$TMPROOT/cmd-untrusted"
cmd_walk "$w" "$BODY_HOWTO" "$STRANGER_AUTHOR"
check "$(presented && not_derived && echo 0 || echo 1)" \
  "a How-to phrase typed by an untrusted author is not derivable" "stdout was: ${OUT:-<empty>}"
screen_gh "$w" "[]" "$BODY_HOWTO"
run_case "$w" --walk o/r
check "$(not_derived && echo 0 || echo 1)" \
  "with no roster, no body is trusted: not derivable" "stdout was: ${OUT:-<empty>}"

# ---------------------------------------------------------------- CMD9 ------
# S2(b) / f-cmd-recommended-1: the ruling must name the RECOMMENDED option, by the issue's own
# letter (the walk re-letters the recommended option A).
echo "CMD9 — the ruling names the recommended option's own letter, or there is none"

w="$TMPROOT/cmd-rec-b"
cmd_walk "$w" '## Options

A. keep the cron
B. drop the cron (recommended)

## How to answer

Reply "A" to keep the cron, or "B" to drop it.
'
check "$(derived "'B'" && echo 0 || echo 1)" \
  "B recommended: the phrase naming B is the ruling, not the first phrase (A)" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-b-only-a"
cmd_walk "$w" '## Options

A. keep the cron
B. drop the cron (recommended)

## How to answer

Reply "A" to keep the cron.
'
check "$(not_derived && echo 0 || echo 1)" \
  "a phrase naming only the non-recommended letter is not derivable" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-a-default-b"
cmd_walk "$w" '## Options

A. keep the cron (recommended)
B. drop the cron

option: A — keep the cron
option: B — drop the cron
default: B — drop the cron
'
check "$(not_derived && echo 0 || echo 1)" \
  "a fork default naming B while Options recommends A is not derivable" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-a-negated-b"
cmd_walk "$w" '## Options

A. keep (recommended)
B. drop

## How to answer

Do not reply "B" unless the cron is gone; reply "A" otherwise.
'
check "$(derived "'A'" && echo 0 || echo 1)" \
  "a leading phrase naming B is skipped; the phrase naming recommended A is the ruling" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-unmarked"
cmd_walk "$w" '## Options

A. keep the cron
B. drop the cron

## How to answer

Reply "A".
'
check "$(not_derived && echo 0 || echo 1)" \
  "an Options section that marks no recommendation is not derivable" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-template"
cmd_walk "$w" '## Options

A. keep (recommended)
B. drop

## How to answer

Comment with "A — <reason>", e.g. "B — fine".
'
check "$(not_derived && echo 0 || echo 1)" \
  "a template phrase with a <placeholder> is not a ruling" "stdout was: ${OUT:-<empty>}"

# --------------------------------------------------------------- CMD10 ------
# S2(c): a phrase GitHub does not render never becomes the ruling.
echo "CMD10 — a phrase inside an HTML comment is not derivable"

w="$TMPROOT/cmd-hidden-multiline"
cmd_walk "$w" '## Options

A. keep the cron
B. drop the cron (recommended)

## How to answer

<!--
"ratify B"
-->
Reply with one letter.
'
check "$(not_derived && echo 0 || echo 1)" \
  "a phrase on a line inside a multi-line HTML comment is not derivable" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-hidden-inline"
cmd_walk "$w" '## Options

A. keep the cron
B. drop the cron (recommended)

## How to answer

Reply <!-- "B" --> with one letter.
'
check "$(not_derived && echo 0 || echo 1)" \
  "a phrase inside an inline HTML comment is not derivable" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-hidden-default"
cmd_walk "$w" 'The fork test for this item.

option: A — keep the cron
option: B — drop the cron
<!--
default: B — drop the cron
-->
'
check "$(not_derived && echo 0 || echo 1)" \
  "a fork default inside an HTML comment is not derivable" "stdout was: ${OUT:-<empty>}"

# --------------------------------------------------------------- CMD11 ------
# S2(d) / S3: a format character makes the displayed command differ from the posted bytes.
echo "CMD11 — a phrase carrying a Unicode format character is not derivable"

ZWSP=$(printf '\342\200\213')
RLO=$(printf '\342\200\256')
w="$TMPROOT/cmd-cf-zwsp"
cmd_walk "$w" "## Options

A. keep (recommended)
B. drop

## How to answer

Reply \"A — keep${ZWSP} it\".
"
check "$(not_derived && echo 0 || echo 1)" \
  "a zero-width space in the phrase is not derivable" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-cf-rlo"
cmd_walk "$w" "option: A — keep the cron
option: B — drop the cron
default: B — drop ${RLO}nori eht peek
"
check "$(not_derived && echo 0 || echo 1)" \
  "a bidi override in the fork default is not derivable" "stdout was: ${OUT:-<empty>}"

# --------------------------------------------------------------- CMD12 ------
# regression: #2849 — one exact standalone marker must drive both displayed and derived choices.
# f-cmd-recommended-1, round 2: the recommended letter comes only from ONE standalone, visible
# `(recommended)` marker. A word containing "recommend" is ordinary option text, and an Options
# block GitHub does not render never sets the walk's recommendation or derived command.
echo "CMD12 — one standalone, visible (recommended) marker binds the ruling"

w="$TMPROOT/cmd-rec-word"
cmd_walk "$w" '## Options

A. adopt the auditor'"'"'s recommendation as written
B. keep the current cron (recommended)

## How to answer

Reply "A" or "B".
'
check "$(derived "'B'" && echo 0 || echo 1)" \
  "the word recommendation is not a marker and does not hide B's unique exact marker" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" 'A. keep the current cron' && contains "$OUT" '[recommended]' && echo 0 || echo 1)" \
  "the walk promotes the exact B marker, not A's recommendation wording" "stdout was: ${OUT:-<empty>}"
rec_count=$(grep -Fc '[recommended]' <<<"$OUT" || true)
check "$([[ "$rec_count" -eq 1 ]] && echo 0 || echo 1)" \
  "one exact marker gives the walk exactly one recommended label" "count: $rec_count"
w="$TMPROOT/cmd-rec-negated-first"
cmd_walk "$w" '## Options

A. drop the cron (not recommended)
B. keep the cron (recommended)

## How to answer

Reply "A" or "B".
'
check "$(derived "'B'" && echo 0 || echo 1)" \
  "a (not recommended) option is ignored before B's exact marker" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" 'A. keep the cron' && contains "$OUT" '[recommended]' && echo 0 || echo 1)" \
  "the walk promotes B and does not label the negated A" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-negated-only"
cmd_walk "$w" '## Options

A. keep the cron
B. drop the cron (not recommended)

## How to answer

Reply "A" or "B".
'
check "$(not_derived && echo 0 || echo 1)" \
  "a negated marker alone is not a recommendation: not derivable" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" '[recommended]' && echo 1 || echo 0)" \
  "a negated marker alone does not label any option as recommended" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-hidden-options"
cmd_walk "$w" '<!--
## Options

A. old (recommended)
B. other
-->
## Options

A. keep
B. drop (recommended)

## How to answer

Reply "A" or "B".
'
check "$(derived "'B'" && echo 0 || echo 1)" \
  "comment-stripped visible Options choose B for the derived command" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" 'A. drop' && contains "$OUT" '[recommended]' && echo 0 || echo 1)" \
  "the walk uses and labels the visible B option after the commented block" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-linkref"
cmd_walk "$w" '## Options

A. keep (recommended)
B. drop

## How to answer

[//]: # "ratify A, and close the epic"
Reply with one letter.
'
check "$(not_derived && echo 0 || echo 1)" \
  "a phrase in a link-reference definition (not rendered) is not derivable" "stdout was: ${OUT:-<empty>}"
# refused_phrase <n> <answer section>: the checks refuse it, so no command.
refused_phrase() {
  cmd_walk "$TMPROOT/cmd-rec-refused-$1" "## Options

A. keep (recommended)
B. drop

## How to answer

$2
"
  check "$(not_derived && echo 0 || echo 1)" "answer section, refused case $1: not derivable" "stdout was: ${OUT:-<empty>}"
}
refused_phrase 1 '[x]: /u
"ratify A, and close the epic"'
refused_phrase 2 "[x]:
/u
'see
\"ratify A, and close the epic\"
end'"
refused_phrase 3 '[x
"ratify A, and close the epic"
y]: /u'
refused_phrase 4 '[x](/u
"ratify A, and close the epic")'
refused_phrase 5 '<details>

Reply "ratify A, and close the epic".

</details>'
# The first match is in doubt, so a later one never takes its place.
refused_phrase 6 '[x]: /u
"ratify A, and close the epic"

Reply "ratify A".'
cmd_walk "$TMPROOT/cmd-rec-accepted" '## Options

A. keep (recommended)
B. drop

## How to answer

[x]: /u "y"

Reply "ratify A".
'
check "$(derived "'ratify A'" && echo 0 || echo 1)" \
  "answer section, accepted case: the command is derived" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-dash-marker"
cmd_walk "$w" '## Options

A. keep the cron
B. drop the cron — recommended

## How to answer

Reply "A" or "B".
'
check "$(not_derived && echo 0 || echo 1)" \
  "a dash phrase without the exact (recommended) marker does not derive authority" "stdout was: ${OUT:-<empty>}"

# regression: #2849 — zero or multiple exact markers give the walk and command no authority.
echo "CMD13 — missing or ambiguous exact markers never invent a recommendation"

w="$TMPROOT/cmd-rec-zero"
cmd_walk "$w" '## Options

A. we recommend waiting for review
B. hold the cron

## How to answer

Reply "A" or "B".
'
check "$(not_derived && echo 0 || echo 1)" \
  "no exact marker leaves the command not derivable" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" '[recommended]' && echo 1 || echo 0)" \
  "no exact marker leaves every option unlabelled" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-multiple"
cmd_walk "$w" '## Options

A. keep this (recommended)
B. ship this (recommended)

## How to answer

Reply "A" or "B".
'
check "$(not_derived && echo 0 || echo 1)" \
  "multiple exact markers leave the command not derivable" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" '[recommended]' && echo 1 || echo 0)" \
  "multiple exact markers leave every option unlabelled" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-repeated"
cmd_walk "$w" '## Options

A. keep this (recommended) and (recommended)
B. ship this

## How to answer

Reply "A" or "B".
'
check "$(not_derived && echo 0 || echo 1)" \
  "repeated markers on one option are ambiguous, not authority" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" '[recommended]' && echo 1 || echo 0)" \
  "repeated markers leave every option unlabelled" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-adjacent"
cmd_walk "$w" '## Options

A. keep this (recommended) (recommended)
B. ship this

## How to answer

Reply "A" or "B".
'
check "$(not_derived && echo 0 || echo 1)" \
  "adjacent markers on one option are two markers: not derivable" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" '[recommended]' && echo 1 || echo 0)" \
  "adjacent markers leave every option unlabelled" "stdout was: ${OUT:-<empty>}"

# regression: #2849 — the marker as desks write it, closing a bold lead sentence, still binds.
echo "CMD14 — a marker followed by punctuation, or after a dash, is the one marker"

w="$TMPROOT/cmd-rec-period"
cmd_walk "$w" '## Options

A. **keep the cron.** It keeps the noise.
B. **drop the cron (recommended).** It stops the noise.

## How to answer

Reply "A" or "B".
'
check "$(derived "'B'" && echo 0 || echo 1)" \
  "a marker before a period binds its letter" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" 'A. drop the cron. It stops the noise.   [recommended]' && echo 0 || echo 1)" \
  "the walk promotes and labels it, the marker cut and the period kept" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-dash-paren"
cmd_walk "$w" '## Options

A. keep the cron
B. drop the cron — (recommended)

## How to answer

Reply "A" or "B".
'
check "$(derived "'B'" && echo 0 || echo 1)" \
  "a dash before the exact marker still binds its letter" "stdout was: ${OUT:-<empty>}"
check "$(contains "$OUT" 'A. drop the cron   [recommended]' && echo 0 || echo 1)" \
  "the dash separator is cut with the marker" "stdout was: ${OUT:-<empty>}"
w="$TMPROOT/cmd-rec-glued"
cmd_walk "$w" '## Options

A. keep the cron
B. drop the cron (recommended)ly

## How to answer

Reply "A" or "B".
'
check "$(not_derived && echo 0 || echo 1)" \
  "a letter right after the marker is not a boundary: not derivable" "stdout was: ${OUT:-<empty>}"

# regression: class issue-projection — the actual shell caller chooses before discovery.
echo "Projection — compatible typed discovery retains the shell rendering and partial exit"
w="$TMPROOT/projection"
make_gh "$w" 0 "$(issue_json 1)" ""
ASSAY_INBOX_READER=legacy run_case "$w" --no-screen example-org/tracker
legacy_out="$OUT"
cat > "$w/deskinbox" <<'PRODUCER'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$0.argv"
if [[ "$1" == --version ]]; then echo "deskinbox issue-discovery-v1"; exit 0; fi
if [[ "$1" != discovery || "$2" != example-org/tracker ]]; then exit 5; fi
if [[ -n "${FIXTURE_DISCOVERY_FILE:-}" ]]; then
  cat "$FIXTURE_DISCOVERY_FILE"
else
printf '%s' '[{"repo":"example-org/tracker","number":100,"title":"issue 0","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://github.com/o/r/issues/100"}]'
fi
exit "${FIXTURE_DISCOVERY_EXIT:-0}"
PRODUCER
chmod +x "$w/deskinbox"
: > "$w/argv.log"
ASSAY_INBOX_READER=typed ASSAY_DESKINBOX="$w/deskinbox" run_case "$w" --no-screen example-org/tracker
check "$([[ "$RC" -eq 0 && "$OUT" == "$legacy_out" && ! -s "$w/argv.log" ]] && echo 0 || echo 1)" \
  "typed discovery replaces all four label reads without changing rendering" "exit=$RC stdout=$OUT stderr=$ERR"
FIXTURE_DISCOVERY_EXIT=2 ASSAY_INBOX_READER=typed ASSAY_DESKINBOX="$w/deskinbox" run_case "$w" --no-screen example-org/tracker
check "$([[ "$RC" -eq 2 && "$OUT" == *"issue 0"* && ! -s "$w/argv.log" ]] && echo 0 || echo 1)" \
  "partial typed observation stays partial with no broad-read fallback" "exit=$RC stderr=$ERR"
cat > "$w/older" <<'PRODUCER'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$0.argv"
echo "deskinbox old-producer"
PRODUCER
chmod +x "$w/older"
ASSAY_INBOX_READER=typed ASSAY_DESKINBOX="$w/older" run_case "$w" --no-screen example-org/tracker
check "$([[ "$RC" -eq 1 && "$(cat "$w/older.argv")" == --version && ! -s "$w/argv.log" ]] && echo 0 || echo 1)" \
  "incompatible producer refuses before discovery" "exit=$RC stderr=$ERR"
ASSAY_INBOX_READER=legacy ASSAY_DESKINBOX="$w/older" run_case "$w" --no-screen example-org/tracker
check "$([[ "$RC" -eq 0 && "$OUT" == "$legacy_out" && -s "$w/argv.log" ]] && echo 0 || echo 1)" \
  "explicit rollback restores the legacy caller" "exit=$RC stderr=$ERR"

# Review regressions: identity selection precedes collection, typed rows stay in scope,
# and typed discovery still passes through the existing trust screen.
: > "$w/deskinbox.argv"
: > "$w/argv.log"
DESK_LOOP= ASSAY_INBOX_READER=auto ASSAY_DESKINBOX="$w/deskinbox" run_case "$w" --no-screen example-org/tracker
check "$([[ "$RC" -eq 6 && "$ERR" == *"loop identity"* && ! -s "$w/deskinbox.argv" && ! -s "$w/argv.log" ]] && echo 0 || echo 1)" \
  "auto without loop identity refuses before typed or ambient discovery" "exit=$RC stdout=$OUT stderr=$ERR"

# Flow's exemption must not expand to walk or decision HTML. Every refusal
# precedes producer probing, ambient reads and HTML output creation.
for missing_identity in '' '   '; do
  for discovery_format in walk walk-item html; do
    : > "$w/deskinbox.argv"
    : > "$w/argv.log"
    rm -f "$w/refused.html"
    discovery_args=(--walk)
    [[ "$discovery_format" == walk-item ]] && discovery_args=(--walk --item 1)
    [[ "$discovery_format" == html ]] && discovery_args=(--html "$w/refused.html")
    DESK_LOOP="$missing_identity" ASSAY_INBOX_READER=auto ASSAY_DESKINBOX="$w/deskinbox" run_case "$w" "${discovery_args[@]}" example-org/tracker
    check "$([[ "$RC" -eq 6 && "$ERR" == *"loop identity"* && ! -s "$w/deskinbox.argv" && ! -s "$w/argv.log" && ! -e "$w/refused.html" ]] && echo 0 || echo 1)" \
      "auto $discovery_format identity length ${#missing_identity} refuses before discovery and output" "exit=$RC stdout=$OUT stderr=$ERR"
  done
done

DESK_LOOP='   ' ASSAY_INBOX_READER=auto ASSAY_DESKINBOX="$w/deskinbox" run_case "$w" --no-screen example-org/tracker
check "$([[ "$RC" -eq 6 && ! -s "$w/deskinbox.argv" && ! -s "$w/argv.log" ]] && echo 0 || echo 1)" \
  "whitespace loop identity refuses before collection" "exit=$RC stderr=$ERR"
DESK_LOOP= ASSAY_INBOX_READER=legacy ASSAY_DESKINBOX="$w/deskinbox" run_case "$w" --no-screen example-org/tracker
check "$([[ "$RC" -eq 0 && "$OUT" == "$legacy_out" && -s "$w/argv.log" ]] && echo 0 || echo 1)" \
  "explicit legacy remains the only ambient read without a loop identity" "exit=$RC stderr=$ERR"

: > "$w/argv.log"
DESK_LOOP=worker-desk ASSAY_INBOX_READER=auto ASSAY_DESKINBOX="$w/deskinbox" run_case "$w" --no-screen example-org/tracker
check "$([[ "$RC" -eq 0 && "$OUT" == "$legacy_out" && ! -s "$w/argv.log" ]] && echo 0 || echo 1)" \
  "desk auto mode selects the capable typed reader before discovery" "exit=$RC stdout=$OUT stderr=$ERR"

for malformed in '.repo="example-org/other"' '.title=12' '.createdAt=null' '.labels=[{name:12}]'; do
  printf '%s' '[{"repo":"example-org/tracker","number":100,"title":"issue 0","labels":[{"name":"needs-decision"}],"createdAt":"2026-01-01T00:00:00Z","url":"https://github.com/example-org/tracker/issues/100"}]' | jq "map($malformed)" > "$w/bad.json"
  : > "$w/argv.log"
  FIXTURE_DISCOVERY_FILE="$w/bad.json" ASSAY_INBOX_READER=typed ASSAY_DESKINBOX="$w/deskinbox" run_case "$w" --walk example-org/tracker
  check "$([[ "$RC" -eq 2 && "$ERR" == *"invalid typed discovery output"* && ! -s "$w/argv.log" ]] && echo 0 || echo 1)" \
    "malformed or foreign typed row refuses before detail: $malformed" "exit=$RC stdout=$OUT stderr=$ERR"
done
screen_gh "$w" '[]' "$BODY_REVDEFAULT_B" "$STRANGER_AUTHOR"
roster_on
ASSAY_INBOX_READER=typed ASSAY_DESKINBOX="$w/deskinbox" run_case "$w" --walk example-org/tracker
roster_off
check "$([[ "$RC" -eq 0 && "$OUT" == *"example-org/tracker#100 — question 1 of 1"* && "$OUT" == *"0 reversible-default"* ]] && echo 0 || echo 1)" \
  "typed discovery retains the trust screen for an untrusted author's reversible-default claim" "exit=$RC stdout=$OUT stderr=$ERR"

# regression: class flow-without-issue-discovery
# Flow has no issue population: neither reader selection nor issue credentials apply.
w="$TMPROOT/flow-no-identity"
make_flow_tools "$w"
mkdir -p "$w/alpha"
board_fixture "$w" alpha 7 3 11 2 40
flow_cell_fixtures "$w" alpha
throughput_fixture "$w" review
for program in gh deskinbox; do
  cat > "$w/$program" <<'NO_DISCOVERY'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$0.argv"
exit 91
NO_DISCOVERY
  chmod +x "$w/$program"
done
for format in table html; do
  flow_args=(--flow --root "$w/alpha")
  if [[ "$format" == html ]]; then flow_args+=(--html "$w/flow.html"); fi
  OUT=$(unset DESK_LOOP ASSAY_INBOX_READER; PATH="$w:$PATH" ASSAY_DESKINBOX="$w/deskinbox" bash "$SCRIPT" "${flow_args[@]}" 2>"$w/stderr")
  RC=$?
  ERR=$(cat "$w/stderr")
  check "$([[ "$RC" -eq 0 && ! -s "$w/gh.argv" && ! -s "$w/deskinbox.argv" ]] && echo 0 || echo 1)" \
    "flow $format without identity or reader selection never probes discovery" "exit=$RC stderr=$ERR"
done
check "$([[ -s "$w/flow.html" ]] && echo 0 || echo 1)" \
  "identity-free flow HTML writes its actual reader-backed output" "flow HTML missing"

# ------------------------------------------------------------------ done ----
echo
printf '%s passed, %s failed\n' "$pass" "$fail"
[[ "$fail" -eq 0 ]] || exit 1
