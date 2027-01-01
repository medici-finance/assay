# The release's own statusgen bytes plus the fleet's digest-pinned toolchain.
#
# PLATFORMS - linux/amd64 and linux/arm64 (#4323). The release builds this file
#   once per platform and publishes one image index over both, so an arm64 host
#   runs it natively instead of under amd64 emulation. RUNNER_BASE is a
#   multi-platform index digest, so each build takes that platform's base. The
#   tool checksums below are pinned per TARGETARCH and any other arch fails the
#   build. statusgen is the release asset statusgen-linux-${TARGETARCH}, staged
#   by tools/release/images.py, so a platform without one fails at its COPY.
#
# GIT FLOOR - git 2.41 or later at /usr/bin/git (#4207). The admitted verify
#   runner calls /usr/bin/git with a fixed PATH and renders a converted file from
#   the attested commit's own attributes via `git --attr-source`, which arrived in
#   git 2.41. The bookworm git is 2.39.5, so this image builds git from the
#   upstream release tarball in the `gitbuild` stage, from the SAME pinned
#   version and sha256 as containers/base/Dockerfile (#2318): one git for the
#   fleet, not a second pin that can drift. Only the install tree reaches the
#   final image, over the distro git, which is purged. The last RUN of the final
#   stage runs containers/scripts/git-floor-check.sh with the runner's fixed
#   PATH, so a git below the floor fails the build instead of shipping.
#   tools/desk/internal/deskkit/verifyrunner_gitfloor_test.go holds the pair to
#   the base image's and holds the check in place.
#
# One reference for both stages: git is built against the libraries of the very
# image it ships in, so the two stages cannot be bumped apart.
ARG RUNNER_BASE=golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e

# ---- git, built from the fleet's pinned upstream release -----------------
# Its own stage, so the -dev packages never reach the final image. The tarball
# is checked against the pinned sha256 before it is unpacked. The pair below is
# copied from containers/base/Dockerfile; to bump it, follow the "To bump" note
# above that file's gitbuild stage and change both Dockerfiles in one change.
FROM ${RUNNER_BASE} AS gitbuild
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
    # prefix=/usr: the runner calls /usr/bin/git, and the install tree replaces
    # the distro git file for file. NO_OPENSSL: hashing uses git's own
    # sha1dc/sha256 code and https goes through libcurl (GnuTLS), so no OpenSSL
    # is linked or shipped. NO_RUST: Rust is still optional in this release, so
    # no cargo toolchain is fetched.
    opts="prefix=/usr NO_OPENSSL=YesPlease NO_RUST=YesPlease NO_GETTEXT=YesPlease NO_TCLTK=YesPlease NO_PERL=YesPlease NO_PYTHON=YesPlease USE_LIBPCRE2=YesPlease"; \
    make -j"$(nproc)" $opts all; \
    make $opts DESTDIR=/out install; \
    /out/usr/bin/git version

