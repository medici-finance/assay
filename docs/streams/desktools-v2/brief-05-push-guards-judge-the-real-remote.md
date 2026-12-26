---
brief: assay:assay:desktools-v2:05
title: "the push guards judge the remote actually being pushed to — deskpushguard base ref (#1201) and insteadOf in the push-transport gate (#884)"
why: >-
  Two push-time guards each judge a remote they assumed rather than the one in use. deskpushguard
  compares a branch against refs/remotes/origin/main whatever remote git is pushing to, so in a
  worktree whose origin is a different repository than the push target it MISFIRES: every real
  commit is reported as a foreign commit and a correct push is refused (#1201). The
  push-transport gate reads the configured URL and never applies git's insteadOf rewrites, so an
  https remote that git will rewrite to SSH passes a gate whose whole job is to refuse SSH pushes
  under a bot identity (#884). One is a false refusal and one is a false pass; both come from
  reading a name or a string instead of asking git what it will really do.
wave: 2
depends: ["desktools-v2/01"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [1201, 884]
schema: brief-v2
authored: 2026-09-16 by desktools-v2 authoring session; re-derived from the two issues' own text 2026-09-17
sources:
  - "#1201 — title: 'hardcodes remote name origin — MISFIRES when a worktree's origin points at a different repo than the branch's own target'; its fix shape: resolve the remote by the PUSH TARGET, which the pre-push hook's own first argument already names"
  - "#884 — 'push-transport guard doesn't expand insteadOf/pushInsteadOf — https→SSH rewrite bypasses it'"
  - "tools/desk/cmd/deskpushguard/main.go:79-81 — run() reads the hook's SECOND argument (the URL) and never its FIRST (the remote name); :351 falls back to RemoteURL(\"origin\")"
  - "tools/desk/cmd/deskpushguard/foreigncommit.go:210-220 — resolveOriginMain resolves the literal refs/remotes/origin/main; :189-200 explains why the FULL refs/remotes/ spelling is load-bearing, which this brief keeps"
  - "tools/desk/cmd/deskpushguard/registerid.go:216 — `ls-remote --heads origin`"
  - "tools/desk/internal/deskkit/pushtransport.go:72 CheckPushTransport, :54 (Remote: empty means origin); tools/desk/cmd/deskpr/exec.go:77-83 passes Remote: \"origin\" and a `git config --list -z` reader"
  - "tools/desk/cmd/deskgit/deskgit.go:475 — the in-tree precedent: `ls-remote --get-url` expands url.<base>.insteadOf locally and contacts no remote"
  - "freshness-checked 2026-09-17 @ 57509073 — all of the above read at that commit. An earlier draft of this brief described #1201 as an EVASION and placed #884 in deskpushguard; both were wrong — #1201 is a misfire, and #884's gate is deskkit.CheckPushTransport"
consumers:
  - "tools/desk/cmd/deskpushguard: fixed-here (the base ref, register-id candidates, URL fallback and liveness probe use the pushed-to remote; no remote name or no main on it is COULD-NOT-CHECK)"
  - "tools/desk/internal/deskkit/pushtransport.go: fixed-here (the effective push URL is resolved through git's rewrite rules, and a refusal names the rule)"
  - "tools/desk/cmd/deskpr/exec.go, tools/desk/cmd/deskwt (the two CheckPushTransport callers): fixed-here (both wire the push-url reader through their git argv seam)"
  - "git transport / push mechanics: out-of-scope (owned by desktools-go-git; this brief reads the effective URL and changes no transport)"
exec-tier: strong
exec-tier-why: >-
  question (c) — two security guards where a subtle error (an insteadOf rule resolved for fetch
  but not for push, a remote-derived base that silently falls back to origin) survives
  happy-path tests.
domain: complicated
version: 2
id: a8da9afb-a695-4ee1-bbb0-87064d9eae86
files:
    - tools/desk/cmd/deskpushguard/main.go
    - tools/desk/cmd/deskpushguard/foreigncommit.go
    - tools/desk/cmd/deskpushguard/registerid.go
    - tools/desk/internal/deskkit/pushtransport.go
checks:
  - id: "1"
    class: host
    run: cd tools/desk && go build ./... && go vet ./cmd/deskpushguard/ ./internal/deskkit/
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    tags: [flow]
    run: cd tools/desk && go test -timeout 10m ./cmd/deskpushguard/ ./cmd/deskpr/ ./cmd/deskwt/
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the existing guard suites still pass — no assertion weakened
  - id: "3"
    class: host
    tags: [dereference]
    run: cd tools/desk && go test ./cmd/deskpushguard/ -run TestForeignCommitCheckUsesThePushedRemotesMain -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestForeignCommitCheckUsesThePushedRemotesMain'}
    text: 'output contains the literal line `--- PASS: TestForeignCommitCheckUsesThePushedRemotesMain` (assert on that line, not the exit status — a `-run` selector matching nothing exits 0) — the #1201 misfire no longer reproduces'
  - id: "4"
    class: host
    run: cd tools/desk && go test ./cmd/deskpushguard/ -run TestNoMainOnPushedRemoteIsCouldNotCheckNotOrigin -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestNoMainOnPushedRemoteIsCouldNotCheckNotOrigin'}
    text: 'output contains the literal line `--- PASS: TestNoMainOnPushedRemoteIsCouldNotCheckNotOrigin` — the negative path: no silent fall-back to `origin`'
  - id: "5"
    class: host
    tags: [dereference]
    run: cd tools/desk && go test ./internal/deskkit/ -run 'TestPushTransportRefuses.*RewrittenToSSH' -v
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestPushTransportRefusesInsteadOfRewrittenToSSH'}
      - {kind: stdout, op: contains, value: '--- PASS: TestPushTransportRefusesPushInsteadOfRewrittenToSSH'}
    text: 'output contains BOTH literal lines `--- PASS: TestPushTransportRefusesInsteadOfRewrittenToSSH` and `--- PASS: TestPushTransportRefusesPushInsteadOfRewrittenToSSH` — #884 in both rewrite forms; one line alone is a fail'
  - id: "6"
    class: host
    run: grep -nE '"origin"' tools/desk/cmd/deskpushguard/main.go tools/desk/cmd/deskpushguard/registerid.go; test $? -eq 1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and no line printed — the literal is gone from the URL fallback and the liveness probe (comments spelling `refs/remotes/origin/main` in prose are not matched: the pattern is the quoted Go string)'
  - id: "7"
    class: host
    tags: [mutation]
    run: cd tools/desk && go run ./cmd/muhar -spec cmd/deskpushguard/pushedremote-mutations.json
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'baseline GREEN, positive control CAUGHT, `Totals: 7 caught, 0 NOT CAUGHT`: putting `origin` back in place of the pushed remote on any one path (the run() default, the foreign-commit base or its empty-name branch, the register-id base, its empty-name branch, its sibling candidates, its liveness probe) reddens rows 3–4''s tests'
  - id: "8"
    class: host
    tags: [mutation]
    run: cd tools/desk && go run ./cmd/muhar -spec internal/deskkit/pushtransport-mutations.json
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'baseline GREEN, positive control CAUGHT, `Totals: 30 caught, 0 NOT CAUGHT`: deciding from the configured url, falling back to it when no resolver is wired or it fails, passing a url-less remote git resolves to its bare name, dropping the insteadOf / pushInsteadOf attribution or its longest-prefix and alias rules, a remedy not decided by whether insteadOf rewrites its https target back to SSH, a two-step remedy collapsed to the rule alone, a set-url line that cannot run on a multi-valued pushurl, deskwt reading only the first push url, and either caller wiring no resolver each redden a test'
  - id: "9"
    class: host
    run: cd tools/desk && go test ./internal/deskkit/ -run '^TestGitLabPushRewriteRefusesSSH$' -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestGitLabPushRewriteRefusesSSH \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestGitLabPushRewriteRefusesSSH/insteadOf/self_managed \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestGitLabPushRewriteRefusesSSH/insteadOf/non22_port \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestGitLabPushRewriteRefusesSSH/insteadOf/nested_subgroup \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestGitLabPushRewriteRefusesSSH/insteadOf/oauth2_user \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestGitLabPushRewriteRefusesSSH/pushInsteadOf/self_managed \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestGitLabPushRewriteRefusesSSH/pushInsteadOf/non22_port \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestGitLabPushRewriteRefusesSSH/pushInsteadOf/nested_subgroup \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestGitLabPushRewriteRefusesSSH/pushInsteadOf/oauth2_user \('}
    text: output must contain the named top-level or subtest `--- PASS:` line (a missing selector is failure); top-level TestGitLabPushRewriteRefusesSSH PASS; both rewrite forms, self-managed host, non-22 port, nested subgroup and oauth2 user (desktools-v2/12 GitLab row)
  - id: "10"
    class: host
    run: cd tools/desk && go test ./cmd/deskpushguard/ -run '^TestPrePushCmdForwardsArgs$' -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPrePushCmdForwardsArgs \('}
    text: output must contain the named top-level or subtest `--- PASS:` line (a missing selector is failure); top-level TestPrePushCmdForwardsArgs PASS; generated Windows wrapper forwards remote arguments (desktools-v2/12 Windows row)
    unmatched:
      - 'Only inside the test, not in its output: that the generated Windows wrapper forwards the remote arguments.'
---

# Brief 05 — the push guards judge the remote actually being pushed to

## Context

files:
- `tools/desk/cmd/deskpushguard/main.go`, `tools/desk/cmd/deskpushguard/foreigncommit.go`, `tools/desk/cmd/deskpushguard/registerid.go` — take the remote from the hook's first argument.
- `tools/desk/internal/deskkit/pushtransport.go` (+ the two callers) — resolve the effective URL.
- **NEW/extended** `tools/desk/cmd/deskpushguard/*_test.go`, `tools/desk/internal/deskkit/pushtransport*_test.go` — `_test.go` beside each.
- **`changelog/<branch>.md`** — the per-PR fragment this repository requires.

single-point-of-failure: each guard IS a single evaluation, and this brief does not add a second
guard; it makes each evaluation true. The independent layer behind both is server-side: branch
protection and the App's own permissions bind whatever a client-side hook decides. For #884
there is also a second local signal — the credential actually used for the push — which the
transport gate exists to predict, not to replace.

facts:
- git invokes a pre-push hook as `<hook> <remote-name> <remote-url>`. deskpushguard reads only
  the URL. Its base ref, its URL fallback and its liveness probe all spell `origin`.
- #1201 is a FALSE REFUSAL. In a worktree whose `origin` is repository A while the push goes to a
  remote for repository B, the guard compares B's branch against A's `main`, finds every commit
  "foreign", and refuses. The fix is to compare against `refs/remotes/<pushed-remote>/main`.
  The same substitution also removes the mirror-image false PASS (a foreign commit that happens
  to be on A's main).
- KEEP the full `refs/remotes/<remote>/main` spelling. `foreigncommit.go:189-200` records why: a
  bare `<remote>/main` resolves a stray local branch of that name first. Substitute the remote
  NAME only.
- When the named remote has no `main` tracking ref, the answer is could-not-check, said as such
  (the guard's existing fail-open contract) — never a silent fall-back to `origin`.
- #884 is a FALSE PASS. `CheckPushTransport` decides from `remote.<name>.pushurl` / `.url` as
  configured. git applies `url.<base>.pushInsteadOf` (push only) and `url.<base>.insteadOf`
  before connecting, so the URL that leaves can be SSH when the configured one is https.
  Resolve it the way git does — `git remote get-url --push <remote>` applies both — through the
  existing single config/exec seam, contacting no remote.
- Out of scope: any credential change; moving these reads to go-git (desktools-go-git);
  weakening any existing assertion in either guard.

## Ground rules
- NEVER git push to main / trigger workflows / run mutating infra commands. Feature branch +
  draft PR only.
- Stop at `implemented` — you do not set verified/done.
- NEVER commit `STATUS.md` or `docs/streams/FINDINGS.md` on a branch.
- If greening requires removing/weakening either guard or its CI assertion: STOP and escalate
  (needs-decision, gate:human) — a guard's coverage is never traded for a green check.
- Public repo: `example-*` placeholders; no absolute machine paths, private slugs, or session ids.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. deskpushguard: read the hook's first argument as the remote name and use it for the base
   ref, the URL fallback and the liveness probe. No literal `origin` remains on those three paths.
2. `CheckPushTransport`: decide from the EFFECTIVE push URL (rewrites applied), and say in the
   refusal which rewrite rule turned the configured URL into an SSH one.
3. Tests, named so the Verify rows target them:
   `TestForeignCommitCheckUsesThePushedRemotesMain` (two remotes whose `main` differ; pushing to
   the second compares against the second — the #1201 reproduction, RED on the unfixed code with
   the "foreign commit" refusal),
   `TestNoMainOnPushedRemoteIsCouldNotCheckNotOrigin`,
   `TestPushTransportRefusesInsteadOfRewrittenToSSH` and
   `TestPushTransportRefusesPushInsteadOfRewrittenToSSH` (both RED on the unfixed code: the gate
   passes).
4. Quote the three red runs in the PR body under `## Fail-first`.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item. -->
### Verify — 2026-10-01 (post-merge, merged main 4b1f8fc8bfaf)

What moved since the last run: this is the first verify pass. There was no earlier Evidence block. The implementation is #1918 (merge commit f2005b00bb39), and it is an ancestor of the verified head 4b1f8fc8bfaf6520e26fe0659f944d22e43e3aa5.

Grounded expectation, written before running anything: rows 1–8 pass on merged main. The four named tests exist and pass with no SKIP. The two muhar specs report 7/0 and 30/0. The quoted origin literal is gone from main.go and registerid.go.


Scope traceability: each of the eight rows above discharges the Verify row with the same number. #1918 also changed some things that no Verify row checks: the tools/desk README section on push transport and the deskpr help text (both documentation), and a changelog fragment. The help-text change is covered indirectly, because row 1 builds that package. The brief's Task 4 asks for a "## Fail-first" section in the PR body quoting three red runs. No Verify row checks it, and I did not read the PR body in this pass.

Risk-bearing value. The brief's risk metadata is present and every field is no, including irreversible: no. So the fail-safe trigger does not fire on its metadata. I ran the enumeration anyway, because both changes are security guards. It covered the non-test Go changes in #1918: deskpushguard main.go, foreigncommit.go and registerid.go; deskkit pushtransport.go; and the deskpr and deskwt exec.go callers.

- `Remote = "origin"` and the resolver argv `remote get-url --push --all origin` @ tools/desk/cmd/deskpr/exec.go:106 and :111. This is the authority binding: it decides which remote the transport gate judges.
- `Remote = "origin"` and the same resolver argv @ tools/desk/cmd/deskwt/exec.go:39 and :44. Same binding.
- `base = "refs/remotes/" + remoteName + "/main"` @ tools/desk/cmd/deskpushguard/foreigncommit.go:225. This is the base-ref spelling.
- `remoteName = ""` (no default) @ tools/desk/cmd/deskpushguard/main.go:109.
- `len(pushurls) < 2` @ tools/desk/internal/deskkit/pushtransport.go:371. This is the threshold that decides when the remedy uses the multi-valued set-url form.
- `suffix = ".insteadof"` / `".pushinsteadof"` @ tools/desk/internal/deskkit/pushtransport.go:392. These are the rule-key match suffixes.
- The leading-dash refusal `strings.HasPrefix(remoteName, "-")` @ tools/desk/cmd/deskpushguard/registerid.go:221.

Ranking: every entry is a client-side advisory guard. A wrong value can be undone with an edit and a re-install, and the server-side branch protection and App permissions still bind regardless of what these guards decide. None is irreversible. The top-ranked entries are the two authority bindings and the base-ref spelling, because a wrong value there reinstates #884 or #1201 silently. I derived those three:

RISK-VALUE: DERIVED — Remote = "origin" @ tools/desk/cmd/deskpr/exec.go:106 (and deskwt/exec.go:39) — deskpr's own pushes are `git push -u origin <branch>` (tools/desk/cmd/deskpr/deskpr.go:362 and :641), and deskwt's transport fix writes remote.origin.pushurl (tools/desk/cmd/deskwt/transport.go:226). So origin is the remote these callers actually push to, which means the gate judges the real target. This is not the assumed-remote defect, which applies only to the pre-push hook. The hook now takes its remote from its first argument.
RISK-VALUE: DERIVED — resolver argv "remote get-url --push --all origin" @ tools/desk/cmd/deskpr/exec.go:111 — per git-remote(1), `get-url --push` returns the push URL with both pushInsteadOf and insteadOf expanded, and `--all` lists every push URL a push fans out to. It is a local config read that contacts no remote. That is exactly the effective-URL question #884 needs answered.
RISK-VALUE: DERIVED — base = "refs/remotes/" + remoteName + "/main" @ tools/desk/cmd/deskpushguard/foreigncommit.go:225 — per gitrevisions(7), a bare `<name>/main` resolves refs/heads/ before refs/remotes/, so only the fully qualified spelling is safe against a stray local branch (recorded at foreigncommit.go:186-200). Substituting the pushed remote's name compares the branch against the repository it is actually being pushed to (#1201).
The lower-ranked entries need no derivation. `len(pushurls) < 2` matches git's refusal of a plain `remote set-url --push` when pushurl has multiple values, and mutation row 8 covers it. The lowercase suffixes match `git config --list` lowercasing variable names.

rows_passed=8 rows_total=8

VERIFY: PASS

### Non-implementer verifier run — 2026-10-02 claude-opus-5-5-verifier

SHA cross-check: the verification worktree HEAD is cca9028244d9b3bae6501f11df6ea6ebf043ed66 and the forge reports main at cca9028244d9b3bae6501f11df6ea6ebf043ed66. They are equal. The worktree was clean before the run and clean after it (the two mutation rows mutate in place and restore; the status listing after each long run was empty). Toolchain: go1.27.1 darwin/arm64, module proxy off, tests run under a throwaway home directory.

What moved since the last run: the Verify table is now version 2. Rows 9 and 10 are new (added by #1997, which also added the row 10 test file); rows 1–8 are unchanged in wording. The 2026-10-01 block covered rows 1–8 at 4b1f8fc8bfaf; this run covers all ten at cca9028244d9. Rows 1–8 gave the same verdict as that block (all pass, same mutation totals 7/0 and 30/0); only timings differ. Rows 9 and 10 have no earlier result to compare against.

Grounded expectation, written from the brief text before running anything: the pre-push guard takes the remote from the hook's first argument, so a two-remote repository compares against the pushed remote's main (row 3) and a remote with no main refuses instead of using origin (row 4); the transport gate refuses a remote whose effective push URL is rewritten to SSH by either rewrite form (row 5), including on a self-managed GitLab host, a non-22 port, a nested subgroup and an oauth2 user (row 9); no quoted origin literal remains in the two named guard files (row 6); putting origin back on any of seven paths, or any of thirty transport-gate regressions, reddens a test (rows 7, 8); the existing suites still pass (rows 1, 2); and the generated Windows hook wrapper passes its arguments through to the guard (row 10).


Execution witness (`statusgen verifyrun --brief <this brief> --dry-run`, statusgen v1.0.30, host darwin/arm64): exit 0, ten rows, ten pass, zero fail. Every row reported "pass exit=0". For rows 3, 4, 5, 9 and 10 the witness added the note "expect: exit-status only (nothing else in the Expect cell is machine-decidable — the output hash is the record a reviewer weighs)": the witness decided those five on exit status alone, and the required PASS lines were confirmed by hand in the table above. No row in this table is classed check:ci, so nothing needed the network-off Linux sandbox. The dry run wrote nothing into the brief. An audit of the brief as it stands on main (`statusgen verifyrun --check`) reports 0 pass, 0 fail, 10 missing of 10 and exits 2: main carries no witness table for this brief yet, so the witness has to be written by a non-dry run before the brief is witness-complete.

Risk-bearing value. The risk metadata is present and all four fields are no, so the fail-safe trigger does not fire on metadata; the enumeration was done anyway because both changes are security guards. Scope enumerated: the non-test Go files the brief's Deliverables name, read at cca9028244d9 — the three deskpushguard files, the deskkit push-transport file, and the deskpr and deskwt exec files.

- `Remote = "origin"` @ tools/desk/cmd/deskpr/exec.go:106 and tools/desk/cmd/deskwt/exec.go:39 — authority binding: which remote the transport gate judges.
- resolver argv `"remote", "get-url", "--push", "--all", "origin"` @ tools/desk/cmd/deskpr/exec.go:111 and tools/desk/cmd/deskwt/exec.go:44 — how the effective push URL is read.
- base ref `"refs/remotes/" + remoteName + "/main"` @ tools/desk/cmd/deskpushguard/foreigncommit.go:225.
- `remoteName := ""` (no default) @ tools/desk/cmd/deskpushguard/main.go:109.
- `strings.HasPrefix(remoteName, "-")` @ tools/desk/cmd/deskpushguard/registerid.go:221 — option-injection refusal on the liveness probe.
- `len(pushurls) < 2` @ tools/desk/internal/deskkit/pushtransport.go:371 — when the remedy line uses the multi-valued form.
- `suffix = ".insteadof"` / `".pushinsteadof"` @ tools/desk/internal/deskkit/pushtransport.go:392 and :394 — rule-key suffixes.

Ranking: all seven sit in client-side advisory guards; a wrong value is undone by an edit and a reinstall, and server-side branch protection and the App's permissions bind regardless. None is irreversible. The first three rank highest because a wrong value silently reinstates #884 or #1201; the last four are remedy-text or defensive details and need no derivation.

RISK-VALUE: DERIVED — Remote = "origin" @ tools/desk/cmd/deskpr/exec.go:106 (and tools/desk/cmd/deskwt/exec.go:39) — the gate must judge the remote the caller itself pushes to; deskpr's own pushes are `git push -u origin <branch>` (deskpr.go:362 and :641) and deskwt's transport fix writes remote.origin.pushurl (transport.go:226), so origin is the real target for these two callers, unlike the pre-push hook, whose target git supplies as its first argument.
RISK-VALUE: DERIVED — resolver argv "remote get-url --push --all origin" @ tools/desk/cmd/deskpr/exec.go:111 (and tools/desk/cmd/deskwt/exec.go:44) — git-remote(1): get-url expands insteadOf and pushInsteadOf, --push selects push URLs, --all lists every URL a push fans out to; it reads local config and contacts no remote. That is the effective-URL question the brief's facts require. Row 9's test independently checks this against git's own answer before asserting the refusal.
RISK-VALUE: DERIVED — base = "refs/remotes/" + remoteName + "/main" @ tools/desk/cmd/deskpushguard/foreigncommit.go:225 — gitrevisions(7) resolves refs/heads/ ahead of refs/remotes/ for a bare `<name>/main`, so only the fully qualified spelling is immune to a stray local branch of that name; the brief's facts require keeping that spelling and substituting the remote name only, which is what the literal does.

Findings.
- Check-definition note, rows 3, 4, 5, 9, 10: the Expect cells require specific PASS lines, but the witness can only decide these rows on exit status. A selector that matches nothing would exit 0 and the witness would record pass. Today all five selectors match (PASS lines observed above), so this is a weakness of the check form, not a failure. A grep for the PASS line piped into the row's command would make the row machine-decidable.
- Check-strength note, row 10: the test asserts that the generated wrapper text contains the argument pass-through token; it does not execute the wrapper. That matches the row's wording ("generated Windows wrapper forwards remote arguments") as a static check; behaviour on a real Windows host is outside what this row proves.
- No invented scope found on the guard paths. No flaky row: every row was run twice (by hand and by the witness) with the same verdict.
- Not examined in this pass: the brief's Task 4 (a Fail-first section in the implementing PR's body); no Verify row checks it.

rows_passed=10 rows_total=10

VERIFY: PASS — all ten Verify rows passed by hand and in the dry-run witness at cca9028244d9, with every required PASS line and both mutation totals observed.





### Non-implementer verifier run — 2026-10-08 assay-verifier-app[bot] @ c6ac80b45107 (claude-opus-5-5) (on-behalf-of human:ian)

A fresh non-implementer pass ran all ten rows by hand at main c6ac80b45107: 10 of 10 pass. Every row's verdict matches the 2026-10-02 block, and the mutation totals are the same (7 caught and 30 caught, none missed). The implementing merge (#1918, f2005b00bb39) is an ancestor of the verified head.

Row 2's first execution exited 1 on one deskwt test (`TestBranchHoldersPropagatesAGitError`) because the verifier's temp directory sat inside a git work tree, which that test needs to be outside of. With the machine's default temp directory the same command exits 0; the row below records that execution. Class of the first exit: environment (verifier-induced).

The pass also ran `statusgen verifyrun` (v1.0.32) on this brief: exit 0, ten rows pass, and `statusgen verifyrun --check` then printed `10 pass, 0 fail, 0 could-not-run/missing (of 10 Verify rows)`. That witness table is not added here. It ran under a throwaway home directory so the rows' Go tests could not write to the operator's desk state; with no roster in reach the tool stamped the Runner cell from the worktree's git identity, without the on-behalf-of annotation the board lint requires on every App-run row. Only the tool's own write path may stamp that cell, so the table stays out and the four 2026-10-02 witness tables above remain the written witness.

The deskpr gate binding and resolver now sit at lines 117 and 122 of the deskpr exec file (106 and 111 in the earlier blocks; the file moved under #2023).


RISK-VALUE: DERIVED — Remote = "origin" @ tools/desk/cmd/deskpr/exec.go:117 (and tools/desk/cmd/deskwt/exec.go:39) — the gate must judge the remote the caller itself pushes to. deskpr's own push resolves its destination from origin's push URL (tools/desk/cmd/deskpr/push.go:71) and refuses any other count than one; deskwt's transport fix operates on remote.origin.pushurl (tools/desk/cmd/deskwt/transport.go:278 and :306). So origin is the real target for these two callers. The assumed-remote defect applied only to the pre-push hook, whose target git supplies as its first argument.
RISK-VALUE: DERIVED — resolver argv "remote get-url --push --all origin" @ tools/desk/cmd/deskpr/exec.go:122 (and tools/desk/cmd/deskwt/exec.go:44) — git-remote(1): get-url expands insteadOf and pushInsteadOf, --push selects push URLs, --all lists every URL a push fans out to; it reads local config and contacts no remote. That is the effective-URL question the brief's facts state.
RISK-VALUE: DERIVED — base = "refs/remotes/" + remoteName + "/main" @ tools/desk/cmd/deskpushguard/foreigncommit.go:225 — gitrevisions(7) resolves refs/heads/ ahead of refs/remotes/ for a bare name/main, so only the fully qualified spelling is immune to a stray local branch of that name; the brief's facts require keeping that spelling and substituting the remote name only, which is what the literal does.

VERIFY: PASS — all ten Verify rows passed by hand at c6ac80b45107, with every required PASS line and both mutation totals observed.

### Batch re-witness — 2026-11-02 non-implementer verifier (claude-opus-5-5, strong) @ 2c6c21336a60

A fresh non-implementer pass at the pinned main commit 2c6c21336a606e64df057294f21177f16db7b9f8, admitted by the dispatcher check (attestation line under the witness table below), renews this brief's witness for the batch re-witness (medici-finance/assay#2026). The home was detached at that commit and clean before and after the run. Toolchain go1.27.2 darwin/arm64, statusgen v1.0.69. No row is classed check:ci, so the container lane was not needed; every row ran on the host. Earlier blocks above were neither copied nor relied on.

Each row was first executed by hand, then by the writing witness below. Hand observations (output lines quoted from the logs):

- Row 1: exit 0, zero bytes of output.
- Row 2: the first hand execution exited 1 because the deskwt package hit the row's own 10-minute test timeout (the timeout alarm fired as TestMaintenanceDeadline began; no individual test FAIL line) while the host load average was about 80 on 16 cores. The deskpushguard and deskpr packages were ok in that execution. The witness execution of the unchanged command, after the load fell, exited 0 with all three packages ok; that execution is the row's record.
- Row 3: exit 0; "--- PASS: TestForeignCommitCheckUsesThePushedRemotesMain (10.39s)" plus one subtest PASS line; no SKIP or FAIL.
- Row 4: exit 0; "--- PASS: TestNoMainOnPushedRemoteIsCouldNotCheckNotOrigin (3.29s)" plus one subtest PASS line; no SKIP or FAIL.
- Row 5: exit 0; both "--- PASS: TestPushTransportRefusesInsteadOfRewrittenToSSH (0.55s)" and "--- PASS: TestPushTransportRefusesPushInsteadOfRewrittenToSSH (0.54s)", each with one subtest PASS line.
- Row 6: exit 0, zero bytes of output.
- Row 7: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT." and "Totals: 7 caught, 0 NOT CAUGHT, 0 could-not-mutate." The seven caught mutants are the run() default, the foreign-commit base, its empty-name branch, the register-id base, its empty-name branch, the sibling candidates and the liveness probe.
- Row 8: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT." and "Totals: 30 caught, 0 NOT CAUGHT, 0 could-not-mutate."
- Row 9: exit 0; "--- PASS: TestGitLabPushRewriteRefusesSSH (0.97s)" and eight subtest PASS lines (insteadOf and pushInsteadOf, each with self_managed, non22_port, nested_subgroup, oauth2_user).
- Row 10: exit 0; "--- PASS: TestPrePushCmdForwardsArgs (0.00s)".

The witness decides rows 3, 4, 5, 9 and 10 on exit status only; the required PASS lines for those rows are the hand observations above. `statusgen verifyrun --check` on this brief after the witness: 10 pass, 0 fail, 0 could-not-run/missing (of 10 Verify rows).

Risk-bearing value. Risk metadata is present with all four answers no; the enumeration was still done over the non-test files the brief's Deliverables name (the three deskpushguard files, the deskkit push-transport file, the deskpr and deskwt exec files), read at 2c6c21336a60. Literals: Remote = "origin" at tools/desk/cmd/deskpr/exec.go:115 and tools/desk/cmd/deskwt/exec.go:40; resolver argv "remote get-url --push --all origin" at tools/desk/cmd/deskpr/exec.go:120 and tools/desk/cmd/deskwt/exec.go:45; base "refs/remotes/" + remoteName + "/main" at tools/desk/cmd/deskpushguard/foreigncommit.go:225; remoteName := "" at tools/desk/cmd/deskpushguard/main.go:111; the leading-dash refusal at tools/desk/cmd/deskpushguard/registerid.go:221; len(pushurls) < 2 at tools/desk/internal/deskkit/pushtransport.go:371; suffixes ".insteadof" / ".pushinsteadof" at tools/desk/internal/deskkit/pushtransport.go:392 and :394. All sit in client-side advisory guards and are reversible by an edit and a reinstall; the first three rank highest because a wrong value silently reinstates #884 or #1201.

RISK-VALUE: DERIVED — Remote = "origin" @ tools/desk/cmd/deskpr/exec.go:115 (and tools/desk/cmd/deskwt/exec.go:40) — the gate must judge the remote the caller itself pushes to; deskpr resolves its single push destination from origin's push URL (tools/desk/cmd/deskpr/push.go:172, refusing any count other than one at :178) and deskwt's transport fix writes remote.origin.pushurl (tools/desk/cmd/deskwt/transport.go:278 and :306), so origin is the real target for these two callers, unlike the pre-push hook, whose target git supplies as its first argument.
RISK-VALUE: DERIVED — resolver argv "remote get-url --push --all origin" @ tools/desk/cmd/deskpr/exec.go:120 (and tools/desk/cmd/deskwt/exec.go:45) — git-remote(1): get-url expands insteadOf and pushInsteadOf, --push selects push URLs, --all lists every URL a push fans out to, and it reads local config only; that is the effective-URL question the brief's facts state.
RISK-VALUE: DERIVED — base = "refs/remotes/" + remoteName + "/main" @ tools/desk/cmd/deskpushguard/foreigncommit.go:225 — gitrevisions(7) resolves refs/heads/ ahead of refs/remotes/ for a bare name/main, so only the fully qualified spelling is immune to a stray local branch of that name; the brief keeps that spelling and substitutes the remote name only.

**VERIFY: PASS** — all ten Verify rows passed at 2c6c21336a60 (witness 10 of 10; every required PASS line and both mutation totals observed by hand).

Verification-Attestation: medici-finance/assay#5252 run=f01383d1949cf8a319ec1fae1b2d4a5237f77ec7f300a2c3e8b3d1c89774894b source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/desktools-v2/brief-05-push-guards-judge-the-real-remote.md model=claude-opus-5-5 tier=strong


## Review
Gate: model (all four risk answers no — both changes make an existing guard evaluate the real
remote; no capability is removed and no credential is touched). The security-relevant nature is
handled by the no-weakening carve-out in Ground rules plus the negative-path rows. Row 3
dereferences #1201, row 4 is its negative path, row 5 dereferences #884 in both rewrite forms,
row 6 is the removal check. Reviewer records verdict + date in the stream README table.

## For the next verification

This brief was verified before these were asked, and its passes stand. Whoever verifies it again answers them too.

- **Check 7:** run ``cd tools/desk && go run ./cmd/muhar -spec cmd/deskpushguard/pushedremote-mutations.json``, exit == ``0``, stdout regex ``(?m)^Totals: ([7-9]|[1-9][0-9]+) caught, 0 NOT CAUGHT, 0 could-not-mutate\.$``, stdout contains ``positive control CAUGHT``. The words ask that every planted fault is caught. The program `muhar` ends with 0 also when one was not caught; only its line of totals tells it, and the result did not ask for that line.
- **Check 8:** run ``cd tools/desk && go run ./cmd/muhar -spec internal/deskkit/pushtransport-mutations.json``, exit == ``0``, stdout regex ``(?m)^Totals: ([3-9][0-9]|[1-9][0-9]{2,}) caught, 0 NOT CAUGHT, 0 could-not-mutate\.$``, stdout contains ``positive control CAUGHT``. The words ask that every planted fault is caught. The program `muhar` ends with 0 also when one was not caught; only its line of totals tells it, and the result did not ask for that line.
