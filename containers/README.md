# containers/

Container images and launch surfaces for running an assay desk from a desktop.

Each assay desk (`intake-desk`, `worker-desk`, `review-desk`, `verify-desk`,
and the coordinator `the-desk`) is packaged as its own versioned image, all
built from one shared **base image**. This directory holds the base and, as they
land, the per-desk images and launch surfaces.

## Layout

| Path | What it is |
|------|------------|
| `base/Dockerfile` | The shared base image every per-desk image builds `FROM`. |
| `intake-desk/Dockerfile` | Thin per-desk image: `FROM desk-base` + `ASSAY_DESK=intake-desk` + the shared entrypoint. |
| `worker-desk/Dockerfile` | Thin per-desk image for `worker-desk`. |
| `pr-review-desk/Dockerfile` | Thin per-desk image for `review-desk`. The image, this directory and its `ASSAY_DESK` value keep the desk's earlier name, `pr-review-desk`, until a separate decision renames them; `/pr-review-desk` redirects to `/review-desk`. |
| `verify-desk/Dockerfile` | Thin per-desk image for `verify-desk`. |
| `the-desk/Dockerfile` | Thin per-desk image for the coordinator `the-desk`. |
| [`openshell/`](openshell/README.md) | Opt-in disposable sandbox for one offline Verify row. |
| `codex-runtime/` | Assay-owned Codex CLI image for non-interactive worker and review Jobs. |
| `entrypoint.sh` | Shared interactive boot baked into all five desk images: fail-closed credential preflight, then desk identity + skill pointer, then the interactive session. |
| `desk-run.sh` | Interactive desktop launcher: validates the desk name and the credential files, then runs the desk image with the secrets.md mounts (`--dry-run` prints the command, `--attach` resumes a container). The default PEM is per desk (`<config>/assay/<desk-name>.pem`); the launcher mounts the file and does not decide which App the desk mints as. |
| `desk-run.test.sh` | Offline tests for the launcher (dry-run output, refusal paths, no credential value in any output); no docker daemon needed. Run in CI by `TestDeskRunLauncherSuite` in `tools/desk/internal/regression`. |
| `desk-run.mutate.sh` | Negative controls: runs the launcher suite against mutated copies of the launcher, one guard removed each, and requires the fixture that pins it to go red. |
| `scripts/layer-secret-scan.sh` | Fails a built image that carries key-shaped material in any layer/config/history. |
| `scripts/layer-secret-scan.test.sh` | Mutation proof for the scan: fixture images with baked fake keys must go red, a clean one green. |
| `scripts/layer-secret-scan.codex.test.sh` | Offline proof of the two qualified Codex executable matches: each exact site passes; another match, content, path, or history surface fails. Run by `layer-secret-scan.test.sh`. |
| `scripts/layer-secret-scan.mutate.sh` | Negative controls: runs the test against mutated copies of the scan (a merged-view scan, and each fail-closed step reverted) and requires each fixture to fail against its own mutant and no other assertion to break. |
| `postgres/` | Local PostgreSQL for a multi-cell host: its own compose project (`assay-postgres`, pinned image, loopback only), per-cell provisioning, backup, restore, a drift check and the restore drill ([`docs/postgres.md`](../docs/postgres.md)). |
| `secrets.md` | Runtime credential-injection contract (normative). |
| `README.md` | This map. |

A compose file, Kubernetes manifests, and a multi-desk control layer land in
later work and are added to this table as they arrive. To run one desk from a
desktop, see [Run a desk from your desktop](../docs/docker.md).

## The base image

The base carries everything a desk session needs that is common across desks:

- **Go toolchain**, pinned to the `go` line in `tools/desk/go.mod`.
- **Python 3 + pip**.
- **git 2.41 or later**, built from a pinned upstream release (see below), plus
  the **`gh` CLI** and **CA certificates**.
- The **desk-tools binary suite + `statusgen`**, copied from the already-published
  `ghcr.io/medici-finance/assay/desk-tools` image (`COPY --from`) rather than
  recompiled — the compiled, version-stamped static binaries are reused.
