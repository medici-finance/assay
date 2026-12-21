#!/bin/sh
# Helper for TestRowInputFlow (statusgen/50). The row's command names neither
# input; this script reads both: a marker file below the dir input, and each
# alias directory of the map input, whose value statusgen passes as compact
# JSON with sorted keys, e.g. {"one":"/path/one","two":"/path/two"}.
set -eu
test -f "$ASSAY_INPUT_FLOW_DIR/marker.txt"
test "$(cat "$ASSAY_INPUT_FLOW_DIR/marker.txt")" = marker
n=0
for pair in $(printf '%s\n' "$ASSAY_INPUT_FLOW_MAP" | sed -e 's/^{//' -e 's/}$//' -e 's/","/" "/g'); do
	dir=$(printf '%s\n' "$pair" | sed -e 's/^"[a-z0-9-]*":"//' -e 's/"$//')
	test -d "$dir"
	n=$((n + 1))
done
test "$n" -eq 2
