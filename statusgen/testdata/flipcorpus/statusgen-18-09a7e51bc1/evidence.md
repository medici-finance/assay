<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->
### Non-implementer verifier run — 2026-10-29 — claude-opus-5-5 (strong), source 9e61aee3f8e9

Verified on merged main at source 9e61aee3f8e946198214101938c0420ca37d7f6a (delivered by PR #4539, merge commit c49e6877db03). Brief frontmatter: gate model, every risk answer no, not irreversible.

The check:ci rows 1-6, 8 and 9 ran inside the closed admission bracket: host open-bracket, then the verify-runner v1.0.65 image (linux/amd64) under docker run with network none, read-only root, all capabilities dropped and the receipt mounted read-only, then host close-bracket; the bracket digest reports verdict=match. Row 7 is classed check (it needs git history and the forge-free consumers instrument), so it ran on the host through verifyrun with only that row selected. Both witness blocks below are the tool's own bytes.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:2b7f5c595340 | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:93fd5e2962cc | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && GOWORK=off go test -count=1 -timeout 600s .` | fail exit=1 sandbox=container-netns | sha256:0e25d1bbcf30 | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:aa57cc340c0a | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:d972e8243ca7 | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:54208d57d196 | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:45a7cf09742c66449d44c13be973ed4b287736e750b4de6f320474fc5a2c821b
Container-Image: sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f
Verification-Attestation: medici-finance/assay#4836 run=15fd02d3a7a5083f2c4828d21ffa67644535b5d76c5d0b9a53922e19b3487728 source=9e61aee3f8e946198214101938c0420ca37d7f6a brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=15fd02d3a7a5083f2c4828d21ffa67644535b5d76c5d0b9a53922e19b3487728 source=9e61aee3f8e946198214101938c0420ca37d7f6a tree=sha256:45a7cf09742c66449d44c13be973ed4b287736e750b4de6f320474fc5a2c821b witness=sha256:8a67081672870e0cc86f11a13dd48fb798e2c8ad54dc1f3168f3c4c4eb14fb51 opened=2026-10-29T17:51:18Z closed=2026-10-29T18:07:27Z before=receipt after=check-verifier

#### Host witness (row 7)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --base "$(git merge-base refs/remotes/origin/main HEAD)" > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved' "${TMPDIR:-/tmp}/sg18-r7.out"` | fail exit=2 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4836 run=15fd02d3a7a5083f2c4828d21ffa67644535b5d76c5d0b9a53922e19b3487728 source=9e61aee3f8e946198214101938c0420ca37d7f6a brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2, 3, 5, 6, 8 and 9 pass inside the container lane (7 of 9).
- Row 4 is could-not-run in this environment: no test failed. The container run of the package suite stopped at the row's own 600s budget (`panic: test timed out after 10m0s`, no failing test reported; the tests still running at the deadline were unrelated to this brief). Two separate causes stand in the way, neither in this brief's delivery: (a) the host was under heavy load from other verifier containers (load average 37-58 on 16 cores), and the emulated linux/amd64 package suite needs well over 600s like that; (b) since this brief merged, the package also contains the witness skew tests TestWitnessSkewOldReader and TestWitnessV1Unchanged (statusgen/36). They fail by design when SG_OLD_BIN is unset, and CI sets it through statusgen/fetch-baseline.sh before go test. Row 4's literal command does not provide it. So at the current source, row 4 as written cannot exit 0 outside CI on any host.
- Row 7 exits 2 on merged main. That is the consumers instrument's COULD-NOT-CHECK: once merged, the merge-base of main and HEAD is HEAD itself, so the diff is empty and the brief is "not in the diff". Nothing was disproved. The row is pinned to the pre-merge form and cannot pass on merged main.

#### Supplemental host observations — no acceptance credit

All of these were recorded on 2026-10-29 by the same verifier session that produced the witnesses above, at the same source unless a different commit is named.

- Row 4 diagnosis: the full package suite on the darwin-arm64 host, with the budget raised to 40m, finished in 845.8s. 2959 top-level tests passed and exactly two failed: TestWitnessSkewOldReader and TestWitnessV1Unchanged, both reporting "SG_OLD_BIN is unset". Then statusgen/fetch-baseline.sh fetched the v1.0.52 baseline and checked it against that release's checksums.txt (sha256 01aed27b2b90…). With SG_OLD_BIN pointing at it, both tests pass (`--- PASS: TestWitnessSkewOldReader`, `--- PASS: TestWitnessV1Unchanged`, ok 5.254s). Every test in the package therefore passes once CI's precondition is supplied. The only remaining gap is the 600s budget under this host's load.
- Row 7 post-merge replay, following the instrument's own recipe for a merge commit (check out M^2 and use its own merge-base). It used a scratch clone at PR head b7668886e24f, with refs/remotes/origin/main set to f2e232039c99 (the merge's first parent), so the merge-base resolves to the PR base 8663d6ae0579. Row 7's exact command was run there and exited 0: 4 corroborated, 0 disproved, 2 unchecked as out of scope (two files outside this brief's claims), 0 briefs claiming nothing.
- Row 2 discrimination (mutations in a scratch clone at the source, reverted afterwards): removing the appended notice gives exit 1, "got 0 mismatch notices, want 3". Dropping the placeholder-gate condition gives exit 1, "got 6 … want 3". Dropping the done-status condition gives exit 1, "got 4 … want 3". The test pins each of the three conditions independently.

