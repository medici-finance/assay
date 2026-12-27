---
brief: assay:assay:windows-port:14
title: The Windows CI leg proves the desk-role runtime paths — pollers, tick, inbox, hooks — and retires the bash oracles it can
why: >-
  Brief 04's Windows leg proves `statusgen --lint` and a `--version` smoke; nothing on Windows
  has ever run a desk role's actual runtime path — the inbound poll, the PR poll, the tick
  emitter, the inbox walk, the push-guard hook. Briefs 11–13 make those paths native; without a
  leg that exercises them on windows-latest the "runs on Windows" claim for the desk roles rests
  on parity fixtures recorded on a Mac. This brief adds that leg, and for each bash oracle whose
  verb the leg proves, retires the script — the only point at which retirement is honest.
wave: 6
depends: ["windows-port/04", "windows-port/11", "windows-port/12", "windows-port/13", "windows-port/15"]
unblocks: []
effort: M
gate: human
gate-why: >-
  Adds jobs under `.github/workflows/` — a security-classified path an App credential cannot push
  (the same reason brief 04 and brief 10 are human-gated): a maintainer lands the workflow hunk
  from the staged copy. `irreversible: yes` records the workflow-path rule as brief 04 did; the
  other three answers are honestly no — the leg reads no secret beyond the read-only token the
  existing leg already uses. decision-trigger spec (corrected from `start`, assay#1679 F1):
  the exact staged-copy vs direct landing question (the same tension brief 10 named) is only
  well-formed once the implementer has the leg, and the Task section's own step 4 has the
  executor author `## Human decision` at pickup — that is `decision-trigger: spec`'s own
  definition, not `start`'s (a `start`-trigger brief is filed by the dispatcher between
  claim-acquire and worker launch, before any such authoring happens, which is exactly why the
  original `start` value made `deskdispatch --gate-human` refuse this brief on a still-unauthored
  placeholder section).
decision-trigger: spec
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
issues: [1435]
schema: brief-v2
authored: 2026-09-21 by the-desk (Bob) — windows-port authoring session, driver ask 2026-09-21
sources:
  - ".github/workflows/windows-ci-leg.yml (live; brief 04 done) — jobs windows-smoke, windows-bootstrap-smoke, arm64-native-smoke (held `if: false`): the leg this brief extends"
  - "ci/staged-workflows/ — the staged-copy landing pattern brief 04/06 used and brief 10 (PR #1432, not yet merged) names as a tension; the same landing question applies here"
  - "windows-port/11 (deskmonitor, desktick), /12 (hook-install, de-POSIX prose), /13 (deskinbox table+walk), /15 (deskinbox html+flow — SPLIT from the original /13 scope; the `deskinbox flow` step this brief's facts: line names is /15's deliverable, not /13's) — the verbs this leg proves; each keeps its .sh oracle until this brief"
  - "plugins/assay/scripts/{inbound-monitor,pr-monitor,tick-summary,assay-inbox}.sh — the oracles; `pdfingest.sh` (71 lines, curl+python3) is OUT of scope: it needs python3/docling regardless of shell and stays a documented-workaround row"
  - "docs/adopting-assay.md § Windows adopters (brief 05/09) — the doc that states what the leg proves; gains one sentence per proven path"
  - "freshness-checked 2026-09-21 @ 56491ce (origin/main): the live leg has three jobs, none exercising a desk verb beyond --version"
exec-tier: strong
exec-tier-why: >-
  Question (b): the leg must exercise four verbs against a live read on a runner with no bash
  in PATH by construction (the job removes Git-Bash from PATH), and its green must be
  attributable per verb; a leg that goes green because a step silently found bash proves nothing.
domain: complicated
consumers:
  - ".github/workflows/windows-ci-leg.yml (new job desk-role-paths; landed by a human from ci/staged-workflows/windows-ci-leg.yml): follow-up windows-port/14 (this brief)"
  - "plugins/assay/scripts/{inbound-monitor,pr-monitor,tick-summary,assay-inbox}.sh (retired once the leg is green at the head that proves each): follow-up windows-port/14 (this brief)"
  - "plugins/assay/skills/{pr-review-desk,intake-desk,inbox,ask-decision}/SKILL.md + references/tick-contract.md (drop the script fallback wording): follow-up windows-port/14 (this brief)"
  - "docs/adopting-assay.md § Windows adopters: follow-up windows-port/14 (this brief)"
  - "tools/desk/cmd/scanloop/monitor.go parity mode (removed with the oracle): follow-up windows-port/14 (this brief)"
