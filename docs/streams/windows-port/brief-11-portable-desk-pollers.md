---
brief: assay:assay:windows-port:11
title: Portable desk-role pollers — inbound + PR monitors and the tick emitter as Go verbs; scanloop arms a binary, not /bin/bash
why: >-
  A native-Windows adopter who installs the pinned release and opens a desk role has no inbound
  surface: the intake desk's monitor is a 362-line bash script that scanloop arms by executing a
  hard-coded `/bin/bash`, the review desk's PR monitor is its 374-line twin armed the same way
  through the harness Monitor tool, and every role's tick summary is a bash emitter that shells
  to make and sed. Briefs 00–05 made the binaries run on Windows; these three scripts are the
  glue that still does not, and the portability audit (brief 02) listed only one of them, for its
  /tmp literal. This brief ports the three to Go verbs the release already ships, keeps the bash
  scripts as the parity oracle until the verbs prove identical, and makes scanloop arm the verb.
wave: 4
depends: ["windows-port/00", "windows-port/01"]
unblocks: ["windows-port/14"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [1435]
schema: brief-v2
authored: 2026-09-21 by the-desk (Bob) — windows-port authoring session, driver ask 2026-09-21 ("create the windows-port/11 brief; what other things do we need for the windows port? I hate these 1-by-1's")
sources:
  - "medici-finance/assay#1435 — scanloop: inbound monitor is a bash script armed via hard-coded /bin/bash — no native-Windows inbound surface"
  - "tools/desk/cmd/scanloop/monitor.go:311 `exec.Command(\"/bin/bash\", append([]string{script}, args...)...)` and the file header's argument that a Go re-implementation would re-acquire three bugs (explicit identity, per-repo retained state, burst collapse) — the three properties the port MUST carry, stated as its acceptance tests"
  - "plugins/assay/scripts/inbound-monitor.sh (362 lines, #!/usr/bin/env bash; gh×20, jq, sed, sort, comm, mktemp×3; ~35 bashism sites) — the inbound poller; its header §A/§B/§C is the spec"
  - "plugins/assay/scripts/pr-monitor.sh (374 lines, same shape) — the review desk's twin, armed by the harness Monitor per plugins/assay/skills/pr-review-desk/SKILL.md:83 ('do NOT hand-write the poll'); NOT enumerated by brief 02's audit"
  - "plugins/assay/scripts/tick-summary.sh (184 lines; make, sed, grep) — the one executable form of the tick grammar (plugins/assay/references/tick-contract.md:166-170); every desk role in tick mode calls it"
  - "docs/streams/windows-port/portability-audit.md (brief 02, done) — names inbound-monitor.sh once, for its /tmp literal; pr-monitor.sh, tick-summary.sh, and the harness-Monitor invocation path are absent from its table (the audit gap this brief closes in Task 1)"
  - "tools/desk/cmd/scanloop/plan.go:83 `tmp := os.Getenv(\"TMPDIR\")` with a `/tmp` fallback — replaced by os.TempDir() in passing"
  - "freshness-checked 2026-09-21 @ 56491ce (origin/main): monitor.go:311 unchanged; the three scripts present at the cited line counts; no Go verb named deskmonitor/desktick exists"
exec-tier: strong
exec-tier-why: >-
  Question (b): three scripts become three verbs whose output MUST be byte-identical to the
  scripts' on the same forge state (the parity oracle), and scanloop's parser (monitor.go
  ParseMonitorOutput) reads that output; Question (c): the retained-baseline property (§B) is
  exactly the kind of state bug that survives a happy-path test.
domain: complicated
consumers:
  - "tools/desk/cmd/deskmonitor/** (new verb: `deskmonitor inbound|pr`): follow-up windows-port/11 (this brief)"
  - "tools/desk/cmd/desktick/** (new verb: the tick-summary grammar): follow-up windows-port/11 (this brief)"
  - "tools/desk/cmd/scanloop/monitor.go (arms `deskmonitor inbound` via the seam; FindMonitorScript keeps the .sh search for parity mode only): follow-up windows-port/11 (this brief; the bounded-exec seam side is code-risk/06 on the house tracker)"
  - "plugins/assay/scripts/{inbound-monitor,pr-monitor,tick-summary}.sh: follow-up windows-port/11 (this brief — kept as parity oracles; retirement is windows-port/14's call after the CI leg proves parity)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md:83 and intake-desk/SKILL.md:159, references/tick-contract.md:166-170 (name the verb first, the script as fallback): follow-up windows-port/12"
  - "docs/streams/windows-port/portability-audit.md (add the missed rows): follow-up windows-port/11 (this brief, Task 1)"
  - "plugins/assay/paired-versions.yaml / release matrix: out-of-scope (new verbs ride the existing desk-tools tarball; no new artifact)"
version: 2
id: f032490f-5170-4cb9-95f7-f97cfab1f592
files:
    - tools/desk/cmd/deskmonitor/main.go
    - tools/desk/cmd/deskmonitor/inbound.go
    - tools/desk/cmd/deskmonitor/pr.go
    - tools/desk/cmd/deskmonitor/state.go
    - tools/desk/cmd/deskmonitor/parity_test.go
    - tools/desk/cmd/desktick/main.go
    - tools/desk/cmd/desktick/grammar.go
    - tools/desk/cmd/desktick/grammar_test.go
    - tools/desk/cmd/scanloop/monitor.go
    - tools/desk/cmd/scanloop/plan.go
    - docs/streams/windows-port/portability-audit.md
    - changelog/windows-port-11-pollers.md
checks:
  - id: "2"
    class: host
    tags: [dereference]
    run: cd tools/desk && go test -count=1 -run 'TestParityInboundMonitor' -v ./cmd/deskmonitor/ | grep -c -- '--- PASS'
    expect:
      - {kind: stdout, op: '>=', value: '1'}
    text: |-
      **Parity (the oracle)**:
      verb stdout equals script stdout on every recorded fixture (requires bash on the runner; records could-not-check on a bash-less runner with that reason)
  - id: "3"
    class: host
    run: cd tools/desk && GH_TOKEN=leak go test -count=1 -v -run '^TestMonitorDropsRoleToken$' ./cmd/deskmonitor/
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: output, op: regex, value: '(?m)^--- PASS: TestMonitorDropsRoleToken \('}
    text: |-
      **Negative (A) — identity**:
      PASS — the forge client the verb builds carries no `leak` credential
  - id: "4"
    class: host
    run: cd tools/desk && go test -count=1 -v -run '^TestMonitorRetainsOnFailedRead$' ./cmd/deskmonitor/
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: output, op: regex, value: '(?m)^--- PASS: TestMonitorRetainsOnFailedRead \('}
      - {kind: output, op: regex, value: '(?m)^\s*--- PASS: TestMonitorRetainsOnFailedRead/404_read \('}
      - {kind: output, op: regex, value: '(?m)^\s*--- PASS: TestMonitorRetainsOnFailedRead/zero_after_nonzero \('}
      - {kind: output, op: regex, value: '(?m)^\s*--- PASS: TestMonitorRetainsOnFailedRead/past_the_ceiling \('}
      - {kind: output, op: regex, value: '(?m)^\s*--- PASS: TestMonitorRetainsOnFailedRead/collapsed_below_the_floor \('}
    text: |-
      **Negative (B) — retention**:
      PASS — a 404/zero/at-limit/collapsed read keeps the baseline and prints `MONITOR-DEGRADED`
  - id: "5"
    class: host
    run: cd tools/desk && go test -count=1 -v -run '^TestMonitorBurstCollapse$' ./cmd/deskmonitor/
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: output, op: regex, value: '(?m)^--- PASS: TestMonitorBurstCollapse \('}
    text: |-
      **Negative (C) — burst**:
      PASS
  - id: "7"
    class: host
    run: test -n "$(git ls-tree --name-only HEAD tools/desk/cmd/scanloop/)" && { git grep -n '"/bin/bash"' HEAD -- tools/desk/cmd/scanloop/ || [ $? -eq 1 ]; } | wc -l
    expect:
      - {kind: lines, op: contains, value: "0"}
    text: |-
      No hard-coded interpreter:
      output is `0` — no quoted `"/bin/bash"` literal anywhere under `tools/desk/cmd/scanloop/` at HEAD. A reintroduced literal prints its match count and fails the output check; a `git grep` error (any status other than no-match) fails the row's exit status; a missing or renamed `scanloop/` directory fails the `ls-tree` leg rather than passing on an empty search. _Re-written 2026-09-30 per #1699: the former `git grep … | wc -l` exited 1 on the success path, because `git grep` exits 1 when it matches nothing and the witness shell runs with `pipefail`. The row failed exactly when the property held, and its bare `0` Expect was not machine-decidable, so a present literal would have passed on exit status alone._
  - id: "9"
    class: host
    tags: [flow]
    run: cd tools/desk && go test -count=1 -v -run '^TestScanloopArmsDeskmonitor$' ./cmd/scanloop/
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: output, op: regex, value: '(?m)^--- PASS: TestScanloopArmsDeskmonitor \('}
      - {kind: output, op: regex, value: '(?m)^\s*--- PASS: TestScanloopArmsDeskmonitor/through_scanloop_run \('}
    text: |-
      **Flow — scanloop arms the verb**:
      PASS — `execMonitor` argv[0] is `deskmonitor`, and the state dir it passes is read back as arming evidence
  - id: "10"
    class: host
    run: |-
      f=docs/streams/windows-port/portability-audit.md
      r() { echo "$1 $(grep -E '^[|].*added by windows-port/11' "$f" | grep -cE "$2")"; }
      r pr-monitor '^[|] Review-desk PR poller .*pr-monitor\.sh'
      r tick-summary '^[|] Tick-summary emitter .*tick-summary\.sh'
      r harness-monitor '^[|] harness Monitor invocation path '
      r jq '^[|] `jq` prerequisite '
      echo "lines $(grep -c -e 'pr-monitor.sh' -e 'tick-summary.sh' -e 'harness Monitor' -e 'jq' "$f")"
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: stdout, op: regex, value: '(?m)^pr-monitor [1-9]'}
      - {kind: stdout, op: regex, value: '(?m)^tick-summary [1-9]'}
      - {kind: stdout, op: regex, value: '(?m)^harness-monitor [1-9]'}
      - {kind: stdout, op: regex, value: '(?m)^jq [1-9]'}
      - {kind: stdout, op: regex, value: '(?m)^lines ([4-9]|[1-9][0-9]+)$'}
    text: 'Audit rows added:'
  - id: "11"
    class: host
    run: statusgen --root . --consumers --brief windows-port/11 --delivery a82bc80947b6aa99c48dafb180a6e0abae11151b
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: exit, op: unknown, value: '2'}
      - {kind: lines, op: contains, value: 'summary: 4 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing'}
    text: 'Consumers routing corroborated:'
    unmatched: ['(a) That the three scripts of plugins/assay/scripts (inbound-monitor, pr-monitor, tick-summary) are rightly kept beside the new verbs (reviewer).', '(b) That windows-port/12 changes the pages that name these scripts; it exists, but it does not name this brief (reviewer).', (c) That the release matrix is rightly out of scope (reviewer).]
  - id: "12"
    class: ci
    run: statusgen --root . --lint
    text: |-
      Board lint:
      `0` PROBLEMs