#### Risk-bearing values

Enumerated over the delivery diff 8663d6ae0579..b7668886e24f (7 paths). The literals that decide behaviour: the derived-gate comparison == "human" (statusgen/scanissues.go:499), the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:501), the notice text (statusgen/scanissues.go:508), the placeholder key repo + "#" + issue number (statusgen/scanissues.go:439 and :497), the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md:207-211), the regenerated cursor manifest digest for intake-desk (.cursor/assay-managed.json:24), and the test's want-count 3 (statusgen/scanissues_test.go:2069). No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the three gate and status conditions.

RISK-VALUE: "human" / "model" (statusgen/scanissues.go:499, :501) — derived: derivePlaceholderGate returns only these two values (statusgen/placeholder.go:169-176), and Task 2 names the mismatch as derived human against a file reading model. Row 2's mutations show the test fails when the gate condition is dropped.
RISK-VALUE: "done" (statusgen/scanissues.go:501) — derived: done is the retired-placeholder status the brief excludes from the notice. Row 2's mutation shows the test fails (4 notices, not 3) when the condition is dropped.
RISK-VALUE: placeholder key repo + "#" + number (statusgen/scanissues.go:439, :497) — derived: the key includes the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers the second-repository case.

**VERIFY: BLOCKED** — 7 of 9 rows pass at source 9e61aee3f8e9. Row 4 is could-not-run here (600s budget exceeded under host load, plus the SG_OLD_BIN precondition added after delivery that only CI supplies; with it supplied, every package test passes). Row 7 is COULD-NOT-CHECK on merged main (pre-merge-pinned row, exit 2; the post-merge replay corroborates 4 of 4 with 0 disproved). No obligation was observed to fail.
### Non-implementer verifier run — 2026-10-30 — claude-opus-5-5 (strong), source 40925e8233c8

