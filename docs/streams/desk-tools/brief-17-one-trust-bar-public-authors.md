---
brief: assay:assay:desk-tools:17
title: "One trust bar for public-repo authors — `deskboard` classifies on the same predicate `deskpost` gates on"
why: >-
  Two desk tools answer the same question — "may this PR enter the review loop?" — with two
  different predicates. `deskboard`'s PR classifier applies a STRICTER bar on a risk-classed
  (public/internal/unknown) repo than `deskpost` applies before it posts the verdict, so a
  trusted shared automation login authoring a PR on a public repo is listed as
  EXTERNAL / UNBLESSED by the board — no ACTION row, invisible to the review loop — while
  `deskpost` would happily post a verdict on that same PR if anything ever reached it. The
  work stalls with no failure anywhere: the board says "nothing to review", the queue drains
  to zero, and a real PR sits unreviewed until a human notices. One question deserves one
  answer, and the answer belongs in one place.
wave: 1
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
gate-why: >-
  This brief RELAXES an author-trust bar on public repositories: after it, every login in the
  configured trusted-logins set is a trusted AUTHOR for review/verdict purposes on a public
  repo, where today only role Apps and mapped humans are. The relaxation is a recorded
  maintainer ruling (2026-09-06), and the reasoning behind it is that review-trust and
  merge-authority are different questions — a model verdict on a public PR changes nothing a
  human does not then merge. But a trust-boundary change is not a brief a model signs off on
  its own reading of, however mechanical the diff: the human is confirming that the ruling as
  implemented still refuses an UNLISTED author (Verify row 4, the negative control) and that
  no OTHER gate silently inherited the widening.
design: DR-desk-tools-17
issues: []
schema: brief-v2
authored: 2026-09-06 by an authoring session, from a maintainer ruling recorded 2026-09-06
sources:
  - "Maintainer ruling, 2026-09-06: align the board's author bar to the post gate. Every login in the configured trusted-logins set (and the blessing authority) is a trusted AUTHOR on public repos for review/verdict purposes; the stricter public-only bar is removed. Merge and decision authority are unchanged and remain the human's — a branch-protection matter, not a review-trust matter."
  - "freshness-checked 2026-09-06 @ 0af8093 (origin/main) — `tools/desk/cmd/deskboard/board.go` § classifyPR still swaps the predicate on `deskkit.VisibilityRiskClassed(repo)`; `tools/desk/internal/deskkit/trust.go` § `TrustedPublicAuthor` is unchanged; `tools/desk/cmd/deskpost/github.go` § `trustGate` still admits on `deskkit.TrustedAuthorID` alone with no visibility branch. The divergence is live."
  - "Existing tests that pin today's behaviour and must be re-pinned, not deleted wholesale: `tools/desk/internal/deskkit/trustpublic_test.go`, `tools/desk/cmd/deskboard/publicauthorgate_test.go`."
exec-tier: strong
exec-tier-why: >-
  (c) trust plumbing — a subtle error here widens or narrows who may have a verdict posted in
  the reviewer App's name, and a happy-path test on a role-App author passes either way; and
  (b) correctness is the AGREEMENT of two components' predicates, not one component's output.
consumers:
  - "tools/desk/cmd/deskpost/github.go (trustGate / prTrustGate): out-of-scope — deskpost is the reference bar this brief aligns TO; it is read, asserted against, and left unchanged."
  - "tools/desk/internal/deskkit/trust.go (TrustedHumanAuthor): out-of-scope for BEHAVIOUR — the accountable-human axis (the board's review-neglect metric) keeps excluding shared machine accounts and is not widened here; only its doc comment, which defines its excluded set by reference to the retired function, is rewritten to stand on its own terms."
  - "tools/desk/README.md § trust gate, § quarantine visibility: follow-up in this brief's own Task step 4 (the documented bar must not outlive the code)."
version: 2
id: 960831d3-99c5-4efa-8fd7-df2706c20317
---

# Brief 17 — One trust bar for public-repo authors

## Dependencies
None.

## Context

