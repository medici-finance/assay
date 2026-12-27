#!/usr/bin/env bash
# Build the fleet images: compile on the host, copy into the image.
#   build.sh [--k3s] [--stub] [--hub-only] [--worker-go [--modules REPO]]
# --k3s        load the images (and the pinned Postgres) into the local k3s
# --stub       use deploy/test/stub in place of the real binaries
# --hub-only   use Docker Hub only: for machines that cannot reach Alpine's package server
# --worker-go  also build fleet-worker-go:dev; --modules bakes in the Go dependencies of REPO (see Dockerfile.worker-go)
# Behind a TLS-inspecting proxy set HTTPS_PROXY and CA_FILE (a PEM bundle).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
fleet=$(dirname "$here")
tag=${TAG:-dev}
k3s= stub= hub= worker= modules= tagpg=
while [ $# -gt 0 ]; do
  case $1 in
    --k3s) k3s=1 ;;
    --stub) stub=1 ;;
    --hub-only) hub=1 ;;
    --worker-go) worker=1 ;;
    --modules) modules=$(cd "$2" && pwd); shift ;;
    *) sed -n '2,9s/^# \{0,1\}//p' "$0"; exit 2 ;;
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