Re-verified on merged main at source 40925e8233c8a63d70682e77ca333e665f1f955e (delivery unchanged: PR #4539, merge commit c49e6877db03; no file of the delivery changed between the earlier run's source 9e61aee3f8e9 and this one). Brief frontmatter: gate model, every risk answer no, not irreversible.

The check:ci rows 1-6, 8 and 9 ran inside the closed admission bracket: host open-bracket, then the verify-runner v1.0.66 image (native linux/arm64) under docker run with network none, read-only root, all capabilities dropped, the home and its git directory mounted read-only and the receipt mounted read-only, then host close-bracket; the bracket digest reports verdict=match. Row 7 is classed check (it needs git history and the forge-free consumers instrument), so it ran on the host through verifyrun with only that row selected. Both witness blocks below are the tool's own bytes.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:ba918aab06aa | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:500917e72f25 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && GOWORK=off go test -count=1 -timeout 600s .` | fail exit=1 sandbox=container-netns | sha256:a9a57494acb4 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:aa57cc340c0a | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:54208d57d196 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465
Container-Image: sha256:097db7d3e20415bc7a2c524250e2ad89158ed93a31a7d8cd861e6cd38fc3b3b4
Verification-Attestation: medici-finance/assay#4945 run=affdbf44e1214494bd29966c8dffca23f238bc81c241b6437c275ff5195aae48 source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=affdbf44e1214494bd29966c8dffca23f238bc81c241b6437c275ff5195aae48 source=40925e8233c8a63d70682e77ca333e665f1f955e tree=sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465 witness=sha256:d32a6595cf6ddcc83012653ef25e9d8541ff6bfc941b311338647ecad281b0be opened=2026-10-30T01:32:09Z closed=2026-10-30T01:39:00Z before=receipt after=check-verifier

#### Host witness (row 7)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --base "$(git merge-base refs/remotes/origin/main HEAD)" > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved' "${TMPDIR:-/tmp}/sg18-r7.out"` | fail exit=1 | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4945 run=affdbf44e1214494bd29966c8dffca23f238bc81c241b6437c275ff5195aae48 source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2, 3, 5, 6, 8 and 9 pass inside the container lane (7 of 9).
- Row 4 is could-not-run as written (its witness Result is fail exit=1; for the verdict it counts as could-not-run): no test of this brief and no scan test failed. The suite finished well inside the row's 600s budget on the native arm64 image, so the earlier run's timeout cause is gone. Exactly two tests failed, TestWitnessSkewOldReader and TestWitnessV1Unchanged (statusgen/36), each reporting "SG_OLD_BIN is unset". Under the ruling on medici-finance/assay#4459 these tests fail by design unless SG_OLD_BIN names the v1.0.52 baseline binary. CI exports it through statusgen/fetch-baseline.sh before go test, and row 4's literal command does not provide it. At this source the row as written cannot exit 0 outside CI on any host. That is a check-definition gap, not a delivery fault.
- Row 7 is could-not-check on merged main (its witness Result is fail exit=1; for the verdict it counts as could-not-run): the instrument disproved nothing. The row is pinned to the pre-merge form. On merged main the merge-base of main and HEAD is HEAD itself. With this Evidence edit uncommitted in the home, the instrument also reads the brief from the working tree and reports "0 corroborated, 0 disproved, 6 unchecked", every entry "unchanged since the merge-base", so the final grep fails (exit 1). The earlier run, which had no uncommitted edit, got exit 2. Either way the row's own Expect says it does not pass on merged main.

#### Supplemental observations — no acceptance credit

All of these were recorded on 2026-10-30 by the same verifier session that produced the witnesses above.

- **Row 4** (2026-10-30): row 4's exact command, unbracketed, in the same v1.0.66 arm64 image with network none and the home mounted read-only — expected exit 0; observed exit 1 after 304s. go test reported "FAIL ... statusgen 273.518s". The only failures were TestWitnessSkewOldReader and TestWitnessV1Unchanged, both "SG_OLD_BIN is unset".
- **Row 4** (2026-10-30): the same command and container, with SG_OLD_BIN set to a v1.0.52 baseline built from the v1.0.52 tag commit 2718fc978b74 for linux/arm64. This follows the build steps of fetch-baseline.sh's from-source mode, because v1.0.52 ships no linux-arm64 release asset. Expected exit 0; observed exit 0, "ok github.com/medici-finance/assay/statusgen 224.721s". Every test in the package passes once CI's precondition is supplied.
- **Row 7** (2026-10-30): row 7's exact command, run post-merge by the instrument's own recipe for a merge commit (check out M^2, use its own merge-base). It ran in a scratch clone at PR head b7668886e24f, with that clone's refs/remotes/origin/main set to f2e232039c99 (the merge's first parent), so the merge-base resolves to the PR base 8663d6ae0579. Expected exit 0 with "summary: 4 corroborated, 0 disproved". Observed exit 0, "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The two unchecked entries are the out-of-scope routings.
- **Row 2** (2026-10-30): discrimination check. Mutations were made in a scratch clone at source 40925e8233c8 and reverted afterwards, running the row's test selector. Expected each mutation to turn the row red. Observed: replacing the appended notice with a no-op gives exit 1, "got 0 mismatch notices, want 3". Dropping the placeholder-gate condition gives exit 1, "got 6 mismatch notices, want 3". Dropping the done-status condition gives exit 1, "got 4 mismatch notices, want 3". The test pins each of the three conditions independently.

#### Risk-bearing values