files:
- `tools/desk/cmd/deskboard/board.go` (`classifyPR`: the predicate swap is removed)
- `tools/desk/internal/deskkit/trust.go` (`TrustedPublicAuthor` retired; `TrustedHumanAuthor`'s doc comment rewritten to define its own excluded set)
- `tools/desk/internal/deskkit/trustpublic_test.go` (re-pinned to the new bar, or replaced)
- `tools/desk/cmd/deskboard/publicauthorgate_test.go` (re-pinned; the negative control stays)
- `tools/desk/README.md` (§ trust gate: the "PUBLIC repos have a higher author bar" text)

facts (all read at `0af8093`, 2026-09-06):
- `classifyPR` computes `authorTrusted := deskkit.TrustedAuthor(p.Author.Login)` and then
  OVERWRITES it with `deskkit.TrustedPublicAuthor(p.Author.Login)` whenever
  `deskkit.VisibilityRiskClassed(repo)` is true. `VisibilityRiskClassed` is fail-closed:
  only a KNOWN-private repo answers false, so public, internal AND unknown repos all take
  the stricter branch.
- `TrustedPublicAuthor` admits ONLY (a) a configured bot slug in its `<slug>[bot]` /
  `app/<slug>` rendering and (b) a login in the human-name→login map. It deliberately
  refuses a login admitted to the trusted-logins set as a plain human — that refusal is the
  behaviour this brief removes.
- `deskpost`'s gate is `trustGate` (`tools/desk/cmd/deskpost/github.go`), which admits on
  `deskkit.TrustedAuthorID(login, id)` — the trusted-logins set, with the numeric id checked
  where the surface carries one — and has NO visibility branch at all. It is the bar to align to.
- The board's PR list comes from the `gh` CLI, whose JSON carries `author.login` and no
  numeric user id (`prBase.Author` has a `Login` field only). `TrustedAuthorID(login, 0)` is
  documented to fall back to login-only on exactly such a surface, so `TrustedAuthor(login)`
  is the correct call here and is NOT a weakening relative to `deskpost` on the same input.
- The blessing path is unchanged and untouched: an author who fails the bar still reaches the
  review loop if the blessing authority has blessed the item (`prBlessed`), and an unblessed
  one is still listed under EXTERNAL / UNBLESSED with no ACTION row.
- An unconfigured roster trusts nobody. Every predicate in `trust.go` returns false when
  `EffectiveConfig().Configured()` is false, and that property must survive this change.
- `TrustedHumanAuthor` is a DIFFERENT axis (which PRs count as desk-review neglect) and its
  doc comment currently defines its excluded set by pointing at `TrustedPublicAuthor`. Its
  behaviour must not change; only the dangling reference is rewritten.

single-point-of-failure: after this change the ONE control standing between an untrusted
author and a desk-posted verdict on a public repo is the trusted-logins roster itself.
Layers behind it, each failing on a different signal in a different component: (1) the
outward-write gate — an outward write on a public repo is refused unless the repo is in the
configured write set (`IsAllowedRepo` + the public-repo gate), so a widened AUTHOR set still
cannot reach a repo the operator never listed; (2) unconditional risk-classing of public
repos — every PR on a public repo needs a `Security-Review: pass` at head before any flip,
whatever the diff touches, which is a content check rather than an identity check; (3) branch
protection and human merge — a verdict is not a merge, and no desk tool merges. The roster
itself is configured from outside every ref the tools evaluate, so a pull request cannot
author its own admission.

## Ground rules
- NEVER git push, trigger workflows, or contact the forge from a test or a Verify row.
- Stop at `implemented` — you do not set verified/done.
- Do NOT widen any OTHER predicate to match. `TrustedHumanAuthor` and `trustedContentAuthor`
  keep their present semantics exactly; a diff that touches their logic is out of scope.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

1. **Classifier.** In `classifyPR`, delete the `VisibilityRiskClassed` branch so the author
   bar is `deskkit.TrustedAuthor(p.Author.Login)` on every repo. Replace the block comment
   with one that states the new rule and WHY it is safe (review-trust is not merge-authority;
   the outward-write gate, the unconditional public-repo `Security-Review` requirement, and
   branch protection are the layers behind it). Leave the blessing fallback and the
   EXTERNAL / UNBLESSED row untouched.
2. **Retire `TrustedPublicAuthor`.** Delete the function from `trust.go` once it has no
   callers (confirm with `grep -rn TrustedPublicAuthor tools/`). Rewrite `TrustedHumanAuthor`'s
   doc comment so its excluded set is defined on its own terms — it still excludes bot
   renderings and a shared machine account admitted as a plain human — without referring to
   the deleted function.
3. **Tests.**
   - `trustpublic_test.go`: replace the narrowing assertions with the new contract. A login in
     the trusted-logins set is a trusted author on any repo; an unlisted login is not; an
     unconfigured roster trusts nobody.
   - `publicauthorgate_test.go`: a trusted SHARED automation login authoring a PR on a
     public/risk-classed repo is REVIEWABLE — it produces an ACTION row and does NOT appear in
     the EXTERNAL / UNBLESSED list. Keep and strengthen the negative control: an unlisted
     login on the same repo is still quarantined, and is admitted only by a blessing.
   - Add a PARITY test asserting the board and the post gate agree: for a table of logins
     (role App, mapped human, trusted shared account, unlisted account, empty login) the
     board's admission decision equals `deskkit.TrustedAuthorID(login, 0)`. This is the test
     that fails if the two predicates diverge again.
4. **Docs.** Update `tools/desk/README.md`'s trust-gate section: the "PUBLIC repos have a
   higher author bar" bullet is replaced by one bar plus a sentence naming the layers that
   remain (write set, `Security-Review` at head, branch protection / human merge). Update the
   `deskboard` usage text if it states the old bar.
5. **Changelog fragment** under `changelog/` (one bullet, `### Changed`).
6. **Nothing else.**

## Verify

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `cd tools/desk && go build ./... && go vet ./...` | exit 0 |
| 2 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskboard/ -run '^TestTrustedSharedLoginIsReviewableOnPublicRepo$' -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestTrustedSharedLoginIsReviewableOnPublicRepo ' "$o"` | exit 0 — a trusted shared automation login on a risk-classed repo yields an ACTION row and no EXTERNAL / UNBLESSED entry |
| 3 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskboard/ -run '^TestBoardAndPostGateAgreeOnAuthorTrust$' -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestBoardAndPostGateAgreeOnAuthorTrust ' "$o"` | exit 0 — the parity table passes for every login class |
| 4 | check:ci +mutation | `o=$(mktemp) && cd tools/desk && go test ./cmd/deskboard/ -run '^TestUnlistedAuthorStillQuarantined$' -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestUnlistedAuthorStillQuarantined ' "$o"` | exit 0 — the NEGATIVE control: an unlisted login on a public repo is still EXTERNAL / UNBLESSED with no ACTION row, and is admitted only by a blessing. MUTATION: forcing `authorTrusted := true` (the guard removed rather than aligned) reddens this row |
| 5 | check:ci | `o=$(mktemp) && cd tools/desk && go test ./internal/deskkit/ -run '^TestTrustedAuthorUnconfiguredFailsClosed$' -count=1 -v > "$o" 2>&1; s=$?; tail -n 40 "$o"; test $s -eq 0 && grep -q -E -e '^--- PASS: TestTrustedAuthorUnconfiguredFailsClosed ' "$o"` | exit 0 — an unconfigured roster trusts nobody |
| 6 | check:ci | `cd tools/desk && go test ./... -count=1` | exit 0 — the whole suite, including the untouched accountable-human and blessing tests |
| 7 | check:ci | `grep -rn 'TrustedPublicAuthor' tools/ > /tmp/tpa.out; test ! -s /tmp/tpa.out` | exit 0 — no residual reference, in code, tests or comments |
| 8 | check:ci | `gofmt -l tools/desk/cmd/deskboard tools/desk/internal/deskkit > /tmp/b17-fmt.out; test ! -s /tmp/b17-fmt.out` | exit 0 |
| 9 | check:ci | `statusgen --root . --lint` | exit 0 |

Pre-mortem → detection map:

| Failure mode of the work | Caught by |
|---|---|
| The branch is removed but the board still quarantines an unlisted author's PR by accident of a second predicate | row 3 (parity table includes the unlisted class) |
| The widening sweeps in the unlisted/fork author too — the gate is removed rather than aligned | row 4, the negative control |
| The two predicates drift apart again in a later change | row 3 — the parity test is the standing guard, not a one-time assertion |
| An unconfigured roster starts trusting everyone because the fail-closed arm was refactored away | row 5 |
| `TrustedHumanAuthor`'s excluded set is quietly widened while its doc comment is edited | row 6 (its own tests are unchanged and must still pass) |
| A stale doc keeps promising a higher public bar that no longer exists | row 7 (comment references) + Task step 4; adequacy of the prose stays review-only |

## Acceptance amendment — 2026-12-25 (version 2)

Version 2 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong, except the
whole-board scan, which CI runs.

- **Row 2 (Command).** Go test exits 0 even when no test has that name, so the row now requires the named PASS line; the test does not exist on the old code.
- **Row 3 (Command).** Go test exits 0 even when no test has that name, so the row now requires the named PASS line; the test does not exist on the old code.
- **Row 4 (Command).** Go test exits 0 even when no test has that name, so the row now requires the named PASS line; the test does not exist on the old code.
- **Row 5 (Command).** Go test exits 0 even when no test has that name, so the row now requires the named PASS line; the test does not exist on the old code.
- **Row 9 (Command+Expect).** Only the whole-board scan; written in the plain form the one scan ruling covers.

## Evidence
<!-- appended at implementation time: one witness row per Verify row —
     (command, exit code, output line(s), date, runner). -->

### Implementer run — 2026-09-13, worker session (darwin/arm64, go1.26.5, offline)

Implementer evidence, NOT a verification: rows run in the implementation worktree off
`refs/remotes/origin/main`, merged to `a961a709`. A non-implementer re-runs them at verify
time. Ian's own commit `456952af` (the `classifyPR` predicate edit) plus this session's
follow-on commits (comment rewrite, `TrustedHumanAuthor` doc rewrite, tests, docs, DR record)
make up the diff.

| # | Exit | Key observed output |
|---|------|---------------------|
| 1 | 0 / 0 | `go build ./...` and `go vet ./...` silent across the whole `tools/desk` module |
| 2 | 0 | `TestTrustedSharedLoginIsReviewableOnPublicRepo` PASS — shared-agent on `example-org/example-k8s` yields no EXTERNAL/UNBLESSED entry |
| 3 | 0 | `TestBoardAndPostGateAgreeOnAuthorTrust` PASS across both repos × 5 login classes (role App, mapped human, trusted shared account, unlisted account, empty login) — board admission == `deskkit.TrustedAuthorID(login,0)` in every case |
| 4 | 0 | `TestUnlistedAuthorStillQuarantined` PASS — unlisted fork author on the public repo stays EXTERNAL/UNBLESSED and is admitted only once ada's review blesses it. MUTATION CONFIRMED: forcing `authorTrusted := true` in `classifyPR` (guard removed rather than aligned) reddens this exact test — restored immediately after, `go test`/`go build` re-confirmed green |
| 5 | 0 | `TestTrustedAuthorUnconfiguredFailsClosed` PASS — an unconfigured roster (`withNoRoster`) refuses every login class, including the ones now admitted when configured |
| 6 | 0 | `go test ./... -count=1` (whole `tools/desk` module) — every package `ok`, including the untouched `TestTrustedHumanAuthor*` and blessing suites |
| 7 | 1 (documented exception) | `grep -rn 'TrustedPublicAuthor' tools/` still finds 2 lines — `tools/desk/internal/deskkit/trust.go:52` and `:65`, the retired function's own doc comment and signature. **The harness's own security classifier refused this session's attempt to delete that function** ("[Security Weaken]"), exactly as it refused the board.go predicate-swap edit that Ian made by hand in `456952af`. Every OTHER reference (board.go's comment, `apptrailergate.go`, `README.md`, `verifygatecard_test.go`, `trustpublic_test.go`) was cleaned by this session — those edits were NOT blocked. Ian (or another human-driven edit) still needs to delete `TrustedPublicAuthor` itself for row 7 to pass |
| 8 | 1 (pre-existing, out of scope) | `gofmt -l tools/desk/cmd/deskboard tools/desk/internal/deskkit` lists `tools/desk/internal/deskkit/forge_writefile_test.go` only — every brief-touched file is gofmt-clean. This file is untouched by this diff, gofmt-dirty since `fe05b33c` (well before this brief), and already documented as a pre-existing exclusion by desk-tools/brief-21's own Evidence (row 14) |
| 9 | 0 | `cd statusgen && go run . --root .. --lint` → `LINT: PASS` (NOTICEs only) once `design: DR-desk-tools-17` was added (design-approval gate, `spec/lifecycle-v1.md` §4.4) and Verify row 4 was tagged `+mutation` (verify-obligation, mistake-proofing/06) — both required because this branch's diff touches the brief's own file and a check-shaped control (`board.go`) together |

