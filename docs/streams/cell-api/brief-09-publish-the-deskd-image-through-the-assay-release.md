---
brief: assay:assay:cell-api:09
title: Publish the deskd image through the assay release
why: "cell-api/08 builds the deskd image locally, but only the umbrella release produces an image reference anyone may pin, and its image set has no deskd. Adding deskd to that producer gives the service one approved, digest-pinned publication path, so downstream deployments can stop building or publishing deskd on their own and cell-api/05 has a real release record to pin."
wave: 1
depends: ["cell-api/08"]
unblocks: ["cell-api/05"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
gate-why: "Release-image publishing is a supply-chain surface, so the gate was weighed rather than defaulted. All four risk answers are no for THIS brief: it changes the release producer's code, contract and docs and adds one image to the set; it cuts no release, pushes nothing, dispatches no workflow and handles no credential, and the change reverts by an ordinary PR. The act that is irreversible, a published image tag, remains the release workflow's single protected human approval, which this brief neither changes nor bypasses, and the default contract it tightens fails closed. A model gate suffices because that human approval, the pre-push checks and the layer-secret gate stand behind every publication independently of this review."
issues: []
schema: brief-v2
version: 2
id: 9272a1f6-cbd3-470d-bda5-e3f98347c19e
authored: 2026-11-02 by worker-desk
exec-tier: strong
exec-tier-why: The producer, its validation contract, a pinned pre-change consumer record and an unwritable live workflow must stay consistent together; a contract default chosen the wrong way passes every existing test while silently dropping deskd from what the release step enforces.
domain: complicated
outcome: none
sources:
  - docs/streams/cell-api/README.md
  - docs/streams/cell-api/brief-05-package-the-deskd-image-and-generic-kubernetes-service-profile.md
  - docs/streams/cell-api/brief-08-build-the-deskd-binary-and-image-from-public-source-through-the-makefile.md
  - docs/release-images.md
  - containers/k8s/README.md
  - ci/staged-workflows/README.md
  - tools/release/README.md
  - https://github.com/medici-finance/assay/issues/3669
  - freshness-checked 2026-11-02 @ f05c320919d4fc2766f0ba69ff66776748818de9
consumers:
  - "tools/release/images.py: follow-up cell-api/09"
  - "tools/release/images_contract.py: follow-up cell-api/09"
  - "tools/release/images_test.py: follow-up cell-api/09"
  - "docs/release-images.md: follow-up cell-api/09"
  - "docs/docker.md: follow-up cell-api/09"
  - "containers/k8s/check.py: follow-up cell-api/09"
  - "containers/k8s/README.md: follow-up cell-api/09"
  - "deskd/README.md: follow-up cell-api/09"
  - "changelog/deskd-release-image.md: follow-up cell-api/09"
  - "containers/k8s/release-images.json: out-of-scope (the pinned pre-change v1.0.52 release record, kept byte for byte; it is read, never edited)"
  - "containers/k8s/components/compatibility-cellctl/candidate-release-images.json: out-of-scope (the pinned pre-change v1.0.65 candidate release record, kept byte for byte; it is read, never edited)"
  - ".github/workflows/release.yml: out-of-scope (the producer reads its image set from images.py, so no functional workflow change is needed; its 'nine images' comments and dry-run message go stale and are a maintainer's edit, because no App identity writes workflows)"
  - "ci/staged-workflows/release.yml: out-of-scope (held byte-identical to the live workflow by the release tests; it changes only with the live file)"
  - "images/deskd/: follow-up cell-api/08 (the image definition is consumed unchanged)"
  - "deskd image artifact pin and service profile: follow-up cell-api/05"
  - "downstream deployment repository's deskd image pin: out-of-scope (a follow-on outside this repository re-pins it onto the first published release record that carries deskd; no brief is authored here)"
  - "the sibling console repository's own deskd release workflow: out-of-scope (a follow-on outside this repository retires it once the downstream pin has moved; no brief is authored here)"
files:
    - tools/release/images.py
    - tools/release/images_contract.py
    - tools/release/images_test.py
    - docs/release-images.md
    - docs/docker.md
    - containers/k8s/check.py
    - containers/k8s/README.md
    - deskd/README.md
    - changelog/deskd-release-image.md
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: o=$(mktemp) && python3 -B -m unittest discover -s tools/release -p images_test.py -v > "$o" 2>&1 && grep -E '^test_deskd_release_record .*\.\.\. ok$' "$o"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the existing suite passes and `test_deskd_release_record` is ok. With fake Docker, a dry run builds deskd from `images/deskd/Dockerfile` with the `deskd/` context and the source revision, runs its user/label/usage check and the layer-secret gate, and pushes nothing. A publish writes a deskd `linux/amd64` record with a registry manifest digest only after every check. Each of these stops before any push or metadata write: a root or non-numeric user, a revision label that differs from the source, a binary that does not print usage, and a deskd layer-secret finding. Removing deskd from `NAMES` in a scratch copy fails the test. At the pre-delivery base the test does not exist and the grep fails.'
  - id: "2"
    class: ci
    tags: [mutation]
    run: o=$(mktemp) && python3 -B -m unittest discover -s tools/release -p images_test.py -v > "$o" 2>&1 && grep -E '^test_deskd_contract_compatibility .*\.\.\. ok$' "$o"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`test_deskd_contract_compatibility` is ok. With the default arguments, `validate()` refuses a ten-image record missing deskd, a nine-image record, a deskd reference with a bare tag, the wrong repository or a non-amd64 platform, and accepts a complete ten-image record. Called with the current and legacy sets, it accepts the real bytes of both pinned nine-image records, `containers/k8s/release-images.json` (v1.0.52) and `containers/k8s/components/compatibility-cellctl/candidate-release-images.json` (v1.0.65), and still refuses a duplicate or unknown name. Making the default lenient in a scratch copy fails the test.'
  - id: "3"
    class: ci
    tags: [neighbour, risk-bearing]
    run: o=$(mktemp) && python3 -B -m unittest tools.release.images_test tools.release.ci_step_test -v > "$o" 2>&1 && grep -E '^test_release_has_one_approval_before_all_publication .*\.\.\. ok$' "$o" && tail -n 3 "$o" | grep -E '^OK'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: both release suites pass, `docs/release-images.md`'s validation command unchanged. The one-approval test, which also asserts the live and staged `release.yml` are byte-identical and that no separate publish workflow exists, is ok.
  - id: "4"
    class: host
    tags: [dereference]
    run: python3 -B -c "import sys; sys.path.insert(0, 'tools/release'); import images, images_contract as c; n = set(images.NAMES); old = set('desk-tools assay-harness desk-base intake-desk worker-desk pr-review-desk verify-desk the-desk verify-runner'.split()); assert n == set(c.NAMES) and old.union(['deskd']) <= n, sorted(n); assert set(c.LEGACY_NAMES) == old, sorted(c.LEGACY_NAMES); w = dict(zip(range(10, 21), 'ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen twenty'.split()))[len(n)]; assert 'exactly ' + w + ' ' in open('docs/release-images.md', encoding='utf-8').read(), w; print('names ok')" && grep -F -- 'deskd has no statusgen' docs/release-images.md && grep -F -- 'deskd' docs/release-images.md && grep -F -- 'deskd' docs/docker.md && ! grep -F -- 'all nine images' docs/docker.md && grep -F -- 'LEGACY_NAMES' containers/k8s/README.md && grep -F -- 'release-images.json' deskd/README.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: contains, value: names ok}
    text: exit 0; prints `names ok`. The producer and contract name the same set, which holds deskd and every pre-deskd image however many others it carries; `LEGACY_NAMES` is exactly the nine pre-deskd images; and `docs/release-images.md` states the size of the producer's set as the record count. Each documentation probe reads one file and checks a phrase Task 4 prescribes for it, so a delivery that skips any one file fails the row. At the pre-delivery base the first assertion fails, and so does each file probe on its own except the bare `deskd` probe of `docs/release-images.md`, which already matches there.
  - id: "5"
    class: host
    tags: [neighbour]
    run: 'sh containers/k8s/check.sh --base && sh containers/k8s/check.sh --base --self-test && o=$(mktemp) && { sh containers/k8s/check.sh --compatibility-cellctl --self-test > "$o" 2>&1; true; } && grep -Fx -- ''checked-clean: compatibility mutation fixtures; actual candidate remains a separate gate'' "$o" && ! grep -F -- ''release-images-v1'' "$o" && python3 -B -c "import sys; sys.path[:0] = [''containers/k8s'', ''tools/release'']; import check, images_contract as c; got = set(check.candidate_images()); assert set(c.LEGACY_NAMES).union([''deskd'']) <= got, sorted(got); print(''candidate record accepted:'', len(got), ''image refs'')"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'with the listed tools installed; prints a line beginning `candidate record accepted:` (the number after it is the size of the pinned record and is not itself asserted). Both `validate()` sites in `containers/k8s/check.py` still accept their pinned records through the release contract: `--base` covers `recorded_images()` and the nine-image record, which predates deskd, and the direct `candidate_images()` call covers the pinned candidate record, which must hold deskd and every pre-deskd image (it also re-reads the nine-image record). The image-provenance and compatibility mutation fixtures still fire, and neither contract refusal (both name `release-images-v1`) appears in the compatibility self-test''s output. That self-test''s own exit is not read: at the authoring pin it ends `checked-failed: prepared launch identity missing`, because the template''s adopter-owned preparation values are unresolved, which no release-contract change affects. Controls, each in a scratch copy: with `check.py` passing no legacy set, `recorded_images()` raises; with one more name in the contract''s current set and the earlier sets unchanged, `candidate_images()` raises. A missing tool is could-not-check, never pass.'
  - id: "6"
    class: ci
    tags: [dereference]
    run: 'test -n "$ASSAY_DELIVERY_SHA" && test -n "$ASSAY_DELIVERY_BASE_SHA" && git merge-base --is-ancestor "$ASSAY_DELIVERY_SHA" refs/remotes/origin/main && git diff --quiet "$ASSAY_DELIVERY_BASE_SHA" "$ASSAY_DELIVERY_SHA" -- .github/workflows ci/staged-workflows containers/k8s/release-images.json containers/k8s/components/compatibility-cellctl/candidate-release-images.json images/deskd && o=$(mktemp) && statusgen --root . --consumers --brief cell-api/09 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA" > "$o" 2>&1 && grep -E ''^summary: [1-9][0-9]* corroborated, 0 disproved'' "$o"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: only for the named landed implementation delivery and its first parent. The delivery changed no workflow copy, either pinned record or the deskd image definition. Record exact corroborated, disproved and unchecked counts, with 0 disproved. Unchecked consumers stay held, and the non-path entries (cell-api/05's pin and the two follow-ons outside this repository) are review obligations. Unset inputs exit 1.
  - id: F2
    class: model
    target: 'Do checks 1, 2 and 5 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 1: Removing deskd from `NAMES` in a scratch copy fails the test. Check 2: Making the default lenient in a scratch copy fails the test. Check 5: with `check.py` passing no legacy set, `recorded_images()` raises; with one more name in the contract''s current set and the earlier sets unchanged, `candidate_images()` raises. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 09 — Publish the deskd image through the assay release

## Context

files: `tools/release/images.py`, `tools/release/images_contract.py`, `tools/release/images_test.py`, `docs/release-images.md`, `docs/docker.md`, `containers/k8s/check.py`, `containers/k8s/README.md`, `deskd/README.md`, `changelog/deskd-release-image.md` (planned)

facts:
- pin: public main f05c32091, inspected 2026-11-02. cell-api/08 is implemented: `images/deskd/Dockerfile` and its `Dockerfile.dockerignore` exist, the build context is `deskd/`, the revision comes from `ARG REVISION`, the final stage is `FROM scratch` with `USER 65532:65532` and `ENTRYPOINT ["/deskd"]`. The image has no shell and no statusgen, and deskd has no version flag.
- producer: `tools/release/images.py` holds `NAMES` (nine: desk-tools, assay-harness, desk-base, five desks, verify-runner). `build_images` builds every image for `linux/amd64` (verify-runner also `linux/arm64`), runs `check_version` (statusgen `--version` inside each image) on all of them, runs `containers/scripts/layer-secret-scan.sh` on desk-base and the five desks, and only then, when publishing, pushes and writes `release-images.json` and `verify-runner-image.txt`. A dry run builds and checks and pushes nothing.
- contract: `tools/release/images_contract.py` `validate()` requires `set(seen) == NAMES`; its `runner_platforms` argument already carries one compatibility default (an older amd64-only runner record). The live release step calls `validate(..., runner_platforms=(RUNNER_PLATFORM,))` and passes nothing else.
- consumers: `containers/k8s/check.py` calls `validate()` at two sites, on two different pinned nine-image records. `recorded_images()` (used by `--base`, and again by `--compatibility-cellctl`) validates the v1.0.52 record `containers/k8s/release-images.json`. `candidate_images()` (used by `--compatibility-cellctl`) validates the v1.0.65 record `containers/k8s/components/compatibility-cellctl/candidate-release-images.json`, pinned by `candidate.json`'s `record_sha256`. Adding deskd to the contract's required set breaks both sites unless each says which set it accepts.
- workflows: no App identity writes `.github/workflows/` (`ci/staged-workflows/README.md`), and `images_test.py` asserts the live `release.yml` and `ci/staged-workflows/release.yml` are byte-identical. The live workflow text says "all nine images" in comments and in its dry-run message only; the set itself comes from `images.py`.

layering: No new component. The release producer already owns image publication and its contract already owns validation. This brief adds one entry to each and one explicit compatibility option, and leaves the workflow, the single approval and the publication order unchanged.

single-point-of-failure: the release workflow's single protected `release` Environment approval is the one control between a merged producer change and a published deskd tag. Behind it, on different signals: the pre-push checks and the layer-secret gate (Verify 1) stop a bad image before any registry write, and the contract's strict default (Verify 2) stops the release's own validation step from accepting a record without deskd. Neither replaces the approval; both run inside it.

design-fit:
  owner: the umbrella release producer (`tools/release/images.py`) and its consumer contract (`tools/release/images_contract.py`)
  contract: none — the `release-images-v1` record shape is unchanged; one name is added to its required set
  retires: []
  weight: verbs +0; flags +0; refusals +0; rule-text +0 (one image in the existing set, one named compatibility value beside the existing runner one; no new CLI verb or flag)
  why-add: n/a

All planned paths and named tests are implementation deliverables. The source pin proves
the starting point, not that these deliverables exist or were tested.

## Read first