Enumerated over the delivery diff 8663d6ae0579..b7668886e24f (7 paths), re-read at this source. None of these lines changed since the earlier run. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:499);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:501);
- the notice text (statusgen/scanissues.go:508);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:439 and :497);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md:207-211);
- the regenerated cursor manifest digest for intake-desk, b7e2d1b2e86b… (.cursor/assay-managed.json:24);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the three gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:499, :501 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:169-176), and Task 2 defines the mismatch as a derived human against a file that reads model. The notice can therefore only ask for a stricter gate. The row 2 mutation shows the test fails when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:501 — done is the retired-placeholder status that Task 2 excludes from the notice. The row 2 mutation shows the test fails (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:439, :497 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: BLOCKED** — 7 of 9 rows pass at source 40925e8233c8. Row 4 is could-not-run as written: the only failing tests are the two statusgen/36 skew tests, which need the SG_OLD_BIN precondition that only CI supplies. With it supplied, every package test passes, well inside the 600s budget. Row 7 is could-not-check on merged main: the row is pinned pre-merge, and the post-merge replay corroborates 4 of 4 with 0 disproved. No obligation was observed to fail.
### Non-implementer verifier run — 2026-11-10 — claude-opus-5-5 (strong), source 612750a12406

Verified on merged main at source 612750a12406f19a96a83e6ea7687d794f772f9f. The delivery is PR #4539, merge commit c49e6877db03, first parent f2e232039c99. Since that merge, the delivered lines in statusgen/scanissues.go are unchanged; the only edits to that file wrap two forge CLI calls in ghGuard, and the intake-desk skill gained one unrelated boot note above the scored-triage section. Brief frontmatter: gate model, every risk answer no, not irreversible. The Verify table re-derives to 9 rows, all from-base, 0 author-added.

The check:ci rows 1-6, 8 and 9 ran inside the closed admission bracket. The host ran open-bracket with a fresh module cache. The verify-runner v1.0.81 image (native linux/arm64, pinned by the release digest) then ran under docker with network none, a read-only root, all capabilities dropped and no-new-privileges. The home, its git directory, the module cache and the receipt were all mounted read-only. The host then ran close-bracket, and the bracket digest reports verdict=match. The witness block below is the tool's own bytes.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:87d1ffd4b36d | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:54208d57d196 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6008 run=4e5e101cf7f84c8960f67daa26c80edd3ba25d9d93e2894d7343a8ad6a77493b source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4e5e101cf7f84c8960f67daa26c80edd3ba25d9d93e2894d7343a8ad6a77493b source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:780aa738f5b97672d3f24a58b9c5f07d397dec7cd1b5ad15f95915559cb02817 opened=2026-11-10T08:32:36Z closed=2026-11-10T08:33:16Z before=receipt after=check-verifier

#### Host-lane witness (row 7, class check)

Row 7 reads git history and builds the consumers instrument, so it ran on the host as `statusgen verifyrun --rows 7` in the home. The tool appended the block below; it is copied here byte for byte, and the in-home append was then restored.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6008 run=4e5e101cf7f84c8960f67daa26c80edd3ba25d9d93e2894d7343a8ad6a77493b source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong


#### Row accounting

- Rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the container lane, and row 7 passes in the host lane: 9 of 9. Row 4 is the re-derived selector form. It ran all four selector groups, including both tests this brief adds, and it is no longer the whole-package run that failed before on the statusgen/36 baseline precondition.
- Row 7's consumers summary matched the expected line: 4 corroborated, 0 disproved, 2 unchecked, 0 briefs claiming nothing.
- An earlier host launch of row 7 that passed --witness was refused by verifyrun as a usage error, before any row ran, because v1.0.81 accepts --witness only with the container bracket. It ran no row and is not an attempt.
- The admission check passes after the Evidence draft, and the home is clean.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:499);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:501);
- the notice text (statusgen/scanissues.go:508);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:439 and :497);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md:209-213; they moved down two lines because of the unrelated boot note);
- the cursor manifest digest for the intake-desk skill, now 9103e830c765… (.cursor/assay-managed.json:25; regenerated since delivery, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:499, :501 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:166-177), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:501 — done is the retired-placeholder status that Task 2 excludes from the notice. Row 2's fixture holds both the root and the archive retired cases.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:439, :497 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: VERIFIED** — 9 of 9 rows pass at source 612750a12406 (rows 1-6, 8 and 9 in the closed container bracket, row 7 on the host). Gate model, every risk answer no, fail-first owed on no row.
**VERIFY: PASS** — correction to the 2026-11-10 verdict line above: its marker read VERIFIED, which is not in the verdict vocabulary; the verdict is PASS, 9 of 9 rows at source 612750a12406. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.
### Non-implementer verifier run — 2026-11-13 — claude-opus-5-5 (strong), source f9c836b11e51

