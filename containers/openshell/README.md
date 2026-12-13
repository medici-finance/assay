# Run one Verify row with OpenShell

This opt-in pilot runs [forge-neutral/53, Verify row 4](../../docs/streams/forge-neutral/brief-53-qualified-native-mirror-attempt-accounting-and-retry-metadata.md)
before a fresh [forge-neutral/54](../../docs/streams/forge-neutral/brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md)
worker pickup. It targets a single offline Go check. The guest runs the named
test with Go's JSON reporter and requires the package, parent test and all
11 coordinator cases to pass. The command digest identifies the original
Verify row. The artifact digest covers the fixed case summary.

The [enrollment](enrollment.json) identifies the two briefs, the Verify
row, the exact command digest and expected output. The launcher checks
its local copy. Pickup reads the enrollment and both briefs directly at
the same local `origin/main` commit. The desk binary carries no stream
configuration. The Assay maintainers own changing or retiring this pilot
after the consumer runs.

The observation is unsigned local data. It can stop a dispatch. It cannot
approve work, clear an existing hold, satisfy a dependency, sign a receipt
or replace landed Evidence. Keep the launcher, checkout, observation
directory and image provenance under the operator's control. A digest
alone cannot establish where a test ran.

## Prepare offline

Use a reviewed Assay checkout with a current local `origin/main`, Git,
Python 3.12+ and Go matching `forgeread/go.mod`. From the repository root
run the tests and export to a fresh directory. Run the Python suite even
when the repository checks are green. The CI jobs do not run this suite.
Record the revision, test result and bundle digest together.

```sh
set -eu
python3 -B -m unittest discover -s containers/openshell
go -C tools/desk test -timeout=90s -count=1 -run '^TestOpenShell' ./cmd/deskdispatch
work=$(mktemp -d)
revision=$(git rev-parse refs/remotes/origin/main)
pilot=containers/openshell/pilot.py
pin=$(python3 -I -B "$pilot" prepare --revision "$revision" --bundle "$work/bundle")
printf '%s\n' "$pin"
```

Keep this pin separately for dispatch. Pickup compares the supplied value
with the observation. The operator is responsible for obtaining it independently.
Use the same reviewed checkout and Git archive settings for both exports.
If the pins differ, check local attributes such as export-ignore, export-subst
and line endings before rebuilding. The bundle contains the reviewed
guest script, enrollment and just `forgeread/go.mod`, `mirror` and `refresh`
from the specified commit. The host rebuilds the bundle before launch.
The guest checks its contents before and after testing with a fresh cache,
local toolchain and module downloads disabled.

## Qualify a disposable image

An authorized image builder selects the linux/amd64 `codex-runtime`
reference from the [release manifest](../../docs/release-images.md#published-reference-artifacts).
Set `RUNTIME_TAG` to its tag and `RUNTIME_SHA256` to the 64 hex digits after
`sha256:`. Use the prepared bundle as the entire build context.

```sh
docker build --platform linux/amd64 --network=none \
  --build-arg RUNTIME_TAG="$RUNTIME_TAG" --build-arg RUNTIME_SHA256="$RUNTIME_SHA256" \
  -f containers/openshell/Dockerfile -t assay-verify:pilot "$work/bundle"
openshell policy lint containers/openshell/policy.yaml
```

The platform operator owns image promotion and gateway qualification.
Obtain the promoted image's immutable registry reference as `IMAGE` from
the approved build record. Check that it matches this bundle and base.
Keep the build log and policy lint result with that record. A successful
lint run cannot confirm that the image builds or runs on the gateway.
Pickup checks image reference syntax only. The pilot has no image publishing
job or provider configuration.

## Run on an approved test gateway

Use an isolated operator profile with no default providers. Set `OPENSHELL_GATEWAY`
to the approved gateway name in that profile. The launcher targets OpenShell
0.1.11. Before relying on a run, confirm in the gateway's own records that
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

For the existing same-repository worker dispatch of `assay--forge-neutral--54`,
append both options to its normal `deskdispatch` invocation.

```sh
--openshell-proof "$work/observation.json" --openshell-bundle-sha256 "$pin"
```

Use the independent pin from preparation. A changed revision, changed row,
modified consumer, incomplete result or elapsed 900 seconds since launch
requires a fresh run. Creation, execution and teardown all count toward that window.
Omitting both options leaves ordinary pickup unchanged.
Stop the pilot by reverting to that invocation under the platform's rollout
policy. Before expanding enrollment, record a real create, offline run,
deletion and pickup, plus a held pickup with a mismatched pin. Keep existing
operations in place until the platform owner accepts those results.
