---
brief: assay:assay:desk-tools:53
title: "Rename pr-review-desk to review-desk without breaking live windows or adopters"
why: "The review role is the only desk role still named after its mechanism. Renaming it to review-desk must not break live windows, held stop flags, claims, labels or adopter installs. So the old name stays an accepted alias forever, as with the two earlier role renames, and a lint stops new uses of it."
wave: 1
depends: []
unblocks: []
effort: L
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: "An adopter-facing public role and skill name changes. A held stop flag that a rename orphans fails silently, so a human must confirm the alias coverage, the label-value correction and the deferred container image name."
decision-trigger: start
decision-issue: 7779
ruling: "https://github.com/medici-finance/assay/issues/7779#issuecomment-7173216094"
design: DR-review-desk-rename
issues: []
schema: brief-v2
authored: 2026-10-18 by statusgen newbrief (driver-requested rename)
sources:
  - "docs/streams/desk-tools/README.md"
  - "tools/desk/internal/deskkit/loopnames.go (canonicalLoopNames rename precedent)"
  - "docs/streams/harness-portability/brief-02-drift-debt-authority-flip.md and brief-06-codex-packaging.md (batch-fanout to worker-desk rename precedent)"
  - freshness-checked 2026-10-18 @ 6dfb616ef (origin/main)
exec-tier: strong
exec-tier-why: "The change crosses about 45 Go source files, two binaries' on-disk state, three spec closed sets, a skill bundle and its mirrors. If any reader misses the alias, a stop flag, claim or inbox silently stops matching, and that failure shows up as a quiet pass, not an error."
domain: complicated
outcome: none
version: 2
id: 9a74aa56-1059-4e4e-bd53-d59b62b0f0f9
consumers:
  - "tools/desk/internal/deskkit/loopnames.go: fixed-here (this brief: review-desk canonical, pr-review-desk retired alias)"
  - "tools/desk/internal/deskkit/roletoken.go: fixed-here (this brief: TokenRoleForLoop folds the alias class)"
  - "tools/desk/internal/deskkit/addressto.go: fixed-here (this brief: reader-side to: fold)"
  - "tools/desk/internal/deskkit/width.go: fixed-here (this brief)"
  - "tools/desk/internal/deskkit/reviewdeskrename_test.go: fixed-here (planned test contract)"
  - "tools/desk/cmd/issueboard/board.go: fixed-here (this brief: --to inbox fold)"
  - "tools/desk/cmd/fanoutloop/adapter.go: fixed-here (this brief)"
  - "tools/desk/cmd/cellctl/cell.go: fixed-here (this brief: knownRoles + argument normalizer)"
  - "tools/desk/cmd/cellctl/policy.go: fixed-here (this brief)"
  - "tools/desk/cmd/cellctl/up.go: fixed-here (this brief)"
  - "tools/desk/cmd/cellctl/desk.go: fixed-here (this brief: old worktree, model pin and session reuse)"
  - "tools/desk/cmd/cellctl/testdata/cli-nonhelp-golden.json: fixed-here (this brief)"
  - "tools/cellctl/testdata/cellctl-shell-oracle.sh: fixed-here (this brief: bash oracle parity)"
  - "tools/cellctl/tests/review-desk-alias.test.sh: fixed-here (planned oracle test contract)"
  - "tools/desk/cmd/commsloop/roleprofile.go: fixed-here (this brief)"
  - "tools/desk/internal/comms/laneacl.go: fixed-here (this brief: lane ACL folds the alias)"
  - "tools/desk/internal/comms/laneacl.yaml: fixed-here (this brief)"
  - "tools/desk/cmd/deskautolane/lane.go: fixed-here (this brief)"
  - "tools/desk/cmd/deskflip/flip.go: fixed-here (this brief)"
  - "tools/desk/cmd/deskwt/roleinit.go: fixed-here (this brief: old-prefix worktree/branch recognition)"
  - "tools/desk/cmd/deskclaim-ref/claim.go: fixed-here (this brief: renamed-session holder equivalence)"
  - "tools/desk/cmd/reviewloop/main.go: fixed-here (this brief)"
  - "tools/desk/cmd/scanloop/exitrecord.go: fixed-here (this brief)"
  - "statusgen/intakeexits.go: fixed-here (this brief)"
  - "tools/desk/internal/cellcontainer/config.go: fixed-here (this brief)"
  - "tools/desk/internal/tick/grammar.go: fixed-here (this brief)"
  - "tools/desk/internal/weight/weight.go: fixed-here (this brief: skill path)"
  - "tools/desk/cmd/deskboard/throughput.go: fixed-here (this brief)"
  - "tools/desk/README.md: fixed-here (this brief: loop-name registry bullet)"
  - "plugins/assay/skills/review-desk/SKILL.md: fixed-here (this brief: renamed skill home)"
  - "plugins/assay/skills/review-desk/component.yaml: fixed-here (this brief)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: fixed-here (this brief: deprecated redirect stub)"
  - "components/KEYS.md: fixed-here (this brief)"
  - "plugins/assay/.claude-plugin/plugin.json: fixed-here (this brief)"
  - "plugins/assay/.codex-plugin/plugin.json: fixed-here (this brief)"
  - ".cursor/assay-managed.json: fixed-here (this brief: regenerated mirror hashes)"
  - "spec/intake-exit-v1.md: fixed-here (this brief)"
  - "spec/registers-v1.md: fixed-here (this brief)"
  - "spec/workflow-patterns/implementation-v1.yaml: out-of-scope (amended at delivery: a versioned pattern whose digest its instances pin, so even its prose comment cannot change without breaking them; its structured field is the unchanged role reviewer)"
  - "plugins/assay/scripts/inbound-monitor.sh: fixed-here (this brief: loop-to-role case table keeps both spellings)"
  - "plugins/assay/scripts/pr-monitor.sh: fixed-here (this brief: loop-to-role case table keeps both spellings)"
  - "plugins/assay/scripts/tick-summary.sh: fixed-here (this brief: tick role set and grammar accept both spellings)"
  - "plugins/assay/scripts/inbound-monitor.test.sh: fixed-here (this brief: both spellings map to reviewer)"
  - "plugins/assay/scripts/pr-monitor.test.sh: fixed-here (this brief: both spellings map to reviewer)"
  - "plugins/assay/scripts/tick-summary.test.sh: fixed-here (this brief: both spellings accepted)"
  - "plugins/assay/scripts/assay-inbox.test.sh: fixed-here (this brief: throughput fixture loop name)"
  - "containers/pr-review-desk/Dockerfile: fixed-here (this brief: comments only; ASSAY_DESK, the default command, the path and the image name are unchanged, because containers/k8s/check.py requires ASSAY_DESK to equal the directory name, which stays with the image decision)"
  - "docs/skill-naming.md: fixed-here (this brief)"
  - "tools/skillslint/retiredname.go: fixed-here (planned retired-name gate)"
  - "tools/skillslint/retiredname_test.go: fixed-here (planned test contract)"
  - "changelog/review-desk-rename.md: fixed-here (this brief)"
  - "tools/release/images_contract.py: out-of-scope (the published image name is part of the release-images-v1 nine-image contract; renaming it is the deferred decision in Human decision)"
  - "tools/release/images.py: out-of-scope (carries the published image name; same release-images-v1 contract deferral as images_contract.py)"
  - "CHANGELOG.md: out-of-scope (historical release record; never rewritten)"
  - "docs/quality/QUALITY.md: out-of-scope (generated from historical metrics; regenerated, never hand-edited)"
