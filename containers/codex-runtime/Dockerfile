ARG BASE_IMAGE=ghcr.io/medici-finance/assay/desk-base:v1.0.99@sha256:1d0a28302c33eb2f3da60ec6596f7d76cc3569bafea43cc59b1f4cb766fce0b8
FROM ${BASE_IMAGE}

# The release supplies its own freshly built desk-base. Keep the CLI outside
# the writable work volume so mounting a workspace cannot replace it.
USER root
COPY package.json package-lock.json /opt/assay/codex/
RUN cd /opt/assay/codex \
    && npm ci --ignore-scripts --omit=dev --no-audit --no-fund --cache=/tmp/assay-npm \
    && rm -rf /tmp/assay-npm \
    && ln -s /opt/assay/codex/node_modules/.bin/codex /usr/local/bin/codex
ENV PATH=/usr/local/bin:/usr/local/go/bin:/usr/bin:/bin
LABEL org.opencontainers.image.title="Assay Codex runtime" \
      org.opencontainers.image.description="Non-interactive Codex for Assay worker and review jobs"
USER desk
RUN codex --version && codex exec --help >/dev/null
ENTRYPOINT ["/usr/local/bin/codex"]
CMD ["--help"]
