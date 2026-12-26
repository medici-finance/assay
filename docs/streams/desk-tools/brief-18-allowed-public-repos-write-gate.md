---
brief: assay:assay:desk-tools:18
title: "Public-repo write gate — an allowed-repos entry tagged `:public` authorizes outward writes, replacing the per-item `+1` reaction check"
why: >-
  The public-repo write gate asks for a human `+1` reaction on a referenced issue or PR before
  ANY outward write to a public repository. That is unsatisfiable for the write that matters
  most: opening the first pull request. `deskpr create` has no PR number yet and passes the
  trailer's issue number, which is 0 for a brief-carrying PR — so the gate refuses, exit 6,
  every time, and no desk can ever open a PR on a public repo without a human first
  hand-creating a sentinel file. The check also costs an API call per write and expresses the
  authorization in the wrong unit: the human decision is "this repository is a place the desk
  may write", made once, not "this item is a thing the desk may write about", re-made forever.
  A draft PR is inert until a human merges it, so the per-item ceremony buys nothing the
  repository-level decision and the merge gate do not already buy.
wave: 1
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
gate-why: >-
  This brief REMOVES a per-write human-in-the-loop control on public repositories and replaces
  it with a standing, repository-scoped authorization. After it, a desk tool holding a role
  App token can post to a listed public repo with no fresh human act at all. The replacement
  is a recorded maintainer ruling (2026-09-06) and it is narrower than it sounds — the write
  set is configured out-of-band, an unlisted public repo still refuses, and merge remains the
  human's — but the human signing this off is confirming exactly that: that an UNLISTED public
  repo still refuses (Verify row 4), that a live-public repo whose roster entry claims private
  refuses rather than passing on the stale claim (row 5), and that nothing on the private path
  changed (row 6).
design: DR-desk-tools-18
issues: []
schema: brief-v2
authored: 2026-09-06 by an authoring session, from a maintainer ruling recorded 2026-09-06
sources:
  - "Maintainer ruling, 2026-09-06: a public repo listed in the roster's allowed-repos set with the public tag passes ALL outward writes for trusted identities; an unlisted public repo refuses; no per-item reaction check. A draft PR is inert until a human merges it."
  - "freshness-checked 2026-09-06 @ 0af8093 (origin/main) — `tools/desk/internal/deskkit/repovis.go` § `PublicRepoGate` still fetches reactions and requires a `+1` from the blessing authority; the `issueNumber <= 0` arm still refuses outright; `tools/desk/cmd/deskpr/deskpr.go` still passes `trailerIssue` (0 for a brief-carrying create). The defect is live."
  - "The standing per-repo sentinel this brief retires: tools/desk/internal/deskkit/publicbless.go (deleted by this brief) and its documentation in `tools/desk/README.md`."
  - "The configured write set and its `:public` / `:private` tokens: `tools/desk/internal/deskkit/rosterconfig.go` § allowed repos, and `config.go` § `allowedRepos` / `RepoVisibility` / `VisibilityDrift`."
exec-tier: strong
exec-tier-why: >-
  (c) this is the choke point every write-capable desk verb calls — an error that opens it
  passes every happy-path test, because the happy path is "the write succeeded"; and (b) the
  change is correct only in relation to a second component's data (the configured write set)
  and a third's live read (the forge's visibility), which must be made to disagree on purpose
  before the design can be believed.
consumers:
  - "tools/desk/cmd/deskpost/{comment,review,ready}.go, tools/desk/cmd/deskpr/{deskpr,edit}.go, tools/desk/cmd/deskreply/exec.go, tools/desk/cmd/deskevidence/deskevidence.go, tools/desk/cmd/deskrelease/cut.go: call sites of the changed signature — each drops the now-removed issue-number argument and is otherwise unchanged. Behaviour reaches them through the single choke point, not through per-site edits: fixed-here."
  - "~/.config/assay/public-app-ok (the standing-bless sentinel): retired by this brief — the reader is removed, so the file stops having any effect. Operators move each listed repo into the allowed-repos set with the `:public` token. The file itself is the operator's and is never written or deleted by any tool. (Non-conforming routing token, deliberately: this is neither `fixed-here` nor a follow-up brief — it is a retirement, and saying so truthfully outranks fitting the grammar.)"
  - "tools/desk/README.md § allowed repos, § standing per-repo authorization: follow-up in this brief's own Task step 5."
version: 2
id: 9d346af4-6df6-45cc-9f3e-4e983ee5ad0e
---

# Brief 18 — Public-repo write gate: allowed-repos `:public` replaces the per-item `+1`

## Dependencies
None. Independent of desk-tools/17, which changes an AUTHOR-trust predicate on the read/
classify path; this changes the OUTWARD-WRITE gate. They touch different files and neither
reads the other's decision.

## Context