version: 2
id: ea048fcd-b19e-466e-bbb5-7c768c57770d
files:
    - ci/staged-workflows/windows-ci-leg.yml
    - .github/workflows/windows-ci-leg.yml
    - plugins/assay/scripts/inbound-monitor.sh
    - plugins/assay/scripts/pr-monitor.sh
    - plugins/assay/scripts/tick-summary.sh
    - plugins/assay/scripts/assay-inbox.sh
    - tools/desk/cmd/scanloop/monitor.go
    - docs/adopting-assay.md
    - changelog/windows-port-14-leg.md
    - plugins/assay/references/tick-contract.md
checks:
  - id: "1"
    class: host
    tags: [risk-bearing]
    run: grep -rlE 'windows-(latest|[0-9]+|11-arm)|runs-on:.*windows' .github/workflows/ ci/staged-workflows/
    expect:
      - {kind: exit, op: ==, value: "1"}
    text: |-
      **Retired (#4106, ruling A) — native Windows execution is no longer CI-proven.** The leg this brief would extend was removed with the rest of the native-Windows CI, so no workflow, staged or live, runs on a Windows runner:
      no file listed. A `desk-role-paths` job has no CI home unless a new ruling restores a Windows runner.
  - id: 1a
    class: host
    tags: [mutation]
    run: 'd=$(mktemp -d) && mkdir -p "$d/.github/workflows" && printf ''jobs:\n  plant:\n    strategy:\n      matrix:\n        os: [ubuntu-latest, windows-latest]\n    runs-on: ${{ matrix.os }}\n'' > "$d/.github/workflows/plant.yml" && (cd "$d" && grep -rlE ''windows-(latest|[0-9]+|11-arm)|runs-on:.*windows'' .github/workflows/; echo "exit=$?")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: .github/workflows/plant.yml}
      - {kind: lines, op: contains, value: exit=0}
    text: |-
      **Mutation for row 1** — row 1's check goes red when a Windows workflow is planted back (a scratch tree; the working tree is not touched):
      prints the planted `plant.yml` path, then `exit=0` — the opposite of row 1's `exit=1`, so row 1 would catch a native-Windows job added without a new ruling. The plant uses the matrix form (`runs-on: ${{ matrix.os }}` with a `windows-latest` entry) because it is the harder case: the pattern also catches a plain `runs-on: windows-…` line
  - id: "2"
    class: host
    run: grep -rl 'Get-Command bash' .github/workflows/ ci/staged-workflows/
    expect:
      - {kind: exit, op: ==, value: "1"}
    text: |-
      **PATH-scrub assertion — not CI-proven since #4106.** No workflow carries it:
      A run without bash is proved only by row 7, operator-run on a native Windows host.
  - id: "3"
    class: host
    run: cd tools/desk && GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/deskmonitor ./cmd/desktick ./cmd/deskinbox ./cmd/deskpushguard ./cmd/deskboot
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **The five verbs still build for Windows** (a Linux cross-compile; no native run is CI-proven since #4106):
      A build does not show any verb runs on native Windows.
  - id: "4"
    class: host
    tags: [dereference]
    run: grep -rlE 'windows-(latest|[0-9]+|11-arm)|runs-on:.*windows' .github/workflows/
    expect:
      - {kind: exit, op: ==, value: "1"}
    text: |-
      **DEREFERENCE — native run at this head: no CI run exists to read** (#4106). The dereference is row 7's operator run on a native Windows host, with its OS/arch and head SHA recorded in Evidence. Confirm no CI claims it:
      the native-run half is could-not-check until row 7's host run is recorded
  - id: "5"
    class: human
    target: '`git diff --name-status origin/main -- plugins/assay/scripts/ | grep -c ''^D''`'
    text: |-
      Retirement honest: for each deleted script, the PR body cites row 7's native-host run at this head + the parity test;
      equals the number of scripts the body claims retired
  - id: "6"
    class: host
    run: grep -c -e 'inbound-monitor.sh' -e 'pr-monitor.sh' -e 'tick-summary.sh' -e 'assay-inbox.sh' plugins/assay/skills/*/SKILL.md plugins/assay/references/*.md
    expect:
      - {kind: exit, op: ==, value: "1"}
    text: |-
      No fallback wording left for retired scripts:
      (grep exits 1 when no file matches); every printed per-file count is `0` for each retired script. Expect re-written 2026-10-03 (#1862).
  - id: "7"
    class: human
    tags: [flow]
    target: '`deskboot intake-desk --dry-run`'
    text: |-
      What to look at: Pass, all of it, on a native Windows machine with no bash on the PATH: `deskboot intake-desk --dry-run` ends with 0, and it reports the inbound surface as armed.
      **Flow — a desk boots without bash**: on a native Windows host (operator-run; no CI leg exists since #4106, so this is never CI-proven): [command] with bash absent from PATH
      and the inbound surface reported as armed
  - id: "8"
    class: host
    run: 'gh issue list -R medici-finance/assay --label needs-decision --search ''decision-gate: windows-port/14'' --json number --jq length'
    expect:
      - {kind: stdout, op: ==, value: "1"}
    needs: [forge]
    text: 'Decision issue:'
  - id: "9"
    class: host
    run: statusgen --root . --consumers windows-port/14
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Consumers routing corroborated:'
  - id: "10"
    class: ci
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^LINT: PASS$'}
      - {kind: exit, op: unknown, value: "5"}
    text: |-
      Board lint:
      `0` PROBLEMs
---

# Brief 14 — The Windows leg proves the desk-role paths; retire the oracles

## Context
files: ci/staged-workflows/windows-ci-leg.yml (staged copy; the human promotes the hunk), .github/workflows/windows-ci-leg.yml (human-landed), plugins/assay/scripts/{inbound-monitor,pr-monitor,tick-summary,assay-inbox}.sh (deleted), the four skill bodies + references/tick-contract.md, tools/desk/cmd/scanloop/monitor.go, docs/adopting-assay.md, changelog/windows-port-14-leg.md
facts:
- new job `desk-role-paths` on `windows-latest`, PowerShell steps only, PATH scrubbed of Git-Bash (`$env:PATH = ($env:PATH -split ';' | Where-Object { $_ -notmatch 'Git' }) -join ';'`) and asserted (`Get-Command bash` must FAIL); then: `deskmonitor inbound --once --repos medici-finance/assay` (read-only, public repo, no token), `deskmonitor pr --once …`, `deskinbox flow medici-finance/assay`, `deskpushguard hook-install --dry-run`; each step's exit code and a one-line stdout hash uploaded as the job summary
- attribution: one step per verb, `continue-on-error: false`, no shared step — a red names the verb
- `tick-summary.sh` has no native verb: the unused `desktick` command was deleted; the Go grammar is `tools/desk/internal/tick`, called by `cellctl` cadence. Retiring the script needs a native caller first
- retirement rule: a script is deleted in this brief ONLY if (a) its verb's step is green on the leg at the head of this PR and (b) the parity test in 11/13 was green at that head; otherwise the script stays and the reason is recorded in the PR body
- landing: the workflow hunk goes to `ci/staged-workflows/` in this PR; the human promotes it (the `## Human decision` the executor authors at pickup frames staged-copy vs direct)
single-point-of-failure: the ONE control is the PATH-scrub assertion (without it a green leg could have used bash). Independent layer: 11/13's parity tests on a bash-less Go test run (`-tags nobash` or a runner without bash) — a different runner, different signal.

## Human decision
<!-- decision-trigger: spec — the executor authors this at pickup: the landing mechanism for
     the workflow hunk (staged copy promoted by a maintainer vs direct), the same question
     brief 10 raised; then files it via tools/decision-issue.sh ensure … --at spec. -->

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task
  instructions.
- Stop at `implemented` — you do not set verified/done.
- Never delete a script whose verb the leg has not proven at this PR's head.
- The leg reads only public data with no token; a step that needs a token is out of scope.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Author the `desk-role-paths` job in the staged copy per `facts:`.
2. Retire each oracle whose two conditions hold; drop the fallback wording in the skills and
   tick-contract.md; remove scanloop's parity mode when inbound-monitor.sh goes.
3. docs/adopting-assay.md: one sentence per proven path in the Windows section.
4. Author `## Human decision` at pickup; file the decision issue; changelog fragment.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). Row 4 and 7 depend on the
     human promoting the workflow hunk. -->

## Review
Gate: **human** (workflow path). Reviewer's questions: (1) row 2 — would the leg go red if bash
were on PATH? (2) is every retired script backed by BOTH a green step and a green parity test at
this head? (3) does any step need a token the leg does not have?
