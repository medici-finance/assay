---
brief: assay:assay:windows-port:12
title: De-POSIX the desk-role skill prose, and close the two needs-port constants the install brief left behind
why: >-
  The desk roles are driven by prose the agent follows literally, and that prose still says
  `> /tmp/actions.json`, "mint the file per invocation (mktemp)", and `~/.config/assay/HEARTBEAT`
  as if every adopter had a POSIX shell. On native Windows the agent either fails the step or
  improvises — and improvisation in a role procedure is exactly what the skills exist to prevent.
  Two code constants brief 03 was meant to retire also survived: the push-guard shim is still
  `#!/bin/sh` exec-ing an absolute `/opt` path, and the release tool hard-codes
  `/opt/desk-tools/bin/desktoken`. Small, mechanical, and the last of the "audit said needs-port"
  rows that nothing else owns.
wave: 4
depends: ["windows-port/02", "windows-port/03"]
unblocks: ["windows-port/14"]
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [1435]
schema: brief-v2
authored: 2026-09-21 by the-desk (Bob) — windows-port authoring session, driver ask 2026-09-21
sources:
  - "plugins/assay/skills/pr-review-desk/SKILL.md:288-290 — `deskboard actions > /tmp/actions.json` … `reviewloop plan --actions /tmp/actions.json --prs /tmp/prs.json` (a /tmp path + a shell redirect, then read back by a verb)"
  - "plugins/assay/skills/pr-shepherd/SKILL.md:191 — 'Mint the file per invocation (`mktemp`)'"
  - "plugins/assay/skills/worker-desk/SKILL.md:452 — 'per-invocation `mktemp` body files'; :794 — `~/.config/assay/HEARTBEAT` (resolves on Windows via the home dir; the prose should say the config-home rule brief 02 ruled, not a literal)"
  - "tools/desk/hooks/pre-push — `#!/bin/sh` + `exec /opt/desk-tools/bin/deskpushguard \"$@\"` (Git-for-Windows runs sh hooks, the /opt target does not exist there); docs/streams/windows-port/portability-audit.md row 'pre-push shim' = needs-port/03"
  - "tools/desk/cmd/deskrelease/github.go:32 `const deskTokenPath = \"/opt/desk-tools/bin/desktoken\"` — audit row needs-port/03; maintainer-only tool, low adopter reach, still a literal"
  - "docs/streams/windows-port/brief-03-install-path.md (implemented) — shipped the installer; the two constants above are what it did not touch"
  - "plugins/assay/references/desk-shell.md — the neutral shell-mechanics reference the skill bodies defer to; the right home for a 'temp file / scratch path' mechanism statement so each skill says 'a per-invocation scratch file (desk-shell.md §scratch)' instead of `mktemp`"
  - "freshness-checked 2026-09-21 @ 56491ce (origin/main): all cited lines present as quoted"
exec-tier: any
domain: clear
consumers:
  - "plugins/assay/skills/pr-review-desk/SKILL.md, pr-shepherd/SKILL.md, worker-desk/SKILL.md (prose sites): follow-up windows-port/12 (this brief)"
  - "plugins/assay/references/desk-shell.md (new §scratch files + §config home): follow-up windows-port/12 (this brief)"
  - "tools/desk/hooks/pre-push (+ new pre-push.cmd or the Go `deskpushguard --hook-install` path that writes a platform-correct shim): follow-up windows-port/12 (this brief)"
  - "tools/desk/cmd/deskrelease/github.go:32 (resolve desktoken from PATH via exec.LookPath, fall back to the install dir the installer records): follow-up windows-port/12 (this brief)"
  - "docs/streams/windows-port/portability-audit.md (flip the two rows to works): follow-up windows-port/12 (this brief)"
  - ".claude/skills/author-brief/SKILL.md house copies in adopter repos: out-of-scope (the bundle re-syncs downstream per SYNC-FROM)"
version: 1
id: 68b6b898-f0a8-44c8-9b3a-bfd572e2cbb6
files:
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - plugins/assay/skills/pr-shepherd/SKILL.md
    - plugins/assay/skills/worker-desk/SKILL.md
    - plugins/assay/references/desk-shell.md
    - tools/desk/hooks/pre-push
    - tools/desk/cmd/deskpushguard
    - tools/desk/cmd/deskrelease/github.go
    - docs/streams/windows-port/portability-audit.md
    - changelog/windows-port-12-deposix.md
