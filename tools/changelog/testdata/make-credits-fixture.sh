#!/usr/bin/env bash
# make-credits-fixture.sh — build testdata/credits-fixture-repo/, the throwaway
# git repository `aggregate.py credits` is exercised against (case C5 of
# aggregate_test.sh, and Verify row 13 of contributor-trust/09).
#
# WHY IT IS BUILT AND NOT COMMITTED. The fixture has to contain a repository
# whose history the resolver walks — a real adding commit, a real
# `Merge pull request #N` merge commit, a real squash landing, and a fragment
# with neither. Git cannot track a nested repository's own `.git`, and a fixture
# living directly in THIS repository would resolve against THIS repository's
# history: its "unresolvable" fragment would silently acquire a pull-request
# number the day this change merged, and the row asserting the unresolved marker
# would then be asserting nothing. So the fixture is generated, and ignored.
#
# Re-runnable: the tree is rebuilt from scratch every time. Offline — git only,
# no network, no forge.
#
# WHERE IT IS BUILT. With no argument, at testdata/credits-fixture-repo (the
# git-ignored path, kept for callers that still name it). With one argument, at
# that path instead, which must lie OUTSIDE this checkout: a verify bracket
# refuses any row that changes the checkout, ignored files included, so a
# caller that needs a clean tree passes a path under its TMPDIR, e.g.
#   fx=$(./testdata/make-credits-fixture.sh "$(mktemp -d)/credits-fixture-repo")
# The builder deletes its target before rebuilding, so a caller-supplied path
# must be absent, an empty directory, or a fixture this script built earlier
# (it marks its own with .git/credits-fixture); anything else is refused, exit 2.
# The built path is printed on stdout either way.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
mark=".git/credits-fixture"

refuse() { echo "make-credits-fixture: $1" >&2; exit 2; }

if [ "$#" -gt 1 ]; then
  refuse "usage: make-credits-fixture.sh [out-of-tree-path]"
elif [ "$#" = 1 ]; then
  [ -n "$1" ] || refuse "empty path"
  case "$(basename "$1")" in .|..|/) refuse "not a fixture path: $1" ;; esac
  parent="$(dirname "$1")"
  [ -d "$parent" ] || refuse "parent directory does not exist: $parent"
  fixture="$(cd "$parent" && pwd -P)/$(basename "$1")"
  top="$(git -C "$here" rev-parse --show-toplevel 2>/dev/null || true)"
  if [ -n "$top" ]; then
    top="$(cd "$top" && pwd -P)"
    case "$fixture/" in
      "$top"/*) refuse "refusing a path inside this checkout: $fixture" ;;
    esac
  fi
  if [ -e "$fixture" ] || [ -L "$fixture" ]; then
    [ -d "$fixture" ] && [ ! -L "$fixture" ] || refuse "not a directory: $fixture"
    if [ -n "$(ls -A "$fixture")" ] && [ ! -f "$fixture/$mark" ]; then
      refuse "refusing to replace a directory this script did not build: $fixture"
    fi
  fi
else
  fixture="$here/credits-fixture-repo"
fi

rm -rf "$fixture"
mkdir -p "$fixture"

git init -q -b main "$fixture"
: > "$fixture/$mark"
git -C "$fixture" config user.name  'fixture'
git -C "$fixture" config user.email 'fixture@example.invalid'
git -C "$fixture" config commit.gpgsign false
git -C "$fixture" config core.hooksPath /dev/null

mkdir -p "$fixture/changelog"
c() { git -C "$fixture" commit -q --no-verify "$@"; }

# A base commit, so the branches below have somewhere to fork from.
printf 'fixture\n' > "$fixture/README.md"
git -C "$fixture" add README.md
c -m 'base'
base="$(git -C "$fixture" rev-parse HEAD)"

# 1) MERGE-COMMIT landing: a fragment added on a side branch, brought to main by
#    a merge commit whose subject carries the pull-request number.
git -C "$fixture" checkout -q -b pr-4242
printf '### Fixed\n- the merge-commit landing.\n' > "$fixture/changelog/merged-via-merge-commit.md"
git -C "$fixture" add changelog/merged-via-merge-commit.md
c -m 'fix: the merge-commit landing'
git -C "$fixture" checkout -q main
git -C "$fixture" merge -q --no-ff -m 'Merge pull request #4242 from example/pr-4242' pr-4242

# 2) SQUASH landing: the fragment's adding commit IS the landing commit, and the
#    number is the trailing `(#N)` of its own subject.
printf '### Added\n- the squash landing.\n' > "$fixture/changelog/merged-via-squash.md"
git -C "$fixture" add changelog/merged-via-squash.md
c -m 'feat: the squash landing (#4343)'

# 3) UNRESOLVABLE: an adding commit with no merge commit above it and no number
#    in its own subject. The resolver must print the explicit unresolved marker
#    for it rather than omitting the line.
printf '### Changed\n- no landing commit names a pull request.\n' > "$fixture/changelog/never-merged.md"
git -C "$fixture" add changelog/never-merged.md
c -m 'chore: landed with no pull request reference'

# 4) SQUASH landing FOLLOWED BY AN UNRELATED MERGE — the defect
#    contributor-trust/09's v1.0.7 dry-run exposed. The fragment's own adding
#    commit carries `(#5151)`, and an entirely unrelated pull request merges
#    above it afterwards. A resolver that reads the merges before the adding
#    commit's own subject credits this fragment to the unrelated #9999.
printf '### Fixed\n- the squash landing that an unrelated merge follows.\n' \
  > "$fixture/changelog/squash-then-unrelated-merge.md"
git -C "$fixture" add changelog/squash-then-unrelated-merge.md
c -m 'fix: the squash before an unrelated merge (#5151)'

# The unrelated pull request. It forks from BEFORE the commit above, so its
# second parent does NOT contain any of the adding commits on main — which is
# exactly what the second-parent containment test is for.
git -C "$fixture" checkout -q -b unrelated "$base"
printf 'unrelated\n' > "$fixture/unrelated.txt"
git -C "$fixture" add unrelated.txt
c -m 'chore: an unrelated change'
git -C "$fixture" checkout -q main
git -C "$fixture" merge -q --no-ff \
  -m 'Merge pull request #9999 from example/unrelated' unrelated

echo "$fixture"
