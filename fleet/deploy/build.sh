#!/usr/bin/env bash
# Build the fleet images: compile on the host, copy into the image.
#   build.sh [--k3s] [--stub] [--hub-only] [--worker-go [--modules REPO]] [--tools IMAGE] [--claude | --codex [--on IMAGE]]
# --k3s        load the images (and the pinned Postgres) into the local k3s
# --stub       use deploy/test/stub in place of the real binaries
# --hub-only   use Docker Hub only: for machines that cannot reach Alpine's package server
# --worker-go  also build fleet-worker-go:dev; --modules bakes in the Go dependencies of REPO (see Dockerfile.worker-go)
# --tools      also build fleet-worker-tools:dev on top of IMAGE, which has the tools your checks run (see Dockerfile.worker-tools)
# --claude     also build fleet-worker-claude:dev: the worker image with Claude Code in it, which a subscription needs;
# --codex      also build fleet-worker-codex:dev: the worker image with Codex in it, for MODEL_LOGIN=codex
#              --on puts either on top of a worker image of your own
# Behind a TLS-inspecting proxy set HTTPS_PROXY and CA_FILE (a PEM bundle).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
fleet=$(dirname "$here")
tag=${TAG:-dev}
k3s= stub= hub= worker= modules= tools= claude= codex= on= tagpg=
while [ $# -gt 0 ]; do
  case $1 in
    --k3s) k3s=1 ;;
    --stub) stub=1 ;;
    --hub-only) hub=1 ;;
    --worker-go) worker=1 ;;
    --tools) tools=$2; shift ;;
    --claude) claude=1 ;;
    --codex) codex=1 ;;
    --on) on=$2; shift ;;
    --modules) modules=$(cd "$2" && pwd); shift ;;
    *) sed -n '2,13s/^# \{0,1\}//p' "$0"; exit 2 ;;
  esac
  shift
done

rm -rf "$here/.bin"; mkdir -p "$here/.bin"
export CGO_ENABLED=0 GOOS=linux GOARCH=${GOARCH:-amd64}
build() { (cd "$fleet" && go build -trimpath -ldflags=-s -o "$here/.bin/$1" "$2"); }
if [ -n "$stub" ]; then
  build fleet ./deploy/test/stub; build fleet-fakes ./deploy/test/stub
else
  build fleet ./cmd/fleet; build fleet-fakes ./cmd/fleet-fakes
fi

args=(--platform "linux/$GOARCH" --build-arg SRC=prebuilt)
[ -z "${HTTPS_PROXY:-}" ] || args+=(--network host --build-arg "HTTPS_PROXY=$HTTPS_PROXY")
[ -z "${CA_FILE:-}" ] || args+=(--secret "id=ca,src=$CA_FILE")
base=() wbase=()
if [ -n "$hub" ]; then
  docker build --target runtime -t "fleet-hub-runtime:$tag" - <"$here/test/Dockerfile.hub-bases"
  docker build --target worker-go -t "fleet-hub-worker-go:$tag" - <"$here/test/Dockerfile.hub-bases"
  base=(--build-arg "BASE=fleet-hub-runtime:$tag") wbase=(--build-arg "BASE=fleet-hub-worker-go:$tag")
fi
docker build "${args[@]}" ${base[@]+"${base[@]}"} --target fleet -t "fleet:$tag" "$fleet"
docker build "${args[@]}" ${base[@]+"${base[@]}"} --target fleet-fakes -t "fleet-fakes:$tag" "$fleet"
images=("fleet:$tag" "fleet-fakes:$tag")

if [ -n "$worker" ]; then
  ctx=$(mktemp -d); trap 'rm -rf "$ctx"' EXIT
  roots=images/verify-runner/go-module-roots.txt
  mkdir -p "$ctx/modsrc" "$ctx/${roots%/*}"; : >"$ctx/$roots"
  if [ -n "$modules" ]; then
    # All of them, because a listed module may replace another with its directory.
    (cd "$modules" && find . \( -name .git -o -name node_modules \) -prune -o \( -name go.mod -o -name go.sum \) -print0 |
      tar -c --null -T -) | tar -x -C "$ctx/modsrc"
    if [ -f "$modules/$roots" ]; then cp "$modules/$roots" "$ctx/$roots"
    else (cd "$ctx/modsrc" && find . -name go.mod -not -path '*/testdata/*' -printf '%P\n' | sed 's,/*go\.mod$,,; s,^$,.,') >"$ctx/$roots"; fi
  fi
  docker build "${args[@]}" ${wbase[@]+"${wbase[@]}"} --build-arg "FLEET_IMAGE=fleet:$tag" -f "$here/Dockerfile.worker-go" -t "fleet-worker-go:$tag" "$ctx"
  images+=("fleet-worker-go:$tag")