files:
    - tools/desk/internal/deskkit/loopnames.go
    - tools/desk/internal/deskkit/roletoken.go
    - tools/desk/internal/deskkit/addressto.go
    - tools/desk/cmd/issueboard/board.go
    - tools/desk/cmd/cellctl/cell.go
    - tools/desk/cmd/cellctl/desk.go
    - tools/desk/cmd/deskwt/roleinit.go
    - tools/desk/cmd/deskclaim-ref/claim.go
    - tools/desk/internal/comms/laneacl.go
    - statusgen/intakeexits.go
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - tools/skillslint/
checks:
  - id: "1"
    class: ci
    tags: [flow, dereference]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run "^TestReviewDeskRenameAliasHolds$" -count=1 -v > "${TMPDIR:-/tmp}/b53-alias.log" 2>&1 && grep -F -e "--- PASS: TestReviewDeskRenameAliasHolds " "${TMPDIR:-/tmp}/b53-alias.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. Cases: with a temp HOME holding only `STOP.pr-review-desk`, and separately holding only the cell-scoped `STOP.cell.<cell>.pr-review-desk` under `ASSAY_CELL=<cell>`, the kill-switch guard for `DESK_LOOP=review-desk` reports halted each time, and the reverse (`STOP.review-desk` against `DESK_LOOP=pr-review-desk`) also halts. Both spellings canonicalize to `review-desk` and resolve token role `reviewer`. With no flag, it is not halted. An unknown name stays exit 6'
  - id: "2"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run "^TestReviewDeskAliasRemovedTurnsRed$" -count=1 -v > "${TMPDIR:-/tmp}/b53-alias-neg.log" 2>&1 && grep -F -e "--- PASS: TestReviewDeskAliasRemovedTurnsRed " "${TMPDIR:-/tmp}/b53-alias-neg.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS. Negative control: the row-1 assertions are run against a registry copy with the `pr-review-desk` alias deleted, and the held `STOP.pr-review-desk` and `STOP.cell.<cell>.pr-review-desk` must then each fail to halt `DESK_LOOP=review-desk`. That proves row 1 depends on the alias, not on a coincidence'
  - id: "3"
    class: ci
    tags: [flow, dereference]
    run: 'cd tools/skillslint && go test . -run "^TestReviewDeskSkillStopCheckHonoursRetiredName$" -count=1 -v > "${TMPDIR:-/tmp}/b53-shellstop.log" 2>&1 && grep -F -e "--- PASS: TestReviewDeskSkillStopCheckHonoursRetiredName " "${TMPDIR:-/tmp}/b53-shellstop.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. The test extracts both per-loop stop-check lines (loop-wide and cell-scoped) from BOTH `plugins/assay/skills/review-desk/SKILL.md` (planned) and the stub, and runs them under `sh` with a temp HOME, `ASSAY_CELL=<cell>` and `DESK_LOOP=review-desk`. With `STOP.pr-review-desk` present, and separately with `STOP.cell.<cell>.pr-review-desk` present, it exits 0 and prints the active-stop line. With no flag it falls through. This is the independent layer that does not use deskkit
  - id: "4"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/cellctl/ -run "^TestDeskRoleAliasResolvesToReviewDesk$" -count=1 -v > "${TMPDIR:-/tmp}/b53-cellctl.log" 2>&1 && grep -F -e "--- PASS: TestDeskRoleAliasResolvesToReviewDesk " "${TMPDIR:-/tmp}/b53-cellctl.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. Against a fixture cell, `DRY_RUN=1 cellctl desk <cell> pr-review-desk` exits 0 and prints role `review-desk`, `/assay:review-desk` and `DESK_LOOP=review-desk`, reusing the existing `worktrees/pr-review-desk` and `DESK_MODEL_pr_review_desk` pin. `CELL_ROLES` holding both spellings plans ONE review window. An unknown role is still refused
  - id: "5"
    class: ci
    tags: [neighbour, flow]
    run: grep -q -F -e 'pr-review-desk) echo review-desk' tools/cellctl/testdata/cellctl-shell-oracle.sh && bash tools/cellctl/tests/review-desk-alias.test.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'The bash oracle, run against a fixture cell with stubbed `claude` and `deskwt` (the `house-cell.test.sh` pattern), treats `cellctl desk <cell> pr-review-desk` exactly like the Go port: one `review-desk` window, `DESK_LOOP=review-desk`, old worktree reused. An unknown role is still refused'
  - id: "6"
    class: ci
    tags: [flow, dereference]
    run: 'cd tools/desk && go test ./cmd/issueboard/ -run "^TestToReviewerReachesReviewDeskSweep$" -count=1 -v > "${TMPDIR:-/tmp}/b53-inbox.log" 2>&1 && grep -F -e "--- PASS: TestToReviewerReachesReviewDeskSweep " "${TMPDIR:-/tmp}/b53-inbox.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. Fixture issues labelled `to:reviewer`, `to:pr-review-desk`, `to:review-desk`, and `to:reviewer` + `to:pr-review-desk` all appear in the reviewer inbox swept by a `DESK_LOOP=review-desk` session and by a `DESK_LOOP=pr-review-desk` session. `to:worker` is absent. `to:reviewer` + `to:worker` stays indeterminate. `AddressedToLabel("pr-review-desk")` is still refused
  - id: "7"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/deskwt/ -run "^TestRoleInitReusesRetiredReviewWorktree$" -count=1 -v > "${TMPDIR:-/tmp}/b53-wt.log" 2>&1 && grep -F -e "--- PASS: TestRoleInitReusesRetiredReviewWorktree " "${TMPDIR:-/tmp}/b53-wt.log" && go test ./cmd/deskclaim-ref/ -run "^TestClaimHeldByRetiredReviewSessionAdvances$" -count=1 -v > "${TMPDIR:-/tmp}/b53-claim.log" 2>&1 && grep -F -e "--- PASS: TestClaimHeldByRetiredReviewSessionAdvances " "${TMPDIR:-/tmp}/b53-claim.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and both PASS lines. `role-init review-desk` reuses an existing role worktree whose directory and branch use the old `pr-review-desk` prefix, and prune attributes it to the review role. An old-prefix review worktree with unmerged work is KEPT by prune. With `ASSAY_CELL=acme`, a claim held by `acme-pr-review` is advanced by `acme-review`. These are still refused (exit 5): a claim held by `acme-worker`; a claim held by another cell''s review session; and the collision case, where a session of a cell named `acme-pr` (`ASSAY_CELL=acme-pr`, owner `acme-pr-review`) tries to advance a claim that cell `acme` recorded with its cell marker, even though the owner strings match exactly'
  - id: 7b
    class: ci
    tags: [flow, neighbour, dereference]
    run: p=; if [ "$(id -u)" = 0 ]; then p='setpriv --inh-caps=-all --bounding-set=-all'; fi; $p bash plugins/assay/scripts/inbound-monitor.test.sh && $p bash plugins/assay/scripts/pr-monitor.test.sh && $p bash plugins/assay/scripts/tick-summary.test.sh && grep -q -F -e " review-desk:reviewer" plugins/assay/scripts/inbound-monitor.test.sh && grep -q -F -e "pr-review-desk:reviewer" plugins/assay/scripts/inbound-monitor.test.sh && grep -q -F -e " review-desk:reviewer" plugins/assay/scripts/pr-monitor.test.sh && grep -q -F -e "pr-review-desk:reviewer" plugins/assay/scripts/pr-monitor.test.sh && grep -q -F -e "tick role=review-desk " plugins/assay/scripts/tick-summary.test.sh && grep -q -F -e "tick role=pr-review-desk " plugins/assay/scripts/tick-summary.test.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: All three shell suites pass, and each carries cases for BOTH spellings (the leading space keeps the new-name grep from matching inside the old name). The monitors map `DESK_LOOP=review-desk` and `DESK_LOOP=pr-review-desk` to `ROLE=reviewer`, so neither falls into the `*)` arm. `tick-summary.sh validate` accepts a well-formed tick line under either role name and still rejects malformed ones
  - id: "8"
    class: ci
    run: 'cd tools/skillslint && go run . --root ../.. > "${TMPDIR:-/tmp}/b53-skillslint.log" 2>&1 && grep -e ''^RETIRED-NAME: PASS'' "${TMPDIR:-/tmp}/b53-skillslint.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: on the delivered tree. The retired-name gate runs (its summary line is present in the log) and reports zero bare `pr-review-desk` / `pr_review_desk` outside the allowlist
  - id: "9"
    class: ci
    tags: [mutation, dereference]
    run: 'cd tools/skillslint && go test . -run "^TestRetiredReviewNameGate$" -count=1 -v > "${TMPDIR:-/tmp}/b53-gate.log" 2>&1 && grep -F -e "--- PASS: TestRetiredReviewNameGate " "${TMPDIR:-/tmp}/b53-gate.log" && ! grep -F -e "--- SKIP" "${TMPDIR:-/tmp}/b53-gate.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS, no SKIP. Positive control: in a temp tree, a planted bare `pr-review-desk` in a non-allowlisted doc makes the gate exit 1 and name that `file:line`. The same token in the stub, an allowlisted registry file or a historical-record path passes. A stale allowlist entry exits 1. A missing root exits 2'
  - id: "10"
    class: ci
    tags: [neighbour, flow]
    run: (cd tools/desk && GOWORK=off go test ./internal/comms ./cmd/scanloop -run '^(TestLaneACLFoldsRetiredReviewName|TestACLCompiledMatchesSourceDiff|TestIntakeExitAcceptsBothReviewNames)$' -count=1 -v) && cd statusgen && GOWORK=off go test ./cli -run '^(TestLintNamesAWrongTriager)$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLaneACLFoldsRetiredReviewName \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestACLCompiledMatchesSourceDiff \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestIntakeExitAcceptsBothReviewNames \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLintNamesAWrongTriager \('}
    text: 'Lane: `pr-review-desk` to `worker-desk` is allowed, and `review-desk` to `pr-review-desk` is a refused self-message. The compiled ACL still matches `laneacl.yaml`. Intake entries whose triager is `pr-review-desk` (already written) and `review-desk` (new) both pass in scanloop and in `statusgen --lint`, and an unlisted name such as `reviewer-desk` is refused in both'
  - id: "11"
    class: host
    tags: [dereference]
    run: 'test -f plugins/assay/skills/review-desk/SKILL.md && grep -q -x -e "name: review-desk" plugins/assay/skills/review-desk/SKILL.md && grep -q -x -e "name: pr-review-desk" plugins/assay/skills/pr-review-desk/SKILL.md && grep -q -F -e "/assay:review-desk" plugins/assay/skills/pr-review-desk/SKILL.md && test "$(wc -l < plugins/assay/skills/pr-review-desk/SKILL.md)" -lt 60'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'The canonical skill home exists under the new name, and the stub exists under the old name, redirects to `/assay:review-desk` and stays thin. Presence only: the review gate judges the stub''s wording and routing narrowness'
  - id: "12"
    class: ci
    tags: [neighbour]
    run: cd tools/desk && go test ./internal/deskkit/ ./internal/comms/ ./internal/cellcontainer/ ./internal/tick/ ./internal/weight/ ./cmd/cellctl/ ./cmd/deskwt/ ./cmd/deskclaim-ref/ ./cmd/issueboard/ ./cmd/fanoutloop/ ./cmd/deskflip/ ./cmd/deskautolane/ ./cmd/scanloop/ ./cmd/commsloop/ ./cmd/reviewloop/ ./cmd/deskboard/ -count=1 -timeout 900s && cd ../../statusgen && go test ./... -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: Neighbour suites stay green, including the existing `TestIssueLoopRenameAliasHolds` and `TestHeldFlagSurvivesTheBatchFanoutRename`
  - id: "13"
    class: host
    tags: [flow, dereference, risk-bearing]
    run: git merge-base --is-ancestor d99aaaf5cb10c39a265016483be3957796e3fbaa HEAD && test -f tools/desk/internal/deskkit/reviewdeskrename_test.go && test -f tools/cellctl/tests/review-desk-alias.test.sh && git cat-file -e "d99aaaf5cb10c39a265016483be3957796e3fbaa:docs/streams/desk-tools/brief-53-rename-pr-review-desk-to-review-desk.md" && echo "follow-ups=$(git show "d99aaaf5cb10c39a265016483be3957796e3fbaa:docs/streams/desk-tools/brief-53-rename-pr-review-desk-to-review-desk.md" | grep -c -e '[:] follow-up ')" && statusgen --root . --consumers --brief desk-tools/53 --delivery "d99aaaf5cb10c39a265016483be3957796e3fbaa" --base "4cb868b12420cb6d18dee2db664968848cb15439"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: follow-ups=0}
      - {kind: stdout, op: regex, value: '(?m)^summary: 50 corroborated, 0 disproved, 5 unchecked\b'}
      - {kind: exit, op: unknown, value: "2"}
    text: Exact delivering head/base, no deferred route left, and all 50 owed sites corroborated by the implementation diff. The 5 unchecked entries are the out-of-scope judgements (the two image-contract files, CHANGELOG, generated quality file, and the digest-pinned implementation-v1 pattern; amended at delivery). The reviewer confirms that none of them has a live reader the rename breaks
  - id: 13b
    class: model
    target: Are the 5 unchecked entries that check 13 counts exactly the two image-contract files, CHANGELOG, the generated quality file and the digest-pinned implementation-v1 pattern, and has none of them a live reader that the rename breaks? A good answer names each entry, and the place where it is read or the search that found no reader.
