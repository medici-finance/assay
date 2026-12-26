---
brief: assay:assay:desk-tools:69
title: Shared release-attestation verifier for upgrade-assay's fetched checksums
why: >-
  upgrade-assay writes every digest in `.assay-versions` from a release's `checksums.txt`. With
  `--fetch` it trusts whatever bytes the release home serves. The only Sigstore verifier in the
  desk tools sits in deskinstall's `package main`, so no other verb can check that a
  `checksums.txt` is the file the release workflow built for the tag being pinned. This brief
  moves that verifier into a shared package and runs it on every fetched `checksums.txt`. It also
  requires the verified file to be bound to the requested tag, so a re-pin binds to the attested
  file of that release. The catch-up re-pin (desk-tools/71) and its review check (desk-tools/72)
  both need this.
wave: 1
depends: []
unblocks: ["desk-tools/71", "desk-tools/72"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [9460]
schema: brief-v2
version: 5
authored: 2026-12-21 by a scoping session for issue 9460
sources:
  - "medici-finance/assay#9460 — item 1 of the catch-up proposal: the downloaded checksums.txt has its attestation checked against the release workflow"
  - "tools/desk/cmd/deskinstall/attest.go (verifyAttestation, releasePolicy, parseTrustedRoot, bundleAssetExt, maxBundleBytes, the embedded sigstore_trusted_root.json), install.go (the fetchBundle + verifyAttestation step), attest-mutations.json, attest_test.go (newTestSigstore, TestAttestRefusalCases, TestRealProvenanceBundle), read at c21c198038"
  - "tools/desk/internal/deskkit/compositionsource.go (CompositionSource.Load, ChecksumsURL, Fetcher, HTTPFetch) and tools/desk/cmd/upgrade-assay/main.go (fetchFunc, the exit-code block), read at c21c198038"
  - ".github/workflows/release.yml — checksums.txt is in the asset list the attest-build-provenance step attests; the workflow runs on a tag push and on workflow_dispatch; release-images.json is listed in checksums.txt and published as an asset, read at c21c198038"
  - "the published asset lists of the medici-finance/assay releases, read 2026-12-21: v1.0.47 has neither file, v1.0.48 is the first with release-images.json, v1.0.61 has no checksums.txt.sigstore.json, v1.0.62 is the first with it"
  - "tools/desk/internal/deskkit/versionmarker.go (ReadMarkerFrom loads the composition of the release the repository is pinned at, through the same source) and tools/desk/cmd/upgrade-assay/main.go (a could-not-determine marker returns exit 6)"
  - "tools/release/images_contract.py (validate: release-images.json carries schema release-images-v1 and a version equal to the release tag), read at c21c198038"
  - freshness-checked 2026-12-21 @ c21c198038 (origin/main)
exec-tier: strong
exec-tier-why: "It moves a supply-chain verifier between packages. A move that drops one check (transparency-log entry, certificate chain, signer identity) still compiles and still passes a happy-path test."
consumers:
  - "tools/desk/internal/releaseattest/: fixed-here (this brief; new package holding the verifier, the release signer policy and the embedded trusted root, with its internal/root type and its attesttest test helper)"
  - "tools/desk/cmd/deskinstall/install.go: fixed-here (this brief; calls the shared verifier; Options.TrustedRoot becomes a releaseattest.Root; CLI behaviour unchanged)"
  - "tools/desk/cmd/deskinstall/attest-mutations.json: fixed-here (this brief; moves beside the code it mutates, paths updated)"
  - "tools/desk/cmd/upgrade-assay/main.go: fixed-here (this brief; a fetched checksums.txt is verified and bound to the requested tag before it is parsed; new exit 11)"
  - "plugins/assay/skills/upgrade-assay/SKILL.md: fixed-here (this brief; the composition section and the refusal table name the check and exit 11)"
  - ".cursor/skills/upgrade-assay/SKILL.md: fixed-here (this brief; generated copy, regenerated with deskinstall --harness cursor)"
  - "tools/release/bundles.py: fixed-here (this brief; the comment over BUNDLE_EXT names the constants' new file)"
  - "tools/desk/cmd/deskversion/main.go: out-of-scope (a read-only marker that writes no pin; its --fetch stays as it is, and a later brief may move it onto the same verifier)"
---

# Brief 69 — Shared release-attestation verifier for upgrade-assay's fetched checksums

## Dependencies

None. It builds on deskinstall's verifier as it is on main.

## Context

files:
- tools/desk/cmd/deskinstall/attest.go — moves out (whole file)
- `tools/desk/cmd/deskinstall/sigstore_trusted_root.json` — moves out (the `//go:embed` file)
- `tools/desk/cmd/deskinstall/attest_test.go` — the verifier's own tests move out with it; install-level tests stay, including those that set `Options.TrustedRoot`
- `tools/desk/cmd/deskinstall/attest-mutations.json` — moves with the code
- `tools/desk/cmd/deskinstall/install.go` — the `fetchBundle(assetURL(p) + bundleAssetExt)` / `verifyAttestation(bundle, p.sha256, releasePolicy(p.tag), tm)` step; and `Options.TrustedRoot` (install.go:36-38, read at 141-147)
- **add** `tools/desk/internal/releaseattest/` — `attest.go`, `sigstore_trusted_root.json`, `attest_test.go`, `mutations.json`
- **add** `tools/desk/internal/releaseattest/internal/root/` (planned) — the trusted-root type and its parser
- **add** `tools/desk/internal/releaseattest/attesttest/` (planned) — the test-only helper that builds a test root and signs bundles under it
- `tools/desk/cmd/deskinstall/install_test.go` — the tests that set `Options.TrustedRoot`
- `tools/desk/cmd/deskinstall/cli_test.go` — the tests that set `Options.TrustedRoot`
- `tools/desk/cmd/upgrade-assay/main.go` — `fetchFunc`, the `CompositionSource` built in `run`, the exit-code `const` block, `usage`
- **add** `tools/desk/cmd/upgrade-assay/attested_test.go` (planned)
- `tools/desk/cmd/upgrade-assay/derived_test.go` — `TestDerived_FetchesFromReleaseHome` now serves a bundle, and a `release-images.json` when it signs at the main ref
- `plugins/assay/skills/upgrade-assay/SKILL.md` — "Where the composition comes from" and the refusal table
- **add** `changelog/upgrade-assay-attested-checksums.md` (planned)

facts:
- **The verifier exists and is complete.** `verifyAttestation(raw, digestHex, pol, tm)` checks the
  DSSE envelope signature, the Fulcio chain against the embedded trusted root, the Rekor entry
  and its signed entry timestamp, and the signer identity. The identity is pinned by
  `releasePolicy(tag)` to this repository's `.github/workflows/release.yml`, run at
  `refs/tags/<tag>` or `refs/heads/main`, issued by GitHub Actions. It is stdlib-only and lives in
  `package main` of deskinstall, so upgrade-assay cannot import it today.
- **checksums.txt is attested from v1.0.62 on.** release.yml attests every asset it stages, and `checksums.txt` is
  in that list. The bundle is published as `checksums.txt.sigstore.json` beside it, the name
  `bundleAssetExt` gives. v1.0.62 is the first release that publishes it. v1.0.61 and older have a
  `checksums.txt` and no bundle, so they can never pass the check.
- **A fetched run reads two releases.** `run` calls `ReadMarkerFrom` before it loads the target.
  That loads the composition of the release the repository is pinned at now (the from-release)
  through the same `CompositionSource`. When nothing is materialised for it, `--fetch` gets its
  `checksums.txt` too. `--adopt-umbrella-from-pins` does the same for the release it infers. So a
  repository pinned at v1.0.61 or older, with nothing materialised, meets the check on the old
  release's file before the target's.
- **A marker load error exits 6 today.** `ReadMarkerFrom` turns a load error into a
  could-not-determine marker with a text reason, and `run` returns exit 6 for it. An attestation
  refusal on the from-release has to be carried past that point to exit 11.
- **The signer ref does not always name the tag.** release.yml runs on a tag push (signer ref
  `refs/tags/<tag>`) and on `workflow_dispatch` from main (signer ref `refs/heads/main`). A
  `refs/tags/<tag>` signature binds the file to that tag. A `refs/heads/main` signature binds it
  only to a run of the release workflow, and `checksums.txt` itself lists asset names with no
  version. So the identity check alone does not show which release a fetched `checksums.txt`
  belongs to.
- **The release record names the tag.** Every release since v1.0.48 lists `release-images.json` in
  `checksums.txt` and publishes it as an asset, so every attested release has one. release.yml validates it before publishing
  (`tools/release/images_contract.py`): `schema` is `release-images-v1` and `version` equals the
  release tag. Its digest in the verified `checksums.txt` makes it attested content too.
- **upgrade-assay's fetched path is unverified.** With `--fetch`, `CompositionSource.Load` gets
  `ChecksumsURL(home, tag)` through `fetchFunc` (`deskkit.HTTPFetch`) and passes the bytes
  straight to `ParseChecksums`. `--release-home` can point that fetch at a mirror. Every digest a
  re-pin then writes comes from those bytes.
- **The local paths stay as they are.** A hand-authored `releases/<tag>.yaml` or a materialised
  `releases/<tag>.checksums.txt` is the adopter's own explicit act and is read without a network
  call. This brief does not change those paths.
- **Exit codes in use:** 0, 5, 6, 7, 8, 9, 10 (`exitOK` … `exitLocalWriteFailed`). 11 is free.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- **The verify is mandatory.** No flag, environment variable or config key skips it.
- **The verified file is bound to the requested tag.** A `checksums.txt` is accepted for tag `T`
  only when its attestation passes and one of these holds:
  - the signer ref is `refs/tags/T`; or
  - the signer ref is `refs/heads/main`, and the `release-images.json` fetched beside it has the
    sha256 its line in the verified `checksums.txt` gives, `schema` `release-images-v1` and
    `version` equal to `T`.

  Anything else is exit 11: no `release-images.json` line, a missing or oversized record, a digest
  mismatch, or another version. The record is capped in size like the bundle.
- **The check applies to every fetched release, the from-release included.** There is no exemption
  for a release older than v1.0.62. The way through is the adopter's own act: save that release's
  `checksums.txt` as `releases/<tag>.checksums.txt`, which is then read without a fetch.
- **One test seam: the trusted root, passed as an argument.** There is no settable package
  variable. `Verify` takes the root as a `releaseattest.Root` argument. `Root` is an opaque type
  defined in `tools/desk/internal/releaseattest/internal/root`. Its zero value means the embedded
  root, and `releaseattest.Embedded()` returns it explicitly. Go's `internal` rule lets only
  `releaseattest` and its subpackages import `internal/root`, so code outside them cannot build a
  `Root` from bytes. The only constructor of a non-embedded `Root` that other packages can reach is
  in `tools/desk/internal/releaseattest/attesttest`. It builds a throwaway test root and signs
  bundles under it with a chosen signer ref, and it is imported only from `_test.go` files.
  `releaseattest` exports no variables and no function that builds a `Root` from bytes. The `Root`
  type itself has no exported field and no exported method, so it cannot be decoded into; what the
  verifier needs from it is a function in `internal/root`. The signer
  policy (repository, workflow, refs) stays compiled into `releaseattest`, and the tag binding into
  the verified fetch (Task 4). No argument or exported value changes either.
- **How each package's tests supply a test root.**
  - deskinstall: `Options.TrustedRoot` changes type from `[]byte` to `releaseattest.Root`, zero
    meaning the embedded root. `main` never sets it, as today. `attest_test.go`, `install_test.go`
    and `cli_test.go` pass test root bytes today. They take a `Root` from `attesttest` instead.
  - upgrade-assay: `run(args, stdout, stderr)` keeps its signature and calls
    `runWith(args, stdout, stderr, deps)`, where `deps` carries the fetcher and the `Root`. `run`
    passes the production fetcher and `releaseattest.Embedded()`. Tests call `runWith` with a test
    release-home fetcher and `attesttest`'s root. They run the production verified fetch with only
    the root changed, and they never substitute the verify function.
- **No check is dropped in the move.** Every refusal case in `TestAttestRefusalCases` and every
  mutation in the manifest carries over unchanged in meaning. Only the paths of moved code change.
- **The signer stays compiled in.** `--release-home` changes where bytes come from. It never changes
  which repository and workflow must have signed them.
- deskinstall's CLI behaviour does not change: the same refusals, the same messages, the same
  order. The one change is the type of the test-only `Options.TrustedRoot` field. A root that
  does not parse, which only a test could supply before, is now refused where the `Root` is
  built, inside `releaseattest` or `attesttest`, because callers can no longer pass root bytes.

## Task
1. Create `tools/desk/internal/releaseattest`. Move `attest.go` and the embedded trusted root
   there. Export only what callers need:
   - `Verify(bundle []byte, digestHex, tag string, r Root) (Signer, error)`. It applies
     `releasePolicy(tag)` and the root `r`, the embedded one when `r` is zero. It returns the
     verified signer: repository, workflow, ref and Rekor log index;
   - `type Root` (an alias of `internal/root`'s type) and `Embedded() Root`;
   - the bundle suffix and the bundle size cap.

   `parseTrustedRoot` and the trusted-material type move into `internal/root`.
2. Add the seam as the ground rules name it: `releaseattest/internal/root` and
   `releaseattest/attesttest`. Move the verifier's own tests (`TestAttestRefusalCases`,
   `TestRealProvenanceBundle` and their helpers such as `newTestSigstore`) with it. Lift the
   bundle-building helpers into `attesttest`, so another package's tests can sign a bundle under a
   test root with a chosen signer ref. Move `attest-mutations.json` as
   `tools/desk/internal/releaseattest/mutations.json` (planned), with the `file` path updated on
   the mutations of `attest.go`. The three that mutate `tools/desk/cmd/deskinstall/install.go` keep their path,
   because that file does not move. The `test` command runs both packages, so each mutation still
   turns its case red. Run the whole manifest once and put the result on the PR.
   Update the comment over `BUNDLE_EXT` in `tools/release/bundles.py` to the new file.
3. Switch `tools/desk/cmd/deskinstall/install.go` to `releaseattest.Verify(…, opts.TrustedRoot)`
   and change the field's type as the ground rules say. It ignores the returned signer, so its
   refusals, messages and order are unchanged. Move the deskinstall tests that set `TrustedRoot`
   onto `attesttest`. Leave `TestRefusesBadAttestation` and `TestNoAttestFlagAbsent` in
   deskinstall, passing.
4. In upgrade-assay, split `run` into `run` and `runWith` as the ground rules say. Wrap the fetch
   that `runWith` gives `CompositionSource` when `--fetch` is set.
   For a `checksums.txt` URL, fetch `<url>.sigstore.json` (capped at the bundle size limit), take
   the sha256 of the fetched `checksums.txt` bytes and call `releaseattest.Verify(bundle, digest,
   tag, deps.root)`. Then apply the tag binding from the ground rules. Both happen before the bytes reach
   `ParseChecksums`. Under a `refs/heads/main` signer, fetch `release-images.json` from the same
   release and check it as the ground rules say. Exit 11 (`exitUnattested`) covers:
   - a missing or oversized bundle;
   - any transport error on the bundle or the record fetch (a 404 or any other failure is never a
     skip);
   - a failed verify;
   - a failed tag binding.

   The message names the URL, the release tag, whether that is the release pinned now or the
   target, and the failed check. Nothing is written. For the release pinned now it also gives the
   remedy: save that release's `checksums.txt` as `releases/<tag>.checksums.txt` and run again. A
   refusal met inside `ReadMarkerFrom` or `InferUmbrellaFromPins` exits 11 too, not the marker's
   exit 6. The cursor-bundle fetch
   keeps its own digest check against the verified composition and is not changed here. Expose the
   verified fetch as one function that returns the composition with its `Signer` and its binding
   (the signer ref, or the record's version and sha256), so desk-tools/71 and /72 call it and do
   not rebuild it.
5. Document exit 11 in `usage`, in the skill's refusal table and in "Where the composition comes
   from". Say that a fetched `checksums.txt` must carry the release workflow's attestation and be
   bound to the requested tag, and that a materialised file is read as the adopter's own act. A
   release that cannot be bound under `--fetch` can still be materialised that way. Name v1.0.62 as
   the first release with an attestation, and say that a repository pinned at an older one
   materialises that release's file first. Regenerate
   `.cursor/skills/` with `tools/harnessgen`. Add the changelog fragment.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +mutation | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./internal/releaseattest/ -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e '--- PASS: TestAttestRefusalCases ' "$L" && grep -F -e '--- PASS: TestRealProvenanceBundle ' "$L" && ! grep -F -e '--- FAIL' "$L"` | exit 0; both named PASS lines from the new package. Red at base: the package does not exist. Mutation: delete the `checkIdentity` call in the moved verifier, and `TestAttestRefusalCases` must fail |
| 2 | check:ci +neighbour | `test ! -e tools/desk/cmd/deskinstall/attest.go && test ! -e tools/desk/cmd/deskinstall/sigstore_trusted_root.json && test -e tools/desk/internal/releaseattest/mutations.json && cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/deskinstall/ -count=1 -v -timeout 600s > "$L" 2>&1; grep -F -e '--- PASS: TestRefusesBadAttestation ' "$L" && grep -F -e '--- PASS: TestNoAttestFlagAbsent ' "$L" && ! grep -E -e '^(--- )?FAIL' "$L"` | exit 0; deskinstall holds no copy of the verifier and its install-level refusal tests pass, with only their test-root setup changed. Red at base: deskinstall still holds `attest.go` |
| 3 | check:ci +flow +mutation | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && for t in TestFetchedChecksumsAttested TestFetchedChecksumsUnattestedRefuses TestMaterialisedChecksumsReadOffline; do go test ./cmd/upgrade-assay/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e '--- PASS: TestFetchedChecksumsAttested ' "$L" && grep -F -e '--- PASS: TestFetchedChecksumsUnattestedRefuses ' "$L" && grep -F -e '--- PASS: TestMaterialisedChecksumsReadOffline ' "$L" && ! grep -F -e '--- FAIL' "$L"` | exit 0. Each test calls `runWith` and the production verified fetch with only the root argument changed to `attesttest`'s. A fetched file applies when its test-signed bundle is signed at `refs/tags/<tag>`, and when it is signed at `refs/heads/main` with a matching `release-images.json`. Each of these exits 11 with `.assay-versions` byte-identical: no bundle; a bundle larger than the cap; a transport error (not a 404) on the bundle fetch; a bundle for other bytes; a wrong signer workflow; a mirror `--release-home` serving altered bytes; a signature at `refs/tags/<other tag>`; under a `refs/heads/main` signature, a correctly signed `checksums.txt` whose `release-images.json` names another version; and under the same signature, a record that is missing or whose sha256 differs from its line. A fixture pinned at a release whose home serves a `checksums.txt` and no bundle, with an attested target, exits 11 and not 6; its message names the pinned release and the `releases/<tag>.checksums.txt` remedy. With that file materialised, the same run applies. A materialised `releases/<tag>.checksums.txt` still applies with no fetch made. Mutations: let the pinned release's refusal fall through to the could-not-determine branch, and that subtest must fail on the exit code. treat a 404 on the bundle as "skip", and the no-bundle subtest must fail. Treat a transport error as "skip", and the transport-error subtest must fail. Drop the record's version comparison, and the other-version subtest must fail |
| 4 | check:ci +neighbour | `cd tools/desk && go vet ./internal/releaseattest/ ./cmd/upgrade-assay/ ./cmd/deskinstall/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/upgrade-assay/ ./cmd/deskversion/ ./internal/deskkit/ -count=1 -timeout 900s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L" && cd ../.. && grep -E -e '^[\|] 11 [\|]' plugins/assay/skills/upgrade-assay/SKILL.md` | exit 0; vet is clean, the neighbouring packages pass in full, and the skill's refusal table has an exit-11 row. Red at base: the table has no 11 row |
| 5 | check:ci +mutation | `cd tools/desk && L=$(mktemp) && G=$(mktemp) && R=$(mktemp) && trap 'rm -f "$L" "$G" "$R"' 0 && go list -f '{{.ImportPath}}:{{range .Imports}} {{.}}{{end}} ' ./... > "$L" && go doc -all ./internal/releaseattest > "$G" && go doc -all ./internal/releaseattest/internal/root > "$R" && M=github.com/medici-finance/assay/tools/desk/internal/releaseattest && ! grep -F -e " $M/attesttest " "$L" && test "$(grep -c -F -e " $M/internal/root " "$L")" -eq 2 && grep -q -E -e "^$M:.* $M/internal/root " "$L" && grep -q -E -e "^$M/attesttest:.* $M/internal/root " "$L" && ! grep -e '^var ' "$G" && test "$(grep -c -E -e '^func .*[)] (.*[^A-Za-z])?Root' "$G")" -eq 1 && grep -q -x -e 'func Embedded() Root' "$G" && grep -q -e '^type Root struct' "$R" && ! grep -E -e '^func [(][^)]*Root[)]' "$R" && awk '/^type Root struct [{]$/{f=1; next} /^}/{f=0} f && /^[[:space:]]+[^[:space:]\/]/{bad=1} END{exit bad}' "$R"` | exit 0. No non-test file in the module imports `attesttest`. `go list`'s `Imports` excludes `_test.go` files, so test imports do not count. Only `releaseattest` and `attesttest` import `internal/root`. `releaseattest` exports no variables, and its only exported function with a `Root` or `*Root` anywhere in its results is `Embedded()`. The `Root` type has no exported method, exported field or embedded type. So no non-test code can build a root from bytes. Red at base: neither package exists, so the `internal/root` importer count is 0. Mutations: add a non-test reference to `attesttest` in `cmd/upgrade-assay`, and the row must fail. Export `func ParseRoot(b []byte) (Root, error)` from `releaseattest`, and the row must fail; so must `func ParseRoot(b []byte) (int, *Root)`. Give `Root` an exported `UnmarshalJSON`, and the row must fail |
| 6 | check +flow +dereference | `! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-69-shared-release-attestation-verifier-for-upgrade-assay-s-fetched-checksums.md && o=$(mktemp) && statusgen --root . --consumers --brief desk-tools/69 --delivery 79a454f9e7c0e1cb60152257f9fbe0062593c42e --base d449e512f35925b1dd134e35e4eee6b1d08a53fd > "$o" 2>&1; s=$?; tail -n 30 "$o"; test $s -eq 0 && grep -q -F -e '0 disproved, 1 unchecked' "$o"` | exit 0 — claim, as first written: with `0 disproved, 1 unchecked`. The one unchecked entry is `tools/desk/cmd/deskversion/main.go`, routed out-of-scope: no diff can settle that routing, so the reviewer weighs its stated reason. Red at base: the consumers still read follow-up. Green after delivery: every other consumer is flipped to fixed-here and is in the delivering diff |

## Acceptance amendment — 2026-12-25 (version 5)

Version 5 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 6 (Command+Expect).** It depended on two environment variables; it is now pinned to the delivery commit and its parent, and fails when handed the parent commit instead.

## Threat model and detection

| Failure mode | Caught by |
|---|---|
| A check is lost in the move | row 1 (the refusal cases and its mutation). Row 1 does not run the moved manifest: the implementer runs it once (Task 2), and the reviewer reads that result |
| A repository pinned at a release with no attestation gets a refusal that does not say why | row 3 (the pinned-release subtest and its mutation) |
| upgrade-assay accepts a fetched file when the bundle is missing | row 3 (no-bundle subtest and its mutation) |
| A mirror serves altered `checksums.txt` bytes or a bundle from another signer | row 3 (wrong-signer and mirror subtests: the signer is compiled in) |
| The attested `checksums.txt` belongs to a release other than the requested tag | row 3 (other-tag-ref, other-version and record subtests, and the version-comparison mutation) |
| A transport error or an oversized bundle is treated as a skip | row 3 (transport-error and oversized subtests, and the transport-error mutation) |
| Non-test code can replace the trusted root, or a test replaces the whole verifier | row 5 (import and export check, and its mutations) and row 3 (the production fetch with only the root argument changed) |
| deskinstall's install-time verify regresses | row 2 |
| A skip flag or env variable is added | review-only: the reviewer greps the diff for a new flag or `Getenv` on the verify path |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

### Verification run 2026-12-23 (attestation medici-finance/assay#9639, source 2054e15d43e1)

Container witness (rows 1-5):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./internal/releaseattest/ -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e '--- PASS: TestAttestRefusalCases ' "$L" && grep -F -e '--- PASS: TestRealProvenanceBundle ' "$L" && ! grep -F -e '--- FAIL' "$L"` | pass exit=0 sandbox=container-netns | sha256:8734db640fd4 | 2026-12-23 | assay-verifier-app[bot] @ 2054e15d43e1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `test ! -e tools/desk/cmd/deskinstall/attest.go && test ! -e tools/desk/cmd/deskinstall/sigstore_trusted_root.json && test -e tools/desk/internal/releaseattest/mutations.json && cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/deskinstall/ -count=1 -v -timeout 600s > "$L" 2>&1; grep -F -e '--- PASS: TestRefusesBadAttestation ' "$L" && grep -F -e '--- PASS: TestNoAttestFlagAbsent ' "$L" && ! grep -E -e '^(--- )?FAIL' "$L"` | pass exit=0 sandbox=container-netns | sha256:80fd47850b43 | 2026-12-23 | assay-verifier-app[bot] @ 2054e15d43e1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && for t in TestFetchedChecksumsAttested TestFetchedChecksumsUnattestedRefuses TestMaterialisedChecksumsReadOffline; do go test ./cmd/upgrade-assay/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e '--- PASS: TestFetchedChecksumsAttested ' "$L" && grep -F -e '--- PASS: TestFetchedChecksumsUnattestedRefuses ' "$L" && grep -F -e '--- PASS: TestMaterialisedChecksumsReadOffline ' "$L" && ! grep -F -e '--- FAIL' "$L"` | pass exit=0 sandbox=container-netns | sha256:39b5c6913e77 | 2026-12-23 | assay-verifier-app[bot] @ 2054e15d43e1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go vet ./internal/releaseattest/ ./cmd/upgrade-assay/ ./cmd/deskinstall/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/upgrade-assay/ ./cmd/deskversion/ ./internal/deskkit/ -count=1 -timeout 900s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L" && cd ../.. && grep -E -e '^[\|] 11 [\|]' plugins/assay/skills/upgrade-assay/SKILL.md` | pass exit=0 sandbox=container-netns | sha256:eff6bff79669 | 2026-12-23 | assay-verifier-app[bot] @ 2054e15d43e1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && L=$(mktemp) && G=$(mktemp) && R=$(mktemp) && trap 'rm -f "$L" "$G" "$R"' 0 && go list -f '{{.ImportPath}}:{{range .Imports}} {{.}}{{end}} ' ./... > "$L" && go doc -all ./internal/releaseattest > "$G" && go doc -all ./internal/releaseattest/internal/root > "$R" && M=github.com/medici-finance/assay/tools/desk/internal/releaseattest && ! grep -F -e " $M/attesttest " "$L" && test "$(grep -c -F -e " $M/internal/root " "$L")" -eq 2 && grep -q -E -e "^$M:.* $M/internal/root " "$L" && grep -q -E -e "^$M/attesttest:.* $M/internal/root " "$L" && ! grep -e '^var ' "$G" && test "$(grep -c -E -e '^func .*[)] (.*[^A-Za-z])?Root' "$G")" -eq 1 && grep -q -x -e 'func Embedded() Root' "$G" && grep -q -e '^type Root struct' "$R" && ! grep -E -e '^func [(][^)]*Root[)]' "$R" && awk '/^type Root struct [{]$/{f=1; next} /^}/{f=0} f && /^[[:space:]]+[^[:space:]\/]/{bad=1} END{exit bad}' "$R"` | pass exit=0 sandbox=container-netns | sha256:3543fd5154a5 | 2026-12-23 | assay-verifier-app[bot] @ 2054e15d43e1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:3fa159d0fd88a714cc8daf248824c025b7c32911de82d528a1bdf82c22a81ba4
Container-Image: sha256:2d801f5d075f0ba89ad9170ff48323845cb74c5599e3ef3d552751309404a458
Module-Cache: sha256:b83184721a50616a069d3e71b5f3abf9205a288293c88b463208035f28686b03
Verification-Attestation: medici-finance/assay#9639 run=1180981a88ecbbbd33d7eb58362930fea8e67afb383ec497d90286c0986f6251 source=2054e15d43e1108bba3cc618ad807eb44523f18f brief=docs/streams/desk-tools/brief-69-shared-release-attestation-verifier-for-upgrade-assay-s-fetched-checksums.md model=claude-opus-5-6 tier=strong
Admission-Bracket: run=1180981a88ecbbbd33d7eb58362930fea8e67afb383ec497d90286c0986f6251 source=2054e15d43e1108bba3cc618ad807eb44523f18f tree=sha256:3fa159d0fd88a714cc8daf248824c025b7c32911de82d528a1bdf82c22a81ba4 witness=sha256:6767d25354d00cfe4705e42544a31f45360f027cf8d753de7e52969cf7e16480 opened=2026-12-23T00:13:17Z closed=2026-12-23T00:23:03Z before=receipt after=check-verifier

Host witness (row 6):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 6 | `test -n "${DELIVERY_HEAD:-}" && test -n "${DELIVERY_BASE:-}" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-69-shared-release-attestation-verifier-for-upgrade-assay-s-fetched-checksums.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/69 --delivery "$DELIVERY_HEAD" --base "$DELIVERY_BASE" > "$o" 2>&1 && grep -F -e '0 disproved, 1 unchecked' "$o"` | pass exit=0 | sha256:cccad22a1964 | 2026-12-23 | assay-verifier-app[bot] @ 2054e15d43e1 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#9639 run=1180981a88ecbbbd33d7eb58362930fea8e67afb383ec497d90286c0986f6251 source=2054e15d43e1108bba3cc618ad807eb44523f18f brief=docs/streams/desk-tools/brief-69-shared-release-attestation-verifier-for-upgrade-assay-s-fetched-checksums.md model=claude-opus-5-6 tier=strong

Ran by: non-implementer verifier on merged main

Result: 6 of 6 rows pass at merged main 2054e15d43e1. Rows 1 to 5 ran in one closed container bracket with the network off, and `--bracket-digest` reports `verdict=match`. Row 6 ran on the host.

Row 6 inputs: `DELIVERY_HEAD` (79a454f9e7c0e1cb60152257f9fbe0062593c42e, the merge of PR #9616) and `DELIVERY_BASE` (d449e512f35925b1dd134e35e4eee6b1d08a53fd, its first parent) were exported in the shell that started `statusgen verifyrun`. An admitted run passes these two names through while each holds a full 40-hex commit id. The Command was not edited.

Row 6 unchecked entry: the same `statusgen --consumers` command was read separately, outside the credited run. Its summary is `7 corroborated, 0 disproved, 1 unchecked`, and the one unchecked line is the consumer this brief declares out-of-scope:

    UNCHECKED     tools/desk/cmd/deskversion/main.go: out-of-scope (a read-only marker that writes no pin; its --fetch stays as it is, and a later brief may move it onto the same verifier)

Base: `--fail-first` with the delivering commit selected none of these rows, because every risk answer is no and no row carries a risk tag, so the tool records no base grade. As a separate reading, the Commands of rows 1 to 5 were executed by hand in an exported copy of d449e512f359. All five exit non-zero there: rows 1, 3, 4 and 5 because the new package or tests do not exist, row 2 because deskinstall still holds the verifier. The base brief has seven consumer entries still routed elsewhere, which row 6 refuses.

Mutations named in the Expect cells, each applied alone in a throwaway copy that still built and vetted. The unmutated copy passes rows 1, 3 and 5. All nine are caught:

- Row 1, `checkIdentity` call deleted: caught. `TestAttestRefusalCases` fails (subtests wrong_OIDC_issuer, other_repository, two_URI_SANs, other_tag).
- Row 3, pinned-release refusal falls through to could-not-determine: caught by subtest pinned_release, on the exit code (`exit 6, want 11`).
- Row 3, a 404 on the bundle accepted: caught by subtest no_bundle, and by latest, pinned_release and inferred_pinned_release.
- Row 3, a transport error on the bundle accepted: caught by subtest bundle_transport_error.
- Row 3, the record's version comparison dropped: caught by subtest record_names_another_version.
- Row 5, a non-test reference to `attesttest` in upgrade-assay; an exported `ParseRoot` returning `(Root, error)`; an exported `ParseRoot` returning `(int, *Root)`; an exported `UnmarshalJSON` on `Root`: the row 5 Command exits 1 for each of the four.

Delivered manifests, run with `muhar` in the same copy: the releaseattest manifest caught 18 of 18 and the upgrade-assay manifest caught 13 of 13, each with a green baseline and its positive control caught.

Mutations of my own, in checks the releaseattest manifest does not name. All four are caught:

- OIDC issuer comparison removed: caught by TestAttestRefusalCases/wrong_OIDC_issuer.
- Logged time no longer required to fall inside the signing certificate's validity window: caught by TestAttestRefusalCases/logged_after_cert_expiry.
- predicateType comparison removed: caught by TestAttestRefusalCases/not_SLSA_provenance.
- Any subject digest accepted: caught by TestRealProvenanceBundle, TestRefusesBadAttestation and the subtests bundle_for_other_bytes and mirror_serves_altered_bytes.

Old verifier against new, read at the first parent and on main: no check was dropped or weakened. The transparency-log entry and its signed timestamp, the certificate chain at the logged time, the signer repository, workflow and ref, the issuer, the subject digest and the 1 MiB size cap are all still there. The embedded trusted root is byte-identical.

By reading:

- No flag or environment variable turns the check off for a fetched file. The packages read no environment variable, and `--release-home` changes only where files come from, never who must have signed them.
- The exit-11 row in SKILL.md matches the code.
- The Cursor copy differs from its source only by the generated header, so it is current.

Real releases: a dry run of the tool built from the same copy, against the published v1.0.105 and v1.0.106, fetched, verified and bound both `checksums.txt` files. It then stopped at exit 5 because the scratch fixture pins no artifacts. That is past the attestation check, so real release bundles are accepted.

RISK-VALUE: DERIVED — trusted root = sha256 6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66 @ tools/desk/internal/releaseattest/attest.go:105 — equal to the file at the first parent and to the target served by the public Sigstore TUF repository, fetched during this pass
RISK-VALUE: DERIVED — accepted refs = refs/tags/TAG and refs/heads/main @ tools/desk/internal/releaseattest/attest.go:161 — the release workflow's triggers are exactly a v* tag push and workflow_dispatch; a main-ref signature is also bound to its tag through the release record
RISK-VALUE: DERIVED — attestSignerRepo, attestSignerWorkflow, attestIssuer = medici-finance/assay, .github/workflows/release.yml, https://token.actions.githubusercontent.com @ tools/desk/internal/releaseattest/attest.go:76 — unchanged from the first parent, and two real releases verify under them
RISK-VALUE: DERIVED — MaxBundleBytes = 1048576 @ tools/desk/internal/releaseattest/attest.go:88 — unchanged; the real bundle fixture is 13943 bytes, and the shared fetch stops at the same bound
RISK-VALUE: DERIVED — recordAsset, recordSchema = release-images.json, release-images-v1 @ tools/desk/cmd/upgrade-assay/attested.go:35 — the release workflow lists that asset in checksums.txt, and its contract check requires that schema and a version equal to the tag
RISK-VALUE: DERIVED — exitUnattested = 11 @ tools/desk/cmd/upgrade-assay/main.go:148 — the next free code; 5 to 10 were already taken

**VERIFY: PASS** — 6 of 6 rows pass at 2054e15d43e1.

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
