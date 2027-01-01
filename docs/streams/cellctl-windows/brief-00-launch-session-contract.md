---
brief: assay:assay:cellctl-windows:00
title: Go launch and session contracts for native Windows
why: >-
  The launcher passes shell text between several components, so replacing individual scripts leaves quoting and ownership bugs in place. One explicit contract lets platform and cockpit work proceed independently without creating another launcher.
wave: 0
depends: []
unblocks: ["cellctl-windows/01", "cellctl-windows/02", "cellctl-windows/03", "cellctl-windows/04"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
id: 33672111-6df2-43c3-bc6e-38c81151c505
authored: 2026-10-01 by assay-worker-app (Windows cellctl planning)
sources:
  - "Driver request 2026-10-01: native Windows cellctl; assume Orca, Herdr and Docker; plan and publish briefs before implementation."
  - "freshness-checked 2026-10-01 @ 1c67aa717 (origin/main); source gaps listed in Context."
  - "docs/streams/windows-port/README.md: existing install/release scope explicitly excludes cockpits."
  - "PR #1981 merged at d4a7a053a0acf392e72a9f772573ee48a243be03: native Go container lifecycle baseline."
exec-tier: strong
exec-tier-why: >-
  Correctness depends on cross-component launch, identity and failure semantics; an isolated unit green can hide a broken runtime flow.
domain: complicated
outcome: none
consumers:
  - "tools/desk/internal/celllaunch/: fixed-here (versioned contracts, parsers, compiled fixtures and mutation specification)"
  - "docs/cellctl-windows.md: fixed-here (handoff protocol, lifecycle semantics and capability evidence checklist)"
  - "cellctl-windows/01: follow-up cellctl-windows/01 (production runner and private store consume the launch contract)"
  - "cellctl-windows/02: follow-up cellctl-windows/02 (process supervisor consumes scoped process identity and observations)"
  - "cellctl-windows/03: follow-up cellctl-windows/03 (cockpit adapters consume RunnerRequest and exact console identity)"
  - "cellctl-windows/04: follow-up cellctl-windows/04 (Docker endpoint work supplies the frozen engine identity)"
files:
    - .github/workflows/celllaunch-windows.yml
    - tools/desk/internal/celllaunch/
    - docs/cellctl-windows.md
    - changelog/cellctl-windows-00.md
checks:
  - id: "1"
    class: host
    tags: [flow, dereference]
    env: host:windows
    run: 'cd tools/desk && pwsh -NoProfile -c ''if (-not $IsWindows) { "could-not-check: not a Windows host"; exit 3 }; go test ./internal/celllaunch -run "^TestLaunchSpecRoundTrip$" -count=1 -v; exit $LASTEXITCODE'''
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLaunchSpecRoundTrip \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
      - {kind: exit, op: unknown, value: "3"}
    text: exact argv/env/cwd survives spaces, apostrophes, ampersands, percent signs, parentheses and Unicode
    unmatched:
      - 'Only inside the test, not in its output: exact argv/env/cwd survives spaces, apostrophes, ampersands, percent signs, parentheses and Unicode.'
  - id: "2"
    class: host
    tags: [flow]
    env: host:windows
    run: 'cd tools/desk && pwsh -NoProfile -c ''if (-not $IsWindows) { "could-not-check: not a Windows host"; exit 3 }; go test ./internal/celllaunch -run "^TestSessionRecordRefusal$" -count=1 -v; exit $LASTEXITCODE'''
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestSessionRecordRefusal \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
      - {kind: exit, op: unknown, value: "3"}
    text: unknown schema, foreign cell/role, reused identity and incomplete launch state refuse
    unmatched:
      - 'Only inside the test, not in its output: unknown schema, foreign cell/role, reused identity and incomplete launch state refuse.'
  - id: "3"
    class: host
    tags: [flow]
    env: host:windows
    run: 'cd tools/desk && pwsh -NoProfile -c ''if (-not $IsWindows) { "could-not-check: not a Windows host"; exit 3 }; go test ./internal/celllaunch -run "^TestLaunchSpecCustody$" -count=1 -v; exit $LASTEXITCODE'''
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLaunchSpecCustody \('}
      - {kind: output, op: excludes, value: '--- SKIP:'}
      - {kind: exit, op: unknown, value: "3"}
    text: token values are absent from serialized records and logs; untrusted spec reference refuses
    unmatched:
      - 'Only inside the test, not in its output: token values are absent from serialized records and logs; untrusted spec reference refuses.'
  - id: "4"
    class: host
    tags: [neighbour]
    run: cd tools/desk && go test ./cmd/cellctl ./internal/cellcontainer -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+\S+/cmd/cellctl\s'}
      - {kind: stdout, op: regex, value: '(?m)^ok\s+\S+/internal/cellcontainer\s'}
    text: pre-existing Unix regression assertions remain effective; run on Unix as the neighboring platform
    unmatched:
      - 'that no old assertion was taken out, and which tests skip themselves on this machine: a few of cmd/cellctl always do, because they wait for a switch'
  - id: "5"
    class: host
    run: statusgen --root . --consumers --brief cellctl-windows/00 --delivery 2a6460e85c784b072e8a44ee1ba16e03756703bb --base ffdc7f69c8c3b16dac7401396dfbf5ce40025dd5
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: output, op: regex, value: '(?m)^summary: 7 corroborated, 0 disproved, 0 unchecked'}
    text: declared consumer routing corroborates the implementation diff
  - id: "6"
    class: host
    tags: [mutation]
    run: cd tools/desk && go run ./cmd/muhar -spec internal/celllaunch/mutations.json
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^Totals: ([7-9]|[1-9][0-9]+) caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
    text: baseline passes, failing control is caught, all seven guard mutations are caught with no survivors; run on Unix using the existing development mutation harness
    unmatched:
      - 'which faults were planted: the run prints the name of each, and the result asks only how many there were'
  - id: Q1
    class: model
    target: Does the guard on reserved names in session.go refuse every name that native Windows treats as a device? A good answer compares its list with a run on native Windows, or with the documented rule of Windows.
---

# Brief 00 — Go launch and session contracts for native Windows

## Context

files:
- .github/workflows/celllaunch-windows.yml (retired, #4106: was the native amd64 witness for Verify rows 1–3; native Windows execution is no longer CI-proven, so those rows need an operator run on a native Windows host)
- tools/desk/internal/celllaunch/ (new contract and tests)
- docs/cellctl-windows.md (new implementation contract)
- changelog/cellctl-windows-00.md (release note)

facts (freshness checked 2026-10-01):
- At 1c67aa717, cmd/cellctl/up.go roleCmd returns shell text; firstWindow contains a shell health loop; Herdr and Orca adapters consume command strings.
- At the same revision, down.go re-resolves the current cockpit and Orca teardown closes all worktree terminals; native containers use tmux in container_native.go.
- Orca and Herdr are required target cockpits. Their Windows binaries, versions and launch/close API shapes must be measured; this plan does not assert those capabilities from Unix help.

single-point-of-failure: persisted launch metadata and adapter claims can be wrong.
Independent layers are actual OS/engine identity verification before mutation and native
end-to-end witnesses that exercise the boundary through compiled child processes.
Neither mocks nor a parsed record alone authorizes a destructive lifecycle action.

Read first: [stream plan](README.md), `docs/brief-rules.md`, and the source files above.

## Ground rules

- Work in an isolated branch; publish a draft PR under the assigned role. No merge,
  ready flip, workflow dispatch, release cut or production operation is authorized here.
- Preserve security controls and Unix behavior; a missing Windows prerequisite is
  could-not-check, never a skip relabelled as success. Use synthetic credentials and local fixtures.
- Stop at implemented; an independent verifier supplies the execution witness.
- Report NEEDS_CONTEXT for contradictions with current source rather than invent an API.

## Task

1. Define versioned LaunchSpec and SessionRecord types: executable, argv, nonsecret env plus typed credential-resolution references, cwd, cell/role, intent (host process or Linux container), OS, cockpit, exact terminal handle, process identity and immutable Docker identity. Reject unknown schema and malformed records; never store token values in durable specs. The runner accepts only validated cell-owned private records and permitted executable/operation identities, not an arbitrary executable from an untrusted path. Resolve credentials at launch time within the existing role authority; a serializable env map cannot contain secret values.
2. Specify private, atomic launch-spec handoff and a Go runner consuming it. This brief implements the schema/parser and compiled test runner; 01 owns the production runner entrypoint and packaged dispatch helper. Adapter work in 03 uses the test runner, so it can proceed independently of 01 until integration in 06. Prefer cockpit argv APIs; where only a command string exists, constrain that boundary to invoking the Go runner with an opaque private spec reference, with platform-correct escaping. No user/model/repo text becomes executable shell syntax. No generated Bash or PowerShell lifecycle program.
3. Specify adapter Create/Inspect/Attach/Close and process ownership interfaces. Define terminal-close versus stop, partial-start rollback, duplicate up, stale identity, configured-model override, backend changes and crash recovery. Docker lifetime is independent of its console. Persistent state is untrusted input, never sufficient proof of ownership.
4. Add compiled Go fixture children and contract tests, including exact argv/env/cwd roundtrip and nonzero exit propagation. Write the capability/evidence checklist for actual Windows Orca, Herdr and Docker; unsupported capabilities are explicit blockers for that backend, never tmux/WSL fallback.
5. Record a proposed design-decision entry in the implementation PR for credential/process boundaries covered by downstream human-gated briefs; keep it proposed until the authorized human ratifies it. Reference it from those briefs before they enter in-progress.

## Verify

Commands below run from `tools/desk` on the stated native platform. New test names are
required deliverables, not claims that tests already exist. Each selected test must appear
as PASS with zero skips; a command matching no tests is a failure. Windows-specific rows
must run on Windows; Unix regression rows run separately. The Shell column is explicit:
Windows witnesses use pwsh, not the row runner's default sh. Each PowerShell command
asserts the exact selected PASS line and rejects skips as well as a nonzero exit. No live credentials are needed.


## Threat model / pre-mortem

- Shell metacharacters become code: row 1.
- A stale or foreign record authorizes shutdown: row 2.
- Secrets become durable launch metadata: row 3.
- A third-party API is assumed rather than measured: capability review and real-host evidence in cellctl-windows/07; not established by this contract.

## Evidence

<!-- No implementation runs yet. Independent verifier records command, exit, output,
date, exact SHA, OS/architecture and backend versions. Record could-not-check honestly. -->


### Verification — cellctl-windows/00 (2026-10-02, non-implementer verifier)

- Target: merged main @ b2ba84875c6c
- Runner: assay-verifier-app[bot] (on-behalf-of human:ian), dispatched verifier, not the implementer
- Host: darwin/arm64, go1.27.1, statusgen v1.0.30; PowerShell is not present on this host
- Working directory for every row: tools/desk (the Verify section's stated convention)


Row 6 detail. Baseline: green. Failing control ("child exit code is lost"): caught. Mutations, all caught: permitted launch equality removed; process identity comparison removed; console identity comparison removed; container identity comparison removed; duplicate JSON guard removed; ambient environment forwarded; reserved device basename guard removed. Survivors: none.

Execution-witness tool. `statusgen verifyrun` dispatches rows marked pwsh only on Windows and records them could-not-run elsewhere; it neither rewrites them for another shell nor records a product failure. With the command root set to tools/desk it recorded rows 1, 2, 3, 5 could-not-run and rows 4, 6 pass (tool exit 2; `--check` reports 2 pass, 0 fail, 4 could-not-run of 6). At its default root (the repository top level) rows 4 and 6 exit 1 with "go.mod file not found", which is a working-directory artefact and not a product result, so the witness was written only with the tools/desk root.

Supplementary neighbouring-platform observation (darwin; NOT the rows, and not counted toward the verdict). The three selected tests were run directly with go test ... -run '^Name$' -count=1 -v from tools/desk: TestLaunchSpecRoundTrip exit 0, "--- PASS: TestLaunchSpecRoundTrip", no SKIP lines; TestSessionRecordRefusal exit 0, "--- PASS: TestSessionRecordRefusal", no SKIP lines; TestLaunchSpecCustody exit 0, "--- PASS: TestLaunchSpecCustody", no SKIP lines. The consumers command of row 5, run under sh on darwin, exited 0 with "summary: 0 corroborated, 0 disproved, 7 unchecked": on merged main the merge-base equals HEAD, so the diff it inspects is empty. Row 5's Expect ("declared consumer routing corroborates the implementation diff") therefore cannot be observed from merged main with the row as written, on any host; it needs a base that precedes the implementation merge.

Related observation, not a row result. The native Windows workflow (celllaunch-windows) triggers on pull requests only; its most recent run succeeded at PR head ec3dd1b4e358, whose contract package and workflow file are byte-identical to merged main. That run was not re-read line by line in this pass and is not on the merged SHA, so it is cited as a pointer only.

Risk-bearing value. The brief carries risk metadata with every field "no" and irreversible "no". Literals enumerated in the contract package: MaxRecordBytes = 128 * 1024 @ tools/desk/internal/celllaunch/spec.go:20; LaunchSchema = "cell-launch-v1" @ spec.go:18; SessionSchema = "cell-session-v1" @ spec.go:19; name pattern length bound {0,95} @ spec.go:23; full identity pattern 64 hex @ spec.go:24; control-character bound r < 32 or r == 127 @ spec.go:159. All are reversible by an edit and a release (an input-size cap, schema labels, input-shape bounds); none is an irreversible value.
RISK-VALUE: NAMED, NOT DERIVED — MaxRecordBytes = 128 * 1024 @ tools/desk/internal/celllaunch/spec.go:20 — reversible input-size cap; no derivation attempted. Whether the merged diff touches a risk-classed path was not checked in this pass.

VERIFY: BLOCKED

Reasoning. Nothing failed: both Unix rows (4 and 6) ran from the stated directory and passed with real output, including a healthy mutation harness with zero survivors. Rows 1, 2, 3 and 5 are authored for PowerShell on a native Windows runner and could not execute on the only available host, so they are recorded could-not-run rather than rounded to pass; the darwin observations above are supplementary and do not stand in for them. Four of six required rows have no witness, so the brief cannot advance on this evidence.

To finish. A native Windows amd64 host with PowerShell 7 (pwsh), the Go toolchain, git and statusgen on PATH, checked out at merged main, running rows 1, 2, 3 and 5 from tools/desk. Row 5 additionally needs its base question settled (see above) before its Expect can be met on merged main.


### Verification — cellctl-windows/00 (2026-10-07, non-implementer verifier, re-verify of the 2026-10-02 BLOCKED pass)

- Target: merged main @ 91f04b81ba064394aa121a4940cf11a138b55402 (fetched fresh 2026-10-07)
- Runner: assay-verifier-app[bot] @ 91f04b81ba06 (on-behalf-of human:ian) (forge-identity), dispatched verifier, not the implementer
- Host: darwin/arm64, go1.27.1, statusgen v1.0.32; PowerShell (pwsh) is not present on this host
- Working directory for every row: tools/desk (the Verify section's stated convention); verifyrun witness written with its command root set to tools/desk


Row 6 detail. Baseline green; failing control ("child exit code is lost") caught; caught: permitted launch equality removed, process identity comparison removed, console identity comparison removed, container identity comparison removed, duplicate JSON guard removed, ambient environment forwarded, reserved device basename guard removed. Survivors: none.

Prior blocker status. The 2026-10-02 pass was BLOCKED on "no native Windows host with pwsh for rows 1, 2, 3, 5". On current main that blocker is NOT resolved: no commit since b2ba84875c6c touches the celllaunch package, the celllaunch-windows workflow or docs/cellctl-windows.md (git log and diff --stat both empty); the celllaunch-windows workflow still triggers on pull_request only, so no native-Windows witness exists for any merged-main SHA; this host has no pwsh. The brief's Verify table is unchanged since c37d1310.

Row 5 — changed behaviour, now a latent FAIL as written. Under statusgen v1.0.32 the row-5 consumers command, run under sh on darwin from merged main, exits 2: "COULD-NOT-CHECK: assay:assay:cellctl-windows:00 is not in the diff against 91f04b81ba06 ... no entry was corroborated and none was disproved" (merge-base of origin/main and HEAD equals HEAD). The 2026-10-02 pass saw exit 0 with "0 corroborated, 0 disproved, 7 unchecked" under v1.0.30. Because row 5 ends in exit $LASTEXITCODE, it would now exit 2 on a Windows host too; it cannot pass from merged main on any host until the row pins a base that precedes the implementation merge. Supplementary corroboration (not the row): with the worktree detached at the implementation merge 2a6460e85c78 and base set to its parent ffdc7f69c8c3, the same consumers command exited 0 with "summary: 7 corroborated, 0 disproved, 0 unchecked" (all four fixed-here sites and all four follow-ups corroborated). Worktree restored to 91f04b81ba06 afterwards.

Supplementary neighbouring-platform observation (darwin; NOT the rows, not counted toward the verdict). The three selected tests run directly with go test -run '^Name$' -count=1 -v from tools/desk: TestLaunchSpecRoundTrip exit 0, "--- PASS: TestLaunchSpecRoundTrip (0.02s)", 0 SKIP lines; TestSessionRecordRefusal exit 0, "--- PASS: TestSessionRecordRefusal (0.00s)", 0 SKIP lines; TestLaunchSpecCustody exit 0, "--- PASS: TestLaunchSpecCustody (0.04s)", 0 SKIP lines.

Grounding note. The release-note fragment named in Context (changelog/cellctl-windows-00.md) is absent by design: ec260632 aggregated fragments into CHANGELOG.md under v1.0.31 (line 169, "Define Go launch and session contracts for the native Windows cellctl work ...").

Risk-bearing value. Risk metadata is present with every field "no" (irreversible: no; gate: model), so the trigger fires only through the enumeration duty. Enumerated over the celllaunch package (spec.go, session.go): LaunchSchema = "cell-launch-v1" @ tools/desk/internal/celllaunch/spec.go:18; SessionSchema = "cell-session-v1" @ spec.go:19; MaxRecordBytes = 128 * 1024 @ spec.go:20; namePattern length bound {0,95} @ spec.go:23; fullID = 64 lowercase hex @ spec.go:24; len(Args) > 256, len(Env) > 64, len(Credentials) > 8 @ spec.go:80; per-arg 16384 bytes @ spec.go:84; per-env-value 16384 bytes @ spec.go:91; forge providers "github"/"gitlab" @ spec.go:98; publicEnv allowlist (25 names, HOME .. ASSAY_COCKPIT) @ spec.go:109-116; OS set windows/darwin/linux @ spec.go:150; cockpit set orca/herdr/tmux (tmux not on windows) @ spec.go:152; control-character bound r < 32 or r == 127 @ spec.go:159; JSON nesting depth > 16 @ spec.go:208; reserved device basenames CON/PRN/AUX/NUL and COM1-9/LPT1-9 @ session.go:26-27. Ranked: the publicEnv allowlist (authority binding over what env NAMES may enter a durable record) and fullID (the custody digest binding) rank highest; every entry is reversible by an edit and a release, and no production runner consumes the contract yet (that is cellctl-windows/01).
RISK-VALUE: DERIVED — fullID = ^[a-f0-9]{64}$ @ tools/desk/internal/celllaunch/spec.go:24 — the digest it gates is hex.EncodeToString(sha256.Sum256(data)) at session.go:40, and a SHA-256 digest is 32 bytes = exactly 64 lowercase hex characters, so the pattern admits every honest digest and nothing else.
RISK-VALUE: DERIVED — publicEnv = {HOME, USERPROFILE, SYSTEMROOT, WINDIR, APPDATA, LOCALAPPDATA, PATH, PATHEXT, TEMP, TMP, TMPDIR, LANG, TERM, KUBECONFIG, ASSAY_CONFIG_HOME, GH_CONFIG_DIR, GIT_CONFIG_GLOBAL, GIT_CONFIG_NOSYSTEM, GIT_TERMINAL_PROMPT, CODEX_HOME, CLAUDE_CONFIG_DIR, DESK_LOOP, DESK_SESSION, DESK_ROOTS, ASSAY_COCKPIT} @ tools/desk/internal/celllaunch/spec.go:109-116 — every name is a path, locale, terminal or session-routing variable; none is a credential-carrying name (no GH_TOKEN/GITHUB_TOKEN/*_API_KEY), which is what task 1 ("a serializable env map cannot contain secret values") requires of an allowlist; values additionally need an exact independently-built Permit match (spec.go:119-124).
RISK-VALUE: NAMED, NOT DERIVED — MaxRecordBytes = 128 * 1024 @ tools/desk/internal/celllaunch/spec.go:20 — reversible input-size cap; no first-principles sizing exists in the brief. Observation for the desk (not a row result): the reserved-basename guard at session.go:26-27 admits COM0 and LPT0 (digit range '1'..'9'); current Microsoft file-naming guidance also lists COM0/LPT0 as reserved. Whether they resolve as devices could not be checked on this darwin host.

VERIFY: BLOCKED

Reasoning. Nothing failed: both Unix rows (4 and 6) ran from the stated directory on merged main and passed with real output. Rows 1, 2, 3 and 5 are authored for pwsh on native Windows and could not execute on the only available host; they are recorded could-not-run, not rounded to pass. Four of six required rows have no witness, so the brief cannot advance. To finish: (a) a native Windows amd64 host with pwsh, Go, git and statusgen at merged main runs rows 1, 2, 3, 5 from tools/desk; (b) row 5 is re-authored to pin the implementation merge's parent as its base (under statusgen v1.0.32 the row as written exits 2 COULD-NOT-CHECK on merged main on any host).

Desk note: row 5 is recorded on #1915 (issuecomment-6029842170). Rows 1, 2, 3 and 5 still need a native Windows amd64 run at merged main; the celllaunch Windows workflow runs on pull_request only, so no merged-main SHA carries that witness yet.
Desk note (2026-10-07, review response on #2330, findings C1 and C3a/b). This note appends; it does not reword the text above.

- **Which table belongs to which pass.** The six-row `| # | Command | Result | Output | Date | Runner |` table just above the "### Verification — cellctl-windows/00 (2026-10-07 …)" heading is the **2026-10-07** pass's verifyrun witness, at merged main 91f04b81ba06. It sits after the 2026-10-02 "To finish." paragraph only because the witness appends at the end of the section. It is not part of the 2026-10-02 cycle.
- **Exact commands.** The summary table under the 2026-10-07 heading abbreviates its commands and merges Date and Runner into its result cell. The exact runnable commands are in the witness table's rows 1-6, verbatim from the Verify table. That table has split Date and Runner columns: 2026-10-07, assay-verifier-app[bot] @ 91f04b81ba06 (on-behalf-of human:ian) (forge-identity). Both tables record the same run.
- **Outcome record.** `docs/streams/verify-outcomes/cellctl-windows/00-20261007T130245Z-8c077859f851.json` records outcome blocked, 2/6, rows [1, 2, 3, 5], blocker_kind environment, blocker_ref #2045.

**VERIFY: BLOCKED** (unchanged)

Verification-Attestation: medici-finance/assay#2555 run=2ba951d94bcf3c2e7e4c2a89d815a74add2e90e77a2d0c4bd21005e273ae00e6 source=bfef0dab238ad5aad468f736d78daa8c4c236dd7 brief=docs/streams/cellctl-windows/brief-00-launch-session-contract.md model=claude-opus-5-5 tier=any

### Verification — cellctl-windows/00 (2026-10-11, non-implementer verifier, re-verify of the 2026-10-07 BLOCKED pass)

- Target: merged main @ bfef0dab238ad5aad468f736d78daa8c4c236dd7 (the admitted source; dispatcher run 2ba951d94bcf, attestation medici-finance/assay#2555, model claude-opus-5-5, tier any — the Verification-Attestation line directly above)
- Runner: assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian), dispatched verifier, not the implementer
- Host: darwin/arm64, go1.27.1, statusgen v1.0.37, git 2.56.0; PowerShell (pwsh) is not present on this host
- Working directory for every hand-run row: tools/desk (the Verify section's stated convention)


Witness table (directly above the attestation line). statusgen verifyrun v1.0.37 exited 2: rows 1, 2, 3, 5 could-not-run (pwsh, darwin); rows 4 and 6 fail exit=1 with output hash sha256:f718031b71a6, which is "go: go.mod file not found in current directory or any parent directory" — verifyrun runs every row at the repository top level, while this brief's rows are written to run from tools/desk. Passing a tools/desk root is now refused by pre-work admission ("verifier attestation belongs to a different worktree"), so the 2026-10-02/10-07 workaround is no longer available. Those two witness fails are a working-directory artefact; the hand-run rows 4 and 6 above, run from tools/desk, are the product observations.

Row 4 diagnosis. This verifier runs inside a house cell session whose launch exports ASSAY_GO_CACHE_POLICY (managed Go cache on). The cmd/cellctl scratch, comms and interactive-owner tests build their child environment from os.Environ() and hand it to executeCadencePass and the comms runner without scrubbing that variable; cellprocess.RunObserved then calls cellcache.Acquire(env) and the fixture children contend for the live house cache lease, so each 5 s or 10 s test context expires. Bisected on a prebuilt test binary: unsetting ASSAY_SCRATCH_ID/ROOT/CELL, TMPDIR, the HERDR_* set, CELLS_ROOT/DESK_* or GOCACHE/GOMODCACHE/GOPATH leaves the four probe tests failing; unsetting only ASSAY_GO_CACHE_POLICY makes all four pass. Production launch paths scrub an ambient policy (cache.go cacheEnv: "An ambient policy is not an opt-in for a different cell"); the tests bypass that scrub. The managed-cache code arrived in 6cad0d19b (#2234, 2026-10-05); the 2026-10-07 pass presumably ran without the variable in its environment. The celllaunch package, the celllaunch-windows workflow and docs/cellctl-windows.md are unchanged since 91f04b81ba06 (diff --stat empty), and nothing in brief 00's deliverables is implicated.

Supplementary neighbouring-platform observation (darwin; NOT the rows, not counted toward the verdict). From tools/desk, go test ./internal/celllaunch -run '^Name$' -count=1 -v: TestLaunchSpecRoundTrip exit 0, "--- PASS: TestLaunchSpecRoundTrip (0.02s)", 0 SKIP lines; TestSessionRecordRefusal exit 0, "--- PASS: TestSessionRecordRefusal (0.00s)", 0 SKIP lines; TestLaunchSpecCustody exit 0, "--- PASS: TestLaunchSpecCustody (0.03s)", 0 SKIP lines.

Prior blocker status. Unresolved: this host has no pwsh, and the celllaunch-windows workflow still triggers on pull_request only, so no native-Windows witness exists for a merged-main SHA. Row 5 as written still exits 2 on merged main on any host (already recorded on #1915).

Risk-bearing value. Risk metadata present, every field "no" (irreversible: no; gate: model). The celllaunch package is byte-unchanged since the 2026-10-07 enumeration; literals re-read at bfef0dab: LaunchSchema = "cell-launch-v1" @ tools/desk/internal/celllaunch/spec.go:18; SessionSchema = "cell-session-v1" @ spec.go:19; MaxRecordBytes = 128 * 1024 @ spec.go:20; namePattern {0,95} @ spec.go:23; fullID = ^[a-f0-9]{64}$ @ spec.go:24; len(Args) > 256, len(Env) > 64, len(Credentials) > 8 @ spec.go:80; per-arg 16384 @ spec.go:84; per-env-value 16384 @ spec.go:91; providers github/gitlab @ spec.go:98; publicEnv allowlist (25 names) @ spec.go:109-117; reserved device basenames COM1-9/LPT1-9 @ session.go:27. All reversible by an edit and a release; no production runner consumes the contract yet (cellctl-windows/01).
RISK-VALUE: DERIVED — fullID = ^[a-f0-9]{64}$ @ tools/desk/internal/celllaunch/spec.go:24 — it gates hex.EncodeToString(sha256.Sum256(data)) at session.go:40-41; a SHA-256 digest is 32 bytes = exactly 64 lowercase hex characters.
RISK-VALUE: DERIVED — publicEnv = {HOME, USERPROFILE, SYSTEMROOT, WINDIR, APPDATA, LOCALAPPDATA, PATH, PATHEXT, TEMP, TMP, TMPDIR, LANG, TERM, KUBECONFIG, ASSAY_CONFIG_HOME, GH_CONFIG_DIR, GIT_CONFIG_GLOBAL, GIT_CONFIG_NOSYSTEM, GIT_TERMINAL_PROMPT, CODEX_HOME, CLAUDE_CONFIG_DIR, DESK_LOOP, DESK_SESSION, DESK_ROOTS, ASSAY_COCKPIT} @ tools/desk/internal/celllaunch/spec.go:109-117 — path, locale, terminal and session-routing names only, no credential-carrying name, as task 1 requires; values additionally need an exact Permit match (spec.go:119-125).
RISK-VALUE: NAMED, NOT DERIVED — MaxRecordBytes = 128 * 1024 @ tools/desk/internal/celllaunch/spec.go:20 — reversible input-size cap; the brief gives no sizing basis. The 2026-10-07 COM0/LPT0 observation on session.go:27 still stands (range '1'..'9').

**VERIFY: BLOCKED** — 1/6 rows pass as written in this environment (row 6); row 4 passes from tools/desk only with the ambient ASSAY_GO_CACHE_POLICY removed (test-hermeticity defect, see diagnosis); rows 1, 2, 3, 5 could-not-run (no native Windows pwsh host); row 5 additionally cannot pass on merged main as written.

To finish: (a) a native Windows amd64 host with pwsh, Go, git and statusgen at merged main runs rows 1, 2, 3, 5 from tools/desk; (b) row 5 is re-authored to pin the implementation merge's parent as its base; (c) the cmd/cellctl tests scrub ASSAY_GO_CACHE_POLICY from the child environment (or row 4 is run outside a managed-cache cell); (d) verifyrun gains a way to honour a Verify section's stated sub-directory under admission, or the rows gain an explicit cd.
### Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at c690023a864b (2/6 pass; rows 1, 2, 3, 5 could-not-check, no native Windows pwsh host)

Verification-Attestation: medici-finance/assay#2924 run=3d72303136cf444e71265cf0201a25b9e5fdbc98ac1ac9666939e8e3ae178e5e source=c690023a864b1c1cfdd55c0a28e19d22e572048d brief=docs/streams/cellctl-windows/brief-00-launch-session-contract.md model=claude-opus-5-5 tier=strong

Fresh dispatched verifier, not the implementer. Admitted by the dispatcher check (exit 0, binding above) before any row ran. Host darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.42; PowerShell (pwsh) is not installed. Every row ran from tools/desk on merged main c690023a864b, with KUBECONFIG=/dev/null. Grounding before the diff: the brief's Context names the celllaunch-windows workflow, the celllaunch package, docs/cellctl-windows.md and a changelog fragment. The first three exist at the verified commit. The fragment was folded into CHANGELOG.md line 862, so it no longer exists as its own file. The three named contract tests are defined in the package's contract test file. The implementing change is 2a6460e85c78 (parent ffdc7f69c8c3).


Native Windows witness status. The celllaunch-windows workflow still triggers on pull_request only. Its newest run (38624605041, success) was on the head of PR medici-finance/assay#2707, five commits ahead of this source. The celllaunch package blobs there are byte-identical to merged main, but that head's workflow file and tools/desk go.mod differ, and it is not the attested source. It is cited as a pointer only and counts toward no row.

Risk-bearing value. Frontmatter risk is present, with every field "no" (irreversible: no; gate: model). Enumeration covered the implementing change's introduced literals in the celllaunch package, its mutation spec and the Windows workflow:
- LaunchSchema = "cell-launch-v1" @ tools/desk/internal/celllaunch/spec.go:18
- SessionSchema = "cell-session-v1" @ spec.go:19
- MaxRecordBytes = 128 * 1024 @ spec.go:20
- namePattern = ^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$ @ spec.go:23
- fullID = ^[a-f0-9]{64}$ @ spec.go:24
- publicEnv (25 names) @ spec.go:109-117
- control-character bound r < 32 or r == 127 @ spec.go:159
- reserved basenames CON, PRN, AUX, NUL, and COM or LPT followed by '1'..'9' @ session.go:26-27
- mutation suite timeout 60s @ mutations.json:2
- workflow timeout-minutes: 10 and go-version '1.25.0' @ .github/workflows/celllaunch-windows.yml

Ranked by consequence, highest first: fullID (custody binding of the launch bytes), then publicEnv (the secret boundary of the serialized env), then the reserved-basename guard (Windows device aliasing of the spec reference), then MaxRecordBytes. The timeouts and toolchain pin are reversible operational knobs.

RISK-VALUE: DERIVED — fullID = ^[a-f0-9]{64}$ @ tools/desk/internal/celllaunch/spec.go:24 — it gates the digest compared against hex.EncodeToString(sha256.Sum256(data)) at session.go:40-41. A SHA-256 digest is 32 bytes, and lowercase hex encoding gives exactly 64 characters, so the pattern admits every honest digest and no other form.
RISK-VALUE: DERIVED — publicEnv = {HOME, USERPROFILE, SYSTEMROOT, WINDIR, APPDATA, LOCALAPPDATA, PATH, PATHEXT, TEMP, TMP, TMPDIR, LANG, TERM, KUBECONFIG, ASSAY_CONFIG_HOME, GH_CONFIG_DIR, GIT_CONFIG_GLOBAL, GIT_CONFIG_NOSYSTEM, GIT_TERMINAL_PROMPT, CODEX_HOME, CLAUDE_CONFIG_DIR, DESK_LOOP, DESK_SESSION, DESK_ROOTS, ASSAY_COCKPIT} @ tools/desk/internal/celllaunch/spec.go:109-117 — every name carries a directory, path, locale, terminal, flag or desk-routing value. No name is a token-bearing variable (no GH_TOKEN, GITHUB_TOKEN or provider API key), which meets the brief's rule that a serializable env map cannot contain secret values. Values still need the independently built Permit (spec.go:123-124).
RISK-VALUE: NAMED, NOT DERIVED — reserved basenames, COM or LPT digit range '1'..'9' @ tools/desk/internal/celllaunch/session.go:27 — current Microsoft file-naming guidance also lists COM0 and LPT0 as reserved. Whether native Windows path resolution treats them as devices could not be measured on this darwin host, so the range is neither confirmed nor refuted here. namePattern (ASCII only, no dot) already excludes the superscript and extension forms.
RISK-VALUE: NAMED, NOT DERIVED — MaxRecordBytes = 128 * 1024 @ tools/desk/internal/celllaunch/spec.go:20 — a reversible input-size cap. The brief gives no sizing basis, so there was nothing to derive it from.

**VERIFY: BLOCKED** — environment: rows 1, 2, 3, 5 need a native Windows amd64 host with pwsh at merged main (medici-finance/assay#2045). Row 5 also cannot pass as written on merged main on any host (medici-finance/assay#2045, medici-finance/assay#1915). Rows 4 and 6 pass; no row failed.

### Non-implementer verifier run — 2026-10-16 claude-opus-5-5 verifier at 446ceaa76f9f (2/6 pass; rows 1, 2, 3, 5 could-not-check, no native Windows pwsh host)

Verification-Attestation: medici-finance/assay#3122 run=064f377836e54b0be520dada32d3ec3aa71155c0a4a425d8d7843486a7eedfe8 source=446ceaa76f9fc6abcc6135b98743e00da8aa99be brief=docs/streams/cellctl-windows/brief-00-launch-session-contract.md model=claude-opus-5-5 tier=any

Fresh dispatched verifier, not the implementer. Admitted by the dispatcher check (exit 0, binding above) before any row ran. Host darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.45; PowerShell (pwsh) is not installed and the host is not Windows. Every row ran from tools/desk on merged main 446ceaa76f9f with KUBECONFIG=/dev/null, real Go caches, and a throwaway HOME and TMPDIR on a short temp path. Expected outcomes were written from the Verify table before any earlier Evidence was read. Since the 2026-10-14 pass the celllaunch package and the celllaunch-windows workflow file are byte-unchanged; only the tools/desk go.mod moved (715796ed2, the go-git bump).


Native Windows witness status. The celllaunch-windows workflow still triggers on pull_request only, so no run exists at this merged-main source. Its recent successful runs are all on pull-request heads; one of them (run 38777477634, head b5d9f0f7075f) carries a celllaunch package, workflow file, go.mod and go.sum byte-identical to this source, but it is not an ancestor of the attested source and is cited as a pointer only. It counts toward no row.

Risk-bearing value. Frontmatter risk is present, with every field "no" (irreversible: no; gate: model). Enumeration covered the implementing change's introduced literals in the celllaunch package, its mutation spec and the Windows workflow, re-read at 446ceaa76f9f:
- LaunchSchema = "cell-launch-v1" @ tools/desk/internal/celllaunch/spec.go:18
- SessionSchema = "cell-session-v1" @ spec.go:19
- MaxRecordBytes = 128 * 1024 @ spec.go:20
- namePattern = ^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$ @ spec.go:23
- fullID = ^[a-f0-9]{64}$ @ spec.go:24
- publicEnv (25 names) @ spec.go:109-117
- control-character bound r < 32 or r == 127 @ spec.go:159
- reserved basenames CON, PRN, AUX, NUL, and COM or LPT followed by '1'..'9' @ session.go:26-27
- mutation suite timeout 60s @ mutations.json:2
- workflow timeout-minutes: 10 and go-version '1.27.2' @ .github/workflows/celllaunch-windows.yml:20 and :37

Ranked by consequence, highest first: fullID (custody binding of launch bytes, container identity and policy digest), then publicEnv (secret boundary of the serialized env), then the reserved-basename guard (Windows device aliasing of the spec reference), then MaxRecordBytes. The timeouts and toolchain pin are reversible operational knobs.

RISK-VALUE: DERIVED — fullID = ^[a-f0-9]{64}$ @ tools/desk/internal/celllaunch/spec.go:24 — it gates the reference digest compared with hex.EncodeToString(sha256.Sum256(data)) at session.go:40-41, and the container ID and policy digest at session.go:128. A SHA-256 digest is 32 bytes, so lowercase hex gives exactly 64 characters; a full Docker container ID is likewise 64 lowercase hex. The pattern admits every honest value and no short or mixed-case form.
RISK-VALUE: DERIVED — publicEnv = {HOME, USERPROFILE, SYSTEMROOT, WINDIR, APPDATA, LOCALAPPDATA, PATH, PATHEXT, TEMP, TMP, TMPDIR, LANG, TERM, KUBECONFIG, ASSAY_CONFIG_HOME, GH_CONFIG_DIR, GIT_CONFIG_GLOBAL, GIT_CONFIG_NOSYSTEM, GIT_TERMINAL_PROMPT, CODEX_HOME, CLAUDE_CONFIG_DIR, DESK_LOOP, DESK_SESSION, DESK_ROOTS, ASSAY_COCKPIT} @ tools/desk/internal/celllaunch/spec.go:109-117 — each name carries a location, locale, terminal or role selector, never a credential value; token-bearing names (GH_TOKEN, GITHUB_TOKEN and the like) are absent, which matches the Task's rule that a serializable env map holds no secret values.
RISK-VALUE: NAMED, NOT DERIVED — reserved basenames, COM or LPT digit range '1'..'9' @ tools/desk/internal/celllaunch/session.go:27 — current Microsoft file-naming guidance also lists COM0 and LPT0. Whether native Windows path resolution treats them as devices could not be measured on this darwin host. namePattern is ASCII-only, so the superscript-digit forms are already excluded.
RISK-VALUE: NAMED, NOT DERIVED — MaxRecordBytes = 128 * 1024 @ tools/desk/internal/celllaunch/spec.go:20 — a reversible input-size cap; the brief gives no sizing basis to derive it from.

**VERIFY: BLOCKED** — environment: rows 1, 2, 3, 5 need a native Windows amd64 host with pwsh at merged main (medici-finance/assay#2045). Row 5 also cannot pass as written on merged main on any host (medici-finance/assay#2045, medici-finance/assay#1915). Rows 4 and 6 pass; no row failed.

### Non-implementer verifier run — 2026-10-16 claude-opus-5-5 verifier at 78c9fa520ce3 (2/6 pass; rows 1, 2, 3, 5 could-not-check, no native Windows pwsh host)

Verification-Attestation: medici-finance/assay#3186 run=d9eb4bf5fad2f77750bf93507b62ae06e892ecc92fd55cee722ef6c6be93d4e4 source=78c9fa520ce32cabd516bb4a3a656e023656604d brief=docs/streams/cellctl-windows/brief-00-launch-session-contract.md model=claude-opus-5-5 tier=any

Fresh dispatched verifier, not the implementer. Admitted by the dispatcher check (exit 0, binding above) before any row ran. Host darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.45; PowerShell (pwsh) is not installed and the host is not Windows. Every row ran from tools/desk on merged main 78c9fa520ce3 with KUBECONFIG=/dev/null, GIT_CONFIG_NOSYSTEM=1, the real Go caches passed explicitly, a throwaway HOME and TMPDIR on a short temp path outside the home, and no forge token in the environment. Expected outcomes were written from the Verify table before earlier Evidence was read. Since the previous pass (446ceaa76f9f) the celllaunch package, the celllaunch-windows workflow, docs/cellctl-windows.md and the muhar harness are byte-unchanged; tools/desk go.mod and cmd/cellctl moved (23 files), which row 4 covers.


Risk-bearing value. Frontmatter risk is present, with every field "no" (irreversible: no; gate: model). The implementing change touches .github/workflows/, a base risk-path trigger, so the enumeration ran. It covered the literals the implementing change introduced in the celllaunch package and the Windows workflow, re-read at 78c9fa520ce3: LaunchSchema = "cell-launch-v1" @ tools/desk/internal/celllaunch/spec.go:18; SessionSchema = "cell-session-v1" @ spec.go:19; MaxRecordBytes = 128 * 1024 @ spec.go:20; namePattern = ^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$ @ spec.go:23; fullID = ^[a-f0-9]{64}$ @ spec.go:24; publicEnv (25 names) @ spec.go:109-117; control-character bound r < 32 or r == 127 @ spec.go:159; reserved basenames CON, PRN, AUX, NUL, and COM or LPT followed by '1'..'9' @ session.go:26-27; workflow permissions contents: read @ .github/workflows/celllaunch-windows.yml:15; persist-credentials: false @ :33; checkout action pinned to commit 3d3c42e5aac5 @ :30; timeout-minutes: 10 @ :20; go test -timeout=60s @ :70. Ranked by consequence: fullID and publicEnv (custody and secret boundary), then the workflow token scope, then the reserved-basename guard, then MaxRecordBytes. The timeouts and pins are reversible operational knobs. Nothing here is irreversible: each value changes with an edit and a release.

RISK-VALUE: DERIVED — fullID = ^[a-f0-9]{64}$ @ tools/desk/internal/celllaunch/spec.go:24 — a SHA-256 digest is 32 bytes, so its lowercase hex encoding is exactly 64 characters, and a full Docker container ID is also 64 lowercase hex. The pattern accepts every honest value and rejects short or mixed-case forms.
RISK-VALUE: DERIVED — publicEnv @ tools/desk/internal/celllaunch/spec.go:109-117 — every name selects a location, locale, terminal or role. None of them carries a credential value, and token names such as GH_TOKEN and GITHUB_TOKEN are absent. This matches the Task's rule that a serializable env map holds no secret values. Row 6's "ambient environment forwarded" mutation is caught.
RISK-VALUE: DERIVED — permissions: contents: read @ .github/workflows/celllaunch-windows.yml:15 — the job only checks out the pull-request head and runs go test, so it needs read access and nothing more. It triggers on pull_request, not pull_request_target, and sets persist-credentials: false at :33, so the token is not left behind in the checkout.
RISK-VALUE: NAMED, NOT DERIVED — reserved basenames, COM or LPT digit range '1'..'9' @ tools/desk/internal/celllaunch/session.go:27 — this set is the same as the ASCII part of the Go 1.27.2 standard library's isReservedBaseName (internal/filepathlite/path_windows.go:128-147: CON, PRN, AUX, NUL, COM1-9, LPT1-9). namePattern rules out the superscript-digit and CONIN$/CONOUT$ forms. Current Microsoft file-naming guidance also lists COM0 and LPT0, and whether native Windows treats those as devices could not be measured on this darwin host.

**VERIFY: BLOCKED** — environment: rows 1, 2, 3, 5 need a native Windows amd64 host with pwsh at merged main (medici-finance/assay#2045). Row 5 also cannot pass as written on merged main on any host (medici-finance/assay#2045, medici-finance/assay#1915). Rows 4 and 6 pass; no row failed.

### Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 116a2f1494fc (2/6 pass; rows 1, 2, 3, 5 could-not-check, no native Windows pwsh host)

Verification-Attestation: medici-finance/assay#3933 run=18e3a5467feaffa98953d9fe5b12e4a2fd8eb6c01418268b2768640fa486fec4 source=116a2f1494fca6c97209f10883861467f729216d brief=docs/streams/cellctl-windows/brief-00-launch-session-contract.md model=claude-opus-5-5 tier=strong

Fresh dispatched verifier, not the implementer. Admitted by the dispatcher check (exit 0, binding above) before any row ran. Host darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.54; PowerShell (pwsh) is not installed and the host is not Windows. Every row ran from tools/desk on merged main 116a2f1494fc with KUBECONFIG=/dev/null, GIT_CONFIG_NOSYSTEM=1, the real Go caches passed explicitly, a throwaway HOME and TMPDIR in a fresh mktemp -d dir outside the home, and no forge token in the environment. Since the previous pass (78c9fa520ce3) the celllaunch package, the celllaunch-windows workflow and docs/cellctl-windows.md are byte-unchanged; the muhar harness (12 files) and cmd/cellctl, internal/cellcontainer and go.mod (40 files) moved, which rows 6 and 4 cover. Two earlier row-4 attempts in this pass were invalidated by this verifier's own temp-dir choice and are not counted either way: one used a temp path too long for a unix socket bind (comms tests failed with "bind: invalid argument", then the package hit the 10m test timeout under host load average near 100), one used a temp dir under the symlinked system temp root (TestFixturePolicyControl refused "cache path contains a non-directory or symlink"). The recorded row-4 result is the third run, in a short non-symlinked fresh mktemp -d dir, run alone.


Native Windows witness status. The celllaunch-windows workflow still triggers on pull_request only, so no run exists at this merged-main source; nothing from a pull-request head run is counted toward any row.

Risk-bearing value. Frontmatter risk is present, with every field "no" (irreversible: no; gate: model). The implementing change touches .github/workflows/, a base risk-path trigger, so the enumeration ran. It covered the literals the implementing change introduced in the celllaunch package and the Windows workflow, re-read at 116a2f1494fc (byte-unchanged since the previous pass): LaunchSchema = "cell-launch-v1" @ tools/desk/internal/celllaunch/spec.go:18; SessionSchema = "cell-session-v1" @ spec.go:19; MaxRecordBytes = 128 * 1024 @ spec.go:20; namePattern = ^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$ @ spec.go:23; fullID = ^[a-f0-9]{64}$ @ spec.go:24; publicEnv (25 names) @ spec.go:109-117; reserved basenames CON, PRN, AUX, NUL, and COM or LPT followed by '1'..'9' @ session.go:26-27; workflow permissions contents: read @ .github/workflows/celllaunch-windows.yml:15; persist-credentials: false @ :33; timeout-minutes: 10 @ :20; go test -timeout=60s @ :70. Ranked by consequence: fullID and publicEnv (custody and secret boundary), then the workflow token scope, then the reserved-basename guard, then MaxRecordBytes. The timeouts are reversible operational knobs. Nothing here is irreversible: each value changes with an edit and a release.

RISK-VALUE: DERIVED — fullID = ^[a-f0-9]{64}$ @ tools/desk/internal/celllaunch/spec.go:24 — a SHA-256 digest is 32 bytes, so its lowercase hex encoding (hex.EncodeToString of sha256.Sum256, compared at session.go:40-41) is exactly 64 characters; a full Docker container ID is also 64 lowercase hex. The pattern accepts every honest value and rejects short or mixed-case forms.
RISK-VALUE: DERIVED — publicEnv @ tools/desk/internal/celllaunch/spec.go:109-117 — every name selects a location, locale, terminal or role; none carries a credential value, and token names such as GH_TOKEN and GITHUB_TOKEN are absent, matching the Task's rule that a serializable env map holds no secret values. Row 6's "ambient environment forwarded" mutation is caught.
RISK-VALUE: DERIVED — permissions: contents: read @ .github/workflows/celllaunch-windows.yml:15 — the job only checks out the pull-request head and runs go test, so read access is sufficient; it triggers on pull_request, not pull_request_target, and sets persist-credentials: false at :33.
RISK-VALUE: NAMED, NOT DERIVED — reserved basenames, COM or LPT digit range '1'..'9' @ tools/desk/internal/celllaunch/session.go:27 — matches the ASCII part of the Go 1.27.2 standard library's reserved-name set; current Microsoft file-naming guidance also lists COM0 and LPT0, and whether native Windows treats those as devices could not be measured on this darwin host.

**VERIFY: BLOCKED** — environment: rows 1, 2, 3, 5 need a native Windows amd64 host with pwsh at merged main (medici-finance/assay#2045). Row 5 also cannot pass as written on merged main on any host (medici-finance/assay#2045, medici-finance/assay#1915). Rows 4 and 6 pass; no row failed.
### Non-implementer verifier run — 2026-10-27 claude-opus-5-5 verifier at b1d3c0a44a01 (2/6 pass; rows 1, 2, 3, 5 could-not-run, no native Windows pwsh host)

Verification-Attestation: medici-finance/assay#4635 run=ed02864128b1fd48ea804f57447201362669e67cdf489a8496165bfe68169106 source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 brief=docs/streams/cellctl-windows/brief-00-launch-session-contract.md model=claude-opus-5-5 tier=strong

Fresh dispatched verifier, not the implementer. Admitted by the dispatcher check (exit 0, binding above) before any row ran, and re-admitted (exit 0) before landing. Host darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.63; PowerShell (pwsh) is not installed and the host is not Windows. Rows ran on merged main b1d3c0a44a01 with KUBECONFIG=/dev/null, GIT_CONFIG_NOSYSTEM=1 and no forge token in the environment. Rows 1, 2, 3 and 5 are the statusgen verifyrun witness rows for this run (statusgen verifyrun --rows 1,2,3,5); statusgen dispatches pwsh rows only on Windows, so none of them executed. Rows 4 and 6 ran by hand from tools/desk, each command exactly as the Verify table writes it, with the real Go module and build caches, a throwaway HOME holding only a roster copy, and TMPDIR in a short non-symlinked scratch directory outside the home. They were not run through statusgen verifyrun because its built-in admission step mints the verifier App token, which a throwaway HOME cannot do, and Go tests here run only under a throwaway HOME. Since the previous pass (116a2f1494fc) the celllaunch package and docs/cellctl-windows.md are byte-unchanged; the celllaunch-windows workflow changed one line (setup-go go-version 1.27.2 to 1.27.3); the muhar harness changed two files (README and one test anchor); cmd/cellctl, internal/cellcontainer and go.mod moved (56 files), which row 4 covers.


Supplemental host observations (no acceptance credit). On this darwin host the same go test selections as rows 1 to 3 each exited 0 with exactly one PASS line and no SKIP line: "--- PASS: TestLaunchSpecRoundTrip (0.02s)", "--- PASS: TestSessionRecordRefusal (0.00s)", "--- PASS: TestLaunchSpecCustody (0.04s)". Row 5's statusgen command under sh with the row's own base (the merge-base of origin/main and HEAD is b1d3c0a44a01 itself) exited 2: "COULD-NOT-CHECK: assay:assay:cellctl-windows:00 is not in the diff against b1d3c0a44a01...". With the delivering change's parent ffdc7f69c8c3 as base it exited 0: "summary: 7 corroborated, 0 disproved, 0 unchecked". As written, row 5 cannot pass on merged main on any host (medici-finance/assay#2045, open).

Native Windows witness status. The celllaunch-windows workflow still triggers on pull_request only, so no run exists at this merged-main source; nothing from a pull-request head run is counted toward any row.

Risk-bearing value. Frontmatter risk is present, with every field "no" (irreversible: no; gate: model), and no Verify row carries a risk-bearing tag, so statusgen has no row for a fail-first witness. The delivering change touches .github/workflows/, a base risk-path trigger, so the enumeration ran. It covered the literals the delivering change introduced in the celllaunch package and the Windows workflow, plus the one value changed since the previous pass, re-read at b1d3c0a44a01: LaunchSchema = "cell-launch-v1" @ tools/desk/internal/celllaunch/spec.go:18; SessionSchema = "cell-session-v1" @ spec.go:19; MaxRecordBytes = 128 * 1024 @ spec.go:20; namePattern = ^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$ @ spec.go:23; fullID = ^[a-f0-9]{64}$ @ spec.go:24; publicEnv (25 names) @ spec.go:109-117; control-character bound r < 32 or r == 127 @ spec.go:159; reserved basenames CON, PRN, AUX, NUL, and COM or LPT followed by '1'..'9' @ session.go:26-27; workflow permissions contents: read @ .github/workflows/celllaunch-windows.yml:15; timeout-minutes: 10 @ :20; persist-credentials: false @ :33; go-version: '1.27.3' @ :37 (changed from 1.27.2 since the previous pass); go test -timeout=60s @ :70. Ranked by consequence: fullID and publicEnv (custody and secret boundary), then the workflow token scope, then the reserved-basename guard, then MaxRecordBytes. The timeouts and the toolchain pin are reversible operational knobs. Nothing here is irreversible: each value changes with an edit and a release.

RISK-VALUE: DERIVED — fullID = ^[a-f0-9]{64}$ @ tools/desk/internal/celllaunch/spec.go:24 — a SHA-256 digest is 32 bytes, so its lowercase hex encoding is exactly 64 characters, and a full Docker container ID is also 64 lowercase hex. The pattern accepts every honest value and rejects short or mixed-case forms.
RISK-VALUE: DERIVED — publicEnv @ tools/desk/internal/celllaunch/spec.go:109-117 — every name selects a location, locale, terminal or role; none carries a credential value, and token names such as GH_TOKEN and GITHUB_TOKEN are absent, matching the Task's rule that a serializable env map holds no secret values. Row 6's "ambient environment forwarded" mutation is caught.
RISK-VALUE: DERIVED — permissions: contents: read @ .github/workflows/celllaunch-windows.yml:15 — the job only checks out the pull-request head and runs go test, so read access is enough; it triggers on pull_request, not pull_request_target, and sets persist-credentials: false at :33.
RISK-VALUE: NAMED, NOT DERIVED — reserved basenames, COM or LPT digit range '1'..'9' @ tools/desk/internal/celllaunch/session.go:27 — matches the ASCII part of the Go standard library's reserved-name set; current Microsoft file-naming guidance also lists COM0 and LPT0, and whether native Windows treats those as devices could not be measured on this darwin host.

**VERIFY: BLOCKED** — environment: rows 1, 2, 3, 5 need a native Windows amd64 host with pwsh at merged main (medici-finance/assay#2045). Row 5 also cannot pass as written on merged main on any host (medici-finance/assay#2045). Rows 4 and 6 pass; no row failed.
RISK-VALUE: DERIVED — fullID = ^[a-f0-9]{64}$ @ tools/desk/internal/celllaunch/spec.go:24 — a SHA-256 digest is 32 bytes, so its lowercase hex encoding is exactly 64 characters, and a full Docker container ID is also 64 lowercase hex. The pattern accepts every honest value and rejects short or mixed-case forms.
RISK-VALUE: DERIVED — publicEnv @ tools/desk/internal/celllaunch/spec.go:109-117 — every name selects a location, locale, terminal or role; none carries a credential value, and token names such as GH_TOKEN and GITHUB_TOKEN are absent, matching the Task's rule that a serializable env map holds no secret values. Row 6's "ambient environment forwarded" mutation is caught.
RISK-VALUE: DERIVED — permissions: contents: read @ .github/workflows/celllaunch-windows.yml:15 — the job only checks out the pull-request head and runs go test, so read access is enough; it triggers on pull_request, not pull_request_target, and sets persist-credentials: false at :33.
RISK-VALUE: NAMED, NOT DERIVED — reserved basenames, COM or LPT digit range '1'..'9' @ tools/desk/internal/celllaunch/session.go:27 — matches the ASCII part of the Go standard library's reserved-name set; current Microsoft file-naming guidance also lists COM0 and LPT0, and whether native Windows treats those as devices could not be measured on this darwin host.

**VERIFY: BLOCKED** — environment: rows 1, 2, 3, 5 need a native Windows amd64 host with pwsh at merged main (medici-finance/assay#2045). Row 5 also cannot pass as written on merged main on any host (medici-finance/assay#2045). Rows 4 and 6 pass; no row failed.

### Non-implementer verifier run — 2026-10-29 claude-opus-5-5 verifier at 499bc4184905 (2/6 pass; rows 1, 2, 3, 5 could-not-run, no native Windows pwsh host)

Fresh dispatched verifier, not the implementer. Admitted by the dispatcher check (exit 0; the Verification-Attestation binding is the line under the witness table below) before any row ran, and re-admitted before return. Host darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.65; PowerShell (pwsh) is not installed and the host is not Windows. No row is class check:ci (every Class cell is check with tags), so no container bracket applies. Rows ran on merged main 499bc4184905 with KUBECONFIG=/dev/null, GIT_CONFIG_NOSYSTEM=1 and no forge token in the environment. Rows 1, 2, 3 and 5 are the statusgen verifyrun witness rows below (statusgen verifyrun --rows 1,2,3,5); statusgen dispatches pwsh rows only on Windows, so none of them executed. Rows 4 and 6 ran by hand from tools/desk, each command exactly as the Verify table writes it, with the real Go module and build caches, a throwaway HOME holding only a roster copy and no forge token. They are not verifyrun witness rows because verifyrun runs every row at the repository root, while the Verify table states its commands run from tools/desk: a verifyrun dry run of rows 4 and 6 exited 1 for both, and the same row-4 command at the repository root prints "go: go.mod file not found in current directory or any parent directory". Since the previous pass (b1d3c0a44a01) the celllaunch package, the celllaunch-windows workflow and docs/cellctl-windows.md are byte-unchanged; the muhar harness changed three files (main.go and two test files), which row 6 covers; cmd/cellctl, internal/cellcontainer and go.mod moved (23 files), which row 4 covers. The delivering change is the squash merge 2a6460e85c78 (PR #1999), whose parent is ffdc7f69c8c3.

Verification-Attestation: medici-finance/assay#4858 run=b3ee88f5951688ef10d1cc010f4dfe977a24089bb790a70a3cd8ccf1a6018e53 source=499bc41849052646b5682f96c6f29ac30a103c5c brief=docs/streams/cellctl-windows/brief-00-launch-session-contract.md model=claude-opus-5-5 tier=strong

Rows 4 and 6, hand-recorded from tools/desk (not verifyrun witness rows, for the reason above):


One earlier row-4 attempt in this pass is invalidated by this verifier's own temp-directory choice and is not counted either way: with the default task temp directory, TestTwoSessionsCommsHelloRoundTrip failed with "bind: invalid argument" because the gateway socket path exceeded the unix socket path limit, and every other test passed. The recorded row-4 result is the second run, with TMPDIR set to a short, non-symlinked temp directory outside the home.

Supplemental host observations (no acceptance credit). On this darwin host the same go test selections as rows 1 to 3 each exited 0 with exactly one PASS line and no SKIP line: "--- PASS: TestLaunchSpecRoundTrip (0.07s)", "--- PASS: TestSessionRecordRefusal (0.01s)", "--- PASS: TestLaunchSpecCustody (0.10s)". Row 5's statusgen command under sh with the row's own base (the merge-base of origin/main and HEAD is 499bc4184905 itself) exited 2: "COULD-NOT-CHECK: assay:assay:cellctl-windows:00 is not in the diff against 499bc41849052646b5682f96c6f29ac30a103c5c". With the delivering change's parent ffdc7f69c8c3 as base it exited 0: "summary: 7 corroborated, 0 disproved, 0 unchecked". As written, row 5 cannot pass on merged main on any host (medici-finance/assay#2045, open).

Native Windows witness status. The celllaunch-windows workflow still triggers on pull_request only, so no run exists at this merged-main source; nothing from a pull-request head run is counted toward any row.

Risk-bearing value. Frontmatter risk is present, with every field "no" (irreversible: no; gate: model), and no Verify row carries a risk-bearing tag. The delivering change touches .github/workflows/, a base risk-path trigger, so the enumeration ran. It covered the literals the delivering change introduced in the celllaunch package and the Windows workflow, re-read at 499bc4184905 (byte-unchanged since the previous pass): LaunchSchema = "cell-launch-v1" @ tools/desk/internal/celllaunch/spec.go:18; SessionSchema = "cell-session-v1" @ spec.go:19; MaxRecordBytes = 128 * 1024 @ spec.go:20; namePattern = ^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$ @ spec.go:23; fullID = ^[a-f0-9]{64}$ @ spec.go:24; publicEnv (25 names) @ spec.go:109-117; control-character bound r < 32 or r == 127 @ spec.go:159; reserved basenames CON, PRN, AUX, NUL, and COM or LPT followed by '1'..'9' @ session.go:26-27; workflow permissions contents: read @ .github/workflows/celllaunch-windows.yml:15; timeout-minutes: 10 @ :20; persist-credentials: false @ :33; go-version: '1.27.3' @ :37; go test -timeout=60s @ :70. Ranked by consequence: fullID and publicEnv (custody and secret boundary), then the workflow token scope, then the reserved-basename guard, then MaxRecordBytes. The timeouts and the toolchain pin are reversible operational knobs. Nothing here is irreversible: each value changes with an edit and a release.

### Non-implementer verifier run — 2026-11-06 claude-opus-5-5 verifier at 7ded00183785 (2/6 pass; rows 1, 2, 3, 5 not run, no native Windows pwsh host)

Fresh dispatched verifier, not the implementer. Admitted by the dispatcher check (deskdispatch --check-verifier exit 0, run 6247a93f9d3e, model claude-opus-5-5, tier strong; the Verification-Attestation binding is the line under the witness table below) before any row ran. Host darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.75; PowerShell (pwsh) is not installed and the host is not Windows. No row is class check:ci (every Class cell is check with tags), so no container bracket applies. Rows ran on merged main 7ded001837854dcc54ac5a242a4a28235064770e with KUBECONFIG=/dev/null and no forge token variable in the environment. Rows 1, 2, 3 and 5 are the statusgen verifyrun witness rows below (statusgen verifyrun --rows 1,2,3,5, normal HOME); statusgen dispatches pwsh rows only on Windows, so none of them executed. Rows 4 and 6 ran by hand from tools/desk, each command exactly as the Verify table writes it, with the real Go module and build caches, a throwaway HOME holding only a roster copy, and TMPDIR set to a short canonical scratch directory outside the home. They are not verifyrun witness rows because verifyrun v1.0.75 still runs every row at the repository root while the Verify table states its commands run from tools/desk: a verifyrun fail-first dry run of the whole table recorded rows 4 and 6 as fail exit=1, and the same two commands at the repository root print "go: go.mod file not found in current directory or any parent directory". Since the previous pass (499bc4184905) the celllaunch package gained authority.go (from the separate offline local authority change a1b85f165, not this item's diff), docs/cellctl-windows.md changed one paragraph to record the retired native-Windows workflow (#4106), and the celllaunch-windows workflow file no longer exists. The delivering change is the squash merge 2a6460e85c78 (PR #1999), whose parent is ffdc7f69c8c3.

Rows 4 and 6, hand-recorded from tools/desk on 2026-11-06 by assay-verifier-app[bot] at 7ded001837854dcc54ac5a242a4a28235064770e (claude-opus-5-5 verifier); recorded as prose, not as Evidence table rows, because they are not verifyrun witness rows (reason above):

- Row 4, `go test ./cmd/cellctl ./internal/cellcontainer -count=1`, expect exit 0 on Unix: pass exit=0, "ok .../tools/desk/cmd/cellctl 174.002s" and "ok .../tools/desk/internal/cellcontainer 0.211s".
- Row 6, `go run ./cmd/muhar -spec internal/celllaunch/mutations.json`, expect exit 0 with baseline green, control caught, seven mutations caught and no survivors: pass exit=0, "Harness healthy: baseline GREEN, positive control CAUGHT."; caught: permitted launch equality removed, process identity comparison removed, console identity comparison removed, container identity comparison removed, duplicate JSON guard removed, ambient environment forwarded, reserved device basename guard removed; "Totals: 7 caught, 0 NOT CAUGHT, 0 could-not-mutate."

One earlier row-4 attempt in this pass is discarded as an environment fault of this verifier's own temp-directory spelling and is not counted either way: with TMPDIR spelled under /tmp (a symlink to /private/tmp on darwin), TestFixturePolicyControl failed with "cache path contains a non-directory or symlink: /tmp" and every other test passed. The recorded row-4 result is the rerun with TMPDIR spelled as the canonical /private/tmp path of the same scratch directory.

Verification-Attestation: medici-finance/assay#5570 run=6247a93f9d3e80dc5e1766dc54fe5703b2255ada2df40adef4cd073c5387572f source=7ded001837854dcc54ac5a242a4a28235064770e brief=docs/streams/cellctl-windows/brief-00-launch-session-contract.md model=claude-opus-5-5 tier=strong

Supplemental host observations (no acceptance credit). On this darwin host the same go test selections as rows 1 to 3, run from tools/desk, each exited 0 with exactly one PASS line and no SKIP line: "--- PASS: TestLaunchSpecRoundTrip (0.02s)", "--- PASS: TestSessionRecordRefusal (0.00s)", "--- PASS: TestLaunchSpecCustody (0.03s)". Row 5's statusgen command under sh from tools/desk with the row's own base (the merge-base of origin/main and HEAD is 7ded00183785 itself) exited 2, reporting that "assay:assay:cellctl-windows:00 is not in the diff against 7ded001837854dcc54ac5a242a4a28235064770e" and that no entry was corroborated or disproved. With the delivering change's parent ffdc7f69c8c3 as base it exited 0: "summary: 6 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing". As written, row 5 cannot pass on merged main on any host (medici-finance/assay#2045). Separately, row 4's TestFixturePolicyControl refuses a t.TempDir() whose path passes through a symlinked component (observed with TMPDIR under /tmp); this is a test-portability observation for darwin hosts whose temp directory is reached through a symlink, not a row-4 obligation, and it is recorded here so it can be routed.

Table audit. statusgen verifyrun --check exited 2: "0 pass, 2 fail, 4 could-not-run/missing (of 6 Verify rows)". Its row 4 and row 6 fail entries come from the newest verifyrun witness rows for those IDs, the 2026-10-11 repository-root run at bfef0dab238a (Output sha256:f718031b71a6, the same output hash this pass's repository-root dry run produced for both rows); hand-recorded rows carry no output hash and are outside its audit. They reflect the repository-root working directory, not an observed product failure.

Native Windows witness status. The celllaunch-windows workflow was retired (#4106) and its file is absent at this source, so no native Windows run exists for rows 1, 2, 3 and 5; nothing from any earlier pull-request head run is counted toward any row.

Risk-bearing value. Frontmatter risk is present, with every field "no" (irreversible: no; gate: model), and no Verify row carries a risk-bearing tag, so the fail-first dry run printed "--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base" and there is no risk row for a fail-first witness. The enumeration still ran, over the literals the delivering change introduced in the celllaunch package, re-read at 7ded00183785: LaunchSchema = "cell-launch-v1" @ tools/desk/internal/celllaunch/spec.go:18; SessionSchema = "cell-session-v1" @ spec.go:19; MaxRecordBytes = 128 * 1024 @ spec.go:20; namePattern = ^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$ @ spec.go:23; fullID = ^[a-f0-9]{64}$ @ spec.go:24; publicEnv (25 names) @ spec.go:109-117; validOS windows, darwin, linux @ spec.go:150; control-character bound r < 32 or r == 127 @ spec.go:159; reserved basenames CON, PRN, AUX, NUL, and COM or LPT followed by '1'..'9' @ tools/desk/internal/celllaunch/session.go:26-27. The workflow literals listed by earlier passes no longer exist (file retired). Outside this item's diff, the later authority.go adds "cell-authority-launch-v1" and the endpoint prefix "unix:///" @ tools/desk/internal/celllaunch/authority.go:32 and OS "linux" @ authority.go:64; they belong to that change's own brief and are listed only for completeness. Ranked by consequence: fullID and publicEnv (custody and secret boundary), then the reserved-basename guard, then the control-character bound, then MaxRecordBytes. Nothing here is irreversible: each value changes with an edit and a release.

RISK-VALUE: DERIVED — fullID = ^[a-f0-9]{64}$ @ tools/desk/internal/celllaunch/spec.go:24 — a SHA-256 digest is 32 bytes, so its lowercase hex encoding is exactly 64 characters, and a full Docker container ID is also 64 lowercase hex. The pattern accepts every honest value and rejects short or mixed-case forms.
RISK-VALUE: DERIVED — publicEnv (25 names) @ tools/desk/internal/celllaunch/spec.go:109-117 — every name selects a location, locale, terminal, configuration directory or role; none is a variable whose value is itself a secret, and secret-valued names such as GH_TOKEN and GITHUB_TOKEN are absent, matching the Task's rule that a serializable env map holds no secret values. The configuration-directory names carry a path, not a secret, and their values still need the independently built Permit. Row 6's "ambient environment forwarded" mutation is caught.
RISK-VALUE: DERIVED — control-character bound r < 32 or r == 127 @ tools/desk/internal/celllaunch/spec.go:159 — ASCII C0 controls are exactly 0 to 31 and DEL is 127, so NUL, newline and carriage return are refused in validated strings; the boundary is argv, not shell text, so the C1 range needs no separate bound for code execution.
RISK-VALUE: NAMED, NOT DERIVED — reserved basenames, COM or LPT digit range '1'..'9' @ tools/desk/internal/celllaunch/session.go:27 — matches the ASCII part of the Go standard library's reserved-name set; current Microsoft file-naming guidance also lists COM0 and LPT0 and superscript-digit forms, and whether native Windows treats those as devices cannot be measured on this darwin host.

**VERIFY: BLOCKED** — environment: rows 1, 2, 3, 5 need a native Windows amd64 host with pwsh at merged main (medici-finance/assay#2045). Row 5 also cannot pass as written on merged main on any host (medici-finance/assay#2045). Rows 4 and 6 pass; no row failed.

## Review

Gate: **model**. Confirm scope, truthful native-runtime evidence, preserved security
boundaries and the failure cases above. No readiness or support claim from compilation alone.
