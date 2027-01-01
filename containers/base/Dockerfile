# syntax=docker/dockerfile:1.27.1@sha256:4edf897a3ffa55b89f906fc8cc78afdb3f1834cc9c7083565e611a8a7d5fe99e

# =============================================================================
# assay desk-base — the shared base image every per-desk container builds FROM.
#
# WHAT'S INSIDE
#   - Go toolchain (pinned to the `go` line in tools/desk/go.mod) + Python 3 +
#     pip, so a desk session can build and run the toolkit and its scripts.
#   - The desk-tools binary suite + statusgen, COPY --from the already-published
#     desk-tools image (the Go tree is NOT re-compiled here — the compiled,
#     version-stamped binaries are reused).
#   - git, the gh CLI, and CA certificates — enough to drive the desk loops
#     against GitHub from inside the container. git is built from a pinned
#     upstream release (see GIT FLOOR below), not taken from bookworm.
#   - The assay plugin (skills, commands, hooks) baked from this repo's
#     plugins/assay/ into /opt/assay/plugin, so a desk session finds its skill
#     by public desk name.
#   - A first-run installer for the interactive agent CLI (see NODE / AGENT CLI
#     below) — the CLI itself is NOT baked into this public image.
#   - A non-root `desk` user and a declared VOLUME /work for persistent working
#     state (clones, worktrees, and the persistent parts of $HOME).
#
# WHAT'S DELIBERATELY ABSENT
#   - NO credentials of any kind. No App PEM, no GitHub token, no model-endpoint
#     API key is COPYed, ADDed, passed as a build-arg, or set as an ENV default.
#     An image layer is distributable; credentials arrive at RUNTIME only. That
#     runtime-injection contract is a separate brief; nothing here reads or
#     bakes a secret.
#
# BASE DISTRO — debian:bookworm-slim (glibc), NOT the Alpine (musl) base the
#   root desk-tools image uses. Reason: this image additionally runs the
#   interactive agent CLI (a Node program with native components) and installs
#   Python wheels (manylinux, glibc). musl breaks both; the desk-tools image can
#   stay on Alpine because it ships only static, CGO-off Go binaries with no such
#   needs. Rationale is recorded in containers/README.md.
#
# GIT FLOOR — git 2.41 or later (#2318). Verifier admission renders a file with
#   an eol or encoding conversion from the attested commit's own attributes via
#   `git --attr-source`, which arrived in git 2.41; an older git refuses the
#   home. bookworm ships git 2.39.5 and bookworm-backports carries no git, so
#   git is built from the upstream release tarball (version + sha256 pinned) in
#   the `gitbuild` stage, and only its install tree reaches the final image.
#   The git-floor-check step fails the build if the git on PATH is below the
#   floor or cannot render a converted file from a committed tree.
#
# PINS: every FROM, and the `# syntax=` frontend on line 1, names its image by
#   tag AND digest (`<name>:<tag>@sha256:…`), so a re-pushed tag cannot change
#   what is built; the tag is kept for the reader, the digest is what is
#   pulled. Both debian stages share one digest, because the git built in
#   `gitbuild` links against the final stage's libs.
#   The git, Go, gh and Node tarballs are each checked with `sha256sum -c`
#   against a pinned ARG, and unpacked by the very next command. The apt
#   packages are NOT pinned to exact bytes: apt takes the versions the
#   signed bookworm archive serves at build time. containers/README.md
#   ("Pins and checksums") lists every pin and the bump procedure;
#   tools/desk/internal/deskkit/basepins_test.go holds the reviewed values.
#
# PLATFORM: linux/amd64 first (single-arch by default); the arch-parameterised
#   RUN steps also build linux/arm64 under buildx.
# =============================================================================

