#!/usr/bin/env bash
# Run statusgen's whole test suite with the root package split into shards.
#
#   bash statusgen/test-sharded.sh [shards] [-- extra go test flags]
#
# The root package (package main) holds over a thousand top-level tests and
# runs close to go test's fixed 10-minute per-process timeout on CI. One
# process for the whole package means whichever test is running when the alarm
# fires takes the blame, with no test actually hung. This script keeps that
# timeout as it is and keeps every test: it runs the root package as `shards`
# separate `go test` processes (default 2), each with the default timeout,
# each selecting a disjoint set of top-level tests by exact name.
#
# The test list comes from `go test -list '^(Test|Fuzz|Example)'` on the commit
# under test, run with the same extra flags as the shards, so a build tag such
# as `-tags witnessflow` shapes the list exactly as it shapes each shard. The
# list fails closed: its last line must be go test's `ok` summary, and every
# other line must be a name made only of ASCII letters, digits and `_`. Any
# other line (a name with a non-ASCII letter, stray output) stops the script
# with exit 1 and is printed, so no listed test can fall out of every shard
# unseen; an empty list stops it the same way. Before anything runs, the list
# is also checked against the source: every `func TestX(t *testing.T)` in the
# root package's test files that the build selects (`go list`, given the
# `-tags` and `-race` flags passed here) must be on it, or the script exits 1
# naming each missing test. The split comes from .github/scripts/go-test-shard.py,
# which refuses unless the shards are pairwise disjoint, none is empty and
# their union equals the list. So every top-level test (and with it every
# subtest) runs exactly once, and a test added or removed by a change is
# partitioned like any other. The other packages of the module run in one
# ordinary `go test` call before the shards. The script counts the shards it
# ran and exits 1 unless that count equals `shards`.
#
# `shards` is a decimal integer from 1 to 9999; leading zeros are read as
# decimal (`02` is 2), and `0`, `00` and the like are refused with exit 2.
#
# Each shard's `-run` pattern is one argument. Linux refuses a single argument
# longer than 131071 bytes (MAX_ARG_STRLEN), and the patterns run about 59 KB
# per shard at the default 2 shards today, so the default stops working at
# roughly twice today's suite size. The script measures every pattern before
# running any test and, if one is over that limit, exits 1 saying so and
# naming a shard count to pass instead; it never truncates a pattern.
#
# Extra flags reach the other packages, the list and every shard. Flags that
# select tests or change the output format (-run, -list, -bench*, -json) would
# defeat the split and are refused.
#
# TEST_SHARDED_LIST_ONLY=1 stops after the list checks, the partition and the
# pattern-length check, prints each shard's test count, and says on stdout and
# stderr that no test was run. The variable must be unset, empty or exactly
# `1`; any other value is refused with exit 2.
#
# Exit: 0 every package and shard passed (or, list-only, the checks passed);
# 1 a test, build, list, partition or pattern-length check failed; 2 bad
# arguments. Every shard runs even after an earlier one fails, so one run
# reports all failures.
set -euo pipefail

module_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
splitter="$module_root/../.github/scripts/go-test-shard.py"
max_arg=131071

usage() {
  echo "test-sharded: usage: test-sharded.sh [shards] [-- go test flags]" >&2
  exit 2
}

list_only=0
case "${TEST_SHARDED_LIST_ONLY-}" in
  '') ;;
  1) list_only=1 ;;
  *)
    echo "test-sharded: TEST_SHARDED_LIST_ONLY must be unset, empty or 1, got '${TEST_SHARDED_LIST_ONLY}'" >&2
    exit 2
    ;;
esac

shards=2
if [ $# -gt 0 ] && [ "$1" != "--" ]; then
  shards="$1"
  shift
fi
if [ $# -gt 0 ]; then
  [ "$1" = "--" ] || usage
  shift
fi
# Parse as a decimal integer: `seq 1 00` yields nothing with GNU coreutils, so
# a string check alone would let `00` run no shard.
shards_arg="$shards"
case "$shards" in
  '' | *[!0-9]* | ?????*)
    echo "test-sharded: shards must be an integer from 1 to 9999, got '$shards_arg'" >&2
    exit 2
    ;;
esac
shards=$((10#$shards))
if [ "$shards" -lt 1 ]; then
  echo "test-sharded: shards must be an integer from 1 to 9999, got '$shards_arg'" >&2
  exit 2
fi

# Build-constraint flags, handed to `go list` for the source-side inventory.
build=()
args=("$@")
i=0
while [ "$i" -lt "${#args[@]}" ]; do
  a="${args[$i]}"
  case "$a" in
    -run | -run=* | --run | --run=* | -test.run* | --test.run* | \
      -list | -list=* | --list | --list=* | -test.list* | --test.list* | \
      -bench* | --bench* | -test.bench* | --test.bench* | -json | --json | -json=* | --json=*)
      echo "test-sharded: '$a' selects tests or changes the output format; the shards set their own selection" >&2
      exit 2
      ;;
    -tags | --tags)
      [ $((i + 1)) -lt "${#args[@]}" ] || usage
      build+=("$a" "${args[$((i + 1))]}")
      i=$((i + 1))
      ;;
    -tags=* | --tags=* | -race | --race | -race=* | --race=*)
      build+=("$a")
      ;;
  esac
  i=$((i + 1))
done

cd "$module_root"
root_pkg="$(go list .)"

tmp="$(mktemp -d "${TMPDIR:-/tmp}/statusgen-tests.XXXXXX")"
trap 'rm -rf -- "$tmp"' EXIT
list="$tmp/list"