files:
- `tools/desk/internal/deskkit/repovis.go` (`PublicRepoGate` rewritten; `RepoInfoFetcher` narrowed; `Reaction` / `ReactionUser` and the reactions HTTP call removed)
- tools/desk/internal/deskkit/publicbless.go (retired) and tests — deleted by this brief, with its test
- `tools/desk/internal/deskkit/repovis_test.go` (or the package's gate tests)
- `tools/desk/cmd/deskpost/comment.go`, `tools/desk/cmd/deskpost/review.go`, `tools/desk/cmd/deskpost/ready.go`, `tools/desk/cmd/deskpr/deskpr.go`, `tools/desk/cmd/deskpr/edit.go`, `tools/desk/cmd/deskreply/exec.go`, `tools/desk/cmd/deskevidence/deskevidence.go`, `tools/desk/cmd/deskrelease/cut.go` — the call sites listed in `consumers:` (signature update only)
- `tools/desk/README.md` (§ allowed repos, § standing per-repo authorization)

facts (all read at `0af8093`, 2026-09-06):
- `PublicRepoGate(fetcher, owner, repo, issueNumber)` today: reads LIVE visibility → `private`
  returns nil → `public` / `internal` fall through → a sentinel-file bless returns nil with a
  stderr NOTICE → `issueNumber <= 0` refuses (exit 6) → otherwise fetches reactions and
  requires a `+1` whose author is the blessing authority by login AND pinned numeric id →
  no match refuses (exit 5).
- The gate is the SINGLE choke point: every write-capable verb (create, edit, comment, review,
  ready, reply, evidence, release cut) calls it. That is why the change belongs here and not
  at eight call sites.
- `deskpr create` passes `trailerIssue`, which is the `Issue: #<N>` number or 0 for a
  brief-carrying trailer. On a public repo with no sentinel, a brief-carrying create can
  therefore never pass — the first PR on a public repo is unopenable by the tool.
- The allowed-repos set is `owner/name[:ci|:no-ci][:public|:private]`, configured from outside
  every ref the tools evaluate. `RepoVisibility(repo)` reads the CONFIGURED value and answers
  `VisibilityUnknown` for a repo that is absent, or present with no visibility token, or
  matched only by an `owner/*` PATTERN entry (patterns carry no policy — they widen
  `IsAllowedRepo` alone). An unconfigured set answers false/unknown for everything.
- `FetchRepoVisibility`'s doc already states the deliberate split the new gate depends on:
  risk-classing reads the CONFIGURED value so it cannot fail open when the forge is
  unreachable; the write gate reads the LIVE value so a repo flipped to public after the set
  was written is still gated. Both halves are now load-bearing at once — the new gate requires
  the live read AND the configured claim to agree.
- Exit-code vocabulary in this package: `Unverifiable(...)` → exit 6 (could not check),
  `Refused(...)` → exit 5 (refused by constraint).
- The blessing authority's `+1` on an item, and the sentinel file, are the two things this
  brief removes. The item-level AUTHOR-trust gate (`trustGate` / `prTrustGate` in `deskpost`)
  is a DIFFERENT control on a different signal and is not touched.

single-point-of-failure: after this change the ONE control standing between a desk tool and an
outward write to a public repository is the configured allowed-repos entry carrying `:public`.
Layers behind it, each failing on a different signal in a different component: (1) the LIVE
visibility read — a repo whose live visibility cannot be read, or is unrecognised, refuses
whatever the roster says, so a stale roster cannot authorize a write to a repo the forge
disagrees about; (2) the item-level author-trust / blessing gate in `deskpost`, which still
refuses a verdict on an unvetted third-party PR regardless of which repo it is on — an
identity signal, not a repository signal; (3) branch protection and human merge — every PR
this gate lets a tool open is a DRAFT and is inert until a human merges it; (4) the append-only
audit log, which records every write that passed, so an authorization that should not have been
granted is discoverable after the fact rather than invisible. The roster is configured from
outside every ref the tools evaluate, so no pull request can add its own repository to the set.

## Ground rules
- NEVER git push, trigger workflows, or contact the forge from a test or a Verify row. The
  gate's tests use the package's stub fetcher.
- Stop at `implemented` — you do not set verified/done.
- Do NOT widen `IsAllowedRepo`, and do NOT add any flag, environment read, or CLI argument
  that can admit a repo at call time. The set stays configured out-of-band; a knob here would
  be a waiver on a security gate.
- Do NOT delete or rewrite any operator's sentinel file from code. Retiring the mechanism
  means removing the READER, nothing else.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

1. **Narrow the interface.** Remove `IssueReactions` from `RepoInfoFetcher`, delete the
   `Reaction` / `ReactionUser` types, the `HTTPRepoInfoFetcher.IssueReactions` method and the
   stub's implementation. `RepoInfoFetcher` keeps `RepoVisibility` alone.
2. **Rewrite the gate** as `PublicRepoGate(fetcher RepoInfoFetcher, owner, repo string) error`
   — the issue-number parameter is REMOVED, not defaulted, so the compiler finds every call
   site and the unsatisfiable "issue 0" state cannot recur:
   - live visibility read fails → `Unverifiable` (exit 6), message unchanged in spirit;
   - `private` (trimmed, case-insensitive) → nil;
   - `public` / `internal` → the repo MUST have an EXPLICIT allowed-repos entry whose
     configured visibility is public (`RepoVisibility(owner+"/"+repo) == VisibilityPublic`).
     If it does, return nil. If it does not — absent, pattern-matched only, tagged `:private`,
     or carrying no visibility token — return `Refused` (exit 5) with a message naming the
     repo, what was read live, what the set says, and the exact remedy (add
     `owner/name:public` to the allowed-repos configuration);
   - anything else → `Unverifiable` (exit 6), unchanged.
   Keep the allowlist-not-denylist shape and the comment explaining why `internal` is gated
   like `public`.
3. **Retire the sentinel.** Delete `publicbless.go`, its test, and the notice writer, once
   `grep -rn 'publicRepoBlessed\|PublicBlessSentinelName\|public-app-ok' tools/` is empty.
4. **Call sites.** Update the eight call sites to the new signature. No other change at any
   of them; in `deskpr` the `trailerIssue` value stays where it is used for the trailer and is
   simply no longer passed to the gate.
5. **Docs.** `tools/desk/README.md`: replace the `+1` bullet and the whole standing-per-repo-
   authorization block with the new rule, including the migration sentence for an operator who
   has a sentinel file today (move each line into the allowed-repos configuration as
   `owner/name:public`). State plainly that the authorization is repository-scoped and covers
   every write verb, and that merge remains the human's.
6. **Tests** (stub fetcher, no network) — a table over (live visibility × configured entry):
   - listed public repo, live `public` → PASS, for a create-shaped call (no issue number
     exists in the signature any more), a comment-shaped call and a verdict-shaped call;
   - listed public repo, live `internal` → PASS;
   - UNLISTED public repo → refused, exit 5, message names the remedy;
   - pattern-only (`owner/*`) match, live `public` → refused, exit 5;
   - listed `:private` entry but live `public` (roster drift) → refused, exit 5;
   - listed `:public` entry but live `private` → PASS (the private arm, unchanged);
   - live visibility unreadable → exit 6; live visibility unrecognised → exit 6;
   - unconfigured roster, live `public` → refused (nothing is listed);
   - a `deskpr` test proving a brief-carrying create on a listed public repo passes the gate
     seam, which is the defect this brief closes.
7. **Changelog fragment** under `changelog/` (`### Changed`, plus one line under `### Removed`
   for the sentinel).
8. **Nothing else.**

## Verify

> **2026-09-27:** Verify rows re-authored for witness executability (#1805); no semantic change — row 11 now opens with its runnable command as the first code span; no status change.

> **2026-09-28:** Row 7 narrowed per the driver's option (b), recorded in the relay comment https://github.com/medici-finance/assay/pull/1820#issuecomment-5862298850 and ratified by the driver in his own account at https://github.com/medici-finance/assay/pull/1820#issuecomment-5869915975. The grep previously covered all of `tools/`. It now covers the retired `+1` gate's surface: `tools/desk/cmd/deskpost/` and the `PublicRepoGate` call path (the gate in `repovis.go` and its test, plus the `deskpr`, `deskreply`, `deskevidence` and `deskrelease` callers). It also gains the "+1 gate" wording patterns. The Expect keeps its meaning: the retired gate's reaction read and its wording are absent from the write gate. The `deskkit` `Forge.IssueReactions` surface (`forge.go`, the GitHub and GitLab backends and their tests) is retained deliberately for the Forge abstraction's separate admission surface (implementing commit d739495fc) and is out of scope for this row. No status change.

> **2026-10-06:** The 2026-09-25 FAILs on rows 7-9 are addressed at their source, with no change to any row's command or Expect. Row 7: the deskpost residual (the unused reaction-read method and its "+1 gate" comment) was removed, and the row narrowed, by the change behind the 2026-09-28 note; the row's grep now exits 0. Row 8: the `internal/loopengine` and `cmd/commsloop` engine tests used 2-5 second wedge deadlines that whole-module load overran; they now share a 60-second ceiling, and the module-root test `TestNoShortEngineDeadline` refuses a short literal deadline in any test that drives the engine. Row 9: the five unformatted files under the row's directories are gofmt-formatted, and the module-root test `TestGofmtClean` fails on any unformatted Go file in `tools/desk`. No status change; the human gate stays open and this note signs nothing off.

> **2026-10-14:** Rows 7 and 9 re-run clean at 9f2b7f886430 (row 7's grep output is empty; `gofmt -l` lists nothing). The retired per-item `+1` gate's wording was then swept past row 7's directories, across the shipped skills, the adopter runbook (`docs/adopting-assay.md`) and the tool sources. The sweep covered three shapes: the `+1` and thumbs-up spellings, the word "reaction" next to a gate, and "admission gate". Sites that still described a per-item human reaction clearing a public-repo write were reworded to the repository-scoped `:public` authorization: the shipped `pr-review-desk` skill (and its generated Cursor twin), the adopter runbook's human-account and ongoing-gates lines, the `deskpr` trailer parser and update-path comments, the `selfcontain.go` comment on `PublicRepoGate`, the GitLab and GitHub `IssueReactions` comments, and the `Forge` interface comment. The `Forge.IssueReactions` read itself is untouched; it stays on the interface and no write gate calls it. No row's command or Expect changes; no status change; the human gate stays open.

> **2026-11-24:** Rows 8, 10 and 11 re-shaped so a verifier run can pass them; no deliverable change, no Evidence row touched, no status change. Row 8 no longer runs the whole `tools/desk` suite, which timed out under host load. It runs 16 named tests in `internal/deskkit` (the gate, the configured visibility lookup it reads, its live-visibility reads and its refusal wording) and the full packages of the five call sites, each `go test` with its own `-timeout`, under `PYTHONDONTWRITEBYTECODE=1`, and asserts `pass` ≥ 16, with every step joined by `&&`, so a failing package or a filter that matches nothing cannot pass. Row 10 drops the `; echo $?` that made the row exit 0 whatever the lint found, and is now exactly the repo-wide lint form rule 51 credits through the verifier's `--rule51 --acceptance-forge` lane. The offline lint is red on other briefs' acceptance transitions, so the bare form cannot pass alone. Row 11's mutation target `== VisibilityPublic` no longer exists in `PublicRepoGate`; the authorization is now the rank comparison `entryRank >= liveRank`, and the row mutates that comparison in a form that still compiles. No row runs Python; row 8 sets `PYTHONDONTWRITEBYTECODE=1` so no `__pycache__` is left in the tree if a package it runs ever does. Row 5 is unchanged.

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `cd tools/desk && go build ./... && go vet ./...` | exit 0 — every call site compiles against the narrowed signature |
| 2 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateListedPublicPasses$' -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestPublicRepoGateListedPublicPasses ' "$o"` | exit 0 — a listed `:public` repo passes for create-, comment- and verdict-shaped calls |
| 3 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskpr/ -run '^TestBriefCarryingCreateOnListedPublicRepoPassesGate$' -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestBriefCarryingCreateOnListedPublicRepoPassesGate ' "$o"` | exit 0 — the create path no longer refuses for want of an issue number |
| 4 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateUnlistedPublicRefuses$' -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestPublicRepoGateUnlistedPublicRefuses ' "$o"` | exit 0 — the NEGATIVE control: unlisted, pattern-only and unconfigured all refuse with exit 5 |
| 5 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateRosterDriftRefuses$' -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestPublicRepoGateRosterDriftRefuses ' "$o"` | exit 0 — live `public` against a `:private` entry refuses; the stale claim never authorizes |
| 6 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGatePrivateAndUnreadable$' -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestPublicRepoGatePrivateAndUnreadable ' "$o"` | exit 0 — private passes, unreadable and unrecognised visibility exit 6 |
| 7 | check:ci | `grep -rn -e 'publicRepoBlessed' -e 'PublicBlessSentinelName' -e 'public-app-ok' -e 'IssueReactions' -e '+1 gate' -e '+1-gate' -e 'public-repo +1' tools/desk/cmd/deskpost/ tools/desk/cmd/deskpr/ tools/desk/cmd/deskreply/ tools/desk/cmd/deskevidence/ tools/desk/cmd/deskrelease/ tools/desk/internal/deskkit/repovis.go tools/desk/internal/deskkit/repovis_test.go > /tmp/b18-residual.out; test ! -s /tmp/b18-residual.out` | exit 0 — the retired sentinel, the retired `+1` gate's reaction read and its "+1 gate" wording leave no reference behind on the public-repo write gate's path: deskpost, every `PublicRepoGate` caller (deskpr, deskreply, deskevidence, deskrelease) and the gate itself (`repovis.go`) |
| 8 | check:ci | `cd tools/desk && export PYTHONDONTWRITEBYTECODE=1 && D=$(mktemp -d) && go test -count=1 -timeout 4m -v -run '^(TestPublicRepoGateListedPublicPasses\|TestPublicRepoGateUnlistedPublicRefuses\|TestPublicRepoGateRosterDriftRefuses\|TestPublicRepoGatePrivateAndUnreadable\|TestFetchRepoVisibility\|TestForgeRepoInfoFetcherDelegatesToResolvedForge\|TestForgeRepoInfoFetcherDrivesPublicRepoGateOnGitLab\|TestIsBlessAuthorityIDStrictRejectsZero\|TestGateInternalToken\|TestGateExposureRank\|TestGateRefusalNamesGatedVerbs\|TestHTTPRepoVisibilityHappyPath\|TestHTTPRepoVisibilityFailsClosed\|TestHTTPRepoVisibilityErrorReachesTheGateAsExit6\|TestHTTPGateEndToEndOverHTTP\|TestRepoVisibility)$' ./internal/deskkit > "$D/k.txt" 2>&1 && go test -count=1 -timeout 4m ./cmd/deskpost && go test -count=1 -timeout 8m ./cmd/deskpr && go test -count=1 -timeout 4m ./cmd/deskreply && go test -count=1 -timeout 10m ./cmd/deskevidence && go test -count=1 -timeout 4m ./cmd/deskrelease && p=$(grep -c '^--- PASS' "$D/k.txt") && echo "pass=$p" && [ "$p" -ge 16 ]` | exit 0, `pass` ≥ 16 — every named gate test in `internal/deskkit` (the gate, the configured visibility lookup it reads, its live-visibility reads and its refusal wording) ran and passed, and every call site's own package passes in full: deskpost, deskpr, deskreply, deskevidence, deskrelease |
| 9 | check:ci | `gofmt -l tools/desk/internal/deskkit tools/desk/cmd > /tmp/b18-fmt.out; test ! -s /tmp/b18-fmt.out` | exit 0 |
| 10 | check:ci | `statusgen --root . --lint` | exit 0 — claim, as first written: `LINT: PASS`, repo-wide. A rule-51 row (docs/brief-rules.md rule 51): credited when the verifier's `verifyrun --rule51 --acceptance-forge` run finds the forge form of the lint clean at the pinned revision |
| 11 | check +mutation | `d=$(mktemp -d) && cd tools/desk && f=internal/deskkit/repovis.go && test "$(grep -c '&& entryRank >= liveRank {' $f)" -eq 1 && sed 's/&& entryRank >= liveRank {/\&\& (entryRank >= liveRank \|\| true) {/' $f > "$d/m.go" && printf '{"Replace":{"%s":"%s"}}' "$PWD/$f" "$d/m.go" > "$d/o.json" && go test ./internal/deskkit/ -run '^TestPublicRepoGateUnlistedPublicRefuses$' -count=1 -v > "$d/a" 2>&1 && grep -q -e '^--- PASS: TestPublicRepoGateUnlistedPublicRefuses ' "$d/a" && { go test -overlay "$d/o.json" ./internal/deskkit/ -run '^TestPublicRepoGateUnlistedPublicRefuses$' -count=1 -v > "$d/b" 2>&1; test $? -eq 1; } && for t in unlisted pattern_only unconfigured_set; do grep -e "--- FAIL: TestPublicRepoGateUnlistedPublicRefuses/$t " "$d/b" \|\| exit 1; done` | exit 0 — claim, as first written: on the unmutated tree (the run the execution witness makes); exit **1** on the mutant with a `--- FAIL` line for each of the three subtests (unlisted, pattern_only, unconfigured_set each return nil instead of Refused/exit 5) — a build failure is not a caught mutant; exit **0** again after restoring. This is the row that proves the single control the design rests on reddens when the guarded thing is broken, rather than passing because nothing exercises it |

Pre-mortem → detection map:

| Failure mode of the work | Caught by |
|---|---|
| The gate is removed rather than replaced — every public repo passes | row 4, the negative control |
| The configured value is consulted INSTEAD of the live read, so a repo flipped to public after the set was written passes on a stale claim | row 5 |
| The live read is consulted but its failure is treated as "not public" and passes | row 6 |
| A pattern entry (`owner/*`) is read as carrying `:public` policy and silently authorizes a whole owner | row 4 (pattern case) |
| The private path regresses while the public path is rewritten | row 6 + row 8 |
| The issue-number parameter is kept and defaulted to 0, so the unsatisfiable state survives in some caller | row 1 (the parameter is gone; a caller passing it does not compile) + row 3 |
| The sentinel reader is left in place, so two authorization paths coexist and only one is documented | row 7 |
| The README still promises a `+1` that no longer runs | row 7 covers code references; prose adequacy stays review-only |

## Acceptance amendment — 2026-12-25 (version 2)

Version 2 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong, except the
whole-board scan, which CI runs.

- **Row 2 (Command).** Go test exits 0 even when no test has that name, so the row now requires the named PASS line; the test does not exist on the old code.
- **Row 3 (Command).** Go test exits 0 even when no test has that name, so the row now requires the named PASS line; the test does not exist on the old code.
- **Row 4 (Command).** Go test exits 0 even when no test has that name, so the row now requires the named PASS line; the test does not exist on the old code.
- **Row 5 (Command).** Go test exits 0 even when no test has that name, so the row now requires the named PASS line; the test does not exist on the old code.
- **Row 6 (Command).** Go test exits 0 even when no test has that name, so the row now requires the named PASS line; the test does not exist on the old code.
- **Row 10 (Command+Expect).** Only the whole-board scan; written in the plain form the one scan ruling covers.
- **Row 11 (Command+Expect).** The old check described a fault to plant by hand, mixed into the command text. The new one runs the test on the real code, then builds a version with that exact fault without touching the source, and requires all three named cases to fail.

## Evidence
<!-- appended at implementation time: one witness row per Verify row —
     (command, exit code, output line(s), date, runner). -->

### Verification — 2026-09-25 (assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian))

Non-implementer pass against merged main 893cd6114b0382a1f71e6ef763c6601a5e19d270 (implementing merge d739495fc, #812). Execution witness first (statusgen verifyrun, rows verbatim), then the direct re-run of every row on the same tree.
| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateListedPublicPasses$' -count=1` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestBriefCarryingCreateOnListedPublicRepoPassesGate$' -count=1` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateUnlistedPublicRefuses$' -count=1` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateRosterDriftRefuses$' -count=1` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGatePrivateAndUnreadable$' -count=1` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -rn -e 'publicRepoBlessed' -e 'PublicBlessSentinelName' -e 'public-app-ok' -e 'IssueReactions' tools/ > /tmp/b18-residual.out; test ! -s /tmp/b18-residual.out` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./... -count=1` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 9 | `gofmt -l tools/desk/internal/deskkit tools/desk/cmd > /tmp/b18-fmt.out; test ! -s /tmp/b18-fmt.out` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd statusgen && go run . --root .. --lint; echo $?` | could-not-run exit=- — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 11 | `PublicRepoGate` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:dbb1360f5a1e | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |

The witness above is the tool's own record: every check:ci row is could-not-run because the hermetic runner needs Linux `unshare --net` and this host is darwin; its row 11 took the first backticked span of a prose mutation row (the identifier PublicRepoGate) as the command, hence exit 127. Every row was therefore also executed directly, non-hermetic (network not isolated), at the same head:

| # | Command | Expected | Observed (exit + key output) | Date | Runner |
|---|---------|----------|------------------------------|------|--------|
| 1 | cd tools/desk && go build ./... && go vet ./... | exit 0 | exit 0, no output — every call site compiles against the three-argument gate | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 2 | cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateListedPublicPasses$' -count=1 -v | exit 0 | exit 0 — --- PASS: TestPublicRepoGateListedPublicPasses, subtests public_create, public_comment, public_verdict, internal_listed_public_passes, public_recased_still_passes | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 3 | cd tools/desk && go test ./cmd/deskpr/ -run '^TestBriefCarryingCreateOnListedPublicRepoPassesGate$' -count=1 -v | exit 0 | exit 0 — --- PASS: TestBriefCarryingCreateOnListedPublicRepoPassesGate (5.56s) | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 4 | cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateUnlistedPublicRefuses$' -count=1 -v | exit 0 | exit 0 — --- PASS: TestPublicRepoGateUnlistedPublicRefuses, subtests unlisted, pattern_only, unconfigured_set | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 5 | cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateRosterDriftRefuses$' -count=1 -v | exit 0 | exit 0 — --- PASS: TestPublicRepoGateRosterDriftRefuses (configured :private, live public, Refused exit 5) | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 6 | cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGatePrivateAndUnreadable$' -count=1 -v | exit 0 | exit 0 — --- PASS: TestPublicRepoGatePrivateAndUnreadable, subtests private_passes, private_case_and_whitespace, visibility_read_error_exit6, visibility_empty_exit6, visibility_unrecognised_exit6 | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 7 | grep -rn -e 'publicRepoBlessed' -e 'PublicBlessSentinelName' -e 'public-app-ok' -e 'IssueReactions' tools/ > /tmp/b18-residual.out; test ! -s /tmp/b18-residual.out | exit 0 | FAIL exit 1 — 17 residual lines, all IssueReactions (sentinel names: zero hits). Two are a residual of the retired reactions probe itself: tools/desk/cmd/deskpost/forgeclient.go:28 still documents the embedded fetcher as "RepoVisibility / IssueReactions — the public-repo +1 gate's surface", and forgeclient.go:323 keeps a forgeBackend IssueReactions method with no non-test caller. Both were present at the implementing merge d739495fc. The other 14 are the Forge interface's IssueReactions (forge.go:1412, forge_github.go, forge_gitlab.go and their tests), which the implementing commit message retains on purpose as the separate admission surface; the row's grep is wider than Task 1's scope there | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 8 | cd tools/desk && go test ./... -count=1 | exit 0 | FAIL exit 1 — 83 packages ok, 2 FAIL: cmd/commsloop (TestRunDoesNotBusySpinOnEmptyQueue: loopengine.Run did not stop within deadline) and internal/loopengine (6 tests, engine did not stop within deadline). Both re-run in isolation: go test ./cmd/commsloop/ ./internal/loopengine/ -count=1 exit 0. Load-induced timing class, #612; neither package is touched by this brief. Every brief-18 package is ok: internal/deskkit, cmd/deskpr, cmd/deskpost, cmd/deskreply, cmd/deskevidence, cmd/deskrelease | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 9 | gofmt -l tools/desk/internal/deskkit tools/desk/cmd > /tmp/b18-fmt.out; test ! -s /tmp/b18-fmt.out | exit 0 | FAIL exit 1 — 7 files listed (deskkit forge_writefile_test.go and repairobligation.go; cmd deskboard classdegrade_test.go and inventory_test.go, deskclose authority.go, deskmigrate deskmigrate_test.go, deskrebaseline main.go), none touched by the implementing merge; gofmt -l over the brief's own surviving Go files exits 0 with no output. The row was already red at d739495fc (8 unformatted files under the same dirs), so it scopes directories, not the brief's diff | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 10 | cd statusgen && go run . --root .. --lint; echo $? | 0 | exit 0 — LINT: PASS then 0; zero lines begin with PROBLEM | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 11 | mutate repovis.go:123 to if true {, then cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateUnlistedPublicRefuses$' -count=1 -v; restore and re-run | exit 1 on the mutant, exit 0 restored | mutant exit 1 — all three subtests FAIL: unlisted, pattern_only, unconfigured_set each "got <nil>, want Refused/exit 5"; restored (git diff clean) exit 0, ok | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |

Tally: 8 of 11 rows pass on the direct run (1, 2, 3, 4, 5, 6, 10, 11); rows 7, 8, 9 fail. Row 7 is partly an implementation residual (the deskpost forgeBackend IssueReactions method and its "+1 gate" comment) and partly a check that is wider than Task 1; rows 8 and 9 fail outside this brief's code (#612 flake, gofmt drift across the whole directory).

Review questions (gate: human): (1) The single control is the explicit allowed-repos entry tagged :public, compared at repovis.go:123. The layers behind it fail on other signals: the live visibility read (forge, per call), deskpost's author-trust gate (identity), draft plus human merge (branch protection), and the audit log. (2) Yes, on the fixed tests: row 6's visibility_read_error_exit6 and visibility_unrecognised_exit6 run against example-org/pubrepo, which the test roster lists as ci:public, and still return exit 6. The lower layer (the live read) refuses while the upper layer (the roster) says pass. Row 5 proves the opposite direction: the roster says :private, the live read says public, and the gate refuses.

RISK-VALUE (kit §4 — enumerated over the non-test Go of merge d739495fc: repovis.go, deskpr.go and edit.go, deskrelease cut.go, deskpost comment/ready/review/github.go, deskreply, deskevidence; plus the Deliverables' named config and exit codes). Entries: the authorization comparand RepoVisibility(owner+"/"+repo) == VisibilityPublic @ tools/desk/internal/deskkit/repovis.go:123; the skip literal case "private" @ repovis.go:112; the gated set case "public", "internal" @ repovis.go:114; the roster token case "public" → pol.Visibility = VisibilityPublic @ tools/desk/internal/deskkit/rosterconfig.go:1405, with pattern entries recorded in RepoPatterns only @ rosterconfig.go:1389-1392 and RepoVisibility reading the explicit table only @ tools/desk/internal/deskkit/config.go:174-179; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:27; ExitUnverifiable = 6 @ exitcodes.go:31; EnvAllowedRepos = "ASSAY_ALLOWED_REPOS" @ rosterconfig.go:91. Removed by the diff, and checked absent by row 7: "+1", User.Type == "User", per_page=100, issueNumber <= 0, and the sentinel filename. Ranked by irreversibility: a public comment, review or PR is world-readable once posted, so a wrong authorization value cannot be undone by a redeploy. That puts the comparand, the private skip, the gated set and the token parse first. The exit codes and the env name are fixed vocabulary, reversible, and last.

- RISK-VALUE: DERIVED — RepoVisibility(owner+"/"+repo) == VisibilityPublic @ tools/desk/internal/deskkit/repovis.go:123 — the 2026-09-06 ruling says "listed with the public tag passes, unlisted refuses". RepoVisibility is a lookup in the explicit Repos table (config.go:174-179), and it answers VisibilityUnknown for an absent repo, a pattern-only repo or an untagged repo, so equality with VisibilityPublic is exactly "explicitly listed :public". Row 11 shows the tests catch the fail-open replacement.
- RISK-VALUE: DERIVED — case "private" (trimmed, lower-cased) @ repovis.go:112 — the only forge visibility whose content is not readable outside the repo's own grants. The allowlist shape makes every other string, including re-cased, padded and unknown ones, either need the entry or exit 6. Row 6 covers it.
- RISK-VALUE: DERIVED — case "public" → VisibilityPublic @ rosterconfig.go:1405, with pattern entries carrying no policy (rosterconfig.go:1389-1392) — the configured token is an exact, case-insensitive, trimmed match, and an owner/* pattern never enters the policy table. That matches the brief's fact that patterns widen IsAllowedRepo alone. Row 4's pattern_only covers it.
- RISK-VALUE: NAMED, NOT DERIVED — case "public", "internal" @ tools/desk/internal/deskkit/repovis.go:114, authorized through == VisibilityPublic @ repovis.go:123 — the 2026-09-06 maintainer ruling in the brief's sources speaks only of public repos. The rule that a live-internal repo is authorized by a :public entry comes from the implementer-authored DR-desk-tools-18 and the brief's Task 2, not from the ruling. It also conflicts with the drift check: VisibilityDrift (config.go:214-249) parses only "public" and "private", so every internal repo tagged :public to authorize writes is reported as unrecognised-visibility drift on every run. OPEN QUESTION for the human gate: should a live-internal repository be write-authorized by an allowed-repos :public entry (current behaviour), refuse until it carries a token of its own, or keep :public with the drift check taught that internal-under-:public is expected?
- RISK-VALUE: DERIVED — ExitRefused = 5 @ exitcodes.go:27 and ExitUnverifiable = 6 @ exitcodes.go:31 — the package's fixed vocabulary, which the brief's facts restate: an unlisted repo is a constraint refusal (5), and an unreadable live read is could-not-check (6). This is reversible and ranked last.

VERIFY: FAIL — rows 7, 8, 9 on the direct run. Status stays implemented (gate: human; Evidence only, no flip).

### Verification — 2026-10-16 (assay-verifier-app[bot] @ c3db7cca008e (claude-opus-5-5 verifier))

Verification-Attestation: medici-finance/assay#3163 run=9186c84622c86f843efca0fb0efea574586fa784a9bcc60a4dca970e9f7d2d63 source=c3db7cca008e9dc17b3d0e7462c4a366706f699a brief=docs/streams/desk-tools/brief-18-allowed-public-repos-write-gate.md model=claude-opus-5-5 tier=any

Non-implementer re-verification against merged main c3db7cca008e9dc17b3d0e7462c4a366706f699a, after the fixes for the 2026-09-25 rows 7-9 (984c3f36b, f73ec32ea, 625ef0de3). Every row ran directly in a clean environment (env -i): go1.27.2 darwin/arm64, git 2.56.0, a throwaway HOME with no desk config or roster, a short TMPDIR, KUBECONFIG=/dev/null, and the real GOCACHE/GOMODCACHE passed explicitly. Row 11's mutation ran on a git-archive copy of the same commit, outside the home, so the home tree was never mutated.

| # | Command | Expected | Observed (exit + key output) | Date / Runner |
|---|---------|----------|------------------------------|---------------|
| 1 | cd tools/desk && go build ./... && go vet ./... | exit 0 | exit 0, no output | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 2 | cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateListedPublicPasses$' -count=1 | exit 0 | exit 0 — ok deskkit; with -v: PASS subtests public_create, public_comment, public_verdict, internal_listed_public_passes, public_recased_still_passes | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 3 | cd tools/desk && go test ./cmd/deskpr/ -run '^TestBriefCarryingCreateOnListedPublicRepoPassesGate$' -count=1 | exit 0 | exit 0 — ok cmd/deskpr; with -v: PASS TestBriefCarryingCreateOnListedPublicRepoPassesGate (0.52s) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 4 | cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateUnlistedPublicRefuses$' -count=1 | exit 0 | exit 0 — ok deskkit; with -v: PASS subtests unlisted, pattern_only, unconfigured_set | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 5 | cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateRosterDriftRefuses$' -count=1 | exit 0 | exit 0 — ok deskkit; with -v: PASS TestPublicRepoGateRosterDriftRefuses | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 6 | cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGatePrivateAndUnreadable$' -count=1 | exit 0 | exit 0 — ok deskkit; with -v: PASS subtests private_passes, private_case_and_whitespace, visibility_read_error_exit6, visibility_empty_exit6, visibility_unrecognised_exit6 | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 7 | grep -rn -e 'publicRepoBlessed' -e 'PublicBlessSentinelName' -e 'public-app-ok' -e 'IssueReactions' -e '+1 gate' -e '+1-gate' -e 'public-repo +1' tools/desk/cmd/deskpost/ tools/desk/cmd/deskpr/ tools/desk/cmd/deskreply/ tools/desk/cmd/deskevidence/ tools/desk/cmd/deskrelease/ tools/desk/internal/deskkit/repovis.go tools/desk/internal/deskkit/repovis_test.go > /tmp/b18-residual.out; test ! -s /tmp/b18-residual.out | exit 0 | exit 0 — residual file 0 bytes (grep resolved to BSD grep 2.6.0; the same pattern set through /usr/bin/grep also matches 0 lines) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 8 | cd tools/desk && go test ./... -count=1 | exit 0 | exit 0 — 112 packages ok, zero FAIL lines (throwaway HOME, GIT_CONFIG_GLOBAL unset). An earlier run in this session, with GIT_CONFIG_GLOBAL pointed at an empty file in the throwaway dir, exited 1: 5 packages and 210 tests failed, with 375 "update aborted by the reference-transaction hook" lines. Cause: deskwt TestMaintenanceHookPolicy (configured-global and global-path cases) runs git config --global, and its withEnv fixture isolates HOME only. An inherited GIT_CONFIG_GLOBAL outranks HOME, so the throwaway file received core.hooksPath and a hook.maintenance-fixture reference-transaction entry pointing at a since-deleted temp script, and every later git fixture aborted. That is environment class for this row. The test-isolation gap is a separate defect in deskwt, outside this brief's surface | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 9 | gofmt -l tools/desk/internal/deskkit tools/desk/cmd > /tmp/b18-fmt.out; test ! -s /tmp/b18-fmt.out | exit 0 | exit 0 — gofmt lists nothing (output file 0 bytes) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 10 | cd statusgen && go run . --root .. --lint; echo $? | 0 | exit 0 — LINT: PASS then 0 (NOTICE lines only, for other streams) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 11 | in repovis.go line 123 change if RepoVisibility(owner+"/"+repo) == VisibilityPublic { to if true {, run cd tools/desk && go test ./internal/deskkit/ -run '^TestPublicRepoGateUnlistedPublicRefuses$' -count=1, restore, re-run | exit 0 unmutated; exit 1 on the mutant with all three subtests failing; exit 0 restored | unmutated exit 0 (on the copy and in the home); mutant exit 1 — FAIL unlisted, pattern_only, unconfigured_set; restored (sha256 dd6401ac3445 equal to the attested file) exit 0 | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |

Tally: 11 of 11 rows pass. The 2026-09-25 failures on rows 7, 8 and 9 no longer reproduce at this commit.

Review questions (gate: human): (1) The single control is the explicit allowed-repos entry tagged :public, compared in repovis.go at line 123. Behind it: the live visibility read (forge, per call; unreadable or unrecognised exits 6), deskpost's author-trust gate (an identity signal), draft PR plus human merge, and the audit log. Each fails on a different signal from the roster entry. (2) Yes. Row 6's visibility_read_error_exit6 and visibility_unrecognised_exit6 refuse while the roster lists the repo :public, so the lower layer refuses with the upper layer saying pass. Row 5 shows the opposite direction: the roster says :private, the live read says public, and the gate refuses.

RISK-VALUE enumeration covered the gate (deskkit repovis.go), the configured-set parse (deskkit rosterconfig.go, config.go) and the exit vocabulary (deskkit exitcodes.go) at c3db7cca008e. Entries: RepoVisibility(owner+"/"+repo) == VisibilityPublic @ repovis.go:123; case "private" @ repovis.go:112; case "public", "internal" @ repovis.go:114; roster token case "public" → pol.Visibility = VisibilityPublic @ rosterconfig.go:1569-1570, with pattern entries refused a policy token (rosterconfig.go:1548) and recorded in RepoPatterns only (rosterconfig.go:1555); VisibilityUnknown Visibility = iota (the zero value) @ config.go:42; ExitRefused = 5 @ exitcodes.go:51; ExitUnverifiable = 6 @ exitcodes.go:55; EnvAllowedRepos = "ASSAY_ALLOWED_REPOS" @ rosterconfig.go:91. Ranked: a public comment, review or PR is world-readable once posted, so the authorization comparand, the private skip, the gated set and the token parse rank first. The exit codes and the env name are reversible vocabulary and rank last.

- RISK-VALUE: DERIVED — RepoVisibility(owner+"/"+repo) == VisibilityPublic @ tools/desk/internal/deskkit/repovis.go:123 — RepoVisibility (config.go:174-180) is an exact-key lookup in the explicit policy table. It returns VisibilityUnknown, the iota zero value at config.go:42, for an absent, pattern-only or untagged repo. Equality with VisibilityPublic is therefore exactly "explicitly listed :public", which is the 2026-09-06 ruling. Row 11 shows the fail-open replacement is caught.
- RISK-VALUE: DERIVED — case "private" (trimmed, lower-cased) @ tools/desk/internal/deskkit/repovis.go:112 — the only forge visibility whose content stays inside the repo's own grants, so the only one that may skip the roster. Every other string either needs the entry or exits 6 (allowlist shape; row 6).
- RISK-VALUE: DERIVED — case "public" → pol.Visibility = VisibilityPublic @ tools/desk/internal/deskkit/rosterconfig.go:1569-1570 — an exact, case-insensitive token. An owner/* pattern carrying any token is refused at line 1548, and a bare pattern only enters RepoPatterns (line 1555), never the policy table. That matches the brief's fact that patterns widen IsAllowedRepo alone (row 4 pattern_only).
- RISK-VALUE: NAMED, NOT DERIVED — case "public", "internal" @ tools/desk/internal/deskkit/repovis.go:114, authorized via == VisibilityPublic @ repovis.go:123 — the 2026-09-06 ruling named in the brief's sources speaks of public repos only. Authorizing a live-internal repo through a :public entry comes from Task 2 and the design record, not the ruling. ParseVisibility (config.go:64-73) still knows only "public" and "private", so VisibilityDrift (config.go:214) reports a live-internal repo tagged :public as unrecognised-visibility drift. The open question from the 2026-09-25 pass is unchanged and is the human gate's to answer.
- RISK-VALUE: DERIVED — ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51 and ExitUnverifiable = 6 @ exitcodes.go:55 — the package's fixed vocabulary, which the brief's facts restate: an unlisted repo is a constraint refusal (5), and an unreadable live read is unverifiable (6). Reversible; ranked last.

**VERIFY: PASS** — 11 of 11 rows at c3db7cca008e. gate: human — Evidence only; status stays implemented, and the human signs off.

## Review

Gate: human. The reviewer answers two questions in the verdict: (1) what is the single control
now standing between a desk tool and a public write, and are the layers named in the Context's
single-point-of-failure note independent of it — do they fail on different signals, in
different components? (2) does any Verify row prove a LOWER layer catches the fault with the
UPPER layer bypassed — specifically, does row 5 prove the live read still refuses when the
roster entry (the new upper layer) says pass? A table on which every case is a listed, live-
public repo has verified the pass and nothing else.