# ---- node and npm, from the fleet's pinned upstream release (#9193) --------
# Rows that run a page's script, and the npm staging step (#7572), need Node 22
# or later and its npm; bookworm ships Node 18. This stage fetches the SAME
# pinned release and per-arch sha256 as containers/base/Dockerfile (one Node for
# the fleet, not a second pin that can drift) and compares the archive with the
# pin before it is unpacked; a mismatch, an unpinned platform or another version
# fails the build. Each sha256 is the upstream SHASUMS256.txt entry, verified
# with gpgv against the Node.js release keys when it was pinned (the bump
# procedure is in containers/README.md). Only the node binary and the npm
# package leave this stage: no corepack, no npx, no headers, no globally
# installed package, and xz-utils stays here. To bump, change both Dockerfiles
# and tools/desk/internal/deskkit/basepins_test.go in one change;
# tools/desk/internal/deskkit/verifyrunner_node_test.go holds the three in step.
# The checksum ARGs are spelled <TOOL>_<ARCH>_SHA256 here, like
# GIT_TARBALL_SHA256 above; containers/base spells the same values
# NODE_SHA256_<ARCH>.
FROM ${RUNNER_BASE} AS nodefetch
ARG TARGETARCH
ARG NODE_VERSION=22.11.0
ARG NODE_AMD64_SHA256=83bf07dd343002a26211cf1fcd46a9d9534219aad42ee02847816940bf610a72
ARG NODE_ARM64_SHA256=6031d04b98f59ff0f7cb98566f65b115ecd893d3b7870821171708cdbaf7ae6e
ENV DEBIAN_FRONTEND=noninteractive
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends xz-utils; \
    rm -rf /var/lib/apt/lists/*
RUN set -eu; \
    case "${TARGETARCH:-}" in \
      amd64) node_arch=x64 node_sha="${NODE_AMD64_SHA256}" ;; \
      arm64) node_arch=arm64 node_sha="${NODE_ARM64_SHA256}" ;; \
      *) echo "verify-runner: no pinned node checksum for '${TARGETARCH:-}'" >&2; exit 1 ;; \
    esac; \
    curl -fsSL --proto '=https' --proto-redir '=https' --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 --tlsv1.2 -o /tmp/node.txz \
      "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-${node_arch}.tar.xz"; \
    echo "${node_sha}  /tmp/node.txz" | sha256sum -c -; \
    mkdir /tmp/node; \
    tar -C /tmp/node --no-same-owner --strip-components=1 -xJf /tmp/node.txz; \
    install -d -m 0755 /out/bin /out/lib/nodejs; \
    install -m 0755 /tmp/node/bin/node /out/bin/node; \
    cp -R /tmp/node/lib/node_modules/npm /out/lib/nodejs/npm; \
    printf '#!/bin/sh\nexec /usr/local/bin/node /usr/local/lib/nodejs/npm/bin/npm-cli.js "$@"\n' > /out/bin/npm; \
    chmod 0755 /out/bin/npm; \
    chmod -R go-w /out; \
    test "$(/out/bin/node --version)" = "v${NODE_VERSION}"

# ---- deskread and deskgit --------------------------------------------------
# statusgen starts both, and only from its own folder, never from PATH. They are
# built here from the release checkout, for this platform, with the stamps the
# desk-tools release gives them: the release publishes no arm64 suite to copy.
FROM ${RUNNER_BASE} AS desktools
ARG VERSION=dev
ARG SOURCE_SHA=unknown
ARG BUILT_AT=unknown
WORKDIR /src
COPY comms/ ./comms/
COPY deskcore/ ./deskcore/
COPY forgeread/ ./forgeread/
COPY gitcore/ ./gitcore/
COPY gitquiet/ ./gitquiet/
COPY loopadmin/ ./loopadmin/
COPY perfrec/ ./perfrec/
COPY workflow/ ./workflow/
COPY workspace/ ./workspace/
COPY statusgen/ ./statusgen/
COPY tools/desk/ ./tools/desk/
RUN set -eux; \
    pkg="github.com/medici-finance/assay/tools/desk/internal/deskkit"; \
    cd tools/desk; mkdir -p /out; \
    CGO_ENABLED=0 GOWORK=off GOTOOLCHAIN=local go build -trimpath -o /out/ \
      -ldflags "-X ${pkg}.SourceSHA=${SOURCE_SHA} -X ${pkg}.BuiltAt=${BUILT_AT} -X ${pkg}.ReleaseTag=${VERSION}" \
      ./cmd/deskread ./cmd/deskgit

# ---- The runner ------------------------------------------------------------
FROM ${RUNNER_BASE}
# Dependency admission and update policy: issue #3469. Install only at build time.
# Exact direct versions fail closed if the archive changes; review a pin update.
# The distro git (2.39.5) is purged here, before packages.txt is written, so that
# file does not list a git the image does not run; the source-built git below is
# not a Debian package and is not listed in it. Its runtime libraries (libcurl3-
# gnutls, libexpat1, libpcre2-8-0, zlib1g) stay installed: purge, without
# --auto-remove, removes only the named packages.
#
# Row tools (#4684, #4318): rows run with no network, so a tool a row or the code
# under test shells out to must already be here. jq, shellcheck and tmux are
# Debian packages with exact pins; their risk summary is issue #4771 (not #3469).
# ripgrep (#4811) is one more exact Debian pin, for the `rg -q` named-PASS guard
# that ends many Verify rows; its risk summary is issue #8867, and it pulls in no
# package the base does not already ship. check.py proves each one runs.
#
# pdftotext, for rows that read a rendered PDF's text: Debian poppler-utils, an
# exact pin, plus exactly the 27 bookworm packages it pulls in on amd64 and
# arm64, each pinned below the direct pin. Its risk summary is issue #9054.
# node is no longer a Debian package here: bookworm's nodejs is Node 18, below
# the Node 22 floor the npm staging step needs, so node and npm come from the
# `nodefetch` stage instead (#9193).
#
# PostgreSQL 15 server binaries (initdb, postgres, pg_ctl under
# /usr/lib/postgresql/15/bin, not on PATH) for the witness probe and the in-namespace
# row lane. Their risk summary is issue #8392, which admits postgresql-15 and exactly
# the 13 bookworm packages it pulls in, each pinned below, on amd64 and arm64. The
# image holds binaries only: before configure, createcluster.d turns off the default
# cluster and policy-rc.d (removed again here) denies every service start; after it,
# the enable links and the generated snakeoil key, certificate and hash link are deleted
# in this same layer, so none of them reaches any layer. The tests after the install fail
# the build if the policy file, a cluster, a data directory, an enable link, a private key
# or a dangling certificate link is left.
RUN apt-get update \
 && mkdir -p /etc/postgresql-common/createcluster.d \
 && echo 'create_main_cluster = false' \
      > /etc/postgresql-common/createcluster.d/no-main-cluster.conf \
 && printf '#!/bin/sh\nexit 101\n' > /usr/sbin/policy-rc.d \
 && chmod 0755 /usr/sbin/policy-rc.d \
 && apt-get install -y --no-install-recommends \
      python3-yaml=6.0-3+b2 \
      python3-jsonschema=4.10.3-1 \
      jq=1.6-2.1+deb12u3 \
      shellcheck=0.9.0-1 \
      tmux=3.3a-3 \
      ripgrep=13.0.0-4+b2 \
      poppler-utils=22.12.0-2+deb12u3 \
      libpoppler126=22.12.0-2+deb12u3 \
      libcairo2=1.16.0-7 \
      libpixman-1-0=0.42.2-1 \
      libfontconfig1=2.14.1-4 \
      fontconfig-config=2.14.1-4 \
      fonts-dejavu-core=2.37-6 \
      libfreetype6=2.12.1+dfsg-5+deb12u4 \
      libpng16-16=1.6.39-2+deb12u6 \
      libjpeg62-turbo=1:2.1.5-2 \
      libopenjp2-7=2.5.0-2+deb12u3 \
      libtiff6=4.5.0-6+deb12u5 \
      libwebp7=1.2.4-0.2+deb12u1 \
      libjbig0=2.1-6.1 \
      libdeflate0=1.14-1 \
      liblerc4=4.0.0+ds-2 \
      liblcms2-2=2.14-2+deb12u1 \
      libnss3=2:3.87.1-1+deb12u4 \
      libnspr4=2:4.35-1 \
      libx11-6=2:1.8.4-2+deb12u2 \
      libx11-data=2:1.8.4-2+deb12u2 \
      libxcb1=1.15-1 \
      libxcb-render0=1.15-1 \
      libxcb-shm0=1.15-1 \
      libxau6=1:1.0.9-1 \
      libxdmcp6=1:1.1.2-3 \
      libxext6=2:1.3.4-1+b1 \
      libxrender1=1:0.9.10-1.1 \
      postgresql-15=15.20-0+deb12u1 \
      postgresql-client-15=15.20-0+deb12u1 \
      libpq5=15.20-0+deb12u1 \
      postgresql-common=248+deb12u2 \
      postgresql-client-common=248+deb12u2 \
      ssl-cert=1.1.2 \
      libjson-perl=4.10000-1 \
      libc-l10n=2.36-9+deb12u14 \
      locales=2.36-9+deb12u14 \
      libicu72=72.1-3+deb12u1 \
      libxml2=2.9.14+dfsg-1.3~deb12u6 \
      libz3-4=4.8.12-3.1 \
      libllvm14=1:14.0.6-12 \
      libxslt1.1=1.1.35-1+deb12u4 \
 && rm -f /usr/sbin/policy-rc.d \
      /etc/ssl/private/ssl-cert-snakeoil.key /etc/ssl/certs/ssl-cert-snakeoil.pem \
      /etc/systemd/system/multi-user.target.wants/postgresql.service \
      /etc/rc?.d/[KS][0-9][0-9]postgresql \
 && find /etc/ssl/certs -maxdepth 1 -lname ssl-cert-snakeoil.pem -delete \
 && test ! -e /usr/sbin/policy-rc.d \
 && test ! -e /etc/postgresql/15 \
 && test ! -e /var/lib/postgresql/15 \
 && test -z "$(find /etc/postgresql /var/lib/postgresql -mindepth 1)" \
 && test -z "$(find /etc/ssl/private -type f)" \
 && test -z "$(find /etc/ssl -xtype l)" \
 && test -z "$(find /etc/systemd/system /etc/rc?.d -name '*postgresql*')" \
 && apt-get purge -y git git-man \
 && mkdir -p /usr/local/share/verify-runner \
 && dpkg-query -W -f='${binary:Package}=${Version}\n' \
      > /usr/local/share/verify-runner/packages.txt \
 && rm -rf /var/lib/apt/lists/*

# Rows run with no network and a read-only root, so everything they resolve is
# provisioned here, at build time only.
#
# Offline packaging-check tools, at the exact versions containers/k8s/check.py
# requires. Tool assessment: issue #3725. Each archive is compared with the
# sha256 pinned below before it is unpacked; a mismatch, an unpinned platform or
# a version other than the pinned one fails the build.
ARG TARGETARCH
RUN set -eu; \
    case "${TARGETARCH:-}" in \
      amd64) gl_arch=x64 \
             kustomize_sha=cb9e31198d3f63b44848bd0afc4c8efc56e6cfef9c93a4a39a211940e6decd61 \
             kubeconform_sha=9bc2bffbf71f261128533edaf912153948b7ff238f9a531ae6d34466ec287883 \
             gitleaks_sha=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb ;; \
      arm64) gl_arch=arm64 \
             kustomize_sha=9867b76482cfc6d25b546abc1d2b5a32bd137505aba640649b4b378f64f6d68f \
             kubeconform_sha=1f53fc8e81258197a35e8603054162a5af1de8c5af13746c71ab680d9534ed87 \
             gitleaks_sha=e4a487ee7ccd7d3a7f7ec08657610aa3606637dab924210b3aee62570fb4b080 ;; \
      *) echo "verify-runner: no pinned tool checksums for '${TARGETARCH:-}'" >&2; exit 1 ;; \
    esac; \
    fetch() { \
      curl -fsSL --proto '=https' --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 --tlsv1.2 -o /tmp/tool.tar.gz "$1"; \
      echo "$2  /tmp/tool.tar.gz" | sha256sum -c -; \
      tar -xzf /tmp/tool.tar.gz -C /usr/local/bin --no-same-owner "$3"; \
      chmod 0755 "/usr/local/bin/$3"; \
      rm -f /tmp/tool.tar.gz; \
    }; \
    fetch "https://github.com/kubernetes-sigs/kustomize/releases/download/kustomize%2Fv5.8.3/kustomize_v5.8.3_linux_${TARGETARCH}.tar.gz" \
      "$kustomize_sha" kustomize; \
    fetch "https://github.com/yannh/kubeconform/releases/download/v0.8.0/kubeconform-linux-${TARGETARCH}.tar.gz" \
      "$kubeconform_sha" kubeconform; \
    fetch "https://github.com/gitleaks/gitleaks/releases/download/v8.30.1/gitleaks_8.30.1_linux_${gl_arch}.tar.gz" \
      "$gitleaks_sha" gitleaks; \
    test "$(kustomize version)" = v5.8.3; \
    test "$(kubeconform -v)" = v0.8.0; \
    test "$(gitleaks version)" = 8.30.1

# mikefarah yq (#5531), the Go YAML processor rows call as `yq` to convert Job
# templates and fixtures; check.py proves it runs and is the mikefarah build.
# It is a single static binary, not an archive: the download is compared with
# the sha256 pinned below for this platform before it is installed, and a
# mismatch, an unpinned platform or a version other than v4.54.1 fails the
# build. Each sha256 is the SHA-256 column of the upstream release's checksums
# file, matched against the downloaded asset when it was pinned. Risk summary:
# issue #5531. tools/desk/internal/deskkit/verifyrunner_yq_test.go holds the pin
# and the check in place.
RUN set -eu; \
    case "${TARGETARCH:-}" in \
      amd64) yq_sha=8e34fc298390875de416e6a4afcb8cabeceb25d9aa8506c1a2f9353cf702ea5f ;; \
      arm64) yq_sha=189088da0c6429ec5178dfaab1a114805f6cab0b61b165ab236efedf1d57a71b ;; \
      *) echo "verify-runner: no pinned yq checksum for '${TARGETARCH:-}'" >&2; exit 1 ;; \
    esac; \
    curl -fsSL --proto '=https' --proto-redir '=https' --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 --tlsv1.2 -o /tmp/yq \
      "https://github.com/mikefarah/yq/releases/download/v4.54.1/yq_linux_${TARGETARCH}"; \
    echo "${yq_sha}  /tmp/yq" | sha256sum -c -; \
    install -o 0 -g 0 -m 0755 /tmp/yq /usr/local/bin/yq; \
    rm -f /tmp/yq; \
    test "$(yq --version)" = 'yq (https://github.com/mikefarah/yq/) version v4.54.1'

# Go module cache for every module root the manifest below lists: tools/desk
# (which also requires the gopkg.in/yaml.v3 module the containers/k8s YAML
# adapter runs on), statusgen, which tools/desk tests build from source, and
# each other tracked module with requirements of its own, so a row that builds
# qualgen or workflow offline resolves too. Only module files are copied; the
# downloads are checked against each module's go.sum. Rows need no proxy, and
# the cache stays read-only and world-readable for a non-root row user.
#
# The roots come from the source's own images/verify-runner/go-module-roots.txt,
# copied in and read by the loop below: it is the one list, so no root is named
# here.
#
# The cache matches the go.mod files of THIS build's source. A tree verified
# later may require versions this cache does not hold, and offline rows cannot
# fetch them (#4683). `statusgen verifyrun` therefore downloads the tree's own
# modules on the host, and a pod gets a staged cache mounted read-only. A check
# that stops on a missing module is unknown, never failed.
ENV GOMODCACHE=/go/pkg/mod
COPY --chmod=0644 images/verify-runner/go-module-roots.txt /usr/local/share/verify-runner/go-module-roots.txt
COPY tools/desk/go.mod tools/desk/go.sum /tmp/modsrc/tools/desk/
COPY statusgen/go.mod statusgen/go.sum /tmp/modsrc/statusgen/
COPY qualgen/go.mod qualgen/go.sum /tmp/modsrc/qualgen/
COPY workflow/go.mod workflow/go.sum /tmp/modsrc/workflow/
COPY gitcore/go.mod gitcore/go.sum /tmp/modsrc/gitcore/
COPY loopadmin/go.mod loopadmin/go.sum /tmp/modsrc/loopadmin/
COPY cellconfig/go.mod cellconfig/go.sum /tmp/modsrc/cellconfig/
COPY fleet/go.mod fleet/go.sum /tmp/modsrc/fleet/
COPY tools/bugs-gc/go.mod tools/bugs-gc/go.sum /tmp/modsrc/tools/bugs-gc/
COPY tools/freshness/go.mod tools/freshness/go.sum /tmp/modsrc/tools/freshness/
COPY tools/intake-eval/go.mod tools/intake-eval/go.sum /tmp/modsrc/tools/intake-eval/
COPY tools/loopresolve/go.mod tools/loopresolve/go.sum /tmp/modsrc/tools/loopresolve/
COPY tools/metrics-harvest/go.mod tools/metrics-harvest/go.sum /tmp/modsrc/tools/metrics-harvest/
COPY tools/pairedversions/go.mod tools/pairedversions/go.sum /tmp/modsrc/tools/pairedversions/
COPY tools/plugindrift/go.mod tools/plugindrift/go.sum /tmp/modsrc/tools/plugindrift/
COPY tools/skillslint/go.mod tools/skillslint/go.sum /tmp/modsrc/tools/skillslint/
COPY tools/winparity/go.mod tools/winparity/go.sum /tmp/modsrc/tools/winparity/
COPY comms/go.mod /tmp/modsrc/comms/
COPY deskcore/go.mod /tmp/modsrc/deskcore/
COPY forgeread/go.mod /tmp/modsrc/forgeread/
COPY gitquiet/go.mod /tmp/modsrc/gitquiet/
COPY perfrec/go.mod /tmp/modsrc/perfrec/
COPY workspace/go.mod /tmp/modsrc/workspace/
RUN set -eu; \
    export GOWORK=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local; \
    while read -r root; do \
        case "$root" in ''|'#'*) continue ;; esac; \
        (cd "/tmp/modsrc/$root" && go mod download); \
    done < /usr/local/share/verify-runner/go-module-roots.txt; \
    rm -rf /tmp/modsrc /root/.cache

COPY --chmod=0755 .release-images/verify-runner/statusgen-linux-${TARGETARCH} /usr/local/bin/statusgen
COPY --from=desktools --chown=0:0 --chmod=0755 /out/deskread /out/deskgit /usr/local/bin/

# git from the gitbuild stage, over /usr. The check script stays in the image so a
# running home can re-check itself. Every COPY from the build context into an
# installed path names its mode with --chmod, so the image never inherits the
# checkout's mode bits; the install-mode gate in the last RUN fails the build
# on any one that does not.
COPY --from=gitbuild /out/usr/ /usr/
# node and npm from the nodefetch stage (#9193): the node binary and an npm
# wrapper under /usr/local/bin, the npm package under /usr/local/lib/nodejs.
COPY --from=nodefetch --chown=0:0 /out/ /usr/local/
COPY --chmod=0755 containers/scripts/git-floor-check.sh /usr/local/bin/git-floor-check

# The cluster backend's fixed entrypoints. An admission policy that pins each
# container's command (or the absence of one) to a single script path can only
# admit a Job whose scripts are already in the image, so they ship here, at a
# fixed path, root-owned and not writable by the non-root row user. Each one
# prints its usage and exits 2 when run with no argument; check.py proves that
# by executing each path directly. The image's ENTRYPOINT and CMD are unchanged.
COPY images/verify-runner/stage-source.sh images/verify-runner/stage-cache.sh \
     images/verify-runner/witness.sh /usr/local/bin/
RUN set -eu; \
    for f in stage-source.sh stage-cache.sh witness.sh; do \
      chown 0:0 "/usr/local/bin/$f"; \
      chmod 0755 "/usr/local/bin/$f"; \
      test "$(head -n 1 "/usr/local/bin/$f")" = '#!/bin/bash -p'; \
    done

# Exact-source library shared with the host adapter; rows cannot replace it.
COPY images/verify-runner/source_proof.py images/verify-runner/source_proof_check.py /usr/local/lib/verify-runner/
RUN chown -R 0:0 /usr/local/lib/verify-runner && chmod 0755 /usr/local/lib/verify-runner \
 && chmod 0644 /usr/local/lib/verify-runner/*.py

# GIT FLOOR CHECK: the last RUN of the final stage, so no later layer can bring in
# a git unchecked. The test -x lines make a missing binary fail (ldd alone would
# print its error to stderr and let the grep pass); the ldd gate catches a shared
# library the image stopped providing (git-remote-http carries the libcurl link);
# the owner gate keeps the install tree root-owned; the last test proves the
# distro git's exec directory is gone. git-floor-check then proves every git on
# PATH is 2.41 or later and that `--attr-source` renders a converted file from a
# committed tree. It runs with the admitted runner's own fixed PATH, so it is the
# git the runner reaches that is checked, not whichever one this image's PATH
# finds first.
#
# The install-mode gate: every file and directory the runner installs under
# /usr/local/bin, /usr/local/lib/verify-runner, /usr/local/share/verify-runner
# and /usr/local/lib/nodejs (#9193)
# is root:root, carries no set-id bit, and is writable by nobody but root (no
# bit of mode 6022). A consumer that checks an installed image before trusting
# it refuses a group-writable file, and a COPY with no --chmod keeps the build
# context's mode, which on a checkout made under umask 002 is group-writable.
# A symlink under those roots fails the build too: its own mode says nothing
# about the file it points at. It sits in this last RUN so no later layer can
# install a file it has not seen.
#
# Each root of both find gates is tested to exist first: find on a missing
# root only writes to stderr, the pipeline's status is grep's, and the gate
# would pass on a root it never read.
RUN set -eux; \
    test -x /usr/bin/git; \
    test "$(/usr/bin/git version)" = "git version 2.56.1"; \
    test -x /usr/libexec/git-core/git-remote-http; \
    if ldd /usr/bin/git /usr/libexec/git-core/git-remote-http | grep 'not found'; then \
        echo "source-built git is missing a shared library" >&2; \
        exit 1; \
    fi; \
    test -d /usr/libexec/git-core; \
    test -d /usr/share/git-core; \
    if find /usr/bin/git /usr/libexec/git-core /usr/share/git-core -xdev \( ! -user 0 -o ! -group 0 \) -print | grep .; then \
        echo "the source-built git install tree holds files not owned by root:root" >&2; \
        exit 1; \
    fi; \
    test ! -e /usr/lib/git-core; \
    test "$(/usr/local/bin/node --version)" = v22.11.0; \
    if ldd /usr/local/bin/node | grep 'not found'; then \
        echo "node is missing a shared library" >&2; \
        exit 1; \
    fi; \
    test "$(HOME=/nonexistent NPM_CONFIG_UPDATE_NOTIFIER=false npm_config_cache=/tmp/npm-version /usr/local/bin/npm --version | grep -Ex '10\.[0-9]+\.[0-9]+')" != ''; \
    rm -rf /tmp/npm-version; \
    test ! -e /usr/bin/node; \
    test ! -e /usr/local/bin/npx; \
    test ! -e /usr/local/bin/corepack; \
    test -d /usr/local/lib/nodejs; \
    test -d /usr/local/bin; \
    test -d /usr/local/lib/verify-runner; \
    test -d /usr/local/share/verify-runner; \
    if find /usr/local/bin /usr/local/lib/verify-runner /usr/local/share/verify-runner /usr/local/lib/nodejs -xdev \( -type l -o -perm /6022 -o ! -user 0 -o ! -group 0 \) -print | grep .; then \
        echo "an installed runner path is a symlink, is set-id, is not root:root, or is writable by its group or others" >&2; \
        exit 1; \
    fi; \
    PATH=/usr/bin:/bin:/usr/sbin:/sbin /usr/local/bin/git-floor-check

# CVE-2026-98432 stopgap: Go >= 1.24 opens MPTCP listeners by default; turn
# them off. A fragile stopgap only; patched node kernels are the real fix.
ENV GODEBUG=multipathtcp=0
