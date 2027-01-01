# assay-harness — the free-tier headless-agent harness image.
#
# This image lives in `medici-finance/assay`, the release home, because the
# container-channel work is OSS-release infrastructure and belongs where the
# binaries and images are cut. Ian's ruling 2026-08-17.
#
# WHY THIS IMAGE EXISTS, and how it differs from the combined desk-tools image.
# assay already ships ONE combined image (../../Dockerfile + docker-publish.yml):
# the desk-tools suite + statusgen on PATH, for RUNNING the desk loops. THIS
# image is different: it additionally bakes the `assay` PLUGIN, pre-seeded via
# CLAUDE_CODE_PLUGIN_SEED_DIR, so a headless agent in a pod starts with the
# methodology installed and NO runtime clone / no interactive `/plugin install`.
# The per-image narrative for this repo's images is assay `docs/docker.md`.
#
# BUILD CONTEXT IS THE REPOSITORY ROOT, not this directory:
#     docker build -f images/assay-harness/Dockerfile \
#        --build-arg ASSAY_VERSION=v0.9.1 \
#        -t assay-harness:local .
# because the image builds `statusgen` (./statusgen) and the `desk-tools`
# commands (./tools/desk/cmd/*) from this repo's sources and seeds the plugin
# from `.claude-plugin/` + `plugins/`. NOTE: in assay the umbrella version is a
# plain `vX.Y.Z` tag, so ASSAY_VERSION is `v0.9.1`, not `assay/v0.9.1`.
#
# THE BINARIES ARE STAMPED, NOT A SOURCE BUILD. `ASSAY_VERSION` is REQUIRED and
# the build refuses an empty one (below): an unstamped `statusgen` self-reports
# `dev`, and an image whose tools cannot say which release they are is the stale
# install the version stamp exists to end (statusgen/main.go, statusgenVersion).
# This is the container-channel analogue of the release workflow's ldflag stamp.
#
# PUBLICATION IS GATED: this Dockerfile BUILDS an image; whether it is pushed to
# a public registry is a human decision the release workflow gates behind a flag
# — nothing here pushes anything.
#
# WHY EVERY BASE/TOOLCHAIN VERSION IS PINNED BY DIGEST: a base image that drifts
# silently is a fleet-wide toolchain change nobody reviewed. Base images are
# pinned by DIGEST (a tag is mutable at a registry). assay's sibling
# `images/ci-tools/Dockerfile` pins by tag, not digest, so these are STANDALONE
# digest pins with no sibling to keep them in lockstep; bump them deliberately
# (they are the linux/amd64 golang:1.27.5-bookworm and debian:bookworm-slim
# artifacts as of this image's addition). See the PR body's base-digest note.
#
# TARGET PLATFORM is linux/amd64 (the ARC runner convention).

# ---------------------------------------------------------------------------
# Stage 1 — build this repo's toolkit binaries, stamped.
# ---------------------------------------------------------------------------
# --platform=$BUILDPLATFORM keeps the Go toolchain on the builder's arch and
# cross-compiles to linux/amd64 rather than running under qemu emulation.
ARG BINARY_STAGE=gobuild
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS gobuild

# GOWORK=off is load-bearing: the repo root carries no go.work, and statusgen/
# and tools/desk are self-contained modules (only external dep is
# gopkg.in/yaml.v3; the only `replace`s are the stdlib-only sibling forgeread, comms, perfrec and gitquiet modules), so each builds from its own dir with
# GOWORK off. GOARCH is fixed to amd64 to match the runtime stage's platform.
ENV GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH=amd64

# The version stamps. ASSAY_VERSION is the umbrella tag and is REQUIRED; the two
# desk stamps are optional (empty -> the binary self-reports UNPINNED, a warning,
# not a build failure). STATUSGEN_TAG defaults to the umbrella version.
ARG ASSAY_VERSION=
ARG STATUSGEN_TAG=
ARG DESK_SOURCE_SHA=
ARG DESK_BUILT_AT=

# FAIL CLOSED: an image with unstamped tools is a source build wearing a release
# tag. Refuse it here rather than ship a `statusgen --version` that prints `dev`.
RUN if [ -z "${ASSAY_VERSION}" ]; then \
      echo "ASSAY_VERSION build-arg is required — refusing to build a harness whose binaries self-report 'dev' (see the Dockerfile header)" >&2; \
      exit 1; \
    fi

# forgeread — the stdlib-only fact-reader module statusgen and tools/desk each resolve through a
# `replace` to a sibling directory, so the sources keep the repository's layout under /src.
COPY forgeread/ /src/forgeread/

# comms — the stdlib-only public message contract (cellmsg-v1) tools/desk resolves through a
# `replace ../../comms`; same sibling layout as forgeread.
COPY comms/ /src/comms/