- The **assay plugin** (skills, commands, hooks) baked from `plugins/assay/` into
  `/opt/assay/plugin`, so a desk session finds its skill by public desk name.
- A first-run installer for the **interactive agent CLI** (see below).
- A **non-root `desk` user**, UID/GID pinned to 999 (the Kubernetes manifests
  run as 999:999), and a declared **`VOLUME /work`** for persistent working state.

### Build it locally

```sh
# From the repo ROOT — the build context is the repo root because the image
# bakes plugins/assay/ (COPY needs it in context), so pass the Dockerfile with
# -f and use "." as the context:
docker build -f containers/base/Dockerfile -t assay-desk-base:dev .
```

Version stamps are optional build-args (defaults keep a plain local build
working):

```sh
docker build -f containers/base/Dockerfile \
  --build-arg VERSION=v0.0.0-dev \
  --build-arg SOURCE_SHA="$(git rev-parse --short HEAD)" \
  --build-arg BUILT_AT="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t assay-desk-base:dev .
```

On an arm64 build host (e.g. Apple-silicon), a plain non-buildx build also needs
`--build-arg TARGETARCH=arm64` — the Dockerfile's `TARGETARCH` defaults to `amd64`
by design (see its header comment); a buildx build overrides this per platform
automatically.

## The per-desk images

Each desk is its own image, so "run the review-desk" is a single image
reference. The five images are **thin**: over the shared base they add only

- `ENV ASSAY_DESK=<desk-name>` — the desk's public name, and
- the shared **`entrypoint.sh`**, installed as `/usr/local/bin/desk-entrypoint`.

Nothing else differs between them. The entrypoint reads `ASSAY_DESK`, runs the
fail-closed credential preflight (see [`secrets.md`](secrets.md) §5), prints the
desk's identity and a by-name pointer to its skill under
`/opt/assay/plugin/skills/<desk-name>`, and then execs into the interactive
session (an interactive shell by default) from which the operator invokes
`/<desk-name>`.

### Build them locally

The build context is the **repository root** (as for the base image), because
the shared entrypoint lives at `containers/entrypoint.sh`, one level above each
desk directory. Build the base first under the tag the desk `BASE_IMAGE`
build-arg defaults to, then each desk against it:

```sh
# 1. the base, tagged for local desk builds:
docker build -f containers/base/Dockerfile -t desk-base:dev .

# 2. each desk (BASE_IMAGE defaults to desk-base:dev):
for d in intake-desk worker-desk pr-review-desk verify-desk the-desk; do
  docker build -f "containers/$d/Dockerfile" -t "assay/$d:dev" .
done
```

`BASE_IMAGE` is a build-arg so CI can version-lock each desk to the exact base
tag it just built (`--build-arg BASE_IMAGE=ghcr.io/medici-finance/assay/desk-base:vX.Y.Z`);
a desk image is **never** built against a floating `latest` base.

## Decisions and their reasons

### Image names: `ghcr.io/medici-finance/assay/<desk-name>`, base `…/desk-base`

The five desk images are published as `ghcr.io/medici-finance/assay/<desk-name>`
— `…/intake-desk`, `…/worker-desk`, `…/pr-review-desk`, `…/verify-desk`,
`…/the-desk` — and the base as `ghcr.io/medici-finance/assay/desk-base`.

