# syntax=docker/dockerfile:1.27.1@sha256:4edf897a3ffa55b89f906fc8cc78afdb3f1834cc9c7083565e611a8a7d5fe99e

# =============================================================================
# assay house CI-runner tools — one combined Linux runtime image (linux/amd64).
#
# Historically "desk-tools + statusgen"; this image is the house's dedicated
# CI-runner-tools bundle: the desk loop binaries plus the standalone
# single-purpose Go tools the CI loops shell out to. It is DISTINCT from
# images/ci-tools (gh + crane, a COPY --from provisioning layer) — the tools
# here are the house's own compiled Go binaries.
#
# WHAT'S INSIDE
#   - The desk-tools suite: every binary under tools/desk/cmd/* (deskboard,
#     deskpost, deskpr, verifyloop, writeguard, … — the tools that drive the
#     desk loops and their guard rails).
#   - statusgen: the board linter/generator. It is a separate Go module but
#     rides in this same image under the recognised "desk-tools" suite name,
#     a first-class citizen on PATH alongside the desk binaries.
#   - bugs-gc: prunes bugs/<N>.md carriers whose GitHub issue has closed
#     (its own stdlib-only Go module; generic over --root).
#
# All binaries land in /usr/local/bin (on PATH) and are VERSION-STAMPED so a
# running container can report exactly what it is:
#   - desk-tools binaries carry SourceSHA + BuiltAt (deskkit.Version()) —
#     `deskboard --version` prints the source SHA / build time.
#   - statusgen carries its version string — `statusgen --version` prints it.
# The stamps arrive as build-args, so an image tagged :vX self-reports vX and a
# pin can be checked from inside the container.
#
# PLATFORM: linux/amd64. Built with plain `docker build` (single-arch); a
# container is Linux, and native macOS / Windows binaries are a SEPARATE
# artifact, NOT built here.
#
# This image is for RUNNING the desk loops in-container, so it bakes in git,
# the gh CLI, ca-certificates and bash alongside the compiled binaries (bash is
# required so `statusgen verifyrun`'s `bash -o pipefail` Verify rows execute when
# `--in-container` re-invokes verifyrun inside this image — issue #1466). The Go
# toolchain and the source tree are intentionally absent from the final image —
# the compiled, stamped binaries are the product; the go-run fallback is not.
# =============================================================================

# ---- Builder --------------------------------------------------------------
# golang:1.27.4 is the fleet's single Go toolchain and covers the `go 1.27.0`
# line of every go.mod (#2918). Alpine base, CGO off -> fully static Linux binaries.
ARG BINARY_STAGE=builder
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS builder

# Target GOOS/GOARCH. Defaulted so a plain `docker build` produces linux/amd64
# without buildx; a buildx build would override these per platform.
ARG TARGETOS=linux
ARG TARGETARCH=amd64

# Version stamps, threaded through from CI (.github/workflows/docker-publish.yml).
# The defaults keep a plain `docker build` working: an unstamped desk binary
# self-reports "unpinned", which is the correct signal for a local/dev build.
ARG VERSION=dev
ARG SOURCE_SHA=unknown
ARG BUILT_AT=unknown

WORKDIR /src

# Warm the module cache first so source edits don't re-download deps. The desk
# module is stdlib-only (no go.sum); statusgen pulls one dependency (yaml.v3).
# The forgeread module is a sibling both modules resolve through a `replace ../forgeread`
# (stdlib-only, so it adds nothing to download); it must be present before either builds.
COPY forgeread/ ./forgeread/
# The comms module (the public cellmsg-v1 contract) is the same kind of sibling: tools/desk
# resolves it through `replace ../../comms`, and it is stdlib-only.
COPY comms/ ./comms/
# The perfrec module (the shared perf-v1 writer) is the same kind of stdlib-only sibling:
# statusgen resolves it through `replace ../perfrec`, tools/desk through `replace ../../perfrec`.
COPY perfrec/ ./perfrec/
# The loopadmin module owns the shared process runner (graph-execution/26): tools/desk
# resolves it through `replace ../../loopadmin`, and it resolves perfrec the same way.
COPY loopadmin/ ./loopadmin/
# Test-support replacement module required when loading either module graph.
COPY gitquiet/ ./gitquiet/
COPY gitcore/ ./gitcore/
COPY deskcore ./deskcore/
COPY workflow/ ./workflow/
# The workspace module (the cell-workspace/v1 contract and its local adapter) is a stdlib-only
# sibling tools/desk resolves through `replace ../../workspace`.
COPY workspace/ ./workspace/
COPY statusgen/go.mod statusgen/go.sum ./statusgen/
COPY tools/desk/go.mod ./tools/desk/
RUN cd statusgen && go mod download

