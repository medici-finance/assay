#!/usr/bin/env bash
# Exercise the documented helper without contacting a forge.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
helper="$(sed -n '/^desk_ref_argument() {$/,/^}$/p' "$here/../references/desk-shell.md")"
[[ -n "$helper" ]] || { echo "Missing documented ref helper" >&2; exit 1; }
source /dev/stdin <<< "$helper"
deskgit() { printf '<%s>' "$@"; }
actual="$(desk_ref_argument pr 23)" || exit 1
[[ "$actual" == '<fetch><--as><worker><--pr><23>' ]] || exit 1
actual="$(desk_ref_argument branch sample/project topic/notes)" || exit 1
[[ "$actual" == repos/sample/project/branches/topic%2Fnotes ]] || exit 1
for number in '' '1 2' '-4' '7x'; do
  if desk_ref_argument pr "$number"; then exit 1; fi
done
for branch in '' 'two words' '-topic' '../notes'; do
  if desk_ref_argument branch sample/project "$branch"; then exit 1; fi
done
