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
# The package list comes from `go list ./...`, given the same build flags as
# the tests (-tags, -race and the others that change which files or packages
# build), so a package that only builds under `-tags witnessflow` is tested
# under that tag. The script exits 1 if that `go list` fails, prints nothing,
# or does not name the root package. The other packages of the module run in
# one ordinary `go test` call before the shards.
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
# root package's test files that the build selects (`go list`, given the same
# build flags) must be on it, or the script exits 1 naming each missing test.
# The split comes from .github/scripts/go-test-shard.py, which refuses unless
# the shards are pairwise disjoint, none is empty and their union equals the
# list; the script then checks that the shards' test counts add up to the
# list's. So every top-level test (and with it every subtest) is assigned to
# exactly one shard, and a test added or removed by a change is partitioned
# like any other.
#
# `shards` is a decimal integer from 1 to 9999; leading zeros are read as
# decimal (`02` is 2), and `0`, `00` and the like are refused with exit 2.
#
# Each shard's `-run` pattern reaches the test binary as one argument,
# `-test.run=<pattern>`, 10 bytes longer than the pattern. Linux refuses a
# single argument longer than 131071 bytes (MAX_ARG_STRLEN), so a pattern may
# be at most 131061 bytes. The patterns run about 59 KB per shard at the
# default 2 shards today, so the default stops working at roughly twice
# today's suite size. The script measures every pattern before running any
# test and, if one is over that bound, exits 1 saying so and naming a shard
# count to pass instead; it never truncates a pattern.
#
# Extra flags reach the other packages, the list and every shard. Every
# `go test` call names its packages before the extra flags: go test reads the
# arguments after a flag it does not know (a flag the root tests register, or
# -test.paniconexit0) as arguments for the test binary, so flags placed first
# would turn the package list into test-binary arguments and test the current
# directory instead. With the packages first, such a flag reaches every test
# binary, and one that does not define it fails.
#
# These flags are refused with exit 2, on the command line and in GOFLAGS
# alike: flags that select or skip tests or change the output format (-run,
# -skip, -list, -bench*, -json), -count with a value below 1 (it runs no test),
# -args (it would hand the script's own -list and -run to the test binary) and
# -C (it moves go test to another directory). GOFLAGS is checked as go reads
# it: both the GOFLAGS environment variable and `go env GOFLAGS` (which also
# reads the go env file that `go env -w` writes), each split on all
# whitespace, newlines included.
#
# The script counts the shard processes it started and exits 1 unless that
# count equals `shards`. That count says every shard was started, not how many
# tests ran; what keeps every test in a shard is the checks above. As a last
# check, a shard whose summary says `[no tests to run]` fails the run, since
# every shard selects at least one listed test by exact name.
#
# TEST_SHARDED_LIST_ONLY=1 stops after the package list, the list checks, the
# partition and the pattern-length check, prints each shard's test count, and
# says on stdout and stderr that no test was run. The variable must be unset,
# empty or exactly `1`; any other value is refused with exit 2.
#
# Exit: 0 every package and shard passed (or, list-only, the checks passed);
# 1 a test, build, package list, test list, partition or pattern-length check
# failed; 2 bad arguments. Every shard runs even after an earlier one fails, so
# one run reports all failures.
set -euo pipefail

module_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
splitter="$module_root/../.github/scripts/go-test-shard.py"
# go test passes the pattern as `-test.run=<pattern>`: 10 bytes of prefix
# inside Linux's 131071-byte single-argument limit.
max_arg=131071
max_pattern=$((max_arg - 10))

usage() {
  echo "test-sharded: usage: test-sharded.sh [shards] [-- go test flags]" >&2
  exit 2
}

refuse() {
  echo "test-sharded: $1" >&2
  exit 2
}

# check_count VALUE WHERE: -count must be a decimal integer of at least 1.
check_count() {
  case "$1" in
    '' | *[!0-9]* | ??????????*)
      refuse "$2: -count must be a decimal integer of at least 1, got '$1'"
      ;;
  esac
  [ "$((10#$1))" -ge 1 ] || refuse "$2: -count=$1 runs no test"
}

# check_flag WORD WHERE: refuse a flag that would select, skip or not run
# tests, change the output format, or move go test elsewhere.
check_flag() {
  case "$1" in
    -run | -run=* | --run | --run=* | -test.run* | --test.run* | \
      -skip | -skip=* | --skip | --skip=* | -test.skip* | --test.skip* | \
      -list | -list=* | --list | --list=* | -test.list* | --test.list* | \
      -bench* | --bench* | -test.bench* | --test.bench* | -json | --json | -json=* | --json=*)
      refuse "$2: '$1' selects tests or changes the output format; the shards set their own selection"
      ;;
    -args | --args)
      refuse "$2: '$1' would hand the script's own -list and -run flags to the test binary"
      ;;
    -C | -C=* | --C | --C=*)
      refuse "$2: '$1' moves go test to another directory than the package the script lists"
      ;;
    -count=* | --count=* | -test.count=* | --test.count=*)
      check_count "${1#*=}" "$2"
      ;;
  esac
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