Decision on the `desk-` prefix (spec open question 4): **no extra prefix on the
five desk images.** Their names already read as desk names — four of the five
literally end in `-desk`, and `the-desk` is the coordinator's own name — so a
`desk-` prefix would produce awkward, redundant names (`desk-the-desk`,
`desk-worker-desk`). The base keeps the descriptive `desk-base` name it was
given in brief 01. The result is that a desk's image reference is exactly its
public desk name, which is the whole point of the request (#63): "call each one
by their desk name."

### Base distro: Debian (`bookworm-slim`), not Alpine

The root `desk-tools` image is Alpine (musl), which is fine there: it ships only
static, `CGO_ENABLED=0` Go binaries. The desk-base additionally runs the
interactive agent CLI (a Node program with native components) and installs
Python wheels (manylinux, glibc). musl breaks both native Node modules and
manylinux wheels, so the base uses a **glibc** distro (`debian:bookworm-slim`).
The reused desk-tools binaries are static and run unchanged on Debian.

### git: 2.41 or later, built from a pinned release

Verifier admission renders a file that carries an `eol` or
`working-tree-encoding` conversion from the attested commit's own attributes,
using `git --attr-source`. That option arrived in git 2.41, and an older git
refuses the home (#2318). bookworm ships git 2.39.5, and bookworm-backports
carries no `git` package. So the base builds git in its own `gitbuild` stage
from the upstream release tarball, pinned by version and checked against a
sha256 like the Go, `gh` and Node tarballs (see "Pins and checksums" below).
Only the install tree reaches the final image; the compiler and `-dev` packages
stay in the build stage.

A build-time step runs `containers/scripts/git-floor-check.sh`, which is also
kept in the image as `/usr/local/bin/git-floor-check`. It fails the build if any
`git` on `PATH` is older than 2.41, or if `--attr-source` does not render a
converted file from a committed tree. To check an image that is already built:

```sh
containers/scripts/git-floor-check.sh <image-ref>   # 0 met, 1 not met, 2 could-not-check
```

Moving the base to trixie (git 2.47) was the other option. It was not taken
because the release layer-secret scan flags a file that trixie's base ships,
and allowlisting it would loosen that scan.

### Pins and checksums

The base images, the BuildKit frontend and the four tarballs that
`containers/base/Dockerfile` pulls in are pinned to exact bytes, so a re-pushed
tag or a swapped download fails the build instead of changing what ships. The
apt packages are not (last row):

| Input | Pinned as | Checked by |
|-------|-----------|------------|
| `debian:bookworm-slim` (the `gitbuild` stage and the final stage) | tag + multi-arch index digest, the **same** digest in both stages (git built in one stage links against the other's libraries) | the registry pull, by digest |
| `ghcr.io/medici-finance/assay/desk-tools` (`DESK_TOOLS_IMAGE`) | tag + digest (a single-arch linux/amd64 manifest today) | the registry pull, by digest |
| BuildKit frontend (`# syntax=docker/dockerfile:…` on line 1) | tag + multi-arch index digest | the registry pull, by digest |
| git source tarball | `GIT_VERSION` + `GIT_TARBALL_SHA256` | `sha256sum -c` before unpacking |
| Go toolchain tarball | `GO_VERSION` + `GO_SHA256_AMD64` + `GO_SHA256_ARM64` | `sha256sum -c` before unpacking |
| `gh` CLI tarball | `GH_VERSION` + `GH_SHA256_AMD64` + `GH_SHA256_ARM64` | `sha256sum -c` before unpacking |
| Node.js tarball | `NODE_VERSION` + `NODE_SHA256_AMD64` + `NODE_SHA256_ARM64` | `sha256sum -c` before unpacking |
| apt packages (`apt-get install` in both stages) | **not pinned**: the versions are whatever the bookworm archive serves at build time, so two builds can differ | apt's signature check of the archive, against the keyring in the pinned debian image |

Every tarball is fetched over https only (`--proto '=https' --proto-redir
'=https'`), its RUN picks the sha256 for `TARGETARCH` (amd64 or arm64) from its
own ARGs, and the unpack is the very next command after the check. The tag next
to each digest is for the reader; the digest is what is pulled.

Two static tests in `tools/desk/internal/deskkit` hold these pins on every PR,
since the image itself is built only on release. `TestBaseImageRunsGitFloor`
covers the git tarball. `TestBaseImagePinsTarballs` covers the image and
frontend digests and the Go, `gh` and Node tarballs. Each keeps the reviewed
values in a table (`knownGitTarballs`, `knownToolTarballs`). A Dockerfile
version or sha256 that is not a reviewed row, an `ENV` or a shell assignment in
a RUN that overrides one of those ARGs, a FROM or `# syntax=` without a digest,
any other parser directive (such as `# escape=`), or a check that is dropped,
masked, moved after the unpack or separated from it goes red. "Masked" is read
lexically: `|| true`, `&& true`, a pipe, a background `&`, a `!`, an `if`, or a
shell function or alias named `sha256sum`, `tar`, `curl` or `echo`.

`TestBaseImagePinsTarballs` also runs a class guard over every instruction, so
some new ways of pulling in outside bytes go red too, wherever they are added:

- a `curl`, `wget`, or `git clone`/`fetch`/`pull`/`submodule` anywhere in a
  RUN command, by any path or quoting (`then curl`, `timeout 60 curl`,
  `/usr/bin/curl`, `env … curl`, `sh -c 'curl …'`, exec-form `["curl", …]`),
  unless it is exactly `curl -fsSL --proto '=https' --proto-redir '=https'
  --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024
  --speed-time 60 "<https URL>" -o <file>` writing one of the four checked files in the stage
  that checks it (any other flag, such as `--output`, `-O`, `-oX` or `-K`, goes
  red, since it could write a second file or read more options);
- an `ADD` of a URL or a git remote;
- any `ONBUILD`, whose wrapped instruction would run in every desk image built
  `FROM` this one;
- a `COPY --from=`, `ADD --from=` or `RUN --mount=…,from=` naming an image
  without a tag and digest;
- any heredoc (`RUN <<EOT`), which the test's parser does not read.

The guard is lexical, so it is not complete. It has no word for other fetchers
(`pip install`, `npm install`, `go install`, `git remote update`, a Python or
shell script that downloads), it does not see a command name built from a
variable (`c=cu; ${c}rl …`), a curl config file such as `~/.curlrc`, or a
`PATH` that puts another `sha256sum` first, and it does not read scripts copied
in from this repository and then run. A change that adds one of those needs a
reviewer to read it. A new download needs its own sha256 ARGs, check and
reviewed row before the test passes.

**Bump procedure.**

1. *A tarball.* Take the new sha256 for each architecture from the vendor's own
   checksum list, never from a mirror or a third-party page:
   - Go: `https://go.dev/dl/?mode=json&include=all`, the `sha256` of
     `go<version>.linux-amd64.tar.gz` and `…linux-arm64.tar.gz`;
   - `gh`: the release asset `gh_<version>_checksums.txt` on
     `github.com/cli/cli/releases`;
   - Node: `https://nodejs.org/dist/v<version>/SHASUMS256.txt`, after checking
     `SHASUMS256.txt.asc` with `gpgv` against the Node release keys
     (`github.com/nodejs/release-keys`);
   - git: as in the "To bump" note above the `gitbuild` stage.

   Download both architectures' tarballs and confirm `sha256sum` of each matches
   the list. Then set the version and sha256 ARGs in the Dockerfile and add the
   same values as a row in `knownToolTarballs` (`basepins_test.go`) or
   `knownGitTarballs` (`gitfloor_test.go`) in the same change. Go also stays
   level with the `go` line in `tools/desk/go.mod`. Node also stays level with
   the `nodefetch` stage of `images/verify-runner/Dockerfile` and `NODE_VERSION`
   in `images/verify-runner/check.py` (#9193): change all of them in the same
   change, or `TestVerifyRunnerImageInstallsNode` goes red.
2. *An image digest.* Read the digest of the tag you mean to pin with
   `docker buildx imagetools inspect <image>:<tag>`: the top-level `Digest:`.
   For a multi-arch image (debian, the frontend) that is the index, and it
   covers both architectures. For a single-arch image (desk-tools today) it is
   that one manifest, which covers its one architecture only. Write it as
   `<image>:<tag>@sha256:<digest>`; the `# syntax=` line takes the same form.
   Both debian FROM lines take the same value.
3. Run `go test ./internal/deskkit/ -run 'TestBaseImage'` from `tools/desk`, and
   build the image for `linux/amd64` and `linux/arm64`. A wrong sha256 fails the
   build at its `sha256sum -c` step.

### Interactive agent CLI: installed at first run, not baked

The interactive agent CLI is **not** copied into this image. It is proprietary
software whose terms do not grant redistribution rights, and this image is
published to a public registry — baking the CLI in would redistribute it.

Instead the base installs the Node runtime and ships
`/usr/local/bin/install-agent-cli`, which installs the CLI into the persistent
`/work` volume at first run (via an npm prefix under `/work`), so it persists
across container restarts without ever living in an image layer:

```sh
install-agent-cli            # installs the default CLI package @ latest
AGENT_CLI_VERSION=x.y.z install-agent-cli   # pin a version
```

If the CLI's terms later permit redistribution in a public image, this can move
to a baked install; the persistent-`/work` fallback is the conservative choice
until then.

### `/work` layout (persistent volume)

`/work` is the single persistent mount for a desk. `$HOME` is routed to `/work`
so the parts of home that must survive a restart live on the volume:

| Location | Holds |
|----------|-------|
| `/work` | `$HOME`; clones and worktrees. |
| `/work/.config/assay` | Persistent desk config (e.g. the minted-token cache). |
| `/work/.npm-global` | The first-run agent CLI install (on `PATH`). |
| `/work/go`, `/work/.cache/go-build` | Go module and build caches. |
| `/work/.cache`, `/work/.local` | XDG cache / data / state. |

Volumes are per-desk — two desks never share a writable working tree.

## No secret in any image layer

**No credential of any kind is ever baked into these images.** No App PEM, no
GitHub token, and no model-endpoint API key is `COPY`ed or `ADD`ed, passed as a
build-arg, or set as an image `ENV` default. An image layer is distributable;
credentials are not. All credentials arrive at **runtime** via mounted secrets
and runtime environment variables.

The runtime credential-injection contract, and the automated image-layer scan
that fails the build if key-shaped material appears in any layer, are defined in
[`secrets.md`](secrets.md) and implemented by
[`scripts/layer-secret-scan.sh`](scripts/layer-secret-scan.sh). The publish
workflow runs that scan against the base **and all five desk images** and fails
the publish on any hit, so the rule is enforced mechanically on every build —
not just by review. The per-desk layers add no `COPY`/`ADD` of key material and
no credential `ENV` default; the credential preflight in `entrypoint.sh` reads
the runtime mount/env only.

## Codex worker and review jobs

The release builds `ghcr.io/medici-finance/assay/codex-runtime` for Linux amd64
from its own desk-base and publishes its digest in `release-images.json`. The
image provides the public Codex CLI, Assay plugin, desk tools, git and Python.
It starts as the base image's non-root desk user. The CLI and its Linux binary
are installed from the checked-in npm lockfile at build time.

To build and check it locally from the repository root:

```sh
docker build --platform linux/amd64 -t assay-codex-local containers/codex-runtime
docker run --rm --platform linux/amd64 --network none --read-only --tmpfs /tmp assay-codex-local --version
```

The install layer removes the package's bundled voice host and libraries,
which headless jobs never use, and the build fails if the package moves them.
The layer scan qualifies two matches in the pinned Codex executable, each at
its exact image path, file sha256 and matched span (#8644, #8646). A Codex
upgrade changes the digest, so the scan fails until the new executable is
corroborated and ruled on again. `scripts/layer-secret-scan.codex.test.sh` proves the other cases
still fail.

Mount the checkout at `/work`. Give each Job a separate private writable home
at `/var/lib/assay-codex` for UID 999. Prepare its `.codex` and `.config` directories for
that user when mounting an empty volume. The image sets `CODEX_HOME` to
`/var/lib/assay-codex/.codex` and `XDG_CONFIG_HOME` to `/var/lib/assay-codex/.config`. Keep the
home volume separate from the checkout and provide each role its own Codex
authentication. For review, mount the checkout read-only and pass
`exec --sandbox read-only -`. For a worker, mount a writable disposable
checkout and pass `exec --sandbox workspace-write -`. Supply the task on
standard input. Keep forge credentials, including `GH_TOKEN` and
`GITHUB_TOKEN`, in the separate publishing process. The image runs the model
step. Job scheduling, evidence collection and the ready transition belong to
the calling workflow.
