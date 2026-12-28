# syntax=docker/dockerfile:1
# The runner image: where checks run. Build from the repository root:
#   docker build -f verifyctl/deploy/runner.Dockerfile .
# A check gets no network, so every tool it may name has to be in here, at a version that
# does not move: every download is pinned by digest. linux/amd64 only.
ARG GO_IMAGE=golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50

FROM ${GO_IMAGE} AS bin
WORKDIR /repo
COPY --chmod=u=rwX,go=rX . .
RUN cd verifyctl && CGO_ENABLED=0 GOWORK=off go build -trimpath -ldflags='-s -w' -o /out/verifypod ./cmd/verifypod
RUN cd statusgen && CGO_ENABLED=0 GOWORK=off go build -trimpath -ldflags='-s -w' -o /out/statusgen .

FROM postgres:18-trixie@sha256:5bf055c7e002b432aea71501b03b09c53097f68e4456a87529efb48637fae579 AS postgres
# The server and its libraries, without the just-in-time compiler, which is optional and
# larger than everything else here.
RUN set -eu; \
    rm -rf /usr/lib/postgresql/18/lib/bitcode /usr/lib/postgresql/18/lib/llvmjit*; \
    mkdir -p /out/usr/lib /out/usr/share /out/lib; \
    cp -a /usr/lib/postgresql /out/usr/lib/; cp -a /usr/share/postgresql /out/usr/share/; \
    ldd /usr/lib/postgresql/18/bin/* /usr/lib/postgresql/18/lib/*.so | awk '$2 == "=>" && $3 ~ "^/" {print $3}' | sort -u | xargs cp -L -t /out/lib/

FROM node:22-trixie-slim@sha256:45721e27b64d8e502e2f73c1662ecc4ec1e21da6c750402cbff7b508b4e42298 AS node

FROM buildpack-deps:trixie@sha256:9ee2912b56201d736f585ef31f2ded84cd003b072c500d771d754d02c7f66dcc AS patch

FROM trufflesecurity/trufflehog:3.101.0@sha256:690ced359cf0dbb746e191ec3e418e0624aeb7af919944128137ce5220e0bdbf AS trufflehog

FROM ${GO_IMAGE} AS fetch
WORKDIR /in
ADD --chmod=0644 --checksum=sha256:5942c9b0934e510ee61eb3e30273f1b3fe2590df93933a93d7c58b81d19c8ff5 https://github.com/jqlang/jq/releases/download/jq-1.7.1/jq-linux-amd64 jq
ADD --chmod=0644 --checksum=sha256:8e34fc298390875de416e6a4afcb8cabeceb25d9aa8506c1a2f9353cf702ea5f https://github.com/mikefarah/yq/releases/download/v4.54.1/yq_linux_amd64 yq
ADD --chmod=0644 --checksum=sha256:029a7f0f4e1932c52a0476cf02a0fd855c0bb85694b82c338fc648dcb53a819d https://github.com/kubernetes-sigs/kustomize/releases/download/kustomize%2Fv5.8.1/kustomize_v5.8.1_linux_amd64.tar.gz kustomize.tar
ADD --chmod=0644 --checksum=sha256:6c881ab0698e4e6ea235245f22832860544f17ba386442fe7e9d629f8cbedf87 https://github.com/koalaman/shellcheck/releases/download/v0.10.0/shellcheck-v0.10.0.linux.x86_64.tar.xz shellcheck.tar
ADD --chmod=0644 --checksum=sha256:79a3ab579b53f71efd634f3aaf7e04a0fa0cf206b7ed434638d1547a2470a66e https://github.com/gitleaks/gitleaks/releases/download/v8.30.0/gitleaks_8.30.0_linux_x64.tar.gz gitleaks.tar
ADD --chmod=0644 --checksum=sha256:023070a287cd8cccd71515fedc843f1985bf96c436b7effaecce67290e7e0757 https://github.com/rhysd/actionlint/releases/download/v1.7.7/actionlint_1.7.7_linux_amd64.tar.gz actionlint.tar
ADD --chmod=0644 --checksum=sha256:4cf9f2741e6c465ffdb7c26f38056a59e2a2544b51f7cc128ef28337eeae4d8e https://github.com/BurntSushi/ripgrep/releases/download/14.1.1/ripgrep-14.1.1-x86_64-unknown-linux-musl.tar.gz rg.tar
ADD --chmod=0644 --checksum=sha256:70b189594dbe54f75ab3a1acec5f1e3faa7e8cf2f1e08d9b561cb41b845f69d5 https://files.pythonhosted.org/packages/04/24/b7721e4845c2f162d26f50521b825fb061bc0a5afcf9a386840f23ea19fa/PyYAML-6.0.2-cp313-cp313-manylinux_2_17_x86_64.manylinux2014_x86_64.whl yaml.whl
ADD --chmod=0644 --checksum=sha256:948181607d4fb62dde7b9e04a62d89b20e62cd0c5659ceb711bc31768d00436f https://registry.npmjs.org/js-yaml/-/js-yaml-4.1.1.tgz js-yaml.tar
ADD --chmod=0644 --checksum=sha256:27903847fc8215e6fc5a33e81490f7baba66403f8aade33771b988cca097728c https://registry.npmjs.org/argparse/-/argparse-2.0.1.tgz argparse.tar
RUN set -eu; mkdir -p /out/bin /out/python /out/node_modules; \
    for t in kustomize shellcheck gitleaks actionlint rg; do \
      mkdir $t; python3 -c 'import sys, tarfile; tarfile.open(sys.argv[1]).extractall(sys.argv[2], filter="data")' $t.tar $t; \
      install -m 0755 "$(find $t -type f -name $t)" /out/bin/; \
    done; \
    for t in js-yaml argparse; do \
      mkdir $t; python3 -c 'import sys, tarfile; tarfile.open(sys.argv[1]).extractall(sys.argv[2], filter="data")' $t.tar $t; \
      mv $t/package /out/node_modules/$t; \
    done; \
    install -m 0755 jq yq /out/bin/; \
    python3 -m zipfile -e yaml.whl /out/python

FROM ${GO_IMAGE} AS runner
COPY --from=postgres /out/usr/ /usr/
COPY --from=postgres /out/lib/ /tmp/lib/
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=patch /usr/bin/patch /usr/bin/patch
COPY --from=trufflehog /usr/bin/trufflehog /usr/local/bin/trufflehog
COPY --from=fetch /out/bin/ /usr/local/bin/
COPY --from=fetch /out/node_modules/ /usr/local/lib/node_modules/
COPY --from=fetch /out/python/ /usr/lib/python3/dist-packages/
COPY --from=bin /out/ /usr/local/bin/
# statusgen under the name go comes before go on the PATH. It says in the container's
# termination message whether a go test ran no test, which is not in the log of every check.
RUN mkdir -p /usr/local/lib/verify/go; ln -s /usr/local/bin/statusgen /usr/local/lib/verify/go/go; ln -s /dev/termination-log /usr/local/lib/verify/go/notes
# This image's own libraries win; only the missing ones are added.
RUN set -eu; cp -n /tmp/lib/* /usr/lib/x86_64-linux-gnu/; rm -rf /tmp/lib; ldconfig; \
    find / -xdev -type f -perm /6000 -exec chmod a-s {} +; \
    groupadd -g 1000 verify; useradd -u 1000 -g 1000 -d /verify-home -m -s /bin/bash verify
ENV PATH=/usr/local/lib/verify/go:/usr/lib/postgresql/18/bin:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    NODE_PATH=/usr/local/lib/node_modules GOTOOLCHAIN=local GOPATH=/verify-home/go LC_ALL=C.UTF-8 GODEBUG=multipathtcp=0
COPY --chmod=0644 verifyctl/deploy/runner-selftest.sh verifyctl/importer/tools.txt /usr/local/share/verify/
USER 1000:1000
WORKDIR /verify-home
# The image is not built when a tool is missing or does not start.
RUN ["bash", "/usr/local/share/verify/runner-selftest.sh"]