---

# Brief 53 — Rename pr-review-desk to review-desk without breaking live windows or adopters

## Context

files: tools/desk/internal/deskkit/loopnames.go, tools/desk/internal/deskkit/roletoken.go, tools/desk/internal/deskkit/addressto.go, tools/desk/cmd/issueboard/board.go, tools/desk/cmd/cellctl/cell.go, tools/desk/cmd/cellctl/desk.go, tools/desk/cmd/deskwt/roleinit.go, tools/desk/cmd/deskclaim-ref/claim.go, tools/desk/internal/comms/laneacl.go, statusgen/intakeexits.go, plugins/assay/skills/pr-review-desk/SKILL.md, tools/skillslint/
facts:
- Driver request (2026-10-18): rename the desk role `pr-review-desk` to `review-desk` everywhere. The other phase roles are `worker-desk`, `verify-desk` and `intake-desk`. `pr-review-desk` is the one left that names a mechanism (pull requests) instead of the phase it owns.
- Measured at 6dfb616ef: `git grep -n pr-review-desk` gives 4507 lines in 340 files. 409 lines in 113 files are Go, and 60 lines in 45 files are non-test Go. 3265 lines are in two generated quality files (`docs/quality/`). Historical records (stream briefs, findings, verify-outcomes, `CHANGELOG.md`) hold about 490 more. The surface this brief actually edits is about 1240 lines.
- Precedent to follow exactly: `tools/desk/internal/deskkit/loopnames.go:77` `canonicalLoopNames` already carries `"worker-desk": {"batch-fanout"}` and `"intake-desk": {"issue-loop"}`. Retired names are kept as aliases forever, and the successor is registered BEFORE anything emits it. `LoopFlagNames` returns the whole equivalence class, so a `STOP.<retired>` flag still halts the renamed loop, and an unknown `DESK_LOOP` is exit 6, never "no stop held". Today `pr-review-desk` is canonical with no aliases (`tools/desk/internal/deskkit/loopnames.go:81`).
- Non-test Go sites that hard-code the name: `tools/desk/cmd/cellctl/cell.go:31` (`knownRoles`), `tools/desk/cmd/cellctl/policy.go:35`, `tools/desk/cmd/cellctl/up.go:529` (tmux window name), `tools/desk/cmd/commsloop/roleprofile.go:41,64,88`, `tools/desk/cmd/deskautolane/lane.go:28`, `tools/desk/cmd/deskflip/flip.go:102`, `tools/desk/cmd/deskwt/roleinit.go:93`, `tools/desk/cmd/reviewloop/main.go:43`, `tools/desk/cmd/scanloop/exitrecord.go:72` (+`:198`, `tools/desk/cmd/scanloop/landverb.go:33` clip widths), `statusgen/intakeexits.go:61` (+`:91`), `tools/desk/internal/cellcontainer/config.go:44`, `tools/desk/internal/comms/laneacl.go:55`, `tools/desk/internal/deskkit/roletoken.go:44`, `tools/desk/internal/deskkit/width.go:226`, `tools/desk/internal/tick/grammar.go:38`, `tools/desk/internal/weight/weight.go` (skill path), `tools/desk/cmd/deskboard/throughput.go:158`. All other non-test Go hits are help text and comments.
- `deskkit.TokenRoleForLoop` (`tools/desk/internal/deskkit/roletoken.go:61`) is an exact map lookup with NO alias fold. `SessionTokenRole` folds through `LoopFlagNames` first, but direct callers do not (`tools/desk/cmd/deskautolane/forge.go`, `tools/desk/cmd/deskflip/flip.go`, `tools/desk/cmd/fanoutloop/adapter.go`, `tools/desk/internal/commsqueue/quarantine.go`). Renaming the map key without a fold would strand any window still exporting the old name.
- Labels: `to:` and `raised-by:` carry roster ROLE names (`reviewer`), never skill or loop names. `deskkit.boundRole` (`tools/desk/internal/deskkit/raisedby.go:152`) is shared by both writers, and `tools/desk/internal/deskkit/addressto_test.go:29` pins that `AddressedToLabel("pr-review-desk")` is REFUSED. The forge's measured label set (2026-10-18) has `to:reviewer` and no `to:pr-review-desk`. The reader `tools/desk/cmd/issueboard/board.go:764` compares `AddressedToOf` against `--to` with `EqualFold`, so a hand-applied `to:pr-review-desk` or `to:review-desk` label currently reaches no inbox. This brief corrects the request's premise: the label VALUES do not change. The alias is added on the reader side, which also closes that gap.
- The plugin shell scripts keep their own loop-to-role and tick-role tables and do not call deskkit. `plugins/assay/scripts/inbound-monitor.sh:386` and `plugins/assay/scripts/pr-monitor.sh:262` each have a `pr-review-desk) ROLE="reviewer" ;;` arm beside the existing `worker-desk|batch-fanout` alias arm. `plugins/assay/scripts/tick-summary.sh:56` holds the closed tick-role set and `:68` the published tick grammar. Renaming these as plain docs would drop the alias, and leaving them alone would reject the new name.
- The skill's own shell stop check bypasses the alias class: `plugins/assay/skills/pr-review-desk/SKILL.md:189` tests only `STOP.$DESK_LOOP`, and `:190` tests only the cell-scoped `STOP.cell.$ASSAY_CELL.$DESK_LOOP`. After the rename, a human holding `STOP.pr-review-desk` against a window that exports `DESK_LOOP=review-desk` would be ignored by that layer. The compiled `deskkit` guard would still catch it, but only at the next outward verb.
- cellctl launches `/assay:<role>` and exports `DESK_LOOP=<role>`. Role-keyed on-disk cell state must stay readable: `worktrees/<role>`, `memory/<role>/MEMORY.md`, `DESK_MODEL_<role_underscored>` in `cell.env`, role-context keys, `CELL_ROLES`, and session names (`<cell>-pr-review`, or `<cell>-pr-review-desk-<stamp>` on house or scrubbed kinds, `tools/desk/cmd/cellctl/desk.go:158`). `knownRoles` is ITERATED by cadence, comms init and model reset, so adding the alias to that list would launch the role twice. The alias belongs in an argument normalizer instead.
- Claims: `deskclaim-ref` stamps the owner from the self-asserted `DESK_SESSION` (`tools/desk/cmd/deskclaim-ref/args.go:124`) and refuses `progress` from any other owner (`tools/desk/cmd/deskclaim-ref/claim.go:248`). On a stable-named cell, a relaunched review window presents `<cell>-review` and would be refused on its own in-flight `<cell>-pr-review` claims until TTL. House and scrubbed kinds stamp the launch time into the session name, so a relaunch there is already a new owner today, and no same-stamp pair across the rename can occur. Cell names may contain `-`, so after the rename the review session of a cell named `acme-pr` (`acme-pr-review`) spells the same string as the pre-rename review session of a cell named `acme`. String shape alone cannot tell the two apart.
- The existing retired-name lint `tools/desk/internal/deskkit/retiredskillnames_test.go` (`TestSkillBodiesCarryNoRetiredDeskName`) reads `.claude/skills`, which is absent in this tree, so it SKIPs (verified by `go test`, `--- SKIP`). The new gate must live where it runs and fails. `tools/skillslint` is a gating CI job (`.github/workflows/ci.yml:179`, exit 0/1/2).
- Closed role sets in published specs: `spec/intake-exit-v1.md:97` and `spec/registers-v1.md:271` (`triaged-by`). Records already written with `pr-review-desk` must keep validating. `spec/workflow-patterns/implementation-v1.yaml:5` is not a closed set. It is only a prose comment, and its structured field is `role: reviewer`, the token role, which does not change.
- Container: `containers/pr-review-desk/Dockerfile` sets `ASSAY_DESK=pr-review-desk`. Its published image name belongs to the release-images-v1 nine-image contract (`tools/release/images_contract.py:5`, `docs/release-images.md:59`).
- Maintainers' house layer: the house's roster, its cellctl house cell, its project instructions and its labels on the house tracker are a SEPARATE brief on the maintainers' house repository. They are not part of this PR. The alias in this brief is what keeps the house working until that follow-up lands.