fi
if [ -n "$tools" ]; then
  none=$(mktemp -d); trap 'rm -rf "${ctx:-}" "$none"' EXIT
  docker build "${args[@]}" --build-arg "TOOLS=$tools" --build-arg "FLEET_IMAGE=fleet:$tag" -f "$here/Dockerfile.worker-tools" -t "fleet-worker-tools:$tag" "$none"
  images+=("fleet-worker-tools:$tag")
fi
# Which image Claude Code or Codex goes on: the one named, else the last worker image that was built here.
[ -n "$on" ] || { on=fleet:$tag; [ -z "$worker" ] || on=fleet-worker-go:$tag; [ -z "$tools" ] || on=fleet-worker-tools:$tag; }
# npm PACKAGE FILE SHA512 DIR: fetches what a package on npm holds, if it is exactly that.
npm() {
  curl -fsSL -o "$4/a.tgz" "https://registry.npmjs.org/$1/-/$2.tgz"
  [ "$(openssl dgst -sha512 -binary "$4/a.tgz" | openssl base64 -A)" = "$3" ] || { echo "the checksum of $2 is wrong" >&2; exit 1; }
  tar -xzf "$4/a.tgz" -C "$4"; rm "$4/a.tgz"
}
if [ -n "$claude" ]; then
  # For another version take the three values from: npm view @anthropic-ai/claude-code-linux-x64[-musl]@VERSION dist.integrity
  version=2.1.358
  glibc=hJzq7K+oWwLZAe6VlpCAvk2WE3ZQKybzSveBE3a+9VD5ICQHkoc+J5wu1aiabJuTafMImHES9i9CQYI6LfF1KA==
  musl=4tCEWyxuCRkLzTjMtkGpLcbHZPBKBbZ0Wv/EgXGQEln1CGYOmo1Vv6lJ50dzXUAMryX0qF7YQp/BMDDna7eqxA==
  name=claude-code-linux-x64 sum=$glibc
  if docker run --rm --entrypoint sh "$on" -c 'command -v apk' >/dev/null; then name+=-musl sum=$musl; fi
  cc=$(mktemp -d); trap 'rm -rf "${ctx:-}" "${none:-}" "$cc"' EXIT
  npm "@anthropic-ai/$name" "$name-$version" "$sum" "$cc"
  docker build "${args[@]}" --build-arg "WORKER=$on" -f "$here/Dockerfile.worker-claude" -t "fleet-worker-claude:$tag" "$cc"
  images+=("fleet-worker-claude:$tag")
fi
if [ -n "$codex" ]; then
  # For another version take the two values from: npm view @openai/codex@VERSION-linux-x64 dist.integrity (and -linux-arm64). What Codex says
  # when a login is refused or at its limit is read from its words: run the tests with FLEET_TEST_CODEX set to the new program first.
  version=0.180.0
  case $GOARCH in
    amd64) name=codex-$version-linux-x64 sum=J4NDVus5omTCK+onN+a8KFUcXmP2ddc3FB/FPikrGQfIU5eJyMZ/5gu5bvp49+9pbbvx2YwO6VDMqmT+arcyQg== ;;
    arm64) name=codex-$version-linux-arm64 sum=8biBqj5XLrjfB1PKB5/WlZjKUGhQ8koRBVi5CIRwg97ZXlcd039vizJ3gOfr/3z/0sUaI+9Rx8GVEtS+fsQ5sA== ;;
    *) echo "there is no Codex for $GOARCH" >&2; exit 1 ;;
  esac
  cx=$(mktemp -d); trap 'rm -rf "${ctx:-}" "${none:-}" "${cc:-}" "$cx"' EXIT
  npm @openai/codex "$name" "$sum" "$cx"
  mv "$cx"/package/vendor/*-unknown-linux-musl "$cx/codex"; rm -rf "$cx/package" "$cx/codex/codex-resources/voice"
  docker build "${args[@]}" --build-arg "WORKER=$on" -f "$here/Dockerfile.worker-codex" -t "fleet-worker-codex:$tag" "$cx"
  images+=("fleet-worker-codex:$tag")
fi

if [ -n "$k3s" ]; then
  # A digest reference is looked up by name@digest, which an import does not create, so tag it.
  pg=$(sed -n 's/^ *image: \(postgres:.*\)$/\1/p' "$here/components/bundled-database/postgres.yaml")
  if ! k3s ctr images ls -q | grep -qxF "docker.io/library/postgres@${pg#*@}"; then
    docker pull -q "$pg" >/dev/null
    docker tag "$pg" "${pg%@*}"
    images+=("${pg%@*}"); tagpg=1
  fi
  for i in "${images[@]}"; do docker save --platform "linux/$GOARCH" "$i" | k3s ctr images import --platform "linux/$GOARCH" -; done
  [ -z "$tagpg" ] || k3s ctr images tag --force "docker.io/library/${pg%@*}" "docker.io/library/postgres@${pg#*@}" >/dev/null
fi
echo "built: ${images[*]}"
