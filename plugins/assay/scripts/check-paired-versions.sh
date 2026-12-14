#!/usr/bin/env bash
# check-paired-versions.sh — the guard that keeps the adopter front door honest.
#
# `assay:install` resolves the statusgen (and desk-tools) binaries an adopter gets FROM
# `plugins/assay/paired-versions.yaml`, keyed on the plugin version in
# `plugins/assay/.claude-plugin/plugin.json`. Those two files are edited by different hands at
# different times, and until this guard existed NOTHING compared them: the manifest sat on a
# plugin version and a release tag many releases behind the plugin.json the marketplace
# actually ships, so a cold install silently downloaded a stale tool. The drift was invisible
# because both files were individually well-formed.
#
# This script is a thin adapter: it builds `tools/pairedversions` and execs its `offline`
# command, which owns the four offline assertions (pairing, single tag, hash shape, image
# agreement) on the tree as committed. Run `pairedversions offline --help` for what each one
# asserts. The assertions, their messages and their exit codes are the ones this script used to
# carry in shell; they moved to Go with the tool's Cobra migration.
#
# Not checked HERE: whether the pinned tag is current with the latest release. That needs the
# network, so it is assertion (d) of the online root command of `tools/pairedversions` (`make
# paired-versions`), which fails a pin left behind by a newer release past its grace window.
#
# THREE-STATE: could-not-check is a FAILURE, never a quiet pass. A missing or unreadable file,
# an absent key, or a section with no platform pins all exit non-zero, and so does a host with
# no Go toolchain to build the checker — a guard that cannot see its subject must not report
# green.
#
# No network at check time, no token, no jq. Needs Go (the build resolves the module's
# dependencies from the Go module cache or proxy). Run:
#   bash plugins/assay/scripts/check-paired-versions.sh
#   bash plugins/assay/scripts/check-paired-versions.sh --root <dir>   # check another tree
#
# exit 0 = OK; 1 = a failure or a could-not-check; 2 = usage error.
#
# CI: picked up by ci.yml's `plugin-shell-suites` job via this script's companion suite
# `check-paired-versions.test.sh` (that job globs `plugins/assay/scripts/*.test.sh`).
set -uo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
REPO=$(cd "$HERE/../../.." && pwd)
TOOL="$REPO/tools/pairedversions"

if ! command -v go >/dev/null 2>&1; then
  printf 'FAIL could-not-check: no Go toolchain on PATH to build tools/pairedversions — could-not-check is a failure, not a pass\n' >&2
  exit 1
fi

TMP=$(mktemp -d "${TMPDIR:-/tmp}/check-paired-versions-bin.XXXXXX") || exit 1
trap 'rm -rf "$TMP"' EXIT

if ! (cd "$TOOL" && GOWORK=off go build -o "$TMP/pairedversions" .) >&2; then
  printf 'FAIL could-not-check: tools/pairedversions did not build — could-not-check is a failure, not a pass\n' >&2
  exit 1
fi

# The default root is this checkout; a --root in the caller's arguments overrides it.
"$TMP/pairedversions" offline --root "$REPO" "$@"
