# Trusted compatibility cellctl component

This opt-in Kustomize root reuses the historical five-role base while setting every
workload to zero replicas. It adds exact-name role-custodian reads/scale/attach only.
The five candidate image pins are published; operator preparation and custody values
remain unresolved. Replace the remaining `REQUIRES_*` values in an adopter-owned
reviewed copy; do not apply this template. The existing base and its v1.0.52 release
record stay unchanged. The inherited node selectors restrict all five workloads to
`linux/amd64`; these role images do not provide ARM64 support.

`candidate.json` binds the five role manifest references from
`candidate-release-images.json`, a byte-identical copy of the `release-images.json`
published by the umbrella release whose tag the references carry. Its SHA-256 is
that release's `checksums.txt` entry; `candidate.json` records it as
`record_sha256`, with the release's `source_revision`. The release's attestations
bind the release workflow and that source.

Once a maintainer applies the staged roll step (`tools/pairedversions/release.yml.patch`),
every release re-pins the candidate after the cut. Until then a re-pin is a manual run of
the same stamp, and the CI check below catches drift. `pairedversions stamp-candidate`
copies the release's published record, checks it against the same release's
`checksums.txt`, and rewrites `candidate.json`, the `workloads.yaml` images and the
example profile's images. It refuses a record missing any role image and never
touches `custody.json`. The `pairedversions` check (`make paired-versions`) fails
when the copy is not the published record, when a consumer names another image, or
when a newer release has gone un-pinned for more than seven days. Re-pin only
through the stamp, from the published record, never from a local build. The source
packages the bounded launcher through desk-base into each role image, preserving
its credential entrypoint. These are published manifest references, not local
Docker config IDs, source hashes or synthetic fixture pins. The multi-platform
verify-runner entry in the unchanged release record is a separate image.

The image must contain `/usr/local/bin/desk-session` and its image-owned Python
launcher. The existing credential preflight runs first. Preinstall the approved
pinned Claude-compatible package and work inputs on each retained volume. Use the
role instructions baked into `/opt/assay/plugin/skills/<role>/SKILL.md`, or explicitly
select approved custom instructions. Then prepare cold history through the bounded
helper described below before first boot. Normal boot never installs packages or creates missing history.

The operator's profile and mounted launch descriptor must have the same canonical
launch digest. `cellctl check` is offline and makes no API call. The checked profile
selects only a named API context with static credentials and exact TLS identity.
Operator identity, all five role-group memberships, effective network and terminal,
log, node and downstream-log custody require separate human qualification. The RBAC
subjects here are unresolved examples, not new credential grants. Node or collector
log access is not constrained by this Role or by NetworkPolicy.

The agent owns its ordinary STOP/claim/work controls. The launcher does not grant
work authority. Down requires explicit custodian confirmation of idle and reconciled
claims/effects, stops the whole private process namespace, and waits for exact native
container termination plus the clean lower-layer acknowledgement. Dirty, absent or
corrupt history, same-Pod restart, unmeasured old work and lost acknowledgement stay
held. There is no automatic failover, force deletion, history reset or claim release.

Attach is presentation only. Disconnect/reconnect/resize starts no agent. Retained
files, conversation continuity and process continuity are separate observations;
PVC retention supplies only the filesystem part.

## Remaining preparation and qualification

Use the [custodian preparation guide](../../../../docs/kubernetes-compatibility-preparation.md)
in each role’s authorized cold preparation context. Supply the pinned agent, model,
work directory and instructions approved for that role. Run the guide’s preparation
command in its default read-only mode to check the inputs, then add `--prepare`
to initialize the unused volume. Both calls use `cellctl compat-prepare` through
the guide’s companion binary and Python delegate.

If the preparation output was lost before the role first booted, repeat the same
selection with `--readback`. It validates the unused prepared state and returns
the same JSON without writing. Copy `launch_id` and `descriptor.initialization_id`
into the operator profile, and use the returned `workload_env` bindings for
`ASSAY_COMPAT_LAUNCH_ID` and `ASSAY_COMPAT_INIT_ID`. Changed inputs or a previously
used volume hold readback.

A custodian must also supply each existing role-custodian group in `rbac.yaml` and
qualify the explicit operator/TLS endpoint, static credential, effective access,
network and transcript custody. Choosing group names or possessing image pins
never grants that custody. The example profile keeps these unresolved values
visible and is not deployable.

`sh containers/k8s/check.sh --compatibility-cellctl --self-test` first checks
synthetic hostile fixtures, then checks the actual rendered component. With the
remaining launch/init placeholders it names the first affected role and environment
variable. The group placeholders also require custodian input.
Fixture success is not the `checked-clean: compatibility cellctl profile` result.
Do not weaken either check or replace preparation values merely to make it pass.

This pin checkpoint follows source checkpoint [#4770](https://github.com/medici-finance/assay/pull/4770).
The remaining operator acts are tracked in [#4772](https://github.com/medici-finance/assay/issues/4772).
Brief 31 stays blocked until its actual profile and required acceptance are complete.
Neither this checkpoint nor the release source supplies the final delivery merge
and first parent required by the independent qualification handoff. Deployment,
credential grants, activation, live model usefulness and adoption remain held.

### Offline interaction suite

From a full source checkout with the candidate's recorded commit available, set
`ASSAY_TEST_DOCKER_HOST` to an explicit local Unix socket for a disposable test
daemon. The daemon needs a cached `python:3.13-slim` or a Python 3 Linux image
selected by its immutable local `sha256:...` ID in `ASSAY_TEST_FIXTURE_IMAGE`.
The runner resolves the local image ID, disables image pulls and container
networking, and mounts only a temporary fixture directory. The Go toolchain and
the desk module dependencies must be available offline.

Run `sh containers/k8s/compatibility/qualify.sh --offline --suite interaction`.
The compiled CLI talks to a synthetic Kubernetes API. Its terminal reaches the
candidate source's actual PID-1 launcher, running a pinned synthetic Claude
adapter in the fixture runtime. Each of the five role records identifies the
published candidate image, executable and runtime digests, terminal execution,
request count and retained task result. This exercises the offline interaction
contract. Running the published images on a Kubernetes target belongs to the
separately authorized real-profile qualification.

To run just the interaction count controls, use the same explicit Docker socket
and cached image selection as the five-role check, then run from the repository root:

```sh
ASSAY_QUALIFY_INTERACTION=1 GOWORK=off GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local \
  go -C tools/desk test -count=1 -run '^TestKubeCompatInteractionCountControls$' ./cmd/cellctl
```