---

# Brief 11 — Portable desk-role pollers

## Context
files: tools/desk/cmd/deskmonitor/{main.go,inbound.go,pr.go,state.go,parity_test.go}, tools/desk/cmd/desktick/{main.go,grammar.go,grammar_test.go}, tools/desk/cmd/scanloop/monitor.go (+ monitor_test.go), tools/desk/cmd/scanloop/plan.go, docs/streams/windows-port/portability-audit.md, changelog/windows-port-11-pollers.md
facts:
- the three properties the header of monitor.go says a Go port loses — each becomes a NAMED test: (A) explicit identity: the verb unsets GH_TOKEN/GITHUB_TOKEN from its own environment and reads with the keyring/roster identity the script uses today (inbound-monitor.sh top of file); (B) per-repo retained state: one state file per repo under `INBOUND_MONITOR_STATE_DIR` (same env, same file names, same line format as the script — scanloop's arming evidence reads them); a read that fails, returns zero-after-nonzero, comes back AT --limit, or collapses below the retain floor RETAINS the baseline and emits the same `MONITOR-DEGRADED <repo>` line; (C) burst collapse: a mass update collapses to one burst line, same text
- output grammar: byte-identical to the scripts' stdout on the same forge snapshot — scanloop's `ParseMonitorOutput` (monitor.go) is the consumer and is NOT changed; parity test = run script and verb against a recorded fixture of forge responses (httptest server replaying `gh api` JSON) and diff stdout
- `desktick`: implements `../../scripts/tick-summary.sh`'s grammar (tick-contract.md §grammar; `tick-summary.sh regexp` prints the published ERE — the verb prints the same regexp, and a test asserts the two strings are equal while the script is kept)
- scanloop: `execMonitor` arms `deskmonitor inbound` (a desk verb on PATH, resolved like every other verb scanloop already calls at lane.go:117-125 — literal argv per binary); `--monitor <path.sh>` and `ASSAY_INBOUND_MONITOR` remain as an explicit PARITY mode that arms the script through `bash` resolved from PATH (`exec.LookPath`), never `/bin/bash`; absent bash in parity mode → Unverifiable naming the mode
- external commands the scripts use and the verbs replace in-process: gh (→ the forge client already used by deskboard), jq (→ encoding/json), sort/comm (→ sort.Strings + set diff), mktemp (→ os.CreateTemp), sed/grep (→ strings/regexp), sleep (→ time)
- Windows: state dir default = `os.UserConfigDir()/assay/monitor` when INBOUND_MONITOR_STATE_DIR is unset (the script's default is under ~/.config/assay — same resolved place on unix)
single-point-of-failure: the ONE control is the parity test (verb ≡ script on recorded fixtures). Independent layer: windows-port/14 runs the verb on the Windows CI leg against a live read (a different signal, a different runner) — the parity fixtures could be stale; the live leg cannot be.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task
  instructions.
- Stop at `implemented` — you do not set verified/done.
- Do NOT delete or edit the three .sh scripts in this brief (parity oracle; windows-port/14
  retires them if it can).
- Do NOT change `ParseMonitorOutput`'s grammar; the verb conforms to the parser, not the reverse.
- The verb never inherits a role token: test (A) is the negative-path proof.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Close the audit gap first:** add rows to `portability-audit.md` for pr-monitor.sh,
   tick-summary.sh, the harness-Monitor invocation path (the .sh armed directly by the harness
   on the adopter's box), and the `jq` prerequisite that no bootstrap installs — each with the
   disposition this brief gives it (needs-port → this brief) so the audit is complete before the
   port starts.
2. `deskmonitor inbound` and `deskmonitor pr`: port the two scripts per `facts:` with the three
   named property tests plus the parity test on recorded fixtures.
3. `desktick`: the tick grammar + `regexp` subcommand; equality test against the script's
   `regexp` output.
4. scanloop: arm the verb; parity mode via LookPath("bash"); plan.go:83 → `os.TempDir()`.
5. Changelog fragment.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->
### Verification — 2026-09-25 (assay-verifier-app[bot] @ 89042b8fcc7e (claude-opus-5-5[1m]) (on-behalf-of human:ian))

Execution witness: `statusgen verifyrun` built from this tree at merged main 89042b8fcc7e, run on a darwin/arm64 host (go1.26.5, GOWORK=off, no GH_TOKEN in the environment). The verbs named in rows 6, 11 and 12 (desktick, statusgen) resolved to binaries built from this same tree. The rows below are the tool's output, unedited.


**Rows that are not a witnessed pass (why there is no status flip):**

- Row 7 recorded `fail exit=1`, but the property the row checks holds. Run by hand, the pipeline prints `0`, which is the Expect value, and a plain grep for the /bin/bash literal over the scanloop directory at HEAD finds it only in test fixtures that stub LookPath (arm_test.go lines 221-237), never as a quoted `"/bin/bash"` literal. The exit code comes from the witness shell running with pipefail: `git grep` exits 1 when it finds no match, so the pipeline exits 1 even though `wc -l` printed the expected count. The row's command needs amending (for example `{ git grep -n '"/bin/bash"' HEAD -- tools/desk/cmd/scanloop/ || true; } | wc -l`) before a witness can record this as a pass. The code is not at fault.
- Row 12 recorded `could-not-run`. It is a `check:ci` row, and the witness needs a network-off sandbox (`unshare --net`) that this darwin host does not have. As a supplementary manual reading that is not a witness, `statusgen --root . --lint` on the same tree exited 0 with `LINT: PASS` and 0 PROBLEM lines (NOTICEs only).

**Supplementary manual readings (not witnesses):** row 2 ran the parent test with 16 fixture subtests, including the degraded §B cases: at-limit-retained, collapse-below-floor-retained, failed-read-retained and zero-after-nonzero-retained. Row 3 ran 3 subtests (token file, no-token degraded, pr poller). Row 4 ran 4 subtests (404, zero-after-nonzero, at-the-limit, collapsed-below-floor). Rows 5 and 9 each ran their named test, and neither reported `no tests to run`. Row 6: diff rc=0 on a 183-byte regexp. Row 10: count 8. Row 11: `consumers: no brief files in the diff ... nothing to corroborate`, exit 0.

**Observation (not a Verify row):** the brief's facts say that on Windows the default state dir is the user config dir. As merged, the default is the OS temp dir plus assay-inbound-monitor (deskmonitor state.go line 72), which matches the script's own `${TMPDIR:-/tmp}` default (inbound-monitor.sh line 80). The script-parity constraint was followed. The facts line was wrong about the script's default.

**Risk-bearing values** (risk all-no, gate model, not irreversible). Enumerated over the deskmonitor and desktick non-test sources, scanloop plan.go and the Deliverables. Every literal is a reversible operational knob:

- `INBOUND_MONITOR_LIMIT` default 500 (inbound.go:120)
- `INBOUND_MONITOR_BURST_CAP` default 25 (inbound.go:123)
- `INBOUND_MONITOR_RETAIN_FLOOR` default 50 (inbound.go:126)
- `ASSAY_MONITOR_PACE_SECONDS` default 2 (inbound.go:129, pr.go:141)
- `PR_MONITOR_LIMIT` default 100 (pr.go:138)
- `ASSAY_MONITOR_MAX_REPOS_PER_CYCLE` default 0 (pr.go:144)
- state dir mode 0o755 (state.go:77)
- cursor file mode 0o644 (pr.go:318)
- token-file owner-only 0600 check (identity.go:92)

Ranking: the retain floor and the token-file custody check come first. A wrong floor either loses a baseline, which reads as a burst of phantom new items, or masks a real collapse. A loose custody check lets a group-readable token through. Both are undone by an edit and a redeploy.

- RISK-VALUE: DERIVED — INBOUND_MONITOR_RETAIN_FLOOR default = 50 @ tools/desk/cmd/deskmonitor/inbound.go:126 — the brief's standing constraint is byte-parity with the script, and inbound-monitor.sh:88 pins `${INBOUND_MONITOR_RETAIN_FLOOR:-50}`; LIMIT 500, BURST_CAP 25, PACE 2, PR LIMIT 100 and MAX_REPOS 0 match inbound-monitor.sh:81/82/93 and pr-monitor.sh:65/67/68 the same way
- RISK-VALUE: DERIVED — token-file mode = 0600 (owner-only) @ tools/desk/cmd/deskmonitor/identity.go:92 — it delegates to the shared deskkit custody rule (VerifyCustodyOwnerOnly), the same owner-only floor every desk token file carries; property (A) requires the verb never widen its credential surface, and TestMonitorDropsRoleToken passed

VERIFY: FAIL (witness). 10 of 12 rows pass exit=0. Row 7 fails on a Verify-row command defect (pipefail against a no-match git grep); the property it checks holds. Row 12 is could-not-run on darwin because the check:ci network sandbox needs Linux. No implemented→verified flip on this landing. Row 7's command needs amending, and row 12 needs a Linux witness.
### Verification — 2026-09-30 (assay-verifier-app[bot] @ 35496323b8fc (claude-opus-5-5) (on-behalf-of human:ian)) — 2026-09-30 claude-opus-5-5-verifier

Non-implementer re-verify on merged main 35496323b8fc591651e44537baf51206cc22bbdd after the 2026-09-25 FAIL (rows 7 and 12); row 7 was rewritten per #1699. First table: the `statusgen verifyrun` execution witness, landed verbatim. It ran on Linux (golang:1.25-bookworm, `--network none`, a full clone pinned to this SHA, statusgen built from main's own source) and passed 12/12. Second table: the hand run on the host (darwin/arm64, go1.27.1).



Execution witness: `statusgen verifyrun` on linux, network-off, 12/12 pass at 35496323b8fc. `desktick` was built from main's own source for row 6. The container carries jq-1.6 from Debian bookworm packages, mounted read-only, because the row 2 parity oracle refuses to run without jq. Row 2's output hash matches the 2026-09-25 witness.

RISK-VALUE: DERIVED — role-token drop os.Unsetenv("GH_TOKEN")/("GITHUB_TOKEN") @ tools/desk/cmd/deskmonitor/identity.go:168-169 — property (A) of the brief requires that the verb never read as the inherited role token; the unset is the literal effect, and row 3 (GH_TOKEN=leak) observed that no leak credential reaches the built client, including in the pr poller and the no-token degraded subtests.
RISK-VALUE: DERIVED — token-file custody perm must equal 0o600 @ tools/desk/internal/deskkit/custodyowner_unix.go:24 — owner-only read/write is the minimum a bearer token file needs (no group/other bits), and it is the same shared custody floor every desk token file already carries; the verb delegates to it and does not re-implement a looser check.
RISK-VALUE: DERIVED — INBOUND_MONITOR_RETAIN_FLOOR default = 50 @ tools/desk/cmd/deskmonitor/inbound.go:126 (comparison at inbound.go:259) — the brief's standing constraint is byte-parity with the oracle, and inbound-monitor.sh:88 pins ${INBOUND_MONITOR_RETAIN_FLOOR:-50} with the identical integer comparison at inbound-monitor.sh:448 ($((cur_n*100)) -lt $((prev_n*RETAIN_FLOOR))); the parity fixture collapse-below-floor-retained passed. On first principles, a read that returns under half of the previous count in one cycle is far more likely a truncated or failed read than a real mass close, and a wrong retain costs only one loud MONITOR-DEGRADED cycle.
RISK-VALUE: DERIVED — GhRateLimitSignature = (?i)secondary rate limit|(http )?429|too many requests @ tools/desk/internal/deskkit/forge_github.go:186 — the pattern is byte-identical to the oracle's grep -qiE pattern at inbound-monitor.sh:314 (parity constraint), and the parity fixtures inbound-digits-429-in-message, inbound-primary-quota-not-rate-limit, inbound-retry-after-alone-not-limit and inbound-verb-text-not-signature all passed, pinning both edges of the classification.

Notes:
- Both defects from 2026-09-25 are cleared. Row 7 (as rewritten per #1699) exits 0 and prints 0. Row 12's lint passes with 0 PROBLEM lines.
- Row 2's parity test needs jq as well as bash. On a runner without jq it reports could-not-check and the row prints 0. The Expect cell names only the bash-less case. This is a candidate row-text fix.
- The brief's facts line gives the Windows state-dir default as a user-config path. The merged code uses the OS temp dir, which matches the scripts. The code is right and the brief text needs a fix.

VERIFY: PASS

## Review
Gate: **model**. Reviewer's questions: (1) row 2 — do the fixtures cover the four degraded
cases of §B, or only the happy poll? (2) did `ParseMonitorOutput` change (it must not)? (3) is
parity mode the ONLY path that touches bash, and does it LookPath rather than assume?

## Withdrawn checks

Nobody has to do these any more, and none of them holds the brief up. What they last answered stays in its records.

- **Check 1:** The command `desktick` is deleted (#9760), and it is one of the three that this check tests. The check asked that `go vet` finds nothing in `deskmonitor`, `desktick` and `scanloop` and that all their tests pass. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.
- **Check 6:** The command `desktick` is deleted (#9760), and this check builds it. The check asked that `desktick regexp` prints the same tick grammar as `tick-summary.sh regexp`. The run of 30 September 2026 used an earlier form of the check; the verifier noted then that both had printed the same 183 bytes. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.
- **Check 8:** The command `desktick` is deleted (#9760), and it is one of the three that this check builds. The check asked that `deskmonitor`, `desktick` and `scanloop` build for Windows. The driver decided on 27 December 2026 that the pass counts as proof of the delivery.

**What still watches the rest.** CI runs `go vet` and all tests of `tools/desk` for every pull request, so also those of `deskmonitor` and `scanloop`. No other check here names `TestParityPRMonitor`, which compares `deskmonitor pr` with its script; it is among the tests that CI runs, and check 9 of desk-tools/08 runs all tests of `tools/desk` as well. The Windows build of `deskmonitor` and `scanloop` is in check 5 of windows-port/00, which builds every command of `tools/desk`, and in each release. `TestRegexpEqualsScript` compares the grammar in Go with the one of the script; it stays in CI and moves with the grammar to the folder `tools/desk/internal/tick`.

**What nothing watches any more** is what the built command `desktick` prints. That goes with the command.
