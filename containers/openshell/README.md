# Run one Verify row with OpenShell

This opt-in pilot runs [forge-neutral/53, Verify row 4](../../docs/streams/forge-neutral/brief-53-qualified-native-mirror-attempt-accounting-and-retry-metadata.md)
to rehearse [forge-neutral/54](../../docs/streams/forge-neutral/brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md)
worker pickup. It targets a single offline Go check. The guest runs the named
test with Go's JSON reporter and requires the package, parent test and all
11 coordinator cases to pass. The command digest identifies the original
Verify row. The artifact digest covers the fixed case summary.

The [enrollment](enrollment.json) identifies the two briefs, the Verify
row, the exact command digest and expected output. The launcher checks
its local copy. Pickup reads the enrollment and both briefs directly at
the same local `origin/main` commit. The desk binary carries no stream
configuration. The Assay maintainers own changing or retiring this pilot
as the enrollment changes.

The observation is unsigned local data. It can stop a dispatch. It cannot
approve work, clear an existing hold, satisfy a dependency, sign a receipt
or replace landed Evidence. Keep the launcher, checkout, observation
directory and image provenance under the operator's control. A digest
alone cannot establish where a test ran.

## Stage the Kubernetes pilot

Use a clean, reviewed Assay checkout at a freshly fetched `origin/main`.
Use Git, Python 3.12+, Go matching `forgeread/go.mod` and the released
`deskdispatch` with both OpenShell options. Run the Python suite explicitly.
Keep the results with the release record.

An operator must first verify the release and its tag through the usual
release process. Fetch the tag locally. Put `checksums.txt`,
`release-images.json` and `verify-runner-image.txt` from that same release
in a directory outside the checkout. Set `assets` to its absolute path.
Set `version` to a published tag containing this change (target v1.0.101).
Wait for publication. If any file under `containers/openshell` (including this
guide) or the release reader has changed on main, use a matching later release.
The checksums detect mismatched downloads. They cannot establish provenance.

```sh
set -eu
python3 -B -m unittest discover -s containers/openshell
go -C tools/desk test -timeout=90s -count=1 -run '^TestOpenShell' ./cmd/deskdispatch
work=$(mktemp -d)
pilot=containers/openshell/pilot.py
stage="$work/stage"
python3 -I -B "$pilot" stage-k8s --version "${version:?select the matching published tag}" \
  --release-dir "${assets:?select the verified release assets}" --output "$stage"
revision=$(cat "$stage/revision")
pin=$(cat "$stage/bundle-sha256")
RUNTIME_TAG=$(cat "$stage/runtime-tag")
RUNTIME_SHA256=$(cat "$stage/runtime-sha256")
```