`docs/release-images.md` (producer order, published reference artifacts, consumer
operation), `tools/release/README.md`, `ci/staged-workflows/README.md`,
`containers/k8s/README.md` "Image provenance", [brief 08](brief-08-build-the-deskd-binary-and-image-from-public-source-through-the-makefile.md)
(Task 1 and its interface section) and [brief 05](brief-05-package-the-deskd-image-and-generic-kubernetes-service-profile.md)
Task 1 (the pin this brief makes possible).

## Ground rules

- Work in an owned branch. No merge, ready flip, image push, registry login, release tag, workflow dispatch or cluster contact.
- Do not edit `.github/workflows/` or `ci/staged-workflows/`. A change the release needs there is NEEDS_CONTEXT, never a reason to weaken a test that holds the two copies equal.
- Consume `images/deskd/` as cell-api/08 delivered it. A needed Dockerfile change goes through 08's contract test, not a second definition here.
- Public source and fixtures are synthetic. Stop at implemented; independent verification remains distinct.

## Task

1. **Producer.** Add `deskd` to `NAMES` in `tools/release/images.py`.
   - Build it for `linux/amd64` from `images/deskd/Dockerfile` with the build context
     `deskd/` (not the repository root), passing the prepared source revision as
     `REVISION`. Build it before any push, in the same approved job, like the others.
   - deskd carries no statusgen, so `check_version` does not apply to it. Give it its own
     pre-push check instead: the image's configured user is numeric and non-root, its
     `org.opencontainers.image.revision` label equals the prepared source revision, and
     the binary runs with `--network none` and prints its usage. A mismatch stops the
     job before any registry write.
   - Run the existing layer-secret gate on deskd before the first push.
   - On publish, write its record with `platform: linux/amd64` and a registry manifest
     digest, like the other amd64 images. A dry run builds and checks deskd and pushes
     nothing.

2. **Contract.** In `tools/release/images_contract.py`, `NAMES` becomes the ten-image set
   including deskd. Add `LEGACY_NAMES`, the nine-image set before this change, and a
   `names` argument to `validate()` that accepts one or more sets.
   - The default is the current set only, so the live release step's existing call (which
     passes `runner_platforms` alone and which no App identity may edit) refuses a record
     without deskd with no workflow change.
   - A consumer of an older record opts in by name: both `validate()` calls in
     `containers/k8s/check.py` (`recorded_images()` and `candidate_images()`) pass the
     current and legacy sets. Any other reader found at
     pickup gets the same explicit choice; none silently inherits leniency.
   - deskd's reference is `ghcr.io/<repository>/deskd:<umbrella-tag>@sha256:<digest>`,
     validated like the other per-repository images.

3. **Tests.** In `tools/release/images_test.py`, deliver `test_deskd_release_record`
   (planned) and `test_deskd_contract_compatibility` (planned), and update the existing
   fake-Docker expectations for the tenth image. Give the two named tests no docstring:
   under `unittest -v` a docstring moves `... ok` onto a second line, which rows 1 and 2
   would not match. Keep every existing test, including the
   byte-identity check of the two workflow copies, passing unchanged.

4. **Documentation.** Each file below carries the phrase Verify row 4 checks in it, and
   none of those phrases is present at the authoring pin.
   - `docs/release-images.md`: producer order, the image list naming `deskd`, records
     "exactly ten" images, the deskd check, and that deskd has no statusgen.
   - `docs/docker.md`: the "all nine images" line names `deskd` and no longer says
     "all nine images".
   - `containers/k8s/README.md` "Image provenance": the contract sentence names
     `LEGACY_NAMES`, the set its pinned records are validated with, explicitly allowed.
   - `deskd/README.md`: the local image stays local-only, and the umbrella release
     publishes deskd, whose reference that release's `release-images.json` records.
   - Add `changelog/deskd-release-image.md` (planned).

## Interface and acceptance contract

The record shape (`release-images-v1`) is unchanged; a release cut after this lands
carries one more image record. This brief publishes nothing: the first deskd reference
exists only after a maintainer cuts a release through the approved workflow.

This brief unblocks, and does not implement:

- cell-api/05's artifact pin, which keeps a published release record that carries deskd
  and accepts only its deskd reference;
- a follow-on outside this repository that re-pins the downstream deployment repository
  onto the assay-published deskd image, from that published record;
- a follow-on outside this repository that then retires the sibling console
  repository's own deskd release workflow, so that one producer remains.

No brief is authored here for either follow-on. The live workflow's stale "nine images"
comment and dry-run text is a maintainer's edit to both workflow copies together.

## Verify

Rows 1–4 are offline: they run on a clean checkout of merged main with
`KUBECONFIG=/dev/null`, fake Docker and no registry, cluster or forge contact. Each named
test must be delivered and run, with a recorded failing control before the restored
pass. Zero selected tests or a skipped test is failure.

Row 5 is a host row. It needs the tools `containers/k8s/README.md` lists (Kustomize,
kubeconform, gitleaks, the cached Go YAML module). Without them it is could-not-check,
never pass.

For row 6, the independent verifier obtains the actual implementation delivery from its
merged PR and records its full immutable SHA in `ASSAY_DELIVERY_SHA` and its actual
first-parent SHA in `ASSAY_DELIVERY_BASE_SHA`. Neither defaults to HEAD, origin/main or
this authoring PR. Missing, unknown, not-yet-landed or wrong-parent inputs fail closed.

The whole-tree `statusgen --root . --lint` is the repository's CI gate and can be
reddened by an unrelated brief, so it is not a row here. No row proves a real
publication: that needs an approved release, and the downstream follow-on dereferences
its record.


## Threat model and detection

| Failure mode | Caught by |
|---|---|
| deskd is pushed before its checks or its layer-secret gate, or with a credential in a layer | row 1; the release's protected approval stays a separate human layer |
| A deskd image built from the wrong context, revision or user is published | row 1 (context, revision label and user check before any push) |
| The release's own validation step accepts a record without deskd because the contract default is lenient | row 2's default-arguments refusals and its scratch-copy mutation |
| The contract change breaks either of the Kubernetes desk package's pinned pre-change records (`recorded_images()` on v1.0.52 or `candidate_images()` on v1.0.65) | row 2 (both records' real bytes) and row 5 (`--base`, the compatibility self-test and a direct `candidate_images()` call) |
| The producer, contract and docs disagree on the image set | row 4 |
| A workflow copy, either pinned record or the deskd Dockerfile is edited by this delivery | rows 3 and 6 |
| A downstream deployment pins a local or out-of-band deskd image instead of the release record | No row here; cell-api/05's pin and the downstream follow-on dereference the published record |

## Evidence

<!-- Independent verifier appends one row per Verify item: exact subject/source revision,
command, exit, named result, failing control and restored pass, environment, date and
runner. Empty at authoring; no implementation or publication result is asserted. -->

### Independent verification — 2026-11-10

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main 612750a12406f19a96a83e6ea7687d794f772f9f. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749, first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.81, KUBECONFIG=/dev/null, scratch outside the verified tree. The Verify table re-derives from base (deskpathguard rederive: 6 rows, 0 author-added).

Binding (check-verifier rc 0 before the rows and again before this write):

Verification-Attestation: medici-finance/assay#5954 run=29d732eafdc1aab64b8cec9aa6cd274a23d82384dc17f67f6db8a4a913be198b source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket in verify-runner v1.0.81 sha256:03a2949dfe48, digest matched the release's verify-runner-image.txt and checksums.txt; bytes as emitted):

Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5954 run=29d732eafdc1aab64b8cec9aa6cd274a23d82384dc17f67f6db8a4a913be198b source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=29d732eafdc1aab64b8cec9aa6cd274a23d82384dc17f67f6db8a4a913be198b source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:71d5deb6398716e6deb55180998e489ae7f3ed28a4ba92afac8333441a0f01fe opened=2026-11-10T05:03:26Z closed=2026-11-10T05:05:24Z before=receipt after=check-verifier

Host witness (verifyrun --rows 4,5,6 after the bracket closed; bytes as emitted):

Verification-Attestation: medici-finance/assay#5954 run=29d732eafdc1aab64b8cec9aa6cd274a23d82384dc17f67f6db8a4a913be198b source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: the release suite ran 57 tests, OK; test_deskd_release_record is ok. Failing control in a scratch archive: deskd removed from the producer's image set gives 15 failures, test_deskd_release_record among them. At the pre-delivery base the suite runs 54 tests and neither deskd test exists, so the row's grep fails.
- Row 2, pass: test_deskd_contract_compatibility is ok. Failing control in a scratch archive: the contract default loosened to accept the legacy set gives 3 subtest failures (the nine-image default case and both pinned-record cases).
- Row 3, pass: both release suites pass and the one-approval test is ok; the live and staged release workflows are byte-identical.
- Row 4, pass: prints names ok; every documentation probe matches. See the definition finding below.
- Row 5, pass: base check, base self-test and the compatibility self-test pass, with no release-images-v1 failure. A direct host call accepts the candidate record (9 role refs). Failing control in a scratch archive: with no legacy set passed by the Kubernetes check, both recorded_images() and candidate_images() raise Invalid (image manifest is incomplete).
- Row 6, could-not-run: a check:ci row that needs git history. On this darwin host the network-off host sandbox (unshare) is unavailable, and the container cannot run it because a linked-worktree home's gitdir is not mounted. This is the open tool defect #4327. No obligation was observed to fail. Supplemental unsandboxed host probe, no acceptance credit: the delivery is an ancestor of origin/main, its first parent equals the recorded base, the protected-path diff is quiet, and the consumers gate reports 11 corroborated, 0 disproved, 6 unchecked (four out-of-scope path entries and the two follow-ons outside this repository, held as review obligations). With the inputs unset the row exits 1.

Definition finding, row 4 (no obligation failed): the Expect says each of the six documentation probes fails on its own at the pre-delivery base. At 3b0f97a4f47b the probe for deskd in the release-images document passes, because that document already names deskd as a module. The row still fails at base, since the first assertion fails and the same document's exactly-ten probe fails, so a delivery that skipped that file would still fail the row. The Expect wording is imprecise; the guard holds.

Scope note for review (not a verify obligation): PR #5845 also carries two release-cache commits (a BuildKit cache-mount prune and a no-cache build flag) that sit outside this brief's Task list.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1715-1718) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6 — equal to the pre-delivery image set exactly; row 4 asserts LEGACY_NAMES equals NAMES minus deskd.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:200 — numeric non-root as Task 1 requires; the Dockerfile's USER 65532:65532 passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:202 — the image definition sets it from ARG REVISION, and the producer passes REVISION set to the source at tools/release/images.py:148.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:148 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:211 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:135.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:214 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:37-39 — operational knobs from the out-of-scope cache commits; they change build caching, not what is checked before a push.

Attempts: 1, container rows 1-3, 2026-11-10T05:03:08Z to 05:05:24Z, 3 rows, all pass. 2, host rows 4-6, 2026-11-10T05:05:33Z to 05:05:39Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run. No attempt was discarded.