# ---- Reused binary suite --------------------------------------------------
# Pin the already-published desk-tools image; its static binaries (desk-tools
# suite + statusgen) are copied into the final stage rather than recompiled.
ARG DESK_TOOLS_IMAGE=ghcr.io/medici-finance/assay/desk-tools:v1.0.113@sha256:dce172f624bd2bcd582d9f18cea0e37ea2048ce770c5a7cfa391f16a27f477ff
FROM ${DESK_TOOLS_IMAGE} AS desktools

# ---- git, built from a pinned upstream release ---------------------------
# Its own stage, so the compiler and the -dev packages never reach the final
# image. The tarball is checked against a pinned sha256 before it is unpacked.
# To bump: verify the signature on
# https://www.kernel.org/pub/software/scm/git/sha256sums.asc (kernel.org's
# checksum autosigner key), or the release's own `git-<version>.tar.sign`
# (made over the uncompressed tar, by the git maintainer's release key), BEFORE
# copying anything from it. Then set both ARGs from the release's entry and add
# the same pair to knownGitTarballs in
# tools/desk/internal/deskkit/gitfloor_test.go, and set the same two ARGs in
# images/verify-runner/Dockerfile (a test requires the two pairs to match).
FROM debian:bookworm-slim@sha256:7c7b2c966bc9ee8cedfeef67e0e279108992c77681fa595db4a9d65c06ccc587 AS gitbuild
ARG GIT_VERSION=2.56.1
ARG GIT_TARBALL_SHA256=f0b0bf89264b9bd2e1c640363e7529643989da76281600473c50745cd34a607f
ENV DEBIAN_FRONTEND=noninteractive
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        gcc \
        libc6-dev \
        libcurl4-gnutls-dev \
        libexpat1-dev \
        libpcre2-dev \
        make \
        xz-utils \
        zlib1g-dev; \
    rm -rf /var/lib/apt/lists/*
RUN set -eux; \
    curl -fsSL --proto '=https' --proto-redir '=https' --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 \
        "https://www.kernel.org/pub/software/scm/git/git-${GIT_VERSION}.tar.xz" -o /tmp/git.txz; \
    echo "${GIT_TARBALL_SHA256}  /tmp/git.txz" | sha256sum -c -; \
    tar -C /tmp -xJf /tmp/git.txz; \
    cd "/tmp/git-${GIT_VERSION}"; \
    # NO_OPENSSL: hashing uses git's own sha1dc/sha256 code and https goes
    # through libcurl (GnuTLS), so no OpenSSL is linked or shipped. NO_RUST:
    # Rust is still optional in this release, so no cargo toolchain is fetched.
    opts="prefix=/usr/local NO_OPENSSL=YesPlease NO_RUST=YesPlease NO_GETTEXT=YesPlease NO_TCLTK=YesPlease NO_PERL=YesPlease NO_PYTHON=YesPlease USE_LIBPCRE2=YesPlease"; \
    make -j"$(nproc)" $opts all; \
    make $opts DESTDIR=/out install; \
    /out/usr/local/bin/git version

# ---- Base -----------------------------------------------------------------
# Same digest as the gitbuild stage (see PINS above).
FROM debian:bookworm-slim@sha256:7c7b2c966bc9ee8cedfeef67e0e279108992c77681fa595db4a9d65c06ccc587

# Target arch. Defaulted so a plain `docker build` produces linux/amd64 without
# buildx; a buildx build overrides TARGETARCH per platform.
ARG TARGETARCH=amd64

# Pinned toolchain versions, each with the sha256 of its linux tarball for both
# architectures the image builds for. Every value comes from the vendor's own
# published checksums (see containers/README.md, "Pins and checksums").
#   GO_VERSION  — the fleet's single Go toolchain; every go.mod declares
#                 `go 1.27.0` (#2918).
#                 Checksums: https://go.dev/dl/?mode=json&include=all
#   GH_VERSION  — pinned gh CLI release.
#                 Checksums: the release's gh_<version>_checksums.txt
#   NODE_VERSION — Node LTS; the runtime the interactive agent CLI installs onto.
#                 Checksums: https://nodejs.org/dist/v<version>/SHASUMS256.txt
#                 (signed by the Node release keys: SHASUMS256.txt.asc)
ARG GO_VERSION=1.27.5
ARG GO_SHA256_AMD64=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
ARG GO_SHA256_ARM64=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb
ARG GH_VERSION=2.63.2
ARG GH_SHA256_AMD64=912fdb1ca29cb005fb746fc5d2b787a289078923a29d0f9ec19a0b00272ded00
ARG GH_SHA256_ARM64=0f31e2a8549c64b5c1679f0b99ce5e0dac7c91da9e86f6246adb8805b0f0b4bb
ARG NODE_VERSION=22.11.0
ARG NODE_SHA256_AMD64=83bf07dd343002a26211cf1fcd46a9d9534219aad42ee02847816940bf610a72
ARG NODE_SHA256_ARM64=6031d04b98f59ff0f7cb98566f65b115ecd893d3b7870821171708cdbaf7ae6e

# OCI label stamps, threaded through from CI (same pattern as the root
# Dockerfile). Defaults keep a plain local `docker build` working.
ARG VERSION=dev
ARG SOURCE_SHA=unknown
ARG BUILT_AT=unknown

ENV DEBIAN_FRONTEND=noninteractive

# System packages: CA certs, curl (to fetch pinned toolchains), the shared
# libraries the source-built git links against, Python 3 + pip + venv, and
# xz-utils (to unpack the Node tarball). bookworm's own `git` package is NOT
# installed: it is 2.39.5, below the floor. No third-party apt repo and no key
# material is added.
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        libcurl3-gnutls \
        libexpat1 \
        libpcre2-8-0 \
        python3 \
        python3-pip \
        python3-venv \
        xz-utils \
        zlib1g; \
    rm -rf /var/lib/apt/lists/*

# git from the gitbuild stage. The check script stays in the image so a running
# home can re-check itself. The floor is proven by the LAST RUN of this stage
# (GIT FLOOR CHECK below), so no later layer can bring in a git unchecked.
COPY --from=gitbuild /out/usr/local/ /usr/local/
COPY --chmod=0755 containers/scripts/git-floor-check.sh /usr/local/bin/git-floor-check

# Go toolchain, pinned, from the official distribution tarball, checked against
# its pinned sha256 before it is unpacked.
RUN set -eux; \
    case "${TARGETARCH}" in \
        amd64) sha="${GO_SHA256_AMD64}" ;; \
        arm64) sha="${GO_SHA256_ARM64}" ;; \
        *) echo "unsupported TARGETARCH: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    url="https://go.dev/dl/go${GO_VERSION}.linux-${TARGETARCH}.tar.gz"; \
    curl -fsSL --proto '=https' --proto-redir '=https' --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 "$url" -o /tmp/go.tgz; \
    echo "${sha}  /tmp/go.tgz" | sha256sum -c -; \
    tar -C /usr/local --no-same-owner -xzf /tmp/go.tgz; \
    rm /tmp/go.tgz; \
    /usr/local/go/bin/go version

# gh CLI, pinned, from the official release tarball, checked against its pinned
# sha256 before it is unpacked.
RUN set -eux; \
    case "${TARGETARCH}" in \
        amd64) sha="${GH_SHA256_AMD64}" ;; \
        arm64) sha="${GH_SHA256_ARM64}" ;; \
        *) echo "unsupported TARGETARCH: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    dir="gh_${GH_VERSION}_linux_${TARGETARCH}"; \
    url="https://github.com/cli/cli/releases/download/v${GH_VERSION}/${dir}.tar.gz"; \
    curl -fsSL --proto '=https' --proto-redir '=https' --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 "$url" -o /tmp/gh.tgz; \
    echo "${sha}  /tmp/gh.tgz" | sha256sum -c -; \
    tar -C /tmp -xzf /tmp/gh.tgz; \
    install -m 0755 "/tmp/${dir}/bin/gh" /usr/local/bin/gh; \
    rm -rf /tmp/gh.tgz "/tmp/${dir}"; \
    gh --version

# Node.js LTS, pinned, from the official distribution tarball, checked against
# its pinned sha256 before it is unpacked. This is the runtime for the
# interactive agent CLI; the CLI itself is installed at first run (see
# /usr/local/bin/install-agent-cli), NOT baked here.
RUN set -eux; \
    case "${TARGETARCH}" in \
        amd64) narch=x64 sha="${NODE_SHA256_AMD64}" ;; \
        arm64) narch=arm64 sha="${NODE_SHA256_ARM64}" ;; \
        *) echo "unsupported TARGETARCH: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    dir="node-v${NODE_VERSION}-linux-${narch}"; \
    url="https://nodejs.org/dist/v${NODE_VERSION}/${dir}.tar.xz"; \
    curl -fsSL --proto '=https' --proto-redir '=https' --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 "$url" -o /tmp/node.txz; \
    echo "${sha}  /tmp/node.txz" | sha256sum -c -; \
    # --no-same-owner: the tarball's files belong to uid 1001; without it they
    # (and the /usr/local directories they land in, git's among them) would
    # keep that owner.
    tar -C /usr/local --no-same-owner --strip-components=1 -xJf /tmp/node.txz; \
    rm /tmp/node.txz; \
    node --version; \
    npm --version

# Keep the suite at its existing paths and hard-link the pickup tools into
# the trusted directory in the same layer. Use the pinned upstream Git build and
# a fixed launcher for the one checksum-pinned gh installation.
RUN --mount=type=bind,from=desktools,source=/usr/local/bin,target=/mnt/suite \
    set -eu; \
    install -d -m 0755 /opt/desk-tools/bin; \
    for src in /mnt/suite/*; do \
        test -f "$src" && test ! -L "$src" && test -x "$src" || exit 1; \
        name=${src##*/}; \
        install -m 0755 "$src" "/usr/local/bin/$name"; \
        case "$name" in \
            statusgen|deskdispatch|deskgit|deskboard|deskdecision|deskread|desktoken) \
                ln "/usr/local/bin/$name" "/opt/desk-tools/bin/$name" ;; \
        esac; \
    done; \
    test ! -e /usr/bin/git; test ! -e /usr/bin/gh; \
    install -m 0755 /usr/local/bin/git /usr/bin/git; \
    printf '%s\n' '#!/bin/sh' 'exec /usr/local/bin/gh "$@"' > /usr/bin/gh; \
    chmod 0755 /usr/bin/gh