# -list prints the matching top-level names, then an "ok" summary line. Keep
# the names and refuse anything else: a line that is dropped here would run in
# no shard.
if ! go test "$@" -list '^(Test|Fuzz|Example)' . > "$tmp/raw"; then
  echo "test-sharded: go test -list failed for $root_pkg" >&2
  exit 1
fi
last="$(tail -n 1 "$tmp/raw")"
case "$last" in
  ok[[:space:]]*) ;;
  *)
    echo "test-sharded: go test -list did not end with its ok summary line; last line: '$last'" >&2
    exit 1
    ;;
esac
sed '$d' "$tmp/raw" > "$list"
{ LC_ALL=C grep -vE '^(Test|Fuzz|Example)[A-Za-z0-9_]*$' "$list" || true; } > "$tmp/rejected"
if [ -s "$tmp/rejected" ]; then
  echo "test-sharded: $(wc -l < "$tmp/rejected" | tr -d ' ') go test -list lines are not plain ASCII test names, so no shard could select them by exact name:" >&2
  sed 's/^/  /' "$tmp/rejected" >&2
  exit 1
fi
if [ ! -s "$list" ]; then
  echo "test-sharded: go test -list found no tests in $root_pkg; refusing to report a pass with nothing run" >&2
  exit 1
fi
echo "test-sharded: $(wc -l < "$list" | tr -d ' ') top-level tests in $root_pkg over $shards shards"

# Source-side check: a Test function the build selects but the list lacks
# would run in no shard. Report each one and stop before running anything.
go list ${build[@]+"${build[@]}"} \
  -f '{{range .TestGoFiles}}{{.}}{{"\n"}}{{end}}{{range .XTestGoFiles}}{{.}}{{"\n"}}{{end}}' . > "$tmp/files"
: > "$tmp/declared"
while IFS= read -r f; do
  [ -n "$f" ] || continue
  { grep -hoE '^func Test([A-Z0-9_][A-Za-z0-9_]*)?\([A-Za-z_][A-Za-z0-9_]* \*testing\.T\)' -- "$f" || true; } |
    sed -E 's/^func (Test[A-Za-z0-9_]*)\(.*/\1/' >> "$tmp/declared"
done < "$tmp/files"
LC_ALL=C sort -u "$tmp/declared" > "$tmp/declared.sorted"
LC_ALL=C sort -u "$list" > "$tmp/list.sorted"
LC_ALL=C comm -23 "$tmp/declared.sorted" "$tmp/list.sorted" > "$tmp/missing"
if [ -s "$tmp/missing" ]; then
  echo "test-sharded: $(wc -l < "$tmp/missing" | tr -d ' ') Test functions the build selects are not in the go test -list inventory, so no shard would run them:" >&2
  sed 's/^/  /' "$tmp/missing" >&2
  exit 1
fi
echo "test-sharded: list check: all $(wc -l < "$tmp/declared.sorted" | tr -d ' ') declared Test functions are listed"

# Partition and measure every shard's pattern before any test runs.
parted=0
for ((k = 1; k <= shards; k++)); do
  names="$(python3 -B "$splitter" --shards "$shards" --index "$k" < "$list")"
  printf '^(%s)$' "$(printf '%s\n' "$names" | paste -sd '|' -)" > "$tmp/pattern.$k"
  bytes="$(LC_ALL=C wc -c < "$tmp/pattern.$k" | tr -d ' ')"
  if [ "$bytes" -gt "$max_arg" ]; then
    total="$(LC_ALL=C wc -c < "$list" | tr -d ' ')"
    echo "test-sharded: shard $k/$shards's -run pattern is $bytes bytes, over the $max_arg-byte single-argument limit Linux enforces; pass a larger shard count, for example $((total / max_arg + 2))" >&2
    exit 1
  fi
  echo "test-sharded: shard $k/$shards: $(printf '%s\n' "$names" | wc -l | tr -d ' ') tests, -run pattern $bytes bytes"
  parted=$((parted + 1))
done
if [ "$parted" -lt 1 ] || [ "$parted" -ne "$shards" ]; then
  echo "test-sharded: partitioned $parted of $shards shards; refusing to continue" >&2
  exit 1
fi

if [ "$list_only" = 1 ]; then
  echo "test-sharded: LIST ONLY (TEST_SHARDED_LIST_ONLY=1): list, partition and pattern checks passed; NO TEST WAS RUN"
  echo "test-sharded: LIST ONLY (TEST_SHARDED_LIST_ONLY=1): NO TEST WAS RUN" >&2
  exit 0
fi

fail=0
others=()
while IFS= read -r pkg; do
  [ -n "$pkg" ] && [ "$pkg" != "$root_pkg" ] && others+=("$pkg")
done < <(go list ./...)
if [ "${#others[@]}" -gt 0 ]; then
  echo "test-sharded: ${#others[@]} non-root packages"
  go test "$@" "${others[@]}" || fail=1
fi

ran=0
for ((k = 1; k <= shards; k++)); do
  go test "$@" -run "$(cat "$tmp/pattern.$k")" . || fail=1
  ran=$((ran + 1))
done
if [ "$ran" -lt 1 ] || [ "$ran" -ne "$shards" ]; then
  echo "test-sharded: ran $ran of $shards shards; refusing to report a pass" >&2
  exit 1
fi
echo "test-sharded: ran $ran of $shards shards"

exit "$fail"