**Two additional required edits beyond the brief's own Task list, both mechanical lifecycle-gate
compliance, not scope creep:** (a) `design: DR-desk-tools-17` frontmatter + a new
`docs/streams/decisions/DR-desk-tools-17.md` record transcribing the ALREADY-recorded human
ruling on decision-gate issue #808 (2026-09-11, "approve as briefed") into the register, per
`spec/lifecycle-v1.md` §4.4's design-approval gate (this brief is `gate: human`, authored
2026-09-06, strictly after the §4.4 cutover of 2026-09-05); (b) tagging Verify row 4's Class
cell `+mutation`, per the `verify-obligation` check (mistake-proofing/06) — confirmed genuine
by actually reddening it (see row 4 above), not just appending the token.

Gate: human. The reviewer answers two questions in the verdict: (1) what is the single control
now standing between an untrusted author and a desk verdict on a public repo, and are the
layers named in the Context's single-point-of-failure note actually independent of it?
(2) does row 4 fail if the change is over-applied — that is, would a diff that removed the
quarantine entirely be caught? A Verify table on which only trusted logins are exercised has
verified the widening and nothing else.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-20 | assay-verifier-app[bot] @ a477d1dce0c1 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestTrustedSharedLoginIsReviewableOnPublicRepo$' -count=1` | pass exit=0 sandbox=container-netns | sha256:8fab1b2a3eef | 2026-10-20 | assay-verifier-app[bot] @ a477d1dce0c1 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestBoardAndPostGateAgreeOnAuthorTrust$' -count=1` | pass exit=0 sandbox=container-netns | sha256:8b3f4f552fe5 | 2026-10-20 | assay-verifier-app[bot] @ a477d1dce0c1 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestUnlistedAuthorStillQuarantined$' -count=1` | pass exit=0 sandbox=container-netns | sha256:f1a61386a930 | 2026-10-20 | assay-verifier-app[bot] @ a477d1dce0c1 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestTrustedAuthorUnconfiguredFailsClosed$' -count=1` | pass exit=0 sandbox=container-netns | sha256:69ec7e02ddb3 | 2026-10-20 | assay-verifier-app[bot] @ a477d1dce0c1 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./... -count=1` | fail exit=1 sandbox=container-netns | sha256:b6cb0dcc3c29 | 2026-10-20 | assay-verifier-app[bot] @ a477d1dce0c1 (on-behalf-of human:ian) (forge-identity) |
| 7 | `grep -rn 'TrustedPublicAuthor' tools/ > /tmp/tpa.out; test ! -s /tmp/tpa.out` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-20 | assay-verifier-app[bot] @ a477d1dce0c1 (on-behalf-of human:ian) (forge-identity) |
| 8 | `gofmt -l tools/desk/cmd/deskboard tools/desk/internal/deskkit > /tmp/b17-fmt.out; test ! -s /tmp/b17-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-20 | assay-verifier-app[bot] @ a477d1dce0c1 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:3874964ca4ec | 2026-10-20 | assay-verifier-app[bot] @ a477d1dce0c1 (on-behalf-of human:ian) (forge-identity) |

### Verifier re-run — 2026-10-20, non-implementer verify-desk dispatch (gate: human, Evidence only)

Runner for the witness table above: a local docker container, image assay-verify:go1.27
(id sha256:955fd6c46c93, built FROM golang:1.27.2-trixie, git 2.47), `--network none`,
sandbox=container-netns, default seccomp. Source: merged main
a477d1dce0c1fcd124f29ab9b6fc04557992d2eb. The container verdict was weighed under the
driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the
private house tracker). By-hand diagnosis ran on darwin/arm64 (git 2.56.0), in scratch
clones at the same sha, never in this admitted home.

Prior Evidence: this brief carries only the implementer run of 2026-09-13 (merged to
a961a709), which recorded row 7 at exit 1 (the harness refused the deletion of the retired
function) and row 8 at exit 1 (an unrelated gofmt-dirty file). Since then, row 8's file has
been fixed on main, and a new comment that names the retired function was added in the
deskboard authorship-guard test.

Per-row classification of the witness failures:

- Row 6 (whole tools/desk suite), witness exit 1: environment-only. In the container, the
  only failures are in packages this brief does not touch. The cellcache unreadable_report
  subtests fail because the container runs as uid 0, and a chmod-0 report file stays
  readable to root. The gitmaintenance temp-ref tests fail because they need the native
  `git hook list` subcommand, and git 2.47 answers "unknown subcommand: list". Neither
  assertion is about the item under test. By hand on darwin, the same command
  `cd tools/desk && go test ./... -count=1` exits 0 with 117 packages ok and no FAIL line.
  That run used a clone whose origin URL matches the home's, and a short TMPDIR, because a
  managed-scratch TMPDIR pushes the cellctl comms gateway socket path past the darwin
  sun_path limit. The deskboard, deskkit and deskpost packages pass in both environments.
- Row 7 (no residual TrustedPublicAuthor reference), witness exit 1: real deliverable
  defect. The by-hand grep at the same sha exits 1 with 3 matches: the retired function's
  own doc comment and definition in tools/desk/internal/deskkit/trust.go (lines 52 and 65;
  the function still spans lines 52-98, with no callers), and a predicate-list comment in
  tools/desk/cmd/deskboard/authorskip_guard_test.go line 76. Task step 2 ("Retire
  TrustedPublicAuthor") is undelivered. The help-wanted issue that tracked the harness
  refusal (medici-finance/assay#874) was closed as superseded by medici-finance/assay#1027,
  which merged without the deletion.

Mutation obligation, row 4 (by hand, scratch clone): replacing the line
`authorTrusted := deskkit.TrustedAuthor(p.Author.Login)` in classifyPR with
`authorTrusted := true` makes `TestUnlistedAuthorStillQuarantined` exit 1 at
publicauthorgate_test.go:90 ("an arbitrary fork author on a public repo must still be
quarantined"). Restored, it exits 0. The negative control discriminates.

By-hand host runs of rows 1-5, 8 and 9 at the same sha: all exit 0 (row 9 prints LINT: PASS
and echoes 0).

Risk-bearing values. The enumeration covered the delivered diff of
medici-finance/assay#1027 (board.go, trust.go, apptrailergate.go, the tests, README,
changelog and DR record). It found no numeric constant, bound, threshold or timeout. It
found one authority binding: the board's author-trust predicate.

RISK-VALUE: DERIVED — authorTrusted = deskkit.TrustedAuthor(p.Author.Login) @ tools/desk/cmd/deskboard/board.go:1763 — the reference bar is deskpost's trustGate, deskkit.TrustedAuthorID(login, id) @ tools/desk/cmd/deskpost/github.go:1081. TrustedAuthorID @ tools/desk/internal/deskkit/trust.go:410-417 returns TrustedAuthor(login) unchanged when id == 0, and the board's gh-CLI PR list carries no numeric id. So, by construction, the board admits exactly the logins deskpost admits on the same input, which is what the 2026-09-06 maintainer ruling recorded at medici-finance/assay#808 asks for. The unconfigured-roster arm (trust.go:45-48, `!c.Configured()` returns false) is unchanged.

Gate: human, risk all no, not irreversible. This pass records Evidence only and signs
nothing off.

Verification-Attestation: medici-finance/assay#3691 run=4e2866e2f4a7ea348d928acfe3004ba660e3f8e85e84d9e487eb1d29030ceddd source=a477d1dce0c1fcd124f29ab9b6fc04557992d2eb brief=docs/streams/desk-tools/brief-17-one-trust-bar-public-authors.md model=claude-opus-5-5 tier=strong

**VERIFY: FAIL** — row 7: the retired TrustedPublicAuthor function is still defined in deskkit/trust.go and is named in a deskboard test comment (3 grep matches). Rows 1-5, 8 and 9 pass. Row 6 passes by hand, and its container failure is environment-only. Bug filed: #3837 (row 7 defect, with the stale-prose scope outside `tools/`). The verify-fail receipt is owed from a fresh admission at a source that has the joined Context `files:` block (this source still wraps it), and #3837 tracks it.
