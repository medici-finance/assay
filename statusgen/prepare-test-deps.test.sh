#!/usr/bin/env bash
# Prepare the cross-module test children's real dependency closure before the
# tests run. statusgen's own module cannot warm desk's dependencies:
#   - ./cmd/deskgit is compiled by the offline bridge test, which disables
#     module lookup;
#   - ./internal/deskkit is compiled and run by workref's public import boundary
#     test. Left cold, that child downloads and compiles desk's closure (pgx,
#     goose and the rest) inside its own deadline while the statusgen suite
#     loads the runner, and was killed there (#9229).
set -euo pipefail
module_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
build_dir="$(mktemp -d)"
trap 'rm -rf -- "$build_dir"' EXIT
cd "$module_root/../tools/desk"
GOWORK=off go test -c -o "$build_dir/deskgit.test" ./cmd/deskgit
GOWORK=off go test -mod=readonly -c -o "$build_dir/deskkit.test" ./internal/deskkit