layering: Extend the existing alias owner (`deskkit` loop-name registry) and route every reader through it. Do not add a second alias table. The only literal spellings of the retired name in source are the registry entry, closed-set value lists that must accept old records, the stub skill, and normalizers that read old on-disk state.

design-fit:
  owner: "tools/desk/internal/deskkit loop-name registry (canonicalLoopNames)"
  contract: none. This adds one equivalence class to the existing registry contract and does not create a new semantic owner.
  retires: ["pr-review-desk as a canonical emitted name (kept forever as an accepted alias)", "the skipped .claude/skills retired-name check as the only guard against regressions"]
  weight: "No new binary or flag. Adds one registry alias, one reader-side label fold, one session-holder equivalence, one skillslint check with an allowlist, and one stub skill. CLI help, refusal text and golden output change wording only. The implementer records exact deltas."
  why-add: "A rename that orphans a held stop flag, an in-flight claim or an inbox fails silently. Registering the alias first and routing readers through the single registry is the same move that made both earlier role renames non-breaking."

single-point-of-failure: The compiled deskkit alias class (a held STOP.pr-review-desk halts a DESK_LOOP=review-desk window). Behind it, two independent layers: the review-desk skill's own shell stop check tests both spellings at every iteration boundary without calling deskkit, and the DISABLED/global stop flags halt every loop whatever its name.