# perfrec — the stdlib-only shared perf-v1 writer statusgen and tools/desk each resolve through a
# `replace` to a sibling directory; same sibling layout as forgeread.
COPY perfrec/ /src/perfrec/

# loopadmin — the shared process runner (graph-execution/26) tools/desk resolves through
# `replace ../../loopadmin`; same sibling layout as forgeread.
COPY loopadmin/ /src/loopadmin/

# gitquiet — the stdlib-only quiet-Git test template statusgen and tools/desk each resolve through a
# `replace` to a sibling directory (their test builds import it); same sibling layout as forgeread.
# `go mod download` reads each replaced module's go.mod, so the directory must exist in this stage.
COPY gitquiet/ /src/gitquiet/
COPY gitcore/ /src/gitcore/
COPY deskcore /src/deskcore/
COPY workflow/ /src/workflow/
COPY workspace/ /src/workspace/

# statusgen — its own module, stamped with main.statusgenVersion.
WORKDIR /src/statusgen
COPY statusgen/go.mod statusgen/go.sum ./
RUN go mod download
COPY statusgen/ ./
RUN SG_TAG="${STATUSGEN_TAG:-${ASSAY_VERSION}}"; \
    go build -trimpath -ldflags="-s -w -X main.statusgenVersion=${SG_TAG}" \
      -o /out/statusgen .

# desk-tools — its own module; every command under cmd/*, stamped with the
# deskkit SourceSHA/BuiltAt pair IsPinned() requires (matches release.yml).
WORKDIR /src/tools/desk
COPY tools/desk/go.mod tools/desk/go.sum ./
RUN go mod download
COPY tools/desk/ ./
RUN DESK_LD="-s -w"; \
    if [ -n "${DESK_SOURCE_SHA}" ]; then DESK_LD="${DESK_LD} -X github.com/medici-finance/assay/tools/desk/internal/deskkit.SourceSHA=${DESK_SOURCE_SHA}"; fi; \
    if [ -n "${DESK_BUILT_AT}" ];  then DESK_LD="${DESK_LD} -X github.com/medici-finance/assay/tools/desk/internal/deskkit.BuiltAt=${DESK_BUILT_AT}"; fi; \
    built=0; \
    for cmd in ./cmd/*/; do \
      [ -d "$cmd" ] || continue; \
      name="$(basename "$cmd")"; \
      go build -trimpath -ldflags="${DESK_LD}" -o "/out/${name}" "./cmd/${name}"; \
      built=$((built + 1)); \
    done; \
    if [ "$built" -eq 0 ]; then echo "tools/desk/cmd/*/ matched no packages — refusing to build an empty harness" >&2; exit 1; fi

# ---------------------------------------------------------------------------
# Stage 2 — the runtime image.
# ---------------------------------------------------------------------------
# Release CI reuses the same binaries it publishes as Linux assets.
FROM scratch AS released
COPY --chmod=0755 .release-images/harness/ /out/
FROM ${BINARY_STAGE} AS toolkit

