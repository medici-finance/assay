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
version: 4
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
| 7 | check | `(grep -Fx 'ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427431622"' docs/streams/verifyrun-services/brief-01-postgresql-server-binaries-in-the-verify-runner-image.md && m=cd2b55f8b795d6ee3a79dbde6c1cf3595ab50e4b && git merge-base --is-ancestor "$m" HEAD && base=$(git merge-base "$m^1" "$m^2") && d=$(mktemp -d) && d=$(cd "$d" && pwd -P) && mkdir -p -m 700 "$d/.config/assay" && printf '%s\n' ASSAY_BLESS_LOGIN=ada:2001 ASSAY_TRUSTED_LOGINS=ada:2001 ASSAY_ALLOWED_REPOS=example-org/tracker:ci:private > "$d/.config/assay/roster.env" && chmod 600 "$d/.config/assay/roster.env" && trap 'rm -rf "$d"' 0 && git clone --quiet --shared --no-checkout . "$d/src" && git -C "$d/src" checkout --quiet --detach "$m^2" && git -C "$d/src" update-ref refs/remotes/origin/main "$m^1" && HOME="$d" statusgen --root "$d/src" --lint --diff-base "$base" > "$d/log" 2>&1 && grep -E '^diff-lint: [0-9]+ base-side problem[(]s[)] demoted to NOTICE, 0 diff-introduced problem[(]s[)]$' "$d/log" && grep -F 'diff-lint: notice-ratchet: 0 new actionable notice(s)' "$d/log")` | exit 0 and `0 diff-introduced problem(s)` when the lint of the delivered branch is replayed |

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

## Acceptance amendment — 2026-12-25 (version 4)

Version 4 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 7 (Command).** The old check re-ran the board lint on the PostgreSQL runner image work, but the lint refuses to start without a list of trusted people, which the check did not supply. The new one supplies a placeholder list, so no real list is used, and the lint must still report no new problems and no new notices.

## Evidence

<!-- Independent verifier appends one row per Verify command after implementation. -->

### Independent verification — 2026-12-18 (run 1, source 88010b489, container bracket)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main 88010b489dc5d848198fd92876209cd34c5ecc73, detached home, unchanged except this Evidence section. Admission: this run's own attestation (#9169); `deskdispatch --check-verifier` exited 0 before any row and again after this Evidence edit.

Delivery: the work landed in the merge of #8418 (cd2b55f8b795d6ee3a79dbde6c1cf3595ab50e4b; first parent 260ed9e3a35337b9155066a1382c6c8c9c314306, branch head 2fa7131c6271aec403175b9c46584158204aa0c8), an ancestor of the observed source. Fail-first ran with `--fail-first --delivering-commit cd2b55f8b795`, so each row's baseline is the delivery's first parent.

Runner class: local container, `--network none --read-only --pull never`, image ghcr.io/medici-finance/verify-runner@sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5 (linux/arm64, statusgen v1.0.104). Every row is check:ci or check and the darwin host has no `unshare --net`, so all seven rows ran inside one closed admission bracket: `statusgen verifyrun --open-bracket` on the host, then `statusgen verifyrun --sandbox=container-netns --fail-first` inside the container with the baseline history supplied as a history pack, then `--close-bracket` on the host. `statusgen verifyrun --bracket-digest` reads `verdict=match` for the witness below.

