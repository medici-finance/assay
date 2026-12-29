#!/usr/bin/env bash
# Run each manifest-named behavior in its owning module, bounded and offline.
# Usage: check-floor.sh [manifest]   (default: MANIFEST.md beside this script)
# Every row's `go test` starts through floor-go.sh, which clears the caller's GIT_*
# variables and global git config first: the reused rows keep their own fixtures.
#
# The runner of the checks relies on this script. It excuses a run of it when each failed test in the output was
# refused a sandbox, and it reads nothing else. So any other failure has to stop the script before the refused
# rows are printed, or be printed as a failed test. TestTheFloorHidesNoOtherFailure in statusgen/runner plants
# each one beside a refused row.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/../../../.." && pwd)
manifest=${1:-$here/MANIFEST.md}
export KUBECONFIG=/dev/null
# A row that needs a sandbox of its own fails with the reason where none starts, instead of
# skipping itself: the runner of the checks knows the reason and answers "could not check".
export ASSAY_TEST_SANDBOX=required
rows=$(mktemp "${TMPDIR:-/tmp}/floor-rows.XXXXXX")
refused=$(mktemp "${TMPDIR:-/tmp}/floor-refused.XXXXXX")
trap 'rm -f "$rows" "$refused"' EXIT
awk -F '|' '
 /^## Dropped/ { exit }
 $2 ~ /^ #[0-9]+ $/ {
   pkg=$4; test=$5
   gsub(/^ +| +$/, "", pkg); gsub(/^ +| +$/, "", test)
   print pkg " " test
 }' "$manifest" > "$rows"
test -s "$rows"
# fail ends the run with a failed test of its own name. Beside a row that was refused a sandbox, a
# bare exit would leave that refusal as the only reason there is to read.
fail() { cat "$refused"; printf -- '--- FAIL: check-floor (0.00s)\n    check-floor.sh: %s\n' "$1"; exit 1; }
count=0 failed=0
while read -r pkg name; do
  case "$pkg" in
    *..*) fail "invalid owning package: $pkg" ;;
    tools/desk/*) module=tools/desk; package="./${pkg#tools/desk/}" ;;
    statusgen/) module=statusgen; package=. ;;
    statusgen/*) module=statusgen; package="./${pkg#statusgen/}" ;;
    *) fail "invalid owning package: $pkg" ;;
  esac
  test -d "$root/$pkg" || fail "invalid owning package: $pkg"
  # -run is anchored: a renamed/missing test cannot hide behind another match.
  # -v is retained so an empty selection is detected below.
  # -timeout 5m sits above the wrapped shell suites' own 4m budget (shellBudget in
  # shell_test.go), so a hung suite reports that deadline rather than a test-binary panic.
  out=$(mktemp "${TMPDIR:-/tmp}/floor-test.XXXXXX")
  if ! ( cd "$root/$module" && bash "$here/floor-go.sh" test -run "^${name}$" -count=1 -timeout 5m -v "$package" ) > "$out" 2>&1; then
    # Only a refused sandbox lets the other rows still say what they have to say. It is printed
    # last: whatever stands behind a failed test might be another reason why the run failed.
    # An output that was cut off would run into the next one.
    if grep -q -F -e "ASSAY_TEST_SANDBOX=required: " "$out" && [ "$(tail -n 1 "$out")" = FAIL ]; then cat "$out" >> "$refused"; rm -f "$out"; failed=1; continue; fi
    cat "$out"; rm -f "$out"; fail "$name failed"
  fi
  # A test can print a result too, so there may be only one, on a line of its own, and go's own end behind it.
  result=$(grep -F -e "--- PASS: $name (" -e "--- SKIP: $name (" -e "--- FAIL: $name (" "$out") || result=
  one="^--- PASS: $name \\([0-9.]+s\\)\$"
  end=$(tail -n 2 "$out")
  if ! [[ $result =~ $one && $end == PASS$'\n'"ok  "* ]]; then
    cat "$out"; rm -f "$out"; fail "no top-level PASS for $name"
  fi
  printf '%s\n' "$result"
  rm -f "$out"
  count=$((count + 1))
done < "$rows"
if [ "$failed" -ne 0 ]; then cat "$refused"; exit 1; fi
echo "seed passes=$count"
