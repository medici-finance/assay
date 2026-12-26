---
brief: assay:assay:verifyrun-services:03
title: Disposable PostgreSQL lane for tagged rows in the witness Job
why: "Rows that need PostgreSQL (graph-execution/41 rows 1, 2, 4, 5 and 8 among them) are could-not-run in every admitted run, so the work they test can be shown in CI but never credited. A per-row server inside the run's own loopback-only namespace lets those rows run and be credited without widening the boundary."
wave: 2
depends: ["verifyrun-services/01", "verifyrun-services/02"]
unblocks: ["verifyrun-services/05"]
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Starts a process and injects a generated database credential inside admitted rows. The human confirms the lane is reachable only in the witness Job with the explicit flag, fails closed everywhere else, tears down every server, and keeps the credential out of every record."
decision-trigger: creation
decision-issue: 8271
ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427432320"
design: DR-verifyrun-pg-lane
issues: []
outcome: none
schema: brief-v2
version: 2
authored: 2026-12-03 by the-desk (assay:author-brief)
sources:
  - docs/streams/verifyrun-services/README.md (stream spec)
  - docs/proposals/verifyrun-disposable-postgres/README.md (Implementation stages, stage 3; Recommended shape steps 2 to 7; Threat model; Tests to write first)
  - "D2 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387005341"
  - "D3 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387099239"
  - "D3 clarification: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387431495"
  - "D5 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387390762"
  - "D4 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387134448"
  - freshness-checked 2026-12-03 @ 99918498be (origin/main)
exec-tier: strong
exec-tier-why: "Process lifecycle inside nested namespaces, fail-closed classification on every path, and a credential that must never reach a record."
domain: complicated
consumers:
  - "statusgen/verifyrun.go (the --service-lane flag, the lane choke point, the witness Result cell): fixed-here"
  - "statusgen/netns.go: out-of-scope (read only: netnsWrapperArgv stays the only network-namespace argv builder, so this brief does not edit the file)"
  - "images/verify-runner/witness.sh (the brief-run verifyrun command line only): fixed-here"
  - "statusgen/verifyrun-netns-mutations.json: fixed-here"
  - "docs/verify-row-strength.md (\"What an admitted row can reach\", :307-324, the allow-list statement statusgen/verifieradmission.go:214-216 relies on): fixed-here"
  - "span lines for service evidence: out-of-scope (D4=A; the span-lines proposal, open decision O1)"
  - "the plain host lane and the host container-netns lane: out-of-scope (D3; tagged rows stay could-not-check there)"
---

# Brief 03 — Disposable PostgreSQL lane for tagged rows in the witness Job

## Context

files: statusgen/verifyrun.go, statusgen/verifyrun-netns-mutations.json, images/verify-runner/witness.sh, docs/verify-row-strength.md, statusgen/ (new test files only)

facts:
- The witness Job enters `unshare --user --map-root-user --net` once, behind statusgen's
  `__verifyrun-netns` helper, and runs `verifyrun --sandbox container-netns` inside it
  (`images/verify-runner/witness.sh:146`-`:153`; the brief-run command at `:307`-`:309`).
- `netnsWrapperArgv` (`statusgen/netns.go:68`) is the one place a network-namespace argv is built.
- In container-netns mode verifyrun runs `loopbackOnlyPrecheck`
  (`statusgen/verifysandbox.go:89`) once and runs every row in the container's single
  namespace (`runWitnessesSandboxed`, `statusgen/verifyrun.go:1774`).
- The `--sandbox` flag is defined at `statusgen/verifyrun.go:2530`. The Result cell carries
  `sandbox=<mode>` (`:231`).
- The host container-netns lane passes the same `--sandbox container-netns`, so that flag
  cannot select the lane. A host container with `seccomp=unconfined` already appears in
  this tree (`statusgen/testdata/heldscope-4294/brief-02.md`), so a successful nested
  `unshare` cannot select it either (design page, "The Job-only signal").