Staging is offline. The [image contract](../../docs/release-images.md#published-reference-artifacts)
checks the tag's commit and selects the linux/amd64 `codex-runtime` digest.
The pilot and release reader must match the tag. The bundle uses the local
`origin/main` revision that pickup will check. Record that revision and
the pin separately from the observation. Never take the pin from the result.

For development without release assets, `prepare --revision REV --bundle DIR`
exports the same bundle to a fresh directory given a full commit ID.
It skips release validation. The host rebuilds the bundle before launch.
The guest checks its contents before and after testing with a fresh cache,
local toolchain and module downloads disabled.

## Qualify a disposable image

An authorized builder uses just the staged bundle as the build context.

```sh
docker build --platform linux/amd64 --network=none \
  --build-arg RUNTIME_TAG="$RUNTIME_TAG" --build-arg RUNTIME_SHA256="$RUNTIME_SHA256" \
  -f containers/openshell/Dockerfile -t assay-verify:pilot "$stage/bundle"
openshell policy lint containers/openshell/policy.yaml
```

The platform operator owns image promotion and gateway qualification.
Obtain the promoted image's immutable registry reference as `IMAGE` from
the approved build record. Check that it matches this bundle and base.
Keep the build log and policy lint result with that record. A successful
lint run cannot confirm that the image builds or runs on the gateway.
Pickup checks image reference syntax only. The pilot has no image publishing
job or provider configuration.

## Install the test gateway on Kubernetes

Only a platform operator should run the following steps. Use an approved,
isolated test cluster with Linux amd64 capacity, Landlock, RBAC, a default
StorageClass, a CNI enforcing ingress and egress NetworkPolicy and access
to the promoted image. Follow the [OpenShell 0.1.11 prerequisites](https://docs.nvidia.com/openshell/v0.1.11/kubernetes/setup).
The platform must already have the Agent Sandbox CRD and controller.
Use Helm 3 and the OpenShell 0.1.11 CLI.

Obtain the chart from the [upstream installation source](https://docs.nvidia.com/openshell/v0.1.11/kubernetes/setup).
The installer checks the archive against the SHA-256 of the chart content
layer from [the published OCI manifest](https://quay.io/v2/ai-openshell/charts/openshell/manifests/sha256:666adbafe3a89f304fb7e8b78145d12cfad8ecffbdd2cf687d2f41cecdf0bd0a).
Helm receives a private copy of the verified bytes. The gateway, sandbox
runtime and supervisor pins in `gateway-values.json` are the OCI index
digests of `quay.io/ai-openshell/{gateway,sandbox,supervisor}:0.1.11`.
The promoted pilot image supplies the default workload digest. Update all
four pins together when changing OpenShell releases. Stop on any mismatch.

```sh
helm pull oci://quay.io/ai-openshell/charts/openshell --version 0.1.11 --destination "$work"
```

Confirm the context identifies that cluster and reserve the fresh namespace
`assay-openshell-pilot`. This command writes cluster resources. It prints
the target and installs Helm release `openshell` from chart 0.1.11 with
[these values](gateway-values.json). It never upgrades an existing release.

```sh
python3 -I -B "$pilot" install-k8s --context "${context:?select the approved test context}" \
  --chart "$work/openshell-0.1.11.tgz" --image "$IMAGE" --allow-install
```

The gateway uses ClusterIP and mutual TLS. Use the platform's private
connection and [authenticated client profile](https://docs.nvidia.com/openshell/v0.1.11/kubernetes/access-control)
for this release. Keep credentials out of the checkout, build and evidence.
Do not disable authentication or expose the service to complete this step.
After a timeout or failed install, retain Helm diagnostics privately.
Check the release and any resources left
in the namespace before deciding whether to clean up or retry.

## Run on the Kubernetes gateway

Use an isolated operator profile with no default providers. Set `OPENSHELL_GATEWAY`
to the approved gateway name in that profile. The launcher targets OpenShell
0.1.11. Export the gateway name and confirm the profile points to this
installation. Check the Kubernetes driver in `openshell gateway info -o json`
and the connection in `openshell status --output json`. Stop if either is
uncertain. Before relying on a run, confirm in the gateway's own records that
the named sandbox ran on the intended gateway and was deleted. The
launcher's printed target alone cannot confirm either step.

The following command contacts the configured gateway. It prints the
gateway name, sandbox name and image before creation. The policy requires Landlock, UID
and GID 999, a read-only bundle and no network policies.

```sh
OPENSHELL_GATEWAY="${OPENSHELL_GATEWAY:?select a named test gateway}" \
python3 -I -B "$pilot" verify --revision "$revision" --allow-gateway \
  --image "$IMAGE" --bundle-sha256 "$pin" --proof "$work/observation.json"
```

The launcher sends only a nonce and bundle digest over stdin. It publishes
a new file only after matching the response and confirming deletion. A
failure holds the pilot. There is no host execution fallback. If creation
times out, deletion fails or the launcher is interrupted, have the operator
check the printed sandbox name and confirm cleanup before retrying.

## Rehearse pickup

Run this immediately on the worker host with the released `deskdispatch`.
Use the independent pin from staging. The consumer brief is complete.
Both invocations use `--dry-run`. Neither claims work or reopens a brief.

```sh
python3 -I -B "$pilot" rehearse --proof "$work/observation.json" --bundle-sha256 "$pin"
```

Expect a hold for a deliberately different pin followed by a plan for the
matching pin. A changed revision, changed row, modified consumer, incomplete
result or elapsed 900 seconds since launch requires a fresh run. Creation,
execution and teardown all count toward that window.

Record the release and image digests, main revision, bundle pin, gateway
identity, namespace, sandbox name, workload Pod creation, all 11 passing
cases, deletion and both pickup results. Check the platform records for the
intended cluster and confirm the sandbox and its Pod are gone. A dry run
cannot qualify an actual worker claim. A real pickup needs a separately
reviewed enrollment with an eligible consumer and both `--openshell-proof`
and `--openshell-bundle-sha256` on the ordinary dispatch.

Leave ordinary pickup unchanged by omitting both options. To stop the
pilot, suspend pilot launches, confirm cleanup, retain the records and
have the operator remove only the isolated release under platform policy.
Leave shared controllers and CRDs in place.