# The assay plugin baked from this repo: skills, commands, hooks. A desk session
# finds its skill by public desk name under /opt/assay/plugin/skills. The
# symbolic mode keeps each hook and script executable and every file writable by
# root alone, whatever mode the checkout gave it.
COPY --chmod=u=rwX,go=rX plugins/assay/ /opt/assay/plugin/

# Bounded compatibility launcher; existing shell defaults and credential preflight stay.
COPY --chmod=0755 containers/k8s/compatibility/desk-session.sh /usr/local/bin/desk-session
COPY --chmod=0755 containers/k8s/compatibility/desk-session.py /usr/local/lib/assay/desk-session.py

# Non-root user. Home is routed onto the persistent volume (see ENV below) so
# the parts of $HOME that must survive a container restart live on /work.
# UID/GID 999 are PINNED, not left to system-ID allocation: the Kubernetes
# manifests (containers/k8s/base/*.yaml) run as 999:999 with fsGroup 999, so the
# number is a contract with them. groupadd/useradd fail if 999 is already taken,
# and the id check fails the build if the account resolves to anything else.
# tools/desk/internal/deskkit/deskuid_test.go holds this line and the manifests
# to the same value on every PR.
RUN set -eux; \
    groupadd --system --gid 999 desk; \
    useradd --system --uid 999 --gid desk --create-home --home-dir /home/desk --shell /bin/bash desk; \
    test "$(id -u desk):$(id -g desk)" = "999:999"