**VERIFY: BLOCKED** — 5/6 rows passed; row 6 could-not-run (git-history check:ci row on a darwin linked-worktree home, #4327). No obligation observed to fail; status stays implemented.

### Independent verification — 2026-11-12

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (forge-recorded merge commit; on the first-parent chain of origin/main), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.82, git 2.56.0, KUBECONFIG=/dev/null, TMPDIR and scratch outside the verified tree. The Verify table re-derives from base (deskpathguard rederive: 6 rows, 0 author-added); its bytes are identical at the parents' merge-base 2144fce8d022, at the first parent, at the delivery and at this source.

Why re-run: since the 2026-11-10 pass, commit 8396a408c1349cb34dfb08666029f6339896b46b (MPTCP stopgap, #6213) changed containers/k8s/check.py, containers/k8s/README.md and images/deskd/Dockerfile (adds GODEBUG=multipathtcp=0 in the final stage). All rows were re-run at this source.

Binding (check-verifier rc 0 before the rows and again after them, home clean):

Verification-Attestation: medici-finance/assay#6245 run=b0c875843a4a005e8c1df143eac9aa5b982f2317a5338e20d6b15b7d06ff7fc3 source=d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket in verify-runner v1.0.82 sha256:43db6da8cd15, the digest the v1.0.82 release's verify-runner-image.txt names, whose sha256 matches that release's checksums.txt; bracket-digest verdict=match; bytes as emitted):

Tree-Digest: sha256:9d575d81778df39a1804c49056099ccef0011403da6d98578900f884a2afaaa1
Container-Image: sha256:43db6da8cd159b2c822af62bb859f1a305637c066ea1a750df16dfd5d7b99563
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6245 run=b0c875843a4a005e8c1df143eac9aa5b982f2317a5338e20d6b15b7d06ff7fc3 source=d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b0c875843a4a005e8c1df143eac9aa5b982f2317a5338e20d6b15b7d06ff7fc3 source=d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16 tree=sha256:9d575d81778df39a1804c49056099ccef0011403da6d98578900f884a2afaaa1 witness=sha256:f6a55f098f122d1401b48c50177d709ded55b556197f40f1605f4f67484ffb78 opened=2026-11-12T01:20:06Z closed=2026-11-12T01:22:24Z before=receipt after=check-verifier

Host witness (verifyrun --rows 4,5,6 --dry-run after the bracket closed, ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above; bytes as emitted):

Verification-Attestation: medici-finance/assay#6245 run=b0c875843a4a005e8c1df143eac9aa5b982f2317a5338e20d6b15b7d06ff7fc3 source=d10d7fd1f2756b2b82b6d251dbe970b1ec0efb16 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: the release suite ran 57 tests, OK; test_deskd_release_record is ok. Failing control in a scratch archive of this source: deskd removed from the producer's image set gives FAILED (failures=15), test_deskd_release_record among them. At the pre-delivery base 3b0f97a4f47b the suite runs 54 tests, OK, and neither deskd test exists, so the row's grep fails.
- Row 2, pass: test_deskd_contract_compatibility is ok. Failing control in a scratch archive: the contract default loosened to names=(NAMES, LEGACY_NAMES) gives FAILED (failures=3), all three subtests of that test (default nine-image, and both pinned records).
- Row 3, pass: both release suites ran 67 tests, OK; the one-approval test is ok, so the live and staged release workflows are byte-identical.
- Row 4, pass: prints names ok; every documentation probe matches. At the pre-delivery base the first assertion fails (nine names) and five of the six file probes fail on their own; the deskd probe on the release-images document already matches at base (the 2026-11-10 definition finding still holds; the row still fails at base).
- Row 5, pass: base check exit 0 (checked-clean: 9 schemas), base self-test exit 0 (81 hostile fixtures rejected), and the compatibility self-test prints the checked-clean mutation-fixtures line with no release-images-v1 refusal; that self-test's own exit is 1 with first line checked-failed: prepared launch identity missing, which the Expect anticipates and does not read. It now also rejects the compatibility-mptcp-missing and compatibility-mptcp-enabled fixtures added by 8396a408c1349. The direct call prints candidate record accepted: 9 role refs. Failing control in a scratch archive: with no legacy set passed by the Kubernetes check, recorded_images() raises Invalid (cause: image manifest is incomplete) and candidate_images() raises Invalid (same cause) before its source dereference; unmodified, the same archive accepts the v1.0.52 record (9) and reaches the git dereference.
- Row 6, could-not-run: a check:ci row that needs git history. On this darwin host the network-off host sandbox (unshare --net) is unavailable (#1800), and the container lane cannot carry the linked-worktree home's git directory, so the row cannot run there either (#4327). Both issues read open in this run. No obligation was observed to fail. Supplemental unsandboxed host probe, no acceptance credit: the delivery is an ancestor of origin/main, the protected-path diff between first parent and delivery is quiet, and the consumers gate prints summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing (four out-of-scope path entries and the two follow-ons outside this repository are unchecked, held as review obligations). With the inputs unset the first test exits 1.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py; each literal was re-read at this source at the cited line. Every one can be undone by an edit and a release; the irreversible act (a published tag) stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1715-1718) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6 — equal to the pre-delivery image set exactly; row 4 asserts LEGACY_NAMES equals NAMES minus deskd, and NAMES = LEGACY_NAMES plus deskd at line 8.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:47-48 — the brief's Task 2 reference form; deskd is not the runner, so it takes the per-repository path and the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:200 — numeric non-root as Task 1 requires; the image definition's USER 65532:65532 (images/deskd/Dockerfile:70) passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:202-203 — the image definition sets it from ARG REVISION (images/deskd/Dockerfile:55-57), and the producer passes REVISION set to the source at tools/release/images.py:148.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:148 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:211 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:135.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:214 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:37-39 — operational knobs from the delivery's cache commits (outside the Task list); they change build caching, not what is checked before a push.

Attempts: 1, container rows 1-3, 2026-11-12T01:19:37Z to 01:22:24Z, 3 rows, all pass. 2, host rows 4-6, 2026-11-12T01:22:35Z to 01:22:44Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run. No attempt was discarded.

**VERIFY: BLOCKED** — 5/6 rows passed; row 6 could-not-run (git-history check:ci row on a darwin linked-worktree home, #4327 and #1800). No obligation observed to fail; status stays implemented.

### Independent verification — 2026-11-15

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main aed2e35c4c87940456c723e428d2a9356718346b. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (forge-recorded merge commit, an ancestor of origin/main), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.84, git 2.56.1, KUBECONFIG=/dev/null, TMPDIR and scratch outside the verified tree.

Why re-run: a declared input changed. The Go toolchain bump 1.27.3 to 1.27.4 (#6258) changed images/deskd/Dockerfile (the build-stage base image), tools/release/images_test.py and tools/release/ci_step_test.py (the pinned GO_VERSION line), and docs/docker.md, among other merges since the 2026-11-12 run. Every row was re-run at this source; no earlier witness is reused.

Binding (check-verifier rc 0 before the rows and again before this write, home clean):

Verification-Attestation: medici-finance/assay#6525 run=5af53bf3adcd7727e62a0b51cd76f81e598d064e16712cfd33bc8f64850085e4 source=aed2e35c4c87940456c723e428d2a9356718346b brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket in verify-runner v1.0.84 sha256:a0d6bbd15f1e, module cache from a fresh empty directory; bracket-digest verdict=match; bytes as emitted):

Tree-Digest: sha256:d86815df3a58ef560a2a4a1d73fdb0004c247cd84e54c83cae400a29a3aab33f
Container-Image: sha256:a0d6bbd15f1e1891bca9429673015f8e8ce85fc63cd561fe9cf7303f2ef3f279
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6525 run=5af53bf3adcd7727e62a0b51cd76f81e598d064e16712cfd33bc8f64850085e4 source=aed2e35c4c87940456c723e428d2a9356718346b brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5af53bf3adcd7727e62a0b51cd76f81e598d064e16712cfd33bc8f64850085e4 source=aed2e35c4c87940456c723e428d2a9356718346b tree=sha256:d86815df3a58ef560a2a4a1d73fdb0004c247cd84e54c83cae400a29a3aab33f witness=sha256:6033a7122efa3e72e302f5a208a615b4a53e73ec253a7bce1b99041f792c894a opened=2026-11-15T18:27:21Z closed=2026-11-15T18:28:55Z before=receipt after=check-verifier

Host witness (verifyrun --rows 4,5,6 --dry-run after the bracket closed, ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above; bytes as emitted):

Verification-Attestation: medici-finance/assay#6525 run=5af53bf3adcd7727e62a0b51cd76f81e598d064e16712cfd33bc8f64850085e4 source=aed2e35c4c87940456c723e428d2a9356718346b brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: the release suite ran 57 tests, OK; test_deskd_release_record is ok. Failing control in a scratch archive of this source: deskd removed from the producer's image set gives FAILED (failures=15), test_deskd_release_record among them. At the pre-delivery base 3b0f97a4f47b the suite runs 54 tests, OK, and neither deskd test exists, so the row's grep fails.
- Row 2, pass: test_deskd_contract_compatibility is ok. Failing control in a scratch archive: the contract default loosened to names=(NAMES, LEGACY_NAMES) gives FAILED (failures=3), all three subtests of that test (default nine-image, and both pinned records).
- Row 3, pass: both release suites ran 67 tests, OK; the one-approval test is ok, so the live and staged release workflows are byte-identical.
- Row 4, pass: prints names ok; every documentation probe matches. At the pre-delivery base the first assertion fails (nine names listed) and five of the six file probes fail on their own; the deskd probe on the release-images document already matches at base (the 2026-11-10 definition finding still holds; the row still fails at base).
- Row 5, pass: base check exit 0 (checked-clean: 9 schemas), base self-test exit 0 (81 hostile fixtures rejected), and the compatibility self-test prints the checked-clean mutation-fixtures line with no release-images-v1 refusal; that self-test's own exit is 1 with first line checked-failed: prepared launch identity missing, which the Expect anticipates and does not read. The direct call prints candidate record accepted: 9 role refs. Failing control in a scratch archive: with no legacy set passed by the Kubernetes check, recorded_images() raises Invalid (release image record is not a valid release-images-v1 record) and candidate_images() raises Invalid (candidate record is not actual release-images-v1); unmodified, the same archive accepts the v1.0.52 record (9) and reaches the git dereference.
- Row 6, could-not-run: a check:ci row that needs git history. On this darwin host the network-off host sandbox (unshare --net) is unavailable (#1800), and the container lane cannot carry the linked-worktree home's git directory, so the row cannot run there either (#4327; the history-pack option serves fail-first baselines only). Both issues read open in this run. No obligation was observed to fail. Supplemental unsandboxed host probe, no acceptance credit: the delivery is an ancestor of origin/main, the protected-path diff between first parent and delivery is quiet, and the consumers gate prints summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing (four out-of-scope path entries and the two follow-ons outside this repository are unchecked, held as review obligations). With the inputs unset the first test exits 1.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py; each literal was re-read at this source at the cited line. Every one can be undone by an edit and a release; the irreversible act (a published tag) stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1718) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6 — equal to the pre-delivery image set exactly (the base assertion lists the same nine); NAMES = LEGACY_NAMES plus deskd at line 8.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:47-48 — the brief's Task 2 reference form; deskd is not the runner, so it takes the per-repository path and the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:200 — numeric non-root as Task 1 requires; the image definition's USER 65532:65532 (images/deskd/Dockerfile:70) passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:202-203 — the image definition sets it from ARG REVISION (images/deskd/Dockerfile:55-57), and the producer passes REVISION set to the source at tools/release/images.py:148.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:148 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:211 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:135.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:214 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:37-39 — operational knobs from the delivery's cache commits (outside the Task list); they change build caching, not what is checked before a push.

Attempts: 1, container rows 1-3, 2026-11-15T18:27:09Z to 18:28:55Z, 3 rows, all pass. 2, host rows 4-6, 2026-11-15T18:29:15Z to 18:29:19Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run. No attempt was discarded.

**VERIFY: BLOCKED** — 5/6 rows passed; row 6 could-not-run (git-history check:ci row on a darwin linked-worktree home, #4327 and #1800). No obligation observed to fail; status stays implemented.
### Independent verification — 2026-11-16

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main b7c7b20e214d4cf5fa423ab0a590741ddccffe35. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (forge-recorded merge commit, an ancestor of origin/main), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.85, git 2.56.1, KUBECONFIG=/dev/null, TMPDIR and scratch outside the verified tree.

Why re-run: declared inputs changed since the 2026-11-15 run at aed2e35c4c87. Between that source and this one, docs/docker.md (a Task 4 file and a row 4 probe target) and containers/k8s/components/compatibility-cellctl/workloads.yaml (read by row 5's compatibility self-test) changed. Every row was re-run at this source; no earlier witness is reused.

Binding (check-verifier rc 0 before the rows and again after them, home clean):

Verification-Attestation: medici-finance/assay#6625 run=a3b199281711d3d238f77b4ec922736a09c3d0c6f9ae69299415b88d9a6b480e source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket in verify-runner v1.0.85 sha256:271d9b171d01, the digest the v1.0.85 release's verify-runner-image.txt names, whose sha256 matches that release's checksums.txt; module cache from a fresh empty directory; home and receipt mounted read-only, --network none, --read-only; bracket-digest verdict=match; bytes as emitted):

Tree-Digest: sha256:c269d82a105cedc28fcc6ef082a387f24a4ecb883af793c9029f6c530822d4b8
Container-Image: sha256:271d9b171d01592693dc055717f2aa22661bae2ed2e6d59d6e50ecfc0fa5943a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6625 run=a3b199281711d3d238f77b4ec922736a09c3d0c6f9ae69299415b88d9a6b480e source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a3b199281711d3d238f77b4ec922736a09c3d0c6f9ae69299415b88d9a6b480e source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 tree=sha256:c269d82a105cedc28fcc6ef082a387f24a4ecb883af793c9029f6c530822d4b8 witness=sha256:9f184066ea86ac0dbe963014fa2a2d329c971115dbc2e3b54262a9a4df6c9285 opened=2026-11-16T16:45:33Z closed=2026-11-16T16:48:20Z before=receipt after=check-verifier

Host witness (verifyrun --rows 4,5,6 --dry-run after the bracket closed, ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above; bytes as emitted):

Verification-Attestation: medici-finance/assay#6625 run=a3b199281711d3d238f77b4ec922736a09c3d0c6f9ae69299415b88d9a6b480e source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: test_deskd_release_record is ok in the container witness. Supplemental host run of the same suite in a scratch archive of this source: 57 tests, OK. Failing control in that archive: deskd removed from the producer's image set gives FAILED (failures=15), test_deskd_release_record ... FAIL among them; restored, the suite runs 57 tests, OK.
- Row 2, pass: test_deskd_contract_compatibility is ok in the container witness. Failing control in the scratch archive: the contract default loosened to names=(NAMES, LEGACY_NAMES) gives FAILED (failures=3), all three subtests of that test (default nine-image, and the two pinned records); restored, OK.
- Row 3, pass: both release suites pass and the one-approval test is ok in the container witness. The live and staged release workflows are byte-identical (cmp, this source).
- Row 4, pass: prints names ok; every documentation probe matches, including the docs/docker.md probes after that file's change since the last run.
- Row 5, pass: base check prints checked-clean: 9 schemas; five distinct interactive role workloads/PVCs; base self-test prints checked-clean: 81 hostile fixtures rejected; the compatibility self-test prints the checked-clean mutation-fixtures line and no release-images-v1 refusal. That self-test's own exit is 1 with first line checked-failed: prepared launch identity missing, which the Expect anticipates and does not read. The direct call prints candidate record accepted: 9 role refs. Failing control in a scratch archive of this source: with no legacy set passed at either validate() site in the Kubernetes check, recorded_images() raises Invalid (release image record is not a valid release-images-v1 record) and candidate_images() raises Invalid (candidate record is not actual release-images-v1); unmodified, the same archive accepts the v1.0.52 record (9) and candidate_images() reaches its git source dereference (Unavailable, exit 128, the archive has no git history).
- Row 6, could-not-run: a check:ci row that needs git history. On this darwin host the network-off host sandbox (unshare --net) is unavailable (#1800), and the container lane cannot carry the linked-worktree home's git directory, so the row cannot run there either (#4327). Both issues read open in this run. A hand-added git-directory mount in the container was not used: that workaround has no recorded decision on #4327. No obligation was observed to fail. Supplemental unsandboxed host probe, no acceptance credit: with ASSAY_DELIVERY_SHA=ba6797bab298c08a17c84c717bae3bf3fe491749 and ASSAY_DELIVERY_BASE_SHA=3b0f97a4f47bbd403680d8d8756b6415680c41da the full command exits 0; the delivery is an ancestor of origin/main, the protected-path diff between first parent and delivery is quiet, and the consumers gate prints summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing (four out-of-scope path entries and the two follow-ons outside this repository are unchecked, held as review obligations). With the inputs unset the first test exits 1.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py; each literal was re-read at this source at the cited line. Every one can be undone by an edit and a release; the irreversible act (a published tag) stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1715-1718) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6 — equal to the pre-delivery image set exactly; NAMES = LEGACY_NAMES plus deskd at line 8; row 4 asserts LEGACY_NAMES equals NAMES minus deskd.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, LEGACY_NAMES) @ containers/k8s/check.py:120 and :381 — the only two validate() readers of pinned pre-deskd records; the no-legacy control makes both raise.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:46-48 — the brief's Task 2 reference form; deskd is not the runner, so it takes the per-repository path and the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:200 — numeric non-root as Task 1 requires; the image definition's USER 65532:65532 (images/deskd/Dockerfile:70) passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:202-203 — the image definition sets it from ARG REVISION (images/deskd/Dockerfile:55-57), and the producer passes REVISION set to the source at tools/release/images.py:148.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:148 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:211 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:135.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:214 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:37-39 — operational knobs from the delivery's cache commits (outside the Task list); they change build caching, not what is checked before a push.

Attempts: 1, container rows 1-3, 2026-11-16T16:45:15Z to 16:48:20Z, 3 rows, all pass. 2, host rows 4-6, 2026-11-16T16:48:42Z to 16:48:51Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run. No attempt was discarded.

**VERIFY: BLOCKED** — 5/6 rows passed; row 6 could-not-run (git-history check:ci row on a darwin linked-worktree home, #4327 and #1800). No obligation observed to fail; status stays implemented.

### Independent verification — 2026-11-18

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main 283b024f33318f1d811b8e0f42df6f7f63608fa8. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (forge-recorded merge commit, an ancestor of origin/main on its first-parent chain), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.87, git 2.56.1, KUBECONFIG=/dev/null, TMPDIR and scratch outside the verified tree.

Why re-run: declared inputs changed since the 2026-11-16 run at b7c7b20e214d. Between that source and this one, a later suite-manifest change edited tools/release/images.py and tools/release/images_test.py (rows 1-3), containers/k8s/check.py (row 5; its base self-test now also reports that it wrote no Python bytecode, which moves row 5's output hash), containers/k8s/README.md (a row 4 probe target), and both copies of the release workflow (row 3). Every row was re-run at this source; no earlier witness is reused.

Binding (check-verifier rc 0 before the rows and again after them, home clean):

Verification-Attestation: medici-finance/assay#6902 run=09fffbb9ed73aff2d6c886ee2353c29553621791a5a8482683c2ffb4f1404faa source=283b024f33318f1d811b8e0f42df6f7f63608fa8 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket in verify-runner v1.0.87 sha256:c67baa7a3c8b, the digest the v1.0.87 release's verify-runner-image.txt names, whose sha256 matches that release's checksums.txt; module cache from a fresh empty directory; home and receipt mounted read-only, --network none, --read-only, GOPROXY=off; bracket-digest verdict=match; bytes as emitted):

Tree-Digest: sha256:1efe6c181cc7f3cd68aeef2ed8ec2ef27c832d9b0ca1ecad663a759e8ba6f410
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6902 run=09fffbb9ed73aff2d6c886ee2353c29553621791a5a8482683c2ffb4f1404faa source=283b024f33318f1d811b8e0f42df6f7f63608fa8 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=09fffbb9ed73aff2d6c886ee2353c29553621791a5a8482683c2ffb4f1404faa source=283b024f33318f1d811b8e0f42df6f7f63608fa8 tree=sha256:1efe6c181cc7f3cd68aeef2ed8ec2ef27c832d9b0ca1ecad663a759e8ba6f410 witness=sha256:73a9b1172ee50a8c9263674baa3624c82f318c8889402f20342412c08d8af954 opened=2026-11-18T15:09:29Z closed=2026-11-18T15:12:05Z before=receipt after=check-verifier

Host witness (verifyrun --rows 4,5,6 --dry-run after the bracket closed, ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above; bytes as emitted):

Verification-Attestation: medici-finance/assay#6902 run=09fffbb9ed73aff2d6c886ee2353c29553621791a5a8482683c2ffb4f1404faa source=283b024f33318f1d811b8e0f42df6f7f63608fa8 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: test_deskd_release_record is ok in the container witness. Supplemental host run of the same suite in a scratch archive of this source: 61 tests, OK. At the delivery's first parent the suite has no test_deskd lines at all (54 tests), so rows 1 and 2 fail there. Failing control in the archive of this source: deskd removed from the producer's image set gives FAILED (failures=17), test_deskd_release_record ... FAIL among them; the unmodified archive runs 61 tests, OK.
- Row 2, pass: test_deskd_contract_compatibility is ok in the container witness. Failing control in a scratch archive: the contract default loosened to names=(NAMES, LEGACY_NAMES) gives FAILED (failures=3), all three subtests of that test (default nine-image, and the two pinned records); unmodified, OK.
- Row 3, pass: both release suites pass and the one-approval test is ok in the container witness. The live and staged release workflows are byte-identical (cmp, this source), including the lines the later suite-manifest change added to both.
- Row 4, pass: prints names ok; every documentation probe matches, including the containers/k8s/README.md probe after that file's change since the last run. At the delivery's first parent the image set has nine names and the exactly-ten, docs/docker.md, LEGACY_NAMES and deskd/README.md probes all fail, and docs/docker.md still says all nine images.
- Row 5, pass: base check prints checked-clean: 9 schemas; five distinct interactive role workloads/PVCs; base self-test prints checked-clean: 81 hostile fixtures rejected and checked-clean: self-test created or changed no Python bytecode; the compatibility self-test prints the checked-clean mutation-fixtures line and no release-images-v1 refusal. That self-test's own exit is 1 with first line checked-failed: prepared launch identity missing, which the Expect anticipates and does not read. The direct call prints candidate record accepted: 9 role refs. Failing control in a scratch archive of this source: with no legacy set passed at either validate() site in the Kubernetes check, recorded_images() raises Invalid (release image record is not a valid release-images-v1 record) and candidate_images() raises Invalid (candidate record is not actual release-images-v1); unmodified, the same archive accepts the recorded record (9) and candidate_images() reaches its git source dereference (Unavailable, exit 128, the archive has no git history).
- Row 6, could-not-run: a check:ci row that needs git history. On this darwin host the network-off host sandbox (unshare --net) is unavailable (#1800), and the container lane cannot carry the linked-worktree home's git directory, so the row cannot run there either (#4327). Both issues read open in this run. A hand-added git-directory mount in the container was not used: that workaround has no recorded decision on #4327. No obligation was observed to fail. Supplemental unsandboxed host probe, no acceptance credit: with ASSAY_DELIVERY_SHA=ba6797bab298c08a17c84c717bae3bf3fe491749 and ASSAY_DELIVERY_BASE_SHA=3b0f97a4f47bbd403680d8d8756b6415680c41da the full command exits 0; the delivery is an ancestor of origin/main, the protected-path diff between first parent and delivery is quiet, and the consumers gate prints summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing. With the inputs unset the first test exits 1. The home stayed clean.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py; each literal was re-read at this source at the cited line, where the later suite-manifest change moved several. Every one can be undone by an edit and a release; the irreversible act (a published tag) stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1722-1725) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6-7 — equal to the pre-delivery image set exactly; NAMES = LEGACY_NAMES plus deskd at line 8; row 4 asserts LEGACY_NAMES equals NAMES minus deskd.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, LEGACY_NAMES) @ containers/k8s/check.py:131 and :392 — the only two validate() readers of pinned pre-deskd records; the no-legacy control makes both raise.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:46-48 — the brief's Task 2 reference form; deskd is not the runner, so it takes the per-repository path and the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:217 — numeric non-root as Task 1 requires; the image definition's USER 65532:65532 (images/deskd/Dockerfile:70) passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:219-221 — the image definition sets it from ARG REVISION (images/deskd/Dockerfile:55-57), and the producer passes REVISION set to the source at tools/release/images.py:165-166.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:165 and :191 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:228 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:135.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:231 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:37-39 — operational knobs from the delivery's cache commits (outside the Task list); they change build caching, not what is checked before a push.

Attempts: 1, credited, container rows 1-3, 2026-11-18T15:09:29Z to 15:12:05Z, 3 rows, all pass. 2, credited, host rows 4-6, 2026-11-18T15:12:14Z to 15:12:22Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run. No attempt was uncredited or discarded.

**VERIFY: BLOCKED** — 5/6 rows passed; row 6 could-not-run (git-history check:ci row on a darwin linked-worktree home, #4327 and #1800). No obligation observed to fail; status stays implemented.

### Independent verification — 2026-11-18 (second pass, source c5df2f7f09bb)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main c5df2f7f09bb355c9fcd4aad94994a781112c191. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (forge-recorded merge commit, on origin/main's first-parent chain), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.87, git 2.56.1, Kustomize v5.8.3, kubeconform v0.8.0, gitleaks 8.30.1, go 1.27.4, KUBECONFIG=/dev/null, verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1), TMPDIR and scratch outside the verified tree.

Why re-run: declared inputs changed since the earlier 2026-11-18 run at 283b024f3331. Between that source and this one, containers/k8s/check.py (row 5) and docs/release-images.md (a row 4 probe target) changed. tools/release/images.py, images_contract.py, images_test.py, images/deskd and both release workflow copies are byte-unchanged between the two sources. Every row was re-run at this source; no earlier witness is reused.

Binding (check-verifier rc 0 before the rows, at bracket open, at bracket close, and again after the host rows; home clean throughout):

Verification-Attestation: medici-finance/assay#7072 run=e9a8616db083b2c5bd533478f104a24ea0186a6d1d1b01ef87b9aeb506909d66 source=c5df2f7f09bb355c9fcd4aad94994a781112c191 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket in verify-runner v1.0.87 sha256:c67baa7a3c8b, the digest the v1.0.87 release's verify-runner-image.txt names, whose sha256 matches that release's checksums.txt; module cache from a fresh empty directory, mounted read-only; home and receipt mounted read-only, --network none, --read-only, GOPROXY=off; bracket-digest verdict=match; bytes as emitted):

Tree-Digest: sha256:7c7e183bae944b0f117d30fa67dcb4c314e684db1bf5f58d432e001ea5a208ec
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7072 run=e9a8616db083b2c5bd533478f104a24ea0186a6d1d1b01ef87b9aeb506909d66 source=c5df2f7f09bb355c9fcd4aad94994a781112c191 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=e9a8616db083b2c5bd533478f104a24ea0186a6d1d1b01ef87b9aeb506909d66 source=c5df2f7f09bb355c9fcd4aad94994a781112c191 tree=sha256:7c7e183bae944b0f117d30fa67dcb4c314e684db1bf5f58d432e001ea5a208ec witness=sha256:27aff3ce16405067f2d09bdcbe18d326265288f6955146ed6347425a578604f6 opened=2026-11-18T22:01:56Z closed=2026-11-18T22:05:33Z before=receipt after=check-verifier

Host witness (verifyrun --rows 4,5,6 --dry-run after the bracket closed, ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above; bytes as emitted):

Verification-Attestation: medici-finance/assay#7072 run=e9a8616db083b2c5bd533478f104a24ea0186a6d1d1b01ef87b9aeb506909d66 source=c5df2f7f09bb355c9fcd4aad94994a781112c191 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: test_deskd_release_record is ok in the container witness. Supplemental host run of the same suite in a scratch archive of this source: 61 tests, OK. At the delivery's first parent images_test.py has no test_deskd test (git grep exit 1), so rows 1 and 2 fail there. Failing control in a scratch archive of this source: deskd removed from the producer's NAMES gives FAILED (failures=17), test_deskd_release_record and test_deskd_contract_compatibility FAIL among them.
- Row 2, pass: test_deskd_contract_compatibility is ok in the container witness. Failing control in a scratch archive: the contract default loosened to names=(NAMES, LEGACY_NAMES) gives FAILED (failures=3), the three subtests of that test (default nine-image, and the two pinned records); test_deskd_release_record stays ok.
- Row 3, pass: both release suites pass and the one-approval test is ok in the container witness. The live and staged release workflows are byte-identical at this source (cmp exit 0).
- Row 4, pass: prints names ok; every documentation probe matches. At the delivery's first parent the producer has nine names (the first assertion raises AssertionError listing them), and the exactly-ten, docs/docker.md deskd, LEGACY_NAMES and deskd/README.md probes each exit 1; docs/docker.md still says all nine images there.
- Row 5, pass: base check prints checked-clean: 9 schemas; five distinct interactive role workloads/PVCs; base self-test ends checked-clean: 81 hostile fixtures rejected and checked-clean: self-test created or changed no Python bytecode; the compatibility self-test prints the checked-clean mutation-fixtures line and no release-images-v1 refusal (count 0). That self-test's own exit is 1 with first line checked-failed: prepared launch identity missing or invalid for intake-desk, which the Expect anticipates and does not read. The direct call prints candidate record accepted: 9 role refs. Failing control in a scratch archive of this source: with no legacy set passed at either validate() site in the Kubernetes check, recorded_images() raises Invalid (release image record is not a valid release-images-v1 record) and candidate_images() raises Invalid (candidate record is not actual release-images-v1); unmodified, the same archive accepts the recorded record (9) and candidate_images() gets past validation to its git source dereference (Unavailable, exit 128, the archive has no git history).
- Row 6, could-not-run: a check:ci row that needs git history. On this darwin host the network-off host sandbox (unshare --net) is unavailable (#1800), and the container lane cannot carry the linked-worktree home's git directory for head rows, so the row cannot run there either (#4327). The history pack the open step can export serves only fail-first baseline checkouts; head rows still run on the mounted home. Both issues read open in this run. No obligation was observed to fail. Supplemental unsandboxed host probe, no acceptance credit: with ASSAY_DELIVERY_SHA=ba6797bab298c08a17c84c717bae3bf3fe491749 and ASSAY_DELIVERY_BASE_SHA=3b0f97a4f47bbd403680d8d8756b6415680c41da the full command exits 0; the delivery is an ancestor of origin/main, the protected-path diff between first parent and delivery is quiet, and the consumers gate prints summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing. With the inputs unset the first test exits 1. The home stayed clean.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py; each literal was re-read at this source at the cited line. Every one can be undone by an edit and a release; the irreversible act (a published tag) stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1722-1725) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6-7 — equal to the pre-delivery image set exactly (the first parent's producer lists the same nine); NAMES = LEGACY_NAMES plus deskd at line 8; row 4 asserts LEGACY_NAMES equals NAMES minus deskd.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, LEGACY_NAMES) @ containers/k8s/check.py:131 and :392 — the only two validate() readers of pinned pre-deskd records; the no-legacy control makes both raise.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:46-48 — the brief's Task 2 reference form; deskd is not the runner, so it takes the per-repository path and the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:217 — numeric non-root as Task 1 requires; the image definition's USER 65532:65532 (images/deskd/Dockerfile:70) passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:219-221 — the image definition sets it from ARG REVISION (images/deskd/Dockerfile:55-57), and the producer passes REVISION set to the source at tools/release/images.py:165-166 with the deskd/ build context.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:165 and :191 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:228 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:135.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:231 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:37-39 — operational knobs from the delivery's cache commits (outside the Task list); they change build caching, not what is checked before a push.

Attempts: 1, uncredited (credit-unchecked), container rows 1-3, 2026-11-18T22:01:56Z to 22:05:33Z, 3 rows, all pass; bracket-digest --credit printed credit=could-not-check because the witness file was still outside a git work tree before landing. 2, credited, host rows 4-6, 2026-11-18T22:06:11Z to 22:06:19Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run. No attempt was discarded.

**VERIFY: BLOCKED** — 5/6 rows passed; row 6 could-not-run (git-history check:ci row on a darwin linked-worktree home, #4327 and #1800). No obligation observed to fail; status stays implemented.

### Independent verification — 2026-11-19 (source 44a02f3dc7ab)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main 44a02f3dc7ab850eec2143981f060769ca9b492c. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (an ancestor of origin/main on its first-parent chain), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da, second parent f940c00f0d9ab99643b32821fc6f797d2de727f3. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.88, git 2.56.1, Kustomize, kubeconform, gitleaks and go on PATH, KUBECONFIG=/dev/null, verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0), TMPDIR and scratch outside the verified tree.

Why re-run: declared inputs changed since the 2026-11-18 run at c5df2f7f09bb. Between that source and this one, tools/release/images_test.py (rows 1-3) and both copies of the release workflow (row 3) changed, along with tools/release/release.yml.proposed and other CI workflow files. Every row was re-run at this source; no earlier witness is reused.

Binding (check-verifier rc 0 before the rows, at bracket open and at bracket close; home clean throughout):

Verification-Attestation: medici-finance/assay#7147 run=4bee14e15fae10a1eb9fb6ef19a50274ffdaf67e9b0f8c1827f1d2cb8d5406b3 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Host witness (verifyrun --rows 4,5,6 --dry-run, run first, ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above; bytes as emitted):

Verification-Attestation: medici-finance/assay#7147 run=4bee14e15fae10a1eb9fb6ef19a50274ffdaf67e9b0f8c1827f1d2cb8d5406b3 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket, run last, in verify-runner v1.0.88 sha256:dd758003b77f, the digest the v1.0.88 release's verify-runner-image.txt names, whose sha256 matches that release's checksums.txt; module cache from a fresh empty directory, mounted read-only; home and receipt mounted read-only, --network none, --read-only, GOPROXY=off; bracket-digest verdict=match; bytes as emitted):

Tree-Digest: sha256:eaacf725b2f3d1ebdc71c4d0e9450a8495567b4b004086ad057e724d82cb6c52
Container-Image: sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7147 run=4bee14e15fae10a1eb9fb6ef19a50274ffdaf67e9b0f8c1827f1d2cb8d5406b3 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4bee14e15fae10a1eb9fb6ef19a50274ffdaf67e9b0f8c1827f1d2cb8d5406b3 source=44a02f3dc7ab850eec2143981f060769ca9b492c tree=sha256:eaacf725b2f3d1ebdc71c4d0e9450a8495567b4b004086ad057e724d82cb6c52 witness=sha256:a9ac7fcb7972e82b69f44b3ac9d57fc3d1cbb3715af96d44254338136ec0b69c opened=2026-11-19T04:53:49Z closed=2026-11-19T04:55:41Z before=receipt after=check-verifier

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: test_deskd_release_record is ok in the container witness. Supplemental host run of the same suite in a scratch archive of this source: 61 tests, OK. At the delivery's first parent the suite runs 54 tests, OK, with no test_deskd test defined, so rows 1 and 2 fail there. Failing control in a scratch archive of this source: deskd removed from the producer's NAMES gives FAILED (failures=17), test_deskd_release_record and test_deskd_contract_compatibility FAIL among them.
- Row 2, pass: test_deskd_contract_compatibility is ok in the container witness. Failing control in a scratch archive: the contract default loosened to names=(NAMES, LEGACY_NAMES) gives FAILED (failures=3), the three subtests of that test (default nine-image, and the two pinned records); test_deskd_release_record stays ok.
- Row 3, pass: both release suites pass and the one-approval test is ok in the container witness. The live and staged release workflows are byte-identical at this source (cmp exit 0), including the lines changed since the last run.
- Row 4, pass: prints names ok; every documentation probe matches. At the delivery's first parent the producer has nine names (the first assertion raises AssertionError listing them), and the exactly-ten, docs/docker.md deskd, LEGACY_NAMES and deskd/README.md probes each exit 1; docs/docker.md still says all nine images there. Check-definition note, no obligation failed: the probe grep -F deskd on docs/release-images.md already matches at the first parent (exit 0), so that one probe does not discriminate on its own, contrary to the Expect's claim that each of the six probes fails at base; that file stays covered by the exactly-ten probe, which does fail at base.
- Row 5, pass: base check, base self-test and the compatibility self-test's checked-clean mutation-fixtures line all pass, with no release-images-v1 refusal in the compatibility self-test output; the direct call prints candidate record accepted: 9 role refs. Failing control in a scratch archive of this source: with no legacy set passed at either validate() site in the Kubernetes check, recorded_images() raises Invalid (release image record is not a valid release-images-v1 record) and candidate_images() raises Invalid (candidate record is not actual release-images-v1); unmodified, the same archive accepts the recorded record (9) and candidate_images() gets past validation to its git source dereference (Unavailable, exit 128, the archive has no git history).
- Row 6, could-not-run: a check:ci row that needs git history. On this darwin host the network-off host sandbox (unshare --net) is unavailable (#1800), and the container lane cannot carry the linked-worktree home's git directory for head rows (#4327); the v1.0.88 history pack serves only fail-first baseline checkouts. Both issues read open in this run. No obligation was observed to fail. Supplemental unsandboxed host probe, no acceptance credit: with ASSAY_DELIVERY_SHA=ba6797bab298c08a17c84c717bae3bf3fe491749 and ASSAY_DELIVERY_BASE_SHA=3b0f97a4f47bbd403680d8d8756b6415680c41da the full command exits 0; the delivery is an ancestor of origin/main, the protected-path diff between first parent and delivery is quiet, and the consumers gate prints summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing. With the inputs unset the first test exits 1. The home stayed clean.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py; each literal was re-read at this source at the cited line. Every one can be undone by an edit and a release; the irreversible act (a published tag) stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1724-1727) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6-7 — equal to the first parent's producer set exactly (the base AssertionError lists the same nine); NAMES = LEGACY_NAMES plus deskd at line 8; row 4 asserts LEGACY_NAMES equals NAMES minus deskd.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, LEGACY_NAMES) @ containers/k8s/check.py:131 and :392 — the only two validate() readers of pinned pre-deskd records; the no-legacy control makes both raise.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:46-48 — the brief's Task 2 reference form; deskd is not the runner, so it takes the per-repository path and the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:217 — numeric non-root as Task 1 requires; the image definition's USER 65532:65532 (images/deskd/Dockerfile:70) passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:219-221 — the image definition sets it from ARG REVISION (images/deskd/Dockerfile:55-57), and the producer passes REVISION set to the source at tools/release/images.py:165-166 with the deskd/ build context.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:165 and :191 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:228 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:135.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:231 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:37-39 — operational knobs from the delivery's cache commits (outside the Task list); they change build caching, not what is checked before a push.

Attempts: 1, host rows 4-6, 2026-11-19T04:53:18Z to 04:53:24Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run. 2, container rows 1-3, closed bracket, 2026-11-19T04:53:49Z to 04:55:41Z, 3 rows, all pass. No attempt was discarded.

**VERIFY: BLOCKED** — 5/6 rows passed; row 6 could-not-run (git-history check:ci row on a darwin linked-worktree home, #4327 and #1800). No obligation observed to fail; status stays implemented.

### Independent verification — 2026-11-24 (source 034614a8c462)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main 034614a8c462b094fa7ec9396c4d70f6e6595a80. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (an ancestor of origin/main on its first-parent chain), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da, second parent f940c00f0d9ab99643b32821fc6f797d2de727f3. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.92, git 2.56.1, Kustomize, kubeconform, gitleaks and go on PATH, KUBECONFIG=/dev/null, verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0), TMPDIR and scratch outside the verified tree.

Why re-run: declared inputs changed since the 2026-11-19 run at 44a02f3dc7ab. Between that source and this one, containers/k8s/check.py (row 5; its subprocess environment is now an explicit offline allow-list, and both validate() sites are unchanged) and containers/k8s/README.md (row 4) changed. Every row was re-run at this source; no earlier witness is reused.

Binding (check-verifier rc 0 before the rows, at bracket open, at bracket close and after this Evidence edit; home clean until this edit):

Verification-Attestation: medici-finance/assay#7558 run=000999f4b1d8510c58d932072e43ca714405b7ec0c479349db1c24935920cd93 source=034614a8c462b094fa7ec9396c4d70f6e6595a80 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Host witness (verifyrun --rows 4,5,6 --dry-run, run first, ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above; bytes as emitted):

Verification-Attestation: medici-finance/assay#7558 run=000999f4b1d8510c58d932072e43ca714405b7ec0c479349db1c24935920cd93 source=034614a8c462b094fa7ec9396c4d70f6e6595a80 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket, run last, in verify-runner v1.0.92 sha256:d3d958719dea, the digest the house image lock copies from the v1.0.92 release's verify-runner-image.txt; module cache from a fresh empty directory, mounted read-only; home and receipt mounted read-only, --network none, --read-only, --tmpfs /tmp:exec, GOPROXY=off; bracket-digest verdict=match; bytes as emitted):

Tree-Digest: sha256:0d2fc44c1c8d265eb7dca088c90ea5f3c8585cc0ebd893ea66e55cd0a81eb622
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7558 run=000999f4b1d8510c58d932072e43ca714405b7ec0c479349db1c24935920cd93 source=034614a8c462b094fa7ec9396c4d70f6e6595a80 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=000999f4b1d8510c58d932072e43ca714405b7ec0c479349db1c24935920cd93 source=034614a8c462b094fa7ec9396c4d70f6e6595a80 tree=sha256:0d2fc44c1c8d265eb7dca088c90ea5f3c8585cc0ebd893ea66e55cd0a81eb622 witness=sha256:e2ec0a186e4d38a9d70e0dba8deb7b69ab36cfa4657b47faa9f826d6686549a4 opened=2026-11-24T16:32:54Z closed=2026-11-24T16:35:08Z before=receipt after=check-verifier

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: test_deskd_release_record is ok in the container witness. Supplemental host run of the same suite in a scratch archive of this source: 61 tests, OK. At the delivery's first parent images_test.py defines no test_deskd test, so rows 1 and 2 fail there. Failing control in a scratch archive of this source: deskd removed from the producer's NAMES gives FAILED (failures=17), test_deskd_release_record and test_deskd_contract_compatibility FAIL among them.
- Row 2, pass: test_deskd_contract_compatibility is ok in the container witness. Failing control in a scratch archive: the contract default loosened to names=(NAMES, LEGACY_NAMES) gives FAILED (failures=3), the three subtests of that test (default nine-image, and the two pinned records); test_deskd_release_record stays ok.
- Row 3, pass: both release suites pass and the one-approval test is ok in the container witness. The live and staged release workflows are byte-identical at this source (cmp exit 0).
- Row 4, pass: prints names ok; every documentation probe matches. At the delivery's first parent the exactly-ten probe on docs/release-images.md finds no match and docs/docker.md still says all nine images. Check-definition note carried from earlier runs, no obligation failed: the grep -F deskd probe on docs/release-images.md already matches at the first parent, so that one probe does not discriminate on its own; that file stays covered by the exactly-ten probe.
- Row 5, pass: base check, base self-test and the compatibility self-test's checked-clean mutation-fixtures line all pass, with no release-images-v1 refusal in the compatibility self-test output; the direct call prints candidate record accepted: 9 role refs. Failing control in a scratch archive of this source: with no legacy set passed at either validate() site in the Kubernetes check (lines 147 and 408), recorded_images() raises Invalid (release image record is not a valid release-images-v1 record) and candidate_images() raises Invalid (candidate record is not actual release-images-v1); unmodified, the same archive accepts the recorded record (9) and candidate_images() gets past validation to its git source dereference (Unavailable, exit 128, the archive has no git history).
- Row 6, could-not-run: a check:ci row that needs git history. On this darwin host the network-off host sandbox (unshare --net) is unavailable (medici-finance/assay#1800), and the container lane cannot carry the linked-worktree home's git directory for head rows (medici-finance/assay#4327); in v1.0.92 the history pack still serves only fail-first baseline checkouts and head rows run on the admitted home mount. Both issues read open in this run. No obligation was observed to fail. Supplemental unsandboxed host probe, no acceptance credit: with ASSAY_DELIVERY_SHA=ba6797bab298c08a17c84c717bae3bf3fe491749 and ASSAY_DELIVERY_BASE_SHA=3b0f97a4f47bbd403680d8d8756b6415680c41da the full command exits 0; the delivery is an ancestor of origin/main, the protected-path diff between first parent and delivery is quiet, and the consumers gate prints summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing. With the inputs unset the first test exits 1.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py; each literal was re-read at this source at the cited line. Every one can be undone by an edit and a release; the irreversible act (a published tag) stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1724-1727) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6-7 — equal to the first parent's producer NAMES exactly (tools/release/images.py:11-12 at 3b0f97a4f47b); NAMES = LEGACY_NAMES plus deskd at line 8; row 4 asserts LEGACY_NAMES equals NAMES minus deskd.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, LEGACY_NAMES) @ containers/k8s/check.py:147 and :408 — the only two validate() readers of pinned pre-deskd records; the no-legacy control makes both raise.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:46-49 — the brief's Task 2 reference form; deskd is not the runner, so it takes the per-repository path and the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:217 — numeric non-root as Task 1 requires; the image definition's USER 65532:65532 (images/deskd/Dockerfile:70) passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:219-221 — the image definition sets it from ARG REVISION (images/deskd/Dockerfile:55-57), and the producer passes REVISION set to the source at tools/release/images.py:165-166 with the deskd/ build context.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:165 and :191 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:228 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:142.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:231 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:37-39 — operational knobs from the delivery's cache commits (outside the Task list); they change build caching, not what is checked before a push.

Attempts: 1, host rows 4-6, 2026-11-24T16:32:16Z to 16:32:24Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run. 2, container rows 1-3, closed bracket, 2026-11-24T16:32:54Z to 16:35:08Z, 3 rows, all pass. No attempt was discarded.

**VERIFY: BLOCKED** — 5/6 rows passed; row 6 could-not-run (git-history check:ci row on a darwin linked-worktree home, medici-finance/assay#4327 and medici-finance/assay#1800). No obligation observed to fail; status stays implemented.

### Independent verification — 2026-11-25 (source 77ff0f2222a2)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main 77ff0f2222a28df926c38ad30fea4a368173712e. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (an ancestor of origin/main on its first-parent chain), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da, second parent f940c00f0d9ab99643b32821fc6f797d2de727f3. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.94, git 2.56.1, Kustomize, kubeconform, gitleaks and go on PATH, KUBECONFIG=/dev/null, verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0), TMPDIR and scratch outside the verified tree.

Why re-run: declared inputs changed since the 2026-11-24 run at 034614a8c462. Between that source and this one, tools/release/images.py and tools/release/images_test.py (rows 1-3; registry pushes now retry registry transients only, and every image is pushed by digest under a staging tag before any version tag is attached, medici-finance/assay#7619) and docs/release-images.md (row 4) changed, and the tools moved to v1.0.94. Both workflow copies and containers/k8s are unchanged between the two sources. Every row was re-run at this source; no earlier witness is reused.

Binding (check-verifier rc 0 before the rows, at bracket open, at bracket close and before this Evidence edit; home clean until this edit):

Verification-Attestation: medici-finance/assay#7668 run=1d2adad151966a3a118143ad37463e9104d9f152267f010a69e63d9ae617fea1 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Host witness (verifyrun --rows 4,5,6 --dry-run, run first, ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above; bytes as emitted):

Verification-Attestation: medici-finance/assay#7668 run=1d2adad151966a3a118143ad37463e9104d9f152267f010a69e63d9ae617fea1 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket, run last, in verify-runner v1.0.94 sha256:79e23ec185b1, the digest the house image lock copies from the v1.0.94 release; the image index's native linux/arm64 variant; module cache from a fresh empty directory, mounted read-only; home and receipt mounted read-only, --network none, --read-only, --tmpfs /tmp:exec, GOPROXY=off; bracket-digest verdict=match; bytes as emitted):

Tree-Digest: sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7668 run=1d2adad151966a3a118143ad37463e9104d9f152267f010a69e63d9ae617fea1 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1d2adad151966a3a118143ad37463e9104d9f152267f010a69e63d9ae617fea1 source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6 witness=sha256:550fb54581f70dccbae1565ee3cbb8a77296414dfb15d655a66d61d8e40bcf54 opened=2026-11-25T03:34:20Z closed=2026-11-25T03:41:37Z before=receipt after=check-verifier

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: test_deskd_release_record is ok in the container witness. Supplemental host run of the same suite in a scratch archive of this source: 78 tests, OK. At the delivery's first parent images_test.py defines no test_deskd test (54 tests, OK, no test_deskd line), so rows 1 and 2 fail there. Failing control in a scratch archive of this source: deskd removed from the producer's NAMES gives FAILED (failures=25, errors=1), test_deskd_release_record and test_deskd_contract_compatibility FAIL among them. Code reading at this source: check_deskd and the layer-secret gate over deskd both run before the dry-run return and before the first staging-tag push, so the digest-first change keeps every deskd check ahead of any registry write.
- Row 2, pass: test_deskd_contract_compatibility is ok in the container witness. Failing control in a scratch archive: the contract default loosened to names=(NAMES, LEGACY_NAMES) gives FAILED (failures=3), the three subtests of that test (default nine-image, and the two pinned records).
- Row 3, pass: both release suites pass and the one-approval test is ok in the container witness. The live and staged release workflows are byte-identical at this source (cmp exit 0).
- Row 4, pass: prints names ok; every documentation probe matches. At the delivery's first parent the exactly-ten probe on docs/release-images.md, the LEGACY_NAMES probe on containers/k8s/README.md and the release-images.json probe on deskd/README.md find no match, and docs/docker.md still says all nine images. Check-definition note carried from earlier runs, no obligation failed: the grep -F deskd probe on docs/release-images.md already matches at the first parent, so that one probe does not discriminate on its own; that file stays covered by the exactly-ten probe.
- Row 5, pass: base check, base self-test and the compatibility self-test's checked-clean mutation-fixtures line all pass, with no release-images-v1 refusal in the compatibility self-test output; the direct call prints candidate record accepted: 9 role refs. Failing control in a scratch archive of this source: with no legacy set passed at either validate() site in the Kubernetes check (lines 147 and 408), recorded_images() raises Invalid (release image record is not a valid release-images-v1 record) and candidate_images() raises Invalid (candidate record is not actual release-images-v1); unmodified, the same archive accepts the recorded record (9) and candidate_images() gets past validation to its git source dereference (Unavailable, exit 128, the archive has no git history).
- Row 6, could-not-run: a check:ci row that needs git history. On this darwin host the network-off host sandbox (unshare --net) is unavailable (medici-finance/assay#1800), and the container lane cannot carry the linked-worktree home's git directory for head rows (medici-finance/assay#4327); in v1.0.94 the history pack still serves only fail-first baseline checkouts and head rows run on the admitted home mount. Both issues read open in this run. No obligation was observed to fail. Supplemental unsandboxed host probe, no acceptance credit: with ASSAY_DELIVERY_SHA=ba6797bab298c08a17c84c717bae3bf3fe491749 and ASSAY_DELIVERY_BASE_SHA=3b0f97a4f47bbd403680d8d8756b6415680c41da the full command exits 0; the delivery is an ancestor of origin/main, the protected-path diff between first parent and delivery is quiet, and the consumers gate prints summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing. With the inputs unset the first test exits 1.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py, plus the literals the #7619 change added to tools/release/images.py between 034614a8c462 and this source; each literal was re-read at this source at the cited line. Every one can be undone by an edit and a release; the irreversible act (a published tag) stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1724-1727) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6-7 — equal to the first parent's producer image set exactly; NAMES = LEGACY_NAMES plus deskd at line 8; row 4 asserts LEGACY_NAMES equals NAMES minus deskd.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, LEGACY_NAMES) @ containers/k8s/check.py:147 and :408 — the only two validate() readers of pinned pre-deskd records; the no-legacy control makes both raise.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:46-48 — the brief's Task 2 reference form; deskd is not the runner, so it takes the per-repository path and the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:230 — numeric non-root as Task 1 requires; the image definition's USER 65532:65532 (images/deskd/Dockerfile:70) passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:232-234 — the image definition sets it from ARG REVISION (images/deskd/Dockerfile:55-57), and the producer passes REVISION set to the source at tools/release/images.py:167-168 with the deskd/ build context.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:167 and :198 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:241 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:142.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:244 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — PUSH_ATTEMPTS = 3 and PUSH_BACKOFF_SECONDS = 15 @ tools/release/images.py:444-445 — retry knobs from #7619, ranked last: a retry re-sends the same local image to its staging tag, refusal words are never retried, so the count changes only how many times a transient is retried, never which bytes a version tag names.
RISK-VALUE: DERIVED — STAGING_PREFIX = "staging-" @ tools/release/images.py:500 — from #7619; a mutable working tag nothing pins, written only after every pre-push check (deskd's included) has passed, so it adds no publication ahead of the checks.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:39-41 — operational knobs from the delivery's cache commits (outside the Task list); they change build caching, not what is checked before a push.

Attempts: 1, host rows 4-6, 2026-11-25T03:33:48Z to 03:33:54Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run. 2, container rows 1-3, 2026-11-25T03:34:45Z to 03:34:45Z, 0 rows, discarded superseded (docker run with the tag-plus-digest reference and --platform linux/amd64 refused, cannot overwrite digest, before any row ran). 3, container rows 1-3, 2026-11-25T03:34:52Z to 03:34:52Z, 0 rows, discarded superseded (the same launch repeated unchanged, same refusal, before any row ran). 4, container rows 1-3, 2026-11-25T03:34:57Z to 03:34:57Z, 0 rows, discarded superseded (digest-only reference, still --platform linux/amd64, same refusal, before any row ran; the next launch dropped --platform and ran the index's native arm64 variant). 5, container rows 1-3, closed bracket, 2026-11-25T03:35:10Z to 03:38:37Z, 3 rows, all pass. Attempts 2-4 ran inside the same open bracket and changed nothing in the home.

**VERIFY: BLOCKED** — 5/6 rows passed; row 6 could-not-run (git-history check:ci row on a darwin linked-worktree home, medici-finance/assay#4327 and medici-finance/assay#1800). No obligation observed to fail; status stays implemented.
### Independent verification — 2026-12-01 (source afc01d2f9a24)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main afc01d2f9a2450a9ae6bbafa67fe36e7640178ff. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (an ancestor of origin/main; the forge reports it as the PR's merge commit), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da, second parent f940c00f0d9ab99643b32821fc6f797d2de727f3. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.96, git 2.56.1, Kustomize, kubeconform, gitleaks and go on PATH, KUBECONFIG=/dev/null, verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0), TMPDIR and scratch outside the verified tree.

Why re-run: the source moved from 77ff0f2222a2 to afc01d2f9a24 and the tools moved to v1.0.96. Between those sources, tools/release, docs/release-images.md, docs/docker.md, deskd and images/deskd are unchanged, the two release workflow copies are unchanged, and the only containers/k8s change is a new compatibility qualifier script outside both validate() sites. Every row was re-run at this source; no earlier witness is reused.

Binding (check-verifier rc 0 before the rows, at bracket open and at bracket close; home clean until this edit):

Verification-Attestation: medici-finance/assay#7945 run=fccd35fae7dcd517e6c4702ab748cfe9e3d7ba82d6a08fdd118cb3c91586744d source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Host witness (verifyrun --rows 4,5,6 --dry-run, run first, ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above; bytes as emitted):

Verification-Attestation: medici-finance/assay#7945 run=fccd35fae7dcd517e6c4702ab748cfe9e3d7ba82d6a08fdd118cb3c91586744d source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1-3, closed admission bracket, run last, in verify-runner v1.0.96 sha256:5cc2c4576396, the digest the house image lock copies from the v1.0.96 release, run as the index's native linux/arm64 variant; module cache from a fresh empty directory, mounted read-only; home and receipt mounted read-only, --network none, --read-only, --tmpfs /tmp:exec, GOPROXY=off; bracket-digest verdict=match; bytes as emitted):

Tree-Digest: sha256:1fc3789db683ef830a08b305c7d0f0d2c8f594b89bc29c40177e387cde2e231e
Container-Image: sha256:5cc2c4576396265dd709999e3d87a8293a6b2192816ba53d5efc15b1d1092228
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7945 run=fccd35fae7dcd517e6c4702ab748cfe9e3d7ba82d6a08fdd118cb3c91586744d source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=fccd35fae7dcd517e6c4702ab748cfe9e3d7ba82d6a08fdd118cb3c91586744d source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff tree=sha256:1fc3789db683ef830a08b305c7d0f0d2c8f594b89bc29c40177e387cde2e231e witness=sha256:bc91b15fe3999088d60b26376ced104b77afe9371facd5ceb11f7d39200f2aab opened=2026-12-01T01:50:04Z closed=2026-12-01T01:56:57Z before=receipt after=check-verifier

Host hand-run witness (row 6, run after the container bracket closed). Runner class: darwin arm64 host, unsandboxed, with no network-off sandbox. verifyrun has no mode that executes a check:ci row outside a network-off sandbox, so the row was run by hand: the exact table command, in the home at this source, under the verifier Git environment, with ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA set to the delivery above, 2026-12-01T02:10:50Z to 02:10:54Z.


Control: the same command with ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA unset exits 1 at the first test.

Per-row accounting (observations only; the witness tables above are the execution record):

- Row 1, pass: test_deskd_release_record is ok in the container witness. Supplemental host run of the same suite in a full scratch archive of this source: 78 tests, OK. At the delivery's first parent the suite runs 54 tests, OK, and defines no test_deskd test, so rows 1 and 2 fail there. Failing control in a full scratch archive of this source: deskd removed from the producer's NAMES gives FAILED (failures=25, errors=1), with test_deskd_release_record and test_deskd_contract_compatibility both FAIL. Code reading at this source: check_deskd and the layer-secret gate over deskd both run before the dry-run return and before the first staging-tag push.
- Row 2, pass: test_deskd_contract_compatibility is ok in the container witness. Failing control in a full scratch archive: the contract default loosened to names=(NAMES, LEGACY_NAMES) gives FAILED (failures=3), the three subtests of that test (default nine-image, and the two pinned records).
- Row 3, pass: both release suites pass and the one-approval test is ok in the container witness. The live and staged release workflows are byte-identical at this source (cmp exit 0).
- Row 4, pass: prints names ok; every documentation probe matches. At the delivery's first parent the names assertion fails (nine names, no deskd), the exactly-ten probe on docs/release-images.md, the deskd probe on docs/docker.md, the LEGACY_NAMES probe on containers/k8s/README.md and the release-images.json probe on deskd/README.md find no match, and docs/docker.md still says all nine images. Check-definition note carried from earlier runs, no obligation failed: the grep -F deskd probe on docs/release-images.md already matches at the first parent, so that one probe does not discriminate on its own; that file stays covered by the exactly-ten probe.
- Row 5, pass: base check, base self-test and the compatibility self-test's checked-clean mutation-fixtures line all pass, with no release-images-v1 refusal in the compatibility self-test output; the direct call in the home prints candidate record accepted: 9 role refs. Failing control in a full scratch archive of this source: with no legacy set passed at either validate() site in the Kubernetes check (lines 145-147 and 406-408), recorded_images() raises Invalid (release image record is not a valid release-images-v1 record) and candidate_images() raises Invalid (candidate record is not actual release-images-v1); unmodified, the same archive accepts the recorded record (9) and candidate_images() gets past validation to its git source dereference (Unavailable, exit 128, the archive has no git history).
- Row 6, pass, by hand on a darwin arm64 host, unsandboxed (the hand-run witness above). verifyrun recorded it could-not-run in both lanes: this host has no network-off sandbox (unshare --net, medici-finance/assay#1800), and the container lane cannot carry the linked-worktree home's git directory for head rows (medici-finance/assay#4327). Both issues read open in this run. That is runner placement and hardening, not the row's substance: its assertion is git ancestry, a quiet protected-path diff and the consumers gate's corroboration summary, and says nothing about the network. The delivery is an ancestor of origin/main, the protected-path diff between first parent and delivery is quiet, and the consumers gate prints summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing (four out-of-scope path entries and the two follow-ons outside this repository, held as review obligations). With the inputs unset the first test exits 1. The earlier supplemental unsandboxed probe of the same command gave the same exit and summary line.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py, plus the later literals in tools/release/images.py that touch the deskd path (#7619), each re-read at this source at the cited line. No other reader of the contract exists at this source (the only importers are tools/release and the two containers/k8s/check.py sites). Every value can be undone by an edit and a release; the irreversible act (a published tag) stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1724-1727) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd; the loosened-default control fails row 2's test.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6-7 — equal to the first parent's producer image set exactly; NAMES = LEGACY_NAMES plus deskd at line 8; row 4 asserts LEGACY_NAMES equals NAMES minus deskd.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, LEGACY_NAMES) @ containers/k8s/check.py:147 and :408 — the only two validate() readers of pinned pre-deskd records; the no-legacy control makes both raise.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:46-48 — the brief's Task 2 reference form; deskd is not the runner, so it takes the per-repository path and the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:230 — numeric non-root as Task 1 requires; the image definition's USER 65532:65532 (images/deskd/Dockerfile:70) passes, and an empty, root or non-numeric user is refused (a zero gid is refused too, which is stricter).
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:232-234 — the image definition sets it from ARG REVISION (images/deskd/Dockerfile:55-57), and the producer passes REVISION set to the source at tools/release/images.py:167-168 with the deskd/ build context.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:167 and :198 — the brief requires amd64; the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:241 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:142.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:244 — an operational knob for the error message only; it gates nothing.
RISK-VALUE: DERIVED — PUSH_ATTEMPTS = 3 and PUSH_BACKOFF_SECONDS = 15 @ tools/release/images.py:444-445 — retry knobs ranked last: a retry re-sends the same local image to its staging tag and refusals are never retried, so the count never changes which bytes a version tag names.
RISK-VALUE: DERIVED — STAGING_PREFIX = "staging-" @ tools/release/images.py:500 — a mutable working tag nothing pins, written only after every pre-push check (deskd's included) has passed.
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:39-41 — operational knobs from the delivery's cache commits (outside the Task list); they change build caching, not what is checked before a push.

Attempts: 1, host rows 4-6, 2026-12-01T01:49:03Z to 01:49:19Z, 3 rows, rows 4 and 5 pass, row 6 could-not-run; uncredited, credit-unchecked (this host witness carries no admission bracket, so bracket-digest --credit printed no credit line for it). 2, container rows 1-3, 2026-12-01T01:50:17Z to 01:50:17Z, 0 rows, discarded superseded (the container run was given the brief as a home-relative path and refused before any row: the receipt admits the brief, but this run's brief differs; the next launch passed the brief under the mounted home). 3, container rows 1-3, closed bracket, 2026-12-01T01:50:26Z to 01:55:23Z, 3 rows, all pass; bracket-digest verdict=match; credited: run before landing, --credit --source afc01d2f9a24 printed credit=not-credited only because the witness lines were not yet committed, and re-run on the landed brief at commit 4a8035c25363 it prints credit=credited for this bracket. Attempt 2 ran inside the same open bracket and changed nothing in the home. 4, host row 6 by hand, darwin arm64 host, unsandboxed, 2026-12-01T02:10:50Z to 02:10:54Z, 1 row, pass; uncredited, credit-unchecked (a hand-run carries no admission bracket, so no credit line exists for it).

**VERIFY: PASS** — 6/6 rows pass with 0 fail: rows 1-3 in the closed container bracket, rows 4 and 5 by verifyrun on the host, row 6 by hand on a darwin arm64 host, unsandboxed; closed on substance under the driver's standing ruling of 2026-10-19 as shipped in verify-desk, medici-finance/assay#3500.

### Independent verification — 2026-12-04 (source 76a42880d740)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main 76a42880d7402753e595157fde2d17fc79b3b292. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (an ancestor of origin/main), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da, second parent f940c00f0d9ab99643b32821fc6f797d2de727f3. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.98, Docker 29.8.2, Kustomize, kubeconform, gitleaks and go on PATH, KUBECONFIG=/dev/null, verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0), scratch outside the verified tree.

Why re-run: the source moved from afc01d2f9a24 to 76a42880d740 and the tools moved to v1.0.98. In that span, tools/release/images_test.py, containers/k8s/check.py and the compatibility candidate record changed under medici-finance/assay#8261 (commits 1cc15cca73 and 20f4f56917). The candidate is now a v1.0.97 ten-image record that candidate_images() validates under the strict default. v1.0.98 also lets head rows that read git history run in the container lane. Every row was re-run at this source with --fail-first and the delivering commit. No earlier witness is reused.

Binding: check-verifier rc 0 before the rows, at bracket open and at bracket close. The home was clean until this edit.

Verification-Attestation: medici-finance/assay#8427 run=ef67a2574681104ca542cda99bef6e94506cc8dbb96bf990ef8dfea9f695dd10 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1, 2, 3 and 6, closed admission bracket, run first). Image: verify-runner v1.0.98, sha256:0355cf391177, the digest the house image lock copies from the v1.0.98 release, run as the index's native linux/arm64 variant. Module cache: a fresh empty directory, mounted read-only. Git history: the open step's read-only git-history copy and history pack. Home and receipt were mounted read-only. Flags: --network none, --read-only, --tmpfs /tmp:exec, GOPROXY=off. ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA were set to the delivery above. bracket-digest verdict=match. Bytes as emitted:

Tree-Digest: sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8427 run=ef67a2574681104ca542cda99bef6e94506cc8dbb96bf990ef8dfea9f695dd10 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ef67a2574681104ca542cda99bef6e94506cc8dbb96bf990ef8dfea9f695dd10 source=76a42880d7402753e595157fde2d17fc79b3b292 tree=sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a witness=sha256:01d92b972add8003d8eedbb11eda502e3d34ed849e195f0b3a7b4544b81a90be opened=2026-12-05T00:25:21Z closed=2026-12-05T00:42:45Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Host witness (rows 4 and 5, verifyrun --rows 4,5 --fail-first --delivering-commit ba6797bab298, run after the bracket closed, appended by the tool):

Verification-Attestation: medici-finance/assay#8427 run=ef67a2574681104ca542cda99bef6e94506cc8dbb96bf990ef8dfea9f695dd10 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Per-row accounting (observations only; the witness tables above are the execution record). Fail-first selected only row 3 as risk-bearing, so every other row reads base not-selected.

- Row 1, pass at head: test_deskd_release_record is ok in the container witness. Base: not selected by fail-first. Supplemental read: the first parent's tools/release/images_test.py defines neither test_deskd test, so the row's grep has no line to match there. Code reading at this source: check_deskd and the layer-secret gate over deskd both run before the dry-run return and before any staging push.
- Row 2, pass at head: test_deskd_contract_compatibility is ok. Base: not selected by fail-first; that test is absent at the first parent. Expect drift, no obligation of the delivery failed: the Expect says the test accepts the real bytes of both pinned nine-image records, the candidate at v1.0.65. At this source the test accepts the v1.0.52 record only with the legacy set, and asserts that the candidate, now a v1.0.97 ten-image record, validates under the strict default (the medici-finance/assay#8261 regression).
- Row 3, pass at head, but it fails its fail-first obligation. Fail-first selects it as risk-bearing because its Expect contains the word live (the live and staged release workflow). The run reports it non-discriminating: green at base 3b0f97a4f47b (rc=0) and pass at head. It is a neighbour regression row whose suites and one-approval test already exist and pass at the first parent, so as written it cannot discriminate the delivery. The live and staged release workflows are byte-identical at this source (cmp exit 0). The fix is a check-definition repair; the deliverable is not shown broken.
- Row 4, pass at head: prints names ok, and every documentation probe matches. Base: not selected by fail-first. The earlier note on the docs/release-images.md deskd probe still stands (medici-finance/assay#7161).
- Row 5, exit 0 at head, Expect not met as written. The base check, the base self-test and the compatibility self-test's checked-clean mutation-fixtures line all pass, and no release-images-v1 refusal appears. The direct call prints candidate record accepted: 10 role refs (supplemental re-run of that probe alone, same output), where the Expect says 9. Supplemental: recorded_images() still returns 9 through the legacy set. Since medici-finance/assay#8261, candidate_images() validates the v1.0.97 ten-image candidate under the strict default, so the Expect's description of that site as a legacy opt-in on a v1.0.65 nine-image record is stale. That is a later intentional change, not a regression of this delivery. Base: not selected by fail-first.
- Row 6, pass at head, in the container lane with the read-only git history. The delivery is an ancestor of origin/main, and the protected-path diff between the first parent and the delivery is quiet. The output hash sha256:053732a5dc98 equals the 2026-12-01 run's hash for the whole stdout: summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing. Unchecked consumers stay held as review obligations. Base: not selected by fail-first.

Filed: the rows 2, 3 and 5 check-definition drift is attached to medici-finance/assay#7161, the open check-definition issue for this table. A separate issue was refused by the per-session filing budget.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py, plus later literals in tools/release/images.py on the deskd path. Each was re-read at this source at the cited line. Every value can be undone by an edit and a release. The irreversible act, a published tag, stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:19 — the live release step (.github/workflows/release.yml:1724-1727) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd.
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6-7 — NAMES = LEGACY_NAMES plus deskd at line 8; row 4 asserts LEGACY_NAMES equals NAMES minus deskd.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, LEGACY_NAMES) @ containers/k8s/check.py:147 — now the only legacy reader (recorded_images() on the v1.0.52 record). The candidate site at line 407 uses the strict default since medici-finance/assay#8261, on a ten-image record.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:47 — the brief's Task 2 reference form; deskd takes the amd64-only platform at line 43.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:230 — numeric non-root as Task 1 requires; USER 65532:65532 (images/deskd/Dockerfile:70) passes.
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:232-234 — set from ARG REVISION (images/deskd/Dockerfile:55-57); the producer passes REVISION set to the source with the deskd/ context at tools/release/images.py:167-168.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:167 — the brief requires amd64, and the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:241 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:142.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:244 — an operational knob for the error message only.
RISK-VALUE: DERIVED — PUSH_ATTEMPTS = 3 and PUSH_BACKOFF_SECONDS = 15 @ tools/release/images.py:444-445 — retry knobs, ranked last. A retry re-sends the same local image to its staging tag and refusals are never retried.
RISK-VALUE: DERIVED — STAGING_PREFIX = "staging-" @ tools/release/images.py:500 — a mutable working tag that nothing pins. It is written only after every pre-push check, deskd's included, has passed (line 181 onward).
RISK-VALUE: DERIVED — cache prune mounts and no-cache flag @ tools/release/images.py:39-41 — operational build-cache knobs; they do not change what is checked before a push.

Attempts:
1. Container rows 1, 2, 3 and 6, closed bracket, 2026-12-05T00:37:42Z to 00:42:30Z. 4 rows: all pass at head; row 3 non-discriminating at base. bracket-digest verdict=match. Uncredited, credit-unchecked: credit is read on the landed brief, and the scratch witness is outside a git tree, so --credit printed could-not-check.
2. Host rows 4 and 5, 2026-12-05T00:43:36Z to 00:43:44Z. 2 rows, both exit 0. Uncredited, credit-unchecked: this host witness carries no admission bracket.

**VERIFY: FAIL** — all 6 rows exit 0 at head. Two obligations fail as written. Row 3 is non-discriminating under fail-first (green at base 3b0f97a4f47b). Row 5 prints 10 role refs where its Expect says 9, after the candidate re-pin of medici-finance/assay#8261. The deliverable reads intact. The rows need a check-definition re-baseline (medici-finance/assay#7161), and status stays implemented.
### Independent verification — 2026-12-14 (source 56d93ff7ef64)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main 56d93ff7ef6413fa00fea251a7375e4a7196caad. Delivery: PR #5845, merge ba6797bab298c08a17c84c717bae3bf3fe491749 (an ancestor of origin/main), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.101, Docker 29.8.2, Kustomize, kubeconform, gitleaks and go on PATH, KUBECONFIG=/dev/null, verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0), scratch outside the verified tree.

Why re-run: the source moved from 76a42880d740 to 56d93ff7ef64 and the tools moved to v1.0.101. In that span commit 7002001a2bca added a codex-runtime image to the release set (tools/release/images.py NAMES and images_contract.py NAMES, now eleven images, with a new PRE_CODEX_NAMES set), and the compatibility candidate was re-stamped to a v1.0.101 eleven-image record. Every row was re-run at this source with --fail-first and the delivering commit. No earlier witness is reused.

Binding: check-verifier rc 0 before the rows, at bracket open and at bracket close. The home was left clean.

Verification-Attestation: medici-finance/assay#8829 run=989f1a9c6114f02977c02bdc7516c7f1862cf13e4d37ecb8a9ba308c7e0d4690 source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1, 2, 3 and 6, closed admission bracket, run first). Image: verify-runner v1.0.101, sha256:600a6ae0d9f4, the digest the house image lock copies from the v1.0.101 release, run as the index's native linux/arm64 variant. Module cache: a fresh empty directory filled by the open step, mounted read-only. Git history: the open step's read-only git-history copy and history pack. Home and receipt were mounted read-only. Flags: --network none, --read-only, --tmpfs /tmp:exec, --user as printed, GOPROXY=off, GOTOOLCHAIN=local. ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA were set to the delivery above. bracket-digest verdict=match. Bytes as emitted:

Tree-Digest: sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4
Container-Image: sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b
Module-Cache: sha256:60b06f0673d39369c3593655a8a78f352cd5366249188a71a7629639d5949134
Verification-Attestation: medici-finance/assay#8829 run=989f1a9c6114f02977c02bdc7516c7f1862cf13e4d37ecb8a9ba308c7e0d4690 source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=989f1a9c6114f02977c02bdc7516c7f1862cf13e4d37ecb8a9ba308c7e0d4690 source=56d93ff7ef6413fa00fea251a7375e4a7196caad tree=sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4 witness=sha256:09ff82454e0f24b6092f3460c163ebe03e76288929660591bf516be406dd583c opened=2026-12-14T00:17:22Z closed=2026-12-14T00:27:53Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Host witness (rows 4 and 5, verifyrun --rows 4,5 --fail-first --delivering-commit ba6797bab298 --dry-run, run after the bracket closed; the table as the tool printed it):

Verification-Attestation: medici-finance/assay#8829 run=989f1a9c6114f02977c02bdc7516c7f1862cf13e4d37ecb8a9ba308c7e0d4690 source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Per-row accounting (observations only; the witness tables above are the execution record). Fail-first selected only row 3 as risk-bearing, so every other row reads base not-selected.

- Row 1, pass at head: test_deskd_release_record is ok in the container witness (output hash equal to the 2026-12-04 run). Base: not selected by fail-first. At this source the producer runs check_deskd and the layer-secret gate over deskd before the dry-run return and before any staging push (tools/release/images.py lines 185-190).
- Row 2, pass at head: test_deskd_contract_compatibility is ok. Base: not selected by fail-first. The Expect drift recorded on 2026-12-04 still stands: the candidate record is no longer a v1.0.65 nine-image record.
- Row 3, pass at head, but it fails its fail-first obligation. The run reports it non-discriminating: green at base 3b0f97a4f47b (rc=0) and pass at head. Its suites and one-approval test already exist and pass at the first parent, so as written it cannot discriminate the delivery. The live and staged release workflows are byte-identical at this source (cmp exit 0).
- Row 4, fail at head, exit 1. The first assertion fails: images.NAMES has 11 names (deskd and codex-runtime both present), so len(n) == 10 is false; the AssertionError lists the eleven names. Supplemental probes, no acceptance credit: images.NAMES equals images_contract.NAMES; LEGACY_NAMES equals the set without deskd and codex-runtime; PRE_CODEX_NAMES equals the set without codex-runtime; docs/release-images.md now says exactly eleven, so its exactly ten probe has no match; the other five documentation probes match (deskd in docs/release-images.md and docs/docker.md, all nine images absent from docs/docker.md, LEGACY_NAMES in containers/k8s/README.md, release-images.json in deskd/README.md). Cause: the later codex-runtime addition (commit 7002001a2bca), an intentional change after the delivery. The deskd deliverable reads intact; the row's pinned count and set arithmetic are stale.
- Row 5, exit 0 at head, Expect not met as written. The base check, the base self-test and the compatibility self-test's checked-clean mutation-fixtures line all pass, and no release-images-v1 refusal appears. Supplemental re-run of the last probe alone prints candidate record accepted: 11 role refs, where the Expect says 9; the candidate is now a v1.0.101 eleven-image record that candidate_images() accepts with names=(NAMES, PRE_CODEX_NAMES). recorded_images() still returns 9 through the legacy set. A later intentional change, not a regression of this delivery. Base: not selected by fail-first.
- Row 6, pass at head, in the container lane with the read-only git history. The delivery is an ancestor of origin/main and the protected-path diff between the first parent and the delivery is quiet. The output hash sha256:053732a5dc98 equals the 2026-12-04 run's. Supplemental host read of the same statusgen call, no acceptance credit: summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing. Unchecked consumers stay held as review obligations. Base: not selected by fail-first.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py, plus the deskd-path literals in tools/release/images.py at this source, each re-read at the cited line. Every value can be undone by an edit and a release. The irreversible act, a published tag, stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:20 — the live release step (.github/workflows/release.yml:1724-1727) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd (and now codex-runtime).
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6-7 — PRE_CODEX_NAMES = LEGACY_NAMES plus deskd at line 8; NAMES adds codex-runtime at line 9.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, PRE_CODEX_NAMES, LEGACY_NAMES) @ containers/k8s/check.py:147 — the only reader of the nine-image v1.0.52 record (recorded_images()); the candidate site at line 408 opts into (NAMES, PRE_CODEX_NAMES) only.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:47-49 — the brief's Task 2 reference form; deskd takes the amd64-only platform at line 44.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:245 — numeric non-root as Task 1 requires; USER 65532:65532 (images/deskd/Dockerfile:70) passes.
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:247-249 — set from ARG REVISION (images/deskd/Dockerfile:55-57); the producer passes REVISION set to the source with the deskd/ context at tools/release/images.py:170-171.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:170 — the brief requires amd64, and the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:256 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:142.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:259 — an operational knob for the error message only.
RISK-VALUE: DERIVED — PUSH_ATTEMPTS = 3 and PUSH_BACKOFF_SECONDS = 15 @ tools/release/images.py:459-460 — retry knobs, ranked last; refusals are never retried.
RISK-VALUE: DERIVED — STAGING_PREFIX = "staging-" @ tools/release/images.py:515 — a mutable working tag nothing pins, written only after every pre-push check, deskd's included, has passed.

Attempts:
1. Container rows 1, 2, 3 and 6, closed bracket, 2026-12-14T00:25:51Z to 00:27:34Z. 4 rows: all pass at head; row 3 non-discriminating at base. bracket-digest verdict=match. Uncredited, credit-unchecked: credit is read on the landed brief.
2. Host rows 4 and 5, 2026-12-14T00:28:00Z to 00:28:05Z. 2 rows: row 4 fail exit 1, row 5 exit 0 with its printed count 11 against an Expect of 9. Uncredited, credit-unchecked: this host witness carries no admission bracket.

**VERIFY: FAIL** — 3 of 6 obligations fail as written. Row 4 exits 1 (the release set is now eleven images after the codex-runtime addition). Row 3 is non-discriminating under fail-first (green at base 3b0f97a4f47b). Row 5 prints 11 role refs where its Expect says 9. Rows 1, 2 and 6 pass. The deskd deliverable reads intact; the table needs a check-definition re-baseline (medici-finance/assay#7161), and status stays implemented.

### Independent verification — 2026-12-18 (source a3232289cc2d)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main a3232289cc2d3f93e048d9b4e7d4f2e4b94cd09f. Delivery: PR #5845 (merged), merge ba6797bab298c08a17c84c717bae3bf3fe491749 (an ancestor of the subject), first parent 3b0f97a4f47bbd403680d8d8756b6415680c41da. Environment: darwin arm64 host, installed statusgen and deskdispatch v1.0.104, Docker 29.8.2, Kustomize, kubeconform, gitleaks and go on PATH, KUBECONFIG=/dev/null, verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0), scratch outside the verified tree.

Why re-run: the inputs changed since the 2026-12-14 entry at 56d93ff7ef64. The tools moved from v1.0.101 to v1.0.104 with a new verify-runner image, tools/release/images_test.py grew, docs/release-images.md and docs/docker.md changed, and new Kubernetes package components landed under containers/k8s. Every row was re-run at this source inside one closed admission bracket. No earlier witness is reused. The frontmatter risk answers are all no, so fail-first was not taken and no row carries a base reading in this run. This run neither confirms nor withdraws the earlier row 3 non-discrimination finding.

Binding: check-verifier rc 0 before the rows and at bracket close (the close step's after=check-verifier), and rc 0 again after this Evidence edit. The home was left clean apart from this entry.

Verification-Attestation: medici-finance/assay#9191 run=74b164124c6e6de885714a3954ea139ed0bc10e7c68c0ba7498eeee801484ba6 source=a3232289cc2d3f93e048d9b4e7d4f2e4b94cd09f brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong

Container witness (rows 1 to 6, closed admission bracket). Image: verify-runner v1.0.104, sha256:41fdda8a038c, the digest the house image lock pins, run with --pull never as the native linux/arm64 variant. Module cache: a fresh empty directory filled by the open step, mounted read-only. Git history: the open step's read-only git-history copy. Home, receipt and keys-only roster copy were mounted read-only. Flags: --network none, --read-only, --tmpfs /tmp:exec, --user as printed, GOPROXY=off, GOTOOLCHAIN=local. ASSAY_DELIVERY_SHA and ASSAY_DELIVERY_BASE_SHA were set to the delivery above. bracket-digest verdict=match. Bytes as emitted:

Tree-Digest: sha256:9143bfe483f5e5cd7b8df3c04314cab7ccada62e72fe52fbc7af785def2101b9
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9191 run=74b164124c6e6de885714a3954ea139ed0bc10e7c68c0ba7498eeee801484ba6 source=a3232289cc2d3f93e048d9b4e7d4f2e4b94cd09f brief=docs/streams/cell-api/brief-09-publish-the-deskd-image-through-the-assay-release.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=74b164124c6e6de885714a3954ea139ed0bc10e7c68c0ba7498eeee801484ba6 source=a3232289cc2d3f93e048d9b4e7d4f2e4b94cd09f tree=sha256:9143bfe483f5e5cd7b8df3c04314cab7ccada62e72fe52fbc7af785def2101b9 witness=sha256:04b5ff8f3427e05e0fe75bcdfea26448e89bb4883d538d7e53a15534dace592e opened=2026-12-18T16:55:32Z closed=2026-12-18T17:11:58Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Per-row accounting (observations only; the witness table above is the execution record). Fail-first was not taken (risk all no), so no row has a base reading in this run.

- Row 1, pass at head: test_deskd_release_record is ok (output hash equal to the 2026-12-04 and 2026-12-14 runs). Base: not taken. The producer still runs check_deskd and the layer-secret gate over deskd before the dry-run return and before any staging push (tools/release/images.py lines 185-190).
- Row 2, pass at head: test_deskd_contract_compatibility is ok. Base: not taken. The Expect drift recorded on 2026-12-04 still stands: the candidate record is no longer a v1.0.65 nine-image record.
- Row 3, pass at head: both release suites pass and the one-approval test is ok. Base: not taken. The live and staged release workflows are byte-identical at this source (cmp exit 0).
- Row 4, fail at head, exit 1. This is a FAIL as written, a check-definition defect. The first assertion fails: images.NAMES has 11 names (deskd and codex-runtime both present), so len(n) == 10 is false. Supplemental probes in the same image, no acceptance credit: docs/release-images.md says exactly eleven, so its exactly ten probe has no match. The other five documentation probes behave as the row requires (deskd in docs/release-images.md and docs/docker.md, all nine images absent from docs/docker.md, LEGACY_NAMES in containers/k8s/README.md, release-images.json in deskd/README.md). The cause is the later intentional codex-runtime addition. The deskd deliverable reads intact; the row's pinned count and set arithmetic are stale. Base: not taken.
- Row 5, fail at head, exit 2, as the witness grades it. Context for that fail follows; it does not change the grade. Exit 2 is containers/k8s/check.py's could-not-check class (an unavailable tool, a tool timeout or an unreadable report), not its checked-failed class (exit 1). The witness stores only the output digest, so the failing step is not recorded. Two supplemental re-runs in the same image with the same read-only mounts produced no exit 2. One ran with a fresh HOME and TMPDIR and step timing, the other ran the row's exact command under bash -o pipefail with a scrubbed environment. Neither carries acceptance credit. In both, the base check printed checked-clean: 9 schemas; five distinct interactive role workloads/PVCs; the base self-test printed checked-clean: 81 hostile fixtures rejected; the compatibility self-test printed the required checked-clean mutation-fixtures line with no release-images-v1 refusal; and the last probe printed candidate record accepted: 11 role refs; the whole command exited 0. The cause of the witness exit is not established. Separately, the Expect's 9 role refs is still stale against the eleven-image candidate (the 2026-12-14 drift). Base: not taken.
- Row 6, pass at head, with the read-only git history. The delivery is an ancestor of origin/main and the protected-path diff between the first parent and the delivery is quiet. The output hash sha256:053732a5dc98 equals the earlier runs'. Supplemental read of the same statusgen call in the same image, no acceptance credit: summary: 11 corroborated, 0 disproved, 6 unchecked, 0 brief(s) claiming nothing. Unchecked consumers stay held as review obligations. Base: not taken.

Risk-bearing values. Frontmatter risk is all no, including irreversible. ENUMERATE covered the delivered diff 3b0f97a4f47b to ba6797bab298 in tools/release and containers/k8s/check.py, plus the deskd-path literals in tools/release/images.py at this source. RANK puts the contract default and the legacy opt-ins first, because they decide what the release step accepts, and the retry and staging knobs last. DERIVE re-read each value at the cited line at a3232289cc2d. Every value can be undone by an edit and a release. The irreversible act, a published tag, stays behind the release workflow's protected approval.

RISK-VALUE: DERIVED — validate names default = (NAMES,) @ tools/release/images_contract.py:20 — the live release step (.github/workflows/release.yml:1728-1731) passes runner_platforms only, so the strict default is what makes release validation refuse a record without deskd (and now codex-runtime).
RISK-VALUE: DERIVED — LEGACY_NAMES = the nine pre-delivery image names @ tools/release/images_contract.py:6-7 — PRE_CODEX_NAMES = LEGACY_NAMES plus deskd at line 8; NAMES adds codex-runtime at line 9.
RISK-VALUE: DERIVED — legacy opt-in names=(NAMES, PRE_CODEX_NAMES, LEGACY_NAMES) @ containers/k8s/check.py:147 — the only reader of the nine-image v1.0.52 record (recorded_images()); the candidate site at line 408 opts into (NAMES, PRE_CODEX_NAMES) only.
RISK-VALUE: DERIVED — deskd reference prefix ghcr.io/<repository>/deskd:<version>@sha256: plus 64 hex @ tools/release/images_contract.py:47-49 — the brief's Task 2 reference form; deskd takes the amd64-only platform at line 44.
RISK-VALUE: DERIVED — final-user regex [0-9]+(?::[0-9]+)? with any zero part refused @ tools/release/images.py:245 — numeric non-root as Task 1 requires; USER 65532:65532 (images/deskd/Dockerfile:70) passes.
RISK-VALUE: DERIVED — revision label org.opencontainers.image.revision must equal the source @ tools/release/images.py:247-249 — set from ARG REVISION (images/deskd/Dockerfile:55-57); the producer passes REVISION set to the source with the deskd/ context at tools/release/images.py:170-171.
RISK-VALUE: DERIVED — deskd platform = linux/amd64 @ tools/release/images.py:170 — the brief requires amd64, and the contract allows only linux/amd64 for non-runner images.
RISK-VALUE: DERIVED — usage markers "Usage of" and "-addr" @ tools/release/images.py:256 — Go flag usage text; -addr is defined at deskd/cmd/deskd/main.go:142.
RISK-VALUE: DERIVED — failure output tail = 2000 bytes @ tools/release/images.py:259 — an operational knob for the error message only.
RISK-VALUE: DERIVED — PUSH_ATTEMPTS = 3 and PUSH_BACKOFF_SECONDS = 15 @ tools/release/images.py:459-460 — retry knobs, ranked last; refusals are never retried.
RISK-VALUE: DERIVED — STAGING_PREFIX = "staging-" @ tools/release/images.py:515 — a mutable working tag nothing pins, written only after every pre-push check, deskd's included, has passed.

Attempts:
1. Container rows 1 to 6, closed bracket, 2026-12-18T17:04:49Z to 17:10:50Z. 6 rows: rows 1, 2, 3 and 6 pass; rows 4 and 5 fail (exit 1 and exit 2). bracket-digest verdict=match. Uncredited, credit-unchecked: credit is read on the landed brief.

**VERIFY: FAIL** — rows 4 and 5 fail. Row 4 exits 1 as written (the release set is now eleven images after the codex-runtime addition, a check-definition re-baseline filed as medici-finance/assay#9246; medici-finance/assay#7161 does not cover this stale count). Row 5 exits 2 in the witness; that exit did not reproduce in two uncredited re-runs, and its Expect of 9 role refs is stale against the 11 now printed. Rows 1, 2, 3 and 6 pass at head; fail-first was not taken (risk all no). The deskd deliverable reads intact, and status stays implemented.

## Review

Gate: model (from frontmatter; all four risk answers no). Confirm that the producer
builds deskd from cell-api/08's definition without a second Dockerfile, that every deskd
check precedes the first push, that the contract's default is strict and only named
consumers opt into the legacy set, and that no workflow copy changed. Test success
publishes nothing and grants no release, pin or deployment.
