---
brief: assay:assay:desk-tools:69
title: Shared release-attestation verifier for upgrade-assay's fetched checksums
why: >-
  upgrade-assay writes every digest in `.assay-versions` from a release's `checksums.txt`. With
  `--fetch` it trusts whatever bytes the release home serves. The only Sigstore verifier in the
  desk tools sits in deskinstall's `package main`, so no other verb can check that a
  `checksums.txt` is the file the release workflow built. This brief moves that verifier into a
  shared package and runs it on every fetched `checksums.txt`, so a re-pin binds to attested
  bytes. The catch-up re-pin (desk-tools/71) and its review check (desk-tools/72) both need this.
wave: 1
depends: []
unblocks: ["desk-tools/71", "desk-tools/72"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [9460]
schema: brief-v2
version: 1
authored: 2026-12-21 by a scoping session for issue 9460
sources:
  - "medici-finance/assay#9460 — item 1 of the catch-up proposal: the downloaded checksums.txt has its attestation checked against the release workflow"
  - "tools/desk/cmd/deskinstall/attest.go (verifyAttestation, releasePolicy, parseTrustedRoot, bundleAssetExt, maxBundleBytes, the embedded sigstore_trusted_root.json), install.go (the fetchBundle + verifyAttestation step), attest-mutations.json, attest_test.go (newTestSigstore, TestAttestRefusalCases, TestRealProvenanceBundle), read at c21c198038"
  - "tools/desk/internal/deskkit/compositionsource.go (CompositionSource.Load, ChecksumsURL, Fetcher, HTTPFetch) and tools/desk/cmd/upgrade-assay/main.go (fetchFunc, the exit-code block), read at c21c198038"
  - ".github/workflows/release.yml — checksums.txt is in the asset list the attest-build-provenance step attests, so every umbrella release carries checksums.txt.sigstore.json, read at c21c198038"
  - freshness-checked 2026-12-21 @ c21c198038 (origin/main)
exec-tier: strong
exec-tier-why: "It moves a supply-chain verifier between packages. A move that drops one check (transparency-log entry, certificate chain, signer identity) still compiles and still passes a happy-path test."
consumers:
  - "tools/desk/internal/releaseattest/: follow-up desk-tools/69 (this brief; new package holding the verifier, the release signer policy and the embedded trusted root)"
  - "tools/desk/cmd/deskinstall/install.go: follow-up desk-tools/69 (this brief; calls the shared verifier, behaviour unchanged)"
  - "tools/desk/cmd/deskinstall/attest-mutations.json: follow-up desk-tools/69 (this brief; moves beside the code it mutates, paths updated)"
  - "tools/desk/cmd/upgrade-assay/main.go: follow-up desk-tools/69 (this brief; a fetched checksums.txt is verified before it is parsed; new exit 11)"
  - "plugins/assay/skills/upgrade-assay/SKILL.md: follow-up desk-tools/69 (this brief; the composition section and the refusal table name the check and exit 11)"
  - ".cursor/skills/upgrade-assay/SKILL.md: follow-up desk-tools/69 (this brief; generated copy, regenerated with tools/harnessgen)"
  - "tools/desk/cmd/deskversion/main.go: out-of-scope (a read-only marker that writes no pin; its --fetch stays as it is, and a later brief may move it onto the same verifier)"
---

# Brief 69 — Shared release-attestation verifier for upgrade-assay's fetched checksums

## Dependencies

None. It builds on deskinstall's verifier as it is on main.

## Context

files:
- `tools/desk/cmd/deskinstall/attest.go` — moves out (whole file)
- `tools/desk/cmd/deskinstall/sigstore_trusted_root.json` — moves out (the `//go:embed` file)
- `tools/desk/cmd/deskinstall/attest_test.go` — the verifier's own tests move out with it; install-level tests stay
- `tools/desk/cmd/deskinstall/attest-mutations.json` — moves with the code
- `tools/desk/cmd/deskinstall/install.go` — the `fetchBundle(assetURL(p) + bundleAssetExt)` / `verifyAttestation(bundle, p.sha256, releasePolicy(p.tag), tm)` step
- **add** `tools/desk/internal/releaseattest/` — `attest.go`, `sigstore_trusted_root.json`, `attest_test.go`, `mutations.json`, and a test-only helper for building signed bundles
- `tools/desk/cmd/upgrade-assay/main.go` — `fetchFunc`, the `CompositionSource` built in `run`, the exit-code `const` block, `usage`
- **add** `tools/desk/cmd/upgrade-assay/attested_test.go` (planned)
- `tools/desk/cmd/upgrade-assay/derived_test.go` — `TestDerived_FetchesFromReleaseHome` now serves a bundle
- `plugins/assay/skills/upgrade-assay/SKILL.md` — "Where the composition comes from" and the refusal table
- **add** `changelog/upgrade-assay-attested-checksums.md` (planned)

facts:
- **The verifier exists and is complete.** `verifyAttestation(raw, digestHex, pol, tm)` checks the
  DSSE envelope signature, the Fulcio chain against the embedded trusted root, the Rekor entry
  and its signed entry timestamp, and the signer identity. The identity is pinned by
  `releasePolicy(tag)` to this repository's `.github/workflows/release.yml`, run at
  `refs/tags/<tag>` or `refs/heads/main`, issued by GitHub Actions. It is stdlib-only and lives in
  `package main` of deskinstall, so upgrade-assay cannot import it today.
- **checksums.txt is attested.** release.yml attests every asset it stages, and `checksums.txt` is
  in that list. The bundle is published as `checksums.txt.sigstore.json` beside it, the name
  `bundleAssetExt` gives.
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
- **The verify is mandatory.** No flag, environment variable or config key skips it. The test seam
  for the trusted root is a package variable set only from `_test.go` files.
- **No check is dropped in the move.** Every refusal case in `TestAttestRefusalCases` and every
  mutation in the manifest carries over unchanged in meaning. Only the file paths change.
- **The signer stays compiled in.** `--release-home` changes where bytes come from. It never changes
  which repository and workflow must have signed them.
- deskinstall's behaviour does not change: the same refusals, the same messages, the same order.

## Task
1. Create `tools/desk/internal/releaseattest`. Move `attest.go` and the embedded trusted root
   there. Export only what callers need: a `Verify(bundle []byte, digestHex, tag string) error`
   that applies `releasePolicy(tag)` and the embedded root, the bundle suffix, and the bundle size
   cap. Keep the root-parameterised form unexported, with a test seam.
2. Move the verifier's own tests (`TestAttestRefusalCases`, `TestRealProvenanceBundle` and their
   helpers such as `newTestSigstore`) with it. Move `attest-mutations.json` as
   `internal/releaseattest/mutations.json`, with every `file` path and the `test` command updated
   so each mutation still turns its case red. Expose a test-only helper so another package's tests
   can build a bundle signed under a test root.
