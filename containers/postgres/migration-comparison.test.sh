#!/usr/bin/env bash
set -euo pipefail
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"

expect_different() {
	if cmp -s <(normalize_dump_data <<< "$1") <(normalize_dump_data <<< "$2"); then
		printf 'Migration comparison missed %s\n' "$3" >&2
		exit 1
	fi
}
header='COPY public.messages (message) FROM stdin;'
end='\.'
empty_table=$'COPY public.pending (id) FROM stdin;\n\\.'
# All the lines inside a COPY block are row values, even a literal that looks like SQL.
data=$(printf '%s\n' "$header" alpha alpha "$header" '' "$end")
reordered=$(printf '%s\n' "$header" '' "$header" alpha alpha "$end")
cmp <(normalize_dump_data <<< "$data") <(normalize_dump_data <<< "$reordered")
expect_different "$data" "$data"$'\n'"$empty_table" 'an empty table'
expect_different "$data" "$(printf '%s\n' "$header" alpha "$header" '' "$end")" 'a missing duplicate'
expect_different "$data" "$(printf '%s\n' "$header" alpha alpha '' "$end")" 'a missing text value'
expect_different "$empty_table" $'COPY public.pending (id) FROM stdin;\n\n\\.' 'an empty string row'
