# syntax=docker/dockerfile:1
# The Go worker image plus the tools of images/verify-runner, at the versions that file pins, and `statusgen`.
# tmux is left out: it has no static release. See agree.py for the build command.
ARG WORKER=fleet-worker-go:dev
FROM ${WORKER} AS tools
USER 0
WORKDIR /t
COPY --chmod=0755 pinned/ /t/
RUN mkdir out && install -m 755 jq out/jq && install -m 755 yq out/yq \
 && for a in kustomize kubeconform gitleaks; do tar xzf $a.tgz -C out $a; done \
 && tar xJf shellcheck.txz && install -m 755 shellcheck-*/shellcheck out/shellcheck && chown -R 0:0 out && chmod 755 out/* \
 && mkdir py && for w in wheels/*.whl; do python3 -m zipfile -e $w py; done && chmod -R a+rX py

# Compiles every package and test of the commit, at the path where the checks run, so that rows need not. Go keys its
# cache by content: this changes how long a row takes, not what it finds.
FROM ${WORKER} AS seed
USER 0
WORKDIR /work/repo
COPY --chmod=0755 --from=source . .
RUN --network=none export GOCACHE=/go/build-cache GOMAXPROCS=2 GOFLAGS="-buildvcs=false -p=2"; \
    find . -name go.mod -not -path '*/testdata/*' | while read -r m; do \
      (cd "$(dirname "$m")" && go build ./... ; GOWORK=off go vet ./... ; GOWORK=off go test -run '^$' ./... ) >/dev/null 2>&1; done; \
    go build -C statusgen -trimpath -o /statusgen . && du -sh /go/build-cache

FROM ${WORKER}
USER 0
COPY --from=tools /t/out/ /usr/local/bin/
COPY --from=tools /t/py/ /usr/local/lib/python3-tools/
COPY --from=seed /statusgen /usr/local/bin/statusgen
COPY --from=seed /go/build-cache /go/build-cache
ENV GODEBUG=multipathtcp=0
RUN for d in $(python3 -c 'import site; print(*site.getsitepackages())'); do mkdir -p $d && echo /usr/local/lib/python3-tools >$d/tools.pth; done \
 && python3 -c 'import yaml, jsonschema' && chmod -R go-w /go/build-cache && mkdir -m 1777 /work
USER 65532:65532