## Human decision

The review role is being renamed from "pr-review-desk" to "review-desk". The old name will be accepted forever as an alias: in stop flags, the loop variable, cell launcher arguments, the comms lane list, closed role sets in specs, claims and worktrees. For at least one release, a short deprecated skill under the old name will redirect to the new one. Decide three points.

First, the canonical rename itself, with the permanent alias.

Second, a correction to the request. Issue labels never carried the skill name. The inbox label for this role is "to:reviewer", and "raised-by:reviewer" is the provenance stamp. Those values stay. Readers will also treat "to:review-desk" and "to:pr-review-desk" as addressed to the reviewer, which fixes the current state where such a label reaches no inbox. Writers still refuse to emit loop names as labels.

Third, deferring the published container image name. The image keeps its current registry name in this change, because that name belongs to a fixed nine-image release contract. Only the role it starts changes. Renaming the image is a separate release decision.

Options:
1. Approve all three as described.
2. Approve the rename and alias, but require the container image to be renamed in this same change, adding a tenth image as the new name and keeping the old one as an alias for at least one release.
3. Hold. Keep "pr-review-desk" as the canonical name.

Recommendation: option 1. It changes nothing that live windows or adopters depend on, and it leaves the image decision to whoever owns the release contract.

Default if no answer: none — blocks until answered.

Hold the change.

## Task

