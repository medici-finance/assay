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
# The test list comes from `go test -list` on the commit under test, and the
# split comes from .github/scripts/go-test-shard.py, which refuses unless the
# shards are pairwise disjoint, none is empty and their union equals the list.
# So every top-level test (and with it every subtest) runs exactly once, and a
# test added or removed by a change is partitioned like any other. The other
# packages of the module run in one ordinary `go test` call first.
#
# Exit: 0 every package and shard passed; 1 a test, build or partition check
# failed; 2 bad arguments. Every shard runs even after an earlier one fails, so
# one run reports all failures.
set -euo pipefail

module_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
splitter="$module_root/../.github/scripts/go-test-shard.py"

shards=2
if [ $# -gt 0 ] && [ "$1" != "--" ]; then
  shards="$1"
  shift
fi
if [ $# -gt 0 ]; then
  if [ "$1" != "--" ]; then
    echo "test-sharded: usage: test-sharded.sh [shards] [-- go test flags]" >&2
    exit 2
  fi
  shift
fi
case "$shards" in
  '' | *[!0-9]* | 0)
    echo "test-sharded: shards must be a positive integer, got '$shards'" >&2
    exit 2
    ;;
esac

cd "$module_root"
root_pkg="$(go list .)"

fail=0

others=()
while IFS= read -r pkg; do
  [ -n "$pkg" ] && [ "$pkg" != "$root_pkg" ] && others+=("$pkg")
done < <(go list ./...)
if [ "${#others[@]}" -gt 0 ]; then
  echo "test-sharded: ${#others[@]} non-root packages"
  go test "$@" "${others[@]}" || fail=1
fi

list="$(mktemp "${TMPDIR:-/tmp}/statusgen-tests.XXXXXX")"
trap 'rm -f -- "$list"' EXIT
# -list prints the matching top-level names, then an "ok" line; keep the names.
go test -list '.*' . | grep -E '^(Test|Fuzz|Example)[A-Za-z0-9_]*$' > "$list"
echo "test-sharded: $(wc -l < "$list" | tr -d ' ') top-level tests in $root_pkg over $shards shards"

for k in $(seq 1 "$shards"); do
  names="$(python3 -B "$splitter" --shards "$shards" --index "$k" < "$list")"
  pattern="^($(printf '%s\n' "$names" | paste -sd '|' -))\$"
  echo "test-sharded: shard $k/$shards: $(printf '%s\n' "$names" | wc -l | tr -d ' ') tests"
  go test "$@" -run "$pattern" . || fail=1
done

exit "$fail"
