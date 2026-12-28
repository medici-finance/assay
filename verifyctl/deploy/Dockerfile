# Build from the repository root: docker build -f verifyctl/deploy/Dockerfile .
# Target "controller" is the controller image. Target "helper" holds verifypod, for the
# runner image to copy to /usr/local/bin/verifypod (runner.Dockerfile builds its own).
ARG GO_IMAGE=golang:1.27.5-bookworm
FROM ${GO_IMAGE} AS build
WORKDIR /repo
COPY --chmod=u=rwX,go=rX deskcore deskcore
# The importer reads briefs with statusgen's own parser; the rest are modules statusgen names.
COPY --chmod=u=rwX,go=rX statusgen statusgen
COPY --chmod=u=rwX,go=rX forgeread forgeread
COPY --chmod=u=rwX,go=rX gitcore gitcore
COPY --chmod=u=rwX,go=rX gitquiet gitquiet
COPY --chmod=u=rwX,go=rX perfrec perfrec
COPY --chmod=u=rwX,go=rX verifyctl verifyctl
RUN cd verifyctl && CGO_ENABLED=0 GOWORK=off go build -trimpath -ldflags='-s -w' -o /out/ ./cmd/...

FROM scratch AS helper
COPY --from=build /out/verifypod /usr/local/bin/verifypod

# The controller reads repositories with git. It gets git's own programs, their libraries
# and the public certificates, and nothing else: no shell and no other tool for a hostile
# repository to use. git-remote-https is the only transport.
FROM ${GO_IMAGE} AS git
RUN set -eu; mkdir -p /out/usr/bin /out/usr/lib/git-core /out/etc/ssl/certs /out/usr/share/git-core/templates; \
    cp /usr/bin/git /out/usr/bin/; cp -L /usr/lib/git-core/git-remote-https /out/usr/lib/git-core/; \
    ln -s ../../bin/git /out/usr/lib/git-core/git; \
    cp /etc/ssl/certs/ca-certificates.crt /out/etc/ssl/certs/; \
    ldd /usr/bin/git /usr/lib/git-core/git-remote-https | grep -o '/[^ :]*\.so[^ :]*' | sort -u | xargs cp -L --parents -t /out; \
    echo 'verify:x:1000:1000::/nonexistent:/nonexistent' > /out/etc/passwd

FROM scratch AS controller
COPY --from=git /out/ /
RUN ["/usr/bin/git", "version"]
COPY --from=build /out/verifyctl /usr/local/bin/verifyctl
# Multipath TCP stays off, as in every image here.
ENV GODEBUG=multipathtcp=0
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/verifyctl"]
