# Release images and consumer pins

The umbrella release is the producer of the binaries AND its Docker images.
Re-pinning repositories and cells is a separate consumer operation: it selects
a published umbrella release, verifies checksums and copies immutable references.
It never builds, pushes, or dispatches an image workflow.

The producer is `.github/workflows/release.yml`; its staged twin is kept
identical. After preparation with read-only repository permissions, one
`release` job on the dedicated
Docker-capable release runner owns image, tag and GitHub release publication.
Its single protected `release` Environment approval authorizes the whole
sequence. There is no separate image-publishing workflow or second approval.
Only that job has both `contents: write` and `packages: write`; the changelog
roll remains a separate downstream job under its own existing identity.

## Producer order

1. Run the existing version, source and test gates. Stamp the release source,
   build every binary platform, and checksum the artifacts. Capture the exact
   prepared source revision and its archive; preserve any local stamp commits
   in a Git bundle for the final tag.
2. In the approved release job, verify the build inputs and use those exact
   Linux statusgen and desk-tools bytes for every image that carries them
   (deskd carries neither: it compiles from source inside its `docker build`,
   with modules held to `deskd/go.sum`). Build desk-tools and assay-harness with the same release binaries.
   The harness also uses the prepared plugin source. Build desk-base from the
   new desk-tools image, then build the five desks and codex-runtime from that
   base. The codex-runtime build context is `containers/codex-runtime/`.
   Build deskd from `images/deskd/Dockerfile` with `deskd/` as its only build context
   and the source revision as its `REVISION` build argument, and
   verify-runner from the release statusgen, `deskread` and `deskgit` built beside it
   from the same checkout (statusgen starts both only from its own folder), its
   digest-pinned Go base and
   the Debian packages (Python libraries and row tools) pinned in
   `images/verify-runner/Dockerfile`.
   Before every image build, on the publisher and on the native ARM64 runner,
   the release clears all BuildKit exec cache mounts
   (`docker builder prune --all --force --filter type=exec.cachemount`), and a
   failed prune stops the release. It then builds with `--no-cache`. Cache
   mounts outlive the build that wrote them and are shared by target path
   across builds on one daemon, and the instruction cache's key for a `RUN`
   step does not cover its cache mounts' contents. On a non-ephemeral runner,
   a mount or a cached layer an earlier build left behind (another ref, a dry
   run) would otherwise feed a published binary. Every build goes through that
   one path, and the tests refuse a build call that bypasses it or drops
   `--no-cache`.
   verify-runner is multi-arch: it is built once for `linux/amd64` and once for
   `linux/arm64`, each from the matching `statusgen-linux-<arch>` release
   binary, and each build's OS/architecture is read back before any check.
   No job registers emulation. The `linux/arm64` image is built and checked by
   the `runner-arm64` job on a native `ubuntu-24.04-arm` runner
   ([issue 4784](https://github.com/medici-finance/assay/issues/4784)). That
   job holds `contents: read` only, has no registry login and an empty
   `DOCKER_CONFIG`, and never pushes. It uploads two files as the
   `release-runner-arm64` artifact: the saved image archive and a
   `native-runner-v1` receipt naming the release version, source revision,
   platform, tag, image ID and archive checksum.

   The approved publisher downloads that artifact into a directory of its own,
   never into the workspace holding the checksum-verified release inputs, and
   admits only a directory holding exactly the archive and the receipt, both
   regular files. Before it runs `docker load` it checks the receipt against
   this release, the archive checksum, a single Docker save manifest naming
   only the expected tag, and a single config whose digest is the receipt's
   image ID. After the load it re-reads the platform and image ID. Any
   mismatch stops the release before a registry write. The other ten images
   stay `linux/amd64`.
3. Check statusgen's version in every image that carries it (all except deskd),
   and in both runner platforms. deskd has no statusgen: its check reads the
   image config, requires a numeric non-root user and an
   `org.opencontainers.image.revision` label equal to the source revision, and
   runs `/deskd --help` with no pull, network, capabilities or new privileges on a
   read-only root, which must exit 0 and print its usage. Execute the release-owned
   `images/verify-runner/check.py` inside each built runner platform: import PyYAML and
   jsonschema, parse YAML, validate a Draft 2020-12 schema, and prove that a
   valid instance passes and an invalid one raises a validation error. It also
   exercises the installed shared source-proof library and witness call site with local
   synthetic source and sourced Bash process seams. Argument tests substitute a local
   sentinel for the operational probe body while preserving the real argument parser.
   The scratch files are read by their
   installed interpreters, preserving the existing noexec tmpfs fence; this does not
   establish real namespace confinement. The probe also
   checks the cluster backend's baked entrypoints (`stage-source.sh`,
   `stage-cache.sh`, `witness.sh` in `/usr/local/bin`): `/usr/local/bin` is a
   `root:root` directory that neither its group nor others can write, and each
   script is a `root:root` regular file, executable, with no set-user-id or
   set-group-id bit, that neither its group nor others can write, and,
   executed directly with no argument, prints its usage and exits 2. It runs
   the row tools `jq`, `shellcheck`, `tmux`, `yq`, `rg`, `unshare`, `node`, `npm` and `pdftotext` from `PATH`, so a release
   whose runner lacks one stops before any push; `yq --version` must also name
   mikefarah, since rows reject any other program called `yq`, and `unshare --version`
   must name util-linux, and `node --version` must print the pinned Node version. The probe
   prints Python and distribution versions into the release build log. It uses
   no pulls, network, mounts or credentials; it runs as user 1000:1000 with a
   read-only root, all capabilities dropped, no new privileges, default seccomp
   and bounded memory, CPU, process count and temporary storage. Run the existing layer-secret
   gate on the shared desk base, all five desks, codex-runtime and deskd.
   Before the layer scans, `check_codex_home` inspects the built image and
   requires `HOME`, `CODEX_HOME` and `XDG_CONFIG_HOME` to match the private
   job paths documented in the [runtime mount instructions](../containers/README.md#codex-worker-and-review-jobs).
   All checks precede the first push. A failure stops the same job before any tag or GitHub release write.
4. Serialize the publication job on the resolved umbrella version before registry
   absence checks, including dispatches with or without a leading `v`.
   Push every image by digest first, under a `staging-<umbrella-tag>` tag in
   its own repository, and read its registry digest. Refuse an indeterminate
   registry lookup or a missing/wrong digest. verify-runner is pushed as two
   per-platform images, then joined as one image index naming those two pushed
   digests. The index is read back by its digest and must list exactly those
   two platforms and digests. Only when every push has succeeded are the
   version tags (the umbrella tag on every image, plus
   `<umbrella-tag>-linux-amd64` and `<umbrella-tag>-linux-arm64` on the runner
   platforms) attached, each by digest, and read back. A version tag that
   already names the digest this run pushed is left as it is; one that names
   any other digest refuses the release before any tag moves. Attach the
   references and their checksums to the draft GitHub release before its
   single immutable publish. A failed push leaves no version tag behind, so the
   same version can be published again. Tagging is not atomic: if attaching a
   tag fails part-way, the log lists every tag already written, including one
   whose read-back failed, and a re-run completes only if its rebuilt images
   have the same digests; otherwise fix forward with the next version. The
   `staging-<umbrella-tag>` tags are the publisher's working state, not
   release references: they can name an image that was never released or one
   that differs from the published version, so never pin them.

Dry runs use the same one-approval job: they build and check the images but
push none, write no pinnable-reference files, cut no tag and publish no GitHub
release. CI artifacts may carry build inputs between jobs; those are not
published release assets. The publisher extracts a fresh prepared-source build
context separately from its binary downloads and Git metadata, and removes that
context and its temporary Docker credential directory on shell exit.

A retry reruns the complete publication job. Once an image tag or release tag
has been written, the existing no-overwrite checks may refuse that version;
fix forward rather than bypassing those checks. Changelog rolling remains
independently retryable after a successful publication. This change affects
future workflow runs; an already-running release keeps its original job graph.

## Published reference artifacts

`release-images.json` has schema `release-images-v1`, the umbrella `version`,
`source_revision`, release `repository`, and exactly eleven `images` records:

- desk-tools, assay-harness and desk-base;
- intake-desk, worker-desk, pr-review-desk, verify-desk and the-desk;
- codex-runtime and deskd;
- verify-runner.

Each record has `name`, `platform` and a complete
`<repository>:<umbrella-tag>@sha256:<registry-manifest-digest>` reference.
`platform` is `linux/amd64` for ten images. The verify-runner record names
`linux/amd64,linux/arm64` and its digest is the image index (manifest list)
digest, not a per-platform one. One reference then serves both host
architectures: the engine selects the native platform, and the index bytes the
digest covers name each per-platform manifest digest, so the pin stays
immutable for both. Records from releases before the multi-arch runner carry
`linux/amd64` for verify-runner; the contract still accepts them when a consumer
validates an older release, while a new release must record both platforms.
The producer validates new records against the current eleven-image set.
For pinned releases, pass `names=(NAMES, PRE_CODEX_NAMES, LEGACY_NAMES)` to
`validate()` to accept any of the three complete sets. `PRE_CODEX_NAMES`
covers the ten-image releases that include deskd and predate codex-runtime.
`LEGACY_NAMES` covers the nine-image releases that predate deskd. A consumer
that requires deskd can accept just `(NAMES, PRE_CODEX_NAMES)`.
`verify-runner-image.txt` contains exactly its matching reference plus a newline.
Both files are listed in `checksums.txt`. `tools/release/images_contract.py`
rejects missing/duplicate images, wrong tags, repositories, platforms or source
revisions, bare mutable tags, and a disagreeing runner reference.

The reference digest is a registry manifest digest, never a local image config
id. These checks establish integrity and version alignment, not signed build
provenance or an atomic transaction across GitHub and GHCR.

## Consumer operation

Download the selected release's checksums and reference artifacts, verify the
artifact bytes, validate the manifest against the selected version, source
revision and release repository, then update repository/cell pins together.
For a verify-runner consumer, copy `verify-runner-image.txt` into its image lock
and move the accompanying tool-version marker in the same change. Do not force
`--platform linux/amd64` when running a multi-arch runner reference: let the
engine pick the host's platform, or pass the host's own platform, so an arm64
host runs the native image instead of an emulated one.
The Kubernetes desk package keeps the selected release's `release-images.json`
byte for byte beside its manifests; its offline check pins that record's sha256,
validates it with this contract and requires every role reference to equal the recorded one
(`containers/k8s/README.md`, "Image provenance").

If a required image/reference is absent, report the producer release incomplete
for that consumer. Do not repair it by building an image in the re-pin process.
Releases published before this producer lands cannot be enriched in place: use
the established legacy references for those releases or select a later complete
release. Local root-owned tool installation remains a separate operator act.

## Validation

```sh
python3 -B -m unittest tools.release.images_test tools.release.ci_step_test -v
sh containers/scripts/layer-secret-scan.test.sh
sh containers/scripts/layer-secret-scan.mutate.sh
```

The image-producer tests use fake Docker and check real metadata and artifact
bytes without registry access. `ci_step_test` checks, from outside that suite, that
CI still runs it on the `rest` shard, fails the shard when it fails and stops
it within 15 minutes. Both read workflow settings through
`tools/release/workflow_keys.py`, a closed reader that accepts only the forms
these three workflow files use, each read exactly as written: `key:` and
`key: value` with a plain key, plain sequence items that start with no
indicator character (`-` and `?` among them), one-line plain values
(no `: ` inside, no `:` at the end), one-line double-quoted values with no
backslash, one-line single-quoted values with no quote inside, one-line flow
sequences of such items, and a bare `|` block scalar only as a step's `run` or
as the `path` under a step's `with`. A `uses` value must be an action pinned to
a full commit SHA. A sequence item is a dash and exactly one space, and lines
nest the way YAML nests them: one mapping's keys share a column, one
sequence's dashes share a column two past the key that holds them, and an
item's keys sit two past its dash, so a step ends where YAML ends it. The
reader takes the text as stored on disk (`workflow_keys.load`), so a carriage
return is seen. Every other line (an escape sequence, a doubled quote, a
`>` or chomped block scalar, a block scalar anywhere else, a flow mapping, an
anchor, a tag, a quoted or spaced key, a key written twice, any other spacing
after a dash, a key or dash outside its column, a tab, a carriage
return or another control, format or separator character) is unread, and
every unread line is refused, wherever it sits in the file, so keep these
workflows in that form. Job and step text is cut where
the reader ends the job or step, and a step name used twice in one job counts
as no step at all. The publishing jobs (`artifacts`, `runner-arm64`, `release`) and their
steps must not set `continue-on-error` in any form, except the two optional
release Go cache steps, and each of those is exempt only while its whole content
(every key and value, in order) matches its pin and no other step shares its
name. The publishing jobs must not set step `defaults` (nor may the workflow),
no step in one may set `shell` or `working-directory`, each job's own
environment is pinned (only `CGO_ENABLED: "0"` on `artifacts`, none on the
other two), and each step's `if` must match its pin, so a step with no pinned
condition may not gain one. The publisher's approval, needs, runner, step order,
dry-run guards and native arm64 directory, the permissions and environment of
every job, `persist-credentials: false` on every checkout in the test and
publishing jobs, and the upload and download settings are read from the
reader's keys, never from job text, so a line in a comment, a run script or a
`with` block scalar never counts. Each platform upload in `artifacts`, the
native image's upload, the report upload and every `actions/download-artifact`
step in `runner-arm64` and `release` must hold exactly its pinned `with`
inputs: the build downloads read every `release-build-*` artifact, merged,
each platform upload is uncompressed, fails when it finds no files and its
path holds exactly its pinned lines, in order (no `!` exclusion, no added
pattern, no expression), and the native image's upload path holds exactly the
archive and its receipt. No other step in any job may have a
`with` `name` that can start with the `release-build-` prefix: a fixed name
under it is refused, and so is an expression whose fixed text before it is
empty or still a start of the prefix. Only `release` may
grant a write, the workflow default is `contents: read` alone, and no job may
name its environment with an expression. The test and publishing
jobs must not run in a `container`, and no job may call another workflow (a
job-level `uses`). The workflow environment must hold only `GO_VERSION`,
and the test and CI shard jobs must not set their own. The CI step must hold
only `name`, `if`, `timeout-minutes` and `run`, and the Go regression test file
that runs every release suite is pinned whole. The publisher's script checks,
the two `sha256sum -c` checks of the restore step among them, look for fixed
lines among the live, non-comment lines of one named step's `run` script, each
as a whole line, so the same text in another key, another step or beside other
text on its line (`|| true` after it, say) does not count. Not checked:
whether the shell executes such a line (a heredoc, a dead branch, or another
line of the script such as `set +e` can stop it), other files
in that Go package, earlier steps that write `GITHUB_ENV` or `GITHUB_PATH`, a
step's own `env` in a publishing job (a shell startup variable set there is not
refused), the commands and conditions of the test job's suite steps (the legs
that are not mutation harnesses; the matrix holding them is checked), and a
transfer made other than through `actions/upload-artifact` or
`actions/download-artifact`. The scan suites separately prove real-key and
hidden-layer detection, fail-closed errors and exact-label precision. The
complete release workflow must still be exercised after maintainer promotion.

