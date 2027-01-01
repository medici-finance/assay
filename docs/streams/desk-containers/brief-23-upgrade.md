---
brief: assay:assay:desk-containers:23
title: "`cellctl upgrade` — one command that takes a cell to the newest release, and one that takes it back"
why: >-
  A fix that has merged does nothing for a running cell until three hand steps happen: install
  the new pinned binaries, update the plugin, and restart every desk. On 2026-10-14 the
  launch-lock fix sat unreleased while four desks failed on exactly that bug. `upgrade` does
  the install and the restart as one verified operation, so moving a cell onto a release is
  one command.
wave: 13
depends: ["desk-containers/19", "desk-containers/20"]
unblocks: ["desk-containers/21"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 4
authored: 2026-10-14 by a worker-desk fan-out session (assay:author-brief, opus-5.5; requested by the driver)
sources:
  - "Incident 2026-10-14: installed v1.0.41 lacked the #2709 launch-lock fix (6d576a565, merged after the tag); four of five desks failed at launch on that bug"
  - "tools/desk/cmd/deskinstall — installs the pinned desk-tools tarball and verifies each asset's sha256 against the pin (`<asset> <tag> <sha256>`)"
  - "tools/desk/cmd/upgrade-assay and deskversion — the umbrella version marker and its dry-run-first upgrade; this verb drives them, never a second resolver"
  - "desk-containers/19 — the rolling restart, itself an adapter onto the runner-lifecycle restart sequence"
  - "docs/proposals/non-ci-architecture/21-cell-operator-surface.md (added by this PR) — classifies `upgrade` as an interim bridge on today's installer; the target owner of upgrades is the cell-operation domain, with release/pin migration under R8"
  - "docs/proposals/non-ci-architecture/11-target-architecture.md §One semantic owner — Cell operation owns installation, resolved configuration, upgrades, recovery and revocation"
  - "The driver's stated preference (relayed, pending ratification via the medici-finance/assay#2890 merge): the plan names every other cell sharing the binaries, and apply refuses while any of them has live desks unless they are drained first or included explicitly (`--cells a,b`)"
  - "freshness-checked 2026-10-14 @ 0cb900584 (origin/main) — no cell-level upgrade verb"
  - "The driver's decision of 2026-12-30: an upgrade is one simple command to type. It replaces the stored plan, its id and its typed code, and the bare form that changes nothing"
exec-tier: strong
exec-tier-why: (b) crosses the installer, the version marker, the plugin cache and the restart; (c) a partially applied upgrade (new binary, old plugin) is a state unit tests do not model
domain: complicated
consumers:
  - "the cell-operation domain owner (target owner of upgrades; R8 release/pin migration): out-of-scope (this verb is an interim bridge on deskinstall; amendment 21 records the mapping)"
  - "tools/desk/cmd/cellctl (new upgrade verb): follow-up desk-containers/23 (this brief)"
  - "docs/cellctl.md: follow-up desk-containers/23 (this brief)"
  - "the console cockpit (an 'update available' affordance over `upgrade --plan`): out-of-scope (the console cockpit lives in a separate repository; follow-up PR there)"
files:
    - tools/desk/cmd/cellctl/upgrade.go
    - tools/desk/cmd/cellctl/upgrade_look.go
    - tools/desk/cmd/cellctl/upgrade_do.go
    - tools/desk/cmd/cellctl/upgrade_unix_test.go
    - tools/desk/cmd/cellctl/cobra.go
    - tools/desk/cmd/deskinstall/stage.go
    - tools/desk/cmd/deskinstall/pinned.go
    - tools/desk/cmd/upgrade-assay/main.go
    - scripts/upgrade.sh
    - spec/cell-op-v1.md
    - docs/cellctl.md
    - docs/adopting-assay-gitlab.md
    - plugins/assay/skills/upgrade-assay/SKILL.md
    - changelog/desk-containers-23-upgrade.md
checks:
  - id: "1"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradePlan' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: before the one question the command says from which version to which it goes and what changes in the tools, the repository, the plugin and the settings; without a yes nothing is changed and no request is opened
  - id: "2"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeShaMismatchStops' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: a fixture asset with a wrong sha256 stops before any binary is replaced and before any restart
  - id: "3"
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeVersionVerifyGatesRestart' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: when post-install `--version` reports the old tag, restart is never called
  - id: 3a
    class: host
    tags: [mutation, risk-bearing]
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeRefusesLiveSharedCells' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: with a second fixture cell holding a live desk lease, or running in tmux, `upgrade <cell>` refuses with the name of that cell and the command that stops it, and nothing is changed; a mutant that only warns fails
  - id: 3c
    class: host
    tags: [risk-bearing]
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeSharedCellCameUpAfterPlan' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: a cell with no live desks at the start that has one when the tools are to be exchanged makes the upgrade refuse before it exchanges them; after that cell is stopped, the same command goes on to the end
  - id: 3d
    class: host
    tags: [risk-bearing]
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeUnknownLivenessRefuses' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: another cell of which it cannot be told whether its desks run counts as running, and the upgrade refuses
  - id: 3f
    class: host
    tags: [mutation]
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradePinsFromFetchedRef' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: a pin file edited in the working tree, and a local `origin/main` moved to a commit with different pins, both leave the hashes used unchanged (they come from the ref fetched in this run); a mutant reading either fails
  - id: 3g
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradePluginPinnedOrRefused' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: the plugin is taken from the tag of the release that is installed; when Claude Code does not take it, no desk is started and the same command goes on from there
  - id: 3h
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeRestoreOnFailure' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: when the new tools do not say the new version, the previous ones are put back, the plugin stays as it was and no desk is started
  - id: "4"
    class: model
    tags: [flow, dereference]
    target: 'On a disposable house cell one release back, at a terminal: `cellctl upgrade`, one yes, the merge of the request that it opens, and the root password. Then `cellctl upgrade --back`'
    text: |-
      What to look at: how much the person has to type and click beside the merge, and whether each stop says plainly what to do. Pass: after the first command every desk tool reports the new version, all roles are up and `statusgen --lint` on main passes; after the second one the tools, the settings and main's files are those of before, and the roles are up with the old version. Record `cellctl version` before, between and after.
  - id: 3i
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeApplyRefusesOffTTY' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: '`upgrade` and `upgrade --back` with stdin or stdout not a TTY are refused `not-interactive`: nothing installed, no restart'
  - id: U1
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeInOneRun' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: 'one question, one request and one install, in this order: desks closed, merge, tools, plugin, desks up; on GitHub and on GitLab; typed again, there is nothing to do'
  - id: U2
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeGoesOn' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: broken off while it closes the desks, waits, places the tools, writes the settings or starts the desks, the same command goes on to the end with one request
  - id: U3
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeRequestClosed' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: while the request is open, and after it is closed without a merge, the old version is whole and its desks start again
  - id: U4
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeMainMovesWhileItWaits|TestUpgradeMergedBetweenTwoLooks' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: what others merge meanwhile is converted too, the branch of the request only moves forwards, and a merge that comes between two looks is seen
  - id: U5
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeBack' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: '`--back` returns tools, settings and main''s files to those of before, before the merge as after it, and before it closes no desk and waits for none; it closes only a request that this upgrade opened; where a later change stands in the way it names the file and the new version runs; a setting that somebody changed since stays and is named; the tools are not exchanged while another cell runs'
  - id: U6
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeSavesNoToken' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: what the upgrade keeps for the way back holds no credential, neither of a token file nor of a line of the cell's settings
  - id: U9
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeWhatRootStarts|TestUpgradeRootScript|TestUpgradeSudo' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: root starts the installed deskinstall, or the one in the signed archive that main pins, never a program from the user's cache; the password is asked for each time and counts for that step alone
  - id: U10
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeOnlyItsOwnRequest|TestUpgradeOpensReadyOnlyItsOwn' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: a request of a fork, one that goes elsewhere, and one with a commit that the upgrade did not push are not taken for its own, before the merge as after it; only the upgrade opens a request that is ready without a reviewer, and only from its own branch to main
  - id: U11
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeBringsTheJobFileUp|TestUpgradeSeesAnAccountWithTooFewRights|TestUpgradeLetsTheBoardRecordMerges|TestUpgradeNamesAnOldGitLab' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: on GitLab the request also changes what Assay wrote in the job file, keeps the project's own lines there and leaves a file alone where both changed the same line; an account of the issue or intake desk that may not open a merge request is named before the question, and so is the line of the roster that the job needs to record merges; the merge commit template that it also needs is named at the end, until it is set; a GitLab before 17.9 is named with the question and stops nothing. `--back` takes these changes out again, keeps what the project changed since, and names the lines where both changed the same one
  - id: U12
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeClearsADeskThatEnded|TestUpgradeNamesWhatItEnds|TestUpgradeEndsNoProgramThatLives|TestUpgradeWaitsForAProgramThatLives|TestUpgradeClosesTheDesksOfAK8sCell|TestK8sDeskFinishesBeforeItIsClosed|TestUpgradeWithoutGitHubAfterTheLook|TestUpgradeTakesNoSilenceForIdle|TestUpgradeWaitsWhile|TestUpgradeNamesTheProgramsInADesk|TestDownOnlyDesks|TestUpNamesAnUnfinishedUpgrade|TestUpgradeNamesTheWindowOfOldDesks|TestUpgradeNamesOnlyTheDesksAtWork|TestUpgradeSays' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: a desk whose window, program or terminal server is gone is named before the question and cleared after the yes, on the way back too, and also when it ends in the middle; a program that it left running is named with its pid before the question and ended only by that yes, one that shows up later is waited for and named with the command that ends it sooner, one that something else may use is never ended, and what cannot be told stops the upgrade before the question; the desks of a k8s cell finish their work and close before the tools change, with tmux, Herdr or Orca; a desk is not closed because its claims or programs cannot be read for a while, and the programs that keep one at work are named; in Herdr and Orca only the windows of the desks close; `cellctl up` names an upgrade that is unfinished, and so do the desks that it paused; no run ends with `cellctl up` where an old version would open the desks of a k8s cell a second time; a program that was killed is named as killed; when github.com stops answering in the middle, one sentence says so
  - id: U7
    class: host
    run: go -C tools/desk test ./cmd/deskinstall/ -run 'TestStage|TestPinnedUpgrade' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: a fetched release is checked by hash and signature again wherever its files are used, also files that were brought by hand; root keeps what it replaces and refuses a program that others can change; root reads the pins at the commit it was given by its hash, asks no origin, and goes through where the origin wants a login
  - id: U8
    class: host
    run: go -C statusgen test ./convert/ -run 'TestAnUpgradeInOneRequest' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: the pins and the conversion of the briefs may come in one request, however it is merged; every brief keeps its status
  - id: 5j
    class: host
    run: go -C tools/desk test ./cmd/cellctl/ -run 'TestUpgradeEmitsCellOpV1' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS'}
    text: '`upgrade --plan --json` output validates against `schemas/cell-op-v1.json` (planned) and stdout carries nothing else; this brief owns its verb''s adoption of the desk-containers/15 contract'
  - id: "5"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: 5a
    class: host
    run: statusgen --root . --consumers --brief desk-containers/23
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the `consumers:` routing holds against the branch diff
  - id: I1
    class: host
    tags: [flow, mutation]
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestUpgradeDeskInstances$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestUpgradeDeskInstances '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestUpgradeDeskInstances \('}
    text: 'Named test executes (zero matching tests is not a pass); a pause that somebody else set outlives the upgrade, and the tools are not exchanged while a desk that was told to close still works with them. Mutation: lift every pause or ignore the draining old binary makes the test fail.'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: a pause of somebody else stays, and no exchange beneath a desk that still works'
      - 'Mutation, not run by this command: lift every pause, or ignore the draining old binary; the test must fail'
  - id: F1
    class: model
    target: 'Does check I1 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check I1: Mutation: lift every pause or ignore the draining old binary makes the test fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
  - id: F2
    class: model
    target: 'Do checks 3a and 3f catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 3a: a mutant that only warns fails. Check 3f: a mutant reading either fails. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 23 — `cellctl upgrade <cell>`