checks:
  - id: "1"
    class: host
    run: '{ test -s plugins/assay/skills/review-desk/SKILL.md && test -s plugins/assay/skills/pr-shepherd/SKILL.md && test -s plugins/assay/skills/worker-desk/SKILL.md; } && { grep -n -e ''mktemp'' -e ''/tmp/'' -e ''~/.config'' plugins/assay/skills/review-desk/SKILL.md plugins/assay/skills/pr-shepherd/SKILL.md plugins/assay/skills/worker-desk/SKILL.md | grep -vc ''desk-shell.md''; test $? -eq 1; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      Prose has no stray mechanism literals (every guard file must exist and be non-empty; a zero count makes grep -vc exit 1, so that exit is asserted explicitly instead of being swallowed by a trailing or-true):
      exit 0; output is `0` — every surviving mention points at the mechanism section (pre-delivery base prints `6` and exits 1)
  - id: "2"
    class: host
    run: grep -c -e '## Scratch files' -e '## Config home' plugins/assay/references/desk-shell.md
    expect:
      - {kind: lines, op: contains, value: "2"}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output is `2` (pre-delivery base prints `0`)
  - id: "3"
    class: host
    tags: [dereference]
    run: t=$(mktemp -d) && trap 'rm -rf "$t"' EXIT && (cd tools/desk && go build -o "$t/deskboard" ./cmd/deskboard) && "$t/deskboard" actions --help 2>&1 | grep -c -e '--out'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "1"}
    text: |-
      **DEREFERENCE — the documented flag exists on a tree-built binary** (not whatever deskboard binary is installed on the host):
      `>= 1` (pre-delivery base builds a `deskboard` with no `--out` flag and prints `0`)
  - id: "4"
    class: host
    run: 'cd tools/desk && go test -count=1 -v -run ''TestHookInstallUnix$'' ./cmd/deskpushguard/ | grep -c -e ''^--- PASS: TestHookInstallUnix '''
    expect:
      - {kind: lines, op: contains, value: "1"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      Hook install on unix (asserts the named test passed, so an absent test cannot pass vacuously):
      exit 0; output is `1` — the test writes `pre-push` with `#!/bin/sh` and no `/opt` literal (uses `command -v deskpushguard`); pre-delivery base prints `0`
  - id: "5"
    class: host
    run: 'cd tools/desk && GOOS=windows go vet ./cmd/deskpushguard/ && go test -count=1 -v -run ''TestHookInstallWindows$'' ./cmd/deskpushguard/ | grep -c -e ''^--- PASS: TestHookInstallWindows '''
    expect:
      - {kind: lines, op: contains, value: "1"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      Hook install for a windows target, runnable on ANY host (writeHooks takes the target OS as a parameter, so the test needs no Windows host; a GOOS=windows vet proves the package cross-compiles for windows without trying to execute a foreign binary):
      exit 0; output is `1` — writes the `pre-push.cmd` pair; pre-delivery base prints `0`. Running the shim under real Windows is row 12; no CI job runs it there, because the Windows CI leg was retired (medici-finance/assay#4106)
  - id: "6"
    class: host
    run: f=tools/desk/cmd/deskrelease; git grep -q -F -e 'var ownProgram = deskkit.OwnProgram' HEAD -- $f/github.go && git grep -q -F -e 'ownProgram("desktoken")' HEAD -- $f/github.go && ! git grep -n -e 'LookPath' HEAD -- $f ':!*_test.go' && ! git grep -n -e '"/opt/desk-tools' HEAD -- $f ':!*_test.go'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      The deskrelease tool carries no hardcoded /opt/desk-tools literal, and its desktoken resolution reaches a PATH lookup only as the fallback after a binary beside the running tool (positive control first, so an empty or moved file cannot pass; this row checks the lookup is present, not its order):
      (silent on success). Pre-delivery base fails the first clause: `github.go:32: const deskTokenPath = "/opt/desk-tools/bin/desktoken"` and no `exec.LookPath`. Scope is `deskrelease` only, which is what this brief closes; other `/opt/desk-tools` defaults elsewhere in `tools/desk` (cellctl's Linux-only cell tooling, and `deskkit`'s hotfix overlay added after this brief's delivery) are env-overridable Unix-only defaults outside this brief's `files:` and are tracked on medici-finance/assay#5011
  - id: "7"
    class: host
    run: 'cd tools/skillslint && go test -count=1 -v -run ''TestPosixTokenRow$'' ./... | grep -c -e ''^--- PASS: TestPosixTokenRow '''
    expect:
      - {kind: lines, op: contains, value: "1"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      skillslint row fires on a planted token (fail-first fixture; asserts the named test passed):
      exit 0; output is `1` (pre-delivery base prints `0`; a never-matching `posixTokenPattern` reddens the fixture with `notices = 0, want 3`)
  - id: "8"
    class: host
    tags: [risk-bearing]
    run: grep -c -F -e 'deskboard actions --out' plugins/assay/skills/review-desk/SKILL.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **Prose-to-verb tie-out — the rewritten step names the verb and flag row 3 proves exist**:
      `>= 1` (pre-delivery base prints `0`). The live end-to-end drive of that step needs a forge identity and is row 13
  - id: "9"
    class: host
    run: grep -c -F -e 'windows-port/12 (closed)' docs/streams/windows-port/portability-audit.md
    expect:
      - {kind: lines, op: contains, value: "2"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      Both portability-audit rows this brief closes are flipped and cite it (push-guard shim, deskrelease desktoken path):
      exit 0; output is `2` (pre-delivery base prints `0`, both rows still `needs-port`)
  - id: "10"
    class: ci
    run: 't=$(mktemp -d) && trap ''rm -rf "$t"'' EXIT && (cd tools/skillslint && go build -o "$t/skillslint" .) && "$t/skillslint" --root . 2>&1 | grep -c -e ''^POSIX-TOKEN: PASS'''
    expect:
      - {kind: lines, op: contains, value: "1"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      skillslint runs for real over the tree and its POSIX-token row reports PASS (the whole-tree statusgen lint this row used to run is red offline for an unrelated stream, medici-finance/assay#4823, and cannot tell this brief's delivery from its base):
      exit 0; output is `1` (pre-delivery base has no such lint and prints `0`)
  - id: "11"
    class: host
    tags: [mutation, risk-bearing]
    run: 'cd tools/desk && go test -count=1 -v -run ''TestHookInstallIdempotentAndForeignRefusal$'' ./cmd/deskpushguard/ | grep -c -e ''^--- PASS: TestHookInstallIdempotentAndForeignRefusal '''
    expect:
      - {kind: lines, op: contains, value: "1"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **Mutation — the foreign-hook control reddens**:
      exit 0; output is `1` — the test plants a foreign (non-`deskpushguard`) `pre-push` hook and asserts `writeHooks` REFUSES to overwrite it without `--force`, then asserts it succeeds and overwrites WITH `--force`; pre-delivery base prints `0`. Mutating `hookinstall.go`'s `if force {` to `if true || force {` reddens it with `writeHooks over a foreign hook without --force should refuse, got no error`
  - id: "12"
    class: human
    target: '**PRODUCTION-ONLY — real Windows host**: on native Windows with Git for Windows, `deskpushguard hook-install` writes `.githooks/pre-push` and `pre-push.cmd`, and a real `git push` fires the hook and runs `deskpushguard.exe` from PATH. Not checkable offline or on a non-Windows host (row 5 covers the file content for a windows target, not git''s hook dispatch under Windows). The Windows CI leg that could once have run it was retired (medici-finance/assay#4106), so native Windows execution is not CI-proven and this row needs a person on a Windows host'
    text: the push is refused or passed by `deskpushguard.exe`, not by a missing-shim error
  - id: "13"
    class: human
    tags: [flow, risk-bearing]
    run: 't=$(mktemp -d) && trap ''rm -rf "$t"'' EXIT && deskboard actions --out "$t/actions.json" && reviewloop plan --actions "$t/actions.json" > "$t/plan.txt" && grep -c -e ''^dispositions: '' "$t/plan.txt"'
    expect:
      - {kind: lines, op: contains, value: "1"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **PRODUCTION-ONLY — live flow**: follow pr-review-desk SKILL.md's rewritten step with a real identity that can read open PRs on every watched repo: [command] (needs a live forge identity; unreachable from an offline verifier, medici-finance/assay#4159)
      exit 0; output is `1` — the plan read the live board and printed its one dispositions line (a could-not-check idle gate exits 6 before the grep runs)
  - id: Q1
    class: model
    target: Does the push guard run in every worktree after the documented installation? A good answer follows that installation in a fresh repository, pushes from a linked worktree, and names the test that does the same.
  - id: F2
    class: model
    target: 'Do checks 7 and 11 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 7: a never-matching `posixTokenPattern` reddens the fixture with `notices = 0, want 3`. Check 11: Mutating `hookinstall.go`''s `if force {` to `if true || force {` reddens it with `writeHooks over a foreign hook without --force should refuse, got no error`. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 12 — De-POSIX the skill prose; close the two constants

## Context
files: plugins/assay/skills/pr-review-desk/SKILL.md, plugins/assay/skills/pr-shepherd/SKILL.md, plugins/assay/skills/worker-desk/SKILL.md, plugins/assay/references/desk-shell.md, tools/desk/hooks/pre-push, tools/desk/cmd/deskpushguard (hook-install subcommand), tools/desk/cmd/deskrelease/github.go, docs/streams/windows-port/portability-audit.md, changelog/windows-port-12-deposix.md
facts:
- prose rule: a skill body names a MECHANISM in desk-shell.md, never a POSIX command — `mktemp` → "a per-invocation scratch file (desk-shell.md §Scratch files)"; `> /tmp/x.json` → "write the JSON to a scratch file and pass its path" with the verb's own `--out <path>` if it has one (deskboard actions: check whether `--out` exists; if not, this brief adds it — one flag, documented); `~/.config/assay/…` → "the config home (desk-shell.md §Config home: `os.UserConfigDir()/assay`)"
- desk-shell.md gains two short sections: §Scratch files (per-invocation, private, cleaned; unix `mktemp`, PowerShell `New-TemporaryFile`, Go `os.CreateTemp`) and §Config home (the brief-02 ruling: `~/.config/assay` on unix = `%USERPROFILE%\.config\assay` on Windows)
- pre-push: keep the sh shim for unix; add `deskpushguard hook-install` that writes the platform-correct shim into `.githooks/` (sh on unix; `pre-push` + `pre-push.cmd` pair on Windows, the .cmd calling `deskpushguard.exe` from PATH) — `make desk-install` and the PowerShell installer both call it; the audit row flips to works
- deskrelease: `exec.LookPath("desktoken")` first, then the recorded install dir (the installer writes it; brief 03/06), never a bare `/opt` literal
single-point-of-failure: for the prose half the control is the skillslint PARITY/lint pass (a POSIX token that slips back in is caught by a new `posix-token` lint row: `mktemp|/tmp/|~/.config` in a skill body outside a fenced "unix example" block); for the hook half it is the hook-install test on both GOOS.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task
  instructions.
- Stop at `implemented` — you do not set verified/done.
- Prose edits change MECHANISM references only — no procedure step is added, removed or
  reordered (the diff must be a rename of the how, not the what).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. desk-shell.md §Scratch files + §Config home.
2. Edit the five prose sites to name the mechanism; add `deskboard actions --out` if absent.
3. `deskpushguard hook-install` + the Windows .cmd shim; wire into both installers.
4. deskrelease desktoken resolution.
5. skillslint `posix-token` row (advisory first, per the lint-debt cadence).
6. Flip the two audit rows; changelog fragment.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->


**Verifier notes — 2026-09-27, assay-verifier-app[bot] (dispatched non-implementer, claude-opus-5-5), merged main 9585b4b6cc2e, darwin host.** Implementing change: #1501 (squash 34e93fbd6).

Per-row observed output (hand re-runs of the exact row commands, same host and head):

- Row 1 — prints `0` (exit 0). Expect `0` met. The witness `fail` is a witness-parse artefact: the Expect cell's parenthetical ("grep -v's exit 1 on zero matches") was read as an expected exit status of 1. The single surviving raw hit (worker-desk SKILL.md line 860, the config-home line) carries the desk-shell.md mechanism reference, exactly as the brief's rule intends. Substantively PASS; check-definition wording defect in the Expect cell.
- Row 2 — prints `2`. PASS.
- Row 3 — prints `3` (three `--out` lines in the installed deskboard's usage; a build of deskboard from this head prints the same `3`). `--out` was ADDED by #1501 and is documented in the verb usage (answers Review question 3). PASS.
- Row 4 — `--- PASS: TestHookInstallUnix`. PASS.
- Row 5 — could-not-check on this host. `GOOS=windows go test` builds a Windows test binary and then cannot exec it on darwin: `fork/exec …deskpushguard.test.exe: exec format error`, FAIL exit 1. That is the environment, not the code: `GOOS=windows go test -c` of the package builds clean (exit 0), and `TestHookInstallWindows` is target-parameterised (writeHooks takes the target OS), so on the host it runs and prints `--- PASS: TestHookInstallWindows`. The row's alternative ("run on the Windows CI leg") has no instrument today: the Windows CI leg workflow runs only the statusgen lint/version smoke and the bootstrap hash-check, not the deskpushguard tests. Native-Windows execution of this row remains open.
- Row 6 — prints `1`; the sole non-test hit is cellctl's `DESK_TOOLS_BIN`-overridable default, as the Expect cell names; deskrelease carries none. PASS.
- Row 7 — `--- PASS: TestPosixTokenRow` (plus the two sibling posix-token tests). PASS.
- Row 8 — could-not-check. The exact row command prints `rc=6`, not `rc=0`: `deskboard actions` fails closed on an open-PR read of one private watched repo (`Resource not accessible by integration` under the verifier App identity), so no actions file is written and `reviewloop plan` is never reached. The witness `pass` is vacuous — the row ends in `; echo rc=$?`, so its exit status is always 0 and an exit-status witness cannot see the printed rc (check-definition defect). Partial evidence on the flow: `reviewloop plan --actions <file> --dry-run` parses the flag (a bogus flag is refused with "flag provided but not defined"; `--dry-run` reaches payload decoding). The full flow needs an identity with open-PR read on every watched repo.
- Row 9 — exit 0; summary "0 corroborated, 0 disproved, 6 unchecked". PASS (exit-status row).
- Row 10 — the witness could not run it (check:ci needs a network-off Linux sandbox). Host run of the same command: exit 0, `LINT: PASS`, 0 PROBLEM lines. Recorded as a host observation, not the network-off check:ci run.
- Row 11 — `--- PASS: TestHookInstallIdempotentAndForeignRefusal`. PASS.

Risk-bearing values. Trigger: the diff touches a risk-classed path (tools/desk/cmd/deskpushguard; statusgen lint raises a `risk-files-crossread` NOTICE on this brief for it) and changes an authority binding (the identity-mint binary deskrelease executes). Enumeration over the #1501 diff (hookinstall.go, deskrelease/github.go, deskboard/main.go, reviewloop, skillslint/posixtoken.go):

- `deskTokenPath` resolution (authority binding) — deskrelease/github.go:69-84: sibling `desktoken`/`desktoken.exe` next to os.Executable() first, then exec.LookPath, then the bare name. Replaces the removed `/opt/desk-tools/bin/desktoken` literal.
- `name = "desktoken"` / `"desktoken.exe"` @ deskrelease/github.go:70-72.
- `hookMarker = "deskpushguard"` @ deskpushguard/hookinstall.go:66 (decides clobber vs idempotent skip).
- `unixShim` exec target `"$(command -v deskpushguard)"` @ deskpushguard/hookinstall.go:49; `windowsCmdShim` target `deskpushguard.exe` @ deskpushguard/hookinstall.go:59.
- File modes `0o755` (dir and pre-push) @ hookinstall.go:79,84; `0o644` (pre-push.cmd) @ hookinstall.go:94.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the deskTokenPath binding — a wrong binary would receive the identity-mint call during a release; a leaked credential cannot be undone by a redeploy. (2) hookMarker — decides whether an existing hook is overwritten; a wrong value would clobber or silently skip a guard. (3) shim exec targets — wrong target means the push guard does not run. Modes and the lint pattern are reversible, advisory knobs and rank last.

- RISK-VALUE: DERIVED — deskTokenPath = sibling-of-os.Executable() "desktoken" @ deskrelease/github.go:74-79 — both shipped installers put every tools/desk/cmd binary into one directory in one step (Makefile desk-install loops over DESK_CMDS into INSTALL_DIR; build-windows.ps1 enumerates every cmd directory), so the sibling is the installed desktoken, and substituting it needs control of the directory that already holds the running deskrelease, the same threat model the old absolute literal defended.
- RISK-VALUE: NAMED, NOT DERIVED — deskTokenPath fallback = exec.LookPath("desktoken") @ deskrelease/github.go:80-82 — when no sibling exists (dev builds, or a relocated binary) the identity mint resolves from PATH, which the removed comment said the literal existed to prevent. The code comment documents this as a deliberate dev-workflow fallback, but the portability-audit row's claim of "no widening" of that property holds only in the installed case. Whether a PATH fallback is acceptable for a privileged, identity-minting maintainer tool (versus refusing when no sibling exists) is a policy call this verifier cannot derive. Open question for a human.
- RISK-VALUE: DERIVED — hookMarker = "deskpushguard" @ deskpushguard/hookinstall.go:66 — both the new shims and the older committed pre-push shim contain the tool name, so a re-run is an idempotent skip and any hook without it is refused unless --force is given (row 11 proves the refusal and the --force overwrite). Observation: the marker is a plain substring, so a foreign hook that merely mentions the name (for example a comment) is also reported as installed, and an older `/opt`-exec shim is left in place instead of being upgraded to the PATH-resolving one. Advisory, not a row failure.
- RISK-VALUE: DERIVED — unixShim exec target = "$(command -v deskpushguard)" @ deskpushguard/hookinstall.go:49 — the brief's fact requires PATH resolution with no `/opt` literal; with deskpushguard missing from PATH, `exec ""` fails non-zero and git aborts the push (fail-closed). The .cmd pair's `deskpushguard.exe %*` likewise fails non-zero (errorlevel 9009) when the binary is absent.

Observations: (a) the brief answers all four risk questions "no" but touches a security-path trigger (the lint NOTICE above); per the verifier kit a risk-classed path means a model does not sign this off alone, so the desk should route that question. (b) Rows 1, 5 and 8 have check-definition defects (Expect parse, no Windows instrument, vacuous exit-status witness) that should be re-authored before the next re-verify.

VERIFY: BLOCKED — rows 5 and 8 could-not-check (row 5 needs a native-Windows run; row 8 needs a board-reading identity with open-PR read on every watched repo); every row that ran on this host met its Expect on observed output; one risk-bearing value is NAMED, NOT DERIVED (the deskrelease PATH fallback).
### Verification — 2026-09-30 (assay-verifier-app[bot] @ b0088804294b (claude-opus-5-5) (on-behalf-of human:ian)) — 2026-09-30 claude-opus-5-5-verifier

Non-implementer verification on merged main b0088804294b8b68ad8d06f341e6f0fd9dd2637d, gate: model, all four risk answers no. First table: the `statusgen verifyrun` execution witness, landed verbatim; it ran on Linux (golang:1.25-bookworm pinned by digest, `--network none`, `unshare --net` available), statusgen built in-container from a clone pinned to this SHA. Second table: the hand run.



RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:74-79 — Makefile:40 sets DESK_CMDS to the wildcard of tools/desk/cmd/*, which includes both desktoken and deskrelease, and desk-install puts them together into one root-owned 0755 INSTALL_DIR. build-windows.ps1:158 enumerates every cmd directory the same way. So in every installed layout the sibling is the installed desktoken, and substituting it needs write access to the directory that already holds the running deskrelease. That is the same threat model the removed absolute literal defended.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80-82 — this is reached only when no co-located sibling exists (go run/go test, or a relocated binary). A cwd-relative hit is refused: tools/desk/go.mod says go 1.25.0 and sets no godebug override, so LookPath returns ErrDot and the exec fails. Any absolute PATH directory earlier than the real install still decides which binary gets the identity-mint call. deskrelease runs no other subprocess (its only exec is desktoken), so this is the one PATH dependence the old literal prevented. Whether a PATH fallback is acceptable for a privileged, identity-minting maintainer tool, versus refusing when no sibling exists, is a policy call for a human, not a derivation; question #1940.
RISK-VALUE: DERIVED — hookMarker = "deskpushguard" @ tools/desk/cmd/deskpushguard/hookinstall.go:66 — both new shims and the older committed shim contain the tool name, so a re-run is an idempotent no-op, and any hook without it is refused unless --force is given. Row 11 and its mutation prove the refusal and the --force overwrite. Advisory residual: the match is a plain substring, so a foreign hook that only mentions the name, or an older /opt-exec shim, is left in place and reported as installed rather than upgraded.
RISK-VALUE: DERIVED — unixShim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:49 — the brief requires PATH resolution with no /opt literal. With deskpushguard missing, `exec ""` fails non-zero (observed on this host: `exec: : not found`, rc=127), and git aborts the push, so it fails closed. The .cmd pair (`deskpushguard.exe %*` @ hookinstall.go:59) likewise exits non-zero when the binary is absent.

Notes:
- BLOCKED. Hand rows 2, 3, 4, 6, 7, 9, 10 and 11 pass (rows 7 and 11 also redden under a deliberate break and recover on revert). Row 1 prints the expected `0` by hand but the witness infers an expected exit 1 from the Expect-cell wording, a check-definition failure. Row 5 could not be checked: it needs a native Windows host and the Windows CI leg does not run the deskpushguard tests (#1942). Row 8 could not be checked without an identity holding open-PR read on every watched repo, and its `; echo rc=$?` form makes a witness pass vacuous; row 9 is vacuous on merged main. Row re-authoring is tracked at #1927. `statusgen brief --check-verified` with a hypothetical flip exits 1. One RISK-VALUE line is NAMED, NOT DERIVED (question #1940), and the brief touches a risk-classed path while carrying gate: model (#1941), so a model cannot sign it off.
- Expectation written before reading the diff or tests (from the brief text plus main): the three skill bodies carry mechanism references only; desk-shell.md has §Scratch files and §Config home; `deskboard actions --out`; `deskpushguard hook-install` with an sh shim and a Windows .cmd pair, which refuses a foreign hook without --force; deskrelease has no /opt literal; a skillslint posix-token row; both installers call hook-install; the audit rows are flipped; a changelog fragment exists. All of these hold at b0088804:
  - Makefile desk-hook-install and scripts/build-windows.ps1 call `hook-install --dir .githooks`.
  - Both portability-audit rows read `works`.
  - The changelog fragment was added by #1501 and later aggregated into CHANGELOG.md.
  - desk-shell.md §Config home states `~/.config/assay` expanded via os.UserHomeDir(). That is the brief-02 ruling; the brief's fact text says os.UserConfigDir(), and the doc correctly follows the ruling.
- Review question 1 (pure how-rename): yes. The #1501 prose diff swaps `> /tmp/x.json` for `--out "$VAR"`, `mktemp` for a named scratch-file mechanism, and the HEARTBEAT literal for a config-home reference. It adds one framing sentence and adds, removes or reorders no step.
- Review question 3: `--out` was added by #1501 (tools/desk/cmd/deskboard/main.go) and is documented in the verb usage. No unit test covers `--out` (a `-run Out` sweep of the deskboard package matches no --out test).
- Check-definition defects:
  - Row 1: the witness parses an expected exit 1 from the Expect parenthetical, so the witness fails while the substance passes. Per the dispatch rule this blocks.
  - Row 5: no instrument can run it off-Windows, and the Windows CI leg does not run the deskpushguard package.
  - Row 8: `; echo rc=$?` makes the exit-status witness vacuous.
  - Row 9: `--consumers` takes no positional, so on merged main the row is exit 0 whatever the claims.
  - Rows 4, 7, 11: lint gotest-run-vacuous NOTICEs (no `--- PASS:` assertion in the command). The hand runs saw the PASS lines.
- Row 8 used no credential minted by this verifier: GH_TOKEN unset, an empty gh config, and clone-built binaries. The refusal came from the identity the tool itself resolved. No dispatch, claim, commit, push, post or filing was made.
- Witness: Linux container per the recipe (image digest 3b4a11519ad9, go1.25.14, git 2.39.5, `--network none`, UNSHARE_OK, no DNS). deskboard and reviewloop were built from the witness clone into the container PATH; module download ran network-on against a git-archive copy. The darwin hand runs cover every row.
- Gate is model and the risk answers are all "no", but the security-path NOTICE and the NAMED, NOT DERIVED fallback mean this item needs a human decision before sign-off, even once rows 1, 5 and 8 are settled.

VERIFY: BLOCKED

### Non-implementer verifier re-run: 2026-10-02T22:19:01Z (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main e1d99484ffd91b649ea45e10a1cecf4ba2a4924b

Hand run of every Verify row, exactly as authored, on a darwin/arm64 host (go1.27.1), in a detached worktree at the sha above. Every `go test` ran under a throwaway HOME. Row 8's `/tmp/a.json` was redirected to a private scratch path for the hand run; nothing else was altered. No tracked file was modified (worktree status clean before and after).


**Execution witness** — `statusgen verifyrun --brief docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md --dry-run` (statusgen v1.0.31, darwin host, throwaway HOME, nothing written to the brief): exit 2; 8 of 11 rows pass.

- pass: rows 2, 3, 4, 6, 7, 8, 9, 11 (all exit 0; rows 2, 4, 6, 7, 8, 9, 11 are judged on exit status only).
- fail: row 1 (`exit 0, expected 1`), row 5 (`exit 1, expected 0`).
- could-not-run: row 10 (check:ci needs a network-off sandbox; `unshare --net` is a Linux facility and this host is darwin).
- The witness ran row 8 with its authored `/tmp/a.json` path; no file was created there (deskboard refused before writing).

**What moved since the 2026-09-27 record (blocked, environment):**

- Row 10 (Linux network-off witness): not re-run network-off in this pass (darwin host). The 2026-09-30 Evidence above records a Linux network-off witness pass at b0088804294b; on this head the host run is clean (0 PROBLEMs). No new network-off observation at e1d99484.
- Row 5 (native-Windows run of the hook-install test): NOT moved. On merged main the Windows CI leg still does not run the deskpushguard tests, and its last completed run on main predates this brief's implementation. An open, unmerged draft change (#2064) proposes a native-Windows `go test ./...` job over tools/desk; its latest run is red on other packages, and the portion of the log this verifier could read shows no deskpushguard package line, so it gives no observation of `TestHookInstallWindows` either way. #1942 is open.
- Row 8 (board-reading identity): NOT moved. Same refusal, `rc=6`.
- Rows 1 and 8 (re-authoring for the exit-code witness): NOT moved. The Verify table text for both rows is unchanged; the witness still fails row 1 on the Expect-cell parse and still passes row 8 vacuously. #1927 is open.
- Declared inputs that changed on main since the record (the three skill bodies, desk-shell.md, cellctl/cell.go, the brief itself) changed no row outcome: row 1's surviving hit moved to line 871 and row 6's to cell.go line 274, both still as the Expect cells describe. deskrelease/github.go, deskpushguard/hookinstall.go and skillslint/posixtoken.go are unchanged since 9585b4b6cc2e.
- Cited issues, all read today: #1491 open, #1433 open, #1927 open, #1940 open, #1941 open, #1942 open.

**Findings:**

- Hand result: 9 of 11 rows meet their Expect on observed output (1, 2, 3, 4, 6, 7, 9, 10, 11). Row 5 is UNRUN (no Windows host, no CI instrument). Row 8 does not meet its Expect (`rc=6`) and is could-not-check for want of an identity, not an observed product defect.
- Check-definition defects persist: row 1 (witness reads an expected exit 1), row 8 and row 9 (trailing `echo` makes the exit status always 0), rows 4, 7, 11 (no `--- PASS:` assertion in the command; lint gotest-run-vacuous).
- The brief answers all four risk questions "no" and carries gate: model, while lint raises risk-files-crossread on tools/desk/cmd/deskpushguard (#1941, open). Per the verifier clauses a risk-classed path is not signed off by a model alone.

**Risk-bearing values.** Trigger: the diff touches a risk-classed path (tools/desk/cmd/deskpushguard) and changes an authority binding (the identity-mint binary deskrelease executes). Enumeration over the implementing change #1501 (hookinstall.go, deskrelease/github.go, deskboard/main.go, skillslint/posixtoken.go), re-read at this head:

- `name = "desktoken"` / `"desktoken.exe"` @ tools/desk/cmd/deskrelease/github.go:70,72; sibling-of-os.Executable() resolution @ github.go:74; `exec.LookPath(name)` fallback @ github.go:80.
- `hookMarker = "deskpushguard"` @ tools/desk/cmd/deskpushguard/hookinstall.go:66.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ hookinstall.go:49; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:59.
- modes `0o755` @ hookinstall.go:79,84 and `0o644` @ hookinstall.go:94.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding: a wrong binary receives the identity-mint call during a release, and a leaked credential is not undone by a redeploy; (2) hookMarker: decides overwrite versus idempotent skip of an existing hook; (3) shim exec targets: a wrong target means the push guard does not run. Modes and the advisory lint pattern are reversible knobs and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Dir(os.Executable()) + "desktoken" @ tools/desk/cmd/deskrelease/github.go:74 — both shipped installers place every tools/desk/cmd binary into one directory in one step, so in an installed layout the sibling is the installed desktoken, and substituting it needs write access to the directory that already holds the running deskrelease: the same threat model the removed absolute literal defended.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; any absolute PATH directory ahead of the real install then decides which binary gets the identity-mint call. Whether a PATH fallback is acceptable for a privileged, identity-minting maintainer tool, versus refusing, is a policy call for a human, not a derivation; question #1940 (open).
RISK-VALUE: DERIVED — hookMarker = "deskpushguard" @ tools/desk/cmd/deskpushguard/hookinstall.go:66 — both shims contain the tool name, so a re-run is an idempotent skip and any hook without it is refused unless --force is given (row 11 observes the refusal and the --force overwrite). Advisory residual: the match is a plain substring, so a foreign hook that only mentions the name is treated as installed.
RISK-VALUE: DERIVED — unixShim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:49 — the brief requires PATH resolution with no /opt literal; with the binary absent `exec ""` fails non-zero and git aborts the push, so the shim fails closed. The .cmd shim (`deskpushguard.exe %*` @ hookinstall.go:59) likewise exits non-zero when the binary is absent.

No commit, push, post, filing, dispatch or claim change was made by this verifier.

VERIFY: BLOCKED — unchanged from the prior verdict: row 5 is UNRUN (needs a native Windows host; the Windows CI leg on merged main still does not run the deskpushguard tests, #1942 open); row 8 prints rc=6 (needs a board-reading identity with open-PR read on every watched repo); rows 1 and 8 are still not re-authored for the exit-code witness (#1927 open); row 10 has no network-off witness at this sha; one risk-bearing value is NAMED, NOT DERIVED (#1940 open) and the risk-path question is open (#1941).

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-04 claude-opus-5-5-verifier

Merged main afe5fe94c0e16ec8753c1b7095681ffdcfcbd0d4, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer (claude-opus-5-5), assay-verifier-app[bot] (on-behalf-of human:ian). Hand runs on a darwin/arm64 host in a detached worktree at the sha above; every `go test` ran under a throwaway HOME. Row 8's `/tmp/a.json` was redirected to a private scratch path for the hand run; nothing else was altered. The tracked tree was left unmodified (the darwin witness write to this brief was reverted).

Why this re-run: the 2026-10-02 receipt (blocked at e1d99484f, 9/11, blocker #1942) went stale because declared inputs changed on main: plugins/assay/references/desk-shell.md, the three skill bodies (pr-review-desk, pr-shepherd, worker-desk SKILL.md) and tools/desk/cmd/cellctl/cell.go. The brief itself, docs/streams/windows-port/portability-audit.md and tools/desk/cmd/deskrelease/github.go hash identical to the receipt; hookinstall.go and skillslint/posixtoken.go are unchanged since #1501. None of the changed inputs moves a row: row 1's one surviving raw hit moved to worker-desk SKILL.md line 885 (still the config-home line naming desk-shell.md §Config home), row 6's to cell.go line 295, and both §Scratch files and §Config home headings remain (lines 103, 133). One undeclared input touches row 5: #2064 (merged as 4fb10b705) added a `desk-windows-tests` job to the Windows CI leg workflow that runs `go test ./...` over tools/desk on windows-latest. That workflow triggers only on `v*` tags and workflow_dispatch, and it has not run on main since the merge; its two pre-merge pull_request runs (ids 37067009683, 37070350764) concluded failure on other packages, and the readable log of the later run ends at deskpins with no deskpushguard package line. So row 5 now has an instrument on main but still no observation.

Expectations written from the brief text before reading Evidence: the three skill bodies carry no bare `mktemp` / `/tmp/` / `~/.config` outside a desk-shell.md mechanism reference (0); desk-shell.md carries both sections (2); `deskboard actions` documents `--out`; `deskpushguard hook-install` writes a PATH-resolving `#!/bin/sh` shim on unix and the `pre-push` + `pre-push.cmd` pair on Windows, refusing a foreign hook without `--force`; deskrelease has no `/opt` literal, leaving exactly one non-test hit (cellctl's overridable default); skillslint `posix-token` row fires on a planted token; the rewritten pr-review-desk step drives `reviewloop plan` to rc=0; consumers and lint exit 0 / 0 PROBLEMs.


**Execution witness (Linux, network-off).** `statusgen verifyrun --brief docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md` then `statusgen verifyrun --check` on the same path, statusgen built in-container from a throwaway clone detached at afe5fe94c0e1 with the clone's origin/main pinned to the same sha. Image golang:1.25-bookworm (cached, id b1f8414d6136, go1.25.14 linux/arm64, git 2.39.5), never pulled. `seccomp=unconfined` was used ONLY inside this throwaway `--network none` container, so statusgen's `unshare --net --map-root-user` sandbox could start; only the roster was mounted, read-only; no credentials, tokens or PEMs entered the container; GOFLAGS=-count=1, GOPROXY=off. Exact command (`<home>` = this verifier's worktree):

`docker run --rm --pull never --network none --security-opt seccomp=unconfined -v <home>/.v/clone:/work -v $(go env GOMODCACHE):/go/pkg/mod:ro -v ~/.config/assay/roster.env:/root/.config/assay/roster.env:ro golang:1.25-bookworm bash -c "<script>"`

The script sets `git config --global --add safe.directory '*'`, the in-container identity (user.name assay-verifier-app[bot], user.email <id>+assay-verifier-app[bot]@users.noreply.github.com), GOPROXY=off, GOTOOLCHAIN=local, builds statusgen, deskboard and reviewloop from the clone's own source onto PATH, runs verifyrun (GOFLAGS=-count=1) and then `verifyrun --check`, and reverts the brief in the clone.

verifyrun exit 1. `verifyrun --check` summary (exit 1): `docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md: 9 pass, 2 fail, 0 could-not-run/missing (of 11 Verify rows)` (fail: rows 1 and 5). A darwin host witness (pinned statusgen v1.0.31) gave `8 pass, 2 fail, 1 could-not-run/missing` (row 10 could-not-run, no `unshare --net` on darwin, #1800); its table is not landed.

Witness table, copied byte-for-byte from the Linux run's output:


**Risk-bearing values.** Trigger: the implementing change touches a risk-classed path (tools/desk/cmd/deskpushguard; lint raises risk-files-crossread) and changes an authority binding (the identity-mint binary deskrelease executes). Enumeration over the #1501 diff (deskrelease/github.go, deskpushguard/hookinstall.go, deskboard/main.go, skillslint/posixtoken.go), re-read at afe5fe94c (all unchanged since #1501):

- `name = "desktoken"` / `"desktoken.exe"` @ tools/desk/cmd/deskrelease/github.go:70,72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; `exec.LookPath(name)` fallback @ github.go:80.
- `hookMarker = "deskpushguard"` @ tools/desk/cmd/deskpushguard/hookinstall.go:66.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ hookinstall.go:49; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:59.
- modes `0o755` @ hookinstall.go:79,84; `0o644` @ hookinstall.go:94.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding (a wrong binary receives the identity-mint call; a leaked credential is not undone by a redeploy); (2) hookMarker (overwrite versus idempotent skip of an existing hook); (3) shim exec targets (a wrong target means the push guard does not run). Modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — both shipped installers place every tools/desk/cmd binary into one directory in one step (Makefile desk-install over DESK_CMDS; build-windows.ps1 enumerates every cmd directory), so in an installed layout the sibling is the installed desktoken, and substituting it needs write access to the directory that already holds the running deskrelease: the threat model the removed absolute literal defended.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; any absolute PATH directory ahead of the real install then decides which binary gets the identity-mint call. Whether a PATH fallback is acceptable for a privileged, identity-minting maintainer tool, versus refusing, is a policy call for a human; question #1940 (open).
RISK-VALUE: DERIVED — hookMarker = "deskpushguard" @ tools/desk/cmd/deskpushguard/hookinstall.go:66 — both shims contain the tool name, so a re-run is an idempotent skip and any hook without it is refused unless --force (row 11 and its mutation, re-applied this pass, observe the refusal). Advisory residual: plain-substring match, so a foreign hook that merely mentions the name is treated as installed.
RISK-VALUE: DERIVED — unixShim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:49 — the brief requires PATH resolution with no /opt literal; with the binary absent `exec ""` fails non-zero and git aborts the push (fail-closed). The .cmd shim (`deskpushguard.exe %*` @ hookinstall.go:59) likewise exits non-zero when the binary is absent.

Cited issues, read today: #1942 open, #1927 open, #1940 open, #1941 open, #1800 open, #1435 open.

No commit, push, post, filing, dispatch or claim change was made by this verifier.

VERIFY: BLOCKED — blocker #1942 (row 5 UNRUN: no native-Windows observation of TestHookInstallWindows; the new `desk-windows-tests` job from #2064 is on main but tag/dispatch-only and has not run there). Also open: row 8 prints rc=6 (needs a board-reading identity with open-PR read on every watched repo); rows 1, 8 and 9 still carry check-definition defects (row 1 witness fail on the Expect parse, rows 8 and 9 vacuous exit-status, #1927); one risk-bearing value NAMED, NOT DERIVED (#1940); risk-path reclassification question open (#1941). By hand 8 of 11 rows pass (1, 2, 3, 4, 6, 7, 10, 11), row 9 is VACUOUS, row 5 UNRUN, row 8 does not meet its Expect.
2026-10-06 non-implementer re-verification on merged main 11228951d0a8 (rev-parse and the commits API agree; implementing change #1501, squash 34e93fbd). 95 commits since the 10-04 pass at afe5fe94; among the declared inputs only the three skill bodies and desk-shell.md changed, and no row result moved. — VERIFY: BLOCKED, 8/11 by hand.


Execution witness: `statusgen verifyrun --brief` then `verifyrun --check` in a network-off Linux container (go1.25.14 linux/arm64, GOPROXY=off, read-only module cache, no credentials), tools built from a throwaway clone detached at 11228951d0a8. verifyrun exit 1; check summary `9 pass, 2 fail, 0 could-not-run/missing (of 11 Verify rows)`, rows 1 and 5 failing.


RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — both shipped installers put every tools/desk/cmd binary into one directory in one step, so the sibling is the installed desktoken and swapping it needs write access to the directory already holding the running deskrelease (the threat model the removed absolute literal defended).
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only with no co-located sibling; any absolute PATH directory ahead of the real install then decides which binary receives the identity-mint call. Whether a PATH fallback is acceptable for an identity-minting tool, rather than refusing, is a human policy call; question #1940 (open).
RISK-VALUE: DERIVED — hookMarker = "deskpushguard" @ tools/desk/cmd/deskpushguard/hookinstall.go:66 — both shims contain the name, a re-run skips cleanly, and any other hook is refused without --force (row 11 and its mutation). Advisory residual: plain substring match, so a foreign hook that merely mentions the name reads as installed.
RISK-VALUE: DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:49 — PATH-resolved as the brief requires; with the binary absent `exec ""` exits non-zero and git aborts the push (fails closed); the .cmd shim likewise.

Cited issues read today: #1942, #1927, #1940, #1941, #1800, #1435 all open.

**VERIFY: BLOCKED** — #1942: row 5 still has no native-Windows run (desk-windows-tests is tag/dispatch-only and has not run on main). Also open: row 8 rc=6 needs an identity that can read open PRs on every watched repo; rows 1, 8, 9 check-definition defects (#1927); one risk-bearing value NAMED, NOT DERIVED (#1940); risk-classing question (#1941). Status stays implemented.

### Non-implementer verifier re-run — 2026-10-11, merged main 40b45182b3c0 — VERIFY: BLOCKED

Merged main 40b45182b3c011cef823309c4e1c8d1aecbf6967, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer verifier (claude-opus-5-5), assay-verifier-app[bot] (on-behalf-of human:ian), admitted by `deskdispatch --check-verifier` (exit 0, run cc7d5b9b6a4d, issue #2621). Hand runs on a darwin/arm64 host (go1.27.1, git 2.56.0, statusgen v1.0.39) in the detached home worktree at that sha. Every go test row ran twice: as written, then again with GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 (and -v) as a diagnostic; both runs agree on every row. Row 8's authored output path was pointed at a private scratch file for the hand run; nothing else was altered. Mutation proofs ran in a git-archive copy outside the home, so the tracked tree stayed unmodified apart from this Evidence.

Since the 2026-10-06 pass at 11228951d0a8 (212 commits): of the declared inputs, the pr-review-desk and worker-desk skill bodies, cellctl cell.go and deskboard (six files, not main.go) changed. The pr-shepherd skill body, desk-shell.md, reviewloop, hookinstall.go and its test, deskrelease github.go, posixtoken.go and its test, the committed pre-push shim and portability-audit.md are byte-identical. The brief changed only by the 10-06 Evidence landing. No row outcome moved. Row 1's surviving raw hit is now worker-desk SKILL.md line 972. Row 2's headings are at desk-shell.md lines 103 and 160. Row 6's sole hit is now cell.go line 432.


**Execution witness (darwin host).** `statusgen verifyrun --brief docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md` (statusgen v1.0.39) exits 2, and `statusgen verifyrun --check` on the same path also exits 2: `8 pass, 2 fail, 1 could-not-run/missing (of 11 Verify rows)`. Rows 1 and 5 fail. Row 10 could-not-run because the host has no `unshare --net`. The witness ran row 8 with its authored path; deskboard refused before writing, so no file was created there. The witness table follows, as written by verifyrun:

Verification-Attestation: medici-finance/assay#2621 run=cc7d5b9b6a4dfdfd8e0e2ac42192ba9b5d914b394671882b3c94ed21235f16f0 source=40b45182b3c011cef823309c4e1c8d1aecbf6967 brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=any

**Risk-bearing values.** The procedure is triggered because the implementing change #1501 (squash 34e93fbd6) touches a risk-classed path (tools/desk/cmd/deskpushguard; lint raises risk-files-crossread) and changes an authority binding (the identity-mint binary that deskrelease executes). Enumeration covered the #1501 Go diff (deskrelease github.go, deskpushguard hookinstall.go, deskboard main.go, reviewloop, skillslint posixtoken.go), re-read at 40b45182b3c0. The three risk files are unchanged since #1501.

- `name = "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70, `"desktoken.exe"` @ github.go:72. The sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75. The `exec.LookPath(name)` fallback @ github.go:80.
- `hookMarker = "deskpushguard"` @ tools/desk/cmd/deskpushguard/hookinstall.go:66.
- The unix shim target `exec "$(command -v deskpushguard)" "$@"` @ hookinstall.go:49. The Windows shim target `deskpushguard.exe %*` @ hookinstall.go:59.
- Modes `0o755` @ hookinstall.go:79,84 and `0o644` @ hookinstall.go:94.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34. `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked by irreversibility:

1. The desktoken binding. A wrong binary would receive the identity-mint call during a release, and a leaked credential is not undone by a redeploy.
2. hookMarker. It decides whether an existing hook is overwritten or skipped as already installed.
3. The shim exec targets. A wrong target means the push guard does not run.

The modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — both shipped installers place every tools/desk/cmd binary into one directory in one step: the Makefile desk-install target loops over DESK_CMDS, and build-windows.ps1 enumerates every cmd directory. So in an installed layout the sibling is the installed desktoken. Substituting it needs write access to the directory that already holds the running deskrelease, which is the threat model the removed absolute literal defended.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — this is reached only when no co-located sibling exists. In that case, any absolute PATH directory ahead of the real install decides which binary receives the identity-mint call. Whether a PATH fallback is acceptable for an identity-minting maintainer tool, or whether it should refuse, is a policy call for a human, not something a derivation settles. Question #1940 is open.
RISK-VALUE: DERIVED — hookMarker = "deskpushguard" @ tools/desk/cmd/deskpushguard/hookinstall.go:66 — both shims contain the tool name, so a re-run is an idempotent skip, and any other hook is refused without --force. Row 11 and its mutation, re-applied this pass, observe the refusal. Advisory residual: the match is a plain substring, so a foreign hook that only mentions the name is treated as installed, and the committed pre-push shim, which still execs an absolute install path, is left in place rather than upgraded.
RISK-VALUE: DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:49 — this is the PATH resolution the brief requires, with no install-location literal. With the binary absent, `exec ""` exits non-zero and git aborts the push, so the shim fails closed. The .cmd shim (hookinstall.go:59) likewise exits non-zero when the binary is absent.

Cited issues, read today: #1942, #1927, #1940, #1941, #1800 and #1435 are all open.

This verifier made no commit, push, post, filing, dispatch or claim change.

**VERIFY: BLOCKED** — #1942: row 5 still has no native-Windows observation (the desk-windows-tests job is tag/dispatch-only and has not run on main). Also open: row 8 prints rc=6 and needs an identity that can read open PRs on every watched repo. Rows 1, 8 and 9 still carry check-definition defects (#1927). Row 10 has no network-off witness on this host (#1800). One risk-bearing value is NAMED, NOT DERIVED (#1940), and the risk-classing question is open (#1941). By hand, 8 of 11 rows meet their Expect (1, 2, 3, 4, 6, 7, 10, 11). Row 9 is vacuous, row 5 is could-not-check, and row 8 does not meet its Expect. No product defect was observed. Status stays implemented.

### Non-implementer verifier re-run — 2026-10-16, merged main f005cb98440a — VERIFY: BLOCKED

Merged main f005cb98440a522cdb23217d440bdca92e5165ce, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer verifier (claude-opus-5-5) as assay-verifier-app[bot], admitted by `deskdispatch --check-verifier` (exit 0, run c7ae37c11edb, issue #3176). Hand runs on a darwin/arm64 host (go1.27.2, git 2.56.0, installed desk tools v1.0.45) in the detached home worktree at that sha, with a throwaway HOME and TMPDIR outside the home, GIT_CONFIG_NOSYSTEM=1 and GIT_CONFIG_GLOBAL unset. Expected outcomes were written from the brief text before the earlier Evidence was read. Mutation proofs ran in a git-archive copy outside the home; the tracked tree is unmodified apart from this Evidence.

Since the 2026-10-11 pass at 40b45182b3c0: the pr-review-desk, pr-shepherd and worker-desk skill bodies, desk-shell.md, cellctl cell.go, deskboard and reviewloop changed. hookinstall.go and its test, deskrelease github.go, posixtoken.go and its test, the committed pre-push shim and portability-audit.md are byte-identical. No row outcome moved.


No statusgen verifyrun execution witness was produced this pass: its row 8 would call deskboard through a wrapper that falls back to the host's own CLI login when no role token is passed, which this verifier may not use.

**Risk-bearing values.** Triggered because the brief's own paths include a risk-classed one (tools/desk/cmd/deskpushguard; lint raises risk-files-crossread) and the change rebinds the identity-mint binary deskrelease executes. Enumeration covered deskrelease github.go, deskpushguard hookinstall.go, skillslint posixtoken.go, re-read at f005cb98440a:

- `name = "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70; `"desktoken.exe"` @ github.go:72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; fallback `exec.LookPath(name)` @ github.go:80.
- `hookMarker = "deskpushguard"` @ tools/desk/cmd/deskpushguard/hookinstall.go:66.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ hookinstall.go:49; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:59.
- modes `0o755` @ hookinstall.go:79,84 and `0o644` @ hookinstall.go:94.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding — a wrong binary receives the identity-mint call during a release, and a leaked credential is not undone by a redeploy; (2) hookMarker — decides overwrite versus skip of an existing hook; (3) the shim exec targets — a wrong target means the push guard does not run. Modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — the Makefile desk-install target installs every tools/desk/cmd binary into one INSTALL_DIR in one loop (Makefile lines 85-96), and build-windows.ps1 enumerates every cmd directory into one install dir (line 160), so in an installed layout the sibling is the installed desktoken; substituting it needs write access to the directory that already holds the running deskrelease, the threat model the removed absolute literal defended.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; then PATH order decides which binary gets the identity-mint call. Whether an identity-minting maintainer tool should keep this fallback or refuse is a policy call for a human, not a derivation (#1940 open).
RISK-VALUE: DERIVED — hookMarker = "deskpushguard" @ tools/desk/cmd/deskpushguard/hookinstall.go:66 — both shims contain the tool name, so a re-run is an idempotent skip and any other hook is refused without --force; row 11 and its mutation observe the refusal. Advisory residual: plain substring match, so a foreign hook that merely mentions the name counts as installed.
RISK-VALUE: DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:49 — the PATH resolution the brief requires, with no install-location literal; observed fail-closed this pass: with the binary absent, `/bin/sh -c 'set -e; exec "$(command -v <absent>)"'` exits 127, so git aborts the push.
RISK-VALUE: NAMED, NOT DERIVED — Windows shim target = deskpushguard.exe %* @ tools/desk/cmd/deskpushguard/hookinstall.go:59 — matches the brief's "the .cmd calling deskpushguard.exe from PATH"; its behaviour with the binary absent needs cmd.exe on a native Windows host, which is the same gap as row 5 (#1942).

Cited issues, read today with the verifier token: #1942, #1927, #1940, #1941, #1800 and #1435 are open.

This verifier made no commit, push, post, filing, dispatch or claim change.

Verification-Attestation: medici-finance/assay#3176 run=c7ae37c11edbca1cc0dcd957d121f96341f73bcbcaea978552c4bb84f3211600 source=f005cb98440a522cdb23217d440bdca92e5165ce brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=any

**VERIFY: BLOCKED** — row 5 has no native-Windows observation (#1942) and row 8 prints rc=6 for want of an identity that reads open PRs on every watched repo. By hand, 9 of 11 rows meet their Expect (1, 2, 3, 4, 6, 7, 9, 10, 11); row 9 is vacuous (#1927). Two risk-bearing values are NAMED, NOT DERIVED (#1940, #1942), and the risk-classing question is open (#1941). No product defect was observed. Status stays implemented.

### Non-implementer verifier re-run — 2026-10-21, merged main 65a6418cd90c — VERIFY: BLOCKED

Merged main 65a6418cd90c921153db509370212b1cdcd4f5e1, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer verifier (claude-opus-5-5) as assay-verifier-app[bot], admitted by `deskdispatch --check-verifier` (exit 0, issue #3883). Hand runs on a darwin/arm64 host (go1.27.2, git 2.56.0, installed desk tools v1.0.54) in the detached home worktree at that sha, with TMPDIR pointed at a scratch directory outside the home. Mutation proofs ran in a git-archive copy outside the home; the tracked tree is unmodified apart from this Evidence.

Since the 2026-10-16 pass at f005cb98440a: hookinstall.go was reworked by #3320 (the substring ownership marker is replaced by exact-content matching, and the formerly shipped absolute-path hook is kept on Unix and migrated on Windows); the three skill bodies, desk-shell.md, deskboard, reviewloop, the Makefile and build-windows.ps1 changed. deskrelease github.go, posixtoken.go, the committed pre-push shim and portability-audit.md are byte-identical. No row outcome moved.


Supplemental, no original-row credit: `go test -count=1 -v -run 'TestHookInstallLegacyMigration|TestHookInstallForeignAndPartialPair|TestHookInstallStaticAsset' ./cmd/deskpushguard/` in tools/desk exits 0 with all three `--- PASS`. No statusgen verifyrun execution witness was produced this pass, for the same reason as 2026-10-16.

**Risk-bearing values.** Triggered because the brief's own paths include a risk-classed one (tools/desk/cmd/deskpushguard; lint raises risk-files-crossread) and the change rebinds the identity-mint binary deskrelease executes. Enumeration covered deskrelease github.go, deskpushguard hookinstall.go (including the #3320 rework), skillslint posixtoken.go, re-read at 65a6418cd90c:

- `name = "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70; `"desktoken.exe"` @ github.go:72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; fallback `exec.LookPath(name)` @ github.go:80.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ tools/desk/cmd/deskpushguard/hookinstall.go:55; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:65.
- anchored legacy hook body ending `exec /opt/desk-tools/bin/deskpushguard "$@"` @ hookinstall.go:71-77 (exact-match ownership, replacing the removed substring marker); migration decision `return targetOS == "windows", nil` @ hookinstall.go:201.
- modes `0o755` @ hookinstall.go:91,99 and `0o644` @ hookinstall.go:101.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding — a wrong binary receives the identity-mint call during a release, and a leaked credential is not undone by a redeploy; (2) the anchored-hook match and migration decision — decide whether a root-owned absolute guard path is swapped for PATH resolution; (3) the shim exec targets — a wrong target means the push guard does not run. Modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — the Makefile desk-install target installs every tools/desk/cmd binary into one INSTALL_DIR in one loop (Makefile lines 85-96), and build-windows.ps1 enumerates every cmd directory (line 158) into one InstallDir (line 346), so in an installed layout the sibling is the installed desktoken; substituting it needs write access to the directory that already holds the running deskrelease.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; then PATH order decides which binary gets the identity-mint call. Whether to keep this fallback or refuse is a policy call for a human (#1940 open).
RISK-VALUE: DERIVED — migration decision = return targetOS == "windows", nil @ tools/desk/cmd/deskpushguard/hookinstall.go:201 — on Unix the exact anchored hook runs the guard from the root-owned 0755 install dir (Makefile line 95), so keeping it without --force never downgrades to a PATH-resolved guard; on Windows that /opt path cannot exist, so migrating is the only working outcome. Exact-content matching (hookinstall.go:71-77, line-ending normalised) closes the earlier substring-marker residual: a foreign hook that merely names the tool is now refused; the supplemental TestHookInstallForeignAndPartialPair and TestHookInstallLegacyMigration pass.
RISK-VALUE: DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:55 — the PATH resolution the brief requires for a fresh install; observed fail-closed this pass: with the binary absent, `/bin/sh -c 'set -e; exec "$(command -v <absent>)"'` exits 127, so git aborts the push.
RISK-VALUE: NAMED, NOT DERIVED — Windows shim target = deskpushguard.exe %* @ tools/desk/cmd/deskpushguard/hookinstall.go:65 — matches the brief's "the .cmd calling deskpushguard.exe from PATH"; its behaviour with the binary absent needs cmd.exe on a native Windows host, the same gap as row 5 (#1942).

Cited issues, read today with the verifier token: #1942, #1927, #1940, #1941, #1800 and #1435 are open.

This verifier made no commit, push, post, filing, dispatch or claim change.

Verification-Attestation: medici-finance/assay#3883 run=d40b4980c37e6db0b6437608458dc677c9ed83d96eeaae6947b315e081650a13 source=65a6418cd90c921153db509370212b1cdcd4f5e1 brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=any

**VERIFY: BLOCKED** — row 5 has no native-Windows observation (#1942) and row 8 prints rc=6 for want of an identity that reads open PRs on every watched repo. By hand, 9 of 11 rows meet their Expect (1, 2, 3, 4, 6, 7, 9, 10, 11); row 9 is vacuous (#1927). Two risk-bearing values are NAMED, NOT DERIVED (#1940, #1942), and the risk-classing question is open (#1941). No product defect was observed. Status stays implemented.


### Non-implementer verifier re-run — 2026-10-21, merged main 471fa0febe6d — VERIFY: BLOCKED

Merged main 471fa0febe6d4370b973cf2380a0513f6a1d7efd, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer verifier (claude-opus-5-5) as assay-verifier-app[bot], admitted by `deskdispatch --check-verifier` (exit 0, issue #3990). Hand runs on a darwin/arm64 host (go1.27.2, git 2.56.0, installed desk tools v1.0.54) in the detached home worktree at that sha, with TMPDIR pointed at a scratch directory outside the home. Row 10 also ran network-off in the assay-verify:go1.27-py image as uid 65534 (nobody), against a full-history local clone at the verified sha whose working tree is byte-identical to the home (recursive diff, .git excluded), with the roster mounted read-only and a linux/arm64 statusgen built from the verified sha's own statusgen source. Mutation proofs ran in a git-archive copy outside the home; the tracked tree is unmodified apart from this Evidence.

Since the earlier 2026-10-21 pass at 65a6418cd90c (67 commits): of the declared inputs (the three skill bodies, desk-shell.md, the committed hook shim, deskpushguard, deskrelease, deskboard, reviewloop, skillslint, cellctl, the Makefile and the windows-port stream), only this brief changed, by that pass's Evidence landing. No row outcome moved, except that row 8's live read now fails on a different error.


No statusgen verifyrun execution witness was produced this pass.

**Risk-bearing values.** Triggered because the brief's own paths include a risk-classed one (tools/desk/cmd/deskpushguard; lint raises risk-files-crossread) and the change rebinds the identity-mint binary deskrelease executes. Enumeration covered deskrelease github.go, deskpushguard hookinstall.go and skillslint posixtoken.go, re-read at 471fa0febe6d (all byte-identical to 65a6418cd90c):

- `name = "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70; `"desktoken.exe"` @ github.go:72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; fallback `exec.LookPath(name)` @ github.go:80.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ tools/desk/cmd/deskpushguard/hookinstall.go:55; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:65.
- anchored legacy hook body ending `exec /opt/desk-tools/bin/deskpushguard "$@"` @ hookinstall.go:71-77; migration decision `return targetOS == "windows", nil` @ hookinstall.go:201.
- modes `0o755` @ hookinstall.go:91,99 and `0o644` @ hookinstall.go:101.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding, since a wrong binary receives the identity-mint call during a release and a leaked credential is not undone by a redeploy; (2) the anchored-hook match and migration decision, which decide whether a root-owned absolute guard path is swapped for PATH resolution; (3) the shim exec targets, since a wrong target means the push guard does not run. Modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — both installers put every tools/desk/cmd binary into one install directory, so in an installed layout the sibling is the installed desktoken; substituting it needs write access to the directory that already holds the running deskrelease.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; then PATH order decides which binary gets the identity-mint call. Keeping this fallback or refusing is a policy call for a human (#1940 open).
RISK-VALUE: DERIVED — migration decision = return targetOS == "windows", nil @ tools/desk/cmd/deskpushguard/hookinstall.go:201 — on Unix the exact anchored hook runs the guard from the root-owned install dir, so keeping it without --force never downgrades to a PATH-resolved guard; on Windows that /opt path cannot exist, so migrating is the only working outcome. Ownership is exact-content matching (hookinstall.go:71-77), so a foreign hook that merely names the tool is refused, which row 11's mutation proof exercises.
RISK-VALUE: DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:55 — the PATH resolution the brief requires for a fresh install; under `set -e` an absent binary makes the hook exit non-zero (127), so git aborts the push rather than skipping the guard.
RISK-VALUE: NAMED, NOT DERIVED — Windows shim target = deskpushguard.exe %* @ tools/desk/cmd/deskpushguard/hookinstall.go:65 — matches the brief's "the .cmd calling deskpushguard.exe from PATH"; its behaviour with the binary absent needs cmd.exe on a native Windows host, the same gap as row 5 (#1942).

Cited issues, read today with the verifier token: #1942, #1940, #1941, #1927, #1800 and #1435 are open.

This verifier made no commit, push, post, filing, dispatch or claim change.

Verification-Attestation: medici-finance/assay#3990 run=c829a9ca4ff504481db7cffdd0a7dd29d08cc3b2fa0a7f29435b72b7a82b914f source=471fa0febe6d4370b973cf2380a0513f6a1d7efd brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=any

**VERIFY: BLOCKED** — row 5 has no native-Windows observation (#1942) and row 8 prints rc=6 because the forge returned HTTP 504 on the open-PR read and, with that cleared, because the installed desk tools drift from the verified tree (blocker: #4159). 9 of 11 rows meet their Expect (1, 2, 3, 4, 6, 7, 9, 10, 11), with row 10 run network-off in the container; row 9 is vacuous (#1927). Two risk-bearing values are NAMED, NOT DERIVED (#1940, #1942), and the risk-classing question is open (#1941). No product defect was observed. Status stays implemented.
### Non-implementer verifier re-run — 2026-10-30, merged main 5fdae0d07b58 — VERIFY: FAIL

Merged main 5fdae0d07b58aba9042b112258727ac33862bd93, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer verifier (claude-opus-5-5, tier strong) as assay-verifier-app[bot], admitted by `deskdispatch --check-verifier` (exit 0, issue #5006). `deskpathguard rederive` reports the table unprotected: 11 rows from base, 0 author-added. Host rows ran through the installed statusgen v1.0.67 `verifyrun` on a darwin/arm64 host (go1.27.2, git 2.56.0, installed desk tools v1.0.67) in the detached home worktree at that sha, with no GH_TOKEN in the environment. Row 10 (check:ci) ran inside a closed admission bracket in the pinned verify-runner image with `--network none`, the home and its git directory mounted read-only. Diagnostics and mutation proofs ran in a git-archive copy outside the home; the tracked tree is unmodified apart from this Evidence.

Since the 2026-10-21 pass at 471fa0febe6d (2396 commits): deskrelease github.go, deskpushguard hookinstall.go and its test, skillslint, desk-shell.md, the committed hook shim and portability-audit.md are unchanged. The three skill bodies, the Makefile, cellctl, deskboard, reviewloop, deskrelease main.go (no change to the desktoken binding) and minor deskpushguard imports changed. New since that pass: the desk-tools hotfix overlay (commits e84ef425f, 42c281f97, 3ae22ea4f, 2026-10-25) added two non-test `"/opt/desk-tools` literals in deskkit hotfix.go, which moves row 6.

Execution witness, host rows:

Verification-Attestation: medici-finance/assay#5006 run=c910b58d4e1963d580b146522fc3083f43e0315607f3905930118c87380a1dff source=5fdae0d07b58aba9042b112258727ac33862bd93 brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=strong

The host witness records exit status and an output hash per row; for rows 1, 6 and 8 its pass/fail word is not the Expect verdict. The hand-run bullets below read each output against its Expect.

Execution witness, row 10 (check:ci), closed admission bracket, pinned verify-runner image, `--network none`; `verifyrun --bracket-digest` reports `verdict=match`:

Tree-Digest: sha256:cfdf07f40a2df989e39bf8731b9ab1560820a9f060814e7bcda533b83a0590da
Container-Image: sha256:f073d208c69e1e2f5ce5b680ad536d7a3cef3c80756823b9643cab4f7d1068aa
Verification-Attestation: medici-finance/assay#5006 run=c910b58d4e1963d580b146522fc3083f43e0315607f3905930118c87380a1dff source=5fdae0d07b58aba9042b112258727ac33862bd93 brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c910b58d4e1963d580b146522fc3083f43e0315607f3905930118c87380a1dff source=5fdae0d07b58aba9042b112258727ac33862bd93 tree=sha256:cfdf07f40a2df989e39bf8731b9ab1560820a9f060814e7bcda533b83a0590da witness=sha256:6237e808ab0e3e2584861844b7026c9d2ef1e2435eec4f0f8eb2d9ff4789dce0 opened=2026-10-30T17:53:44Z closed=2026-10-30T17:58:14Z before=receipt after=check-verifier

Hand-run reading of each row (same sha; diagnostics in a git-archive copy outside the home):

- **Row 1** (2026-10-30): `grep -n -e 'mktemp' -e '/tmp/' -e '~/.config' plugins/assay/skills/pr-review-desk/SKILL.md plugins/assay/skills/pr-shepherd/SKILL.md plugins/assay/skills/worker-desk/SKILL.md | grep -vc 'desk-shell.md' || true` — expected `0`; observed exit 0, prints `0` (the witness output hash 9a271f2a916b is the hash of `0` plus newline). The one raw hit is worker-desk SKILL.md line 1043, `file in the config home (desk-shell.md §Config home: ...)`, which names the mechanism section. Expect met. The witness's `fail` word comes from verifyrun reading the Expect `0` as grep's zero-match exit 1, which the row's `|| true` neutralises.
- **Row 2** (2026-10-30): `grep -c -e '## Scratch files' -e '## Config home' plugins/assay/references/desk-shell.md` — expected `2`; observed exit 0, prints `2` (headings at desk-shell.md lines 103 and 160). Expect met.
- **Row 3** (2026-10-30): `deskboard actions --help 2>&1 | grep -c -- '--out'` — expected `>= 1`; observed exit 0, prints `1` with the installed deskboard v1.0.67 (sourceSHA 15ab949bd); usage line `--out string  write primary output to a caller-minted file`. Expect met.
- **Row 4** (2026-10-30): `cd tools/desk && go test -count=1 -run 'TestHookInstallUnix' ./cmd/deskpushguard/` — expected PASS; observed exit 0, `ok  github.com/medici-finance/assay/tools/desk/cmd/deskpushguard`; with -v, `--- PASS: TestHookInstallUnix (0.00s)`. Expect met.
- **Row 5** (2026-10-30): `cd tools/desk && GOOS=windows go test -count=1 -run 'TestHookInstallWindows' ./cmd/deskpushguard/` — expected PASS; observed could-not-run on this host: exit 1, `fork/exec <go-tmp>/deskpushguard.test.exe: exec format error`, because a darwin host cannot execute the Windows test binary. Supporting only: `GOOS=windows go test -c` builds clean (PE32+ executable (console) Aarch64, for MS Windows) and `GOOS=windows go vet` exits 0. Not a pass (#1942, #4106).
- **Row 6** (2026-10-30): `git grep -n '"/opt/desk-tools' HEAD -- 'tools/desk/**/*.go' | grep -vc _test.go || true` — expected `1`, the sole remaining hit being cellctl's `DESK_TOOLS_BIN`-overridable default; observed exit 0, prints `3` (witness output hash 1121cfccd591 is the hash of `3` plus newline). The three non-test hits: cellctl cell.go line 440, `return e.GetOr("DESK_TOOLS_BIN", "/opt/desk-tools/bin")`; deskkit hotfix.go line 37, `DefaultHotfixOverlay = "/opt/desk-tools/hotfix"`; deskkit hotfix.go line 41, `DefaultDeskToolsBin = "/opt/desk-tools/bin"`. deskrelease still has no hit, so the occurrence this brief removed stays removed. The two new hits came with the desk-tools hotfix overlay (2026-10-25), are overridable through DESK_TOOLS_HOTFIX / DESK_TOOLS_BIN, and serve a feature the Windows build refuses (deskkit hotfixowner_windows.go rejects every overlay path). They are still non-test `/opt/desk-tools` literals in shared deskkit code, so the row's Expect is not met. Expect not met.
- **Row 7** (2026-10-30): `cd tools/skillslint && go test -count=1 -run 'TestPosixTokenRow' ./...` — expected PASS (fail-first fixture); observed exit 0, `ok  github.com/medici-finance/assay/tools/skillslint`; with -v, `--- PASS: TestPosixTokenRow`, `_UnixExampleFenceExempt`, `_CleanSkillNoNotices`. Fail-first proof in a scratch copy: with posixTokenPattern replaced by a never-matching regexp, exit 1, `posixtoken_test.go:38: notices = 0, want 3 (mktemp, /tmp/, ~/.config), got []`. Expect met.
- **Row 8** (2026-10-30): `deskboard actions --out /tmp/a.json && reviewloop plan --actions /tmp/a.json --dry-run; echo rc=$?` — expected `rc=0`; observed could-not-run: prints `rc=6`. The trailing `echo` makes the process exit 0, which is why the witness writes `pass exit=0`; its output hash 0aed07d0d143 is not the hash of `rc=0`. Repeated by hand with the same environment, no GH_TOKEN: `deskboard actions` fails closed with `cannot read open PRs for <private watched repo>: review-queue GraphQL error: Resource not accessible by integration`, writes no actions file, and `reviewloop plan` never runs. The read ran as an App integration, not as a stored personal login. The row needs an identity that reads open PRs on every watched repo (#4159). No product defect observed.
- **Row 9** (2026-10-30): `statusgen --root . --consumers windows-port/12; echo $?` — expected `0`; observed exit 0, prints `consumers: no brief files in the diff against 5fdae0d07b58aba9042b112258727ac33862bd93 — nothing to corroborate` then `0`. Expect met, but vacuous: the diff on merged main is empty and the trailing `echo $?` always exits 0 (#1927).
- **Row 10** (2026-10-30): `statusgen --root . --lint` — expected `0` PROBLEMs; observed could-not-run as a verdict on this brief: exit 1, `PROBLEM: desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, `LINT: FAIL 1 problem(s)`, both in the bracketed network-off container (witness above) and in a host run before this Evidence was written. No PROBLEM names windows-port/12; its only lint lines are NOTICEs (two one-sided depends edges, to windows-port/02 and windows-port/03). Offline lint cannot read another brief's human approval, so a whole-tree clean lint cannot be observed network-off while that transition stands (#4823). Supplemental, no row credit: the same lint on the host with `--acceptance-forge` and the verifier token exits 0, `LINT: PASS`.
- **Row 11** (2026-10-30): `cd tools/desk && go test -count=1 -run 'TestHookInstallIdempotentAndForeignRefusal' ./cmd/deskpushguard/` — expected PASS; observed exit 0, `ok ...`; with -v, `--- PASS: TestHookInstallIdempotentAndForeignRefusal (0.00s)`. Mutation in a scratch copy: hookinstall.go line 197 `if force {` changed to `if true || force {` gives exit 1, `hookinstall_test.go:127: writeHooks over a foreign hook without --force should refuse, got no error`. Expect met.

Supplemental, no row credit:

- On darwin, `go test -count=1 -v -run 'TestHookInstallLegacyMigration|TestHookInstallForeignAndPartialPair|TestHookInstallStaticAsset' ./cmd/deskpushguard/` in tools/desk exits 0 with all three `--- PASS`.
- The windows-ci-leg workflow now has a `desk-windows-tests` job running `go test ./...` in tools/desk on windows-latest, so #1942's premise that the leg never runs the deskpushguard tests is out of date. Its newest nightly run (2026-10-30, at dc163d57ee0e, an ancestor of the verified sha, not the verified sha) failed: 76 tools/desk packages FAIL and 48 ok (#2070). In deskpushguard, `TestHookInstallStaticAsset` (`published static shim differs from the anchored Unix hook`), `TestHookInstallUnix` (`pre-push is not executable: mode -rw-rw-rw-`) and the two crlf cases of `TestHookInstallLegacyMigration` (`refusing to clobber unrecognised hook ... ("#!/bin/sh\r\r")`) fail on native Windows. The log also has gofmt failures across the tree, which points to a CRLF checkout. `TestHookInstallWindows` is not in the failure list, but the run is not verbose, so there is no PASS line for it either. Not an observation at the verified sha; it discharges nothing.

**Risk-bearing values.** Triggered because the brief's own paths include a risk-classed one (tools/desk/cmd/deskpushguard) and the change rebinds the identity-mint binary deskrelease executes. Enumeration covered deskrelease github.go, deskpushguard hookinstall.go and skillslint posixtoken.go, all byte-identical to 471fa0febe6d and re-read at 5fdae0d07b58:

- `name = "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70; `"desktoken.exe"` @ github.go:72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; fallback `exec.LookPath(name)` @ github.go:80.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ tools/desk/cmd/deskpushguard/hookinstall.go:55; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:65.
- anchored legacy hook body ending `exec /opt/desk-tools/bin/deskpushguard "$@"` @ hookinstall.go:71-77; migration decision `return targetOS == "windows", nil` @ hookinstall.go:201.
- modes `0o755` @ hookinstall.go:91,99 and `0o644` @ hookinstall.go:101.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding, since a wrong binary receives the identity-mint call during a release and a leaked credential is not undone by a redeploy; (2) the anchored-hook match and migration decision, which decide whether a root-owned absolute guard path is swapped for PATH resolution; (3) the shim exec targets, since a wrong target means the push guard does not run. Modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — both installers put every tools/desk/cmd binary into one install directory, so in an installed layout the sibling is the installed desktoken; substituting it needs write access to the directory that already holds the running deskrelease.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; then PATH order decides which binary gets the identity-mint call. Keeping this fallback or refusing is a policy call for a human (#1940 open).
RISK-VALUE: DERIVED — migration decision = return targetOS == "windows", nil @ tools/desk/cmd/deskpushguard/hookinstall.go:201 — on Unix the exact anchored hook runs the guard from the root-owned install dir, so keeping it without --force never downgrades to a PATH-resolved guard; on Windows that /opt path cannot exist, so migrating is the only working outcome. Ownership is exact-content matching (hookinstall.go:71-77), so a foreign hook that merely names the tool is refused, which row 11's mutation proof exercises. The native-Windows crlf migration failures above are at an older sha and outside the verified run.
RISK-VALUE: NAMED, NOT DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:55 — it matches the brief's PATH resolution and fails closed when the binary is absent (`sh -c 'set -e; exec "$(command -v <absent>)"'` exits 127, so git aborts the push). Whether a fresh install should anchor the guard by PATH at all, given that the install directory is documented as off PATH and a same-named binary earlier on PATH would run instead, is an open maintainer decision (#3432).
RISK-VALUE: NAMED, NOT DERIVED — Windows shim target = deskpushguard.exe %* @ tools/desk/cmd/deskpushguard/hookinstall.go:65 — matches the brief's "the .cmd calling deskpushguard.exe from PATH"; its behaviour with the binary absent needs cmd.exe on a native Windows host, the same gap as row 5 (#1942), and the same PATH-anchor question (#3432).

Cited issues, read today with the verifier token: #4823, #4159, #4106, #3432, #2070, #1942, #1941, #1940, #1927 and #1435 are open; #5006 is the closed attestation record.

This verifier made no commit, push, post, filing, dispatch or claim change.

**VERIFY: FAIL** — row 6 prints `3`, not `1`: besides cellctl, deskkit hotfix.go now carries two non-test `/opt/desk-tools` defaults added by the 2026-10-25 hotfix overlay. They are Unix-only and env-overridable, and deskrelease stays at zero, so the fix may be a reviewed re-definition of the row rather than a code change. Rows 5, 8 and 10 could not run here: no native Windows host (#1942); no identity that reads open PRs on every watched repo (#4159); offline whole-tree lint is red only on desktools-v2/65's acceptance transition (#4823). Rows 1, 2, 3, 4, 7, 9 and 11 meet their Expect; row 9 is vacuous (#1927). Three risk-bearing values are NAMED, NOT DERIVED (#1940, #3432, #1942), and the risk-classing question is open (#1941). Status stays implemented.

### Non-implementer verifier re-run — 2026-11-01, merged main 703a1d9ca092 — VERIFY: FAIL

Merged main 703a1d9ca092d176bdbae87cab4954a39300da56, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer verifier (claude-opus-5-5, tier any) as assay-verifier-app[bot], admitted by `deskdispatch --check-verifier` (exit 0, issue #5116). `deskpathguard rederive` reports 11 rows from base, 0 author-added. Host rows ran through the installed statusgen v1.0.67 `verifyrun` on a darwin/arm64 host (go1.27.2, git 2.56.0, installed desk tools v1.0.67) in the detached home worktree at that sha, with no GH_TOKEN in the environment. Row 10 (check:ci) ran inside a closed admission bracket in the published verify-runner image, by digest, with `--network none`. Diagnostics and mutation proofs ran in a git-archive copy outside the home. Since the previous pass at 5fdae0d07b58, the only declared inputs that changed are pr-review-desk SKILL.md (prose) and deskrelease cut.go (a comment); the Verify table is unchanged.

Execution witness, host rows:

Verification-Attestation: medici-finance/assay#5116 run=30c6397deaea730c698faabbddc4b8b47189caf71497786729d7fae60886625e source=703a1d9ca092d176bdbae87cab4954a39300da56 brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=any

The host witness records exit status and an output hash per row; for rows 1, 6 and 8 its pass/fail word is not the Expect verdict. The hand-run bullets below read each output against its Expect.

Execution witness, row 10 (check:ci), closed admission bracket, verify-runner image, `--network none`; `verifyrun --bracket-digest` reports `verdict=match`:

Tree-Digest: sha256:a81459a4e091c6e08588b15ed170d0f0a4a52dfd514c35b0cf8eadc4b7ddd2fa
Container-Image: sha256:f073d208c69e1e2f5ce5b680ad536d7a3cef3c80756823b9643cab4f7d1068aa
Verification-Attestation: medici-finance/assay#5116 run=30c6397deaea730c698faabbddc4b8b47189caf71497786729d7fae60886625e source=703a1d9ca092d176bdbae87cab4954a39300da56 brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=any
Admission-Bracket: run=30c6397deaea730c698faabbddc4b8b47189caf71497786729d7fae60886625e source=703a1d9ca092d176bdbae87cab4954a39300da56 tree=sha256:a81459a4e091c6e08588b15ed170d0f0a4a52dfd514c35b0cf8eadc4b7ddd2fa witness=sha256:0d55b7186b9bbd203397329fdea33b425579b69c30364e887e9e42853da9c7f4 opened=2026-11-01T00:53:39Z closed=2026-11-01T00:58:25Z before=receipt after=check-verifier

Bracket setup: linux/amd64 emulated on the host; host user; default seccomp; GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, HOME=/tmp/h, a container-local GOCACHE. The home, its git directory, the receipt and the operator's assay config directory were mounted read-only, the last because lint refuses a roster it cannot owner-check; only a scratch output directory was writable.

Three earlier bracket attempts were discarded and earn no credit, all from my container setup and none reaching a row verdict on the tree: (a) a mount typo left the digested root empty (sha256:e3b0c442...), and the container refused before any row; (b) with no roster in the container, row 10 exited 5 with `no roster configured`, output hash 8b077c866004; (c) with the roster file mounted alone, row 10 exited 5 because its parent directory is owned by uid 0, output hash ec7f0734a85d. One unbracketed lint probe in the same container configuration gave the same result as the credited run, and a close-bracket first issued from the wrong directory was refused and re-issued from the home.

Hand-run reading of each row (same sha; diagnostics in a git-archive copy outside the home):

- **Row 1** (2026-11-01): `grep -n -e 'mktemp' -e '/tmp/' -e '~/.config' plugins/assay/skills/pr-review-desk/SKILL.md plugins/assay/skills/pr-shepherd/SKILL.md plugins/assay/skills/worker-desk/SKILL.md | grep -vc 'desk-shell.md' || true` — expected `0`; observed exit 0, prints `0` (the witness output hash 9a271f2a916b is the hash of `0` plus newline). The one raw hit is worker-desk SKILL.md line 1043, which names desk-shell.md §Config home. Expect met. The witness's `fail` word comes from verifyrun reading the Expect `0` as grep's zero-match exit 1, which the row's `|| true` neutralises.
- **Row 2** (2026-11-01): `grep -c -e '## Scratch files' -e '## Config home' plugins/assay/references/desk-shell.md` — expected `2`; observed exit 0, prints `2` (headings at desk-shell.md lines 103 and 160). Expect met.
- **Row 3** (2026-11-01): `deskboard actions --help 2>&1 | grep -c -- '--out'` — expected `>= 1`; observed exit 0, prints `1` with the installed deskboard v1.0.67; usage line `--out string  write primary output to a caller-minted file`. Expect met.
- **Row 4** (2026-11-01): `cd tools/desk && go test -count=1 -run 'TestHookInstallUnix' ./cmd/deskpushguard/` — expected PASS; observed exit 0; with -v, `--- PASS: TestHookInstallUnix (0.00s)`. Expect met.
- **Row 5** (2026-11-01): `cd tools/desk && GOOS=windows go test -count=1 -run 'TestHookInstallWindows' ./cmd/deskpushguard/` — expected PASS; observed could-not-run on this host: exit 1, `fork/exec <go-tmp>/deskpushguard.test.exe: exec format error`, because a darwin host cannot execute the Windows test binary. Supporting only: `GOOS=windows go test -c` builds a PE32+ Aarch64 executable and `GOOS=windows go vet` exits 0. Earns no pass (#1942, #4106).
- **Row 6** (2026-11-01): `git grep -n '"/opt/desk-tools' HEAD -- 'tools/desk/**/*.go' | grep -vc _test.go || true` — expected `1`, the sole remaining hit being cellctl's `DESK_TOOLS_BIN`-overridable default; observed exit 0, prints `3` (witness output hash 1121cfccd591 is the hash of `3` plus newline). The three non-test hits: cellctl cell.go line 440, `e.GetOr("DESK_TOOLS_BIN", "/opt/desk-tools/bin")`; deskkit hotfix.go line 37, `DefaultHotfixOverlay = "/opt/desk-tools/hotfix"`; deskkit hotfix.go line 41, `DefaultDeskToolsBin = "/opt/desk-tools/bin"`. deskrelease has zero hits. **Observed failure of the row as written**, tracked by #5011 (open), where re-defining the row under review is one of the listed resolutions. The witness's `pass` word reflects the pipeline's exit, not the count.
- **Row 7** (2026-11-01): `cd tools/skillslint && go test -count=1 -run 'TestPosixTokenRow' ./...` — expected PASS (fail-first fixture); observed exit 0; with -v, `--- PASS: TestPosixTokenRow`, `_UnixExampleFenceExempt`, `_CleanSkillNoNotices`. Fail-first proof in a scratch copy: with posixTokenPattern replaced by a never-matching regexp, `--- FAIL: TestPosixTokenRow`, `posixtoken_test.go:38: notices = 0, want 3 (mktemp, /tmp/, ~/.config), got []`. Expect met.
- **Row 8** (2026-11-01): `deskboard actions --out /tmp/a.json && reviewloop plan --actions /tmp/a.json --dry-run; echo rc=$?` — expected `rc=0`; observed could-not-run: prints `rc=6`. The trailing `echo` makes the process exit 0, which is why the witness writes `pass exit=0`. `deskboard actions` fails closed with `cannot read open PRs for <private watched repo>: review-queue GraphQL error: Resource not accessible by integration`, so `reviewloop plan` never runs. The row needs an identity that reads open PRs on every watched repo (#4159). No product defect observed.
- **Row 9** (2026-11-01): `statusgen --root . --consumers windows-port/12; echo $?` — expected `0`; observed exit 0 and `0`, on the clean tree in the witness and again by hand after the witness edit (`0 corroborated, 0 disproved, 6 unchecked`). Expect met, but vacuous: nothing is corroborated on merged main and the trailing `echo $?` always exits 0 (#1927). A separate diagnostic in a scratch clone printed `1` over a different base, 011f14965ef2, spanning 30 briefs; its one DISPROVED claim is a tools/desk/go.mod line of another brief, not this one, and the probe earns no credit.
- **Row 10** (2026-11-01): `statusgen --root . --lint` — expected `0` PROBLEMs; observed could-not-run as a verdict on this brief: exit 1, `PROBLEM: desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, `LINT: FAIL 1 problem(s)`, in the bracketed network-off container (witness above). No PROBLEM names windows-port/12; its only lint lines are NOTICEs (two one-sided depends edges, to windows-port/02 and windows-port/03). Offline lint cannot read another brief's human approval, so a whole-tree clean lint cannot be observed network-off while that transition stands (#4823).
- **Row 11** (2026-11-01): `cd tools/desk && go test -count=1 -run 'TestHookInstallIdempotentAndForeignRefusal' ./cmd/deskpushguard/` — expected PASS; observed exit 0; with -v, `--- PASS: TestHookInstallIdempotentAndForeignRefusal (0.00s)`. Mutation in a scratch copy: hookinstall.go line 197 `if force {` changed to `if true || force {` gives `--- FAIL: TestHookInstallIdempotentAndForeignRefusal`, `hookinstall_test.go:127: writeHooks over a foreign hook without --force should refuse, got no error`. Expect met.

Supplemental, no row credit:

- Host lint with `--acceptance-forge` and the verifier token exits 0, `LINT: PASS`.
- windows-ci-leg's latest schedule run, 2026-10-31 at ancestor e00fd446df3a (run 41190741296): the desk-windows-tests and windows-smoke jobs concluded failure, windows-bootstrap-smoke success. The failed-step log for desk-windows-tests carries 2473 `TestGofmtClean` lines of `not gofmt-formatted` and 43 tools/desk package result lines (36 FAIL, 7 ok), with no result line for cmd/deskpushguard and no `TestHookInstallWindows` line. It is an older sha and discharges nothing on row 5 (#2070).

**Risk-bearing values.** Triggered because the brief's own paths include a risk-classed one (tools/desk/cmd/deskpushguard) and the change rebinds the identity-mint binary deskrelease executes. Enumeration covered deskrelease github.go, deskpushguard hookinstall.go and skillslint posixtoken.go, re-read at 703a1d9ca092:

- `name = "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70; `"desktoken.exe"` @ github.go:72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; fallback `exec.LookPath(name)` @ github.go:80.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ tools/desk/cmd/deskpushguard/hookinstall.go:55; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:65.
- anchored legacy hook body ending `exec /opt/desk-tools/bin/deskpushguard "$@"` @ hookinstall.go:76; foreign-hook gate `if force {` @ hookinstall.go:197; migration decision `return targetOS == "windows", nil` @ hookinstall.go:201.
- modes `0o755` @ hookinstall.go:91,99 and `0o644` @ hookinstall.go:101.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding, since a wrong binary receives the identity-mint call during a release and a leaked credential is not undone by a redeploy; (2) the anchored-hook match and migration decision, which decide whether a root-owned absolute guard path is swapped for PATH resolution; (3) the shim exec targets, since a wrong target means the push guard does not run. Modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — both installers put every tools/desk/cmd binary into one install directory, so in an installed layout the sibling is the installed desktoken; substituting it needs write access to the directory that already holds the running deskrelease.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; then PATH order decides which binary gets the identity-mint call. Keeping this fallback or refusing is a policy call for a human (#1940 open).
RISK-VALUE: DERIVED — migration decision = return targetOS == "windows", nil @ tools/desk/cmd/deskpushguard/hookinstall.go:201 — on Unix the exact anchored hook runs the guard from the root-owned install dir, so keeping it without --force never downgrades to a PATH-resolved guard; on Windows that /opt path cannot exist, so migrating is the only working outcome. A foreign hook is refused without --force, which row 11's mutation proof exercises.
RISK-VALUE: NAMED, NOT DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:55 — it matches the brief's PATH resolution and fails closed when the binary is absent. Whether a fresh install should anchor the guard by PATH at all, given that a same-named binary earlier on PATH would run instead, is an open maintainer decision (#3432).
RISK-VALUE: NAMED, NOT DERIVED — Windows shim target = deskpushguard.exe %* @ tools/desk/cmd/deskpushguard/hookinstall.go:65 — matches the brief's "the .cmd calling deskpushguard.exe from PATH"; its behaviour with the binary absent needs cmd.exe on a native Windows host, the same gap as row 5 (#1942), and the same PATH-anchor question (#3432).

Cited issues, read 2026-11-01 with the verifier token: #5011, #4823, #4159, #4106, #3432, #2070, #1942, #1941, #1940, #1927 and #1435 are open; #5116 is the closed attestation record.

This verifier made no commit, push, post, filing, dispatch or claim change.

**VERIFY: FAIL** — row 6 prints `3`, not `1`, as at the previous pass: besides cellctl, deskkit hotfix.go carries two non-test `/opt/desk-tools` defaults from the 2026-10-25 hotfix overlay (#5011). Rows 5, 8 and 10 could not run here: no native Windows host (#1942); no identity that reads open PRs on every watched repo (#4159); offline whole-tree lint is red only on desktools-v2/65's acceptance transition (#4823). Rows 1, 2, 3, 4, 7, 9 and 11 meet their Expect; row 9 is vacuous (#1927). Three risk-bearing values are NAMED, NOT DERIVED (#1940, #3432, #1942), and the risk-classing question is open (#1941). Status stays implemented.
### Non-implementer verifier re-run — 2026-11-13, merged main f9c836b11e51

Merged main f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer verifier (claude-opus-5-5, tier strong) as assay-verifier-app[bot], admitted by `deskdispatch --check-verifier` (exit 0, attestation record medici-finance/assay#6398). Since the previous pass at 703a1d9ca092 the Verify table was re-authored (commits 4d0165377, 65e6432c2 and 9eb7bc14b): rows 1–11 are now deterministic offline, and the native-Windows and live-forge checks moved to rows 12 and 13, both classed `gate:human`. The code under the risk-bearing values (deskrelease github.go, deskpushguard hookinstall.go, skillslint posixtoken.go) is unchanged since that pass.

One attempt, credited: rows 1–11 ran through the pinned statusgen v1.0.83 `verifyrun --rows 1-11` inside one closed admission bracket, in the published verify-runner v1.0.83 image by digest (linux/arm64, go1.27.3, git 2.56.0), with `--network none`, a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, a fresh read-only module cache, and no GIT_CONFIG_GLOBAL. The home, its git directory, the admission receipt and a copy of the operator roster were mounted read-only; only a scratch output directory was writable. Attempt window 2026-11-13T06:10:28Z to 06:11:38Z. `statusgen verifyrun --bracket-digest` reports `verdict=match`. The home stayed clean.

Execution witness, rows 1–11 (check, check:ci, check +mutation), closed admission bracket:

Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6398 run=a43e09b0fc5ff9e2588e54afebabe368d05a373519529f46b11394f3e5903273 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a43e09b0fc5ff9e2588e54afebabe368d05a373519529f46b11394f3e5903273 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:7c6bfa0f4c3f781bf8e32c4efdce05b02799b3221876d8f1fa90c93fb3c89eb2 opened=2026-11-13T06:10:43Z closed=2026-11-13T06:11:38Z before=receipt after=check-verifier

Rows 12 and 13 are classed `gate:human` and were left out of the `--rows` selection: a person decides them on the verify-gate, outside the model transcription lane, and this verifier could not run either one here.


Hand-run reading of each witnessed row against its Expect (output hashes checked against the printed values with `shasum -a 256`):

- **Row 1**: expected exit 0 and `0`; observed exit 0, output hash 9a271f2a916b, which is `0` plus newline. The one raw grep hit is worker-desk SKILL.md line 1060, which names desk-shell.md §Config home. Expect met.
- **Row 2**: expected `2`; observed exit 0, hash 53c234e5e847 (`2`). The headings are at desk-shell.md lines 103 (Scratch files) and 160 (Config home). Expect met.
- **Row 3**: expected `>= 1` from a deskboard built from the tree; observed exit 0, hash 4355a46b19d3 (`1`). Expect met.
- **Row 4**: expected `1`; observed exit 0, `1`: `--- PASS: TestHookInstallUnix`. Expect met.
- **Row 5**: expected exit 0 and `1`; observed exit 0, `1`: the GOOS=windows vet exits 0 and `--- PASS: TestHookInstallWindows` (writeHooks with a windows target writes the `pre-push.cmd` pair). Expect met.
- **Row 6**: expected exit 0, silent; observed exit 0 with empty output (hash e3b0c44298fc). deskrelease github.go carries `exec.LookPath` at line 80, and no non-test deskrelease file carries an `/opt/desk-tools` literal. Expect met.
- **Row 7**: expected `1`; observed exit 0, `1`: `--- PASS: TestPosixTokenRow`. Expect met.
- **Row 8**: expected `>= 1`; observed exit 0, `1`, the step at pr-review-desk SKILL.md line 379. Expect met.
- **Row 9**: expected `2`; observed exit 0, `2`: portability-audit.md lines 30 (push-guard shim) and 32 (deskrelease desktoken path). Expect met.
- **Row 10**: expected `1`; observed exit 0, `1`: a tree-built skillslint printed `POSIX-TOKEN: PASS` network-off. Expect met.
- **Row 11**: expected `1`; observed exit 0, `1`: `--- PASS: TestHookInstallIdempotentAndForeignRefusal`. Expect met.

Supplemental probes, no row credit, run 2026-11-13 06:11:57Z–06:12:39Z on the host in a git-archive copy of f9c836b11e51 outside the home:

- Row 11 mutation: hookinstall.go line 197 `if force {` changed to `if true || force {` gives `--- FAIL: TestHookInstallIdempotentAndForeignRefusal` with `hookinstall_test.go:127: writeHooks over a foreign hook without --force should refuse, got no error`. Unmutated, the same copy passes. The control discriminates.
- Row 7 fail-first: with posixTokenPattern replaced by a never-matching regexp, `--- FAIL: TestPosixTokenRow` with `posixtoken_test.go:38: notices = 0, want 3 (mktemp, /tmp/, ~/.config), got []`.

**Risk-bearing values.** Triggered because the brief's own paths include a risk-classed one (tools/desk/cmd/deskpushguard) and the change rebinds the identity-mint binary deskrelease executes. Enumeration covered deskrelease github.go, deskpushguard hookinstall.go and skillslint posixtoken.go, re-read at f9c836b11e51:

- `name := "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70; `"desktoken.exe"` @ github.go:72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; fallback `exec.LookPath(name)` @ github.go:80.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ tools/desk/cmd/deskpushguard/hookinstall.go:55; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:65.
- anchored legacy hook body ending `exec /opt/desk-tools/bin/deskpushguard "$@"` @ hookinstall.go:76; foreign-hook gate `if force {` @ hookinstall.go:197; migration decision `return targetOS == "windows", nil` @ hookinstall.go:201.
- modes `0o755` @ hookinstall.go:91,99 and `0o644` @ hookinstall.go:101.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding, since a wrong binary receives the identity-mint call during a release and a leaked credential is not undone by a redeploy; (2) the anchored-hook match and migration decision, which decide whether a root-owned absolute guard path is swapped for PATH resolution; (3) the shim exec targets, since a wrong target means the push guard does not run. Modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — both installers put every tools/desk/cmd binary into one install directory, so in an installed layout the sibling is the installed desktoken; substituting it needs write access to the directory that already holds the running deskrelease.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; then PATH order decides which binary gets the identity-mint call. Keeping this fallback or refusing is a policy call for a human (medici-finance/assay#1940, open).
RISK-VALUE: DERIVED — migration decision = return targetOS == "windows", nil @ tools/desk/cmd/deskpushguard/hookinstall.go:201 — on Unix the exact anchored hook runs the guard from the root-owned install dir, so keeping it without --force never downgrades to a PATH-resolved guard; on Windows that /opt path cannot exist, so migrating is the only working outcome. A foreign hook is refused without --force, which row 11 and its mutation probe exercise.
RISK-VALUE: NAMED, NOT DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:55 — it matches the brief's PATH resolution and fails closed when the binary is absent. Whether a fresh install should anchor the guard by PATH at all, given that a same-named binary earlier on PATH would run instead, is an open maintainer decision (medici-finance/assay#3432).
RISK-VALUE: NAMED, NOT DERIVED — Windows shim target = deskpushguard.exe %* @ tools/desk/cmd/deskpushguard/hookinstall.go:65 — matches the brief's "the .cmd calling deskpushguard.exe from PATH"; its behaviour under cmd.exe is row 12's native-Windows check (medici-finance/assay#1942), with the same PATH-anchor question (medici-finance/assay#3432).

The three NAMED, NOT DERIVED values are policy or native-host questions held on open issues. None is a value this brief's rows could show wrong, and none was observed wrong here; the risk-classing question itself is open (medici-finance/assay#1941).

Cited issues, read 2026-11-13 as the verifier App: medici-finance/assay#4823, #4159, #4106, #3432, #1942, #1941, #1940 and #1435 are open; #6398 is the closed attestation record.

This verifier made no code change and filed no issue. Its only forge writes are the dispatch claim, this Evidence landing, its outcome record and the draft PR that carries them.

**VERIFY: PASS** — rows 1–11 meet their Expect at f9c836b11e51 in one closed, network-off admission bracket (bracket digest verdict=match); the row 11 mutation and row 7 fail-first probes discriminate. Rows 12 (native Windows host) and 13 (live forge identity) are `gate:human` and could not run here; they stay with a person on the verify-gate. Three risk-bearing values remain NAMED, NOT DERIVED on open issues (medici-finance/assay#1940, #3432, #1942). The verified flip is held while the closure lint is red elsewhere (medici-finance/assay#4823); status stays implemented.

### Non-implementer verifier re-run — 2026-11-14, merged main 876ca4bca37c

Merged main 876ca4bca37c465d80158bc8c11a5f9346736ef0, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer verifier (claude-opus-5-5, tier strong) as assay-verifier-app[bot], admitted by `deskdispatch --check-verifier` (exit 0, attestation record medici-finance/assay#6483), on the v1.0.84 tool pin. Since the previous pass at f9c836b11e51 (144 commits), the only declared input that changed is one line of worker-desk SKILL.md (line 721, `--gate-human` prose about brief-shaped item keys); it adds no mechanism literal. The Verify table and the code under the risk-bearing values (deskrelease github.go, deskpushguard hookinstall.go, skillslint posixtoken.go) are unchanged.

Two attempts. Attempt 1 (2026-11-14T05:36:00Z to 05:44:12Z) opened a bracket and then ran no row: the container step was given `--rows 1-11`, and statusgen v1.0.84 refused it ("refusing --rows \"1-11\": the Verify table carries no row 1-11. No row ran"). That attempt was superseded. Attempt 2 (05:44:44Z to 05:53:07Z) is the credited run. Rows 1–11 ran through the pinned statusgen v1.0.84 `verifyrun --rows 1,2,3,4,5,6,7,8,9,10,11` inside one closed admission bracket, in the published verify-runner v1.0.84 image by digest (linux/arm64, go1.27.3, git 2.56.1). The container ran with `--network none`, a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, a fresh read-only module cache and no GIT_CONFIG_GLOBAL. The home, its git directory and the admission receipt were mounted read-only, and only a scratch output directory was writable. `statusgen verifyrun --bracket-digest` reports `verdict=match`, and the home stayed clean through both attempts.

Execution witness, rows 1–11 (check, check:ci, check +mutation), closed admission bracket:

Tree-Digest: sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0
Container-Image: sha256:a0d6bbd15f1e1891bca9429673015f8e8ce85fc63cd561fe9cf7303f2ef3f279
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6483 run=92786d5b2b8d6a3932f48d6b136786cd1310b1cba94eae8936c0486c8efbf545 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=92786d5b2b8d6a3932f48d6b136786cd1310b1cba94eae8936c0486c8efbf545 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 tree=sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0 witness=sha256:ce14012820de225ae90087f823bb3a0fe79ab9ce22c22e8e109af0b2c75002b7 opened=2026-11-14T05:52:38Z closed=2026-11-14T05:53:07Z before=receipt after=check-verifier

Rows 12 and 13 are classed `gate:human` and were left out of the `--rows` selection. A person decides them on the verify-gate, outside the model transcription lane, and this verifier could not run either one here.


Hand-run reading of each witnessed row against its Expect (output hashes checked against the printed values with `shasum -a 256`):

- **Row 1**: expected exit 0 and `0`; observed exit 0, output hash 9a271f2a916b, which is `0` plus newline. The one raw grep hit is worker-desk SKILL.md line 1060, which names desk-shell.md §Config home. Expect met.
- **Row 2**: expected `2`; observed exit 0, hash 53c234e5e847 (`2`). The headings are at desk-shell.md lines 103 (Scratch files) and 160 (Config home). Expect met.
- **Row 3**: expected `>= 1` from a deskboard built from the tree; observed exit 0, hash 4355a46b19d3 (`1`). Expect met.
- **Row 4**: expected `1`; observed exit 0, hash 4355a46b19d3 (`1`), the count of `--- PASS: TestHookInstallUnix` lines. Expect met.
- **Row 5**: expected exit 0 and `1`; observed exit 0, hash 4355a46b19d3 (`1`). The GOOS=windows vet passed (the `&&` chain reached the test), and `--- PASS: TestHookInstallWindows` was counted once. Expect met.
- **Row 6**: expected exit 0, silent; observed exit 0 with empty output (hash e3b0c44298fc). deskrelease github.go carries `exec.LookPath` at line 80, and no non-test deskrelease file carries an `/opt/desk-tools` literal. Expect met.
- **Row 7**: expected `1`; observed exit 0, hash 4355a46b19d3 (`1`) for `--- PASS: TestPosixTokenRow`. Expect met.
- **Row 8**: expected `>= 1`; observed exit 0, hash 4355a46b19d3 (`1`), the step at pr-review-desk SKILL.md line 379. Expect met.
- **Row 9**: expected `2`; observed exit 0, hash 53c234e5e847 (`2`): portability-audit.md lines 30 (push-guard shim) and 32 (deskrelease desktoken path). Expect met.
- **Row 10**: expected `1`; observed exit 0, hash 4355a46b19d3 (`1`): a tree-built skillslint printed `POSIX-TOKEN: PASS` network-off. Expect met.
- **Row 11**: expected `1`; observed exit 0, hash 4355a46b19d3 (`1`) for `--- PASS: TestHookInstallIdempotentAndForeignRefusal`. Expect met.

Supplemental probes, no row credit, run on the host in git-archive copies of 876ca4bca37c outside the home (GOWORK=off, GOPROXY=off, a throwaway HOME):

- Row 11 mutation, 2026-11-14 05:45:41Z–05:45:46Z: unmutated, `--- PASS: TestHookInstallIdempotentAndForeignRefusal`. With hookinstall.go line 197 `if force {` changed to `if true || force {`, the result is `--- FAIL: TestHookInstallIdempotentAndForeignRefusal` with `hookinstall_test.go:127: writeHooks over a foreign hook without --force should refuse, got no error`. The control discriminates.
- Row 7 fail-first, 2026-11-14 05:45:15Z–05:45:17Z: unmutated, `--- PASS: TestPosixTokenRow`. With posixTokenPattern replaced by a never-matching regexp, the result is `--- FAIL: TestPosixTokenRow` with `posixtoken_test.go:38: notices = 0, want 3 (mktemp, /tmp/, ~/.config), got []`.

**Risk-bearing values.** The check is triggered because the brief's own paths include a risk-classed one (tools/desk/cmd/deskpushguard) and the change rebinds the identity-mint binary that deskrelease executes. Enumeration covered deskrelease github.go, deskpushguard hookinstall.go and skillslint posixtoken.go, re-read at 876ca4bca37c, where every literal sits at the same line as at the previous pass:

- `name := "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70; `"desktoken.exe"` @ github.go:72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; fallback `exec.LookPath(name)` @ github.go:80.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ tools/desk/cmd/deskpushguard/hookinstall.go:55; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:65.
- anchored legacy hook body ending `exec /opt/desk-tools/bin/deskpushguard "$@"` @ hookinstall.go:76; foreign-hook gate `if force {` @ hookinstall.go:197; migration decision `return targetOS == "windows", nil` @ hookinstall.go:201.
- modes `0o755` @ hookinstall.go:91,99 and `0o644` @ hookinstall.go:101.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding, because a wrong binary receives the identity-mint call during a release, and a leaked credential is not undone by a redeploy. (2) The anchored-hook match and the migration decision, which decide whether a root-owned absolute guard path is swapped for PATH resolution. (3) The shim exec targets, because a wrong target means the push guard does not run. The modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — both installers put every tools/desk/cmd binary into one install directory, so in an installed layout the sibling is the installed desktoken; substituting it needs write access to the directory that already holds the running deskrelease.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; then PATH order decides which binary gets the identity-mint call. Keeping this fallback or refusing is a policy call for a human (medici-finance/assay#1940, open).
RISK-VALUE: DERIVED — migration decision = return targetOS == "windows", nil @ tools/desk/cmd/deskpushguard/hookinstall.go:201 — on Unix the exact anchored hook runs the guard from the root-owned install dir, so keeping it without --force never downgrades to a PATH-resolved guard; on Windows that /opt path cannot exist, so migrating is the only working outcome. A foreign hook is refused without --force, which row 11 and its mutation probe exercise.
RISK-VALUE: NAMED, NOT DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:55 — it matches the brief's PATH resolution and fails closed when the binary is absent. Whether a fresh install should anchor the guard by PATH at all, given that a same-named binary earlier on PATH would run instead, is an open maintainer decision (medici-finance/assay#3432).
RISK-VALUE: NAMED, NOT DERIVED — Windows shim target = deskpushguard.exe %* @ tools/desk/cmd/deskpushguard/hookinstall.go:65 — matches the brief's "the .cmd calling deskpushguard.exe from PATH"; its behaviour under cmd.exe is row 12's native-Windows check (medici-finance/assay#1942), with the same PATH-anchor question (medici-finance/assay#3432).

The three NAMED, NOT DERIVED values are policy or native-host questions held on open issues. None is a value this brief's rows could show wrong, and none was observed wrong here. The risk-classing question itself is open (medici-finance/assay#1941).

The v1.0.84 container route for protected-table acceptance transitions does not bear on this brief: its table carries no acceptance transition, and the two rows still held are `gate:human` rows that need a native Windows host and a live forge identity. The closure hold is unchanged too. An offline `statusgen --root . --lint` at this commit exits 1 on three PROBLEMs, all protected-table acceptance transitions of other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54), and none on this brief (medici-finance/assay#4823).

Cited issues, read 2026-11-14 as the verifier App: medici-finance/assay#4823, #4159, #4106, #3432, #1942, #1941 and #1940 are open; #6483 is the closed attestation record.

This verifier made no code change and filed no issue. Its only forge writes are this Evidence landing, its outcome record and the draft PR that carries them.

**VERIFY: PASS** — rows 1–11 meet their Expect at 876ca4bca37c in one closed, network-off admission bracket (bracket digest verdict=match); the row 11 mutation and row 7 fail-first probes discriminate. Rows 12 (native Windows host) and 13 (live forge identity) are `gate:human` and could not run here; they stay with a person on the verify-gate. Three risk-bearing values remain NAMED, NOT DERIVED on open issues (medici-finance/assay#1940, #3432, #1942). The verified flip is held while the closure lint is red elsewhere (medici-finance/assay#4823); status stays implemented.

### Non-implementer verifier re-run — 2026-11-25, merged main 77ff0f2222a2

Merged main 77ff0f2222a28df926c38ad30fea4a368173712e, medici-finance/assay. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Dispatched non-implementer verifier (claude-opus-5-5, tier strong) running as the verifier App, admitted by `deskdispatch --check-verifier` (exit 0, attestation record medici-finance/assay#7732), on the v1.0.94 tool pin. The delivery merge 34e93fbd6 is an ancestor of this head. Since the previous pass at 876ca4bca37c (2637 commits), the Verify table and the code under the risk-bearing values (deskpushguard hookinstall.go, skillslint posixtoken.go, the desktoken resolver in deskrelease github.go) are unchanged, as are the pre-push shim and portability-audit.md. Declared inputs that did change: desk-shell.md, the three skill bodies, deskboard, deskpushguard main.go and tests, and deskrelease github.go outside the resolver (a bounded HTTP client and a capped response-body read, both from shared library code outside this brief's scope).

One attempt, 2026-11-25T06:49:24Z to 06:50:14Z: rows 1–11 ran through the pinned statusgen v1.0.94 `verifyrun --rows 1,2,3,4,5,6,7,8,9,10,11` inside one closed admission bracket, in the published verify-runner v1.0.94 image by digest only (no platform override). The container ran with `--network none`, a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, a fresh read-only module cache and no global git config. The home, its git directory and the admission receipt were mounted read-only, and only a scratch output directory was writable. `statusgen verifyrun --bracket-digest` reports `verdict=match`, and the home stayed clean before, during and after the bracket. Credit is left for the desk to derive after landing.

Execution witness, rows 1–11 (check, check:ci, check +mutation), closed admission bracket:

Tree-Digest: sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7732 run=5c281fafa4d9261975300c05e903f2dfa841d72c29a483b91e59a8c87f21c631 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5c281fafa4d9261975300c05e903f2dfa841d72c29a483b91e59a8c87f21c631 source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6 witness=sha256:995e0955a2cb675b9c3a28c8fd06c6510410f12affa4b5c543ec6c00dff62bf4 opened=2026-11-25T06:49:37Z closed=2026-11-25T06:50:14Z before=receipt after=check-verifier

Rows 12 and 13 are classed `gate:human` and were left out of the `--rows` selection. A person decides them on the verify-gate, outside the model transcription lane, and this verifier could not run either one here.


Hand reading of each witnessed row against its Expect (output hashes checked against the printed values with `shasum -a 256`: 9a271f2a916b is `0`, 4355a46b19d3 is `1`, 53c234e5e847 is `2`, each with a newline, and e3b0c44298fc is empty output):

- **Row 1**: expected exit 0 and `0`; observed exit 0, hash 9a271f2a916b (`0`). The one raw grep hit is worker-desk SKILL.md line 1092, which names desk-shell.md §Config home. Expect met.
- **Row 2**: expected `2`; observed exit 0, hash 53c234e5e847 (`2`). The headings sit at desk-shell.md lines 145 (Scratch files) and 204 (Config home). Expect met.
- **Row 3**: expected `>= 1` from a deskboard built from the tree; observed exit 0, hash 4355a46b19d3 (`1`). Expect met.
- **Row 4**: expected `1`; observed exit 0, hash 4355a46b19d3 (`1`), the count of `--- PASS: TestHookInstallUnix` lines. Expect met.
- **Row 5**: expected exit 0 and `1`; observed exit 0, hash 4355a46b19d3 (`1`). The GOOS=windows vet passed, since the `&&` chain reached the test, and `--- PASS: TestHookInstallWindows` was counted once. Expect met.
- **Row 6**: expected exit 0, silent; observed exit 0 with empty output (hash e3b0c44298fc). deskrelease github.go carries `exec.LookPath` at line 80, and no non-test deskrelease file carries an `/opt/desk-tools` literal. Expect met.
- **Row 7**: expected `1`; observed exit 0, hash 4355a46b19d3 (`1`) for `--- PASS: TestPosixTokenRow`. Expect met.
- **Row 8**: expected `>= 1`; observed exit 0, hash 4355a46b19d3 (`1`), the step at pr-review-desk SKILL.md line 386. Expect met.
- **Row 9**: expected `2`; observed exit 0, hash 53c234e5e847 (`2`): portability-audit.md lines 30 (push-guard shim) and 32 (deskrelease desktoken path). Expect met.
- **Row 10**: expected `1`; observed exit 0, hash 4355a46b19d3 (`1`): a tree-built skillslint printed `POSIX-TOKEN: PASS` network-off. Expect met.
- **Row 11**: expected `1`; observed exit 0, hash 4355a46b19d3 (`1`) for `--- PASS: TestHookInstallIdempotentAndForeignRefusal`. Expect met.

Supplemental probes, no row credit, run on the host before the bracket in git-archive copies of 77ff0f2222a2 outside the home (GOWORK=off, GOPROXY=off, a throwaway HOME):

- Row 11 mutation, 2026-11-25 06:49:10Z–06:49:15Z: unmutated, `--- PASS: TestHookInstallIdempotentAndForeignRefusal`. With hookinstall.go line 197 `if force {` changed to `if true || force {`, the result is `--- FAIL: TestHookInstallIdempotentAndForeignRefusal` with `hookinstall_test.go:127: writeHooks over a foreign hook without --force should refuse, got no error`. The control discriminates.
- Row 7 fail-first, 2026-11-25 06:49:15Z–06:49:16Z: unmutated, `--- PASS: TestPosixTokenRow`. With posixTokenPattern replaced by a never-matching regexp, the result is `--- FAIL: TestPosixTokenRow` with `posixtoken_test.go:38: notices = 0, want 3 (mktemp, /tmp/, ~/.config), got []`. The fixture discriminates.

**Risk-bearing values.** The check is triggered because the brief's own paths include a risk-classed one (tools/desk/cmd/deskpushguard, which the offline lint still flags with a `risk-files-crossread` NOTICE on this brief) and the change rebinds the identity-mint binary that deskrelease executes. Enumeration covered deskrelease github.go, deskpushguard hookinstall.go and skillslint posixtoken.go, re-read at 77ff0f2222a2, where every literal sits at the same line as at the previous pass:

- `name := "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70; `"desktoken.exe"` @ github.go:72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; fallback `exec.LookPath(name)` @ github.go:80.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ tools/desk/cmd/deskpushguard/hookinstall.go:55; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:65.
- anchored legacy hook body ending `exec /opt/desk-tools/bin/deskpushguard "$@"` @ hookinstall.go:76; foreign-hook gate `if force {` @ hookinstall.go:197; migration decision `return targetOS == "windows", nil` @ hookinstall.go:201.
- modes `0o755` @ hookinstall.go:91,99 and `0o644` @ hookinstall.go:101.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

The new github.go lines since the previous pass (the bounded HTTP client and capped body read) call shared library code and introduce no literal in this file.

Ranked: (1) the desktoken binding, because a wrong binary receives the identity-mint call during a release, and a leaked credential is not undone by a redeploy. (2) The anchored-hook match and the migration decision, which decide whether a root-owned absolute guard path is swapped for PATH resolution. (3) The shim exec targets, because a wrong target means the push guard does not run. The modes and the advisory lint pattern are reversible and rank last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(os.Executable()), "desktoken") @ tools/desk/cmd/deskrelease/github.go:75 — both installers put every tools/desk/cmd binary into one install directory, so in an installed layout the sibling is the installed desktoken; substituting it needs write access to the directory that already holds the running deskrelease.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath("desktoken") @ tools/desk/cmd/deskrelease/github.go:80 — reached only when no co-located sibling exists; then PATH order decides which binary gets the identity-mint call. Keeping this fallback or refusing is a policy call for a human (medici-finance/assay#1940, open).
RISK-VALUE: DERIVED — migration decision = return targetOS == "windows", nil @ tools/desk/cmd/deskpushguard/hookinstall.go:201 — on Unix the exact anchored hook runs the guard from the root-owned install dir, so keeping it without --force never downgrades to a PATH-resolved guard; on Windows that /opt path cannot exist, so migrating is the only working outcome. A foreign hook is refused without --force, which row 11 and its mutation probe exercise.
RISK-VALUE: NAMED, NOT DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:55 — it matches the brief's PATH resolution and fails closed when the binary is absent. Whether a fresh install should anchor the guard by PATH at all, given that a same-named binary earlier on PATH would run instead, is an open maintainer decision (medici-finance/assay#3432).
RISK-VALUE: NAMED, NOT DERIVED — Windows shim target = deskpushguard.exe %* @ tools/desk/cmd/deskpushguard/hookinstall.go:65 — matches the brief's "the .cmd calling deskpushguard.exe from PATH"; its behaviour under cmd.exe is row 12's native-Windows check (medici-finance/assay#1942), with the same PATH-anchor question (medici-finance/assay#3432).

The three NAMED, NOT DERIVED values are policy or native-host questions held on open issues. None is a value this brief's rows could show wrong, and none was observed wrong here. The risk-classing question itself is open (medici-finance/assay#1941).

An offline `statusgen --root . --lint` at this commit, run on the host without forge reads, exits 1 on three PROBLEMs, all protected-table acceptance transitions of other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54) asking for `--acceptance-forge`, and none on this brief (medici-finance/assay#4823).

Cited issues, read 2026-11-25 as the verifier App: medici-finance/assay#4823, #4159, #4106, #3432, #1942, #1941, #1940 and #5011 are open; #7732 is the closed attestation record. Row 6 was graded as the Verify table states it at this head, scoped to the deskrelease tool; the two deskkit hotfix-overlay literals that medici-finance/assay#5011 reports sit outside that scope, and this verifier did not decide that issue.

This verifier made no code change, filed no issue and made no forge write.

**VERIFY: PASS** — rows 1–11 meet their Expect at 77ff0f2222a2 in one closed, network-off admission bracket (bracket digest verdict=match); the row 11 mutation and row 7 fail-first probes discriminate. Rows 12 (native Windows host, medici-finance/assay#1942) and 13 (live forge identity, medici-finance/assay#4159) are `gate:human` and could not run here; they stay with a person on the verify-gate. Three risk-bearing values remain NAMED, NOT DERIVED on open issues (medici-finance/assay#1940, #3432, #1942).

### Non-implementer verifier run — 2026-12-19, merged main 17891d2825b4 — BLOCKED

Tree-Digest: sha256:83a43a0f1937a901b3c1419780ea24df5b9c045b50cc4f81e75451e72718018f
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9341 run=a3e52a4b2274467a62faf1001f444eb3985b2e3786154a6c211f33afb8f9e546 source=17891d2825b48e0b2cba11d9471f030d508b3a90 brief=docs/streams/windows-port/brief-12-deposix-skill-prose-and-constants.md model=claude-sonnet-5-5 tier=any
Admission-Bracket: run=a3e52a4b2274467a62faf1001f444eb3985b2e3786154a6c211f33afb8f9e546 source=17891d2825b48e0b2cba11d9471f030d508b3a90 tree=sha256:83a43a0f1937a901b3c1419780ea24df5b9c045b50cc4f81e75451e72718018f witness=sha256:b12c723307ded0d4841aa42bc96350f43130f9a5be672518c750e6d830194877 opened=2026-12-19T04:34:50Z closed=2026-12-19T04:42:52Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Merged main 17891d2825b48e0b2cba11d9471f030d508b3a90, medici-finance/assay. Dispatched non-implementer verifier (claude-sonnet-5-5, tier any), admitted by `deskdispatch --check-verifier` (medici-finance/assay#9341, run a3e52a4b2274467a62faf1001f444eb3985b2e3786154a6c211f33afb8f9e546); statusgen v1.0.104. Brief frontmatter: gate: model; risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}. Fail-first selection still applies by row text: `statusgen/failfirst.go:186` also selects a row whose authored Command and Expect match `riskBearingRowRe` (statusgen/unrun.go:108). That selects row 8 (Expect "live end-to-end"), row 11 (Expect "Mutating") and row 13 (Command "live flow", "live forge identity"). This run recorded no fail-first witness. Rows 8 and 11 have no current fail-first witness and stay uncovered. Row 13 is `gate:human`.

One attempt, 2026-12-19T04:34:50Z to 04:42:52Z (bracket open to close). The rows ran through `statusgen verifyrun --sandbox=container-netns` inside one closed admission bracket, in the pinned verify-runner image ghcr.io/medici-finance/verify-runner@sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5 (`--pull never --network none --read-only`, the flags the open step printed, module cache, git-history copy and roster copy mounted read-only). `--close-bracket` exited 0 and `--bracket-digest` reported verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1.

Row accounting (witness grade binds): 10 pass (rows 1, 2, 3, 4, 5, 6, 7, 9, 10, 11), 1 fail (row 8), 2 could-not-run (rows 12 and 13), of 13 Verify rows.

Row 8 fails: `grep -c -F -e 'deskboard actions --out' plugins/assay/skills/pr-review-desk/SKILL.md` prints 0 and exits 1. Cause as context: medici-finance/assay#8352 (commit fc7cb6c476) renamed pr-review-desk to review-desk; the pr-review-desk SKILL.md is now a 26-line redirect stub with no procedure, and the rewritten step that row 8 looks for lives at plugins/assay/skills/review-desk/SKILL.md line 394 (`deskboard actions --out "$ACTIONS"`). This is a stale check definition, not a regrade: a Verify-row amendment re-pointing row 8 (and the pr-review-desk path in row 1's guard list) to review-desk is requested on medici-finance/assay#8580, which tracks re-pointing delivered Verify rows. Row 1 passes as authored, but it now guards the stub for pr-review-desk, so that part of its coverage is thin until the same amendment lands. Row 13 depends on the same step.

Row 12 is `gate:human` with no command (native Windows host, medici-finance/assay#1942). Row 13 is `gate:human +flow` and needs a live forge identity and the deskboard and reviewloop binaries; the shell reported exit 127 in the offline container, so it is could-not-run (medici-finance/assay#4159). Neither row is a fail of this brief.

Risk-bearing values. The trigger fires because the brief's paths include a risk-classed one (tools/desk/cmd/deskpushguard) and the change rebinds the identity-mint binary that deskrelease executes. Enumeration covered tools/desk/cmd/deskrelease/github.go, tools/desk/cmd/deskpushguard/hookinstall.go and tools/skillslint/posixtoken.go at this head:
- `name := "desktoken"` @ tools/desk/cmd/deskrelease/github.go:70; `desktoken.exe` @ github.go:72; sibling `filepath.Join(filepath.Dir(exe), name)` @ github.go:75; fallback `exec.LookPath(name)` @ github.go:80.
- unix shim target `exec "$(command -v deskpushguard)" "$@"` @ tools/desk/cmd/deskpushguard/hookinstall.go:55; Windows shim target `deskpushguard.exe %*` @ hookinstall.go:65; legacy anchored body `exec /opt/desk-tools/bin/deskpushguard "$@"` @ hookinstall.go:76.
- foreign-hook gate `if force {` @ hookinstall.go:197; migration decision `return targetOS == "windows", nil` @ hookinstall.go:201; modes `0o755` @ hookinstall.go:91,99 and `0o644` @ hookinstall.go:101.
- `posixTokenPattern = mktemp|/tmp/|~/\.config` @ tools/skillslint/posixtoken.go:34; `unixExampleFenceMarker = "unix"` @ posixtoken.go:42.

Ranked: (1) the desktoken binding, because a wrong binary receives the identity-mint call and a leaked credential is not undone by a redeploy; (2) the migration decision and foreign-hook gate; (3) the shim exec targets; the modes and lint pattern last.

RISK-VALUE: DERIVED — desktoken sibling = filepath.Join(filepath.Dir(exe), name) @ tools/desk/cmd/deskrelease/github.go:75 — both installers put the desk binaries in one install directory, so the sibling is the installed desktoken; replacing it needs write access to the directory already holding the running deskrelease.
RISK-VALUE: NAMED, NOT DERIVED — desktoken fallback = exec.LookPath(name) @ tools/desk/cmd/deskrelease/github.go:80 — reached only without a co-located sibling; PATH order then decides which binary receives the mint call. Keep-or-refuse is a policy call for a human (medici-finance/assay#1940).
RISK-VALUE: DERIVED — migration decision = return targetOS == "windows", nil @ tools/desk/cmd/deskpushguard/hookinstall.go:201 — on Unix the exact anchored hook runs a root-owned guard, so keeping it without --force never downgrades to a PATH-resolved guard; on Windows the /opt path cannot exist, so migrating is the only working outcome. Foreign hooks are refused without --force (`if force {` @ hookinstall.go:197), which row 11 exercises.
RISK-VALUE: NAMED, NOT DERIVED — unix shim exec target = "$(command -v deskpushguard)" @ tools/desk/cmd/deskpushguard/hookinstall.go:55 — matches the brief's PATH resolution and fails closed when the binary is absent; whether a fresh install should anchor the guard by PATH at all is an open maintainer decision (medici-finance/assay#3432).
RISK-VALUE: NAMED, NOT DERIVED — Windows shim target = deskpushguard.exe %* @ tools/desk/cmd/deskpushguard/hookinstall.go:65 — matches the brief's PATH call; its behaviour under cmd.exe is row 12's native-Windows check (medici-finance/assay#1942).

None of the NAMED values is one this brief's rows could show wrong, and none was observed wrong here. The risk-classing question is open (medici-finance/assay#1941).


This verifier made no code change, filed no issue and made no forge write.

**VERIFY: BLOCKED** — no acceptance obligation was observed to fail. Row 8 keeps its witness grade `fail` at 17891d2825b4: the pr-review-desk skill is now a redirect stub after medici-finance/assay#8352, so its grep for `deskboard actions --out` finds nothing. The delivered step exists in review-desk (plugins/assay/skills/review-desk/SKILL.md line 394). This is a stale check definition, and an amendment is requested on medici-finance/assay#8580. Rows 1-7 and 9-11 pass in the closed bracket (verdict=match). Rows 12 and 13 are `gate:human` and could-not-run. Still uncovered: fail-first witnesses for the risk-bearing rows 8 and 11, the re-pointed row 8 check, and the human rows 12 and 13. `--credit` reads `credit=credited` for this run's bracket.

## Review
Gate: **model**. Reviewer's questions: (1) is the prose diff a pure how-rename — same steps, same
order? (2) does the unix hook still work from a linked worktree (core.hooksPath resolution)?
(3) row 3 — was `--out` added or already there, and is it documented in the verb's usage?