# Git release archive verified against the upstream maintainer signature.
# Keep the version and checksum together when upgrading.
FROM debian:bookworm-slim@sha256:abd67ffcfa541b485a3dff59865ab629aa048a6c613e639d36e7456b0b229241 AS gitbuild
USER root
ARG GIT_VERSION=2.56.1
ARG GIT_TARBALL_SHA256=f0b0bf89264b9bd2e1c640363e7529643989da76281600473c50745cd34a607f
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends ca-certificates curl gcc libc6-dev libcurl4-gnutls-dev libexpat1-dev libpcre2-dev make xz-utils zlib1g-dev; \
    rm -rf /var/lib/apt/lists/*
RUN set -eux; \
    curl -fsSL --proto '=https' --proto-redir '=https' --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 \
        "https://www.kernel.org/pub/software/scm/git/git-${GIT_VERSION}.tar.xz" -o /tmp/git.txz; \
    echo "${GIT_TARBALL_SHA256}  /tmp/git.txz" | sha256sum -c -; \
    tar -C /tmp -xJf /tmp/git.txz; \
    cd "/tmp/git-${GIT_VERSION}"; \
    opts="prefix=/usr gitexecdir=/usr/lib/git-core NO_OPENSSL=YesPlease NO_RUST=YesPlease NO_GETTEXT=YesPlease NO_TCLTK=YesPlease NO_PERL=YesPlease NO_PYTHON=YesPlease USE_LIBPCRE2=YesPlease"; \
    make -j"$(nproc)" $opts all; \
    make $opts DESTDIR=/out install; \
    test "$(/out/usr/bin/git version)" = "git version ${GIT_VERSION}"

FROM debian:bookworm-slim@sha256:abd67ffcfa541b485a3dff59865ab629aa048a6c613e639d36e7456b0b229241

# Small, stable OS utilities a headless agent needs: TLS roots, git for the
# clone a worker Job does into HOME, tini to reap child processes, a shell.
# apt packages are deliberately NOT version-pinned — Debian's archive serves one
# version per suite, so an `=`-pin breaks the build on every point release; the
# base-image digest above freezes the starting filesystem instead.
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates \
      libcurl3-gnutls libexpat1 libpcre2-8-0 zlib1g \
      tini \
 && rm -rf /var/lib/apt/lists/*

# Replace the distro executable and helpers together; assert the runtime copy.
COPY --from=gitbuild /out/usr/ /usr/
RUN set -eu; \
    test "$(/usr/bin/git version)" = "git version 2.56.1"; \
    test -x /usr/lib/git-core/git-remote-https; \
    ldd /usr/lib/git-core/git-remote-https > /tmp/git-ldd; \
    if grep 'not found' /tmp/git-ldd; then exit 1; fi; \
    rm /tmp/git-ldd

# The toolkit binaries, from stage 1. statusgen + every desk-tools command land
# on PATH at /usr/local/bin — this is the container-channel equivalent of the
# binary install the CLIs ship through, so `statusgen --version` answers here.
COPY --from=toolkit /out/ /usr/local/bin/

# The assay plugin, pre-seeded at BUILD time. CLAUDE_CODE_PLUGIN_SEED_DIR
# pre-populates marketplaces+plugins read-only with no runtime clone — the
# headless install path. Loose skill copies do not install in a container; the
# plugin is what does. The symbolic mode keeps each hook and script executable
# and every file writable by root alone, whatever mode the checkout gave it.
COPY --chmod=u=rwX,go=rX .claude-plugin/ /opt/assay/plugin-seed/assay/.claude-plugin/
COPY --chmod=u=rwX,go=rX plugins/        /opt/assay/plugin-seed/assay/plugins/
ENV CLAUDE_CODE_PLUGIN_SEED_DIR=/opt/assay/plugin-seed

# Provenance labels. The repo URL comes from a build ARG the workflow fills from
# ${{ github.server_url }}/${{ github.repository }} rather than being baked here —
# a slug written into a Dockerfile ships wherever the file does.
ARG ASSAY_VERSION=
ARG SOURCE_URL=
ARG SOURCE_REVISION=
LABEL org.opencontainers.image.title="assay-harness" \
      org.opencontainers.image.description="Headless-agent harness: assay toolkit binaries + the assay plugin pre-seeded via CLAUDE_CODE_PLUGIN_SEED_DIR" \
      org.opencontainers.image.source="${SOURCE_URL}" \
      org.opencontainers.image.revision="${SOURCE_REVISION}" \
      org.opencontainers.image.version="${ASSAY_VERSION}"

# Non-root by construction: a worker Job is ephemeral and clones into HOME; the
# uid is fixed so a securityContext can pin runAsUser without reading the image.
# The same RUN is the install-mode gate, and the last layer-writing step: every
# path installed on PATH or under the plugin seed is root:root, carries no
# set-id bit and is writable by root alone (no bit of mode 6022). A COPY from
# the build context keeps the checkout's mode unless it names --chmod, so a
# checkout made under umask 002 would otherwise ship group-writable binaries and
# hooks. A symlink fails too: its own mode says nothing about the file it points
# at. Each root is tested to exist first: find on a missing root only writes to
# stderr, the pipeline's status is grep's, and the gate would pass on a tree it
# never read.
RUN set -eu; \
    test -d /usr/local/bin; \
    test -d /opt/assay; \
    if find /usr/local/bin /opt/assay -xdev \( -type l -o -perm /6022 -o ! -user 0 -o ! -group 0 \) -print | grep .; then \
        echo "an installed path is a symlink, is set-id, is not root:root, or is writable by its group or others" >&2; \
        exit 1; \
    fi; \
    useradd --create-home --uid 10001 --shell /usr/sbin/nologin harness
USER 10001
ENV HOME=/home/harness \
    GIT_TERMINAL_PROMPT=0
WORKDIR /home/harness

# tini reaps the agent runtime's children; the default command prints the stamp
# so `docker run <image>` with no args is a self-identifying smoke check.
ENTRYPOINT ["/usr/bin/tini", "--"]
CMD ["statusgen", "--version"]

# Disable next-prompt generation for interactive and scheduled Claude processes.
ENV CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION=false

# CVE-2026-98432 stopgap: Go >= 1.24 opens MPTCP listeners by default; turn
# them off. A fragile stopgap only; patched node kernels are the real fix.
ENV GODEBUG=multipathtcp=0