- Brief 02 supplies the redaction set, the origin record and the add-back path. Brief 01
  supplies the binaries.
- The CI fixture accepts only the DSN shape
  `postgresql://<user>:<password>@127.0.0.1:<port>/postgres?sslmode=disable`
  (`workflow/internal/pgtest/fixture.go`, `pgtest.Parse`).

Design-fit: D3 (as clarified). The server runs in the run's shared namespace in the witness
Job, one per tagged row, started before the row and torn down before the next row starts,
and no row runs concurrently while it is up. D2: one generated credential per row, valid on
that row's server only, dead at teardown. D5: the fixture role is
`LOGIN CREATEDB CREATEROLE NOSUPERUSER`. `LOGIN` is not a grant: it is what lets the role
connect at all. The D5-ruled grants are exactly `CREATEDB CREATEROLE NOSUPERUSER`. D4=A: the evidence goes in the existing witness
cells.

## Human decision

D2, D3 (with its clarification), D4 and D5 are ruled. The human act at done is acceptance
of the fail-closed table below and the security review. No new option is open.

## Ground rules

- One choke point in statusgen starts, injects and tears down. Nothing else starts a server.
- The lane runs only with `--sandbox container-netns` **and** `--service-lane witness-job`,
  and only after the helper has approved the namespace. It is never inferred from the
  environment.
- Every failure is could-not-check, never pass and never the row's own fail. A row whose
  teardown fails loses its verdict even when its command passed.
- The DSN is set only through brief 02's add-back path, after the scrub, on that row only.

## Task

1. Add `--service-lane witness-job`. Refuse it, before any row runs, without
   `--sandbox container-netns`, without an admission receipt, or with another value.
2. The choke point, per `service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN` row: a fresh
   0700 data directory under the row's scratch; `initdb` and `postgres` in a nested user
   namespace mapping one non-zero uid (network namespace shared); listen on `127.0.0.1` and a
   socket directory in the row's scratch at a per-row port; two random passwords (bootstrap
   superuser, fixture role `LOGIN CREATEDB CREATEROLE NOSUPERUSER`); bounded readiness; then
   set the DSN through brief 02's path with origin `generated`, replacing any inherited value.
   Client authentication is a password method (`scram-sha-256`) on both the Unix socket and
   loopback: `initdb -A scram-sha-256` with the bootstrap password read from a file in the
   row's scratch, or explicit `pg_hba.conf` lines to the same effect, and no entry that
   admits a connection without a password. `initdb`'s default admits those connections
   without one, and then D2's "valid only on that row's own server" would not hold.
3. Teardown when the row's process group ends (exit, timeout or signal): `immediate` stop,
   remove the data directory, confirm no server process of the row survives.
4. Serialize: while a service is up no other row starts; the next row starts only after
   teardown is confirmed.
5. Fail closed (could-not-check): no binaries; plain host lane; tagged row without the flag;
   failed `initdb`, start or readiness; refused nested `unshare`; teardown not confirmed;
   redaction set or origin record not built.
6. Witness: the row's Result cell carries `service-lane=witness-job` beside `sandbox=<mode>`;
   the note carries the server version, the run's `Container-Image` digest, the teardown
   result and the origin record.
7. `witness.sh`: add `--service-lane witness-job` to the brief-run `verifyrun` command inside
   `netns_run`. No other caller passes it.
8. Add every mutation below to `verifyrun-netns-mutations.json`.
9. **Doc.** In `docs/verify-row-strength.md`, "What an admitted row can reach" (:307-324),
   add the lane's generated DSN to what the run hands a tagged row itself, only under
   `--service-lane witness-job`. Every other variable is still dropped, so the statement
   `statusgen/verifieradmission.go:214-216` relies on stays true.

## Verify

