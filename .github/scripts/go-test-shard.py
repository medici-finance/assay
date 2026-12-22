#!/usr/bin/env python3
"""go-test-shard.py — split one Go module's packages across N CI shards.

Used by ci.yml's build-test-shard matrix: each desk-K leg pipes the output of
`go list ./...` (run in tools/desk) into this script and runs `go test` on
exactly the packages it prints.

THE PROPERTY THAT MATTERS: every package is tested exactly once. A partition
that drops a package turns a red test into a silent pass; one that repeats a
package wastes a runner. So on EVERY call the script computes the full
partition — all N shards, not only the one asked for — and refuses (exit 1)
unless:

  * the shards are pairwise disjoint (no package tested twice), and
  * their union equals the input set, package for package (none dropped), and
  * no shard is empty (an empty argument list would make `go test` fall back to
    the current directory's package, which another shard already tests).

The input is the `go list ./...` of the commit under test, so a package added or
removed by the PR is partitioned like any other; the union check is against
that list, never against a list kept in this file.

The split is deterministic (longest-processing-time first, ties broken by
import path), so every leg of a run computes the same partition from the same
input. WEIGHTS below are measured per-package `go test` seconds from recent
build-test runs; they only balance the legs. A stale or missing weight changes
which leg runs a package, never whether it runs: an unlisted package weighs
DEFAULT_WEIGHT.

Usage:
  go list ./... | go-test-shard.py --shards N --index K    # print shard K (1..N)
  go-test-shard.py --self-test                             # negative controls

Exit: 0 printed a verified shard (or self-test passed); 1 the partition failed
its check; 2 bad arguments or input.
"""

import argparse
import sys

# Measured `go test` seconds per package (import-path suffix under the module),
# for packages above ~3s: the mean of the desk legs of three main runs in
# December 2026 (#9132). Everything else is DEFAULT_WEIGHT. Refresh these when
# a leg runs much longer than the others: a stale weight can put the three
# slowest packages on one leg, and they then crowd each other toward go test's
# 10-minute per-package deadline.
WEIGHTS = {
    "cmd/muhar": 527.3,
    "internal/reviewtest": 523.5,
    "internal/regression": 482.4,
    "internal/deskkit": 295.8,
    "cmd/cellctl": 282.7,
    "cmd/deskwt": 238.1,
    "internal/clicontract": 220.0,
    "cmd/deskdispatch": 201.5,
    "cmd/deskevidence": 161.9,
    "cmd/deskpushguard": 135.3,
    "cmd/deskboard": 89.4,
    "cmd/issueboard": 89.2,
    "internal/cellcache": 82.0,
    "cmd/writeguard": 81.2,
    "cmd/deskrelease": 65.7,
    "cmd/deskpr": 29.5,
    "cmd/deskmerge": 28.0,
    "cmd/deskinbox": 25.3,
    "cmd/deskgit": 22.3,
    "cmd/deskmonitor": 20.3,
    "internal/gitmaintenance": 15.3,
    "cmd/verifyloop": 13.4,
    "internal/hotspot": 12.4,
    "cmd/desktoken": 9.4,
    "cmd/deskread": 8.9,
    "internal/gremlintriage": 8.8,
    "cmd/deskfleet": 7.9,
    "internal/avatar": 7.4,
    "cmd/deskpost": 7.3,
    "cmd/deskpreflight": 6.0,
    "cmd/deskcomms": 6.0,
    "internal/cellstop": 5.8,
    "internal/fleetharness": 5.1,
    "cmd/scanloop": 4.8,
    "cmd/opmetrics": 4.8,
    "internal/testledger": 4.7,
    "internal/cellscratch": 4.6,
    "internal/cellrunner": 4.6,
    "cmd/deskdisable": 4.4,
    "cmd/deskrebaseline": 4.0,
    "cmd/deskaudit": 3.9,
    "internal/forgeservice/auth": 3.5,
    "internal/gitquiet": 3.4,
    "cmd/deskversion": 3.4,
    "internal/credential": 3.3,
    "cmd/deskreply": 3.3,
    "cmd/deskpathguard": 3.3,
    "cmd/deskgitlab": 3.2,
}
DEFAULT_WEIGHT = 1.0


def weight(pkg):
    for suffix, seconds in WEIGHTS.items():
        if pkg == suffix or pkg.endswith("/" + suffix):
            return seconds
    return DEFAULT_WEIGHT