3. Switch `tools/desk/cmd/deskinstall/install.go` to `releaseattest.Verify`. Leave `TestRefusesBadAttestation`
   and `TestNoAttestFlagAbsent` in deskinstall, passing.
4. In upgrade-assay, wrap the fetch that `run` gives `CompositionSource` when `--fetch` is set.
   For a `checksums.txt` URL, fetch `<url>.sigstore.json` (capped at the bundle size limit), take
   the sha256 of the fetched `checksums.txt` bytes and call `releaseattest.Verify(bundle, digest,
   tag)` before the bytes reach `ParseChecksums`. A missing bundle, an oversized bundle or a failed
   verify is **exit 11** (`exitUnattested`). The message names the URL and the failed check, and
   nothing is written. The cursor-bundle fetch keeps its own digest check against the verified
   composition and is not changed here.
5. Document exit 11 in `usage`, in the skill's refusal table and in "Where the composition comes
   from". Say that a fetched `checksums.txt` must carry the release workflow's attestation and that
   a materialised file is read as the adopter's own act. Regenerate `.cursor/skills/` with
   `tools/harnessgen`. Add the changelog fragment.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +mutation | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./internal/releaseattest/ -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e '--- PASS: TestAttestRefusalCases ' "$L" && grep -F -e '--- PASS: TestRealProvenanceBundle ' "$L" && ! grep -F -e '--- FAIL' "$L"` | exit 0; both named PASS lines from the new package. Red at base: the package does not exist. Mutation: delete the `checkIdentity` call in the moved verifier, and `TestAttestRefusalCases` must fail |
| 2 | check:ci +neighbour | `test ! -e tools/desk/cmd/deskinstall/attest.go && test ! -e tools/desk/cmd/deskinstall/sigstore_trusted_root.json && test -e tools/desk/internal/releaseattest/mutations.json && cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/deskinstall/ -count=1 -v -timeout 600s > "$L" 2>&1; grep -F -e '--- PASS: TestRefusesBadAttestation ' "$L" && grep -F -e '--- PASS: TestNoAttestFlagAbsent ' "$L" && ! grep -E -e '^(--- )?FAIL' "$L"` | exit 0; deskinstall holds no copy of the verifier and its install-level refusal tests pass unchanged. Red at base: `tools/desk/cmd/deskinstall/attest.go` exists |
| 3 | check:ci +flow +mutation | `cd tools/desk && L=$(mktemp) && trap 'rm -f "$L"' 0 && for t in TestFetchedChecksumsAttested TestFetchedChecksumsUnattestedRefuses TestMaterialisedChecksumsReadOffline; do go test ./cmd/upgrade-assay/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e '--- PASS: TestFetchedChecksumsAttested ' "$L" && grep -F -e '--- PASS: TestFetchedChecksumsUnattestedRefuses ' "$L" && grep -F -e '--- PASS: TestMaterialisedChecksumsReadOffline ' "$L" && ! grep -F -e '--- FAIL' "$L"` | exit 0; a fetched file with a valid test-signed bundle applies. No bundle, a bundle for other bytes, a wrong signer workflow, and a mirror `--release-home` serving altered bytes each exit 11 with `.assay-versions` byte-identical. A materialised `releases/<tag>.checksums.txt` still applies with no fetch made. Mutation: treat a 404 on the bundle as "skip", and the no-bundle subtest must fail |
| 4 | check:ci +neighbour | `cd tools/desk && go vet ./internal/releaseattest/ ./cmd/upgrade-assay/ ./cmd/deskinstall/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/upgrade-assay/ ./cmd/deskversion/ ./internal/deskkit/ -count=1 -timeout 900s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L" && cd ../.. && grep -E -e '^\| 11 \|' plugins/assay/skills/upgrade-assay/SKILL.md` | exit 0; vet is clean, the neighbouring packages pass in full, and the skill's refusal table has an exit-11 row. Red at base: the table has no 11 row |
| 5 | check +flow +dereference | `test -n "${DELIVERY_HEAD:-}" && test -n "${DELIVERY_BASE:-}" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-69-shared-release-attestation-verifier-for-upgrade-assay-s-fetched-checksums.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/69 --delivery "$DELIVERY_HEAD" --base "$DELIVERY_BASE" > "$o" 2>&1 && grep -F -e '0 disproved, 0 unchecked' "$o"` | exit 0. Red at base: the consumers still read follow-up. Green after delivery: each is flipped to fixed-here and is in the delivering diff |

## Threat model and detection

| Failure mode | Caught by |
|---|---|
| A check is lost in the move | row 1 (refusal cases and the moved mutation manifest) |
| upgrade-assay accepts a fetched file when the bundle is missing | row 3 (no-bundle subtest and its mutation) |
| A mirror substitutes `checksums.txt` and its own bundle | row 3 (wrong-signer and mirror subtests: the signer is compiled in) |
| deskinstall's install-time verify regresses | row 2 |
| A skip flag or env variable is added | review-only: the reviewer greps the diff for a new flag or `Getenv` on the verify path |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