> **Requested amendment — 25 October 2026:** the [desk-instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and the Task/Verify additions below amend this unfinished delivery. Earlier singleton/sequential source accounts remain history; unchanged acceptance and gates remain.


> **Amendment — 30 December 2026.** The driver found the upgrade of a cell far too complicated and decided: one simple command to type. The stored plan with its id and typed code, `--apply`, `--cells`, `--skip-plugin` and the bare form that changes nothing are gone. What protected stays: hash and signature before anything is replaced, the version check before a desk starts, the look at the other cells right before the exchange, a person at a terminal, and the old programs come back when something fails.

## Context
facts:
- **Interim bridge.** `upgrade` drives today's programs: `upgrade-assay` finds the release and writes the pins, `statusgen migrate` converts the briefs, `deskinstall` checks and places the tools, `drain`, `down` and `up` close and start the desks. It has no second way for any of these.
- **The person does four things**: type the command, say yes once, merge one request, give the root password. All else the program finds out or mends itself. What only the person can do is one list at the start, each point one plain sentence with the exact command or place.
- **Order**: look at everything; ask; let running work finish and close the desks; open the request and wait; only after the merge the tools, plugin and settings; start the desks. So the old version is whole until the merge.
- **One request** holds the pins and the conversion of the briefs. `statusgen/convert/landed_test.go` shows that the landing counts as the conversion however it is merged.
- **GitLab's job file** belongs to the project, and `statusgen init` never writes over it. The upgrade lets the installed release and the new one each write the file, and merges the difference into the project's with `git merge-file`. On a conflict the file stays, and the last lines on the screen say which lines it needs.
- **Rights** are looked at and never changed. The issue and intake desks open merge requests now, so their GitLab accounts have to be Developers.
- **What was merged** is recorded by GitLab's job for the board. It needs the account of the board in the roster, which the look asks for, and the description in the merge commit. That setting has to come after the new job file, so the last lines on the screen name it.
- **Pins come from the forge**, fetched in this run, never from a working tree or a local `origin/main`. Root reads them at the hash of the commit that this run fetched as the person, out of the checkout, and asks no origin itself. Where main already pins a newer release than the one installed, that is the target.
- **The new release does its own upgrade**: an older `cellctl` fetches and checks the release and hands over to the `cellctl` in it. `scripts/upgrade.sh` is the same for a machine that has no `cellctl upgrade` yet.
- **The plugin** comes from the marketplace at the release's tag. The digest in `paired-versions.yaml` that this brief planned is not built: the plugin manager of Claude Code installs from a git tag and offers no place to check a digest before.
- **Root** runs the installed `deskinstall`. Where that one does not know this mode yet, it runs the one of the release that main pins at that moment, out of a copy of the archive that nobody else can change. The release is unpacked and checked anew at each start and right before this step. The password counts for this step alone. The programs it replaces stay in `/opt/desk-tools/bin.before` for the way back, if only root could change them. A folder that others can change becomes `.old` and is not used again; the lines before the question say that this upgrade then has no way back.
- **The request** that the person is sent to is of the same project, goes to main and has the commit that was pushed as its head. This is looked at while it waits and after the merge; anything else ends the run with one sentence.
- **It opens ready to merge**, without the hold that waits for a reviewer: the person who typed the command looks at it and merges it, and its first lines say that no reviewer has seen it. The two guards on ready requests name that one function as an exception.
- **Settings**: the upgrade notes each line that it changes and the one that was there. `--back` takes back those lines where they are still as written, and names the others.
- **A desk that ended by itself** leaves a record that says it works. The upgrade finds these with the inventory of `up --plan`, and clears them with the code of `up --apply` after the one yes. A program that such a desk left running is named before the question, with its pid and since when it runs, and the yes ends it. One that shows up after the yes is waited for like running work, with one line that names it and the `kill` that ends it sooner. One that something else may use is never ended. The same holds for `--back`.
- **A desk at work** is waited for, however long. A look that cannot be read changes nothing about what the last one said. Only where the claims could never be read since the run began, a desk is closed after two minutes in which no program ran in it. The screen names the programs that keep a desk at work, with the `kill` that ends them: a helper may never end by itself.
- **Windows**: `down --only-desks` closes what `up` opened in Herdr or Orca, one by one, and leaves the person's own tabs and the one in which the command runs.
- **Other cells** share the tools. While one of them runs, or it cannot be told, the tools are not exchanged; the person stops it himself. They are those of all folders where the command looks for cells, and those that a running desk names as its own. It asks only cells of the person or of root, and in them nothing that others could have put there. The desks of another user, or those that neither a session, a held role nor such a name leads to, cannot be seen; the guide says so.
- Off a terminal, and for an agent, there is only `--plan`.

## Ground rules
- CLI built on the desktools-v2 Cobra/Viper foundation (desktools-v2 cli-contract.md §7): every new command, verb or launcher this brief adds uses that shared foundation (added 2026-10-18).
- NEVER git push / trigger workflows / tag releases. Stop at `implemented`.
- Never install an unpinned or unverified asset.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Desk-instance scope — 25 October 2026

Read the [instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) and refresh affected active claims/PRs before implementation. This is a source-pinned **adapt** handoff from public main `57196d5da`, not evidence of deployment. The Task and Verify additions below carry this owner's delta; unchanged obligations remain.

## Task
1. Implement `upgrade` and `upgrade --back` as above; register; docs; the line for older versions; changelog fragment.

- **Instance amendment:** Keep a pause that somebody set on purpose, and never exchange the tools under a desk that still works with them.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model. All four risk answers are no: installs are pinned and hash-verified, the previous release can be re-pinned and reinstalled, and no other cell's live desks are ever swapped under, as far as the machine shows them. The reviewer checks rows 2, 3, 3a, 3c, U5, U7, U9, U10, U11 and U12.