def partition(packages, shards):
    """Longest-processing-time-first split of packages into `shards` lists."""
    loads = [0.0] * shards
    out = [[] for _ in range(shards)]
    for pkg in sorted(packages, key=lambda p: (-weight(p), p)):
        k = min(range(shards), key=lambda i: (loads[i], i))
        out[k].append(pkg)
        loads[k] += weight(pkg)
    return [sorted(s) for s in out], loads


def check(packages, split):
    """Return the problems with `split` as a partition of `packages` (empty = sound)."""
    problems = []
    want = set(packages)
    seen = {}
    for k, shard in enumerate(split, 1):
        if not shard:
            problems.append(f"shard {k} is empty")
        for pkg in shard:
            if pkg in seen:
                problems.append(f"{pkg} is in shard {seen[pkg]} and shard {k}")
            seen.setdefault(pkg, k)
    union = set(seen)
    for pkg in sorted(want - union):
        problems.append(f"{pkg} is in no shard (dropped)")
    for pkg in sorted(union - want):
        problems.append(f"{pkg} is in a shard but not in the input")
    return problems


def read_packages(stream):
    pkgs = [ln.strip() for ln in stream.read().splitlines() if ln.strip()]
    if not pkgs:
        raise ValueError("no packages on stdin")
    dups = sorted({p for p in pkgs if pkgs.count(p) > 1})
    if dups:
        raise ValueError("duplicate packages on stdin: " + ", ".join(dups))
    return pkgs


def self_test():
    pkgs = [f"example.test/m/p{i:02d}" for i in range(40)] + ["example.test/m/internal/deskkit"]
    failures = []
    for n in (1, 2, 3, 5):
        split, _ = partition(pkgs, n)
        if check(pkgs, split):
            failures.append(f"sound {n}-way split reported unsound: {check(pkgs, split)}")
        if split != partition(list(reversed(pkgs)), n)[0]:
            failures.append(f"{n}-way split depends on input order")
    split, _ = partition(pkgs, 3)
    # Negative controls: each corruption MUST be reported.
    dropped = [s[:] for s in split]
    dropped[1].pop()
    if not any("dropped" in p for p in check(pkgs, dropped)):
        failures.append("a dropped package was not reported")
    doubled = [s[:] for s in split]
    doubled[2].append(doubled[0][0])
    if not any("and shard" in p for p in check(pkgs, doubled)):
        failures.append("a package in two shards was not reported")
    extra = [s[:] for s in split]
    extra[0].append("example.test/m/not-listed")
    if not any("not in the input" in p for p in check(pkgs, extra)):
        failures.append("a package outside the input was not reported")
    if not any("empty" in p for p in check(pkgs[:2], partition(pkgs[:2], 3)[0])):
        failures.append("an empty shard was not reported")
    for f in failures:
        print("self-test FAIL: " + f, file=sys.stderr)
    if not failures:
        print("self-test: ok (sound splits verified; drop, double, foreign and empty shards all refused)")
    return 1 if failures else 0


def main(argv):
    ap = argparse.ArgumentParser(description="Split go list ./... output across CI shards.")
    ap.add_argument("--shards", type=int)
    ap.add_argument("--index", type=int, help="1-based shard to print")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args(argv)
    if args.self_test:
        return self_test()
    if args.shards is None or args.index is None or args.shards < 1 or not 1 <= args.index <= args.shards:
        print("go-test-shard: need --shards N >= 1 and --index K in 1..N", file=sys.stderr)
        return 2
    try:
        pkgs = read_packages(sys.stdin)
    except ValueError as err:
        print(f"go-test-shard: {err}", file=sys.stderr)
        return 2
    split, loads = partition(pkgs, args.shards)
    problems = check(pkgs, split)
    if problems:
        for p in problems:
            print("go-test-shard: partition unsound: " + p, file=sys.stderr)
        return 1
    print(f"go-test-shard: {len(pkgs)} packages over {args.shards} shards; "
          f"union == input, pairwise disjoint, none empty", file=sys.stderr)
    for k, (shard, load) in enumerate(zip(split, loads), 1):
        mark = " <- this leg" if k == args.index else ""
        print(f"go-test-shard:   shard {k}: {len(shard)} packages, ~{load:.0f}s{mark}", file=sys.stderr)
    sys.stdout.write("".join(p + "\n" for p in split[args.index - 1]))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