# check_goflags VALUE WHERE: go splits GOFLAGS on spaces, tabs, newlines and
# carriage returns, so every word on every line is checked.
check_goflags() {
  local w words
  local IFS=$' \t\n\r'
  set -f
  # shellcheck disable=SC2206 # split on IFS on purpose; globbing is off
  words=($1)
  set +f
  for w in ${words[@]+"${words[@]}"}; do
    w="${w#[\"\']}"
    w="${w%[\"\']}"
    case "$w" in
      -count | --count | -test.count | --test.count)
        refuse "$2: '$w' needs a value; -count must be a decimal integer of at least 1"
        ;;
    esac
    check_flag "$w" "$2"
  done
}

# go reads GOFLAGS for every command, so a refused flag there would reach the
# other packages' go test call, which sets no -run of its own. go takes it from
# the environment variable or, when that is unset, from the go env file
# (`go env -w`); `go env GOFLAGS`, run in the module root below, prints the
# value go uses.
check_goflags "${GOFLAGS-}" GOFLAGS

# Build flags, handed to every `go list` so it sees the files and packages
# the tests build.
build=()
args=("$@")
i=0
while [ "$i" -lt "${#args[@]}" ]; do
  a="${args[$i]}"
  check_flag "$a" argument
  case "$a" in
    -count | --count | -test.count | --test.count)
      [ $((i + 1)) -lt "${#args[@]}" ] || usage
      check_count "${args[$((i + 1))]}" argument
      i=$((i + 1))
      ;;
    -tags | --tags | -mod | --mod | -modfile | --modfile | -overlay | --overlay | -compiler | --compiler)
      [ $((i + 1)) -lt "${#args[@]}" ] || usage
      build+=("$a" "${args[$((i + 1))]}")
      i=$((i + 1))
      ;;
    -tags=* | --tags=* | -mod=* | --mod=* | -modfile=* | --modfile=* | -overlay=* | --overlay=* | \
      -compiler=* | --compiler=* | -race | --race | -race=* | --race=* | -msan | --msan | -msan=* | --msan=* | \
      -asan | --asan | -asan=* | --asan=*)
      build+=("$a")
      ;;
  esac
  i=$((i + 1))
done

cd "$module_root"
if ! goenv_flags="$(go env GOFLAGS)"; then
  echo "test-sharded: go env GOFLAGS failed; refusing to run with GOFLAGS unchecked" >&2
  exit 1
fi
check_goflags "$goenv_flags" "go env GOFLAGS"
root_pkg="$(go list ${build[@]+"${build[@]}"} .)"
if [ -z "$root_pkg" ]; then
  echo "test-sharded: go list . printed no package" >&2
  exit 1
fi

tmp="$(mktemp -d "${TMPDIR:-/tmp}/statusgen-tests.XXXXXX")"
trap 'rm -rf -- "$tmp"' EXIT
list="$tmp/list"

# grep_rc: run grep, keep its output, and stop on a grep error (exit 2 and
# above) instead of reading it as "no match".
grep_rc() {
  local rc=0
  grep "$@" || rc=$?
  if [ "$rc" -gt 1 ]; then
    echo "test-sharded: grep failed (exit $rc): grep $*" >&2
    exit 1
  fi
}

# The module's packages, with the same build flags as the tests. A failed or
# empty listing would drop every non-root package from the run.
if ! go list ${build[@]+"${build[@]}"} ./... > "$tmp/pkgs"; then
  echo "test-sharded: go list ./... failed; refusing to run with packages unlisted" >&2
  exit 1
fi
if [ ! -s "$tmp/pkgs" ]; then
  echo "test-sharded: go list ./... printed no package; refusing to run with packages unlisted" >&2
  exit 1
fi
if ! LC_ALL=C grep -qxF -- "$root_pkg" "$tmp/pkgs"; then
  echo "test-sharded: go list ./... does not name the root package $root_pkg" >&2
  exit 1
fi
others=()
while IFS= read -r pkg; do
  if [ -n "$pkg" ] && [ "$pkg" != "$root_pkg" ]; then
    others+=("$pkg")
  fi
done < "$tmp/pkgs"