Rows 1 to 7 run with fake `unshare`, `initdb`, `postgres` and `pg_ctl` on PATH where a real
server is not needed; rows 8 and 9 need the real binaries and runs in the witness Job.

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneFlag$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneFlag ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. `--service-lane witness-job` without `--sandbox container-netns`, without an admission receipt, or with another value exits before any row runs; a row the lane ran carries `service-lane=witness-job` in its Result cell; mutations: accept the flag alone; drop the witness cell; each must fail the named test |
| 2 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneFailsClosed$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneFailsClosed ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. No binaries, a failed `initdb`, a failed start, a readiness timeout, the plain host lane, container-netns without `--service-lane witness-job` even when the nested `unshare` succeeds, and a refused nested `unshare` each give could-not-check; mutations: map any of them to pass or run without the lane; allow the plain host lane; infer the lane from a successful nested `unshare`; start the server without the nested namespace; each must fail the named test |
| 3 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneInjectsTaggedOnly$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneInjectsTaggedOnly ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. A tagged row receives a generated DSN in the `pgtest.Parse` shape; an untagged row in the same run receives none; a bare `service:disposable-postgres` row gets no server; on a tagged row the generated DSN replaces an inherited one and its origin is `generated`; mutations: inject for every row; start the lane on a bare tag; let the inherited DSN win; each must fail the named test |
| 4 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneTeardown$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneTeardown ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. Teardown leaves no server process and no data directory after a passing, a failing and a timed-out row; a surviving server process makes the row could-not-check and withdraws a passing verdict; mutations: skip teardown on failure or timeout; ignore survivors; each must fail the named test |
| 5 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneSerializes$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneSerializes ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. While a tagged row's server is up no other row starts; the next row starts only after teardown is confirmed; mutation: start the next row before teardown completes, and the named test must fail |
| 6 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneRedactsCredentials$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneRedactsCredentials ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. A row that echoes its DSN and both passwords leaves none of them in the captured output, the output-hash input, the witness or stderr; the fixture role is created `NOSUPERUSER`; mutations: remove one value from the redaction set; grant `SUPERUSER`; each must fail the named test |
| 7 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneAfterHelper$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneAfterHelper ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. `netnsWrapperArgv` stays the only network-namespace argv builder, and the server starts only after the helper has approved; `witness.sh` passes `--service-lane witness-job` on its brief-run command and nowhere else; mutation: start the server before the helper, and the named test must fail |
| 8 | check +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneRealServer$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneRealServer ' "$out")` | exit 0 and named PASS, run inside the witness Job image with the brief-01 binaries; fail-first: absent at the base. A tagged row's DSN connects as the fixture role; from the runner's own namespace the server's port is refused while the row runs; after teardown no `postgres` process and no data directory remain; mutation: listen on a non-loopback address, and the named test must fail |
| 9 | check +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneRequiresPassword$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneRequiresPassword ' "$out")` | exit 0 and named PASS, run inside the witness Job image with the brief-01 binaries; fail-first: absent at the base. While a tagged row's server is up, a connection as the fixture role or the bootstrap superuser with a wrong password, and one with no password, are each refused, over the Unix socket and over loopback; the row's own DSN still connects; mutation: create the cluster with `initdb`'s default client authentication, and the named test must fail |
| 10 | check:ci | `(cd statusgen && grep -q '^func TestServiceLaneFlag(' servicelane_test.go && out=$(mktemp) && trap 'rm -f "$out"' 0 && for t in TestNetnsWrapperArgvShape TestNetnsIsolationProblem TestNetnsRefusalIsCouldNotRun TestSandboxPrecheckLoopback TestSandboxWitnessRecordsMode TestSandboxFlagRefusals TestContainerNetnsReceipt TestAdmittedScrubbedInputCouldNotRun; do if ! go test -run "^$t\$" -count=1 -v . > "$out" 2>&1; then exit 1; fi; if ! grep -q -- "--- PASS: $t " "$out"; then exit 1; fi; done)` | exit 0; each existing test is run alone and prints its own named PASS; the namespace proof, the sandbox modes, the receipt and the untagged-row scrub are unchanged |
| 11 | check:ci | `(grep -q '^func TestServiceLaneFlag(' statusgen/servicelane_test.go && f=docs/streams/verifyrun-services/brief-03-disposable-postgresql-lane-in-the-witness-job.md && m=524d6f3939b635e0ee49faf1c012e3ce923d3157 && git merge-base --is-ancestor "$m" HEAD && b=f7abbd14bedf5a12d31aa4f4dac7671a0f6a026a && d=$(mktemp -d) && trap 'rm -rf "$d"' 0 && git clone --quiet --shared --no-checkout . "$d/src" && git -C "$d/src" checkout --quiet --detach "$m" && cp "$f" "$d/src/$f" && git -C "$d/src" add -- "$f" && t=$(git -C "$d/src" write-tree) && c=$(git -C "$d/src" -c user.name=replay -c user.email=replay@example.invalid commit-tree "$t" -p "$b" -m replay) && git -C "$d/src" checkout --quiet --detach "$c" && statusgen --root "$d/src" --consumers --brief verifyrun-services/03 --delivery "$c" --base "$b" > "$d/log" && grep -F 'summary: 4 corroborated, 0 disproved, 3 unchecked,' "$d/log")` | exit 0 and the printed summary `4 corroborated, 0 disproved, 3 unchecked`; fixed-here sites and follow-up references corroborate; the three out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved |
| 12 | check | `(grep -Fx 'ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427432320"' docs/streams/verifyrun-services/brief-03-disposable-postgresql-lane-in-the-witness-job.md && m=524d6f3939b635e0ee49faf1c012e3ce923d3157 && git merge-base --is-ancestor "$m" HEAD && base=$(git merge-base "$m^1" "$m^2") && d=$(mktemp -d) && d=$(cd "$d" && pwd -P) && trap 'rm -rf "$d"' 0 && git clone --quiet --shared --no-checkout . "$d/src" && git -C "$d/src" checkout --quiet --detach "$m^2" && git -C "$d/src" update-ref refs/remotes/origin/main "$m^1" && statusgen --root "$d/src" --lint --diff-base "$base" > "$d/log" 2>&1 && grep -E '^diff-lint: [0-9]+ base-side problem[(]s[)] demoted to NOTICE, 0 diff-introduced problem[(]s[)]$' "$d/log" && grep -F 'diff-lint: notice-ratchet: 0 new actionable notice(s)' "$d/log")` | exit 0 and `0 diff-introduced problem(s)` when the lint of the delivered branch is replayed |

