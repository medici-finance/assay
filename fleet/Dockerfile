# syntax=docker/dockerfile:1
# Context: the fleet/ directory. Targets: fleet (default), fleet-fakes.
#   docker build -t fleet:dev --build-context repo=. fleet    compiles in the image, from the root of the repository
#   fleet/deploy/build.sh [--k3s]                        compiles on the host (SRC=prebuilt), faster
ARG SRC=source
ARG BASE=alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f

FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS bin-source
# The modules of this repository that fleet/go.mod takes from the directories beside it.
WORKDIR /src
COPY --from=repo statusgen statusgen
COPY --from=repo deskcore deskcore
COPY --from=repo forgeread forgeread
COPY --from=repo gitcore gitcore
COPY --from=repo gitquiet gitquiet
COPY --from=repo tools/desk tools/desk
COPY --from=repo comms comms
COPY --from=repo loopadmin loopadmin
COPY --from=repo perfrec perfrec
COPY --from=repo workflow workflow
COPY --from=repo workspace workspace
WORKDIR /src/fleet
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags=-s -o /out/ ./cmd/fleet ./cmd/fleet-fakes

FROM scratch AS bin-prebuilt
COPY --chmod=0755 deploy/.bin/ /out/

FROM bin-${SRC} AS bin

FROM ${BASE} AS runtime
# git-daemon holds git http-backend, which the controller and the fake forge serve git with.
# A BASE that already has tini is taken to have the rest too. The optional "ca" secret is an extra trust root for builds behind a TLS-inspecting proxy; it is not kept.
RUN --mount=type=secret,id=ca \
    if [ -s /run/secrets/ca ]; then export SSL_CERT_FILE=/run/secrets/ca SSL_CA_CERT_FILE=/run/secrets/ca; fi; \
    if ! command -v tini >/dev/null; then apk add --no-cache bash ca-certificates coreutils git git-daemon tar tini xz; fi \
    && echo 'fleet:x:65532:' >>/etc/group \
    && echo 'fleet:x:65532:65532::/tmp:/bin/bash' >>/etc/passwd \
    && test -x "$(git --exec-path)/git-http-backend"
USER 65532:65532
WORKDIR /tmp

FROM runtime AS fleet-fakes
ENV GODEBUG=multipathtcp=0
COPY --from=bin /out/fleet-fakes /usr/local/bin/fleet-fakes
ENTRYPOINT ["tini", "--", "fleet-fakes"]

FROM runtime AS fleet
ENV GODEBUG=multipathtcp=0
COPY --from=bin /out/fleet /usr/local/bin/fleet
# No init in front: `fleet worker` refuses to run unless it is PID 1, `fleet controller` reaps for itself.
ENTRYPOINT ["fleet"]
