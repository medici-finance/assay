# Images for the end-to-end test: a small runner and the test forge. The build context
# holds the built binaries and the bare repositories.
ARG GO_IMAGE
FROM ${GO_IMAGE} AS runner
ENV GODEBUG=multipathtcp=0
COPY --chmod=0755 verifypod /usr/local/bin/verifypod

FROM ${GO_IMAGE} AS forge
ENV GODEBUG=multipathtcp=0
COPY --chmod=0755 forge /usr/local/bin/forge
COPY --chmod=u=rwX,go=rX repos /repos
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/forge", "/repos"]

# The poller runs git, so the controller is not built from scratch.
FROM ${GO_IMAGE} AS controller
ENV GODEBUG=multipathtcp=0
COPY --chmod=0755 verifyctl /usr/local/bin/verifyctl
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/verifyctl"]
