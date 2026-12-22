---
brief: assay:assay:verifyrun-services:01
title: PostgreSQL server binaries in the verify-runner image
why: "Rows that need PostgreSQL can never be credited by an admitted run, because the witness Job has no database. The in-namespace lane (D3) needs server binaries already in the pinned image; rows run offline and cannot fetch them."
wave: 1
depends: []
unblocks: ["verifyrun-services/03"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Adds a third-party dependency to the image that runs every admitted witness, which widens the supply chain of the hermetic verification control. D6 requires the risk-summary issue and the admission record before install; the human confirms that record."
decision-trigger: creation
decision-issue: 8271
ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427431622"
design: DR-verifyrun-pg-lane
issues: []
outcome: none
schema: brief-v2
version: 3
authored: 2026-12-03 by the-desk (assay:author-brief)
sources:
  - docs/streams/verifyrun-services/README.md (stream spec)
  - docs/proposals/verifyrun-disposable-postgres/README.md (Implementation stages, stage 1; Lifecycle steps 3 and 6)
  - "D6 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387470002"
  - "D3 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387099239"
  - docs/release-images.md (Runner Debian dependencies)
  - freshness-checked 2026-12-03 @ 99918498be (origin/main)
exec-tier: strong
exec-tier-why: "Supply-chain change to the admitted witness image; the pin, the probe and the record must agree and fail closed."
domain: complicated
consumers:
  - "images/verify-runner/Dockerfile, images/verify-runner/check.py, images/verify-runner/witness.sh (probe mode only), tools/release/images_test.py: fixed-here"
  - "docs/release-images.md (Runner Debian dependencies): fixed-here"
  - "tools/desk/internal/deskkit/verifyrunner_postgres_test.go (new): fixed-here"
  - "statusgen verifyrun (any use of the binaries): out-of-scope (verifyrun-services/03 owns the lane)"
---

# Brief 01 — PostgreSQL server binaries in the verify-runner image

## Context

files: images/verify-runner/Dockerfile, images/verify-runner/check.py, images/verify-runner/witness.sh (the `probe` mode only), tools/release/images_test.py, docs/release-images.md, tools/desk/internal/deskkit/verifyrunner_postgres_test.go (new)

facts:
- The image owns its direct Debian bookworm pins in one `apt-get install` step with exact
  versions (`images/verify-runner/Dockerfile:81`-`:92`), and records every installed package
  in `/usr/local/share/verify-runner/packages.txt` (`:89`-`:91`). Rows run with no network
  and a read-only root, so a tool a row needs is provisioned at build time only.
- Each pinned dependency outside the original set carries a risk summary on an issue:
  publisher, exact versions and release dates, permissions, persistence, transitive packages
  (`docs/release-images.md`, "Runner Debian dependencies", the #4771 and #5531 entries).
  That paragraph is the admission record a new pin joins.
- `check.py` proves each provisioned tool runs inside each built platform (the `jq`,
  `shellcheck` and `tmux` entries at `images/verify-runner/check.py:71`-`:81`). The release
  build executes it through `tools/release/images.py:273`, inside the built image as user
  1000:1000 with default seccomp and no network (`docs/release-images.md:66`-`:95`). Under
  default seccomp the user-namespace `unshare` is denied, so that release probe can prove the
  binaries run but cannot start a server in a namespace.
- `tools/desk/internal/deskkit/verifyrunner_yq_test.go:230` (`TestVerifyRunnerImageInstallsYq`)
  is the existing pattern for a test that pins an image dependency from the Dockerfile text.
- `witness.sh probe` runs the probe fixture through `netns_run`, the same namespace helper the
  brief run uses (`images/verify-runner/witness.sh:146`-`:153`, `:157`).
- PostgreSQL refuses to run as uid 0. Inside `--map-root-user` the row is uid 0, so a
  server start needs a nested user namespace mapping one non-zero uid (design page,
  Lifecycle step 3).

Design-fit: D6 ruled A. The server binaries come from the distribution's packages and are
pinned through the image digest, so the binaries a row's server runs from are named by the
run's own `Container-Image` digest. Nothing is fetched at row time.

## Human decision

D6 is already ruled (A). This brief's human act is the record D6 requires first: the
**risk-summary issue** and the **admission record**. The desk files the risk-summary issue
no earlier than 2026-12-04T01:30Z, in the shape of #4771: publisher, the exact package
versions and their release dates, what the packages install and run, persistence, and the
full transitive package list resolved from bookworm. The driver confirms it on that issue.
Until that issue exists and is confirmed, this brief is held and no image change lands.

## Ground rules

- Exact Debian pins only, in the existing `apt-get install` step. No second package
  manager, no download over https, no runtime install.
- Server binaries only: `initdb`, `postgres`, `pg_ctl` and their libraries. No client
  tools beyond what the server package pulls in, no extensions, no service unit enabled,
  no cluster created at build time.
- Nothing in statusgen changes here. The binaries are inert until brief 03.

## Task

1. **First deliverable: the record.** Confirm the risk-summary issue exists (filed by the
   desk at or after 2026-12-04T01:30Z) and is confirmed by the driver. Add one paragraph to
   `docs/release-images.md` "Runner Debian dependencies" naming the package pins and linking
   that issue as their risk summary.
2. Add the pinned PostgreSQL server package(s) to the Dockerfile's install step, with a
   comment linking the risk-summary issue. Remove any default cluster or data directory the
   package creates, so the image holds binaries only.
3. Extend the release probe, `check.py`, to prove `initdb --version` and
   `postgres --version` run on each built platform and print the pinned major version.
   `tools/release/images_test.py` gains the matching case.
4. Extend the witness Job's probe, `witness.sh probe`, to start and stop one server inside
   the probe's own namespace (the release probe cannot: see Context):
   nested user namespace with one non-zero uid, `initdb` into the probe scratch with a
   password client-authentication method (`scram-sha-256`) on both the Unix socket and
   loopback (`initdb -A scram-sha-256` with the bootstrap password from a file in the probe
   scratch, or explicit `pg_hba.conf` lines to the same effect, never `initdb`'s default), start on
   `127.0.0.1` at a chosen port, readiness, `pg_ctl stop -m immediate`, remove the data
   directory, confirm no server process survives. Any failure is a probe failure.
5. Add the new deskkit test file named in `consumers:`, pinning the Dockerfile lines and the record link.

## Verify

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +mutation | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifyRunnerImageInstallsPostgres$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifyRunnerImageInstallsPostgres ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. The Dockerfile's install step carries the PostgreSQL server package with an exact `=<version>` pin, the comment links the risk-summary issue, and no `initdb` or cluster creation runs at build time; mutation: drop the version pin, and the named test must fail |
| 2 | check:ci +mutation +dereference | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifyRunnerPostgresRecord$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifyRunnerPostgresRecord ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. `docs/release-images.md` names every pinned PostgreSQL package and version from the Dockerfile and links the same risk-summary issue; mutation: change the Dockerfile version without the doc, and the named test must fail |
| 3 | check:ci +flow +mutation | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifyRunnerProbeStartsPostgres$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifyRunnerProbeStartsPostgres ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. With fake `unshare`, `initdb`, `postgres` and `pg_ctl` on PATH recording their calls, `witness.sh probe` starts the server only inside `netns_run`, under a nested user namespace with a non-zero uid, listens on `127.0.0.1` only, stops it with `-m immediate`, removes the data directory and fails the probe when a fake server survives or `initdb` fails; mutation: skip the survivor check, and the named test must fail |
| 4 | check:ci +mutation | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifyRunnerProbeRequiresPassword$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifyRunnerProbeRequiresPassword ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. With fake `initdb` and `postgres` on PATH recording their calls, `witness.sh probe` creates the cluster with a password client-authentication method for both the Unix socket and loopback, and fails the probe when the cluster's `pg_hba.conf` holds any entry that admits a connection without a password. The connection-level check (a wrong or missing password is refused) is brief 03's row 9, because this image carries no client tools; mutation: drop the method so `initdb`'s default applies, and the named test must fail |
| 5 | check:ci +mutation | `(out=$(mktemp) && trap 'rm -f "$out"' 0 && python3 -B -m unittest tools.release.images_test -v > "$out" 2>&1 && grep -q -- '^test_verify_runner_checks_postgres .* ok$' "$out")` | exit 0; fail-first: the case is absent at the base, so the grep fails there. The release probe script embeds `initdb --version` and `postgres --version` checks that require the pinned major version; mutation: drop the `postgres` check from `check.py`, and the case must fail |
| 6 | check:ci | `grep -nE '^[[:space:]]+postgresql-15=[^[:space:]]+' images/verify-runner/Dockerfile && statusgen --root . --consumers --brief verifyrun-services/01 --delivery cd2b55f8b795d6ee3a79dbde6c1cf3595ab50e4b --base 260ed9e3a35337b9155066a1382c6c8c9c314306` | exit 0; fixed-here sites and follow-up references corroborate; out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved |
| 7 | check | `(grep -Fx 'ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427431622"' docs/streams/verifyrun-services/brief-01-postgresql-server-binaries-in-the-verify-runner-image.md && m=cd2b55f8b795d6ee3a79dbde6c1cf3595ab50e4b && git merge-base --is-ancestor "$m" HEAD && base=$(git merge-base "$m^1" "$m^2") && d=$(mktemp -d) && d=$(cd "$d" && pwd -P) && trap 'rm -rf "$d"' 0 && git clone --quiet --shared --no-checkout . "$d/src" && git -C "$d/src" checkout --quiet --detach "$m^2" && git -C "$d/src" update-ref refs/remotes/origin/main "$m^1" && statusgen --root "$d/src" --lint --diff-base "$base" > "$d/log" 2>&1 && grep -E '^diff-lint: [0-9]+ base-side problem[(]s[)] demoted to NOTICE, 0 diff-introduced problem[(]s[)]$' "$d/log" && grep -F 'diff-lint: notice-ratchet: 0 new actionable notice(s)' "$d/log")` | pre-merge, on the implementation branch: exit 0 and `0 diff-introduced problem(s)` |

Pre-mortem (threat model):
- An unpinned or floating package enters the witness image. Row 1 catches it.
- The pin moves without its risk summary. Row 2 catches it.
- The probe starts a server outside the namespace or as root, or leaves it running. Row 3
  catches it.
- The probe's cluster admits a connection without a password. Row 4 catches it.
- The package creates a cluster or a service at build time that a row could reach. Row 1
  (no cluster creation) and review.

The first release built after merge shows the real probe output in its build log; the
verifier records that run's URL and image digest beside row 5.

## Evidence

<!-- Independent verifier appends one row per Verify command after implementation. -->

## Review

Security review owes: the pin list against the risk summary, the absence of any network
fetch, and the probe's namespace and uid.
