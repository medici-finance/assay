#!/usr/bin/env bash
# CI only. Keep the download, executable and Go caches local to this job.
set -euo pipefail
: "${RUNNER_TEMP:?}" "${GITHUB_PATH:?}" "${GITHUB_ENV:?}"
[[ "$GO_LINUX_AMD64_SHA256" =~ ^[0-9a-f]{64}$ ]]
dir=$(mktemp -d "${RUNNER_TEMP}/go-toolchain.XXXXXXXX")
curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o "$dir/go.tar.gz"
(
  cd "$dir"
  echo "$GO_LINUX_AMD64_SHA256  go.tar.gz" | sha256sum -c -
  tar -xzf go.tar.gz
)
echo "$dir/go/bin" >> "$GITHUB_PATH"
{
  echo "GOPATH=$dir/gopath"
  echo "GOCACHE=$dir/gocache"
  echo "GOMODCACHE=$dir/gopath/pkg/mod"
  echo "GOFLAGS="
  echo "GOENV=off"
  echo "GOTOOLCHAIN=local"
} >> "$GITHUB_ENV"
