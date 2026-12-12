#!/usr/bin/env bash
# Exercise the documented helper without contacting a forge.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
source <(sed -n '/^desk_ref_argument() {$/,/^}$/p' "$here/../references/desk-shell.md")
deskgit() { printf '<%s>' "$@"; }
[[ $(desk_ref_argument pr 23) == '<fetch><--as><worker><--pr><23>' ]]
[[ $(desk_ref_argument branch sample/project topic/notes) == repos/sample/project/branches/topic%2Fnotes ]]
for number in '' '1 2' '-4' '7x'; do
  if desk_ref_argument pr "$number"; then exit 1; fi
done
for branch in '' 'two words' '-topic' '../notes'; do
  if desk_ref_argument branch sample/project "$branch"; then exit 1; fi
done