Pre-mortem (threat model):
- The lane runs on the host container lane because the nested `unshare` happened to work.
  Row 2 catches it.
- A server outlives its row and a later row reaches it. Rows 4 and 5 catch it.
- The DSN or a password is written to a record. Row 6 catches it.
- The server listens beyond loopback. Row 8 catches it.
- The server admits a connection without the row's password. Row 9 catches it.
- The lane starts before the namespace is proved. Row 7 catches it.
- A stray non-server process left by a row reaches a later row's server. Accepted residual
  risk (design page, "Same-run readers"): same reach as today's same-uid concession.

The implementation must create the exact named tests. An empty go-test match is not a PASS.

## Evidence

<!-- Independent verifier appends one row per Verify command after implementation. -->

### Independent fail-first verifier run — 2026-12-18, claude-opus-5-5 verifier at 772b0027af4c

Context: a fresh verifier ran this, not the implementer. It ran from a home worktree detached at merged main 772b0027af4c19f42b9bb5f2458ca2ecfdb5578f. `deskdispatch --check-verifier` (desk tools v1.0.104) exited 0 before any row. It bound run 54e7c78f2704 (attestation medici-finance/assay#9172, model claude-opus-5-5, tier strong, runtime darwin-arm64). The delivery is PR medici-finance/assay#8920, delivering merge 524d6f3939b6, first parent f7abbd14bedf. All twelve rows ran in one closed container-netns admission bracket. The image was the pinned verify-runner image by digest, run with no network and a read-only root. A fresh module cache was used, with `--fail-first --delivering-commit 524d6f3939b6`. `--bracket-digest` read verdict=match. Attempt 1 (bracket 15:47:34Z to 16:41:06Z) ran alongside host-side mutation runs and is not credited. Its witness graded every row the same as attempt 2. Attempt 2, below, is the clean rerun.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneFlag$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneFlag ' "$out")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneFailsClosed$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneFailsClosed ' "$out")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000002.log |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneInjectsTaggedOnly$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneInjectsTaggedOnly ' "$out")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000003.log |
| 4 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneTeardown$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneTeardown ' "$out")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000004.log |
| 5 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneSerializes$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneSerializes ' "$out")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000005.log |
| 6 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneRedactsCredentials$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneRedactsCredentials ' "$out")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000006.log |
| 7 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneAfterHelper$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneAfterHelper ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000007.log |
| 8 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneRealServer$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneRealServer ' "$out")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000008.log |
| 9 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestServiceLaneRequiresPassword$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestServiceLaneRequiresPassword ' "$out")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000009.log |
| 10 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && for t in TestNetnsWrapperArgvShape TestNetnsIsolationProblem TestNetnsRefusalIsCouldNotRun TestSandboxPrecheckLoopback TestSandboxWitnessRecordsMode TestSandboxFlagRefusals TestContainerNetnsReceipt TestAdmittedScrubbedInputCouldNotRun; do if ! go test -run "^$t\$" -count=1 -v . > "$out" 2>&1; then exit 1; fi; if ! grep -q -- "--- PASS: $t " "$out"; then exit 1; fi; done)` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000010.log |
| 11 | `statusgen --consumers --brief verifyrun-services/03 --base $(git merge-base origin/main HEAD)` | fail exit=2 sandbox=container-netns | sha256:572c9ee4cc22 | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=2 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:d5bd2f21cc5958f9d004613b4e8622a680c9bc2368cbbaa038714eff562dde0c log=row-000011.log |
| 12 | `statusgen --root . --lint --diff-base $(git merge-base refs/remotes/origin/main HEAD)` | fail exit=1 sandbox=container-netns | sha256:7a4009066218 | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=f7abbd14bedf red rc=1 · head=772b0027af4c · delivering=524d6f3939b6 output=sha256:97a1077aa06ba117d4ec123e5642d3623ee3745ecd148d8f771c10c34d2b5e39 log=row-000012.log |
Tree-Digest: sha256:8d0d2c6ef414504c4a377828893c058a021105f4f1e02fd8e0edb86bd7cf9fdb
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9172 run=54e7c78f27040fbf49d09434879b213e607e7489de4891647a4e57fd606d12ae source=772b0027af4c19f42b9bb5f2458ca2ecfdb5578f brief=docs/streams/verifyrun-services/brief-03-disposable-postgresql-lane-in-the-witness-job.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=54e7c78f27040fbf49d09434879b213e607e7489de4891647a4e57fd606d12ae source=772b0027af4c19f42b9bb5f2458ca2ecfdb5578f tree=sha256:8d0d2c6ef414504c4a377828893c058a021105f4f1e02fd8e0edb86bd7cf9fdb witness=sha256:86240c160cd8d38781ee4c14b5d0b196ec8ce1bb5ff1a5afa87b82582796f965 opened=2026-12-18T16:47:18Z closed=2026-12-18T17:49:39Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Row accounting, as the witness grades it: 1 of 12 rows pass (row 7). Rows 1-6 and 8-12 fail. Every row is red at base f7abbd14bedf, so fail-first is owed on every row (sensitive-data: yes) and every row is fail-first red. The causes below are context only. They do not change any grade.

- Rows 1-6 fail exit=1 in this bracket. The cause is the verifier's container invocation, not the delivered code. In that invocation `statusgen verifyrun` is PID 1 and reaps no orphans. Each fake server in `statusgen/servicelane_test.go` starts a background `sleep` that is orphaned. Once killed, it stays a zombie, and the fixture's `kill -0` liveness probe (`statusgen/servicelane_test.go:100` and `:166`) still sees it. So teardown never reads as confirmed, and the tests time out and fail. A supplemental probe in the same pinned image carries no credit. It ran `go test` for TestServiceLaneFlag and TestServiceLaneTeardown as PID 1 and failed (Flag 122s, "the note does not record a confirmed teardown"). With an init as PID 1 (`docker run --init`), the same tests pass in 2.7s. The admitted row environment was replicated under a reaping PID 1, and rows 1-6 passed there too. The production probe `pg_alive` in `images/verify-runner/witness.sh` already treats a zombie as dead. The defect is in how the test fixture probes liveness and in the container invocation, not in the lane. This cause is filed as medici-finance/assay#9215.
- Row 7 passes exit=0 and is red at base.
- Rows 8 and 9 fail exit=1. The real-server tests skip with "no nested user namespace here: ... unshare failed: Operation not permitted", and a SKIP never matches the row's `--- PASS` grep. A supplemental probe in the same image under `--init` reproduces the skip. The row text says these run "inside the witness Job image with the brief-01 binaries". This bracket cannot give that sandbox. These rows need the witness Job or a Linux host lane that allows unprivileged user namespaces.
- Row 10 fails exit=1. TestNetnsRefusalIsCouldNotRun needs unprivileged `unshare --net --map-root-user`. The container refuses it, so the test skips ("SKIP (could-not-check, not a pass)") and the per-test `--- PASS` grep fails. The other seven named tests pass in the supplemental probe.
- Row 11 fails exit=2. On merged main, `git merge-base origin/main HEAD` is HEAD itself. The instrument reports COULD-NOT-CHECK because no claim is in the diff. This is the branch-relative base class, medici-finance/assay#6099. A supplemental run pinned to the delivery (`--delivery 524d6f3939b6 --base f7abbd14bedf`, no credit) exited 1: 4 corroborated, 1 DISPROVED, 2 unchecked. The DISPROVED entry is the consumers line for `statusgen/netns.go` ("read only: netnsWrapperArgv stays the only namespace argv builder"). It is tagged fixed-here, but the delivery does not touch that file. This is an authoring defect in the brief's consumers entry, and correcting it is a Verify-row amendment, filed with the row's missing delivery pin as medici-finance/assay#9422.
- Row 12 fails exit=1. The row is scoped to "pre-merge, on the implementation branch". On merged main the diff base resolves to HEAD, so diff-lint is could-not-check and the full lint runs. The full lint reports 6 acceptance-transition PROBLEMs ("origin has no single fetch URL" inside the container), and none of them name this brief. This is the forge-only acceptance-read class, medici-finance/assay#4823.

Mutation: risk-bearing rows owe mutation witnesses. Supplemental `muhar` on the host covered the listed mutations for rows 1-7 (ids 12-31). The baseline was green and the positive control was caught. 20 of 20 were caught, 0 not caught and 0 could-not-mutate. It carries no credit. Mutations 32-35 (rows 8 and 9) need a real server and did not run.

Risk-bearing values (sensitive-data: yes). They were enumerated over the delivery diff f7abbd14bedf..524d6f3939b6 in non-test code and re-read at head:
- RISK-VALUE: DERIVED — fixture role grants "LOGIN CREATEDB CREATEROLE NOSUPERUSER" @ statusgen/verifyrun.go:4144, from the D5 ruling recorded on medici-finance/assay#8271 and the brief's design fit: the row gets no superuser.
- RISK-VALUE: DERIVED — password method "scram-sha-256" @ statusgen/verifyrun.go:4147, from Task 2: no trust or peer method for the row role.
- RISK-VALUE: DERIVED — listen address 127.0.0.1 @ statusgen/verifyrun.go:4402 and the probe port from `net.Listen("tcp", "127.0.0.1:0")` @ statusgen/verifyrun.go:4613, from Task 2: loopback only, inside the run's namespace.
- RISK-VALUE: DERIVED — DSN `sslmode=disable` on 127.0.0.1 @ statusgen/verifyrun.go:4428, from Task 2 and the pgtest DSN shape: loopback-only traffic, so there is no transport to protect.
- RISK-VALUE: DERIVED — data directory mode 0700 @ statusgen/verifyrun.go:4351, from Task 2: the server refuses a group- or world-readable data directory.
- RISK-VALUE: DERIVED — lane value "witness-job" @ statusgen/verifyrun.go:4136, flag @ statusgen/verifyrun.go:2955, and its only caller @ images/verify-runner/witness.sh:436, from Task 1: the lane runs only in the witness Job.
- RISK-VALUE: NAMED, NOT DERIVED — row password length 24 random bytes @ statusgen/verifyrun.go:4603. The brief says only "random". It fails closed on a read error.
- RISK-VALUE: NAMED, NOT DERIVED — readiness wait 60s @ statusgen/verifyrun.go:4166, step wait 2m @ :4167, and WaitDelay 5s @ :4460. The brief says "bounded readiness". These are reversible ceilings, and a timeout fails the row closed.
- RISK-VALUE: NAMED, NOT DERIVED — server binary directory /usr/lib/postgresql/15/bin @ statusgen/verifyrun.go:4157 follows the brief-01 image. Account "postgres" @ :4150: the brief requires only a non-zero uid, which the root_account subtest enforces. Role names "lane_bootstrap" @ :4139 and "fixture_row" @ :4143 are labels.

Gate is human (decision medici-finance/assay#8271). A model does not sign this item off, and the brief stays implemented.

Uncovered rows, carried to the next run. Each is could-not-run for this verdict, and its witness grade stays as written:

- Rows 1-6 (commands as in the Verify table). Reason: under the verifier container's non-reaping PID 1, the service-lane fixture reads zombie children as alive, so teardown is never confirmed and the rows never reach the lane's behaviour. They can run once the fixture's liveness probe treats a zombie as dead, or once the runner launches with a reaping init (medici-finance/assay#9215).
- Rows 8 and 9 (commands as in the Verify table). Reason: the bracket denies a nested user namespace, so the real-server tests skip. They can run in the witness Job image with the brief-01 binaries, as the rows require, or in a Linux lane that allows unprivileged user namespaces.
- Row 10 (command as in the Verify table). Reason: the container refuses unprivileged `unshare --net --map-root-user`, so TestNetnsRefusalIsCouldNotRun skips. It can run in the same kind of lane as rows 8 and 9.
- Row 11 (command as in the Verify table). Reason: on merged main the merge-base is HEAD, so the instrument cannot check (medici-finance/assay#6099 class). Pinned to the delivery, the consumers entry for the read-only `statusgen/netns.go` is tagged fixed-here. It can run once the row pins the delivery and the entry is retagged, an acceptance transition (medici-finance/assay#9422).
- Row 12 (command as in the Verify table). Reason: the row is scoped pre-merge, on the implementation branch, so its definition cannot hold on merged main. The full-lint PROBLEMs are container forge-read failures that name no part of this brief (medici-finance/assay#4823 class). It needs a post-merge definition or a lane with a forge read.

**VERIFY: BLOCKED** — no acceptance obligation was checked and failed. Row 7 passes, red at base f7abbd14bedf. Rows 1-6 and 8-12 are uncovered for reasons in the verifier lane or the row definitions, and no failure traces to the delivered lane code (medici-finance/assay#8920). Blockers: medici-finance/assay#9215 (rows 1-6) and medici-finance/assay#9422 (row 11). Rows 8-10 need a user-namespace lane. Row 12 is pre-merge scoped (medici-finance/assay#4823 class).

## Review

Security review owes: the flag's refusals, every fail-closed path, the teardown and
survivor check, the serialization, and the redaction of every sink.
