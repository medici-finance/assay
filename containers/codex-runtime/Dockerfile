# syntax=docker/dockerfile:1.27.1@sha256:4edf897a3ffa55b89f906fc8cc78afdb3f1834cc9c7083565e611a8a7d5fe99e
ARG BASE_IMAGE=ghcr.io/medici-finance/assay/desk-base:v1.0.99@sha256:1d0a28302c33eb2f3da60ec6596f7d76cc3569bafea43cc59b1f4cb766fce0b8
FROM ${BASE_IMAGE}

# The release supplies its own freshly built desk-base. Keep the CLI outside
# the writable work volume so mounting a workspace cannot replace it.
# Headless jobs never use voice. Its bundled host and libraries are removed in
# the same layer that installs them, so no layer of the image carries them.
# The test fails the build if the package moves them.
USER root
COPY --chmod=0644 package.json package-lock.json /opt/assay/codex/
# BuildKit can apply the COPY mode to a newly created destination directory.
RUN chmod 0755 /opt/assay/codex \
    && cd /opt/assay/codex \
    && npm ci --ignore-scripts --omit=dev --no-audit --no-fund --cache=/tmp/assay-npm \
    && rm -rf /tmp/assay-npm \
    && voice=node_modules/@openai/codex-linux-x64/vendor/x86_64-unknown-linux-musl/codex-resources/voice \
    && test -d "$voice" \
    && rm -rf "$voice" \
    && ln -s /opt/assay/codex/node_modules/.bin/codex /usr/local/bin/codex
# /work belongs to the checkout. Runtime settings and tool caches belong
# to the job's private home, including when the checkout is read-only.
ENV HOME=/var/lib/assay-codex
ENV CODEX_HOME=${HOME}/.codex \
    XDG_CONFIG_HOME=${HOME}/.config \
    XDG_CACHE_HOME=${HOME}/.cache \
    XDG_DATA_HOME=${HOME}/.local/share \
    XDG_STATE_HOME=${HOME}/.local/state \
    GOPATH=${HOME}/go \
    GOCACHE=${HOME}/.cache/go-build \
    NPM_CONFIG_PREFIX=${HOME}/.npm-global
RUN install -d -m 0700 -o desk -g desk "$HOME" "$CODEX_HOME" "$XDG_CONFIG_HOME"
ENV GODEBUG=multipathtcp=0
ENV PATH=/usr/local/bin:/usr/local/go/bin:/usr/bin:/bin
LABEL org.opencontainers.image.title="Assay Codex runtime" \
      org.opencontainers.image.description="Non-interactive Codex for Assay worker and review jobs"
USER desk
RUN for dir in "$HOME" "$CODEX_HOME" "$XDG_CONFIG_HOME"; do \
        test "$(realpath -e "$dir")" = "$dir" && test -w "$dir" || exit 1; \
    done \
    && codex --version && codex exec --help >/dev/null
ENTRYPOINT ["/usr/local/bin/codex"]
CMD ["--help"]