# First-run installer for the interactive agent CLI. The CLI is proprietary and
# is NOT redistributed inside this public image; this script installs it into
# the persistent /work volume (via the npm prefix set below) so it persists
# across restarts. See containers/README.md for the licence decision.
RUN set -eux; \
    printf '%s\n' \
        '#!/bin/sh' \
        '# Install the interactive agent CLI into the persistent /work volume.' \
        '# The CLI is NOT baked into the public image (licence); it is installed' \
        '# here at first run and persists via the npm prefix under /work.' \
        'set -eu' \
        ': "${AGENT_CLI_PACKAGE:=@anthropic-ai/claude-code}"' \
        ': "${AGENT_CLI_VERSION:=latest}"' \
        'echo "Installing ${AGENT_CLI_PACKAGE}@${AGENT_CLI_VERSION} into ${NPM_CONFIG_PREFIX} ..."' \
        'npm install -g "${AGENT_CLI_PACKAGE}@${AGENT_CLI_VERSION}"' \
        'echo "Installed. ${NPM_CONFIG_PREFIX}/bin is already on PATH."' \
        > /usr/local/bin/install-agent-cli; \
    chmod 0755 /usr/local/bin/install-agent-cli

# Persistent working state lives on /work. Route $HOME and the XDG / toolchain
# caches under it so clones, worktrees, the go build cache, the npm-global
# prefix, and the persistent bits of desk config all survive a restart.
#   HOME=/work            — e.g. ~/.config/assay (minted-token cache) -> /work/.config/assay
#   NPM_CONFIG_PREFIX     — the agent CLI installs under /work and stays there
#   GOPATH / GOCACHE      — go module + build caches on the volume
ENV HOME=/work \
    XDG_CONFIG_HOME=/work/.config \
    XDG_CACHE_HOME=/work/.cache \
    XDG_DATA_HOME=/work/.local/share \
    XDG_STATE_HOME=/work/.local/state \
    GOPATH=/work/go \
    GOCACHE=/work/.cache/go-build \
    NPM_CONFIG_PREFIX=/work/.npm-global \
    ASSAY_PLUGIN_DIR=/opt/assay/plugin \
    PATH=/opt/desk-tools/bin:/usr/local/go/bin:/work/.npm-global/bin:/work/go/bin:/usr/local/bin:/usr/bin:/bin