# -list prints the matching top-level names, then an "ok" summary line. Keep
# the names and refuse anything else: a line that is dropped here would run in
# no shard.
if ! go test -list '^(Test|Fuzz|Example)' . "$@" > "$tmp/raw"; then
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
LC_ALL=C grep_rc -vE '^(Test|Fuzz|Example)[A-Za-z0-9_]*$' "$list" > "$tmp/rejected"
if [ -s "$tmp/rejected" ]; then
  echo "test-sharded: $(wc -l < "$tmp/rejected" | tr -d ' ') go test -list lines are not plain ASCII test names, so no shard could select them by exact name:" >&2
  sed 's/^/  /' "$tmp/rejected" >&2
  exit 1
fi
if [ ! -s "$list" ]; then
  echo "test-sharded: go test -list found no tests in $root_pkg; refusing to report a pass with nothing run" >&2
  exit 1
fi
listed="$(wc -l < "$list" | tr -d ' ')"
echo "test-sharded: ${#others[@]} non-root packages; $listed top-level tests in $root_pkg over $shards shards"

# Source-side check: a Test function the build selects but the list lacks
# would run in no shard. Report each one and stop before running anything.
go list ${build[@]+"${build[@]}"} \
  -f '{{range .TestGoFiles}}{{.}}{{"\n"}}{{end}}{{range .XTestGoFiles}}{{.}}{{"\n"}}{{end}}' . > "$tmp/files"
: > "$tmp/declared"
while IFS= read -r f; do
  [ -n "$f" ] || continue
  grep_rc -hoE '^func Test([A-Z0-9_][A-Za-z0-9_]*)?\([A-Za-z_][A-Za-z0-9_]* \*testing\.T\)' -- "$f" |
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

# Partition and measure every shard's pattern before any test runs. assigned
# counts tests placed in a shard; it must equal the list.
assigned=0
for ((k = 1; k <= shards; k++)); do
  python3 -B "$splitter" --shards "$shards" --index "$k" < "$list" > "$tmp/names.$k"
  n="$(wc -l < "$tmp/names.$k" | tr -d ' ')"
  if [ "$n" -lt 1 ]; then
    echo "test-sharded: shard $k/$shards has no tests; refusing to continue" >&2
    exit 1
  fi
  printf '^(%s)$' "$(paste -sd '|' - < "$tmp/names.$k")" > "$tmp/pattern.$k"
  bytes="$(LC_ALL=C wc -c < "$tmp/pattern.$k" | tr -d ' ')"
  if [ "$bytes" -gt "$max_pattern" ]; then
    total="$(LC_ALL=C wc -c < "$list" | tr -d ' ')"
    echo "test-sharded: shard $k/$shards's -run pattern is $bytes bytes; with go test's 10-byte -test.run= prefix that is over the $max_arg-byte single-argument limit Linux enforces (patterns up to $max_pattern bytes fit); pass a larger shard count, for example $((total / max_pattern + 2))" >&2
    exit 1
  fi
  echo "test-sharded: shard $k/$shards: $n tests, -run pattern $bytes bytes"
  assigned=$((assigned + n))
done
if [ "$assigned" -ne "$listed" ]; then
  echo "test-sharded: shards hold $assigned tests but the list has $listed; refusing to continue" >&2
  exit 1
fi

if [ "$list_only" = 1 ]; then
  echo "test-sharded: LIST ONLY (TEST_SHARDED_LIST_ONLY=1): package list, test list, partition and pattern checks passed; NO TEST WAS RUN"
  echo "test-sharded: LIST ONLY (TEST_SHARDED_LIST_ONLY=1): NO TEST WAS RUN" >&2
  exit 0
fi

fail=0
if [ "${#others[@]}" -gt 0 ]; then
  go test "${others[@]}" "$@" || fail=1
fi

# started counts shard processes started, not tests run (see the header).
started=0
for ((k = 1; k <= shards; k++)); do
  pattern="$(cat "$tmp/pattern.$k")"
  go test -run "$pattern" . "$@" | tee "$tmp/out.$k" || fail=1
  started=$((started + 1))
  none="$(LC_ALL=C grep_rc -E '^ok[[:space:]].*\[no tests to run\]' "$tmp/out.$k")"
  if [ -n "$none" ]; then
    echo "test-sharded: shard $k/$shards selected $(wc -l < "$tmp/names.$k" | tr -d ' ') tests but go test reports no tests to run" >&2
    fail=1
  fi
done
if [ "$started" -ne "$shards" ]; then
  echo "test-sharded: started $started of $shards shards; refusing to report a pass" >&2
  exit 1
fi
echo "test-sharded: started all $started shards"

exit "$fail"
