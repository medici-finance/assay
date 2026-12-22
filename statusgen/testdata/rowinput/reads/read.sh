#!/bin/sh
# Planted fixture for TestRowInputToolReads: a shell read of the path-input
# namespace. Never run (testdata/).
printf '%s\n' "${ASSAY_INPUT_FIXTURE_DIR:-}"