# Sources.
COPY statusgen/ ./statusgen/
COPY tools/desk/ ./tools/desk/

ENV CGO_ENABLED=0
ENV GOOS=$TARGETOS
ENV GOARCH=$TARGETARCH

# desk-tools: build every cmd under tools/desk/cmd/* with the SourceSHA / BuiltAt
# stamps release-desk uses (same -X targets as tools/desk/internal/deskkit).
RUN set -eux; \
    DESK_PKG="github.com/medici-finance/assay/tools/desk/internal/deskkit"; \
    LDFLAGS="-X ${DESK_PKG}.SourceSHA=${SOURCE_SHA} -X ${DESK_PKG}.BuiltAt=${BUILT_AT} -X ${DESK_PKG}.ReleaseTag=${VERSION} -X main.cellctlVersion=${VERSION}"; \
    mkdir -p /out; \
    cd tools/desk; \
    for cmd in ./cmd/*/; do \
        name="$(basename "$cmd")"; \
        echo "building desk-tools/$name"; \
        go build -trimpath -ldflags "$LDFLAGS" -o "/out/$name" "$cmd"; \
    done

# statusgen: build with the -X main.statusgenVersion stamp release-statusgen
# uses. In this COMBINED image statusgen is stamped with the image VERSION so it
# reports the same version the image is tagged with.
RUN set -eux; \
    cd statusgen; \
    go build -trimpath -ldflags "-X main.statusgenVersion=${VERSION}" -o /out/statusgen .

# bugs-gc: its own stdlib-only module (de-housed from the toolkit). No stamp —
# the tool carries no version var; the module source is the pin.
COPY tools/bugs-gc/ ./tools/bugs-gc/
RUN set -eux; \
    cd tools/bugs-gc; \
    go build -trimpath -o /out/bugs-gc .

# A maintainer-internal tool is intentionally not included in this image, so no
# build stage below references it. Everything this image ships is built above.

# ---- Final ----------------------------------------------------------------
# Small runtime: Alpine + bash + git + gh CLI + ca-certificates + file.
# github-cli lives in the Alpine community repo, so gh comes from apk — no
# third-party package repo needed — in the ghbin stage, as a binary only. `bash` is required, not a
# convenience: `statusgen verifyrun` executes every Verify row under
# `bash -o pipefail`, and `--in-container` re-invokes verifyrun INSIDE this
# image, so without a pipefail-capable bash on PATH every POSIX row records
# could-not-run (issue #1466). The per-desk images under containers/* already
# ship /bin/bash; this combined image now matches. `file` is required for the
# same could-not-run reason: Verify rows that assert a binary's format (the
# standard `file /tmp/*.exe` PE32-check shape, windows-port/00) exit 127
# without it (issue #1491) — absent every other tool this image ships, it is
# the one common "what kind of file is this" utility no Go/git/gh combination
# substitutes for.
# Release CI reuses the same binaries it publishes as Linux assets.
FROM scratch AS released
COPY --chmod=0755 .release-images/desk-tools/ /out/
FROM ${BINARY_STAGE} AS toolkit

# Git release archive verified against the upstream maintainer signature.
# Keep the version and checksum together when upgrading.
FROM alpine:3.21@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab AS gitbuild
USER root
ARG GIT_VERSION=2.56.1
ARG GIT_TARBALL_SHA256=f0b0bf89264b9bd2e1c640363e7529643989da76281600473c50745cd34a607f
RUN set -eux; \
    apk add --no-cache ca-certificates curl build-base linux-headers curl-dev expat-dev pcre2-dev xz zlib-dev
RUN set -eux; \
    curl -fsSL --proto '=https' --proto-redir '=https' \
        "https://www.kernel.org/pub/software/scm/git/git-${GIT_VERSION}.tar.xz" -o /tmp/git.txz; \
    echo "${GIT_TARBALL_SHA256}  /tmp/git.txz" | sha256sum -c -; \
    tar -C /tmp -xJf /tmp/git.txz; \
    cd "/tmp/git-${GIT_VERSION}"; \
    opts="prefix=/usr gitexecdir=/usr/lib/git-core NO_REGEX=NeedsStartEnd NO_OPENSSL=YesPlease NO_RUST=YesPlease NO_GETTEXT=YesPlease NO_TCLTK=YesPlease NO_PERL=YesPlease NO_PYTHON=YesPlease USE_LIBPCRE2=YesPlease"; \
    make -j"$(nproc)" $opts all; \
    make $opts DESTDIR=/out install; \
    test "$(/out/usr/bin/git version)" = "git version ${GIT_VERSION}"

# gh from the distro repository, taken as a binary only. The github-cli package
# declares a dependency on the distro git package, so installing it in the final
# stage would leave the distro git executables, helper tree and package record
# beside the source-built git. Only the gh binary (it needs just musl, which
# the final stage already has) is copied across; the package and its git dependency stay in this stage.
FROM alpine:3.21@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab AS ghbin
RUN set -eux; \
    apk add --no-cache github-cli; \
    test -x /usr/bin/gh

FROM alpine:3.21@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab

# The explicit /work bind mount may be owned by root on a Docker Desktop backend;
# trust ONLY that checkout (never `safe.directory=*`), keeping USER desk. The
# launcher (statusgen verifyincontainer.go) ALSO marks safe.directory=/work via
# per-run env — this system config is the second layer, so a direct
# `docker run <img> git …` against /work still works without the launcher.
RUN apk add --no-cache bash ca-certificates file libcurl expat pcre2 zlib \
    && addgroup -S desk \
    && adduser -S -G desk -h /home/desk desk

# No distro git is installed in this stage (gh arrives as a bare binary), so the
# source-built git owns /usr/bin and /usr/lib/git-core outright. The assertions
# below fail the build if distro git ever returns by any route: a package record,
# the distro helper tree, or a git helper outside the source-built tree.
COPY --from=gitbuild /out/usr/ /usr/
COPY --from=ghbin /usr/bin/gh /usr/bin/gh
RUN set -eu; \
    test "$(/usr/bin/git version)" = "git version 2.56.1"; \
    test -x /usr/lib/git-core/git-remote-https; \
    if apk info -e git | grep .; then echo "distro git package is installed" >&2; exit 1; fi; \
    if test -e /usr/libexec/git-core; then echo "distro git helper tree is present" >&2; exit 1; fi; \
    if find / -xdev -name 'git-remote-http*' -not -path '/usr/lib/git-core/*' | grep .; then echo "git-remote-http outside the source-built tree" >&2; exit 1; fi; \
    ldd /usr/lib/git-core/git-remote-https > /tmp/git-ldd; \
    if grep 'not found' /tmp/git-ldd; then exit 1; fi; \
    rm /tmp/git-ldd; \
    gh --version

RUN git config --system --add safe.directory /work

# Binaries onto PATH (desk-tools suite + statusgen + bugs-gc).
COPY --from=toolkit /out/ /usr/local/bin/

# Install-mode gate, the last layer-writing step: every path on PATH here is
# root:root, carries no set-id bit and is writable by root alone (no bit of
# mode 6022). A COPY from the build context keeps the checkout's mode unless it
# names --chmod, so a checkout made under umask 002 would otherwise ship
# group-writable binaries. A symlink fails too: its own mode says nothing about
# the file it points at. The root is tested to exist first: find on a missing
# root only writes to stderr, the pipeline's status is grep's, and the gate
# would pass on a tree it never read.
RUN set -eu; \
    test -d /usr/local/bin; \
    if find /usr/local/bin -xdev \( -type l -o -perm /6022 -o ! -user 0 -o ! -group 0 \) -print | grep .; then \
        echo "an installed path is a symlink, is set-id, is not root:root, or is writable by its group or others" >&2; \
        exit 1; \
    fi

# Re-declare in this stage so the OCI labels can read the build-args (ARG values
# do not cross stage boundaries).
ARG VERSION=dev
ARG SOURCE_SHA=unknown
ARG BUILT_AT=unknown
LABEL org.opencontainers.image.title="assay desk-tools" \
      org.opencontainers.image.description="house CI-runner tools: desk-tools suite + statusgen + bugs-gc, static Linux binaries on PATH" \
      org.opencontainers.image.source="https://github.com/medici-finance/assay" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${SOURCE_SHA}" \
      org.opencontainers.image.created="${BUILT_AT}" \
      org.opencontainers.image.licenses="Apache-2.0"

# CVE-2026-98432 stopgap: Go >= 1.24 opens MPTCP listeners by default; turn
# them off. A fragile stopgap only; patched node kernels are the real fix.
ENV GODEBUG=multipathtcp=0

USER desk
WORKDIR /home/desk

# No ENTRYPOINT on purpose: every binary is on PATH, so a tool is invoked
# directly, e.g. `docker run --rm <image> statusgen --version` or
# `docker run --rm <image> deskboard --version`. A bare `docker run <image>`
# falls through to this CMD, which prints what's inside and how to run it.
CMD ["/bin/sh", "-c", "echo 'assay house CI-runner tools (desk-tools + statusgen + bugs-gc)'; echo; echo 'Tools on PATH (/usr/local/bin):'; ls /usr/local/bin; echo; echo 'Run one directly, e.g.: docker run --rm <image> statusgen --version'"]
