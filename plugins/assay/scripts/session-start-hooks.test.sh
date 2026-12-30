#!/usr/bin/env bash
# session-start-hooks.test.sh — what each SessionStart hook sends, and to whom.
#
# Claude Code shows `systemMessage` to the person and puts
# `hookSpecificOutput.additionalContext` into the model's context. Sending the full text as
# `systemMessage` printed all ten rules on every start, clear and compact, and gave the model
# nothing (#7976). So: the notice is one short line, and the full text is in the other field.
#
# No network and no credential. Run:  bash plugins/assay/scripts/session-start-hooks.test.sh
set -uo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
HOOKS="$HERE/../hooks"
PAYLOAD="$HOOKS/resident-rules.payload.txt"
WORK=$(mktemp -d) || exit 1
trap 'rm -rf "$WORK"' EXIT

fails=0
check() { # <name> <command...>
  local name="$1"; shift
  if "$@" >/dev/null 2>&1; then echo "ok   $name"; else echo "FAIL $name"; fails=$((fails + 1)); fi
}

# one_line_notice FILE — systemMessage is a single non-empty line of at most 100 characters.
one_line_notice() {
  jq -e '.systemMessage | type == "string" and length > 0 and length <= 100 and (test("[\\n\\r]") | not)' "$1"
}
# context_event FILE — the full text is addressed to the SessionStart event.
context_event() {
  jq -e '.hookSpecificOutput | .hookEventName == "SessionStart" and (.additionalContext | length > 0)' "$1"
}

# --- resident rules ---------------------------------------------------------------------------
bash "$HOOKS/inject-resident-rules.sh" > "$WORK/rules.json"; rc=$?
check "rules: hook exits 0" test "$rc" -eq 0
check "rules: notice is one short line" one_line_notice "$WORK/rules.json"
check "rules: context is addressed to SessionStart" context_event "$WORK/rules.json"
jq -j '.hookSpecificOutput.additionalContext' "$WORK/rules.json" > "$WORK/rules.txt"
check "rules: context is the payload, byte for byte" cmp "$WORK/rules.txt" "$PAYLOAD"
tag=$(sed -nE '1s/.*\(assay plugin (v[^)]+)\).*/\1/p' "$PAYLOAD")
check "rules: payload names a release tag" test -n "$tag"
check "rules: notice starts with that release tag" \
  jq -e --arg t "$tag" '.systemMessage | startswith("Assay \($t): ")' "$WORK/rules.json"
want=$(grep -cE '^[0-9]+\. ' "$PAYLOAD")
check "rules: notice states the payload's rule count" \
  jq -e --arg n "$want" '.systemMessage | contains(": \($n) operating rules")' "$WORK/rules.json"

# A payload that lost its version tag must still deliver the rules, never exit 0 with no output.
mkdir "$WORK/untagged"
cp "$HOOKS/inject-resident-rules.sh" "$WORK/untagged/"
sed '1s/ (assay plugin v[^)]*)//' "$PAYLOAD" > "$WORK/untagged/resident-rules.payload.txt"
check "untagged: fixture has no tag" test "$(grep -c 'assay plugin v' "$WORK/untagged/resident-rules.payload.txt")" -eq 0
bash "$WORK/untagged/inject-resident-rules.sh" > "$WORK/untagged.json"
jq -j '.hookSpecificOutput.additionalContext' "$WORK/untagged.json" > "$WORK/untagged.txt"
check "untagged: context is still the whole payload" cmp "$WORK/untagged.txt" "$WORK/untagged/resident-rules.payload.txt"
check "untagged: notice says the version is unknown" \
  jq -e --arg n "$want" '.systemMessage == "Assay (version unknown): \($n) operating rules sent to this session."' "$WORK/untagged.json"

# --- board state ------------------------------------------------------------------------------
board() { # <disposition lines...> — run the board hook in a repo whose intake file holds them
  rm -rf "$WORK/repo"; mkdir -p "$WORK/repo/docs/streams"
  printf '%s\n' "$@" > "$WORK/repo/docs/streams/INTAKE.md"
  (cd "$WORK/repo" && bash "$HOOKS/inject-board-state.sh") > "$WORK/board.json"
}
board 'Disposition: new' 'Disposition: new — proposed'; rc=$?
check "board: hook exits 0" test "$rc" -eq 0
check "board: notice is one short line" one_line_notice "$WORK/board.json"
check "board: notice states the count" \
  jq -e '.systemMessage == "Assay: 2 intake entries untriaged."' "$WORK/board.json"
check "board: context is addressed to SessionStart" context_event "$WORK/board.json"
check "board: context keeps the full nudge" \
  jq -e '.hookSpecificOutput.additionalContext | startswith("ASSAY FRONT DOOR: 2 intake entries")' "$WORK/board.json"
board 'Disposition: new'
check "board: one entry reads as singular" \
  jq -e '.systemMessage == "Assay: 1 intake entry untriaged."' "$WORK/board.json"
board 'Disposition: routed'
check "board: silent when nothing is untriaged" test ! -s "$WORK/board.json"

[ "$fails" -eq 0 ] || { echo "$fails failed"; exit 1; }
echo "all passed"
