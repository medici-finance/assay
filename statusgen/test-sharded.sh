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
# The test list comes from `go test -list` on the commit under test, run with
# the same extra flags as the shards, so a build tag such as `-tags witnessflow`
# shapes the list exactly as it shapes each shard. Before anything runs, the
# list is checked against the source: every `func TestX(t *testing.T)` in the
# root package's test files that the build selects (`go list`, given the
# `-tags` and `-race` flags passed here) must be on it, or the script exits 1
# naming each missing test. The split comes from .github/scripts/go-test-shard.py,
# which refuses unless the shards are pairwise disjoint, none is empty and
# their union equals the list. So every top-level test (and with it every
# subtest) runs exactly once, and a test added or removed by a change is
# partitioned like any other. The other packages of the module run in one
# ordinary `go test` call before the shards.
#
# Extra flags reach the other packages, the list and every shard. Flags that
# select tests or change the output format (-run, -list, -bench*, -json) would
# defeat the split and are refused.
#
# TEST_SHARDED_LIST_ONLY=1 stops after the list check and the partition, and
# prints each shard's test count without running any test.
#
# Exit: 0 every package and shard passed (or, list-only, the checks passed);
# 1 a test, build, list or partition check failed; 2 bad arguments. Every shard
# runs even after an earlier one fails, so one run reports all failures.
set -euo pipefail

module_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
splitter="$module_root/../.github/scripts/go-test-shard.py"

usage() {
  echo "test-sharded: usage: test-sharded.sh [shards] [-- go test flags]" >&2
  exit 2
}

shards=2
if [ $# -gt 0 ] && [ "$1" != "--" ]; then
  shards="$1"
  shift
fi
if [ $# -gt 0 ]; then
  [ "$1" = "--" ] || usage
  shift
fi
case "$shards" in
  '' | *[!0-9]* | 0)
    echo "test-sharded: shards must be a positive integer, got '$shards'" >&2
    exit 2
    ;;
esac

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

# -list prints the matching top-level names, then an "ok" line; keep the names.
go test "$@" -list '.*' . | grep -E '^(Test|Fuzz|Example)[A-Za-z0-9_]*$' > "$list"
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

fail=0
list_only="${TEST_SHARDED_LIST_ONLY:-}"

if [ -z "$list_only" ]; then
  others=()
  while IFS= read -r pkg; do
    [ -n "$pkg" ] && [ "$pkg" != "$root_pkg" ] && others+=("$pkg")
  done < <(go list ./...)
  if [ "${#others[@]}" -gt 0 ]; then
    echo "test-sharded: ${#others[@]} non-root packages"
    go test "$@" "${others[@]}" || fail=1
  fi
fi

for k in $(seq 1 "$shards"); do
  names="$(python3 -B "$splitter" --shards "$shards" --index "$k" < "$list")"
  pattern="^($(printf '%s\n' "$names" | paste -sd '|' -))\$"
  echo "test-sharded: shard $k/$shards: $(printf '%s\n' "$names" | wc -l | tr -d ' ') tests"
  [ -n "$list_only" ] && continue
  go test "$@" -run "$pattern" . || fail=1
done

exit "$fail"