1. **Register before rename (deskkit).** In `canonicalLoopNames`, make `review-desk` canonical with `{"pr-review-desk"}` as its retired alias, and remove the `pr-review-desk` canonical key, following the `worker-desk` / `intake-desk` comment pattern. Re-key `loopTokenRoles` and `tools/desk/internal/deskkit/width.go` to `review-desk`, and make `TokenRoleForLoop` resolve through `CanonicalLoopName` first, so both spellings return `reviewer` and an unknown name stays `ok=false`. Update the `tools/desk/README.md` "Loop-name registry" bullet that `tools/desk/internal/deskkit/loopnames_test.go` diffs against.
2. **Every hard-coded site (Go).** Move each non-test site in Context to `review-desk`. Readers that compare a presented name (`deskflip`, `deskautolane`, `reviewloop`, `commsloop`, `tick`, `deskboard`) compare canonical forms, so the old spelling still matches. `tools/desk/cmd/cellctl/up.go`'s special case goes away, because `TrimSuffix("-desk")` already yields `review`. Clip widths that use `len("pr-review-desk")` keep measuring the longest accepted member, which is still the retired name.
3. **Closed role sets accept both names.** `statusgen/intakeexits.go`, `tools/desk/cmd/scanloop/exitrecord.go`, `spec/intake-exit-v1.md` and `spec/registers-v1.md` (`triaged-by`) list `review-desk`, plus `pr-review-desk` marked as a retired alias that stays valid for records already written. New records emit `review-desk`.
4. **Labels.** Writers do not change: `to:reviewer` and `raised-by:reviewer`, and `AddressedToLabel("pr-review-desk")` stays refused. Add a reader-side fold. `AddressedToOf`/`stampOf` (or a wrapper used by `issueboard --to` and `fanoutloop`) maps a `to:` value that names a loop through `CanonicalLoopName` and then `TokenRoleForLoop`. So `to:review-desk` and `to:pr-review-desk` mean `reviewer`, and `to:reviewer` plus `to:pr-review-desk` on one issue is ONE addressee, not indeterminate. Two genuinely different roles stay indeterminate.
5. **Comms lane ACL.** `laneacl.yaml` and its compiled mirror list `review-desk`. `Allows` canonicalizes `fromRole`/`toRole` through the registry before membership and self-message checks. So `pr-review-desk` to `worker-desk` is allowed, and `review-desk` to `pr-review-desk` is a self-message and refused. Do NOT list both spellings, because that would let a role message itself.
6. **cellctl (Go canonical, bash oracle in parity).** `knownRoles`/`policyKnownRoles` list `review-desk` only. Add one argument normalizer, applied where a role argument or `CELL_ROLES` entry is parsed (`desk`, the cobra role args, `comms`, `cursor`). It maps the alias to `review-desk` and de-duplicates, so `cellctl desk <cell> pr-review-desk` launches exactly one `review-desk` window. That window gets `/assay:review-desk` and `DESK_LOOP=review-desk`, and it reuses the existing `worktrees/pr-review-desk`, `memory/pr-review-desk/` and `DESK_MODEL_pr_review_desk` pin when no new-name state exists. New-name state wins when both exist. Mirror the normalizer in `tools/cellctl` and its shell oracle, and update `cli-nonhelp-golden.json`, providers and example JSON.
7. **Worktrees, sessions, claims.** `deskwt role-init` for `review-desk` reuses an existing role worktree whose directory and branch (`pr-review-desk/<session>`) use the old `pr-review-desk` prefix, and `prune`/reap recognizes both prefixes as the review role. New ones use the `review-desk` prefix. Recognizing the old prefix changes only which role a worktree is ATTRIBUTED to, never whether it may be removed. Every existing prune gate (merge gate, dirty state, holder liveness) applies unchanged to old-prefix worktrees. In `deskclaim-ref`, the renamed-session equivalence is bound to the advancing session's own cell marker (`ASSAY_CELL`), never to string shape. With `ASSAY_CELL=C`, holder `C-pr-review` and owner `C-review` count as the same session, and nothing else folds. No stamped form is folded, because house and scrubbed relaunches already get a new stamp, and so a new owner, exactly as today. New claims also record the cell marker, and `progress` refuses a claim whose recorded marker differs from the advancing session's, even when the owner strings match exactly. That closes the `acme` / `acme-pr` collision for every claim written after delivery. Any other mismatch, including another cell or another role, is still refused. Roster beacons and width pools already canonicalize (`tools/desk/cmd/deskroster/width.go`).
8. **Skill rename plus stub.** `git mv plugins/assay/skills/pr-review-desk plugins/assay/skills/review-desk`, and set `name: review-desk` and component `assay/review-desk` providing `assay.desk.role.review-desk`. Both per-loop lines of the iteration-boundary shell stop check, the loop-wide `STOP.$DESK_LOOP` line and the cell-scoped `STOP.cell.$ASSAY_CELL.$DESK_LOOP` line, must test `$DESK_LOOP`, `review-desk` and `pr-review-desk`, without deskkit. The plugin shell role tables get the same treatment. The `inbound-monitor.sh` and `pr-monitor.sh` case arms become `review-desk|pr-review-desk) ROLE="reviewer" ;;`, following the existing `worker-desk|batch-fanout` arm. The `tick-summary.sh` `ROLES` set and `GRAMMAR` regex accept both `review-desk` and `pr-review-desk`, matching the Go tick reader. Their `*.test.sh` suites, and the `assay-inbox.test.sh` throughput fixture, gain cases for both spellings. Add a thin `plugins/assay/skills/pr-review-desk/` stub. Its `name: pr-review-desk` and its description start "Deprecated alias of review-desk". Keep the description narrow so it does not win routing. The body only says the role was renamed and tells the reader to run `/assay:review-desk`, plus the same both-names stop check (both lines). Its component still provides the old key `assay.desk.role.pr-review-desk`, so installs that require it keep resolving. Keep the stub for at least one release, and record the earliest removal release in the changelog fragment. Regenerate the mirrors (`.cursor/skills/`, `.cursor/assay-managed.json`, `.claude/guardrails/GUARDRAILS.md` via `skillslint --sync`, plugin manifests, weight testdata), and keep deskinstall upgrades from deleting a user's old-name install without putting the new one in place.
9. **Docs sweep.** Rename every live reference in `docs/`, `plugins/assay/references/`, `plugins/assay/scripts/` (except the Task 8 role tables, which keep both spellings), `containers/` (README, entrypoint comment, Dockerfile comments; amended at delivery: `ASSAY_DESK` stays `pr-review-desk` because `containers/k8s/check.py` requires it to equal the directory name, which stays with the image decision), `components/KEYS.md` and `docs/skill-naming.md` (amended at delivery: the prose comment in `spec/workflow-patterns/implementation-v1.yaml` stays, because instances pin that versioned pattern by digest and even a comment edit breaks them; its `role: reviewer` field does not change), and record the rename in its table the way the earlier two were recorded. Leave the published image name wherever it appears (`docs/release-images.md:59`, the image rows of `docs/docker.md`, `tools/release/images.py:10`, `tools/release/images_contract.py:5` and the `containers/pr-review-desk/` directory path) until the image decision. Do NOT rewrite historical records: `docs/streams/**` briefs, findings and verify-outcomes, `CHANGELOG.md`, pending `changelog/*.md` fragments (including this authoring PR's), release notes, `plugins/assay/PARITY.md`, `SOURCES.yaml` provenance notes and generated `docs/quality/`.
10. **Retired-name gate (tools/skillslint).** Add a check that walks the tracked tree and fails (exit 1, naming `file:line`) on the tokens `pr-review-desk` or `pr_review_desk` outside one declared allowlist. Every allowlist entry is a path with a one-line reason: the registry, the closed-set value lists, the stub skill and its mirror, normalizers, the plugin shell alias tables (`plugins/assay/scripts/inbound-monitor.sh`, `plugins/assay/scripts/pr-monitor.sh`, `plugins/assay/scripts/tick-summary.sh` and their `*.test.sh` suites, which must keep both spellings), the image-name sites pending the image decision (`containers/pr-review-desk/` including its Dockerfile, `docs/release-images.md`, the `docs/docker.md` image rows, `tools/release/images.py`, `tools/release/images_contract.py`), alias-asserting tests, and the historical-record paths above, including `changelog/*.md`. An allowlist entry whose file no longer contains the token also fails (stale entry). The check must never SKIP. A missing root or unreadable tree is exit 2.
11. **Changelog fragment** `changelog/review-desk-rename.md` (planned) (`### Changed`). It names the alias guarantee, the label correction, the stub's earliest removal release and the deferred image name.
12. At implementation delivery, convert all 51 consumer entries that name this brief from `follow-up desk-tools/53` to `fixed-here`, keeping the exact sites and notes. The four `out-of-scope` entries stay. Amended at delivery: the `spec/workflow-patterns/implementation-v1.yaml` entry became a fifth `out-of-scope` entry (digest-pinned pattern), leaving 50 `fixed-here`. Every owed path must be in the delivering diff. Any exclusion or reroute needs a reviewed amendment to this brief.

## Interface contract

- `deskkit.CanonicalLoopName("pr-review-desk") == ("review-desk", true)`. `LoopFlagNames` of either spelling returns `{review-desk, pr-review-desk}`. `TokenRoleForLoop` of either spelling returns `("reviewer", true)`.
- Label values do not change (`to:reviewer`, `raised-by:reviewer`). Readers fold the loop spellings of `to:` onto `reviewer`.
- `cellctl desk <cell> pr-review-desk` is equivalent to `cellctl desk <cell> review-desk`.
- Specs: `review-desk` is the emitted value, and `pr-review-desk` is accepted forever.
- Skill: `/assay:review-desk` is canonical, and `/assay:pr-review-desk` redirects for at least one release.

## Ground rules

- Isolated branch and draft PR. No merge, main push, workflow trigger, forge label edit or live infrastructure command in this brief.
- Never remove or narrow a stop-flag match, refusal or fail-closed path to make a test pass. A red caused by the alias is a design defect to fix, never something to weaken.
- Do not rewrite historical records or generated quality files, and do not touch the maintainers' house layer. That is the separate house-repository brief.
- The public tree carries no logins, bot ids, roster keys or private repository aliases.
- Stop at `implemented`. Independent verification owns the Evidence.

## Verify

New test names below are planned contracts. A named PASS assertion must fail if the selector matches no test. Run commands from the repository root. This brief adds a gate (row 8), so the gate's mutation control is row 9. Grep and presence rows gate presence only. The human review gate owns whether the alias coverage is adequate.

Consumer-diff provenance: obtain the full immutable `DELIVERY_HEAD` and `DELIVERY_BASE` from this brief's actual delivering PR, as described in `docs/brief-rules.md`. An absent binding or an empty diff is could-not-check, never acceptance.


## Evidence

<!-- Independent verifier appends exact commands, outputs, source/run identity, date and runner. This authoring PR claims no implementation test executed. -->

Tree-Digest: sha256:8d0d2c6ef414504c4a377828893c058a021105f4f1e02fd8e0edb86bd7cf9fdb
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:caad7b7f90e696bbca8d62d6a78719a90fd3710b7401341624667d2befd808d7
Verification-Attestation: medici-finance/assay#9176 run=a7c71d3f0711848fe9f96574dbd43ed3301d630d34af38c730c9304c9a67c935 source=772b0027af4c19f42b9bb5f2458ca2ecfdb5578f brief=docs/streams/desk-tools/brief-53-rename-pr-review-desk-to-review-desk.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a7c71d3f0711848fe9f96574dbd43ed3301d630d34af38c730c9304c9a67c935 source=772b0027af4c19f42b9bb5f2458ca2ecfdb5578f tree=sha256:8d0d2c6ef414504c4a377828893c058a021105f4f1e02fd8e0edb86bd7cf9fdb witness=sha256:2aa75d1968ad1262e7a00b75a2fa028281be776fae2a30deb360a0c9ef589b01 opened=2026-12-18T16:04:23Z closed=2026-12-18T16:44:11Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Attempt 1: started 2026-12-18T16:04:23Z, finished 2026-12-18T16:44:11Z, rows_run 14, disposition uncredited (credit-unchecked: credit is not checked until the record lands). Source 772b0027af4c19f42b9bb5f2458ca2ecfdb5578f is merged main containing medici-finance/assay#8352 (merge d99aaaf5cb10c39a265016483be3957796e3fbaa). The witness above was produced by `statusgen verifyrun` v1.0.104 with sandbox container-netns, image sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5, `--fail-first --delivering-commit d99aaaf5cb10c39a265016483be3957796e3fbaa` and a history pack. The fail-first base is the merge's first parent, 4cb868b12420cb6d18dee2db664968848cb15439. Every row received the delivery binding of medici-finance/assay#8352 as full ids: DELIVERY_HEAD=7c4961f10a5af2eb26ebd0c49c3b93ee00d3eb3c (the PR head) and DELIVERY_BASE=f76229fe6e1c59cbef47548fcbde6c13be02440e (its merge-base with the base). The bracket digest reads verdict=match.

Per-row grading (head, then base). Each row is recorded as the witness and the fail-first rules grade it:

- Rows 1, 2, 3, 4, 6, 7, 9 and 10: pass. Each passes at head and is red rc=1 at base. The named test is absent at the base (no base `.go` file declares it), so `go test -run` matched nothing and the PASS grep failed; the base state is noted as `absent`. Row 10's second test, TestACLCompiledMatchesSourceDiff, exists at the base, but the row stops at its first test, TestLaneACLFoldsRetiredReviewName, which does not.
- Row 7b: pass. It passes at head and is red rc=1 at base, and the base red is substantive. The three monitor test scripts pass at the base (base log row-000007.log), but the base copies lack the asserted new-name pairs ` review-desk:reviewer` and `tick role=review-desk `.
- Row 11: pass. It passes at head and is red rc=1 at base, because `plugins/assay/skills/review-desk/SKILL.md` is absent at the base (state `absent`).
- Row 5: held, could-not-run. It passes at head, but the base cell reads `unproven`. `tools/cellctl/tests/review-desk-alias.test.sh` is absent at the base. The runner grades a script it cannot open as could-not-run at base, not red, because its `absent` proof covers only the Go test PASS shape. The fail-first obligation this `customer: yes` brief owes is not discharged.
- Row 8: fail, on row strength. It is green at base (rc=0) and passes at head, so the witness grades it non-discriminating. Every row of a `customer: yes` brief owes its own fail-first proof, and this row has none. The brief names row 9 as this gate's mutation control. Row 9 is red at base and passes at head, but that does not discharge row 8.
- Row 12: fail. The witness grades it `fail exit=1` at head and `red rc=1` at base. The cause is the runner lane, tracked in medici-finance/assay#9177. A no-credit rerun of the same command in the same image and mounts fails only the 13 tests that issue names, each on a precondition the lane does not supply, and no test fails on a rename assertion. The preconditions:
  - no origin remote in the mounted history ("cannot resolve which forge serves example-org/...", plus the four scanloop TestRun_* tests);
  - "No user exists for uid 501";
  - corpus commits "not reachable from HEAD";
  - "SG_OLD_BIN is unset".
  The base red has the same lane cause.
- Row 13: fail, a check-definition defect. The witness grades it `fail exit=1` at head and `red rc=1` at base. A no-credit probe in the same image shows that both delivery variables arrive (DELIVERY_HEAD=7c4961f10a5af2eb26ebd0c49c3b93ee00d3eb3c, DELIVERY_BASE=f76229fe6e1c59cbef47548fcbde6c13be02440e) and the ancestry clause passes. The clause `HEAD = DELIVERY_HEAD` fails, because a post-merge verifier home is merged main, not the PR head. The consumers check at merged main also reads "49 corroborated, 1 disproved, 5 unchecked". The disproved entry, `changelog/review-desk-rename.md`, was later folded into the changelog and removed by commit c4106a797e. Bound to the merge (`--delivery d99aaaf5cb10c39a265016483be3957796e3fbaa --base 4cb868b12420cb6d18dee2db664968848cb15439`), the same check reads "summary: 50 corroborated, 0 disproved, 5 unchecked", exit 0. The row as written cannot pass on merged main.

Counts: 14 Verify rows. 10 pass (1-4, 6, 7, 7b, 9-11), 3 fail (8, 12, 13) and 1 is held could-not-run (5).

Blockers: rows 5, 8 and 13 are tracked in medici-finance/assay#9202 (check definition), and row 12 in medici-finance/assay#9177 (runner lane). Closure also stays behind this brief's `gate: human` review. Supplemental probes earn no credit and discharge no row. Their outputs stay in the verifier host's scratch logs and are not landed.

RISK-VALUE: ENUMERATED — canonicalLoopNames["review-desk"] = {"pr-review-desk"} @ tools/desk/internal/deskkit/loopnames.go:87; loopTokenRoles["review-desk"] = "reviewer" @ tools/desk/internal/deskkit/roletoken.go:44; widthPolicies["review-desk"] Default 5, DeclaredMax 10 @ tools/desk/internal/deskkit/width.go:234; retiredReviewSessionMark = "-pr-review" @ tools/desk/internal/deskkit/retiredreviewsession.go:22; stamp length len("20060102T150405Z") @ tools/desk/internal/deskkit/retiredreviewsession.go:69; ROLES list carrying both review-desk and pr-review-desk @ plugins/assay/scripts/tick-summary.sh:58; skill stop-check loop over "$DESK_LOOP" review-desk pr-review-desk @ plugins/assay/skills/review-desk/SKILL.md:230; review-desk lane entry @ tools/desk/internal/comms/laneacl.yaml:26.
RISK-VALUE: RANKED — all reversible (irreversible: no). Highest customer exposure: the registry alias at loopnames.go:87, because without it a held STOP flag under the retired name no longer halts the renamed window. Next come the token-role mapping and the retired-session marker, then the shell ROLES list and the skill stop loop. Lowest: the width 5/10 values, an operational knob whose values did not change, only its key.
RISK-VALUE: DERIVED — canonicalLoopNames["review-desk"] = {"pr-review-desk"} @ tools/desk/internal/deskkit/loopnames.go:87 — derived from the brief's Interface contract and the worker-desk and intake-desk rename precedent. Rows 1 and 2 exercise it (the alias holds; removing it turns red); both are red at base and pass at head.

**VERIFY: FAIL**: 10 of 14 rows pass at head with a base red (1-4, 6, 7, 7b, 9-11). Row 8 fails on row strength (green at base). Row 12 fails in the runner lane (medici-finance/assay#9177). Row 13 is a check-definition defect, and row 5 is held could-not-run with an unproven base (medici-finance/assay#9202).

## Failure map

- A held `STOP.pr-review-desk` stops matching after the rename. Rows 1 and 3 each catch it independently, and row 2 proves row 1 is not vacuous.
- `cellctl` double-launches the review role, or loses its worktree or model pin. Row 4 (one window, old state reused).
- An inbox loses `to:` items, or a mixed old/new label pair becomes indeterminate. Row 6.
- A relaunched window is refused on its own in-flight claims, or the fold lets another session advance one, including a session of a cell whose name ends in `-pr`. Row 7, positive and negative cases.
- Attributing old-prefix worktrees to the review role lets prune remove unmerged work. Row 7 (kept case).
- A plugin monitor maps an old-name or new-name window to no role, or the tick validator rejects either spelling. Row 7b.
- Known residual, not fixed here: a claim written BEFORE delivery carries no cell marker. For such a claim, the existing exact-string collision between cell `acme`'s old review session and cell `acme-pr`'s new one stays possible until the claim expires by TTL. The claim owner check coordinates desks. It is not an authentication boundary.
- Old intake-exit or register records stop validating. Row 10.
- New bare uses creep back in, or the gate silently skips like the earlier `.claude/skills` check. Rows 8 and 9 (no-SKIP assertion).
- Known residual, not fixed here: the `worker-desk`, `verify-desk` and `intake-desk` skill bodies' shell stop checks also test only `STOP.$DESK_LOOP`, so they ignore their own retired names at that layer. The compiled guard still covers them.

## Review

Gate: human. Answer the core questions from the single-point-of-failure line. (1) Is the compiled alias class an acceptable primary control, given the skill-layer shell check and the global stop behind it? (2) Does a row prove a lower layer catches the fault with the upper bypassed? Row 3 exercises the shell layer without deskkit. Also confirm the label-value correction and the deferred image name against the Human decision. A passing presence row is not adequacy.
