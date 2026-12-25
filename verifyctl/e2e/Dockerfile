# Images for the end-to-end test: a small runner and the test forge. The build context
# holds the built binaries and the bare repositories.
ARG GO_IMAGE
FROM ${GO_IMAGE} AS runner
COPY verifypod /usr/local/bin/verifypod

FROM ${GO_IMAGE} AS forge
COPY forge /usr/local/bin/forge
COPY repos /repos
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/forge", "/repos"]

# The poller runs git, so the controller is not built from scratch.
FROM ${GO_IMAGE} AS controller
COPY verifyctl /usr/local/bin/verifyctl
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/verifyctl"]