The changelog-roll job uses the same board-writer App through the token action's
`client-id` input. Configure its public client ID as the `BOARD_APP_CLIENT_ID`
variable in the protected `board-writer` environment; the existing
`BOARD_APP_PRIVATE_KEY` secret remains the signing key. The client ID is not the
numeric App ID.

## Runner Debian dependencies

The Dockerfile owns the direct Debian bookworm package pins. Their risk assessment
is recorded on [issue 3469](https://github.com/medici-finance/assay/issues/3469#issuecomment-6272973965).
The row tools `jq`, `shellcheck` and `tmux` are separate direct Debian pins, added because
rows run offline and cannot fetch a tool they call
([issue 4684](https://github.com/medici-finance/assay/issues/4684),
[issue 4318](https://github.com/medici-finance/assay/issues/4318)). Issue 3469 does not
cover them; their risk summary (publisher, exact versions and release dates, permissions,
persistence, transitive packages) is recorded on #4771. The `jq` pin is a
`bookworm-security` version, which the archive drops once superseded, so that build fails
closed and needs a reviewed pin update sooner than the others.
`ripgrep=13.0.0-4+b2` is one more direct Debian pin in the same block, added because many
Verify rows end with an `rg -q` named-PASS guard that exits 127 in a runner without it
([issue 4811](https://github.com/medici-finance/assay/issues/4811)). It installs only
`/usr/bin/rg` (plus completions and docs), has no maintainer scripts, and pulls in no package
the base image does not already ship on `linux/amd64` or `linux/arm64`; its risk summary is
recorded on #8867. `check.py` runs `rg -q` on a go test PASS line, and
`verifyrunner_rg_test.go` holds the pin and the probe in place.
`unshare` has no pin of its own: it ships in the base image's `util-linux`. `check.py`
probes it anyway, so a base image that drops it stops the release, and the same test
keeps that probe in place.
`poppler-utils=22.12.0-2+deb12u3` is one more direct Debian pin in the same block, added
because some Verify rows read a rendered PDF's text with `pdftotext` and exit 127 in a runner
without it. Its risk summary (publisher, exact versions and release dates, permissions,
persistence, transitive packages, the rejected alternative) is recorded on #9054. It admits the
package and exactly the 27 bookworm packages it pulls in on `linux/amd64` and `linux/arm64`,
and the Dockerfile pins every one of them at its assessed version, so apt chooses none of
their versions. The direct pin is a bookworm security update, so like `jq` it fails closed once
superseded, and so does any transitive pin the archive replaces. As with PostgreSQL, the build
does not fail on an extra unpinned package, so confirm from the staged build's `packages.txt`
that apt installed these 28 and nothing else new. No package in the set installs a set-id
file, a service or a timer; `fontconfig-config` runs a `postinst` at build time only.
`check.py` runs `pdftotext -v`, and `verifyrunner_rg_test.go` holds the direct pin, all 27
transitive pins and the probe in place. A change to any of them is a new assessment.
`node` and `npm` are not Debian packages
([issue 9193](https://github.com/medici-finance/assay/issues/9193)). #9054 first shipped
bookworm's `nodejs` (Node 18, with 8 transitive packages and no `npm`), but the npm staging
step needs Node 22 or later and its `npm`. The `nodefetch` build stage now fetches the fleet's
pinned upstream release, the same `NODE_VERSION` and per-architecture sha256 ARGs as
`containers/base/Dockerfile`, over https, checks the `.tar.xz` against the pin before unpacking
it, and fails closed on any other architecture or a mismatch. Only the `node` binary, the
`npm` package bundled with that release and a two-line `npm` wrapper reach the final stage, as
`root:root` under `/usr/local/bin` and `/usr/local/lib/nodejs`: no `corepack`, no `npx`, no
headers and no globally installed package, and `xz-utils` stays in the build stage. The last
RUN gates `node --version` on the pin and `npm --version` on major 10, refuses an
`/usr/bin/node`, `npx` or `corepack`, and adds `/usr/local/lib/nodejs` to the install-mode
gate. `check.py` requires `node --version` to print exactly the pinned version and runs
`npm --version`. `verifyrunner_node_test.go` holds the pin equal to the base image's and to a
reviewed `knownToolTarballs` row, and holds the check, the copy, the gates and both probes in
place. To bump Node, follow the base image's procedure in `containers/README.md` and change
both Dockerfiles, `basepins_test.go` and `check.py` in one change. The version bundled with
`npm` follows from the Node pin and is not pinned separately.
`yq` is not a Debian package: bookworm's `yq` is a different program. The Dockerfile
fetches mikefarah yq's static release binary over https, checks it against a per-architecture
sha256 pin (amd64 and arm64) before installing it root-owned at `/usr/local/bin/yq`, and
fails closed on any other architecture or a mismatch
([issue 5531](https://github.com/medici-finance/assay/issues/5531)). A version bump
updates the version and both checksums together, and `verifyrunner_yq_test.go` must list
the new trio; its risk summary is recorded on #5531.

PostgreSQL 15's server binaries (`initdb`, `postgres` and `pg_ctl` in
`/usr/lib/postgresql/15/bin`, which is not on PATH) are a separate set of exact Debian pins,
added for the in-namespace PostgreSQL row lane under DR-verifyrun-pg-lane. Their risk summary
(publisher, exact versions and release dates, what the packages install and run, persistence,
transitive packages) is recorded on #8392, where the maintainer confirmed it. It admits
`postgresql-15=15.20-0+deb12u1` and exactly the 13 bookworm packages it pulls in on
`linux/amd64` and `linux/arm64`, with zero upgrades and zero removals. The Dockerfile pins all
14: `postgresql-15=15.20-0+deb12u1`, `postgresql-client-15=15.20-0+deb12u1`,
`libpq5=15.20-0+deb12u1`, `postgresql-common=248+deb12u2`,
`postgresql-client-common=248+deb12u2`, `ssl-cert=1.1.2`, `libjson-perl=4.10000-1`,
`libc-l10n=2.36-9+deb12u14`, `locales=2.36-9+deb12u14`, `libicu72=72.1-3+deb12u1`,
`libxml2=2.9.14+dfsg-1.3~deb12u6`, `libz3-4=4.8.12-3.1`, `libllvm14=1:14.0.6-12` and
`libxslt1.1=1.1.35-1+deb12u4`. A build that would select any other package or version needs a
new assessment, not a wider pin set. The first five are `bookworm-security` versions, so, like
`jq`, they fail closed once superseded. The image holds binaries only. The install step turns
off the default cluster before the packages are configured and denies every service start
while it runs. In the same layer it deletes the service enable links and the generated
snakeoil key and certificate, then fails the build if any of them, a cluster or a data
directory is left. `check.py` proves `initdb` and `postgres` run and report major 15 on each
platform; `witness.sh probe` starts and stops one server inside the probe's own namespace,
which the release fence cannot. Before publication, confirm from the staged build on
`RUNNER_BASE` itself, on each platform, that apt resolved exactly the admitted transaction
(these 14 packages newly installed, nothing else installed, upgraded or removed): the build
does not fail on a fifteenth unpinned package, and `packages.txt` only records one. Then
inspect both images and their layers
against the base, check the installed inventory for advisories, and record the runtime
account (the package creates the `postgres` system account), the inventory and the
candidate digest. A pin change updates this paragraph and `verifyrunner_postgres_test.go`
together.
[Package assessment](https://github.com/medici-finance/assay/issues/8392) ·
[Maintainer approval under DR-verifyrun-pg-lane](https://github.com/medici-finance/assay/issues/8392#issuecomment-7419494510)

For the other direct pins, apt resolves transitive dependencies from the base suite during the approved build;
`/usr/local/share/verify-runner/packages.txt` records every installed Debian package
and version in the immutable image, including transitive dependencies and Python.
The capability check logs Python distribution versions separately. This is a record
of the built image, not a claim of bit-for-bit package-resolution reproducibility.
An unavailable direct pin fails the build and requires a reviewed update; runtime
package installation is never a recovery path. The release manifest remains the
existing versioned image-reference contract, without a second dependency manifest
for consumers to reconcile.

The source-side fake-Docker tests run in pull-request CI. They prove the capability
check uses the release-owned source payload, keeps its declared resource bounds,
precedes all pushes, and stops publication on a simulated import-error exit. The
two error modes cover the same producer path; they do not independently execute
either library. The real probe rejects the deficient v1.0.50 image. A corrected-image
pass still needs the approved release build; source tests do not qualify a runner or replace fresh
released-image pinning and independent qualification.

## Runner git

The admitted runner calls `/usr/bin/git` and needs `git --attr-source`, which
arrived in git 2.41; the Go base image's Debian git is 2.39.5. The runner image
therefore builds git in its own `gitbuild` stage from the same pinned upstream
tarball and sha256 as `containers/base/Dockerfile`, purges the distro git, and
installs the built one over `/usr`. The source-built git is not a Debian
package, so it does not appear in `packages.txt`. The last layer runs
`containers/scripts/git-floor-check.sh` under the runner's fixed `PATH`, so an
image whose git is below the floor fails the build. The image stays offline at
runtime: the tarball is fetched only during the build. A git bump changes the
pair in both Dockerfiles in one change.

## Runner Go module cache

Rows run with no network, a read-only root and `GOPROXY=off`, so the Go modules
they resolve must already be on disk. Which modules that is comes from the source
under verification, never from the image: the roots are listed in the tree's own
`images/verify-runner/go-module-roots.txt` (#4683).

That list covers the whole tree. Every tracked Go module whose `go.sum` names a
module is listed, or is named on a `# not provisioned: <root> — <reason>` line.
`deskd` is the one such module: it requires this repository's own `tools/desk`
module by version from the public proxy. The cluster stager still refuses that
owner path, and the host-only public proof does not provision this omitted root;
rows that build it cannot run offline in this lane. The statusgen test
`TestModuleRootsCoverTree` fails when a module with requirements is added and not
listed. Without it, that module's offline rows would stop on module resolution,
and the pre-row gap check, which reads only the listed roots, could not name the
cause. `TestRunnerCopiesReplaceTargets` holds the image's Dockerfile to copy the
`go.mod` of every directory a listed root replaces a module with.

**A container on the host.** `statusgen verifyrun --sandbox container` downloads the modules itself,
on the host, before the first check: `go mod download` for each `go.mod` of the commit under test,
and of the base commit where the run compares with it. Only the `go.mod` and `go.sum` files are laid
out for it, so no code of the commit runs, and `go.sum` binds every module. The environment is built
from nothing but the host's `GOPROXY`, `GOSUMDB`, `GONOSUMDB`, `GOPRIVATE` and `GONOPROXY` and its
proxy and certificate settings: set `GOPRIVATE` for module paths that must not reach a public proxy.
Every check then runs without network, with `GOPROXY=off` and `GOTOOLCHAIN=local`. A module that
could not be downloaded makes a check that needs it unknown, never a failure.

**A run in a pod.** The pod has no network, so the modules are staged before it
(`images/verify-runner/stage-cache.sh`), and `witness.sh` passes the cache to
`statusgen verifyrun --ordered … --module-cache <dir>`. The cache must hold `cache/download` as
`go mod download` leaves it: statusgen takes the archives from there, holds each one against the
`go.sum` of the ordered commit and unpacks them into a folder of its own. When one does not match,
every check is unknown. The run also copies the ordered commits out of the clone, so `TMPDIR` needs
room for a second copy of both.

**Roster, history and user.** A check gets a home of its own that holds a read-only copy of the roster
cut down to the keys the lint reads, a clone of the ordered commit with the default branch's commit
under `origin/`, and the caller's user id. None of them needs a flag or a mount. The order carries that
copy, so it names the accounts of the roster and the repositories that are stated public.

**The baked cache.** The image also bakes a cache: its
Dockerfile copies the release's `go-module-roots.txt` to
`/usr/local/share/verify-runner/go-module-roots.txt` and runs `go mod download` for
each root it lists, from the release's own `go.mod` and `go.sum`. That cache
matches the source the release was built from, not a tree verified later, so it is no replacement for
a staged one.

## Cluster entrypoint inputs

What `stage-source.sh`, `stage-cache.sh` and `witness.sh` establish for
themselves, and what stays with the Job:

- All three, and the credential helper `stage-source.sh` writes, start with
  `#!/bin/bash -p`. Bash then reads no `BASH_ENV` or `ENV` startup file and
  imports no function from the environment. This holds when the script is
  executed directly, not when it is passed to `bash` as an argument. The rest of
  the environment (`PATH`, the dynamic loader's variables, `HOME` and the `VR_*`
  test hooks) is not the script's to screen before it starts: it rests on the
  Job's env allowlist and admission policy, which are not part of this
  repository.
- Bash still passes `BASH_ENV`, `ENV` and exported functions on to the
  processes it starts, so `witness.sh` hands its children an allow-list.
  Children get only a short list of names (the locale, the time zone, the terminal and the Go
  settings), plus `HOME` and `TMPDIR`. Each name is passed only when the
  caller set it, and a proxy or module-proxy URL carrying `@` is dropped.
  Every other variable is unexported when the script starts. Every child that
  runs a shell or a check (the probe's network checks, the namespace wrapper,
  statusgen and the checks it runs) starts under `env -i` with only those names.
  An exported function's variable (`BASH_FUNC_<name>%%`) cannot be unexported
  from inside bash, so only `env -i` leaves it behind. Other children, such as
  `readlink` and `cp`, run no shell and can still receive it.
- `stage-cache.sh` refuses a `.` or `..` segment in `--repo`, and a clone whose
  recorded origin is not `https://github.com/<--repo>.git`.
- It is could-not-check, before any download, when a directory replacement leads
  to a `go.mod` that was not screened (under `vendor/` or `testdata/`, outside
  the clone, or absent).
- It downloads with `GOENV=off` and `GOPRIVATE` naming the repository owner in
  any letter case, so with `GOVCS=*:off` no module under the owner is fetched.
- A module of the clone that reaches another module declared in the clone by
  version alone is skipped: no directory replacement in its own `go.mod` covers
  it, directly or through the directories it replaces. It gets a `stage-skip`
  line naming it and is never downloaded, so it sends nothing. The rest of the
  clone is still staged, and a row that needs the skipped module finds no module
  in the cache. `deskd` in this repository is such a module: it requires
  `tools/desk` by version. When every module is skipped, the stage is
  could-not-check.
- `witness.sh` reads the host's order from `/run/verify-admission/order.json` and exits 2 before any
  check when it is missing or names another brief or commit. It opens an empty network namespace in
  which only loopback is up, runs `statusgen verifyrun --ordered <order> --out <file>` there, and
  prints the answer as its last log line, `vr-answer <base64>`, only when statusgen's last line
  reports writing that file. This is no proof of who wrote the file. The host's
  `statusgen verifyrun --take-over <file> --order <its own order>` compares commit, checks and image
  with what it ordered, and only then writes a record, under its own account.
- When the order grants `ASSAY_TEST_POSTGRES_DSN`, `witness.sh` hands statusgen a script that starts
  a disposable PostgreSQL server inside that namespace for each check that needs one, once at each
  commit, and removes it afterwards. Each server has a new data folder and new random passwords,
  listens on loopback only, asks for `scram-sha-256` on every connection, and gives the check a role
  that may create databases and roles and is no superuser. A check whose server does not start is
  unknown.
- `witness.sh` names every place that a check can write to (`--swept`): `/tmp`, `/work`, the user's
  home, `/var/tmp`, `/dev/shm`, `/dev/mqueue` and `/dev/termination-log`, as far as this user can
  write there. statusgen removes what a check left there before the next one
  starts, and stops trusting the run when a file that was there before has changed. So the Job may
  mount nothing else that the container can write to.
