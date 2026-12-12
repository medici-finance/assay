# syntax=docker/dockerfile:1.27.1@sha256:4edf897a3ffa55b89f906fc8cc78afdb3f1834cc9c7083565e611a8a7d5fe99e

# Build linux/amd64 with only the prepared verification bundle as context.
# Both arguments come from the codex-runtime entry in release-images.json.
ARG RUNTIME_TAG
ARG RUNTIME_SHA256
FROM ghcr.io/medici-finance/assay/codex-runtime:${RUNTIME_TAG}@sha256:${RUNTIME_SHA256}
USER root
RUN test "$(id -u desk)" = 999 && test "$(id -g desk)" = 999 \
    && test -x /usr/bin/python3 && test -x /usr/local/go/bin/go
COPY --chown=0:0 --chmod=0444 guest.py enrollment.json /opt/assay-verify/
# X preserves directory traversal without making ordinary source files executable.
COPY --chown=0:0 --chmod=a=rX source/ /opt/assay-verify/source/
RUN chmod -R a+rX,a-w /opt/assay-verify
USER desk
WORKDIR /tmp
ENV HOME=/tmp PATH=/usr/local/go/bin:/usr/bin:/bin GODEBUG=multipathtcp=0
ENTRYPOINT []
CMD ["/bin/sleep", "900"]