# Create /work owned by desk BEFORE declaring the volume, so a fresh named
# volume inherits desk ownership. VOLUME marks it as persistent working state.
RUN set -eux; \
    mkdir -p /work; \
    chown desk:desk /work

# GIT FLOOR CHECK: the last RUN of the final stage, on the final PATH, so no
# later layer can bring in a git unchecked. It proves every git on PATH is 2.41
# or later and that `--attr-source` renders a converted file from a committed
# tree; a change that brings an older git fails HERE, at build time, instead of
# shipping verifier homes that refuse admission. The test -x lines make a
# missing binary fail (ldd alone would print its error to stderr and let the
# grep pass); the ldd check catches a shared library the apt list above stopped
# providing (git-remote-http carries the libcurl link). /usr/local must be
# root-owned throughout, since git now lives there. Nothing installed under
# /usr/local or /opt/assay may be set-id or writable by its group or others (no
# bit of mode 6022): a COPY from the build context keeps the checkout's mode
# unless it names --chmod, so a checkout made under umask 002 would otherwise
# ship group-writable files on PATH. Both roots are tested to exist first: find
# on a missing root only writes to stderr, the pipeline's status is grep's, and
# the gate would pass on a tree it never read. Any symlink under /opt/assay
# fails, since its own mode says nothing about its target. /usr/local holds
# legitimate in-root links (the node archive's npm, npx and corepack, and
# base-files' /usr/local/man), so there a link fails only if it dangles or
# resolves outside /usr/local, whose files the first find already checks.
RUN set -eux; \
    test "$(/usr/local/bin/git version)" = "git version 2.56.1"; \
    test -x /usr/local/bin/git; \
    test -x /usr/local/libexec/git-core/git-remote-http; \
    if ldd /usr/local/bin/git /usr/local/libexec/git-core/git-remote-http | grep 'not found'; then \
        echo "source-built git is missing a shared library" >&2; \
        exit 1; \
    fi; \
    if find /usr/local -xdev \( ! -user 0 -o ! -group 0 \) -print | grep .; then \
        echo "/usr/local holds files not owned by root:root" >&2; \
        exit 1; \
    fi; \
    test -d /usr/local; \
    test -d /opt/assay; \
    if find /usr/local -xdev ! -type l \( -perm /6022 -o ! -user 0 -o ! -group 0 \) -print | grep .; then \
        echo "an installed file is set-id, is not root:root, or is writable by its group or others" >&2; \
        exit 1; \
    fi; \
    if find /usr/local -xdev -xtype l -print | grep .; then \
        echo "a symlink under /usr/local dangles" >&2; \
        exit 1; \
    fi; \
    if find /usr/local -xdev -type l -exec realpath -m {} + | grep -v '^/usr/local/'; then \
        echo "a symlink under /usr/local resolves outside it" >&2; \
        exit 1; \
    fi; \
    test "$(command -v statusgen)" = /opt/desk-tools/bin/statusgen; \
    test -x /usr/local/bin/gh; test ! -L /usr/local/bin/gh; \
    ( export PATH=/opt/desk-tools/bin:/usr/bin:/bin; \
      for name in gh git statusgen deskdispatch deskgit deskboard; do \
          case "$name" in gh|git) bin=/usr/bin/$name ;; *) bin=/opt/desk-tools/bin/$name ;; esac; \
          test "$(command -v "$name")" = "$bin"; \
          test -f "$bin"; test -x "$bin"; \
          current=$bin; \
          while test "$current" != /; do \
              test ! -L "$current"; \
              test "$(stat -c %u:%g "$current")" = 0:0; \
              mode=$(stat -c %a "$current"); \
              test "$((0$mode & 06022))" = 0; \
              current=$(dirname "$current"); \
          done; \
          "$bin" --version; \
      done; \
      test -x "$(git --exec-path)/git-remote-https" ); \
    if find /opt/assay -xdev \( -type l -o -perm /6022 -o ! -user 0 -o ! -group 0 \) -print | grep .; then \
        echo "a path under /opt/assay is a symlink, is set-id, is not root:root, or is writable by its group or others" >&2; \
        exit 1; \
    fi; \
    git-floor-check
VOLUME /work

# OCI labels — same pattern as the root Dockerfile.
LABEL org.opencontainers.image.title="assay desk-base" \
      org.opencontainers.image.description="Shared base for the assay desk container images: Go + Python 3, git + gh, the desk-tools suite + statusgen, and the assay plugin, on a non-root user with a persistent /work volume. No credentials in any layer." \
      org.opencontainers.image.source="https://github.com/medici-finance/assay" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${SOURCE_SHA}" \
      org.opencontainers.image.created="${BUILT_AT}" \
      org.opencontainers.image.licenses="Apache-2.0"

USER desk
WORKDIR /work

# No ENTRYPOINT: this is a base. Per-desk images set ASSAY_DESK and the desk
# boot entrypoint on top. A bare `docker run` of the base drops into a shell.
CMD ["/bin/bash"]

# Disable next-prompt generation for interactive and scheduled Claude processes.
ENV CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION=false

# CVE-2026-98432 stopgap: Go >= 1.24 opens MPTCP listeners by default; turn
# them off. A fragile stopgap only; patched node kernels are the real fix.
ENV GODEBUG=multipathtcp=0