Rows 1–5: the Output digest is of the row's stdout, which is empty because each command redirects the test log and greps it quietly; exit 0 means the named `--- PASS:` (or unittest `ok`) line was present. Each row is red at the base (rc=1), so each discriminates the delivery. The mutation obligations of rows 1–5 are asserted inside the named tests, so a pass is also the mutation witness for those rows.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifyRunnerImageInstallsPostgres$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifyRunnerImageInstallsPostgres ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=260ed9e3a353 red rc=1 · head=88010b489dc5 · delivering=cd2b55f8b795 |
| 2 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifyRunnerPostgresRecord$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifyRunnerPostgresRecord ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=260ed9e3a353 red rc=1 · head=88010b489dc5 · delivering=cd2b55f8b795 |
| 3 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifyRunnerProbeStartsPostgres$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifyRunnerProbeStartsPostgres ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=260ed9e3a353 red rc=1 · head=88010b489dc5 · delivering=cd2b55f8b795 |
| 4 | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifyRunnerProbeRequiresPassword$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifyRunnerProbeRequiresPassword ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=260ed9e3a353 red rc=1 · head=88010b489dc5 · delivering=cd2b55f8b795 |
| 5 | `(out=$(mktemp) && trap 'rm -f "$out"' 0 && python3 -B -m unittest tools.release.images_test -v > "$out" 2>&1 && grep -q -- '^test_verify_runner_checks_postgres .* ok$' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=260ed9e3a353 red rc=1 · head=88010b489dc5 · delivering=cd2b55f8b795 |
| 6 | `statusgen --consumers --brief verifyrun-services/01 --base $(git merge-base origin/main HEAD)` | fail exit=2 sandbox=container-netns | sha256:cc90b1699952 | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=260ed9e3a353 red rc=2 · head=88010b489dc5 · delivering=cd2b55f8b795 |
| 7 | `statusgen --root . --lint --diff-base $(git merge-base refs/remotes/origin/main HEAD)` | fail exit=1 sandbox=container-netns | sha256:1504012637e6 | 2026-12-18 | assay-verifier-app[bot] @ 88010b489dc5 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=260ed9e3a353 red rc=1 · head=88010b489dc5 · delivering=cd2b55f8b795 |
Tree-Digest: sha256:c3cb717127f19af03518904251d2b2bdebfa13350c400cc1c1e00c5f9bbfcbc4
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9169 run=de7fb95006dd8aea0ccc3ef0cc0c5639222ca21d5456a1c9e7aa91037460b25c source=88010b489dc5d848198fd92876209cd34c5ecc73 brief=docs/streams/verifyrun-services/brief-01-postgresql-server-binaries-in-the-verify-runner-image.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=de7fb95006dd8aea0ccc3ef0cc0c5639222ca21d5456a1c9e7aa91037460b25c source=88010b489dc5d848198fd92876209cd34c5ecc73 tree=sha256:c3cb717127f19af03518904251d2b2bdebfa13350c400cc1c1e00c5f9bbfcbc4 witness=sha256:8c58e00c155783fc6427535cae6894fccf080965e81d3ccf4dba41616d80b175 opened=2026-12-18T15:32:45Z closed=2026-12-18T15:58:31Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Row 6 (consumers) has no acceptance result. The witness records `fail exit=2`. Exit 2 is the consumers gate's COULD-NOT-CHECK exit, not a disproved claim: in the admitted merged-main home `git merge-base origin/main HEAD` resolves to HEAD, so the gate diffs merged main against itself. Observed stdout of the same command in the same image and mounts, outside the bracket: `statusgen: --consumers: COULD-NOT-CHECK: assay:assay:verifyrun-services:01 is not in the diff against 88010b489dc5…, so this run carries no evidence about its claims — no entry was corroborated and none was disproved.` The row's base is branch-relative and carries no delivery pin; that is the check-definition class tracked in #6099. Classification: could-not-run (check-definition).

Row 7 (diff lint) has no acceptance result. Its Expect scopes it "pre-merge, on the implementation branch", which a post-merge home cannot reproduce: the merge-base again resolves to HEAD, so the diff-lint reports could-not-check, and the full-tree lint then reports 6 problems, all on other briefs (agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54, graph-execution/16) and all `repository origin authority is unavailable: origin has no single fetch URL`, an artifact of the network-closed container having no origin remote. None names this brief. Classification: could-not-run (check-definition: pre-merge scope; environment: no origin remote).

Supplemental observations — diagnostics only, no acceptance credit for any row:

- S1, row 6 pinned to the delivery, same image and mounts, outside the bracket: `statusgen --consumers --brief verifyrun-services/01 --delivery cd2b55f8b795d6ee3a79dbde6c1cf3595ab50e4b --base 260ed9e3a35337b9155066a1382c6c8c9c314306` exited 0: 3 corroborated (the image files, docs/release-images.md, the new deskkit test), 0 disproved, 1 UNCHECKED (statusgen verifyrun use of the binaries: out-of-scope, owned by verifyrun-services/03). This matches the row's Expect, but it is not the command the row names.
- S2, row 7 pre-merge: the `lint` and `corroborate` check runs on #8418's head 2fa7131c6271 concluded success (forge read).
- S3, the release note beside row 5: the first release run after the merge is https://github.com/medici-finance/assay/actions/runs/49402368254 (head 560aa7f1c392, which contains the merge). Its runner-arm64 job built ghcr.io/medici-finance/verify-runner:v1.0.102-linux-arm64 (local image ID sha256:02e83d789dab3a6914262812090c6aa400927883646c9d097d6d756c9c67024a) and its image check printed `"initdb": "initdb (PostgreSQL) 15.20 (Debian 15.20-0+deb12u1)"` and `"postgres": "postgres (PostgreSQL) 15.20 (Debian 15.20-0+deb12u1)"`, then `SOURCE-PROOF PASS`. That job log does not print the pushed manifest digest, so the published digest for that run is could-not-check here. In the admitted image (sha256:41fdda8a…, a later release) `initdb`, `postgres` and `pg_ctl` in the PostgreSQL 15 bin directory all report 15.20 (Debian 15.20-0+deb12u1), and the cluster configuration and data directories are empty (no cluster is created at build).
- A diagnostic container started before the bracket closed also bind-mounted the home's gitdir read-only at an unused path. It ran outside the credited bracket and wrote nothing.

Risk-bearing values. The brief answers sensitive-data: yes, so every row is risk-bearing and owes fail-first; rows 1–5 are red at base and rows 6–7 have no result. Enumeration over the delivery diff's non-test source found these values. None is irreversible: each is reversed by an image rebuild. The package pins rank first because they fix what every verifier container runs; the authentication and listen values rank next because they bound who can reach the probe cluster; the operational knobs rank last.

- RISK-VALUE: DERIVED — postgresql-15=15.20-0+deb12u1, postgresql-client-15=15.20-0+deb12u1, libpq5=15.20-0+deb12u1, postgresql-common=248+deb12u2, postgresql-client-common=248+deb12u2, ssl-cert=1.1.2, libjson-perl=4.10000-1, libc-l10n=2.36-9+deb12u14, locales=2.36-9+deb12u14, libicu72=72.1-3+deb12u1, libxml2=2.9.14+dfsg-1.3~deb12u6, libz3-4=4.8.12-3.1, libllvm14=1:14.0.6-12, libxslt1.1=1.1.35-1+deb12u4 @ images/verify-runner/Dockerfile:149-162 — each pin appears verbatim in the risk summary #8392 and is the bookworm archive version of that package.
- RISK-VALUE: DERIVED — create_main_cluster = false @ images/verify-runner/Dockerfile:101, with policy-rc.d `exit 101` @ images/verify-runner/Dockerfile:103 — the brief's Task 1 forbids a cluster or running service at build; the empty data directories in the admitted image confirm it.
- RISK-VALUE: DERIVED — POSTGRES_MAJOR = 15 @ images/verify-runner/check.py:16 — bookworm's PostgreSQL server major, the same major as the postgresql-15 pin.
- RISK-VALUE: DERIVED — `-A scram-sha-256` @ images/verify-runner/witness.sh:254, hba 127.0.0.1/32 @ images/verify-runner/witness.sh:258, listen_addresses=127.0.0.1 @ images/verify-runner/witness.sh:261 — taken directly from the brief's Task 4 (password authentication, loopback only).
- RISK-VALUE: DERIVED — probe password from 24 random bytes (`-N24`, length check 48 hex characters) @ images/verify-runner/witness.sh:241-242 — 192 bits generated per run; 48 is 2 × 24 hex characters.
- RISK-VALUE: DERIVED — non-zero mapped uid (`unshare --map-user`) @ images/verify-runner/witness.sh:245 — PostgreSQL refuses to run as root, so the probe maps a non-root user.
- RISK-VALUE: DERIVED — port=54329 @ images/verify-runner/witness.sh:226; timeouts `-t 60` @ images/verify-runner/witness.sh:231, :260, :268 and timeout=60 @ images/verify-runner/check.py:21; survivor loop `i < 50` with `sleep 0.1` @ images/verify-runner/witness.sh:317, :324 — operational knobs: an unprivileged port inside the private network namespace, a 60-second ceiling, and a 5-second wait for process exit. A wrong value fails the probe loudly rather than weakening it.

Verdict accounting: 7 required rows. Rows 1–5 pass and discriminate. Rows 6 and 7 have no acceptance result: row 6 is a consumers COULD-NOT-CHECK (exit 2) because its base is branch-relative, and row 7 is scoped pre-merge. No obligation was observed to fail. S1 and S2 point to a correct delivery but carry no credit.

**VERIFY: BLOCKED** — 5 of 7 rows pass; rows 6 and 7 could not run from the admitted merged-main home (check-definition: row 6 needs a delivery-pinned consumers command, row 7 is pre-merge scoped) and need a reviewed Verify-row repair or a desk ruling.

## Review

Security review owes: the pin list against the risk summary, the absence of any network
fetch, and the probe's namespace and uid.