Verified on merged main at source f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e in the dispatched detached home (attestation medici-finance/assay#6386, claude-opus-5-5, tier strong). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99. Brief frontmatter: gate model, every risk answer no, not irreversible. Since the 2026-11-10 run at 612750a12406, statusgen/scanissues.go gained the scan-stream README opener (an unrelated fix) and the intake-desk skill reworded one credential sentence outside the scored-triage section. The delivered comparison and notice lines are byte-identical; they moved from lines 499-508 to 556-565.

One attempt under one admission (run 2da1a056584905f1), in two lanes whose `--rows` selections are disjoint and together cover all 9 rows:

- Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 05:13:32Z to 05:13:39Z. It used the installed statusgen v1.0.83 as `statusgen verifyrun --rows 7 --dry-run`, under a minimal PATH (the desk tools, git, go and jq only), offline (GOPROXY=off, GOTOOLCHAIN=local), with KUBECONFIG pointed at the null device and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.
- The check:ci rows (1-6, 8 and 9) ran in the released verify-runner v1.0.83 image (linux/arm64, native; statusgen v1.0.83, go1.27.3, git 2.56.0), pinned by digest, inside an admission bracket opened and closed on the host, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 05:12:26Z and closed at 05:13:04Z, and `--bracket-digest` reports verdict=match.

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6386 run=2da1a056584905f185fccbb0a2a56104111edfc2dd96b8fb1921779b99ee7c0a source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:cbdde98c4454 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:ad62f7f21902 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6386 run=2da1a056584905f185fccbb0a2a56104111edfc2dd96b8fb1921779b99ee7c0a source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=2da1a056584905f185fccbb0a2a56104111edfc2dd96b8fb1921779b99ee7c0a source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:f64bc739ee2a1882419571af53cddb225a1e767b5ecf63c60a2507c2b4536723 opened=2026-11-13T05:12:26Z closed=2026-11-13T05:13:04Z before=receipt after=check-verifier

#### Row accounting

- Rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the container bracket, and row 7 passes in the host lane: 9 of 9 required rows, none unrun.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7's consumers output reads "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The four fixed-here entries are corroborated, and the two out-of-scope entries (the scanloop lane and the same-repo transcriber) are unchecked by design.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the home was clean after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-13 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (05:14:11Z-05:14:34Z, darwin-arm64 host, minimal PATH, GOPROXY=off). Each mutation was made in a copy extracted with git archive outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test exits 1: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it exits 1: "got 6 mismatch notices, want 3". The extra three are the stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it exits 1: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md:209-213);
- the cursor manifest digest for the intake-desk skill, now 8c981ff91fb7… (.cursor/assay-managed.json:25; it has been regenerated since the delivery, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:166-177), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: PASS** — 9 of 9 rows pass at source f9c836b11e51 (rows 1-6, 8 and 9 in the closed container bracket, row 7 in the host lane). Gate model, every risk answer no. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.
### Non-implementer verifier run — 2026-11-13 (second) — claude-opus-5-5 (strong), source a49aa8cb6a2d

Verified on merged main at source a49aa8cb6a2da82207cde13b8c935e652ce29662 in the dispatched detached home (attestation medici-finance/assay#6426, claude-opus-5-5, tier strong). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99. Brief frontmatter: gate model, every risk answer no, not irreversible. This pass re-runs the whole table because a changelog input changed after the earlier 2026-11-13 run at f9c836b11e51. Between the two sources, statusgen/ is unchanged. The intake-desk skill and its Cursor twin gained a scan-worktree paragraph outside the scored-triage section, and the Cursor manifest digest for that skill moved with it. Two changelog fragments were added for other work. The delivered comparison and notice lines are byte-identical at statusgen/scanissues.go:556-565.

One attempt under one admission (run ae433ad561e4f593), from 14:59:31Z to 15:01:12Z, in two lanes whose `--rows` selections are disjoint and together cover all 9 rows:

- The check:ci rows (1-6, 8 and 9) ran in the released verify-runner v1.0.83 image (linux/arm64, native), pinned by digest, inside an admission bracket opened and closed on the host, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 14:59:51Z and closed at 15:00:49Z from inside the home, and `--bracket-digest` reports verdict=match. No row here runs muhar, so the read-only home did not affect any row.
- Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 15:01:02Z to 15:01:12Z. It used the installed statusgen v1.0.83 as `statusgen verifyrun --rows 7 --dry-run`, under a minimal PATH (the desk tools, git, go and jq only), offline (GOPROXY=off, GOTOOLCHAIN=local), with KUBECONFIG pointed at the null device and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.
- At 14:59:16Z, before the attempt, one open-bracket call was refused with no receipt written because the module-cache directory it named already held an earlier run's files. It ran no row and is not an attempt. The bracket was then opened against a new, empty directory.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:b96ca73acc77 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:ad62f7f21902 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:1d0ccbb1d9817abf4e359c1968c41661ab5805a0a80b15fd2950aa3a2fcc7ebe
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6426 run=ae433ad561e4f593b3272be2e09f92aa25cc9a650aba5a824aefeb82b86a7b3e source=a49aa8cb6a2da82207cde13b8c935e652ce29662 brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ae433ad561e4f593b3272be2e09f92aa25cc9a650aba5a824aefeb82b86a7b3e source=a49aa8cb6a2da82207cde13b8c935e652ce29662 tree=sha256:1d0ccbb1d9817abf4e359c1968c41661ab5805a0a80b15fd2950aa3a2fcc7ebe witness=sha256:685fc182ccc072c0dd12f01eb1ff59bffeb3243d945ba6d33ab73aa7b5c7d8dd opened=2026-11-13T14:59:51Z closed=2026-11-13T15:00:49Z before=receipt after=check-verifier

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6426 run=ae433ad561e4f593b3272be2e09f92aa25cc9a650aba5a824aefeb82b86a7b3e source=a49aa8cb6a2da82207cde13b8c935e652ce29662 brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the container bracket, and row 7 passes in the host lane: 9 of 9 required rows, none unrun.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7's consumers output reads "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The four fixed-here entries are corroborated, and the two out-of-scope entries (the scanloop lane and the same-repo transcriber) are unchecked by design.
- Row 9 passes against the regenerated Cursor twin, so the new manifest digest for the intake-desk skill matches its content.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the home was clean after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-13 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (15:01:31Z-15:02:04Z, darwin-arm64 host, minimal PATH, GOPROXY=off). Each mutation was made in a copy extracted with git archive outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test exits 1: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it exits 1: "got 6 mismatch notices, want 3". The extra three are the stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it exits 1: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md, the bullet at lines 203-213);
- the Cursor manifest digest for the intake-desk skill, now 9254913d5dfc… (.cursor/assay-managed.json:25; regenerated since the earlier run, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:166-177), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: PASS** — 9 of 9 rows pass at source a49aa8cb6a2d (rows 1-6, 8 and 9 in the closed container bracket, row 7 in the host lane). Gate model, every risk answer no. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.

### Non-implementer verifier run — 2026-11-14 — claude-opus-5-5 (strong), source 876ca4bca37c

Verified on merged main at source 876ca4bca37c465d80158bc8c11a5f9346736ef0 in the dispatched detached home (attestation medici-finance/assay#6486, claude-opus-5-5, tier strong). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99. Brief frontmatter: gate model, every risk answer no, not irreversible. This pass re-runs the whole table because the Cursor manifest and the tool pin changed after the 2026-11-13 run at a49aa8cb6a2d. Between the two sources, statusgen/, tools/skillslint/ and the intake-desk skill are byte-identical. In the Cursor manifest the version field moved and the digests of two other Cursor files changed; the intake-desk entry is unchanged. Under tools/desk/, deskdispatch, scanloop and some deskkit and cellctl tests changed; row 9 builds deskinstall from that module.

One attempt under one admission (run 1b21c60fe3da97db), from 06:15:22Z to 06:26:09Z, in two lanes whose `--rows` selections are disjoint and together cover all 9 rows:

- The check:ci rows (1-6, 8 and 9) ran in the released verify-runner v1.0.84 image (linux/arm64, native), pinned by digest, inside an admission bracket opened and closed on the host, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 06:24:52Z and closed at 06:25:31Z from inside the home, and `--bracket-digest` reports verdict=match. No row here runs muhar, so the read-only home did not affect any row.
- Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 06:25:58Z to 06:26:09Z. It used the installed statusgen v1.0.84 as `statusgen verifyrun --rows 7 --dry-run`, under a minimal PATH (the desk tools, git, go and jq, plus the system directories), offline (GOPROXY=off, GOTOOLCHAIN=local, the bracket's module cache), with KUBECONFIG pointed at the null device and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:8327769aa4e8 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:ad62f7f21902 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0
Container-Image: sha256:a0d6bbd15f1e1891bca9429673015f8e8ce85fc63cd561fe9cf7303f2ef3f279
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6486 run=1b21c60fe3da97db31de34dc846eff2cc7e462c1f31c0973f585dbd26cbb6196 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1b21c60fe3da97db31de34dc846eff2cc7e462c1f31c0973f585dbd26cbb6196 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 tree=sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0 witness=sha256:5182e5bfad0e839d67b5139dfded5935eb6fa1e18747eb7e0c5619db5ae63a0f opened=2026-11-14T06:24:52Z closed=2026-11-14T06:25:31Z before=receipt after=check-verifier

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6486 run=1b21c60fe3da97db31de34dc846eff2cc7e462c1f31c0973f585dbd26cbb6196 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the container bracket, and row 7 passes in the host lane: 9 of 9 required rows, none unrun.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7's consumers output reads "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The four fixed-here entries are corroborated, and the two out-of-scope entries (the scanloop lane and the same-repo transcriber) are unchecked by design.
- Row 9 passes at this source, so the regenerated Cursor twin and its manifest still match the bundle after the manifest change.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the home was clean after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-14 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (06:28:00Z-06:28:27Z, darwin-arm64 host, minimal PATH, GOPROXY=off). Each mutation was made in a copy extracted with git archive outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test exits 1: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it exits 1: "got 6 mismatch notices, want 3". The extra three are the stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it exits 1: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.
- **Repository lint** (`statusgen --root . --lint`, host, v1.0.84): exit 1 on three PROBLEMs, all on other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54: "could-not-check human authority: --acceptance-forge is required"). None names this brief. This is the repo-wide hold tracked at medici-finance/assay#4823.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md, the bullet at lines 203-213);
- the Cursor manifest digest for the intake-desk skill, 9254913d5dfc… (.cursor/assay-managed.json:25; unchanged since the earlier run, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:166-177), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: PASS** — 9 of 9 rows pass at source 876ca4bca37c (rows 1-6, 8 and 9 in the closed container bracket, row 7 in the host lane). Gate model, every risk answer no. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.

### Non-implementer verifier run — 2026-11-25 — claude-opus-5-5 (strong), source 77ff0f2222a2

Verified on merged main at source 77ff0f2222a28df926c38ad30fea4a368173712e in the dispatched detached home (attestation medici-finance/assay#7728, claude-opus-5-5, tier strong). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99; both are in this checkout's full history. Brief frontmatter: gate model, every risk answer no, not irreversible. This pass re-runs the whole table at a later source than the 2026-11-14 run at 876ca4bca37c. Between the two sources the delivered comparison and notice lines are byte-identical at statusgen/scanissues.go:556-565. Around them, runScanIssues now delegates to a new runScanIssuesWith, whose dry-run and write exits pass through a new finishPublish step (row 3 drives that entrypoint), and statusgen/placeholder.go gained a HandoffOpened field and a single-listing placeholderFilePaths. The intake-desk skill and its Cursor twin were rewritten outside the scored-triage bullet, and the Cursor manifest digest for that skill moved with them. tools/skillslint and tools/desk also changed; rows 6 and 9 build from them.

Two attempts under one admission (run 55b63484795c4f69), in two lanes whose `--rows` selections are disjoint and together cover all 9 rows. The host lane ran first and the container bracket last:

- Attempt 1. Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 06:35:24Z to 06:35:31Z. It used the installed statusgen v1.0.94 as `statusgen verifyrun --rows 7`, which appended the table below to this section itself. It ran under the declared verifier Git environment, offline (GOPROXY=off, GOTOOLCHAIN=local), with KUBECONFIG pointed at the null device. The table and attestation line are the tool's bytes, unchanged.
- Attempt 2. The check:ci rows (1-6, 8 and 9) ran from 06:36:20Z to 06:37:07Z in the released verify-runner v1.0.94 image, referenced by digest only (linux/arm64, native, no platform override), inside an admission bracket opened and closed on the host from inside the home, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 06:36:15Z and closed at 06:37:15Z, and `--bracket-digest` reports verdict=match.

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7728 run=55b63484795c4f699ce69034f0ce0711fcd02ef7b91f3f268dfd4587fc1354ae source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:c7ca7a1a91b6 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:6bb20d956bb4 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:826f3ddbdf2aa42df644af933918643f7ea76cae2e5f0043436155dc4bfd4a67
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7728 run=55b63484795c4f699ce69034f0ce0711fcd02ef7b91f3f268dfd4587fc1354ae source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=55b63484795c4f699ce69034f0ce0711fcd02ef7b91f3f268dfd4587fc1354ae source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:826f3ddbdf2aa42df644af933918643f7ea76cae2e5f0043436155dc4bfd4a67 witness=sha256:9ee8e88177a0ad551394b8ea974580ecd868342f571283f534932e5d250647cc opened=2026-11-25T06:36:15Z closed=2026-11-25T06:37:15Z before=receipt after=check-verifier

#### Row accounting

- Row 7 passes in the host lane (attempt 1), and rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the closed container bracket (attempt 2): 9 of 9 required rows, none unrun.
- Row 3 passes through the `--scan-issues` entrypoint as it now stands, with the publication step in the exit path: exit 0, one notice line, the placeholder bytes and the stream listing unchanged, with and without `--dry-run`.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7 asserts the consumers output line "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing", pinned to the delivery merge and its first parent. The four fixed-here entries are corroborated, and the two out-of-scope entries (the scanloop lane and the same-repo transcriber) are unchecked by design.
- Row 9 passes at this source, so the Cursor twin and its manifest digest match the bundle after the intake-desk skill rewrite.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the open and close steps re-admitted the same run. The home held only this Evidence edit after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-25 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (06:37:54Z-06:38:27Z, darwin-arm64 host, GOPROXY=off, GOTOOLCHAIN=local). Each mutation was made in a copy of statusgen and its five local replace modules, extracted with git archive at this source outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test exits 1: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it exits 1: "got 6 mismatch notices, want 3". The extra three are the two stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it exits 1: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the label set riskGateLabels = {"funds", "security", "risk:high"} that derivePlaceholderGate reads (statusgen/placeholder.go:93, from statusgen/17; this brief calls it unchanged);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md, the bullet at lines 203-213);
- the Cursor manifest digest for the intake-desk skill, now 24430fdb260e… (.cursor/assay-managed.json:31; it moved with the skill rewrite since the earlier run, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:167-178), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: PASS** — 9 of 9 rows pass at source 77ff0f2222a2 (row 7 in the host lane, rows 1-6, 8 and 9 in the closed container bracket). Gate model, every risk answer no.

### Non-implementer verifier run — 2026-12-03 — claude-opus-5-5 (tier any), source 3cc6967ba3da

Verified on merged main at source 3cc6967ba3daa2abefce10f94aa99440555a42cb in the dispatched detached home (attestation medici-finance/assay#8238, claude-opus-5-5, tier any). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99; both are in this checkout's full history. Brief frontmatter: gate model, every risk answer no, not irreversible. No row is tagged risk-bearing, live, mutating or end-to-end, so no fail-first base run is owed. This pass re-runs the whole table at a later source than the 2026-11-25 run at 77ff0f2222a2. Between the two sources the delivered files (statusgen/scanissues.go, statusgen/placeholder.go, statusgen/scanissues_test.go, the intake-desk skill) are unchanged, and the Cursor manifest digest for the intake-desk skill is unchanged; statusgen/main.go, tools/desk and tools/skillslint changed elsewhere, and rows 3, 6 and 9 build from them.

Four attempts under one admission (run 58ffe09f91fc88ea). Each lane ran twice, and only the last pair of witnesses is shown here. The `--rows` selections of the two lanes are disjoint and together cover all 9 rows. The host lane ran before the container bracket each time:

- Attempts 1 and 2 are discarded as superseded. Attempt 1 was row 7 on the host (09:08:32Z-09:08:48Z) and attempt 2 was a container bracket for the other eight rows (opened 09:09:29Z, closed 09:11:05Z, `--bracket-digest` verdict=match). Every row passed. The host run's isolated HOME had no roster file, though, so its Runner cell carried the App identity with no on-behalf-of principal, and the lint flags that. Both witnesses were re-run in order rather than edited by hand: the host cell must not be restamped, and the container bracket has to stay the last attempt.
- Attempt 3. Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 09:16:06Z to 09:16:15Z, through the pinned statusgen v1.0.97 release binary as `statusgen verifyrun --rows 7`, which appended the table below to this section itself. It ran under the declared verifier Git environment, offline (GOPROXY=off, GOTOOLCHAIN=local), with a fresh HOME holding only a roster copy, Go caches outside the home, no forge credential in the row environment, and KUBECONFIG pointed at the null device. The table and attestation line are the tool's bytes, unchanged.
- Attempt 4. The check:ci rows (1-6, 8 and 9) ran from 09:16:55Z to 09:17:58Z in the released verify-runner v1.0.97 image, referenced by digest only (linux/arm64, native, no platform override), inside an admission bracket opened and closed on the host from inside the home, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache and a roster copy outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges, a non-root uid and a private writable /tmp for HOME and GOCACHE. The home, its repository's git directory, the module cache, the roster copy and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 09:16:51Z and closed at 09:18:07Z, and `--bracket-digest` reports verdict=match.

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8238 run=58ffe09f91fc88eaedbad0a53e453395bafed767991152aedc1cc0491268131e source=3cc6967ba3daa2abefce10f94aa99440555a42cb brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=any

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:82675ba89442 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:c01df4372c85 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:e9d03f72fe29c21e782168ae2f64ed2f25d2581f3f5951eed6db9d9b3ebc8e6c
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8238 run=58ffe09f91fc88eaedbad0a53e453395bafed767991152aedc1cc0491268131e source=3cc6967ba3daa2abefce10f94aa99440555a42cb brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=any
Admission-Bracket: run=58ffe09f91fc88eaedbad0a53e453395bafed767991152aedc1cc0491268131e source=3cc6967ba3daa2abefce10f94aa99440555a42cb tree=sha256:e9d03f72fe29c21e782168ae2f64ed2f25d2581f3f5951eed6db9d9b3ebc8e6c witness=sha256:43972ff86e368464aeedf4edb239863e7aa1b3821c248bcd58419dc13b6d97ad opened=2026-12-03T09:16:51Z closed=2026-12-03T09:18:07Z before=receipt after=check-verifier

#### Row accounting

- Row 7 passes in the host lane (attempt 3), and rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the closed container bracket (attempt 4): 9 of 9 required rows, none unrun. The superseded attempts 1 and 2 gave the same results.
- Row 2 passes: through planScan, the three mismatching placeholders each get exactly one notice with the pinned text and the nine others get none, on the first and on a second pass.
- Row 3 passes through the `--scan-issues` entrypoint with and without `--dry-run`: exit 0, one notice line, the placeholder bytes and the stream listing unchanged.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7 asserts the consumers output line "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing", pinned to the delivery merge and its first parent.
- Row 9 passes at this source, so the Cursor twin and its manifest digest still match the bundle.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the open and close steps of both brackets re-admitted the same run. The home held only this Evidence edit after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-12-03 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (09:11:30Z-09:12:03Z, darwin-arm64 host, GOPROXY=off, GOTOOLCHAIN=local, fresh HOME). Each mutation was made in a copy of statusgen and its five local replace modules, extracted with git archive at this source outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test fails: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it fails: "got 6 mismatch notices, want 3". The extra three are the two stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it fails: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99, and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the label set riskGateLabels = {"funds", "security", "risk:high"} that derivePlaceholderGate reads (statusgen/placeholder.go:93, from statusgen/17; this brief calls it unchanged);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md, the bullet at lines 203-213);
- the Cursor manifest digest for the intake-desk skill, 24430fdb260e… (.cursor/assay-managed.json:31; row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:167-179), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case, and the gate-dropped mutation shows that case is otherwise reported.

**VERIFY: PASS** — 9 of 9 rows pass at source 3cc6967ba3da (row 7 in the host lane, rows 1-6, 8 and 9 in the closed container bracket). Gate model, every risk answer no.
